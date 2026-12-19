package sceneboids

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// RigidBodyFormat describes the kiln rigidbody -bodies file, reflected from the Go types ParseRigidBodySpec decodes, for kiln spec rigidbody.
func RigidBodyFormat() (*formspec.Format, error) {
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	names := map[string]string{"RigidBodySpec": "File", "RigidBodyRule": "Body", "RigidConstraintRule": "Constraint", "RigidAxisRanges": "Ranges", "RigidSprings": "Springs", "RigidAxisSprings": "AxisSprings", "RigidSpring": "Spring", "ForceField": "Field"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[RigidBodySpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"RigidBodySpec.bodies":                  {Doc: "in order, later rules winning"},
			"RigidBodySpec.fields":                  {Doc: "force fields on every active body, as -field takes them"},
			"RigidBodyRule.match":                   {Required: true, Doc: "glob on node names"},
			"RigidBodyRule.type":                    {Enum: RigidBodyTypes, Doc: "passive collides without moving, none leaves the node out"},
			"RigidBodyRule.shape":                   {Enum: RigidBodyShapes, Doc: "fitted in the node's frame; compound is a hull per drawing child, mesh passive only"},
			"RigidBodyRule.mass":                    {Unit: "kg", Doc: "> 0"},
			"RigidBodyRule.friction":                {Doc: ">= 0"},
			"RigidBodyRule.bounciness":              {Doc: "0..1"},
			"RigidBodyRule.linearDamping":           {Doc: "fraction of velocity lost per second, 0..1"},
			"RigidBodyRule.angularDamping":          {Doc: "0..1"},
			"RigidBodyRule.velocity":                {Unit: "m/s", Doc: "initial"},
			"RigidBodyRule.angularVelocity":         {Unit: "rad/s", Doc: "initial"},
			"RigidBodyRule.animated":                {Doc: "passive body follows its keys in -source-clip"},
			"RigidBodyRule.deactivation":            {Doc: "sleeps at rest"},
			"RigidBodyRule.collections":             {Doc: "1.." + strconv.Itoa(RigidCollections) + "; bodies collide only when they share one"},
			"RigidBodyRule.surface":                 {Doc: "surface type contact events name; default its materials' kiln surfacetype tag"},
			"RigidConstraintRule.name":              {Doc: "label in reports"},
			"RigidConstraintRule.a":                 {Required: true, Doc: "glob; joins every body it matches to every one b matches"},
			"RigidConstraintRule.b":                 {Required: true},
			"RigidConstraintRule.type":              {Required: true, Enum: RigidConstraintTypes},
			"RigidConstraintRule.pivot":             {Unit: "m", Doc: "default a's origin"},
			"RigidConstraintRule.axis":              {Doc: "hinge, default +Y; slider, piston and motor, default +X"},
			"RigidConstraintRule.angle":             {Unit: "rad", Doc: "hinge and piston [min, max]"},
			"RigidConstraintRule.distance":          {Unit: "m", Doc: "slider and piston [min, max]"},
			"RigidConstraintRule.linear":            {Unit: "m", Doc: "generic and generic_spring"},
			"RigidConstraintRule.angular":           {Unit: "rad", Doc: "generic and generic_spring"},
			"RigidConstraintRule.springs":           {Doc: "generic_spring, at least one"},
			"RigidConstraintRule.velocity":          {Unit: "m/s", Doc: "motor, along axis; it or angularVelocity"},
			"RigidConstraintRule.angularVelocity":   {Unit: "rad/s", Doc: "motor, about axis"},
			"RigidConstraintRule.maxImpulse":        {Default: num(DefaultRigidMotorMaxImpulse), Doc: "motor, per substep"},
			"RigidConstraintRule.maxAngularImpulse": {Default: num(DefaultRigidMotorMaxImpulse), Doc: "motor"},
			"RigidConstraintRule.breakable":         {Doc: "breaks once a substep's impulse passes threshold"},
			"RigidConstraintRule.threshold":         {Default: num(DefaultRigidBreakThreshold), Unit: "N*s", Doc: "needs breakable"},
			"RigidConstraintRule.disableCollisions": {Default: "true", Doc: "the pair never collides"},
			"RigidAxisRanges":                       {Doc: "[min, max] per world axis; [0, 0] locks one, a missing one is free"},
			"RigidSpring.stiffness":                 {Required: true, Doc: "N/m, angular N*m/rad"},
			"RigidSpring.damping":                   {Doc: "N*s/m, angular N*m*s/rad"},
			"ForceField.type":                       {Required: true, Enum: scenesculpt.ForceFieldTypes},
			"ForceField.shape":                      {Default: scenesculpt.ForceShapePoint, Enum: scenesculpt.ForceFieldShapes, Doc: "plane measures along direction"},
			"ForceField.origin":                     {Unit: "m"},
			"ForceField.direction":                  {Default: "[0, 1, 0]", Doc: "axis: wind's way, vortex's spin, tube's axis, plane's normal"},
			"ForceField.strength":                   {Doc: "N on 1 kg, positive repels; all but drag"},
			"ForceField.noise":                      {Doc: "strength varies up to this fraction"},
			"ForceField.size":                       {Default: "1", Unit: "m", Doc: "turbulence"},
			"ForceField.linear":                     {Doc: "drag"},
			"ForceField.quadratic":                  {Doc: "drag"},
			"ForceField.damping":                    {Doc: "harmonic, per second"},
			"ForceField.falloff":                    {Default: scenesculpt.ForceFalloffNone, Enum: scenesculpt.ForceFieldFalloffs, Doc: "1/(1+d-minDistance)^power"},
			"ForceField.minDistance":                {Unit: "m"},
			"ForceField.maxDistance":                {Unit: "m", Doc: "0 for none"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "rigidbody",
		Title: "kiln rigidbody: *.bodies.yaml, Blender Rigid Body settings per node, constraints and force fields; simulate with kiln rigidbody <model> -bodies <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, vN N numbers, [t] list. ! required, =default. Metres, world space at frame 0.",
			"A body key no rule sets keeps kiln rigidbody's flag of that name. A constraint key applies to the types its note names.",
		},
		Root:    root,
		Example: rigidBodyExample,
	}, nil
}

const rigidBodyExample = `bodies:
  - {match: "*", mass: 2, friction: 0.6}
  - {match: Floor, type: passive, shape: box}
  - {match: "Crate*", shape: box, bounciness: 0.2, surface: wood}
constraints:
  - {a: Lid, b: Crate, type: hinge, pivot: [0, 1, -0.5], axis: [1, 0, 0], angle: [0, 1.6]}
fields:
  - {type: wind, direction: [1, 0, 0], strength: 3}
`
