package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/kugou"
	"netease-music-mygo/internal/netease"
)

// These load a page of a thread's comments, like a comment or unlike it, and
// write one, a comment of the listener's or the answer to theirs; tests
// replace them.
var (
	threadComments   = netease.ThreadComments
	likeComment      = netease.LikeComment
	commentsLikeable = netease.CommentsLikeable
	sendComment      = netease.SendComment
	replyComment     = netease.ReplyComment
	commentWords     = netease.CommentHotWords
	commentsByWord   = netease.CommentsByWord
)

// commentTabs are the two pages the comments show: the 精彩 ones KuGou ranks
// first, and the 最新 ones written most recently.
const (
	commentTabHot = "精彩" // most liked first
	commentTabNew = "最新" // most recent first
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commentPage is how many comments a page loads, and where it is in them:
// each commentPage loads its own pages and remembers its own scroll.
type commentPage struct {
	list    []netease.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	page    int // the next page to ask for, 1-based
	scroll  ui.ScrollState
}

// commentState is the comments of the song or episode Now Playing shows:
// the 精彩 ones and the 最新 ones, each on its own page with its own place.
type commentState struct {
	track  int64
	thread string      // whose comments they are, as NetEase names it
	hot    commentPage // 精彩: most liked, paginated on its own
	latest commentPage // 最新: most recent, paginated on its own
	active string      // commentTabHot or commentTabNew
	// The words listeners keep using in them, which the service sends with
	// the comments, and the one the pages are filtered by.
	words     []string
	wordsFor  int64 // the song the words are of
	wordsBusy bool
	word      string // "" for all of them
	// What the listener is writing, and the comment it answers when it is
	// an answer rather than a comment of their own.
	draft     string
	answer    netease.Comment
	answering bool
	sending   bool
}

// commentPageSize is how many comments a page loads.
const commentPageSize = 30

// activePage is the page the comments are showing now: 精彩 or 最新.
func (cs *commentState) activePage() *commentPage {
	if cs.active == commentTabNew {
		return &cs.latest
	}
	return &cs.hot
}

// commentsFor makes the comments those of tr, loading their first page
// once it changed: Now Playing does it as it shows, for the count on the
// pane's tab.
func (a *app) commentsFor(tr *netease.Track) *commentState {
	cs := &a.comments
	if tr.Local() || tr.Cloud {
		// A file of the listener's own is on no service, and has nothing
		// to ask for.
		*cs = commentState{}
		return cs
	}
	if cs.track != tr.ID {
		*cs = commentState{track: tr.ID, thread: tr.Thread(), active: commentTabHot}
		a.loadComments()
		a.loadCommentWords(tr.ID)
	}
	return cs
}

// loadCommentWords reads the words the song's comments keep using, once.
func (a *app) loadCommentWords(id int64) {
	cs := &a.comments
	if cs.wordsBusy || cs.wordsFor == id {
		return
	}
	cs.wordsBusy = true
	go func() {
		words, err := commentWords(id)
		a.post(func() {
			cs.wordsBusy = false
			cs.wordsFor = id
			if err != nil {
				return
			}
			cs.words = words
		})
	}()
}

// pickWord filters the comments by a hot word, or clears the filter when the
// word is the one already shown.
func (a *app) pickWord(word string) {
	cs := &a.comments
	if cs.word == word {
		word = ""
	}
	cs.word = word
	cs.active = commentTabHot
	// The page the filtered comments fill starts over.
	cs.hot = commentPage{}
	a.loadComments()
}

// loadComments loads the next page of the comments' tab that is showing.
func (a *app) loadComments() {
	cs := &a.comments
	cp := cs.activePage()
	if cp.loading {
		return
	}
	thread, page := cs.thread, cp.page
	if page == 0 {
		page = 1
	}
	cp.loading, cp.err = true, ""
	go func() {
		order := kugou.CommentsHot
		if cs.active == commentTabNew {
			order = kugou.CommentsNew
		}
		var pageRes *netease.Comments
		var err error
		if word := cs.word; word != "" {
			// A word filters the comments of the song itself.
			pageRes, err = commentsByWord(cs.track, word, page, commentPageSize)
		} else {
			pageRes, err = threadComments(thread, order, page, commentPageSize)
		}
		a.post(func() {
			if cs.thread != thread {
				return
			}
			cp.loading = false
			if err != nil {
				cp.err = "评论加载失败"
				return
			}
			cp.loaded = true
			var list []netease.Comment
			if cs.active == commentTabHot {
				list = pageRes.Hot
			} else {
				list = pageRes.Latest
			}
			// New comments shift the pages: those already shown come again.
			seen := make(map[int64]bool, len(cp.list))
			for _, cm := range cp.list {
				seen[cm.ID] = true
			}
			for _, cm := range list {
				if !seen[cm.ID] {
					cp.list = append(cp.list, cm)
				}
			}
			cp.total = pageRes.Total
			cp.more = pageRes.More
			if cp.page == 0 {
				cp.page = 1
			}
			cp.page++
		})
	}()
}

// commentsTab names the comments' pane, with how many there are.
func (a *app) commentsTab() string {
	if n := a.commentCount(); n > 0 {
		return "评论 " + count(n)
	}
	return "评论"
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (a *app) commentCount() int {
	cs := &a.comments
	cp := cs.activePage()
	switch {
	case cp.loaded:
		return cp.total
	case cp.err != "":
		return 0
	}
	return a.tabCount.n
}

// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
// rollState is a count as it rolls from one value to another.
type rollState struct {
	n    int
	up   bool       // whether it went up, last it changed
	exit *ui.Motion // where the characters shown go as it changes
}

// rollLine is how far a character rolls, about a line of the tab's text.
const rollLine = 16

// rollCount shows n as text, each character in a slot of its own, as
// the wheels of a counter: one that changes rolls out as the next rolls
// in, upward as n grows and downward as it shrinks, the others staying.
func rollCount(st *rollState, n int, text string, fg style.Color) {
	if n != st.n {
		st.up = n > st.n
		dir := float32(1)
		if !st.up {
			dir = -1
		}
		if st.exit != nil {
			// The characters shown leave from this frame on, which first
			// knows the way.
			st.exit.Y = -dir * rollLine
		}
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		st.n, st.exit = n, &ui.Motion{}
	}
	dir := float32(1)
	if !st.up {
		dir = -1
	}
	chars := []rune(text)
	// Clipped to its line, a character leaves out of sight.
	ui.Row().Style(style.Overflow(style.ClipY)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ch := range chars {
			// Slots go by their place from the right, as the wheels of a
			// counter do: the units are always the last.
			k := len(chars) - 1 - i
			roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			slot := ui.Box().Key(k).Transition(ui.ElementTransition{
				Animation: &roll, Size: true,
				Enter: &ui.Motion{Y: dir * rollLine, Collapse: true},
				Exit:  &ui.Motion{Collapse: true},
			})
			slot.Children(func() {
				ui.Text(string(ch)).Key(ch).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(fg)).
					Transition(ui.ElementTransition{Animation: &roll, Colors: true, Enter: &ui.Motion{Y: dir * rollLine}, Exit: st.exit})
			})
		}
	})
}

// count formats a count as people in China read it, to a tenth of a 万.
func count(n int) string {
	if n >= 1e4 && n < 1e6 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return plays(float64(n))
}

type commentKey struct {
	hot bool
	id  int64
}

// commentsPane lists the comments of tr: a 精彩 / 最新 tab switch, the page
// that is showing, which loads on as it scrolls into view, and below them
// where the listener writes one.
func (a *app) commentsPane(tr *netease.Track) {
	cs := a.commentsFor(tr)
	cp := cs.activePage()
	a.commentWordChips(cs)
	// The two tabs: 精彩 and 最新, each keeping its own page and place.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cs.word == "" {
		ui.Row().Style(style.Padding(12, 12, 6, 12), style.Gap(10)).Children(func() {
			a.commentTab(commentTabHot, cp == &cs.hot)
			a.commentTab(commentTabNew, cp == &cs.latest)
		})
	}
	a.commentPages(cs, cp)
	a.commentComposer()
}

// commentWordChips are the words the song's comments keep using: the whole
// page, then each word, which filters the comments by it.
func (a *app) commentWordChips(cs *commentState) {
	if len(cs.words) == 0 {
		return
	}
	ui.Row().Style(style.Wrap(true), style.Padding(12, 12, 2, 12), style.Gap(6)).Children(func() {
		// TODO(mygo 1.0): wordChip no longer takes a context: give the key to the element it makes with .Key
		a.wordChip("全部", cs.word == "", func() { a.pickWord(cs.word) })
		for i, w := range cs.words {
			if i >= 8 {
				break
			}
			word := w
			// TODO(mygo 1.0): wordChip no longer takes a context: give the key to the element it makes with .Key
			a.wordChip(w, cs.word == word, func() { a.pickWord(word) })
		}
	})
}

// wordChip is one word of them.
func (a *app) wordChip(label string, chosen bool, pick func()) {
	bg, fg := white.Alpha(0.07), white.Alpha(0.6)
	if chosen {
		bg, fg = a.pal.accent.Alpha(0.22), white
	}
	b := pillButton(nil, label, bg, fg)
	b.OnClick(func() {
		pick()
	})
}

// commentPages shows the page of comments the tab holds: a skeleton while
// the first of them loads, what it says when there are none, or the comments
// themselves, the next page loading as the foot comes into view.
func (a *app) commentPages(cs *commentState, cp *commentPage) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(cp.list) == 0 {
		if cp.loading || !cp.loaded && cp.err == "" {
			ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(2)).Children(func() {
				s := npShimmer()
				s.text(13, 1.3).Style(style.Width(56), style.Margin(18, 12, 6, 12))
				commentSkeleton(s, 6)
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
			switch {
			case cp.err != "":
				ui.Text(cp.err).Style(style.FontSize(15), style.TextColor(white.Alpha(0.5)))
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconComment, "重试", white.Alpha(0.14), white).OnClick(func() {
					a.loadComments()
				})
			case cs.word != "":
				ui.Icon(iconComment).Style(style.Width(40), style.Height(40)).Style(style.TextColor(white.Alpha(0.3)))
				ui.Text("没有含「"+cs.word+"」的评论").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(nil, "看全部评论", white.Alpha(0.14), white).OnClick(func() {
					a.pickWord(cs.word)
				})
			default:
				ui.Icon(iconComment).Style(style.Width(40), style.Height(40)).Style(style.TextColor(white.Alpha(0.3)))
				ui.Text("还没有评论，快来抢沙发").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
			}
		})
		return
	}
	now := c.Now()
	scroll := ui.ScrollView().Key("comments").Style(style.Grow(1), style.Padding(4, 8, 48, 0)).TrackScroll(&cp.scroll)
	var end ui.Rect
	scroll.Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			switch {
			case cs.word != "":
				commentHeading("含「" + cs.word + "」的评论 " + count(cp.total))
			case cs.active == commentTabHot:
				commentHeading(commentTabHot + "评论")
			default:
				commentHeading(commentTabNew + "评论 " + count(cp.total))
			}
			for i := range cp.list {
				// TODO(mygo 1.0): commentRow no longer takes a context: give the key to the element it makes with .Key
				a.commentRow(&cp.list[i], now)
			}
			if cp.loading {
				// TODO(mygo 1.0): commentSkeleton no longer takes a context: give the key to the element it makes with .Key
				commentSkeleton(npShimmer(), 2)
			}
			ui.Row().Key("foot").Style(style.Height(56), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case cp.loading:
				case cp.err != "":
					retry := ui.ButtonBase().Key("retry").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.1))).Label("重试")
					retry.Children(func() {
						ui.Text("加载失败，点按重试").Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.7)))
					})
					retry.OnClick(func() {
						a.loadComments()
					})
				case !cp.more:
					ui.Text("没有更多评论了").Style(style.FontSize(12), style.TextColor(white.Alpha(0.35)))
				}
			})
			end = ui.Box().Key("end").Style(style.Height(0)).Bounds()
		})
	})
	// The next page, once the foot is within a screen of coming into view.
	if box := scroll.Bounds(); cp.more && !cp.loading && cp.err == "" && end.W > 0 && end.Y < box.Y+box.H*2 {
		a.loadComments()
	}
}

// commentTab is one of the two comments pages: 精彩 or 最新.
func (a *app) commentTab(name string, chosen bool) {
	bg, fg := white.Alpha(0.06), white.Alpha(0.6)
	if chosen {
		bg, fg = white.Alpha(0.16), white
	}
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	b := pillButton(nil, name, bg, fg)
	b.OnClick(func() {
		cs := &a.comments
		if cs.active != name {
			cs.active = name
			a.loadComments()
		}
	})
}

func commentHeading(title string) {
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(white.Alpha(0.55)), style.LetterSpacing(0.2), style.Padding(18, 12, 6, 12))
}

// commentRow is a comment: who wrote it, what, and what it replies to,
// when, from where, and how many liked it, with a thumb to like it too.
func (a *app) commentRow(cm *netease.Comment, now time.Time) {
	ui.Row().Style(style.Padding(12), style.Gap(12), style.Radius(12), style.Align(style.Start)).Children(func() {
		a.avatar(cm.User.AvatarURL, 34, white.Alpha(0.1))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(cm.User.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.6)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Spacer()
				// TODO(mygo 1.0): commentLike no longer takes a context: give the key to the element it makes with .Key
				a.commentLike(cm)
			})
			ui.Text(cm.Content).Style(style.FontSize(15), style.LineHeight(1.55), style.TextColor(white.Alpha(0.92)))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(cm.BeReplied) > 0 {
				r := cm.BeReplied[0]
				ui.Box().Style(style.Padding(8, 12), style.Radius(10), style.Background(white.Alpha(0.07))).Children(func() {
					ui.RichText(func() {
						ui.Text("@"+r.User.Nickname+"：").Style(style.TextColor(white.Alpha(0.75)), style.FontWeight(600))
						ui.Text(r.Content).Style(style.TextColor(white.Alpha(0.6)))
					}).Style(style.FontSize(13), style.LineHeight(1.5), style.MaxLines(3))
				})
			}
			meta := commentTime(time.UnixMilli(cm.Time), now)
			if loc := cm.IPLocation.Location; loc != "" {
				meta += " · " + loc
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.38)), style.Shrink(1), style.MinWidth(0))
				a.commentReply(cm)
			})
		})
	})
}

// commentReply is the 回复 under a comment, which takes the composer to
// answering that comment.
func (a *app) commentReply(cm *netease.Comment) {
	fg := white.Alpha(0.4)
	b := ui.ButtonBase().Key("reply").Style(style.Padding(1, 4), style.Radius(6))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		fg = white.Alpha(0.85)
	}
	b.Children(func() { ui.Text("回复").Style(style.FontSize(11.5), style.TextColor(fg)) })
	b.OnClick(func() {
		cs := &a.comments
		cs.answer, cs.answering = *cm, true
	})
}

// commentComposer is where the listener writes a comment, or answers one:
// who it answers when it does, the field, and the button that posts it.
// Signed out, it asks to sign in instead.
func (a *app) commentComposer() {
	cs := &a.comments
	ui.Column().Style(style.Padding(6, 12, 10, 12), style.Gap(6)).Children(func() {
		if a.profile == nil {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			if b := pillButton(iconComment, "登录后可以评论", white.Alpha(0.1), white.Alpha(0.75)); b.Clicked() {
				a.openLogin()
			}
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cs.answering {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text("回复 @"+cs.answer.User.Nickname).Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Spacer()
				b := ui.ButtonBase().Key("cancel-reply").Style(style.Padding(2, 6), style.Radius(6))
				b.Children(func() { ui.Text("取消").Style(style.FontSize(12), style.TextColor(white.Alpha(0.5))) })
				// TODO(mygo 1.0): this handler changes cs.answering, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					cs.answering = false
				})
			})
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep cs.draft in a *ui.Signal and pass it
			in := ui.TextInput(&cs.draft).Placeholder("说点什么…").Key("draft").Label("评论").
				Style(style.FontSize(13), style.Height(36), style.Padding(0, 14, 0, 14), style.Radius(999), style.Background(white.Alpha(0.08)), style.TextColor(white), style.Grow(1), style.MinWidth(0))
			in.OnSubmit(func() {
				a.submitComment()
			})
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			send := pillButton(nil, "发送", a.pal.accent, a.pal.onAccent)
			if strings.TrimSpace(cs.draft) == "" || cs.sending {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				send.Disabled(true).Style(ui.LiveOpacity(0.4))
			}
			send.OnClick(func() {
				a.submitComment()
			})
		})
	})
}

// submitComment posts what the listener wrote, a comment or the answer to
// one, and then shows the 最新 page from its first, with theirs at the top.
func (a *app) submitComment() {
	cs := &a.comments
	text := strings.TrimSpace(cs.draft)
	if text == "" || cs.sending {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	thread, answer, answering := cs.thread, cs.answer, cs.answering
	cs.sending = true
	go func() {
		var err error
		if answering {
			err = replyComment(thread, answer, text)
		} else {
			err = sendComment(thread, text)
		}
		a.post(func() { a.wroteComment(thread, err) })
	}()
}

// wroteComment takes what came of posting what the listener wrote: the field
// empties and the 最新 page comes again with theirs at the top, or the
// comment stays written for them to try again.
func (a *app) wroteComment(thread string, err error) {
	cs := &a.comments
	if cs.thread != thread {
		return
	}
	cs.sending = false
	if err != nil {
		a.toast = "评论发送失败，请稍后再试"
		return
	}
	cs.draft, cs.answering = "", false
	a.toast = "评论已发送"
	a.refreshComments()
}

// refreshComments loads the newest comments from their first page again, so
// the one just written shows at the top of them.
func (a *app) refreshComments() {
	cs := &a.comments
	cs.latest = commentPage{}
	cs.active = commentTabNew
	a.loadComments()
}

// commentLike is a comment's thumb, with how many liked it, which likes it
// or unlikes it: in red once liked. Where the service the app reads takes
// no like, the thumb stays a count.
func (a *app) commentLike(cm *netease.Comment) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !commentsLikeable() {
		if cm.LikedCount > 0 {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Icon(iconThumb).Style(style.Width(13), style.Height(13)).Style(style.TextColor(white.Alpha(0.26)))
				ui.Text(count(cm.LikedCount)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.3)))
			})
		}
		return
	}
	label, fg := "赞", white.Alpha(0.42)
	if cm.Liked {
		label, fg = "取消赞", a.pal.accent
	}
	b := ui.ButtonBase().Style(style.Gap(4), style.Padding(3, 6), style.Margin(-3, -6), style.Radius(999), style.Align(style.Center)).FocusRing(false).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !cm.Liked {
		fg = white.Alpha(0.75)
	}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond})))
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(icon).Style(style.Width(13), style.Height(13))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cm.LikedCount > 0 {
			ui.Text(count(cm.LikedCount)).Style(style.FontSize(12), style.FontFeatures("tnum"))
		}
	})
	b.OnClick(func() {
		a.toggleCommentLike(cm.ID)
	})
}

// toggleCommentLike likes a comment, or unlikes it, at once in the app and
// then with NetEase, which may refuse: it goes back then. Signed out, it
// asks the listener to sign in.
func (a *app) toggleCommentLike(id int64) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	cs := &a.comments
	thread, like := cs.thread, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	go func() {
		err := likeComment(thread, id, like)
		a.post(func() {
			if err != nil && cs.thread == thread {
				cs.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// find returns the comment id, on either page, or nil.
func (cs *commentState) find(id int64) *netease.Comment {
	for _, list := range [][]netease.Comment{cs.hot.list, cs.latest.list} {
		for i := range list {
			if list[i].ID == id {
				return &list[i]
			}
		}
	}
	return nil
}

// setLiked marks the comment id liked, or not, counting the listener in or
// out, both where it is 精彩 and where it is 最新.
func (cs *commentState) setLiked(id int64, like bool) {
	for _, list := range [][]netease.Comment{cs.hot.list, cs.latest.list} {
		for i := range list {
			if cm := &list[i]; cm.ID == id && cm.Liked != like {
				cm.Liked = like
				if like {
					cm.LikedCount++
				} else {
					cm.LikedCount = max(cm.LikedCount-1, 0)
				}
			}
		}
	}
}

// avatar shows a listener's picture, round, over empty while it loads.
func (a *app) avatar(url string, size float32, empty style.Color) {
	bmp := bitmap(a.art.get(netease.Sized(url, int(size*3)), false))
	box := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(size/2), style.NoShrink(true))
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(empty))
	}
	box.Children(func() { artImage(bmp, size/2, in) })
}

// commentTime says when a comment was written, as NetEase does: in
// minutes or hours while recent, then by the day.
func commentTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d/time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return "昨天 " + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf("%d月%d日", m1, d1)
	default:
		return fmt.Sprintf("%d年%d月%d日", y1, m1, d1)
	}
}
