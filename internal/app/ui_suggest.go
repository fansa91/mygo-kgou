package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// hotWords asks KuGou for the day's searches; tests replace it.
var hotWords = netease.HotWords

// hotListed is how many of the day's searches the popup lists: the first
// few, which is what a listener with nothing in mind starts from. The rest
// would push the searches before off the panel.
const hotListed = 8

// historyRoom is how tall the history's rows may grow in the field's popup
// before they scroll: six of them, the older ones a wheel away. Twenty rows
// of them ran the popup's foot under the window's, where nothing can reach
// them.
const historyRoom = float32(6 * 36)

// loadHotWords asks for the day's searches, once, for the search field's
// popup to list while it is empty. They are a suggestion rather than
// something the listener asked for, so failing says nothing: the popup
// lists the history alone.
func (a *app) loadHotWords() {
	if a.hotAsked {
		return
	}
	a.hotAsked = true
	go func() {
		words, err := hotWords()
		a.post(func() { a.hotWordsLoaded(words, err) })
	}()
}

// hotWordsLoaded takes the day's searches, if KuGou named any.
func (a *app) hotWordsLoaded(words []string, err error) {
	if err != nil || len(words) == 0 {
		return
	}
	a.hot = words
}

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	query   string       // what they are for
	words   []string     // the searches it offers: what KuGou's own box lists
	items   []suggestion // the pages those words name, when it names any
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := searchSuggest(q)
		a.post(func() {
			// Typed on, or searched since.
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.words, s.items = res.Words, suggestionList(res)
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{}
}

// suggestionList is the first ten suggestions, the kinds in the order
// NetEase ranks them.
func suggestionList(res netease.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: netease.SearchSongs}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField() {
	c := ui.Current()
	p := a.pal
	field := ui.Row().Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(7), style.Radius(9), style.Align(style.Center), style.Margin(0, 0, 14, 0))
	// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
	if c.Focused(a.searchBox) {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		field.Style(style.Background(p.bg)).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		field.Style(style.Background(p.hover)).Border(1, p.hairline)
	}
	field.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14)).Style(style.TextColor(p.muted))
		// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep a.query in a *ui.Signal and pass it
		cb := ui.ComboboxBase(&a.query).Key("search")
		in := cb.Input.Bind(&a.searchBox).Style(style.Grow(1)).Style(style.MinWidth(0)).
			Placeholder("搜索歌曲、歌手、听书").Style(style.FontSize(13)).Label("搜索")
		q := strings.TrimSpace(a.query)
		// On a search's page this field refines it as it is typed, the
		// same as the one the page has.
		if in.Changed() && a.route.page == pageSearch {
			a.live.draft.Set(q)
			a.liveTyped()
		}
		s := &a.suggestions
		switch {
		case in.Focused() && cb.Open() && q != "":
			a.suggest(q)
		case s.query != "":
			a.dismissSuggestions()
		}
		// Empty, it lists the day's searches and the ones before, if any.
		if q == "" && len(a.settings.SearchHistory) == 0 && len(a.hot) == 0 {
			cb.SetOpen(false)
		}
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, style.AnchorBottomStart, style.AnchorTopStart).
				Width(360).Style(style.Padding(6)).Style(style.Margin(8, 0, 0, 0)).Style(style.Radius(12)).
				Background(p.bg).Border(1, p.hairline).
				Shadow(0, 8, 24, -4, style.RGBA(0, 0, 0, 0.2))
			option := func(key, label string) ui.Element {
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
				row := cb.Item(key).Style(style.MinHeight(36)).Style(style.Padding(6, 10)).Style(style.Gap(10)).Style(style.Radius(7)).AlignItems(style.Center).Label(label)
				if row.Highlighted() {
					row.Style(style.Background(p.hover))
				}
				return row
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q == "" {
				if len(a.hot) > 0 {
					ui.Row().Style(style.Padding(2, 4, 2, 8)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("热搜").Style(style.FontSize(12), style.TextColor(p.muted))
					})
					// Two to a row, ranked down each column, as many as
					// the field's popup has room for over the history.
					ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(6), style.GapY(2), style.Padding(0, 2, 0, 10)).Children(func() {
						for i, w := range a.hot[:min(len(a.hot), hotListed)] {
							rank := p.faint
							if i < 3 {
								rank = p.accent
							}
							// An option of the field's own, so the arrows
							// reach it and a click searches for it.
							// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
							chip := cb.Item("hot:" + w).Style(style.MinHeight(28)).Style(style.Padding(3, 7)).Style(style.Gap(6)).
								Radius(7).AlignItems(style.Center)
							if chip.Highlighted() {
								chip.Style(style.Background(p.hover))
							}
							chip.Children(func() {
								// TODO(mygo 1.0): .TextColor(rank) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(fmt.Sprint(i+1)).Style(style.FontSize(10.5), style.FontWeight(800), style.TextColor(rank))
								ui.Text(w).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
							})
						}
					})
				}
				// The searches before, under the day's: a listener with
				// none of either has nothing to be shown.
				if len(a.settings.SearchHistory) > 0 {
					panel.Label("搜索历史")
					ui.Row().Style(style.Padding(2, 4, 2, 10), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("搜索历史").Style(style.FontSize(12), style.TextColor(p.muted), style.Grow(1))
						// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
						iconButton(iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
					})
					rows := func() {
						for _, h := range a.settings.SearchHistory {
							word := h
							option("history:"+word, word).Children(func() {
								// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(iconSearch).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.muted))
								ui.Text(word).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.Grow(1))
								// Each row takes itself out: the cross is its
								// own button, so it neither searches nor
								// closes the popup.
								// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
								iconButton(iconX, 11, p.muted, "删除“"+word+"”").
									KeepFocus().OnClick(func() {
									a.forgetSearch(word)
								})
							})
						}
					}
					// A history of twenty would put the popup's foot past
					// the window's: the oldest of them scroll inside it.
					if room := historyRoom; float32(len(a.settings.SearchHistory))*36 > room {
						ui.ScrollView().Key("history-rows").Style(style.Height(room)).Children(rows)
					} else {
						ui.Column().Children(rows)
					}
				}
				return
			}
			panel.Label("搜索建议")
			// The query first, which Enter searches as typed.
			option("query", "搜索“"+q+"”").Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconSearch).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.muted))
				ui.Text("搜索“"+q+"”").Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.query == q {
				// What KuGou's own box offers for the half-typed query:
				// searches, not pages, each one a click from its results.
				for _, w := range s.words {
					word := w
					option("word:"+word, word).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconSearch).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.muted))
						ui.Text(word).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					})
				}
				for _, sg := range s.items {
					option(sg.key, sg.kind+"："+sg.name).Children(func() {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(sg.name).Style(style.FontSize(13), style.SingleLine(true))
							if sg.detail != "" {
								// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(sg.detail).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
							}
						})
						// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sg.kind).Style(style.FontSize(11.5), style.TextColor(p.faint))
					})
				}
			}
		})
		// TODO(mygo 1.0): .Chosen is not in 1.0: see docs/ui/migration.md
		if key, ok := cb.Chosen(); ok {
			cb.SetOpen(false)
			a.choose(key, q)
		} else if in.Submitted() && q != "" {
			cb.SetOpen(false)
			a.search(q)
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if a.phone {
		// Chosen, not typed: the results should fill the screen, not the
		// keyboard. The field on the page that takes its place is a new
		// element, so the focus — and with it the keyboard — stays behind.
		a.searchQuiet++
		a.live.refocus = false
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if w, ok := strings.CutPrefix(key, "hot:"); ok {
		a.query = w
		a.search(w)
		return
	}
	if w, ok := strings.CutPrefix(key, "word:"); ok {
		a.query = w
		a.search(w)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
