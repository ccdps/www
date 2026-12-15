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

func gz(b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(b)
	zw.Close()
	return buf.Bytes()
}

// Every failure on the way is an error, never a half-written success.
func TestExtractErrors(t *testing.T) {
	good := tarball(map[string]string{"package/LICENSE": "ISC", "package/icons/users.svg": "<svg/>"})

	// A guard that is missing must show as a failed assertion, not a crash.
	refused := func(what string, tgz []byte) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: crashed instead of returning an error: %v", what, r)
			}
		}()
		if err := extract(tgz, []string{"users"}, t.TempDir()); err == nil {
			t.Errorf("%s must be refused", what)
		}
	}
	refused("a tarball that is not gzip", []byte("not gzip"))
	refused("a corrupt tar stream", gz(bytes.Repeat([]byte{0xff}, 600)))

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extract(good, []string{"users"}, filepath.Join(file, "sub")); err == nil || !strings.Contains(err.Error(), "mkdir") {
		t.Errorf("an output directory that cannot be made must be reported as such, got %v", err)
	}

	var trunc bytes.Buffer
	zw := gzip.NewWriter(&trunc)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "package/icons/users.svg", Mode: 0o644, Size: 100})
	_, _ = tw.Write([]byte("<svg"))
	zw.Close() // the tar is cut inside the entry
	cut := t.TempDir()
	if err := extract(trunc.Bytes(), []string{"users"}, cut); err == nil {
		t.Error("an entry cut short must be an error")
	}
	if _, err := os.Stat(filepath.Join(cut, "users.svg")); err == nil {
		t.Error("a truncated icon was written")
	}

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "users.svg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extract(good, []string{"users"}, dir); err == nil {
		t.Error("a file that cannot be written must be an error")
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, os.ErrClosed }

func TestReadAllRefusesOversize(t *testing.T) {
	if b, err := readAll(strings.NewReader("abcd"), 4); err != nil || string(b) != "abcd" {
		t.Fatalf("exactly max must pass: %q %v", b, err)
	}
	if _, err := readAll(strings.NewReader("abcde"), 4); err == nil {
		t.Fatal("max+1 bytes must be refused, not truncated")
	}
	if _, err := readAll(failing{}, 4); err == nil {
		t.Fatal("a read error must be returned")
	}
	big := tarball(map[string]string{"package/icons/users.svg": strings.Repeat("x", maxEntry+1)})
	dir := t.TempDir()
	if err := extract(big, []string{"users"}, dir); err == nil {
		t.Fatal("an oversized entry must be refused")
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
