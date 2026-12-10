package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// searchFilterDrawer is the phone's side panel listing every kind of search,
// as a Material navigation drawer. It opens from the filter button beside the
// search page's kind pills, which is where six kinds no longer fit in a row.
// Choosing one searches again as that kind and closes the drawer.
func (a *app) searchFilterDrawer() {
	// The view is made once: the drawer follows what opens it.
	ui.Dynamic(func() {
		if !a.phone || !a.searchFilterOpen.Get() {
			return
		}
		p := a.pal
		r := a.route
		mobile.Drawer(a.searchFilterOpen, mobile.DrawerOptions{}, func() {
			ui.Column().Style(s.Grow(1), s.Padding(16, 0, 0, 0)).Children(func() {
				ui.Text("搜索类型").Style(s.FontSize(18), s.FontWeight(700), s.Padding(0, 20, 10, 20))
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, k := range searchKinds {
					kind := k.kind
					label := k.label
					row := ui.ButtonBase().Key("filter-"+label).Style(s.Width(s.Fill), s.Height(46), s.Padding(0, 20, 0, 20), s.Gap(12), s.Radius(0), s.Align(s.Center)).FocusRing(false).Label(label)
					fg := p.text
					if kind == r.kind {
						fg = p.accent
					}
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					row.Style(s.TextColor(fg))
					row.Children(func() {
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconSearch).Style(s.Width(17), s.Height(17)).Style(s.TextColor(fg))
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(fg))
						if kind == r.kind {
							ui.Box().Style(s.Grow(1))
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(iconCheck).Style(s.Width(16), s.Height(16)).Style(s.TextColor(fg))
						}
					})
					// TODO(mygo 1.0): this handler changes a.searchFilterOpen, r.kind, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					row.OnClick(func() {
						hapticSelection()
						a.searchFilterOpen.Set(false)
						if r.kind != kind {
							r.kind = kind
							a.show(r)
						}
					})
				}
			})
		})
	})
}
