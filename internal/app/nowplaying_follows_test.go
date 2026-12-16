package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The window is built once, and the song playing comes and goes after it.
// Now Playing reads the song as it is built, so it has to follow the player
// itself: it was left showing the song it was opened with through the next
// song, and the one after that, until a pane was switched.
func TestNowPlayingFollowsTheSong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	first, second := aSong(9, "第一首"), aSong(10, "第二首")
	a.pl.Cue([]netease.Track{first, second})
	a.pl.SetLyrics(lyrics.Build(timedLyrics, "", "", ""))
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	t.Cleanup(func() { out.Close() })

	a.setPane(paneLyrics)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	advanceFrames(tt, 300*time.Millisecond)
	tt.Frame()
	if !tt.HasText(first.Name) {
		t.Fatalf("Now Playing does not show the song it opened with: %v", tt.Texts())
	}

	a.pl.Next()
	a.touchShell() // what the player's Changed does when the song changes
	advanceFrames(tt, 500*time.Millisecond)
	tt.Frame()
	if tt.HasText(first.Name) {
		t.Error("Now Playing still shows the song before")
	}
	if !tt.HasText(second.Name) {
		t.Errorf("Now Playing does not show the song that plays: %v", tt.Texts())
	}
}

// A seek while the song is paused moves nothing but the position: no frame
// follows the song, so the lyrics are left where the song stood unless the
// view is made again for the jump.
func TestPausedSeekMovesTheLyrics(t *testing.T) {
	a := timedPlayingApp(t)
	a.setPane(paneLyrics)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	advanceFrames(tt, 300*time.Millisecond)
	tt.Frame()

	a.pl.TogglePlay()
	a.redraw()
	tt.Frame()
	advanceFrames(tt, 200*time.Millisecond)
	if a.pl.Playing() {
		t.Fatal("the song did not pause")
	}
	if y := a.lyricScroll.Y(); y != 0 {
		t.Fatalf("lyrics scrolled before the song was moved: %v", y)
	}

	a.pl.Seek(150 * time.Second)
	a.touchShell() // what the player's Changed does on a seek
	advanceFrames(tt, 500*time.Millisecond)
	tt.Frame()
	if at := a.lyricAt; at < 12 || at > 16 {
		t.Errorf("line sung is %d, want around the fifteenth", at)
	}
	if y := a.lyricScroll.Y(); y < 200 {
		t.Errorf("a seek while paused left the lyrics where they were: y=%v", y)
	}
}
