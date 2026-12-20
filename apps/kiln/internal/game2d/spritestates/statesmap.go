package spritestates

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// Map overrides how Build reads a file's tags: a *.statesmap.yaml file, which kiln aseprite import -states-map reads.
type Map struct {
	// Entry is the tag whose state the machine starts in.
	Entry string `yaml:"entry,omitempty"`
	// Roles give tags their role by exact tag name, none leaving one unmapped.
	Roles map[string]string `yaml:"roles,omitempty"`
	// Loop sets whether a tag's state loops by exact tag name.
	Loop map[string]bool `yaml:"loop,omitempty"`
	// Walk and Run are the |move.x| above which walk and run play; Fall the velocity.y above which a jump falls.
	Walk *float64 `yaml:"walk,omitempty"`
	Run  *float64 `yaml:"run,omitempty"`
	Fall *float64 `yaml:"fall,omitempty"`
}

// thresholds returns the map's walk, run and fall thresholds, or their defaults.
func (m *Map) thresholds() (walk, run, fall float64) {
	walk, run, fall = DefaultWalk, DefaultRun, DefaultFall
	if m.Walk != nil {
		walk = *m.Walk
	}
	if m.Run != nil {
		run = *m.Run
	}
	if m.Fall != nil {
		fall = *m.Fall
	}
	return walk, run, fall
}

// Thresholds returns the |move.x| thresholds above which walk and run play.
func (m *Map) Thresholds() (walk, run float64) {
	if m == nil {
		m = &Map{}
	}
	walk, run, _ = m.thresholds()
	return walk, run
}

// sortedKeys returns the tags the map's roles and loop name, sorted, each once.
func (m *Map) sortedKeys() []string {
	var keys []string
	for k := range m.Roles {
		keys = append(keys, k)
	}
	for k := range m.Loop {
		if _, dup := m.Roles[k]; !dup {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

// ParseMap decodes a states map strictly, refusing unknown keys, unknown roles and thresholds out of order.
func ParseMap(file string, data []byte) (*Map, error) {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%s: %s", file, fmt.Sprintf(format, args...))
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fail("the states map is empty")
	}
	var m Map
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fail("%v", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fail("one YAML document only")
	}
	for _, tag := range slices.Sorted(maps.Keys(m.Roles)) {
		r := m.Roles[tag]
		if r != RoleNone && !slices.Contains(Roles, r) {
			return nil, fail("roles: tag %q has role %q; want one of %v or none", tag, r, Roles)
		}
	}
	for _, v := range []struct {
		name string
		p    *float64
	}{{"walk", m.Walk}, {"run", m.Run}, {"fall", m.Fall}} {
		if v.p != nil && (math.IsNaN(*v.p) || math.IsInf(*v.p, 0)) {
			return nil, fail("%s must be a finite number", v.name)
		}
	}
	walk, run, _ := m.thresholds()
	if walk < 0 || run <= walk {
		return nil, fail("want 0 <= walk < run, got walk %v and run %v", walk, run)
	}
	return &m, nil
}

var mapFormat = sync.OnceValues(func() (*formspec.Format, error) {
	roles := append(slices.Clone(Roles), RoleNone)
	root, _, err := formspec.FromStruct(reflect.TypeFor[Map](), formspec.StructOptions{
		Name: func(string) string { return "File" },
		Notes: map[string]formspec.Note{
			"Map.entry": {Doc: "tag the machine starts in; default the idle tag"},
			"Map.roles": {Type: formspec.Map(formspec.Enum(roles...)), Doc: "role by exact tag name, overriding the name's; none leaves a tag unmapped"},
			"Map.loop":  {Doc: "loop by exact tag name, overriding Aseprite's repeat count and one-shot roles"},
			"Map.walk":  {Default: "0.1", Doc: "|move.x| above which walk plays"},
			"Map.run":   {Default: "0.6", Doc: "|move.x| above which run plays; above walk"},
			"Map.fall":  {Default: "0", Doc: "velocity.y (down) above which a jump falls"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "statesmap",
		Title: "kiln statesmap: *.statesmap.yaml, overrides of how kiln aseprite import -states maps an Aseprite file's tags to the roles of a 2D animation state machine; run with kiln aseprite import <file> -states <out>.states.yaml -states-map <file>",
		Notes: []string{
			"Types: s string, b bool, n number, {name:t} mapping. =default.",
			"Roles: idle, walk, run, jump, fall, land, attack (attack1..n chain as a combo), hurt, die, crouch, dash, climb.",
			"Tags the map leaves out take the role their name suggests, ignoring case, spaces, - and _.",
		},
		Root: root,
		Example: `entry: Idle Loop
roles: {Idle Loop: idle, Sword Slash: attack, Taunt: none}
loop: {Sword Slash: false}
walk: 0.2
run: 0.7
`,
	}, nil
})

// MapFormat describes the states map kiln aseprite import -states-map reads, reflected from Map, for kiln spec statesmap.
func MapFormat() (*formspec.Format, error) { return mapFormat() }
