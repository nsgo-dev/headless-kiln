package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Style is a kind of place: its land, what grows there, its light and its sky.
type Style struct {
	Land *Land
	// Grow is how thick the small plants stand at a spot, from 0 to 1, and Tint the colour they have there.
	Grow func(p *Spot) float64
	Tint func(p *Spot) Vec
	// Plants are the small plants and their shares.
	Plants []Plant
	// Forest is how thick trees stand beyond the level, from 0 to 1.
	Forest func(p *Spot) float64
	// Pebbles is how thick small stones lie, from 0 to 1, and Stone their colour.
	Pebbles func(p *Spot) float64
	Stone   Vec
	// Bumps is the pattern of the ground up close: turf, sand, soil or ash.
	Bumps string
	Water WaterStyle
	Sky   SkyStyle
	// Sun is the direction to the sun, SunColor its colour and SunPower its strength; Fill is the strength of the light of the sky.
	Sun             Vec
	SunColor        string
	SunPower, Fill  float64
	FogStart        float64 // metres from the camera, for a level of 64 m
	FogEnd, FogMost float64
	// Eye is where the camera stands and Aim what it looks at, in metres of a level of 64 m, heights above the ground.
	Eye, Aim Vec
	Exposure float64
	Glow     float64
	// Even spreads the plants over the whole level instead of mostly before the camera.
	Even bool
	// Past is how many times the size of the level the plants go on for, at least 1.
	Past float64
	// Front is how far towards the cameras trees stand beyond the level, along Z, and Views are the cameras they keep clear of: none stands behind one, and there are none at all when one would see nothing of them.
	Front float64
	Views []View
}

// View is where a camera stands and a point it looks at. One that stands Among the trees may have some behind it.
type View struct {
	Eye, Aim Vec
	Among    bool
}

// at is a point as the camera sees it: how far to its right, above its middle and ahead of it.
func (v View) at(p Vec) Vec {
	ahead := Unit(Sub(v.Aim, v.Eye))
	right := Unit(Cross(ahead, Vec{0, 1, 0}))
	d := Sub(p, v.Eye)
	return Vec{Dot(d, right), Dot(d, Cross(right, ahead)), Dot(d, ahead)}
}

// Plant is a small plant and how much of the cover it makes up.
type Plant struct {
	PlantStyle
	Share float64
}

// sunAt is the direction to a sun at an angle to the right of what is behind the camera, and at a height, both in degrees.
func sunAt(turn, height float64) Vec {
	a, h := turn*math.Pi/180, height*math.Pi/180
	return Vec{math.Sin(a) * math.Cos(h), math.Sin(h), math.Cos(a) * math.Cos(h)}
}

// around is how far a point lies from the middle and how far round it is towards the far side the camera looks at, from 0 behind the camera to 1.
func around(x, z float64) (r, far float64) {
	r = math.Hypot(x, z)
	return r, 0.5 - 0.5*z/max(r, 1e-6)
}

// Styles are the names New knows.
var Styles = []string{"alpine", "desert", "swamp", "volcanic", "coastal", "ruins"}

// New is a style for a level of a size, or nil.
func New(name string, size float64, seed int64) *Style {
	s := uint64(seed)*0x9e3779b97f4a7c15 + 0x51
	n := func(x, z, size float64, octaves int, salt uint64) float64 {
		return fbm(x/size, z/size, octaves, s+salt)
	}
	st := &Style{Exposure: 1, Fill: 1, SunColor: "#fff1da", Bumps: "turf", FogStart: 70, FogEnd: 420, FogMost: 0.75,
		Eye: Vec{1.5, 4.2, 37}, Aim: Vec{-1, 3.4, 0}, Stone: RGB("#77746c")}
	l := &Land{Size: size, Seed: s, scale: size / 64}
	st.Land = l
	var height func(x, z float64) float64
	never := func(*Spot) float64 { return 0 }
	st.Forest, st.Pebbles = never, never

	switch name {
	case "alpine":
		// A meadow by a tarn under a range of snow peaks.
		height = func(x, z float64) float64 {
			r, far := around(x, z)
			y := 1.7 + 0.8*n(x, z, 24, 3, 1) + 0.22*n(x, z, 6, 3, 2)
			y += 6*Smooth(14, 70, -z+0.45*math.Abs(x))*(0.8+0.5*n(x, z, 17, 4, 3)) + 2.4*Smooth(15, 34, math.Abs(x))
			lake := math.Hypot((x+5)/17, (z+3)/9.5) + 0.2*n(x, z, 9, 3, 4)
			y = Mix(y, 0.9, 0.75*Smooth(1.75, 1.05, lake)) - 2.6*Smooth(1.12, 0.6, lake)
			if a := Smooth(55, 210, r) * Mix(0.12, 1, Smooth(0.25, 0.75, far)); a > 0 {
				y += a * (8 + 92*ridges(x/132+0.35, z/132+0.2, 7, s+5))
			}
			return y
		}
		l.HasWater, l.Water = true, 0.55
		green, dry := RGB("#586f36"), RGB("#8b8652")
		stone := RGB("#7a7b7e")
		l.Paint = func(p *Spot) Vec {
			c := p.grass(green, dry)
			c = over(c, Smooth(0.25, 0.6, p.noise(2.6, 4, 101)+0.012*p.Slope), func() Vec { return p.soil(RGB("#6b5a44")) })
			c = p.litter(c, RGB("#5a4327"))
			c = over(c, Smooth(24, 34, p.Alt+7*p.noise(14, 4, 103)+0.15*p.Slope), func() Vec { return p.stones(p.rock(Scale(stone, 0.8)), 0.5, 0.5, Scale(stone, 1.2)) })
			c = over(c, p.steep(29, 40), func() Vec { return p.rock(stone) })
			c = p.shore(c, p.stones(RGB("#5d5a4c"), 0.16, 0.7, RGB("#8b887c")), 0.45)
			line := p.Alt + 4 + 16*p.noise(26, 5, 104) - 0.35*max(p.Slope-32, 0) + 5*p.Hollow
			return over(c, Smooth(36, 42, line), func() Vec { return p.snow() })
		}
		st.Grow = func(p *Spot) float64 { return Smooth(0.05, 0.4, p.Dry) * Smooth(40, 26, p.Slope) }
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.12), Scale(dry, 1.1)) }
		st.Plants = []Plant{{PlantStyle{"tuft", "#5f793a", ""}, 0.62}, {PlantStyle{"wheat", "#8a884e", "#c4b37a"}, 0.18}, {PlantStyle{"flower", "#5a743a", "#efe6da"}, 0.2}}
		st.Forest = func(p *Spot) float64 {
			return Smooth(38, 28, p.Slope) * Smooth(27, 18, p.Alt+7*p.noise(14, 4, 103)) * Smooth(-0.1, 0.25, p.noise(38, 3, 105)+0.1)
		}
		st.Pebbles = func(p *Spot) float64 { return 0.25 + 0.75*Smooth(0.7, 0.05, math.Abs(p.Dry)) }
		st.Water = WaterStyle{Shallow: RGB("#5f8b86"), Deep: RGB("#17404f"), Clear: 0.7, Waves: 0.35}
		st.Sky = SkyStyle{Zenith: RGB("#2f62a8"), Horizon: RGB("#b9cfe0"), Low: RGB("#8fa3ab"), Cover: 0.42, Lit: Vec{1.15, 1.1, 1.04}, Shade: RGB("#9fb0c4")}
		st.Sun, st.SunPower = sunAt(-72, 33), 3.3

	case "desert":
		// Dunes with sandstone outcrops, and buttes on the horizon.
		dune := func(x, z float64) float64 {
			w := 9 * n(x, z, 44, 2, 1)
			u := (0.86*x-0.5*z+w)/24 + 0.35
			t := u - math.Floor(u)
			ridge := Smooth(0, 0.74, t) * Smooth(1, 0.76, t)
			return ridge * (0.55 + 0.9*n(x, z, 38, 2, 2))
		}
		height = func(x, z float64) float64 {
			r, far := around(x, z)
			open := Smooth(4, 26, math.Hypot(x*0.8, z-6))
			y := 1 + 0.7*n(x, z, 30, 3, 3) + Mix(0.7, 4.2, open)*max(dune(x, z), 0)
			if a := Smooth(75, 150, r) * Smooth(0.2, 0.6, far); a > 0 {
				m := n(x+40, z, 92, 4, 4) + 0.12*n(x, z, 13, 3, 5)
				top := Smooth(0.13, 0.21, m)*34 + Smooth(0.27, 0.33, m)*24
				y += a * (top + 9*Smooth(-0.1, 0.17, m))
			}
			return y
		}
		sand := RGB("#d19a5c")
		stone := RGB("#b06a42")
		l.Paint = func(p *Spot) Vec {
			c := p.sand(sand)
			c = over(c, Smooth(0.18, 0.5, p.noise(12, 4, 101)+0.6*p.Foot), func() Vec { return p.stones(p.soil(RGB("#b9794a")), 0.14, 0.45, stone) })
			c = over(c, p.steep(33, 42), func() Vec { return p.rock(stone) })
			return p.litter(c, RGB("#8a6a44"))
		}
		st.Grow = func(p *Spot) float64 {
			return 0.55 * Smooth(24, 12, p.Slope) * Smooth(0.12, 0.45, p.noise(7, 3, 106)+0.35*p.Foot+0.3*p.Litter)
		}
		st.Tint = func(p *Spot) Vec { return Scale(Lerp(RGB("#a99a55"), RGB("#cbb070"), 0.5+p.noise(2, 2, 107)), 1) }
		st.Plants = []Plant{{PlantStyle{"wheat", "#b39c58", "#d9bf82"}, 0.55}, {PlantStyle{"tuft", "#a3964f", ""}, 0.45}}
		st.Pebbles = func(p *Spot) float64 { return 0.7 * Smooth(0.05, 0.4, p.noise(12, 4, 101)+0.8*p.Foot) }
		st.Stone = Scale(stone, 1.1)
		st.Bumps = "sand"
		st.Sky = SkyStyle{Zenith: RGB("#2f69ad"), Horizon: RGB("#ecd3ab"), Low: RGB("#c79d6c"), Cover: 0.12, Lit: Vec{1.25, 1.08, 0.88}, Shade: RGB("#c9a88c"), Streaks: 1}
		st.Sun, st.SunColor, st.SunPower = sunAt(-98, 23), "#ffd9a3", 3.6
		st.FogStart, st.FogEnd, st.FogMost = 60, 520, 0.7
		st.Aim = Vec{0, 3, 0}

	case "swamp":
		// Black water between low banks, mist and old trees.
		height = func(x, z float64) float64 {
			r, _ := around(x, z)
			y := 0.12 + 1.15*n(x, z, 15, 3, 1) + 0.3*n(x, z, 4, 3, 2)
			// A channel leads the eye in.
			c := 7*math.Sin(z/15+0.6) - 1.5
			y -= 1.1 * Smooth(7, 2, math.Abs(x-c)+1.5*n(x, z, 7, 2, 3))
			y += 0.55*Smooth(20, 34, math.Abs(x)) + 0.7*Smooth(27, 40, z)
			return max(y, -1.4) + Smooth(40, 130, r)*(1.4+4*n(x, z, 60, 3, 4))
		}
		l.HasWater, l.Water = true, 0.02
		green, dry := RGB("#4b6a2b"), RGB("#77733c")
		l.Paint = func(p *Spot) Vec {
			c := p.grass(green, dry)
			mud := p.soil(RGB("#4a3c28"))
			c = Lerp(c, mud, Smooth(0.05, 0.4, p.noise(3, 4, 101)))
			c = p.litter(c, RGB("#4c3a22"))
			return p.shore(c, Scale(mud, 0.8), 0.35)
		}
		st.Grow = func(p *Spot) float64 { return Smooth(-0.12, 0.12, p.Dry) * Smooth(40, 25, p.Slope) }
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.1), dry) }
		st.Plants = []Plant{{PlantStyle{"fern", "#46712f", ""}, 0.2}, {PlantStyle{"tuft", "#58752f", ""}, 0.45}, {PlantStyle{"reed", "#6d7a38", ""}, 0.35}}
		st.Forest = func(p *Spot) float64 { return Smooth(-0.1, 0.4, p.Dry) }
		st.Water = WaterStyle{Shallow: RGB("#3d3a22"), Deep: RGB("#10150e"), Clear: 0.45, Waves: 0.12, Scum: RGB("#6c8a34")}
		st.Sky = SkyStyle{Zenith: RGB("#8fa49a"), Horizon: RGB("#d8dcc2"), Low: RGB("#7d8a74"), Cover: 0.75, Lit: Vec{0.98, 0.98, 0.86}, Shade: RGB("#a9b5a4")}
		st.Sun, st.SunColor, st.SunPower = sunAt(-128, 27), "#ffedbf", 2.7
		st.FogStart, st.FogEnd, st.FogMost = 26, 130, 0.86
		st.Bumps = "soil"
		st.Eye, st.Aim = Vec{-1, 3.2, 35}, Vec{0, 2.6, 0}

	case "volcanic":
		// Ash and old lava under a cone, with a stream of lava still running from it.
		cx, cz := 30.0, -225.0
		height = func(x, z float64) float64 {
			r := math.Hypot(x-cx, z-cz)
			a := math.Atan2(z-cz, x-cx)
			y := 1.6 + 0.9*n(x, z, 21, 3, 1) + 0.9*ridges(x/16, z/16, 5, s+2) + 5*Smooth(12, 34, math.Abs(x+4)-0.15*z)
			cone := math.Pow(Clamp(1-r/185, 0, 1), 1.75) * 112
			cone -= Smooth(21, 9, r) * 24
			y += cone*(1-0.24*ridges(a*3.2, r/60, 5, s+3)) + Smooth(40, 170, math.Hypot(x, z))*(9*ridges(x/70, z/70, 5, s+4))
			c := -7 + 8*math.Sin(z/17+2.2) + 0.05*z
			w := math.Abs(x-c) + 1.6*n(x, z, 6, 3, 5)
			bed := Smooth(7.5, 3.6, w) * Smooth(-75, -45, z)
			return Mix(y, -0.5, bed)
		}
		l.HasWater, l.Water = true, 0.4
		ash, stone := RGB("#434447"), RGB("#39393d")
		l.Paint = func(p *Spot) Vec {
			c := p.stones(p.soil(ash), 0.22, 0.4, RGB("#66605e"))
			c = Lerp(c, Scale(RGB("#6e4c40"), 1+0.4*p.noise(0.8, 3, 102)), 0.4*Smooth(0.05, 0.5, p.noise(16, 4, 101)))
			c = over(c, p.steep(22, 34), func() Vec { return p.rock(stone) })
			c = Lerp(c, Scale(RGB("#8a827c"), 1+0.3*p.noise(1, 3, 103)), 0.5*Smooth(55, 90, p.Alt+20*p.noise(30, 3, 104)))
			c = p.litter(c, RGB("#33291f"))
			// Heat has burnt the banks black, and the edge of the crust glows.
			return Scale(c, Mix(0.32, 1, Smooth(0, 0.9, p.Dry+0.3*p.noise(0.9, 3, 105))))
		}
		st.Grow = func(p *Spot) float64 {
			return 0.35 * Smooth(1, 2, p.Dry) * Smooth(26, 14, p.Slope) * Smooth(0.1, 0.4, p.noise(6, 3, 106))
		}
		st.Tint = func(p *Spot) Vec { return Lerp(RGB("#7a6a42"), RGB("#8d8150"), 0.5+p.noise(2, 2, 107)) }
		st.Plants = []Plant{{PlantStyle{"tuft", "#7f7046", ""}, 0.6}, {PlantStyle{"wheat", "#8d8150", "#a89764"}, 0.4}}
		st.Pebbles = func(p *Spot) float64 { return 0.9 * Smooth(0.1, 0.5, p.Dry) }
		st.Stone = RGB("#57504e")
		st.Bumps = "ash"
		st.Water = WaterStyle{Lava: true}
		st.Sky = SkyStyle{Zenith: RGB("#46536b"), Horizon: RGB("#d2a184"), Low: RGB("#57494a"), Cover: 0.5, Lit: Vec{1.05, 0.76, 0.58}, Shade: RGB("#6a6470"), Smoke: Vec{cx, 80, cz}}
		st.Sun, st.SunColor, st.SunPower = sunAt(-104, 22), "#ffddb8", 3.6
		st.FogStart, st.FogEnd, st.FogMost = 90, 700, 0.5
		st.Glow = 0.3
		st.Aim = Vec{0, 6, 0}

	case "coastal":
		// A bay with a sandy beach, dunes with pines, and a headland.
		shore := func(z float64) float64 { return -5 + 7.5*math.Sin(z/19+2.1) + 0.14*max(-z, 0) }
		height = func(x, z float64) float64 {
			d := x - shore(z) + 1.4*n(x, z, 13, 3, 1)
			y := Clamp(d*0.085, -7, 1.15) + 2.6*Smooth(11, 21, d)*(1+0.5*n(x, z, 15, 3, 2)) + 0.16*n(x, z, 5, 3, 3)*Smooth(6, 13, d)
			y += Smooth(24, 70, d) * (7 + 12*n(x, z, 46, 4, 4))
			// The headland closes the bay.
			h := Smooth(1.15, 0.72, math.Hypot((x+18)/95, (z+138)/42)+0.22*n(x, z, 24, 4, 5))
			y = max(y, -7+h*(35+13*n(x, z, 34, 4, 6)))
			stack := Smooth(1, 0.5, math.Hypot((x+66)/11, (z+92)/9)+0.3*n(x, z, 7, 3, 7))
			return max(y, -7+stack*24)
		}
		l.HasWater, l.Water = true, 0
		green, dry := RGB("#5f763a"), RGB("#9d945c")
		sand, stone := RGB("#cdb58b"), RGB("#8a8172")
		l.Paint = func(p *Spot) Vec {
			c := over(p.sand(sand), Smooth(1.25, 2.1, p.Dry/l.scale+0.9*p.noise(4, 4, 101)), func() Vec { return p.grass(green, dry) })
			c = p.litter(c, RGB("#7a5a35"))
			// The tide leaves a line of weed and shells.
			tide := math.Abs(p.Dry/l.scale - 0.62 - 0.12*p.noise(5, 3, 102))
			c = Lerp(c, Scale(RGB("#6b5a3a"), 1+0.5*p.noise(0.2, 2, 103)), 0.55*Smooth(0.05, 0.01, tide)*Smooth(-0.1, 0.25, p.noise(0.7, 3, 104)))
			c = over(c, p.steep(34, 44), func() Vec { return p.rock(stone) })
			d := p.Dry + 0.08*p.noise(2, 3, 105)
			return Scale(c, Mix(0.55, 1, Smooth(-0.02, 0.32, d)))
		}
		st.Grow = func(p *Spot) float64 {
			return Smooth(1.3, 2.3, p.Dry/l.scale+0.9*p.noise(4, 4, 101)) * Smooth(40, 28, p.Slope)
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.15), Scale(dry, 1.15)) }
		st.Plants = []Plant{{PlantStyle{"tuft", "#6f8a40", ""}, 0.5}, {PlantStyle{"wheat", "#a39c5e", "#d8c98f"}, 0.4}, {PlantStyle{"flower", "#6a8840", "#e58fa8"}, 0.1}}
		st.Forest = func(p *Spot) float64 {
			return Smooth(34, 24, p.Slope) * Smooth(3, 5, p.Dry) * Smooth(-0.1, 0.2, p.noise(26, 3, 106))
		}
		st.Pebbles = func(p *Spot) float64 { return 0.35 * Smooth(0.9, 0.3, p.Dry) * Smooth(0, 0.4, p.noise(6, 3, 107)) }
		st.Stone = RGB("#9d9484")
		st.Bumps = "sand"
		st.Water = WaterStyle{Shallow: RGB("#5fb0a8"), Deep: RGB("#0e4a66"), Clear: 0.75, Waves: 0.8, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#2b6fb8"), Horizon: RGB("#c3dbe6"), Low: RGB("#6f97a6"), Cover: 0.38, Lit: Vec{1.2, 1.14, 1.06}, Shade: RGB("#a3b6c8")}
		st.Sun, st.SunPower = sunAt(-64, 38), 3.4
		st.FogStart, st.FogEnd, st.FogMost = 90, 620, 0.65
		st.Eye, st.Aim = Vec{2, 4.2, 37}, Vec{-1.5, 2.6, 0}

	default: // ruins
		// An old road between columns in a wooded valley.
		height = func(x, z float64) float64 {
			r, far := around(x, z)
			y := 2 + 1.3*n(x, z, 27, 3, 1) + 0.25*n(x, z, 6, 3, 2)
			y = Mix(y, 1.9, Smooth(1.25, 0.75, math.Max(math.Abs(x)/11, math.Abs(z+2)/24)))
			y += 2.6 * Smooth(16, 34, math.Abs(x)) * (0.8 + 0.5*n(x, z, 16, 3, 3))
			return y + Smooth(34, 170, r)*Mix(0.35, 1, far)*(16+34*(0.5+0.5*n(x, z, 85, 5, 4)))
		}
		green, dry := RGB("#526d30"), RGB("#85824a")
		stone := RGB("#9a9281")
		l.Paint = func(p *Spot) Vec {
			c := p.grass(green, dry)
			c = over(c, Smooth(0.22, 0.55, p.noise(3, 4, 101)), func() Vec { return p.soil(RGB("#74624a")) })
			c = p.litter(c, RGB("#6a4e2c"))
			// The paving shows where the turf has not closed over it.
			if road := Smooth(4.1, 3.6, math.Abs(p.X/l.scale)) * Smooth(31, 27, math.Abs(p.Z/l.scale+3)); road > 0 {
				row := math.Floor(p.Z / 1.1)
				off := tone(hash2(int64(row), 7, l.Seed)) * 0.5
				u, v := (p.X+off)/1.5, p.Z/1.1
				du, dv := math.Abs(u-math.Floor(u)-0.5)*1.5, math.Abs(v-row-0.5)*1.1
				gap := max(du-0.75, dv-0.55) + 0.035 + 0.03*p.noise(0.4, 2, 102)
				id := hash2(int64(math.Floor(u)), int64(row), l.Seed+9)
				flag := Scale(p.rock(stone), 1+0.18*tone(id))
				worn := Smooth(0.3, -0.05, p.noise(2.4, 4, 103)+0.35*tone(id>>20))
				c = Lerp(c, flag, road*worn*Smooth(0.02, -0.03, gap))
			}
			return over(c, p.steep(32, 42), func() Vec { return p.rock(RGB("#7f7a6e")) })
		}
		st.Grow = func(p *Spot) float64 {
			g := Smooth(40, 26, p.Slope)
			if math.Abs(p.X/l.scale) < 3.8 && math.Abs(p.Z/l.scale+3) < 29 {
				g *= 0.3 * Smooth(0, 0.35, p.noise(2.4, 4, 103))
			}
			return g
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.15), Scale(dry, 1.1)) }
		st.Plants = []Plant{{PlantStyle{"tuft", "#597735", ""}, 0.55}, {PlantStyle{"fern", "#4c7a30", ""}, 0.08}, {PlantStyle{"flower", "#5a8436", "#e4dcf0"}, 0.17}, {PlantStyle{"wheat", "#8c8a48", "#cdb873"}, 0.2}}
		st.Forest = func(p *Spot) float64 { return Smooth(40, 28, p.Slope) * Smooth(-0.3, 0.05, p.noise(40, 3, 105)) }
		st.Pebbles = func(p *Spot) float64 { return 0.3 + 0.4*p.Foot }
		st.Sky = SkyStyle{Zenith: RGB("#3a6aa6"), Horizon: RGB("#dcd9c4"), Low: RGB("#93998a"), Cover: 0.45, Lit: Vec{1.2, 1.08, 0.92}, Shade: RGB("#a9b0b8")}
		st.Sun, st.SunColor, st.SunPower = sunAt(-84, 27), "#ffe3b4", 3.4
		st.FogStart, st.FogEnd, st.FogMost = 55, 360, 0.75
		st.Eye, st.Aim = Vec{1.6, 3.3, 36}, Vec{-0.4, 2.7, 0}
	}
	l.Height = func(x, z float64) float64 {
		return l.scale*height(x/l.scale, z/l.scale) + 0.05*fbm(x/1.3, z/1.3, 3, s+99)
	}
	return st
}
