package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// playingApp is an app playing a track with lyrics, at a position the test
// sets with pl.Seek, and the number of times its view was built.
func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	// A line every 10 seconds, sung over the first 5 of them.
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func() { builds++; a.view() }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FrameRequested() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Now Playing asks for frames only as fast as what it shows changes. The
// Tester runs timers as it settles a frame, so this counts only what does
// not change for a while: a frame log of the app (MYGO_FRAME_STATS) measures
// the rest.
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	// Its rows still, the wall asks for no more than the lyrics beside it
	// do: it moves only as it is moved.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.setNowPlaying(true)
	a.setPane(paneLyrics)
	lyricsFrames := framesAt(a, tt, 12*time.Second)
	a.npPane = paneWall
	if n := framesAt(a, tt, 12*time.Second); n > lyricsFrames+3 {
		t.Errorf("the wall, still: %d frames a second, the lyrics %d", n, lyricsFrames)
	}
	tt.SetPreferences(ui.Preferences{})
	a.npPane = paneStage
	a.settings.StageSparks = true
	for _, s := range stageStyles {
		a.settings.StageStyle = s.id
		if n := framesAt(a, tt, 18*time.Second); n > 12 {
			t.Errorf("the stage between lines, in %s: %d frames a second", s.label, n)
		}
	}
}

// Another song's backdrop fades in over the last one's, which is then let
// go, so that the backdrop stops asking for frames.
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[netease.Sized("a", 600)+"#backdrop"] = &artwork{tint: style.RGB(200, 40, 40)}
	a.art.art[netease.Sized("b", 600)+"#backdrop"] = &artwork{tint: style.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[1].Album.PicURL, q[2].Album.PicURL = "a", "b"
	a.touch()
	tt.Frame()
	a.pl.Next()
	a.touch()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// longPlaylist is an app showing a playlist of n songs, and the tester
// showing it: a page whose list is far longer than the screen.
func longPlaylist(t *testing.T, n int) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	songs := make([]netease.Track, n)
	for i := range songs {
		songs[i] = netease.Track{ID: int64(i + 1), Name: "第" + count(i+1) + "首", Duration: 200000}
	}
	a.playlists[5] = &netease.Playlist{ID: 5, Name: "长歌单", Tracks: songs}
	a.open(route{page: pagePlaylist, id: 5})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	return a, tt
}

// A long list is built as it shows, not whole: 2000 songs cost what the few
// dozen in view cost. A view of 1.0 keeps every element it makes, so a list
// that made them all would hold thousands of rows for as long as it shows.
func TestLongListBuildsOnlyItsRows(t *testing.T) {
	_, tt := longPlaylist(t, 2000)
	if made := tt.Stats().Made; made > 1500 {
		t.Errorf("the page made %d nodes for 2000 songs: it makes them all", made)
	}
	if !tt.HasText("第1首") {
		t.Error("the first song does not show")
	}
	if tt.HasText("第2000首") {
		t.Error("the last song is made without being scrolled to")
	}
}

// A frame where nothing changed builds nothing and lays nothing out: the view
// runs once, and only what a signal wakes is made again.
func TestStillFrameCostsNothing(t *testing.T) {
	_, tt := longPlaylist(t, 200)
	before := tt.Stats()
	tt.Frame()
	after := tt.Stats()
	if made := after.Made - before.Made; made != 0 {
		t.Errorf("a frame with nothing changed made %d nodes", made)
	}
	if laid := after.Arranged - before.Arranged; laid != 0 {
		t.Errorf("a frame with nothing changed laid out %d nodes", laid)
	}
	if ran := after.Bindings - before.Bindings; ran != 0 {
		t.Errorf("a frame with nothing changed ran %d bindings", ran)
	}
}

// A change makes the page again, not the list: what a like or a new song
// costs is the rows in view, whatever the playlist holds.
func TestAChangeRebuildsThePageNotTheList(t *testing.T) {
	a, tt := longPlaylist(t, 2000)
	before := tt.Stats()
	a.touch()
	tt.Frame()
	after := tt.Stats()
	if made := after.Made - before.Made; made > 600 {
		t.Errorf("a change made %d nodes: it makes the page again, not the list", made)
	}
}

// Liking a song makes the heart, not the page around it: the hearts follow a
// signal of their own, so a like costs one element whatever the playlist
// holds.
func TestALikeMakesTheHeartAlone(t *testing.T) {
	a, tt := longPlaylist(t, 2000)
	a.liked = map[int64]bool{}
	before := tt.Stats()
	a.setLiked(1, true)
	tt.Frame()
	after := tt.Stats()
	if made := after.Made - before.Made; made > 24 {
		t.Errorf("a like made %d nodes: it makes the page again", made)
	}
	if _, ok := tt.Find("取消喜欢"); !ok {
		t.Error("the heart does not show as liked")
	}

	// And back, which is the same one element.
	before = tt.Stats()
	a.setLiked(1, false)
	tt.Frame()
	after = tt.Stats()
	if made := after.Made - before.Made; made > 24 {
		t.Errorf("unliking made %d nodes", made)
	}
}

// Coming to rest after closing Now Playing makes no page again: the page is
// built once as the player starts to leave, and stays built as the spring
// settles. A settle that rebuilt it cost a long page a full remake and
// layout hundreds of milliseconds after the close looked finished.
func TestClosingNowPlayingSettlesWithoutRebuilding(t *testing.T) {
	a, tt := longPlaylist(t, 200)
	a.pl.Cue([]netease.Track{{ID: 9999, Name: "一张相片", Duration: 200000}})
	tt.Frame()
	a.setNowPlaying(true)
	advanceFrames(tt, 700*time.Millisecond)
	tt.Frame()
	if !a.npSig.Peek().settled || !a.npSig.Peek().open {
		t.Fatalf("Now Playing did not settle open: %+v", a.npSig.Peek())
	}

	a.setNowPlaying(false)
	advanceFrames(tt, 100*time.Millisecond)
	tt.Frame()
	if a.pagesCovered() {
		t.Fatal("the pages are still covered as it closes")
	}
	before := tt.Stats()
	advanceFrames(tt, 700*time.Millisecond)
	tt.Frame()
	after := tt.Stats()
	if made := after.Made - before.Made; made > 24 {
		t.Errorf("settling the close made %d nodes: the page was built again", made)
	}
	if !a.npSig.Peek().settled {
		t.Fatal("the close did not settle")
	}
	if !tt.HasText("第1首") {
		t.Error("the page under the player does not show after it closed")
	}
}
