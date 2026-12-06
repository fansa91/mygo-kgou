package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
)

// searchResults and searchSuggest search NetEase; tests replace them.
var (
	searchResults = netease.SearchPage
	searchSuggest = netease.SearchSuggest
)

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        netease.SearchType
	label, unit string
}{
	{netease.SearchSongs, "单曲", "首单曲"},
	{netease.SearchArtists, "歌手", "位歌手"},
	{netease.SearchAlbums, "专辑", "张专辑"},
	{netease.SearchPlaylists, "歌单", "个歌单"},
	{netease.SearchUsers, "用户", "位用户"},
	{netease.SearchPodcasts, "听书", "个听书"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  netease.SearchResult
	page paged
	// gen counts the searches this page has been given by its own field.
	// A page that arrives after another one was asked for is dropped.
	gen int
}

// searchLiveDelay is how long typing pauses in the search page's own field
// before it searches for what was typed, as a search per letter would ask
// KuGou for "周", "周杰", "周杰伦" one after another.
const searchLiveDelay = 300 * time.Millisecond

// searchKeepDelay is how long a query searched as it was typed stays on the
// page before it is kept in the history: pausing on the way to "周杰伦" is
// not a search of its own.
const searchKeepDelay = 2 * time.Second

// liveSearch is the field atop a search's page, which searches as it is
// typed: what it holds, what the page shows, and the pauses between them.
type liveSearch struct {
	draft   string      // what the field holds
	query   string      // what the page's results are for
	timer   *time.Timer // waiting for typing to pause
	keep    *time.Timer // waiting to keep the query in the history
	keepFor string      // the query that timer is waiting to keep
	pending bool        // whether a search for draft is waiting to start
	// quiet says the search about to start was chosen from a list rather
	// than typed, so the page it opens leaves the field — and a phone's
	// keyboard — alone.
	quiet bool
	// refocus asks the page to give its field the focus back in the frame
	// it next builds. Searching from the discover page moves the page to a
	// new route, which is a new page to mygo: the field it was typed in is
	// gone, and with it the focus and the phone's keyboard, so a second
	// letter had nowhere to go. The page that takes its place focuses the
	// field again on that frame.
	refocus bool
}

// reset shows q in the page's field and in its results, as opening a search
// made elsewhere does, and gives up whatever was being typed.
func (l *liveSearch) reset(q string) {
	if l.timer != nil {
		l.timer.Stop()
	}
	if l.keep != nil {
		l.keep.Stop()
	}
	*l = liveSearch{draft: q, query: q}
}

// liveTyped asks for the results of what the page's field holds, once
// typing pauses. It runs as the text is typed, so it only sets a loose
// timer and lets that search for it.
func (a *app) liveTyped() {
	l := &a.live
	if a.route.page != pageSearch {
		return
	}
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	q := strings.TrimSpace(l.draft)
	if q == "" || q == l.query {
		l.pending = false
		return
	}
	l.pending = true
	l.timer = time.AfterFunc(searchLiveDelay, func() {
		a.post(func() { a.liveFire(q) })
	})
}

// liveFire searches for q once typing has paused on it, unless the field
// has moved on or the page was left.
func (a *app) liveFire(q string) {
	if strings.TrimSpace(a.live.draft) != q || a.route.page != pageSearch {
		return
	}
	a.liveSearch(q)
}

// liveSearch gives the page over to q: the results showing stay until the
// new ones come, and the query is left out of the history until it stays
// put, so a name typed letter by letter is remembered as one search.
func (a *app) liveSearch(q string) {
	l := &a.live
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	l.pending = false
	// A word chosen from a list is not typing: the page it opens gives its
	// own field no focus, so a phone's keyboard stays down over the results.
	quiet := l.quiet
	l.quiet = false
	if q == "" || q == l.query || a.route.page != pageSearch {
		return
	}
	old := a.route
	r := route{page: pageSearch, query: q, kind: old.kind}
	if r.kind == 0 {
		r.kind = netease.SearchSongs
	}
	l.query = q
	a.route, a.searched, a.query = r, r, q
	// On a phone the system router owns the current screen. A live search
	// changes the route in place rather than opening a page; the router has
	// to be told, or its next frame sees a location that disagrees with the
	// route and puts the old, empty search back — the results the field just
	// found vanish, and typing appears to do nothing. Replace, not push:
	// refining a query is the same screen with a different answer on it.
	a.stackReplaceIfMoved(r)
	// The page is about to be replaced, field and all: the next one gives
	// it the focus back, so that typing goes on where it left off — unless
	// the word was chosen rather than typed.
	l.refocus = !quiet
	if d := a.searches[r]; d != nil && d.page.loaded {
		// Searched for before: what it found is still the answer.
		delete(a.searches, old)
		a.keepSearch(r)
		return
	}
	// The page keeps its data, so what it shows stays while the new
	// results come in, rather than a page of shimmer for each pause.
	d := a.searches[old]
	if d == nil {
		d = &searchData{}
	}
	delete(a.searches, old)
	a.searches[r] = d
	a.refreshSearch(r, d)
	a.keepSearch(r)
}

// liveSubmit searches at once for what the field holds, Enter having no
// reason to wait for typing to pause, and keeps it in the history.
func (a *app) liveSubmit() {
	q := strings.TrimSpace(a.live.draft)
	if q == "" {
		return
	}
	a.liveSearch(q)
	a.rememberSearch(q)
}

// searchChosen searches for a word picked from a list — the day's, the
// history's — rather than typed in the field. A phone gives the field on
// the page that takes its place a key of its own, so the focus — and with
// it the keyboard — stays behind, over results rather than on them.
func (a *app) searchChosen(q string) {
	if a.phone {
		a.searchQuiet++
	}
	a.live.draft, a.live.quiet = q, true
	a.liveSubmit()
}

// refreshSearch loads the first page of a live search in place, replacing
// what the page shows only once the results come. A search asked for after
// this one, or a page of the last search still on its way, lands nowhere.
func (a *app) refreshSearch(r route, d *searchData) {
	d.gen++
	gen := d.gen
	d.page.loading, d.page.err = true, ""
	go func() {
		res, err := searchResults(r.query, r.kind, searchLimit, 0)
		a.post(func() { a.liveSearched(d, gen, res, err) })
	}()
}

// liveSearched takes what a live search found, unless the page has been
// given another query since.
func (a *app) liveSearched(d *searchData, gen int, res netease.SearchResult, err error) {
	if d.gen != gen {
		return
	}
	d.page.loading = false
	if err != nil {
		// The songs of the query before are not this query's: the page
		// goes to what it found, none, with the reason at its foot.
		d.res, d.page.loaded = netease.SearchResult{}, false
		d.page.err = "搜索失败，请稍后再试"
		return
	}
	d.res = res
	d.page.loaded, d.page.more = true, res.Len() > 0 && res.Len() < res.Total
}

// keepSearch remembers r's query once it has stayed on the page a while,
// which is when it was what the listener was after rather than a step on
// the way to it.
func (a *app) keepSearch(r route) {
	l := &a.live
	if l.keep != nil {
		l.keep.Stop()
	}
	l.keepFor = r.query
	l.keep = time.AfterFunc(searchKeepDelay, func() {
		a.post(func() { a.keepSearched(r) })
	})
}

// keepSearched remembers r's query if the page is still showing it.
func (a *app) keepSearched(r route) {
	a.live.keep, a.live.keepFor = nil, ""
	if a.route == r && strings.TrimSpace(a.live.draft) == r.query {
		a.rememberSearch(r.query)
	}
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == 0 {
		kind = netease.SearchSongs
	}
	a.searchFor(route{page: pageSearch, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	gen := d.gen
	offset := d.res.Len()
	go func() {
		res, err := searchResults(r.query, r.kind, searchLimit, offset)
		a.post(func() {
			// Typed on: this is a page of a query the page no longer shows.
			if d.gen != gen {
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			d.res.Append(res)
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.res.Len() < d.res.Total
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	if slices.Equal(history, a.settings.SearchHistory) {
		return
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

// forgetSearch takes one search out of the history, leaving the others.
func (a *app) forgetSearch(q string) {
	kept := make([]string, 0, len(a.settings.SearchHistory))
	for _, s := range a.settings.SearchHistory {
		if s != q {
			kept = append(kept, s)
		}
	}
	if len(kept) == len(a.settings.SearchHistory) {
		return // it was not there
	}
	a.settings.SearchHistory = kept
	a.settings.save()
	// A keep still waiting for its search to settle would put it back.
	if a.live.keepFor == q {
		a.dropKeep()
	}
}

// clearSearchHistory empties the history of searches.
func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	// The search on the page would otherwise be kept again a moment later,
	// as if the history had not just been emptied.
	a.dropKeep()
}

// dropKeep gives up the search waiting to be kept, if one is.
func (a *app) dropKeep() {
	if l := &a.live; l.keep != nil {
		l.keep.Stop()
		l.keep, l.keepFor = nil, ""
	}
}

func (a *app) searchPage(c *ui.Context) {
	r := a.route
	if a.phone && r.query == "" {
		a.discoverPage(c)
		return
	}
	d := a.searches[r]
	header := func(c *ui.Context) { a.searchHeader(c, d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == netease.SearchSongs {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		}
		a.trackRows(c, d.res.Songs, true, header, func(c *ui.Context) {
			a.pageFoot(c, &d.page, more)
			a.searchEmpty(c, d)
		})
		return
	}
	a.scrollPage(c, func() {
		header(c)
		res := &d.res
		switch r.kind {
		case netease.SearchArtists:
			ui.Grid(c).Columns(a.columns(c, 132)).GapX(20).GapY(28).Children(func() {
				for i := range res.Artists {
					a.artistCard(c.Key(res.Artists[i].ID), &res.Artists[i])
				}
			})
		case netease.SearchAlbums:
			a.albumGrid(c, res.Albums)
		case netease.SearchPlaylists:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
				for i := range res.Playlists {
					a.foundPlaylistCard(c.Key(res.Playlists[i].ID), &res.Playlists[i])
				}
			})
		case netease.SearchUsers:
			for i := range res.Users {
				a.userRow(c.Key(res.Users[i].UserID), &res.Users[i])
			}
		case netease.SearchPodcasts:
			for i := range res.Podcasts {
				a.podcastRow(c.Key(res.Podcasts[i].ID), &res.Podcasts[i])
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			return
		}
		a.pageFoot(c, &d.page, more)
		a.searchEmpty(c, d)
	})
}

func (a *app) searchEmpty(c *ui.Context, d *searchData) {
	if d.page.loaded && !d.page.loading && d.res.Len() == 0 {
		a.empty(c, "没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(c *ui.Context, d *searchData) {
	r := a.route
	sub := "搜索"
	at := 0
	for i, k := range searchKinds {
		if k.kind == r.kind {
			at = i
			switch {
			case d.page.loaded && (d.page.loading || a.live.pending):
				// The results shown are the last query's, on their way
				// out: the count they came with would be wrong.
				sub = "搜索 · 正在搜索…"
			case d.page.loaded:
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
	}
	a.heading(c, "“"+r.query+"”", sub)
	// The page searches on its own as the field is typed, so refining a
	// query does not mean going back to the sidebar's field.
	in := a.searchLiveField(c, 36, true)
	in.Margin(0, 0, 14, 0)
	// A fixed field runs off a phone's screen; on a desktop it keeps the
	// width the sidebar was laid out for.
	if a.phone {
		in.FillWidth()
	} else {
		in.Width(400)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(0, 0, 18, 0).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}
		changed := false
		if a.phone {
			// Six kinds wrap to two lines on a narrow screen: the pill
			// row keeps the common switch, and the filter button opens a
			// side drawer listing every kind for a finger to choose.
			ui.Box(c).Grow(1).Basis(0).Children(func() {
				changed = a.segmentedPhone(c.Key("kind"), &at, labels...)
			})
			fb := ui.ButtonBase(c.Key("search-filter")).Size(40, 40).Center().Radius(20).
				FocusRing(false).Label("筛选搜索类型")
			fb.Children(func() { ui.Icon(c, iconFilter).Size(19, 19) })
			if fb.Clicked() {
				hapticSelection()
				a.searchFilterOpen = true
			}
		} else {
			changed = segmented(c.Key("kind"), &at, labels...)
		}
		if changed {
			r.kind = searchKinds[at].kind
			a.show(r)
		}
	})
}

// searchField is the field that searches as it is typed, on the discover
// page and in the header of the results: one key, so that the field a
// searchLiveKey names the results page's field. A word chosen from a list
// is a search the listener did not type: on a phone that field takes a key
// of its own, so the focus does not move with the page onto the results and
// no keyboard comes up over them. Typing keeps the plain key, and with it
// the focus that carries on from letter to letter. The discover page keeps
// the plain key too, so its own field is one element from frame to frame.
func (a *app) searchLiveKey(results bool) string {
	if results && a.phone && a.searchQuiet > 0 {
		return fmt.Sprintf("search-field-%d", a.searchQuiet)
	}
	return "search-field"
}

// search moves from one to the other is the same element, and the focus
// given back to it when the page under it changed.
func (a *app) searchLiveField(c *ui.Context, height float32, results bool) ui.Element {
	in := ui.TextInput(c.Key(a.searchLiveKey(results)), &a.live.draft).
		Placeholder("搜索歌曲、歌手、听书").Label("搜索").FontSize(14).Height(height)
	if a.live.refocus {
		// The page was replaced by this search: the field it is typed in
		// is new, and a phone would have put its keyboard away with the
		// old one.
		in.AutoFocus()
		a.live.refocus = false
	}
	if in.Changed() {
		if a.phone && !results {
			// The discover page offers the searches before it makes one:
			// typing asks for the words KuGou's box would list, rather than
			// searching each letter as it lands and leaving the field
			// behind. The results page's own field still searches as it is
			// typed — there the page is already about this query.
			if q := strings.TrimSpace(a.live.draft); q == "" {
				a.dismissSuggestions()
			} else {
				a.suggest(q)
			}
		} else {
			a.liveTyped()
		}
	}
	if in.Submitted() {
		a.liveSubmit()
	}
	return in
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(c *ui.Context, ar *netease.ArtistProfile) {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(ar.Name)
	hovered := card.Hovered()
	card.Children(func() {
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		art := ui.Box(c).AspectRatio(1).Radius(999)
		if hovered {
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(c, photo, 400, 999) })
		ui.Text(c, ar.Name).FontSize(13).FontWeight(500).SingleLine().AlignSelf(ui.Center)
	})
	if card.Clicked() {
		a.open(route{page: pageArtist, id: ar.ID})
	}
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(c *ui.Context, pl *netease.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	open := func() { a.open(route{page: pagePlaylist, id: pl.ID}) }
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(pl.ID, true) }, open, nil) {
		open()
	}
}

// discoverPage is the phone's 发现 tab when nothing has been searched: a
// field to start from, the day's hot searches, and playlists to browse.
// Without it the tab opens to an empty result list, which reads as broken.
// A field being typed in shows the searches it may be after instead.
func (a *app) discoverPage(c *ui.Context) {
	a.loadHotWords()
	p := a.pal
	a.scrollPage(c, func() {
		ui.Text(c, "发现音乐").FontSize(26).FontWeight(800).LetterSpacing(-0.6).Margin(0, 0, 16, 0)
		a.searchLiveField(c, 40, false).Margin(0, 0, 24, 0).FillWidth()
		if q := strings.TrimSpace(a.live.draft); q != "" {
			a.tipsList(c, q)
			return
		}

		if len(a.hot) > 0 {
			a.section(c, "热搜榜")
			ui.Grid(c).Columns(2).GapX(14).GapY(2).Children(func() {
				for i, w := range a.hot[:min(len(a.hot), hotListed)] {
					word := w
					rankColor := p.faint
					if i < 3 {
						rankColor = p.accent
					}
					row := ui.ButtonBase(c.Key("discover-hot-" + word)).Row().Gap(12).
						AlignItems(ui.Center).MinHeight(34).FocusRing(false).Label(word)
					row.Children(func() {
						ui.Textf(c, "%d", i+1).FontSize(14).FontWeight(700).Width(16).
							FontFeatures("tnum").TextColor(rankColor)
						ui.Text(c, word).FontSize(13.5).Shrink(1).MinWidth(0).SingleLine()
					})
					if row.Clicked() {
						a.searchChosen(word)
					}
				}
			})
		}

		// On the phone the discover tab ends with what the listener has
		// searched before, not the featured lists: those already have a
		// place on the home page.
		ui.Row(c).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
			ui.Text(c, "搜索历史").FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1)
			if len(a.settings.SearchHistory) > 0 {
				if iconButton(c.Key("discover-history-clear"), iconTrash, 15, p.muted, "清空搜索历史").Clicked() {
					a.clearSearchHistory()
				}
			}
		})
		if len(a.settings.SearchHistory) > 0 {
			ui.Row(c).Wrap().Gap(10).Children(func() {
				for _, h := range a.settings.SearchHistory {
					word := h
					label := word
					if r := []rune(label); len(r) > 14 {
						label = string(r[:14]) + "…"
					}
					pill := pillButton(c.Key("discover-history-"+word), iconSearch, label, p.hover, p.text)
					// A chip is a tap to search again and a long press to ask
					// to be rid of it: there is no room on a phone for a
					// cross of its own inside the pill.
					if pill.LongPressed() {
						a.histSheet.open, a.histSheet.word = true, word
						hapticImpact()
						continue
					}
					if pill.Clicked() {
						a.searchChosen(word)
					}
				}
			})
		} else {
			ui.Text(c, "还没有搜索记录").FontSize(13).TextColor(p.faint)
		}
	})
}

// tipsList is what the search box offers for what has been typed: the
// searches KuGou's own box would list under the letters so far, each a tap
// away from its results. The day's searches and the history wait until the
// field is empty again, which is when they are what a listener starts from.
func (a *app) tipsList(c *ui.Context, q string) {
	p := a.pal
	s := &a.suggestions
	if s.query != q {
		a.suggest(q)
	}
	word := func(key, label, shown string) {
		b := ui.ButtonBase(c.Key(key)).Height(46).FillWidth().PaddingX(14).Gap(10).
			AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(shown)
		if b.Hovered() || b.Pressed() {
			b.Background(p.press)
		}
		b.Children(func() {
			ui.Icon(c, iconSearch).Size(15, 15).TextColor(p.muted)
			ui.Text(c, shown).FontSize(14).SingleLine().Shrink(1).MinWidth(0)
		})
		if b.Clicked() {
			a.searchChosen(label)
		}
	}
	ui.Column(c).Clip().Radius(14).Background(p.hover).Children(func() {
		word("tip-query", q, "搜索“"+q+"”")
		if s.query == q {
			for _, w := range s.words {
				if w != q {
					word("tip:"+w, w, w)
				}
			}
		}
		if s.query == q && !s.loading && len(s.words) == 0 {
			ui.Text(c, "没有找到相关搜索").FontSize(12.5).TextColor(p.faint).Padding(10, 14)
		}
	})
}

// historySheetView is what a phone shows when a search in the history is
// held: the one thing a chip there can be asked to do.
func (a *app) historySheetView(c *ui.Context) {
	s := &a.histSheet
	if !s.open {
		return
	}
	word := s.word
	a.sheetActions(c, &s.open, "搜索历史", a.nowPlaying, []mobile.Action{{
		Label:       "删除“" + word + "”",
		Destructive: true,
		OnTap:       func() { a.forgetSearch(word) },
	}})
}
