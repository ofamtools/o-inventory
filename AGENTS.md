# o-inventory: agent guide

The family's derived inventory and changelog (`o-inventory`, so `o inv` and `o inventory`). An oden app on ochazuke v1's `ochazuke/cli` shell (`AppInfo`/`NewApp`), with a `core`/`ui`/`tea` TUI. Every fact is read from a source that must already be right (a tool's `catalog`, nabe's registry, `o-proj list`, the hub's `o/` links, `git log`); nothing is hand-written. A wrong fact is fixed in its tool.

## Plans and todos

Keep planning work in the family planning workspace, separate from this repository. Do not add a TODO.md or docs/plans/ to this repo.

## Where does X live

| Concern | File |
|---|---|
| `Tool`, `main`, the oden app (`ocli.NewApp` plus this tool's commands; a row noun the shell already names joins its group, `mergeGroup`), paths (hub, registry, config) | `main.go` |
| `Version` (set with `-ldflags "-X main.Version=..."`, else the build info) | `version.go` |
| The ochazuke v0 catalog wire types the collection reads from every tool and nabe's registry (kept as data: ochazuke v1 dropped them) | `catalogwire.go` |
| Operations (snapshot, diff, changelog, check, hook, daily, repos) and their flag parsing | `commands.go` |
| Collection: PATH tools, `BIN catalog`, framework and mounted nouns, nabe hosts, projects, o-story state (stories, mode edges), mtm store tables | `collect.go` |
| Row type, JSON Lines read/write | `rows.go` |
| Snapshot files, lock, hub commits | `snapshot.go` |
| Detection rules (`compared`), `Diff`, change rows | `diff.go` |
| Changelog: concepts, line grammar, folds, commits, merge into files | `changelog.go` |
| Repos config (`repos.json`, seeded) | `repos.go` |
| Drift check (stale-catalog, stale-build, unreachable, ...) | `check.go` |
| o's roster (reachable, shadow rows), lib and dep rows, go.mod parsing | `libs.go` |
| `overview`: the latest snapshot as one tree (text, `--json`) | `overview.go` |
| Post-commit hook; the daily launchd job (plist, wrapper, install/uninstall/status/run via launchctl) | `hook.go`, `daily.go` |
| Row nouns: label, the rows of the latest snapshot (`rowSource`), list/show/get/yank/history and the verbs a system fact refuses; daily is a noun of one thing | `nouns.go` |
| A verb's command line read as the v0 shell read it (`--json ARGS`, `--target`, `--format json|table`) and its JSON answer | `cliargs.go` |
| The extension manifest (`catalog`: a schema per row noun, a command per verb with its history kind) and `query` | `manifest.go` |
| The user's `bindings.json`, `themes.json`, `settings.json` (`defaultSettings`), `config export` | `settings.go` |
| The TUI: one tab per row noun and the daily job, each a held `table.Model`; detail window; footer from the bindings | `tui.go` |
| The `?` help window (a held `table.Model` over `bindings.HelpView`) | `help.go` |
| The headless driver and `--smoke` | `smoke.go` |
| Key rows as data (`bindings.json`: the page's, the windows', each noun's scoped to it, the run-3 key picker's hidden rows with no hint), the library's motion and filter rows, the modes and command specs; `binding check` (`TestBindingCheck`) | `bindings.go`, `bindings.json` |
| Job rows: one per snapshot written, its row and diff counts (`job list`, read only when asked); the counts are cached in `$XDG_CACHE_HOME/o-inventory/jobs.json` (derived, deletable), so only unindexed snapshots are parsed, one at a time | `runs.go`, `jobindex.go` |
| The commands that are also verbs of the main noun (`inventory record`, `diff`, `merge`, `check`, `install`, `inspect`, `export`): one table, `cmdVerbs`, running the command against a tool with captured stdout | `verbs.go` |
| Table columns per row noun (the catalog schema's fields, the TUI's columns) and each row's cells | `table.go` |
| `errors`: a Go module's error sites (go/ast + go/types with stand-in imports; verbs resolved from `Define(noun).Verb`, `Operation{Noun, Verb, Run}` literals, registrar closures and ranged tables; heuristic classes; JSON Lines + Markdown, sorted); fixture module `testdata/errmap` | `errmap.go` |

## Invariants

- Read-only toward every tool, registry and store; writes only `$HOME/hub/inventory/`, `$HOME/hub/CHANGELOG.md`, each repo's `CHANGELOG.md` (`--write-repos`, never committed), its hook block, `repos.json`, and the daily job's plist, wrapper and logs. Commits only in the hub.
- Tests never touch the real LaunchAgents or launchctl: a temp HOME and fake `launchctl`/`plutil` on a temp PATH.
- A snapshot is written only when a compared field differs from `latest.jsonl`; ignored fields (registeredAt, binMtime, descriptions) never make one.
- Changelog lines start with `added:`/`changed:`/`removed:`/`fixed:`/`shadow:` (a claim an `o` command newly shadows); a `changed:` line has `; was`; `fixed:` only from `fix:` commit subjects. `TestChangelogEntryGrammarAndRepoFiles` pins it.
- Framework nouns (no application verb, cli.Mount's rule) are recorded once under `ochazuke`. The rule reads the ochazuke v0 catalog shape (`catalogwire.go`); a tool on ochazuke v1 answers an extension manifest instead.
- Every list noun declares columns (`table.go`) and every row it lists carries one cell per column: in its list and in the state (`TestEveryRowCarriesItsCells`).
- A command is a verb of the noun that fits, from `cmdVerbs`; `snapshot`, `changelog`, `hook` and `errors` are nouns or non-actions in the lexicon, so their verbs are `record`, `merge`, `install` and `inspect`. Every CLI word keeps working. `daily` already has its own noun. A bare `o-inventory` at a terminal is the TUI (`tui.open-at-terminal`); no command is a long-lived server.
- Every row noun is a catalog schema (`inventory.NOUN`) whose list command names it; no Go key rows: every default row is data in `bindings.json` (the library's motion and filter rows are added in `bindings.go`); never bind function keys. A UI change gets an opt-out setting (`settings.go`).
- Every commit: `gofmt -l . && go vet ./... && go test ./...` green (`GOWORK=off`: the main checkout's go.work pins sibling checkouts), `go run . catalog` answers, `go run . --smoke` all ok, `go run . binding check` exits 0, `o proj check`.
