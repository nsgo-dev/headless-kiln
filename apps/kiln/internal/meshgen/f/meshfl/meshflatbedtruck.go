package meshfl

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshflatbedtruckCommand = &clikit.Command{
	Name:    "meshflatbedtruck",
	Summary: "Generate a procedural commercial utility, heavy highway semi, or rural farm flatbed truck GLB",
	Define:  mflbtDefine,
}

const (
	mflbtStyleUtility = "utility"
	mflbtStyleSemi    = "semi"
	mflbtStyleFarm    = "farm"

	mflbtDefaultStyle = mflbtStyleUtility
	mflbtDefaultSeed  = int64(1)

	mflbtMinWidth  = 1.2
	mflbtMaxWidth  = 6.0
	mflbtMinDepth  = 3.0
	mflbtMaxDepth  = 22.0
	mflbtMinHeight = 1.5
	mflbtMaxHeight = 6.0
	mflbtNormalEps = 1e-12
)

type mflbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Loaded bool
	Lit    bool
	Seed   int64
}

type mflbtReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Loaded      bool           `json:"loaded"`
	Lit         bool           `json:"lit"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mflbtResult struct {
	clikit.Result
	mflbtReport
}

func mflbtDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mflbtStyleSemi:
		return 2.60, 14.80, 3.65
	case mflbtStyleFarm:
		return 2.25, 6.20, 2.55
	default: // utility
		return 2.35, 6.80, 2.65
	}
}

func mflbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		loaded  bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mflbtDefaultStyle, "flatbed truck `style`: utility, semi, or farm")
	fs.Float64Var(&width, "width", 0, "overall truck `width` in metres (0 uses style default; range [1.2, 6.0])")
	fs.Float64Var(&depth, "depth", 0, "overall truck `depth` (length) in metres (0 uses style default; range [3.0, 22.0])")
	fs.Float64Var(&height, "height", 0, "overall truck `height` in metres (0 uses style default; range [1.5, 6.0])")
	fs.BoolVar(&loaded, "loaded", true, "populate the flatbed deck with strapped cargo (pallets/crates, lumber/I-beams, or hay bales)")
	fs.BoolVar(&lit, "lit", true, "include emissive glowing headlights, taillights, and amber roof/side clearance markers")
	fs.Int64Var(&seed, "seed", mflbtDefaultSeed, "deterministic PRNG `seed` for cargo stack and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flatbedtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flatbedtruck needs -o <output.glb>")
		}

		opts := mflbtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Loaded: loaded,
			Lit:    lit,
			Seed:   seed,
		}
		norm, err := mflbtNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mflbtWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mflbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshflatbedtruck"},
			mflbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, loaded=%v, lit=%v, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Loaded, rep.Lit, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflbtNormalizeOptions(opts mflbtOptions) (mflbtOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mflbtDefaultStyle
	}
	switch style {
	case mflbtStyleUtility, mflbtStyleSemi, mflbtStyleFarm:
	default:
		return mflbtOptions{}, fmt.Errorf("-style must be utility, semi, or farm, got %q", opts.Style)
	}

	defW, defD, defH := mflbtDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height

	if math.IsNaN(w) || math.IsInf(w, 0) {
		return mflbtOptions{}, fmt.Errorf("-width must be finite, got %v", opts.Width)
	}
	if w == 0 {
		w = defW
	} else if w < mflbtMinWidth || w > mflbtMaxWidth {
		return mflbtOptions{}, fmt.Errorf("-width must be in [%g, %g], got %v", mflbtMinWidth, mflbtMaxWidth, opts.Width)
	}

	if math.IsNaN(d) || math.IsInf(d, 0) {
		return mflbtOptions{}, fmt.Errorf("-depth must be finite, got %v", opts.Depth)
	}
	if d == 0 {
		d = defD
	} else if d < mflbtMinDepth || d > mflbtMaxDepth {
		return mflbtOptions{}, fmt.Errorf("-depth must be in [%g, %g], got %v", mflbtMinDepth, mflbtMaxDepth, opts.Depth)
	}

	if math.IsNaN(h) || math.IsInf(h, 0) {
		return mflbtOptions{}, fmt.Errorf("-height must be finite, got %v", opts.Height)
	}
	if h == 0 {
		h = defH
	} else if h < mflbtMinHeight || h > mflbtMaxHeight {
		return mflbtOptions{}, fmt.Errorf("-height must be in [%g, %g], got %v", mflbtMinHeight, mflbtMaxHeight, opts.Height)
	}

	return mflbtOptions{
		Style:  style,
		Width:  w,
		Depth:  d,
		Height: h,
		Loaded: opts.Loaded,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}, nil
}

// mflbtMesh accumulates indexed triangle geometry for a single PBR material slot.
type mflbtMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mflbtBuilderSet struct {
	paintBlue   mflbtMesh // glossy commercial fleet blue cab body
	paintRed    mflbtMesh // deep highway crimson semi tractor cab & sleeper
	paintFarm   mflbtMesh // weathered rural green-teal farm truck cab & fenders
	oakWood     mflbtMesh // weathered oak flatbed deck planks, stake slats, pallets
	lumberPine  mflbtMesh // fresh sawn pine lumber bundles and wooden crates
	hayGold     mflbtMesh // golden rectangular farm hay bales
	darkSteel   mflbtMesh // chassis frame rails, headache rack, rub rails, toolboxes, I-beams, axles
	chrome      mflbtMesh // grille, bumper, exhaust stacks, fuel tanks, mirror arms, wheel rims
	rubber      mflbtMesh // matte black rubber tires, mudflaps, bumper pads
	glass       mflbtMesh // tinted cab windshield, door windows, rear cab window
	strapYellow mflbtMesh // high-visibility yellow nylon ratchet tie-down straps
	headlight   mflbtMesh // emissive warm-white headlights (when -lit=true)
	taillight   mflbtMesh // emissive red brake/tail lamps (when -lit=true)
	markerAmber mflbtMesh // emissive amber roof/side clearance markers (when -lit=true)
	lensOff     mflbtMesh // unlit lamp lenses when -lit=false
}

func (bs *mflbtBuilderSet) all() []*mflbtMesh {
	return []*mflbtMesh{
		&bs.paintBlue,
		&bs.paintRed,
		&bs.paintFarm,
		&bs.oakWood,
		&bs.lumberPine,
		&bs.hayGold,
		&bs.darkSteel,
		&bs.chrome,
		&bs.rubber,
		&bs.glass,
		&bs.strapYellow,
		&bs.headlight,
		&bs.taillight,
		&bs.markerAmber,
		&bs.lensOff,
	}
}

type mflbtMatSpec struct {
	name      string
	builder   *mflbtMesh
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func mflbtSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mflbtRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mflbtSRGBToLinear(r),
		Y: mflbtSRGBToLinear(g),
		Z: mflbtSRGBToLinear(b),
		W: 1,
	}
}

func mflbtVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mflbtVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mflbtVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mflbtVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mflbtVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mflbtVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mflbtVecNorm(a [3]float64) [3]float64 {
	l := mflbtVecLen(a)
	if l < mflbtNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mflbtOrthonormalBasis(dir [3]float64) (u, v, w [3]float64) {
	w = mflbtVecNorm(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mflbtVecNorm(mflbtVecCross(ref, w))
	v = mflbtVecNorm(mflbtVecCross(w, u))
	return u, v, w
}

func (m *mflbtMesh) addVert(p, n [3]float64, uv [2]float64) uint32 {
	n = mflbtVecNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return id
}

func (m *mflbtMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mflbtMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

// addOrientedBox adds a 6-faced box centered at c with unit axes rx, ry, rz and half-extents hx, hy, hz.
func (m *mflbtMesh) addOrientedBox(c, rx, ry, rz [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	rx = mflbtVecNorm(rx)
	ry = mflbtVecNorm(ry)
	rz = mflbtVecNorm(rz)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + rx[0]*sx*hx + ry[0]*sy*hy + rz[0]*sz*hz,
			c[1] + rx[1]*sx*hx + ry[1]*sy*hy + rz[1]*sz*hz,
			c[2] + rx[2]*sx*hx + ry[2]*sy*hy + rz[2]*sz*hz,
		}
	}

	faces := []struct {
		n    [3]float64
		p    [4][3]float64
		uLen float64
		vLen float64
	}{
		// +Z
		{rz, [4][3]float64{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}, 2 * hx, 2 * hy},
		// -Z
		{mflbtVecScale(rz, -1), [4][3]float64{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)}, 2 * hx, 2 * hy},
		// +X
		{rx, [4][3]float64{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)}, 2 * hz, 2 * hy},
		// -X
		{mflbtVecScale(rx, -1), [4][3]float64{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)}, 2 * hz, 2 * hy},
		// +Y
		{ry, [4][3]float64{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)}, 2 * hx, 2 * hz},
		// -Y
		{mflbtVecScale(ry, -1), [4][3]float64{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)}, 2 * hx, 2 * hz},
	}

	for _, f := range faces {
		v0 := m.addVert(f.p[0], f.n, [2]float64{0, 0})
		v1 := m.addVert(f.p[1], f.n, [2]float64{f.uLen, 0})
		v2 := m.addVert(f.p[2], f.n, [2]float64{f.uLen, f.vLen})
		v3 := m.addVert(f.p[3], f.n, [2]float64{0, f.vLen})
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *mflbtMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

// addCylinder builds a cylinder or frustum from p0 (radius r0) to p1 (radius r1).
func (m *mflbtMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mflbtVecSub(p1, p0)
	length := mflbtVecLen(axis)
	if length < mflbtNormalEps || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, w := mflbtOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mflbtVecAdd(mflbtVecScale(u, ca), mflbtVecScale(v, sa))
		n := mflbtVecNorm(mflbtVecAdd(radial, mflbtVecScale(w, slope)))

		pos0 := mflbtVecAdd(p0, mflbtVecScale(radial, r0))
		pos1 := mflbtVecAdd(p1, mflbtVecScale(radial, r1))
		ring0[i] = m.addVert(pos0, n, [2]float64{t, 0})
		ring1[i] = m.addVert(pos1, n, [2]float64{t, length})
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mflbtVecScale(w, -1)
		ctr := m.addVert(p0, n0, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflbtVecAdd(mflbtVecScale(u, ca), mflbtVecScale(v, sa))
			pos := mflbtVecAdd(p0, mflbtVecScale(radial, r0))
			cRing[i] = m.addVert(pos, n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i+1], cRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := w
		ctr := m.addVert(p1, n1, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mflbtVecAdd(mflbtVecScale(u, ca), mflbtVecScale(v, sa))
			pos := mflbtVecAdd(p1, mflbtVecScale(radial, r1))
			cRing[i] = m.addVert(pos, n1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i], cRing[i+1])
		}
	}
}

// mflbtAddWheel builds a truck tire and rim assembly centered at (cx, radius, cz) with axle along X.
func mflbtAddWheel(bs *mflbtBuilderSet, cx, cz, radius, width float64, dual bool, rimMat *mflbtMesh) {
	cy := radius
	addSingleTire := func(xCenter, tireW float64, showHub bool) {
		hw := tireW * 0.5
		// Main rubber tire tread & sidewall cylinder
		bs.rubber.addCylinder(
			[3]float64{xCenter - hw, cy, cz},
			[3]float64{xCenter + hw, cy, cz},
			radius, radius, 20, true, true,
		)
		// Slightly proud tread ribs around circumference for visual detail
		treadW := tireW * 0.72
		bs.rubber.addCylinder(
			[3]float64{xCenter - treadW*0.5, cy, cz},
			[3]float64{xCenter + treadW*0.5, cy, cz},
			radius*1.012, radius*1.012, 20, false, false,
		)

		// Steel/chrome wheel rim recessed slightly from tire sidewall
		rimR := radius * 0.56
		rimOut := hw + 0.008
		rimMat.addCylinder(
			[3]float64{xCenter - rimOut, cy, cz},
			[3]float64{xCenter + rimOut, cy, cz},
			rimR, rimR, 16, true, true,
		)

		if showHub {
			sideSign := 1.0
			if xCenter < 0 {
				sideSign = -1.0
			}
			hubX0 := xCenter + sideSign*(rimOut-0.01)
			hubX1 := xCenter + sideSign*(rimOut+0.045)
			bs.darkSteel.addCylinder(
				[3]float64{hubX0, cy, cz},
				[3]float64{hubX1, cy, cz},
				radius*0.24, radius*0.20, 12, true, true,
			)
			// 6 lug nuts around the hub
			lugR := radius * 0.36
			for i := 0; i < 6; i++ {
				ang := float64(i) * math.Pi / 3.0
				ly := cy + math.Sin(ang)*lugR
				lz := cz + math.Cos(ang)*lugR
				bs.chrome.addCylinder(
					[3]float64{xCenter + sideSign*(rimOut), ly, lz},
					[3]float64{xCenter + sideSign*(rimOut+0.025), ly, lz},
					0.018, 0.018, 6, true, true,
				)
			}
		}
	}

	if dual {
		sideSign := 1.0
		if cx < 0 {
			sideSign = -1.0
		}
		gap := 0.04
		innerX := cx - sideSign*(width*0.5+gap*0.5)
		outerX := cx + sideSign*(width*0.5+gap*0.5)
		addSingleTire(innerX, width, false)
		addSingleTire(outerX, width, true)
	} else {
		addSingleTire(cx, width, true)
	}
}

// mflbtAddAxle builds an axle shaft, differential housing (if drive), and left/right wheel assemblies.
func mflbtAddAxle(bs *mflbtBuilderSet, cz, trackHalfX, wheelR, tireW float64, dual, drive bool, rimMat *mflbtMesh) {
	// Axle beam
	bs.darkSteel.addCylinder(
		[3]float64{-trackHalfX, wheelR, cz},
		[3]float64{trackHalfX, wheelR, cz},
		0.075, 0.075, 10, true, true,
	)
	if drive {
		// Differential pumpkin
		bs.darkSteel.addBox(0, wheelR, cz, 0.34, 0.30, 0.32)
	}
	// Leaf spring packs on left and right
	for _, s := range []float64{-1, 1} {
		sx := s * (trackHalfX * 0.62)
		bs.darkSteel.addBox(sx, wheelR+0.12, cz, 0.08, 0.09, 0.92)
		mflbtAddWheel(bs, s*trackHalfX, cz, wheelR, tireW, dual, rimMat)
	}
}

// mflbtAddLamp places a lamp box on the emissive slot if lit, or on lensOff when unlit.
func mflbtAddLamp(bs *mflbtBuilderSet, emissiveSlot *mflbtMesh, lit bool, cx, cy, cz, sx, sy, sz float64) {
	if lit {
		emissiveSlot.addBox(cx, cy, cz, sx, sy, sz)
	} else {
		bs.lensOff.addBox(cx, cy, cz, sx, sy, sz)
	}
}

// mflbtAddFlatbedDeck builds the planked oak deck, steel rub-rails, stake pockets, crossmembers,
// under-bed toolboxes, rear ICC bumper, taillights, and side clearance markers.
func mflbtAddFlatbedDeck(
	bs *mflbtBuilderSet,
	deckW, zBack, zFront, deckBottomY, deckThick float64,
	lit bool,
	addToolboxes bool,
	rng *rand.Rand,
) (deckTopY float64) {
	deckLen := zFront - zBack
	zMid := 0.5 * (zBack + zFront)
	deckTopY = deckBottomY + deckThick

	// Transverse I-beam crossmembers underneath the oak planks
	nCross := max(4, int(math.Round(deckLen/0.65)))
	for i := 0; i <= nCross; i++ {
		t := float64(i) / float64(nCross)
		zc := zBack + 0.08 + t*(deckLen-0.16)
		bs.darkSteel.addBox(0, deckBottomY-0.055, zc, deckW-0.10, 0.11, 0.07)
	}

	// Individual weathered oak deck planks running longitudinally along Z
	nPlanks := 11
	usableW := deckW - 0.14
	plankPitch := usableW / float64(nPlanks)
	plankW := plankPitch - 0.012
	for i := 0; i < nPlanks; i++ {
		px := -usableW*0.5 + (float64(i)+0.5)*plankPitch
		// Subtle deterministic thickness micro-variation per plank
		hJitter := (rng.Float64() - 0.5) * 0.004
		bs.oakWood.addBox(px, deckBottomY+deckThick*0.5+hJitter*0.5, zMid, plankW, deckThick+hJitter, deckLen-0.12)
	}

	// Perimeter steel side rails & rub-rails
	railH := deckThick + 0.06
	railY := deckTopY - railH*0.5 + 0.01
	for _, s := range []float64{-1, 1} {
		// Main side channel
		bs.darkSteel.addBox(s*(deckW*0.5-0.035), railY, zMid, 0.07, railH, deckLen)
		// Outer rub-rail bar spaced slightly outward
		bs.darkSteel.addBox(s*(deckW*0.5+0.025), railY, zMid, 0.028, railH*0.65, deckLen-0.08)

		// Stake pockets spaced evenly along both sides
		nPockets := max(4, int(math.Round(deckLen/0.85)))
		for i := 0; i <= nPockets; i++ {
			t := float64(i) / float64(nPockets)
			zp := zBack + 0.22 + t*(deckLen-0.44)
			bs.darkSteel.addBox(s*(deckW*0.5-0.005), railY, zp, 0.055, railH*0.92, 0.09)
		}

		// Side amber clearance markers (front, mid, rear)
		markerZs := []float64{zFront - 0.25, zMid, zBack + 0.25}
		for _, mz := range markerZs {
			mflbtAddLamp(bs, &bs.markerAmber, lit, s*(deckW*0.5+0.044), railY, mz, 0.02, 0.045, 0.095)
		}
	}

	// Front & rear deck steel header channels
	bs.darkSteel.addBox(0, railY, zFront-0.035, deckW, railH, 0.07)
	bs.darkSteel.addBox(0, railY, zBack+0.035, deckW, railH, 0.07)

	// Rear ICC underride bumper & taillight bar
	bs.darkSteel.addBox(0, deckBottomY-0.28, zBack+0.08, deckW*0.86, 0.12, 0.10)
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*(deckW*0.34), deckBottomY-0.14, zBack+0.10, 0.08, 0.26, 0.08)
		// Taillight housings & dual brake/turn lenses
		bs.darkSteel.addBox(s*(deckW*0.36), railY-0.02, zBack-0.01, 0.34, 0.11, 0.04)
		mflbtAddLamp(bs, &bs.taillight, lit, s*(deckW*0.39), railY-0.02, zBack-0.032, 0.12, 0.075, 0.02)
		mflbtAddLamp(bs, &bs.taillight, lit, s*(deckW*0.31), railY-0.02, zBack-0.032, 0.09, 0.075, 0.02)
	}
	// Three center ICC red clearance lights at rear
	for _, ox := range []float64{-0.14, 0, 0.14} {
		mflbtAddLamp(bs, &bs.taillight, lit, ox, railY-0.01, zBack-0.025, 0.05, 0.04, 0.02)
	}

	// Under-bed lockable steel toolboxes
	if addToolboxes && deckLen >= 3.2 {
		boxLen := math.Min(1.15, deckLen*0.26)
		boxZ := zFront - 0.85
		for _, s := range []float64{-1, 1} {
			bx := s * (deckW*0.5 - 0.26)
			by := deckBottomY - 0.24
			bs.darkSteel.addBox(bx, by, boxZ, 0.44, 0.38, boxLen)
			// Chrome T-handle latch on outer door face
			bs.chrome.addBox(s*(deckW*0.5-0.035), by+0.02, boxZ, 0.025, 0.08, 0.12)
		}
	}

	return deckTopY
}

// mflbtAddHeadacheRack builds a structural steel cab-protector headache rack at the front of the flatbed.
func mflbtAddHeadacheRack(bs *mflbtBuilderSet, deckW, zRack, deckTopY, rackH float64, lit bool) {
	halfW := deckW * 0.47
	topY := deckTopY + rackH

	// Left and right heavy vertical posts
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*halfW, deckTopY+rackH*0.5, zRack, 0.08, rackH, 0.08)
		// Angled gusset brace down to deck
		bs.darkSteel.addOrientedBox(
			[3]float64{s * halfW, deckTopY + 0.22, zRack - 0.16},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.78, 0.62},
			[3]float64{0, -0.62, 0.78},
			0.03, 0.28, 0.035,
		)
	}
	// Top and mid horizontal crossbars
	bs.darkSteel.addBox(0, topY-0.04, zRack, deckW*0.98, 0.08, 0.08)
	bs.darkSteel.addBox(0, deckTopY+rackH*0.42, zRack, deckW*0.94, 0.07, 0.07)

	// Window protector vertical grille bars
	nBars := 7
	for i := 1; i < nBars; i++ {
		t := float64(i) / float64(nBars)
		bx := -halfW + t*(2*halfW)
		bs.darkSteel.addBox(bx, deckTopY+rackH*0.5, zRack, 0.032, rackH-0.08, 0.04)
	}

	// Upper amber work/clearance beacons on headache rack corners
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*(halfW-0.14), topY+0.04, zRack, 0.11, 0.08, 0.09)
		mflbtAddLamp(bs, &bs.markerAmber, lit, s*(halfW-0.14), topY+0.04, zRack-0.05, 0.085, 0.055, 0.02)
	}
}

// mflbtAddStakeSides adds removable vertical stakes and horizontal wooden slats along the flatbed edges.
func mflbtAddStakeSides(bs *mflbtBuilderSet, deckW, zBack, zFront, deckTopY, sideH float64, slats int, postMat *mflbtMesh, includeRearGate bool) {
	deckLen := zFront - zBack
	zMid := 0.5 * (zBack + zFront)
	nPosts := max(4, int(math.Round(deckLen/0.95)))

	for _, s := range []float64{-1, 1} {
		px := s * (deckW*0.5 - 0.04)
		for i := 0; i <= nPosts; i++ {
			t := float64(i) / float64(nPosts)
			zp := zBack + 0.14 + t*(deckLen-0.28)
			postMat.addBox(px, deckTopY+sideH*0.5, zp, 0.05, sideH, 0.06)
		}
		for k := 0; k < slats; k++ {
			sy := deckTopY + 0.14 + (float64(k)+0.5)*((sideH-0.18)/float64(slats))
			bs.oakWood.addBox(s*(deckW*0.5-0.075), sy, zMid, 0.032, 0.13, deckLen-0.16)
		}
	}

	if includeRearGate {
		for k := 0; k < slats; k++ {
			sy := deckTopY + 0.14 + (float64(k)+0.5)*((sideH-0.18)/float64(slats))
			bs.oakWood.addBox(0, sy, zBack+0.07, deckW-0.12, 0.13, 0.032)
		}
		for _, sx := range []float64{-deckW * 0.25, deckW * 0.25} {
			postMat.addBox(sx, deckTopY+sideH*0.5, zBack+0.05, 0.05, sideH, 0.05)
		}
	}
}

// mflbtAddTieDownStrap wraps a bright yellow nylon ratchet strap over cargo at zPos
// from left rub-rail up over cargoTopY and down to the right rub-rail, with a steel winch drum.
func mflbtAddTieDownStrap(bs *mflbtBuilderSet, deckW, zPos, deckTopY, cargoHalfW, cargoTopY float64) {
	strapW := 0.065
	strapT := 0.014
	anchorX := deckW * 0.5

	// Top horizontal strap segment across cargo
	bs.strapYellow.addBox(0, cargoTopY+strapT*0.6, zPos, cargoHalfW*2+0.03, strapT, strapW)

	// Angled side segments from cargo top corners down to rub-rails
	for _, s := range []float64{-1, 1} {
		pTop := [3]float64{s * cargoHalfW, cargoTopY, zPos}
		pBot := [3]float64{s * anchorX, deckTopY - 0.06, zPos}
		dir := mflbtVecSub(pTop, pBot)
		length := mflbtVecLen(dir)
		if length > 1e-4 {
			ry := mflbtVecNorm(dir)
			rz := [3]float64{0, 0, 1}
			rx := mflbtVecNorm(mflbtVecCross(ry, rz))
			mid := mflbtVecScale(mflbtVecAdd(pTop, pBot), 0.5)
			bs.strapYellow.addOrientedBox(mid, rx, ry, rz, strapT*0.5, length*0.5, strapW*0.5)
		}
		// Side ratchet winch drum under rub-rail
		bs.darkSteel.addBox(s*(anchorX-0.02), deckTopY-0.10, zPos, 0.09, 0.08, 0.11)
	}
}

// mflbtAddWestCoastMirror adds a truck side mirror bracket and housing on left/right cab sides.
func mflbtAddWestCoastMirror(bs *mflbtBuilderSet, sideSign, cabHalfW, yBase, zPos float64) {
	outX := sideSign * (cabHalfW + 0.24)
	inX := sideSign * cabHalfW
	// Upper and lower chrome arm struts
	bs.chrome.addCylinder([3]float64{inX, yBase + 0.24, zPos}, [3]float64{outX, yBase + 0.22, zPos}, 0.014, 0.014, 8, true, true)
	bs.chrome.addCylinder([3]float64{inX, yBase - 0.18, zPos}, [3]float64{outX, yBase - 0.18, zPos}, 0.014, 0.014, 8, true, true)
	// Vertical mirror head housing
	bs.chrome.addBox(outX, yBase+0.02, zPos, 0.045, 0.36, 0.14)
	// Reflective glass face facing -Z (rearward)
	bs.glass.addBox(outX, yBase+0.02, zPos-0.072, 0.032, 0.32, 0.012)
}

// mflbtAddWoodenPallet builds a standard slatted wooden shipping pallet resting on baseY.
func mflbtAddWoodenPallet(bs *mflbtBuilderSet, cx, baseY, cz, pw, pd float64) (topY float64) {
	runnerH := 0.09
	deckH := 0.028
	// 3 longitudinal stringer runners
	for _, sx := range []float64{-pw * 0.44, 0, pw * 0.44} {
		bs.oakWood.addBox(cx+sx, baseY+runnerH*0.5, cz, 0.07, runnerH, pd)
	}
	// 5 transverse top deck boards
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		zb := cz - pd*0.44 + t*(pd*0.88)
		bs.oakWood.addBox(cx, baseY+runnerH+deckH*0.5, zb, pw, deckH, pd*0.16)
	}
	return baseY + runnerH + deckH
}

// mflbtAddCargoCrate builds a reinforced wooden shipping crate resting on baseY.
func mflbtAddCargoCrate(bs *mflbtBuilderSet, cx, baseY, cz, cw, ch, cd float64) {
	// Main pine body
	bs.lumberPine.addBox(cx, baseY+ch*0.5, cz, cw-0.04, ch-0.02, cd-0.04)
	// Corner frame battens in darker oak for contrast
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.oakWood.addBox(cx+sx*(cw*0.5-0.03), baseY+ch*0.5, cz+sz*(cd*0.5-0.03), 0.06, ch, 0.06)
		}
	}
	// Top and bottom perimeter battens
	for _, sy := range []float64{baseY + 0.035, baseY + ch - 0.035} {
		for _, sx := range []float64{-1, 1} {
			bs.oakWood.addBox(cx+sx*(cw*0.5-0.025), sy, cz, 0.05, 0.07, cd)
		}
		for _, sz := range []float64{-1, 1} {
			bs.oakWood.addBox(cx, sy, cz+sz*(cd*0.5-0.025), cw, 0.07, 0.05)
		}
	}
}

// mflbtAddIBeam builds a structural steel I-beam running along Z with flanges and web.
func mflbtAddIBeam(bs *mflbtBuilderSet, cx, baseY, cz, flangeW, beamH, length float64) {
	flangeT := beamH * 0.16
	webT := flangeW * 0.22
	// Bottom flange
	bs.darkSteel.addBox(cx, baseY+flangeT*0.5, cz, flangeW, flangeT, length)
	// Top flange
	bs.darkSteel.addBox(cx, baseY+beamH-flangeT*0.5, cz, flangeW, flangeT, length)
	// Center web
	bs.darkSteel.addBox(cx, baseY+beamH*0.5, cz, webT, beamH-2*flangeT, length)
}

// mflbtAddHayBale builds a rectangular golden hay bale with twin baling twine bands.
func mflbtAddHayBale(bs *mflbtBuilderSet, cx, baseY, cz, bw, bh, bd, yaw float64) {
	cy := baseY + bh*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	rx := [3]float64{c, 0, s}
	ry := [3]float64{0, 1, 0}
	rz := [3]float64{-s, 0, c}
	bs.hayGold.addOrientedBox([3]float64{cx, cy, cz}, rx, ry, rz, bw*0.5, bh*0.5, bd*0.5)

	// Two dark twine bindings around the bale
	for _, off := range []float64{-bd * 0.26, bd * 0.26} {
		tc := [3]float64{cx + rz[0]*off, cy, cz + rz[2]*off}
		bs.oakWood.addOrientedBox(tc, rx, ry, rz, bw*0.506, bh*0.506, 0.016)
	}
}

// mflbtBuildUtility builds a 2-axle commercial stake-side flatbed utility truck.
func mflbtBuildUtility(bs *mflbtBuilderSet, rng *rand.Rand, loaded, lit bool) {
	wheelR := 0.44
	frontZ := 2.25
	rearZ := -1.55
	chassisY := 0.72

	// Main twin C-channel chassis frame rails
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*0.44, chassisY, 0.15, 0.10, 0.20, 6.20)
	}

	// Front single-wheel steer axle & rear dual-wheel drive axle
	mflbtAddAxle(bs, frontZ, 0.96, wheelR, 0.26, false, false, &bs.chrome)
	mflbtAddAxle(bs, rearZ, 0.86, wheelR, 0.24, true, true, &bs.chrome)

	// Rear mudflaps behind rear tires
	for _, s := range []float64{-1, 1} {
		bs.rubber.addBox(s*0.92, 0.48, rearZ-0.56, 0.56, 0.52, 0.03)
	}

	// Saddle fuel tank on right side between axles
	bs.chrome.addCylinder([3]float64{0.72, 0.62, 0.35}, [3]float64{0.72, 0.62, 1.25}, 0.22, 0.22, 14, true, true)
	// Battery box on left side
	bs.darkSteel.addBox(-0.74, 0.62, 0.82, 0.38, 0.32, 0.58)

	// Conventional commercial cab (fleet blue)
	cabW := 1.96
	cabBackZ := 1.05
	cabFrontZ := 2.30
	cabMidZ := 0.5 * (cabBackZ + cabFrontZ)
	cabBaseY := 0.86
	cabTopY := 2.48

	// Lower cab body
	bs.paintBlue.addBox(0, cabBaseY+0.44, cabMidZ, cabW, 0.88, cabFrontZ-cabBackZ)
	// Upper cab greenhouse
	bs.paintBlue.addBox(0, cabBaseY+1.22, cabMidZ-0.06, cabW-0.08, 0.76, (cabFrontZ-cabBackZ)-0.16)
	// Roof cap
	bs.paintBlue.addBox(0, cabTopY-0.04, cabMidZ-0.06, cabW-0.16, 0.09, (cabFrontZ-cabBackZ)-0.24)

	// Sloped hood & front fenders
	hoodLen := 1.05
	hoodMidZ := cabFrontZ + hoodLen*0.5
	bs.paintBlue.addBox(0, cabBaseY+0.36, hoodMidZ, 1.32, 0.72, hoodLen)
	// Fender flares over front wheels
	for _, s := range []float64{-1, 1} {
		bs.paintBlue.addBox(s*0.86, cabBaseY+0.24, frontZ+0.34, 0.42, 0.38, 1.08)
		bs.rubber.addBox(s*1.04, cabBaseY+0.02, frontZ, 0.06, 0.10, 0.92)
		// Cab entry step
		bs.darkSteel.addBox(s*0.98, 0.52, cabMidZ+0.12, 0.16, 0.05, 0.62)
		// Door handle
		bs.chrome.addBox(s*(cabW*0.5+0.015), cabBaseY+0.64, cabMidZ-0.24, 0.03, 0.05, 0.14)
	}

	// Front chrome radiator grille & surround
	grilleZ := cabFrontZ + hoodLen
	bs.chrome.addBox(0, cabBaseY+0.36, grilleZ+0.01, 1.18, 0.64, 0.05)
	bs.darkSteel.addBox(0, cabBaseY+0.36, grilleZ+0.025, 1.04, 0.52, 0.03)
	for i := 0; i < 5; i++ {
		gy := cabBaseY + 0.16 + float64(i)*0.10
		bs.chrome.addBox(0, gy, grilleZ+0.042, 1.06, 0.025, 0.025)
	}

	// Heavy front bumper + rubber bumperettes + tow hooks
	bs.chrome.addBox(0, 0.66, grilleZ+0.14, 2.18, 0.26, 0.16)
	for _, s := range []float64{-1, 1} {
		bs.rubber.addBox(s*0.54, 0.66, grilleZ+0.23, 0.12, 0.24, 0.05)
		// Headlights & amber turn signals
		bs.darkSteel.addBox(s*0.82, cabBaseY+0.22, grilleZ+0.02, 0.30, 0.18, 0.04)
		mflbtAddLamp(bs, &bs.headlight, lit, s*0.80, cabBaseY+0.22, grilleZ+0.045, 0.22, 0.13, 0.02)
		mflbtAddLamp(bs, &bs.markerAmber, lit, s*0.98, cabBaseY+0.22, grilleZ+0.04, 0.08, 0.12, 0.02)
	}

	// Windshield, side door windows, rear cab window
	bs.glass.addOrientedBox(
		[3]float64{0, cabBaseY + 1.22, cabFrontZ - 0.06},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.96, -0.28},
		[3]float64{0, 0.28, 0.96},
		0.84, 0.32, 0.025,
	)
	for _, s := range []float64{-1, 1} {
		bs.glass.addBox(s*(cabW*0.5-0.02), cabBaseY+1.22, cabMidZ-0.06, 0.04, 0.54, 0.84)
		mflbtAddWestCoastMirror(bs, s, cabW*0.5, cabBaseY+1.16, cabFrontZ-0.18)
	}
	bs.glass.addBox(0, cabBaseY+1.24, cabBackZ+0.04, 1.34, 0.44, 0.04)

	// 5 amber cab roof clearance markers
	for _, ox := range []float64{-0.70, -0.22, 0, 0.22, 0.70} {
		mflbtAddLamp(bs, &bs.markerAmber, lit, ox, cabTopY+0.025, cabFrontZ-0.22, 0.08, 0.045, 0.07)
	}

	// Flatbed deck behind cab
	deckW := 2.30
	zFront := 0.92
	zBack := -3.30
	deckTopY := mflbtAddFlatbedDeck(bs, deckW, zBack, zFront, 0.96, 0.12, lit, true, rng)

	// Steel headache rack at front of deck
	mflbtAddHeadacheRack(bs, deckW, zFront-0.06, deckTopY, 1.48, lit)

	// Removable wooden slatted stake sides
	mflbtAddStakeSides(bs, deckW, zBack, zFront-0.14, deckTopY, 0.88, 3, &bs.darkSteel, true)

	// Optional strapped pallet & crate cargo
	if loaded {
		pallets := []struct {
			z  float64
			cw float64
			ch float64
			cd float64
		}{
			{z: 0.02, cw: 1.48, ch: 0.78 + rng.Float64()*0.18, cd: 1.18},
			{z: -1.35, cw: 1.56, ch: 0.68 + rng.Float64()*0.22, cd: 1.22},
			{z: -2.58, cw: 1.36, ch: 0.56 + rng.Float64()*0.16, cd: 0.96},
		}
		for _, p := range pallets {
			xOff := (rng.Float64() - 0.5) * 0.08
			pTop := mflbtAddWoodenPallet(bs, xOff, deckTopY, p.z, p.cw+0.08, p.cd+0.06)
			mflbtAddCargoCrate(bs, xOff, pTop, p.z, p.cw, p.ch, p.cd)
			mflbtAddTieDownStrap(bs, deckW, p.z, deckTopY, p.cw*0.5+math.Abs(xOff), pTop+p.ch)
		}
	}
}

// mflbtBuildSemi builds a heavy highway 3-axle tractor + 2-axle flatbed trailer hauling steel I-beams & lumber.
func mflbtBuildSemi(bs *mflbtBuilderSet, rng *rand.Rand, loaded, lit bool) {
	wheelR := 0.52
	tractorFrontZ := 5.85
	tractorDrive1Z := 1.95
	tractorDrive2Z := 0.65
	trailerAxle1Z := -4.95
	trailerAxle2Z := -6.25

	// Tractor twin chassis frame rails
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*0.46, 0.86, 3.25, 0.12, 0.24, 7.10)
	}

	// Tractor axles: 1 steer + 2 tandem dual drive
	mflbtAddAxle(bs, tractorFrontZ, 1.06, wheelR, 0.30, false, false, &bs.chrome)
	mflbtAddAxle(bs, tractorDrive1Z, 0.94, wheelR, 0.26, true, true, &bs.chrome)
	mflbtAddAxle(bs, tractorDrive2Z, 0.94, wheelR, 0.26, true, true, &bs.chrome)

	// Tractor rear mudflaps
	for _, s := range []float64{-1, 1} {
		bs.rubber.addBox(s*1.02, 0.56, tractorDrive2Z-0.64, 0.62, 0.58, 0.03)
	}

	// Fifth-wheel coupling plate between tandem drive axles
	bs.darkSteel.addCylinder(
		[3]float64{0, 1.06, 1.32},
		[3]float64{0, 1.18, 1.32},
		0.48, 0.46, 16, true, true,
	)

	// Dual chrome cylindrical saddle fuel tanks with mounting bands
	for _, s := range []float64{-1, 1} {
		bs.chrome.addCylinder(
			[3]float64{s * 0.94, 0.72, 2.65},
			[3]float64{s * 0.94, 0.72, 4.35},
			0.30, 0.30, 16, true, true,
		)
		for _, bz := range []float64{2.95, 3.50, 4.05} {
			bs.darkSteel.addCylinder(
				[3]float64{s * 0.94, 0.72, bz - 0.03},
				[3]float64{s * 0.94, 0.72, bz + 0.03},
				0.312, 0.312, 16, false, false,
			)
		}
	}

	// Heavy long-nose tractor cab + sleeper berth (deep crimson red)
	cabW := 2.26
	cabBaseY := 1.04
	sleeperBackZ := 2.55
	cabFrontZ := 4.70
	hoodFrontZ := 6.75

	// Day cab + integrated sleeper lower & upper shell
	bs.paintRed.addBox(0, cabBaseY+0.58, 3.62, cabW, 1.16, cabFrontZ-sleeperBackZ)
	bs.paintRed.addBox(0, cabBaseY+1.52, 3.56, cabW-0.10, 0.92, (cabFrontZ-sleeperBackZ)-0.12)
	// Aerodynamic roof cap & sun visor
	bs.paintRed.addBox(0, cabBaseY+2.06, 3.50, cabW-0.24, 0.18, (cabFrontZ-sleeperBackZ)-0.30)
	bs.chrome.addBox(0, cabBaseY+1.90, cabFrontZ+0.02, cabW-0.12, 0.14, 0.24)

	// Long sculpted hood & wide front fenders
	hoodLen := hoodFrontZ - cabFrontZ
	bs.paintRed.addBox(0, cabBaseY+0.52, cabFrontZ+hoodLen*0.5, 1.38, 1.04, hoodLen)
	for _, s := range []float64{-1, 1} {
		bs.paintRed.addBox(s*0.92, cabBaseY+0.26, tractorFrontZ+0.12, 0.56, 0.52, 1.48)
		// External chrome air-cleaner canisters beside cowl
		bs.chrome.addCylinder(
			[3]float64{s * 0.96, cabBaseY + 0.45, cabFrontZ + 0.16},
			[3]float64{s * 0.96, cabBaseY + 1.28, cabFrontZ + 0.16},
			0.17, 0.17, 14, true, true,
		)
		// Twin tall chrome vertical exhaust stacks behind cab
		bs.chrome.addCylinder(
			[3]float64{s * 1.14, 0.92, sleeperBackZ - 0.12},
			[3]float64{s * 1.14, 3.56, sleeperBackZ - 0.12},
			0.075, 0.075, 12, true, true,
		)
		// Curved exhaust turnout tip
		bs.chrome.addCylinder(
			[3]float64{s * 1.14, 3.54, sleeperBackZ - 0.12},
			[3]float64{s * 1.24, 3.65, sleeperBackZ - 0.22},
			0.072, 0.068, 10, false, true,
		)
		// Dual roof air horns
		bs.chrome.addCylinder(
			[3]float64{s * 0.58, cabBaseY + 2.18, cabFrontZ - 0.55},
			[3]float64{s * 0.58, cabBaseY + 2.18, cabFrontZ - 0.02},
			0.032, 0.065, 10, true, true,
		)
		// West-Coast mirrors & cab entry steps
		mflbtAddWestCoastMirror(bs, s, cabW*0.5, cabBaseY+1.42, cabFrontZ-0.12)
		bs.chrome.addBox(s*1.08, 0.58, 4.15, 0.18, 0.05, 0.65)
		bs.chrome.addBox(s*1.08, 0.84, 4.15, 0.18, 0.05, 0.65)
	}

	// Tall chrome radiator grille & heavy highway chrome bumper
	bs.chrome.addBox(0, cabBaseY+0.52, hoodFrontZ+0.02, 1.24, 0.96, 0.06)
	bs.darkSteel.addBox(0, cabBaseY+0.52, hoodFrontZ+0.04, 1.10, 0.84, 0.03)
	for i := 0; i < 8; i++ {
		gy := cabBaseY + 0.16 + float64(i)*0.10
		bs.chrome.addBox(0, gy, hoodFrontZ+0.058, 1.12, 0.024, 0.024)
	}
	bs.chrome.addBox(0, 0.68, hoodFrontZ+0.18, 2.46, 0.36, 0.18)

	// Dual quad headlights + fender turn markers
	for _, s := range []float64{-1, 1} {
		bs.chrome.addBox(s*0.92, cabBaseY+0.16, hoodFrontZ+0.01, 0.38, 0.20, 0.06)
		mflbtAddLamp(bs, &bs.headlight, lit, s*0.85, cabBaseY+0.16, hoodFrontZ+0.048, 0.14, 0.13, 0.02)
		mflbtAddLamp(bs, &bs.headlight, lit, s*1.00, cabBaseY+0.16, hoodFrontZ+0.048, 0.13, 0.13, 0.02)
		mflbtAddLamp(bs, &bs.markerAmber, lit, s*1.12, cabBaseY+0.44, tractorFrontZ+0.55, 0.05, 0.06, 0.12)
	}

	// Split windshield, side door windows, sleeper windows
	for _, s := range []float64{-1, 1} {
		bs.glass.addBox(s*0.48, cabBaseY+1.46, cabFrontZ-0.02, 0.86, 0.60, 0.04)
		bs.glass.addBox(s*(cabW*0.5-0.02), cabBaseY+1.46, 4.18, 0.04, 0.56, 0.76)
		bs.glass.addBox(s*(cabW*0.5-0.02), cabBaseY+1.48, 3.05, 0.04, 0.44, 0.48)
	}
	// 5 amber tractor roof clearance markers
	for _, ox := range []float64{-0.82, -0.26, 0, 0.26, 0.82} {
		mflbtAddLamp(bs, &bs.markerAmber, lit, ox, cabBaseY+2.16, cabFrontZ-0.24, 0.09, 0.05, 0.08)
	}

	// ---- Heavy Highway Flatbed Trailer ----
	trailerFrontZ := 2.18
	trailerBackZ := -7.60
	trailerW := 2.54
	deckBottomY := 1.24

	// Deep twin steel main I-beam longitudinal frame rails under trailer deck
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*0.56, deckBottomY-0.22, 0.5*(trailerFrontZ+trailerBackZ), 0.14, 0.36, (trailerFrontZ-trailerBackZ)-0.25)
	}
	// Stowed trailer landing gear legs & cross-brace
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*0.84, 0.72, -0.45, 0.14, 0.76, 0.14)
		bs.darkSteel.addBox(s*0.84, 0.34, -0.45, 0.26, 0.06, 0.26)
	}
	bs.darkSteel.addBox(0, 0.76, -0.45, 1.60, 0.08, 0.08)

	// Tandem rear trailer axles + mudflaps
	mflbtAddAxle(bs, trailerAxle1Z, 0.96, wheelR, 0.26, true, false, &bs.chrome)
	mflbtAddAxle(bs, trailerAxle2Z, 0.96, wheelR, 0.26, true, false, &bs.chrome)
	for _, s := range []float64{-1, 1} {
		bs.rubber.addBox(s*1.04, 0.56, trailerAxle2Z-0.66, 0.62, 0.58, 0.03)
	}

	// Full-length oak-planked flatbed trailer deck
	deckTopY := mflbtAddFlatbedDeck(bs, trailerW, trailerBackZ, trailerFrontZ, deckBottomY, 0.13, lit, true, rng)

	// Heavy steel trailer front bulkhead / headache rack
	mflbtAddHeadacheRack(bs, trailerW, trailerFrontZ-0.08, deckTopY, 1.56, lit)

	// Optional heavy highway cargo: stacked pine lumber bundles (front) + structural steel I-beams (rear)
	if loaded {
		// Front half: two stacked banded pine lumber bundles with oak dunnage stickers
		lumberZ := -0.45
		lumberLen := 4.40
		lumberW := 2.10
		lumberH := 0.54 + rng.Float64()*0.10
		for _, dz := range []float64{lumberZ + 1.5, lumberZ, lumberZ - 1.5} {
			bs.oakWood.addBox(0, deckTopY+0.04, dz, lumberW+0.08, 0.08, 0.10)
		}
		// Lower lumber tier (split into two side-by-side bundles)
		for _, s := range []float64{-1, 1} {
			bs.lumberPine.addBox(s*0.54, deckTopY+0.08+lumberH*0.5, lumberZ, 0.98, lumberH, lumberLen)
		}
		// Mid dunnage spacers
		tier2Y := deckTopY + 0.08 + lumberH
		for _, dz := range []float64{lumberZ + 1.5, lumberZ, lumberZ - 1.5} {
			bs.oakWood.addBox(0, tier2Y+0.035, dz, lumberW, 0.07, 0.09)
		}
		// Upper lumber tier
		upperH := 0.48 + rng.Float64()*0.10
		for _, s := range []float64{-1, 1} {
			bs.lumberPine.addBox(s*0.52, tier2Y+0.07+upperH*0.5, lumberZ, 0.94, upperH, lumberLen-0.16)
		}
		lumberTopY := tier2Y + 0.07 + upperH
		for _, sz := range []float64{lumberZ + 1.45, lumberZ, lumberZ - 1.45} {
			mflbtAddTieDownStrap(bs, trailerW, sz, deckTopY, lumberW*0.5, lumberTopY)
		}

		// Rear half: stacked structural steel I-beams on wooden dunnage
		beamZ := -5.15
		beamLen := 4.20
		beamW := 0.28
		beamH := 0.34
		for _, dz := range []float64{beamZ + 1.4, beamZ, beamZ - 1.4} {
			bs.oakWood.addBox(0, deckTopY+0.04, dz, 2.06, 0.08, 0.11)
		}
		beamBaseY := deckTopY + 0.08
		// Bottom row: 5 steel I-beams side by side
		for i := 0; i < 5; i++ {
			bx := -0.84 + float64(i)*0.42
			mflbtAddIBeam(bs, bx, beamBaseY, beamZ, beamW, beamH, beamLen)
		}
		// Upper row: 3 steel I-beams centered on dunnage
		for _, dz := range []float64{beamZ + 1.3, beamZ - 1.3} {
			bs.oakWood.addBox(0, beamBaseY+beamH+0.03, dz, 1.50, 0.06, 0.09)
		}
		upperBeamY := beamBaseY + beamH + 0.06
		for i := 0; i < 3; i++ {
			bx := -0.42 + float64(i)*0.42
			mflbtAddIBeam(bs, bx, upperBeamY, beamZ, beamW, beamH, beamLen-0.12)
		}
		beamTopY := upperBeamY + beamH
		for _, sz := range []float64{beamZ + 1.30, beamZ - 1.30} {
			mflbtAddTieDownStrap(bs, trailerW, sz, deckTopY, 0.98, beamTopY)
		}
	}
}

// mflbtBuildFarm builds a rustic 2-axle rural farm flatbed truck with timber rack sides and golden hay bales.
func mflbtBuildFarm(bs *mflbtBuilderSet, rng *rand.Rand, loaded, lit bool) {
	wheelR := 0.43
	frontZ := 1.95
	rearZ := -1.45
	chassisY := 0.70

	// Exposed rugged steel chassis frame rails
	for _, s := range []float64{-1, 1} {
		bs.darkSteel.addBox(s*0.42, chassisY, 0.10, 0.09, 0.18, 5.75)
	}

	// Front single-wheel axle + rear dual-wheel drive axle (painted steel rims)
	mflbtAddAxle(bs, frontZ, 0.92, wheelR, 0.25, false, false, &bs.darkSteel)
	mflbtAddAxle(bs, rearZ, 0.84, wheelR, 0.23, true, true, &bs.darkSteel)

	// Rear rubber mudflaps
	for _, s := range []float64{-1, 1} {
		bs.rubber.addBox(s*0.88, 0.46, rearZ-0.54, 0.52, 0.48, 0.03)
	}

	// Rustic vintage-proportioned farm cab (weathered rural green-teal)
	cabW := 1.84
	cabBackZ := 0.85
	cabFrontZ := 1.98
	cabMidZ := 0.5 * (cabBackZ + cabFrontZ)
	cabBaseY := 0.84
	cabTopY := 2.38

	// Lower cab & steeper vintage greenhouse
	bs.paintFarm.addBox(0, cabBaseY+0.42, cabMidZ, cabW, 0.84, cabFrontZ-cabBackZ)
	bs.paintFarm.addBox(0, cabBaseY+1.16, cabMidZ-0.05, cabW-0.12, 0.70, (cabFrontZ-cabBackZ)-0.14)
	bs.paintFarm.addBox(0, cabTopY-0.04, cabMidZ-0.05, cabW-0.22, 0.09, (cabFrontZ-cabBackZ)-0.24)

	// Narrower rounded-shoulder vintage hood & wide stepped fenders
	hoodLen := 1.04
	hoodMidZ := cabFrontZ + hoodLen*0.5
	bs.paintFarm.addBox(0, cabBaseY+0.34, hoodMidZ, 1.14, 0.68, hoodLen)
	// Raised center hood ridge
	bs.paintFarm.addBox(0, cabBaseY+0.70, hoodMidZ-0.04, 0.68, 0.08, hoodLen-0.08)

	for _, s := range []float64{-1, 1} {
		// Wide stepped front fenders
		bs.paintFarm.addBox(s*0.82, cabBaseY+0.20, frontZ+0.28, 0.46, 0.34, 1.06)
		// Running board step
		bs.darkSteel.addBox(s*0.94, 0.54, cabMidZ+0.05, 0.20, 0.05, 1.10)
		// Side mirrors (simpler dark steel bracket + chrome head)
		mflbtAddWestCoastMirror(bs, s, cabW*0.5, cabBaseY+1.12, cabFrontZ-0.14)
		// Door handle
		bs.chrome.addBox(s*(cabW*0.5+0.015), cabBaseY+0.60, cabMidZ-0.22, 0.03, 0.05, 0.12)
	}

	// Vintage horizontal-bar grille + protruding round headlights + rugged steel front bumper
	grilleZ := cabFrontZ + hoodLen
	bs.darkSteel.addBox(0, cabBaseY+0.32, grilleZ+0.01, 1.04, 0.56, 0.04)
	for i := 0; i < 4; i++ {
		gy := cabBaseY + 0.14 + float64(i)*0.11
		bs.chrome.addBox(0, gy, grilleZ+0.038, 1.02, 0.032, 0.025)
	}
	bs.darkSteel.addBox(0, 0.64, grilleZ+0.14, 2.08, 0.22, 0.14)
	for _, s := range []float64{-1, 1} {
		// Round protruding headlamp bezels
		bs.chrome.addCylinder(
			[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ - 0.02},
			[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ + 0.08},
			0.11, 0.11, 14, true, true,
		)
		if lit {
			bs.headlight.addCylinder(
				[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ + 0.075},
				[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ + 0.092},
				0.092, 0.092, 14, false, true,
			)
		} else {
			bs.lensOff.addCylinder(
				[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ + 0.075},
				[3]float64{s * 0.76, cabBaseY + 0.28, grilleZ + 0.092},
				0.092, 0.092, 14, false, true,
			)
		}
		// Amber parking/turn lamp below headlight
		mflbtAddLamp(bs, &bs.markerAmber, lit, s*0.76, cabBaseY+0.10, grilleZ+0.04, 0.10, 0.06, 0.02)
	}

	// Windshield, side windows, rear cab window
	bs.glass.addBox(0, cabBaseY+1.16, cabFrontZ-0.02, 1.54, 0.52, 0.04)
	for _, s := range []float64{-1, 1} {
		bs.glass.addBox(s*(cabW*0.5-0.04), cabBaseY+1.16, cabMidZ-0.05, 0.04, 0.48, 0.76)
	}
	bs.glass.addBox(0, cabBaseY+1.18, cabBackZ+0.04, 1.24, 0.40, 0.04)

	// 3 vintage amber cab roof clearance lights
	for _, ox := range []float64{-0.52, 0, 0.52} {
		mflbtAddLamp(bs, &bs.markerAmber, lit, ox, cabTopY+0.025, cabFrontZ-0.20, 0.08, 0.045, 0.07)
	}

	// Rustic weathered oak flatbed deck
	deckW := 2.22
	zFront := 0.74
	zBack := -3.02
	deckTopY := mflbtAddFlatbedDeck(bs, deckW, zBack, zFront, 0.94, 0.12, lit, true, rng)

	// Tall rustic timber bulkhead + slatted wooden farm rack sides
	mflbtAddHeadacheRack(bs, deckW, zFront-0.06, deckTopY, 1.38, lit)
	mflbtAddStakeSides(bs, deckW, zBack, zFront-0.14, deckTopY, 1.06, 4, &bs.oakWood, false)

	// Optional golden rectangular hay bale cargo
	if loaded {
		baleW := 0.52
		baleH := 0.42
		baleD := 1.02
		rowZs := []float64{0.06, -1.04, -2.14}

		// Tier 1: 3 rows x 3 bales across
		for _, rz := range rowZs {
			for col := -1; col <= 1; col++ {
				bx := float64(col) * (baleW + 0.04)
				yaw := (rng.Float64() - 0.5) * 0.06
				zJit := (rng.Float64() - 0.5) * 0.03
				mflbtAddHayBale(bs, bx, deckTopY, rz+zJit, baleW, baleH, baleD, yaw)
			}
		}
		// Tier 2: 3 rows x 3 bales across
		tier2Y := deckTopY + baleH
		for _, rz := range rowZs {
			for col := -1; col <= 1; col++ {
				bx := float64(col)*(baleW+0.03) + (rng.Float64()-0.5)*0.03
				yaw := (rng.Float64() - 0.5) * 0.07
				zJit := (rng.Float64() - 0.5) * 0.03
				mflbtAddHayBale(bs, bx, tier2Y, rz+zJit, baleW, baleH, baleD, yaw)
			}
		}
		// Tier 3 (pyramid crown): 3 rows x 2 bales across
		tier3Y := tier2Y + baleH
		for _, rz := range rowZs {
			for _, bx := range []float64{-0.29, 0.29} {
				yaw := (rng.Float64() - 0.5) * 0.08
				mflbtAddHayBale(bs, bx+(rng.Float64()-0.5)*0.02, tier3Y, rz, baleW, baleH, baleD, yaw)
			}
		}
		topY := tier3Y + baleH
		// Cinch straps over the hay stack
		for _, sz := range []float64{0.06, -1.04, -2.14} {
			mflbtAddTieDownStrap(bs, deckW, sz, deckTopY, 0.82, topY)
		}
	}
}

func mflbtComputeBounds(bs *mflbtBuilderSet) scenecore4.Box {
	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	for _, m := range bs.all() {
		for _, p := range m.pos {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
	}
	return bounds
}

func mflbtGroundAndFit(bs *mflbtBuilderSet, targetW, targetD, targetH float64) {
	b := mflbtComputeBounds(bs)
	if math.IsInf(b.Min[0], 1) {
		return
	}
	curW := b.Max[0] - b.Min[0]
	curH := b.Max[1] - b.Min[1]
	curD := b.Max[2] - b.Min[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	cx := 0.5 * (b.Min[0] + b.Max[0])
	cz := 0.5 * (b.Min[2] + b.Max[2])
	minY := b.Min[1]

	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD

	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz

	for _, m := range bs.all() {
		for i := range m.pos {
			p := m.pos[i]
			m.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := m.nrm[i]
			nn := mflbtVecNorm([3]float64{
				float64(n.X) * invX,
				float64(n.Y) * invY,
				float64(n.Z) * invZ,
			})
			m.nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
		}
	}
}

func mflbtComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	if n == 0 || len(mesh.Normals) != n || len(mesh.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		w0, w1, w2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		x2 := float64(p2.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		y2 := float64(p2.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(w1.X - w0.X)
		s2 := float64(w2.X - w0.X)
		t1 := float64(w1.Y - w0.Y)
		t2 := float64(w2.Y - w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx] = mflbtVecAdd(tan1[idx], sdir)
			tan2[idx] = mflbtVecAdd(tan2[idx], tdir)
		}
	}

	mesh.Tangents = make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := mflbtVecDot(nrm, t)
		ortho := mflbtVecSub(t, mflbtVecScale(nrm, dot))
		if mflbtVecLen(ortho) < 1e-8 {
			u, _, _ := mflbtOrthonormalBasis(nrm)
			mesh.Tangents[i] = math3d.Vec4{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2]), W: 1}
			continue
		}
		ortho = mflbtVecNorm(ortho)
		handed := 1.0
		if mflbtVecDot(mflbtVecCross(nrm, t), tan2[i]) < 0 {
			handed = -1.0
		}
		mesh.Tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: float32(handed)}
	}
}

func mflbtBuildScene(opts mflbtOptions) (*scenemodel.Built, mflbtReport, error) {
	cfg, err := mflbtNormalizeOptions(opts)
	if err != nil {
		return nil, mflbtReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.Seed))
	var bs mflbtBuilderSet

	switch cfg.Style {
	case mflbtStyleUtility:
		mflbtBuildUtility(&bs, rng, cfg.Loaded, cfg.Lit)
	case mflbtStyleSemi:
		mflbtBuildSemi(&bs, rng, cfg.Loaded, cfg.Lit)
	case mflbtStyleFarm:
		mflbtBuildFarm(&bs, rng, cfg.Loaded, cfg.Lit)
	}

	mflbtGroundAndFit(&bs, cfg.Width, cfg.Depth, cfg.Height)

	specs := []mflbtMatSpec{
		{
			name:      "cab_paint_blue",
			builder:   &bs.paintBlue,
			color:     mflbtRGB(0.11, 0.30, 0.54),
			metallic:  0.35,
			roughness: 0.28,
		},
		{
			name:      "cab_paint_red",
			builder:   &bs.paintRed,
			color:     mflbtRGB(0.56, 0.11, 0.11),
			metallic:  0.40,
			roughness: 0.25,
		},
		{
			name:      "cab_paint_weathered",
			builder:   &bs.paintFarm,
			color:     mflbtRGB(0.23, 0.37, 0.29),
			metallic:  0.18,
			roughness: 0.62,
		},
		{
			name:      "weathered_oak_deck",
			builder:   &bs.oakWood,
			color:     mflbtRGB(0.48, 0.36, 0.24),
			metallic:  0.0,
			roughness: 0.82,
		},
		{
			name:      "cargo_lumber_crate",
			builder:   &bs.lumberPine,
			color:     mflbtRGB(0.78, 0.60, 0.36),
			metallic:  0.0,
			roughness: 0.76,
		},
		{
			name:      "golden_hay_bale",
			builder:   &bs.hayGold,
			color:     mflbtRGB(0.79, 0.64, 0.28),
			metallic:  0.0,
			roughness: 0.92,
		},
		{
			name:      "chassis_dark_steel",
			builder:   &bs.darkSteel,
			color:     mflbtRGB(0.12, 0.13, 0.15),
			metallic:  0.72,
			roughness: 0.56,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     mflbtRGB(0.85, 0.87, 0.89),
			metallic:  0.94,
			roughness: 0.16,
		},
		{
			name:      "tire_rubber",
			builder:   &bs.rubber,
			color:     mflbtRGB(0.08, 0.08, 0.09),
			metallic:  0.02,
			roughness: 0.88,
		},
		{
			name:      "tinted_cab_glass",
			builder:   &bs.glass,
			color:     mflbtRGB(0.07, 0.12, 0.17),
			metallic:  0.12,
			roughness: 0.08,
		},
		{
			name:      "ratchet_strap_yellow",
			builder:   &bs.strapYellow,
			color:     mflbtRGB(0.91, 0.73, 0.07),
			metallic:  0.0,
			roughness: 0.52,
		},
		{
			name:      "headlight_glow",
			builder:   &bs.headlight,
			color:     mflbtRGB(1.00, 0.96, 0.86),
			metallic:  0.0,
			roughness: 0.15,
			emissive:  math3d.Vec3{X: 2.80, Y: 2.60, Z: 2.10},
		},
		{
			name:      "taillight_glow",
			builder:   &bs.taillight,
			color:     mflbtRGB(0.95, 0.10, 0.08),
			metallic:  0.0,
			roughness: 0.20,
			emissive:  math3d.Vec3{X: 2.60, Y: 0.18, Z: 0.10},
		},
		{
			name:      "marker_amber_glow",
			builder:   &bs.markerAmber,
			color:     mflbtRGB(1.00, 0.62, 0.08),
			metallic:  0.0,
			roughness: 0.22,
			emissive:  math3d.Vec3{X: 2.40, Y: 1.15, Z: 0.12},
		},
		{
			name:      "lamp_lens_off",
			builder:   &bs.lensOff,
			color:     mflbtRGB(0.28, 0.29, 0.31),
			metallic:  0.10,
			roughness: 0.24,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, sp := range specs {
		if len(sp.builder.pos) == 0 || len(sp.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.pos,
			Normals:   sp.builder.nrm,
			UVs:       sp.builder.uv,
			Indices:   sp.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mflbtComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_flatbedtruck_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mflbtReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mflbtReport{
		Style:       cfg.Style,
		Width:       cfg.Width,
		Depth:       cfg.Depth,
		Height:      cfg.Height,
		Loaded:      cfg.Loaded,
		Lit:         cfg.Lit,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mflbtWriteGLB(outPath string, opts mflbtOptions) (mflbtReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mflbtReport{}, fmt.Errorf("gen mesh flatbedtruck: output path is empty")
	}
	built, rep, err := mflbtBuildScene(opts)
	if err != nil {
		return mflbtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflbtReport{}, fmt.Errorf("gen mesh flatbedtruck: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflbtReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mflbtReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
