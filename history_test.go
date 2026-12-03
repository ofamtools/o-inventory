package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Every verb o-inventory defines declares its history kind (change or
// fetch: what a host records when it runs it), and the catalog carries it
// on the command (Meta history, and as its tag). A new verb without a kind
// fails here.
func TestEveryVerbDeclaresItsHistory(t *testing.T) {
	f := newFixture(t)
	var doc struct {
		Commands []struct {
			ID   string         `json:"id"`
			Tags []string       `json:"tags"`
			Meta map[string]any `json:"meta"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(f.mustRun("catalog")), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range doc.Commands {
		h, _ := c.Meta["history"].(string)
		if (h != historyChange && h != historyFetch) || !slices.Contains(c.Tags, h) {
			t.Errorf("catalog command %s: history %q, tags %v", c.ID, h, c.Tags)
		}
		got[c.ID] = h
	}
	// The row verbs of each row noun; the main noun's lists, overview and
	// one verb per command in cmdVerbs; the daily job's verbs.
	if want := len(rowVerbs())*len(rowNouns) + 2 + len(cmdVerbs) + len(dailyVerbs); len(doc.Commands) != want {
		t.Fatalf("the catalog has %d o-inventory commands, want %d", len(doc.Commands), want)
	}
	for key, want := range map[string]string{
		"inventory.tool.list": historyFetch, "inventory.job.show": historyFetch,
		"inventory.lists": historyFetch, "inventory.overview": historyFetch,
		"inventory.record": historyChange, "inventory.merge": historyChange,
		"inventory.daily.plist": historyChange, "inventory.daily.install": historyChange,
		"inventory.daily.uninstall": historyChange, "inventory.daily.run": historyChange,
	} {
		if got[key] != want {
			t.Errorf("%s: %q, want %q", key, got[key], want)
		}
	}
}

// TestRowNounsAreOInventorysOwn: page and binding are o-inventory's row
// kinds. binding is also the library shell's word for key rows (binding
// list, binding check), so its rows join that group: binding rows lists
// them, binding show finds one, and binding list stays the key rows.
func TestRowNounsAreOInventorysOwn(t *testing.T) {
	f := tableFixture(t)
	for _, words := range [][]string{{"page", "list"}, {"binding", "rows"}} {
		var rows []ListRow
		if err := json.Unmarshal([]byte(f.mustRun(words...)), &rows); err != nil || len(rows) == 0 || rows[0].Data.Kind() != words[0] {
			t.Errorf("%v: %v %+v", words, err, rows)
		}
	}
	if out := f.mustRun("binding", "list"); !strings.Contains(out, "noun.next") {
		t.Errorf("binding list is not the key rows:\n%s", out)
	}
}

// TestCommandNounMatchesEitherSpelling: o's command rows are command in a
// plain oden catalog and ochazuke.command in an ochazuke v0.16+ one.
func TestCommandNounMatchesEitherSpelling(t *testing.T) {
	plain := &CatalogDoc{Nouns: []CatalogNoun{{Name: "command"}}}
	namespaced := &CatalogDoc{Nouns: []CatalogNoun{{Name: v0CommandNoun}}, Aliases: map[string]string{"command": v0CommandNoun}}
	for _, doc := range []*CatalogDoc{plain, namespaced} {
		if !hasNoun(doc, "command") || !isCommandNoun(doc, "command") || !isCommandNoun(doc, v0CommandNoun) {
			t.Errorf("%+v: command not matched", doc)
		}
		if isCommandNoun(doc, "tool") {
			t.Errorf("%+v: tool matched", doc)
		}
	}
}

// TestCatalogUsesTheInventoryNamespace: every schema kind and command id is
// under the inventory namespace a host mounts the catalog under.
func TestCatalogUsesTheInventoryNamespace(t *testing.T) {
	m := manifest()
	for _, s := range m.Schemas {
		if !strings.HasPrefix(s.Kind, Namespace+".") {
			t.Errorf("schema kind %s", s.Kind)
		}
	}
	for _, c := range m.Commands {
		if !strings.HasPrefix(c.ID, Namespace+".") {
			t.Errorf("command id %s", c.ID)
		}
	}
}
