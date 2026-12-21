package relay

import "testing"

func TestValidNamespace(t *testing.T) {
	for _, ok := range []string{"myapp", "a", "my-app-2", "abcdefghijklmnopqrstuvwxyz012345"} {
		if !ValidNamespace(ok) {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "-myapp", "MYAPP", "my/app", "my app", "abcdefghijklmnopqrstuvwxyz0123456", "../x"} {
		if ValidNamespace(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestKeys(t *testing.T) {
	a, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewKey()
	if len(a) != 64 || a == b {
		t.Errorf("keys %d chars, equal %v", len(a), a == b)
	}
	// SHA-256("abc"), FIPS 180-2 test vector.
	if got := HashKey("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("HashKey(abc) = %s", got)
	}
}
