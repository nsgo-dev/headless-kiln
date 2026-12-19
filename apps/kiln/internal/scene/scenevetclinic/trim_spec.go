package scenevetclinic

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// TrimFormat describes the *.trim.yaml file, reflected from the Go types ParseTrimSheetSpec decodes, for kiln spec trim.
func TrimFormat() (*formspec.Format, error) {
	names := map[string]string{"TrimSheetSpec": "File", "TrimStripSpec": "Strip"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[TrimSheetSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"TrimSheetSpec.width":           {Default: strconv.FormatFloat(DefaultTrimSheetWidth, 'g', -1, 64), Unit: "m", Doc: "world length one U unit spans, for tileU strips and hotspot texel density"},
			"TrimSheetSpec.size":            {Default: strconv.Itoa(DefaultTrimSheetSize), Unit: "px", Doc: "texture size padding counts in, 16..8192"},
			"TrimSheetSpec.padding":         {Unit: "px", Doc: "kept clear inside every strip edge"},
			"TrimSheetSpec.narrowThreshold": {Unit: "m", Doc: "narrow's widest short side; default " + strconv.FormatFloat(DefaultTrimNarrowThreshold, 'g', -1, 64) + " and only elongated or small faces"},
			"TrimSheetSpec.strips":          {Required: true, Doc: "tried in order; a face takes the first that matches"},
			"TrimStripSpec.name":            {Required: true, Doc: "unique"},
			"TrimStripSpec.u0":              {Doc: "0..1"},
			"TrimStripSpec.v0":              {Doc: "0..1"},
			"TrimStripSpec.u1":              {Doc: "0..1, above u0; 1 when u0 and u1 are left out"},
			"TrimStripSpec.v1":              {Doc: "0..1, above v0"},
			"TrimStripSpec.rect":            {Doc: "[u0, v0, u1, v1] in place of the four keys"},
			"TrimStripSpec.tileU":           {Doc: "repeat along U at world scale instead of fitting the band"},
			"TrimStripSpec.tileV":           {Doc: "trim hotspot may overflow the rect along V"},
			"TrimStripSpec.tags":            {Doc: "labels for trim hotspot -tags; tileable-u and tileable-v also set tileU and tileV"},
			"TrimStripSpec.padding":         {Unit: "px", Doc: "default the sheet's"},
			"TrimStripSpec.match":           {Default: "default", Doc: "clauses joined by +, all of which must hold: top, bottom, sides, narrow, narrow:<m>, material:<glob>, part:<glob>, height:[min,max] on the face centre's Y in m, or default for any face"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "trim",
		Title: "kiln trim: *.trim.yaml, trim-sheet layouts of named UV strips and the faces each takes; map with kiln trim map <model> -sheet <file>, preview with kiln trim guide <file>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. UVs 0..1; top and bottom faces point within 45 degrees of +Y and -Y, sides the rest.",
		},
		Root:    root,
		Example: trimExample,
	}, nil
}

const trimExample = `width: 2
size: 2048
padding: 4
strips:
  - {name: cap, v0: 0, v1: 0.25, tileU: true, match: top}
  - {name: trim, v0: 0.25, v1: 0.4, tileU: true, match: narrow}
  - {name: wall, rect: [0, 0.4, 1, 1], tileU: true}
`
