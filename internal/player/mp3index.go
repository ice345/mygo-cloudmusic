package player

import (
	"encoding/binary"
	"math"
	"time"
)

// An MP3 says nothing of its length, and where its frames start only one
// after another. A song from a source comes with its length, at a constant
// bit rate; a file of the listener's may have neither, so its frames are
// counted: all of them, in a file on disk, or as its first one says.

// mp3Step is how many frames apart the index keeps where one starts: from
// there the frames are walked, a few bytes read of each.
const mp3Step = 32

// mp3Index is where the frames of a whole MP3 start.
type mp3Index struct {
	at    []int64 // the byte frame i*mp3Step starts at
	count int64   // the frames in all
	per   int64   // the samples, for each ear, in a frame
}

// indexMP3 walks the frames of the song dl holds whole, from start, or
// returns nil if there are none. It passes over what lies between them, as
// a tag at the end, or bytes gone bad.
func indexMP3(dl *download, start int64) *mp3Index {
	x := &mp3Index{}
	w := window{dl: dl}
	for off := start; ; {
		size := int64(frameSize(w.at(off, 4)))
		if size == 0 {
			next := findFrame(dl, off+1)
			if frameSize(w.at(next, 4)) == 0 {
				break
			}
			off = next
			continue
		}
		if x.count == 0 {
			x.per = frameSamples(w.at(off, 4))
		}
		if off+size > dl.n {
			break // cut short: not a whole frame
		}
		if x.count%mp3Step == 0 {
			x.at = append(x.at, off)
		}
		x.count++
		off += size
	}
	if x.count == 0 {
		return nil
	}
	return x
}

// starts returns the bytes frames i to j start at.
func (x *mp3Index) starts(dl *download, i, j int64) []int64 {
	var out []int64
	w := window{dl: dl}
	off := x.at[i/mp3Step]
	for k := i / mp3Step * mp3Step; k <= j; k++ {
		size := int64(frameSize(w.at(off, 4)))
		if size == 0 {
			// Bytes between two frames, passed over as they were counted.
			off = findFrame(dl, off+1)
			size = int64(frameSize(w.at(off, 4)))
		}
		if k >= i {
			out = append(out, off)
		}
		off += size
	}
	return out
}

// reservoir is how many bytes back an MP3 frame may borrow from: those of
// the frames before it, but for their headers and side information.
const reservoir = 511

// from returns where to decode from for frame i to come out whole, as a
// frame and its byte: the frame before it, whose sound overlaps its own, has
// to have all it borrows from. That is two frames at 128 kbps, and more in
// the quiet of a song of a variable bit rate, whose frames are small.
func (x *mp3Index) from(dl *download, i int64) (frame, off int64) {
	i = min(max(i, 0), x.count-1)
	first := max(0, i-64)
	starts := x.starts(dl, first, i)
	k := max(0, i-1)
	for need := reservoir; need > 0 && k > first; k-- {
		need -= int(starts[k-first]-starts[k-1-first]) - 4 - 32
	}
	if k == 0 {
		return 0, 0 // from the file's start, its tag passed over
	}
	return k, starts[k-first]
}

// frameSamples returns the samples, for each ear, in the frame whose header
// b starts with.
func frameSamples(b []byte) int64 {
	if (b[1]>>3)&3 == 3 {
		return 1152
	}
	return 576 // MPEG 2 and 2.5
}

// mp3Header is what the first frame of an MP3 says of the rest: a Xing,
// Info or VBRI header, which encoders write for just this, or its bit rate.
type mp3Header struct {
	samples int64 // how long the song is, or 0 if it can't tell
	toc     []byte
}

// readMP3Header reads what the frame at start says of a song of size bytes,
// or of 0 if that isn't known.
func readMP3Header(dl *download, start, size int64) mp3Header {
	dl.waitFor(start + 4)
	h := dl.peek(start, 4)
	n := frameSize(h)
	if n == 0 {
		return mp3Header{}
	}
	per := frameSamples(h)
	dl.waitFor(start + int64(n))
	b := dl.peek(start, n)
	if len(b) < n {
		return mp3Header{}
	}
	// The Xing header is where the first granule's sound would start: past
	// the side information, which is shorter for one channel and for MPEG 2.
	at := 4 + 32
	switch mono := b[3]>>6 == 3; {
	case per == 1152 && mono:
		at = 4 + 17
	case per == 576 && !mono:
		at = 4 + 17
	case per == 576:
		at = 4 + 9
	}
	if len(b) >= at+8 && (string(b[at:at+4]) == "Xing" || string(b[at:at+4]) == "Info") {
		flags := binary.BigEndian.Uint32(b[at+4:])
		p := at + 8
		var out mp3Header
		if flags&1 != 0 && len(b) >= p+4 {
			// The header is a frame too, which plays as silence.
			out.samples = (int64(binary.BigEndian.Uint32(b[p:])) + 1) * per
			p += 4
		}
		if flags&2 != 0 {
			p += 4
		}
		// At a constant bit rate, which Info says, bytes and time are in
		// proportion, closer than a table of a hundred points says.
		if flags&4 != 0 && len(b) >= p+100 && string(b[at:at+4]) == "Xing" {
			out.toc = b[p : p+100]
		}
		if out.samples > 0 {
			return out
		}
	}
	if const32 := 4 + 32; len(b) >= const32+18 && string(b[const32:const32+4]) == "VBRI" {
		return mp3Header{samples: int64(binary.BigEndian.Uint32(b[const32+14:])) * per}
	}
	if size > start {
		return mp3Header{samples: int64(math.Round(float64(size-start) / float64(n) * float64(per)))}
	}
	return mp3Header{}
}

// byteAt returns how far into the song's bytes the share t of its time is,
// both from 0 to 1: as its table of a hundred points says, if it has one,
// or the same.
func (h mp3Header) byteAt(t float64) float64 {
	if len(h.toc) != 100 {
		return t
	}
	p := min(max(t, 0), 1) * 100
	i := min(int(p), 99)
	from, to := float64(h.toc[i]), 256.0
	if i < 99 {
		to = float64(h.toc[i+1])
	}
	return (from + (to-from)*(p-float64(i))) / 256
}

// MP3Length returns how long the MP3 at path is by what its first frame says,
// without reading the rest, or 0 if it can't tell: enough for a list, until
// it plays and its frames are counted.
func MP3Length(path string) time.Duration {
	dl, err := openFile(path)
	if err != nil {
		return 0
	}
	defer dl.Close()
	start := findFrame(dl, id3Size(dl))
	h := dl.peek(start, 4)
	if frameSize(h) == 0 {
		return 0
	}
	rate := rates[(h[2]>>2)&3]
	switch (h[1] >> 3) & 3 {
	case 2:
		rate /= 2
	case 0:
		rate /= 4
	}
	samples := readMP3Header(dl, start, dl.size).samples
	return time.Duration(float64(samples) / float64(rate) * float64(time.Second))
}
