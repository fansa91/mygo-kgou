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
	"github.com/egoist/mygo/ui/mobile"
	myvideo "github.com/egoist/mygo/ui/video"

	"netease-music-mygo/internal/netease"
)

// videoBG is the black a video page paints behind its picture, and the bar
// over it wears while the page shows.
var videoBG = style.RGB(10, 10, 12)

// videoURL is where a video streams from; tests replace it.
var videoURL = netease.VideoURL

// openVideo opens a video's stream with the system's media framework; tests
// replace it with a decoder's player.
var openVideo = func(url string) (*ui.VideoPlayer, error) { return myvideo.OpenURL(url) }

// videoAfter runs fn on the main thread after d, for the seek note a double
// tap leaves; tests replace it.
var videoAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// videoNoteFor is how long a double tap's note stays over the picture.
const videoNoteFor = 900 * time.Millisecond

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

// videoTitle is a video's name with who made it, as a share or a copy names
// it.
func videoTitle(v *netease.Video) string {
	if v == nil {
		return ""
	}
	if v.Artist != "" {
		return v.Name + " - " + v.Artist
	}
	return v.Name
}

// videoToggle plays and pauses a video, as the Space bar does: a video that
// played to its end plays again from the start.
func (a *app) videoToggle(p *ui.VideoPlayer) {
	if p == nil {
		return
	}
	switch {
	case p.Ended():
		p.Seek(0)
		p.Play()
	case p.Playing():
		p.Pause()
	default:
		p.Play()
	}
}

// togglePlay is what Space does: the video's transport while a video page
// shows one, and the song's everywhere else.
func (a *app) togglePlay() {
	if a.route.page == pageVideo && a.videoPlayer != nil {
		a.videoToggle(a.videoPlayer)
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
	a.videoHash = ""
	a.videoResumeAt, a.videoResumePlay = 0, false
	a.open(route{page: pageVideo, id: v.ID})
}

// enterVideo starts a video page: the song playing pauses for it, and the
// page starts with its controls showing and the list's clearest stream.
func (a *app) enterVideo() {
	if a.videoCur == nil || a.videoCur.ID != a.route.id {
		return
	}
	a.videoHash = ""
	a.videoResumeAt, a.videoResumePlay = 0, false
	a.setVideoControls(true)
	if a.videoNote != nil {
		a.videoNote.Set("")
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
	a.setVideoControls(true)
	if a.videoNote != nil {
		a.videoNote.Set("")
	}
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
	if a.videoCtrl == nil {
		a.videoCtrl = ui.NewSignal(true)
	}
	if a.videoNote == nil {
		a.videoNote = ui.NewSignal("")
	}
	ui.Loading(func() {
		a.videoShell(v, nil, &videoFailure{text: "正在加载视频…"})
	}, func() {
		// The stream asked for is the quality chosen on the page, or the
		// one the list named when none was chosen yet.
		src := ui.NewAsync(func() int64 { return a.videoCur.ID }, func(ctx context.Context, _ int64) (string, error) {
			at := *a.videoCur
			if q := a.chosenQuality(&at); q.Hash != "" {
				at.Hash = q.Hash
			}
			return a.fetchVideoURL(ctx, at)
		})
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
				// A new quality opens a new stream at the place the old
				// one had reached, playing if it was.
				if a.videoResumeAt > 0 || a.videoResumePlay {
					at, play := a.videoResumeAt, a.videoResumePlay
					a.videoResumeAt, a.videoResumePlay = 0, false
					if at > 0 {
						p.Seek(at)
					}
					if play {
						p.Play()
					}
				}
				a.videoShell(v, p, nil)
			})
		})
	})
}

// chosenQuality is the stream of v the page asks for: the one chosen in its
// quality menu, the one its list named as clearest where it can have one, or
// its first quality.
func (a *app) chosenQuality(v *netease.Video) netease.VideoQuality {
	if len(v.Qualities) == 0 {
		return netease.VideoQuality{Hash: v.Hash}
	}
	if a.videoHash != "" {
		for _, q := range v.Qualities {
			if q.Hash == a.videoHash {
				return q
			}
		}
	}
	for _, q := range v.Qualities {
		if q.Hash == v.Hash {
			return q
		}
	}
	return v.Qualities[0]
}

// setVideoQuality plays v from another quality's stream, keeping its place
// and whether it was playing.
func (a *app) setVideoQuality(v *netease.Video, q netease.VideoQuality) {
	if q.Hash == "" || q.Hash == a.chosenQuality(v).Hash {
		return
	}
	if a.videoPlayer != nil {
		a.videoResumeAt, a.videoResumePlay = a.videoPlayer.Position(), a.videoPlayer.Playing()
	}
	a.videoHash = q.Hash
	a.closeVideoPlayer()
	a.touch()
}

// videoControlsShown reports whether the page shows its controls and words,
// or only the picture.
func (a *app) videoControlsShown() bool {
	if a.videoCtrl == nil {
		return true
	}
	return a.videoCtrl.Get()
}

// setVideoControls shows or hides the page's controls and words. The picture
// takes the room they leave when they go.
func (a *app) setVideoControls(on bool) {
	if a.videoCtrl == nil {
		a.videoCtrl = ui.NewSignal(on)
		return
	}
	a.videoCtrl.Set(on)
}

// seekVideoBy moves the video d from where it is, for a double tap on one
// side of the picture, and says so for a moment.
func (a *app) seekVideoBy(d time.Duration) {
	p := a.videoPlayer
	if p == nil {
		return
	}
	at := p.Position() + d
	if at < 0 {
		at = 0
	}
	if dur := p.Duration(); dur > 0 && at > dur {
		at = dur
	}
	p.Seek(at)
	a.setVideoControls(true)
	switch {
	case d < 0:
		a.flashVideoNote(fmt.Sprintf("快退 %d 秒", int(-d/time.Second)))
	case d > 0:
		a.flashVideoNote(fmt.Sprintf("快进 %d 秒", int(d/time.Second)))
	}
}

// flashVideoNote shows note over the picture for a moment.
func (a *app) flashVideoNote(note string) {
	if a.videoNote == nil {
		return
	}
	a.videoNoteSeq++
	seq := a.videoNoteSeq
	a.videoNote.Set(note)
	videoAfter(videoNoteFor, func() {
		if a.videoNoteSeq != seq || a.videoNote == nil {
			return
		}
		a.videoNote.Set("")
		a.redraw()
	})
}

// openActionSheet opens the phone's sheet of actions under title.
func (a *app) openActionSheet(title string, acts []mobile.Action) {
	if a.videoSheet.open == nil {
		a.videoSheet.open = ui.NewSignal(false)
	}
	a.videoSheet.title, a.videoSheet.acts = title, acts
	a.videoSheet.open.Set(true)
}

// videoSheetView shows the actions asked for on a phone, in its sheet.
func (a *app) videoSheetView() {
	s := &a.videoSheet
	if s.open == nil {
		s.open = ui.NewSignal(false)
	}
	ui.Dynamic(func() {
		if !a.phone || !s.open.Get() {
			return
		}
		a.sheetActions(s.open, s.title, false, s.acts)
	})
}

// openVideoActions asks for a video's actions on a phone: to play it, to
// share its name, or to copy it.
func (a *app) openVideoActions(v *netease.Video) {
	if v == nil {
		return
	}
	cp := *v
	a.openActionSheet(cp.Name, []mobile.Action{
		{Label: "播放", OnTap: func() { a.openVideo(&cp) }},
		{Label: "分享…", OnTap: func() { a.shareVideo(&cp) }},
		{Label: "复制歌名和歌手", OnTap: func() { copyText(videoTitle(&cp)) }},
	})
}

// openVideoQualitySheet asks which of a video's streams to play, on a phone,
// where a menu has no button to drop from.
func (a *app) openVideoQualitySheet(v *netease.Video) {
	if v == nil {
		return
	}
	cp := *v
	acts := make([]mobile.Action, 0, len(cp.Qualities))
	for _, q := range cp.Qualities {
		q := q
		acts = append(acts, mobile.Action{Label: q.Label, OnTap: func() { a.setVideoQuality(&cp, q) }})
	}
	a.openActionSheet("清晰度", acts)
}

// shareVideo shares a video's name through the system sheet, falling back to
// the clipboard where the system has none, as sharing a song does.
func (a *app) shareVideo(v *netease.Video) {
	if v == nil {
		return
	}
	text := videoTitle(v)
	err := share(mygo.ShareOptions{Text: text})
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, mygo.ErrNoWindow) {
		if copyText(text) == nil {
			a.toast = "这个系统没有分享面板，已复制视频信息"
		} else {
			a.toast = "分享失败"
		}
		a.showToast()
		return
	}
	if err != nil {
		a.toast = "分享失败"
		a.showToast()
	}
}

// videoGeo is the room the video page has this frame, and how it lays the
// picture in it: above the words on a tall screen, beside them on a wide one
// (a phone or tablet held on its side), and across the whole screen while a
// phone plays it full screen.
type videoGeo struct {
	w, h float32
	side bool
	full bool
	ctrl bool
}

// videoGeoKey reads the room the video page has. It is what the page's
// layout follows, so that a phone turned on its side or a window resized
// fits the picture and the words in the room there is, and so that hiding
// the controls gives the picture the room they leave.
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
	ctrl := true
	if a.videoCtrl != nil {
		ctrl = a.videoCtrl.Get()
	}
	g := videoGeo{w: max(w, 0), h: max(h, 0), full: full, ctrl: full || ctrl}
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

// videoRelatedHeight is the room the related videos under the controls take:
// the gap above them, their heading, and the row of cards.
const videoRelatedHeight float32 = 204

// videoShowsRelated reports whether the tall layout has room to show the
// artist's other videos under the controls.
func (a *app) videoShowsRelated(v *netease.Video, g videoGeo, p *ui.VideoPlayer, fail *videoFailure) bool {
	return v.ArtistID != 0 && g.ctrl && g.h >= 640
}

// videoShellTall puts the picture over the words, the way a tall screen (a
// desktop window, a phone held upright) has room for: the picture takes the
// width it can have, up to 1180, and gives up width for height when the
// window is too short for it at that width.
func (a *app) videoShellTall(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, g videoGeo) {
	top, bottom := a.insets()
	related := a.videoShowsRelated(v, g, p, fail)
	infoH := float32(0)
	if g.ctrl {
		infoH = a.videoInfoHeight(v, p, fail, related)
	}
	frameW := min(g.w-32, 1180)
	if avail := g.h - infoH - 24; avail < frameW*9/16 {
		frameW = avail * 16 / 9
	}
	frameW = max(frameW, 0)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(videoBG), style.Padding(top, 0, bottom, 0)).Children(func() {
		ui.Box().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 16)).Children(func() {
			a.videoFrame(v, p, fail, frameW, frameW*9/16, 10)
		})
		if g.ctrl {
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(1180), style.AlignSelf(style.Center), style.Padding(14, 20, 20, 20), style.Gap(8)).Children(func() {
				a.videoInfo(v, p, fail, false)
				if related {
					a.videoRelated(v)
				}
			})
		}
	})
}

// videoShellSide puts the picture beside the words, for a phone or tablet
// held on its side, where stacking them would run the transport off the
// foot of the screen.
func (a *app) videoShellSide(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, g videoGeo) {
	top, bottom := a.insets()
	pad, gap := float32(14), float32(20)
	infoW := float32(0)
	if g.ctrl {
		infoW = min(max(g.w*0.34, 240), 340)
	} else {
		gap = 0
	}
	availW, availH := g.w-2*pad-gap-infoW, max(g.h-2*pad, 0)
	frameH, frameW := availH, availH*16/9
	if frameW > availW {
		frameW, frameH = max(availW, 0), max(availW, 0)*9/16
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(videoBG), style.Padding(top, 0, bottom, 0)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, pad), style.Gap(gap)).Children(func() {
			a.videoFrame(v, p, fail, frameW, frameH, 10)
			if g.ctrl {
				ui.Column().Style(style.Width(infoW), style.NoShrink(true), style.Gap(8), style.Justify(style.Center)).Children(func() {
					a.videoInfo(v, p, fail, false)
				})
			}
		})
	})
}

// videoShellFull is a video across the whole screen on a phone: the picture
// takes every pixel the page gives, and the title and transport lie over
// its foot, where a thumb reaches them.
func (a *app) videoShellFull(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) {
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
		a.videoPicture(v, p, fail)
		ui.Show(a.videoControlsShown, func() {
			ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(12, 18, 14, 18), style.Gap(8), style.Background(style.RGBA(0, 0, 0, 0.55))).Children(func() {
				a.videoInfo(v, p, fail, true)
			})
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
// a note for a seek, and the taps: one shows or hides the controls, two on
// either half step the video back or forward ten seconds.
func (a *app) videoPicture(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure) {
	if p == nil {
		note := "正在加载视频…"
		if fail != nil {
			note = fail.text
		}
		a.videoPoster(v, note, true)
		return
	}
	ui.Video(p).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
	ui.Show(func() bool { return !p.Ready() && p.Err() == nil }, func() {
		a.videoPoster(v, "正在加载视频…", true)
	})
	ui.Show(func() bool { return p.Err() != nil }, func() {
		a.videoPoster(v, "视频播放失败", false)
	})
	ui.Show(func() bool { return a.videoNote != nil && a.videoNote.Get() != "" }, func() {
		ui.Box().Style(style.Position(style.Absolute), style.Top(14), style.Left(0), style.Right(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(func() string { return a.videoNote.Get() }).Style(
				style.FontSize(12), style.FontWeight(600), style.TextColor(white),
				style.Background(style.RGBA(0, 0, 0, 0.66)), style.Padding(4, 10), style.Radius(999),
			)
		})
	})
	hit := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Cursor(style.CursorPointer)).Label("视频画面")
	hit.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		switch ev.Clicks {
		case 1:
			// One tap shows or hides the controls, giving the picture the
			// room they leave.
			a.setVideoControls(!a.videoControlsShown())
		case 2:
			// Two taps step back on the left half, forward on the right.
			half := hit.Bounds().W / 2
			if ev.X < half {
				a.seekVideoBy(-10 * time.Second)
			} else {
				a.seekVideoBy(10 * time.Second)
			}
		}
	})
}

// videoInfo puts the video's title, who made it and how long it runs into
// the column being built, and under them the transport or what stopped it.
func (a *app) videoInfo(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, full bool) {
	white := style.RGB(255, 255, 255)
	dim := style.RGBA(255, 255, 255, 0.55)
	ui.Text(v.Name).Style(style.FontSize(17), style.FontWeight(650), style.SingleLine(true), style.TextColor(white))
	a.videoMeta(v, dim)
	if p != nil {
		a.videoControls(v, p, full)
	} else if fail != nil && fail.retry != nil {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(fail.text).Style(style.FontSize(12.5), style.TextColor(dim))
			ui.Button("重试").Key("video-retry").OnClick(fail.retry)
		})
	}
}

// videoMeta is the line under a video's title: who made it, which opens
// their page where the list named them, and how long it runs.
func (a *app) videoMeta(v *netease.Video, dim style.Color) {
	dur := ""
	if v.Duration > 0 {
		dur = videoTime(time.Duration(v.Duration) * time.Millisecond)
	}
	if v.Artist != "" && v.ArtistID != 0 {
		ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
			b := ui.ButtonBase().Style(
				style.Background(style.Transparent), style.Padding(0), style.TextColor(dim), style.Cursor(style.CursorPointer),
				style.Hover(style.TextColor(style.RGB(255, 255, 255))),
				ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
			).FocusRing(false).Label(v.Artist)
			b.Children(func() {
				ui.Text(v.Artist).Style(style.FontSize(12.5))
			})
			b.OnClick(func() { a.openArtist(v.ArtistID) })
			if dur != "" {
				ui.Text("· "+dur).Style(style.FontSize(12.5), style.TextColor(dim), style.SingleLine(true))
			}
		})
		return
	}
	var meta []string
	if v.Artist != "" {
		meta = append(meta, v.Artist)
	}
	if dur != "" {
		meta = append(meta, dur)
	}
	if len(meta) > 0 {
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12.5), style.TextColor(dim), style.SingleLine(true))
	}
}

// videoInfoHeight is the room the words take under the picture: the block's
// padding, the title, the line under it and the transport, with the gaps
// between them, and the related videos when they show. A short window gives
// the picture what the words leave.
func (a *app) videoInfoHeight(v *netease.Video, p *ui.VideoPlayer, fail *videoFailure, related bool) float32 {
	h := float32(34 + 24) // the padding above and below, and the title
	if v.Artist != "" || v.Duration > 0 {
		h += 8 + 18
	}
	if p != nil {
		h += 8 + 38
	} else if fail != nil && fail.retry != nil {
		h += 8 + 30
	}
	if related {
		h += videoRelatedHeight
	}
	return h
}

// videoPoster is the still of a video under a note, which covers the frame
// while it loads or could not be played. A loading note turns a spinner
// over it, so the wait reads as work going on.
func (a *app) videoPoster(v *netease.Video, note string, busy bool) {
	ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.RGB(0, 0, 0)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if v.Cover != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(0.4)).Children(func() {
				a.coverFill(v.Cover, 640, 0)
			})
		}
		ui.Column().Style(style.Gap(10), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if busy {
				ui.Spinner().Style(style.Width(22), style.Height(22), style.TextColor(style.RGBA(255, 255, 255, 0.82))).Label("正在加载")
			}
			ui.Text(note).Style(style.FontSize(13), style.TextColor(style.RGBA(255, 255, 255, 0.82)))
		})
	})
}

// videoControls is the transport under a video: play and pause, the time
// played and the bar to seek it by, the time it runs, the quality of the
// stream where the list carried more than one, and on a phone the key that
// gives the picture the whole screen, or takes it back.
func (a *app) videoControls(v *netease.Video, p *ui.VideoPlayer, full bool) {
	white := style.RGB(255, 255, 255)
	playing := ui.NewSignal(p.IsPlaying())
	ui.Watch(p.IsPlaying, func(on, _ bool) { playing.Set(on) })
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
		btn := roundButton(22, white, "播放/暂停")
		btn.Children(func() {
			ui.DynamicOn(p.Ended, func(ended bool) {
				if ended {
					ui.Icon(iconReload).Style(style.Width(22), style.Height(22))
					return
				}
				playPause(btn, playing, 22)
			})
		})
		btn.OnClick(func() { a.videoToggle(p) })
		ui.Text(func() string { return videoTime(p.Position()) }).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, 0.75)), style.Width(56))
		a.videoScrubber(p).Style(style.Grow(1))
		ui.Text(func() string { return videoTime(p.Duration()) }).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, 0.55)), style.Width(56), style.TextAlign(style.End))
		if len(v.Qualities) > 1 {
			a.videoQualityButton(v, white)
		}
		if a.phone {
			if full {
				iconButton(iconFullExit, 18, white, "退出全屏").Key("video-full").OnClick(func() { a.setVideoFull(false) })
			} else {
				iconButton(iconFull, 18, white, "全屏播放").Key("video-full").OnClick(func() { a.setVideoFull(true) })
			}
		}
	})
	ui.Show(func() bool { return p.Buffering() && p.Ready() && p.Err() == nil }, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Spinner().Style(style.Width(12), style.Height(12), style.TextColor(style.RGBA(255, 255, 255, 0.55))).Label("正在缓冲")
			ui.Text("正在缓冲…").Style(style.FontSize(12), style.TextColor(style.RGBA(255, 255, 255, 0.55)))
		})
	})
	ui.Show(func() bool { return p.Ended() && p.Err() == nil }, func() {
		ui.Text("重新播放").Style(style.FontSize(12), style.TextColor(style.RGBA(255, 255, 255, 0.55)))
	})
}

// videoQualityButton is the control that names the stream playing and offers
// the others: a menu on a desktop, a sheet on a phone.
func (a *app) videoQualityButton(v *netease.Video, white style.Color) {
	cur := a.chosenQuality(v)
	b := ui.ButtonBase().Key("video-quality").Style(
		style.Direction(style.Horizontal), style.Gap(3), style.Align(style.Center),
		style.Padding(3, 6), style.Radius(6), style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(255, 255, 255, 0.12))),
		style.Pressed(style.Scale(0.95)),
	).FocusRing(false).Label("清晰度")
	b.Children(func() {
		ui.Text(cur.Label).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.RGBA(255, 255, 255, 0.75)))
		ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.TextColor(style.RGBA(255, 255, 255, 0.55)))
	})
	if a.phone {
		cp := *v
		b.OnClick(func() { a.openVideoQualitySheet(&cp) })
	} else {
		cp := *v
		b.Menu(func(m *ui.Menu) {
			for _, q := range cp.Qualities {
				q := q
				m.Item(q.Label).OnClick(func() { a.setVideoQuality(&cp, q) })
			}
		})
	}
}

// videoScrubber is a video's progress bar: it shows how far the video has
// played, seeks as it is let go or moved by the keys, thickens under the
// pointer, and over it names the time a drag is heading for.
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
	wrap := ui.Box().Style(style.Width(style.Fill), style.Height(18))
	wrap.Children(func() {
		ui.Show(func() bool { return drag.Get() }, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Top(-26),
				style.Left(func() style.Length {
					at := v.Get()
					d := dur()
					return style.Percent(float32(min(1, max(0, at/d))) * 100)
				}),
				style.TranslatePercent(-50, 0),
				style.Background(style.RGBA(0, 0, 0, 0.82)), style.Padding(3, 8), style.Radius(6),
			).Children(func() {
				ui.Text(func() string {
					return videoTime(time.Duration(v.Get() * float64(time.Second)))
				}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white))
			})
		})
		wrap.Children(func() { s.Style(style.Width(style.Fill)) })
	})
	return wrap
}

// videoRelated is the artist's other videos under the controls, a row that
// scrolls sideways. It is shown where the page has room (videoShowsRelated),
// so it fills the room reserved for it while it loads.
func (a *app) videoRelated(v *netease.Video) {
	a.videoRelMu.Lock()
	cached, ok := a.videoRel[v.ArtistID]
	a.videoRelMu.Unlock()
	if ok {
		a.videoRelatedCards(v, cached)
		return
	}
	ui.Loading(func() {
		s := npShimmer()
		ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Height(videoRelatedHeight-videoInfoGapTail)).Children(func() {
			ui.Text("更多视频").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(style.RGBA(255, 255, 255, 0.85)))
			ui.Row().Style(style.Gap(12), style.Height(170)).Children(func() {
				for i := range 4 {
					ui.Column().Key(i).Style(style.Width(160), style.NoShrink(true), style.Gap(9)).Children(func() {
						s.bone(10).Style(style.AspectRatio(16.0 / 9.0))
						s.text(13.5, 1.35).Style(style.Width(style.Percent(86)))
						s.text(12, 1.3).Style(style.Width(style.Percent(50)))
					})
				}
			})
		})
	}, func() {
		src := ui.NewAsync(func() int64 { return v.ArtistID }, func(_ context.Context, id int64) (*[]netease.Video, error) {
			a.videoRelMu.Lock()
			if vs, ok := a.videoRel[id]; ok {
				a.videoRelMu.Unlock()
				return &vs, nil
			}
			a.videoRelMu.Unlock()
			vs, _, err := videosBy(id, 8, 0)
			if err == nil {
				a.videoRelMu.Lock()
				if a.videoRel == nil {
					a.videoRel = map[int64][]netease.Video{}
				}
				a.videoRel[id] = vs
				a.videoRelMu.Unlock()
			}
			return &vs, err
		})
		ui.DynamicOn(src.Get, func(pvs *[]netease.Video) {
			a.videoRelatedCards(v, *pvs)
		})
	})
}

// videoRelatedCards shows the artist's videos other than v as a row that
// scrolls sideways.
func (a *app) videoRelatedCards(v *netease.Video, vs []netease.Video) {
	others := make([]netease.Video, 0, len(vs))
	for _, rv := range vs {
		if rv.ID != v.ID {
			others = append(others, rv)
		}
	}
	if len(others) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Height(videoRelatedHeight-videoInfoGapTail)).Children(func() {
		ui.Text("更多视频").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(style.RGBA(255, 255, 255, 0.85)))
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Gap(12), style.Height(170)).Scrollbars(false).Children(func() {
			for i := range others {
				ui.Box().Key(i).Style(style.Width(160), style.NoShrink(true)).Children(func() {
					a.videoCard(&others[i], 160)
				})
			}
		})
	})
}

// videoInfoGapTail is the gap between the transport and the related row,
// already counted in videoRelatedHeight.
const videoInfoGapTail float32 = 8

// videoGridSkeleton stands in for a grid of video cards while the list
// loads, so the tab shows the shape of what is coming instead of an empty
// page.
func (a *app) videoGridSkeleton(s shimmer) {
	n := max(6, a.columns(230)*2)
	ui.Box().Label("视频加载中").Style(style.Columns(style.Repeat(a.columns(230), style.Fr(1))), style.GapX(20), style.GapY(24)).Children(func() {
		for i := range n {
			ui.Column().Key(i).Style(style.Gap(9), style.Align(style.Stretch)).Children(func() {
				s.bone(10).Style(style.AspectRatio(16.0 / 9.0))
				s.text(13.5, 1.35).Style(style.Width(style.Percent(88)))
				s.text(12, 1.3).Style(style.Width(style.Percent(52)))
			})
		}
	})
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
// set. On a phone a long press asks for its actions; on a desktop the
// right-click menu does, and the card lifts under the pointer.
func (a *app) videoCard(v *netease.Video, maxWidth float32) {
	p := a.pal
	card := ui.ButtonBase().Key("video").Style(style.Width(style.Fill), style.Gap(9), style.Direction(style.Vertical), style.Align(style.Stretch)).FocusRing(false).Label(v.Name)
	if maxWidth > 0 {
		card.Style(style.MaxWidth(maxWidth))
	}
	var hovered *ui.Signal[bool]
	if !a.phone {
		hovered = hoveredBy(card)
		card.Style(style.Y(func() float32 {
			if hovered.Get() {
				return -3
			}
			return 0
		}), ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: ui.Snappy}))
	}
	card.Children(func() {
		cover := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(16.0/9.0), style.Radius(10), style.Overflow(style.Clip))
		if hovered != nil {
			cover.Style(style.Shadow(func() style.BoxShadow {
				if hovered.Get() {
					return style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
				}
				return style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
			}))
		} else {
			cover.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}))
		}
		cover.Children(func() {
			a.coverFill(v.Cover, 640, 0)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				badge := ui.Box().Style(
					style.Width(46), style.Height(46), style.Radius(24), style.Background(style.RGBA(0, 0, 0, 0.55)),
					style.Align(style.Center), style.Justify(style.Center),
				)
				if hovered != nil {
					badge.Style(style.Opacity(func() float32 {
						if hovered.Get() {
							return 1
						}
						return 0.86
					}))
				} else {
					badge.Style(style.Opacity(0.86))
				}
				badge.Children(func() {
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
	if a.phone {
		card.OnLongPress(func() {
			a.openVideoActions(v)
			hapticImpact()
		})
	} else {
		card.ContextMenu(func(m *ui.Menu) {
			m.Item("播放").OnClick(func() { a.openVideo(v) })
			m.Item("分享…").OnClick(func() { a.shareVideo(v) })
			m.Item("复制歌名和歌手").OnClick(func() { copyText(videoTitle(v)) })
		})
	}
}
