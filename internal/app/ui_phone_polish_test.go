package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A search typed on the phone goes on being typed: searching moves the page
// to what it found, and the field is a new one there. Giving it the focus
// back is what keeps the keyboard up, so a second letter lands rather than
// going nowhere.
func TestPhoneSearchKeepsTypingAfterTheFirstFind(t *testing.T) {
	a, _ := liveSearchApp(t, map[string][]string{"晴天": {"晴天", "晴天 (Live)"}})
	a.phone = true
	a.pageStates = map[route]pageState{}
	a.searches = map[route]*searchData{}
	a.route = route{page: pageHome}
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
	// What the pause in typing does.
	a.liveFire("晴")
	tt.Frame()
	d := a.searches[a.route]
	if d == nil {
		t.Fatalf("搜索没有开一页：%+v", a.route)
	}
	a.liveSearched(d, d.gen, netease.SearchResult{Songs: []netease.Track{{ID: 1, Name: "晴天"}}, Total: 1}, nil)
	tt.Frame()
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("搜到结果后输入框丢了焦点，键盘会收起来")
	}
	tt.Type("天")
	tt.Frame()
	if a.live.draft.Get() != "晴天" {
		t.Fatalf("第二个字没打进去：输入框 %q", a.live.draft)
	}
}

// Back from a page of results returns to the discover page, with the field
// empty, rather than out of the tab: the search replaced that page instead
// of opening a new one.
func TestPhoneBackFromResultsReturnsToDiscover(t *testing.T) {
	a, _ := liveSearchApp(t, map[string][]string{"晴天": {"晴天"}})
	a.phone = true
	a.pageStates = map[route]pageState{}
	a.searches = map[route]*searchData{}
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	a.phoneSelectTab(1)
	a.touch()
	tt.Frame()
	a.live.draft.Set("晴天")
	a.liveSearch("晴天")
	a.touch()
	tt.Frame()
	if a.route.query != "晴天" {
		t.Fatalf("没有搜：%+v", a.route)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("没有返回按钮：%v", tt.Texts())
	}
	tt.Frame()
	if a.route.page != pageSearch || a.route.query != "" {
		t.Fatalf("返回后到了 %+v", a.route)
	}
	if !tt.HasText("发现音乐") {
		t.Errorf("返回没有回到发现页：%v", tt.Texts())
	}
	if a.live.draft.Get() != "" {
		t.Errorf("返回后输入框还留着 %q", a.live.draft)
	}
}

// The four tabs of the bar search from the 发现 tab, so their pages carry no
// search button beside the title.
func TestPhoneTabRootsHaveNoSearchButton(t *testing.T) {
	a := phoneApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	for tab, title := range []string{"为你推荐", "发现", "本地音乐", "我的"} {
		a.phoneSelectTab(tab)
		tt.Frame()
		// A tab's own page has no title bar at all; what matters here is
		// that no search button was put over it.
		// The field of 发现 is labelled 搜索 too: the button would be in
		// the bar along the top, over the page.
		if r, ok := tt.Find("搜索"); ok && r.Y < 60 {
			t.Errorf("%q 的标题旁还有搜索按钮：%+v", title, r)
		}
	}
}

// settleSheet paints a sheet up into place: it rises over a run of frames,
// and its rows are laid out at the height it comes to rest at.
func settleSheet(tt *ui.Tester) {
	for i := 0; i < 40; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}

// A song has more to do with it than a sheet can show without covering the
// page it came from: the rows take a little over half the window at most,
// and the rest scroll inside the card, with the cancel card still in sight.
func TestSheetKeepsToItsShareOfTheWindow(t *testing.T) {
	a := richPhoneApp(t)
	a.phoneSelectTab(0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tr := a.daily[0]
	if len(a.songActions(&tr, 0)) < 8 {
		t.Skipf("这首歌只有 %d 个动作，撑不满面板", len(a.songActions(&tr, 0)))
	}
	a.songSheet.track = tr
	a.songSheet.open.Set(true)
	a.touch()
	tt.Frame()
	settleSheet(tt)

	// Its first row: the sheet starts there, less its title.
	r, ok := tt.Find("复制…")
	if !ok {
		t.Fatalf("面板没有第一行：%v", tt.Texts())
	}
	if r.Y < 844*0.25 {
		t.Errorf("面板从 %v 开始，盖住了 %v 的窗口", r.Y, 844)
	}
	if cancel, ok := tt.Find("取消"); !ok || cancel.Y+cancel.H > 844 {
		t.Errorf("取消卡片不在屏幕里：%+v", cancel)
	}
	for _, want := range []string{"复制…", "添加到歌单"} {
		if !tt.HasText(want) {
			t.Errorf("面板里没有 %q：%v", want, tt.Texts())
		}
	}
}

// A sheet has no submenus: the ways to copy a song come in the sheet after
// the one that lists them.
func TestSheetOpensTheCopyChoicesInASecondSheet(t *testing.T) {
	a := richPhoneApp(t)
	a.phoneSelectTab(0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tr := a.daily[0]
	a.songSheet.track = tr
	a.songSheet.open.Set(true)
	a.touch()
	tt.Frame()
	settleSheet(tt)
	if err := tt.Click("复制…"); err != nil {
		t.Fatalf("点不到复制：%v", err)
	}
	a.touch()
	tt.Frame()
	settleSheet(tt)
	if !a.songSheet.subOpen.Get() || a.songSheet.open.Get() {
		t.Fatalf("子面板没开：%+v", a.songSheet)
	}
	for _, want := range []string{"复制歌名", "复制歌名和歌手", "复制链接"} {
		if !tt.HasText(want) {
			t.Errorf("子面板里没有 %q：%v", want, tt.Texts())
		}
	}
}

// 我的 holds 歌单's heading and its control at the top of the page while the
// covers scroll under them, so switching lists never means scrolling back.
func TestPhoneMineKeepsThePlaylistControlAtTheTop(t *testing.T) {
	a := mineWithPlaylist(t)
	for i := 0; i < 8; i++ {
		a.mine = append(a.mine, netease.Playlist{ID: int64(14 + i), Name: fmt.Sprintf("第 %d 张", i)})
	}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.touch()
	tt.Frame()
	before, ok := tt.Find("歌单")
	if !ok {
		t.Fatalf("没有歌单标题：%v", tt.Texts())
	}
	// Swipe up the page, twice: the first drag carries a fling that the
	// second takes further, to the foot of the list.
	for i := 0; i < 2; i++ {
		tt.FingerDown(ui.Point{X: 200, Y: 600})
		for j := 1; j <= 12; j++ {
			tt.FingerMove(ui.Point{X: 200, Y: 600 - float32(j)*40})
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		tt.FingerUp(ui.Point{X: 200, Y: 120})
		advanceFrames(tt, 500*time.Millisecond)
		tt.Frame()
	}
	if a.pageScroll.Y() < 400 {
		t.Fatalf("页面没有滚到下面：%v", a.pageScroll.Y())
	}
	// The heading has come up to the top of the page and stopped there,
	// rather than scrolling out with the covers.
	after, ok := tt.Find("歌单")
	if !ok {
		t.Fatalf("滚动后没有歌单标题：%v", tt.Texts())
	}
	if after.W == 0 {
		t.Fatalf("歌单标题滚出了页面，没有停在顶上（滚了 %v）", a.pageScroll.Y())
	}
	if after.Y >= before.Y-100 || after.Y > 140 {
		t.Errorf("歌单标题没有停在顶上：%v → %v（滚了 %v）", before.Y, after.Y, a.pageScroll.Y())
	}
	// And the control under it is still there, on the same row it was.
	if r, ok := tt.Find("收藏 0"); !ok || r.W == 0 || r.Y < after.Y || r.Y > after.Y+120 {
		t.Errorf("切换控件没有跟住标题：标题 %v，控件 %+v", after, r)
	}
	// What scrolls under it passes behind, not over: no cover is drawn in
	// the band the heading holds. A card scrolled out of the page keeps the
	// place the layout gave it, above the page's top, so only one still on
	// the page counts.
	const pageTop = 44 // the room the status bar takes
	if r, ok := tt.Find("我的测试歌单"); ok && r.Y+r.H > pageTop && r.Y < after.Y+40 {
		t.Errorf("卡片画在吸顶的标题上了：%+v，标题 %+v", r, after)
	}
}

// The daily card's record turns while the day plays, and turning it draws
// the card again: on a phone that is the page, sixty times a second. There
// the record holds still and the button says the day plays.
func TestPhoneDailyCardHoldsStillWhilePlaying(t *testing.T) {
	a := richPhoneApp(t)
	a.phoneSelectTab(0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if ours, playing := a.dailyPlaying(); !ours || !playing {
		t.Fatalf("这一天没有在播：ours=%v playing=%v", ours, playing)
	}
	// Nothing on the page moves, so frames cost nothing: the window is not
	// asked for another one.
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("首页还在每帧重画")
	}
	if !tt.HasText("正在播放") {
		t.Errorf("播放按钮没有说它在播：%v", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "复制…") {
		t.Error("首页上有面板")
	}
}

// The queue scrolls under the finger: it is a sheet over the cover, not the
// pane, and reading it as a pane that is not showing reset its place every
// frame, so a drag was undone as it was made.
func TestPhoneQueueScrollsInItsSheet(t *testing.T) {
	a := richPhoneApp(t)
	a.phoneSelectTab(0)
	songs := append([]netease.Track{}, a.daily...)
	for i := 6; i < 30; i++ {
		songs = append(songs, shotTrack(i))
	}
	a.pl.Cue(songs)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.setNowPlaying(true)
	a.touch()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	a.npQueueOpen.Set(true)
	tt.Frame()
	settleSheet(tt)
	first, _ := a.queueList.Visible()
	if first != 0 {
		t.Fatalf("清单没从第一首开始：%d", first)
	}

	// Drag up through the rows, and let go.
	tt.FingerDown(ui.Point{X: 200, Y: 600})
	for i := 1; i <= 10; i++ {
		tt.FingerMove(ui.Point{X: 200, Y: 600 - float32(i)*20})
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.FingerUp(ui.Point{X: 200, Y: 400})
	advanceFrames(tt, 400*time.Millisecond)
	tt.Frame()
	after, _ := a.queueList.Visible()
	if after <= first {
		t.Fatalf("清单没有滚动：%d → %d", first, after)
	}

	// And it goes on to the end of a queue of thirty.
	for i := 0; i < 6; i++ {
		tt.FingerDown(ui.Point{X: 200, Y: 700})
		for j := 1; j <= 10; j++ {
			tt.FingerMove(ui.Point{X: 200, Y: 700 - float32(j)*40})
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		tt.FingerUp(ui.Point{X: 200, Y: 300})
		advanceFrames(tt, 200*time.Millisecond)
		tt.Frame()
	}
	// Visible reports the rows it showed from first up to last, that one not
	// included, so the end of the queue is the count itself.
	if _, last := a.queueList.Visible(); last != len(songs) {
		t.Errorf("清单滚不到最后一行：%d，共 %d 首", last, len(songs))
	}
	if !a.queueList.AtEnd() {
		t.Error("清单没有到底")
	}
}

// Now Playing gives the whole screen to the music: the phone's system bars
// hide while it is open and come back when it closes. Asking once per change
// matters — the bar lives in another process, and asking every frame of the
// opening animation is waste.
func TestPhonePlayerHidesTheSystemBars(t *testing.T) {
	type call struct {
		style  mygo.BarStyle
		hidden bool
	}
	var calls []call
	old := setSystemBars
	setSystemBars = func(style mygo.BarStyle, hidden bool) {
		calls = append(calls, call{style, hidden})
	}
	t.Cleanup(func() { setSystemBars = old })

	a := richPhoneApp(t)
	a.phone = true
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.touch()
	tt.Frame()
	if len(calls) != 0 {
		t.Fatalf("还没打开播放页就动过系统栏：%+v", calls)
	}

	a.setNowPlaying(true)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if len(calls) != 1 || calls[0].style != mygo.BarStyleLight || !calls[0].hidden {
		t.Fatalf("打开播放页没有隐藏系统栏并用浅色图标：%+v", calls)
	}
	// Sitting still, the bar is not asked for again.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if len(calls) != 1 {
		t.Fatalf("静止时又去设置系统栏：%+v", calls)
	}

	a.setNowPlaying(false)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if len(calls) != 2 || calls[1].style != mygo.BarStyleAuto || calls[1].hidden {
		t.Fatalf("离开播放页没有恢复系统栏：%+v", calls)
	}
}

// The strip of white above the player is mygo's native title bar, drawn by
// the system stack outside the app's window. Hiding the status bars is not
// enough: the bar has to be taken out of the native layout, and put back
// when the player closes.
func TestPhonePlayerTakesAwayTheNativeTitleBar(t *testing.T) {
	var calls []bool
	old := setImmersive
	setImmersive = func(on bool) { calls = append(calls, on) }
	t.Cleanup(func() { setImmersive = old })

	a := richPhoneApp(t)
	a.phone = true
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.touch()
	tt.Frame()
	if len(calls) != 0 {
		t.Fatalf("还没打开播放页就动过原生标题栏：%v", calls)
	}

	a.setNowPlaying(true)
	tt.Frame()
	if len(calls) != 1 || !calls[0] {
		t.Fatalf("打开播放页没有摘掉原生标题栏：%v", calls)
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if len(calls) != 1 {
		t.Fatalf("静止时又去动原生标题栏：%v", calls)
	}

	a.setNowPlaying(false)
	tt.Frame()
	if len(calls) != 2 || calls[1] {
		t.Fatalf("离开播放页没有恢复原生标题栏：%v", calls)
	}
}

// A word chosen from the day's hot searches is a search, not typing: on a
// phone the results should fill the screen, with no keyboard over them.
func TestPhoneChoosingAWordLeavesTheKeyboardDown(t *testing.T) {
	a, _ := liveSearchApp(t, map[string][]string{"晴天": {"晴天"}})
	a.phone = true
	a.hot = []string{"晴天"}
	a.route = route{page: pageSearch}
	a.live.reset("")
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	a.touch()
	tt.Frame()

	// The listener tapped the field first, as someone about to type does:
	// the keyboard is up, and choosing a word must put it away.
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("点不到搜索框：%v", err)
	}
	tt.Frame()
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("点了搜索框键盘也没起来，后面的行为测不到")
	}

	before := a.searchLiveKey(true)
	a.choose("hot:晴天", "")
	if a.searchQuiet != 1 {
		t.Fatalf("点击热搜词没有走静默路径：searchQuiet=%d", a.searchQuiet)
	}
	if a.searchLiveKey(true) == before {
		t.Error("结果页的搜索框还是同一个元素，焦点会跟过去，键盘不会收起")
	}
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if active, _ := tt.TextInputActive(); active {
		t.Error("点击热搜词后键盘被唤起了，结果被挡住一半")
	}
}

// The strip above the tabs reaches the queue without opening the whole
// player first: a list is one tap from whatever page is showing.
func TestPhoneMiniPlayerOpensTheQueue(t *testing.T) {
	a := richPhoneApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	if err := tt.Click("歌曲列表"); err != nil {
		t.Fatalf("mini 播放器上没有歌曲列表按钮：%v", err)
	}
	tt.Frame()
	if !a.nowPlaying || !a.npQueueOpen.Get() {
		t.Fatalf("点了歌曲列表：nowPlaying=%v queueOpen=%v", a.nowPlaying, a.npQueueOpen)
	}
}
