package cmda

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"go.yaml.in/yaml/v3"
)

// captionLocale is the locale of the caption text Kiln writes: English, the source language string tables translate from.
const captionLocale = "en"

// captionStringsFile is the NSGo Game string table -captions writes into -o.
const captionStringsFile = "captions." + captionLocale + ".yaml"

// derivedComment heads a derived caption in its .sound.yaml, so a writer sees it needs review.
const derivedComment = "kiln audiopack derived this caption from the file name; review the text in " + captionStringsFile + " and move it to -captions-table"

type audiopackCaption struct {
	Key           string `json:"key"`
	Text          string `json:"text,omitempty"`
	Kind          string `json:"kind"`
	MinIntervalMs int64  `json:"minIntervalMs,omitempty"`
	Source        string `json:"source"`
	Derived       bool   `json:"derived"`
	Entry         string `json:"entry,omitempty"`
	File          string `json:"file"`
}

type audiopackCaptions struct {
	Strings string `json:"strings,omitempty"`
	Merged  string `json:"merged,omitempty"`
	Missing int    `json:"missing"`
	Derived int    `json:"derived"`
}

// captionFlags are audiopack's -captions flags.
type captionFlags struct {
	on     bool
	table  string
	root   string
	merge  string
	wpm    float64
	derive bool
}

func defineCaptionFlags(fset *flag.FlagSet) *captionFlags {
	c := &captionFlags{}
	fset.BoolVar(&c.on, "captions", false, "write an NSGo Game <name>.sound.yaml with an accessibility caption beside each clip in -o, updating only the caption of one already there, and the caption text as the string table "+captionStringsFile)
	fset.StringVar(&c.table, "captions-table", "", "caption text, kind, minInterval and key by clip name or glob, from this `file` (.csv, .yaml or .json; kiln spec captions); other clips get captions derived from their names")
	fset.StringVar(&c.root, "captions-root", ".", "project root `dir` the .sound.yaml variant paths are relative to")
	fset.StringVar(&c.merge, "captions-merge", "", "also add the caption text to this kiln localize string table `file` (.csv) under the en column, creating it if needed; table captions replace a string, derived ones only fill a missing one")
	fset.Float64Var(&c.wpm, "captions-wpm", mediaaudioprep.DefaultCaptionWPM, "reading rate in `words` per minute for the caption-too-long check (BBC Subtitle Guidelines: 160 to 180)")
	fset.BoolVar(&c.derive, "captions-derive", true, "derive a caption from the file name for a clip the table and its .sound.yaml do not caption; false leaves it uncaptioned and reported")
	return c
}

// captionRun is the state of one audiopack -captions run.
type captionRun struct {
	flags  *captionFlags
	outDir string
	table  *mediaaudioprep.CaptionTable
	merge  *localize.Table
	checks []mediaaudioprep.CaptionCheck
}

// startCaptions checks the -captions flags and reads the table and the string table to merge into; it returns nil when -captions is off.
func startCaptions(c *captionFlags, fset *flag.FlagSet, outDir string) (*captionRun, error) {
	var stray []string
	fset.Visit(func(f *flag.Flag) {
		if strings.HasPrefix(f.Name, "captions-") {
			stray = append(stray, "-"+f.Name)
		}
	})
	if !c.on {
		if len(stray) > 0 {
			return nil, clikit.Usagef("%s needs -captions", strings.Join(stray, ", "))
		}
		return nil, nil
	}
	if outDir == "" {
		return nil, clikit.Usagef("-captions needs -o <dir>, where it writes a .sound.yaml beside each clip")
	}
	if c.wpm <= 0 || c.wpm > 1000 {
		return nil, clikit.Usagef("-captions-wpm must be above 0 and at most 1000, got %g", c.wpm)
	}
	if st, err := os.Stat(c.root); err != nil {
		return nil, clikit.Usagef("-captions-root: %v", err)
	} else if !st.IsDir() {
		return nil, clikit.Usagef("-captions-root %s is not a directory", c.root)
	}
	r := &captionRun{flags: c, outDir: outDir}
	if c.table != "" {
		data, err := os.ReadFile(c.table)
		if err != nil {
			return nil, err
		}
		if r.table, err = mediaaudioprep.ParseCaptionTable(c.table, data); err != nil {
			return nil, err
		}
	}
	if c.merge != "" {
		if !strings.EqualFold(filepath.Ext(c.merge), ".csv") {
			return nil, clikit.Usagef("-captions-merge takes a .csv string table, which holds every locale; got %q", c.merge)
		}
		data, err := os.ReadFile(c.merge)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			r.merge = localize.NewTable()
		case err != nil:
			return nil, err
		default:
			if r.merge, err = localize.ParseTable(c.merge, data); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

// clip captions one processed clip whose WAV is at wav, writing its .sound.yaml, and returns its report.
func (r *captionRun) clip(f mediaaudioprep.ClipFacts, wav string) (*audiopackCaption, error) {
	soundPath := filepath.Join(r.outDir, f.Name+".sound.yaml")
	var existing []byte
	var current *resource.Sound
	if data, err := os.ReadFile(soundPath); err == nil {
		if current, err = resource.ParseAs[*resource.Sound](data); err != nil {
			return nil, fmt.Errorf("%s: %w; fix or delete it so -captions can write the caption", soundPath, err)
		}
		existing = data
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	var cp *mediaaudioprep.Caption
	if i, ok := r.table.Match(f.Name); ok {
		c := mediaaudioprep.FromEntry(r.table.Captions[i], i, f.Name)
		cp = &c
	} else if current != nil && current.Caption != nil && !bytes.Contains(existing, []byte(derivedComment)) {
		// A caption a writer put in the file is kept; one an earlier run derived is derived again.
		c := mediaaudioprep.Caption{Key: current.Caption.Key, Kind: current.Caption.Kind, MinInterval: current.Caption.MinInterval, Source: mediaaudioprep.CaptionFromSound, Entry: -1}
		if c.Kind == "" {
			c.Kind = mediaaudioprep.CaptionSFX
		}
		if r.merge != nil {
			c.Text, _ = r.merge.Lookup(captionLocale, c.Key)
		}
		cp = &c
	} else if r.flags.derive {
		if c, ok := mediaaudioprep.DeriveCaption(f); ok {
			// A writer may have reviewed a derived caption in the string table already; keep their text.
			if r.merge != nil {
				if s, ok := r.merge.Lookup(captionLocale, c.Key); ok && s != "" {
					c.Text = s
				}
			}
			cp = &c
		}
	}
	r.checks = append(r.checks, mediaaudioprep.CaptionCheck{Facts: f, Caption: cp})

	if cp == nil && existing != nil {
		return nil, nil
	}
	var data []byte
	var err error
	switch {
	case cp != nil && cp.Source == mediaaudioprep.CaptionFromSound:
		// The caption is the file's own; leave the file as it is.
		data = existing
	case existing != nil:
		data, err = setSoundCaption(existing, cp)
	default:
		src, rerr := r.variantSource(wav)
		if rerr != nil {
			return nil, rerr
		}
		data, err = newSoundResource(src, cp)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", soundPath, err)
	}
	// The file must load as NSGo Game loads it.
	if _, err := resource.ParseAs[*resource.Sound](data); err != nil {
		return nil, fmt.Errorf("%s: the written sound resource does not load: %w", soundPath, err)
	}
	if !bytes.Equal(data, existing) {
		if err := mediaexr.WriteFileAtomic(soundPath, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
			return nil, err
		}
	}
	if cp == nil {
		return nil, nil
	}
	out := &audiopackCaption{Key: cp.Key, Text: cp.Text, Kind: cp.Kind, MinIntervalMs: cp.MinInterval.Milliseconds(), Source: cp.Source, Derived: cp.Derived(), File: soundPath}
	if cp.Source == mediaaudioprep.CaptionFromTable {
		out.Entry = r.table.Captions[cp.Entry].Place()
	}
	return out, nil
}

// variantSource is wav's slash-separated path relative to -captions-root, as a sound resource names its clips.
func (r *captionRun) variantSource(wav string) (string, error) {
	root, err := filepath.Abs(r.flags.root)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(wav)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	src := filepath.ToSlash(rel)
	if err != nil || !fs.ValidPath(src) || src == "." {
		return "", clikit.Usagef("%s is outside -captions-root %s; pass the project root that holds -o", wav, r.flags.root)
	}
	return src, nil
}

// finish checks every caption and writes the string table and the merged table; it returns the run's summary.
func (r *captionRun) finish() (*audiopackCaptions, []diag.Diagnostic, error) {
	ds := mediaaudioprep.CheckCaptions(r.checks, r.table, r.flags.wpm)
	sum := &audiopackCaptions{}
	strs := map[string]string{}
	var order []*mediaaudioprep.Caption
	for _, c := range r.checks {
		switch {
		case c.Caption == nil:
			sum.Missing++
			continue
		case c.Caption.Derived():
			sum.Derived++
		}
		if c.Caption.Text == "" {
			continue
		}
		if _, ok := strs[c.Caption.Key]; !ok {
			strs[c.Caption.Key] = c.Caption.Text
			order = append(order, c.Caption)
		}
	}
	if len(strs) > 0 {
		data, err := l10n.EncodeYAML(&l10n.StringTable{Version: l10n.StringTableVersion, Locale: captionLocale, Strings: strs})
		if err != nil {
			return nil, nil, err
		}
		p := filepath.Join(r.outDir, captionStringsFile)
		if err := mediaexr.WriteFileAtomic(p, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
			return nil, nil, err
		}
		sum.Strings = p
	}
	if r.merge != nil {
		for _, c := range order {
			if s, ok := r.merge.Lookup(captionLocale, c.Key); !ok || s == "" || c.Source == mediaaudioprep.CaptionFromTable {
				r.merge.Set(captionLocale, c.Key, strs[c.Key])
			}
		}
		if len(r.merge.Keys) > 0 {
			data, err := localize.MarshalCSV(r.merge)
			if err != nil {
				return nil, nil, err
			}
			if err := os.MkdirAll(filepath.Dir(r.flags.merge), 0o755); err != nil {
				return nil, nil, err
			}
			if err := mediaexr.WriteFileAtomic(r.flags.merge, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
				return nil, nil, err
			}
			sum.Merged = r.flags.merge
		}
	}
	return sum, ds, nil
}

// captionNodes are the key and value nodes of a sound resource's caption mapping.
func captionNodes(cp *mediaaudioprep.Caption) (key, value *yaml.Node) {
	key = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "caption"}
	if cp.Derived() {
		key.HeadComment = "# " + derivedComment
	}
	value = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	add := func(k, v string) {
		value.Content = append(value.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
	}
	add("key", cp.Key)
	add("kind", cp.Kind)
	if cp.MinInterval > 0 {
		add("minInterval", cp.MinInterval.String())
	}
	return key, value
}

// newSoundResource is a sound resource of the one clip src with the caption cp, which may be nil.
func newSoundResource(src string, cp *mediaaudioprep.Caption) ([]byte, error) {
	str := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
	variant := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{str("source"), str(src)}}
	doc := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		str("type"), str(string(resource.KindSound)),
		str("version"), {Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(resource.CurrentVersion)},
		str("variants"), {Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{variant}},
	}}
	if cp != nil {
		k, v := captionNodes(cp)
		doc.Content = append(doc.Content, k, v)
	}
	return encodeYAML(doc)
}

// setSoundCaption replaces the caption of the sound resource data with cp, or removes it when cp is nil, keeping every other key, its order and its comments.
func setSoundCaption(data []byte, cp *mediaaudioprep.Caption) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("want a mapping")
	}
	doc := root.Content[0]
	var content []*yaml.Node
	placed := false
	for i := 0; i+1 < len(doc.Content); i += 2 {
		if doc.Content[i].Value == "caption" {
			if cp != nil && !placed {
				k, v := captionNodes(cp)
				content = append(content, k, v)
				placed = true
			}
			continue
		}
		content = append(content, doc.Content[i], doc.Content[i+1])
	}
	if cp != nil && !placed {
		k, v := captionNodes(cp)
		content = append(content, k, v)
	}
	doc.Content = content
	return encodeYAML(&root)
}

func encodeYAML(n *yaml.Node) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// captionSummary is the text line of a clip's caption.
func captionSummary(c *audiopackCaption) string {
	var b strings.Builder
	fmt.Fprintf(&b, "caption %q", c.Key)
	if c.Text != "" {
		fmt.Fprintf(&b, " %q", c.Text)
	}
	fmt.Fprintf(&b, " (%s", c.Kind)
	if c.MinIntervalMs > 0 {
		fmt.Fprintf(&b, ", every %v at most", time.Duration(c.MinIntervalMs)*time.Millisecond)
	}
	b.WriteString(", ")
	switch c.Source {
	case mediaaudioprep.CaptionFromTable:
		b.WriteString("from " + c.Entry)
	case mediaaudioprep.CaptionFromDerived:
		b.WriteString("derived, review it")
	default:
		b.WriteString("kept from the .sound.yaml")
	}
	fmt.Fprintf(&b, ") -> %s", c.File)
	return b.String()
}
