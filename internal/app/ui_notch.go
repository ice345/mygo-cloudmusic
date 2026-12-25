package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// notch is the quick player around the camera housing at the top of the
// screen: black like the housing, it grows out of it as music plays (the
// cover on the left, the music's levels on the right) and opens into the
// player under the pointer. On a display without a notch it hangs from the
// top of the screen all the same.
type notch struct {
	a   *app
	win *mygo.Window

	w0, h0     float32 // the housing's size
	real       bool    // the display has one: else the notch hides until wanted
	winW, winH float32
	screenX    float32 // the window's left on the screen
	screenY    float32

	open       bool // the pointer is over it: it shows the player
	hello      bool // it shows itself, turned off, with a way to keep it
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // clicks pass through to what is under the window
	neighbor   string // another app drawing at the notch, which this one makes way for
	under      bool   // the pointer is over the lyrics, which fade and pass clicks
	watched    bool   // the pointer's moves poll
	unwatch    func() // stops them polling, nil while they don't
	active     bool   // the app is active, when they go unseen over the menu bar
	polling    bool   // a poll is due

	bars  barState
	scrub scrubState
}

const (
	notchOpenW  = 468
	notchIdleW  = 330
	notchHelloW = 340
)

func newNotch(a *app) *notch {
	n := &notch{a: a}
	n.neighbor = notchNeighbor()
	n.measure()
	n.winW, n.winH = notchOpenW+60, 240
	n.place()
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         mygo.App.Name() + "迷你播放器",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		X:             int(n.screenX),
		Y:             int(n.screenY),
		Width:         int(n.winW),
		Height:        int(n.winH),
		Content:       ui.View(n.view),
	})
	// Escape and the like close a panel: this one stays, until the app quits.
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.win.SetIgnoreMouseEvents(true)
	n.passing = true
	if a.settings.Notch {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	}
	mygo.Screen.OnDisplaysChanged(func() {
		n.measure()
		n.place()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	})
	// The pointer's moves wake the notch: it polls only while one may
	// soon open or close it, and costs nothing at rest.
	n.active = true
	mygo.App.OnDidBecomeActive(func() { n.active = true; n.lookAround(); n.poll() })
	mygo.App.OnDidResignActive(func() { n.active = false })
	watchApps(n.lookAround)
	n.watch()
	n.poll()
	return n
}

// lookAround sees whether another app is drawing at the notch. When that
// changes, this one closes, lets clicks through, and comes back only once
// the other has quit.
func (n *notch) lookAround() {
	name := notchNeighbor()
	if name == n.neighbor {
		return
	}
	n.neighbor = name
	n.open = false
	n.passing = true
	if n.win != nil {
		n.win.SetIgnoreMouseEvents(true)
		n.win.Invalidate()
	}
	if n.a.settingsWin != nil {
		n.a.settingsWin.Invalidate()
	}
	n.watch()
	n.poll()
}

// watch follows the pointer's moves while the notch shows, turned on or
// greeting, and no other app is drawing there. Otherwise it lets them be:
// each, anywhere on the screen, would wake the app for nothing.
func (n *notch) watch() {
	// No window, as in tests: there is no pointer to follow.
	on := n.win != nil && (n.a.settings.Notch || n.hello) && n.neighbor == ""
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

// measure finds the housing of the display that has one.
func (n *notch) measure() {
	n.w0, n.h0, n.real = 200, 32, false
	if w, h, ok := notchSize(); ok {
		n.w0, n.h0, n.real = float32(w), float32(h), true
	} else if h := menuBarHeight(); h > 0 {
		// A notch of its own, as high as the menu bar it hangs over.
		n.h0 = float32(h)
	}
	if n.win != nil {
		n.win.Invalidate()
	}
}

// place centers the window at the top of the notch's display, where the
// pointer finds it.
func (n *notch) place() {
	if left, top, w, ok := notchPlace(); ok {
		n.screenX, n.screenY = float32(left)+(float32(w)-n.winW)/2, float32(top)
		return
	}
	d := mygo.Screen.PrimaryDisplay()
	n.screenX = float32(d.Bounds.X) + (float32(d.Bounds.Width)-n.winW)/2
	n.screenY = float32(d.Bounds.Y)
}

// setEnabled shows the notch player, or hides it for good, as the
// settings say.
func (n *notch) setEnabled(on bool) {
	if n.win == nil {
		return // as in tests
	}
	if on == n.win.IsVisible() {
		n.win.Invalidate()
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.win.Hide()
	n.watch()
}

// greet shows the notch once, as the first song plays, to a listener who
// never turned it on: it grows out of the housing, or the top of a screen
// without one, with the song and a way to keep it, and goes back in.
func (n *notch) greet() {
	s := &n.a.settings
	if !notchGreets || s.Notch || s.NotchGreeted {
		return
	}
	// Another app has the notch. The greeting waits for a launch without
	// it, and is not marked as done.
	if notchNeighbor() != "" {
		return
	}
	s.NotchGreeted = true
	s.save()
	n.hello = true
	if n.win == nil {
		return // as in tests
	}
	n.win.ShowInactive()
	pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon ends the greeting after d, unless the pointer is on it then.
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye ends the greeting: the notch goes back into the housing and, still
// turned off, hides there.
func (n *notch) bye() {
	n.hello = false
	n.win.Invalidate()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	n.win.SetIgnoreMouseEvents(true)
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.a.settings.Notch {
				n.win.Hide()
				n.watch()
			}
		})
	})
}

// keep turns the notch player on, from its greeting.
func (n *notch) keep() {
	n.hello = false
	n.a.settings.Notch = true
	n.a.settings.save()
	n.setEnabled(true)
}

// target returns the size the shape goes to.
func (n *notch) target() (w, h float32) {
	tr := n.a.current()
	s := n.a.settings
	switch {
	case n.neighbor != "":
		return 0, 0
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		return notchOpenW, n.h0 + 178
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// Over a menu bar without a notch, it would hide the menus and
		// icons there: nothing shows until the pointer asks for it.
		return 0, 0
	case tr != nil && s.NotchActivity && s.Notch:
		// Wings just wide enough for the cover and the levels, so they
		// hide no more of the menu bar than they must. Lyrics, if on,
		// grow the shell down, not out into the menu bar.
		return n.w0 + 2*max(0, n.h0-12) + 20, n.h0 + n.strip()
	default:
		return n.w0, n.h0 + n.strip()
	}
}

// stripSize is how far the lyrics hang under the housing while there is a
// line to show: nothing while the card is open, while another app has the
// notch, or with them turned off.
func (n *notch) stripSize() float32 {
	if n.neighbor != "" || n.open || !n.a.settings.Notch {
		return 0
	}
	switch n.a.settings.NotchLyrics {
	case 1, 2, 3:
		return []float32{0, 28, 50, 72}[n.a.settings.NotchLyrics]
	}
	return 0
}

// strip is how far the lyrics hang under the housing now: stripSize, but
// nothing when there is no line to show, in the intro and the outro too.
func (n *notch) strip() float32 {
	size := n.stripSize()
	if size == 0 {
		return 0
	}
	lines, _ := n.a.pl.Lyrics()
	if n.a.current() == nil || len(lines) == 0 {
		return 0
	}
	pos := n.a.pl.Position()
	cur := lyrics.Index(lines, pos)
	if cur < 0 || pos >= lines[len(lines)-1].End {
		return 0
	}
	return size
}

// stripTurn returns how long after pos the lyrics under the notch next
// come in or go: as the first line starts, and as the last one ends. ok is
// false when neither is still to come.
func stripTurn(lines []lyrics.Line, pos time.Duration) (d time.Duration, ok bool) {
	switch {
	case len(lines) == 0:
		return 0, false
	case pos < lines[0].At:
		return lines[0].At - pos, true
	case pos < lines[len(lines)-1].End:
		return lines[len(lines)-1].End - pos, true
	}
	return 0, false
}

// cursorPoint is where the pointer is on the screen.
var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// notchNeighbor finds another app drawing at the notch; tests swap it.
var notchNeighbor = otherNotchApp

// notchGreets says the notch greets the first song: only on macOS, the one
// system it shows on. Tests turn it on everywhere.
var notchGreets = runtime.GOOS == "darwin"

// poll follows the pointer, which the window cannot always see: it lets
// clicks through where it draws nothing, and opens while over it.
func (n *notch) poll() {
	if n.neighbor != "" {
		n.passing = true
		n.under = false
		if n.win != nil {
			n.win.SetIgnoreMouseEvents(true)
		}
		return
	}
	if !n.a.settings.Notch && !n.hello {
		return
	}
	pt := cursorPoint()
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	// The pointer is on the notch over the shape it has now, and a little
	// past its edge: the housing and the wings, the open card, or the
	// greeting. The lyrics are the exception. They hang below the housing,
	// and a rest there must not open the player over the window, so while
	// they show only the housing counts, and its reach stops at its edge,
	// where they begin.
	shell := n.screenY + n.h0
	drop := n.strip()
	bottom := n.screenY + h + slack
	if drop > 0 {
		bottom = shell
	}
	inside := px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= bottom
	hx := n.screenX + (n.winW-n.w0)/2
	under := drop > 0 && px >= hx-slack && px <= hx+n.w0+slack && py > shell && py <= shell+drop+slack
	if under != n.under {
		n.under = under
		if n.win != nil {
			n.win.Invalidate()
		}
	}
	if !n.real && !n.a.settings.NotchVirtual && !n.open && !n.hello {
		// Without a notch, the pointer pressed against the top edge of
		// the screen, about its middle, opens it.
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py <= n.screenY+1
	}
	now := time.Now()
	changed := false
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// A pointer passing by to the menu bar does not open it: one that
		// rests there does. While it greets it stays as it is, the pointer
		// on its button.
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= 300*time.Millisecond {
			n.open, changed = true, true
		}
	} else if n.open && now.Sub(n.lastInside) > 300*time.Millisecond {
		n.open, changed = false, true
	}
	pass := !inside
	if n.win == nil {
		n.passing = pass
		return // as in tests
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	if changed {
		n.win.Invalidate()
	}
	n.pollAgain(inside)
}

// pollAgain polls again soon while the pointer is over the notch or it is
// open, for the times it rests and leaves; and, more slowly, while the app
// is active, when the pointer's moves outside its windows go unseen, or
// when they are never seen. Otherwise the next move polls.
func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open:
		d = 33 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape returns the outline of the housing grown to w×h: straight sides
// that flare into the top edge, and a rounded foot.
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // a quarter circle's control points
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

func (n *notch) view(c *ui.Context) {
	a := n.a
	tr := a.current()
	c.Root().Background(ui.Transparent)

	tw, th := n.target()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.28}}
	if !n.open {
		spring.Spring.Bounce = 0.12
	}
	stage := ui.Box(c).Fill()
	// A spring overshoots: never below nothing.
	w := max(0, stage.AnimateTo("w", tw, spring))
	h := max(0, stage.AnimateTo("h", th, spring))
	opened := float32(0)
	if n.open {
		opened = 1
	}
	open := stage.AnimateTo("open", opened, spring)
	hello := stage.AnimateTo("hello", b2f(n.hello), spring)
	foot := 10 + 18*open
	flare := 6 + 8*open
	cx := n.winW / 2

	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		if w < 1 || h < 1 {
			return
		}
		path := shape(r.X+cx, w, h, flare, foot)
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, ui.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(path, ui.RGB(0, 0, 0))
	})
	stage.Children(func() {
		body := ui.Box(c).Absolute().Top(0).Left(cx-w/2).Size(w, h).Radius(0, 0, foot, foot).Clip().TextColor(white)
		body.Children(func() {
			if tr == nil {
				n.idle(c, open, (w-notchIdleW)/2)
				return
			}
			if a.settings.NotchActivity || !a.settings.Notch {
				n.compact(c, tr, 1-open)
			}
			n.lyricStrip(c, w, 1-open)
			n.helloRow(c, hello*(1-open), (w-notchHelloW)/2)
			if open > 0.02 {
				n.expanded(c, tr, open, (w-notchOpenW)/2)
			}
		})
	})
	a.syncWindows()
}

// compact shows the cover on the housing's left and the levels on its right.
func (n *notch) compact(c *ui.Context, tr *music.Track, shown float32) {
	if shown < 0.02 {
		return
	}
	art := n.a.art.get(coverOf(tr, 96), false)
	s := n.h0 - 12
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(n.h0).PaddingX(7).AlignItems(ui.Center).Opacity(shown).Children(func() {
		cov := ui.Box(c).Size(s, s).Radius(s * 0.28).Center()
		in := artIn(cov, bitmap(art))
		if in < 1 {
			cov.Background(white.Alpha(0.12))
		}
		cov.Children(func() {
			noteIfBare(c, tr, s*1.6)
			artImage(c, bitmap(art), s*0.28, in)
		})
		ui.Spacer(c)
		n.levels(c, tr, 16, s*0.7, 4)
	})
}

// levels draws the music's levels in the cover's color.
func (n *notch) levels(c *ui.Context, tr *music.Track, w, h float32, count int) {
	a := n.a
	color := ui.RGB(255, 255, 255)
	if art := a.art.get(coverOf(tr, 96), false); art != nil && !art.failed {
		color = art.tint.Mix(white, 0.35)
	}
	ui.Box(c).Size(w, h).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawBars(p, r, &n.bars, count, color, 2.5)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.After(barFrame)
		}
	})
}

func (n *notch) expanded(c *ui.Context, tr *music.Track, open, left float32) {
	a := n.a
	pl := a.pl
	art := a.art.get(coverOf(tr, 200), false)
	a.tickTimes(c)
	col := ui.Column(c).Absolute().Top(n.h0+6).Left(left).Width(notchOpenW).Padding(8, 22, 16, 22).Gap(12).Opacity(max(0, open*1.4-0.4))
	col.Translate(0, (1-open)*-10)
	col.Children(func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			cov := ui.ButtonBase(c.Key("cover")).Size(60, 60).Radius(12).Center().FocusRing(false).Label("打开正在播放")
			lift := ui.Pose{}
			if cov.Hovered() {
				lift.Scale = 1.05
			}
			cov.AnimatePose(lift, ui.Snappy)
			in := artIn(cov, bitmap(art))
			if in < 1 {
				cov.Background(white.Alpha(0.12))
			}
			cov.Children(func() {
				noteIfBare(c, tr, 60)
				artImage(c, bitmap(art), 12, in)
			})
			if cov.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.win.Invalidate()
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tr.Name).FontSize(15).FontWeight(700).SingleLine()
				if pl.Loading() {
					ui.Text(c, "正在缓冲…").FontSize(12.5).TextColor(white.Alpha(0.55)).SingleLine()
				} else {
					a.artistLinks(c, *tr, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
				}
			})
			a.likeButton(c.Key("like"), *tr, 17, white.Alpha(0.6))
			n.levels(c, tr, 26, 22, 5)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(30)
			a.scrubber(c.Key("notch-scrub"), &n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, ui.Color{}).Grow(1)
			ui.Text(c, "-"+clock(pl.Duration()-pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(34).TextAlign(ui.End)
		})
		ui.Box(c).Margin(-6, 0, 0, 0).Children(func() {
			a.transport(c, white, white.Alpha(0.4), white, 20)
		})
	})
}

// helloRow says, under the housing, what the notch is, while it greets.
func (n *notch) helloRow(c *ui.Context, shown, left float32) {
	if shown < 0.02 {
		return
	}
	a := n.a
	row := ui.Row(c).Absolute().Top(n.h0+2).Left(left).Width(notchHelloW).Padding(6, 14, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, shown*1.4-0.4))
	row.Translate(0, (1-shown)*-8)
	row.Children(func() {
		title, hint := "刘海里也能控制播放", "指针停在这里，即可暂停、切歌"
		if !n.real {
			title, hint = "屏幕顶部也能控制播放", "指针移到顶部中央，即可暂停、切歌"
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(700).SingleLine()
			ui.Text(c, hint).FontSize(11.5).TextColor(white.Alpha(0.55)).SingleLine()
		})
		b := ui.ButtonBase(c.Key("keep")).Padding(6, 14).Radius(999).Background(a.pal.accent).FocusRing(false).Label("开启刘海播放器")
		b.Children(func() { ui.Text(c, "开启").FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			n.keep()
		}
	})
}

// idle is the notch with nothing to play: it opens on a way to the app.
func (n *notch) idle(c *ui.Context, open, left float32) {
	if open < 0.02 {
		return
	}
	a := n.a
	ui.Row(c).Absolute().Top(n.h0+4).Left(left).Width(notchIdleW).Padding(10, 20, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, open*1.4-0.4)).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(a.pal.accent).Center().Children(func() {
			ui.Icon(c, iconNote).Size(18, 18).TextColor(white)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, mygo.App.Name()).FontSize(14).FontWeight(700)
			ui.Text(c, "未在播放").FontSize(12).TextColor(white.Alpha(0.5))
		})
		b := ui.ButtonBase(c.Key("open")).Padding(6, 14).Radius(999).Background(white.Alpha(0.14)).FocusRing(false)
		b.Children(func() { ui.Text(c, "打开").FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			a.showMain()
		}
	})
}

// A stripRow is one row of the lyrics under the notch: a line, or its
// reading or translation, in lang ("" for a line's own).
type stripRow struct {
	line   *lyrics.Line
	text   string
	lang   string
	fill   bool
	alpha  float32
	size   float32
	weight int
}

// lyricStrip draws the lines hanging under the housing, as wide as its
// head, clipped by the shell. The pointer over them fades them.
func (n *notch) lyricStrip(c *ui.Context, w, shown float32) {
	lines, _ := n.a.pl.Lyrics()
	pos := n.a.pl.Position()
	// Nothing else builds the notch as the first line comes or the last
	// one ends, so the strip asks for those moments itself.
	if n.stripSize() > 0 && n.a.pl.Playing() {
		if d, ok := stripTurn(lines, pos); ok {
			c.After(d)
		}
	}
	if shown < 0.02 || n.strip() <= 0 {
		return
	}
	cur := lyrics.Index(lines, pos)
	if cur < 0 || cur >= len(lines) {
		return
	}
	rows := n.stripRows(lines, cur, pos)
	if len(rows) == 0 {
		return
	}
	fade := float32(1)
	if n.under {
		fade = 0.2
	}
	wide := min(n.w0, w)
	left := max(0, (w-wide)/2)
	ui.Column(c.Key("lyrics")).Absolute().Top(n.h0).Left(left).Width(wide).Height(n.strip()).
		Center().Gap(1).Padding(0, 8).Opacity(shown * fade).Children(func() {
		for i, row := range rows {
			n.stripLine(c.Key(i), row, pos, wide-16)
		}
	})
	n.stripFrames(c, lines, cur, pos)
}

// stripRows are the rows under the notch at pos. One row is the line sung.
// Two add its translation, or else its reading, or else the next line.
// Three add the line before as well, or, with both the reading and the
// translation on, show the line sung over them both: the meaning gave way
// to the reading, and the translation never showed with it.
func (n *notch) stripRows(lines []lyrics.Line, cur int, pos time.Duration) []stripRow {
	if n.inBreak(lines, cur, pos) {
		return []stripRow{{line: &lines[cur+1], text: lines[cur+1].Text, alpha: 0.38, size: 13.5, weight: 600}}
	}
	current := stripRow{line: &lines[cur], text: lines[cur].Text, fill: true, alpha: 1, size: 13.5, weight: 600}
	reading, translation := n.a.lyricReading(lines[cur]), n.a.lyricTranslation(lines[cur])
	readingRow := stripRow{text: reading, alpha: 0.55, size: 11.5, weight: 500}
	translationRow := stripRow{text: translation, lang: "zh-Hans", alpha: 0.62, size: 11.5, weight: 500}
	extra := func(rows []stripRow) []stripRow {
		switch {
		case translation != "":
			return append(rows, translationRow)
		case reading != "":
			return append(rows, readingRow)
		case cur+1 < len(lines):
			return append(rows, stripRow{line: &lines[cur+1], text: lines[cur+1].Text, alpha: 0.55, size: 11.5, weight: 500})
		}
		return rows
	}
	switch n.a.settings.NotchLyrics {
	case 1:
		return []stripRow{current}
	case 2:
		return extra([]stripRow{current})
	}
	if reading != "" && translation != "" {
		return []stripRow{current, readingRow, translationRow}
	}
	var rows []stripRow
	if cur > 0 {
		rows = append(rows, stripRow{line: &lines[cur-1], text: lines[cur-1].Text, alpha: 0.55, size: 11.5, weight: 500})
	}
	return extra(append(rows, current))
}

// inBreak reports a gap of at least 5 seconds, a second after its last word.
func (n *notch) inBreak(lines []lyrics.Line, cur int, pos time.Duration) bool {
	if cur+1 >= len(lines) || lines[cur+1].At-lines[cur].End < 5*time.Second {
		return false
	}
	last := lines[cur].End
	if w := lines[cur].Words; len(w) > 0 {
		last = w[len(w)-1].End
	}
	return pos >= last+time.Second
}

// stripLine draws a row at most maxW wide. The line sung fills word by
// word; too wide for the row, it shows through a window that follows the
// word being sung, rather than ending in an ellipsis that could hide it.
func (n *notch) stripLine(c *ui.Context, row stripRow, pos time.Duration, maxW float32) {
	size := row.size
	weight := row.weight
	lang := row.lang
	if row.line != nil {
		lang = row.line.Lang
	}
	span := ui.Span{Text: row.text, Size: size, Weight: weight, Lang: lang}
	tw, _ := c.MeasureText(0, span)
	if tw > maxW && size > 11 {
		size, span.Size = 11, 11
		tw, _ = c.MeasureText(0, span)
	}
	if row.fill && row.line != nil && len(row.line.Words) > 0 {
		words := func(e ui.Element) {
			e.FontSize(size).FontWeight(weight).Lang(lang).Children(func() {
				for i, wd := range row.line.Words {
					lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
					ui.Text(c.Key(i), wd.Text).TextColor(white.Alpha(0.38 + 0.62*lit))
				}
			})
		}
		if tw <= maxW {
			words(ui.RichText(c).SingleLine().MaxWidth(maxW))
			return
		}
		offset := stripWindow(row.line.Words, pos, tw, maxW, func(s string) float32 {
			span.Text = s
			w, _ := c.MeasureText(0, span)
			return w
		})
		ui.Box(c.Key("window")).Width(maxW).ClipX().Children(func() {
			words(ui.RichText(c).NoWrap().Translate(-offset, 0))
			// The cut edges fade into the black of the shell.
			fade := func(left bool) {
				g := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: ui.RGB(0, 0, 0), At: 0}, {Color: ui.RGBA(0, 0, 0, 0), At: 1}}}
				e := ui.Box(c).Absolute().Top(0).Bottom(0).Width(14).PassThrough()
				if left {
					e.Left(0)
				} else {
					e.Right(0)
					g.Angle = 270
				}
				e.LinearGradient(g)
			}
			if offset > 0.5 {
				fade(true)
			}
			if offset < tw-maxW-0.5 {
				fade(false)
			}
		})
		return
	}
	ui.Text(c, row.text).FontSize(size).FontWeight(weight).SingleLine().MaxWidth(maxW).Lang(lang).
		TextColor(white.Alpha(row.alpha))
}

// stripWindow is how far into a line tw wide a window maxW wide starts at
// pos, so that the place being sung, which moves through each word as it
// is sung, stays 60% of the way across it, once the line has gone that far.
// width measures text as the line is set.
func stripWindow(words []lyrics.Word, pos time.Duration, tw, maxW float32, width func(string) float32) float32 {
	at, before := float32(0), ""
	for _, wd := range words {
		if pos < wd.Start {
			break
		}
		w := width(wd.Text)
		lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
		at = width(before) + w*lit
		before += wd.Text
	}
	return min(max(0, at-maxW*0.6), tw-maxW)
}

// stripFrames asks for a frame while a word fills, and otherwise waits
// until the next word or the next line.
func (n *notch) stripFrames(c *ui.Context, lines []lyrics.Line, cur int, pos time.Duration) {
	if !n.a.pl.Playing() {
		return
	}
	l := lines[cur]
	for _, w := range l.Words {
		if pos >= w.Start && pos < w.End {
			c.After(40 * time.Millisecond)
			return
		}
	}
	next := time.Duration(-1)
	note := func(t time.Duration) {
		if t > pos && (next < 0 || t-pos < next) {
			next = t - pos
		}
	}
	for _, w := range l.Words {
		note(w.Start)
	}
	if cur+1 < len(lines) {
		note(lines[cur+1].At)
		if lines[cur+1].At-l.End >= 5*time.Second {
			last := l.End
			if len(l.Words) > 0 {
				last = l.Words[len(l.Words)-1].End
			}
			note(last + time.Second)
		}
	}
	if next > 0 {
		c.After(next)
	}
}

// syncWindows redraws both windows when what plays changed in one of
// them, so the other shows it too.
func (a *app) syncWindows() {
	pl := a.pl
	var id trackKey
	if tr := a.current(); tr != nil {
		id = keyOf(tr)
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume, a.nowPlaying, pl.Err()}
	if sig != a.sig {
		a.sig = sig
		a.redraw()
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      trackKey
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
