// Package abilityart draws a game's ability and status-effect icons, with an ability's cooldown, disabled and not-enough-resource states and a status's buff or debuff border, duration ring and stack badge, and writes them as NSGo Game data: an ability set ability.Parse reads and the status effects as a stats file stats.Parse reads.
package abilityart

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"go.yaml.in/yaml/v3"
)

// Spec is the file kiln abilityicons reads: the abilities and the status effects to draw.
type Spec struct {
	Abilities []Ability `yaml:"abilities"`
	Statuses  []Status  `yaml:"statuses"`
}

// Ability is one ability: an NSGo Game ability.Def, written in its own YAML fields, plus how its icon looks.
type Ability struct {
	ability.Def `yaml:",inline"`
	// Element picks the icon's colours, one of Elements; empty is physical.
	Element string `yaml:"element"`
	// Glyph is the icon's picture, one of Glyphs.
	Glyph string `yaml:"glyph"`
}

// Status is one status effect, written to the stats file as a timed or infinite stats.Effect named by ID.
type Status struct {
	ID string `yaml:"id"`
	// Name is an optional display name, reported but not written to NSGo Game data, whose stats.Effect has no display name.
	Name string `yaml:"name"`
	// Kind is buff or debuff: the colour of the icon's border and the effect's granted tag, status.<kind>.<id>.
	Kind    string `yaml:"kind"`
	Element string `yaml:"element"`
	Glyph   string `yaml:"glyph"`
	// Duration is how long the effect lasts, 0 for until removed.
	Duration time.Duration `yaml:"duration"`
	// MaxStacks is the effect's stacking limit, 0 meaning 1.
	MaxStacks int `yaml:"maxStacks"`
	// Stacks is the count the icon's badge shows, 1 (no badge) to MaxStacks; 0 means 1.
	Stacks int `yaml:"stacks"`
	// Remaining is the fraction of Duration the icon's ring shows left, 0 to 1; nil means 1.
	Remaining *float64 `yaml:"remaining"`
}

// Status kinds.
const (
	KindBuff   = "buff"
	KindDebuff = "debuff"
)

// MaxEntries bounds the abilities and statuses of one spec together.
const MaxEntries = 256

// MaxIDLength is the longest ability or status ID, short enough that its state frames' names stay within NSGo Game's names.
const MaxIDLength = 48

// ParseSpec decodes a spec, refusing unknown fields and trailing documents, and checks it: unique IDs, known elements and glyphs, and each ability valid for NSGo Game's ability.Validate in a version 2 set.
func ParseSpec(data []byte) (*Spec, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("empty spec; list abilities and statuses")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var s Spec
	if err := dec.Decode(&s); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("one YAML document only; remove the trailing --- document")
	}
	return &s, s.Check()
}

// Check validates s and fills its defaults: element physical, MaxStacks and Stacks 1, Remaining 1.
func (s *Spec) Check() error {
	n := len(s.Abilities) + len(s.Statuses)
	switch {
	case n == 0:
		return errors.New("no abilities or statuses")
	case n > MaxEntries:
		return fmt.Errorf("%d abilities and statuses, more than %d", n, MaxEntries)
	}
	seen := map[string]string{}
	claim := func(where, id string) error {
		if err := checkID(id); err != nil {
			return fmt.Errorf("%s: id %w", where, err)
		}
		if prev, dup := seen[id]; dup {
			return fmt.Errorf("%s: id %q is also %s; abilities and statuses share the atlas, so give each a unique id", where, id, prev)
		}
		seen[id] = where
		return nil
	}
	for i := range s.Abilities {
		a := &s.Abilities[i]
		where := fmt.Sprintf("abilities[%d]", i)
		if err := claim(where, a.ID); err != nil {
			return err
		}
		if err := checkLook(where, &a.Element, a.Glyph); err != nil {
			return err
		}
		if err := ability.Validate(&ability.Set{Version: ability.CurrentVersion, Abilities: []ability.Def{a.Def}}); err != nil {
			return fmt.Errorf("%s (%s): %w", where, a.ID, err)
		}
	}
	for i := range s.Statuses {
		st := &s.Statuses[i]
		where := fmt.Sprintf("statuses[%d]", i)
		if err := claim(where, st.ID); err != nil {
			return err
		}
		if err := checkLook(where, &st.Element, st.Glyph); err != nil {
			return err
		}
		if st.Kind != KindBuff && st.Kind != KindDebuff {
			return fmt.Errorf("%s (%s): kind must be buff or debuff, got %q", where, st.ID, st.Kind)
		}
		if st.Duration < 0 || st.Duration > ability.MaxDuration {
			return fmt.Errorf("%s (%s): duration %v is outside 0..%v", where, st.ID, st.Duration, ability.MaxDuration)
		}
		if st.MaxStacks == 0 {
			st.MaxStacks = 1
		}
		if st.Stacks == 0 {
			st.Stacks = 1
		}
		switch {
		case st.MaxStacks < 1 || st.MaxStacks > 99:
			return fmt.Errorf("%s (%s): maxStacks must be 1 to 99, got %d", where, st.ID, st.MaxStacks)
		case st.Stacks < 1 || st.Stacks > st.MaxStacks:
			return fmt.Errorf("%s (%s): stacks must be 1 to maxStacks %d, got %d", where, st.ID, st.MaxStacks, st.Stacks)
		}
		if st.Remaining == nil {
			one := 1.0
			st.Remaining = &one
		}
		if r := *st.Remaining; !(r >= 0 && r <= 1) {
			return fmt.Errorf("%s (%s): remaining must be 0 to 1, got %v", where, st.ID, r)
		}
		if *st.Remaining < 1 && st.Duration == 0 {
			return fmt.Errorf("%s (%s): remaining needs a duration; an effect without one lasts until removed", where, st.ID)
		}
	}
	return nil
}

func checkLook(where string, element *string, glyph string) error {
	if *element == "" {
		*element = ElementPhysical
	}
	if _, ok := elementOf(*element); !ok {
		return fmt.Errorf("%s: element must be one of %s, got %q", where, strings.Join(ElementIDs(), ", "), *element)
	}
	if !slices.Contains(Glyphs, glyph) {
		return fmt.Errorf("%s: glyph must be one of %s, got %q", where, strings.Join(Glyphs, ", "), glyph)
	}
	return nil
}

// checkID holds an ID to a letter followed by ASCII letters, digits, '_' and '-': a valid NSGo Game ability ID, stats effect name and gameplay tag segment, without the '.' that separates a state frame's name.
func checkID(id string) error {
	if id == "" {
		return errors.New("is empty")
	}
	if len(id) > MaxIDLength {
		return fmt.Errorf("%q is %d bytes, more than %d", id, len(id), MaxIDLength)
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if i == 0 && !letter {
			return fmt.Errorf("%q must start with a letter", id)
		}
		if !letter && !(c >= '0' && c <= '9') && c != '_' && c != '-' {
			return fmt.Errorf("%q has %q; use ASCII letters, digits, '_' and '-'", id, c)
		}
	}
	return nil
}
