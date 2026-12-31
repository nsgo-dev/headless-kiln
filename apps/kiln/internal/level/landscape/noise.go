package landscape

import (
	"math"
	"runtime"
	"sync"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

func hash2(x, y int64, seed uint64) uint64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	return h ^ h>>32
}

// slopes are the eight directions of gradient noise.
var slopes = [8][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {0.7071, 0.7071}, {-0.7071, 0.7071}, {0.7071, -0.7071}, {-0.7071, -0.7071}}

// noise2 is gradient noise from about -1 to 1 with cells of size 1.
func noise2(x, y float64, seed uint64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := int64(fx), int64(fy)
	x, y = x-fx, y-fy
	at := func(dx, dy int64) float64 {
		g := slopes[hash2(ix+dx, iy+dy, seed)>>61]
		return g[0]*(x-float64(dx)) + g[1]*(y-float64(dy))
	}
	u, v := x*x*x*(x*(x*6-15)+10), y*y*y*(y*(y*6-15)+10)
	return 1.45 * Mix(Mix(at(0, 0), at(1, 0), u), Mix(at(0, 1), at(1, 1), u), v)
}

// fbm sums octaves of noise2, each twice as fine and half as strong, to about -1 to 1.
func fbm(x, y float64, octaves int, seed uint64) float64 {
	sum, amp, all := 0.0, 1.0, 0.0
	for o := range octaves {
		sum += amp * noise2(x, y, seed+uint64(o)*7919)
		all += amp
		// Turning each octave keeps the lattice from showing.
		x, y, amp = 1.63*x+1.18*y+3.1, -1.18*x+1.63*y-7.7, amp/2
	}
	return sum / all
}

// ridges is a range of sharp crests with gullies running down from them, from 0 to about 1: folded noise whose finer octaves fade where the coarser ones are low, as valleys fill with debris.
func ridges(x, y float64, octaves int, seed uint64) float64 {
	sum, amp, all, weight := 0.0, 1.0, 0.0, 1.0
	for o := range octaves {
		r := 1 - math.Abs(noise2(x, y, seed+uint64(o)*104729))
		r *= r
		sum += amp * weight * r
		all += amp
		weight = Clamp(r*1.9, 0, 1)
		x, y, amp = 1.63*x+1.18*y+5.3, -1.18*x+1.63*y+1.9, amp*0.48
	}
	return sum / all
}

// cracks is the distance to the nearest border between the cells of a jittered lattice, in cells, and the hash of the cell.
func cracks(x, y float64, seed uint64) (float64, uint64) {
	fx, fy := math.Floor(x), math.Floor(y)
	best, id := math.Inf(1), uint64(0)
	var near [2]float64
	point := func(i, j int64) ([2]float64, uint64) {
		h := hash2(int64(fx)+i, int64(fy)+j, seed)
		return [2]float64{float64(i) + 0.1 + 0.8*float64(h>>40&0xffff)/65535 - (x - fx), float64(j) + 0.1 + 0.8*float64(h>>16&0xffff)/65535 - (y - fy)}, h
	}
	for j := int64(-1); j <= 1; j++ {
		for i := int64(-1); i <= 1; i++ {
			p, h := point(i, j)
			if d := p[0]*p[0] + p[1]*p[1]; d < best {
				best, near, id = d, p, h
			}
		}
	}
	edge := math.Inf(1)
	for j := int64(-2); j <= 2; j++ {
		for i := int64(-2); i <= 2; i++ {
			p, h := point(i, j)
			dx, dy := p[0]-near[0], p[1]-near[1]
			if l := math.Hypot(dx, dy); h != id && l > 1e-9 {
				edge = min(edge, ((p[0]+near[0])*dx+(p[1]+near[1])*dy)/(2*l))
			}
		}
	}
	return edge, id
}

// tone is a hash as a number from -1 to 1.
func tone(h uint64) float64 { return float64(h&0xffff)/32767.5 - 1 }

// rows runs f for every row from 0 up to n on all processors. Rows only write what is theirs, so the result does not depend on their order.
func rows(n int, f func(y int)) {
	var wg sync.WaitGroup
	next := make(chan int, n)
	for y := range n {
		next <- y
	}
	close(next)
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for y := range next {
				f(y)
			}
		})
	}
	wg.Wait()
}

// noise3 is value noise from -1 to 1 with cells of size 1.
func noise3(p Vec, seed uint64) float64 {
	var i [3]int64
	var t [3]float64
	for k := range 3 {
		f := math.Floor(p[k])
		i[k], t[k] = int64(f), p[k]-f
		t[k] = t[k] * t[k] * t[k] * (t[k]*(t[k]*6-15) + 10)
	}
	sum := 0.0
	for c := range int64(8) {
		x, y, z := c&1, c>>1&1, c>>2
		w := 1.0
		for k, o := range [3]int64{x, y, z} {
			if o == 1 {
				w *= t[k]
			} else {
				w *= 1 - t[k]
			}
		}
		sum += w * tone(hash2(i[0]+x, i[1]+y+(i[2]+z)*7349, seed)>>20)
	}
	return sum
}

// fbm3 sums octaves of noise3.
func fbm3(p Vec, octaves int, seed uint64) float64 {
	sum, amp, all := 0.0, 1.0, 0.0
	for o := range octaves {
		sum += amp * noise3(p, seed+uint64(o)*7919)
		all += amp
		p, amp = Scale(p, 2.03), amp/2
	}
	return sum / all
}

// Rows calls f for every whole number below n, many at a time.
func Rows(n int, f func(y int)) { rows(n, f) }
