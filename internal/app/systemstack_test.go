package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// routePath/parseRoutePath must round-trip every route the phone can show,
// including a search whose query needs escaping and a nonzero kind.
func TestRoutePathRoundTrip(t *testing.T) {
	cases := []route{
		{page: pageHome},
		{page: pageArtist, id: 12345},
		{page: pageSearch, query: "周杰伦 晴天", kind: netease.SearchPodcasts},
		{page: pageRanking, id: 987654321},
	}
	for _, want := range cases {
		p := routePath(want)
		if got := parseRoutePath(p); got != want {
			t.Errorf("round trip %q -> %+v, want %+v", p, got, want)
		}
	}
}

// Two searches of different queries are different stack entries; refining
// one keeps its page. This is why the query is in the location, not the path.
func TestRoutePathDistinguishesSearches(t *testing.T) {
	a := route{page: pageSearch, query: "晴天", kind: netease.SearchSongs}
	b := route{page: pageSearch, query: "稻香", kind: netease.SearchSongs}
	if routePath(a) == routePath(b) {
		t.Fatal("two different searches must have different router locations")
	}
}

// On a normal (non-phone) build the native stack is never created, so every
// existing screen and test keeps the drawn navigation path.
func TestSystemStackOffOnDesktop(t *testing.T) {
	if systemStackOS() {
		t.Skip("running on a system-stack phone")
	}
	a := &app{phone: false}
	a.initStack()
	if a.stack != nil {
		t.Fatal("stack must stay nil off a phone")
	}
	if a.systemStackActive() {
		t.Fatal("native stack must be inactive off a phone")
	}
	// Even a phone flag must not activate it when the OS cannot stack.
	a.phone = true
	a.initStack()
	if a.stack != nil || a.systemStackActive() {
		t.Fatal("native stack must be inactive when the OS cannot stack")
	}
}

// With the gate forced on, initStack starts at the current page and marks
// SystemStack, and the router keeps push/back in step. This exercises the
// wiring without a device.
func TestSystemStackWiring(t *testing.T) {
	old := systemStackOS
	systemStackOS = func() bool { return true }
	t.Cleanup(func() { systemStackOS = old })

	a := &app{phone: true, route: route{page: pageHome}}
	a.initStack()
	if a.stack == nil || !a.stack.SystemStack {
		t.Fatal("initStack must create a SystemStack router on a phone")
	}
	if got := a.stack.Location(); got != routePath(a.route) {
		t.Fatalf("initial location %q, want %q", got, routePath(a.route))
	}
	a.stackPush(route{page: pageArtist, id: 7}, false)
	if got := a.stack.Location(); got != routePath(route{page: pageArtist, id: 7}) {
		t.Fatalf("after push location %q", got)
	}
	a.stackBack()
	if got := a.stack.Location(); got != routePath(route{page: pageHome}) {
		t.Fatalf("after back location %q", got)
	}
	// A tab switch replaces rather than adds.
	a.stackPush(route{page: pageCharts}, true)
	if got := a.stack.Location(); got != routePath(route{page: pageCharts}) {
		t.Fatalf("after replace location %q", got)
	}
}
