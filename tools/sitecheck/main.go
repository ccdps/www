// Command sitecheck refuses a built site that loads anything from off-site.
//
//	sitecheck <built-site-dir>
//
// Every .html file is parsed (golang.org/x/net/html, so quoting, entities and
// the minifier's attribute syntax are the browser's) and every .css file
// scanned. A resource-loading reference must be relative, root-relative, a
// fragment or a data: URI. Refused: src and poster on any element (script,
// iframe, img, video, audio, source, track, embed, input), srcset, data on
// object, href on a loading link (stylesheet, icon, preload...; a canonical or
// hreflang alternate only names a document and is allowed), url() and @import and image-set() in style attributes,
// <style> elements and CSS files. Plain navigation (a href) is not a load and
// is allowed. A directory with no HTML page is an error: nothing was read.
package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

const maxFile = 32 << 20

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: sitecheck <built-site-dir>")
		os.Exit(2)
	}
	bad, pages, err := Check(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "sitecheck:", err)
		os.Exit(2)
	}
	for _, b := range bad {
		fmt.Println(b)
	}
	if len(bad) > 0 {
		fmt.Fprintf(os.Stderr, "sitecheck: %d off-site reference(s)\n", len(bad))
		os.Exit(1)
	}
	fmt.Printf("sitecheck: %d page(s), nothing loaded off-site\n", pages)
}

// Check walks dir and returns the off-site references and the number of HTML
// pages read.
func Check(dir string) (bad []string, pages int, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".html" && ext != ".htm" && ext != ".css" {
			return nil
		}
		b, rerr := readBounded(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(dir, p)
		if ext == ".css" {
			bad = append(bad, cssRefs(rel, "css file", string(b))...)
			return nil
		}
		pages++
		found, herr := htmlRefs(rel, bytes.NewReader(b))
		bad = append(bad, found...)
		return herr
	})
	if err == nil && pages == 0 {
		err = fmt.Errorf("no HTML page under %s", dir)
	}
	return bad, pages, err
}

func readBounded(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxFile {
		return nil, fmt.Errorf("%s: larger than %d bytes", p, maxFile)
	}
	return b, nil
}

func htmlRefs(file string, src io.Reader) ([]string, error) {
	doc, err := html.Parse(src)
	if err != nil {
		return nil, err
	}
	var bad []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				bad = append(bad, attrRefs(file, n.Data, n.Attr, a)...)
			}
			if n.Data == "style" {
				var sb strings.Builder
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						sb.WriteString(c.Data)
					}
				}
				bad = append(bad, cssRefs(file, "<style>", sb.String())...)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return bad, nil
}

// metaRels are the link relations that only name another document (the
// browser does not fetch it): the generated alias pages carry a canonical URL.
var metaRels = map[string]bool{
	"canonical": true, "alternate": true, "author": true, "bookmark": true,
	"license": true, "help": true, "next": true, "prev": true, "search": true,
}

// loads reports whether a <link> with these attributes makes the browser fetch
// its href: any relation outside metaRels does, and so does "alternate
// stylesheet". No rel at all is treated as loading.
func loads(attrs []html.Attribute) bool {
	rel := ""
	for _, a := range attrs {
		if a.Key == "rel" {
			rel = a.Val
		}
	}
	toks := strings.Fields(strings.ToLower(rel))
	if len(toks) == 0 {
		return true
	}
	for _, t := range toks {
		if !metaRels[t] {
			return true
		}
	}
	return false
}

func attrRefs(file, tag string, attrs []html.Attribute, a html.Attribute) []string {
	var bad []string
	report := func(v string) {
		bad = append(bad, fmt.Sprintf("%s: <%s %s> loads %q", file, tag, a.Key, v))
	}
	switch {
	case a.Key == "src" || a.Key == "poster",
		a.Key == "data" && tag == "object",
		a.Key == "href" && tag == "link" && loads(attrs):
		if offSite(a.Val) {
			report(a.Val)
		}
	case a.Key == "srcset":
		for _, u := range srcsetURLs(a.Val) {
			if offSite(u) {
				report(u)
			}
		}
	case a.Key == "style":
		bad = append(bad, cssRefs(file, "<"+tag+" style>", a.Val)...)
	}
	return bad
}

// srcsetURLs lists the URLs of an image candidate set (HTML 4.8.4.3.1): a URL
// runs to whitespace, and a trailing comma on it ends the candidate; a
// descriptor runs to the next comma.
func srcsetURLs(s string) []string {
	var urls []string
	i := 0
	for i < len(s) {
		for i < len(s) && (isSpace(s[i]) || s[i] == ',') {
			i++
		}
		j := i
		for j < len(s) && !isSpace(s[j]) {
			j++
		}
		u := s[i:j]
		i = j
		if u == "" {
			continue
		}
		if strings.HasSuffix(u, ",") {
			u = strings.TrimRight(u, ",")
		} else {
			for i < len(s) && s[i] != ',' {
				i++
			}
		}
		urls = append(urls, u)
	}
	return urls
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

var (
	cssURL      = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s"']*))`)
	cssImport   = regexp.MustCompile(`(?i)@import\s*(?:"([^"]*)"|'([^']*)')`)
	cssImageSet = regexp.MustCompile(`(?i)image-set\(([^)]*)\)`)
	cssString   = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)
)

func cssRefs(file, where, css string) []string {
	var bad []string
	report := func(v string) {
		bad = append(bad, fmt.Sprintf("%s: %s loads %q", file, where, v))
	}
	first := func(m []string) string {
		for _, g := range m[1:] {
			if g != "" {
				return g
			}
		}
		return ""
	}
	for _, re := range []*regexp.Regexp{cssURL, cssImport} {
		for _, m := range re.FindAllStringSubmatch(css, -1) {
			if v := first(m); offSite(v) {
				report(v)
			}
		}
	}
	for _, m := range cssImageSet.FindAllStringSubmatch(css, -1) {
		for _, s := range cssString.FindAllStringSubmatch(m[1], -1) {
			if v := first(s); offSite(v) {
				report(v)
			}
		}
	}
	return bad
}

var scheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`)

// offSite reports whether loading u leaves the site: a network-path reference
// (//host, \\host) or any scheme other than data:. Browsers drop tabs and
// newlines inside a URL and leading whitespace, so the check does too.
func offSite(u string) bool {
	u = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, u)
	u = strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(u, "//") || strings.HasPrefix(u, `\`) || strings.HasPrefix(u, `/\`) {
		return true
	}
	return scheme.MatchString(u) && !strings.HasPrefix(u, "data:")
}
