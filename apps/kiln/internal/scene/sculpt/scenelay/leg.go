package scenelay

import (
	"math"
	"slices"
)

// LegSpec is what an animal's leg changes of its style.
type LegSpec struct {
	// Hind makes it a hind leg, with a knee and a hock in place of an elbow and a wrist; by default the leg of two that stands further back is one.
	Hind *bool `yaml:"hind"`
	// Broad is how thick the leg is for its length, and Foot how large its foot, 1 as the style has them.
	Broad *float64 `yaml:"broad"`
	Foot  *float64 `yaml:"foot"`
	// Claw names the material of the claws, the hooves and the pads, by default a dark horn.
	Claw string `yaml:"claw"`
	// Sock is the colour of the foot and the leg up to the wrist or the hock, which runs into the leg's own above it, by default that.
	Sock string `yaml:"sock"`
}

// LegStyles are the kinds of leg: a dog's on four toes, a cat's with its claws drawn in, a bear's or a badger's on its whole sole, one with a cloven and one with a whole hoof, a hare's with its long hind foot, a bird's and a lizard's.
var LegStyles = []string{"paw", "cat", "bear", "cloven", "hoof", "hare", "bird", "lizard"}

// A legSection is the leg across its centre line at the height y over the ground, f to the front: how far the skin lies in front of the line and behind it, half the leg's width, and how far outward the line runs there. Lengths are shares of the animal's height at the withers.
type legSection struct{ f, y, front, back, half, out float64 }

// legShape is a leg of one kind.
type legShape struct {
	// joint is the height of the shoulder or the hip, and lean how far before the middle of the foot it stands.
	joint, lean float64
	sections    []legSection
	// split is the height below which the leg belongs to its foot, whose surface is finer.
	split float64
	// elbow is the point of the elbow, and heel that of the hock with the calf its cord runs up to, each f, y and a radius; cord is the cord's, 0 for a leg without one.
	elbow, heel, calf [3]float64
	cord              float64
	// joints are where the bones meet, each f, y and how far outward: the shoulder or hip, the elbow or knee, the wrist or hock and the ball of the foot. A leg of another build than a quadruped's has none.
	joints [4][3]float64
	// at is where the middle of the foot stands.
	at float64
}

// The measures follow photographs and mounted skeletons of a red fox, a house cat, a goat, a horse and a brown bear, and for the others the same bones at their own lengths.
var legShapes = map[string][2]legShape{
	"paw": {
		{joint: .72, lean: -.02, split: .225, at: .05, elbow: [3]float64{-.088, .535, .022}, joints: [4][3]float64{{.045, .68, 0}, {-.066, .535, 0}, {.006, .205, 0}, {.040, .065, 0}}, sections: []legSection{
			{-.01, .80, .055, .085, .040, -.01}, {.03, .70, .080, .125, .060, 0}, {.005, .60, .074, .118, .058, 0}, {-.022, .52, .062, .078, .048, 0}, {-.012, .45, .053, .052, .040, 0}, {0, .36, .040, .037, .031, 0}, {.004, .27, .030, .029, .0255, 0}, {.007, .205, .031, .034, .029, 0}, {.016, .145, .0265, .029, .0275, 0}, {.031, .09, .0275, .034, .034, 0}, {.043, .06, .024, .034, .036, 0}, {.047, .045, .021, .030, .032, 0}, {.049, .034, .012, .018, .021, 0}}},
		{joint: .80, lean: 0, split: .15, at: -.022, heel: [3]float64{-.118, .312, .0155}, calf: [3]float64{-.032, .440, .022}, cord: .0095, joints: [4][3]float64{{0, .80, 0}, {.095, .55, 0}, {-.095, .305, 0}, {-.030, .060, 0}}, sections: []legSection{
			{-.005, .87, .090, .090, .050, -.01}, {.015, .75, .140, .122, .074, 0}, {.045, .63, .125, .108, .068, 0}, {.07, .535, .078, .112, .054, 0}, {.038, .46, .056, .088, .043, 0}, {-.010, .385, .036, .045, .030, 0}, {-.055, .325, .026, .026, .022, 0}, {-.083, .27, .029, .032, .026, 0}, {-.078, .205, .024, .027, .0225, 0}, {-.062, .14, .0235, .027, .0245, 0}, {-.043, .09, .0265, .034, .032, 0}, {-.029, .06, .024, .034, .035, 0}, {-.025, .045, .021, .030, .031, 0}, {-.023, .034, .012, .018, .020, 0}}},
	},
	"cat": {
		{joint: .72, lean: -.025, split: .135, at: .05, elbow: [3]float64{-.088, .512, .0235}, joints: [4][3]float64{{.050, .67, 0}, {-.066, .51, 0}, {.002, .165, 0}, {.032, .050, 0}}, sections: []legSection{
			{-.04, .91, .060, .070, .020, -.036}, {-.025, .84, .072, .088, .042, -.020}, {0, .77, .086, .112, .070, .006}, {.024, .67, .100, .118, .080, .014}, {.004, .58, .082, .106, .073, .010}, {-.014, .5, .064, .080, .057, .003}, {-.006, .43, .055, .060, .0485, 0}, {-.002, .34, .0400, .0410, .0370, 0}, {0, .25, .0310, .0310, .0295, 0}, {.001, .205, .0325, .0335, .0320, 0}, {.002, .165, .0365, .0385, .0365, 0}, {.008, .115, .0320, .0340, .0335, 0}, {.020, .076, .0320, .0350, .0365, 0}, {.029, .05, .024, .032, .034, 0}, {.032, .035, .012, .017, .021, 0}}},
		{joint: .80, lean: .043, split: .135, at: -.05, heel: [3]float64{-.104, .288, .0175}, calf: [3]float64{-.034, .400, .025}, cord: .0140, joints: [4][3]float64{{0, .78, 0}, {.104, .56, 0}, {-.085, .28, 0}, {-.062, .050, 0}}, sections: []legSection{
			{.005, .81, .075, .070, .042, -.022}, {.015, .72, .140, .112, .080, -.004}, {.052, .61, .134, .108, .083, 0}, {.074, .51, .094, .116, .068, 0}, {.040, .43, .058, .084, .050, 0}, {-.010, .355, .039, .047, .0345, 0}, {-.050, .295, .0325, .034, .0295, 0}, {-.072, .245, .0345, .043, .0325, 0}, {-.078, .18, .0305, .0345, .0310, 0}, {-.076, .12, .0300, .0330, .0320, 0}, {-.066, .076, .0310, .0350, .0355, 0}, {-.056, .05, .0235, .031, .033, 0}, {-.052, .035, .012, .016, .02, 0}}},
	},
	"bear": {
		{joint: .72, lean: -.03, split: .20, at: .055, elbow: [3]float64{-.11, .49, .035}, joints: [4][3]float64{{.050, .66, 0}, {-.080, .49, 0}, {.005, .14, 0}, {.060, .060, 0}}, sections: []legSection{
			{.0, .80, .100, .120, .075, -.01}, {.04, .69, .130, .175, .112, 0}, {.02, .59, .115, .155, .105, 0}, {-.012, .48, .100, .115, .090, 0}, {-.008, .39, .094, .092, .083, 0}, {0, .30, .082, .080, .075, 0}, {.005, .21, .070, .070, .069, 0}, {.010, .15, .062, .067, .068, 0}, {.018, .11, .056, .066, .069, 0}, {.028, .08, .045, .060, .068, 0}}},
		{joint: .78, lean: 0, split: .20, at: .01, joints: [4][3]float64{{0, .76, 0}, {.100, .50, 0}, {-.035, .10, 0}, {.070, .045, 0}}, sections: []legSection{
			{-.005, .87, .120, .120, .080, -.01}, {.02, .72, .185, .165, .118, 0}, {.055, .58, .170, .150, .115, 0}, {.08, .46, .118, .130, .099, 0}, {.055, .37, .093, .098, .085, 0}, {.012, .28, .073, .077, .071, 0}, {-.020, .19, .063, .070, .064, 0}, {-.028, .12, .062, .068, .065, 0}, {-.02, .08, .055, .060, .064, 0}}},
	},
	"cloven": {
		{joint: .72, lean: -.02, split: .15, at: .035, elbow: [3]float64{-.083, .565, .021}, joints: [4][3]float64{{.050, .70, 0}, {-.062, .565, 0}, {.004, .277, 0}, {.004, .10, 0}}, sections: []legSection{
			{.0, .81, .065, .090, .045, -.01}, {.045, .71, .078, .150, .064, 0}, {.015, .61, .070, .125, .058, 0}, {-.015, .545, .058, .072, .047, 0}, {-.004, .475, .046, .047, .037, 0}, {0, .39, .033, .033, .0275, 0}, {.001, .325, .0265, .026, .0235, 0}, {.004, .277, .030, .0295, .0285, 0}, {.003, .235, .0225, .026, .0215, 0}, {.003, .175, .0175, .0215, .0172, 0}, {.003, .13, .019, .0235, .0195, 0}, {.005, .098, .0245, .0285, .025, 0}, {.016, .070, .0215, .022, .0235, 0}, {.022, .056, .018, .019, .022, 0}}},
		{joint: .80, lean: 0, split: .15, at: -.036, heel: [3]float64{-.124, .345, .015}, calf: [3]float64{-.036, .468, .020}, cord: .008, joints: [4][3]float64{{0, .80, 0}, {.090, .57, 0}, {-.105, .345, 0}, {-.068, .10, 0}}, sections: []legSection{
			{-.005, .88, .090, .090, .050, -.01}, {.015, .76, .145, .120, .074, 0}, {.042, .65, .122, .102, .065, 0}, {.06, .565, .076, .104, .050, 0}, {.024, .485, .052, .076, .039, 0}, {-.028, .41, .032, .037, .027, 0}, {-.065, .352, .0245, .022, .0205, 0}, {-.086, .295, .029, .032, .0255, 0}, {-.084, .245, .0235, .026, .0215, 0}, {-.076, .18, .0185, .021, .0172, 0}, {-.071, .13, .020, .0235, .0195, 0}, {-.067, .098, .0245, .0285, .025, 0}, {-.055, .070, .0215, .022, .0235, 0}, {-.049, .056, .018, .019, .022, 0}}},
	},
	"hoof": {
		{joint: .72, lean: .0, split: .22, at: 0, elbow: [3]float64{-.052, .575, .024}, joints: [4][3]float64{{.035, .70, 0}, {-.035, .575, 0}, {-.022, .277, 0}, {-.044, .134, 0}}, sections: []legSection{
			{0, .82, .070, .090, .050, -.01}, {.015, .71, .095, .115, .068, 0}, {.012, .62, .085, .090, .064, 0}, {.010, .545, .070, .066, .054, 0}, {.004, .487, .060, .058, .047, 0}, {-.012, .396, .042, .044, .039, 0}, {-.020, .328, .034, .034, .034, 0}, {-.022, .277, .034, .034, .036, 0}, {-.030, .2255, .027, .028, .025, 0}, {-.036, .18, .0265, .031, .026, 0}, {-.044, .134, .029, .034, .032, 0}, {-.022, .083, .027, .030, .030, 0}, {-.004, .057, .0345, .0365, .0375, 0}, {.003, .046, .030, .032, .034, 0}, {.005, .037, .018, .020, .022, 0}}},
		{joint: .80, lean: .03, split: .24, at: 0, heel: [3]float64{-.076, .402, .018}, calf: [3]float64{.008, .50, .026}, cord: .011, joints: [4][3]float64{{.036, .80, 0}, {.126, .58, 0}, {-.055, .39, 0}, {-.045, .134, 0}}, sections: []legSection{
			{.030, .89, .090, .090, .055, -.01}, {.050, .77, .150, .125, .080, 0}, {.075, .66, .130, .110, .074, 0}, {.095, .575, .085, .112, .060, 0}, {.062, .50, .062, .085, .050, 0}, {.008, .445, .050, .062, .043, 0}, {-.030, .39, .038, .036, .034, 0}, {-.048, .33, .037, .038, .035, 0}, {-.050, .262, .030, .034, .028, 0}, {-.050, .19, .029, .034, .028, 0}, {-.052, .134, .034, .038, .034, 0}, {-.026, .083, .028, .031, .030, 0}, {-.005, .057, .0345, .0365, .0375, 0}, {.002, .046, .030, .032, .034, 0}, {.004, .037, .018, .020, .022, 0}}},
	},
	"hare": {
		{joint: .66, lean: -.01, split: .215, at: .05, elbow: [3]float64{-.075, .42, .020}, joints: [4][3]float64{{.035, .60, 0}, {-.055, .42, 0}, {.008, .15, 0}, {.038, .060, 0}}, sections: []legSection{
			{-.01, .74, .060, .080, .045, -.01}, {.02, .62, .078, .105, .058, 0}, {.0, .50, .066, .090, .052, 0}, {-.018, .41, .052, .064, .042, 0}, {-.008, .33, .042, .042, .034, 0}, {.002, .24, .033, .031, .029, 0}, {.008, .17, .029, .029, .028, 0}, {.02, .115, .027, .029, .029, 0}, {.036, .07, .025, .032, .033, 0}, {.044, .052, .021, .030, .034, 0}, {.048, .034, .012, .018, .020, 0}}},
		{joint: .62, lean: .02, split: .16, at: .03, joints: [4][3]float64{{-.005, .60, 0}, {.150, .37, 0}, {-.110, .085, 0}, {.100, .035, 0}}, sections: []legSection{
			{-.02, .74, .100, .110, .060, -.01}, {.02, .62, .165, .160, .086, 0}, {.06, .49, .185, .175, .090, 0}, {.10, .37, .145, .175, .078, 0}, {.095, .27, .095, .150, .058, 0}, {.02, .195, .062, .090, .043, 0}, {-.07, .135, .046, .056, .036, 0}, {-.125, .09, .042, .044, .034, 0}, {-.14, .06, .034, .034, .032, 0}}},
	},
}

// A bird and a lizard have one leg for both ends.
func init() {
	bird := legShape{joint: .84, lean: .03, split: .13, at: .02, sections: []legSection{
		{.03, .92, .080, .090, .060, 0}, {.06, .79, .118, .122, .080, 0}, {.05, .66, .082, .096, .060, 0}, {-.015, .55, .044, .056, .037, 0}, {-.058, .465, .0275, .030, .0245, 0}, {-.048, .39, .0175, .020, .0165, 0}, {-.025, .23, .0150, .0165, .0145, 0}, {-.004, .10, .0160, .0180, .0165, 0}, {.0, .05, .018, .020, .020, 0}}}
	legShapes["bird"] = [2]legShape{bird, bird}
	lizard := func(knee float64) legShape {
		return legShape{joint: 1, lean: 0, split: .18, at: 0, joints: [4][3]float64{{0, .95, 0}, {knee, .50, .105}, {.20 * knee, .15, .02}, {.02, .05, 0}}, sections: []legSection{
			{0, 1.06, .085, .085, .080, 0}, {.25 * knee, .88, .098, .098, .092, .03}, {.85 * knee, .66, .088, .088, .082, .085}, {knee, .50, .074, .074, .070, .105}, {.80 * knee, .36, .066, .066, .062, .085}, {.35 * knee, .20, .050, .050, .047, .035}, {.12 * knee, .12, .043, .043, .044, .012}, {.05 * knee, .085, .033, .033, .038, .004}, {0, .055, .021, .022, .028, 0}, {0, .035, .010, .010, .014, 0}}}
	}
	legShapes["lizard"] = [2]legShape{lizard(-.17), lizard(.19)}
}

// LegKind is what a solid of a leg is made of and where it belongs.
type LegKind int

const (
	// LegSkin is the leg down to its foot, LegFoot the foot, whose surface is finer, and LegClaw, LegHoof and LegPad are horn on the foot.
	LegSkin LegKind = iota
	LegFoot
	LegClaw
	LegHoof
	LegPad
)

// LegPart is one solid of a leg: a tube through Points, each a place, a radius and how much further it reaches to either side of the centre line across Up, which joins the parts before it over K.
type LegPart struct {
	Kind   LegKind
	Points [][5]float64
	Up     [3]float64
	K      float64
	// Oval makes the tube as round across as an ellipse; any other has flat sides and round edges.
	Oval bool
}

// LegPose is how a leg stands: its shoulder or hip, the middle of its foot on the ground, the way its toes point and the way out from the body, each of length 1 and level.
type LegPose struct {
	Joint, Foot  [3]float64
	Ahead, Aside [3]float64
	Length       float64
}

// PoseLeg is the pose of a leg from its joint at a to the ground under its foot at b, whose toes point to the front, along +z. ok is false when b is not below a.
func PoseLeg(a, b [3]float64) (LegPose, bool) {
	p := LegPose{Joint: a, Foot: b, Ahead: [3]float64{0, 0, 1}, Aside: [3]float64{1, 0, 0}}
	if a[0]+b[0] < 0 {
		p.Aside[0] = -1
	}
	d := sub(a, b)
	p.Length = math.Sqrt(dot(d, d))
	return p, p.Length > 1e-9 && d[1] > .1*p.Length
}

// A legMaker puts the solids of a leg into place.
type legMaker struct {
	legShape
	p     LegPose
	size  float64
	broad float64
	foot  float64
	parts []LegPart
}

// place is the point f to the front, y over the ground and x outward of the leg, whose joint and foot stand where the pose has them.
func (m *legMaker) place(f, y, x float64) [3]float64 {
	t := y / m.joint
	up := 0.0
	if t > 1 {
		up, t = (t-1)*m.joint*m.size, 1
	}
	f -= m.at + m.lean*t
	q := add(m.p.Foot, mul(sub(m.p.Joint, m.p.Foot), t))
	q = add(q, add(mul(m.p.Ahead, f*m.size), mul(m.p.Aside, x*m.size)))
	q[1] += up
	return q
}

// onFoot is place for a point of the foot, which grows with it about its middle.
func (m *legMaker) onFoot(f, y, x float64) [3]float64 {
	return m.place(m.at+(f-m.at)*m.foot, y*m.foot, x*m.foot)
}

// put adds a tube through points of f, y, x, a radius and a width, across up.
func (m *legMaker) put(kind LegKind, k float64, up [3]float64, points ...[5]float64) {
	q := LegPart{Kind: kind, K: k * m.size, Up: up, Points: make([][5]float64, len(points))}
	grow := m.size
	if kind != LegSkin {
		grow *= m.foot
		q.K *= m.foot
	}
	for i, v := range points {
		at := m.place(v[0], v[1], v[2])
		if kind != LegSkin {
			at = m.onFoot(v[0], v[1], v[2])
		}
		q.Points[i] = [5]float64{at[0], at[1], at[2], v[3] * grow, v[4] * grow}
	}
	m.parts = append(m.parts, q)
}

// sectionSteps is how many rows smoothSections lays from one section to the next: a tube runs straight between its points where its thickness changes little, and the creases of fewer show as rings round a smooth leg.
const sectionSteps = 6

// smoothSections is the sections with rows laid between them on a smooth curve through them.
func smoothSections(rows []legSection) []legSection {
	out := make([]legSection, 0, sectionSteps*len(rows))
	for i := range len(rows) - 1 {
		a, b, c, d := rows[max(i-1, 0)], rows[i], rows[i+1], rows[min(i+2, len(rows)-1)]
		for k := range sectionSteps {
			t := float64(k) / sectionSteps
			curve := func(get func(s *legSection) float64) float64 {
				// The slope at a section is that from the one before it to the one after, by height.
				y0, y1, y2, y3 := a.y, b.y, c.y, d.y
				u, v := (get(&c)-get(&a))/(y2-y0)*(y2-y1), (get(&d)-get(&b))/(y3-y1)*(y2-y1)
				return (2*t*t*t-3*t*t+1)*get(&b) + (t*t*t-2*t*t+t)*u + (3*t*t-2*t*t*t)*get(&c) + (t*t*t-t*t)*v
			}
			out = append(out, legSection{
				curve(func(s *legSection) float64 { return s.f }), b.y + t*(c.y-b.y), curve(func(s *legSection) float64 { return s.front }),
				curve(func(s *legSection) float64 { return s.back }), curve(func(s *legSection) float64 { return s.half }), curve(func(s *legSection) float64 { return s.out }),
			})
		}
	}
	return append(out, rows[len(rows)-1])
}

// tubeCurve is the points of a tube with more laid between them on a smooth curve through them.
func tubeCurve(points ...[5]float64) [][5]float64 {
	var out [][5]float64
	for i := range len(points) - 1 {
		a, b, c, d := points[max(i-1, 0)], points[i], points[i+1], points[min(i+2, len(points)-1)]
		for k := range sectionSteps {
			t := float64(k) / sectionSteps
			var q [5]float64
			for j := range q {
				q[j] = b[j] + t/2*(c[j]-a[j]+t*(2*a[j]-5*b[j]+4*c[j]-d[j]+t*(3*(b[j]-c[j])+d[j]-a[j])))
			}
			// The curve swings past a width of none.
			q[4] = max(q[4], 0)
			out = append(out, q)
		}
	}
	return append(out, points[len(points)-1])
}

// mixSections is the section t of the way from a to b.
func mixSections(a, b legSection, t float64) legSection {
	mix := func(u, v float64) float64 { return u + t*(v-u) }
	return legSection{mix(a.f, b.f), mix(a.y, b.y), mix(a.front, b.front), mix(a.back, b.back), mix(a.half, b.half), mix(a.out, b.out)}
}

// A leg and its foot are two surfaces of different fineness. Over the stretch lap below the split both follow the same sections, so that they are one surface where they cross in its middle; from there each lies deeper than the other, by sliver at the stretch's end, where its own end then does not show, and beyond it dives by sunk over the height dip.
const (
	lap    = .032
	sliver = .0008
	dip    = .014
	sunk   = .022
)

// dive is how deep the leg, or else its foot, lies under the surface the two share at the height y.
func (m *legMaker) dive(y float64, foot bool) float64 {
	past := m.split - lap/2 - y
	if foot {
		past = -past
	}
	return sliver*min(max(past, 0)/(lap/2), 1) + sunk*max(past-lap/2, 0)/dip
}

// limb adds the leg's own tube between two heights, as the part of a kind.
func (m *legMaker) limb(kind LegKind, from, to float64) {
	q := LegPart{Kind: kind, Up: m.p.Aside, Oval: true}
	at := func(s legSection) {
		depth, half := m.broad*(s.front+s.back)/2, m.broad*s.half
		if y := s.y; y < .2 {
			// A leg that was made slimmer or fatter still fits its foot.
			t := min((.2-y)/.12, 1)
			depth, half = depth*(1+t*(m.foot/m.broad-1)), half*(1+t*(m.foot/m.broad-1))
		}
		c := m.place(s.f+(s.front-s.back)/2*m.broad, s.y, s.out)
		deep := m.dive(s.y, kind == LegFoot)
		depth, half = max(depth-deep, .3*depth), max(half-deep, .3*half)
		r, w := half, depth-half
		if w < 0 {
			r, w = (half+depth)/2, 0
		}
		q.Points = append(q.Points, [5]float64{c[0], c[1], c[2], r * m.size, w * m.size})
	}
	if kind == LegSkin {
		// The top of the leg is round, for where the body is thin over it.
		s := m.sections[0]
		at(legSection{s.f, s.y + .03, .45 * s.front, .45 * s.back, .5 * s.half, s.out})
	}
	// A row closer to a cut than this is the cut.
	const same = 7e-4
	rows := smoothSections(m.sections)
	// The leg is cut at its ends and where it leaves its foot.
	var cuts []float64
	for _, y := range []float64{m.split + dip, m.split, m.split - lap/2, m.split - lap, m.split - lap - dip} {
		if y <= from+same && y >= to-same {
			cuts = append(cuts, y)
		}
	}
	for i, s := range rows {
		if i > 0 {
			// Where the leg is cut, the section between two is their mean by height.
			for _, y := range cuts {
				if b := rows[i-1]; b.y > y && s.y <= y {
					at(mixSections(b, s, (b.y-y)/(b.y-s.y)))
				}
			}
		}
		if near := func(y float64) bool { return math.Abs(s.y-y) < same }; s.y <= from && s.y >= to && !slices.ContainsFunc(cuts, near) {
			at(s)
		}
	}
	m.parts = append(m.parts, q)
}

// oval is put for a solid as round across as an ellipse, sharp at its ends.
func (m *legMaker) oval(kind LegKind, up [3]float64, points ...[5]float64) {
	m.put(kind, 0, up, points...)
	m.parts[len(m.parts)-1].Oval = true
}

// LegJoint is a joint of a leg and where it is, named as kiln rig names a quadruped's landmarks, without the side.
type LegJoint struct {
	Name string
	Pos  [3]float64
}

// LegJoints are the joints of a leg of a style, standing as p does, from the body down to the tips of the toes; none for a leg that is not a quadruped's.
func LegJoints(style string, hind bool, o *LegSpec, p LegPose) []LegJoint {
	m, names := newLegMaker(style, hind, o, p), [5]string{"shoulder", "elbow", "wrist", "frontPaw", "frontToe"}
	if m.joints[0][1] == 0 {
		return nil
	}
	if hind {
		names = [5]string{"hip", "knee", "hock", "hindPaw", "hindToe"}
	}
	out := make([]LegJoint, 0, len(names))
	for i, v := range m.joints {
		at := m.place(v[0], v[1], v[2])
		if i == len(m.joints)-1 {
			at = m.onFoot(v[0], v[1], v[2])
		}
		out = append(out, LegJoint{names[i], at})
	}
	reach := 0.0
	for _, q := range Leg(style, hind, o, p) {
		if q.Kind != LegFoot && q.Kind != LegHoof {
			continue
		}
		for _, v := range q.Points {
			reach = max(reach, dot(sub([3]float64{v[0], v[1], v[2]}, p.Foot), p.Ahead)+.5*v[3])
		}
	}
	toe := add(p.Foot, mul(p.Ahead, reach))
	toe[1] += .025 * m.size
	return append(out, LegJoint{names[4], toe})
}

// SockAt is how much of the sock's colour a leg standing as p does has at the height of q: 1 at the foot and 0 from below the elbow up.
func SockAt(p LegPose, q [3]float64) float64 {
	t := min(max((.46-(q[1]-p.Foot[1])/(p.Joint[1]-p.Foot[1]))/.18, 0), 1)
	return t * t * (3 - 2*t)
}

// newLegMaker is the maker of a leg of a style, standing as p does.
func newLegMaker(style string, hind bool, o *LegSpec, p LegPose) *legMaker {
	shapes := legShapes[style]
	m := &legMaker{legShape: shapes[0], p: p, broad: 1, foot: 1}
	if hind {
		m.legShape = shapes[1]
	}
	if o != nil && o.Broad != nil {
		m.broad = *o.Broad
		m.foot = 1 + .5*(m.broad-1)
	}
	if o != nil && o.Foot != nil {
		m.foot = *o.Foot
	}
	m.size = p.Length / m.joint
	return m
}

// Leg is the solids of an animal's leg of a style, standing as p does, in the order they join.
func Leg(style string, hind bool, o *LegSpec, p LegPose) []LegPart {
	if _, ok := legShapes[style]; !ok {
		style = LegStyles[0]
	}
	m := newLegMaker(style, hind, o, p)
	m.limb(LegSkin, 2, m.split-lap-dip)
	side, b := p.Aside, m.broad
	if e := m.elbow; e[2] > 0 {
		m.put(LegSkin, .03, side, [5]float64{-.02, e[1] - .06, 0, 1.3 * e[2] * b, 0}, [5]float64{e[0], e[1], 0, e[2] * b, 0})
		m.put(LegSkin, .03, side, [5]float64{.012, e[1] - .03, .012, .9 * e[2] * b, 0}, [5]float64{.018, e[1] - .10, .014, 1.1 * e[2] * b, 0}, [5]float64{.014, e[1] - .19, .008, .5 * e[2] * b, 0})
	}
	if h, c := m.heel, m.calf; h[2] > 0 {
		// The heel bone, the cord that pulls it and the skin between the cord and the shin, which lies in a hollow.
		m.put(LegSkin, .012, side, [5]float64{h[0] + .035, h[1] - .05, 0, 1.15 * h[2] * b, 0}, [5]float64{h[0] + .008, h[1] - .022, 0, 1.1 * h[2] * b, 0}, [5]float64{h[0], h[1], 0, .95 * h[2] * b, 0})
		var cord [][5]float64
		for _, s := range smoothSections([]legSection{{f: h[0], y: h[1], half: .85 * h[2]}, {f: h[0] + .018, y: h[1] + .040, half: 1.15 * m.cord}, {f: (h[0]+c[0])/2 + .009, y: (h[1]+c[1])/2 + .014, half: 1.1 * m.cord}, {f: c[0] + .012, y: c[1], half: .9 * c[2]}, {f: c[0] + .030, y: c[1] + .05, half: .6 * c[2]}}) {
			cord = append(cord, [5]float64{s.f, s.y, 0, s.half * b, 0})
		}
		m.put(LegSkin, .018, side, cord...)
		m.put(LegSkin, .012, side, [5]float64{h[0] + .024, h[1], 0, .6 * m.cord, .016}, [5]float64{h[0] + .050, h[1] + .05, 0, .6 * m.cord, .020}, [5]float64{h[0] + .092, h[1] + .095, 0, .7 * m.cord, .018})
	}
	m.limb(LegFoot, m.split+dip, 0)
	switch style {
	case "paw":
		m.paw(hind, 1)
	case "cat":
		size := 1.0
		if hind {
			size = .92
		}
		m.softPaw(size)
	case "hare":
		if hind {
			m.sole(4, -.185, .215, .050, .043, .020, .0045)
		} else {
			m.paw(false, .88)
		}
	case "bear":
		if hind {
			m.sole(5, -.125, .150, .060, .080, .038, .0082)
		} else {
			m.sole(5, -.055, .165, .062, .086, .058, .0090)
		}
	case "cloven":
		m.cloven()
	case "hoof":
		m.oval(LegHoof, side, [5]float64{m.at - .005, .050, 0, .0320, .003}, [5]float64{m.at + .008, -.006, 0, .0440, .0090})
	case "bird":
		m.talons([]float64{-.48, 0, .48}, []float64{.185, .235, .175}, .0155, .034, .12)
	case "lizard":
		m.talons([]float64{-.95, -.48, -.08, .30, .80}, []float64{.17, .25, .30, .27, .17}, .0165, .034, 0)
	}
	return m.parts
}

// paw adds four toes with their claws and pads, the outer two set back, and the small fifth on the inside of a foreleg.
func (m *legMaker) paw(hind bool, slim float64) {
	o, side := m.at-.05, m.p.Aside
	// The back of the paw, smooth down to the knuckles, before which the toes part.
	m.put(LegFoot, .018, [3]float64{0, 1, 0}, tubeCurve([5]float64{o + .018, .0580, 0, .0220 * slim, .0130 * slim}, [5]float64{o + .044, .0450, 0, .0240 * slim, .0180 * slim}, [5]float64{o + .062, .0330, 0, .0175 * slim, .0230 * slim})...)
	for _, d := range [4]struct{ x, back, turn, r float64 }{{-.0425, .026, .35, .0150}, {-.0155, 0, .10, .0160}, {.0155, 0, -.10, .0160}, {.0425, .026, -.35, .0150}} {
		x, r := slim*d.x, slim*d.r
		at := func(f, y, x, r float64) [5]float64 { return [5]float64{o + f, y, x, r, 0} }
		tip := [3]float64{.104 - d.back, .0185, 1.13 * x}
		m.put(LegFoot, .007, side, at(.014-.3*d.back, .088, .50*x, .72*r), at(.043-.7*d.back, .062, .84*x, .94*r), at(.072-d.back, .044, 1.02*x, 1.05*r), at(tip[0]-.014, .0250, 1.11*x, 1.02*r), at(tip[0], tip[1], tip[2], .86*r))
		m.put(LegClaw, 0, side, at(tip[0]+.006, .0250, tip[2], .0062), at(tip[0]+.018, .0255, tip[2], .0056), at(tip[0]+.027, .0190, tip[2], .0036), at(tip[0]+.033, .0090, tip[2], .0012))
		m.put(LegPad, 0, side, at(tip[0]-.019, .0066, tip[2], .0108*slim), at(tip[0]-.003, .0062, tip[2], .0096*slim))
	}
	for _, x := range []float64{-1, 1} {
		m.put(LegPad, 0, side, [5]float64{o + .036, .0105, x * .0190 * slim, .0120 * slim, 0}, [5]float64{o + .050, .0100, x * .0120 * slim, .0120 * slim, 0})
	}
	m.put(LegPad, 0, side, [5]float64{o + .046, .0105, 0, .0125 * slim, 0}, [5]float64{o + .062, .0095, 0, .0112 * slim, 0})
	if !hind {
		m.put(LegFoot, .006, side, [5]float64{o + .000, .190, -.018, .011, 0}, [5]float64{o + .008, .160, -.034, .0100, 0})
		m.put(LegClaw, 0, side, [5]float64{o + .013, .157, -.0385, .0052, 0}, [5]float64{o + .021, .147, -.041, .0040, 0}, [5]float64{o + .022, .135, -.040, .0008, 0})
	}
}

// softPaw adds a cat's foot: four round toes close together, the outer two a little back, whose claws are drawn in.
func (m *legMaker) softPaw(size float64) {
	o, side, flat := m.at-.040, m.p.Aside, [3]float64{0, 1, 0}
	pt := func(f, y, x, r, wide float64) [5]float64 {
		return [5]float64{o + size*f, size * y, size * x, size * r, size * wide}
	}
	// The back of the paw slopes from the ankle to the knuckles without a step, and from under it the toes come.
	m.put(LegFoot, .022, flat, tubeCurve(pt(.018, .0215, 0, .0180, .0120), pt(.034, .0360, 0, .0315, .0060), pt(.054, .0320, 0, .0275, .0165), pt(.074, .0250, 0, .0190, .0240))...)
	for _, d := range [4]struct{ x, back, r float64 }{{-.0365, .024, .0182}, {-.0126, 0, .0195}, {.0126, 0, .0195}, {.0365, .024, .0182}} {
		at := func(f, y, x, r, tall float64) [5]float64 { return pt(f-d.back, y, x*d.x, r*d.r, tall) }
		m.put(LegFoot, .006, side, tubeCurve(at(.048, .0275, .55, .66, .002), at(.070, .0285, 1, 1.02, .0040), at(.090, .0225, 1.03, 1.05, .0010), at(.102, .0190, 1.03, .95, 0))...)
		// The pads are soft cushions sunk into the toes, of which little shows from above.
		m.put(LegPad, 0, side, at(.070, .0078, 1.03, .50, 0), at(.097, .0076, 1.03, .48, 0))
	}
	for _, x := range []float64{-1, 1} {
		m.put(LegPad, 0, side, pt(.022, .0084, x*.0150, .0105, 0), pt(.036, .0080, x*.0095, .0105, 0))
	}
	m.put(LegPad, 0, side, pt(.032, .0084, 0, .0112, 0), pt(.046, .0078, 0, .0102, 0))
}

// sole adds a foot that stands on all of itself, from back to front, high at the ankle and half as wide as wide, with n toes that end in claws of a length and a radius.
func (m *legMaker) sole(n int, back, front, high, wide, claw, clawR float64) {
	long, flat := front-back, [3]float64{0, 1, 0}
	at := func(f, y, r, half float64) [5]float64 { return [5]float64{f, y, 0, r, math.Max(half-r, 0)} }
	m.put(LegFoot, .05, flat, tubeCurve(at(back+.030, .031, .0275, .56*wide), at(back+.055, .036, .0325, .76*wide), at(back+.42*long, .6*high+.005, .6*high, .84*wide), at(back+.66*long, .038, .033, .92*wide), at(front-.066, .029, .0245, .90*wide))...)
	side := m.p.Aside
	for i := range n {
		u := 2*float64(i)/float64(n-1) - 1
		x := .84 * wide * u
		tip := front - .030*u*u - .012
		if u < 0 {
			tip -= .006
		}
		r := math.Min(.0225, .97*wide/float64(n))
		if u*u == 1 {
			r *= .9
		}
		m.put(LegFoot, .007, side, [5]float64{tip - .083, .036, .88 * x, .90 * r, 0}, [5]float64{tip - .040, .0305, 1.02 * x, 1.0 * r, 0}, [5]float64{tip - .012, .0262, 1.07 * x, r, 0}, [5]float64{tip, .0235, 1.07 * x, .88 * r, 0})
		l := claw * (1 - .12*math.Abs(u))
		m.put(LegClaw, 0, side, [5]float64{tip + .006, .0320, 1.07 * x, clawR, 0}, [5]float64{tip + .38*l, .0370, 1.07 * x, .95 * clawR, 0}, [5]float64{tip + .72*l, .0300, 1.07 * x, .62 * clawR, 0}, [5]float64{tip + l, .009, 1.07 * x, .15 * clawR, 0})
		m.put(LegPad, 0, side, [5]float64{tip - .020, .0074, 1.07 * x, .0118, 0}, [5]float64{tip - .002, .0070, 1.07 * x, .0108, 0})
	}
	m.put(LegPad, 0, flat, [5]float64{front - .092, .0105, 0, .0120, .78*wide - .0120}, [5]float64{front - .068, .0100, 0, .0115, .80*wide - .0115})
	if long > .25 {
		m.put(LegPad, 0, flat, [5]float64{back + .022, .0105, 0, .0120, .22 * wide}, [5]float64{back + .052, .0105, 0, .0120, .40 * wide}, [5]float64{back + .5*long, .0092, 0, .0105, .46 * wide})
	}
}

// cloven adds the two halves of a hoof, each a wedge that is high at the heel and low at the toe, and the two small ones behind.
func (m *legMaker) cloven() {
	o, side := m.at, m.p.Aside
	for _, s := range []float64{-1, 1} {
		m.put(LegFoot, .010, side, [5]float64{o - .028, .084, s * .008, .0185, .003}, [5]float64{o - .019, .062, s * .0120, .0170, .005}, [5]float64{o - .012, .050, s * .0140, .0158, .0105}, [5]float64{o - .009, .040, s * .0140, .0100, .0060})
		m.oval(LegHoof, side, [5]float64{o - .008, .047, s * .0140, .0128, .0105}, [5]float64{o + .009, -.006, s * .0178, .0172, .0270})
		m.put(LegFoot, .007, side, [5]float64{o - .042, .096, s * .010, .0130, 0}, [5]float64{o - .060, .088, s * .0150, .0108, 0})
		m.put(LegHoof, 0, side, [5]float64{o - .060, .086, s * .0155, .0098, 0}, [5]float64{o - .065, .073, s * .0160, .0070, 0})
	}
}

// talons adds toes that lie on the ground, turned outward by turns and of these lengths, each with a knuckle at its joints and a claw, and one of length rear behind.
func (m *legMaker) talons(turns, lengths []float64, r, claw, rear float64) {
	if rear > 0 {
		turns, lengths = append(append([]float64{}, turns...), math.Pi), append(append([]float64{}, lengths...), rear)
	}
	o, side := m.at, m.p.Aside
	for i, a := range turns {
		sin, cos := math.Sincos(a)
		l := lengths[i]
		at := func(t, y, k float64) [5]float64 { return [5]float64{o + t*l*cos, y, t * l * sin, k * r, 0} }
		n := 3
		points := [][5]float64{{o, .052, 0, 1.1 * r, 0}, at(.16, .038, 1.1)}
		for j := range n {
			t := .30 + .62*float64(j)/float64(n-1)
			points = append(points, at(t, 1.03*r, 1.06-.10*float64(j)))
			if j < n-1 {
				points = append(points, at(t+.155, 1.02*r, .86-.08*float64(j)))
			}
		}
		points = append(points, at(1, .95*r, .72))
		m.put(LegFoot, .010, side, points...)
		reach := func(d, y, k float64) [5]float64 {
			return [5]float64{o + (l+d*claw)*cos, y, (l + d*claw) * sin, k * r, 0}
		}
		m.put(LegClaw, 0, side, reach(-.05, 1.05*r, .52), reach(.35, 1.25*r, .46), reach(.70, .85*r, .28), reach(1, .2*r, .05))
	}
}
