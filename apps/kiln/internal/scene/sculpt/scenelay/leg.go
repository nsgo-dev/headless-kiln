package scenelay

import (
	"math"
	"slices"
)

// LegSpec is what an animal's leg changes of its style.
type LegSpec struct {
	// Hind makes it a hind leg, with a knee and a hock in place of an elbow and a wrist; by default the leg of two that stands further back is one.
	Hind *bool `yaml:"hind"`
	// Stand has a hare stand up on its toes behind, as when it walks, where it else sits on its long soles.
	Stand bool `yaml:"stand"`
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

// The measures follow photographs and mounted skeletons of a red fox, a house cat, cloven-hoofed animals, a horse and a brown bear, and for the others the same bones at their own lengths.
var legShapes = map[string][2]legShape{
	"paw": {
		{joint: .72, lean: 0, split: .135, at: .05, elbow: [3]float64{-.072, .505, .024}, joints: [4][3]float64{{.08, .68, 0}, {-.035, .5, 0}, {-.005, .15, 0}, {.026, .045, 0}}, sections: []legSection{
			{.05, .8, .0504, .0648, .0302, -.06}, {.06, .7, .1, .13, .066, -.014}, {.03, .6, .092, .118, .066, 0}, {-.005, .52, .072, .078, .056, 0}, {-.008, .45, .058, .058, .047, 0}, {-.005, .39, .048, .048, .04, 0}, {-.006, .3, .0435, .0435, .034, 0}, {-.007, .235, .039, .04, .0315, 0}, {-.007, .185, .0355, .037, .031, 0}, {-.007, .148, .034, .037, .031, 0}, {-.003, .115, .031, .034, .03, 0}, {.008, .078, .03, .032, .034, 0}, {.024, .055, .026, .034, .036, 0}, {.04, .044, .021, .03, .032, 0}, {.046, .034, .012, .018, .021, 0}}},
		{joint: .8, lean: .05, split: .135, at: -.022, heel: [3]float64{-.068, .247, .0215}, calf: [3]float64{.038, .405, .024}, cord: .0105, joints: [4][3]float64{{.028, .8, 0}, {.143, .49, 0}, {-.044, .235, 0}, {-.048, .045, 0}}, sections: []legSection{
			{.038, .86, .072, .072, .036, -.06}, {.058, .75, .16, .14, .078, -.014}, {.103, .63, .145, .14, .076, 0}, {.138, .53, .105, .125, .064, 0}, {.123, .445, .078, .085, .05, 0}, {.083, .378, .06, .06, .04, 0}, {.04, .325, .046, .046, .032, 0}, {.006, .285, .037, .037, .0285, 0}, {-.025, .25, .036, .034, .029, 0}, {-.044, .215, .034, .032, .0285, 0}, {-.052, .17, .029, .03, .0255, 0}, {-.053, .125, .0285, .03, .0255, 0}, {-.052, .085, .03, .033, .031, 0}, {-.042, .058, .027, .035, .035, 0}, {-.028, .043, .021, .03, .031, 0}, {-.024, .034, .012, .018, .02, 0}}},
	},
	"cat": {
		{joint: .72, lean: 0, split: .135, at: .05, elbow: [3]float64{-.085, .495, .026}, joints: [4][3]float64{{.07, .67, 0}, {-.05, .5, 0}, {.002, .165, 0}, {.035, .045, 0}}, sections: []legSection{
			{-.04, .91, .06, .07, .02, -.036}, {-.025, .84, .075, .092, .042, -.02}, {0, .77, .092, .115, .07, .006}, {.02, .67, .108, .12, .08, .014}, {.005, .58, .098, .104, .075, .01}, {0, .51, .092, .086, .066, .003}, {-.002, .45, .074, .078, .0575, 0}, {-.003, .39, .062, .064, .0495, 0}, {-.003, .33, .0555, .056, .0435, 0}, {-.001, .27, .0475, .0485, .0375, 0}, {.001, .215, .042, .0425, .035, 0}, {.001, .165, .042, .044, .0385, 0}, {.003, .115, .0365, .0375, .0355, 0}, {.01, .078, .037, .039, .037, 0}, {.024, .05, .029, .036, .0355, 0}, {.03, .035, .014, .02, .022, 0}}},
		{joint: .8, lean: -.12, split: .135, at: -.05, heel: [3]float64{-.229, .271, .02}, calf: [3]float64{-.172, .395, .026}, cord: .0125, joints: [4][3]float64{{-.17, .79, 0}, {-.01, .39, 0}, {-.213, .255, 0}, {-.065, .045, 0}}, sections: []legSection{
			{-.185, .81, .08, .075, .042, -.022}, {-.15, .71, .145, .095, .078, -.004}, {-.125, .61, .155, .105, .084, 0}, {-.108, .51, .13, .118, .074, 0}, {-.086, .42, .096, .098, .058, 0}, {-.116, .352, .078, .075, .047, 0}, {-.16, .296, .059, .059, .0385, 0}, {-.187, .252, .048, .053, .0345, 0}, {-.178, .205, .042, .047, .032, 0}, {-.154, .16, .036, .038, .03, 0}, {-.123, .113, .036, .039, .031, 0}, {-.095, .078, .036, .037, .034, 0}, {-.074, .05, .03, .036, .034, 0}, {-.066, .035, .015, .02, .021, 0}}},
	},
	"bear": {
		{joint: .72, lean: 0, split: .2, at: .055, elbow: [3]float64{-.093, .41, .035}, joints: [4][3]float64{{.045, .66, 0}, {-.007, .396, 0}, {-.013, .088, 0}, {.06, .045, 0}}, sections: []legSection{
			{0, .8, .072, .0864, .054, -.06}, {.04, .69, .13, .165, .112, -.014}, {.02, .59, .115, .15, .105, 0}, {-.007, .48, .105, .115, .09, 0}, {-.015, .39, .092, .094, .083, 0}, {-.017, .29, .08, .08, .075, 0}, {-.013, .2, .066, .067, .067, 0}, {-.012, .14, .058, .061, .063, 0}, {-.007, .1, .054, .064, .066, 0}, {.01, .07, .048, .07, .07, 0}, {.027, .045, .042, .077, .071, 0}, {.034, .025, .03, .064, .058, 0}}},
		{joint: .78, lean: 0, split: .2, at: .01, joints: [4][3]float64{{0, .76, 0}, {.065, .46, 0}, {-.068, .095, 0}, {.06, .045, 0}}, sections: []legSection{
			{0, .87, .0864, .0864, .0576, -.06}, {.01, .72, .175, .175, .118, -.014}, {.02, .58, .165, .165, .115, 0}, {.018, .47, .135, .14, .1, 0}, {-.005, .38, .106, .108, .088, 0}, {-.035, .29, .087, .089, .076, 0}, {-.056, .2, .076, .076, .068, 0}, {-.06, .13, .073, .075, .067, 0}, {-.056, .085, .067, .082, .068, 0}, {-.048, .045, .058, .088, .067, 0}, {-.044, .025, .044, .074, .052, 0}}},
	},
	"cloven": {
		{joint: .72, lean: -.02, split: .15, at: .035, elbow: [3]float64{-.083, .552, .021}, joints: [4][3]float64{{.085, .665, 0}, {-.075, .55, 0}, {-.001, .291, 0}, {0, .105, 0}}, sections: []legSection{
			{0, .797, .0468, .0648, .0324, -.06}, {.045, .697, .078, .15, .064, -.014}, {.015, .597, .07, .125, .058, 0}, {-.0175, .5339, .0605, .0751, .0493, 0}, {-.0162, .4704, .0533, .0544, .0431, 0}, {-.0165, .3934, .0422, .0422, .0346, 0}, {-.0076, .3345, .0353, .0346, .0298, 0}, {.0001, .291, .0402, .0395, .0365, 0}, {-.0005, .2469, .0315, .0364, .0279, 0}, {.0002, .1838, .0252, .031, .0227, 0}, {.0006, .1365, .0283, .0351, .0261, 0}, {.003, .1029, .0394, .0458, .0336, 0}, {.014, .0735, .0417, .0427, .0301, 0}, {.02, .0588, .0349, .0368, .0274, 0}}},
		{joint: .80, lean: 0, split: .15, at: -.036, heel: [3]float64{-.101, .334, .0175}, calf: [3]float64{-.019, .4612, .02}, cord: .008, joints: [4][3]float64{{-.03, .82, 0}, {.055, .58, 0}, {-.088, .318, 0}, {-.074, .108, 0}}, sections: []legSection{
			{-.005, .89, .0648, .0648, .036, -.06}, {.015, .77, .145, .12, .074, -.014}, {.042, .66, .122, .102, .065, 0}, {.0608, .5742, .0799, .1094, .0506, 0}, {.0381, .481, .0642, .0943, .0473, 0}, {-.0095, .3937, .0434, .0502, .0346, 0}, {-.0487, .3262, .0261, .0234, .0257, 0}, {-.0729, .2751, .0353, .0389, .0325, 0}, {-.0738, .2323, .0311, .0344, .028, 0}, {-.0708, .1766, .0253, .0288, .0228, 0}, {-.071, .1337, .0284, .0334, .0262, 0}, {-.0703, .1058, .0369, .043, .0336, 0}, {-.059, .0756, .0383, .0392, .0301, 0}, {-.053, .0605, .0317, .0335, .0275, 0}}},
	},
	"hoof": {
		{joint: .72, lean: .0, split: .22, at: 0, elbow: [3]float64{-.087, .57, .022}, joints: [4][3]float64{{.06, .68, 0}, {-.075, .553, 0}, {-.046, .306, 0}, {-.045, .108, 0}}, sections: []legSection{
			{-.01, .82, .054, .0684, .036, -.06}, {0, .71, .1, .115, .068, -.014}, {-.008, .62, .08, .098, .063, 0}, {-.02, .566, .068, .075, .056, 0}, {-.027, .515, .0675, .0627, .05, 0}, {-.03, .4749, .0584, .0542, .044, 0}, {-.037, .4183, .0434, .0457, .037, 0}, {-.042, .3695, .0384, .0403, .033, 0}, {-.044, .3324, .0385, .041, .0375, 0}, {-.044, .3038, .038, .038, .038, 0}, {-.0464, .269, .0274, .0294, .027, 0}, {-.0474, .2211, .0244, .0263, .0212, 0}, {-.0462, .1667, .025, .0275, .0212, 0}, {-.0455, .137, .029, .0305, .0265, 0}, {-.043, .108, .033, .034, .033, 0}, {-.0375, .083, .0276, .0286, .029, 0}, {-.0315, .0613, .0271, .0281, .0325, 0}, {-.0275, .0513, .0256, .0274, .03, 0}, {-.023, .0421, .0162, .018, .021, 0}}},
		{joint: .80, lean: .03, split: .24, at: 0, heel: [3]float64{-.0735, .3786, .0172}, calf: [3]float64{-.03, .5043, .026}, cord: .0105, joints: [4][3]float64{{.02, .81, 0}, {.115, .612, 0}, {-.046, .356, 0}, {-.045, .112, 0}}, sections: []legSection{
			{.03, .9, .0684, .0792, .0396, -.06}, {.05, .78, .1515, .145, .082, -.014}, {.05, .69, .1402, .125, .078, 0}, {.045, .62, .1088, .1, .064, 0}, {.02, .5702, .0813, .064, .052, 0}, {.01, .503, .0606, .05, .045, 0}, {-.012, .4371, .06, .036, .038, 0}, {-.035, .3836, .06, .034, .035, 0}, {-.0448, .3436, .053, .04, .036, 0}, {-.0454, .3111, .0405, .0395, .0345, 0}, {-.0469, .2717, .0292, .0311, .027, 0}, {-.0483, .2243, .026, .0269, .0225, 0}, {-.046, .1708, .0264, .0278, .0222, 0}, {-.0455, .141, .0305, .032, .0275, 0}, {-.0425, .112, .035, .036, .0345, 0}, {-.037, .086, .029, .03, .0295, 0}, {-.031, .0636, .028, .029, .0325, 0}, {-.0275, .0532, .0257, .0274, .03, 0}, {-.023, .0437, .0162, .018, .021, 0}}},
	},
	"hare": {
		{joint: .66, lean: -.01, split: .215, at: .05, elbow: [3]float64{-.076, .452, .02}, joints: [4][3]float64{{.035, .62, 0}, {-.05, .452, 0}, {.01, .139, 0}, {.036, .044, 0}}, sections: []legSection{
			{-.01, .76, .0432, .0576, .0324, -.06}, {.02, .65, .078, .105, .058, -.014}, {0, .54, .068, .092, .053, 0}, {-.018, .45, .055, .067, .044, 0}, {-.008, .365, .0453, .0452, .037, 0}, {.002, .265, .038, .0372, .032, 0}, {.007, .185, .0342, .0342, .0305, 0}, {.012, .139, .0338, .0350, .031, 0}, {.02, .105, .0305, .033, .0315, 0}, {.036, .068, .025, .032, .033, 0}, {.044, .052, .021, .03, .034, 0}, {.048, .034, .012, .018, .02, 0}}},
		{joint: .62, lean: -.15, split: .16, at: .03, joints: [4][3]float64{{-.14, .64, 0}, {-.015, .535, 0}, {-.17, .072, 0}, {.122, .042, 0}}, sections: []legSection{
			{-.19, .74, .072, .0792, .0432, -.06}, {-.145, .62, .155, .15, .086, -.014}, {-.11, .5, .16, .16, .09, 0}, {-.12, .4, .13, .132, .074, 0}, {-.133, .3, .092, .092, .056, 0}, {-.142, .21, .07, .07, .046, 0}, {-.156, .14, .058, .058, .041, 0}, {-.164, .09, .052, .052, .039, 0}, {-.17, .06, .038, .04, .035, 0}}},
	},
}

// hareStanding is a hare's hind leg up on its toes.
var hareStanding = legShape{joint: .62, lean: -.1, split: .15, at: .03, heel: [3]float64{-.1485, .246, .0172}, calf: [3]float64{-.05, .375, .024}, cord: .0125, joints: [4][3]float64{{-.02, .64, 0}, {.18, .425, 0}, {-.115, .24, 0}, {.004, .044, 0}}, sections: []legSection{
	{-.1, .76, .072, .0792, .0432, -.06}, {-.05, .65, .165, .15, .086, -.014}, {.03, .54, .15, .15, .086, 0}, {.08, .46, .105, .125, .07, 0}, {.075, .405, .075, .085, .055, 0}, {.02, .345, .062, .064, .045, 0}, {-.045, .297, .056, .056, .041, 0}, {-.095, .262, .0485, .05, .037, 0}, {-.118, .225, .045, .046, .0345, 0}, {-.112, .18, .044, .046, .033, 0}, {-.085, .13, .043, .046, .033, 0}, {-.055, .09, .04, .045, .035, 0}, {-.03, .06, .033, .042, .036, 0}, {-.015, .038, .016, .024, .024, 0}}}

// A bird and a lizard have one leg for both ends.
func init() {
	bird := legShape{joint: .84, lean: .03, split: .13, at: .02, joints: [4][3]float64{{.055, .82, 0}, {.085, .58, 0}, {-.040, .29, 0}, {.030, .040, 0}}, sections: []legSection{
		{.04, .92, .085, .095, .062, 0}, {.065, .79, .12, .125, .088, 0}, {.065, .66, .112, .118, .082, 0}, {.045, .54, .094, .094, .068, 0}, {.012, .44, .085, .083, .061, 0}, {-.018, .37, .066, .065, .049, 0}, {-.036, .32, .043, .044, .036, 0}, {-.04, .285, .033, .038, .0315, 0}, {-.033, .24, .0285, .0315, .0275, 0}, {-.018, .17, .0265, .0285, .0255, 0}, {0, .1, .0275, .03, .0265, 0}, {.012, .065, .028, .032, .029, 0}, {.02, .047, .022, .026, .027, 0}}}
	legShapes["bird"] = [2]legShape{bird, bird}
	lizard := func(knee float64) legShape {
		return legShape{joint: 1, lean: 0, split: .19, at: 0, joints: [4][3]float64{{0, .97, 0}, {knee, .615, .205}, {.12 * knee, .128, .02}, {.02, .05, 0}}, sections: []legSection{
			{0, 1.06, .086, .086, .082, -.02}, {.28 * knee, .93, .106, .106, .098, .065}, {.70 * knee, .78, .104, .104, .096, .150}, {.94 * knee, .665, .092, .092, .086, .200}, {knee, .60, .082, .082, .078, .212}, {.96 * knee, .535, .083, .083, .079, .205}, {.80 * knee, .42, .087, .087, .081, .165}, {.50 * knee, .29, .073, .073, .068, .100}, {.22 * knee, .18, .058, .058, .056, .042}, {.10 * knee, .125, .050, .050, .052, .016}, {.05 * knee, .088, .043, .044, .050, .006}, {.003, .060, .034, .038, .046, 0}, {.010, .040, .022, .028, .034, 0}}}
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

// line is how far to the front the leg's centre line runs at the height y.
func (m *legMaker) line(y float64) float64 {
	for i, b := range m.sections[1:] {
		if a := m.sections[i]; b.y <= y {
			return mixSections(a, b, min(max((a.y-y)/(a.y-b.y), 0), 1)).f
		}
	}
	return m.sections[len(m.sections)-1].f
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

// BirdJoint comes before the name of a joint of a bird's leg, which are the bird template's landmarks.
const BirdJoint = "bird."

// LegJoint is a joint of a leg and where it is, named as kiln rig names a quadruped's landmarks, without the side.
type LegJoint struct {
	Name string
	Pos  [3]float64
}

// LegJoints are the joints of a leg of a style, standing as p does, from the body down to the tips of the toes.
func LegJoints(style string, hind bool, o *LegSpec, p LegPose) []LegJoint {
	m, names := newLegMaker(style, hind, o, p), [5]string{"shoulder", "elbow", "wrist", "frontPaw", "frontToe"}
	if style == "bird" {
		names = [5]string{BirdJoint + "hip", BirdJoint + "knee", BirdJoint + "hock", BirdJoint + "ball", BirdJoint + "toe"}
	} else if hind {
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

// LegRun is how a leg of a style, standing as p does, runs from its elbow or knee over the wrist or hock and the ball of the foot to the tips of its toes, the animal's height at the withers, and the point on that line where the foot's own surface takes over from the leg's.
func LegRun(style string, hind bool, o *LegSpec, p LegPose) (line [4][3]float64, size float64, seam [3]float64) {
	m := newLegMaker(style, hind, o, p)
	for i, j := range LegJoints(style, hind, o, p)[1:] {
		line[i] = j.Pos
	}
	y := m.split - lap/2
	return line, m.size, m.place(m.line(y), y, 0)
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
		if style == "hare" && o != nil && o.Stand {
			m.legShape = hareStanding
		}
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
		// The point of the elbow, and the muscle along the front of the forearm.
		along := func(f, y, x, r float64) [5]float64 {
			return [5]float64{m.line(e[1]-y) + f, e[1] - y, x, r * e[2] * b, 0}
		}
		m.put(LegSkin, .03, side, along(-.006, .06, 0, 1.3), [5]float64{e[0], e[1], 0, e[2] * b, 0})
		m.put(LegSkin, .03, side, along(.026, .03, .012, .9), along(.022, .10, .014, 1.1), along(.012, .19, .008, .5))
	}
	if h, c := m.heel, m.calf; h[2] > 0 {
		// The heel bone, the cord that pulls it and the skin between the cord and the shin, which lies in a hollow.
		m.put(LegSkin, .012, side, [5]float64{h[0] + .026, h[1] - .05, 0, 1.05 * h[2] * b, 0}, [5]float64{h[0] + .004, h[1] - .024, 0, 1.1 * h[2] * b, 0}, [5]float64{h[0], h[1], 0, .95 * h[2] * b, 0})
		var cord [][5]float64
		for _, s := range smoothSections([]legSection{{f: h[0], y: h[1], half: .85 * h[2]}, {f: h[0] + .014, y: h[1] + .038, half: 1.2 * m.cord}, {f: (h[0]+c[0])/2 + .009, y: (h[1]+c[1])/2 + .014, half: 1.1 * m.cord}, {f: c[0] + .012, y: c[1], half: .9 * c[2]}, {f: c[0] + .030, y: c[1] + .05, half: .6 * c[2]}}) {
			cord = append(cord, [5]float64{s.f, s.y, 0, s.half * b, 0})
		}
		m.put(LegSkin, .018, side, cord...)
		m.put(LegSkin, .012, side, [5]float64{h[0] + .024, h[1], 0, 1.3 * m.cord, .014}, [5]float64{h[0] + .050, h[1] + .05, 0, 1.45 * m.cord, .018}, [5]float64{h[0] + .092, h[1] + .095, 0, 1.45 * m.cord, .016})
	}
	m.limb(LegFoot, m.split+dip, 0)
	switch style {
	case "paw":
		m.paw(hind)
	case "cat":
		if hind {
			m.toes(-.056, .98, 1.14, 0)
		} else {
			m.toes(-.057, .95, 1.18, 0)
		}
	case "hare":
		if hind && o != nil && o.Stand {
			m.sole(4, -.085, .135, .039, .040, .012, .0036, false)
		} else if hind {
			m.sole(4, -.215, .265, .050, .043, .013, .0036, false)
		} else {
			m.toes(-.046, 1.10, .84, .0038)
		}
	case "bear":
		if hind {
			m.sole(5, -.092, .150, .060, .080, .032, .0064, true)
		} else {
			m.sole(5, -.022, .165, .062, .086, .046, .0070, true)
		}
	case "cloven":
		m.cloven()
	case "hoof":
		// The wall slopes on from the pastern and widens to the ground, on which it stands flat.
		m.oval(LegHoof, side, [5]float64{m.at - .024, .0485, 0, .0358, .0028}, [5]float64{m.at - .005, .010, 0, .0435, .0065}, [5]float64{m.at - .002, -.003, 0, .0455, .0060})
	case "bird":
		m.talons([]float64{-.48, 0, .48}, []float64{.170, .215, .160}, .0215, .038, .11)
	case "lizard":
		// The hand is flat and wider than the wrist, which slopes down to it, and the toes spread from its edge.
		m.put(LegFoot, .024, [3]float64{0, 1, 0}, tubeCurve([5]float64{-.030, .029, 0, .0240, .020}, [5]float64{.018, .033, 0, .0290, .034}, [5]float64{.070, .026, 0, .0215, .040})...)
		m.talons([]float64{-.95, -.48, -.08, .30, .80}, []float64{.17, .25, .30, .27, .17}, .0215, .040, 0)
	}
	return m.parts
}

// paw adds a dog's foot: a cat's, drawn out long and narrow, with blunt claws that show, and the small fifth toe on the inside of a foreleg.
func (m *legMaker) paw(hind bool) {
	m.toes(-.046, 1.10, .96, .0052)
	if side := m.p.Aside; !hind {
		const thumb = .122
		o := m.line(thumb) - .009
		m.put(LegFoot, .006, side, [5]float64{o, thumb, -.017, .0100, 0}, [5]float64{o + .006, thumb - .023, -.0300, .0088, 0})
		m.put(LegClaw, 0, side, [5]float64{o + .010, thumb - .028, -.0340, .0046, 0}, [5]float64{o + .017, thumb - .037, -.0360, .0034, 0}, [5]float64{o + .018, thumb - .046, -.0355, .0008, 0})
		// The stopper pad behind the wrist.
		m.put(LegPad, 0, side, [5]float64{m.line(.146) - .033, .146, .004, .0085, 0}, [5]float64{m.line(.134) - .033, .134, .004, .0080, 0})
	}
}

// toes adds the front of a paw, back from the middle of the foot: four round toes close together, the outer two a little back, long times a cat's length and size times its width and height, with claws of a radius that come out of their tips, or none where they are drawn in.
func (m *legMaker) toes(back, long, size, claw float64) {
	o, side, flat := m.at+back, m.p.Aside, [3]float64{0, 1, 0}
	pt := func(f, y, x, r, wide float64) [5]float64 {
		return [5]float64{o + long*size*f, size * y, size * x, size * r, size * wide}
	}
	// The back of the paw slopes from the ankle to the knuckles without a step, and from under it the toes come.
	m.put(LegFoot, .022, flat, tubeCurve(pt(.018, .0215, 0, .0180, .0120), pt(.034, .0360, 0, .0315, .0060), pt(.054, .0320, 0, .0275, .0165), pt(.074, .0250, 0, .0190, .0240))...)
	for _, d := range [4]struct{ x, back, r float64 }{{-.0385, .024, .0184}, {-.0133, 0, .0197}, {.0133, 0, .0197}, {.0385, .024, .0184}} {
		at := func(f, y, x, r, tall float64) [5]float64 { return pt(f-d.back, y, x*d.x, r*d.r, tall) }
		m.put(LegFoot, .0045, side, tubeCurve(at(.048, .0275, .55, .66, .002), at(.070, .0285, 1, 1.02, .0040), at(.090, .0225, 1.03, 1.05, .0010), at(.102, .0190, 1.03, .95, 0))...)
		// The pads are soft cushions sunk into the toes, of which little shows from above.
		m.put(LegPad, 0, side, at(.070, .0078, 1.03, .50, 0), at(.097, .0076, 1.03, .48, 0))
		if claw > 0 {
			horn := func(f, y, k float64) [5]float64 {
				return [5]float64{o + long*size*(.102-d.back) + f, size * y, size * 1.03 * d.x, k * claw, 0}
			}
			m.put(LegClaw, 0, side, horn(.002, .0215, 1), horn(.019, .0228, .90), horn(.027, .0180, .62), horn(.032, .0100, .20))
		}
	}
	for _, x := range []float64{-1, 1} {
		m.put(LegPad, 0, side, pt(.022, .0084, x*.0150, .0105, 0), pt(.036, .0080, x*.0095, .0105, 0))
	}
	m.put(LegPad, 0, side, pt(.032, .0084, 0, .0112, 0), pt(.046, .0078, 0, .0102, 0))
}

// sole adds a foot that stands on all of itself, from back to front, high at the ankle and half as wide as wide, with n toes that end in claws of a length and a radius. A hare's has fur where others have pads.
func (m *legMaker) sole(n int, back, front, high, wide, claw, clawR float64, pads bool) {
	long, flat := front-back, [3]float64{0, 1, 0}
	low := 0.0
	if !pads {
		// Without pads under it the foot itself stands on the ground.
		low = .004
	}
	at := func(f, y, r, half float64) [5]float64 { return [5]float64{f, y - low, 0, r, math.Max(half-r, 0)} }
	m.put(LegFoot, .05, flat, tubeCurve(at(back+.030, .031, .0275, .56*wide), at(back+.055, .036, .0325, .76*wide), at(back+.42*long, .6*high+.005, .6*high, .84*wide), at(back+.66*long, .038, .033, .92*wide), at(front-.066, .029, .0245, .90*wide))...)
	side := m.p.Aside
	for i := range n {
		u := 2*float64(i)/float64(n-1) - 1
		x := .84 * wide * u
		tip := front - .030*u*u - .012
		if u < 0 {
			tip -= .006
		}
		r := math.Min(.0240, 1.08*wide/float64(n))
		if u*u == 1 {
			r *= .9
		}
		m.put(LegFoot, .007, side, tubeCurve([5]float64{tip - .083, .038 - low, .88 * x, .90 * r, 0}, [5]float64{tip - .042, .0345 - low, 1.02 * x, 1.06 * r, .002}, [5]float64{tip - .014, .0265 - low, 1.07 * x, 1.06 * r, 0}, [5]float64{tip, .0215 - low, 1.07 * x, .92 * r, 0})...)
		l := claw * (1 - .12*math.Abs(u))
		m.put(LegClaw, 0, side, [5]float64{tip + .006, .0320 - low, 1.07 * x, clawR, 0}, [5]float64{tip + .38*l, .0370 - low, 1.07 * x, .95 * clawR, 0}, [5]float64{tip + .72*l, .0300 - low, 1.07 * x, .62 * clawR, 0}, [5]float64{tip + l, .009, 1.07 * x, .15 * clawR, 0})
		if !pads {
			continue
		}
		m.put(LegPad, 0, side, [5]float64{tip - .024, .0080, 1.07 * x, .50 * r, 0}, [5]float64{tip - .004, .0078, 1.07 * x, .48 * r, 0})
	}
	if !pads {
		return
	}
	m.put(LegPad, 0, flat, [5]float64{front - .092, .0086, 0, .0110, .76*wide - .0110}, [5]float64{front - .070, .0084, 0, .0108, .78*wide - .0108})
	if long > .25 {
		m.put(LegPad, 0, flat, [5]float64{back - .006, .0088, 0, .0112, .20 * wide}, [5]float64{back + .022, .0088, 0, .0112, .38 * wide}, [5]float64{back + .5*long, .0084, 0, .0104, .44 * wide})
	}
}

// cloven adds the two halves of a hoof, each a wedge that is high at the heel and low at the toe, and the two small ones behind.
func (m *legMaker) cloven() {
	o, side := m.at, m.p.Aside
	// Skin fills the cleft down to the horn.
	m.put(LegFoot, .012, side, [5]float64{o - .004, .078, 0, .0190, 0}, [5]float64{o + .006, .055, 0, .0150, 0})
	for _, s := range []float64{-1, 1} {
		m.put(LegFoot, .010, side, [5]float64{o - .030, .090, s * .010, .0230, .010}, [5]float64{o - .019, .066, s * .0150, .0210, .014}, [5]float64{o - .010, .052, s * .0170, .0155, .0150}, [5]float64{o - .006, .040, s * .0175, .0120, .0150})
		m.oval(LegHoof, side, [5]float64{o - .0075, .0475, s * .0175, .0180, .0200}, [5]float64{o + .006, -.006, s * .0205, .0200, .0270})
		m.put(LegFoot, .007, side, [5]float64{o - .050, .098, s * .013, .0180, 0}, [5]float64{o - .060, .090, s * .0185, .0130, 0})
		m.put(LegHoof, 0, side, [5]float64{o - .0605, .088, s * .0190, .0115, 0}, [5]float64{o - .066, .073, s * .0205, .0078, 0})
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
		points := [][5]float64{{o, .058, 0, .9 * r, 0}, at(.14, .038, 1.1)}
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
