// Package server is the relay: it pairs two connections that ask for the
// same rendezvous id in the same namespace and copies bytes between them.
// It stores nothing and never sees plaintext, as long as the peers encrypt
// their stream (they should). See PROTOCOL.md.
package server

import (
	"bufio"
	"crypto/subtle"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	relay "github.com/Raphexion/go-relay"
)

// Server is the relay. Use New; set the exported limits before serving.
type Server struct {
	WaitTimeout time.Duration // how long one side waits for the other
	MaxSession  time.Duration // hard limit on a paired session
	MaxWaiting  int           // connections waiting at once, all namespaces
	Log         *slog.Logger

	keys map[string]string // namespace -> HashKey of its key

	mu      sync.Mutex
	waiting map[string]*waiter // key: namespace + "/" + id
}

type waiter struct {
	conn    net.Conn
	rd      io.Reader
	partner chan *waiter
}

// New returns a relay that serves the given namespaces (namespace -> key
// hash, as from ParseNamespaces) with the default limits.
func New(log *slog.Logger, namespaces map[string]string) *Server {
	keys := make(map[string]string, len(namespaces))
	for ns, h := range namespaces {
		keys[ns] = h
	}
	return &Server{
		WaitTimeout: 25 * time.Second,
		MaxSession:  30 * time.Minute,
		MaxWaiting:  1000,
		Log:         log,
		keys:        keys,
		waiting:     map[string]*waiter{},
	}
}

// Handler serves GET /healthz and GET /v1/ns/{namespace}/rendezvous/{id}.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /v1/ns/{namespace}/rendezvous/{id}", s.rendezvous)
	return mux
}

// authorized checks the bearer key against the namespace's stored hash.
// Unknown namespaces and wrong keys look the same to the caller.
func (s *Server) authorized(ns string, r *http.Request) bool {
	want, known := s.keys[ns]
	key, hasKey := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	match := subtle.ConstantTimeCompare([]byte(relay.HashKey(key)), []byte(want)) == 1
	return known && hasKey && key != "" && match
}

func (s *Server) rendezvous(w http.ResponseWriter, r *http.Request) {
	ns, id := r.PathValue("namespace"), r.PathValue("id")
	if !relay.ValidNamespace(ns) || !relay.ValidID(id) {
		http.Error(w, "invalid namespace or rendezvous id", http.StatusBadRequest)
		return
	}
	if !s.authorized(ns, r) {
		s.Log.Info("unauthorized", "namespace", ns, "remote", r.RemoteAddr)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), relay.Protocol) || !headerHasToken(r.Header, "Connection", "upgrade") {
		http.Error(w, "expected Upgrade: "+relay.Protocol, http.StatusUpgradeRequired)
		return
	}
	key := ns + "/" + id

	s.mu.Lock()
	first := s.waiting[key]
	if first != nil {
		delete(s.waiting, key)
	} else if len(s.waiting) >= s.MaxWaiting {
		s.mu.Unlock()
		http.Error(w, "relay is busy", http.StatusServiceUnavailable)
		return
	}
	me := &waiter{partner: make(chan *waiter, 1)}
	if first == nil {
		s.waiting[key] = me
	}
	s.mu.Unlock()

	conn, brw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		s.Log.Error("hijack", "err", err)
		if first != nil {
			first.partner <- nil // let the first side give up
		} else if !s.forget(key, me) {
			go func() { // a partner took us anyway: release it
				if o := <-me.partner; o != nil {
					o.conn.Close()
				}
			}()
		}
		return
	}
	conn.SetDeadline(time.Time{})
	brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: " + relay.Protocol + "\r\nConnection: Upgrade\r\n\r\n")
	if err := brw.Flush(); err != nil {
		conn.Close()
		if first != nil {
			first.partner <- nil
		} else if !s.forget(key, me) {
			if o := <-me.partner; o != nil {
				o.conn.Close()
			}
		}
		return
	}
	me.conn, me.rd = conn, bufferedReader(brw.Reader, conn)

	if first != nil {
		first.partner <- me
		return // the first side's goroutine runs the session
	}

	var other *waiter
	select {
	case other = <-me.partner:
	case <-time.After(s.WaitTimeout):
		if s.forget(key, me) {
			conn.Close() // no partner came; the client reconnects
			return
		}
		other = <-me.partner // a partner took us just as the wait ended
	}
	if other == nil {
		conn.Close()
		return
	}
	s.session(me, other)
}

// forget removes me from the waiting list; false if a partner already took it.
func (s *Server) forget(key string, me *waiter) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting[key] == me {
		delete(s.waiting, key)
		return true
	}
	return false
}

// Waiting is the number of connections waiting for a partner.
func (s *Server) Waiting() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.waiting)
}

func (s *Server) session(a, b *waiter) {
	deadline := time.Now().Add(s.MaxSession)
	a.conn.SetDeadline(deadline)
	b.conn.SetDeadline(deadline)
	defer a.conn.Close()
	defer b.conn.Close()

	// Byte 1 tells both sides that the partner is here.
	if _, err := a.conn.Write([]byte{1}); err != nil {
		return
	}
	if _, err := b.conn.Write([]byte{1}); err != nil {
		return
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); pipe(b.conn, a.rd) }()
	go func() { defer wg.Done(); pipe(a.conn, b.rd) }()
	wg.Wait()
}

// pipe copies until src ends, then half-closes dst so its peer sees EOF
// after every byte, instead of a reset.
func pipe(dst net.Conn, src io.Reader) {
	io.Copy(dst, src)
	if cw, ok := dst.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
	} else {
		dst.Close()
	}
}

// bufferedReader reads what the HTTP server already buffered, then conn.
func bufferedReader(br *bufio.Reader, conn net.Conn) io.Reader {
	if n := br.Buffered(); n > 0 {
		b, _ := br.Peek(n)
		return io.MultiReader(strings.NewReader(string(b)), conn)
	}
	return conn
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}
