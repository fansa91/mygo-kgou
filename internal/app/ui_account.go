package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"netease-music-mygo/internal/netease"
)

// debugLog writes what signing in did to login.log in the user data
// directory, once per run. A login that answers 登录成功 and leaves the app
// signed out is otherwise invisible: the window has no console to print to.
var (
	debugOnce sync.Once
	debugFile *os.File
	debugMu   sync.Mutex
)

func debugLog(format string, args ...any) {
	debugOnce.Do(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return
		}
		f, err := os.OpenFile(filepath.Join(dir, "login.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err == nil {
			debugFile = f
		}
	})
	if debugFile == nil {
		return
	}
	debugMu.Lock()
	defer debugMu.Unlock()
	fmt.Fprintf(debugFile, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}

// loginState is a login under way, by QR code or by texted code.
type loginState struct {
	open     *ui.Signal[bool]
	gen      int // counts logins, to stop the polls of closed ones
	key      string
	code     *qr.Code
	status   int  // a QR state, or 0 while the code loads
	polling  bool // whether a poll of the code is running
	scanner  string
	avatar   string
	err      string
	finished bool

	// By text message: the number, the code texted to it, and how long
	// until another may be asked for.
	mode      int // 0: a QR code, 1: a phone number and its code
	phone     *ui.Signal[string]
	sms       *ui.Signal[string]
	sending   bool
	countdown int
	trying    bool

	// v is the login's own state as the dialog follows it: the view runs
	// once, so what the dialog holds — the wait, a refusal, the code — is
	// built again when this counts up.
	v *ui.Signal[int]
}

// touchLogin says the login's state changed, for the dialog to build again.
func (a *app) touchLogin() {
	l := &a.login
	if l.v == nil {
		return
	}
	l.v.Set(l.v.Peek() + 1)
}

// These sign in with a code KuGou texts; tests replace them.
var (
	sendLoginCode = netease.SendLoginCode
	loginWithCode = netease.LoginWithCode
)

// refreshAccount reads who is signed in again, for the badge that changed
// with the player's mode rather than with the account.
func (a *app) refreshAccount() {
	if a.profile == nil {
		return
	}
	go func() {
		prof, err := netease.RefreshAccount()
		if err != nil || prof == nil {
			return
		}
		a.post(func() { a.profile = prof })
	}()
}

// refreshAccountSoon asks again a few seconds later, for what the services
// turned away while the app was starting: the account service answers HTTP 403
// to the burst of requests the first moments are, and the picture is worth one
// more try once that has passed.
func (a *app) refreshAccountSoon() {
	go func() {
		time.Sleep(6 * time.Second)
		prof, err := netease.RefreshAccount()
		if err != nil || prof == nil {
			return
		}
		a.post(func() {
			if a.profile == nil || a.profile.UserID != prof.UserID {
				return
			}
			debugLog("account again %+v", prof)
			a.profile = prof
		})
	}()
}

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	// The mode decides how every request is signed, so it is set before the
	// session is restored and before anything is asked of KuGou.
	netease.SetConcept(a.settings.Concept)
	// What the day's searches are, for the search field's empty popup,
	// asked for once and kept for the session.
	a.loadHotWords()
	go func() {
		var prof *netease.Profile
		if netease.RestoreSession() {
			// The subscriptions may have been bought or lapsed since the
			// login, and the badge is worthless if it is stale.
			p, err := netease.RefreshAccount()
			switch {
			case err == nil && p == nil:
				netease.ClearSession() // expired
			case err == nil:
				prof = p
			}
		}
		a.post(func() {
			a.signedIn(prof)
		})
	}()
	// A phone's music folder is read by a permission the system keeps only
	// for a while, which is taken back here before the page lists its songs.
	a.reopenLocalFolder()
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *netease.Profile) {
	debugLog("signedIn %+v", prof)
	a.profile = prof
	// If there is a profile, sync the 概念版 flag with the actual account
	// type so the UI button reflects whether this account is a 概念版 account,
	// without requiring the user to manually toggle the switch every time.
	if prof != nil {
		a.settings.Concept = prof.Lite
		if err := a.settings.save(); err != nil {
			debugLog("failed to save concept setting: %v", err)
		}
	}
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.mine, a.saved, a.recPlaylists, a.liked = nil, nil, nil, nil
	a.likedPrograms, a.askedPrograms = nil, nil
	// The cloud belongs to the account that just came or went: its page is
	// read again, or emptied.
	a.cloudTracks, a.cloudTotal, a.cloudErr = nil, 0, ""
	a.cloudFilter.Set("")
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.plErr = map[int64]string{}
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.loadLiked(prof.UserID)
	a.loadMine(prof.UserID)
	// The picture and the badge are all the account service has, and it
	// refuses a burst: ask again once starting up is over.
	if prof.AvatarURL == "" || prof.Label == "" {
		a.refreshAccountSoon()
	}
}

func (a *app) openLogin() {
	// What was typed for a code is kept, as switching away and back is
	// no reason to ask for it again.
	phone, sms := a.login.phone, a.login.sms
	if phone == nil {
		phone, sms = ui.NewSignal(""), ui.NewSignal("")
	}
	// The dialog the view holds is opened, not replaced: the 1.0 view runs
	// once, and a signal it does not follow shows nothing.
	if a.login.open == nil {
		a.login.open = ui.NewSignal(false)
	}
	a.login.gen++
	a.login.phone, a.login.sms = phone, sms
	a.login.open.Set(true)
	gen := a.login.gen
	debugLog("open, gen %d, mode %d", gen, a.login.mode)
	go func() {
		key, err := netease.QRKey()
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(netease.LoginURL(key), qr.M)
		}
		a.post(func() {
			if gen != a.login.gen {
				return
			}
			if err != nil {
				a.login.err = "无法获取二维码，请检查网络"
				a.touchLogin()
				return
			}
			a.login.key, a.login.code, a.login.status = key, code, netease.QRWaiting
			a.touchLogin()
			a.pollLogin(gen, key)
		})
	}()
}

// pollLogin asks every two seconds whether the code was scanned, until the
// login ends or the dialog closes.
func (a *app) pollLogin(gen int, key string) {
	a.login.polling = true
	go func() {
		defer a.post(func() {
			if gen == a.login.gen {
				a.login.polling = false
			}
		})
		for {
			time.Sleep(2 * time.Second)
			code, msg, name, avatar, err := netease.QRCheck(key)
			debugLog("poll: code=%d msg=%q err=%v", code, msg, err)
			var prof *netease.Profile
			if code == netease.QRConfirmed {
				netease.SaveSession()
				prof, _ = netease.Account()
				debugLog("qr confirmed: prof=%+v", prof)
			}
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if gen != l.gen || !l.open.Peek() {
					debugLog("poll dropped: gen %d, now %d, open=%v", gen, l.gen, l.open)
					done <- true
					return
				}
				switch {
				case err != nil:
					// Try again: the network may come back.
				case code == netease.QRConfirmed:
					l.status, l.finished = code, true
					a.signedIn(prof)
					if prof != nil {
						a.pickUp(prof.UserID)
					}
					a.closeLoginSoon(gen)
				case code == netease.QRExpired || code == netease.QRWaiting || code == netease.QRScanned:
					l.status = code
					if name != "" {
						l.scanner, l.avatar = name, avatar
					}
				default:
					l.err = msg
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				a.touchLogin()
				done <- l.status == netease.QRExpired || l.finished || l.err != "" || l.mode != 0
			})
			if <-done {
				return
			}
		}
	}()
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open.Set(false)
			}
		})
	}()
}

func (a *app) signOut() {
	a.login.gen++
	a.signedIn(nil)
	go netease.Logout()
}

// loginDialog shows the QR code to scan with the KuGou app on a phone, or
// the number and the code KuGou texts to it.
func (a *app) loginDialog() {
	p := a.pal
	l := &a.login
	if l.open == nil {
		l.open = ui.NewSignal(false)
	}
	if l.phone == nil {
		l.phone = ui.NewSignal("")
	}
	if l.sms == nil {
		l.sms = ui.NewSignal("")
	}
	if l.v == nil {
		l.v = ui.NewSignal(0)
	}
	ui.DialogBase(l.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Style(style.Width(dialogWidth(340)), style.Padding(28, 28, 26, 28), style.Radius(22), style.Gap(6),
			style.Align(style.Center), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.4)}),
			style.Enter(style.Scale(0.94)), style.Exit(style.Scale(0.96)),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}),
		).Key("login")
		// The dialog is made once, as the view runs once: what it holds —
		// the wait, a refusal, the code — is built again as the login says
		// its state has changed.
		ui.DynamicOn(func() int { return l.v.Get() }, func(int) { a.loginBody() })
	})
}

// loginBody is what the login dialog holds: the code to scan, or the number
// and the code KuGou texts to it.
func (a *app) loginBody() {
	p := a.pal
	l := &a.login
	title, sub := "扫码登录", "打开酷狗音乐 App，扫一扫登录"
	if netease.Concept() {
		// The mode decides whose token the login hands back, and only
		// that token may play what the 概念版 sells, so the dialog says
		// which one it is asking for.
		title, sub = "概念版登录", "以酷狗概念版的身份登录，会员歌曲可听标准音质"
	}
	if l.mode == 1 {
		sub = "用手机号接收验证码登录"
	}
	switch {
	case l.finished:
		title, sub = "登录成功", "欢迎回来，"+a.profileName()
	case l.err != "":
		sub = l.err
	case l.mode == 0 && l.status == netease.QRScanned:
		title, sub = "扫描成功", "请在手机上确认登录"
	case l.mode == 0 && l.status == netease.QRExpired:
		sub = "二维码已失效"
	}
	ui.Text(title).Style(style.FontSize(20), style.FontWeight(700))
	// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(sub).Style(style.FontSize(13), style.TextColor(p.muted), style.TextAlign(style.Center), style.LineHeight(1.4), style.Margin(0, 0, 12, 0))

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !l.finished {
		ui.Row().Style(style.Gap(4), style.Margin(0, 0, 12, 0)).Children(func() {
			a.loginTab(0, "扫码登录")
			a.loginTab(1, "手机号登录")
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if l.mode == 1 && !l.finished {
		a.phoneLoginBox()
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("登录后，我喜欢与歌单会同步到你的酷狗账号").Style(style.FontSize(11.5), style.TextColor(p.faint), style.Margin(14, 0, 0, 0))
		return
	}

	// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(16), style.Background(style.RGB(255, 255, 255)), style.BorderWidth(1), style.BorderColor(p.hairline)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if l.code != nil {
			code := l.code
			opacity := float32(1)
			if l.status == netease.QRScanned || l.status == netease.QRExpired || l.finished || l.err != "" {
				opacity = 0.12
			}
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(opacity)).
				Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
		} else if l.err == "" {
			// On white whatever the appearance, as the code is.
			s := shimmer{base: style.RGBA(0, 0, 0, 0.08), sheen: style.RGBA(0, 0, 0, 0.03)}.in()
			qrSkeleton(s, 14).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
		}
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case l.finished || l.status == netease.QRScanned:
				if bmp := bitmap(a.art.get(netease.Sized(l.avatar, 160), false)); bmp != nil {
					pic := ui.Box().Style(style.Width(72), style.Height(72)).Style(style.Radius(36), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -4, Color: style.RGBA(0, 0, 0, 0.3)}))
					in := artIn(pic, bmp)
					pic.Children(func() { artImage(bmp, 36, in) })
				}
				if l.scanner != "" {
					ui.Text(l.scanner).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Hex("#1d1d1f")))
				}
			case l.status == netease.QRExpired || l.err != "":
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconRepeat, "刷新二维码", p.accent, p.onAccent).OnClick(func() {
					a.openLogin()
				})
			}
		})
	})
	// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("登录后，每日推荐与歌单将根据你的口味生成").Style(style.FontSize(11.5), style.TextColor(p.faint), style.Margin(16, 0, 0, 0))
}

// loginTab switches the dialog between the QR code and the phone number.
func (a *app) loginTab(mode int, label string) {
	p := a.pal
	l := &a.login
	bg, fg := p.hover.Over(p.bg), p.text
	if l.mode == mode {
		bg, fg = p.accent, p.onAccent
	}
	pillButton(nil, label, bg, fg).OnClick(func() {
		if l.mode == mode {
			return
		}
		l.mode, l.err = mode, ""
		if mode == 0 {
			// The poll stops while the phone form shows, so going back to
			// the code starts one again, with a code that is fresh.
			if !l.polling {
				a.openLogin()
			}
		} else {
			l.polling = false
		}
		a.touchLogin()
	})
}

// phoneLoginBox is the number, the code, and the way to ask for one.
func (a *app) phoneLoginBox() {
	p := a.pal
	l := &a.login
	ui.TextInput(l.phone).Placeholder("手机号").Key("phone").Label("手机号").Style(style.FontSize(14)).AutoFocus()
	// The buttons under them are made enabled or not from what is typed, so
	// the dialog follows both fields. A watch runs once as it is made, at
	// the value it finds, and only what comes after that is a change: a
	// build for that first call would make the next one, for ever.
	watched := func() func(string, string) {
		first := true
		return func(string, string) {
			if first {
				first = false
				return
			}
			a.touchLogin()
		}
	}
	ui.Watch(l.phone.Get, watched())
	ui.Watch(l.sms.Get, watched())
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.TextInput(l.sms).Placeholder("验证码").OnSubmit(func() {
			a.submitCode()
		}).Key("sms").Label("验证码").Style(style.FontSize(14))
		label := "获取验证码"
		switch {
		case l.sending:
			label = "发送中…"
		case l.countdown > 0:
			label = strconv.Itoa(l.countdown) + " 秒后重发"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		b := pillButton(nil, label, p.hover.Over(p.bg), p.text)
		if l.sending || l.countdown > 0 || !phoneOK(strings.TrimSpace(l.phone.Peek())) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Disabled(true).Style(ui.LiveOpacity(0.5))
		}
		b.OnClick(func() {
			a.sendCode()
		})
	})
	ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(6, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, "取消", p.hover.Over(p.bg), p.text).OnClick(func() {
			l.open.Set(false)
		})
		label := "验证码登录"
		if l.trying {
			label = "正在登录…"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		ok := pillButton(nil, label, p.accent, p.onAccent)
		if l.trying || len(strings.TrimSpace(l.sms.Peek())) < 4 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			ok.Disabled(true).Style(ui.LiveOpacity(0.5))
		}
		ok.OnClick(func() {
			a.submitCode()
		})
	})
}

// sendCode asks KuGou to text a code to the number the dialog holds.
func (a *app) sendCode() {
	l := &a.login
	phone := strings.TrimSpace(l.phone.Peek())
	if !phoneOK(phone) {
		l.err = "请输入 11 位手机号"
		a.touchLogin()
		return
	}
	l.err, l.sending = "", true
	a.touchLogin()
	gen := l.gen
	debugLog("asking for a code for %s", phone)
	go func() {
		err := sendLoginCode(phone)
		a.post(func() { a.codeSent(gen, err) })
	}()
}

// codeSent takes KuGou's answer to the request for a code.
func (a *app) codeSent(gen int, err error) {
	l := &a.login
	debugLog("code asked: err=%v (gen %d, now %d)", err, gen, l.gen)
	if gen != l.gen {
		return
	}
	l.sending = false
	if err != nil {
		l.err = loginError(err)
		a.touchLogin()
		return
	}
	l.countdown = 60
	a.touchLogin()
	a.countDown(gen)
}

// submitCode trades the number and the code for a session.
func (a *app) submitCode() {
	l := &a.login
	phone, sms := strings.TrimSpace(l.phone.Peek()), strings.TrimSpace(l.sms.Peek())
	if !phoneOK(phone) || len(sms) < 4 || l.trying {
		return
	}
	l.err, l.trying = "", true
	a.touchLogin()
	gen := l.gen
	debugLog("submitting %s with a %d digit code (gen %d)", phone, len(sms), gen)
	go func() {
		prof, err := loginWithCode(phone, sms)
		a.post(func() { a.codeTried(gen, prof, err) })
	}()
}

// codeTried takes KuGou's answer to the number and the code.
func (a *app) codeTried(gen int, prof *netease.Profile, err error) {
	l := &a.login
	debugLog("answer: prof=%+v err=%v (gen %d, now %d)", prof, err, gen, l.gen)
	if gen != l.gen {
		return
	}
	l.trying = false
	if err != nil {
		l.err = loginError(err)
		a.touchLogin()
		return
	}
	l.finished = true
	a.touchLogin()
	a.signedIn(prof)
	if prof != nil {
		a.pickUp(prof.UserID)
	}
	a.closeLoginSoon(gen)
}

// countDown ticks the wait before another code may be asked for.
func (a *app) countDown(gen int) {
	go func() {
		for {
			time.Sleep(time.Second)
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if gen != l.gen || !l.open.Peek() {
					done <- true
					return
				}
				if l.countdown > 0 {
					l.countdown--
					a.touchLogin()
				}
				done <- l.countdown == 0
			})
			if <-done {
				return
			}
		}
	}()
}

// loginError says why a login failed, in words the listener knows.
func loginError(err error) string {
	msg := err.Error()
	msg = strings.TrimPrefix(msg, "kugou: ")
	switch {
	case msg == "":
		return "登录失败，请稍后再试"
	case strings.Contains(msg, "验证码"), strings.Contains(msg, "code"),
		strings.Contains(msg, "账号"), strings.Contains(msg, "手机"):
		return msg
	}
	return "登录失败：" + msg
}

func phoneOK(s string) bool {
	if len(s) != 11 || s[0] != '1' {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := style.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow() {
	p := a.pal
	open := a.accountOpen.Get() && a.profile != nil
	b := ui.ButtonBase().Key("account").Style(
		style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10), style.Align(style.Center), style.Justify(style.Start),
		style.Background(func() style.Color {
			if open {
				return p.hover
			}
			return style.Transparent
		}),
		style.Hover(style.Background(p.hover)),
	).FocusRing(false)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.profile == nil {
		a.accountOpen.Set(false)
		b.Label("登录").Children(func() {
			// TODO(mygo 1.0): .Background(p.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(26), style.Height(26)).Style(style.Radius(13), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconUser).Style(style.Width(14), style.Height(14)).Style(style.TextColor(p.muted))
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("登录酷狗音乐").Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.muted))
		})
		b.OnClick(func() {
			a.openLogin()
		})
		return
	}
	prof := a.profile
	b.Label(prof.Nickname).Expanded(open).Children(func() {
		a.avatar(prof.AvatarURL, 26, p.press)
		ui.Text(prof.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		// What the account holds, beside its name: a subscription is worth
		// seeing without opening the listener's page.
		if prof.Label != "" {
			vipTag(p.accent, prof.Label)
		}
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.faint))
	})
	b.OnClick(func() {
		a.accountOpen.Set(!a.accountOpen.Peek())
	})
	a.accountMenu(b)
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the listener's own page and the settings, then
// signing out.
func (a *app) accountMenu(row ui.Element) {
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(row, a.accountOpen, func(panel ui.Element) {
		panel.Style(style.Margin(0, 0, 6, 0), style.Padding(5), style.Gap(1), style.Radius(12),
			style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
			style.Origin(0.5, 1),
			style.Enter(style.Scale(0.96), style.Y(4)), style.Exit(style.Scale(0.98)),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy})).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户")
		if w := row.Bounds().W; w > 0 {
			panel.Style(style.Width(w))
		}
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		a.menuItem(iconUser, "我的主页", "").AutoFocus().OnClick(func() {
			a.accountOpen.Set(false)
			a.open(route{page: pageUser, id: a.profile.UserID})
		})
		a.menuItem(iconSettings, "设置…", shortcut).OnClick(func() {
			a.accountOpen.Set(false)
			a.openSettings()
		})
		// TODO(mygo 1.0): .Background(pop.edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
		a.menuItem(iconSignOut, "退出登录", "").OnClick(func() {
			a.accountOpen.Set(false)
			a.signOut()
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start})

}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(
		style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Radius(7), style.Align(style.Center), style.Justify(style.Start),
		style.Hover(style.Background(p.press)),
		style.FocusVisible(style.Background(p.press)),
	).FocusRing(false)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(style.Width(15), style.Height(15)).Style(style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(13), style.Grow(1))
		if shortcut != "" {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(shortcut).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(title string, lists []netease.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	ui.Row().Key(title).Style(style.Align(style.Center), style.Margin(18, 4, 6, 6)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(style.Grow(1), style.Height(26), style.Padding(0, 4, 0, 4), style.Gap(6), style.Radius(6), style.Align(style.Center), style.Justify(style.Start)).Role(ui.RoleDisclosure).Label(title)
		// TODO(mygo 1.0): this handler changes *collapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			*collapsed = !*collapsed
			// The list is made again with the rows, and the button with
			// it: the keyboard stays on it, for Enter to open them again.
			a.navFocus = title
			a.touchNav()
		})
		b.Expanded(!*collapsed)
		b.Style(style.Hover(style.Background(p.hover)))
		if a.navFocus == title {
			a.navFocus = ""
			b.Focus()
		}
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.faint), style.Grow(1))
			arrow := iconDown
			if *collapsed {
				arrow = iconForward
			}
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(arrow).Style(style.Width(12), style.Height(12)).Style(style.TextColor(p.faint))
		})
		if mine {
			iconButton(iconPlus, 13, p.faint, "新建歌单").Style(style.Width(26), style.Height(26)).Style(style.Radius(6)).OnClick(func() {
				a.newPlaylist(nil)
			})
		}
	})
	if *collapsed {
		return
	}
	for i := range lists {
		pl := &lists[i]
		selected := a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlaying
		b := ui.ButtonBase().Key(pl.ID).Style(style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Justify(style.Start), style.Hover(style.Background(p.hover))).FocusRing(false).Label(pl.Name)
		if selected {
			b.Style(style.Background(p.press))
		}
		b.Children(func() {
			a.cover(pl.Cover(), 80, 22, 5)
			ui.Text(pl.Name).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		switch {
		case mine && pl.SpecialType != 5:
			b.ContextMenu(func(m *ui.Menu) {
				m.Item("重命名…").OnClick(func() {
					a.startRename(pl)
				})
				m.Separator()
				m.Item("上移").OnClick(func() {
					a.movePlaylistOrder(pl.ID, true)
				})
				m.Item("下移").OnClick(func() {
					a.movePlaylistOrder(pl.ID, false)
				})
				m.Separator()
				m.Item("更换封面…").OnClick(func() {
					a.changeCover(pl.ID)
				})
				m.Separator()
				m.Item("删除歌单…").OnClick(func() {
					a.confirmDelete(pl)
				})
			})
		case !mine:
			b.ContextMenu(func(m *ui.Menu) {
				m.Item("取消收藏").OnClick(func() {
					a.toggleSaved(*pl)
				})
			})
		}
		b.OnClick(func() {
			a.open(route{page: pagePlaylist, id: pl.ID})
		})
	}
}
