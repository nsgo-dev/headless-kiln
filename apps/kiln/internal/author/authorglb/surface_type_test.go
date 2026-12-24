package authorglb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d/physics3dgltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// surfaceTestGLB writes a GLB with materials Metal_Rail, Wood_Crate, Grass, Glass_Window and an unnamed one, each drawn by its own node, and collision nodes: Crate-convcolonly (built from Crate), UCX_Rail_00 (from Rail), Ground-boxcolonly (from nothing in the file) and the drawn collider Window-convcol.
func surfaceTestGLB(t *testing.T, dir string) string {
	t.Helper()
	pbr := func(metallic float64) map[string]any {
		return map[string]any{"pbrMetallicRoughness": map[string]any{"metallicFactor": metallic}}
	}
	mats := []map[string]any{pbr(1), pbr(0), pbr(0), pbr(0), pbr(0)}
	for i, name := range []string{"Metal_Rail", "Wood_Crate", "Grass", "Glass_Window", ""} {
		if name != "" {
			mats[i]["name"] = name
		}
	}
	mats[1]["extras"] = map[string]any{"author": "kept"}
	// Triangle counts: rail 6, crate 12, grass 100, window 2, unnamed 1, collider mesh 4.
	counts := []int{18, 36, 300, 6, 3, 12}
	var accessors, meshes []map[string]any
	for i, c := range counts {
		accessors = append(accessors, map[string]any{"componentType": 5123, "count": c, "type": "SCALAR"})
		prim := map[string]any{"attributes": map[string]any{}, "indices": i}
		if i < len(mats) {
			prim["material"] = i
		}
		meshes = append(meshes, map[string]any{"name": "mesh" + strconv.Itoa(i), "primitives": []any{prim}})
	}
	nodes := []map[string]any{
		{"name": "Rail", "mesh": 0},
		{"name": "Crate", "mesh": 1},
		{"name": "Lawn", "mesh": 2},
		{"name": "Window", "mesh": 3},
		{"name": "Blob", "mesh": 4},
		{"name": "Crate-convcolonly", "mesh": 5},
		{"name": "UCX_Rail_00", "mesh": 5},
		{"name": "Ground-boxcolonly", "mesh": 5, "extras": map[string]any{"collider": "box"}},
		{"name": "Window-convcol", "mesh": 3},
	}
	doc := map[string]any{
		"asset":     map[string]any{"version": "2.0"},
		"scene":     0,
		"scenes":    []any{map[string]any{"nodes": []int{0, 1, 2, 3, 4, 5, 6, 7, 8}}},
		"nodes":     nodes,
		"meshes":    meshes,
		"materials": mats,
		"accessors": accessors,
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "props.glb")
	if err := os.WriteFile(p, authormeshislands.PackGLBBytes(jb, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func surfaceRun(t *testing.T, opts SurfaceTypeOptions) (SurfaceTypeReport, string) {
	t.Helper()
	dir := t.TempDir()
	in := surfaceTestGLB(t, dir)
	out := filepath.Join(dir, "out", "props.glb")
	rep, err := SurfaceTypeGLB(in, out, opts)
	if err != nil {
		t.Fatal(err)
	}
	return rep, out
}

func surfaceDocOf(t *testing.T, path string) *surfaceDoc {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadSurfaceDoc(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSurfaceTypeAuto(t *testing.T) {
	rep, out := surfaceRun(t, SurfaceTypeOptions{Auto: true})
	want := []struct{ surface, from, confidence string }{
		{"metal", SurfaceFromName, "high"},
		{"wood", SurfaceFromName, "high"},
		{"grass", SurfaceFromName, "high"},
		{"glass", SurfaceFromName, "high"},
		{SurfaceDefault, SurfaceFromNone, "none"},
	}
	if len(rep.Materials) != len(want) {
		t.Fatalf("materials = %+v", rep.Materials)
	}
	for i, w := range want {
		m := rep.Materials[i]
		if m.Surface != w.surface || m.From != w.from || m.Confidence != w.confidence {
			t.Errorf("material %d %q: %s from %s (%s), want %s from %s (%s)", i, m.Name, m.Surface, m.From, m.Confidence, w.surface, w.from, w.confidence)
		}
	}
	if len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "(unnamed)") {
		t.Errorf("warnings = %q, want one for the unnamed material", rep.Warnings)
	}
	if rep.Dominant != "grass" {
		t.Errorf("dominant = %s, want grass", rep.Dominant)
	}

	d := surfaceDocOf(t, out)
	for i, w := range want {
		if got := extrasString(d.materials[i], SurfaceExtrasKey); got != w.surface {
			t.Errorf("material %d extras.%s = %q, want %s", i, SurfaceExtrasKey, got, w.surface)
		}
	}
	if extrasString(d.materials[1], "author") != "kept" {
		t.Errorf("material 1 lost its extras: %s", d.materials[1]["extras"])
	}
}

func TestSurfaceTypeColliders(t *testing.T) {
	rep, out := surfaceRun(t, SurfaceTypeOptions{Auto: true})
	want := map[string]struct {
		surface, source string
		physics         bool
	}{
		"Crate-convcolonly": {"wood", "Crate", true},
		"UCX_Rail_00":       {"metal", "Rail", false},
		"Ground-boxcolonly": {"grass", "model", true},
		"Window-convcol":    {"glass", "self", true},
	}
	if len(rep.Colliders) != len(want) {
		t.Fatalf("colliders = %+v", rep.Colliders)
	}
	d := surfaceDocOf(t, out)
	metal, wood, grass := BuiltinSurfaceTypes()[2], BuiltinSurfaceTypes()[3], BuiltinSurfaceTypes()[5]
	for _, c := range rep.Colliders {
		w := want[c.Name]
		if c.Surface != w.surface || c.Source != w.source || c.Physics != w.physics {
			t.Errorf("%s: %s from %s physics %t, want %s from %s physics %t", c.Name, c.Surface, c.Source, c.Physics, w.surface, w.source, w.physics)
		}
		n := d.nodes[c.Node]
		if got := extrasString(n, SurfaceExtrasKey); got != w.surface {
			t.Errorf("%s: extras.%s = %q", c.Name, SurfaceExtrasKey, got)
		}
		info, ok, err := gltf.ParseNodeCollider(gltf.Node{Name: c.Name, Mesh: d.nodeMesh(c.Node), Extras: n["extras"]})
		if !w.physics {
			if ok {
				t.Errorf("%s became an NSGo Game collider", c.Name)
			}
			continue
		}
		if err != nil || !ok {
			t.Fatalf("%s: not a collider after tagging: %v", c.Name, err)
		}
		var s SurfaceType
		for _, st := range []SurfaceType{metal, wood, grass, BuiltinSurfaceTypes()[9]} {
			if st.Name == w.surface {
				s = st
			}
		}
		if !info.HasFriction || info.Friction != float32(s.Friction) || !info.HasRestitution || info.Restitution != float32(s.Restitution) || info.Surface != s.Name {
			t.Errorf("%s: surface %q friction %v/%t restitution %v/%t, want %s's %v and %v", c.Name, info.Surface, info.Friction, info.HasFriction, info.Restitution, info.HasRestitution, s.Name, s.Friction, s.Restitution)
		}
		if c.Name == "Ground-boxcolonly" && (info.Kind != gltf.ColliderBox || info.Draw) {
			t.Errorf("Ground-boxcolonly: kind %s draw %t, want a collision-only box", info.Kind, info.Draw)
		}
	}

	// A body built from the box collider gives its part the surface's friction and restitution, named by the surface. The fixture's meshes have no positions, so only the box, sized from nothing in the file, makes a part.
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := doc.ColliderNodes()
	if err != nil {
		t.Fatal(err)
	}
	surfaces := map[string]SurfaceType{}
	for _, st := range BuiltinSurfaceTypes() {
		surfaces[st.Name] = st
	}
	if len(nodes) != 3 {
		t.Fatalf("the scene has %d NSGo Game colliders, want 3", len(nodes))
	}
	for _, nc := range nodes {
		if nc.Kind != gltf.ColliderBox {
			continue
		}
		shape := physics3dgltf.BuildBodyShape(doc, []gltf.NodeCollider{nc}, physics3dgltf.BodyShapeOptions{ConcaveAsHull: true})
		if len(shape.Children) != 1 {
			t.Errorf("%s: %d parts, want 1", nc.NodeName, len(shape.Children))
			continue
		}
		m := shape.Children[0].Material
		if m == nil {
			t.Errorf("%s: its part has no material of its own", nc.NodeName)
			continue
		}
		st, ok := surfaces[m.Name]
		if !ok || m.Friction != float32(st.Friction) || m.Restitution != float32(st.Restitution) {
			t.Errorf("%s: part material %+v, want its surface's", nc.NodeName, *m)
		}
	}
}

func TestSurfaceTypeMap(t *testing.T) {
	rules, err := ParseSurfaceMap("metal_*=plastic, Gr*=dirt")
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := surfaceRun(t, SurfaceTypeOptions{Auto: true, Map: rules})
	got := map[string]string{}
	for _, m := range rep.Materials {
		got[m.Name] = m.Surface + "/" + m.From
	}
	if got["Metal_Rail"] != "plastic/map" || got["Grass"] != "dirt/map" || got["Wood_Crate"] != "wood/name" {
		t.Errorf("surfaces = %v", got)
	}

	// -map alone tags what it matches and leaves the rest default; a second run keeps the tags it finds.
	rules, _ = ParseSurfaceMap("Wood_*=wood")
	dir := t.TempDir()
	in := surfaceTestGLB(t, dir)
	first := filepath.Join(dir, "a.glb")
	if _, err := SurfaceTypeGLB(in, first, SurfaceTypeOptions{Map: rules}); err != nil {
		t.Fatal(err)
	}
	rules, _ = ParseSurfaceMap("Grass=grass")
	rep, err = SurfaceTypeGLB(first, filepath.Join(dir, "b.glb"), SurfaceTypeOptions{Map: rules})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Materials[1].Surface != "wood" || rep.Materials[1].From != SurfaceFromExisting || rep.Materials[2].Surface != "grass" || rep.Materials[0].Surface != SurfaceDefault {
		t.Errorf("second run = %+v", rep.Materials)
	}

	for _, bad := range []string{"", "Metal_*", "=metal", "[=metal"} {
		if _, err := ParseSurfaceMap(bad); err == nil {
			t.Errorf("ParseSurfaceMap(%q) accepted", bad)
		}
	}
	rules, _ = ParseSurfaceMap("*=lava")
	if _, err := SurfaceTypeGLB(in, filepath.Join(dir, "c.glb"), SurfaceTypeOptions{Map: rules}); err == nil {
		t.Error("an unknown surface in -map was accepted")
	}
}

func TestSurfaceTypeInference(t *testing.T) {
	mat := func(name string, extra map[string]any) map[string]json.RawMessage {
		m := map[string]any{"name": name}
		for k, v := range extra {
			m[k] = v
		}
		raw, _ := json.Marshal(m)
		var out map[string]json.RawMessage
		_ = json.Unmarshal(raw, &out)
		return out
	}
	types := BuiltinSurfaceTypes()
	for _, c := range []struct {
		name               string
		extra              map[string]any
		surface, from, con string
	}{
		{"Brushed_Steel_01", nil, "metal", SurfaceFromPreset, "high"},
		{"OakWood", nil, "wood", SurfaceFromPreset, "high"},
		{"frosted-glass", nil, "glass", SurfaceFromPreset, "high"},
		{"Metal_Wood_Trim", nil, "metal", SurfaceFromName, "medium"},
		{"Cobblestone", nil, "stone", SurfaceFromName, "high"},
		{"M_07", map[string]any{"pbrMetallicRoughness": map[string]any{}}, "metal", SurfaceFromPBR, "low"},
		{"M_08", map[string]any{"pbrMetallicRoughness": map[string]any{"metallicFactor": 0}, "extensions": map[string]any{"KHR_materials_transmission": map[string]any{"transmissionFactor": 1}}}, "glass", SurfaceFromPBR, "low"},
		{"M_09", map[string]any{"pbrMetallicRoughness": map[string]any{"metallicFactor": 0.2}}, SurfaceDefault, SurfaceFromNone, "none"},
	} {
		sm := assignSurface(0, mat(c.name, c.extra), SurfaceTypeOptions{Auto: true}, types)
		if sm.Surface != c.surface || sm.From != c.from || sm.Confidence != c.con {
			t.Errorf("%s: %s from %s (%s, %s), want %s from %s (%s)", c.name, sm.Surface, sm.From, sm.Confidence, sm.Evidence, c.surface, c.from, c.con)
		}
	}
}

func TestSurfaceTypesYAML(t *testing.T) {
	types, err := ApplySurfaceTypesYAML(BuiltinSurfaceTypes(), []byte("metal: {friction: 0.25}\nlava:\n  restitution: 0\n  density: 3100\n  keywords: [magma, Lava]\n"))
	if err != nil {
		t.Fatal(err)
	}
	last := types[len(types)-1]
	if last.Name != "lava" || last.Density != 3100 || last.Friction != 0.5 || !slices.Equal(last.Keywords, []string{"magma", "lava"}) {
		t.Errorf("lava = %+v", last)
	}
	if types[2].Name != "metal" || types[2].Friction != 0.25 || types[2].StaticFriction != 0.5 {
		t.Errorf("metal = %+v", types[2])
	}
	if BuiltinSurfaceTypes()[2].Friction != 0.4 {
		t.Error("the built-in set changed")
	}
	sm := assignSurface(0, map[string]json.RawMessage{"name": json.RawMessage(`"Magma_Flow"`)}, SurfaceTypeOptions{Auto: true}, types)
	if sm.Surface != "lava" {
		t.Errorf("Magma_Flow = %s, want lava", sm.Surface)
	}
	for _, bad := range []string{"Metal: {}", "metal: {friction: -1}", "ice: {restitution: 2}", "ice: {frictionCombine: sum}", "ice: {grip: 1}"} {
		if _, err := ApplySurfaceTypesYAML(BuiltinSurfaceTypes(), []byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func surfaceINI(t *testing.T, data []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if k, v, ok := strings.Cut(line, " = "); ok {
			out[k] = v
		}
	}
	return out
}

func TestSurfaceTypeEngines(t *testing.T) {
	rep, out := surfaceRun(t, SurfaceTypeOptions{Auto: true, Engines: SurfaceEngines})
	dir := filepath.Dir(out)
	used := []string{}
	for _, s := range rep.Surfaces {
		used = append(used, s.Name)
	}
	if !slices.Equal(used, []string{SurfaceDefault, "metal", "wood", "grass", "glass"}) {
		t.Fatalf("surfaces = %v", used)
	}
	read := func(rel string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, s := range rep.Surfaces {
		// Unity
		var u struct {
			PhysicMaterial struct {
				Name            string  `yaml:"m_Name"`
				DynamicFriction float64 `yaml:"dynamicFriction"`
				StaticFriction  float64 `yaml:"staticFriction"`
				Bounciness      float64 `yaml:"bounciness"`
				FrictionCombine int     `yaml:"frictionCombine"`
			} `yaml:"PhysicMaterial"`
		}
		raw := read("unity/PhysicMaterials/PM_" + surfaceTitle(s.Name) + ".physicMaterial")
		if !bytes.HasPrefix(raw, []byte("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!134 &13400000\n")) {
			t.Fatalf("unity %s header:\n%s", s.Name, raw)
		}
		if err := yaml.Unmarshal(raw[bytes.Index(raw, []byte("PhysicMaterial:")):], &u); err != nil {
			t.Fatal(err)
		}
		if u.PhysicMaterial.DynamicFriction != s.Friction || u.PhysicMaterial.StaticFriction != s.StaticFriction || u.PhysicMaterial.Bounciness != s.Restitution {
			t.Errorf("unity %s = %+v", s.Name, u.PhysicMaterial)
		}
		var meta struct {
			GUID string `yaml:"guid"`
		}
		if err := yaml.Unmarshal(read("unity/PhysicMaterials/PM_"+surfaceTitle(s.Name)+".physicMaterial.meta"), &meta); err != nil || len(meta.GUID) != 32 {
			t.Errorf("unity %s meta guid %q: %v", s.Name, meta.GUID, err)
		}
		// Godot
		g := surfaceINI(t, read("godot/physics/"+s.Name+".tres"))
		if g["friction"] != surfaceFloat(s.Friction) || g["bounce"] != surfaceFloat(s.Restitution) || g["resource_name"] != strconv.Quote(s.Name) {
			t.Errorf("godot %s = %v", s.Name, g)
		}
		// NSGo Game
		pm, err := resource.ParseAs[*resource.PhysicsMaterial](read("nsgo/" + s.Name + ".physics.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if *pm.Friction != float32(s.Friction) || *pm.Restitution != float32(s.Restitution) {
			t.Errorf("nsgo %s friction %v restitution %v", s.Name, *pm.Friction, *pm.Restitution)
		}
		if pm.StaticFriction == nil || *pm.StaticFriction != float32(s.StaticFriction) || pm.FrictionCombine != s.FrictionCombine || pm.RestitutionCombine != s.BounceCombine {
			t.Errorf("nsgo %s static friction %v, combine %q and %q, want %v, %q and %q", s.Name, pm.StaticFriction, pm.FrictionCombine, pm.RestitutionCombine, s.StaticFriction, s.FrictionCombine, s.BounceCombine)
		}
	}
	var m surfaceMapping
	for _, engine := range []string{"unity", "godot", "nsgo"} {
		if err := json.Unmarshal(read(engine+"/props_surfaces.json"), &m); err != nil {
			t.Fatal(err)
		}
		if m.Engine != engine || len(m.Materials) != 5 || m.Materials[0].Surface != "metal" || len(m.Colliders) != 4 || m.Surfaces["metal"].Friction != 0.4 || m.Surfaces["metal"].Asset == "" {
			t.Errorf("%s mapping = %+v", engine, m)
		}
	}
	if m.Surfaces["glass"].GUID != "" {
		t.Error("nsgo mapping has a guid")
	}

	py := string(read("unreal/props_surfaces.py"))
	for _, want := range []string{
		"# [/Script/Engine.PhysicsSettings]",
		"# +PhysicalSurfaces=(Type=SurfaceType1,Name=\"Concrete\")",
		"# +PhysicalSurfaces=(Type=SurfaceType17,Name=\"Tile\")",
		"\"metal\": {\n        \"asset\": \"PM_Metal\",\n        \"surface_type\": unreal.PhysicalSurface.SURFACE_TYPE2,\n        \"friction\": 0.4,\n        \"static_friction\": 0.5,\n        \"restitution\": 0.15,\n        \"density\": 7.85,\n    },",
		"unreal.PhysicalSurface.SURFACE_TYPE_DEFAULT",
		"\"Metal_Rail\": \"metal\",",
		"STATIC_MESHES = {\n    \"Rail\": \"metal\",\n}",
		"set_editor_property(\"phys_material\"",
	} {
		if !strings.Contains(py, want) {
			t.Errorf("unreal script lacks %q:\n%s", want, py)
		}
	}
	if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, "DefaultEngine.ini by hand") }) {
		t.Errorf("notes = %q", rep.Notes)
	}
}

func TestSurfaceTypeCombineModes(t *testing.T) {
	types := BuiltinSurfaceTypes()
	rubber := types[slices.IndexFunc(types, func(s SurfaceType) bool { return s.Name == "rubber" })]
	ice := types[slices.IndexFunc(types, func(s SurfaceType) bool { return s.Name == "ice" })]
	if g := surfaceINI(t, godotPhysicsMaterial(rubber)); g["rough"] != "true" || g["absorbent"] != "false" {
		t.Errorf("godot rubber = %v", g)
	}
	if !bytes.Contains(unityPhysicMaterial(ice), []byte("frictionCombine: 1\n")) || !bytes.Contains(unityPhysicMaterial(rubber), []byte("bounceCombine: 3\n")) {
		t.Error("unity combine modes")
	}
	rep := &SurfaceTypeReport{Output: "x.glb", Surfaces: []SurfaceType{ice}}
	py, err := unrealSurfaceScript(rep, types)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(py, []byte("\"override_friction_combine_mode\": True,\n        \"friction_combine_mode\": unreal.FrictionCombineMode.MIN,")) {
		t.Errorf("unreal ice:\n%s", py)
	}
}

func TestSurfaceTypeDeterministic(t *testing.T) {
	run := func() map[string][]byte {
		rep, out := surfaceRun(t, SurfaceTypeOptions{Auto: true, Engines: SurfaceEngines})
		files := map[string][]byte{}
		for _, p := range append(rep.Written, out) {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(filepath.Dir(out), p)
			files[rel] = data
		}
		return files
	}
	a, b := run(), run()
	if len(a) != len(b) || len(a) < 10 {
		t.Fatalf("%d and %d files", len(a), len(b))
	}
	for k, v := range a {
		if !bytes.Equal(v, b[k]) {
			t.Errorf("%s differs between runs", k)
		}
	}
}

func TestSurfaceTypeScene(t *testing.T) {
	dir := t.TempDir()
	in := surfaceTestGLB(t, dir)
	out := filepath.Join(dir, "models", "props-surf.glb")
	scenePath := filepath.Join(dir, "level.scene.yaml")
	src := `version: 4
layers:
  - name: level
    objects:
      - id: props
        model: models/props-surf.glb
        components:
          body3d: {version: 1, kind: dynamic, mass: 1}
      - id: decor
        model: models/props-surf.glb
      - id: other
        model: other.glb
        components:
          body3d: {version: 1, kind: static}
`
	if err := os.WriteFile(scenePath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := SurfaceTypeGLB(in, out, SurfaceTypeOptions{Auto: true, Engines: []string{SurfaceEngineNSGo}, Scene: scenePath})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scene == nil || !slices.Equal(rep.Scene.Objects, []string{"props"}) || rep.Scene.PhysicsMaterial != "models/nsgo/grass.physics.yaml" {
		t.Fatalf("scene = %+v", rep.Scene)
	}
	raw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	objs := doc.Layers[0].Objects
	body := objs[0].Components[sceneformat.Body3DComponentName].(map[string]any)
	if body["physicsMaterial"] != rep.Scene.PhysicsMaterial {
		t.Errorf("props body3d = %v", body)
	}
	if other := objs[2].Components[sceneformat.Body3DComponentName].(map[string]any); other["physicsMaterial"] != nil {
		t.Errorf("other body3d = %v", other)
	}
	pm, err := resource.NewLibrary(os.DirFS(dir)).PhysicsMaterial(rep.Scene.PhysicsMaterial)
	if err != nil || *pm.Friction != 0.55 {
		t.Fatalf("physics material %+v: %v", pm, err)
	}

	if _, err := SurfaceTypeGLB(in, out, SurfaceTypeOptions{Auto: true, Scene: scenePath}); err == nil {
		t.Error("a scene without the nsgo engine was accepted")
	}
}
