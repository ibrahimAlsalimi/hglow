package doc

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"hglow/internal/css"
)

const maxCols = 64

// table turns a <table> into blocks. Mail uses tables for two very different
// things, so every cell is built first and then judged by what is visible in it:
//
//   - A data table becomes one ruled Table.
//   - A layout table is taken apart: its cells become ordinary blocks, one
//     below the other. Only runs of rows with short cells next to each other,
//     such as "item ... price", stay together as an unruled Table.
func (b *builder) table(n *html.Node, props css.Props, c context) {
	blk, c := b.box(n, props, c)
	b.into(blk, func() {
		rows, cols := b.rows(n, c)
		if cols <= maxCols && isData(n, rows) {
			t := &Block{Kind: Table, Cols: cols, Ruled: true, RTL: c.rtl}
			if centered(n, props) {
				t.Align = AlignCenter
			}
			alignHeads(rows)
			t.Children = rows
			b.cur.Children = append(b.cur.Children, t)
			return
		}
		b.cur.Children = append(b.cur.Children, sections(rows, cols, c.rtl)...)
	})
}

// rows builds all rows and places their cells on the column grid.
func (b *builder) rows(table *html.Node, c context) (rows []*Block, cols int) {
	var busy []int // per column: for how many more rows a rowspan covers it
	addRow := func(tr *html.Node, c context, head, foot bool) {
		props, c, ok := b.enter(tr, c)
		if !ok {
			return
		}
		row, c := b.box(tr, props, c)
		row.Kind, row.Head, row.Foot = Row, head, foot
		col, allTH := 0, true
		for td := tr.FirstChild; td != nil; td = td.NextSibling {
			if td.DataAtom != atom.Td && td.DataAtom != atom.Th {
				continue
			}
			props, c, ok := b.enter(td, c)
			if !ok {
				continue
			}
			for col < len(busy) && busy[col] > 0 {
				col++
			}
			cell, c := b.box(td, props, c)
			cell.Kind, cell.Col = Cell, col
			cell.Colspan = span(td, "colspan", maxCols)
			b.detached(cell, func() { b.children(td, c) })
			row.Children = append(row.Children, cell)
			allTH = allTH && td.DataAtom == atom.Th

			col += cell.Colspan
			for len(busy) < col {
				busy = append(busy, 0)
			}
			for i := cell.Col; i < col; i++ {
				busy[i] = span(td, "rowspan", 1000)
			}
		}
		for i := range busy {
			busy[i] = max(busy[i]-1, 0)
		}
		row.Head = head || allTH && len(row.Children) > 1
		cols = max(cols, col)
		rows = append(rows, row)
	}

	for part := table.FirstChild; part != nil; part = part.NextSibling {
		switch part.DataAtom {
		case atom.Caption:
			b.walk(part, c)
		case atom.Thead, atom.Tbody, atom.Tfoot:
			props, c, ok := b.enter(part, c)
			if !ok {
				continue
			}
			bg := background(props)
			for tr := part.FirstChild; tr != nil; tr = tr.NextSibling {
				if tr.DataAtom != atom.Tr {
					continue
				}
				before := len(rows)
				addRow(tr, c, part.DataAtom == atom.Thead, part.DataAtom == atom.Tfoot)
				if len(rows) > before && !isPaper(bg) && !rows[before].BG.IsSet() && !rows[before].paper {
					rows[before].BG = bg // rows lie on their section
				}
			}
		}
	}
	return rows, cols
}

// detached fills blk without adding it to the document yet.
func (b *builder) detached(blk *Block, f func()) {
	outer := b.cur
	b.cur = &Block{}
	b.into(blk, f)
	b.cur = outer
}

func span(n *html.Node, name string, limit int) int {
	v, err := strconv.Atoi(strings.TrimSpace(attr(n, name)))
	if err != nil || v < 1 {
		return 1
	}
	return min(v, limit)
}

// facts summarises what is visible in a cell.
type facts struct {
	chars int  // visible text
	paras int  // paragraphs
	heavy bool // headings, lists, code, nested columns: needs the full width
}

func look(b *Block) facts {
	var f facts
	switch b.Kind {
	case Heading, ListItem, Quote, Pre, Rule, Table, Indent:
		f.heavy = true
	case Paragraph:
		for _, s := range b.Spans {
			if s.Text != Decoration {
				f.paras = 1
				f.chars += utf8.RuneCountInString(s.Text)
			}
		}
	}
	for _, ch := range b.Children {
		g := look(ch)
		f.chars += g.chars
		f.paras += g.paras
		f.heavy = f.heavy || g.heavy
	}
	return f
}

func (f facts) blank() bool { return f.paras == 0 && !f.heavy }
func (f facts) short() bool { return !f.heavy && f.paras <= 4 && f.chars <= 80 }

// isData recognises tables that the author marked up as data.
func isData(n *html.Node, rows []*Block) bool {
	switch strings.ToLower(attr(n, "role")) {
	case "presentation", "none":
		return false
	}
	border := strings.TrimSpace(attr(n, "border"))
	marked := hasAttr(n, "border") && border != "0"
	wide := 0 // rows with at least two filled cells
	for _, r := range rows {
		marked = marked || r.Head
		filled := 0
		for _, cell := range r.Children {
			if hasTable(cell) {
				return false // nobody nests tables inside data
			}
			if !look(cell).blank() {
				filled++
			}
		}
		if filled > 1 {
			wide++
		}
	}
	return marked && wide > 0 && len(rows) > 1
}

func hasTable(b *Block) bool {
	if b.Kind == Table {
		return true
	}
	for _, ch := range b.Children {
		if hasTable(ch) {
			return true
		}
	}
	return false
}

// rowKind says how one row of a layout table can be shown.
type rowKind int

const (
	stacked rowKind = iota // cells below each other
	columns                // cells next to each other
	single                 // one short cell; may join the columns around it
	empty
)

func kindOf(row *Block) rowKind {
	var filled []facts
	for _, cell := range row.Children {
		if f := look(cell); !f.blank() {
			filled = append(filled, f)
		}
	}
	switch {
	case len(filled) == 0:
		return empty
	case len(filled) == 1:
		if filled[0].short() {
			return single
		}
		return stacked
	case len(filled) == 2 && filled[0].short() && filled[0].chars <= 3 && !filled[1].heavy:
		return columns // a bullet or number next to a text of any length
	}
	for _, f := range filled {
		if !f.short() {
			return stacked
		}
	}
	return columns
}

// sections splits the rows of a layout table into stacked blocks and unruled
// tables.
func sections(rows []*Block, cols int, rtl bool) []*Block {
	var out, held []*Block // held: single rows that wait for a columns row
	var open *Block
	stack := func(row *Block) {
		row.Kind = Container
		for _, cell := range row.Children {
			cell.Kind = Container
		}
		out = append(out, row)
	}
	flush := func() {
		open = nil
		for _, r := range held {
			stack(r)
		}
		held = nil
	}
	for _, r := range rows {
		switch kindOf(r) {
		case columns:
			if cols > maxCols {
				stack(r)
				continue
			}
			if open == nil {
				open = &Block{Kind: Table, Cols: cols, RTL: rtl}
				out = append(out, open)
			}
			open.Children = append(append(open.Children, held...), r)
			held = nil
		case single:
			if open != nil {
				held = append(held, r)
			} else {
				stack(r)
			}
		case stacked:
			flush()
			stack(r)
		case empty:
			if open == nil { // keep its padding as a gap
				stack(r)
			} else { // it may hold decoration
				held = append(held, r)
			}
		}
	}
	flush()
	for _, t := range out {
		if t.Kind == Table && allCentered(t) {
			t.Align = AlignCenter
		}
	}
	return out
}

// TextAlign returns the alignment of the first paragraph in a block.
func TextAlign(b *Block) (Align, bool) {
	if b.Kind == Paragraph {
		return b.Align, true
	}
	for _, ch := range b.Children {
		if a, ok := TextAlign(ch); ok {
			return a, true
		}
	}
	return AlignStart, false
}

func setTextAlign(b *Block, a Align) {
	if b.Kind == Paragraph {
		b.Align = a
	}
	for _, ch := range b.Children {
		setTextAlign(ch, a)
	}
}

func allCentered(t *Block) bool {
	for _, row := range t.Children {
		for _, cell := range row.Children {
			if a, ok := TextAlign(cell); ok && a != AlignCenter {
				return false
			}
		}
	}
	return true
}

// centered reports whether the table box itself is centred on the page.
func centered(n *html.Node, p css.Props) bool {
	return strings.EqualFold(attr(n, "align"), "center") ||
		p.Get("margin-left") == "auto" && p.Get("margin-right") == "auto"
}

// alignHeads lets a heading without its own alignment follow its column, so
// that "Price" stands above right-aligned prices.
func alignHeads(rows []*Block) {
	type column struct {
		align Align
		mixed bool
	}
	cols := map[int]*column{}
	for _, r := range rows {
		for _, cell := range r.Children {
			a, ok := TextAlign(cell)
			if r.Head || !ok || cell.Colspan > 1 {
				continue
			}
			c := cols[cell.Col]
			if c == nil {
				c = &column{align: a}
				cols[cell.Col] = c
			}
			c.mixed = c.mixed || c.align != a
		}
	}
	for _, r := range rows {
		for _, cell := range r.Children {
			c := cols[cell.Col]
			if a, _ := TextAlign(cell); r.Head && a == AlignStart && cell.Colspan == 1 && c != nil && !c.mixed {
				setTextAlign(cell, c.align)
			}
		}
	}
}
