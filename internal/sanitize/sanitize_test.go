package sanitize

import "testing"

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"a\x1b[31mb":               "a[31mb",
		"a\x1b]52;c;eA==\x07b":     "a]52;c;eA==b",
		"c1:\u009b2J":              "c1:2J",
		"exe\u202efdp":             "exefdp",
		"pay\u200bpal":             "paypal",
		"👩\u200d💻":                 "👩\u200d💻", // emoji need the joiner
		"می\u200cخواهم":            "می\u200cخواهم",
		"x\U0010eeee\u0305y":       "x\u0305y",
		"keep\ttabs\nand newlines": "keep\ttabs\nand newlines",
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com/a?b=c#d":                       "https://example.com/a?b=c#d",
		" HTTPS://EXAMPLE.com/a b ":                         "https://example.com/a%20b",
		"https://example.com/100%":                          "https://example.com/100%25",
		"https://example.com/\x1b]8;;\x07x":                 "https://example.com/]8;;x",
		"ht\ntps://example.com/":                            "https://example.com/",
		"https://example.com/إدارة?x=رقم":                   "https://example.com/%D8%A5%D8%AF%D8%A7%D8%B1%D8%A9?x=%D8%B1%D9%82%D9%85",
		"https://раypal.com/":                               "https://xn--ypal-43d9g.com/",
		`https://evil.com\@good.com/`:                       "https://evil.com/@good.com/",
		"http://[::1]:8080/x":                               "http://[::1]:8080/x",
		"mailto:a@example.com?subject=Hi&cc=b":              "mailto:a@example.com?subject=Hi&cc=b",
		"mailto:a@example.com?attach=/etc/passwd&subject=x": "mailto:a@example.com?subject=x",
		"mailto:a@example.com?%61ttachment=/etc/passwd":     "mailto:a@example.com",
		// refused
		"javascript:alert(1)": "", "java\nscript:alert(1)": "", "file:///etc/passwd": "",
		"data:text/html,x": "", "#top": "", "/relative": "", "//example.com/": "",
		"tel:+123": "", "": "", "https://": "", "https:example.com": "", "mailto:": "",
		"--help": "", "http://a b.com/": "",
	} {
		got, ok := URL(in)
		if got != want && (ok || want != "") || ok != (want != "") {
			t.Errorf("URL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestMismatch(t *testing.T) {
	for _, c := range []struct{ text, url, want string }{
		{"https://www.paypal.com/login", "https://evil.example.net/", "evil.example.net"},
		{"Log in at paypal.com.", "https://paypal.com.evil.net/", "paypal.com.evil.net"},
		{"paypal.com", "https://paypal.com@evil.net/", "evil.net"},
		{"example.co.uk", "https://other.co.uk/", "other.co.uk"},
		{"help@bank.com", "mailto:x@evil.net", "evil.net"},
		{"www.example.com/help", "https://shop.example.com/", ""},
		{"EXAMPLE.com", "https://example.com/", ""},
		{"Click here", "https://evil.net/", ""},
		{"README.md", "https://github.com/x", ""},
		{"Node.js v1.2.3", "https://nodejs.org/", ""},
		{"https://README.md/", "https://github.com/x", "github.com"},
		{"раypal.com", "https://paypal.com/", "paypal.com"},
	} {
		if got := Mismatch(c.text, c.url); got != c.want {
			t.Errorf("Mismatch(%q, %q) = %q, want %q", c.text, c.url, got, c.want)
		}
	}
}
