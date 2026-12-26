package loottable

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loot"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

const example = `version: 1
tables:
  - name: chest
    rolls: {min: 1, max: 2}
    guaranteed:
      - {item: gold, count: {min: 20, max: 50}}
    entries:
      - {item: potion, percent: 70, count: 2}
      - {table: gear, percent: 25}
      - {nothing: true, percent: 5}
    pity:
      - {name: gear, table: gear, guaranteeAt: 10}
  - name: gear
    rarity: rare
    entries:
      - {item: iron-sword, weight: 3}
      - {item: dragon-blade, weight: 1, rarity: legendary}
`

// Format describes *.loottable.yaml for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	tiers := make([]string, len(DefaultRarities))
	for i, r := range DefaultRarities {
		tiers[i] = r.Name
	}
	// loot.Range decodes itself from an integer or a min and max mapping.
	between := &formspec.Object{Name: "range", Fields: []formspec.Field{formspec.Key("min", formspec.Int()).Req(), formspec.Key("max", formspec.Int()).Req()}}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Spec](), formspec.StructOptions{
		Name:  func(s string) string { return strings.ToLower(strings.TrimSuffix(s, "Spec")) },
		Types: map[reflect.Type]*formspec.Type{reflect.TypeFor[loot.Range](): formspec.AnyOf(formspec.Int(), formspec.Ref(between))},
		Notes: map[string]formspec.Note{
			"Spec.version":         {Required: true, Doc: "1"},
			"Spec.rarities":        {Default: strings.Join(tiers, ", "), Doc: "tiers, rarest last"},
			"Spec.tables":          {Required: true},
			"Rarity.name":          {Required: true},
			"Rarity.color":         {Required: true, Doc: "#rrggbb of the chart"},
			"TableSpec.name":       {Required: true},
			"TableSpec.rarity":     {Doc: "tier of entries that set none"},
			"TableSpec.rolls":      {Default: "1", Doc: "picks each time the table is rolled"},
			"TableSpec.guaranteed": {Doc: "always dropped, once a roll of the table; no weight or percent"},
			"TableSpec.entries":    {Doc: "what a pick chooses from"},
			"EntrySpec.item":       {Doc: "item ID; -items checks it"},
			"EntrySpec.table":      {Doc: "table to roll instead"},
			"EntrySpec.nothing":    {Doc: "a pick that drops nothing"},
			"EntrySpec.weight":     {Doc: "relative weight"},
			"EntrySpec.percent":    {Doc: "chance of a pick; a table's sum to 100"},
			"EntrySpec.count":      {Default: "1"},
			"Pity.name":            {Required: true},
			"Pity.item":            {Doc: "the entry it guarantees"},
			"Pity.table":           {Doc: "the entry it guarantees"},
			"Pity.guaranteeAt":     {Doc: "picks without it, the last of which must drop it"},
			"Pity.softFrom":        {Doc: "pick from which its weight grows"},
			"Pity.softStep":        {Doc: "weight added a pick from softFrom"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "loottable",
		Title: "kiln loottable: *.loottable.yaml, drop tables with rarity tiers, target percentages, nested tables and pity; write an NSGo Game loot document with kiln loottable <file> -o game.loot.yaml",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default. An entry names one of item, table and nothing, and a table's entries take either weight or percent, not both. A pity rule names the item or the table of one of its table's entries.",
		},
		Root:    root,
		Example: example,
	}, nil
}
