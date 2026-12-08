package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// typedInTypes puts text in the page's search field, through the keyboard,
// and lets the frame that reads it run.
func typedIn(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type(text)
	tt.Frame()
}

// Typing on the discover page offers the searches the letters may be after
// rather than searching each letter as it lands: the page a listener is
// typing in stays where it is.
func TestPhoneTypingOffersSearchesNotResults(t *testing.T) {
	a, tt := discoverWithHistory(t, "周杰伦")
	typedIn(t, tt, "周杰")
	if a.route.page != pageSearch || a.route.query != "" || a.live.query != "" {
		t.Fatalf("typing searched: %v (live %q)", a.route, a.live.query)
	}
	// Nothing is waiting to search either: the letters ask the box for
	// words, and the page stays until one is chosen or Enter is pressed.
	if a.live.pending || a.live.timer != nil {
		t.Errorf("a search is waiting on the pause: pending %v", a.live.pending)
	}
	// What the box answered, in the frame after the pause.
	a.suggestions = suggestState{query: "周杰", words: []string{"周杰伦", "周杰伦 晴天"}}
	a.touch()
	tt.Frame()
	for _, want := range []string{"搜索“周杰”", "周杰伦 晴天"} {
		if !tt.HasText(want) {
			t.Errorf("the field offers no %q: %v", want, tt.Texts())
		}
	}
	// The day's searches and the history wait for the field to be empty.
	for _, gone := range []string{"热搜榜", "搜索历史"} {
		if tt.HasText(gone) {
			t.Errorf("%q is still under a field being typed in: %v", gone, tt.Texts())
		}
	}
}

// A search offered under the letters is a tap from its results, and brings
// up no keyboard: it was chosen, not typed.
func TestPhoneChoosingAnOfferedSearch(t *testing.T) {
	a, tt := discoverWithHistory(t, "周杰伦")
	typedIn(t, tt, "周杰")
	a.suggestions = suggestState{query: "周杰", words: []string{"周杰伦", "周杰伦 晴天"}}
	a.touch()
	tt.Frame()

	if err := tt.Click("周杰伦 晴天"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	if a.route.page != pageSearch || a.route.query != "周杰伦 晴天" {
		t.Fatalf("the search did not open: %v", a.route)
	}
	if a.searchQuiet == 0 {
		t.Error("the results page would take the focus, and a phone's keyboard with it")
	}
	if !slices.Contains(a.settings.SearchHistory, "周杰伦 晴天") {
		t.Errorf("history %q", a.settings.SearchHistory)
	}
}

// A desktop's field lists the same searches, and choosing one searches it.
func TestDesktopChoosingAnOfferedSearch(t *testing.T) {
	searchSuggest = func(string) (netease.Suggestions, error) { return netease.Suggestions{}, nil }
	t.Cleanup(func() { searchSuggest = netease.SearchSuggest })

	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	a.touch()
	tt.Frame()
	typedIn(t, tt, "周杰")
	a.suggestions = suggestState{query: "周杰", words: []string{"周杰伦", "周杰伦 晴天"}}
	a.touch()
	tt.Frame()
	if !tt.HasText("周杰伦 晴天") {
		t.Fatalf("the popup offers no searches: %v", tt.Texts())
	}
	if err := tt.Click("周杰伦 晴天"); err != nil {
		t.Fatal(err)
	}
	a.touch()
	tt.Frame()
	if a.route.page != pageSearch || a.route.query != "周杰伦 晴天" || a.query.Get() != "周杰伦 晴天" {
		t.Fatalf("searched %v, field %q", a.route, a.query)
	}
}
