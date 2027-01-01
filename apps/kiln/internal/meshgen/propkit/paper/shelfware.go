package paper

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/greenery"
)

// ware is what stands on a shelf beside its books.
type ware int

const (
	nothing ware = iota
	vases
	bowl // on a stack of books
	plant
	ring // a ring of brass on a block, on a stack of books
	print
	box
)

// wareWidth is the room in metres each takes along the shelf.
var wareWidth = map[ware]float64{vases: 0.27, bowl: 0.25, plant: 0.17, ring: 0.25, print: 0.2, box: 0.36}

// deal tells what stands on each shelf, counted from the lowest: something on the share of them, nothing twice before everything has been there once. A box is heavy and goes to the lowest.
func deal(tiers int, share float64, r *Rand) []ware {
	out := make([]ware, tiers)
	n := min(tiers, int(math.Round(share*float64(tiers))))
	if n == 0 {
		return out
	}
	free := make([]int, 0, tiers)
	if n > 1 {
		out[0] = box
		n--
	} else {
		free = append(free, 0)
	}
	for k := 1; k < tiers; k++ {
		free = append(free, k)
	}
	kinds := []ware{vases, bowl, plant, ring, print}
	for i := len(kinds) - 1; i > 0; i-- {
		j := r.N(i + 1)
		kinds[i], kinds[j] = kinds[j], kinds[i]
	}
	for i := range n {
		j := i + r.N(len(free)-i)
		free[i], free[j] = free[j], free[i]
		out[free[i]] = kinds[i%len(kinds)]
	}
	return out
}

// shelfware makes what stands beside the books.
type shelfware struct {
	m     *Model
	r     *Rand
	seed  int64
	mats  map[string]*Mat
	glaze []string
	used  int
	// stack lays n books on top of each other about a point and returns the height of the uppermost.
	stack func(at Vec, n int) float64
}

// mat returns the material name, made by add when it is asked for first.
func (s *shelfware) mat(name string, add func() *Mat) *Mat {
	if s.mats[name] == nil {
		s.mats[name] = add()
	}
	return s.mats[name]
}

// glazed adds pieces of pottery in the next of the glazes. Their material is an enamel by name: for a glaze -textured would bake an atlas, which pots this small do not show.
func (s *shelfware) glazed(shell *Shell) {
	c := s.glaze[s.used%len(s.glaze)]
	s.used++
	s.mat("pottery_enamel", func() *Mat { return s.m.Mat("pottery_enamel", "#ffffff", 0.32, 0) }).Add(shell.Tint(RGB(c)))
}

func (s *shelfware) brass() *Mat {
	return s.mat("brass", func() *Mat { return s.m.Mat("brass", "#b08d4a", 0.3, 1) })
}

// vaseGirth is the widest radius of each form of vase at a height of 1.
var vaseGirth = [3]float64{0.275, 0.405, 0.305}

// vase turns a hollow vase of height h: a bottle, an egg with a short neck, or a fluted beaker.
func vase(form int, h float64) *Shell {
	var outer [][2]float64
	switch form {
	case 0:
		outer = [][2]float64{{0.13, 0}, {0.13, 0}, {0.2, 0.03}, {0.27, 0.2}, {0.25, 0.36}, {0.12, 0.54}, {0.065, 0.68}, {0.06, 0.88}, {0.085, 1}}
	case 1:
		outer = [][2]float64{{0.16, 0}, {0.16, 0}, {0.2, 0.02}, {0.36, 0.3}, {0.4, 0.52}, {0.3, 0.78}, {0.17, 0.88}, {0.16, 0.93}, {0.2, 1}}
	default:
		outer = [][2]float64{{0.2, 0}, {0.2, 0}, {0.235, 0.015}, {0.25, 0.3}, {0.26, 0.7}, {0.3, 1}}
	}
	const wall = 0.022
	n := len(outer)
	p := append([][2]float64{{0, 0}}, outer...)
	p = append(p, [2]float64{outer[n-1][0] - wall*0.5, 1 + wall*0.4}, [2]float64{outer[n-1][0] - wall, 1 - wall*0.3})
	p = append(p, [2]float64{max(0.03, outer[n-2][0]-wall), outer[n-2][1]}, [2]float64{max(0.03, outer[n-3][0]-wall), outer[n-3][1]}, [2]float64{0, outer[n-3][1] - 0.01})
	for i := range p {
		p[i][0], p[i][1] = p[i][0]*h, p[i][1]*h
	}
	v := Lathe(Profile(p, 4), 36)
	v.Map(func(p Vec) Vec { return Vec{p[0], max(0, p[1]), p[2]} })
	if form == 2 {
		v.Map(func(p Vec) Vec {
			k := 1 - 0.05*Smooth(0.04, 0.12, p[1]/h)*(1-Smooth(0.86, 0.96, p[1]/h))*(0.5-0.5*math.Cos(math.Atan2(p[0], p[2])*18))
			return Vec{p[0] * k, p[1], p[2] * k}
		})
	}
	return v
}

// stand puts a ware of up to height room on the shelf about at.
func (s *shelfware) stand(kind ware, at Vec, room float64) {
	r := s.r
	room = min(room, 0.34)
	put := func(shell *Shell, x, y, z float64) *Shell { return shell.Move(at[0]+x, at[1]+y, at[2]+z) }
	switch kind {
	case vases:
		side := float64(1 - 2*r.N(2))
		form := r.N(3)
		// Their radii are vaseGirth of their heights, and the two share the width with a gap between them.
		pair := func(form int, h, most, x, z float64) {
			h = min(h, most/vaseGirth[form])
			s.glazed(put(vase(form, h), x*(0.134-vaseGirth[form]*h), 0, z))
		}
		pair(form, room*r.In(0.78, 0.9), 0.078, -side, -0.01)
		pair((form+1+r.N(2))%3, room*r.In(0.42, 0.54), 0.05, side, 0.03)
	case bowl:
		y := s.stack(at, 3)
		s.glazed(Lathe(Profile([][2]float64{{0, 0}, {0.026, 0}, {0.026, 0}, {0.027, 0.006}, {0.05, 0.016}, {0.074, 0.04}, {0.08, 0.056}, {0.0785, 0.0575}, {0.077, 0.056}, {0.07, 0.04}, {0.046, 0.02}, {0, 0.013}}, 3), 36).Move(at[0]+0.004, y, at[2]))
	case plant:
		pot, soil := greenery.Pot(0.056, 0.095)
		s.glazed(put(pot, 0, 0, 0))
		s.mat("pot_soil", func() *Mat { return s.m.Mat("pot_soil", "#2b2019", 0.95, 0) }).Add(put(soil, 0, 0, 0))
		leaves, _ := greenery.Grow("snake", 0.095*0.9, room*0.88-0.086, r)
		b := s.mat("plant_leaf", func() *Mat { return greenery.Leaves(s.m, "snake", greenery.Green("snake"), s.seed) })
		for _, l := range leaves {
			b.Add(put(l, 0, 0, 0))
		}
	case ring:
		y := s.stack(at, 2)
		s.glazed(Box(0.07, 0.022, 0.05, 0.003, 2).Move(at[0], y+0.011, at[2]))
		s.brass().Add(Torus(0.05, 0, 0.011, 0.011, 40, 14).RotX(math.Pi/2).RotY(r.Off(0.25)).Move(at[0], y+0.022+0.0595, at[2]))
	case print:
		w, h := 0.15, min(0.2, room*0.8)
		lean := func(shell *Shell) *Shell {
			return put(shell.Move(0, h/2, 0).RotX(-0.14).RotY(r.Off(0.02)), 0, 0.001, 0)
		}
		for _, e := range []float64{-1, 1} {
			s.brass().Add(lean(Box(0.008, h, 0.014, 0.0012, 1).Move(e*(w-0.008)/2, 0, 0)), lean(Box(w-0.016, 0.008, 0.014, 0.0012, 1).Move(0, e*(h-0.008)/2, 0)))
		}
		sheet := s.mat("print_paper", func() *Mat {
			c := botanical(s.seed)
			return s.m.Mat("print_paper", "#ffffff", 0.9, 0).Paint(c.Base(), nil, nil, false)
		})
		sheet.Roughness = 0.9
		card := Box(w-0.0155, h-0.0155, 0.006, 0, 1)
		for i := range card.UV {
			card.UV[i] = [2]float64{0.02, 0.02} // blank paper
		}
		for _, t := range card.T {
			if min(card.P[t[0]][2], card.P[t[1]][2], card.P[t[2]][2]) > 0 {
				for _, i := range t {
					p := card.P[i]
					card.UV[i] = [2]float64{Clamp(p[0]/(w-0.0155)+0.5, 0, 1), Clamp(0.5-p[1]/(h-0.0155), 0, 1)}
				}
			}
		}
		sheet.Add(lean(card))
	case box:
		w, h, d := 0.3, min(0.2, room*0.62), 0.22
		linen := s.mat("box_linen", func() *Mat { return s.m.Mat("box_linen", "#cfc5b0", 0.9, 0) })
		z := -d/2 + 0.1
		linen.Add(put(Box(w, h, d, 0.004, 2), 0, h/2, z), put(Box(w+0.007, 0.05, d+0.007, 0.004, 2), 0, h-0.02, z))
		label := h * 0.42
		s.brass().Add(put(Box(0.07, 0.036, 0.003, 0.001, 1), 0, label, z+d/2+0.0012))
		s.mat("label_paper", func() *Mat { return s.m.Mat("label_paper", "#efe7d4", 0.9, 0) }).Add(put(Box(0.06, 0.026, 0.002, 0.0005, 1), 0, label, z+d/2+0.0026))
	}
}

// botanical paints a sprig on a cream sheet, as prints of plants are.
func botanical(seed int64) *Canvas {
	c := NewCanvas(192, 256, RGB("#ece3cf"), 0.9)
	r := NewRand(seed + 21)
	green := RGB("#3f5c46")
	at := func(t float64) (float64, float64) { return 96 + 16*math.Sin(t*2.2), 222 - 176*t }
	for k := range 24 {
		x0, y0 := at(float64(k) / 24)
		x1, y1 := at(float64(k+1) / 24)
		c.Stroke(x0, y0, x1, y1, 1.6, 1.4, green, 1)
	}
	for k := range 11 {
		t := 0.2 + 0.8*float64(k)/10
		x, y := at(t)
		side := float64(1 - 2*(k%2))
		if k == 10 {
			side = 0
		}
		c.Petal(x, y, -math.Pi/2+side*r.In(0.8, 1.05), 52*(1-0.45*t), 15*(1-0.35*t), Scale(green, r.In(0.85, 1.3)), 1)
	}
	return c
}
