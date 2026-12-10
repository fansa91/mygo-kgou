package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// discoverWithHistory is the phone's 发现 tab, on the history it was given,
// with nothing to search: no results come back and no hot words do either.
func discoverWithHistory(t *testing.T, history ...string) (*app, *ui.Tester) {
	t.Helper()
	searchResults = func(string, netease.SearchType, int, int) (netease.SearchResult, error) {
		return netease.SearchResult{}, nil
	}
	t.Cleanup(func() { searchResults = netease.SearchPage })
	hotWords = func() ([]string, error) { return nil, nil }
	t.Cleanup(func() { hotWords = netease.HotWords })

	a := phoneApp(t)
	a.settings = defaultSettings()
	a.settings.SearchHistory = history
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	if err := tt.Click("发现"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	return a, tt
}

// A chip held down asks whether to be rid of it, and only it: the searches
// around it stay.
func TestPhoneHoldOnAHistoryChipOffersToDeleteIt(t *testing.T) {
	a, tt := discoverWithHistory(t, "周杰伦", "富士山下", "迷星叫")

	holdText(t, tt, "富士山下")
	if !a.histSheet.open.Get() || a.histSheet.word != "富士山下" {
		t.Fatalf("holding a chip did not ask: %+v", a.histSheet)
	}
	if a.route.page != pageSearch || a.route.query != "" {
		t.Fatalf("holding a chip searched: %v", a.route)
	}

	if err := tt.Click("删除“富士山下”"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.settings.SearchHistory; len(got) != 2 || got[0] != "周杰伦" || got[1] != "迷星叫" {
		t.Errorf("the history is %q, not the two searches around it", got)
	}
	if a.histSheet.open.Get() {
		t.Error("the sheet stayed open")
	}
	if _, ok := tt.Find("富士山下"); ok {
		t.Errorf("the chip is still on the page: %v", tt.Texts())
	}
	for _, want := range []string{"周杰伦", "迷星叫"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("the chip %q went with it: %v", want, tt.Texts())
		}
	}
}

// Cancelling the sheet keeps the search: a long press is easy to land by
// accident.
func TestPhoneHistorySheetCanBeCancelled(t *testing.T) {
	a, tt := discoverWithHistory(t, "周杰伦")
	holdText(t, tt, "周杰伦")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.histSheet.open.Get() || len(a.settings.SearchHistory) != 1 {
		t.Errorf("cancelling left %+v, history %q", a.histSheet, a.settings.SearchHistory)
	}
}

// A chip tapped searches for its word with the page's field in the
// background: a word chosen is not a word typed, and the results page's
// field is a new element, so no keyboard comes up over them.
func TestPhoneTappingAHistoryChipKeepsTheKeyboardDown(t *testing.T) {
	a, tt := discoverWithHistory(t, "富士山下")
	if err := tt.Click("富士山下"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageSearch || a.route.query != "富士山下" {
		t.Fatalf("a chip did not search: %v", a.route)
	}
	if a.searchQuiet == 0 {
		t.Error("the search was not the kind a word chosen makes")
	}
	if key := a.searchLiveKey(true); key == "search-field" {
		t.Errorf("the results page's field kept the key it was typed in: %q", key)
	}
}

// The search a chosen word starts does not ask the page it opens for the
// focus: on a phone that request is what brings the keyboard up over the
// results the word was chosen to see.
func TestAChosenWordLeavesTheFocusBehind(t *testing.T) {
	searchResults = func(string, netease.SearchType, int, int) (netease.SearchResult, error) {
		return netease.SearchResult{}, nil
	}
	t.Cleanup(func() { searchResults = netease.SearchPage })
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.route = route{page: pageSearch}

	a.searchChosen("晴天")
	if a.live.refocus {
		t.Error("the page the search opens would take the focus, and the keyboard with it")
	}
	if a.route.query != "晴天" || a.searchQuiet == 0 {
		t.Errorf("searched %v, quiet %d", a.route, a.searchQuiet)
	}

	// Typed, the field does keep it: the next letter goes where the last
	// one did.
	b := phoneApp(t)
	b.settings = defaultSettings()
	b.route = route{page: pageSearch}
	b.live.draft.Set("晴天")
	b.liveSubmit()
	if !b.live.refocus {
		t.Error("a typed search gave the focus up")
	}
}

// A desktop row's cross takes that one search out, without searching for
// it and without closing the popup the others are still picked from.
func TestSearchHistoryRowTakesItselfOut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SearchHistory = []string{"春日影", "迷星叫"}
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()

	if err := tt.Click("删除“春日影”"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.settings.SearchHistory; len(got) != 1 || got[0] != "迷星叫" {
		t.Errorf("the history is %q", got)
	}
	if a.route.page != pageHome || a.query.Get() != "" {
		t.Errorf("the cross searched: route %v, field %q", a.route, a.query)
	}
	if _, ok := tt.Find("删除“迷星叫”"); !ok {
		t.Errorf("the popup closed with it: %v", tt.Texts())
	}
}

// Twenty searches before do not run the popup off the bottom of the window:
// the rows beyond its room scroll inside it.
func TestSearchHistoryPopupStaysInTheWindow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	for i := range 20 {
		a.settings.SearchHistory = append(a.settings.SearchHistory, fmt.Sprintf("第%d首", i+1))
	}
	const h = 800
	tt := ui.NewTester(a.view, 1200, float32(h))
	a.touch()
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	// The panel is labeled with what its list is, so its box is the box the
	// searches are shown in.
	panel, ok := tt.Find("搜索历史")
	if !ok {
		t.Fatalf("no popup: %v", tt.Texts())
	}
	if bottom := panel.Y + panel.H; bottom > h {
		t.Errorf("the popup reaches %v, past the window's %v: its oldest searches are unreachable", bottom, h)
	}
	// What does not fit is a wheel away: out of sight under the popup's foot
	// until then, and inside the popup once scrolled. A row rolled out of a
	// scrolled box keeps the place the layout gave it, so what tells the two
	// apart is where it lies rather than whether it is there.
	if r, ok := tt.Find("第20首"); ok && r.Y < panel.Y+panel.H {
		t.Errorf("the oldest row shows at %v, inside the room the popup has", r)
	}
	tt.MoveTo(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H/2})
	tt.Scroll(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H/2}, 0, 600)
	tt.Frame()
	r, ok := tt.Find("第20首")
	if !ok || r.H < 30 {
		t.Fatalf("the oldest row did not scroll into view: %v", tt.Texts())
	}
	if r.Y+r.H > panel.Y+panel.H {
		t.Errorf("the oldest row is at %v, past the popup's foot at %v", r, panel.Y+panel.H)
	}
}

// A search taken out of the history is not put back a moment later by the
// keep that was still waiting for it — the one a search made in the page's
// own field leaves behind when it settles.
func TestARemovedSearchIsNotKeptAgain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(a *app)
	}{
		{"deleted", func(a *app) { a.forgetSearch("晴天") }},
		{"cleared", func(a *app) { a.clearSearchHistory() }},
	} {
		a := phoneApp(t)
		a.settings = defaultSettings()
		a.settings.SearchHistory = []string{"晴天", "周杰伦"}
		r := route{page: pageSearch, query: "晴天", kind: netease.SearchSongs}
		a.searches[r] = &searchData{}
		a.route, a.live.query = r, "晴天"
		a.live.draft.Set("晴天")
		a.keepSearch(r)

		tc.remove(a)
		if a.live.keep != nil || a.live.keepFor != "" {
			t.Errorf("%s: a keep still waits on %q, and would put it back", tc.name, a.live.keepFor)
		}
		if slices.Contains(a.settings.SearchHistory, "晴天") {
			t.Errorf("%s: history %q", tc.name, a.settings.SearchHistory)
		}
	}
}
