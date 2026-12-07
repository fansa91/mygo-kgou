package app

import "github.com/egoist/mygo/ui"

// This file collects the decisions about how much room a page has. Two
// things used to be conflated here: the shell a device gets (a desktop's
// sidebar against a phone's tab bar) and the room inside that shell. They
// are separate now. a.phone still picks the shell — an iPad has no use for
// a draggable desktop title bar — but a.layout says how wide the content
// may spread, so a tablet and a phone held sideways are not squeezed into
// the sizes meant for a phone held upright.

const (
	// pagePad is the inset around a page of cards (home, charts, FM, ...).
	pagePad float32 = 40

	// pagePadList is the inset around a page of track rows. It used to be
	// written inline as pagePad - 12 in five files; the value, 28, is what
	// those pages actually laid out with.
	pagePadList float32 = pagePad - 12

	// pagePadListPhone is pagePadList on a narrow phone. A row has 12 of
	// its own on each side; 28 outside that left a phone's songs floating
	// with 40 to the screen edge, a column visibly narrower than the pages
	// of cards around them. 10 puts the words at 22, close to a system
	// list's 16, and gives the name and the artist the width back.
	pagePadListPhone float32 = 10
)

// listPad is the inset on each side of a list of rows, this frame.
func (a *app) listPad() float32 {
	if a.inLayout(layoutPhone) {
		return pagePadListPhone
	}
	return pagePadList
}

// layoutMode is how much room the content of a page has. It is decided by
// the viewport each frame, not fixed to the OS: a phone turned sideways or
// an iPad gets the roomier sizes a narrow upright phone cannot use.
type layoutMode uint8

const (
	layoutPhone   layoutMode = iota // a narrow, upright phone
	layoutTablet                    // a tablet, or a phone in landscape
	layoutDesktop                   // a desktop window
)

// tabletFrom is the viewport width at which content stops being laid out
// for an upright phone. The widest common upright phone is about 430 DIPs;
// a landscape phone and every iPad start well above this. Keeping the line
// at 700 leaves slates of every size on the roomier side.
const tabletFrom float32 = 700

// pickLayout maps the device's shell and the viewport to a layout mode.
// A desktop always has room; a phone-sized shell is roomy only if its
// viewport is wide enough, which is how a landscape phone or a tablet
// escapes the narrow-phone sizes.
func pickLayout(phone bool, w float32) layoutMode {
	if !phone {
		return layoutDesktop
	}
	if w >= tabletFrom {
		return layoutTablet
	}
	return layoutPhone
}

// layout returns the mode decided for this frame. It is refreshed in
// view(), so resizing a desktop window or rotating a phone takes effect
// without a restart.
func (a *app) layout() layoutMode { return a.curLayout }

// inLayout reports whether the current frame uses any of the modes given.
func (a *app) inLayout(ms ...layoutMode) bool {
	for _, m := range ms {
		if a.curLayout == m {
			return true
		}
	}
	return false
}

// layoutFromContext refreshes a.curLayout from the viewport. view() calls
// it once a frame, before any page builds, so every page reads the same
// decision.
func (a *app) layoutFromContext() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	w, _ := size.Width, _
	a.curLayout = pickLayout(a.phone, w)
}
