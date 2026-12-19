package clitests2

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func testBlendShapeCube(half float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 0, Y: 0, Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{X: 0, Y: 0, Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1, Y: 0, Z: 0}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1, Y: 0, Z: 0}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 0, Y: 1, Z: 0}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 0, Y: -1, Z: 0}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		for vi := range 4 {
			pos = append(pos, f.verts[vi])
			nrm = append(nrm, f.n)
			uvs = append(uvs, uvQuad[vi])
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestBlendShapeCLI(t *testing.T) {
	dir := t.TempDir()
	baseMesh := testBlendShapeCube(0.5)

	bulgeMesh := render3d.Mesh{
		Positions: slices.Clone(baseMesh.Positions),
		Normals:   slices.Clone(baseMesh.Normals),
		UVs:       slices.Clone(baseMesh.UVs),
		Indices:   slices.Clone(baseMesh.Indices),
	}
	for i, p := range bulgeMesh.Positions {
		bulgeMesh.Positions[i] = p.Add(p.Norm().Scale(0.2))
	}

	squashMesh := render3d.Mesh{
		Positions: slices.Clone(baseMesh.Positions),
		Normals:   slices.Clone(baseMesh.Normals),
		UVs:       slices.Clone(baseMesh.UVs),
		Indices:   slices.Clone(baseMesh.Indices),
	}
	for i, p := range squashMesh.Positions {
		squashMesh.Positions[i] = math3d.Vec3{X: p.X * 1.2, Y: p.Y * 0.7, Z: p.Z * 1.2}
	}

	basePath := filepath.Join(dir, "base.glb")
	bulgePath := filepath.Join(dir, "bulge.glb")
	squashPath := filepath.Join(dir, "squash.glb")
	clitest3.WriteTestGLB(t, basePath, "cube", baseMesh, nil)
	clitest3.WriteTestGLB(t, bulgePath, "cube", bulgeMesh, nil)
	clitest3.WriteTestGLB(t, squashPath, "cube", squashMesh, nil)

	// 1. Pack via -add repeatable + JSON report + byte determinism.
	packedA := filepath.Join(dir, "packed-a.glb")
	packedB := filepath.Join(dir, "packed-b.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "blendshape", basePath, "-add", "bulge="+bulgePath, "-add", "squash="+squashPath, "-o", packedA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("blendshape pack A: exit %d, stderr=%s", code, stderr)
	}
	var packRes cliassetgraph.BlendshapeResult
	clitest1.DecodeOne(t, stdout, &packRes)
	if !packRes.OK || packRes.Command != "blendshape" || packRes.Mode != "pack" {
		t.Fatalf("unexpected pack result: %+v", packRes)
	}
	if packRes.Meshes != 1 || packRes.TargetsTotal != 2 || packRes.TargetsAdded != 2 || len(packRes.Targets) != 2 {
		t.Fatalf("unexpected pack counts: %+v", packRes)
	}
	if packRes.Targets[0].Name != "bulge" || packRes.Targets[1].Name != "squash" {
		t.Fatalf("unexpected packed target names: %+v", packRes.Targets)
	}

	code, _, stderr = clitest1.RunCapture(t, "blendshape", basePath, "-add", "bulge="+bulgePath, "-add", "squash="+squashPath, "-o", packedB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("blendshape pack B: exit %d, stderr=%s", code, stderr)
	}
	bytesA, err := os.ReadFile(packedA)
	if err != nil {
		t.Fatalf("read packedA: %v", err)
	}
	bytesB, err := os.ReadFile(packedB)
	if err != nil {
		t.Fatalf("read packedB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("packed GLB output not deterministic")
	}

	// 2. Pack via positional variant files.
	packedPos := filepath.Join(dir, "packed-pos.glb")
	code, stdoutPos, stderr := clitest1.RunCapture(t, "blendshape", basePath, bulgePath, squashPath, "-o", packedPos)
	if code != clicore.ExitOK {
		t.Fatalf("blendshape positional pack: exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdoutPos, "bulge") || !strings.Contains(stdoutPos, "squash") {
		t.Fatalf("expected target names in text output, got: %s", stdoutPos)
	}

	// 3. List targets with -list -json.
	code, listOut, stderr := clitest1.RunCapture(t, "blendshape", packedA, "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("blendshape list: exit %d, stderr=%s", code, stderr)
	}
	var listRes cliassetgraph.BlendshapeResult
	clitest1.DecodeOne(t, listOut, &listRes)
	if !listRes.OK || listRes.Mode != "list" || listRes.TargetsTotal != 2 {
		t.Fatalf("unexpected list result: %+v", listRes)
	}
	if math.Abs(listRes.Targets[0].MaxDelta-0.2) > 1e-4 {
		t.Fatalf("list bulge MaxDelta = %v, want ~0.2", listRes.Targets[0].MaxDelta)
	}

	// 4. Bake with -bake "bulge=0.5" and verify gltf.Load has 0 targets.
	bakedPath := filepath.Join(dir, "baked.glb")
	code, bakeOut, stderr := clitest1.RunCapture(t, "blendshape", packedA, "-bake", "bulge=0.5", "-o", bakedPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("blendshape bake: exit %d, stderr=%s", code, stderr)
	}
	var bakeRes cliassetgraph.BlendshapeResult
	clitest1.DecodeOne(t, bakeOut, &bakeRes)
	if !bakeRes.OK || bakeRes.Mode != "bake" || bakeRes.TargetsTotal != 0 {
		t.Fatalf("unexpected bake result: %+v", bakeRes)
	}
	bakedBytes, err := os.ReadFile(bakedPath)
	if err != nil {
		t.Fatalf("read baked GLB: %v", err)
	}
	bakedDoc, err := gltf.Load(bakedBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB: %v", err)
	}
	if len(bakedDoc.Meshes[0].Primitives[0].Targets) != 0 {
		t.Fatalf("expected 0 morph targets after bake, got %d", len(bakedDoc.Meshes[0].Primitives[0].Targets))
	}

	// 5. Usage errors.
	badCases := [][]string{
		{"blendshape"},
		{"blendshape", basePath},
		{"blendshape", basePath, "-list", "-bake", "bulge=0.5"},
		{"blendshape", basePath, "-list", "-add", "bulge=" + bulgePath},
		{"blendshape", basePath, "-list", "-o", packedA},
		{"blendshape", basePath, "-add", "badformat", "-o", packedA},
		{"blendshape", basePath, "-bake", "badformat", "-o", bakedPath},
		{"blendshape", basePath, "-add", "bulge=" + bulgePath, "-add", "bulge=" + squashPath, "-o", packedA},
		{"blendshape", basePath, "-add", "bulge=" + bulgePath, "-o", filepath.Join(dir, "out.obj")},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
