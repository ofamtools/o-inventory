package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	otea "ofam.dev/ochazuke/tea"
)

// driver feeds a Shell synchronously, without a terminal: every command a
// step returns runs at once and its message is fed back. It sets
// PrefixTimeout and MaxFPS to 0, so no timer commands are produced.
// (Adapted from o-json's smoke.go.)
type driver struct{ sh *otea.Shell }

func newDriver(sh *otea.Shell, w, h int) *driver {
	sh.Engine.PrefixTimeout, sh.MaxFPS = 0, 0
	d := &driver{sh: sh}
	d.send(tea.WindowSizeMsg{Width: w, Height: h})
	return d
}

func (d *driver) send(msg tea.Msg) {
	_, cmd := d.sh.Update(msg)
	d.pump(cmd)
}

func (d *driver) pump(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var m tea.Msg
	select {
	case m = <-done:
	case <-time.After(5 * time.Second):
		return
	}
	switch m := m.(type) {
	case tea.BatchMsg:
		for _, c := range m {
			d.pump(c)
		}
	case tea.QuitMsg, nil:
	default:
		d.send(m)
	}
}

// keys sends key presses by core name: "j", "G", "ctrl+d", "enter", "esc".
func (d *driver) keys(names ...string) {
	for _, n := range names {
		d.send(keyMsg(n))
	}
}

// typeText sends each rune of s as a key press.
func (d *driver) typeText(s string) {
	for _, r := range s {
		if r == ' ' {
			d.send(keyMsg("space"))
		} else {
			d.send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
}

func keyMsg(n string) tea.KeyPressMsg {
	var mod tea.KeyMod
	for {
		if rest, ok := strings.CutPrefix(n, "ctrl+"); ok && rest != "" {
			mod, n = mod|tea.ModCtrl, rest
		} else if rest, ok := strings.CutPrefix(n, "shift+"); ok && rest != "" {
			mod, n = mod|tea.ModShift, rest
		} else {
			break
		}
	}
	if r, ok := namedKeys[n]; ok {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	if n == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " ", Mod: mod}
	}
	r := []rune(n)[0]
	if mod != 0 {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	return tea.KeyPressMsg{Code: r, Text: n}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;:?<=>]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)

func (d *driver) frame() string { return ansiRe.ReplaceAllString(d.sh.View().Content, "") }

// smokeSnapshot is a latest.jsonl of a few rows: two tools, a library, a
// binding.
const smokeSnapshot = `{"id":"lib:oden","kind":"lib","name":"oden","commit":"abc1234","version":"v1.1.0","path":"~/proj/oden"}
{"id":"tool:o-alpha","kind":"tool","name":"o-alpha","version":"0.1.0","bin":"~/bin/o-alpha","catalog":true}
{"id":"tool:o-beta","kind":"tool","name":"o-beta","version":"0.2.0","bin":"~/bin/o-beta","catalog":true}
{"id":"tool:o-gamma","kind":"tool","name":"o-gamma","version":"0.3.0","bin":"~/bin/o-gamma","catalog":true}
`

// smokeTool is a Tool over a temporary home whose hub holds smokeSnapshot;
// nothing on PATH, so nothing is collected or run.
func smokeTool(home string) (*Tool, error) {
	dir := filepath.Join(home, "hub", "inventory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for _, name := range []string{"20261024T201000Z.jsonl", Latest} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(smokeSnapshot), 0o644); err != nil {
			return nil, err
		}
	}
	return &Tool{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard, Home: home, Cwd: home, Prog: "o-inventory",
		Env: []string{"HOME=" + home, "PATH=" + filepath.Join(home, "bin"), "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}}, nil
}

// runSmoke drives a scripted 120x30 session over a temporary home through
// the real keymap, engine, shell and renderer; dump prints every frame.
func runSmoke(out io.Writer, dump bool) error {
	home, err := os.MkdirTemp("", "o-inventory-smoke-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	t, err := smokeTool(home)
	if err != nil {
		return err
	}
	a := newTUI(t, loadConfig(t.ConfigDir()))
	d := newDriver(a.shell(), 120, 30)
	fails := 0
	check := func(name string, ok bool) {
		mark := "ok  "
		if !ok {
			mark, fails = "FAIL", fails+1
		}
		fmt.Fprintf(out, "%s %s\n", mark, name)
		if dump || !ok {
			fmt.Fprintln(out, d.frame())
		}
	}
	check("opens on the lib list", strings.Contains(d.frame(), "lib · 1 of 1 rows") && strings.Contains(d.frame(), "oden"))
	d.keys("tab", "tab")
	check("tab twice shows the tool list", strings.Contains(d.frame(), "tool · 3 of 3 rows") && strings.Contains(d.frame(), "o-gamma"))
	d.keys("j", "j")
	r, _ := a.focused(a.tab())
	check("j moves the cursor", r.ID == "tool:o-gamma")
	d.keys("g", "g")
	r, _ = a.focused(a.tab())
	check("gg goes to the top", r.ID == "tool:o-alpha")
	d.keys("/")
	d.typeText("beta")
	d.keys("enter")
	check("/ filters the rows", strings.Contains(d.frame(), "tool · 1 of 3 rows") && strings.Contains(d.frame(), "/beta"))
	d.keys("esc")
	check("esc clears the filter", strings.Contains(d.frame(), "tool · 3 of 3 rows"))
	d.keys("enter")
	check("enter shows the row's fields", strings.Contains(d.frame(), "~/bin/o-alpha") && d.sh.State.ActiveFrame().ID == modalDetail)
	d.keys("esc")
	check("esc closes the fields", len(d.sh.State.Modals) == 0)
	d.keys("n")
	check("a system fact refuses create", strings.Contains(d.frame(), "tool.create is unavailable: a system fact"))
	d.keys("?")
	check("? opens help", strings.Contains(d.frame(), "Help · keys active where you were"))
	d.keys("j", "esc")
	check("esc closes help", len(d.sh.State.Modals) == 0)
	if fails > 0 {
		return fmt.Errorf("smoke: %d of the checks failed", fails)
	}
	return nil
}
