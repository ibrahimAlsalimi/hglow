package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hglow/internal/doc"
)

func TestTables(t *testing.T) {
	const presentation = `<table role=presentation width=100%>`
	for _, c := range []struct {
		name  string
		width int
		in    string
		want  string
	}{
		{"data", 40, `<table><tr><th>A<th>Bee<tr><td>one<td>2<tr><td>x<td>3</table>`, `
A   │ Bee
────┼────
one │ 2
x   │ 3`},
		{"heading follows its column", 40, `<table><tr><th>Name<th>Price<tr><td>a<td align=right>1.00</table>`, `
Name │ Price
─────┼──────
a    │  1.00`},
		{"wrapped cells get rules", 17, `<table border=1><tr><td>aaa bbb ccc<td>x<tr><td>d<td>eee fff ggg</table>`, `
aaa bbb │ x
ccc     │
────────┼────────
d       │ eee fff
        │ ggg`},
		{"colspan and rowspan", 40, `<table border=1><tr><td rowspan=2>a<td>b<td>c<tr><td>d<td>e<tr><td colspan=2>wide cell<td>f</table>`, `
a   │ b   │ c
    │ d   │ e
wide cell │ f`},
		{"too narrow", 13, `<table><tr><th>Product<th>Quantity<tr><td>Notebook<td>3<tr><td>Pencil<td>12</table>`, `
Product
Notebook
Quantity
3

Product
Pencil
Quantity
12`},
		{"only headings, too narrow", 8, `<table><tr><th>Product<th>Quantity<tr><th>Colours<th>Sizes</table>`, `
Product
Quantity

Colours
Sizes`},
		{"prices in a layout table", 30, presentation + `<tr><td>Notebook<td width=20>&nbsp;<td align=right>€4.50<tr><td>Pen<td><td align=right>€12.00</table>`, `
Notebook                 €4.50
Pen                     €12.00`},
		{"total row joins the columns", 24, presentation + `<tr><td>Pen<td align=right>€1<tr><td colspan=2>2 for 1<tr><td>Ink<td align=right>€2</table>`, `
Pen                   €1
2 for 1
Ink                   €2`},
		{"layout cells become blocks", 60, presentation + `<tr><td><h2>Title</h2><p>Text</p><td><h2>Other</h2><p>More</p></table>`, `
Title

Text

Other

More`},
		{"bullets made of cells", 20, presentation + `<tr><td>•<td>a long text that has to wrap somewhere<tr><td>•<td>more</table>`, `
•  a long text that
   has to wrap
   somewhere
•  more`},
		{"nested layout tables", 40, `<table><tr><td><table><tr><td><table><tr><td>deep</table></table></table>`, `
deep`},
		{"hidden cells leave no column", 40, `<table><tr><th>a<th style="display:none">HID<th>b<tr><td>1<td style="display:none">HID<td>2</table>`, `
a │ b
──┼──
1 │ 2`},
		{"centred navigation", 20, `<table align=center><tr><td align=center>Home<td align=center>News</table>`, `
     Home  News`},
		{"rtl columns", 12, `<table dir=rtl border=1><tr><td>אב<td>1<tr><td>ג<td>22</table>`, `
      1 │ אב
     22 │  ג`},
		{"wide characters line up", 40, `<table border=1><tr><td>日本<td>a<tr><td>xyz<td>b</table>`, `
日本 │ a
xyz  │ b`},
		{"caption", 40, `<table border=1><caption>Cap</caption><tr><td>a<td>b<tr><td>c<td>d</table>`, `
Cap
a │ b
c │ d`},
	} {
		if got := text(c.in, c.width); got != strings.TrimPrefix(c.want, "\n") {
			t.Errorf("%s:\ngot:\n%s\nwant:%s", c.name, got, c.want)
		}
	}
}

// Layout may move text around but must never lose any.
func TestNothingIsLost(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/*.html")
	if len(files) == 0 {
		t.Fatal("no samples")
	}
	count := func(m map[rune]int, s string) {
		for _, r := range s {
			if r > ' ' && r != 0xa0 {
				m[r]++
			}
		}
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d := doc.Parse(data)
		want := map[rune]int{}
		var visit func(*doc.Block)
		visit = func(b *doc.Block) {
			for _, s := range b.Spans {
				count(want, strings.ReplaceAll(s.Text, doc.Decoration, ""))
			}
			for _, ch := range b.Children {
				visit(ch)
			}
		}
		visit(d.Root)
		for w := 2; w <= 130; w++ {
			got := map[rune]int{}
			for _, l := range Layout(d, w) {
				count(got, l.Text())
			}
			for r, n := range want {
				if got[r] < n {
					t.Fatalf("%s at width %d: %d of %d %q shown", f, w, got[r], n, r)
				}
			}
		}
	}
}

func TestCellBackground(t *testing.T) {
	d := doc.Parse([]byte(`<table border=1><tr bgcolor=navy><td>a<td>b<tr><td bgcolor=red>c<td>d</table>`))
	lines := Layout(d, 40)
	for _, s := range lines[0].Segs {
		if s.Width > 0 && s.Style.BG.B != 128 {
			t.Errorf("row background missing on %q", s.Text)
		}
	}
	if lines[1].Segs[0].Style.BG.R != 255 || lines[1].Segs[len(lines[1].Segs)-2].Style.BG.IsSet() {
		t.Errorf("cell background wrong: %+v", lines[1].Segs)
	}
}
