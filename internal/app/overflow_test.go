package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

// phoneFits checks that every label of a page lands within the screen's
// width. A page whose content is wider than the phone pushes its text off
// the edge, which is easy to do with the desktop's fixed widths and easy
// to miss until a narrow device shows it.
func phoneFits(t *testing.T, a *app, w, h int, paged ...bool) {
	t.Helper()
	tt := ui.NewTester(a.view, float32(w), float32(h))
	tt.Frame()
	for _, text := range tt.Texts() {
		r, ok := tt.Find(text)
		if !ok {
			continue
		}
		// A PageView keeps its neighbouring page to the right, off screen.
		// Its labels are not overflow: they belong to the page a swipe
		// would bring in.
		if len(paged) > 0 && paged[0] && r.X >= float32(w)-0.5 {
			continue
		}
		if r.X < -0.5 || r.X+r.W > float32(w)+0.5 {
			t.Errorf("%q runs off the %dpx screen: x=%.1f width=%.1f", text, w, r.X, r.W)
		}
	}
}

// pageSizes are the viewports every page is checked against. The first is
// the narrowest phone still in common use; the last three are where the
// layout changes: a short landscape phone, a small iPad and a large one.
// A desktop's narrowest window is checked separately, in TestDesktopPagesFit.
var pageSizes = []struct {
	name       string
	w, h       int
	phoneShell bool
}{
	{"phone-320x568", 320, 568, true},
	{"phone-390x844", 390, 844, true},
	{"phone-landscape-844x390", 844, 390, true},
	{"tablet-768x1024", 768, 1024, true},
	{"tablet-1194x834", 1194, 834, true},
	{"desktop-880x600", 880, 600, false},
}

// TestPhonePagesFit checks the pages at the narrowest common phone width.
// The shell's pages keep the desktop's fixed widths, so without the
// phone-specific sizing they put the FM song and Now Playing's pane off
// the screen. Every viewport in pageSizes runs the same set of pages.
func TestPhonePagesFit(t *testing.T) {
	paged := map[string]bool{"nowplaying": true}
	cases := []struct {
		name string
		open func(a *app)
	}{
		{"home", func(a *app) {}},
		{"search", func(a *app) { a.phoneSelectTab(1) }},
		{"local", func(a *app) { a.phoneSelectTab(2) }},
		{"localArtists", func(a *app) {
			a.settings = defaultSettings()
			a.setLocal([]local.Track{
				{Path: `C:\晴天.mp3`, Name: "晴天", Artist: "周杰伦", Album: "叶惠美", Length: 4 * time.Second},
				{Path: `C:\七里香.flac`, Name: "七里香", Artist: "周杰伦", Album: "七里香", Length: 5 * time.Second},
				{Path: `C:\江南.flac`, Name: "江南", Artist: "林俊杰", Album: "第二天堂", Length: 4 * time.Second},
			}, 0)
			a.phoneSelectTab(2)
			a.localTab = localTabArtists
		}},
		{"localAlbums", func(a *app) {
			a.settings = defaultSettings()
			a.setLocal([]local.Track{
				{Path: `C:\晴天.mp3`, Name: "晴天", Artist: "周杰伦", Album: "叶惠美", Length: 4 * time.Second},
				{Path: `C:\七里香.flac`, Name: "七里香", Artist: "周杰伦", Album: "七里香", Length: 5 * time.Second},
			}, 0)
			a.phoneSelectTab(2)
			a.localTab = localTabAlbums
		}},
		{"settings", func(a *app) { a.phoneSelectTab(3) }},
		{"daily", func(a *app) { a.open(route{page: pageDaily}) }},
		{"charts", func(a *app) { a.open(route{page: pageCharts}) }},
		{"fm", func(a *app) { a.open(route{page: pageFM}) }},
		{"cloud", func(a *app) { a.open(route{page: pageCloud}) }},
		{"downloads", func(a *app) {
			// A download on its way and one finished: the progress bar and
			// the buttons at the end of a row are what a phone's width has
			// to hold.
			d := a.downloads()
			d.mu.Lock()
			d.log = []*downloadTask{
				{id: 1, track: netease.Track{ID: 3, Name: "晴天", Artists: []netease.Artist{{ID: 1, Name: "周杰伦"}}}, state: dlRunning, got: 30 << 20, total: 92 << 20, level: "lossless"},
				{id: 2, track: netease.Track{ID: 4, Name: "稻香", Artists: []netease.Artist{{ID: 1, Name: "周杰伦"}}}, state: dlDone, level: "lossless", name: "周杰伦 - 稻香.flac"},
			}
			d.mu.Unlock()
			a.open(route{page: pageDownloads})
		}},
		{"podcasts", func(a *app) { a.open(route{page: pagePodcasts}) }},
		{"podcast", func(a *app) {
			// The detail page's head: a cover, a name that wraps and the
			// two buttons under it.
			a.podcasts[9] = &podcastData{podcast: &netease.Podcast{
				ID: 9, Name: "故事FM：用你的声音讲述你的故事",
				DJ: netease.User{UserID: 3, Nickname: "寇爱哲"}, ProgramCount: 800, SubCount: 120000,
				Description: "一档亲历者自述真实故事的节目，每周更新。",
			}}
			a.open(route{page: pagePodcast, id: 9})
		}},
		{"localAlbum", func(a *app) {
			a.settings = defaultSettings()
			a.setLocal([]local.Track{
				{Path: `C:\晴天.mp3`, Name: "晴天", Artist: "周杰伦", Album: "叶惠美", Length: 4 * time.Second},
				{Path: `C:\以父之名.mp3`, Name: "以父之名", Artist: "周杰伦", Album: "叶惠美", Length: 5 * time.Second},
			}, 0)
			a.phoneSelectTab(2)
			a.localTab = localTabAlbums
			a.localPick("album:叶惠美\x1f周杰伦")
		}},
		{"mine", func(a *app) {
			// The account home, with both lists read and the control that
			// switches between them: the widest thing a phone puts across
			// its width above a grid.
			a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
			a.mine = []netease.Playlist{{ID: 1, Name: "我做的第一张歌单"}, {ID: 2, Name: "通勤路上"}}
			a.saved = []netease.Playlist{{ID: 3, Name: "别人做的歌单"}}
			a.mineLoaded = true
			a.phoneSelectTab(3)
		}},
		{"ranking", func(a *app) {
			// The record's rows: a phone lays them out as two lines, where
			// the desktop's four columns of fixed widths do not fit.
			tr := netease.Track{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}}
			a.rankingTrack = tr
			a.ranking = &netease.Ranking{Song: tr, Title: "跨平台成绩",
				Platforms: []netease.RankingPlatform{
					{Name: "酷狗音乐", Rank: 3, Times: 12, Last: "2026-11-30"},
					{Name: "网易云音乐", Rank: 40, Times: 2, Last: "2026-11-20"},
				},
			}
			a.open(route{page: pageRanking, id: 1})
		}},
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, id: 1}) }},
		{"artist", func(a *app) {
			// The widest head a phone draws: a photo, a two-line name, a
			// row of three buttons and the four tabs beside the title.
			a.artists[12] = &artistData{profile: &netease.ArtistProfile{
				Artist:    netease.Artist{ID: 12, Name: "陈奕迅"},
				BriefDesc: "香港男歌手、演员，生于香港，籍贯广东东莞。",
				MusicSize: 1200, AlbumSize: 64,
				Songs: []netease.Track{
					{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
					{ID: 2, Name: "浮夸", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
				},
			}}
			a.open(route{page: pageArtist, id: 12})
		}},
		{"artistAlbums", func(a *app) {
			d := &artistData{profile: &netease.ArtistProfile{
				Artist: netease.Artist{ID: 12, Name: "陈奕迅"}, MusicSize: 1200,
			}}
			d.albums = []netease.AlbumProfile{
				{Album: netease.Album{ID: 1, Name: "认了吧"}, Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}},
				{Album: netease.Album{ID: 2, Name: "U87"}},
			}
			d.albumsPage.loaded = true
			a.artists[12] = d
			a.artistTab = artistAlbums
			a.open(route{page: pageArtist, id: 12})
		}},
		{"album", func(a *app) {
			a.albums[7] = &albumData{album: &netease.AlbumProfile{
				Album:       netease.Album{ID: 7, Name: "认了吧"},
				Artists:     []netease.Artist{{ID: 12, Name: "陈奕迅"}},
				Description: "陈奕迅的国语专辑，收录十首。",
				PublishTime: 1170000000000,
				Songs: []netease.Track{
					{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
				},
			}}
			a.open(route{page: pageAlbum, id: 7})
		}},
		{"nowplaying", func(a *app) {
			a.setNowPlaying(true)
			a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
			a.pl.SetLyrics(nil)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
		}},
	}
	for _, size := range pageSizes {
		if !size.phoneShell {
			continue // desktops are covered by TestDesktopPagesFit
		}
		for _, tc := range cases {
			t.Run(size.name+"/"+tc.name, func(t *testing.T) {
				a := phoneApp(t)
				tc.open(a)
				phoneFits(t, a, size.w, size.h, paged[tc.name])
			})
		}
	}
}

// TestDesktopPagesFit checks the same pages at the narrowest desktop
// window. The desktop keeps its sidebar, so its content area is smaller
// than the window; this is where a fixed width is most likely to overflow.
func TestDesktopPagesFit(t *testing.T) {
	paged := map[string]bool{"nowplaying": true}
	cases := []struct {
		name string
		open func(a *app)
	}{
		{"home", func(a *app) {}},
		{"daily", func(a *app) { a.open(route{page: pageDaily}) }},
		{"charts", func(a *app) { a.open(route{page: pageCharts}) }},
		{"fm", func(a *app) { a.open(route{page: pageFM}) }},
		{"podcasts", func(a *app) { a.open(route{page: pagePodcasts}) }},
		{"mine", func(a *app) {
			// The account home, with both lists read and the control that
			// switches between them: the widest thing a phone puts across
			// its width above a grid.
			a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
			a.mine = []netease.Playlist{{ID: 1, Name: "我做的第一张歌单"}, {ID: 2, Name: "通勤路上"}}
			a.saved = []netease.Playlist{{ID: 3, Name: "别人做的歌单"}}
			a.mineLoaded = true
			a.phoneSelectTab(3)
		}},
		{"ranking", func(a *app) {
			// The record's rows: a phone lays them out as two lines, where
			// the desktop's four columns of fixed widths do not fit.
			tr := netease.Track{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}}
			a.rankingTrack = tr
			a.ranking = &netease.Ranking{Song: tr, Title: "跨平台成绩",
				Platforms: []netease.RankingPlatform{
					{Name: "酷狗音乐", Rank: 3, Times: 12, Last: "2026-11-30"},
					{Name: "网易云音乐", Rank: 40, Times: 2, Last: "2026-11-20"},
				},
			}
			a.open(route{page: pageRanking, id: 1})
		}},
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, id: 1}) }},
		{"artist", func(a *app) {
			// The widest head a phone draws: a photo, a two-line name, a
			// row of three buttons and the four tabs beside the title.
			a.artists[12] = &artistData{profile: &netease.ArtistProfile{
				Artist:    netease.Artist{ID: 12, Name: "陈奕迅"},
				BriefDesc: "香港男歌手、演员，生于香港，籍贯广东东莞。",
				MusicSize: 1200, AlbumSize: 64,
				Songs: []netease.Track{
					{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
					{ID: 2, Name: "浮夸", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
				},
			}}
			a.open(route{page: pageArtist, id: 12})
		}},
		{"artistAlbums", func(a *app) {
			d := &artistData{profile: &netease.ArtistProfile{
				Artist: netease.Artist{ID: 12, Name: "陈奕迅"}, MusicSize: 1200,
			}}
			d.albums = []netease.AlbumProfile{
				{Album: netease.Album{ID: 1, Name: "认了吧"}, Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}},
				{Album: netease.Album{ID: 2, Name: "U87"}},
			}
			d.albumsPage.loaded = true
			a.artists[12] = d
			a.artistTab = artistAlbums
			a.open(route{page: pageArtist, id: 12})
		}},
		{"album", func(a *app) {
			a.albums[7] = &albumData{album: &netease.AlbumProfile{
				Album:       netease.Album{ID: 7, Name: "认了吧"},
				Artists:     []netease.Artist{{ID: 12, Name: "陈奕迅"}},
				Description: "陈奕迅的国语专辑，收录十首。",
				PublishTime: 1170000000000,
				Songs: []netease.Track{
					{ID: 1, Name: "富士山下", Artists: []netease.Artist{{ID: 12, Name: "陈奕迅"}}, Duration: 200000},
				},
			}}
			a.open(route{page: pageAlbum, id: 7})
		}},
		{"nowplaying", func(a *app) {
			a.setNowPlaying(true)
			a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
			a.pl.SetLyrics(nil)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
		}},
	}
	for _, size := range pageSizes {
		if size.phoneShell {
			continue
		}
		for _, tc := range cases {
			t.Run(size.name+"/"+tc.name, func(t *testing.T) {
				a := newTestApp()
				a.route = route{page: pageHome}
				tc.open(a)
				desktopFits(t, a, size.w, size.h, paged[tc.name])
			})
		}
	}
}

// desktopFits checks that every label of a page lands within the window.
// The sidebar legitimately occupies the left strip, so the boundary here
// is the window edge, not the content area — the same test phoneFits uses.
func desktopFits(t *testing.T, a *app, w, h int, paged bool) {
	t.Helper()
	tt := ui.NewTester(a.view, float32(w), float32(h))
	tt.Frame()
	for _, text := range tt.Texts() {
		r, ok := tt.Find(text)
		if !ok {
			continue
		}
		// Now Playing keeps a second, off-screen page to the right.
		if paged && r.X >= float32(w)-0.5 {
			continue
		}
		if r.X < -0.5 || r.X+r.W > float32(w)+0.5 {
			t.Errorf("%q runs off the %dx%d window: x=%.1f width=%.1f", text, w, h, r.X, r.W)
		}
	}
}
