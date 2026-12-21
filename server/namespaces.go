package server

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	relay "github.com/Raphexion/go-relay"
)

var hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ParseNamespaces reads the namespaces file: one "namespace key-hash" pair
// per line (the line "go-relay keygen" prints), blank lines and lines
// starting with "#" ignored. The file holds only hashes, never keys.
func ParseNamespaces(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("line %d: want \"namespace key-hash\"", n)
		}
		ns, h := f[0], f[1]
		if !relay.ValidNamespace(ns) {
			return nil, fmt.Errorf("line %d: invalid namespace %q", n, ns)
		}
		if !hashRE.MatchString(h) {
			return nil, fmt.Errorf("line %d: the key hash must be 64 lowercase hex characters (go-relay keygen prints it)", n)
		}
		if _, dup := out[ns]; dup {
			return nil, fmt.Errorf("line %d: namespace %q listed twice", n, ns)
		}
		out[ns] = h
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no namespaces")
	}
	return out, nil
}

// LoadNamespaces reads the namespaces file at path.
func LoadNamespaces(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m, err := ParseNamespaces(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}
