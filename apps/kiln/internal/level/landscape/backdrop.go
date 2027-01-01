package landscape

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

const (
	backdropReach = 14.0 // how many times the level's half size the ground goes on for
	backdropRings = 96
)

// steps spreads the rows of the backdrop: on cliffs, which cover little ground, they lie closer together than on what is flat, so that neither the mesh nor its image is drawn out down a wall.
type steps struct {
	w, h int
	v    []float64 // w columns of h+1 rows: how far out each row lies, as ringScale takes it
}

func (l *Land) steps() *steps {
	const w, h = 512, 384
	rise := make([]float64, w*h)
	rows(w, func(i int) {
		a := float64(i) / w
		var last Vec
		for j := range h + 1 {
			x, z := l.ring(a, l.ringScale(float64(j)/h))
			p := Vec{x, l.Height(x, z), z}
			if j > 0 {
				rise[(j-1)*w+i] = min(math.Abs(p[1]-last[1])/max(math.Hypot(p[0]-last[0], p[2]-last[2]), 1e-6), 3)
			}
			last = p
		}
	})
	// Neighbouring columns must not part, so the slopes are smoothed first.
	const wide = 9
	soft := make([]float64, w*h)
	rows(h, func(j int) {
		sum := 0.0
		for k := -wide; k <= wide; k++ {
			sum += rise[j*w+(k+w)%w]
		}
		for i := range w {
			soft[j*w+i] = sum / (2*wide + 1)
			sum += rise[j*w+(i+wide+1)%w] - rise[j*w+(i-wide+w)%w]
		}
	})
	st := &steps{w: w, h: h, v: make([]float64, w*(h+1))}
	rows(w, func(i int) {
		var sum [h + 1]float64
		for j := range h {
			sum[j+1] = sum[j] + 1 + 1.6*soft[j*w+i]
		}
		k := 0
		for j := range h + 1 {
			want := sum[h] * float64(j) / h
			for k < h-1 && sum[k+1] < want {
				k++
			}
			st.v[j*w+i] = (float64(k) + Clamp((want-sum[k])/(sum[k+1]-sum[k]), 0, 1)) / h
		}
	})
	return st
}

// at is how far out the point lies that is s of the way along the column at a round the level, both from 0 to 1.
func (st *steps) at(a, s float64) float64 {
	x, y := (a-math.Floor(a))*float64(st.w), Clamp(s, 0, 1)*float64(st.h)
	i, j := int(x)%st.w, min(int(y), st.h-1)
	u, v := x-math.Floor(x), y-float64(j)
	n := (i + 1) % st.w
	return Mix(Mix(st.v[j*st.w+i], st.v[j*st.w+n], u), Mix(st.v[(j+1)*st.w+i], st.v[(j+1)*st.w+n], u), v)
}

// ring is a point on the border of the level, scaled outwards: a runs once round from 0 to 1 and f is the scale.
func (l *Land) ring(a, f float64) (x, z float64) {
	h, d := l.Size/2*f, l.Size/2*f
	if l.Aspect[0] > 0 && l.Aspect[1] > 0 {
		h, d = h*l.Aspect[0], d*l.Aspect[1]
	}
	a *= 4
	k := int(a) % 4
	t := 2*(a-math.Floor(a)) - 1
	switch k {
	case 0:
		return h * t, -d
	case 1:
		return h, d * t
	case 2:
		return -h * t, d
	}
	return -h, -d * t
}

// ringScale is how far out the ring lies that is v of the way to the furthest one.
func (l *Land) ringScale(v float64) float64 {
	if l.Reach > 0 {
		return math.Pow(l.Reach, v)
	}
	return math.Pow(backdropReach, v)
}

// Backdrop is the land around the level, from its very edge to the horizon. The level has n points along each side.
func (l *Land) Backdrop(name string, n int) (Object, error) {
	around := 4 * (n - 1)
	s := &surface{}
	pts := make([]Vec, (around+1)*(backdropRings+1))
	at := func(i, j int) int { return j*(around+1) + i }
	st := l.steps()
	// Under the edge of a given terrain lies one more row, so that no gap shows where the points of the two do not meet.
	row := func(j int) float64 {
		if l.Tuck > 0 {
			return float64(max(j-1, 0)) / (backdropRings - 1)
		}
		return float64(j) / backdropRings
	}
	rows(backdropRings+1, func(j int) {
		for i := range around + 1 {
			a := float64(i%around) / float64(around)
			x, z := l.ring(a, l.ringScale(st.at(a, row(j))))
			y := l.Height(x, z)
			if l.Tuck > 0 && j < 2 {
				if l.Surface != nil {
					if e := l.Surface(x*0.9999, z*0.9999); !math.IsNaN(e) {
						y = e
					}
				}
				y -= 0.01
			}
			if l.Tuck > 0 && j == 0 {
				x, z = l.ring(a, 1-l.Tuck)
				y = min(y, l.Height(x, z)) - 0.4*l.scale
			}
			pts[at(i, j)] = Vec{x, y, z}
		}
	})
	nrms := make([]Vec, len(pts))
	rows(backdropRings+1, func(j int) {
		for i := range around + 1 {
			p := pts[at(i, j)]
			e := max(0.4, 0.02*math.Hypot(p[0], p[2]))
			nrms[at(i, j)] = Unit(Vec{l.Height(p[0]-e, p[2]) - l.Height(p[0]+e, p[2]), 2 * e, l.Height(p[0], p[2]-e) - l.Height(p[0], p[2]+e)})
		}
	})
	for j := range backdropRings + 1 {
		for i := range around + 1 {
			// The columns of the image run the other way round, so that it is not mirrored on the ground.
			s.add(pts[at(i, j)], nrms[at(i, j)], 1-float64(i)/float64(around), row(j))
		}
	}
	for j := range backdropRings {
		for i := range around {
			a, b, c, d := uint32(at(i, j)), uint32(at(i+1, j)), uint32(at(i, j+1)), uint32(at(i+1, j+1))
			s.quad(a, b, d, c)
		}
	}
	m := render3d.Mesh{Positions: s.pos, Normals: s.nrm, UVs: s.uv, Indices: s.idx}
	if err := tangents(&m); err != nil {
		return Object{}, err
	}

	// The image runs round the level across and outwards down, so that its texels grow with the distance.
	w, h := 3072/Coarse, 1024/Coarse
	fw, fh := float64(w), float64(h)
	// Each corner of a texel belongs to four texels, and finding it takes a power and the height of the land, so the corners are found once.
	grid := make([]Vec, (w+1)*(h+1))
	rows(h+1, func(j int) {
		for i := range w + 1 {
			f := l.ringScale(st.at(float64(i%w)/fw, float64(j)/fh))
			x, z := l.ring(float64(i%w)/fw, f)
			grid[j*(w+1)+i] = Vec{x, l.Height(x, z), z}
		}
	})
	frames := framesOf(&m)
	color, bumps := image.NewNRGBA(image.Rect(0, 0, w, h)), image.NewNRGBA(image.Rect(0, 0, w, h))
	rows(h, func(j int) {
		for i := range w {
			corner := func(di, dj int) Vec { return grid[(j+dj)*(w+1)+i+di] }
			y := func(i, j int) float64 { return grid[j*(w+1)+i][1] }
			a, b, c, d := corner(0, 0), corner(1, 0), corner(0, 1), corner(1, 1)
			nrm := Unit(Cross(Sub(d, a), Sub(b, c)))
			if nrm[1] < 0 {
				nrm = Scale(nrm, -1)
			}
			mid := Scale(Add(Add(a, b), Add(c, d)), 0.25)
			texel := max(Len(Sub(b, a)), Len(Sub(c, a)))
			hollow := 0.0
			if k := 5; j > k && j < h-k-1 {
				hollow = (y(i, j-k) + y(i, j+k) + y((i+k)%w, j) + y((i-k+w)%w, j) - 4*y(i, j)) / (float64(k) * texel) * nrm[1]
			}
			p := l.spot(mid[0], mid[1], mid[2], nrm, Clamp(hollow, -1, 1), texel)
			if l.Tuck > 0 {
				// A spur beside a given terrain is only its edge drawn on, so it stays covered instead of showing bare rock.
				f := l.ringScale(st.at(float64(i)/fw, (float64(j)+0.5)/fh))
				p.Slope = Mix(min(p.Slope, 31), p.Slope, Smooth(1.2, 1.6, f))
			}
			setColor(color, w-1-i, j, l.Paint(&p))
			cu, cv := (float64(i)+0.5)/fw*float64(around), (float64(j)+0.5)/fh*backdropRings
			if l.Tuck > 0 {
				cv = 1 + (float64(j)+0.5)/fh*(backdropRings-1)
			}
			ci, cj := int(cu), int(cv)
			setNormal(bumps, w-1-i, j, into(&frames[at(ci, cj)], &frames[at(ci+1, cj)], &frames[at(ci, cj+1)], &frames[at(ci+1, cj+1)], cu-float64(ci), cv-float64(cj), nrm))
		}
	})
	sampler := render3d.SamplerLinearRepeat()
	sampler.AddressV = render3d.SamplerLinearClamp().AddressV
	s.mat = plain(name, white, 0.97)
	var err error
	if s.mat.BaseColorTexture, err = picture(name+"_baseColor", color, 86, sampler); err != nil {
		return Object{}, err
	}
	if s.mat.NormalTexture, err = picture(name+"_normal", bumps, 88, sampler); err != nil {
		return Object{}, err
	}
	s.mat.NormalScale = 1
	return object(name, s)
}
