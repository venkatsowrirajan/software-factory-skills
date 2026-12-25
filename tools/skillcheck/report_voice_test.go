package main

import (
	"fmt"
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

// sharedVoiceText is the shared report voice pass, flattened to single spaces.
const sharedVoiceText = "# Voice pass on reports Every report a listed skill writes gets this voice pass on its prose. A listed skill is one that links this file from the step that writes its report. That covers reports for a worker, the kernel, the captain or the user, such as a validation verdict, a diagnosis, a summary of what was built, a review report, a lane's `complete` summary and a voice profile build report. The pass changes wording only. Everything a reader or a parser relies on stays byte for byte. Per VISION.md, this pass is unmeasured until the voice skill has an eval suite. ## Skip The pass skips text that already passed its own voice pass and checks, and leaves it as it is: - Postable drafts embedded in the report, such as comment bodies, replies, PR descriptions and commit messages. - A review log entry, markers, first line and prose lines alike. ## Freeze Before the pass, record the facts: the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark. Also record, byte for byte, every code span, fenced block, quoted passage and heading in the report. Then record these wherever they appear, inside backticks or not: identifiers, commands, SHAs, paths, `file:line` references, URLs, command and error output, template lines, table columns, the brief's verdict field names and enum values, a skill's verdict line and the brief's Final counts section. ## Rewrite Invoke the `write-like-me` skill on the prose only, in the status update register unless the linking step names another. If the name is ambiguous, use any listed copy. They are identical. The voice changes wording only. Keep these exactly as they are: - Code, identifiers, commands, `file:line` references, SHAs, paths and URLs. - Command output and other error output, such as CI logs, stack traces and test failure text. - Quoted text from a reviewer, the PR or its author, and text from a worker, subagent, the kernel or a tool that the report quotes as data. - Required headings, template lines and table columns. - Machine-read markers and fixed lines, such as the brief's Final counts section, the brief's verdict field names and enum values, and a skill's verdict line. ## Check After the pass, compare the rewritten report with everything frozen. Compare every code span, fenced block, quoted passage, heading, identifier, command, SHA, path, `file:line` reference, URL, piece of command or error output, template line, table column, verdict field name and value, verdict line and the Final counts section byte for byte with the frozen copy. Then compare the frozen facts: the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark must match. Restore anything that changed and rewrite only the wording around it. If the voice skill can't be invoked, say so in the report and don't claim the report sounds like the user. That note is about wording, so on its own it doesn't change the report's verdict. A skill that runs other checks with the voice skill's word list says what a missing list blocks."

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
	const facts = "the verdict, IDs and their order, severity, confidence, counts, test results and every pass, fail or N/A mark"
	freeze := mdSection(t, raw, "## Freeze")
	rewrite := mdSection(t, raw, "## Rewrite")
	check := mdSection(t, raw, "## Check")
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
		if got, want := mdSection(t, readRepo(t, dir+"SKILL.md"), "## Reports"), "When a report voice pass invokes this skill, rewrite only the prose it hands you. The pass keeps code, references, quotes, output, headings and machine-read markers exact and checks them afterwards."; got != want {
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
	if voice != reviewVoiceText {
		t.Errorf("review report voice reference changed:\ngot  %s\nwant %s", voice, reviewVoiceText)
	}
	if got, want := mdSection(t, raw, "## Rewrite"), "The shared pass covers the prose: the summary and overall take, each finding's description, evidence and fix, earlier-finding status, the reasons under \"Dropped, user's call\", commands-run notes and limitations."; got != want {
		t.Errorf("review report voice Rewrite section changed:\ngot  %s\nwant %s", got, want)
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
	if want := "This applies to both the kernel review lane and the standalone report. Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel. For text explicitly intended to go out under the user's name, such as a reply on their PR thread or a PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both change wording only, not the findings."; reviewV != want {
		t.Errorf("review/SKILL.md Voice section changed:\ngot  %s\nwant %s", reviewV, want)
	}
	checkLineLength(t, reviewVoice, raw)
	checkLineLength(t, reviewSkill, reviewBody[strings.Index(reviewBody, "## Voice"):])
}

// reportSkills lists every skill that writes a report, the part of its file
// that must link the voice pass, and the exact sentence that links it. An
// empty section means the whole file.
var reportSkills = []struct {
	skill, file, section, link, sentence string
}{
	{"validate", "plugins/factory-worker/skills/validate/SKILL.md", "## Output schema (the verdict)", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the verdict's prose before you hand it back."},
	{"simplify", "plugins/factory-worker/skills/simplify/SKILL.md", "## Report mode", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the findings' prose before you return them, keeping each `file:line`, bucket name, severity and code exact."},
	{"implement", "plugins/factory-worker/skills/implement/SKILL.md", "9. **Final verification.**", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths and rulings exact."},
	{"pr-fix", "plugins/factory-worker/skills/pr-fix/SKILL.md", "## Your report", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the summary's prose in the reply register, keeping review and comment ids, commands, output and `file:line` references exact."},
	{"diagnosing-bugs", "plugins/factory-worker/skills/diagnosing-bugs/SKILL.md", "## Phase 6: Cleanup", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the diagnosis report or `complete` summary, keeping repro commands, output and `file:line` references exact"},
	{"diagnostic-reasoning", "plugins/factory-captain/skills/diagnostic-reasoning/SKILL.md", "## Scope and act on the result", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of any diagnosis report the captain writes for the user."},
	{"validation-supervision", "plugins/factory-captain/skills/validation-supervision/SKILL.md", "", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of every validation report to the user."},
	{"build-write-like-me", "plugins/factory-captain/skills/build-write-like-me/SKILL.md", "## Step 6: Self-consistency check and present", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping paths, source names, counts and quoted examples exact."},
	{"review", reviewSkill, "## Voice", "../review-pr/references/report-voice.md", "Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel."},
	{"review-pr", reviewPR, "", "references/report-voice.md", "Run the [report voice pass](references/report-voice.md) on the report's prose, findings and summary included, keeping code, references, quotes, output, headings and markers exact."},
	{"review-pr", reviewVoice, "", "../../write-like-me/references/report-voice.md", "Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose."},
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
			if !strings.Contains(s.sentence, "]("+s.link+")") {
				t.Fatalf("linking sentence for %s does not hold the link %s", s.file, s.link)
			}
			if !holdsSentence(part, s.sentence) {
				t.Fatalf("%s does not link the report voice pass with %q", s.file, s.sentence)
			}
			if err := followVoiceLinks(filepath.Join(repoRoot(), filepath.Dir(s.file), s.link)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// headingOnly matches text that is a file's title heading and nothing else.
var headingOnly = regexp.MustCompile(`^#+ [^.!?]* $`)

// holdsSentence reports whether text holds sentence as a whole sentence,
// starting the text, a sentence, a list item or right after the title and ending at a period, a list
// item or the end, so nothing can qualify it from inside.
func holdsSentence(text, sentence string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], sentence)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(sentence)
		before, after := text[:start], text[end:]
		okBefore := before == "" || strings.HasSuffix(before, ". ") || strings.HasSuffix(before, "- ") || strings.HasSuffix(before, "] ") || headingOnly.MatchString(before)
		okAfter := after == "" || strings.HasSuffix(sentence, ".") && (after == "" || after[0] == ' ') || strings.HasPrefix(after, " - ") || strings.HasPrefix(after, ".")
		if okBefore && okAfter {
			return true
		}
		i = start + 1
	}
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
	asIs = regexp.MustCompile(`(?i)\bas (first |originally )?(drafted|written)\b|\bas[- ]is\b|\bplain wording\b|\bunvoiced\b|\b(unedited|untouched|unchanged|unmodified|excluded|excepted|bypass\w*)\b|\b(reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\s+verbatim\b|\braw (reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\b|\bas the \w+ (wrote|produced) it\b`)
	// notExempt matches wording that only looks like an exemption, such as
	// "not just review reports" or "never changes the verdict". exempts drops
	// it before matching.
	notExempt  = regexp.MustCompile(`(?i)\bnot (just|only)\b|\b(never|doesn't|does not|don't|do not) (change|alter)s? (the |a |its |any )?(verdict|facts?|code( spans?)?|counts?|IDs|SHAs?|paths?|output|headings?|markers?)\b|\b(except|not) (the |its )?(quoted|code|output|SHAs?|paths?|headings?)\b`)
	passWord   = regexp.MustCompile(`(?i)\bvoiced?\b|write-like-me|\b(this|the|the report) pass\b`)
	reportWord = regexp.MustCompile(`(?i)\b(reports?|verdicts?|summar(y|ies)|diagnos[ie]s|findings?|messages?|complete)\b`)
)

// exempts reports whether a sentence exempts a report from the voice pass in
// one of the common phrasings the self-test lists. It can't catch every one.
func exempts(sentence string) bool {
	sentence = notExempt.ReplaceAllString(sentence, "")
	if !reportWord.MatchString(sentence) {
		return false
	}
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
	allow("Return neutral findings, never voice, comments or forge actions", "plugins/factory-reviewer/skills/review-core/SKILL.md")
	allow("Keep an audit of every excluded candidate and its reason, not a second low-confidence findings set", "plugins/factory-reviewer/skills/review-core/SKILL.md")
	allow("If no valid anchor exists, retain the evidence as an unanchored limitation or excluded candidate, not an invented inline finding", "plugins/factory-reviewer/skills/review-core/SKILL.md")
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
