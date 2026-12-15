package main

import (
	"errors"
	"strings"
	"testing"
)

const goodLabel = `<p class=label>Labellisé par la <a href=` + dgriURL + `>DGRI</a></p>`

func TestCheckHome(t *testing.T) {
	cases := []struct {
		name     string
		fr, en   string
		wantBad  string // substring of the first problem; "" = clean
		wantFile string
	}{
		{"clean", goodLabel, goodLabel, "", ""},
		{"eyebrow back", `<p class=eyebrow>CCDPS</p>` + goodLabel, goodLabel, "eyebrow", "index.html"},
		{"eyebrow among classes", goodLabel, `<div class="a eyebrow">x</div>` + goodLabel, "eyebrow", "en"},
		{"no link", `<p class=label>Labellisé par la DGRI</p>`, goodLabel, "found 0", "index.html"},
		{"wrong href", `<p class=label><a href=https://example.org/>DGRI</a></p>`, goodLabel, "found 0", "index.html"},
		{"whole label linked", `<p class=label><a href=` + dgriURL + `>Labellisé par la DGRI</a></p>`, goodLabel, "found 0", "index.html"},
		{"link outside the label", `<p class=label>x</p><a href=` + dgriURL + `>DGRI</a>`, goodLabel, "found 0", "index.html"},
		{"two links", goodLabel + goodLabel, goodLabel, "found 2", "index.html"},
		{"english missing", goodLabel, `<p class=label>Accredited by the DGRI</p>`, "found 0", "en"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": c.fr, "en/index.html": c.en})
			bad, err := CheckHome(dir)
			if err != nil {
				t.Fatal(err)
			}
			if c.wantBad == "" {
				if len(bad) != 0 {
					t.Fatalf("clean pages refused: %v", bad)
				}
				return
			}
			found := false
			for _, b := range bad {
				found = found || strings.Contains(b, c.wantBad) && strings.Contains(b, c.wantFile)
			}
			if !found {
				t.Fatalf("got %v, want a problem with %q in %q", bad, c.wantBad, c.wantFile)
			}
		})
	}
}

func TestCheckHomeUnreadable(t *testing.T) {
	if _, err := CheckHome(site(t, map[string]string{"index.html": goodLabel})); err == nil {
		t.Fatal("missing en/index.html was not an error")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestHomeRefsReadError(t *testing.T) {
	if _, err := homeRefs("index.html", failingReader{}); err == nil {
		t.Fatal("a read error was not reported")
	}
}

func TestRunHome(t *testing.T) {
	good := site(t, map[string]string{"index.html": goodLabel, "en/index.html": goodLabel})
	if got := runHome(good); got != 0 {
		t.Fatalf("good site: exit %d", got)
	}
	bad := site(t, map[string]string{"index.html": `<p class=eyebrow>x</p>` + goodLabel, "en/index.html": goodLabel})
	if got := runHome(bad); got != 1 {
		t.Fatalf("bad site: exit %d", got)
	}
	if got := runHome(t.TempDir()); got != 2 {
		t.Fatalf("empty dir: exit %d", got)
	}
}

// The links the label carries must still pass the off-site allowlist.
func TestDGRILinkIsOffSiteNavigation(t *testing.T) {
	dir := site(t, map[string]string{"index.html": goodLabel})
	bad, _, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) != 0 {
		t.Fatalf("the DGRI link is refused: %v", bad)
	}
}

// The label must hold text and the one DGRI link, nothing else; every a[href]
// of a home page is http, https, mailto or relative.
func TestCheckHomeLockedDown(t *testing.T) {
	const dgri = `<a href=` + dgriURL + `>DGRI</a>`
	cases := map[string]struct{ page, want string }{
		"second link":         {`<p class=label>` + dgri + ` <a href=https://example.org/>x</a></p>`, "not the DGRI link"},
		"second dgri link":    {`<p class=label>` + dgri + dgri + `</p>`, "found 2"},
		"mailto in label":     {`<p class=label>` + dgri + ` <a href=mailto:a@example.org>a</a></p>`, "not the DGRI link"},
		"emphasis":            {`<p class=label>` + dgri + ` <em>x</em></p>`, "<em> inside the label"},
		"image":               {`<p class=label>` + dgri + `<img src=/a.png></p>`, "<img> inside the label"},
		"nested in the link":  {`<p class=label><a href=` + dgriURL + `><b>DGRI</b></a></p>`, "<b> inside the label"},
		"javascript link":     {goodLabel + `<a href="javascript:alert(1)">x</a>`, "only http, https, mailto and relative"},
		"javascript mixed":    {goodLabel + `<a href=" JaVa&#9;Script:alert(1)">x</a>`, "only http, https, mailto and relative"},
		"data link":           {goodLabel + `<a href="data:text/html,x">x</a>`, "only http, https, mailto and relative"},
		"vbscript link":       {goodLabel + `<a href="vbscript:x">x</a>`, "only http, https, mailto and relative"},
		"ftp link":            {goodLabel + `<a href="ftp://example.org/">x</a>`, "only http, https, mailto and relative"},
		"javascript in label": {`<p class=label>` + dgri + ` <a href="javascript:x">y</a></p>`, "javascript:x"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := site(t, map[string]string{"index.html": c.page, "en/index.html": goodLabel})
			bad, err := CheckHome(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !anyContains(bad, c.want) {
				t.Fatalf("got %v, want a problem containing %q", bad, c.want)
			}
		})
	}
}

func TestNavScheme(t *testing.T) {
	for href, want := range map[string]bool{
		"/":                        true,
		"/en/":                     true,
		"page.html":                true,
		"#top":                     true,
		"?q=a:b":                   true,
		"./a:b":                    true,
		"HTTPS://example.org/":     true,
		" http://example.org/":     true,
		"mailto:a@example.org":     true,
		"javascript:alert(1)":      false,
		"JAVASCRIPT:alert(1)":      false,
		"java\tscript:alert(1)":    false,
		"\x01 javascript:alert(1)": false,
		"data:text/html,x":         false,
		"vbscript:x":               false,
		"file:///etc/passwd":       false,
		"tel:+33100000000":         false,
	} {
		if got := navScheme(href); got != want {
			t.Errorf("navScheme(%q) = %v, want %v", href, got, want)
		}
	}
}

func anyContains(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
