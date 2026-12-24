package app

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sleepTimer stops the music by itself: a while from now, fading out, or as
// what plays ends, which the player keeps (StopAfter).
type sleepTimer struct {
	at      time.Time // when it stops, zero for never
	minutes int       // what was chosen
	gen     int       // counts choices, to drop the timer of one overtaken
}

// sleepFade is how long the music takes to fade out.
const sleepFade = 10 * time.Second

// sleepChoices are the minutes offered.
var sleepChoices = []int{15, 30, 45, 60, 90}

// sleepIn stops the music minutes from now, or, for 0, never.
func (a *app) sleepIn(minutes int) {
	a.sleep.gen++
	a.sleep.at, a.sleep.minutes = time.Time{}, 0
	a.pl.StopAfter(false)
	if minutes == 0 {
		return
	}
	d := time.Duration(minutes) * time.Minute
	a.sleep.at, a.sleep.minutes = time.Now().Add(d), minutes
	a.toast = strconv.Itoa(minutes) + " 分钟后停止播放"
	gen := a.sleep.gen
	mainAfter(d, func() {
		if gen != a.sleep.gen {
			return
		}
		a.sleepIn(0)
		a.pl.Rest(sleepFade)
		a.redraw()
	})
}

// sleepAfterThis stops the music as what plays ends.
func (a *app) sleepAfterThis() {
	a.sleepIn(0)
	a.pl.StopAfter(true)
	a.toast = "播完" + a.thisOne() + "后停止播放"
}

func (a *app) thisOne() string {
	if tr := a.current(); tr != nil && isEpisode(tr) {
		return "这期"
	}
	return "这首"
}

// sleeping says when the music will stop, or "" if it won't by itself.
func (a *app) sleeping() string {
	switch {
	case a.pl.StopsAfter():
		return "播完" + a.thisOne()
	case !a.sleep.at.IsZero():
		return strconv.Itoa(max(1, int(math.Ceil(time.Until(a.sleep.at).Minutes())))) + " 分钟"
	}
	return ""
}

// sleepItems builds the menu of when to stop.
func (a *app) sleepItems(m *ui.Menu) {
	for _, n := range sleepChoices {
		if m.Item(strconv.Itoa(n) + " 分钟后").Radio(n == a.sleep.minutes).Chosen() {
			a.sleepIn(n)
		}
	}
	if m.Item("播完" + a.thisOne() + "后").Radio(a.pl.StopsAfter()).Chosen() {
		a.sleepAfterThis()
	}
	m.Separator()
	if m.Item("不自动停止").Radio(a.sleeping() == "").Chosen() {
		a.sleepIn(0)
	}
}

// sleepMenu is the same for the menu bar and the tray's menu, which don't show
// what is chosen: the moon in the player bar does.
func (a *app) sleepMenu(run func(func()) func(*mygo.MenuItem, *mygo.Window)) *mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, n := range sleepChoices {
		items = append(items, &mygo.MenuItem{Label: strconv.Itoa(n) + " 分钟后", Click: run(func() { a.sleepIn(n) })})
	}
	return &mygo.MenuItem{Label: "定时停止播放", Submenu: append(items,
		&mygo.MenuItem{Label: "播完当前这首后", Click: run(func() {
			if a.current() != nil {
				a.sleepAfterThis()
			}
		})},
		mygo.Separator(),
		&mygo.MenuItem{Label: "取消", Click: run(func() { a.sleepIn(0) })},
	)}
}

// sleepNote is a moon with when the music will stop, in Now Playing, while it
// will; pressed, it opens the choices.
func (a *app) sleepNote(c *ui.Context) {
	when := a.sleeping()
	if when == "" {
		return
	}
	b := ui.ButtonBase(c.Key("sleep")).Height(24).PaddingX(8).Gap(5).AlignItems(ui.Center).Radius(8).FocusRing(false).
		Label("定时停止播放").TextColor(white.Alpha(0.75))
	if b.Hovered() {
		b.Background(white.Alpha(0.1))
	}
	b.Children(func() {
		ui.Icon(c, iconMoon).Size(12, 12)
		ui.Text(c, when).FontSize(11).FontWeight(600).FontFeatures("tnum")
	})
	b.Menu(a.sleepItems)
}
