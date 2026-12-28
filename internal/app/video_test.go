package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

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
