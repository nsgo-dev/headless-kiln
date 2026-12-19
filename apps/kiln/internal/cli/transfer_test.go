package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeTestGLB(t *testing.T, path, name string, m render3d.Mesh, vc []math3d.Vec4) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:         m,
				MeshID:       1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID:   1,
				VertexColors: vc,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull(%s): %v", name, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestTransferCLISurfaceAndBounds(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "source.glb")
	dstPath := filepath.Join(dir, "target.glb")
	outPath := filepath.Join(dir, "transferred.glb")

	srcMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: -1, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			math3d.Vec3{X: -1, Y: -1, Z: 1}.Norm(),
			math3d.Vec3{X: 1, Y: -1, Z: 1}.Norm(),
			math3d.Vec3{X: 1, Y: 1, Z: 1}.Norm(),
			math3d.Vec3{X: -1, Y: 1, Z: 1}.Norm(),
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	srcColors := []math3d.Vec4{
		{X: 1, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 1, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 1, W: 1},
		{X: 1, Y: 1, Z: 0, W: 1},
	}
	writeTestGLB(t, srcPath, "source", srcMesh, srcColors)

	dstMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0.05},
			{X: 1, Y: -1, Z: 0.05},
			{X: 0, Y: 0, Z: 0.05},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 0, Y: 0}},
		Indices: []uint32{0, 1, 2},
	}
	writeTestGLB(t, dstPath, "target", dstMesh, nil)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"transfer", dstPath, "-from", srcPath, "-attrs", "normals,uv,colors", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("transfer exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res transferResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Mode != "surface" || res.MatchedVertices != 3 || res.UnmatchedVertices != 0 {
		t.Fatalf("unexpected transfer result: %+v", res)
	}

	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 && reloaded == nil {
		t.Fatalf("reload output: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	if math.Abs(float64(part.Mesh.UVs[2].X-0.5)) > 1e-3 || math.Abs(float64(part.Mesh.UVs[2].Y-0.5)) > 1e-3 {
		t.Errorf("reloaded center UV = %v, want (0.5, 0.5)", part.Mesh.UVs[2])
	}
	if len(part.VertexColors) != 3 || part.VertexColors[0].Sub(math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}).Len() > 1e-2 {
		t.Errorf("reloaded v0 color = %v, want red", part.VertexColors)
	}

	// Test -from-sphere shorthand.
	outSphere := filepath.Join(dir, "sphere-normals.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"transfer", dstPath, "-from-sphere", "-mix", "0.75", "-o", outSphere, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("transfer -from-sphere exit=%d stderr=%s", code, stderr.String())
	}
	var resSphere transferResult
	if err := json.Unmarshal(stdout.Bytes(), &resSphere); err != nil {
		t.Fatalf("unmarshal sphere json: %v", err)
	}
	if !resSphere.OK || resSphere.Mode != "bounds" || resSphere.MatchedVertices != 3 {
		t.Fatalf("unexpected sphere result: %+v", resSphere)
	}
}

func TestTransferCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"transfer"},
		{"transfer", "a.glb"},
		{"transfer", "a.glb", "-from", "b.glb", "-from-sphere"},
		{"transfer", "a.glb", "-from-bounds", "-attrs", "uv"},
		{"transfer", "a.glb", "-from", "b.glb", "-mix", "2.0"},
		{"transfer", "a.glb", "-from", "b.glb", "-max-dist", "-1"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// writeSkinnedArmGLB writes a two-joint arm (upper at the origin, lower at y=1) skinning an open tube of radius 0.2 along +Y, with one clip bending the forearm.
func writeSkinnedArmGLB(t *testing.T, path string) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	upper := scene3d.NewNode("upper")
	_ = root.AddChild(upper)
	lower := scene3d.NewNode("lower")
	lower.SetPosition(math3d.Vec3{Y: 1})
	_ = upper.AddChild(lower)
	joints := []*scene3d.Node{upper, lower}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "arm", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("arm")
	_ = root.AddChild(meshNode)
	m := testTube(0.2)
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		w := float32(min(max((float64(p.Y)-0.75)/0.5, 0), 1))
		ps.Joints = append(ps.Joints, [4]uint16{0, 1})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	bend := scenemodel.GLBAnimation{Name: "bend", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{
		Node: lower, Path: scenemodel.GLBPathRotation,
		Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/3)},
	}}}
	data, err := sceneexportglb.EncodeGLBFull(b, []scenemodel.GLBAnimation{bend})
	if err != nil {
		t.Fatalf("EncodeGLBFull(arm): %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// testTube is an open tube of the given radius along +Y from 0 to 2, eight segments round with rings every 0.25 m and radial normals.
func testTube(radius float32) render3d.Mesh {
	var m render3d.Mesh
	for r := range 9 {
		for s := range 8 {
			a := 2 * math.Pi * float64(s) / 8
			c, sn := float32(math.Cos(a)), float32(math.Sin(a))
			m.Positions = append(m.Positions, math3d.Vec3{X: radius * c, Y: float32(r) * 0.25, Z: radius * sn})
			m.Normals = append(m.Normals, math3d.Vec3{X: c, Z: sn})
		}
	}
	for r := range 8 {
		for s := range 8 {
			a, b := uint32(r*8+s), uint32(r*8+(s+1)%8)
			m.Indices = append(m.Indices, a, a+8, b, b, a+8, b+8)
		}
	}
	return m
}

func TestTransferCLISkin(t *testing.T) {
	dir := t.TempDir()
	bodyPath := filepath.Join(dir, "body.glb")
	sleevePath := filepath.Join(dir, "sleeve.glb")
	writeSkinnedArmGLB(t, bodyPath)
	writeTestGLB(t, sleevePath, "sleeve", testTube(0.25), nil)

	run := func(out string, extra ...string) transferResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-o", out, "-json"}, extra...)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var res transferResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return res
	}
	outPath := filepath.Join(dir, "sleeve-skinned.glb")
	res := run(outPath, "-smooth", "2")
	if !res.OK || res.Skin == nil || res.Mapping != "nearest-face-interpolated" || res.Clips != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.TotalVertices != 72 || res.MatchedVertices != 72 || res.UnmatchedVertices != 0 || math.Abs(res.MaxDistance-0.05) > 1e-4 || res.Skin.MaxInfluences > 4 || res.Skin.SmoothIterations != 2 {
		t.Fatalf("unexpected report: %+v skin %+v", res.TransferReport, *res.Skin)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 2 || len(doc.Animations) != 1 || doc.Animations[0].Name != "bend" {
		t.Fatalf("output has %d skins, %d animations; want the body's skin and its bend clip", len(doc.Skins), len(doc.Animations))
	}

	// The same run writes the same bytes.
	again := filepath.Join(dir, "again.glb")
	run(again, "-smooth", "2")
	if b, _ := os.ReadFile(again); !bytes.Equal(b, data) {
		t.Fatal("repeated skin transfer wrote different bytes")
	}

	// A cutoff below the sleeve's offset leaves every vertex unmatched.
	res = run(filepath.Join(dir, "cut.glb"), "-max-dist", "0.01", "-mapping", "projected")
	if res.UnmatchedVertices != 72 || res.MatchedVertices != 0 || res.Mapping != "projected" {
		t.Fatalf("cutoff report: %+v", res.TransferReport)
	}
}

func TestTransferCLISkinUsageErrors(t *testing.T) {
	dir := t.TempDir()
	bodyPath := filepath.Join(dir, "body.glb")
	sleevePath := filepath.Join(dir, "sleeve.glb")
	writeSkinnedArmGLB(t, bodyPath)
	writeTestGLB(t, sleevePath, "sleeve", testTube(0.25), nil)
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"transfer", sleevePath, "-from", sleevePath, "-attrs", "skin", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "normals", "-mapping", "nearest", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "normals", "-smooth", "2", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-mapping", "polyinterp", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-smooth", "-1", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-o", filepath.Join(dir, "out.obj")},
		{"transfer", sleevePath, "-from-sphere", "-attrs", "skin"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args[1:], code, ExitUsage, stderr.String())
		}
	}
}
