package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The account service answers after the window is up, so the sidebar is built
// long before the listener's name is known. The account row and the card over
// it have to be built again as that answer lands, or the sidebar keeps saying
// "登录" to someone who is signed in until it is rebuilt for another reason.
func TestTheSidebarShowsTheAccountThatArrives(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("the sidebar has no way to sign in: %v", err)
	}

	// What boot posts back once RestoreSession and Account have answered.
	a.signedIn(&netease.Profile{UserID: 7, Nickname: "小明"})
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("小明") {
		t.Error("the sidebar does not show the account that arrived")
	}
}

// Moving between pages must leave Now Playing closed: it is opened by playing
// something or by asking for it, never by the page that happens to be shown.
func TestSwitchingPagesKeepsNowPlayingClosed(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// Music from the last run is back, as restoreSession leaves it, so the
	// player has something to show while the pages change.
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	for _, label := range []string{"每日推荐", "排行榜", "听书", "本地音乐", "音乐云盘"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("no %q in the sidebar: %v", label, err)
		}
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
		if a.nowPlaying {
			t.Fatalf("opening %q opened Now Playing", label)
		}
		if tt.HasText("待播清单") {
			t.Fatalf("opening %q showed Now Playing", label)
		}
	}
}
