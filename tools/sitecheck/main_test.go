package main

import (
	"errors"
	"io/fs"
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

		"base absolute":             `<base href=https://example.org/>`,
		"base relative":             `<base href=/x/>`,
		"base target only":          `<base target=_blank>`,
		"svg image href":            `<svg><image href="https://example.org/a.png"></image></svg>`,
		"svg image xlink:href":      `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="https://example.org/a.png"></image></svg>`,
		"svg feImage":               `<svg><filter><feImage href="https://example.org/a.png"></feImage></filter></svg>`,
		"svg use":                   `<svg><use href="https://example.org/a.svg#i"></use></svg>`,
		"svg use xlink:href":        `<svg><use xlink:href="//example.org/a.svg#i"></use></svg>`,
		"svg a is navigation only":  `<svg><image href="https://example.org/a.png"></image><a href="https://example.org/"></a></svg>`,
		"srcdoc":                    `<iframe srcdoc="<img src=/a.png>"></iframe>`,
		"srcdoc empty":              `<iframe srcdoc=""></iframe>`,
		"data in iframe":            `<iframe src="data:text/html,<p>x"></iframe>`,
		"data in object":            `<object data="data:text/html,<p>x"></object>`,
		"data in embed":             `<embed src="data:text/html,<p>x">`,
		"data in frame":             `<frameset><frame src="data:text/html,<p>x"></frameset>`,
		"data in script":            `<script src="data:text/javascript,1"></script>`,
		"data in link":              `<link rel=stylesheet href="data:text/css,p{}">`,
		"body background":           `<body background="https://example.org/a.png">`,
		"table background":          `<table background="//example.org/a.png"></table>`,
		"meta refresh upper":        `<meta http-equiv=" Refresh " content="5">`,
		"meta refresh absolute":     `<meta http-equiv=refresh content="0; url=https://example.org/">`,
		"meta refresh no url=":      `<meta http-equiv=refresh content="0;//example.org/">`,
		"meta refresh quoted":       `<meta http-equiv=refresh content="0; URL = 'https://example.org/'">`,
		"meta refresh empty target": `<meta http-equiv=refresh content="0;">`,
		"meta refresh data":         `<meta http-equiv=refresh content="0;url=data:text/html,x">`,
		"meta content url":          `<meta property=og:image content=https://example.org/a.png>`,
		"form action":               `<form action=https://example.org/post></form>`,
		"button formaction":         `<form><button formaction="//example.org/">x</button></form>`,
		"a other attribute":         `<a href=/x download="https://example.org/f">x</a>`,
		"canonical other attribute": `<link rel=canonical href=/x data-u="//example.org/">`,
		"a ping":                    `<a href=/x ping="/ok https://example.org/p">x</a>`,
		"area href":                 `<map name=m><area href=https://example.org/></map>`,
		"link manifest":             `<link rel=manifest href=https://example.org/m.webmanifest>`,
		"link prefetch":             `<link rel=prefetch href=https://example.org/a>`,
		"link imagesrcset":          `<link rel=preload as=image imagesrcset="https://example.org/a.png 1x">`,
		"leading C0 control":        "<img src=\"\x01https://example.org/a.png\">",
		"leading C0 and space":      "<img src=\"\x1f \x02//example.org/a.png\">",
		"trailing control":          "<img src=\"https://example.org/a.png\x01\">",
		"img data in other attr":    `<video poster="data:image/png;base64,AA=="></video>`,
		"css escape in url":         `<style>p{background:\75rl(https://example.org/a.png)}</style>`,
		"css escape letter":         `<style>p{background:u\72l(https://example.org/a.png)}</style>`,
		"css escape padded":         `<style>p{background:\000075rl(https://example.org/a.png)}</style>`,
		"css escape in scheme":      `<style>p{background:url("ht\74ps://example.org/a.png")}</style>`,
		"css escape after hex":      `<style>p{background:url(\68 ttps://example.org/a.png)}</style>`,
		"css comment in import":     `<style>@import/**/"https://example.org/a.css";</style>`,
		"css quoted string":         `<style>p{background:image("https://example.org/a.png")}</style>`,
		"css src()":                 `<style>p{background:src("https://example.org/a.png")}</style>`,
		"css in style attr escaped": `<p style="background:\75rl(//example.org/a.png)">x</p>`,
		"css control before url":    "<style>p{background:url(\x01https://example.org/a.png)}</style>",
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
		"escaped":   `p{background:\75 rl(https://example.org/a.png)}`,
		"comment":   `@import/* x */"https://example.org/a.css";`,
		"src()":     `p{background:src('//example.org/a.png')}`,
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

func TestRefusesOffSiteInOtherFiles(t *testing.T) {
	for name, f := range map[string][2]string{
		"svg image":        {"i.svg", `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://example.org/a.png"/></svg>`},
		"svg xlink":        {"i.svg", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="//example.org/a.png"/></svg>`},
		"svg style":        {"i.svg", `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{fill:url(https://example.org/p)}</style></svg>`},
		"svg upper ext":    {"I.SVG", `<svg><image href="https://example.org/a.png"/></svg>`},
		"manifest icon":    {"site.webmanifest", `{"icons":[{"src":"https://example.org/i.png"}]}`},
		"manifest nested":  {"site.webmanifest", `{"a":{"b":["//example.org/x"]}}`},
		"manifest upper":   {"SITE.WEBMANIFEST", `{"start_url":"https://example.org/"}`},
		"html extension":   {"p.htm", `<img src=https://example.org/a.png>`},
		"html in subdir":   {"en/deep/p.html", `<img src=https://example.org/a.png>`},
		"escaped css file": {"c.css", `p{background:\75rl("https://example.org/a.png")}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": "<p>x", f[0]: f[1]})
			bad, _, err := Check(dir)
			if err != nil || len(bad) == 0 {
				t.Fatalf("not refused: bad=%v err=%v", bad, err)
			}
		})
	}
	dir := site(t, map[string]string{"index.html": "<p>x", "m.webmanifest": "{not json"})
	if _, _, err := Check(dir); err == nil {
		t.Error("a manifest that is not JSON was not read, so it must be an error")
	}
	// An SVG file is not a page: it must not make an empty site pass.
	if _, _, err := Check(site(t, map[string]string{"i.svg": "<svg/>"})); err == nil {
		t.Error("a site with only an SVG has no page")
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
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image href="/i.png"></image><image xlink:href="data:image/png;base64,AA=="></image></svg>
<meta http-equiv=refresh content="0; url=/"><meta http-equiv=refresh content="0;url='/en/'"><link rel="canonical alternate" href=https://example.org/x><form action=/post></form><a href=/x ping=/p>x</a><body background=/bg.png>
<p style="color:red;background:url(/a.png)">x</p><style>p{background:url(data:image/png;base64,AA==)}</style>`
	dir := site(t, map[string]string{
		"index.html":    page,
		"main.css":      `p{background:url("/a.png")}@import "/b.css";`,
		"i.svg":         `<svg xmlns="http://www.w3.org/2000/svg"><use href="#a"/><image href="data:image/png;base64,AA=="/></svg>`,
		"m.webmanifest": `{"name":"x","start_url":"/","icons":[{"src":"/i.png","sizes":"1x1"}]}`,
	})
	bad, pages, err := Check(dir)
	if err != nil || pages != 1 || len(bad) != 0 {
		t.Fatalf("bad=%v pages=%d err=%v", bad, pages, err)
	}
}

func TestNothingReadIsAnError(t *testing.T) {
	if _, _, err := Check(t.TempDir()); err == nil {
		t.Fatal("a directory with no page must not pass")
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

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

// Every failure to read is an error: a page that cannot be read is not a page
// that is clean.
func TestUnreadableIsAnError(t *testing.T) {
	// A guard that is missing must show as a failed assertion, not a crash.
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("crashed instead of returning an error: %v", r)
		}
	}()
	if _, err := htmlRefs("x.html", brokenReader{}); err == nil {
		t.Error("a page whose bytes cannot be read must be an error")
	}
	if _, _, err := Check(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing directory must be reported as missing, got %v", err)
	}
	dir := site(t, map[string]string{"ok.html": "<p>x"})
	if _, err := readBounded(filepath.Join(dir, "absent.html")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file must be reported as missing, got %v", err)
	}
	if _, err := readBounded(dir); err == nil {
		t.Error("a directory read as a file must be an error")
	}
	// A directory whose name looks like a page is walked into, not read.
	nested := site(t, map[string]string{"ok.html": "<p>x", "d.html/inner.html": "<p>y"})
	if bad, pages, err := Check(nested); err != nil || len(bad) != 0 || pages != 2 {
		t.Errorf("a directory named d.html: bad=%v pages=%d err=%v", bad, pages, err)
	}
}

func TestOnlyPagesAndStylesheetsAreRead(t *testing.T) {
	dir := site(t, map[string]string{
		"ok.html":   "<p>x",
		"note.txt":  `<img src="https://example.org/a.png">`,
		"app.js":    `a{background:url(https://example.org/a.png)}`,
		"UPPER.CSS": `a{background:url(https://example.org/a.png)}`,
	})
	bad, _, err := Check(dir)
	if err != nil || len(bad) != 1 || !strings.HasPrefix(bad[0], "UPPER.CSS") {
		t.Errorf("only the page and the stylesheet are read: bad=%v err=%v", bad, err)
	}
}

func TestRefusesOversizeFile(t *testing.T) {
	dir := site(t, map[string]string{"ok.html": "<p>x"})
	for size, wantErr := range map[int]bool{maxFile: false, maxFile + 1: true} {
		p := filepath.Join(dir, "big.css")
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := readBounded(p)
		if (err != nil) != wantErr {
			t.Errorf("size %d: err=%v, want error %v", size, err, wantErr)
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
		"\x00\x01 https://h \x1f": true, "\x1f//h": true, "ht\ntp://h": true,
	} {
		if got := offSite(u, true); got != want {
			t.Errorf("offSite(%q, true) = %v", u, got)
		}
	}
	// Without the image exemption a data: URI is refused too.
	for u, want := range map[string]bool{"data:text/html,x": true, "DATA:x": true, "/a": false} {
		if got := offSite(u, false); got != want {
			t.Errorf("offSite(%q, false) = %v", u, got)
		}
	}
}

func TestCSSUnescape(t *testing.T) {
	for in, want := range map[string]string{
		`\75rl`: "url", `\75 rl`: "url", `u\72l`: "url", `\000075rl`: "url",
		"\\75\r\nrl": "url", `a\"b`: `a"b`, "a\\\nb": "ab", `\0`: "\uFFFD",
		`\110000`: "\uFFFD", `\d800`: "\uFFFD", `trail\`: `trail\`, "": "",
		`\e9`: "é", `é\e9 `: "éé",
	} {
		if got := cssUnescape(in); got != want {
			t.Errorf("cssUnescape(%q) = %q, want %q", in, got, want)
		}
	}
}
