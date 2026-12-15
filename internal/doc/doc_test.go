package doc

import (
	"strings"
	"testing"

	"hglow/internal/css"
)

// find returns the style of the first span containing text, and the innermost
// painted background around it.
func find(d *Document, text string) (st Style, under css.Color, ok bool) {
	var visit func(b *Block, bg css.Color)
	visit = func(b *Block, bg css.Color) {
		if b.BG.IsSet() {
			bg = b.BG
		}
		for _, s := range b.Spans {
			if !ok && strings.Contains(s.Text, text) {
				st, under, ok = s.Style, bg, true
			}
		}
		for _, ch := range b.Children {
			visit(ch, bg)
		}
	}
	visit(d.Root, css.Color{})
	return
}

func TestStyles(t *testing.T) {
	red, blue, none := css.RGB(255, 0, 0), css.RGB(0, 0, 255), css.Color{}
	for _, c := range []struct {
		name, in  string
		fg, under css.Color
		button    bool
	}{
		{"inline color", `<p style="color:red">X`, red, none, false},
		{"font tag", `<font color=ff0000>X`, red, none, false},
		{"css beats attribute", `<style>font{color:blue}</style><font color=red>X`, blue, none, false},
		{"inline beats sheet", `<style>#a{color:blue}</style><p id=a style="color:red">X`, red, none, false},
		{"links do not inherit color", `<p style="color:red"><a href="http://a.com">X`, none, none, false},
		{"link color set inside", `<a href="http://a.com"><font color=red>X`, red, none, false},
		{"bgcolor", `<table><td bgcolor=blue>X`, none, blue, false},
		{"white page is not painted", `<table bgcolor=white><td>X`, none, none, false},
		{"body is not painted", `<body bgcolor=blue>X`, none, none, false},
		{"desk behind a white page", `<div style="background:blue"><div style="background:#fff">X`, none, none, false},
		{"empty white bar does not count", `<div style="background:blue">X<div style="background:#fff"></div>`, none, blue, false},
		{"button", `<a href="http://a.com" style="background:blue;color:red;padding:9px">X</a>`, red, none, true},
		{"cell button", `<table><td bgcolor=blue> <a href="http://a.com" style="color:red">X</a> </td>`, red, none, true},
		{"cell with more than a link", `<table><td bgcolor=blue>hi <a href="http://a.com" style="color:red">X</a></td>`, red, blue, false},
		{"border button", `<a href="http://a.com" style="border:1px solid red;padding:9px;color:red">X</a>`, red, none, true},
		{"plain link", `<a href="http://a.com" style="padding:0;color:red">X</a>`, red, none, false},
	} {
		st, under, ok := find(Parse([]byte(c.in)), "X")
		if !ok || st.FG != c.fg || under != c.under || st.Button != c.button {
			t.Errorf("%s: found=%v fg=%v under=%v button=%v", c.name, ok, st.FG, under, st.Button)
		}
	}
}

func TestHidden(t *testing.T) {
	for _, in := range []string{
		`<p style="display:none">X`, `<p style="display:none!important;display:block">X`, `<p hidden>X`,
		`<style>.h{display:none}</style><p class=h>X`, `<p style="visibility:hidden">X`,
		`<p style="opacity:0">X`, `<p style="max-height:0;overflow:hidden">X`, `<p style="font-size:1px">X`,
		`<p style="font:0/0 a">X`, `<script>X</script>`, `<style>X</style>`, `<template>X</template>`, `<!-- X -->`,
	} {
		if _, _, ok := find(Parse([]byte(in)), "X"); ok {
			t.Errorf("shown: %s", in)
		}
	}
	for _, in := range []string{`<p style="display:block">X`, `<p style="height:0">X`, `<noscript>X</noscript>`, `<p style="opacity:1">X`} {
		if _, _, ok := find(Parse([]byte(in)), "X"); !ok {
			t.Errorf("hidden: %s", in)
		}
	}
}
