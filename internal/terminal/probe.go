// Package terminal asks the terminal what it can do.
package terminal

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"hglow/internal/css"
)

// Info describes the terminal. The zero value means "nothing known".
type Info struct {
	BG           css.Color // unset if the terminal did not say
	Graphics     bool      // speaks the Kitty graphics protocol
	CellW, CellH int       // size of a character cell in pixels
}

const timeout = time.Second

// Probe asks on /dev/tty, because standard input may be the mail itself. The
// last question is one that every terminal answers, so a terminal that
// ignores the others costs no waiting time.
func Probe() Info {
	info := Info{CellW: 10, CellH: 20}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return info
	}
	defer tty.Close()
	fd := int(tty.Fd())
	info.CellW, info.CellH = CellSize(fd)

	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return info
	}
	raw := *old
	raw.Lflag &^= unix.ICANON | unix.ECHO
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 0, 1 // read returns after 0.1 s
	if unix.IoctlSetTermios(fd, unix.TCSETS, &raw) != nil {
		return info
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, old)

	const (
		askBG       = "\x1b]11;?\x1b\\"
		askGraphics = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
		askDevice   = "\x1b[c"
	)
	if _, err := unix.Write(fd, []byte(askBG+askGraphics+askDevice)); err != nil {
		return info
	}
	var reply []byte
	buf := make([]byte, 512)
	for start := time.Now(); time.Since(start) < timeout && len(reply) < 1<<16; {
		n, err := unix.Read(fd, buf)
		if err != nil && err != unix.EINTR {
			break
		}
		reply = append(reply, buf[:max(n, 0)]...)
		if i := bytes.Index(reply, []byte("\x1b[?")); i >= 0 && bytes.IndexByte(reply[i:], 'c') > 0 {
			break
		}
	}
	info.BG = parseBG(string(reply))
	info.Graphics = bytes.Contains(reply, []byte("\x1b_Gi=31;OK"))
	return info
}

// parseBG reads "ESC ] 11 ; rgb:RRRR/GGGG/BBBB".
func parseBG(reply string) css.Color {
	_, rest, ok := strings.Cut(reply, "\x1b]11;rgb")
	if !ok {
		return css.Color{}
	}
	_, rest, _ = strings.Cut(rest, ":") // "rgb:" or "rgba:"
	if end := strings.IndexAny(rest, "\x1b\x07"); end >= 0 {
		rest = rest[:end]
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 {
		return css.Color{}
	}
	var v [3]uint8
	for i := range v {
		n, err := strconv.ParseUint(parts[i], 16, 16)
		if err != nil {
			return css.Color{}
		}
		v[i] = uint8(n * 255 / (1<<(4*len(parts[i])) - 1))
	}
	return css.RGB(v[0], v[1], v[2])
}

// CellSize returns the pixel size of a cell, or a typical one if unknown.
func CellSize(fd int) (w, h int) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 || ws.Xpixel == 0 || ws.Ypixel == 0 {
		return 10, 20
	}
	return max(int(ws.Xpixel/ws.Col), 1), max(int(ws.Ypixel/ws.Row), 1)
}
