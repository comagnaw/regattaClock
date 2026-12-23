package secretstore

import (
	"errors"
	"os"
	"testing"

	"github.com/zalando/go-keyring"
)

// fakeKeyring stands in for the OS credential store. failWith, when set, is
// returned by every call, as a locked or missing store would.
type fakeKeyring struct {
	m        map[[2]string]string
	failWith error
}

func newFakeKeyringBackend() (*KeyringBackend, *fakeKeyring) {
	f := &fakeKeyring{m: map[[2]string]string{}}
	return &KeyringBackend{
		get: func(s, u string) (string, error) {
			if f.failWith != nil {
				return "", f.failWith
			}
			v, ok := f.m[[2]string{s, u}]
			if !ok {
				return "", keyring.ErrNotFound
			}
			return v, nil
		},
		set: func(s, u, p string) error {
			if f.failWith != nil {
				return f.failWith
			}
			f.m[[2]string{s, u}] = p
			return nil
		},
		del: func(s, u string) error {
			if f.failWith != nil {
				return f.failWith
			}
			if _, ok := f.m[[2]string{s, u}]; !ok {
				return keyring.ErrNotFound
			}
			delete(f.m, [2]string{s, u})
			return nil
		},
	}, f
}

func TestKeyringBackendRoundTrip(t *testing.T) {
	b, _ := newFakeKeyringBackend()

	if _, err := b.Get(svc, "regattacentral/username"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set: got %v, want ErrNotFound", err)
	}
	if err := b.Set(svc, "regattacentral/username", "cox@example.com"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, err := b.Get(svc, "regattacentral/username"); err != nil || got != "cox@example.com" {
		t.Fatalf("Get after Set: got %q, %v", got, err)
	}
	if err := b.Set(svc, "regattacentral/username", "bow@example.com"); err != nil {
		t.Fatalf("Set again: %v", err)
	}
	if got, _ := b.Get(svc, "regattacentral/username"); got != "bow@example.com" {
		t.Fatalf("Get after second Set: got %q, want the replacement", got)
	}
	if err := b.Delete(svc, "regattacentral/username"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := b.Get(svc, "regattacentral/username"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete: got %v, want ErrNotFound", err)
	}
}

func TestKeyringBackendDeleteAbsentIsNotAnError(t *testing.T) {
	b, _ := newFakeKeyringBackend()
	if err := b.Delete(svc, "never-set"); err != nil {
		t.Fatalf("Delete of an absent key: %v", err)
	}
}

func TestKeyringBackendEmptyValueIsNotFound(t *testing.T) {
	b, _ := newFakeKeyringBackend()
	if err := b.Set(svc, "k", ""); err != nil {
		t.Fatalf("Set empty: %v", err)
	}
	if _, err := b.Get(svc, "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get of an empty value: got %v, want ErrNotFound", err)
	}
}

func TestKeyringBackendUnreachableStore(t *testing.T) {
	b, f := newFakeKeyringBackend()
	f.failWith = errors.New("The user name or passphrase you entered is not correct.")

	if _, err := b.Get(svc, "k"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Get: got %v, want ErrUnavailable", err)
	}
	if err := b.Set(svc, "k", "v"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Set: got %v, want ErrUnavailable", err)
	}
	if err := b.Delete(svc, "k"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Delete: got %v, want ErrUnavailable", err)
	}
}

func TestKeyringBackendTooLarge(t *testing.T) {
	b, f := newFakeKeyringBackend()
	f.failWith = keyring.ErrSetDataTooBig

	err := b.Set(svc, "k", "v")
	if !errors.Is(err, keyring.ErrSetDataTooBig) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("Set too large: got %v, want ErrSetDataTooBig and not ErrUnavailable", err)
	}
}

// TestKeyringBackendRealStore writes, reads and deletes one throwaway value in
// this computer's real credential store (macOS Keychain, Windows Credential
// Manager). It runs only when SECRETSTORE_REAL_KEYRING=1, so an ordinary
// `go test ./...` never touches the developer's keychain or prompts.
func TestKeyringBackendRealStore(t *testing.T) {
	if os.Getenv("SECRETSTORE_REAL_KEYRING") != "1" {
		t.Skip("set SECRETSTORE_REAL_KEYRING=1 to exercise the OS credential store")
	}
	const service, key = "regattaClock-test", "secretstore/round-trip"
	b := NewKeyringBackend()
	t.Cleanup(func() { _ = b.Delete(service, key) })

	if err := b.Set(service, key, "rowing"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, err := b.Get(service, key); err != nil || got != "rowing" {
		t.Fatalf("Get: got %q, %v", got, err)
	}
	if err := b.Delete(service, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := b.Get(service, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete: got %v, want ErrNotFound", err)
	}
}
