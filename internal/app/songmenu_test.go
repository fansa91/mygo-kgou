package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestSongMenuCopies(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1859245776, Hash: "b3a52a7a958bf0aed0ebfba2e9a818b7", Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}, {Name: "小明"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(nil)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	a.touch()
	tt.Frame()

	for _, c := range []struct{ item, want string }{
		{"复制歌名", "宝船"},
		{"复制歌名和歌手", "宝船 - DOUDOU, 小明"},
		{"复制链接", "https://www.kugou.com/song/#hash=B3A52A7A958BF0AED0EBFBA2E9A818B7"},
	} {
		if err := tt.Click("更多"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if copied != c.want {
			t.Errorf("%s copied %q, want %q", c.item, copied, c.want)
		}
	}
}

func TestSongMenuOnRightClick(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "飙升榜", Tracks: []netease.Track{
		{ID: 1, Name: "一张相片", Artists: []netease.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: 2, Hash: "0a69169202de95aaf24a9944ccf0730d", Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, id: 42}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"复制歌名", "复制歌名和歌手", "-", "复制链接", "分享…", "-", "下载", "多选", "-", "听相似的歌", "歌曲成绩单…"}; !slices.Equal(got, want) {
		t.Fatalf("the menu shows %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("复制链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if want := "https://www.kugou.com/song/#hash=0A69169202DE95AAF24A9944CCF0730D"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	if a.pl.Current() != nil {
		t.Error("the right click played the song")
	}
}

// The share action hands the song's name and page to the system share sheet.
func TestSongMenuShares(t *testing.T) {
	real := share
	var got mygo.ShareOptions
	share = func(o mygo.ShareOptions) error { got = o; return nil }
	defer func() { share = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "飙升榜", Tracks: []netease.Track{
		{ID: 2, Hash: "0a69169202de95aaf24a9944ccf0730d", Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, id: 42}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("分享…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if got.Text != "宝船 - DOUDOU" {
		t.Errorf("shared text %q, want %q", got.Text, "宝船 - DOUDOU")
	}
	if want := "https://www.kugou.com/song/#hash=0A69169202DE95AAF24A9944CCF0730D"; got.URL != want {
		t.Errorf("shared URL %q, want %q", got.URL, want)
	}
}

// Where the system has no share sheet, as on Linux, the song's link is
// copied instead and the page says so, rather than the click doing nothing.
func TestSongMenuShareFallsBackToClipboard(t *testing.T) {
	realShare, realCopy := share, copyText
	share = func(mygo.ShareOptions) error { return errors.ErrUnsupported }
	var copied string
	copyText = func(s string) error { copied = s; return nil }
	defer func() { share, copyText = realShare, realCopy }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "飙升榜", Tracks: []netease.Track{
		{ID: 2, Hash: "0a69169202de95aaf24a9944ccf0730d", Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, id: 42}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("分享…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if want := "https://www.kugou.com/song/#hash=0A69169202DE95AAF24A9944CCF0730D"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	if !tt.HasText("这个系统没有分享面板，已复制链接") {
		t.Error("the page does not say the link was copied")
	}
}

// The menu of a list that can be marked starts the select, which turns the
// list's rows into checkboxes and puts the bar over the player; the menu,
// opened again, ends it.
func TestSongMenuSelectsList(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "飙升榜", Tracks: []netease.Track{
		{ID: 1, Name: "一张相片", Artists: []netease.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: 2, Hash: "0a69169202de95aaf24a9944ccf0730d", Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, id: 42}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("多选"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if !a.selecting {
		t.Fatal("the select did not start")
	}
	// The bar over the player is there to mark them all.
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("%v; the bar is not there", err)
	}
	tt.Frame()
	if got := len(a.selected); got != 2 {
		t.Errorf("marked %d songs, want 2", got)
	}
	// And the menu ends the select.
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("退出多选"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if a.selecting {
		t.Error("the select did not end")
	}
}
