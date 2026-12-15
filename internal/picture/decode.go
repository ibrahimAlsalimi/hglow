// Package picture loads images and shows them with the Kitty graphics protocol.
package picture

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // each of these registers a decoder
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxBytes  = 10 << 20   // per image, compressed
	maxPixels = 25_000_000 // refuse "decompression bombs" before decoding
	maxSide   = 1200       // larger pictures are scaled down before use
)

// Picture is a decoded image.
type Picture struct {
	Img  image.Image
	W, H int // original size in pixels
}

func decode(data []byte) (p *Picture, err error) {
	// Decoders see hostile input. A bug in one must not take the mail down.
	defer func() {
		if r := recover(); r != nil {
			p, err = nil, fmt.Errorf("broken image: %v", r)
		}
	}()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return nil, errors.New("image has too many pixels")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return &Picture{shrink(img), cfg.Width, cfg.Height}, nil
}

func shrink(img image.Image) image.Image {
	b := img.Bounds()
	side := max(b.Dx(), b.Dy())
	if side <= maxSide {
		return img
	}
	w, h := max(b.Dx()*maxSide/side, 1), max(b.Dy()*maxSide/side, 1)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	return out
}

func isData(src string) bool {
	return len(src) >= 5 && strings.EqualFold(src[:5], "data:")
}

// parseData returns the contents of a data: URL.
func parseData(src string) ([]byte, error) {
	head, body, ok := strings.Cut(src[len("data:"):], ",")
	if !ok {
		return nil, errors.New("bad data: URL")
	}
	if !strings.Contains(strings.ToLower(head), ";base64") {
		s, err := url.PathUnescape(body)
		return []byte(s), err
	}
	if strings.Contains(body, "%") {
		if s, err := url.PathUnescape(body); err == nil {
			body = s
		}
	}
	body = strings.TrimRight(strings.Join(strings.Fields(body), ""), "=")
	if len(body)/4*3 > maxBytes {
		return nil, errors.New("image is too large")
	}
	return base64.RawStdEncoding.DecodeString(body)
}
