package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// aSong makes a song of its own, so that a bar left as it was shows the one
// before it.
func aSong(id int64, name string) netease.Track {
	return netease.Track{ID: id, Name: name, Artists: []netease.Artist{{Name: "歌手"}}, Duration: 200000}
}

// The window is built once, and what plays comes after it: a song picked from
// a page, then the next as that one ends. The bar along the foot of the
// window is outside the page, so the page says nothing to it — it has to
// follow the player itself, or it keeps the song the window opened with, and
// after that every song but the one playing.
func TestTheBarSaysWhatPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("未在播放") {
		t.Fatalf("a window with nothing playing says something else: %v", tt.Texts())
	}

	first := aSong(1, "第一首")
	a.pl.PlayQueue([]netease.Track{first}, 0)
	a.touchShell() // what the player's Changed does when a song starts
	tt.Frame()
	if tt.HasText("未在播放") {
		t.Error("the bar still says nothing is playing")
	}
	if !tt.HasText(first.Name) {
		t.Error("the bar does not say the song that started")
	}

	second := aSong(2, "第二首")
	a.pl.PlayQueue([]netease.Track{second}, 0)
	a.touchShell()
	tt.Frame()
	if tt.HasText(first.Name) {
		t.Error("the bar still says the song before")
	}
	if !tt.HasText(second.Name) {
		t.Error("the bar does not say the song that started")
	}
}

// The strip at the foot of a phone is the same bar in another shape: built
// with the phone, it says what plays as that arrives.
func TestThePhoneStripSaysWhatPlays(t *testing.T) {
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.phoneSelectTab(0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText("未在播放") {
		t.Fatalf("a phone with nothing playing says something else: %v", tt.Texts())
	}

	first := aSong(3, "第三首")
	a.pl.PlayQueue([]netease.Track{first}, 0)
	a.touchShell()
	tt.Frame()
	if tt.HasText("未在播放") {
		t.Error("the strip still says nothing is playing")
	}
	if !tt.HasText(first.Name) {
		t.Error("the strip does not say the song that started")
	}

	second := aSong(4, "第四首")
	a.pl.PlayQueue([]netease.Track{second}, 0)
	a.touchShell()
	tt.Frame()
	if tt.HasText(first.Name) {
		t.Error("the strip still says the song before")
	}
	if !tt.HasText(second.Name) {
		t.Error("the strip does not say the song that started")
	}
}

// A tab switch on a phone is a page opened, and opening a page closes Now
// Playing. Closing one that never opened used to read as one on its way out,
// and the phone built the whole player over the page for the length of its
// spring: every tab switch raised it.
func TestATabSwitchLeavesThePlayerClosedOnAPhone(t *testing.T) {
	a := phoneApp(t)
	a.settings = defaultSettings()
	// Music from the last run is back, as restoreSession leaves it, so the
	// player has something to show while the tabs change.
	a.pl.Cue([]netease.Track{aSong(5, "宝船")})
	a.phoneSelectTab(0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	a.phoneSelectTab(1)
	tt.Frame()
	// Past the spring it would have taken to sink away, had it opened.
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("switching a tab opened Now Playing")
	}
	if tt.HasText("待播清单") {
		t.Error("switching a tab built the player over the page")
	}
	if !tt.HasText("发现音乐") {
		t.Error("the page the tab opened is not on screen")
	}
}
