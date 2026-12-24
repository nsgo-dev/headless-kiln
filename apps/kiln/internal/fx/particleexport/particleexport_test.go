package particleexport

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// sparks is an additive, velocity-stretched cone emitter with a burst, a glow, drag, swirl, turbulence and curves, so one effect reaches most of each writer.
func sparks() *Effect {
	cfg := particles.Emitter3DConfig{
		Position:      math3d.Vec3{X: 0.5, Y: 1},
		Direction:     math3d.Vec3{Y: 1},
		Shape:         particles.Cone(0.04, 0),
		Billboard:     particles.BillboardStretched,
		Blend:         particles.BlendAdditive,
		StretchFactor: 0.02,
		Rate:          90,
		MaxParticles:  160,
		LifetimeMin:   400 * time.Millisecond,
		LifetimeMax:   1100 * time.Millisecond,
		SpeedMin:      3.5,
		SpeedMax:      6.5,
		Spread:        float32(38 * math.Pi / 180),
		Drag:          0.8,
		Gravity:       math3d.Vec3{Y: -9.81},
		SizeMin:       0.025,
		SizeMax:       0.055,
		SizeCurve:     particles.FloatCurve{{T: 0, Value: 0.7}, {T: 0.15, Value: 1}, {T: 1, Value: 0.15}},
		ColorCurve: particles.ColorCurve{
			{T: 0, Color: 0xfff5d1ff},
			{T: 0.35, Color: 0xff8c1ff2},
			{T: 1, Color: 0xbf260500},
		},
		TangentialAccel: particles.FloatCurve{{T: 0, Value: -2}, {T: 1, Value: -2}},
		Turbulence:      particles.Turbulence3D{Strength: 0.6, Scale: 2.5},
		Seed:            42,
	}
	e, err := FromConfig("emitter_sparks", cfg)
	if err != nil {
		panic(err)
	}
	e.Burst, e.Duration, e.Emissive = 40, 2, 3.5
	e.Bounds = &Bounds{Min: [3]float64{-1, -0.5, -1}, Max: [3]float64{1, 2.5, 1}}
	return e
}

// tscn is a parsed Godot text scene: each section's header and properties, in order.
type tscnSection struct {
	header string
	props  map[string]string
}

var headerAttr = regexp.MustCompile(`(\w+)=("[^"]*"|\S+?)[\] ]`)

func parseTscn(t *testing.T, data []byte) []tscnSection {
	t.Helper()
	var out []tscnSection
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "["):
			out = append(out, tscnSection{header: line, props: map[string]string{}})
		case strings.TrimSpace(line) == "":
		default:
			k, v, ok := strings.Cut(line, " = ")
			if !ok || len(out) == 0 {
				t.Fatalf("stray line %q", line)
			}
			if _, dup := out[len(out)-1].props[k]; dup {
				t.Fatalf("%s sets %s twice", out[len(out)-1].header, k)
			}
			out[len(out)-1].props[k] = v
		}
	}
	return out
}

func attr(header, key string) string {
	for _, m := range headerAttr.FindAllStringSubmatch(header+" ", -1) {
		if m[1] == key {
			return strings.Trim(m[2], `"`)
		}
	}
	return ""
}

func find(t *testing.T, secs []tscnSection, kind, typ string) tscnSection {
	t.Helper()
	for _, s := range secs {
		if strings.HasPrefix(s.header, "["+kind+" ") && attr(s.header, "type") == typ {
			return s
		}
	}
	t.Fatalf("no [%s type=%q]", kind, typ)
	return tscnSection{}
}

func nums(t *testing.T, s string) []float64 {
	t.Helper()
	s = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]*\(`).ReplaceAllString(s, "(")
	var out []float64
	for _, f := range regexp.MustCompile(`-?[0-9.]+(?:e-?[0-9]+)?`).FindAllString(s, -1) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestGodotScene(t *testing.T) {
	e := sparks()
	data, notes := Godot(e)
	again, _ := Godot(sparks())
	if !bytes.Equal(data, again) {
		t.Fatal("two runs wrote different scenes")
	}
	secs := parseTscn(t, data)
	if !strings.HasPrefix(secs[0].header, "[gd_scene load_steps=8 format=3]") {
		t.Fatalf("header %q", secs[0].header)
	}
	ids := map[string]bool{}
	for _, s := range secs {
		if id := attr(s.header, "id"); id != "" {
			ids[id] = true
		}
	}
	for _, s := range secs {
		for _, v := range s.props {
			for _, m := range regexp.MustCompile(`(?:Sub|Ext)Resource\("([^"]+)"\)`).FindAllStringSubmatch(v, -1) {
				if !ids[m[1]] {
					t.Errorf("%s refers to the missing resource %s", s.header, m[1])
				}
			}
		}
	}

	pm := find(t, secs, "sub_resource", "ParticleProcessMaterial").props
	want := map[string]string{
		"emission_shape":             "6",
		"emission_ring_axis":         "Vector3(0, 1, 0)",
		"emission_ring_radius":       "0.04",
		"emission_ring_inner_radius": "0",
		"direction":                  "Vector3(0, 1, 0)",
		"spread":                     "38",
		"initial_velocity_min":       "3.5",
		"initial_velocity_max":       "6.5",
		"gravity":                    "Vector3(0, -9.81, 0)",
		"turbulence_enabled":         "true",
		"scale_curve":                `SubResource("CurveTexture_scale")`,
		"color_ramp":                 `SubResource("GradientTexture1D_color")`,
	}
	for k, v := range want {
		if pm[k] != v {
			t.Errorf("ParticleProcessMaterial %s = %q, want %q", k, pm[k], v)
		}
	}
	near(t, "lifetime_randomness", nums(t, pm["lifetime_randomness"])[0], 1-0.4/1.1, 1e-6)
	near(t, "damping_min", nums(t, pm["damping_min"])[0], 0.8*5, 1e-6)
	near(t, "scale_max", nums(t, pm["scale_max"])[0], 0.055, 1e-6)
	// NSGo Game's tangential -2 about +Y; Godot's turns about gravity (-Y), so the sign stays.
	near(t, "tangential_accel_min", nums(t, pm["tangential_accel_min"])[0], -2, 1e-6)

	curve := find(t, secs, "sub_resource", "Curve").props
	pts := nums(t, curve["_data"])
	if curve["point_count"] != "3" || len(pts) != 18 {
		t.Fatalf("scale curve %v", curve)
	}
	for i, s := range e.Config.SizeCurve {
		near(t, "curve t", pts[6*i], float64(s.T), 1e-6)
		near(t, "curve value", pts[6*i+1], float64(s.Value), 1e-6)
		if pts[6*i+4] != 1 || pts[6*i+5] != 1 {
			t.Errorf("point %d tangents are not linear: %v", i, pts[6*i:6*i+6])
		}
	}
	near(t, "slope out of the second stop", pts[6+3], (0.15-1)/0.85, 1e-5)

	grad := find(t, secs, "sub_resource", "Gradient").props
	cols := nums(t, grad["colors"])
	offs := nums(t, grad["offsets"])
	if len(offs) != 3 || len(cols) != 12 {
		t.Fatalf("gradient %v", grad)
	}
	near(t, "first colour red, glowing", cols[0], 3.5, 1e-6)
	near(t, "middle alpha", cols[7], float64(0xf2)/255, 1e-6)
	near(t, "last alpha", cols[11], 0, 0)
	if find(t, secs, "sub_resource", "GradientTexture1D").props["use_hdr"] != "true" {
		t.Error("the glowing ramp is not HDR")
	}

	mat := find(t, secs, "sub_resource", "StandardMaterial3D").props
	if mat["blend_mode"] != "1" || mat["shading_mode"] != "0" || mat["vertex_color_use_as_albedo"] != "true" {
		t.Errorf("material %v", mat)
	}
	if _, ok := mat["billboard_mode"]; ok {
		t.Error("a velocity-aligned material must leave billboarding to transform_align")
	}
	quad := find(t, secs, "sub_resource", "QuadMesh").props
	near(t, "quad length", nums(t, quad["size"])[1], 1+5*0.02/0.04, 1e-6)

	var nodes []tscnSection
	for _, s := range secs {
		if strings.HasPrefix(s.header, "[node ") {
			nodes = append(nodes, s)
		}
	}
	if len(nodes) != 2 || attr(nodes[0].header, "type") != "GPUParticles3D" || attr(nodes[1].header, "name") != "Burst" {
		t.Fatalf("nodes %v", nodes)
	}
	root := nodes[0].props
	if root["amount"] != "99" || root["lifetime"] != "1.1" || root["transform_align"] != "3" || root["transform"] != "Transform3D(1, 0, 0, 0, 1, 0, 0, 0, 1, 0.5, 1, 0)" {
		t.Errorf("root node %v", root)
	}
	if b := nodes[1].props; b["amount"] != "40" || b["one_shot"] != "true" || b["explosiveness"] != "1" {
		t.Errorf("burst node %v", b)
	}
	if v := nums(t, root["visibility_aabb"]); len(v) != 6 || v[3] != 2 || v[4] != 3 {
		t.Errorf("visibility_aabb %q", root["visibility_aabb"])
	}
	for _, want := range []string{"drag", "turbulence", "no particle texture", "spread"} {
		if !hasNote(notes, want) {
			t.Errorf("no note on %s in %q", want, notes)
		}
	}
}

func hasNote(notes []string, s string) bool {
	for _, n := range notes {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

func TestGodotFlipbookTexture(t *testing.T) {
	e := sparks()
	e.Config.Billboard = particles.BillboardSpherical
	e.Config.Blend = particles.BlendAlpha
	e.Config.Flipbook = particles.Flipbook3D{Columns: 4, Rows: 2, Loop: true, RandomStart: true}
	e.Texture = "smoke.png"
	data, _ := Godot(e)
	secs := parseTscn(t, data)
	if ext := find(t, secs, "ext_resource", "Texture2D"); attr(ext.header, "path") != "smoke.png" {
		t.Errorf("texture %q", ext.header)
	}
	mat := find(t, secs, "sub_resource", "StandardMaterial3D").props
	for k, v := range map[string]string{"albedo_texture": `ExtResource("1_texture")`, "billboard_mode": "3", "particles_anim_h_frames": "4", "particles_anim_v_frames": "2", "particles_anim_loop": "true", "blend_mode": "0"} {
		if mat[k] != v {
			t.Errorf("material %s = %q, want %q", k, mat[k], v)
		}
	}
	pm := find(t, secs, "sub_resource", "ParticleProcessMaterial").props
	if pm["anim_speed_min"] != "1" || pm["anim_offset_max"] != "1" {
		t.Errorf("flipbook timing %v", pm)
	}
	if find(t, secs, "node", "GPUParticles3D").props["draw_order"] != "3" {
		t.Error("alpha-blended particles are not sorted by depth")
	}
}

func TestUnityFiles(t *testing.T) {
	files, notes, err := UnityFiles([]*Effect{sparks()}, "sparks")
	if err != nil {
		t.Fatal(err)
	}
	again, _, _ := UnityFiles([]*Effect{sparks()}, "sparks")
	if len(files) != 2 || files[0].Name != "sparks.particles.unity.json" || files[1].Name != "sparks.particles.unity.cs" {
		t.Fatalf("files %v", files)
	}
	for i := range files {
		if !bytes.Equal(files[i].Data, again[i].Data) {
			t.Errorf("%s differs between runs", files[i].Name)
		}
	}
	var doc unityDoc
	if err := json.Unmarshal(files[0].Data, &doc); err != nil {
		t.Fatal(err)
	}
	u := doc.Effects[0]
	if u.Rate != 90 || u.Burst != 40 || u.MaxParticles != 160 || u.Lifetime != [2]float64{0.4, 1.1} || u.Speed != [2]float64{3.5, 6.5} || u.Size != [2]float64{0.025, 0.055} {
		t.Errorf("main and emission %+v", u)
	}
	if u.Shape.Type != "cone" || u.Shape.Radius != 0.04 || u.Shape.Angle != 38 || u.Shape.Position != [3]float64{-0.5, 1, 0} || u.Shape.Direction != [3]float64{0, 1, 0} {
		t.Errorf("shape %+v", u.Shape)
	}
	if u.Gravity != [3]float64{0, -9.81, 0} || u.Drag != 0.8 || u.RenderMode != "stretch" || u.Blend != "additive" || u.Intensity != 3.5 {
		t.Errorf("forces and renderer %+v", u)
	}
	if u.Orbital <= 0 {
		t.Errorf("a counterclockwise swirl must orbit +Y in Unity, got %v", u.Orbital)
	}
	if len(u.SizeCurve.Keys) != 12 || u.SizeCurve.Keys[5] != 1 || len(u.ColorKeys) != 12 || len(u.AlphaKeys) != 6 || u.AlphaKeys[5] != 0 {
		t.Errorf("curves %+v %v %v", u.SizeCurve, u.ColorKeys, u.AlphaKeys)
	}
	script := string(files[1].Data)
	if lines := unitypackage.UnguardedEditorLines(files[1].Data); len(lines) > 0 {
		t.Errorf("UnityEditor outside #if UNITY_EDITOR on lines %v", lines)
	}
	for _, want := range []string{
		"#if UNITY_EDITOR", `[MenuItem("Tools/Kiln/Build Particles/sparks")]`, "public static class Particles_sparks", `"sparks.particles.unity.json"`,
		"main.startLifetime", "main.startSpeed", "main.maxParticles", "emission.rateOverTime", "emission.SetBursts",
		"ParticleSystemShapeType.Cone", "forceOverLifetime", "limit.drag", "noise.strength", "velocity.orbitalY",
		"sizeOverLife.size", "colorOverLife.color", "textureSheetAnimation", "ParticleSystemRenderMode.Stretch",
		"PrefabUtility.SaveAsPrefabAsset", "Universal Render Pipeline/Particles/Unlit",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	if strings.Contains(script, "__") {
		t.Error("script keeps a placeholder")
	}
	if !hasNote(notes, "orbital velocity") || !hasNote(notes, "fans directions") {
		t.Errorf("notes %q", notes)
	}
}

func TestNSGoRoundTrip(t *testing.T) {
	e := sparks()
	data, notes, err := NSGo(e)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := particles.UnmarshalConfig3DYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rate != 90 || cfg.MaxParticles != 160 || cfg.Billboard != particles.BillboardStretched || cfg.Blend != particles.BlendAdditive || len(cfg.ColorCurve) != 3 || cfg.ColorCurve[1].Color != 0xff8c1ff2 {
		t.Errorf("round trip %+v", cfg)
	}
	if s := ShapeOf(cfg); s.Kind != "cone" || s.Radius != 0.04 {
		t.Errorf("shape %+v", s)
	}
	if len(cfg.Bursts) != 1 || cfg.Bursts[0] != (particles.Burst{Count: 40}) {
		t.Errorf("bursts %+v, want the effect's 40 at the start", cfg.Bursts)
	}
	if hasNote(notes, "burst") || !hasNote(notes, "emissive") {
		t.Errorf("notes %q", notes)
	}
}

func TestFromConfigShapes(t *testing.T) {
	for _, c := range []struct {
		shape particles.Shape3D
		want  Shape
	}{
		{particles.Point3D(), Shape{Kind: "point"}},
		{particles.Sphere(0.5), Shape{Kind: "sphere", Radius: 0.5}},
		{particles.Box(1, 0.2, 3), Shape{Kind: "box", Width: 1, Height: 0.2, Depth: 3}},
		{particles.Cone(0.1, 0.3), Shape{Kind: "cone", Radius: 0.1, Angle: 0.3}},
		{particles.Ring3D(2), Shape{Kind: "ring", Radius: 2, InnerRadius: 2}},
		{particles.RingThick3D(2, 0.5), Shape{Kind: "ring", Radius: 2, InnerRadius: 0.5}},
	} {
		e, err := FromConfig("fx", particles.Emitter3DConfig{Shape: c.shape})
		if err != nil {
			t.Fatal(err)
		}
		if e.Shape != c.want {
			t.Errorf("%s: %+v, want %+v", c.shape, e.Shape, c.want)
		}
	}
}

func TestDroppedFeatureNotes(t *testing.T) {
	e := sparks()
	e.Config.Colliders = []particles.Collider3D{particles.PlaneCollider3D(math3d.Vec3{}, math3d.Vec3{Y: 1}, 0.3, 0)}
	e.Config.Trail = &particles.Trail3DConfig{}
	for _, engine := range []string{"godot", "unity"} {
		_, notes, err := Files(e, "fx", engine)
		if err != nil {
			t.Fatal(err)
		}
		if !hasNote(notes, "colliders are not carried") || !hasNote(notes, "trail is not carried") {
			t.Errorf("%s notes %q", engine, notes)
		}
	}
	if _, _, err := Files(e, "fx", "unreal"); err == nil {
		t.Error("unreal is not an engine")
	}
}
