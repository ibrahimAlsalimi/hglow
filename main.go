// Command hglow shows HTML, mainly mail, as styled text in the terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"

	"hglow/internal/css"
	"hglow/internal/doc"
	"hglow/internal/layout"
	"hglow/internal/render"
)

const maxInput = 64 << 20 // bytes

var errUsage = errors.New("bad usage")

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		if errors.Is(err, errUsage) { // package flag has already explained it
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "hglow:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("hglow", flag.ContinueOnError)
	width := fs.Int("width", 0, "wrap at `N` columns (default: terminal width)")
	theme := fs.String("theme", "auto", "`dark`, light or auto: ask the terminal")
	noColor := fs.Bool("no-color", false, "keep bold and links but use no colors (also: NO_COLOR)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: hglow [flags] [file.html]\n\nReads standard input when no file is given.")
		fs.PrintDefaults()
	}
	files, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *width < 0 {
		return errors.New("--width must be positive")
	}

	if *theme != "auto" && *theme != "dark" && *theme != "light" {
		return fmt.Errorf("--theme must be dark, light or auto, not %q", *theme)
	}

	data, err := readInput(files)
	if err != nil {
		return err
	}
	d := doc.Parse(data)

	tty := term.IsTerminal(int(os.Stdout.Fd()))
	if *width == 0 {
		*width = 80
		if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
			*width = w
		}
	}
	lines := layout.Layout(d, *width)
	if !tty || os.Getenv("TERM") == "dumb" {
		return render.Plain(os.Stdout, lines)
	}
	t := render.Theme{NoColor: true}
	if !*noColor && os.Getenv("NO_COLOR") == "" {
		t = pickTheme(*theme)
	}
	return render.New(d, t).Write(os.Stdout, lines)
}

func pickTheme(name string) render.Theme {
	switch name {
	case "dark":
		return render.Dark()
	case "light":
		return render.Light()
	}
	// Ask on /dev/tty, because standard input may be the mail itself.
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return render.Dark()
	}
	defer tty.Close()
	bg, err := lipgloss.BackgroundColor(tty, tty)
	if err != nil || bg == nil {
		return render.Dark()
	}
	r, g, b, _ := bg.RGBA() // 16 bits per channel
	return render.ForBackground(css.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8)))
}

// parseArgs lets flags follow the file name, which package flag does not.
func parseArgs(fs *flag.FlagSet, args []string) (files []string, err error) {
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, errUsage
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return files, nil
		}
		if n := len(args) - len(rest); n > 0 && args[n-1] == "--" {
			return append(files, rest...), nil
		}
		files, args = append(files, rest[0]), rest[1:]
	}
}

func readInput(files []string) ([]byte, error) {
	in := os.Stdin
	switch {
	case len(files) > 1:
		return nil, errors.New("only one file at a time")
	case len(files) == 1 && files[0] != "-":
		f, err := os.Open(files[0])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		in = f
	case len(files) == 0 && term.IsTerminal(int(os.Stdin.Fd())):
		return nil, errors.New("no input; give a file or pipe HTML in (see hglow -h)")
	}
	data, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err == nil && len(data) > maxInput {
		err = fmt.Errorf("input is larger than %d MiB", maxInput>>20)
	}
	return data, err
}
