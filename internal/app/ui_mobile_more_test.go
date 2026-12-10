package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A phone's artist page puts the choice of what it lists in a row of its
// own, where a finger can hit it: the desktop's 24pt segments beside the
// title are too small, and too cramped.
func TestArtistTabsOnAPhone(t *testing.T) {
	old := albumsBy
	albumsBy = func(int64, int, int) ([]netease.AlbumProfile, bool, error) { return nil, false, nil }
	t.Cleanup(func() { albumsBy = old })
	a := phoneApp(t)
	a.settings = defaultSettings()
	d := &artistData{profile: &netease.ArtistProfile{
		Artist: netease.Artist{ID: 12, Name: "陈奕迅"},
		Songs:  []netease.Track{{ID: 1, Name: "富士山下", Duration: 200000}},
	}}
	// The list has been read and is empty: the tab says so once chosen.
	d.albumsPage.loaded = true
	a.artists[12] = d
	a.open(route{page: pageArtist, id: 12})
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if err := tt.Click("专辑"); err != nil {
		t.Fatalf("the page offers no way to its albums: %v", err)
	}
	a.touch()
	tt.Frame()
	if a.artistTab != artistAlbums {
		t.Errorf("choosing 专辑 left the page on tab %d", a.artistTab)
	}
	if !tt.HasText("暂无专辑") {
		t.Errorf("the albums tab says nothing: %v", tt.Texts())
	}
}

// A chart's past numbers come up as a sheet on a phone: the button has no
// menu to drop from it there, so it used to do nothing at all.
func TestChartVolsOnAPhone(t *testing.T) {
	oldSongs, oldVols := rankVolSongs, rankVolumes
	rankVolumes = func(int64) ([]netease.RankVol, error) {
		return []netease.RankVol{{ID: 11, Name: "第 50 期", Date: "12-01"}}, nil
	}
	rankVolSongs = func(int64, int64, string) (*netease.Playlist, error) {
		return &netease.Playlist{ID: 5, Name: "飙升榜"}, nil
	}
	t.Cleanup(func() { rankVolSongs, rankVolumes = oldSongs, oldVols })

	a := phoneApp(t)
	a.settings = defaultSettings()
	a.initRankVols()
	pl := netease.Playlist{ID: 5, Name: "飙升榜", UpdateFreq: "每日更新",
		Tracks: []netease.Track{{ID: 1, Name: "富士山下", Duration: 200000}}}
	a.playlists[5] = &pl
	a.rankVols[5] = []netease.RankVol{{ID: 11, Name: "第 50 期", Date: "12-01"}}
	a.open(route{page: pagePlaylist, id: 5})
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()

	if err := tt.Click("往期"); err != nil {
		t.Fatalf("the chart offers no past numbers: %v", err)
	}
	a.touch()
	tt.Frame()
	// The sheet slides up from the foot: its rows are off screen until it
	// has come.
	advanceFrames(tt, 500*time.Millisecond)
	tt.Frame()
	if !a.rankVolSheet.open.Get() {
		t.Fatal("the button did not bring the numbers up")
	}
	if !tt.HasText("第 50 期 · 12-01") {
		t.Fatalf("the sheet lists nothing: %v", tt.Texts())
	}
	if err := tt.Click("第 50 期 · 12-01"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.rankVolAt[5] != 11 {
		t.Errorf("choosing a number set the chart to %d", a.rankVolAt[5])
	}
	if a.rankVolSheet.open.Get() {
		t.Error("the sheet stayed up after a number was chosen")
	}
}

// The stage's styles are a menu on a desktop, and a phone has none: the
// button in its corner brings a sheet instead.
func TestStageChoicesOnAPhone(t *testing.T) {
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	a.setNowPlaying(true)
	a.setPane(paneStage)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.touch()
	tt.Frame()

	if err := tt.Click("律动效果"); err != nil {
		t.Fatalf("the stage offers no style button: %v", err)
	}
	tt.Frame()
	advanceFrames(tt, 500*time.Millisecond)
	tt.Frame()
	if !a.stageMenuOpen.Get() {
		t.Fatal("the button did not bring the choices up")
	}
	if !tt.HasText("流光（当前）") {
		t.Fatalf("the sheet does not say which style shows: %v", tt.Texts())
	}
	if err := tt.Click("云阶"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.StageStyle != "partita" {
		t.Errorf("choosing 云阶 set the style to %q", a.settings.StageStyle)
	}
}
