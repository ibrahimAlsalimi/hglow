package sanitize

import (
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// maxURL bounds what we are willing to send to the terminal or to xdg-open.
const maxURL = 8192

// URL normalises a link target. ok is false unless the result is an absolute
// http, https or mailto URL made only of printable ASCII, which is what makes
// it safe to embed in an escape sequence and to pass to xdg-open.
func URL(raw string) (clean string, ok bool) {
	// Browsers ignore control characters and surrounding space in href.
	raw = strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return -1
		}
		return r
	}, raw)
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURL {
		return "", false
	}
	scheme, rest, found := strings.Cut(raw, ":")
	if !found {
		return "", false
	}
	scheme = strings.ToLower(scheme)
	web := scheme == "http" || scheme == "https"
	if !web && scheme != "mailto" {
		return "", false
	}
	if web {
		// Browsers read "\" as "/" before the query. Doing the same keeps
		// https://evil.com\@good.com from looking like good.com to us.
		end := strings.IndexAny(rest, "?#")
		if end < 0 {
			end = len(rest)
		}
		rest = strings.ReplaceAll(rest[:end], `\`, "/") + rest[end:]
	}

	u, err := url.Parse(scheme + ":" + fixPercent(rest))
	if err != nil {
		return "", false
	}
	if web {
		host, err := asciiHost(u.Hostname())
		if err != nil || host == "" {
			return "", false
		}
		if strings.Contains(host, ":") { // IPv6
			host = "[" + host + "]"
		}
		if p := u.Port(); p != "" {
			host += ":" + p
		}
		u.Host = host
	} else {
		if u.Opaque == "" {
			return "", false
		}
		u.RawQuery = dropAttachments(u.RawQuery)
	}
	clean = escapeNonASCII(u.String())
	return clean, len(clean) <= maxURL
}

// dropAttachments removes the non-standard mailto parameters that make some
// mail clients attach a local file.
func dropAttachments(query string) string {
	var keep []string
	for _, kv := range strings.Split(query, "&") {
		k, _, _ := strings.Cut(kv, "=")
		if name, err := url.QueryUnescape(k); err != nil || strings.HasPrefix(strings.ToLower(name), "attach") {
			continue
		}
		keep = append(keep, kv)
	}
	return strings.Join(keep, "&")
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// fixPercent escapes a '%' that does not start a valid escape. Browsers accept
// those, net/url does not.
func fixPercent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteByte(s[i])
		if s[i] == '%' && !(i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2])) {
			b.WriteString("25")
		}
	}
	return b.String()
}

func escapeNonASCII(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; c <= 0x20 || c >= 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// asciiHost converts an internationalised name to its xn-- form, so that a
// lookalike such as "раypal.com" is visible for what it is.
func asciiHost(host string) (string, error) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for i := 0; i < len(host); i++ {
		if host[i] >= 0x80 {
			return idna.Lookup.ToASCII(host)
		}
	}
	return host, nil
}

// Host returns the host a cleaned URL leads to. For mailto it is the domain of
// the first address.
func Host(clean string) string {
	u, err := url.Parse(clean)
	if err != nil {
		return ""
	}
	if u.Scheme == "mailto" {
		addr, _, _ := strings.Cut(u.Opaque, ",")
		if addr, err = url.PathUnescape(addr); err != nil {
			return ""
		}
		_, domain, _ := strings.Cut(addr, "@")
		return strings.ToLower(Text(domain))
	}
	return u.Hostname()
}

// Mismatch compares the domain a link shows with the one it opens. It returns
// the real host when the text names a different site, and "" otherwise.
// Subdomains of one registrable domain count as the same site.
func Mismatch(text, clean string) string {
	real := Host(clean)
	if real == "" {
		return ""
	}
	for _, word := range strings.Fields(Text(text)) {
		if shown := domainIn(word); shown != "" && site(shown) != site(real) {
			return real
		}
	}
	return ""
}

func site(host string) string {
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	return host
}

// fileLike holds top-level domains that are far more often file extensions
// when they appear as a bare "name.ext".
var fileLike = map[string]bool{
	"md": true, "sh": true, "py": true, "rs": true, "pl": true, "cc": true,
	"zip": true, "mov": true, "so": true, "ps": true, "app": true,
}

// domainIn returns the domain a word displays, or "" if it is not one.
func domainIn(word string) string {
	word = strings.ToLower(strings.Trim(word, "()[]<>{}\"'“”‘’«»,;:!?…."))
	explicit := false
	if i := strings.Index(word, "://"); i >= 0 {
		word, explicit = word[i+3:], true
	}
	if i := strings.IndexAny(word, `/?#\`); i >= 0 {
		word = word[:i]
	}
	if i := strings.LastIndexByte(word, '@'); i >= 0 {
		word, explicit = word[i+1:], true
	}
	word, _, _ = strings.Cut(word, ":")
	if !strings.Contains(word, ".") {
		return ""
	}
	host, err := asciiHost(word)
	if err != nil {
		return ""
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return ""
		}
	}
	suffix, icann := publicsuffix.PublicSuffix(host)
	if !icann && !strings.Contains(suffix, ".") {
		return "" // not a real top-level domain: "node.js", "v1.2"
	}
	if !explicit && strings.Count(host, ".") == 1 && fileLike[suffix] {
		return ""
	}
	return host
}
