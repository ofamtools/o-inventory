package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The catalog wire format o-inventory reads from every tool it inventories
// and from nabe's registry: the ochazuke v0 catalog (schema 1) as
// ochazuke/cli.CatalogDoc wrote it. ochazuke v1 no longer ships these types,
// so they are kept here as data: the fields the collection reads, in the
// order and with the JSON names the v0 types had, so a binding's sort key
// (sortedBindings) and a registered catalog's drift (catalogDrift) compare
// exactly as before. Nested values o-inventory never reads are kept as
// decoded JSON (any), so they still take part in the drift comparison.

// CatalogDoc is a tool's catalog answer.
type CatalogDoc struct {
	Schema        int               `json:"schema"`
	Name          string            `json:"name"`
	Namespace     string            `json:"namespace,omitempty"`
	Version       string            `json:"version"`
	About         string            `json:"about,omitempty"`
	AgentRules    string            `json:"agentRules,omitempty"`
	Extensions    []any             `json:"extensions,omitempty"`
	State         string            `json:"state,omitempty"`
	StateDelta    int               `json:"stateDelta,omitempty"`
	Serve         int               `json:"serve,omitempty"`
	Commands      []any             `json:"commands,omitempty"`
	Aliases       map[string]string `json:"aliases,omitempty"`
	RelationKinds []any             `json:"relationKinds,omitempty"`
	Nouns         []CatalogNoun     `json:"nouns"`
	Bindings      []Binding         `json:"bindings"`
	PeerBindings  []Binding         `json:"peerBindings,omitempty"`
	Pages         []CatalogPage     `json:"pages"`
	Sides         []any             `json:"sides,omitempty"`
	Segments      []any             `json:"segments,omitempty"`
}

// CatalogNoun is one noun and its verbs.
type CatalogNoun struct {
	About         string        `json:"about,omitempty"`
	Name          string        `json:"name"`
	Pin           string        `json:"pin,omitempty"`
	Kind          string        `json:"kind,omitempty"`
	NounKind      string        `json:"nounKind,omitempty"`
	Facts         bool          `json:"facts,omitempty"`
	Store         any           `json:"store,omitempty"`
	NoEditKey     bool          `json:"noEditKey,omitempty"`
	NoDefaultKeys bool          `json:"noDefaultKeys,omitempty"`
	NoPicker      bool          `json:"noPicker,omitempty"`
	Unpersisted   bool          `json:"unpersisted,omitempty"`
	Live          bool          `json:"live,omitempty"`
	Columns       []any         `json:"columns,omitempty"`
	Props         []any         `json:"props,omitempty"`
	ReferencedBy  []any         `json:"referencedBy,omitempty"`
	Filters       []any         `json:"filters,omitempty"`
	PropsOff      []string      `json:"propsOff,omitempty"`
	Main          bool          `json:"main,omitempty"`
	DefaultAction string        `json:"defaultAction,omitempty"`
	Verbs         []CatalogVerb `json:"verbs"`
}

// CatalogVerb is one operation of a noun.
type CatalogVerb struct {
	Guards        []string             `json:"guards,omitempty"`
	Examples      []any                `json:"examples,omitempty"`
	Destructive   bool                 `json:"destructive"`
	Agent         string               `json:"agent"`
	AgentDeclared string               `json:"agentDeclared,omitempty"`
	Name          string               `json:"name"`
	Description   string               `json:"description,omitempty"`
	Kind          string               `json:"kind,omitempty"`
	Params        map[string]Parameter `json:"params,omitempty"`
	Result        string               `json:"result,omitempty"`
	Confirm       string               `json:"confirm,omitempty"`
	Repeatable    bool                 `json:"repeatable,omitempty"`
	Foreground    bool                 `json:"foreground,omitempty"`
	OpensPage     string               `json:"opensPage,omitempty"`
	Reciprocals   []any                `json:"reciprocals,omitempty"`
	Slot          string               `json:"slot,omitempty"`
	Timeout       string               `json:"timeout,omitempty"`
	Disabled      bool                 `json:"disabled,omitempty"`
	Unavailable   string               `json:"unavailable,omitempty"`
	Rows          string               `json:"rows,omitempty"`
	HumanFormat   string               `json:"humanFormat,omitempty"`
	Quiet         bool                 `json:"quiet,omitempty"`
	Many          bool                 `json:"many,omitempty"`
	ByAssociation bool                 `json:"byAssociation,omitempty"`
	FocusBound    bool                 `json:"focusBound,omitempty"`
	Motion        bool                 `json:"motion,omitempty"`
	Typing        bool                 `json:"typing,omitempty"`
	Staying       bool                 `json:"staying,omitempty"`
	Positional    []string             `json:"positional,omitempty"`
	History       string               `json:"history,omitempty"`
	Builtin       bool                 `json:"builtin"`
	Aliases       []any                `json:"aliases,omitempty"`
	Standard      string               `json:"standard,omitempty"`
	Subject       string               `json:"subject,omitempty"`
	Creates       bool                 `json:"creates,omitempty"`
}

// Parameter is one verb parameter.
type Parameter struct {
	Type        string            `json:"type"`
	Required    bool              `json:"required,omitempty"`
	Description string            `json:"description,omitempty"`
	Usage       string            `json:"usage,omitempty"`
	Enum        []string          `json:"enum,omitempty"`
	Source      string            `json:"source,omitempty"`
	Accept      string            `json:"accept,omitempty"`
	Free        bool              `json:"free,omitempty"`
	Normalize   []string          `json:"normalize,omitempty"`
	EnumLabels  map[string]string `json:"enumLabels,omitempty"`
	SourceArgs  map[string]string `json:"sourceArgs,omitempty"`
	SourceFixed map[string]any    `json:"sourceFixed,omitempty"`
	Noun        string            `json:"noun,omitempty"`
	Scopes      []any             `json:"scopes,omitempty"`
	Path        string            `json:"path,omitempty"`
	Base        string            `json:"base,omitempty"`
	New         bool              `json:"new,omitempty"`
	Start       string            `json:"start,omitempty"`
	Rest        bool              `json:"rest,omitempty"`
	Focus       bool              `json:"focus,omitempty"`
	From        string            `json:"from,omitempty"`
	Plumbing    bool              `json:"plumbing,omitempty"`
	Forwards    bool              `json:"forwards,omitempty"`
	Edits       string            `json:"edits,omitempty"`
	ValueOf     string            `json:"valueOf,omitempty"`
}

// Binding is one key row of a catalog.
type Binding struct {
	Mode     string            `json:"mode,omitempty"`
	Noun     string            `json:"noun,omitempty"`
	Instance string            `json:"instance,omitempty"`
	Keys     string            `json:"keys,omitempty"`
	Pattern  string            `json:"pattern,omitempty"`
	Request  Request           `json:"request"`
	When     string            `json:"when,omitempty"`
	Unbind   bool              `json:"unbind,omitempty"`
	From     map[string]string `json:"from,omitempty"`
	Replay   bool              `json:"replay,omitempty"`
	Capture  bool              `json:"capture,omitempty"`
	Present  *bool             `json:"present,omitempty"`
	Hint     string            `json:"hint,omitempty"`
	Hidden   bool              `json:"hidden,omitempty"`
	Help     string            `json:"help,omitempty"`
	Aliases  []string          `json:"aliases,omitempty"`
}

// Request names the operation a binding runs.
type Request struct {
	Actor     any            `json:"actor,omitempty"`
	Verb      string         `json:"verb"`
	Noun      string         `json:"noun"`
	Target    string         `json:"target,omitempty"`
	Args      map[string]any `json:"args,omitempty"`
	Confirmed bool           `json:"confirmed,omitempty"`
	Via       string         `json:"via,omitempty"`
	Subjects  []string       `json:"subjects,omitempty"`
	Prop      string         `json:"prop,omitempty"`
	Value     any            `json:"value,omitempty"`
	Toggle    bool           `json:"toggle,omitempty"`
}

// CatalogPage is one page of a catalog.
type CatalogPage struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	DefaultHidden bool   `json:"defaultHidden,omitempty"`
	Layout        string `json:"layout,omitempty"`
	Lists         []any  `json:"lists,omitempty"`
	Detail        any    `json:"detail,omitempty"`
	Widgets       []any  `json:"widgets,omitempty"`
}

// StateRow is one line of a state answer ({noun, id, label, data, cells}).
type StateRow struct {
	Parent string   `json:"parent,omitempty"`
	Noun   string   `json:"noun"`
	ID     string   `json:"id"`
	Label  string   `json:"label,omitempty"`
	Data   any      `json:"data,omitempty"`
	Cells  []string `json:"cells,omitempty"`
	Tones  []any    `json:"tones,omitempty"`
}

// verbKindApplication is a catalog verb's kind when its noun is the tool's
// own (cli.Mount's rule: a noun with none is the framework's).
const verbKindApplication = "application"

// v0CommandNoun is the command noun of an ochazuke v0.16+ catalog
// (cli.CommandNoun); a plain oden catalog's is oden.CommandNoun.
const v0CommandNoun = "ochazuke.command"

// History kinds a verb declares (what a host records when it runs it).
const (
	historyChange = "change"
	historyFetch  = "fetch"
)

// CanonicalNoun is the catalog's noun a name stands for: the name, else
// the noun its alias names (Aliases), else the name unchanged.
func (d CatalogDoc) CanonicalNoun(name string) string {
	for _, n := range d.Nouns {
		if n.Name == name {
			return name
		}
	}
	if target, ok := d.Aliases[name]; ok {
		return target
	}
	return name
}

// splitKey splits an operation key on its last dot: the noun before it and
// the verb after it; a key with no dot is all noun.
func splitKey(key string) (noun, verb string) {
	i := strings.LastIndex(key, ".")
	if i < 0 {
		return key, ""
	}
	return key[:i], key[i+1:]
}

// parseArguments parses a JSON object of arguments (a host's --json ARGS).
func parseArguments(raw string) (map[string]any, error) {
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, fmt.Errorf("arguments: %w", err)
	}
	if args == nil {
		return nil, errors.New("arguments must be a JSON object")
	}
	return args, nil
}
