package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const goodRegistry = `{"schema":1,"skills":[
 {"name":"implement","plugin":"factory-worker","job":"write code","load":"auto","source":null,"forked":true},
 {"name":"grill-me","plugin":"factory-captain","job":"grill the user","load":"typed","source":null},
 {"name":"review","plugin":"factory-reviewer","job":"review local code","load":"auto","source":null}
],"roles":{
 "dev":{"skills":["implement"],"entry":{"dev":"implement"}},
 "review":{"skills":["review"],"entry":{"review":"review"}},
 "captain":{"skills":["grill-me"],"entry":{}}
}}`

const goodNotice = `Forked from:

o/r (https://github.com/o/r)
  Skill implement: repo o/r, path skills/implement, commit 0123456789abcdef0123456789abcdef01234567, license MIT

MIT License

Permission is hereby granted, free of charge, to any person.
`

const marketplaceJSON = `{"name":"m","plugins":[
 {"name":"factory-worker","source":"./plugins/factory-worker"},
 {"name":"factory-captain","source":"./plugins/factory-captain"},
 {"name":"factory-reviewer","source":"./plugins/factory-reviewer"}]}`

func goodTree() map[string]string {
	return map[string]string{
		"registry.json":                   goodRegistry,
		"NOTICE":                          goodNotice,
		".claude-plugin/marketplace.json": marketplaceJSON,
		"plugins/factory-worker/.claude-plugin/plugin.json":   `{"name":"factory-worker","version":"0.1.0"}`,
		"plugins/factory-captain/.claude-plugin/plugin.json":  `{"name":"factory-captain","version":"0.1.0"}`,
		"plugins/factory-reviewer/.claude-plugin/plugin.json": `{"name":"factory-reviewer","version":"0.1.0"}`,
		"plugins/factory-reviewer/skills/review/SKILL.md":     "---\nname: review\ndescription: d\n---\nReview locally.\n",
		"plugins/factory-worker/skills/implement/SKILL.md": "---\nname: implement\ndescription: d\n---\n\nWrite code. Merge unrelated concerns? No.\n" +
			"Run `git merge-base HEAD origin/main`, then `git rebase origin/main`. Pushing is the kernel's job.\n",
		"plugins/factory-captain/skills/grill-me/SKILL.md": "---\nname: grill-me\ndescription: d\ndisable-model-invocation: true\n---\n\nAsk. Then git push is fine here.\n",
	}
}

const voiceSkill = "plugins/factory-reviewer/skills/write-like-me/SKILL.md"
const voiceSkillMD = "---\nname: write-like-me\ndescription: d\n---\nVoice.\n"

// withVoice registers write-like-me in reg. The caller adds it to a role.
func withVoice(reg string) string {
	return strings.Replace(reg, `"skills":[`, `"skills":[
 {"name":"write-like-me","plugin":"factory-reviewer","job":"write in the user's voice","load":"auto","source":null},`, 1)
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if body == "\x00symlink" {
			// A dangling symlink: walkers see a file that cannot be read.
			if err := os.Symlink("missing", full); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestGoodTreePasses(t *testing.T) {
	if errs := Check(writeTree(t, goodTree())); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}

func TestProblems(t *testing.T) {
	cases := []struct {
		name string
		edit func(map[string]string)
		want string
	}{
		{"duplicate job", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"grill the user"`, `"write code"`, 1)
		}, `job "write code" is claimed by implement and grill-me`},
		{"unregistered skill", func(f map[string]string) {
			f["plugins/factory-captain/skills/extra/SKILL.md"] = "---\nname: extra\ndescription: d\n---\n"
		}, "plugins/factory-captain/skills/extra has no registry entry"},
		{"unregistered reviewer skill", func(f map[string]string) {
			f["plugins/factory-reviewer/skills/extra/SKILL.md"] = "---\nname: extra\ndescription: d\n---\n"
		}, "plugins/factory-reviewer/skills/extra has no registry entry"},
		{"reviewer missing name", func(f map[string]string) {
			f["plugins/factory-reviewer/skills/review/SKILL.md"] = "---\ndescription: d\n---\n"
		}, `review: SKILL.md name is ""`},
		{"reviewer missing description", func(f map[string]string) {
			f["plugins/factory-reviewer/skills/review/SKILL.md"] = "---\nname: review\n---\n"
		}, "review: SKILL.md has no description"},
		{"missing skill", func(f map[string]string) {
			delete(f, "plugins/factory-worker/skills/implement/SKILL.md")
		}, "implement: plugins/factory-worker/skills/implement/SKILL.md is missing"},
		{"worker delivery command", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/scripts/x.sh"] = "#!/bin/sh\ngit push origin HEAD\n"
		}, `plugins/factory-worker/skills/implement/scripts/x.sh:2: worker skills must not deliver ("git push")`},
		{"worker gh write", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Run `gh pr create`.\n"
		}, `worker skills must not deliver ("gh pr")`},
		{"reviewer delivery command", func(f map[string]string) {
			f["plugins/factory-reviewer/skills/review-core/agents/extra.md"] = "Run git push.\n"
		}, `reviewer skills must not deliver ("git push")`},
		{"git push with global options", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then `git -C . push origin HEAD`.\n"
		}, `worker skills must not deliver ("git -C . push")`},
		{"git push with extra spaces", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then git  push.\n"
		}, `worker skills must not deliver ("git  push")`},
		{"gh with repo flag", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then gh --repo o/r pr create.\n"
		}, `worker skills must not deliver ("gh --repo o/r pr")`},
		{"git push split across lines", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/scripts/x.sh"] = "#!/bin/sh\necho hi\ngit -C \"$wt\" \\\n  push origin HEAD\n"
		}, `implement/scripts/x.sh:3: worker skills must not deliver`},
		{"gh pr split across lines", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/scripts/x.sh"] = "gh --repo \"$R\" \\\n  pr create\n"
		}, `implement/scripts/x.sh:1: worker skills must not deliver`},
		{"quoted option with a space", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then git -C 'my dir' push.\n"
		}, `worker skills must not deliver ("git -C 'my dir' push")`},
		{"attached -R value", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then gh -Rowner/repo pr view 1.\n"
		}, `worker skills must not deliver ("gh -Rowner/repo pr")`},
		{"part-quoted option value", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] += "Then git -c user.name=\"Test User\" push origin HEAD.\n"
		}, `worker skills must not deliver ("git -c user.name=\"Test User\" push")`},
		{"command after a huge line", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/data.txt"] = strings.Repeat("x", 2<<20) + "\ngit push\n"
		}, `implement/data.txt:2: worker skills must not deliver ("git push")`},
		{"unclosed frontmatter", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] = "---\nname: implement\ndescription: d\n"
		}, "implement: SKILL.md frontmatter has no closing ---"},
		{"empty block description", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] = "---\nname: implement\ndescription: >-\n---\n"
		}, "implement: SKILL.md has no description"},
		{"swapped marketplace source", func(f map[string]string) {
			f[".claude-plugin/marketplace.json"] = strings.NewReplacer("./plugins/factory-worker", "./plugins/factory-captain",
				"./plugins/factory-captain", "./plugins/factory-worker").Replace(marketplaceJSON)
		}, `marketplace plugin factory-worker: source is "./plugins/factory-captain", want "./plugins/factory-worker"`},
		{"plugin manifest name", func(f map[string]string) {
			f["plugins/factory-worker/.claude-plugin/plugin.json"] = `{"name":"worker"}`
		}, `plugins/factory-worker/.claude-plugin/plugin.json: name is "worker"`},
		{"plugin manifest without a version", func(f map[string]string) {
			f["plugins/factory-captain/.claude-plugin/plugin.json"] = `{"name":"factory-captain"}`
		}, `plugins/factory-captain/.claude-plugin/plugin.json: no version`},
		{"plugin versions differ", func(f map[string]string) {
			f["plugins/factory-captain/.claude-plugin/plugin.json"] = `{"name":"factory-captain","version":"0.0.1"}`
		}, `plugin versions differ (factory-captain 0.0.1; factory-worker, factory-reviewer 0.1.0)`},
		{"typed without disable flag", func(f map[string]string) {
			f["plugins/factory-captain/skills/grill-me/SKILL.md"] = "---\nname: grill-me\ndescription: d\n---\n"
		}, "grill-me: load is typed but SKILL.md lacks disable-model-invocation: true"},
		{"auto with disable flag", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] = "---\nname: implement\ndescription: d\ndisable-model-invocation: true\n---\n"
		}, "implement: SKILL.md has disable-model-invocation: true but load is auto"},
		{"name mismatch", func(f map[string]string) {
			f["plugins/factory-worker/skills/implement/SKILL.md"] = "---\nname: build\ndescription: d\n---\n"
		}, `implement: SKILL.md name is "build"`},
		{"upstream source", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"source":null`, `"source":{"repo":"o/r"}`, 1)
		}, "implement: source must be null, credit the upstream in NOTICE instead"},
		{"missing notice", func(f map[string]string) {
			delete(f, "NOTICE")
		}, "NOTICE: no such file"},
		{"notice short sha", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "0123456789abcdef0123456789abcdef01234567", "main", 1)
		}, `NOTICE:4: implement commit must be a full 40-character sha, not "main"`},
		{"notice missing license", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, ", license MIT", "", 1)
		}, "NOTICE:4: credit must read"},
		{"notice unknown skill", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "Skill implement:", "Skill build:", 1)
		}, "NOTICE:4: credits build, which has no registry entry"},
		{"missing source key", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"load":"typed","source":null`, `"load":"typed"`, 1)
		}, "grill-me: no source key, set it to null"},
		{"leftover modified", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"load":"typed","source":null`, `"load":"typed","source":null,"modified":false`, 1)
		}, "grill-me: drop modified, forks are not tracked against upstream"},
		{"forked without credit", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "  Skill implement:", "  Upstream implement:", 1)
		}, "implement: forked but NOTICE has no Skill credit for it"},
		{"credit for unforked skill", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "MIT\n\nMIT License", "MIT\n  Skill review: repo o/r, path skills/review, commit 0123456789abcdef0123456789abcdef01234567, license MIT\n\nMIT License", 1)
		}, "NOTICE:5: credits review, which is not marked forked in registry.json"},
		{"lowercase credit", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "  Skill implement:", "  skill implement:", 1)
		}, "NOTICE:4: credit must read"},
		{"prose credit", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "\nMIT License", "  Skills: implement, review\n\nMIT License", 1)
		}, "NOTICE:5: credit must read"},
		{"credit under wrong heading", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "(https://github.com/o/r)", "(https://github.com/x/y)", 1)
		}, `NOTICE:4: implement credits repo o/r under the heading for "x/y"`},
		{"credit with no heading", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "o/r (https://github.com/o/r)\n", "", 1)
		}, `NOTICE:3: implement credits repo o/r under the heading for ""`},
		{"missing license text", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "Permission is hereby granted", "Permission granted", 1)
		}, "NOTICE: credits name license MIT but NOTICE does not carry its text"},
		{"unknown license", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "license MIT", "license BSD-3-Clause", 1)
		}, "NOTICE: credits name license BSD-3-Clause but NOTICE does not carry its text"},
		{"notice duplicate credit", func(f map[string]string) {
			f["NOTICE"] = strings.Replace(goodNotice, "MIT\n\nMIT License", "MIT\n  Skill implement: repo o/r, path skills/implement, commit 0123456789abcdef0123456789abcdef01234567, license MIT\n\nMIT License", 1)
		}, "NOTICE:5: credits implement twice"},
		{"unknown schema", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"schema":1`, `"schema":2`, 1)
		}, "registry.json: schema 2 is not a known value"},
		{"missing schema", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"schema":1,`, ``, 1)
		}, `registry.json: no schema; set "schema": 1`},
		{"duplicate top-level key", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"schema":1,`, `"schema":1,"schema":1,`, 1)
		}, `registry.json: duplicate key "schema"`},
		{"duplicate role key", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"roles":{`, `"roles":{"dev":{"skills":["implement"],"entry":{}},`, 1)
		}, `registry.json: duplicate key "dev"`},
		{"top-level keys differing by case", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"schema":1,`, `"Schema":7,"schema":1,`, 1)
		}, `registry.json: keys "Schema" and "schema" match case-insensitively`},
		{"role keys differing by case", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"entry":{"dev":"implement"}`, `"entry":{"dev":"implement"},"Entry":{"dev.folow":"implement"}`, 1)
		}, `registry.json: keys "entry" and "Entry" match case-insensitively`},
		{"top-level keys matching by Unicode folding", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"schema":1,`, `"ſchema":7,"schema":1,`, 1)
		}, `registry.json: keys "ſchema" and "schema" match case-insensitively`},
		{"cd to the parent of the parent", func(f map[string]string) {
			f["plugins/factory-captain/skills/grill-me/SKILL.md"] += "Run cd ../..\n"
		}, "grill-me/SKILL.md:8: ../.. escapes the skills dir"},
		{"null role", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"captain":{"skills":["grill-me"],"entry":{}}`, `"captain":null`, 1)
		}, "role captain: no skills"},
		{"name in two registry entries", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"review","plugin":"factory-captain","job":"review again","load":"auto","source":null},`, 1)
			f["plugins/factory-captain/skills/review/SKILL.md"] = "---\nname: review\ndescription: d\n---\n"
		}, "review: name is in two registry entries, plugins factory-captain and factory-reviewer"},
		{"prose skill in a role without the voice skill", func(f map[string]string) {
			f["registry.json"] = withVoice(strings.Replace(goodRegistry, `"name":"review","plugin":"factory-reviewer"`, `"name":"review","plugin":"factory-reviewer","writes_prose":true`, 1))
			f["registry.json"] = strings.Replace(f["registry.json"], `"skills":["implement"]`, `"skills":["implement","write-like-me"]`, 1)
			f[voiceSkill] = voiceSkillMD
			f["plugins/factory-reviewer/skills/review/SKILL.md"] += "Invoke `write-like-me` for replies.\n"
		}, "role review: review writes prose but the role lacks write-like-me"},
		{"missing role skill dir", func(f map[string]string) {
			delete(f, "plugins/factory-reviewer/skills/review/SKILL.md")
		}, "review: lstat "},
		{"missing roles", func(f map[string]string) {
			f["registry.json"] = goodRegistry[:strings.Index(goodRegistry, `,"roles"`)] + "}"
		}, "registry.json: no roles"},
		{"role skill not registered", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"skills":["implement"]`, `"skills":["implement","stow"]`, 1)
		}, "role dev: skill stow is not in the registry"},
		{"empty role", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"skills":["grill-me"]`, `"skills":[]`, 1)
		}, "role captain: no skills"},
		{"role skill listed twice", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"skills":["implement"]`, `"skills":["implement","implement"]`, 1)
		}, "role dev: skill implement listed twice"},
		{"entry outside role", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"entry":{"dev":"implement"}`, `"entry":{"dev":"implement","dev.follow":"review"}`, 1)
		}, `role dev: entry dev.follow is "review", which is not one of its skills`},
		{"skill in no role", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"stow","plugin":"factory-captain","job":"stow notes","load":"auto","source":null},`, 1)
			f["plugins/factory-captain/skills/stow/SKILL.md"] = "---\nname: stow\ndescription: d\n---\n"
		}, "stow: in no role; add it to one or mark it unshipped"},
		{"unshipped skill in a role", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"name":"grill-me","plugin":"factory-captain",`, `"name":"grill-me","plugin":"factory-captain","unshipped":true,`, 1)
		}, "role captain: skill grill-me is marked unshipped"},
		{"unknown entry context", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"entry":{"dev":"implement"}`, `"entry":{"dev":"implement","dev.folow":"implement"}`, 1)
		}, `role dev: entry context "dev.folow" is not a known context`},
		{"entry context in two roles", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"entry":{}`, `"entry":{"dev":"grill-me"}`, 1)
		}, "entry context dev is in both role captain and role dev"},
		{"unknown role field", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"entry":{"dev":"implement"}`, `"entries":{"dev":"implement"}`, 1)
		}, `registry.json: roles: json: unknown field "entries"`},
		{"internal entry skill", func(f map[string]string) {
			f["registry.json"] = strings.Replace(strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"review-core","plugin":"factory-reviewer","job":"shared review engine","load":"internal","source":null},`, 1),
				`"review":{"skills":["review"],"entry":{"review":"review"}}`, `"review":{"skills":["review","review-core"],"entry":{"review":"review-core"}}`, 1)
			f["plugins/factory-reviewer/skills/review-core/SKILL.md"] = "---\nname: review-core\ndescription: d\ndisable-model-invocation: true\nuser-invocable: false\n---\n"
		}, `role review: entry review is "review-core", which is an internal skill`},
		{"roles differing by case", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"roles":{`, `"roles":{"Dev":{"skills":["implement"],"entry":{}},`, 1)
		}, "roles Dev and dev differ only by case"},
		{"reference escapes skills dir", func(f map[string]string) {
			f["plugins/factory-captain/skills/grill-me/SKILL.md"] += "Read `../../../factory-worker/skills/implement/SKILL.md`.\n"
		}, "grill-me/SKILL.md:8: ../../../factory-worker/skills/implement/SKILL.md escapes the skills dir"},
		{"unreadable skill file", func(f map[string]string) {
			f["plugins/factory-reviewer/skills/review/broken"] = "\x00symlink"
		}, "review: open "},
		{"qualified skill name", func(f map[string]string) {
			f["plugins/factory-captain/skills/grill-me/SKILL.md"] += "Then use `factory-captain:stow`.\n"
		}, `grill-me/SKILL.md:8: plugin-qualified skill name "factory-captain:stow"; use the bare name "stow"`},
		{"unknown plugin", func(f map[string]string) {
			f["registry.json"] = strings.Replace(goodRegistry, `"plugin":"factory-captain"`, `"plugin":"factory-other"`, 1)
		}, `grill-me: plugin "factory-other" is not in marketplace.json`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := goodTree()
			c.edit(files)
			errs := Check(writeTree(t, files))
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("want a problem containing %q, got %v", c.want, errs)
		})
	}
}

func TestTypedFlagWithComment(t *testing.T) {
	files := goodTree()
	files["plugins/factory-captain/skills/grill-me/SKILL.md"] = "---\nname: grill-me\ndescription: |\n  multi\n  line\ndisable-model-invocation: true # typed only\n---\n"
	if errs := Check(writeTree(t, files)); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}

func TestInternalSkill(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags string
		valid bool
	}{
		{"hidden engine", "disable-model-invocation: true\nuser-invocable: false\n", true},
		{"auto invocable", "user-invocable: false\n", false},
		{"user invocable", "disable-model-invocation: true\nuser-invocable: true\n", false},
		{"missing user boundary", "disable-model-invocation: true\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := goodTree()
			files["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"review-core","plugin":"factory-reviewer","job":"shared review engine","load":"internal","source":null,"unshipped":true},`, 1)
			files["plugins/factory-reviewer/skills/review-core/SKILL.md"] = "---\nname: review-core\ndescription: Internal engine.\n" + tc.flags + "---\nShared method.\n"
			errs := Check(writeTree(t, files))
			if (len(errs) == 0) != tc.valid {
				t.Fatalf("valid=%v, got %v", tc.valid, errs)
			}
		})
	}
}

func TestSkillMirrors(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"write-like-me","plugin":"factory-reviewer","mirrors":["factory-worker","factory-captain"],
  "job":"write in the user's voice","load":"auto","source":null,"unshipped":true},`, 1)
	for _, plugin := range []string{"factory-reviewer", "factory-worker", "factory-captain"} {
		files["plugins/"+plugin+"/skills/write-like-me/SKILL.md"] = "---\nname: write-like-me\ndescription: d\n---\nVoice.\n"
	}
	t.Run("identical copies", func(t *testing.T) {
		if errs := Check(writeTree(t, files)); len(errs) != 0 {
			t.Fatalf("want no problems, got %v", errs)
		}
	})
	t.Run("changed copy", func(t *testing.T) {
		root := writeTree(t, files)
		path := filepath.Join(root, "plugins/factory-worker/skills/write-like-me/SKILL.md")
		if err := os.WriteFile(path, []byte("Different.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		errs := Check(root)
		for _, err := range errs {
			if strings.Contains(err.Error(), "differs from canonical") {
				return
			}
		}
		t.Fatalf("want a mirror mismatch, got %v", errs)
	})
	for _, plugin := range []string{"factory-reviewer", "factory-worker"} {
		t.Run("extra file in "+plugin, func(t *testing.T) {
			root := writeTree(t, files)
			path := filepath.Join(root, "plugins", plugin, "skills/write-like-me/example.txt")
			if err := os.WriteFile(path, []byte("Example.\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if errs := Check(root); len(errs) == 0 {
				t.Fatal("want a mismatch for missing or extra mirror file")
			}
		})
	}
}

func TestVoiceRulesRouting(t *testing.T) {
	for _, plugin := range []string{"factory-worker", "factory-reviewer", "factory-captain"} {
		for _, path := range []string{
			"~/write-like-me.md", "$HOME/write-like-me.md", "${HOME}/write-like-me.md",
			"$WRITE_LIKE_ME_RULES", "${WRITE_LIKE_ME_RULES}", "${WRITE_LIKE_ME_RULES:-~/rules.md}",
			"$WRITE_LIKE_ME_PROFILE", "${WRITE_LIKE_ME_PROFILE}",
			"~/.config/write-like-me/profile.md", "$HOME/.config/write-like-me/profile.md",
		} {
			t.Run(plugin+"/"+path, func(t *testing.T) {
				files := goodTree()
				skill := map[string]string{"factory-worker": "implement", "factory-reviewer": "review", "factory-captain": "grill-me"}[plugin]
				files["plugins/"+plugin+"/skills/"+skill+"/rules.md"] = "Read `" + path + "` before writing.\n"
				errs := Check(writeTree(t, files))
				for _, err := range errs {
					if strings.Contains(err.Error(), "invoke write-like-me instead") {
						return
					}
				}
				t.Fatalf("want direct voice-file reference rejected, got %v", errs)
			})
		}
	}
	t.Run("voice skill owns rules lookup", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"write-like-me","plugin":"factory-reviewer","job":"write in the user's voice","load":"auto","source":null,"unshipped":true},`, 1)
		files["plugins/factory-reviewer/skills/write-like-me/SKILL.md"] = "---\nname: write-like-me\ndescription: d\n---\nRead ~/write-like-me.md, $WRITE_LIKE_ME_RULES and $WRITE_LIKE_ME_PROFILE.\n"
		if errs := Check(writeTree(t, files)); len(errs) != 0 {
			t.Fatalf("want voice skill allowed to load rules, got %v", errs)
		}
	})
	t.Run("profile builder owns profile output only", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"build-write-like-me","plugin":"factory-captain","job":"build voice profile","load":"auto","source":null,"unshipped":true},`, 1)
		path := "plugins/factory-captain/skills/build-write-like-me/SKILL.md"
		files[path] = "---\nname: build-write-like-me\ndescription: d\n---\nWrite $WRITE_LIKE_ME_PROFILE or ~/.config/write-like-me/profile.md.\n"
		if errs := Check(writeTree(t, files)); len(errs) != 0 {
			t.Fatalf("want profile builder allowed to write profiles, got %v", errs)
		}
		files[path] += "Read $WRITE_LIKE_ME_RULES directly.\n"
		if errs := Check(writeTree(t, files)); len(errs) == 0 {
			t.Fatal("profile builder must not bypass rules routing")
		}
	})
}

func TestHomePaths(t *testing.T) {
	for _, tc := range []struct {
		line  string
		valid bool
	}{
		{"Keep the ledger in `~/.relay/reviews`.", false},
		{"Keep it in $HOME/.relay.", false},
		{"Keep it in ${HOME}/.myapp/state.", false},
		{"Use `${XDG_STATE_HOME:-$HOME/.local/state}/review-pr`.", true},
		{"Read `~/.config/agents/AGENTS.md`.", true},
		{"Transcripts live in ~/.claude/projects.", true},
		{"Read `~/AGENTS.md` when present.", true},
	} {
		t.Run(tc.line, func(t *testing.T) {
			files := goodTree()
			files["plugins/factory-captain/skills/grill-me/notes.md"] = tc.line + "\n"
			errs := Check(writeTree(t, files))
			if tc.valid {
				if len(errs) != 0 {
					t.Fatalf("want no problems, got %v", errs)
				}
				return
			}
			for _, err := range errs {
				if strings.Contains(err.Error(), "notes.md:1: personal home path") {
					return
				}
			}
			t.Fatalf("want personal home path rejected, got %v", errs)
		})
	}
}

func TestRepoPasses(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	if errs := Check(root); len(errs) != 0 {
		t.Fatalf("this repo fails skillcheck: %v", errs)
	}
}

func TestProseSkillsInvokeVoice(t *testing.T) {
	marked := strings.Replace(goodRegistry, `"name":"review","plugin":"factory-reviewer"`, `"name":"review","plugin":"factory-reviewer","writes_prose":true`, 1)
	marked = strings.Replace(withVoice(marked), `"skills":["review"]`, `"skills":["review","write-like-me"]`, 1)
	skill := "plugins/factory-reviewer/skills/review/SKILL.md"
	head := "---\nname: review\ndescription: d\n---\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		valid bool
	}{
		{"dropped reference", map[string]string{skill: head + "Review locally.\n"}, false},
		{"mention without invoking", map[string]string{skill: head + "Unlike `write-like-me`, this reviews.\n"}, false},
		{"bare catalog name", map[string]string{skill: head + "Invoke `write-like-me` for replies.\n"}, true},
		{"wrapped sentence", map[string]string{skill: head + "Then invoke\n`write-like-me` for replies.\n"}, true},
		{"invoke in another sentence", map[string]string{skill: head + "Invoke nothing. See `write-like-me`.\n"}, false},
		{"negated invocation", map[string]string{skill: head + "Do not invoke `write-like-me` for worker reports.\n"}, false},
		{"never invoke", map[string]string{skill: head + "Never invoke `write-like-me` on evidence.\n"}, false},
		{"exemption beside a real invocation", map[string]string{skill: head + "Don't invoke `write-like-me` for reports. Invoke `write-like-me` for replies.\n"}, true},
		{"qualified catalog name", map[string]string{skill: head + "Invoke `factory-reviewer:write-like-me` for replies.\n"}, false},
		{"loaded reference", map[string]string{
			skill: head + "Apply [the final pass](references/voice.md).\n",
			"plugins/factory-reviewer/skills/review/references/voice.md": "Invoke `write-like-me` on the drafts.\n",
		}, true},
		{"sibling reference", map[string]string{
			skill: head + "Use the contract in `../review-pr/references/voice.md`.\n",
			"plugins/factory-reviewer/skills/review-pr/references/voice.md": "Invoke `write-like-me` on the drafts.\n",
		}, true},
		{"unloaded reference", map[string]string{
			skill: head + "Review locally.\n",
			"plugins/factory-reviewer/skills/review/references/voice.md": "Invoke `write-like-me` on the drafts.\n",
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := goodTree()
			files["registry.json"] = marked
			files[voiceSkill] = voiceSkillMD
			for p, body := range tc.files {
				files[p] = body
			}
			// The sibling skill dir needs a registry entry to pass the other rules.
			if _, ok := tc.files["plugins/factory-reviewer/skills/review-pr/references/voice.md"]; ok {
				files["registry.json"] = strings.Replace(marked, `"skills":[`, `"skills":[
 {"name":"review-pr","plugin":"factory-reviewer","job":"review others","load":"auto","source":null},`, 1)
				files["registry.json"] = strings.Replace(files["registry.json"], `"skills":["review","write-like-me"]`, `"skills":["review","write-like-me","review-pr"]`, 1)
				files["plugins/factory-reviewer/skills/review-pr/SKILL.md"] = "---\nname: review-pr\ndescription: d\n---\n"
			}
			errs := Check(writeTree(t, files))
			if tc.valid {
				if len(errs) != 0 {
					t.Fatalf("want no problems, got %v", errs)
				}
				return
			}
			for _, err := range errs {
				if strings.Contains(err.Error(), "review: writes prose but never invokes write-like-me") {
					return
				}
			}
			t.Fatalf("want a missing voice invocation, got %v", errs)
		})
	}
}

func TestRoleSiblingRefs(t *testing.T) {
	core := ` {"name":"review-core","plugin":"factory-reviewer","job":"shared review engine","load":"auto","source":null},`
	reg := strings.Replace(goodRegistry, `"skills":[`, `"skills":[`+"\n"+core, 1)
	for _, tc := range []struct {
		name, registry, line, want string
		refs                       string // body of review/references/x.md, if any
	}{
		{"core in role", strings.Replace(reg, `"skills":["review"]`, `"skills":["review","review-core"]`, 1),
			"Read `../review-core/SKILL.md`.\n", "", ""},
		{"core left out", reg,
			"Read `../review-core/SKILL.md`.\n", "review/SKILL.md:5: ../review-core/SKILL.md points at skill review-core, which is not in role review", ""},
		// Paths resolve from the file that holds them. Read from the skill dir
		// instead, both of these would leave review.
		{name: "own dir via parent", registry: strings.Replace(reg, `"skills":["review"]`, `"skills":["review","review-core"]`, 1), line: "Read `references/x.md`.\n",
			refs: "Back to `../SKILL.md` and `../../review/SKILL.md`.\n"},
		{"dot prefix", reg,
			"Read `./../review-core/SKILL.md`.\n", "review/SKILL.md:5: ./../review-core/SKILL.md points at skill review-core, which is not in role review", ""},
		{"subdir prefix", reg,
			"Read `references/../../review-core/SKILL.md`.\n", "review/SKILL.md:5: references/../../review-core/SKILL.md points at skill review-core, which is not in role review", ""},
		{"path that is not a skill", strings.Replace(reg, `"skills":["review"]`, `"skills":["review","review-core"]`, 1),
			"Clone upstream into `../upstream-repo` and diff it.\n", "", ""},
		{"bold path", reg,
			"Read **../review-core/SKILL.md** first.\n", "review/SKILL.md:5: ../review-core/SKILL.md points at skill review-core, which is not in role review", ""},
		{"italic path", reg,
			"See *../review-core/SKILL.md*\n", "review/SKILL.md:5: ../review-core/SKILL.md points at skill review-core", ""},
		{"flag value", reg,
			"Use --dir=../review-core/SKILL.md\n", "review/SKILL.md:5: ../review-core/SKILL.md points at skill review-core", ""},
		// From references/, a file-relative read would land inside review.
		{name: "quoted variable", registry: reg, line: "Read `references/x.md`.\n",
			refs: "Run `\"$SKILL_DIR\"/../review-core/run.sh`.\n", want: "review/references/x.md:1: /../review-core/run.sh points at skill review-core, which is not in role review"},
		{name: "command substitution", registry: reg, line: "Read `references/x.md`.\n",
			refs: "Run `$(dirname \"$0\")/../review-core/run.sh`.\n", want: "review/references/x.md:1: /../review-core/run.sh points at skill review-core, which is not in role review"},
		{"quoted variable in SKILL.md", reg,
			"Run `\"$SKILL_DIR\"/../review-core/run.sh`.\n", "review/SKILL.md:5: /../review-core/run.sh points at skill review-core", ""},
		{"braced placeholder", reg,
			"Read `${CLAUDE_SKILL_DIR}/../review-core/SKILL.md`.\n", "review/SKILL.md:5: ${CLAUDE_SKILL_DIR}/../review-core/SKILL.md points at skill review-core, which is not in role review", ""},
		// From references/, a file-relative read would land inside review.
		{name: "bare placeholder in a reference", registry: reg, line: "Read `references/x.md`.\n",
			refs: "Read $SKILL_DIR/../review-core/SKILL.md first.\n", want: "review/references/x.md:1: $SKILL_DIR/../review-core/SKILL.md points at skill review-core, which is not in role review"},
		{"angle placeholder", reg,
			"Read <skill-dir>/../review-core/SKILL.md.\n", "<skill-dir>/../review-core/SKILL.md points at skill review-core", ""},
		{"curly placeholder", reg,
			"Read {dir}/../review-core/SKILL.md.\n", "{dir}/../review-core/SKILL.md points at skill review-core", ""},
		{"trailing punctuation", reg,
			"Read ../review-core/SKILL.md.\n", "review/SKILL.md:5: ../review-core/SKILL.md points at", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := goodTree()
			files["registry.json"] = tc.registry
			files["plugins/factory-reviewer/skills/review-core/SKILL.md"] = "---\nname: review-core\ndescription: d\n---\nCore.\n"
			files["plugins/factory-reviewer/skills/review/SKILL.md"] = "---\nname: review\ndescription: d\n---\n" + tc.line
			if tc.refs != "" {
				files["plugins/factory-reviewer/skills/review/references/x.md"] = tc.refs
			}
			errs := Check(writeTree(t, files))
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("want no problems, got %v", errs)
				}
				return
			}
			for _, err := range errs {
				if strings.Contains(err.Error(), tc.want) {
					return
				}
			}
			t.Fatalf("want a problem containing %q, got %v", tc.want, errs)
		})
	}
}

func TestUnshippedSkillNeedsNoRole(t *testing.T) {
	files := goodTree()
	files["registry.json"] = strings.Replace(goodRegistry, `"skills":[`, `"skills":[
 {"name":"stow","plugin":"factory-captain","job":"stow notes","load":"auto","source":null,"unshipped":true},`, 1)
	files["plugins/factory-captain/skills/stow/SKILL.md"] = "---\nname: stow\ndescription: d\n---\n"
	if errs := Check(writeTree(t, files)); len(errs) != 0 {
		t.Fatalf("want no problems, got %v", errs)
	}
}

func TestSiblingRefReportedOnce(t *testing.T) {
	files := goodTree()
	// implement is in both dev and captain, so its refs are walked twice.
	files["registry.json"] = strings.Replace(goodRegistry, `"skills":["grill-me"]`, `"skills":["grill-me","implement"]`, 1)
	files["plugins/factory-worker/skills/implement/SKILL.md"] += "Read `../../../outside/x.md`.\n"
	n := 0
	for _, err := range Check(writeTree(t, files)) {
		if strings.Contains(err.Error(), "escapes the skills dir") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("want the escaping ref reported once, got %d times", n)
	}
}

func TestMapKeysDifferingByCase(t *testing.T) {
	files := goodTree()
	// roles and entry decode into maps, so "Dev" and "dev" are two keys.
	files["registry.json"] = strings.Replace(strings.Replace(goodRegistry,
		`"roles":{`, `"roles":{"Dev":{"skills":["implement"],"entry":{}},`, 1),
		`"entry":{"dev":"implement"}`, `"entry":{"dev":"implement","Dev":"implement"}`, 1)
	var sawRoles bool
	for _, err := range Check(writeTree(t, files)) {
		if strings.Contains(err.Error(), "registry.json: keys") {
			t.Fatalf("map keys must not be folded: %v", err)
		}
		sawRoles = sawRoles || strings.Contains(err.Error(), "roles Dev and dev differ only by case")
	}
	if !sawRoles {
		t.Fatal("want role names that differ only by case reported")
	}
}

func TestMapOrStructByDepth(t *testing.T) {
	keysErr := func(errs []error) error {
		for _, err := range errs {
			if strings.Contains(err.Error(), "registry.json: keys") {
				return err
			}
		}
		return nil
	}
	t.Run("role named entry is a struct", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(goodRegistry, `"roles":{`, `"roles":{"entry":{"skills":["implement"],"Skills":["implement"]},`, 1)
		err := keysErr(Check(writeTree(t, files)))
		if err == nil || !strings.Contains(err.Error(), `keys "skills" and "Skills" match case-insensitively`) {
			t.Fatalf("want skills and Skills folded inside a role named entry, got %v", err)
		}
	})
	t.Run("role named roles is a struct", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(goodRegistry, `"roles":{`, `"roles":{"roles":{"skills":["implement"],"Skills":["implement"]},`, 1)
		err := keysErr(Check(writeTree(t, files)))
		if err == nil || !strings.Contains(err.Error(), `keys "skills" and "Skills" match case-insensitively`) {
			t.Fatalf("want skills and Skills folded inside a role named roles, got %v", err)
		}
	})
	t.Run("Roles key is a map", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(strings.Replace(goodRegistry, `"roles":{`, `"Roles":{`, 1),
			`"captain":{`, `"dev2":{"skills":["implement"],"entry":{}},"DEV2":{"skills":["implement"],"entry":{}},"captain":{`, 1)
		if err := keysErr(Check(writeTree(t, files))); err != nil {
			t.Fatalf("role names under Roles must not be folded: %v", err)
		}
	})
	t.Run("Entry key is a map", func(t *testing.T) {
		files := goodTree()
		files["registry.json"] = strings.Replace(goodRegistry, `"entry":{"dev":"implement"}`, `"Entry":{"dev":"implement","DEV":"implement"}`, 1)
		if err := keysErr(Check(writeTree(t, files))); err != nil {
			t.Fatalf("map keys under Entry must not be folded: %v", err)
		}
	})
}

// TestFrontmatterOpener wants the opener to be exactly "---", so an indented
// one isn't read as frontmatter that could hide the lines under it, and a
// closer with trailing spaces to close, as the voice path test assumes.
func TestFrontmatterOpener(t *testing.T) {
	if _, err := frontmatter(" ---\nname: x\n---\n"); err == nil {
		t.Error("an indented opener was read as frontmatter")
	}
	if _, err := frontmatter("---\r\nname: x\r\n---\r\n"); err != nil {
		t.Errorf("a CRLF opener was rejected: %v", err)
	}
	if _, err := frontmatter("---\nname: x\n--- \n"); err != nil {
		t.Errorf("a closer with a trailing space was rejected: %v", err)
	}
}

func TestRelativeLinks(t *testing.T) {
	const skill = "plugins/factory-worker/skills/implement/"
	cases := []struct {
		name, body, want string
	}{
		{"good inline link", "See [x](references/x.md#part) and ![i](references/x.md).\n", ""},
		{"good reference definition", "See [x][r].\n\n[r]: references/x.md\n", ""},
		{"good link up a dir", "See [r](../implement/references/x.md).\n", ""},
		{"url, anchor and absolute path", "See [u](https://example.com/a.md), [m](mailto:a@b.c), [a](#top), [p](/x.md).\n\n[d]: https://example.com\n", ""},
		{"link in a code span", "Write `[x](missing.md)`.\n", ""},
		{"broken inline link", "Intro.\n\nSee [x](references/missing.md#part).\n",
			skill + "SKILL.md:8: link target references/missing.md#part does not exist"},
		{"broken image", "![i](img.png)\n", skill + "SKILL.md:6: link target img.png does not exist"},
		{"broken reference definition", "See [x][r].\n\n[r]: references/missing.md\n",
			skill + "SKILL.md:8: link target references/missing.md does not exist"},
		{"escaped punctuation", "See [x](references/x\\_y.md).\n", ""},
		{"numeric and named entities", "See [x](references/x&#46;md) and [y](references/x&period;md).\n", ""},
		{"percent-encoded space", "See [x](references/my%20file.md).\n", ""},
		{"query dropped", "See [x](references/x.md?raw).\n", ""},
		{"broken definition used by an image", "![i][r]\n\n[r]: gone.png\n",
			skill + "SKILL.md:8: link target gone.png does not exist"},
		{"broken definition in a block quote", "Text.\n\n> [r]: gone.md\n",
			skill + "SKILL.md:8: link target gone.md does not exist"},
		{"broken definition in a list item", "Text.\n\n- [r]: gone.md\n",
			skill + "SKILL.md:8: link target gone.md does not exist"},
		{"fenced definition does not shadow", "```\n[r]: gone.md\n```\n\n[r]: gone.md\n",
			skill + "SKILL.md:10: link target gone.md does not exist"},
		{"unused broken definition", "Text.\n\n  [Gone]: gone.md \"title\"\n", skill + "SKILL.md:8: link target gone.md does not exist"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := goodTree()
			f[skill+"SKILL.md"] = "---\nname: implement\ndescription: d\n---\n\n" + c.body
			f[skill+"references/x.md"] = "Back to [the skill](../SKILL.md).\n"
			f[skill+"references/x_y.md"] = "Y.\n"
			f[skill+"references/my file.md"] = "Spaced.\n"
			errs := Check(writeTree(t, f))
			if c.want == "" {
				if len(errs) != 0 {
					t.Fatalf("want no problems, got %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Error() != c.want {
				t.Fatalf("want only %q, got %v", c.want, errs)
			}
		})
	}
}

func TestBrokenLinkInReference(t *testing.T) {
	f := goodTree()
	f["plugins/factory-worker/skills/implement/references/x.md"] = "Line one.\nSee [y](y.md).\n"
	want := "plugins/factory-worker/skills/implement/references/x.md:2: link target y.md does not exist"
	if errs := Check(writeTree(t, f)); len(errs) != 1 || errs[0].Error() != want {
		t.Fatalf("want only %q, got %v", want, errs)
	}
}

func TestLinkErrorsInSourceOrder(t *testing.T) {
	f := goodTree()
	f["plugins/factory-worker/skills/implement/SKILL.md"] = "---\nname: implement\ndescription: d\n---\n\n" +
		"[a]: a.md\n[b]: b.md\n[c]: c.md\n[d]: d.md\n[e]: e.md\n\nSee [f](f.md).\n"
	for range 5 {
		var got []string
		for _, err := range Check(writeTree(t, f)) {
			got = append(got, strings.Fields(err.Error())[3])
		}
		if want := "a.md b.md c.md d.md e.md f.md"; strings.Join(got, " ") != want {
			t.Fatalf("want targets in order %s, got %v", want, got)
		}
	}
}
