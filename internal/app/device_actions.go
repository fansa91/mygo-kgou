package app

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/localfolder"
	"netease-music-mygo/internal/netease"
)

// This file gathers the device calls a listener can feel: the share sheet
// and the haptics. The share sheet opens on phones and on macOS and
// Windows; Linux has none (MyGo reports ErrUnsupported), where sharing
// falls back to the clipboard. The haptics are a no-op off a phone. Both
// are safe to call from code shared by both shells. Each is a package
// variable so tests can replace it without the system's sheet.

// share opens the system share sheet. Tests replace it.
var share = func(o mygo.ShareOptions) error { return mygo.Share(o) }

// The haptics a phone plays for an action. Selection is the lightest tick,
// for a choice that changes what is shown; impact is for a physical-feeling
// action like a transport key or a drag that snaps. Tests replace these.
var (
	hapticSelection = func() { mygo.Haptics.Selection() }
	hapticImpact    = func() { mygo.Haptics.Light() }
)

// shareTrack shares a song through the system sheet. The URL is the song's
// page (a podcast program links to its album). A file of the listener's own
// has no page to share, so it shares only the name. Where the system has
// no sheet — Linux — the link is copied instead, and said so.
func (a *app) shareTrack(tr *netease.Track) {
	o := mygo.ShareOptions{Text: tr.Name + " - " + tr.ArtistNames()}
	if url := tr.URL(); url != "" {
		o.URL = url
	}
	err := share(o)
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, mygo.ErrNoWindow) {
		what, copied := "歌名和歌手", o.Text
		if o.URL != "" {
			what, copied = "链接", o.URL
		}
		if copyText(copied) == nil {
			a.toast = "这个系统没有分享面板，已复制" + what
		} else {
			a.toast = "分享失败"
		}
		a.showToast()
		return
	}
	if err != nil {
		a.toast = "分享失败"
		a.showToast()
	}
}

// shareFile hands a file of the listener's own to another app through the
// system sheet. A phone has no file manager to show the file in, so this is
// what its "share" asks for; the desktops keep revealPath.
func (a *app) shareFile(path string) {
	if path == "" {
		return
	}
	if err := share(mygo.ShareOptions{Files: []string{path}}); err != nil {
		a.toast = "分享失败"
		a.showToast()
	}
}

// safeArea reports the insets the system draws over a window, in DIPs:
// a phone's bars, cutout and keyboard. Tests replace it. On a desktop MyGo
// reports zeros.
var safeArea = func() (top, right, bottom, left float32) {
	in := ui.Current().SafeArea().Get()
	return in.Top, in.Right, in.Bottom, in.Left
}

// safeLayout builds fn now and again whenever the system's insets change.
// The view runs once, so a page that read safeArea and kept the numbers
// would hold the zeros of its first frame: a phone reports its bars a frame
// later, and a keyboard brings new ones as it rises.
func safeLayout(fn func()) {
	ui.DynamicOn(func() ui.Insets { return ui.Current().SafeArea().Get() }, func(ui.Insets) { fn() })
}

// setSystemBars styles the phone's status and navigation bars. Tests replace
// it; on a desktop MyGo turns the call into a no-op.
//
// The style is always sent, Auto included: leaving it out left the bars light
// after Now Playing closed, and light icons over a light page are invisible,
// which is a status bar the listener cannot see.
var setSystemBars = func(style mygo.BarStyle, hidden bool) {
	mygo.SystemBars.SetStyle(style)
	mygo.SystemBars.SetHidden(hidden)
}

// barCall is a change to the phone's native chrome: the player's immersive
// bars, which also take the status bar away, or a tab's title bar hidden on
// its own page while the status bar stays. They run in order on one
// goroutine: a quick open-close must not let an older "show" arrive after a
// newer "hide", and both touch the same native views.
type barCall struct {
	immersive bool
	on        bool
}

var barCalls = make(chan barCall, 16)

func init() {
	go func() {
		for c := range barCalls {
			if c.immersive {
				_ = localfolder.SetImmersive(context.Background(), c.on)
			} else {
				_ = localfolder.SetNavBarHidden(context.Background(), c.on)
			}
		}
	}()
}

func sendBarCall(c barCall) {
	select {
	case barCalls <- c:
	default:
		// The queue is full, which takes a burst no listener can make: drop
		// the oldest so the latest state still wins.
		select {
		case <-barCalls:
		default:
		}
		select {
		case barCalls <- c:
		default:
		}
	}
}

// setImmersive takes away the system stack's own title bar, which sits above
// the app's surface and cannot be covered by anything the app draws. Tests
// replace it; on a desktop there is no such bar to take away.
var setImmersive = func(on bool) {
	if runtime.GOOS != "ios" && runtime.GOOS != "android" {
		return
	}
	sendBarCall(barCall{immersive: true, on: on})
}

// setNavBarHidden takes only the system stack's title bar away, leaving the
// status bar: a tab's own page needs no bar over it, but it does need the
// clock. A page opened from one shows the bar again, for its way back.
// Tests replace it; on a desktop there is no such bar.
var setNavBarHidden = func(on bool) {
	if runtime.GOOS != "ios" && runtime.GOOS != "android" {
		return
	}
	sendBarCall(barCall{on: on})
}

// networkMetered reports whether the current connection costs data, as a
// phone's cellular link does. Tests replace it. It is only asked on a phone,
// after the app is running, where the real call is safe.
var networkMetered = func() bool { return mygo.Network.Status().Metered }

// swipeRowKey identifies a swipable track row. It is a distinct type so a
// row's swipe state cannot collide with the song's own key or its buttons.
type swipeRowKey struct{ id int64 }
