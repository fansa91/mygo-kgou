package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// sheetActions is the phone's list of choices coming up from the bottom, as
// iOS's action sheet draws it: a card of rows under a title, and a card of
// cancel under that. mobile.ActionSheet draws the same, but on a phone with
// a home indicator it lays the cancel card out past the window's bottom edge,
// where it is neither seen nor tapped; here the panel is as tall as the rows
// it holds.
//
// A song has a dozen things to do with it, and a sheet of a dozen rows took
// the whole screen, the page that asked for it gone behind it. The rows get
// no more than a little over half the window: what does not fit scrolls
// inside the card, as iOS's longer action sheets do, with the cancel card
// still in sight.
//
//	sheetActions(c, &s.open, "删除歌单", true, []mobile.Action{...})
func (a *app) sheetActions(open *bool, title string, dark bool, acts []mobile.Action) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	_, winH := _, size.Height
	t := c.Theme()
	surface, text, muted, danger, accent := s.Palette.Surface, s.Palette.Text, s.Palette.TextMuted, s.Palette.Danger, s.Palette.Accent
	hairline := s.Palette.Border
	if dark {
		// Over Now Playing, whose colours are its own whatever the theme.
		surface, text, muted = s.Hex("#1c1c1e"), white, white.Alpha(0.55)
		danger, accent = s.Hex("#ff6961"), s.Hex("#5ac8fa")
		hairline = white.Alpha(0.12)
	}
	const rowH float32 = 48
	const headH float32 = 40
	head, rule := float32(0), float32(0)
	if title != "" {
		head, rule = headH, 1
	}
	// The rows, and a rule between each two.
	listH := rowH*float32(len(acts)) + float32(max(len(acts)-1, 0))
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	_, _, bottom, _ := c.SafeArea()
	// The card's room: the sheet's share of the window, less what it keeps
	// for its margins, the gap under the card and the cancel card.
	room := max(winH*0.56-bottom-8-6-rowH, rowH*3)
	shown := min(listH, room)
	scrolls := shown < listH
	// The cards, their rules, the gap between them, the margins around, and
	// the home indicator's room that the sheet takes from what it shows: the
	// sheet is no taller than what it holds, so it rests where it opened
	// rather than at a detent of its own.
	need := head + rule + shown + 8 + 6 + rowH + bottom
	opts := mobile.SheetOptions{
		Detents:   []float32{min(need/max(winH, 1), 0.9)},
		NoGrabber: true,
		Label:     title,
	}
	if dark {
		// The home indicator's strip under the cards shows the panel, not
		// the theme's light background over the player.
		panel := s.Hex("#0b0b0d")
		opts.Background = &panel
	} else {
		// The cards are the surface, and the surface is the page's own
		// colour: without a step under them they have no edge to read, and
		// the rounded corners look square. iOS greys this panel the same way.
		panel := t.Background.Mix(s.RGB(0, 0, 0), 0.06)
		opts.Background = &panel
	}
	mobile.Sheet(open, opts, func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.Padding(0, 8, 8, 8), s.Gap(6), s.Justify(s.End)).Children(func() {
			card := ui.Column().Style(s.Background(surface), s.Radius(14), s.Overflow(s.Clip))
			card.Children(func() {
				if title != "" {
					ui.Column().Style(s.Height(head), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 20, 0, 20)).Children(func() {
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(muted), s.SingleLine(true))
					})
					ui.Box().Style(s.Height(1), s.Background(hairline))
				}
				rows := func() {
					for i, act := range acts {
						if i > 0 {
							ui.Box().Style(s.Height(1), s.Background(hairline))
						}
						color := text
						if act.Destructive {
							color = danger
						}
						row := ui.ButtonBase().Key(i).Style(s.Height(rowH), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).
							FocusRing(false).Label(act.Label).Disabled(act.Disabled)
						if act.Disabled {
							// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
							row.Style(ui.LiveOpacity(0.4))
						}
						// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
						if row.Pressed() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Style(s.Background(surface2(dark)))
						}
						row.Children(func() {
							ui.Text(act.Label).Style(s.FontSize(16.5), s.TextColor(color), s.SingleLine(true))
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if row.Clicked() && !act.Disabled {
							*open = false
							if act.OnTap != nil {
								act.OnTap()
							}
						}
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if scrolls {
					// A rule between the card's top and its rows would
					// scroll away with them; the rows keep their own.
					// TODO(mygo 1.0): .Height(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.ScrollView().Key("rows").Style(s.Height(shown)).Scrollbars(false).Children(rows)
					return
				}
				ui.Column().Children(rows)
			})
			// Cancel is a card of its own, away from the rows, so a thumb
			// cannot mistake it for one of them.
			cancel := ui.ButtonBase().Key("cancel").Style(s.Height(rowH), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(surface), s.Radius(14)).FocusRing(false).Label("取消")
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if cancel.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				cancel.Style(s.Background(surface2(dark)))
			}
			cancel.Children(func() {
				ui.Text("取消").Style(s.FontSize(16.5), s.FontWeight(600), s.TextColor(accent))
			})
			// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			cancel.OnClick(func() {
				*open = false
			})
		})
	})
}

// surface2 is a card's colour as a finger presses it.
func surface2(dark bool) s.Color {
	if dark {
		return s.Hex("#2c2c2e")
	}
	return s.Hex("#e5e5ea")
}
