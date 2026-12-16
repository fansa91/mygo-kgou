package app

import (
	"fmt"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// timedLyrics is long enough that the line sung has to be scrolled into view:
// a couple of lines would never need the pane to move. A line every ten
// seconds puts the fifteenth at 150s.
var timedLyrics = func() string {
	var b string
	for i := 1; i <= 30; i++ {
		b += fmt.Sprintf("[00:%02d.00]歌词行%02d\n", i*10, i)
	}
	return b
}()

// timedPlayingApp is a window with a song actually advancing through a silent
// output. Now Playing reads the player's position frame by frame, so a cue
// with no output would leave the lyrics and the stage where they were built.
func timedPlayingApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 9, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 300000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(lyrics.Build(timedLyrics, "", "", ""))
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	t.Cleanup(func() { out.Close() })
	return a
}

// A finger dragging a phone's Now Playing down closes it. The sheet has to
// be the one that gets the drag: the cover beneath the finger zooms, and the
// lyrics pane scrolls, yet neither may swallow the gesture that lets a
// listener leave the player.
func TestDraggingAPlayersSheetDownClosesIt(t *testing.T) {
	a := timedPlayingApp(t)
	a.phone = true
	a.pageStates = map[route]pageState{}
	a.searches = map[route]*searchData{}
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	a.setNowPlaying(true)
	advanceFrames(tt, 700*time.Millisecond)
	tt.Frame()
	if !a.nowPlaying {
		t.Fatal("Now Playing did not open")
	}
	x, y := float32(195), float32(300)
	tt.FingerDown(ui.Point{X: x, Y: y})
	tt.Advance(16 * time.Millisecond)
	for i := 1; i <= 12; i++ {
		tt.FingerMove(ui.Point{X: x, Y: y + float32(i)*40})
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(ui.Point{X: x, Y: y + 480})
	advanceFrames(tt, 400*time.Millisecond)
	tt.Frame()
	if a.nowPlaying {
		t.Errorf("dragging the player down left it open, offset %v", a.npSwipe.offset.Peek())
	}
}

// The lyrics follow the song: the line sung changes, and the pane scrolls
// it into view. The view runs once, so a position read as it built would
// leave both frozen at the first line.
func TestLyricsFollowTheSong(t *testing.T) {
	a := timedPlayingApp(t)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	advanceFrames(tt, time.Second)
	tt.Frame()
	if before := a.lyricScroll.Y(); before != 0 {
		t.Fatalf("lyrics scrolled before the song started: %v", before)
	}
	a.pl.Seek(150 * time.Second)
	advanceFrames(tt, time.Second)
	tt.Frame()
	if at := a.lyricAt; at < 12 || at > 16 {
		t.Errorf("line sung is %d, want around the fifteenth", at)
	}
	if y := a.lyricScroll.Y(); y < 200 {
		t.Errorf("lyrics did not scroll to the line sung: y=%v", y)
	}
}

// The stage lights the words as they are sung: the bright pixels grow as
// the song moves from a line with no words lit to one in full voice. A view
// built once and left alone would show the same frame throughout.
func TestStageFollowsTheSong(t *testing.T) {
	a := timedPlayingApp(t)
	a.setPane(paneStage)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Frame()
	advanceFrames(tt, time.Second)
	tt.Frame()
	bright := func() int {
		img := tt.Image()
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y += 2 {
			for x := b.Min.X; x < b.Max.X; x += 2 {
				r, g, bb, _ := img.At(x, y).RGBA()
				if r > 0xd000 && g > 0xd000 && bb > 0xd000 {
					n++
				}
			}
		}
		return n
	}
	first := bright()
	a.pl.Seek(11 * time.Second)
	advanceFrames(tt, time.Second)
	tt.Frame()
	middle := bright()
	// A line in full voice lights its words; a stage built once and left
	// alone shows the same few pixels as before the song reached it.
	if middle <= first+300 {
		t.Errorf("stage did not light the sung line: %d bright pixels at the start, %d at 11s", first, middle)
	}
}
