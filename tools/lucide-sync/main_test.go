package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarball(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for n, c := range files {
		_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(c))})
		_, _ = tw.Write([]byte(c))
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func TestExtractRefusesUnpinnedTarball(t *testing.T) {
	err := Extract(tarball(map[string]string{"package/LICENSE": "x"}), nil, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not the pinned") {
		t.Fatalf("want a sha512 refusal, got %v", err)
	}
}

func TestExtractCopiesOnlyNamedIcons(t *testing.T) {
	dir := t.TempDir()
	tgz := tarball(map[string]string{
		"package/LICENSE":           "ISC",
		"package/icons/users.svg":   "<svg/>",
		"package/icons/ignored.svg": "<svg/>",
	})
	if err := extract(tgz, []string{"users"}, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "users.svg")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ignored.svg")); err == nil {
		t.Fatal("copied an icon that was not asked for")
	}
	if err := extract(tgz, []string{"missing"}, t.TempDir()); err == nil {
		t.Fatal("a missing icon must be an error")
	}
}

// The vendored files are the pinned release's: licence header, no script, and
// exactly the icons this tool names (plus the LICENSE).
func TestVendoredIcons(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "icons")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != len(Icons)+1 {
		t.Fatalf("%d files in assets/icons, want %d icons + LICENSE", len(ents), len(Icons))
	}
	for _, n := range Icons {
		b, err := os.ReadFile(filepath.Join(dir, n+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.HasPrefix(s, "<!-- @license lucide-static v"+version+" - ISC -->") {
			t.Errorf("%s: not from lucide-static %s", n, version)
		}
		if strings.Contains(s, "<script") || strings.Contains(s, "href") {
			t.Errorf("%s: active content", n)
		}
	}
}
