package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The scenes KuGou's radio is built from: each a stream of songs picked for
// a place rather than for the listener, played by a radio that never ends.
// They are offered under the FM, which is the other radio the app has.

// scenes is what the page asks for; tests replace it.
var scenes = netease.Scenes

// loadScenes reads the scenes once, the first time the FM shows.
func (a *app) loadScenes() {
	if a.scenesLoading || len(a.scenes) > 0 {
		return
	}
	a.scenesLoading, a.scenesErr = true, ""
	go func() {
		list, err := scenes()
		a.post(func() {
			a.scenesLoading = false
			if err != nil {
				a.scenesErr = "场景电台暂时无法读取"
				return
			}
			a.scenes = list
		})
	}()
}

// sceneCards draws the scenes as cards of their own pictures, the one play
// saying so.
func (a *app) sceneCards() {
	p := a.pal
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.scenes) == 0 {
		switch {
		case a.scenesErr != "":
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.scenesErr).Style(style.FontSize(13), style.TextColor(p.muted))
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconReload, "重试", p.hover.Over(p.bg), p.text).OnClick(func() {
					a.loadScenes()
				})
			})
		case a.scenesLoading:
			// TODO(mygo 1.0): .Columns(min(4, max(2, a.columns(190)))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(min(4, max(2, a.columns(190))), style.Fr(1))), style.Gap(16)).Children(func() {
				for i := 0; i < 4; i++ {
					// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key(i).Style(style.Height(124), style.Radius(14), style.Background(p.hover))
				}
			})
		}
		return
	}
	// TODO(mygo 1.0): .Columns(min(4, max(2, a.columns(190)))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Columns(style.Repeat(min(4, max(2, a.columns(190))), style.Fr(1))), style.Gap(16)).Children(func() {
		for i := range a.scenes {
			// TODO(mygo 1.0): sceneCard no longer takes a context: give the key to the element it makes with .Key
			a.sceneCard(&a.scenes[i])
		}
	})
}

// sceneCard is one scene: its picture, its name and what it holds.
func (a *app) sceneCard(s *netease.Scene) {
	on := a.pl.Radio() == sceneRadio(s.ID)
	starting := a.radioStarting == sceneRadio(s.ID)
	card := ui.ButtonBase().Style(style.Height(124), style.Radius(14)).FocusRing(false).Label(s.Title)
	pose := style.Transform{}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if card.Hovered() {
		pose = style.Transform{Scale: 1.015}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	card.AnimatePose(pose, ui.Snappy)
	card.Children(func() {
		// TODO(mygo 1.0): .Background(a.pal.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(14), style.Background(a.pal.hover)).Children(func() {
			a.coverFill(s.BG, 400, 14)
		})
		// Dark enough at the foot for the words over it, whatever the
		// picture is.
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(14), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0.05), At: 0},
			{Color: style.RGBA(0, 0, 0, 0.55), At: 1},
		}}))
		ui.Column().Style(style.Position(style.Absolute), style.Left(14), style.Right(14), style.Bottom(12), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				ui.Text(s.Title).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(white), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case on:
					ui.Box().Style(style.Padding(1, 6), style.Radius(999), style.Background(white.Alpha(0.22))).Children(func() {
						ui.Text("正在播放").Style(style.FontSize(10), style.FontWeight(600), style.TextColor(white))
					})
				case starting:
					ui.Box().Style(style.Padding(1, 6), style.Radius(999), style.Background(white.Alpha(0.16))).Children(func() {
						ui.Text("正在准备").Style(style.FontSize(10), style.FontWeight(600), style.TextColor(white))
					})
				}
			})
			line := s.Label
			if line == "" {
				line = s.Popup
			}
			if s.Songs > 0 {
				line = fmt.Sprintf("%s · %s 首", line, count(int(s.Songs)))
			}
			ui.Text(line).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.75)), style.SingleLine(true))
		})
	})
	card.OnClick(func() {
		a.playScene(*s)
	})
}
