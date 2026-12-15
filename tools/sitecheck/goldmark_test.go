package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The label and credit params are Markdown (layouts/index.html pipes them
// through markdownify). Hugo renders it with goldmark, which by default does not
// render raw HTML or potentially dangerous URLs (github.com/yuin/goldmark,
// README "Security"; html.WithUnsafe is the opt-in). This pins that default
// against the real Hugo: raw HTML in a param is omitted, a javascript: link
// target is emptied, and the site's configuration never turns it off.
func TestHugoMarkdownSafeDefaults(t *testing.T) {
	hugo, err := exec.LookPath("hugo")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("hugo is not installed in CI")
		}
		t.Skip("hugo not installed")
	}
	dir := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("hugo.toml", `baseURL = "https://example.org/"
disableKinds = ["taxonomy", "term", "RSS", "sitemap", "robotsTXT"]
[params]
label = "a <b>bold</b> <script>alert(1)</script> <img src=x onerror=alert(1)> [x](javascript:alert(1)) [y](https://example.org/)"
credit = "<style>p{}</style><iframe src=https://example.org/></iframe> [z](JaVaScRiPt:alert(1))"
`)
	write("content/_index.md", "---\ntitle: t\n---\n")
	write("layouts/index.html", `<p class="label">{{ site.Params.label | markdownify }}</p><footer>{{ site.Params.credit | markdownify }}</footer>`)
	out := filepath.Join(dir, "public")
	cmd := exec.Command(hugo, "--source", dir, "--destination", out, "--quiet")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("hugo: %v\n%s", err, b)
	}
	b, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, forbidden := range []string{"<b>", "<script", "<img", "<style", "<iframe", "onerror=\"", "href=javascript", "href=\"javascript", "href=JaVa"} {
		if strings.Contains(page, forbidden) {
			t.Errorf("raw HTML or dangerous URL survived markdownify (%q): %s", forbidden, page)
		}
	}
	// goldmark replaces raw HTML with a comment and empties the dangerous href.
	if !strings.Contains(page, "<!-- raw HTML omitted -->") {
		t.Errorf("raw HTML was not omitted: %s", page)
	}
	if !strings.Contains(page, `<a href="">x</a>`) {
		t.Errorf("the javascript: target was not emptied: %s", page)
	}
	if !strings.Contains(page, "https://example.org/") {
		t.Errorf("a plain link was lost: %s", page)
	}
	// The built page passes the checks.
	if bad, _, err := Check(dir + "/public"); err != nil || len(bad) != 0 {
		t.Errorf("Check: %v %v", bad, err)
	}
}

// The repository's configuration must not switch goldmark to unsafe rendering.
func TestSiteConfigKeepsGoldmarkSafe(t *testing.T) {
	root := filepath.Join("..", "..", "config")
	seen := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || strings.ToLower(filepath.Ext(p)) != ".toml" {
			return nil
		}
		seen++
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		s := strings.ToLower(string(b))
		if strings.Contains(s, "unsafe") || strings.Contains(s, "goldmark") || strings.EqualFold(d.Name(), "markup.toml") {
			t.Errorf("%s configures markup: raw HTML must stay off (renderer.unsafe)", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Fatal("no config/**/*.toml found")
	}
}
