package landscape

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// grid is a height grid over a rectangle.
type grid struct {
	w, h int
	y    []float64
}

func (g *grid) at(i, j int) float64 { return g.y[Clampi(j, 0, g.h-1)*g.w+Clampi(i, 0, g.w-1)] }

// Clampi limits a whole number.
func Clampi(v, lo, hi int) int { return min(max(v, lo), hi) }

// groundTexels is the side of the image of a level's ground: 3 cm to a texel of a level of 64 m, 7 cm of an island, and never more than 4096.
func groundTexels(size float64) int {
	switch {
	case size <= 24:
		return 1024
	case size <= 170:
		return 2048
	}
	return 4096
}

// GroundImage paints the ground of the level, seen from above with -Z at the top.
func (l *Land) GroundImage() *image.NRGBA {
	n := groundTexels(l.Size) / Coarse
	texel := l.Size / float64(n)
	// Heights are needed once more around each texel for its slope.
	g := &grid{w: n/2 + 3, h: n/2 + 3, y: make([]float64, (n/2+3)*(n/2+3))}
	cell := 2 * texel
	rows(g.h, func(j int) {
		for i := range g.w {
			g.y[j*g.w+i] = l.Height((float64(i)-1)*cell-l.Size/2, (float64(j)-1)*cell-l.Size/2)
		}
	})
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	wide := max(int(0.9/cell), 1)
	rows(n, func(y int) {
		z := (float64(y)+0.5)*texel - l.Size/2
		gz := (float64(y)+0.5)/2 + 1
		j := int(gz)
		v := gz - float64(j)
		for x := range n {
			px := (float64(x)+0.5)*texel - l.Size/2
			gx := (float64(x)+0.5)/2 + 1
			i := int(gx)
			u := gx - float64(i)
			a, b, c, d := g.at(i, j), g.at(i+1, j), g.at(i, j+1), g.at(i+1, j+1)
			h := Mix(Mix(a, b, u), Mix(c, d, u), v)
			nrm := Unit(Vec{-Mix(b-a, d-c, v), cell, -Mix(c-a, d-b, u)})
			hollow := (g.at(i-wide, j) + g.at(i+wide, j) + g.at(i, j-wide) + g.at(i, j+wide) - 4*g.at(i, j)) / (float64(wide) * cell)
			p := l.spot(px, h, z, nrm, Clamp(hollow*1.4, -1, 1), texel)
			setColor(img, x, y, l.Paint(&p))
		}
	})
	return img
}

// bumpSize is how much ground one repeat of the pattern of bumps covers, in metres.
const bumpSize = 2.4

// Bumps is the relief of a kind of ground up close as a normal map that repeats every bumpSize metres.
func Bumps(kind string, seed int64) *image.NRGBA {
	const n = 512
	c := NewCanvas(n, n, white, 1)
	s := uint64(seed) + 5
	r := NewRand(seed + 5)
	strength := 1.0
	switch kind {
	case "sand":
		// Ripples that wander and fork, with grains over them.
		c.Each(func(i int, x, y float64) {
			u, v := x/n, y/n
			w := 0.55*Fractal(u*3, v*3, 3, 3, 3, s) + 0.1*Fractal(u*12, v*12, 12, 12, 2, s+1)
			t := math.Sin(2 * math.Pi * (9*v + 3*u + 2.2*w))
			c.Height[i] = 3.2*(t+0.35*t*t) + 1.4*Fractal(u*64, v*64, 64, 64, 2, s+2)
		})
		strength = 0.5
	case "ash":
		c.Each(func(i int, x, y float64) {
			u, v := x/n, y/n
			c.Height[i] = 13*Fractal(u*8, v*8, 8, 8, 5, s) + 7*math.Abs(Fractal(u*20, v*20, 20, 20, 3, s+1)-0.5)
		})
		strength = 0.75
	default:
		c.Each(func(i int, x, y float64) {
			c.Height[i] = 9 * Fractal(x/n*10, y/n*10, 10, 10, 5, s)
		})
		if kind == "turf" {
			// Short blades lying every way.
			for range 5200 {
				x, y, a, l := r.F()*n, r.F()*n, r.F()*2*math.Pi, r.In(7, 20)
				h := r.In(2, 6)
				steps := int(l)
				for k := range steps {
					t := float64(k) / float64(steps)
					px, py := x+math.Cos(a)*l*t, y+math.Sin(a)*l*t
					ix, iy := (int(px)%n+n)%n, (int(py)%n+n)%n
					c.Height[iy*n+ix] += h * (1 - t)
				}
			}
		}
		strength = 0.5
	}
	return c.Normal(strength)
}

// groundMaterial is painted ground whose image is laid once over the level, with bumps that repeat.
func groundMaterial(name string, base, bumps *image.NRGBA, repeats, rough float64) (scenemodel.Material, error) {
	m := plain(name, white, rough)
	var err error
	if m.BaseColorTexture, err = picture(name+"_baseColor", base, 86, render3d.SamplerLinearClamp()); err != nil {
		return m, err
	}
	if bumps != nil {
		if m.NormalTexture, err = picture(name+"_normal", bumps, 90, render3d.SamplerLinearRepeat()); err != nil {
			return m, err
		}
		m.NormalScale = 1
		m.SlotUVs.Normal.Transform.Scale = [2]float32{float32(repeats), float32(repeats)}
	}
	return m, nil
}

// PaintGround gives a level's ground, whose UVs run once over the level, its material.
func (st *Style) PaintGround(name string, built *scenemodel.Built) error {
	m, err := groundMaterial(name, st.Land.GroundImage(), Bumps(st.Bumps, int64(st.Land.Seed)), st.Land.Size/bumpSize, 0.96)
	if err != nil {
		return err
	}
	for _, d := range built.Drawables {
		for i := range d.Parts {
			d.Parts[i].Material = m
		}
	}
	return nil
}
