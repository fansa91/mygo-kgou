package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The heads of the pages of a playlist, an album and an artist share a
// shape: a cover beside the name, what it says about itself, and what it
// says about the music in it. On a phone they are laid out differently,
// as the head of a page is the same on every one of them.

// detailCoverSize is how wide the cover of such a page is. A phone keeps
// the name room beside it: the desktop's 212px leaves too little of a
// narrow screen, and folds the name into a strip. A tablet or a phone in
// landscape has the width for a middle size, so its cover is not left at
// the upright phone's 120px.
func (a *app) detailCoverSize() float32 {
	switch a.layout() {
	case layoutTablet:
		return 168
	case layoutPhone:
		return 120
	default:
		return 212
	}
}

// detailGap is the space between that cover and the text beside it.
func (a *app) detailGap() float32 {
	switch a.layout() {
	case layoutTablet:
		return 22
	case layoutPhone:
		return 16
	default:
		return 28
	}
}

// detailNameSize is the size of the name on such a page.
func (a *app) detailNameSize() float32 {
	switch a.layout() {
	case layoutTablet:
		return 25
	case layoutPhone:
		return 21
	default:
		return 30
	}
}

// phoneDetailHead is the head of a playlist's, an album's or an artist's
// page on a phone: a smaller cover beside the name, and the description
// behind a tap, as there is no room for it under the name. An artist's
// cover is round, the others' are square.
func (a *app) phoneDetailHead(cover, kind, name, meta, desc string, round bool) {
	p := a.pal
	size := a.detailCoverSize()
	radius := float32(12)
	if round {
		radius = size / 2
	}
	// TODO(mygo 1.0): .Gap(a.detailGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Gap(a.detailGap()), s.Align(s.End), s.Padding(0, 0, 12, 0)).Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(size), s.Height(size)).Style(s.Radius(radius), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(cover, 600, radius)
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kind).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.accent))
			// TODO(mygo 1.0): .FontSize(a.detailNameSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(s.FontSize(a.detailNameSize()), s.FontWeight(800), s.LetterSpacing(-0.4), s.MaxLines(2), s.LineHeight(1.25))
			if meta != "" {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(meta).Style(s.FontSize(12), s.TextColor(p.muted))
			}
		})
	})
	a.phoneDetailDesc(name, desc)
}

// phoneDetailDesc is a description on a phone: a few lines of it, and a
// tap on them opens all of it, as the few lines under the name are cut
// off where they end.
func (a *app) phoneDetailDesc(title, desc string) {
	if desc == "" {
		return
	}
	p := a.pal
	b := ui.ButtonBase().Key("desc").Style(s.Direction(s.Vertical), s.Align(s.Start)).FocusRing(false).Label("简介")
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(desc).Style(s.FontSize(12), s.TextColor(p.muted), s.MaxLines(2), s.LineHeight(1.45))
	})
	b.OnClick(func() {
		a.showDesc(title, desc)
	})
}
