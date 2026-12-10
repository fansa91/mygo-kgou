package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// holdText presses a card with a finger held still long enough to long-press
// it, then lifts it.
func holdText(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q：%v", label, tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.FingerDown(ui.Point{X: x, Y: y})
	advanceFrames(tt, 700*time.Millisecond)
	tt.FingerUp(ui.Point{X: x, Y: y})
	tt.Frame()
	advanceFrames(tt, 400*time.Millisecond)
	tt.Frame()
}

// mineWithPlaylist is the account home with one playlist of the listener's.
func mineWithPlaylist(t *testing.T) *app {
	t.Helper()
	a := phoneApp(t)
	a.phoneTab = 3
	a.route = route{page: pageMine}
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	a.mine, a.mineLoaded = []netease.Playlist{{ID: 13, Name: "我的测试歌单"}}, true
	return a
}

// scrollMineToPlaylist brings 我的 playlists up the page. Their first row
// starts at the foot of it, under the player strip, so a tap or a long press
// on a card needs the page scrolled to it first.
func scrollMineToPlaylist(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.FingerDown(ui.Point{X: 200, Y: 600})
	for i := 1; i <= 10; i++ {
		tt.FingerMove(ui.Point{X: 200, Y: 600 - float32(i)*18})
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.FingerUp(ui.Point{X: 200, Y: 420})
	advanceFrames(tt, 400*time.Millisecond)
	tt.Frame()
}

// A long press on a playlist's card asks what its page's "more" asks, in
// the phone's sheet, without also opening the page.
func TestMinePlaylistHoldOpensSheet(t *testing.T) {
	a := mineWithPlaylist(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	scrollMineToPlaylist(t, tt)
	holdText(t, tt, "我的测试歌单")
	if !a.plSheet.open.Get() {
		t.Fatalf("长按没有打开歌单菜单：%v", tt.Texts())
	}
	if a.route.page != pageMine {
		t.Fatalf("长按还打开了歌单页：%v", a.route.page)
	}
	for _, want := range []string{"打开歌单", "重命名…", "删除歌单"} {
		if !tt.HasText(want) {
			t.Errorf("菜单里没有 %q：%v", want, tt.Texts())
		}
	}
}

// Choosing delete in the sheet asks whether to delete the playlist, as the
// desktop's menu does.
func TestPlaylistSheetDeleteAsks(t *testing.T) {
	a := mineWithPlaylist(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	scrollMineToPlaylist(t, tt)
	holdText(t, tt, "我的测试歌单")
	if err := tt.Click("删除歌单"); err != nil {
		t.Fatalf("菜单里点不到删除：%v", err)
	}
	tt.Frame()
	if !a.deleting.open.Get() || a.deleting.id != 13 {
		t.Fatalf("没有弹出确认：%+v", a.deleting)
	}
	if a.plSheet.open.Get() {
		t.Error("选了之后菜单还开着")
	}
}

// A playlist the listener made offers no save or unsave: it is already
// theirs, and the sheet leaves out what cannot be done rather than graying
// it.
func TestPlaylistSheetOwnHasNoSave(t *testing.T) {
	a := mineWithPlaylist(t)
	a.mine[0].Creator.UserID = 42
	for _, act := range a.playlistSheetActions(a.mine[0]) {
		if act.Label == "收藏" || act.Label == "取消收藏" {
			t.Errorf("自己的歌单还给了 %q", act.Label)
		}
	}
}

// A playlist of someone else's, saved by the listener, offers to unsave it.
func TestPlaylistSheetSavedOffersUnsave(t *testing.T) {
	a := mineWithPlaylist(t)
	a.saved = []netease.Playlist{{ID: 21, Name: "别人做的歌单"}}
	a.saved[0].Creator.UserID = 7
	a.openPlaylistSheet(a.saved[0])
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if !tt.HasText("取消收藏") {
		t.Errorf("收藏过的歌单没有取消收藏：%v", tt.Texts())
	}
	if tt.HasText("重命名…") || tt.HasText("删除歌单") {
		t.Errorf("别人的歌单给了改名或删除：%v", tt.Texts())
	}
}

// Cancel is a card of its own, under the rows and clear of them: it closes
// the sheet without doing anything. (mobile.ActionSheet lays it out past the
// window's bottom edge on a phone with a home indicator, where it is neither
// seen nor tapped, which is why the app draws the list itself.)
func TestPlaylistSheetCancelCloses(t *testing.T) {
	a := mineWithPlaylist(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	scrollMineToPlaylist(t, tt)
	holdText(t, tt, "我的测试歌单")
	if !tt.HasText("取消") {
		t.Fatalf("菜单里没有取消：%v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点不到取消：%v", err)
	}
	tt.Frame()
	if a.plSheet.open.Get() {
		t.Error("点了取消菜单还开着")
	}
	if a.deleting.open.Get() || a.naming.open.Get() {
		t.Error("取消之后还弹了别的东西")
	}
}
