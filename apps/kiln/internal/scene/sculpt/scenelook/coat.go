package scenelook

import (
	"cmp"
	"math"
	"strings"
)

// Coat is a thin layer over a surface where its mask lets it settle: moss on top and in the seams, dust, rust, wear on the edges, or a colour in the recesses of the sculpt's own detail. A named coat brings a colour, a roughness and a mask, which the other fields replace.
type Coat struct {
	Name string
	// Color is the coat's linear colour with HasColor, Roughness and Metallic its values, NaN-free with Has set.
	Color                 RGB
	HasColor              bool
	Roughness, Metallic   float64
	HasRough, HasMetallic bool
	// On is the mask (Masks) and Amount how much of the surface it covers, from 0 to 1: with the mask up, how far down it reaches.
	On     string
	Amount float64
	// Reach is how far in metres the coat looks for what shelters a point and for the edges it lies on, or 0 for as far as the sculpt's own occlusion does.
	Reach float64
	// From is the material, or several parted by FromSep, whose run-off stains this one, for a coat that is a process, or "" for one that grows here.
	From string
	// Film is the linear colour of a process's first film with HasFilm.
	Film    RGB
	HasFilm bool
	kind    *coatKind
}

// Masks are the places a coat settles: up on what faces up, cavity in what light does not reach, edge on convex edges, low and high on the bottom and the top of the detail layers' relief, and noise in patches anywhere. The last two are processes, which start in the hollows, run down from there and wear off what is rubbed.
var Masks = []string{"up", "cavity", "edge", "low", "high", "noise", "patina", "rust", "weather"}

type coatKind struct {
	name         string
	color, tip   RGB
	rough, metal float64
	on           string
	// patch is how much noise breaks the mask up, freq that noise's frequency per unit of the surface's scale, soft how wide the coat's edge is and fray how far fine noise scatters it, so the coat thins out into tufts and flecks.
	patch, freq, soft, fray float64
	// clump gathers a noise mask in some places and keeps it off others.
	clump float64
	// thick is the coat's thickness in units of the scale and bump the relief of its own top, whose frequency is fine, or 9 times freq when 0.
	thick, bump, fine float64
	// up, cavity, crease and edge weigh what faces up, sheltered places, the surface's own creases and the joints between pieces, and convex edges and rims in an up mask.
	up, cavity, crease, edge float64
	// down is how much further down the whole of it reaches than settleLine says.
	down float64
	// cushion is the frequency of the cushions the coat grows in, 0 for an even layer.
	cushion float64
	// film is what the coat's thin outskirts multiply the surface's colour by, none when 0, and dry how much of the coat has yellowed.
	film RGB
	dry  float64
	// shine keeps the surface's own colour and changes it by tip instead of covering it.
	shine bool
	// broad lies in drifts of its own size, however fine the surface below it is drawn, and thins out towards them, and powder is a broad coat that lies thinly on a light colour and where there is little of it.
	broad, powder bool
	// process is set for a coat that grows by water.
	process *process
}

var coatKinds = []coatKind{
	{name: "moss", color: RGB{0.040, 0.062, 0.014}, tip: RGB{0.135, 0.170, 0.036}, rough: 0.97, on: "up", up: 1, cavity: 0.9, crease: 0.55, edge: -1, patch: 1.2, freq: 1.1, soft: 0.4, fray: 0.35, thick: 0.25, bump: 0.02, fine: 17, cushion: 2.5, film: RGB{0.62, 0.66, 0.42}, dry: 0.3},
	{name: "lichen", color: RGB{0.16, 0.175, 0.14}, tip: RGB{0.28, 0.30, 0.24}, rough: 0.94, on: "noise", clump: 0.9, patch: 1, freq: 2.2, soft: 0.10, fray: 0.12, thick: 0.008, bump: 0.010},
	{name: "dust", color: RGB{0.36, 0.30, 0.22}, tip: RGB{0.45, 0.39, 0.30}, rough: 0.98, on: "up", up: 0.9, cavity: 0.7, crease: 0.35, patch: 0.5, freq: 1.4, soft: 0.6, powder: true},
	{name: "dirt", color: RGB{0.050, 0.036, 0.024}, tip: RGB{0.09, 0.066, 0.044}, rough: 0.96, on: "cavity", patch: 0.6, freq: 1.8, soft: 0.45, fray: 0.15, powder: true},
	{name: "grime", color: RGB{0.060, 0.046, 0.030}, tip: RGB{0.085, 0.068, 0.046}, rough: 0.72, on: "cavity", patch: 0.5, freq: 1.3, soft: 0.5, powder: true},
	{name: "snow", color: RGB{0.78, 0.83, 0.90}, tip: RGB{0.90, 0.92, 0.95}, rough: 0.7, on: "up", up: 1.2, down: 0.4, cavity: 0.3, crease: 0.35, patch: 0.45, freq: 1.3, soft: 0.25, fray: 0.08, thick: 0.13, bump: 0.01},
	{name: "rust", color: RGB{0.15, 0.045, 0.014}, tip: RGB{0.33, 0.12, 0.03}, rough: 0.95, on: "rust", patch: 1.1, freq: 2.2, soft: 0.16, fray: 0.25, thick: 0.004, bump: 0.02, film: RGB{0.80, 0.58, 0.42}},
	{name: "patina", on: "patina"},
	{name: "weather", on: "weather"},
	{name: "wear", tip: RGB{1.5, 1.42, 1.3}, rough: -0.12, on: "edge", patch: 0.6, freq: 4, soft: 0.35, shine: true},
}

// CoatNames are the named coats.
func CoatNames() []string {
	out := make([]string, len(coatKinds))
	for i := range coatKinds {
		out[i] = coatKinds[i].name
	}
	return out
}

// KnownCoat reports whether name is a named coat.
func KnownCoat(name string) bool { return namedCoat(name) != nil }

func namedCoat(name string) *coatKind {
	name = strings.ToLower(strings.TrimSpace(name))
	for i := range coatKinds {
		if coatKinds[i].name == name {
			return &coatKinds[i]
		}
	}
	return nil
}

// filled is the coat with its kind looked up and its own fields laid over it.
func (c Coat) filled() Coat {
	k := coatKind{rough: 0.9, on: "noise", up: 1, crease: 0.25, patch: 0.7, freq: 2, soft: 0.2, fray: 0.15}
	if n := namedCoat(c.Name); n != nil {
		k = *n
	}
	if p, ok := processes[cmp.Or(c.On, k.on)]; ok {
		p = p.tinted(c.Color, c.Film, c.HasColor, c.HasFilm)
		k = coatKind{on: cmp.Or(c.On, k.on), rough: 0.92, process: &p}
	} else if c.HasColor {
		k.color, k.tip, k.film, k.shine = c.Color, c.Color.times(1.35), RGB{}, false
	}
	if c.On != "" && c.On != k.on {
		k.on, k.up, k.cavity, k.crease, k.edge = c.On, 1, 0, 0.25, 0
		if c.On == "low" || c.On == "high" {
			// The detail draws the coat's outline, so noise only frays it.
			k.patch, k.fray, k.soft = 0.15, 0, 0.3
		}
	}
	if c.Name == "" && k.on == "cavity" {
		// A colour in the hollows is most often meant as dirt, soot or tarnish: it follows them, and specks of it beside them read as camouflage.
		k.broad, k.patch, k.freq, k.soft = true, 0.6, 1.8, 0.45
	}
	if c.HasRough {
		k.rough = c.Roughness
	}
	if c.HasMetallic {
		k.metal = c.Metallic
	}
	c.kind = &k
	return c
}

// held is freq, or the highest frequency below it whose grain the texels hold: a coat in a coarse map has larger tufts rather than none.
func (l *Look) held(in *Point, freq float64) float64 {
	if in.Texel <= 0 {
		return freq
	}
	return min(freq, 0.55*l.Scale/in.Texel)
}

// settleLine is how far up a surface must face for half of it to be covered by the given amount of a coat that settles: a little lies here and there on what is level, half the amount reaches the shoulders of a dome, and all of it hangs under it too.
func settleLine(amount float64) float64 { return 1.6 - 1.9*amount - 1.4*amount*amount*amount*amount }

// powderLight is how far dust and dirt cover a light colour, on which a full coat of them reads as a stain.
const powderLight = 0.7

// powderThin is how far the least amount of dust and dirt hides what it lies on.
const powderThin = 0.5

// filmReach is how far below the coat's threshold its film still tints the surface.
const filmReach = 0.55

// lay covers s with the coat where its mask is above the amount's threshold.
func (c *Coat) lay(s *Sample, in *Point, q [3]float64, l *Look) {
	k := c.kind
	if k.process != nil {
		c.grow(s, in, l)
		return
	}
	seed := l.Seed + 0x71c9 + uint64(k.freq*4096)
	sheer := 1.0
	// What settled as a film varies slowly and has no grain: in so thin a layer either would read as spots.
	film, octaves := k.broad || k.powder, 4
	if film {
		octaves = 2
		if l.drift > l.Scale {
			q = scaled(in.P, 1/l.drift)
			broad := *l
			broad.Scale = l.drift
			l = &broad
		}
		// It lies as a film, thicker here and thinner there, for patches with an edge, and bare leather or cloth between them, would read as stains.
		thin := *k
		thin.patch, thin.fray, thin.soft = 0.2*k.patch, 0, 1.5*k.soft
		if k.on == "up" {
			// What faces up is covered fully, and the slope beside it thins the edge by itself.
			thin.soft = k.soft
		}
		if k.on == "noise" {
			thin.patch, thin.soft = 0.35*k.patch, max(0.9, thin.soft)
		}
		if k.on == "cavity" && k.broad && in.Metal > 0.5 && k.metal < 0.5 {
			// Metal tarnishes before anything grows on it: a colour right beside the bare metal reads as paint.
			thin.film = RGB{0.42, 0.35, 0.29}
		}
		k = &thin
	}
	if k.powder {
		// A little of it is thin too, so that what lies below shows through, and not a few spots of a thick layer.
		sheer = lerp(1, powderLight, Lightness(in.Base)) * lerp(powderThin, 1, step(0.1, 0.5, c.Amount))
	}
	m, hold := 0.0, 1.0
	open, curv, seen := c.around(in)
	switch k.on {
	case "up":
		m = k.up*(in.Up-settleLine(c.Amount)+k.down*c.Amount) + k.cavity*(1-open) + k.crease*s.Shade + k.edge*max(0, in.Curv, in.Lean*4*(1-in.Lean))
	case "cavity":
		// What lies open stays clean: noise only frays the coat where there is a hollow to hold it.
		deep := 1.5*(1-open) - 0.7*in.Curv + 0.6*s.Shade + 0.6*in.Nest
		m, hold = deep-0.2, clamp01(4*deep)
	case "edge":
		m = 2.2*max(curv, 0.5*in.Rim) - 0.1
		if seen {
			// Hands and weather do not reach an edge that another part covers.
			m -= 1.5 * max(0, 0.6-open)
		}
		if c.Name == "" {
			// A colour of one's own stays on the edges: flecks of it on a flat face read as spilt paint.
			hold = clamp01(5 * max(curv, 0.5*in.Rim))
		}
	case "low":
		m = in.Low*2 - 1
	case "high":
		m = 1 - in.Low*2
	default:
		m = -0.05 + 0.30*in.Up
		if k.clump > 0 {
			m += k.clump * (noise(scaled(q, 0.55), seed+41) + 0.5*noise(scaled(q, 1.3), seed+42))
		}
	}
	if (k.on == "low" || k.on == "high") && in.Low < 0 {
		return
	}
	// The threshold runs from above anything the mask reaches at amount 0 to below everything at 1.
	th := lerp(1.25, -0.95, c.Amount)
	if k.on == "cavity" && c.Amount > 0.5 {
		// It fills the hollows from the bottom up, and lies on everything only at the very end.
		th = lerp(0.15, -0.17, min(1, (c.Amount-0.5)/0.45))
		if c.Amount > 0.95 {
			th, hold = lerp(th, -0.95, (c.Amount-0.95)/0.05), 1
		}
	}
	if k.broad && k.on == "cavity" && c.Amount <= 0.95 {
		// Its soft edge needs room above the line.
		th = lerp(0.70, 0, 2*c.Amount)
		if c.Amount > 0.5 {
			th = lerp(0, -0.17, (c.Amount-0.5)/0.45)
		}
	}
	if k.powder && k.on == "cavity" && c.Amount <= 0.5 {
		// A little dirt shows in every deep hollow.
		th = lerp(0.70, 0.15, 2*c.Amount)
	}
	if k.powder && k.on == "noise" {
		// Without a hollow or a top to gather on it lies all over, thicker where the noise is.
		th = lerp(0.35, -1.1, c.Amount)
	}
	if k.on == "up" {
		// The mask holds the line already.
		th = 0
	}
	stains := k.film != RGB{} && !s.heightOnly
	reach := k.patch*1.2 + k.fray
	if stains {
		reach = max(reach, k.patch*1.2+filmReach)
	}
	if m+reach < th {
		return
	}
	m += l.fbm(in, q, k.freq, octaves, seed) * k.patch * 1.35 * hold
	// Deep inside the coat is thick; towards its edge it thins out, and fine noise takes over.
	body := step(th-0.05, th+0.55, m)
	fine := 0.0
	if k.fray > 0 {
		fine = l.fbm(in, q, l.held(in, k.freq*8.5), 3, seed+3) * hold
	}
	w := l.soft(in, k.soft)
	cover := step(th, th+w, m+k.fray*fine*(1.2-body))
	if stains {
		s.Color = s.Color.toward(s.Color.mul(k.film), 0.75*hold*step(th-filmReach, th+0.10, m+0.2*fine))
	}
	if cover == 0 {
		return
	}
	freq := k.fine
	if freq == 0 {
		freq = k.freq * 9
	}
	tuft := 0.0
	if !film {
		tuft = l.fbm(in, q, l.held(in, freq), 3, seed+7)
	}
	pad := 1.0
	if k.cushion > 0 {
		// Cushions stand side by side, each a dome with a dark valley round it, which coarse texels cannot hold.
		f := l.held(in, k.cushion)
		c := cells(scaled(l.bend(q, f*0.8, 0.25/f, seed+31), f), seed+32)
		pad = math.Sqrt(clamp01(1 - c.centre*c.centre*1.5))
	}
	s.Height += l.Scale * cover * (k.thick*(0.3+body)*pad + k.bump*tuft)
	s.Shade *= 1 - 0.7*cover
	if s.heightOnly {
		return
	}
	if k.shine {
		t := 0.75 * cover
		s.Color = s.Color.toward(s.Color.mul(k.tip), t)
		s.Rough += k.rough * t
		return
	}
	tone := clamp01(0.45 + 1.0*l.fbm(in, q, k.freq*0.8, 3, seed+13) + 0.9*tuft)
	if film {
		tone = clamp01(0.45 + 0.5*l.fbm(in, q, k.freq*0.8, octaves, seed+13))
	}
	if k.cushion > 0 {
		tone = clamp01(0.15 + 0.5*pad + 0.5*l.fbm(in, q, k.freq*0.8, 2, seed+13) + 0.6*tuft)
	}
	col := k.color.toward(k.tip, tone)
	// A coat's own light comes from its tufts: dark between them, bright on their tips.
	col = col.times(1 + 0.6*tuft)
	if k.clump > 0 {
		col = col.times(1 + 0.45*noise(scaled(q, 1.1), seed+43))
	}
	if k.dry > 0 {
		col = col.toward(col.mul(RGB{1.5, 1.05, 0.8}), k.dry*step(0.05, 0.45, l.fbm(in, q, k.freq*0.7, 2, seed+21))).times(0.66 + 0.4*body)
	}
	if stains && k.broad {
		col = col.toward(col.mul(RGB{0.55, 0.42, 0.34}), 1-body)
	}
	if k.powder {
		// It lay down unevenly, so what is below shows through here and there.
		sheer *= clamp01(0.84 + 0.45*l.fbm(in, q, k.freq*0.55, 2, seed+17))
	}
	s.Color = s.Color.toward(col, sheer*cover)
	s.Rough = lerp(s.Rough, k.rough, cover)
	s.Metal = lerp(s.Metal, k.metal, cover)
}
