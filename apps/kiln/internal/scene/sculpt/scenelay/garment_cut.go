package scenelay

import (
	"math"
	"strings"
)

// CutSpec is what a garment changes of its style (Cuts), as its `cut` writes it. Lengths are metres, heights the sculpt's y, and every key left out follows from the body: a number that suits a child suits a giant.
type CutSpec struct {
	// Neckline is round or v, and Collar none, stand, shawl or fold. Front is open, closed, buttoned or crossed. Pockets are none, welt or patch, and buttons round or knots (ButtonStyle).
	Neckline    string `yaml:"neckline"`
	Collar      string `yaml:"collar"`
	Front       string `yaml:"front"`
	Pockets     string `yaml:"pockets"`
	ButtonStyle string `yaml:"buttonStyle"`
	// Depth is how far below the throat a v or a crossed front reaches, and Open how far apart the edges of an open one stand.
	Depth *float64 `yaml:"depth"`
	Open  *float64 `yaml:"open"`
	// Hem is the height of the lower edge, Top that of the upper one of what hangs from the waist, and Waist where the cloth is drawn in, as under a belt.
	Hem   *float64 `yaml:"hem"`
	Top   *float64 `yaml:"top"`
	Waist *float64 `yaml:"waist"`
	// Slits open the sides that far up from the hem, and Corner rounds the corners between front and hem.
	Slits  *float64 `yaml:"slits"`
	Corner *float64 `yaml:"corner"`
	// Ease is the room between body and cloth. ButtonSize and EmblemSize are how wide a button and the round ornament are.
	Ease       *float64 `yaml:"ease"`
	ButtonSize *float64 `yaml:"buttonSize"`
	EmblemSize *float64 `yaml:"emblemSize"`
	// Flare is how far out the cloth goes for each metre it falls; below 0 it follows the body in. SleeveFlare is how sleeves widen towards the cuff, Sleeves how much of the arm they cover, 0 to 1, and Folds how strongly the cloth gathers, 0 to 1.
	Flare       *float64 `yaml:"flare"`
	SleeveFlare *float64 `yaml:"sleeveFlare"`
	Sleeves     *float64 `yaml:"sleeves"`
	Folds       *float64 `yaml:"folds"`
	// Buttons is how many run down the front.
	Buttons *int `yaml:"buttons"`
	// Back and Chest are the motif of a round ornament there, and HemBand that of a band along the hem, all in MotifColor.
	Back        string `yaml:"back"`
	Chest       string `yaml:"chest"`
	HemBand     string `yaml:"hemBand"`
	ButtonColor string `yaml:"buttonColor"`
	MotifColor  string `yaml:"motifColor"`
	// Arms, Legs and Head name the limbs when their own names don't tell them apart from the body.
	Arms string `yaml:"arms"`
	Legs string `yaml:"legs"`
	Head string `yaml:"head"`
}

// Limb is an arm or a leg: its centre line from the body outwards, its radius along that, and its solid.
type Limb struct {
	Line   []Vec
	Radius []float64
	Solid  Solid
	Lo, Hi Vec
}

// Figure is the body a garment is cut for, standing along +y and facing +z: the trunk, which fills the box from Lo to Hi, and the limbs and the head that stick out of it. Floor is the height it stands on, and Worn are the garments it has on already.
type Figure struct {
	Trunk  Solid
	Lo, Hi Vec
	Head   Solid
	Arms   []Limb
	Legs   []Limb
	Floor  float64
	Worn   []*Garment
	// Resolution is how many voxels the garment is sampled at along its longest side, 0 when nothing says: cloth nobody gave a thickness is thick enough for that.
	Resolution int
	// Parts is how many parts the trunk is made of: the distance to one of many is dear (sound).
	Parts int
}

// GarmentStyles are the cuts a garment can start from, in the order the spec lists them.
var GarmentStyles = []string{"waistcoat", "jacket", "shirt", "robe", "apron", "skirt", "trousers", "cape"}

// style is a cut's defaults: heights as parts of the trunk's own, hem and top up from its lower end, below 0 as parts of the way down from there to the floor, and widths as parts of half its breadth.
type style struct {
	neckline, collar, front, pockets string
	hem, top                         float64
	flare, open, corner              float64
	sleeves, sleeveFlare             float64
	ease, folds                      float64
	buttons                          int
	// low says that it starts at the waist.
	low bool
}

var styles = map[string]style{
	"waistcoat": {neckline: "v", front: "open", hem: .2, flare: -.55, open: .42, corner: .3, ease: .03, folds: 0, pockets: "none"},
	"jacket":    {neckline: "v", collar: "fold", front: "buttoned", hem: -.04, flare: -.12, sleeves: .93, ease: .06, folds: .35, pockets: "welt", buttons: 3, corner: .12},
	"shirt":     {neckline: "round", collar: "fold", front: "buttoned", hem: .02, flare: -.3, sleeves: .95, ease: .04, folds: .35, pockets: "none", buttons: 5},
	"robe":      {neckline: "v", front: "crossed", hem: -.88, flare: .1, sleeves: .9, sleeveFlare: .28, ease: .07, folds: .4, pockets: "none"},
	"apron":     {neckline: "round", front: "closed", hem: -.35, flare: .05, ease: .05, folds: .2, pockets: "patch"},
	"skirt":     {neckline: "round", front: "closed", hem: -.45, top: .42, flare: .35, ease: .03, folds: .5, pockets: "none", low: true},
	"trousers":  {neckline: "round", front: "closed", hem: -.9, top: .42, flare: -.32, ease: .06, folds: .3, pockets: "none", low: true},
	"cape":      {neckline: "round", front: "open", hem: -.6, flare: .2, open: .6, ease: .06, folds: .5, pockets: "none"},
}

// plan is a cut with every length worked out for one body.
type plan struct {
	name             string
	style            style
	c                Vec
	half, tall       float64
	ease, thick      float64
	hem, top, waist  float64
	drawn            bool
	flare            float64
	open, corner     float64
	throat, v        float64
	side, sideAt     float64
	lapel            float64
	neckGap          float64
	slits            float64
	sleeves, widen   float64
	folds            float64
	collar           float64
	arms             []hole
	pocket           [4]float64
	apronTop, bib    float64
	buttons          int
	knots            bool
	buttonSize       float64
	emblem, hemBand  float64
	hemStart         float64
	cuffs            []cuff
	frontAt, strapAt float64
	// pleats are the folds the cloth is laid in, nil for the few it hangs in by itself (folds), held how far over and under the waist the belt holds them flat, and hemWide how wide the hem is, 0 without one.
	pleats  *Folds
	held    float64
	hemWide float64
}

// hole is where an arm comes out of the trunk: a place on its centre line, the direction it takes and its radius there.
type hole struct {
	at, dir Vec
	r       float64
}

// cuff is how far along each arm's centre line its sleeve ends.
type cuff struct{ from, end float64 }

func (c *CutSpec) orZero() *CutSpec {
	if c == nil {
		return &CutSpec{}
	}
	return c
}

func word(s, or string) string {
	if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
		return s
	}
	return or
}

// oneOf refuses v unless it is one of want.
func oneOf(key, v string, want ...string) error {
	for _, w := range want {
		if v == w {
			return nil
		}
	}
	return &Error{Key: key, Index: -1, Msg: "unknown " + key + " " + v, Fix: "write one of " + strings.Join(want, ", ")}
}

// CutWords are the words the keys of a cut choose from.
var CutWords = map[string][]string{
	"neckline":    {"round", "v"},
	"collar":      {"none", "stand", "shawl", "fold"},
	"front":       {"open", "closed", "buttoned", "crossed"},
	"pockets":     {"none", "welt", "patch"},
	"buttonStyle": {"round", "knot"},
}

// measure works the cut out for the body f.
func measure(f *Figure, name string, c *CutSpec, thickness float64) (*plan, error) {
	c = c.orZero()
	name = word(name, GarmentStyles[0])
	st, ok := styles[name]
	if !ok {
		return nil, &Error{Key: "style", Index: -1, Msg: "unknown garment " + name, Fix: "write one of " + strings.Join(GarmentStyles, ", ")}
	}
	st.neckline, st.collar, st.front, st.pockets = word(c.Neckline, st.neckline), word(c.Collar, word(st.collar, "none")), word(c.Front, st.front), word(c.Pockets, st.pockets)
	for _, e := range []error{
		oneOf("neckline", st.neckline, CutWords["neckline"]...),
		oneOf("collar", st.collar, CutWords["collar"]...),
		oneOf("front", st.front, CutWords["front"]...),
		oneOf("pockets", st.pockets, CutWords["pockets"]...),
		oneOf("buttonStyle", word(c.ButtonStyle, "round"), CutWords["buttonStyle"]...),
	} {
		if e != nil {
			return nil, e
		}
	}
	for _, v := range []struct {
		key   string
		v     *float64
		least float64
		most  float64
		say   string
	}{
		{"depth", c.Depth, 0, math.Inf(1), "give how far below the throat it reaches in metres, or drop it"},
		{"open", c.Open, 0, math.Inf(1), "give how far apart the front's edges stand in metres, or drop it"},
		{"slits", c.Slits, 0, math.Inf(1), "give how high the side slits go in metres, or drop it"},
		{"corner", c.Corner, 0, math.Inf(1), "give the radius of the front's corners in metres, or drop it"},
		{"sleeves", c.Sleeves, 0, 1, "give the part of the arm they cover, from 0 to 1"},
		{"sleeveFlare", c.SleeveFlare, 0, 1, "give how far the sleeve widens for each metre of its length, from 0 to 1"},
		{"flare", c.Flare, -10, 2, "give how far out the cloth goes for each metre it falls, such as 0.2, or below 0 to follow the body"},
		{"ease", c.Ease, 0, math.Inf(1), "give the room between body and cloth in metres, or drop it"},
		{"folds", c.Folds, 0, 1, "give how strongly the cloth gathers, from 0 to 1"},
		{"buttonSize", c.ButtonSize, 1e-6, math.Inf(1), "give a button's width in metres, or drop it"},
		{"emblemSize", c.EmblemSize, 1e-6, math.Inf(1), "give the ornament's width in metres, or drop it"},
		{"hem", c.Hem, math.Inf(-1), math.Inf(1), "give the height of the lower edge"},
		{"top", c.Top, math.Inf(-1), math.Inf(1), "give the height of the upper edge"},
		{"waist", c.Waist, math.Inf(-1), math.Inf(1), "give the height where the cloth is drawn in"},
	} {
		if v.v != nil && (!(*v.v >= v.least) || !(*v.v <= v.most) || math.IsInf(*v.v, 0)) {
			return nil, &Error{Key: v.key, Index: -1, Msg: v.key + " is out of range", Fix: v.say}
		}
	}
	or := func(v *float64, d float64) float64 {
		if v != nil {
			return *v
		}
		return d
	}
	f.fit()
	p := &plan{name: name, style: st, c: mul(add(f.Lo, f.Hi), .5), half: (f.Hi[0] - f.Lo[0]) / 2, tall: f.Hi[1] - f.Lo[1]}
	if !(p.half > 0) || !(p.tall > 0) {
		return nil, &Error{Key: "on", Index: -1, Msg: "the body is flat", Fix: "name the parts of the trunk it is worn on"}
	}
	p.thick = thickness
	if p.thick == 0 {
		p.thick = .05 * p.half
	}
	if !(p.thick > 0) || p.thick > p.half {
		return nil, &Error{Key: "thickness", Index: -1, Msg: "a garment's thickness is between 0 and half the body's width", Fix: "drop thickness, or give the cloth's in metres, such as 0.008"}
	}
	p.ease = or(c.Ease, st.ease*p.half)
	drop := max(f.Lo[1]-f.Floor, 0)
	height := func(part float64) float64 {
		if part < 0 {
			return f.Lo[1] + part*drop + .04*p.tall
		}
		return f.Lo[1] + part*p.tall
	}
	p.hem, p.top = or(c.Hem, height(st.hem)), or(c.Top, height(st.top))
	p.waist, p.drawn = or(c.Waist, height(.42)), c.Waist != nil || name == "apron"
	p.flare = or(c.Flare, st.flare)
	p.folds = or(c.Folds, st.folds)
	p.corner = or(c.Corner, st.corner*p.half)
	p.open = or(c.Open, st.open*p.half)
	if st.front != "open" {
		p.open = 0
	}
	p.slits = or(c.Slits, 0)
	p.sleeves, p.widen = or(c.Sleeves, st.sleeves), or(c.SleeveFlare, st.sleeveFlare)
	if st.low || name == "apron" || name == "cape" {
		if p.sleeves > 0 {
			return nil, &Error{Key: "sleeves", Index: -1, Msg: "a " + name + " has no sleeves", Fix: "drop sleeves, or wear it over a shirt"}
		}
	}
	p.throats(f)
	if p.hem >= p.top && st.low || !st.low && p.hem >= p.throat {
		return nil, &Error{Key: "hem", Index: -1, Msg: "the hem lies above the garment's upper edge", Fix: "give hem a height below it, or drop it"}
	}
	depth := .42 * (p.throat - p.hem)
	if name != "waistcoat" {
		depth = .3 * min(p.throat-p.hem, p.tall)
	}
	p.v = p.throat
	if st.neckline == "v" || st.front == "crossed" {
		p.v = p.throat - or(c.Depth, depth)
	}
	p.collar = .24 * p.half
	for _, a := range f.Arms {
		p.arms = append(p.arms, f.leaves(&a))
	}
	p.straps()
	p.sleeved(f)
	p.pocket = [4]float64{.48 * p.half, p.hem + .3*(p.throat-p.hem), .24 * p.half, .05 * p.half}
	if st.pockets == "patch" {
		p.pocket = [4]float64{.42 * p.half, min(p.hem+.55*(p.waist-p.hem), p.waist-.35*p.half), .24 * p.half, .25 * p.half}
	}
	p.bib = p.throat - .22*(p.throat-p.waist)
	p.apronTop = p.waist
	p.buttons = st.buttons
	if st.front == "closed" {
		// Nothing is done up where nothing opens.
		p.buttons = 0
	}
	if c.Buttons != nil {
		p.buttons = *c.Buttons
	}
	if p.buttons < 0 || p.buttons > 40 {
		return nil, &Error{Key: "buttons", Index: -1, Msg: "a front has from 0 to 40 buttons", Fix: "give how many run down the front, such as 3"}
	}
	p.knots = word(c.ButtonStyle, "round") == "knot"
	p.buttonSize = or(c.ButtonSize, .15*p.half)
	p.emblem = or(c.EmblemSize, .85*p.half)
	return p, nil
}

// fit draws the trunk's box in to the trunk itself, which cuts may have left smaller than its parts are.
func (f *Figure) fit() {
	n := [3]int{24, 60, 24}
	lo, hi := f.Hi, f.Lo
	var size Vec
	for k := range 3 {
		size[k] = (f.Hi[k] - f.Lo[k]) / float64(n[k])
	}
	half := norm(size) / 2
	for z := range n[2] {
		for y := range n[1] {
			for x := range n[0] {
				q := Vec{f.Lo[0] + (float64(x)+.5)*size[0], f.Lo[1] + (float64(y)+.5)*size[1], f.Lo[2] + (float64(z)+.5)*size[2]}
				d := f.Trunk(q)
				if d >= 0 {
					continue
				}
				// The ball about q that the trunk holds.
				r := min(-d, half)
				for k := range 3 {
					lo[k], hi[k] = min(lo[k], q[k]-r), max(hi[k], q[k]+r)
				}
			}
		}
	}
	for k := range 3 {
		if lo[k] < hi[k] {
			f.Lo[k], f.Hi[k] = max(f.Lo[k], lo[k]), min(f.Hi[k], hi[k])
		}
	}
}

// hole is the radius of the arm hole about a.
func (p *plan) hole(a *hole) float64 { return 1.12*a.r + p.ease }

// straps leaves cloth on the shoulders between the neck and the arms: the holes give way outwards, and a v no wider than that keeps its edge inside them.
func (p *plan) straps() {
	p.lapel = .92 * p.side
	strap := .2 * p.half
	for k := range p.arms {
		a := &p.arms[k]
		x := a.at[0] - p.c[0]
		if need := p.side + strap - (math.Abs(x) - p.hole(a)); need > 0 && p.sleeves == 0 {
			a.at[0] += math.Copysign(min(need, .55*a.r), x)
		}
		p.lapel = min(p.lapel, max(math.Abs(a.at[0]-p.c[0])-p.hole(a)-strap, .25*p.half))
	}
}

// throats finds where the neck stands on the trunk: the throat in front, and the side of the neck on the shoulder.
func (p *plan) throats(f *Figure) {
	p.neckGap = p.ease + .06*p.half
	p.throat, p.side, p.sideAt = f.Hi[1], .45*p.half, f.Hi[1]
	if f.Head == nil {
		return
	}
	const steps = 200
	// The face of the trunk at each height, from below to where the neck or the head comes within reach of it.
	for k := range steps {
		y := f.Lo[1] + p.tall*(.4+.6*float64(k)/steps)
		z, ok := march(f.Trunk, Vec{p.c[0], y, f.Hi[2] + .1*p.half}, Vec{0, 0, -1}, f.Hi[2]-p.c[2]+.1*p.half)
		if !ok {
			break
		}
		if f.Head(z) < p.neckGap {
			p.throat = y
			break
		}
	}
	// The top of the trunk from the middle outwards, to where it leaves the neck.
	for k := range steps {
		x := p.half * float64(k) / steps
		q, ok := march(f.Trunk, Vec{p.c[0] + x, f.Hi[1] + .1*p.half, p.c[2]}, Vec{0, -1, 0}, p.tall)
		if ok && f.Head(q) >= p.neckGap {
			p.side, p.sideAt = max(x, .15*p.half), q[1]
			break
		}
	}
	p.sideAt = max(p.sideAt, p.throat+.02*p.tall)
}

// march goes from p along d to the solid's surface, at most far.
func march(s Solid, p, d Vec, far float64) (Vec, bool) {
	t := 0.0
	for range 300 {
		q := add(p, mul(d, t))
		h := s(q)
		if h < 1e-5 {
			return q, true
		}
		if t += max(.8*h, 1e-4); t > far {
			break
		}
	}
	return p, false
}

// leaves is where the limb's centre line comes out of the trunk.
func (f *Figure) leaves(l *Limb) hole {
	line := resample(l, .02*(f.Hi[0]-f.Lo[0]))
	at := 0
	for k := range line.Line {
		if f.Trunk(line.Line[k]) >= 0 {
			at = k
			break
		}
	}
	r := line.Radius[at]
	// The direction over about a radius, so that a bend at the shoulder turns the hole only a little.
	to, walked := at, 0.0
	for to < len(line.Line)-1 && walked < r {
		walked += norm(sub(line.Line[to+1], line.Line[to]))
		to++
	}
	dir := unit(sub(line.Line[to], line.Line[at]))
	if dir == (Vec{}) {
		dir = unit(sub(line.Line[at], mul(add(f.Lo, f.Hi), .5)))
	}
	return hole{at: line.Line[at], dir: dir, r: r}
}

// resample is the limb with a place at least every step along its line.
func resample(l *Limb, step float64) *Limb {
	out := &Limb{Solid: l.Solid, Lo: l.Lo, Hi: l.Hi, Line: []Vec{l.Line[0]}, Radius: []float64{l.Radius[0]}}
	for k := 1; k < len(l.Line); k++ {
		n := max(1, int(math.Ceil(norm(sub(l.Line[k], l.Line[k-1]))/step)))
		for j := 1; j <= n; j++ {
			t := float64(j) / float64(n)
			out.Line = append(out.Line, lerp(l.Line[k-1], l.Line[k], t))
			out.Radius = append(out.Radius, l.Radius[k-1]+(l.Radius[k]-l.Radius[k-1])*t)
		}
	}
	return out
}

// sleeved works out where the sleeves start and end along the arms.
func (p *plan) sleeved(f *Figure) {
	for k := range f.Arms {
		a := &f.Arms[k]
		from, _, _ := a.along(p.arms[k].at)
		total := a.length()
		p.cuffs = append(p.cuffs, cuff{from: from, end: from + p.sleeves*(total-from)})
	}
}

func (l *Limb) length() float64 {
	sum := 0.0
	for k := 1; k < len(l.Line); k++ {
		sum += norm(sub(l.Line[k], l.Line[k-1]))
	}
	return sum
}

// along is how far down the limb p lies, past its end when it lies beyond that, its distance to the centre line and the radius there.
func (l *Limb) along(p Vec) (s, d, r float64) {
	d = math.Inf(1)
	r = l.Radius[0]
	walked := 0.0
	for k := 1; k < len(l.Line); k++ {
		ab := sub(l.Line[k], l.Line[k-1])
		n := norm(ab)
		if n < 1e-9 {
			continue
		}
		t := dot(sub(p, l.Line[k-1]), ab) / (n * n)
		u := clamp01(t)
		if e := norm(sub(p, lerp(l.Line[k-1], l.Line[k], u))); e < d {
			d, r = e, l.Radius[k-1]+(l.Radius[k]-l.Radius[k-1])*u
			if k == len(l.Line)-1 && t > 1 {
				u = t
			}
			if k == 1 && t < 0 {
				u = t
			}
			s = walked + u*n
		}
		walked += n
	}
	return s, d, r
}
