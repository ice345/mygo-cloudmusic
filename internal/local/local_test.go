package local

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"netease-music-mygo/internal/music"
)

const words = "[00:00.10]故事的小黄花\n[00:00.30]从出生那年就飘着"

// Every format that plays says its title, artists, album, place in it, length,
// quality and timed lyrics, and gives its cover, as ffmpeg writes them.
func TestReadEveryFormat(t *testing.T) {
	music.Embedded = Cover
	defer func() { music.Embedded = nil }()
	for _, c := range []struct {
		file, quality         string
		cover, lyrics, albums bool
	}{
		{"v23.mp3", "standard", true, false, true},
		{"v24.mp3", "standard", true, false, true},
		{"a.flac", "lossless", true, true, true},
		{"a.ogg", "standard", false, true, true},
		{"a.m4a", "standard", true, true, true},
		{"alac.m4a", "lossless", false, false, true},
		{"a.wav", "lossless", false, false, false},
	} {
		path, _ := filepath.Abs(filepath.Join("testdata", c.file))
		s := read(path)
		tr := s.track
		if tr.Name != "晴天" || tr.Album.Name != "叶惠美" || tr.ArtistNames() != "周杰伦, 五月天" {
			t.Errorf("%s: %q by %q on %q", c.file, tr.Name, tr.ArtistNames(), tr.Album.Name)
		}
		if c.albums && (s.place != 3 || s.disc != 2 || len(tr.Album.Artists) != 1 || tr.Album.Artists[0].Name != "周杰伦") {
			t.Errorf("%s: at %d-%d, album by %v", c.file, s.disc, s.place, tr.Album.Artists)
		}
		// An MP3 is padded to whole frames, and by its encoder.
		if d := tr.Length(); d < 490*time.Millisecond || d > 650*time.Millisecond {
			t.Errorf("%s: %v long", c.file, d)
		}
		st, err := Source{}.Stream(path, "hires")
		if err != nil || st.Quality != c.quality {
			t.Errorf("%s: streams as %+v, %v", c.file, st, err)
		}
		if c.cover {
			b, err := music.Fetch(tr.Album.ImageURL)
			if err != nil {
				t.Errorf("%s: its cover: %v", c.file, err)
			} else if img, _, err := image.Decode(bytes.NewReader(b)); err != nil || img.Bounds().Dx() != 32 {
				t.Errorf("%s: its cover does not decode: %v", c.file, err)
			}
		} else if tr.Album.ImageURL != "" {
			t.Errorf("%s: a cover, %s", c.file, tr.Album.ImageURL)
		}
		if l, err := (Source{}).Lyrics(path); err != nil || (l.LRC == words) != c.lyrics {
			t.Errorf("%s: lyrics %+v, %v", c.file, l, err)
		}
	}
}

// id3 is an ID3v2 tag of version, its frames an ID and a body each.
func id3(version, flags byte, frames ...[2]string) []byte {
	var b []byte
	for _, f := range frames {
		n := len(f[1])
		if version == 4 {
			b = append(b, f[0]...)
			b = append(b, byte(n>>21&0x7f), byte(n>>14&0x7f), byte(n>>7&0x7f), byte(n&0x7f), 0, 0)
		} else {
			b = append(b, f[0]...)
			b = binary.BigEndian.AppendUint32(b, uint32(n))
			b = append(b, 0, 0)
		}
		b = append(b, f[1]...)
	}
	if flags&0x80 != 0 {
		b = bytes.ReplaceAll(b, []byte{0xff}, []byte{0xff, 0})
	}
	n := len(b)
	return append([]byte{'I', 'D', '3', version, 0, flags, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}, b...)
}

// put writes a file in a folder of the test's, and returns its path.
func put(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A Chinese title in GBK under a tag that says Latin-1, as most old MP3s'
// are, reads as Chinese, and an accented Latin one stays as it is.
func TestTitlesInGBK(t *testing.T) {
	dir := t.TempDir()
	for _, title := range []string{"晴天", "七里香 (Live)", "Beyoncé", "Motörhead", "Café del Mar", "Sigur Rós"} {
		b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(title))
		if err != nil || !strings.ContainsAny(title, "晴香") {
			b = nil
			for _, r := range title {
				b = append(b, byte(r))
			}
		}
		if got := read(put(t, dir, "a.mp3", id3(3, 0, [2]string{"TIT2", "\x00" + string(b)}))).track.Name; got != title {
			t.Errorf("%q reads as %q", title, got)
		}
	}
}

// A tag's odd shapes read all the same: unsynchronised, as old players
// needed, its sizes written as iTunes did, and its text in UTF-16.
func TestOddTags(t *testing.T) {
	dir := t.TempDir()
	utf16 := "\x01\xff\xfe\x74\x66\x29\x59" // 晴天
	long := "\x03" + strings.Repeat("x", 200)
	itunes := id3(3, 0, [2]string{"TALB", long}, [2]string{"TIT2", "\x03晴天"})
	itunes[3] = 4
	for name, b := range map[string][]byte{
		"utf16.mp3":  id3(3, 0, [2]string{"TIT2", utf16}),
		"unsync.mp3": id3(3, 0x80, [2]string{"TIT2", utf16}),
		"itunes.mp3": itunes,
	} {
		if got := read(put(t, dir, name, b)).track.Name; got != "晴天" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// A file with no tags is called by its name, 歌手 - 歌名 taken apart, but not a
// number before the title.
func TestNamedByTheFile(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string][2]string{
		"周杰伦 - 晴天.mp3":    {"晴天", "周杰伦"},
		"01 - 晴天.mp3":     {"01 - 晴天", ""},
		"a recording.mp3": {"a recording", ""},
	} {
		tr := read(put(t, dir, name, []byte("nothing"))).track
		if tr.Name != want[0] || tr.ArtistNames() != want[1] {
			t.Errorf("%s: %q by %q", name, tr.Name, tr.ArtistNames())
		}
	}
}

// Lyrics come from the .lrc beside a song before the song's own, whether it is
// in UTF-8 or in GBK, and words that aren't timed are none.
func TestLyricsBeside(t *testing.T) {
	dir := t.TempDir()
	flac, err := os.ReadFile("testdata/a.flac")
	if err != nil {
		t.Fatal(err)
	}
	path := put(t, dir, "a.flac", flac)
	want := "[00:01.00]雨下整夜"
	gbk, _ := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(want))
	for _, b := range [][]byte{[]byte(want), []byte("\ufeff" + want), gbk} {
		put(t, dir, "a.lrc", b)
		if l, err := (Source{}).Lyrics(path); err != nil || l.LRC != want {
			t.Errorf("%q reads as %+v, %v", b, l, err)
		}
	}
	plain := put(t, dir, "b.mp3", id3(3, 0, [2]string{"USLT", "\x03eng\x00just the words\nof it"}))
	if l, err := (Source{}).Lyrics(plain); err != nil || l.LRC != "" {
		t.Errorf("untimed words: %+v, %v", l, err)
	}
}

// Opening a folder queues its songs in the order it lists them, 2 before 10,
// those below it too, or as their album has them; leaves out what doesn't
// play and what is hidden; and a file given twice is one song.
func TestOpenAFolder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"10.mp3", "2.mp3", "1.mp3", "notes.txt", ".hidden.mp3", ".git/x.mp3", "more/3.mp3"} {
		put(t, dir, name, []byte("x"))
	}
	tagged := func(place string) []byte {
		return id3(4, 0, [2]string{"TALB", "\x03叶惠美"}, [2]string{"TRCK", "\x03" + place})
	}
	put(t, dir, "album/a.mp3", tagged("2/2"))
	put(t, dir, "album/b.mp3", tagged("1/2"))
	var got []string
	for _, tr := range Open([]string{filepath.Join(dir, "1.mp3"), dir}) {
		rel, _ := filepath.Rel(dir, tr.ID)
		got = append(got, filepath.ToSlash(rel))
	}
	if want := []string{"1.mp3", "2.mp3", "10.mp3", "album/b.mp3", "album/a.mp3", "more/3.mp3"}; !slices.Equal(got, want) {
		t.Errorf("queued %v, want %v", got, want)
	}
}

// The cover beside a song that has none of its own is its album's.
func TestCoverBeside(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "folder.jpg", nil)
	want := put(t, dir, "Cover.png", nil)
	put(t, dir, "scan.jpg", nil)
	if got := read(put(t, dir, "a.mp3", []byte("x"))).track.Album.ImageURL; got != music.FileURL(want) {
		t.Errorf("its cover is %s", got)
	}
}

// A file cut short or damaged is read without a crash, or trying to hold more
// than it is: sizes in it may be anything.
func TestDamagedFiles(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	dir := t.TempDir()
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		whole, err := os.ReadFile(filepath.Join("testdata", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for i := range 150 {
			b := slices.Clone(whole)
			if i%3 == 0 {
				b = b[:rnd.IntN(len(b))]
			}
			for range 1 + i%8 { // in the tags, mostly
				if n := min(len(b), 1500); n > 0 {
					b[rnd.IntN(n)] = byte(rnd.IntN(256))
				}
			}
			path := put(t, dir, "x"+filepath.Ext(e.Name()), b)
			read(path)
			Cover(path)
		}
	}
}
