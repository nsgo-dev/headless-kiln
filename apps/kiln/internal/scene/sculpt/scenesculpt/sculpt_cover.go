package scenesculpt

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/coverlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// A cover lays one plate over a body again and again, in rows that overlap like roof tiles. The body is seen through a map of its surface: azimuth round an axis (or round a tube's own centre line) against the fraction of the way over the surface from its lower or rear end to its upper or front one, read off the distance field by rays. Rows are lines of equal fraction, so they follow whatever the field holds: a dome that is no ellipsoid, a cut rim, a tube that bends.

// SculptCover turns a panel, ellipsoid, box or sphere into plates laid over On, the name of a primitive or group before it, in rows from its lower end to its top along the axis Along (y when empty), or along a tube's centre line. A plate is Size wide and as long as its Form or outline makes it, stretched so that whole rows fit; with Rows the rows give the length. Overlap is the fraction of a plate's length the next row hides (negative leaves gaps), Lift the radians its free edge tips out (at least enough to clear the row below unless it is 0 or less), From and To the stretch covered as fractions of the way, and Around the stretch of azimuth, in radians from +Z towards +X for rows along y, and from +Y for the others. Stagger is how much of a plate every other row is shifted by, a half when nil. Jitter varies each plate's size, turn, lift and corners by a hash of the seeds and its place, and Colors are the colours plates draw from.
type SculptCover struct {
	On      string      `yaml:"on"`
	Along   string      `yaml:"along"`
	Form    string      `yaml:"form"`
	Size    float64     `yaml:"size"`
	Rows    int         `yaml:"rows"`
	Overlap *float64    `yaml:"overlap"`
	Lift    *float64    `yaml:"lift"`
	From    float64     `yaml:"from"`
	To      *float64    `yaml:"to"`
	Around  *[2]float64 `yaml:"around"`
	Stagger *float64    `yaml:"stagger"`
	Jitter  float64     `yaml:"jitter"`
	Colors  []string    `yaml:"colors"`
	Seed    int64       `yaml:"seed"`
}

// SculptCoverForms are the outlines a cover gives a panel that has none, and SculptCoverAxes the ways its rows run.
var (
	SculptCoverForms = []string{"plate", "scale", "feather", "shingle"}
	SculptCoverAxes  = []string{"x", "y", "z", "-x", "-y", "-z"}
)

// SculptCoverMaxRows is the most rows one cover lays over one body.
const SculptCoverMaxRows = 1024

// coverForm is a plate's outline in units of its half-width and half-length, its free edge at v = -1, its length over its width and the overlap it reads best with. The hidden end of one with deep notches reaches past 1, or a low camera would see the body through them over the top of the row below. Every outline is widest where one row alone hides the body, so neighbours close there.
type coverForm struct {
	outline         [][]float64
	aspect, overlap float64
}

var coverForms = map[string]coverForm{
	"plate":   {[][]float64{{-.9, 1.35}, {.9, 1.35}, {1, .3}, {.9, -.1}, {.8, -.5}, {.42, -1}, {-.42, -1}, {-.8, -.5}, {-.9, -.1}, {-1, .3}}, 1.05, .42},
	"scale":   {[][]float64{{-.9, 1}, {.9, 1}, {1, .3}, {1, -.15}, {.9, -.52}, {.66, -.79}, {.35, -.95}, {0, -1}, {-.35, -.95}, {-.66, -.79}, {-.9, -.52}, {-1, -.15}, {-1, .3}}, 1.15, .45},
	"feather": {[][]float64{{-.6, 1}, {.6, 1}, {1, .3}, {.98, -.2}, {.8, -.6}, {.42, -.88}, {0, -1}, {-.42, -.88}, {-.8, -.6}, {-.98, -.2}, {-1, .3}}, 2.4, .5},
	"shingle": {[][]float64{{-1, 1}, {1, 1}, {1, -1}, {-1, -1}}, 1.5, .35},
}

// CoverBody is one solid a cover lies on, in sculpt space: its distance without detail, whether a point lies inside another solid, what it moves with at a point, its box, and a tube's centre line. Side is the axis of the mirror plane when the plates cover only the half the file writes and are mirrored with it, else -1, and Sign that half's side of the plane.
type CoverBody struct {
	Dist    func(p [3]float64) float64
	Blocked func(p [3]float64) bool
	// Solid is the group whose solid the body is blended into, -1 for the main one, and Beside whether another part of that is nearer to p than the body.
	Solid  int
	Beside func(p [3]float64) bool
	Bind   func(p [3]float64) CoverBind
	Lo, Hi [3]float64
	Line   [][3]float64
	Side   int
	Sign   float64
	coverSeat
}

// CoverBind is what a body moves with at a point: a bone and the bone of its reflection by name, or the bones of a chain.
type CoverBind struct {
	Bone, MirrorBone string
	Ride             *PlateRide
}

// PlateRide is where on a tube's bone chain a plate sits: it follows bones B0 and B1, its reflection M0 and M1, the second of each by W, as one rigid piece.
type PlateRide struct {
	B0, B1, M0, M1 int
	W              float64
}

// CoverPlan is how many plates each row of a cover has on one body, whether a last one caps its end, and which of them it keeps. A shape key lays its plates by the plan of the sculpt it changes, so both have the same ones.
type CoverPlan struct {
	Rings []int
	Cap   bool
	Keep  []bool
	// Over lists the primitives blended into the body that the cover runs on over.
	Over []int32
}

// coverSeat is how a cover meets the blends of its body with other parts, both nil where it has none. Seat moves a point of the body's surface out onto the surface the parts make together, as far as a cover climbs a fillet, and Over is how far a point lies outside that, negative inside.
type coverSeat struct {
	Seat func(p [3]float64) [3]float64
	Over func(p [3]float64) float64
}

func (c *coverSeat) seat(p [3]float64) [3]float64 {
	if c.Seat == nil {
		return p
	}
	return c.Seat(p)
}

// sunk reports whether nothing of plate pl's outer side shows: its middle, its free edge and both its flanks lie inside the blend.
func (c *coverSeat) sunk(pl *coverPlate) bool {
	if c.Over == nil {
		return false
	}
	t := transpose3(pl.r)
	face := scenecore1.Add3(pl.pos, Scale3(t[2], pl.h/2))
	for _, q := range [][2]float64{{0, 0}, {0, -.4}, {-.35, 0}, {.35, 0}} {
		up := 0.0
		if pl.arc != nil {
			up = pl.arc[int((q[1]+.5)*float64(len(pl.arc)-1))]
		}
		if c.Over(scenecore1.Add3(scenecore1.Add3(face, Scale3(t[2], up)), scenecore1.Add3(Scale3(t[0], q[0]*pl.w), Scale3(t[1], q[1]*pl.l)))) >= 0 {
			return false
		}
	}
	return true
}

// compiledCover is a validated cover with its lengths in sculpt metres.
type compiledCover struct {
	c     *SculptCover
	field func(parts ...any) string
	// shape is the plate's, form its outline and proportions, and irregular whether its corners vary.
	shape     string
	form      coverForm
	irregular bool
	// scale is the scale of the plate's frame, width a plate's natural width (0 when the rows give it) and thick its thickness.
	scale, width, thick float64
	overlap, to         float64
	around              [2]float64
	full                bool
	// axis is the way the rows go, up the direction of azimuth 0 and side that of a quarter turn; given is whether the file chose the axis.
	axis, up, side [3]float64
	given          bool
	key            [3]uint64
}

// compileCover validates primitive e's cover.
func compileCover(doc *SculptDoc, e *expandedPrim) (*compiledCover, error) {
	p, c := &e.P, e.P.Cover
	cf := func(parts ...any) string { return SubPath(e.Sub("cover"), parts...) }
	cv := &compiledCover{c: c, field: cf, shape: strings.ToLower(strings.TrimSpace(p.Shape)), scale: 1, key: [3]uint64{uint64(doc.Seed), uint64(c.Seed), uint64(e.Src)}}
	if e.frame != nil && e.frame.Geom {
		cv.scale = e.frame.S
	}
	if !slices.Contains([]string{"panel", "ellipsoid", "box", "sphere"}, cv.shape) {
		return nil, SculptFieldErrFix(cf(), "use shape: panel for plates, scales and feathers, or an ellipsoid or box for studs", "a panel, ellipsoid, box or sphere covers a body, not a %s", p.Shape)
	}
	if op := strings.ToLower(strings.TrimSpace(p.Op)); op != "" && op != "union" {
		return nil, SculptFieldErrFix(e.Sub("op"), "drop op", "the plates of a cover are solids, not a %s", op)
	}
	for _, k := range []struct {
		key string
		set bool
	}{{"repeat", p.Repeat != nil}, {"snap", p.Snap != nil}, {"conform", p.Conform != nil}, {"wrap", len(p.Wrap) > 0}, {"strands", p.Strands != nil}, {"locks", p.Locks != nil}} {
		if k.set {
			return nil, SculptFieldErrFix(e.Sub(k.key), "drop "+k.key+": the body places the plates", "a primitive with cover has no %s", k.key)
		}
	}
	for _, v := range []struct {
		key string
		v   float64
	}{{"size", c.Size}, {"from", c.From}, {"jitter", c.Jitter}} {
		if err := CheckFinite(cf(v.key), v.v); err != nil {
			return nil, err
		}
	}
	for _, v := range []struct {
		key string
		v   *float64
	}{{"overlap", c.Overlap}, {"lift", c.Lift}, {"to", c.To}, {"stagger", c.Stagger}} {
		if v.v != nil {
			if err := CheckFinite(cf(v.key), *v.v); err != nil {
				return nil, err
			}
		}
	}
	if err := cv.plate(e); err != nil {
		return nil, err
	}
	switch {
	case c.Size < 0:
		return nil, SculptFieldErr(cf("size"), "must be positive, got %v", c.Size)
	case c.Rows < 0 || c.Rows > SculptCoverMaxRows:
		return nil, SculptFieldErr(cf("rows"), "must be between 1 and %d, got %d", SculptCoverMaxRows, c.Rows)
	case cv.width == 0 && c.Rows == 0:
		return nil, SculptFieldErrFix(cf(), "set size, a plate's width in metres, or rows", "the plates have no size: the cover gives neither size nor rows")
	case c.Jitter < 0 || c.Jitter > 1:
		return nil, SculptFieldErrFix(cf("jitter"), "give 0 for a pattern, about 0.2 for rough stone", "must be between 0 and 1, got %v", c.Jitter)
	}
	cv.overlap = cv.form.overlap
	if c.Overlap != nil {
		if cv.overlap = *c.Overlap; cv.overlap < -8 || cv.overlap > .8 {
			return nil, SculptFieldErrFix(cf("overlap"), "give the fraction of a plate the next row hides, or a negative one for gaps", "must be between -8 and 0.8, got %v", cv.overlap)
		}
	}
	if c.Lift != nil && math.Abs(*c.Lift) > 1.4 {
		return nil, SculptFieldErrFix(cf("lift"), "give the angle in radians, such as 0.25", "must be between -1.4 and 1.4, got %v", *c.Lift)
	}
	if c.Stagger != nil && !(*c.Stagger >= 0 && *c.Stagger <= 1) {
		return nil, SculptFieldErrFix(cf("stagger"), "give the part of a plate every other row is shifted by: 0.5 like bricks, 0 in columns", "must be between 0 and 1, got %v", *c.Stagger)
	}
	cv.to = 1
	if c.To != nil {
		cv.to = *c.To
	}
	if !(c.From >= 0 && c.From < cv.to && cv.to <= 1) {
		key := "from"
		if cv.to > 1 {
			key = "to"
		}
		return nil, SculptFieldErrFix(cf(key), "give from and to as fractions of the way over the body, 0 <= from < to <= 1", "covers from %v to %v", c.From, cv.to)
	}
	cv.around, cv.full = [2]float64{0, 2 * math.Pi}, true
	if c.Around != nil {
		a := *c.Around
		if err := CheckFinite(cf("around"), a[:]...); err != nil {
			return nil, err
		}
		if a[1] <= a[0] || a[1]-a[0] > 2*math.Pi+1e-3 {
			return nil, SculptFieldErrFix(cf("around"), "give [from, to] in radians, from < to, at most a turn apart", "got [%v, %v]", a[0], a[1])
		}
		cv.around, cv.full = a, a[1]-a[0] > 2*math.Pi-1e-2
	}
	for k, s := range c.Colors {
		if _, err := ParseSculptColor(cf("colors", k), s); err != nil {
			return nil, err
		}
	}
	along := strings.ToLower(strings.TrimSpace(c.Along))
	cv.given = along != ""
	if !cv.given {
		along = "y"
	}
	if !slices.Contains(SculptCoverAxes, along) {
		return nil, SculptFieldErrFix(cf("along"), formspec.ValueFix("along", c.Along, SculptCoverAxes, ""), "must be x, y, z, -x, -y or -z, got %q", c.Along)
	}
	letter := along[len(along)-1:]
	cv.axis[AxisIdx(letter)] = 1
	cv.up, cv.side = [3]float64{0, 1, 0}, [3]float64{1, 0, 0}
	switch letter {
	case "x":
		cv.side = [3]float64{0, 0, 1}
	case "y":
		cv.up = [3]float64{0, 0, 1}
	}
	if along[0] == '-' {
		cv.axis = Scale3(cv.axis, -1)
	}
	if e.frame != nil {
		cv.axis, cv.up, cv.side = e.frame.Dir(cv.axis), e.frame.Dir(cv.up), e.frame.Dir(cv.side)
	}
	return cv, nil
}

// plate reads the plate's outline, proportions and size off primitive e.
func (cv *compiledCover) plate(e *expandedPrim) error {
	p, c := &e.P, cv.c
	form := strings.ToLower(strings.TrimSpace(c.Form))
	switch {
	case form != "" && cv.shape != "panel":
		return SculptFieldErrFix(cv.field("form"), "drop form, or use shape: panel", "form is a panel's outline, and this is a shape: %s", cv.shape)
	case form != "" && len(p.Outline) > 0:
		return SculptFieldErrFix(cv.field("form"), "drop form to keep the outline, or drop the outline", "the panel already has an outline")
	case form == "":
		form = "plate"
	}
	f, ok := coverForms[form]
	if !ok {
		return SculptFieldErrFix(cv.field("form"), formspec.ValueFix("form", c.Form, SculptCoverForms, ""), "unknown form %q (want %s)", c.Form, strings.Join(SculptCoverForms, ", "))
	}
	cv.form, cv.width = f, c.Size
	switch cv.shape {
	case "panel":
		if err := CheckFinite(e.Sub("thickness"), p.Thickness); err != nil {
			return err
		}
		if p.Thickness <= 0 {
			return SculptFieldErrFix(e.Sub("thickness"), "set thickness, a plate's thickness in metres: about a fifth of its width for stone, a tenth for scales", "a panel needs a positive thickness, got %v", p.Thickness)
		}
		cv.thick, cv.irregular = p.Thickness, len(p.Outline) == 0 && form == "plate"
		if len(p.Outline) == 0 {
			break
		}
		// The outline's own errors come first, under the authored key.
		if _, err := CompilePanel(e.Sub, p); err != nil {
			return err
		}
		lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, q := range p.Outline {
			for k := range 2 {
				lo[k], hi[k] = math.Min(lo[k], q[k]), math.Max(hi[k], q[k])
			}
		}
		w, l := hi[0]-lo[0], hi[1]-lo[1]
		o := make([][]float64, len(p.Outline))
		for k, q := range p.Outline {
			o[k] = slices.Clone(q)
			o[k][0], o[k][1] = 2*(q[0]-lo[0])/w-1, 2*(q[1]-lo[1])/l-1
			if len(q) == 3 {
				o[k][2] = 2 * q[2] / w
			}
		}
		cv.form.outline, cv.form.aspect = o, l/w
		if c.Size == 0 {
			cv.width = w
		}
	case "ellipsoid", "box":
		key, v := "radii", Scale3(p.Radii, 2)
		if cv.shape == "box" {
			r := 2 * math.Max(p.Round, 0)
			key, v = "size", scenecore1.Add3(p.Size, [3]float64{r, r, r})
		}
		if !(v[0] > 0 && v[1] > 0 && v[2] > 0) || CheckFinite(key, v[:]...) != nil {
			return SculptFieldErr(e.Sub(key), "%s %s must be positive", cv.shape, key)
		}
		cv.thick, cv.form.aspect = v[2], v[1]/v[0]
		if c.Size > 0 {
			cv.thick *= c.Size / v[0]
		} else {
			cv.width = v[0]
		}
	case "sphere":
		if !(p.Radius > 0) || math.IsInf(p.Radius, 0) {
			return SculptFieldErr(e.Sub("radius"), "sphere radius must be positive")
		}
		cv.form.aspect = 1
		if c.Size == 0 {
			cv.width = 2 * p.Radius
		}
		cv.thick = cv.width
	}
	cv.width *= cv.scale
	cv.thick *= cv.scale
	return nil
}

// Cover map sampling: the meridians round a body, the steps over each rounded end, and the most along a tube.
const (
	coverMeridians = 96
	coverEndSteps  = 28
	coverMaxSteps  = 480
	// coverFlat is the cosine beyond which a lower end's surface counts as a flat cut, which the rows start at the edge of.
	coverFlat = .995
	// coverTurn is the most the body may turn, in radians, from one plate of a row to the next: flat plates round anything tighter stand off it like the sides of a prism.
	coverTurn = .85
	// coverHang is how much of its length the first row hangs over the rim.
	coverHang = .22
	// coverCap is how large the plate that caps the pole is, of a plate's width or length, the lesser: about what shows of each of its neighbours.
	coverCap = .85
)

// coverStation is where the rays of one step of the map start and how they turn: from c towards the azimuth's direction in the plane of u and v, tipped to t by the angle whose cosine and sine are cos and sin.
type coverStation struct {
	c, t, u, v [3]float64
	cos, sin   float64
	// lower is whether the station belongs to the lower end's fan.
	lower bool
}

// ring is the line at fraction w, at most 1, across the cover's stretch of azimuth.
func (cv *compiledCover) ring(cm *coverlay.Map, w float64) coverlay.Ring {
	return cm.Ring(cv.around[0], cv.around[1], w, cv.full)
}

// coverFan appends the n stations over a rounded end at c, the lower one from its pole on or the upper one up to it.
func coverFan(st []coverStation, c, t, u, v [3]float64, n int, lower bool) []coverStation {
	for k := range n {
		a := math.Pi / 2 * float64(k+1) / float64(n)
		if lower {
			a = math.Pi / 2 * (float64(k)/float64(n) - 1)
		}
		st = append(st, coverStation{c, t, u, v, math.Cos(a), math.Sin(a), lower})
	}
	return st
}

// stations lays the map's steps over body b: its rounded lower end, its straight or bending middle, its rounded top.
func (cv *compiledCover) stations(b *CoverBody) []coverStation {
	if len(b.Line) > 1 {
		return cv.lineStations(b)
	}
	a := cv.axis
	var lo, hi, r float64
	var c [3]float64
	for k := range 3 {
		half := (b.Hi[k] - b.Lo[k]) / 2
		c[k] = (b.Lo[k] + b.Hi[k]) / 2
		hi += math.Abs(a[k]) * half
		r += (math.Abs(cv.up[k]) + math.Abs(cv.side[k])) * half / 2
	}
	lo = -hi
	// A cut leaves the body shorter than its primitives' box, so its ends are where the axis meets it.
	reach := hi - lo
	if p, ok := coverTrace(b.Dist, scenecore1.Add3(c, Scale3(a, lo-.01*reach)), a, 1.02*reach); ok {
		lo = scenecore3.Dot3(scenecore3.Sub3(p, c), a)
	}
	top, high := cv.summit(b, c, lo, hi)
	hi = math.Max(high, lo+1e-3*reach)
	end := math.Min(r, (hi-lo)/2)
	from, to := scenecore1.Add3(c, Scale3(a, lo+end)), scenecore1.Add3(c, Scale3(a, hi-end))
	st := coverFan(nil, from, a, cv.up, cv.side, coverEndSteps, true)
	n := min(int(math.Ceil((hi-lo-2*end)/(end*math.Pi/2/coverEndSteps))), coverMaxSteps)
	for k := range n + 1 {
		st = append(st, coverStation{coverlay.Lerp(from, to, float64(k)/float64(max(n, 1))), a, cv.up, cv.side, 1, 0, false})
	}
	st = coverFan(st, to, a, cv.up, cv.side, coverEndSteps, false)
	for k := range coverEndSteps {
		// The way leans over to the summit as it rounds the top, so the rows close there and not on a slope below it.
		u := float64(k+1) / coverEndSteps
		s := &st[len(st)-coverEndSteps+k]
		s.c = scenecore1.Add3(s.c, Scale3(top, u*u*(3-2*u)))
	}
	return st
}

// summit is where the body stands highest along the axis, as an offset across it from the middle c, and that height; the middle itself unless another place is higher by more than a twentieth of the body's height, which reaches from lo to hi.
func (cv *compiledCover) summit(b *CoverBody, c [3]float64, lo, hi float64) (off [3]float64, high float64) {
	var ru, rs float64
	for k := range 3 {
		half := (b.Hi[k] - b.Lo[k]) / 2
		ru += math.Abs(cv.up[k]) * half
		rs += math.Abs(cv.side[k]) * half
	}
	reach := hi - lo
	height := func(u, v float64) float64 {
		p := scenecore1.Add3(c, scenecore1.Add3(Scale3(cv.up, u), Scale3(cv.side, v)))
		if q, ok := coverTrace(b.Dist, scenecore1.Add3(p, Scale3(cv.axis, hi+.01*reach)), Scale3(cv.axis, -1), 1.02*reach); ok {
			return scenecore3.Dot3(scenecore3.Sub3(q, c), cv.axis)
		}
		return lo
	}
	mid := height(0, 0)
	high = mid + .05*reach
	var bu, bv float64
	const n = 8
	for level, w := 0, 1.0; level < 4; level, w = level+1, w/n*1.5 {
		cu, cv := bu, bv
		for i := -n; i <= n; i++ {
			for j := -n; j <= n; j++ {
				u, v := cu+w*ru*float64(i)/n, cv+w*rs*float64(j)/n
				if h := height(u, v); h > high {
					high, bu, bv = h, u, v
				}
			}
		}
	}
	if bu == 0 && bv == 0 {
		return off, mid
	}
	return scenecore1.Add3(Scale3(cv.up, bu), Scale3(cv.side, bv)), high
}

// lineStations are the stations along a tube's centre line, its frame carried along the bends without twisting, azimuth 0 starting as nearly up as the tube allows.
func (cv *compiledCover) lineStations(b *CoverBody) []coverStation {
	line := slices.Clone(b.Line)
	run := scenecore3.Sub3(line[len(line)-1], line[0])
	back := scenecore3.Dot3(run, cv.axis) < 0
	if !cv.given {
		// Free edges point down, back or outwards: the way goes up, to the front or in to the middle, whichever the tube mostly runs.
		k := 1
		for _, o := range []int{2, 0} {
			if math.Abs(run[o]) > math.Abs(run[k]) {
				k = o
			}
		}
		back = run[k] < 0
		if k == 0 {
			back = math.Abs(line[len(line)-1][0]) > math.Abs(line[0][0])
		}
	}
	if back {
		slices.Reverse(line)
	}
	cum := make([]float64, len(line))
	r := 0.0
	for k, p := range line {
		if k > 0 {
			cum[k] = cum[k-1] + Dist3(p, line[k-1])
		}
		r = math.Max(r, -b.Dist(p))
	}
	total := cum[len(cum)-1]
	n := coverMaxSteps
	if r > 0 {
		n = min(max(int(math.Ceil(total/(r*.12))), 24), coverMaxSteps)
	}
	step := total / float64(n)
	at := func(k int) [3]float64 { return coverlay.AlongLine(line, cum, ClampF64(float64(k)*step, 0, total)) }
	tan := func(k int) [3]float64 { return Unit3(scenecore3.Sub3(at(k+1), at(k-1))) }
	up, side := [3]float64{0, 1, 0}, [3]float64{1, 0, 0}
	c, t := at(0), tan(0)
	if math.Abs(t[1]) > .9 {
		up = [3]float64{0, 0, 1}
	}
	if math.Abs(t[0]) > .9 {
		side = [3]float64{0, 0, 1}
	}
	up = Unit3(scenecore3.Sub3(up, Scale3(t, scenecore3.Dot3(up, t))))
	sign := math.Copysign(1, scenecore3.Dot3(scenecore3.Cross3(up, t), side))
	across := func() [3]float64 { return Scale3(scenecore3.Cross3(up, t), sign) }
	st := coverFan(nil, c, t, up, across(), coverEndSteps/2, true)
	for k := range n + 1 {
		if k > 0 {
			q, tq := at(k), tan(k)
			up = rmfStep(c, q, t, tq, up)
			up = Unit3(scenecore3.Sub3(up, Scale3(tq, scenecore3.Dot3(up, tq))))
			c, t = q, tq
		}
		st = append(st, coverStation{c, t, up, across(), 1, 0, false})
	}
	return coverFan(st, c, t, up, across(), coverEndSteps/2, false)
}

// coverTrace is where the ray from p along the unit direction d first crosses the surface within reach, from whichever side of it p lies on.
func coverTrace(dist func([3]float64) float64, p, d [3]float64, reach float64) ([3]float64, bool) {
	at := func(s float64) float64 { return dist(scenecore1.Add3(p, Scale3(d, s))) }
	d0 := at(0)
	s, prev := 0.0, d0
	for s < reach {
		next := s + math.Max(.9*math.Abs(prev), 1e-3*reach)
		v := at(next)
		if (v < 0) != (d0 < 0) {
			for next-s > 1e-7*reach {
				mid := (s + next) / 2
				if (at(mid) < 0) != (d0 < 0) {
					next = mid
				} else {
					s = mid
				}
			}
			return scenecore1.Add3(p, Scale3(d, next)), true
		}
		s, prev = next, v
	}
	return p, false
}

// CoverTrace is where the ray from p along the unit direction d first crosses the surface of dist within reach.
func CoverTrace(dist func([3]float64) float64, p, d [3]float64, reach float64) ([3]float64, bool) {
	return coverTrace(dist, p, d, reach)
}

// mapBody reads body b's surface into a map, nil when a meridian meets none of it.
func (cv *compiledCover) mapBody(b *CoverBody) *coverlay.Map {
	st := cv.stations(b)
	reach := Dist3(b.Lo, b.Hi)
	cm := &coverlay.Map{Ms: make([]coverlay.Meridian, coverMeridians)}
	var wg sync.WaitGroup
	for a := range cm.Ms {
		// Each meridian is its own goroutine's, so the map is the same however they are scheduled.
		wg.Go(func() { cm.Ms[a] = traceMeridian(b, st, 2*math.Pi*float64(a)/coverMeridians, reach) })
	}
	wg.Wait()
	sum, n := 0.0, 0
	for a := range cm.Ms {
		if len(cm.Ms[a].P) < 2 {
			return nil
		}
		off := 2*math.Pi*float64(a)/coverMeridians - cv.around[0]
		off -= 2 * math.Pi * math.Floor(off/(2*math.Pi))
		if cv.full || off <= cv.around[1]-cv.around[0] {
			sum += cm.Ms[a].Length()
			n++
		}
	}
	if n == 0 {
		// A stretch narrower than the meridians lie apart.
		return &coverlay.Map{Ms: cm.Ms, Mean: Dist3(b.Lo, b.Hi)}
	}
	cm.Mean = sum / float64(n)
	return cm
}

// traceMeridian is the line of points the stations' rays at azimuth phi meet. A tube's rays run from its centre line out, so that they stop at its own wall and not at its next bend; any other body's run in from outside, so that they meet its outer surface.
func traceMeridian(b *CoverBody, st []coverStation, phi, reach float64) coverlay.Meridian {
	var m coverlay.Meridian
	// The rows start at the edge of the flat underside of a cut, which ends past the station last, where there is one.
	flat, last := true, -1
	for k := range st {
		s := &st[k]
		p, ok := s.meets(b, phi, reach)
		if !ok {
			continue
		}
		if s.lower && flat {
			if b.cutAt(p, s.t, reach) {
				last = k
				m.P, m.Cum = append(m.P[:0], p), append(m.Cum[:0], 0)
				continue
			}
			flat = false
			if last >= 0 {
				m.P[0] = b.cutEdge(st[last], *s, m.P[0], phi, reach)
			}
		}
		l := 0.0
		if n := len(m.P); n > 0 {
			step := Dist3(p, m.P[n-1])
			if step < 1e-9*reach {
				continue
			}
			l = m.Cum[n-1] + step
		}
		m.P, m.Cum = append(m.P, p), append(m.Cum, l)
	}
	return m
}

// meets is where the station's ray at azimuth phi meets the body.
func (s *coverStation) meets(b *CoverBody, phi, reach float64) (p [3]float64, ok bool) {
	d := scenecore1.Add3(Scale3(s.u, s.cos*math.Cos(phi)), Scale3(s.v, s.cos*math.Sin(phi)))
	d = Unit3(scenecore1.Add3(d, Scale3(s.t, s.sin)))
	if len(b.Line) > 1 {
		if b.Dist(s.c) < 0 {
			p, ok = coverTrace(b.Dist, s.c, d, reach)
		}
	} else {
		p, ok = coverTrace(b.Dist, scenecore1.Add3(s.c, Scale3(d, reach)), Scale3(d, -1), 1.5*reach)
	}
	if !ok {
		return p, false
	}
	return b.seat(p), true
}

// cutAt is whether the body's surface at p is the flat underside of a cut across the axis t.
func (b *CoverBody) cutAt(p, t [3]float64, reach float64) bool {
	h := 1e-5 * reach
	var g [3]float64
	for c := range 3 {
		q, r := p, p
		q[c] += h
		r[c] -= h
		g[c] = b.Dist(q) - b.Dist(r)
	}
	return scenecore3.Dot3(Unit3(g), t) < -coverFlat
}

// cutEdge is the edge of a flat underside that the ray of station in still meets, at p, and that of the next one, out, does not. Started from p itself, one row's plates would reach under the body by more at one azimuth than at the next.
func (b *CoverBody) cutEdge(in, out coverStation, p [3]float64, phi, reach float64) [3]float64 {
	if !out.lower || in.c != out.c {
		return p
	}
	lo, hi := math.Atan2(in.sin, in.cos), math.Atan2(out.sin, out.cos)
	for range 16 {
		s := in
		a := (lo + hi) / 2
		s.cos, s.sin = math.Cos(a), math.Sin(a)
		q, ok := s.meets(b, phi, reach)
		if !ok || !b.cutAt(q, s.t, reach) {
			hi = a
			continue
		}
		lo, p = a, q
	}
	return p
}

// coverRows is how the rows lie on one body: n rows a pitch apart from start, in metres along the mean meridian, their plates length long and width wide, and whether one more plate caps the top.
type coverRows struct {
	n                           int
	cap                         bool
	start, pitch, length, width float64
}

// rows fits whole rows into the stretch the cover takes on a body whose mean meridian is mean long.
func (cv *compiledCover) rows(mean float64, plan *CoverPlan) coverRows {
	r := coverRows{start: cv.c.From * mean, width: cv.width}
	span := (cv.to - cv.c.From) * mean
	o := cv.overlap
	r.cap = cv.full && cv.to > 1-1e-9 && cv.c.Rows != 1
	// A row hides the notches between the plates of the one below, which the first has not: it hangs over the rim by so much of its length instead.
	hang := 0.0
	if cv.c.From == 0 && o >= 0 {
		hang = coverHang
	}
	// tail is how many pitches lie beyond the last row's lower edge plus one: the rest of its plates, or half the cap, which is as large as what shows of a plate.
	tail := 1/(1-o) - 1
	if r.cap {
		tail = .5 / (1 - o)
		if o >= 0 {
			tail *= coverCap * math.Min(1, 1/cv.form.aspect)
		}
	}
	switch {
	case plan != nil:
		r.n = len(plan.Rings)
	case cv.c.Rows > 0:
		r.n = cv.c.Rows
		if r.cap {
			r.n--
		}
	default:
		r.n = int(math.Min(math.Round(span/(cv.width*cv.form.aspect*(1-o))-tail), 2*SculptMaxExpandedPrimitives))
	}
	r.n = max(r.n, 1)
	r.pitch = span / math.Max(float64(r.n)+tail-hang/(1-o), .1)
	r.length = r.pitch / (1 - o)
	r.start -= hang * r.length
	if o < 0 && cv.width > 0 {
		// Plates with gaps between them keep their size.
		r.length = cv.width * cv.form.aspect
	}
	if r.width == 0 {
		r.width = r.length / cv.form.aspect
	}
	return r
}

// coverPlate is one plate: its size, its axes (the columns of r) and centre, and its row and place in it.
type coverPlate struct {
	w, l, h float64
	pos     [3]float64
	r       [3][3]float64
	// centre is the point of the body under it, normal its outward direction.
	centre, normal [3]float64
	ring, j        int
	cap            bool
	// arc and round are a bent plate's shape (bend), nil and 0 for a flat one.
	arc   []float64
	round float64
	// skirt is how far under the plate its solid goes on, to close the space down to the body (closeUnder).
	skirt float64
}

// crest is how far the plate's top side stands out from p along n, within reach of p across n.
func (pl *coverPlate) crest(p, n [3]float64, reach float64) float64 {
	t, high := transpose3(pl.r), math.Inf(-1)
	for k := range 9 {
		q := scenecore3.Sub3(scenecore1.Add3(pl.pos, scenecore1.Add3(Scale3(t[1], pl.l*(float64(k)/8-.5)), Scale3(t[2], pl.h/2))), p)
		up := scenecore3.Dot3(q, n)
		if flat := scenecore3.Sub3(q, Scale3(n, up)); scenecore3.Dot3(flat, flat) <= reach*reach {
			high = math.Max(high, up)
		}
	}
	return high
}

// over is how far the plate's top side stands over body b, within reach of p across n.
func (pl *coverPlate) over(b *CoverBody, p, n [3]float64, reach float64) float64 {
	t, high := transpose3(pl.r), 0.0
	for k := range coverArc {
		z := pl.h / 2
		if pl.arc != nil {
			z += pl.arc[k]
		}
		q := scenecore1.Add3(pl.pos, scenecore1.Add3(Scale3(t[1], pl.l*(float64(k)/(coverArc-1)-.5)), Scale3(t[2], z)))
		d := scenecore3.Sub3(q, p)
		if flat := scenecore3.Sub3(d, Scale3(n, scenecore3.Dot3(d, n))); scenecore3.Dot3(flat, flat) <= reach*reach {
			high = math.Max(high, b.Dist(q))
		}
	}
	return high
}

// layBody lays the cover over body bi. The plan, when given, fixes how many plates there are and which stay; the one used is returned.
func (cv *compiledCover) layBody(b *CoverBody, bi int, plan *CoverPlan) ([]coverPlate, *CoverPlan, error) {
	cm := cv.mapBody(b)
	if cm == nil {
		return nil, nil, SculptFieldErrFix(cv.field("on"), "cover a primitive or a group with a solid middle", "the rays from the middle of %q miss its surface, so there is nothing to lay plates on", cv.c.On)
	}
	rows := cv.rows(cm.Mean, plan)
	used := &CoverPlan{Cap: rows.cap}
	frac := func(s float64) float64 { return (rows.start + s) / cm.Mean }
	jt := cv.c.Jitter
	sink := .15
	if cv.shape == "ellipsoid" || cv.shape == "sphere" {
		// A round stud touches the body at one point unless it sits well into it.
		sink = .45
	}
	total, last := 0, 0
	var out, row []coverPlate
	for r := range rows.n {
		s0 := float64(r) * rows.pitch
		// The row is as long as its line where its plates show, whichever end of that is longer.
		girth := 0.0
		for _, f := range []float64{.1, .5, 1} {
			ring := cv.ring(cm, frac(s0+f*rows.pitch))
			girth = math.Max(girth, ring.Length())
		}
		pitch := rows.width * .9
		if cv.overlap < 0 {
			pitch = rows.width * (1 - cv.overlap)
		}
		n := max(int(math.Min(math.Round(girth/pitch), 2*SculptMaxExpandedPrimitives)), 1)
		if last > 0 && math.Abs(girth/pitch/float64(last)-1) < .16 {
			// A slowly changing girth keeps its count, so the plates of one row stay between those of the next.
			n = last
		}
		if cv.full && cv.overlap >= 0 {
			n = max(n, 3, int(math.Ceil(cv.turning(cm, b, frac(s0), frac(s0+rows.length))/coverTurn)))
		}
		if plan != nil {
			n = plan.Rings[r]
		}
		last = n
		used.Rings = append(used.Rings, n)
		if total += n; total > SculptMaxExpandedPrimitives {
			return nil, nil, cv.tooMany()
		}
		ring := cv.ring(cm, frac(s0+.5*rows.pitch))
		step := ring.Length() / float64(n)
		w := rows.width
		if cv.overlap >= 0 {
			w = girth / float64(n) * 1.08
		}
		// Plates squeezed narrow, as round the tip of a tail, are thinner too.
		h := cv.thick * math.Min(1, w/(.6*rows.width))
		lift := cv.lift(h, rows.pitch)
		if r == 0 {
			// The first row has none below to lie on.
			lift *= .6
		}
		stagger := .5
		if cv.c.Stagger != nil {
			stagger = *cv.c.Stagger
		}
		shift := stagger * float64(r%2)
		if !cv.full {
			// The rows of a stretch are shifted either way from its middle.
			shift += .5 * (1 - stagger)
		}
		half := w / 2
		if cv.full {
			half = math.Min(half, ring.Length()/4)
		}
		end := frac(s0 + rows.length)
		if rows.cap && cv.overlap >= 0 {
			// Plates of opposite sides that reached over the pole would pierce each other under the cap.
			end = math.Min(end, 1)
		}
		row = make([]coverPlate, n)
		for j := range row {
			pl := &row[j]
			*pl = coverPlate{w: w, h: h, ring: r, j: j}
			at := (float64(j) + shift + .15*jt*cv.rnd(bi, pl, 0)) * step
			pl.place(cm, b, ring.Azimuth(at), ring.Azimuth(at-half), ring.Azimuth(at+half), frac(s0), end)
			if cv.overlap < 0 {
				pl.l = rows.length
			} else if cv.shape == "panel" {
				pl.bend(cm, ring.Azimuth(at), ring.Azimuth(at-half), ring.Azimuth(at+half), frac(s0), end)
			}
		}
		for j := range row {
			pl := row[j]
			if cv.overlap >= 0 {
				// Flat plates that meet over a corner of the body open there by as much as they stand off it.
				turn := 1.0
				for _, o := range []int{j - 1, j + 1} {
					if cv.full || o >= 0 && o < n {
						turn = math.Min(turn, scenecore3.Dot3(pl.normal, row[(o+n)%n].normal))
					}
				}
				off := h + pl.l/2*math.Sin(lift)
				pl.w += math.Min(2*off*math.Tan(math.Acos(ClampF64(turn, 0, 1))/2), .6*w)
			}
			raise := .5 * jt * h * cv.rnd(bi, &pl, 2)
			if j%2 == 1 && cv.overlap > 0 {
				// Every other plate stands a little prouder, so neighbours in one plane still read as two.
				raise += .4 * h
			}
			lift := lift * (1 + jt*cv.rnd(bi, &pl, 1))
			if cv.overlap >= 0 {
				// It tips out to stand prouder: its upper end stays down, or it would come through the plate that hides it.
				lift, raise = lift+math.Asin(ClampF64(raise/pl.l, -.3, .3)), 0
			}
			pl.settle(lift, pl.rest(lift, sink)+raise, .6*jt*cv.rnd(bi, &pl, 3), 1+jt*(.3+.4*cv.rnd(bi, &pl, 4)), 1+.4*jt*math.Abs(cv.rnd(bi, &pl, 5)))
			out = append(out, pl)
		}
		row = out[len(out)-n:]
	}
	if rows.cap {
		// The cap closes the hole the last row leaves, its free edge towards azimuth 0.
		w0 := frac(float64(rows.n) * rows.pitch)
		pl := coverPlate{h: cv.thick, ring: rows.n, cap: true}
		pl.place(cm, b, 0, -math.Pi/2, math.Pi/2, w0, 2-w0)
		lift, off := 0.0, 0.0
		if cv.overlap >= 0 {
			pl.w, pl.l = Dist3(cm.At(math.Pi/2, w0), cm.At(-math.Pi/2, w0))*1.12, pl.l*1.12
			// It lies on the plates it hides the ends of, sunk into the highest by most of its thickness so that it meets the others too, and hides the body's own top.
			off = pl.bulge() - .35*pl.h
			for k := range row {
				off = math.Max(off, row[k].crest(pl.pos, pl.normal, .45*math.Min(pl.w, pl.l))-.4*pl.h)
			}
			lift = .25 * cv.lift(pl.h, rows.pitch)
			if cv.shape == "panel" {
				if pl.bend(cm, 0, -math.Pi/2, math.Pi/2, w0, 2-w0); pl.arc != nil {
					// Bent to the body like they are, it only has to show over the faces of the last row.
					off = .9 * pl.h
					for k := range row {
						off = math.Max(off, row[k].over(b, pl.pos, pl.normal, .5*math.Min(pl.w, pl.l))-.15*pl.h)
					}
					lift = 0
				}
			}
		} else {
			pl.w, pl.l = rows.width, rows.length
			off = pl.rest(0, sink)
		}
		pl.settle(lift, off, .6*jt*cv.rnd(bi, &pl, 3), 1+.2*jt, 1+.2*jt)
		out = append(out, pl)
	}
	kept := make([]coverPlate, 0, len(out))
	for k := range out {
		pl := &out[k]
		keep := !b.Blocked(scenecore1.Add3(pl.centre, Scale3(pl.normal, .8*pl.h)))
		if keep && b.sunk(pl) {
			keep = false
		}
		if b.Side >= 0 && pl.centre[b.Side]*b.Sign < -.1*pl.w {
			keep = false
		}
		if plan != nil && k < len(plan.Keep) {
			keep = plan.Keep[k]
		}
		used.Keep = append(used.Keep, keep)
		if keep {
			kept = append(kept, *pl)
		}
	}
	return kept, used, nil
}

// turning is how far the body's surface turns over a whole row between the fractions w0 and w1: a full turn round a tube or a wall, next to nothing round a flat top.
func (cv *compiledCover) turning(cm *coverlay.Map, b *CoverBody, w0, w1 float64) float64 {
	const n = 12
	var normals [n][3]float64
	for k := range normals {
		var pl coverPlate
		phi := 2 * math.Pi * float64(k) / n
		pl.place(cm, b, phi, phi-math.Pi/n, phi+math.Pi/n, w0, w1)
		normals[k] = pl.normal
	}
	sum := 0.0
	for k := range normals {
		sum += math.Acos(ClampF64(scenecore3.Dot3(normals[k], normals[(k+1)%n]), -1, 1))
	}
	return sum
}

func (cv *compiledCover) tooMany() error {
	return SculptFieldErrFix(cv.field(), "make the plates larger, or cover less of the body with from, to and around", "the sculpt expands to more than the %d primitives kiln compiles", SculptMaxExpandedPrimitives)
}

// lift is the angle a plate h thick tips out by: enough for its free edge to lie on the row a pitch below, sunk into it by a third, or the file's where that is more, flat or inwards. A smaller one would sink the plates into each other until they read as one.
func (cv *compiledCover) lift(h, pitch float64) float64 {
	lift := cv.c.Lift
	rest := math.Asin(math.Min(.7*h/pitch, .6))
	switch {
	case lift != nil && (*lift <= 0 || cv.overlap < 0):
		return *lift
	case cv.overlap < 0:
		return 0
	case lift != nil:
		return math.Max(*lift, rest)
	}
	return rest
}

// rnd is component comp of a plate's random amount in [-1, 1).
func (cv *compiledCover) rnd(bi int, pl *coverPlate, comp int) float64 {
	return sculptHash(cv.key[0], cv.key[1], cv.key[2], uint64(bi), uint64(pl.ring), uint64(pl.j), uint64(comp))
}

// place sets a plate's length, axes and centre from the surface under it: Y runs from the point at fraction w0 to the one at w1 on the meridian of azimuth phi, X across from azimuth a0 to a1, and pos is the middle of that chord.
func (pl *coverPlate) place(cm *coverlay.Map, b *CoverBody, phi, a0, a1, w0, w1 float64) {
	low, top := cm.At(phi, w0), cm.At(phi, w1)
	mid := (w0 + w1) / 2
	pl.centre = cm.At(phi, mid)
	y := Unit3(scenecore3.Sub3(top, low))
	// Every meridian ends at the top, so across it X is read where the plate starts.
	if mid > .999 {
		mid = w0
	}
	z := Unit3(scenecore3.Cross3(scenecore3.Sub3(cm.At(a1, mid), cm.At(a0, mid)), y))
	// The outward side is the one the distance grows to.
	h := 1e-3 * Dist3(b.Lo, b.Hi)
	if b.Dist(scenecore1.Add3(pl.centre, Scale3(z, h))) < b.Dist(scenecore3.Sub3(pl.centre, Scale3(z, h))) {
		z = Scale3(z, -1)
	}
	pl.setAxes(scenecore3.Cross3(y, z), y, z)
	pl.normal = z
	pl.l = Dist3(low, top)
	pl.pos = coverlay.Lerp(low, top, .5)
}

func (pl *coverPlate) setAxes(x, y, z [3]float64) {
	for k := range 3 {
		pl.r[k] = [3]float64{x[k], y[k], z[k]}
	}
}

// bulge is how far the body stands out of the chord the plate lies on.
func (pl *coverPlate) bulge() float64 {
	return scenecore3.Dot3(scenecore3.Sub3(pl.centre, pl.pos), pl.normal)
}

// rest is how far off that chord the plate's middle lies when its free edge is tipped out by lift and its upper end sunk into the body by the fraction sink of its thickness, or higher where the body would swallow it.
func (pl *coverPlate) rest(lift, sink float64) float64 {
	if pl.arc != nil {
		return pl.l/2*math.Sin(lift) + pl.h*(.5-sink)
	}
	return math.Max(pl.l/2*math.Sin(lift)+pl.h*(.5-sink), pl.bulge()-.1*pl.h)
}

// bend shapes the plate to a body that bulges under it or hollows by a fifth of its thickness or more, where a flat one would come through the row above with its upper end: arc is how high the body stands over the plate's chord at even steps from its free edge up, and round the radius it curves with across.
func (pl *coverPlate) bend(cm *coverlay.Map, phi, a0, a1, w0, w1 float64) {
	if math.Abs(pl.bulge()) < .2*pl.h {
		return
	}
	pl.arc = make([]float64, coverArc)
	for k := 1; k < coverArc-1; k++ {
		pl.arc[k] = scenecore3.Dot3(scenecore3.Sub3(cm.At(phi, w0+(w1-w0)*float64(k)/(coverArc-1)), pl.pos), pl.normal)
	}
	mid := (w0 + w1) / 2
	if mid > .999 {
		mid = w0
	}
	l, r, c := cm.At(a0, mid), cm.At(a1, mid), cm.At(phi, mid)
	half := Dist3(l, r) / 2
	pl.round = 40 * pl.w
	if s := scenecore3.Dot3(scenecore3.Sub3(c, coverlay.Lerp(l, r, .5)), pl.normal); s > half*half/(2*pl.round) {
		pl.round = max(half*half/(2*s), .6*pl.w)
	}
}

// coverArc is how many points a bent plate's profile has.
const coverArc = 13

// settle tips the plate's free edge out by lift, moves it off its chord by off, turns it in its plane and grows it by fw across and by fl along, its upper end staying where it is.
func (pl *coverPlate) settle(lift, off, turn, fw, fl float64) {
	t := transpose3(pl.r)
	x, y, z := t[0], t[1], t[2]
	pl.pos = scenecore1.Add3(pl.pos, Scale3(z, off))
	y, z = scenecore3.Sub3(Scale3(y, math.Cos(lift)), Scale3(z, math.Sin(lift))), scenecore1.Add3(Scale3(z, math.Cos(lift)), Scale3(y, math.Sin(lift)))
	pl.pos = scenecore3.Sub3(pl.pos, Scale3(y, pl.l/2*(fl-1)))
	pl.l *= fl
	pl.w *= fw
	x, y = scenecore1.Add3(Scale3(x, math.Cos(turn)), Scale3(y, math.Sin(turn))), scenecore3.Sub3(Scale3(y, math.Cos(turn)), Scale3(x, math.Sin(turn)))
	pl.setAxes(x, y, z)
}

// LayCover replaces e, a primitive with cover, by its plates over bodies, which the primitives before it have built. Each plate is a primitive of its own named "primitives[i]#j". It returns them with the plan of each body; plans, when not nil, are those of the sculpt this one is a shape of, and room is how many primitives the sculpt may still take.
func LayCover(doc *SculptDoc, e *expandedPrim, bodies []CoverBody, plans []CoverPlan, room int) ([]expandedPrim, []CoverPlan, error) {
	cv, err := compileCover(doc, e)
	if err != nil {
		return nil, nil, err
	}
	if len(plans) != len(bodies) {
		plans = nil
	}
	var out []expandedPrim
	used := make([]CoverPlan, 0, len(bodies))
	for bi := range bodies {
		b := &bodies[bi]
		fused := oneSurface(doc, e.P.Group, b.Solid)
		var plan *CoverPlan
		if plans != nil {
			plan = &plans[bi]
		}
		plates, up, err := cv.layBody(b, bi, plan)
		if err != nil {
			return nil, nil, err
		}
		used = append(used, *up)
		if len(out)+len(plates) > room {
			return nil, nil, cv.tooMany()
		}
		colour := -1
		for k := range plates {
			pl := &plates[k]
			p := e.P
			p.Cover = nil
			if fused {
				cv.closeUnder(pl, b)
			}
			cv.shapePlate(&p, pl, bi)
			if n := len(cv.c.Colors); n > 0 {
				i := min(int((cv.rnd(bi, pl, 6)+1)/2*float64(n)), n-1)
				if n > 1 && i == colour {
					// Two neighbours of one colour would read as one plate.
					i = (i + 1) % n
				}
				colour = i
				p.Color = cv.c.Colors[i]
			}
			j := len(out)
			xf := &RepeatXform{Geom: true, S: cv.scale, Rotated: true, R: pl.r, Off: pl.origin()}
			out = append(out, expandedPrim{P: p, Path: e.Path + "#" + strconv.Itoa(j), Src: e.Src, J: j, Xf: xf, frame: e.frame, Plate: true, Edge: cv.overlap <= 0 && cv.shape == "panel", Skirt: pl.skirt / cv.scale})
			out[j].bindPlate(doc, b, pl)
		}
	}
	if len(out) == 0 {
		return nil, nil, SculptFieldErrFix(cv.field(), "widen from, to and around, or write the cover before the parts that hide the body", "no plate comes to lie on the open surface of %q", cv.c.On)
	}
	return out, used, nil
}

// oneSurface reports whether a cover in the group named group is part of the surface that body group solid, -1 for the sculpt's own, is part of.
func oneSurface(doc *SculptDoc, group string, solid int) bool {
	own, group := -1, strings.TrimSpace(group)
	for i := range doc.Groups {
		g := &doc.Groups[i]
		if group == "" || strings.TrimSpace(g.Name) != group {
			continue
		}
		if op := strings.ToLower(strings.TrimSpace(g.Op)); op != "" && op != "union" {
			return false
		}
		if strings.EqualFold(strings.TrimSpace(g.Surface), "separate") {
			if strings.EqualFold(strings.TrimSpace(g.Shells), "member") {
				return false
			}
			own = i
		}
	}
	return own == solid
}

// closeUnder has the solid of plate pl, a panel fused with body b, go on downwards until nothing is open between the two. Its outer side and its rim stay as they are.
func (cv *compiledCover) closeUnder(pl *coverPlate, b *CoverBody) {
	if cv.shape != "panel" {
		return
	}
	t := transpose3(pl.r)
	reach := 8 * pl.h
	var feet []coverlay.Foot
	for _, v := range []float64{-.92, -.5, 0, .5, .92} {
		for _, u := range []float64{-.7, -.35, 0, .35, .7} {
			x, z, down := u*pl.w/2, -pl.h/2, Scale3(t[2], -1)
			if pl.arc != nil {
				s, c := math.Sincos(x / pl.round)
				down = scenecore3.Sub3(Scale3(t[2], -c), Scale3(t[0], s))
				r := pl.round + pl.arc[int((v+1)/2*float64(len(pl.arc)-1)+.5)] + z
				x, z = r*s, r*c-pl.round
			}
			q := scenecore1.Add3(scenecore1.Add3(pl.pos, Scale3(t[2], z)), scenecore1.Add3(Scale3(t[0], x), Scale3(t[1], v*pl.l/2)))
			f := coverlay.Foot{Gap: math.Inf(1), Deep: math.Inf(1), Free: u == 0 && v == -.92}
			if b.Dist(q) <= 0 {
				f.Gap = 0
			} else if p, ok := CoverTrace(b.Dist, q, down, reach); ok {
				f.Gap, q = Dist3(p, q), p
			}
			// A flank can graze a round body without meaning that it is thin.
			if p, ok := CoverTrace(b.Dist, q, down, reach); ok && math.Abs(u) < .5 && !math.IsInf(f.Gap, 1) {
				f.Deep = Dist3(p, q)
			}
			feet = append(feet, f)
		}
	}
	s := coverlay.Skirt(pl.h, feet)
	if pl.arc != nil {
		// A wrap has to stay outside its axis.
		s = math.Min(s, .5*(pl.round+slices.Min(pl.arc)))
	}
	pl.skirt = math.Max(s, 0)
}

// bindPlate settles which bones plate pl on body b follows and whether it is mirrored. Plates on a body that spans the mirror plane go all the way round it, so they are not mirrored again, and one on the far side follows the primitive's mirrorBone. A plate without a bone of its own follows its body's.
func (e *expandedPrim) bindPlate(doc *SculptDoc, b *CoverBody, pl *coverPlate) {
	p := &e.P
	own := strings.TrimSpace(p.Bone) != ""
	mirror := strings.ToLower(strings.TrimSpace(doc.Mirror))
	if b.Side < 0 && mirror != "" {
		off := false
		p.Mirror = &off
		if m := strings.TrimSpace(p.MirrorBone); m != "" && pl.centre[AxisIdx(mirror)] < -.1*pl.w {
			p.Bone, own = m, true
		}
		p.MirrorBone = ""
	}
	if own {
		return
	}
	bd := b.Bind(pl.centre)
	e.Ride = bd.Ride
	p.Bone = bd.Bone
	if b.Side >= 0 && (p.Mirror == nil || *p.Mirror) && strings.TrimSpace(p.MirrorBone) == "" {
		p.MirrorBone = bd.MirrorBone
	}
}

// shapePlate gives p, a copy of the authored primitive, the size of plate pl on body bi, in its own frame's units.
func (cv *compiledCover) shapePlate(p *SculptPrimitive, pl *coverPlate, bi int) {
	w, l, h := pl.w/cv.scale, pl.l/cv.scale, pl.h/cv.scale
	switch cv.shape {
	case "panel":
		o := make([][]float64, len(cv.form.outline))
		for k, q := range cv.form.outline {
			u, v := q[0], q[1]
			if pl.cap {
				v = math.Min(v, 1)
			}
			if cv.irregular {
				// The sides hardly draw in and the hidden end does not, or the body would show there.
				u *= 1 + cv.c.Jitter*(.18+.3*cv.rnd(bi, pl, 10+2*k))
				if dv := cv.rnd(bi, pl, 11+2*k); v > 0 {
					v *= 1 + .3*cv.c.Jitter*math.Abs(dv)
				} else {
					v *= 1 + cv.c.Jitter*(.13+.45*dv)
				}
			}
			o[k] = []float64{u * w / 2, v * l / 2}
			if len(q) == 3 {
				// The corner's radius keeps to the side the plate shrank by more, so it still fits its edges.
				o[k] = append(o[k], .999*q[2]*math.Min(w, l/cv.form.aspect)/2)
			}
		}
		p.Outline, p.Thickness = o, h
		if pl.arc != nil {
			cv.wrapPlate(p, pl, l)
		}
	case "ellipsoid":
		p.Radii = [3]float64{w / 2, l / 2, h / 2}
	case "box":
		p.Round = math.Min(math.Max(p.Round, 0), .45*math.Min(h, math.Min(w, l)))
		p.Size = [3]float64{w - 2*p.Round, l - 2*p.Round, h - 2*p.Round}
	case "sphere":
		p.Radius = w / 2
	}
}

// wrapPlate bends panel p, l long, along pl's arc and round its body.
func (cv *compiledCover) wrapPlate(p *SculptPrimitive, pl *coverPlate, l float64) {
	n := len(pl.arc)
	p.Wrap = make([][2]float64, n)
	total := 0.0
	for k, z := range pl.arc {
		p.Wrap[k] = [2]float64{(pl.round + z) / cv.scale, l * (float64(k)/float64(n-1) - .5)}
		if k > 0 {
			total += math.Hypot(p.Wrap[k][0]-p.Wrap[k-1][0], p.Wrap[k][1]-p.Wrap[k-1][1])
		}
	}
	for _, c := range p.Outline {
		// A wrap measures v from its first point.
		c[1] = total * (c[1]/l + .5)
	}
}

// PlateFace is the middle of the outer side of cp, a plate of a cover.
func PlateFace(cp *CompiledPrim) [3]float64 {
	h := PrimThickness(cp) / 2
	if pn := cp.Panel; pn != nil && pn.Wrap != nil {
		// A wrap that runs up has its outer side at a negative offset.
		p := Scale3(pn.Place(0, pn.wcum[len(pn.wcum)-1]/2, -h/pn.Scale), pn.Scale)
		q := cp.Pos
		for k := range 3 {
			q[k] += cp.Rot[k][0]*p[0] + cp.Rot[k][1]*p[1] + cp.Rot[k][2]*p[2]
		}
		return q
	}
	return scenecore1.Add3(cp.Pos, Scale3(transpose3(cp.Rot)[2], h))
}

// origin is where the frame of the plate's primitive lies: its middle, or for a bent one the axis it wraps about.
func (pl *coverPlate) origin() [3]float64 {
	if pl.arc == nil {
		return pl.pos
	}
	return scenecore3.Sub3(pl.pos, Scale3(transpose3(pl.r)[2], pl.round))
}

// CoverTarget finds what primitive e's cover lies on: the places in srcs, the authored index of each primitive built so far, of the ones it names, or the group. A name of both means the primitive.
func CoverTarget(doc *SculptDoc, e *expandedPrim, srcs []int, groupByName map[string]int) (prims []int32, group int, err error) {
	return BodyTarget(doc, e.Sub("cover", "on"), e.P.Cover.On, "cover", e.Src, srcs, groupByName)
}

// BodyTarget is what field, the on of what (a cover, a band, a beard or an eye) in primitive src, names.
func BodyTarget(doc *SculptDoc, field, name, what string, src int, srcs []int, groupByName map[string]int) (prims []int32, group int, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, 0, SculptFieldErrFix(field, "set on to the name of the primitive or group to cover", "the %s has no body to lie on", what)
	}
	for i := range doc.Primitives {
		p := &doc.Primitives[i]
		if p.Name != name {
			continue
		}
		at := loaderr.Path("primitives", i)
		op := strings.ToLower(strings.TrimSpace(p.Op))
		switch {
		case i == src || p.Cover == nil && !slices.Contains(srcs, i):
			fix := "move the " + what + " after it"
			if what == "cover" {
				fix += ", and after the limbs its plates should leave free"
			}
			for k := src + 1; k < i; k++ {
				if laidOp(&doc.Primitives[k]) != "union" {
					fix += fmt.Sprintf("; kiln builds it there by itself only where nothing between the two cuts or paints, as %s does", primRef(doc, k))
					break
				}
			}
			return nil, 0, SculptFieldErrFix(field, fix, "%s (%s) does not stand before the %s, which lies on what is built before it", at, name, what)
		case op != "" && op != "union":
			return nil, 0, SculptFieldErrFix(field, "name the solid it changes", "%s (%s) is a %s, not a solid", at, name, op)
		case p.Cover != nil && what != "layer" && what != "repeat":
			return nil, 0, SculptFieldErrFix(field, "name the body under both", "%s (%s) is itself a cover", at, name)
		}
		for k, s := range srcs {
			if s == i {
				prims = append(prims, int32(k))
			}
		}
		return prims, -1, nil
	}
	if g, ok := groupByName[name]; ok {
		return nil, g, nil
	}
	return nil, 0, SculptFieldErrFix(field, "give the body a name and use it, or name a group", "no primitive or group is named %q", name)
}

// OrderLaid moves every cover, band, beard, layer, eye and planted repeat of expanded that lies on a body later in the file to right after that body, as its `on` can mean nothing else, and returns a note for each. It leaves one where a cut or a paint stands between the two, which changes what stands before it, so its place is the author's to choose and BodyTarget says so. Nothing moves in a file whose bodies all stand first.
func OrderLaid(doc *SculptDoc, expanded []expandedPrim) ([]expandedPrim, []SculptNote) {
	var laid []int
	for i := range doc.Primitives {
		if on, _, _ := laidOn(&doc.Primitives[i]); on != "" {
			laid = append(laid, i)
		}
	}
	order, notes := expanded, map[int]SculptNote{}
	// From the last to the first, so several on one body keep their order, and again for one that lies on another.
	for range len(laid) + 1 {
		moves := 0
		for _, src := range slices.Backward(laid) {
			on, field, what := laidOn(&doc.Primitives[src])
			from, end := srcRun(order, src)
			at, to := laterBody(doc, order, src, from, on)
			if from < 0 || at < end || laidBlocker(doc, order[from:at]) >= 0 {
				continue
			}
			next := slices.Concat(order[:from], order[end:at], order[from:end], order[at:])
			order, moves = next, moves+1
			body, path := primRef(doc, to), loaderr.Path("primitives", src)
			notes[src] = SculptNote{Src: src, Code: diag.CodeSculptOrder, Field: path + "." + field, Key: path,
				Why: fmt.Sprintf("%s stands after the %s in the file, so the %s was built right after it", body, what, what),
				Fix: fmt.Sprintf("move the %s below %s in the file, which builds the same, or name a body above it to lie on that instead", what, body)}
		}
		if moves == 0 {
			return order, slices.SortedFunc(maps.Values(notes), func(a, b SculptNote) int { return a.Src - b.Src })
		}
	}
	// They lie on each other, so no order builds them.
	return expanded, nil
}

// srcRun is where the copies of primitive src stand in order, from and just past the last, or -1.
func srcRun(order []expandedPrim, src int) (from, end int) {
	from = slices.IndexFunc(order, func(e expandedPrim) bool { return e.Src == src })
	if from < 0 {
		return -1, -1
	}
	for end = from; end < len(order) && order[end].Src == src; {
		end++
	}
	return from, end
}

// FeathersUnder moves the plumages behind the wings, the fans and the plumes that follow them in expanded, so that the ones laid first are those the plumage leaves room for.
func FeathersUnder(expanded []expandedPrim) []expandedPrim {
	shape := func(e *expandedPrim) string { return strings.ToLower(strings.TrimSpace(e.P.Shape)) }
	last := -1
	for i := range expanded {
		if sh := shape(&expanded[i]); sh != "plumage" && slices.Contains(sceneplume.Shapes, sh) {
			last = i
		}
	}
	first := slices.IndexFunc(expanded, func(e expandedPrim) bool { return shape(&e) == "plumage" })
	if first < 0 || last < first {
		return expanded
	}
	var coats, rest []expandedPrim
	for _, e := range expanded[first : last+1] {
		if shape(&e) == "plumage" {
			coats = append(coats, e)
		} else {
			rest = append(rest, e)
		}
	}
	return slices.Concat(expanded[:first], rest, coats, expanded[last+1:])
}

// laidOn is the body a cover, a band, a beard, a layer, an eye or feathers lie on, or the copies of a repeat stand on, the key that names it and what p is; on is "" for any other primitive.
func laidOn(p *SculptPrimitive) (on, field, what string) {
	if p.Cover != nil {
		return strings.TrimSpace(p.Cover.On), "cover.on", "cover"
	}
	if sh := strings.ToLower(strings.TrimSpace(p.Shape)); sh == "band" || sh == "beard" || sh == "layer" || sh == "eye" || slices.Contains(sceneplume.Shapes, sh) {
		return strings.TrimSpace(p.On), "on", sh
	}
	if p.Repeat != nil {
		return strings.TrimSpace(p.Repeat.On), "repeat.on", "repeat"
	}
	return "", "", ""
}

// laterBody is the place in order just past the body named on, and its last primitive, when all of it stands after place from, where primitive src stands; else -1. As in BodyTarget, a primitive's name goes before a group's.
func laterBody(doc *SculptDoc, order []expandedPrim, src, from int, on string) (at, to int) {
	if i := slices.IndexFunc(doc.Primitives, func(p SculptPrimitive) bool { return p.Name == on }); i >= 0 {
		if first, end := srcRun(order, i); i != src && first > from {
			return end, i
		}
		return -1, -1
	}
	at, to = -1, -1
	for k := range order {
		p := &doc.Primitives[order[k].Src]
		if order[k].Src == src || strings.TrimSpace(p.Group) != on || laidOp(p) == "paint" {
			continue
		}
		if k < from {
			return -1, -1
		}
		at, to = k+1, order[k].Src
	}
	return at, to
}

// laidBlocker is the first primitive of those in order that does more than add to the solid, or -1.
func laidBlocker(doc *SculptDoc, order []expandedPrim) int {
	for _, e := range order {
		p := &doc.Primitives[e.Src]
		if laidOp(p) != "union" {
			return e.Src
		}
		g := strings.TrimSpace(p.Group)
		if k := slices.IndexFunc(doc.Groups, func(sg SculptGroup) bool { return g != "" && sg.Name == g }); k >= 0 {
			if op := strings.ToLower(strings.TrimSpace(doc.Groups[k].Op)); op != "" && op != "union" {
				return e.Src
			}
		}
	}
	return -1
}

func laidOp(p *SculptPrimitive) string {
	if op := strings.ToLower(strings.TrimSpace(p.Op)); op != "" {
		return op
	}
	return "union"
}

// primRef names primitive i as messages do: its place in the file, and its name.
func primRef(doc *SculptDoc, i int) string {
	s := loaderr.Path("primitives", i)
	if n := doc.Primitives[i].Name; n != "" {
		s += " (" + n + ")"
	}
	return s
}
