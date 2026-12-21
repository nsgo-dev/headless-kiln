// Package loottable compiles kiln loottable files, drop tables with rarity tiers, target drop percentages, quantity ranges, nested tables and pity rules, into NSGo Game loot documents, and checks them by Monte Carlo simulation on NSGo Game's own loot.Roller.
package loottable

import (
	"bytes"
	"fmt"
	"io"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
	"go.yaml.in/yaml/v3"
)

// Version is the loottable file version Parse accepts.
const Version = 1

const fixSpec = "write the loot table file as version: 1 YAML with tables of entries, as kiln loottable documents"

// Spec is a kiln loottable file (*.loottable.yaml). Rarities replace the default tiers, rarest last; their order is the chart's and the report's.
type Spec struct {
	Version  int         `yaml:"version"`
	Rarities []Rarity    `yaml:"rarities,omitempty"`
	Tables   []TableSpec `yaml:"tables"`
}

// Rarity is one rarity tier and the colour the chart draws it in.
type Rarity struct {
	Name  string `yaml:"name" json:"name"`
	Color string `yaml:"color,omitempty" json:"color"`
}

// DefaultRarities are the tiers a file without rarities uses, rarest last.
var DefaultRarities = []Rarity{
	{Name: "common", Color: "#b4b9c2"},
	{Name: "uncommon", Color: "#3fbf4a"},
	{Name: "rare", Color: "#3a7bea"},
	{Name: "epic", Color: "#a452e8"},
	{Name: "legendary", Color: "#f28c1c"},
}

// TableSpec is one drop table. Rolls, Pity and the table and item names are NSGo Game's; Rarity is the tier of its entries that set none.
type TableSpec struct {
	Name       string      `yaml:"name"`
	Rarity     string      `yaml:"rarity,omitempty"`
	Rolls      *loot.Range `yaml:"rolls,omitempty"`
	Guaranteed []EntrySpec `yaml:"guaranteed,omitempty"`
	Entries    []EntrySpec `yaml:"entries,omitempty"`
	Pity       []loot.Pity `yaml:"pity,omitempty"`
}

// EntrySpec is one entry: an item, another table or nothing, with either a relative weight or a target percentage of the table's picks.
type EntrySpec struct {
	Item    string      `yaml:"item,omitempty"`
	Table   string      `yaml:"table,omitempty"`
	Nothing bool        `yaml:"nothing,omitempty"`
	Weight  *float64    `yaml:"weight,omitempty"`
	Percent *float64    `yaml:"percent,omitempty"`
	Count   *loot.Range `yaml:"count,omitempty"`
	Rarity  string      `yaml:"rarity,omitempty"`
}

// Label names the entry in reports: its item, table:<name> or nothing.
func (e EntrySpec) Label() string { return entryLabel(e.Item, e.Table) }

func entryLabel(item, table string) string {
	switch {
	case item != "":
		return item
	case table != "":
		return "table:" + table
	}
	return "nothing"
}

// Parse decodes a loottable file strictly: unknown fields, trailing documents and any version but 1 are refused with their position.
func Parse(data []byte) (*Spec, error) {
	s, err := parseSpec(data)
	if err != nil {
		return nil, loaderr.Locate(err, "", data, fixSpec)
	}
	return s, nil
}

func parseSpec(data []byte) (*Spec, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixSpec, "loottable: empty file")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var s Spec
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("loottable: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the file; remove the trailing --- document", "loottable: unexpected trailing YAML document")
	}
	if s.Version != Version {
		return nil, loaderr.Errorf("version", fmt.Sprintf("set version to %d", Version), "loottable: unsupported version %d (want %d)", s.Version, Version)
	}
	if len(s.Tables) == 0 {
		return nil, loaderr.Errorf("tables", "add at least one table under tables", "loottable: the file has no tables")
	}
	return &s, nil
}

// tiers returns the file's rarity tiers, rarest last.
func (s *Spec) tiers() []Rarity {
	if len(s.Rarities) == 0 {
		return DefaultRarities
	}
	return s.Rarities
}
