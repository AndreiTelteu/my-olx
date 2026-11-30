package appcore

import "testing"

func TestLayoutSidebarWidth(t *testing.T) {
	if got := NewLayout(0).SidebarWidth(); got != 0 {
		t.Errorf("unset width = %d, want 0 (default)", got)
	}
	if got := NewLayout(264).SidebarWidth(); got != 264 {
		t.Errorf("persisted width = %d, want 264", got)
	}
	l := NewLayout(264)
	for _, c := range []struct{ in, want int }{
		{40, MinSidebarWidth},
		{5000, MaxSidebarWidth},
		{300, 300},
		{0, 0},
		{-1, 0},
	} {
		l.SetSidebarWidth(c.in)
		if got := l.SidebarWidth(); got != c.want {
			t.Errorf("SetSidebarWidth(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
