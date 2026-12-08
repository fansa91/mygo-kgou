package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// On a phone the system router owns the screen. Typing in the discover field
// runs a live search that replaces the route in place; if the router's
// location is not moved with it, its next frame reads the old location and
// puts the empty search back. The results the field just found disappear,
// which reads as the search not working at all. This walks that real path —
// system stack on — letter by letter, through the results arriving.
func TestPhoneLiveSearchKeepsTheRouteOnTheSystemStack(t *testing.T) {
	old := systemStackOS
	systemStackOS = func() bool { return true }
	t.Cleanup(func() { systemStackOS = old })

	a, _ := liveSearchApp(t, map[string][]string{"晴天": {"晴天", "晴天 (Live)"}})
	a.phone = true
	a.pageStates = map[route]pageState{}
	a.searches = map[route]*searchData{}
	a.route = route{page: pageHome}
	a.initStack()
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	a.phoneSelectTab(1)
	a.touch()
	tt.Frame()

	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("点不到搜索框：%v", err)
	}
	tt.Type("晴")
	tt.Frame()

	// The pause in typing fires the search; the page and the router must
	// both move to it and stay there across the frames that follow.
	a.liveFire("晴")
	for i := 0; i < 4; i++ {
		tt.Frame()
		want := routePath(route{page: pageSearch, query: "晴", kind: netease.SearchSongs})
		if got := a.stack.Location(); got != want {
			t.Fatalf("第 %d 帧系统路由是 %q，搜索应为 %q：结果会被系统栈撤销", i, got, want)
		}
		if a.route.query != "晴" {
			t.Fatalf("第 %d 帧路由被回滚成 %q", i, a.route.query)
		}
	}
	d := a.searches[a.route]
	if d == nil {
		t.Fatalf("搜索没有开一页：%+v", a.route)
	}
	a.liveSearched(d, d.gen, netease.SearchResult{Songs: []netease.Track{{ID: 1, Name: "晴天"}}, Total: 1}, nil)
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatalf("搜到的歌没有显示：%v", tt.Texts())
	}

	// Typing goes on: the field that replaced the old one still has the
	// keyboard, so a second letter lands where the listener put it.
	if active, _ := tt.TextInputActive(); !active {
		t.Error("搜到结果后输入框丢了焦点，手机键盘会收起来")
	}
	tt.Type("天")
	tt.Frame()
	if a.live.draft.Get() != "晴天" {
		t.Fatalf("第二个字没打进去：输入框 %q", a.live.draft)
	}
}
