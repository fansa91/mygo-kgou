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
	a.touchSuggest()
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := searchSuggest(q)
		a.post(func() {
			// Typed on, or searched since.
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.words, s.items = res.Words, suggestionList(res)
			a.touchSuggest()
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{}
	a.touchSuggest()
}

// touchSuggest says what the search field's popup lists has changed: the
// popup is made when it opens, so its body follows this to be made anew.
func (a *app) touchSuggest() {
	if a.suggestSig == nil {
		return
	}
	a.suggestSig.Set(a.suggestSig.Peek() + 1)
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
	p := a.pal
	// The field lights while it holds the focus, and cools when it loses it.
	field := ui.Row().Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(7), style.Radius(9), style.Align(style.Center), style.Margin(0, 0, 14, 0),
		style.Dynamic(func() style.Attr {
			if a.searchBox.Focused() {
				return style.Of(
					style.Background(p.bg),
					style.Shadow(style.BoxShadow{Spread: 3, Color: p.accent.Alpha(0.25)}),
					style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)),
					ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Snappy}),
				)
			}
			return style.Of(
				style.Background(p.hover),
				style.BorderWidth(1), style.BorderColor(p.hairline),
				ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Snappy}),
			)
		}),
	)
	field.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14)).Style(style.TextColor(p.muted))
		cb := ui.ComboboxBase(a.query)
		in := cb.Input
		in.Placeholder("搜索歌曲、歌手、听书").Label("搜索")
		// On a search's page this field refines it as it is typed, the
		// same as the one the page has.
		in.OnChange(func() {
			q := strings.TrimSpace(a.query.Get())
			if a.route.page == pageSearch {
				a.live.draft.Set(q)
				a.liveTyped()
			}
			// What the popup offers follows the query: typed on, it asks
			// KuGou's box for words once the typing pauses; emptied, it
			// goes back to the searches before. A text the popup itself
			// put there, as an option is chosen, asks for nothing: the
			// options have closed by then.
			switch {
			case q == "":
				a.dismissSuggestions()
			case cb.Open():
				a.suggest(q)
			}
		})
		in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(13)).Key("search")
		in.Ref(&a.searchBox)
		cb.Popup(func(panel ui.Element) {
			panel.Style(style.Width(360), style.Padding(6), style.Margin(8, 0, 0, 0), style.Radius(12),
				style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
				style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}))
			// The popup is made when it opens and kept while it shows: what
			// it lists follows what is typed and what KuGou answers, so its
			// body reads them in a binding rather than as it is made.
			ui.Dynamic(func() {
				q := strings.TrimSpace(a.query.Get())
				a.suggestSig.Get()
				// What the options are made of arrives as data does, which
				// the page counts: the popup follows it too.
				a.dataSig.Get()
				s := &a.suggestions
				option := func(key, label string) ui.Element {
					// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): the highlight the arrows move is the
					// option's Checked state, which a style follows: s.Checked(…) here.
					row := cb.Item(label).Style(style.MinHeight(36), style.Padding(6, 10), style.Gap(10), style.Radius(7), style.Align(style.Center), style.Hover(style.Background(p.hover))).Label(label)
					row.OnClick(func() { a.choose(key, q) })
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
								chip := cb.Item(w).Style(style.MinHeight(28), style.Padding(3, 7), style.Gap(6), style.Radius(7), style.Align(style.Center), style.Hover(style.Background(p.hover)))
								chip.OnClick(func() { a.choose("hot:"+w, q) })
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
		})
		in.OnSubmit(func() {
			q := strings.TrimSpace(a.query.Get())
			if q != "" {
				cb.Close()
				a.search(q)
			}
		})
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if a.phone {
		// Chosen, not typed: the results should fill the screen, not the
		// keyboard. The field on the page that takes its place is a new
		// element, but one of 1.0 keeps the focus of the field it replaced:
		// it is taken away here.
		a.searchQuiet++
		a.live.refocus = false
		if a.live.focus != nil {
			a.live.focus.Set(0)
		}
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query.Set(h)
		a.search(h)
		return
	}
	if w, ok := strings.CutPrefix(key, "hot:"); ok {
		a.query.Set(w)
		a.search(w)
		return
	}
	if w, ok := strings.CutPrefix(key, "word:"); ok {
		a.query.Set(w)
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
			a.query.Set(sg.route.query)
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
