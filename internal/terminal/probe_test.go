package terminal

import (
	"testing"

	"hglow/internal/css"
)

func TestParseBG(t *testing.T) {
	for in, want := range map[string]css.Color{
		"\x1b]11;rgb:1111/2222/ffff\x1b\\\x1b[?62c": css.RGB(0x11, 0x22, 0xff),
		"\x1b]11;rgb:ff/80/00\x07":                  css.RGB(255, 128, 0),
		"\x1b]11;rgba:0000/0000/0000/8000\x1b\\":    css.RGB(0, 0, 0),
		"\x1b[?62c":                                 {},
		"\x1b]11;rgb:zz/1/1\x07":                    {},
		"\x1b]11;rgb:":                              {},
	} {
		if got := parseBG(in); got != want {
			t.Errorf("parseBG(%q) = %v, want %v", in, got, want)
		}
	}
}
