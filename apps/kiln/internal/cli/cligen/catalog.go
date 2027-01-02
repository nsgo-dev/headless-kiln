// Package cligen is kiln gen's catalog of procedural generators: the commands that make an asset from their flags alone, run as kiln gen <family> <kind> instead of each being a command of kiln's table. A mesh or tex generator lives in the Generators of its internal/meshgen or internal/texgen package, whose tools, which work on an input, stay in the table; the kit generators and those not named after their family are listed in commands.go.
package cligen

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// The families of the catalog. A generator of the internal/meshgen and internal/texgen packages is named its family followed by its kind, as meshbackhoe is the mesh generator backhoe.
const (
	Mesh = "mesh"
	Kit  = "kit"
	Tex  = "tex"
)

// Families are the catalog's families in the order kiln gen lists them.
var Families = []string{Mesh, Kit, Tex}

// familyNouns say what each family's generators make.
var familyNouns = map[string]string{
	Mesh: "game-ready GLB models",
	Kit:  "themed sets and whole places, most with a companion scene",
	Tex:  "textures and PBR materials",
}

// Generator is one entry of the catalog.
type Generator struct {
	// Family is mesh, kit or tex, or TopLevel for one of Makers.
	Family string
	// Kind is what the generator makes: backhoe for meshbackhoe, tavern for the kit generator tavern.
	Kind string
	// Command is the generator as its package defines it, under its command name.
	Command *cliassemble2.Command
}

// ID is the generator as JSON documents name it, family/kind such as mesh/backhoe.
func (g Generator) ID() string { return g.Family + "/" + g.Kind }

// Name is the generator as kiln runs it, after kiln: gen mesh backhoe, or uikit for one of Makers.
func (g Generator) Name() string {
	if g.Family == TopLevel {
		return g.Kind
	}
	return clikit.GenCommand + " " + g.Family + " " + g.Kind
}

// OldName is the command name the generator had in kiln's table before kiln gen held it, such as meshbackhoe or tavern.
func (g Generator) OldName() string { return g.Command.Name }

// Named returns the generator's command under its kiln gen name, for its usage line, help and flags; its Define is the generator's own.
func (g Generator) Named() *cliassemble2.Command {
	c := *g.Command
	c.Name = g.Name()
	return &c
}

// texturedKinds are the mesh generators whose models are nothing without their surface, so that they have it unless -textured=false.
var texturedKinds = []string{"crystal"}

// Catalog holds every generator, sorted by family in the order of Families, then by kind.
var Catalog = build()

func build() []Generator {
	var gens []Generator
	add := func(family, kind string, c *cliassemble2.Command) {
		if family == Mesh {
			withFinish(c, hd)
			maps := textured
			maps.on = slices.Contains(texturedKinds, kind)
			withFinish(c, maps)
		}
		if family != Tex {
			withSeparate(c, gripOf(family, kind))
		}
		c.OutDirShort()
		gens = append(gens, Generator{Family: family, Kind: kind, Command: c})
	}
	prefixed := func(family string, c *cliassemble2.Command) {
		kind, ok := strings.CutPrefix(c.Name, family)
		if !ok || kind == "" {
			panic(fmt.Sprintf("cligen: the %s generator %q is not named %s<kind>", family, c.Name, family))
		}
		add(family, kind, c)
	}
	for _, k := range meshGenerators {
		prefixed(Mesh, cliassemble2.FromKit(k))
	}
	for _, k := range texGenerators {
		prefixed(Tex, cliassemble2.FromKit(k))
	}
	for _, c := range texPrefixed {
		prefixed(Tex, c)
	}
	for _, l := range []struct {
		family   string
		commands []*cliassemble2.Command
	}{{Mesh, meshCommands}, {Kit, kitGenerators}, {Tex, texCommands}} {
		for _, c := range l.commands {
			add(l.family, cmp.Or(renamedKinds[c.Name], c.Name), c)
		}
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

// Moved returns the generator that the removed command name, such as meshbackhoe or tavern, became, if name is one.
func Moved(name string) (*Generator, bool) {
	for i := range Catalog {
		if Catalog[i].OldName() == name {
			return &Catalog[i], true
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
