package main

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"text/tabwriter"
)

// A verb's command line, read the way the ochazuke v0 shell read it, so
// every call a script or a host makes keeps working: bare words, --NAME
// VALUE and --NAME=VALUE, a boolean --NAME, --target ID, --json OBJECT (a
// host's arguments, merged in), --yes or -y (accepted; no verb here asks),
// and --format json|table for a list's rows.

// verbArgs are a verb's parsed arguments by name; the bare words are under
// "words".
type verbArgs map[string]any

func (a verbArgs) str(name string) string {
	switch v := a[name].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func (a verbArgs) on(name string) bool {
	switch v := a[name].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

// words are the bare words: a list, or one string of space-separated words.
func (a verbArgs) words() []string {
	switch v := a["words"].(type) {
	case string:
		return strings.Fields(v)
	case []string:
		return v
	case []any:
		var out []string
		for _, w := range v {
			out = append(out, fmt.Sprint(w))
		}
		return out
	}
	return nil
}

// parseVerbArgs reads args; bools names the options that take no value.
func parseVerbArgs(args []string, bools []string) (verbArgs, error) {
	a := verbArgs{}
	isBool := set(bools)
	var words []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if arg == "-y" || arg == "--yes" {
			continue
		}
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			words = append(words, arg)
			continue
		}
		name, value, hasValue := strings.Cut(arg[2:], "=")
		switch {
		case name == "json":
			if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				value, hasValue = args[i], true
			}
			if !hasValue {
				continue // the v0 shell read a bare --json as no arguments
			}
			m, err := parseArguments(value)
			if err != nil {
				return nil, err
			}
			for k, v := range m {
				a[k] = v
			}
		case hasValue:
			a[name] = value
		case isBool[name] || i+1 >= len(args) || strings.HasPrefix(args[i+1], "--"):
			a[name] = true
		default:
			i++
			a[name] = args[i]
		}
	}
	if len(words) > 0 {
		if _, ok := a["words"]; !ok {
			a["words"] = words
		}
	}
	return a, nil
}

// Lines is a result printed as JSON Lines: one compact JSON value per line.
type Lines []any

// textLines are text's lines as Lines of strings ("" gives none).
func textLines(text string) Lines {
	var out Lines
	if text = strings.TrimRight(text, "\n"); text != "" {
		for _, line := range strings.Split(text, "\n") {
			out = append(out, line)
		}
	}
	return out
}

// printResult writes a verb's answer: Lines as JSON Lines, a non-empty list
// one compact element per line, anything else indented; --format table
// draws a list of rows as its noun's columns.
func (t *Tool) printResult(value any, a verbArgs, noun string) error {
	switch f := a.str("format"); f {
	case "", "json":
	case "table":
		if rows, ok := value.([]ListRow); ok {
			return writeRowsTable(t.Stdout, noun, rows)
		}
	default:
		return fmt.Errorf("unknown --format %q (json or table)", f)
	}
	return writeJSONResult(t.Stdout, value)
}

func writeJSONResult(w io.Writer, value any) error {
	if lines, ok := value.(Lines); ok {
		for _, line := range lines {
			data, err := json.Marshal(line)
			if err != nil {
				return err
			}
			if _, err := w.Write(append(data, '\n')); err != nil {
				return err
			}
		}
		return nil
	}
	if v := reflect.ValueOf(value); v.Kind() == reflect.Slice && v.Len() > 0 {
		items := make([]string, v.Len())
		for i := range items {
			data, err := json.Marshal(v.Index(i).Interface())
			if err != nil {
				return err
			}
			items[i] = string(data)
		}
		_, err := fmt.Fprintf(w, "[\n  %s\n]\n", strings.Join(items, ",\n  "))
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", data)
	return err
}

// writeRowsTable draws rows under their noun's column titles, two spaces
// between columns.
func writeRowsTable(w io.Writer, noun string, rows []ListRow) error {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	var titles []string
	for _, c := range tables[noun].columns {
		titles = append(titles, c.Title)
	}
	fmt.Fprintln(tw, strings.Join(titles, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r.Cells, "\t"))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimRight(b.String(), "\n"), "\n") {
		if _, err := fmt.Fprintln(w, strings.TrimRight(line, " ")); err != nil {
			return err
		}
	}
	return nil
}
