package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"ofam.dev/oden"
)

// The row nouns: one noun per row kind a host lists (rowNouns), each with
// list (rows of the latest snapshot), show (one row by ENTRY or --target
// ID) and get (the list item of one row), and the main noun's lists and
// overview. A list row is {id, label, data: the row, cells}; change rows
// are the diff of the previous snapshot and the latest; job rows are the
// snapshots written (runs.go). The verbs a read-only system fact cannot
// take (create, edit, set, delete, archive) keep their names and say so.

// rowNouns are the row kinds the tool lists.
var rowNouns = []string{"lib", "dep", "tool", "noun", "verb", "binding", "page", "host", "project", "story", "edge", "table", "change", "job"}

// factVerbs are the standard verbs a row noun keeps from ochazuke v0 that a
// system fact cannot take: each answers that it is unavailable.
var factVerbs = []string{"create", "edit", "set", "delete", "archive"}

// ListRow is one element of a list.
type ListRow struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Data  Row    `json:"data"`
	// Cells are the row's table cells, one per column its noun declares
	// (table.go).
	Cells []string `json:"cells,omitempty"`
}

// listItem is a row as get answers it: {id, label, data}.
type listItem struct {
	Data  Row    `json:"data"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

// label is how a list shows a row.
func label(r Row) string {
	tool, noun := r.Str("tool"), r.Str("noun")
	switch r.Kind() {
	case "lib":
		s := strings.TrimSpace(r.Str("name") + " " + r.Str("commit"))
		if v := r.Str("version"); v != "" && v != r.Str("commit") {
			s += " " + v
		}
		if r["dirty"] == true {
			s += ", dirty"
		}
		return s
	case "dep":
		s := r.Str("tool") + " → " + r.Str("lib") + " " + r.Str("mode")
		if v := r.Str("replace"); v != "" {
			return s + " " + v
		}
		return strings.TrimSpace(s + " " + r.Str("version"))
	case "tool":
		s := r.Str("name")
		if v := r.Str("version"); v != "" {
			s += " " + v
		}
		if src := strings.TrimSpace(r.Str("repo") + " " + r.Str("commit")); src != "" {
			s += " (" + src + ")"
		}
		switch {
		case r.Str("alias") != "":
			s += ", alias of " + r.Str("alias")
		case r["catalog"] != true:
			s += ", no catalog"
		}
		if r["reachable"] == false {
			s += ", not reachable through o"
		}
		if r["root"] == true {
			s += ", root"
		}
		return s
	case "noun":
		return tool + " " + noun
	case "verb":
		return tool + " " + noun + " " + r.Str("verb")
	case "binding":
		keys := r.Str("keys")
		if keys == "" {
			keys = "<" + r.Str("pattern") + ">"
		}
		return keys + " in " + tool + " " + modeName(r.Str("mode")) + " → " + r.Str("request")
	case "page":
		return tool + " " + r.Str("page") + ": " + r.Str("title")
	case "host":
		return "nabe " + r.Str("name") + " → " + r.Str("bin")
	case "project":
		s := r.Str("name")
		if o := r.Str("origin"); o != "" {
			s += " (" + o + ")"
		}
		return strings.TrimSpace(s + " " + r.Str("path"))
	case "story":
		s := strings.TrimPrefix(r.ID(), "story:") + ": " + r.Str("name")
		if skip := r.Str("skip"); skip != "" {
			s += " (skipped: " + skip + ")"
		}
		return s
	case "edge":
		return r.Str("from") + " → " + r.Str("to") + " via " + r.Str("via")
	case "table":
		s := r.Str("tool") + " " + r.Str("name") + " (" + r.Str("owner") + ", key " + r.Str("key") + ", v" + canon(r["version"])
		if r["appendOnly"] == true {
			s += ", append-only"
		}
		return s + ")"
	case "job":
		return fmt.Sprintf("%s: %s rows, %s changes", r.Str("stamp"), number(r["rows"]), number(r["changes"]))
	case "change":
		if l := r.Str("line"); l != "" {
			return l
		}
		return r.Str("verb") + " " + r.Str("row")
	}
	return r.ID()
}

// inventoryRows are the latest snapshot's rows plus its change rows (the
// diff from the snapshot before it), by kind; the run rows are read on
// their own (runRows), only when asked for.
func (t *Tool) inventoryRows() (map[string][]Row, error) {
	out := map[string][]Row{}
	rows, err := readRows(filepath.Join(t.InventoryDir(), Latest))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Kind()] = append(out[r.Kind()], r)
	}
	stamps, err := t.snapshots()
	if err != nil || len(stamps) == 0 {
		return out, err
	}
	prev, cur, stamp, err := t.DiffArgs(nil)
	if err != nil {
		return nil, err
	}
	for _, c := range Diff(prev, cur, false) {
		out["change"] = append(out["change"], t.changeRowLine(stamp, c, cur, prev))
	}
	return out, nil
}

// rowSource reads the rows once per invocation: the latest snapshot's
// nouns, and the job rows too only when a job verb asks (they read every
// snapshot, so a list of another noun does not pay for them).
type rowSource struct {
	t        *Tool
	cache    map[string][]Row
	runsRead bool
	// things are the nouns of one thing, read when asked (daily: the
	// launchd job, its props as the row's fields).
	things map[string]func() (Row, error)
}

func newRowSource(t *Tool) *rowSource {
	return &rowSource{t: t, things: map[string]func() (Row, error){dailyNoun: t.dailyThing}}
}

func (s *rowSource) load(runs bool) (map[string][]Row, error) {
	if s.cache != nil && (s.runsRead || !runs) {
		return s.cache, nil
	}
	rows := s.cache
	if rows == nil {
		var err error
		if rows, err = s.t.inventoryRows(); err != nil {
			return nil, err
		}
	}
	if runs {
		var err error
		if rows["job"], err = s.t.runRows(); err != nil {
			return nil, err
		}
		s.runsRead = true
	}
	s.cache = rows
	return rows, nil
}

// rows are noun's rows.
func (s *rowSource) rows(noun string) ([]Row, error) {
	if thing := s.things[noun]; thing != nil {
		row, err := thing()
		if err != nil {
			return nil, err
		}
		return []Row{row}, nil
	}
	m, err := s.load(noun == "job")
	if err != nil {
		return nil, err
	}
	return m[noun], nil
}

// listed are noun's list rows.
func (s *rowSource) listed(noun string) ([]ListRow, error) {
	rows, err := s.rows(noun)
	if err != nil {
		return nil, err
	}
	out := make([]ListRow, len(rows))
	for i, row := range rows {
		out[i] = ListRow{ID: row.ID(), Label: label(row), Data: row, Cells: cellsOf(noun, row)}
	}
	return out, nil
}

// find is the one row of noun an entry names: its id, its id without the
// NOUN: prefix, or its label; with no entry, a noun of one thing's row.
func (s *rowSource) find(noun, entry string) (Row, error) {
	rows, err := s.rows(noun)
	if err != nil {
		return nil, err
	}
	if entry == "" && s.things[noun] != nil {
		return rows[0], nil
	}
	var matches []Row
	for _, row := range rows {
		if row.ID() == entry || row.ID() == noun+":"+entry || label(row) == entry {
			matches = append(matches, row)
		}
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("%d %s rows match %q", len(matches), noun, entry)
	}
	return matches[0], nil
}

// stateRows are every list's rows as the state answers them: JSON Lines
// {noun, id, label, cells}.
func (s *rowSource) stateRows() (Lines, error) {
	rows, err := s.load(true)
	if err != nil {
		return nil, err
	}
	var out Lines
	for _, noun := range rowNouns {
		for _, row := range rows[noun] {
			out = append(out, StateRow{Noun: noun, ID: row.ID(), Label: label(row), Cells: cellsOf(noun, row)})
		}
	}
	return out, nil
}

// rowEntry is the row a show, get or yank names: --target ID, else the
// first word.
func (s *rowSource) rowEntry(noun string, a verbArgs) (string, error) {
	if id := a.str("target"); id != "" {
		return id, nil
	}
	if e := a.str("entry"); e != "" {
		return e, nil
	}
	if w := a.words(); len(w) > 0 {
		return w[0], nil
	}
	if s.things[noun] != nil {
		return "", nil
	}
	return "", fmt.Errorf("%s show needs ENTRY (an id or label from %s list) or --target ID", noun, noun)
}

// nounVerb is one verb of a row noun: its summary and what it answers.
type nounVerb struct {
	Name, Summary, History string
	Aliases                []string
	Run                    func(s *rowSource, noun string, a verbArgs) (any, error)
}

// rowVerbs are the verbs every row noun has. list's alias rows is the word
// a group the library already owns (binding) reaches the list by.
func rowVerbs() []nounVerb {
	out := []nounVerb{
		{Name: "list", Aliases: []string{"rows"}, History: historyFetch,
			Summary: "the latest snapshot's rows: {id, label, data: the row, cells} (--format table draws the columns)",
			Run:     func(s *rowSource, noun string, _ verbArgs) (any, error) { return s.listed(noun) }},
		{Name: "show", History: historyFetch, Summary: "one row: ENTRY (an id or label) or --target ID",
			Run: func(s *rowSource, noun string, a verbArgs) (any, error) {
				entry, err := s.rowEntry(noun, a)
				if err != nil {
					return nil, err
				}
				return s.find(noun, entry)
			}},
		{Name: "get", History: historyFetch, Summary: "one row as its list item: {id, label, data}",
			Run: func(s *rowSource, noun string, a verbArgs) (any, error) {
				entry, err := s.rowEntry(noun, a)
				if err != nil {
					return nil, err
				}
				row, err := s.find(noun, entry)
				if err != nil {
					return nil, err
				}
				return listItem{ID: row.ID(), Label: label(row), Data: row}, nil
			}},
		{Name: "yank", History: historyFetch, Summary: "one row's label, the text a host copies",
			Run: func(s *rowSource, noun string, a verbArgs) (any, error) {
				entry, err := s.rowEntry(noun, a)
				if err != nil {
					return nil, err
				}
				row, err := s.find(noun, entry)
				if err != nil {
					return nil, err
				}
				return label(row), nil
			}},
		{Name: "history", History: historyFetch, Summary: "one row's history: always empty, a row is a system fact recorded by snapshots",
			Run: func(s *rowSource, noun string, a verbArgs) (any, error) {
				entry, err := s.rowEntry(noun, a)
				if err != nil {
					return nil, err
				}
				if _, err := s.find(noun, entry); err != nil {
					return nil, err
				}
				return []any{}, nil
			}},
	}
	for _, v := range factVerbs {
		out = append(out, nounVerb{Name: v, History: historyChange, Summary: "unavailable: a row is a system fact",
			Run: func(_ *rowSource, noun string, _ verbArgs) (any, error) {
				return nil, fmt.Errorf("%s.%s is unavailable: a system fact", noun, v)
			}})
	}
	return out
}

// thingVerbs are the standard verbs a noun of one thing also kept from
// ochazuke v0: each answers that it is unavailable.
var thingVerbs = []string{"watch"}

// nounVerbs are noun's verbs: rowVerbs, and thingVerbs for a noun of one
// thing.
func (s *rowSource) nounVerbs(noun string) []nounVerb {
	out := rowVerbs()
	if s.things[noun] != nil {
		for _, v := range thingVerbs {
			out = append(out, nounVerb{Name: v, History: historyFetch, Summary: "unavailable: a system fact",
				Run: func(_ *rowSource, noun string, _ verbArgs) (any, error) {
					return nil, fmt.Errorf("%s.%s is unavailable: a system fact", noun, v)
				}})
		}
	}
	return out
}

// nounCommand is a row noun's command group, one child per verb.
func (t *Tool) nounCommand(src *rowSource, noun string) oden.Command {
	var kids []oden.Command
	for _, v := range src.nounVerbs(noun) {
		kids = append(kids, oden.Command{Name: v.Name, Aliases: v.Aliases, Summary: v.Summary, Usage: "[ENTRY] [--target ID] [--format json|table]",
			Run: func(ctx context.Context, args []string) error {
				a, err := parseVerbArgs(args, nil)
				if err != nil {
					return err
				}
				out, err := v.Run(src, noun, a)
				if err != nil {
					return err
				}
				return t.printResult(out, a, noun)
			}})
	}
	return oden.Command{Name: noun, Summary: "the " + noun + " rows of the latest snapshot", Children: kids}
}
