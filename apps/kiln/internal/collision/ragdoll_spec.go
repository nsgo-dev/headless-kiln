package collision

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// RagdollFormat describes the *.ragdoll.yaml file, reflected from the Go types `kiln ragdoll -rig` decodes, for kiln spec ragdoll.
func RagdollFormat() (*formspec.Format, error) {
	names := map[string]string{"Ragdoll": "File", "RagdollBody": "Body", "RagdollJoint": "Joint", "HingeRange": "Bend"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Ragdoll](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Ragdoll.version":           {Required: true, Doc: strconv.Itoa(RagdollVersion)},
			"Ragdoll.totalMass":         {Unit: "kg", Doc: "the mass the bodies were fitted for; not read"},
			"Ragdoll.bodies":            {Required: true, Doc: "one per bone, at least one"},
			"Ragdoll.ignorePairs":       {Doc: "[bone, bone] pairs whose bodies never collide; bodies touching at rest never do either"},
			"Ragdoll.skippedBones":      {Doc: "bones too thin to fit a body; not read"},
			"RagdollBody.bone":          {Required: true, Doc: "skeleton node name the body drives; unique"},
			"RagdollBody.role":          {Doc: "anatomical role the fit picked shape, mass and limits by; not read"},
			"RagdollBody.shape":         {Required: true, Enum: []string{string(Sphere), string(Capsule), string(Box)}},
			"RagdollBody.center":        {Unit: "m", Doc: "world position at the rest pose"},
			"RagdollBody.rotation":      {Required: true, Doc: "world quaternion [x, y, z, w]; a capsule runs along its local Y"},
			"RagdollBody.radius":        {Unit: "m", Doc: "sphere and capsule"},
			"RagdollBody.height":        {Unit: "m", Doc: "capsule's full length, caps included"},
			"RagdollBody.halfExtents":   {Unit: "m", Doc: "box"},
			"RagdollBody.axis":          {Doc: "fitted long axis; not read"},
			"RagdollBody.mass":          {Required: true, Unit: "kg", Doc: "> 0"},
			"RagdollJoint.parent":       {Required: true, Doc: "parent body's bone"},
			"RagdollJoint.child":        {Required: true, Doc: "child body's bone; the child of one joint at most"},
			"RagdollJoint.role":         {Doc: "child's role; not read"},
			"RagdollJoint.type":         {Required: true, Enum: []string{JointConeTwist, JointHinge}},
			"RagdollJoint.anchor":       {Unit: "m", Doc: "world pivot at the rest pose"},
			"RagdollJoint.parentAnchor": {Unit: "m", Doc: "anchor in the parent body's frame; not read"},
			"RagdollJoint.childAnchor":  {Unit: "m", Doc: "anchor in the child body's frame; not read"},
			"RagdollJoint.axis":         {Required: true, Doc: "world unit axis a hinge turns and a cone-twist twists about"},
			"RagdollJoint.swing1Deg":    {Unit: "deg", Doc: "cone-twist swing; a hinge without bend turns this far either way"},
			"RagdollJoint.swing2Deg":    {Unit: "deg", Doc: "cone-twist swing across swing1"},
			"RagdollJoint.twistMinDeg":  {Unit: "deg", Doc: "cone-twist"},
			"RagdollJoint.twistMaxDeg":  {Unit: "deg", Doc: "cone-twist"},
			"RagdollJoint.bend":         {Doc: "hinge range from the rest pose, positive flexing"},
			"HingeRange.minDeg":         {Unit: "deg"},
			"HingeRange.maxDeg":         {Unit: "deg"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "ragdoll",
		Title: "kiln ragdoll: *.ragdoll.yaml, per-bone rigid bodies and joint limits; write one with kiln collision <rigged.glb> -ragdoll -o <file>, simulate with kiln ragdoll <rigged.glb> -rig <file>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required. Metres, kilograms, world space at the rest pose.",
			"Edit a fitted file rather than writing one: kiln ragdoll reads only bodies, joints and ignorePairs.",
		},
		Root:    root,
		Example: ragdollExample,
	}, nil
}

const ragdollExample = `version: 1
totalMass: 20
bodies:
  - bone: upper_leg
    shape: capsule
    center: [0, 0.75, 0]
    rotation: [0, 0, 0, 1]
    radius: 0.07
    height: 0.45
    mass: 12
  - bone: lower_leg
    shape: capsule
    center: [0, 0.3, 0]
    rotation: [0, 0, 0, 1]
    radius: 0.05
    height: 0.42
    mass: 8
joints:
  - parent: upper_leg
    child: lower_leg
    type: hinge
    anchor: [0, 0.52, 0]
    axis: [1, 0, 0]
    swing1Deg: 60
    bend: {minDeg: 0, maxDeg: 140}
ignorePairs:
  - [upper_leg, lower_leg]
`
