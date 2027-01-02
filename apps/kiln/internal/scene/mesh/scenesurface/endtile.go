package scenesurface

import (
	"context"
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// endTexels is the side of a tile of cut wood when Options.Size says none.
const endTexels = 512

// The share of a log that is wood, the rest being bark, and how many rings it shows, however thick it is.
const (
	barked   = 0.9
	logRings = 28
)

// endSpot is a point of cut wood: its linear colour, its height and how rough it is.
type endSpot struct {
	c             vec
	height, rough float64
}

// grained paints cut wood at a point.
type grained struct{ seed uint64 }

func (g grained) noise(u, v float64, px, py, octaves int, k uint64) float64 {
	return sceneproctex.PeriodicFBMAniso(u, v, px, py, octaves, g.seed+k*0x9e3779b97f4a7c15)
}

func (g grained) hash(i, k int) float64 {
	return sceneproctex.Hash2D(i, k, g.seed^0x51ed270b)
}

// ring is how dark the year's ring is q rings from the pith: pale where the wood grew in spring, then ever darker up to a sharp edge.
func (g grained) ring(q float64) float64 {
	i := math.Floor(q)
	t := q - i
	return ease(0.3, 0.9, t) * (1 - ease(0.92, 1, t)) * (0.55 + 0.45*g.hash(int(i), 7))
}

// crack is how deep a point lies in one of n radial cracks, which wander outwards from the pith and close before the edge; d is the distance from the pith, a the bearing and wide their width, all as shares of the log, and thin the least that can be drawn.
func (g grained) crack(d, a float64, n int, wide, thin float64) float64 {
	deep := 0.0
	for i := range n {
		at := (float64(i) + 0.7*g.hash(i, 11)) / float64(n) * 2 * math.Pi
		from, to := 0.02+0.38*g.hash(i, 12), 0.5+0.3*g.hash(i, 13)
		w := wide * (0.35 + 0.4*g.hash(i, 14))
		if i == 0 {
			// One of them goes from the middle to the bark.
			from, to, w = 0, 0.97*barked, wide
		}
		if d < from || d > to {
			continue
		}
		turn := math.Remainder(a-at-0.28*(g.noise(d, float64(i)*0.13, 4, 8, 3, 15)-0.5), 2*math.Pi)
		if math.Abs(turn) > 1 {
			continue
		}
		along := (d - from) / (to - from)
		w *= 0.25 + 0.75*along
		if i > 0 {
			w *= 1 - ease(0.75, 1, along)
		}
		deep = max(deep, (1-ease(0.5*w, max(w, 0.5*w+thin), d*math.Abs(math.Sin(turn))))*min(1, 2*w/thin))
	}
	return deep
}

// log is the end of a trunk whose bark has the colour bark, at the place (u, v) of its tile.
func (g grained) log(u, v, texel float64, bark vec) endSpot {
	x, y := (u-0.5)/rim, (v-0.5)/rim
	d, a := math.Hypot(x, y), math.Atan2(y, x)
	// The rings are no circles, but follow the outline at the bark.
	r := d + 0.13*(g.noise(u, v, 3, 3, 2, 1)-0.5)*4*d*max(0, 1-d)
	q := r/barked*logRings + 1.5*(g.noise(0.5*r, 0.3, 14, 2, 2, 2)-0.5)
	line := g.ring(q)
	// Heartwood, and the pale sapwood round it.
	heart, sap := vec{0.38, 0.215, 0.105}, vec{0.60, 0.42, 0.245}
	s := ease(0.55, 0.68, r+0.05*(g.noise(u, v, 7, 7, 2, 3)-0.5))
	fine := g.noise(u, v, 110, 110, 2, 4) - 0.5
	tone := (1 - 0.5*line) * (1 + 0.5*(g.noise(u, v, 4, 4, 3, 5)-0.5)) * (1 + 0.45*fine)
	// Rays run out from the pith between the cracks.
	tone *= 1 + 0.3*(g.noise(a/(2*math.Pi)+0.5, d, 150, 3, 2, 6)-0.5)*ease(0.05, 0.2, d)
	var out endSpot
	for k := range out.c {
		out.c[k] = (heart[k] + (sap[k]-heart[k])*s) * tone
		// The latewood is redder than the spring's.
		out.c[k] *= 1 - 0.14*line*float64(k)
	}
	out.height, out.rough = -0.12*line+0.25*fine, 0.86
	deep := max(g.crack(d, a, 7, 0.02, 2*texel), 0.8*(1-ease(0.006, 0.02, d)))
	edge := barked + 0.035*(g.noise(u, v, 22, 22, 3, 8)-0.5)
	in := ease(edge-0.012, edge+0.004, d)
	deep *= 1 - in
	for k := range out.c {
		out.c[k] *= 1 - deep*(0.82+0.04*float64(k))
	}
	out.height -= 1.1 * deep
	// The bast under the bark is a dark line.
	bast := ease(edge-0.03, edge-0.005, d) * (1 - in)
	rough := g.noise(u, v, 36, 36, 4, 9)
	for k := range out.c {
		out.c[k] *= 1 - 0.45*bast
		out.c[k] += (bark[k]*(0.35+1.3*rough) - out.c[k]) * in
	}
	out.height += (0.9*rough - 0.2 - out.height) * in
	out.rough += (0.95 - out.rough) * in
	return out
}

// sawn is the end of a beam whose pith lies at the middle of the tile, with cracks unless it is sound.
func (g grained) sawn(u, v, texel float64, sound bool) endSpot {
	x, y := 2*(u-0.5), 2*(v-0.5)
	d, a := math.Hypot(x, y), math.Atan2(y, x)
	r := d + 0.1*(g.noise(u, v, 3, 3, 2, 21)-0.5)*min(1, 3*d)
	line := g.ring(r*42 + 2.4*(g.noise(0.5*r, 0.3, 26, 2, 2, 22)-0.5))
	fine := g.noise(u, v, 128, 128, 2, 23) - 0.5
	tone := (1 - 0.5*line) * (1 + 0.5*(g.noise(u, v, 6, 6, 3, 24)-0.5)) * (1 + 0.5*fine)
	tone *= 1 + 0.3*(g.noise(a/(2*math.Pi)+0.5, d, 190, 4, 2, 25)-0.5)*ease(0.05, 0.2, d)
	saw := g.noise(u, v, 2, 90, 2, 26) - 0.5
	tone *= 1 + 0.3*saw
	deep := 0.0
	if !sound {
		deep = g.crack(d, a, 9, 0.012, 3*texel)
	}
	return cutSpot(tone, line, fine, saw, deep)
}

// boards is the end of a row of boards, whose seams lie where the tile of planks has them.
func (g grained) boards(u, v, texel float64) endSpot {
	const n = tileBoards
	i := math.Floor(u * n)
	x := u*n - i
	side := 1.0
	if g.hash(int(i), 31) < 0.5 {
		side = -1
	}
	cx, cy := 0.5+0.7*(g.hash(int(i), 32)-0.5), 0.5+side*(0.02+0.07*g.hash(int(i), 33))
	d := math.Hypot((x-cx)/n, v-cy)
	line := g.ring(d*130 + 2*(g.noise(u, v, 24, 24, 2, 34)-0.5))
	fine := g.noise(u, v, 128, 128, 2, 35) - 0.5
	tone := (1 - 0.5*line) * (0.82 + 0.3*g.hash(int(i), 36)) * (1 + 0.5*fine)
	saw := g.noise(u, v, 3, 90, 2, 37) - 0.5
	s := cutSpot(tone*(1+0.3*saw), line, fine, saw, 0)
	gap := 1 - ease(0.01, 0.01+max(0.02, n*texel), min(math.Abs(x-tileSeam), x+1-tileSeam))
	for k := range s.c {
		s.c[k] *= 1 - 0.85*gap
	}
	s.height -= gap
	return s
}

// cutSpot is a point of bare cut wood in tones that multiply the wood's own colour.
func cutSpot(tone, line, fine, saw, deep float64) endSpot {
	var s endSpot
	for k, c := range (vec{0.86, 0.82, 0.77}) {
		s.c[k] = c * tone * (1 - 0.1*line*float64(k)) * (1 - 0.8*deep)
	}
	s.height, s.rough = -0.12*line+0.25*fine+0.3*saw-deep, 0.9
	return s
}

// drawEnd draws the tile of a surface of cut wood.
func drawEnd(ctx context.Context, key tileKey, o Options) (*tile, error) {
	n := o.Size
	if n <= 0 {
		n = endTexels
	}
	g := grained{uint64(o.Seed) + 0x6a09e667}
	bark := vec{float64(key.base[0]), float64(key.base[1]), float64(key.base[2])}
	box := image.Rect(0, 0, n, n)
	colour, normal, orm := image.NewNRGBA(box), image.NewNRGBA(box), image.NewNRGBA(box)
	height := make([]float64, n*n)
	b8 := func(v float64) uint8 { return uint8(math.Round(255 * min(1, max(0, v)))) }
	if err := scenesculpt.ParallelCtx(ctx, n, func(y int) {
		for x := range n {
			u, v, texel := (float64(x)+0.5)/float64(n), (float64(y)+0.5)/float64(n), 1/float64(n)
			var s endSpot
			switch key.surface {
			case logEnd:
				s = g.log(u, v, texel, bark)
			case sawnEnd, soundEnd:
				s = g.sawn(u, v, texel, key.surface == soundEnd)
			default:
				s = g.boards(u, v, texel)
			}
			i := 4 * (y*n + x)
			for k := range 3 {
				colour.Pix[i+k] = b8(toSRGB(s.c[k]))
			}
			height[y*n+x] = s.height
			orm.Pix[i], orm.Pix[i+1], orm.Pix[i+2] = b8(1-0.5*max(0, -s.height-0.2)), b8(s.rough), 255
			colour.Pix[i+3], normal.Pix[i+3], orm.Pix[i+3] = 255, 255, 255
		}
	}); err != nil {
		return nil, err
	}
	rough := 0.0
	for i := 1; i < len(orm.Pix); i += 4 {
		rough += float64(orm.Pix[i]) / 255
	}
	steep := 0.8 * float64(n) / endTexels
	for y := range n {
		for x := range n {
			at := func(x, y int) float64 { return height[(y+n)%n*n+(x+n)%n] }
			// V points down the image and the map's green up it.
			d := unit(vec{-steep * (at(x+1, y) - at(x-1, y)), steep * (at(x, y+1) - at(x, y-1)), 1})
			i := 4 * (y*n + x)
			for k := range 3 {
				normal.Pix[i+k] = b8(0.5 + 0.5*d[k])
			}
		}
	}
	fade(orm.Pix, o.Strength)
	fade(colour.Pix, o.Strength)
	tex := func(kind string, img image.Image) *scenemodel.Texture {
		return &scenemodel.Texture{Name: string(key.surface) + "_" + kind, Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	t := &tile{color: tex("baseColor", colour), normal: tex("normal", normal), orm: tex("orm", orm), mean: meanColour(colour.Pix), roughness: rough / float64(n*n), strength: float32(o.Strength), own: key.surface == logEnd}
	if !t.own {
		t.dim = 0.3
	}
	return t, nil
}
