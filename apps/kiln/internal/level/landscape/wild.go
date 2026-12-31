package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Wilds are the names NewWild knows.
var Wilds = []string{"temperate-forest", "alpine-meadow", "arid-scrub", "swamp-marsh", "boreal-taiga", "tropical-jungle"}

// Terrain is a given piece of ground, whose middle is at the origin.
type Terrain struct {
	SizeX, SizeZ float64
	// At is its height at a point, NaN where it has a hole.
	At func(x, z float64) float64
	// Water is the height of the water where HasWater is set.
	Water    float64
	HasWater bool
}

// NewWild is a style for a given terrain. What lies around it carries its edges on and turns into hills.
func NewWild(name string, t Terrain, seed int64) *Style {
	size := max(t.SizeX, t.SizeZ)
	base := map[string]string{"alpine-meadow": "alpine", "arid-scrub": "desert", "swamp-marsh": "swamp", "boreal-taiga": "alpine", "tropical-jungle": "coastal"}[name]
	if base == "" {
		base = "ruins"
	}
	st := New(base, size, seed)
	l := st.Land
	l.Aspect = [2]float64{t.SizeX / size, t.SizeZ / size}
	l.Water, l.HasWater, l.Tuck = t.Water, t.HasWater, 0.02
	l.Surface = t.At
	l.Height = beyond(t, l, map[string]float64{"arid-scrub": 7, "swamp-marsh": 3, "alpine-meadow": 34, "boreal-taiga": 22}[name])
	st.Even, st.Past = true, 1.5

	// ground is turf or moss worn down to soil in places, with bare rock where it is steep.
	ground := func(green, dry, soil, dead, stone Vec, bare float64) {
		cover := func(p *Spot) float64 { return Smooth(0.52, 0.24, p.noise(3, 4, 101)+0.012*p.Slope+bare) }
		l.Paint = func(p *Spot) Vec {
			c := over(p.soil(soil), cover(p), func() Vec { return p.grass(green, dry) })
			c = p.litter(c, dead)
			c = over(c, p.steep(32, 43), func() Vec { return p.rock(stone) })
			return p.shore(c, Scale(soil, 0.8), 0.4)
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.12), Scale(dry, 1.12)) }
		st.Grow = func(p *Spot) float64 { return cover(p) * Smooth(42, 28, p.Slope) * Smooth(-0.02, 0.15, p.Dry) }
		st.Pebbles = func(p *Spot) float64 { return 0.25 + 0.5*Smooth(20, 34, p.Slope) }
		st.Stone = Scale(stone, 1.05)
		st.Forest = func(p *Spot) float64 { return Smooth(40, 28, p.Slope) * Smooth(-0.3, 0, p.noise(34, 3, 105)+0.1) }
	}
	switch name {
	case "arid-scrub", "swamp-marsh":
		// The ground of the desert and the swamp of kiln gen kit biome does.
	case "alpine-meadow":
		ground(RGB("#586f36"), RGB("#8b8652"), RGB("#6b5a44"), RGB("#5a4327"), RGB("#7d7f82"), 0)
		st.Forest = func(p *Spot) float64 {
			return Smooth(40, 28, p.Slope) * Smooth(-0.1, 0.25, p.noise(34, 3, 105))
		}
	case "boreal-taiga":
		ground(RGB("#4f6b2e"), RGB("#7a7a44"), RGB("#5b4a36"), RGB("#5d4226"), RGB("#6f7275"), 0.05)
		st.Plants = []Plant{{PlantStyle{"tuft", "#5c7534", ""}, 0.5}, {PlantStyle{"fern", "#4c7030", ""}, 0.3}, {PlantStyle{"wheat", "#7f7c46", "#a89e68"}, 0.2}}
		st.Sun, st.SunColor, st.SunPower = sunAt(-76, 24), "#ffe0b4", 3.3
	case "tropical-jungle":
		ground(RGB("#45692e"), RGB("#66803a"), RGB("#7a4f33"), RGB("#5a4426"), RGB("#6d6a5c"), -0.1)
		st.Plants = []Plant{{PlantStyle{"fern", "#3f6f2d", ""}, 0.6}, {PlantStyle{"tuft", "#567b35", ""}, 0.3}, {PlantStyle{"flower", "#477432", "#d9583f"}, 0.1}}
		st.Bumps = "turf"
	default:
		ground(RGB("#526d30"), RGB("#85824a"), RGB("#6f5b42"), RGB("#6a4e2c"), RGB("#7f7a6e"), 0)
	}
	if st.Water.Clear == 0 {
		st.Water = WaterStyle{Shallow: RGB("#4f6b58"), Deep: RGB("#1b3436"), Clear: 0.7, Waves: 0.25}
	}
	return st
}

// beyond is a terrain's height inside it, and outside the height of its nearest edge, smoother the further out, passing into hills some metres high.
func beyond(t Terrain, l *Land, hills float64) func(x, z float64) float64 {
	if hills == 0 {
		hills = 14
	}
	// The edge once round at a power of two of points, then smoothed over ever wider spans.
	const n = 1024
	var edge [][]float64
	first := make([]float64, n)
	sum, count := 0.0, 0
	for i := range n {
		x, z := l.ring(float64(i)/n, 0.9995)
		first[i] = t.At(x, z)
		if !math.IsNaN(first[i]) {
			sum, count = sum+first[i], count+1
		}
	}
	mean := sum / max(float64(count), 1)
	for i := range first {
		if math.IsNaN(first[i]) {
			first[i] = mean
		}
	}
	edge = append(edge, first)
	for span := 1; span <= n/8; span *= 2 {
		last := edge[len(edge)-1]
		next := make([]float64, n)
		for i := range n {
			next[i] = 0.25*last[(i-span+n)%n] + 0.5*last[i] + 0.25*last[(i+span)%n]
		}
		edge = append(edge, next)
	}
	hx, hz := t.SizeX/2, t.SizeZ/2
	reach := math.Sqrt(hx * hz)
	floor := mean
	if t.HasWater {
		floor = max(floor, t.Water+0.5)
	}
	return func(x, z float64) float64 {
		f := max(math.Abs(x)/hx, math.Abs(z)/hz)
		if f <= 1 {
			if y := t.At(Clamp(x, -hx*0.9999, hx*0.9999), Clamp(z, -hz*0.9999, hz*0.9999)); !math.IsNaN(y) {
				return y
			}
			return mean
		}
		// Where round the edge the ray from the middle leaves it.
		u, v := x/f/hx, z/f/hz
		var a float64
		switch {
		case v <= -1+1e-9:
			a = (u + 1) / 2
		case u >= 1-1e-9:
			a = 1 + (v+1)/2
		case v >= 1-1e-9:
			a = 2 + (1-u)/2
		default:
			a = 3 + (1-v)/2
		}
		d := (f - 1) * reach
		// Slowly, so that a hill the edge cuts through runs out in a spur and not in a wall.
		level := Clamp(math.Log2(1+d*n/(8*reach)*0.5), 0, float64(len(edge)-1)-1e-6)
		k := int(level)
		at := a / 4 * n
		i := int(at) % n
		w := at - math.Floor(at)
		read := func(e []float64) float64 { return Mix(e[i], e[(i+1)%n], w) }
		y := Mix(read(edge[k]), read(edge[k+1]), level-float64(k))
		// Its own small unevenness starts at the edge, its hills behind.
		y = Mix(y, floor, Smooth(0.02, 1.2, d/reach))
		k1 := l.scale
		y += Smooth(0, 0.25, d/reach) * (1.4*k1*fbm(x/(19*k1), z/(19*k1), 4, l.Seed+301) + 0.3*k1*fbm(x/(5*k1), z/(5*k1), 3, l.Seed+302))
		r := math.Hypot(x, z)
		return y + Smooth(0.6, 5, d/reach)*hills*k1*(0.55+1.3*fbm(x/(78*k1), z/(78*k1), 5, l.Seed+303)+0.12*r/(200*k1))
	}
}
