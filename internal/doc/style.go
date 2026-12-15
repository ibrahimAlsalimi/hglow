package doc

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"hglow/internal/css"
)

// hidden reports whether an element and everything in it is invisible.
// A zero font-size is not handled here, because children may set their own.
func hidden(n *html.Node, p css.Props) bool {
	if hasAttr(n, "hidden") || p.Get("display") == "none" || p.Get("mso-hide") == "all" {
		return true
	}
	if v := p.Get("visibility"); v == "hidden" || v == "collapse" {
		return true
	}
	if v, err := strconv.ParseFloat(p.Get("opacity"), 64); err == nil && v < 0.05 {
		return true
	}
	if strings.HasPrefix(p.Get("overflow"), "hidden") {
		for _, prop := range []string{"max-height", "height", "max-width", "width"} {
			if v, ok := css.Length(p.Get(prop), 16); ok && v <= 1 {
				return true
			}
		}
	}
	return false
}

// tracking recognises images that are too small to be meant for the reader.
func tracking(n *html.Node, p css.Props) bool {
	for _, dim := range []string{"width", "height"} {
		v, ok := css.Length(p.Get(dim), 100)
		if !ok {
			v, ok = css.Length(attr(n, dim), 100)
		}
		if ok && v <= 2 {
			return true
		}
	}
	return false
}

func isBlock(n *html.Node, p css.Props) bool {
	switch p.Get("display") {
	case "block", "flex", "grid", "table", "list-item":
		return true
	case "inline", "inline-block":
		return false
	}
	return blockTags[n.DataAtom]
}

// applyTag applies what the tag itself means.
func applyTag(n *html.Node, c *context) {
	s := &c.style
	switch n.DataAtom {
	case atom.B, atom.Strong, atom.Th, atom.Dt,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		s.Bold = true
	case atom.I, atom.Em, atom.Cite, atom.Dfn, atom.Var, atom.Address:
		s.Italic = true
	case atom.U, atom.Ins:
		s.Underline = true
	case atom.S, atom.Strike, atom.Del:
		s.Strike = true
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		s.Code = true
	case atom.Pre:
		s.Code, c.pre, c.inPre, c.align = true, true, true, AlignLeft
	case atom.Mark:
		s.BG, s.FG = css.RGB(255, 255, 0), css.RGB(0, 0, 0)
	case atom.A:
		if hasAttr(n, "href") { // links do not inherit the text color
			s.FG = css.Color{}
		}
	case atom.Center:
		c.align, c.legacy = AlignCenter, true
	case atom.Table:
		// Browsers do the same: <td align=center> centres the table in it,
		// not the text of that table. CSS text-align does inherit.
		if c.legacy {
			c.align, c.legacy = AlignStart, false
		}
	}
}

// applyProps applies attributes and CSS, which override the tag.
func applyProps(n *html.Node, p css.Props, c *context) {
	switch strings.ToLower(attr(n, "dir")) {
	case "rtl":
		c.rtl = true
	case "ltr":
		c.rtl = false
	case "auto":
		c.rtl = startsRTL(n)
	}
	switch p.Get("direction") {
	case "rtl":
		c.rtl = true
	case "ltr":
		c.rtl = false
	}

	// align on these elements places the box itself, not the text in it.
	if n.DataAtom != atom.Table && n.DataAtom != atom.Img && n.DataAtom != atom.Hr {
		if setAlign(attr(n, "align"), c) {
			c.legacy = true
		}
	}
	if setAlign(p.Get("text-align"), c) {
		c.legacy = false
	}

	if fg, ok := css.ParseColor(p.Get("color")); ok && fg.IsSet() {
		c.style.FG = fg
	}
	if v, ok := css.Length(p.Get("font-size"), c.fontSize); ok {
		c.fontSize = v
	} else if p.Get("font-size") != "" { // a keyword such as "small"
		c.fontSize = 16
	}
	switch w := p.Get("font-weight"); w {
	case "bold", "bolder":
		c.style.Bold = true
	case "normal", "lighter":
		c.style.Bold = false
	default:
		if v, err := strconv.Atoi(w); err == nil {
			c.style.Bold = v >= 600
		}
	}
	switch p.Get("font-style") {
	case "italic", "oblique":
		c.style.Italic = true
	case "normal":
		c.style.Italic = false
	}
	deco := p.Get("text-decoration") + " " + p.Get("text-decoration-line")
	if strings.Contains(deco, "underline") {
		c.style.Underline = true
	}
	if strings.Contains(deco, "line-through") {
		c.style.Strike = true
	}
	switch ws := p.Get("white-space"); {
	case strings.HasPrefix(ws, "pre"):
		c.pre = true
	case ws == "normal":
		c.pre = false
	}
}

// setAlign reports whether v was a known alignment.
func setAlign(v string, c *context) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "left", "justify":
		c.align = AlignLeft
	case "right":
		c.align = AlignRight
	case "center", "middle":
		c.align = AlignCenter
	case "start":
		c.align = AlignStart
	case "end":
		c.align = AlignRight
		if c.rtl {
			c.align = AlignLeft
		}
	default:
		return false
	}
	return true
}

// margins returns the blank lines above and below an element. CSS can remove
// or add one, but never more: mail uses huge margins for looks.
func margins(n *html.Node, p css.Props, c context) (top, bottom int) {
	switch n.DataAtom {
	case atom.P, atom.Blockquote, atom.Pre, atom.Dl, atom.Figure, atom.Hr,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		top, bottom = 1, 1
	case atom.Ul, atom.Ol, atom.Menu, atom.Dir:
		if c.depth == 0 {
			top, bottom = 1, 1
		}
	}
	side := func(name string, def int) int {
		v, ok := css.Length(p.Get("margin-"+name), c.fontSize)
		switch {
		case !ok:
			return def
		case v >= 8:
			return 1
		}
		return 0
	}
	return side("top", top), side("bottom", bottom)
}
