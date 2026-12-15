package picture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"time"

	"hglow/internal/doc"
	"hglow/internal/sanitize"
)

const (
	timeout   = 10 * time.Second // for one image, including redirects
	maxImages = 100              // per mail
	workers   = 4
)

// Remote reports whether showing an image needs the network.
func Remote(src string) bool {
	_, ok := remoteURL(src)
	return ok
}

// Embedded reports whether the image is part of the mail itself.
func Embedded(src string) bool { return isData(src) }

func remoteURL(src string) (string, bool) {
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	u, ok := sanitize.URL(src)
	return u, ok && strings.HasPrefix(u, "http")
}

// Load loads the images that are wanted. The result is keyed by the 1-based
// image number. Everything that is neither data: nor http(s) is ignored, so a
// mail can never make us read a local file.
func Load(images []doc.Image, want func(doc.Image) bool) map[int]*Picture {
	return newFetcher(false).load(images, want)
}

type fetcher struct{ client *http.Client }

func newFetcher(allowPrivate bool) *fetcher {
	dialer := &net.Dialer{Timeout: timeout}
	if !allowPrivate {
		// Checked on the resolved address, right before connecting, so a
		// public name that points to a private address does not get through.
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !public(ap.Addr()) {
				return fmt.Errorf("%s is not a public address", ap.Addr())
			}
			return nil
		}
	}
	direct := &http.Transport{
		DialContext: dialer.DialContext, ResponseHeaderTimeout: timeout,
		MaxResponseHeaderBytes: 64 << 10, ForceAttemptHTTP2: true,
	}
	// A configured proxy must be honoured, or we would reveal the address it
	// is there to hide. The proxy itself is often local.
	proxied := &http.Transport{
		Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: timeout,
		MaxResponseHeaderBytes: 64 << 10, ForceAttemptHTTP2: true,
	}
	return &fetcher{&http.Client{
		Timeout: timeout,
		Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if p, err := http.ProxyFromEnvironment(r); err != nil || p != nil {
				if a, err := netip.ParseAddr(r.URL.Hostname()); !allowPrivate && err == nil && !public(a) {
					return nil, errors.New("not a public address")
				}
				return proxied.RoundTrip(r)
			}
			return direct.RoundTrip(r)
		}),
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			if _, ok := sanitize.URL(r.URL.String()); !ok {
				return errors.New("redirect to an unsupported address")
			}
			r.Header.Del("Referer")
			return nil
		},
		// No cookie jar: nothing is stored or sent back.
	}}
}

// roundTrip adapts a function to http.RoundTripper.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var sharedSpace = netip.MustParsePrefix("100.64.0.0/10") // carrier-grade NAT

func public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !sharedSpace.Contains(a)
}

func (f *fetcher) load(images []doc.Image, want func(doc.Image) bool) map[int]*Picture {
	// Group by source, so that a repeated image is loaded once.
	ids := map[string][]int{}
	var order []string
	for i, img := range images {
		if !want(img) || !isData(img.Src) && !Remote(img.Src) {
			continue
		}
		if ids[img.Src] == nil {
			if len(order) == maxImages {
				continue
			}
			order = append(order, img.Src)
		}
		ids[img.Src] = append(ids[img.Src], i+1)
	}

	out := map[int]*Picture{}
	var mu sync.Mutex // guards out
	var wg sync.WaitGroup
	jobs := make(chan string)
	for range workers {
		wg.Go(func() {
			for src := range jobs {
				p, err := f.get(src)
				if err != nil {
					continue // its description stays in the text
				}
				mu.Lock()
				for _, id := range ids[src] {
					out[id] = p
				}
				mu.Unlock()
			}
		})
	}
	for _, src := range order {
		jobs <- src
	}
	close(jobs)
	wg.Wait()
	return out
}

func (f *fetcher) get(src string) (*Picture, error) {
	if isData(src) {
		data, err := parseData(src)
		if err != nil {
			return nil, err
		}
		return decode(data)
	}
	url, ok := remoteURL(src)
	if !ok {
		return nil, errors.New("unsupported address")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// Say as little as possible. An unusual name would identify the reader.
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("image is too large")
	}
	return decode(data)
}
