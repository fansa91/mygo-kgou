package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// 我的 shows the playlists made and the ones saved behind one control, as
// the system's libraries do, rather than two grids stacked: a tap on the
// other view shows the other list, and the first leaves.
func TestMinePlaylistsSwitchBetweenMadeAndSaved(t *testing.T) {
	a := phoneApp(t)
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	a.mine = []netease.Playlist{{ID: 13, Name: "我做的歌单"}}
	a.saved = []netease.Playlist{{ID: 21, Name: "别人做的歌单"}}
	a.mineLoaded = true
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if err := tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()

	if !tt.HasText("创建 1") || !tt.HasText("收藏 1") {
		t.Fatalf("the two lists are not offered: %v", tt.Texts())
	}
	if !tt.HasText("我做的歌单") {
		t.Fatalf("the playlists made are not shown: %v", tt.Texts())
	}
	if tt.HasText("别人做的歌单") {
		t.Errorf("the playlists saved show beside the ones made: %v", tt.Texts())
	}

	if err := tt.Click("收藏 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mineTab != mineTabSaved {
		t.Fatalf("the tap chose view %d", a.mineTab)
	}
	if !tt.HasText("别人做的歌单") {
		t.Errorf("the playlists saved are not shown: %v", tt.Texts())
	}
	if tt.HasText("我做的歌单") {
		t.Errorf("the playlists made still show: %v", tt.Texts())
	}
}

// A page that opens before the listener's lists arrived asks for them
// itself, rather than showing an empty library until something else does.
func TestMinePlaylistsAskForTheLists(t *testing.T) {
	a := phoneApp(t)
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	asked := make(chan int64, 1)
	userPlaylists = func(uid int64) ([]netease.Playlist, []netease.Playlist, error) {
		select {
		case asked <- uid:
		default:
		}
		return nil, nil, nil
	}
	t.Cleanup(func() { userPlaylists = netease.UserPlaylists })
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case uid := <-asked:
		if uid != 42 {
			t.Errorf("the lists of %d were asked for, not the listener's", uid)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the page never asked for the listener's lists")
	}
}

// The view that holds nothing says so, rather than a blank grid.
func TestMinePlaylistsEmptyView(t *testing.T) {
	a := phoneApp(t)
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	a.mineLoaded = true
	a.saved = []netease.Playlist{{ID: 21, Name: "别人做的歌单"}}
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if err := tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	if !tt.HasText("还没有创建歌单") {
		t.Fatalf("the empty view says nothing: %v", tt.Texts())
	}
	if err := tt.Click("收藏 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("别人做的歌单") {
		t.Errorf("the playlists saved are not shown: %v", tt.Texts())
	}
	if tt.HasText("还没有创建歌单") {
		t.Errorf("the empty view still says it: %v", tt.Texts())
	}
}

// A phone has the select's bar too, over its player strip: without it a
// list put into selecting could not be marked whole, downloaded, or left.
func TestPhoneSelectBarShowsWithTheSelect(t *testing.T) {
	a := phoneApp(t)
	tracks := []netease.Track{{ID: 1, Name: "第一首"}, {ID: 2, Name: "第二首"}}
	a.route = route{page: pagePlaylist, id: 9}
	a.playlists[9] = &netease.Playlist{ID: 9, Name: "歌单", Tracks: tracks}
	a.selectTracks = tracks
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	// The select opens on the page shown, once it is the one shown: a page
	// arriving clears the select it left.
	a.toggleSelectMode()
	a.touch()
	tt.Frame()
	if !tt.HasText("点歌曲勾选，或全选") {
		t.Fatalf("the select has no bar on a phone: %v", tt.Texts())
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已选 2 首") {
		t.Errorf("全选 marked nothing: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selecting {
		t.Error("取消 left the list selecting")
	}
}
