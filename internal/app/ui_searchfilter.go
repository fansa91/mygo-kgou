package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// searchFilterDrawer is the phone's side panel listing every kind of search,
// as a Material navigation drawer. It opens from the filter button beside the
// search page's kind pills, which is where six kinds no longer fit in a row.
// Choosing one searches again as that kind and closes the drawer.
func (a *app) searchFilterDrawer(c *ui.Context) {
	if !a.phone || !a.searchFilterOpen {
		return
	}
	p := a.pal
	r := a.route
	mobile.Drawer(c, &a.searchFilterOpen, mobile.DrawerOptions{}, func() {
		ui.Column(c).Grow(1).Padding(16, 0, 0, 0).Children(func() {
			ui.Text(c, "搜索类型").FontSize(18).FontWeight(700).Padding(0, 20, 10, 20)
			for _, k := range searchKinds {
				kind := k.kind
				label := k.label
				row := ui.ButtonBase(c.Key("filter-" + label)).FillWidth().Height(46).
					PaddingX(20).Gap(12).Radius(0).AlignItems(ui.Center).FocusRing(false).Label(label)
				fg := p.text
				if kind == r.kind {
					fg = p.accent
				}
				row.TextColor(fg)
				row.Children(func() {
					ui.Icon(c, iconSearch).Size(17, 17).TextColor(fg)
					ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(fg)
					if kind == r.kind {
						ui.Box(c).Grow(1)
						ui.Icon(c, iconCheck).Size(16, 16).TextColor(fg)
					}
				})
				if row.Clicked() {
					hapticSelection()
					a.searchFilterOpen = false
					if r.kind != kind {
						r.kind = kind
						a.show(r)
					}
				}
			}
		})
	})
}
