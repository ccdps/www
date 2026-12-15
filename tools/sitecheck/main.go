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
// outright: <base>, <script> (the server's policy forbids scripts; see "sitecheck
// csp"), srcdoc, and meta
// http-equiv=refresh unless it redirects to a path of this site (Hugo's /fr/
// alias page, layouts/alias.html): its content is parsed with the HTML
// Standard's "shared declarative refresh steps" and the URL they yield is
// judged. A data: URI is allowed only on img, source and the SVG image
// element, never on iframe, object, embed, frame, script and the rest.
// srcset, imagesrcset and ping are split into their URLs first. <noscript>
// content is parsed as elements and scanned.
//
// The style attribute, <style> elements, .css files and EVERY other attribute
// value (SVG fill, filter, clip-path, mask, marker-*...) are tokenized
// as CSS Syntax Level 3 section 4 does, escapes consumed inside the tokens,
// and every string-token and url-token (url(), src(), image-set(), image(),
// @import) is judged; data: is allowed there. A malformed url() is refused.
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
	if len(os.Args) == 3 && os.Args[1] == "home" {
		os.Exit(runHome(os.Args[2]))
	}
	if len(os.Args) == 3 && os.Args[1] == "csp" {
		os.Exit(runCSP(os.Args[2]))
	}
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
	// Scripting off: the content of <noscript> is parsed as elements, so it is
	// scanned too instead of being skipped as raw text.
	doc, err := html.ParseWithOptions(src, html.ParseOptionEnableScripting(false))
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
			if tag == "script" {
				bad = append(bad, fmt.Sprintf("%s: <script> is refused (the site is served with script-src 'none')", file))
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
		// SVG presentation attributes (fill, filter, clip-path, mask,
		// marker-*) take CSS values. Every value is tokenized, never
		// pre-filtered on its text: a CSS escape ("u\72l(") hides "url(" from
		// a text match yet the browser decodes it (CSS Syntax 3, 4.3.7).
		bad = append(bad, cssRefs(file, "<"+tag+" "+a.Key+">", a.Val)...)
	}
	return bad
}

// refreshTarget is the "shared declarative refresh steps" of the HTML
// Standard (html.spec.whatwg.org, 4.2.5.3 Pragma directives), step for step:
// it returns the URL string the browser would navigate to. ok is false when
// the browser would not navigate to one (no URL, or a malformed delay), which
// the caller refuses too.
func refreshTarget(input string) (u string, ok bool) {
	p := 0
	skip := func() {
		for p < len(input) && isSpace(input[p]) {
			p++
		}
	}
	at := func(set string) bool { return p < len(input) && strings.IndexByte(set, input[p]) >= 0 }
	digits := func() string {
		s := p
		for p < len(input) && input[p] >= '0' && input[p] <= '9' {
			p++
		}
		return input[s:p]
	}
	skip()
	if digits() == "" && !at(".") {
		return "", false
	}
	// the delay's remaining digits and dots are ignored
	for p < len(input) && (input[p] == '.' || (input[p] >= '0' && input[p] <= '9')) {
		p++
	}
	// at is false past the end, so a delay with no URL after it (the page
	// reloads itself) returns here too.
	if !at(";, \t\n\f\r") {
		return "", false
	}
	skip()
	if at(";,") {
		p++
	}
	skip()
	u = input[p:] // "" past the end: no URL, refused by the caller
	parse := false
	if at("Uu") {
		p++
		if at("Rr") {
			p++
			if at("Ll") {
				p++
				skip()
				if at("=") {
					p++
					skip()
				} else {
					parse = true
				}
			} else {
				parse = true
			}
		} else {
			parse = true
		}
	}
	if !parse {
		quote := byte(0)
		if at(`'"`) {
			quote = input[p]
			p++
		}
		u = input[p:]
		if quote != 0 {
			if i := strings.IndexByte(u, quote); i >= 0 {
				u = u[:i]
			}
		}
	}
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

// cssRefs judges the token stream of a stylesheet (CSS Syntax Level 3, 4
// Tokenization): every string-token and url-token, whatever function or
// at-rule holds it (url(), src(), image-set(), image(), @import), must stay
// on-site. Escapes are consumed inside the tokenization, not before it.
func cssRefs(file, where, css string) []string {
	vals, malformed := cssValues(css)
	var bad []string
	if malformed {
		bad = append(bad, fmt.Sprintf("%s: %s has a malformed url(), refused", file, where))
	}
	seen := map[string]bool{}
	for _, v := range vals {
		if offSite(v, true) && !seen[v] {
			seen[v] = true
			bad = append(bad, fmt.Sprintf("%s: %s loads %q", file, where, v))
		}
	}
	return bad
}

// cssValues returns the value of every string-token and url-token of css, and
// whether a bad-url-token was met (a browser drops it; we refuse it).
func cssValues(css string) (vals []string, malformed bool) {
	css = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "\x00", "�").Replace(css)
	r := []rune(css)
	n := len(r)
	nl := func(c rune) bool { return c == '\n' }
	ws := func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' }
	valid := func(i int) bool { return r[i] == '\\' && i+1 < n && !nl(r[i+1]) }
	// escape consumes what follows a backslash (4.3.7); i is past the backslash
	// and below n: every caller has checked valid(i-1) or i+1 < n.
	escape := func(i int) (rune, int) {
		j := i
		for j < n && j-i < 6 && isHex(r[j]) {
			j++
		}
		if j == i {
			return r[i], i + 1
		}
		v, _ := strconv.ParseUint(string(r[i:j]), 16, 32)
		if j < n && ws(r[j]) {
			j++
		}
		if v == 0 || v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
			v = 0xFFFD
		}
		return rune(v), j
	}
	// str consumes a string-token body (4.3.5); i is past the opening quote.
	str := func(i int, q rune) (string, int) {
		var b strings.Builder
		for i < n {
			c := r[i]
			switch {
			case c == q:
				return b.String(), i + 1
			case nl(c):
				return b.String(), i // a bad-string-token: the newline stays
			case c == '\\':
				switch {
				case i+1 >= n:
					i++
				case nl(r[i+1]):
					i += 2
				default:
					var e rune
					e, i = escape(i + 1)
					b.WriteRune(e)
				}
			default:
				b.WriteRune(c)
				i++
			}
		}
		return b.String(), i
	}
	// name consumes an ident sequence (4.3.11).
	name := func(i int) (string, int) {
		var b strings.Builder
		for i < n {
			c := r[i]
			switch {
			case c >= 0x80 || c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
				b.WriteRune(c)
				i++
			case valid(i):
				var e rune
				e, i = escape(i + 1)
				b.WriteRune(e)
			default:
				return b.String(), i
			}
		}
		return b.String(), i
	}
	// url consumes a url-token body (4.3.6); i is past "(" and its white space.
	url := func(i int) (string, int, bool) {
		var b strings.Builder
		for i < n {
			c := r[i]
			switch {
			case c == ')':
				return b.String(), i + 1, false
			case ws(c):
				for i < n && ws(r[i]) {
					i++
				}
				if i >= n {
					return b.String(), i, false
				}
				if r[i] == ')' {
					return b.String(), i + 1, false
				}
				return "", i, true
			case c == '"' || c == '\'' || c == '(' || c < 0x20 && c != '\t' || c == 0x7f:
				return "", i, true
			case c == '\\':
				if !valid(i) {
					return "", i, true
				}
				var e rune
				e, i = escape(i + 1)
				b.WriteRune(e)
			default:
				b.WriteRune(c)
				i++
			}
		}
		return b.String(), i, false
	}
	for i := 0; i < n; {
		c := r[i]
		switch {
		case c == '/' && i+1 < n && r[i+1] == '*':
			i += 2
			for i < n && !(r[i] == '*' && i+1 < n && r[i+1] == '/') {
				i++
			}
			i += 2 // past "*/" (or the end of an unterminated comment)
		case c == '"' || c == '\'':
			var s string
			s, i = str(i+1, c)
			vals = append(vals, s)
		case c >= 0x80 || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || valid(i):
			var id string
			id, i = name(i)
			id = strings.ToLower(id)
			if (id == "url" || id == "src") && i < n && r[i] == '(' {
				i++
				j := i
				for j < n && ws(r[j]) {
					j++
				}
				if j < n && (r[j] == '"' || r[j] == '\'') {
					break // a function token: its string is judged next
				}
				var s string
				var bad bool
				s, i, bad = url(j)
				if bad {
					malformed = true
					for i < n && r[i] != ')' { // a bad-url-token runs to ")"
						if valid(i) {
							_, i = escape(i + 1)
						} else {
							i++
						}
					}
					i++
				} else {
					vals = append(vals, s)
				}
			}
		default:
			i++
		}
	}
	return vals, malformed
}

func isHex(c rune) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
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
