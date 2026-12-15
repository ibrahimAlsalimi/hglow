package doc

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"hglow/internal/css"
)

// Parse builds a Document from raw HTML. Broken HTML is not an error.
func Parse(data []byte) *Document {
	data = toUTF8(data)
	// With scripting off, <noscript> content is parsed as normal markup.
	root, err := html.ParseWithOptions(bytes.NewReader(data), html.ParseOptionEnableScripting(false))
	if err != nil {
		root = flatTree(data)
	}
	b := newBuilder()
	b.collectSheets(root)
	b.walk(root, context{fontSize: 16})
	b.closePara()
	settle(b.doc.Root)
	unstack(b.doc.Root, css.Color{})
	return b.doc
}

// toUTF8 decodes legacy charsets. Valid UTF-8 always wins over a <meta> tag:
// mail tools have usually converted the text already and left the tag as is.
func toUTF8(data []byte) []byte {
	if utf8.Valid(data) {
		return data
	}
	enc, _, _ := charset.DetermineEncoding(data[:min(len(data), 1024)], "")
	out, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return data
	}
	return out
}

// flatTree is the fallback for input the parser refuses, which in practice
// means more than 512 nested elements. It keeps text, links and line breaks.
func flatTree(data []byte) *html.Node {
	root := &html.Node{Type: html.DocumentNode}
	parent := root
	z := html.NewTokenizer(bytes.NewReader(data))
	var skip atom.Atom // inside this element, drop everything
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if z.Err() != io.EOF {
				root.AppendChild(&html.Node{Type: html.TextNode, Data: "[unreadable HTML]"})
			}
			return root
		}
		t := z.Token()
		switch {
		case skip != 0:
			if tt == html.EndTagToken && t.DataAtom == skip {
				skip = 0
			}
		case tt == html.TextToken:
			parent.AppendChild(&html.Node{Type: html.TextNode, Data: t.Data})
		case tt == html.StartTagToken && skipped[t.DataAtom]:
			skip = t.DataAtom
		case t.DataAtom == atom.A:
			parent = root
			if tt == html.StartTagToken {
				parent = &html.Node{Type: html.ElementNode, DataAtom: atom.A, Data: "a", Attr: t.Attr}
				root.AppendChild(parent)
			}
		case blockTags[t.DataAtom] || t.DataAtom == atom.Br:
			parent.AppendChild(&html.Node{Type: html.ElementNode, DataAtom: atom.Br, Data: "br"})
		}
	}
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			return true
		}
	}
	return false
}

func set(atoms ...atom.Atom) map[atom.Atom]bool {
	m := make(map[atom.Atom]bool, len(atoms))
	for _, a := range atoms {
		m[a] = true
	}
	return m
}

// skipped elements never show their contents.
var skipped = set(atom.Script, atom.Style, atom.Template, atom.Title, atom.Iframe,
	atom.Object, atom.Embed, atom.Svg, atom.Math, atom.Canvas, atom.Audio, atom.Video,
	atom.Select, atom.Textarea, atom.Input, atom.Datalist, atom.Noembed, atom.Noframes)

var blockTags = set(atom.Address, atom.Article, atom.Aside, atom.Blockquote, atom.Body,
	atom.Caption, atom.Center, atom.Dd, atom.Details, atom.Dialog, atom.Dir, atom.Div, atom.Dl,
	atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure, atom.Footer, atom.Form,
	atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Header, atom.Hgroup, atom.Hr,
	atom.Html, atom.Legend, atom.Li, atom.Main, atom.Menu, atom.Nav, atom.Ol, atom.P, atom.Pre,
	atom.Section, atom.Summary, atom.Table, atom.Tbody, atom.Td, atom.Tfoot, atom.Th,
	atom.Thead, atom.Tr, atom.Ul)

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }
