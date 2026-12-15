package doc

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/unicode/bidi"

	"hglow/internal/css"
	"hglow/internal/sanitize"
)

// nbsp is the no-break space, spelled out because it is invisible in source.
const nbsp = "\xc2\xa0"

// context is the inherited state on the way down the tree. It is passed by
// value, so a child's changes never leak back to its parent or siblings.
type context struct {
	style    Style
	align    Align
	legacy   bool // align came from an attribute, which nested tables reset
	rtl      bool
	pre      bool
	inPre    bool // inside <pre>, not just white-space: pre
	fontSize float64
	list     *list
	depth    int // list nesting

	buttonBG css.Color // background of a cell that only holds a link
}

type list struct {
	ordered bool
	typ     string
	next    int
	step    int
	plain   bool // list-style: none
}

// builder consumes the HTML tree and appends to the block tree.
type builder struct {
	doc   *Document
	sheet css.Sheet
	cur   *Block // container that new blocks go into
	para  *Block // open paragraph, or nil
	space bool   // the open paragraph ends in collapsible whitespace

	shown strings.Builder // all visible text so far, to recover link texts
}

func newBuilder() *builder {
	root := &Block{Kind: Container}
	return &builder{doc: &Document{Root: root}, cur: root}
}

func (b *builder) walk(n *html.Node, c context) {
	switch n.Type {
	case html.TextNode:
		b.text(n.Data, c)
	case html.DocumentNode:
		b.children(n, c)
	case html.ElementNode:
		b.element(n, c)
	}
}

func (b *builder) children(n *html.Node, c context) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		b.walk(ch, c)
	}
}

func (b *builder) element(n *html.Node, c context) {
	if n.DataAtom == atom.Title && n.Namespace == "" && b.doc.Title == "" && n.FirstChild != nil {
		b.doc.Title = collapse(sanitize.Text(n.FirstChild.Data))
	}
	if n.Namespace != "" || skipped[n.DataAtom] {
		return
	}
	props, c, ok := b.enter(n, c)
	if !ok {
		return
	}
	switch n.DataAtom {
	case atom.Table:
		b.table(n, props, c)
		return
	case atom.Head:
		// Only <title> matters here, and it must not be hidden by accident.
		b.children(n, c)
		return
	case atom.Br:
		b.lineBreak(c)
		return
	case atom.Img:
		b.image(n, props, c)
		return
	case atom.A:
		b.link(n, props, c)
		return
	case atom.Button:
		b.button(n, props, c, background(props))
		return
	}
	b.flow(n, props, c)
}

// enter computes the style of an element from that of its parent. ok is false
// if the element is hidden.
func (b *builder) enter(n *html.Node, c context) (props css.Props, inner context, ok bool) {
	props = css.Cascade(legacy(n), b.sheet.Match(elem{n}), css.ParseDecls(attr(n, "style")))
	if hidden(n, props) {
		return nil, c, false
	}
	applyTag(n, &c)
	applyProps(n, props, &c)
	return props, c, true
}

// flow handles an element that is only a box around its children.
func (b *builder) flow(n *html.Node, props css.Props, c context) {
	if !isBlock(n, props) {
		if bg := background(props); bg.IsSet() && !isPaper(bg) {
			c.style.BG = bg
		}
		if n.DataAtom == atom.Q {
			b.text("“", c)
			defer b.text("”", c)
		}
		b.children(n, c)
		return
	}
	blk, c := b.box(n, props, c)
	b.into(blk, func() { b.children(n, c) })
}

// into makes blk the current container while f runs. No paragraph stays open
// across its borders.
func (b *builder) into(blk *Block, f func()) {
	b.closePara()
	b.shown.WriteByte(' ')
	parent := b.cur
	b.cur = blk
	f()
	b.closePara()
	b.shown.WriteByte(' ')
	b.cur = parent
	parent.Children = append(parent.Children, blk)
}

// box creates the block for an element and the context for its children.
func (b *builder) box(n *html.Node, props css.Props, c context) (*Block, context) {
	blk := &Block{Kind: Container, Align: c.align, RTL: c.rtl}
	blk.Top, blk.Bottom = margins(n, props, c)
	blk.PadTop, blk.PadBottom = padding(props, c)
	if bg := background(props); bg.IsSet() && n.DataAtom != atom.Body && n.DataAtom != atom.Html {
		switch {
		case isPaper(bg):
			blk.paper = true
		case onlyLink(n):
			c.buttonBG = bg // <td bgcolor><a> is how mail spells "button"
		default:
			blk.BG = bg
			c.style.BG = css.Color{}
		}
	}
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		blk.Kind, blk.Level = Heading, int(n.Data[1]-'0')
	case atom.Blockquote:
		blk.Kind = Quote
	case atom.Dd:
		blk.Kind = Indent
	case atom.Hr:
		blk.Kind = Rule
	case atom.Ul, atom.Ol, atom.Menu, atom.Dir:
		c.list = newList(n, props)
		c.depth++
		if c.align == AlignCenter { // keep the text next to its bullet
			c.align = AlignStart
		}
	case atom.Li:
		blk.Kind, blk.Marker = ListItem, marker(n, props, c)
	}
	return blk, c
}

func (b *builder) link(n *html.Node, props css.Props, c context) {
	url, ok := sanitize.URL(attr(n, "href"))
	if !ok { // anchors, relative links, javascript:, file: ... stay plain text
		b.flow(n, props, c)
		return
	}
	b.doc.Links = append(b.doc.Links, Link{URL: url})
	id := len(b.doc.Links)
	c.style.Link = id

	start := b.shown.Len()
	if bg, ok := buttonColor(n, props, c); ok {
		b.button(n, props, c, bg)
	} else {
		b.flow(n, props, c)
	}
	text := collapse(b.shown.String()[start:])

	l := &b.doc.Links[id-1]
	l.Text = text
	if l.Mismatch = sanitize.Mismatch(text, url); l.Mismatch != "" {
		c.style = Style{Warn: true}
		b.add(" ⚠ goes to "+l.Mismatch+" ", c)
		b.space = true
	}
}

// button draws an element as a padded box. The padding is no-break space, so
// it sticks to the label when lines are wrapped.
func (b *builder) button(n *html.Node, props css.Props, c context, bg css.Color) {
	c.buttonBG = css.Color{}
	if containsBlock(n) {
		b.flow(n, props, c)
		return
	}
	block := isBlock(n, props)
	outside := c
	outside.style = Style{}
	if block {
		b.closePara()
	} else if b.para != nil && !b.space {
		b.add(" ", outside)
	}
	c.style.Button, c.style.BG = true, bg
	pad := c
	pad.style.Underline, pad.style.Strike = false, false
	b.add(nbsp+nbsp, pad)
	b.space = true
	b.children(n, c)
	b.add(nbsp+nbsp, pad)
	if block {
		b.closePara()
		return
	}
	b.add(" ", outside)
	b.space = true
}

func (b *builder) image(n *html.Node, props css.Props, c context) {
	if tracking(n, props) {
		return
	}
	src := strings.TrimSpace(attr(n, "src"))
	alt := collapse(sanitize.Text(attr(n, "alt")))
	label := "[image: " + alt + "]"
	if alt == "" {
		if src == "" {
			return
		}
		label = "[image]"
		if hasAttr(n, "alt") { // alt="" marks pure decoration
			label = Decoration
		}
	}
	b.doc.Images = append(b.doc.Images, Image{Src: src, Alt: alt,
		W: pixels(n, props, "width"), H: pixels(n, props, "height")})
	c.style.Image = len(b.doc.Images)
	block := isBlock(n, props)
	if block {
		b.closePara()
	}
	b.add(label, c)
	b.shown.WriteString(alt)
	if block {
		b.closePara()
	}
}

// pixels reads a fixed image dimension. Relative ones, such as 100%, are left
// to the layout.
func pixels(n *html.Node, p css.Props, name string) int {
	for _, v := range []string{p.Get(name), attr(n, name)} {
		if px, ok := css.Length(v, 16); ok && px > 0 && px < 10000 && !strings.Contains(v, "%") {
			return int(px)
		}
	}
	return 0
}

// text adds document text, collapsing whitespace the way a browser does.
func (b *builder) text(s string, c context) {
	if c.fontSize <= 2 { // preheader trick: text too small to see
		return
	}
	s = sanitize.Text(s)
	b.shown.WriteString(s)
	if c.pre {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.NewReplacer("\t", "    ", "\r", "\n", "\f", "").Replace(s)
		if s != "" {
			b.add(s, c)
			b.space = false
		}
		return
	}
	var out strings.Builder
	space := b.space || b.para == nil
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			if !space {
				out.WriteByte(' ')
			}
			space = true
			continue
		}
		out.WriteRune(r)
		space = false
	}
	if out.Len() > 0 {
		b.add(out.String(), c)
		b.space = space
	}
}

// add appends clean text to the open paragraph, opening one if needed.
func (b *builder) add(s string, c context) {
	if b.para == nil {
		b.para = &Block{Kind: Paragraph, Align: c.align, RTL: c.rtl}
		if c.inPre {
			b.para.Kind = Pre
		}
	}
	b.space = false
	p := b.para
	if k := len(p.Spans); k > 0 && p.Spans[k-1].Style == c.style {
		p.Spans[k-1].Text += s
		return
	}
	p.Spans = append(p.Spans, Span{s, c.style})
}

func (b *builder) lineBreak(c context) {
	c.style = Style{}
	b.add("\n", c)
	b.shown.WriteByte(' ')
	b.space = true // swallow whitespace at the start of the next line
}

// closePara finishes the open paragraph. Line breaks and blanks at its edges
// become margins, and one without visible text becomes a Spacer.
func (b *builder) closePara() {
	p := b.para
	b.para, b.space = nil, false
	if p == nil {
		return
	}
	var all strings.Builder
	for _, s := range p.Spans {
		all.WriteString(s.Text)
	}
	text := all.String()
	if sanitize.Blank(text) {
		if strings.ContainsAny(text, "\n"+nbsp) {
			b.cur.Children = append(b.cur.Children, &Block{Kind: Spacer, Top: 1})
		}
		return
	}
	if p.Kind == Pre {
		trimBlankLines(p)
	} else {
		lead, trail := edges(p.Spans)
		if strings.Contains(text[:lead], "\n") {
			p.Top = 1
		}
		if strings.Count(text[trail:], "\n") > 1 { // a single final <br> is invisible
			p.Bottom = 1
		}
		cut(p, lead, trail)
	}
	b.cur.Children = append(b.cur.Children, p)
}

// edges returns the byte range of the text without surrounding whitespace.
// The padding of a button is not whitespace in this sense.
func edges(spans []Span) (lead, trail int) {
	const space = " \n" + nbsp
	for _, s := range spans {
		trail += len(s.Text)
	}
	for _, s := range spans {
		n := len(s.Text) - len(strings.TrimLeft(s.Text, space))
		if s.Style.Button {
			n = 0
		}
		lead += n
		if n < len(s.Text) {
			break
		}
	}
	for i := len(spans) - 1; i >= 0; i-- {
		s := spans[i]
		n := len(s.Text) - len(strings.TrimRight(s.Text, space))
		if s.Style.Button {
			n = 0
		}
		trail -= n
		if n < len(s.Text) {
			break
		}
	}
	return lead, trail
}

func trimBlankLines(p *Block) {
	var all strings.Builder
	for _, s := range p.Spans {
		all.WriteString(s.Text)
	}
	text := all.String()
	end := len(strings.TrimRight(text, " \n"))
	start := 0
	for { // drop leading lines that are blank, but keep indentation
		i := strings.IndexByte(text[start:end], '\n')
		if i < 0 || strings.TrimSpace(text[start:start+i]) != "" {
			break
		}
		start += i + 1
	}
	cut(p, start, end)
}

// cut keeps only bytes [from, to) of the paragraph's text.
func cut(p *Block, from, to int) {
	var spans []Span
	pos := 0
	for _, s := range p.Spans {
		lo, hi := max(from-pos, 0), min(to-pos, len(s.Text))
		pos += len(s.Text)
		if lo < hi {
			s.Text = s.Text[lo:hi]
			spans = append(spans, s)
		}
	}
	p.Spans = spans
}

func newList(n *html.Node, props css.Props) *list {
	l := &list{ordered: n.DataAtom == atom.Ol, typ: attr(n, "type"), next: 1, step: 1}
	if hasAttr(n, "reversed") {
		l.next, l.step = 0, -1
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.DataAtom == atom.Li {
				l.next++
			}
		}
	}
	if v, err := strconv.Atoi(attr(n, "start")); err == nil {
		l.next = v
	}
	style := props.Get("list-style-type") + " " + props.Get("list-style")
	for _, f := range strings.Fields(style) {
		switch f {
		case "none":
			l.plain = true
		case "lower-alpha", "lower-latin":
			l.typ = "a"
		case "upper-alpha", "upper-latin":
			l.typ = "A"
		case "lower-roman":
			l.typ = "i"
		case "upper-roman":
			l.typ = "I"
		}
	}
	return l
}

func marker(n *html.Node, props css.Props, c context) string {
	l := c.list
	if l == nil || !l.ordered {
		if l != nil && l.plain || props.Get("list-style-type") == "none" || props.Get("list-style") == "none" {
			return ""
		}
		return []string{"•", "◦", "▪"}[min(max(c.depth-1, 0), 2)]
	}
	if v, err := strconv.Atoi(attr(n, "value")); err == nil {
		l.next = v
	}
	num := l.next
	l.next += l.step
	if l.plain {
		return ""
	}
	return number(num, l.typ) + "."
}

func number(n int, typ string) string {
	switch {
	case (typ == "a" || typ == "A") && n > 0:
		s := ""
		for ; n > 0; n = (n - 1) / 26 {
			s = string(rune('a'+(n-1)%26)) + s
		}
		if typ == "A" {
			return strings.ToUpper(s)
		}
		return s
	case (typ == "i" || typ == "I") && n > 0 && n < 4000:
		s := ""
		for _, r := range []struct {
			v int
			s string
		}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"},
			{50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
			for ; n >= r.v; n -= r.v {
				s += r.s
			}
		}
		if typ == "I" {
			return strings.ToUpper(s)
		}
		return s
	}
	return strconv.Itoa(n)
}

// startsRTL implements dir="auto": the first strong character decides.
func startsRTL(n *html.Node) bool {
	rtl, done := false, false
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			for _, r := range n.Data {
				p, _ := bidi.LookupRune(r)
				switch p.Class() {
				case bidi.L:
					done = true
				case bidi.R, bidi.AL:
					rtl, done = true, true
				}
				if done {
					return
				}
			}
		}
		for ch := n.FirstChild; ch != nil && !done; ch = ch.NextSibling {
			if !skipped[ch.DataAtom] {
				visit(ch)
			}
		}
	}
	visit(n)
	return rtl
}
