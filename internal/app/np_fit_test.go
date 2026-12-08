package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A short phone's Now Playing keeps everything on screen: the cover gives
// way, rather than pushing the transport and the shortcuts under the
// window's bottom edge, where they were neither seen nor tapped.
func TestPhonePlayerFitsAShortScreen(t *testing.T) {
	const w, h = 320, 568
	a := phonePlayingApp(t)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, float32(w), float32(h))
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"随机播放", "上一首", "播放/暂停", "下一首", "循环", "评论按钮", "歌曲列表按钮"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%q is not on the page: %v", label, tt.Texts())
		}
		if r.H < 20 || r.Y+r.H > h {
			t.Errorf("%q is cut off: y=%.1f h=%.1f of %d", label, r.Y, r.H, h)
		}
	}
	// The shortcuts sit above the dots, not level with them.
	pills, ok := tt.Find("评论按钮")
	if !ok {
		t.Fatal("no shortcuts")
	}
	if pills.W < 60 {
		t.Errorf("the shortcut is squeezed to %.1f wide", pills.W)
	}
}
