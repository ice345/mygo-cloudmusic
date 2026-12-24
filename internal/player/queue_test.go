package player

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"netease-music-mygo/internal/music"
)

// upNext is the IDs of the queue in play order, the one playing in brackets.
func upNext(p *Player) string {
	var ids []string
	for k, i := range p.order {
		id := p.queue[i].ID
		if k == p.at {
			id = "[" + id + "]"
		}
		ids = append(ids, id)
	}
	return strings.Join(ids, " ")
}

func songs(ids ...string) []music.Track {
	var tracks []music.Track
	for _, id := range ids {
		tracks = append(tracks, music.Track{ID: id, Source: "fake"})
	}
	return tracks
}

// Whatever the listener does to the queue, shuffled or not, each track is in
// the play order once, where they put it, and what plays plays on.
func TestQueueEditsKeepItsOrder(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		p := &Player{at: -1}
		p.Cue(songs("0", "1", "2", "3", "4"))
		p.at = rnd.IntN(5)
		cur := p.queue[p.at]
		p.track = &cur
		want := []string{"0", "1", "2", "3", "4"}
		for step := range 12 {
			at := slices.Index(want, cur.ID)
			i, j, id := rnd.IntN(len(want)), rnd.IntN(len(want)+1), fmt.Sprint(rnd.IntN(12))
			old := slices.Index(want, id)
			what := ""
			switch op := rnd.IntN(5); op {
			case 0, 1:
				next := op == 0
				what = fmt.Sprintf("%s in, next %v", id, next)
				p.Enqueue(songs(id), next)
				if id == cur.ID || !next && old > at {
					break
				}
				if old >= 0 {
					want = slices.Delete(want, old, old+1)
				}
				to := len(want)
				if next {
					to = slices.Index(want, cur.ID) + 1
				}
				want = slices.Insert(want, to, id)
			case 2:
				if i != at {
					what = fmt.Sprintf("%d out", i)
					p.Remove(i)
					want = slices.Delete(want, i, i+1)
				}
			case 3:
				what = fmt.Sprintf("%d before %d", i, j)
				p.Move(i, j)
				moved := want[i]
				want[i] = ""
				want = slices.Insert(want, j, moved)
				want = slices.DeleteFunc(want, func(s string) bool { return s == "" })
			case 4:
				what = "shuffle"
				p.ToggleShuffle()
				want = want[:0:0]
				for _, i := range p.order {
					want = append(want, p.queue[i].ID)
				}
			}
			shown := strings.Join(want, " ")
			if got := strings.NewReplacer("[", "", "]", "").Replace(upNext(p)); got != shown {
				t.Fatalf("step %d, %s: %s, want %s", step, what, got, shown)
			}
			if p.queue[p.order[p.at]].ID != cur.ID {
				t.Fatalf("step %d, %s: %s, not at %s", step, what, upNext(p), cur.ID)
			}
			if !p.shuffle && !slices.IsSorted(p.order) {
				t.Fatalf("step %d, %s: in order, but %v", step, what, p.order)
			}
		}
	}
}

// A song played next while the queue is shuffled is still after the one it
// was put after once shuffling ends.
func TestPlayedNextStaysThereUnshuffled(t *testing.T) {
	p := &Player{at: -1}
	p.Cue(songs("1", "2", "3", "4", "5"))
	p.at, p.track = 2, &p.queue[2]
	p.ToggleShuffle()
	p.Enqueue(songs("new"), true)
	p.ToggleShuffle()
	if got := upNext(p); got != "1 2 [3] new 4 5" {
		t.Errorf("%s", got)
	}
}

// Taking out the song playing plays the one after it, or, the last, leaves
// the first ready, as at the queue's end; the only one leaves nothing.
func TestRemovingWhatPlays(t *testing.T) {
	p, settle, _ := offline(t, func(string, string) (*music.Stream, error) { return nil, dialError() })
	p.load(1)
	p.Remove(1)
	if got := upNext(p); got != "1 [3]" || !p.Playing() || p.Current().ID != "3" {
		t.Fatalf("%s, playing %v", got, p.Playing())
	}
	p.Remove(1)
	if got := upNext(p); got != "[1]" || p.Playing() {
		t.Fatalf("the last out: %s, playing %v", got, p.Playing())
	}
	settle()
	p.Remove(0)
	if _, ok := p.Session(); ok || p.Current() != nil || p.Loading() || len(p.Queue()) != 0 {
		t.Fatalf("the only one out: %s, %+v", upNext(p), p.Current())
	}
	p.Enqueue(songs("9"), false)
	if got := upNext(p); got != "[9]" || p.Playing() {
		t.Errorf("into an empty player: %s, playing %v", got, p.Playing())
	}
}

// A song that turns out not to play gives way to the one after it as the
// queue is by then, not as it was when the song began to load.
func TestSkipsToWhatIsNextByThen(t *testing.T) {
	asked := make(chan bool)
	p, settle, _ := offline(t, func(id, _ string) (*music.Stream, error) {
		if id == "2" {
			<-asked
			return nil, music.ErrUnavailable
		}
		return nil, dialError()
	})
	p.load(1)
	p.Remove(0) // before it, so that all after move up
	p.Enqueue(songs("new"), true)
	close(asked)
	settle()
	if p.Current().ID != "new" {
		t.Errorf("went on to %s of %s", p.Current().ID, upNext(p))
	}
}

// Clearing what waits ends the radio that would add more, and a song added
// while a radio waits for more plays.
func TestQueueEditsOnARadio(t *testing.T) {
	p, _, _ := offline(t, func(string, string) (*music.Stream, error) { return nil, errors.New("x") })
	p.Cue(songs("1", "2", "3"))
	p.at, p.track = 2, &p.queue[2]
	p.AttachRadio("fm", func(func([]music.Track)) {})
	p.awaitFeed()
	p.Enqueue(songs("4"), false)
	if p.Current().ID != "4" || p.awaiting {
		t.Errorf("waiting for more, plays %s of %s", p.Current().ID, upNext(p))
	}
	p.ClearNext()
	if got := upNext(p); got != "[4]" || p.Radio() != "" {
		t.Errorf("cleared: %s, radio %q", got, p.Radio())
	}
}
