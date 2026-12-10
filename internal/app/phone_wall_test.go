package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// phoneWallApp is a phone showing 选歌 with n songs in the queue, the first
// playing.
func phoneWallApp(t *testing.T, n int) (*app, *ui.Tester) {
	t.Helper()
	a := phoneApp(t)
	var tracks []netease.Track
	for i := range n {
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("歌%02d", i),
			Duration: 200000, Artists: []netease.Artist{{Name: "某人"}}})
	}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.setNowPlaying(true)
	a.setPane(paneWall)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Frame()
	return a, tt
}

// A tap on a cover plays its song, the way a tap on a row anywhere else
// does: the desktop's wall plays with a click that a pointer hovers over
// first, and a finger has no hover to give it.
func TestPhoneWallPlaysTheCoverTapped(t *testing.T) {
	a, tt := phoneWallApp(t, 24)
	if got := a.pl.Current().Name; got != "歌00" {
		t.Fatalf("playing %s to start with", got)
	}
	if err := tt.Click("歌04"); err != nil {
		t.Fatalf("%v: %v", err, tt.Texts())
	}
	tt.Frame()
	advanceFrames(tt, 200*time.Millisecond)
	if got := a.pl.Current().Name; got != "歌04" {
		t.Errorf("tapping 歌04 played %s", got)
	}
}

// The song playing is named over the wall, on the screen: the desktop's
// cover beside a column of 440 pushed it off the right of a phone, where
// only the edge of the button beside it showed.
func TestPhoneWallNamesTheSongOnScreen(t *testing.T) {
	_, tt := phoneWallApp(t, 24)
	const w = 390
	for _, s := range []struct{ what, text string }{
		{"the artists", "某人"},
		{"the count", "24 首"},
		{"the scrubber", "播放进度"},
		{"the transport", "播放/暂停"},
	} {
		r, ok := tt.Find(s.text)
		if !ok {
			t.Errorf("%s (%q) is not on the page: %v", s.what, s.text, tt.Texts())
			continue
		}
		if r.X < 0 || r.X+r.W > w || r.W < 8 {
			t.Errorf("%s is at %v, off the right of a %d wide phone", s.what, r, w)
		}
	}
}

// Three covers go across, evenly, and each wholly on the screen: the wall's
// covers of 112 and its eight columns left a phone showing two and a sliver.
func TestPhoneWallFitsThreeAcross(t *testing.T) {
	_, tt := phoneWallApp(t, 24)
	const w = 390
	var row []ui.Rect
	for _, name := range []string{"歌03", "歌04", "歌05"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%s is not on the wall: %v", name, tt.Texts())
		}
		if r.X < 0 || r.X+r.W > w {
			t.Errorf("%s runs from %.0f to %.0f, off a %d wide phone", name, r.X, r.X+r.W, w)
		}
		row = append(row, r)
	}
	if d := row[1].X - row[0].X; d < row[0].W*0.9 || d > row[0].W*1.4 {
		t.Errorf("the covers are %.0f apart and %.0f wide: not a grid", d, row[0].W)
	}
	if row[2].Y < row[1].Y-1 || row[2].Y > row[1].Y+1 {
		t.Errorf("the third cover is not in the first row: %v", row)
	}
}

// A queue longer than the screen is reached by scrolling it, and the last
// song plays when it is tapped.
func TestPhoneWallReachesTheEndOfTheQueue(t *testing.T) {
	a, tt := phoneWallApp(t, 40)
	for range 8 {
		flick(tt, 700, 220)
	}
	r, ok := tt.Find("歌39")
	if !ok || r.Y+r.H > 844 {
		t.Fatalf("the last song is not on the wall after scrolling: %v %v", r, ok)
	}
	if err := tt.Click("歌39"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌39" {
		t.Errorf("tapping the last cover played %s", got)
	}
}

// A finger dragged down the grid scrolls it, and does not pull Now Playing
// shut: the pane keeps the scroll it finds before the view that closes.
func TestPhoneWallDragScrollsRatherThanCloses(t *testing.T) {
	a, tt := phoneWallApp(t, 40)
	before, ok := tt.Find("歌03")
	if !ok {
		t.Fatalf("no cover to drag: %v", tt.Texts())
	}
	flick(tt, 600, 408)
	if !a.nowPlaying {
		t.Fatal("dragging the grid closed Now Playing")
	}
	after, ok := tt.Find("歌03")
	if !ok || after.Y >= before.Y {
		t.Errorf("the grid did not scroll: %v then %v", before, after)
	}
}

// flick drags a finger up the grid from y to to, as a thumb scrolls it, and
// lets what it set moving come to rest.
func flick(tt *ui.Tester, from, to float32) {
	tt.FingerDown(ui.Point{X: 195, Y: from})
	for i := 1; i <= 8; i++ {
		tt.FingerMove(ui.Point{X: 195, Y: from + (to-from)*float32(i)/8})
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(ui.Point{X: 195, Y: to})
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
}

// A hold on a cover asks what the song's sheet asks, and plays nothing: a
// finger that stays is not a tap.
func TestPhoneWallHoldOpensTheSongSheet(t *testing.T) {
	a, tt := phoneWallApp(t, 24)
	holdText(t, tt, "歌04")
	if !a.songSheet.open.Get() {
		t.Fatalf("holding a cover opened no sheet: %v", tt.Texts())
	}
	if got := a.pl.Current().Name; got != "歌00" {
		t.Errorf("holding a cover played %s", got)
	}
}
