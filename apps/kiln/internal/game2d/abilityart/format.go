package abilityart

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"github.com/nsgo-dev/nsgo-game/pkg/tags"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

const example = `abilities:
  - id: fireball
    element: fire
    glyph: flame
    action: cast
    costs: [{resource: mana, amount: 20}]
    cooldown: 6s
    tags: [ability.fire]
    blockedBy: {any: [status.debuff.stun]}
    effects: [{effect: burn, to: target}]
  - {id: guard, glyph: shield, action: block, trigger: hold}
statuses:
  - {id: burn, kind: debuff, element: fire, glyph: flame, duration: 4s, maxStacks: 3, stacks: 2, remaining: 0.5}
`

// Format describes kiln abilityicons' spec file for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	// A tag query's terms decode themselves from a tag or a nested query.
	query := &formspec.Object{Name: "query", Doc: "a match of the caster's tags"}
	terms := formspec.List(formspec.AnyOf(formspec.Str(), formspec.Ref(query)))
	query.Fields = []formspec.Field{
		formspec.Key("all", terms).Note("every tag or nested query"),
		formspec.Key("any", terms).Note("at least one"),
		formspec.Key("none", terms).Note("not one"),
	}
	elements := formspec.Note{Enum: ElementIDs(), Default: ElementPhysical, Doc: "colours"}
	glyphs := formspec.Note{Enum: Glyphs, Required: true}
	root, objects, err := formspec.FromStruct(reflect.TypeFor[Spec](), formspec.StructOptions{
		Name: func(s string) string { return strings.ToLower(strings.TrimSuffix(s, "Ref")) },
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[time.Duration](): formspec.Str().Labeled("time"),
			reflect.TypeFor[tags.QueryDoc](): formspec.Ref(query),
		},
		Notes: map[string]formspec.Note{
			"Def.id":           {Required: true, Doc: "letters, digits, _ and -, unique among abilities and statuses"},
			"Def.action":       {Doc: "input action"},
			"Def.trigger":      {Enum: []string{string(ability.TriggerPress), string(ability.TriggerHold)}, Default: string(ability.TriggerPress)},
			"Def.charges":      {Default: "1", Doc: "more need recharge"},
			"Def.recharge":     {Doc: "for one charge"},
			"Def.tickInterval": {Doc: "of a channel"},
			"Def.tags":         {Doc: "tags it has while active"},
			"Def.requires":     {Doc: "must match to activate"},
			"Def.blockedBy":    {Doc: "must not match"},
			"Def.cancels":      {Doc: "active abilities it cancels, by their tags"},
			"Def.cues":         {Doc: "cue tags it fires; kiln cues"},
			"Def.params":       {Doc: "the game's own numbers"},
			"Ability.element":  elements,
			"Ability.glyph":    glyphs,
			"Cost.resource":    {Required: true},
			"Cost.amount":      {Required: true},
			"EffectRef.effect": {Required: true, Doc: "a status's id, or another effect of the game"},
			"EffectRef.to":     {Required: true, Enum: []string{string(ability.TargetSelf), string(ability.TargetOther)}},
			"Status.id":        {Required: true},
			"Status.kind":      {Required: true, Enum: []string{KindBuff, KindDebuff}},
			"Status.element":   elements,
			"Status.glyph":     glyphs,
			"Status.duration":  {Doc: "without one, until removed"},
			"Status.maxStacks": {Default: "1"},
			"Status.stacks":    {Default: "1", Doc: "the badge's count"},
			"Status.remaining": {Default: "1", Doc: "share of duration the ring shows left"},
		},
	})
	if err != nil {
		return nil, err
	}
	// Conditions are the version 1 form of requires and blockedBy, which the version 2 set the command writes refuses.
	a := objects["Ability"]
	a.Fields = slices.DeleteFunc(a.Fields, func(f formspec.Field) bool { return f.Name == "conditions" })
	return &formspec.Format{
		Name:  "abilityicons",
		Title: "kiln abilityicons: a YAML list of abilities and status effects and how their icons look; draw the icons and write NSGo Game's ability set and stats effects with kiln abilityicons <file>",
		Notes: []string{
			"Types: s string, i integer, n number, time a duration such as 500ms or 1m30s, [t] list, {name:t} mapping. ! required, =default. An ability's keys other than element and glyph are NSGo Game's ability definition.",
		},
		Root:    root,
		Example: example,
	}, nil
}
