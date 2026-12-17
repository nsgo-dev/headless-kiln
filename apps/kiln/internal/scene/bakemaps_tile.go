package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// BakeTiling makes BakeMaps bake a tileable texture: the high-poly geometry repeats every PeriodU along the texture's U axis and every PeriodV along V, so rays leaving one edge of the tile meet the geometry that crosses in from the opposite edge.
type BakeTiling struct {
	// PeriodU and PeriodV are the world offsets one texture repeat spans along U and V; a zero vector leaves that axis unwrapped.
	PeriodU, PeriodV [3]float64
	// Origin is a point on the low-poly plane and Normal its unit outward normal; together they size the rays that reach the high-poly detail above and below the plane.
	Origin, Normal [3]float64
}

// ParseBakeTile parses a -tile spec (x, y or xy; empty for none) into the texture axes it wraps.
func ParseBakeTile(spec string) (u, v bool, err error) {
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case "":
		return false, false, nil
	case "x":
		return true, false, nil
	case "y":
		return false, true, nil
	case "xy", "yx":
		return true, true, nil
	}
	return false, false, fmt.Errorf("unknown tile axes %q (valid: x, y, xy)", spec)
}

// BuildBakeTilePlane returns a one-quad low-poly plane facing +Y at height y over the rectangle minX..maxX by minZ..maxZ, its UVs spanning 0..1 so U runs along +X and V along +Z, as a top view reads the texture.
func BuildBakeTilePlane(name string, minX, minZ, maxX, maxZ, y float64) (*Scene, error) {
	if !(maxX > minX) || !(maxZ > minZ) {
		return nil, fmt.Errorf("tile plane: bounds %g,%g,%g,%g are empty", minX, minZ, maxX, maxZ)
	}
	if name == "" {
		name = "baked"
	}
	fy := float32(y)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: float32(minX), Y: fy, Z: float32(minZ)},
			{X: float32(maxX), Y: fy, Z: float32(minZ)},
			{X: float32(maxX), Y: fy, Z: float32(maxZ)},
			{X: float32(minX), Y: fy, Z: float32(maxZ)},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		// Counter-clockwise seen from +Y.
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
	root := scene3d.NewNode("main")
	objNode := scene3d.NewNode(name)
	_ = root.AddChild(objNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: objNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   objNode,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:     mesh,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &Scene{Path: name + ".glb", Built: b}, nil
}

// BakeTilePlane reads the tiling of low, a flat low-poly plane whose UVs map affinely onto it: one repeat along U spans the world offset that moves u by 1, and likewise for V. It fails when low is not one flat, affinely UV-mapped plane, since only such a plane tiles.
func BakeTilePlane(low *scenemodel.Built, tileU, tileV bool) (BakeTiling, error) {
	if low == nil {
		return BakeTiling{}, errors.New("tile plane: no low-poly mesh")
	}
	var pts [][3]float64
	var uvs [][2]float64
	var tris [][3]int
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		world := d.Node.WorldMatrix()
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			if len(m.UVs) != len(m.Positions) {
				return BakeTiling{}, fmt.Errorf("tile plane: %s part %d has no UVs", d.Object, pi)
			}
			base := len(pts)
			for i, p := range m.Positions {
				w := world.TransformPoint(p)
				pts = append(pts, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
				uvs = append(uvs, [2]float64{float64(m.UVs[i].X), float64(m.UVs[i].Y)})
			}
			if len(m.Indices) >= 3 {
				for i := 0; i+2 < len(m.Indices); i += 3 {
					tris = append(tris, [3]int{base + int(m.Indices[i]), base + int(m.Indices[i+1]), base + int(m.Indices[i+2])})
				}
			} else {
				for i := 0; i+2 < len(m.Positions); i += 3 {
					tris = append(tris, [3]int{base + i, base + i + 1, base + i + 2})
				}
			}
		}
	}
	// The triangle with the largest UV area fixes the map from UV to world most precisely.
	best, bestArea := -1, 0.0
	for ti, t := range tris {
		a := math.Abs(uvCross(uvs[t[0]], uvs[t[1]], uvs[t[2]]))
		if a > bestArea {
			best, bestArea = ti, a
		}
	}
	if best < 0 || bestArea < 1e-12 {
		return BakeTiling{}, errors.New("tile plane: the low-poly mesh has no UV-mapped triangle")
	}
	t := tris[best]
	p0, p1, p2 := pts[t[0]], pts[t[1]], pts[t[2]]
	t0, t1, t2 := uvs[t[0]], uvs[t[1]], uvs[t[2]]
	du1, dv1 := t1[0]-t0[0], t1[1]-t0[1]
	du2, dv2 := t2[0]-t0[0], t2[1]-t0[1]
	det := du1*dv2 - du2*dv1
	e1, e2 := sub3(p1, p0), sub3(p2, p0)
	// Solve e1 = du1*A + dv1*B and e2 = du2*A + dv2*B for A = dP/du and B = dP/dv.
	A := scale3(sub3(scale3(e1, dv2), scale3(e2, dv1)), 1/det)
	B := scale3(sub3(scale3(e2, du1), scale3(e1, du2)), 1/det)
	n := cross3(A, B)
	if dot3(n, n) < 1e-24 {
		return BakeTiling{}, errors.New("tile plane: the low-poly UVs are degenerate")
	}
	n = unit3(n)
	// Orient the normal the way the mesh winds, which is the side the bake rays come from.
	if fn := cross3(e1, e2); dot3(fn, n) < 0 {
		n = scale3(n, -1)
	}
	span := math.Sqrt(max(dot3(A, A), dot3(B, B)))
	tol := 1e-3 * span
	for i, p := range pts {
		want := add3(p0, add3(scale3(A, uvs[i][0]-t0[0]), scale3(B, uvs[i][1]-t0[1])))
		d := sub3(p, want)
		if math.Sqrt(dot3(d, d)) > tol {
			return BakeTiling{}, errors.New("tile plane: the low-poly mesh is not one flat plane with affine UVs, so its texture cannot tile")
		}
	}
	tl := BakeTiling{Origin: p0, Normal: n}
	if tileU {
		tl.PeriodU = A
	}
	if tileV {
		tl.PeriodV = B
	}
	return tl, nil
}

func uvCross(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (c[0]-a[0])*(b[1]-a[1])
}

// bakeTileRings is how many repeats of the high-poly tile reach beyond each wrapped edge: enough for rays of length reach, at most two.
func bakeTileRings(period [3]float64, reach float64) int {
	l := math.Sqrt(dot3(period, period))
	if l < 1e-12 {
		return 0
	}
	return min(max(int(math.Ceil(reach/l)), 1), 2)
}

// tileBakeBVH returns a BVH over the triangles of b repeated by every combination of the tiling's periods within the ring counts, keeping b's bounds and diagonal so the bake's auto distances and position map still describe one tile.
func tileBakeBVH(b *bakeBVH, tl *BakeTiling, ringsU, ringsV int) *bakeBVH {
	n := len(b.tris)
	out := &bakeBVH{
		mats:   b.mats,
		extras: b.extras,
		minB:   b.minB,
		maxB:   b.maxB,
		diag:   b.diag,
		diags:  b.diags,
	}
	copies := (2*ringsU + 1) * (2*ringsV + 1)
	out.tris = make([]bakeTri, 0, n*copies)
	out.triGroups = make([]string, 0, len(b.triGroups)*copies)
	// The original tile comes first, so a triangle index below n still names the source triangle.
	offsets := [][3]float64{{}}
	for i := -ringsU; i <= ringsU; i++ {
		for j := -ringsV; j <= ringsV; j++ {
			if i == 0 && j == 0 {
				continue
			}
			offsets = append(offsets, add3(scale3(tl.PeriodU, float64(i)), scale3(tl.PeriodV, float64(j))))
		}
	}
	for _, off := range offsets {
		for _, tri := range b.tris {
			tri.v0, tri.v1, tri.v2 = add3(tri.v0, off), add3(tri.v1, off), add3(tri.v2, off)
			tri.minB, tri.maxB, tri.centroid = add3(tri.minB, off), add3(tri.maxB, off), add3(tri.centroid, off)
			out.tris = append(out.tris, tri)
		}
		out.triGroups = append(out.triGroups, b.triGroups...)
	}
	out.triIndices = make([]int, len(out.tris))
	for i := range out.triIndices {
		out.triIndices[i] = i
	}
	out.nodes = make([]bakeBVHNode, 0, len(out.tris)*2)
	out.buildNode(0, len(out.triIndices))
	return out
}

// bakeTileReach returns how far the high-poly tris of b rise above and sink below the tiling plane, the auto cage offset and inward ray distance that cover the whole tile.
func bakeTileReach(b *bakeBVH, tl *BakeTiling) (above, below float64) {
	for i := range b.tris {
		t := &b.tris[i]
		for _, v := range [3][3]float64{t.v0, t.v1, t.v2} {
			d := dot3(sub3(v, tl.Origin), tl.Normal)
			above = max(above, d)
			below = max(below, -d)
		}
	}
	return above, below
}
