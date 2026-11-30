//go:build !windows

// Non-Windows policy (ADR-003): without an equally secure native
// mechanism there is NO persistence fallback to plaintext. The
// platform protector refuses to persist; the store answers with
// ErrPersistUnsupported and the session stays memory-only for the
// current run. Porting needs a keychain/secret-service implementation
// behind the same protector seam.

package session

import "errors"

var errUnsupportedProtector = errors.New("session: no equally secure storage on this platform")

// memoryProtector implements protector by refusing persistence.
type memoryProtector struct{}

func platformProtector() protector { return memoryProtector{} }

func (memoryProtector) Name() string { return "memory-only" }

func (memoryProtector) Protect([]byte) ([]byte, error) {
	return nil, errUnsupportedProtector
}

func (memoryProtector) Unprotect([]byte) ([]byte, error) {
	return nil, errUnsupportedProtector
}
