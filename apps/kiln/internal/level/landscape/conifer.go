package landscape

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// conifer is a spruce: a straight trunk with boughs all round it, longest near the ground, each a pair of crossed strips with an image of a bough of needles.
func conifer(spec scenevfx.TreeSpec) (*sceneclothedit1.Scene, scenevfx.TreeStats, error) {
	stats := scenevfx.TreeStats{Preset: scenevfx.TreePresetPine, Seed: spec.Seed, Levels: 2}
	height := spec.Height
	if height <= 0 {
		height = 9
	}
	thick := spec.TrunkRadius
	if thick <= 0 {
		thick = 0.02 * height
	}
	barkColor, leafColor := spec.BarkColor, spec.LeafColor
	if barkColor == "" {
		barkColor = "#5b4a3c"
	}
	if leafColor == "" {
		leafColor = "#34552f"
	}
	r := NewRand(spec.Seed + 70)
	seed := uint64(spec.Seed) + 70

	const rings, segs = 14, 9
	trunk := &surface{}
	bark := NewCanvas(256, 512, RGB(barkColor), 1)
	bark.Each(func(i int, x, y float64) {
		// Scales of bark, longer than wide.
		u, v := x/256, y/512
		plate := math.Abs(Fractal(u*9, v*7, 9, 7, 4, seed)-0.5) * 2
		h := Smooth(0.02, 0.3, plate)
		bark.Height[i] = 8*h + 3*Fractal(u*40, v*40, 40, 40, 2, seed+1)
		bark.Color[i] = Scale(bark.Color[i], 0.42+0.75*h+0.5*(Fractal(u*24, v*24, 24, 24, 3, seed+2)-0.5))
	})
	bendX, bendZ := r.Off(0.02), r.Off(0.02)
	spine := func(t float64) Vec { return Vec{bendX * height * t * t, height * t, bendZ * height * t * t} }
	for j := range rings + 1 {
		t := float64(j) / rings
		c := spine(t)
		rad := thick*(1-0.96*t) + 0.5*thick*math.Pow(1-t, 14)
		for i := range segs + 1 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / segs)
			n := Vec{sin, 0.02, cos}
			at := Add(c, Scale(n, rad))
			trunk.add(at, n, 2*float64(i)/segs, -t*height/1.6)
		}
	}
	for j := range uint32(rings) {
		for i := range uint32(segs) {
			a := j*(segs+1) + i
			trunk.quad(a, a+1, a+segs+2, a+segs+1)
		}
	}
	m := &Model{}
	trunk.mat = m.Mat("bark", "#ffffff", 0.95, 0).Paint(bark.Base(), bark.Normal(0.6), nil, true).Material
	trunk.mat.Roughness = 0.95

	needles := &surface{mat: plantMaterial("foliage", needleBough(RGB(leafColor), spec.Seed).Base())}
	needles.mat.DoubleSided = false
	// phases are when each vertex of the needles flutters, one time to a bough.
	var phases []float64
	// rest lays what would hang into the ground on it.
	rest := func(p Vec) Vec {
		if low := 0.03 * height; p[1] < low {
			p[1] = low * math.Exp((p[1]-low)/(4*low))
		}
		return p
	}
	// strip is one bough that starts at a point of the trunk: it sets out at an angle, sags and lifts its tip.
	strip := func(from Vec, a, rise, sag, long, wide, roll, tone float64) {
		sin, cos := math.Sincos(a)
		side0 := Vec{-sin, 0, cos}
		const steps = 4
		_, phase := math.Modf(math.Abs(tone*61.8 + a))
		x, y, ang := 0.0, 0.0, rise
		var last [3]uint32
		for j := range steps + 1 {
			t := float64(j) / steps
			at := Add(from, Vec{cos * x, y, sin * x})
			dir := Vec{cos * math.Cos(ang), math.Sin(ang), sin * math.Cos(ang)}
			over := Unit(Cross(side0, dir))
			if over[1] < 0 {
				over = Scale(over, -1)
			}
			s, c := math.Sincos(roll)
			side, up := Add(Scale(side0, c), Scale(over, s)), Sub(Scale(over, c), Scale(side0, s))
			// The crown is lit as one body: outwards and up, not card by card.
			n := Unit(Add(Add(Scale(Vec{cos, 0, sin}, 0.55+0.5*t), Vec{0, 0.75, 0}), Scale(up, 0.25)))
			w := wide / 2
			edge := func(k float64) Vec { return Add(at, Add(Scale(side, k*w), Scale(up, -0.3*w))) }
			v := 1 - t
			shade := tone * Mix(0.34, 1.08, Smooth(0.05, 0.95, t))
			l := needles.add(rest(edge(-1)), Unit(Sub(n, Scale(side, 0.35))), 0, v)
			q := needles.add(rest(at), n, 0.5, v)
			o := needles.add(rest(edge(1)), Unit(Add(n, Scale(side, 0.35))), 1, v)
			needles.tint(Scale(white, min(shade, 1)), 1)
			if j > 0 {
				needles.card(last[0], last[1], q, l)
				needles.card(last[1], last[2], o, q)
			}
			last = [3]uint32{l, q, o}
			phases = append(phases, phase, phase, phase)
			x, y = x+math.Cos(ang)*long/steps, y+math.Sin(ang)*long/steps
			ang += (sag*(1.6*t-1) + 0.12) / steps
		}
	}
	const boughs = 104
	for k := range boughs {
		u := (float64(k) + 0.5) / boughs
		// More of them the further up, where they are shorter.
		t := 0.07 + 0.91*math.Pow(u, 0.86)
		a := float64(k)*2.39996 + r.Off(0.35)
		long := height * (0.018 + 0.27*math.Pow(1-t, 0.82)) * r.In(0.8, 1.14)
		rise := Mix(-0.12, 0.85, math.Pow(t, 2.2)) + r.Off(0.12)
		sag := Mix(0.75, 0.1, t)
		wide := long*0.62 + 0.02*height
		tone := r.In(0.8, 1.1)
		from := spine(t)
		strip(from, a, rise, sag, long, wide, r.Off(0.25), tone)
		strip(Add(from, Vec{0, -0.012 * height, 0}), a+r.Off(0.3), rise-0.28, sag, long*0.86, wide*0.9, 1.0+r.Off(0.3), tone*0.85)
		stats.Branches++
		stats.LeafCards += 2
	}
	// The leader stands up from the top.
	for k := range 3 {
		strip(spine(0.93), float64(k)*2.1, 1.45, 0, height*0.1, height*0.05, float64(k), 1)
	}

	stats.BarkVertices, stats.BarkTriangles = len(trunk.pos), len(trunk.idx)/3
	stats.LeafVertices, stats.LeafTriangles = len(needles.pos), len(needles.idx)/3
	stats.HasTangents = true
	first := vec(trunk.pos[0])
	for i := range 3 {
		stats.Bounds.Min[i], stats.Bounds.Max[i] = first[i], first[i]
	}
	for _, s := range []*surface{trunk, needles} {
		for _, p := range s.pos {
			q := vec(p)
			for i := range 3 {
				stats.Bounds.Min[i], stats.Bounds.Max[i] = min(stats.Bounds.Min[i], q[i]), max(stats.Bounds.Max[i], q[i])
			}
		}
	}
	if spec.WindColors {
		reach := func(pos []math3d.Vec3) []float64 {
			out := make([]float64, len(pos))
			for i, p := range pos {
				out[i] = math.Hypot(float64(p.X), float64(p.Z))
			}
			return out
		}
		trunk.col, needles.col = scenevfx.TreeWindColors(stats.Bounds, trunk.pos, needles.pos, reach(trunk.pos), reach(needles.pos), phases)
		stats.HasWindColors = true
	}
	o, err := object("tree", trunk, needles)
	if err != nil {
		return nil, stats, err
	}
	return o.Scene, stats, nil
}

// needleBough paints a flat bough of a spruce that grows up from the middle of the lower edge.
func needleBough(green Vec, seed int64) *Canvas {
	const w, h = 256, 512
	c := NewCanvas(w, h, Scale(green, 0.7), 0.85)
	for i := range c.Alpha {
		c.Alpha[i] = 0
	}
	r := NewRand(seed + 71)
	wood := RGB("#4c3a2a")
	// twig is a shoot closely set with needles on both sides, darker at its root and in the middle.
	twig := func(x, y, ang, long, needle float64) {
		dx, dy := math.Cos(ang), math.Sin(ang)
		tone := r.In(0.78, 1.2)
		ribbon(c, x, y, x+dx*long*0.96, y+dy*long*0.96, needle*0.62, needle*0.3, Scale(green, 0.42*tone), Scale(green, 0.62*tone))
		ribbon(c, x, y, x+dx*long*0.9, y+dy*long*0.9, 1.6, 0.8, Scale(wood, 0.7), Scale(wood, 0.9))
		count := int(long / 2.1)
		for k := range count {
			t := (float64(k) + r.F()) / float64(count)
			for _, side := range []float64{-1, 1} {
				a := ang + side*(Mix(1.0, 0.35, t*t)+r.Off(0.16))
				l := needle * r.In(0.8, 1.2) * Mix(1, 0.7, t)
				px, py := x+dx*long*t, y+dy*long*t
				col := Scale(green, tone*r.In(0.8, 1.35)*Mix(0.8, 1.25, t))
				ribbon(c, px, py, px+math.Cos(a)*l, py+math.Sin(a)*l, 1.25, 0.7, Scale(col, 0.7), col)
			}
		}
	}
	ribbon(c, w/2, h, w/2, h*0.1, 3.4, 1.2, Scale(wood, 0.8), wood)
	const pairs = 13
	for k := range pairs {
		t := (float64(k) + 0.4) / pairs
		for _, side := range []float64{-1, 1} {
			ang := -math.Pi/2 + side*(Mix(1.0, 0.62, t)+r.Off(0.1))
			long := w * 0.5 * math.Pow(math.Sin(math.Pi*Mix(0.2, 0.96, t)), 0.7) * r.In(0.8, 1.05)
			y := h * (0.97 - 0.86*t + r.Off(0.012))
			twig(w/2, y, ang, long, 13)
			// A side shoot fills the gap to the next twig.
			if long > w*0.2 {
				twig(w/2+math.Cos(ang)*long*0.45, y+math.Sin(ang)*long*0.45, ang-side*0.6, long*0.42, 11)
			}
		}
	}
	twig(w/2, h*0.2, -math.Pi/2, h*0.17, 12)
	return c
}
