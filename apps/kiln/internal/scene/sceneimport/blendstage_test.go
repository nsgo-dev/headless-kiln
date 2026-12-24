package sceneimport

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// stageRecord is what testdata/gen/make_stage_fixtures.py records from Blender's Python API for testdata/stage_b52.blend; each matrix is an object's world matrix, column by column.
type stageRecord struct {
	Scene struct {
		FPS         float64    `json:"fps"`
		FPSBase     float64    `json:"fps_base"`
		FrameStart  int        `json:"frame_start"`
		FrameEnd    int        `json:"frame_end"`
		Resolution  [3]int     `json:"resolution"`
		PixelAspect [2]float64 `json:"pixel_aspect"`
		ScaleLength float64    `json:"scale_length"`
		Exposure    float64    `json:"exposure"`
		Gamma       float64    `json:"gamma"`
		Camera      string     `json:"camera"`
	} `json:"scene"`
	World struct {
		VolumeDensity float64 `json:"volume_density"`
	} `json:"world"`
	Lights map[string]struct {
		Type             string      `json:"type"`
		Color            [3]float64  `json:"color"`
		Energy           float64     `json:"energy"`
		Exposure         float64     `json:"exposure"`
		UseTemperature   bool        `json:"use_temperature"`
		Temperature      float64     `json:"temperature"`
		TemperatureColor [3]float64  `json:"temperature_color"`
		UseShadow        bool        `json:"use_shadow"`
		Angle            float64     `json:"angle"`
		SpotSize         float64     `json:"spot_size"`
		SpotBlend        float64     `json:"spot_blend"`
		Shape            string      `json:"shape"`
		Size             float64     `json:"size"`
		SizeY            float64     `json:"size_y"`
		Receiver         *string     `json:"receiver"`
		Blocker          *string     `json:"blocker"`
		SoftSize         float64     `json:"shadow_soft_size"`
		Spread           float64     `json:"spread"`
		Matrix           [16]float64 `json:"matrix"`
	} `json:"lights"`
	Cameras map[string]struct {
		Type         string  `json:"type"`
		Lens         float64 `json:"lens"`
		SensorWidth  float64 `json:"sensor_width"`
		SensorHeight float64 `json:"sensor_height"`
		SensorFit    string  `json:"sensor_fit"`
		ShiftX       float64 `json:"shift_x"`
		ShiftY       float64 `json:"shift_y"`
		ClipStart    float64 `json:"clip_start"`
		ClipEnd      float64 `json:"clip_end"`
		OrthoScale   float64 `json:"ortho_scale"`
		DOF          struct {
			UseDOF      bool    `json:"use_dof"`
			FocusObject *string `json:"focus_object"`
			FStop       float64 `json:"aperture_fstop"`
		} `json:"dof"`
		Matrix [16]float64 `json:"matrix"`
	} `json:"cameras"`
	Probes map[string]struct {
		Type          string      `json:"type"`
		InfluenceType string      `json:"influence_type"`
		ClipStart     float64     `json:"clip_start"`
		ClipEnd       float64     `json:"clip_end"`
		Distance      float64     `json:"influence_distance"`
		Falloff       float64     `json:"falloff"`
		Intensity     float64     `json:"intensity"`
		ResolutionX   int         `json:"resolution_x"`
		ResolutionY   int         `json:"resolution_y"`
		ResolutionZ   int         `json:"resolution_z"`
		Matrix        [16]float64 `json:"matrix"`
	} `json:"probes"`
	Speakers map[string]struct {
		Muted             bool        `json:"muted"`
		Volume            float64     `json:"volume"`
		Pitch             float64     `json:"pitch"`
		DistanceReference float64     `json:"distance_reference"`
		DistanceMax       float64     `json:"distance_max"`
		Attenuation       float64     `json:"attenuation"`
		ConeOuter         float64     `json:"cone_angle_outer"`
		ConeInner         float64     `json:"cone_angle_inner"`
		ConeVolumeOuter   float64     `json:"cone_volume_outer"`
		Packed            int         `json:"packed"`
		Matrix            [16]float64 `json:"matrix"`
	} `json:"speakers"`
	Meshes map[string]struct {
		Matrix [16]float64 `json:"matrix"`
	} `json:"meshes"`
}

// glbPoint turns a point or direction in Blender's Z-up frame into the GLB's Y-up one.
func glbPoint(v [3]float64) [3]float64 { return [3]float64{v[0], v[2], -v[1]} }

func column(m [16]float64, c int) [3]float64 { return [3]float64{m[4*c], m[4*c+1], m[4*c+2]} }

func length3(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

// forward is the direction a scene object's local -Z faces after its rotation Rz·Ry·Rx.
func forward(o sceneformat.ObjectDoc) [3]float64 {
	sx, cx := math.Sincos(float64(o.RotX))
	sy, cy := math.Sincos(float64(o.RotY))
	sz, cz := math.Sincos(float64(o.RotZ))
	// The third column of Rz·Ry·Rx, negated.
	return [3]float64{-(cz*sy*cx + sz*sx), -(sz*sy*cx - cz*sx), -(cy * cx)}
}

// TestBlendStageMatchesBlender stages testdata/stage_b52.blend and holds the scene file's environment, cameras, lights, light probes and speakers to what Blender 5.2 reports for the file, converted as Cycles renders them.
func TestBlendStageMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/stage_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/stage_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec stageRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Lights) != 8 || len(rec.Cameras) != 3 || len(rec.Probes) != 4 || len(rec.Speakers) != 2 || len(rec.Meshes) != 3 {
		t.Fatalf("record has %d lights, %d cameras, %d probes, %d speakers and %d meshes", len(rec.Lights), len(rec.Cameras), len(rec.Probes), len(rec.Speakers), len(rec.Meshes))
	}
	_, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{BakeSize: 8})
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Stage
	near := func(what string, got, want, tol float64) {
		t.Helper()
		if math.Abs(got-want) > tol*max(1, math.Abs(want)) {
			t.Errorf("%s = %.6g, want %.6g", what, got, want)
		}
	}
	nearVec := func(what string, got, want [3]float64, tol float64) {
		t.Helper()
		for i := range 3 {
			if math.Abs(got[i]-want[i]) > tol {
				t.Errorf("%s = %.5g, want %.5g", what, got, want)
				return
			}
		}
	}

	// Render settings.
	sc := rec.Scene
	fps := sc.FPS / sc.FPSBase
	r := s.Render
	if r.Width != sc.Resolution[0]*sc.Resolution[2]/100 || r.Height != sc.Resolution[1]*sc.Resolution[2]/100 || r.FrameStart != sc.FrameStart || r.FrameEnd != sc.FrameEnd {
		t.Errorf("render %+v, Blender %+v", r, sc)
	}
	near("fps", r.FPS, fps, 1e-6)
	near("pixel aspect", r.PixelAspect[0]/r.PixelAspect[1], sc.PixelAspect[0]/sc.PixelAspect[1], 1e-6)
	near("unit scale", r.UnitScale, sc.ScaleLength, 1e-6)
	offset, length := s.ClipTiming()
	near("clip offset", offset, float64(sc.FrameStart)/fps, 1e-9)
	near("clip length", length, float64(sc.FrameEnd-sc.FrameStart)/fps, 1e-9)

	used := map[string]bool{}
	env, objects, files := s.Docs(1, [3]float64{}, "w.hdr", "s.", used)
	byID := map[string]sceneformat.ObjectDoc{}
	for _, o := range objects {
		byID[o.ID] = o
	}

	// Colour management and world.
	if env.Tonemapping != sceneformat.TonemapAgX || env.Exposure == nil || env.Adjustments == nil || env.AmbientIntensity == nil || *env.AmbientIntensity != 0 {
		t.Fatalf("environment %+v", env)
	}
	near("exposure", float64(*env.Exposure), math.Exp2(sc.Exposure), 1e-6)
	near("gamma", float64(env.Adjustments.Gamma[0]), sc.Gamma-1, 1e-6)
	if env.Sky == nil || env.Sky.Kind != sceneformat.SkyHDR || env.Sky.HDR != "w.hdr" {
		t.Errorf("sky %+v", env.Sky)
	}
	if env.Fog == nil || env.Fog.Mode != sceneformat.FogExp {
		t.Fatalf("fog %+v", env.Fog)
	}
	near("fog density", float64(env.Fog.Density), rec.World.VolumeDensity, 1e-6)

	// Lights.
	// Light links put the model's nodes on render layers through the model object's node masks, rather than splitting it into an object per root node.
	if s.Split() || s.ModelObjects("m.glb", 1, [3]float64{}, used) != nil {
		t.Fatal("light links split the model")
	}
	nodeMasks := s.NodeMasks()
	layerOf := func(node string) uint32 {
		m, ok := nodeMasks[node]
		if !ok {
			return 1
		}
		if m.LightMask == nil || m.ShadowMask == nil || *m.LightMask != *m.ShadowMask {
			t.Fatalf("%s node masks %+v", node, m)
		}
		return *m.LightMask
	}
	lit, shade, floor := layerOf("Lit"), layerOf("Shade"), layerOf("Floor")
	if len(nodeMasks) == 0 {
		t.Fatalf("no node masks: Lit %b, Shade %b, Floor %b", lit, shade, floor)
	}
	reaches := func(mask, layers uint32) bool { return mask == 0 || mask&layers != 0 }
	for name, l := range rec.Lights {
		o, ok := byID[name]
		if !ok || o.Light == nil {
			t.Errorf("light %s not staged", name)
			continue
		}
		d := o.Light
		nearVec(name+" position", [3]float64{float64(o.X), float64(o.Y), float64(o.PosZ)}, glbPoint(column(l.Matrix, 3)), 1e-5)
		z := column(l.Matrix, 2)
		zl := length3(z)
		nearVec(name+" direction", forward(o), glbPoint([3]float64{-z[0] / zl, -z[1] / zl, -z[2] / zl}), 1e-5)
		power := l.Energy * math.Exp2(l.Exposure)
		if l.UseTemperature {
			// Blender's temperature colour is the NSGo Game black body colour the intensity carries.
			bb := render3d.BlackbodyColor(*d.Temperature)
			got := [3]float64{float64(*d.Intensity) * float64(bb.X), float64(*d.Intensity) * float64(bb.Y), float64(*d.Intensity) * float64(bb.Z)}
			for i := range 3 {
				near(name+" temperature colour", got[i], power*l.TemperatureColor[i], 0.02)
			}
		} else {
			want := power
			switch l.Type {
			case "POINT", "SPOT":
				want /= 4 * math.Pi
			case "AREA":
				want /= math.Pi
			}
			near(name+" intensity", float64(*d.Intensity), want, 1e-5)
			// The colour keeps Blender's linear float32 channels rather than rounding them to 8-bit sRGB.
			if d.Color != "" || d.ColorLinear == nil {
				t.Errorf("%s colour %q, linear %v", name, d.Color, d.ColorLinear)
			} else {
				nearVec(name+" colour", [3]float64{float64(d.ColorLinear[0]), float64(d.ColorLinear[1]), float64(d.ColorLinear[2])}, l.Color, 1e-7)
			}
		}
		if d.Shadows != (l.UseShadow && l.Type != "AREA") {
			t.Errorf("%s shadows %v, Blender %v", name, d.Shadows, l.UseShadow)
		}
		// A point or spot light's radius and an area light's spread soften and focus it in path-traced renders.
		if l.Type == "POINT" || l.Type == "SPOT" {
			near(name+" radius", float64(d.Radius), l.SoftSize, 1e-6)
		}
		if l.Type == "AREA" && l.Spread < math.Pi-1e-6 {
			if d.Spread == nil {
				t.Errorf("%s: no spread, Blender %.6g rad", name, l.Spread)
			} else {
				near(name+" spread", float64(*d.Spread), l.Spread*180/math.Pi, 1e-5)
			}
		} else if d.Spread != nil {
			t.Errorf("%s spread %v, Blender %.6g rad", name, *d.Spread, l.Spread)
		}
		switch l.Type {
		case "SUN":
			near(name+" angle", float64(d.Angle), l.Angle*180/math.Pi, 1e-5)
		case "SPOT":
			half := l.SpotSize / 2
			near(name+" outer cone", float64(*d.OuterCone), half*180/math.Pi, 1e-5)
			near(name+" inner cone", float64(d.InnerCone), math.Acos(math.Cos(half)+(1-math.Cos(half))*l.SpotBlend)*180/math.Pi, 1e-4)
		case "AREA":
			sy := l.SizeY
			if l.Shape == "SQUARE" || l.Shape == "DISK" {
				sy = l.Size
			}
			near(name+" width", float64(d.Size[0]), l.Size*length3(column(l.Matrix, 0)), 1e-5)
			near(name+" height", float64(d.Size[1]), sy*length3(column(l.Matrix, 1)), 1e-5)
			if want := map[bool]sceneformat.AreaShape{false: sceneformat.AreaRect, true: sceneformat.AreaDisk}[l.Shape == "DISK" || l.Shape == "ELLIPSE"]; d.Shape != want {
				t.Errorf("%s shape %s, want %s", name, d.Shape, want)
			}
		}
		// Light linking: a receiver collection limits the light to its objects, a blocker collection the shadows to its objects.
		if l.Receiver != nil && (!reaches(d.LightMask, lit) || reaches(d.LightMask, shade) || reaches(d.LightMask, floor)) {
			t.Errorf("%s light mask %b reaches Lit %v, Shade %v, Floor %v; want Lit alone", name, d.LightMask, reaches(d.LightMask, lit), reaches(d.LightMask, shade), reaches(d.LightMask, floor))
		}
		if l.Blocker != nil && (reaches(d.ShadowMask, shade) || !reaches(d.ShadowMask, lit) || !reaches(d.ShadowMask, floor)) {
			t.Errorf("%s shadow mask %b; want every object but Shade", name, d.ShadowMask)
		}
		if l.Receiver == nil && l.Blocker == nil && (d.LightMask != 0 || d.ShadowMask != 0) {
			t.Errorf("%s masks %b, %b; want 0", name, d.LightMask, d.ShadowMask)
		}
	}

	// Cameras.
	for name, c := range rec.Cameras {
		o, ok := byID[name]
		if !ok || o.Camera == nil {
			t.Errorf("camera %s not staged", name)
			continue
		}
		d := o.Camera
		nearVec(name+" position", [3]float64{float64(o.X), float64(o.Y), float64(o.PosZ)}, glbPoint(column(c.Matrix, 3)), 1e-5)
		z := column(c.Matrix, 2)
		zl := length3(z)
		view := glbPoint([3]float64{-z[0] / zl, -z[1] / zl, -z[2] / zl})
		nearVec(name+" direction", forward(o), view, 1e-5)
		near(name+" near", float64(*d.Near), c.ClipStart, 1e-6)
		near(name+" far", float64(*d.Far), c.ClipEnd, 1e-6)
		if d.Current != (name == sc.Camera) {
			t.Errorf("%s current %v", name, d.Current)
		}
		switch c.Type {
		case "ORTHO":
			// A vertical fit spans the picture's height with the ortho scale.
			if d.Projection != sceneformat.ProjectionOrthographic || c.SensorFit != "VERTICAL" {
				t.Fatalf("%s: projection %s, fit %s", name, d.Projection, c.SensorFit)
			}
			near(name+" ortho height", float64(*d.OrthoHeight), c.OrthoScale, 1e-6)
			if d.DOF != nil {
				t.Errorf("%s: orthographic depth of field %+v", name, d.DOF)
			}
		default:
			near(name+" focal length", float64(*d.FocalLength), c.Lens, 1e-6)
			near(name+" sensor width", float64(*d.SensorWidth), c.SensorWidth, 1e-6)
			near(name+" sensor height", float64(*d.SensorHeight), c.SensorHeight, 1e-6)
			if string(d.SensorFit) != strings.ToLower(c.SensorFit) {
				t.Errorf("%s sensor fit %s, Blender %s", name, d.SensorFit, c.SensorFit)
			}
			if c.ShiftX != 0 {
				near(name+" shift x", float64(*d.ShiftX), c.ShiftX, 1e-6)
				near(name+" shift y", float64(*d.ShiftY), c.ShiftY, 1e-6)
			}
			if c.DOF.UseDOF != (d.DOF != nil) {
				t.Fatalf("%s: depth of field %+v, Blender %v", name, d.DOF, c.DOF.UseDOF)
			}
			if d.DOF != nil {
				near(name+" f-stop", float64(d.DOF.FStop), c.DOF.FStop, 1e-6)
				// Cycles focuses at the focus object's distance along the view.
				p, f := glbPoint(column(c.Matrix, 3)), glbPoint(column(rec.Meshes[*c.DOF.FocusObject].Matrix, 3))
				near(name+" focus distance", float64(d.DOF.FocusDistance), math.Abs(view[0]*(f[0]-p[0])+view[1]*(f[1]-p[1])+view[2]*(f[2]-p[2])), 1e-5)
			}
		}
	}

	// Light probes.
	for name, p := range rec.Probes {
		o, ok := byID[name]
		scale := glbPoint([3]float64{length3(column(p.Matrix, 0)), length3(column(p.Matrix, 1)), length3(column(p.Matrix, 2))})
		scale[2] = -scale[2]
		switch p.Type {
		case "SPHERE":
			if !ok || o.ReflectionProbe == nil {
				t.Errorf("probe %s not a reflection probe", name)
				continue
			}
			size := *o.ReflectionProbe.Size
			nearVec(name+" size", [3]float64{float64(size[0]), float64(size[1]), float64(size[2])}, [3]float64{2 * p.Distance * scale[0], 2 * p.Distance * scale[1], 2 * p.Distance * scale[2]}, 1e-5)
			near(name+" blend distance", float64(o.ReflectionProbe.BlendDistance), p.Falloff*p.Distance*min(scale[0], scale[1], scale[2]), 1e-5)
			// An ellipsoid influence is the sphere inscribed in its box, and the probe captures between Blender's clipping distances.
			if want := map[string]string{"BOX": "", "ELIPSOID": sceneformat.ReflectionProbeShapeSphere}[p.InfluenceType]; o.ReflectionProbe.Shape != want {
				t.Errorf("%s shape %q, Blender %s", name, o.ReflectionProbe.Shape, p.InfluenceType)
			}
			if rp := o.ReflectionProbe; rp.ClipNear == nil || rp.ClipFar == nil {
				t.Errorf("%s: no clipping distances, Blender %.6g to %.6g", name, p.ClipStart, p.ClipEnd)
			} else {
				near(name+" clip near", float64(*rp.ClipNear), p.ClipStart, 1e-6)
				near(name+" clip far", float64(*rp.ClipFar), p.ClipEnd, 1e-6)
			}
		case "VOLUME":
			if !ok || o.LightProbeGrid == nil {
				t.Errorf("probe %s not a probe grid", name)
				continue
			}
			g := o.LightProbeGrid
			if *g.Counts != [3]int{p.ResolutionX, p.ResolutionZ, p.ResolutionY} {
				t.Errorf("%s counts %v, Blender %d x %d x %d", name, *g.Counts, p.ResolutionX, p.ResolutionY, p.ResolutionZ)
			}
			size := *g.Size
			nearVec(name+" size", [3]float64{float64(size[0]), float64(size[1]), float64(size[2])}, [3]float64{2 * scale[0], 2 * scale[1], 2 * scale[2]}, 1e-5)
			near(name+" intensity", float64(*g.Intensity), p.Intensity, 1e-6)
		default:
			if ok {
				t.Errorf("plane probe %s staged as %+v", name, o)
			}
		}
	}

	// Speakers.
	for name, sp := range rec.Speakers {
		o, ok := byID[name]
		if !ok || o.Sound == nil {
			t.Errorf("speaker %s not staged", name)
			continue
		}
		d := o.Sound
		nearVec(name+" position", [3]float64{float64(o.X), float64(o.Y), float64(o.PosZ)}, glbPoint(column(sp.Matrix, 3)), 1e-5)
		z := column(sp.Matrix, 2)
		zl := length3(z)
		nearVec(name+" direction", forward(o), glbPoint([3]float64{-z[0] / zl, -z[1] / zl, -z[2] / zl}), 1e-5)
		if d.Autoplay == sp.Muted || d.Rolloff != "exponential" || d.Sound != "s."+name+".sound.yaml" {
			t.Errorf("%s emitter %+v", name, d)
		}
		near(name+" volume", float64(d.Volume), sp.Volume, 1e-6)
		near(name+" near", float64(d.Near), sp.DistanceReference, 1e-6)
		near(name+" rolloff factor", float64(d.RolloffFactor), sp.Attenuation, 1e-6)
		if sp.DistanceMax < 1e30 {
			near(name+" far", float64(d.Far), sp.DistanceMax, 1e-6)
			// Blender keeps a speaker past its maximum distance at the volume it has there.
			if d.FarMode != "clamp" {
				t.Errorf("%s far mode %q, want clamp", name, d.FarMode)
			}
		}
		if sp.ConeOuter < 360 {
			near(name+" cone outer", float64(d.Cone.Outer), sp.ConeOuter*math.Pi/180, 1e-6)
			near(name+" cone inner", float64(d.Cone.Inner), sp.ConeInner*math.Pi/180, 1e-6)
			near(name+" cone outer gain", float64(d.Cone.OuterGain), sp.ConeVolumeOuter, 1e-6)
		}
		var audio, resource []byte
		for _, f := range files {
			switch f.Path {
			case "s." + name + ".wav":
				audio = f.Data
			case d.Sound:
				resource = f.Data
			}
		}
		if len(audio) != sp.Packed {
			t.Errorf("%s: sound of %d bytes, Blender packed %d", name, len(audio), sp.Packed)
		}
		if !strings.Contains(string(resource), `source: "s.`+name+`.wav"`) || (sp.Pitch != 1) != strings.Contains(string(resource), "pitch: [1.2, 1.2]") {
			t.Errorf("%s: sound resource\n%s", name, resource)
		}
	}

	// Placed at half a metre a Blender unit, distances halve, point, spot and area lights keep what they light as bright with a quarter of the power, and the fog is twice as thick.
	_, half, _ := s.Docs(0.5, [3]float64{}, "w.hdr", "s.", map[string]bool{})
	env2, _, _ := s.Docs(0.5, [3]float64{}, "w.hdr", "s.", map[string]bool{})
	near("fog density at half scale", float64(env2.Fog.Density), 2*rec.World.VolumeDensity, 1e-6)
	for _, o := range half {
		full := byID[o.ID]
		near(o.ID+" x at half scale", float64(o.X), float64(full.X)/2, 1e-5)
		switch {
		case o.Light != nil && o.Light.Kind != sceneformat.LightDirectional:
			near(o.ID+" intensity at half scale", float64(*o.Light.Intensity), float64(*full.Light.Intensity)/4, 1e-5)
			near(o.ID+" radius at half scale", float64(o.Light.Radius), float64(full.Light.Radius)/2, 1e-6)
		case o.Camera != nil:
			near(o.ID+" near at half scale", float64(*o.Camera.Near), float64(*full.Camera.Near)/2, 1e-6)
			if o.Camera.DOF != nil {
				near(o.ID+" focus at half scale", float64(o.Camera.DOF.FocusDistance), float64(full.Camera.DOF.FocusDistance)/2, 1e-5)
				near(o.ID+" f-stop at half scale", float64(o.Camera.DOF.FStop), float64(full.Camera.DOF.FStop)*2, 1e-5)
			}
		case o.Sound != nil:
			near(o.ID+" sound near at half scale", float64(o.Sound.Near), float64(full.Sound.Near)/2, 1e-6)
		}
	}
}

// TestBlendSpeakersAndProbesKeepTheirNodes holds the speakers and light probes of testdata/stage_b52.blend to what Blender's glTF exporter writes of them, a plain node each, and their reports to saying so.
func TestBlendSpeakersAndProbesKeepTheirNodes(t *testing.T) {
	data, err := os.ReadFile("testdata/stage_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{BakeSize: 8})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]bool{}
	for _, n := range doc.Nodes {
		nodes[n.Name] = true
	}
	for _, name := range []string{"Quiet", "Speaker", "BoxProbe", "PlaneProbe", "SphereProbe", "VolumeProbe"} {
		if !nodes[name] {
			t.Errorf("the GLB has no node %s", name)
		}
		i := slices.IndexFunc(rep.Dropped, func(d Drop) bool { return d.Kind == "object_type" && d.Target == name })
		if i < 0 || !strings.Contains(rep.Dropped[i].Detail, "the GLB keeps only its node") {
			t.Errorf("%s: no object_type drop saying the GLB keeps only its node", name)
		}
	}
}

// TestBlendStageRenderFlags stages testdata/renderflags_b52.blend (testdata/gen/make_renderflags_fixtures.py) and holds each root object of the model to the Cycles visibility Blender gives its object: a holdout, its own or its collection's, a shadow catcher, the kinds of ray that do not see it and a shadow it does not cast; and checks that the settings scene objects cannot take, the render settings NSGo Game has no counterpart for and, in the animated scene, the visibility it leaves the model whole for are reported.
func TestBlendStageRenderFlags(t *testing.T) {
	data, err := os.ReadFile("testdata/renderflags_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/renderflags_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var truth struct {
		Objects map[string]struct {
			Type         string  `json:"type"`
			Parent       *string `json:"parent"`
			Camera       bool    `json:"visible_camera"`
			Diffuse      bool    `json:"visible_diffuse"`
			Glossy       bool    `json:"visible_glossy"`
			Transmission bool    `json:"visible_transmission"`
			Shadow       bool    `json:"visible_shadow"`
			Holdout      bool    `json:"is_holdout"`
			Catcher      bool    `json:"is_shadow_catcher"`
		} `json:"objects"`
		Collections map[string]struct {
			Holdout bool     `json:"holdout"`
			Objects []string `json:"objects"`
		} `json:"collections"`
		Scenes map[string]struct {
			MotionBlur bool    `json:"use_motion_blur"`
			Shutter    float64 `json:"motion_blur_shutter"`
			Freestyle  bool    `json:"use_freestyle"`
			Compositor *string `json:"compositor"`
			Strips     int     `json:"strips"`
		} `json:"scenes"`
	}
	if err := json.Unmarshal(raw, &truth); err != nil {
		t.Fatal(err)
	}
	_, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{BakeSize: 8})
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Stage
	if !s.Stages() || !s.Split() {
		t.Fatalf("the stage does not split the model for its objects' visibility: stages %v, split %v", s.Stages(), s.Split())
	}
	roots := map[string]sceneformat.ObjectDoc{}
	for _, o := range s.ModelObjects("m.glb", 1, [3]float64{}, map[string]bool{}) {
		roots[o.ModelNode] = o
	}
	inHoldout := map[string]bool{}
	for _, c := range truth.Collections {
		for _, o := range c.Objects {
			inHoldout[o] = inHoldout[o] || c.Holdout
		}
	}
	checked := 0
	for name, o := range truth.Objects {
		if o.Type != "MESH" || o.Parent != nil || name == "Mover" {
			continue
		}
		doc, ok := roots[name]
		if !ok {
			t.Errorf("no root object draws %s", name)
			continue
		}
		checked++
		holdout := o.Holdout || inHoldout[name]
		if doc.Holdout != holdout || doc.ShadowCatcher != (o.Catcher && !holdout) {
			t.Errorf("%s: holdout %v, shadow catcher %v; Blender's holdout %v, shadow catcher %v", name, doc.Holdout, doc.ShadowCatcher, holdout, o.Catcher)
		}
		if want := map[bool]sceneformat.CastShadowMode{true: "", false: sceneformat.CastShadowOff}[o.Shadow]; doc.CastShadow != want {
			t.Errorf("%s: castShadow %q, want %q", name, doc.CastShadow, want)
		}
		rv := doc.RayVisibility
		if all := o.Camera && o.Diffuse && o.Glossy && o.Transmission; all != (rv == nil) {
			t.Errorf("%s: ray visibility %+v, Blender's camera %v, diffuse %v, glossy %v, transmission %v", name, rv, o.Camera, o.Diffuse, o.Glossy, o.Transmission)
			continue
		}
		if rv == nil {
			continue
		}
		for _, k := range []struct {
			what string
			got  *bool
			seen bool
		}{{"camera", rv.Camera, o.Camera}, {"diffuse", rv.Diffuse, o.Diffuse}, {"glossy", rv.Glossy, o.Glossy}, {"transmission", rv.Transmission, o.Transmission}} {
			if hidden := k.got != nil && !*k.got; hidden == k.seen || k.got != nil && *k.got {
				t.Errorf("%s: %s rays %v, Blender's %v", name, k.what, k.got, k.seen)
			}
		}
	}
	if checked != 8 {
		t.Errorf("checked %d root objects, want 8", checked)
	}
	// Child is a holdout below Parent, which is not, and Parent's object draws them both.
	if roots["Parent"].Holdout || !truth.Objects["Child"].Holdout {
		t.Errorf("Parent is staged as a holdout, or Child is not one in the fixture")
	}

	sc := truth.Scenes["Flags"]
	if !sc.MotionBlur || !sc.Freestyle || sc.Compositor == nil || sc.Strips != 2 {
		t.Fatalf("fixture scene %+v", sc)
	}
	dropped := func(kind, target, part string) {
		t.Helper()
		if !slices.ContainsFunc(rep.Stage.Dropped, func(d Drop) bool {
			return d.Kind == kind && d.Target == target && strings.Contains(d.Detail, part)
		}) {
			t.Errorf("no %s drop for %s saying %q in %+v", kind, target, part, rep.Stage.Dropped)
		}
	}
	dropped("render", "Flags", "motion blur, the shutter open for 0.7 frames")
	dropped("render", "Flags", "Freestyle")
	dropped("render", *sc.Compositor, "compositor")
	dropped("render", "Flags", "2 strips")
	dropped("object_visibility", "Bounce", "Indirect Only")
	dropped("object_visibility", "Lamp", "light's ray visibility")
	dropped("object_visibility", "Both", "both a holdout and a shadow catcher")
	dropped("object_visibility", "Ghost", "volume scatter")
	dropped("object_visibility", "Child", "differ from Parent's")
	for _, d := range rep.Stage.Dropped {
		if d.Kind == "object_visibility" && (d.Target == "Plain" || d.Target == "Cutout" || d.Target == "Catcher" || d.Target == "InMasked") {
			t.Errorf("staged object reported: %+v", d)
		}
	}

	// The animated scene keeps its model whole, so that the cutscene plays its action, and reports its holdout.
	if a := truth.Scenes["Animated"]; a.MotionBlur || a.Freestyle || a.Compositor != nil || a.Strips != 0 || !truth.Objects["Mover"].Holdout {
		t.Fatalf("fixture scene Animated %+v", a)
	}
	_, _, arep, _, err := readBlend(data, fstest.MapFS{}, ".", BlendOptions{BakeSize: 8, scene: "Animated"})
	if err != nil {
		t.Fatal(err)
	}
	if len(arep.ActiveClips) == 0 || arep.Stage.Split() {
		t.Errorf("Animated: active clips %+v, split %v", arep.ActiveClips, arep.Stage.Split())
	}
	rep = arep
	dropped("object_visibility", "Mover", "stop its animation playing")
	if slices.ContainsFunc(rep.Stage.Dropped, func(d Drop) bool { return d.Kind == "render" && d.Target == "Animated" }) {
		t.Errorf("Animated reports render settings it does not use: %+v", rep.Stage.Dropped)
	}
}
