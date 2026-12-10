package app

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// pixelAt is the color the window draws at x, y.
func pixelAt(tt *ui.Tester, x, y int) color.RGBA {
	r, g, b, a := tt.Image().At(x, y).RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

// TestAppearanceFollowsTheSystem checks that a window turns light and dark
// with the system. A view of 1.0 is built once: one held to the theme it
// opened in would keep that theme, and its colors, for as long as it runs.
func TestAppearanceFollowsTheSystem(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一"}})
	a.pl.Next()
	tt := ui.NewTester(a.view, 900, 620)
	tt.SetDark(false)
	a.touch()
	tt.Frame()

	if a.pal.dark {
		t.Fatalf("浅色外观下用的是深色调色板")
	}
	light := pixelAt(tt, 6, 6)

	// The desktop turns dark, as its settings do.
	tt.SetDark(true)
	tt.Frame()
	if !a.pal.dark {
		t.Fatalf("切到深色后调色板还是浅色的：%+v", a.pal)
	}
	dark := pixelAt(tt, 6, 6)
	if light == dark {
		t.Errorf("切到深色后画面没变，仍是 %v", light)
	}

	// And back, which is a change of the same kind.
	tt.SetDark(false)
	tt.Frame()
	if a.pal.dark {
		t.Errorf("切回浅色后调色板还是深的")
	}
	if got := pixelAt(tt, 6, 6); got != light {
		t.Errorf("切回浅色后画面是 %v，原先是 %v", got, light)
	}
}

// TestSettingsFollowTheAppearance checks the settings window, which sets its
// own theme: it follows the appearance rather than being held to the one it
// opened in.
func TestSettingsFollowTheAppearance(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.settingsView, 560, 640)
	tt.SetDark(false)
	a.touch()
	tt.Frame()
	if a.pal.dark {
		t.Fatalf("浅色外观下用的是深色调色板")
	}
	light := pixelAt(tt, 6, 6)

	tt.SetDark(true)
	tt.Frame()
	if !a.pal.dark {
		t.Fatalf("设置窗口切到深色后调色板还是浅色的")
	}
	if pixelAt(tt, 6, 6) == light {
		t.Errorf("设置窗口切到深色后画面没变")
	}
}
