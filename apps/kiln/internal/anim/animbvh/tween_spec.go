package animbvh

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// TweenFormat describes the kiln clip tween -spec file, reflected from the Go types ParseTweenSpec decodes, for kiln spec tween.
func TweenFormat() (*formspec.Format, error) {
	names := map[string]string{"TweenSpec": "File", "TweenKey": "Key", "BonePose": "Bone"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[TweenSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"TweenSpec.name":         {Default: EditTween, Doc: "clip name; -name overrides"},
			"TweenSpec.fps":          {Default: "30", Doc: "0..240; -fps overrides"},
			"TweenSpec.keys":         {Required: true, Doc: "at least one, in time order"},
			"TweenKey.t":             {Required: true, Unit: "s", Doc: ">= 0, not before the previous key's t + hold"},
			"TweenKey.hold":          {Unit: "s", Doc: "keep the pose this long before moving on"},
			"TweenKey.pose":          {Doc: "*.pose.yaml path relative to this file"},
			"TweenKey.bones":         {Doc: "by bone name, over pose's; bones neither sets keep their rest"},
			"TweenKey.morph":         {Doc: "weight by morph target"},
			"TweenKey.ease":          {Default: "linear", Doc: "curve to the next key: linear, step, constant, sine, quad, cubic, quart, quint, expo, circ, back, bounce or elastic, optionally ending -in, -out or -in-out (the default)"},
			"TweenKey.event":         {Doc: "clip event at t"},
			"TweenKey.event_payload": {Doc: "the event's payload"},
			"BonePose.translation":   {Unit: "m", Doc: "local, from the parent bone"},
			"BonePose.rotation":      {Unit: "deg", Doc: "local Euler XYZ; read only without quaternion"},
			"BonePose.quaternion":    {Doc: "local [x, y, z, w]"},
			"BonePose.scale":         {Doc: "local"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "tween",
		Title: "kiln tween: *.tween.yaml, pose-to-pose clips of timed keys eased one into the next; build with kiln clip tween <rig.glb> -spec <file> -o out.glb",
		Notes: []string{
			"Types: s string, n number, i integer, vN N numbers, [t] list, {name:t} mapping. ! required, =default. Seconds, metres, degrees.",
		},
		Root:    root,
		Example: tweenExample,
	}, nil
}

const tweenExample = `name: nod
fps: 30
keys:
  - t: 0
    ease: sine-in-out
  - t: 0.4
    hold: 0.2
    bones:
      Head: {rotation: [20, 0, 0]}
    event: nod_down
  - t: 1
`
