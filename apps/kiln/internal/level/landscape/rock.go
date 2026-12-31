package landscape

import (
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

// RockStyle describes one rock of a landscape.
type RockStyle struct {
	// Name is the file it goes in, without its extension.
	Name string
	// Kind is its form: boulder, cliff (a broken outcrop in layers), hoodoo (a pillar the wind left standing), shard (a splinter of volcanic glass), slab or pebble.
	Kind string
	// Size is about half its length in metres.
	Size float64
	// Color is its sRGB colour, #rrggbb.
	Color string
	// Coats is what lies on it, such as moss or snow.
	Coats []scenelook.Coat
	Seed  int64
}

// rockForm is the shape of a kind of rock.
type rockForm struct {
	size   Vec     // half extents as a share of RockStyle.Size
	faces  int     // broken faces
	sharp  int     // how sharp the edges between them are
	layers float64 // how far its layers stand out, as a share of its size
	rough  float64 // how uneven the faces are
}

var rockForms = map[string]rockForm{
	"boulder": {Vec{1, 0.74, 0.86}, 15, 13, 0, 0.09},
	"cliff":   {Vec{1.15, 1.02, 0.84}, 17, 17, 0.02, 0.09},
	"hoodoo":  {Vec{0.92, 1.35, 0.74}, 13, 16, 0.06, 0.08},
	"shard":   {Vec{0.5, 1.15, 0.44}, 9, 24, 0, 0.03},
	"slab":    {Vec{1.2, 0.36, 0.88}, 12, 18, 0.02, 0.05},
	"pebble":  {Vec{1, 0.6, 0.8}, 10, 6, 0, 0.05},
}

// RockHeight is how tall a rock of a kind is, as a share of its size.
func RockHeight(kind string) float64 { return 1.55 * rockForms[kind].size[1] }

// rockShape is the surface of a rock: a point for every direction from its middle.
func rockShape(style RockStyle) func(d Vec) Vec {
	form := rockForms[style.Kind]
	r := NewRand(style.Seed)
	seed := uint64(style.Seed)
	type face struct {
		n Vec
		d float64
	}
	faces := make([]face, form.faces)
	for i := range faces {
		// Points spread evenly over the sphere, each moved a little, so that no side is left round.
		y := 1 - 2*(float64(i)+0.5)/float64(len(faces))
		a := float64(i)*2.39996 + r.Off(0.5)
		s := math.Sqrt(1 - y*y)
		faces[i] = face{Unit(Vec{s*math.Cos(a) + r.Off(0.3), y + r.Off(0.3), s*math.Sin(a) + r.Off(0.3)}), r.In(0.66, 0.96)}
	}
	bed := Unit(Vec{r.Off(0.22), 1, r.Off(0.22)})
	return func(d Vec) Vec {
		sum := 0.0
		for _, f := range faces {
			if c := Dot(d, f.n); c > 0 {
				sum += power(c/f.d, form.sharp)
			}
		}
		p := Scale(d, math.Pow(sum, -1/float64(form.sharp)))
		lift := form.rough * (0.7*fbm3(Scale(p, 2.1), 4, seed) + 0.5*(0.5-math.Abs(fbm3(Scale(p, 3.4), 3, seed+9))))
		if form.layers > 0 {
			// Hard beds stand out and the soft ones between them weather back.
			h := Dot(p, bed)*3.1 + 0.9*fbm3(Vec{0, 1.6 * Dot(p, bed), 0}, 2, seed+6) + 0.5*fbm3(Scale(p, 1.3), 2, seed+5)
			i := math.Floor(h)
			t := h - i
			out := tone(hash2(int64(i), 3, seed))
			next := tone(hash2(int64(i)+1, 3, seed))
			lift += form.layers * (Mix(out, next, Smooth(0.6, 0.97, t)) - 0.7*Smooth(0.16, 0, math.Abs(t-0.86)))
		}
		p = Add(p, Scale(d, lift))
		q := Vec{p[0] * form.size[0], p[1] * form.size[1], p[2] * form.size[2]}
		// It rests on a flat base at y = 0.
		base := 0.55 * form.size[1]
		return Scale(Vec{q[0], max(q[1], -base) + base, q[2]}, style.Size)
	}
}

// power is x to a whole power n.
func power(x float64, n int) float64 {
	y := 1.0
	for ; n > 0; n >>= 1 {
		if n&1 == 1 {
			y *= x
		}
		x *= x
	}
	return y
}

// cubeDir is the direction through a point of a face of a cube, u and v from -1 to 1, spread evenly over the sphere.
func cubeDir(side int, u, v float64) Vec {
	u, v = math.Tan(u*math.Pi/4), math.Tan(v*math.Pi/4)
	return Unit([6]Vec{{1, v, -u}, {-1, v, u}, {u, 1, -v}, {u, -1, v}, {u, v, 1}, {-u, v, -1}}[side])
}

// shapeNormal is the normal of a shape through a point of a face of the cube, over a span e.
func shapeNormal(shape func(d Vec) Vec, side int, u, v, e float64) Vec {
	return Unit(Cross(Sub(shape(cubeDir(side, u+e, v)), shape(cubeDir(side, u-e, v))), Sub(shape(cubeDir(side, u, v+e)), shape(cubeDir(side, u, v-e)))))
}

const (
	rockCells = 20  // cells along a side of the cube a rock's mesh is made from
	rockTile  = 288 // texels of its image along the same side
	rockPad   = 5   // texels of each tile past its edge, so that no neighbour bleeds in
	rockBend  = 12  // texels over which the bend of its surface is read
)

// Rock makes a rock with an image of its stone.
func Rock(style RockStyle) (Object, error) {
	form, ok := rockForms[style.Kind]
	if !ok {
		return Object{}, fmt.Errorf("no rock is called %q", style.Kind)
	}
	shape := rockShape(style)
	s := &surface{mat: plain(style.Name, white, 1)}
	const (
		inner = rockTile - 2*rockPad
		wide  = rockTile + 2*rockBend
	)
	// The surface at every texel of the six tiles and a margin around each, so that slopes and bends are read off its neighbours.
	grid := make([]Vec, 6*wide*wide)
	rows(6*wide, func(row int) {
		b := 1 - 2*(float64(row%wide-rockBend-rockPad)+0.5)/inner
		for x := range wide {
			grid[row*wide+x] = shape(cubeDir(row/wide, 2*(float64(x-rockBend-rockPad)+0.5)/inner-1, b))
		}
	})
	for side := range 6 {
		x0, y0 := float64(side%3*rockTile+rockPad), float64(side/3*rockTile+rockPad)
		for j := range rockCells + 1 {
			for i := range rockCells + 1 {
				u, v := float64(i)/rockCells, float64(j)/rockCells
				a, b := 2*u-1, 1-2*v
				s.add(shape(cubeDir(side, a, b)), shapeNormal(shape, side, a, b, 0.03), (x0+u*inner)/(3*rockTile), (y0+v*inner)/(2*rockTile))
			}
		}
		base := side * (rockCells + 1) * (rockCells + 1)
		for j := range rockCells {
			for i := range rockCells {
				a := uint32(base + j*(rockCells+1) + i)
				s.quad(a, a+rockCells+1, a+rockCells+2, a+1)
			}
		}
	}
	m := render3d.Mesh{Positions: s.pos, Normals: s.nrm, UVs: s.uv, Indices: s.idx}
	if err := tangents(&m); err != nil {
		return Object{}, err
	}

	kind := "cracked-stone"
	if style.Kind == "pebble" || style.Kind == "shard" {
		kind = "stone"
	}
	look := scenelook.NewLook(scenelook.Named(kind), 1, 0, style.Coats, style.Seed)
	look.Fit(2.4*style.Size, 1.4*style.Size)
	color, bumps := image.NewNRGBA(image.Rect(0, 0, 3*rockTile, 2*rockTile)), image.NewNRGBA(image.Rect(0, 0, 3*rockTile, 2*rockTile))
	texel := 2.2 * style.Size / inner
	stone := RGB(style.Color)
	tall := RockHeight(style.Kind) * style.Size
	rows(6*rockTile, func(row int) {
		side, y := row/rockTile, row%rockTile
		v := (float64(y) + 0.5 - rockPad) / inner
		for x := range rockTile {
			u := (float64(x) + 0.5 - rockPad) / inner
			// The slope over two texels, and how far the surface bends away over a wider span.
			at := (side*wide+y+rockBend)*wide + x + rockBend
			p := grid[at]
			n := Unit(Cross(Sub(grid[at+1], grid[at-1]), Sub(grid[at-wide], grid[at+wide])))
			around := Scale(Add(Add(grid[at+rockBend], grid[at-rockBend]), Add(grid[at+rockBend*wide], grid[at-rockBend*wide])), 0.25)
			bend := Clamp(Dot(Sub(p, around), n)/(style.Size*0.012), -1, 1)
			smp, slope := look.At(&scenelook.Point{
				P: p, Up: n[1], Open: Clamp(0.75+0.5*bend, 0, 1) * Smooth(-0.05, 0.3, p[1]/tall+0.12), Curv: 0.6 * bend, Side: n, Along: -1, Low: -1,
				Base: scenelook.RGB(stone), Rough: 0.9, Texel: texel,
			})
			c := Lerp(Vec(smp.Color), Scale(stone, 1+0.5*fbm3(Scale(p, 2.2/style.Size), 4, uint64(style.Seed)+37)), 0.45)
			if form.layers > 0 {
				bed := noise2(p[1]/(0.13*style.Size)+0.4*fbm3(Scale(p, 1/style.Size), 2, uint64(style.Seed)), 0.5, uint64(style.Seed)+31)
				c = Scale(c, 1+0.22*bed)
			}
			shade := (1 - 0.35*smp.Shade) * (1 - 0.5*Clamp(-bend, 0, 1)) * Mix(0.55, 1, Smooth(0, 0.25, p[1]/tall))
			px, py := side%3*rockTile+x, side/3*rockTile+y
			setColor(color, px, py, Scale(c, shade))
			// Shallow enough that a low sun does not pick the edges of the cracks out of a side in shade.
			n = Unit(Sub(n, Scale(Vec(slope), min(0.5, 0.6/(math.Sqrt(Dot(Vec(slope), Vec(slope)))+1e-9)))))
			cu, cv := Clamp(u, 0, 1)*rockCells, Clamp(v, 0, 1)*rockCells
			ci, cj := min(int(cu), rockCells-1), min(int(cv), rockCells-1)
			at = side*(rockCells+1)*(rockCells+1) + cj*(rockCells+1) + ci
			setNormal(bumps, px, py, into([4]frame{frameOf(&m, at), frameOf(&m, at+1), frameOf(&m, at+rockCells+1), frameOf(&m, at+rockCells+2)}, cu-float64(ci), cv-float64(cj), n))
		}
	})
	var err error
	if s.mat.BaseColorTexture, err = picture(style.Name+"_baseColor", color, 88, render3d.SamplerLinearClamp()); err != nil {
		return Object{}, err
	}
	if s.mat.NormalTexture, err = picture(style.Name+"_normal", bumps, 90, render3d.SamplerLinearClamp()); err != nil {
		return Object{}, err
	}
	s.mat.NormalScale, s.mat.Roughness = 1, 0.92
	if style.Kind == "shard" {
		s.mat.Roughness = 0.24
	}
	return object(style.Name, s)
}
