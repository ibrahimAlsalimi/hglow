package render

import (
	"strings"
	"testing"

	"hglow/internal/css"
	"hglow/internal/doc"
	"hglow/internal/layout"
)

// Whatever the sender picks, text must be readable on what it is drawn on.
func TestAlwaysReadable(t *testing.T) {
	levels := []uint8{0, 0x33, 0x80, 0xcc, 0xff}
	var all []css.Color
	for _, r := range levels {
		for _, g := range levels {
			for _, b := range levels {
				all = append(all, css.RGB(r, g, b))
			}
		}
	}
	for name, th := range map[string]Theme{"dark": Dark(), "light": Light(), "mid": ForBackground(css.RGB(90, 60, 90))} {
		for _, fg := range append(all, css.Color{}) {
			for _, bg := range append(all, css.Color{}) {
				for _, s := range []doc.Style{{}, {Link: 1}, {Code: true}, {Button: true}, {Warn: true}} {
					s.FG, s.BG = fg, bg
					gotFG, gotBG := th.colors(s)
					if !gotFG.IsSet() {
						if gotBG.IsSet() {
							t.Fatalf("%s %+v: terminal default text on a painted box", name, s)
						}
						continue
					}
					if !gotBG.IsSet() {
						gotBG = th.BG
					}
					if c := css.Contrast(gotFG, gotBG); c < 2.95 {
						t.Fatalf("%s %+v: contrast %.2f", name, s, c)
					}
				}
			}
		}
	}
}

func TestColors(t *testing.T) {
	hex := func(s string) css.Color { c, _ := css.ParseColor(s); return c }
	dark := Dark()
	for _, c := range []struct {
		name   string
		in     doc.Style
		fg, bg css.Color
	}{
		{"body text becomes the default", doc.Style{FG: hex("#333")}, css.Color{}, css.Color{}},
		{"readable color is kept", doc.Style{FG: hex("#ff8800")}, hex("#ff8800"), css.Color{}},
		{"white on red is the sender's choice", doc.Style{FG: hex("#fff"), BG: hex("#e63946")}, hex("#fff"), hex("#e63946")},
		{"dark code uses the code color", doc.Style{Code: true, FG: hex("#555")}, dark.CodeFG, dark.CodeBG},
		{"translucent body text", doc.Style{FG: hex("rgba(0,0,0,.87)")}, css.Color{}, css.Color{}},
	} {
		if fg, bg := dark.colors(c.in); fg != c.fg || bg != c.bg {
			t.Errorf("%s: got %v on %v, want %v on %v", c.name, fg, bg, c.fg, c.bg)
		}
	}
	// A blue that is too dark is lightened but stays blue.
	if fg, _ := dark.colors(doc.Style{FG: hex("#000080")}); fg.B <= fg.R || fg.B <= fg.G {
		t.Errorf("navy became %v", fg)
	}
}

func TestNoColor(t *testing.T) {
	d := doc.Parse([]byte(`<h1 style="color:red;background:blue">T</h1><a href="https://example.com" class="btn">B</a> <code>c</code>`))
	for _, l := range layout.Layout(d, 40) {
		if out := New(d, Theme{NoColor: true}).Line(l); strings.Contains(out, "8;2;") {
			t.Errorf("color in %q", out)
		}
	}
}
