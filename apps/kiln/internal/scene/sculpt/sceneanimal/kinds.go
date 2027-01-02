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
	// muscles are the flat planes of flesh and bone that show on each side of the trunk, spine is the ridge along its back, and lumps are what fills the breast.
	muscles []muscle
	spine   []limb
	lumps   []lump
	legs    []leg
	// The blends of the parts into what stands before them.
	trunkK, neckK, tailK, spineK float64
	// joints are where the bones of the trunk meet, by kiln rig's names.
	joints map[string][2]float64
	coat   coat
}

type (
	// section is the trunk at z: the heights of the back and of the belly, and half its width.
	section struct{ z, back, belly, half float64 }
	// limb is a neck or a tail at z and y: half its depth, and half its width, 0 for a round one.
	limb struct{ z, y, deep, half float64 }
	// muscle is one plane of the animal's left side, its rows running down it: where each stands, half its length from front to back and half its thickness.
	muscle struct {
		name string
		rows [][5]float64
		seam float64
	}
	lump struct {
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

// kinds are fitted to landmarks on photographs of standing animals, each through the camera it was taken with. They are measured on the fur, which is the surface of an animal without a coat.
var kinds = []kind{{
	name:   "cat",
	height: .25,
	trunk: []section{
		{-.628, .7892, .665, .0466}, {-.593, .8497, .605, .0746}, {-.528, .922, .54, .111}, {-.45, .9695, .4903, .1331}, {-.33, .9897, .4511, .136},
		{-.19, .9852, .4464, .162}, {-.06, .9849, .4549, .181}, {.06, .9895, .4701, .1661}, {.19, .9872, .4682, .139}, {.3, .9643, .462, .1276},
		{.38, .9128, .49, .1194}, {.45, .866, .545, .106}, {.49, .8207, .61, .094},
	},
	trunkK: .03,
	neck: []limb{
		{.18, .72, .17, .11}, {.27, .77, .18, .118}, {.355, .835, .182, .12}, {.425, .9, .163, .116}, {.465, .95, .138, .108},
	},
	neckK: .1,
	tail: []limb{
		{-.513, .783, .066, 0}, {-.613, .758, .06, 0}, {-.718, .668, .05, 0}, {-.793, .553, .045, 0}, {-.858, .438, .041, 0}, {-.938, .35, .039, 0},
		{-1.038, .285, .037, 0}, {-1.143, .265, .034, 0}, {-1.243, .285, .03, 0}, {-1.318, .33, .025, 0}, {-1.338, .347, .014, 0},
	},
	tailK: .08,
	muscles: []muscle{
		{name: "shoulder", seam: .065, rows: [][5]float64{
			{.045, .9, .205, .04, .022}, {.101, .845, .235, .084, .038}, {.134, .745, .3, .118, .046}, {.139, .655, .325, .112, .048},
			{.13, .575, .3, .092, .046}, {.113, .5, .262, .078, .044}, {.105, .425, .275, .045, .034},
		}},
		{name: "haunch", seam: .07, rows: [][5]float64{
			{.075, .85, -.455, .085, .045}, {.108, .745, -.47, .138, .058}, {.124, .64, -.465, .158, .06}, {.126, .54, -.43, .142, .056},
			{.119, .46, -.41, .088, .044}, {.115, .395, -.42, .046, .034},
		}},
		{name: "hip", seam: .09, rows: [][5]float64{
			{.055, .905, -.34, .026, .02}, {.075, .88, -.4, .03, .022}, {.082, .83, -.46, .026, .02},
		}},
	},
	spine: []limb{
		{.2, .925, .02, .014}, {.08, .95, .03, .022}, {-.1, .948, .032, .024}, {-.28, .952, .032, .024}, {-.4, .94, .03, .022}, {-.5, .88, .02, .014},
	},
	spineK: .06,
	lumps: []lump{
		{name: "breast", y: .7145, z: .4134, radii: [3]float64{.108, .165, .2}, pitch: .1, seam: .12},
	},
	legs: []leg{
		{name: "fore", style: "cat", a: [3]float64{.1, .67, .35}, b: [3]float64{.1, 0, .35}, seam: .06},
		{name: "hind", style: "cat", hind: true, a: [3]float64{.115, .79, -.49}, b: [3]float64{.115, 0, -.37}, seam: .06},
	},
	joints: map[string][2]float64{
		"pelvis": {.86, -.42}, "spine": {.88, -.10}, "chest": {.80, .22}, "neck": {.835, .33}, "head": {.93, .55},
		"tailBase": {.783, -.513}, "tail1": {.553, -.793}, "tail2": {.285, -1.038}, "tailTip": {.347, -1.338},
	},
	coat: coat{color: "#a58a68", length: .03, clump: .3},
}}
