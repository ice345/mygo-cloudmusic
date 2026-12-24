package app

import (
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/linebreak"
	"netease-music-mygo/internal/lyrics"
)

// 和鸣 sets a line as an ensemble plays: hard and bright against the dark,
// lit from over it (backdrop_backlit.go) and shining itself, each line pulled
// into focus as the one before goes out of it, one brass gold on the word
// being sung, which rises to it a little, and its reading and translation in
// unison with it, under it on its axis. It is 青鸟's sibling: there the
// translation answers late; here every part sounds together. It shares the stage, with its hot
// comments, interludes and next line, and sets its own captions.

// 和鸣's colors. The captions read at 4.5:1 or more over its backdrop
// (TestCaptionsReadOverTheBackdrop).
var (
	chorusInk     = white
	chorusReading = white.Alpha(0.84)
	chorusAnswer  = ui.Hex("#FFF3E2").Alpha(0.90)
)

const (
	// chorusLead is how long before its first word a line starts to come
	// into focus, and chorusPull how long the focus takes to come to it.
	chorusLead = 150 * time.Millisecond
	chorusPull = 450 * time.Millisecond
	// A word turns gold over chorusGoldIn as it is sung, and back over
	// chorusGoldOut once it has been.
	chorusGoldIn  = 120 * time.Millisecond
	chorusGoldOut = 300 * time.Millisecond
	// chorusSwell is how much larger the word sung is.
	chorusSwell = 0.035
	// A line's weight, and how high its rows are.
	chorusWeight  = 800
	chorusLeading = 1.2
)

// chorusSize is a line's size on a stage w by h.
func chorusSize(w, h float32) float32 { return stageSize(w, h, 0.052, 36, 66) }

// chorusGold is the brass of the word sung over a cover of tint. Over one
// that is gold itself it was the backdrop's own hue, so it goes, within what
// brass can be, away from the cover's: redder over a yellow cover, and
// lemon over an orange one.
func chorusGold(tint ui.Color) ui.Color {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	switch {
	case s > 0.12 && h >= 40 && h < 75:
		return ui.Hex("#FFB35C")
	case s > 0.12 && h >= 10 && h < 40:
		return ui.Hex("#FFD75E")
	}
	return ui.Hex("#F2C257")
}

// chorusIn is when l comes into focus: from a little before its first word.
func chorusIn(l *lyrics.Line) (start, end time.Duration) {
	s := l.At
	if len(l.Words) > 0 {
		s = l.Words[0].Start
	}
	start = s - chorusLead
	return start, start + chorusPull
}

// chorusWordEnd is when the i-th word of l stops being the word sung: as
// it ends, held for at least 0.15 s, and no later than the next one starts.
func chorusWordEnd(l *lyrics.Line, i int) time.Duration {
	w := l.Words[i]
	end := max(w.End, w.Start+150*time.Millisecond)
	if i+1 < len(l.Words) && l.Words[i+1].Start > w.Start {
		end = min(end, l.Words[i+1].Start)
	}
	return end
}

// chorusGoldOf is how gold each word of l is at pos: the word being sung,
// on a line timed word by word; none on a line timed only as a whole, whose
// words' times are guesses.
func chorusGoldOf(l *lyrics.Line, pos time.Duration, reduce bool) []float32 {
	gold := make([]float32, len(l.Words))
	if !l.Timed {
		return gold
	}
	for i, w := range l.Words {
		end := chorusWordEnd(l, i)
		switch {
		case pos < w.Start || strings.TrimSpace(w.Text) == "":
		case pos < end:
			gold[i] = 1
			if !reduce {
				gold[i] = clamp01(float32(pos-w.Start) / float32(chorusGoldIn))
			}
		case !reduce:
			gold[i] = 1 - clamp01(float32(pos-end)/float32(chorusGoldOut))
		}
	}
	return gold
}

// chorusRun is a run of a line's text in one style: a word of it, or a
// part of one where a row breaks inside it, or the break (word -1).
type chorusRun struct {
	text string
	word int
}

// chorusRuns cuts words into runs at starts, where rows start in their
// text, putting a break there and leaving out the spaces before it, so
// that each row centres on its words.
func chorusRuns(words []lyrics.Word, starts []int) []chorusRun {
	var runs []chorusRun
	at, next := 0, 0 // where the word starts in the text, and the next start
	for i, w := range words {
		text, from := w.Text, at
		at += len(w.Text)
		for next < len(starts) && starts[next] < at {
			cut := max(0, starts[next]-from)
			runs = append(runs, chorusRun{text[:cut], i}, chorusRun{"\n", -1})
			text, from = text[cut:], from+cut
			next++
		}
		runs = append(runs, chorusRun{text, i})
	}
	for i := range runs {
		if runs[i].word >= 0 || runs[i].text != "\n" {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			runs[j].text = strings.TrimRightFunc(runs[j].text, unicode.IsSpace)
			if runs[j].text != "" {
				break
			}
		}
	}
	out := runs[:0]
	for _, r := range runs {
		if r.text != "" {
			out = append(out, r)
		}
	}
	return out
}

// chorusLine draws l on 和鸣 as it is at.pos: coming into focus, sung, or,
// as at.fade falls, going out of focus as the next one comes.
func (a *app) chorusLine(c *ui.Context, l *lyrics.Line, at stageAt) {
	reduce := c.Preferences().ReduceMotion
	words := l.Words
	if len(words) == 0 {
		words = []lyrics.Word{{Text: l.Text, Start: l.At, End: l.End}}
	}
	var text strings.Builder
	for _, w := range words {
		text.WriteString(w.Text)
	}
	size := chorusSize(at.w, at.h)
	avail := at.w * 0.8
	pieces := linebreak.Phrases(text.String(), l.Lang)
	width := func(s string) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: size, Weight: chorusWeight, Lang: l.Lang})
		return w
	}
	widest := func() (most float32) {
		for _, r := range linebreak.Rows(pieces, 2, avail, width) {
			most = max(most, width(r))
		}
		return most
	}
	if w := widest(); w > avail {
		size *= max(0.6, avail/w)
	}
	rows := chorusRows(chorusRuns(words, linebreak.Starts(pieces, 2, avail, width)), width)

	inStart, inEnd := chorusIn(l)
	k := easeOutCubic(birdSpan(at.pos, inStart, inEnd))
	out := 1 - at.fade // as the next line comes in
	opacity := k * at.fade
	if opacity < 0.004 {
		return
	}
	blur, scale := float32(0), float32(1)
	if !reduce {
		// The focus comes to it from in front, and leaves it for behind.
		blur = 12 * size / 48 * max(1-k, out)
		scale = 1 + 0.04*(1-k) - 0.04*out
	}
	gold := chorusGoldOf(&lyrics.Line{Words: words, Timed: l.Timed}, at.pos, reduce)
	ui.Box(c.Key(lineKey(l))).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
		line := ui.Column(c.Key("words")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().
			Opacity(opacity).Scale(scale, scale)
		if blur > 0.05 {
			line.Blur(blur)
		}
		brass := chorusGold(at.accent)
		line.Children(func() {
			ui.Column(c.Key("rows")).AlignItems(ui.Center).Label(l.Text).Children(func() {
				for i, row := range rows {
					ui.Box(c.Key(i)).Size(row.w, size*chorusLeading).Children(func() {
						// The line shines: its words again, blurred around
						// them, under them all.
						halo := ui.Box(c.Key("halo")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Blur(size * 0.3)
						draw := func(lit bool) {
							for j, r := range row.runs {
								g := gold[r.word]
								color := chorusInk.Mix(brass, g)
								if lit {
									color = color.Alpha(0.28 + 0.34*g)
								}
								t := ui.Text(c.Key(j), r.text).Lang(l.Lang).Absolute().Top(0).Left(r.x).FontSize(size).
									FontWeight(chorusWeight).LineHeight(chorusLeading).NoWrap().TextColor(color)
								if g > 0 && !reduce {
									t.Scale(1+chorusSwell*g, 1+chorusSwell*g)
								}
							}
						}
						halo.Children(func() { draw(true) })
						draw(false)
					})
				}
			})
		})
		a.chorusCaptions(c, l, size, float32(len(rows))*size*chorusLeading/2, at.w, opacity, blur)
	})
}

// chorusRow is a row of a line: its runs, each x from its left, and how
// wide it is.
type chorusRow struct {
	runs []chorusPlaced
	w    float32
}

type chorusPlaced struct {
	chorusRun
	x float32
}

// chorusRows sets runs in rows, a row to each break, where the whole row
// set as one text would have them: each word is drawn on its own, to swell
// as it is sung.
func chorusRows(runs []chorusRun, width func(string) float32) []chorusRow {
	rows := []chorusRow{{}}
	text := ""
	for _, r := range runs {
		if r.word < 0 {
			rows, text = append(rows, chorusRow{}), ""
			continue
		}
		row := &rows[len(rows)-1]
		text += r.text
		row.w = width(text)
		row.runs = append(row.runs, chorusPlaced{r, row.w - width(r.text)})
	}
	return rows
}

// chorusCaptions sets l's reading and translation under its line, half
// high from the middle, as the line is: in focus with it, on its axis, the
// reading close under it and the translation a group of its own.
func (a *app) chorusCaptions(c *ui.Context, l *lyrics.Line, size, half, w, opacity, blur float32) {
	reading, translation := a.lyricReading(*l), a.lyricTranslation(*l)
	if reading == "" && translation == "" {
		return
	}
	wide := w * 0.6
	rSize, tSize := max(15, size*0.34), max(18, size*0.38)
	var rRows, tRows string
	block, first := float32(0), size*0.35
	if reading != "" {
		rRows, _ = breakRows(c, reading, "", 2, wide, ui.Span{Size: rSize, Weight: 500})
		block += float32(strings.Count(rRows, "\n")+1) * rSize * 1.2
		first = size * 0.1
	}
	if translation != "" {
		tRows, _ = breakRows(c, translation, "zh-Hans", 2, wide, ui.Span{Size: tSize, Weight: 600})
		if reading != "" {
			block += size * 0.35
		}
		block += float32(strings.Count(tRows, "\n")+1) * tSize * 1.3
	}
	caps := ui.Column(c.Key("cap")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(size*0.35).
		Translate(0, half+first+block/2).Opacity(opacity)
	if blur > 0.05 {
		caps.Blur(blur)
	}
	caps.Children(func() {
		if reading != "" {
			ui.Text(c, rRows).FontSize(rSize).FontWeight(500).LineHeight(1.2).NoWrap().
				TextAlign(ui.Center).TextColor(chorusReading)
		}
		if translation != "" {
			ui.Text(c, tRows).Lang("zh-Hans").FontSize(tSize).FontWeight(600).LineHeight(1.3).NoWrap().
				TextAlign(ui.Center).TextColor(chorusAnswer)
		}
	})
}

// chorusFrames asks for a frame at once while a line comes into focus or
// leaves it, or a word turns gold or back, and otherwise waits for the
// next of those: a word held, or a line formed, asks for none.
func (a *app) chorusFrames(c *ui.Context, lines []lyrics.Line, cur int, pos time.Duration) {
	if len(lines) == 0 {
		return
	}
	// The interlude's dots breathe, a few times a second.
	if cur < 0 && pos < lines[0].At-chorusLead ||
		cur >= 0 && cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second {
		c.After(min(100*time.Millisecond, max(time.Millisecond, lines[min(cur+1, len(lines)-1)].At-chorusLead-pos)))
		return
	}
	busy, wait := false, time.Duration(-1)
	note := func(t time.Duration) {
		if t > pos && (wait < 0 || t-pos < wait) {
			wait = t - pos
		}
	}
	mark := func(start, end time.Duration) {
		if pos >= start && pos < end {
			busy = true
		}
		note(start)
		note(end)
	}
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		l := &lines[i]
		mark(chorusIn(l))
		mark(l.At, l.At+400*time.Millisecond) // the line before going
		if !l.Timed {
			continue
		}
		for j, w := range l.Words {
			end := chorusWordEnd(l, j)
			mark(w.Start, w.Start+chorusGoldIn)
			mark(end, end+chorusGoldOut)
		}
	}
	if busy {
		c.AnimationFrame()
	} else if wait > 0 {
		c.After(wait)
	}
}
