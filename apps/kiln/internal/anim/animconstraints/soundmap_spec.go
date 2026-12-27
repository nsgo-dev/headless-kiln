package animconstraints

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// SoundMapFormat describes the kiln audiobake -maps file, reflected from the Go type ParseSoundMapYAML decodes, for kiln spec soundmap.
func SoundMapFormat() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[soundMapEntry](), formspec.StructOptions{
		Name: func(string) string { return "Map" },
		Notes: map[string]formspec.Note{
			"soundMapEntry.target": {Required: true, Doc: "<node>/translation.x|y|z, <node>/rotation.x|y|z in degrees, <node>/scale.x|y|z or <node>/morph:<name>; a node glob drives every match"},
			"soundMapEntry.min":    {Default: "0", Doc: "value written for silence"},
			"soundMapEntry.max":    {Default: "1", Doc: "value written for a full-scale envelope"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "soundmap",
		Title: "kiln soundmap: *.soundmap.yaml, channels a sound's envelope keys, each with its own range (Blender's Sound to Samples); bake with kiln audiobake <model> -sound <file.wav> -signal band -maps <file> -o out.glb",
		Notes: []string{
			"Types: s string, n number. ! required, =default. The envelope runs from 0, silent, to 1, full scale, mapped linearly onto min..max.",
		},
		Root:    root,
		List:    true,
		Example: soundMapExample,
	}, nil
}

const soundMapExample = `- {target: Speaker/scale.y, min: 1, max: 1.3}
- {target: "Bar*/translation.y", max: 0.5}
- target: Face/morph:mouth_open
`
