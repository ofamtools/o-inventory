package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// tableFixture is a world with a row of every list noun: two snapshots,
// so there is a change row too.
func tableFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.libs()
	f.storyTool(storyState, map[string]string{"chrome/wide": `{"skip":"gap: the footer cuts at 80"}`})
	f.mtmTool(mtmCatalog(true), storeTables("1"))
	f.mustRun("snapshot")
	f.tool("o-alpha", alphaCatalog("grep"))
	f.clock = f.clock.Add(60e9)
	f.mustRun("snapshot")
	return f
}

// Every list noun's schema in the catalog has its columns as fields, the
// ones table.go gives it, in order, after id and label.
func TestCatalogDeclaresEveryListNounsColumns(t *testing.T) {
	f := newFixture(t)
	var doc struct {
		Schemas []struct {
			Kind           string   `json:"kind"`
			DefaultColumns []string `json:"defaultColumns"`
		} `json:"schemas"`
	}
	if err := json.Unmarshal([]byte(f.mustRun("catalog")), &doc); err != nil {
		t.Fatal(err)
	}
	declared := map[string][]string{}
	for _, s := range doc.Schemas {
		declared[s.Kind] = s.DefaultColumns
	}
	for _, noun := range rowNouns {
		tb, ok := tables[noun]
		if !ok {
			t.Errorf("%s has no table", noun)
			continue
		}
		var want []string
		for _, c := range tb.columns {
			want = append(want, fieldName(c))
		}
		if !slices.Equal(declared["inventory."+noun], want) {
			t.Errorf("%s columns %v, want %v", noun, declared["inventory."+noun], want)
		}
	}
	for _, noun := range []string{"inventory", "daily"} {
		if declared["inventory."+noun] != nil {
			t.Errorf("%s declares columns %v", noun, declared["inventory."+noun])
		}
	}
}

// Every row carries one cell per column of its noun, in a list and in the
// state, and the cells read the row's fields.
func TestEveryRowCarriesItsCells(t *testing.T) {
	f := tableFixture(t)
	first := map[string][]string{}
	for _, noun := range rowNouns {
		var rows []ListRow
		// rows is every noun's list (binding list is the library's key rows).
		if err := json.Unmarshal([]byte(f.mustRun(noun, "rows")), &rows); err != nil {
			t.Fatal(noun, err)
		}
		if len(rows) == 0 {
			t.Errorf("no %s rows", noun)
		}
		for _, r := range rows {
			if len(r.Cells) != len(tables[noun].columns) || r.Cells[0] == "" {
				t.Errorf("%s cells %q for %d columns", r.ID, r.Cells, len(tables[noun].columns))
			}
		}
		if len(rows) > 0 {
			first[noun] = rows[0].Cells
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(f.mustRun("lists")), "\n") {
		var r struct {
			Noun  string   `json:"noun"`
			ID    string   `json:"id"`
			Cells []string `json:"cells"`
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if len(r.Cells) != len(tables[r.Noun].columns) {
			t.Errorf("state %s cells %q", r.ID, r.Cells)
		}
	}
	for noun, want := range map[string][]string{
		"tool":    {"mtm", "v1", "", "", "yes", "root"},
		"page":    {"o-alpha", "main", "Main"},
		"project": {"alpha", "o-proj", "open", "yes", "~/proj/alpha"},
		"story":   {"chrome/wide", "chrome", "wide footer", "gap: the footer cuts at 80"},
		"table":   {"mtm", "history", "history", "seq", "1", "yes"},
		"change":  {"added", "verb", "verb:o-alpha/skill.grep", "", "2026-10-24T20:11:00Z"},
	} {
		if !slices.Equal(first[noun], want) {
			t.Errorf("%s first cells %q, want %q", noun, first[noun], want)
		}
	}
}

// run list is the snapshots written, newest first, each with its row count
// and the diff counts from the one before; run show finds one by stamp.
func TestRunRowsAreTheSnapshotsWritten(t *testing.T) {
	f := tableFixture(t)
	f.mustRun("snapshot") // no change: no snapshot, no run
	var runs []ListRow
	if err := json.Unmarshal([]byte(f.mustRun("job", "list")), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != "job:20261024T201100Z" || runs[1].ID != "job:20261024T201000Z" {
		t.Fatalf("runs %+v", runs)
	}
	rows := len(f.latest()) // the second run added one verb row
	first, second := runs[1].Cells, runs[0].Cells
	if want := []string{"2026-10-24T20:10:00Z", strconv.Itoa(rows - 1), strconv.Itoa(rows - 1), strconv.Itoa(rows - 1), "0", "0"}; !slices.Equal(first, want) {
		t.Errorf("first run cells %q, want %q", first, want)
	}
	if want := []string{"2026-10-24T20:11:00Z", strconv.Itoa(rows), "1", "1", "0", "0"}; !slices.Equal(second, want) {
		t.Errorf("second run cells %q, want %q", second, want)
	}
	var row Row
	if err := json.Unmarshal([]byte(f.mustRun("job", "show", "20261024T201000Z")), &row); err != nil || row.ID() != "job:20261024T201000Z" {
		t.Fatalf("run show: %v %v", err, row)
	}
	if err := json.Unmarshal([]byte(f.mustRun("job", "show", "--target", "job:20261024T201100Z")), &row); err != nil || row.Str("stamp") != "20261024T201100Z" {
		t.Fatalf("run show --target: %v %v", err, row)
	}
}
