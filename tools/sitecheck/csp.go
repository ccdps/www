package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

// servedCSP is the Content-Security-Policy the production server sends. It is
// set in the Caddy site block of the deployment repository, not here; this copy
// is what "sitecheck csp" holds the built pages to (CSP Level 3,
// w3.org/TR/CSP3). A change to the server's policy must change this and the
// README together.
const servedCSP = "default-src 'self'; img-src 'self'; style-src 'self'; script-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"

// cspEmbedders are the elements the policy blocks or has no use for: scripts
// (script-src 'none'), plugins (object-src 'none'), frames (default-src),
// <base> (base-uri 'none') and forms (form-action 'none').
var cspEmbedders = map[string]bool{"script": true, "object": true, "embed": true, "applet": true, "iframe": true, "frame": true, "frameset": true, "base": true, "form": true}

// CheckCSP returns what the built pages under dir need that servedCSP forbids:
//   - script-src 'none': <script>, on* event-handler attributes, javascript: URLs;
//   - style-src 'self' (no 'unsafe-inline'): <style> elements and style=""
//     attributes, which the browser blocks as inline styles;
//   - img-src and default-src 'self': any data: URL (images, fonts, styles);
//   - object-src, default-src, base-uri, form-action: <object>, <embed>,
//     <iframe>, <base>, <form>.
//
// .css files are checked for data: URLs. Every CSS value is tokenized by
// cssValues, so an escaped "d\61ta:" is seen.
func CheckCSP(dir string) (bad []string, pages int, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".html" && ext != ".htm" && ext != ".css" && ext != ".svg" {
			return nil
		}
		b, rerr := readBounded(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(dir, p)
		if ext == ".css" {
			bad = append(bad, cspCSS(rel, string(b))...)
			return nil
		}
		if ext != ".svg" {
			pages++
		}
		found, ferr := cspHTML(rel, bytes.NewReader(b))
		bad = append(bad, found...)
		return ferr
	})
	if err == nil && pages == 0 {
		err = fmt.Errorf("no HTML page under %s", dir)
	}
	return bad, pages, err
}

func isData(v string) bool { return hasScheme(v, "data:") }

// isJS reports a javascript: URL the way a browser reads it.
func isJS(v string) bool { return hasScheme(v, "javascript:") }

// hasScheme drops tab, CR and LF anywhere and C0 controls and spaces at the
// ends, as the URL parser does, then tests the scheme prefix.
func hasScheme(v, prefix string) bool {
	v = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, v)
	v = strings.ToLower(strings.TrimFunc(v, func(r rune) bool { return r <= 0x20 }))
	return strings.HasPrefix(v, prefix)
}

func cspCSS(file, css string) []string {
	vals, _ := cssValues(css)
	var bad []string
	for _, v := range vals {
		if isData(v) {
			bad = append(bad, fmt.Sprintf("%s: a data: URL in CSS is forbidden by the policy (no data: source)", file))
		}
	}
	return bad
}

func cspHTML(file string, src io.Reader) ([]string, error) {
	doc, err := html.ParseWithOptions(src, html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, err
	}
	var bad []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if cspEmbedders[tag] {
				bad = append(bad, fmt.Sprintf("%s: <%s> is forbidden by the policy", file, tag))
			}
			if tag == "style" {
				bad = append(bad, fmt.Sprintf("%s: <style> is an inline style, forbidden by style-src 'self'", file))
				css := ""
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					css += c.Data
				}
				bad = append(bad, cspCSS(file, css)...)
			}
			for _, a := range n.Attr {
				key := strings.ToLower(a.Key)
				switch {
				case key == "style":
					bad = append(bad, fmt.Sprintf("%s: <%s style> is an inline style, forbidden by style-src 'self'", file, tag))
					bad = append(bad, cspCSS(file, a.Val)...)
				case strings.HasPrefix(key, "on"):
					bad = append(bad, fmt.Sprintf("%s: <%s %s> is an inline handler, forbidden by script-src 'none'", file, tag, key))
				case key == "srcdoc":
					bad = append(bad, fmt.Sprintf("%s: <%s srcdoc> is forbidden by the policy", file, tag))
				case key == "srcset" || key == "imagesrcset":
					for _, u := range srcsetURLs(a.Val) {
						if isData(u) {
							bad = append(bad, fmt.Sprintf("%s: <%s %s> data: URL is forbidden by img-src 'self'", file, tag, key))
						}
					}
				default:
					if isData(a.Val) || isJS(a.Val) {
						bad = append(bad, fmt.Sprintf("%s: <%s %s> %q is forbidden by the policy", file, tag, key, a.Val))
					}
					bad = append(bad, cspCSS(file, a.Val)...)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return bad, nil
}

// runCSP implements "sitecheck csp <dir>".
func runCSP(dir string) int {
	bad, pages, err := CheckCSP(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sitecheck:", err)
		return 2
	}
	for _, b := range bad {
		fmt.Println(b)
	}
	if len(bad) > 0 {
		return 1
	}
	fmt.Printf("sitecheck csp: %d page(s) need nothing the served policy forbids\n", pages)
	return 0
}
