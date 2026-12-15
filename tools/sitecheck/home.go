package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

// dgriURL is where the acronym "DGRI" in the home page label must point.
const dgriURL = "https://www.enseignementsup-recherche.gouv.fr/fr/direction-generale-de-la-recherche-et-de-l-innovation-dgri-83753"

// homePages are the built home pages, relative to the site root: French at the
// root, English under /en/.
var homePages = []string{"index.html", filepath.Join("en", "index.html")}

// CheckHome returns what is wrong with the built home pages under dir: an
// element of class "eyebrow" (the removed small "CCDPS" line), or a label that
// does not carry exactly one link to the DGRI page whose text is only "DGRI".
func CheckHome(dir string) ([]string, error) {
	var bad []string
	for _, rel := range homePages {
		found, err := homeFile(dir, rel)
		if err != nil {
			return nil, err
		}
		bad = append(bad, found...)
	}
	return bad, nil
}

func homeFile(dir, rel string) ([]string, error) {
	b, err := readBounded(filepath.Join(dir, rel))
	if err != nil {
		return nil, err
	}
	return homeRefs(rel, bytes.NewReader(b))
}

func homeRefs(file string, src io.Reader) ([]string, error) {
	doc, err := html.Parse(src)
	if err != nil {
		return nil, err
	}
	return homeProblems(file, doc), nil
}

func homeProblems(file string, doc *html.Node) []string {
	var bad []string
	links := 0
	var walk func(n *html.Node, inLabel bool)
	walk = func(n *html.Node, inLabel bool) {
		if n.Type == html.ElementNode {
			if hasClass(n, "eyebrow") {
				bad = append(bad, fmt.Sprintf("%s: <%s class=eyebrow> is back", file, n.Data))
			}
			isLabel := n.Data == "p" && hasClass(n, "label")
			if isLabel {
				inLabel = true
			} else if inLabel && n.Data != "a" {
				bad = append(bad, fmt.Sprintf("%s: <%s> inside the label: only text and the DGRI link are allowed", file, n.Data))
			}
			if n.Data == "a" {
				href, hasHref := "", false
				for _, a := range n.Attr {
					if a.Key == "href" {
						href, hasHref = a.Val, true
					}
				}
				if hasHref && !navScheme(href) {
					bad = append(bad, fmt.Sprintf("%s: <a href> %q: only http, https, mailto and relative targets are allowed", file, href))
				}
				if inLabel {
					if href == dgriURL && text(n) == "DGRI" {
						links++
					} else {
						bad = append(bad, fmt.Sprintf("%s: label link %q (text %q) is not the DGRI link", file, href, text(n)))
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLabel)
		}
	}
	walk(doc, false)
	if links != 1 {
		bad = append(bad, fmt.Sprintf("%s: want exactly one label link to the DGRI page with text DGRI, found %d", file, links))
	}
	return bad
}

// navScheme reports whether an a[href] target is relative or uses http, https
// or mailto: the scheme is read as a browser does (leading and trailing C0
// controls and spaces stripped, tabs and newlines removed, case folded), so
// "JaVa\tScript:" is a scheme, not a path. A network-path target (//host) is a
// relative reference and passes here; Check judges it.
func navScheme(href string) bool {
	u := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, href)
	u = strings.ToLower(strings.TrimFunc(u, func(r rune) bool { return r <= 0x20 }))
	m := scheme.FindString(u)
	if m == "" {
		return true
	}
	switch m {
	case "http:", "https:", "mailto:":
		return true
	}
	return false
}

func hasClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

func text(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(sb.String())
}

// runHome implements "sitecheck home <dir>".
func runHome(dir string) int {
	bad, err := CheckHome(dir)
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
	fmt.Println("sitecheck home: no eyebrow, DGRI linked, fr and en")
	return 0
}
