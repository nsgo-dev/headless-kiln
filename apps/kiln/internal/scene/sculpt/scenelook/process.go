package scenelook

import (
	"math"
	"slices"
)

// Water is how wet a point is by the water that runs over the whole model (scenewater.Film) from the material called From, or from the coat's own for "": Source is what gathers there, Run what came down from above, Hang the drops at a lower edge, Rub how far the point stands proud as an edge does and Worn how far as a whole limb or bulge does. At is the point in the model's space, whatever frame the surface is drawn in.
type Water struct {
	From                         string
	Source, Run, Hang, Rub, Worn float64
	At                           [3]float64
}

// process is a coat that grows where water stands and runs: a dark film first, then a crust that is deep in colour where it is thin and pale where it is thick, with streaks below the hollows it came from.
type process struct {
	film, deep, bright, pale RGB
	// vein is the crust that sits in seams and grooves, and haze a thin bloom in patches on what is sheltered, through which the metal shows, neither when 0.
	vein, haze RGB
	// gild is the power that takes the brightness of the metal to that of its rubbed crowns, which are paler and more yellow than the rest, 0 for one and a half times as bright.
	gild float64
	// stain is what its run-off multiplies the colour of another material by.
	stain RGB
	// source and run weigh what gathers and what comes down, and usual is what an amount of 0.5 adds everywhere: enough for a crust in the hollows, while what lies open keeps its metal under a thin film.
	source, run, usual float64
	// soft is set for a stain that soaks into stone: it colours what it lies on and has neither a dark film of its own nor bare places hands brighten.
	soft bool
	// dyed is set for a film in a colour of the author's own, which hides more of the metal than a tarnish does.
	dyed bool
}

var processes = map[string]process{
	"patina": {film: RGB{0.034, 0.019, 0.009}, deep: RGB{0.040, 0.070, 0.050}, bright: RGB{0.070, 0.175, 0.130}, pale: RGB{0.190, 0.320, 0.240}, vein: RGB{0.028, 0.185, 0.145}, haze: RGB{0.190, 0.270, 0.175}, gild: 0.66, stain: RGB{0.52, 0.86, 0.76}, source: 1, run: 0.75, usual: 0.22},
	// Stone out of doors (soak): film is the soot in its carving and bright the algae.
	"weather": {film: RGB{0.060, 0.052, 0.040}, deep: RGB{0.070, 0.062, 0.046}, bright: RGB{0.085, 0.100, 0.045}, pale: RGB{0.150, 0.160, 0.095}, stain: RGB{0.66, 0.62, 0.52}, soft: true, source: 0.9, run: 0.85, usual: 0.10},
	"rust":    {film: RGB{0.026, 0.012, 0.008}, deep: RGB{0.060, 0.019, 0.009}, bright: RGB{0.190, 0.058, 0.016}, pale: RGB{0.360, 0.140, 0.038}, stain: RGB{0.80, 0.50, 0.29}, source: 0.95, run: 0.95, usual: 0.26},
}

// IsProcess reports whether where names a process rather than a place.
func IsProcess(where string) bool { _, ok := processes[where]; return ok }

const (
	// processReach is how wide the hollows are in which a process starts, and processGrain how wide its streaks, as shares of the longest side.
	processReach = 1.0 / 60
	processGrain = 1.0 / 110
	// processGroove is how wide the seams and grooves are in which it sits first, as a share of processReach.
	processGroove = 0.16
)

// ProcessReach is how wide the hollows are in metres in which a process starts on a model whose longest side is span.
func ProcessReach(span float64) float64 { return span * processReach }

// GrooveReach is how wide the seams and grooves are in metres in which a process sits first on a model whose longest side is span.
func GrooveReach(span float64) float64 { return ProcessReach(span) * processGroove }

// FromSep parts the names in Coat.From.
const FromSep = "\n"

// tinted is the process with its crust in the colour c and its first film in the colour f, each where given.
func (p process) tinted(c, f RGB, hasColor, hasFilm bool) process {
	if hasColor {
		p.bright, p.deep, p.pale = c, c.times(0.38), c.times(1.25).toward(RGB{0.75, 0.75, 0.72}, 0.22)
		if (p.haze != RGB{}) {
			p.vein, p.haze = c, c.times(1.2).toward(RGB{0.45, 0.45, 0.43}, 0.2)
		}
		top := max(c[0], c[1], c[2], 1e-6)
		for k := range c {
			p.stain[k] = 0.4 + 0.5*c[k]/top
		}
	}
	if hasFilm {
		p.film, p.dyed = f, true
	}
	return p
}

// Waters are the materials from which the look's coats take their water, "" for the look's own, each once.
func (l *Look) Waters() []string {
	var out []string
	for i := range l.Coats {
		if c := &l.Coats[i]; c.kind.process != nil && !slices.Contains(out, c.From) {
			out = append(out, c.From)
		}
	}
	return out
}

func (in *Point) water(from string) (w Water, ok bool) {
	for i := range in.Waters {
		if in.Waters[i].From == from {
			return in.Waters[i], true
		}
	}
	return Water{At: in.P}, false
}

// grow lays a coat that is a process.
func (c *Coat) grow(s *Sample, in *Point, l *Look) {
	p := c.kind.process
	w, _ := in.water(c.From)
	open, curv, _ := c.around(in)
	size := l.grain
	if size <= 0 {
		size = l.Scale * 0.05
	}
	g := Look{Scale: size, Seed: l.Seed + 0x3a7d}
	q := scaled(w.At, 1/size)
	// A streak does not run on across the edge of a feather, a scale or a slate.
	lanes := q
	if id := in.Piece; id != 0 || in.Own != nil {
		if in.Own != nil {
			id = hash3(int64(in.Own.Shift[0]*4096), int64(in.Own.Shift[1]*4096), int64(in.Own.Shift[2]*4096), g.Seed)
		}
		lanes[0] += 40 * unit01(hash3(int64(id), 1, 0, g.Seed))
		lanes[2] += 40 * unit01(hash3(int64(id), 2, 0, g.Seed))
	}
	// Water draws streaks down whatever is steep, and blots on what is level.
	steep := 1 - in.Up*in.Up
	streak := g.fbm(in, [3]float64{lanes[0], lanes[1] * 0.06, lanes[2]}, 0.9, 4, 1)
	blot := g.fbm(in, q, 0.28, 4, 2)
	grain := g.fbm(in, q, 3.1, 4, 3)
	slow := g.fbm(in, scaled(w.At, 0.09/size), 1, 2, 4)
	// Broad lanes carry most of the water, narrow ones run within them. They only vary what comes down: where it grows is for the shape to say, and noise of its own would scatter it like camouflage.
	streak += 0.7 * g.fbm(in, [3]float64{lanes[0], lanes[1] * 0.1, lanes[2]}, 0.22, 2, 5)
	lane := lerp(0.8+0.4*blot, 0.35+0.75*step(-0.45, 0.6, streak), steep)
	if in.Piece != 0 || in.Own != nil {
		// Neighbours differ a little, and not as the squares of a chequerboard do.
		lane = lerp(lane, 0.72, 0.55)
	}
	if c.From != "" {
		c.stain(s, w.Run*lane*(0.85+0.5*blot), grain)
		return
	}
	hollow := clamp01(1.5*(1-open) - 0.15 - 0.5*max(0, curv) + 0.3*s.Shade + 0.45*max(0, -in.Curv) - 0.75*in.Corner)
	// Water stays between plates however thin they are, and what rubs them only meets their edges. Where a feather lies over the next is for the groove between them to say.
	hollow = clamp01(hollow + max(0.10*in.Nest, 0.42*in.Joint))
	groove := in.groove()
	// Drops that hang at a lower edge keep it wet.
	hollow = max(hollow, 0.35*w.Hang)
	// Water that runs over an edge wins over what rubs it.
	rub := clamp01(1.2*w.Rub+0.7*max(0, curv)+0.6*max(0, in.Curv)+0.8*max(in.Rim, rimWorn(in.Lean))) * (1 - 0.55*hollow) * (1 - 0.8*max(w.Run, w.Source, w.Hang)) * clamp01(0.9+0.5*blot+0.25*grain)
	worn := w.Worn * step(-0.25, 0.45, slow) * (1 - 0.7*hollow)
	// The amount moves from a first film in the deepest hollows to a crust over everything, rubbed places last.
	more := lerp(-0.30, p.usual, min(1, 2*c.Amount))
	if c.Amount > 0.5 {
		over := 2*c.Amount - 1
		more = p.usual + 0.5*over + (1.53-p.usual)*over*over
	}
	t := p.source*(0.85*hollow+0.40*w.Source) + p.run*w.Run*lane + 0.26*blot + 0.06*streak*steep + 0.05*grain - 0.75*rub - 0.34*worn + more
	film := step(-0.05, 0.58, t)
	crust := step(0.18, 0.95, t+0.10*grain)
	thick := step(0.35, 1.25, t)
	if p.soft {
		if !s.heightOnly {
			// Spray wets a thing round its foot.
			foot := 0.0
			if tall := in.Top - in.Foot; tall > 0 {
				foot = 1 - step(0, 0.3, (in.P[1]-in.Foot)/tall-0.08*blot-0.05*streak)
			}
			p.soak(s, hollow, max(groove, 0.6*max(0, -in.Curv)), clamp01(0.5*w.Source+w.Run*lane+0.5*w.Hang), foot, rub, 0.6*blot+0.35*grain+1.1*slow, streak*steep, min(1, 2*c.Amount), c.kind.rough)
		}
		return
	}
	s.Height += size * crust * (0.05 + 0.10*thick)
	if s.heightOnly {
		return
	}
	// Where nothing holds on, hands keep the metal brighter and smoother than the rest.
	bare := step(0.12, 0.7, max(rub, worn)) * (1 - film)
	crown := s.Color.times(1.5)
	if p.gild > 0 && s.Metal > 0.5 {
		// As much brighter in every channel: a power of each would turn bronze to grey.
		if l := s.Color.luma(); l > 0 {
			up := math.Pow(l, p.gild-1)
			crown = s.Color.times(up).mul(RGB{1, 1.05, 0.95})
			for k := range crown {
				crown[k] = min(crown[k], 0.98)
			}
		}
	}
	s.Color = s.Color.toward(crown, bare)
	s.Rough -= 0.13 * bare
	tint := 0.4
	if p.dyed {
		tint = 0.85
	}
	dark := s.Color.mul(RGB{0.58, 0.44, 0.28}).toward(p.film, tint)
	s.Color = s.Color.toward(dark, 0.75*film)
	s.Rough = lerp(s.Rough, max(s.Rough, 0.6), film)
	s.Metal *= 1 - 0.3*film
	if (p.haze != RGB{}) {
		// The bloom lies in patches as wide as a few feathers, drawn down where it is steep, and only on what is sheltered over some width: it leaves edges and grooves as they are.
		sheltered := clamp01(0.9*hollow + 0.7*w.Source + 0.55*w.Run + 0.25*max(0, -in.Up) - 0.5*rub - 0.5*worn + 0.5*more)
		patch := step(0.42, 0.95, sheltered+0.55*blot+0.30*streak*steep+0.12*grain)
		bloom := 0.62 * patch * (1 - in.Rim) * (1 - step(0, 0.4, groove))
		s.Color = s.Color.toward(p.haze, bloom)
		s.Rough = lerp(s.Rough, 0.8, bloom)
		s.Metal *= 1 - 0.75*bloom
	}
	// The thinner it is the more of the brown film shows in it, so green never meets bare metal.
	tone := clamp01(0.10 + 0.58*thick + 0.34*blot + 0.42*grain + 0.14*streak*steep)
	col := p.deep.toward(p.bright, step(0, 0.5, tone)).toward(p.pale, step(0.45, 1.05, tone))
	cover := crust * (0.6 + 0.4*thick)
	s.Color = s.Color.toward(col, cover)
	s.Rough = lerp(s.Rough, c.kind.rough, cover)
	s.Metal = lerp(s.Metal, c.kind.metal, cover)
	s.Shade *= 1 - 0.5*crust
	if (p.vein != RGB{}) && groove > 0 {
		// A groove is brown to black first, and green inside that: nothing rubs it, however much it lies on a crown.
		much := min(1, 2.2*c.Amount)
		oxide := much * step(0.02, 0.5, groove)
		s.Color = s.Color.toward(s.Color.mul(RGB{0.22, 0.19, 0.16}).toward(p.film, 0.5), 0.85*oxide)
		s.Rough = lerp(s.Rough, max(s.Rough, 0.62), oxide)
		s.Metal *= 1 - 0.4*oxide
		vein := much * step(0.34, 0.66, groove+0.16*blot+0.10*grain+0.22*(hollow+w.Run-worn))
		s.Color = s.Color.toward(p.vein.toward(p.pale, 0.35*step(0.1, 0.8, blot+0.4*grain)), (0.62+0.32*step(-0.3, 0.3, blot+0.6*grain))*vein)
		s.Rough = lerp(s.Rough, c.kind.rough, vein)
		s.Metal = lerp(s.Metal, c.kind.metal, 0.9*vein)
	}
}

// soak stains stone that stands out of doors: a broad unevenness all over, dark in the carving and below the edges that water runs from, green at the foot and where it stays wet, and pale on the edges the rain keeps clean. noise and streak vary it, much is how strong it is.
func (p *process) soak(s *Sample, hollow, groove, wet, foot, rub, noise, streak, much, rough float64) {
	s.Color = s.Color.toward(s.Color.mul(p.stain), 0.85*much*step(-0.25, 0.65, noise+0.5*streak+0.5*hollow))
	dark := much * step(0.10, 0.85, 0.75*hollow+0.9*groove+0.65*wet+0.15*noise+0.12*streak-0.35*rub)
	s.Color = s.Color.toward(s.Color.mul(RGB{0.42, 0.39, 0.33}).toward(p.film, 0.3), 0.85*dark)
	green := much * step(0.35, 1.05, 0.75*foot+0.35*wet+0.25*hollow+0.55*noise+0.2*streak-0.3*rub)
	s.Color = s.Color.toward(s.Color.mul(RGB{0.72, 0.84, 0.50}).toward(p.bright, 0.35), 0.8*green)
	s.Color = s.Color.toward(s.Color.times(1.22), 0.6*much*step(0.2, 0.9, rub)*(1-dark))
	s.Rough = lerp(s.Rough, max(s.Rough, rough), max(dark, green))
}

// stain colours another material where the coat's run-off of strength t comes down on it: it soaks in rather than lying on top.
func (c *Coat) stain(s *Sample, t, grain float64) {
	if s.heightOnly {
		return
	}
	p := c.kind.process
	t = clamp01(t * (0.5 + 1.2*c.Amount))
	soak := step(0.02, 0.75, t+0.05*grain)
	s.Color = s.Color.toward(s.Color.mul(p.stain), 0.9*soak)
	s.Color = s.Color.toward(p.bright.toward(p.pale, 0.5), 0.45*step(0.45, 1.1, t+0.25*grain))
	s.Rough = lerp(s.Rough, math.Max(s.Rough, 0.8), 0.6*soak)
}
