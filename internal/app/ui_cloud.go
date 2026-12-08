package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/localfolder"
	"netease-music-mygo/internal/netease"
)

// The music cloud: the files the listener uploaded themselves, which KuGou
// keeps for the account and streams back like any other song. What is put
// there from here is in the phone's 我的 - 云盘, and the other way round.
//
// The page lists them, plays them, takes them out and puts files in: the
// same three the cloud service offers.

// The calls the page makes; tests replace them.
var (
	cloudSongs  = netease.CloudSongs
	cloudUpload = netease.CloudUploadFile
	cloudDelete = netease.CloudDelete
	// The phone's picker of audio files, and the access it keeps to them
	// until they are read. Tests replace them.
	pickAudioFiles    = localfolder.Open
	releaseAudioFiles = localfolder.Release
)

// cloudPageSize is how many songs are asked for at a time. The service
// answers pages, and the page shows them all: a cloud of a few hundred
// files is a handful of calls.
const cloudPageSize = 100

// cloudPageLimit is the most songs the page reads before it says so.
const cloudPageLimit = 1000

// loadCloud shows the cloud's songs, reading them the first time the page
// shows or once they were emptied.
func (a *app) loadCloud() {
	if a.cloudLoading || len(a.cloudTracks) > 0 {
		return
	}
	a.refreshCloud()
}

// refreshCloud reads the cloud again, all of it, and replaces what the page
// shows.
func (a *app) refreshCloud() {
	if a.cloudLoading {
		return
	}
	if a.profile == nil {
		a.cloudTracks, a.cloudTotal, a.cloudErr = nil, 0, ""
		return
	}
	a.cloudLoading, a.cloudErr = true, ""
	go func() {
		tracks, total, err := fetchCloud()
		a.post(func() { a.setCloud(tracks, total, err) })
	}()
}

// fetchCloud reads the whole cloud, a page at a time.
func fetchCloud() ([]netease.Track, int, error) {
	var all []netease.Track
	total := 0
	for page := 1; ; page++ {
		songs, n, err := cloudSongs(page, cloudPageSize)
		if err != nil {
			return nil, 0, err
		}
		total = n
		all = append(all, songs...)
		if len(songs) < cloudPageSize || len(all) >= total || len(all) >= cloudPageLimit {
			break
		}
	}
	return all, max(total, len(all)), nil
}

// setCloud makes tracks the cloud's songs, as reading it found them.
func (a *app) setCloud(tracks []netease.Track, total int, err error) {
	a.cloudLoading = false
	if err != nil {
		a.cloudErr = "无法读取音乐云盘"
		return
	}
	a.cloudTracks, a.cloudTotal, a.cloudErr = tracks, total, ""
}

// cloudShown returns the songs the page lists: the cloud's, or those of them
// the filter keeps.
func (a *app) cloudShown() []netease.Track {
	q := strings.ToLower(strings.TrimSpace(a.cloudFilter.Get()))
	if q == "" {
		return a.cloudTracks
	}
	out := make([]netease.Track, 0, 16)
	for _, tr := range a.cloudTracks {
		if strings.Contains(strings.ToLower(tr.Name), q) ||
			strings.Contains(strings.ToLower(tr.ArtistNames()), q) ||
			strings.Contains(strings.ToLower(tr.CloudName), q) {
			out = append(out, tr)
		}
	}
	return out
}

func (a *app) cloudPage() {
	a.trackRows(a.cloudShown(), true, a.cloudHeader)
}

// cloudHeader names the page, how much is in the cloud and how big it is,
// with what can be done with it all and a field to find one.
func (a *app) cloudHeader() {
	p := a.pal
	sub := "还没有读取"
	switch {
	case a.profile == nil:
		sub = "登录后可用"
	case a.cloudLoading:
		sub = "正在读取…"
	case a.cloudErr != "":
		sub = a.cloudErr
	case len(a.cloudTracks) > 0:
		sub = fmt.Sprintf("%d 首 · %s", len(a.cloudTracks), cloudSizeText(cloudSize(a.cloudTracks)))
		if a.cloudTotal > len(a.cloudTracks) {
			// A cloud longer than the page reads says how much of it shows.
			sub = fmt.Sprintf("已读 %d/%d 首 · %s", len(a.cloudTracks), a.cloudTotal, cloudSizeText(cloudSize(a.cloudTracks)))
		}
	}
	a.pageHeading("音乐云盘", sub)
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(0, 0, 10, 0)).Children(func() {
		if a.profile != nil {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlus, "上传", p.accent, p.onAccent).OnClick(func() {
				a.uploadCloud()
			})
		}
		if len(a.cloudTracks) > 0 {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlay, "播放全部", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.pl.PlayQueue(a.cloudShown(), 0)
			})
		}
		if a.profile != nil && !a.cloudLoading {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconReload, "刷新", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.refreshCloud()
			})
		}
		ui.Box().Style(s.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.cloudBusy != "" {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.cloudBusy).Style(s.FontSize(12), s.TextColor(p.muted))
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.cloudTracks) > 0 {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloudFilter in a *ui.Signal and pass it
		ui.TextInput(a.cloudFilter).
			Placeholder("筛选歌名、歌手或文件名").Key("cloud-filter").
			Style(s.FontSize(13), s.Width(280), s.Margin(0, 0, 8, 0))
	}
	if len(a.cloudShown()) == 0 {
		a.cloudEmpty(len(a.cloudTracks) > 0)
	}
}

// cloudEmpty says what the page is for before it has songs, or why the
// filter keeps them all.
func (a *app) cloudEmpty(filtered bool) {
	p := a.pal
	ui.Column().Style(s.Padding(0, 0, 60, 0), s.MinHeight(220), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.profile == nil:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCloud).Style(s.Width(34), s.Height(34)).Style(s.TextColor(p.faint))
			ui.Text("登录后可以听云盘里的歌").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("手机上「我的 - 云盘」里的音乐，这里都能看到").Style(s.FontSize(12.5), s.TextColor(p.muted))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconUser, "登录酷狗", p.accent, p.onAccent).OnClick(func() {
				a.openLogin()
			})
		case a.cloudLoading:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconReload).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text("正在读取音乐云盘…").Style(s.FontSize(14.5), s.FontWeight(600))
		case a.cloudErr != "":
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCloud).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text(a.cloudErr).Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconReload, "重试", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.refreshCloud()
			})
		case filtered:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconSearch).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text("没有符合的歌").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): this handler changes a.cloudFilter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconX, "清除筛选", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.cloudFilter.Set("")
			})
		default:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCloud).Style(s.Width(34), s.Height(34)).Style(s.TextColor(p.faint))
			ui.Text("云盘还是空的").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("把自己的音乐传上去，或者下载到本地后再听").Style(s.FontSize(12.5), s.TextColor(p.muted))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlus, "上传歌曲", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.uploadCloud()
			})
		}
	})
}

// uploadCloud asks for the files to put in the cloud, and puts them there
// one after another, saying which of how many it is on.
func (a *app) uploadCloud() {
	if a.profile == nil {
		a.openLogin()
		return
	}
	if a.cloudBusy != "" {
		return
	}
	go func() {
		paths, release, err := a.pickAudio("上传到音乐云盘", "上传")
		defer release()
		if err != nil || len(paths) == 0 {
			return
		}
		done, failed := 0, 0
		for i, path := range paths {
			a.post(func() {
				a.cloudBusy = fmt.Sprintf("正在上传 %d/%d", i+1, len(paths))
			})
			if _, err := cloudUpload(cloudFileInfo(path)); err != nil {
				failed++
				continue
			}
			done++
		}
		a.post(func() {
			a.cloudBusy = ""
			switch {
			case done > 0 && failed > 0:
				a.toast = fmt.Sprintf("已上传 %d 首，%d 首失败", done, failed)
				a.showToast()
			case done > 0:
				a.toast = fmt.Sprintf("已上传 %d 首到云盘", done)
				a.showToast()
			default:
				a.toast = "上传失败，请稍后再试"
				a.showToast()
			}
			a.refreshCloud()
		})
	}()
}

// pickAudio asks which audio files to take, for the cloud or for the local
// library's own folder. A phone picks with the system's picker, which reaches
// the files a desktop dialog cannot and keeps its hold on them until they are
// read; elsewhere the desktop's dialog answers. It also returns what to call
// once the files are read, which gives that hold back.
func (a *app) pickAudio(title, button string) (paths []string, release func(), err error) {
	if a.phone && folderInPlace() {
		paths, err = pickAudioFiles(context.Background())
		if err != nil || len(paths) == 0 {
			releaseAudioFiles(context.Background())
			return nil, func() {}, err
		}
		return paths, func() { releaseAudioFiles(context.Background()) }, nil
	}
	paths, err = openLocalDialog(mygo.OpenDialogOptions{
		Title:       title,
		ButtonLabel: button,
		Multiple:    true,
		Filters: []mygo.FileFilter{{
			Name:       "音频文件",
			Extensions: []string{"mp3", "flac", "ogg", "oga", "opus", "m4a", "mp4", "m4b", "wav"},
		}},
	})
	return paths, func() {}, err
}

// cloudFileInfo reads what a file says it is, for the entry the cloud keeps:
// its tags when it has them, and its name when it does not.
func cloudFileInfo(path string) netease.CloudUpload {
	f := netease.CloudUpload{Path: path}
	if t, err := local.Read(path); err == nil {
		f.Name = t.Name
		f.Singer = t.Artist
		f.Duration = t.Length.Milliseconds()
	}
	if f.Name == "" {
		f.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return f
}

// deleteCloud takes a song out of the cloud, once the listener says so.
func (a *app) deleteCloud(tr *netease.Track) {
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageWarning,
			Title:   "从云盘删除",
			Message: "《" + tr.Name + "》将从音乐云盘里删除，手机和其他设备上也听不到了。",
			Buttons: []string{"取消", "删除"},
		})
		if err != nil || res.Button != 1 {
			return
		}
		err = cloudDelete([]int64{tr.ID})
		a.post(func() {
			if err != nil {
				a.toast = "删除失败，请稍后再试"
				a.showToast()
				return
			}
			a.toast = "已从云盘删除"
			a.showToast()
			a.cloudTracks = removeTrack(a.cloudTracks, tr.ID)
			a.cloudTotal = max(a.cloudTotal-1, len(a.cloudTracks))
		})
	}()
}

// removeTrack returns tracks without the one of id.
func removeTrack(tracks []netease.Track, id int64) []netease.Track {
	out := tracks[:0]
	for _, tr := range tracks {
		if tr.ID != id {
			out = append(out, tr)
		}
	}
	return out
}

// cloudItems builds the menu of a song of the cloud: what can be done with
// it here, which is copying its name, playing it, and taking it out of the
// cloud.
func (a *app) cloudItems(m *ui.Menu, tr *netease.Track) {
	m.Item("复制歌名").OnClick(func() { copyText(tr.Name) })
	m.Item("复制歌名和歌手").OnClick(func() { copyText(tr.Name + " - " + tr.ArtistNames()) })
	m.Separator()
	m.Item("下载").OnClick(func() { a.downloads().add([]netease.Track{*tr}) })
	m.Separator()
	m.Item("从云盘删除").OnClick(func() { a.deleteCloud(tr) })
}

// cloudSize is how many bytes the cloud's songs take, as it listed them.
func cloudSize(tracks []netease.Track) int64 {
	var n int64
	for _, tr := range tracks {
		n += tr.Size
	}
	return n
}

// cloudSizeText says a size as people read it.
func cloudSizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
