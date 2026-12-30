package authoruv

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// specSection is one object of a format's reference, such as Light: its lines as Spec has them, the names of its keys, ! after a required one, and its variants, such as the shapes of a sculpt's primitive.
type specSection struct {
	name, text string
	keys       []string
	variants   []specVariant
}

// specVariant is one variant of an object: its names, its line of the reference and the keys it cannot do without.
type specVariant struct {
	names    []string
	text     string
	required []string
}

const (
	// briefSpecSize is the size in bytes up to which SpecBrief writes a format's whole reference.
	briefSpecSize = 2500
	// maxReferred is how many bytes of the objects a section's keys take SpecSections writes after it.
	maxReferred = 1600
)

// specEssentials are the objects whose keys SpecBrief names after the file's own: those a first file of the format is made of.
var specEssentials = map[string][]string{
	"scene":     {"Layer", "Object"},
	"sculpt":    {"Primitive"},
	"cad":       {"Part"},
	"assembly":  {"Part"},
	"texture":   {"Layer"},
	"tilemap3d": {"Layer"},
}

// specGroups sorts the formats for SpecIndex; the first group's are described, the others' only named.
var specGroups = []struct {
	title string
	names []string
}{
	{"", []string{"sculpt", "cad", "assembly", "texture", "scene", "material", "animation", "cutscene", "reference", "tween", "pipeline"}},
	{"Rigs and animation", []string{"pose", "ragdoll", "rigidbody", "joints", "ikchain", "drivers", "rbf", "hooks", "matanim", "soundmap", "rigremap", "landmarks"}},
	{"Modelling", []string{"curve", "skin", "kitbash", "lattice", "trim", "hairguides", "pattern", "texlayer"}},
	{"Levels", []string{"scatter", "roadnet", "tilemap3d", "foliagerules", "soundscape", "link"}},
	{"Rules and budgets", []string{"surfacetype", "namelint", "budgetfit"}},
	{"2D and UI", []string{"strokes", "localize", "skeleton2d", "spriteshape", "statesmap", "portrait", "cardface", "cardset", "palette", "abilityicons", "achievements"}},
	{"Game data and jobs", []string{"batch", "character", "captions", "cuekit", "loottable", "movelist"}},
}

// SpecIndex returns what kiln spec prints without a format: the formats most work needs with what each is, and the names of the others; with full a line for each.
func SpecIndex(full bool) (string, error) {
	var b strings.Builder
	line := func(name string, short bool) error {
		title, err := formatTitle(name)
		if err != nil {
			return err
		}
		title = strings.TrimPrefix(title, "kiln "+name+": ")
		if short {
			title, _, _ = strings.Cut(title, "; ")
		}
		fmt.Fprintf(&b, "%s: %s\n", name, title)
		return nil
	}
	if full {
		b.WriteString("kiln spec <format> prints a format's reference; kiln schema <format> its JSON Schema.\n")
		for _, name := range formatNames {
			if err := line(name, false); err != nil {
				return "", err
			}
		}
		return b.String(), nil
	}
	b.WriteString("kiln spec <format> shows an example and the keys of a format, kiln spec <format> <section> one part of it.\n")
	for _, g := range specGroups {
		if g.title != "" {
			fmt.Fprintf(&b, "%s: %s\n", g.title, strings.Join(g.names, ", "))
			continue
		}
		for _, name := range g.names {
			if err := line(name, true); err != nil {
				return "", err
			}
		}
	}
	b.WriteString("kiln spec -full says what each is; kiln schema <format> writes its JSON Schema.\n")
	return b.String(), nil
}

// specParts returns the pieces of format name's reference: the lines it starts with, its objects and its example.
func specParts(name string) (head string, sections []specSection, example string, err error) {
	if !ValidFormat(name) {
		return "", nil, "", UnknownFormat(name)
	}
	if g, ok := gameFormats[name]; ok {
		data, err := Schema(name)
		if err != nil {
			return "", nil, "", err
		}
		var root map[string]any
		if err := json.Unmarshal(data, &root); err != nil {
			return "", nil, "", err
		}
		return g.head(), schemaSections(g, root), g.example, nil
	}
	f, err := kilnFormat(name)
	if err != nil {
		return "", nil, "", err
	}
	for _, o := range f.Objects() {
		s := specSection{name: o.Name, text: formspec.ObjectText(o)}
		for _, fd := range o.Fields {
			key := fd.Name
			if fd.Required {
				key += "!"
			}
			s.keys = append(s.keys, key)
		}
		for _, v := range o.Variants {
			sv := specVariant{names: append([]string{v.Name}, v.Aliases...), text: formspec.VariantText(o, v)}
			for _, p := range v.Params {
				if p.Required {
					first, _, _ := strings.Cut(p.Name, "|")
					sv.required = append(sv.required, first)
				}
			}
			s.variants = append(s.variants, sv)
		}
		sections = append(sections, s)
	}
	return formspec.Head(f), sections, f.Example, nil
}

// UnknownFormat is the error of a name that is no format, with the one it is a small typo of or the file extension of.
func UnknownFormat(name string) error {
	bare := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(name), "*."), ".yaml")
	if i := strings.LastIndexByte(bare, '.'); i >= 0 {
		bare = bare[i+1:]
	}
	if ValidFormat(bare) {
		return fmt.Errorf("unknown format %q; kiln spec %s describes that file", name, bare)
	}
	if near := formspec.Nearest(bare, formatNames); near != "" {
		return fmt.Errorf("unknown format %q; did you mean %s? kiln spec lists the formats", name, near)
	}
	return fmt.Errorf("unknown format %q (want %s)", name, strings.Join(formatNames, ", "))
}

// SpecBrief returns what kiln spec <name> prints: a whole small file first, then the names of the keys most files use and of the sections that hold the rest. A short reference comes whole.
func SpecBrief(name string) (string, error) {
	head, sections, example, err := specParts(name)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(head)
	if example != "" {
		b.WriteString("Example:\n" + strings.TrimSuffix(example, "\n") + "\n")
	}
	size := b.Len()
	for _, s := range sections {
		size += len(s.text)
	}
	if size <= briefSpecSize {
		for _, s := range sections {
			b.WriteString(s.text)
		}
		return b.String(), nil
	}
	b.WriteString("Keys by section (! required; kiln spec " + name + " <section or key> gives types, defaults and notes):\n")
	named := map[string]bool{}
	for i, s := range sections {
		if i == 0 || slices.Contains(specEssentials[name], s.name) {
			for _, k := range s.keys {
				named[strings.ToLower(strings.TrimSuffix(k, "!"))] = true
			}
		}
	}
	var others []string
	for i, s := range sections {
		if i > 0 && !slices.Contains(specEssentials[name], s.name) {
			// A section named after a key above, as Light is, is found by that key.
			if !named[strings.ToLower(s.name)] {
				others = append(others, s.name)
			}
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", s.name, strings.Join(s.ownKeys(), " "))
		if len(s.variants) > 0 {
			names := make([]string, len(s.variants))
			for i, v := range s.variants {
				names[i] = v.names[0]
				if len(v.required) > 0 {
					names[i] += " (" + strings.Join(v.required, "! ") + "!)"
				}
			}
			b.WriteString(" one of: " + strings.Join(names, ", ") + "\n")
		}
	}
	if len(others) > 0 {
		b.WriteString("Other sections: " + strings.Join(others, " ") + "\n")
	}
	b.WriteString("kiln spec " + name + " -full prints everything.\n")
	return b.String(), nil
}

// ownKeys returns the names of the keys of s that every variant shares: those its first line describes.
func (s specSection) ownKeys() []string {
	if len(s.variants) == 0 {
		return s.keys
	}
	first, _, _ := strings.Cut(s.text, "\n")
	return slices.DeleteFunc(slices.Clone(s.keys), func(k string) bool {
		k = strings.TrimSuffix(k, "!")
		return !strings.Contains(first, " "+k+":") && !strings.Contains(first, " "+k+"!") && !strings.Contains(first, ","+k) && !strings.Contains(first, " "+k+",") && !strings.Contains(first, " "+k+"|")
	})
}

// SpecSections returns the parts of format name's reference that topics name: an object such as Light, a variant such as tube, or a key such as detail, with the objects their keys take while those are short.
func SpecSections(name string, topics []string) (string, error) {
	_, sections, _, err := specParts(name)
	if err != nil {
		return "", err
	}
	byName := map[string]specSection{}
	for _, s := range sections {
		byName[s.name] = s
	}
	var b strings.Builder
	shown := map[string]bool{}
	show := func(names []string) {
		for _, n := range names {
			if !shown[n] {
				shown[n] = true
				b.WriteString(byName[n].text)
			}
		}
	}
	// refer writes the objects that text's keys take, when they are short.
	refer := func(text string) {
		var names []string
		size := 0
		for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if s, ok := byName[w]; ok && !shown[w] && !slices.Contains(names, w) {
				names = append(names, w)
				size += len(s.text)
			}
		}
		if size <= maxReferred {
			show(names)
			return
		}
		b.WriteString("See also sections " + strings.Join(names, " ") + "\n")
	}
	explain := func(names []string) {
		var text strings.Builder
		for _, n := range names {
			text.WriteString(byName[n].text)
		}
		show(names)
		refer(text.String())
	}
	for _, topic := range topics {
		if i := slices.IndexFunc(sections, func(s specSection) bool { return strings.EqualFold(s.name, topic) }); i >= 0 {
			explain([]string{sections[i].name})
			continue
		}
		found := false
		for _, s := range sections {
			for _, v := range s.variants {
				if !slices.Contains(v.names, strings.ToLower(topic)) {
					continue
				}
				found = true
				first, _, _ := strings.Cut(s.text, "\n")
				b.WriteString(first + "\n " + v.text + "\n")
				refer(v.text)
			}
		}
		if found {
			continue
		}
		if names := sectionsNamed(sections, topic); len(names) > 0 {
			explain(names)
			continue
		}
		for _, s := range sections {
			if text, ok := s.keyText(topic); ok {
				found = true
				fmt.Fprintf(&b, "%s has %s\n", s.name, text)
				refer(text)
			}
		}
		if !found {
			names := make([]string, len(sections))
			for i, s := range sections {
				names[i] = s.name
			}
			return "", fmt.Errorf("kiln spec %s has no section, variant or key %q; its sections are %s", name, topic, strings.Join(names, " "))
		}
	}
	return b.String(), nil
}

// keyText returns the part of s's text about its key topic: the name, type, default and note.
func (s specSection) keyText(topic string) (string, bool) {
	if !slices.ContainsFunc(s.keys, func(k string) bool { return strings.EqualFold(strings.TrimSuffix(k, "!"), topic) }) {
		return "", false
	}
	first, _, _ := strings.Cut(s.text, "\n")
	_, first, _ = strings.Cut(first, ": ")
	depth, start := 0, 0
	for i := 0; i <= len(first); i++ {
		if i < len(first) {
			switch first[i] {
			case '(', '[', '{':
				depth++
				continue
			case ')', ']', '}':
				depth--
				continue
			}
			if depth > 0 || !strings.HasPrefix(first[i:], ", ") {
				continue
			}
		}
		entry := strings.TrimPrefix(first[start:i], ", ")
		start = i
		// The first entry follows the object's description, which ends in a full stop.
		if j := strings.LastIndex(entry, ". "); j >= 0 {
			entry = entry[j+2:]
		}
		names, _, _ := strings.Cut(entry, ":")
		if slices.ContainsFunc(strings.FieldsFunc(names, func(r rune) bool { return r == ',' || r == '|' || r == '!' }), func(n string) bool { return strings.EqualFold(n, topic) }) {
			return entry, true
		}
	}
	return "", false
}

// sectionsNamed returns the sections topic names, which is no section's own name, ignoring case and a plural s: the one it is the plural of, else those with it as a word of their name, as light is of LightProbeGrid.
func sectionsNamed(sections []specSection, topic string) []string {
	fold := func(s string) string { return strings.TrimSuffix(strings.ToLower(s), "s") }
	var words []string
	for _, s := range sections {
		if fold(s.name) == fold(topic) {
			return []string{s.name}
		}
		if slices.ContainsFunc(camelWords(s.name), func(w string) bool { return fold(w) == fold(topic) }) {
			words = append(words, s.name)
		}
	}
	return words
}

// camelWords splits a name such as LightProbeGrid or Camera3D into its words.
func camelWords(name string) []string {
	var out []string
	start := 0
	for i, r := range name {
		if i > 0 && (unicode.IsUpper(r) || unicode.IsDigit(r)) {
			out = append(out, name[start:i])
			start = i
		}
	}
	return append(out, name[start:])
}
