// Package client connects to a relay and waits there for a partner.
//
//	c := client.Client{URL: "https://relay.example", Namespace: "myapp", Key: key}
//	conn, err := c.Dial(ctx, id) // returns once the other side has dialled id too
//
// The returned connection is a plain byte stream through the relay: run TLS
// or another authenticated encryption over it.
package client

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	relay "github.com/Raphexion/go-relay"
)

// ErrNoPartner means the relay ended the wait because nobody else came.
// Callers simply dial again.
var ErrNoPartner = errors.New("no partner arrived at the relay")

// ErrUnauthorized means the relay does not know the namespace or the key.
var ErrUnauthorized = errors.New("the relay refused the namespace key")

// Client is how to reach one namespace of a relay.
type Client struct {
	URL       string // "https://host" or "http://host:port", optionally with a path prefix
	Namespace string
	Key       string
}

// Dial asks the relay for rendezvous id and returns once a partner has
// arrived. It returns ErrNoPartner when the relay's wait ran out.
func (c Client) Dial(ctx context.Context, id string) (net.Conn, error) {
	if !relay.ValidID(id) {
		return nil, fmt.Errorf("invalid rendezvous id %q", id)
	}
	if !relay.ValidNamespace(c.Namespace) {
		return nil, fmt.Errorf("invalid namespace %q", c.Namespace)
	}
	if c.Key == "" || strings.ContainsAny(c.Key, "\r\n ") {
		return nil, fmt.Errorf("%w: no usable key", ErrUnauthorized)
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		switch u.Scheme {
		case "https":
			host = net.JoinHostPort(u.Hostname(), "443")
		case "http":
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "https":
		tc := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = tc
	case "http":
	default:
		conn.Close()
		return nil, fmt.Errorf("unsupported relay scheme %q", u.Scheme)
	}

	// Close the connection if ctx ends while we wait.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	req := "GET " + strings.TrimSuffix(u.Path, "/") + relay.Path(c.Namespace, id) + " HTTP/1.1\r\n" +
		"Host: " + u.Host + "\r\n" +
		"Authorization: Bearer " + c.Key + "\r\n" +
		"Upgrade: " + relay.Protocol + "\r\nConnection: Upgrade\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		conn.Close()
		return nil, ctxErr(ctx, err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		conn.Close()
		return nil, ctxErr(ctx, err)
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusSwitchingProtocols:
	case http.StatusUnauthorized:
		conn.Close()
		return nil, fmt.Errorf("%w (namespace %q)", ErrUnauthorized, c.Namespace)
	default:
		conn.Close()
		return nil, fmt.Errorf("relay answered %s", resp.Status)
	}
	b, err := br.ReadByte()
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrNoPartner
	}
	if b != 1 {
		conn.Close()
		return nil, fmt.Errorf("unexpected relay signal %d", b)
	}
	if !stop() {
		conn.Close()
		return nil, ctx.Err()
	}
	return &relayed{Conn: conn, r: br}, nil
}

func ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// relayed is the connection after the handshake; reads go through the
// buffered reader so no byte is lost.
type relayed struct {
	net.Conn
	r *bufio.Reader
}

func (c *relayed) Read(p []byte) (int, error) { return c.r.Read(p) }

// CloseWrite half-closes when the underlying connection supports it, so the
// partner reads everything and then EOF.
func (c *relayed) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}
