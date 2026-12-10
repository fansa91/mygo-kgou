package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// albumWithSongs is the album the tests below are served.
func albumWithSongs() *netease.AlbumProfile {
	return &netease.AlbumProfile{
		Album:   netease.Album{ID: 7, Name: "演示专辑"},
		Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}},
		Songs: []netease.Track{
			{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
			{ID: 2, Name: "浮夸", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
		},
	}
}

// An album's page shows its songs once they load, and the singer's name in
// its header opens their page: the album names them by number too, not by
// name alone.
func TestAlbumPageShowsItsSongs(t *testing.T) {
	asked := make(chan int64, 4)
	albumDetail = func(id int64) (*netease.AlbumProfile, error) {
		asked <- id
		return albumWithSongs(), nil
	}
	defer func() { albumDetail = netease.AlbumDetail }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.open(route{page: pageAlbum, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()

	select {
	case id := <-asked:
		if id != 7 {
			t.Fatalf("asked for the album %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("the album wasn't asked for")
	}
	// The songs come back on the window's own thread: the tester frames until
	// they have, and the skeleton gives way to them.
	if !settle(tt, func() bool { return tt.HasText("富士山下") }) {
		t.Fatal("the album page does not show the songs that arrived")
	}
	for _, want := range []string{"演示专辑", "浮夸"} {
		if !tt.HasText(want) {
			t.Errorf("the album page does not show %q", want)
		}
	}

	// The singer's name opens their page.
	if err := tt.Click("陈奕迅"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageArtist, id: 12}) {
		t.Errorf("the singer's name opened %+v", a.route)
	}
}

// An album that fails to load says so, and a retry asks again.
func TestAlbumPageAsksAgainWhenItFails(t *testing.T) {
	asked := make(chan int64, 4)
	albumDetail = func(id int64) (*netease.AlbumProfile, error) {
		asked <- id
		return nil, errors.New("offline")
	}
	defer func() { albumDetail = netease.AlbumDetail }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.open(route{page: pageAlbum, id: 9})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	select {
	case <-asked:
	case <-time.After(time.Second):
		t.Fatal("the album wasn't asked for")
	}
	if !settle(tt, func() bool { return tt.HasText("专辑加载失败") }) {
		t.Fatal("the page does not say the album failed to load")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	select {
	case <-asked:
	case <-time.After(time.Second):
		t.Error("the retry did not ask again")
	}
}

// An album fetched once is not asked for again: opening its page again shows
// what came back, without a skeleton and without another request.
func TestAlbumPageRemembersWhatItFetched(t *testing.T) {
	asked := make(chan int64, 4)
	albumDetail = func(id int64) (*netease.AlbumProfile, error) {
		asked <- id
		return albumWithSongs(), nil
	}
	defer func() { albumDetail = netease.AlbumDetail }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.open(route{page: pageAlbum, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	select {
	case <-asked:
	case <-time.After(time.Second):
		t.Fatal("the album wasn't asked for")
	}
	if !settle(tt, func() bool { return tt.HasText("富士山下") }) {
		t.Fatal("the album page does not show the songs that arrived")
	}

	// Away, and back to it.
	a.open(route{page: pageHome})
	a.touch()
	tt.Frame()
	a.open(route{page: pageAlbum, id: 7})
	a.touch()
	tt.Frame()
	if !tt.HasText("富士山下") {
		t.Error("the album page shows nothing coming back to it")
	}
	select {
	case id := <-asked:
		t.Errorf("asked for the album %d again", id)
	case <-time.After(100 * time.Millisecond):
	}
}
