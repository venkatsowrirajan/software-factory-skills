package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// schemeRe matches the scheme of an absolute URL, such as https: or mailto:.
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// checkLinks wants every relative link in a skill's SKILL.md and its
// references/*.md to name a file or dir that exists, relative to the file
// that links it. It skips absolute URLs, absolute paths and bare anchors, and
// drops any #anchor or ?query from a path before it looks the path up.
func checkLinks(root string) []error {
	var files []string
	for _, pattern := range []string{"SKILL.md", "references/*.md"} {
		m, _ := filepath.Glob(filepath.Join(root, "plugins", "*", "skills", "*", pattern))
		files = append(files, m...)
	}
	sort.Strings(files)
	var errs []error
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		rel, _ := filepath.Rel(root, path)
		for _, l := range markdownLinks(src) {
			target := localTarget(l.dest)
			if target == "" {
				continue
			}
			_, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(target)))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				errs = append(errs, fmt.Errorf("%s:%d: link target %s does not exist", filepath.ToSlash(rel), l.line, l.dest))
			case err != nil:
				errs = append(errs, fmt.Errorf("%s:%d: link target %s: %w", filepath.ToSlash(rel), l.line, l.dest, err))
			}
		}
	}
	return errs
}

type mdLink struct {
	dest string
	line int
}

// markdownLinks returns the destinations of the inline links and images in
// src, and of its link reference definitions, used or not, each with the line
// it is on, in source order.
func markdownLinks(src []byte) []mdLink {
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	lineAt := func(offset int) int { return bytes.Count(src[:offset], []byte("\n")) + 1 }
	var links []mdLink
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		// A reference link or image takes its definition's destination,
		// which is checked at the definition's own line.
		switch n := n.(type) {
		case *ast.LinkReferenceDefinition:
			links = append(links, mdLink{string(n.Destination), lineAt(n.Lines().At(0).Start)})
		case *ast.Link:
			if n.Reference == nil {
				links = append(links, mdLink{string(n.Destination), lineAt(nodeOffset(n))})
			}
		case *ast.Image:
			if n.Reference == nil {
				links = append(links, mdLink{string(n.Destination), lineAt(nodeOffset(n))})
			}
		}
		return ast.WalkContinue, nil
	})
	return links
}

// nodeOffset returns where inline node n starts in the source: at its first
// text. A link with no text, like [](x.md), has none, so it falls back to the
// first line of the block holding it, which is only approximate when that
// block spans several lines.
func nodeOffset(n ast.Node) int {
	for c := n.FirstChild(); c != nil; c = c.FirstChild() {
		if t, ok := c.(*ast.Text); ok {
			return t.Segment.Start
		}
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock && p.Lines().Len() > 0 {
			return p.Lines().At(0).Start
		}
	}
	return 0
}

// localTarget returns the file path a link destination names, or "" when it
// names no local file: an absolute URL, an absolute path or a bare anchor.
// Like a renderer, it resolves backslash escapes and entity references in
// the raw destination first, then percent-decoding.
func localTarget(raw string) string {
	dest := string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations([]byte(raw)))))
	if dest == "" || dest[0] == '#' || dest[0] == '/' || schemeRe.MatchString(dest) {
		return ""
	}
	path, _, _ := strings.Cut(dest, "#")
	path, _, _ = strings.Cut(path, "?")
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	return path
}
