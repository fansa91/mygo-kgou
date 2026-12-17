package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Moving between pages leaves Now Playing closed, once the listener has opened
// it for real as well as before: closing one that is already closed used to
// read as "on its way out", and the player rose over every page they opened
// afterwards — for the rest of the run.
func TestSwitchingPagesKeepsNowPlayingClosedAfterItWasOpened(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Open it and close it again, as a listener who looked at it once.
	a.setNowPlaying(true)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	a.setNowPlaying(false)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("Now Playing did not close")
	}

	for _, label := range []string{"每日推荐", "排行榜", "听书", "本地音乐"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("no %q in the sidebar: %v", label, err)
		}
		tt.Frame()
		if a.nowPlaying {
			t.Fatalf("opening %q opened Now Playing", label)
		}
		if tt.HasText("待播清单") {
			t.Fatalf("opening %q showed Now Playing", label)
		}
		tt.Advance(700 * time.Millisecond)
		tt.Frame()
	}
}

// The lyrics glide by moving the scroll offset rather than by holding the
// lines back with a pose: the engine moves what it painted last frame when
// something moves by whole device pixels, and a pose rules that out for
// everything under it — which painted the whole column again every frame.
func TestTheLyricsGlideMovesTheOffsetItself(t *testing.T) {
	a := timedPlayingApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.setNowPlaying(true)
	a.setPane(paneLyrics)
	advanceFrames(tt, 700*time.Millisecond)
	tt.Frame()

	// Far enough down that the lines have to travel.
	a.pl.Seek(150 * time.Second)
	before := tt.Stats()
	moved := 0
	for range 30 {
		tt.Advance(time.Second / 60)
		if tt.FrameRequested() {
			tt.Frame()
		}
		moved += tt.Stats().Moved
	}
	after := tt.Stats()
	if moved == 0 {
		t.Error("the glide painted the lyrics anew every frame: nothing was moved")
	}
	if painted := after.Painted - before.Painted; painted > 3000 {
		t.Errorf("the glide painted %d nodes over half a second", painted)
	}
}
