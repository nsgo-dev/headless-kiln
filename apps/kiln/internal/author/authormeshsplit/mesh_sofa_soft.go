package authormeshsplit

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/upholstery"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// msfaSoft collects a sofa's upholstery: what a style's frame leaves room for and what then lies in it.
type msfaSoft struct {
	seed uint64
	// frame, seats and backs are in the sofa's fabric; rests stand for parts of the frame that pillows lean on.
	frame, seats, backs, rests []*propkit.Shell
	// arm is the section of the right arm, nil for none.
	arm *upholstery.Arm
	// width is the room between the arms, half what a pillow measures from its middle to its side and spots where pillows stand instead of in the corners.
	width, half float64
	spots       []float64
}

// seat adds one boxed cushion of width w about x that stands on y, from z0 at the back to z1 at the front.
func (o *msfaSoft) seat(x, y, w, h, z0, z1 float64, rng *msfaRNG) {
	const welt, crown, under = 0.0045, 0.02, 0.003
	c := upholstery.Cushion{W: w - 0.016, D: z1 - z0 - 0.014, H: h - crown - under - welt, Crown: crown, Under: under, Sag: 0.011, Bulge: 0.006, Welt: welt, Seed: o.seed + uint64(len(o.seats))*7}
	o.seats = append(o.seats, c.Shell().RotY(rng.Jitter(0.006)).Move(x, y+under+welt+c.H/2+rng.Jitter(0.002), (z0+z1)/2))
}

// cushions divides a width of seats into n cushions.
func (o *msfaSoft) cushions(n int, width, y, h, z0, z1 float64, rng *msfaRNG) {
	const gap = 0.004
	w := (width - gap*float64(n-1)) / float64(n)
	for i := range n {
		o.seat(-width/2+w/2+float64(i)*(w+gap), y, w, h, z0, z1, rng)
	}
}

// leaning stands n back cushions of height h and thickness t on the seats and leans them on the frame.
func (o *msfaSoft) leaning(n int, width, h, t, lean float64, frame *propkit.Shell, rng *msfaRNG) {
	const gap, welt, crown, under = 0.006, 0.0045, 0.03, 0.012
	w := (width - gap*float64(n-1)) / float64(n)
	nook := upholstery.NewNook(width*2, o.seats, []*propkit.Shell{frame})
	for i := range n {
		c := upholstery.Cushion{W: w - 0.018, D: h - 0.016, H: t - crown - under, Corner: math.Min(0.045, h*0.12), Crown: crown, Under: under, Sag: 0.006, Bulge: 0.008, Welt: welt, Seed: o.seed + 100 + uint64(i)*7}
		x := -width/2 + w/2 + float64(i)*(w+gap)
		o.backs = append(o.backs, nook.Rest(c.Shell().RotX(math.Pi/2), x, lean+rng.Jitter(0.02), rng.Jitter(0.012), 0))
	}
}

// nook says how much room there is between the arms and how large a pillow is, from its middle to its side.
func (o *msfaSoft) nook(width, half float64) {
	o.width, o.half = width, math.Max(0.15, math.Min(0.22, half))
}

// furnish lays the throw and the pillows, whose materials it adds to m.
func (o *msfaSoft) furnish(m *propkit.Model, spec msfaStyleSpec, pillow *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	mats := map[string]*propkit.Mat{}
	// cloth is the material of pillow i: its colour, or the weave of every second pillow in it and the next colour.
	cloth := func(i int) *propkit.Mat {
		n := len(cfg.pillowHex)
		own := cfg.pillowHex[i%n]
		name := spec.pillowMatName
		if i%n > 0 {
			name += "_" + strconv.Itoa(i%n+1)
		}
		woven := cfg.pattern != upholstery.Patterns[0] && i%2 == 1
		if woven {
			name += "_" + cfg.pattern
		}
		if mats[name] == nil {
			b := m.Mat(name, own, float64(spec.pillowRoughness), float64(spec.pillowMetallic))
			if cfg.velvet != nil && !woven {
				msfaVelvet(b, cfg.velvet)
			}
			if woven {
				ink := propkit.RGB(cfg.pillowHex[(i+1)%n])
				if n == 1 {
					ink = propkit.Vec(cfg.fabricColor)
				}
				c := upholstery.Weave(cfg.pattern, propkit.RGB(own), ink, cfg.seed)
				b.Paint(c.Base(), c.Normal(0.5), nil, false)
			}
			mats[name] = b
		}
		return mats[name]
	}
	if len(pillow.positions) > 0 {
		cloth(0).Raw(pillow.positions, pillow.normals, pillow.uvs, pillow.indices)
	}

	width := o.width
	seats := append([]*propkit.Shell{}, o.seats...)
	var blanket, fringe *propkit.Shell
	if cfg.throw != "none" && o.arm != nil {
		blanket, fringe = upholstery.Throw{
			Arm: *o.arm, Z: cfg.depth * 0.13, W: math.Min(0.46, cfg.depth*0.5), Low: math.Max(0.14, o.arm.Top-0.4), Left: cfg.throw == "left", Seed: cfg.seed,
		}.Shells()
		seats = append(seats, blanket)
		width -= 0.09
	}

	// Two stand in the corners, and two smaller ones lean on those.
	first := 0
	if o.spots != nil {
		first = 1 // the bolster is the first
	}
	backs := append(append([]*propkit.Shell{}, o.backs...), o.rests...)
	nook := upholstery.NewNook(width, seats, backs)
	for i := first; i < cfg.pillows; i++ {
		side := float64(i%2*2 - 1)
		size, lean, yaw := 2*o.half, 0.3, -side*0.16
		x := side * (width/2 - o.half*0.95)
		if i >= 2 {
			size *= 0.84
			x, lean, yaw = side*(width/2-o.half*2.05), 0.36, -side*0.05
		}
		if o.spots != nil {
			x, yaw = o.spots[i-1], 0.3
		}
		p := upholstery.Pillow{W: size, H: size * 0.98, T: size * 0.36, Hollow: 0.05 + 0.02*rng.Float64(), Seed: uint64(cfg.seed) + uint64(i)*13}
		cloth(i).Add(nook.Rest(p.Shell(), x+rng.Jitter(0.012), lean+rng.Jitter(0.03), yaw+rng.Jitter(0.05), -side*0.05+rng.Jitter(0.04)))
	}

	if blanket != nil {
		band := cfg.throwHex[len(cfg.throwHex)-1]
		c := upholstery.Blanket(propkit.RGB(cfg.throwHex[0]), propkit.RGB(band), cfg.seed)
		b := m.Mat("throw_wool", "#ffffff", 0.95, 0).Paint(c.Base(), c.Normal(0.6), nil, false)
		b.Roughness = 0.95
		b.Add(blanket)
		m.Mat("throw_fringe", cfg.throwHex[0], 0.95, 0).Add(fringe)
	}
}

// msfaVelvet gives a material the pile of c and keeps its colour.
func msfaVelvet(b *propkit.Mat, c *propkit.Canvas) {
	color := b.BaseColor
	b.Paint(c.Base(), c.Normal(0.35), c.ORM(0), true)
	b.BaseColor = color
}

func msfaLinear(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
}

// msfaColors reads the colours of a flag that takes up to most of them with commas between.
func msfaColors(flag, list string, most int) ([]string, error) {
	out := strings.Split(list, ",")
	for i, c := range out {
		out[i] = strings.TrimSpace(c)
		if _, err := msfaParseHexRGBLinear(out[i]); err != nil {
			return nil, diag.Usagef("%s: %v", flag, err)
		}
	}
	if len(out) > most {
		return nil, diag.Usagef("%s takes up to %d colours with commas between them, got %d", flag, most, len(out))
	}
	return out, nil
}
