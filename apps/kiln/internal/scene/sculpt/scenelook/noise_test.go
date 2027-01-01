package scenelook

import (
	"math"
	"math/rand/v2"
	"testing"
)

// plainCorner, plainNoise and plainCells are noise and cells written out plainly, without what makes them fast.
func plainCorner(h uint64, x, y, z float64) float64 {
	u, v := x, y
	switch g := h >> 60; {
	case g >= 12 && g&1 == 0, g >= 4 && g < 8:
		v = z
	case g >= 8:
		u, v = y, z
	}
	if h>>58&1 != 0 {
		u = -u
	}
	if h>>59&1 != 0 {
		v = -v
	}
	return u + v
}

func plainNoise(p [3]float64, seed uint64) float64 {
	var i [3]int64
	var at [3]float64
	for a := range 3 {
		f := math.Floor(p[a])
		i[a], at[a] = int64(f), p[a]-f
	}
	var rows [4]float64
	for r := range rows {
		y, z := int64(r&1), int64(r>>1)
		c := func(x int64) float64 {
			return plainCorner(hash3(i[0]+x, i[1]+y, i[2]+z, seed), at[0]-float64(x), at[1]-float64(y), at[2]-float64(z))
		}
		rows[r] = lerp(c(0), c(1), fade(at[0]))
	}
	return lerp(lerp(rows[0], rows[1], fade(at[1])), lerp(rows[2], rows[3], fade(at[1])), fade(at[2]))
}

func plainCells(p [3]float64, seed uint64) cell {
	fx, fy, fz := math.Floor(p[0]), math.Floor(p[1]), math.Floor(p[2])
	const lo, unit = (1 - cellJitter) / 2, cellJitter / (1 << 21)
	var pts [27][3]float64
	var ids [27]uint64
	best, bd := 0, math.Inf(1)
	for n := range pts {
		i, j, k := n/9-1, n/3%3-1, n%3-1
		h := hash3(int64(fx)+int64(i), int64(fy)+int64(j), int64(fz)+int64(k), seed)
		q := [3]float64{
			float64(i) + lo + float64(h&(1<<21-1))*unit - (p[0] - fx),
			float64(j) + lo + float64(h>>21&(1<<21-1))*unit - (p[1] - fy),
			float64(k) + lo + float64(h>>42&(1<<21-1))*unit - (p[2] - fz),
		}
		if d := q[0]*q[0] + q[1]*q[1] + q[2]*q[2]; d < bd {
			best, bd = n, d
		}
		pts[n], ids[n] = q, h
	}
	a, edge := pts[best], math.Inf(1)
	for n, b := range pts {
		if n != best {
			l := math.Sqrt(sq(b[0]-a[0]) + sq(b[1]-a[1]) + sq(b[2]-a[2]))
			edge = min(edge, (b[0]*b[0]+b[1]*b[1]+b[2]*b[2]-bd)/(2*l))
		}
	}
	return cell{centre: math.Sqrt(bd), edge: edge, id: ids[best] * 0x9e3779b97f4a7c15, off: [3]float64{-a[0], -a[1], -a[2]}}
}

// TestNoiseMatchesPlain holds the noise and the cells to their plain forms, over points far from the origin and on the lattice too.
func TestNoiseMatchesPlain(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	for n := range 200000 {
		var p [3]float64
		for a := range p {
			p[a] = (r.Float64() - 0.5) * []float64{4, 60, 9000}[n%3]
			if n%17 == 0 {
				p[a] = math.Round(p[a])
			}
		}
		seed := r.Uint64()
		if got, want := noise(p, seed), plainNoise(p, seed); math.Abs(got-want) > 1e-15 {
			t.Fatalf("noise(%v, %d) = %v, want %v", p, seed, got, want)
		}
		got, want := cells(p, seed), plainCells(p, seed)
		if got.id != want.id || got.off != want.off || math.Abs(got.centre-want.centre) > 1e-15 || math.Abs(got.edge-want.edge) > 1e-15 {
			t.Fatalf("cells(%v, %d) = %+v, want %+v", p, seed, got, want)
		}
	}
}
