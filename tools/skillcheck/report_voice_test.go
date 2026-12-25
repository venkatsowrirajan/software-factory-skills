package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const (
	sharedVoice = "plugins/factory-reviewer/skills/write-like-me/references/report-voice.md"
	reviewVoice = "plugins/factory-reviewer/skills/review-pr/references/report-voice.md"
	reviewPR    = "plugins/factory-reviewer/skills/review-pr/SKILL.md"
	reviewSkill = "plugins/factory-reviewer/skills/review/SKILL.md"
	postable    = "plugins/factory-reviewer/skills/review-pr/references/postable-text.md"
)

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

// mdSection returns the body under heading, up to the next heading of the
// same or a higher level, flattened to single spaces.
func mdSection(t *testing.T, body, heading string) string {
	t.Helper()
	_, rest, ok := strings.Cut(body, "\n"+heading+"\n")
	if !ok {
		t.Fatalf("no section %q", heading)
	}
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	lines := strings.SplitAfter(rest, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		hashes := len(line) - len(strings.TrimLeft(line, "#"))
		if !fenced && hashes > 0 && hashes <= level && strings.HasPrefix(line[hashes:], " ") {
			rest = strings.Join(lines[:i], "")
			break
		}
	}
	return flat(rest)
}

// TestSharedReportVoicePass pins the shared voice pass every report runs: what
// it covers, what it skips, what stays exact and how the result is checked.
func TestSharedReportVoicePass(t *testing.T) {
	raw := readRepo(t, sharedVoice)
	voice := flat(raw)
	if !invokesVoice([]byte(voice)) {
		t.Error("shared report voice pass does not invoke write-like-me")
	}
	for _, want := range []string{
		"Every report a skill writes gets this voice pass on its prose.",
		"That covers reports for a worker, the kernel, the captain or the user",
		"The pass changes wording only.",
		"Per VISION.md, this pass is unmeasured until the voice skill has an eval suite.",
	} {
		if !strings.Contains(voice, want) {
			t.Errorf("shared report voice pass lacks %q", want)
		}
	}
	skip := mdSection(t, raw, "## Skip")
	for _, want := range []string{
		"The pass skips text that already passed its own voice pass and checks",
		"Postable drafts embedded in the report",
		"A review log entry, markers, first line and prose lines alike.",
	} {
		if !strings.Contains(skip, want) {
			t.Errorf("shared Skip section lacks %q", want)
		}
	}
	freeze := mdSection(t, raw, "## Freeze")
	for _, want := range []string{"code span", "fenced block", "quoted passage", "heading", "inside backticks or not", "SHAs", "paths", "`file:line` references", "URLs", "command and error output", "verdict field names and enum values", "Final counts section"} {
		if !strings.Contains(freeze, want) {
			t.Errorf("shared Freeze section does not record %q", want)
		}
	}
	rewrite := mdSection(t, raw, "## Rewrite")
	for _, want := range []string{"SHAs, paths and URLs", "Command output and other error output, such as CI logs, stack traces and test failure text.", "verdict field names and enum values", "Final counts section", "Required headings", "a skill's verdict line"} {
		if !strings.Contains(rewrite, want) {
			t.Errorf("shared Rewrite section does not keep %q exact", want)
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
	check := mdSection(t, raw, "## Check")
	if !strings.Contains(check, "Compare every code span, fenced block, quoted passage, heading, SHA, path, `file:line` reference, URL, piece of command or error output, verdict field name and value, and the Final counts section byte for byte with the frozen copy.") {
		t.Error("shared Check section does not compare every kept item byte for byte")
	}
	if !strings.Contains(check, "Restore anything that changed and rewrite only the wording around it.") {
		t.Error("shared Check section does not restore changed items")
	}
	if !strings.Contains(check, "on its own it doesn't change the report's verdict") {
		t.Error("shared Check section does not scope the missing-voice note to wording")
	}
	if !strings.Contains(flat(readRepo(t, "plugins/factory-reviewer/skills/write-like-me/SKILL.md")), "[references/report-voice.md](references/report-voice.md)") {
		t.Error("write-like-me SKILL.md does not point at its report voice pass")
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
		"Per VISION.md, this pass is unmeasured until review and review-pr have an eval suite.",
	} {
		if !strings.Contains(voice, want) {
			t.Errorf("review report voice reference lacks %q", want)
		}
	}
	order := mdSection(t, raw, "## Order")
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
	freeze := mdSection(t, raw, "## Freeze")
	if !strings.Contains(freeze, "finding IDs and order, severity, confidence, classification, path, side, line, test results and counts") {
		t.Error("review report voice Freeze section does not record the review facts")
	}
	check := mdSection(t, raw, "## Check")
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
	reviewV := mdSection(t, reviewBody, "## Voice")
	if !strings.HasPrefix(reviewV, "This applies to both the kernel review lane and the standalone report.") ||
		!strings.Contains(reviewV, "on the prose of every report and kernel verdict, findings and summary included,") {
		t.Error("review/SKILL.md Voice section does not apply the report pass to every report and verdict, findings and summary included")
	}
	checkLineLength(t, reviewVoice, raw)
	checkLineLength(t, reviewSkill, reviewBody[strings.Index(reviewBody, "## Voice"):])
}

// reportSkills lists every skill that writes a report and the part of its
// file that must link the voice pass. An empty section means the whole file.
var reportSkills = []struct {
	file, section, link string
}{
	{"plugins/factory-worker/skills/validate/SKILL.md", "## Output schema (the verdict)", "../write-like-me/references/report-voice.md"},
	{"plugins/factory-worker/skills/simplify/SKILL.md", "## Report mode", "../write-like-me/references/report-voice.md"},
	{"plugins/factory-worker/skills/implement/SKILL.md", "9. **Final verification.**", "../write-like-me/references/report-voice.md"},
	{"plugins/factory-worker/skills/diagnosing-bugs/SKILL.md", "## Phase 6: Cleanup", "../write-like-me/references/report-voice.md"},
	{"plugins/factory-captain/skills/diagnostic-reasoning/SKILL.md", "## Scope and act on the result", "../write-like-me/references/report-voice.md"},
	{"plugins/factory-captain/skills/validation-supervision/SKILL.md", "", "../write-like-me/references/report-voice.md"},
	{reviewSkill, "## Voice", "../review-pr/references/report-voice.md"},
	{reviewPR, "", "references/report-voice.md"},
	{reviewVoice, "", "../../write-like-me/references/report-voice.md"},
}

// TestReportSkillsLinkVoicePass wants each report-writing skill to link the
// voice pass where it writes the report, and the link to resolve inside the
// skill's own plugin to a file that invokes write-like-me.
func TestReportSkillsLinkVoicePass(t *testing.T) {
	for _, s := range reportSkills {
		t.Run(s.file, func(t *testing.T) {
			body := readRepo(t, s.file)
			part := flat(body)
			switch {
			case strings.HasPrefix(s.section, "#"):
				part = mdSection(t, body, s.section)
			case s.section != "":
				_, rest, ok := strings.Cut(body, s.section)
				if !ok {
					t.Fatalf("no step %q", s.section)
				}
				step, _, _ := strings.Cut(rest, "\n\n")
				part = flat(step)
			}
			if !strings.Contains(part, "]("+s.link+")") && !strings.Contains(part, "`"+s.link+"`") {
				t.Fatalf("%s does not link the report voice pass %s", s.file, s.link)
			}
			target := filepath.Join(repoRoot(), filepath.Dir(s.file), s.link)
			got, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("voice pass link does not resolve: %v", err)
			}
			for !invokesVoice(got) {
				// A review wrapper names the shared pass, which invokes the skill.
				m := regexp.MustCompile(`\]\(((?:\.\./)+write-like-me/references/report-voice\.md)\)`).FindSubmatch(got)
				if m == nil {
					t.Fatalf("%s does not lead to a pass that invokes write-like-me", target)
				}
				target = filepath.Join(filepath.Dir(target), string(m[1]))
				if got, err = os.ReadFile(target); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

var (
	exemptWord = regexp.MustCompile(`(?i)\bexempt\w*\b`)
	negation   = regexp.MustCompile(`(?i)(\b(no|not|never|skip\w*|without|exempt\w*|except)\b|n't\b)`)
	passWord   = regexp.MustCompile(`(?i)\bvoice\b|write-like-me|\b(this|the report) pass\b`)
	reportWord = regexp.MustCompile(`(?i)\b(reports?|verdicts?|summar(y|ies)|diagnos[ie]s)\b`)
)

// exempts reports whether a sentence exempts a report from the voice pass,
// however it is worded.
func exempts(sentence string) bool {
	if !reportWord.MatchString(sentence) {
		return false
	}
	return exemptWord.MatchString(sentence) || (passWord.MatchString(sentence) && negation.MatchString(sentence))
}

func TestExemptsCatchesRewording(t *testing.T) {
	for _, s := range []string{
		"Other reports for a worker, the kernel or the captain are exempt for now",
		"Skip the voice pass on worker reports",
		"The diagnosis report doesn't need write-like-me",
		"Never run the voice pass on validation verdicts",
		"Reports to the captain go out without the voice skill",
		"A lane's summary is not voiced by write-like-me",
	} {
		if !exempts(s) {
			t.Errorf("exempts misses %q", s)
		}
	}
	for _, s := range []string{
		"Run the report voice pass on the verdict's prose before you hand it back",
		"Every report goes through it too, for a worker, the kernel, the captain or the user",
	} {
		if exempts(s) {
			t.Errorf("exempts flags %q", s)
		}
	}
}

// TestNoReportExemption wants no sentence in any plugin file or top-level
// doc to exempt a report from the voice pass, except these.
func TestNoReportExemption(t *testing.T) {
	allowed := map[string]bool{
		"The report pass skips that entry, which gets its own voice pass and checks":                                                                                         true,
		"It gets its own voice pass and checks there, so this pass skips the whole entry, markers, first line and prose lines alike":                                         true,
		"If the voice skill is unavailable, say so in the report and don't claim the report sounds like the user":                                                            true,
		"If the voice skill can't be invoked, say so in the report and don't claim the report sounds like the user":                                                          true,
		"That note is about wording, so on its own it doesn't change the report's verdict":                                                                                   true,
		"In `review`, that note on its own is about wording, so it is not a review limitation and doesn't block kernel `approve` or a clean standalone report":               true,
		"Every review-pr report ends with a review log entry that runs postable-text check 2, and without the voice skill check 2 has no banned-word list and is incomplete": true,
	}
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
	seen := map[string]bool{}
	for _, name := range files {
		for _, sentence := range sentences(readRepo(t, name)) {
			if exempts(sentence) && !allowed[sentence] {
				t.Errorf("%s exempts reports from the voice pass: %q", name, sentence)
			}
			seen[sentence] = true
		}
	}
	for sentence := range allowed {
		if !seen[sentence] {
			t.Errorf("allowed sentence no longer appears, drop it: %q", sentence)
		}
	}
}

// TestDocsCoverEveryReport wants the docs to put every report through the
// voice pass and to say it is unmeasured.
func TestDocsCoverEveryReport(t *testing.T) {
	for name, want := range map[string][]string{
		"AGENTS.md": {
			"Every report, for a worker, the kernel, the captain or the user, also gets the voice pass in `write-like-me/references/report-voice.md`, with code, references, quotes, output, headings and machine-read markers kept exact.",
			"The pass is unmeasured until the voice skill has an eval suite.",
		},
		"README.md": {
			"Every report goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact.",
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
	lines := strings.Split(readRepo(t, "VISION.md"), "\n")
	for _, want := range []string{
		"Every report goes through it too, for a worker, the kernel, the captain or the user, since what a report says reaches people.",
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
	sentenceRe = regexp.MustCompile(`[.!?:] `)
)

func checkLineLength(t *testing.T, name, body string) {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if len(line) > 100 {
			t.Errorf("%s: line over 100 characters: %q", name, line)
		}
	}
}
