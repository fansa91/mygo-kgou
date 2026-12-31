package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"io"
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

	// One tap on the picture hides the controls and the words, and another
	// brings them back.
	if err := tt.Click("视频画面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("春日影 (MV)") {
		t.Error("a tap did not hide the controls")
	}
	if _, ok := tt.Find("视频播放进度"); ok {
		t.Error("a tap did not hide the transport")
	}
	if err := tt.Click("视频画面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("春日影 (MV)") {
		t.Error("a second tap did not bring the controls back")
	}
	if _, ok := tt.Find("视频播放进度"); !ok {
		t.Error("a second tap did not bring the transport back")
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

// probeDecoder is a decoder with a length and a seek that remembers where
// it was sent, so a test can see what the page's gestures did. It has no
// sound and shows one still for every frame.
type probeDecoder struct {
	dur    time.Duration
	frames int // -1 for a frame forever
	n      int
	seeks  []time.Duration
	img    image.Image
}

func newProbeDecoder(dur time.Duration, frames int) *probeDecoder {
	img := image.NewRGBA(image.Rect(0, 0, 32, 18))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	return &probeDecoder{dur: dur, frames: frames, img: img}
}

func (d *probeDecoder) Next() (ui.VideoFrame, error) {
	if d.frames >= 0 && d.n >= d.frames {
		return ui.VideoFrame{}, io.EOF
	}
	d.n++
	return ui.VideoFrame{Image: d.img, Duration: 200 * time.Millisecond}, nil
}

func (d *probeDecoder) Rewind() error { d.n = 0; return nil }

func (d *probeDecoder) Seek(at time.Duration) (time.Duration, error) {
	d.seeks = append(d.seeks, at)
	return at, nil
}

func (d *probeDecoder) Duration() time.Duration { return d.dur }

// openProbeVideo opens v on a fresh app with a window of w×h, its player
// built over dec, and returns them once the player is up.
func openProbeVideo(t *testing.T, phone bool, w, h float32, v *netease.Video, dec *probeDecoder) (*app, *ui.Tester, *ui.VideoPlayer) {
	t.Helper()
	videoURL = func(v *netease.Video) (string, error) { return "https://cdn.example/" + v.Hash + ".mp4", nil }
	t.Cleanup(func() { videoURL = netease.VideoURL })
	var p *ui.VideoPlayer
	openVideo = func(string) (*ui.VideoPlayer, error) {
		var err error
		p, err = ui.NewVideoPlayer(dec)
		return p, err
	}
	t.Cleanup(func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } })
	var a *app
	if phone {
		a = phoneApp(t)
	} else {
		a = newTestApp()
		a.open(route{page: pageHome})
	}
	a.settings = defaultSettings()
	a.openVideo(v)
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	return a, tt, a.videoPlayer
}

// One tap on the picture shows or hides the controls; two taps on either
// side step the video back or forward ten seconds and say which.
func TestVideoDoubleTapSeeksEitherWay(t *testing.T) {
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 6, Hash: "H6", Name: "迷星叫", Artist: "MyGO!!!!!", Duration: 60000}
	_, tt, p := openProbeVideo(t, false, 1200, 800, v, dec)
	p.Pause()
	p.Seek(30 * time.Second)
	tt.Frame()
	dec.seeks = nil

	frame, ok := tt.Find("视频画面")
	if !ok {
		t.Fatal("the picture is not on the page")
	}
	pt := ui.Point{X: frame.X + frame.W*0.75, Y: frame.Y + frame.H/2}
	tt.PressButton(pt, 0, 2)
	tt.ReleaseButton(pt, 0)
	tt.Frame()
	if len(dec.seeks) == 0 {
		t.Fatal("double-tapping the right half did not seek")
	}
	if got := dec.seeks[len(dec.seeks)-1]; got < 39*time.Second || got > 41*time.Second {
		t.Errorf("a double tap on the right half sought to %v, want about 40s", got)
	}
	if !tt.HasText("快进 10 秒") {
		t.Errorf("the page does not say it went forward: %v", tt.Texts())
	}

	dec.seeks = nil
	pt = ui.Point{X: frame.X + frame.W*0.25, Y: frame.Y + frame.H/2}
	tt.PressButton(pt, 0, 2)
	tt.ReleaseButton(pt, 0)
	tt.Frame()
	if len(dec.seeks) == 0 {
		t.Fatal("double-tapping the left half did not seek")
	}
	if got := dec.seeks[len(dec.seeks)-1]; got < 29*time.Second || got > 31*time.Second {
		t.Errorf("a double tap on the left half sought to %v, want about 30s", got)
	}
	if !tt.HasText("快退 10 秒") {
		t.Errorf("the page does not say it went back: %v", tt.Texts())
	}
}

// Dragging the progress bar names the time it is heading for over the bar.
func TestVideoDragShowsTargetTime(t *testing.T) {
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 7, Hash: "H7", Name: "迷星叫", Duration: 60000}
	_, tt, p := openProbeVideo(t, false, 1200, 800, v, dec)
	p.Pause()
	p.Seek(0)
	tt.Frame()
	r, ok := tt.Find("视频播放进度")
	if !ok {
		t.Fatal("the progress bar is not on the page")
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.PressButton(pt, 0, 1)
	tt.Frame()
	if !tt.HasText("0:30") {
		t.Errorf("dragging to the middle does not name 0:30: %v", tt.Texts())
	}
	tt.ReleaseButton(pt, 0)
	tt.Frame()
}

// A video that played to its end offers to play again, and Space does.
func TestVideoEndedOffersReplay(t *testing.T) {
	dec := newProbeDecoder(2*time.Second, 1)
	v := &netease.Video{ID: 8, Hash: "H8", Name: "迷星叫", Duration: 2000}
	_, tt, p := openProbeVideo(t, false, 1200, 800, v, dec)
	for i := 0; i < 40 && !p.Ended(); i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if !p.Ended() {
		t.Fatalf("the video did not end: playing=%v position=%v", p.Playing(), p.Position())
	}
	tt.Frame()
	if !tt.HasText("重新播放") {
		t.Errorf("the ended video does not offer to play again: %v", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if p.Ended() || !p.Playing() {
		t.Errorf("Space did not play the ended video again: ended=%v playing=%v", p.Ended(), p.Playing())
	}
}

// An artist's 视频 tab shows cards of the shape coming under its header
// while the first page loads, rather than an empty page.
func TestArtistVideosShowSkeletonWhileLoading(t *testing.T) {
	videosBy = func(int64, int, int) ([]netease.Video, bool, error) { return nil, false, nil }
	defer func() { videosBy = netease.ArtistVideos }()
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
	if _, ok := tt.Find("视频加载中"); !ok {
		t.Errorf("the loading tab has no skeleton: %v", tt.Texts())
	}
	if tt.HasText("暂无视频") {
		t.Error("the loading tab already says there are no videos")
	}

	// Once the page lands the skeleton gives way to the cards.
	d.videos = []netease.Video{{ID: 3, Hash: "H3", Name: "春日影 (MV)", Duration: 245000}}
	d.videosPage = paged{loaded: true}
	a.touch()
	tt.Frame()
	if _, ok := tt.Find("视频加载中"); ok {
		t.Error("the skeleton stays under the loaded videos")
	}
	if !tt.HasText("春日影 (MV)") {
		t.Error("the loaded video card does not show")
	}
}

// A phone's card asks for a video's actions with a long press, in a sheet:
// to play it, to share it, or to copy its name. A desktop card keeps its
// right-click menu.
func TestVideoCardActions(t *testing.T) {
	a := phoneApp(t)
	a.settings = defaultSettings()
	d := &artistData{
		profile: &netease.ArtistProfile{Artist: netease.Artist{ID: 7, Name: "MyGO!!!!!"}},
		videos:  []netease.Video{{ID: 3, Hash: "H3", Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 245000}},
	}
	d.videosPage = paged{loaded: true}
	a.artists[7] = d
	a.artistTab = artistVideos
	a.open(route{page: pageArtist, id: 7})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	holdText(t, tt, "春日影 (MV)")
	if !a.videoSheet.open.Get() {
		t.Fatalf("a long press did not open the video's sheet: %v", tt.Texts())
	}
	if a.route.page != pageArtist {
		t.Fatalf("the long press also opened the video: %+v", a.route)
	}
	for _, label := range []string{"播放", "分享…", "复制歌名和歌手"} {
		if !tt.HasText(label) {
			t.Errorf("the video's sheet does not offer %q: %v", label, tt.Texts())
		}
	}
	v := &netease.Video{ID: 3, Hash: "H3", Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 245000}
	videoURL = func(*netease.Video) (string, error) { return "https://cdn.example/x.mp4", nil }
	defer func() { videoURL = netease.VideoURL }()
	openVideo = func(string) (*ui.VideoPlayer, error) { return testVideoPlayer(t), nil }
	defer func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } }()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settle(tt, func() bool { return a.route.page == pageVideo })
	if a.route.page != pageVideo {
		t.Fatalf("播放 did not open the video: %+v", a.route)
	}

	// A copy puts the name and who made it on the clipboard.
	var copied string
	oldCopy := copyText
	copyText = func(s string) error { copied = s; return nil }
	t.Cleanup(func() { copyText = oldCopy })
	a.openVideoActions(v)
	tt.Frame()
	advanceFrames(tt, 500*time.Millisecond)
	if err := tt.Click("复制歌名和歌手"); err != nil {
		t.Fatal(err)
	}
	if copied != "春日影 (MV) - MyGO!!!!!" {
		t.Errorf("copied %q", copied)
	}
}

// The artist under a video's title opens their page, where the list named
// one; without a name from a list it stays plain text.
func TestVideoArtistOpensArtistPage(t *testing.T) {
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 9, Hash: "H9", Name: "春日影 (MV)", Artist: "MyGO!!!!!", ArtistID: 7, Duration: 245000}
	a, tt, _ := openProbeVideo(t, false, 1200, 800, v, dec)
	if err := tt.Click("MyGO!!!!!"); err != nil {
		t.Fatalf("the artist is not clickable: %v", err)
	}
	tt.Frame()
	if a.route != (route{page: pageArtist, id: 7}) {
		t.Fatalf("the artist opened %+v", a.route)
	}
	if a.videoPlayer != nil {
		t.Error("the video player is still held after leaving the page")
	}
}

// Under the controls, the artist's other videos scroll sideways; one of
// them opens its own page.
func TestVideoRelatedVideos(t *testing.T) {
	related := []netease.Video{
		{ID: 10, Hash: "H10", Name: "迷星叫", Artist: "MyGO!!!!!", ArtistID: 7, Duration: 188000},
		{ID: 11, Hash: "H11", Name: "碧天伴走", Artist: "MyGO!!!!!", ArtistID: 7, Duration: 210000},
	}
	videosBy = func(id int64, limit, offset int) ([]netease.Video, bool, error) {
		if id != 7 {
			t.Errorf("asked for the videos of %d", id)
		}
		return related, false, nil
	}
	defer func() { videosBy = netease.ArtistVideos }()
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 9, Hash: "H9", Name: "春日影 (MV)", Artist: "MyGO!!!!!", ArtistID: 7, Duration: 245000}
	a, tt, _ := openProbeVideo(t, false, 1200, 900, v, dec)
	if !settle(tt, func() bool { return tt.HasText("更多视频") }) {
		t.Fatalf("the related videos did not load: %v", tt.Texts())
	}
	if !tt.HasText("迷星叫") || tt.HasText("春日影 (MV)") == false {
		t.Fatalf("the related row does not show the other videos: %v", tt.Texts())
	}
	if err := tt.Click("迷星叫"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageVideo, id: 10}) {
		t.Fatalf("the related video opened %+v", a.route)
	}
}

// Choosing another quality asks for that stream and plays it from where
// the video was, still playing.
func TestVideoQualitySwitchKeepsPlace(t *testing.T) {
	var hashes []string
	videoURL = func(v *netease.Video) (string, error) {
		hashes = append(hashes, v.Hash)
		return "https://cdn.example/" + v.Hash + ".mp4", nil
	}
	t.Cleanup(func() { videoURL = netease.VideoURL })
	var decs []*probeDecoder
	openVideo = func(string) (*ui.VideoPlayer, error) {
		dec := newProbeDecoder(time.Minute, -1)
		decs = append(decs, dec)
		return ui.NewVideoPlayer(dec)
	}
	t.Cleanup(func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } })
	a := newTestApp()
	a.open(route{page: pageHome})
	a.settings = defaultSettings()
	v := &netease.Video{
		ID: 12, Name: "春日影 (MV)", Artist: "MyGO!!!!!", Duration: 60000,
		Hash: "HD",
		Qualities: []netease.VideoQuality{
			{Label: "1080P", Hash: "FHD"}, {Label: "720P", Hash: "HD"}, {Label: "480P", Hash: "SD"},
		},
	}
	a.openVideo(v)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	old := a.videoPlayer
	old.Pause()
	old.Seek(30 * time.Second)
	tt.Frame()

	if err := tt.Click("清晰度"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("1080P"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if !settle(tt, func() bool { return a.videoPlayer != nil && a.videoPlayer != old }) {
		t.Fatal("the other quality did not open a new player")
	}
	tt.Frame()
	if len(hashes) < 2 || hashes[len(hashes)-1] != "FHD" {
		t.Errorf("asked for streams %v, want the second to be FHD", hashes)
	}
	if len(decs) < 2 {
		t.Fatalf("opened %d players", len(decs))
	}
	last := decs[len(decs)-1]
	if len(last.seeks) == 0 || last.seeks[0] < 29*time.Second || last.seeks[0] > 31*time.Second {
		t.Errorf("the new stream was sought to %v, want about 30s", last.seeks)
	}
	if hashes[0] != "HD" {
		t.Errorf("the page opened %q first, want HD", hashes[0])
	}
}

// On a phone the quality button opens a sheet of the streams.
func TestPhoneVideoQualitySheet(t *testing.T) {
	hashes := make(chan string, 4)
	videoURL = func(v *netease.Video) (string, error) {
		hashes <- v.Hash
		return "https://cdn.example/" + v.Hash + ".mp4", nil
	}
	t.Cleanup(func() { videoURL = netease.VideoURL })
	openVideo = func(string) (*ui.VideoPlayer, error) { return testVideoPlayer(t), nil }
	t.Cleanup(func() { openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) } })
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.openVideo(&netease.Video{
		ID: 13, Name: "春日影 (MV)", Duration: 60000, Hash: "HD",
		Qualities: []netease.VideoQuality{{Label: "1080P", Hash: "FHD"}, {Label: "720P", Hash: "HD"}},
	})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !settle(tt, func() bool { return a.videoPlayer != nil }) {
		t.Fatal("the video did not open")
	}
	tt.Frame()
	<-hashes
	if err := tt.Click("清晰度"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	advanceFrames(tt, 500*time.Millisecond)
	if !tt.HasText("1080P") {
		t.Fatalf("the quality sheet does not list the streams: %v", tt.Texts())
	}
	if err := tt.Click("1080P"); err != nil {
		t.Fatal(err)
	}
	if !settle(tt, func() bool { return len(hashes) > 0 }) {
		t.Fatal("choosing a quality did not ask for its stream")
	}
	if got := <-hashes; got != "FHD" {
		t.Errorf("asked for %q, want FHD", got)
	}
}

// Escape leaves a video page on a desktop, as the back button does.
func TestVideoEscapeLeavesDesktopPage(t *testing.T) {
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 14, Hash: "H14", Name: "春日影 (MV)", Duration: 60000}
	a, tt, _ := openProbeVideo(t, false, 1200, 800, v, dec)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("Escape left the video page for %+v", a.route)
	}
	if a.videoPlayer != nil {
		t.Error("the player is still held after Escape left the page")
	}
}

// In the light theme the video page's bars wear its dark colors: the phone's
// return bar and the desktop's top edge do not sit white over the picture.
func TestVideoPageBarsWearDarkInLightTheme(t *testing.T) {
	dec := newProbeDecoder(time.Minute, -1)
	v := &netease.Video{ID: 15, Hash: "H15", Name: "春日影 (MV)", Duration: 60000}
	_, tt, _ := openProbeVideo(t, true, 390, 844, v, dec)
	img := tt.Image()
	if img == nil {
		t.Fatal("no picture to read")
	}
	r, g, b, _ := img.At(6, 8).RGBA()
	if r>>8 > 60 || g>>8 > 60 || b>>8 > 70 {
		t.Errorf("the phone's bar over the video page is still light: rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}

	// The desktop's top edge over the page wears the same black.
	_, dt, _ := openProbeVideo(t, false, 1200, 800, &netease.Video{ID: 16, Hash: "H16", Name: "迷星叫", Duration: 60000}, newProbeDecoder(time.Minute, -1))
	dimg := dt.Image()
	if dimg == nil {
		t.Fatal("no desktop picture to read")
	}
	r, g, b, _ = dimg.At(600, 8).RGBA()
	if r>>8 > 80 || g>>8 > 80 || b>>8 > 90 {
		t.Errorf("the desktop's top edge over the video page is still light: rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}
