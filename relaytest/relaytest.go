// Package relaytest starts a relay inside a test, like net/http/httptest.
//
//	r := relaytest.New(t)
//	conn, err := r.Client().Dial(ctx, id)
package relaytest

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	relay "github.com/Raphexion/go-relay"
	"github.com/Raphexion/go-relay/client"
	"github.com/Raphexion/go-relay/server"
)

// Namespace is the one namespace a test relay serves.
const Namespace = "test"

// Relay is a running test relay.
type Relay struct {
	URL    string
	Key    string // the key for Namespace; generated per relay, not a secret
	Server *server.Server
}

// New starts a relay serving Namespace with a fresh key, and stops it when
// the test ends. The wait for a partner is 1 second so that tests that
// expect nobody do not hang.
func New(tb testing.TB) *Relay {
	tb.Helper()
	key, err := relay.NewKey()
	if err != nil {
		tb.Fatal(err)
	}
	s := server.New(slog.New(slog.NewTextHandler(io.Discard, nil)), map[string]string{Namespace: relay.HashKey(key)})
	s.WaitTimeout = time.Second
	hs := httptest.NewServer(s.Handler())
	tb.Cleanup(hs.Close)
	return &Relay{URL: hs.URL, Key: key, Server: s}
}

// Client returns a client for the relay's namespace.
func (r *Relay) Client() client.Client {
	return client.Client{URL: r.URL, Namespace: Namespace, Key: r.Key}
}
