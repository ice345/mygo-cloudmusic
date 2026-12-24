// Package local plays the audio files on this machine: those the listener
// opens with the app, drops on it, or picks in its Open dialog. It is a
// source like any other, built in, whose IDs are the files' paths, so the
// queue, the session and the views take its songs as they take a plugin's.
// It keeps nothing: a file's title, cover and lyrics are read from it, or
// from what lies beside it, each time they are wanted.
package local

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// SourceID is the source's ID, in its tracks. A plugin that has it is left
// out, so it is one that none would.
const SourceID = "local-files"

// types are the formats the player plays, by the extensions their files go by.
var types = map[string]string{
	".mp3": "mp3", ".flac": "flac", ".ogg": "ogg", ".oga": "ogg", ".wav": "wav", ".wave": "wav",
	".m4a": "m4a", ".m4b": "m4a", ".aac": "aac",
}

// Extensions are those of the files that play, without their dots, for a
// dialog that picks some.
func Extensions() []string {
	var exts []string
	for ext := range types {
		exts = append(exts, ext[1:])
	}
	slices.Sort(exts)
	return exts
}

// Playable reports whether the file at path is one that plays, by its name.
func Playable(path string) bool { return types[strings.ToLower(filepath.Ext(path))] != "" }

// Source is the source of the files' songs.
type Source struct{ music.Unsupported }

func (Source) Info() music.Info {
	return music.Info{ID: SourceID, Name: "本地音乐", Playback: music.PlaybackStream}
}

func (Source) Can(what string) bool { return what == "lyrics" }

// Levels are what a file may be, NetEase's names for them.
func (Source) Levels() []string { return []string{"standard", "lossless", "hires"} }

// Stream answers where the song is: itself. The player says what is wrong
// with a file that isn't there any more.
func (Source) Stream(id, _ string) (*music.Stream, error) {
	st := &music.Stream{URL: music.FileURL(id), Type: types[strings.ToLower(filepath.Ext(id))], Quality: "standard"}
	if info, err := os.Stat(id); err == nil {
		st.Size = info.Size()
	}
	if t, err := readTags(id); err == nil {
		// Its own quality, whatever the listener asks others for: an MP3
		// is not lossless for their wanting it.
		st.Quality = cmp.Or(t.quality, st.Quality)
		if t.length > 0 {
			st.BitRate = int(float64(st.Size*8) / t.length.Seconds())
		}
	}
	return st, nil
}

// Lyrics answers what is in a .lrc beside the song, or in the song itself.
// Words that aren't timed are none: the views show the line being sung.
func (Source) Lyrics(id string) (*music.Lyrics, error) {
	base := strings.TrimSuffix(id, filepath.Ext(id))
	for _, ext := range []string{".lrc", ".LRC", ".Lrc"} {
		b, err := os.ReadFile(base + ext)
		if err == nil {
			return &music.Lyrics{LRC: decodeText(b)}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	t, err := readTags(id)
	if err != nil {
		return nil, err
	}
	return &music.Lyrics{LRC: t.lyrics}, nil
}

// maxTracks is the most songs one opening queues: a folder may be a disk.
const maxTracks = 5000

// Open returns the songs at paths, files and folders, in the order they
// would be listed in: a folder's songs as their album has them, if they are
// all of one, or by name. A file that plays but says nothing of itself is
// called what its name is; one that doesn't play is left out.
func Open(paths []string) []music.Track {
	var files []string
	seen := map[string]bool{}
	add := func(path string) {
		if abs, err := filepath.Abs(path); err == nil && !seen[abs] && len(files) < maxTracks {
			seen[abs] = true
			files = append(files, abs)
		}
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			if err == nil && Playable(path) {
				add(path)
			}
			continue
		}
		filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil: // a folder that can't be read leaves out its own
				return nil
			case p != path && strings.HasPrefix(d.Name(), "."): // hidden, or macOS's ._ beside a file
				if d.IsDir() {
					return filepath.SkipDir
				}
			case len(files) >= maxTracks:
				return filepath.SkipAll
			case d.Type().IsRegular() && Playable(p):
				add(p)
			}
			return nil
		})
	}
	songs := make([]song, len(files))
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(8, runtime.NumCPU()) {
		wg.Go(func() {
			for i := range next {
				songs[i] = read(files[i])
			}
		})
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	arrange(songs)
	tracks := make([]music.Track, len(songs))
	for i, s := range songs {
		tracks[i] = s.track
	}
	return tracks
}

// song is a file's track, and where it is in its album.
type song struct {
	track       music.Track
	disc, place int
}

// arrange sorts songs by their folders, and in each as the album has them,
// if they are all of one and say where they are in it, or by name.
func arrange(songs []song) {
	dir := func(s song) string { return filepath.Dir(s.track.ID) }
	slices.SortStableFunc(songs, func(a, b song) int {
		return cmp.Or(compareNames(dir(a), dir(b)), compareNames(filepath.Base(a.track.ID), filepath.Base(b.track.ID)))
	})
	for from := 0; from < len(songs); {
		to := from + 1
		album := songs[from].track.Album.Name != "" && songs[from].place > 0
		for ; to < len(songs) && dir(songs[to]) == dir(songs[from]); to++ {
			album = album && songs[to].place > 0 && songs[to].track.Album.Name == songs[from].track.Album.Name
		}
		if album {
			slices.SortStableFunc(songs[from:to], func(a, b song) int {
				return cmp.Or(cmp.Compare(a.disc, b.disc), cmp.Compare(a.place, b.place))
			})
		}
		from = to
	}
}

// compareNames compares names as a file manager does: a number in them by
// how much it is, 2 before 10, and letters whatever their case.
func compareNames(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	for la != "" && lb != "" {
		na, nb := digits(la), digits(lb)
		if na > 0 && nb > 0 {
			x, y := strings.TrimLeft(la[:na], "0"), strings.TrimLeft(lb[:nb], "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
				return c
			}
			la, lb = la[na:], lb[nb:]
			continue
		}
		if la[0] != lb[0] {
			return cmp.Compare(la[0], lb[0])
		}
		la, lb = la[1:], lb[1:]
	}
	return cmp.Or(cmp.Compare(len(la), len(lb)), cmp.Compare(a, b))
}

// digits is how many digits s starts with.
func digits(s string) int {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return i
		}
	}
	return len(s)
}

// read makes the track of the file at path, from its tags, or its name.
func read(path string) song {
	t, _ := readTags(path)
	tr := music.Track{ID: path, Source: SourceID, Name: t.title, Duration: t.length.Milliseconds()}
	tr.Album.Name = t.album
	artists := t.artists
	if tr.Name == "" {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		// 歌手 - 歌名, as music shops name what they sell; and not 01 - 歌名.
		if who, what, ok := strings.Cut(name, " - "); ok && len(artists) == 0 &&
			digits(who) != len(who) && strings.TrimSpace(what) != "" {
			artists, name = []string{strings.TrimSpace(who)}, strings.TrimSpace(what)
		}
		tr.Name = name
	}
	if len(artists) == 0 && t.albumArtist != "" {
		artists = []string{t.albumArtist}
	}
	for _, name := range artists {
		tr.Artists = append(tr.Artists, music.Artist{Name: name})
	}
	if t.albumArtist != "" {
		tr.Album.Artists = []music.Artist{{Name: t.albumArtist}}
	}
	if t.picture.size > 0 {
		tr.Album.ImageURL = music.EmbeddedURL(path)
	} else {
		tr.Album.ImageURL = coverBeside(path)
	}
	return song{track: tr, disc: t.disc, place: t.place}
}

// coverBeside is the URL of the picture an album's folder keeps for its
// cover, or empty.
func coverBeside(path string) string {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return ""
	}
	best, found := 0, ""
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		ext := filepath.Ext(name)
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" || !e.Type().IsRegular() {
			continue
		}
		at := slices.Index([]string{"front", "folder", "cover"}, strings.TrimSuffix(name, ext)) + 1
		if at > best {
			best, found = at, music.FileURL(filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
	return found
}

// Cover returns the picture in the file at path, for music.Fetch.
func Cover(path string) ([]byte, error) {
	t, err := readTags(path)
	if err != nil {
		return nil, err
	}
	if t.picture.size == 0 {
		return nil, errors.New("no picture in the file")
	}
	return t.picture.read(path)
}

// mp3Length is how long the MP3 at path says it is.
func mp3Length(path string) time.Duration { return player.MP3Length(path) }
