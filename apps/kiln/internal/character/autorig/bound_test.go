package autorig

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

// heapSearch is Dijkstra's algorithm as textbooks have it, with each voxel's predecessor: of two ways as short, the one by the voxel settled first.
func heapSearch(g *grid, mask []bool, seeds []seed, cost []float64) (dist []float64, pred []int32) {
	dist, pred = make([]float64, len(mask)), make([]int32, len(mask))
	for v := range dist {
		dist[v], pred[v] = math.Inf(1), -1
	}
	var h minHeap
	for _, s := range seeds {
		if mask[s.v] && s.d < dist[s.v] {
			dist[s.v] = s.d
			h.push(hitem{s.d, int32(s.v)})
		}
	}
	for len(h) > 0 {
		it := h.pop()
		v := int(it.v)
		if it.d > dist[v] {
			continue
		}
		g.neighbours26(v, func(u int, l float64) {
			if !mask[u] {
				return
			}
			step := float64(l * g.h)
			if cost != nil {
				step = float64(step * float64((cost[v]+cost[u])*0.5))
			}
			if nd := it.d + step; nd < dist[u] {
				dist[u], pred[u] = nd, it.v
				h.push(hitem{nd, int32(u)})
			}
		})
	}
	return dist, pred
}

// TestSearchIsExact compares the search by buckets with a heap's: the same distances to the last bit and the same ways, through random solids at even and uneven costs.
func TestSearchIsExact(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 7))
	for round := range 30 {
		g := &grid{nx: 9 + r.IntN(9), ny: 9 + r.IntN(9), nz: 9 + r.IntN(9), h: 0.013}
		mask := make([]bool, g.nx*g.ny*g.nz)
		cost := make([]float64, len(mask))
		for v := range mask {
			mask[v] = r.Float64() < 0.6
			switch round % 3 {
			case 0:
				cost[v] = float64(int(1) << r.IntN(3))
			case 1:
				cost[v] = 1 + 6/math.Pow(1+4*r.Float64(), 2)
			default:
				cost[v] = math.Pow(1+19*r.Float64(), -2)
			}
		}
		if round%5 == 0 {
			cost = nil
		}
		var seeds []seed
		for range 1 + r.IntN(4) {
			seeds = append(seeds, seed{r.IntN(len(mask)), 0.2 * r.Float64()})
		}
		want, _ := heapSearch(g, mask, seeds, cost)
		if got := g.geodesic(mask, seeds, cost); !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: the distances differ", round)
		}
		for range 5 {
			from, to := r.IntN(len(mask)), r.IntN(len(mask))
			_, pred := heapSearch(g, mask, []seed{{to, 0}}, cost)
			var way []int
			if mask[from] && mask[to] {
				for v := from; v >= 0; v = int(pred[v]) {
					way = append(way, v)
				}
				if way[len(way)-1] != to {
					way = nil
				}
			}
			if got := g.cheapest(mask, from, to, cost); !reflect.DeepEqual(got, way) {
				t.Fatalf("round %d: from %d to %d goes %v, want %v", round, from, to, got, way)
			}
		}
	}
}

type memory map[string][]byte

func (m memory) Load(key string) []byte { return m[key] }

func (m memory) Save(key string, data []byte) { m[key] = data }

// TestKeptFitIsTheFit gives a figure fingers and binds a piece of it from the fit an earlier call kept: the result is what a fit afresh gives, and another landmark is another fit.
func TestKeptFitIsTheFit(t *testing.T) {
	m, names := gnome()
	toys, _ := toy(true)
	for name, c := range map[string]struct {
		m Mesh
		o Options
	}{
		"dressed": {m, Options{Names: rangesOf(m, names)}},
		"jointed": {toys, Options{}},
		"body":    {loadOBJ(t, humanOBJ), Options{}},
	} {
		kept := memory{}
		for _, o := range []Options{c.o, {Names: c.o.Names, Fingers: true}, {Names: c.o.Names, Bind: []Binding{{Piece: 0, Bone: "Hips"}}}} {
			want, err := Fit(TemplateHumanoid, c.m, o)
			if err != nil {
				t.Fatal(name, err)
			}
			o.Store = kept
			for range 2 {
				got, err := Fit(TemplateHumanoid, c.m, o)
				if err != nil {
					t.Fatal(name, err)
				}
				if !reflect.DeepEqual(got.Bones, want.Bones) || !reflect.DeepEqual(got.Influences, want.Influences) || !reflect.DeepEqual(got.Landmarks, want.Landmarks) || len(got.Warnings) != len(want.Warnings) || !reflect.DeepEqual(got.Pieces, want.Pieces) {
					t.Errorf("%s: the kept fit differs", name)
				}
			}
			if len(kept) != 1 {
				t.Errorf("%s: %d fits kept", name, len(kept))
			}
		}
		o := c.o
		o.Store, o.Landmarks = kept, map[string][3]float64{"handTip.L": {0.25, 0.2, 0}}
		if _, err := Fit(TemplateHumanoid, c.m, o); err == nil && len(kept) != 2 {
			t.Errorf("%s: another landmark took the same fit", name)
		}
	}
}
