package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNounHelpDoesNotExecute(t *testing.T) {
	for _, args := range [][]string{
		{"tool"},
		{"tool", "--help"},
		{"help", "tool"},
		{"tool", "show", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			f := newFixture(t)
			// Invalid snapshot data makes accidental operation execution fail.
			path := filepath.Join(f.home, "hub", "inventory", Latest)
			f.write(path, "not JSON\n")
			out := f.mustRun(args...)
			for _, want := range []string{"tool", "show"} {
				if !strings.Contains(out, want) {
					t.Errorf("help missing %q:\n%s", want, out)
				}
			}
			if len(args) == 1 || args[1] != "show" {
				if !strings.Contains(out, "list") {
					t.Errorf("group help missing list:\n%s", out)
				}
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "not JSON\n" {
				t.Fatalf("help changed snapshot: %q, %v", data, err)
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatalf("help changed inventory files: %v, %v", entries, err)
			}
		})
	}

	f := newFixture(t)
	out, err := f.run("tool", "not-a-verb")
	if err == nil {
		t.Fatal("unknown verb succeeded")
	}
	if !strings.Contains(out+f.err.String()+err.Error(), "list") {
		t.Fatalf("unknown verb omitted available children: %s %s %v", out, f.err.String(), err)
	}
}

// catalog is the extension manifest: one schema per row noun, whose list
// command names it; binding check passes over the embedded rows.
func TestCatalogAnswersAndBindingsValidate(t *testing.T) {
	f := newFixture(t)
	var doc struct {
		Name    string `json:"name"`
		Schemas []struct {
			Kind string `json:"kind"`
		} `json:"schemas"`
		Commands []struct {
			ID    string   `json:"id"`
			Kinds []string `json:"kinds"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(f.mustRun("catalog")), &doc); err != nil || doc.Name != "o-inventory" {
		t.Fatalf("catalog %v: %+v", err, doc)
	}
	kinds := map[string]bool{}
	for _, s := range doc.Schemas {
		kinds[s.Kind] = true
	}
	lists := map[string]string{}
	for _, c := range doc.Commands {
		if strings.HasSuffix(c.ID, ".list") && len(c.Kinds) == 1 {
			lists[c.ID] = c.Kinds[0]
		}
	}
	for _, noun := range rowNouns {
		if !kinds["inventory."+noun] || lists["inventory."+noun+".list"] != "inventory."+noun {
			t.Errorf("%s: schema %v, list names %q", noun, kinds["inventory."+noun], lists["inventory."+noun+".list"])
		}
	}
	if out, err := f.run("binding", "check"); err != nil || strings.Contains(out, "error") {
		t.Fatalf("binding check: %v\n%s%s", err, out, f.err.String())
	}
}

func TestNounsListShowAndStateFromTheLatestSnapshot(t *testing.T) {
	f := newFixture(t)
	f.libs()
	f.storyTool(storyState, map[string]string{"chrome/wide": `{"skip":"gap: the footer cuts at 80"}`})
	f.mtmTool(mtmCatalog(true), storeTables("1"))
	f.mustRun("snapshot")
	f.tool("o-alpha", alphaCatalog("grep"))
	f.clock = f.clock.Add(60e9)
	f.mustRun("snapshot")

	var tools []ListRow
	if err := json.Unmarshal([]byte(f.mustRun("tool", "list")), &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) != 4 || tools[1].ID != "tool:o-alpha" || tools[1].Label != "o-alpha 0.1.0" || tools[1].Data.Str("bin") != "~/bin/o-alpha" { // mtm, o-alpha, o-proj, o-story
		t.Fatalf("tools %+v", tools)
	}
	var row Row
	if err := json.Unmarshal([]byte(f.mustRun("verb", "show", "--target", "verb:o-alpha/skill.grep")), &row); err != nil || row.ID() != "verb:o-alpha/skill.grep" {
		t.Fatalf("show --target: %v %v", err, row)
	}
	if err := json.Unmarshal([]byte(f.mustRun("binding", "show", "q in ochazuke normal → app.quit")), &row); err != nil || row.ID() != "binding:ochazuke/normal/app/q" {
		t.Fatalf("show by label: %v %v", err, row)
	}
	if err := json.Unmarshal([]byte(f.mustRun("story", "show", "chrome/wide")), &row); err != nil || row.Str("skip") != "gap: the footer cuts at 80" {
		t.Fatalf("story show: %v %v", err, row)
	}
	// The row nouns are thing nouns over their list: get reads one row.
	var got map[string]any
	if err := json.Unmarshal([]byte(f.mustRun("tool", "get", "tool:o-alpha")), &got); err != nil || got["id"] != "tool:o-alpha" || got["label"] != "o-alpha 0.1.0" {
		t.Fatalf("tool get: %v %v", err, got)
	}
	var tables []ListRow
	if err := json.Unmarshal([]byte(f.mustRun("table", "list")), &tables); err != nil || len(tables) != 2 || tables[0].Label != "mtm history (history, key seq, v1, append-only)" {
		t.Fatalf("table list: %v %+v", err, tables)
	}
	var changes []ListRow
	if err := json.Unmarshal([]byte(f.mustRun("change", "list")), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].ID != "change:20261024T201100Z/verb:o-alpha/skill.grep" || changes[0].Label != "added: `o-alpha skill grep`" {
		t.Fatalf("changes %+v", changes)
	}
	lines := strings.Split(strings.TrimSpace(f.mustRun("lists")), "\n")
	seen := map[string]int{}
	for _, l := range lines {
		var r struct{ Noun, ID, Label string }
		if err := json.Unmarshal([]byte(l), &r); err != nil || r.ID == "" || r.Label == "" {
			t.Fatalf("state line %q: %v", l, err)
		}
		seen[r.Noun]++
	}
	for _, noun := range rowNouns {
		if seen[noun] == 0 {
			t.Errorf("state has no %s rows: %v", noun, seen)
		}
	}
	if f.mustRun("inventory", "lists") != f.mustRun("lists") {
		t.Fatal("state and inventory state differ")
	}
}

// Each command that has a verb on the main noun prints what the verb answers
// (one table, cmdVerbs). The fixture's home is a temp dir, so nothing reaches
// a real repo or the real hub.
func TestCommandVerbsAnswerLikeTheirCommands(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ verb, command string }{{"export", "repos"}, {"diff", "diff"}} {
		want, werr := f.run(c.command)
		raw, gerr := f.run("inventory", c.verb)
		var got string // a verb answers its lines as JSON strings
		for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
			var text string
			if json.Unmarshal([]byte(line), &text) == nil {
				got += text + "\n"
			}
		}
		if (werr == nil) != (gerr == nil) || strings.TrimSpace(want) != strings.TrimSpace(got) {
			t.Errorf("inventory %s %q (%v), command %s %q (%v)", c.verb, got, gerr, c.command, want, werr)
		}
	}
	ids := map[string]bool{}
	for _, c := range manifest().Commands {
		ids[c.ID] = true
	}
	for _, v := range cmdVerbs {
		if !ids["inventory."+v.Verb] {
			t.Errorf("no verb inventory.%s in the catalog", v.Verb)
		}
		// Each verb is a word of its own too, unless the library's shell
		// has the word (inspect: its actions, bindings and modes).
		if f.tool0().app(nil).Catalog().Lookup(v.Verb) == nil {
			t.Errorf("no word %s", v.Verb)
		}
	}
}
