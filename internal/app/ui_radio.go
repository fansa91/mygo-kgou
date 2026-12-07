package app

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", the heart mode of the liked songs, as "heart", the songs like
// one song, as "similar:<id>", and a scene's, as "scene:<id>".

const (
	heartRadio = "heart"
	// similarAt and sceneAt name the radios that begin with something: the
	// song they go on from, and the scene they play.
	similarAt = "similar:"
	sceneAt   = "scene:"
)

// The calls the radios go on with; tests replace them.
var (
	similarRadioSongs = netease.SimilarRadio
	sceneRadioSongs   = netease.SceneRadio
)

var fmModes = []struct{ mode, label string }{
	{netease.FMDefault, "推荐"},
	{netease.FMFamiliar, "熟悉"},
	{netease.FMExplore, "探索"},
}

func fmRadio(mode string) string { return "fm:" + mode }

func similarRadio(id int64) string { return similarAt + strconv.FormatInt(id, 10) }

func sceneRadio(id int64) string { return sceneAt + strconv.FormatInt(id, 10) }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	if strings.HasPrefix(name, similarAt) {
		return "相似歌曲"
	}
	if strings.HasPrefix(name, sceneAt) {
		return "场景电台"
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func playable(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, t := range tracks {
		if t.Playable() {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	for _, pl := range a.mine {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]netease.Track)) {
	// A scene's songs come a page at a time, and the page it is on is the
	// radio's to keep, past the one feed that reads it.
	var scenePage atomic.Int64
	return func(got func([]netease.Track)) {
		var fetch func() ([]netease.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]netease.Track, error) { return netease.PersonalFM(mode) }
		case strings.HasPrefix(name, similarAt):
			// The personal FM, seeded by the song it goes on from: it
			// answers a handful at a time, for as long as it is asked.
			id, _ := strconv.ParseInt(strings.TrimPrefix(name, similarAt), 10, 64)
			fetch = func() ([]netease.Track, error) { return similarRadioSongs(id) }
		case strings.HasPrefix(name, sceneAt):
			// A scene's radio: its songs come a page at a time, and the
			// page it is on is this feed's to keep.
			id, _ := strconv.ParseInt(strings.TrimPrefix(name, sceneAt), 10, 64)
			fetch = func() ([]netease.Track, error) {
				return sceneRadioSongs(id, int(scenePage.Add(1)))
			}
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid == 0 {
				got(nil)
				return
			}
			start, last := q[0].ID, q[len(q)-1].ID
			fetch = func() ([]netease.Track, error) { return netease.HeartMode(last, start, pid) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []netease.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			a.post(func() { got(tracks) })
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	feed := a.radioFeed(name)
	feed(func(tracks []netease.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.toast = "私人 FM 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// playSimilar plays what sounds like tr, and goes on with more of it: the
// radio is seeded by the song, so the queue continues from where the
// listener is rather than from their taste at large.
func (a *app) playSimilar(tr *netease.Track) {
	if tr.Local() || tr.Cloud || tr.ProgramID != 0 {
		a.toast = "这首歌暂时找不到相似的歌"
		return
	}
	name := similarRadio(tr.ID)
	if a.pl.Radio() == name {
		a.nowPlaying = true
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	feed := a.radioFeed(name)
	feed(func(more []netease.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(more) == 0 {
			a.toast = "暂时找不到相似的歌，请稍后再试"
			return
		}
		// The song it goes on from may be the one playing: the queue then
		// keeps it, and what it plays next are the songs like it.
		if cur := a.pl.Current(); cur != nil && cur.ID == tr.ID {
			a.pl.RadioFrom(name, more, feed)
		} else {
			a.pl.PlayRadio(name, append([]netease.Track{*tr}, more...), feed)
		}
		a.nowPlaying = true
	})
}

// playScene plays a scene's radio, which goes on page after page.
func (a *app) playScene(s netease.Scene) {
	name := sceneRadio(s.ID)
	if a.pl.Radio() == name {
		a.nowPlaying = true
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	// One feed, read once for the first songs and then kept by the radio:
	// a scene's feed counts the pages it has read.
	feed := a.radioFeed(name)
	feed(func(tracks []netease.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.toast = s.Title + "暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
		a.nowPlaying = true
	})
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	if name != heartRadio {
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id := tr.ID
	a.pl.Next()
	go netease.FMTrash(id)
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *netease.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	a.radioStarting = heartRadio
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = netease.PlaylistDetail(pid)
			}
			if liked != nil {
				if ok := playable(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []netease.Track
		var err error
		if seed != nil {
			more, err = netease.HeartMode(seed.ID, seed.ID, pid)
		}
		a.post(func() {
			if a.radioStarting != heartRadio {
				return
			}
			a.radioStarting = ""
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			more = playable(more)
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]netease.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls, and heart mode below.
func (a *app) fmPage() {
	c := ui.Current()
	p := a.pal
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("fm").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark(c)
		a.loadScenes()
		// The mode the FM plays in, if it plays.
		for i, m := range fmModes {
			if a.pl.Radio() == fmRadio(m.mode) {
				a.fmMode = i
			}
		}
		ui.Row().Style(style.Align(style.End)).Children(func() {
			ui.Box().Style(style.Grow(1)).Children(func() { a.pageHeading("私人 FM", "无尽推荐") })
			mode := a.fmMode
			ui.Box().Style(style.Margin(0, 0, 22, 0)).Children(func() {
				labels := make([]string, len(fmModes))
				for i, m := range fmModes {
					labels[i] = m.label
				}
				// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
				segmented(&mode, func() {
					a.fmMode = mode
					// Playing the FM, it changes to the mode at once.
					if strings.HasPrefix(a.pl.Radio(), "fm:") {
						a.playFM()
					}
				}, labels...)
			})
		})
		a.fmCard()
		a.section("心动模式")
		a.heartCard(p)
		a.section("场景电台")
		a.sceneCards()
	})
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard() {
	pl := a.pl
	onFM := strings.HasPrefix(pl.Radio(), "fm:")
	var tr *netease.Track
	if onFM {
		tr = pl.Current()
	}
	var art *artwork
	if tr != nil {
		art = a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	}
	cardHeight := float32(320)
	if a.phone {
		cardHeight = 250
	}
	// TODO(mygo 1.0): .Shadow(a.pal.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Box().Key("fm-card").Style(style.Height(cardHeight), style.Radius(24), style.Background(style.Hex("#232328")), style.TextColor(white), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -16, Color: a.pal.cardShade}))
	in := artIn(card, backdrop(art))
	card.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if in < 1 {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.42, 0.14, 20), To: style.Oklch(0.3, 0.1, 300)}))
		}
		artImage(backdrop(art), 24, in)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0.35), At: 0},
			{Color: style.RGBA(0, 0, 0, 0.1), At: 1},
		}}))
		// A phone's card is far narrower than the desktop's: keep the
		// cover and the gaps in step with the width, or the song's name
		// and start button are pushed off the edge.
		cover, pad, gap := float32(232), float32(40), float32(40)
		if a.phone {
			cover, pad, gap = 112, 18, 16
		}
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(pad*0.9, pad), style.Gap(gap), style.Align(style.Center)).Children(func() {
			a.fmCovers(tr, cover)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				label := "私人 FM · " + fmModes[a.fmMode].label
				if onFM {
					label = radioLabel(pl.Radio())
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconRadio).Style(style.Width(14), style.Height(14)).Style(style.TextColor(white.Alpha(0.75)))
					ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.75)))
				})
				if tr == nil {
					ui.Text("听见更多好音乐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
					ui.Text("根据你的口味，一首接一首，不停推荐").Style(style.FontSize(13.5), style.TextColor(white.Alpha(0.75)))
					ui.Row().Style(style.Margin(18, 0, 0, 0)).Children(func() {
						label := "开始收听"
						if a.radioStarting != "" && strings.HasPrefix(a.radioStarting, "fm:") {
							label = "正在调频…"
						}
						// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
						pillButton(iconPlay, label, white, style.Hex("#1d1d1f")).OnClick(func() {
							a.playFM()
						})
					})
					return
				}
				ui.Text(tr.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case pl.Loading():
					ui.Text("正在缓冲…").Style(style.FontSize(14), style.TextColor(white.Alpha(0.7)), style.SingleLine(true))
				case pl.Err() != "":
					ui.Text(pl.Err()).Style(style.FontSize(14), style.TextColor(white), style.SingleLine(true))
				default:
					a.artistLinks(tr, white.Alpha(0.7), white, true).Style(style.FontSize(14), style.SingleLine(true))
				}
				ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(20, 0, 0, -8)).Children(func() {
					if a.profile != nil {
						// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
						iconButton(iconTrash, 20, white.Alpha(0.8), "不喜欢").OnClick(func() {
							a.trashFM()
						})
					}
					// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
					a.likeButton(tr, 20, white.Alpha(0.8))
					play := ui.ButtonBase().Key("play").Style(style.Width(56), style.Height(56)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.Background(white), style.TextColor(style.Hex("#1d1d1f"))).Label("播放/暂停")
					pose := style.Transform{}
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if play.Pressed() {
						pose.Scale = 0.92
					} else if play.Hovered() {
						pose.Scale = 1.05
					}
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					play.AnimatePose(pose, ui.Snappy)
					play.Children(func() { playPause(play, a.playing, 22) })
					play.OnClick(func() {
						pl.TogglePlay()
					})
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconNext, 20, white.Alpha(0.8), "下一首").OnClick(func() {
						pl.Next()
					})
				})
			})
		})
	})
}

// fmCovers stacks the cover playing over the next one's, which peeks out
// behind it, tilted, as the FM's own player shows them.
func (a *app) fmCovers(tr *netease.Track, size float32) {
	stack := size / 232 * 36
	ui.Box().Style(style.Width(size+stack), style.Height(size)).Style(style.NoShrink(true)).Children(func() {
		var next *netease.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			// TODO(mygo 1.0): .Top(stack * 16 / 36) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			back := ui.Box().Key(next.ID).Style(style.Position(style.Absolute), style.Top(stack*16/36), style.Left(stack), style.Radius(14), style.Opacity(0.55), style.Background(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.4)})).Style(style.Width(size-stack*32/36), style.Height(size-stack*32/36))

			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			back.AnimatePose(style.Transform{Rotate: 6, X: 14}, ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}})
			back.Children(func() { a.coverFill(next.Album.PicURL, 400, 14) })
		}
		front := ui.Box().Key("front").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Radius(16), style.Background(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: style.RGBA(0, 0, 0, 0.55)})).Style(style.Width(size), style.Height(size))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tr == nil {
			// TODO(mygo 1.0): .Center is an attribute now: put s.Center(…) in the element's Style, given a signal or a function of the state
			front.Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(64), style.Height(64)).Style(style.TextColor(white.Alpha(0.85)))
			})
			return
		}
		scale := float32(1)
		if !a.pl.Playing() {
			scale = 0.94
		}
		front.AnimatePose(style.Transform{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		front.Children(func() {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			ui.Box().Key(tr.ID).Style(style.Width(style.Fill), style.Height(style.Fill)).Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.92}}).
				Children(func() { a.coverFill(tr.Album.PicURL, 600, 16) })
		})
	})
}

// heartCard starts heart mode: songs like those the listener likes.
func (a *app) heartCard(p palette) {
	on := a.pl.Radio() == heartRadio
	iconAndText := func() {
		ui.Box().Style(style.Width(56), style.Height(56)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.72, 0.17, 10), To: style.Oklch(0.58, 0.22, 350)}), style.TextColor(white)).Children(func() { ui.Icon(iconHeartFill).Style(style.Width(26), style.Height(26)) })
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text("从你喜欢的音乐出发").Style(style.FontSize(15), style.FontWeight(700))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").Style(style.FontSize(12.5), style.TextColor(p.muted))
		})
	}
	buttons := func() {
		if on {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconX, "退出心动模式", p.press.Over(p.bg), p.text).OnClick(func() {
				a.exitRadio()
			})
		}
		label := "开启心动模式"
		switch {
		case a.profile == nil:
			label = "登录后开启"
		case on:
			label = "正在播放"
		case a.radioStarting == heartRadio:
			label = "正在开启…"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconHeartFill, label, p.accent, p.onAccent).OnClick(func() {
			a.startHeartMode()
		})
	}
	// A phone has no room for the icon, the text and the buttons in one
	// row: stack them so the description can wrap instead of being
	// squeezed into a narrow column.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(20, 20, 20, 20), style.Gap(16), style.Radius(18), style.Align(style.Stretch), style.Background(p.hover)).Children(func() {
			ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(iconAndText)
			ui.Row().Style(style.Gap(8)).Children(buttons)
		})
		return
	}
	// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(22, 26), style.Gap(20), style.Radius(18), style.Align(style.Center), style.Background(p.hover)).Children(func() {
		iconAndText()
		buttons()
	})
}
