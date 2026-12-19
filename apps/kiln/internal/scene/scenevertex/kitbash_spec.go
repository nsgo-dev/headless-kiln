package scenevertex

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// KitbashFormat describes the *.kitbash.yaml file, reflected from the Go types ParseKitbashSpec decodes, for kiln spec kitbash.
func KitbashFormat() (*formspec.Format, error) {
	names := map[string]string{"KitbashSpec": "File", "KitbashSlot": "Slot", "KitbashOption": "Option", "KitbashPalette": "Palette", "KitbashMaterialOverride": "Override"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[KitbashSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"KitbashSpec.name":                          {Default: "kitbash", Doc: "variant scenes are named <name>_variant_NNN"},
			"KitbashSpec.slots":                         {Required: true, Doc: "at least one"},
			"KitbashSpec.palettes":                      {Doc: "one is picked per variant by weight, or by kiln kitbash -palette"},
			"KitbashSlot.name":                          {Required: true, Doc: "unique"},
			"KitbashSlot.attachTo":                      {Doc: "parent slot; no cycles; default the origin"},
			"KitbashSlot.attachFace":                    {Default: "top", Doc: "top, bottom, front, back, left or right to sit flush on that side of the parent's bounds, or socket:<node> to hang under that node of the parent; needs attachTo"},
			"KitbashSlot.offset":                        {Unit: "m", Doc: "added to the attachment, or the position without attachTo"},
			"KitbashSlot.rotation":                      {Unit: "deg", Doc: "Euler XYZ"},
			"KitbashSlot.rotationJitter":                {Unit: "deg", Doc: "random +- per axis, >= 0"},
			"KitbashSlot.scale":                         {Default: "[1, 1, 1]", Doc: "> 0"},
			"KitbashSlot.scaleRange":                    {Doc: "[min, max] random uniform scale factor, 0 < min <= max; not with scaleJitter"},
			"KitbashSlot.scaleJitter":                   {Doc: "random uniform scale factor 1 +- this, 0..1"},
			"KitbashSlot.optional":                      {Doc: "placed half the time unless chance is set"},
			"KitbashSlot.chance":                        {Default: "1", Doc: "probability the slot is placed, 0..1"},
			"KitbashSlot.options":                       {Required: true, Doc: "candidate parts, one picked by weight"},
			"KitbashOption.file":                        {Required: true, Doc: "model path relative to the kitbash file"},
			"KitbashOption.weight":                      {Default: "1", Doc: ">= 0; 0 counts as 1"},
			"KitbashPalette.name":                       {Required: true, Doc: "unique"},
			"KitbashPalette.weight":                     {Default: "1", Doc: ">= 0; 0 counts as 1"},
			"KitbashPalette.overrides":                  {Doc: "by glob on material names"},
			"KitbashMaterialOverride.color":             {Doc: "base colour '#rrggbb' or '#rrggbbaa'"},
			"KitbashMaterialOverride.roughness":         {Doc: "0..1"},
			"KitbashMaterialOverride.metallic":          {Doc: "0..1"},
			"KitbashMaterialOverride.emissive":          {Doc: "'#rrggbb'"},
			"KitbashMaterialOverride.emissiveIntensity": {Doc: ">= 0"},
			"KitbashMaterialOverride.alphaMode":         {Enum: []string{"opaque", "mask", "blend"}},
			"KitbashMaterialOverride.rename":            {Doc: "new material name"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "kitbash",
		Title: "kiln kitbash: *.kitbash.yaml, modular parts in slots combined into seeded random variants; build with kiln kitbash <file> -o out.glb, or -count N -out-dir <dir>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list, {name:t} mapping. ! required, =default. Metres, degrees.",
		},
		Root:    root,
		Example: kitbashExample,
	}, nil
}

const kitbashExample = `slots:
  - name: body
    options:
      - {file: parts/hull_a.glb, weight: 2}
      - {file: parts/hull_b.glb}
  - name: turret
    attachTo: body
    attachFace: top
    rotationJitter: [0, 30, 0]
    scaleRange: [0.9, 1.1]
    options:
      - {file: parts/turret.glb}
  - name: antenna
    attachTo: turret
    attachFace: socket:socket_antenna
    chance: 0.5
    options:
      - {file: parts/antenna.glb}
palettes:
  - name: desert
    overrides:
      "paint*": {color: '#c8a46e', roughness: 0.7}
`
