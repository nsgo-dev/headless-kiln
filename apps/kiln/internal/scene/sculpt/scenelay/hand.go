package scenelay

import "math"

// HandSpec is what a hand changes of its style.
type HandSpec struct {
	// Curl closes the hand, from 0, at rest, to 1, a fist, and Spread is how far its fingers part, 1 as the style has them.
	Curl   *float64 `yaml:"curl"`
	Spread *float64 `yaml:"spread"`
	// Broad is how broad and thick the hand is for its length, 1 as the style has it.
	Broad *float64 `yaml:"broad"`
	// Side is the body's side it belongs to, left or right; by default the one it stands on.
	Side string `yaml:"side"`
}

// HandStyles are the styles of a hand: bare skin, a glove of five fingers, the fat glove of a cartoon with four, and a mitten.
var HandStyles = []string{"bare", "glove", "toon", "mitten"}

// HandSides are the sides a hand may name.
var HandSides = []string{"left", "right"}

// A handFinger stands at its knuckle, x toward the fingertips and z toward the thumb, and has a length, a radius at its root, an angle it leans toward the thumb by, and how much more than the others it curls. Lengths are shares of the hand's, from the wrist to the tip of the middle finger.
type handFinger struct{ x, z, length, radius, lean, curl float64 }

// handStyle is the measure of a style, in shares of the hand's length.
type handStyle struct {
	fingers []handFinger
	// back is the radius of the bones in the back of the hand, at the wrist and at the knuckles, wrist that of the wrist, and ball and heel those of the two cushions of the palm, each at both its ends.
	back, ball, heel [2]float64
	wrist            float64
	// thumb is its joints at rest, each with its radius, and web the blend between the fingers.
	thumb [4][4]float64
	web   float64
	// cuff is the radius of a glove's opening, 0 for none.
	cuff float64
}

// Gaps of at least a fortieth of the hand stay open between the fingers of every style but the mitten, two cells of the grid a hand is sampled on.
var handStyles = map[string]handStyle{
	"bare": {
		fingers: []handFinger{{.54, .184, .36, .055, .13, 0}, {.565, .062, .405, .057, .03, .02}, {.545, -.062, .375, .054, -.065, .05}, {.495, -.179, .3, .047, -.2, .09}},
		back:    [2]float64{.077, .064}, ball: [2]float64{.085, .075}, heel: [2]float64{.075, .062}, wrist: .1,
		thumb: [4][4]float64{{.14, -.02, .09, .075}, {.32, -.055, .235, .068}, {.445, -.075, .31, .061}, {.545, -.085, .355, .053}}, web: .018,
	},
	"glove": {
		fingers: []handFinger{{.52, .2, .375, .063, .15, 0}, {.545, .067, .42, .066, .035, .02}, {.525, -.068, .39, .063, -.075, .05}, {.475, -.196, .315, .056, -.23, .09}},
		back:    [2]float64{.09, .078}, ball: [2]float64{.1, .09}, heel: [2]float64{.09, .075}, wrist: .11,
		thumb: [4][4]float64{{.14, -.02, .1, .085}, {.32, -.055, .25, .08}, {.445, -.075, .335, .074}, {.54, -.085, .385, .066}}, web: .018, cuff: .15,
	},
	"toon": {
		fingers: []handFinger{{.45, .195, .435, .09, .17, 0}, {.48, -.003, .49, .095, .01, .02}, {.435, -.2, .415, .085, -.18, .06}},
		back:    [2]float64{.108, .105}, ball: [2]float64{.12, .11}, heel: [2]float64{.11, .095}, wrist: .12,
		thumb: [4][4]float64{{.14, -.02, .12, .105}, {.28, -.05, .28, .1}, {.4, -.065, .38, .098}, {.48, -.07, .435, .09}}, web: .018, cuff: .16,
	},
	"mitten": {
		fingers: []handFinger{{.45, .095, .5, .1, -.03, 0}, {.46, 0, .52, .103, 0, 0}, {.45, -.095, .49, .1, .03, 0}},
		back:    [2]float64{.108, .07}, ball: [2]float64{.115, .1}, heel: [2]float64{.1, .06}, wrist: .115,
		thumb: [4][4]float64{{.14, -.02, .12, .1}, {.28, -.05, .27, .095}, {.41, -.065, .36, .092}, {.5, -.07, .41, .084}}, web: .08, cuff: .16,
	},
}

// HandPart is one solid of a hand: a tube through Points, each a place and a radius, that joins the parts before it over K. Closed joins its last point to the first.
type HandPart struct {
	Points [][4]float64
	K      float64
	Closed bool
}

// HandPose is how a hand stands: its wrist, the way its fingers, its back and its thumb point, each of length 1 and square to the others, and its length.
type HandPose struct {
	Wrist, Ahead, Back, Thumb [3]float64
	Length                    float64
}

// PoseHand is the pose of a hand from the wrist at a to the tip of its middle finger at b, on the right or the left of the body, whose back looks along up; without one its thumb points to the front, along +z, as a hanging or outstretched arm holds it, and up on an arm that reaches forward. ok is false when a and b are one place or up runs along them.
func PoseHand(a, b [3]float64, up *[3]float64, right bool) (HandPose, bool) {
	p := HandPose{Wrist: a}
	d := sub(b, a)
	if p.Length = math.Sqrt(dot(d, d)); !(p.Length > 1e-9) {
		return p, false
	}
	p.Ahead = mul(d, 1/p.Length)
	square := func(v [3]float64) ([3]float64, float64) {
		v = sub(v, mul(p.Ahead, dot(v, p.Ahead)))
		n := math.Sqrt(dot(v, v))
		return mul(v, 1/math.Max(n, 1e-12)), n
	}
	side := 1.0
	if right {
		side = -1
	}
	if up != nil {
		back, n := square(*up)
		if !(n > 1e-6*math.Sqrt(dot(*up, *up))) {
			return p, false
		}
		p.Back, p.Thumb = back, mul(cross(p.Ahead, back), side)
		return p, true
	}
	thumb, n := square([3]float64{0, 0, 1})
	if n < .5 {
		thumb, _ = square([3]float64{0, 1, 0})
	}
	p.Thumb, p.Back = thumb, mul(cross(thumb, p.Ahead), side)
	return p, true
}

// Hand is the solids of a hand of a style, standing as p does, in the order they join. radius is the wrist's, 0 for one that suits an arm of radius arm, itself 0 when nothing is known of it: a bare wrist is a little slimmer than its arm, and a glove goes over it.
func Hand(style string, o *HandSpec, p HandPose, radius, arm float64) []HandPart {
	s, ok := handStyles[style]
	if !ok {
		s = handStyles[HandStyles[0]]
	}
	curl, spread, broad := 0.0, 1.0, 1.0
	if o != nil && o.Curl != nil {
		curl = *o.Curl
	}
	if o != nil && o.Spread != nil {
		spread = *o.Spread
	}
	if o != nil && o.Broad != nil {
		broad = *o.Broad
	}
	wrist, cuff := s.wrist, s.cuff
	arm /= p.Length * broad
	switch {
	case radius > 0:
		wrist = radius / (p.Length * broad)
		cuff *= math.Max(1, wrist/s.wrist)
	case cuff > 0:
		cuff = math.Max(cuff, math.Min(1.15*arm, 2.5*cuff))
		wrist = math.Min(math.Max(wrist, .6*cuff), 1.5*wrist)
	case arm > 0:
		// Its broad side stays inside the arm, so it does not come through a sleeve or a bracer.
		wrist = math.Max(math.Min(wrist, math.Max(.6*arm, .75*wrist)), math.Min(.6*arm, 1.5*wrist))
	}
	var out []HandPart
	put := func(k float64, closed bool, points ...[4]float64) {
		q := HandPart{K: k * p.Length, Closed: closed, Points: make([][4]float64, len(points))}
		for i, v := range points {
			at := p.Wrist
			for c := range 3 {
				at[c] += p.Length * (v[0]*p.Ahead[c] + broad*(v[1]*p.Back[c]+v[2]*p.Thumb[c]))
			}
			q.Points[i] = [4]float64{at[0], at[1], at[2], broad * v[3] * p.Length}
		}
		out = append(out, q)
	}
	// The wrist is wider than it is thick, and runs a little way up into the arm, in a glove no further than its hem.
	hem, root := -.07, -.12
	if cuff > 0 {
		root = hem + wrist
	}
	for _, z := range []float64{.35, -.35} {
		put(.06, false, [4]float64{root, 0, z * wrist, wrist}, [4]float64{.3, 0, z * .19, .07 * math.Min(wrist/s.wrist, 1.25)})
	}
	wide, thick := 0.0, 0.0
	for _, f := range s.fingers {
		wide, thick = math.Max(wide, math.Abs(f.z)), math.Max(thick, f.radius)
	}
	// arch lifts the middle knuckles over the outer ones, so the back is rounded and the palm hollow.
	arch := func(f handFinger) float64 { return .018 * (1 - f.z*f.z/(wide*wide)) }
	for _, f := range s.fingers {
		put(.06, false, [4]float64{.06, 0, .42 * f.z, s.back[0]}, [4]float64{f.x, arch(f), f.z, s.back[1] * f.radius / thick})
	}
	put(.05, false, [4]float64{.13, -.04, .08, s.ball[0]}, [4]float64{.33, -.055, .165, s.ball[1]})
	put(.05, false, [4]float64{.13, -.04, -.085, s.heel[0]}, [4]float64{.38, -.045, -.15, s.heel[1]})
	for _, f := range s.fingers {
		c := curl + f.curl*(1-curl)
		lean := f.lean * spread * (1 - curl)
		ahead, aside := math.Cos(lean), math.Sin(lean)
		at, turn := [3]float64{f.x, arch(f), f.z}, 0.0
		points := [][4]float64{{at[0], at[1], at[2], 1.04 * f.radius}}
		// The three bones, each with the angle at its joint, at rest and in a fist, and the radii along it: a finger swells a little at its joints.
		for j, b := range [3]struct{ length, rest, fist, middle, end float64 }{{.46, .17, 1.35, .97, 1}, {.3, .28, 1.72, .93, .93}, {.24, .16, .95, 0, .82}} {
			turn += b.rest + (b.fist-b.rest)*c
			dir := [3]float64{math.Cos(turn) * ahead, -math.Sin(turn), math.Cos(turn) * aside}
			n := b.length * f.length
			if j == 2 {
				// The end of the tube is round, and reaches its radius further.
				n -= .8 * f.radius
			} else {
				m := add(at, mul(dir, n/2))
				points = append(points, [4]float64{m[0], m[1], m[2], b.middle * f.radius})
			}
			at = add(at, mul(dir, n))
			points = append(points, [4]float64{at[0], at[1], at[2], b.end * f.radius})
		}
		put(s.web, false, points...)
	}
	// In a fist the thumb lies over the fingers.
	fist := [4][3]float64{{.14, -.03, .1}, {.33, -.13, .215}, {.45, -.25, .15}, {.47, -.285, .03}}
	thumb := make([][4]float64, 4)
	for i, q := range s.thumb {
		for c := range 3 {
			thumb[i][c] = q[c] + (fist[i][c]-q[c])*curl
		}
		thumb[i][3] = q[3]
	}
	put(.03, false, thumb...)
	if cuff > 0 {
		// The cuff narrows to the wrist in rings whose holes the wrist fills: a round end as thick as an arm would swell far into the palm.
		ring := func(k, x, outer, r float64) {
			points := make([][4]float64, 12)
			for i := range points {
				sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(points)))
				points[i] = [4]float64{x, (outer - r) * sin, (outer - r) * cos, r}
			}
			put(k, true, points...)
		}
		wide := 1.1 * cuff
		first, last := hem+.2*wide, math.Max(.14, hem+.2*wide+.1)
		for i := range 3 {
			t := float64(i) / 2
			outer := wide + t*(1.1*wrist-wide)
			ring(.04, first+t*(last-first), outer, outer/3)
		}
		// Its hem is rolled.
		ring(.015, hem, wide+.042, .042)
	}
	return out
}
