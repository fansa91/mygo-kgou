package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// npPhone is a phone showing Now Playing at one of the sizes and system
// bars real phones have: the status bar above, the home indicator or the
// navigation bar below.
type npPhone struct {
	name        string
	w, h        int
	top, bottom float32
}

var npPhones = []npPhone{
	{"iPhone SE", 320, 568, 0, 0},
	{"iPhone 8", 375, 667, 0, 0},
	{"iPhone X", 375, 812, 44, 34},
	{"iPhone 14", 390, 844, 44, 34},
	{"iPhone 14 Pro Max", 430, 932, 44, 34},
	{"Android 360", 360, 640, 24, 48},
	{"Android 360 tall", 360, 800, 24, 48},
	{"Pixel", 393, 852, 24, 48},
}

// newPlaying is the phone playing a song, its view at p's size.
func (p npPhone) app(t *testing.T, setup func(a *app)) (*app, *ui.Tester) {
	t.Helper()
	a := richPhoneApp(t)
	a.phoneSelectTab(0)
	a.setNowPlaying(true)
	if setup != nil {
		setup(a)
	}
	tt := ui.NewTester(a.view, float32(p.w), float32(p.h))
	tt.SetInsets(p.top, 0, p.bottom, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// The cover page fits a phone with a status bar and a home indicator: the
// shortcuts under the transport were sized from the window's height alone,
// which left a 360×640 Android with them squeezed to 17 tall, and a
// 320×568 one with them gone.
func TestPhoneCoverPageFitsTheSafeArea(t *testing.T) {
	for _, p := range npPhones {
		_, tt := p.app(t, nil)
		limit := float32(p.h) - p.bottom
		for _, label := range []string{"评论按钮", "歌曲列表按钮", "播放/暂停", "循环"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Errorf("%s: %q is not on the page: %v", p.name, label, tt.Texts())
				continue
			}
			if r.H < 30 {
				t.Errorf("%s: %q is %.0f tall, squeezed to a sliver at %v", p.name, label, r.H, r)
			}
			// A margin, not the edge exactly: a page that only just fits
			// leaves the dots under the pages nowhere to go.
			if r.Y+r.H > limit-6 {
				t.Errorf("%s: %q reaches %.0f, below the safe area's %.0f", p.name, label, r.Y+r.H, limit)
			}
		}
	}
}

// The stage's foot is one line on a phone: the times either side of the
// transport. With the cover, the name, the like and the menu beside them,
// "0:01 / 3:00" folded onto two lines at 390 and ran off the edge at 320.
func TestPhoneStageBarKeepsToOneLine(t *testing.T) {
	for _, p := range npPhones {
		_, tt := p.app(t, func(a *app) { a.npPane = paneStage })
		// The position moves as the song plays, so the labels are found by
		// their shape rather than by what they say.
		var clocks []string
		for _, s := range tt.Texts() {
			if isClock(s) {
				clocks = append(clocks, s)
			}
		}
		if len(clocks) != 2 {
			t.Errorf("%s: want two times on the stage's foot, got %q: %v", p.name, clocks, tt.Texts())
			continue
		}
		pos, ok1 := tt.Find(clocks[0])
		dur, ok2 := tt.Find(clocks[1])
		if !ok1 || !ok2 {
			t.Errorf("%s: a time is not on the page: %q", p.name, clocks)
			continue
		}
		if d := pos.Y - dur.Y; d > 2 || d < -2 {
			t.Errorf("%s: the times are on different lines: %v and %v", p.name, pos, dur)
		}
		if pos.X < 0 || dur.X+dur.W > float32(p.w) {
			t.Errorf("%s: a time runs off the window: %v %v", p.name, pos, dur)
		}
		if pos.X+pos.W > dur.X {
			t.Errorf("%s: the times overlap: %v %v", p.name, pos, dur)
		}
		if r, ok := tt.Find("播放/暂停"); !ok || r.H < 30 {
			t.Errorf("%s: the transport is not on the stage's foot: %v", p.name, r)
		}
	}
}

// The lyrics page is the phone's own, the cover a swipe away, so its lines
// take the width the page has: sized to a column it no longer shares with
// the cover, a 390 phone set them at 20 where the page holds 24.
func TestPhoneLyricsUseThePageWidth(t *testing.T) {
	for _, tc := range []struct {
		p    npPhone
		want float32
	}{
		{npPhones[3], 50}, // 390: 24px, a line 52 tall
		{npPhones[0], 45}, // 320: 20px, a line 47 tall
	} {
		_, tt := tc.p.app(t, func(a *app) { a.npPane, a.npGotoPane = paneLyrics, true })
		r, ok := tt.Find("从出生那年就飘着")
		if !ok {
			t.Fatalf("%s: no lyrics: %v", tc.p.name, tt.Texts())
		}
		if r.H < tc.want {
			t.Errorf("%s: the line is %.1f tall, too small for the page: %v", tc.p.name, r.H, r)
		}
	}
}

// isClock reports whether s is a time as the player writes it, m:ss.
func isClock(s string) bool {
	if len(s) < 4 || len(s) > 5 {
		return false
	}
	colon := false
	for i, r := range s {
		switch {
		case r == ':':
			colon = i > 0
		case r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return colon
}
