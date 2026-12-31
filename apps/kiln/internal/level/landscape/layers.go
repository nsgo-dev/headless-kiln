package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// grass is turf seen from above: green and dry patches, darker in hollows, streaked by its blades.
func (p *Spot) grass(green, dry Vec) Vec {
	c := Lerp(green, dry, Clamp(0.35+1.1*p.noise(9, 4, 11)-0.3*p.Hollow, 0, 1))
	c = Lerp(c, Vec{c[0] * 0.72, c[1] * 0.95, c[2] * 0.7}, Clamp(1.4*p.noise(3.1, 3, 12), 0, 1))
	return Scale(c, 1+0.45*p.noise(0.5, 4, 13)+0.25*p.noise(0.09, 2, 14)-0.12*p.Hollow)
}

// soil is bare earth with crumbs and small stones.
func (p *Spot) soil(c Vec) Vec {
	c = Scale(c, 1+0.35*p.noise(1.3, 4, 21)+0.3*p.noise(0.12, 3, 22))
	return p.stones(c, 0.11, 0.35, Scale(c, 1.9))
}

// stones strews stones of a size in metres over a share of the ground.
func (p *Spot) stones(c Vec, size, share float64, stone Vec) Vec {
	k := p.see(size)
	if k == 0 {
		return Lerp(c, stone, share*0.4)
	}
	d, id := cracks(p.X/size, p.Z/size, p.Seed+31)
	if float64(id>>20&0xffff)/65535 > share {
		return c
	}
	in := Smooth(0.08, 0.2, d)
	c = Scale(c, 1-0.45*k*Smooth(0, 0.1, d)*(1-in))
	return Lerp(c, Scale(stone, 1+0.3*tone(id)), k*in)
}

// rock is bare stone, drawn in space so that a wall of it does not smear.
func (p *Spot) rock(c Vec) Vec {
	q := Vec{p.X, p.Y, p.Z}
	k := p.see(0.5)
	bed := noise2(p.Y/0.9+0.8*noise3(Scale(q, 0.21), p.Seed+41), 0.5, p.Seed+42) * p.see(1)
	far := noise2(p.Y/7+1.5*noise3(Scale(q, 0.03), p.Seed+43), 0.5, p.Seed+44)
	v := 1 + 0.3*fbm3(Scale(q, 0.33), 3, p.Seed+45) + 0.35*k*fbm3(Scale(q, 2.6), 3, p.Seed+46) + 0.22*bed + 0.16*far - 0.35*max(p.Hollow, 0) + 0.2*max(-p.Hollow, 0)
	c = Lerp(c, Vec{c[0] * 1.2, c[1], c[2] * 0.78}, Clamp(1.2*fbm3(Scale(q, 0.14), 2, p.Seed+47), 0, 0.7))
	if k > 0 {
		wx, wz := 0.5*p.noise(1.6, 3, 49), 0.5*p.noise(1.6, 3, 50)
		d, _ := cracks((p.X+0.6*p.Y)/2.6+wx, (p.Z-0.8*p.Y)/1.2+wz, p.Seed+48)
		v *= 1 - 0.42*k*Smooth(0.06, 0.01, d)*Smooth(-0.05, 0.25, p.noise(3.4, 3, 40))
	}
	return Scale(c, max(v, 0.2))
}

// sand is wind-blown or washed sand with faint ripples.
func (p *Spot) sand(c Vec) Vec {
	c = Scale(c, 1+0.16*p.noise(6, 4, 51)+0.1*p.noise(0.15, 3, 52)-0.12*p.Hollow)
	if k := p.see(0.12); k > 0 {
		c = Scale(c, 1+0.06*k*math.Sin((p.X*0.8+p.Z*0.6+0.9*p.noise(2.2, 2, 53))*2*math.Pi/0.24))
	}
	return c
}

// snow is snow, bluer where it lies in shade.
func (p *Spot) snow() Vec {
	return Scale(Lerp(Vec{0.80, 0.85, 0.92}, Vec{0.6, 0.7, 0.86}, Clamp(0.5*p.Hollow+0.3, 0, 1)), 1+0.05*p.noise(1.5, 3, 61))
}

// litter covers the ground under trees with needles or leaves and blends the ground at the foot of a rock into dirt.
func (p *Spot) litter(c, dead Vec) Vec {
	if p.Litter > 0 {
		c = Lerp(c, Scale(dead, 1+0.6*p.noise(0.3, 3, 71)), Clamp(p.Litter*1.15+0.5*p.noise(0.9, 3, 72)-0.25, 0, 0.85))
	}
	return Scale(c, 1-0.45*p.Foot)
}

// steep is how far bare rock shows for a slope past lo degrees, with a ragged border.
func (p *Spot) steep(lo, hi float64) float64 {
	return Smooth(lo, hi, p.Slope+9*p.noise(5, 5, 81)+4*p.Hollow*-1)
}

// shore blends the ground into what lies at the edge of the water and under it: wet and dark at the line, silt below.
func (p *Spot) shore(c, silt Vec, wide float64) Vec {
	d := p.Dry + 0.12*wide*p.noise(1.4, 4, 91)
	c = Lerp(silt, c, Smooth(0.1*wide, wide, d))
	return Scale(c, Mix(0.5, 1, Smooth(-0.02, 0.28*wide, d)))
}

// over lays a layer of the ground over a colour with weight w, and works the layer out only where it shows.
func over(c Vec, w float64, layer func() Vec) Vec {
	if w <= 0 {
		return c
	}
	return Lerp(c, layer(), w)
}
