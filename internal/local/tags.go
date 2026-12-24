package local

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/unicode"
)

// tags is what an audio file says of itself.
type tags struct {
	title, album, albumArtist string
	artists                   []string
	disc, place               int // where it is in its album, from 1, or 0
	length                    time.Duration
	quality                   string // lossless or hires, if it is
	lyrics                    string // timed, as LRC
	picture                   picture
}

// picture is where a file's cover is in it: size bytes at off, or in data
// where they can't be read as they lie. Listing a folder reads none of them.
type picture struct {
	off, size int64
	front     bool // it says it is the front cover
	data      []byte
}

// maxPicture and maxText are the most a picture and a text may take: a file
// may say anything.
const (
	maxPicture = 32 << 20
	maxText    = 4 << 20
)

func (p picture) read(path string) ([]byte, error) {
	if p.data != nil {
		return p.data, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, p.size)
	_, err = f.ReadAt(b, p.off)
	return b, err
}

// add takes a picture, unless there is one already and it isn't the front
// cover while the new one is.
func (t *tags) add(p picture) {
	if p.size > 0 && p.size <= maxPicture && (t.picture.size == 0 || p.front && !t.picture.front) {
		t.picture = p
	}
}

// words takes lyrics, if they are timed.
func (t *tags) words(s string) {
	if t.lyrics == "" && timed(s) {
		t.lyrics = s
	}
}

// timed reports whether s has a line timed as LRC times it, [mm:ss.
func timed(s string) bool {
	for line := range strings.Lines(s) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "[")
		if n := digits(rest); ok && n > 0 && len(rest) > n+1 && rest[n] == ':' && digits(rest[n+1:]) > 0 {
			return true
		}
	}
	return false
}

// file is a file to read tags from.
type file struct {
	r    io.ReaderAt
	size int64
}

// at returns the n bytes at off, or nil if they aren't all there.
func (f file) at(off, n int64) []byte {
	if off < 0 || n < 0 || off > f.size-n {
		return nil
	}
	b := make([]byte, n)
	if _, err := f.r.ReadAt(b, off); err != nil && !errors.Is(err, io.EOF) {
		return nil
	}
	return b
}

// readTags reads what the file at path says of itself. What it can't tell it
// leaves out: the error is that it can't be read.
func readTags(path string) (tags, error) {
	var t tags
	o, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer o.Close()
	info, err := o.Stat()
	if err != nil {
		return t, err
	}
	f := file{o, info.Size()}
	audio := t.id3(f, 0) // before an MP3, and some FLACs and AACs
	switch head := f.at(audio, 12); {
	case len(head) < 12:
	case string(head[:4]) == "fLaC":
		t.flac(f, audio+4)
	case string(head[:4]) == "OggS":
		t.ogg(f)
	case string(head[4:8]) == "ftyp":
		t.mp4(f, 0, f.size, 0)
	case string(head[:4]) == "RIFF" && string(head[8:]) == "WAVE":
		t.wav(f)
	case strings.EqualFold(filepath.Ext(path), ".mp3"):
		if t.title == "" {
			t.id3v1(f)
		}
		t.length = mp3Length(path)
	}
	return t, nil
}

// number reads the 3 of 3 or 3/12.
func number(s string) int {
	s = strings.TrimSpace(s)
	n, _ := strconv.Atoi(s[:digits(s)])
	return n
}

// names splits a text that names several, as one with a separator between
// them does. A slash is in some names, AC/DC's, and splits none.
func names(s string) []string {
	var out []string
	for _, n := range strings.FieldsFunc(s, func(r rune) bool { return r == 0 || r == ';' || r == '；' }) {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// synchsafe reads a number of seven bits a byte.
func synchsafe(b []byte) int64 {
	return int64(b[0]&0x7f)<<21 | int64(b[1]&0x7f)<<14 | int64(b[2]&0x7f)<<7 | int64(b[3]&0x7f)
}

// id3 reads the ID3v2 tag at off, and returns where what comes after starts.
func (t *tags) id3(f file, off int64) (end int64) {
	h := f.at(off, 10)
	if h == nil || string(h[:3]) != "ID3" || h[3] < 2 || h[3] > 4 {
		return off
	}
	version, flags := h[3], h[5]
	base, size := off+10, synchsafe(h[6:])
	end = min(base+size, f.size)
	src, whole := f, []byte(nil)
	if flags&0x80 != 0 && version < 4 {
		// Every 0xff has a 0 after it that isn't there: read it without.
		b := f.at(base, min(end-base, maxPicture))
		whole = resync(b)
		src, base = file{bytes.NewReader(whole), int64(len(whole))}, 0
	}
	pos, stop := base, base+(end-off-10)
	if whole != nil {
		stop = int64(len(whole))
	}
	if flags&0x40 != 0 && version > 2 {
		if b := src.at(pos, 4); b != nil && version == 3 {
			pos += 4 + int64(binary.BigEndian.Uint32(b))
		} else if b != nil {
			pos += synchsafe(b)
		}
	}
	head, idLen := int64(10), 4
	if version == 2 {
		head, idLen = 6, 3
	}
	for pos+head <= stop {
		h := src.at(pos, head)
		if h == nil || !frameID(h[:idLen]) {
			break
		}
		id, n, skip, unsync := string(h[:idLen]), int64(0), int64(0), false
		switch version {
		case 2:
			n = int64(h[3])<<16 | int64(h[4])<<8 | int64(h[5])
		case 3:
			n = int64(binary.BigEndian.Uint32(h[4:]))
			if h[9]&0xc0 != 0 { // compressed, or encrypted
				pos += head + n
				continue
			}
			if h[9]&0x20 != 0 {
				skip = 1
			}
		default:
			n = synchsafe(h[4:])
			// iTunes wrote the size as version 3 does, for years.
			if plain := int64(binary.BigEndian.Uint32(h[4:])); plain != n && !t.follows(src, pos+head+n, stop) && t.follows(src, pos+head+plain, stop) {
				n = plain
			}
			if h[9]&0x0c != 0 {
				pos += head + n
				continue
			}
			if h[9]&0x40 != 0 {
				skip++
			}
			if h[9]&0x01 != 0 {
				skip += 4
			}
			unsync = h[9]&0x02 != 0 || flags&0x80 != 0
		}
		if n > stop-pos-head {
			break
		}
		t.frame(src, id, pos+head+skip, n-skip, whole != nil, unsync)
		pos += head + n
	}
	return end
}

// follows reports whether a frame starts at pos, or the tag ends there.
func (*tags) follows(f file, pos, stop int64) bool {
	if pos >= stop {
		return pos == stop
	}
	b := f.at(pos, min(4, stop-pos))
	return b != nil && (len(b) < 4 || frameID(b) || bytes.Equal(b, make([]byte, len(b))))
}

func frameID(b []byte) bool {
	for _, c := range b {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func resync(b []byte) []byte { return bytes.ReplaceAll(b, []byte{0xff, 0}, []byte{0xff}) }

// frame reads one frame of an ID3v2 tag, its n bytes at off of f. copied says
// f isn't the file itself, and unsync that the frame was unsynchronised.
func (t *tags) frame(f file, id string, off, n int64, copied, unsync bool) {
	if n <= 1 {
		return
	}
	load := func(limit int64) []byte {
		if n > limit {
			return nil
		}
		b := f.at(off, n)
		if unsync {
			b = resync(b)
		}
		return b
	}
	text := func() string {
		b := load(maxText)
		if len(b) < 2 {
			return ""
		}
		return strings.TrimSpace(strings.TrimRight(id3Text(b[0], b[1:]), "\x00"))
	}
	switch id {
	case "TIT2", "TT2":
		t.title = text()
	case "TPE1", "TP1":
		t.artists = names(text())
	case "TPE2", "TP2":
		t.albumArtist = text()
	case "TALB", "TAL":
		t.album = text()
	case "TRCK", "TRK":
		t.place = number(text())
	case "TPOS", "TPA":
		t.disc = number(text())
	case "USLT", "ULT":
		// Its encoding, its language, what it is, and the words.
		if b := load(maxText); len(b) > 4 {
			if _, words, ok := cutText(b[0], b[4:]); ok {
				t.words(id3Text(b[0], words))
			}
		}
	case "APIC", "PIC":
		// Its encoding, its type, what kind it is, what it is, and the
		// picture: the head of it says where that starts.
		b := f.at(off, min(n, 4096))
		if unsync {
			b = load(maxPicture)
		}
		if len(b) < 6 {
			return
		}
		rest := b[4:] // JPG
		if id == "APIC" {
			var ok bool
			if _, rest, ok = bytes.Cut(b[1:], []byte{0}); !ok || len(rest) < 2 {
				return
			}
		}
		kind := rest[0]
		_, data, ok := cutText(b[0], rest[1:])
		if !ok {
			return
		}
		head := int64(len(b) - len(data))
		p := picture{off: off + head, size: n - head, front: kind == 3}
		switch {
		case unsync:
			p.data, p.size = data, int64(len(data))
		case copied:
			if p.size > 0 && p.size <= maxPicture {
				p.data = f.at(p.off, p.size)
			}
		}
		t.add(p)
	}
}

// id3Text decodes a text of a tag, in the encoding it says.
func id3Text(encoding byte, b []byte) string {
	switch encoding {
	case 1:
		return decodeUTF16(b, unicode.LittleEndian)
	case 2:
		return decodeUTF16(b, unicode.BigEndian)
	case 3:
		return strings.ToValidUTF8(string(b), "")
	}
	return decodeLatin1(b)
}

// cutText cuts b after the first text in it, which a zero ends, of two bytes
// in UTF-16.
func cutText(encoding byte, b []byte) (text, rest []byte, ok bool) {
	if encoding != 1 && encoding != 2 {
		return bytes.Cut(b, []byte{0})
	}
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 && b[i+1] == 0 {
			return b[:i], b[i+2:], true
		}
	}
	return b, nil, false
}

// id3v1 reads the tag of 128 bytes at the end of an old MP3.
func (t *tags) id3v1(f file) {
	b := f.at(f.size-128, 128)
	if b == nil || string(b[:3]) != "TAG" {
		return
	}
	field := func(from, to int) string {
		s, _, _ := bytes.Cut(b[from:to], []byte{0})
		return strings.TrimSpace(decodeLatin1(s))
	}
	t.title, t.album = field(3, 33), field(63, 93)
	if len(t.artists) == 0 {
		t.artists = names(field(33, 63))
	}
	if b[125] == 0 && t.place == 0 {
		t.place = int(b[126])
	}
}

// flac reads a FLAC's blocks, from off.
func (t *tags) flac(f file, off int64) {
	for last := false; !last; {
		h := f.at(off, 4)
		if h == nil {
			return
		}
		last = h[0]&0x80 != 0
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		off += 4
		switch h[0] & 0x7f {
		case 0:
			if b := f.at(off, 18); b != nil {
				// 20 bits of rate, 3 of channels, 5 of depth, 36 of samples.
				v := binary.BigEndian.Uint64(b[10:])
				t.lasts(int64(v&(1<<36-1)), int64(v>>44))
				t.lossless(int64(v>>44), int64(v>>36&31)+1)
			}
		case 4:
			if n <= maxText {
				t.comments(f.at(off, n))
			}
		case 6:
			t.flacPicture(f, off, n)
		}
		off += n
	}
}

// lasts sets the length to samples at rate a second.
func (t *tags) lasts(samples, rate int64) {
	if samples > 0 && rate > 0 {
		t.length = time.Duration(float64(samples) / float64(rate) * float64(time.Second))
	}
}

// lossless takes the quality of a song that is, at rate a second, of bits.
func (t *tags) lossless(rate, bits int64) {
	t.quality = "lossless"
	if rate > 48000 || bits > 16 {
		t.quality = "hires"
	}
}

// flacPicture reads where the picture of a FLAC's picture block is.
func (t *tags) flacPicture(f file, off, n int64) {
	end := off + n
	number := func() int64 {
		b := f.at(off, 4)
		off += 4
		if b == nil || off > end {
			return -1
		}
		return int64(binary.BigEndian.Uint32(b))
	}
	kind := number()
	for range 2 { // its type, and what it is
		size := number()
		if size < 0 || size > end-off {
			return
		}
		off += size
	}
	off += 16 // its size and colors
	if size := number(); size > 0 && size <= end-off {
		t.add(picture{off: off, size: size, front: kind == 3})
	}
}

// comments reads Vorbis comments: who wrote them, then each as KEY=value.
func (t *tags) comments(b []byte) {
	next := func() ([]byte, bool) {
		if len(b) < 4 {
			return nil, false
		}
		n := binary.LittleEndian.Uint32(b)
		if uint64(n) > uint64(len(b)-4) {
			return nil, false
		}
		v := b[4 : 4+n]
		b = b[4+n:]
		return v, true
	}
	if _, ok := next(); !ok || len(b) < 4 {
		return
	}
	b = b[4:] // how many there are
	var artists []string
	for {
		c, ok := next()
		if !ok {
			break
		}
		key, v, _ := strings.Cut(string(c), "=")
		v = strings.TrimSpace(strings.ToValidUTF8(v, ""))
		switch strings.ToUpper(key) {
		case "TITLE":
			t.title = v
		case "ARTIST":
			artists = append(artists, names(v)...)
		case "ALBUM":
			t.album = v
		case "ALBUMARTIST", "ALBUM ARTIST":
			t.albumArtist = v
		case "TRACKNUMBER":
			t.place = number(v)
		case "DISCNUMBER":
			t.disc = number(v)
		case "LYRICS", "SYNCEDLYRICS", "UNSYNCEDLYRICS":
			t.words(v)
		case "METADATA_BLOCK_PICTURE":
			if p, err := base64.StdEncoding.DecodeString(v); err == nil {
				in := tags{}
				in.flacPicture(file{bytes.NewReader(p), int64(len(p))}, 0, int64(len(p)))
				if at := in.picture; at.size > 0 {
					at.data = p[at.off : at.off+at.size]
					t.add(at)
				}
			}
		}
	}
	if artists != nil {
		t.artists = artists
	}
}

// ogg reads an Ogg Vorbis's comments, the second packet of it, and its
// length, which its last page says.
func (t *tags) ogg(f file) {
	var packets [][]byte
	var packet []byte
	serial := []byte(nil)
	for off := int64(0); len(packets) < 2; {
		h := f.at(off, 27)
		if h == nil || string(h[:4]) != "OggS" {
			return
		}
		lacing := f.at(off+27, int64(h[26]))
		size := int64(0)
		for _, n := range lacing {
			size += int64(n)
		}
		body := f.at(off+27+int64(h[26]), size)
		if lacing == nil || body == nil || len(packet) > maxPicture {
			return
		}
		off += 27 + int64(h[26]) + size
		if serial == nil {
			serial = h[14:18]
		} else if !bytes.Equal(serial, h[14:18]) {
			continue // of another stream
		}
		for _, n := range lacing {
			packet = append(packet, body[:n]...)
			body = body[n:]
			if n < 255 {
				packets, packet = append(packets, packet), nil
			}
		}
	}
	ident, comments := packets[0], packets[1]
	if len(ident) < 16 || string(ident[:7]) != "\x01vorbis" || len(comments) < 7 || string(comments[:7]) != "\x03vorbis" {
		return
	}
	t.comments(comments[7:])
	n := min(f.size, 128<<10)
	tail := f.at(f.size-n, n)
	for at := bytes.LastIndex(tail, []byte("OggS")); at >= 0; at = bytes.LastIndex(tail[:at], []byte("OggS")) {
		if len(tail)-at >= 27 && bytes.Equal(tail[at+14:at+18], serial) {
			t.lasts(int64(binary.LittleEndian.Uint64(tail[at+6:])), int64(binary.LittleEndian.Uint32(ident[12:])))
			return
		}
	}
}

// mp4 reads the boxes of an MP4 between off and end that say what it is.
func (t *tags) mp4(f file, off, end int64, depth int) {
	for off+8 <= end && depth < 8 {
		h := f.at(off, 8)
		if h == nil {
			return
		}
		size, head := int64(binary.BigEndian.Uint32(h)), int64(8)
		switch size {
		case 0:
			size = end - off
		case 1:
			b := f.at(off+8, 8)
			if b == nil {
				return
			}
			size, head = int64(binary.BigEndian.Uint64(b)), 16
		}
		if size < head || size > end-off {
			return
		}
		body, stop := off+head, off+size
		switch id := string(h[4:]); id {
		case "moov", "udta", "ilst", "trak", "mdia", "minf", "stbl":
			t.mp4(f, body, stop, depth+1)
		case "stsd":
			if b := f.at(body, 16); b != nil && (string(b[12:]) == "alac" || string(b[12:]) == "fLaC") {
				t.quality = "lossless"
			}
		case "meta":
			t.mp4(f, body+4, stop, depth+1)
		case "mvhd":
			if b := f.at(body, 32); b != nil && b[0] == 1 {
				t.lasts(int64(binary.BigEndian.Uint64(b[24:])), int64(binary.BigEndian.Uint32(b[20:])))
			} else if b != nil {
				t.lasts(int64(binary.BigEndian.Uint32(b[16:])), int64(binary.BigEndian.Uint32(b[12:])))
			}
		case "\xa9nam", "\xa9ART", "aART", "\xa9alb", "\xa9lyr", "trkn", "disk", "covr":
			// Its value is in a data box: what it is, then itself.
			if b := f.at(body, 16); b != nil && string(b[4:8]) == "data" {
				n := min(int64(binary.BigEndian.Uint32(b)), stop-body) - 16
				t.item(f, id, body+16, n)
			}
		}
		off = stop
	}
}

// item reads a value of an MP4's list, its n bytes at off.
func (t *tags) item(f file, id string, off, n int64) {
	if id == "covr" {
		t.add(picture{off: off, size: n, front: true})
		return
	}
	if n <= 0 || n > maxText {
		return
	}
	b := f.at(off, n)
	text := strings.TrimSpace(strings.ToValidUTF8(string(b), ""))
	switch id {
	case "\xa9nam":
		t.title = text
	case "\xa9ART":
		t.artists = names(text)
	case "aART":
		t.albumArtist = text
	case "\xa9alb":
		t.album = text
	case "\xa9lyr":
		t.words(text)
	case "trkn", "disk":
		if len(b) >= 4 {
			at := int(binary.BigEndian.Uint16(b[2:]))
			if id == "disk" {
				t.disc = at
			} else {
				t.place = at
			}
		}
	}
}

// wav reads a WAV's chunks: how long it is, and its tags, an ID3v2's or a
// list of INFO.
func (t *tags) wav(f file) {
	rate := int64(0) // bytes a second
	for off := int64(12); off+8 <= f.size; {
		h := f.at(off, 8)
		if h == nil {
			return
		}
		n, body := int64(binary.LittleEndian.Uint32(h[4:])), off+8
		switch string(h[:4]) {
		case "fmt ":
			if b := f.at(body, 16); b != nil {
				rate = int64(binary.LittleEndian.Uint32(b[8:]))
				t.lossless(int64(binary.LittleEndian.Uint32(b[4:])), int64(binary.LittleEndian.Uint16(b[14:])))
			}
		case "data":
			t.lasts(min(n, f.size-body), rate)
		case "id3 ", "ID3 ":
			t.id3(f, body)
		case "LIST":
			if n <= maxText {
				t.riffInfo(f.at(body, n))
			}
		}
		off = body + n + n&1
	}
}

func (t *tags) riffInfo(b []byte) {
	if len(b) < 4 || string(b[:4]) != "INFO" {
		return
	}
	for b = b[4:]; len(b) >= 8; {
		n := int(binary.LittleEndian.Uint32(b[4:]))
		if n < 0 || n > len(b)-8 {
			return
		}
		raw, _, _ := bytes.Cut(b[8:8+n], []byte{0})
		text := strings.TrimSpace(decodeLatin1(raw))
		switch id := string(b[:4]); {
		case id == "INAM" && t.title == "":
			t.title = text
		case id == "IART" && len(t.artists) == 0:
			t.artists = names(text)
		case id == "IPRD" && t.album == "":
			t.album = text
		}
		b = b[min(len(b), 8+n+n&1):]
	}
}
