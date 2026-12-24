package blend

import "math"

// Camera is a camera object's lens: perspective or orthographic, its field of view by focal length and sensor, and its clipping distances, in Blender's units (millimetres for the lens and sensor, metres for the rest).
type Camera struct {
	Name  string
	Ortho bool
	// Panoramic is set for a panoramic camera, which Read reports and treats as perspective.
	Panoramic        bool
	Lens             float64
	SensorX, SensorY float64
	// SensorFit is 0 auto, 1 horizontal or 2 vertical: the sensor side the lens is measured against.
	SensorFit          int
	OrthoScale         float64
	ClipStart, ClipEnd float64
	ShiftX, ShiftY     float64
	// DOF is the camera's depth of field, nil when it is off.
	DOF *DOF
	// Anim is what animates the camera's data, such as its focal length.
	Anim *AnimData
}

// DOF is a camera's depth of field as Cycles renders it: focused at FocusObject's distance along the view when it is set, else at FocusDistance, through an aperture of FStop with Blades blades (0 for a round one) whose width over height is Ratio.
type DOF struct {
	FocusObject   *Object
	FocusDistance float64
	FStop         float64
	Blades        int
	Ratio         float64
	// focus is the focus object's block, which focusObjects reads once the scene's objects are.
	focus *Block
}

// Angle returns the camera's field of view in radians across the sensor side SensorFit names (the width for auto), as Blender's camera.angle does.
func (c *Camera) Angle() float64 {
	sensor := c.SensorX
	if c.SensorFit == 2 {
		sensor = c.SensorY
	}
	return 2 * math.Atan(sensor/(2*c.Lens))
}

// YFov returns the vertical field of view in radians of a picture width by height, as Blender's glTF exporter computes it.
func (c *Camera) YFov(width, height float64) float64 {
	angle, aspect := c.Angle(), width/height
	if (width >= height && c.SensorFit != 2) || (width < height && c.SensorFit == 1) {
		return 2 * math.Atan(math.Tan(angle/2)/aspect)
	}
	return angle
}

// Light is a light object's lamp: its kind, colour and power in Blender's units (watts, or watts per square metre for a sun), and a spot's cone.
type Light struct {
	Name string
	// Type is point, sun, spot or area.
	Type     string
	Color    [3]float64
	Energy   float64
	Exposure float64
	// SpotSize is a spot's full cone angle in radians; SpotBlend the fraction of it that fades.
	SpotSize, SpotBlend float64
	// Radius is a point or spot light's radius, which softens its shadows.
	Radius float64
	// UseTemperature tints the light by the colour of a black body at Temperature kelvin.
	UseTemperature bool
	Temperature    float64
	// Shadow says the light casts shadows; Unnormalized that an area light's power is not spread over its area.
	Shadow, Unnormalized bool
	// SunAngle is a sun's angular diameter in radians.
	SunAngle float64
	// AreaShape is an area light's shape: square, rectangle, disk or ellipse; AreaSize and AreaSizeY its width and height (AreaSize both for a square or disk), and Spread the angle in radians it spreads its light over.
	AreaShape           string
	AreaSize, AreaSizeY float64
	Spread              float64
	// Nodes is set when Cycles shades the light with its node tree (Value's nodetree).
	Nodes bool
	Value Value
	// Anim is what animates the light's data, such as its power and colour.
	Anim *AnimData
}

var lightTypes = map[int64]string{0: "point", 1: "sun", 2: "spot", 4: "area"}

// areaShapes names an area light's shapes by area_shape.
var areaShapes = map[int64]string{0: "square", 1: "rectangle", 4: "disk", 5: "ellipse"}

// The bits of a light's mode this reader takes.
const (
	lightShadow       = 1 << 0
	lightTemperature  = 1 << 24
	lightUnnormalized = 1 << 25
)

func (r *reader) camera(v Value) *Camera {
	c := &Camera{
		Name: v.IDName(), Ortho: v.Int("type") == 1, Panoramic: v.Int("type") == 2,
		Lens: v.Float("lens"), SensorX: v.Float("sensor_x"), SensorY: v.Float("sensor_y"), SensorFit: int(v.Int("sensor_fit")),
		OrthoScale: v.Float("ortho_scale"), ClipStart: v.Float("clipsta", "clip_start"), ClipEnd: v.Float("clipend", "clip_end"),
		ShiftX: v.Float("shiftx"), ShiftY: v.Float("shifty"), Anim: r.animData(v),
	}
	if dof := v.Sub("dof"); dof.Valid() && dof.Int("flag")&1 != 0 {
		c.DOF = &DOF{FocusDistance: dof.Float("focus_distance"), FStop: dof.Float("aperture_fstop"), Blades: int(dof.Int("aperture_blades")), Ratio: dof.Float("aperture_ratio")}
		c.DOF.focus = dof.Deref("focus_object")
	}
	if c.Lens <= 0 {
		c.Lens = 50
	}
	if c.SensorX <= 0 {
		c.SensorX = 36
	}
	if c.SensorY <= 0 {
		c.SensorY = 24
	}
	if c.Panoramic {
		// lightbake.CameraRenderOptions.Panorama renders panoramas, but a scene camera (sceneformat.Camera3DDoc) has no panoramic projection to carry one (https://github.com/nsgo-dev/nsgo-game/issues/4625).
		r.warn("camera", c.Name, "the panoramic camera is read as a perspective camera of its lens, as NSGo Game's scene cameras have no panoramic projection")
	}
	return c
}

func (r *reader) light(v Value) *Light {
	l := &Light{
		Name: v.IDName(), Type: lightTypes[v.Int("type")], Color: [3]float64{v.Float("r"), v.Float("g"), v.Float("b")},
		// energy_new is the light's power since 2.80; the older energy field is a deprecated scale.
		Energy: v.Float("energy_new"), Exposure: v.Float("exposure"),
		SpotSize: v.Float("spotsize"), SpotBlend: v.Float("spotblend"), Radius: v.Float("radius"),
		UseTemperature: v.Int("mode")&lightTemperature != 0, Temperature: v.Float("temperature"),
		Shadow: v.Int("mode")&lightShadow != 0, Unnormalized: v.Int("mode")&lightUnnormalized != 0,
		SunAngle: v.Float("sun_angle"), AreaShape: areaShapes[v.Int("area_shape")], AreaSize: v.Float("area_size"), AreaSizeY: v.Float("area_sizey"), Spread: v.Float("area_spread"),
		Value: v, Anim: r.animData(v),
	}
	if !v.Has("area_spread") {
		l.Spread = math.Pi
	}
	l.Nodes = usesNodes(v, r.f.Version)
	if l.Type == "" {
		l.Type = "point"
		r.warn("light", l.Name, "light type %d is read as a point light", v.Int("type"))
	}
	return l
}
