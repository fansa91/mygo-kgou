package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The bar along the foot follows the playhead as a song plays, with Now
// Playing closed. The 1.0 view is built once, so a clock(pl.Position())
// written straight into a text stayed at whatever the position was when the
// window opened. The labels now read a.tick, which the clock advances each
// second of playback.
func TestTheBarTimeFollowsThePosition(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{aSong(1, "宝船")})
	a.pl.Hold(0)
	a.redraw() // the player says it plays; this starts the clock
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("0:00") {
		t.Fatalf("no elapsed time at the start: %v", tt.Texts())
	}

	// Hold moves the position without a sync, so the bar is not rebuilt:
	// the label can only catch up if it follows the clock.
	a.pl.Hold(125 * time.Second)
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("2:05") {
		t.Errorf("the bar's elapsed time did not follow the playhead: %v", tt.Texts())
	}
}

// The time on Now Playing follows the playhead too.
func TestPlayerTimeFollowsThePosition(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{aSong(1, "宝船")})
	a.pl.Hold(0)
	a.setNowPlaying(true)
	a.setPane(paneLyrics)
	a.redraw()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(700 * time.Millisecond) // let Now Playing come to rest
	tt.Frame()
	if !tt.HasText("0:00") {
		t.Fatalf("no elapsed time on Now Playing: %v", tt.Texts())
	}

	a.pl.Hold(65 * time.Second)
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("1:05") {
		t.Errorf("Now Playing's elapsed time did not follow the playhead: %v", tt.Texts())
	}
	if !tt.HasText("-2:15") {
		t.Errorf("Now Playing's remaining time did not follow the playhead: %v", tt.Texts())
	}
}

// A paused song does not advance the clock, so its time labels rest.
func TestTimeRestsWhilePaused(t *testing.T) {
	a := timedPlayingApp(t)
	a.settings = defaultSettings()
	a.redraw()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()

	a.pl.TogglePlay() // pause
	a.redraw()
	before := a.tick.Peek()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.tick.Peek() != before {
		t.Errorf("the clock advanced while paused: %d -> %d", before, a.tick.Peek())
	}
}

// A quick pause/resume leaves a clock After still waiting. That old After
// must retire when the resume starts a fresh chain: sharing the generation
// through a rewritten closure variable let both chains advance a.tick, so the
// clock ran at double speed. Each chain now holds its own number by value.
func TestClockDoesNotDoubleAfterQuickPause(t *testing.T) {
	a := timedPlayingApp(t)
	a.settings = defaultSettings()
	a.redraw()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Let an After get close to the next second, then pause and resume
	// without letting it elapse.
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	a.pl.TogglePlay() // pause
	a.redraw()
	tt.Frame()
	a.pl.TogglePlay() // resume
	a.redraw()
	tt.Frame()

	base := a.tick.Peek()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if advanced := a.tick.Peek() - base; advanced != 3 {
		t.Errorf("clock advanced %d times in 3s after a quick pause/resume, want 3", advanced)
	}
}
