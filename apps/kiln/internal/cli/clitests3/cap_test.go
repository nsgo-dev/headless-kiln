package clitests3

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeCLIOpenCube() render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{n: math3d.Vec3{Y: -1}, verts: [4]math3d.Vec3{v3(0, 0, 0), v3(1, 0, 0), v3(1, 0, 1), v3(0, 0, 1)}},
		{n: math3d.Vec3{Z: 1}, verts: [4]math3d.Vec3{v3(0, 0, 1), v3(1, 0, 1), v3(1, 1, 1), v3(0, 1, 1)}},
		{n: math3d.Vec3{Z: -1}, verts: [4]math3d.Vec3{v3(1, 0, 0), v3(0, 0, 0), v3(0, 1, 0), v3(1, 1, 0)}},
		{n: math3d.Vec3{X: 1}, verts: [4]math3d.Vec3{v3(1, 0, 1), v3(1, 0, 0), v3(1, 1, 0), v3(1, 1, 1)}},
		{n: math3d.Vec3{X: -1}, verts: [4]math3d.Vec3{v3(0, 0, 0), v3(0, 0, 1), v3(0, 1, 1), v3(0, 1, 0)}},
	}
	var m render3d.Mesh
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.verts[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvQuad[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestCapCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "open_cube.glb")
	outEar := filepath.Join(dir, "capped_ear.glb")
	outEar2 := filepath.Join(dir, "capped_ear_2.glb")
	outFan := filepath.Join(dir, "capped_fan.glb")
	outSkip := filepath.Join(dir, "capped_skip.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "open_cube", makeCLIOpenCube(), math3d.TransformIdentity())

	// 1. Default earclip mode with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"cap", inPath, "-o", outEar, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cap (earclip) exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.CapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "cap" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Mode != "earclip" || doc.HolesFound != 1 || doc.HolesFilled != 1 || doc.HolesSkipped != 0 {
		t.Fatalf("unexpected earclip report: %+v", doc.HoleFillReport)
	}
	if doc.TrianglesAdded != 2 || doc.VerticesAdded != 4 || doc.BoundaryEdgesBefore != 4 || doc.BoundaryEdgesAfter != 0 {
		t.Fatalf("unexpected earclip counts: %+v", doc.HoleFillReport)
	}

	// Reload output GLB to verify round-trip fidelity.
	reloaded, ds, err := climesh.LoadMeshInput(outEar)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload capped GLB failed: err=%v ds=%v", err, ds)
	}

	// 2. Text mode + byte determinism.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"cap", inPath, "-o", outEar2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "holes 1/1 filled") {
		t.Fatalf("expected text summary with 'holes 1/1 filled', got:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(outEar)
	if err != nil {
		t.Fatalf("read outEar: %v", err)
	}
	b2, err := os.ReadFile(outEar2)
	if err != nil {
		t.Fatalf("read outEar2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("cap GLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// 3. Fan mode with -recalc-tangents.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"cap", inPath, "-mode", "fan", "-recalc-tangents", "-o", outFan, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cap (fan) exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var fanDoc clirestored.CapResult
	if err := json.Unmarshal(stdout.Bytes(), &fanDoc); err != nil {
		t.Fatalf("unmarshal fan json: %v\n%s", err, stdout.String())
	}
	if !fanDoc.OK || fanDoc.Mode != "fan" || fanDoc.HolesFilled != 1 || fanDoc.TrianglesAdded != 4 || fanDoc.VerticesAdded != 5 || fanDoc.BoundaryEdgesAfter != 0 {
		t.Fatalf("unexpected fan report: %+v", fanDoc.HoleFillReport)
	}

	// 4. -max-edges 3 skips the 4-edge hole.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"cap", inPath, "-max-edges", "3", "-o", outSkip, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cap (-max-edges 3) exit=%d stderr=%s", code, stderr.String())
	}
	var skipDoc clirestored.CapResult
	if err := json.Unmarshal(stdout.Bytes(), &skipDoc); err != nil {
		t.Fatalf("unmarshal skip json: %v", err)
	}
	if skipDoc.HolesFound != 1 || skipDoc.HolesFilled != 0 || skipDoc.HolesSkipped != 1 || skipDoc.BoundaryEdgesAfter != 4 {
		t.Fatalf("unexpected skip report: %+v", skipDoc.HoleFillReport)
	}

	// 4b. -flip (from the former kiln meshcap) winds the cap into the cube.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"cap", inPath, "-flip", "-o", filepath.Join(dir, "capped_flip.glb"), "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cap -flip exit=%d stderr=%s", code, stderr.String())
	}
	var flipDoc clirestored.CapResult
	if err := json.Unmarshal(stdout.Bytes(), &flipDoc); err != nil {
		t.Fatalf("unmarshal flip json: %v", err)
	}
	if !flipDoc.Flip || flipDoc.HolesFilled != 1 || flipDoc.TrianglesAdded != 2 {
		t.Fatalf("unexpected flip report: %+v", flipDoc.HoleFillReport)
	}

	// 5. Invalid mode & negative max-edges return ExitUsage.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"cap", inPath, "-mode", "grid", "-o", outEar, "-json"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("invalid mode exit=%d, want ExitUsage", code)
	}
	var errDoc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil || errDoc.OK || errDoc.Command != "cap" {
		t.Fatalf("expected JSON error envelope for invalid mode, got %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"cap", inPath, "-max-edges", "-1", "-o", outEar}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("negative max-edges exit=%d, want ExitUsage", code)
	}
}

// TestCapModelOfSeveralMaterials holds that cap finds no hole where kiln check -require-whole-watertight finds none: the border between two materials is not open.
func TestCapModelOfSeveralMaterials(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "capped.glb")
	run := func(args ...string) []byte {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s%s", args, code, stdout.String(), stderr.String())
		}
		return stdout.Bytes()
	}
	// A sphere cut in two materials along its equator, each half open where the other goes on.
	ball := clitest2.MakeCLILODSphereMesh(16, 24, 1)
	half := len(ball.Indices) / 6 * 3
	lower := ball
	lower.Indices, ball.Indices = ball.Indices[half:], ball.Indices[:half]
	root, node := scene3d.NewNode("root"), scene3d.NewNode("ball")
	root.AddChild(node)
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"ball": node}, Drawables: []*scenemodel.Drawable{{Object: "ball", Node: node, Parts: []scenemodel.Part{
		{Mesh: ball, Material: scenemodel.Material{Name: "red", BaseColor: math3d.Vec4{X: 1, W: 1}}},
		{Mesh: lower, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "blue", BaseColor: math3d.Vec4{Z: 1, W: 1}}},
	}}}}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	run("check", "-require-whole-watertight", in)
	var doc clirestored.CapResult
	if err := json.Unmarshal(run("cap", "-o", out, "-json", in), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.HolesFound != 0 || doc.TrianglesAdded != 0 || doc.BoundaryEdgesBefore != 0 {
		t.Errorf("report %+v, want no hole", doc.HoleFillReport)
	}
	run("check", "-require-whole-watertight", out)
}
