package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// 我喜欢的 opens the playlist the liked songs are in, not the listener's
// profile: a page of their own that lists the songs they liked.
func TestPhoneMineOpensTheLikedSongs(t *testing.T) {
	a := phoneApp(t)
	a.profile = &netease.Profile{UserID: 7, Nickname: "听众"}
	a.mine = []netease.Playlist{{ID: 530, Name: "我喜欢的音乐", SpecialType: 5}}
	a.playlists[530] = &netease.Playlist{ID: 530, Name: "我喜欢的音乐", SpecialType: 5}
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if err := tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	if err := tt.Click("我喜欢的"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != 530 {
		t.Fatalf("我喜欢的 opened %v, want the liked playlist 530", a.route)
	}
}

// Signed out, the entry says so rather than opening a page with nothing in it.
func TestMineLikedSignedOut(t *testing.T) {
	a := phoneApp(t)
	a.openLiked()
	if a.toast != "登录后查看你喜欢的音乐" {
		t.Errorf("toast = %q", a.toast)
	}
	if a.route.page == pagePlaylist {
		t.Error("a signed-out listener opened a playlist")
	}
}

// Asked for before the listener's lists arrived, the page waits for them:
// their id is in the lists, which are read once they sign in.
func TestMineLikedWaitsForTheLists(t *testing.T) {
	a := phoneApp(t)
	a.profile = &netease.Profile{UserID: 7}
	asked := make(chan struct{})
	userPlaylists = func(int64) ([]netease.Playlist, []netease.Playlist, error) {
		close(asked)
		return nil, nil, nil
	}
	t.Cleanup(func() { userPlaylists = netease.UserPlaylists })

	a.openLiked()
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the lists were not read for a page asking for the liked songs")
	}
	if !a.likedWhenReady {
		t.Error("the page does not wait for the lists it asked for")
	}
}
