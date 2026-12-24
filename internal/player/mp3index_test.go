package player

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

// onDisk opens b as a song on disk, the listener's own or one kept.
func onDisk(t *testing.T, b []byte) *download {
	t.Helper()
	path := filepath.Join(t.TempDir(), "song")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	dl, err := openFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(dl.Close)
	return dl
}

// A file of a variable bit rate with no length from anywhere, as one of the
// listener's own, knows it to the sample and seeks to the very sample. Its
// length was 0, so its progress said 0:00 and every seek went to its start.
func TestMP3OnDiskSeeksExactly(t *testing.T) {
	for _, name := range []string{"seek-vbr.mp3", "seek.mp3"} {
		// A tag after the last frame, as old ones have.
		b := append(readFixture(t, name), append([]byte("TAG"), make([]byte, 125)...)...)
		ref := decodeAll(t, b)
		s, err := openMP3Stream(onDisk(t, b), 0)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := s.Len(), int64(len(ref)/2); got != want {
			t.Errorf("%s: %d frames long, decoded %d", name, got, want)
		}
		buf := make([]float32, 4096)
		for i := range int64(40) {
			frame := s.Len() * i / 41
			if err := s.SetPosition(frame); err != nil {
				t.Fatal(err)
			}
			n, _ := s.Read(buf)
			if d := maxDiff(buf[:n], ref[frame*2:]); n == 0 || d > 1e-4 {
				t.Errorf("%s: seek to %d: read %d, off by up to %.3f", name, frame, n, d)
			}
		}
	}
}

// An MP3 still coming in from a source that says no length has the one its
// first frame says: its header's count, or, at a constant bit rate without
// one, its size's.
func TestMP3LengthWhileComingIn(t *testing.T) {
	for _, name := range []string{"seek-vbr.mp3", "seek.mp3"} {
		b := readFixture(t, name)
		want := float64(len(decodeAll(t, b)) / 2)
		s, err := openMP3Stream(downloaded(b), 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := float64(s.Len()); got < want*0.99 || got > want*1.01 {
			t.Errorf("%s: %v frames long, decoded %v", name, got, want)
		}
	}
}

// webSource streams every track from url.
type webSource struct {
	music.Unsupported
	url string
}

func (webSource) Info() music.Info { return music.Info{ID: "web", Name: "web"} }
func (s webSource) Stream(string, string) (*music.Stream, error) {
	return &music.Stream{URL: s.url, Type: "mp3"}, nil
}

// Going on to another song lets go of the one before's download, though it
// has not opened yet, or is waiting for more. One that had not opened went
// on holding its connection until its first bytes came or it stalled, 30 s,
// so skipping through a queue on a slow network left one behind each time.
func TestLeavingASongEndsItsDownload(t *testing.T) {
	b := readFixture(t, "seek.mp3")
	for name, sent := range map[string]int{"opening": 4, "playing": 12000} {
		started, gone := make(chan bool, 1), make(chan bool, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(b[:sent])
			w.(http.Flusher).Flush()
			started <- true
			<-r.Context().Done()
			gone <- true
		}))
		landed := make(chan func(), 64)
		p := New(func(fn func()) { landed <- fn })
		p.Source = func(string) music.Source { return webSource{url: srv.URL} }
		p.SetVolume(0)
		p.PlayQueue([]music.Track{{ID: "1", Duration: 5000}}, 0)
		<-started
		if name == "playing" {
			for !p.Ready() {
				next(t, landed)
			}
		}
		p.stop()
		select {
		case <-gone:
		case <-time.After(5 * time.Second):
			t.Errorf("%s: still downloading after the player left it", name)
		}
		srv.CloseClientConnections()
		srv.Close()
	}
}

// A track whose source knows no length has its audio's once it opens, in
// the progress and in the queue, and pausing it does not start it over.
func TestLengthFromTheAudio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "song.mp3")
	if err := os.WriteFile(path, readFixture(t, "seek.mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
	landed := make(chan func(), 64)
	p := New(func(fn func()) { landed <- fn })
	p.Source = func(string) music.Source { return webSource{url: music.FileURL(path)} }
	p.SetVolume(0)
	p.PlayQueue([]music.Track{{ID: "1"}}, 0)
	for !p.Ready() {
		next(t, landed)
	}
	defer p.stop()
	if d := p.Duration().Round(100 * time.Millisecond); d != 5*time.Second && d != 5100*time.Millisecond {
		t.Errorf("%v long, as 5 s of audio", d)
	}
	if p.Queue()[0].Duration != p.Current().Duration {
		t.Errorf("the queue says %d ms, the track %d", p.Queue()[0].Duration, p.Current().Duration)
	}
}
