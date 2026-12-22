package blend

// Drivers were written from the Blender manual (Animation: Drivers, the Drivers panel and its Simple Expressions) and the behaviour of Blender 5.2 observed through bpy, without reference to Blender's source; the driver fixture in testdata holds them to that behaviour.

// Driver types (Driver.Type), numbered as bpy's Driver.type enum numbers them.
const (
	driverAverage  = 0
	driverScripted = 1
	driverSum      = 2
	driverMin      = 3
	driverMax      = 4
)

// Driver variable types (DriverVar.Type), numbered as bpy's DriverVariable.type enum numbers them.
const (
	varSingleProp = 0
	varRotDiff    = 1
	varLocDiff    = 2
	varTransforms = 3
	varContext    = 4
)

// Transform channels a Transform Channel variable reads (DriverTarget.Channel), numbered as bpy's DriverTarget.transform_type enum numbers them: location, rotation and scale along X, Y and Z, then the average scale and the W rotation.
const (
	chanLocX     = 0
	chanRotX     = 3
	chanScaleX   = 6
	chanScaleAvg = 9
	chanRotW     = 10
)

// Rotation modes a Transform Channel variable reads rotations in (DriverTarget.RotMode), numbered as bpy's DriverTarget.rotation_mode enum numbers them: the target's own, an Euler order (1 to 6, as Transform.RotMode numbers them), a quaternion, or a swing followed by a twist about X, Y or Z.
const (
	rotModeAuto       = 0
	rotModeQuaternion = 7
	rotModeSwingX     = 8
)

// Spaces a Transform Channel or Distance variable reads its targets in (DriverTarget.Space), numbered as bpy's DriverTarget.transform_space enum numbers them.
const (
	spaceWorld     = 0
	spaceTransform = 4
	spaceLocal     = 12
)

// Driver sets the property its F-curve animates from variables: their average, sum, smallest or largest value, or a Python expression over them by name. The F-curve then maps the driver's value through its keys and modifiers, if it has any.
type Driver struct {
	Type       int
	Expression string
	Vars       []DriverVar
}

// DriverVar is one driver variable: a property, a transform channel, or the rotation or distance between two targets.
type DriverVar struct {
	Name    string
	Type    int
	Targets []DriverTarget
}

// DriverTarget is what a driver variable reads: an ID (and, for an armature, one of its bones) and a property path, a transform channel in a space, or a property of the scene or view layer evaluating the driver; Fallback stands in when UseFallback is set and the path does not resolve.
type DriverTarget struct {
	// ID is the target ID's block, IDType its two-letter code.
	ID      *Block
	IDType  string
	Path    string
	Bone    string
	Channel int
	RotMode int
	Space   int
	// Context is 0 for the active scene and 1 for the active view layer.
	Context     int
	UseFallback bool
	Fallback    float64
}

func (r *reader) driver(v Value) *Driver {
	if !v.Valid() {
		return nil
	}
	d := &Driver{Type: int(v.Int("type")), Expression: v.String("expression")}
	for _, dv := range v.List("variables") {
		x := DriverVar{Name: dv.String("name"), Type: int(dv.Int("type"))}
		n := int(dv.Int("num_targets"))
		for i := range n {
			tv := dv.Index(i, "targets")
			if !tv.Valid() {
				break
			}
			// DriverTarget.flag bit 5 uses the fallback value; options holds the space the target is read in.
			const useFallback = 1 << 5
			t := DriverTarget{ID: tv.Deref("id"), IDType: idTypeCode(tv.Int("idtype")), Path: tv.CString("rna_path"), Bone: tv.String("pchan_name"), Channel: int(tv.Int("transChan")), RotMode: int(tv.Int("rotation_mode")), Space: int(tv.Int("flag")) & (spaceTransform | spaceLocal), Context: int(tv.Int("context_property")), UseFallback: tv.Int("flag")&useFallback != 0, Fallback: tv.Float("fallback_value")}
			x.Targets = append(x.Targets, t)
		}
		d.Vars = append(d.Vars, x)
	}
	return d
}
