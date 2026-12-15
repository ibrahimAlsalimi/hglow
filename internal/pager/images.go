package pager

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"hglow/internal/doc"
	"hglow/internal/picture"
)

// picturesMsg delivers loaded images.
type picturesMsg struct {
	pics   map[int]*picture.Picture
	remote bool // the user asked for remote images
}

func (m *model) loadImages(want func(doc.Image) bool, remote bool) tea.Cmd {
	images, load := m.doc.Images, m.load // the command must not touch m
	return func() tea.Msg { return picturesMsg{load(images, want), remote} }
}

func (m *model) gotImages(msg picturesMsg) tea.Cmd {
	m.pics.Add(msg.pics)
	if msg.remote {
		m.loading = false
		missing := 0
		for i, img := range m.doc.Images {
			if picture.Remote(img.Src) && !m.pics.Has(i+1) {
				missing++
			}
		}
		m.remote = missing
		if missing > 0 {
			m.note = count(missing, "image") + " could not be loaded, i tries again"
		}
	}
	return m.relayout()
}

// toggleImages loads remote images the first time, and after that hides and
// shows all images.
func (m *model) toggleImages() tea.Cmd {
	switch {
	case !m.opt.Graphics:
		m.note = "this terminal cannot show images"
	case len(m.doc.Images) == 0:
		m.note = "no images"
	case m.loading:
	case m.remote > 0 && !m.pics.Hidden:
		m.loading = true
		have := map[string]bool{} // a second try only asks for what is missing
		for i, img := range m.doc.Images {
			have[img.Src] = have[img.Src] || m.pics.Has(i+1)
		}
		return m.loadImages(func(i doc.Image) bool { return !have[i.Src] }, true)
	default:
		m.pics.Hidden = !m.pics.Hidden
		return m.relayout()
	}
	return nil
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
