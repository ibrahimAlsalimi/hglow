package render

import (
	"hglow/internal/css"
	"hglow/internal/doc"
)

// Theme adapts the sender's colors to the terminal.
type Theme struct {
	BG       css.Color // what unpainted text is drawn on
	Link     css.Color
	Warn     css.Color
	CodeFG   css.Color
	CodeBG   css.Color
	ButtonBG css.Color // for buttons without a color of their own
	NoColor  bool
}

// Dark returns the theme for dark terminals.
func Dark() Theme {
	return Theme{
		BG: css.RGB(0x1a, 0x1b, 0x1e), Link: css.RGB(0x7a, 0xb4, 0xff), Warn: css.RGB(0xff, 0xb8, 0x4d),
		CodeFG: css.RGB(0xf0, 0xa8, 0x7c), CodeBG: css.RGB(0x2c, 0x2e, 0x34), ButtonBG: css.RGB(0x3d, 0x41, 0x4d),
	}
}

// Light returns the theme for light terminals.
func Light() Theme {
	return Theme{
		BG: white, Link: css.RGB(0x0b, 0x57, 0xd0), Warn: css.RGB(0xa8, 0x47, 0x00),
		CodeFG: css.RGB(0x9c, 0x36, 0x12), CodeBG: css.RGB(0xee, 0xee, 0xf1), ButtonBG: css.RGB(0xd9, 0xdc, 0xe3),
	}
}

// ForBackground picks a theme for the terminal's real background color.
func ForBackground(bg css.Color) Theme {
	t := Dark()
	if css.Contrast(bg, black) > css.Contrast(bg, white) {
		t = Light()
	}
	t.BG = bg
	return t
}

var (
	white = css.RGB(255, 255, 255)
	black = css.RGB(0, 0, 0)
)

const (
	minContrast = 4.5 // WCAG AA, for text we place on the terminal background
	// Senders chose both colors of a painted box, so only step in when the
	// pair is really hard to read. White on mid red, at 4.2, is fine.
	minPainted = 3.0
)

// colors returns what to send to the terminal. An unset result means the
// terminal's default.
func (t Theme) colors(s doc.Style) (fg, bg css.Color) {
	if t.NoColor {
		return css.Color{}, css.Color{}
	}
	switch s.Mark {
	case doc.Match:
		return black, css.RGB(0xe6, 0xc3, 0x4a)
	case doc.Selected:
		return black, css.RGB(0xff, 0x8c, 0x42)
	}
	bg = s.BG
	switch {
	case bg.IsSet():
	case s.Button:
		bg = t.ButtonBG
	case s.Code:
		bg = t.CodeBG
	}
	surface, want := t.BG, minContrast
	if bg.IsSet() {
		surface = bg
	}
	fg = s.FG
	if s.BG.IsSet() {
		want = minPainted
	} else if fg.IsSet() {
		fg = fg.Over(white)
		// Near-black or near-white is simply "the text color" of the mail.
		// Our own default suits a background that we chose better.
		if fg.Neutral() && (max(fg.R, fg.G, fg.B) <= 0x5a || min(fg.R, fg.G, fg.B) >= 0xe6) {
			fg = css.Color{}
		}
	}

	switch {
	case s.Warn:
		fg, want = t.Warn, minContrast
	case fg.IsSet():
		fg = fg.Over(surface)
	case s.Link != 0 && !s.Button:
		fg = t.Link
	case s.Code && !s.BG.IsSet():
		fg = t.CodeFG
	case bg.IsSet():
		// CSS default text is black; on a dark box this becomes white.
		fg, want = black, 7
	default:
		return css.Color{}, bg
	}
	return css.Readable(fg, surface, want), bg
}
