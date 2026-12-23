package secretstore

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// KeyringBackend keeps secrets in the operating system's own credential store:
// the macOS Keychain, the Windows Credential Manager, or a freedesktop Secret
// Service on Linux. It is the backend the app installs at startup, so a value
// saved once (the RegattaCentral sign-in) stays on that computer, for that
// user, and never travels with the synced regattaData/ tree.
//
// go-keyring needs no cgo: on macOS it runs Apple's /usr/bin/security tool, on
// Windows it calls Credential Manager directly.
type KeyringBackend struct {
	// The keyring calls, swapped by tests so they never touch a real store.
	get func(service, user string) (string, error)
	set func(service, user, password string) error
	del func(service, user string) error
}

// NewKeyringBackend returns a backend over the OS credential store.
func NewKeyringBackend() *KeyringBackend {
	return &KeyringBackend{get: keyring.Get, set: keyring.Set, del: keyring.Delete}
}

// Get returns the stored value, ErrNotFound when there is none (an empty value
// counts as none, as in MemoryBackend), or ErrUnavailable when the credential
// store itself cannot be reached.
func (b *KeyringBackend) Get(service, key string) (string, error) {
	v, err := b.get(service, key)
	switch {
	case errors.Is(err, keyring.ErrNotFound):
		return "", ErrNotFound
	case err != nil:
		return "", unreachable(err)
	case v == "":
		return "", ErrNotFound
	}
	return v, nil
}

// Set stores value, replacing any earlier one. A value too large for the
// platform's store is reported as such rather than as an unreachable store.
func (b *KeyringBackend) Set(service, key, value string) error {
	err := b.set(service, key, value)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return fmt.Errorf("secretstore: value for %q is too large for the credential store: %w", key, err)
	}
	return unreachable(err)
}

// Delete removes the value. Removing one that is absent is not an error.
func (b *KeyringBackend) Delete(service, key string) error {
	err := b.del(service, key)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return unreachable(err)
}

// unreachable wraps a credential-store failure in ErrUnavailable, keeping the
// platform's own message for the log.
func unreachable(err error) error {
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}
