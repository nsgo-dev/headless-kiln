package teaware

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// CupStyles are the styles of Cup.
var CupStyles = []string{"porcelain", "stoneware", "enamel", "glass"}

// Cup builds a cup or mug that stands on y = 0, or on its saucer, with its handle towards +X.
func Cup(o *Options) (*Model, error) {
	m := &Model{}
	switch o.Style {
	case "porcelain":
		teacup(m, o)
	case "stoneware":
		mug(m, o)
	case "enamel":
		campMug(m, o)
	default:
		tumbler(m, o)
	}
	return m, nil
}

// vessel is the profile of an open cup from its outside points and the inside ones, both from the bottom up, with a rounded rim between.
func vessel(outer, inner [][2]float64) [][2]float64 {
	a, b := outer[len(outer)-1], inner[len(inner)-1]
	p := append([][2]float64{}, outer...)
	mid := (a[0] + b[0]) / 2
	p = append(p, [2]float64{Mix(a[0], mid, 0.35), a[1] + (a[0]-b[0])*0.38}, [2]float64{mid, a[1] + (a[0]-b[0])*0.48}, [2]float64{Mix(b[0], mid, 0.35), a[1] + (a[0]-b[0])*0.38})
	for i := len(inner) - 1; i >= 0; i-- {
		p = append(p, inner[i])
	}
	return Profile(p, 4)
}

// radiusAt is the radius of an inner profile, given from the bottom up, at height y.
func radiusAt(inner [][2]float64, y float64) float64 {
	p := Profile(inner, 6)
	for i := 1; i < len(p); i++ {
		if p[i][1] >= y && p[i-1][1] < y {
			return Mix(p[i-1][0], p[i][0], (y-p[i-1][1])/(p[i][1]-p[i-1][1]))
		}
	}
	return p[len(p)-1][0]
}

// drink fills a cup to a share of its depth; the surface creeps up the wall a little.
func drink(m *Model, o *Options, inner [][2]float64, color string) {
	fill := o.Num("fill")
	if fill <= 0 {
		return
	}
	low, high := inner[0][1], inner[len(inner)-1][1]
	y := Mix(low, high, fill*0.92)
	r := radiusAt(inner, y) + 0.0003
	liquid := m.Mat("liquid", o.Color("drink-color", color), 0.03, 0)
	if o.Style == "glass" {
		// Seen through the wall, the drink fills the glass from its floor.
		p := [][2]float64{{0, low + 0.0002}}
		for _, q := range Profile(inner, 4)[1:] {
			if q[1] < y-0.001 {
				p = append(p, [2]float64{q[0] - 0.0002, q[1] + 0.0002})
			}
		}
		liquid.Add(Lathe(append(p, [2]float64{r - 0.0006, y + 0.0006}, [2]float64{r - 0.0016, y + 0.0001}, [2]float64{r - 0.0034, y}, [2]float64{0, y}), 48))
		return
	}
	liquid.Add(Lathe([][2]float64{{0, y - 0.0025}, {r - 0.0012, y - 0.0025}, {r, y + 0.0006}, {r - 0.0012, y + 0.0001}, {r - 0.003, y}, {0, y}}, 48))
}

func teacup(m *Model, o *Options) {
	c := porcelainGlaze(1024, 1184, uint64(o.Seed))
	cupAt, plateAt, rest := strip{0, 640}, strip{640, 1080}, strip{1088, 1184}
	lift := 0.0072
	if o.On("no-saucer") {
		lift = 0
	}
	up := func(p [][2]float64) [][2]float64 {
		for i := range p {
			p[i][1] += lift
		}
		return p
	}
	outer := up([][2]float64{{0, 0.002}, {0.0175, 0.002}, {0.0175, 0.002}, {0.0185, 0.0002}, {0.0205, 0.0002}, {0.021, 0.0025}, {0.021, 0.0045}, {0.021, 0.0045}, {0.029, 0.010}, {0.0375, 0.022}, {0.0415, 0.036}, {0.0445, 0.049}, {0.0475, 0.0555}})
	inner := up([][2]float64{{0, 0.0055}, {0.018, 0.0062}, {0.028, 0.012}, {0.0355, 0.023}, {0.0395, 0.0365}, {0.0426, 0.049}, {0.0454, 0.0558}})
	cup := vessel(outer, inner)
	low, high := cupAt.row(outside(cup, lift+0.0055)), cupAt.row(outside(cup, lift+0.0552))
	field(c, high+32, low-22, 4, o.Rand)
	band(c, high+4, high+30, true)
	band(c, low-20, low-4, false)
	// A line inside the rim.
	in := cupAt.row(inside(cup, lift+0.053))
	c.Stroke(0, in, float64(c.W), in, 1.2, 1.2, RGB(cobalt), 0.85)

	glaze := m.Mat("porcelain_glaze", white, 0.12, 0)
	gold := m.Mat("gold_rim", "#d9a441", 0.24, 1)
	shells := []*Shell{cupAt.lay(Lathe(cup, 56), c)}
	ear := Spline([]Vec{{0.041, lift + 0.046, 0}, {0.052, lift + 0.0515, 0}, {0.064, lift + 0.049, 0}, {0.069, lift + 0.039, 0}, {0.0635, lift + 0.027, 0}, {0.052, lift + 0.020, 0}, {0.0345, lift + 0.0195, 0}}, 30)
	shells = append(shells, rest.loose(Tube(ear, upward, 12, func(t float64) (float64, float64) {
		k := joined(t, 0.16, 0.8, true)
		return 0.0036 * k, 0.0025 * k
	}), c, 0.3))
	gold.Add(Torus(0.04655, lift+0.0564, 0.00115, 0.0005, 64, 8))
	if lift > 0 {
		plate := Profile([][2]float64{
			{0, 0.0022}, {0.027, 0.0022}, {0.027, 0.0022}, {0.028, 0.0002}, {0.030, 0.0002}, {0.031, 0.0025}, {0.031, 0.0025}, {0.046, 0.0062}, {0.062, 0.0125}, {0.0725, 0.0165},
			{0.0735, 0.0173}, {0.0728, 0.0184}, {0.0715, 0.0184}, {0.061, 0.0148}, {0.045, 0.0088}, {0.032, 0.0062}, {0.0245, 0.0064}, {0.0245, 0.0064}, {0.0232, 0.0074}, {0.0222, 0.0064}, {0.0222, 0.0064}, {0, 0.0062},
		}, 4)
		edge := plateAt.row(inside(plate, 0.0176))
		top := plateAt.row(inside(plate, 0.0078))
		field(c, top+4, edge-34, 5, o.Rand)
		band(c, edge-30, edge-6, false)
		shells = append(shells, plateAt.lay(Lathe(plate, 64), c))
		gold.Add(Torus(0.0731, 0.01795, 0.0007, 0.0006, 64, 8))
	}
	glaze.Paint(c.Base(), c.Normal(0.25), nil, true).Add(shells...)
	drink(m, o, inner, "#8a3d12")
}

func mug(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := NewCanvas(1024, 896, RGB("#8a6a4c"), 0.8)
	cupAt, rest := strip{0, 760}, strip{768, 892}
	outer := [][2]float64{{0, 0.002}, {0.031, 0.002}, {0.031, 0.002}, {0.032, 0.0002}, {0.034, 0.0004}, {0.0362, 0.0032}, {0.040, 0.014}, {0.0415, 0.03}, {0.0408, 0.055}, {0.0398, 0.078}, {0.0405, 0.0885}}
	inner := [][2]float64{{0, 0.007}, {0.029, 0.0075}, {0.0345, 0.014}, {0.0365, 0.03}, {0.036, 0.055}, {0.0355, 0.078}, {0.0366, 0.0885}}
	cup := vessel(outer, inner)
	clay, coat := o.Color("clay-color", "#9a6f4b"), o.Color("glaze-color", "#6f8f88")
	dip(c, cupAt, cupAt.row(outside(cup, 0.026)), clay, coat, []float64{cupAt.row(outside(cup, 0.090))}, seed)
	dip(c, rest, rest.bottom, clay, coat, []float64{rest.top, rest.bottom}, seed+40)
	glaze := m.Mat("stoneware_glaze", coat, 0.3, 0).Paint(c.Base(), c.Normal(0.35), c.ORM(0), true)
	lean := o.Rand.In(0, 6)
	glaze.Add(cupAt.lay(Lathe(cup, 56), c).Map(func(p Vec) Vec {
		a := math.Atan2(p[0], p[2])
		k := 1 + 0.009*math.Sin(2*a+lean)*Smooth(0, 0.05, p[1]) + 0.004*math.Sin(p[1]*800)*Smooth(0.01, 0.02, p[1])*(1-Smooth(0.07, 0.085, p[1]))
		return Vec{p[0] * k, p[1] + 0.0008*math.Sin(a+lean)*Smooth(0.03, 0.09, p[1]), p[2] * k}
	}))
	ear := Spline([]Vec{{0.0375, 0.074, 0}, {0.053, 0.0795, 0}, {0.0685, 0.072, 0}, {0.0735, 0.053, 0}, {0.0665, 0.034, 0}, {0.053, 0.0235, 0}, {0.0385, 0.0235, 0}}, 30)
	glaze.Add(rest.loose(Sweep(ear, upward, 16, func(t, a float64) (float64, float64) {
		sin, cos := math.Sincos(a)
		k := joined(t, 0.18, 0.55, true)
		return 0.0088 * k * cos, 0.0042 * k * sin
	}), c, 0.26))
	drink(m, o, inner, "#2a1408")
}

func campMug(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := NewCanvas(1024, 896, RGB("#27435f"), 0.2)
	cupAt, rest := strip{0, 760}, strip{768, 892}
	outer := [][2]float64{{0, 0.0015}, {0.034, 0.0015}, {0.034, 0.0015}, {0.0362, 0.0002}, {0.0385, 0.0008}, {0.0402, 0.0038}, {0.0408, 0.012}, {0.041, 0.04}, {0.0412, 0.072}}
	inner := [][2]float64{{0, 0.0028}, {0.0345, 0.0028}, {0.0388, 0.0055}, {0.0395, 0.012}, {0.0397, 0.04}, {0.0399, 0.072}}
	cup := vessel(outer, inner)
	color := o.Color("glaze-color", "#1f3f63")
	enamel(c, cupAt, color, []float64{cupAt.row(outside(cup, 0.004)), cupAt.row(outside(cup, 0.069))}, seed)
	enamel(c, rest, color, []float64{rest.top + 20}, seed+5)
	// White inside.
	in := cupAt.row(outside(cup, 0.0722))
	c.Within(0, cupAt.top, float64(c.W-1), in-6, func(i int, x, y float64) {
		c.Color[i] = Scale(RGB("#ebe9e1"), 0.92+0.1*Fractal(x/90, y/90, 0, 0, 3, seed))
		c.Over(i, RGB("#7a5a3c"), 0.25*Smooth(0.6, 0.8, Fractal(x/140, y/60, 0, 0, 3, seed+8)))
	})
	coat := m.Mat("enamel", color, 0.2, 0).Paint(c.Base(), c.Normal(0.3), c.ORM(0), true)
	coat.Add(cupAt.lay(Lathe(cup, 56), c))
	ear := Spline([]Vec{{0.0398, 0.0625, 0}, {0.054, 0.0655, 0}, {0.0655, 0.0585, 0}, {0.069, 0.043, 0}, {0.063, 0.0275, 0}, {0.052, 0.0195, 0}, {0.0398, 0.0185, 0}}, 28)
	coat.Add(rest.loose(Tube(ear, upward, 12, func(t float64) (float64, float64) {
		k := joined(t, 0.08, 0.5, true)
		return 0.0068 * k, 0.0021 * k
	}), c, 0.26))
	steel := m.Mat("steel_rim", "#23272b", 0.35, 0.8)
	steel.Add(Torus(0.0406, 0.0727, 0.0016, 0.0016, 64, 10))
	drink(m, o, inner, "#2a1408")
}

func tumbler(m *Model, o *Options) {
	outer := [][2]float64{{0, 0.0018}, {0.026, 0.0012}, {0.029, 0}, {0.0315, 0.0008}, {0.0328, 0.0035}, {0.0335, 0.012}, {0.0355, 0.05}, {0.0372, 0.088}, {0.0373, 0.0915}}
	inner := [][2]float64{{0, 0.0125}, {0.022, 0.0128}, {0.0285, 0.0145}, {0.0312, 0.019}, {0.0328, 0.05}, {0.0348, 0.088}, {0.035, 0.0915}}
	glass := m.Mat("clear_glass", o.Color("glaze-color", "#f2fbf8"), 0.02, 0).Glass(0.94)
	n := 12
	glass.Add(Lathe(vessel(outer, inner), 72).Map(func(p Vec) Vec {
		// Cut flutes round the lower half.
		r := math.Hypot(p[0], p[2])
		if r < 0.0305 || p[1] > 0.056 {
			return p
		}
		a := math.Atan2(p[0], p[2])
		cut := 0.0011 * math.Abs(math.Cos(float64(n)/2*a)) * Smooth(0.006, 0.014, p[1]) * (1 - Smooth(0.046, 0.056, p[1]))
		return Vec{p[0] * (1 - cut/r), p[1], p[2] * (1 - cut/r)}
	}))
	drink(m, o, inner, "#b5651d")
}
