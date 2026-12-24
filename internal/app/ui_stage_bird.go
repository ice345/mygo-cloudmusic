package app

import (
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// 青鸟 leaves the stage quiet. A line forms whole out of a mist, there to be
// read as its first word is sung, and stays still: no per-word light, no
// scale, no sparks. Its reading sits close under it, and its translation
// answers late, coming from the right to rest under both. In a break a
// hairline holds the place. Hot comments never take this style, and it draws
// no foot and no next line: the empty space is the point. The release notes
// should say the same.

// birdFontJA, birdFontKO and birdFontZH are the serif families for a
// Japanese line, a Korean one, and everything else. A test points them at
// a family that does not exist.
var birdFontJA, birdFontKO, birdFontZH = birdFonts(runtime.GOOS)

// birdFonts returns the serif families goos installs, for a Japanese
// line, a Korean one and everything else: macOS's own, Windows's, and
// Noto's elsewhere. Each system is asked only for its own. Asked for
// YuMincho, which it only offers as a download, macOS can wait on its font
// catalog: a Mac in CI waited ten minutes.
func birdFonts(goos string) (ja, ko, zh string) {
	switch goos {
	case "darwin":
		return "Hiragino Mincho ProN", "AppleMyungjo", "Songti SC"
	case "windows":
		return "Yu Mincho", "Batang", "SimSun"
	}
	return "Noto Serif CJK JP", "Noto Serif CJK KR", "Noto Serif CJK SC"
}

// birdFontOf is the serif family for a line in lang.
func birdFontOf(lang string) string {
	switch lang {
	case "ja":
		return birdFontJA
	case "ko":
		return birdFontKO
	}
	return birdFontZH
}

// 青鸟's colors: the line, its reading and its translation. The captions
// read at 4.5:1 or more over the glass under them
// (TestCaptionsReadOverTheBackdrop).
var (
	birdInk    = ui.Hex("#EEF4F6")
	birdBreath = ui.Hex("#EEF4F6").Alpha(0.82)
	birdAnswer = ui.Hex("#F3EEDF").Alpha(0.88)
)

// birdReadingSize and birdAnswerSize are the reading's and the
// translation's sizes under a line of size: the reading a third of it,
// Latin looking smaller than Chinese at one size, and the translation never
// smaller than the reading, nor than 18.
func birdReadingSize(size float32) float32 { return max(15, size*0.34) }
func birdAnswerSize(size float32) float32  { return max(18, size*0.38) }

// birdRest is the hairline: a pale teal, half there, pulled a little
// toward the cover's accent.
func birdRest(accent ui.Color) ui.Color {
	return ui.Hex("#B0CECC").Mix(accent, 0.15).Alpha(0.5)
}

// birdStage shows the lyrics playing in 青鸟, as a function of pos alone.
func (a *app) birdStage(c *ui.Context, lines []lyrics.Line, loaded bool, pos time.Duration, w, h float32, accent ui.Color) {
	box := ui.Box(c.Key("stage")).Grow(1)
	size := birdSize(w, h)
	if len(lines) == 0 {
		box.Children(func() {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
				if !loaded {
					stageSkeleton(c, npShimmer(c), size, w)
					return
				}
				if a.pl.LyricsFailed() {
					a.lyricsFailedNote(c, birdAnswerSize(size))
					return
				}
				ui.Text(c, a.noLyrics()).Font(birdFontZH).Lang("zh-Hans").FontSize(birdAnswerSize(size)).FontWeight(400).
					LetterSpacing(birdAnswerSize(size) * 0.14).TextColor(birdAnswer)
			})
		})
		return
	}
	reduce := c.Preferences().ReduceMotion
	if a.pl.Playing() {
		a.birdNextFrame(c, lines, pos, reduce)
	}
	cur := lyrics.Index(lines, pos)
	active := birdActive(lines, cur, pos, reduce)
	box.Children(func() {
		if frac, _ := birdHair(lines, cur, pos, reduce); frac > 0 {
			ui.Column(c.Key("rest")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
				ui.Box(c).Width(w * 0.32 * frac).Height(1).Background(birdRest(accent))
			})
		}
		if active > 0 {
			a.birdLine(c, lines, active-1, pos, w, size, reduce)
		}
		if active >= 0 {
			a.birdLine(c, lines, active, pos, w, size, reduce)
		}
	})
}

// birdSize is the line's size on a stage w by h: below 流光's, and never so
// small it disappears.
func birdSize(w, h float32) float32 { return stageSize(w, h, 0.04, 32, 56) }

// stageSize is a line's size on a stage w by h: share of its width, at least
// least. Past most, which a laptop's window comes to, it grows half as fast:
// held there, a line was lost in the middle of a large screen. A low, wide
// window keeps it to where two rows and the captions under them fit.
func stageSize(w, h, share, least, most float32) float32 {
	size := w * share
	if size > most {
		size = most + (size-most)/2
	}
	return max(least, min(size, h*0.09))
}

// birdActive is the line forming or sung at pos. Condensing starts before
// the line's time, so the incoming line is current once it has begun.
func birdActive(lines []lyrics.Line, cur int, pos time.Duration, reduce bool) int {
	next := cur + 1
	if next >= 0 && next < len(lines) {
		start, _ := birdClockAt(lines, next, reduce).condense()
		if pos >= start {
			return next
		}
	}
	return cur
}

// birdLine draws lines[i] as it is at pos, size large. The line stays in the
// middle; its reading and its translation hang below that, so turning them
// on or off does not move the words. Before a long break the line leaves
// with the break, and otherwise as the next one forms. The line before the
// one sung used to be timed as if no break had come, and came back, faint,
// as the next line formed.
func (a *app) birdLine(c *ui.Context, lines []lyrics.Line, i int, pos time.Duration, w, size float32, reduce bool) {
	l, next := &lines[i], (*lyrics.Line)(nil)
	if i+1 < len(lines) {
		next = &lines[i+1]
	}
	clock := birdClockAt(lines, i, reduce)
	long := next == nil || next.At-l.End > 4*time.Second
	text := l.Text
	cjk := birdCJK(text)
	font := birdFontOf(l.Lang)
	avail := w * 0.8
	rows, size, spacing, lineW, two := birdFit(c, text, l.Lang, font, size, avail, cjk)
	op, blur, dy, _ := birdLook(clock, l, next, pos, size, reduce, long)
	answer := birdAnswerShown(clock, l, next, pos, reduce, long)
	if op < 0.004 && answer.k < 0.004 {
		return
	}
	ui.Box(c.Key(lineKey(l))).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
		words := ui.Column(c.Key("words")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().
			Translate(0, dy).Opacity(op)
		if !reduce && blur > 0.05 {
			words.Blur(blur)
		}
		words.Children(func() {
			ui.Text(c, rows).Font(font).Lang(l.Lang).FontSize(size).FontWeight(400).
				LetterSpacing(spacing).LineHeight(1.3).NoWrap().
				TextAlign(ui.Center).TextColor(birdInk)
		})
		a.birdCaptions(c, l, size, lineW, w, dy, blur, op, answer, two, reduce)
	})
}

// birdCaptions hangs l's reading and translation under the line, which is
// size and lineW wide on a stage w wide: the reading close under it, with
// it, and the translation as its own group, coming late from the right as
// answer says. Both rest on the line's axis: flush with the line's right
// edge, the translation belonged to the right half of the line, and its
// second row hung there, ragged. Neither takes its width from the line: a
// one-character line stacked its translation a character a row.
func (a *app) birdCaptions(c *ui.Context, l *lyrics.Line, size, lineW, w, dy, blur, op float32, answer birdAnswerLook, two, reduce bool) {
	reading, translation := a.lyricReading(*l), a.lyricTranslation(*l)
	if reading == "" && translation == "" {
		return
	}
	half := size * 1.3 / 2
	if two {
		half = size * 1.3
	}
	wide := max(lineW, w*0.4)
	rSize, tSize := birdReadingSize(size), birdAnswerSize(size)
	font := birdFontOf(l.Lang)
	rSpan := ui.Span{Font: font, Size: rSize, Weight: 400, LetterSpacing: rSize * 0.03}
	tSpan := ui.Span{Font: birdFontZH, Size: tSize, Weight: 400, LetterSpacing: tSize * 0.14}
	var rRows, tRows string
	block, first := float32(0), size*0.35
	if reading != "" {
		rRows, _ = breakRows(c, reading, "", 2, wide, rSpan)
		block += float32(strings.Count(rRows, "\n")+1) * rSize * 1.2
		first = size * 0.1
	}
	if translation != "" {
		tRows, _ = breakRows(c, translation, "zh-Hans", 2, wide, tSpan)
		if reading != "" {
			block += size * 0.35
		}
		block += float32(strings.Count(tRows, "\n")+1) * tSize * 1.3
	}
	ui.Column(c.Key("cap")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(size*0.35).
		Translate(0, half+first+block/2+dy).Children(func() {
		if reading != "" {
			// In the line's own serif: in the system's sans it was another
			// voice between the line and its translation.
			rd := ui.Text(c, rRows).Font(font).FontSize(rSize).FontWeight(400).LetterSpacing(rSpan.LetterSpacing).
				LineHeight(1.2).NoWrap().TextAlign(ui.Center).TextColor(birdBreath).Opacity(op)
			if !reduce && blur > 0.05 {
				rd.Blur(blur)
			}
		}
		if translation != "" {
			tr := ui.Text(c, tRows).Font(birdFontZH).Lang("zh-Hans").FontSize(tSize).FontWeight(400).
				LetterSpacing(tSpan.LetterSpacing).LineHeight(1.3).NoWrap().TextAlign(ui.Center).
				TextColor(birdAnswer).Opacity(answer.k).Translate(answer.x, 0)
			if !reduce && answer.blur > 0.05 {
				tr.Blur(answer.blur)
			}
		}
	})
}

// birdLook is how far l has formed, and how far it has left, at pos.
// opacity, blur and dy are the line's; gone is how far the leaving has run.
func birdLook(clock birdClock, l, next *lyrics.Line, pos time.Duration, size float32, reduce, long bool) (opacity, blur, dy, gone float32) {
	start, end := clock.condense()
	k := birdSmooth(birdSpan(pos, start, end))
	if reduce {
		k = birdSpan(pos, start, end)
	}
	if ls, le, ok := birdLeave(l, next, long, reduce); ok {
		gone = easeOutCubic(birdSpan(pos, ls, le))
	}
	opacity = k * (1 - gone)
	if reduce || gone > 0 {
		dy = 0
		if !reduce {
			blur = 4 * gone
		}
		return opacity, blur, dy, gone
	}
	blur = 9 * (1 - k) * (size / 48)
	dy = 3 * (1 - k)
	return opacity, blur, dy, gone
}

// birdAnswerLook is how the translation shows: how far in, and how far
// right of its place and how blurred while it comes.
type birdAnswerLook struct{ k, x, blur float32 }

// birdAnswerTimes are when l's translation comes in, from 0.4 s after its
// first word, whatever the line's length, and when it goes, 0.4 s after
// the line starts to leave: a second voice, after the first. It came with
// the line still forming. ok is false when it never goes.
func birdAnswerTimes(clock birdClock, l, next *lyrics.Line, long, reduce bool) (in, inEnd, out, outEnd time.Duration, ok bool) {
	dur := 900 * time.Millisecond
	if reduce {
		dur = 300 * time.Millisecond
	}
	in = clock.s + 400*time.Millisecond
	ls, le, ok := birdLeave(l, next, long, reduce)
	return in, in + dur, ls + 400*time.Millisecond, le + 400*time.Millisecond, ok
}

// birdAnswerShown is how l's translation shows at pos.
func birdAnswerShown(clock birdClock, l, next *lyrics.Line, pos time.Duration, reduce, long bool) birdAnswerLook {
	in, inEnd, out, outEnd, leaves := birdAnswerTimes(clock, l, next, long, reduce)
	k := easeOutCubic(birdSpan(pos, in, inEnd))
	gone := float32(0)
	if leaves {
		gone = easeOutCubic(birdSpan(pos, out, outEnd))
	}
	if reduce {
		return birdAnswerLook{k: k * (1 - gone)}
	}
	return birdAnswerLook{k: k * (1 - gone), x: 36 * (1 - k), blur: 1.5*(1-k) + 4*gone}
}

// birdClock is when a line forms: s the first word, e the line's end,
// D how long it condenses, L how early it begins.
type birdClock struct {
	s, e, D, L time.Duration
}

// birdClockAt is when lines[i] forms, by when the line before it ends.
func birdClockAt(lines []lyrics.Line, i int, reduce bool) birdClock {
	since := time.Duration(0)
	if i > 0 {
		since = lines[i-1].End
	}
	return birdClockOf(&lines[i], since, reduce)
}

// birdClockOf is when l forms, since being when the line before it ends: over
// the rest between the two, as long as there is one, so that it is there to
// be read as its first word is sung. It took 0.45 of the line's own length,
// up to 1.8 s, nearly all of it after the first word: a line of 4 s was half
// a mist for its first 0.6 s and came clear at 1.5 s, behind the voice. With
// no rest it forms over the last 0.45 s of the line before, which gives it
// the place.
func birdClockOf(l *lyrics.Line, since time.Duration, reduce bool) birdClock {
	s := l.At
	if len(l.Words) > 0 {
		s = l.Words[0].Start
	}
	const after = 150 * time.Millisecond // the last of the mist, as it is sung
	lead := clampDur(s-since+350*time.Millisecond, 450*time.Millisecond, 1200*time.Millisecond)
	d := lead + after
	if reduce {
		lead, d = 250*time.Millisecond, 300*time.Millisecond
	}
	return birdClock{s: s, e: l.End, D: d, L: lead}
}

func (b birdClock) condense() (start, end time.Duration) {
	start = b.s - b.L
	return start, start + b.D
}

// birdLeave is when l fades out: over the first of a long break, or as the
// next line begins to form. ok is false when it never leaves.
func birdLeave(l, next *lyrics.Line, long, reduce bool) (start, end time.Duration, ok bool) {
	dur := 450 * time.Millisecond
	if reduce {
		dur = 300 * time.Millisecond
	}
	if long {
		start = l.End + 800*time.Millisecond
		if reduce {
			dur = 300 * time.Millisecond
		} else {
			dur = 700 * time.Millisecond
		}
		return start, start + dur, true
	}
	if next == nil {
		return 0, 0, false
	}
	start, _ = birdClockOf(next, l.End, reduce).condense()
	return start, start + dur, true
}

// birdHair is how far the break's hairline has grown, from 0 to 1, and
// whether it is still growing or fading. A short gap has none.
func birdHair(lines []lyrics.Line, cur int, pos time.Duration, reduce bool) (float32, bool) {
	if len(lines) == 0 {
		return 0, false
	}
	if cur < 0 {
		return introHair(pos, birdClockAt(lines, 0, reduce))
	}
	if cur+1 < len(lines) && lines[cur+1].At-lines[cur].End <= 4*time.Second {
		return 0, false
	}
	var next *lyrics.Line
	if cur+1 < len(lines) {
		next = &lines[cur+1]
	}
	return breakHair(&lines[cur], next, pos, reduce)
}

func introHair(pos time.Duration, first birdClock) (float32, bool) {
	growEnd := 800 * time.Millisecond
	g := float32(1)
	moving := false
	if pos < growEnd {
		g = easeOutCubic(float32(pos) / float32(growEnd))
		moving = true
	}
	end, _ := first.condense()
	start := end - 400*time.Millisecond
	if pos >= start {
		g *= 1 - birdSpan(pos, start, end)
		moving = pos < end
	}
	return g, moving
}

func breakHair(l, next *lyrics.Line, pos time.Duration, reduce bool) (float32, bool) {
	_, left, _ := birdLeave(l, nil, true, reduce)
	growStart := left + 400*time.Millisecond
	growEnd := growStart + 800*time.Millisecond
	if pos < growStart {
		return 0, false
	}
	g := float32(1)
	moving := false
	if pos < growEnd {
		g = easeOutCubic(birdSpan(pos, growStart, growEnd))
		moving = true
	}
	if next != nil {
		end, _ := birdClockOf(next, l.End, reduce).condense()
		start := end - 400*time.Millisecond
		if pos >= start {
			g *= 1 - birdSpan(pos, start, end)
			moving = pos < end
		}
	}
	return g, moving
}

// birdNextFrame asks for a frame while 青鸟 is changing, and otherwise
// waits until the next of those moments. A pause asks for nothing.
func (a *app) birdNextFrame(c *ui.Context, lines []lyrics.Line, pos time.Duration, reduce bool) {
	busy, wait := a.birdSchedule(lines, pos, reduce)
	if busy {
		c.AnimationFrame()
		return
	}
	if wait > 0 {
		c.After(wait)
	}
}

func (a *app) birdSchedule(lines []lyrics.Line, pos time.Duration, reduce bool) (busy bool, wait time.Duration) {
	wait = -1
	note := func(t time.Duration) {
		if t <= pos {
			return
		}
		if d := t - pos; wait < 0 || d < wait {
			wait = d
		}
	}
	mark := func(start, end time.Duration) {
		if end <= start {
			return
		}
		if pos >= start && pos < end {
			busy = true
		}
		note(start)
		note(end)
	}
	if len(lines) > 0 && pos < lines[0].At {
		mark(0, 800*time.Millisecond)
		end, _ := birdClockAt(lines, 0, reduce).condense()
		mark(end-400*time.Millisecond, end)
	}
	for i := range lines {
		l := &lines[i]
		clock := birdClockAt(lines, i, reduce)
		cs, ce := clock.condense()
		mark(cs, ce)
		var next *lyrics.Line
		if i+1 < len(lines) {
			next = &lines[i+1]
		}
		long := next == nil || next.At-l.End > 4*time.Second
		if a.lyricTranslation(*l) != "" {
			in, inEnd, out, outEnd, leaves := birdAnswerTimes(clock, l, next, long, reduce)
			mark(in, inEnd)
			if leaves {
				mark(out, outEnd)
			}
		}
		if ls, le, ok := birdLeave(l, next, long, reduce); ok {
			mark(ls, le)
		}
		if long {
			_, left, _ := birdLeave(l, nil, true, reduce)
			gs := left + 400*time.Millisecond
			mark(gs, gs+800*time.Millisecond)
			if next != nil {
				end, _ := birdClockOf(next, l.End, reduce).condense()
				mark(end-400*time.Millisecond, end)
			}
		}
	}
	if wait < 0 {
		wait = 0
	}
	return busy, wait
}

// birdFit sets text in at most two even rows avail wide, broken between
// its phrases, shrinking it as far as half its size until they fit. It
// returns the rows, on lines of their own, the size and letter spacing
// they take, the widest row's width, and whether there are two.
func birdFit(c *ui.Context, text, lang, font string, size, avail float32, cjk bool) (rows string, fit, spacing, width float32, two bool) {
	em := float32(0.01)
	if cjk {
		em = 0.10
	}
	span := func(size float32) ui.Span {
		return ui.Span{Font: font, Size: size, Weight: 400, LetterSpacing: size * em}
	}
	base := size
	tw, _ := c.MeasureText(0, ui.Span{Text: text, Font: font, Size: size, Weight: 400, LetterSpacing: size * em, Lang: lang})
	if tw > avail*2 && tw > 0 {
		size *= max(0.5, avail*2/tw)
	}
	rows, widest := breakRows(c, text, lang, 2, avail, span(size))
	if widest > avail && widest > 0 {
		// Phrases too long to share evenly: smaller, as rows scale with it.
		small := max(size*avail/widest, base*0.5)
		widest *= small / size
		size = small
	}
	return rows, size, size * em, max(min(widest, avail), 1), strings.Contains(rows, "\n")
}

func birdCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

func birdSpan(pos, start, end time.Duration) float32 {
	if end <= start {
		if pos >= end {
			return 1
		}
		return 0
	}
	return clamp01(float32(pos-start) / float32(end-start))
}

func clampDur(d, lo, hi time.Duration) time.Duration {
	if d < lo {
		return lo
	}
	if d > hi {
		return hi
	}
	return d
}

func birdSmooth(t float32) float32 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}
