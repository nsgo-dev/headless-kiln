package groundpatch

// rgb is an sRGB colour, each channel in [0, 1].
type rgb [3]float64

func hex(v uint32) rgb {
	return rgb{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
}

func blend(a, b rgb, t float64) rgb {
	return rgb{mix(a[0], b[0], t), mix(a[1], b[1], t), mix(a[2], b[2], t)}
}

func (c rgb) times(k float64) rgb { return rgb{c[0] * k, c[1] * k, c[2] * k} }

// ramp picks a colour of cs at t from 0 to 1.
func ramp(cs []rgb, t float64) rgb {
	t = clamp01(t) * float64(len(cs)-1)
	i := min(int(t), len(cs)-2)
	return blend(cs[i], cs[i+1], t-float64(i))
}

// biome is what grows and lies on a kind of ground.
type biome struct {
	// grass runs from deep to sunlit blades and dry is the colour of its dry patches, as large a share of the ground as parched.
	grass   []rgb
	dry     rgb
	parched float64
	// cover is how much of the unworn ground blades hide, and blade their length in metres.
	cover, blade float64
	// soil runs from damp to dusty, and is what shows on paths, in clearings and between the blades.
	soil []rgb
	// base replaces soil off the paths, as snow and sand do.
	base []rgb
	// litter is the colours of fallen leaves, and fallen how much of the ground they hide.
	litter []rgb
	fallen float64
	// moss is how much of the ground moss covers.
	moss float64
	// ripple is the height in metres of wind ripples, and rough the ground's roughness.
	ripple, rough float64
	stone         []rgb
	// cap covers the tops of the stones by the amount capped: moss, snow or sand.
	cap    rgb
	capped float64
	// The things that stand on the ground, for each square metre of it.
	tufts, stones, flowers, leaves, ferns, twigs float64
	// tall is a tuft's height in metres.
	tall float64
}

var biomes = map[string]biome{
	"meadow": {
		grass: []rgb{hex(0x3b4f28), hex(0x526a32), hex(0x6b8040), hex(0x84944e)}, dry: hex(0x99905a), parched: 0.24, cover: 1, blade: 0.085,
		soil: []rgb{hex(0x4a3525), hex(0x6b4f38), hex(0x866749), hex(0x9c7d5b)}, rough: 0.95,
		stone: []rgb{hex(0x5f5e59), hex(0x84827b), hex(0xa09c92)}, cap: hex(0x5e7038), capped: 0.5,
		tufts: 4.2, stones: 0.2, flowers: 0.7, tall: 0.18,
	},
	"forest": {
		grass: []rgb{hex(0x33462a), hex(0x4a6132), hex(0x64793d), hex(0x7a8b4a)}, dry: hex(0x7c6c40), parched: 0.3, cover: 0.55, blade: 0.075,
		soil:   []rgb{hex(0x32261b), hex(0x4c3a29), hex(0x654e38), hex(0x7a6248)},
		litter: []rgb{hex(0x5b3f26), hex(0x7c5730), hex(0x94703f), hex(0x6a4a34), hex(0x86613b)}, fallen: 0.55, moss: 0.45, rough: 0.95,
		stone: []rgb{hex(0x4e504b), hex(0x6d6f67), hex(0x878880)}, cap: hex(0x4d6631), capped: 0.95,
		tufts: 1.8, stones: 0.24, leaves: 1.2, ferns: 0.13, twigs: 0.3, tall: 0.14,
	},
	"autumn": {
		grass: []rgb{hex(0x545528), hex(0x747234), hex(0x928a40), hex(0xaa9c50)}, dry: hex(0xb39650), parched: 0.35, cover: 0.95, blade: 0.085,
		soil:   []rgb{hex(0x44301f), hex(0x634832), hex(0x7d6045), hex(0x937555)},
		litter: []rgb{hex(0xb5561f), hex(0xcf7f26), hex(0x9c3a1c), hex(0xd6a13a), hex(0x8a5427)}, fallen: 0.3, rough: 0.95,
		stone: []rgb{hex(0x5c5a55), hex(0x807d75), hex(0x9b968b)}, cap: hex(0x6f7038), capped: 0.35,
		tufts: 3.2, stones: 0.2, leaves: 4, twigs: 0.25, tall: 0.15,
	},
	"desert": {
		grass: []rgb{hex(0x7d6d3f), hex(0x9a8850), hex(0xb7a265), hex(0xc9b67b)}, dry: hex(0xc4ab74), parched: 0.4,
		soil: []rgb{hex(0x9a6f48), hex(0xb18658), hex(0xc39a6b), hex(0xcfab7d)},
		base: []rgb{hex(0xb98f5f), hex(0xcba473), hex(0xd8b584), hex(0xe2c497)}, ripple: 0.012, rough: 0.92,
		stone: []rgb{hex(0x8a6446), hex(0xa97d59), hex(0xc19a73)}, cap: hex(0xd4b182), capped: 0.35,
		tufts: 0.7, stones: 0.34, twigs: 0.08, tall: 0.24,
	},
	"snow": {
		grass: []rgb{hex(0x6b6440), hex(0x857a50), hex(0xa09465), hex(0xb5aa80)}, dry: hex(0xa89868), parched: 0.4,
		soil: []rgb{hex(0x54463a), hex(0x7d7066), hex(0xa39c97), hex(0xbcbec1)},
		base: []rgb{hex(0xa9bace), hex(0xc0ccdb), hex(0xd2dae4), hex(0xdee4ea)}, rough: 0.72,
		stone: []rgb{hex(0x53565b), hex(0x74777b), hex(0x8f9296)}, cap: hex(0xd8e0e9), capped: 1.3,
		tufts: 0.8, stones: 0.22, twigs: 0.12, tall: 0.2,
	},
}

// Biomes are the kinds of ground Build makes.
func Biomes() []string { return []string{"meadow", "forest", "autumn", "desert", "snow"} }
