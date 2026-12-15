package css

import (
	"maps"
	"testing"
)

func TestParseInline(t *testing.T) {
	for in, want := range map[string]Props{
		"color: red; COLOR:blue":                         {"color": "blue"},
		"color:red !important;color:blue":                {"color": "red"},
		"background:url(data:image/png;base64,AA;B);a:b": {"background": "url(data:image/png;base64,AA;B)", "a": "b"},
		`font-family:"a;b";x:y`:                          {"font-family": `"a;b"`, "x": "y"},
		"a:b/* c:d; */;e:f/*":                            {"a": "b", "e": "f"},
		";;:;color;x:":                                   {},
	} {
		if got := ParseInline(in); !maps.Equal(got, want) {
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
	p := ParseInline("margin:1px 2px 3px; margin-left:9px")
	for side, want := range map[string]string{"top": "1px", "right": "2px", "bottom": "3px", "left": "9px"} {
		if got := p.Side("margin", side); got != want {
			t.Errorf("%s = %q, want %q", side, got, want)
		}
	}
}
