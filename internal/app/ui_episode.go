package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// An episode is played as talk is: faster or slower, and by going back over
// what was missed or past what isn't wanted.

// skipBack and skipForward are how far the buttons beside an episode's
// controls go: back over a sentence, forward past a break.
const (
	skipBack    = 15 * time.Second
	skipForward = 30 * time.Second
)

// episodeSpeeds are the speeds offered.
var episodeSpeeds = []float64{0.75, 1, 1.25, 1.5, 1.75, 2}

// speedWidth is how wide the speed's button is: as wide as its widest, 1.25×,
// for nothing beside it to move.
const speedWidth = 48

// speedOf is how fast tr plays: an episode as the listener set, a song as it
// was recorded.
func (a *app) speedOf(tr *music.Track) float64 {
	if !isEpisode(tr) {
		return 1
	}
	return a.speed()
}

// setSpeed plays episodes at speed, this one and those after.
func (a *app) setSpeed(speed float64) {
	a.settings.EpisodeSpeed = speed
	a.settings.save()
	a.pl.ApplySpeed()
}

// heardIn is how long playing d of the current track takes.
func (a *app) heardIn(d time.Duration) time.Duration {
	return time.Duration(float64(d) / a.pl.Rate())
}

// episodeTransport is the transport of an episode: back a little and forward
// a little in place of shuffling and repeating, which are for songs.
func (a *app) episodeTransport(c *ui.Context, color ui.Color, size float32) {
	pl := a.pl
	ui.Row(c).Gap(size * 0.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if skipButton(c.Key("skip-back"), iconBehind, size, color, "15", "后退 15 秒").Clicked() {
			pl.Skip(-skipBack)
		}
		if iconButton(c.Key("prev"), iconPrev, size*0.85, color, "上一首").Clicked() {
			pl.Prev()
		}
		if playButton(c.Key("play"), pl.Playing(), size*1.25, color).Clicked() {
			pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, size*0.85, color, "下一首").Clicked() {
			pl.Next()
		}
		if skipButton(c.Key("skip-forward"), iconAhead, size, color, "30", "前进 30 秒").Clicked() {
			pl.Skip(skipForward)
		}
	})
}

// skipButton is an arrow around the seconds it goes.
func skipButton(c *ui.Context, arrow *ui.SVG, size float32, color ui.Color, seconds, label string) ui.Element {
	b := roundButton(c, size, color, label)
	b.Children(func() {
		ui.Box(c).Size(size, size).Center().Children(func() {
			ui.Icon(c, arrow).Size(size, size).Absolute().Top(0).Left(0)
			ui.Text(c, seconds).FontSize(size * 0.37).FontWeight(800).LineHeight(1).FontFeatures("tnum")
		})
	})
	return b
}

// speedButton shows how fast episodes play, and opens the speeds to choose
// from.
func (a *app) speedButton(c *ui.Context, size float32, color ui.Color) {
	b := ui.ButtonBase(c.Key("speed")).Size(speedWidth, 24).Shrink(0).Center().Radius(8).FocusRing(false).Label("播放速度").Tooltip("播放速度")
	if b.Hovered() {
		b.Background(color.Alpha(0.12))
	}
	b.Children(func() {
		ui.Text(c, speedText(a.speed())).FontSize(size).FontWeight(700).FontFeatures("tnum").TextColor(color)
	})
	b.Menu(func(m *ui.Menu) {
		for _, s := range episodeSpeeds {
			if m.Item(speedText(s)).Radio(s == a.speed()).Chosen() {
				a.setSpeed(s)
			}
		}
	})
}

// speed is how fast episodes play.
func (a *app) speed() float64 {
	if s := a.settings.EpisodeSpeed; s > 0 {
		return s
	}
	return 1
}

func speedText(s float64) string { return strconv.FormatFloat(s, 'f', -1, 64) + "×" }
