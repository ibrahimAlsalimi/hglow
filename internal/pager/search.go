package pager

import (
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"

	"hglow/internal/layout"
)

// index is the text of all lines joined together, so that a search also finds
// phrases that are wrapped. Decoration, line ends and repeated spaces count as
// one space; case, accents and Arabic vowel marks are ignored.
type index struct {
	runes []rune
	pos   []pos // where each rune came from
	start []int // per line: index of its first rune
}

// pos is a byte range in a line's text.
type pos struct{ line, from, to int }

// match is a range of index.runes.
type match struct{ from, to int }

func newIndex(lines []layout.Line) index {
	var ix index
	space := true
	for y, l := range lines {
		ix.start = append(ix.start, len(ix.runes))
		at := 0
		for _, s := range l.Segs {
			if s.Style.Faint || s.ImgRow > 0 { // not text of the mail
				at += len(s.Text)
				continue
			}
			for i, r := range s.Text {
				from := at + i
				to := from + len(string(r))
				if unicode.IsSpace(r) {
					if !space {
						ix.runes = append(ix.runes, ' ')
						ix.pos = append(ix.pos, pos{y, from, to})
					}
					space = true
					continue
				}
				if f, ok := fold(r); ok {
					ix.runes = append(ix.runes, f)
					ix.pos = append(ix.pos, pos{y, from, to})
					space = false
				} else if n := len(ix.pos); n > 0 && ix.pos[n-1].line == y {
					ix.pos[n-1].to = to // a mark belongs to the letter before it
				}
			}
			at += len(s.Text)
		}
		if !space {
			ix.runes = append(ix.runes, ' ')
			ix.pos = append(ix.pos, pos{y, at, at})
			space = true
		}
	}
	return ix
}

func fold(r rune) (rune, bool) {
	if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0, false
	}
	return unicode.ToLower(r), true
}

func foldString(s string) []rune {
	var out []rune
	for _, r := range strings.Join(strings.Fields(s), " ") {
		if f, ok := fold(r); ok {
			out = append(out, f)
		}
	}
	return out
}

func (ix index) find(query string) []match {
	q := foldString(query)
	if len(q) == 0 {
		return nil
	}
	var out []match
	for i := 0; i+len(q) <= len(ix.runes); {
		k := 0
		for k < len(q) && ix.runes[i+k] == q[k] {
			k++
		}
		if k == len(q) {
			out = append(out, match{i, i + k})
			i += k
		} else {
			i++
		}
	}
	return out
}

// before returns how much text lies above a line. Together with lineAt it
// finds the same place again after the text was wrapped differently.
func (ix index) before(line int) int {
	if line < len(ix.start) {
		return ix.start[line]
	}
	return len(ix.runes)
}

func (ix index) lineAt(n int) int {
	if n == 0 {
		return 0 // stay above blank lines at the very top
	}
	return max(sort.SearchInts(ix.start, n+1)-1, 0)
}

func (m *model) setQuery(q string) {
	m.query = q
	m.search()
	m.scroll(m.origin)
	for i, mt := range m.matches { // first result from where we started
		if m.index.pos[mt.from].line >= m.origin {
			m.cur = i
			break
		}
	}
	if m.cur < 0 && len(m.matches) > 0 {
		m.cur = 0
	}
	m.showMatch()
}

func (m *model) search() {
	m.matches, m.cur = m.index.find(m.query), -1
}

func (m *model) step(dir int) {
	n := len(m.matches)
	if n == 0 {
		m.note = "nothing to find, press / to search"
		if m.query != "" {
			m.note = "not found: " + m.query
		}
		return
	}
	if m.cur < 0 && dir < 0 {
		m.cur = 0
	}
	m.cur = (m.cur + dir + n) % n
	m.showMatch()
}

func (m *model) showMatch() {
	if m.cur >= 0 {
		mt := m.matches[m.cur]
		m.reveal(m.index.pos[mt.from].line, m.index.pos[mt.to-1].line)
	}
}

// promptKey handles a key while the search prompt is open.
func (m *model) promptKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc":
		m.typing = false
		m.setQuery("")
	case "enter":
		m.typing = false
		if m.query != "" && len(m.matches) == 0 {
			m.note = "not found: " + m.query
		}
	case "backspace":
		if m.query == "" {
			m.typing = false
			break
		}
		last := ""
		for g := uniseg.NewGraphemes(m.query); g.Next(); {
			last = g.Str()
		}
		m.setQuery(strings.TrimSuffix(m.query, last))
	case "ctrl+u":
		m.setQuery("")
	default:
		if msg.Text != "" {
			m.setQuery(m.query + msg.Text)
		}
	}
	return nil
}
