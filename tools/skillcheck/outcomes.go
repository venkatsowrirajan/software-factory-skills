package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// The skill text and the graph must agree. A skill with next names each of
// its outcomes in a "## Outcomes" list, one "word: condition" item per
// outcome, and registry.json's next picks the skill that runs after it. So
// the text never hands off to a skill it doesn't call, and never counts
// rounds, since graph.limit owns the cap.

const outcomesHeading = "Outcomes"

// outcomeItemRe matches an Outcomes list item: an outcome word, a colon and
// its condition.
var outcomeItemRe = regexp.MustCompile(`^([a-z_]+):\s+\S`)

// handoffRe matches the verbs that start another skill: hand, feed, invoke,
// run, start, route (to) and then, in any form.
var handoffRe = regexp.MustCompile(`(?i)\b(?:hand(?:s|ed|ing)?|feed(?:s|ing)?|fed|invok(?:e|es|ed|ing)|run(?:s|ning)?|ran|start(?:s|ed|ing)?|rout(?:e|es|ed|ing)|then)\b`)

// roundCountRe matches a count of two or more next to round, cycle or pass,
// with at most one word between them, joined by spaces, hyphens or slashes:
// "after three cycles", "5 review rounds", "three disagreement cycles",
// "a 3-round cap", "two review/fix passes". One round is a unit of work, not
// a cap.
var roundCountRe = regexp.MustCompile(`(?i)\b(?:\d+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)(?:[\s/-]+[a-z]+(?:[/-][a-z]+)*)?[\s/-]+(?:rounds?|cycles?|pass(?:es)?)\b`)

// codeSpanRe matches an inline code span in a block's text, as blockText
// writes it.
var codeSpanRe = regexp.MustCompile("`([^`]*)`")

// sentenceEndRe matches the end of a sentence: a stop, then space.
var sentenceEndRe = regexp.MustCompile(`[.!?]["')\]]*\s+`)

// checkSkillText wants each skill's SKILL.md Outcomes section to list
// exactly its registry outcomes, its handoff sentences to name only skills
// in its calls, and no round counts.
func checkSkillText(root string, reg registry, bad func(string, ...any)) {
	names := map[string]bool{}
	for _, e := range reg.Skills {
		names[e.Name] = true
	}
	for _, e := range reg.Skills {
		path := filepath.Join(root, "plugins", e.Plugin, "skills", e.Name, "SKILL.md")
		src, err := os.ReadFile(path)
		if err != nil {
			continue // checkSkillFile reports it
		}
		fm, _ := frontmatter(string(src))
		body := blankFrontmatter(src)
		doc := goldmark.DefaultParser().Parse(text.NewReader(body))
		checkOutcomesSection(e, doc, body, bad)
		checkProse(e, "description", fm.Description, names, bad)
		for _, b := range proseBlocks(doc, body) {
			checkProse(e, fmt.Sprintf("SKILL.md:%d", b.line), b.text, names, bad)
		}
	}
}

// blankFrontmatter returns src with its frontmatter lines emptied, so
// goldmark reads only the body and line numbers still match the file.
func blankFrontmatter(src []byte) []byte {
	lines := bytes.Split(src, []byte("\n"))
	if len(lines) == 0 || string(bytes.TrimRight(lines[0], "\r")) != "---" {
		return src
	}
	for i := 1; i < len(lines); i++ {
		if string(bytes.TrimRight(lines[i], " \r")) == "---" {
			out := bytes.Repeat([]byte("\n"), i+1)
			return append(out, bytes.Join(lines[i+1:], []byte("\n"))...)
		}
	}
	return src
}

// checkOutcomesSection wants a skill with outcomes to list each one once
// under a level-two "Outcomes" heading, and nothing else there, and a skill
// without outcomes to have no such section.
func checkOutcomesSection(e entry, doc ast.Node, src []byte, bad func(string, ...any)) {
	list, found := outcomesList(doc, src)
	if len(e.Outcomes) == 0 {
		if found {
			bad("%s: SKILL.md has an ## %s section but registry.json lists no outcomes", e.Name, outcomesHeading)
		}
		return
	}
	if !found {
		bad("%s: SKILL.md has no ## %s section; list %s there, one \"word: condition\" item each", e.Name, outcomesHeading, strings.Join(e.Outcomes, ", "))
		return
	}
	if list == nil {
		bad("%s: SKILL.md's ## %s section has no list", e.Name, outcomesHeading)
		return
	}
	named := map[string]bool{}
	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		line := strings.TrimSpace(blockText(item.FirstChild(), src))
		m := outcomeItemRe.FindStringSubmatch(line)
		switch {
		case m == nil:
			bad("%s: ## %s item %q must be an outcome word, a colon and its condition", e.Name, outcomesHeading, line)
		case named[m[1]]:
			bad("%s: ## %s lists %s twice", e.Name, outcomesHeading, m[1])
		case !slices.Contains(e.Outcomes, m[1]):
			bad("%s: ## %s names %s, which is not in its registry outcomes [%s]", e.Name, outcomesHeading, m[1], strings.Join(e.Outcomes, " "))
		}
		if m != nil {
			named[m[1]] = true
		}
	}
	for _, o := range e.Outcomes {
		if !named[o] {
			bad("%s: ## %s lacks %s, one of its registry outcomes", e.Name, outcomesHeading, o)
		}
	}
}

// outcomesList returns the first list in the level-two Outcomes section,
// and whether the section exists. The list is nil when the section has none.
func outcomesList(doc ast.Node, src []byte) (*ast.List, bool) {
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 2 || strings.TrimSpace(blockText(h, src)) != outcomesHeading {
			continue
		}
		for c := h.NextSibling(); c != nil; c = c.NextSibling() {
			if next, ok := c.(*ast.Heading); ok && next.Level <= 2 {
				break
			}
			if list, ok := c.(*ast.List); ok {
				return list, true
			}
		}
		return nil, true
	}
	return nil, false
}

type proseBlock struct {
	text string
	line int
}

// proseBlocks returns the text of each paragraph, heading and list item
// line in doc, with its first line. Code blocks and HTML are not prose.
func proseBlocks(doc ast.Node, src []byte) []proseBlock {
	var blocks []proseBlock
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.(type) {
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			line := 0
			if n.Lines().Len() > 0 {
				line = bytes.Count(src[:n.Lines().At(0).Start], []byte("\n")) + 1
			}
			blocks = append(blocks, proseBlock{blockText(n, src), line})
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return blocks
}

// blockText returns the inline text of block n on one line, with code spans
// kept in backticks.
func blockText(n ast.Node, src []byte) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.CodeSpan:
			b.WriteString("`")
			for t := c.FirstChild(); t != nil; t = t.NextSibling() {
				if s, ok := t.(*ast.Text); ok {
					b.Write(s.Segment.Value(src))
				}
			}
			b.WriteString("`")
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			b.Write(c.Segment.Value(src))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteString(" ")
			}
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// checkProse reports each sentence of prose that hands off to a registered
// skill outside e's calls, and each round count. A skill may name itself and
// may name others without a handoff verb, like "copies `clarify`'s Success
// criteria".
func checkProse(e entry, where, prose string, names map[string]bool, bad func(string, ...any)) {
	for _, s := range proseSentences(prose) {
		plain := codeSpanRe.ReplaceAllString(s, "x")
		if m := roundCountRe.FindString(plain); m != "" {
			bad("%s: %s: %q counts rounds; graph.limit in registry.json owns the cap", e.Name, where, m)
		}
		if !handoffRe.MatchString(plain) {
			continue
		}
		seen := map[string]bool{}
		for _, m := range codeSpanRe.FindAllStringSubmatch(s, -1) {
			name := m[1]
			if names[name] && name != e.Name && !slices.Contains(e.Calls, name) && !seen[name] {
				seen[name] = true
				bad("%s: %s: %q hands off to %s, which is not in its calls; name the outcome under ## %s and let next pick the skill",
					e.Name, where, s, name, outcomesHeading)
			}
		}
	}
}

// proseSentences splits prose into sentences on a stop followed by space.
func proseSentences(prose string) []string {
	var out []string
	rest := strings.Join(strings.Fields(prose), " ")
	for rest != "" {
		loc := sentenceEndRe.FindStringIndex(rest)
		if loc == nil {
			out = append(out, rest)
			break
		}
		out = append(out, strings.TrimSpace(rest[:loc[1]]))
		rest = rest[loc[1]:]
	}
	return out
}
