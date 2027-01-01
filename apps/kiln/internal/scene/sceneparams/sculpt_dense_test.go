package sceneparams

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// densePolygonize is the extraction Polygonize replaced, kept as the reference it must match: it samples every corner of the grid with the whole field and sweeps every cell, face and edge. It also returns how many corners the checkerboard fixes moved.
func densePolygonize(f *sceneclothedit2.SculptField) (_ render3d.Mesh, _ math3d.AABB, fixes int, _ error) {
	nx, ny, nz := f.Nx, f.Ny, f.Nz
	gridCoord := f.GridCoord
	evalSDF := f.SDF

	// Sample scalar field on (nx+1)*(ny+1)*(nz+1) corners.
	sx, sy, sz := nx+1, ny+1, nz+1
	field := make([]float64, sx*sy*sz)
	fIdx := func(x, y, z int) int { return (z*sy+y)*sx + x }
	for z := range sz {
		wz := gridCoord(2, z)
		for y := range sy {
			wy := gridCoord(1, y)
			base := (z*sy + y) * sx
			for x := range sx {
				wx := gridCoord(0, x)
				field[base+x] = evalSDF(wx, wy, wz)
			}
		}
	}

	// Eliminate 2x2 checkerboard sign faces so every dual quad edge has manifold incidence == 2 (guaranteeing watertightness). A face is resolved by moving its inside corner closest to the surface just outside. The move only ever turns inside corners outside, never back, so the passes converge: each one that changes anything removes at least one inside corner.
	resolveCheckerboard := func(i0, i1, i2, i3 int) bool {
		s0, s1, s2, s3 := field[i0] < 0, field[i1] < 0, field[i2] < 0, field[i3] < 0
		if s0 != s3 || s1 != s2 || s0 == s1 {
			return false
		}
		best := -1
		for _, id := range [4]int{i0, i1, i2, i3} {
			if field[id] < 0 && (best < 0 || field[id] > field[best]) {
				best = id
			}
		}
		field[best] = 1e-6
		fixes++
		return true
	}
	for {
		changed := false
		for z := range nz {
			for y := range ny {
				for x := range sx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x, y+1, z), fIdx(x, y, z+1), fIdx(x, y+1, z+1)) {
						changed = true
					}
				}
			}
		}
		for z := range nz {
			for y := range sy {
				for x := range nx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x+1, y, z), fIdx(x, y, z+1), fIdx(x+1, y, z+1)) {
						changed = true
					}
				}
			}
		}
		for z := range sz {
			for y := range ny {
				for x := range nx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x+1, y, z), fIdx(x, y+1, z), fIdx(x+1, y+1, z)) {
						changed = true
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	// Surface Nets pass 1: place one vertex inside every sign-changing cell and project onto f=0.
	cIdx := func(x, y, z int) int { return (z*ny+y)*nx + x }
	cellVert := make([]int32, nx*ny*nz)
	for i := range cellVert {
		cellVert[i] = -1
	}

	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var feature, gated []bool
	features, gates := 0, 0
	var cells [][3]int // of each vertex
	var hits []int32

	for z := range nz {
		for y := range ny {
			for x := range nx {
				var cval [2][2][2]float64
				for dz := range 2 {
					for dy := range 2 {
						for dx := range 2 {
							cval[dx][dy][dz] = field[fIdx(x+dx, y+dy, z+dz)]
						}
					}
				}
				if !scenesculpt.CellCrosses(&cval) {
					continue
				}
				hits = f.SharpGate(x, y, z, hits[:0])
				p, n, ft, ok := f.PlaceCellVertex(evalSDF, &cval, x, y, z, len(hits) > 0, false)
				if !ok {
					continue
				}
				if ft {
					features++
				}
				cellVert[cIdx(x, y, z)] = int32(len(positions))
				cells = append(cells, [3]int{x, y, z})
				positions = append(positions, p)
				normals = append(normals, n)
				feature = append(feature, ft)
				gated = append(gated, len(hits) > 0)
				if len(hits) > 0 {
					gates++
				}
			}
		}
	}
	if gates == 0 {
		gated = nil
	}
	if len(positions) < 4 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, errors.New("sculpt produced empty surface (primitives may be too small for resolution)")
	}

	// Surface Nets pass 2: emit one outward-oriented quad (2 triangles) per sign-changing interior grid edge.
	var quads [][4]int32
	emitQuad := func(v0, v1, v2, v3 int32, flip bool) {
		if v0 < 0 || v1 < 0 || v2 < 0 || v3 < 0 {
			return
		}
		if flip {
			v1, v3 = v3, v1
		}
		quads = append(quads, [4]int32{v0, v1, v2, v3})
	}

	// X-aligned edges (x -> x+1) shared by 4 cells around (y-1..y, z-1..z).
	for z := 1; z < nz; z++ {
		for y := 1; y < ny; y++ {
			for x := 0; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x+1, y, z)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x, y-1, z-1)],
					cellVert[cIdx(x, y, z-1)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x, y-1, z)],
					va >= 0, // if va < 0 && vb >= 0, outward is +X -> (c0,c1,c2,c3); else flip
				)
			}
		}
	}
	// Y-aligned edges (y -> y+1) shared by 4 cells around (x-1..x, z-1..z).
	for z := 1; z < nz; z++ {
		for y := 0; y < ny; y++ {
			for x := 1; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x, y+1, z)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x-1, y, z-1)],
					cellVert[cIdx(x-1, y, z)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x, y, z-1)],
					va >= 0,
				)
			}
		}
	}
	// Z-aligned edges (z -> z+1) shared by 4 cells around (x-1..x, y-1..y).
	for z := 0; z < nz; z++ {
		for y := 1; y < ny; y++ {
			for x := 1; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x, y, z+1)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x-1, y-1, z)],
					cellVert[cIdx(x, y-1, z)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x-1, y, z)],
					va >= 0,
				)
			}
		}
	}

	if features > 0 {
		if _, err := f.Unfold(func(fn func(v0, v1, v2, v3 int32)) error {
			for _, q := range quads {
				fn(q[0], q[1], q[2], q[3])
			}
			return nil
		}, positions, feature, func(v int32) {
			c := cells[v]
			var cval [2][2][2]float64
			for dz := range 2 {
				for dy := range 2 {
					for dx := range 2 {
						cval[dx][dy][dz] = field[fIdx(c[0]+dx, c[1]+dy, c[2]+dz)]
					}
				}
			}
			positions[v], normals[v], feature[v], _ = f.PlaceCellVertex(evalSDF, &cval, c[0], c[1], c[2], true, true)
			if !feature[v] {
				features--
			}
		}); err != nil {
			return render3d.Mesh{}, math3d.AABB{}, fixes, err
		}
	}
	if features == 0 {
		feature = nil
	}
	var indices []uint32
	for _, q := range quads {
		indices = scenesculpt.AppendQuad(indices, f.QuadDiagonal(positions, gated, q[0], q[1], q[2], q[3]), q[0], q[1], q[2], q[3])
	}

	if len(indices) < 3 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, errors.New("sculpt produced zero triangles")
	}
	if boundary, nonManifold := scenesculpt.CountOpenEdges(indices); boundary > 0 || nonManifold > 0 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, fmt.Errorf("sculpt surface is not closed (%d boundary edges, %d non-manifold edges); raise resolution or simplify the primitives", boundary, nonManifold)
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
	if feature != nil {
		scenesculpt.SplitCreaseNormals(&mesh, feature)
	}
	return mesh, mesh.Bounds(), fixes, nil
}

// TestSculptPolygonizeMatchesDense checks that the sparse extraction gives exactly the mesh, or exactly the error, the dense sweep gives, over random sculpts and over random sculpts of primitives thinner than a voxel, which need checkerboard fixes and so exercise the bricks those fixes make live, over random sculpts with blend groups of mixed ops, interleaved and mirrored members, and over random sculpts with sharp primitives, whose feature vertices, quad splits and split normals must match too.
func TestSculptPolygonizeMatchesDense(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 4))
	// Blend groups come from a stream of their own, so the sculpts without them stay the ones this test always drew.
	grng := rand.New(rand.NewPCG(5, 23))
	// Sharp primitives come from a stream of their own too, on sculpts after those.
	srng := rand.New(rand.NewPCG(41, 9))
	meshes, fixed, grouped, sharpened := 0, 0, 0, 0
	for n := range 480 {
		thin := n%2 == 1
		res := 12 + rng.IntN(37)
		doc := randomSculptDoc(rng, res)
		if n >= 240 {
			addRandomGroups(grng, &doc)
		}
		if n >= 360 {
			// Mark about half the primitives sharp, mirrored, grouped and tubes among them, with k 0 or unset.
			for i := range doc.Primitives {
				if srng.IntN(2) == 0 {
					continue
				}
				p := &doc.Primitives[i]
				p.Sharp = true
				if p.K != nil || srng.IntN(3) == 0 {
					p.K = new(0.0)
				}
			}
		}
		if thin {
			// Shrink every primitive's width to around a voxel or less (the sampled box is about 3 m across) while keeping where it is.
			s := 0.02 + 0.08*rng.Float64()
			for i := range doc.Primitives {
				p := &doc.Primitives[i]
				p.Radius, p.RadiusB, p.TubeRadius = p.Radius*s, p.RadiusB*s, p.TubeRadius*s
				p.Radii = [3]float64{p.Radii[0] * s, p.Radii[1] * s, p.Radii[2] * s}
				p.Size[rng.IntN(3)] *= s
				p.Round *= s
				for j := range p.Points {
					p.Points[j].Radius *= s
					p.Points[j].Width *= s
				}
			}
		}
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			continue
		}
		want, wantBox, fixes, wantErr := densePolygonize(f)
		got, gotBox, ext, gotErr := f.PolygonizeStats()
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("sculpt %d (thin %v, resolution %d): error %v, the dense sweep %v", n, thin, res, gotErr, wantErr)
		}
		if !reflect.DeepEqual(got, want) || gotBox != wantBox {
			t.Fatalf("sculpt %d (thin %v, resolution %d): %d vertices and %d triangles, the dense sweep %d and %d, or the same counts with different values", n, thin, res, len(got.Positions), len(got.Indices)/3, len(want.Positions), len(want.Indices)/3)
		}
		if wantErr == nil {
			meshes++
			if len(doc.Groups) > 0 {
				grouped++
			}
			if fixes > 0 {
				fixed++
			}
			if ext.FeatureVertices > 0 {
				sharpened++
			}
		}
	}
	// A checkerboard fix at a brick's corner can turn a brick that was all inside into one with corners of both signs, which only activateAround makes live; random sculpts almost never reach it.
	f := notchedBoxSculpt(t)
	want, _, fixes, wantErr := densePolygonize(f)
	got, _, gotErr := f.Polygonize()
	if wantErr != nil || gotErr != nil || fixes == 0 {
		t.Fatalf("notched box: errors %v and %v and %d fixes, want a mesh needing fixes", gotErr, wantErr, fixes)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("notched box: %d vertices and %d triangles, the dense sweep %d and %d, or the same counts with different values", len(got.Positions), len(got.Indices)/3, len(want.Positions), len(want.Indices)/3)
	}
	if meshes < 50 || fixed < 5 || grouped < 25 || sharpened < 20 {
		t.Fatalf("%d sculpts gave a mesh, %d of them with blend groups and %d with feature vertices, and %d needed checkerboard fixes, too few to compare", meshes, grouped, sharpened, fixed)
	}
	t.Logf("%d meshes, %d with blend groups, %d with feature vertices, %d with checkerboard fixes", meshes, grouped, sharpened, fixed)
}

// notchedBoxSculpt is a box whose +x +y edge lies a tenth of a voxel beyond the corner of brick (3, 3) in x and y, with a fin six tenths of a voxel thick running diagonally out of that edge. Each face across the fin's root has its two inside corners on the diagonal and its two outside ones off it, a checkerboard, and the fix moves the corner on the box's edge outside, giving the brick below and left of it, all inside until then, corners of both signs.
func notchedBoxSculpt(t *testing.T) *sceneclothedit2.SculptField {
	t.Helper()
	mk := func(x, y, v float64) scenesculpt.SculptDoc {
		doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 48, Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "box", Pos: [3]float64{(x - 1) / 2, (y - 1) / 2, 0}, Size: [3]float64{x + 1, y + 1, 1}},
			// The sphere sets the sampled box's upper corner, so the box and the fin, inside it, leave the grid as it is.
			{Shape: "sphere", Pos: [3]float64{1, 1, 0}, Radius: 0.1},
		}}
		if v > 0 {
			l := 2.5 * v
			doc.Primitives = append(doc.Primitives, scenesculpt.SculptPrimitive{Shape: "box", Pos: [3]float64{x + l/2/math.Sqrt2, y + l/2/math.Sqrt2, 0}, Size: [3]float64{l, 0.6 * v, 0.6}, Rot: [3]float64{0, 0, math.Pi / 4}})
		}
		return doc
	}
	d0 := mk(0, 0, 0)
	f0, err := sceneclothedit2.CompileSculpt(&d0, 0)
	if err != nil {
		t.Fatal(err)
	}
	v := f0.InternalVoxel
	doc := mk(f0.GridCoord(0, 3*scenesculpt.SculptBrick)+0.1*v, f0.GridCoord(1, 3*scenesculpt.SculptBrick)+0.1*v, v)
	f, err := sceneclothedit2.CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if f.MinB != f0.MinB || f.InternalVoxel != f0.InternalVoxel {
		t.Fatal("the notch moved the grid")
	}
	return f
}
