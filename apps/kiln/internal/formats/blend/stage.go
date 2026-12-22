package blend

// Staging holds what a scene sets up around its objects for a render: its picture, colour management, unit and sound settings.
type Staging struct {
	// ResolutionX and ResolutionY are the render picture's size in pixels, the resolution percentage applied; PixelAspectX and PixelAspectY its pixels' aspect.
	ResolutionX, ResolutionY   int
	PixelAspectX, PixelAspectY float64
	// ViewTransform, Look, Exposure (stops) and Gamma are the colour management's view; Display its display device; Curves says it applies RGB curves and WhiteBalance that it balances white.
	ViewTransform, Look string
	Exposure, Gamma     float64
	Display             string
	Curves              bool
	WhiteBalance        bool
	// UnitScale is metres per Blender unit.
	UnitScale float64
	// DistanceModel is how the scene's speakers fade with distance: none, inverse, inverse_clamped, linear, linear_clamped, exponent or exponent_clamped.
	DistanceModel string
	// MistPass says a view layer renders the mist pass, which is where the world's mist settings show.
	MistPass bool
}

// Mist is a world's mist pass settings: where it starts and how deep it reaches, in Blender units, its falloff (quadratic, linear or inverse_quadratic) and its minimum intensity.
type Mist struct {
	Start, Depth float64
	Falloff      string
	Intensity    float64
}

// Speaker is a speaker object's sound and how it plays: its volume and pitch, the distances it fades between, its attenuation and its cone in degrees.
type Speaker struct {
	Name  string
	Muted bool
	// Sound is the sound the speaker plays, nil for none.
	Sound                          *Sound
	Volume, Pitch                  float64
	VolumeMin, VolumeMax           float64
	DistanceReference              float64
	DistanceMax                    float64
	Attenuation                    float64
	ConeAngleOuter, ConeAngleInner float64
	ConeVolumeOuter                float64
}

// Sound is a sound data-block: the file it names, // standing for the .blend's directory, and its bytes when they are packed into the .blend.
type Sound struct {
	Name   string
	Path   string
	Packed []byte
}

// LightProbe is a light probe object's probe: a sphere (a reflection cubemap), plane (a planar reflection) or volume (an irradiance grid); a sphere's influence is an ellipsoid or, with Box, a box Distance across from its centre, fading over Falloff of it, and it captures between ClipStart and ClipEnd; a volume's grid spans its object's unit cube with Resolution probes along X, Y and Z.
type LightProbe struct {
	Name               string
	Type               string
	Box                bool
	Distance, Falloff  float64
	ClipStart, ClipEnd float64
	Intensity          float64
	Resolution         [3]int
	// Parallax says a sphere's parallax volume is set apart from its influence.
	Parallax bool
}

// LightLink is the collection a light's receivers or blockers are linked by: each object of it, and of its child collections, included or excluded.
type LightLink struct {
	Collection string
	Include    map[*Object]bool
}

// Affects reports whether the link lets the light reach (or, for blockers, be blocked by) object o: an excluded object never; when any object is included, only the included ones; otherwise every object.
func (l *LightLink) Affects(o *Object) bool {
	if l == nil {
		return true
	}
	inc, ok := l.Include[o]
	if ok {
		return inc
	}
	for _, v := range l.Include {
		if v {
			return false
		}
	}
	return true
}

var distanceModels = []string{"none", "inverse", "inverse_clamped", "linear", "linear_clamped", "exponent", "exponent_clamped"}

var mistFalloffs = []string{"quadratic", "linear", "inverse_quadratic"}

var probeTypes = map[int64]string{0: "sphere", 1: "plane", 2: "volume"}

// The bits of colour management view settings this reader takes (ColorManagedViewSettings.flag), of a view layer's passes (passflag) and of a speaker's flag.
const (
	viewCurves       = 1 << 0
	viewWhiteBalance = 1 << 2
	passMist         = 1 << 14
	speakerMuted     = 1 << 1
)

// Staging returns what the scene sets up around its objects, with Blender's defaults for a file without a scene.
func (s *Scene) Staging() Staging {
	st := Staging{ResolutionX: 1920, ResolutionY: 1080, PixelAspectX: 1, PixelAspectY: 1, ViewTransform: "Standard", Look: "None", Gamma: 1, Display: "sRGB", UnitScale: 1, DistanceModel: "inverse_clamped"}
	v := s.Value
	if !v.Valid() {
		return st
	}
	rd := v.Sub("r")
	if x, y := rd.Int("xsch"), rd.Int("ysch"); x > 0 && y > 0 {
		pct := rd.Int("size")
		if pct <= 0 {
			pct = 100
		}
		st.ResolutionX, st.ResolutionY = int(x*pct/100), int(y*pct/100)
	}
	if x, y := rd.Float("xasp"), rd.Float("yasp"); x > 0 && y > 0 {
		st.PixelAspectX, st.PixelAspectY = x, y
	}
	if vs := v.Sub("view_settings"); vs.Valid() {
		st.ViewTransform, st.Look = vs.String("view_transform"), vs.String("look")
		st.Exposure, st.Gamma = vs.Float("exposure"), vs.Float("gamma")
		st.Curves, st.WhiteBalance = vs.Int("flag")&viewCurves != 0, vs.Int("flag")&viewWhiteBalance != 0
	}
	if d := v.Sub("display_settings").String("display_device"); d != "" {
		st.Display = d
	}
	if u := v.Sub("unit").Float("scale_length"); u > 0 {
		st.UnitScale = u
	}
	if m := v.Sub("audio").Int("distance_model"); m >= 0 && int(m) < len(distanceModels) {
		st.DistanceModel = distanceModels[m]
	}
	for _, vl := range v.List("view_layers") {
		if vl.Int("passflag")&passMist != 0 {
			st.MistPass = true
		}
	}
	return st
}

// Mist returns the world's mist pass settings.
func (w *World) Mist() Mist {
	m := Mist{Start: w.Value.Float("miststa"), Depth: w.Value.Float("mistdist"), Intensity: w.Value.Float("misi"), Falloff: "quadratic"}
	if t := w.Value.Int("mistype"); t >= 0 && int(t) < len(mistFalloffs) {
		m.Falloff = mistFalloffs[t]
	}
	return m
}

func init() {
	objectReaders["speaker"] = func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.Speaker = r.speaker(data)
		}
	}
	objectReaders["light_probe"] = func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.LightProbe = readLightProbe(data)
		}
	}
}

func (r *reader) speaker(v Value) *Speaker {
	sp := &Speaker{
		Name: v.IDName(), Muted: v.Int("flag")&speakerMuted != 0,
		Volume: v.Float("volume"), Pitch: v.Float("pitch"), VolumeMin: v.Float("volume_min"), VolumeMax: v.Float("volume_max"),
		DistanceReference: v.Float("distance_reference"), DistanceMax: v.Float("distance_max"), Attenuation: v.Float("attenuation"),
		ConeAngleOuter: v.Float("cone_angle_outer"), ConeAngleInner: v.Float("cone_angle_inner"), ConeVolumeOuter: v.Float("cone_volume_outer"),
	}
	if sv := v.Get("sound"); sv.Valid() {
		// A sound of a library is named by a path relative to the library.
		snd := &Sound{Name: sv.IDName(), Path: sv.f.mainPath(sv.String("filepath", "name"))}
		if pf := sv.Get("packedfile"); pf.Valid() {
			if d := pf.Deref("data"); d != nil {
				n := min(len(d.Data), max(0, int(pf.Int("size"))))
				snd.Packed = d.Data[:n]
			}
		}
		sp.Sound = snd
	}
	return sp
}

func readLightProbe(v Value) *LightProbe {
	p := &LightProbe{
		Name: v.IDName(), Type: probeTypes[v.Int("type")], Box: v.Int("attenuation_type") == 1,
		Distance: v.Float("distinf"), Falloff: v.Float("falloff"), ClipStart: v.Float("clipsta"), ClipEnd: v.Float("clipend"), Intensity: v.Float("intensity"),
		Resolution: [3]int{int(v.Int("grid_resolution_x")), int(v.Int("grid_resolution_y")), int(v.Int("grid_resolution_z"))},
		// LIGHTPROBE_FLAG_CUSTOM_PARALLAX
		Parallax: v.Int("flag")&1 != 0,
	}
	if p.Type == "" {
		p.Type = "sphere"
	}
	return p
}

// focusObjects reads the object each camera of the scene focuses on, whose world transform Scene works out with the modifiers' objects.
func (r *reader) focusObjects() {
	for _, o := range r.sc.Objects {
		if c := o.Camera; c != nil && c.DOF != nil && c.DOF.focus != nil && r.f.View(c.DOF.focus).Valid() {
			c.DOF.FocusObject = r.object(c.DOF.focus)
			r.refs = append(r.refs, c.DOF.FocusObject)
		}
	}
}

// lightLinks reads each light object's receiver and blocker collections once every object of the scene is read: an object of a collection that is not in the scene is left out.
func (r *reader) lightLinks() {
	for _, o := range r.sc.Objects {
		if o.Light == nil {
			continue
		}
		ll := o.Value.Get("light_linking")
		if !ll.Valid() {
			continue
		}
		o.Receivers = r.lightLink(ll.Get("receiver_collection"))
		o.Blockers = r.lightLink(ll.Get("blocker_collection"))
	}
}

// lightLink reads a light linking collection: its objects with their own link states, and those of its child collections with the child's, each object once, the first state found.
func (r *reader) lightLink(col Value) *LightLink {
	if !col.Valid() {
		return nil
	}
	l := &LightLink{Collection: col.IDName(), Include: map[*Object]bool{}}
	add := func(b *Block, include bool) {
		if o := r.objects[b]; o != nil {
			if _, ok := l.Include[o]; !ok {
				l.Include[o] = include
			}
		}
	}
	for _, co := range col.List("gobject") {
		if b := co.Deref("ob"); b != nil {
			add(b, co.Sub("light_linking").Int("link_state") == 0)
		}
	}
	for _, cc := range col.List("children") {
		include := cc.Sub("light_linking").Int("link_state") == 0
		for _, b := range collectionObjects(cc.Get("collection")) {
			add(b, include)
		}
	}
	return l
}
