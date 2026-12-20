package mediaaudioprep

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// Caption kinds, the values of NSGo Game's sound.CaptionKind that a *.sound.yaml caption takes.
const (
	CaptionSFX       = "sfx"
	CaptionImportant = "important"
	CaptionMusic     = "music"
	CaptionChatter   = "chatter"
)

// CaptionKinds lists the caption kinds in NSGo Game's order.
var CaptionKinds = []string{CaptionSFX, CaptionImportant, CaptionMusic, CaptionChatter}

// MaxCaptionEntries bounds the entries of one captions table.
const MaxCaptionEntries = 10000

// CaptionTable is the file kiln audiopack -captions-table reads: caption text for sounds, by clip name or glob.
type CaptionTable struct {
	Captions []CaptionEntry `yaml:"captions"`
}

// CaptionEntry is the caption of the sounds one name or glob matches.
type CaptionEntry struct {
	Sound       string `yaml:"sound"`
	Text        string `yaml:"text"`
	Kind        string `yaml:"kind"`
	MinInterval string `yaml:"minInterval"`
	Key         string `yaml:"key"`
	// Interval is MinInterval parsed; IntervalSet is whether the entry gave one.
	Interval    time.Duration `yaml:"-"`
	IntervalSet bool          `yaml:"-"`
	// File, Line and Column place the entry in its table, 1-based; a CSV row has no column.
	File   string `yaml:"-"`
	Line   int    `yaml:"-"`
	Column int    `yaml:"-"`
}

// CaptionTableError is a captions table problem at a place in its file.
type CaptionTableError struct {
	File         string
	Line, Column int
	Msg          string
}

func (e *CaptionTableError) Error() string {
	switch {
	case e.Line > 0 && e.Column > 0:
		return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Column, e.Msg)
	case e.Line > 0:
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
	}
	return e.File + ": " + e.Msg
}

var captionYAMLLineErr = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

// ParseCaptionTable reads a captions table, choosing the format by file's extension: .csv, a header row naming the columns (sound and text, and optionally kind, minInterval and key) and one row per entry, or .yaml/.yml/.json, a mapping with a captions list or that list alone, decoded strictly. Every entry is checked; errors carry the line, and in YAML the column, of what they are about.
func ParseCaptionTable(file string, data []byte) (*CaptionTable, error) {
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	var (
		entries []CaptionEntry
		err     error
	)
	switch strings.ToLower(filepath.Ext(file)) {
	case ".csv":
		entries, err = parseCaptionCSV(file, data)
	case ".yaml", ".yml", ".json":
		entries, err = parseCaptionYAML(file, data)
	default:
		return nil, &CaptionTableError{File: file, Msg: "unknown captions table format; want .csv, .yaml, .yml or .json"}
	}
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, &CaptionTableError{File: file, Msg: "the table lists no caption"}
	}
	if len(entries) > MaxCaptionEntries {
		return nil, &CaptionTableError{File: file, Msg: fmt.Sprintf("%d captions, more than %d", len(entries), MaxCaptionEntries)}
	}
	seen := map[string]CaptionEntry{}
	for i := range entries {
		e := &entries[i]
		e.File = file
		if err := checkCaptionEntry(e); err != nil {
			return nil, err
		}
		folded := strings.ToLower(e.Sound)
		if prev, dup := seen[folded]; dup {
			return nil, e.fail("sound %q repeats the entry at line %d", e.Sound, prev.Line)
		}
		seen[folded] = *e
	}
	return &CaptionTable{Captions: entries}, nil
}

func (e *CaptionEntry) fail(format string, args ...any) error {
	return &CaptionTableError{File: e.File, Line: e.Line, Column: e.Column, Msg: fmt.Sprintf(format, args...)}
}

// Place is the entry's file and line as file:line.
func (e CaptionEntry) Place() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d", e.File, e.Line)
	}
	return e.File
}

func checkCaptionEntry(e *CaptionEntry) error {
	e.Sound = strings.TrimSpace(e.Sound)
	if e.Sound == "" {
		return e.fail("a caption needs a sound: a clip name or a glob such as footstep_*")
	}
	if _, err := path.Match(e.Sound, ""); err != nil {
		return e.fail("sound %q is not a valid glob: %v", e.Sound, err)
	}
	if strings.TrimSpace(e.Text) == "" {
		return e.fail("sound %q needs caption text, such as [door creaks]", e.Sound)
	}
	if strings.ContainsAny(e.Text, "\r\n") {
		return e.fail("sound %q: caption text must be one line", e.Sound)
	}
	e.Text = strings.TrimSpace(e.Text)
	e.Kind = strings.ToLower(strings.TrimSpace(e.Kind))
	if e.Kind != "" && !slices.Contains(CaptionKinds, e.Kind) {
		return e.fail("sound %q: kind must be %s, got %q", e.Sound, strings.Join(CaptionKinds, ", "), e.Kind)
	}
	if s := strings.TrimSpace(e.MinInterval); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d < 0 {
			return e.fail("sound %q: minInterval must be a duration such as 500ms or 0s, got %q", e.Sound, e.MinInterval)
		}
		e.Interval, e.IntervalSet = d, true
	}
	if e.Key != "" {
		if err := CheckCaptionKey(e.Key); err != nil {
			return e.fail("sound %q: %v", e.Sound, err)
		}
	}
	return nil
}

// CheckCaptionKey refuses a key NSGo Game's l10n string tables refuse: empty, with surrounding spaces or with control characters.
func CheckCaptionKey(key string) error {
	switch {
	case key == "":
		return errors.New("key must not be empty")
	case strings.TrimSpace(key) != key:
		return fmt.Errorf("key %q must not have surrounding spaces", key)
	case strings.IndexFunc(key, unicode.IsControl) >= 0:
		return fmt.Errorf("key %q must not contain control characters", key)
	}
	return nil
}

func parseCaptionYAML(file string, data []byte) ([]CaptionEntry, error) {
	fail := func(n *yaml.Node, format string, args ...any) error {
		e := &CaptionTableError{File: file, Msg: fmt.Sprintf(format, args...)}
		if n != nil {
			e.Line, e.Column = n.Line, n.Column
		}
		return e
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, captionYAMLError(file, err)
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, fail(nil, "the file is empty")
	}
	doc := root.Content[0]
	list := doc
	switch doc.Kind {
	case yaml.MappingNode:
		list = nil
		for i := 0; i+1 < len(doc.Content); i += 2 {
			k := doc.Content[i]
			if k.Value != "captions" {
				return nil, fail(k, "unknown key %q: a captions table holds only captions", k.Value)
			}
			list = doc.Content[i+1]
		}
		if list == nil {
			return nil, fail(doc, "no captions list")
		}
	case yaml.SequenceNode:
	default:
		return nil, fail(doc, "expected a mapping with a captions list, or the list")
	}
	if list.Kind != yaml.SequenceNode {
		return nil, fail(list, "captions must be a list")
	}
	keys := captionEntryKeys()
	var out []CaptionEntry
	for _, item := range list.Content {
		if item.Kind != yaml.MappingNode {
			return nil, fail(item, "a caption must be a mapping of %s", strings.Join(keys, ", "))
		}
		for i := 0; i+1 < len(item.Content); i += 2 {
			k := item.Content[i]
			if !slices.Contains(keys, k.Value) {
				return nil, fail(k, "unknown key %q; a caption takes %s", k.Value, strings.Join(keys, ", "))
			}
			if v := item.Content[i+1]; v.Kind != yaml.ScalarNode {
				return nil, fail(v, "%s must be a string", k.Value)
			}
		}
		var e CaptionEntry
		if err := item.Decode(&e); err != nil {
			return nil, captionYAMLError(file, err)
		}
		e.Line, e.Column = item.Line, item.Column
		out = append(out, e)
	}
	return out, nil
}

func parseCaptionCSV(file string, data []byte) ([]CaptionEntry, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.Comment = '#'
	fail := func(line int, format string, args ...any) error {
		return &CaptionTableError{File: file, Line: line, Msg: fmt.Sprintf(format, args...)}
	}
	header, err := r.Read()
	if err == io.EOF {
		return nil, fail(0, "the file is empty")
	}
	if err != nil {
		return nil, captionCSVError(file, err)
	}
	keys := captionEntryKeys()
	cols := map[string]int{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		k := ""
		for _, want := range keys {
			if strings.EqualFold(h, want) {
				k = want
			}
		}
		if k == "" {
			return nil, fail(1, "unknown column %q; a captions table takes %s", h, strings.Join(keys, ", "))
		}
		if _, dup := cols[k]; dup {
			return nil, fail(1, "column %q appears twice", k)
		}
		cols[k] = i
	}
	for _, k := range []string{"sound", "text"} {
		if _, ok := cols[k]; !ok {
			return nil, fail(1, "the header has no %s column", k)
		}
	}
	var out []CaptionEntry
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, captionCSVError(file, err)
		}
		line, _ := r.FieldPos(0)
		if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
			continue
		}
		if len(row) > len(header) {
			return nil, fail(line, "the row has %d columns, the header %d", len(row), len(header))
		}
		cell := func(k string) string {
			if i, ok := cols[k]; ok && i < len(row) {
				return row[i]
			}
			return ""
		}
		out = append(out, CaptionEntry{Sound: cell("sound"), Text: cell("text"), Kind: cell("kind"), MinInterval: cell("minInterval"), Key: cell("key"), Line: line})
	}
	return out, nil
}

func captionCSVError(file string, err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return &CaptionTableError{File: file, Line: pe.StartLine, Msg: pe.Err.Error()}
	}
	return &CaptionTableError{File: file, Msg: err.Error()}
}

func captionYAMLError(file string, err error) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: unmarshal errors:\n")
	msg = strings.TrimSpace(strings.SplitN(msg, "\n", 2)[0])
	if m := captionYAMLLineErr.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		return &CaptionTableError{File: file, Line: line, Msg: m[2]}
	}
	return &CaptionTableError{File: file, Msg: strings.TrimPrefix(msg, "yaml: ")}
}

// Match returns the index of the entry that captions the clip name: an entry naming it exactly, else the first whose glob matches it, both ignoring case; ok is false when none does.
func (t *CaptionTable) Match(name string) (i int, ok bool) {
	if t == nil {
		return -1, false
	}
	lower := strings.ToLower(name)
	for i, e := range t.Captions {
		if strings.ToLower(e.Sound) == lower {
			return i, true
		}
	}
	for i, e := range t.Captions {
		if m, _ := path.Match(strings.ToLower(e.Sound), lower); m {
			return i, true
		}
	}
	return -1, false
}

// captionEntryKeys are the keys a caption takes, read from its description so the parser and kiln spec agree.
var captionEntryKeys = sync.OnceValue(func() []string {
	f, err := CaptionFormat()
	if err != nil {
		panic(err)
	}
	captions, _ := f.Root.Field("captions")
	return captions.Type.Elem.Obj.Keys()
})

var captionFormat = sync.OnceValues(func() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[CaptionTable](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "CaptionTable" {
				return "File"
			}
			return "Caption"
		},
		Notes: map[string]formspec.Note{
			"CaptionTable.captions":    {Required: true, Doc: "an exact clip name wins over globs; else the first matching glob"},
			"CaptionEntry.sound":       {Required: true, Doc: "clip name (the WAV's name without .wav) or path.Match glob, ignoring case; unique"},
			"CaptionEntry.text":        {Required: true, Doc: "English caption, such as [door creaks]"},
			"CaptionEntry.kind":        {Enum: CaptionKinds, Default: CaptionSFX, Doc: "NSGo Game caption kind"},
			"CaptionEntry.minInterval": {Doc: "duration before the caption shows again, such as 500ms; loops want one"},
			"CaptionEntry.key":         {Doc: "string table key; default captions.<text as a slug>, shared by equal texts"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "captions",
		Title: "kiln captions: *.captions.yaml, .json or .csv, sound-effect captions by clip name or glob that kiln audiopack -captions writes into *.sound.yaml files; run with kiln audiopack <dir> -o <out> -captions -captions-table <file>",
		Notes: []string{
			"Types: s string, [t] list. ! required, =default. A CSV takes the same keys as header columns.",
			"Sounds no entry matches get a caption derived from the file name, flagged for review.",
		},
		Root:    root,
		BareKey: "captions",
		Example: `captions:
  - {sound: footstep_*, text: "[footsteps]", minInterval: 1s}
  - {sound: door_creak, text: "[door creaks]", key: sfx.door.creak}
  - {sound: alarm, text: "[alarm blaring]", kind: important}
`,
	}, nil
})

// CaptionFormat describes the captions table kiln audiopack -captions-table reads, reflected from CaptionTable, for kiln spec captions.
func CaptionFormat() (*formspec.Format, error) { return captionFormat() }
