package sceneanimal

// A kind is an animal in its standing pose, in shares of its height at the withers: x is half the animal's width out from its middle, y up from the ground and z forward from a point under the middle of the trunk. A new animal is a new table.
type kind struct {
	name string
	// height is the height at the withers in metres of one that gives none.
	height float64
	// trunk runs from under the tail to the breast by the lines of the back and of the belly, and neck and tail by their centre lines.
	trunk []section
	neck  []limb
	tail  []limb
	// haunch is the thigh's flesh down the outside of the hind leg, and lumps are what fills the breast and the seat.
	haunch []muscle
	lumps  []lump
	legs   []leg
	// The blends of the parts into what stands before them.
	trunkK, neckK, tailK, haunchK float64
	// joints are where the bones of the trunk meet, by kiln rig's names.
	joints map[string][2]float64
	coat   coat
}

type (
	// section is the trunk at z: the heights of the back and of the belly, and half its width.
	section struct{ z, back, belly, half float64 }
	// limb is a neck or a tail at z and y: half its depth, and half its width, 0 for a round one.
	limb struct{ z, y, deep, half float64 }
	// muscle is a round section of a limb of the animal's left side.
	muscle struct{ x, y, z, r float64 }
	lump   struct {
		name        string
		y, z        float64
		radii       [3]float64
		pitch, seam float64
	}
	// leg is a pair of legs: where it leaves the body and where it stands.
	leg struct {
		name, style string
		hind        bool
		a, b        [3]float64
		seam        float64
	}
	// coat is the colour and the fur of an animal whose file says nothing of them, its length as a share of the height.
	coat struct {
		color         string
		length, clump float64
	}
)

// kinds are measured from photographs of animals standing side on.
var kinds = []kind{{
	name:   "cat",
	height: .25,
	trunk: []section{
		{-.515, .785, .700, .043}, {-.475, .833, .668, .080}, {-.405, .890, .645, .106}, {-.31, .942, .632, .117}, {-.19, .992, .604, .123},
		{-.05, 1.010, .566, .132}, {.08, 1, .533, .140}, {.19, .982, .516, .142}, {.27, .955, .530, .130}, {.33, .905, .575, .100},
	},
	trunkK: .02,
	neck:   []limb{{.15, .785, .140, .105}, {.28, .835, .160, .116}, {.385, .895, .158, .112}, {.475, .965, .147, .104}, {.545, 1.035, .138, .099}},
	neckK:  .10,
	tail: []limb{
		{-.38, .800, .058, 0}, {-.49, .762, .050, 0}, {-.60, .680, .039, 0}, {-.68, .565, .033, 0}, {-.745, .450, .030, 0}, {-.825, .350, .028, 0},
		{-.925, .285, .026, 0}, {-1.03, .265, .024, 0}, {-1.13, .290, .020, 0}, {-1.205, .335, .016, 0}, {-1.225, .352, .007, 0},
	},
	tailK:   .09,
	haunch:  []muscle{{.045, .765, -.435, .052}, {.060, .71, -.448, .084}, {.074, .62, -.442, .082}, {.080, .54, -.425, .060}, {.083, .44, -.418, .036}, {.083, .37, -.440, .020}},
	haunchK: .06,
	lumps: []lump{
		{name: "breast", y: .700, z: .315, radii: [3]float64{.100, .170, .085}, pitch: -.5, seam: .10},
		{name: "seat", y: .665, z: -.43, radii: [3]float64{.050, .110, .055}, seam: .07},
	},
	legs: []leg{
		{name: "fore", style: "cat", a: [3]float64{.072, .72, .350}, b: [3]float64{.072, 0, .375}, seam: .055},
		{name: "hind", style: "cat", hind: true, a: [3]float64{.067, .79, -.397}, b: [3]float64{.067, 0, -.440}, seam: .065},
	},
	joints: map[string][2]float64{
		"pelvis": {.845, -.36}, "spine": {.90, -.13}, "chest": {.86, .17}, "neck": {.87, .33}, "head": {1.025, .640},
		"tailBase": {.762, -.49}, "tail1": {.565, -.68}, "tail2": {.285, -.925}, "tailTip": {.352, -1.225},
	},
	coat: coat{color: "#a58a68", length: .03, clump: .3},
}}
