// Command hglow shows HTML, mainly mail, as styled text in the terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"hglow/internal/css"
	"hglow/internal/doc"
	"hglow/internal/layout"
	"hglow/internal/pager"
	"hglow/internal/picture"
	"hglow/internal/render"
	"hglow/internal/sanitize"
	"hglow/internal/terminal"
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
	page := fs.Bool("p", false, "open in an interactive pager")
	theme := fs.String("theme", "auto", "`dark`, light or auto: ask the terminal")
	images := fs.Bool("images", false, "load remote images (the sender can notice)")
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

	if !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("TERM") == "dumb" {
		if *width == 0 {
			*width = 80
		}
		return render.Plain(os.Stdout, layout.Layout(d, *width))
	}

	colors := !*noColor && os.Getenv("NO_COLOR") == ""
	var info terminal.Info
	embedded, remote := false, false
	for _, img := range d.Images {
		embedded = embedded || picture.Embedded(img.Src)
		remote = remote || picture.Remote(img.Src)
	}
	if colors && *theme == "auto" || embedded || remote && (*images || *page) {
		info = terminal.Probe()
	}
	t := render.Theme{NoColor: true}
	if colors {
		t = pickTheme(*theme, info.BG)
	}
	if *page {
		return pager.Run(d, pager.Options{Theme: t, Width: *width, Name: name(d, files),
			Graphics: info.Graphics, Remote: *images, CellW: info.CellW, CellH: info.CellH})
	}
	if *width == 0 {
		*width = 80
		if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
			*width = w
		}
	}
	if !info.Graphics {
		if *images && remote { // and do not load what we cannot show
			fmt.Fprintln(os.Stderr, "hglow: this terminal cannot show images (no Kitty graphics)")
		}
		return render.New(d, t).Write(os.Stdout, layout.Layout(d, *width))
	}
	set := picture.NewSet(d.Images, info.CellW, info.CellH)
	set.Add(picture.Load(d.Images, func(i doc.Image) bool { return *images || picture.Embedded(i.Src) }))
	lines := layout.WithImages(d, *width, set.Size)
	if _, err := os.Stdout.WriteString(set.Sync(lines)); err != nil {
		return err
	}
	r := render.New(d, t)
	r.ImageRow = set.Row
	return r.Write(os.Stdout, lines)
}

func pickTheme(name string, bg css.Color) render.Theme {
	switch {
	case name == "light":
		return render.Light()
	case name == "auto" && bg.IsSet():
		return render.ForBackground(bg)
	}
	return render.Dark()
}

// name is what the pager calls the document.
func name(d *doc.Document, files []string) string {
	if d.Title != "" {
		return d.Title
	}
	if len(files) > 0 && files[0] != "-" {
		return sanitize.Text(filepath.Base(files[0]))
	}
	return "stdin"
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
