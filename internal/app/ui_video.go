package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	myvideo "github.com/egoist/mygo/ui/video"

	"netease-music-mygo/internal/netease"
)

// videoURL is where a video streams from; tests replace it.
var videoURL = netease.VideoURL

// openVideo opens a video's stream with the system's media framework; tests
// replace it with a decoder's player.
var openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) }

// videoTime formats a video's time: minutes and seconds, and hours where it
// is long enough to have one.
func videoTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// togglePlay is what Space does: the video's transport while a video page
// shows one, and the song's everywhere else.
func (a *app) togglePlay() {
	if a.route.page == pageVideo && a.videoPlayer != nil {
		if a.videoPlayer.Playing() {
			a.videoPlayer.Pause()
		} else {
			a.videoPlayer.Play()
		}
		return
	}
	a.pl.TogglePlay()
}

// openVideo opens a video's page: an MV an artist's page lists, or a video
// an event shares. Its sound plays alone: the song that was playing pauses,
// and plays again as the page is left.
func (a *app) openVideo(v *netease.Video) {
	if v == nil {
		return
	}
	// A video named by its stream alone still needs a number for the route
	// to tell two of them apart.
	if v.ID == 0 {
		cp := *v
		cp.ID = time.Now().UnixNano()
		v = &cp
	}
	a.videoCur = v
	a.open(route{page: pageVideo, id: v.ID})
}

// enterVideo starts a video page: the song playing pauses for it.
func (a *app) enterVideo() {
	if a.videoCur == nil || a.videoCur.ID != a.route.id {
		return
	}
	if a.pl != nil && a.pl.Playing() {
		a.pl.TogglePlay()
		a.videoPaused = true
	}
}

// leaveVideo stops the video and lets the song that paused for it play
// again, unless the listener started it while the video was open.
func (a *app) leaveVideo() {
	a.setVideoFull(false)
	a.closeVideoPlayer()
	if a.videoPaused {
		a.videoPaused = false
		if a.pl != nil && !a.pl.Playing() {
			a.pl.TogglePlay()
		}
	}
}

// closeVideoPlayer stops and releases the player the video page shows.
func (a *app) closeVideoPlayer() {
	if a.videoPlayer != nil {
		a.videoPlayer.Close()
		a.videoPlayer = nil
	}
	a.videoPlayerAt = ""
}

// videoPlayerFor returns the player for url, opening one the first time and
// reusing it as the page is built again for the same stream.
func (a *app) videoPlayerFor(url string) (*ui.VideoPlayer, error) {
	if a.videoPlayer != nil && a.videoPlayerAt == url {
		return a.videoPlayer, nil
	}
	a.closeVideoPlayer()
	if url == "" {
		return nil, netease.ErrUnavailable
	}
	p, err := openVideo(url)
	if err != nil {
		return nil, err
	}
	a.videoPlayer, a.videoPlayerAt = p, url
	return p, nil
}

// fetchVideoURL asks where a video streams from, off the main thread.
func (a *app) fetchVideoURL(_ context.Context, v netease.Video) (string, error) {
	return videoURL(&v)
}

// videoFailure is what the video page says in place of the player when the
// video could not be opened, and the way to ask again.
type videoFailure struct {
	text  string
	retry func()
}

// videoErrText says why a video did not open, in words the listener can act
// on: a system without a media framework, a stream KuGou does not serve, or
// anything else.
func videoErrText(err error) string {
	switch {
	case errors.Is(err, myvideo.ErrUnsupported):
		return "当前设备暂不支持在应用内播放视频"
	case errors.Is(err, netease.ErrUnavailable):
		return "这个视频暂时无法播放"
	}
	return "视频加载失败"
}

// videoPage shows the video open in videoCur, with the links and controls to
// play it. The stream's URL is fetched off the main thread; the player,
// which the system's framework runs, is opened on it.
func (a *app) videoPage() {
	v := a.videoCur
	if v == nil || v.ID != a.route.id {
		a.centered("视频不存在", nil)
		return
	}
	ui.Loading(func() {
		a.videoShell(v, nil, &videoFailure{text: "正在加载视频…"})
	}, func() {
		src := ui.NewAsync(func() netease.Video { return *a.videoCur }, a.fetchVideoURL)
		ui.Errored(func(err error, reset func()) {
			a.videoShell(v, nil, &videoFailure{text: videoErrText(err), retry: reset})
		}, func() {
			ui.DynamicOn(src.Get, func(url string) {
				p, err := a.videoPlayerFor(url)
				if err != nil {
					a.videoShell(v, nil, &videoFailure{
						text: videoErrText(err),
						retry: func() {
							a.closeVideoPlayer()
							a.touch()
						},
					})
					return
				}
				a.videoShell(v, p, nil)
			})
		})
	})
}

// videoGeo is the room the video page has this frame, and how it lays the
// picture in it: above the words on a tall screen, beside them on a wide one
// (a phone or tablet held on its side), and across the whole screen while a
// phone plays it full screen.
type videoGeo struct {
	w, h float32
	side bool
	full bool
}

// videoGeoKey reads the room the video page has. It is what the page's
// layout follows, so that a phone turned on its side or a window resized
// fits the picture and the words in the room there is.
func (a *app) videoGeoKey() videoGeo {
	c := ui.Current()
	size := c.Size().Get()
	safe := c.SafeArea().Get()
	w, h := size.Width-safe.Left-safe.Right, size.Height-safe.Top-safe.Bottom
	full := false
	if a.videoFullSig != nil {
		full = a.videoFullSig.Get()
	}
	if a.phone {
		if !full {
			// The shell's bars are in the column's flow on a phone, and the
			// page sits between them. A native stack draws its own bar over
			// the window instead, and the page already keeps clear of it.
			if !(a.systemStackActive() && a.stack != nil && a.stack.InSystemStack()) {
				h -= phoneTopBarHeight()
			}
			h -= phonePlayerHeight + phoneTabBarHeight()
		}
	} else {
		w -= sidebarWidth
		top, bottom := a.insets()
		h -= top + bottom
	}
	g := videoGeo{w: max(w, 0), h: max(h, 0), full: full}
	g.side = a.phone && !full && w > h && w >= tabletFrom
	return g
}

// videoIsFull reports whether a phone is playing a video full screen. It
// reads the state once, for the code that asks as it runs.
func (a *app) videoIsFull() bool {
	if a.videoFullSig == nil {
		return false
	}
	return a.videoFullSig.Peek()
}

// videoFullscreen reads the video's full screen state as the shell's bars
// do, so that they stand aside and come back as it changes.
func (a *app) videoFullscreen() bool {
	if a.videoFullSig == nil {
		return false
	}
	return a.videoFullSig.Get()
}

// setVideoFull plays a video across the whole phone's screen: the shell's
// bars and the system's go out of the way until it is asked back or the
// page is left. A desktop window keeps its own frame.
func (a *app) setVideoFull(on bool) {
	if a.videoIsFull() == on {
		return
	}
	if a.videoFullSig != nil {
		a.videoFullSig.Set(on)
	}
	if !a.phone {
		return
	}
	bar := mygo.BarStyleAuto
	if on {
		bar = mygo.BarStyleLight
	}
	// Asked once per change, as Now Playing asks: the bar lives in another
	// process, and setting it every frame of a change is waste.
	if bar != a.barStyle || on != a.barHidden {
		a.barStyle, a.barHidden = bar, on
		setSystemBars(bar, on)
		setImmersive(on)
	}
}

// videoShell is the video page's layout: the picture over a black page, with
// the title and the transport beside or under it, and across the screen
// while a phone plays it full screen. A nil player is the page before the
// video could be opened, when fail says why.
func (a *app) videoShell(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) {
	ui.DynamicOn(a.videoGeoKey, func(g videoGeo) {
		switch {
		case g.full:
			a.videoShellFull(v, p, fail)
		case g.side:
			a.videoShellSide(v, p, fail, g)
		default:
			a.videoShellTall(v, p, fail, g)
		}
	})
}

// videoShellTall puts the picture over the words, the way a tall screen (a
// desktop window, a phone held upright) has room for: the picture takes the
// width it can have, up to 1180, and gives up width for height when the
// window is too short for it at that width.
func (a *app) videoShellTall(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, g videoGeo) {
	top, bottom := a.insets()
	frameW := min(g.w-32, 1180)
	if avail := g.h - a.videoInfoHeight(v, p, fail) - 24; avail < frameW*9/16 {
		frameW = avail * 16 / 9
	}
	frameW = max(frameW, 0)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(10, 10, 12)), style.Padding(top, 0, bottom, 0)).Children(func() {
		ui.Box().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 16)).Children(func() {
			a.videoFrame(v, p, fail, frameW, frameW*9/16, 10)
		})
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(1180), style.AlignSelf(style.Center), style.Padding(14, 20, 20, 20), style.Gap(8)).Children(func() {
			a.videoInfo(v, p, fail, false)
		})
	})
}

// videoShellSide puts the picture beside the words, for a phone or tablet
// held on its side, where stacking them would run the transport off the
// foot of the screen.
func (a *app) videoShellSide(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, g videoGeo) {
	top, bottom := a.insets()
	pad, gap := float32(14), float32(20)
	infoW := min(max(g.w*0.34, 240), 340)
	availW, availH := g.w-2*pad-gap-infoW, max(g.h-2*pad, 0)
	frameH, frameW := availH, availH*16/9
	if frameW > availW {
		frameW, frameH = max(availW, 0), max(availW, 0)*9/16
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(10, 10, 12)), style.Padding(top, 0, bottom, 0)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, pad), style.Gap(gap)).Children(func() {
			a.videoFrame(v, p, fail, frameW, frameH, 10)
			ui.Column().Style(style.Width(infoW), style.NoShrink(true), style.Gap(8), style.Justify(style.Center)).Children(func() {
				a.videoInfo(v, p, fail, false)
			})
		})
	})
}

// videoShellFull is a video across the whole screen on a phone: the picture
// takes every pixel the page gives, and the title and transport lie over
// its foot, where a thumb reaches them.
func (a *app) videoShellFull(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) {
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
		a.videoPicture(v, p, fail)
		ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(12, 18, 14, 18), style.Gap(8), style.Background(style.RGBA(0, 0, 0, 0.55))).Children(func() {
			a.videoInfo(v, p, fail, true)
		})
	})
}

// videoFrame is a video's picture in a box of w×h with rounded corners. Its
// height never passes the room its parent has, so a page squeezed short
// gives way rather than running off the window.
func (a *app) videoFrame(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, w, h, radius float32) ui.Element {
	box := ui.Box().Style(style.Width(w), style.Height(h), style.MaxHeight(style.Percent(100)), style.Background(style.RGB(0, 0, 0)), style.Radius(radius), style.Overflow(style.Clip))
	box.Children(func() { a.videoPicture(v, p, fail) })
	return box
}

// videoPicture is what shows inside a video's frame: the player's picture,
// the still over it until the first picture comes or when playing failed,
// and a tap that plays and pauses it, as the space bar does.
func (a *app) videoPicture(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) {
	if p == nil {
		note := "正在加载视频…"
		if fail != nil {
			note = fail.text
		}
		a.videoPoster(v, note)
		return
	}
	ui.Video(p).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
	ui.Show(func() bool { return !p.Ready() && p.Err() == nil }, func() {
		a.videoPoster(v, "正在加载视频…")
	})
	ui.Show(func() bool { return p.Err() != nil }, func() {
		a.videoPoster(v, "视频播放失败")
	})
	ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Cursor(style.CursorPointer)).Label("视频画面").OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 1 {
			a.togglePlay()
		}
	})
}

// videoInfo puts the video's title, who made it and how long it runs into
// the column being built, and under them the transport or what stopped it.
func (a *app) videoInfo(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, full bool) {
	white := style.RGB(255, 255, 255)
	dim := style.RGBA(255, 255, 255, 0.55)
	ui.Text(v.Name).Style(style.FontSize(17), style.FontWeight(650), style.SingleLine(true), style.TextColor(white))
	var meta []string
	if v.Artist != "" {
		meta = append(meta, v.Artist)
	}
	if v.Duration > 0 {
		meta = append(meta, videoTime(time.Duration(v.Duration)*time.Millisecond))
	}
	if len(meta) > 0 {
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12.5), style.TextColor(dim), style.SingleLine(true))
	}
	if p != nil {
		a.videoControls(p, full)
	} else if fail != nil && fail.retry != nil {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(fail.text).Style(style.FontSize(12.5), style.TextColor(dim))
			ui.Button("重试").Key("video-retry").OnClick(fail.retry)
		})
	}
}

// videoInfoHeight is the room the words take under the picture: the block's
// padding, the title, the line under it and the transport, with the gaps
// between them. A short window gives the picture what the words leave.
func (a *app) videoInfoHeight(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) float32 {
	h := float32(34 + 24) // the padding above and below, and the title
	if v.Artist != "" || v.Duration > 0 {
		h += 8 + 18
	}
	if p != nil {
		h += 8 + 38
	} else if fail != nil && fail.retry != nil {
		h += 8 + 30
	}
	return h
}

// videoPoster is the still of a video under a note, which covers the frame
// while it loads or could not be played.
func (a *app) videoPoster(v *netease.Video, note string) {
	ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.RGB(0, 0, 0)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if v.Cover != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(0.4)).Children(func() {
				a.coverFill(v.Cover, 640, 0)
			})
		}
		ui.Text(note).Style(style.FontSize(13), style.TextColor(style.RGBA(255, 255, 255, 0.82)))
	})
}

// videoControls is the transport under a video: play and pause, the time
// played and the bar to seek it by, the time it runs, and on a phone the key
// that gives the picture the whole screen, or takes it back.
func (a *app) videoControls(p *ui.VideoPlayer, full bool) {
	white := style.RGB(255, 255, 255)
	playing := ui.NewSignal(p.IsPlaying())
	ui.Watch(p.IsPlaying, func(on, _ bool) { playing.Set(on) })
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
		playButton(playing, 22, white).OnClick(func() {
			if p.Playing() {
				p.Pause()
			} else {
				p.Play()
			}
		})
		ui.Text(func() string { return videoTime(p.Position()) }).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, 0.75)), style.Width(56))
		a.videoScrubber(p).Style(style.Grow(1))
		ui.Text(func() string { return videoTime(p.Duration()) }).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, 0.55)), style.Width(56), style.TextAlign(style.End))
		if a.phone {
			if full {
				iconButton(iconFullExit, 18, white, "退出全屏").Key("video-full").OnClick(func() { a.setVideoFull(false) })
			} else {
				iconButton(iconFull, 18, white, "全屏播放").Key("video-full").OnClick(func() { a.setVideoFull(true) })
			}
		}
	})
	ui.Show(func() bool { return p.Buffering() && p.Ready() && p.Err() == nil }, func() {
		ui.Text("正在缓冲…").Style(style.FontSize(12), style.TextColor(style.RGBA(255, 255, 255, 0.55)))
	})
}

// videoScrubber is a video's progress bar: it shows how far the video has
// played, seeks as it is let go or moved by the keys, and thickens under
// the pointer.
func (a *app) videoScrubber(p *ui.VideoPlayer) ui.Element {
	v, drag := ui.NewSignal(float64(0)), ui.NewSignal(false)
	dur := func() float64 { return max(p.Duration().Seconds(), 1) }
	s := ui.SliderBase(v, 0, dur).Style(style.Height(18), style.Cursor(style.CursorPointer), style.HitSlop(10, 4)).FocusRing(false).Label("视频播放进度")
	seek := func(at float64) { p.Seek(time.Duration(max(at, 0) * float64(time.Second))) }
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			drag.Set(ev.Button == 0)
		case ui.PointerRelease, ui.PointerCancel:
			if drag.Peek() {
				drag.Set(false)
				seek(v.Peek())
			}
		}
	})
	woke := false
	ui.Watch(v.Get, func(at, _ float64) {
		if !woke {
			woke = true
			return
		}
		if !drag.Peek() {
			seek(at)
		}
	})
	hovered := hoveredBy(s)
	thick := ui.AnimateTo(func() float32 {
		if hovered.Get() || drag.Peek() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 {
		if hovered.Get() || drag.Peek() {
			return 1
		}
		return 0
	}, ui.Snappy)
	s.Draw(func(pn *ui.Painter, r ui.Rect) {
		at := v.Peek()
		if !drag.Peek() {
			at = p.Position().Seconds()
		}
		d := dur()
		frac := float32(min(1, max(0, at/d)))
		h := thick.Peek()
		y := r.Y + (r.H-h)/2
		head := r.X + r.W*frac
		pn.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, style.RGBA(255, 255, 255, 0.22), h/2)
		pn.Fill(ui.Rect{X: r.X, Y: y, W: max(h, head-r.X), H: h}, style.RGB(255, 255, 255), h/2)
		if k := 12 * knob.Peek(); k > 0.01 {
			pn.Fill(ui.Rect{X: head - k/2, Y: r.Y + r.H/2 - k/2, W: k, H: k}, style.RGB(255, 255, 255), k/2)
		}
	})
	// The fill follows the playhead and the bar thickens under the pointer.
	ui.Effect(func() {
		p.Position()
		p.Duration()
		thick.Get()
		knob.Get()
		s.Repaint()
	})
	return s
}

// videoGrid lists an artist's videos as cards that open their pages.
func (a *app) videoGrid(videos []netease.Video) {
	if len(videos) == 0 {
		return
	}
	ui.Box().Style(style.Columns(style.Repeat(a.columns(230), style.Fr(1))), style.GapX(20), style.GapY(24)).Children(func() {
		for i := range videos {
			a.videoCard(&videos[i], 0)
		}
	})
}

// videoCard is a video's still with its title and who made it, which opens
// the video's page. It fits its column, or a card's width when maxWidth is
// set.
func (a *app) videoCard(v *netease.Video, maxWidth float32) {
	p := a.pal
	card := ui.ButtonBase().Key("video").Style(style.Width(style.Fill), style.Gap(9), style.Direction(style.Vertical), style.Align(style.Stretch)).FocusRing(false).Label(v.Name)
	if maxWidth > 0 {
		card.Style(style.MaxWidth(maxWidth))
	}
	hovered := hoveredBy(card)
	card.Style(style.Y(func() float32 {
		if hovered.Get() {
			return -3
		}
		return 0
	}), ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: ui.Snappy}))
	card.Children(func() {
		ui.Box().Style(
			style.Width(style.Fill), style.AspectRatio(16.0/9.0), style.Radius(10), style.Overflow(style.Clip),
			style.Shadow(func() style.BoxShadow {
				if hovered.Get() {
					return style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
				}
				return style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
			}),
		).Children(func() {
			a.coverFill(v.Cover, 640, 0)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Box().Style(
					style.Width(46), style.Height(46), style.Radius(24), style.Background(style.RGBA(0, 0, 0, 0.55)),
					style.Align(style.Center), style.Justify(style.Center),
					style.Opacity(func() float32 {
						if hovered.Get() {
							return 1
						}
						return 0.86
					}),
				).Children(func() {
					ui.Icon(iconPlay).Style(style.Width(20), style.Height(20), style.TextColor(style.RGB(255, 255, 255)))
				})
			})
			if v.Duration > 0 {
				ui.Text(videoTime(time.Duration(v.Duration)*time.Millisecond)).Style(
					style.Position(style.Absolute), style.Right(8), style.Bottom(8),
					style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.RGB(255, 255, 255)),
					style.Background(style.RGBA(0, 0, 0, 0.62)), style.Padding(2, 6), style.Radius(4),
				)
			}
		})
		ui.Text(v.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.MaxLines(2), style.LineHeight(1.35))
		if v.Artist != "" {
			ui.Text(v.Artist).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
		}
	})
	card.OnClick(func() { a.openVideo(v) })
}
