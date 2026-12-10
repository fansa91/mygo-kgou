package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// albumDetail loads an album from NetEase; tests replace it.
var albumDetail = netease.AlbumDetail

// albumData is what the app has of an album.
type albumData struct {
	album *netease.AlbumProfile
}

// cachedAlbum is the album if it has been fetched, and nil until then.
func (a *app) cachedAlbum(id int64) *netease.AlbumProfile {
	a.albumMu.Lock()
	defer a.albumMu.Unlock()
	if d := a.albums[id]; d != nil {
		return d.album
	}
	return nil
}

// keepAlbum remembers an album, so a page opened again shows at once.
func (a *app) keepAlbum(id int64, al *netease.AlbumProfile) {
	a.albumMu.Lock()
	defer a.albumMu.Unlock()
	a.albums[id] = &albumData{album: al}
}

// fetchAlbum is the album page's fetch: what the cache has, from the service
// otherwise. It runs off the main thread — the page cancels it as it goes,
// and what it makes of an album it no longer shows is dropped as it lands.
func (a *app) fetchAlbum(ctx context.Context, id int64) (*netease.AlbumProfile, error) {
	if al := a.cachedAlbum(id); al != nil {
		return al, nil
	}
	al, err := albumDetail(id)
	if err != nil {
		return nil, err
	}
	if al == nil {
		return nil, errNoAlbum
	}
	a.keepAlbum(id, al)
	return al, nil
}

// errNoAlbum is what a fetch that came back with nothing reports.
var errNoAlbum = errors.New("no album")

// albumPage shows an album. Its songs come off the main thread, so the page
// says so while they do and says what went wrong if they do not: ui.Loading
// holds the skeleton until the songs arrive, and ui.Errored shows the failure
// with the retry that asks again, rather than the page keeping a loading flag
// and an error string of its own.
func (a *app) albumPage() {
	id := a.route.id
	if al := a.cachedAlbum(id); al != nil {
		// Fetched before: no wait, and nothing to go wrong.
		a.trackRows(al.Songs, false, func() { a.albumHeader(al) })
		return
	}
	ui.Errored(func(_ error, reset func()) {
		a.centered("专辑加载失败", reset)
	}, func() {
		ui.Loading(func() {
			s := a.pageShimmer()
			a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
		}, func() {
			album := ui.NewAsync(func() int64 { return id }, a.fetchAlbum)
			// The rows are made as the album lands, under the skeleton until
			// it does: a read of an album still on its way holds what reads
			// it, which is why they are made in a DynamicOn of their own.
			ui.DynamicOn(album.Get, func(al *netease.AlbumProfile) {
				a.trackRows(al.Songs, false, func() { a.albumHeader(al) })
			})
		})
	})
}

func (a *app) albumHeader(al *netease.AlbumProfile) {
	p := a.pal
	var meta []string
	for _, ar := range al.Artists {
		meta = append(meta, ar.Name)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(al.Songs)))
	if al.PublishTime > 0 {
		meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006-01-02"))
	}
	desc := strings.TrimSpace(al.Description)
	if a.phone {
		// A phone has no room for a cover beside the name and a row of
		// buttons under it: the cover is smaller, and the buttons have a
		// row of their own, which wraps as it must.
		a.phoneDetailHead(al.PicURL, "专辑", al.Name, strings.Join(meta, " · "), desc, false)
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 20, 0)).Children(func() {
			pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayQueue(al.Songs, firstPlayable(al.Songs))
			})
		})
		return
	}
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(al.PicURL, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text("专辑").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(al.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			ui.RichText(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(meta)
			}).Style(style.FontSize(13), style.TextColor(p.muted))
			if desc != "" {
				ui.Text(strings.ReplaceAll(desc, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(al.Songs, firstPlayable(al.Songs))
				})
			})
		})
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(albums []netease.AlbumProfile) {
	ui.Box().Style(style.Columns(style.Repeat(a.columns(156), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range albums {
			a.albumCard(&albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(al *netease.AlbumProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(al.Name)
	hovered := hoveredBy(card)
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(10),
			style.Y(func() float32 {
				if hovered.Get() {
					return -3
				}
				return 0
			}),
			style.Shadow(func() style.BoxShadow {
				if hovered.Get() {
					return style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
				}
				return style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
			}),
			ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: ui.Snappy}),
		)
		art.Children(func() { a.coverFill(al.PicURL, 400, 10) })
		ui.Text(al.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		a.open(route{page: pageAlbum, id: al.ID})
	})
}
