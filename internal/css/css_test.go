package css

import (
	"maps"
	"testing"
)

func TestParseInline(t *testing.T) {
	for in, want := range map[string]Props{
		"color: red; COLOR:blue":                         {"color": "blue"},
		"color:red !important;color:blue":                {"color": "red"},
		"background:url(data:image/png;base64,AA;B);a:b": {"background-color": "transparent", "a": "b"},
		`font-family:"a;b";x:y`:                          {"font-family": `"a;b"`, "x": "y"},
		"a:b/* c:d; */;e:f/*":                            {"a": "b", "e": "f"},
		";;:;color;x:":                                   {},
	} {
		if got := Cascade(ParseDecls(in)); !maps.Equal(got, want) {
			t.Errorf("ParseInline(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestLength(t *testing.T) {
	for in, want := range map[string]float64{"0": 0, "12px": 12, "1.5em": 15, "50%": 5, "3pt": 4, "-1px": -1} {
		if got, ok := Length(in, 10); !ok || got != want {
			t.Errorf("Length(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "auto", "px", "calc(1px)"} {
		if _, ok := Length(in, 10); ok {
			t.Errorf("Length(%q) should fail", in)
		}
	}
}

func TestSide(t *testing.T) {
	p := Cascade(ParseDecls("margin:1px 2px 3px; margin-left:9px"))
	for side, want := range map[string]string{"top": "1px", "right": "2px", "bottom": "3px", "left": "9px"} {
		if got := p.Get("margin-" + side); got != want {
			t.Errorf("%s = %q, want %q", side, got, want)
		}
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]Color{
		"#abc": RGB(0xaa, 0xbb, 0xcc), "#A1B2C3": RGB(0xa1, 0xb2, 0xc3), "#11223380": {0x11, 0x22, 0x33, 0x80},
		"Red": RGB(255, 0, 0), "rgb(1, 2,3)": RGB(1, 2, 3), "rgb(100% 0% 0%)": RGB(255, 0, 0),
		"rgba(0,0,0,.5)": {0, 0, 0, 128}, "hsl(120,100%,50%)": RGB(0, 255, 0), "hsl(240deg 100% 50% / 1)": RGB(0, 0, 255),
		"transparent": {}, "rgb(999,-5,0)": RGB(255, 0, 0),
	} {
		if got, ok := ParseColor(in); !ok || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "#", "#12", "#ggg", "inherit", "rgb(", "rgb(1,2)", "url(x)", "ffffff"} {
		if c, ok := ParseColor(in); ok {
			t.Errorf("ParseColor(%q) = %v, should fail", in, c)
		}
	}
	if c, ok := ParseLegacyColor("ffffff"); !ok || c != RGB(255, 255, 255) {
		t.Errorf("legacy color without # = %v, %v", c, ok)
	}
}

func TestBackground(t *testing.T) {
	for in, want := range map[string]string{
		"background:#fff url(x.png) no-repeat":                        "#fff",
		"background:url(x.png)":                                       "transparent",
		"background:linear-gradient(90deg, rgb(1,2,3) 0%, #fff 100%)": "rgb(1,2,3)",
		"background:red;background-color:blue":                        "blue",
		"background-color:blue;background:red":                        "red",
		"background-color:blue !important;background:red":             "blue",
	} {
		if got := Cascade(ParseDecls(in)).Get("background-color"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// node is a minimal Element for selector tests.
type node struct {
	tag, id string
	classes []string
	parent  *node
}

func (n *node) Tag() string       { return n.tag }
func (n *node) ID() string        { return n.id }
func (n *node) Classes() []string { return n.classes }
func (n *node) Parent() Element {
	if n.parent == nil {
		return nil // not n.parent: a nil *node in an interface is not nil
	}
	return n.parent
}

func TestSheet(t *testing.T) {
	root := &node{tag: "div", classes: []string{"body"}}
	row := &node{tag: "tr", parent: root}
	e := &node{tag: "a", id: "x", classes: []string{"btn", "big"}, parent: row}
	for in, want := range map[string]string{
		"a{color:1}":                           "1",
		"A{color:1}":                           "1",
		"*{color:1}":                           "1",
		".btn{color:1} a{color:2}":             "1",
		"#x{color:1} a.btn.big{color:2}":       "1",
		"a{color:1} a{color:2}":                "2",
		"p, .btn{color:1}":                     "1",
		".body a{color:1} a{color:2}":          "1",
		".body > a{color:1}":                   "",
		"tr > a{color:1}":                      "1",
		"a:hover{color:1}":                     "",
		"a:link{color:1}":                      "1",
		"a[href]{color:1}":                     "",
		"p + a{color:1}":                       "",
		"a.small{color:1}":                     "",
		"@media (max-width:600px){a{color:1}}": "",
		"@media screen{a{color:1}} ":           "1",
		"@media print{a{color:1}} a{color:2}":  "2",
		"@import url(x;y); a{color:1}":         "1",
		"@font-face{src:url(a)} a{color:1}":    "1",
		"a{color:1 !important} #x{color:2}":    "1",
		"<!-- a{color:1} -->":                  "1",
		"/* } */ a{color:1":                    "1",
		"a{content:'}';color:1}":               "1",
		"} a{color:1}":                         "1",
		"{{{{":                                 "",
	} {
		var s Sheet
		s.Add(in)
		if got := Cascade(s.Match(e)).Get("color"); got != want {
			t.Errorf("%q: color %q, want %q", in, got, want)
		}
	}
}
