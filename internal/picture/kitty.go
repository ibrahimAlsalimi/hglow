package picture

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi/kitty"

	"hglow/internal/css"
	"hglow/internal/doc"
	"hglow/internal/layout"
)

// maxCells is the largest row or column number a placeholder can express.
const maxCells = 297

// Set holds the pictures of one document and knows what the terminal has
// already been told about them.
//
// A picture is sent once. A "virtual placement" then says how many cells it
// covers, and the text contains placeholder characters, one per cell, whose
// color is the picture's number and whose accents give row and column. To the
// terminal they are ordinary text, so they scroll and get overwritten as such.
type Set struct {
	images       []doc.Image
	pics         map[int]*Picture
	base         int            // added to image numbers to get terminal ids
	sent         map[int][2]int // cols and rows of the current placement
	CellW, CellH int
	Hidden       bool
}

// NewSet returns an empty set. The ids start at a random number, because the
// images of an earlier run may still be on screen further up.
func NewSet(images []doc.Image, cellW, cellH int) *Set {
	return &Set{images: images, pics: map[int]*Picture{}, sent: map[int][2]int{},
		base: 1<<16 + rand.IntN(1<<24-1<<17), CellW: max(cellW, 1), CellH: max(cellH, 1)}
}

// Add adds loaded pictures.
func (s *Set) Add(pics map[int]*Picture) {
	for id, p := range pics {
		s.pics[id] = p
	}
}

// Has reports whether a picture is loaded.
func (s *Set) Has(id int) bool { return s.pics[id] != nil }

// Size implements layout.Sizer.
func (s *Set) Size(id, maxCols int) (cols, rows int) {
	p := s.pics[id]
	if p == nil || s.Hidden || p.W <= 2 || p.H <= 2 || maxCols < 1 || id > 1<<16 {
		return 0, 0
	}
	w, h := float64(p.W), float64(p.H)
	want := s.images[id-1]
	switch {
	case want.W > 0 && want.H > 0:
		w, h = float64(want.W), float64(want.H)
	case want.W > 0:
		w, h = float64(want.W), h*float64(want.W)/w
	case want.H > 0:
		w, h = w*float64(want.H)/h, float64(want.H)
	}
	// Mail is designed for text about 18 pixels high. Keep images in
	// proportion to the text when the terminal uses a larger font.
	zoom := max(float64(s.CellH)/18, 1)
	cw, ch := w*zoom/float64(s.CellW), h*zoom/float64(s.CellH) // size in cells
	fit := min(1, float64(min(maxCols, maxCells))/cw, 60/ch)
	cols = min(max(int(cw*fit+0.5), 1), maxCols, maxCells)
	rows = min(max(int(ch*fit+0.5), 1), maxCells)
	return cols, rows
}

// Sync returns the escape codes that bring the terminal up to date with the
// images in lines. It is empty if nothing changed.
func (s *Set) Sync(lines []layout.Line) string {
	need := map[int][2]int{}
	for _, l := range lines {
		for _, seg := range l.Segs {
			if seg.ImgRow > 0 {
				need[seg.Style.Image] = [2]int{seg.Width, seg.ImgRows}
			}
		}
	}
	var ids []int
	for id := range need {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		size := need[id]
		old, known := s.sent[id]
		if old == size {
			continue
		}
		if !known {
			if !s.transmit(&b, id) {
				continue
			}
		} else { // drop the old placement, keep the picture
			fmt.Fprintf(&b, "\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", s.base+id)
		}
		fmt.Fprintf(&b, "\x1b_Ga=p,U=1,i=%d,c=%d,r=%d,q=2\x1b\\", s.base+id, size[0], size[1])
		s.sent[id] = size
	}
	return b.String()
}

func (s *Set) transmit(b *strings.Builder, id int) bool {
	var data bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&data, s.pics[id].Img) != nil {
		return false
	}
	text := base64.StdEncoding.EncodeToString(data.Bytes())
	first := fmt.Sprintf("a=t,f=100,i=%d,q=2,", s.base+id) // q=2: send no answers
	for text != "" {
		n := min(len(text), kitty.MaxChunkSize)
		more := 0
		if n < len(text) {
			more = 1
		}
		fmt.Fprintf(b, "\x1b_G%sm=%d;%s\x1b\\", first, more, text[:n])
		first, text = "", text[n:]
	}
	return true
}

// Clear returns the codes that remove all pictures from the terminal.
func (s *Set) Clear() string {
	var b strings.Builder
	for id := range s.sent {
		fmt.Fprintf(&b, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", s.base+id)
	}
	clear(s.sent)
	return b.String()
}

// Row returns the placeholders for one row of an image, counted from 1, and
// the color that carries its id.
func (s *Set) Row(id, row, cols int) (string, css.Color) {
	n := s.base + id
	var b strings.Builder
	for c := range cols {
		b.WriteRune(kitty.Placeholder)
		b.WriteRune(kitty.Diacritic(row - 1))
		b.WriteRune(kitty.Diacritic(c))
	}
	return b.String(), css.RGB(uint8(n>>16), uint8(n>>8), uint8(n))
}
