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
	if n := strings.Count("\n"+body, "\n"+heading+"\n"); n != 1 {
		t.Fatalf("section %q appears %d times, want once", heading, n)
	}
	_, rest, _ := strings.Cut("\n"+body, "\n"+heading+"\n")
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
			fenced = false
			break
		}
	}
	if fenced {
		t.Fatalf("section %q has an unclosed fence", heading)
	}
	return flat(rest)
}

// listItem matches a line that starts a Markdown list item.
var listItem = regexp.MustCompile(`^\s*([-*]|\d+\.) `)

// paragraphs splits Markdown into its blank-line blocks and headings, each
// flattened, and with items set it also splits list items apart. Fenced
// blocks are left out, and an unclosed fence fails.
func paragraphs(t *testing.T, name, body string, items bool) []string {
	t.Helper()
	var out, cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, flat(strings.Join(cur, "\n")))
		}
		cur = nil
	}
	fenced := false
	for _, line := range strings.Split(body, "\n") {
		switch {
		case strings.HasPrefix(strings.TrimLeft(line, " \t"), "```"):
			fenced = !fenced
			flush()
		case fenced:
		case strings.TrimSpace(line) == "":
			flush()
		case strings.HasPrefix(line, "#"):
			flush()
			cur = append(cur, line)
			flush()
		default:
			if items && listItem.MatchString(line) {
				flush()
			}
			cur = append(cur, line)
		}
	}
	if fenced {
		t.Fatalf("%s has an unclosed fence", name)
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
		if got := flat(readRepo(t, dir+"SKILL.md")); got != writeLikeMeText {
			t.Errorf("%s write-like-me SKILL.md changed:\ngot  %s\nwant %s", plugin, got, writeLikeMeText)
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

// reportSkills lists every skill that writes a report, the section of its
// file that must link the voice pass, and the exact flattened blank-line block
// that holds the link, so nothing can be added beside it. An empty section means only the paragraph
// is pinned.
var reportSkills = []struct {
	skill, file, section, link, paragraph string
}{
	{"validate", "plugins/factory-worker/skills/validate/SKILL.md", "## Output schema (the verdict)", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the verdict's prose before you hand it back. The `VERDICT:` line, headings, gate names, PASS, FAIL and N/A marks, exact commands, error output and locations stay byte for byte."},
	{"simplify", "plugins/factory-worker/skills/simplify/SKILL.md", "## Report mode", "../write-like-me/references/report-voice.md", "When the caller asks for **report mode** (for example `review-pr`, reviewing someone else's pull request), do not edit anything. Run the scan, the deletion test, and the guardrail below against the caller's diff, then return each candidate as a finding: `file:line`, the bucket (structural, naming, or redundancy), what to change, and why it is clearer. Mark every finding `Suggestion` unless the complexity hides a real defect. Skip the Process steps, which only apply when you own the code. Run the [report voice pass](../write-like-me/references/report-voice.md) on the findings' prose before you return them, keeping each `file:line`, bucket name, severity and code exact."},
	{"implement", "plugins/factory-worker/skills/implement/SKILL.md", "", "../write-like-me/references/report-voice.md", "1. **Load the plan and review it critically.** Read it end to end before touching code. If a task is ambiguous, a step is missing, or the approach looks wrong, settle it now as a ruling (see \"Rulings, not stalls\") rather than papering over it mid-implementation. Turn the plan's tasks into an ordered checklist of slices. 2. **Load coding guidance.** Read the repo's `AGENTS.md` when present, then read global guidance from `~/AGENTS.md` or `~/.config/agents/AGENTS.md` when present. Repo guidance takes precedence over global guidance. Treat these files as implementation constraints for scope, style, tests, errors, comments, and workflow; if a plan conflicts with them, follow the guidance and record a ruling, or ask when the conflict is one of the stop cases under \"Rulings, not stalls\". 3. **Learn the repo's own commands.** Read the Makefile, `package.json` scripts, or CI config to find the real build, typecheck, and test commands. Use those exact commands — never assume a toolchain the repo doesn't use. 4. **Pick the smallest complete slice.** A slice is the smallest change that is independently testable and leaves the system green — one task from the plan, often smaller. Do not start work on the default branch (main/master) without explicit consent. 5. **Tracer-bullet TDD — one test ↔ one cycle.** Write a single failing test for the slice's next behavior, watch it fail (red), write the minimum code to pass it (green), then refactor if needed. Never write all the tests up front, and **never refactor while a test is red** — get to green first. For a bug, use the **Prove-It** pattern: first write the reproduction test that fails *because* of the bug, then fix the code so it passes. 6. **Verify the slice.** Typecheck and run the targeted test files; confirm the slice's new test passes and no existing test regressed. The slice isn't done until the system is green again. 7. **Commit the green slice.** Invoke the `write-like-me` skill for the commit message and for any design doc, README or other doc the slice writes, keeping the repo's commit conventions. Commit a coherent, working increment. Keep it to this slice, with no unrelated changes. **PR size:** Keep each PR at or under about 1,000 changed lines including tests, so a reviewer can take in the high level quickly. Split larger work into a stack of small PRs that each review on their own. Check `git diff --stat <base>` as you go. Before the diff passes about 1,000 lines, stop and raise `needs_decision` with a proposed split point instead of continuing. 8. **Next slice.** Repeat 4–7 until every task in the plan is done. Hold scope: implement the plan, not adjacent improvements you notice along the way (note them for later). 9. **Final verification.** Run the full build and test suite once. This is implement's own green self-check, **not** the formal quality gate — `validate` independently runs the repo's full ordered gates and owns the authoritative go/no-go. Invoke `write-like-me` for any PR description, comment or reply drafted for the kernel to deliver. Report what was built and which verifications passed. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping commands, output, paths and rulings exact. Stop here — implementation is complete; a separate workflow handles review and the PR."},
	{"pr-fix", "plugins/factory-worker/skills/pr-fix/SKILL.md", "## Your report", "../write-like-me/references/report-voice.md", "Report `complete` with a short summary of what you changed, one line per review or check you acted on. In a review round the kernel posts that summary on the PR as an automated agent's reply, so write it for the reviewers. Invoke the `write-like-me` skill for any reviewer reply or PR-body draft the kernel will deliver. Name each review or comment by its id and say what you did about it, including the comments you left alone and why. Run the [report voice pass](../write-like-me/references/report-voice.md) on the summary's prose in the reply register, keeping review and comment ids, commands, output and `file:line` references exact."},
	{"diagnosing-bugs", "plugins/factory-worker/skills/diagnosing-bugs/SKILL.md", "## Phase 6: Cleanup", "../write-like-me/references/report-voice.md", "- [ ] Original repro no longer reproduces (re-run the Phase 1 loop) - [ ] Regression test passes (or absence of seam is documented) - [ ] All `[DEBUG-...]` instrumentation removed (`grep` the prefix) - [ ] Throwaway prototypes deleted (or moved to a clearly-marked debug location) - [ ] Run the [report voice pass](../write-like-me/references/report-voice.md) on the diagnosis report or `complete` summary, keeping repro commands, output and `file:line` references exact - [ ] Invoke `write-like-me` for commit messages, PR descriptions and review replies. State the hypothesis that turned out correct in the commit / PR message, so the next debugger learns"},
	{"diagnostic-reasoning", "plugins/factory-captain/skills/diagnostic-reasoning/SKILL.md", "## Scope and act on the result", "../write-like-me/references/report-voice.md", "A diagnosis brief should ask for the reproduction, trigger/mask/symptom separation, divergent and proven path comparison, relevant history, smallest counterfactual, and disconfirming evidence in the report. A diagnostic report should distinguish observed facts from hypotheses and state any unresolved uncertainty that could change the recommended scope. Before acting on the report, verify that its claimed cause explains the end-user reproduction and the proven path without relying on an untested masking condition. If a load-bearing element is missing, route a focused follow-up investigation instead of treating confidence or implementation detail as proof. A diagnosis or implementation-ready recommendation is evidence, not authorization to change code. Implementation still requires the captain's request or another existing lifecycle authority, and the reproduction should become the regression test when a fix is authorized. Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of any diagnosis report the captain writes for the user. Quoted worker or subagent text, reproduction steps, commands, output and `file:line` references stay exact."},
	{"validation-supervision", "plugins/factory-captain/skills/validation-supervision/SKILL.md", "", "../write-like-me/references/report-voice.md", "Run the [report voice pass](../write-like-me/references/report-voice.md) on the prose of every validation report to the user. Gate names, finding and question IDs, axi commands, status output and the PR URL stay exact."},
	{"build-write-like-me", "plugins/factory-captain/skills/build-write-like-me/SKILL.md", "## Step 6: Self-consistency check and present", "../write-like-me/references/report-voice.md", "Then tell the invoker: where the profile is, what sources fed it, what you excluded (and why), and any gaps (e.g. \"Slack wasn't usable, here's how to add it later\"). Offer to draft a sample in one register so they can sanity-check the voice. Run the [report voice pass](../write-like-me/references/report-voice.md) on that report, keeping paths, source names, counts and quoted examples exact."},
	{"review", reviewSkill, "## Voice", "../review-pr/references/report-voice.md", "This applies to both the kernel review lane and the standalone report. Run the [report voice pass](../review-pr/references/report-voice.md) on the prose of every report and kernel verdict, findings and summary included, before it goes to the author or the kernel. For text explicitly intended to go out under the user's name, such as a reply on their PR thread or a PR description, apply the final-pass contract in `../review-pr/references/postable-text.md`. Both change wording only, not the findings."},
	{"review-pr", reviewPR, "", "references/report-voice.md", "`$OUT/report.md` holds the evidence: summary and overall take, findings table with classifications, head/base adversarial test source and results, earlier-finding status, \"Dropped, user's call\", commands run and limitations. Run the [report voice pass](references/report-voice.md) on the report's prose, findings and summary included, keeping code, references, quotes, output, headings and markers exact. Then end every report, and the lane's summary for summary-only briefs, with exactly one [review log entry](references/review-log.md) for the latest round. The report pass skips that entry, which gets its own voice pass and checks. After that, update standalone ledger files and append the round as \"not posted\". In lanes return updates locally without touching the persistent ledger."},
	{"review-pr", reviewVoice, "", "../../write-like-me/references/report-voice.md", "Every review-pr and review report gets the [report voice pass](../../write-like-me/references/report-voice.md) on its prose. That covers the report file, the lane's summary for summary-only briefs, kernel verdict text and the standalone report for the author. Postable drafts get the stricter [final pass](postable-text.md) instead. This file adds the review order, the review facts to freeze and what a missing voice skill blocks."},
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
			if !strings.Contains(s.paragraph, "]("+s.link+")") {
				t.Fatalf("pinned paragraph for %s does not hold the link %s", s.file, s.link)
			}
			if got := paragraphWith(t, s.file, "]("+s.link+")", false); got != s.paragraph {
				t.Fatalf("%s paragraph linking the report voice pass changed:\ngot  %s\nwant %s", s.file, got, s.paragraph)
			}
			if s.section != "" && !strings.Contains(mdSection(t, readRepo(t, s.file), s.section), s.paragraph) {
				t.Fatalf("%s links the report voice pass outside %s", s.file, s.section)
			}
			if err := followVoiceLinks(filepath.Join(repoRoot(), filepath.Dir(s.file), s.link)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestVoicePathHasNoComments rejects HTML comments in every file on the voice
// path, since a comment could hide a linking paragraph or add text no reader sees.
func TestVoicePathHasNoComments(t *testing.T) {
	files := []string{"AGENTS.md", "README.md", "VISION.md", reviewVoice, postable}
	files = append(files, mirrors("write-like-me/SKILL.md")...)
	files = append(files, mirrors("write-like-me/references/report-voice.md")...)
	for _, s := range reportSkills {
		files = append(files, s.file)
	}
	for _, name := range files {
		if strings.Contains(readRepo(t, name), "<!--") {
			t.Errorf("%s has an HTML comment on the voice path", name)
		}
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
	asIs = regexp.MustCompile(`(?i)\bas (first |originally )?(drafted|written)\b|\bas[- ]is\b|\bplain wording\b|\bunvoiced\b|\b(unedited|untouched|unchanged|unmodified|excluded|excepted|bypass\w*)\b|\b(reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\s+verbatim\b|\braw (reports?|summar(y|ies)|verdicts?|diagnos[ie]s)\b|\b(reports?|summar(y|ies)|diagnos[ie]s)\b(\s+\S+){0,5}\s+verbatim\b|\bskipped\b|\bas the \w+ (wrote|produced) it\b`)
	// notExempt matches wording that only looks like an exemption, such as
	// "not just review reports" or "never changes the verdict". exempts drops
	// it before matching.
	notExempt  = regexp.MustCompile(`(?i)\bnot (just|only)\b|\b(never|doesn't|does not|don't|do not) (change|alter)s? (the |a |its |any )?(verdict|facts?|code( spans?)?|counts?|IDs|SHAs?|paths?|output|headings?|markers?)(\s*[,;:)]|$)|\b(except|not) (the |its )?(quoted|code|output|SHAs?|paths?|headings?)\b`)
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
		"The voice pass doesn't change the verdict text in the kernel lane",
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
	for name, want := range map[string]string{
		"AGENTS.md": "- Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `\"writes_prose\": true` in the registry and invoke `write-like-me`, in `SKILL.md` or a reference it loads. Skillcheck enforces this. Every report a listed skill writes, for a worker, the kernel, the captain or the user, also gets the voice pass in `write-like-me/references/report-voice.md`, with code, references, quotes, output, headings and machine-read markers kept exact. Each skill that writes a report links it: `implement`, `simplify` in report mode, `validate`, `pr-fix`, `diagnosing-bugs`, `review`, `review-pr`, `diagnostic-reasoning`, `validation-supervision` and `build-write-like-me`. Skillcheck's tests enforce this, and every other registered skill needs a reason it writes no report. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no single skill step to link from, so the pass doesn't cover them. The pass is unmeasured until the voice skill has an eval suite. Only the voice skill reads the user's rules file directly. The profile builder may write and check its profile output.",
		"README.md": "Skills that write prose for people (design docs, requirements, plans, tickets, PR descriptions, commit messages, review comments and replies) set `writes_prose` in the registry and invoke the voice skill by bare name, rather than opening its rules or profile files themselves. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, with code, references, quotes, output, headings and machine-read markers kept exact. The pass lives in `write-like-me/references/report-voice.md`, so every plugin has it, and each skill that writes a report links it from that step. `needs_decision` and `blocked` messages, and a captain relay that forwards another skill's report unchanged, have no such step, so the pass doesn't cover them. It is unmeasured until the voice skill has an eval suite. `build-write-like-me` may write and check the profile it builds, but it does not read the voice rules file.",
	} {
		if got := paragraphWith(t, name, "Every report a listed skill writes", true); got != want {
			t.Errorf("%s voice pass paragraph changed:\ngot  %s\nwant %s", name, got, want)
		}
	}
	if got, want := mdSection(t, readRepo(t, "VISION.md"), "## Prose for people sounds like the user"), "Every doc, PR description, commit message and review comment written for people goes through write-like-me. Prose under the user's name carries no AI disclosure line or marker, including worker replies on a PR. Every report a listed skill writes goes through it too, for a worker, the kernel, the captain or the user, since what a report says reaches people. The voice changes wording only, so code, references, quotes, output, headings and machine-read markers stay exact."; got != want {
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
