package doc

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"hglow/internal/css"
	"hglow/internal/sanitize"
)

// elem adapts *html.Node to css.Element.
type elem struct{ n *html.Node }

func (e elem) Tag() string       { return e.n.Data }
func (e elem) ID() string        { return attr(e.n, "id") }
func (e elem) Classes() []string { return strings.Fields(attr(e.n, "class")) }

func (e elem) Parent() css.Element {
	if p := e.n.Parent; p != nil && p.Type == html.ElementNode {
		return elem{p}
	}
	return nil
}

// collectSheets reads every <style> in the document before anything is built,
// because a rule also applies to elements that come before it.
func (b *builder) collectSheets(n *html.Node) {
	if n.DataAtom == atom.Style && css.MediaApplies(attr(n, "media")) {
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			b.sheet.Add(ch.Data)
		}
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		b.collectSheets(ch)
	}
}

// legacy translates old color attributes to CSS of the lowest priority.
func legacy(n *html.Node) []css.Decl {
	var out []css.Decl
	use := func(attribute, property string) {
		v := strings.TrimSpace(attr(n, attribute))
		if _, ok := css.ParseLegacyColor(v); !ok {
			return
		}
		if _, ok := css.ParseColor(v); !ok {
			v = "#" + v
		}
		out = append(out, css.Decl{Name: property, Value: v})
	}
	use("bgcolor", "background-color")
	switch n.DataAtom {
	case atom.Font:
		use("color", "color")
	case atom.Body:
		use("text", "color")
	}
	return out
}

var white = css.RGB(255, 255, 255)

// background returns an element's own background as an opaque color.
func background(p css.Props) css.Color {
	for _, prop := range []string{"background-color", "gradient-color"} {
		if c, ok := css.ParseColor(p.Get(prop)); ok && c.IsSet() {
			return c.Over(white)
		}
	}
	return css.Color{}
}

// isPaper recognises white and light grey, the colors of the "page" itself.
// They are not painted: on a dark terminal they would turn the whole mail
// into a glaring white box.
func isPaper(c css.Color) bool { return c.Neutral() && c.Luminance() > 0.75 }

// settle decides which backgrounds stay. A colored block with a paper block
// inside is the desk the page lies on, so it is not painted either.
func settle(b *Block) (paper, visible bool) {
	visible = len(b.Spans) > 0
	for _, ch := range b.Children {
		p, v := settle(ch)
		paper = paper || p && v
		visible = visible || v
	}
	if paper {
		b.BG = css.Color{}
	}
	return paper || b.paper, visible
}

// unstack removes a background equal to the one it lies on, which would only
// add a second margin.
func unstack(b *Block, under css.Color) {
	if b.BG == under {
		b.BG = css.Color{}
	}
	if b.BG.IsSet() {
		under = b.BG
	}
	for _, ch := range b.Children {
		unstack(ch, under)
	}
}

// buttonColor decides whether a link is drawn as a button. The color may be
// unset for a button that only has a border.
func buttonColor(n *html.Node, p css.Props, c context) (css.Color, bool) {
	em := c.fontSize
	padded := false
	for _, side := range []string{"top", "left"} {
		v, ok := css.Length(p.Get("padding-"+side), em)
		padded = padded || ok && v >= 4
	}
	boxed := padded || p.Get("display") == "inline-block"
	if bg := background(p); bg.IsSet() && (boxed || !isPaper(bg)) {
		return bg, true
	}
	if c.buttonBG.IsSet() {
		return c.buttonBG, true
	}
	named := slices.ContainsFunc(elem{n}.Classes(), func(s string) bool {
		s = strings.ToLower(s)
		return s == "btn" || s == "button" || strings.HasPrefix(s, "btn-") || strings.HasPrefix(s, "button-")
	})
	return css.Color{}, named || padded && strings.Contains(p.Get("border"), "solid")
}

// onlyLink reports whether the only thing in n is one link with a short text.
func onlyLink(n *html.Node) bool {
	const maxLabel = 40
	var link *html.Node
	var visit func(n *html.Node) bool // false: something else is in there
	visit = func(n *html.Node) bool {
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			switch {
			case ch.Type == html.TextNode && !sanitize.Blank(ch.Data):
				return false
			case ch.DataAtom == atom.Img || ch.DataAtom == atom.Button:
				return false
			case ch.DataAtom == atom.A && hasAttr(ch, "href"):
				if link != nil {
					return false
				}
				link = ch
			case !visit(ch):
				return false
			}
		}
		return true
	}
	if !visit(n) || link == nil || containsBlock(link) {
		return false
	}
	if _, ok := sanitize.URL(attr(link, "href")); !ok {
		return false
	}
	var label strings.Builder
	var read func(*html.Node)
	read = func(n *html.Node) {
		if n.Type == html.TextNode {
			label.WriteString(n.Data)
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			read(ch)
		}
	}
	read(link)
	text := collapse(label.String())
	return !sanitize.Blank(text) && len([]rune(text)) <= maxLabel
}

func containsBlock(n *html.Node) bool {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if blockTags[ch.DataAtom] || containsBlock(ch) {
			return true
		}
	}
	return false
}

// padding returns the blank lines inside an element. Small values only make
// sense in pixels.
func padding(p css.Props, c context) (top, bottom int) {
	side := func(name string) int {
		if v, ok := css.Length(p.Get("padding-"+name), c.fontSize); ok && v >= 12 {
			return 1
		}
		return 0
	}
	return side("top"), side("bottom")
}
