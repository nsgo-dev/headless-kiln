package clicore

import (
	"os"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

// genFlags are the flags each gen operation takes, besides -json.
var GenFlags = map[string][]string{
	"image":       {"o", "model", "size", "quality", "background", "ref", "base-url", "dry-run", "force", "timeout"},
	"turnaround":  {"o", "model", "size", "quality", "ref", "front", "views", "base-url", "dry-run", "force", "timeout"},
	"model":       {"o", "model", "view", "pbr", "faces", "format", "poll", "base-url", "dry-run", "force", "timeout"},
	"keys set":    {"open", "no-open"},
	"keys list":   {},
	"keys remove": {},
	"keys base":   {},
}

// genResult is the -json document of kiln gen image, turnaround and model.
type GenResult struct {
	JSONResult
	Operation string               `json:"operation"`
	Provider  string               `json:"provider"`
	Model     string               `json:"model"`
	Outputs   []gen.Output         `json:"outputs,omitempty"`
	Views     []gen.ViewOutput     `json:"views,omitempty"`
	DryRun    bool                 `json:"dryRun,omitempty"`
	Requests  []gen.RequestPreview `json:"requests,omitempty"`
	NeedsKey  *GenNeedsKey         `json:"needsKey,omitempty"`
	Warnings  []string             `json:"warnings,omitempty"`
}

// genNeedsKey tells a person, or an agent relaying to one, how to give kiln a provider's key.
type GenNeedsKey struct {
	Provider string `json:"provider"`
	Env      string `json:"env"`
	KeyPage  string `json:"keyPage"`
	Command  string `json:"command"`
}

// genOpts are the parsed flags of one gen run.
type GenOpts struct {
	Out, Model, Size, Quality, Background, Front, Views, BaseURL, Format string    `json:"-" yaml:"-" xml:"-"`
	Refs, ViewFlags                                                      MultiFlag `json:"-" yaml:"-" xml:"-"`
	Pbr, DryRun, Force, AsJSON, OpenPage, NoOpen                         bool      `json:"-" yaml:"-" xml:"-"`
	Faces                                                                int       `json:"-" yaml:"-" xml:"-"`
	Poll, Timeout                                                        time.Duration
}

// multiFlag is a repeatable string flag.
type MultiFlag []string

func (m *MultiFlag) String() string { return strings.Join(*m, ",") }

func (m *MultiFlag) Set(v string) error { *m = append(*m, v); return nil }

// loadCharacter reads a *.character.yaml, reporting its diagnostics.
func LoadCharacter(path string) (*gen.Character, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	c, ds := gen.ParseCharacter(path, data)
	return c, ds, nil
}

func IsCharacterFile(args []string) bool {
	return len(args) == 1 && strings.HasSuffix(strings.ToLower(args[0]), ".character.yaml")
}

// subjectOf returns the subject of the prompts and the character, if args name one.
func SubjectOf(args []string, doc *GenResult) (string, *gen.Character, error) {
	if len(args) == 0 {
		return "", nil, Usagef("gen %s takes a prompt or a *.character.yaml file", doc.Operation)
	}
	if !IsCharacterFile(args) {
		return strings.TrimSpace(strings.Join(args, " ")), nil, nil
	}
	c, ds, err := LoadCharacter(args[0])
	if err != nil {
		return "", nil, err
	}
	if len(ds) > 0 {
		doc.Diagnostics = ds
		return "", nil, ErrReported
	}
	return c.Subject(), c, nil
}

// turnaroundOf builds the turnaround a gen turnaround or kiln character run draws.
func TurnaroundOf(subject string, c *gen.Character, o *GenOpts) (*gen.Turnaround, error) {
	t := &gen.Turnaround{Subject: subject, Model: o.Model, Size: o.Size, Quality: o.Quality, Front: o.Front, Views: gen.DefaultViews}
	if c != nil {
		t.Pose, t.Avoid, t.Views = c.Pose, c.Avoid, c.Views
		t.Model = FirstNonEmpty(o.Model, c.Image.Model)
		t.Size = FirstNonEmpty(o.Size, c.Image.Size)
		t.Quality = FirstNonEmpty(o.Quality, c.Image.Quality)
	}
	t.Model = FirstNonEmpty(t.Model, gen.LookupProvider(gen.OpenAI).DefaultModel)
	t.Size = FirstNonEmpty(t.Size, gen.DefaultImageSize)
	t.Quality = FirstNonEmpty(t.Quality, gen.DefaultQuality)
	if o.Views != "" {
		t.Views = nil
		for v := range strings.SplitSeq(o.Views, ",") {
			v = strings.TrimSpace(v)
			if !slices.Contains(gen.CharacterViews, v) {
				return nil, Usagef("-views: unknown view %q; want %s", v, strings.Join(gen.CharacterViews, ", "))
			}
			t.Views = append(t.Views, v)
		}
	}
	for _, f := range o.Refs {
		in, err := gen.ReadInput(f, "reference")
		if err != nil {
			return nil, Usagef("-ref: %v", err)
		}
		t.Refs = append(t.Refs, in)
	}
	return t, nil
}

// previewTurnaround lists the requests a turnaround into dir sends, the edits naming the front image they wait for.
func PreviewTurnaround(r *gen.Runner, t *gen.Turnaround, dir string) []gen.RequestPreview {
	oc, _ := r.OpenAI(false)
	var out []gen.RequestPreview
	for _, req := range t.Pending(dir) {
		out = append(out, oc.Preview(req))
	}
	return out
}

type GenKeyStatus struct {
	Provider string `json:"provider"`
	Env      string `json:"env"`
	Set      bool   `json:"set"`
	From     string `json:"from,omitempty"`
	Masked   string `json:"masked,omitempty"`
	Base     string `json:"base"`
	BaseFrom string `json:"baseFrom"`
	KeyPage  string `json:"keyPage"`
}

type GenKeysResult struct {
	JSONResult
	Keys []GenKeyStatus `json:"keys"`
}

func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// slugName turns a character's name into a file name: lower case letters, digits and hyphens.
func SlugName(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimSuffix(b.String(), "-")
	if s == "" {
		return "character"
	}
	return s
}
