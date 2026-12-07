package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// artistLinks shows a track's artists as its credits read, each a link to
// their page in color, brightening to hover under the pointer, and then,
// with album, a link to its album. An artist NetEase has no page for,
// credited by name alone, is plain text. An episode's host and podcast,
// in its artists' and album's place, link to the podcast's page.
func (a *app) artistLinks(tr *netease.Track, color, hover style.Color, album ...bool) ui.Element {
	podcast := route{page: pagePodcast, id: tr.PodcastID}
	return ui.RichText(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ar := range tr.Artists {
			if i > 0 {
				ui.Text(", ")
			}
			switch {
			case tr.PodcastID != 0:
				// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
				a.link(ar.Name, color, hover, podcast)
			case ar.ID != 0:
				// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
				a.link(ar.Name, color, hover, route{page: pageArtist, id: ar.ID})
			default:
				ui.Text(ar.Name)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			ui.Text(" — ")
			switch {
			case tr.PodcastID != 0:
				// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
				a.link(tr.Album.Name, color, hover, podcast)
			case tr.Album.ID != 0:
				// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
				a.link(tr.Album.Name, color, hover, route{page: pageAlbum, id: tr.Album.ID})
			default:
				ui.Text(tr.Album.Name)
			}
		}
	}).Style(style.TextColor(color))
}

// link is text in a RichText that opens a page.
func (a *app) link(text string, color, hover style.Color, r route) {
	link := ui.Link(text, "").Style(style.TextColor(color))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if link.Hovered() {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		link.Style(style.TextColor(hover))
	}
	// Once built: a song's row is in a list, which a new page resets.
	link.OnClick(func() { a.openPage(r) })
}

// openPage opens a page in the main window, from wherever a link to it
// shows: over Now Playing, which closes, or the notch.
func (a *app) openPage(r route) {
	a.open(r)
	a.showMain()
	a.redraw()
}

// openArtist opens an artist's page in the main window.
func (a *app) openArtist(id int64) { a.openPage(route{page: pageArtist, id: id}) }

// These load an artist, their songs, albums and events from NetEase, and
// follow them; tests replace them.
var (
	artistDetail      = netease.ArtistDetail
	artistLatestSongs = netease.ArtistLatestSongs
	albumsBy          = netease.ArtistAlbums
	accountEvents     = netease.Events
	followArtist      = netease.FollowArtist
)

// artistData is what the app has of an artist: who they are, with their
// most popular songs, and their newest songs, albums and events once
// asked for.
type artistData struct {
	profile       *netease.ArtistProfile
	loading       bool
	err           string
	latest        []netease.Track
	latestLoading bool
	latestErr     string
	albums        []netease.AlbumProfile
	albumsPage    paged
	events        []netease.Event
	eventsPage    paged
	eventsBefore  int64 // the time of the last event loaded, the next page's start
	following     bool  // a follow or unfollow is on its way
}

// What an artist's page lists: their songs, the most popular or the
// newest, their albums, or their events.
const (
	artistHot = iota
	artistLatest
	artistAlbums
	artistEvents
)

// latestCount is how many of an artist's newest songs their page lists;
// albumsPage and eventsPage how many albums and events load at a time.
const (
	latestCount = 100
	albumsPage  = 30
	eventsPage  = 20
)

func (a *app) artist(id int64) *artistData {
	d := a.artists[id]
	if d == nil {
		d = &artistData{}
		a.artists[id] = d
	}
	return d
}

// loadArtist loads an artist's page, and what it lists.
func (a *app) loadArtist(id int64) {
	d := a.artist(id)
	switch a.artistTab {
	case artistLatest:
		a.loadLatest(id)
	case artistAlbums:
		if !d.albumsPage.loaded {
			a.loadAlbums(id)
		}
	}
	if d.profile != nil || d.loading {
		if a.artistTab == artistEvents && !d.eventsPage.loaded {
			a.loadEvents(id)
		}
		return
	}
	d.loading, d.err = true, ""
	go func() {
		ar, err := artistDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "歌手加载失败"
				return
			}
			d.profile = ar
			// Their events are their account's, which their profile names.
			if a.artistTab == artistEvents && a.route == (route{page: pageArtist, id: id}) {
				a.loadEvents(id)
			}
		})
	}()
}

func (a *app) loadLatest(id int64) {
	d := a.artist(id)
	if d.latest != nil || d.latestLoading {
		return
	}
	d.latestLoading, d.latestErr = true, ""
	go func() {
		songs, err := artistLatestSongs(id, latestCount)
		a.post(func() {
			d.latestLoading = false
			if err != nil {
				d.latestErr = "歌曲加载失败"
				return
			}
			d.latest = songs
		})
	}()
}

// loadAlbums loads the next page of an artist's albums.
func (a *app) loadAlbums(id int64) {
	d := a.artist(id)
	if d.albumsPage.loading {
		return
	}
	d.albumsPage.loading, d.albumsPage.err = true, ""
	offset := len(d.albums)
	go func() {
		albums, more, err := albumsBy(id, albumsPage, offset)
		a.post(func() {
			d.albumsPage.loading = false
			if err != nil {
				d.albumsPage.err = "专辑加载失败"
				return
			}
			d.albums = append(d.albums, albums...)
			d.albumsPage.loaded, d.albumsPage.more = true, more && len(albums) > 0
		})
	}()
}

// loadEvents loads the next page of an artist's events, once their profile
// says whose they are.
func (a *app) loadEvents(id int64) {
	d := a.artist(id)
	if d.profile == nil || d.profile.AccountID == 0 || d.eventsPage.loading {
		return
	}
	d.eventsPage.loading, d.eventsPage.err = true, ""
	uid, before := d.profile.AccountID, d.eventsBefore
	if !d.eventsPage.loaded {
		before = -1
	}
	go func() {
		events, last, more, err := accountEvents(uid, eventsPage, before)
		a.post(func() {
			d.eventsPage.loading = false
			if err != nil {
				d.eventsPage.err = "动态加载失败"
				return
			}
			d.events = append(d.events, events...)
			d.eventsPage.loaded = true
			// A page that starts no earlier would load forever.
			d.eventsPage.more = more && len(events) > 0 && (before == -1 || last < before)
			d.eventsBefore = last
		})
	}()
}

// toggleFollow follows an artist, or unfollows them, at once, going back if
// NetEase refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleFollow(id int64) {
	d := a.artist(id)
	if d.profile == nil || d.following {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	ar := d.profile
	follow := !ar.Followed
	ar.Followed, d.following = follow, true
	go func() {
		err := followArtist(id, follow)
		a.post(func() {
			d.following = false
			switch {
			case err != nil:
				ar.Followed = !follow
				a.toast = "操作失败，请稍后再试"
			case follow:
				a.toast = "已关注"
			default:
				a.toast = "已取消关注"
			}
		})
	}()
}

// artistPage shows who an artist is over their songs, the most popular or
// the newest, their albums or their events.
func (a *app) artistPage() {
	id := a.route.id
	d := a.artist(id)
	if d.profile == nil {
		if !d.loading {
			a.centered(d.err, func() { a.loadArtist(id) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.artistHeaderSkeleton(s) })
		return
	}
	header := func() { a.artistHeader(d) }
	switch a.artistTab {
	case artistAlbums:
		a.scrollPage(func() {
			header()
			a.albumGrid(d.albums)
			a.pageFoot(&d.albumsPage, func() { a.loadAlbums(id) })
			if d.albumsPage.loaded && len(d.albums) == 0 {
				a.empty("暂无专辑")
			}
		})
		return
	case artistEvents:
		a.scrollPage(func() {
			header()
			a.artistEvents(d)
		})
		return
	}
	songs := d.profile.Songs
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.artistTab == artistLatest {
		switch {
		case d.latest != nil:
			songs = d.latest
		case d.latestLoading:
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		default:
			songs = nil
			header = func() {
				a.artistHeader(d)
				ui.Column().Style(style.Padding(40, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d.latestErr).Style(style.TextColor(a.pal.muted), style.FontSize(13))
					ui.Button("重试").Key("retry").OnClick(func() {
						a.loadLatest(d.profile.ID)
					})
				})
			}
		}
	}
	a.trackRows(songs, true, header)
}

// scrollPage scrolls a page of cards and rows, inset as one of tracks is:
// a tab of a page that lists tracks puts its header in the same place.
func (a *app) scrollPage(content func()) {
	c := ui.Current()
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key(a.route).TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, a.listPad(), bottom+32, a.listPad())).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark(c)
		content()
	})
}

// scrollPageFlush is scrollPage without the insets at its sides, for a page
// that holds something at its top as it scrolls: an element keeps to the
// scroll's edge, which is its padding box, so a heading that stays put has
// to span the page's full width to cover what passes under it. Its blocks
// carry the insets themselves.
func (a *app) scrollPageFlush(content func()) {
	c := ui.Current()
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key(a.route).TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, 0, bottom+32, 0)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark(c)
		content()
	})
}

// empty says a list has nothing in it.
func (a *app) empty(msg string) {
	// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(msg).Style(style.FontSize(13), style.TextColor(a.pal.muted), style.Padding(40, 0), style.AlignSelf(style.Center))
}

// artistPhotoSize is the width of an artist's round photo on their page.
const artistPhotoSize = 212

// profilePhotoSize is the round photo beside the name on an artist's or the
// listener's own page. A phone keeps the rest of the row for the name and
// its buttons: the desktop's 212px leaves under 100px on a 390px screen,
// which folds the name into a strip.
func (a *app) profilePhotoSize() float32 {
	if a.phone {
		return 108
	}
	return artistPhotoSize
}

// profileGap is the space between that photo and the text beside it.
func (a *app) profileGap() float32 {
	if a.phone {
		return 16
	}
	return 28
}

func (a *app) artistHeader(d *artistData) {
	p := a.pal
	ar := d.profile
	// What the buttons play: the songs listed, or else the most popular.
	songs := ar.Songs
	if a.artistTab == artistLatest && d.latest != nil {
		songs = d.latest
	}
	size := a.profilePhotoSize()
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	var meta []string
	if aka := distinct(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
		meta = append(meta, strings.Join(aka, " / "))
	}
	if ar.MusicSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 首歌曲", ar.MusicSize))
	}
	if ar.AlbumSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 张专辑", ar.AlbumSize))
	}
	desc := strings.TrimSpace(ar.BriefDesc)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		a.phoneDetailHead(photo, "歌手", ar.Name, strings.Join(meta, " · "), desc, true)
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 20, 0)).Children(func() {
			a.artistActions(ar, songs)
		})
	} else {
		// TODO(mygo 1.0): .Gap(a.profileGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(a.profileGap()), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
			// TODO(mygo 1.0): .Radius(size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(size/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
				a.coverFill(photo, 600, size/2)
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("歌手").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text(ar.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))
				if desc != "" {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strings.ReplaceAll(desc, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
				}
				ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
					a.artistActions(ar, songs)
				})
			})
		})
	}
	tabs := []string{"热门", "最新", "专辑", "动态"}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// The desktop's 24pt segments put four targets a finger cannot hit
		// in the strip beside the title. On a phone the title keeps its row
		// and the choice comes under it, as wide as the page.
		ui.Text(artistTabTitles[a.artistTab]).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(12, 0, 12, 0))
		a.segmentedTabs(&a.artistTab, tabs, "歌手的内容", func() { a.loadArtist(ar.ID) })
		return
	}
	ui.Row().Style(style.Align(style.Center), style.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text(artistTabTitles[a.artistTab]).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3))
		ui.Spacer()
		// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
		segmented(&a.artistTab, func() { a.loadArtist(ar.ID) }, tabs...)
	})
}

// artistActions are the buttons under an artist's name: play, shuffle and
// follow. They are the same on a phone and on a desktop.
func (a *app) artistActions(ar *netease.ArtistProfile, songs []netease.Track) {
	p := a.pal
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(songs, firstPlayable(songs))
	})
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
		if !a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(songs, firstPlayable(songs))
	})
	icon, label := iconPlus, "关注"
	if ar.Followed {
		icon, label = iconCheck, "已关注"
	}
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(icon, label, p.hover.Over(p.bg), p.text).OnClick(func() {
		a.toggleFollow(ar.ID)
	})
}

var artistTabTitles = [...]string{"歌曲", "歌曲", "专辑", "动态"}

func (a *app) artistHeaderSkeleton(s shimmer) {
	size := a.profilePhotoSize()
	// TODO(mygo 1.0): .Gap(a.profileGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(a.profileGap()), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
		s.bone(size/2).Style(style.Width(size), style.Height(size))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			s.text(12, 1.3).Style(style.Width(24))
			s.text(30, 1.2).Style(style.Width(style.Percent(32)))
			s.text(13, 1.3).Style(style.Width(160))
			ui.Column().Style(style.Margin(2, 0, 0, 0)).Children(func() {
				s.text(12.5, 1.45).Style(style.Width(style.Percent(78)))
				s.text(12.5, 1.45).Style(style.Width(style.Percent(52)))
			})
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				s.bone(18).Style(style.Width(92), style.Height(36))
				s.bone(18).Style(style.Width(120), style.Height(36))
			})
		})
	})
	a.section("歌曲")
}

// distinct returns ss without empty strings, nor any after its first: an
// artist's translated name is often among their aliases too.
func distinct(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
