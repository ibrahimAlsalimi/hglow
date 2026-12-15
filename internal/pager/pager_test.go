package pager

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hglow/internal/doc"
	"hglow/internal/picture"
	"hglow/internal/render"
)

// harness drives a model the way Bubble Tea would, without a terminal.
type harness struct {
	*model
	t      *testing.T
	opened []string
	copied []string
}

func start(t *testing.T, html string, w, h int) *harness {
	m := newModel(doc.Parse([]byte(html)), Options{Theme: render.Dark(), Name: "test"})
	x := &harness{model: m, t: t}
	m.open = func(u string) tea.Cmd { x.opened = append(x.opened, u); return nil }
	m.copyText = func(u string) tea.Cmd { x.copied = append(x.copied, u); return nil }
	x.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return x
}

var special = map[string]tea.Key{
	"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "backspace": {Code: tea.KeyBackspace},
	"pgdown": {Code: tea.KeyPgDown}, "pgup": {Code: tea.KeyPgUp}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
}

// press sends keys and checks after each that the view fits the window.
func (x *harness) press(keys ...string) {
	x.t.Helper()
	for _, k := range keys {
		key, ok := special[k]
		if !ok {
			key = tea.Key{Code: []rune(k)[0], Text: k}
		}
		x.Update(tea.KeyPressMsg(key))
		x.check()
	}
}

func (x *harness) screen() []string { return strings.Split(ansi.Strip(x.View().Content), "\n") }

func (x *harness) check() {
	x.t.Helper()
	rows := x.screen()
	if len(rows) != x.height {
		x.t.Fatalf("view has %d rows, window %d", len(rows), x.height)
	}
	for _, r := range rows {
		if w := ansi.StringWidth(r); w > x.width {
			x.t.Fatalf("row of %d cells in a window of %d: %q", w, x.width, r)
		}
	}
}

func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "<div>line %d</div>", i)
	}
	return b.String()
}

func TestScroll(t *testing.T) {
	x := start(t, numbered(100), 40, 11) // 10 rows of text
	for _, c := range []struct {
		key string
		top int
	}{
		{"k", 0}, {"j", 1}, {"down", 2}, {"up", 1}, {"pgdown", 9}, {"pgup", 1}, {"G", 90}, {"j", 90}, {"pgdown", 90}, {"g", 0},
	} {
		x.press(c.key)
		if x.top != c.top {
			t.Errorf("after %s: top = %d, want %d", c.key, x.top, c.top)
		}
	}
	if _, cmd := x.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
		t.Error("q does not quit")
	}
}

func TestSearch(t *testing.T) {
	x := start(t, numbered(50)+`<p>a phrase that WRAPS over lines</p><p dir=rtl>مُحَمَّد</p>`, 20, 10)
	x.press("/", "l", "i", "n", "e", " ", "3")
	if len(x.matches) != 11 || !strings.Contains(strings.Join(x.screen(), "\n"), "line 3") {
		t.Fatalf("%d matches:\n%s", len(x.matches), strings.Join(x.screen(), "\n"))
	}
	x.press("enter", "n")
	if x.cur != 1 || x.index.pos[x.matches[x.cur].from].line != 30 {
		t.Errorf("n: match %d on line %d", x.cur, x.index.pos[x.matches[x.cur].from].line)
	}
	x.press("N", "N") // wraps around to the last one
	if x.cur != 10 {
		t.Errorf("N: match %d", x.cur)
	}
	x.press("esc", "/")
	for _, r := range "that wraps over" { // case and line breaks do not matter
		x.press(string(r))
	}
	if len(x.matches) != 1 {
		t.Errorf("wrapped phrase: %d matches", len(x.matches))
	}
	x.press("esc", "/", "م", "ح", "م", "د") // without the vowel marks
	if len(x.matches) != 1 {
		t.Errorf("Arabic: %d matches", len(x.matches))
	}
	x.press("x", "enter")
	if len(x.matches) != 0 || !strings.Contains(x.note, "not found") {
		t.Errorf("note %q", x.note)
	}
	x.press("n", "/", "backspace")
	if x.typing {
		t.Error("backspace on an empty prompt should close it")
	}
}

func TestLinks(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("0123456789", 12)
	x := start(t, `<a href="https://a.example/">one</a>`+numbered(40)+
		`<a href="`+long+`">two</a> <a href="https://evil.example/x">www.bank.com</a>`, 30, 12)
	x.press("enter", "y")
	if len(x.opened)+len(x.copied) != 0 {
		t.Fatal("acted without a selected link")
	}
	x.press("tab")
	if got := x.screen(); strings.TrimSpace(got[len(got)-1]) != "https://a.example/" {
		t.Errorf("status %q", got[len(got)-1])
	}
	x.press("tab", "y", "enter") // scrolls down; the long URL is shown in full
	if x.opened[0] != long || x.copied[0] != long || x.top == 0 {
		t.Errorf("opened %v, copied %v, top %d", x.opened, x.copied, x.top)
	}
	x.press("j")
	shown := strings.ReplaceAll(strings.Join(x.screen(), ""), " ", "")
	if !strings.Contains(shown, long) {
		t.Errorf("URL not shown in full:\n%s", strings.Join(x.screen(), "\n"))
	}

	x.press("tab", "enter")
	if len(x.opened) != 1 || !strings.Contains(strings.Join(x.screen(), "\n"), "Enter again") {
		t.Fatal("a suspicious link must ask first")
	}
	x.press("j", "enter") // another key cancels the question
	if len(x.opened) != 1 {
		t.Fatal("opened without a fresh confirmation")
	}
	x.press("enter")
	if len(x.opened) != 2 || x.opened[1] != "https://evil.example/x" {
		t.Errorf("opened %v", x.opened)
	}
	x.press("shift+tab", "shift+tab", "shift+tab")
	if x.link().Text != "www.bank.com" {
		t.Errorf("shift+tab reached %q", x.link().Text)
	}
}

func TestResizeKeepsPlace(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, `<p>para%d lorem ipsum dolor sit amet consectetur adipiscing elit sed do <a href="https://example.com/%d">link%d</a></p>`, i, i, i)
	}
	x := start(t, b.String(), 80, 20)
	for x.lines[x.top].Text() != "" && !strings.HasPrefix(x.lines[x.top].Text(), "para30") || x.top < 50 {
		x.press("j")
	}
	for !strings.HasPrefix(x.lines[x.top].Text(), "para") {
		x.press("j")
	}
	x.press("tab") // also scrolls a little, to show some context
	want := strings.Fields(x.lines[x.top].Text())[0]
	link := x.link().URL
	for _, w := range []int{30, 50, 23, 80} {
		x.Update(tea.WindowSizeMsg{Width: w, Height: 20})
		x.check()
		if got := x.lines[x.top].Text(); !strings.HasPrefix(got, want) {
			t.Errorf("width %d: top line %q, want %s", w, got, want)
		}
		if x.link() == nil || x.link().URL != link {
			t.Errorf("width %d: selection lost", w)
		}
	}
}

// Every key, on every sample, in odd window sizes: nothing may panic.
func TestSamplesInOddWindows(t *testing.T) {
	for _, name := range []string{"newsletter", "receipt", "github", "arabic", "broken"} {
		data, err := os.ReadFile("../../testdata/" + name + ".html")
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range [][2]int{{80, 24}, {20, 5}, {7, 3}, {2, 1}, {200, 100}} {
			x := start(t, string(data), size[0], size[1])
			x.check()
			x.press("tab", "enter", "enter", "tab", "y", "shift+tab", "/", "e", "a", "enter", "n", "n", "N",
				"pgdown", "G", "g", "esc", "n", "shift+tab", "down", "/", "esc")
		}
	}
	x := start(t, "", 80, 24)
	x.press("tab", "n", "G", "pgup", "enter", "y", "/", "x", "enter")
}

// Remote images must not be touched until the user asks.
func TestImagesNeedPermission(t *testing.T) {
	html := `<img src="https://img.example.com/a.png" alt="Photo"><img src="data:image/png;base64,AA" alt="inline">`
	m := newModel(doc.Parse([]byte(html)), Options{Theme: render.Dark(), Graphics: true, CellW: 10, CellH: 20})
	var asked []string
	m.load = func(images []doc.Image, want func(doc.Image) bool) map[int]*picture.Picture {
		out := map[int]*picture.Picture{}
		for i, img := range images {
			if want(img) {
				asked = append(asked, img.Src[:5])
				out[i+1] = &picture.Picture{Img: image.NewNRGBA(image.Rect(0, 0, 100, 40)), W: 100, H: 40}
			}
		}
		return out
	}
	x := &harness{model: m, t: t}
	x.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	x.Update(x.Init()())
	if len(asked) != 1 || asked[0] != "data:" {
		t.Fatalf("at start asked for %v", asked)
	}
	if s := strings.Join(x.screen(), "\n"); !strings.Contains(s, "[image: Photo]") || !strings.Contains(s, "i load 1 image") {
		t.Errorf("screen:\n%s", s)
	}
	_, cmd := x.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	x.Update(cmd())
	x.check()
	if len(asked) != 2 || asked[1] != "https" || strings.Contains(strings.Join(x.screen(), "\n"), "[image") {
		t.Errorf("after i: asked for %v", asked)
	}
	x.press("i") // now it hides them
	if !strings.Contains(strings.Join(x.screen(), "\n"), "[image: Photo]") || len(asked) != 2 {
		t.Error("i should hide loaded images")
	}
}
