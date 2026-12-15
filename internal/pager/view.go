package pager

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"hglow/internal/doc"
	"hglow/internal/layout"
	"hglow/internal/sanitize"
)

func (m *model) viewHeight() int { return max(m.height-len(m.status()), 1) }

func (m *model) View() tea.View {
	var rows []string
	if m.width > 0 && m.height > 0 {
		status := m.status()
		h := max(m.height-len(status), 1)
		marks := m.marks(m.top, m.top+h)
		for y := m.top; y < m.top+h; y++ {
			row := ""
			if y < len(m.lines) {
				row = m.draw.Line(m.highlight(m.lines[y], marks[y]))
			}
			rows = append(rows, row)
		}
		rows = append(rows, status...)
		rows = rows[len(rows)-m.height:] // a tiny window only fits the status
	}
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	v.WindowTitle = "hglow: " + m.opt.Name
	return v
}

// mark is a highlighted byte range of one line.
type mark struct {
	from, to int
	kind     doc.Mark
}

// marks collects the search results on the visible lines.
func (m *model) marks(first, last int) map[int][]mark {
	out := map[int][]mark{}
	for i, mt := range m.matches {
		if m.index.pos[mt.to-1].line < first {
			continue
		}
		if m.index.pos[mt.from].line >= last {
			break
		}
		kind := doc.Match
		if i == m.cur {
			kind = doc.Selected
		}
		for _, p := range m.index.pos[mt.from:mt.to] {
			l := out[p.line]
			if n := len(l); n > 0 && l[n-1].to == p.from && l[n-1].kind == kind {
				l[n-1].to = p.to
			} else if p.from < p.to {
				l = append(l, mark{p.from, p.to, kind})
			}
			out[p.line] = l
		}
	}
	return out
}

// highlight returns a copy of a line with the selected link and the search
// results marked, splitting segments where a mark begins or ends.
func (m *model) highlight(l layout.Line, marks []mark) layout.Line {
	link := 0
	if m.sel >= 0 {
		link = m.links[m.sel].link
	}
	var out layout.Line
	at := 0
	for _, s := range l.Segs {
		if link != 0 && s.Style.Link == link {
			s.Style.Mark = doc.Selected
		}
		text, end := s.Text, at+len(s.Text)
		emit := func(to int, k doc.Mark) {
			if to <= at {
				return
			}
			part := s
			part.Text = text[:to-at]
			part.Width = ansi.StringWidth(part.Text)
			if k != doc.NoMark {
				part.Style.Mark = k
			}
			out.Segs = append(out.Segs, part)
			text, at = text[to-at:], to
		}
		for _, k := range marks {
			if k.to > at && k.from < end {
				emit(max(k.from, at), doc.NoMark)
				emit(min(k.to, end), k.kind)
			}
		}
		emit(end, doc.NoMark)
	}
	return out
}

// status returns the rows at the bottom of the window. It has more than one
// row when a URL is too long for one: the reader must see all of it.
func (m *model) status() []string {
	bar := lipgloss.NewStyle()
	if m.opt.Theme.NoColor {
		bar = bar.Reverse(true)
	} else {
		bar = bar.Foreground(lipgloss.Color("#f2f2f2")).Background(lipgloss.Color("#3b4252"))
	}
	warn := bar.Bold(true)
	if !m.opt.Theme.NoColor {
		warn = warn.Background(lipgloss.Color("#a3261b"))
	}
	fill := func(st lipgloss.Style, s string) string {
		s = ansi.Truncate(s, m.width, "…")
		return st.Render(s + strings.Repeat(" ", max(m.width-ansi.StringWidth(s), 0)))
	}

	l := m.link()
	switch {
	case m.typing:
		count := fmt.Sprintf("  %d found", len(m.matches))
		query := sanitize.Text(m.query)
		// Keep the end of a long query visible, where the typing happens.
		if over := ansi.StringWidth(query) + len(count) + 2 - m.width; over > 0 {
			query = ansi.TruncateLeft(query, over, "")
		}
		return []string{fill(bar, "/"+query+"▏"+count)}
	case m.note != "":
		return []string{fill(bar, sanitize.Text(m.note))}
	case l != nil:
		var rows []string
		if l.Mismatch != "" {
			text := "⚠ The text shows another address. This link goes to " + l.Mismatch
			if m.confirm {
				text = "⚠ Press Enter again to open " + l.Mismatch
			}
			rows = append(rows, fill(warn, text))
		}
		url := strings.Split(ansi.Hardwrap(l.URL, max(m.width, 1), true), "\n")
		// Only a monster URL is cut: the text must keep some room.
		if limit := max(m.height/2, 1); len(url) > limit {
			url = url[:limit]
			url[limit-1] = ansi.Truncate(url[limit-1], max(m.width-2, 0), "") + " …"
		}
		for _, u := range url {
			rows = append(rows, fill(bar, u))
		}
		return rows
	}

	percent := 100
	if rest := len(m.lines) - (m.height - 1); rest > 0 {
		percent = min(m.top*100/rest, 100)
	}
	right := fmt.Sprintf(" %d%% ", percent)
	if n := len(m.matches); n > 0 {
		right = fmt.Sprintf(" match %d/%d %s", m.cur+1, n, right)
	}
	keys := "  / search  Tab links  q quit"
	if m.opt.Graphics && m.remote > 0 {
		keys = fmt.Sprintf("  i load %s", count(m.remote, "image")) + keys
	}
	if m.loading {
		keys = "  loading images ..."
	}
	left := " " + m.opt.Name
	if ansi.StringWidth(left+keys+right) < m.width {
		left += keys
	}
	left = ansi.Truncate(left, max(m.width-ansi.StringWidth(right), 0), "…")
	gap := max(m.width-ansi.StringWidth(left+right), 0)
	return []string{fill(bar, left+strings.Repeat(" ", gap)+right)}
}
