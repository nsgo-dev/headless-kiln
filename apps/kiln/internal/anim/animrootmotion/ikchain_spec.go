package animrootmotion

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// IKChainFormat describes the kiln ikchain -iks file, reflected from the Go types ParseIKChainYAML decodes, for kiln spec ikchain.
func IKChainFormat() (*formspec.Format, error) {
	// A target and an influence decode themselves from a scalar, a list or a mapping, so their mappings are reflected on their own.
	target, _, err := formspec.FromStruct(reflect.TypeFor[IKTarget](), formspec.StructOptions{
		Name: func(n string) string { return map[string]string{"IKTarget": "Target", "IKPathKey": "PathKey"}[n] },
		Notes: map[string]formspec.Note{
			"IKTarget.node":   {Doc: "one of node, point and path"},
			"IKTarget.point":  {Unit: "m", Doc: "world"},
			"IKTarget.path":   {Doc: "world points keyed in time order, linear between"},
			"IKPathKey.time":  {Unit: "s"},
			"IKPathKey.point": {Unit: "m"},
		},
	})
	if err != nil {
		return nil, err
	}
	influenceKey, _, err := formspec.FromStruct(reflect.TypeFor[IKInfluenceKey](), formspec.StructOptions{
		Name: func(string) string { return "InfluenceKey" },
		Notes: map[string]formspec.Note{
			"IKInfluenceKey.time":  {Unit: "s"},
			"IKInfluenceKey.value": {Doc: "0..1, linear between keys and held past the ends"},
		},
	})
	if err != nil {
		return nil, err
	}
	targetType := formspec.AnyOf(formspec.Str(), formspec.Vec(formspec.Num(), 3), formspec.Ref(target))
	names := map[string]string{"IKChainFile": "File", "IKConstraint": "IK", "IKBone": "Bone", "IKAxes": "Axes", "IKLimits": "Limits"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[IKChainFile](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[IKTarget]():    targetType,
			reflect.TypeFor[IKInfluence](): formspec.AnyOf(formspec.Num(), formspec.List(formspec.Ref(influenceKey))),
		},
		Notes: map[string]formspec.Note{
			"IKChainFile.iks":             {Required: true, Doc: "solved in order each frame, at least one"},
			"IKConstraint.name":           {Doc: "label in reports; default tip"},
			"IKConstraint.tip":            {Required: true, Doc: "node owning the constraint, Blender's owner bone"},
			"IKConstraint.chain":          {Doc: "bones in the chain, 0.." + strconv.Itoa(ikMaxChain) + "; 0 runs up to the root joint"},
			"IKConstraint.useTail":        {Doc: "default true: reach with the tip's tail: its child along +Y, or without a child a point as far on as its parent is back; false reaches with the tip's joint itself and starts the chain at its parent, and is the default for a childless tip on a rig whose joints do not point along their bones, such as a hand kiln rig fitted"},
			"IKConstraint.target":         {Required: true, Doc: "a node, a world [x, y, z] or a mapping"},
			"IKConstraint.pole":           {Doc: "what the chain bends towards, in the same forms"},
			"IKConstraint.poleAngle":      {Unit: "deg", Doc: "turns the pole about the chain's root-to-end axis"},
			"IKConstraint.iterations":     {Default: strconv.Itoa(IKDefaultIterations), Doc: "solver steps per frame, 1..100000"},
			"IKConstraint.tolerance":      {Default: strconv.FormatFloat(IKDefaultTolerance, 'g', -1, 64), Unit: "m", Doc: "stop once the end is this near"},
			"IKConstraint.weight":         {Default: "1", Doc: "position weight, 0.01..1"},
			"IKConstraint.rotationWeight": {Doc: "0..1; the last bone takes the target node's orientation"},
			"IKConstraint.stretch":        {Doc: "ik_stretch 0..1 of chain bones without their own"},
			"IKConstraint.influence":      {Default: "1", Doc: "0..1 over the clip's pose, or keys"},
			"IKConstraint.bones":          {Doc: "by node name, * for every chain bone without its own"},
			"IKBone.stiffness":            {Doc: "0.." + strconv.FormatFloat(ikMaxStiffness, 'g', -1, 64) + " per axis"},
			"IKBone.lock":                 {Doc: "axes x, y, z that do not turn"},
			"IKBone.limit":                {Unit: "deg", Doc: "[min, max] per axis of the Euler XYZ turn from rest, within -180..180"},
			"IKBone.stretch":              {Doc: "0..1"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "ikchain",
		Title: "kiln ikchain: *.ikchain.yaml, Blender Inverse Kinematics constraints baked into a clip; bake with kiln ikchain <rig.glb> -iks <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, vN N numbers, [t] list, {name:t} mapping. ! required, =default. World metres, seconds, degrees.",
		},
		Root:    root,
		BareKey: "iks",
		Example: ikChainExample,
	}, nil
}

const ikChainExample = `iks:
  - tip: hand_l
    chain: 3
    target: {path: [{time: 0, point: [0.4, 1.2, 0.3]}, {time: 1, point: [0.5, 1.5, 0.3]}]}
    pole: [0.3, 1.2, -0.5]
    influence: [{time: 0, value: 0}, {time: 0.2, value: 1}]
    bones:
      forearm_l: {lock: [y], limit: {x: [0, 150]}}
`
