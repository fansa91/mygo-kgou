package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The row of the song that plays is marked in the list it is listed in: the
// number gives way to the bars, and the name is drawn in the accent. The page
// is not made again when the song changes — the player says so through
// touchShell, which the page does not follow — so the mark has to follow what
// plays itself, or it stays on the song the page was built with.
func TestTheListMarksTheSongThatPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	songs := []netease.Track{aSong(1, "第一首"), aSong(2, "第二首")}
	a.playlists[5] = &netease.Playlist{ID: 5, Name: "歌单", Tracks: songs}
	a.open(route{page: pagePlaylist, id: 5})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasExactText("1") || !tt.HasExactText("2") {
		t.Fatalf("the rows are not numbered: %v", tt.Texts())
	}

	// A click on the first row plays it, as the player's Changed tells.
	a.pl.PlayQueue(songs, 0)
	a.touchShell()
	tt.Frame()
	if tt.HasExactText("1") {
		t.Error("the row of the song that plays still shows its number")
	}
	if !tt.HasExactText("2") {
		t.Error("the row of the song that does not play lost its number")
	}

	// And as the song moves on under the page, as it ends or the bar's next
	// button is pressed.
	a.pl.PlayQueue(songs, 1)
	a.touchShell()
	tt.Frame()
	if !tt.HasExactText("1") {
		t.Error("the row of the song that no longer plays is still marked")
	}
	if tt.HasExactText("2") {
		t.Error("the row of the song that plays now still shows its number")
	}
}
