package app

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along. A click on one opens the comments. The
// listener turns them on (settings.HotComments).

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows, and the
// comment shown in one, kept as it fades away.
type quietState struct {
	track  int64
	lines  int // how many lines they were found among
	quiets []lyrics.Quiet
	cm     *netease.Comment
	dim    *ui.Animated // how far in the comment showing has come
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (a *app) quietComment(tr *netease.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*netease.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	if qs.track != tr.ID || qs.lines != len(lines) || qs.quiets == nil {
		qs.track, qs.lines = tr.ID, len(lines)
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if len(lines) == 0 && loaded && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*netease.Comment
	if cs := &a.comments; cs.track == tr.ID {
		for i := range cs.hot.list {
			if n := utf8.RuneCountInString(cs.hot.list[i].Content); n > 0 && n <= quietRunes {
				hot = append(hot, &cs.hot.list[i])
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietShown returns how far a hot comment has come in on el, the
// lyrics, from 0 to 1, keeping it to show as it goes, and whether one
// shows now. It is the animation itself, not where it was when the view
// was made: the comment rises in over 600 ms, and the view runs once.
func (a *app) quietShown(_ ui.Element, tr *netease.Track, lines []lyrics.Line, loaded bool) (*ui.Animated, bool) {
	c := ui.Current()
	pl := a.pl
	cm, next := a.quietComment(tr, lines, loaded, pl.Position())
	if pl.Playing() && next > 0 {
		c.After(next+20*time.Millisecond, a.redraw)
	}
	to := float32(0)
	if cm != nil {
		to = 1
	}
	// Made once, then headed for what shows: it comes in and goes out over
	// 600 ms, and the view reads where it is as it is made.
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	if a.quiet.dim == nil {
		a.quiet.dim = ui.NewAnimated(to, fade)
	} else {
		a.quiet.dim.Animate(to, fade)
	}
	if cm != nil {
		a.quiet.cm = cm
	}
	return a.quiet.dim, cm != nil
}

// quietFaded is how much of the lyrics shows under a hot comment.
const quietFaded = 0.06

// quietUnder fades e, the lyrics, under a hot comment as far in as dim,
// and hides it once the comment is all in.
func quietUnder(e ui.Element, dim *ui.Animated) ui.Element {
	if dim == nil {
		return e
	}
	e.Style(
		ui.LiveOpacity(func() float32 {
			if d := dim.Get(); d > 0.01 {
				return 1 - (1-quietFaded)*d
			}
			return 1
		}),
		s.Dynamic(func() s.Attr {
			if dim.Get() > 0.98 {
				return s.Of(s.Invisible(true))
			}
			return s.Of()
		}),
	)
	return e
}

// quietCard shows the hot comment kept, top down the pane, as far in as
// dim.
func (a *app) quietCard(dim *ui.Animated, top float32) {
	a.hotCard(dim, 22, func(card ui.Element) { card.Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(24)) })
}

// stageQuiet shows the hot comment kept in the middle of the stage, w
// wide, its lines sung at f, as far in as dim.
func (a *app) stageQuiet(dim *ui.Animated, f, w float32) {
	if dim == nil {
		return
	}
	ui.Show(func() bool { return dim.Get() > 0.01 && a.quiet.cm != nil }, func() {
		ui.Column().Key("quiet-stage").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
			a.hotCard(dim, min(34, max(24, f*0.55)), func(card ui.Element) { card.Style(s.Width(min(760, w*0.6))) })
		})
	})
}

// hotCard shows the hot comment kept, its words at size, as far in as dim;
// place puts it where it goes.
func (a *app) hotCard(dim *ui.Animated, size float32, place func(ui.Element)) {
	if dim == nil {
		return
	}
	ui.Show(func() bool { return dim.Get() > 0.01 && a.quiet.cm != nil }, func() { a.hotCardBody(dim, size, place) })
}

// hotCardBody is the card hotCard shows, made once the comment is in.
func (a *app) hotCardBody(dim *ui.Animated, size float32, place func(ui.Element)) {
	cm := a.quiet.cm
	card := ui.ButtonBase().Key("quiet").Style(s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14)).FocusRing(false).Label("查看评论")
	place(card)
	// Each comment rises in on its own as it takes the last one's place:
	// the card is made anew with the comment, and comes in then.
	rise := ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}}
	in := ui.NewAnimated(0, rise)
	in.Animate(1, rise)
	card.Style(
		s.Opacity(func() float32 { return min(dim.Get(), max(0, in.Get())) }),
		s.Y(func() float32 { return (1 - in.Get()) * 16 }),
		s.Hover(s.Background(white.Alpha(0.06))),
	)
	card.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
			ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
			ui.Text("热评").Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
		})
		ui.Text(cm.Content).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			a.avatar(cm.User.AvatarURL, 22, white.Alpha(0.1))
			ui.Text(cm.User.Nickname).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if cm.LikedCount > 0 {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, 6), s.TextColor(white.Alpha(0.45))).Children(func() {
					ui.Icon(iconThumb).Style(s.Width(13), s.Height(13))
					ui.Text(count(cm.LikedCount)).Style(s.FontSize(12), s.FontFeatures("tnum"))
				})
			}
		})
	})
	// TODO(mygo 1.0): this handler changes a.npPane, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	card.OnClick(func() {
		a.setPane(paneComments)
	})
}
