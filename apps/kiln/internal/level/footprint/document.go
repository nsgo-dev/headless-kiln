package footprint

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/placement"
	"go.yaml.in/yaml/v3"
)

// Merge returns a placement document of lattice holding fps and every footprint of existing (nil for none) that fps does not replace by name, sorted by name so the same footprints always encode to the same bytes. replaced names the footprints of existing that fps replaced. The document is validated.
func Merge(existing *placement.Document, lattice placement.Lattice, fps []placement.Footprint) (doc *placement.Document, replaced []string, err error) {
	doc = &placement.Document{Version: placement.Version, Lattice: lattice}
	names := map[string]bool{}
	for _, f := range fps {
		if names[f.Name] {
			return nil, nil, fmt.Errorf("two footprints are named %q", f.Name)
		}
		names[f.Name] = true
	}
	if existing != nil {
		if existing.Lattice != lattice {
			return nil, nil, fmt.Errorf("the document's lattice is %s, not %s", existing.Lattice, lattice)
		}
		for _, f := range existing.Footprints {
			if names[f.Name] {
				replaced = append(replaced, f.Name)
				continue
			}
			doc.Footprints = append(doc.Footprints, f)
		}
	}
	doc.Footprints = append(doc.Footprints, fps...)
	slices.SortStableFunc(doc.Footprints, func(a, b placement.Footprint) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(replaced)
	if err := placement.Validate(doc); err != nil {
		return nil, nil, err
	}
	return doc, replaced, nil
}

// TagRules are the tags a tag file gives one footprint, added to those of the flags.
type TagRules struct {
	Requires []string `yaml:"requires"`
	Forbids  []string `yaml:"forbids"`
	Adjacent []string `yaml:"adjacent"`
}

// ParseTags reads a tag file: a YAML mapping from footprint name to its requires, forbids and adjacent lists, such as `barn: {forbids: [water], adjacent: [road]}`. Unknown keys and trailing documents are refused.
func ParseTags(data []byte) (map[string]TagRules, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	out := map[string]TagRules{}
	if err := dec.Decode(&out); err != nil && err != io.EOF {
		return nil, fmt.Errorf("tags: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("tags: keep one YAML document in the file")
	}
	return out, nil
}

// Apply returns o with rules' tags added after its own.
func (rules TagRules) Apply(o Options) Options {
	add := func(have, more []string) []string {
		out := slices.Clone(have)
		for _, t := range more {
			out = appendTag(out, t)
		}
		return out
	}
	o.Requires, o.Forbids, o.Adjacent = add(o.Requires, rules.Requires), add(o.Forbids, rules.Forbids), add(o.Adjacent, rules.Adjacent)
	return o
}
