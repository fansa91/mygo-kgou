package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	myvideo "github.com/egoist/mygo/ui/video"

	"netease-music-mygo/internal/netease"
)

// testVideoPlayer makes a player that needs no system media framework: a
// GIF of two long frames, which the Tester drives as it does a video.
func testVideoPlayer(t *testing.T) *ui.VideoPlayer {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	frames := make([]*image.Paletted, 2)
	for i := range frames {
		f := image.NewPaletted(image.Rect(0, 0, 32, 18), pal)
		for x := range 32 {
			f.SetColorIndex(x, 9, uint8(i))
		}
		frames[i] = f
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: frames, Delay: []int{500, 500}}); err != nil {
		t.Fatal(err)
	}
	dec, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p, err := ui.NewVideoPlayer(dec)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// An artist's 视频 tab asks KuGou for their videos, and a video opens its
// page, plays, pauses with Space, and stops as the page is left.
func TestArtistVideosOpenAndPlay(t *testing.T) {
	asked := make(chan [3]int64, 4)
	videosBy = func(id int64, limit, offset int) ([]netease.Video, bool, error) {
		asked <- [3]int64{id, int64(limit), int64(offset)}
		return nil, false, nil
	}
	defer func() { videosBy = netease.ArtistVideos }()
	srcAt := make(chan string, 2)
	videoURL = func(v *netease.Video) (string, error) {
		srcAt <- v.Hash
		return "https://cdn.example/" + v.Hash + ".mp4", nil
	}
	defer func() { videoURL = netease.VideoURL }()
	var opened []string
	openVideo = func(url string) (*ui.VideoPlayer, error) {
		opened = append(opened, url)
		return testVideoPlayer(t), nil
	}
	defer func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } }()

	a := newTestApp()
	a.settings = defaultSettings()
	d := &artistData{profile: &netease.ArtistProfile{Artist: netease.Artist{ID: 7, Name: "MyGO!!!!!"}}}
	a.artists[7] = d
	a.open(route{page: pageArtist, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	if err := tt.Click("视频"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case got := <-asked:
		if got != [3]int64{7, albumsPage, 0} {
			t.Fatalf("asked for videos of %d, %d at a time, from %d", got[0], got[1], got[2])
		}
	case <-time.After(time.Second):
		t.Fatal("the videos were not asked for")
	}

	// What arrives is shown as a card.
	d.videos = []netease.Video{{ID: 3, Hash: "HASH3", Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 245000}}
	d.videosPage = paged{loaded: true}
	a.touch()
	tt.Frame()
	if !tt.HasText("春日影 (MV)") || !tt.HasText("4:05") {
		t.Fatal("the video card does not show its title and length")
	}
	if err := tt.Click("春日影 (MV)"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageVideo, id: 3}) {
		t.Fatalf("the video opened %+v", a.route)
	}
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	if got := <-srcAt; got != "HASH3" {
		t.Errorf("asked for the stream of %q", got)
	}
	if len(opened) != 1 || opened[0] != "https://cdn.example/HASH3.mp4" {
		t.Errorf("opened %q", opened)
	}
	if !tt.HasText("春日影 (MV)") || !tt.HasText("MyGO!!!!! · 4:05") {
		t.Error("the video page does not show the video's name and length")
	}
	p := a.videoPlayer

	// Space holds the video and lets it play again.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if p.Playing() {
		t.Error("Space did not pause the video")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !p.Playing() {
		t.Error("Space did not play the video again")
	}

	// A tap on the picture does the same, where there is no keyboard.
	if err := tt.Click("视频画面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.Playing() {
		t.Error("tapping the picture did not pause the video")
	}
	if err := tt.Click("视频画面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !p.Playing() {
		t.Error("tapping the picture did not play the video again")
	}

	// Leaving stops the player.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageArtist {
		t.Fatalf("back went to %+v", a.route)
	}
	if a.videoPlayer != nil {
		t.Error("the player is still held after the page closed")
	}
	if p.Playing() {
		t.Error("the video is still playing after the page closed")
	}
}

// A video an event shares shows as a card that opens the video page, rather
// than saying it cannot be watched.
func TestEventVideoOpensTheVideo(t *testing.T) {
	videoURL = func(*netease.Video) (string, error) { return "https://cdn.example/event.mp4", nil }
	defer func() { videoURL = netease.VideoURL }()
	openVideo = func(string) (*ui.VideoPlayer, error) { return testVideoPlayer(t), nil }
	defer func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.artists[7] = &artistData{
		profile: &netease.ArtistProfile{Artist: netease.Artist{ID: 7, Name: "MyGO!!!!!"}, AccountID: 70},
		events: []netease.Event{{
			ID: 1, Time: time.Now().UnixMilli(), User: netease.User{Nickname: "MyGO!!!!!"},
			Content: netease.EventContent{Video: &netease.Video{ID: 9, Name: "现场片段", Duration: 63000}},
		}},
		eventsPage: paged{loaded: true},
	}
	a.open(route{page: pageArtist, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	if err := tt.Click("动态"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("暂不支持在应用内观看") {
		t.Error("the event still says the video cannot be watched")
	}
	if !tt.HasText("现场片段") {
		t.Fatal("the event does not show the video")
	}
	if err := tt.Click("现场片段"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageVideo, id: 9}) {
		t.Fatalf("the event video opened %+v", a.route)
	}
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the event video did not open")
	}
}

// A system without a media framework, or a stream KuGou serves nowhere, is
// said in words the listener can act on.
func TestVideoPageSaysWhyItCannotPlay(t *testing.T) {
	videoURL = func(*netease.Video) (string, error) { return "https://cdn.example/x.mp4", nil }
	defer func() { videoURL = netease.VideoURL }()
	openVideo = func(string) (*ui.VideoPlayer, error) { return nil, myvideo.ErrUnsupported }
	defer func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.videoCur = &netease.Video{ID: 4, Name: "不能播的视频"}
	a.open(route{page: pageVideo, id: 4})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !settle(tt, func() bool { return tt.HasText("当前设备暂不支持在应用内播放视频") }) {
		t.Fatal("the page does not say the system cannot play videos")
	}
	if tt.HasText("正在加载视频…") {
		t.Error("the loading note stays under the error")
	}
}

// phoneVideo opens a video on a phone's window, with a player the Tester
// drives, and returns the app, its window, the player and how many times the
// stream was asked for.
func phoneVideo(t *testing.T, w, h float32) (*app, *ui.Tester, *ui.VideoPlayer, *int) {
	t.Helper()
	asked := 0
	videoURL = func(v *netease.Video) (string, error) {
		asked++
		return "https://cdn.example/" + v.Hash + ".mp4", nil
	}
	t.Cleanup(func() { videoURL = netease.VideoURL })
	openVideo = func(string) (*ui.VideoPlayer, error) { return testVideoPlayer(t), nil }
	t.Cleanup(func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } })
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.openVideo(&netease.Video{ID: 3, Hash: "H3", Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 245000})
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	return a, tt, a.videoPlayer, &asked
}

// insideWindow finds what s labels or shows and checks it lies in the window.
func insideWindow(t *testing.T, tt *ui.Tester, s string, w, h float32) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("%q is not on the page: %v", s, tt.Texts())
	}
	if r.X < -0.5 || r.Y < -0.5 || r.X+r.W > w+0.5 || r.Y+r.H > h+0.5 {
		t.Errorf("%q at %v runs out of the %.0f×%.0f window", s, r, w, h)
	}
	return r
}

// A video on a phone keeps to the window: the picture takes the width with
// 16:9 above the words on an upright phone, and moves beside the words on
// one held on its side, where stacking them ran the transport off the foot
// of the screen.
func TestPhoneVideoFitsTheWindow(t *testing.T) {
	_, tt, _, _ := phoneVideo(t, 390, 844)
	// As on a notched phone: the status bar above, the home indicator below.
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Frame()

	frame := insideWindow(t, tt, "视频画面", 390, 844)
	if ratio := frame.W / frame.H; ratio < 1.74 || ratio > 1.82 {
		t.Errorf("the picture is %.2f:1, not 16:9: %v", ratio, frame)
	}
	if frame.W < 390-33 || frame.W > 390-31 {
		t.Errorf("the picture is %.0f wide on a 390 phone: %v", frame.W, frame)
	}
	play := insideWindow(t, tt, "播放/暂停", 390, 844)
	if play.Y <= frame.Y+frame.H {
		t.Errorf("the transport at %v is not under the picture %v", play, frame)
	}
	insideWindow(t, tt, "视频播放进度", 390, 844)
	insideWindow(t, tt, "全屏播放", 390, 844)

	// On its side: the picture is beside the words, and everything fits the
	// short 390-tall screen.
	tt.Resize(844, 390)
	tt.Frame()
	tt.Frame()
	frame = insideWindow(t, tt, "视频画面", 844, 390)
	if ratio := frame.W / frame.H; ratio < 1.74 || ratio > 1.82 {
		t.Errorf("on its side the picture is %.2f:1: %v", ratio, frame)
	}
	play = insideWindow(t, tt, "播放/暂停", 844, 390)
	if play.X <= frame.X+frame.W {
		t.Errorf("the transport at %v is not beside the picture %v", play, frame)
	}
	title := insideWindow(t, tt, "春日影 (MV)", 844, 390)
	if title.X <= frame.X+frame.W {
		t.Errorf("the title at %v is not beside the picture %v", title, frame)
	}
	insideWindow(t, tt, "视频播放进度", 844, 390)
}

// settleFull lets the page's bounds animation, which follows the shell's
// bars out and back, finish.
func settleFull(tt *ui.Tester) {
	tt.Frame()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

// A phone gives a video the whole screen: the shell's bars and the system's
// stand aside, the video keeps playing, and everything comes back when full
// screen is left, Escape is pressed, or the page is left.
func TestPhoneVideoFullScreen(t *testing.T) {
	type barCall struct {
		style  mygo.BarStyle
		hidden bool
	}
	var bars []barCall
	oldBars := setSystemBars
	setSystemBars = func(style mygo.BarStyle, hidden bool) { bars = append(bars, barCall{style, hidden}) }
	t.Cleanup(func() { setSystemBars = oldBars })
	var immersive []bool
	oldImm := setImmersive
	setImmersive = func(on bool) { immersive = append(immersive, on) }
	t.Cleanup(func() { setImmersive = oldImm })

	a, tt, p, asked := phoneVideo(t, 390, 844)
	if !tt.HasText("首页") || !tt.HasExactText("视频") {
		t.Fatal("the phone's bars are not shown before full screen")
	}
	if err := tt.Click("全屏播放"); err != nil {
		t.Fatal(err)
	}
	settleFull(tt)
	if !a.videoIsFull() {
		t.Fatal("全屏播放 did not take the screen")
	}
	if tt.HasText("首页") || tt.HasExactText("视频") {
		t.Errorf("the shell's bars still show in full screen: %v", tt.Texts())
	}
	if !tt.HasText("退出全屏") || tt.HasText("全屏播放") {
		t.Error("the transport does not offer to leave full screen")
	}
	insideWindow(t, tt, "视频播放进度", 390, 844)
	insideWindow(t, tt, "退出全屏", 390, 844)
	if len(bars) != 1 || bars[0].style != mygo.BarStyleLight || !bars[0].hidden {
		t.Errorf("full screen did not hide the system bars with light icons: %+v", bars)
	}
	if len(immersive) != 1 || !immersive[0] {
		t.Errorf("full screen did not take away the native title bar: %v", immersive)
	}
	if a.videoPlayer != p || !p.Playing() {
		t.Error("going full screen reloaded or stopped the video")
	}
	if *asked != 1 {
		t.Errorf("the stream was asked for %d times, want once", *asked)
	}

	// Leaving full screen puts the bars and the title bar back.
	if err := tt.Click("退出全屏"); err != nil {
		t.Fatal(err)
	}
	settleFull(tt)
	if a.videoIsFull() {
		t.Fatal("退出全屏 did not leave full screen")
	}
	if !tt.HasText("首页") || !tt.HasExactText("视频") {
		t.Error("the shell's bars did not come back")
	}
	if len(bars) != 2 || bars[1].style != mygo.BarStyleAuto || bars[1].hidden {
		t.Errorf("leaving full screen did not restore the system bars: %+v", bars)
	}
	if len(immersive) != 2 || immersive[1] {
		t.Errorf("leaving full screen did not restore the native title bar: %v", immersive)
	}

	// Escape leaves full screen before the page.
	if err := tt.Click("全屏播放"); err != nil {
		t.Fatal(err)
	}
	settleFull(tt)
	tt.Key(0, ui.KeyEscape)
	settleFull(tt)
	if a.videoIsFull() {
		t.Fatal("Escape did not leave full screen")
	}
	if a.route.page != pageVideo {
		t.Errorf("Escape left the page as well: %+v", a.route)
	}

	// Leaving the page while full screen goes back to the tab below, with
	// the bars restored.
	if err := tt.Click("全屏播放"); err != nil {
		t.Fatal(err)
	}
	settleFull(tt)
	a.back()
	tt.Frame()
	if a.videoIsFull() {
		t.Error("the page left full screen behind")
	}
	if a.route.page != pageHome {
		t.Fatalf("back went to %+v", a.route)
	}
	if a.videoPlayer != nil {
		t.Error("the player is still held after the page closed")
	}
	if len(bars) == 0 || bars[len(bars)-1].hidden || bars[len(bars)-1].style != mygo.BarStyleAuto {
		t.Errorf("the system bars were not restored after the page closed: %+v", bars)
	}
	if len(immersive) == 0 || immersive[len(immersive)-1] {
		t.Errorf("the native title bar was not restored after the page closed: %v", immersive)
	}
}

// A short desktop window fits the video: the picture gives up width for
// height so that the title and transport stay on the page.
func TestVideoFitsAShortWindow(t *testing.T) {
	videoURL = func(v *netease.Video) (string, error) { return "https://cdn.example/" + v.Hash + ".mp4", nil }
	t.Cleanup(func() { videoURL = netease.VideoURL })
	openVideo = func(string) (*ui.VideoPlayer, error) { return testVideoPlayer(t), nil }
	t.Cleanup(func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } })

	a := newTestApp()
	a.settings = defaultSettings()
	a.videoCur = &netease.Video{ID: 5, Hash: "H5", Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 245000}
	a.open(route{page: pageVideo, id: 5})
	tt := ui.NewTester(a.view, 1200, 420)
	tt.Frame()
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	frame := insideWindow(t, tt, "视频画面", 1200, 420)
	if frame.W >= 1180 {
		t.Errorf("the picture kept its 1180 width in a 420-tall window: %v", frame)
	}
	insideWindow(t, tt, "播放/暂停", 1200, 420)
	insideWindow(t, tt, "视频播放进度", 1200, 420)
	insideWindow(t, tt, "春日影 (MV)", 1200, 420)
}
