//go:build windows

package winbounds

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// user32 procs. Only window-geometry helpers live here; everything else
// about the window (rendering, maximize toggle, close) is handled by gogpu.
var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowTextLenW   = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procIsZoomed            = user32.NewProc("IsZoomed")
	procGetWindowPlacement  = user32.NewProc("GetWindowPlacement")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
)

// SetWindowPos flags: keep current size, z-order and activation.
const (
	swpNoSize     = 0x0001
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
)

type rect struct {
	Left, Top, Right, Bottom int32
}

type point struct {
	X, Y int32
}

// monitorInfo mirrors the Win32 MONITORINFO structure.
type monitorInfo struct {
	Size      uint32
	RcMonitor rect
	RcWork    rect
	Flags     uint32
}

// monitorPrimary is MONITORINFOF_PRIMARY.
const monitorPrimary = 0x00000001

// windowPlacement mirrors the Win32 WINDOWPLACEMENT structure.
type windowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    point
	PtMaxPosition    point
	RcNormalPosition rect
}

// Read returns the geometry of the first visible top-level window of this
// process whose title matches title exactly (case-insensitive).
func Read(title string) (Bounds, error) {
	hwnd, err := findHWND(title)
	if err != nil {
		return Bounds{}, err
	}

	scale := windowScale(hwnd)

	var wp windowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	r1, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
	if r1 == 0 {
		return Bounds{}, fmt.Errorf("winbounds: GetWindowPlacement failed: %w", syscall.GetLastError())
	}

	maximized, _, _ := procIsZoomed.Call(hwnd)
	isMaximized := maximized != 0

	// Position comes from the placement rect (frame origin in workspace
	// coordinates, stable across restarts), while the size comes from the
	// client rect, which matches the logical client size gogpu manages.
	// Mixing them avoids size creep from frame borders on every restart.
	var client rect
	r2, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	if r2 == 0 {
		return Bounds{}, fmt.Errorf("winbounds: GetClientRect failed: %w", syscall.GetLastError())
	}
	normal := wp.RcNormalPosition

	return Bounds{
		X:         dip(int32(normal.Left), scale),
		Y:         dip(int32(normal.Top), scale),
		Width:     dip(client.Right-client.Left, scale),
		Height:    dip(client.Bottom-client.Top, scale),
		Maximized: isMaximized,
		Scale:     scale,
	}, nil
}

// SetPosition moves the window to (x, y) given in DIP. It is safe to call
// from a non-UI thread; SetWindowPos posts to the owning thread.
func SetPosition(title string, x, y int) error {
	hwnd, err := findHWND(title)
	if err != nil {
		return err
	}
	scale := windowScale(hwnd)
	physX := physical(int32(x), scale)
	physY := physical(int32(y), scale)
	r1, _, _ := procSetWindowPos.Call(hwnd, 0,
		uintptr(physX), uintptr(physY), 0, 0,
		swpNoSize|swpNoZOrder|swpNoActivate)
	if r1 == 0 {
		return fmt.Errorf("winbounds: SetWindowPos failed: %w", syscall.GetLastError())
	}
	return nil
}

// findHWND locates the main window of this process by exact title.
func findHWND(title string) (uintptr, error) {
	want := strings.ToLower(title)
	pid := uint32(os.Getpid())
	var found uintptr

	cb := syscall.NewCallback(func(hwnd windows.HWND, _ unsafe.Pointer) uintptr {
		if found != 0 {
			return 1 // continue enumeration
		}
		var owner uint32
		_, err := windows.GetWindowThreadProcessId(hwnd, &owner)
		if err != nil || owner != pid {
			return 1
		}
		if !windows.IsWindowVisible(hwnd) {
			return 1
		}
		if strings.EqualFold(windowTitle(hwnd), want) {
			found = uintptr(hwnd)
			return 0 // stop enumeration
		}
		return 1
	})
	if cb == 0 {
		return 0, errors.New("winbounds: cannot create enum callback")
	}
	r1, _, _ := procEnumWindows.Call(cb, 0)
	if found == 0 {
		// EnumWindows returning 0 can also mean it failed outright; keep
		// the not-found error either way, it is what the caller cares about.
		_ = r1
		return 0, ErrWindowNotFound
	}
	return found, nil
}

// windowTitle reads the window text of hwnd.
func windowTitle(hwnd windows.HWND) string {
	length, _, _ := procGetWindowTextLenW.Call(uintptr(hwnd))
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(length+1))
	return windows.UTF16ToString(buf)
}

// windowScale returns the DPI scale of hwnd, defaulting to 1.0 when
// GetDpiForWindow is unavailable (Windows < 10 1607).
func windowScale(hwnd uintptr) float64 {
	if err := procGetDpiForWindow.Find(); err != nil {
		return 1.0
	}
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		return 1.0
	}
	return float64(dpi) / 96.0
}

func dip(phys int32, scale float64) int {
	return int(float64(phys) / scale)
}

func physical(dipVal int32, scale float64) int32 {
	return int32(float64(dipVal) * scale)
}

// Monitors enumerates the attached displays' work areas (taskbar
// excluded) in the same DIP coordinate space as Bounds. The values are
// converted with the given window's DPI scale, since Win32 reports
// work areas in screen coordinates that the window's own scale
// translates to DIP.
//
// It is safe to call from a worker goroutine (pure Win32 queries).
func Monitors(scale float64) ([]Monitor, error) {
	if scale <= 0 {
		scale = 1.0
	}
	var out []Monitor

	cb := syscall.NewCallback(func(hMonitor uintptr, _ uintptr, _ uintptr, _ uintptr) uintptr {
		var mi monitorInfo
		mi.Size = uint32(unsafe.Sizeof(mi))
		r1, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if r1 == 0 {
			return 1 // continue enumeration
		}
		rc := mi.RcWork
		out = append(out, Monitor{
			Work: Rect{
				X: dip(rc.Left, scale),
				Y: dip(rc.Top, scale),
				W: dip(rc.Right, scale) - dip(rc.Left, scale),
				H: dip(rc.Bottom, scale) - dip(rc.Top, scale),
			},
			Primary: mi.Flags&monitorPrimary != 0,
		})
		return 1
	})
	if cb == 0 {
		return nil, errors.New("winbounds: cannot create monitor callback")
	}
	r1, _, _ := procEnumDisplayMonitors.Call(0, 0, cb, 0)
	if r1 == 0 {
		return nil, fmt.Errorf("winbounds: EnumDisplayMonitors failed: %w", syscall.GetLastError())
	}
	return out, nil
}
