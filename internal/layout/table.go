package layout

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"hglow/internal/css"
	"hglow/internal/doc"
)

const (
	maxWord    = 24 // a longer word may be cut rather than widen its column
	maxStretch = 80 // how far apart an unruled table is pulled
)

// table draws rows in columns, or cell by cell if the columns cannot fit.
func (e *engine) table(t *doc.Block, width int) []Line {
	lo, hi := e.columnNeeds(t)
	var shown []int // columns with something in them; spacer columns vanish
	for i, w := range hi {
		if w > 0 {
			shown = append(shown, i)
		}
	}
	if len(shown) == 0 {
		return nil
	}
	g := grid{e: e, t: t, gap: gapOf(t), widths: make([]int, t.Cols)}
	avail := width - g.gap*(len(shown)-1)
	if !g.fit(lo, hi, shown, avail) {
		return e.stackedRows(t, width)
	}
	if last := shown[len(shown)-1]; !t.Ruled && len(shown) > 1 && rightAligned(t, last) {
		// "item ......... price" was pulled apart on the sender's page too.
		g.widths[last] += max(min(width, maxStretch)-g.total(), 0)
	}
	return place(g.draw(), t, g.total(), width)
}

func gapOf(t *doc.Block) int {
	if t.Ruled {
		return 3 // " │ "
	}
	return 2
}

// columnNeeds returns for each column the width of its longest word and of its
// longest line. Cells spanning several columns are handled last and only add
// what is still missing.
func (e *engine) columnNeeds(t *doc.Block) (lo, hi []int) {
	lo, hi = make([]int, t.Cols), make([]int, t.Cols)
	for _, row := range t.Children {
		for _, c := range row.Children {
			if c.Colspan == 1 {
				l, h := e.measure(c)
				lo[c.Col], hi[c.Col] = max(lo[c.Col], l), max(hi[c.Col], h)
			}
		}
	}
	for _, row := range t.Children {
		for _, c := range row.Children {
			if c.Colspan == 1 {
				continue
			}
			l, h := e.measure(c)
			if h == 0 {
				continue
			}
			var under []int
			for i := c.Col; i < c.Col+c.Colspan; i++ {
				if hi[i] > 0 {
					under = append(under, i)
				}
			}
			if len(under) == 0 {
				under = []int{c.Col}
			}
			gaps := gapOf(t) * (len(under) - 1)
			widen(lo, under, l-gaps)
			widen(hi, under, h-gaps)
		}
	}
	return lo, hi
}

// widen spreads what the given columns lack to reach need evenly over them.
func widen(w, cols []int, need int) {
	for _, i := range cols {
		need -= w[i]
	}
	for k, i := range cols {
		if need <= 0 {
			return
		}
		part := (need + len(cols) - k - 1) / (len(cols) - k)
		w[i] += part
		need -= part
	}
}

// measure returns the narrowest sensible and the preferred width of a block.
func (e *engine) measure(b *doc.Block) (lo, hi int) {
	switch b.Kind {
	case doc.Paragraph, doc.Pre:
		for _, l := range splitLines(e.clusters(b.Spans, 1<<16)) {
			w, word := 0, 0
			for _, c := range l {
				w += c.width
				if c.rows > 0 { // images can shrink
					lo, word = max(lo, min(c.width, maxWord/2)), 0
					continue
				}
				if c.isSpace() {
					word = 0
					continue
				}
				if word += c.width; b.Kind != doc.Pre {
					lo = max(lo, min(word, maxWord))
				}
				if c.canBreak {
					word = 0
				}
			}
			for k := len(l) - 1; k >= 0 && l[k].isSpace(); k-- {
				w--
			}
			hi = max(hi, w)
		}
		return min(max(lo, 1), hi), hi
	case doc.Table:
		los, his := e.columnNeeds(b)
		for i := range his {
			if his[i] > 0 {
				lo, hi = lo+los[i]+gapOf(b), hi+his[i]+gapOf(b)
			}
		}
		return lo, hi
	}
	for _, ch := range b.Children {
		l, h := e.measure(ch)
		lo, hi = max(lo, l), max(hi, h)
	}
	extra := 0
	switch {
	case b.Kind == doc.ListItem && b.Marker != "":
		extra = ansi.StringWidth(b.Marker) + 1
	case b.Kind == doc.Quote || b.Kind == doc.Indent:
		extra = 2
	}
	if b.BG.IsSet() && b.Kind != doc.Cell {
		extra += 4
	}
	if hi == 0 {
		return 0, 0
	}
	return lo + extra, hi + extra
}

type grid struct {
	e      *engine
	t      *doc.Block
	gap    int
	widths []int // 0 for hidden columns
}

// fit chooses the column widths. Every column gets its minimum, and the rest
// goes to the columns in proportion to what they still want.
func (g *grid) fit(lo, hi, shown []int, avail int) bool {
	needLo, want := 0, 0
	for _, i := range shown {
		needLo += lo[i]
		want += hi[i] - lo[i]
	}
	if needLo > avail {
		return false
	}
	spare := min(avail-needLo, want)
	for _, i := range shown {
		part := 0
		if want > 0 {
			part = spare * (hi[i] - lo[i]) / want
		}
		g.widths[i] = lo[i] + part
		spare -= part
		want -= hi[i] - lo[i]
	}
	return true
}

func (g *grid) total() int { return g.spanWidth(0, len(g.widths)) }

// spanWidth is the width of columns [from, to) with the gaps between them.
func (g *grid) spanWidth(from, to int) int {
	w, n := 0, 0
	for _, cw := range g.widths[from:min(to, len(g.widths))] {
		if cw > 0 {
			w += cw
			n++
		}
	}
	return w + g.gap*max(n-1, 0)
}

// piece is a cell, or a gap left by a missing one, in a row being drawn.
type piece struct {
	cell  *doc.Block
	width int
	lines []Line
}

func (g *grid) draw() []Line {
	var out []Line
	drawn := make([][]Line, 0, len(g.t.Children))
	rows := make([]*doc.Block, 0, len(g.t.Children))
	tall := false
	for _, r := range g.t.Children {
		if l := g.row(r); len(l) > 0 {
			drawn, rows = append(drawn, l), append(rows, r)
			tall = tall || len(l) > 1 && !r.Head
		}
	}
	for i, l := range drawn {
		if g.t.Ruled && i > 0 {
			prev, cur := rows[i-1], rows[i]
			if prev.Head != cur.Head || prev.Foot != cur.Foot || tall && !cur.Head {
				out = append(out, g.rule())
			}
		}
		out = append(out, l...)
	}
	return out
}

func (g *grid) row(r *doc.Block) []Line {
	var ps []piece
	height := 0
	for col, next := 0, 0; col < len(g.widths); {
		if next < len(r.Children) && r.Children[next].Col == col {
			c := r.Children[next]
			next++
			col += c.Colspan
			if w := g.spanWidth(c.Col, col); w > 0 {
				p := piece{c, w, g.e.children(c, w).lines}
				height = max(height, len(p.lines))
				ps = append(ps, p)
			}
			continue
		}
		if g.widths[col] > 0 {
			ps = append(ps, piece{width: g.widths[col]})
		}
		col++
	}
	if g.t.RTL { // the first column is the rightmost one
		for i, j := 0, len(ps)-1; i < j; i, j = i+1, j-1 {
			ps[i], ps[j] = ps[j], ps[i]
		}
	}
	lines := make([]Line, height)
	for y := range lines {
		var segs []Segment
		for x, p := range ps {
			if x > 0 {
				sep := g.separator()
				if bg := p.bg(r); bg == ps[x-1].bg(r) {
					sep.Style.BG = bg
				}
				segs = append(segs, sep)
			}
			var l Line
			if y < len(p.lines) {
				l = p.lines[y]
			}
			fill := space(p.width - l.Width())
			for _, s := range append(append([]Segment{}, l.Segs...), fill) {
				if !s.Style.BG.IsSet() {
					s.Style.BG = p.bg(r)
				}
				segs = append(segs, s)
			}
		}
		lines[y].Segs = segs
	}
	return lines
}

func (p piece) bg(row *doc.Block) css.Color {
	if p.cell != nil && p.cell.BG.IsSet() {
		return p.cell.BG
	}
	return row.BG
}

func (g *grid) separator() Segment {
	if g.t.Ruled {
		return seg(" │ ", doc.Style{Faint: true})
	}
	return space(g.gap)
}

func (g *grid) rule() Line {
	var parts []string
	for _, w := range g.widths {
		if w > 0 {
			parts = append(parts, strings.Repeat("─", w))
		}
	}
	if g.t.RTL {
		for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
			parts[i], parts[j] = parts[j], parts[i]
		}
	}
	return Line{[]Segment{seg(strings.Join(parts, "─┼─"), doc.Style{Faint: true})}}
}

// place moves the finished table to its side of the page.
func place(lines []Line, t *doc.Block, w, width int) []Line {
	shift := 0
	if t.Align == doc.AlignCenter {
		shift = (width - w) / 2
	} else if t.RTL {
		shift = width - w
	}
	if shift > 0 {
		for i := range lines {
			lines[i].Segs = append([]Segment{space(shift)}, lines[i].Segs...)
		}
	}
	return lines
}

func rightAligned(t *doc.Block, col int) bool {
	found := false
	for _, r := range t.Children {
		for _, c := range r.Children {
			if c.Col+c.Colspan-1 != col || c.Colspan > 1 {
				continue
			}
			a, ok := doc.TextAlign(c)
			if ok && a != doc.AlignRight {
				return false
			}
			found = found || ok
		}
	}
	return found && !t.RTL
}

// stackedRows is for screens too narrow for columns: each row becomes a small
// block, with the column headings repeated as labels.
func (e *engine) stackedRows(t *doc.Block, width int) []Line {
	labels := map[int]*doc.Block{}
	var out []Line
	// If there are only headings, they are the content.
	body := !slices.ContainsFunc(t.Children, func(r *doc.Block) bool { return !r.Head })
	for _, r := range t.Children {
		if t.Ruled && r.Head && !body {
			for _, c := range r.Children {
				labels[c.Col] = c
			}
			continue
		}
		body = true
		var lines []Line
		for _, c := range r.Children {
			content := e.children(c, width).lines
			if len(content) == 0 {
				continue
			}
			if l := labels[c.Col]; l != nil && c.Colspan == 1 {
				lines = append(lines, e.children(l, width).lines...)
			}
			lines = append(lines, content...)
		}
		if len(lines) > 0 && len(out) > 0 && t.Ruled {
			out = append(out, Line{})
		}
		out = append(out, lines...)
	}
	return out
}
