package app

import (
	"fmt"
	"net/url"
	"runtime"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// This file is a controlled pilot of MyGo's native navigation stack
// (ui.Router with SystemStack). On iOS and Android the system then draws the
// navigation bar, a back button, an edge-swipe back and its own page
// transition, and the app stops drawing its own back bar. On desktops and in
// tests MyGo reports it cannot stack, so the app keeps its own drawn pages:
// every existing screen and test runs exactly as before.
//
// The app's own route/history stays the source of truth. The router's stack
// is kept in step with it: open pushes, back and forward pop, a tab switch
// or an in-place search replaces. The router only supplies the system stack
// and page titles; content is still built from a.route.

// systemStackOS reports whether this build runs on a phone whose system can
// present a navigation stack. It is a variable so tests can exercise the
// gate without a device.
var systemStackOS = func() bool {
	return runtime.GOOS == "ios" || runtime.GOOS == "android"
}

// systemStackActive reports whether the native stack is in use on this frame.
func (a *app) systemStackActive() bool {
	return a.phone && a.stack != nil && systemStackOS()
}

// routePath encodes a route as a router location. The page and id identify a
// page; a search's query and kind are in the URL query so two different
// searches are two stack entries, while refining the same search replaces
// its entry. MyGo treats a path with a different query as the same page for
// state, which is what a search wants.
func routePath(r route) string {
	return fmt.Sprintf("/p/%d/%d?q=%s&k=%d", r.page, r.id, url.QueryEscape(r.query), r.kind)
}

// parseRoutePath is the inverse of routePath. It lets the router drive a.route
// when the system navigates (an edge swipe or hardware back calls the router
// directly, without going through the app's own back/open).
func parseRoutePath(p string) route {
	u, err := url.Parse(p)
	if err != nil {
		return route{}
	}
	var page, id, kind int
	fmt.Sscanf(u.Path, "/p/%d/%d", &page, &id)
	fmt.Sscanf(u.Query().Get("k"), "%d", &kind)
	q, _ := url.QueryUnescape(u.Query().Get("q"))
	return route{page: pageKind(page), id: int64(id), query: q, kind: netease.SearchType(kind)}
}

// initStack makes the router once, on the first frame that will use it. It
// starts at the page the app already shows, so the first system screen is
// that page and there is nothing to go back to.
func (a *app) initStack() {
	if a.stack != nil || !a.phone || !systemStackOS() {
		return
	}
	a.stack = ui.NewRouter(routePath(a.route))
	a.stack.SystemStack = true
	a.stackAt = a.stack.Location()
}

// followStack watches where the stack is. A router's View runs once for each
// page it shows, not once a frame as 0.x did, so the builder below only hears
// a page it never made: a page that comes back from the history is already
// built, and the app would keep showing the page the system left.
func (a *app) followStack() {
	if a.stack == nil {
		return
	}
	ui.Watch(func() string { return a.stack.Location() }, func(string, string) { a.followStackRoute() })
}

// followStackRoute keeps the app's route and history in step when the system
// moves the stack itself (edge swipe or hardware back), without going through
// the app's back/open functions.
func (a *app) followStackRoute() {
	loc := a.stack.Location()
	if a.stackBusy || loc == a.stackAt {
		// The app put it there itself, going back or forward through its
		// own history: it has done what this would do.
		return
	}
	a.stackAt = loc
	want := parseRoutePath(loc)
	if want == a.route {
		return
	}
	old := a.route
	a.route, a.navDir = want, -1
	a.setNowPlaying(false)
	if len(a.history) > 0 && a.history[len(a.history)-1] == want {
		a.forward = append(a.forward, old)
		a.history = a.history[:len(a.history)-1]
	} else {
		idx := -1
		for i := len(a.history) - 1; i >= 0; i-- {
			if a.history[i] == want {
				idx = i
				break
			}
		}
		if idx >= 0 {
			a.forward = append(a.forward, a.history[idx+1:]...)
			a.history = a.history[:idx]
		} else {
			a.history = append(a.history, old)
		}
	}
	a.load(want)
	// The pages follow the route through its signal: a page built once does
	// not read the field again.
	if a.pageSig != nil && a.pageSig.Peek() != want {
		a.pageSig.Set(want)
	}
}

// stackPush/stackBack/stackForward keep the router's history in step with
// the app's own. They are no-ops off a system-stack phone.
func (a *app) stackPush(r route, replace bool) {
	if !a.systemStackActive() {
		return
	}
	p := routePath(r)
	a.stackMoving(func() {
		if replace {
			a.stack.Replace(p)
		} else {
			a.stack.Push(p)
		}
	})
}

func (a *app) stackBack() {
	if a.systemStackActive() {
		a.stackMoving(a.stack.Back)
	}
}

func (a *app) stackForward() {
	if a.systemStackActive() {
		a.stackMoving(a.stack.Forward)
	}
}

// stackMoving runs fn, which moves the stack, and remembers where it took it:
// the watcher of followStack hears the move as it happens, and would read it
// as the system's.
func (a *app) stackMoving(fn func()) {
	a.stackBusy = true
	defer func() { a.stackBusy = false }()
	fn()
	a.stackAt = a.stack.Location()
}

// stackReplaceIfMoved is a fallback for the few places that call show
// directly rather than open (a search refining its own page). It keeps the
// router on the page that is shown without adding history.
func (a *app) stackReplaceIfMoved(r route) {
	if a.systemStackActive() && a.stack.Location() != routePath(r) {
		a.stackMoving(func() { a.stack.Replace(routePath(r)) })
	}
}

// syncPhoneNavBar hides the system stack's title bar over a tab's own page,
// whose own heading already says what it is (the day's greeting, 发现音乐,
// the songs, the account), and shows it over a page opened from one, which
// needs its back arrow. It is asked once per route, not per frame: the bar
// is native, and setting it every frame is waste. While Now Playing is open
// the bar is the player's to hide, status bar and all, so it is left alone.
func (a *app) syncPhoneNavBar(npOpen bool) {
	if !a.phone || npOpen || !a.systemStackActive() {
		return
	}
	hide := a.isPhoneTabRoot(a.route)
	if hide == a.navHidden && a.route == a.navRoute {
		return
	}
	a.navHidden, a.navRoute = hide, a.route
	setNavBarHidden(hide)
}
