package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

const cleanPage = `<!doctype html><link rel=stylesheet href=/a.css><img src=/a.jpg srcset="/a.jpg 1x"><svg><rect fill=#fff></rect></svg><a href=https://example.org/>x</a>`

func TestCheckCSPClean(t *testing.T) {
	dir := site(t, map[string]string{"index.html": cleanPage, "a.css": `p{background:url(/a.png)}`})
	bad, pages, err := CheckCSP(dir)
	if err != nil || len(bad) != 0 || pages != 1 {
		t.Fatalf("bad=%v pages=%d err=%v", bad, pages, err)
	}
	if got := runCSP(dir); got != 0 {
		t.Fatalf("exit %d", got)
	}
}

func TestCheckCSPRefuses(t *testing.T) {
	cases := map[string]string{
		"style attribute":  `<p style="color:red">x</p>`,
		"style element":    `<style>p{color:red}</style>`,
		"script":           `<script>1</script>`,
		"onclick":          `<p onclick="x()">x</p>`,
		"javascript url":   `<a href="javascript:x()">x</a>`,
		"data img":         `<img src="data:image/png;base64,AA==">`,
		"data srcset":      `<img srcset="data:image/png;base64,AA== 1x">`,
		"data in css attr": `<svg><rect mask="url(data:image/svg+xml,x)"></rect></svg>`,
		"escaped data url": `<svg><rect mask="u\72l(d\61ta:image/svg+xml,x)"></rect></svg>`,
		"object":           `<object data=/a.svg></object>`,
		"embed":            `<embed src=/a.svg>`,
		"iframe":           `<iframe src=/a.html></iframe>`,
		"form":             `<form action=/x></form>`,
		"base":             `<base href=/>`,
		"srcdoc":           `<div srcdoc=x></div>`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": body})
			bad, _, err := CheckCSP(dir)
			if err != nil || len(bad) == 0 {
				t.Fatalf("not refused: bad=%v err=%v", bad, err)
			}
			if got := runCSP(dir); got != 1 {
				t.Fatalf("exit %d", got)
			}
		})
	}
}

func TestCheckCSPCSSFiles(t *testing.T) {
	dir := site(t, map[string]string{"index.html": cleanPage, "a.css": `@font-face{src:url(data:font/woff2;base64,AA==)}`})
	if bad, _, _ := CheckCSP(dir); len(bad) != 1 || !strings.Contains(bad[0], "a.css") {
		t.Fatalf("got %v", bad)
	}
}

func TestCheckCSPErrors(t *testing.T) {
	if got := runCSP(t.TempDir()); got != 2 {
		t.Fatalf("empty dir: exit %d", got)
	}
	if _, _, err := CheckCSP(t.TempDir() + "/missing"); err == nil {
		t.Fatal("missing dir was not an error")
	}
}

// The policy the checker holds pages to must keep the server's directives.
func TestServedCSPDirectives(t *testing.T) {
	for _, d := range []string{"default-src 'self'", "script-src 'none'", "style-src 'self'", "img-src 'self'", "object-src 'none'", "base-uri 'none'", "frame-ancestors 'none'", "form-action 'none'"} {
		if !strings.Contains(servedCSP, d) {
			t.Errorf("servedCSP lacks %q", d)
		}
	}
	if strings.Contains(servedCSP, "unsafe-inline") {
		t.Error("servedCSP allows inline")
	}
}

// Escapes in a presentation attribute are decoded before judging (CSS Syntax 3,
// 4.3.7): "u\72l(" is url(, "s\72 c(" is src(, "image\2d set(" is image-set(.
func TestRefusesEscapedAttributeFunctions(t *testing.T) {
	cases := map[string]string{
		"escaped url":           `<svg><rect mask="u\72l(https://example.org/x)"></rect></svg>`,
		"escaped url upper":     `<svg><rect mask="\55 RL(https://example.org/x)"></rect></svg>`,
		"escaped url in quotes": `<svg><rect mask="u\72l('https://example.org/x')"></rect></svg>`,
		"escaped url inside":    `<svg><rect mask="url(h\74tps://example.org/x)"></rect></svg>`,
		"escaped src":           `<svg><rect mask="s\72 c(https://example.org/x)"></rect></svg>`,
		"escaped src string":    `<svg><rect mask="s\72 c('https://example.org/x')"></rect></svg>`,
		"image-set string":      `<svg><rect mask="image-set('https://example.org/x' 1x)"></rect></svg>`,
		"escaped image-set":     `<svg><rect mask="image\2d set('https://example.org/x' 1x)"></rect></svg>`,
		"image-set url":         `<svg><rect mask="image-set(url(https://example.org/x) 1x)"></rect></svg>`,
		"unknown attribute":     `<svg><rect data-x="u\72l(//example.org/x)"></rect></svg>`,
		"malformed escaped url": `<svg><rect mask="u\72l(a b)"></rect></svg>`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			bad, _, err := Check(site(t, map[string]string{"index.html": body}))
			if err != nil || len(bad) == 0 {
				t.Fatalf("not refused: bad=%v err=%v", bad, err)
			}
		})
	}
	ok := `<svg><rect mask="u\72l(/m.svg#a)" fill="url(#g)" d="M0 0"></rect></svg>`
	if bad, _, err := Check(site(t, map[string]string{"index.html": ok})); err != nil || len(bad) != 0 {
		t.Fatalf("on-site escaped url refused: %v %v", bad, err)
	}
}

// Whatever follows, a URL written with a hex escape for every character decodes
// to itself, and no returned value is invalid UTF-8. The seed corpus is also
// committed under testdata/fuzz/FuzzCSSValues.
func FuzzCSSValues(f *testing.F) {
	for _, s := range []string{`u\72l(https://example.org/x)`, `s\72c("//example.org/x")`, `a{b:url(x)}`, `\`, `"\`, `url(\`, "url(\x00)", `/*`, `image-set('a' 1x)`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		vals, _ := cssValues(s)
		for _, v := range vals {
			if !utf8.ValidString(v) {
				t.Fatalf("cssValues(%q) returned invalid UTF-8 %q", s, v)
			}
		}
		var sb strings.Builder
		for _, r := range "https://example.org/x" {
			fmt.Fprintf(&sb, "\\%06X ", r)
		}
		got, _ := cssValues("u\\72 l(" + sb.String() + ")" + s)
		if len(got) == 0 || got[0] != "https://example.org/x" {
			t.Fatalf("escaped url decoded to %q with suffix %q", got, s)
		}
	})
}
