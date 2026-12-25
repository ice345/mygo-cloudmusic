package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/linebreak"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32 // after it
	above                      float32 // over it and under it, where rows stack
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageScatter is how far apart two words of 流光 may be moved, across and up
// and down, from where the row sets them.
const stageScatter = 36

// stageShapes lays out the words of a line at font size f.
func stageShapes(c *ui.Context, l *lyrics.Line, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i], _ = c.MeasureText(0, ui.Span{Text: w.Text, Size: f, Weight: 800})
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * stageScatter,
			y:      (lineRandom(ws, 2) - 0.5) * stageScatter,
			above:  stageScatter / 2,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next: half of each one's growth, and how
// far it is moved towards the next, as Folia spaces them, and gap.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stage shows the lyrics of tr on the whole stage.
func (a *app) stage(c *ui.Context, tr *music.Track, accent ui.Color) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	w, h := c.Size()
	style := styleOf(a.settings.StageStyle)
	// A style that keeps the stage to itself, as 青鸟 does, never gives it
	// to a hot comment, and sets its own captions instead of the foot.
	if style.own != nil {
		style.own(a, c, lines, loaded, pl.Position(), w, h, accent)
		return
	}
	f := min(64, max(36, w*0.045))
	box := ui.Box(c.Key("stage")).Grow(1)
	// In a quiet part a hot comment takes the middle, the lyrics nearly
	// gone under it (ui_quiet.go).
	dim, quiet := a.quietShown(c, box, tr, lines, loaded)
	if len(lines) == 0 {
		box.Children(func() {
			quietUnder(ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center(), dim).Children(func() {
				if !loaded {
					stageSkeleton(c, npShimmer(c), f, w)
					return
				}
				if pl.LyricsFailed() {
					a.lyricsFailedNote(c, 28)
					return
				}
				ui.Text(c, a.noLyrics()).FontSize(28).FontWeight(800).TextColor(white.Alpha(0.4))
			})
			a.stageQuiet(c, dim, f, w)
		})
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// Under a hot comment there is nothing to move: the quiet asks for
	// the frame where it ends.
	if pl.Playing() && !(quiet && dim > 0.98) {
		if style.frames != nil {
			style.frames(a, c, lines, cur, pos)
		} else {
			stageNextFrame(c, lines, cur, pos, style.lead)
		}
	}
	at := stageAt{pos: pos, f: f, w: w, h: h, fade: 1, accent: accent, sparks: style.sparks && a.settings.StageSparks}

	box.Children(func() {
		defer a.stageQuiet(c, dim, f, w)
		quietUnder(ui.Box(c.Key("sung")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough(), dim).Children(func() {
			// The line before goes as the new one comes, unless it went
			// already, with a break.
			if cur > 0 && !breakBefore(lines, cur) {
				gone := float32((pos - lines[cur].At).Seconds()) / 0.4
				if gone < 1 {
					before := at
					before.fade = 1 - easeOutCubic(gone)
					style.line(a, c, &lines[cur-1], before)
				}
			}
			switch {
			case cur < 0:
				a.interlude(c, pos, 0, lines[0].At)
			case cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second:
				// A long break before the next line.
				a.interlude(c, pos, lines[cur].End, lines[cur+1].At)
			default:
				style.line(a, c, &lines[cur], at)
			}

			a.stageFoot(c, lines, cur, pos, w, !style.captions)
		})
	})
}

// lineKey keys the layer of a line on the stage: by its time, and its text
// too, as two lines a duet sings at one time are two layers.
func lineKey(l *lyrics.Line) any {
	return struct {
		at   time.Duration
		text string
	}{l.At, l.Text}
}

// breakBefore reports whether a long break comes before lines[i], as the
// stage tests for one: then the line before went with it, and does not
// come back as lines[i] comes in.
func breakBefore(lines []lyrics.Line, i int) bool {
	return i > 0 && lines[i].At-lines[i-1].End > 4*time.Second
}

// stageFoot sets, along the foot of the stage, the reading and the
// translation of the line sung, and under them the line coming next: in
// one place and at one size whatever the style, as Folia's shared
// subtitle does, so that turning them on or off, or a line without them,
// moves none of the words above. One line's are there at a time: the
// last line's go in the first 120 milliseconds of the next, whose come in
// after them, and in a long break they go with their line. Without
// captions, for a style that sets its own, only the next line shows.
func (a *app) stageFoot(c *ui.Context, lines []lyrics.Line, cur int, pos time.Duration, w float32, captions bool) {
	var cap *lyrics.Line
	shown, fading := float32(0), false
	if cur >= 0 && captions {
		since := pos - lines[cur].At
		longBreak := cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second
		switch {
		case since < 120*time.Millisecond && cur > 0 && !breakBefore(lines, cur):
			cap = &lines[cur-1]
			shown = 1 - float32(since)/float32(120*time.Millisecond)
			fading = true
		case longBreak:
			cap = &lines[cur]
			shown = 1 - float32(pos-lines[cur].End-time.Second)/float32(400*time.Millisecond)
			shown = clamp01(shown)
			fading = shown > 0 && shown < 1
		default:
			cap = &lines[cur]
			shown = easeOutCubic(float32(since-120*time.Millisecond) / float32(250*time.Millisecond))
			fading = since >= 120*time.Millisecond && since < 370*time.Millisecond
		}
	}
	if fading && a.pl.Playing() {
		c.AnimationFrame()
	}
	ui.Column(c.Key("foot")).Absolute().Left(0).Right(0).Bottom(24).AlignItems(ui.Center).Gap(8).PassThrough().Children(func() {
		if cap != nil && shown > 0 {
			a.stageCaption(c, cap, shown, w)
		}
		if next := cur + 1; next >= 0 && next < len(lines) {
			ui.Text(c.Key("next"), lines[next].Text).FontSize(14).TextColor(white.Alpha(0.32)).TextAlign(ui.Center).SingleLine()
		}
	})
}

// The foot band's captions. Each has the style of its role, whatever else
// shows: the translation the same with the reading on or off, and the
// reading, Latin, a step quieter. Both read at 4.5:1 or more over the
// backdrop under them (TestCaptionsReadOverTheBackdrop).
var (
	footReading     = white.Alpha(0.70)
	footTranslation = white.Alpha(0.72)
)

// stageCaption sets l's reading and translation as rows of the stage's
// foot, shown as far in as shown: the reading over the translation, each
// in at most two even rows broken between phrases. The translation is
// Simplified Chinese; the reading takes no language, as Latin.
func (a *app) stageCaption(c *ui.Context, l *lyrics.Line, shown, w float32) {
	reading, translation := a.lyricReading(*l), a.lyricTranslation(*l)
	if reading == "" && translation == "" {
		return
	}
	rise := 6 * (1 - shown)
	if c.Preferences().ReduceMotion {
		rise = 0 // it only fades
	}
	ui.Column(c.Key(lineKey(l))).AlignItems(ui.Center).Gap(4).MaxWidth(w*0.72).Opacity(shown).Translate(0, rise).Children(func() {
		if reading != "" {
			rows, _ := breakRows(c, reading, "", 2, w*0.72, ui.Span{Size: 16, Weight: 500})
			ui.Text(c, rows).FontSize(16).FontWeight(500).TextColor(footReading).TextAlign(ui.Center).NoWrap()
		}
		if translation != "" {
			rows, _ := breakRows(c, translation, "zh-Hans", 2, w*0.72, ui.Span{Size: 18, Weight: 600})
			ui.Text(c, rows).Lang("zh-Hans").FontSize(18).FontWeight(600).TextColor(footTranslation).TextAlign(ui.Center).NoWrap()
		}
	})
}

// stageNextFrame asks for the next frame of the stage as soon as it
// changes: at once while a word springs in or its glow changes, a few
// times a second while words only drift, and else when the next word is
// due, lead before it. Most of a song is the slow kind.
func stageNextFrame(c *ui.Context, lines []lyrics.Line, cur int, pos, lead time.Duration) {
	if cur < 0 {
		if len(lines) > 0 {
			c.After(min(100*time.Millisecond, lines[0].At-pos))
		}
		return
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				// Springing in, filling, or its glow fading.
				c.AnimationFrame()
				return
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	wait := 100 * time.Millisecond // the drift, and the breathing of a break
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	c.After(wait)
}

// classicLine shows the words of l on 流光 as they are at pos, the whole
// line at opacity fade.
func (a *app) classicLine(c *ui.Context, l *lyrics.Line, at stageAt) {
	pos, f, w, h := at.pos, at.f, at.w, at.h
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(c, l, f)
	// Where the line sits: to one side or the middle, a little up or down.
	justify := []ui.Align{ui.Start, ui.Center, ui.End}[int(seed)%3]
	lift := []float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row(c.Key(lineKey(l))).Lang(l.Lang).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, w*0.1).
		Wrap().Justify(justify).AlignContent(ui.Center).AlignItems(ui.Center).Translate(0, lift).
		Opacity(at.fade).PassThrough().Children(func() {
		for i, word := range l.Words {
			a.stageWord(c.Key(i), word, shapes[i], pos, f, at.accent, at.sparks)
		}
	})
}

// stageWord shows a word as it is at pos: waiting to be sung, being sung,
// or sung, throwing sparks as it lands if sparks is set.
func (a *app) stageWord(c *ui.Context, word lyrics.Word, s wordShape, pos time.Duration, f float32, accent ui.Color, sparks bool) {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))

	// Waiting: small, off to the side, turned and unseen.
	x := s.x + float32(math.Sin(float64(s.y)))*100
	y := s.y + float32(math.Cos(float64(s.x)))*50
	scale, rotate, opacity, blur := float32(0.5), s.rotate+20, float32(0), float32(10)
	color := white.Alpha(0.5)
	glow := float32(0)
	if since > 0 {
		// Sung: springing to its place, larger, sharp, filling with light.
		e := springStep(since)
		x, y = lerp(x, s.x, e), lerp(y, s.y, e)
		scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
		opacity = clamp01(since / 0.1)
		blur = 10 * (1 - clamp01(since/0.2))
		color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
		glow = clamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		// Past: back to its size, a little dimmer, drifting as it rests.
		q := easeOutCubic(after / 0.5)
		scale = lerp(s.scale*1.4, s.scale, q)
		opacity = lerp(1, 0.82, q)
		rotate = s.rotate + s.drift*clamp01(after/5)
		color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
		glow = 1 - clamp01(after/0.9)
	}

	box := ui.Box(c).MarginY(s.above).MarginEnd(s.margin).Translate(x, y).Rotate(rotate).Scale(scale, scale).Opacity(opacity)
	box.Children(func() {
		text := ui.Text(c.Key("body"), word.Text).FontSize(f).FontWeight(800).NoWrap().TextColor(color)
		if blur > 0.3 {
			text.Blur(blur)
		}
		if glow > 0.01 {
			// The glow: the word again, in light, blurred around it.
			ui.Text(c.Key("glow"), word.Text).Absolute().Top(0).Left(0).FontSize(f).FontWeight(800).NoWrap().
				TextColor(accent.Alpha(0.85 * glow)).Blur(f * 0.2).PassThrough()
		}
	})
	if sparks {
		stageSparks(box, float32((pos - word.Start).Seconds()), float64(word.Start/time.Millisecond), s.last, accent)
	}
}

// interlude shows three dots breathing through a break, filling as the
// next line nears.
func (a *app) interlude(c *ui.Context, pos, from, to time.Duration) {
	progress := clamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	breath := 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	ui.Row(c.Key("interlude")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(18).PassThrough().Children(func() {
		for i := range 3 {
			lit := clamp01(progress*3 - float32(i))
			ui.Box(c.Key(i)).Size(16, 16).Radius(8).Background(white.Alpha(0.2+0.7*lit)).Scale(breath, breath)
		}
	})
}

// breakRows sets text in at most n rows no wider than max, broken between
// its phrases (linebreak) rather than wherever a row runs out of room, as
// even as they go, measured as span sets them. It returns the rows on
// lines of their own, for a text drawn NoWrap, and the widest row's width.
func breakRows(c *ui.Context, text, lang string, n int, limit float32, span ui.Span) (string, float32) {
	span.Lang = lang
	width := func(s string) float32 {
		span.Text = s
		w, _ := c.MeasureText(0, span)
		return w
	}
	rows := linebreak.Rows(linebreak.Phrases(text, lang), n, limit, width)
	widest := float32(0)
	for _, r := range rows {
		widest = max(widest, width(r))
	}
	return strings.Join(rows, "\n"), widest
}
