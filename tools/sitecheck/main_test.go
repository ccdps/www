package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func site(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Each way a page can load something off-site is refused, in the syntax the
// Hugo minifier leaves (quotes kept only where a value needs them).
func TestRefusesOffSite(t *testing.T) {
	cases := map[string]string{
		"quoted img with query":   `<img src="https://example.org/a.png?x=1&y=2">`,
		"unquoted img":            `<img src=https://example.org/a.png>`,
		"protocol-relative img":   `<img src=//example.org/a.png>`,
		"backslash host":          `<img src="\\example.org\a.png">`,
		"upper-case scheme":       `<img src="HTTPS://example.org/a.png">`,
		"tab inside the scheme":   "<img src=\"ht\ttps://example.org/a.png\">",
		"leading space":           `<img src=" https://example.org/a.png">`,
		"srcset":                  `<img src=/a.png srcset="/a.png 1x, https://example.org/b.png 2x">`,
		"srcset first candidate":  `<img srcset="https://example.org/a.png 800w, /b.png 1600w">`,
		"srcset no descriptor":    `<img srcset="/a.png, https://example.org/b.png">`,
		"picture source":          `<picture><source srcset="https://example.org/a.webp"></picture>`,
		"script":                  `<script src="https://example.org/a.js"></script>`,
		"iframe":                  `<iframe src="https://example.org/"></iframe>`,
		"video":                   `<video src="https://example.org/a.mp4"></video>`,
		"video poster":            `<video poster="https://example.org/a.png"></video>`,
		"audio":                   `<audio src="https://example.org/a.mp3"></audio>`,
		"track":                   `<video><track src="https://example.org/a.vtt"></video>`,
		"embed":                   `<embed src="https://example.org/a.swf">`,
		"object data":             `<object data="https://example.org/a.svg"></object>`,
		"link stylesheet":         `<link rel=stylesheet href="https://example.org/a.css">`,
		"link icon":               `<link rel=icon href=https://example.org/a.ico>`,
		"style attribute":         `<p style="background:url(https://example.org/a.png)">x</p>`,
		"style attribute quoted":  `<p style='background:url("https://example.org/a.png")'>x</p>`,
		"style element url":       `<style>p{background:url( 'https://example.org/a.png' )}</style>`,
		"style element import":    `<style>@import "https://example.org/a.css";</style>`,
		"style element image-set": `<style>p{background:image-set("https://example.org/a.png" 1x)}</style>`,
		"alternate stylesheet":    `<link rel="alternate stylesheet" href="https://example.org/a.css">`,
		"canonical plus icon":     `<link rel="canonical icon" href="https://example.org/a.ico">`,
		"preload":                 `<link rel=preload href="https://example.org/a.woff2" as=font>`,
		"link without rel":        `<link href="https://example.org/a.css">`,
		"javascript scheme":       `<iframe src="javascript:alert(1)"></iframe>`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": "<!doctype html><title>t</title>" + body})
			bad, pages, err := Check(dir)
			if err != nil || pages != 1 {
				t.Fatalf("pages=%d err=%v", pages, err)
			}
			if len(bad) == 0 {
				t.Fatalf("not refused: %s", body)
			}
		})
	}
}

func TestRefusesOffSiteInCSSFiles(t *testing.T) {
	for name, css := range map[string]string{
		"url":       `p{background:url(https://example.org/a.png)}`,
		"url quote": `p{background:url("//example.org/a.png")}`,
		"font":      `@font-face{src:url('https://example.org/a.woff2')}`,
		"import":    `@import 'https://example.org/a.css';`,
		"image-set": `p{background:-webkit-image-set('https://example.org/a.png' 1x)}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": "<p>x", "css/main.css": css})
			bad, _, err := Check(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(bad) != 1 || !strings.Contains(bad[0], "css") {
				t.Fatalf("got %v", bad)
			}
		})
	}
}

// What the site really does stays allowed.
func TestAllowsOnSite(t *testing.T) {
	page := `<!doctype html><title>t</title>
<link rel=icon href=/favicon.svg><link rel=stylesheet href=/css/main.css integrity="sha256-x=">
<picture><source srcset="/a.webp 800w, /b.webp 1600w" type=image/webp><img src=/a.jpg srcset="a.jpg 1x,b.jpg 2x"></picture>
<img src="data:image/svg+xml;base64,AAAA,BBB"><img src="#frag"><img src="img/a.png?x=1&amp;y=2">
<link rel=canonical href=https://example.org/><link rel=alternate hreflang=en href=https://example.org/en/>
<a href=https://login.example.org/>sign in</a><a href=mailto:a@b.c>mail</a>
<svg aria-hidden=true><use href="#i"></use></svg>
<p style="color:red;background:url(/a.png)">x</p><style>p{background:url(data:image/png;base64,AA==)}</style>`
	dir := site(t, map[string]string{"index.html": page, "main.css": `p{background:url("/a.png")}@import "/b.css";`})
	bad, pages, err := Check(dir)
	if err != nil || pages != 1 || len(bad) != 0 {
		t.Fatalf("bad=%v pages=%d err=%v", bad, pages, err)
	}
}

func TestNothingReadIsAnError(t *testing.T) {
	if _, _, err := Check(t.TempDir()); err == nil {
		t.Fatal("a directory with no page must not pass")
	}
	if _, _, err := Check(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing directory must not pass")
	}
	dir := site(t, map[string]string{"index.html": "<p>x"})
	if err := os.Chmod(filepath.Join(dir, "index.html"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if _, _, err := Check(dir); err == nil {
			t.Fatal("an unreadable page must not pass")
		}
	}
}

func TestSrcsetURLs(t *testing.T) {
	for in, want := range map[string]string{
		"a.png 1x, b.png 2x":                  "a.png|b.png",
		"a.png,b.png":                         "a.png,b.png", // one URL: a comma inside it does not split
		"  a.png  ,  b.png 2x  ":              "a.png|b.png",
		"data:image/png;base64,AA 1x, /b.png": "data:image/png;base64,AA|/b.png",
		"":                                    "",
	} {
		if got := strings.Join(srcsetURLs(in), "|"); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestOffSite(t *testing.T) {
	for u, want := range map[string]bool{
		"": false, "/a": false, "a": false, "#x": false, "?q=1": false, "./a:b": false,
		"data:image/png;base64,AA": false, "DATA:image/png,x": false,
		"//h/a": true, `\\h\a`: true, `/\h`: true, "http://h": true, "ftp://h": true,
		"mailto:a@b": true, "javascript:1": true, "blob:x": true, " https://h": true,
	} {
		if got := offSite(u); got != want {
			t.Errorf("offSite(%q) = %v", u, got)
		}
	}
}
