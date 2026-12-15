// Package pager is the interactive viewer. It follows Bubble Tea's pattern:
// Update turns the old state and a message into the new state, and View draws
// the state. Slow work runs in commands, which report back with a message.
package pager

import (
	"errors"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"hglow/internal/doc"
	"hglow/internal/layout"
	"hglow/internal/picture"
	"hglow/internal/render"
	"hglow/internal/terminal"
)

// Options configures Run.
type Options struct {
	Theme render.Theme
	Width int    // fixed text width, or 0 to follow the window
	Name  string // shown in the status bar

	Graphics     bool // the terminal can show images
	Remote       bool // load remote images right away
	CellW, CellH int
}

// Run shows the document until the user quits.
func Run(d *doc.Document, o Options) error {
	var opts []tea.ProgramOption
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		// The mail came in on stdin, so the keys come from the terminal itself.
		tty, err := os.Open("/dev/tty")
		if err != nil {
			return errors.New("the pager needs a terminal to read keys from")
		}
		defer tty.Close()
		opts = append(opts, tea.WithInput(tty))
	}
	if o.Graphics {
		// Kitty stores images separately for the normal and the alternate
		// screen. Embedded images can be ready before Bubble Tea has switched
		// screens, and would then be sent to the wrong one.
		os.Stdout.WriteString("\x1b[?1049h")
		defer os.Stdout.WriteString("\x1b[?1049l")
	}
	_, err := tea.NewProgram(newModel(d, o), opts...).Run()
	return err
}

// place is where a link appears on screen, in lines.
type place struct{ link, first, last int }

type model struct {
	doc  *doc.Document
	opt  Options
	draw *render.Renderer

	width, height int // window
	lines         []layout.Line
	top           int // first visible line

	links   []place // in reading order
	sel     int     // index into links, -1 for none
	confirm bool    // Enter was pressed once on a suspicious link

	index   index
	typing  bool // the search prompt is open
	query   string
	matches []match
	cur     int // index into matches, -1 for none
	origin  int // top when the prompt was opened

	pics    *picture.Set
	remote  int // remote images that are not loaded
	loading bool

	note string // one-time message in the status bar

	// open and copyText are variables so that tests start no programs.
	open     func(url string) tea.Cmd
	copyText func(s string) tea.Cmd
	load     func([]doc.Image, func(doc.Image) bool) map[int]*picture.Picture
}

func newModel(d *doc.Document, o Options) *model {
	m := &model{
		doc: d, opt: o, draw: render.New(d, o.Theme),
		sel: -1, cur: -1, open: openURL, copyText: copyToClipboard,
		pics: picture.NewSet(d.Images, o.CellW, o.CellH), load: picture.Load,
	}
	m.draw.ImageRow = m.pics.Row
	for _, img := range d.Images {
		if picture.Remote(img.Src) {
			m.remote++
		}
	}
	return m
}

func (m *model) Init() tea.Cmd {
	if !m.opt.Graphics {
		return nil
	}
	if m.opt.Remote && m.remote > 0 {
		m.loading = true
		return m.loadImages(func(doc.Image) bool { return true }, true)
	}
	// Embedded images need no network, so they are always shown.
	return m.loadImages(func(i doc.Image) bool { return picture.Embedded(i.Src) }, false)
}

// noteMsg is the result of a command that only has something to say.
type noteMsg string

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.opt.Graphics { // the font size may have changed
			m.pics.CellW, m.pics.CellH = terminal.CellSize(int(os.Stdout.Fd()))
		}
		return m, m.relayout()
	case picturesMsg:
		return m, m.gotImages(msg)
	case noteMsg:
		m.note = string(msg)
	case tea.PasteMsg:
		if m.typing {
			m.setQuery(m.query + strings.Join(strings.Fields(msg.Content), " "))
		}
	case tea.KeyPressMsg:
		m.note = ""
		if m.typing {
			return m, m.promptKey(msg)
		}
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *model) key(k string) tea.Cmd {
	if k != "enter" {
		m.confirm = false
	}
	page := max(m.viewHeight()-2, 1) // keep two lines of context
	switch k {
	case "q", "ctrl+c":
		return m.quit()
	case "i":
		return m.toggleImages()
	case "j", "down":
		m.scroll(m.top + 1)
	case "k", "up":
		m.scroll(m.top - 1)
	case "pgdown", "space", "f", "ctrl+f":
		m.scroll(m.top + page)
	case "pgup", "b", "ctrl+b":
		m.scroll(m.top - page)
	case "d", "ctrl+d":
		m.scroll(m.top + page/2)
	case "u", "ctrl+u":
		m.scroll(m.top - page/2)
	case "g", "home":
		m.scroll(0)
	case "G", "end":
		m.scroll(len(m.lines))
	case "/":
		m.typing, m.origin = true, m.top
		m.setQuery("")
	case "n":
		m.step(1)
	case "N":
		m.step(-1)
	case "tab":
		m.moveLink(1)
	case "shift+tab":
		m.moveLink(-1)
	case "enter":
		return m.openLink()
	case "y":
		if l := m.link(); l != nil {
			return m.copyText(l.URL)
		}
		m.note = "no link selected, press Tab first"
	case "esc":
		m.sel = -1
		m.query = ""
		m.search()
	}
	return nil
}

// scroll shows line top first, as far as the document allows.
func (m *model) scroll(top int) {
	m.top = max(min(top, len(m.lines)-m.viewHeight()), 0)
}

// reveal scrolls just enough to show lines first to last, with a little
// context around them.
func (m *model) reveal(first, last int) {
	h := m.viewHeight()
	margin := min(2, max(h-(last-first+1), 0)/2)
	if last+margin >= m.top+h {
		m.scroll(last + margin - h + 1)
	}
	if first-margin < m.top {
		m.scroll(first - margin)
	}
}

// quit removes the images, which would otherwise stay in the terminal's memory.
func (m *model) quit() tea.Cmd {
	if s := m.pics.Clear(); s != "" {
		return tea.Sequence(tea.Raw(s), tea.Quit)
	}
	return tea.Quit
}

// relayout wraps the text again and keeps the same text at the top. The
// command it returns tells the terminal about new image sizes.
func (m *model) relayout() tea.Cmd {
	width := m.width
	if m.opt.Width > 0 {
		width = min(width, m.opt.Width)
	}
	read := m.index.before(m.top)
	link := 0
	if m.sel >= 0 {
		link = m.links[m.sel].link
	}

	m.lines = layout.WithImages(m.doc, width, m.pics.Size)
	m.index = newIndex(m.lines)
	m.links, m.sel = findLinks(m.lines), -1
	for i, p := range m.links {
		if p.link == link {
			m.sel = i
		}
	}
	cur := m.cur
	m.search()
	m.cur = min(cur, len(m.matches)-1)
	m.scroll(m.index.lineAt(read))
	if s := m.pics.Sync(m.lines); s != "" {
		// Draw again afterwards: placeholders that came before their image
		// would stay empty.
		return tea.Sequence(tea.Raw(s), tea.ClearScreen)
	}
	return nil
}

func findLinks(lines []layout.Line) []place {
	var out []place
	at := map[int]int{}
	for y, l := range lines {
		for _, s := range l.Segs {
			id := s.Style.Link
			if id == 0 {
				continue
			}
			if i, ok := at[id]; ok {
				out[i].last = y
				continue
			}
			at[id] = len(out)
			out = append(out, place{id, y, y})
		}
	}
	return out
}

// link returns the selected link, or nil.
func (m *model) link() *doc.Link {
	if m.sel < 0 {
		return nil
	}
	return &m.doc.Links[m.links[m.sel].link-1]
}

// moveLink selects the next or previous link. If the current one is out of
// sight, it starts from what is on screen.
func (m *model) moveLink(dir int) {
	n := len(m.links)
	if n == 0 {
		m.note = "no links"
		return
	}
	bottom := m.top + m.viewHeight() // before the status bar changes height
	seen := m.sel >= 0 && m.links[m.sel].last >= m.top && m.links[m.sel].first < bottom
	next := -1
	switch {
	case seen:
		next = (m.sel + dir + n) % n
	case dir > 0:
		next = 0
		for i := n - 1; i >= 0 && m.links[i].last >= m.top; i-- {
			next = i
		}
	default:
		next = n - 1
		for i := 0; i < n && m.links[i].first < bottom; i++ {
			next = i
		}
	}
	m.sel = next
	m.reveal(m.links[next].first, m.links[next].last)
}

func (m *model) openLink() tea.Cmd {
	l := m.link()
	if l == nil {
		m.note = "no link selected, press Tab first"
		return nil
	}
	if l.Mismatch != "" && !m.confirm {
		m.confirm = true
		return nil
	}
	m.confirm = false
	m.note = "opening ..."
	return m.open(l.URL)
}
