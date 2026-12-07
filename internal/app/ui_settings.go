package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
)

// openSettings shows the settings window, opening it the first time.
// On phones, where the app has one screen, it is a page in the stack.
func (a *app) openSettings() {
	if a.phone {
		a.phoneTab = 3
		a.open(route{page: pageSettings})
		return
	}
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		a.measureCache()
		return
	}
	a.measureCache()
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "设置",
		Width:           560,
		Height:          720,
		MinWidth:        480,
		MinHeight:       420,
		StateKey:        "settings",
		DisableMaximize: true,
		DisableMinimize: true,
		// The app's menu has nothing for this window: on Linux and
		// Windows it stays out of sight until Alt shows it.
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		a.syncDock()
	})
	a.syncDock()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	// The 概念版 changes how every request is signed, so it is told at once
	// rather than on the next run.
	netease.SetConcept(a.settings.Concept)
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// settingSwitch is the system switch on a phone and the desktop's in the
// settings window. Both write to the setting the caller hands in.
func (a *app) settingSwitch(key any, on *bool, label string, off bool) bool {
	c := ui.Current()
	if a.phone {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		return mobile.Switch(c.Key(key), on).Disabled(off).Changed()
	}
	// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	return ui.Switch(on).Key(key).Label(label).Disabled(off).Changed()
}

func (a *app) settingsView() {
	c := ui.Current()
	t := *c.Theme()
	p := paletteFor(&t)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	// TODO(mygo 1.0): .Background(p.sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	c.Root().Style(style.Background(p.sidebar))
	if !a.phone {
		// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
		c.OnShortcut(ui.Cmd, ui.KeyW, func() { a.settingsWin.Close() })
	}
	s := &a.settings

	// A phone gets the system's own grouped rows and switches: their row
	// height, side padding, separators and touch feedback are the ones the
	// other phone screens use. The desktop keeps its compact window list.
	padX := float32(28)
	if a.phone {
		padX = 12
	}
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, padX, 32, padX), style.Gap(8)).Children(func() {
		group := func(title string, rows func()) {
			if a.phone {
				mobile.Section(title, rows)
				return
			}
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.Margin(14, 4, 4, 4))
			// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Radius(12), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline)).Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(rows)
		}
		row := func(label, desc string, control func()) {
			if a.phone {
				mobile.ListRow(mobile.RowOptions{Title: label, Subtitle: desc, Trailing: control})
				return
			}
			ui.Row().Style(style.Padding(12, 16), style.Gap(16), style.Align(style.Center), style.MinHeight(48)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500))
					if desc != "" {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(desc).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.4))
					}
				})
				control()
			})
		}
		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			group("通用", func() {
				row("应用图标", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label
					for i, ic := range appIcons {
						labels[i] = ic.label
						if ic.id == s.AppIcon {
							chosen = ic.label
						}
					}
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ui.Select(&chosen, labels).Key("app-icon").Label("应用图标").Style(style.Width(150)).Changed() {
						for _, ic := range appIcons {
							if ic.label == chosen {
								s.AppIcon = ic.id
							}
						}
						a.changed()
						a.changeAppIcon()
					}
				})
			})
		}

		// Only on macOS, the one with a notch player.
		if a.notch != nil {
			group("刘海播放器", func() {
				row("显示刘海播放器", "在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开", func() {
					if a.settingSwitch("notch", &s.Notch, "显示刘海播放器", false) {
						a.changed()
					}
				})
				row("播放时显示实时活动", "在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标", func() {
					if a.settingSwitch("activity", &s.NotchActivity, "播放时显示实时活动", !s.Notch) {
						a.changed()
					}
				})
				row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏", func() {
					if a.settingSwitch("virtual", &s.NotchVirtual, "在无刘海的屏幕上常驻显示", !s.Notch) {
						a.changed()
					}
				})
			})
		}

		group("播放", func() {
			row("音质", "按选定的音质播放与缓存；没有该音质时，退到能听到的最高一档。下一首歌曲开始生效", func() {
				labels := make([]string, len(qualityLevels))
				chosen := qualityLevels[2].label
				for i, q := range qualityLevels {
					labels[i] = q.label
					if q.level == s.Quality {
						chosen = q.label
					}
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Select(&chosen, labels).Key("quality").Label("音质").Style(style.Width(150)).Changed() {
					for _, q := range qualityLevels {
						if q.label == chosen {
							s.Quality = q.level
						}
					}
					a.changed()
				}
			})
			row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
				if a.settingSwitch("hot-comments", &s.HotComments, "间奏时显示热评", false) {
					a.changed()
				}
			})
			row("酷狗概念版", "以酷狗概念版的身份播放：概念版会员可听会员歌曲，账号旁显示概念版标识；切换后需要重新登录", func() {
				if a.settingSwitch("concept", &s.Concept, "酷狗概念版", false) {
					a.changed()
					// The mode decides how everything is signed from here
					// on, including the code the sign-in dialog asks for.
					netease.SetConcept(s.Concept)
					// A login belongs to the client it was made as: the other
					// client's app is refused the token, so the listener signs
					// in again rather than meeting that as a playback error.
					if a.profile != nil && a.profile.Lite != s.Concept {
						a.signOut()
						a.openLogin()
					}
				}
			})
			row("音量均衡", "按酷狗音乐测得的响度调整每首歌的音量，让歌曲听起来一样响", func() {
				if a.settingSwitch("normalize", &s.Normalize, "音量均衡", false) {
					a.pl.SetVolume(a.volume)
					a.changed()
				}
			})
		})

		if a.captionsShown() {
			group("听书", func() { a.captionSettings(row) })
		}

		group("缓存", func() {
			row("歌曲缓存", "听过的歌曲保存在本机，再次播放无需等待，也不耗流量；"+a.cacheUsage(), func() {
				labels := make([]string, len(cacheLimits))
				chosen := cacheLimits[2].label
				for i, l := range cacheLimits {
					labels[i] = l.label
					if l.mb == s.CacheMB {
						chosen = l.label
					}
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Select(&chosen, labels).Key("cache").Label("歌曲缓存").Style(style.Width(150)).Changed() {
					for _, l := range cacheLimits {
						if l.label == chosen {
							s.CacheMB = l.mb
						}
					}
					a.changed()
					a.applyCacheLimit()
				}
			})
			row("清除缓存", "删除保存在本机的全部歌曲", func() {
				ui.Button("清除").Key("clear-cache").Disabled(a.cacheUsed <= 0).OnClick(func() {
					a.clearCache()
				})
			})
		})

		group("下载", func() {
			where := a.downloadDir()
			desc := where
			if a.phone {
				// A phone writes downloads only into the folder the listener
				// picked for the local library: that is the one place the
				// system lets the app write into, and the one the page reads
				// the songs back from. Its path is on the local page, and a
				// path here would run the row off the screen.
				desc = "存进「本地音乐」的文件夹"
			}
			row("下载位置", desc, func() {
				label := "选择…"
				if a.phone {
					label = "更换"
				}
				ui.Button(label).Key("download-dir").OnClick(func() {
					a.chooseDownloadDir()
				})
			})
			formatDesc := "可用 {歌名}、{歌手}、{专辑}、{音质}、{时长}，用 / 分子文件夹；留空则用 {歌手} - {歌名}"
			// Kept as it is typed: there is nothing else to apply.
			formatInput := func() ui.Element {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.DownloadFormat in a *ui.Signal and pass it
				return ui.TextInput(&s.DownloadFormat).
					Placeholder(defaultDownloadFormat).Key("download-format").
					Label("命名格式").Style(style.FontSize(13))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.phone {
				// A 220px field beside the label leaves its description a
				// thin 64px strip on a phone. The field goes full width
				// under the label instead.
				ui.Column().Style(style.Padding(12, 16), style.Gap(10)).Children(func() {
					ui.Text("命名格式").Style(style.FontSize(13.5), style.FontWeight(500))
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatDesc).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.4))
					in := formatInput()
					in.OnChange(func() { s.save() })
					in.FillWidth()
				})
			} else {
				row("命名格式", formatDesc, func() {
					in := formatInput().Style(style.Width(220))
					in.OnChange(func() { s.save() })
				})
			}
			row("下载音质", "下载时请求的音质；没有这一档时，退到能下到的最高一档", func() {
				labels := make([]string, len(qualityLevels))
				chosen := "无损（FLAC）"
				for i, q := range qualityLevels {
					labels[i] = q.label
					if q.level == s.DownloadQuality {
						chosen = q.label
					}
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Select(&chosen, labels).Key("download-quality").Label("下载音质").Style(style.Width(150)).Changed() {
					for _, q := range qualityLevels {
						if q.label == chosen {
							s.DownloadQuality = q.level
						}
					}
					a.changed()
				}
			})
		})

		group("本地音乐", func() {
			title, desc, pick := "音乐文件夹", a.localDir(), "选择…"
			if a.localLost {
				desc = "系统收回了访问权限，需要重新选择"
			}
			if a.phone && !folderInPlace() {
				// A phone without the plugin can only be handed songs, which
				// the app copies into its own folder.
				title, desc, pick = "添加歌曲", "把手机里的歌加进本地音乐", "添加"
			}
			row(title, desc, func() {
				ui.Button(pick).Key("local-dir").OnClick(func() {
					a.chooseLocalDir()
				})
			})
			row("重新扫描", "读取文件夹里每首歌的标签、封面与歌词：播放时直接从文件读取，下载的歌也能听", func() {
				ui.Button("扫描").Key("local-scan").OnClick(func() {
					a.loadLocal()
				})
			})
		})

		group("外观", func() {
			row("外观", "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
				segmented(&i, func() {
					s.Appearance = modes[i]
					a.changed()
				}, "跟随系统", "浅色", "深色")
			})
		})

		group("实验性功能", func() {
			row("进度条烟雾特效", "播放时进度条化作拖着烟雾的光点，随音乐起伏；会多用一些电量", func() {
				if a.settingSwitch("smoke", &s.Smoke, "进度条烟雾特效", false) {
					a.changed()
				}
			})
			row("烟雾背景", "播放页的背景化作封面色调的烟雾，缓缓升起，随低音起伏；仍在打磨，会多用一些电量", func() {
				if a.settingSwitch("fog", &s.Fog, "烟雾背景", false) {
					a.changed()
				}
			})
		})

		group("账号", func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.profile == nil {
				row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
					ui.PrimaryButton("扫码登录").Key("login").OnClick(func() {
						a.showMain()
						a.openLogin()
						// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
						a.win.Invalidate()
					})
				})
				return
			}
			prof := a.profile
			ui.Row().Style(style.Padding(12, 16), style.Gap(12), style.Align(style.Center)).Children(func() {
				a.avatar(prof.AvatarURL, 36, p.press)
				ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
					ui.Text(prof.Nickname).Style(style.FontSize(13.5), style.FontWeight(600))
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("已登录酷狗音乐").Style(style.FontSize(12), style.TextColor(p.muted))
				})
				ui.Button("退出登录").Key("logout").OnClick(func() {
					a.signOut()
				})
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.updates {
			group("更新", func() {
				desc := "每天检查一次是否有新版本"
				if t := lastUpdateCheck(); !t.IsZero() {
					desc += "；上次检查：" + commentTime(t, time.Now())
				}
				row("自动检查更新", desc, func() {
					on := updateChecks()
					if a.settingSwitch("update-checks", &on, "自动检查更新", false) {
						setUpdateChecks(on)
					}
				})
				row("自动下载并安装", "在后台下载新版本，下次打开时生效", func() {
					on := updateDownloads()
					if a.settingSwitch("update-downloads", &on, "自动下载并安装", !updateChecks()) {
						setUpdateDownloads(on)
					}
				})
				row("当前版本 "+mygo.App.Version(), "", func() {
					ui.Button("检查更新").Key("check-updates").OnClick(func() {
						checkForUpdates()
					})
				})
			})
		}
	})
}
