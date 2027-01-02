package furcoat

import (
	"image"
	"image/color"
	"math"
	"slices"
)

const (
	// lockVariants is how many different locks the texture of the cards holds side by side, the last lockWisps of them loose ones of few strands, lockStrands how many strands the others have unless the density says otherwise, and lockTexels and lockLength its size in texels.
	lockVariants = 8
	lockWisps    = 2
	lockStrands  = 130
	lockTexels   = 256
	lockLength   = 1024
	mostStrands  = 180
	leastStrands = 20
	// lockFill is half the width of the card in radii of the lock it shows, and lockFinest how many places across a texel are looked at.
	lockFill   = 1.3
	lockFinest = 2
	// lockDeep is how much light the strands at the back of a lock get.
	lockDeep = 0.58
	// lockPull is how much of the way to its tuft a strand goes: closed all the way, tufts are feathers.
	lockPull = 0.7
	// combed is how much less the strands of a mane, a tail or a beard close into tips, and combedDeep lockDeep for them.
	combed     = 0.25
	combedDeep = 0.7
	// combedStrands is how many strands their locks have at least, and combedThick half their width at the most.
	combedStrands = 240
	combedThick   = 0.008
	// lockClosed is how wide a gap between two strands at the root of a lock is closed, as a share of the card.
	lockClosed = 0.05
	// lockStart is the share of a lock its strands start over: were they all to start at once, its root would be a straight cut.
	lockStart = 0.2
)

// lockMaps are the maps of the cards: the strands' brightness with their alpha, and their normals.
type lockMaps struct{ colour, normal image.Image }

// strand is one hair of a lock: where in its round section it grows and the tuft it joins, how long it is and where it starts, half its width, how far it strays, how readily it joins its tuft, how it waves on its own and with its tuft, and how bright and how warm it is. Lengths across are in radii of the lock.
type strand struct {
	x, z, tuftX, tuftZ float64
	long, from, half   float64
	stray, rate, pull  float64
	turn, sway         [2]float64
	bright, warm       float64
}

// at is where across the lock and how near the eye the strand is at share t of its own length, closing with the others of its tuft by pull.
func (s *strand) at(t, pull float64) (x, z float64) {
	g := min(pull*s.pull, 1) * ease((t-0.15)/0.8)
	wide := 1 + 0.25*math.Sin(math.Pi*min(1.3*t, 1))
	tight := 1 - 0.3*t
	w, both := 0.05*(0.3+t)+0.25*s.stray*math.Pow(t, 1.5), 0.12*t
	return s.x*wide*(1-g) + s.tuftX*tight*g + both*math.Sin(s.sway[0]+2.2*t) + w*math.Sin(s.turn[0]+3*s.rate*t), s.z*wide*(1-g) + s.tuftZ*tight*g + both*math.Sin(s.sway[1]+1.9*t) + w*math.Sin(s.turn[1]+2.3*s.rate*t)
}

// enclosed are the texels of the lock whose first column is from, in rows of row texels, that nothing covers and that are cut off from its tips and its sides, and near its start from that too.
func enclosed(cover []float32, from, row int) []int {
	const starts = lockLength / 10
	open := make([]bool, lockTexels*lockLength)
	var queue []int
	visit := func(x, y, end int) {
		if x < 0 || x >= lockTexels || y < 0 || y >= end || open[y*lockTexels+x] || cover[y*row+from+x] > 0.5 {
			return
		}
		open[y*lockTexels+x] = true
		queue = append(queue, y*lockTexels+x)
	}
	flood := func(end int) {
		for len(queue) > 0 {
			i := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			x, y := i%lockTexels, i/lockTexels
			visit(x-1, y, end)
			visit(x+1, y, end)
			visit(x, y-1, end)
			visit(x, y+1, end)
		}
	}
	for x := range lockTexels {
		visit(x, lockLength-1, lockLength)
	}
	for y := range lockLength {
		visit(0, y, lockLength)
		visit(lockTexels-1, y, lockLength)
	}
	flood(lockLength)
	for x := range lockTexels {
		visit(x, 0, starts)
	}
	flood(starts)
	var out []int
	for i, o := range open {
		if at := i/lockTexels*row + from + i%lockTexels; !o && cover[at] <= 0.5 {
			out = append(out, at)
		}
	}
	return out
}

// drawLocks draws the locks for a coat grown on h: round tufts of strands seen from the side, each strand in the shade of those before it, that close into a few tips of their own lengths. The paler the hair, 1 for white, the less darker strands are than others. Beside the strands the texels keep the colour of the nearest, so nothing else shows in the mips.
func drawLocks(h *hide, pale float64) lockMaps {
	o := h.o
	n := int(math.Round(min(max(h.width()/h.strand(), leastStrands), mostStrands)))
	thick := 0.014 * math.Sqrt(lockStrands/float64(n))
	// Shaggier hair closes into tighter tufts.
	pull, deep, round := lockPull*min(0.45+0.6*o.Clump, 0.95), lockDeep, 0.2
	if !h.body {
		// Combed hair lies strand by strand: it frays at its ends rather than close into points.
		pull, deep, round = combed*pull, combedDeep, 0.14
		n = max(n, combedStrands)
		thick = combedThick
	}
	const row = lockVariants * lockTexels
	colour := image.NewNRGBA(image.Rect(0, 0, row, lockLength))
	normal := image.NewNRGBA(image.Rect(0, 0, row/2, lockLength/2))
	const wide = lockTexels * lockFinest
	light := make([]float32, row*lockLength)
	warm, cover, across := make([]float32, len(light)), make([]float32, len(light)), make([]float32, len(light))
	for v := range lockVariants {
		hairs, loose := n, 0.07
		if v >= lockVariants-lockWisps {
			hairs, loose = n/3, 0.35
		}
		strands := drawStrands(hairs, 3+v%3, thick, loose, !h.body, func(i int, ch uint64) float64 {
			return unitFloat(mix(uint64(o.Seed)*0x9e3779b97f4a7c15 ^ mix(uint64(v*max(mostStrands, n)+i)+ch<<32)))
		})
		type cut struct{ x, half, shade float64 }
		cuts := make([]cut, hairs)
		var near [wide]int
		var off, height [wide]float64
		for y := range lockLength {
			t := (float64(y) + 0.5) / lockLength
			for i := range near {
				near[i], height[i] = -1, math.Inf(-1)
			}
			for i := range strands {
				s := &strands[i]
				u, bright := t/s.long, s.bright
				if !h.body {
					// Dark strands show among light ones in brown hair, and not at all in white hair.
					bright = math.Pow(bright, 2-pale)
				}
				x, z := s.at(min(u, 1), pull)
				cuts[i] = cut{x: x, shade: (deep + (1-deep)*ease((z+0.9)/1.5)) * bright}
				if u >= 1 || t <= s.from {
					continue
				}
				taper := 1 - 0.6*math.Pow(u, 2.5)
				if !h.body {
					// A hair is as thick at its end as at its root.
					taper = min(1, 8*(1-u))
				}
				half := max(s.half*taper*min(0.3+(t-s.from)/0.05, 1), 0.35*lockFill/lockTexels)
				at := func(x float64) float64 { return (x/lockFill+1)/2*wide - 0.5 }
				for k := max(int(math.Ceil(at(x-half))), 0); k <= min(int(math.Floor(at(x+half))), wide-1); k++ {
					d := (((float64(k)+0.5)/wide*2-1)*lockFill - x) / half
					if z := z + half*math.Sqrt(max(1-d*d, 0)); z > height[k] {
						near[k], off[k], height[k] = i, d, z
					}
				}
			}
			// Through the narrow gaps between its strands a lock shows more of its own, not what lies under it: so thin a piece of hair would be black there.
			closed := int(lockClosed * wide * min(t/0.1, 1) * max(1-t/0.75, 0))
			if v >= lockVariants-lockWisps {
				closed = 0
			}
			inner := 0
			if !h.body {
				inner = wide / 4
			}
			for k, last := inner, -1; k < wide-inner; k++ {
				if near[k] < 0 {
					continue
				}
				if gap := k - last - 1; last >= 0 && gap > 0 && gap <= closed {
					for j := last + 1; j < k; j++ {
						near[j], off[j] = near[last], 1.2
						if j-last > k-j {
							near[j], off[j] = near[k], -1.2
						}
					}
				}
				last = k
			}
			for x := range lockTexels {
				at := y*row + v*lockTexels + x
				for k := x * lockFinest; k < (x+1)*lockFinest; k++ {
					i, share := near[k], 1-round*off[k]*off[k]
					if i >= 0 {
						cover[at] += 1.0 / lockFinest
						across[at] += float32(off[k] / lockFinest)
					} else {
						i, share = 0, 0.8
						u := ((float64(k)+0.5)/wide*2 - 1) * lockFill
						for j := range cuts {
							if math.Abs(cuts[j].x-u) < math.Abs(cuts[i].x-u) {
								i = j
							}
						}
					}
					light[at] += float32(cuts[i].shade * share / lockFinest)
					warm[at] += float32(strands[i].warm / lockFinest)
				}
			}
		}
	}
	// What strands that cross close off is a hole in the lock, black against the deep of the coat: it shows more strands farther in.
	for v := range lockVariants - lockWisps {
		for _, i := range enclosed(cover, v*lockTexels, row) {
			if x := i%row - v*lockTexels; h.body || x > lockTexels/4 && x < lockTexels*3/4 {
				cover[i], light[i] = 1, 0.75*light[i]
			}
		}
	}
	// The brightest strands are white, but for the few that stand out of them.
	var lit []float32
	for i := 0; i < len(light); i += 7 {
		if cover[i] > 0.5 {
			lit = append(lit, light[i])
		}
	}
	slices.Sort(lit)
	top := 1.0
	if len(lit) > 0 {
		top = float64(lit[len(lit)*98/100])
	}
	tint := func(v float64) byte { return byte(math.Round(255 * encode(min(v, 1)))) }
	for i := range light {
		// Light that has gone deeper into a lock has taken on more of its colour.
		b := 1 - (1-min(float64(light[i])/top, 1))*(1-0.5*math.Sqrt(pale))
		w := float64(warm[i]) * (1 - pale)
		if !h.body {
			w *= 1.6
		}
		colour.SetNRGBA(i%row, i/row, color.NRGBA{R: tint(b * (1 + w)), G: tint(math.Pow(b, 1.1)), B: tint(math.Pow(b, 1.35) * (1 - 1.3*w)), A: byte(math.Round(255 * float64(min(cover[i], 1))))})
	}
	for y := range lockLength / 2 {
		for x := range row / 2 {
			sum := 0.0
			for k := range 4 {
				sum += float64(across[(2*y+k/2)*row+2*x+k%2]) / 4
			}
			nx := 0.3 * min(max(sum, -1), 1)
			normal.SetNRGBA(x, y, color.NRGBA{R: byte(math.Round(127.5 + 127.5*nx)), G: 128, B: byte(math.Round(127.5 + 127.5*math.Sqrt(1-nx*nx))), A: 255})
		}
	}
	return lockMaps{colour, normal}
}

// drawStrands are the n strands of a lock of so many tufts, half as wide as thick, a share of them straying. Combed ones lie denser in the middle of the lock than at its edges, so that it has no outline, and end each at a length of its own.
func drawStrands(n, tufts int, thick, share float64, combed bool, rnd func(i int, ch uint64) float64) []strand {
	round := func(i int, ch uint64) (x, z float64) {
		a, r := 2*math.Pi*rnd(i, ch), math.Sqrt(rnd(i, ch+1))
		return r * math.Cos(a), r * math.Sin(a)
	}
	bell := func(i int, ch uint64) float64 {
		return 2 * (rnd(i, ch) + rnd(i, ch+1) + rnd(i, ch+2) - 1.5)
	}
	out := make([]strand, n)
	for i := range out {
		s := &out[i]
		s.x, s.z = round(i, 1)
		tuft := min(int(rnd(i, 3)*float64(tufts)), tufts-1)
		s.tuftX, s.tuftZ = round(tuft, 4)
		s.tuftX, s.tuftZ = 0.65*s.tuftX, 0.65*s.tuftZ
		s.sway = [2]float64{2 * math.Pi * rnd(tuft, 20), 2 * math.Pi * rnd(tuft, 21)}
		// Those at the edges end first, which gives the lock its point.
		s.long = (1 - 0.45*math.Pow(rnd(i, 6), 1.4)) * (1 - 0.22*s.x*s.x)
		s.pull = 0.6 + 0.5*rnd(i, 22)
		s.from = lockStart * math.Pow(rnd(i, 7), 1.3)
		// A few thick ones among many fine ones still show as hair from afar.
		s.half = thick * (0.55 + 1.9*math.Pow(rnd(i, 8), 2.5))
		if rnd(i, 9) < share {
			s.stray = 0.6 + rnd(i, 10)
		}
		s.rate = 2 + 4*rnd(i, 11)
		s.turn = [2]float64{2 * math.Pi * rnd(i, 12), 2 * math.Pi * rnd(i, 13)}
		s.bright, s.warm = math.Exp(0.18*bell(i, 14)), 0.1*bell(i, 17)
		if combed {
			a, r := 2*math.Pi*rnd(i, 1), 1.1*math.Pow(rnd(i, 2), 0.95)
			s.x, s.z = r*math.Cos(a), r*math.Sin(a)
			s.long = 1 - 0.6*rnd(i, 6)
			s.half = thick * (0.8 + 0.6*rnd(i, 8))
			s.bright = math.Exp(0.14 * bell(i, 14))
		}
	}
	return out
}

// ease runs smoothly from 0 to 1.
func ease(t float64) float64 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
}

// encode is the sRGB value of a linear one.
func encode(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
