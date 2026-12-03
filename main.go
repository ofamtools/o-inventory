// Command o-inventory is the family's derived inventory and changelog: it
// reads every o-* tool on PATH (and mtm) through its catalog answer, nabe's
// registry, o-proj's store and the hub links, and writes one JSON Lines
// snapshot per change under $HOME/hub/inventory. Nothing in it is hand-written:
// a wrong fact is fixed in the tool it came from.
//
//	o-inventory snapshot [--commit] [--quiet]     collect; write a snapshot when it differs
//	o-inventory diff [A] [B] [--jsonl] [--all]     changes between two snapshots
//	o-inventory changelog [--repo X] [--write-repos] [--commit] [--quiet]
//	o-inventory check                              drift; non-zero exit when anything is wrong
//	o-inventory overview [--json]                  the latest snapshot as one tree
//	o-inventory hook install [REPO|--all]          the post-commit hook
//	o-inventory daily plist|install|uninstall|status|run   the launchd job
//	o-inventory repos                              the family repos (repos.json)
//	o-inventory errors [--jsonl P] [--md P] ROOT [PATTERN...]   a module's error sites
//	o-inventory NOUN list|show                     rows of the latest snapshot
//	o-inventory lists                              every noun's rows, JSON Lines
//	o-inventory catalog                            the nouns and verbs, for a host (nabe)
//
// Each of those commands is also a verb: inventory record|diff|merge|check|
// install|inspect|export (verbs.go); the command words keep working.
//
// o abbreviates, so o inv ARGS and o inventory ARGS both run it.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	ocli "ofam.dev/ochazuke/cli"
	"ofam.dev/ochazuke/core"
	"ofam.dev/oden"
)

// Tool is one invocation's world: streams, environment and home. Every
// path the tool reads or writes is derived from Env and Home, so a test
// points it at a temporary tree.
type Tool struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Env            []string
	Home, Cwd      string
	Prog           string // "o inventory" under o, else "o-inventory"; messages only
	UID            int    // the launchd gui/UID domain of the daily job

	Now func() time.Time // time.Now unless a test sets the clock

	ReadSnapshot func(path string) ([]Row, error) // readRows unless a test counts the reads

	// Terminal reports whether the streams are a terminal (the TUI can
	// run); nil reads stdin and stdout.
	Terminal func() bool
}

func main() {
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = filepath.Abs(home)
	}
	cwd, cwdErr := os.Getwd()
	if err == nil {
		err = cwdErr
	}
	prog := "o-inventory"
	if parent := os.Getenv(oden.EnvParent); parent != "" {
		prog = parent + " inventory"
	}
	if err != nil {
		os.Exit(oden.Report(os.Stderr, prog, err))
	}
	t := &Tool{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Env: os.Environ(), Home: home, Cwd: cwd, Prog: prog, UID: os.Getuid(), Now: time.Now}
	os.Exit(oden.Report(os.Stderr, t.Prog, t.Main(context.Background(), os.Args[1:])))
}

// Main runs one command: an operation (snapshot, diff, ...), a row noun's
// verb, the main noun's, or one the library's shell gives every app
// (binding, inspect, catalog, query, capabilities, config, version, smoke,
// help).
func (t *Tool) Main(ctx context.Context, args []string) error {
	return t.app(args).Run(ctx)
}

// app is the oden app: ochazuke/cli's shell (NewApp) with this tool's
// commands added. A row noun the shell already names (binding) joins the
// shell's group (mergeGroup).
func (t *Tool) app(args []string) *oden.App {
	src := newRowSource(t)
	var app *oden.App
	info := ocli.AppInfo{
		Name:         "o-inventory",
		Version:      Version,
		Summary:      Summary,
		Modes:        func() []core.Mode { return modes },
		Bindings:     func() []core.Binding { return t.keyBindings() },
		Specs:        commandSpecs,
		ExportConfig: t.exportConfig,
		RunTUI:       func(ctx context.Context, rest []string) error { return t.runTUI(app, rest) },
		RunSmoke:     func(out io.Writer, dump bool) error { return runSmoke(out, dump) },
		Manifest:     manifest(),
		Capabilities: &oden.Capabilities{Name: "o-inventory", Version: Version, Summary: Summary, Capabilities: []string{"query", "catalog", "tui"}},
		Query: func(_ context.Context, kind string, rest []string) (oden.ExtQueryResult, error) {
			return query(src, kind, rest)
		},
	}
	app = ocli.NewApp(info, args, oden.WithStdio(t.Stdin, t.Stdout, t.Stderr), oden.WithEnv(t.Env))
	own := append(t.commands(), t.mainCommand(src))
	shell := app.Catalog() // the library shell's commands, before this tool's
	named := map[string]bool{}
	for i, c := range own {
		named[c.Name] = true
		if src.things[c.Name] != nil { // a command for a noun of one thing (daily) takes its verbs too
			mergeGroup(&own[i], t.nounCommand(src, c.Name))
		}
	}
	for _, noun := range rowNouns {
		if e := shell.Lookup(noun); e != nil && e.Kind == oden.KindInline && e.Command != nil && e.Command.Children != nil {
			mergeGroup(e.Command, t.nounCommand(src, noun))
			continue
		}
		own = append(own, t.nounCommand(src, noun))
		named[noun] = true
	}
	// The main noun's verbs are words of their own (o-inventory record is
	// inventory record, lists is inventory lists) where no command has the
	// word.
	for _, v := range t.mainVerbs(src) {
		if shell.Lookup(v.Name) == nil && !named[v.Name] {
			own = append(own, t.verbCommand(v))
		}
	}
	app.Add(own...)
	return app
}

// Summary is what o-inventory is, for help and capabilities.
const Summary = "The o-family's derived inventory and changelog"

// mergeGroup adds c's children to group, a group the library's shell
// gives every app (binding) or a command of this tool's (daily): each under its name when the group does not
// have it, else under its first free alias (a row noun's list is its rows).
func mergeGroup(group *oden.Command, c oden.Command) {
	taken := map[string]bool{}
	for _, k := range group.Children {
		taken[k.Name] = true
		for _, a := range k.Aliases {
			taken[a] = true
		}
	}
	for _, k := range c.Children {
		var free []string
		for _, name := range append([]string{k.Name}, k.Aliases...) {
			if !taken[name] {
				free = append(free, name)
			}
		}
		if len(free) == 0 {
			continue
		}
		k.Name, k.Aliases = free[0], free[1:]
		for _, n := range free {
			taken[n] = true
		}
		group.Children = append(group.Children, k)
	}
}

// getenv is a variable of t.Env, "" when unset.
func (t *Tool) getenv(key string) string {
	for i := len(t.Env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(t.Env[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

func (t *Tool) now() time.Time {
	if t.Now == nil {
		return time.Now()
	}
	return t.Now()
}

// Hub is the hub repository: $O_INV_HUB, else $HOME/hub.
func (t *Tool) Hub() string {
	if v := t.getenv("O_INV_HUB"); v != "" {
		return v
	}
	return filepath.Join(t.Home, "hub")
}

// InventoryDir holds the snapshots.
func (t *Tool) InventoryDir() string { return filepath.Join(t.Hub(), "inventory") }

// RegistryDir is nabe's registry: $XDG_DATA_HOME/nabe/catalogs, else
// ~/.local/share/nabe/catalogs.
func (t *Tool) RegistryDir() string {
	base := t.getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(t.Home, ".local", "share")
	}
	return filepath.Join(base, "nabe", "catalogs")
}

// ConfigDir is $XDG_CONFIG_HOME/o-inventory, else ~/.config/o-inventory.
func (t *Tool) ConfigDir() string {
	base := t.getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(t.Home, ".config")
	}
	return filepath.Join(base, "o-inventory")
}

// tilde is path with the home directory spelled ~.
func (t *Tool) tilde(path string) string {
	if path == t.Home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, t.Home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return path
}

// untilde is the absolute path a tilde path names.
func (t *Tool) untilde(path string) string {
	if path == "~" {
		return t.Home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(t.Home, rest)
	}
	return path
}

// say prints a progress line unless quiet.
func say(w io.Writer, quiet bool, format string, args ...any) {
	if !quiet {
		fmt.Fprintf(w, format+"\n", args...)
	}
}
