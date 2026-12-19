package sceneassembly

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// BakeTilePlane reads the tiling of low, a flat low-poly plane whose UVs map affinely onto it: one repeat along U spans the world offset that moves u by 1, and likewise for V. It fails when low is not one flat, affinely UV-mapped plane, since only such a plane tiles.
func BakeTilePlane(low *scenemodel.Built, tileU, tileV bool) (BakeTiling, error) {
	if low == nil {
		return BakeTiling{}, errors.New("tile plane: no low-poly mesh")
	}
	var pts [][3]float64
	var uvs [][2]float64
	var tris [][3]int
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
	e1, e2 := scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0)
	// Solve e1 = du1*A + dv1*B and e2 = du2*A + dv2*B for A = dP/du and B = dP/dv.
	A := scenesculpt.Scale3(scenecore3.Sub3(scenesculpt.Scale3(e1, dv2), scenesculpt.Scale3(e2, dv1)), 1/det)
	B := scenesculpt.Scale3(scenecore3.Sub3(scenesculpt.Scale3(e2, du1), scenesculpt.Scale3(e1, du2)), 1/det)
	n := scenecore3.Cross3(A, B)
	if scenecore3.Dot3(n, n) < 1e-24 {
		return BakeTiling{}, errors.New("tile plane: the low-poly UVs are degenerate")
	}
	n = scenesculpt.Unit3(n)
	// Orient the normal the way the mesh winds, which is the side the bake rays come from.
	if fn := scenecore3.Cross3(e1, e2); scenecore3.Dot3(fn, n) < 0 {
		n = scenesculpt.Scale3(n, -1)
	}
	span := math.Sqrt(max(scenecore3.Dot3(A, A), scenecore3.Dot3(B, B)))
	tol := 1e-3 * span
	for i, p := range pts {
		want := scenecore1.Add3(p0, scenecore1.Add3(scenesculpt.Scale3(A, uvs[i][0]-t0[0]), scenesculpt.Scale3(B, uvs[i][1]-t0[1])))
		d := scenecore3.Sub3(p, want)
		if math.Sqrt(scenecore3.Dot3(d, d)) > tol {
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
	l := math.Sqrt(scenecore3.Dot3(period, period))
	if l < 1e-12 {
		return 0
	}
	return min(max(int(math.Ceil(reach/l)), 1), 2)
}

// tileBakeBVH returns a BVH over the triangles of b repeated by every combination of the tiling's periods within the ring counts, keeping b's bounds and diagonal so the bake's auto distances and position map still describe one tile.
func tileBakeBVH(b *BakeBVH, tl *BakeTiling, ringsU, ringsV int) *BakeBVH {
	n := len(b.Tris)
	out := &BakeBVH{
		mats:   b.mats,
		extras: b.extras,
		MinB:   b.MinB,
		MaxB:   b.MaxB,
		Diag:   b.Diag,
		diags:  b.diags,
	}
	copies := (2*ringsU + 1) * (2*ringsV + 1)
	out.Tris = make([]BakeTri, 0, n*copies)
	out.triGroups = make([]string, 0, len(b.triGroups)*copies)
	// The original tile comes first, so a triangle index below n still names the source triangle.
	offsets := [][3]float64{{}}
	for i := -ringsU; i <= ringsU; i++ {
		for j := -ringsV; j <= ringsV; j++ {
			if i == 0 && j == 0 {
				continue
			}
			offsets = append(offsets, scenecore1.Add3(scenesculpt.Scale3(tl.PeriodU, float64(i)), scenesculpt.Scale3(tl.PeriodV, float64(j))))
		}
	}
	for _, off := range offsets {
		for _, tri := range b.Tris {
			tri.V0, tri.V1, tri.V2 = scenecore1.Add3(tri.V0, off), scenecore1.Add3(tri.V1, off), scenecore1.Add3(tri.V2, off)
			tri.MinB, tri.MaxB, tri.Centroid = scenecore1.Add3(tri.MinB, off), scenecore1.Add3(tri.MaxB, off), scenecore1.Add3(tri.Centroid, off)
			out.Tris = append(out.Tris, tri)
		}
		out.triGroups = append(out.triGroups, b.triGroups...)
	}
	out.TriIndices = make([]int, len(out.Tris))
	for i := range out.TriIndices {
		out.TriIndices[i] = i
	}
	out.Nodes = make([]scenecore1.BakeBVHNode, 0, len(out.Tris)*2)
	out.BuildNode(0, len(out.TriIndices))
	return out
}

// bakeTileReach returns how far the high-poly tris of b rise above and sink below the tiling plane, the auto cage offset and inward ray distance that cover the whole tile.
func bakeTileReach(b *BakeBVH, tl *BakeTiling) (above, below float64) {
	for i := range b.Tris {
		t := &b.Tris[i]
		for _, v := range [3][3]float64{t.V0, t.V1, t.V2} {
			d := scenecore3.Dot3(scenecore3.Sub3(v, tl.Origin), tl.Normal)
			above = max(above, d)
			below = max(below, -d)
		}
	}
	return above, below
}
