package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestCLIVoxelize_EndToEndAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "corner.glb")
	outPath := filepath.Join(dir, "corner_voxel.glb")

	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 2.0, 0.5, 2.0},
		{0, 0.5, 0, 0.5, 2.0, 2.0},
	})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"voxelize", inPath,
		"-resolution", "12",
		"-solid",
		"-greedy",
		"-palette", "8",
		"-baked-ao",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln voxelize failed (code %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var rep clitexpack.VoxelizeCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("parse json stdout: %v\n%s", err, stdout.String())
	}
	if !rep.OK || rep.Command != "voxelize" || rep.Version != clicore.JsonVersion {
		t.Fatalf("unexpected envelope: %+v", rep.JSONResult)
	}
	if rep.VoxelCount <= 0 {
		t.Fatalf("expected positive voxelCount, got %d", rep.VoxelCount)
	}
	if rep.GridDims != [3]int{12, 12, 12} {
		t.Fatalf("expected gridDims [12 12 12], got %v", rep.GridDims)
	}
	if rep.PaletteSize < 1 || rep.PaletteSize > 8 {
		t.Fatalf("expected paletteSize in [1,8], got %d", rep.PaletteSize)
	}
	if !(rep.OutputTriangles < rep.NaiveTriangles) {
		t.Fatalf("expected outputTriangles (%d) < naiveTriangles (%d)", rep.OutputTriangles, rep.NaiveTriangles)
	}
	if !(rep.TriReductionPercent > 50.0) {
		t.Fatalf("expected >50%% reduction, got %.2f%%", rep.TriReductionPercent)
	}
	if rep.Bounds.Max[0] <= rep.Bounds.Min[0] {
		t.Fatalf("expected valid bounds, got %+v", rep.Bounds)
	}

	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty output GLB at %s (err=%v)", outPath, err)
	}
	sc, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload output GLB: err=%v diags=%v", err, ds)
	}
	if len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable with 1 part, got %d", len(sc.Built.Drawables))
	}
	p := sc.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		t.Fatalf("reloaded GLB missing COLOR_0: %d vs %d verts", len(p.VertexColors), len(p.Mesh.Positions))
	}
}

func TestCLIVoxelize_GreedyVsNonGreedyFlag(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 2, 2, 2}})

	runOne := func(greedy string, name string) clitexpack.VoxelizeCommandResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		out := filepath.Join(dir, name+".glb")
		code := cliassetgraph.Run([]string{"voxelize", inPath, "-resolution", "10", "-greedy=" + greedy, "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("greedy=%s failed (code %d): %s", greedy, code, stderr.String())
		}
		var rep clitexpack.VoxelizeCommandResult
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
			t.Fatalf("parse json: %v", err)
		}
		return rep
	}

	gRep := runOne("true", "greedy")
	nRep := runOne("false", "naive")
	if !(gRep.OutputTriangles < nRep.OutputTriangles) {
		t.Fatalf("expected greedy tris (%d) < non-greedy tris (%d)", gRep.OutputTriangles, nRep.OutputTriangles)
	}
}

func TestCLIVoxelize_TextOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box_vox.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 1, 1, 1}})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"voxelize", inPath, "-resolution", "8", "-o", outPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("text mode failed (code %d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "voxelize ") || !strings.Contains(stdout.String(), "voxels") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"voxelize"},
		{"voxelize", inPath, "-resolution", "1"},
		{"voxelize", inPath, "-palette", "-1"},
		{"voxelize", inPath, "-o", filepath.Join(dir, "bad.obj")},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, nil, &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, got, stderr.String())
		}
	}
}

// writeVoxelizeTwoMaterialGLB writes two unit cubes side by side along X, the first in a red material and the second in a metal one.
func writeVoxelizeTwoMaterialGLB(t *testing.T, path string) {
	t.Helper()
	cube := func(x0 float32) render3d.Mesh {
		p := []math3d.Vec3{{X: x0, Y: 0, Z: 0}, {X: x0 + 1, Y: 0, Z: 0}, {X: x0 + 1, Y: 1, Z: 0}, {X: x0, Y: 1, Z: 0}, {X: x0, Y: 0, Z: 1}, {X: x0 + 1, Y: 0, Z: 1}, {X: x0 + 1, Y: 1, Z: 1}, {X: x0, Y: 1, Z: 1}}
		return render3d.Mesh{Positions: p, Indices: []uint32{0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7, 0, 1, 5, 0, 5, 4, 2, 3, 7, 2, 7, 6, 0, 4, 7, 0, 7, 3, 1, 2, 6, 1, 6, 5}}
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("pair")
	if err := root.AddChild(obj); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pair": obj},
		Drawables: []*scenemodel.Drawable{{Node: obj, Object: "pair", Parts: []scenemodel.Part{
			{Mesh: cube(0), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "red", BaseColor: math3d.Vec4{X: 1, W: 1}, Roughness: 0.5}},
			{Mesh: cube(1), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "steel", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Metallic: 1, Roughness: 0.3}},
		}}},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCLIVoxelize_KeepMaterialsBevelAndVoxelSize covers the block hull kiln meshvoxel wrote before it merged into kiln voxelize: source materials kept per voxel, bevelled block faces and an explicit voxel size.
func TestCLIVoxelize_KeepMaterialsBevelAndVoxelSize(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, cubePath, [][6]float32{{0, 0, 0, 1, 1, 1}})
	pairPath := filepath.Join(dir, "pair.glb")
	writeVoxelizeTwoMaterialGLB(t, pairPath)

	run := func(args ...string) clitexpack.VoxelizeCommandResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(append([]string{"voxelize"}, args...), "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("voxelize %v exited %d: stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc clitexpack.VoxelizeCommandResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	// A solid 4x4x4 block hull keeps only the 96 outer faces of its 64 voxels.
	out := filepath.Join(dir, "cube-blocks.glb")
	doc := run(cubePath, "-keep-materials", "-resolution", "4", "-bevel", "0.05", "-o", out)
	if b := doc.Blocks; b == nil || doc.VoxelizeReport != nil || b.GridX != 4 || b.GridY != 4 || b.GridZ != 4 || math.Abs(b.VoxelSize-0.25) > 1e-9 ||
		b.VoxelsOccupied != 64 || b.FacesEmitted != 96 || b.InternalFacesCulled != 288 || b.TrianglesAfter != 192 || !b.Solid || !b.KeepMaterials || b.Bevel != 0.05 {
		t.Fatalf("unexpected blocks report: %+v", doc.Blocks)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	// A bevelled +X face stops short of the cube's edges by half the bevel of a voxel: 0.5 * 0.05 * 0.25.
	minY := float32(math.Inf(1))
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			for _, v := range p.Positions {
				if v.X == 1 {
					minY = min(minY, v.Y)
				}
			}
		}
	}
	if math.Abs(float64(minY)-0.00625) > 1e-6 {
		t.Errorf("+X face starts at y %v, want 0.00625", minY)
	}

	// Each source material keeps its own blocks, in the .glb and the .vox.
	doc = run(pairPath, "-keep-materials", "-voxel-size", "0.25", "-o", filepath.Join(dir, "pair.glb"))
	if b := doc.Blocks; b == nil || b.GridX != 8 || b.GridY != 4 || b.GridZ != 4 || b.VoxelsOccupied != 128 || b.PrimitivesProcessed != 2 {
		t.Fatalf("unexpected two-material report: %+v", doc.Blocks)
	}
	if raw, err = os.ReadFile(filepath.Join(dir, "pair.glb")); err != nil {
		t.Fatal(err)
	}
	if g, err = gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].BaseColorFactor != (math3d.Vec4{X: 1, W: 1}) || g.Materials[1].MetallicFactor != 1 || g.Materials[1].RoughnessFactor != 0.3 {
		t.Errorf("materials = %+v, want the red and the steel one", g.Materials)
	}
	doc = run(pairPath, "-keep-materials", "-resolution", "8", "-o", filepath.Join(dir, "pair.vox"))
	if doc.Vox == nil || doc.Vox.Voxels != 128 || doc.Vox.Palette != 2 || doc.Vox.Size != [3]int{8, 4, 4} {
		t.Fatalf("unexpected .vox report: %+v", doc.Vox)
	}
	doc = run(pairPath, "-keep-materials", "-resolution", "8", "-material-by", "kind", "-o", filepath.Join(dir, "pair.voxel.yaml"))
	if doc.Blocks == nil || doc.World == nil || doc.World.Voxels != 128 || len(doc.World.Blocks) != 2 {
		t.Fatalf("unexpected world report: blocks %+v world %+v", doc.Blocks, doc.World)
	}

	// -voxel-size sets the cell of the sampled-colour voxels too, overriding -res; a hollow cube keeps 56 of its 64 voxels.
	doc = run(cubePath, "-voxel-size", "0.25", "-solid=false", "-resolution", "16", "-o", filepath.Join(dir, "shell.glb"))
	if r := doc.VoxelizeReport; r == nil || r.GridDims != [3]int{4, 4, 4} || r.VoxelSize != 0.25 || r.VoxelCount != 56 || r.Resolution != 4 {
		t.Fatalf("unexpected -voxel-size report: %+v", doc.VoxelizeReport)
	}

	for _, args := range [][]string{
		{"voxelize", cubePath, "-bevel", "0.05", "-o", filepath.Join(dir, "x.glb")},
		{"voxelize", cubePath, "-keep-materials", "-bevel", "0.25", "-o", filepath.Join(dir, "x.glb")},
		{"voxelize", cubePath, "-keep-materials", "-bevel", "0.05", "-o", filepath.Join(dir, "x.vox")},
		{"voxelize", cubePath, "-keep-materials", "-palette", "8", "-o", filepath.Join(dir, "x.glb")},
		{"voxelize", cubePath, "-keep-materials", "-baked-ao", "-o", filepath.Join(dir, "x.glb")},
		{"voxelize", cubePath, "-keep-materials", "-greedy=false", "-o", filepath.Join(dir, "x.glb")},
		{"voxelize", cubePath, "-voxel-size", "-1", "-o", filepath.Join(dir, "x.glb")},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
