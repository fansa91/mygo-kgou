package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

// countText is how many labels of a frame say exactly s.
func countText(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// A tab's own page has no bar over it, and its content does not say its
// name a second time; a page opened from one keeps the bar, which names it
// once and carries its way back.
func TestPhonePagesDoNotRepeatTheirTitle(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(a *app)
	}{
		{"downloads", func(a *app) { a.open(route{page: pageDownloads}) }},
		{"cloud", func(a *app) { a.open(route{page: pageCloud}) }},
		{"local", func(a *app) { a.phoneSelectTab(2) }},
		{"podcasts", func(a *app) { a.open(route{page: pagePodcasts}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := phoneApp(t)
			tc.open(a)
			tt := ui.NewTester(a.view, 390, 844)
			tt.Frame()
			title := a.phoneTitle()
			want := 1
			if tc.name == "local" {
				want = 0
			}
			if n := countText(tt, title); n != want {
				t.Errorf("%q is said %d times, want %d: %v", title, n, want, tt.Texts())
			}
		})
	}
}

// The desktop has no bar over its pages, so it keeps the heading.
func TestDesktopPagesKeepTheirHeading(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageDownloads}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	if n := countText(tt, "下载管理"); n < 1 {
		t.Errorf("the desktop says nothing of the page's name: %v", tt.Texts())
	}
}

// A phone has no file manager: the button on a finished download hands the
// file to another app, and says so.
func TestPhoneDownloadDoneRowShares(t *testing.T) {
	a := phoneApp(t)
	d := a.downloads()
	d.mu.Lock()
	d.log = []*downloadTask{{id: 1, track: netease.Track{ID: 3, Name: "晴天"}, state: dlDone, name: "/sdcard/Music/晴天.flac"}}
	d.mu.Unlock()
	a.open(route{page: pageDownloads})

	var shared string
	old := share
	share = func(o mygo.ShareOptions) error {
		if len(o.Files) == 1 {
			shared = o.Files[0]
		}
		return nil
	}
	t.Cleanup(func() { share = old })

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click("分享"); err != nil {
		t.Fatalf("the row offers no way to share the file: %v", err)
	}
	if shared != "/sdcard/Music/晴天.flac" {
		t.Errorf("shared %q, want the file", shared)
	}
	if tt.HasText("在文件夹中显示") {
		t.Error("a phone is told to show the file in a folder it has no file manager for")
	}
}

// The page tells a phone how to download without a right click.
func TestPhoneDownloadsEmptySaysTheSheet(t *testing.T) {
	a := phoneApp(t)
	a.open(route{page: pageDownloads})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText("在歌曲右侧的「⋯」里选「下载」，或进入多选后一起下载") {
		t.Errorf("the empty page says nothing a phone can do: %v", tt.Texts())
	}
}

// A song of the listener's own, on a phone, is shared rather than revealed
// in a folder the phone does not have.
func TestPhoneLocalSongActionShares(t *testing.T) {
	a := phoneApp(t)
	tr := netease.Track{ID: 1, Name: "晴天", Path: "/sdcard/Music/晴天.mp3"}
	labels := []string{}
	for _, act := range a.songActions(&tr, 0) {
		labels = append(labels, act.label)
	}
	for _, l := range labels {
		if l == "在文件夹中显示" {
			t.Fatalf("a phone is offered %q: %v", l, labels)
		}
	}
	has := false
	for _, l := range labels {
		if l == "分享文件…" {
			has = true
		}
	}
	if !has {
		t.Errorf("no way to share the file: %v", labels)
	}
}

// The desktop keeps the file manager's wording.
func TestDesktopLocalSongActionReveals(t *testing.T) {
	a := newTestApp()
	tr := netease.Track{ID: 1, Name: "晴天", Path: "/Music/晴天.mp3"}
	found := false
	for _, act := range a.songActions(&tr, 0) {
		if act.label == "在文件夹中显示" {
			found = true
		}
	}
	if !found {
		t.Error("the desktop lost the way to show the file in its folder")
	}
}

// A dialog fits a narrow phone: it is never wider than the screen less a
// margin, which the desktop's 340 and 360 did not.
func TestDialogsFitANarrowPhone(t *testing.T) {
	a := phoneApp(t)
	a.naming = nameDialog{open: ui.NewSignal(true), name: ui.NewSignal("深夜循环")}
	tt := ui.NewTester(a.view, 320, 568)
	a.touch()
	tt.Frame()
	if !tt.HasText("新建歌单") {
		t.Fatalf("the dialog is not drawn: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		r, ok := tt.Find(text)
		if !ok {
			continue
		}
		if r.X < -0.5 || r.X+r.W > 320.5 {
			t.Errorf("%q runs off the 320px screen: x=%.1f w=%.1f", text, r.X, r.W)
		}
	}
}

// The local library's group of songs, on a phone, sizes its head like every
// other detail page: the buttons on a row of their own.
func TestPhoneLocalGroupFits(t *testing.T) {
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.setLocal([]local.Track{
		{Path: `C:\晴天.mp3`, Name: "晴天", Artist: "周杰伦", Album: "叶惠美", Length: 4 * time.Second},
	}, 0)
	a.phoneSelectTab(2)
	a.localTab = localTabAlbums
	a.localPick("album:叶惠美\x1f周杰伦")
	tt := ui.NewTester(a.view, 320, 568)
	a.touch()
	tt.Frame()
	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("the group's head has no play button in reach: %v", err)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("the group's head has no way back: %v", err)
	}
}

// Now Playing fills a phone's screen. Built in the window's root it was kept
// between the bars, and the window's own colour showed above and below it as
// two stripes; in the Overlay it reaches every edge, dark under the status
// bar's light icons.
func TestPhoneNowPlayingFillsPastTheBars(t *testing.T) {
	a := phonePlayingApp(t)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	advanceFrames(tt, 700*time.Millisecond)

	img := tt.Image()
	for _, p := range []image.Point{{4, 2}, {4, 440}, {4, 841}} {
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		if lum := (r + g + b) / 3 / 257; lum > 200 {
			t.Errorf("the window shows through at %v: #%02x%02x%02x", p, r/257, g/257, b/257)
		}
	}
}
