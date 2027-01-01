package landscape

import (
	"math"
	"runtime"
	"sync"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// The factors hash2 spreads a lattice point's coordinates and a seed by.
const (
	hashX    = 0x9e3779b97f4a7c15
	hashY    = 0xc2b2ae3d27d4eb4f
	hashSeed = 0x165667b19e3779f9
)

// hash2 is the hash of a lattice point.
func hash2(x, y int64, seed uint64) uint64 {
	return mixed(uint64(x)*hashX ^ uint64(y)*hashY ^ seed*hashSeed)
}

// mixed spreads the bits of h.
func mixed(h uint64) uint64 {
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	return h ^ h>>32
}

// slopes are the eight directions of gradient noise.
var slopes = [8][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {0.7071, 0.7071}, {-0.7071, 0.7071}, {0.7071, -0.7071}, {-0.7071, -0.7071}}

// noise2 is gradient noise from about -1 to 1 with cells of size 1. Every texel of a ground, a distance and a sky takes dozens of them, so its four corners are written out and share the products of their hashes.
func noise2(x, y float64, seed uint64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	x, y = x-fx, y-fy
	x1, y1 := x-1, y-1
	hx, hy := uint64(int64(fx))*hashX, uint64(int64(fy))*hashY
	hx1, hy1 := hx+hashX, hy+hashY
	hy, hy1 = hy^seed*hashSeed, hy1^seed*hashSeed
	a, b := &slopes[mixed(hx^hy)>>61], &slopes[mixed(hx1^hy)>>61]
	c, d := &slopes[mixed(hx^hy1)>>61], &slopes[mixed(hx1^hy1)>>61]
	u, v := x*x*x*(x*(x*6-15)+10), y*y*y*(y*(y*6-15)+10)
	// Rounding one product of each sum tells arm64, which fuses a product with a sum, which one to fuse. Flat ground turns a difference in the last bit into another texel.
	return 1.45 * Mix(Mix(float64(a[0]*x)+a[1]*y, float64(b[0]*x1)+b[1]*y, u), Mix(c[0]*x+float64(c[1]*y1), d[0]*x1+float64(d[1]*y1), u), v)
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
	x, y = x-fx, y-fy
	point := func(i, j int64) ([2]float64, uint64) {
		h := hash2(int64(fx)+i, int64(fy)+j, seed)
		return [2]float64{float64(i) + 0.1 + 0.8*float64(h>>40&0xffff)/65535 - x, float64(j) + 0.1 + 0.8*float64(h>>16&0xffff)/65535 - y}, h
	}
	var pts [9][2]float64
	best, near := math.Inf(1), 0
	var ids [9]uint64
	for n := range pts {
		p, h := point(int64(n%3)-1, int64(n/3)-1)
		pts[n], ids[n] = p, h
		if d := p[0]*p[0] + float64(p[1]*p[1]); d < best {
			best, near = d, n
		}
	}
	at, id := pts[near], ids[near]
	edge := math.Inf(1)
	see := func(p [2]float64, h uint64) {
		dx, dy := p[0]-at[0], p[1]-at[1]
		// A border that lies farther than the nearest so far, by more than rounding, needs no root.
		if far := p[0]*p[0] + p[1]*p[1] - best; far > 0 && far*far > 4*edge*edge*(dx*dx+dy*dy)*(1+1e-9) {
			return
		}
		if l := math.Hypot(dx, dy); h != id && l > 1e-9 {
			edge = min(edge, (float64((p[0]+at[0])*dx)+(p[1]+at[1])*dy)/(2*l))
		}
	}
	for n := range pts {
		see(pts[n], ids[n])
	}
	// The border towards a point lies at least half as far away as the point is farther than the nearest, so the outer ring of the 25 points around is read only on the sides where it can matter.
	reach := math.Sqrt(best) + 2*edge + 1e-9
	left, right, top, bottom := x+1.1 < reach, 2.1-x < reach, y+1.1 < reach, 2.1-y < reach
	if left || right || top || bottom {
		for j := int64(-2); j <= 2; j++ {
			for i := int64(-2); i <= 2; i++ {
				if i == -2 && left || i == 2 && right || j == -2 && top || j == 2 && bottom {
					see(point(i, j))
				}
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
	hx := uint64(i[0]) * hashX
	hx1 := hx + hashX
	sx, sy, sz := 1-t[0], 1-t[1], 1-t[2]
	sum := 0.0
	for z, wz := range [2]float64{sz, t[2]} {
		for y, wy := range [2]float64{sy, t[1]} {
			hy := uint64(i[1]+int64(y)+(i[2]+int64(z))*7349)*hashY ^ seed*hashSeed
			sum += sx * wy * wz * tone(mixed(hx^hy)>>20)
			sum += t[0] * wy * wz * tone(mixed(hx1^hy)>>20)
		}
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
