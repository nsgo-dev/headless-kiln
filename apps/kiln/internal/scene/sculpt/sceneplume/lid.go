package sceneplume

import (
	"math"
	"sync"
)

// lid is a folded wing as the plumage that goes over its edges feels it: how high it stands over the body at each place of its sheet, without the steps between its feathers, falling to nothing a little way outside its outline. It is made when first asked for.
type lid struct {
	once sync.Once
	high []float64
}

// The cells of a lid, in shares of the length of the spread wing: how large they are, where they begin across the wing and along it, and how many there are.
const (
	lidCell            = .012
	lidAcross, lidBack = -.2, -.2
	lidNX, lidNY       = 48, 90
)

// over is how high the wing p stands over the body at q.
func (d *lid) over(p *Plumage, q Vec) float64 {
	d.once.Do(func() { d.fill(p) })
	c := lidCell * p.fold.l
	v := sub(q, p.lies.org)
	x, y := dot(v, p.lies.a)/c-lidAcross/lidCell-.5, dot(v, p.lies.b)/c-lidBack/lidCell-.5
	i, j := int(math.Floor(x)), int(math.Floor(y))
	if i < 0 || j < 0 || i+1 >= lidNX || j+1 >= lidNY {
		return 0
	}
	x, y = x-float64(i), y-float64(j)
	at := j*lidNX + i
	return lerp(lerp(d.high[at], d.high[at+1], x), lerp(d.high[at+lidNX], d.high[at+lidNX+1], x), y)
}

func (d *lid) fill(p *Plumage) {
	c, sh := lidCell*p.fold.l, p.lies
	high := make([]float64, lidNX*lidNY)
	for t := 0; t+2 < len(p.mesh.idx); t += 3 {
		var q [3]Vec
		for k := range q {
			v := sub(p.mesh.pos[p.mesh.idx[t+k]], sh.org)
			a, b := dot(v, sh.a), dot(v, sh.b)
			q[k] = Vec{a/c - lidAcross/lidCell, b/c - lidBack/lidCell, dot(v, sh.n) - sh.body(a, b)}
		}
		n := 1 + int(2*max(norm(sub(q[1], q[0])), norm(sub(q[2], q[0])), norm(sub(q[2], q[1]))))
		for u := range n + 1 {
			for w := range n + 1 - u {
				s, r := float64(u)/float64(n), float64(w)/float64(n)
				at := add(q[0], add(mul(sub(q[1], q[0]), s), mul(sub(q[2], q[0]), r)))
				i, j := int(math.Floor(at[0])), int(math.Floor(at[1]))
				if i >= 0 && j >= 0 && i < lidNX && j < lidNY {
					high[j*lidNX+i] = max(high[j*lidNX+i], at[2])
				}
			}
		}
	}
	// round calls f with every cell and the cells round it.
	round := func(f func(at int, near []int)) {
		for j := range lidNY {
			for i := range lidNX {
				var near []int
				for y := max(j-1, 0); y <= min(j+1, lidNY-1); y++ {
					for x := max(i-1, 0); x <= min(i+1, lidNX-1); x++ {
						near = append(near, y*lidNX+x)
					}
				}
				f(j*lidNX+i, near)
			}
		}
	}
	// A feather over the edge of the wing clears the highest place beside it.
	was := append([]float64(nil), high...)
	round(func(at int, near []int) {
		for _, k := range near {
			high[at] = max(high[at], was[k])
		}
	})
	for range 2 {
		was := append([]float64(nil), high...)
		round(func(at int, near []int) {
			sum := 0.0
			for _, k := range near {
				sum += was[k]
			}
			high[at] = sum / float64(len(near))
		})
	}
	d.high = high
}
