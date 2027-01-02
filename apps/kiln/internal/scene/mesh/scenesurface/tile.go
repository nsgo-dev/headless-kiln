package scenesurface

import (
	"image"
	"math"
)

// tileTexel is a texel of a surface's tile: what the colour is multiplied by, the normal in the tile's space, the light that reaches it, and what the roughness and the metalness are multiplied by.
type tileTexel [9]float32

// tileMips are a tile's texels and their averages at each half of its size, so that a coarse atlas takes the mean of what falls into one of its texels.
type tileMips struct {
	size   int
	levels [][]tileTexel
}

// newTileMips reads t. Maps that hold the colour base themselves are divided by it, so that every tile multiplies.
func newTileMips(t *tile, base vec) (*tileMips, error) {
	orm, err := pixels(t.orm)
	if err != nil {
		return nil, err
	}
	n := orm.Bounds().Dx()
	m := &tileMips{size: n}
	at := make([]tileTexel, n*n)
	var colour, normal *image.NRGBA
	if t.color != nil {
		if colour, err = pixels(t.color); err != nil {
			return nil, err
		}
		if normal, err = pixels(t.normal); err != nil {
			return nil, err
		}
	}
	mean := (t.mean[0] + t.mean[1] + t.mean[2]) / 3
	for i := range at {
		c := tileTexel{1, 1, 1, 0, 0, 1, float32(orm.Pix[4*i]) / 255, float32(float64(orm.Pix[4*i+1]) / 255 / max(1e-3, t.roughness)), float32(orm.Pix[4*i+2]) / 255}
		if colour != nil {
			for k := range 3 {
				by := mean / (1 - t.dim)
				if t.own {
					by = base[k]
				}
				c[k] = float32(toLinear(float64(colour.Pix[4*i+k])/255) / max(1e-3, by))
				c[3+k] = float32(normal.Pix[4*i+k])/127.5 - 1
			}
			c[3], c[4] = c[3]*t.strength, c[4]*t.strength
		}
		at[i] = c
	}
	m.levels = append(m.levels, at)
	for n > 1 {
		h := n / 2
		half := make([]tileTexel, h*h)
		for y := range h {
			for x := range h {
				for k := range half[0] {
					half[y*h+x][k] = (at[2*y*n+2*x][k] + at[2*y*n+2*x+1][k] + at[(2*y+1)*n+2*x][k] + at[(2*y+1)*n+2*x+1][k]) / 4
				}
			}
		}
		m.levels = append(m.levels, half)
		at, n = half, h
	}
	return m, nil
}

// sample is the tile at (u, v), averaged over the share across of its width.
func (m *tileMips) sample(u, v, across float64) [9]float64 {
	l := min(float64(len(m.levels)-1), max(0, math.Log2(across*float64(m.size))))
	i := int(l)
	a := m.bilinear(i, u, v)
	if t := l - float64(i); t > 0 && i+1 < len(m.levels) {
		b := m.bilinear(i+1, u, v)
		for k := range a {
			a[k] += (b[k] - a[k]) * t
		}
	}
	return a
}

func (m *tileMips) bilinear(level int, u, v float64) [9]float64 {
	at, n := m.levels[level], m.size>>level
	x, y := (u-math.Floor(u))*float64(n)-0.5, (v-math.Floor(v))*float64(n)-0.5
	fx, fy := math.Floor(x), math.Floor(y)
	tx, ty := x-fx, y-fy
	x0, y0 := (int(fx)+n)%n, (int(fy)+n)%n
	x1, y1 := (x0+1)%n, (y0+1)%n
	a, b, c, d := &at[y0*n+x0], &at[y0*n+x1], &at[y1*n+x0], &at[y1*n+x1]
	var out [9]float64
	for k := range out {
		out[k] = (float64(a[k])*(1-tx)+float64(b[k])*tx)*(1-ty) + (float64(c[k])*(1-tx)+float64(d[k])*tx)*ty
	}
	return out
}
