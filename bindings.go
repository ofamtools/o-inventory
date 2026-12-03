package main

import (
	_ "embed"
	"slices"
	"strings"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
)

// bindings.json holds o-inventory's own key rows as data: the page's, the
// filter line's, the detail and help windows', and each list noun's (scope
// NOUN). The library's rows are added to them here: its standard motions in
// every mode that moves a table, and its filter trait's rows (/ and
// friends) where a table has the focus.

//go:embed bindings.json
var bindingsJSON []byte

// The TUI's modes: the page, the page's filter line, the detail window, the
// help window and its filter line.
const (
	modeNormal     = "normal"
	modeFilter     = "filter"
	modeDetail     = "detail"
	modeHelp       = "help"
	modeHelpFilter = "help-filter"
)

var modes = []core.Mode{{Name: modeNormal}, {Name: modeFilter}, {Name: modeDetail}, {Name: modeHelp}, {Name: modeHelpFilter}}

// unusedMotions are standard motions a table has no use for: they would
// only shadow the list nouns' keys (w, b, e) in the footer and help.
var unusedMotions = []string{"motion.word.next", "motion.word.prev", "motion.word.end", "motion.group.next", "motion.group.prev",
	"motion.left", "motion.right", "motion.start", "motion.end", "motion.block.next", "motion.block.prev"}

// standardMotions are the library's motion rows for mode, less unusedMotions.
func standardMotions(mode string) []core.Binding {
	var out []core.Binding
	for _, b := range core.StandardBindings(mode) {
		if !slices.Contains(unusedMotions, b.Command) {
			out = append(out, b)
		}
	}
	return out
}

// defaultBindings are the embedded rows, then the library's. The file is
// embedded, so a row that does not parse is a build error (TestBindingCheck).
func defaultBindings() []core.Binding {
	out, err := config.LoadBindings(bindingsJSON)
	if err != nil {
		panic("bindings.json: " + err.Error())
	}
	for _, mode := range []string{modeNormal, modeDetail, modeHelp} {
		out = append(out, standardMotions(mode)...)
	}
	out = append(out, traits.DefaultTraitBindings(modeNormal, traits.TraitFilter)...)
	return append(out, traits.DefaultTraitBindings(modeHelp, traits.TraitFilter)...)
}

// commandSpecs are every command a row can name: the page's, the windows',
// and each list's verbs (tuiTabs), so binding check knows them all.
func commandSpecs() []core.CommandSpec {
	user := func(id, desc string) core.CommandSpec {
		return core.CommandSpec{ID: id, Description: desc, Tags: []string{"user"}}
	}
	internal := func(id, desc string) core.CommandSpec { return core.CommandSpec{ID: id, Description: desc} }
	specs := []core.CommandSpec{
		user("noun.next", "Show the next list"),
		user("noun.prev", "Show the previous list"),
		user("row.show", "Show the focused row's fields"),
		user("list.reload", "Read the latest snapshot again"),
		user("help.open", "Show the keys active here"),
		user("app.close", "Quit"),
		user("filter.start", "Filter the rows"),
		user("filter.clear", "Clear the filter"),
		internal("filter.insert", "Type into the filter"),
		internal("filter.backspace", "Delete the last filter character"),
		internal("filter.accept", "Keep the filter and return to the table"),
		internal("filter.cancel", "Clear the filter and return to the table"),
		internal("detail.close", "Close the row's fields"),
		internal("help.close", "Close help"),
		internal("help.filter.insert", "Type into the help filter"),
		internal("help.filter.backspace", "Delete the last help filter character"),
		internal("help.filter.accept", "Keep the help filter"),
		internal("help.filter.cancel", "Clear the help filter"),
	}
	for _, tab := range tuiTabs() {
		for _, v := range tab.Verbs {
			specs = append(specs, user(tab.Noun+"."+v.Name, strings.ToUpper(v.Desc[:1])+v.Desc[1:]))
		}
	}
	return specs
}
