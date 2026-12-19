package authorcore

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// minfMakeHardEdgedCubeBuilt constructs a unit cube [0,1]^3 with 24 split vertices
// (4 per face, hard face normals, 12 triangles) so each of the 8 geometric corners
// is shared by 3 distinct vertices.
func minfMakeHardEdgedCubeBuilt() *scenemodel.Built {
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 0, Z: 0}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 0, Z: 1}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.v[i])
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "armor",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func minfAssertCornersWelded(t *testing.T, orig, moved []math3d.Vec3) {
	t.Helper()
	groups := make(map[minfPosKey][]int)
	for i, p := range orig {
		k := minfQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		groups[k] = append(groups[k], i)
	}
	for k, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		ref := moved[idxs[0]]
		for _, idx := range idxs[1:] {
			p := moved[idx]
			dx := float64(p.X - ref.X)
			dy := float64(p.Y - ref.Y)
			dz := float64(p.Z - ref.Z)
			if dist := math.Sqrt(dx*dx + dy*dy + dz*dz); dist > 1e-6 {
				t.Fatalf("seam cracked at welded key %+v: vert %d=%+v vs vert %d=%+v (dist=%g)", k, idxs[0], ref, idx, p, dist)
			}
		}
	}
}

func TestMeshInflatePositiveAndNegativeHardEdgedCube(t *testing.T) {
	// Positive inflation.
	bPos := minfMakeHardEdgedCubeBuilt()
	origPos := append([]math3d.Vec3(nil), bPos.Drawables[0].Parts[0].Mesh.Positions...)
	opts := DefaultMeshInflateOptions()
	opts.Amount = 0.1
	opts.EvenOffset = true

	repPos, err := InflateMeshBuilt(bPos, opts)
	if err != nil {
		t.Fatalf("InflateMeshBuilt inflate failed: %v", err)
	}
	if repPos.PrimitivesProcessed != 1 || repPos.VerticesProcessed != 24 || repPos.UniquePositions != 8 || repPos.VerticesLocked != 0 {
		t.Fatalf("unexpected report counts: %+v", repPos)
	}
	for axis := range 3 {
		if math.Abs(repPos.BoundsMin[axis]-(-0.1)) > 1e-5 {
			t.Fatalf("inflate BoundsMin[%d]=%v, want -0.1", axis, repPos.BoundsMin[axis])
		}
		if math.Abs(repPos.BoundsMax[axis]-1.1) > 1e-5 {
			t.Fatalf("inflate BoundsMax[%d]=%v, want 1.1", axis, repPos.BoundsMax[axis])
		}
	}
	minfAssertCornersWelded(t, origPos, bPos.Drawables[0].Parts[0].Mesh.Positions)

	// Negative shrink.
	bNeg := minfMakeHardEdgedCubeBuilt()
	origNeg := append([]math3d.Vec3(nil), bNeg.Drawables[0].Parts[0].Mesh.Positions...)
	opts.Amount = -0.1

	repNeg, err := InflateMeshBuilt(bNeg, opts)
	if err != nil {
		t.Fatalf("InflateMeshBuilt shrink failed: %v", err)
	}
	for axis := range 3 {
		if math.Abs(repNeg.BoundsMin[axis]-0.1) > 1e-5 {
			t.Fatalf("shrink BoundsMin[%d]=%v, want 0.1", axis, repNeg.BoundsMin[axis])
		}
		if math.Abs(repNeg.BoundsMax[axis]-0.9) > 1e-5 {
			t.Fatalf("shrink BoundsMax[%d]=%v, want 0.9", axis, repNeg.BoundsMax[axis])
		}
	}
	minfAssertCornersWelded(t, origNeg, bNeg.Drawables[0].Parts[0].Mesh.Positions)
}

func TestMeshInflateEvenOffsetVsRaw(t *testing.T) {
	bEven := minfMakeHardEdgedCubeBuilt()
	bRaw := minfMakeHardEdgedCubeBuilt()

	optsEven := DefaultMeshInflateOptions()
	optsEven.Amount = 0.1
	optsEven.EvenOffset = true

	optsRaw := optsEven
	optsRaw.EvenOffset = false

	repEven, err := InflateMeshBuilt(bEven, optsEven)
	if err != nil {
		t.Fatalf("even inflate: %v", err)
	}
	repRaw, err := InflateMeshBuilt(bRaw, optsRaw)
	if err != nil {
		t.Fatalf("raw inflate: %v", err)
	}

	wantEvenDisp := 0.1 * math.Sqrt(3)
	wantRawDisp := 0.1
	if math.Abs(repEven.MaxDisplacement-wantEvenDisp) > 1e-5 {
		t.Fatalf("even MaxDisplacement=%v, want %v", repEven.MaxDisplacement, wantEvenDisp)
	}
	if math.Abs(repRaw.MaxDisplacement-wantRawDisp) > 1e-5 {
		t.Fatalf("raw MaxDisplacement=%v, want %v", repRaw.MaxDisplacement, wantRawDisp)
	}

	rawDelta := 0.1 / math.Sqrt(3)
	if math.Abs(repRaw.BoundsMax[0]-(1.0+rawDelta)) > 1e-5 {
		t.Fatalf("raw BoundsMax[0]=%v, want %v", repRaw.BoundsMax[0], 1.0+rawDelta)
	}
	if repEven.BoundsMax[0] <= repRaw.BoundsMax[0] {
		t.Fatalf("expected even offset to expand cube faces farther than raw: even=%v raw=%v", repEven.BoundsMax[0], repRaw.BoundsMax[0])
	}
}

func TestMeshInflateAxesMaskPreservesUnmaskedAxis(t *testing.T) {
	b := minfMakeHardEdgedCubeBuilt()
	opts := DefaultMeshInflateOptions()
	opts.Amount = 0.08
	opts.Axes = "ZX" // case-insensitive canonicalizes to "xz"

	rep, err := InflateMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("axes inflate: %v", err)
	}
	if rep.Axes != "xz" {
		t.Fatalf("expected canonical axes 'xz', got %q", rep.Axes)
	}
	if math.Abs(rep.BoundsMin[1]-0.0) > 1e-6 || math.Abs(rep.BoundsMax[1]-1.0) > 1e-6 {
		t.Fatalf("expected Y bounds [0,1] preserved, got [%v, %v]", rep.BoundsMin[1], rep.BoundsMax[1])
	}
	if math.Abs(rep.BoundsMin[0]-(-0.08)) > 1e-5 || math.Abs(rep.BoundsMax[0]-1.08) > 1e-5 {
		t.Fatalf("expected X bounds [-0.08, 1.08], got [%v, %v]", rep.BoundsMin[0], rep.BoundsMax[0])
	}
	if math.Abs(rep.BoundsMin[2]-(-0.08)) > 1e-5 || math.Abs(rep.BoundsMax[2]-1.08) > 1e-5 {
		t.Fatalf("expected Z bounds [-0.08, 1.08], got [%v, %v]", rep.BoundsMin[2], rep.BoundsMax[2])
	}
}

func TestMeshInflateLockBase(t *testing.T) {
	b := minfMakeHardEdgedCubeBuilt()
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshInflateOptions()
	opts.Amount = 0.1
	opts.LockBase = true

	rep, err := InflateMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("lock-base inflate: %v", err)
	}
	if rep.VerticesLocked != 12 {
		t.Fatalf("expected 12 base vertices locked on 24-vert cube, got %d", rep.VerticesLocked)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-6 {
		t.Fatalf("expected BoundsMin[1]=0, got %v", rep.BoundsMin[1])
	}
	if math.Abs(rep.BoundsMax[1]-1.1) > 1e-5 {
		t.Fatalf("expected top face inflated to 1.1, got %v", rep.BoundsMax[1])
	}

	moved := b.Drawables[0].Parts[0].Mesh.Positions
	for i := range orig {
		if orig[i].Y <= 1e-4 && moved[i] != orig[i] {
			t.Fatalf("base vertex %d moved despite LockBase: %+v -> %+v", i, orig[i], moved[i])
		}
	}
}

func TestMeshInflateClampAndRecomputeNormals(t *testing.T) {
	b := minfMakeHardEdgedCubeBuilt()
	opts := DefaultMeshInflateOptions()
	opts.Amount = 0.2
	opts.EvenOffset = true
	opts.ClampRadius = 0.05
	opts.RecomputeNormals = true

	rep, err := InflateMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("clamp inflate: %v", err)
	}
	if rep.MaxDisplacement > 0.05+1e-5 {
		t.Fatalf("expected MaxDisplacement <= 0.05, got %v", rep.MaxDisplacement)
	}
	normals := b.Drawables[0].Parts[0].Mesh.Normals
	if len(normals) != 24 {
		t.Fatalf("expected 24 recomputed normals, got %d", len(normals))
	}
	for i, n := range normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal %d not unit length: %+v (len=%v)", i, n, l)
		}
	}
}

func TestMeshInflateDeterminismAndGLBRoundTrip(t *testing.T) {
	b1 := minfMakeHardEdgedCubeBuilt()
	b2 := minfMakeHardEdgedCubeBuilt()

	opts := DefaultMeshInflateOptions()
	opts.Amount = 0.045
	opts.EvenOffset = true
	opts.Axes = "xyz"

	rep1, err := InflateMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := InflateMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("non-deterministic reports:\n1: %+v\n2: %+v", rep1, rep2)
	}
	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("non-deterministic vertex %d: %+v vs %+v", i, p1[i], p2[i])
		}
	}

	// GLB round-trip test.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	glbBytes, _, err := sceneexportglb.ExportGLB(minfMakeHardEdgedCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}
	repGLB, err := InflateMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("InflateMeshGLB: %v", err)
	}
	if repGLB.Input != inPath || repGLB.Output != outPath || repGLB.UniquePositions != 8 {
		t.Fatalf("unexpected GLB report: %+v", repGLB)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshInflateInvalidOptions(t *testing.T) {
	if _, err := InflateMeshBuilt(nil, DefaultMeshInflateOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badOpts := []MeshInflateOptions{
		{Amount: math.NaN(), Axes: "xyz"},
		{Amount: math.Inf(1), Axes: "xyz"},
		{Amount: math.Inf(-1), Axes: "xyz"},
		{Amount: 0.02, ClampRadius: -0.01, Axes: "xyz"},
		{Amount: 0.02, ClampRadius: math.NaN(), Axes: "xyz"},
		{Amount: 0.02, ClampRadius: math.Inf(1), Axes: "xyz"},
		{Amount: 0.02, Axes: "xyw"},
	}
	for i, o := range badOpts {
		if _, err := InflateMeshBuilt(minfMakeHardEdgedCubeBuilt(), o); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, o)
		}
	}

	if _, err := ParseMeshInflateAxes(""); err == nil {
		t.Fatal("expected error for empty axes")
	}
	if _, err := InflateMeshGLB("", "/tmp/out.glb", DefaultMeshInflateOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := InflateMeshGLB("/tmp/in.glb", "", DefaultMeshInflateOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
