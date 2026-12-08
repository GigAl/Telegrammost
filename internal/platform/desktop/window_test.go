package desktop

import "testing"

func TestApplicationIconResources(t *testing.T) {
	for _, size := range []int{16, 24, 32, 48, 64, 256} {
		icon := createAppIcon(size)
		if icon == 0 {
			t.Fatalf("icon resource unavailable at %dpx", size)
		}
		call(user32, "DestroyIcon", icon)
	}
}

func TestInitialWindowFitsWorkAreaAtDifferentDPI(t *testing.T) {
	for _, tc := range []struct {
		work winRect
		dpi  int32
	}{
		{winRect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}, 96}, {winRect{Left: 0, Top: 0, Right: 3840, Bottom: 2080}, 216},
		{winRect{Left: -1920, Top: 0, Right: 0, Bottom: 1040}, 144}, {winRect{Left: 0, Top: 0, Right: 1280, Bottom: 680}, 120},
	} {
		r := initialWindowRect(tc.work, tc.dpi)
		if r.Left < tc.work.Left || r.Top < tc.work.Top || r.Right > tc.work.Right || r.Bottom > tc.work.Bottom || r.Right <= r.Left || r.Bottom <= r.Top {
			t.Fatalf("window outside work area: %+v at DPI %d => %+v", tc.work, tc.dpi, r)
		}
		left, right := r.Left-tc.work.Left, tc.work.Right-r.Right
		if left-right > 1 || right-left > 1 {
			t.Fatal("window not centered")
		}
	}
	standard := initialWindowRect(winRect{Left: 0, Top: 0, Right: 10000, Bottom: 10000}, 96)
	scaled := initialWindowRect(winRect{Left: 0, Top: 0, Right: 10000, Bottom: 10000}, 192)
	if scaled.Right-scaled.Left != 2*(standard.Right-standard.Left) || scaled.Bottom-scaled.Top != 2*(standard.Bottom-standard.Top) {
		t.Fatal("initial dimensions do not scale with DPI")
	}
}
