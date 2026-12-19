package sewing

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Format describes the *.pattern.yaml file, reflected from the Go types Parse decodes, for kiln spec pattern.
func Format() (*formspec.Format, error) {
	names := map[string]string{"Pattern": "File", "SeamSide": "Side"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Pattern](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Pattern.version":    {Required: true, Doc: strconv.Itoa(Version)},
			"Pattern.name":       {Doc: "the garment's node name in the output"},
			"Pattern.fabric":     {Default: Fabrics[0].Name, Enum: FabricNames(), Doc: "the fabric of panels naming none"},
			"Pattern.panels":     {Required: true, Doc: "1 to " + strconv.Itoa(maxPanels)},
			"Pattern.seams":      {Doc: "each edge in one seam at most"},
			"Panel.name":         {Required: true, Doc: "unique"},
			"Panel.outline":      {Required: true, Doc: "3 to " + strconv.Itoa(maxPoints) + " points, closed; edge i runs from point i to i+1, the last back to the first"},
			"Panel.placement":    {Required: true},
			"Panel.grain":        {Default: "[0, 1]", Doc: "warp direction; edges along or across it stretch least, on the bias most"},
			"Panel.fabric":       {Enum: FabricNames()},
			"Panel.color":        {Doc: "sRGB #rrggbb over the fabric's colour"},
			"Panel.folds":        {Doc: "creases the cloth rests bent along"},
			"Panel.pins":         {Unit: "cm", Doc: "points held where they are when the seams weld"},
			"Point.at":           {Required: true, Unit: "cm"},
			"Point.through":      {Unit: "cm", Doc: "the edge to the next point is a circular arc through this point"},
			"Point.controls":     {Unit: "cm", Doc: "the edge to the next point is a Bézier curve: one control quadratic, two cubic"},
			"Placement.surface":  {Required: true, Enum: Surfaces, Doc: "torso surfaces put y = 0 at the top of the shoulders, arm ones at the shoulder joint, leg ones at the hip joint, y up the limb"},
			"Placement.offset":   {Unit: "cm", Doc: "x round the surface from its centre line, y along it"},
			"Placement.rotate":   {Unit: "deg", Doc: "counter-clockwise about the panel's origin, after mirror"},
			"Placement.mirror":   {Doc: "flip x, as the other sleeve of a pair"},
			"Placement.distance": {Default: strconv.FormatFloat(DefaultDistance, 'g', -1, 64), Unit: "cm", Doc: "clearance from the body"},
			"Placement.wrap":     {Doc: "a torso panel may run all the way round, as a waistband; arms and legs always wrap"},
			"Fold.from":          {Required: true, Unit: "cm", Doc: "an end on the outline moves its nearest outline point onto it"},
			"Fold.to":            {Required: true, Unit: "cm"},
			"Fold.angle":         {Required: true, Unit: "deg", Doc: "rest bend, 0 flat to 180 folded over"},
			"Seam.a":             {Required: true},
			"Seam.b":             {Required: true, Doc: "sewn to a point for point, so both sides run the same way round the garment"},
			"SeamSide.panel":     {Required: true},
			"SeamSide.edges":     {Required: true, Doc: "consecutive edge indices in outline order"},
			"SeamSide.reverse":   {Doc: "run the side from its last point to its first"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "pattern",
		Title: "kiln pattern: *.pattern.yaml, a garment's 2D sewing pattern: panels, where each starts round the body, and the seams joining them; sew and drape it with kiln garment <file> -body <skinned.glb>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required. Centimetres in the pattern's plane, x right and y up as the panel is seen from outside the garment.",
			"Fabrics: " + strings.Join(FabricNames(), ", ") + ". The body faces +Z, Y up; a left surface is the body's left, +X.",
		},
		Root:    root,
		Example: patternExample,
	}, nil
}

const patternExample = `version: 1
name: tube-top
fabric: cotton
panels:
  - name: front
    placement: {surface: front, offset: [0, -4]}
    outline: [{at: [-15, -25]}, {at: [15, -25]}, {at: [15, 0]}, {at: [-15, 0], controls: [[0, 3]]}]
  - name: back
    color: "#334455"
    placement: {surface: back, offset: [0, -4]}
    outline: [{at: [-15, -25]}, {at: [15, -25]}, {at: [15, 0]}, {at: [-15, 0]}]
seams:
  - {a: {panel: front, edges: [1]}, b: {panel: back, edges: [3], reverse: true}}
  - {a: {panel: front, edges: [3]}, b: {panel: back, edges: [1], reverse: true}}
`
