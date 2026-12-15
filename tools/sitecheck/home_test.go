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
			if len(bad) == 0 || !strings.Contains(bad[0], c.wantBad) || !strings.Contains(bad[0], c.wantFile) {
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
