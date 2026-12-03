package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"ofam.dev/oden"
)

// cmdVerb is a CLI command that is also a verb of the main noun: one table,
// one handler. The verb builds the command's own words from its parameters
// (a boolean option when true, a valued one when given, the free words last)
// and runs the command against a copy of the tool whose stdout is captured,
// so the command and the verb cannot differ. The verb names are the
// lexicon's action words (a command named for a noun, such as snapshot, has
// the action that makes one); the command words keep working.
type cmdVerb struct {
	Verb, Command string
	Prefix        []string // words the command takes first (hook install)
	Summary       string
	History       string
	Bools, Valued []string
	Words         string // what the free words are; "" for none
}

var cmdVerbs = []cmdVerb{
	{Verb: "record", Command: "snapshot", Summary: "collect every source and write a snapshot when a compared field differs (command snapshot)", History: historyChange, Bools: []string{"commit", "quiet"}},
	{Verb: "diff", Command: "diff", Summary: "the changes between snapshots A and B (stamps, latest or paths; default the previous and the latest)", History: historyFetch, Bools: []string{"jsonl", "all"}, Words: "snapshot stamps or paths: A [B]"},
	{Verb: "merge", Command: "changelog", Summary: "merge the snapshots' entries into the hub CHANGELOG.md; repo prints one repo's; write-repos also writes each repo's, never committed (command changelog)", History: historyChange, Bools: []string{"write-repos", "commit", "quiet"}, Valued: []string{"repo"}},
	{Verb: "check", Command: "check", Summary: "drift: tools without a catalog, stale or missing hosts, missing project trees, repos without the hook; fails when anything is wrong", History: historyFetch, Bools: []string{"jsonl"}},
	{Verb: "export", Command: "repos", Summary: "the family repos config (repos.json, seeded from the hub's o links on first use) as JSON (command repos)", History: historyFetch},
	{Verb: "install", Command: "hook", Prefix: []string{"install"}, Summary: "install the post-commit hook in a repo, or in every family repo with all (command hook install)", History: historyChange, Bools: []string{"all"}, Words: "the repo to install the hook in"},
	{Verb: "inspect", Command: "errors", Summary: "every error site of a Go module with its function, verb, conditions and a heuristic class; Markdown, or jsonl and md write files (command errors)", History: historyFetch, Valued: []string{"jsonl", "md"}, Words: "the module root, then name patterns: ROOT [PATTERN...]"},
}

// argv is the command line a verb's arguments stand for.
func (v cmdVerb) argv(a verbArgs) []string {
	out := append([]string(nil), v.Prefix...)
	for _, b := range v.Bools {
		if a.on(b) {
			out = append(out, "--"+b)
		}
	}
	for _, name := range v.Valued {
		if s := a.str(name); s != "" {
			out = append(out, "--"+name+"="+s)
		}
	}
	return append(out, a.words()...)
}

// usage is the verb's synopsis for its --help.
func (v cmdVerb) usage() string {
	var parts []string
	for _, b := range v.Bools {
		parts = append(parts, "[--"+b+"]")
	}
	for _, n := range v.Valued {
		parts = append(parts, "[--"+n+" VALUE]")
	}
	if v.Words != "" {
		parts = append(parts, "[WORDS...]")
	}
	return strings.Join(append(parts, "[--json ARGS]"), " ")
}

// runCommand runs the named command of this tool with its stdout captured.
func (t *Tool) runCommand(ctx context.Context, name string, argv []string) (Lines, error) {
	var buf bytes.Buffer
	tt := *t
	tt.Stdout = &buf
	var run func(context.Context, []string) error
	for _, c := range tt.commands() {
		if c.Name == name {
			run = c.Run
		}
	}
	if run == nil {
		return nil, fmt.Errorf("no command %q", name)
	}
	err := run(ctx, argv)
	out := textLines(buf.String())
	if err != nil && len(out) > 0 {
		// The command printed its lines; the verb answers them in the
		// error, with the command's exit code (oden.Report prints an
		// ExitError's cause only when it has one).
		err = &oden.ExitError{Code: oden.ExitCode(err), Err: fmt.Errorf("%s\n%w", strings.Join(lineStrings(out), "\n"), errors.New(err.Error()))}
	}
	return out, err
}

func lineStrings(l Lines) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = fmt.Sprint(x)
	}
	return out
}

// mainVerb is one verb of the main noun (inventory): the command verbs, and
// lists and overview.
type mainVerb struct {
	Name, Summary, Usage, History string
	Bools                         []string
	Run                           func(ctx context.Context, a verbArgs) (any, error)
}

// mainVerbs are the main noun's verbs, in cmdVerbs order, then lists and
// overview.
func (t *Tool) mainVerbs(src *rowSource) []mainVerb {
	var out []mainVerb
	for _, v := range cmdVerbs {
		out = append(out, mainVerb{Name: v.Verb, Summary: v.Summary, Usage: v.usage(), History: v.History, Bools: v.Bools,
			Run: func(ctx context.Context, a verbArgs) (any, error) { return t.runCommand(ctx, v.Command, v.argv(a)) }})
	}
	return append(out,
		mainVerb{Name: "lists", History: historyFetch, Usage: "",
			Summary: "every list's rows in one answer, JSON Lines {noun, id, label, cells} for " + strings.Join(rowNouns, ", ") + " (the catalog's state source)",
			Run:     func(context.Context, verbArgs) (any, error) { return src.stateRows() }},
		mainVerb{Name: "overview", History: historyFetch, Usage: "[--json ARGS]",
			Summary: "the latest snapshot as one tree: libs, root, tools, hosts, projects (json: the tree as data)",
			Run: func(_ context.Context, a verbArgs) (any, error) {
				ov, err := t.Overview()
				if err != nil {
					return nil, err
				}
				if a.on("json") {
					return ov, nil
				}
				return textLines(ov.Text()), nil
			}},
	)
}

// verbCommand is a main verb as an oden command.
func (t *Tool) verbCommand(v mainVerb) oden.Command {
	return oden.Command{Name: v.Name, Summary: v.Summary, Usage: v.Usage, Run: func(ctx context.Context, args []string) error {
		a, err := parseVerbArgs(args, v.Bools)
		if err != nil {
			return err
		}
		out, err := v.Run(ctx, a)
		if err != nil {
			return err
		}
		return t.printResult(out, a, "")
	}}
}

// mainCommand is the main noun: `o-inventory inventory VERB`.
func (t *Tool) mainCommand(src *rowSource) oden.Command {
	var kids []oden.Command
	for _, v := range t.mainVerbs(src) {
		kids = append(kids, t.verbCommand(v))
	}
	return oden.Command{Name: Namespace, Summary: "the main noun: the command verbs, lists and overview", Children: kids}
}

// Namespace is the main noun and the namespace a host mounts o-inventory's
// catalog under: its schema kinds and command ids are inventory.NAME.
const Namespace = "inventory"
