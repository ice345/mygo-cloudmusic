package player

import (
	"slices"

	"netease-music-mygo/internal/music"
)

// The listener edits the queue as it plays: songs go in after the one
// playing or at the end, come out, and move. Places are in play order, which
// is the queue's own unless it is shuffled: then the queue keeps the order it
// was given in, for when shuffling ends, and only the play order moves.

// Enqueue adds tracks to the queue, after the track playing or at its end,
// and returns how many it added. A track that is there already isn't there
// twice: played next, or played before, it moves; waiting, it stays where it
// is. With nothing in the player, next plays them, and the end leaves them
// ready, paused.
func (p *Player) Enqueue(tracks []music.Track, next bool) int {
	if len(tracks) == 0 {
		return 0
	}
	if p.track == nil || p.at < 0 {
		if next {
			p.PlayQueue(tracks, 0)
			return len(tracks)
		}
		order := make([]int, len(tracks))
		for i := range order {
			order[i] = i
		}
		p.Restore(Session{Queue: slices.Clone(tracks), Order: order, Shuffle: p.shuffle, Repeat: p.repeat})
		return len(tracks)
	}
	var add []music.Track
	for _, t := range tracks {
		same := func(o music.Track) bool { return o.Source == t.Source && o.ID == t.ID }
		if slices.ContainsFunc(add, same) || same(*p.track) {
			continue
		}
		at := slices.IndexFunc(p.order, func(i int) bool { return same(p.queue[i]) })
		if !next && at > p.at {
			continue
		}
		if at >= 0 {
			p.take(at)
		}
		add = append(add, t)
	}
	if len(add) == 0 {
		return 0
	}
	at, place := len(p.order), len(p.queue)
	if next {
		at, place = p.at+1, p.order[p.at]+1
	}
	p.queue = slices.Concat(p.queue[:place], add, p.queue[place:])
	order := make([]int, 0, len(p.queue))
	for _, i := range p.order {
		if i >= place {
			i += len(add)
		}
		order = append(order, i)
	}
	put := make([]int, len(add))
	for i := range put {
		put[i] = place + i
	}
	p.order = slices.Insert(order, at, put...)
	if p.awaiting {
		// A radio at its end, waiting for more: here is more.
		p.awaiting = false
		p.load(p.at + 1)
	}
	p.edited()
	return len(add)
}

// take takes the track at place at in play order, not the one playing, out of
// the queue.
func (p *Player) take(at int) {
	gone := p.order[at]
	p.queue = slices.Concat(p.queue[:gone], p.queue[gone+1:])
	order := make([]int, 0, len(p.order))
	for _, i := range p.order {
		if i == gone {
			continue
		}
		if i > gone {
			i--
		}
		order = append(order, i)
	}
	p.order = order
	if at < p.at {
		p.at--
	}
}

// Remove takes the track at place at in play order out of the queue. The one
// playing gives way to the next, which plays if it did; the last of the queue
// to its first, which plays only if the queue repeats. The only one leaves
// nothing in the player.
func (p *Player) Remove(at int) {
	switch {
	case at < 0 || at >= len(p.order):
		return
	case at != p.at:
		p.take(at)
		p.refill()
	case len(p.order) == 1:
		p.stop()
		p.gen++
		p.endRadio()
		p.queue, p.order, p.at, p.track = nil, nil, -1, nil
		p.playing, p.loading, p.err, p.pending = false, false, "", 0
		p.lyrics, p.lyricsLoaded, p.lyricsFailed = nil, false, false
		p.sync()
		return
	default:
		play := p.playing
		p.take(at)
		if at == len(p.order) {
			at, play = 0, play && p.repeat != RepeatOff
		}
		p.loadSkipping(at, 0, play, 0)
	}
	p.edited()
}

// Move moves the track at place from in play order before the one at to, or
// to the end, if to is as many as there are.
func (p *Player) Move(from, to int) {
	n := len(p.order)
	if from < 0 || from >= n || to < 0 || to > n || to == from || to == from+1 {
		return
	}
	if to > from {
		to--
	}
	playing, moved := -1, p.order[from]
	if p.at >= 0 {
		playing = p.order[p.at]
	}
	p.order = slices.Insert(slices.Delete(slices.Clone(p.order), from, from+1), to, moved)
	p.at = slices.Index(p.order, playing)
	if !p.shuffle {
		queue := make([]music.Track, n)
		for k, i := range p.order {
			queue[k] = p.queue[i]
			p.order[k] = k
		}
		p.queue = queue
	}
	p.edited()
}

// ClearNext takes all but the track playing out of the queue, and ends the
// radio that would add more.
func (p *Player) ClearNext() {
	if p.at < 0 || p.track == nil {
		return
	}
	awaiting := p.awaiting
	p.endRadio()
	p.queue, p.order, p.at = []music.Track{p.queue[p.order[p.at]]}, []int{0}, 0
	if awaiting {
		p.playing = false
	}
	p.edited()
}

// edited tells the app the queue is not what it was, to keep it.
func (p *Player) edited() {
	if p.Changed != nil {
		p.Changed()
	}
}
