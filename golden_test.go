package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"hglow/internal/doc"
	"hglow/internal/layout"
	"hglow/internal/render"
)

// Run "go test . -update" to accept the current output, then read the diff.
var update = flag.Bool("update", false, "rewrite the golden files")

func samples(t testing.TB) map[string][]byte {
	t.Helper()
	files, err := filepath.Glob("testdata/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples found: %v", err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".html")] = data
	}
	return out
}

func TestGolden(t *testing.T) {
	for name, data := range samples(t) {
		t.Run(name, func(t *testing.T) {
			d := doc.Parse(data)
			lines := layout.Layout(d, 80)
			var plain bytes.Buffer
			if err := render.Plain(&plain, lines); err != nil {
				t.Fatal(err)
			}
			compare(t, name+".txt", plain.String())
			for theme, th := range map[string]render.Theme{
				"dark": render.Dark(), "light": render.Light(), "nocolor": {NoColor: true},
			} {
				var styled bytes.Buffer
				if err := render.New(d, th).Write(&styled, lines); err != nil {
					t.Fatal(err)
				}
				// A visible stand-in for ESC keeps the files safe to cat and diff.
				compare(t, name+"."+theme+".ansi", strings.ReplaceAll(styled.String(), "\x1b", "␛"))
			}
		})
	}
}

func compare(t *testing.T, file, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", file)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file; got:\n%s", file, got)
	}
}

// Nothing that a mail hides, and no script, may ever be shown.
func TestHiddenContent(t *testing.T) {
	for name, data := range samples(t) {
		var out bytes.Buffer
		render.Plain(&out, layout.Layout(doc.Parse(data), 80))
		for _, bad := range []string{"PREHEADER", "HIDDEN", "TRACKER", "SCRIPT-TEXT", "MOBILE-ONLY"} {
			if strings.Contains(out.String(), bad) {
				t.Errorf("%s: shows %q", name, bad)
			}
		}
	}
}

func TestFitsEveryWidth(t *testing.T) {
	for name, data := range samples(t) {
		d := doc.Parse(data)
		for w := 2; w <= 130; w++ { // a wide character needs two cells
			for i, l := range layout.Layout(d, w) {
				if l.Width() > w {
					t.Fatalf("%s: width %d: line %d takes %d cells: %q", name, w, i, l.Width(), l.Text())
				}
			}
		}
	}
}

func checkClean(t *testing.T, data []byte) {
	t.Helper()
	d := doc.Parse(data)
	lines := layout.Layout(d, 40)
	var plain bytes.Buffer
	render.Plain(&plain, lines)
	if !utf8.Valid(plain.Bytes()) {
		t.Errorf("output is not UTF-8")
	}
	for _, r := range plain.String() {
		if r != '\n' && (r < 0x20 || r >= 0x7f && r <= 0x9f) || r == 0x10eeee || r >= 0x202a && r <= 0x202e {
			t.Errorf("control character %U reached the output of %q", r, data)
		}
	}
	for _, l := range d.Links {
		for i := 0; i < len(l.URL); i++ {
			if l.URL[i] <= 0x20 || l.URL[i] >= 0x7f {
				t.Errorf("unsafe byte in URL %q", l.URL)
			}
		}
	}
}

func TestNoControlCharacters(t *testing.T) {
	for _, data := range samples(t) {
		checkClean(t, data)
	}
}

func TestDeepNesting(t *testing.T) {
	for _, tag := range []string{"div", "blockquote", "ul><li", "table><tr><td", "b"} {
		in := strings.Repeat("<"+tag+">", 5000) + `needle <a href="https://example.com/">link</a>`
		d := doc.Parse([]byte(in))
		var out bytes.Buffer
		render.Plain(&out, layout.Layout(d, 80))
		if !strings.Contains(out.String(), "needle link") || len(d.Links) != 1 {
			t.Errorf("%s: text or link lost: %.200q", tag, out.String())
		}
	}
}

// Run "go test . -fuzz FuzzClean -fuzzminimizetime 1x" to search for inputs that
// break the rules. Without the last flag Go spends a minute shrinking each find.
func FuzzClean(f *testing.F) {
	for _, data := range samples(f) {
		f.Add(data)
	}
	f.Fuzz(checkCleanFuzz)
}

func checkCleanFuzz(t *testing.T, data []byte) { checkClean(t, data) }

// A mail with a hostile stylesheet used to keep hglow busy for minutes.
func TestHostileStylesheet(t *testing.T) {
	in := "<style>" + strings.Repeat(".q .z .y p{color:red}", 20000) + "</style>" +
		strings.Repeat("<div>", 200) + strings.Repeat("<p>x</p>", 20000)
	start := time.Now()
	doc.Parse([]byte(in))
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}
