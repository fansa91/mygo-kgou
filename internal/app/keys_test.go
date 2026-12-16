package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Escape closes Now Playing and ⌘ with a number chooses its pane. The window
// is built once, long before anything plays or the player opens, so both were
// registered only for the state the window opened in: with nothing playing,
// neither key did anything once the player was open.
func TestTheKeysFollowThePlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{aSong(1, "宝船")})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	a.setNowPlaying(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Error("Escape left Now Playing open")
	}

	a.setNowPlaying(true)
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if a.npPane != paneStage {
		t.Errorf("⌘2 chose pane %d, want the stage (%d)", a.npPane, paneStage)
	}
	if !a.nowPlaying {
		t.Error("⌘2 closed Now Playing")
	}
}
