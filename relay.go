// Package relay holds what the relay server and its clients share: the
// protocol name, the shape of namespaces and rendezvous ids, and how keys
// are hashed. See PROTOCOL.md.
//
// The server is in package server, the client in package client, and
// package relaytest starts a relay inside a test.
package relay

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// Protocol is the HTTP Upgrade token of the relay protocol.
const Protocol = "go-relay/1"

var (
	idRE        = regexp.MustCompile(`^[0-9a-f]{32}$`)
	namespaceRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// ValidID reports whether id is a rendezvous id: 32 lowercase hex characters.
func ValidID(id string) bool { return idRE.MatchString(id) }

// ValidNamespace reports whether ns is a namespace name: 1 to 32 characters
// of a-z, 0-9 and "-", not starting with "-".
func ValidNamespace(ns string) bool { return namespaceRE.MatchString(ns) }

// Path is the request path for a rendezvous id in a namespace.
func Path(namespace, id string) string {
	return "/v1/ns/" + namespace + "/rendezvous/" + id
}

// NewKey returns a new random namespace key: 32 bytes as 64 hex characters.
func NewKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashKey is what the server stores for a key: its SHA-256 in hex. The
// server never needs the key itself.
func HashKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}
