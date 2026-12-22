// Package cligen is kiln gen's catalog of procedural generators: the mesh and texture commands that make an asset from their flags alone, run as kiln gen <family> <kind> instead of each being a command of kiln's table. A generator lives in the Generators of its internal/meshgen or internal/texgen package; the tools of those packages, which work on an input, stay in the table.
package cligen

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// The families of the catalog. A generator's command name is its family followed by its kind, as meshbackhoe is the mesh generator backhoe.
const (
	Mesh = "mesh"
	Tex  = "tex"
)

// Families are the catalog's families in the order kiln gen lists them.
var Families = []string{Mesh, Tex}

// familyNouns say what each family's generators make.
var familyNouns = map[string]string{
	Mesh: "game-ready GLB models",
	Tex:  "textures and PBR materials",
}

// Generator is one entry of the catalog.
type Generator struct {
	// Family is mesh or tex.
	Family string
	// Kind is what the generator makes, its command name without the family: backhoe for meshbackhoe.
	Kind string
	// Command is the generator as its package defines it, under its command name.
	Command *cliassemble2.Command
}

// ID is the generator as JSON documents name it, family/kind such as mesh/backhoe.
func (g Generator) ID() string { return g.Family + "/" + g.Kind }

// Name is the generator as kiln runs it, after kiln: gen mesh backhoe.
func (g Generator) Name() string { return clikit.GenCommand + " " + g.Family + " " + g.Kind }

// OldName is the command name the generator had in kiln's table before kiln gen held it, such as meshbackhoe.
func (g Generator) OldName() string { return g.Family + g.Kind }

// Named returns the generator's command under its kiln gen name, for its usage line, help and flags; its Define is the generator's own.
func (g Generator) Named() *cliassemble2.Command {
	c := *g.Command
	c.Name = g.Name()
	return &c
}

// Catalog holds every generator, sorted by family in the order of Families, then by kind.
var Catalog = build()

func build() []Generator {
	var gens []Generator
	add := func(family string, c *cliassemble2.Command) {
		kind, ok := strings.CutPrefix(c.Name, family)
		if !ok || kind == "" {
			panic(fmt.Sprintf("cligen: the %s generator %q is not named %s<kind>", family, c.Name, family))
		}
		gens = append(gens, Generator{Family: family, Kind: kind, Command: c})
	}
	for _, k := range meshGenerators {
		add(Mesh, cliassemble2.FromKit(k))
	}
	for _, k := range texGenerators {
		add(Tex, cliassemble2.FromKit(k))
	}
	for _, c := range texCommands() {
		add(Tex, c)
	}
	slices.SortFunc(gens, func(a, b Generator) int {
		return cmp.Or(cmp.Compare(slices.Index(Families, a.Family), slices.Index(Families, b.Family)), cmp.Compare(a.Kind, b.Kind))
	})
	return gens
}

// IsFamily reports whether name is one of the catalog's families.
func IsFamily(name string) bool { return slices.Contains(Families, name) }

// Lookup returns the generator of family and kind, or nil.
func Lookup(family, kind string) *Generator {
	i, ok := slices.BinarySearchFunc(Catalog, Generator{Family: family, Kind: kind}, func(a, b Generator) int {
		return cmp.Or(cmp.Compare(slices.Index(Families, a.Family), slices.Index(Families, b.Family)), cmp.Compare(a.Kind, b.Kind))
	})
	if !ok {
		return nil
	}
	return &Catalog[i]
}

// Count returns how many generators family has.
func Count(family string) int {
	n := 0
	for _, g := range Catalog {
		if g.Family == family {
			n++
		}
	}
	return n
}

// Moved returns the generator that the removed command name, such as meshbackhoe, became, if name is one.
func Moved(name string) (*Generator, bool) {
	for _, family := range Families {
		if kind, ok := strings.CutPrefix(name, family); ok && kind != "" {
			if g := Lookup(family, kind); g != nil {
				return g, true
			}
		}
	}
	return nil, false
}

// MovedMessage says where the removed command name went, such as "kiln meshbackhoe moved to kiln gen mesh backhoe", or returns "" when name was no generator.
func MovedMessage(name string) string {
	g, ok := Moved(name)
	if !ok {
		return ""
	}
	return fmt.Sprintf("kiln %s moved to kiln %s", name, g.Name())
}
