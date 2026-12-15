// Command sitecheck refuses a built site that reaches anything off-site.
//
//	sitecheck <built-site-dir>
//
// It is an allowlist, not a list of known loaders. Files read: .html and .htm
// (parsed with golang.org/x/net/html, so quoting, entities and the minifier's
// attribute syntax are the browser's), .svg (the same parser), .css and
// .webmanifest (every JSON string).
//
// In HTML and SVG, EVERY attribute value of EVERY element, whatever its
// namespace (xlink:href included), is refused when it names a scheme or a
// // authority (also \\ and /\), after stripping leading and trailing C0
// controls and spaces and removing tabs and newlines (WHATWG URL). The only
// exceptions are navigation, listed explicitly: a[href], and link[href] whose
// rel is only canonical and/or alternate; and xmlns declarations. Also refused
// outright: <base>, srcdoc, and meta http-equiv=refresh unless it redirects to
// a path of this site (Hugo's /fr/ alias page, layouts/alias.html). A data: URI is allowed
// only on img, source and the SVG image element, never on iframe, object,
// embed, frame, script and the rest. srcset, imagesrcset and ping are split
// into their URLs first. The style attribute, <style> elements and .css files
// are scanned for url(), src() and every quoted string, after removing
// comments and decoding CSS escapes (CSS Syntax 4.3.7); data: is allowed there.
//
// A directory with no HTML page is an error: nothing was read.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
	fmt.Printf("sitecheck: %d page(s), nothing reaches off-site\n", pages)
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
		switch ext {
		case ".html", ".htm", ".svg", ".css", ".webmanifest":
		default:
			return nil
		}
		b, rerr := readBounded(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(dir, p)
		var found []string
		var ferr error
		switch ext {
		case ".css":
			found = cssRefs(rel, "css file", string(b))
		case ".webmanifest":
			found, ferr = manifestRefs(rel, b)
		default:
			if ext != ".svg" {
				pages++
			}
			found, ferr = htmlRefs(rel, bytes.NewReader(b))
		}
		bad = append(bad, found...)
		return ferr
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
			tag := strings.ToLower(n.Data)
			if tag == "base" {
				bad = append(bad, fmt.Sprintf("%s: <base> is refused", file))
			}
			for _, a := range n.Attr {
				bad = append(bad, attrRefs(file, tag, n.Attr, a)...)
			}
			if tag == "style" {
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

// navRels are the only link relations whose href is not a load: they name a
// document the browser does not fetch.
var navRels = map[string]bool{"canonical": true, "alternate": true}

// onlyNavRels reports whether every rel token of the element is in navRels
// (and there is at least one): any other relation, or none, loads.
func onlyNavRels(attrs []html.Attribute) bool {
	n := 0
	for _, a := range attrs {
		if a.Key != "rel" {
			continue
		}
		for _, t := range strings.Fields(strings.ToLower(a.Val)) {
			if !navRels[t] {
				return false
			}
			n++
		}
	}
	return n > 0
}

// isNavigation is the explicit allowlist of attributes that may name another
// site: a link the visitor follows, and the document links of the head.
func isNavigation(tag string, attrs []html.Attribute, a html.Attribute) bool {
	if a.Key != "href" {
		return false
	}
	return tag == "a" || (tag == "link" && onlyNavRels(attrs))
}

// dataOK are the elements whose data: URI is an image, not a document.
var dataOK = map[string]bool{"img": true, "source": true, "image": true}

func attrRefs(file, tag string, attrs []html.Attribute, a html.Attribute) []string {
	var bad []string
	report := func(v string) {
		bad = append(bad, fmt.Sprintf("%s: <%s %s> loads %q", file, tag, a.Key, v))
	}
	key := strings.ToLower(a.Key)
	switch {
	case key == "xmlns" || strings.HasPrefix(key, "xmlns:") || a.Namespace == "xmlns":
		// a namespace declaration, not a reference
	case key == "srcdoc":
		report("srcdoc is refused")
	case key == "http-equiv" && strings.EqualFold(strings.TrimSpace(a.Val), "refresh"):
		// Only Hugo's alias page (/fr/ to /) may redirect, and only to a path.
		content := ""
		for _, c := range attrs {
			if c.Key == "content" {
				content = c.Val
			}
		}
		if u, ok := refreshTarget(content); !ok || offSite(u, false) {
			report("meta refresh without a same-site target is refused: " + content)
		}
	case key == "style":
		bad = append(bad, cssRefs(file, "<"+tag+" style>", a.Val)...)
	case key == "srcset" || key == "imagesrcset":
		for _, u := range srcsetURLs(a.Val) {
			if offSite(u, dataOK[tag]) {
				report(u)
			}
		}
	case key == "ping":
		for _, u := range strings.Fields(a.Val) {
			if offSite(u, false) {
				report(u)
			}
		}
	case isNavigation(tag, attrs, a):
	default:
		if offSite(a.Val, dataOK[tag]) {
			report(a.Val)
		}
	}
	return bad
}

// refreshTarget extracts the URL of a meta refresh content, "0; url=/x" or
// "0;/x" (HTML 4.2.5.3). ok is false when there is none.
func refreshTarget(content string) (u string, ok bool) {
	i := strings.IndexAny(content, ";,")
	if i < 0 {
		return "", false
	}
	u = strings.TrimSpace(content[i+1:])
	if len(u) >= 3 && strings.EqualFold(u[:3], "url") {
		rest := strings.TrimSpace(u[3:])
		if strings.HasPrefix(rest, "=") {
			u = strings.TrimSpace(rest[1:])
		}
	}
	u = strings.Trim(u, `"'`)
	return u, u != ""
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
	cssURL    = regexp.MustCompile(`(?i)(?:url|src)\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s"']*))`)
	cssString = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)
	cssRemark = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

// cssUnescape decodes CSS escapes (CSS Syntax 4.3.7): a backslash and 1 to 6
// hex digits (and one white space after them) is that code point; a backslash
// and a newline is nothing; a backslash and anything else is that character.
func cssUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		i++
		j := i
		for j < len(s) && j-i < 6 && isHex(s[j]) {
			j++
		}
		switch {
		case j > i:
			n, _ := strconv.ParseUint(s[i:j], 16, 32)
			if n == 0 || n > 0x10FFFF || (n >= 0xD800 && n <= 0xDFFF) {
				n = 0xFFFD
			}
			b.WriteRune(rune(n))
			i = j
			if i < len(s) && isSpace(s[i]) {
				if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
					i++
				}
				i++
			}
		case s[i] == '\n':
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func cssRefs(file, where, css string) []string {
	css = cssUnescape(cssRemark.ReplaceAllString(css, " "))
	var bad []string
	seen := map[string]bool{}
	check := func(v string) {
		if offSite(v, true) && !seen[v] {
			seen[v] = true
			bad = append(bad, fmt.Sprintf("%s: %s loads %q", file, where, v))
		}
	}
	for _, m := range cssURL.FindAllStringSubmatch(css, -1) {
		check(m[1] + m[2] + m[3])
	}
	for _, m := range cssString.FindAllStringSubmatch(css, -1) {
		check(m[1] + m[2])
	}
	return bad
}

// manifestRefs checks every string of a web app manifest (or any JSON file).
func manifestRefs(file string, b []byte) ([]string, error) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var bad []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			if offSite(x, true) {
				bad = append(bad, fmt.Sprintf("%s: manifest names %q", file, x))
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	return bad, nil
}

var scheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`)

// offSite reports whether u reaches off-site: a network-path reference
// (//host, \\host) or any scheme, except data: when dataOK. As a browser does,
// it strips leading and trailing C0 controls and spaces and drops tabs and
// newlines first (WHATWG URL, basic URL parser).
func offSite(u string, dataOK bool) bool {
	u = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, u)
	u = strings.ToLower(strings.TrimFunc(u, func(r rune) bool { return r <= 0x20 }))
	if strings.HasPrefix(u, "//") || strings.HasPrefix(u, `\`) || strings.HasPrefix(u, `/\`) {
		return true
	}
	if !scheme.MatchString(u) {
		return false
	}
	return !(dataOK && strings.HasPrefix(u, "data:"))
}
