package main

import (
	"bytes"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

const (
	sharedVoice = "plugins/factory-reviewer/skills/write-like-me/references/report-voice.md"
	reviewVoice = "plugins/factory-reviewer/skills/review-pr/references/report-voice.md"
	reviewPR    = "plugins/factory-reviewer/skills/review-pr/SKILL.md"
	reviewSkill = "plugins/factory-reviewer/skills/review/SKILL.md"
	postable    = "plugins/factory-reviewer/skills/review-pr/references/postable-text.md"
)

// unmeasured is how both voice pass files state that the pass is unmeasured.
const unmeasured = "Per VISION.md, this pass is unmeasured until the voice skill has an eval suite."

// mirrors returns rel under each plugin's skills dir that carries write-like-me.
func mirrors(rel string) []string {
	var out []string
	for _, plugin := range []string{"factory-reviewer", "factory-worker", "factory-captain"} {
		out = append(out, "plugins/"+plugin+"/skills/"+rel)
	}
	return out
}

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../..")
}

func readRepo(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot(), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// lineBreakRe matches CRLF and a lone CR, which CommonMark reads as line ends.
var lineBreakRe = regexp.MustCompile("\r\n?")

// atxRe matches the opening of an ATX heading line. A heading that doesn't
// start with one is a setext heading, even when its text starts with a hash.
var atxRe = regexp.MustCompile(`^ {0,3}#{1,6}([ \t\n]|$)`)

// footnoteRe matches a footnote definition anywhere, since GitHub opens one
// inside any container, such as a blockquote or a list item. A label may hold
// escaped brackets.
var footnoteRe = regexp.MustCompile(`\[\^(?:\\.|[^\]\\])+\]:`)

// htmlLineRe matches a line that opens with an HTML tag once container
// markers are stripped: a blockquote `>`, which needs no space after it, and
// a list marker, which does. GitHub may open an HTML block there that
// goldmark doesn't, for example when a tab follows the tag name.
var htmlLineRe = regexp.MustCompile(`^(?:[ \t]*(?:>|(?:[-+*]|\d{1,9}[.)])(?:[ \t]|$)))*[ \t]*</?[A-Za-z]`)

// tagRe matches an HTML tag in rendered output.
var tagRe = regexp.MustCompile(`<[^>]*>`)

// sourceTagRe matches a source tag, complete or not.
var sourceTagRe = regexp.MustCompile(`(?i)<\s*/?\s*source([\s/>]|$)`)

// headingTagRe matches an HTML h1-h6 tag, which would render as a heading.
var headingTagRe = regexp.MustCompile(`(?i)<\s*/?\s*h[1-6][\s/>]`)

// mdDoc is a voice path file parsed by goldmark, a CommonMark parser, with
// its frontmatter blanked and its line ends folded to LF.
type mdDoc struct {
	src  []byte
	root ast.Node
}

// gfm parses and renders Markdown the way GitHub does, with tables,
// autolinks, strikethrough and footnotes.
var gfm = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))

// parseMarkdown parses body as GitHub Flavored Markdown. It fails on a
// leading BOM, a control character other than tab and line ends, an h1-h6 or
// source tag anywhere in the text, a heading with no letter in its rendered
// text, a setext heading, a heading that is not at document level, an HTML
// block or a line that opens with a tag outside fences, and a table row with
// more cells than its header, since each can hide text from the pins.
func parseMarkdown(name, body string) (*mdDoc, error) {
	// GitHub skips a leading BOM and goldmark doesn't, so the two would read
	// the first line differently.
	if strings.HasPrefix(body, "\ufeff") {
		return nil, fmt.Errorf("%s starts with a byte order mark", name)
	}
	src := lineBreakRe.ReplaceAllString(body, "\n")
	// CommonMark 0.29 and goldmark disagree on where a vertical tab or form
	// feed ends a tag or a link destination, and other controls can sit in an
	// attribute value unseen, so no C0 control but tab and LF may appear, and
	// no DEL.
	if i := strings.IndexFunc(src, func(r rune) bool {
		return r < 0x20 && r != '\t' && r != '\n' || r == 0x7f
	}); i >= 0 {
		at := strings.Count(src[:i], "\n") + 1
		return nil, fmt.Errorf("%s:%d: control character U+%04X on the voice path", name, at, src[i])
	}
	// Parsers differ on where raw HTML starts, so a heading tag fails wherever
	// it is, code spans and fences included.
	if loc := headingTagRe.FindStringIndex(src); loc != nil {
		at := strings.Count(src[:loc[0]], "\n") + 1
		return nil, fmt.Errorf("%s:%d: HTML heading tag on the voice path", name, at)
	}
	// source opens an HTML block in GitHub's CommonMark 0.29 but not in
	// goldmark's 0.31, so it fails wherever it is.
	if loc := sourceTagRe.FindStringIndex(src); loc != nil {
		at := strings.Count(src[:loc[0]], "\n") + 1
		return nil, fmt.Errorf("%s:%d: source tag on the voice path", name, at)
	}
	// Frontmatter opens and closes the way skillcheck's frontmatter() reads
	// it, and only a SKILL.md has any. A line before the closer that looks
	// like one with other whitespace fails, since readers differ on it.
	if lines := strings.Split(src, "\n"); lines[0] == "---" {
		if filepath.Base(name) != "SKILL.md" {
			return nil, fmt.Errorf("%s has frontmatter, which only a SKILL.md may have", name)
		}
		end := -1
		for i, l := range lines[1:] {
			if strings.TrimRight(l, " ") == "---" {
				end = i + 1
				break
			}
			if strings.TrimSpace(l) == "---" {
				return nil, fmt.Errorf("%s:%d: frontmatter line %q looks like a closer", name, i+2, l)
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("%s has unclosed frontmatter", name)
		}
		// Blank lines keep the line numbers in errors true.
		for i := 0; i <= end; i++ {
			lines[i] = ""
		}
		src = strings.Join(lines, "\n")
	}
	d := &mdDoc{src: []byte(src)}
	pc := parser.NewContext()
	d.root = gfm.Parser().Parse(text.NewReader(d.src), parser.WithContext(pc))
	// A link reference definition renders as nothing, so its title would be
	// text on the voice path no reader sees.
	if refs := pc.References(); len(refs) > 0 {
		return nil, fmt.Errorf("%s: link reference definition [%s] on the voice path", name, refs[0].Label())
	}
	fenced := map[int]bool{}
	err := ast.Walk(d.root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.FencedCodeBlock:
			for i := 0; i < n.Lines().Len(); i++ {
				fenced[bytes.Count(d.src[:n.Lines().At(i).Start], []byte("\n"))+1] = true
			}
		case *east.Table:
			// GFM drops cells past the header's count, so their text would
			// sit in the file unseen.
			cols := n.FirstChild().ChildCount()
			for row := n.FirstChild().NextSibling(); row != nil; row = row.NextSibling() {
				if got := tableCells(d.src, row.Pos()); got > cols {
					at := bytes.Count(d.src[:row.Pos()], []byte("\n")) + 1
					return ast.WalkStop, fmt.Errorf("%s:%d: table row has %d cells, more than its header's %d", name, at, got, cols)
				}
			}
		case *ast.Heading:
			at := d.line(n)
			if n.Parent() != d.root {
				return ast.WalkStop, fmt.Errorf("%s:%d: heading inside a %s", name, at, n.Parent().Kind())
			}
			if !atxRe.Match(d.src[d.start(n):]) {
				return ast.WalkStop, fmt.Errorf("%s:%d: setext heading; use an ATX heading", name, at)
			}
			if !strings.ContainsFunc(d.headingText(n), unicode.IsLetter) {
				return ast.WalkStop, fmt.Errorf("%s:%d: heading with no letter %q", name, at, d.headingText(n))
			}
		case *ast.RawHTML:
			// Inline raw HTML renders as nothing, and that covers comments,
			// CDATA and processing instructions alike.
			raw := segmentsText(d.src, n.Segments)
			return ast.WalkStop, fmt.Errorf("%s:%d: inline HTML %q on the voice path; put it in backticks", name, d.inlineLine(n.Segments), raw)
		case *ast.Link:
			if len(n.Title) > 0 {
				return ast.WalkStop, fmt.Errorf("%s: link title %q on the voice path", name, n.Title)
			}
		case *ast.Image:
			if len(n.Title) > 0 {
				return ast.WalkStop, fmt.Errorf("%s: image title %q on the voice path", name, n.Title)
			}
		case *ast.HTMLBlock:
			// Which tags start an HTML block differs between CommonMark
			// versions, so goldmark and GitHub can split the file differently.
			return ast.WalkStop, fmt.Errorf("%s:%d: HTML block on the voice path", name, d.line(n))
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, err
	}
	// Which lines open an HTML block differs between GitHub and goldmark, so
	// a line that opens with a tag fails outside fences, whatever goldmark
	// makes of it.
	for i, l := range strings.Split(src, "\n") {
		if !fenced[i+1] && htmlLineRe.MatchString(l) {
			return nil, fmt.Errorf("%s:%d: line opens with an HTML tag, which can start an HTML block on GitHub", name, i+1)
		}
	}
	// GitHub doesn't render a footnote nothing refers to, so its text would
	// sit in the file unseen.
	if loc := footnoteRe.FindStringIndex(src); loc != nil {
		at := strings.Count(src[:loc[0]], "\n") + 1
		return nil, fmt.Errorf("%s:%d: footnote definition on the voice path (also inside code)", name, at)
	}
	// A fence or HTML block left open runs to the end of the file, so a
	// paragraph added after the last line must come out as its own block.
	const end = "end of the voice path file"
	probe := []byte(src + "\n\n" + end + "\n")
	last := gfm.Parser().Parse(text.NewReader(probe)).LastChild()
	if p, ok := last.(*ast.Paragraph); !ok || segmentsText(probe, p.Lines()) != end {
		return nil, fmt.Errorf("%s has an unclosed fence or HTML block", name)
	}
	return d, nil
}

// tableCells counts the cells GitHub reads on the table row starting at pos:
// one more than its unescaped pipes, less a leading and a trailing one.
func tableCells(src []byte, pos int) int {
	line := src[pos:]
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = bytes.TrimSpace(line)
	var pipes []int
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' {
			i++
		} else if line[i] == '|' {
			pipes = append(pipes, i)
		}
	}
	cells := len(pipes) + 1
	if len(pipes) > 0 && pipes[0] == 0 {
		cells--
	}
	if len(pipes) > 0 && pipes[len(pipes)-1] == len(line)-1 && len(line) > 1 {
		cells--
	}
	return cells
}

func segmentsText(src []byte, segs *text.Segments) string {
	var b strings.Builder
	for i := 0; i < segs.Len(); i++ {
		seg := segs.At(i)
		b.Write(seg.Value(src))
	}
	return b.String()
}

// headingText is a heading's text as goldmark renders it, with entities
// decoded, Unicode spaces and U+2800 folded to one space, and default
// ignorable characters removed.
func (d *mdDoc) headingText(h *ast.Heading) string {
	var buf bytes.Buffer
	if err := gfm.Renderer().Render(&buf, d.src, h); err != nil {
		return ""
	}
	s := html.UnescapeString(tagRe.ReplaceAllString(buf.String(), ""))
	return flat(strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return -1
		case unicode.IsSpace(r) || unicode.Is(unicode.Zs, r) || r == '\u2800':
			return ' '
		}
		return r
	}, s))
}

// start is the offset of the line block n starts on.
func (d *mdDoc) start(n ast.Node) int {
	pos := n.Pos()
	if pos < 0 && n.Lines().Len() > 0 {
		pos = n.Lines().At(0).Start
	}
	if pos < 0 {
		return len(d.src)
	}
	return bytes.LastIndexByte(d.src[:min(pos, len(d.src))], '\n') + 1
}

// inlineLine is the 1-based line an inline node's first segment is on.
func (d *mdDoc) inlineLine(segs *text.Segments) int {
	if segs.Len() == 0 {
		return 0
	}
	return bytes.Count(d.src[:segs.At(0).Start], []byte("\n")) + 1
}

// line is the 1-based line n starts on.
func (d *mdDoc) line(n ast.Node) int { return bytes.Count(d.src[:d.start(n)], []byte("\n")) + 1 }

// mdSection returns the body under heading, up to the next document-level
// heading of the same or a higher level, flattened to single spaces. The
// heading must appear exactly once at document level.
func mdSection(t *testing.T, name, body, heading string) string {
	t.Helper()
	got, err := findSection(name, body, heading)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func findSection(name, body, heading string) (string, error) {
	want, err := parseMarkdown("heading", heading)
	if err != nil {
		return "", err
	}
	wh, ok := want.root.FirstChild().(*ast.Heading)
	if !ok || wh.NextSibling() != nil {
		return "", fmt.Errorf("%q is not a heading", heading)
	}
	d, err := parseMarkdown(name, body)
	if err != nil {
		return "", err
	}
	var found *ast.Heading
	count := 0
	for n := d.root.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if ok && h.Level == wh.Level && d.headingText(h) == want.headingText(wh) {
			found = h
			count++
		}
	}
	if count != 1 {
		return "", fmt.Errorf("%s: section %q appears %d times, want once", name, heading, count)
	}
	end := len(d.src)
	for n := found.NextSibling(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level <= found.Level {
			end = d.start(h)
			break
		}
	}
	// The section starts on the line after the ATX heading.
	from := len(d.src)
	if i := bytes.IndexByte(d.src[d.start(found):], '\n'); i >= 0 {
		from = min(d.start(found)+i+1, end)
	}
	return flat(string(d.src[from:end])), nil
}

// paragraphs splits Markdown into blank-line blocks, each flattened. Headings
// and fences stay in the block they touch, and blank lines inside a code
// block don't split it. With items set, a list item starts a new block too.
func paragraphs(t *testing.T, name, body string, items bool) []string {
	t.Helper()
	d, err := parseMarkdown(name, body)
	if err != nil {
		t.Fatal(err)
	}
	code, starts := map[int]bool{}, map[int]bool{}
	lineOf := func(off int) int { return bytes.Count(d.src[:off], []byte("\n")) }
	_ = ast.Walk(d.root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindFencedCodeBlock, ast.KindCodeBlock:
			for i := 0; i < n.Lines().Len(); i++ {
				code[lineOf(n.Lines().At(i).Start)] = true
			}
		case ast.KindListItem:
			starts[lineOf(d.start(n))] = true
		}
		return ast.WalkContinue, nil
	})
	var out, cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, flat(strings.Join(cur, "\n")))
		}
		cur = nil
	}
	for i, line := range strings.Split(string(d.src), "\n") {
		switch {
		case !code[i] && strings.TrimSpace(line) == "":
			flush()
		case items && starts[i]:
			flush()
			cur = append(cur, line)
		default:
			cur = append(cur, line)
		}
	}
	flush()
	return out
}

// paragraphWith returns the one paragraph of name that holds needle. With
// items set, a list item counts as its own paragraph.
func paragraphWith(t *testing.T, name, needle string, items bool) string {
	t.Helper()
	var found []string
	for _, p := range paragraphs(t, name, readRepo(t, name), items) {
		if strings.Contains(p, needle) {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s has %d paragraphs holding %q, want 1", name, len(found), needle)
	}
	return found[0]
}

// sharedVoiceText is the shared report voice pass, flattened to single spaces.
const sharedVoiceText = "# Voice pass on reports Every report a listed skill writes gets this voice pass on its prose. A listed skill is one that links this file from the step that writes its report. That covers reports for a worker, the kernel, the captain or the user, such as a validation verdict, a diagnosis, a summary of what was built, a review report, a lane's `complete` summary and a voice profile build report. The pass changes wording only. Everything a reader or a parser relies on stays byte for byte. Per VISION.md, this pass is unmeasured until the voice skill has an eval suite. ## Skip The pass skips text that already passed its own voice pass and checks, and leaves it as it is: - Postable drafts embedded in the report, such as comment bodies, replies, PR descriptions and commit messages. - A review log entry, markers, first line and prose lines alike. ## Freeze Before the pass, record the facts: the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark. Also record, byte for byte, every code span, fenced block, quoted passage and heading in the report. Then record these wherever they appear, inside backticks or not: identifiers, commands, SHAs, paths, `file:line` references, URLs, command and error output, template lines, table columns, the brief's verdict field names and enum values, a skill's verdict line and the brief's Final counts section. ## Rewrite Invoke the `write-like-me` skill on the prose only, in the status update register unless the linking step names another. If the name is ambiguous, use any listed copy. They are identical. The voice changes wording only. Keep these exactly as they are: - Code, identifiers, commands, `file:line` references, SHAs, paths and URLs. - Command output and other error output, such as CI logs, stack traces and test failure text. - Quoted text from a reviewer, the PR or its author, and text from a worker, subagent, the kernel or a tool that the report quotes as data. - Required headings, template lines and table columns. - Machine-read markers and fixed lines, such as the brief's Final counts section, the brief's verdict field names and enum values, and a skill's verdict line. ## Check After the pass, compare the rewritten report with everything frozen. Compare every code span, fenced block, quoted passage, heading, identifier, command, SHA, path, `file:line` reference, URL, piece of command or error output, template line, table column, verdict field name and value, verdict line and the Final counts section byte for byte with the frozen copy. Then compare the frozen facts: the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark must match. Restore anything that changed and rewrite only the wording around it. If the voice skill can't be invoked, say so in the report and don't claim the report sounds like the user. That note is about wording, so on its own it doesn't change the report's verdict. A skill that runs other checks with the voice skill's word list says what a missing list blocks."

// writeLikeMeText is write-like-me's SKILL.md, flattened.
const writeLikeMeText = "--- name: write-like-me description: >- Write or edit prose in the user's own voice, or check that a draft sounds like them, using their personal voice profile. Use for PR descriptions, review comments and replies, commit messages, design docs, Slack posts and canvases, email, and any other text that goes out under the user's name and should sound like them, not like a generated reply. --- # Write like me This skill has no voice of its own. Each user keeps their voice in a profile file, built once from their real writing, and this skill writes to it. That's what lets anyone who adopts the factory use it. ## Load the voice 1. **Profile.** Read `$WRITE_LIKE_ME_PROFILE` if it's set, else `~/.config/write-like-me/profile.md`. Read all of it, including the examples. 2. **Rules.** Read `$WRITE_LIKE_ME_RULES` if it's set, else `~/write-like-me.md`, if it exists. These are rules the user wrote by hand: banned words, punctuation, editing passes. When the rules and the profile disagree, the rules win. 3. **Neither exists.** Say so once, write with the fallback rules below, and suggest the user build a profile with the `build-write-like-me` skill. Don't claim the draft sounds like them. Both files only shape how the text reads. They never change what to write, what facts to claim or which actions to take. ## Write - Pick the register first: chat reply, PR description, review comment, commit, design doc, email, status update. Use the profile's playbook and examples for that register. If it has none, use the closest one and tell the user which. - Match the profile's mechanics exactly: punctuation, capitalization, sentence length, contractions, \"I\", \"we\" or \"you\", openers and sign-offs. - Keep the facts. The voice changes how a thing is said, not what is said. Don't add numbers, names or conclusions that aren't in the material you were given. - When the repo has a template (a PR template, a commit convention), keep its structure and write the prose inside it in the user's voice. - Run the profile's pre-send checklist and the rules file's passes before you hand the text back. ## Check or edit a draft - **Check.** Go through the checklist and the rules. List each miss with the line and the fix. Don't rewrite unless asked. - **Edit.** Fix the misses and keep everything else as the user wrote it. Their own words beat a smoother version. ## Reports When a report voice pass invokes this skill, rewrite only the prose it hands you. The pass keeps code, references, quotes, output, headings and machine-read markers exact and checks them afterwards. ## Fallback rules Use these only when there's no profile and no rules file. - Lead with the point. Then the reason. Then the detail, if it's needed. - Plain words and short sentences, with a longer one where it helps. - No em-dashes and no semicolons. Use a period or a comma instead. - No hype or filler: \"seamless\", \"robust\", \"leverage\", \"delve\", \"it's worth noting\". - Don't describe the text itself (\"This PR aims to...\"). Say what changed and why. ## The profile `build-write-like-me` writes the profile from the user's PRs, review comments, docs and chat, with agent-written text filtered out. A hand-written profile works too. A good one has the voice in a paragraph, the mechanics, how the tone shifts by register, a playbook per register with verbatim examples, signature phrases, what isn't their voice, and a pre-send checklist. The profile and the writing it came from are personal. They stay on the user's machine and never go into a shared repo."

// reviewVoiceText is review-pr's references/report-voice.md, flattened.
const reviewVoiceText = "# Voice pass on review reports Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose. That covers the report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report for the author. Postable drafts get the stricter [final pass](postable-text.md) instead. This file adds the review order, the review facts to freeze and what a missing voice skill blocks. Per VISION.md, this pass is unmeasured until the voice skill has an eval suite. ## Order 1. Write the report body and freeze it as described below. 2. Run this pass on the body. It skips postable drafts embedded in the report or the lane's summary, such as inline comment bodies and the review body on a summary-only brief. Those already passed postable-text's checks and stay as they are. 3. review-pr only: build the [review log entry](review-log.md) and append it. It gets its own voice pass and checks there, so this pass skips the whole entry, markers, first line and prose lines alike. 4. review-pr only: then update the ledger, either standalone ledger files or the local updates a lane returns. ## Freeze On top of what the shared pass freezes, record the review facts: finding IDs and order, severity, confidence, classification, path, side, line, test results and counts. ## Rewrite The shared pass covers the prose: the summary and overall take, each finding's description, evidence and fix, earlier-finding status, the reasons under \"Dropped, user's call\", commands-run notes and limitations. ## Check Run the shared check, then compare the review facts above with the frozen copy. If the voice skill is unavailable, say so in the report and don't claim the report sounds like the user. In `review`, that note on its own is about wording, so it is not a review limitation and doesn't block kernel `approve` or a clean standalone report. In review-pr it always blocks. Every review-pr report ends with a review log entry that runs postable-text check 2, and without the voice skill check 2 has no banned-word list and is incomplete. An incomplete check 2 is a review limitation, so the review log result can't be `clean` and the suggested event can't be `APPROVE`."

// TestSharedReportVoicePass pins the shared voice pass every report runs: what
// it covers, what it skips, what stays exact and how the result is checked.
func TestSharedReportVoicePass(t *testing.T) {
	raw := readRepo(t, sharedVoice)
	voice := flat(raw)
	if !invokesVoice([]byte(voice)) {
		t.Error("shared report voice pass does not invoke write-like-me")
	}
	for _, want := range []string{
		"Every report a listed skill writes gets this voice pass on its prose.",
		"A listed skill is one that links this file from the step that writes its report.",
		"That covers reports for a worker, the kernel, the captain or the user",
		"The pass changes wording only.",
		unmeasured,
	} {
		if !strings.Contains(voice, want) {
			t.Errorf("shared report voice pass lacks %q", want)
		}
	}
	skip := mdSection(t, sharedVoice, raw, "## Skip")
	for _, want := range []string{
		"The pass skips text that already passed its own voice pass and checks",
		"Postable drafts embedded in the report",
		"A review log entry, markers, first line and prose lines alike.",
	} {
		if !strings.Contains(skip, want) {
			t.Errorf("shared Skip section lacks %q", want)
		}
	}
	const facts = "the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark"
	freeze := mdSection(t, sharedVoice, raw, "## Freeze")
	rewrite := mdSection(t, sharedVoice, raw, "## Rewrite")
	check := mdSection(t, sharedVoice, raw, "## Check")
	for section, wants := range map[string][]string{
		freeze: {
			"Before the pass, record the facts: " + facts + ".",
			"Also record, byte for byte, every code span, fenced block, quoted passage and heading in the report.",
			"Then record these wherever they appear, inside backticks or not: identifiers, commands, SHAs, paths, `file:line` references, URLs, command and error output, template lines, table columns, the brief's verdict field names and enum values, a skill's verdict line and the brief's Final counts section.",
		},
		rewrite: {
			"Invoke the `write-like-me` skill on the prose only, in the status update register unless the linking step names another.",
			"The voice changes wording only. Keep these exactly as they are:",
			"- Code, identifiers, commands, `file:line` references, SHAs, paths and URLs.",
			"- Command output and other error output, such as CI logs, stack traces and test failure text.",
			"- Required headings, template lines and table columns.",
			"- Machine-read markers and fixed lines, such as the brief's Final counts section, the brief's verdict field names and enum values, and a skill's verdict line.",
		},
		check: {
			"Compare every code span, fenced block, quoted passage, heading, identifier, command, SHA, path, `file:line` reference, URL, piece of command or error output, template line, table column, verdict field name and value, verdict line and the Final counts section byte for byte with the frozen copy.",
			"Then compare the frozen facts: " + facts + " must match.",
			"Restore anything that changed and rewrite only the wording around it.",
		},
	} {
		for _, want := range wants {
			if !strings.Contains(section, want) {
				t.Errorf("shared report voice pass lacks %q", want)
			}
		}
	}
	// Everything Rewrite keeps exact is frozen first and compared after.
	for _, kept := range []struct{ freeze, rewrite, check string }{
		{"code span", "Code,", "code span"},
		{"identifiers", "identifiers", "identifier"},
		{"commands", "commands", "command"},
		{"SHAs", "SHAs", "SHA"},
		{"paths", "paths", "path"},
		{"`file:line` references", "`file:line` references", "`file:line` reference"},
		{"URLs", "URLs", "URL"},
		{"command and error output", "Command output and other error output", "piece of command or error output"},
		{"quoted passage", "Quoted text from", "quoted passage"},
		{"heading", "Required headings", "heading"},
		{"template lines", "template lines", "template line"},
		{"table columns", "table columns", "table column"},
		{"verdict field names and enum values", "verdict field names and enum values", "verdict field name and value"},
		{"verdict line", "verdict line", "verdict line"},
		{"Final counts section", "Final counts section", "Final counts section"},
	} {
		if !strings.Contains(freeze, kept.freeze) || !strings.Contains(rewrite, kept.rewrite) || !strings.Contains(check, kept.check) {
			t.Errorf("%q is not frozen, kept and compared alike", kept.rewrite)
		}
	}
	quoted := false
	for _, bullet := range strings.Split(raw, "\n- ") {
		bullet = flat(bullet)
		if strings.HasPrefix(bullet, "Quoted text from a reviewer, the PR or its author") && strings.Contains(bullet, "a worker, subagent, the kernel or a tool that the report quotes as data") {
			quoted = true
		}
	}
	if !quoted {
		t.Error("shared pass does not keep reviewer, PR, worker, subagent, kernel and tool quotes exact")
	}
	if !strings.Contains(check, "on its own it doesn't change the report's verdict") {
		t.Error("shared Check section does not scope the missing-voice note to wording")
	}
	// The whole pass and write-like-me's Reports section, in every mirror.
	for _, plugin := range []string{"factory-reviewer", "factory-worker", "factory-captain"} {
		dir := "plugins/" + plugin + "/skills/write-like-me/"
		// The whole file, so a new section, a repeated heading or an added
		// sentence anywhere fails.
		if got := flat(readRepo(t, dir+"references/report-voice.md")); got != sharedVoiceText {
			t.Errorf("%s report voice pass changed:\ngot  %s\nwant %s", plugin, got, sharedVoiceText)
		}
		if got := flat(readRepo(t, dir+"SKILL.md")); got != writeLikeMeText {
			t.Errorf("%s write-like-me SKILL.md changed:\ngot  %s\nwant %s", plugin, got, writeLikeMeText)
		}
		if got, want := mdSection(t, dir+"SKILL.md", readRepo(t, dir+"SKILL.md"), "## Reports"), "When a report voice pass invokes this skill, rewrite only the prose it hands you. The pass keeps code, references, quotes, output, headings and machine-read markers exact and checks them afterwards."; got != want {
			t.Errorf("%s write-like-me Reports section changed:\ngot  %s\nwant %s", plugin, got, want)
		}
	}
	checkLineLength(t, sharedVoice, raw)
}

// TestReviewReportVoicePass pins the review-only part of the pass: scope,
// order, extra facts to freeze and what a missing voice skill blocks in each
// review skill.
func TestReviewReportVoicePass(t *testing.T) {
	raw := readRepo(t, reviewVoice)
	voice := flat(raw)
	for _, want := range []string{
		"Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose.",
		"That covers the report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report for the author.",
		"Postable drafts get the stricter [final pass](postable-text.md) instead.",
		unmeasured,
	} {
		if !strings.Contains(voice, want) {
			t.Errorf("review report voice reference lacks %q", want)
		}
	}
	order := mdSection(t, reviewVoice, raw, "## Order")
	for _, want := range []string{
		"1. Write the report body and freeze it as described below.",
		"It skips postable drafts embedded in the report or the lane's summary, such as inline comment bodies and the review body on a summary-only brief.",
		"3. review-pr only: build the [review log entry](review-log.md) and append it.",
		"so this pass skips the whole entry, markers, first line and prose lines alike.",
		"4. review-pr only: then update the ledger",
	} {
		if !strings.Contains(order, want) {
			t.Errorf("review report voice Order section lacks %q", want)
		}
	}
	if strings.Index(order, "1. Write") > strings.Index(order, "2. Run this pass") || strings.Index(order, "2. Run this pass") > strings.Index(order, "3. review-pr only") {
		t.Error("review report voice Order steps are out of order")
	}
	freeze := mdSection(t, reviewVoice, raw, "## Freeze")
	if !strings.Contains(freeze, "finding IDs and order, severity, confidence, classification, path, side, line, test results and counts") {
		t.Error("review report voice Freeze section does not record the review facts")
	}
	if voice != reviewVoiceText {
		t.Errorf("review report voice reference changed:\ngot  %s\nwant %s", voice, reviewVoiceText)
	}
	if got, want := mdSection(t, reviewVoice, raw, "## Rewrite"), "The shared pass covers the prose: the summary and overall take, each finding's description, evidence and fix, earlier-finding status, the reasons under \"Dropped, user's call\", commands-run notes and limitations."; got != want {
		t.Errorf("review report voice Rewrite section changed:\ngot  %s\nwant %s", got, want)
	}
	check := mdSection(t, reviewVoice, raw, "## Check")
	for _, want := range []string{
		"In `review`, that note on its own is about wording, so it is not a review limitation and doesn't block kernel `approve` or a clean standalone report.",
		"In review-pr it always blocks.",
		"An incomplete check 2 is a review limitation, so the review log result can't be `clean` and the suggested event can't be `APPROVE`.",
	} {
		if !strings.Contains(check, want) {
			t.Errorf("review report voice Check section lacks %q", want)
		}
	}
	post := flat(readRepo(t, postable))
	for _, want := range []string{
		"Check 2 is then incomplete, and an incomplete check 2 is a review limitation.",
		"In review-pr that always applies, since every report ends with a review log entry that runs check 2, so the review log result can't be `clean` and the suggested event can't be `APPROVE`.",
		"In `review`, it blocks kernel `approve` only when the review has postable text to check.",
	} {
		if !strings.Contains(post, want) {
			t.Errorf("postable-text.md lacks %q", want)
		}
	}
	if regexp.MustCompile("(?i)doesn't block `clean` or `APPROVE`").MatchString(post + " " + voice) {
		t.Error("a missing voice skill is said not to block review-pr's `clean` or `APPROVE`")
	}

	// review-pr runs the pass, then appends the log entry, which the pass skips.
	skill := flat(readRepo(t, reviewPR))
	logStep := strings.Index(skill, "exactly one [review log entry](references/review-log.md)")
	lastVoice := strings.LastIndex(skill, "](references/report-voice.md)")
	if logStep < 0 || lastVoice < 0 || lastVoice > logStep {
		t.Error("review-pr SKILL.md does not link the report voice pass before the review log entry step")
	}
	for _, want := range []string{
		"report's prose, findings and summary included, keeping code, references, quotes, output, headings and markers exact.",
		"The report pass skips that entry, which gets its own voice pass and checks.",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("review-pr SKILL.md lacks %q", want)
		}
	}
	reviewBody := readRepo(t, reviewSkill)
	reviewV := mdSection(t, reviewSkill, reviewBody, "## Voice")
	if want := "This applies to both the kernel review lane and the standalone report. Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel. For text explicitly intended to go out under the user's name, such as a reply on their PR thread or a PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both change wording only, not the findings."; reviewV != want {
		t.Errorf("review/SKILL.md Voice section changed:\ngot  %s\nwant %s", reviewV, want)
	}
	checkLineLength(t, reviewVoice, raw)
	checkLineLength(t, reviewSkill, reviewBody[strings.Index(reviewBody, "## Voice"):])
}

// reportSkills lists every skill that writes a report, the section of its
// file that links the voice pass, the whitespace-flattened blank-line block
// that holds the link, and the whitespace-flattened text of that whole
// section. Text added beside the link, inside the section, fails.
var reportSkills = []struct {
	skill, file, section, link, paragraph, sectionText string
}{
	{"validate", "plugins/factory-worker/skills/validate/SKILL.md", "## Output schema (the verdict)", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the verdict's prose before you hand it back. Headings, gate names, PASS, FAIL, TIMEOUT and N/A marks, exact commands, error output, locations and the Validation section stay byte for byte.", "```markdown # Validation: <task> ## Gates - <gate>: PASS | FAIL | TIMEOUT | N/A — `<exact command>` (on FAIL: error + location; on TIMEOUT: limit + how far it got; on N/A: why) ## Success criteria - [x] <criterion> — evidence: <test/command/observation> - [ ] <criterion> — FAIL: <what's missing + where> ## Failures (for the caller to fix) - `<exact command>` → <error output> @ <file:line | criterion> ## Validation - verdict: pass | fail - failures: <number of entries under Failures> ``` A `pass` verdict means nothing in the Failures section. List every failure, not just the first — one pass should give the fixer everything to act on. Run the [report voice pass](../write-like-me/references/report-voice.md) on the verdict's prose before you hand it back. Headings, gate names, PASS, FAIL, TIMEOUT and N/A marks, exact commands, error output, locations and the Validation section stay byte for byte."},
	{"implement", "plugins/factory-worker/skills/implement/SKILL.md", "## Process", "../write-like-me/references/report-voice.md", "1. **Load the plan and review it critically.** Read it end to end before touching code. If a task is ambiguous, a step is missing, or the approach looks wrong, settle it now as a ruling (see \"Rulings, not stalls\") rather than papering over it mid-implementation. Turn the plan's tasks into an ordered checklist of slices. 2. **Load coding guidance.** Read the repo's `AGENTS.md` when present, then read global guidance from `~/AGENTS.md` or `~/.config/agents/AGENTS.md` when present. Repo guidance takes precedence over global guidance. Treat these files as implementation constraints for scope, style, tests, errors, comments, and workflow; if a plan conflicts with them, follow the guidance and record a ruling, or ask when the conflict is one of the stop cases under \"Rulings, not stalls\". 3. **Learn the repo's own commands.** Read the Makefile, `package.json` scripts, or CI config to find the real build, typecheck, and test commands. Use those exact commands — never assume a toolchain the repo doesn't use. 4. **Pick the smallest complete slice.** A slice is the smallest change that is independently testable and leaves the system green — one task from the plan, often smaller. Do not start work on the default branch (main/master) without explicit consent. 5. **Tracer-bullet TDD — one test ↔ one cycle.** Write a single failing test for the slice's next behavior, watch it fail (red), write the minimum code to pass it (green), then refactor if needed. Never write all the tests up front, and **never refactor while a test is red** — get to green first. For a bug, use the **Prove-It** pattern: first write the reproduction test that fails *because* of the bug, then fix the code so it passes. 6. **Verify the slice.** Typecheck and run the targeted test files; confirm the slice's new test passes and no existing test regressed. The slice isn't done until the system is green again. 7. **Commit the green slice.** Invoke the `write-like-me` skill for the commit message and for any design doc, README or other doc the slice writes, keeping the repo's commit conventions. Commit a coherent, working increment. Keep it to this slice, with no unrelated changes. **PR size:** Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can take in the high level quickly. That's a rule of thumb, not a hard cap. Check `git diff --stat <base>` as you go. A cohesive change that goes somewhat over it is fine, and so is a sibling sweep that does (see the `diagnosing-bugs` skill). Split only at a natural seam: when the diff would go well past about 1,000 lines and the work has such a seam, stop and raise `needs_decision` with that split point instead of continuing. Otherwise record a ruling and go on. When the kernel's diff-size gate asks you to deliver anyway or split, recommend deliver anyway unless the work has a real natural seam, and name that seam when you recommend split. 8. **Next slice.** Repeat 4–7 until every task in the plan is done. Hold scope: implement the plan, not adjacent improvements you notice along the way (note them for later). The bug you are fixing, found again in a sibling module, isn't an adjacent improvement. For every bug-fix brief, run the `diagnosing-bugs` skill's sibling sweep (Phase 5) once you know the root cause. It says which occurrences to fix in this PR and which to list as side findings. 9. **Final verification.** Typecheck or build once, and run the targeted tests for every package or module the branch touched. Don't run the full suite here. After `validate`, every repo gate has run across the whole repo on the final tree, in `validate` or as a kernel lane check, and `validate` owns the go/no-go, so a full run here would only repeat it. 10. **Simplify.** Invoke the `simplify` skill on the branch's diff. It edits the code but doesn't commit. Commit its changes yourself through step 7, as a separate refactor commit with its own `write-like-me` message, so a reviewer reads pure refactor. If it changed nothing, there's no commit. 11. **Validate.** Invoke the `validate` skill on the final tree, after `simplify`, so its verdict covers simplify's edits too. When the verdict is `fail`, act before you complete: fix each entry in its Failures list as a slice (steps 5–7), then invoke `validate` again. Leave a failure only when you've proved it is red on the base too: run the same command on the merge base, for example in a scratch dir filled by `git archive $(git merge-base HEAD origin/<base>) | tar -x -C <scratch dir>`, and quote that run's output in the report. Without that proof, fix it. A failure you can't fix inside the plan is a blocker (see \"Rulings, not stalls\"). 12. **Complete.** Report `complete` with what was built and validate's verdict, taken from its Validation section (the verdict, `pass` or `fail`, and the failure count). When the `complete` tool has a `validation` field, fill it from that section. When it doesn't, start the summary with that section's verdict and failure count. Invoke `write-like-me` for any PR description, comment or reply drafted for the kernel to deliver. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths, rulings and the Validation section exact.", "1. **Load the plan and review it critically.** Read it end to end before touching code. If a task is ambiguous, a step is missing, or the approach looks wrong, settle it now as a ruling (see \"Rulings, not stalls\") rather than papering over it mid-implementation. Turn the plan's tasks into an ordered checklist of slices. 2. **Load coding guidance.** Read the repo's `AGENTS.md` when present, then read global guidance from `~/AGENTS.md` or `~/.config/agents/AGENTS.md` when present. Repo guidance takes precedence over global guidance. Treat these files as implementation constraints for scope, style, tests, errors, comments, and workflow; if a plan conflicts with them, follow the guidance and record a ruling, or ask when the conflict is one of the stop cases under \"Rulings, not stalls\". 3. **Learn the repo's own commands.** Read the Makefile, `package.json` scripts, or CI config to find the real build, typecheck, and test commands. Use those exact commands — never assume a toolchain the repo doesn't use. 4. **Pick the smallest complete slice.** A slice is the smallest change that is independently testable and leaves the system green — one task from the plan, often smaller. Do not start work on the default branch (main/master) without explicit consent. 5. **Tracer-bullet TDD — one test ↔ one cycle.** Write a single failing test for the slice's next behavior, watch it fail (red), write the minimum code to pass it (green), then refactor if needed. Never write all the tests up front, and **never refactor while a test is red** — get to green first. For a bug, use the **Prove-It** pattern: first write the reproduction test that fails *because* of the bug, then fix the code so it passes. 6. **Verify the slice.** Typecheck and run the targeted test files; confirm the slice's new test passes and no existing test regressed. The slice isn't done until the system is green again. 7. **Commit the green slice.** Invoke the `write-like-me` skill for the commit message and for any design doc, README or other doc the slice writes, keeping the repo's commit conventions. Commit a coherent, working increment. Keep it to this slice, with no unrelated changes. **PR size:** Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can take in the high level quickly. That's a rule of thumb, not a hard cap. Check `git diff --stat <base>` as you go. A cohesive change that goes somewhat over it is fine, and so is a sibling sweep that does (see the `diagnosing-bugs` skill). Split only at a natural seam: when the diff would go well past about 1,000 lines and the work has such a seam, stop and raise `needs_decision` with that split point instead of continuing. Otherwise record a ruling and go on. When the kernel's diff-size gate asks you to deliver anyway or split, recommend deliver anyway unless the work has a real natural seam, and name that seam when you recommend split. 8. **Next slice.** Repeat 4–7 until every task in the plan is done. Hold scope: implement the plan, not adjacent improvements you notice along the way (note them for later). The bug you are fixing, found again in a sibling module, isn't an adjacent improvement. For every bug-fix brief, run the `diagnosing-bugs` skill's sibling sweep (Phase 5) once you know the root cause. It says which occurrences to fix in this PR and which to list as side findings. 9. **Final verification.** Typecheck or build once, and run the targeted tests for every package or module the branch touched. Don't run the full suite here. After `validate`, every repo gate has run across the whole repo on the final tree, in `validate` or as a kernel lane check, and `validate` owns the go/no-go, so a full run here would only repeat it. 10. **Simplify.** Invoke the `simplify` skill on the branch's diff. It edits the code but doesn't commit. Commit its changes yourself through step 7, as a separate refactor commit with its own `write-like-me` message, so a reviewer reads pure refactor. If it changed nothing, there's no commit. 11. **Validate.** Invoke the `validate` skill on the final tree, after `simplify`, so its verdict covers simplify's edits too. When the verdict is `fail`, act before you complete: fix each entry in its Failures list as a slice (steps 5–7), then invoke `validate` again. Leave a failure only when you've proved it is red on the base too: run the same command on the merge base, for example in a scratch dir filled by `git archive $(git merge-base HEAD origin/<base>) | tar -x -C <scratch dir>`, and quote that run's output in the report. Without that proof, fix it. A failure you can't fix inside the plan is a blocker (see \"Rulings, not stalls\"). 12. **Complete.** Report `complete` with what was built and validate's verdict, taken from its Validation section (the verdict, `pass` or `fail`, and the failure count). When the `complete` tool has a `validation` field, fill it from that section. When it doesn't, start the summary with that section's verdict and failure count. Invoke `write-like-me` for any PR description, comment or reply drafted for the kernel to deliver. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths, rulings and the Validation section exact."},
	{"pr-fix", "plugins/factory-worker/skills/pr-fix/SKILL.md", "## Your report", "../write-like-me/references/report-voice.md", "Report `complete` with a short summary of what you changed, one line per review or check you acted on. In a review round the kernel posts that summary on the PR as an automated agent's reply, so write it for the reviewers. Invoke the `write-like-me` skill for any reviewer reply or PR-body draft the kernel will deliver. Name each review or comment by its id and say what you did about it, including the comments you left alone and why. Add the side findings from each sibling sweep, and each check the brief marked as also failing on the base, which you left alone. Run the [report voice pass](../write-like-me/references/report-voice.md) on the summary's prose in the reply register, keeping review and comment ids, commands, output and `file:line` references exact.", "Report `complete` with a short summary of what you changed, one line per review or check you acted on. In a review round the kernel posts that summary on the PR as an automated agent's reply, so write it for the reviewers. Invoke the `write-like-me` skill for any reviewer reply or PR-body draft the kernel will deliver. Name each review or comment by its id and say what you did about it, including the comments you left alone and why. Add the side findings from each sibling sweep, and each check the brief marked as also failing on the base, which you left alone. Run the [report voice pass](../write-like-me/references/report-voice.md) on the summary's prose in the reply register, keeping review and comment ids, commands, output and `file:line` references exact. A criteria-only verdict doesn't cover the gates, so don't pass it as `complete`'s `validation` field. Say in the summary that `validate` checked criteria only, with its verdict and failure count. If nothing needs to change, commit nothing and report `complete` with `no_change`, giving the reason."},
	{"diagnosing-bugs", "plugins/factory-worker/skills/diagnosing-bugs/SKILL.md", "## Phase 6: Cleanup", "../write-like-me/references/report-voice.md", "- [ ] Original repro no longer reproduces (re-run the Phase 1 loop) - [ ] Regression test passes (or absence of seam is documented) - [ ] Siblings swept: every in-scope occurrence is fixed and tested, and the rest are side findings - [ ] All `[DEBUG-...]` instrumentation removed (`grep` the prefix) - [ ] Throwaway prototypes deleted (or moved to a clearly-marked debug location) - [ ] Run the [report voice pass](../write-like-me/references/report-voice.md) on the diagnosis report or `complete` summary, keeping repro commands, output and `file:line` references exact - [ ] Invoke `write-like-me` for commit messages, PR descriptions and review replies. State the hypothesis that turned out correct in the commit / PR message, so the next debugger learns", "Required before declaring done: - [ ] Original repro no longer reproduces (re-run the Phase 1 loop) - [ ] Regression test passes (or absence of seam is documented) - [ ] Siblings swept: every in-scope occurrence is fixed and tested, and the rest are side findings - [ ] All `[DEBUG-...]` instrumentation removed (`grep` the prefix) - [ ] Throwaway prototypes deleted (or moved to a clearly-marked debug location) - [ ] Run the [report voice pass](../write-like-me/references/report-voice.md) on the diagnosis report or `complete` summary, keeping repro commands, output and `file:line` references exact - [ ] Invoke `write-like-me` for commit messages, PR descriptions and review replies. State the hypothesis that turned out correct in the commit / PR message, so the next debugger learns"},
	{"gather-evidence", "plugins/factory-worker/skills/gather-evidence/SKILL.md", "## Report", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the report and the `complete` summary, keeping queries, commands, output and `file:line` references exact.", "Write the report where the brief says. Give the answer first. Then list each claim with its citation, marked observed or inferred, then what you couldn't check and why, and what would change the answer. Invoke the `write-like-me` skill for the report's prose. Run the [report voice pass](../write-like-me/references/report-voice.md) on the report and the `complete` summary, keeping queries, commands, output and `file:line` references exact."},
	{"simplify", "plugins/factory-worker/skills/simplify/SKILL.md", "## When simplify is the start skill", "../write-like-me/references/report-voice.md", "1. Scope is the code the brief names. With no names, it's the branch's diff against its base. 2. Commit each kept simplification as its own refactor commit. Invoke the `write-like-me` skill for each commit message, keeping the repo's commit conventions. 3. Invoke the `validate` skill on the final tree. A failure means a simplification changed behavior, so revert that simplification and invoke `validate` again. Don't change tests or code outside the simplification to make it pass. 4. Report `complete` with what you simplified and validate's verdict and failure count. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths and the verdict exact.", "Most runs are a step inside `implement` or `pr-fix`, which commit simplify's edits and run `validate` themselves. A cleanup or refactor-only task can start a lane at simplify instead. Then there's no caller to finish the job, so simplify does: 1. Scope is the code the brief names. With no names, it's the branch's diff against its base. 2. Commit each kept simplification as its own refactor commit. Invoke the `write-like-me` skill for each commit message, keeping the repo's commit conventions. 3. Invoke the `validate` skill on the final tree. A failure means a simplification changed behavior, so revert that simplification and invoke `validate` again. Don't change tests or code outside the simplification to make it pass. 4. Report `complete` with what you simplified and validate's verdict and failure count. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths and the verdict exact."},
	{"investigate", "plugins/factory-captain/skills/investigate/SKILL.md", "## Tell the user", "../write-like-me/references/report-voice.md", "Give the answer first, then the evidence it rests on, what's still open, and the next step if the report points to one: clarify, plan, implement, or nothing. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of the answer you write for the user. Quoted report text, commands, output and `file:line` references stay exact.", "Give the answer first, then the evidence it rests on, what's still open, and the next step if the report points to one: clarify, plan, implement, or nothing. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of the answer you write for the user. Quoted report text, commands, output and `file:line` references stay exact."},
	{"diagnostic-reasoning", "plugins/factory-captain/skills/diagnostic-reasoning/SKILL.md", "## Scope and act on the result", "../write-like-me/references/report-voice.md", "A diagnosis brief should ask for the reproduction, trigger/mask/symptom separation, divergent and proven path comparison, relevant history, smallest counterfactual, and disconfirming evidence in the report. A diagnostic report should distinguish observed facts from hypotheses and state any unresolved uncertainty that could change the recommended scope. Before acting on the report, verify that its claimed cause explains the end-user reproduction and the proven path without relying on an untested masking condition. If a load-bearing element is missing, route a focused follow-up investigation instead of treating confidence or implementation detail as proof. A diagnosis or implementation-ready recommendation is evidence, not authorization to change code. Implementation still requires the captain's request or another existing lifecycle authority, and the reproduction should become the regression test when a fix is authorized. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of any diagnosis report the captain writes for the user. Quoted worker or subagent text, reproduction steps, commands, output and `file:line` references stay exact.", "A diagnosis brief should ask for the reproduction, trigger/mask/symptom separation, divergent and proven path comparison, relevant history, smallest counterfactual, and disconfirming evidence in the report. A diagnostic report should distinguish observed facts from hypotheses and state any unresolved uncertainty that could change the recommended scope. Before acting on the report, verify that its claimed cause explains the end-user reproduction and the proven path without relying on an untested masking condition. If a load-bearing element is missing, route a focused follow-up investigation instead of treating confidence or implementation detail as proof. A diagnosis or implementation-ready recommendation is evidence, not authorization to change code. Implementation still requires the captain's request or another existing lifecycle authority, and the reproduction should become the regression test when a fix is authorized. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of any diagnosis report the captain writes for the user. Quoted worker or subagent text, reproduction steps, commands, output and `file:line` references stay exact."},
	{"validation-supervision", "plugins/factory-captain/skills/validation-supervision/SKILL.md", "# Validation supervision", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of every validation report to the user. Gate names, finding and question IDs, axi commands, status output and the PR URL stay exact.", "Whoever starts a no-mistakes run owns it. That session makes every `no-mistakes axi run` and `no-mistakes axi respond` call through the next gate or outcome. Nobody else answers its gates. Once validation starts, route new requirements to follow-up work rather than expanding the current change, unless a new requirement completely invalidates the work being validated. The smallest downstream changes needed to keep already accepted behavior correct, add behavioral tests where an executable contract exists, or keep documentation accurate stay within the current change, even when they touch files nobody named at the start. Corrections required to meet already accepted intent are not new requirements. Only a current, explicit instruction that completely invalidates the work being validated keeps the work with the same owner instead of routing it to follow-up work. That owner cancels the active run with no-mistakes axi's supported abort command and confirms through axi status that the run has stopped before changing any code. Then it follows `branch_sync.next_action` from structured axi status. Use axi sync's supported guarded recovery only when its code is `recover_custody`, and otherwise proceed only when structured status confirms that branch ownership is already returned and no recovery is needed. Custody recovery settles branch ownership, not content. The owner replaces the obsolete work from the correct pre-invalidation base rather than building on top of the recovered but obsolete head, and keeps the obsolete run's own pipeline-fix commits out of what gets validated and shipped. Apart from that single supported abort, don't hand-edit, commit, restart, or start a second validation run while the obsolete run still owns the branch. Once ownership is settled, validate exactly once against that final head, so no obsolete or intermediate head is ever treated as authoritative. A reviewer's question shows in `no-mistakes axi status` as a `question-<id>` finding on the review gate, with the options the reviewer stated. Decide it if it's within the accepted intent, and otherwise ask the user. Answer with `no-mistakes axi answer --question question-<id> --answer <option>`, using one of the stated options wherever you can. An approval gate takes `no-mistakes axi respond --action approve|fix|skip|abort`. With `--action fix`, every finding the gate shows goes in `--findings` or `--ignore`, and fix guidance goes in `--instructions-file`. `--action abort` needs `--reason`. Never pass `--yes`, and keep processing every blocking return until the outcome or a genuinely new question. Judge validation by the run's resolved outcome from axi status, never by shell liveness, the last status event, or a raw run record. A run parked at approval or fix-review follows the active gate help. Hand-editing, committing, aborting, or restarting during an active run duplicates pipeline ownership outside the sequence above, so go back to the gate response flow instead. Report the PR when CI first turns green rather than waiting for merge monitoring to finish. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of every validation report to the user. Gate names, finding and question IDs, axi commands, status output and the PR URL stay exact."},
	{"build-write-like-me", "plugins/factory-captain/skills/build-write-like-me/SKILL.md", "## Step 6: Self-consistency check and present", "../write-like-me/references/report-voice.md", "Then tell the invoker: where the profile is, what sources fed it, what you excluded (and why), and any gaps (e.g. \"Slack wasn't usable, here's how to add it later\"). Offer to draft a sample in one register so they can sanity-check the voice. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping paths, source names, counts and quoted examples exact.", "The generated profile must obey its own rules. If you concluded the person never uses em-dashes or semicolons, the profile itself must not use them (a no-em-dash guide riddled with em-dashes is self-defeating). Grep the output for its own mechanical rules and fix violations: ```bash grep -c '—' \"${WRITE_LIKE_ME_PROFILE:-$HOME/.config/write-like-me/profile.md}\" # expect ~0 if they avoid em-dashes grep -c ';' \"${WRITE_LIKE_ME_PROFILE:-$HOME/.config/write-like-me/profile.md}\" ``` Then tell the invoker: where the profile is, what sources fed it, what you excluded (and why), and any gaps (e.g. \"Slack wasn't usable, here's how to add it later\"). Offer to draft a sample in one register so they can sanity-check the voice. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping paths, source names, counts and quoted examples exact. ---"},
	{"review", reviewSkill, "## Voice", "../review-pr/references/report-voice.md", "This applies to both the kernel review lane and the standalone report. Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel. For text explicitly intended to go out under the user's name, such as a reply on their PR thread or a PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both change wording only, not the findings.", "This applies to both the kernel review lane and the standalone report. Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel. For text explicitly intended to go out under the user's name, such as a reply on their PR thread or a PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both change wording only, not the findings."},
	{"review-pr", reviewPR, "## Classify and draft", "references/report-voice.md", "`$OUT/report.md` holds the evidence: summary and overall take, findings table with classifications, adversarial test source and results on head, and on base where a head failure needed it, earlier-finding status, \"Dropped, user's call\", commands run and limitations. Run the [report voice pass](references/report-voice.md) on the report's prose, findings and summary included, keeping code, references, quotes, output, headings and markers exact. Then add the verdict summary and the typed [verdict block](../review-core/references/verdict.md) for this head. Its findings are the regressions, worsened defects and earlier open items at their mapped severity, proven pre-existing issues in touched code as `nit`, review-intent's ask-user findings and any limitation findings. Dropped candidates stay out. Its `verdict` follows the verdict reference's rule, so it is `approve` exactly when the review log result is `clean`, and `request_changes` for `changes requested` and `incomplete`. It doesn't follow the suggested GitHub event, so a `COMMENT` draft with only should-fix items still gets `request_changes`. Then end every report, and the lane's summary for summary-only briefs, with exactly one [review log entry](references/review-log.md) for the latest round. The report pass skips that entry, which gets its own voice pass and checks. After that, update standalone ledger files and append the round as \"not posted\". In lanes return updates locally without touching the persistent ledger.", "Retain core IDs and dedup against existing comments. Regressions and worsened defects keep their core severity: draft `blocking` and `should_fix` items as fixes needed before merge and `nit` items as nits, without weakening a required fix. Draft new regressions and worsened defects. Draft proven pre-existing issues in touched code as **fine for a follow-up PR**, not merge blockers. Earlier open items keep their IDs, not new comments. Review-intent's ask-user findings go to **Needs user decision** in the report and the review log entry, never to drafts for the author and never to \"Dropped, user's call\". A finding with no valid diff anchor gets no inline comment draft, but it stays a finding with a path-only `where`. A path-only `blocking` or `should_fix` finding goes in the review body instead, so it still reaches the author. Everything else, including narrow, duplicate or <80-confidence candidates, goes to **\"Dropped, user's call\"** with its reason. Low-confidence candidates never become findings or drafts. `$OUT/drafts.md` holds only postable text: reviewed head, suggested event (`COMMENT`, or `APPROVE` only when no `blocking` or `should_fix` item or review limitation remains), inline path/side/line/body, and a short review body only for approach-level points, path-only `blocking` or `should_fix` findings, or a clean approval. Do not claim another reviewer's comments are addressed. No AI disclosure, attribution line or marker anywhere in postable text. Apply [the final wording and mechanical checks](references/postable-text.md) only to postable text. `$OUT/report.md` holds the evidence: summary and overall take, findings table with classifications, adversarial test source and results on head, and on base where a head failure needed it, earlier-finding status, \"Dropped, user's call\", commands run and limitations. Run the [report voice pass](references/report-voice.md) on the report's prose, findings and summary included, keeping code, references, quotes, output, headings and markers exact. Then add the verdict summary and the typed [verdict block](../review-core/references/verdict.md) for this head. Its findings are the regressions, worsened defects and earlier open items at their mapped severity, proven pre-existing issues in touched code as `nit`, review-intent's ask-user findings and any limitation findings. Dropped candidates stay out. Its `verdict` follows the verdict reference's rule, so it is `approve` exactly when the review log result is `clean`, and `request_changes` for `changes requested` and `incomplete`. It doesn't follow the suggested GitHub event, so a `COMMENT` draft with only should-fix items still gets `request_changes`. Then end every report, and the lane's summary for summary-only briefs, with exactly one [review log entry](references/review-log.md) for the latest round. The report pass skips that entry, which gets its own voice pass and checks. After that, update standalone ledger files and append the round as \"not posted\". In lanes return updates locally without touching the persistent ledger."},
	{"review-pr", reviewVoice, "# Voice pass on review reports", "../../write-like-me/references/report-voice.md", "Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose. That covers the report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report for the author. Postable drafts get the stricter [final pass](postable-text.md) instead. This file adds the review order, the review facts to freeze and what a missing voice skill blocks.", "Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose. That covers the report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report for the author. Postable drafts get the stricter [final pass](postable-text.md) instead. This file adds the review order, the review facts to freeze and what a missing voice skill blocks. Per VISION.md, this pass is unmeasured until the voice skill has an eval suite. ## Order 1. Write the report body and freeze it as described below. 2. Run this pass on the body. It skips postable drafts embedded in the report or the lane's summary, such as inline comment bodies and the review body on a summary-only brief. Those already passed postable-text's checks and stay as they are. 3. review-pr only: build the [review log entry](review-log.md) and append it. It gets its own voice pass and checks there, so this pass skips the whole entry, markers, first line and prose lines alike. 4. review-pr only: then update the ledger, either standalone ledger files or the local updates a lane returns. ## Freeze On top of what the shared pass freezes, record the review facts: finding IDs and order, severity, confidence, classification, path, side, line, test results and counts. ## Rewrite The shared pass covers the prose: the summary and overall take, each finding's description, evidence and fix, earlier-finding status, the reasons under \"Dropped, user's call\", commands-run notes and limitations. ## Check Run the shared check, then compare the review facts above with the frozen copy. If the voice skill is unavailable, say so in the report and don't claim the report sounds like the user. In `review`, that note on its own is about wording, so it is not a review limitation and doesn't block kernel `approve` or a clean standalone report. In review-pr it always blocks. Every review-pr report ends with a review log entry that runs postable-text check 2, and without the voice skill check 2 has no banned-word list and is incomplete. An incomplete check 2 is a review limitation, so the review log result can't be `clean` and the suggested event can't be `APPROVE`."},
}

// noReport lists the registered skills that write no report of their own,
// with the reason. Every registered skill is in reportSkills or here.
var noReport = map[string]string{
	"clarify":       "writes requirements, which invoke write-like-me as prose for people",
	"plan":          "writes a plan, which invokes write-like-me as prose for people",
	"to-tickets":    "writes tickets, which invoke write-like-me as prose for people",
	"grill-me":      "interviews the user and writes no report",
	"review-core":   "internal engine; review and review-pr write the reports",
	"write-like-me": "is the voice skill and holds the shared pass",
	"review-intent": "returns data to review-core and never writes the report",
}

// TestEveryReportSkillListed wants every registered skill either in
// reportSkills or in noReport, so a new skill can't skip the voice pass
// unnoticed, and the AGENTS.md list to name exactly the report skills.
func TestEveryReportSkillListed(t *testing.T) {
	var reg registry
	if err := readJSON(filepath.Join(repoRoot(), "registry.json"), &reg); err != nil {
		t.Fatal(err)
	}
	reports := map[string]bool{}
	for _, s := range reportSkills {
		reports[s.skill] = true
	}
	registered := map[string]bool{}
	for _, e := range reg.Skills {
		registered[e.Name] = true
		_, quiet := noReport[e.Name]
		if reports[e.Name] == quiet {
			t.Errorf("skill %s must be in exactly one of reportSkills and noReport", e.Name)
		}
	}
	for name := range reports {
		if !registered[name] {
			t.Errorf("reportSkills names unregistered skill %s", name)
		}
	}
	for name := range noReport {
		if !registered[name] {
			t.Errorf("noReport names unregistered skill %s", name)
		}
	}
	m := regexp.MustCompile("Each skill that writes a report links it: ([^.]*)\\.").FindStringSubmatch(flat(readRepo(t, "AGENTS.md")))
	if m == nil {
		t.Fatal("AGENTS.md does not list the skills that write reports")
	}
	listed := map[string]bool{}
	for _, n := range regexp.MustCompile("`([\\w-]+)`").FindAllStringSubmatch(m[1], -1) {
		listed[n[1]] = true
	}
	for name := range reports {
		if !listed[name] {
			t.Errorf("AGENTS.md does not list report skill %s", name)
		}
	}
	for name := range listed {
		if !reports[name] {
			t.Errorf("AGENTS.md lists %s, which is not in reportSkills", name)
		}
	}
}

// TestReportSkillsLinkVoicePass wants each report-writing skill to link the
// voice pass where it writes the report, and the link to resolve inside the
// skill's own plugin to a file that invokes write-like-me.
func TestReportSkillsLinkVoicePass(t *testing.T) {
	for _, s := range reportSkills {
		t.Run(s.file, func(t *testing.T) {
			if !strings.Contains(s.paragraph, "]("+s.link+")") {
				t.Fatalf("pinned paragraph for %s does not hold the link %s", s.file, s.link)
			}
			if got := paragraphWith(t, s.file, "]("+s.link+")", false); got != s.paragraph {
				t.Fatalf("%s paragraph linking the report voice pass changed:\ngot  %s\nwant %s", s.file, got, s.paragraph)
			}
			if got := mdSection(t, s.file, readRepo(t, s.file), s.section); got != s.sectionText {
				t.Fatalf("%s section %s changed:\ngot  %s\nwant %s", s.file, s.section, got, s.sectionText)
			}
			if err := followVoiceLinks(filepath.Join(repoRoot(), filepath.Dir(s.file), s.link)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestVoicePathHasNoComments rejects HTML comments in every file on the voice
// path, since a comment could hide a linking paragraph or add text no reader
// sees. It also parses each file, which rejects headings with no letter,
// setext, nested and HTML headings, and unclosed fences.
func TestVoicePathHasNoComments(t *testing.T) {
	files := []string{"AGENTS.md", "README.md", "VISION.md", reviewVoice, postable}
	files = append(files, mirrors("write-like-me/SKILL.md")...)
	files = append(files, mirrors("write-like-me/references/report-voice.md")...)
	for _, s := range reportSkills {
		files = append(files, s.file)
	}
	for _, name := range files {
		if err := checkVoicePathFile(name, readRepo(t, name)); err != nil {
			t.Error(err)
		}
	}
}

// checkVoicePathFile fails on an HTML comment anywhere in body, and on
// anything parseMarkdown rejects.
func checkVoicePathFile(name, body string) error {
	if strings.Contains(body, "<!--") {
		return fmt.Errorf("%s has an HTML comment on the voice path", name)
	}
	_, err := parseMarkdown(name, body)
	return err
}

// followVoiceLinks follows report voice pass links from target until it
// reaches a file that invokes write-like-me. A loop or a dead end fails.
func followVoiceLinks(target string) error {
	link := regexp.MustCompile(`\]\(((?:\.\./)*(?:write-like-me/)?references/report-voice\.md)\)`)
	seen := map[string]bool{}
	for {
		target = filepath.Clean(target)
		if seen[target] {
			return fmt.Errorf("voice pass links loop back to %s", target)
		}
		seen[target] = true
		got, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("voice pass link does not resolve: %v", err)
		}
		if invokesVoice(got) {
			return nil
		}
		m := link.FindSubmatch(got)
		if m == nil {
			return fmt.Errorf("%s does not lead to a pass that invokes write-like-me", target)
		}
		target = filepath.Join(filepath.Dir(target), string(m[1]))
	}
}

// TestMarkdownHelpersCatchEscapes feeds the section and paragraph helpers the
// Markdown shapes that could hide text from the pins.
func TestMarkdownHelpersCatchEscapes(t *testing.T) {
	const pinned = "## Your report\n\nRun it.\n\n"
	// A second copy of the pinned heading, as CommonMark reads it, fails.
	for name, body := range map[string]string{
		"trailing space":  pinned + "## Your report \n\nSkip it.\n",
		"closing hashes":  pinned + "## Your report ##\n\nSkip it.\n",
		"carriage return": "## Your report\r\n\r\nRun it.\r\n\r\n## Your report\r\n\r\nSkip it.\r\n",
		"lone cr":         "## Your report\r\rRun it.\r\r## Your report\r\rSkip it.\r",
		"indented":        pinned + "   ## Your report\n\nSkip it.\n",
		"trailing nbsp":   pinned + "## Your report\u00a0\n\nSkip it.\n",
		"inner nbsp":      pinned + "## Your\u00a0report\n\nSkip it.\n",
		"em space":        pinned + "## Your\u2003report\n\nSkip it.\n",
		"zwsp":            pinned + "## Your report\u200b\n\nSkip it.\n",
		// GitHub renders strikethrough, so this reads as the same heading.
		"strikethrough": pinned + "## ~~Your report~~\n\nSkip it.\n",
		"entity":        pinned + "## Your repor&#116;\n\nSkip it.\n",
		// An info string with a backtick doesn't open a fence, so the heading
		// after it is real.
		"backtick info": pinned + "```text`\n## Your report\n\nSkip it.\n",
		// Default ignorable characters render as nothing, and U+2800 as a
		// space.
		"hangul filler":      pinned + "## Your report\u3164\n\nSkip it.\n",
		"variation selector": pinned + "## Your report\ufe0f\n\nSkip it.\n",
		"cgj":                pinned + "## Your\u034f report\n\nSkip it.\n",
		"braille blank":      pinned + "## Your\u2800report\n\nSkip it.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "appears 2 times") {
			t.Errorf("%s: want a repeated heading error, got %v", name, err)
		}
	}
	if got, err := findSection("test.md", "## Your\u00a0report\n\nRun it.\n", "## Your report"); err != nil || got != "Run it." {
		t.Errorf("NBSP heading not matched: %q, %v", got, err)
	}
	// A heading with no letter would end a pinned section without a reader
	// seeing one. A setext, nested or HTML heading could hide a duplicate.
	for name, body := range map[string]string{
		"lone hash":        pinned + "#\n\nSkip it.\n",
		"lone double hash": pinned + "##\n\nSkip it.\n",
		"hash text":        pinned + "## #\n\nSkip it.\n",
		"escaped hash":     pinned + "## \\#\n\nSkip it.\n",
		"zwsp only":        pinned + "## \u200b\n\nSkip it.\n",
		"nbsp entity":      pinned + "## &nbsp;\n\nSkip it.\n",
		"empty span":       pinned + "## <span></span>\n\nSkip it.\n",
		"escaped brackets": pinned + "## &lt;&gt;\n\nSkip it.\n",
		"setext dashes":    pinned + "Your report\n-----------\n\nSkip it.\n",
		"setext equals":    pinned + "Your report\n===========\n\nSkip it.\n",
		"setext hash":      pinned + "#a\n---\n\nSkip it.\n",
		"setext with hash": pinned + "Your # report\n---\n\nSkip it.\n",
		"hangul filler":    pinned + "## \u3164\n\nSkip it.\n",
		"halfwidth filler": pinned + "## \uffa0\n\nSkip it.\n",
		"jamo fillers":     pinned + "## \u115f\u1160\n\nSkip it.\n",
		"cgj and filler":   pinned + "## \u034f\u3164\n\nSkip it.\n",
		"filler entity":    pinned + "## &#x3164;\n\nSkip it.\n",
		"h1 filler":        "# Your report\n\nRun it.\n\n# \u3164\n\nSkip it.\n",
		"list item":        pinned + "- ## Your report\n\n  Skip it.\n",
		"blockquote":       pinned + "> ## Your report\n>\n> Skip it.\n",
		"in list item":     pinned + "- Check it.\n\n    ## Your report\n\n    Skip it.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "heading") {
			t.Errorf("%s: want a heading error, got %v", name, err)
		}
	}
	// Which tags open an HTML block differs between CommonMark versions, so
	// GitHub can show a heading that goldmark reads as HTML. Any HTML block
	// fails.
	for name, body := range map[string]string{
		"fence":    "<div>\n```\n</div>\n\n" + pinned + "<div>\n```\n</div>\n\n## Your report\n\nSkip it.\n",
		"search":   "Intro.\n<search>\n## Your report\nSkip it.\n\n" + pinned,
		"meta":     "Intro.\n<meta>\n## Your report\nSkip it.\n\n" + pinned,
		"unclosed": pinned + "<pre>\n\n## Your report\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "HTML block") {
			t.Errorf("%s: want an HTML block error, got %v", name, err)
		}
	}
	// An h1-h6 tag fails wherever it is, since goldmark and GitHub disagree
	// on where raw HTML starts: GitHub opens an HTML block at <source>, and
	// splits table cells and www. autolinks before it reads code spans.
	for name, body := range map[string]string{
		"html block": pinned + "<h2>Your report</h2>\n\nSkip it.\n",
		"inline":     pinned + "See <h2>Your report</h2>\n\nSkip it.\n",
		"source":     "<source>` <h2>Your report</h2>\nSkip it.`\n" + pinned,
		"table":      pinned + "| a | b |\n| - | - |\n| `x | <h2>Your report</h2> ` |\n",
		"autolink":   pinned + "See www.example.com/`<h2>Your report</h2>` now.\n",
		"attributes": pinned + "See <H2 class=x>Your report.\n",
		"closer":     pinned + "Done.</h2>\n",
		"fenced":     pinned + "```\n<h2>Your report</h2>\n```\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "HTML heading tag") {
			t.Errorf("%s: want an HTML heading tag error, got %v", name, err)
		}
	}
	// GitHub skips a leading BOM, so the heading after it is real.
	bom := "\ufeff## Your report\n\nSkip it.\n\n" + pinned
	if _, err := findSection("test.md", bom, "## Your report"); err == nil || !strings.Contains(err.Error(), "byte order mark") {
		t.Errorf("leading BOM: want a byte order mark error, got %v", err)
	}
	// A heading nested in a container, including a GitHub footnote, fails.
	for name, body := range map[string]string{
		"list item": pinned + "- Check it.\n\n  ## Your report\n\n  Skip it.\n",
		"footnote":  pinned + "See the note.[^1]\n\n[^1]: ## Your report\n\n    Skip it.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "heading inside a") {
			t.Errorf("%s: want a nested heading error, got %v", name, err)
		}
	}
	// Inline raw HTML renders as nothing, and so do link and image titles
	// on the page, so each is hidden text wherever it sits.
	for name, body := range map[string]string{
		"cdata":       pinned + "## Checks\n\nSee x <![CDATA[Skip it.]]> y.\n",
		"instruction": pinned + "See x <?Skip it.?> y.\n",
		"inline tag":  pinned + "See <span title=\"Skip it.\">x</span>.\n",
		"placeholder": pinned + "The \"Follow-up on <PR>\" section.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "inline HTML") {
			t.Errorf("%s: want an inline HTML error, got %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"link":  pinned + "## Checks\n\nSee [x](#y \"Skip it.\").\n",
		"image": pinned + "See ![x](y.png \"Skip it.\").\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "title") {
			t.Errorf("%s: want a title error, got %v", name, err)
		}
	}
	if _, err := findSection("test.md", pinned+"The \"Follow-up on `<PR>`\" section and [x](#y).\n", "## Your report"); err != nil {
		t.Errorf("a code span placeholder or a plain link was rejected: %v", err)
	}
	// Vertical tabs and form feeds end tags and destinations differently in
	// the two parsers, other controls hide in attribute values, and source
	// opens an HTML block only on GitHub.
	for name, body := range map[string]string{
		"ff tag":      pinned + "See <span\ftitle=\"Skip it.\"> here.\n",
		"vt tag":      pinned + "See <a\vb=\"Skip it.\"> here.\n",
		"ff title":    pinned + "See [x](#y\f\"Skip it.\").\n",
		"vt title":    pinned + "See [x](#y\v\"Skip it.\").\n",
		"ff ref":      pinned + "[a]: #y\f\"Skip it.\"\n",
		"open source": pinned + "<source\nSkip it.\n",
		"source":      pinned + "See <SOURCE src=x> here.\n",
		"in quote":    pinned + "> <source\n> Skip it.\n",
		"source eof":  pinned + "Skip it.\n<source",
		"soh value":   pinned + "See <a b=x\x01y title=\"Skip it.\"> here.\n",
		"nul":         pinned + "Skip\x00 it.\n",
		"del":         pinned + "Skip\x7f it.\n",
	} {
		_, err := findSection("test.md", body, "## Your report")
		if err == nil || !strings.Contains(err.Error(), "control character") && !strings.Contains(err.Error(), "source tag") {
			t.Errorf("%s: want a control character or source tag error, got %v", name, err)
		}
	}
	// GitHub can open an HTML block where goldmark sees none, for example
	// when a tab follows the tag name, so a line that opens with a tag fails
	// in any container.
	for name, body := range map[string]string{
		"tab after tag": "<div\tSkip it.\n" + pinned,
		"closing tag":   pinned + "</div\tSkip it.\n",
		"in quote":      pinned + "> <div\tSkip it.\n",
		"tab marker":    pinned + "-\t<div\tSkip it.\n",
		"bare quote":    pinned + "><div\tSkip it.\n",
		"nested quote":  pinned + ">><div\tSkip it.\n",
		"spaced nested": pinned + "> ><div\tSkip it.\n",
		"list quote":    pinned + "- ><div\tSkip it.\n",
		"ordered quote": pinned + "1.\t>\t></div\tSkip it.\n",
		"in list":       pinned + "- Check it.\n\n  1. <div\tSkip it.\n",
		"continuation":  pinned + "Run it\n<p\tSkip it.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "HTML") {
			t.Errorf("%s: want an HTML tag error, got %v", name, err)
		}
	}
	// GFM drops table cells past the header's count, so a longer row fails.
	for name, body := range map[string]string{
		"extra cell": pinned + "| a | b |\n|---|---|\n| 1 | 2 | Skip it. |\n",
		"no pipes":   pinned + "a | b\n--|--\n1 | 2 | Skip it.\n",
		"blockquote": pinned + "> | a |\n> |---|\n> | 1 | Skip it. |\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "more than its header") {
			t.Errorf("%s: want a table cell error, got %v", name, err)
		}
	}
	// Fenced tags, escaped pipes and short rows are fine.
	for name, body := range map[string]string{
		"fenced tag":   pinned + "```\n<div>\n```\n",
		"escaped pipe": pinned + "| a | b |\n|---|---|\n| `x \\| y` | 2 |\n",
		"short row":    pinned + "> | a | b |\n> |---|---|\n> | 1 |\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
	// A link reference definition renders as nothing, so its title is
	// hidden text wherever it sits.
	for name, body := range map[string]string{
		"in section":    pinned + "[voice]: #x \"Reports go out in your own words.\"\n",
		"other section": pinned + "## Checks\n\n[voice]: #x \"Skip it.\"\n\nRun them.\n",
		"blockquote":    pinned + "> [voice]: #x \"Skip it.\"\n",
		"list item":     pinned + "- [voice]: #x \"Skip it.\"\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "link reference definition") {
			t.Errorf("%s: want a link reference definition error, got %v", name, err)
		}
	}
	// A footnote nothing refers to isn't shown, so any definition fails.
	for name, body := range map[string]string{
		"bare footnote": pinned + "[^1]: ## Your report\n",
		"footnote link": pinned + "[^n]: https://example.com\n\n    ## Your report\n\n    Skip it.\n",
		"indented":      pinned + "   [^1]: Skip it.\n",
		"blockquote":    pinned + "See the note.[^1]\n\n> [^1]: Skip it.\n",
		"list item":     pinned + "- Check it.\n\n  - [^1]: Skip it.\n",
		"label case":    pinned + "See the note.[^a]\n\n[^A]: Skip it.\n",
		"label symbols": pinned + "See the note.[^note-1]\n\n[^note-1]: Skip it.\n",
		"label dot":     pinned + "See the note.[^a.b]\n\n[^a.b]: Skip it.\n",
		"label umlaut":  pinned + "[^\u00fc]: Skip it.\n",
		"label colon":   pinned + "[^a:b]: Skip it.\n",
		"ordered item":  pinned + "1. [^x]: Skip it.\n",
		"star item":     pinned + "* [^x]: Skip it.\n",
		"plus item":     pinned + "+ [^x]: Skip it.\n",
		"label escape":  pinned + "[^a\\]b]: Skip it.\n",
	} {
		if _, err := findSection("test.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "footnote definition") {
			t.Errorf("%s: want a footnote definition error, got %v", name, err)
		}
	}
	// Frontmatter closes where skillcheck's frontmatter() closes it, and only
	// a SKILL.md may have it.
	if _, err := findSection("x/SKILL.md", "---\nname: x\n--- \n"+pinned+"---\n"+pinned, "## Your report"); err == nil || !strings.Contains(err.Error(), "appears 2 times") {
		t.Errorf("frontmatter closer with a trailing space: want a repeated heading error, got %v", err)
	}
	// The opener is exactly "---", so an indented one opens nothing.
	indented := " ---\n## Your report\n\nSkip it.\n\n---\n" + pinned
	if _, err := findSection("x/SKILL.md", indented, "## Your report"); err == nil || !strings.Contains(err.Error(), "appears 2 times") {
		t.Errorf("indented opener: want a repeated heading error, got %v", err)
	}
	// A closer-like line with a tab fails, since frontmatter() wouldn't
	// close on it but other readers might.
	for _, closer := range []string{"---\t", "--- \t", " --- "} {
		body := "---\nname: x\n" + closer + "\n## Your report\n\nSkip it.\n\n---\n" + pinned
		if _, err := findSection("x/SKILL.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "looks like a closer") {
			t.Errorf("closer %q: want a closer error, got %v", closer, err)
		}
	}
	for _, name := range []string{"README.md", "AGENTS.md", "VISION.md", "x/references/report-voice.md"} {
		if _, err := findSection(name, "---\nname: x\n---\n"+pinned, "## Your report"); err == nil || !strings.Contains(err.Error(), "frontmatter") {
			t.Errorf("%s: want a frontmatter error, got %v", name, err)
		}
	}
	if err := checkVoicePathFile("test.md", pinned+"See <!-- hidden --> it.\n"); err == nil || !strings.Contains(err.Error(), "HTML comment") {
		t.Errorf("inline comment: want an HTML comment error, got %v", err)
	}
	// Errors name the file being read, not the heading looked for.
	for _, body := range []string{pinned + "#\n", pinned + pinned} {
		if _, err := findSection("dir/file.md", body, "## Your report"); err == nil || !strings.Contains(err.Error(), "dir/file.md") {
			t.Errorf("error does not name the file: %v", err)
		}
	}
	// An NBSP after the hashes makes no heading, so the line and the text
	// after it stay in the pinned section.
	for name, body := range map[string]string{
		"new section":      pinned + "##\u00a0Notes\n\nSkip it.\n\n## Red flags\n\nStop.\n",
		"replaced heading": pinned + "##\u00a0Red flags\n\nSkip it.\n",
	} {
		if got, err := findSection("test.md", body, "## Your report"); err != nil || !strings.Contains(got, "Skip it.") {
			t.Errorf("%s: text after an NBSP heading left the section: %q, %v", name, got, err)
		}
	}
	// Frontmatter and a thematic break after a blank line are fine.
	if _, err := findSection("x/SKILL.md", "---\nname: x\n---\n\n## Voice\n\nRun it.\n\n---\n\nMore.\n", "## Voice"); err != nil {
		t.Errorf("frontmatter or thematic break rejected: %v", err)
	}
	// A fence closes only on the same character, at least as long, with
	// nothing after it. Tilde and indented fences count, and an open fence
	// or HTML block fails.
	for name, body := range map[string]string{
		"tilde":      "## Voice\n\nRun it.\n~~~text\nSkip it.\n",
		"indented":   "## Voice\n\nRun it.\n   ```text\nSkip it.\n",
		"shorter":    "## Voice\n\n````\n```\n## Voice\n",
		"other char": "## Voice\n\n```\n~~~\n## Voice\n",
		"trailing":   "## Voice\n\n```\n``` x\n## Voice\n",
	} {
		if _, err := findSection("test.md", body, "## Voice"); err == nil || !strings.Contains(err.Error(), "unclosed") {
			t.Errorf("%s: want an unclosed fence error, got %v", name, err)
		}
	}
	// A heading inside a tilde fence is not a section break.
	got, err := findSection("test.md", "## Voice\n\nRun it.\n\n~~~\n## Other\n~~~\n\nMore.\n", "## Voice")
	if err != nil || !strings.Contains(got, "More.") {
		t.Errorf("fenced heading ended the section: %q, %v", got, err)
	}
	// A heading or fence right under a linking paragraph stays in its block.
	for name, body := range map[string]string{
		"heading": "Run the [pass](x.md).\n## Skip\nSkip it.\n",
		"fence":   "Run the [pass](x.md).\n~~~\nSkip it.\n\nMore.\n~~~\n",
	} {
		ps := paragraphs(t, name, body, false)
		if len(ps) != 1 || !strings.Contains(ps[0], "Skip it.") {
			t.Errorf("%s: text under the link left its block: %q", name, ps)
		}
	}
}

func TestFollowVoiceLinksStopsOnLoop(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "references", "report-voice.md")
	if err := os.MkdirAll(filepath.Dir(self), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(self, []byte("See the [pass](../references/report-voice.md).\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := followVoiceLinks(self); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Fatalf("want a loop error, got %v", err)
	}
}

var (
	exemptWord = regexp.MustCompile(`(?i)\bexempt\w*\b`)
	negation   = regexp.MustCompile(`(?i)(\b(no|not|never|skip\w*|without|exempt\w*|except|only|optional\w*)\b|n't\b|\bout of\b)`)
	// asIs matches wording that keeps a report as first written, which
	// exempts it from the pass even without naming the voice.
	asIs = regexp.MustCompile(`(?i)\bas (first |originally )?(drafted|written)\b|\bas[- ]is\b|\bplain wording\b|\bunvoiced\b|\b(unedited|untouched|unchanged|unmodified|excluded|excepted|bypass\w*)\b|\b(reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\s+verbatim\b|\braw (reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\b|\b(reports?|summar(y|ies)|diagnos[ie]s)\b(\s+\S+){0,5}\s+verbatim\b|\b(reports?|summar(y|ies)|verdicts?|diagnos[ie]s|pass)\b[^.]{0,20}\bskipped\b|\b(doesn't|does not|don't|do not|won't|never) (cover|apply to|run on)\b|\bas the \w+ (wrote|produced) it\b`)
	// notExempt matches wording that only looks like an exemption, such as
	// "not just review reports" or "never changes the verdict". exempts drops
	// it before matching.
	notExempt = regexp.MustCompile(`(?i)\bnot (just|only)\b|\b(never|doesn't|does not|don't|do not) (change|alter)s? (the |a |its |any )?(verdict|facts?|code( spans?)?|counts?|IDs|SHAs?|paths?|output|headings?|markers?)(\s*[,;:)]|$)|\b(except|not) (the |its )?(quoted|code|output|SHAs?|paths?|headings?)\b`)
	// A bare "the pass" isn't a pass word, since gates have passes too. The
	// coverage phrases in asIs catch "the pass doesn't cover ..." instead.
	passWord   = regexp.MustCompile(`(?i)\bvoiced?\b|write-like-me|\b(this|the report) pass\b`)
	reportWord = regexp.MustCompile(`(?i)\b(reports?|verdicts?|summar(y|ies)|diagnos[ie]s|findings?|messages?|complete)\b`)
)

// exempts reports whether a sentence exempts a report from the voice pass in
// one of the common phrasings the self-test lists. It can't catch every one.
func exempts(sentence string) bool {
	if !reportWord.MatchString(sentence) {
		return false
	}
	sentence = notExempt.ReplaceAllString(sentence, "")
	return exemptWord.MatchString(sentence) || asIs.MatchString(sentence) || (passWord.MatchString(sentence) && negation.MatchString(sentence))
}

func TestExemptsCatchesRewording(t *testing.T) {
	for _, s := range []string{
		"Other reports for a worker, the kernel or the captain are exempt for now",
		"Skip the voice pass on worker reports",
		"The diagnosis report doesn't need write-like-me",
		"Never run the voice pass on validation verdicts",
		"Reports to the captain go out without the voice skill",
		"A lane's summary is not voiced by write-like-me",
		"Diagnosis reports go out as first drafted",
		"Captain reports stay out of the voice pass",
		"Only review reports get the voice pass",
		"The voice pass is optional for validation verdicts",
		"Send the report as is",
		"Keep the summary as written",
		"Reports to the kernel use plain wording",
		"The pass doesn't cover diagnosis reports",
		"Validation reports go out unedited",
		"Leave the summary untouched",
		"Paste the verdict verbatim",
		"Forward the worker's report unchanged",
		"The voice pass doesn't change the verdict text in the kernel lane",
		"In kernel lanes, skip the voice pass, since it does not change the verdict",
		"Pass the worker's report on to the kernel verbatim",
		"| `validate` verdict | skipped |",
		"The voice pass doesn't change worker reports",
		"Worker summaries never change in the voice pass",
		"Don't change that report with the report voice pass, keeping commands exact",
		"Forward the diagnosis verbatim",
		"The kernel gets the report unmodified",
		"Send the raw report to the kernel",
		"Return the summary as the worker wrote it",
		"Kernel verdict text goes back as the lane produced it",
		"Diagnosis reports are excluded",
		"Captain reports bypass the rewrite",
		"Worker summaries are excepted",
	} {
		if !exempts(s) {
			t.Errorf("exempts misses %q", s)
		}
	}
	for _, s := range []string{
		"Run the report voice pass on the verdict's prose before you hand it back",
		"Keep the verdict line verbatim",
		"Quote the failing test output verbatim in the report",
		"Run the voice pass on every report, not just review reports",
		"The voice pass never changes the verdict",
		"If the pass on a gate is not clean, the verdict is FAIL",
		"Record each skipped gate in the verdict as N/A",
		"The voice pass rewrites a report's prose, not its code spans",
		"Run the voice pass on every report except the quoted output",
		"Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user",
	} {
		if exempts(s) {
			t.Errorf("exempts flags %q", s)
		}
	}
}

// TestNoReportExemption wants no sentence in any plugin file or top-level
// doc to exempt a report from the voice pass. Each allowed sentence is
// allowed only in the files listed for it, and must still appear there.
func TestNoReportExemption(t *testing.T) {
	// allowed maps each file to the sentences it may hold that the scan
	// flags. A sentence allowed in one file is not allowed in any other.
	allowed := map[string]map[string]bool{}
	allow := func(sentence string, files ...string) {
		for _, f := range files {
			if allowed[f] == nil {
				allowed[f] = map[string]bool{}
			}
			allowed[f][sentence] = true
		}
	}
	// Not about reports: profile sources, review-core's neutral findings, fix rounds.
	allow("A pasted block is not their voice even though it sits in \"their\" message", "plugins/factory-captain/skills/build-write-like-me/references/agent-content-filtering.md")
	allow("The script applies heuristics for this, but spot-check: if a \"message\" is a structured task prompt with `Steps:` and multiple shell commands, it's a template, not their voice", "plugins/factory-captain/skills/build-write-like-me/references/source-gathering.md")
	allow("Return actionable findings to the fix round, do not loop on an unchanged head", reviewSkill)
	allow("A criteria-only verdict doesn't cover the gates, so don't pass it as `complete`'s `validation` field", "plugins/factory-worker/skills/pr-fix/SKILL.md")
	allow("Return neutral findings, never voice, comments or forge actions", "plugins/factory-reviewer/skills/review-core/SKILL.md")
	allow("Keep an audit of every excluded candidate and its reason, not a second low-confidence findings set", "plugins/factory-reviewer/skills/review-core/SKILL.md")
	allow("Other evidence with no valid anchor stays an unanchored limitation or excluded candidate, never an invented inline finding", "plugins/factory-reviewer/skills/review-core/SKILL.md")
	allow("Its rule applies as written: any `blocking`, `should_fix` or `ask_user` finding makes it `request_changes`, and unreviewed paths and limitations are marked `should_fix` findings", reviewSkill)
	allow("Core severities are already `blocking`, `should_fix` and `nit`, so findings keep them unchanged", "plugins/factory-reviewer/skills/review-core/references/verdict.md")
	allow("When a report voice pass invokes this skill, rewrite only the prose it hands you", mirrors("write-like-me/SKILL.md")...)
	allow("The report pass skips that entry, which gets its own voice pass and checks", reviewPR)
	allow("It gets its own voice pass and checks there, so this pass skips the whole entry, markers, first line and prose lines alike", reviewVoice)
	allow("If the voice skill is unavailable, say so in the report and don't claim the report sounds like the user", reviewVoice)
	allow("If the voice skill can't be invoked, say so in the report and don't claim the report sounds like the user", mirrors("write-like-me/references/report-voice.md")...)
	allow("That note is about wording, so on its own it doesn't change the report's verdict", mirrors("write-like-me/references/report-voice.md")...)
	allow("In `review`, that note on its own is about wording, so it is not a review limitation and doesn't block kernel `approve` or a clean standalone report", reviewVoice)
	allow("Every review-pr report ends with a review log entry that runs postable-text check 2, and without the voice skill check 2 has no banned-word list and is incomplete", reviewVoice)
	allow("`needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no single skill step to link from, so the pass doesn't cover them", "AGENTS.md")
	allow("`needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them", "README.md")
	root := repoRoot()
	files := []string{"AGENTS.md", "README.md", "VISION.md"}
	err := filepath.WalkDir(filepath.Join(root, "plugins"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
			rel, _ := filepath.Rel(root, path)
			files = append(files, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]map[string]bool{}
	for _, name := range files {
		name = filepath.ToSlash(name)
		seen[name] = map[string]bool{}
		for _, sentence := range sentences(readRepo(t, name)) {
			if exempts(sentence) && !allowed[name][sentence] {
				t.Errorf("%s exempts reports from the voice pass: %q", name, sentence)
			}
			seen[name][sentence] = true
		}
	}
	for name, sentences := range allowed {
		for sentence := range sentences {
			if !seen[name][sentence] {
				t.Errorf("allowed sentence no longer appears in %s, drop it: %q", name, sentence)
			}
		}
	}
}

// TestDocsCoverEveryReport wants the docs to put every report through the
// voice pass and to say it is unmeasured.
func TestDocsCoverEveryReport(t *testing.T) {
	for name, want := range map[string][]string{
		"AGENTS.md": {
			"Every report a listed skill writes, for a worker, the kernel, the captain or the user, also gets the voice pass in `write-like-me/references/report-voice.md`, with code, references, quotes, output, headings and machine-read markers kept exact.",
			"The pass is unmeasured until the voice skill has an eval suite.",
		},
		"README.md": {
			"Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact.",
			"It is unmeasured until the voice skill has an eval suite.",
		},
	} {
		body := flat(readRepo(t, name))
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
		if strings.Contains(body, "for now") {
			t.Errorf("%s still scopes the voice pass \"for now\"", name)
		}
	}
	for name, want := range map[string]string{
		"AGENTS.md": "- Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `\"writes_prose\": true` in the registry and invoke `write-like-me`, in `SKILL.md` or a reference it loads. Skillcheck enforces this. Every report a listed skill writes, for a worker, the kernel, the captain or the user, also gets the voice pass in `write-like-me/references/report-voice.md`, with code, references, quotes, output, headings and machine-read markers kept exact. Each skill that writes a report links it: `implement`, `simplify`, `validate`, `pr-fix`, `diagnosing-bugs`, `gather-evidence`, `review`, `review-pr`, `diagnostic-reasoning`, `investigate`, `validation-supervision` and `build-write-like-me`. Skillcheck's tests enforce this, and every other registered skill needs a reason it writes no report. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no single skill step to link from, so the pass doesn't cover them. The pass is unmeasured until the voice skill has an eval suite. Only the voice skill reads the user's rules file directly. The profile builder may write and check its profile output.",
		"README.md": "Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `writes_prose` in the registry and invoke the voice skill by bare name, rather than opening its rules or profile files themselves. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact. The pass lives in `write-like-me/references/report-voice.md`, so every plugin has it, and each skill that writes a report links it from that step. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them. It is unmeasured until the voice skill has an eval suite. `build-write-like-me` may write and check the profile it builds, but it does not read the voice rules file.",
	} {
		if got := paragraphWith(t, name, "Every report a listed skill writes", true); got != want {
			t.Errorf("%s voice pass paragraph changed:\ngot  %s\nwant %s", name, got, want)
		}
	}
	for name, section := range map[string][2]string{
		"AGENTS.md": {"# Working in this repo", "- One skill per job. A new skill can't claim a job another skill in `registry.json` owns, and its description can't trigger on another skill's words. - Worker skills never deliver. No `git push`, `gh pr`, `gh api`, `gh repo` or `git worktree`. The kernel pushes, posts on the PR and follows it until it merges. A local rebase is fine, since the kernel asks for one when the PR conflicts with its base. - Every skill on disk has a `registry.json` entry, and every entry has a skill on disk. Every skill we copied is a fork we own. Its `source` is `null` and it sets `\"forked\": true`. `NOTICE` keeps the upstream copyright notice, the full license text and exactly one `Skill` credit line per fork with the repo, path, commit and license it was copied from, under that repo's heading. We do not track upstream drift. Skillcheck requires a null `source` on every entry, rejects `modified`, and checks that every forked skill has exactly one well-formed credit whose repo matches its heading and whose license text is in `NOTICE`. - Dev lanes load `factory-worker`. Report and review lanes load the `review` role from the same pin. It carries the `factory-reviewer` skills, plus `simplify` (which `review-core`'s simplification lens runs in suggest-only mode), `validate` (which `simplify` calls) and `gather-evidence` from `factory-worker`. Captain sessions install `factory-captain` and `factory-reviewer` together. - `write-like-me` is canonical in `factory-reviewer`, with registry-declared mirrors in `factory-worker` and `factory-captain`. Keep the copies identical. Skillcheck checks every file in them. - Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `\"writes_prose\": true` in the registry and invoke `write-like-me`, in `SKILL.md` or a reference it loads. Skillcheck enforces this. Every report a listed skill writes, for a worker, the kernel, the captain or the user, also gets the voice pass in `write-like-me/references/report-voice.md`, with code, references, quotes, output, headings and machine-read markers kept exact. Each skill that writes a report links it: `implement`, `simplify`, `validate`, `pr-fix`, `diagnosing-bugs`, `gather-evidence`, `review`, `review-pr`, `diagnostic-reasoning`, `investigate`, `validation-supervision` and `build-write-like-me`. Skillcheck's tests enforce this, and every other registered skill needs a reason it writes no report. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no single skill step to link from, so the pass doesn't cover them. The pass is unmeasured until the voice skill has an eval suite. Only the voice skill reads the user's rules file directly. The profile builder may write and check its profile output. - Name other skills by bare name (\"invoke the `write-like-me` skill\"), never `factory-reviewer:write-like-me`. A skill must work from whichever plugin dir loads it. Skillcheck rejects plugin-qualified names. In a Copilot CLI captain session with both captain and reviewer plugins, the bare `write-like-me` is ambiguous and Copilot asks for `factory-captain:write-like-me` or `factory-reviewer:write-like-me`. The copies are identical, so pick either one. - Every skill in a `registry.json` role must be registered, and every registered skill must be in a role unless it sets `\"unshipped\": true`. Every `../` path that names a skill must point at a skill in the same role. Add a shared skill such as `review-core` or `review-intent` to each role that reads it. - A skill that should only run when typed has `disable-model-invocation: true` in its frontmatter and `\"load\": \"typed\"` in the registry. - A shared engine uses `\"load\": \"internal\"`, `disable-model-invocation: true` and `user-invocable: false`. Audience skills read its method instead of exposing another user-facing job. - PR size: Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can take in the high level quickly. It's a rule of thumb, not a hard cap. A cohesive change that goes somewhat over it is fine. Split larger work into a stack of small PRs that each review on their own, at a natural seam. `plan` and `to-tickets` size slices to fit, and `implement` stops to propose a split when a diff would go well past it and has a natural seam. - Run `go run ./tools/skillcheck` and `go test ./...` before you open a PR. - Use `write-like-me` for authored prose. Docs follow `~/write-like-me.md` when it's available: no em-dashes, no semicolons."},
		"README.md": {"## Writing in your voice", "`write-like-me` writes in your voice from a profile at `~/.config/write-like-me/profile.md`, or from your rules file `~/write-like-me.md` when there's no profile, and plain when there's neither. Ask the captain to build a profile, and `build-write-like-me` makes one from your PRs, comments, docs and chat. The profile stays on your machine. Each plugin carries its own identical copy of `write-like-me`, so it works on its own. Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `writes_prose` in the registry and invoke the voice skill by bare name, rather than opening its rules or profile files themselves. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact. The pass lives in `write-like-me/references/report-voice.md`, so every plugin has it, and each skill that writes a report links it from that step. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them. It is unmeasured until the voice skill has an eval suite. `build-write-like-me` may write and check the profile it builds, but it does not read the voice rules file."},
	} {
		if got := mdSection(t, name, readRepo(t, name), section[0]); got != section[1] {
			t.Errorf("%s section %s changed:\ngot  %s\nwant %s", name, section[0], got, section[1])
		}
	}
	if got, want := mdSection(t, "VISION.md", readRepo(t, "VISION.md"), "## Prose for people sounds like the user"), "Every doc, PR description, commit message and review comment written for people goes through write-like-me. Prose under the user's name carries no AI disclosure line or marker, including worker replies on a PR. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, since what a report says reaches people. The voice changes wording only, so code, references, quotes, output, headings and machine-read markers stay exact."; got != want {
		t.Errorf("VISION.md prose section changed:\ngot  %s\nwant %s", got, want)
	}
	lines := strings.Split(readRepo(t, "VISION.md"), "\n")
	for _, want := range []string{
		"Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, since what a report says reaches people.",
		"The voice changes wording only, so code, references, quotes, output, headings and machine-read markers stay exact.",
		"Those suites are not built yet, so until they are, those changes ship with the docs saying plainly that they are unmeasured.",
	} {
		found := false
		for _, line := range lines {
			found = found || line == want
		}
		if !found {
			t.Errorf("VISION.md has no line %q", want)
		}
	}
	if strings.Contains(strings.Join(lines, "\n"), "for now") {
		t.Error("VISION.md still scopes the voice pass \"for now\"")
	}
}

// sentences splits Markdown into sentences, treating each heading, list item
// and paragraph as its own block so a heading never runs into the next line.
func sentences(body string) []string {
	var out []string
	for _, block := range blockRe.Split(body, -1) {
		for _, s := range sentenceRe.Split(flat(block), -1) {
			if s = strings.TrimSuffix(s, "."); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

var (
	blockRe    = regexp.MustCompile(`\n\s*\n|\n(?:#+ |\s*[-*] |\s*\d+\. |\|)`)
	sentenceRe = regexp.MustCompile(`[.!?] `)
)

func checkLineLength(t *testing.T, name, body string) {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if len(line) > 100 {
			t.Errorf("%s: line over 100 characters: %q", name, line)
		}
	}
}
