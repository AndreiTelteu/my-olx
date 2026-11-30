//go:build windows

// DPAPI-based protector for the persisted session (Windows only, pure
// Go via golang.org/x/sys/windows — CGO stays disabled, ADR-001).
//
// CryptProtectData scopes the ciphertext to the current Windows user;
// a stolen file is useless on another machine or account. The blob
// carries no password material — only cookies and one metadata flag.

package session

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// errUnsupportedProtector marks protectors that cannot persist (the
// non-Windows stub); the store maps it to ErrPersistUnsupported.
var errUnsupportedProtector = errors.New("protector unsupported")

// dpapiEntropy binds the ciphertext to this application and purpose,
// in addition to DPAPI's per-user scoping.
var dpapiEntropy = []byte("olxnative session v1")

// windowsProtector implements protector with DPAPI.
type windowsProtector struct{}

func platformProtector() protector { return windowsProtector{} }

func (windowsProtector) Name() string { return "DPAPI" }

func (windowsProtector) Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("session: nothing to protect")
	}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	entropy := windows.DataBlob{Size: uint32(len(dpapiEntropy)), Data: &dpapiEntropy[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(
		&in,
		utf16Ptr("OLX Native session"),
		&entropy,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	); err != nil {
		return nil, fmt.Errorf("CryptProtectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	blob := make([]byte, out.Size)
	copy(blob, unsafe.Slice(out.Data, out.Size))
	return blob, nil
}

func (windowsProtector) Unprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("session: nothing to unprotect")
	}
	in := windows.DataBlob{Size: uint32(len(blob)), Data: &blob[0]}
	entropy := windows.DataBlob{Size: uint32(len(dpapiEntropy)), Data: &dpapiEntropy[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(
		&in,
		nil,
		&entropy,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	); err != nil {
		return nil, fmt.Errorf("CryptUnprotectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := make([]byte, out.Size)
	copy(plain, unsafe.Slice(out.Data, out.Size))
	return plain, nil
}

// utf16Ptr builds a NUL-terminated UTF-16 pointer for DPAPI's blob
// description (it is metadata shown nowhere; never secret material).
func utf16Ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}
