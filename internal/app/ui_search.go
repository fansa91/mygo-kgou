package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
	draft   *ui.Signal[string] // what the field holds
	query   string             // what the page's results are for
	timer   *time.Timer        // waiting for typing to pause
	keep    *time.Timer        // waiting to keep the query in the history
	keepFor string             // the query that timer is waiting to keep
	pending bool               // whether a search for draft is waiting to start
	// focus is which of the page's fields has the keyboard, by the number
	// that field was built with, or none. A field made again in its place
	// keeps the focus by itself, so a search chosen from a list, rather
	// than typed, takes it away here — which no key of an element does.
	focus *ui.Signal[int64]
	// field counts the fields built, each with a number of its own: two of
	// them may show at once, a page under another on a phone's stack.
	field int64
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
	draft := l.draft
	if draft == nil {
		draft = ui.NewSignal(q)
	} else {
		draft.Set(q)
	}
	// The fields on their way follow the focus of the one before: a new
	// signal would give it up, and the keyboard with it, as the page they
	// are built on is not new to the field that takes their place.
	focus := l.focus
	if focus == nil {
		focus = ui.NewSignal(int64(0))
	} else {
		focus.Set(0)
	}
	*l = liveSearch{draft: draft, focus: focus, query: q}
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
	q := strings.TrimSpace(l.draft.Get())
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
	if strings.TrimSpace(a.live.draft.Get()) != q || a.route.page != pageSearch {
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
	a.route, a.searched = r, r
	a.query.Set(q)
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
	// The view is made once: the page follows the route only when it is
	// told, as a live search changes it in place rather than opening one.
	// Once the data is where the page looks for it, so that the page the
	// route builds finds it there.
	show := func() {
		if a.pageSig.Peek() != r {
			a.pageSig.Set(r)
		}
	}
	if d := a.searches[r]; d != nil && d.page.loaded {
		// Searched for before: what it found is still the answer.
		delete(a.searches, old)
		show()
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
	show()
	a.refreshSearch(r, d)
	a.keepSearch(r)
}

// liveChanged runs as the listener types in the page's own field: a phone
// offers the searches before it makes one, and the results page searches
// as it is typed.
func (a *app) liveChanged(results bool) {
	if a.phone && !results {
		// The discover page offers the searches before it makes one:
		// typing asks for the words KuGou's box would list, rather than
		// searching each letter as it lands and leaving the field behind.
		// The results page's own field still searches as it is typed —
		// there the page is already about this query.
		if q := strings.TrimSpace(a.live.draft.Get()); q == "" {
			a.dismissSuggestions()
		} else {
			a.suggest(q)
		}
		return
	}
	a.liveTyped()
}

// liveSubmit searches at once for what the field holds, Enter having no
// reason to wait for typing to pause, and keeps it in the history.
func (a *app) liveSubmit() {
	q := strings.TrimSpace(a.live.draft.Get())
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
	a.live.draft.Set(q)
	a.live.quiet = true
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
		a.touch()
		return
	}
	d.res = res
	d.page.loaded, d.page.more = true, res.Len() > 0 && res.Len() < res.Total
	// The page is made from what the search found as it is built: it shows
	// them when it is told they came.
	a.touch()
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
	if a.route == r && strings.TrimSpace(a.live.draft.Get()) == r.query {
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
		a.setNowPlaying(false)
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
				a.touch()
				return
			}
			d.res.Append(res)
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.res.Len() < d.res.Total
			// The page is made from these as it is built: it shows the
			// results when it is told they came.
			a.touch()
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
	// The chips are made from the history as it was: the page is built again.
	a.touch()
}

// clearSearchHistory empties the history of searches.
func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	// The search on the page would otherwise be kept again a moment later,
	// as if the history had not just been emptied.
	a.dropKeep()
	// The chips are made from the history as it was: the page is built again.
	a.touch()
}

// dropKeep gives up the search waiting to be kept, if one is.
func (a *app) dropKeep() {
	if l := &a.live; l.keep != nil {
		l.keep.Stop()
		l.keep, l.keepFor = nil, ""
	}
}

func (a *app) searchPage() {
	r := a.route
	if a.phone && r.query == "" {
		a.discoverPage()
		return
	}
	d := a.searches[r]
	header := func() { a.searchHeader(d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == netease.SearchSongs {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		a.trackRows(d.res.Songs, true, header, func() {
			a.pageFoot(&d.page, more)
			a.searchEmpty(d)
		})
		return
	}
	a.scrollPage(func() {
		header()
		res := &d.res
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch r.kind {
		case netease.SearchArtists:
			// TODO(mygo 1.0): .Columns(a.columns(132)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(132), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range res.Artists {
					// TODO(mygo 1.0): artistCard no longer takes a context: give the key to the element it makes with .Key
					a.artistCard(&res.Artists[i])
				}
			})
		case netease.SearchAlbums:
			a.albumGrid(res.Albums)
		case netease.SearchPlaylists:
			// TODO(mygo 1.0): .Columns(a.columns(156)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(156), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range res.Playlists {
					// TODO(mygo 1.0): foundPlaylistCard no longer takes a context: give the key to the element it makes with .Key
					a.foundPlaylistCard(&res.Playlists[i])
				}
			})
		case netease.SearchUsers:
			for i := range res.Users {
				// TODO(mygo 1.0): userRow no longer takes a context: give the key to the element it makes with .Key
				a.userRow(&res.Users[i])
			}
		case netease.SearchPodcasts:
			for i := range res.Podcasts {
				// TODO(mygo 1.0): podcastRow no longer takes a context: give the key to the element it makes with .Key
				a.podcastRow(&res.Podcasts[i])
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
			return
		}
		a.pageFoot(&d.page, more)
		a.searchEmpty(d)
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && !d.page.loading && d.res.Len() == 0 {
		a.empty("没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(d *searchData) {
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
	a.heading("“"+r.query+"”", sub)
	// The page searches on its own as the field is typed, so refining a
	// query does not mean going back to the sidebar's field.
	in := a.searchLiveField(36, true)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	in.Style(style.Margin(0, 0, 14, 0))
	// A fixed field runs off a phone's screen; on a desktop it keeps the
	// width the sidebar was laid out for.
	if a.phone {
		in.Style(style.Width(style.Fill))
	} else {
		in.Style(style.Width(400))
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(0, 0, 18, 0)).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}
		pick := func() {
			r.kind = searchKinds[at].kind
			a.show(r)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.phone {
			// Six kinds wrap to two lines on a narrow screen: the pill
			// row keeps the common switch, and the filter button opens a
			// side drawer listing every kind for a finger to choose.
			ui.Box().Style(style.Grow(1), style.Basis(0)).Children(func() {
				// TODO(mygo 1.0): segmentedPhone no longer takes a context: give the key to the element it makes with .Key
				a.segmentedPhone(&at, pick, labels...)
			})
			fb := ui.ButtonBase().Key("search-filter").Style(style.Width(40), style.Height(40)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(20)).
				FocusRing(false).Label("筛选搜索类型")
			fb.Children(func() { ui.Icon(iconFilter).Style(style.Width(19), style.Height(19)) })
			// TODO(mygo 1.0): this handler changes a.searchFilterOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			fb.OnClick(func() {
				hapticSelection()
				a.searchFilterOpen.Set(true)
			})
		} else {
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			a.segmented(&at, pick, labels...)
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
func (a *app) searchLiveField(height float32, results bool) ui.Element {
	key := a.searchLiveKey(results)
	in := ui.TextInput(a.live.draft).
		Placeholder("搜索歌曲、歌手、听书").
		OnChange(func() { a.liveChanged(results) }).
		OnSubmit(func() { a.liveSubmit() })
	// The field holds the focus by number, so that a search chosen from a
	// list leaves it, keyboard and all: the field of 1.0 that takes the
	// place of the one that had the focus takes it too.
	if a.live.focus != nil {
		a.live.field++
		in.FocusBind(a.live.focus, a.live.field)
	}
	// The page was replaced by this search: the field it is typed in is
	// new, and a phone would have put its keyboard away with the old one.
	// A query typed here keeps the focus as the results come in — the page
	// is built again for each of them — while a word chosen from a list
	// leaves it be.
	if a.live.refocus || (results && a.searchQuiet == 0) {
		in.AutoFocus()
		a.live.refocus = false
	}
	return in.Key(key).Label("搜索").Style(style.FontSize(14), style.Height(height))
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(ar *netease.ArtistProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(ar.Name)
	hovered := hoveredBy(card)
	card.Children(func() {
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(999), style.Shadow(func() style.BoxShadow {
			if hovered.Get() {
				return style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
			}
			return style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
		}), ui.Animate(&ui.Transition{Shadow: true, Animation: ui.Snappy}))
		art.Children(func() { a.coverFill(photo, 400, 999) })
		ui.Text(ar.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	card.OnClick(func() {
		a.open(route{page: pageArtist, id: ar.ID})
	})
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(pl *netease.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	open := func() { a.open(route{page: pagePlaylist, id: pl.ID}) }
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(pl.ID, true) }, open, nil, open)
}

// discoverPage is the phone's 发现 tab when nothing has been searched: a
// field to start from, the day's hot searches, and playlists to browse.
// Without it the tab opens to an empty result list, which reads as broken.
// A field being typed in shows the searches it may be after instead.
func (a *app) discoverPage() {
	a.loadHotWords()
	p := a.pal
	a.scrollPage(func() {
		ui.Text("发现音乐").Style(style.FontSize(26), style.FontWeight(800), style.LetterSpacing(-0.6), style.Margin(0, 0, 16, 0))
		a.searchLiveField(40, false).Style(style.Margin(0, 0, 24, 0), style.Width(style.Fill))
		if q := strings.TrimSpace(a.live.draft.Get()); q != "" {
			a.tipsList(q)
			return
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.hot) > 0 {
			a.section("热搜榜")
			ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(14), style.GapY(2)).Children(func() {
				for i, w := range a.hot[:min(len(a.hot), hotListed)] {
					word := w
					rankColor := p.faint
					if i < 3 {
						rankColor = p.accent
					}
					row := ui.ButtonBase().Key("discover-hot-"+word).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.MinHeight(34)).FocusRing(false).Label(word)
					row.Children(func() {
						// TODO(mygo 1.0): .TextColor(rankColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d", i+1).Style(style.FontSize(14), style.FontWeight(700), style.Width(16), style.FontFeatures("tnum"), style.TextColor(rankColor))
						ui.Text(word).Style(style.FontSize(13.5), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
					})
					row.OnClick(func() {
						a.searchChosen(word)
					})
				}
			})
		}

		// On the phone the discover tab ends with what the listener has
		// searched before, not the featured lists: those already have a
		// place on the home page.
		ui.Row().Style(style.Align(style.Center), style.Margin(34, 0, 14, 0)).Children(func() {
			ui.Text("搜索历史").Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1))
			if len(a.settings.SearchHistory) > 0 {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(iconTrash, 15, p.muted, "清空搜索历史").OnClick(func() {
					a.clearSearchHistory()
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.settings.SearchHistory) > 0 {
			ui.Row().Style(style.Wrap(true), style.Gap(10)).Children(func() {
				for _, h := range a.settings.SearchHistory {
					word := h
					label := word
					if r := []rune(label); len(r) > 14 {
						label = string(r[:14]) + "…"
					}
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pill := pillButton(iconSearch, label, p.hover, p.text)
					// A chip is a tap to search again and a long press to ask
					// to be rid of it: there is no room on a phone for a
					// cross of its own inside the pill.
					pill.OnLongPress(func() {
						a.histSheet.word = word
						a.histSheet.open.Set(true)
						hapticImpact()
					})
					pill.OnClick(func() {
						a.searchChosen(word)
					})
				}
			})
		} else {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("还没有搜索记录").Style(style.FontSize(13), style.TextColor(p.faint))
		}
	})
}

// tipsList is what the search box offers for what has been typed: the
// searches KuGou's own box would list under the letters so far, each a tap
// away from its results. The day's searches and the history wait until the
// field is empty again, which is when they are what a listener starts from.
func (a *app) tipsList(q string) {
	p := a.pal
	s := &a.suggestions
	if s.query != q {
		a.suggest(q)
	}
	word := func(key, label, shown string) {
		b := ui.ButtonBase().Key(key).Style(
			style.Height(46), style.Width(style.Fill), style.Padding(0, 14, 0, 14), style.Gap(10),
			style.Align(style.Center), style.Justify(style.Start),
			style.Hover(style.Background(p.press)), style.Pressed(style.Background(p.press)),
		).FocusRing(false).Label(shown)
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconSearch).Style(style.Width(15), style.Height(15)).Style(style.TextColor(p.muted))
			ui.Text(shown).Style(style.FontSize(14), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		b.OnClick(func() {
			a.searchChosen(label)
		})
	}
	// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Overflow(style.Clip), style.Radius(14), style.Background(p.hover)).Children(func() {
		word("tip-query", q, "搜索“"+q+"”")
		if s.query == q {
			for _, w := range s.words {
				if w != q {
					word("tip:"+w, w, w)
				}
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.query == q && !s.loading && len(s.words) == 0 {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("没有找到相关搜索").Style(style.FontSize(12.5), style.TextColor(p.faint), style.Padding(10, 14))
		}
	})
}

// historySheetView is what a phone shows when a search in the history is
// held: the one thing a chip there can be asked to do.
func (a *app) historySheetView() {
	s := &a.histSheet
	// The view is made once: whether the sheet shows, and which word it is
	// about, are followed as they change.
	ui.Dynamic(func() {
		if !s.open.Get() {
			return
		}
		word := s.word
		a.sheetActions(s.open, "搜索历史", a.nowPlaying, []mobile.Action{{
			Label:       "删除“" + word + "”",
			Destructive: true,
			OnTap:       func() { a.forgetSearch(word) },
		}})
	})
}
