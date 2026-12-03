package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tuiFixture is a TUI over a snapshot of n tool rows (o-t00 ...), with the
// user's settings.json when settings is set.
func tuiFixture(t *testing.T, n int, settings string) (*tuiApp, *driver) {
	t.Helper()
	home := t.TempDir()
	tool, err := smokeTool(home)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `{"id":"tool:o-t%02d","kind":"tool","name":"o-t%02d","version":"0.%d.0","bin":"~/bin/o-t%02d","catalog":true}`+"\n", i, i, i, i)
	}
	if err := os.WriteFile(filepath.Join(home, "hub", "inventory", Latest), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if settings != "" {
		dir := tool.ConfigDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newTUI(tool, loadConfig(tool.ConfigDir()))
	a.show(a.tabOf("tool"))
	return a, newDriver(a.shell(), 120, 30)
}

// TestMainTableView drives the tool list through the real keymap and
// renderer: the library's motions move and scroll the table it holds,
// enter opens the focused row's fields and a system fact refuses create.
func TestMainTableView(t *testing.T) {
	a, d := tuiFixture(t, 60, "")
	if f := d.frame(); !strings.Contains(f, "tool · 60 of 60 rows") || !strings.Contains(f, "o-t00") || !strings.Contains(f, "tab next list") {
		t.Fatalf("tool list:\n%s", f)
	}
	for _, step := range []struct {
		keys    []string
		id      string
		visible bool // the first row, o-t00, is drawn
	}{
		{[]string{"j", "j"}, "tool:o-t02", true},
		{[]string{"G"}, "tool:o-t59", false},
		{[]string{"g", "g"}, "tool:o-t00", true},
		{[]string{"ctrl+d"}, fmt.Sprintf("tool:o-t%02d", a.pageRows()/2), true},
	} {
		d.keys(step.keys...)
		r, _ := a.focused(a.tab())
		if drawn := strings.Contains(d.frame(), "o-t00"); r.ID != step.id || drawn != step.visible {
			t.Fatalf("%v: focused %s, want %s; o-t00 drawn %v, want %v\n%s", step.keys, r.ID, step.id, drawn, step.visible, d.frame())
		}
	}
	d.keys("enter")
	if f := d.frame(); d.sh.State.ActiveFrame().ID != modalDetail || !strings.Contains(f, "~/bin/o-t") {
		t.Fatalf("enter: %s\n%s", d.sh.State.ActiveFrame().ID, f)
	}
	d.keys("esc", "n")
	if f := d.frame(); len(d.sh.State.Modals) != 0 || !strings.Contains(f, "tool.create is unavailable: a system fact") {
		t.Fatalf("esc, n:\n%s", f)
	}
}

// TestHelpWindowMoves drives the ? window: the library's motions move and
// scroll it, and / filters it.
func TestHelpWindowMoves(t *testing.T) {
	a, d := tuiFixture(t, 3, "")
	d.keys("?")
	m := a.helpT
	if m == nil || !strings.Contains(d.frame(), "Help · keys active where you were") || !strings.Contains(d.frame(), "esc close help") {
		t.Fatalf("? did not open help with its footer:\n%s", d.frame())
	}
	command := m.Columns[0].Key
	for _, c := range m.Columns {
		if c.Title == "Command" {
			command = c.Key
		}
	}
	first := fmt.Sprint(m.Rows[0].Cells[command])
	last := m.FilteredCount() - 1
	if last < a.windowRows() {
		t.Fatalf("help has %d rows, too few to scroll %d", last+1, a.windowRows())
	}
	for _, step := range []struct {
		keys    []string
		sel     int
		visible bool // the first row is drawn
	}{
		{[]string{"j", "j"}, 2, true},
		{[]string{"G"}, last, false},
		{[]string{"g", "g"}, 0, true},
		{[]string{"ctrl+d"}, a.windowRows() / 2, true},
		{[]string{"ctrl+u"}, 0, true},
	} {
		d.keys(step.keys...)
		if drawn := strings.Contains(d.frame(), first); m.SelectedIdx != step.sel || drawn != step.visible {
			t.Fatalf("%v: selected %d, want %d; %q drawn %v, want %v\n%s", step.keys, m.SelectedIdx, step.sel, first, drawn, step.visible, d.frame())
		}
	}
	d.keys("/")
	d.typeText("reload")
	d.keys("enter")
	if f := d.frame(); m.FilteredCount() != 1 || !strings.Contains(f, "/reload") || d.sh.State.ActiveFrame().Mode != modeHelp {
		t.Fatalf("/ filter: %d rows, mode %s\n%s", m.FilteredCount(), d.sh.State.ActiveFrame().Mode, f)
	}
}

// Each setting, off: footer.hints drops the page's key footer, help.hints
// the help window's, tui.open-at-terminal keeps a bare o-inventory at a
// terminal on the command list. (On is the default the tests above use.)
func TestSettingsOff(t *testing.T) {
	a, d := tuiFixture(t, 3, `{"footer.hints": false, "help.hints": false, "tui.open-at-terminal": false}`)
	if f := d.frame(); strings.Contains(f, "tab next list") {
		t.Fatalf("footer.hints false:\n%s", f)
	}
	d.keys("?")
	if f := d.frame(); !strings.Contains(f, "Help · keys") || strings.Contains(f, "esc close help") {
		t.Fatalf("help.hints false:\n%s", f)
	}
	terminal := func() bool { return true }
	a.t.Terminal = terminal
	if a.t.opensTUI(loadConfig(a.t.ConfigDir()), nil) {
		t.Fatal("tui.open-at-terminal false opens the TUI")
	}
	on, _ := tuiFixture(t, 1, "")
	on.t.Terminal = terminal
	if !on.t.opensTUI(loadConfig(on.t.ConfigDir()), nil) || on.t.opensTUI(loadConfig(on.t.ConfigDir()), []string{"--x"}) {
		t.Fatal("tui.open-at-terminal true: a bare call at a terminal opens the TUI, a word does not")
	}
}

// TestBindingCheck: the embedded rows and the library's name known
// commands and collide nowhere (binding check exits 0), and every list
// noun's rows apply where its table has the focus.
func TestBindingCheck(t *testing.T) {
	f := newFixture(t)
	out, err := f.run("binding", "check", "--json")
	if err != nil || !strings.Contains(out, `"errors": 0`) {
		t.Fatalf("binding check: %v\n%s", err, out)
	}
	a, d := tuiFixture(t, 2, "")
	d.keys("v")
	if a.detail == nil || d.sh.State.ActiveFrame().ID != modalDetail {
		t.Fatalf("tool scope v (tool.show) did not show the row:\n%s", d.frame())
	}
}
