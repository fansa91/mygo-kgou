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
	open  *ui.Signal[bool]
	title string
	body  string
}

// showDesc asks to see a description in full.
func (a *app) showDesc(title, body string) {
	// The dialog the view holds is opened, not replaced: the 1.0 view runs
	// once, and a signal it does not follow shows nothing.
	if a.desc.open == nil {
		a.desc.open = ui.NewSignal(false)
	}
	a.desc.title, a.desc.body = title, body
	a.desc.open.Set(true)
}

// descDialog is the dialog a phone shows a description in.
func (a *app) descDialog() {
	c := ui.Current()
	p := a.pal
	d := &a.desc
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	ui.DialogBase(d.open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.4)))
		// A phone's screen is narrow: the panel takes what it can, and the
		// text inside it scrolls, so a long description is all there.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		size := c.Size().Get()
		w, h := size.Width, size.Height
		width := min(float32(420), w-48)
		panel.Style(s.Width(width), s.MaxHeight(h-120), s.Padding(20, 20, 16, 20), s.Radius(18), s.Gap(10),
			s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.45)}),
			s.Enter(s.Scale(0.94)), s.Exit(s.Scale(0.96)),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}),
		).Key("description")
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
		pillButton(nil, "关闭", p.hover.Over(p.bg), p.text).OnClick(func() {
			d.open.Set(false)
		})
	})

}
