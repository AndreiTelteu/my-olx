package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"olxnative/internal/persistence"
)

type geometryWindow interface {
	Position() (int, int)
	Size() (int, int)
	IsMaximised() bool
	IsMinimised() bool
	SetPosition(x, y int)
	Maximise() application.Window
	OnWindowEvent(eventType events.WindowEventType, callback func(event *application.WindowEvent)) func()
}

type geometryObserver struct {
	win     geometryWindow
	mu      sync.Mutex
	last    *persistence.WindowState
	timer   *time.Timer
	stopped bool
}

func newGeometryObserver(win geometryWindow, persisted persistence.WindowState) *geometryObserver {
	seeded := persisted
	return &geometryObserver{win: win, last: &seeded}
}

func (o *geometryObserver) watch(debounce time.Duration) {
	o.win.OnWindowEvent(events.Windows.WindowDidMove, func(*application.WindowEvent) {
		o.observeAfter(debounce)
	})
	o.win.OnWindowEvent(events.Windows.WindowDidResize, func(*application.WindowEvent) {
		o.observeAfter(debounce)
	})
	o.win.OnWindowEvent(events.Windows.WindowUnMaximise, func(*application.WindowEvent) {
		o.observeAfter(debounce)
	})
	o.win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		o.stop()
		o.observe()
	})
}

func (o *geometryObserver) observeAfter(delay time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopped {
		return
	}
	if o.timer != nil {
		o.timer.Stop()
	}
	o.timer = time.AfterFunc(delay, o.observe)
}

func (o *geometryObserver) stop() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stopped = true
	if o.timer != nil {
		o.timer.Stop()
		o.timer = nil
	}
}

func (o *geometryObserver) observe() {
	if o.win.IsMinimised() || o.win.IsMaximised() {
		return
	}
	w, h := o.win.Size()
	if w <= 0 || h <= 0 {
		return
	}
	x, y := o.win.Position()
	scale := screenScale(o.win)
	o.mu.Lock()
	defer o.mu.Unlock()
	docX, docY := docPoint(x, y)
	o.last = &persistence.WindowState{
		PositionSet: true,
		X:           docX,
		Y:           docY,
		Width:       w,
		Height:      h,
		Maximized:   false,
		Scale:       scale,
	}
}

func (o *geometryObserver) observeFinal() { o.observe() }

func (o *geometryObserver) documentState(previous persistence.WindowState) persistence.WindowState {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.last == nil {
		return previous
	}
	return *o.last
}

func (o *geometryObserver) restore(screens []*application.Screen, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		if w, h := o.win.Size(); w > 0 && h > 0 {
			break
		}
		select {
		case <-ctx.Done():
			slog.Debug("placement restore skipped: window not queryable in time")
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
	ws := o.seedState()
	w, h := o.win.Size()
	if ws.PositionSet {
		x, y := clampRestoredPosition(ws.X, ws.Y, w, h, monitorsFromScreens(screens))
		wx, wy := restorePoint(x, y)
		o.win.SetPosition(wx, wy)
	}
	if ws.Maximized {
		o.win.Maximise()
	}
}

func (o *geometryObserver) seedState() persistence.WindowState {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.last != nil {
		return *o.last
	}
	return persistence.WindowState{}
}

func screenScale(w geometryWindow) float64 {
	ww, ok := w.(*application.WebviewWindow)
	if !ok {
		return 0
	}
	screen, err := ww.GetScreen()
	if err != nil || screen == nil {
		return 0
	}
	return float64(screen.ScaleFactor)
}

func monitorsFromScreens(screens []*application.Screen) []Monitor {
	if len(screens) == 0 {
		return nil
	}
	out := make([]Monitor, 0, len(screens))
	for _, s := range screens {
		out = append(out, Monitor{
			Work:    Rect{X: s.WorkArea.X, Y: s.WorkArea.Y, W: s.WorkArea.Width, H: s.WorkArea.Height},
			Primary: s.IsPrimary,
		})
	}
	return out
}
