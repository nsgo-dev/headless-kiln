package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mfltMakeColumnBuilt creates a segmented column spanning x in [-1, 1],
// y in [offset.Y, offset.Y+4], z in [-1, 1] with segs vertical segments.
func mfltMakeColumnBuilt(segs int, offset math3d.Vec3) *scenemodel.Built {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	ring := [4][2]float32{
		{-1, -1},
		{1, -1},
		{1, 1},
		{-1, 1},
	}

	for s := range segs + 1 {
		y := float32(s) / float32(segs) * 4.0
		v := float32(s) / float32(segs)
		for i, xz := range ring {
			positions = append(positions, math3d.Vec3{
				X: xz[0] + offset.X,
				Y: y + offset.Y,
				Z: xz[1] + offset.Z,
			})
			l := float32(math.Sqrt(float64(xz[0]*xz[0] + xz[1]*xz[1])))
			normals = append(normals, math3d.Vec3{X: xz[0] / l, Y: 0, Z: xz[1] / l})
			uvs = append(uvs, math3d.Vec2{X: float32(i) / 4.0, Y: v})
		}
	}

	for s := range segs {
		row0 := uint32(s * 4)
		row1 := uint32((s + 1) * 4)
		for i := range uint32(4) {
			next := (i + 1) % 4
			indices = append(indices,
				row0+i, row0+next, row1+next,
				row0+i, row1+next, row1+i,
			)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("column")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"column": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "column",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.7,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshFlattenSideMin(t *testing.T) {
	// Column spans y in [0, 4] with rings at y = 0, 0.5, 1.0, ..., 4.0 (8 segments, 36 verts).
	b := mfltMakeColumnBuilt(8, math3d.Vec3{})
	opts := DefaultMeshFlattenOptions()
	opts.Axis = "y"
	opts.Side = "min"
	opts.UseFraction = true
	opts.Fraction = 0.25 // plane at y = 1.0
	opts.Strength = 1.0

	rep, err := FlattenMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlattenMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 36 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if math.Abs(rep.PlaneCoord-1.0) > 1e-6 {
		t.Fatalf("planeCoord = %v, want 1.0", rep.PlaneCoord)
	}
	// Rings at y=0 and y=0.5 (8 vertices) are strictly below 1.0 and must move to 1.0.
	if rep.VerticesFlattened != 8 {
		t.Fatalf("verticesFlattened = %d, want 8", rep.VerticesFlattened)
	}
	if math.Abs(rep.BoundsMin[1]-1.0) > 1e-6 || math.Abs(rep.BoundsMax[1]-4.0) > 1e-6 {
		t.Fatalf("unexpected Y bounds: [%v, %v], want [1, 4]", rep.BoundsMin[1], rep.BoundsMax[1])
	}
	if math.Abs(rep.MaxDisplacement-1.0) > 1e-6 {
		t.Fatalf("maxDisplacement = %v, want 1.0", rep.MaxDisplacement)
	}

	pos := b.Drawables[0].Parts[0].Mesh.Positions
	// Bottom 3 rings (y = 0, 0.5, 1.0) must all sit at y = 1.0.
	for i := range 12 {
		if math.Abs(float64(pos[i].Y)-1.0) > 1e-6 {
			t.Fatalf("vertex %d Y = %v, want 1.0", i, pos[i].Y)
		}
	}
	// Top rings (y = 1.5 .. 4.0) must be untouched.
	for s := 3; s <= 8; s++ {
		wantY := float64(s) * 0.5
		for c := range 4 {
			idx := s*4 + c
			if math.Abs(float64(pos[idx].Y)-wantY) > 1e-6 {
				t.Fatalf("untouched vertex %d Y = %v, want %v", idx, pos[idx].Y, wantY)
			}
		}
	}
}

func TestMeshFlattenSideMax(t *testing.T) {
	b := mfltMakeColumnBuilt(8, math3d.Vec3{})
	opts := DefaultMeshFlattenOptions()
	opts.Axis = "y"
	opts.Side = "max"
	opts.UseFraction = false
	opts.Plane = 3.0
	opts.Strength = 1.0

	rep, err := FlattenMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlattenMeshBuilt: %v", err)
	}
	if math.Abs(rep.PlaneCoord-3.0) > 1e-6 {
		t.Fatalf("planeCoord = %v, want 3.0", rep.PlaneCoord)
	}
	// Rings at y=3.5 and y=4.0 (8 vertices) are above 3.0 and clamp down to 3.0.
	if rep.VerticesFlattened != 8 {
		t.Fatalf("verticesFlattened = %d, want 8", rep.VerticesFlattened)
	}
	if math.Abs(rep.BoundsMin[1]-0.0) > 1e-6 || math.Abs(rep.BoundsMax[1]-3.0) > 1e-6 {
		t.Fatalf("unexpected Y bounds: [%v, %v], want [0, 3]", rep.BoundsMin[1], rep.BoundsMax[1])
	}

	pos := b.Drawables[0].Parts[0].Mesh.Positions
	// Bottom ring (y = 0) untouched.
	for i := range 4 {
		if math.Abs(float64(pos[i].Y)-0.0) > 1e-6 {
			t.Fatalf("bottom vertex %d Y = %v, want 0.0", i, pos[i].Y)
		}
	}
	// Top 3 rings (y = 3.0, 3.5, 4.0) all at y = 3.0.
	for s := 6; s <= 8; s++ {
		for c := range 4 {
			idx := s*4 + c
			if math.Abs(float64(pos[idx].Y)-3.0) > 1e-6 {
				t.Fatalf("top vertex %d Y = %v, want 3.0", idx, pos[idx].Y)
			}
		}
	}
}

func TestMeshFlattenSideBothCoplanar(t *testing.T) {
	b := mfltMakeColumnBuilt(4, math3d.Vec3{})
	opts := DefaultMeshFlattenOptions()
	opts.Axis = "Z" // verify case-insensitive axis
	opts.Side = "BOTH"
	opts.UseFraction = false
	opts.Plane = 0.25
	opts.Strength = 1.0

	rep, err := FlattenMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlattenMeshBuilt: %v", err)
	}
	if rep.Axis != "z" || rep.Side != "both" {
		t.Fatalf("unexpected axis/side: %s / %s", rep.Axis, rep.Side)
	}
	if math.Abs(rep.BoundsMin[2]-0.25) > 1e-6 || math.Abs(rep.BoundsMax[2]-0.25) > 1e-6 {
		t.Fatalf("expected all vertices coplanar at z=0.25, got bounds [%v, %v]", rep.BoundsMin[2], rep.BoundsMax[2])
	}
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Z)-0.25) > 1e-6 {
			t.Fatalf("vertex %d Z = %v, want 0.25", i, p.Z)
		}
	}
}

func TestMeshFlattenGround(t *testing.T) {
	// Floating rock spanning y in [2.0, 6.0].
	b := mfltMakeColumnBuilt(8, math3d.Vec3{Y: 2.0})
	opts := DefaultMeshFlattenOptions()
	opts.Axis = "y"
	opts.Side = "min"
	opts.UseFraction = true
	opts.Fraction = 0.25 // plane at y = 3.0
	opts.Strength = 1.0
	opts.Ground = true

	rep, err := FlattenMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlattenMeshBuilt: %v", err)
	}
	if !rep.Ground {
		t.Fatalf("expected Ground=true in report")
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-6 {
		t.Fatalf("expected grounded minY == 0, got %v", rep.BoundsMin[1])
	}
	if math.Abs(rep.BoundsMax[1]-3.0) > 1e-6 {
		t.Fatalf("expected grounded maxY == 3.0, got %v", rep.BoundsMax[1])
	}
	// Bottom 3 rings must sit at exact y == 0.
	pos := b.Drawables[0].Parts[0].Mesh.Positions
	for i := range 12 {
		if pos[i].Y != 0 {
			t.Fatalf("grounded base vertex %d Y = %v, want exact 0", i, pos[i].Y)
		}
	}
}

func TestMeshFlattenFalloff(t *testing.T) {
	// Column spanning y in [0, 4] with 16 segments (ring spacing = 0.25).
	b := mfltMakeColumnBuilt(16, math3d.Vec3{})
	opts := DefaultMeshFlattenOptions()
	opts.Axis = "y"
	opts.Side = "min"
	opts.UseFraction = false
	opts.Plane = 1.0
	opts.Strength = 1.0
	opts.Falloff = 1.0 // transition zone y in (1.0, 2.0)

	rep, err := FlattenMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlattenMeshBuilt: %v", err)
	}
	pos := b.Drawables[0].Parts[0].Mesh.Positions

	// Ring s=4 (orig y=1.0) at plane, ring s=6 (orig y=1.5) inside falloff, ring s=8 (orig y=2.0) at end of falloff.
	yAtPlane := float64(pos[4*4].Y)
	yMidFalloff := float64(pos[6*4].Y)
	yEndFalloff := float64(pos[8*4].Y)
	yAbove := float64(pos[12*4].Y)

	if math.Abs(yAtPlane-1.0) > 1e-6 {
		t.Fatalf("y at plane = %v, want 1.0", yAtPlane)
	}
	// At u = 0.5, smoothstep = 0.5, weight = 0.5, so y = 1.5 + 0.5*(1.0 - 1.5) = 1.25.
	if math.Abs(yMidFalloff-1.25) > 1e-5 {
		t.Fatalf("y at mid falloff = %v, want 1.25", yMidFalloff)
	}
	if math.Abs(yEndFalloff-2.0) > 1e-6 {
		t.Fatalf("y at end of falloff = %v, want 2.0", yEndFalloff)
	}
	if math.Abs(yAbove-3.0) > 1e-6 {
		t.Fatalf("y above falloff = %v, want 3.0", yAbove)
	}

	// Verify monotonic non-decreasing Y across all rings (no fold-over).
	prevY := float64(pos[0].Y)
	for s := 1; s <= 16; s++ {
		curY := float64(pos[s*4].Y)
		if curY < prevY-1e-6 {
			t.Fatalf("non-monotonic Y at ring %d: %v < %v", s, curY, prevY)
		}
		prevY = curY
	}
	if rep.VerticesFlattened <= 16 {
		t.Fatalf("expected falloff vertices to be counted as flattened, got %d", rep.VerticesFlattened)
	}
}

func TestMeshFlattenGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := mfltMakeColumnBuilt(8, math3d.Vec3{Y: 1.0})
	inBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshFlattenOptions()
	opts.Axis = "y"
	opts.Side = "min"
	opts.Fraction = 0.2
	opts.Falloff = 0.5
	opts.Ground = true

	rep1, err := FlattenMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("FlattenMeshGLB run 1: %v", err)
	}
	rep2, err := FlattenMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("FlattenMeshGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
	if rep1.VerticesFlattened != rep2.VerticesFlattened || rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}
	if math.Abs(rep1.BoundsMin[1]) > 1e-6 {
		t.Fatalf("expected grounded BoundsMin[1] == 0, got %v", rep1.BoundsMin[1])
	}

	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshFlattenInvalidOptions(t *testing.T) {
	b := mfltMakeColumnBuilt(4, math3d.Vec3{})

	if _, err := FlattenMeshBuilt(nil, DefaultMeshFlattenOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	bad := []MeshFlattenOptions{
		{Axis: "w", Side: "min", UseFraction: true, Fraction: 0.15, Strength: 1},
		{Axis: "y", Side: "middle", UseFraction: true, Fraction: 0.15, Strength: 1},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: -0.1, Strength: 1},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: 1.5, Strength: 1},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: math.NaN(), Strength: 1},
		{Axis: "y", Side: "min", UseFraction: false, Plane: math.Inf(1), Strength: 1},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: 0.2, Strength: -0.1},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: 0.2, Strength: 1.2},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: 0.2, Strength: 1, Falloff: -0.5},
		{Axis: "y", Side: "min", UseFraction: true, Fraction: 0.2, Strength: 1, Falloff: math.NaN()},
	}
	for i, opts := range bad {
		if _, err := FlattenMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := FlattenMeshGLB("", "out.glb", DefaultMeshFlattenOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := FlattenMeshGLB("in.glb", "", DefaultMeshFlattenOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
