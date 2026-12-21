package client_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/Raphexion/go-relay/client"
	"github.com/Raphexion/go-relay/relaytest"
)

const testID = "0123456789abcdef0123456789abcdef"

func TestPairAndCopy(t *testing.T) {
	r := relaytest.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type result struct {
		got string
		err error
	}
	done := make(chan result, 1)
	go func() {
		c, err := r.Client().Dial(ctx, testID)
		if err != nil {
			done <- result{err: err}
			return
		}
		defer c.Close()
		io.WriteString(c, "from A")
		c.(interface{ CloseWrite() error }).CloseWrite()
		b, err := io.ReadAll(c)
		done <- result{string(b), err}
	}()

	c, err := r.Client().Dial(ctx, testID)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(c, "from B, a little longer")
	c.(interface{ CloseWrite() error }).CloseWrite()
	b, err := io.ReadAll(c)
	c.Close()
	if err != nil || string(b) != "from A" {
		t.Errorf("B read %q, %v", b, err)
	}
	res := <-done
	if res.err != nil || res.got != "from B, a little longer" {
		t.Errorf("A read %q, %v", res.got, res.err)
	}
}

func TestNoPartner(t *testing.T) {
	r := relaytest.New(t)
	start := time.Now()
	if _, err := r.Client().Dial(context.Background(), testID); !errors.Is(err, client.ErrNoPartner) {
		t.Errorf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("waited %v", d)
	}
	if n := r.Server.Waiting(); n != 0 {
		t.Errorf("%d waiters left", n)
	}
}

func TestDialCancel(t *testing.T) {
	r := relaytest.New(t)
	r.Server.WaitTimeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := r.Client().Dial(ctx, testID); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

func TestWrongKey(t *testing.T) {
	r := relaytest.New(t)
	for _, c := range []client.Client{
		{URL: r.URL, Namespace: relaytest.Namespace, Key: r.Key + "0"},
		{URL: r.URL, Namespace: "other", Key: r.Key},
		{URL: r.URL, Namespace: relaytest.Namespace, Key: ""},
	} {
		if _, err := c.Dial(context.Background(), testID); !errors.Is(err, client.ErrUnauthorized) {
			t.Errorf("%s: err = %v", c.Namespace, err)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	r := relaytest.New(t)
	c := r.Client()
	if _, err := c.Dial(context.Background(), "XYZ"); err == nil {
		t.Error("bad id accepted")
	}
	c.Key = "abc\r\nX-Evil: 1"
	if _, err := c.Dial(context.Background(), testID); !errors.Is(err, client.ErrUnauthorized) {
		t.Errorf("key with newline: %v", err)
	}
	c = r.Client()
	c.URL = "ftp://example.invalid"
	if _, err := c.Dial(context.Background(), testID); err == nil {
		t.Error("ftp accepted")
	}
}
