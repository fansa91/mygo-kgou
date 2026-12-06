package app

import (
	"context"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/localfolder"
	"netease-music-mygo/internal/netease"
)

// This file gathers the device calls a listener can feel: the share sheet
// and the haptics. Both are no-ops on a desktop (MyGo reports ErrUnsupported
// there), so they are safe to call from code shared by both shells. Each is
// a package variable so tests can replace it without a phone.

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
// has no page to share, so it shares only the name.
func (a *app) shareTrack(tr *netease.Track) {
	o := mygo.ShareOptions{Text: tr.Name + " - " + tr.ArtistNames()}
	if url := tr.URL(); url != "" {
		o.URL = url
	}
	_ = share(o)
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
	}
}

// safeArea reports the insets the system draws over a window, in DIPs:
// a phone's bars, cutout and keyboard. Tests replace it. On a desktop MyGo
// reports zeros.
var safeArea = func(c *ui.Context) (top, right, bottom, left float32) {
	return c.SafeArea()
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

// immersiveCalls keeps the native bar changes in order: a quick open-close
// must not let an older "show" arrive after a newer "hide". One slot is
// enough — a superseded request is replaced by the latest state.
var immersiveCalls = make(chan bool, 1)

func init() {
	go func() {
		for on := range immersiveCalls {
			_ = localfolder.SetImmersive(context.Background(), on)
		}
	}()
}

// setImmersive takes away the system stack's own title bar, which sits above
// the app's surface and cannot be covered by anything the app draws. Tests
// replace it; on a desktop there is no such bar to take away.
var setImmersive = func(on bool) {
	if runtime.GOOS != "ios" && runtime.GOOS != "android" {
		return
	}
	select {
	case immersiveCalls <- on:
	default:
		<-immersiveCalls
		immersiveCalls <- on
	}
}

// networkMetered reports whether the current connection costs data, as a
// phone's cellular link does. Tests replace it. It is only asked on a phone,
// after the app is running, where the real call is safe.
var networkMetered = func() bool { return mygo.Network.Status().Metered }

// swipeRowKey identifies a swipable track row. It is a distinct type so a
// row's swipe state cannot collide with the song's own key or its buttons.
type swipeRowKey struct{ id int64 }
