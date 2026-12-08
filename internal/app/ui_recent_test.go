package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// quietRecent keeps the songs played last from writing a file in a test, and
// points them at a file of the test's own.
func quietRecent(t *testing.T) {
	t.Helper()
	oldAfter, oldPath := recentAfter, recentPath
	path := filepath.Join(t.TempDir(), "recent.json")
	recentAfter = func(time.Duration, func()) {}
	recentPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { recentAfter, recentPath = oldAfter, oldPath })
}

// The songs played last take the song that plays, once it is another than the
// one before, and a song heard again goes back to the front rather than
// appearing twice.
func TestRecentKeepsTheSongsPlayed(t *testing.T) {
	quietRecent(t)
	a := newTestApp()
	first := netease.Track{ID: 1, Name: "晴天"}
	second := netease.Track{ID: 2, Name: "江南"}

	a.pl.Cue([]netease.Track{first})
	a.notePlay()
	if len(a.recent) != 1 || a.recent[0].ID != 1 {
		t.Fatalf("recent = %v, want the song that played", a.recent)
	}
	// The player reports where it is again and again: one song is one entry.
	a.notePlay()
	if len(a.recent) != 1 {
		t.Fatalf("one song heard twice made %d entries", len(a.recent))
	}

	a.pl.Cue([]netease.Track{second})
	a.notePlay()
	if len(a.recent) != 2 || a.recent[0].ID != 2 {
		t.Fatalf("recent = %v, want the second song first", a.recent)
	}

	// Heard again, it moves up: it is one entry, where it was heard last.
	a.pl.Cue([]netease.Track{first})
	a.notePlay()
	if len(a.recent) != 2 || a.recent[0].ID != 1 || a.recent[1].ID != 2 {
		t.Fatalf("recent = %v, want the first song back at the front", a.recent)
	}
}

// Only so many are kept: the listener finds one heard a while ago, and the
// file does not grow with everything they ever played.
func TestRecentKeepsTheLastOnes(t *testing.T) {
	quietRecent(t)
	a := newTestApp()
	for i := 0; i < recentMax+20; i++ {
		a.pl.Cue([]netease.Track{{ID: int64(i + 1), Name: fmt.Sprintf("第 %d 首", i+1)}})
		a.notePlay()
	}
	if len(a.recent) != recentMax {
		t.Fatalf("recent holds %d songs, want %d", len(a.recent), recentMax)
	}
	if want := int64(recentMax + 20); a.recent[0].ID != want {
		t.Errorf("recent starts at %d, want the last played, %d", a.recent[0].ID, want)
	}
}

// The songs played last are a playlist of the app's own: the page that shows
// a playlist shows them, playable and all.
func TestRecentIsAPlaylistTheAppShows(t *testing.T) {
	quietRecent(t)
	a := phoneApp(t)
	a.recent = []netease.Track{
		{ID: 1, Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}}},
		{ID: 2, Name: "江南", Artists: []netease.Artist{{Name: "林俊杰"}}},
	}
	a.open(route{page: pagePlaylist, id: recentID})
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if !tt.HasText("最近播放") {
		t.Errorf("the page is not named 最近播放: %v", tt.Texts())
	}
	for _, name := range []string{"晴天", "江南"} {
		if !tt.HasText(name) {
			t.Errorf("the page does not list %q: %v", name, tt.Texts())
		}
	}
	if pl := a.playlists[recentID]; pl == nil || len(pl.Tracks) != 2 {
		t.Errorf("the playlist of the songs played last is %v", pl)
	}
}

// The songs played last come back after a restart.
func TestRecentSurvivesARestart(t *testing.T) {
	quietRecent(t)
	writeRecent([]netease.Track{{ID: 7, Name: "回来的歌"}})
	got := loadRecent()
	if len(got) != 1 || got[0].Name != "回来的歌" {
		t.Fatalf("recent read %v", got)
	}
}
