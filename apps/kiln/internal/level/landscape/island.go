package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Islands are the names NewIsland knows.
var Islands = []string{"tropical", "volcanic", "nordic", "atoll", "rocky-crag"}

// islandRadius is the radius of the island that the lengths of an island's style are given for.
const islandRadius = 45.0

// NewIsland is a style for an island in the open sea, whose level lies at 0: size is the side of its square level and height the ground, up to peak metres high. Eye, Aim and the fog are for a radius of 45 m; Eye and Aim are heights above the sea.
func NewIsland(name string, radius, size, peak float64, seed int64, height func(x, z float64) float64) *Style {
	s := uint64(seed)*0x9e3779b97f4a7c15 + 0x77
	k := radius / islandRadius
	l := &Land{Size: size, Seed: s, Height: height, HasWater: true, scale: k, Reach: 60}
	never := func(*Spot) float64 { return 0 }
	top := peak / k
	st := &Style{Land: l, Exposure: 1, Fill: 1, SunColor: "#fff1da", SunPower: 3.4, Bumps: "sand", Even: true,
		FogStart: 130, FogEnd: 1500, FogMost: 0.8, Eye: Vec{14, 15, 86}, Aim: Vec{0, 0.28 * top, 0}, Forest: never, Pebbles: never, Stone: RGB("#9d9484")}

	green, dry := RGB("#4a6e2e"), RGB("#7c8447")
	sand, stone := RGB("#cbb68c"), RGB("#77726a")
	wet := func(p *Spot, c Vec) Vec {
		return Scale(c, Mix(0.6, 1, Smooth(-0.02, 0.3, p.Dry+0.08*p.noise(2, 3, 105))))
	}
	// bed is the ground under the sea: sand with patches of weed and coral.
	bed := func(p *Spot, c, weed Vec, share float64) Vec {
		return Lerp(c, Scale(weed, 1+0.6*p.noise(0.8, 3, 111)), Smooth(0.12, 0.3, p.noise(8, 4, 110)+share)*Smooth(-0.5, -1, p.Dry))
	}
	coral := func(p *Spot) Vec {
		return Lerp(RGB("#5d6b4a"), RGB("#8a5f52"), Smooth(-0.1, 0.2, p.noise(2.5, 3, 112)))
	}
	st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.15), Scale(dry, 1.15)) }
	switch name {
	case "volcanic":
		// A black cone with moss on its flanks and lava in its crater.
		green, dry = RGB("#566f2a"), RGB("#7d7440")
		stone, sand = RGB("#3f3a3a"), RGB("#3b3636")
		moss := func(p *Spot) float64 {
			return Smooth(1.2, 2.6, p.Dry/k+1.6*p.noise(5, 4, 101)) * Smooth(0.62, 0.36, p.Alt/top+0.22*p.noise(14, 4, 102)) * Smooth(-0.1, 0.25, p.noise(6, 4, 107)+0.18)
		}
		l.Paint = func(p *Spot) Vec {
			ground := p.stones(p.soil(RGB("#4d4541")), 0.3, 0.4, RGB("#6a605b"))
			ground = Lerp(ground, Scale(RGB("#7d4a38"), 1+0.4*p.noise(0.9, 3, 103)), 0.75*Smooth(0.5, 0.85, p.Alt/top+0.3*p.noise(9, 4, 104)))
			c := Lerp(p.sand(sand), ground, Smooth(0.9, 1.7, p.Dry/k+0.7*p.noise(4, 4, 106)))
			c = over(c, moss(p), func() Vec { return p.grass(green, dry) })
			c = over(c, p.steep(30, 40), func() Vec { return p.rock(stone) })
			// The walls of the crater are burnt.
			c = over(c, Smooth(0.27*radius, 0.16*radius, math.Hypot(p.X, p.Z)), func() Vec { return p.rock(RGB("#2b2525")) })
			return bed(p, wet(p, p.litter(c, RGB("#3a2f22"))), RGB("#1d2422"), 0)
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.1), Scale(dry, 1.1)) }
		st.Grow = func(p *Spot) float64 { return moss(p) * Smooth(36, 24, p.Slope) }
		st.Plants = []Plant{{PlantStyle{"tuft", "#62752f", ""}, 0.6}, {PlantStyle{"wheat", "#7d7440", "#a89a5e"}, 0.4}}
		st.Pebbles = func(p *Spot) float64 { return 0.8 * Smooth(0.1, 0.4, p.Dry) }
		st.Stone = RGB("#575050")
		st.Bumps = "ash"
		st.Water = WaterStyle{Shallow: RGB("#3b6a6e"), Deep: RGB("#0c2c42"), Clear: 0.9, Waves: 0.65, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#33507e"), Horizon: RGB("#e6b98c"), Low: RGB("#5f5a60"), Cover: 0.45, Lit: Vec{1.2, 0.86, 0.62}, Shade: RGB("#7d7480"), Smoke: Vec{0, 0.9 * top, 0}}
		st.Sun, st.SunColor, st.SunPower = sunAt(-82, 24), "#ffcf9a", 3.5
		st.Glow = 0.4
	case "nordic":
		// Heather, pines and grey rock under a cap of snow in a cold sea.
		green, dry = RGB("#56702f"), RGB("#7f7445")
		stone = RGB("#74777b")
		shingle := RGB("#8d8b85")
		l.Paint = func(p *Spot) Vec {
			c := p.stones(p.soil(RGB("#6f6a60")), 0.2, 0.8, shingle)
			turf := Lerp(p.grass(green, dry), Scale(RGB("#7b5468"), 1+0.4*p.noise(0.4, 3, 102)), 0.55*Smooth(0.1, 0.35, p.noise(7, 4, 103)))
			c = Lerp(c, turf, Smooth(0.9, 1.7, p.Dry/k+0.8*p.noise(4, 4, 101)))
			c = p.litter(c, RGB("#5a4327"))
			c = over(c, p.steep(27, 38), func() Vec { return p.rock(stone) })
			line := p.Alt/top + 0.2*p.noise(16, 5, 104) - 0.008*max(p.Slope-30, 0) + 0.06*p.Hollow
			c = over(c, Smooth(0.7, 0.8, line), func() Vec { return p.snow() })
			return bed(p, wet(p, c), RGB("#2b3a2c"), 0.05)
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.12), Scale(dry, 1.12)) }
		st.Grow = func(p *Spot) float64 {
			return Smooth(1, 1.9, p.Dry/k) * Smooth(38, 25, p.Slope) * Smooth(0.72, 0.6, p.Alt/top+0.2*p.noise(16, 5, 104))
		}
		st.Plants = []Plant{{PlantStyle{"tuft", "#617a34", ""}, 0.55}, {PlantStyle{"wheat", "#86794a", "#b7a878"}, 0.25}, {PlantStyle{"flower", "#5f7438", "#b06f9c"}, 0.2}}
		st.Pebbles = func(p *Spot) float64 { return Smooth(-0.3, 0.1, p.Dry) * Smooth(1.6, 0.8, p.Dry) }
		st.Stone, st.Bumps = shingle, "soil"
		st.Water = WaterStyle{Shallow: RGB("#4d7a7c"), Deep: RGB("#12374b"), Clear: 1.1, Waves: 0.7, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#3c6ca6"), Horizon: RGB("#cddbe4"), Low: RGB("#6d8794"), Cover: 0.5, Lit: Vec{1.14, 1.08, 1.02}, Shade: RGB("#94a5b8")}
		st.Sun, st.SunColor = sunAt(-70, 29), "#ffe9c8"
	case "atoll":
		// A ring of white sand and palms round a turquoise lagoon.
		sand = RGB("#d8c9a4")
		inland := func(p *Spot) float64 { return p.Dry/k + 1.1*p.noise(5, 4, 101) }
		l.Paint = func(p *Spot) Vec {
			c := over(p.sand(sand), Smooth(1.5, 2.5, inland(p)), func() Vec { return p.grass(green, dry) })
			return bed(p, wet(p, p.litter(c, RGB("#8a6e44"))), coral(p), 0.02)
		}
		st.Grow = func(p *Spot) float64 { return Smooth(1.6, 2.6, inland(p)) * Smooth(38, 26, p.Slope) }
		st.Plants = []Plant{{PlantStyle{"fern", "#45752f", ""}, 0.35}, {PlantStyle{"tuft", "#5f7f3a", ""}, 0.65}}
		st.Pebbles = func(p *Spot) float64 { return 0.3 * Smooth(1.2, 0.3, p.Dry) }
		st.Stone = RGB("#d8cdb2")
		st.Water = WaterStyle{Shallow: RGB("#6fd0c4"), Deep: RGB("#0b5a80"), Clear: 1.9, Waves: 0.6, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#2473c4"), Horizon: RGB("#c2e0ec"), Low: RGB("#5f9cb0"), Cover: 0.34, Lit: Vec{1.22, 1.17, 1.1}, Shade: RGB("#a5bbcf")}
		st.Sun, st.SunPower = sunAt(-60, 46), 3.5
		st.Eye, st.Aim = Vec{12, 24, 84}, Vec{0, 0, 2}
	case "rocky-crag":
		// Bare stacks of layered rock with turf on their ledges, in a rough sea.
		green, dry = RGB("#5c7434"), RGB("#8a854c")
		stone = RGB("#8a8378")
		turf := func(p *Spot) float64 {
			return Smooth(38, 26, p.Slope+10*p.noise(4, 4, 101)) * Smooth(1.4, 2.6, p.Dry/k)
		}
		l.Paint = func(p *Spot) Vec {
			c := over(p.rock(stone), turf(p), func() Vec { return p.grass(green, dry) })
			c = p.litter(c, RGB("#5a4a30"))
			// The splash zone is black with lichen and weed.
			c = Lerp(c, Scale(RGB("#2f2f29"), 1+0.5*p.noise(0.6, 3, 102)), 0.8*Smooth(1.5, 0.5, p.Dry+0.8*p.noise(3, 4, 103)))
			return bed(p, wet(p, c), RGB("#27331f"), 0.1)
		}
		st.Tint = func(p *Spot) Vec { return p.grass(Scale(green, 1.12), Scale(dry, 1.12)) }
		st.Grow = turf
		st.Plants = []Plant{{PlantStyle{"tuft", "#677f3a", ""}, 0.6}, {PlantStyle{"wheat", "#8f8750", "#c0b282"}, 0.25}, {PlantStyle{"flower", "#667c3c", "#e6dfe8"}, 0.15}}
		st.Pebbles = func(p *Spot) float64 { return 0.5 * Smooth(2, 0.5, p.Dry) }
		st.Stone, st.Bumps = Scale(stone, 1.05), "soil"
		st.Water = WaterStyle{Shallow: RGB("#3f7277"), Deep: RGB("#0e3144"), Clear: 0.9, Waves: 0.8, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#3b6295"), Horizon: RGB("#e8cfae"), Low: RGB("#6b7f88"), Cover: 0.48, Lit: Vec{1.2, 1, 0.82}, Shade: RGB("#8f95a6")}
		st.Sun, st.SunColor, st.SunPower = sunAt(-78, 25), "#ffdcae", 3.5
	default:
		// Green hills, palms and a white beach inside a reef.
		inland := func(p *Spot) float64 { return p.Dry/k + 0.9*p.noise(5, 4, 101) }
		l.Paint = func(p *Spot) Vec {
			c := over(p.sand(sand), Smooth(1.2, 2.1, inland(p)), func() Vec { return p.grass(green, dry) })
			c = over(c, p.steep(36, 46), func() Vec { return p.rock(stone) })
			return bed(p, wet(p, p.litter(c, RGB("#5e5230"))), coral(p), 0)
		}
		st.Grow = func(p *Spot) float64 { return Smooth(1.3, 2.2, inland(p)) * Smooth(42, 30, p.Slope) }
		st.Plants = []Plant{{PlantStyle{"fern", "#45752f", ""}, 0.4}, {PlantStyle{"tuft", "#5f7f3a", ""}, 0.45}, {PlantStyle{"flower", "#4f7a36", "#e0705a"}, 0.15}}
		st.Pebbles = func(p *Spot) float64 { return 0.25 * Smooth(1.2, 0.3, p.Dry) }
		st.Water = WaterStyle{Shallow: RGB("#6bcabd"), Deep: RGB("#0b557a"), Clear: 1.6, Waves: 0.6, Foam: 1}
		st.Sky = SkyStyle{Zenith: RGB("#2a74c0"), Horizon: RGB("#c6dfea"), Low: RGB("#5f97aa"), Cover: 0.4, Lit: Vec{1.22, 1.16, 1.08}, Shade: RGB("#a3b8cb")}
		st.Sun, st.SunPower = sunAt(-62, 40), 3.5
	}
	return st
}
