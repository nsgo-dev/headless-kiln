package authornormal

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeArrayTestBox builds a 1x1x1 unit cube centered at origin [-0.5, 0.5]^3 with
// 24 split-normal vertices (4 per face), UVs, tangents and linear vertex colors.
func makeArrayTestBox(matName string, matID uint32) *scenemodel.Built {
	type faceSpec struct {
		n math3d.Vec3
		t math3d.Vec4
		v [4]math3d.Vec3
	}
	faces := []faceSpec{
		{ // +X
			n: math3d.Vec3{X: 1},
			t: math3d.Vec4{Z: -1, W: 1},
			v: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
			},
		},
		{ // -X
			n: math3d.Vec3{X: -1},
			t: math3d.Vec4{Z: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
		},
		{ // +Y
			n: math3d.Vec3{Y: 1},
			t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
		},
		{ // -Y
			n: math3d.Vec3{Y: -1},
			t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
			},
		},
		{ // +Z
			n: math3d.Vec3{Z: 1},
			t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
			},
		},
		{ // -Z
			n: math3d.Vec3{Z: -1},
			t: math3d.Vec4{X: -1, W: 1},
			v: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
			},
		},
	}

	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var tangents []math3d.Vec4
	var vcols []math3d.Vec4
	var idx []uint32

	quadUV := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(pos))
		for k := range 4 {
			pos = append(pos, f.v[k])
			nrm = append(nrm, f.n)
			uvs = append(uvs, quadUV[k])
			tangents = append(tangents, f.t)
			vcols = append(vcols, math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1})
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}

	node := scene3d.NewNode("box")
	mesh := render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uvs,
		Tangents:     tangents,
		LinearColors: vcols,
		Indices:      idx,
	}
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"box": node}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "box",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh:         mesh,
						VertexColors: vcols,
						Material:     scenemodel.Material{Name: matName},
						MaterialID:   matID,
					},
				},
			},
		},
	}
}

// makeArrayTestQuad builds a 1x1 open quad in the XY plane [0,1]x[0,1] at Z=0.
func makeArrayTestQuad() *scenemodel.Built {
	node := scene3d.NewNode("quad")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"quad": node}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "quad",
				Node:   node,
				Parts:  []scenemodel.Part{{Mesh: mesh}},
			},
		},
	}
}

func TestBuildMeshArrayLinearRelativeAndSteps(t *testing.T) {
	src := makeArrayTestBox("brick", 0)
	built, rep, err := BuildMeshArray(src, MeshArrayOptions{
		Mode:        ArrayModeLinear,
		Count:       3,
		Relative:    [3]float64{1, 0, 0},
		HasRelative: true,
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(linear): %v", err)
	}
	if rep.Copies != 3 || rep.Vertices != 72 || rep.Triangles != 36 {
		t.Fatalf("unexpected linear counts: %+v", rep)
	}
	if rep.Bounds == nil {
		t.Fatalf("expected non-nil bounds")
	}
	if math.Abs(rep.Bounds.Size[0]-3.0) > 1e-4 || math.Abs(rep.Bounds.Size[1]-1.0) > 1e-4 || math.Abs(rep.Bounds.Size[2]-1.0) > 1e-4 {
		t.Fatalf("expected width tripled to 3x1x1, got size=%v", rep.Bounds.Size)
	}
	part := built.Drawables[0].Parts[0]
	if part.Material.Name != "brick" {
		t.Fatalf("material name = %q, want brick", part.Material.Name)
	}
	if len(part.Mesh.Tangents) != 72 || len(part.VertexColors) != 72 || len(part.Mesh.UVs) != 72 {
		t.Fatalf("attributes not preserved: tangents=%d vcols=%d uvs=%d", len(part.Mesh.Tangents), len(part.VertexColors), len(part.Mesh.UVs))
	}

	// Incremental rotation (90 deg around Y) + scale-step (0.5 uniform) on a quad whose normal is +Z.
	qSrc := makeArrayTestQuad()
	rotBuilt, rotRep, err := BuildMeshArray(qSrc, MeshArrayOptions{
		Mode:         ArrayModeLinear,
		Count:        2,
		Offset:       [3]float64{2, 0, 0},
		HasOffset:    true,
		RotStep:      [3]float64{0, 90, 0},
		ScaleStep:    [3]float64{0.5, 0.5, 0.5},
		HasScaleStep: true,
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(linear rot/scale): %v", err)
	}
	if rotRep.Copies != 2 {
		t.Fatalf("copies = %d, want 2", rotRep.Copies)
	}
	normals := rotBuilt.Drawables[0].Parts[0].Mesh.Normals
	// Copy 0 normal stays +Z; copy 1 rotated +90 deg around +Y maps +Z to +X.
	n0 := normals[0]
	n1 := normals[4]
	if math.Abs(float64(n0.Z)-1) > 1e-4 {
		t.Errorf("copy 0 normal = %v, want (0,0,1)", n0)
	}
	if math.Abs(float64(n1.X)-1) > 1e-4 || math.Abs(float64(n1.Z)) > 1e-4 {
		t.Errorf("copy 1 rotated normal = %v, want (1,0,0)", n1)
	}
}

func TestBuildMeshArrayRadialSymmetry(t *testing.T) {
	src := makeArrayTestBox("pillar", 0)
	built, rep, err := BuildMeshArray(src, MeshArrayOptions{
		Mode:          ArrayModeRadial,
		Count:         6,
		Axis:          ArrayAxisY,
		Radius:        4.0,
		SweepDeg:      360,
		HasSweep:      true,
		SeparateNodes: true,
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(radial): %v", err)
	}
	if rep.Copies != 6 || rep.Nodes != 6 || !rep.SeparateNodes {
		t.Fatalf("unexpected radial report: %+v", rep)
	}
	var sumX, sumZ float64
	for i, d := range built.Drawables {
		p := d.Node.Local.Pos
		r := math.Hypot(float64(p.X), float64(p.Z))
		if math.Abs(r-4.0) > 1e-4 {
			t.Errorf("copy %d radius = %.5f, want 4.0", i, r)
		}
		if math.Abs(float64(p.Y)) > 1e-5 {
			t.Errorf("copy %d y = %.5f, want 0", i, p.Y)
		}
		sumX += float64(p.X)
		sumZ += float64(p.Z)
	}
	// 6-fold 360° circle symmetry sums to origin (0, 0).
	if math.Abs(sumX) > 1e-4 || math.Abs(sumZ) > 1e-4 {
		t.Errorf("radial circle centroid not symmetric: sum=(%.5f, %.5f)", sumX, sumZ)
	}
	if rep.Bounds == nil || math.Abs(rep.Bounds.Center[0]) > 1e-3 || math.Abs(rep.Bounds.Center[2]) > 1e-3 {
		t.Errorf("expected radial bounds centered at origin, got %+v", rep.Bounds)
	}
}

func TestBuildMeshArrayGridAndJitterDeterminism(t *testing.T) {
	src := makeArrayTestBox("tile", 0)
	opts := MeshArrayOptions{
		Mode:          ArrayModeGrid,
		Grid:          [3]int{2, 1, 3},
		Relative:      [3]float64{1, 1, 1},
		HasRelative:   true,
		Jitter:        0.15,
		Seed:          42,
		SeparateNodes: true,
	}
	b1, r1, err := BuildMeshArray(src, opts)
	if err != nil {
		t.Fatalf("BuildMeshArray(grid 1): %v", err)
	}
	b2, r2, err := BuildMeshArray(src, opts)
	if err != nil {
		t.Fatalf("BuildMeshArray(grid 2): %v", err)
	}
	if r1.Copies != 6 || r1.Nodes != 6 {
		t.Fatalf("expected 6 copies for 2x1x3 grid, got %+v", r1)
	}
	if r1 != r2 && (r1.Bounds == nil || r2.Bounds == nil || *r1.Bounds != *r2.Bounds) {
		t.Fatalf("expected deterministic grid reports: %+v vs %+v", r1, r2)
	}
	anyJittered := false
	for i := range b1.Drawables {
		p1 := b1.Drawables[i].Node.Local.Pos
		p2 := b2.Drawables[i].Node.Local.Pos
		if p1 != p2 {
			t.Fatalf("non-deterministic jitter at copy %d: %v vs %v", i, p1, p2)
		}
		// ny == 1 so Y stays grounded at 0.
		if p1.Y != 0 {
			t.Errorf("expected grounded Y=0 for 2x1x3 grid, got %v at copy %d", p1.Y, i)
		}
		if math.Abs(float64(p1.X)-math.Round(float64(p1.X))) > 1e-4 {
			anyJittered = true
		}
	}
	if !anyJittered {
		t.Errorf("expected -jitter to perturb X positions")
	}
}

func TestBuildMeshArraySpiralProgression(t *testing.T) {
	src := makeArrayTestBox("step", 0)
	built, rep, err := BuildMeshArray(src, MeshArrayOptions{
		Mode:          ArrayModeSpiral,
		Count:         9,
		Axis:          ArrayAxisY,
		Radius:        2.0,
		Turns:         1.0,
		HasTurns:      true,
		Height:        4.0,
		HasHeight:     true,
		SeparateNodes: true,
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(spiral): %v", err)
	}
	if rep.Copies != 9 {
		t.Fatalf("copies = %d, want 9", rep.Copies)
	}
	prevY := -1.0
	for i, d := range built.Drawables {
		p := d.Node.Local.Pos
		wantY := float64(i) / 8.0 * 4.0
		if math.Abs(float64(p.Y)-wantY) > 1e-4 {
			t.Errorf("step %d height = %.5f, want %.5f", i, p.Y, wantY)
		}
		if float64(p.Y) <= prevY {
			t.Errorf("step %d height did not strictly increase: %.5f <= %.5f", i, p.Y, prevY)
		}
		prevY = float64(p.Y)
		r := math.Hypot(float64(p.X), float64(p.Z))
		if math.Abs(r-2.0) > 1e-4 {
			t.Errorf("step %d radius = %.5f, want 2.0", i, r)
		}
		// Verify angle progression: R_y(theta)*(r,0,0) = (r*cos(theta), 0, -r*sin(theta)).
		wantTheta := float64(i) / 8.0 * 2.0 * math.Pi
		wantX := 2.0 * math.Cos(wantTheta)
		wantZ := -2.0 * math.Sin(wantTheta)
		if math.Abs(float64(p.X)-wantX) > 1e-4 || math.Abs(float64(p.Z)-wantZ) > 1e-4 {
			t.Errorf("step %d pos=(%.4f,%.4f), want (%.4f,%.4f)", i, p.X, p.Z, wantX, wantZ)
		}
	}
}

func TestBuildMeshArrayMergeSeamsAndUVOffset(t *testing.T) {
	// 3 quads side-by-side along X: 4 verts each = 12 unmerged verts; 2 shared seams of 2 verts each -> 4 merged -> 8 verts.
	src := makeArrayTestQuad()
	built, rep, err := BuildMeshArray(src, MeshArrayOptions{
		Mode:        ArrayModeLinear,
		Count:       3,
		Relative:    [3]float64{1, 0, 0},
		HasRelative: true,
		UVOffset:    [2]float64{1.0, 0.5},
		MergeEps:    0.001,
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(merge): %v", err)
	}
	if rep.MergedVertices != 4 {
		t.Fatalf("mergedVertices = %d, want 4", rep.MergedVertices)
	}
	if rep.Vertices != 8 || rep.Triangles != 6 {
		t.Fatalf("expected 8 verts / 6 tris after seam weld, got %+v", rep)
	}

	// Verify -uv-offset without merge shifts each copy's UVs by copyIndex*(du, dv).
	unmerged, _, err := BuildMeshArray(src, MeshArrayOptions{
		Mode:        ArrayModeLinear,
		Count:       3,
		Relative:    [3]float64{1, 0, 0},
		HasRelative: true,
		UVOffset:    [2]float64{1.0, 0.5},
	})
	if err != nil {
		t.Fatalf("BuildMeshArray(uv-offset): %v", err)
	}
	uvs := unmerged.Drawables[0].Parts[0].Mesh.UVs
	// Copy 0 vertex 0: (0,0); Copy 1 vertex 0: (1,0.5); Copy 2 vertex 0: (2,1.0).
	if uvs[0].X != 0 || uvs[0].Y != 0 {
		t.Errorf("copy 0 uv[0] = %v, want (0,0)", uvs[0])
	}
	if math.Abs(float64(uvs[4].X)-1.0) > 1e-5 || math.Abs(float64(uvs[4].Y)-0.5) > 1e-5 {
		t.Errorf("copy 1 uv[0] = %v, want (1,0.5)", uvs[4])
	}
	if math.Abs(float64(uvs[8].X)-2.0) > 1e-5 || math.Abs(float64(uvs[8].Y)-1.0) > 1e-5 {
		t.Errorf("copy 2 uv[0] = %v, want (2,1)", uvs[8])
	}
	_ = built
}
