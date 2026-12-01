package main

const (
	initialWidth       = 1150
	initialHeight      = 780
	minWidth           = 900
	minHeight          = 600
	legacyMinSize      = 640
	legacyFrameOffsetX = 8
	legacyFrameOffsetY = 31
)

func restoredSize(persistedW, persistedH, defaultW, defaultH int) (width, height int) {
	width = defaultW
	height = defaultH
	if persistedW >= legacyMinSize && persistedH >= legacyMinSize {
		width, height = persistedW, persistedH
	}
	return width, height
}

func restorePoint(docX, docY int) (int, int) {
	return docX + legacyFrameOffsetX, docY + legacyFrameOffsetY
}

func docPoint(x, y int) (int, int) {
	return x - legacyFrameOffsetX, y - legacyFrameOffsetY
}

type Rect struct {
	X, Y, W, H int
}

type Monitor struct {
	Work    Rect
	Primary bool
}

const (
	minVisibleW = 120
	minVisibleH = 48
)

func ClampPosition(x, y, w, h int, monitors []Monitor) (int, int) {
	usable := func(px, py int) bool {
		for _, m := range monitors {
			ix := overlap(px, px+w, m.Work.X, m.Work.X+m.Work.W)
			iy := overlap(py, py+h, m.Work.Y, m.Work.Y+m.Work.H)
			if ix >= minVisibleW && iy >= minVisibleH {
				return true
			}
		}
		return false
	}
	if usable(x, y) || len(monitors) == 0 || w <= 0 || h <= 0 {
		return x, y
	}
	for _, m := range monitors {
		nx, ny := clampToWork(x, y, w, h, m)
		if usable(nx, ny) {
			return nx, ny
		}
	}
	for _, m := range monitors {
		if m.Primary {
			return m.Work.X + 8, m.Work.Y + 8
		}
	}
	return monitors[0].Work.X + 8, monitors[0].Work.Y + 8
}

func clampToWork(x, y, w, h int, m Monitor) (int, int) {
	nx, ny := x, y
	leftLimit := m.Work.X - (w - minVisibleW)
	rightLimit := m.Work.X + m.Work.W - minVisibleW
	if nx < leftLimit {
		nx = leftLimit
	}
	if nx > rightLimit {
		nx = rightLimit
	}
	topLimit := m.Work.Y - (h - minVisibleH)
	bottomLimit := m.Work.Y + m.Work.H - minVisibleH
	if ny < topLimit {
		ny = topLimit
	}
	if ny > bottomLimit {
		ny = bottomLimit
	}
	return nx, ny
}

func overlap(a1, a2, b1, b2 int) int {
	if a2 < b1 || b2 < a1 {
		return 0
	}
	lo, hi := a1, a2
	if b1 > lo {
		lo = b1
	}
	if b2 < hi {
		hi = b2
	}
	return hi - lo
}

func clampRestoredPosition(docX, docY, w, h int, monitors []Monitor) (int, int) {
	x, y := restorePoint(docX, docY)
	x, y = ClampPosition(x, y, w, h, monitors)
	return docPoint(x, y)
}
