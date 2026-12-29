package cardface

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// CardSetFormat describes NSGo Game's card set, the file kiln cardface draws, reflected from the type deck.ParseCardSet decodes so that its keys are the ones the pinned NSGo Game reads, for kiln spec cardset.
func CardSetFormat() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[deck.CardSet](), formspec.StructOptions{
		Name: func(n string) string {
			switch n {
			case "CardSet":
				return "File"
			case "Definition":
				return "Card"
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"CardSet.version":     {Required: true, Doc: "1"},
			"Definition.id":       {Required: true, Doc: "unique; names the PNG"},
			"Definition.name":     {Doc: "display name or its key in the string tables"},
			"Definition.cost":     {Default: "0", Doc: "energy, 0 or more"},
			"Definition.type":     {Doc: "the game's own, such as attack or skill"},
			"Definition.rarity":   {Doc: "the game's own, such as common or rare"},
			"Definition.target":   {Enum: deck.Targets()},
			"Definition.keywords": {Doc: "such as exhaust or retain"},
			"Definition.upgrade":  {Doc: "id of the card in this file it becomes"},
			"Definition.effects":  {Doc: "in the order they happen"},
			"Definition.art":      {Doc: "image, relative to this file"},
			"Definition.text":     {Doc: "rules text or its key; {amount} fills in an effect's argument; default written from the effects"},
			"Definition.flavor":   {Doc: "flavour text or its key"},
			"Definition.attrs":    {Doc: "the game's own attributes, such as faction"},
			"Effect.op":           {Required: true, Enum: deck.Operations()},
			"Effect.args":         {Type: formspec.Map(formspec.Any()), Doc: "the operation's values: damage and block amount, draw count, apply status and stacks"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "cardset",
		Title: "kiln cardset: an NSGo Game card set (version 1), the cards of a card game as its rules read them; draw their faces with kiln cardface <cards.yaml>",
		Notes: []string{
			"Types: s string, i integer, n number, b bool, [t] list, {name:t} mapping. ! required, =default. No other key is allowed; what only the picture needs goes in the layout (kiln spec cardface).",
		},
		Root: root,
		Example: `version: 1
cards:
  - id: strike
    name: Strike
    cost: 1
    type: attack
    rarity: common
    target: one_enemy
    upgrade: strike_plus
    text: Deal {amount} damage.
    effects: [{op: damage, args: {amount: 6}}]
  - id: strike_plus
    name: Strike+
    cost: 1
    type: attack
    rarity: common
    target: one_enemy
    keywords: [retain]
    text: Deal {amount} damage.
    effects: [{op: damage, args: {amount: 9}}]
`,
	}, nil
}

// CardSetKeysFix is the fix of a card set with a key it does not take: the keys of each part of it, and where they are described.
func CardSetKeysFix() (string, error) {
	f, err := CardSetFormat()
	if err != nil {
		return "", err
	}
	var parts []string
	for _, o := range f.Objects() {
		parts = append(parts, strings.ToLower(o.Name)+": "+strings.Join(o.Keys(), ", "))
	}
	return "use the keys a card set has (" + strings.Join(parts, "; ") + "), as kiln spec cardset shows", nil
}
