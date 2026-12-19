package animrootmotion

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// MatAnimFormat describes the kiln matanim -spec file, reflected from the Go types ParseMatAnimYAML decodes, for kiln spec matanim.
func MatAnimFormat() (*formspec.Format, error) {
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	names := map[string]string{"MatAnimSpec": "File", "MatAnimCurve": "Curve", "MatAnimKey": "Key"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[MatAnimSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[MatAnimValue](): formspec.AnyOf(formspec.Num(), formspec.List(formspec.Num())),
		},
		Notes: map[string]formspec.Note{
			"MatAnimSpec.clip":       {Default: DefaultMatAnimClip, Doc: "clip written into, created when the model has none by that name"},
			"MatAnimSpec.fps":        {Default: "30", Doc: num(afcvMinFPS) + ".." + num(afcvMaxFPS) + "; bake rate of curves glTF cannot carry, frame unit of modifier parameters"},
			"MatAnimSpec.curves":     {Required: true, Doc: "at least one"},
			"MatAnimCurve.target":    {Required: true, Doc: "material:<name>.<property>, light:<node>.<property> or camera:<node>.<property> in glTF units, #N for an index"},
			"MatAnimCurve.keys":      {Required: true, Doc: "times increasing"},
			"MatAnimCurve.modifiers": {Doc: "F-curve modifiers top to bottom: stepped, noise, cycles or generator[:key=value,...]"},
			"MatAnimKey.t":           {Required: true, Unit: "s", Doc: ">= 0"},
			"MatAnimKey.value":       {Required: true, Doc: "a number, or one per component of a vector property"},
			"MatAnimKey.ease":        {Default: "linear", Doc: "to the next key: constant, bezier (Blender's auto-clamped) or an easing such as sine-in-out"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "matanim",
		Title: "kiln matanim: *.matanim.yaml, keyed material, light and camera properties written as KHR_animation_pointer channels; bake with kiln matanim <model.glb> -spec <file> -o out.glb",
		Notes: []string{
			"Types: s string, n number, [t] list. ! required, =default. Seconds; radians for angles.",
			"Properties: " + matAnimProperties() + ".",
			"Command-line flags of kiln matanim override clip and fps, and its -key curves follow the file's.",
		},
		Root:    root,
		BareKey: "curves",
		Example: matAnimExample,
	}, nil
}

// matAnimProperties lists the properties a target names by kind, a material's texture transforms folded into one entry.
func matAnimProperties() string {
	var kinds []string
	for _, kind := range []string{scenecore2.PointerMaterial, scenecore2.PointerLight, scenecore2.PointerCamera} {
		var props []string
		for _, p := range slices.Sorted(maps.Keys(scenecore4.PointerProps[kind])) {
			if scenecore4.PointerProps[kind][p].Textured == "" {
				props = append(props, p)
			}
		}
		if kind == scenecore2.PointerMaterial {
			props = append(props, "<"+strings.Join(slices.Sorted(maps.Keys(scenecore2.PointerTextures)), "|")+">.offset|scale|rotation")
		}
		kinds = append(kinds, kind+" "+strings.Join(props, ", "))
	}
	return strings.Join(kinds, "; ")
}

const matAnimExample = `clip: glow
curves:
  - target: material:Rune.emissiveStrength
    keys: [{t: 0, value: 1}, {t: 0.5, value: 6, ease: sine-in-out}, {t: 1, value: 1}]
    modifiers: [cycles]
  - target: material:Rune.baseColorFactor
    keys: [{t: 0, value: [1, 1, 1, 1]}, {t: 1, value: [1, 0.4, 0.2, 1]}]
`
