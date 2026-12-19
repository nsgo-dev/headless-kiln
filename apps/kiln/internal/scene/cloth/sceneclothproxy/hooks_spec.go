package sceneclothproxy

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// HooksFormat describes the kiln hook -hooks file, reflected from the Go type ParseHooksYAML decodes, for kiln spec hooks.
func HooksFormat() (*formspec.Format, error) {
	falloffs := make([]string, len(HookFalloffs))
	for i, f := range HookFalloffs {
		falloffs[i] = string(f)
	}
	root, _, err := formspec.FromStruct(reflect.TypeFor[HookSpec](), formspec.StructOptions{
		Name: func(string) string { return "Hook" },
		Notes: map[string]formspec.Note{
			"HookSpec.node":     {Required: true, Doc: "controller: an empty, any scene node or a joint"},
			"HookSpec.group":    {Doc: "vertices moved: joint:<name>, color:r|g|b|a or group:<name> of kiln hook -groups; default all"},
			"HookSpec.falloff":  {Default: string(HookFalloffNone), Enum: falloffs, Doc: "from center out to radius; other than none needs radius"},
			"HookSpec.radius":   {Doc: "> 0; the mesh's own units, world metres with uniform"},
			"HookSpec.strength": {Default: "1", Doc: "0..1"},
			"HookSpec.center":   {Unit: "m", Doc: "falloff centre in world space; default the controller's rest origin"},
			"HookSpec.uniform":  {Doc: "measure falloff in world space, unaffected by the mesh's scale"},
			"HookSpec.move":     {Unit: "m", Doc: "without -clip: move the controller from its rest"},
			"HookSpec.rotate":   {Unit: "deg", Doc: "without -clip: Euler XYZ turn about its origin"},
			"HookSpec.scale":    {Doc: "without -clip: about its origin, no axis 0"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "hooks",
		Title: "kiln hooks: *.hooks.yaml, Blender Hook modifiers pulling vertex groups after controller nodes; apply with kiln hook <model> -hooks <file> -o out.glb, or -clip <clip> to bake the controllers' motion",
		Notes: []string{
			"Types: s string, b bool, n number, v3 three numbers. ! required, =default. A key left out takes kiln hook's flag of that name.",
		},
		Root:    root,
		List:    true,
		Example: hooksExample,
	}, nil
}

const hooksExample = `- node: JawCtrl
  group: joint:Jaw
  falloff: smooth
  radius: 0.15
- node: BrowCtrl
  group: color:r
  strength: 0.5
  move: [0, 0.02, 0]
`
