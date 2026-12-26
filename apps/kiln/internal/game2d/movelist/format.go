package movelist

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

const example = `version: 1
name: Kiln Fighter
buttons:
  - {label: P, action: punch}
  - {label: K, action: kick}
moves:
  - {name: Low Kick, input: 2K}
  - {name: Fireball, input: 236P}
  - {name: Dragon Punch, input: 623P, priority: 40}
  - {name: Sonic Boom, input: "[4]6P", charge: 40}
  - {name: Forward Dash, input: "66"}
  - {name: Throw, input: P+K}
combos:
  - {name: Fireball Cancel, sequence: [Low Kick, 236P], gap: 16}
`

// Format describes *.movelist.yaml for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	n := strconv.Itoa
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Name: strings.ToLower,
		Notes: map[string]formspec.Note{
			"File.version":         {Required: true, Doc: "1"},
			"File.name":            {Doc: "the sheet's title"},
			"File.input":           {Doc: "what the directions are read from", Default: "the actions up, down, left and right"},
			"File.buttons":         {Doc: "the labels inputs may use; without it, any"},
			"File.moves":           {Required: true},
			"Input.up":             {Doc: "action, as down, left and right"},
			"Input.axisX":          {Doc: "analog axis, positive right"},
			"Input.axisY":          {Doc: "analog axis, positive down unless yUp"},
			"Input.deadzone":       {Doc: "0..1 an axis must pass"},
			"Button.label":         {Required: true, Doc: "letters, such as P or HS"},
			"Button.action":        {Default: "the label in lower case", Doc: "NSGo Game input action"},
			"Button.color":         {Doc: "#rrggbb of the sheet"},
			"Defaults.window":      {Default: n(DefaultWindow), Doc: "for each motion entry after the first"},
			"Defaults.buffer":      {Default: n(DefaultBuffer), Doc: "how long after the motion its button may come"},
			"Defaults.charge":      {Default: n(DefaultCharge), Doc: "how long a charge is held"},
			"Defaults.chargeGrace": {Default: n(DefaultChargeGrace), Doc: "between releasing the charge and its motion"},
			"Defaults.pressWindow": {Default: n(DefaultPressWindow), Doc: "between the buttons of a + chord"},
			"Defaults.gap":         {Default: n(DefaultGap), Doc: "between a combo's moves"},
			"Move.name":            {Required: true},
			"Move.input":           {Required: true, Doc: "quote it when it starts with [ or is all digits"},
			"Move.clip":            {Default: "name", Doc: "kiln framedata clip to check it against"},
			"Move.window":          {Doc: "for the whole motion"},
			"Move.priority":        {Doc: "the higher of two moves that both match wins; longer motions rank higher by default"},
			"Combo.name":           {Required: true},
			"Combo.sequence":       {Required: true, Doc: "moves in order, by name or input"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "movelist",
		Title: "kiln movelist: *.movelist.yaml, a fighting game's moves in numpad notation; write an NSGo Game move set and a command-list sheet with kiln movelist <file>",
		Notes: []string{
			"Input: directions 1-9 as on a numpad, facing right (6 forward, 4 back, 2 down, 8 up, 5 neutral), then button labels: 236P a quarter circle, 623K, 2K a held direction, 66 a dash, [4]6P a charge, (23)6P either direction, P+K together, P/K either.",
			"Times are in steps of the game's fixed rate; a move's and a combo's replace the defaults. Types: s string, b bool, i integer, n number, [t] list. ! required, =default.",
			"A text file of name = input lines, a combo written a > b, works too.",
		},
		Root:    root,
		Example: example,
	}, nil
}
