package animrootmotion

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// DriversFormat describes the kiln driver -drivers file, reflected from the Go types ParseDriverYAML decodes, for kiln spec drivers.
func DriversFormat() (*formspec.Format, error) {
	names := map[string]string{"DriverFile": "File", "DriverTarget": "Target", "DriverVariable": "Variable"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[DriverFile](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"DriverFile.drivers":          {Required: true, Doc: "evaluated in order each frame, at least one"},
			"Driver.target":               {Required: true},
			"Driver.type":                 {Default: DriverScripted, Enum: DriverTypes, Doc: "the others combine the variables, at least one"},
			"Driver.expression":           {Doc: "scripted only, required: a formula over the variables, with radians() and degrees()"},
			"Driver.variables":            {Doc: "names unique"},
			"DriverTarget.node":           {Required: true},
			"DriverTarget.channel":        {Required: true, Doc: "loc_x..loc_z, rot_x..rot_z (Euler radians), scale_x..scale_z or morph:<name or index>"},
			"DriverTarget.rotationMode":   {Default: "auto", Enum: DriverRotationModes[:7], Doc: "Euler order of a rot_* target; auto is xyz"},
			"DriverVariable.name":         {Required: true, Doc: "identifier the expression reads"},
			"DriverVariable.type":         {Required: true, Enum: DriverVarTypes, Doc: "single_prop and transform read node's channel, rotation_diff (radians) and distance compare nodes"},
			"DriverVariable.node":         {Doc: "single_prop and transform"},
			"DriverVariable.channel":      {Doc: "as target's; transform also rot_w with quaternion, single_prop a morph"},
			"DriverVariable.nodes":        {Doc: "two node names, rotation_diff and distance"},
			"DriverVariable.space":        {Default: "world", Enum: driverSpaces, Doc: "transform and distance"},
			"DriverVariable.rotationMode": {Default: "auto", Enum: DriverRotationModes, Doc: "transform only: an Euler order, quaternion components or the swing and twist about one axis"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "drivers",
		Title: "kiln drivers: *.drivers.yaml, Blender drivers setting node channels and morph weights from other channels; bake with kiln driver <rig.glb> -drivers <file> -o out.glb",
		Notes: []string{
			"Types: s string, [t] list. ! required, =default. Radians and metres.",
			"kiln driver -driver writes one driver on a line, after the file's.",
		},
		Root:    root,
		BareKey: "drivers",
		Example: driversExample,
	}, nil
}

const driversExample = `drivers:
  - target: {node: Body, channel: 'morph:elbow_fix'}
    expression: clamp((bend - radians(20)) / radians(70), 0, 1)
    variables:
      - {name: bend, type: rotation_diff, nodes: [UpperArm, Forearm]}
  - target: {node: Twist, channel: rot_y}
    type: average
    variables:
      - {name: a, type: transform, node: Forearm, channel: rot_y, space: local, rotationMode: swing_twist_y}
`
