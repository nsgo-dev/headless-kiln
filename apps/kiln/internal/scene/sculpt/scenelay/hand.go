package scenelay

import "math"

// HandSpec is what a hand changes of its style.
type HandSpec struct {
	// Curl closes the hand, from 0, at rest, to 1, a fist, and Spread is how far its fingers part, 1 as the style has them.
	Curl   *float64 `yaml:"curl"`
	Spread *float64 `yaml:"spread"`
	// Broad is how broad and thick the hand is for its length, 1 as the style has it.
	Broad *float64 `yaml:"broad"`
	// Nails are on a bare hand unless it is false.
	Nails *bool `yaml:"nails"`
	// Side is the body's side it belongs to, left or right; by default the one it stands on.
	Side string `yaml:"side"`
}

// HandStyles are the styles of a hand: bare skin, a glove of five fingers, the fat glove of a cartoon with four, and a mitten.
var HandStyles = []string{"bare", "glove", "toon", "mitten"}

// HandSides are the sides a hand may name.
var HandSides = []string{"left", "right"}

// A handFinger stands at its knuckle, x toward the fingertips, y out of the back and z toward the thumb, and has a length, a radius, an angle it leans toward the thumb by, and how much more than the others it curls. Lengths are shares of the hand's, from the wrist to the tip of the middle finger.
type handFinger struct{ x, y, z, length, radius, lean, curl float64 }

// tendons are how clearly the tendon of each finger shows on the back of an open hand: two do, and the little finger's hardly.
var tendons = [4]float64{.55, 1, .7, .15}

// hj is a joint of the thumb: its place and its radius.
type hj [4]float64

func (j hj) at3() [3]float64 { return [3]float64{j[0], j[1], j[2]} }

// handStyle is the measure of a style, in shares of the hand's length.
type handStyle struct {
	fingers []handFinger
	// wrist is the wrist's radius, and palm how much thicker than bare the hand is.
	wrist, palm float64
	// thumb is where its root, its two joints and its tip lie at rest, each with a radius, and web the blend between the fingers.
	thumb [4]hj
	web   float64
	// thin is how much its fingers taper toward their tips, 1 for a bare hand's, and swell how much thicker they get in a fist, where they close up.
	thin, swell float64
	// folds is how much further than in another style its thumb swings in for a fist.
	folds float64
	// pads models the flesh between the joints, nails gives each finger one, and bones has the tendons show on the back.
	pads, nails, bones bool
	// cuff is the radius of a glove's opening, 0 for none.
	cuff float64
}

// The knuckles lie on an arc and the fingers fan out from it, so that gaps of at least a fortieth of the hand, two cells of the grid it is sampled on, stay open past the webs of every style but the mitten.
var handStyles = map[string]handStyle{
	"bare": {
		fingers: []handFinger{{.5, .012, .155, .445, .051, .145, 0}, {.515, .02, .05, .485, .053, .03, .02}, {.495, .01, -.055, .46, .05, -.07, .05}, {.465, -.01, -.152, .352, .043, -.205, .09}},
		wrist:   .115, palm: 1,
		thumb: [4]hj{{.06, -.03, .115, .07}, {.25, -.085, .27, .06}, {.364, -.122, .374, .05}, {.512, -.137, .446, .037}}, web: .016, folds: .05,
		thin: 1, swell: .05, pads: true, nails: true, bones: true,
	},
	"glove": {
		fingers: []handFinger{{.49, .012, .165, .46, .059, .15, 0}, {.505, .02, .053, .495, .061, .035, .02}, {.485, .01, -.058, .47, .058, -.07, .05}, {.44, -.012, -.165, .375, .051, -.22, .09}},
		wrist:   .11, palm: 1.14,
		thumb: [4]hj{{.09, -.035, .1, .08}, {.265, -.095, .225, .068}, {.405, -.135, .315, .063}, {.55, -.155, .385, .047}}, web: .018, thin: .95, swell: .03, pads: true, cuff: .15,
	},
	"toon": {
		fingers: []handFinger{{.44, .01, .175, .48, .084, .15, 0}, {.465, .02, 0, .535, .088, .01, .02}, {.43, 0, -.18, .44, .08, -.17, .06}},
		wrist:   .12, palm: 1.5,
		thumb: [4]hj{{.1, -.035, .11, .105}, {.25, -.09, .24, .096}, {.385, -.125, .34, .093}, {.51, -.14, .42, .075}}, web: .02, thin: .6, swell: .1, cuff: .16,
	},
	"mitten": {
		fingers: []handFinger{{.45, .005, .118, .505, .1, 0, 0}, {.46, .01, 0, .53, .11, 0, 0}, {.45, 0, -.118, .495, .1, 0, 0}},
		wrist:   .115, palm: 1.25,
		thumb: [4]hj{{.1, -.035, .105, .1}, {.25, -.09, .225, .09}, {.385, -.125, .32, .085}, {.51, -.14, .395, .067}}, web: .09, thin: .25, cuff: .16,
	},
}

// The kinds of a hand's parts.
const (
	HandPalm   = "palm"
	HandFinger = "finger"
	HandThumb  = "thumb"
	HandNail   = "nail"
	// HandNailEdge and HandNailPaint only colour the skin about a nail and the nail.
	HandNailEdge  = "edge"
	HandNailPaint = "paint"
	HandCuff      = "cuff"
)

// HandPart is one solid of a hand: a tube through Points, each a place, a radius and how much wider than that it is to each side of its line, across the way the back looks, that joins the parts before it, or blends its colour into theirs, over K. Closed joins its last point to the first.
type HandPart struct {
	Kind   string
	Points [][5]float64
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
	curl, spread, broad, nails := 0.0, 1.0, 1.0, s.nails
	if o != nil {
		for to, v := range map[*float64]*float64{&curl: o.Curl, &spread: o.Spread, &broad: o.Broad} {
			if v != nil {
				*to = *v
			}
		}
		if o.Nails != nil {
			nails = *o.Nails
		}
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
	m := s.fingers[1]
	sin, cos := math.Sincos(m.lean)
	l := &handLay{pose: p, broad: broad, lean: (m.z + float64(m.length*sin)) / (m.x + float64(m.length*cos))}
	// A mitten has no webs, and its palm runs on into its one broad finger.
	one, soft := s.web > .04, .07
	// The wrist is oval, and runs a little way up into the arm, in a glove no further than its hem.
	hem, root := -.07, -.12
	if cuff > 0 {
		root = hem + wrist
	}
	t := s.palm
	w := math.Min(wrist, 1.25*s.wrist)
	l.put(HandPalm, .05, hv{root, 0, 0, .84 * wrist, .34 * wrist}, hv{math.Max(root, 0) + .01, 0, 0, .84 * wrist, .34 * wrist}, hv{.11, -.004, 0, .78 * w, .5 * w}, hv{.2, -.004, 0, .064 * t, .09}, hv{.26, -.004, 0, .06 * t, .1}, hv{.31, -.004, 0, .06 * t, .1})
	// The bones of the back of the hand. A mitten's run on into its fingers as broad as those are.
	for _, f := range s.fingers {
		if one {
			l.put(HandPalm, s.web, hv{.04, 0, .35 * f.z, .6 * f.radius}, hv{.16, .002, .72 * f.z, .85 * f.radius}, hv{.3, .5 * f.y, .95 * f.z, .85 * f.radius}, hv{f.x - .08, f.y, f.z, .6 * f.radius})
			continue
		}
		l.put(HandPalm, soft, hv{.02, 0, .3 * f.z, .06 * t}, hv{.15, .002, .62 * f.z, .068 * t}, hv{.32, .5*f.y + .004, .88 * f.z, .068 * t}, hv{f.x - .03, f.y, f.z, (1 + .14*s.thin) * f.radius})
	}
	if s.pads {
		// The heads of those bones stand out as the hand closes, with a hollow from one to the next.
		for i, f := range s.fingers {
			r := f.radius
			if !s.bones {
				l.put(HandPalm, .03, hv{f.x - .17, f.y + .5*r, .97 * f.z, .6 * r}, hv{f.x + .15*r, f.y + (.5+.36*curl)*r, f.z, .82 * r})
				continue
			}
			l.put(HandPalm, .026, hv{f.x - .07, f.y + (.5+.15*curl)*r, .98 * f.z, .62 * r}, hv{f.x + (.1+.35*curl)*r, f.y + (.52+.24*curl)*r, f.z, .82 * r})
			// The tendon runs from the head back to the middle of the wrist, where it sinks in, and shows least halfway.
			const thick = .02
			rise := .008*tendons[i] - .01 + .008*curl - thick
			l.put(HandPalm, .016, hv{.1, .075 - thick, .16 * f.z, thick}, hv{.26, .5*f.y + .083 + rise, .56 * f.z, thick}, hv{.39, f.y + .072 + rise, .84 * f.z, thick}, hv{f.x - .03, f.y + (.72+.25*curl)*r, .99 * f.z, .5 * r})
		}
	}
	// The ball of the thumb and the pad on the other side, with the hollow of the palm between them, and the pad under the knuckles.
	out := .8 * s.folds * (1 - curl)
	l.put(HandPalm, .06, hv{.05, -.03, .045 + out, .05 * t}, hv{.12, -.055, .085 + out, .076 * t}, hv{.2, -.07, .125 + out, .076 * t}, hv{.29, -.08, .165 + out, .05 * t})
	if s.folds > 0 {
		// The muscle between the thumb's bone and the index finger's.
		l.put(HandPalm, .05, hv{.14, -.02, .13, .05}, hv{.28, -.03 - .03*curl, .225 - .03*curl, .036})
	}
	l.put(HandPalm, .06, hv{.04, -.025, -.05, .05 * t}, hv{.12, -.045, -.085, .072 * t}, hv{.24, -.045, -.118, .066 * t}, hv{.36, -.035, -.135, .045 * t})
	pad, web := make([]hv, len(s.fingers)), make([]hv, len(s.fingers))
	for i, f := range s.fingers {
		pad[i] = hv{f.x - .055, f.y - .034, .94 * f.z, .7 * f.radius}
		// The webs reach past the knuckles, and give way as the fingers close.
		web[i] = hv{f.x + .035 - .065*curl, f.y - .018 - .01*curl, f.z, .64 * f.radius}
	}
	if !one {
		l.put(HandPalm, soft, pad...)
		l.put(HandPalm, .02, web...)
	}
	bent := make([]bentFinger, len(s.fingers))
	for i, f := range s.fingers {
		bent[i] = l.finger(&s, f, curl, spread, nails)
	}
	if one {
		// A mitten ends in one round tip.
		tip := make([]hv, len(bent))
		for i, b := range bent {
			tip[i] = hvAt(lerp(b.last, b.tip, .6), .65*b.r)
		}
		l.put(HandPalm, s.web, tip...)
	}
	if full := 2*curl - 1; full > 0 {
		// The flesh inside a fist, so that none of it can be looked through.
		in := make([]hv, len(bent))
		for i, b := range bent {
			at := mul(add(add(b.root, b.middle), add(b.last, b.tip)), .25)
			// It keeps inside the outer two fingers.
			switch i {
			case 0:
				at[2] -= .5 * b.r
			case len(bent) - 1:
				at[2] += .25 * b.r
			}
			in[i] = hvAt(at, b.r*full)
		}
		l.put(HandPalm, .02, in...)
		if s.pads {
			// The heel of the hand is pressed up to the fingertips, which sink into it.
			heel := func(b bentFinger) hv {
				return hv{b.tip[0] - 1.9*b.r, b.tip[1] + .55*b.r, .92 * b.tip[2], 1.15 * b.r * full}
			}
			l.put(HandPalm, .05, heel(bent[0]), heel(bent[len(bent)-1]))
		}
		if !one {
			// The valleys between the knuckles end round, not in a notch.
			row := make([]hv, len(s.fingers))
			for i, f := range s.fingers {
				row[i] = hv{f.x + .01, f.y - .02, f.z, .7 * f.radius * full}
			}
			l.put(HandPalm, .03, row...)
			// Under the tip of the index finger, behind the thumb.
			b := bent[0]
			under := hv{b.tip[0] - .8*b.r, b.tip[1] - .9*b.r, in[0][2] + .2*b.r, .95 * b.r * full}
			next := under
			next[2] = .5 * (in[0][2] + in[1][2])
			l.put(HandPalm, .012, under, next)
		}
	}
	l.thumb(&s, bent, curl, nails)
	if cuff > 0 {
		// The cuff narrows to the wrist in rings whose holes the wrist fills: a round end as thick as an arm would swell far into the palm.
		ring := func(k, x, outer, r float64) {
			points := make([]hv, 32)
			for i := range points {
				sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(points)))
				points[i] = hv{x, (outer - r) * sin, (outer - r) * cos, r}
			}
			l.put(HandCuff, k, points...)
			l.out[len(l.out)-1].Closed = true
		}
		wide := 1.1 * cuff
		first, last := hem+.2*wide, math.Max(.14, hem+.2*wide+.1)
		for i := range 5 {
			t := float64(i) / 4
			outer := wide + t*(1.1*wrist-wide)
			ring(.05, first+t*(last-first), outer, outer/3)
		}
		// Its hem is rolled.
		ring(.012, hem, wide+.03, .032)
	}
	return l.out
}

// hv is a point of a hand's tube: its place, x toward the tips, y out of the back and z toward the thumb, its radius and how much wider it is than that.
type hv [5]float64

func (v hv) at() [3]float64 { return [3]float64{v[0], v[1], v[2]} }

func hvAt(p [3]float64, r float64) hv { return hv{p[0], p[1], p[2], r} }

// handLay collects the solids of a hand, laid out in shares of its length.
type handLay struct {
	pose  HandPose
	broad float64
	// lean is how far the hand leans from the thumb on its way from the wrist, so that the middle finger of an open hand ends straight ahead of it.
	lean float64
	out  []HandPart
}

func (l *handLay) put(kind string, k float64, points ...hv) {
	p := &l.pose
	q := HandPart{Kind: kind, K: k * p.Length, Points: make([][5]float64, len(points))}
	for i, v := range points {
		at, side := p.Wrist, v[2]-float64(l.lean*math.Max(0, v[0]))
		for c := range 3 {
			at[c] += p.Length * (v[0]*p.Ahead[c] + l.broad*(v[1]*p.Back[c]+side*p.Thumb[c]))
		}
		q.Points[i] = [5]float64{at[0], at[1], at[2], l.broad * v[3] * p.Length, l.broad * v[4] * p.Length}
	}
	l.out = append(l.out, q)
}

// nail is a tube from a to b inside the fingertip that only its back comes out of, half as wide as the finger, in a thin line of darker skin. Its colour fills a tube that runs along the skin instead, lift higher, so that the sides of it cross the skin steeply and a coarse mesh has the nail as wide as a fine one. Paint comes after every solid of a surface, so the nail is painted over the line's inside.
func (l *handLay) nail(a, b hv, up [3]float64, r float64) {
	on := func(v hv, wide float64) hv { return hvAt(add(v.at(), mul(up, .96*v[3])), wide*r) }
	l.put(HandNail, .001, a, b)
	l.put(HandNailEdge, .07*r, on(a, .6), on(b, .57))
	l.put(HandNailPaint, .05*r, on(a, .5), on(b, .47))
}

// bentFinger is where a finger's knuckle, its two outer joints and its tip have come to, and its radius.
type bentFinger struct {
	root, middle, last, tip [3]float64
	r                       float64
}

// wide is v, by broader to each side.
func wide(v hv, by float64) hv {
	v[4] = by
	return v
}

// The angles at the three joints of a finger, at rest and in a fist, whose tips press into the palm.
var handRest, handFist = [3]float64{.1, .2, .12}, [3]float64{1.42, 1.85, 1.2}

// finger lays out one finger of three tapering bones, each with its flesh on the palm's side, so that the joints crease there and stay smooth on the back.
func (l *handLay) finger(s *handStyle, f handFinger, curl, spread float64, nails bool) (bent bentFinger) {
	c := curl + f.curl*(1-curl)
	sin, cos := math.Sincos(f.lean * spread * (1 - curl))
	r, at, turn := f.radius*(1+s.swell*curl), [3]float64{f.x, f.y, f.z}, 0.0
	thin := func(v float64) float64 { return 1 - s.thin*(1-v) }
	bent.r, bent.root = r, at
	knuckle := 1.06
	if !s.pads {
		knuckle = 1
	}
	points := []hv{hvAt(at, knuckle*r)}
	// flat is how much less thick than broad the finger is, so that its front is flat where it is bent; bone is how far its joints stand out between the bones.
	flat, bone := 0.0, 0.0
	if s.bones {
		flat, bone = .08, .06*(1-.7*curl)
	}
	var flesh [][2]hv
	var nail [2]hv
	var nailUp [3]float64
	for j, b := range [3]struct{ length, middle, end float64 }{{.46, .95, .97}, {.29, .87, .88}, {length: .25}} {
		turn += handRest[j] + (handFist[j]-handRest[j])*c
		down, along := math.Sincos(turn)
		dir, up := [3]float64{along * cos, -down, along * sin}, [3]float64{down * cos, along, down * sin}
		n := b.length * f.length
		// on is a place of the bone: t along it and lift of the radius over its line.
		on := func(t, lift, thick float64) hv {
			return hvAt(add(add(at, mul(dir, t*n)), mul(up, lift*r)), thick*r)
		}
		if j < 2 {
			thick := 1 - .07*float64(j)
			points = append(points, wide(on(.5, 0, thin(b.middle)-flat), 1.1*flat*r))
			// Bent, it is pressed together and bulges, which fills the fist.
			low := -.16 - .26*curl
			flesh = append(flesh, [2]hv{on(.3, low, .86*thick), on(.72, low, .84*thick)})
			at = add(at, mul(dir, n))
			points = append(points, wide(hvAt(at, (thin(b.end)+bone*(1-.6*float64(j))-.6*flat)*r), .6*flat*r))
			if j == 0 {
				bent.middle = at
			} else {
				bent.last = at
			}
			continue
		}
		// The tip is longer than it is thick and tapers to a round end, which reaches its radius past the tube's.
		tip := thin(.62)
		end := 1 - tip*r/n
		points = append(points, on(.5*end, 0, thin(.86)), on(end, 0, tip))
		bent.tip = points[len(points)-1].at()
		flesh = append(flesh, [2]hv{on(.45*end, -.12, .8), on(.85*end, -.1, .68)})
		nail, nailUp = [2]hv{on(.42, .2, .75), on(1-.66*r/n, .08, .6)}, up
	}
	l.put(HandFinger, s.web, points...)
	if s.pads {
		for _, p := range flesh {
			l.put(HandPalm, .016, p[0], p[1])
		}
	}
	// In a fist the nails lie against the palm, and what would show of them looks like claws.
	if nails && curl < .75 {
		l.nail(nail[0], nail[1], nailUp, r)
	}
	return bent
}

// elbow is the joint between two bones, first and second long, from a to b, on the side of the line between those that near lies on. Where they do not reach, or are too long for each other, it is on the line.
func elbow(a, near, b [3]float64, first, second float64) [3]float64 {
	ab := sub(b, a)
	far := norm(ab)
	if far < 1e-9 || first+second <= 0 {
		return near
	}
	dir := mul(ab, 1/far)
	along := (float64(first*first) - float64(second*second) + float64(far*far)) / (2 * far)
	if first+second <= far || math.Abs(along) >= first {
		return add(a, mul(ab, first/(first+second)))
	}
	out := sub(sub(near, a), mul(dir, dot(sub(near, a), dir)))
	return add(add(a, mul(dir, along)), mul(unit(out), math.Sqrt(float64(first*first)-float64(along*along))))
}

// thumb grows out of its ball, turned toward the palm, and in a fist lies across the first two fingers.
func (l *handLay) thumb(s *handStyle, fingers []bentFinger, curl float64, nails bool) {
	j := s.thumb
	index, next := fingers[0], fingers[1]
	// A thick thumb lies deeper in the fingers than one of bones and pads, or it would stand off them like a beak.
	on, over := .72, .9
	if !s.pads {
		on, over = .5, .6
	}
	under := func(f bentFinger, by float64, r float64) float64 { return f.last[1] - by*(f.r+r) }
	fist := [4][3]float64{
		j[0].at3(),
		{j[1][0] - .015, j[1][1] - .055 - .2*s.folds, j[1][2] - .015 - s.folds},
		{index.last[0] - .055, under(index, on, j[2][3]), index.last[2] + .02},
		{index.last[0]*.35 + index.middle[0]*.65 - .06, under(next, over, j[3][3]), next.last[2] - .04},
	}
	// Its bones keep their length: the middle joint swings out as far as they ask for, and the last ends where it does.
	bone := func(i int) float64 { return norm(sub(j[i+1].at3(), j[i].at3())) }
	fist[1] = elbow(fist[0], fist[1], fist[2], bone(0), bone(1))
	fist[3] = add(fist[2], mul(unit(sub(fist[3], fist[2])), bone(2)))
	var at [4][3]float64
	for i := range at {
		at[i] = lerp(j[i].at3(), fist[i], curl)
	}
	dir := unit(sub(at[3], at[2]))
	r := j[3][3]
	end := sub(at[3], mul(dir, r))
	l.put(HandThumb, .035, hvAt(at[0], j[0][3]), hvAt(at[1], j[1][3]), hvAt(lerp(at[1], at[2], .5), (.95-s.folds*(1-curl))*(j[1][3]+j[2][3])/2), hvAt(at[2], j[2][3]), hvAt(lerp(at[2], end, .5), (.98-s.folds*(1-curl))*j[2][3]), hvAt(end, r))
	// Its nail looks half to the back of the hand and half to the side, and in a fist away from the fingers.
	side := unit(cross(dir, lerp([3]float64{0, .62, .78}, [3]float64{.2, -1, 0}, curl)))
	up := cross(side, dir)
	if s.pads {
		// The pad of its tip, on the other side.
		on := func(t float64) [3]float64 { return add(lerp(at[2], at[3], t), mul(up, -.26*j[2][3])) }
		l.put(HandPalm, .02, hvAt(on(.3), .8*j[2][3]), hvAt(on(.62), .76*j[2][3]))
	}
	if !nails {
		return
	}
	r = j[2][3]
	l.nail(hvAt(add(lerp(at[2], at[3], .52), mul(up, .2*r)), .75*r), hvAt(add(sub(at[3], mul(dir, .7*r)), mul(up, .1*r)), .62*r), up, r)
}
