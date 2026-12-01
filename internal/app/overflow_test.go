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
	tt := ui.NewTester(a.view, w, h)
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
		{"downloads", func(a *app) { a.open(route{page: pageDownloads}) }},
		{"podcasts", func(a *app) { a.open(route{page: pagePodcasts}) }},
		{"ranking", func(a *app) { a.open(route{page: pageRanking, id: 1}) }},
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, id: 1}) }},
		{"nowplaying", func(a *app) {
			a.nowPlaying = true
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
		{"ranking", func(a *app) { a.open(route{page: pageRanking, id: 1}) }},
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, id: 1}) }},
		{"nowplaying", func(a *app) {
			a.nowPlaying = true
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
	tt := ui.NewTester(a.view, w, h)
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
