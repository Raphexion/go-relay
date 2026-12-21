package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	relay "github.com/Raphexion/go-relay"
	"github.com/Raphexion/go-relay/server"
)

func TestKeygen(t *testing.T) {
	out := filepath.Join(t.TempDir(), "myapp.key")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"keygen", "-namespace", "myapp", "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSpace(string(raw))
	if strings.Contains(stdout.String()+stderr.String(), key) {
		t.Error("the key was printed")
	}
	m, err := server.ParseNamespaces(&stdout)
	if err != nil || m["myapp"] != relay.HashKey(key) {
		t.Errorf("printed line does not match the key: %v %v", m, err)
	}
	if fi, _ := os.Stat(out); fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("key file mode %v", fi.Mode())
	}
	if code := run([]string{"keygen", "-namespace", "myapp", "-out", out}, &stdout, &stderr); code == 0 {
		t.Error("overwrote an existing key file")
	}
}

func TestServeNeedsNamespaces(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"serve", "--listen", "127.0.0.1:0"}, &stdout, &stderr); code != 2 {
		t.Errorf("exit %d", code)
	}
	bad := filepath.Join(t.TempDir(), "ns")
	os.WriteFile(bad, []byte("myapp notahash\n"), 0o644)
	if code := run([]string{"serve", "--listen", "127.0.0.1:0", "--namespaces", bad}, &stdout, &stderr); code != 1 {
		t.Errorf("bad file: exit %d", code)
	}
}

func TestUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Errorf("exit %d", code)
	}
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Errorf("no args: exit %d", code)
	}
}
