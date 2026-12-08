package scene

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

// densePolygonize is the extraction Polygonize replaced, kept as the reference it must match: it samples every corner of the grid with the whole field and sweeps every cell, face and edge. It also returns how many corners the checkerboard fixes moved.
func densePolygonize(f *SculptField) (_ render3d.Mesh, _ math3d.AABB, fixes int, _ error) {
	nx, ny, nz := f.nx, f.ny, f.nz
	minB, voxel := f.minB, f.voxel
	gridCoord := f.gridCoord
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

	cubeEdges := [12][2][3]int{
		{{0, 0, 0}, {1, 0, 0}}, {{0, 1, 0}, {1, 1, 0}}, {{0, 0, 1}, {1, 0, 1}}, {{0, 1, 1}, {1, 1, 1}},
		{{0, 0, 0}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}}, {{0, 0, 1}, {0, 1, 1}}, {{1, 0, 1}, {1, 1, 1}},
		{{0, 0, 0}, {0, 0, 1}}, {{1, 0, 0}, {1, 0, 1}}, {{0, 1, 0}, {0, 1, 1}}, {{1, 1, 0}, {1, 1, 1}},
	}

	var positions []math3d.Vec3
	var normals []math3d.Vec3
	gradEps := voxel * 0.25

	for z := range nz {
		for y := range ny {
			for x := range nx {
				var cval [2][2][2]float64
				neg, pos := 0, 0
				for dz := range 2 {
					for dy := range 2 {
						for dx := range 2 {
							v := field[fIdx(x+dx, y+dy, z+dz)]
							cval[dx][dy][dz] = v
							if v < 0 {
								neg++
							} else {
								pos++
							}
						}
					}
				}
				if neg == 0 || pos == 0 {
					continue
				}
				var sumX, sumY, sumZ float64
				crossings := 0
				for _, e := range cubeEdges {
					a, b := e[0], e[1]
					va := cval[a[0]][a[1]][a[2]]
					vb := cval[b[0]][b[1]][b[2]]
					if (va < 0) == (vb < 0) {
						continue
					}
					t := va / (va - vb)
					sumX += float64(a[0]) + t*float64(b[0]-a[0])
					sumY += float64(a[1]) + t*float64(b[1]-a[1])
					sumZ += float64(a[2]) + t*float64(b[2]-a[2])
					crossings++
				}
				if crossings == 0 {
					continue
				}
				invC := 1.0 / float64(crossings)
				px := minB[0] + (float64(x)+sumX*invC)*voxel
				py := minB[1] + (float64(y)+sumY*invC)*voxel
				pz := minB[2] + (float64(z)+sumZ*invC)*voxel

				// Project onto exact zero-isosurface with 2 Newton steps, staying strictly inside the cell so adjacent cell vertices never weld and pinch.
				inset := voxel * 0.05
				loX, hiX := gridCoord(0, x)+inset, gridCoord(0, x+1)-inset
				loY, hiY := gridCoord(1, y)+inset, gridCoord(1, y+1)-inset
				loZ, hiZ := gridCoord(2, z)+inset, gridCoord(2, z+1)-inset
				var gx, gy, gz float64
				for range 2 {
					fv := evalSDF(px, py, pz)
					gx = (evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)) / (2 * gradEps)
					gy = (evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)) / (2 * gradEps)
					gz = (evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)) / (2 * gradEps)
					g2 := gx*gx + gy*gy + gz*gz
					if g2 < 1e-12 {
						break
					}
					step := fv / g2
					px = clampF64(px-gx*step, loX, hiX)
					py = clampF64(py-gy*step, loY, hiY)
					pz = clampF64(pz-gz*step, loZ, hiZ)
				}
				// Final analytical gradient normal at projected point.
				gx = evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)
				gy = evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)
				gz = evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)
				n := math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)}
				if n.LenSq() > 1e-12 {
					n = n.Norm()
				} else {
					n = math3d.Vec3{Y: 1}
				}
				cellVert[cIdx(x, y, z)] = int32(len(positions))
				positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				normals = append(normals, n)
			}
		}
	}
	if len(positions) < 4 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, errors.New("sculpt produced empty surface (primitives may be too small for resolution)")
	}

	// Surface Nets pass 2: emit one outward-oriented quad (2 triangles) per sign-changing interior grid edge.
	var indices []uint32
	emitQuad := func(v0, v1, v2, v3 int32, flip bool) {
		if v0 < 0 || v1 < 0 || v2 < 0 || v3 < 0 {
			return
		}
		if flip {
			v1, v3 = v3, v1
		}
		// Split quad along shorter diagonal for better triangle quality.
		d02 := positions[v0].Sub(positions[v2]).LenSq()
		d13 := positions[v1].Sub(positions[v3]).LenSq()
		if d02 <= d13 {
			indices = append(indices, uint32(v0), uint32(v1), uint32(v2), uint32(v0), uint32(v2), uint32(v3))
		} else {
			indices = append(indices, uint32(v0), uint32(v1), uint32(v3), uint32(v1), uint32(v2), uint32(v3))
		}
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

	if len(indices) < 3 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, errors.New("sculpt produced zero triangles")
	}
	if boundary, nonManifold := countOpenEdges(indices); boundary > 0 || nonManifold > 0 {
		return render3d.Mesh{}, math3d.AABB{}, fixes, fmt.Errorf("sculpt surface is not closed (%d boundary edges, %d non-manifold edges); raise resolution or simplify the primitives", boundary, nonManifold)
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
	return mesh, mesh.Bounds(), fixes, nil
}

// TestSculptPolygonizeMatchesDense checks that the sparse extraction gives exactly the mesh, or exactly the error, the dense sweep gives, over random sculpts and over random sculpts of primitives thinner than a voxel, which need checkerboard fixes and so exercise the bricks those fixes make live, and over random sculpts with blend groups of mixed ops, interleaved and mirrored members.
func TestSculptPolygonizeMatchesDense(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 4))
	// Blend groups come from a stream of their own, so the sculpts without them stay the ones this test always drew.
	grng := rand.New(rand.NewPCG(5, 23))
	meshes, fixed, grouped := 0, 0, 0
	for n := range 360 {
		thin := n%2 == 1
		res := 12 + rng.IntN(37)
		doc := randomSculptDoc(rng, res)
		if n >= 240 {
			addRandomGroups(grng, &doc)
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
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			continue
		}
		want, wantBox, fixes, wantErr := densePolygonize(f)
		got, gotBox, gotErr := f.Polygonize()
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
	if meshes < 50 || fixed < 5 || grouped < 25 {
		t.Fatalf("%d sculpts gave a mesh, %d of them with blend groups, and %d needed checkerboard fixes, too few to compare", meshes, grouped, fixed)
	}
	t.Logf("%d meshes, %d with blend groups, %d with checkerboard fixes", meshes, grouped, fixed)
}

// notchedBoxSculpt is a box whose +x +y edge lies a tenth of a voxel beyond the corner of brick (3, 3) in x and y, with a fin six tenths of a voxel thick running diagonally out of that edge. Each face across the fin's root has its two inside corners on the diagonal and its two outside ones off it, a checkerboard, and the fix moves the corner on the box's edge outside, giving the brick below and left of it, all inside until then, corners of both signs.
func notchedBoxSculpt(t *testing.T) *SculptField {
	t.Helper()
	mk := func(x, y, v float64) SculptDoc {
		doc := SculptDoc{Version: SculptVersion, Resolution: 48, Primitives: []SculptPrimitive{
			{Shape: "box", Pos: [3]float64{(x - 1) / 2, (y - 1) / 2, 0}, Size: [3]float64{x + 1, y + 1, 1}},
			// The sphere sets the sampled box's upper corner, so the box and the fin, inside it, leave the grid as it is.
			{Shape: "sphere", Pos: [3]float64{1, 1, 0}, Radius: 0.1},
		}}
		if v > 0 {
			l := 2.5 * v
			doc.Primitives = append(doc.Primitives, SculptPrimitive{Shape: "box", Pos: [3]float64{x + l/2/math.Sqrt2, y + l/2/math.Sqrt2, 0}, Size: [3]float64{l, 0.6 * v, 0.6}, Rot: [3]float64{0, 0, math.Pi / 4}})
		}
		return doc
	}
	d0 := mk(0, 0, 0)
	f0, err := CompileSculpt(&d0, 0)
	if err != nil {
		t.Fatal(err)
	}
	v := f0.voxel
	doc := mk(f0.gridCoord(0, 3*sculptBrick)+0.1*v, f0.gridCoord(1, 3*sculptBrick)+0.1*v, v)
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if f.minB != f0.minB || f.voxel != f0.voxel {
		t.Fatal("the notch moved the grid")
	}
	return f
}
