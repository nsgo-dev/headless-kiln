package cropart

import "math"

// Crop is a built-in crop kind.
type Crop struct {
	// ID names the crop's frames and its farming.CropKind.
	ID string `json:"id"`
	// Days is the crop's default farming.CropKind.DaysPerStage.
	Days int `json:"days"`
	// Produce is the ripe crop's produce colour, #rrggbb.
	Produce string `json:"produce"`
	produce rgb
	leaf    rgb
	grow    func(p *plant, g float64, s stageKind)
}

// stageKind is what a frame shows of a crop beyond its size.
type stageKind int

const (
	stageGrowing stageKind = iota
	stageBloom
	stageRipe
	stageWithered
)

var (
	soilDark  = hex(0x5c3d25)
	seedColor = hex(0xe9d9a6)
	wood      = hex(0xa47c4c)
	flower    = hex(0xf6f1e4)
	pollen    = hex(0xf2c83a)
)

// Crops are the built-in crop kinds in the order -crops lists them.
var Crops = []Crop{
	{ID: "wheat", Days: 1, Produce: "#e8c25a", produce: hex(0xe8c25a), leaf: hex(0x6aa83c), grow: growWheat},
	{ID: "carrot", Days: 1, Produce: "#ef7b22", produce: hex(0xef7b22), leaf: hex(0x4f9a35), grow: growCarrot},
	{ID: "tomato", Days: 2, Produce: "#de3328", produce: hex(0xde3328), leaf: hex(0x3f8f34), grow: growTomato},
	{ID: "corn", Days: 2, Produce: "#f2cd3c", produce: hex(0xf2cd3c), leaf: hex(0x5aa63a), grow: growCorn},
	{ID: "pumpkin", Days: 3, Produce: "#ea7d1e", produce: hex(0xea7d1e), leaf: hex(0x3f9a3a), grow: growPumpkin},
	{ID: "strawberry", Days: 1, Produce: "#e2243a", produce: hex(0xe2243a), leaf: hex(0x3d9440), grow: growStrawberry},
}

// CropByID returns the built-in crop named id.
func CropByID(id string) (Crop, bool) {
	for _, c := range Crops {
		if c.ID == id {
			return c, true
		}
	}
	return Crop{}, false
}

// CropIDs are the built-in crops' IDs.
func CropIDs() []string {
	ids := make([]string, len(Crops))
	for i, c := range Crops {
		ids[i] = c.ID
	}
	return ids
}

// base is where a plant leaves the ground, in frame units with y down.
var base = pt{0.5, 0.86}

// plant collects a frame's shapes; a withered plant droops its leaves and browns every colour it is given.
type plant struct {
	prims         []prim
	withered      bool
	leaf, produce rgb
	jit           [16]float64
}

func (p *plant) color(c rgb) rgb {
	if p.withered {
		return wither(c)
	}
	return c
}

// droop turns an angle from straight up further toward the ground when the plant has withered.
func (p *plant) droop(a float64, i int) float64 {
	if !p.withered {
		return a
	}
	s := 1.0
	if a < 0 || a == 0 && i%2 == 1 {
		s = -1
	}
	return a + s*0.5
}

func (p *plant) add(pr prim) { p.prims = append(p.prims, pr) }

// blade adds a leaf leaving from at angle a, length long and width wide, its tip arching out by bend radians.
func (p *plant) blade(from pt, a, length, width, bend float64, i int, col rgb) pt {
	a = p.droop(a, i)
	if p.withered {
		length *= 0.85
		bend *= 1.3
	}
	ctrl := polar(from, a, length*0.55)
	s := 1.0
	if a < 0 {
		s = -1
	}
	tip := polar(ctrl, a+s*bend, length*0.5)
	p.add(leaf(from, ctrl, tip, width, p.color(col)))
	return tip
}

func (p *plant) stem(a, b pt, w float64, col rgb) { p.add(capsule(a, b, w, w*0.8, p.color(col))) }

func (p *plant) dot(c pt, rx, ry float64, col rgb) { p.add(ellipse(c, rx, ry, 0, p.color(col))) }

// lean bends a stalk's top sideways once the plant has withered.
func (p *plant) lean(top pt, i int) pt {
	if !p.withered {
		return top
	}
	s := 1.0
	if top.x < base.x || top.x == base.x && i%2 == 1 {
		s = -1
	}
	h := base.y - top.y
	return pt{top.x + s*h*0.22, top.y + h*0.12}
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func count(lo int, g float64, k float64) int { return lo + int(math.Round(g*k)) }

func centered(i, n int) float64 { return float64(i) - float64(n-1)/2 }

func growWheat(p *plant, g float64, s stageKind) {
	n := count(1, g, 6)
	ripeStalk := mix(p.leaf, hex(0xd7b04c), 0.75)
	for i := range n {
		c := centered(i, n)
		a := c*0.15 + p.jit[i]*0.04
		length := (0.14 + 0.6*g) * (1 - 0.06*math.Abs(c))
		if s == stageRipe || s == stageWithered {
			top := p.lean(polar(base, a, length), i)
			p.stem(base, top, 0.011, ripeStalk)
			dir := top.sub(base).scale(1 / math.Hypot(top.x-base.x, top.y-base.y))
			head := top.sub(dir.scale(0.04))
			p.add(ellipse(head, 0.03, 0.065, math.Atan2(dir.x, -dir.y), p.color(p.produce)))
			continue
		}
		p.blade(base, a, length, 0.022, 0.05, i, p.leaf)
	}
	for i := range count(0, g, 3) {
		s := 1.0
		if i%2 == 1 {
			s = -1
		}
		p.blade(base, s*(0.55+0.1*float64(i/2)), 0.12+0.2*g, 0.02, 0.35, i, p.leaf)
	}
}

func growCarrot(p *plant, g float64, s stageKind) {
	n := count(1, g, 5)
	for i := range n {
		a := centered(i, n)*0.34 + p.jit[i]*0.05
		length := 0.1 + 0.4*g
		if p.withered {
			length *= 0.85
		}
		a = p.droop(a, i)
		tip := polar(base, a, length)
		p.stem(base, tip, 0.01, p.leaf)
		for k, t := range []float64{0.5, 0.75, 1} {
			at := base.lerp(tip, t)
			side := 0.7
			if k%2 == 1 {
				side = -0.7
			}
			p.add(leaf(at, polar(at, a+side, 0.02+0.02*g), polar(at, a+side*0.6, 0.04+0.04*g), 0.014+0.012*g, p.color(p.leaf)))
		}
	}
	if s == stageRipe || s == stageWithered {
		p.dot(pt{0.5, 0.825}, 0.1, 0.07, p.produce)
	}
}

func growTomato(p *plant, g float64, s stageKind) {
	h := 0.12 + 0.62*g
	if g >= 0.5 {
		p.add(capsule(pt{0.64, 0.9}, pt{0.64, base.y - h - 0.02}, 0.014, 0.012, wood))
	}
	top := p.lean(pt{base.x, base.y - h}, 0)
	p.stem(base, top, 0.016, hex(0x4c8a2e))
	k := count(1, g, 3)
	for m := range k {
		f := float64(m+1) / float64(k+1)
		at := base.lerp(top, f)
		for _, sd := range []float64{1, -1} {
			tip := p.blade(at, sd*(1.0+p.jit[m]*0.1), 0.1+0.12*g, 0.04, 0.4, m, p.leaf)
			p.blade(tip.lerp(at, 0.5), sd*0.4, 0.05+0.04*g, 0.022, 0.3, m, p.leaf)
		}
	}
	p.blade(top, -0.3, 0.06+0.05*g, 0.03, 0.2, 0, p.leaf)
	p.blade(top, 0.3, 0.06+0.05*g, 0.03, 0.2, 1, p.leaf)
	switch s {
	case stageBloom:
		for m, f := range []float64{0.45, 0.7} {
			c := base.lerp(top, f).add(pt{0.07 * float64(1-2*(m%2)), 0.02})
			p.dot(c, 0.022, 0.022, pollen)
		}
	case stageRipe, stageWithered:
		r := 0.055
		if p.withered {
			r = 0.04
		}
		for m, f := range []float64{0.3, 0.48, 0.62, 0.78} {
			c := base.lerp(top, f).add(pt{0.075 * float64(1-2*(m%2)), 0.04})
			p.dot(c, r, r, p.produce)
			p.dot(c.add(pt{0, -r * 0.85}), r*0.45, r*0.22, hex(0x3a7a2a))
		}
	}
}

func growCorn(p *plant, g float64, s stageKind) {
	h := 0.14 + 0.68*g
	top := p.lean(pt{base.x, base.y - h}, 0)
	p.stem(base, top, 0.026, hex(0x6aa43c))
	k := count(1, g, 4)
	for m := range k {
		f := 0.15 + 0.65*float64(m)/float64(max(k-1, 1))
		if k == 1 {
			f = 0.5
		}
		sd := 1.0
		if m%2 == 1 {
			sd = -1
		}
		p.blade(base.lerp(top, f), sd*(0.75+p.jit[m]*0.1), 0.16+0.22*g, 0.03, 0.9, m, p.leaf)
	}
	p.blade(top, 0.15, 0.06+0.08*g, 0.024, 0.2, 0, p.leaf)
	if s == stageBloom || s == stageRipe || s == stageWithered {
		for i := range 3 {
			p.stem(top, polar(top, float64(i-1)*0.5, 0.08), 0.008, hex(0xd8b46a))
		}
	}
	if s == stageRipe || s == stageWithered {
		at := base.lerp(top, 0.45).add(pt{0.06, 0})
		p.add(ellipse(at, 0.055, 0.13, 0.35, p.color(p.produce)))
		p.add(leaf(at.add(pt{-0.04, 0.12}), at.add(pt{-0.07, 0.02}), at.add(pt{-0.01, -0.1}), 0.022, p.color(hex(0x8fbf4a))))
	}
}

func growPumpkin(p *plant, g float64, s stageKind) {
	if g > 0.3 {
		w := 0.08 + 0.3*g
		p.stem(pt{base.x - w, base.y + 0.005}, pt{base.x + w, base.y - 0.005}, 0.01, p.leaf)
	}
	k := count(1, g, 4)
	for m := range k {
		sd := 1.0
		if m%2 == 1 {
			sd = -1
		}
		reach := 0.06 + 0.2*g*(1+0.25*float64(m/2))
		at := pt{base.x + sd*reach, base.y - 0.06 - 0.1*g + 0.03*float64(m/2)}
		if k == 1 {
			at.x = base.x
		}
		r := 0.05 + 0.06*g
		ry := r * 0.85
		if p.withered {
			at.y += 0.04
			ry *= 0.6
		}
		p.stem(base, at, 0.008, p.leaf)
		p.dot(at, r, ry, p.leaf)
		p.add(capsule(at, at.add(pt{sd * r * 0.5, -ry * 0.5}), 0.004, 0.002, p.color(p.leaf.mul(0.7))))
	}
	switch s {
	case stageBloom:
		p.dot(pt{base.x, base.y - 0.1 - 0.1*g}, 0.03, 0.03, pollen)
	case stageRipe, stageWithered:
		c, rx, ry := pt{0.5, 0.75}, 0.2, 0.14
		if p.withered {
			c, ry = pt{0.5, 0.78}, 0.11
		}
		col := p.produce
		p.dot(c, rx, ry, col)
		p.dot(c.add(pt{-0.07, 0}), rx*0.5, ry*0.98, col)
		p.dot(c.add(pt{0.07, 0}), rx*0.5, ry*0.98, col)
		p.dot(c, rx*0.42, ry, col)
		p.stem(c.add(pt{0, -ry * 0.8}), c.add(pt{0.02, -ry - 0.05}), 0.016, hex(0x6b5a2a))
	}
}

func growStrawberry(p *plant, g float64, s stageKind) {
	k := count(1, g, 5)
	for m := range k {
		a := centered(m, k)*0.45 + p.jit[m]*0.06
		a = p.droop(a, m)
		length := 0.08 + 0.2*g
		if p.withered {
			length *= 0.8
		}
		end := polar(base, a, length)
		p.stem(base, end, 0.008, p.leaf)
		r := 0.03 + 0.025*g
		for _, d := range []float64{-0.6, 0, 0.6} {
			p.add(ellipse(polar(end, a+d, r), r*0.7, r, a+d, p.color(p.leaf)))
		}
	}
	switch s {
	case stageBloom:
		for _, x := range []float64{-0.14, 0.14} {
			c := pt{0.5 + x, 0.76}
			p.dot(c, 0.028, 0.028, flower)
			p.dot(c, 0.01, 0.01, pollen)
		}
	case stageRipe, stageWithered:
		rx, ry := 0.055, 0.065
		if p.withered {
			rx, ry = 0.035, 0.045
		}
		for _, x := range []float64{-0.18, 0, 0.18} {
			c := pt{0.5 + x, 0.8 - 0.03*math.Abs(x)/0.18}
			if x == 0 {
				c.y = 0.83
			}
			p.dot(c, rx, ry, p.produce)
			p.dot(c.add(pt{0, -ry * 0.9}), rx*0.8, ry*0.3, hex(0x3a8a3a))
		}
	}
}
