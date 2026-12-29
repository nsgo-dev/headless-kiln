package meshro

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrckcDefaultStyle = "porch"
	mrckcDefaultSeed  = int64(1)
	mrckcMinDim       = 0.25
	mrckcMaxDim       = 5.0
	mrckcMinTilt      = -12.0
	mrckcMaxTilt      = 12.0
)

var MeshrockingchairCommand = &clikit.Command{
	Name:    "meshrockingchair",
	Summary: "Generate procedural Appalachian porch rocker, Victorian velvet parlor rocker, and woven wicker conservatory rocking chair GLBs",
	Define:  mrckcDefine,
}

type mrckcOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Tilt    float64
	Blanket bool
	Seed    int64
}

type mrckcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Blanket   bool       `json:"blanket"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrckcResult struct {
	clikit.Result
	mrckcReport
}

func mrckcDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "victorian":
		return 0.72, 0.98, 1.16
	case "wicker":
		return 0.76, 0.96, 1.08
	default:
		return 0.68, 0.94, 1.12
	}
}

func mrckcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tilt    float64
		blanket bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrckcDefaultStyle, "rocking chair `style`: porch, victorian, or wicker")
	fs.Float64Var(&width, "width", 0, "overall rocking chair `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall rocking chair `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall rocking chair `height` in meters (0 uses style default)")
	fs.Float64Var(&tilt, "tilt", 0, "rocking pitch angle in `degrees` (-12 to 12, positive tilts backward)")
	fs.BoolVar(&blanket, "blanket", true, "include draped throw blanket folded over backrest or armrest")
	fs.Int64Var(&seed, "seed", mrckcDefaultSeed, "deterministic PRNG `seed` for wood, weave, and drape variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rockingchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rockingchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "porch", "victorian", "wicker":
		default:
			return clikit.Usagef("-style must be porch, victorian, or wicker, got %q", style)
		}

		if err := mrckcValidateDim("width", width); err != nil {
			return err
		}
		if err := mrckcValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mrckcValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mrckcMinTilt || tilt > mrckcMaxTilt {
			return clikit.Usagef("-tilt must be in [%v, %v], got %v", mrckcMinTilt, mrckcMaxTilt, tilt)
		}

		opts := mrckcOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Tilt:    tilt,
			Blanket: blanket,
			Seed:    seed,
		}

		rep, err := mrckcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrckcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshrockingchair"},
			mrckcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, tilt=%.1f, blanket=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tilt, rep.Blanket, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrckcValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mrckcMinDim || v > mrckcMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mrckcMinDim, mrckcMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mrckcRNG struct {
	state uint64
}

func mrckcNewRNG(seed int64) *mrckcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mrckcRNG{state: s}
}

func (r *mrckcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrckcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mrckcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material palette
// -----------------------------------------------------------------------------

type mrckcMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	doubleSided bool
}

type mrckcSlot struct {
	spec    mrckcMatSpec
	builder *mrckcMeshBuilder
}

type mrckcPalette struct {
	primaryWood *mrckcMeshBuilder
	accentWood  *mrckcMeshBuilder
	hardware    *mrckcMeshBuilder
	cushion     *mrckcMeshBuilder
	cushionTrim *mrckcMeshBuilder
	blanketMain *mrckcMeshBuilder
	blanketTrim *mrckcMeshBuilder
	slots       []mrckcSlot
}

func mrckcNewPalette(style string) *mrckcPalette {
	p := &mrckcPalette{
		primaryWood: &mrckcMeshBuilder{},
		accentWood:  &mrckcMeshBuilder{},
		hardware:    &mrckcMeshBuilder{},
		cushion:     &mrckcMeshBuilder{},
		cushionTrim: &mrckcMeshBuilder{},
		blanketMain: &mrckcMeshBuilder{},
		blanketTrim: &mrckcMeshBuilder{},
	}

	switch style {
	case "victorian":
		p.slots = []mrckcSlot{
			{
				spec: mrckcMatSpec{
					name:      "mahogany_wood",
					color:     math3d.Vec4{X: 0.22, Y: 0.085, Z: 0.055, W: 1},
					roughness: 0.34,
					metallic:  0.04,
				},
				builder: p.primaryWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "carved_walnut_trim",
					color:     math3d.Vec4{X: 0.13, Y: 0.052, Z: 0.036, W: 1},
					roughness: 0.42,
					metallic:  0.04,
				},
				builder: p.accentWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "antiqued_brass",
					color:     math3d.Vec4{X: 0.74, Y: 0.58, Z: 0.27, W: 1},
					roughness: 0.32,
					metallic:  0.88,
				},
				builder: p.hardware,
			},
			{
				spec: mrckcMatSpec{
					name:      "burgundy_velvet",
					color:     math3d.Vec4{X: 0.36, Y: 0.058, Z: 0.098, W: 1},
					roughness: 0.86,
					metallic:  0.0,
				},
				builder: p.cushion,
			},
			{
				spec: mrckcMatSpec{
					name:      "gold_piping",
					color:     math3d.Vec4{X: 0.62, Y: 0.46, Z: 0.20, W: 1},
					roughness: 0.58,
					metallic:  0.22,
				},
				builder: p.cushionTrim,
			},
			{
				spec: mrckcMatSpec{
					name:        "parlor_shawl",
					color:       math3d.Vec4{X: 0.78, Y: 0.71, Z: 0.63, W: 1},
					roughness:   0.89,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketMain,
			},
			{
				spec: mrckcMatSpec{
					name:        "shawl_fringe",
					color:       math3d.Vec4{X: 0.88, Y: 0.83, Z: 0.74, W: 1},
					roughness:   0.92,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketTrim,
			},
		}
	case "wicker":
		p.slots = []mrckcSlot{
			{
				spec: mrckcMatSpec{
					name:      "honey_rattan",
					color:     math3d.Vec4{X: 0.66, Y: 0.47, Z: 0.23, W: 1},
					roughness: 0.64,
					metallic:  0.0,
				},
				builder: p.primaryWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "woven_wicker",
					color:     math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.32, W: 1},
					roughness: 0.74,
					metallic:  0.0,
				},
				builder: p.accentWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "dark_cane_binding",
					color:     math3d.Vec4{X: 0.40, Y: 0.25, Z: 0.12, W: 1},
					roughness: 0.70,
					metallic:  0.0,
				},
				builder: p.hardware,
			},
			{
				spec: mrckcMatSpec{
					name:      "cream_linen",
					color:     math3d.Vec4{X: 0.90, Y: 0.86, Z: 0.78, W: 1},
					roughness: 0.86,
					metallic:  0.0,
				},
				builder: p.cushion,
			},
			{
				spec: mrckcMatSpec{
					name:      "linen_piping",
					color:     math3d.Vec4{X: 0.63, Y: 0.61, Z: 0.53, W: 1},
					roughness: 0.84,
					metallic:  0.0,
				},
				builder: p.cushionTrim,
			},
			{
				spec: mrckcMatSpec{
					name:        "sage_knit_throw",
					color:       math3d.Vec4{X: 0.42, Y: 0.53, Z: 0.44, W: 1},
					roughness:   0.91,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketMain,
			},
			{
				spec: mrckcMatSpec{
					name:        "oatmeal_tassel",
					color:       math3d.Vec4{X: 0.84, Y: 0.79, Z: 0.68, W: 1},
					roughness:   0.92,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketTrim,
			},
		}
	default: // porch
		p.slots = []mrckcSlot{
			{
				spec: mrckcMatSpec{
					name:      "weathered_hickory",
					color:     math3d.Vec4{X: 0.43, Y: 0.28, Z: 0.16, W: 1},
					roughness: 0.68,
					metallic:  0.0,
				},
				builder: p.primaryWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "dark_oak_trim",
					color:     math3d.Vec4{X: 0.26, Y: 0.16, Z: 0.09, W: 1},
					roughness: 0.72,
					metallic:  0.0,
				},
				builder: p.accentWood,
			},
			{
				spec: mrckcMatSpec{
					name:      "aged_brass",
					color:     math3d.Vec4{X: 0.68, Y: 0.54, Z: 0.26, W: 1},
					roughness: 0.36,
					metallic:  0.85,
				},
				builder: p.hardware,
			},
			{
				spec: mrckcMatSpec{
					name:      "seat_pad_cloth",
					color:     math3d.Vec4{X: 0.58, Y: 0.48, Z: 0.36, W: 1},
					roughness: 0.88,
					metallic:  0.0,
				},
				builder: p.cushion,
			},
			{
				spec: mrckcMatSpec{
					name:      "seat_pad_tie",
					color:     math3d.Vec4{X: 0.35, Y: 0.22, Z: 0.14, W: 1},
					roughness: 0.85,
					metallic:  0.0,
				},
				builder: p.cushionTrim,
			},
			{
				spec: mrckcMatSpec{
					name:        "plaid_wool_throw",
					color:       math3d.Vec4{X: 0.54, Y: 0.16, Z: 0.13, W: 1},
					roughness:   0.90,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketMain,
			},
			{
				spec: mrckcMatSpec{
					name:        "plaid_stripe_fringe",
					color:       math3d.Vec4{X: 0.80, Y: 0.72, Z: 0.54, W: 1},
					roughness:   0.92,
					metallic:    0.0,
					doubleSided: true,
				},
				builder: p.blanketTrim,
			},
		}
	}
	return p
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mrckcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mrckcMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mrckcMeshBuilder) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mrckcNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mrckcMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mrckcMeshBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mrckcMeshBuilder) addOrientedBox(center, ax, ay, az math3d.Vec3, hx, hy, hz float64) {
	xAxis := mrckcNormalize(ax)
	yAxis := mrckcNormalize(ay)
	zAxis := mrckcNormalize(az)

	corner := func(sx, sy, sz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + float32(sx*hx)*xAxis.X + float32(sy*hy)*yAxis.X + float32(sz*hz)*zAxis.X,
			Y: center.Y + float32(sx*hx)*xAxis.Y + float32(sy*hy)*yAxis.Y + float32(sz*hz)*zAxis.Y,
			Z: center.Z + float32(sx*hx)*xAxis.Z + float32(sy*hy)*yAxis.Z + float32(sz*hz)*zAxis.Z,
		}
	}

	faces := []struct {
		n     math3d.Vec3
		verts [4][3]float64
	}{
		{xAxis, [4][3]float64{{1, -1, 1}, {1, -1, -1}, {1, 1, -1}, {1, 1, 1}}},
		{mrckcScale(xAxis, -1), [4][3]float64{{-1, -1, -1}, {-1, -1, 1}, {-1, 1, 1}, {-1, 1, -1}}},
		{yAxis, [4][3]float64{{-1, 1, 1}, {1, 1, 1}, {1, 1, -1}, {-1, 1, -1}}},
		{mrckcScale(yAxis, -1), [4][3]float64{{-1, -1, -1}, {1, -1, -1}, {1, -1, 1}, {-1, -1, 1}}},
		{zAxis, [4][3]float64{{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}},
		{mrckcScale(zAxis, -1), [4][3]float64{{1, -1, -1}, {-1, -1, -1}, {-1, 1, -1}, {1, 1, -1}}},
	}

	for _, f := range faces {
		v0 := b.addVertex(corner(f.verts[0][0], f.verts[0][1], f.verts[0][2]), f.n, 0, 0)
		v1 := b.addVertex(corner(f.verts[1][0], f.verts[1][1], f.verts[1][2]), f.n, 1, 0)
		v2 := b.addVertex(corner(f.verts[2][0], f.verts[2][1], f.verts[2][2]), f.n, 1, 1)
		v3 := b.addVertex(corner(f.verts[3][0], f.verts[3][1], f.verts[3][2]), f.n, 0, 1)
		b.addQuad(v0, v1, v2, v3)
	}
}

func (b *mrckcMeshBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	b.addOrientedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1},
		0.5*sx, 0.5*sy, 0.5*sz,
	)
}

type mrckcLathePt struct {
	t float64 // normalized position along axis [0, 1]
	r float64 // radius at t
}

// addTurnedSegment builds a turned spindle/leg/finial along p0 -> p1 with a radius profile.
func (b *mrckcMeshBuilder) addTurnedSegment(p0, p1 math3d.Vec3, profile []mrckcLathePt, sides int, capStart, capEnd bool) {
	if len(profile) < 2 || sides < 3 {
		return
	}
	axis := mrckcSub(p1, p0)
	length := mrckcLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mrckcNormalize(axis)
	ref := math3d.Vec3{X: 1}
	if math.Abs(float64(mrckcDot(dir, ref))) > 0.9 {
		ref = math3d.Vec3{Z: 1}
	}
	uAxis := mrckcNormalize(mrckcCross(dir, ref))
	vAxis := mrckcNormalize(mrckcCross(dir, uAxis))

	rings := len(profile)
	ringStart := make([]uint32, rings)

	for i, pt := range profile {
		center := mrckcAdd(p0, mrckcScale(dir, float32(pt.t*length)))
		// Slope for outward normal along profile
		var dr, dt float64
		if i == 0 {
			dr = profile[1].r - profile[0].r
			dt = (profile[1].t - profile[0].t) * length
		} else if i == rings-1 {
			dr = profile[i].r - profile[i-1].r
			dt = (profile[i].t - profile[i-1].t) * length
		} else {
			dr = profile[i+1].r - profile[i-1].r
			dt = (profile[i+1].t - profile[i-1].t) * length
		}
		if math.Abs(dt) < 1e-6 {
			dt = 1e-6
		}
		slope := dr / dt

		ringStart[i] = uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mrckcAdd(mrckcScale(uAxis, float32(ca)), mrckcScale(vAxis, float32(sa)))
			pos := mrckcAdd(center, mrckcScale(radDir, float32(pt.r)))
			nrm := mrckcNormalize(mrckcSub(radDir, mrckcScale(dir, float32(slope))))
			b.addVertex(pos, nrm, float64(s)/float64(sides), pt.t)
		}
	}

	stride := uint32(sides + 1)
	for i := 0; i < rings-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := uint32(0); s < uint32(sides); s++ {
			b.addQuad(r0+s, r0+s+1, r1+s+1, r1+s)
		}
	}

	if capStart && profile[0].r > 1e-5 {
		center := mrckcAdd(p0, mrckcScale(dir, float32(profile[0].t*length)))
		negDir := mrckcScale(dir, -1)
		cID := b.addVertex(center, negDir, 0.5, 0.5)
		base := uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mrckcAdd(mrckcScale(uAxis, float32(ca)), mrckcScale(vAxis, float32(sa)))
			pos := mrckcAdd(center, mrckcScale(radDir, float32(profile[0].r)))
			b.addVertex(pos, negDir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := uint32(0); s < uint32(sides); s++ {
			b.addTri(cID, base+s+1, base+s)
		}
	}

	if capEnd && profile[rings-1].r > 1e-5 {
		center := mrckcAdd(p0, mrckcScale(dir, float32(profile[rings-1].t*length)))
		cID := b.addVertex(center, dir, 0.5, 0.5)
		base := uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mrckcAdd(mrckcScale(uAxis, float32(ca)), mrckcScale(vAxis, float32(sa)))
			pos := mrckcAdd(center, mrckcScale(radDir, float32(profile[rings-1].r)))
			b.addVertex(pos, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := uint32(0); s < uint32(sides); s++ {
			b.addTri(cID, base+s, base+s+1)
		}
	}
	_ = stride
}

func (b *mrckcMeshBuilder) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int) {
	b.addTurnedSegment(p0, p1, []mrckcLathePt{{0, r0}, {1, r1}}, sides, true, true)
}

func (b *mrckcMeshBuilder) addEllipsoid(center math3d.Vec3, rx, ry, rz float64, segU, segV int) {
	if segU < 6 {
		segU = 6
	}
	if segV < 4 {
		segV = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= segV; j++ {
		v := float64(j) / float64(segV)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segU; i++ {
			u := float64(i) / float64(segU)
			theta := 2 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			pos := math3d.Vec3{
				X: center.X + float32(rx*nx),
				Y: center.Y + float32(ry*ny),
				Z: center.Z + float32(rz*nz),
			}
			nrm := mrckcNormalize(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-4)),
				Y: float32(ny / math.Max(ry, 1e-4)),
				Z: float32(nz / math.Max(rz, 1e-4)),
			})
			b.addVertex(pos, nrm, u, v)
		}
	}
	stride := uint32(segU + 1)
	for j := uint32(0); j < uint32(segV); j++ {
		for i := uint32(0); i < uint32(segU); i++ {
			a := base + j*stride + i
			c := a + 1
			d := a + stride + 1
			e := a + stride
			if j > 0 {
				b.addTri(a, c, d)
			}
			if j < uint32(segV-1) {
				b.addTri(a, d, e)
			}
		}
	}
}

// addSweptTube sweeps an elliptical or rounded-rectangular cross-section along pts.
// rx is width along frame U (side), ry is thickness along frame V (up/normal).
// superExp controls cross-section shape: 1.0 = ellipse, 0.35 = rounded rectangle.
func (b *mrckcMeshBuilder) addSweptTube(pts []math3d.Vec3, upHint math3d.Vec3, rxFn, ryFn func(t float64) float64, sides int, superExp float64, capEnds bool) {
	n := len(pts)
	if n < 2 || sides < 4 {
		return
	}
	if superExp <= 0 {
		superExp = 1.0
	}

	tangents := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		var d math3d.Vec3
		if i == 0 {
			d = mrckcSub(pts[1], pts[0])
		} else if i == n-1 {
			d = mrckcSub(pts[n-1], pts[n-2])
		} else {
			d = mrckcSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mrckcNormalize(d)
	}

	// Parallel-transport frame along the curve
	us := make([]math3d.Vec3, n)
	vs := make([]math3d.Vec3, n)
	up0 := mrckcNormalize(upHint)
	if math.Abs(float64(mrckcDot(tangents[0], up0))) > 0.92 {
		up0 = math3d.Vec3{X: 1}
		if math.Abs(float64(mrckcDot(tangents[0], up0))) > 0.92 {
			up0 = math3d.Vec3{Z: 1}
		}
	}
	us[0] = mrckcNormalize(mrckcCross(up0, tangents[0]))
	vs[0] = mrckcNormalize(mrckcCross(tangents[0], us[0]))

	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Project previous U onto plane perpendicular to tCur
		dot := mrckcDot(us[i-1], tCur)
		proj := mrckcSub(us[i-1], mrckcScale(tCur, dot))
		if mrckcLen(proj) < 1e-5 {
			proj = mrckcCross(vs[i-1], tCur)
		}
		_ = tPrev
		us[i] = mrckcNormalize(proj)
		vs[i] = mrckcNormalize(mrckcCross(tCur, us[i]))
	}

	ringStart := make([]uint32, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		rx := rxFn(t)
		ry := ryFn(t)
		ringStart[i] = uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			sx := mrckcSignedPow(ca, superExp)
			sy := mrckcSignedPow(sa, superExp)
			offset := mrckcAdd(mrckcScale(us[i], float32(rx*sx)), mrckcScale(vs[i], float32(ry*sy)))
			pos := mrckcAdd(pts[i], offset)
			// Outward normal in local cross-section plane
			nx := ca / math.Max(rx, 1e-4)
			ny := sa / math.Max(ry, 1e-4)
			nrm := mrckcNormalize(mrckcAdd(mrckcScale(us[i], float32(nx)), mrckcScale(vs[i], float32(ny))))
			b.addVertex(pos, nrm, float64(s)/float64(sides), t*4.0)
		}
	}

	for i := 0; i < n-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := uint32(0); s < uint32(sides); s++ {
			b.addQuad(r0+s, r1+s, r1+s+1, r0+s+1)
		}
	}

	if capEnds {
		// Start cap
		negT0 := mrckcScale(tangents[0], -1)
		c0 := b.addVertex(pts[0], negT0, 0.5, 0.5)
		rx0, ry0 := rxFn(0), ryFn(0)
		base0 := uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			sx := mrckcSignedPow(math.Cos(ang), superExp)
			sy := mrckcSignedPow(math.Sin(ang), superExp)
			pos := mrckcAdd(pts[0], mrckcAdd(mrckcScale(us[0], float32(rx0*sx)), mrckcScale(vs[0], float32(ry0*sy))))
			b.addVertex(pos, negT0, 0.5+0.5*sx, 0.5+0.5*sy)
		}
		for s := uint32(0); s < uint32(sides); s++ {
			b.addTri(c0, base0+s+1, base0+s)
		}

		// End cap
		tEnd := tangents[n-1]
		c1 := b.addVertex(pts[n-1], tEnd, 0.5, 0.5)
		rx1, ry1 := rxFn(1), ryFn(1)
		base1 := uint32(len(b.pos))
		for s := 0; s <= sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			sx := mrckcSignedPow(math.Cos(ang), superExp)
			sy := mrckcSignedPow(math.Sin(ang), superExp)
			pos := mrckcAdd(pts[n-1], mrckcAdd(mrckcScale(us[n-1], float32(rx1*sx)), mrckcScale(vs[n-1], float32(ry1*sy))))
			b.addVertex(pos, tEnd, 0.5+0.5*sx, 0.5+0.5*sy)
		}
		for s := uint32(0); s < uint32(sides); s++ {
			b.addTri(c1, base1+s, base1+s+1)
		}
	}
}

func mrckcSignedPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

// addGridSurface adds a smooth parametric surface grid with auto-computed smooth normals.
func (b *mrckcMeshBuilder) addGridSurface(nu, nv int, posFn func(u, v float64) math3d.Vec3, flipNormal bool) {
	if nu < 2 || nv < 2 {
		return
	}
	grid := make([][]math3d.Vec3, nu)
	for i := 0; i < nu; i++ {
		grid[i] = make([]math3d.Vec3, nv)
		u := float64(i) / float64(nu-1)
		for j := 0; j < nv; j++ {
			v := float64(j) / float64(nv-1)
			grid[i][j] = posFn(u, v)
		}
	}

	base := uint32(len(b.pos))
	for i := 0; i < nu; i++ {
		u := float64(i) / float64(nu-1)
		i0 := max(0, i-1)
		i1 := min(nu-1, i+1)
		for j := 0; j < nv; j++ {
			v := float64(j) / float64(nv-1)
			j0 := max(0, j-1)
			j1 := min(nv-1, j+1)
			du := mrckcSub(grid[i1][j], grid[i0][j])
			dv := mrckcSub(grid[i][j1], grid[i][j0])
			nrm := mrckcCross(dv, du)
			if flipNormal {
				nrm = mrckcScale(nrm, -1)
			}
			b.addVertex(grid[i][j], mrckcNormalize(nrm), u, v)
		}
	}

	stride := uint32(nv)
	for i := uint32(0); i < uint32(nu-1); i++ {
		for j := uint32(0); j < uint32(nv-1); j++ {
			a := base + i*stride + j
			c := a + 1
			d := a + stride + 1
			e := a + stride
			if flipNormal {
				b.addQuad(a, e, d, c)
			} else {
				b.addQuad(a, c, d, e)
			}
		}
	}
}

// addThickenedGrid builds a closed slab between topFn(u,v) and botFn(u,v) with clean perimeter skirts.
func (b *mrckcMeshBuilder) addThickenedGrid(nu, nv int, topFn, botFn func(u, v float64) math3d.Vec3) {
	b.addGridSurface(nu, nv, topFn, false)
	b.addGridSurface(nu, nv, botFn, true)

	// Stitch 4 edges
	stitchEdge := func(count int, topEdge, botEdge func(k int) math3d.Vec3, flip bool) {
		for k := 0; k < count-1; k++ {
			t0 := topEdge(k)
			t1 := topEdge(k + 1)
			b0 := botEdge(k)
			b1 := botEdge(k + 1)
			nrm := mrckcNormalize(mrckcCross(mrckcSub(t1, t0), mrckcSub(b0, t0)))
			if flip {
				nrm = mrckcScale(nrm, -1)
			}
			u0 := float64(k) / float64(count-1)
			u1 := float64(k+1) / float64(count-1)
			v0 := b.addVertex(t0, nrm, u0, 1)
			v1 := b.addVertex(t1, nrm, u1, 1)
			v2 := b.addVertex(b1, nrm, u1, 0)
			v3 := b.addVertex(b0, nrm, u0, 0)
			if flip {
				b.addQuad(v0, v3, v2, v1)
			} else {
				b.addQuad(v0, v1, v2, v3)
			}
		}
	}

	stitchEdge(nu,
		func(k int) math3d.Vec3 { return topFn(float64(k)/float64(nu-1), 0) },
		func(k int) math3d.Vec3 { return botFn(float64(k)/float64(nu-1), 0) },
		false,
	)
	stitchEdge(nu,
		func(k int) math3d.Vec3 { return topFn(float64(k)/float64(nu-1), 1) },
		func(k int) math3d.Vec3 { return botFn(float64(k)/float64(nu-1), 1) },
		true,
	)
	stitchEdge(nv,
		func(k int) math3d.Vec3 { return topFn(0, float64(k)/float64(nv-1)) },
		func(k int) math3d.Vec3 { return botFn(0, float64(k)/float64(nv-1)) },
		true,
	)
	stitchEdge(nv,
		func(k int) math3d.Vec3 { return topFn(1, float64(k)/float64(nv-1)) },
		func(k int) math3d.Vec3 { return botFn(1, float64(k)/float64(nv-1)) },
		false,
	)
}

// -----------------------------------------------------------------------------
// Shared rocking chair building helpers
// -----------------------------------------------------------------------------

// mrckcRunnerY returns the center height of a circular-arc steam-bent rocker runner at longitudinal z.
// Minimum sits at z = zZero, curving upward cleanly toward front and rear tips.
func mrckcRunnerY(z, zZero, arcRadius, baseY float64) float64 {
	dz := z - zZero
	return baseY + arcRadius - math.Sqrt(math.Max(arcRadius*arcRadius-dz*dz, 0.04))
}

func mrckcAddRunnerPair(b *mrckcMeshBuilder, runnerX, zBack, zFront, zZero, arcRadius, thicknessY, widthX float64, scrollTip bool) {
	const steps = 28
	for _, sign := range []float64{-1, 1} {
		x := sign * runnerX
		pts := make([]math3d.Vec3, steps)
		for i := 0; i < steps; i++ {
			t := float64(i) / float64(steps-1)
			z := zBack + (zFront-zBack)*t
			y := mrckcRunnerY(z, zZero, arcRadius, thicknessY*0.5)
			if scrollTip {
				// Graceful Victorian curl at both tips
				if t < 0.14 {
					k := (0.14 - t) / 0.14
					y += 0.022 * k * k
					z += 0.012 * k * k
				} else if t > 0.86 {
					k := (t - 0.86) / 0.14
					y += 0.026 * k * k
					z -= 0.012 * k * k
				}
			} else {
				// Subtle steam-bent flare at tips
				if t < 0.10 {
					k := (0.10 - t) / 0.10
					y += 0.008 * k * k
				} else if t > 0.90 {
					k := (t - 0.90) / 0.10
					y += 0.010 * k * k
				}
			}
			pts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		b.addSweptTube(
			pts,
			math3d.Vec3{Y: 1},
			func(t float64) float64 {
				// Taper smoothly toward tips
				taper := 1.0 - 0.30*math.Pow(2*t-1, 4)
				return 0.5 * widthX * taper
			},
			func(t float64) float64 {
				taper := 1.0 - 0.35*math.Pow(2*t-1, 4)
				return 0.5 * thicknessY * taper
			},
			10,
			0.45,
			true,
		)
	}
}

// mrckcSpindleProfile returns a classic turned Appalachian wood spindle profile.
func mrckcSpindleProfile(baseR, midR, topR float64) []mrckcLathePt {
	return []mrckcLathePt{
		{0.00, baseR},
		{0.08, baseR * 1.12},
		{0.14, baseR * 0.86},
		{0.24, midR * 0.95},
		{0.42, midR * 1.18},
		{0.50, midR * 1.24},
		{0.58, midR * 1.16},
		{0.78, topR * 0.92},
		{0.88, topR * 1.10},
		{0.94, topR * 0.88},
		{1.00, topR},
	}
}

// mrckcLegProfile returns a turned furniture leg profile with baluster rings.
func mrckcLegProfile(r float64) []mrckcLathePt {
	return []mrckcLathePt{
		{0.00, r * 0.88},
		{0.06, r * 1.05},
		{0.12, r * 0.90},
		{0.22, r * 1.00},
		{0.34, r * 1.18},
		{0.42, r * 1.02},
		{0.50, r * 0.92},
		{0.64, r * 1.14},
		{0.74, r * 1.04},
		{0.84, r * 0.94},
		{0.92, r * 1.10},
		{1.00, r * 1.00},
	}
}

// mrckcAddBlanketOverRail drapes a folded throw blanket over a horizontal or gently arched rail
// defined by railPt(u) for u in [0, 1], hanging down front (+Z) and back (-Z) with cloth folds,
// contrasting woven stripes, and bottom tassels.
func mrckcAddBlanketOverRail(
	mainB, trimB *mrckcMeshBuilder,
	railPt func(u float64) math3d.Vec3,
	frontDrop, backDrop, thickness, wavePhase float64,
	rng *mrckcRNG,
) {
	const (
		nu = 18
		nv = 24
	)
	foldAmp := rng.rangeF(0.005, 0.011)
	foldFreq := rng.rangeF(2.8, 4.2)

	// v in [0, 1]: 0 = bottom of back hang, 0.5 = crest over rail, 1 = bottom of front hang
	surfacePos := func(u, v, offsetSign float64) math3d.Vec3 {
		rp := railPt(u)
		// Soft draping wave increases away from the rail crest
		hangDist := math.Abs(v-0.5) * 2.0 // 0 at crest, 1 at hem
		fold := foldAmp * hangDist * math.Sin(u*math.Pi*foldFreq+wavePhase)
		splay := 0.014 * hangDist * (u - 0.5)

		var dy, dz float64
		if v < 0.5 {
			// Hanging down the back (-Z)
			t := (0.5 - v) * 2.0 // 0 at crest, 1 at back hem
			arc := math.Min(t*4.0, 1.0)
			dz = -0.024*math.Sin(arc*math.Pi*0.5) - 0.030*t + fold*0.7
			dy = 0.018*math.Cos(arc*math.Pi*0.5) - backDrop*math.Pow(t, 1.08)
		} else {
			// Hanging down the front (+Z)
			t := (v - 0.5) * 2.0 // 0 at crest, 1 at front hem
			arc := math.Min(t*4.0, 1.0)
			dz = 0.024*math.Sin(arc*math.Pi*0.5) + 0.036*t + fold
			dy = 0.018*math.Cos(arc*math.Pi*0.5) - frontDrop*math.Pow(t, 1.05)
		}

		// Slight thickness offset outward along crest/hang normal
		nx := 0.0
		ny := (1.0 - hangDist) * thickness * 0.5 * offsetSign
		nz := 0.0
		if v < 0.5 {
			nz = -hangDist * thickness * 0.5 * offsetSign
		} else {
			nz = hangDist * thickness * 0.5 * offsetSign
		}

		return math3d.Vec3{
			X: rp.X + float32(splay+nx),
			Y: rp.Y + float32(dy+ny),
			Z: rp.Z + float32(dz+nz),
		}
	}

	mainB.addThickenedGrid(
		nu, nv,
		func(u, v float64) math3d.Vec3 { return surfacePos(u, v, 1.0) },
		func(u, v float64) math3d.Vec3 { return surfacePos(u, v, -1.0) },
	)

	// Woven accent stripe bands near front & back hems
	for _, vBand := range []float64{0.10, 0.90} {
		pts := make([]math3d.Vec3, nu)
		for i := 0; i < nu; i++ {
			u := float64(i) / float64(nu-1)
			p := surfacePos(u, vBand, 1.35)
			pts[i] = p
		}
		trimB.addSweptTube(
			pts,
			math3d.Vec3{Y: 1},
			func(float64) float64 { return 0.005 },
			func(float64) float64 { return 0.009 },
			6,
			0.5,
			true,
		)
	}

	// Fringe tassels along both front and back bottom hems
	const numTassels = 9
	for _, vHem := range []float64{0.0, 1.0} {
		for k := 0; k < numTassels; k++ {
			u := 0.05 + 0.90*float64(k)/float64(numTassels-1)
			top := surfacePos(u, vHem, 0.0)
			tLen := 0.032 + rng.rangeF(-0.004, 0.005)
			swayX := rng.rangeF(-0.004, 0.004)
			swayZ := rng.rangeF(-0.004, 0.004)
			bot := math3d.Vec3{
				X: top.X + float32(swayX),
				Y: top.Y - float32(tLen),
				Z: top.Z + float32(swayZ),
			}
			trimB.addCylinder(top, bot, 0.0032, 0.0020, 5)
		}
	}
}

// mrckcAddBlanketOverArm drapes a folded throw blanket across an armrest (along Z),
// hanging down the inner and outer X sides.
func mrckcAddBlanketOverArm(
	mainB, trimB *mrckcMeshBuilder,
	armPt func(u float64) math3d.Vec3,
	outerDrop, innerDrop, thickness, wavePhase float64,
	sideSign float64, // -1 for left arm, +1 for right arm
	rng *mrckcRNG,
) {
	const (
		nu = 16
		nv = 22
	)
	foldAmp := rng.rangeF(0.004, 0.009)
	foldFreq := rng.rangeF(2.5, 3.8)

	// v in [0, 1]: 0 = bottom of outer side, 0.5 = top of arm, 1 = bottom of inner side
	surfacePos := func(u, v, offsetSign float64) math3d.Vec3 {
		ap := armPt(u)
		hangDist := math.Abs(v-0.5) * 2.0
		fold := foldAmp * hangDist * math.Sin(u*math.Pi*foldFreq+wavePhase)
		splayZ := 0.012 * hangDist * (u - 0.5)

		var dx, dy float64
		if v < 0.5 {
			// Outer hang (direction = sideSign)
			t := (0.5 - v) * 2.0
			arc := math.Min(t*3.8, 1.0)
			dx = sideSign * (0.030*math.Sin(arc*math.Pi*0.5) + 0.016*t + fold)
			dy = 0.016*math.Cos(arc*math.Pi*0.5) - outerDrop*math.Pow(t, 1.06)
		} else {
			// Inner hang (direction = -sideSign)
			t := (v - 0.5) * 2.0
			arc := math.Min(t*3.8, 1.0)
			dx = -sideSign * (0.028*math.Sin(arc*math.Pi*0.5) + 0.014*t - fold*0.7)
			dy = 0.016*math.Cos(arc*math.Pi*0.5) - innerDrop*math.Pow(t, 1.06)
		}

		ny := (1.0 - hangDist) * thickness * 0.5 * offsetSign
		nx := 0.0
		if v < 0.5 {
			nx = sideSign * hangDist * thickness * 0.5 * offsetSign
		} else {
			nx = -sideSign * hangDist * thickness * 0.5 * offsetSign
		}

		return math3d.Vec3{
			X: ap.X + float32(dx+nx),
			Y: ap.Y + float32(dy+ny),
			Z: ap.Z + float32(splayZ),
		}
	}

	mainB.addThickenedGrid(
		nu, nv,
		func(u, v float64) math3d.Vec3 { return surfacePos(u, v, 1.0) },
		func(u, v float64) math3d.Vec3 { return surfacePos(u, v, -1.0) },
	)

	// Accent hem stripe
	for _, vBand := range []float64{0.10, 0.90} {
		pts := make([]math3d.Vec3, nu)
		for i := 0; i < nu; i++ {
			u := float64(i) / float64(nu-1)
			pts[i] = surfacePos(u, vBand, 1.35)
		}
		trimB.addSweptTube(
			pts,
			math3d.Vec3{Y: 1},
			func(float64) float64 { return 0.0045 },
			func(float64) float64 { return 0.008 },
			6,
			0.5,
			true,
		)
	}

	// Fringe tassels
	const numTassels = 8
	for _, vHem := range []float64{0.0, 1.0} {
		for k := 0; k < numTassels; k++ {
			u := 0.06 + 0.88*float64(k)/float64(numTassels-1)
			top := surfacePos(u, vHem, 0.0)
			tLen := 0.028 + rng.rangeF(-0.003, 0.004)
			bot := math3d.Vec3{
				X: top.X + float32(rng.rangeF(-0.003, 0.003)),
				Y: top.Y - float32(tLen),
				Z: top.Z + float32(rng.rangeF(-0.003, 0.003)),
			}
			trimB.addCylinder(top, bot, 0.003, 0.0018, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Porch — Classic Appalachian spindle-back wooden porch rocker
// -----------------------------------------------------------------------------

func mrckcBuildPorch(pal *mrckcPalette, rng *mrckcRNG, blanket bool) {
	wood := pal.primaryWood
	trim := pal.accentWood
	brass := pal.hardware

	const (
		runnerX   = 0.255
		zBack     = -0.49
		zFront    = 0.45
		zZero     = -0.02
		arcR      = 1.25
		runnerH   = 0.044
		runnerW   = 0.028
		seatY     = 0.435
		frontLegZ = 0.205
		rearLegZ  = -0.215
		seatW     = 0.54
		seatD     = 0.47
	)

	// 1. Twin steam-bent dark oak rocker runners
	mrckcAddRunnerPair(trim, runnerX, zBack, zFront, zZero, arcR, runnerH, runnerW, false)

	// 2. Four turned hickory legs + brass dowels at runner mortises
	frontBotY := mrckcRunnerY(frontLegZ, zZero, arcR, runnerH*0.65)
	rearBotY := mrckcRunnerY(rearLegZ, zZero, arcR, runnerH*0.65)

	for _, sign := range []float64{-1, 1} {
		xRun := sign * runnerX
		xSeatF := sign * (runnerX - 0.012)
		xSeatR := sign * (runnerX - 0.018)

		pF0 := math3d.Vec3{X: float32(xRun), Y: float32(frontBotY), Z: float32(frontLegZ)}
		pF1 := math3d.Vec3{X: float32(xSeatF), Y: float32(seatY - 0.015), Z: float32(frontLegZ - 0.01)}
		wood.addTurnedSegment(pF0, pF1, mrckcLegProfile(0.021), 12, true, true)

		pR0 := math3d.Vec3{X: float32(xRun), Y: float32(rearBotY), Z: float32(rearLegZ)}
		pR1 := math3d.Vec3{X: float32(xSeatR), Y: float32(seatY - 0.015), Z: float32(rearLegZ + 0.005)}
		wood.addTurnedSegment(pR0, pR1, mrckcLegProfile(0.021), 12, true, true)

		// Brass joinery pegs on runner sides
		brass.addCylinder(
			math3d.Vec3{X: float32(xRun - 0.016), Y: float32(frontBotY - 0.006), Z: float32(frontLegZ)},
			math3d.Vec3{X: float32(xRun + 0.016), Y: float32(frontBotY - 0.006), Z: float32(frontLegZ)},
			0.0045, 0.0045, 6,
		)
		brass.addCylinder(
			math3d.Vec3{X: float32(xRun - 0.016), Y: float32(rearBotY - 0.006), Z: float32(rearLegZ)},
			math3d.Vec3{X: float32(xRun + 0.016), Y: float32(rearBotY - 0.006), Z: float32(rearLegZ)},
			0.0045, 0.0045, 6,
		)

		// Side stretchers (double turned spindles per side)
		for _, hFrac := range []float64{0.34, 0.60} {
			syF := frontBotY + (seatY-frontBotY)*hFrac
			syR := rearBotY + (seatY-rearBotY)*hFrac
			sx := sign * (runnerX - 0.008*hFrac)
			wood.addTurnedSegment(
				math3d.Vec3{X: float32(sx), Y: float32(syR), Z: float32(rearLegZ)},
				math3d.Vec3{X: float32(sx), Y: float32(syF), Z: float32(frontLegZ)},
				mrckcSpindleProfile(0.011, 0.013, 0.011), 10, true, true,
			)
		}
	}

	// Front, rear, and central H-stretcher turned spindles
	frontStrY := frontBotY + (seatY-frontBotY)*0.44
	rearStrY := rearBotY + (seatY-rearBotY)*0.40
	wood.addTurnedSegment(
		math3d.Vec3{X: float32(-runnerX + 0.006), Y: float32(frontStrY), Z: float32(frontLegZ - 0.004)},
		math3d.Vec3{X: float32(runnerX - 0.006), Y: float32(frontStrY), Z: float32(frontLegZ - 0.004)},
		mrckcSpindleProfile(0.012, 0.016, 0.012), 10, true, true,
	)
	wood.addTurnedSegment(
		math3d.Vec3{X: float32(-runnerX + 0.008), Y: float32(rearStrY), Z: float32(rearLegZ + 0.002)},
		math3d.Vec3{X: float32(runnerX - 0.008), Y: float32(rearStrY), Z: float32(rearLegZ + 0.002)},
		mrckcSpindleProfile(0.011, 0.014, 0.011), 10, true, true,
	)
	// Center cross-stretcher linking left & right lower side stretchers
	midStrY := 0.5*(frontBotY+rearBotY) + (seatY-0.5*(frontBotY+rearBotY))*0.34
	trim.addTurnedSegment(
		math3d.Vec3{X: float32(-runnerX + 0.005), Y: float32(midStrY), Z: 0},
		math3d.Vec3{X: float32(runnerX - 0.005), Y: float32(midStrY), Z: 0},
		mrckcSpindleProfile(0.010, 0.014, 0.010), 10, true, true,
	)

	// 3. Contoured wooden saddle seat (sculpted thigh scoops + rolled front waterfall)
	seatNoise := rng.rangeF(-0.002, 0.002)
	seatTop := func(u, v float64) math3d.Vec3 {
		// u in [0,1] left->right, v in [0,1] back->front
		// Slight taper narrower at back than front
		halfW := 0.5 * seatW * (0.90 + 0.14*v)
		x := (u*2 - 1) * halfW
		z := -0.5*seatD + v*seatD
		// Slight forward-down rake & sculpted twin thigh scoops
		ux := u*2 - 1 // -1..1
		vz := v*2 - 1 // -1..1
		scoop := -0.016 * math.Exp(-math.Pow((math.Abs(ux)-0.42)/0.34, 2)) * (1.0 - 0.45*vz*vz)
		// Subtle center pommel ridge between thighs
		pommel := 0.007 * math.Exp(-math.Pow(ux/0.22, 2)) * math.Max(0, v-0.2)
		// Rolled waterfall front edge
		waterfall := 0.0
		if v > 0.85 {
			k := (v - 0.85) / 0.15
			waterfall = -0.018 * k * k
		}
		// Slightly raised back lip
		backLift := 0.008 * math.Pow(math.Max(0, 1.0-v*3.0), 2)
		y := seatY + 0.018 + scoop + pommel + waterfall + backLift + seatNoise*math.Sin(u*math.Pi*3)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	seatBot := func(u, v float64) math3d.Vec3 {
		p := seatTop(u, v)
		edgePinch := 1.0 - 0.25*math.Pow(u*2-1, 4)
		thick := 0.032 * edgePinch
		return math3d.Vec3{X: p.X, Y: p.Y - float32(thick), Z: p.Z}
	}
	wood.addThickenedGrid(18, 16, seatTop, seatBot)

	// 4. Tall raked backrest: twin turned stiles, acorn finials, lower rail, arched crest rail, 7 turned spindles
	const (
		backTopY  = 1.10
		backRakeZ = -0.155 // how far back the crest leans from rearLegZ
		stileXBot = 0.225
		stileXTop = 0.265
	)

	stilePt := func(sign, t float64) math3d.Vec3 {
		x := sign * (stileXBot + (stileXTop-stileXBot)*t)
		y := seatY + (backTopY-seatY)*t
		// Subtle backward S-curve for lumbar ergonomics
		z := rearLegZ + backRakeZ*t - 0.018*math.Sin(t*math.Pi)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}

	for _, sign := range []float64{-1, 1} {
		pts := make([]math3d.Vec3, 14)
		for i := range pts {
			pts[i] = stilePt(sign, float64(i)/13.0)
		}
		wood.addSweptTube(
			pts,
			math3d.Vec3{Z: 1},
			func(t float64) float64 { return 0.019 - 0.004*t },
			func(t float64) float64 { return 0.019 - 0.004*t },
			12, 1.0, true,
		)
		// Turned dark oak acorn finial atop each stile
		topP := stilePt(sign, 1.0)
		finTip := math3d.Vec3{X: topP.X, Y: topP.Y + 0.052, Z: topP.Z - 0.012}
		trim.addTurnedSegment(topP, finTip, []mrckcLathePt{
			{0.00, 0.015},
			{0.18, 0.020},
			{0.34, 0.013},
			{0.58, 0.021},
			{0.82, 0.014},
			{1.00, 0.003},
		}, 12, true, true)
	}

	// Crest rail & lower backrest rail (gently arched & cupped backward)
	crestPt := func(u float64) math3d.Vec3 {
		// u in [0, 1] left -> right
		s := u*2 - 1
		x := s * (stileXTop + 0.015)
		archY := 0.036 * (1.0 - s*s)
		cupZ := -0.042 * (1.0 - s*s)
		base := stilePt(1, 0.93)
		return math3d.Vec3{X: float32(x), Y: base.Y + float32(archY), Z: base.Z + float32(cupZ)}
	}
	lowerRailPt := func(u float64) math3d.Vec3 {
		s := u*2 - 1
		x := s * (stileXBot + 0.006)
		cupZ := -0.026 * (1.0 - s*s)
		base := stilePt(1, 0.17)
		return math3d.Vec3{X: float32(x), Y: base.Y, Z: base.Z + float32(cupZ)}
	}

	crestPts := make([]math3d.Vec3, 18)
	lowerPts := make([]math3d.Vec3, 14)
	for i := range crestPts {
		crestPts[i] = crestPt(float64(i) / 17.0)
	}
	for i := range lowerPts {
		lowerPts[i] = lowerRailPt(float64(i) / 13.0)
	}
	trim.addSweptTube(
		crestPts,
		math3d.Vec3{Z: 1},
		func(t float64) float64 {
			// Wider carved crest at center
			s := t*2 - 1
			return 0.042 - 0.012*s*s
		},
		func(float64) float64 { return 0.015 },
		10, 0.42, true,
	)
	wood.addSweptTube(
		lowerPts,
		math3d.Vec3{Z: 1},
		func(float64) float64 { return 0.022 },
		func(float64) float64 { return 0.013 },
		10, 0.45, true,
	)

	// 7 turned vertical back spindles
	const numSpindles = 7
	for k := 0; k < numSpindles; k++ {
		u := 0.11 + 0.78*float64(k)/float64(numSpindles-1)
		pBot := lowerRailPt(u)
		pTop := crestPt(u)
		rVar := 1.0 + rng.rangeF(-0.05, 0.05)
		wood.addTurnedSegment(pBot, pTop, mrckcSpindleProfile(0.0085*rVar, 0.0115*rVar, 0.008*rVar), 10, true, true)
	}

	// 5. Swept flat-paddle armrests + turned front arm supports
	const armY = 0.655
	for _, sign := range []float64{-1, 1} {
		backJoin := stilePt(sign, 0.34)
		armPts := make([]math3d.Vec3, 12)
		for i := range armPts {
			t := float64(i) / 11.0 // 0 at rear stile -> 1 at front scroll
			z := float64(backJoin.Z) + (frontLegZ+0.035-float64(backJoin.Z))*t
			// Flare gently outward toward the hand rest
			x := float64(backJoin.X) + sign*(0.048*math.Pow(t, 0.85)+0.014*math.Sin(t*math.Pi))
			y := float64(backJoin.Y) + (armY-float64(backJoin.Y))*t + 0.010*math.Sin(t*math.Pi)
			armPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		trim.addSweptTube(
			armPts,
			math3d.Vec3{Y: 1},
			func(t float64) float64 {
				// Wider paddle at front
				return 0.024 + 0.018*t*t
			},
			func(float64) float64 { return 0.013 },
			10, 0.40, true,
		)

		// Turned front arm support post from seat to armrest
		armFront := armPts[10]
		seatJoin := math3d.Vec3{X: float32(sign * (runnerX - 0.006)), Y: float32(seatY + 0.006), Z: float32(frontLegZ - 0.025)}
		wood.addTurnedSegment(seatJoin, armFront, mrckcSpindleProfile(0.013, 0.018, 0.013), 12, true, true)

		// Small decorative curved knee bracket under armrest front
		brass.addEllipsoid(
			math3d.Vec3{X: armFront.X, Y: armFront.Y + 0.011, Z: armFront.Z},
			0.005, 0.003, 0.005, 8, 6,
		)
	}

	// 6. Optional draped plaid wool throw blanket over the right side of the crest rail
	if blanket {
		wavePhase := rng.rangeF(0, 2*math.Pi)
		mrckcAddBlanketOverRail(
			pal.blanketMain, pal.blanketTrim,
			func(u float64) math3d.Vec3 {
				// Occupy u in [0.46, 0.94] along the crest rail
				cu := 0.46 + 0.48*u
				p := crestPt(cu)
				return math3d.Vec3{X: p.X, Y: p.Y + 0.024, Z: p.Z}
			},
			0.34, 0.29, 0.012, wavePhase, rng,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Victorian — Dark carved mahogany velvet-tufted parlor rocker
// -----------------------------------------------------------------------------

func mrckcBuildVictorian(pal *mrckcPalette, rng *mrckcRNG, blanket bool) {
	mahog := pal.primaryWood
	carved := pal.accentWood
	brass := pal.hardware
	velvet := pal.cushion
	piping := pal.cushionTrim

	const (
		runnerX   = 0.265
		zBack     = -0.51
		zFront    = 0.47
		zZero     = -0.02
		arcR      = 1.32
		runnerH   = 0.048
		runnerW   = 0.030
		seatY     = 0.420
		frontLegZ = 0.220
		rearLegZ  = -0.225
	)

	// 1. Dark mahogany runners with ornate scroll tips
	mrckcAddRunnerPair(mahog, runnerX, zBack, zFront, zZero, arcR, runnerH, runnerW, true)

	// 2. Cabriole-curved front legs & swept rear legs + ornate scrolled apron
	frontBotY := mrckcRunnerY(frontLegZ, zZero, arcR, runnerH*0.65)
	rearBotY := mrckcRunnerY(rearLegZ, zZero, arcR, runnerH*0.65)

	for _, sign := range []float64{-1, 1} {
		// Cabriole front leg (gentle S-curve)
		fPts := make([]math3d.Vec3, 12)
		for i := range fPts {
			t := float64(i) / 11.0
			x := sign * (runnerX + 0.016*math.Sin(t*math.Pi) - 0.008*t)
			y := frontBotY + (seatY-frontBotY)*t
			z := frontLegZ + 0.026*math.Sin(t*math.Pi*1.15) - 0.010*t
			fPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		mahog.addSweptTube(
			fPts,
			math3d.Vec3{Z: 1},
			func(t float64) float64 { return 0.020 + 0.009*math.Sin(t*math.Pi) },
			func(t float64) float64 { return 0.020 + 0.009*math.Sin(t*math.Pi) },
			12, 0.85, true,
		)

		// Carved rear leg
		rPts := make([]math3d.Vec3, 10)
		for i := range rPts {
			t := float64(i) / 9.0
			x := sign * (runnerX - 0.012*t)
			y := rearBotY + (seatY-rearBotY)*t
			z := rearLegZ - 0.012*math.Sin(t*math.Pi)
			rPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		mahog.addSweptTube(
			rPts,
			math3d.Vec3{Z: 1},
			func(t float64) float64 { return 0.021 + 0.004*t },
			func(t float64) float64 { return 0.021 + 0.004*t },
			12, 0.85, true,
		)

		// Side stretcher with central carved finial ring
		syF := frontBotY + (seatY-frontBotY)*0.36
		syR := rearBotY + (seatY-rearBotY)*0.36
		carved.addTurnedSegment(
			math3d.Vec3{X: float32(sign * runnerX), Y: float32(syR), Z: float32(rearLegZ)},
			math3d.Vec3{X: float32(sign * runnerX), Y: float32(syF), Z: float32(frontLegZ)},
			mrckcSpindleProfile(0.012, 0.017, 0.012), 12, true, true,
		)

		// Side seat apron rails
		mahog.addBox(sign*(runnerX-0.010), seatY-0.015, 0.0, 0.026, 0.056, 0.44)
	}

	// Scalloped front apron rail + central carved walnut medallion crest
	apronPts := make([]math3d.Vec3, 15)
	for i := range apronPts {
		u := float64(i) / 14.0
		s := u*2 - 1
		x := s * (runnerX - 0.008)
		z := frontLegZ + 0.020*(1.0-s*s)
		y := seatY - 0.018 - 0.014*math.Cos(s*math.Pi*0.5)
		apronPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	mahog.addSweptTube(
		apronPts,
		math3d.Vec3{Z: 1},
		func(t float64) float64 {
			s := t*2 - 1
			return 0.032 - 0.008*s*s
		},
		func(float64) float64 { return 0.016 },
		10, 0.45, true,
	)
	// Rear apron & cross-stretcher
	mahog.addBox(0, seatY-0.015, rearLegZ, (runnerX-0.010)*2, 0.052, 0.026)
	carved.addTurnedSegment(
		math3d.Vec3{X: float32(-runnerX + 0.008), Y: float32(0.5*(frontBotY+rearBotY) + 0.13), Z: 0},
		math3d.Vec3{X: float32(runnerX - 0.008), Y: float32(0.5*(frontBotY+rearBotY) + 0.13), Z: 0},
		mrckcSpindleProfile(0.012, 0.019, 0.012), 12, true, true,
	)
	// Carved center rosette on front apron
	carved.addEllipsoid(math3d.Vec3{X: 0, Y: float32(seatY - 0.030), Z: float32(frontLegZ + 0.032)}, 0.038, 0.022, 0.012, 12, 8)
	brass.addEllipsoid(math3d.Vec3{X: 0, Y: float32(seatY - 0.030), Z: float32(frontLegZ + 0.043)}, 0.009, 0.009, 0.006, 8, 6)

	// 3. Plush burgundy velvet tufted seat cushion + gold piping + brass upholstery tacks
	const (
		cushW = 0.51
		cushD = 0.46
		cushH = 0.082
	)
	tuftCenters := [][2]float64{
		{-0.11, -0.07},
		{0.11, -0.07},
		{0.00, 0.04},
		{-0.11, 0.10},
		{0.11, 0.10},
	}
	puffVar := rng.rangeF(0.95, 1.05)

	cushTop := func(u, v float64) math3d.Vec3 {
		su := u*2 - 1 // -1..1
		sv := v*2 - 1 // -1..1
		// Bow-front silhouette
		bow := 1.0 + 0.06*(1.0-su*su)*math.Max(0, sv)
		x := su * 0.5 * cushW
		z := sv * 0.5 * cushD * bow
		// Soft pillow dome
		dome := math.Sqrt(math.Max(0, 1.0-0.78*su*su)) * math.Sqrt(math.Max(0, 1.0-0.78*sv*sv))
		// Diamond-tuft dimples
		dimple := 0.0
		for _, tc := range tuftCenters {
			dx := x - tc[0]
			dz := z - tc[1]
			d2 := dx*dx + dz*dz
			dimple += 0.016 * math.Exp(-d2/0.0022)
		}
		y := seatY + 0.012 + cushH*puffVar*(0.32+0.68*dome) - dimple
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	cushBot := func(u, v float64) math3d.Vec3 {
		p := cushTop(u, v)
		return math3d.Vec3{X: p.X, Y: float32(seatY + 0.004), Z: p.Z}
	}
	velvet.addThickenedGrid(20, 18, cushTop, cushBot)

	// Tuft buttons in dimples
	for _, tc := range tuftCenters {
		u := tc[0]/cushW + 0.5
		v := tc[1]/cushD + 0.5
		p := cushTop(u, v)
		piping.addEllipsoid(math3d.Vec3{X: p.X, Y: p.Y + 0.003, Z: p.Z}, 0.009, 0.005, 0.009, 8, 6)
	}

	// Perimeter gold cord piping around cushion base
	const pipeSegs = 40
	pipePts := make([]math3d.Vec3, pipeSegs+1)
	for i := 0; i <= pipeSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(pipeSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx := mrckcSignedPow(ca, 0.45)
		sz := mrckcSignedPow(sa, 0.45)
		x := sx * 0.5 * cushW
		z := sz * 0.5 * cushD * (1.0 + 0.05*(1.0-sx*sx)*math.Max(0, sz))
		pipePts[i] = math3d.Vec3{X: float32(x), Y: float32(seatY + 0.022), Z: float32(z)}
	}
	piping.addSweptTube(
		pipePts,
		math3d.Vec3{Y: 1},
		func(float64) float64 { return 0.007 },
		func(float64) float64 { return 0.007 },
		6, 1.0, false,
	)

	// Row of brass upholstery tacks along front & side seat rails
	for k := 0; k < 11; k++ {
		u := float64(k) / 10.0
		s := u*2 - 1
		x := s * (runnerX - 0.03)
		z := frontLegZ + 0.018*(1.0-s*s) + 0.014
		brass.addEllipsoid(math3d.Vec3{X: float32(x), Y: float32(seatY + 0.002), Z: float32(z)}, 0.0055, 0.0055, 0.004, 6, 5)
	}

	// 4. Tall carved mahogany medallion backrest (oval frame + shell crown + velvet tufted oval)
	const (
		backBaseY   = 0.46
		backTopY    = 1.12
		backCenterY = 0.785
		ovalRX      = 0.225
		ovalRY      = 0.285
	)
	// Rake function: leans back smoothly with height
	backZAtY := func(y float64) float64 {
		t := (y - seatY) / (backTopY - seatY)
		return rearLegZ - 0.165*t - 0.022*math.Sin(t*math.Pi)
	}

	// Twin carved rear stiles rising from rear legs into the oval frame
	for _, sign := range []float64{-1, 1} {
		pts := make([]math3d.Vec3, 12)
		for i := range pts {
			t := float64(i) / 11.0
			y := seatY + (0.76-seatY)*t
			x := sign * (runnerX - 0.015 - 0.028*math.Sin(t*math.Pi*0.7))
			z := backZAtY(y)
			pts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		mahog.addSweptTube(
			pts,
			math3d.Vec3{Z: 1},
			func(t float64) float64 { return 0.021 - 0.003*t },
			func(t float64) float64 { return 0.021 - 0.003*t },
			10, 0.6, true,
		)
	}

	// Outer carved mahogany oval medallion hoop
	const ovalSegs = 40
	ovalPts := make([]math3d.Vec3, ovalSegs+1)
	for i := 0; i <= ovalSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ovalSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		x := ovalRX * ca
		y := backCenterY + ovalRY*sa
		// Cup slightly backward at center
		z := backZAtY(y) - 0.022*(1.0-ca*ca)
		ovalPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	mahog.addSweptTube(
		ovalPts,
		math3d.Vec3{Z: 1},
		func(float64) float64 { return 0.024 },
		func(float64) float64 { return 0.020 },
		10, 0.55, false,
	)

	// Carved walnut Victorian crest crown at top of oval
	crownY := backCenterY + ovalRY + 0.028
	crownZ := backZAtY(crownY) - 0.020
	carved.addEllipsoid(math3d.Vec3{X: 0, Y: float32(crownY), Z: float32(crownZ)}, 0.088, 0.042, 0.022, 14, 10)
	carved.addEllipsoid(math3d.Vec3{X: 0, Y: float32(crownY + 0.030), Z: float32(crownZ - 0.004)}, 0.036, 0.026, 0.018, 10, 8)
	for _, sign := range []float64{-1, 1} {
		carved.addEllipsoid(math3d.Vec3{X: float32(sign * 0.072), Y: float32(crownY - 0.012), Z: float32(crownZ + 0.004)}, 0.038, 0.022, 0.018, 10, 8)
	}

	// Tufted burgundy velvet oval backrest cushion
	backTufts := [][2]float64{
		{0, 0},
		{-0.075, 0.09},
		{0.075, 0.09},
		{-0.075, -0.09},
		{0.075, -0.09},
	}
	medFront := func(u, v float64) math3d.Vec3 {
		// Polar-like mapping mapped to oval via square-to-disk
		su := u*2 - 1
		sv := v*2 - 1
		// Elliptical disk coordinates
		dx := su * math.Sqrt(math.Max(0, 1.0-0.5*sv*sv))
		dy := sv * math.Sqrt(math.Max(0, 1.0-0.5*su*su))
		x := dx * (ovalRX - 0.012)
		y := backCenterY + dy*(ovalRY-0.012)
		r2 := dx*dx + dy*dy
		puff := 0.044 * puffVar * math.Sqrt(math.Max(0, 1.0-0.92*r2))
		dimple := 0.0
		for _, bt := range backTufts {
			ddx := x - bt[0]
			ddy := (y - backCenterY) - bt[1]
			dimple += 0.014 * math.Exp(-(ddx*ddx+ddy*ddy)/0.0020)
		}
		z := backZAtY(y) - 0.020*(1.0-dx*dx) + puff - dimple
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	medBack := func(u, v float64) math3d.Vec3 {
		p := medFront(u, v)
		return math3d.Vec3{X: p.X, Y: p.Y, Z: p.Z - 0.032}
	}
	velvet.addThickenedGrid(18, 18, medFront, medBack)

	// Tuft buttons on backrest medallion
	for _, bt := range backTufts {
		y := backCenterY + bt[1]
		z := backZAtY(y) - 0.018 + 0.024
		piping.addEllipsoid(math3d.Vec3{X: float32(bt[0]), Y: float32(y), Z: float32(z)}, 0.0085, 0.0085, 0.005, 8, 6)
	}

	// 5. Swan-neck S-curved mahogany armrests with padded burgundy velvet arm pads
	var leftArmCurve []math3d.Vec3
	for _, sign := range []float64{-1, 1} {
		armPts := make([]math3d.Vec3, 14)
		for i := range armPts {
			t := float64(i) / 13.0 // 0 at rear frame -> 1 at front scroll
			y := 0.655 + 0.022*math.Sin(t*math.Pi) - 0.035*math.Pow(t, 3)
			z := backZAtY(0.655) + (frontLegZ-0.01-backZAtY(0.655))*t
			x := sign * (0.240 + 0.068*math.Sin(t*math.Pi*0.75) + 0.020*t)
			armPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		if sign < 0 {
			leftArmCurve = armPts
		}
		mahog.addSweptTube(
			armPts,
			math3d.Vec3{Y: 1},
			func(t float64) float64 { return 0.022 + 0.008*math.Sin(t*math.Pi) },
			func(float64) float64 { return 0.015 },
			10, 0.55, true,
		)

		// Curved S-scroll front arm support from side rail up to armrest front
		supPts := make([]math3d.Vec3, 10)
		pBot := math3d.Vec3{X: float32(sign * (runnerX - 0.006)), Y: float32(seatY + 0.010), Z: float32(frontLegZ - 0.055)}
		pTop := armPts[12]
		for i := range supPts {
			t := float64(i) / 9.0
			x := float64(pBot.X) + (float64(pTop.X)-float64(pBot.X))*t
			y := float64(pBot.Y) + (float64(pTop.Y)-float64(pBot.Y))*t
			z := float64(pBot.Z) + (float64(pTop.Z)-float64(pBot.Z))*t + 0.032*math.Sin(t*math.Pi)
			supPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		carved.addSweptTube(
			supPts,
			math3d.Vec3{Z: 1},
			func(float64) float64 { return 0.016 },
			func(float64) float64 { return 0.014 },
			10, 0.65, true,
		)

		// Padded burgundy velvet arm pad centered along the armrest
		padPts := make([]math3d.Vec3, 8)
		for i := range padPts {
			src := armPts[2+i]
			padPts[i] = math3d.Vec3{X: src.X, Y: src.Y + 0.016, Z: src.Z}
		}
		velvet.addSweptTube(
			padPts,
			math3d.Vec3{Y: 1},
			func(t float64) float64 { return 0.027 * (0.72 + 0.28*math.Sin(t*math.Pi)) },
			func(t float64) float64 { return 0.014 * (0.72 + 0.28*math.Sin(t*math.Pi)) },
			10, 0.75, true,
		)
	}

	// 6. Optional folded knitted parlor shawl draped over left armrest
	if blanket && len(leftArmCurve) >= 12 {
		wavePhase := rng.rangeF(0, 2*math.Pi)
		mrckcAddBlanketOverArm(
			pal.blanketMain, pal.blanketTrim,
			func(u float64) math3d.Vec3 {
				idxF := 3.0 + u*7.0
				i0 := int(idxF)
				if i0 >= len(leftArmCurve)-1 {
					i0 = len(leftArmCurve) - 2
				}
				frac := float32(idxF - float64(i0))
				p0, p1 := leftArmCurve[i0], leftArmCurve[i0+1]
				return math3d.Vec3{
					X: p0.X + (p1.X-p0.X)*frac,
					Y: p0.Y + (p1.Y-p0.Y)*frac + 0.022,
					Z: p0.Z + (p1.Z-p0.Z)*frac,
				}
			},
			0.26, 0.19, 0.010, wavePhase, -1.0, rng,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Wicker — Honey-rattan woven veranda/conservatory rocking chair
// -----------------------------------------------------------------------------

func mrckcBuildWicker(pal *mrckcPalette, rng *mrckcRNG, blanket bool) {
	rattan := pal.primaryWood
	wicker := pal.accentWood
	bind := pal.hardware
	linen := pal.cushion
	piping := pal.cushionTrim

	const (
		runnerX   = 0.270
		zBack     = -0.50
		zFront    = 0.46
		zZero     = -0.02
		arcR      = 1.28
		runnerH   = 0.038
		runnerW   = 0.032
		seatY     = 0.415
		frontLegZ = 0.215
		rearLegZ  = -0.215
	)

	// 1. Bentwood honey-rattan twin runners
	mrckcAddRunnerPair(rattan, runnerX, zBack, zFront, zZero, arcR, runnerH, runnerW, false)

	// 2. Bentwood rattan leg arches, X-braces, and dark cane lashings
	frontBotY := mrckcRunnerY(frontLegZ, zZero, arcR, runnerH*0.65)
	rearBotY := mrckcRunnerY(rearLegZ, zZero, arcR, runnerH*0.65)

	for _, sign := range []float64{-1, 1} {
		xRun := sign * runnerX
		// Continuous bentwood side leg arch from front runner -> seat -> rear runner
		pF0 := math3d.Vec3{X: float32(xRun), Y: float32(frontBotY), Z: float32(frontLegZ)}
		pF1 := math3d.Vec3{X: float32(xRun), Y: float32(seatY), Z: float32(frontLegZ - 0.015)}
		pR0 := math3d.Vec3{X: float32(xRun), Y: float32(rearBotY), Z: float32(rearLegZ)}
		pR1 := math3d.Vec3{X: float32(xRun), Y: float32(seatY), Z: float32(rearLegZ + 0.015)}

		rattan.addCylinder(pF0, pF1, 0.018, 0.018, 10)
		rattan.addCylinder(pR0, pR1, 0.018, 0.018, 10)

		// Curved bentwood under-seat side arch
		archPts := make([]math3d.Vec3, 12)
		for i := range archPts {
			t := float64(i) / 11.0
			z := rearLegZ + (frontLegZ-rearLegZ)*t
			y := frontBotY + 0.08 + 0.21*math.Sin(t*math.Pi)
			archPts[i] = math3d.Vec3{X: float32(xRun), Y: float32(y), Z: float32(z)}
		}
		rattan.addSweptTube(
			archPts,
			math3d.Vec3{X: float32(sign)},
			func(float64) float64 { return 0.013 },
			func(float64) float64 { return 0.013 },
			8, 1.0, true,
		)

		// Dark cane joint bindings at runner junctions & seat junctions
		for _, jp := range []math3d.Vec3{pF0, pR0, pF1, pR1} {
			bind.addEllipsoid(jp, 0.023, 0.018, 0.023, 8, 6)
		}
	}

	// Front & rear bentwood crossbars + diagonal X-brace stretchers
	midY := 0.5*(frontBotY+rearBotY) + 0.14
	rattan.addCylinder(
		math3d.Vec3{X: float32(-runnerX), Y: float32(midY), Z: float32(frontLegZ - 0.01)},
		math3d.Vec3{X: float32(runnerX), Y: float32(midY), Z: float32(frontLegZ - 0.01)},
		0.014, 0.014, 8,
	)
	rattan.addCylinder(
		math3d.Vec3{X: float32(-runnerX), Y: float32(midY), Z: float32(rearLegZ + 0.01)},
		math3d.Vec3{X: float32(runnerX), Y: float32(midY), Z: float32(rearLegZ + 0.01)},
		0.014, 0.014, 8,
	)
	// X-brace diagonals
	rattan.addCylinder(
		math3d.Vec3{X: float32(-runnerX + 0.02), Y: float32(midY), Z: float32(rearLegZ + 0.02)},
		math3d.Vec3{X: float32(runnerX - 0.02), Y: float32(midY), Z: float32(frontLegZ - 0.02)},
		0.011, 0.011, 8,
	)
	rattan.addCylinder(
		math3d.Vec3{X: float32(runnerX - 0.02), Y: float32(midY), Z: float32(rearLegZ + 0.02)},
		math3d.Vec3{X: float32(-runnerX + 0.02), Y: float32(midY), Z: float32(frontLegZ - 0.02)},
		0.011, 0.011, 8,
	)
	bind.addEllipsoid(math3d.Vec3{X: 0, Y: float32(midY), Z: 0}, 0.020, 0.016, 0.020, 8, 6)

	// 3. Woven wicker seat deck & braided apron skirt
	wicker.addBox(0, seatY-0.012, 0.0, 0.54, 0.036, 0.45)
	// Braided wicker perimeter skirt around seat deck
	const skirtSegs = 36
	skirtPts := make([]math3d.Vec3, skirtSegs+1)
	for i := 0; i <= skirtSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(skirtSegs)
		sx := mrckcSignedPow(math.Cos(ang), 0.35)
		sz := mrckcSignedPow(math.Sin(ang), 0.35)
		skirtPts[i] = math3d.Vec3{
			X: float32(sx * 0.278),
			Y: float32(seatY - 0.018),
			Z: float32(sz * 0.232),
		}
	}
	wicker.addSweptTube(
		skirtPts,
		math3d.Vec3{Y: 1},
		func(float64) float64 { return 0.016 },
		func(float64) float64 { return 0.026 },
		8, 0.65, false,
	)

	// 4. Plush cream linen seat cushion with boxed corners & taupe piping
	const (
		cushW = 0.51
		cushD = 0.44
		cushH = 0.072
	)
	puffVar := rng.rangeF(0.95, 1.05)
	cushTop := func(u, v float64) math3d.Vec3 {
		su := u*2 - 1
		sv := v*2 - 1
		x := su * 0.5 * cushW
		z := sv * 0.5 * cushD
		crown := math.Sqrt(math.Max(0, 1.0-0.65*su*su)) * math.Sqrt(math.Max(0, 1.0-0.65*sv*sv))
		y := seatY + 0.008 + cushH*puffVar*(0.42+0.58*crown)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	cushBot := func(u, v float64) math3d.Vec3 {
		p := cushTop(u, v)
		return math3d.Vec3{X: p.X, Y: float32(seatY + 0.006), Z: p.Z}
	}
	linen.addThickenedGrid(16, 14, cushTop, cushBot)

	// Piping around upper and lower edge of cream cushion
	for _, py := range []float64{seatY + 0.016, seatY + 0.056} {
		pPts := make([]math3d.Vec3, skirtSegs+1)
		for i := 0; i <= skirtSegs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(skirtSegs)
			sx := mrckcSignedPow(math.Cos(ang), 0.38)
			sz := mrckcSignedPow(math.Sin(ang), 0.38)
			pPts[i] = math3d.Vec3{X: float32(sx * 0.5 * cushW), Y: float32(py), Z: float32(sz * 0.5 * cushD)}
		}
		piping.addSweptTube(
			pPts,
			math3d.Vec3{Y: 1},
			func(float64) float64 { return 0.006 },
			func(float64) float64 { return 0.006 },
			6, 1.0, false,
		)
	}

	// 5. Flared fan-weave conservatory backrest (wide peacock-fan silhouette)
	const (
		fanBaseY = 0.43
		fanTopY  = 1.07
		fanBaseW = 0.255
		fanTopW  = 0.365
	)
	// Backrest rake and gentle concave cup
	fanSurface := func(ang, r float64) math3d.Vec3 {
		// ang in [-1, 1] left -> right, r in [0, 1] base -> outer rim
		halfSpan := fanBaseW + (fanTopW-fanBaseW)*math.Pow(r, 0.85)
		x := ang * halfSpan
		// Arch height peaks at center (ang=0)
		archH := (fanTopY - fanBaseY) * (0.78 + 0.22*math.Cos(ang*math.Pi*0.5))
		y := fanBaseY + r*archH
		// Backward rake + gentle ergonomic cup
		z := rearLegZ - 0.17*r - 0.045*(1.0-ang*ang)*(0.35+0.65*r)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}

	// Outer braided bentwood fan hoop
	const rimSegs = 32
	rimPts := make([]math3d.Vec3, rimSegs)
	for i := 0; i < rimSegs; i++ {
		t := float64(i) / float64(rimSegs-1) // 0=left base -> 0.5=top center -> 1=right base
		var ang, r float64
		if t < 0.25 {
			ang = -1.0
			r = t / 0.25
		} else if t <= 0.75 {
			ang = -1.0 + 2.0*(t-0.25)/0.50
			r = 1.0
		} else {
			ang = 1.0
			r = (1.0 - t) / 0.25
		}
		rimPts[i] = fanSurface(ang, r)
	}
	rattan.addSweptTube(
		rimPts,
		math3d.Vec3{Z: 1},
		func(float64) float64 { return 0.022 },
		func(float64) float64 { return 0.020 },
		10, 0.85, true,
	)

	// Woven wicker fan panel backing (lower 72% solid weave, upper 28% open radial fan lattice)
	wicker.addThickenedGrid(
		20, 14,
		func(u, v float64) math3d.Vec3 {
			ang := u*2 - 1
			r := 0.04 + 0.70*v
			p := fanSurface(ang, r)
			return math3d.Vec3{X: p.X, Y: p.Y, Z: p.Z + 0.008}
		},
		func(u, v float64) math3d.Vec3 {
			ang := u*2 - 1
			r := 0.04 + 0.70*v
			p := fanSurface(ang, r)
			return math3d.Vec3{X: p.X, Y: p.Y, Z: p.Z - 0.008}
		},
	)

	// 11 radial fanned rattan ribs from seat base to outer fan hoop
	const numRibs = 11
	for k := 0; k < numRibs; k++ {
		ang := -0.92 + 1.84*float64(k)/float64(numRibs-1)
		ribPts := make([]math3d.Vec3, 10)
		for i := range ribPts {
			r := float64(i) / 9.0
			ribPts[i] = fanSurface(ang, r)
		}
		rRad := 0.0085 + rng.rangeF(-0.0006, 0.0006)
		rattan.addSweptTube(
			ribPts,
			math3d.Vec3{Z: 1},
			func(float64) float64 { return rRad },
			func(float64) float64 { return rRad },
			6, 1.0, true,
		)
	}

	// Concentric woven wicker cross-arcs across the open upper fan lattice
	for _, rBand := range []float64{0.76, 0.86, 0.94} {
		arcPts := make([]math3d.Vec3, 18)
		for i := range arcPts {
			ang := -0.98 + 1.96*float64(i)/17.0
			arcPts[i] = fanSurface(ang, rBand)
		}
		wicker.addSweptTube(
			arcPts,
			math3d.Vec3{Z: 1},
			func(float64) float64 { return 0.0075 },
			func(float64) float64 { return 0.0075 },
			6, 1.0, true,
		)
	}

	// Small cream lumbar pillow tucked at base of backrest
	linen.addEllipsoid(
		math3d.Vec3{X: 0, Y: float32(seatY + 0.145), Z: float32(rearLegZ + 0.045)},
		0.195, 0.092, 0.058, 14, 10,
	)

	// 6. Rolled braided-wicker armrests curving seamlessly from front legs to backrest
	var rightArmCurve []math3d.Vec3
	for _, sign := range []float64{-1, 1} {
		armPts := make([]math3d.Vec3, 16)
		for i := range armPts {
			t := float64(i) / 15.0 // 0 at backrest -> 1 at front rolled curl
			backP := fanSurface(sign*0.95, 0.36)
			z := float64(backP.Z) + (frontLegZ+0.025-float64(backP.Z))*t
			// Flared rolled veranda arm
			x := float64(backP.X) + sign*(0.068*math.Sin(t*math.Pi*0.72)+0.032*t)
			y := float64(backP.Y) - 0.015*t + 0.022*math.Sin(t*math.Pi)
			if t > 0.85 {
				k := (t - 0.85) / 0.15
				y -= 0.038 * k * k
			}
			armPts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
		if sign > 0 {
			rightArmCurve = armPts
		}
		// Thick rolled braided wicker arm
		wicker.addSweptTube(
			armPts,
			math3d.Vec3{Y: 1},
			func(t float64) float64 { return 0.030 + 0.006*math.Sin(t*math.Pi) },
			func(t float64) float64 { return 0.026 + 0.005*math.Sin(t*math.Pi) },
			10, 0.85, true,
		)

		// Woven side panel ribs connecting armrest down to seat rail
		for k := 0; k < 5; k++ {
			idx := 2 + k*2
			topP := armPts[idx]
			botP := math3d.Vec3{X: float32(sign * runnerX), Y: float32(seatY - 0.005), Z: topP.Z}
			rattan.addCylinder(botP, topP, 0.009, 0.009, 6)
		}
		// Cane binding collars at front arm scroll
		bind.addEllipsoid(armPts[13], 0.032, 0.028, 0.014, 8, 6)
	}

	// 7. Optional sage-green knitted veranda throw draped over the right braided armrest
	if blanket && len(rightArmCurve) >= 13 {
		wavePhase := rng.rangeF(0, 2*math.Pi)
		mrckcAddBlanketOverArm(
			pal.blanketMain, pal.blanketTrim,
			func(u float64) math3d.Vec3 {
				idxF := 3.0 + u*8.0
				i0 := int(idxF)
				if i0 >= len(rightArmCurve)-1 {
					i0 = len(rightArmCurve) - 2
				}
				frac := float32(idxF - float64(i0))
				p0, p1 := rightArmCurve[i0], rightArmCurve[i0+1]
				return math3d.Vec3{
					X: p0.X + (p1.X-p0.X)*frac,
					Y: p0.Y + (p1.Y-p0.Y)*frac + 0.024,
					Z: p0.Z + (p1.Z-p0.Z)*frac,
				}
			},
			0.27, 0.19, 0.011, wavePhase, 1.0, rng,
		)
	}
}

// -----------------------------------------------------------------------------
// Build pipeline, tilt, scaling, grounding, and GLB export
// -----------------------------------------------------------------------------

func mrckcBuild(opts mrckcOptions) (*scenemodel.Built, mrckcReport, error) {
	defW, defD, defH := mrckcDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := mrckcNewRNG(opts.Seed)
	pal := mrckcNewPalette(opts.Style)

	switch opts.Style {
	case "porch":
		mrckcBuildPorch(pal, rng, opts.Blanket)
	case "victorian":
		mrckcBuildVictorian(pal, rng, opts.Blanket)
	case "wicker":
		mrckcBuildWicker(pal, rng, opts.Blanket)
	default:
		return nil, mrckcReport{}, fmt.Errorf("gen mesh rockingchair: unknown style %q", opts.Style)
	}

	// Step 1: Compute raw upright bounds to scale cleanly to (targetW, targetH, targetD).
	rawMin, rawMax := mrckcPaletteBounds(pal)
	rawW := math.Max(rawMax[0]-rawMin[0], 1e-4)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-4)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-4)

	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	for _, sl := range pal.slots {
		b := sl.builder
		for i := range b.pos {
			p := b.pos[i]
			b.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := b.nrm[i]
			b.nrm[i] = mrckcNormalize(math3d.Vec3{
				X: float32(float64(n.X) / sx),
				Y: float32(float64(n.Y) / sy),
				Z: float32(float64(n.Z) / sz),
			})
		}
	}

	// Step 2: Apply rocking pitch angle (-tilt) around X axis, then re-ground cleanly at Y = 0.
	// Positive tilt pitches the backrest backward (front runner rises, rear runner lowers).
	if math.Abs(opts.Tilt) > 1e-9 {
		rad := -opts.Tilt * math.Pi / 180.0
		cosA := math.Cos(rad)
		sinA := math.Sin(rad)
		for _, sl := range pal.slots {
			b := sl.builder
			for i := range b.pos {
				p := b.pos[i]
				py, pz := float64(p.Y), float64(p.Z)
				b.pos[i] = math3d.Vec3{
					X: p.X,
					Y: float32(py*cosA - pz*sinA),
					Z: float32(py*sinA + pz*cosA),
				}
				n := b.nrm[i]
				ny, nz := float64(n.Y), float64(n.Z)
				b.nrm[i] = mrckcNormalize(math3d.Vec3{
					X: n.X,
					Y: float32(ny*cosA - nz*sinA),
					Z: float32(ny*sinA + nz*cosA),
				})
			}
		}

		// Re-ground Y=0 and re-center Z after pitching
		tMin, tMax := mrckcPaletteBounds(pal)
		shiftY := tMin[1]
		shiftZ := 0.5 * (tMin[2] + tMax[2])
		for _, sl := range pal.slots {
			b := sl.builder
			for i := range b.pos {
				b.pos[i].Y -= float32(shiftY)
				b.pos[i].Z -= float32(shiftZ)
			}
		}
	}

	// Step 3: Assemble scenemodel parts and final bounds.
	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range pal.slots {
		if sl.builder.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.spec.name,
				BaseColor:   sl.spec.color,
				Roughness:   float32(sl.spec.roughness),
				Metallic:    float32(sl.spec.metallic),
				DoubleSided: sl.spec.doubleSided,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mrckcCleanZero(bMin[axis])
		bMax[axis] = mrckcCleanZero(bMax[axis])
	}

	nodeName := "rockingchair_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mrckcReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mrckcReport{
		Style:     opts.Style,
		Width:     targetW,
		Depth:     targetD,
		Height:    targetH,
		Tilt:      mrckcCleanZero(opts.Tilt),
		Blanket:   opts.Blanket,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mrckcPaletteBounds(pal *mrckcPalette) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range pal.slots {
		for _, p := range sl.builder.pos {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
	}
	return bMin, bMax
}

func mrckcWriteGLB(outPath string, opts mrckcOptions) (mrckcReport, error) {
	built, rep, err := mrckcBuild(opts)
	if err != nil {
		return mrckcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrckcReport{}, fmt.Errorf("gen mesh rockingchair: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrckcReport{}, err
	}
	if err := mrckcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrckcReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mrckcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrockingchair-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// -----------------------------------------------------------------------------
// Vector math helpers
// -----------------------------------------------------------------------------

func mrckcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mrckcAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mrckcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mrckcScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mrckcDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mrckcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrckcLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mrckcNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mrckcLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
