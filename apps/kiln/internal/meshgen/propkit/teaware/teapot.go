package teaware

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TeapotStyles are the styles of Teapot.
var TeapotStyles = []string{"porcelain", "stoneware", "castiron", "enamel"}

var upward = Vec{0, 1, 0}

// Teapot builds a teapot that stands on y = 0 with its spout towards +X.
func Teapot(o *Options) (*Model, error) {
	m := &Model{}
	switch o.Style {
	case "porcelain":
		porcelainPot(m, o)
	case "stoneware":
		stonewarePot(m, o)
	case "castiron":
		ironPot(m, o)
	default:
		enamelPot(m, o)
	}
	return m, nil
}

// roundBody is the profile of a round pot: a foot ring, the belly, the gallery the lid sits on and a floor out of sight below it.
func roundBody(foot, belly, mouth, bellyY, top, wall float64) [][2]float64 {
	return Profile([][2]float64{
		{0, 0.003}, {foot - 0.005, 0.003}, {foot - 0.005, 0.003}, {foot - 0.004, 0.0004}, {foot - 0.002, 0}, {foot - 0.0004, 0.0008}, {foot, 0.003}, {foot, 0.0055}, {foot, 0.0055},
		{Mix(foot, belly, 0.5), Mix(0.0055, bellyY, 0.24)}, {Mix(foot, belly, 0.88), Mix(0.0055, bellyY, 0.6)}, {belly, bellyY},
		{Mix(mouth, belly, 0.86), Mix(bellyY, top, 0.5)}, {Mix(mouth, belly, 0.42), Mix(bellyY, top, 0.85)}, {mouth + 0.0015, top - 0.003}, {mouth + 0.0015, top - 0.003},
		{mouth, top - 0.001}, {mouth, top + 0.0015}, {mouth - wall*0.3, top + 0.0026}, {mouth - wall*0.7, top + 0.0026}, {mouth - wall, top + 0.0015}, {mouth - wall, top + 0.0015},
		{mouth - wall, top - 0.01}, {mouth - wall, top - 0.01}, {0, top - 0.01},
	}, 5)
}

// domedLid is the profile of a lid that overlaps a mouth of radius r at height y, with a knob of radius k.
func domedLid(r, y, rise, k float64) [][2]float64 {
	return Profile([][2]float64{
		{0, y - 0.002}, {r - 0.0045, y - 0.002}, {r - 0.0045, y - 0.002}, {r - 0.0045, y + 0.0002}, {r - 0.0045, y + 0.0002},
		{r - 0.0008, y + 0.0002}, {r + 0.0004, y + 0.0014}, {r - 0.0008, y + 0.003}, {r - 0.0035, y + 0.0036}, {r - 0.0035, y + 0.0036},
		{r * 0.74, y + rise*0.55}, {r * 0.45, y + rise*0.88}, {k * 0.95, y + rise}, {k * 0.95, y + rise},
		{k * 0.62, y + rise + k*0.25}, {k * 0.62, y + rise + k*0.45}, {k * 0.95, y + rise + k*0.95}, {k * 0.98, y + rise + k*1.35}, {k * 0.66, y + rise + k*1.75}, {0, y + rise + k*1.9},
	}, 4)
}

func porcelainPot(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := porcelainGlaze(1024, 1184, seed)
	bodyAt, lidAt := strip{0, 700}, strip{700, 1000}
	belly := 0.077 + o.Rand.Off(0.002)
	top := 0.108 + o.Rand.Off(0.003)
	body := roundBody(0.042, belly, 0.0415, 0.056, top, 0.0045)
	lid := domedLid(0.0425, top+0.0024, 0.0135, 0.0105)
	low, high := bodyAt.row(outside(body, 0.0062)), bodyAt.row(outside(body, top-0.002))
	band(c, high+3, high+36, true)
	band(c, low-26, low-5, false)
	field(c, high+40, low-30, 3, o.Rand)
	rim, crown := lidAt.row(outside(lid, top+0.007)), lidAt.row(outside(lid, top+0.0157))
	band(c, rim-22, rim-3, false)
	field(c, crown+2, rim-24, 5, o.Rand)
	glaze := m.Mat("porcelain_glaze", white, 0.1, 0).Paint(c.Base(), c.Normal(0.25), nil, true)
	glaze.Roughness = 0.12
	glaze.Add(bodyAt.lay(Lathe(body, 64), c), lidAt.lay(Lathe(lid, 48), c))

	rest := strip{1008, 1184}
	spout := Spline([]Vec{{0.058, 0.040, 0}, {0.080, 0.046, 0}, {0.099, 0.064, 0}, {0.108, 0.087, 0}, {0.117, 0.104, 0}, {0.131, 0.1145, 0}}, 26)
	wide := func(t float64) (float64, float64) {
		r := Mix(0.0175, 0.0062, Smooth(0, 0.9, t))*joined(t, 0.3, 0.25, false) + 0.0014*Smooth(0.88, 1, t)
		return r * 0.92, r * 1.12
	}
	glaze.Add(rest.loose(Spout(spout, upward, 20, 0.0016, 7, wide), c, 0.48))
	ear := Spline([]Vec{{-0.052, 0.094, 0}, {-0.070, 0.106, 0}, {-0.093, 0.111, 0}, {-0.112, 0.101, 0}, {-0.117, 0.079, 0}, {-0.107, 0.054, 0}, {-0.090, 0.040, 0}, {-0.068, 0.036, 0}}, 34)
	glaze.Add(rest.loose(Tube(ear, upward, 14, func(t float64) (float64, float64) {
		k := joined(t, 0.16, 0.7, true)
		return 0.0056 * k, 0.0039 * k
	}), c, 0.48))

	gold := m.Mat("gold_rim", "#d9a441", 0.24, 1)
	gold.Add(Torus(0.0428, top+0.0039, 0.0006, 0.0008, 64, 8), Torus(0.0422, 0.0034, 0.0005, 0.001, 64, 8))
	knob := top + 0.0024 + 0.0135 + 0.0105*1.9
	gold.Add(Lathe(Profile([][2]float64{{0, knob - 0.002}, {0.0042, knob - 0.0018}, {0.0036, knob - 0.0002}, {0, knob + 0.0006}}, 3), 24))
	tip := spout[len(spout)-1]
	dir := Unit(Sub(tip, spout[len(spout)-2]))
	w, h := wide(1)
	lip := Torus(1, 0, 0.0007/0.007, 0.0008, 28, 8)
	gold.Add(lip.Map(func(p Vec) Vec {
		// The ring about Y becomes one across the spout's end.
		over := Vec{-dir[1], dir[0], 0}
		return Add(tip, Add(Scale(Vec{0, 0, 1}, p[0]*w), Add(Scale(over, p[2]*h), Scale(dir, p[1]))))
	}))
}

func stonewarePot(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := NewCanvas(1024, 1024, RGB("#8a6a4c"), 0.8)
	bodyAt, lidAt, rest := strip{0, 600}, strip{600, 830}, strip{840, 1016}
	top := 0.103 + o.Rand.Off(0.003)
	body := roundBody(0.049, 0.078+o.Rand.Off(0.002), 0.040, 0.048, top, 0.005)
	lid := domedLid(0.041, top+0.0024, 0.0085, 0.012)
	clay, coat := o.Color("clay-color", "#9a6f4b"), o.Color("glaze-color", "#6f8f88")
	dip(c, bodyAt, bodyAt.row(outside(body, 0.030)), clay, coat, []float64{bodyAt.row(outside(body, top-0.002)), bodyAt.row(outside(body, top+0.0024))}, seed)
	dip(c, lidAt, lidAt.bottom, clay, coat, []float64{lidAt.row(outside(lid, top+0.004)), lidAt.row(outside(lid, top+0.0125)), lidAt.top + 30}, seed+20)
	dip(c, rest, rest.bottom, clay, coat, []float64{rest.top, rest.bottom}, seed+40)
	glaze := m.Mat("stoneware_glaze", coat, 0.3, 0).Paint(c.Base(), c.Normal(0.35), c.ORM(0), true)
	// Thrown by hand, the body is a little out of round.
	lean := o.Rand.In(0, 6)
	hand := func(s *Shell) *Shell {
		return s.Map(func(p Vec) Vec {
			a := math.Atan2(p[0], p[2])
			k := 1 + 0.008*math.Sin(2*a+lean)*Smooth(0, 0.03, p[1])*(1-Smooth(top-0.03, top-0.004, p[1])) + 0.004*math.Sin(p[1]*900)*Smooth(0.006, 0.02, p[1])*(1-Smooth(top-0.02, top-0.004, p[1]))
			return Vec{p[0] * k, p[1], p[2] * k}
		})
	}
	glaze.Add(bodyAt.lay(hand(Lathe(body, 64)), c), lidAt.lay(Lathe(lid, 48), c))
	spout := Spline([]Vec{{0.060, 0.046, 0}, {0.082, 0.056, 0}, {0.100, 0.076, 0}, {0.112, 0.101, 0}}, 20)
	glaze.Add(rest.loose(Spout(spout, upward, 20, 0.0022, 6, func(t float64) (float64, float64) {
		r := Mix(0.018, 0.0085, Smooth(0, 1, t)) * joined(t, 0.35, 0.4, false)
		return r, r * 1.1
	}), c, 0.48))
	ear := Spline([]Vec{{-0.052, 0.086, 0}, {-0.080, 0.097, 0}, {-0.108, 0.092, 0}, {-0.118, 0.070, 0}, {-0.108, 0.045, 0}, {-0.090, 0.032, 0}, {-0.068, 0.030, 0}}, 30)
	glaze.Add(rest.loose(Sweep(ear, upward, 16, func(t, a float64) (float64, float64) {
		sin, cos := math.Sincos(a)
		k := joined(t, 0.18, 0.6, true)
		// A pulled handle is a strap with a groove down its back.
		groove := 1 - 0.28*math.Exp(-math.Pow(cos/0.45, 2))*math.Max(0, sin)
		return 0.0095 * k * cos, 0.0048 * k * sin * groove
	}), c, 0.48))
}

func ironPot(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := NewCanvas(1536, 768, RGB(o.Color("glaze-color", "#24302f")), 0.55)
	bodyAt, lidAt := strip{0, 520}, strip{520, 760}
	top := 0.088
	body := roundBody(0.050, 0.083, 0.046, 0.046, top, 0.005)
	lid := domedLid(0.047, top+0.0024, 0.0085, 0.009)
	rows := 9
	y0, y1 := bodyAt.row(outside(body, top-0.012)), bodyAt.row(outside(body, 0.034))
	n := 60
	c.Each(func(i int, x, y float64) {
		w := float64(c.W)
		cloud := Fractal(x/w*12, y/w*12, 12, 0, 4, seed)
		grain := Noise(x/2.6, y/2.6, 0, 0, seed+1)
		c.Color[i] = Scale(c.Color[i], 0.75+0.5*cloud)
		c.Height[i] = 1.2*grain + 3*cloud
		c.Rough[i] = 0.42 + 0.25*cloud
		if y < y0 || y > y1 {
			return
		}
		// Hobnails in staggered rows, worn bright on top.
		r := (y - y0) / (y1 - y0) * float64(rows)
		row := math.Floor(r)
		u := x/w*float64(n) + 0.5*math.Mod(row, 2)
		du, dv := u-math.Floor(u)-0.5, r-row-0.5
		d := math.Hypot(du*w/float64(n), dv*(y1-y0)/float64(rows)) / 10
		if d < 1 {
			k := math.Sqrt(1 - d*d)
			c.Height[i] += 15 * k
			c.Over(i, RGB("#6d7672"), 0.45*Smooth(0.86, 1, k))
			c.Rough[i] -= 0.12 * k
		} else {
			c.Color[i] = Scale(c.Color[i], 0.8)
		}
	})
	iron := m.Mat("cast_iron", "#24302f", 0.5, 0).Paint(c.Base(), c.Normal(0.3), c.ORM(0.35), true)
	iron.Add(bodyAt.lay(Lathe(body, 64), c), lidAt.lay(Lathe(lid, 48), c))
	spout := Spline([]Vec{{0.066, 0.046, 0}, {0.088, 0.055, 0}, {0.101, 0.070, 0}, {0.110, 0.088, 0}}, 16)
	iron.Add(lidAt.loose(Spout(spout, upward, 20, 0.0025, 5, func(t float64) (float64, float64) {
		r := Mix(0.0175, 0.0088, Smooth(0, 0.8, t)) * joined(t, 0.35, 0.35, false)
		return r, r * 1.1
	}), c, 0.5))
	// The bail turns in two lugs on the shoulder.
	black := m.Mat("bail_iron", "#1c1d1d", 0.45, 0.6)
	for _, s := range []float64{-1, 1} {
		black.Add(Lug(Vec{s * 0.056, top - 0.004, 0}, s))
	}
	hoop := Spline([]Vec{{-0.058, 0.098, 0}, {-0.070, 0.128, 0}, {-0.058, 0.162, 0}, {-0.024, 0.183, 0}, {0.024, 0.183, 0}, {0.058, 0.162, 0}, {0.070, 0.128, 0}, {0.058, 0.098, 0}}, 42)
	black.Add(Tube(hoop, Vec{0, 0, 1}, 12, RoundedEnds(0.02, func(t float64) (float64, float64) {
		k := 1 + 0.35*math.Exp(-math.Pow((t-0.5)/0.18, 2))
		return 0.0032 * k, 0.0042 * k
	})))
	bronze := m.Mat("bronze_knob", "#8a6231", 0.38, 1)
	y := top + 0.0024 + 0.0085
	bronze.Add(Lathe(Profile([][2]float64{{0, y - 0.001}, {0.0098, y - 0.001}, {0.0098, y - 0.001}, {0.0098, y + 0.0012}, {0.006, y + 0.003}, {0.0064, y + 0.006}, {0.0112, y + 0.0125}, {0.0104, y + 0.0165}, {0.0055, y + 0.0195}, {0, y + 0.02}}, 4), 28))
}

// Lug is an ear with a hole for the end of a bail, on the shoulder of a pot at p, leaning out by the sign s of its side.
func Lug(p Vec, s float64) *Shell {
	return Extrude([][2]float64{{-0.0075, -0.006}, {0.0075, -0.006}, {0.007, 0.008}, {0.0045, 0.0145}, {0, 0.017}, {-0.0045, 0.0145}, {-0.007, 0.008}}, 0.007, 0.0014, 2).RotZ(-s*0.12).Move(p[0], p[1], p[2])
}

func enamelPot(m *Model, o *Options) {
	seed := uint64(o.Seed)
	c := NewCanvas(1024, 1024, RGB("#27435f"), 0.2)
	bodyAt, lidAt, rest := strip{0, 640}, strip{640, 830}, strip{840, 1016}
	color := o.Color("glaze-color", "#1f3f63")
	const top = 0.168
	body := Profile([][2]float64{
		{0, 0.0025}, {0.066, 0.0025}, {0.066, 0.0025}, {0.0685, 0.0004}, {0.071, 0.0008}, {0.0735, 0.004}, {0.0735, 0.010}, {0.0725, 0.016},
		{0.066, 0.06}, {0.0585, 0.11}, {0.0515, 0.152}, {0.0505, 0.163}, {0.0505, 0.163}, {0.0525, 0.1655}, {0.0528, 0.168}, {0.051, 0.1705}, {0.0485, 0.169}, {0.0485, 0.169}, {0.0485, 0.158}, {0.0485, 0.158}, {0, 0.158},
	}, 5)
	lid := domedLid(0.0505, top+0.002, 0.014, 0.006)
	enamel(c, bodyAt, color, []float64{bodyAt.row(outside(body, 0.008)), bodyAt.row(outside(body, 0.158))}, seed)
	enamel(c, lidAt, color, []float64{lidAt.row(outside(lid, top+0.005))}, seed+3)
	enamel(c, rest, color, []float64{rest.top + 8}, seed+6)
	coat := m.Mat("enamel", color, 0.2, 0).Paint(c.Base(), c.Normal(0.3), c.ORM(0), true)
	coat.Add(bodyAt.lay(Lathe(body, 64), c), lidAt.lay(Lathe(lid, 48), c))
	// A pressed spout: broad and flat where it leaves the wall, round at the lip.
	spout := Spline([]Vec{{0.050, 0.070, 0}, {0.071, 0.088, 0}, {0.088, 0.115, 0}, {0.100, 0.142, 0}, {0.112, 0.161, 0}}, 22)
	coat.Add(rest.loose(Spout(spout, upward, 20, 0.0013, 7, func(t float64) (float64, float64) {
		return Mix(0.021, 0.0105, Smooth(0, 0.9, t)), Mix(0.03, 0.011, Smooth(0, 0.85, t))
	}), c, 0.46))
	grip := Spline([]Vec{{-0.050, 0.152, 0}, {-0.078, 0.158, 0}, {-0.104, 0.149, 0}, {-0.112, 0.120, 0}, {-0.103, 0.084, 0}, {-0.085, 0.056, 0}, {-0.064, 0.045, 0}}, 30)
	coat.Add(rest.loose(Tube(grip, upward, 14, func(t float64) (float64, float64) {
		k := joined(t, 0.1, 0.7, true)
		return 0.0088 * k, 0.0034 * k
	}), c, 0.46))
	steel := m.Mat("steel_rim", "#23272b", 0.35, 0.8)
	steel.Add(Torus(0.0515, top, 0.0021, 0.0021, 64, 10), Torus(0.0736, 0.0065, 0.0009, 0.0026, 64, 8))
	// A bail of wire with a turned grip.
	for _, s := range []float64{-1, 1} {
		steel.Add(Box(0.014, 0.018, 0.003, 0.0014, 2).Move(0, 0.155, s*0.0523))
	}
	wire := Spline([]Vec{{0, 0.157, -0.0565}, {0, 0.176, -0.0625}, {0, 0.208, -0.058}, {0, 0.230, -0.036}, {0, 0.237, 0}, {0, 0.230, 0.036}, {0, 0.208, 0.058}, {0, 0.176, 0.0625}, {0, 0.157, 0.0565}}, 48)
	steel.Add(Tube(wire, Vec{1, 0, 0}, 10, RoundedEnds(0.01, Round(0.0019))))
	wood := m.Mat("grip_wood", "#8a5a34", 0.6, 0)
	hold := Lathe(Profile([][2]float64{{0, -0.036}, {0.0065, -0.036}, {0.0065, -0.036}, {0.0085, -0.034}, {0.0095, -0.028}, {0.0085, -0.02}, {0.0105, 0}, {0.0085, 0.02}, {0.0095, 0.028}, {0.0085, 0.034}, {0.0065, 0.036}, {0.0065, 0.036}, {0, 0.036}}, 4), 24)
	wood.Add(hold.RotX(math.Pi/2).Move(0, 0.2372, 0))
	y := top + 0.002 + 0.014
	wood.Add(Lathe(Profile([][2]float64{{0, y - 0.001}, {0.0072, y - 0.001}, {0.0072, y - 0.001}, {0.0075, y + 0.003}, {0.0125, y + 0.011}, {0.0118, y + 0.018}, {0.006, y + 0.0215}, {0, y + 0.022}}, 4), 28))
}
