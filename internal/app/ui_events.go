package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// artistEvents lists what an artist posted, a page at a time.
func (a *app) artistEvents(d *artistData) {
	if d.profile.AccountID == 0 {
		a.empty("这位歌手还没有自己的账号，没有动态")
		return
	}
	ui.Column().Children(func() {
		for i := range d.events {
			// TODO(mygo 1.0): event no longer takes a context: give the key to the element it makes with .Key
			a.event(&d.events[i])
		}
		id := d.profile.ID
		a.pageFoot(&d.eventsPage, func() { a.loadEvents(id) })
		if d.eventsPage.loaded && len(d.events) == 0 {
			a.empty("暂无动态")
		}
	})
}

// event is a post: who posted it, when, what it says, its pictures and
// what it shares, which opens its page.
func (a *app) event(e *netease.Event) {
	p := a.pal
	// TODO(mygo 1.0): .BorderColor(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(12), style.Padding(20, 0), style.BorderColor(p.hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			a.cover(e.User.AvatarURL, 120, 40, 20)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(e.User.Nickname).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(time.UnixMilli(e.Time).Format("2006-01-02 15:04")).Style(style.FontSize(12), style.TextColor(p.muted))
			})
		})
		ct := &e.Content
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if msg := strings.TrimSpace(ct.Msg); msg != "" {
			ui.Text(msg).Style(style.FontSize(14), style.LineHeight(1.6))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct.Forwarded != "" {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ct.Forwarded).Style(style.FontSize(13), style.LineHeight(1.5), style.TextColor(p.muted), style.Padding(10, 12), style.Radius(8), style.Background(p.hover))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(e.Pictures) > 0 {
			ui.Box().Style(style.Columns(style.Repeat(3, style.Fr(1))), style.Gap(8), style.MaxWidth(480)).Children(func() {
				for i, pic := range e.Pictures {
					ui.Box().Key(i).Style(style.AspectRatio(1)).Children(func() { a.coverFill(pic.SquareURL, 400, 8) })
				}
			})
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case ct.Song != nil:
			// A song has no page: its album's shows it.
			s := ct.Song
			a.shared(s.Name, "单曲 · "+s.ArtistNames(), s.Album.PicURL, route{page: pageAlbum, id: s.Album.ID})
		case ct.Album != nil:
			a.shared(ct.Album.Name, "专辑 · "+ct.Album.ArtistNames(), ct.Album.PicURL, route{page: pageAlbum, id: ct.Album.ID})
		case ct.Playlist != nil:
			a.shared(ct.Playlist.Name, "歌单 · "+ct.Playlist.Creator.Nickname, ct.Playlist.Cover(), route{page: pagePlaylist, id: ct.Playlist.ID})
		case ct.Artist != nil:
			a.shared(ct.Artist.Name, "歌手", ct.Artist.Avatar, route{page: pageArtist, id: ct.Artist.ID})
		case ct.Video:
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("分享了视频，暂不支持在应用内观看").Style(style.FontSize(12.5), style.TextColor(p.muted))
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%s 赞 · %s 评论 · %s 转发", count(e.Info.LikedCount), count(e.Info.CommentCount), count(e.Info.ShareCount)).
			Style(style.FontSize(12), style.TextColor(p.muted))
	})
}

// shared is what an event shares, as a card that opens its page, if it
// has one.
func (a *app) shared(name, sub, pic string, r route) {
	p := a.pal
	// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.ButtonBase().Key("shared").Style(style.Gap(12), style.Padding(8), style.Radius(10), style.Align(style.Center), style.Background(p.hover), style.MaxWidth(480)).FocusRing(false).Label(name).Disabled(r.id == 0)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if card.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Style(style.Background(p.press))
	}
	card.Children(func() {
		a.cover(pic, 120, 44, 6)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
		})
	})
	card.OnClick(func() {
		a.open(r)
	})
}
