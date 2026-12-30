package scenevertex

import (
	"math"
	"testing"
)

// TestClothSelfSearchHoldsEveryPair drops one sheet askew onto another with a collider that searches as seldom as it may and with one that searches in every substep: the layers must end in the same places, to the bit.
func TestClothSelfSearchHoldsEveryPair(t *testing.T) {
	const n = 14
	var start [][3]float64
	var tris [][3]int
	for layer := range 2 {
		base := len(start)
		for y := range n {
			for x := range n {
				p := [3]float64{0.02 * float64(x), 0.002 * float64((x*y)%5), 0.02 * float64(y)}
				if layer == 1 {
					p = [3]float64{p[0]*0.9 - p[2]*0.3, 0.03 + 0.3*p[0], p[0]*0.3 + p[2]*0.9}
				}
				start = append(start, p)
				if x > 0 && y > 0 {
					i := base + y*n + x
					tris = append(tris, [3]int{i - n - 1, i - n, i}, [3]int{i - n - 1, i, i - 1})
				}
			}
		}
	}
	invMass := make([]float64, len(start))
	for i := n * n; i < len(start); i++ {
		invMass[i] = 1
	}
	run := func(always bool) ([][3]float64, *ClothSelfCollider, int) {
		sc := &ClothSelfCollider{Norm: &ClothSelfNorm{distance: 0.01, friction: 5}}
		pos, prev, vel := append([][3]float64(nil), start...), make([][3]float64, len(start)), make([][3]float64, len(start))
		const dt = 1.0 / 600
		searches := 0
		for range 120 {
			copy(prev, pos)
			for i := range pos {
				if invMass[i] == 0 {
					continue
				}
				vel[i][1] -= 9.81 * dt
				for a := range 3 {
					pos[i][a] += vel[i][a] * dt
				}
			}
			if always {
				sc.step = 0
			}
			sc.Resolve(pos, prev, invMass, tris, dt)
			if sc.step == 1 {
				searches++
			}
			for i := range pos {
				for a := range 3 {
					vel[i][a] = (pos[i][a] - prev[i][a]) / dt
				}
			}
		}
		return pos, sc, searches
	}
	want, _, every := run(true)
	got, sc, seldom := run(false)
	if sc.vfContacts == 0 || sc.eeContacts == 0 {
		t.Fatalf("the sheets never touched: %d vertex-face and %d edge-edge contacts", sc.vfContacts, sc.eeContacts)
	}
	if seldom*2 > every {
		t.Errorf("%d searches in %d substeps, want less than half as many", seldom, every)
	}
	for i := range want {
		if got[i] != want[i] || math.IsNaN(got[i][1]) {
			t.Fatalf("particle %d ends at %v, with a search in every substep at %v", i, got[i], want[i])
		}
	}
}
