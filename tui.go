package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
	otable "ofam.dev/ochazuke/widgets/table"
	"ofam.dev/oden"
)

// The TUI: one page of lists, one per row noun and the daily job, each a
// library table.Model the page holds and routes commands to (motions,
// paging and the / filter are the library's own). The tab line names the
// lists; enter (or a noun's show key) opens the focused row's fields in a
// window of their own; ? opens the keys active where you are (help.go).
// Every key is a bindings.json row: a list noun's rows are scoped to the
// noun, which its table's rows carry, so they apply where it has focus.

const (
	pageID      = "main"
	nodeTable   = "table"
	modalDetail = "detail"
	modalHelp   = "help"
	dailyNoun   = "daily"
)

// tuiVerb is one verb a list noun answers in the TUI.
type tuiVerb struct {
	Name, Desc string
	Run        func(a *tuiApp, tb *tab) []core.Effect
}

// tabSpec is one list: its noun, its columns, its rows and its verbs.
type tabSpec struct {
	Noun    string
	Columns []Column
	Rows    func(a *tuiApp) ([]ListRow, error)
	Verbs   []tuiVerb
}

// tab is a list as the page holds it; Model is nil until it is first drawn.
type tab struct {
	spec  tabSpec
	model *otable.Model
	rows  map[string]ListRow
	err   string
}

// rowTUIVerbs are the TUI's faces of the row verbs (rowVerbs), by name: a
// verb a system fact cannot take says so on the status line.
var rowTUIVerbs = map[string]func(a *tuiApp, tb *tab) []core.Effect{
	"list": func(a *tuiApp, tb *tab) []core.Effect { a.show(tb); return nil },
	"show": func(a *tuiApp, tb *tab) []core.Effect { a.openDetail(tb); return nil },
	"get":  func(a *tuiApp, tb *tab) []core.Effect { a.openDetail(tb); return nil },
	"yank": func(a *tuiApp, tb *tab) []core.Effect { return a.yank(tb) },
	"history": func(a *tuiApp, tb *tab) []core.Effect {
		a.note("info", tb.spec.Noun+" rows have no history: each is a system fact a snapshot records")
		return nil
	},
}

// rowTUIVerbList is rowVerbs with their TUI faces.
func rowTUIVerbList() []tuiVerb {
	var out []tuiVerb
	for _, v := range rowVerbs() {
		run := rowTUIVerbs[v.Name]
		if run == nil {
			verb := v.Name
			run = func(a *tuiApp, tb *tab) []core.Effect {
				a.note("error", tb.spec.Noun+"."+verb+" is unavailable: a system fact")
				return nil
			}
		}
		out = append(out, tuiVerb{Name: v.Name, Desc: v.Summary, Run: run})
	}
	return out
}

// tuiTabs are the lists in tab order: every row noun, then the daily job
// (its status lines; its own verbs run the job's).
func tuiTabs() []tabSpec {
	var out []tabSpec
	for _, noun := range rowNouns {
		out = append(out, tabSpec{Noun: noun, Columns: tables[noun].columns, Verbs: rowTUIVerbList(),
			Rows: func(a *tuiApp) ([]ListRow, error) { return a.src.listed(noun) }})
	}
	daily := append(rowTUIVerbList(), tuiVerb{Name: "watch", Desc: "unavailable: the daily job is a system fact",
		Run: func(a *tuiApp, tb *tab) []core.Effect {
			a.note("error", "daily.watch is unavailable: a system fact")
			return nil
		}})
	for _, v := range dailyVerbs {
		daily = append(daily, tuiVerb{Name: v.Name, Desc: v.Summary, Run: func(a *tuiApp, tb *tab) []core.Effect {
			a.runDaily(tb, v.Name)
			return nil
		}})
	}
	return append(out, tabSpec{Noun: dailyNoun, Columns: []Column{{Title: "daily job"}}, Verbs: daily,
		Rows: func(a *tuiApp) ([]ListRow, error) { return a.dailyRows("status") }})
}

// tuiApp is the page's state: the tabs, the windows and the session's
// keys, theme and settings.
type tuiApp struct {
	t     *Tool
	src   *rowSource
	tabs  []*tab
	cur   int
	set   *config.Settings
	theme ui.Theme
	match otable.MatchMode

	bindings []core.Binding
	specs    []core.CommandSpec
	km       *core.Keymap
	help     *bindings.Model

	detail      *otable.Model
	detailTitle string
	helpT       *otable.Model

	w, h         int
	status, tone string
}

func newTUI(t *Tool, cfg userConfig) *tuiApp {
	a := &tuiApp{t: t, src: newRowSource(t), set: cfg.Settings, theme: ui.DefaultDarkTheme(), w: 80, h: 24}
	if cfg.Theme != nil {
		a.theme = *cfg.Theme
	}
	if a.set == nil {
		a.set, _ = config.LoadSettings(nil, defaultSettings)
	}
	for _, s := range tuiTabs() {
		a.tabs = append(a.tabs, &tab{spec: s})
	}
	notes := cfg.Notes
	switch m := otable.MatchMode(a.set.String("matchMode", "substring")); m {
	case otable.MatchSubstring, otable.MatchFuzzy, otable.MatchRegex:
		a.match = m
	default:
		a.match = otable.MatchSubstring
		notes = append(notes, "settings.json: matchMode must be substring, fuzzy or regex")
	}
	a.specs = commandSpecs()
	for _, d := range config.CheckBindings(modes, cfg.Bindings, a.specs...) {
		if d.Severity == config.SevError {
			notes = append(notes, fmt.Sprintf("bindings.json #%d: %s", d.Index, d.Message))
		}
	}
	a.bindings = config.MergeBindings(defaultBindings(), cfg.Bindings)
	km, err := core.NewKeymap(modes, a.bindings, a.specs...)
	if err != nil {
		notes = append(notes, "bindings: "+strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	a.km, a.help = km, bindings.New(modes, a.bindings, a.specs...)
	if len(notes) > 0 {
		a.note("warning", strings.Join(notes, " · "))
	}
	return a
}

func (a *tuiApp) note(tone, msg string) { a.status, a.tone = msg, tone }

// tab is the shown list.
func (a *tuiApp) tab() *tab { return a.tabs[a.cur] }

// tabOf is the list of noun.
func (a *tuiApp) tabOf(noun string) *tab {
	for _, tb := range a.tabs {
		if tb.spec.Noun == noun {
			return tb
		}
	}
	return nil
}

// show makes tb the shown list.
func (a *tuiApp) show(tb *tab) {
	if i := slices.Index(a.tabs, tb); i >= 0 {
		a.cur = i
	}
}

// model is tb's table, its rows read the first time.
func (a *tuiApp) model(tb *tab) *otable.Model {
	if tb.model != nil {
		return tb.model
	}
	cols := make([]otable.Column, len(tb.spec.Columns))
	for i, c := range tb.spec.Columns {
		cols[i] = otable.Column{Key: "c" + strconv.Itoa(i), Title: c.Title, Width: c.Width, Align: c.Align}
	}
	rows, err := tb.spec.Rows(a)
	tb.err, tb.rows = "", map[string]ListRow{}
	if err != nil {
		tb.err = err.Error()
	}
	var trs []otable.Row
	for _, r := range rows {
		tb.rows[r.ID] = r
		cells := map[string]any{}
		for i, c := range r.Cells {
			cells["c"+strconv.Itoa(i)] = c
		}
		trs = append(trs, otable.Row{ID: r.ID, Scope: tb.spec.Noun, Cells: cells})
	}
	tb.model = otable.New(cols, trs)
	tb.model.MatchMode = a.match
	return tb.model
}

// focused is tb's focused row.
func (a *tuiApp) focused(tb *tab) (ListRow, bool) {
	r, ok := a.model(tb).FocusedRow()
	if !ok {
		return ListRow{}, false
	}
	lr, ok := tb.rows[r.ID]
	return lr, ok
}

// reload forgets every list's rows, so each is read again when drawn.
func (a *tuiApp) reload() {
	a.src = newRowSource(a.t)
	for _, tb := range a.tabs {
		tb.model = nil
	}
	a.note("success", "read the latest snapshot again")
}

// openDetail opens the focused row's fields, one per line.
func (a *tuiApp) openDetail(tb *tab) {
	r, ok := a.focused(tb)
	if !ok {
		a.note("info", "no "+tb.spec.Noun+" row to show")
		return
	}
	keys := make([]string, 0, len(r.Data))
	for k := range r.Data {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var rows []otable.Row
	for _, k := range keys {
		rows = append(rows, otable.Row{ID: k, Cells: map[string]any{"field": k, "value": canon(r.Data[k])}})
	}
	a.detail = otable.New([]otable.Column{{Key: "field", Title: "field", Width: 16}, {Key: "value", Title: "value"}}, rows)
	a.detail.MatchMode = a.match
	a.detailTitle = r.Label
}

// yank copies the focused row's label to the clipboard (OSC 52).
func (a *tuiApp) yank(tb *tab) []core.Effect {
	r, ok := a.focused(tb)
	if !ok {
		a.note("info", "no "+tb.spec.Noun+" row to copy")
		return nil
	}
	a.note("success", "copied "+r.Label)
	return []core.Effect{core.CustomEffect{Kind: "clipboard", Data: r.Label}}
}

// dailyRows are a daily verb's output lines as rows of the daily list.
func (a *tuiApp) dailyRows(verb string) ([]ListRow, error) {
	var buf bytes.Buffer
	err := a.t.Daily(context.Background(), verb, DailyOptions{Hour: 9}, &buf)
	var out []ListRow
	for i, line := range lineStrings(textLines(buf.String())) {
		id := dailyNoun + ":" + strconv.Itoa(i)
		out = append(out, ListRow{ID: id, Label: line, Data: Row{"id": id, "kind": dailyNoun, "line": line}, Cells: []string{line}})
	}
	return out, err
}

// runDaily runs a daily verb and shows what it printed in the detail window.
func (a *tuiApp) runDaily(tb *tab, verb string) {
	rows, err := a.dailyRows(verb)
	var trs []otable.Row
	for _, r := range rows {
		trs = append(trs, otable.Row{ID: r.ID, Cells: map[string]any{"line": r.Label}})
	}
	a.detail = otable.New([]otable.Column{{Key: "line", Title: "daily " + verb}}, trs)
	a.detailTitle = "daily " + verb
	if err != nil {
		a.note("error", "daily "+verb+": "+err.Error())
	} else {
		a.note("success", "daily "+verb+" done")
	}
	tb.model = nil // the job's status may have changed
}

// --- engine -------------------------------------------------------------

var motionIDs = []string{"motion.down", "motion.up", "motion.top", "motion.bottom", "motion.page.down", "motion.page.up",
	"motion.half.down", "motion.half.up", "motion.scroll.down", "motion.scroll.up"}

func pageMode(s core.State, mode string) core.State {
	f := s.Pages[pageID]
	f.Mode = mode
	return s.WithActiveFrame(f)
}

func (a *tuiApp) engine() *core.Engine {
	e := core.NewEngine(a.km)
	h := func(id string, f func(s core.State, c core.Command) (core.State, []core.Effect)) {
		e.Handle(id, func(s core.State, c core.Command) core.StepResult {
			s, eff := f(s, c)
			return core.Next(s, eff...)
		})
	}
	tableCmd := func(s core.State, c core.Command) (core.State, []core.Effect) {
		m := a.model(a.tab())
		m.PageSize = a.pageRows()
		m.HandleCommand(c)
		return s, nil
	}
	for _, id := range motionIDs {
		h(id, tableCmd)
		e.HandleScope(modeDetail, id, func(s core.State, c core.Command) core.StepResult {
			if a.detail != nil {
				a.detail.PageSize = a.windowRows()
				a.detail.HandleCommand(c)
			}
			return core.Next(s)
		})
	}
	for id, f := range map[string]func(s core.State, c core.Command) (core.State, []core.Effect){
		"noun.next": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			a.cur = (a.cur + 1) % len(a.tabs)
			return s, nil
		},
		"noun.prev": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			a.cur = (a.cur + len(a.tabs) - 1) % len(a.tabs)
			return s, nil
		},
		"list.reload": func(s core.State, _ core.Command) (core.State, []core.Effect) { a.reload(); return s, nil },
		"row.show": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			return a.withDetail(s, func() { a.openDetail(a.tab()) }), nil
		},
		"filter.start": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			return pageMode(s, modeFilter), nil
		},
		"filter.clear": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			a.model(a.tab()).Filter("", "")
			return s, nil
		},
		"filter.insert": func(s core.State, c core.Command) (core.State, []core.Effect) {
			m := a.model(a.tab())
			m.Filter(m.Query+c.Arg("text"), "")
			return s, nil
		},
		"filter.backspace": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			m := a.model(a.tab())
			m.Filter(dropLast(m.Query), "")
			return s, nil
		},
		"filter.accept": func(s core.State, _ core.Command) (core.State, []core.Effect) { return pageMode(s, modeNormal), nil },
		"filter.cancel": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			a.model(a.tab()).Filter("", "")
			return pageMode(s, modeNormal), nil
		},
		"detail.close": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			a.detail = nil
			return closeModal(s, modalDetail), nil
		},
		"help.open": a.helpOpen,
		"app.close": func(s core.State, _ core.Command) (core.State, []core.Effect) {
			return s, []core.Effect{core.QuitEffect{}}
		},
	} {
		h(id, f)
	}
	for _, id := range helpCmdIDs {
		e.HandleScope(modeHelp, id, func(s core.State, c core.Command) core.StepResult {
			s, eff := a.helpCmd(s, c)
			return core.Next(s, eff...)
		})
	}
	for _, tb := range a.tabs {
		for _, v := range tb.spec.Verbs {
			h(tb.spec.Noun+"."+v.Name, func(s core.State, _ core.Command) (core.State, []core.Effect) {
				var eff []core.Effect
				s = a.withDetail(s, func() { eff = v.Run(a, tb) })
				return s, eff
			})
		}
	}
	return e
}

// withDetail runs f and opens the detail window when f filled it.
func (a *tuiApp) withDetail(s core.State, f func()) core.State {
	before := a.detail
	f()
	if a.detail != nil && a.detail != before {
		return openModal(s, modalDetail, modeDetail, nil)
	}
	return s
}

func dropLast(s string) string {
	if r := []rune(s); len(r) > 0 {
		return string(r[:len(r)-1])
	}
	return s
}

func openModal(s core.State, id, mode string, data any) core.State {
	s = closeModal(s, id)
	s.Modals = append(slices.Clone(s.Modals), core.Frame{ID: id, Kind: core.FrameModal, Mode: mode, FocusID: id, Data: data})
	return s
}

func closeModal(s core.State, id string) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Delete(slices.Clone(s.Modals), i, i+1)
	}
	return s
}

// shell is the tea shell over the engine and the view. A clipboard effect
// becomes the terminal's OSC 52 copy.
func (a *tuiApp) shell() *otea.Shell {
	s := core.NewState(core.Frame{ID: pageID, FocusID: nodeTable, Mode: modeNormal})
	sh := otea.New(a.engine(), s, a.view, a.theme)
	sh.OnCustom = func(e core.CustomEffect) tea.Cmd {
		if text, ok := e.Data.(string); ok && e.Kind == "clipboard" {
			return tea.SetClipboard(text)
		}
		return nil
	}
	return sh
}

// --- view ---------------------------------------------------------------

// pageRows is how many table rows the page shows: the screen less the tab
// line, the panel's frame and header, the filter, status and footer lines.
func (a *tuiApp) pageRows() int { return max(a.h-7, 1) }

// windowRows is how many rows a window (detail, help) shows: 85% of the
// screen less its frame, header and footer.
func (a *tuiApp) windowRows() int { return max(a.h*85/100-5, 1) }

func textLine(t, tone string) ui.ViewNode {
	return ui.ViewNode{Kind: ui.KindText, Tone: tone, Props: map[string]any{"text": t}}
}

func clipText(s string, w int) string {
	if r := []rune(s); w > 1 && len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s
}

// tabLine names every list, the shown one marked.
func (a *tuiApp) tabLine() ui.ViewNode {
	line := " o-inventory  "
	var spans []ui.ToneSpan
	for i, tb := range a.tabs {
		name := " " + tb.spec.Noun + " "
		from := len([]rune(line))
		line += name
		if i == a.cur {
			spans = append(spans, ui.ToneSpan{From: from, To: from + len([]rune(name)), Tone: "badge.accent"})
		}
	}
	n := textLine(clipText(line, a.w), "title")
	n.Props["spans"] = spans
	return n
}

func (a *tuiApp) view(s core.State) ui.ViewNode {
	if s.Width > 0 && s.Height > 0 {
		a.w, a.h = s.Width, s.Height
	}
	tb := a.tab()
	m := a.model(tb)
	m.PageSize = a.pageRows()
	tv := m.View(nodeTable)
	title := fmt.Sprintf("%s · %d of %d rows", tb.spec.Noun, m.FilteredCount(), len(m.Rows))
	panel := ui.ViewNode{ID: "list", Kind: ui.KindPanel, Border: true, Title: title, Box: layout.Constraints{Flex: 1}, Children: []ui.ViewNode{tv}}
	kids := []ui.ViewNode{a.tabLine(), panel}
	page := s.Pages[pageID]
	if page.Mode == modeFilter || m.Query != "" {
		line := "/" + m.Query
		if page.Mode == modeFilter {
			line += "▏"
		}
		kids = append(kids, textLine(line, "accent"))
	}
	status, tone := a.status, a.tone
	if tb.err != "" {
		status, tone = tb.err, "error"
	} else if status == "" && len(m.Rows) == 0 {
		status, tone = "no "+tb.spec.Noun+" rows in the latest snapshot", "muted"
	}
	kids = append(kids, textLine(clipText(status, a.w), tone))
	if a.set.Bool("footer.hints", true) {
		chain := append(tv.ContextFrames(), core.ContextFrame{Scope: "app"})
		kids = append(kids, textLine(clipText(a.modeHints(page.Mode, chain, nil), a.w), "muted"))
	}
	root := ui.ViewNode{ID: "root", Kind: ui.KindVStack, Children: []ui.ViewNode{{ID: "page", Kind: ui.KindVStack, Scope: "page", Children: kids}}}
	for _, f := range s.Modals {
		switch {
		case f.ID == modalHelp:
			if a.helpT != nil {
				root.Children = append(root.Children, a.helpView(f))
			}
		case f.ID == modalDetail && a.detail != nil:
			a.detail.PageSize = a.windowRows()
			root.Children = append(root.Children, ui.ViewNode{ID: "detail.overlay", Kind: ui.KindOverlay, Scope: modeDetail, Title: clipText(a.detailTitle, a.w*85/100-4),
				Props: map[string]any{"widthPct": 85, "heightPct": 85}, Children: []ui.ViewNode{a.detail.View(modalDetail)}})
		}
	}
	return root
}

// modeHints lists "keys hint" for each row of mode that has a hint, runs
// one of cmds (any command when cmds is nil) and wins its keys under chain
// now: the footer comes from the bindings.
func (a *tuiApp) modeHints(mode string, chain []core.ContextFrame, cmds []string) string {
	if a.km == nil {
		return ""
	}
	if mode == "" {
		mode = modeNormal
	}
	var out []string
	seen := map[string]bool{}
	for _, b := range a.bindings {
		if b.Mode != mode || b.Hint == "" || len(b.Keys) == 0 || seen[b.Command] || (cmds != nil && !slices.Contains(cmds, b.Command)) {
			continue
		}
		q := core.KeyQuery{Chain: chain, Mode: mode}
		var res core.Resolution
		for _, k := range b.Keys {
			q.Key, q.Text = k, core.KeyText(k)
			res = a.km.Resolve(q)
			q.Input = res.Input
		}
		if res.Outcome == core.Matched && res.Command != nil && res.Command.ID == b.Command {
			seen[b.Command] = true
			out = append(out, strings.Join(b.Keys, " ")+" "+strings.ToLower(b.Hint))
		}
	}
	return strings.Join(out, " · ")
}

// --- running ------------------------------------------------------------

// isTerminal reports whether stdin and stdout are a terminal.
func (t *Tool) isTerminal() bool {
	if t.Terminal != nil {
		return t.Terminal()
	}
	// A character device is not enough: /dev/null is one.
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// opensTUI reports whether a bare o-inventory opens the TUI: no words, a
// terminal, and tui.open-at-terminal on.
func (t *Tool) opensTUI(cfg userConfig, args []string) bool {
	return len(args) == 0 && t.isTerminal() && cfg.Settings.Bool("tui.open-at-terminal", true)
}

// runTUI is a bare o-inventory: the TUI (opensTUI), else the command list
// and exit 1, as before the TUI existed; a root flag it does not know is
// not found.
func (t *Tool) runTUI(app *oden.App, args []string) error {
	cfg := loadConfig(t.ConfigDir())
	if !t.opensTUI(cfg, args) {
		if len(args) > 0 {
			return oden.ErrNotFound
		}
		app.Help(t.Stderr)
		return &oden.ExitError{Code: 1}
	}
	_, err := tea.NewProgram(newTUI(t, cfg).shell(), tea.WithInput(t.Stdin), tea.WithOutput(t.Stdout)).Run()
	return err
}
