package layout

import (
	"strings"
	"testing"

	"hglow/internal/doc"
)

func text(in string, width int) string {
	var out []string
	for _, l := range Layout(doc.Parse([]byte(in)), width) {
		out = append(out, strings.TrimRight(l.Text(), " "))
	}
	return strings.Join(out, "\n")
}

func TestLayout(t *testing.T) {
	for _, c := range []struct {
		name  string
		width int
		in    string
		want  string
	}{
		{"wraps at spaces", 10, "one two three", "one two\nthree"},
		{"space may hang at the edge", 7, "one two three", "one two\nthree"},
		{"cuts long words", 4, "abcdefghij", "abcd\nefgh\nij"},
		{"word across styles stays whole", 8, "aaa bb<b>bb</b>b c", "aaa\nbbbbb c"},
		{"nbsp does not break", 8, "aaa 10&nbsp;km x", "aaa\n10 km x"},
		{"wide characters", 5, "日本語", "日本\n語"},
		{"emoji sequence is one unit", 3, "a👩‍💻b", "a👩‍💻\nb"},
		{"collapses whitespace", 40, " a \n\t b <i> c</i>", "a b c"},
		{"margins collapse", 40, "<p>a</p><div><p>b</p></div>", "a\n\nb"},
		{"margin 0", 40, "<p style='margin:0'>a</p><p style='margin:0'>b</p>", "a\nb"},
		{"br", 40, "a<br>b<br><br><br><br>c<br>", "a\nb\n\nc"},
		{"gmail blank line", 40, "<div>a</div><div><br></div><div>b</div>", "a\n\nb"},
		{"hanging indent", 14, "<ul><li>aaaa bbbb cccc</li></ul>", "• aaaa bbbb\n  cccc"},
		{"pre keeps spaces", 40, "<pre>\n  a\n\n\n    b\n</pre>", "  a\n\n\n    b"},
		{"rtl is right-aligned, in logical order", 16, "<p dir=rtl>سلام abc</p>", "        سلام abc"},
		{"rtl marker on the right", 16, "<ul dir=rtl><li>سلام</li></ul>", "          سلام •"},
		{"align attribute stops at a table", 10, "<div align=center>ab<table><td>cd</table></div>", "    ab\ncd"},
		{"text-align goes through a table", 10, "<div style='text-align:center'><table><td>cd</table></div>", "    cd"},
		{"font-size 0 wrapper", 40, "<div style='font-size:0'>x<span style='font-size:14px'>y</span></div>", "y"},
		{"warning", 60, "<a href='http://evil.net'>bank.com</a> ok", "bank.com ⚠ goes to evil.net ok"},
		{"legacy charset", 40, "<meta charset=iso-8859-1>caf\xe9", "café"},
		{"utf-8 despite a stale meta tag", 40, "<meta charset=iso-8859-1>café", "café"},
	} {
		if got := text(c.in, c.width); got != c.want {
			t.Errorf("%s:\ngot:\n%s\nwant:\n%s", c.name, got, c.want)
		}
	}
}

func TestImages(t *testing.T) {
	// Every image is 6x3 cells, or narrower if there is less room.
	size := func(id, maxCols int) (int, int) { return min(6, maxCols), 3 }
	draw := func(in string, width int) string {
		var out []string
		for _, l := range WithImages(doc.Parse([]byte(in)), width, size) {
			s := ""
			for _, seg := range l.Segs {
				if seg.ImgRow > 0 {
					s += strings.Repeat(string(rune('0'+seg.ImgRow)), seg.Width)
				} else {
					s += seg.Text
				}
			}
			out = append(out, strings.TrimRight(s, " "))
		}
		return strings.Join(out, "\n")
	}
	for _, c := range []struct {
		name  string
		width int
		in    string
		want  string
	}{
		{"block", 20, `a<p><img src=x alt=d></p>b`, "a\n\n111111\n222222\n333333\n\nb"},
		{"in a line", 20, `ab <img src=x> cd`, "   111111\n   222222\nab 333333 cd"},
		{"wraps like a word", 10, `abcde <img src=x>`, "abcde\n111111\n222222\n333333"},
		{"shrinks", 4, `<img src=x>`, "1111\n2222\n3333"},
		{"centred", 10, `<p align=center><img src=x></p>`, "  111111\n  222222\n  333333"},
		{"decoration appears", 20, `<img src=x alt="">`, "111111\n222222\n333333"},
		{"in a table", 30, `<table><tr><td><img src=x><td>Red pen</table>`, "111111  Red pen\n222222\n333333"},
	} {
		if got := draw(c.in, c.width); got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, got, c.want)
		}
	}
}
