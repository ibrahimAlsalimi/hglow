package picture

import (
	"bytes"
	"encoding/base64"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"hglow/internal/doc"
	"hglow/internal/layout"
)

func pngBytes(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func dataURL(b []byte) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b) }

func all(doc.Image) bool { return true }

func TestLoad(t *testing.T) {
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/ok.png", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		for _, h := range []string{"Referer", "Cookie"} {
			if v := r.Header.Get(h); v != "" {
				t.Errorf("sent %s: %s", h, v)
			}
		}
		if ua := r.UserAgent(); strings.Contains(ua, "hglow") || strings.Contains(ua, "Go-http") {
			t.Errorf("User-Agent gives us away: %s", ua)
		}
		w.Write(pngBytes(30, 20))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "1"})
		http.Redirect(w, r, "/ok.png", http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "file:///etc/passwd")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/huge", func(w http.ResponseWriter, r *http.Request) {
		w.Write(pngBytes(30, 20))
		w.Write(make([]byte, maxBytes))
	})
	mux.HandleFunc("/html", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	images := []doc.Image{
		{Src: srv.URL + "/ok.png"}, {Src: srv.URL + "/ok.png"}, {Src: srv.URL + "/moved"},
		{Src: dataURL(pngBytes(5, 5))}, // 4 images that work
		{Src: srv.URL + "/loop"}, {Src: srv.URL + "/file"}, {Src: srv.URL + "/huge"}, {Src: srv.URL + "/html"},
		{Src: srv.URL + "/missing"}, {Src: "cid:x"}, {Src: "data:image/png;base64,!!"}, {Src: "data:"}, {Src: ""},
	}
	got := newFetcher(true).load(images, all)
	for i := range images {
		if (got[i+1] != nil) != (i < 4) {
			t.Errorf("image %d (%.40s): loaded = %v", i+1, images[i].Src, got[i+1] != nil)
		}
	}
	if n := hits.Load(); n != 2 { // once directly, once through the redirect
		t.Errorf("%d requests, want 2", n)
	}

	// The real loader refuses this server, because it is on a private address.
	hits.Store(0)
	if got := Load(images[:3], all); len(got) != 0 || hits.Load() != 0 {
		t.Errorf("reached a local server: %d loaded, %d requests", len(got), hits.Load())
	}
}

func TestNoLocalFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(path, pngBytes(9, 9), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{path, "file://" + path, "FILE://localhost" + path, "../secret.png", "file:" + path} {
		if got := Load([]doc.Image{{Src: src}}, all); len(got) != 0 {
			t.Errorf("read a local file through %q", src)
		}
		if Remote(src) || Embedded(src) {
			t.Errorf("%q counts as loadable", src)
		}
	}
}

func TestPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"93.184.216.34": true, "2606:2800:220:1::1": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "172.16.0.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false,
	} {
		if got := public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("public(%s) = %v", addr, got)
		}
	}
}

func TestDecode(t *testing.T) {
	// A tiny file that claims 60000 x 60000 pixels.
	bomb := pngBytes(1, 1)
	copy(bomb[16:24], []byte{0, 0, 0xea, 0x60, 0, 0, 0xea, 0x60})
	sum := crc32.ChecksumIEEE(bomb[12:29])
	copy(bomb[29:33], []byte{byte(sum >> 24), byte(sum >> 16), byte(sum >> 8), byte(sum)})
	if _, err := decode(bomb); err == nil || !strings.Contains(err.Error(), "too many pixels") {
		t.Errorf("bomb: %v", err)
	}
	p, err := decode(pngBytes(2400, 600))
	if err != nil || p.W != 2400 || p.Img.Bounds().Dx() != 1200 || p.Img.Bounds().Dy() != 300 {
		t.Errorf("large picture not scaled: %v", err)
	}
}

func TestSizeAndSync(t *testing.T) {
	images := []doc.Image{{}, {W: 100}, {W: 100, H: 100}, {}}
	s := NewSet(images, 10, 18)
	s.Add(map[int]*Picture{})
	for id, dim := range map[int][2]int{1: {200, 90}, 2: {200, 90}, 3: {200, 90}, 4: {1, 1}} {
		s.pics[id] = &Picture{image.NewNRGBA(image.Rect(0, 0, dim[0], dim[1])), dim[0], dim[1]}
	}
	for _, c := range []struct{ id, max, cols, rows int }{
		{1, 80, 20, 5}, {1, 10, 10, 3}, {2, 80, 10, 3}, {3, 80, 10, 6}, {4, 80, 0, 0},
	} {
		if cols, rows := s.Size(c.id, c.max); cols != c.cols || rows != c.rows {
			t.Errorf("Size(%d, %d) = %d, %d; want %d, %d", c.id, c.max, cols, rows, c.cols, c.rows)
		}
	}
	lines := func(cols int) []layout.Line {
		return []layout.Line{{Segs: []layout.Segment{{Width: cols, ImgRow: 1, ImgRows: 3, Style: doc.Style{Image: 1}}}}}
	}
	if out := s.Sync(lines(10)); !strings.Contains(out, "a=t") || !strings.Contains(out, "U=1") {
		t.Error("first Sync must send the picture and place it")
	}
	if out := s.Sync(lines(10)); out != "" {
		t.Errorf("nothing changed, but sent %d bytes", len(out))
	}
	if out := s.Sync(lines(12)); strings.Contains(out, "a=t") || !strings.Contains(out, "c=12") {
		t.Error("a new size must only move the placement")
	}
}
