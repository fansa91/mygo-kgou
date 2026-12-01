package app

import (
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
func (a *app) sheetActions(c *ui.Context, open *bool, title string, dark bool, acts []mobile.Action) {
	_, winH := c.Size()
	t := c.Theme()
	surface, text, muted, danger, accent := t.Surface, t.Text, t.TextMuted, t.Danger, t.Accent
	hairline := t.Border
	if dark {
		// Over Now Playing, whose colours are its own whatever the theme.
		surface, text, muted = ui.Hex("#1c1c1e"), white, white.Alpha(0.55)
		danger, accent = ui.Hex("#ff6961"), ui.Hex("#5ac8fa")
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
		panel := ui.Hex("#0b0b0d")
		opts.Background = &panel
	} else {
		// The cards are the surface, and the surface is the page's own
		// colour: without a step under them they have no edge to read, and
		// the rounded corners look square. iOS greys this panel the same way.
		panel := t.Background.Mix(ui.RGB(0, 0, 0), 0.06)
		opts.Background = &panel
	}
	mobile.Sheet(c, open, opts, func() {
		ui.Column(c).Grow(1).Basis(0).Padding(0, 8, 8, 8).Gap(6).Justify(ui.End).Children(func() {
			card := ui.Column(c).Background(surface).Radius(14).Clip()
			card.Children(func() {
				if title != "" {
					ui.Column(c).Height(head).Center().PaddingX(20).Children(func() {
						ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(muted).SingleLine()
					})
					ui.Box(c).Height(1).Background(hairline)
				}
				rows := func() {
					for i, act := range acts {
						if i > 0 {
							ui.Box(c).Height(1).Background(hairline)
						}
						color := text
						if act.Destructive {
							color = danger
						}
						row := ui.ButtonBase(c.Key(i)).Height(rowH).FillWidth().AlignItems(ui.Center).Justify(ui.Center).
							FocusRing(false).Label(act.Label).Disabled(act.Disabled)
						if act.Disabled {
							row.Opacity(0.4)
						}
						if row.Pressed() {
							row.Background(surface2(dark))
						}
						row.Children(func() {
							ui.Text(c, act.Label).FontSize(16.5).TextColor(color).SingleLine()
						})
						if row.Clicked() && !act.Disabled {
							*open = false
							if act.OnTap != nil {
								act.OnTap()
							}
						}
					}
				}
				if scrolls {
					// A rule between the card's top and its rows would
					// scroll away with them; the rows keep their own.
					ui.Scroll(c.Key("rows")).Height(shown).Scrollbars(false).Children(rows)
					return
				}
				ui.Column(c).Children(rows)
			})
			// Cancel is a card of its own, away from the rows, so a thumb
			// cannot mistake it for one of them.
			cancel := ui.ButtonBase(c.Key("cancel")).Height(rowH).FillWidth().AlignItems(ui.Center).Justify(ui.Center).
				FocusRing(false).Label("取消").Background(surface).Radius(14)
			if cancel.Pressed() {
				cancel.Background(surface2(dark))
			}
			cancel.Children(func() {
				ui.Text(c, "取消").FontSize(16.5).FontWeight(600).TextColor(accent)
			})
			if cancel.Clicked() {
				*open = false
			}
		})
	})
}

// surface2 is a card's colour as a finger presses it.
func surface2(dark bool) ui.Color {
	if dark {
		return ui.Hex("#2c2c2e")
	}
	return ui.Hex("#e5e5ea")
}
