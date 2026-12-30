package scenepreflight

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makePreflightUnitCubeMesh(withUV bool) render3d.Mesh {
	// Grounded unit cube: X in [-0.5, 0.5], Y in [0, 1], Z in [-0.5, 0.5].
	// 8 shared vertices, 12 triangles -> low ACMR, manifold, no slivers.
	positions := []math3d.Vec3{
		{X: -0.5, Y: 0, Z: 0.5},  // 0: front-bottom-left
		{X: 0.5, Y: 0, Z: 0.5},   // 1: front-bottom-right
		{X: 0.5, Y: 1, Z: 0.5},   // 2: front-top-right
		{X: -0.5, Y: 1, Z: 0.5},  // 3: front-top-left
		{X: -0.5, Y: 0, Z: -0.5}, // 4: back-bottom-left
		{X: 0.5, Y: 0, Z: -0.5},  // 5: back-bottom-right
		{X: 0.5, Y: 1, Z: -0.5},  // 6: back-top-right
		{X: -0.5, Y: 1, Z: -0.5}, // 7: back-top-left
	}
	indices := []uint32{
		// front
		0, 1, 2, 0, 2, 3,
		// back
		5, 4, 7, 5, 7, 6,
		// left
		4, 0, 3, 4, 3, 7,
		// right
		1, 5, 6, 1, 6, 2,
		// top
		3, 2, 6, 3, 6, 7,
		// bottom
		4, 5, 1, 4, 1, 0,
	}
	normals := make([]math3d.Vec3, len(positions))
	for i, p := range positions {
		normals[i] = math3d.Vec3{X: p.X, Y: p.Y - 0.5, Z: p.Z}.Norm()
	}
	m := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
	if withUV {
		m.UVs = []math3d.Vec2{
			{X: 0.10, Y: 0.10},
			{X: 0.40, Y: 0.10},
			{X: 0.40, Y: 0.40},
			{X: 0.10, Y: 0.40},
			{X: 0.55, Y: 0.55},
			{X: 0.85, Y: 0.60},
			{X: 0.90, Y: 0.90},
			{X: 0.60, Y: 0.85},
		}
	}
	return m
}

func makeBuiltSingleMesh(m render3d.Mesh, mat scenemodel.Material, scale math3d.Vec3, pos math3d.Vec3) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh_node")
	n.SetScale(scale)
	n.SetPosition(pos)
	root.AddChild(n)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh_node": n},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "mesh_node",
				Node:   n,
				Parts: []scenemodel.Part{
					{
						MeshID:     1,
						MaterialID: 1,
						Mesh:       m,
						Material:   mat,
					},
				},
			},
		},
	}
}

func findPreflightCheck(t *testing.T, rep PreflightReport, id string) PreflightCheck {
	t.Helper()
	for _, c := range rep.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("preflight check %q not found in report", id)
	return PreflightCheck{}
}

func TestPreflightProfiles(t *testing.T) {
	cases := []struct {
		name     string
		wantTris int
		wantDC   int
		wantTex  int
		wantBone int
	}{
		{"mobile", 15000, 8, 1024, 64},
		{"desktop", 100000, 32, 4096, 128},
		{"vr", 30000, 4, 2048, 64},
		{"web", 30000, 16, 2048, 75},
		{"console", 150000, 48, 4096, 192},
		{"hero", 250000, 64, 4096, 256},
		{"nsgo", 50000, 8, 2048, 64},
		{"", 50000, 8, 2048, 64},
	}
	for _, tc := range cases {
		p, err := ParsePreflightProfile(tc.name)
		if err != nil {
			t.Fatalf("ParsePreflightProfile(%q): %v", tc.name, err)
		}
		b, err := PreflightProfileBudget(p)
		if err != nil {
			t.Fatalf("PreflightProfileBudget(%q): %v", p, err)
		}
		if b.MaxTriangles != tc.wantTris || b.MaxDrawCalls != tc.wantDC || b.MaxTextureSize != tc.wantTex || b.MaxBones != tc.wantBone {
			t.Errorf("profile %q budget = %+v, want tris=%d dc=%d tex=%d bones=%d",
				p, b, tc.wantTris, tc.wantDC, tc.wantTex, tc.wantBone)
		}
	}
	if _, err := ParsePreflightProfile("atari"); err == nil {
		t.Fatal("expected error for unknown profile")
	}
}

func TestPreflightCleanModel(t *testing.T) {
	mat := scenemodel.Material{
		Name:      "Body",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
		Roughness: 0.5,
	}
	b := makeBuiltSingleMesh(makePreflightUnitCubeMesh(true), mat, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.Vec3{})
	rep, err := RunPreflight(b, PreflightProfileMobile)
	if err != nil {
		t.Fatalf("RunPreflight: %v", err)
	}
	if !rep.Passed {
		t.Fatalf("expected clean model to pass, got checks: %+v", rep.Checks)
	}
	if rep.Score != 100 {
		t.Errorf("expected score 100, got %d (checks: %+v)", rep.Score, rep.Checks)
	}
}

func TestPreflightBudgetsExceeded(t *testing.T) {
	// Create a model with 5 parts (> mobile 4 draw calls), oversized 4096x4096 texture (> mobile 2048px),
	// and a skin with 70 bones (> mobile 64 bones).
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("heavy")
	root.AddChild(node)

	bigTex := &scenemodel.Texture{
		Name:  "huge.png",
		Image: image.NewRGBA(image.Rect(0, 0, 4096, 4096)),
	}
	parts := make([]scenemodel.Part, 9)
	for i := range parts {
		parts[i] = scenemodel.Part{
			MeshID:     uint32(i + 1),
			MaterialID: uint32(i + 1),
			Mesh:       makePreflightUnitCubeMesh(true),
			Material: scenemodel.Material{
				Name:             "Mat_" + string(rune('A'+i)),
				BaseColor:        math3d.Vec4{X: float32(i) * 0.2, Y: 0.5, Z: 0.5, W: 1},
				Roughness:        0.5,
				BaseColorTexture: bigTex,
			},
		}
	}
	joints := make([]*scene3d.Node, 70)
	ibms := make([]math3d.Mat4, 70)
	for i := range joints {
		joints[i] = scene3d.NewNode("bone")
		ibms[i] = math3d.Mat4Identity()
	}
	sk := &scenemodel.Skin{Joints: joints, InverseBind: ibms}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"heavy": node},
		Skins:   []*scenemodel.Skin{sk},
		Drawables: []*scenemodel.Drawable{
			{Object: "heavy", Node: node, Parts: parts, Skin: sk},
		},
	}

	mob, err := RunPreflight(b, PreflightProfileMobile)
	if err != nil {
		t.Fatalf("RunPreflight(mobile): %v", err)
	}
	if mob.Passed {
		t.Fatal("expected mobile preflight to fail")
	}
	if c := findPreflightCheck(t, mob, "draw_calls"); c.Status != PreflightFail {
		t.Errorf("draw_calls status = %s, want fail", c.Status)
	}
	if c := findPreflightCheck(t, mob, "texture_size"); c.Status != PreflightFail {
		t.Errorf("texture_size status = %s, want fail", c.Status)
	}
	if c := findPreflightCheck(t, mob, "bone_count"); c.Status != PreflightFail {
		t.Errorf("bone_count status = %s, want fail", c.Status)
	}

	// Same model should pass draw_calls, texture_size, and bone_count on desktop.
	desk, err := RunPreflight(b, PreflightProfileDesktop)
	if err != nil {
		t.Fatalf("RunPreflight(desktop): %v", err)
	}
	if c := findPreflightCheck(t, desk, "draw_calls"); c.Status != PreflightPass {
		t.Errorf("desktop draw_calls status = %s, want pass", c.Status)
	}
	if c := findPreflightCheck(t, desk, "texture_size"); c.Status != PreflightPass {
		t.Errorf("desktop texture_size status = %s, want pass", c.Status)
	}
	if c := findPreflightCheck(t, desk, "bone_count"); c.Status != PreflightPass {
		t.Errorf("desktop bone_count status = %s, want pass", c.Status)
	}
}

func TestPreflightAutoFixPipeline(t *testing.T) {
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("part_a")
	n1.SetScale(math3d.Vec3{X: -2, Y: 2, Z: 2}) // negative determinant + non-unit scale
	root.AddChild(n1)

	n2 := scene3d.NewNode("part_b")
	n2.SetPosition(math3d.Vec3{X: 3, Y: 0, Z: 0})
	root.AddChild(n2)

	dupMat := scenemodel.Material{
		Name:      "Steel_A",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
		Roughness: 0.4,
		Metallic:  0.8,
	}
	dupMat2 := dupMat
	dupMat2.Name = "Steel_B"

	b := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			"part_a": n1,
			"part_b": n2,
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "part_a",
				Node:   n1,
				Parts: []scenemodel.Part{
					{MeshID: 1, MaterialID: 1, Mesh: makePreflightUnitCubeMesh(false), Material: dupMat},
				},
			},
			{
				Object: "part_b",
				Node:   n2,
				Parts: []scenemodel.Part{
					{MeshID: 2, MaterialID: 2, Mesh: makePreflightUnitCubeMesh(false), Material: dupMat2},
				},
			},
		},
	}

	fixRep, err := PreflightFix(b, PreflightProfileNSGo)
	if err != nil {
		t.Fatalf("PreflightFix: %v", err)
	}
	if fixRep.Before.Passed {
		t.Fatal("expected before.Passed to be false")
	}
	if !fixRep.After.Passed {
		t.Fatalf("expected after.Passed to be true, checks: %+v", fixRep.After.Checks)
	}
	if fixRep.After.Score <= fixRep.Before.Score {
		t.Errorf("expected score to improve: before=%d after=%d", fixRep.Before.Score, fixRep.After.Score)
	}

	for _, id := range []string{"unapplied_transforms", "duplicate_materials", "uv0_present"} {
		if c := findPreflightCheck(t, fixRep.After, id); c.Status != PreflightPass {
			t.Errorf("after check %q status = %s (%s), want pass", id, c.Status, c.Message)
		}
		if !slices.Contains(fixRep.FixedChecks, id) {
			t.Errorf("expected %q in FixedChecks, got %v", id, fixRep.FixedChecks)
		}
	}
}

func TestPreflightSkinWeightsCheckAndFix(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("skinned")
	root.AddChild(n)

	j0 := scene3d.NewNode("root_bone")
	j1 := scene3d.NewNode("tip_bone")
	j1.SetPosition(math3d.Vec3{Y: 1})
	j0.AddChild(j1)
	root.AddChild(j0)

	m := makePreflightUnitCubeMesh(true)
	nVerts := len(m.Positions)
	joints := make([][4]uint16, nVerts)
	weights := make([]math3d.Vec4, nVerts)
	for i := range nVerts {
		joints[i] = [4]uint16{0, 1, 0, 0}
		weights[i] = math3d.Vec4{X: 0.6, Y: 0.4}
	}
	// Introduce unnormalized and zero-weight vertices.
	weights[0] = math3d.Vec4{X: 0.3, Y: 0.2} // sums to 0.5
	weights[1] = math3d.Vec4{}               // zero weight

	sk := &scenemodel.Skin{
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()},
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"skinned": n},
		Skins:   []*scenemodel.Skin{sk},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "skinned",
				Node:   n,
				Skin:   sk,
				Parts: []scenemodel.Part{
					{
						MeshID:     1,
						MaterialID: 1,
						Mesh:       m,
						Material:   scenemodel.Material{Name: "SkinMat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
						Skin:       &scenemodel.PartSkin{Joints: joints, Weights: weights},
					},
				},
			},
		},
	}

	fixRep, err := PreflightFix(b, PreflightProfileNSGo)
	if err != nil {
		t.Fatalf("PreflightFix: %v", err)
	}
	if c := findPreflightCheck(t, fixRep.Before, "skin_weights"); c.Status != PreflightFail || !c.Fixable {
		t.Errorf("before skin_weights = %+v, want fail & fixable", c)
	}
	if c := findPreflightCheck(t, fixRep.After, "skin_weights"); c.Status != PreflightPass {
		t.Errorf("after skin_weights = %+v, want pass", c)
	}
	if !slices.Contains(fixRep.FixedChecks, "skin_weights") {
		t.Errorf("expected skin_weights in FixedChecks, got %v", fixRep.FixedChecks)
	}
}

func TestPreflightPivotGroundAndTopology(t *testing.T) {
	// Floating cube at Y=1.5 should trigger pivot_ground warning.
	mat := scenemodel.Material{Name: "Default", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	b := makeBuiltSingleMesh(makePreflightUnitCubeMesh(true), mat, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.Vec3{Y: 1.5})
	rep, err := RunPreflight(b, PreflightProfileNSGo)
	if err != nil {
		t.Fatalf("RunPreflight: %v", err)
	}
	if c := findPreflightCheck(t, rep, "pivot_ground"); c.Status != PreflightWarn {
		t.Errorf("pivot_ground status = %s, want warn", c.Status)
	}

	// Non-manifold mesh: 3 triangles sharing one edge (0, 1).
	nm := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
			{X: 0.5, Y: 0, Z: 1},
			{X: 0.5, Y: 0, Z: -1},
		},
		Indices: []uint32{0, 1, 2, 0, 1, 3, 0, 1, 4},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1}, {X: 0.5, Y: 0.5}, {X: 0.2, Y: 0.8}},
	}
	bnm := makeBuiltSingleMesh(nm, mat, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.Vec3{})
	repNM, err := RunPreflight(bnm, PreflightProfileNSGo)
	if err != nil {
		t.Fatalf("RunPreflight(non-manifold): %v", err)
	}
	if c := findPreflightCheck(t, repNM, "topology_health"); c.Status != PreflightFail {
		t.Errorf("topology_health status = %s, want fail for non-manifold edge", c.Status)
	}
	// The fix names what removes the edge, not kiln optimize, which only orders triangles.
	if fix := findPreflightCheck(t, repNM, "topology_health").Fix; !strings.Contains(fix, "kiln remesh") || strings.Contains(fix, "kiln optimize") {
		t.Errorf("non-manifold fix = %q", fix)
	}

	// Two boxes that touch along an edge are each closed, as the planks of a crate are.
	pair := makePreflightUnitCubeMesh(true)
	n := uint32(len(pair.Positions))
	for _, p := range pair.Positions[:n] {
		pair.Positions = append(pair.Positions, p.Add(math3d.Vec3{X: 1, Y: 1}))
	}
	pair.Normals = append(pair.Normals, pair.Normals...)
	pair.UVs = append(pair.UVs, pair.UVs...)
	for _, i := range pair.Indices {
		pair.Indices = append(pair.Indices, i+n)
	}
	repPair, err := RunPreflight(makeBuiltSingleMesh(pair, mat, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.Vec3{}), PreflightProfileNSGo)
	if err != nil {
		t.Fatalf("RunPreflight(touching boxes): %v", err)
	}
	// A box split at every edge has two vertices per triangle, which no triangle order draws with fewer cache misses.
	if c := findPreflightCheck(t, repPair, "topology_health"); c.Status == PreflightFail || strings.Contains(c.Fix, "kiln optimize") {
		t.Errorf("topology_health of touching boxes = %+v, want no non-manifold edge and no kiln optimize", c)
	}
}

// TestPreflightTiledUVs checks that UVs outside 0..1 are a finding only under a texture that does not repeat.
func TestPreflightTiledUVs(t *testing.T) {
	node := scene3d.NewNode("floor")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 4}, {Y: 4}},
	}
	for _, c := range []struct {
		name    string
		texture *scenemodel.Texture
		want    PreflightStatus
	}{
		{"no texture", nil, PreflightWarn},
		{"clamped", &scenemodel.Texture{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1)), Sampler: render3d.SamplerLinearClamp()}, PreflightWarn},
		{"repeating", &scenemodel.Texture{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1)), Sampler: render3d.SamplerLinearRepeat()}, PreflightPass},
	} {
		b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Parts: []scenemodel.Part{{Mesh: mesh, Material: scenemodel.Material{BaseColorTexture: c.texture}}}}}}
		if got := checkPreflightUV0Bounds(b); got.Status != c.want {
			t.Errorf("%s: %s (%s), want %s", c.name, got.Status, got.Message, c.want)
		}
	}
}
