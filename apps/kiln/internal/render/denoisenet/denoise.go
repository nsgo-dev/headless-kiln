package denoisenet

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// colorFloor is added to the colors light is divided by, so that black surfaces do not blow up its noise.
const colorFloor = 0.02

func luminance(c math3d.Vec3) float32 {
	return c.X*0.2126 + c.Y*0.7152 + c.Z*0.0722
}

func padded(n int) int {
	return (n + multiple - 1) / multiple * multiple
}

// scales are the two numbers a picture is judged by as a whole.
type scales struct {
	// exposure is the factor that brings the picture to the brightness the network was trained at, and far the mean distance of what it shows.
	exposure, far float32
}

func (g *Guides) scales() scales {
	sum, far, hits := 0.0, 0.0, 0
	for i, d := range g.Diffuse {
		sum += math.Sqrt(float64(max(luminance(d.Add(g.Rest[i])), 0)))
		if g.Distance[i] > 0 {
			far += float64(g.Distance[i])
			hits++
		}
	}
	m := sum / float64(max(len(g.Diffuse), 1))
	return scales{exposure: float32(0.2 / max(m*m, 1e-8)), far: float32(max(far/float64(max(hits, 1)), 1e-6))}
}

// tile is a part of a picture the network works on at once. Its sides are multiples of what the network needs, and it may reach over the picture's right and bottom edges, whose pixels go on there.
type tile struct {
	g          *Guides
	x, y, w, h int
}

// at is the index of the picture's pixel at x, y of the tile.
func (t *tile) at(x, y int) int {
	return min(max(t.y+y, 0), t.g.H-1)*t.g.W + min(max(t.x+x, 0), t.g.W-1)
}

// light returns the light of both lobes at the network's brightness without the colors it is tinted by, and those colors.
func (g *Guides) light(i int, k float32) (d, r, da, ra math3d.Vec3) {
	floor := math3d.Vec3{X: colorFloor, Y: colorFloor, Z: colorFloor}
	da, ra = g.Albedo[i].Add(floor), g.Reflectance[i].Add(floor)
	a, b := g.Diffuse[i], g.Rest[i]
	d = math3d.Vec3{X: a.X * k / da.X, Y: a.Y * k / da.Y, Z: a.Z * k / da.Z}
	r = math3d.Vec3{X: b.X * k / ra.X, Y: b.Y * k / ra.Y, Z: b.Z * k / ra.Z}
	return d, r, da, ra
}

// features returns what the network reads of pixel i, whose light is d, r, da and ra.
func (g *Guides) features(i int, s scales, d, r, da, ra math3d.Vec3) [guideChannels]float32 {
	a, b, n := g.Albedo[i], g.Reflectance[i], g.Normal[i]
	return [guideChannels]float32{
		log1p(d.X), log1p(d.Y), log1p(d.Z), log1p(r.X), log1p(r.Y), log1p(r.Z),
		log1p(4 * g.DiffuseDev[i] * s.exposure / luminance(da)), log1p(4 * g.RestDev[i] * s.exposure / luminance(ra)),
		a.X, a.Y, a.Z, b.X, b.Y, b.Z, n.X, n.Y, n.Z,
		g.Distance[i] / (g.Distance[i] + s.far), g.Coverage[i],
	}
}

// inputs returns the light of both lobes and what the network reads.
func (t *tile) inputs(mem *scratch, s scales) (diffuse, rest, in *tensor) {
	diffuse, rest, in = mem.tensor(3, t.w, t.h), mem.tensor(3, t.w, t.h), mem.tensor(guideChannels, t.w, t.h)
	parallel(t.h, func(y int) {
		var rows [guideChannels][]float32
		for c := range rows {
			rows[c] = in.row(c, y)[1:]
		}
		var ds, rs [3][]float32
		for c := range 3 {
			ds[c], rs[c] = diffuse.row(c, y)[1:], rest.row(c, y)[1:]
		}
		for x := range t.w {
			i := t.at(x, y)
			d, r, da, ra := t.g.light(i, s.exposure)
			ds[0][x], ds[1][x], ds[2][x] = d.X, d.Y, d.Z
			rs[0][x], rs[1][x], rs[2][x] = r.X, r.Y, r.Z
			for c, v := range t.g.features(i, s, d, r, da, ra) {
				rows[c][x] = v
			}
		}
	})
	return diffuse, rest, in
}

func log1p(x float32) float32 {
	return float32(math.Log1p(float64(x)))
}

// tilePixels bounds the memory a large picture takes: one with more pixels, 1920x1080 just fitting, is cut into tiles of as many. Each sees tileMargin pixels more on every side than it shows, about as far as light spreads in the filter.
const (
	tilePixels = 1 << 21
	tileMargin = 128
)

// Denoise returns the picture g holds without its noise. The same guides give the same picture on every machine of a GOARCH.
func Denoise(g *Guides) []math3d.Vec3 {
	f := newTileFilter()
	defer f.close()
	pix, _ := g.denoise(tilePixels, f.filter)
	return pix
}

// tileFilter runs the network on the tiles of a picture, one after another.
type tileFilter struct {
	mem *scratch
	// last holds the light of the tile before.
	last []*tensor
}

func newTileFilter() *tileFilter { return &tileFilter{mem: scratches.Get().(*scratch)} }

func (f *tileFilter) close() {
	f.mem.release(f.last...)
	f.mem.done()
}

// filter returns the filtered light of both lobes at each pixel of t, to be read before the next tile.
func (f *tileFilter) filter(t *tile, s scales) (func(x, y int) (d, r math3d.Vec3), error) {
	f.mem.release(f.last...)
	diffuse, rest, in := t.inputs(f.mem, s)
	outs := weights().run(f.mem, in)
	a, b := filterLobe(f.mem, diffuse, &outs, 0), filterLobe(f.mem, rest, &outs, 1)
	f.mem.release(outs[:]...)
	f.last = []*tensor{a, b}
	at := func(t *tensor, x, y int) math3d.Vec3 {
		return math3d.Vec3{X: t.row(0, y)[1+x], Y: t.row(1, y)[1+x], Z: t.row(2, y)[1+x]}
	}
	return func(x, y int) (d, r math3d.Vec3) { return at(a, x, y), at(b, x, y) }, nil
}

// denoise puts together the picture from the light of both lobes that filter returns for each of its tiles, which have pixels at most.
func (g *Guides) denoise(pixels int, filter func(t *tile, s scales) (func(x, y int) (d, r math3d.Vec3), error)) ([]math3d.Vec3, error) {
	s := g.scales()
	pix := make([]math3d.Vec3, g.W*g.H)
	w, h, margin := g.W, g.H, 0
	if padded(w)*padded(h) > pixels {
		margin = tileMargin
		w = max(int(math.Sqrt(float64(pixels)))/multiple*multiple-2*margin, multiple)
		h = w
	}
	for y0 := 0; y0 < g.H; y0 += h {
		for x0 := 0; x0 < g.W; x0 += w {
			// A tile ends where the picture does, as the network would otherwise see another edge than in the whole picture.
			t := &tile{g: g, x: max(x0-margin, 0), y: max(y0-margin, 0)}
			t.w, t.h = padded(min(x0+w+margin, g.W)-t.x), padded(min(y0+h+margin, g.H)-t.y)
			light, err := filter(t, s)
			if err != nil {
				return nil, err
			}
			parallel(min(h, g.H-y0), func(y int) {
				for x := range min(w, g.W-x0) {
					i := (y0+y)*g.W + x0 + x
					d, r := light(x0-t.x+x, y0-t.y+y)
					a, b := g.Albedo[i], g.Reflectance[i]
					join := func(d, a, r, b float32) float32 {
						return (max(d, 0)*(a+colorFloor) + max(r, 0)*(b+colorFloor)) / s.exposure
					}
					pix[i] = math3d.Vec3{X: join(d.X, a.X, r.X, b.X), Y: join(d.Y, a.Y, r.Y, b.Y), Z: join(d.Z, a.Z, r.Z, b.Z)}
				}
			})
		}
	}
	return pix, nil
}

// filterLobe filters the light x of one lobe with its kernels at every level and joins the levels from the coarsest up. It releases x.
func filterLobe(s *scratch, x *tensor, outs *[levels]*tensor, lobe int) *tensor {
	var filtered [levels]*tensor
	first := lobe * lobeOutputs
	for l, o := range outs {
		filtered[l] = applyKernels(s, x, o, first)
		fine := x
		if l+1 < levels {
			x = pooled(s, x, o, first+taps+1)
		}
		s.release(fine)
	}
	y := filtered[levels-1]
	for l := levels - 2; l >= 0; l-- {
		coarse := y
		y = joined(s, filtered[l], coarse, outs[l], first+taps)
		s.release(filtered[l], coarse)
	}
	return y
}

// applyKernels averages the 5x5 neighbors of each pixel of x, as far as there are any, with the softmax of the 25 planes of o from first on.
func applyKernels(s *scratch, x, o *tensor, first int) *tensor {
	out := s.tensor(x.c, x.w, x.h)
	parallel(x.h, func(y int) {
		best, total := make([]float32, x.w), make([]float32, x.w)
		for i := range best {
			best[i] = float32(math.Inf(-1))
		}
		each := func(f func(logits []float32, qy, dx, x0, x1 int)) {
			for t := range taps {
				dy, dx := t/5-2, t%5-2
				if qy := y + dy; qy >= 0 && qy < x.h {
					f(o.row(first+t, y)[1:], qy, dx, max(0, -dx), min(x.w, x.w-dx))
				}
			}
		}
		each(func(logits []float32, _, _, x0, x1 int) {
			for i := x0; i < x1; i++ {
				best[i] = max(best[i], logits[i])
			}
		})
		var dst [3][]float32
		for c := range dst {
			dst[c] = out.row(c, y)[1 : x.w+1]
			clear(dst[c])
		}
		each(func(logits []float32, qy, dx, x0, x1 int) {
			r, g, b := x.row(0, qy)[1:], x.row(1, qy)[1:], x.row(2, qy)[1:]
			for i := x0; i < x1; i++ {
				w := expBelow(logits[i] - best[i])
				total[i] += w
				dst[0][i] += r[i+dx] * w
				dst[1][i] += g[i+dx] * w
				dst[2][i] += b[i+dx] * w
			}
		})
		for i, t := range total {
			for c := range dst {
				dst[c][i] /= t
			}
		}
	})
	return out
}

// pooled halves x, each pixel weighing as much as plane trust of o says.
func pooled(s *scratch, x, o *tensor, trust int) *tensor {
	out := s.tensor(x.c, x.w/2, x.h/2)
	parallel(out.h, func(y int) {
		t0, t1 := o.row(trust, 2*y)[1:], o.row(trust, 2*y+1)[1:]
		for i := range out.w {
			var w [4]float32
			for j, v := range [4]float32{t0[2*i], t0[2*i+1], t1[2*i], t1[2*i+1]} {
				w[j] = sigmoid(v) + 1e-4
			}
			sum := w[0] + w[1] + w[2] + w[3]
			for c := range x.c {
				a, b := x.row(c, 2*y)[1:], x.row(c, 2*y+1)[1:]
				out.row(c, y)[1+i] = (a[2*i]*w[0] + a[2*i+1]*w[1] + b[2*i]*w[2] + b[2*i+1]*w[3]) / sum
			}
		}
	})
	return out
}

// joined replaces what fine holds of the size of coarse by coarse, as far as plane share of o says.
func joined(s *scratch, fine, coarse, o *tensor, share int) *tensor {
	// The difference of coarse and fine at the coarser size is what both terms of the sum have in common.
	diff := s.tensor(coarse.c, coarse.w, coarse.h)
	parallel(diff.h, func(y int) {
		for c := range diff.c {
			a, b, src, dst := fine.row(c, 2*y)[1:], fine.row(c, 2*y+1)[1:], coarse.row(c, y)[1:], diff.row(c, y)[1:]
			for i := range diff.w {
				dst[i] = src[i] - (a[2*i]+a[2*i+1]+b[2*i]+b[2*i+1])/4
			}
		}
	})
	out := s.tensor(fine.c, fine.w, fine.h)
	parallel(out.h, func(y int) {
		part := o.row(share, y)[1:]
		// Bilinear, the centers of the coarser pixels between those of the finer ones.
		near, far := y/2, y/2-1+y%2*2
		far = min(max(far, 0), diff.h-1)
		for c := range out.c {
			src, dst, a, b := fine.row(c, y)[1:], out.row(c, y)[1:], diff.row(c, near)[1:], diff.row(c, far)[1:]
			for i := range out.w {
				n, f := i/2, i/2-1+i%2*2
				f = min(max(f, 0), diff.w-1)
				dst[i] = src[i] + sigmoid(part[i])*((a[n]*0.75+a[f]*0.25)*0.75+(b[n]*0.75+b[f]*0.25)*0.25)
			}
		}
	})
	s.release(diff)
	return out
}
