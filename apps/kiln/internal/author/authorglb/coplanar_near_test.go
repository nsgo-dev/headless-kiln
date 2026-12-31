package authorglb

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// TestTrisNearOtherPartsKeepsEveryOverlap checks that the grid in front of the BVH hides no overlap: thousands of small tiles of several parts, some laid over each other's, give the same pairs over the same areas with it as without.
func TestTrisNearOtherPartsKeepsEveryOverlap(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	const tol = 1e-4
	parts := make([]coplanarPart, 6)
	var tris []coplanarTri
	tile := func(part int, x, y, z, s float64) {
		for _, v := range [][3]cadcore.Vec3{
			{{X: x, Y: y, Z: z}, {X: x + s, Y: y, Z: z}, {X: x + s, Y: y + s, Z: z}},
			{{X: x, Y: y, Z: z}, {X: x + s, Y: y + s, Z: z}, {X: x, Y: y + s, Z: z}},
		} {
			tris = append(tris, coplanarTri{v: v, n: cadcore.Vec3{Z: 1}, d: z, area: s * s / 2, part: part})
		}
	}
	for p := range parts {
		for range 800 {
			tile(p, float64(p)+rng.Float64()*1.2, rng.Float64(), float64(rng.IntN(3))*0.1+rng.Float64()*3*tol, 0.01+0.02*rng.Float64())
		}
	}
	near := trisNearOtherParts(parts, tris, tol)
	if len(near) == 0 || len(near) >= len(tris) {
		t.Fatalf("%d of %d triangles are near another part; the parts only meet along their edges", len(near), len(tris))
	}
	kept := map[coplanarTri]bool{}
	for _, tr := range near {
		kept[tr] = true
	}
	sight := &coplanarSight{tris: tris, tol: tol}
	overlaps := 0
	area := map[[2]int]float64{}
	for i := range tris {
		for j := i + 1; j < len(tris); j++ {
			a, b := &tris[i], &tris[j]
			if a.part == b.part || !withinPlane(b.v, a.n, a.d, tol) || !withinPlane(a.v, b.n, b.d, tol) {
				continue
			}
			got, at, outline := planarOverlap(a, b)
			if got <= tol*tol || got <= 1e-6*min(a.area, b.area) || !sight.sees(a.n, at, outline) {
				continue
			}
			overlaps++
			area[[2]int{min(a.part, b.part), max(a.part, b.part)}] += got
			if !kept[*a] || !kept[*b] {
				t.Fatalf("triangles %d and %d overlap by %g m2, and the grid drops one", i, j, got)
			}
		}
	}
	if overlaps == 0 {
		t.Fatal("no triangles overlap, so this compared nothing")
	}
	hits := coplanarOverlaps(parts, tris, tol)
	if len(hits) != len(area) {
		t.Fatalf("%d pairs overlap, want %d", len(hits), len(area))
	}
	for _, h := range hits {
		if want := area[[2]int{h.a, h.b}]; math.Abs(h.area-want) > 1e-9*want {
			t.Errorf("parts %d and %d overlap over %g m2, want %g", h.a, h.b, h.area, want)
		}
	}
}
