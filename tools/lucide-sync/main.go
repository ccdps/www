// Command lucide-sync vendors Lucide icons into assets/icons from the pinned
// lucide-static npm tarball. The tarball is refused unless its sha512 is the
// one the npm registry publishes; the SVG files are copied byte for byte.
//
//	cd tools/lucide-sync && go run . ../../assets/icons
//
// The output directory is required: nothing is written to a default place.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const (
	version = "1.75.0"
	// The sha512 the npm registry publishes for lucide-static-1.75.0.tgz.
	integrity = "vtAnJzxoH8jp0++Ydf22CPAAL3WfQQjmDG+OuRlG+CXouLCrlfTz7zWuDvHkTtj61czkhJAISChHDXkxLLqKRw=="
)

// Icons are the Lucide icons the home page uses.
var Icons = []string{"key-round", "users", "git-branch"}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: lucide-sync <output-dir>   (from the repository root: assets/icons)")
		os.Exit(2)
	}
	out := os.Args[1]
	url := "https://registry.npmjs.org/lucide-static/-/lucide-static-" + version + ".tgz"
	resp, err := http.Get(url)
	if err != nil {
		fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fail(fmt.Errorf("%s: %s", url, resp.Status))
	}
	b, err := readAll(resp.Body, maxTarball)
	if err != nil {
		fail(err)
	}
	if err := Extract(b, Icons, out); err != nil {
		fail(err)
	}
	fmt.Printf("lucide-sync: lucide-static %s, %d icons + LICENSE into %s\n", version, len(Icons), out)
}

const (
	maxTarball = 64 << 20
	maxEntry   = 1 << 20
)

// readAll reads r whole and refuses more than max bytes, rather than handing
// on a silently truncated file.
func readAll(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("more than %d bytes", max)
	}
	return b, nil
}

func fail(err error) { fmt.Fprintln(os.Stderr, "lucide-sync:", err); os.Exit(1) }

// Extract checks the tarball against integrity, then writes the named icons
// and the LICENSE into dir.
func Extract(tgz []byte, names []string, dir string) error {
	sum := sha512.Sum512(tgz)
	if got := base64.StdEncoding.EncodeToString(sum[:]); got != integrity {
		return fmt.Errorf("tarball sha512 %s is not the pinned %s", got, integrity)
	}
	return extract(tgz, names, dir)
}

func extract(tgz []byte, names []string, dir string) error {
	want := map[string]string{"package/LICENSE": "LICENSE"}
	for _, n := range names {
		want["package/icons/"+n+".svg"] = n + ".svg"
	}
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	got := map[string]bool{}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		dst, ok := want[h.Name]
		if !ok {
			continue
		}
		data, err := readAll(tr, maxEntry)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, dst), data, 0o644); err != nil {
			return err
		}
		got[dst] = true
	}
	for _, dst := range want {
		if !got[dst] {
			return errors.New("lucide-static has no " + dst)
		}
	}
	return nil
}
