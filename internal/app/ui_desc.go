package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// descSheet is a description a phone cannot show in full where it lies: the
// few lines under a playlist's, an album's or an artist's name are cut off,
// so the phone asks for it in a dialog of its own, with the whole of it to
// scroll through.
type descSheet struct {
	open  bool
	title string
	body  string
}

// showDesc asks to see a description in full.
func (a *app) showDesc(title, body string) {
	a.desc = descSheet{open: true, title: title, body: body}
}

// descDialog is the dialog a phone shows a description in.
func (a *app) descDialog() {
	c := ui.Current()
	p := a.pal
	d := &a.desc
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep d.open in a *ui.Signal and pass it
	ui.DialogBase(&d.open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.4)))
		// A phone's screen is narrow: the panel takes what it can, and the
		// text inside it scrolls, so a long description is all there.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		size := c.Size().Get()
		w, h := size.Width, size.Height
		width := min(float32(420), w-48)
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		panel.Style(s.Width(width)).Style(s.MaxHeight(h-120)).Style(s.Padding(20, 20, 16, 20)).Style(s.Radius(18)).Style(s.Gap(10)).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, s.RGBA(0, 0, 0, 0.45)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		ui.Text(d.title).Style(s.FontSize(17), s.FontWeight(700), s.MaxLines(2), s.LineHeight(1.3))
		// The room the text has: what it needs, up to what the screen
		// leaves once the title and the button have theirs, so that a long
		// description scrolls and a short one leaves the panel small.
		lines := float32(len([]rune(d.body))/22 + 1)
		body := min(max(lines*21, 21), h-260)
		// TODO(mygo 1.0): .Height(body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(s.Height(body)).ScrollbarInsets(s.Pad(0, 0, 4, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.body).Style(s.FontSize(13), s.TextColor(p.muted), s.LineHeight(1.6))
		})
		// TODO(mygo 1.0): this handler changes d.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, "关闭", p.hover.Over(p.bg), p.text).OnClick(func() {
			d.open = false
		})
	}).Key("description")

}
