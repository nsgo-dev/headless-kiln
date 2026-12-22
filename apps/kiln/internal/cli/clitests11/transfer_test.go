package clitests11

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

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
	clitest3.WriteTestGLB(t, srcPath, "source", srcMesh, srcColors)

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
	clitest3.WriteTestGLB(t, dstPath, "target", dstMesh, nil)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"transfer", dstPath, "-from", srcPath, "-attrs", "normals,uv,colors", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("transfer exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res cliuv.TransferResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Mode != "surface" || res.MatchedVertices != 3 || res.UnmatchedVertices != 0 {
		t.Fatalf("unexpected transfer result: %+v", res)
	}

	reloaded, ds, err := climesh.LoadMeshInput(outPath)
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
	code = cliassetgraph.Run([]string{"transfer", dstPath, "-from-sphere", "-mix", "0.75", "-o", outSphere, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("transfer -from-sphere exit=%d stderr=%s", code, stderr.String())
	}
	var resSphere cliuv.TransferResult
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
		{"transfer", "a.glb", "-from-radial", "-from-hemisphere"},
		{"transfer", "a.glb", "-from", "b.glb", "-from-radial"},
		{"transfer", "a.glb", "-from-radial", "-attrs", "uv"},
		{"transfer", "a.glb", "-from", "b.glb", "-center", "0,0,0"},
		{"transfer", "a.glb", "-from-radial", "-up-bias", "0.5"},
		{"transfer", "a.glb", "-from-radial", "-center", "1,2"},
		{"transfer", "a.glb", "-from-sphere", "-mapping", "nearest"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

func TestTransferCLISkin(t *testing.T) {
	dir := t.TempDir()
	bodyPath := filepath.Join(dir, "body.glb")
	sleevePath := filepath.Join(dir, "sleeve.glb")
	clitest4.WriteSkinnedArmGLB(t, bodyPath)
	clitest3.WriteTestGLB(t, sleevePath, "sleeve", clitest3.InternalTestTube(0.25), nil)

	run := func(out string, extra ...string) cliuv.TransferResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-o", out, "-json"}, extra...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var res cliuv.TransferResult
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
	clitest4.WriteSkinnedArmGLB(t, bodyPath)
	clitest3.WriteTestGLB(t, sleevePath, "sleeve", clitest3.InternalTestTube(0.25), nil)
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"transfer", sleevePath, "-from", sleevePath, "-attrs", "skin", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "normals", "-mapping", "projected", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "normals,uv", "-mapping", "nearest", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "normals", "-smooth", "2", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-mapping", "polyinterp", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-smooth", "-1", "-o", out},
		{"transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-o", filepath.Join(dir, "out.obj")},
		{"transfer", sleevePath, "-from-sphere", "-attrs", "skin"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args[1:], code, clicore.ExitUsage, stderr.String())
		}
	}
}

// The radial, hemisphere and nearest-vertex normal transfers of the former kiln normalxfer.
func TestTransferCLIRadialHemisphereAndNearestVertex(t *testing.T) {
	dir := t.TempDir()
	spherePath := filepath.Join(dir, "sphere.glb")
	boxPath := filepath.Join(dir, "box.glb")
	clitest3.WriteTestGLB(t, spherePath, "sphere", clitest3.MakeShrinkwrapSphere(1.2, 20, 28), nil)
	clitest3.WriteTestGLB(t, boxPath, "box", clitest2.MakeMeshDiffBoxMesh([3]float32{-0.8, -0.8, -0.8}, [3]float32{0.8, 0.8, 0.8}), nil)

	// -from-radial points every normal away from the bounding-box centre.
	outRadial := filepath.Join(dir, "radial.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "transfer", boxPath, "-from-radial", "-o", outRadial, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("transfer -from-radial: exit %d, stderr=%s", code, stderr)
	}
	var res cliuv.TransferResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "radial" || res.TotalVertices == 0 || res.MatchedVertices != res.TotalVertices {
		t.Fatalf("unexpected radial result: %+v", res)
	}
	reloaded, _, err := climesh.LoadMeshInput(outRadial)
	if err != nil || reloaded == nil {
		t.Fatalf("reload radial glb: %v", err)
	}
	mesh := reloaded.Built.Drawables[0].Parts[0].Mesh
	for i, pos := range mesh.Positions {
		pl := math.Sqrt(float64(pos.X)*float64(pos.X) + float64(pos.Y)*float64(pos.Y) + float64(pos.Z)*float64(pos.Z))
		nm := mesh.Normals[i]
		if dot := (float64(pos.X)*float64(nm.X) + float64(pos.Y)*float64(nm.Y) + float64(pos.Z)*float64(nm.Z)) / pl; dot <= 0.999 {
			t.Fatalf("radial vertex %d: dot = %.6f, want > 0.999", i, dot)
		}
	}

	// -from-hemisphere tilts every normal up from the bottom centre.
	outHemi := filepath.Join(dir, "hemi.glb")
	if code, _, stderr := clitest1.RunCapture(t, "transfer", boxPath, "-from-hemisphere", "-up-bias", "0.5", "-o", outHemi); code != clicore.ExitOK {
		t.Fatalf("transfer -from-hemisphere: exit %d, stderr=%s", code, stderr)
	}
	reloaded, _, err = climesh.LoadMeshInput(outHemi)
	if err != nil || reloaded == nil {
		t.Fatalf("reload hemisphere glb: %v", err)
	}
	for i, nm := range reloaded.Built.Drawables[0].Parts[0].Mesh.Normals {
		if nm.Y <= 0 {
			t.Fatalf("hemisphere vertex %d: Y = %.6f, want > 0", i, nm.Y)
		}
	}

	// -mapping nearest copies the nearest source vertex's normal, deterministically.
	outA, outB := filepath.Join(dir, "nearest-a.glb"), filepath.Join(dir, "nearest-b.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "transfer", boxPath, "-from", spherePath, "-mapping", "nearest", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("transfer -mapping nearest: exit %d, stderr=%s", code, stderr)
	}
	res = cliuv.TransferResult{}
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "surface" || res.Mapping != "nearest" || res.MatchedVertices != res.TotalVertices {
		t.Fatalf("unexpected nearest-vertex result: %+v", res)
	}
	if code, _, stderr := clitest1.RunCapture(t, "transfer", boxPath, "-from", spherePath, "-mapping", "nearest", "-o", outB); code != clicore.ExitOK {
		t.Fatalf("transfer -mapping nearest B: exit %d, stderr=%s", code, stderr)
	}
	a, errA := os.ReadFile(outA)
	b, errB := os.ReadFile(outB)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		t.Fatalf("nearest-vertex output is not deterministic (%v, %v)", errA, errB)
	}
}
