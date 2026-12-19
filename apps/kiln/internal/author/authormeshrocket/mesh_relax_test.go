package authormeshrocket

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mrlxBuildBuilt(mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mrlxNoisySphereMesh creates a closed subdivided icosahedron-like sphere (from a
// subdivided cube projected to radius 1) with deterministic alternating radial spikes.
func mrlxNoisySphereMesh(subdiv int, spikeAmp float64, unsharedSeams bool) render3d.Mesh {
	type faceSpec struct {
		origin, u, v [3]float64
	}
	faces := []faceSpec{
		{[3]float64{-1, -1, 1}, [3]float64{2, 0, 0}, [3]float64{0, 2, 0}},  // +Z
		{[3]float64{1, -1, -1}, [3]float64{-2, 0, 0}, [3]float64{0, 2, 0}}, // -Z
		{[3]float64{1, -1, 1}, [3]float64{0, 0, -2}, [3]float64{0, 2, 0}},  // +X
		{[3]float64{-1, -1, -1}, [3]float64{0, 0, 2}, [3]float64{0, 2, 0}}, // -X
		{[3]float64{-1, 1, 1}, [3]float64{2, 0, 0}, [3]float64{0, 0, -2}},  // +Y
		{[3]float64{-1, -1, -1}, [3]float64{2, 0, 0}, [3]float64{0, 0, 2}}, // -Y
	}

	keyToIdx := make(map[mrlxPosKey]uint32)
	var positions []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	makeVertex := func(f faceSpec, iu, iv int) (math3d.Vec3, math3d.Vec2) {
		tu := float64(iu) / float64(subdiv)
		tv := float64(iv) / float64(subdiv)
		x := f.origin[0] + tu*f.u[0] + tv*f.v[0]
		y := f.origin[1] + tu*f.u[1] + tv*f.v[1]
		z := f.origin[2] + tu*f.u[2] + tv*f.v[2]
		l := math.Sqrt(x*x + y*y + z*z)
		nx, ny, nz := x/l, y/l, z/l

		// Deterministic high-frequency radial spike keyed by quantized unit sphere point.
		k := mrlxQuantizePos(nx, ny, nz)
		h := (k.X*73856093 ^ k.Y*19349663 ^ k.Z*83492791)
		sign := 1.0
		if h&1 == 0 {
			sign = -1.0
		}
		r := 1.0 + sign*spikeAmp
		return math3d.Vec3{
			X: float32(nx * r),
			Y: float32(ny * r),
			Z: float32(nz * r),
		}, math3d.Vec2{X: float32(tu), Y: float32(tv)}
	}

	addVert := func(p math3d.Vec3, uv math3d.Vec2) uint32 {
		if unsharedSeams {
			idx := uint32(len(positions))
			positions = append(positions, p)
			uvs = append(uvs, uv)
			return idx
		}
		key := mrlxQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if idx, ok := keyToIdx[key]; ok {
			return idx
		}
		idx := uint32(len(positions))
		keyToIdx[key] = idx
		positions = append(positions, p)
		uvs = append(uvs, uv)
		return idx
	}

	for _, f := range faces {
		for iv := range subdiv {
			for iu := range subdiv {
				p00, uv00 := makeVertex(f, iu, iv)
				p10, uv10 := makeVertex(f, iu+1, iv)
				p11, uv11 := makeVertex(f, iu+1, iv+1)
				p01, uv01 := makeVertex(f, iu, iv+1)

				i00 := addVert(p00, uv00)
				i10 := addVert(p10, uv10)
				i11 := addVert(p11, uv11)
				i01 := addVert(p01, uv01)

				indices = append(indices, i00, i10, i11, i00, i11, i01)
			}
		}
	}

	return render3d.Mesh{
		Positions: positions,
		UVs:       uvs,
		Indices:   indices,
	}
}

// mrlxNoisyGridMesh creates an open N x N triangle grid on XZ with spiky Y heights.
func mrlxNoisyGridMesh(n int) render3d.Mesh {
	positions := make([]math3d.Vec3, 0, n*n)
	for iz := range n {
		for ix := range n {
			spike := 0.25
			if (ix+iz)%2 == 0 {
				spike = -0.25
			}
			positions = append(positions, math3d.Vec3{
				X: float32(ix),
				Y: float32(spike),
				Z: float32(iz),
			})
		}
	}
	var indices []uint32
	for iz := range n - 1 {
		for ix := range n - 1 {
			v00 := uint32(iz*n + ix)
			v10 := uint32(iz*n + ix + 1)
			v01 := uint32((iz+1)*n + ix)
			v11 := uint32((iz+1)*n + ix + 1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	}
}

func mrlxRadialVariance(positions []math3d.Vec3) (meanR, variance float64) {
	if len(positions) == 0 {
		return 0, 0
	}
	radii := make([]float64, len(positions))
	for i, p := range positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		radii[i] = r
		meanR += r
	}
	meanR /= float64(len(radii))
	for _, r := range radii {
		d := r - meanR
		variance += d * d
	}
	variance /= float64(len(radii))
	return meanR, variance
}

func mrlxBBoxVolume(bMin, bMax [3]float64) float64 {
	return (bMax[0] - bMin[0]) * (bMax[1] - bMin[1]) * (bMax[2] - bMin[2])
}

func TestMeshRelaxTaubinVsLaplacian(t *testing.T) {
	baseMesh := mrlxNoisySphereMesh(6, 0.12, false)
	_, origVar := mrlxRadialVariance(baseMesh.Positions)

	// Run Taubin smoothing.
	taubinBuilt := mrlxBuildBuilt(mrlxNoisySphereMesh(6, 0.12, false))
	taubinOpts := DefaultMeshRelaxOptions()
	taubinOpts.Method = "taubin"
	taubinOpts.Iterations = 12
	taubinOpts.Factor = 0.5
	taubinRep, err := RelaxMeshBuilt(taubinBuilt, taubinOpts)
	if err != nil {
		t.Fatalf("taubin relax: %v", err)
	}
	taubinPos := taubinBuilt.Drawables[0].Parts[0].Mesh.Positions
	taubinMeanR, taubinVar := mrlxRadialVariance(taubinPos)
	taubinVol := mrlxBBoxVolume(taubinRep.BoundsMin, taubinRep.BoundsMax)

	// Run classic Laplacian smoothing with the same iterations and factor.
	lapBuilt := mrlxBuildBuilt(mrlxNoisySphereMesh(6, 0.12, false))
	lapOpts := DefaultMeshRelaxOptions()
	lapOpts.Method = "laplacian"
	lapOpts.Iterations = 12
	lapOpts.Factor = 0.5
	lapRep, err := RelaxMeshBuilt(lapBuilt, lapOpts)
	if err != nil {
		t.Fatalf("laplacian relax: %v", err)
	}
	lapPos := lapBuilt.Drawables[0].Parts[0].Mesh.Positions
	lapMeanR, lapVar := mrlxRadialVariance(lapPos)
	lapVol := mrlxBBoxVolume(lapRep.BoundsMin, lapRep.BoundsMax)

	// Closed sphere has zero open boundary edges.
	if taubinRep.BoundaryVerticesPinned != 0 || lapRep.BoundaryVerticesPinned != 0 {
		t.Fatalf("closed sphere should have 0 boundary vertices pinned, got taubin=%d lap=%d",
			taubinRep.BoundaryVerticesPinned, lapRep.BoundaryVerticesPinned)
	}

	// Both methods must sharply attenuate high-frequency spike variance.
	if taubinVar >= origVar*0.25 {
		t.Fatalf("taubin did not sufficiently reduce spike variance: orig=%g taubin=%g", origVar, taubinVar)
	}
	if lapVar >= origVar*0.25 {
		t.Fatalf("laplacian did not sufficiently reduce spike variance: orig=%g lap=%g", origVar, lapVar)
	}

	// Taubin must preserve volume and mean radius much better than Laplacian.
	if math.Abs(taubinMeanR-1.0) >= math.Abs(lapMeanR-1.0) {
		t.Fatalf("expected taubin mean radius closer to 1.0 than laplacian: taubin=%g lap=%g", taubinMeanR, lapMeanR)
	}
	if taubinVol <= lapVol*1.25 {
		t.Fatalf("expected taubin bbox volume significantly larger than shrunken laplacian: taubin=%g lap=%g", taubinVol, lapVol)
	}
	if taubinRep.MaxDisplacement <= 0 || taubinRep.MeanDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got max=%g mean=%g", taubinRep.MaxDisplacement, taubinRep.MeanDisplacement)
	}
}

func TestMeshRelaxWeldedUVSeams(t *testing.T) {
	mesh := mrlxNoisySphereMesh(4, 0.10, true)
	// Record groups of initially coincident split vertices.
	groups := make(map[mrlxPosKey][]int)
	for i, p := range mesh.Positions {
		k := mrlxQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		groups[k] = append(groups[k], i)
	}

	built := mrlxBuildBuilt(mesh)
	opts := DefaultMeshRelaxOptions()
	opts.Method = "taubin"
	opts.Iterations = 6
	opts.Factor = 0.5
	rep, err := RelaxMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("relax welded seams: %v", err)
	}

	if rep.UniquePositions >= rep.VerticesProcessed {
		t.Fatalf("expected welded unique positions < split vertices, got unique=%d verts=%d",
			rep.UniquePositions, rep.VerticesProcessed)
	}
	if rep.BoundaryVerticesPinned != 0 {
		t.Fatalf("welded closed sphere should have 0 pinned boundary verts, got %d", rep.BoundaryVerticesPinned)
	}
	if rep.MaxDisplacement <= 1e-4 {
		t.Fatalf("expected noticeable smoothing displacement, got %g", rep.MaxDisplacement)
	}

	outPos := built.Drawables[0].Parts[0].Mesh.Positions
	for _, idxs := range groups {
		ref := outPos[idxs[0]]
		for _, idx := range idxs[1:] {
			cur := outPos[idx]
			dx := float64(cur.X - ref.X)
			dy := float64(cur.Y - ref.Y)
			dz := float64(cur.Z - ref.Z)
			if dist := math.Sqrt(dx*dx + dy*dy + dz*dz); dist > 1e-5 {
				t.Fatalf("UV seam tore apart: vertex %d drifted %g from %d", idx, dist, idxs[0])
			}
		}
	}
}

func TestMeshRelaxPinBoundaries(t *testing.T) {
	const gridN = 7
	orig := mrlxNoisyGridMesh(gridN)

	// With PinBoundaries=true, all 24 border vertices stay locked while interior smooths.
	pinnedBuilt := mrlxBuildBuilt(mrlxNoisyGridMesh(gridN))
	opts := DefaultMeshRelaxOptions()
	opts.Method = "taubin"
	opts.Iterations = 8
	opts.Factor = 0.5
	opts.PinBoundaries = true
	rep, err := RelaxMeshBuilt(pinnedBuilt, opts)
	if err != nil {
		t.Fatalf("relax pinned grid: %v", err)
	}

	expectedBorder := 4*gridN - 4
	if rep.BoundaryVerticesPinned != expectedBorder {
		t.Fatalf("expected %d pinned boundary vertices, got %d", expectedBorder, rep.BoundaryVerticesPinned)
	}

	pinnedPos := pinnedBuilt.Drawables[0].Parts[0].Mesh.Positions
	interiorMoved := false
	for iz := range gridN {
		for ix := range gridN {
			idx := iz*gridN + ix
			isBorder := ix == 0 || ix == gridN-1 || iz == 0 || iz == gridN-1
			o := orig.Positions[idx]
			p := pinnedPos[idx]
			if isBorder {
				if p != o {
					t.Fatalf("border vertex (%d,%d) moved from %v to %v", ix, iz, o, p)
				}
			} else if math.Abs(float64(p.Y-o.Y)) > 1e-3 {
				interiorMoved = true
			}
		}
	}
	if !interiorMoved {
		t.Fatal("expected interior vertices to smooth when boundaries are pinned")
	}

	// With PinBoundaries=false, border vertices are free to move and pinned count is 0.
	freeBuilt := mrlxBuildBuilt(mrlxNoisyGridMesh(gridN))
	opts.PinBoundaries = false
	freeRep, err := RelaxMeshBuilt(freeBuilt, opts)
	if err != nil {
		t.Fatalf("relax unpinned grid: %v", err)
	}
	if freeRep.BoundaryVerticesPinned != 0 {
		t.Fatalf("expected 0 pinned boundary vertices when PinBoundaries=false, got %d", freeRep.BoundaryVerticesPinned)
	}
	freePos := freeBuilt.Drawables[0].Parts[0].Mesh.Positions
	borderMoved := false
	for iz := range gridN {
		for ix := range gridN {
			isBorder := ix == 0 || ix == gridN-1 || iz == 0 || iz == gridN-1
			if !isBorder {
				continue
			}
			idx := iz*gridN + ix
			if freePos[idx] != orig.Positions[idx] {
				borderMoved = true
				break
			}
		}
	}
	if !borderMoved {
		t.Fatal("expected border vertices to move when PinBoundaries=false")
	}
}

func TestMeshRelaxAxesMask(t *testing.T) {
	orig := mrlxNoisySphereMesh(4, 0.12, false)
	built := mrlxBuildBuilt(mrlxNoisySphereMesh(4, 0.12, false))

	opts := DefaultMeshRelaxOptions()
	opts.Axes = "Y"
	opts.Iterations = 6
	rep, err := RelaxMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("relax axes=Y: %v", err)
	}
	if rep.Axes != "y" {
		t.Fatalf("expected canonical axes 'y', got %q", rep.Axes)
	}

	outPos := built.Drawables[0].Parts[0].Mesh.Positions
	yMoved := false
	for i, p := range outPos {
		o := orig.Positions[i]
		if p.X != o.X || p.Z != o.Z {
			t.Fatalf("vertex %d X/Z changed under axes=y: orig=%v got=%v", i, o, p)
		}
		if math.Abs(float64(p.Y-o.Y)) > 1e-4 {
			yMoved = true
		}
	}
	if !yMoved {
		t.Fatal("expected Y coordinates to move under axes=y")
	}
}

func TestMeshRelaxDeterminism(t *testing.T) {
	opts := DefaultMeshRelaxOptions()
	opts.Iterations = 8
	opts.Factor = 0.45

	b1 := mrlxBuildBuilt(mrlxNoisySphereMesh(5, 0.11, true))
	r1, err := RelaxMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}

	b2 := mrlxBuildBuilt(mrlxNoisySphereMesh(5, 0.11, true))
	r2, err := RelaxMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	if r1 != r2 {
		t.Fatalf("reports differ:\n  r1=%+v\n  r2=%+v", r1, r2)
	}
	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("position[%d] differs: %v vs %v", i, p1[i], p2[i])
		}
	}
	n1 := b1.Drawables[0].Parts[0].Mesh.Normals
	n2 := b2.Drawables[0].Parts[0].Mesh.Normals
	if len(n1) != len(p1) || len(n2) != len(p2) {
		t.Fatalf("expected recomputed normals of len %d, got %d and %d", len(p1), len(n1), len(n2))
	}
	for i := range n1 {
		if n1[i] != n2[i] {
			t.Fatalf("normal[%d] differs: %v vs %v", i, n1[i], n2[i])
		}
	}
}

func TestMeshRelaxRecomputeNormalsToggle(t *testing.T) {
	m := mrlxNoisySphereMesh(3, 0.1, false)
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	for i := range m.Normals {
		m.Normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
	}

	builtKeep := mrlxBuildBuilt(m)
	opts := DefaultMeshRelaxOptions()
	opts.RecomputeNormals = false
	if _, err := RelaxMeshBuilt(builtKeep, opts); err != nil {
		t.Fatalf("relax keep normals: %v", err)
	}
	for i, n := range builtKeep.Drawables[0].Parts[0].Mesh.Normals {
		if n != (math3d.Vec3{X: 0, Y: 1, Z: 0}) {
			t.Fatalf("normal[%d] modified despite RecomputeNormals=false: %v", i, n)
		}
	}

	builtRecalc := mrlxBuildBuilt(mrlxNoisySphereMesh(3, 0.1, false))
	opts.RecomputeNormals = true
	if _, err := RelaxMeshBuilt(builtRecalc, opts); err != nil {
		t.Fatalf("relax recompute normals: %v", err)
	}
	normals := builtRecalc.Drawables[0].Parts[0].Mesh.Normals
	if len(normals) != len(builtRecalc.Drawables[0].Parts[0].Mesh.Positions) {
		t.Fatalf("unexpected normals len %d", len(normals))
	}
	for i, n := range normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%g)", i, n, l)
		}
	}
}

func TestMeshRelaxInvalidOptions(t *testing.T) {
	if _, err := RelaxMeshBuilt(nil, DefaultMeshRelaxOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badOpts := []MeshRelaxOptions{
		{Method: "median", Iterations: 5, Factor: 0.5, Axes: "xyz"},
		{Method: "taubin", Iterations: 0, Factor: 0.5, Axes: "xyz"},
		{Method: "taubin", Iterations: -3, Factor: 0.5, Axes: "xyz"},
		{Method: "taubin", Iterations: 101, Factor: 0.5, Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: 0.0, Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: 0.005, Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: 1.01, Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: math.NaN(), Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: math.Inf(1), Axes: "xyz"},
		{Method: "taubin", Iterations: 5, Factor: 0.5, Axes: "xyw"},
	}

	for _, o := range badOpts {
		b := mrlxBuildBuilt(mrlxNoisyGridMesh(3))
		if _, err := RelaxMeshBuilt(b, o); err == nil {
			t.Fatalf("expected error for invalid options %+v", o)
		}
	}

	if _, err := RelaxMeshGLB("", filepath.Join(t.TempDir(), "out.glb"), DefaultMeshRelaxOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := RelaxMeshGLB("in.glb", "", DefaultMeshRelaxOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
