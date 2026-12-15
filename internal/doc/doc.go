// Package doc turns HTML into a tree of styled blocks. The tree does not know
// how wide the screen is; package layout decides that.
package doc

import "hglow/internal/css"

// Style is how a run of text looks. It is a plain comparable value, so runs
// can be merged with ==.
type Style struct {
	Bold, Italic, Underline, Strike, Code bool
	Button                                bool // a link or button drawn as a colored box
	Faint                                 bool // decoration drawn by hglow: bullets, quote bars
	Warn                                  bool // warnings added by hglow, never by the mail
	Link                                  int  // 1-based index into Document.Links, 0 = none
	Image                                 int  // 1-based index into Document.Images, 0 = none

	// Mark is set by the pager, never by the document.
	Mark Mark

	// FG and BG are the sender's colors, unset if there are none. They are
	// not yet adapted to the terminal: package render does that.
	FG, BG css.Color
}

// Mark highlights text in the pager.
type Mark uint8

const (
	NoMark   Mark = iota
	Match         // a search result
	Selected      // the current search result or link
)

// Span is a run of text in one style. "\n" inside it is a forced line break.
type Span struct {
	Text  string
	Style Style
}

// Link is a target that passed sanitize.URL.
type Link struct {
	URL      string
	Text     string
	Mismatch string // real host, when Text shows a different domain
}

// Image is an image the document refers to. Nothing is loaded here.
type Image struct {
	Src, Alt string
	W, H     int // size the sender asked for in pixels, 0 if not given
}

// Decoration stands in the text for an image without a description. It is
// only seen if the image is shown.
const Decoration = "\ufffc"

// Align is horizontal alignment. The zero value follows the text direction.
type Align int

const (
	AlignStart Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Kind says what a Block is.
type Kind int

const (
	Container Kind = iota // only groups its children
	Paragraph             // text in Spans
	Pre                   // like Paragraph, but whitespace is kept and lines are not justified
	Heading               // container, Level 1-6
	ListItem              // container with a Marker
	Quote                 // container drawn with a bar
	Indent                // container shifted inwards
	Rule                  // horizontal line
	Spacer                // only its margins matter
	Table                 // children are Rows, drawn in columns
	Row                   // children are Cells
	Cell                  // container at column Col of a Row
)

// Block is a node of the tree. Which fields are used depends on Kind.
type Block struct {
	Kind        Kind
	Level       int
	Marker      string
	Spans       []Span
	Children    []*Block
	Align       Align
	RTL         bool
	Top, Bottom int // margins in lines; adjacent ones collapse to the larger

	// BG fills the whole width of the block. PadTop and PadBottom are blank
	// lines inside it; without a BG they act like margins.
	BG                css.Color
	PadTop, PadBottom int

	// Table
	Cols  int  // number of columns
	Ruled bool // a data table: draw lines between columns
	// Row
	Head, Foot bool
	// Cell
	Col, Colspan int

	paper bool // had a near-white background, see settle
}

// Document is a parsed mail.
type Document struct {
	Title  string
	Root   *Block
	Links  []Link
	Images []Image
}
