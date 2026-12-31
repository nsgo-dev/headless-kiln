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

// specVariant is one variant of an object: its names, its line of the reference and the names of its keys, ! after a required one.
type specVariant struct {
	names []string
	text  string
	keys  []string
}

const (
	// briefSpecSize is the size in bytes up to which SpecBrief writes a format's whole reference.
	briefSpecSize = 2500
	// maxVariantKeys is how many keys of a variant SpecBrief names.
	maxVariantKeys = 8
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
	{"Modelling", []string{"geonodes", "curve", "skin", "kitbash", "lattice", "trim", "hairguides", "pattern", "texlayer"}},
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
				key, _, _ := strings.Cut(p.Name, "|")
				if p.Required {
					key += "!"
				}
				sv.keys = append(sv.keys, key)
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
				keys := v.keys
				if len(keys) > maxVariantKeys {
					keys = append(slices.Clone(keys[:maxVariantKeys]), "...")
				}
				if len(keys) > 0 {
					names[i] += " (" + strings.Join(keys, " ") + ")"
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

// SpecSections returns the parts of format name's reference that topics name: an object such as Light, a variant such as tube, or a key such as detail, with the objects their keys take while those are short. A topic that is a key as well as an object's name gives both, since the key may take another object: a scene's own camera is a 2D Camera, while that of an object takes a Camera3D.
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
	// keys writes which of the sections in from have the key topic and what it takes, and reports whether any does. Those that say the same of it share a line.
	keys := func(topic string, from []specSection) bool {
		var texts []string
		owners := map[string][]string{}
		for _, s := range from {
			if text, ok := s.keyText(topic); ok {
				if owners[text] == nil {
					texts = append(texts, text)
				}
				owners[text] = append(owners[text], s.name)
			}
		}
		for _, text := range texts {
			verb := " has "
			if len(owners[text]) > 1 {
				verb = " have "
			}
			b.WriteString(strings.Join(owners[text], ", ") + verb + text + "\n")
			refer(text)
		}
		return len(texts) > 0
	}
	// variantsWithKey writes the variants that alone take the key topic, as sweep takes path, and reports whether there are any.
	variantsWithKey := func(topic string) bool {
		found := false
		for _, s := range sections {
			for _, v := range s.variants {
				if slices.ContainsFunc(v.keys, func(k string) bool {
					return slices.ContainsFunc(strings.Split(strings.TrimSuffix(k, "!"), "|"), func(n string) bool { return strings.EqualFold(n, topic) })
				}) {
					found = true
					b.WriteString(s.name + " " + strings.TrimSpace(v.text) + "\n")
					refer(v.text)
				}
			}
		}
		return found
	}
	var usual []specSection
	for i, s := range sections {
		if i == 0 || slices.Contains(specEssentials[name], s.name) {
			usual = append(usual, s)
		}
	}
	for _, topic := range topics {
		if own := sectionNamed(sections, topic); own != "" {
			explain([]string{own})
			keys(topic, usual)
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
		if found || keys(topic, sections) || variantsWithKey(topic) {
			continue
		}
		if names := sectionsWithWord(sections, topic); len(names) > 0 {
			explain(names)
			continue
		}
		return "", unknownTopic(name, sections, topic)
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

// unknownTopic is the error of a topic that names nothing of format name: what it is a small typo of, or else the sections there are.
func unknownTopic(name string, sections []specSection, topic string) error {
	var names, all []string
	for _, s := range sections {
		names = append(names, s.name)
		all = append(all, s.name)
		for _, k := range s.keys {
			all = append(all, strings.TrimSuffix(k, "!"))
		}
		for _, v := range s.variants {
			all = append(all, v.names...)
		}
	}
	best, fewest := "", 0
	for _, n := range all {
		edits, ok := formspec.Typo(topic, n)
		// Two letters in the wrong order are two edits, and one slip all the same.
		if !ok && len(topic) >= 4 && formspec.Nearest(topic, []string{n}) != "" && sameLetters(topic, n) {
			edits, ok = 1, true
		}
		if ok && (best == "" || edits < fewest) {
			best, fewest = n, edits
		}
	}
	if best != "" {
		return fmt.Errorf("the %s format has no section or key %q; did you mean %s? kiln spec %s lists them", name, topic, best, name)
	}
	return fmt.Errorf("the %s format has no section or key %q; its sections are %s", name, topic, strings.Join(names, " "))
}

// sameLetters reports whether a and b are the same letters in some order, ignoring case.
func sameLetters(a, b string) bool {
	x, y := []byte(strings.ToLower(a)), []byte(strings.ToLower(b))
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// foldPlural returns s in lower case without a plural s.
func foldPlural(s string) string { return strings.TrimSuffix(strings.ToLower(s), "s") }

// sectionNamed returns the section topic is the name of, ignoring case and a plural s, or "".
func sectionNamed(sections []specSection, topic string) string {
	plural := ""
	for _, s := range sections {
		if strings.EqualFold(s.name, topic) {
			return s.name
		}
		if plural == "" && foldPlural(s.name) == foldPlural(topic) {
			plural = s.name
		}
	}
	return plural
}

// sectionsWithWord returns the sections with topic as a word of their name, as light is of LightProbeGrid, ignoring case and a plural s.
func sectionsWithWord(sections []specSection, topic string) []string {
	var names []string
	for _, s := range sections {
		if slices.ContainsFunc(camelWords(s.name), func(w string) bool { return foldPlural(w) == foldPlural(topic) }) {
			names = append(names, s.name)
		}
	}
	return names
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
