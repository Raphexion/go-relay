package server_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	relay "github.com/Raphexion/go-relay"
	"github.com/Raphexion/go-relay/client"
	"github.com/Raphexion/go-relay/relaytest"
	"github.com/Raphexion/go-relay/server"
)

const testID = "0123456789abcdef0123456789abcdef"

func rawGet(t *testing.T, url, key string, upgrade bool) int {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if upgrade {
		req.Header.Set("Upgrade", relay.Protocol)
		req.Header.Set("Connection", "Upgrade")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestHTTPErrors(t *testing.T) {
	r := relaytest.New(t)
	path := r.URL + relay.Path(relaytest.Namespace, testID)
	cases := []struct {
		name    string
		url     string
		key     string
		upgrade bool
		want    int
	}{
		{"no key", path, "", true, http.StatusUnauthorized},
		{"wrong key", path, "nope", true, http.StatusUnauthorized},
		{"unknown namespace", r.URL + relay.Path("other", testID), r.Key, true, http.StatusUnauthorized},
		{"bad id", r.URL + relay.Path(relaytest.Namespace, "nothex"), r.Key, true, http.StatusBadRequest},
		{"bad namespace", r.URL + "/v1/ns/BAD/rendezvous/" + testID, r.Key, true, http.StatusBadRequest},
		{"no upgrade", path, r.Key, false, http.StatusUpgradeRequired},
		{"old path", r.URL + "/v1/rendezvous/" + testID, r.Key, true, http.StatusNotFound},
	}
	for _, c := range cases {
		if got := rawGet(t, c.url, c.key, c.upgrade); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	if got := rawGet(t, r.URL+"/healthz", "", false); got != http.StatusOK {
		t.Errorf("healthz: %d", got)
	}
}

func TestBusy(t *testing.T) {
	r := relaytest.New(t)
	r.Server.MaxWaiting = 0
	_, err := r.Client().Dial(context.Background(), testID)
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("busy: %v", err)
	}
}

// The same id in two namespaces must not pair.
func TestNamespacesAreSeparate(t *testing.T) {
	keyA, _ := relay.NewKey()
	keyB, _ := relay.NewKey()
	s := server.New(slog.New(slog.NewTextHandler(io.Discard, nil)), map[string]string{
		"a": relay.HashKey(keyA), "b": relay.HashKey(keyB),
	})
	s.WaitTimeout = 300 * time.Millisecond
	hs := httptest.NewServer(s.Handler())
	defer hs.Close()

	errs := make(chan error, 2)
	for ns, key := range map[string]string{"a": keyA, "b": keyB} {
		go func() {
			c, err := client.Client{URL: hs.URL, Namespace: ns, Key: key}.Dial(context.Background(), testID)
			if err == nil {
				c.Close()
			}
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; !errors.Is(err, client.ErrNoPartner) {
			t.Errorf("err = %v, want no partner", err)
		}
	}
}

func TestParseNamespaces(t *testing.T) {
	h := relay.HashKey("k")
	m, err := server.ParseNamespaces(strings.NewReader("# comment\n\nmyapp " + h + "\n  other-app\t" + h + "  \n"))
	if err != nil || len(m) != 2 || m["myapp"] != h || m["other-app"] != h {
		t.Fatalf("%v %v", m, err)
	}
	for _, bad := range []string{
		"",
		"# only comments\n",
		"myapp\n",
		"myapp " + h + " extra\n",
		"MYAPP " + h + "\n",
		"myapp abc\n",
		"myapp " + strings.ToUpper(h) + "\n",
		"myapp " + h + "\nmyapp " + h + "\n",
	} {
		if _, err := server.ParseNamespaces(strings.NewReader(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
