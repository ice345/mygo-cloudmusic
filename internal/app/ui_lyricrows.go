package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/linebreak"
	"netease-music-mygo/internal/lyrics"
)

// listBreaks are where the rows of the 歌词 list's lines start, for those
// wider than the list: between phrases, as the stage breaks them, where they
// broke between any two characters, 続 / いていく. They are kept, since the
// list is built again with every word sung.
type listBreaks struct {
	lines  *lyrics.Line // the first, to tell one song's from another's
	n      int
	width  float32
	size   float32
	starts map[int][]int
}

// listRows is how many rows a line of the list has at most; a longer one is
// broken as any text is.
const listRows = 4

// of returns where the rows of lines[i] after its first start in its text.
func (b *listBreaks) of(c *ui.Context, lines []lyrics.Line, i int, st linesStyle) []int {
	if st.phrases <= 0 {
		return nil
	}
	if b.lines != &lines[0] || b.n != len(lines) || b.width != st.phrases || b.size != st.size {
		*b = listBreaks{&lines[0], len(lines), st.phrases, st.size, map[int][]int{}}
	}
	if starts, ok := b.starts[i]; ok {
		return starts
	}
	l := lines[i]
	width := func(s string) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: st.size, Weight: st.weight, LetterSpacing: -0.4, Lang: l.Lang})
		return w
	}
	var starts []int
	if sameText(l) && width(l.Text) > st.phrases {
		starts = linebreak.Starts(linebreak.Phrases(l.Text, l.Lang), listRows, st.phrases, width)
	}
	b.starts[i] = starts
	return starts
}

// sameText reports whether a line's words spell its text, so that a place in
// one is the same place in the other: its rows don't change as it is sung.
func sameText(l lyrics.Line) bool {
	if len(l.Words) == 0 {
		return true
	}
	var b strings.Builder
	for _, w := range l.Words {
		b.WriteString(w.Text)
	}
	return strings.TrimRight(b.String(), " ") == strings.TrimRight(l.Text, " ")
}

// brokenAt is text with a line break before each of starts.
func brokenAt(text string, starts []int) string {
	var b strings.Builder
	for _, r := range chorusRuns([]lyrics.Word{{Text: text}}, starts) {
		b.WriteString(r.text)
	}
	return b.String()
}
