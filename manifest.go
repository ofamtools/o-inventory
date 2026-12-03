package main

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/oden"
)

// The extension protocol (oden.AddExtension through ochazuke/cli): catalog
// prints the manifest, query the records, capabilities what it answers.
// Each row noun is a schema, kind inventory.NOUN, whose fields are its
// columns plus id and label; every verb on the command line is a command,
// inventory.NOUN.VERB, its history kind in Meta and Tags.

// schemaKind is a row noun's schema kind.
func schemaKind(noun string) string { return Namespace + "." + noun }

// fieldName is a column's field name in a schema and a record.
func fieldName(c Column) string { return strings.ReplaceAll(c.Title, " ", "-") }

func manifest() *oden.ExtManifest {
	m := &oden.ExtManifest{Name: "o-inventory", Version: Version}
	for _, noun := range rowNouns {
		fields := []oden.ExtField{{Name: "id", Type: "string", Required: true}, {Name: "label", Type: "string"}}
		var cols []string
		for _, c := range tables[noun].columns {
			fields = append(fields, oden.ExtField{Name: fieldName(c), Type: "string"})
			cols = append(cols, fieldName(c))
		}
		m.Schemas = append(m.Schemas, oden.ExtSchema{Kind: schemaKind(noun), Title: noun, Plural: noun + "s", Fields: fields,
			DefaultColumns: cols, SummaryField: "label", UniqueFields: []string{"id"}})
		for _, v := range rowVerbs() {
			m.Commands = append(m.Commands, oden.ExtCommand{ID: schemaKind(noun) + "." + v.Name, Description: v.Summary,
				Kinds: []string{schemaKind(noun)}, Tags: []string{v.History}, Meta: map[string]any{"history": v.History, "argv": []string{noun, v.Name}}})
		}
	}
	for _, v := range cmdVerbs {
		var params []oden.ExtField
		for _, b := range v.Bools {
			params = append(params, oden.ExtField{Name: b, Type: "boolean", Description: "the command's --" + b})
		}
		for _, n := range v.Valued {
			params = append(params, oden.ExtField{Name: n, Type: "string", Description: "the command's --" + n})
		}
		if v.Words != "" {
			params = append(params, oden.ExtField{Name: "words", Type: "string", Description: v.Words})
		}
		m.Commands = append(m.Commands, oden.ExtCommand{ID: Namespace + "." + v.Verb, Description: v.Summary, Params: params,
			Tags: []string{v.History}, Meta: map[string]any{"history": v.History, "command": v.Command, "argv": []string{Namespace, v.Verb}}})
	}
	for _, v := range []struct{ name, summary string }{
		{"lists", "every list's rows in one answer, JSON Lines {noun, id, label, cells}"},
		{"overview", "the latest snapshot as one tree: libs, root, tools, hosts, projects"},
	} {
		m.Commands = append(m.Commands, oden.ExtCommand{ID: Namespace + "." + v.name, Description: v.summary,
			Tags: []string{historyFetch}, Meta: map[string]any{"history": historyFetch, "argv": []string{Namespace, v.name}}})
	}
	for _, v := range dailyVerbs {
		m.Commands = append(m.Commands, oden.ExtCommand{ID: Namespace + ".daily." + v.Name, Description: v.Summary,
			Tags: []string{v.History}, Meta: map[string]any{"history": v.History, "argv": []string{"daily", v.Name}}})
	}
	return m
}

// query answers the latest snapshot's rows of a kind (inventory.NOUN or
// NOUN; every row noun's when empty) whose label holds the words.
func query(src *rowSource, kind string, words []string) (oden.ExtQueryResult, error) {
	nouns := rowNouns
	if kind != "" {
		noun := strings.TrimPrefix(kind, Namespace+".")
		if !slices.Contains(rowNouns, noun) {
			return oden.ExtQueryResult{}, fmt.Errorf("no kind %q (kinds: %s.NOUN, NOUN one of %s)", kind, Namespace, strings.Join(rowNouns, ", "))
		}
		nouns = []string{noun}
	}
	text := strings.ToLower(strings.Join(words, " "))
	var res oden.ExtQueryResult
	for _, noun := range nouns {
		rows, err := src.listed(noun)
		if err != nil {
			return oden.ExtQueryResult{}, err
		}
		for _, r := range rows {
			if text != "" && !strings.Contains(strings.ToLower(r.Label), text) {
				continue
			}
			fields := map[string]any{"id": r.ID, "label": r.Label}
			ro := map[string]bool{"id": true, "label": true}
			for i, c := range tables[noun].columns {
				if i < len(r.Cells) {
					fields[fieldName(c)] = r.Cells[i]
					ro[fieldName(c)] = true
				}
			}
			res.Items = append(res.Items, oden.ExtRecord{Kind: schemaKind(noun), ID: r.ID, Fields: fields, ReadOnly: ro})
		}
	}
	res.Total = len(res.Items)
	return res, nil
}
