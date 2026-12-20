package physjoints

import (
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Format describes the kiln physprop -joints file, reflected from the Go types ParseJointsFile decodes, for kiln spec joints.
func Format() (*formspec.Format, error) {
	names := map[string]string{"JointSpec": "Joint"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[Vec](): formspec.AnyOf(formspec.Enum("auto"), formspec.Vec(formspec.Num(), 3)),
		},
		Notes: map[string]formspec.Note{
			"File.joints":      {Required: true, Doc: "at least one"},
			"JointSpec.name":   {Doc: "joint name, not a glob; default <node>_<type>"},
			"JointSpec.type":   {Required: true, Enum: JointTypes},
			"JointSpec.node":   {Required: true, Doc: "glob on node names; each match gets the joint"},
			"JointSpec.to":     {Doc: "the one node it holds to; default the world"},
			"JointSpec.axis":   {Doc: "auto finds a hinge on the node's bounding-box edge; default [0, 1, 0] for a hinge, [0, 0, 1] for a slider; not fixed"},
			"JointSpec.pivot":  {Unit: "m"},
			"JointSpec.limits": {Doc: "[min, max], degrees for a hinge, metres for a slider"},
			"JointSpec.motor":  {Doc: "drives toward a speed; not with spring"},
			"JointSpec.spring": {Doc: "pulls toward target"},
			"Motor.velocity":   {Doc: "deg/s, slider m/s"},
			"Motor.maxForce":   {Required: true, Doc: "> 0, N*m, slider N"},
			"Motor.damping":    {Doc: "gain per unit of speed error; 0 takes maxForce"},
			"Spring.stiffness": {Required: true, Doc: "> 0, N*m/rad, slider N/m"},
			"Spring.damping":   {Doc: ">= 0"},
			"Spring.target":    {Doc: "degrees, slider metres"},
			"JointSpec.break":  {Doc: "breaks the joint past a reaction; -engine nsgo and unity apply it"},
			"Break.force":      {Unit: "N", Doc: "0 for no limit"},
			"Break.torque":     {Unit: "N*m", Doc: "0 for no limit"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "joints",
		Title: "kiln joints: *.joints.yaml, the hinges, sliders and fixed joints holding a prop's moving parts; write them into the model with kiln physprop <model> -joints <file> -o out.glb",
		Notes: []string{
			"Types: s string, n number, vN N numbers, [t] list. ! required, =default. Model space at rest; positive hinge angles open. Each joint takes the keys of a -joint flag.",
		},
		Root:    root,
		Example: jointsExample,
	}, nil
}

const jointsExample = `joints:
  - {type: hinge, node: Door, to: Frame, axis: auto, limits: [0, 110]}
  - type: slider
    node: Drawer*
    to: Desk
    limits: [0, 0.4]
    spring: {stiffness: 50, damping: 5}
`
