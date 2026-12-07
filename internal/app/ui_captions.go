package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/speech"
)

// captionsPane shows the episode playing's captions as lyrics show, in
// Now Playing: written down on the device as it plays. Without the model,
// it offers to download it.
func (a *app) captionsPane(tr *netease.Track, h float32) {
	c := ui.Current()
	pl := a.pl
	cs := &a.captions
	if !a.modelReady() {
		a.modelCard()
		return
	}
	if !a.settings.Captions {
		a.captionsNote("字幕已关闭", "开启字幕", func() {
			a.settings.Captions = true
			a.settings.save()
			a.syncCaptions()
		})
		return
	}
	// Until the player says the episode changed, what the app has is the
	// last one's: none of it shows.
	var lines []lyrics.Line
	if cs.program == tr.ProgramID {
		lines = cs.lines
	}
	pos := pl.Position()
	if len(lines) == 0 {
		switch {
		case cs.program != tr.ProgramID:
			a.captionsNote("正在识别…", "", nil)
		case cs.failed == cs.program:
			a.captionsNote("字幕生成失败", "", nil)
		case a.captionsWritten():
			a.captionsNote("这期节目没有识别到语音", "", nil)
		default:
			a.captionsNote("正在识别…", "", nil)
		}
		return
	}
	cur := lyrics.Index(lines, pos)
	// A line stays lit through a pause, but not where nothing is written
	// down yet: after a seek ahead, until the words there are.
	if cur >= 0 && pos >= lines[cur].End && a.captionsWriting(pos) {
		cur = -1
	}
	if pl.Playing() {
		if i := lyrics.Index(lines, pos); i+1 < len(lines) {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(lines[i+1].At - pos + 20*time.Millisecond)
		}
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		// A new song starts at its first line, as on the lyrics page.
		a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
	}
	lag := a.lyricGlide.step(a.lyricScroll)
	scroll := ui.ScrollView().Key("captions").Style(style.Grow(1), style.Padding(0, 8, h*0.5, 0)).TrackScroll(&a.lyricScroll)
	a.timedLines(scroll, lines, pos, cur, lag, linesStyle{size: 24, weight: 700, lineHeight: 1.4}, false, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cs.work != nil {
			ui.Text("正在识别…").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.35)), style.Padding(16, 12))
		}
	})
}

// captionsNote says how the captions are, in the middle of the pane, with
// a button if there is something to do.
func (a *app) captionsNote(text, button string, act func()) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).Children(func() {
		ui.Text(text).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if button != "" && pillButton(nil, button, white.Alpha(0.14), white).Clicked() {
			act()
		}
	})
}

// modelCard offers to download the model that writes captions, and shows
// how far its download is.
func (a *app) modelCard() {
	m := &a.captions.model
	ui.Column().Style(style.Grow(1), style.Justify(style.Center), style.Gap(14), style.Padding(0, 12, 48, 12), style.MaxWidth(440)).Children(func() {
		ui.Text("为听书生成字幕").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.3))
		ui.Textf("下载语音识别模型（约 %s）后，节目会在本机边播边转写成字幕，像歌词一样随播放滚动，点一句即可跳到那里。音频不会上传。", megabytes(speech.ModelSize())).
			Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(white.Alpha(0.6)))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.downloading {
			share := float32(0)
			if m.total > 0 {
				share = float32(m.done) / float32(m.total)
			}
			ui.Box().Style(style.Height(6), style.Radius(3), style.Background(white.Alpha(0.14)), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Height(6), style.Radius(3), style.Width(style.Percent(share*100)), style.Background(white.Alpha(0.85)))
			})
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Textf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total)).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(nil, "取消", white.Alpha(0.14), white).OnClick(func() {
					a.cancelModelDownload()
				})
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.err != "" {
			ui.Text(m.err).Style(style.FontSize(13), style.TextColor(style.Hex("#ff8a80")))
		}
		label := "下载模型"
		if m.err != "" {
			label = "重试"
		}
		ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(nil, label, white, style.Hex("#141416")).OnClick(func() {
				a.startModelDownload()
			})
		})
	})
}

// megabytes says n bytes in megabytes, or gigabytes once there are many.
func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// captionSettings are the settings' rows for captions.
func (a *app) captionSettings(row func(label, desc string, control func())) {
	m := &a.captions.model
	s := &a.settings
	row("听书字幕", "播放节目时在本机转写语音，生成可滚动的字幕；转写时会多用一些电量", func() {
		if a.settingSwitch("captions", &s.Captions, "听书字幕", !a.modelReady()) {
			a.changed()
			a.syncCaptions()
		}
	})
	var desc string
	switch {
	case m.downloading:
		desc = fmt.Sprintf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total))
	case a.modelReady():
		desc = "Qwen3-ASR，已下载，占用 " + megabytes(speech.ModelSize())
	default:
		desc = "Qwen3-ASR，约 " + megabytes(speech.ModelSize()) + "，下载后才能生成字幕"
	}
	row("语音识别模型", desc, func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case m.downloading:
			ui.Button("取消").Key("model").OnClick(func() {
				a.cancelModelDownload()
			})
		case a.modelReady():
			ui.Button("删除").Key("model").OnClick(func() {
				a.deleteModel()
			})
		default:
			ui.Button("下载").Key("model").OnClick(func() {
				a.startModelDownload()
			})
		}
	})
}
