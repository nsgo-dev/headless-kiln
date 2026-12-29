package meshpu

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mplptDefaultStyle = "cathedral"
	mplptDefaultSeed  = int64(1)
	mplptMinDim       = 0.25
	mplptMaxDim       = 20.0
)

var MeshpulpitCommand = &clikit.Command{
	Name:    "meshpulpit",
	Summary: "Generate procedural cathedral oak pulpit, gothic stone lectern pulpit, and mahogany courtroom rostrum GLBs",
	Define:  mplptDefine,
}

type mplptOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Book   bool
	Lit    bool
	Seed   int64
}

type mplptReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Book        bool       `json:"book"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mplptResult struct {
	clikit.Result
	mplptReport
}

func mplptDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "gothic":
		return 1.85, 1.75, 2.45
	case "rostrum":
		return 1.70, 1.35, 1.75
	default: // cathedral
		return 2.10, 1.95, 3.85
	}
}

func mplptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		book    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplptDefaultStyle, "pulpit `style`: cathedral, gothic, or rostrum; kiln gen mesh podium makes lecterns and award podiums")
	fs.Float64Var(&width, "width", 0, "overall pulpit `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall pulpit `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall pulpit `height` in meters (0 uses style default)")
	fs.BoolVar(&book, "book", true, "include open illuminated manuscript or tome resting on the reading desk")
	fs.BoolVar(&lit, "lit", true, "include flanking brass reading lamps or wax candle sconces")
	fs.Int64Var(&seed, "seed", mplptDefaultSeed, "deterministic PRNG `seed` for organic ornament and candle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pulpit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pulpit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "cathedral", "gothic", "rostrum":
		default:
			return clikit.Usagef("-style must be cathedral, gothic, or rostrum, got %q", style)
		}

		if err := mplptValidateDim("width", width); err != nil {
			return err
		}
		if err := mplptValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mplptValidateDim("height", height); err != nil {
			return err
		}

		opts := mplptOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Book:   book,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mplptWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplptResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpulpit"},
			mplptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, book=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Book, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplptValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mplptMinDim || v > mplptMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mplptMinDim, mplptMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mplptRNG struct {
	state uint64
}

func mplptNewRNG(seed int64) *mplptRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mplptRNG{state: s}
}

func (r *mplptRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mplptRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mplptRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material definitions
// -----------------------------------------------------------------------------

type mplptMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mplptSlot struct {
	spec    mplptMatSpec
	builder *mplptMeshBuilder
}

type mplptPalette struct {
	wood      *mplptMeshBuilder
	stone     *mplptMeshBuilder
	trim      *mplptMeshBuilder
	velvet    *mplptMeshBuilder
	leather   *mplptMeshBuilder
	parchment *mplptMeshBuilder
	wax       *mplptMeshBuilder
	glow      *mplptMeshBuilder
	slots     []mplptSlot
}

func mplptNewPalette(style string) *mplptPalette {
	p := &mplptPalette{
		wood:      &mplptMeshBuilder{},
		stone:     &mplptMeshBuilder{},
		trim:      &mplptMeshBuilder{},
		velvet:    &mplptMeshBuilder{},
		leather:   &mplptMeshBuilder{},
		parchment: &mplptMeshBuilder{},
		wax:       &mplptMeshBuilder{},
		glow:      &mplptMeshBuilder{},
	}

	woodSpec := mplptMatSpec{
		name:      "carved_oak",
		color:     math3d.Vec4{X: 0.24, Y: 0.145, Z: 0.082, W: 1},
		roughness: 0.52,
		metallic:  0.04,
	}
	stoneSpec := mplptMatSpec{
		name:      "cathedral_limestone",
		color:     math3d.Vec4{X: 0.66, Y: 0.63, Z: 0.57, W: 1},
		roughness: 0.84,
		metallic:  0.0,
	}
	trimSpec := mplptMatSpec{
		name:      "gilded_brass",
		color:     math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.28, W: 1},
		roughness: 0.28,
		metallic:  0.90,
	}
	velvetSpec := mplptMatSpec{
		name:      "crimson_velvet",
		color:     math3d.Vec4{X: 0.44, Y: 0.065, Z: 0.085, W: 1},
		roughness: 0.88,
		metallic:  0.0,
	}
	waxSpec := mplptMatSpec{
		name:      "beeswax_ivory",
		color:     math3d.Vec4{X: 0.91, Y: 0.86, Z: 0.72, W: 1},
		roughness: 0.42,
		metallic:  0.0,
	}
	glowSpec := mplptMatSpec{
		name:      "candle_flame_glow",
		color:     math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.42, W: 1},
		roughness: 0.20,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: 3.4, Y: 1.9, Z: 0.45},
	}

	switch style {
	case "gothic":
		woodSpec = mplptMatSpec{
			name:      "aged_walnut",
			color:     math3d.Vec4{X: 0.20, Y: 0.13, Z: 0.085, W: 1},
			roughness: 0.64,
			metallic:  0.02,
		}
		stoneSpec = mplptMatSpec{
			name:      "chiseled_limestone",
			color:     math3d.Vec4{X: 0.58, Y: 0.56, Z: 0.52, W: 1},
			roughness: 0.88,
			metallic:  0.0,
		}
		trimSpec = mplptMatSpec{
			name:      "forged_iron",
			color:     math3d.Vec4{X: 0.14, Y: 0.145, Z: 0.155, W: 1},
			roughness: 0.52,
			metallic:  0.84,
		}
		velvetSpec = mplptMatSpec{
			name:      "monastery_cloth",
			color:     math3d.Vec4{X: 0.34, Y: 0.075, Z: 0.095, W: 1},
			roughness: 0.90,
			metallic:  0.0,
		}
	case "rostrum":
		woodSpec = mplptMatSpec{
			name:      "polished_mahogany",
			color:     math3d.Vec4{X: 0.26, Y: 0.095, Z: 0.062, W: 1},
			roughness: 0.34,
			metallic:  0.06,
		}
		stoneSpec = mplptMatSpec{
			name:      "dark_marble",
			color:     math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.20, W: 1},
			roughness: 0.26,
			metallic:  0.05,
		}
		trimSpec = mplptMatSpec{
			name:      "polished_brass",
			color:     math3d.Vec4{X: 0.86, Y: 0.71, Z: 0.32, W: 1},
			roughness: 0.22,
			metallic:  0.92,
		}
		velvetSpec = mplptMatSpec{
			name:      "court_velvet",
			color:     math3d.Vec4{X: 0.36, Y: 0.055, Z: 0.080, W: 1},
			roughness: 0.86,
			metallic:  0.0,
		}
		waxSpec = mplptMatSpec{
			name:      "lamp_diffuser_glass",
			color:     math3d.Vec4{X: 0.95, Y: 0.91, Z: 0.80, W: 1},
			roughness: 0.24,
			metallic:  0.0,
		}
		glowSpec = mplptMatSpec{
			name:      "reading_lamp_glow",
			color:     math3d.Vec4{X: 1.0, Y: 0.92, Z: 0.72, W: 1},
			roughness: 0.18,
			metallic:  0.0,
			emissive:  math3d.Vec3{X: 2.8, Y: 2.2, Z: 1.2},
		}
	}

	p.slots = []mplptSlot{
		{spec: woodSpec, builder: p.wood},
		{spec: stoneSpec, builder: p.stone},
		{spec: trimSpec, builder: p.trim},
		{spec: velvetSpec, builder: p.velvet},
		{
			spec: mplptMatSpec{
				name:      "tome_leather",
				color:     math3d.Vec4{X: 0.19, Y: 0.075, Z: 0.055, W: 1},
				roughness: 0.62,
				metallic:  0.04,
			},
			builder: p.leather,
		},
		{
			spec: mplptMatSpec{
				name:      "illuminated_parchment",
				color:     math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.70, W: 1},
				roughness: 0.78,
				metallic:  0.0,
			},
			builder: p.parchment,
		},
		{spec: waxSpec, builder: p.wax},
		{spec: glowSpec, builder: p.glow},
	}

	return p
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mplptMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mplptMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mplptMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mplptNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mplptMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mplptMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mplptSub(p1, p0)
	e2 := mplptSub(p2, p0)
	n := mplptNormalize(mplptCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mplptMeshBuilder) addFlatTri(p0, p1, p2 math3d.Vec3) {
	e1 := mplptSub(p1, p0)
	e2 := mplptSub(p2, p0)
	n := mplptNormalize(mplptCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with half-extents (hx, hy, hz).
func (b *mplptMeshBuilder) addBox(cx, cy, cz, hx, hy, hz float64) {
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	b.addFlatQuad(p001, p101, p111, p011) // +Z
	b.addFlatQuad(p100, p000, p010, p110) // -Z
	b.addFlatQuad(p101, p100, p110, p111) // +X
	b.addFlatQuad(p000, p001, p011, p010) // -X
	b.addFlatQuad(p011, p111, p110, p010) // +Y
	b.addFlatQuad(p000, p100, p101, p001) // -Y
}

// addRotatedBox appends a box rotated by yaw around Y.
func (b *mplptMeshBuilder) addRotatedBox(cx, cy, cz, hx, hy, hz, yaw float64) {
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(cx + lx*cs - lz*sn),
			Y: float32(cy + ly),
			Z: float32(cz + lx*sn + lz*cs),
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.addFlatQuad(p001, p101, p111, p011)
	b.addFlatQuad(p100, p000, p010, p110)
	b.addFlatQuad(p101, p100, p110, p111)
	b.addFlatQuad(p000, p001, p011, p010)
	b.addFlatQuad(p011, p111, p110, p010)
	b.addFlatQuad(p000, p100, p101, p001)
}

// addOrientedBox appends a box oriented along right, up, forward orthonormal axes.
func (b *mplptMeshBuilder) addOrientedBox(center, right, up, fwd math3d.Vec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return mplptAdd(center, mplptAdd(
			mplptScale(right, float32(sx)),
			mplptAdd(mplptScale(up, float32(sy)), mplptScale(fwd, float32(sz))),
		))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.addFlatQuad(p001, p101, p111, p011)
	b.addFlatQuad(p100, p000, p010, p110)
	b.addFlatQuad(p101, p100, p110, p111)
	b.addFlatQuad(p000, p001, p011, p010)
	b.addFlatQuad(p011, p111, p110, p010)
	b.addFlatQuad(p000, p100, p101, p001)
}

// addPolygonPrism appends a vertical regular polygon frustum/prism with flat faceted sides.
func (b *mplptMeshBuilder) addPolygonPrism(cx, cz, rBot, rTop, y0, y1 float64, sides int, rotOffset float64, capBot, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	botPts := make([]math3d.Vec3, sides)
	topPts := make([]math3d.Vec3, sides)
	for i := range sides {
		ang := rotOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botPts[i] = math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)}
		topPts[i] = math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)}
	}
	for i := range sides {
		j := (i + 1) % sides
		// Winding ensures outward normal when ang increases counter-clockwise in XZ (+X -> +Z).
		b.addFlatQuad(botPts[j], botPts[i], topPts[i], topPts[j])
	}
	if capTop && rTop > 1e-6 {
		tc := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := rotOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(topPts[i], math3d.Vec3{Y: 1}, float32(0.5+0.5*math.Cos(ang)), float32(0.5+0.5*math.Sin(ang)))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(tc, ring[j], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		bc := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := rotOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(botPts[i], math3d.Vec3{Y: -1}, float32(0.5+0.5*math.Cos(ang)), float32(0.5+0.5*math.Sin(ang)))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(bc, ring[i], ring[j])
		}
	}
}

// addCylinder appends a smooth vertical cylinder/frustum.
func (b *mplptMeshBuilder) addCylinder(cx, cz, rBot, rTop, y0, y1 float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-8 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		ringBot[i] = b.addVertex(math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)}, n, float32(u), 0)
		ringTop[i] = b.addVertex(math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)}, n, float32(u), 1)
	}
	for i := range segs {
		b.addTri(ringBot[i+1], ringBot[i], ringTop[i])
		b.addTri(ringBot[i+1], ringTop[i], ringTop[i+1])
	}
	if capTop && rTop > 1e-6 {
		tc := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := range segs {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVertex(math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)}, math3d.Vec3{Y: 1}, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := range segs {
			j := (i + 1) % segs
			b.addTri(tc, ring[j], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		bc := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := range segs {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVertex(math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)}, math3d.Vec3{Y: -1}, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := range segs {
			j := (i + 1) % segs
			b.addTri(bc, ring[i], ring[j])
		}
	}
}

// addLathe revolves a (radius, y) profile around the vertical axis at (cx, cz).
func (b *mplptMeshBuilder) addLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rows := len(profile)
	rings := make([][]uint32, rows)
	for r := range rows {
		rad, y := profile[r][0], profile[r][1]
		var dr, dy float64
		switch {
		case r == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case r == rows-1:
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		default:
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		ln := math.Hypot(dr, dy)
		nr, ny := 1.0, 0.0
		if ln > 1e-8 {
			nr = dy / ln
			ny = -dr / ln
		}
		v := float32(r) / float32(rows-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{X: float32(cx + rad*ca), Y: float32(y), Z: float32(cz + rad*sa)}
			n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
			ring[i] = b.addVertex(p, n, float32(u), v)
		}
		rings[r] = ring
	}
	for r := 0; r < rows-1; r++ {
		for i := range segs {
			b.addTri(rings[r][i+1], rings[r][i], rings[r+1][i])
			b.addTri(rings[r][i+1], rings[r+1][i], rings[r+1][i+1])
		}
	}
}

// addTorus appends a horizontal torus centered at (cx, cy, cz).
func (b *mplptMeshBuilder) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 5 {
		minSegs = 5
	}
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := math3d.Vec3{
				X: float32(cx + r*ct),
				Y: float32(cy + minorR*sp),
				Z: float32(cz + r*st),
			}
			n := math3d.Vec3{
				X: float32(cp * ct),
				Y: float32(sp),
				Z: float32(cp * st),
			}
			ring[j] = b.addVertex(p, n, float32(u), float32(v))
		}
		rings[i] = ring
	}
	for i := range majSegs {
		for j := range minSegs {
			b.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			b.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
		}
	}
}

// addTubePath sweeps a circular tube of given radius along a 3D polyline.
func (b *mplptMeshBuilder) addTubePath(pts []math3d.Vec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 5 {
		return
	}
	nPts := len(pts)
	tangents := make([]math3d.Vec3, nPts)
	for i := range nPts {
		switch {
		case i == 0:
			tangents[i] = mplptNormalize(mplptSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mplptNormalize(mplptSub(pts[nPts-1], pts[nPts-2]))
		default:
			tangents[i] = mplptNormalize(mplptSub(pts[i+1], pts[i-1]))
		}
	}

	// Build parallel-transport frames to avoid twist artifacts.
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(mplptDot(tangents[0], ref))) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	normal := mplptNormalize(mplptCross(tangents[0], ref))
	binormal := mplptNormalize(mplptCross(tangents[0], normal))

	rings := make([][]uint32, nPts)
	for i := range nPts {
		t := tangents[i]
		if i > 0 {
			// Project previous normal perpendicular to new tangent.
			proj := mplptSub(normal, mplptScale(t, mplptDot(normal, t)))
			if mplptLen(proj) < 1e-5 {
				alt := math3d.Vec3{Y: 1}
				if math.Abs(float64(mplptDot(t, alt))) > 0.92 {
					alt = math3d.Vec3{X: 1}
				}
				proj = mplptCross(t, alt)
			}
			normal = mplptNormalize(proj)
			binormal = mplptNormalize(mplptCross(t, normal))
		}
		v := float32(i) / float32(nPts-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			nDir := mplptNormalize(mplptAdd(mplptScale(normal, ca), mplptScale(binormal, sa)))
			pos := mplptAdd(pts[i], mplptScale(nDir, float32(radius)))
			ring[j] = b.addVertex(pos, nDir, float32(u), v)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := range segs {
			b.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			b.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
		}
	}

	if capEnds {
		// Start cap
		startN := mplptScale(tangents[0], -1)
		sc := b.addVertex(pts[0], startN, 0.5, 0.5)
		for j := range segs {
			b.addTri(sc, rings[0][j+1], rings[0][j])
		}
		// End cap
		endN := tangents[nPts-1]
		ec := b.addVertex(pts[nPts-1], endN, 0.5, 0.5)
		for j := range segs {
			b.addTri(ec, rings[nPts-1][j], rings[nPts-1][j+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Shared furniture & liturgical prop sub-assemblies
// -----------------------------------------------------------------------------

// mplptAddOpenTome places a detailed open illuminated manuscript/tome resting flush on a tilted desk.
// deskCenter is on the top surface of the desk; deskUp is the outward surface normal; deskForward points down the slope toward the reader.
func mplptAddOpenTome(pal *mplptPalette, rng *mplptRNG, deskCenter, deskRight, deskUp, deskFwd math3d.Vec3, scale float64) {
	halfW := 0.21 * scale
	halfH := 0.155 * scale
	coverT := 0.011 * scale
	pageStackT := 0.024 * scale
	openAngle := rng.rangeF(0.11, 0.19) // slight natural splay of the open pages

	// Spine resting along the desk centerline.
	spineCenter := mplptAdd(deskCenter, mplptScale(deskUp, float32(coverT*0.55)))
	pal.leather.addOrientedBox(spineCenter, deskRight, deskUp, deskFwd, 0.018*scale, coverT*0.65, halfH*1.02)

	// Decorative raised spine bands.
	for _, zFrac := range []float64{-0.70, -0.24, 0.24, 0.70} {
		bandPos := mplptAdd(spineCenter, mplptScale(deskFwd, float32(zFrac*halfH)))
		pal.trim.addOrientedBox(bandPos, deskRight, deskUp, deskFwd, 0.020*scale, coverT*0.75, 0.006*scale)
	}

	// Left and right leather cover boards + layered fanned parchment page blocks.
	for _, side := range []float64{-1.0, 1.0} {
		ca, sa := math.Cos(openAngle), math.Sin(openAngle)
		sideRight := mplptNormalize(mplptAdd(mplptScale(deskRight, float32(ca)), mplptScale(deskUp, float32(side*sa))))
		sideUp := mplptNormalize(mplptAdd(mplptScale(deskUp, float32(ca)), mplptScale(deskRight, float32(-side*sa))))

		// Leather cover board.
		boardOffset := mplptAdd(
			mplptScale(deskRight, float32(side*(0.014*scale+halfW*0.5*ca))),
			mplptScale(deskUp, float32(coverT*0.55+halfW*0.5*sa)),
		)
		boardCenter := mplptAdd(deskCenter, boardOffset)
		pal.leather.addOrientedBox(boardCenter, sideRight, sideUp, deskFwd, halfW*0.52, coverT*0.5, halfH)

		// Brass corner bosses on the leather board.
		for _, zSign := range []float64{-1.0, 1.0} {
			bossPos := mplptAdd(boardCenter, mplptAdd(
				mplptScale(sideRight, float32(side*halfW*0.44)),
				mplptAdd(mplptScale(deskFwd, float32(zSign*halfH*0.86)), mplptScale(sideUp, float32(coverT*0.35))),
			))
			pal.trim.addOrientedBox(bossPos, sideRight, sideUp, deskFwd, 0.014*scale, 0.005*scale, 0.014*scale)
		}

		// Parchment page block (3 stepped leaf tiers for arched open-book profile).
		for tier := range 3 {
			frac := float64(tier) / 2.0
			tierW := halfW * (0.47 - 0.04*frac)
			tierT := pageStackT * (0.42 - 0.07*frac)
			archLift := (0.008 + 0.011*frac) * scale
			pageCenter := mplptAdd(boardCenter, mplptAdd(
				mplptScale(sideUp, float32(coverT*0.5+tierT*0.5+float64(tier)*pageStackT*0.26+archLift*0.25)),
				mplptScale(sideRight, float32(-side*0.012*scale*(1.0+frac))),
			))
			pal.parchment.addOrientedBox(pageCenter, sideRight, sideUp, deskFwd, tierW, tierT*0.5, halfH*0.92)
		}
	}

	// Illuminated rubric / ribbon bookmarks cascading down the front slope.
	for i, xOff := range []float64{-0.032, 0.045} {
		jitter := rng.rangeF(-0.012, 0.012) * scale
		ribLen := (0.14 + 0.03*float64(i)) * scale
		ribCenter := mplptAdd(deskCenter, mplptAdd(
			mplptScale(deskRight, float32(xOff*scale+jitter)),
			mplptAdd(mplptScale(deskUp, float32(coverT+pageStackT*0.85)), mplptScale(deskFwd, float32(halfH*0.55+ribLen*0.32))),
		))
		pal.velvet.addOrientedBox(ribCenter, deskRight, deskUp, deskFwd, 0.008*scale, 0.0025*scale, ribLen*0.5)
	}
}

// mplptAddCandleSconce builds a candle sconce (brass or forged iron) with drip saucer, pillar candle, and glowing flame.
func mplptAddCandleSconce(pal *mplptPalette, rng *mplptRNG, basePos math3d.Vec3, candleH, candleR float64) {
	cx, cy, cz := float64(basePos.X), float64(basePos.Y), float64(basePos.Z)
	hVar := candleH * rng.rangeF(0.88, 1.12)

	// Turned metal drip saucer & pricket collar.
	saucerProfile := [][2]float64{
		{0.018, cy},
		{0.024, cy + 0.014},
		{0.015, cy + 0.036},
		{0.022, cy + 0.056},
		{0.056, cy + 0.068},
		{0.060, cy + 0.080},
		{0.048, cy + 0.082},
		{0.026, cy + 0.072},
	}
	pal.trim.addLathe(cx, cz, saucerProfile, 16)

	// Ivory beeswax pillar candle with slightly tapered melted crown.
	candleBaseY := cy + 0.074
	candleTopY := candleBaseY + hVar
	pal.wax.addCylinder(cx, cz, candleR, candleR*0.94, candleBaseY, candleTopY, 16, true, true)
	// Subtle melted wax drip bead along the rim.
	dripAng := rng.rangeF(0, 2*math.Pi)
	dripX := cx + math.Cos(dripAng)*candleR*0.95
	dripZ := cz + math.Sin(dripAng)*candleR*0.95
	dripLen := hVar * rng.rangeF(0.18, 0.36)
	pal.wax.addCylinder(dripX, dripZ, candleR*0.18, candleR*0.12, candleTopY-dripLen, candleTopY-0.004, 8, true, true)

	// Dark wick stub.
	pal.trim.addCylinder(cx, cz, 0.0022, 0.0018, candleTopY, candleTopY+0.014, 6, false, true)

	// Emissive teardrop flame.
	flameBase := candleTopY + 0.010
	flameProfile := [][2]float64{
		{0.002, flameBase},
		{0.011, flameBase + 0.014},
		{0.013, flameBase + 0.028},
		{0.008, flameBase + 0.048},
		{0.0015, flameBase + 0.066},
	}
	pal.glow.addLathe(cx, cz, flameProfile, 12)
}

// mplptAddGooseneckLamp builds a polished brass gooseneck reading lamp with hooded shade and glowing diffuser.
func mplptAddGooseneckLamp(pal *mplptPalette, rng *mplptRNG, basePos math3d.Vec3, inwardX, inwardZ float64) {
	cx, cy, cz := float64(basePos.X), float64(basePos.Y), float64(basePos.Z)
	sway := rng.rangeF(-0.012, 0.012)

	// Brass flanged base.
	baseProfile := [][2]float64{
		{0.042, cy},
		{0.040, cy + 0.014},
		{0.028, cy + 0.024},
		{0.015, cy + 0.036},
	}
	pal.trim.addLathe(cx, cz, baseProfile, 16)

	// Articulated gooseneck curve rising and arching inward over the desk.
	pts := []math3d.Vec3{
		{X: float32(cx), Y: float32(cy + 0.032), Z: float32(cz)},
		{X: float32(cx + inwardX*0.02), Y: float32(cy + 0.13), Z: float32(cz + inwardZ*0.02 + sway)},
		{X: float32(cx + inwardX*0.08), Y: float32(cy + 0.23), Z: float32(cz + inwardZ*0.07 + sway)},
		{X: float32(cx + inwardX*0.16), Y: float32(cy + 0.26), Z: float32(cz + inwardZ*0.13)},
		{X: float32(cx + inwardX*0.21), Y: float32(cy + 0.23), Z: float32(cz + inwardZ*0.16)},
	}
	pal.trim.addTubePath(pts, 0.0095, 10, true)

	// Hooded brass lamp shade oriented toward the reading desk.
	head := pts[len(pts)-1]
	fwd := mplptNormalize(math3d.Vec3{X: float32(inwardX), Y: -0.55, Z: float32(inwardZ)})
	right := mplptNormalize(mplptCross(math3d.Vec3{Y: 1}, fwd))
	up := mplptNormalize(mplptCross(fwd, right))
	shadeCenter := mplptAdd(head, mplptScale(fwd, 0.026))
	pal.trim.addOrientedBox(shadeCenter, right, up, fwd, 0.056, 0.024, 0.038)

	// Frosted glass diffuser bezel and warm emissive reading bulb.
	diffCenter := mplptAdd(shadeCenter, mplptScale(up, -0.022))
	pal.wax.addOrientedBox(diffCenter, right, up, fwd, 0.048, 0.006, 0.030)
	glowCenter := mplptAdd(shadeCenter, mplptScale(up, -0.026))
	pal.glow.addOrientedBox(glowCenter, right, up, fwd, 0.042, 0.006, 0.024)
}

// mplptAddPointedArchRelief adds a Gothic pointed arch & trefoil tracery relief onto a facet.
func mplptAddPointedArchRelief(b *mplptMeshBuilder, center, right, up, out math3d.Vec3, panelW, panelH, depth float64, trefoil bool) {
	halfW := panelW * 0.36
	springY := panelH * 0.10
	apexY := panelH * 0.42
	archR := 0.013

	// Left and right vertical jamb colonnettes.
	for _, s := range []float64{-1.0, 1.0} {
		jambCenter := mplptAdd(center, mplptAdd(
			mplptScale(right, float32(s*halfW)),
			mplptAdd(mplptScale(up, float32(-panelH*0.16)), mplptScale(out, float32(depth*0.5))),
		))
		b.addOrientedBox(jambCenter, right, up, out, archR, panelH*0.26, depth*0.5)
	}

	// Pointed arch ribs curving from each springing point to the central apex.
	segs := 6
	for _, s := range []float64{-1.0, 1.0} {
		pts := make([]math3d.Vec3, segs+1)
		for k := 0; k <= segs; k++ {
			t := float64(k) / float64(segs)
			// Gothic pointed arch curve (smooth inward bend).
			lx := s * halfW * (1.0 - math.Pow(t, 1.35))
			ly := springY + (apexY-springY)*math.Sin(t*math.Pi*0.5)
			pts[k] = mplptAdd(center, mplptAdd(
				mplptScale(right, float32(lx)),
				mplptAdd(mplptScale(up, float32(ly)), mplptScale(out, float32(depth*0.65))),
			))
		}
		b.addTubePath(pts, archR*0.82, 6, true)
	}

	// Optional trefoil cusps & central lancet mullion.
	if trefoil {
		mullionCenter := mplptAdd(center, mplptAdd(
			mplptScale(up, float32(-panelH*0.06)),
			mplptScale(out, float32(depth*0.45)),
		))
		b.addOrientedBox(mullionCenter, right, up, out, archR*0.65, panelH*0.32, depth*0.45)

		for _, s := range []float64{-1.0, 1.0} {
			cuspPos := mplptAdd(center, mplptAdd(
				mplptScale(right, float32(s*halfW*0.45)),
				mplptAdd(mplptScale(up, float32(springY+(apexY-springY)*0.34)), mplptScale(out, float32(depth*0.65))),
			))
			b.addOrientedBox(cuspPos, right, up, out, archR*0.9, archR*0.9, depth*0.5)
		}
		rosettePos := mplptAdd(center, mplptAdd(
			mplptScale(up, float32(springY+(apexY-springY)*0.60)),
			mplptScale(out, float32(depth*0.65)),
		))
		b.addOrientedBox(rosettePos, right, up, out, archR*1.1, archR*1.1, depth*0.55)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Cathedral (Carved Oak Pulpit + Sounding-Board Canopy + Winding Steps)
// -----------------------------------------------------------------------------

func mplptBuildCathedral(pal *mplptPalette, rng *mplptRNG, book, lit bool) {
	const (
		sides    = 8
		rotOff   = math.Pi / 8.0 // flat facet faces +Z (front)
		plinthH  = 0.24
		pedTopY  = 1.16
		boxTopY  = 2.22
		pulpitR  = 0.68
		wallT    = 0.085
		entryIdx = 5 // rear-right facet left open for winding stairs
	)

	// 1. Stepped octagonal limestone plinth (grounded at y = 0).
	pal.stone.addPolygonPrism(0, 0, 0.86, 0.84, 0.0, 0.12, sides, rotOff, true, true)
	pal.stone.addPolygonPrism(0, 0, 0.72, 0.70, 0.12, plinthH, sides, rotOff, true, true)

	// 2. Carved oak octagonal pedestal column with fluted ribs and flaring corbels.
	pal.wood.addPolygonPrism(0, 0, 0.44, 0.36, plinthH, 0.42, sides, rotOff, true, true)
	pal.wood.addPolygonPrism(0, 0, 0.28, 0.30, 0.42, 0.94, sides, rotOff, true, true)
	pal.trim.addTorus(0, 0.43, 0, 0.35, 0.018, 24, 8)
	pal.trim.addTorus(0, 0.93, 0, 0.31, 0.016, 24, 8)
	// Flaring wineglass capital carrying the pulpit floor.
	pal.wood.addPolygonPrism(0, 0, 0.32, pulpitR*0.98, 0.94, pedTopY, sides, rotOff, true, true)

	// 8 vertical pedestal ribs & curved oak corbel brackets.
	for i := range sides {
		ang := rotOff + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pal.wood.addRotatedBox(0.30*ca, 0.68, 0.30*sa, 0.032, 0.25, 0.042, -ang)
		// S-curved corbel strut from pedestal neck to pulpit underside.
		corbelPts := []math3d.Vec3{
			{X: float32(0.31 * ca), Y: 0.88, Z: float32(0.31 * sa)},
			{X: float32(0.45 * ca), Y: 0.98, Z: float32(0.45 * sa)},
			{X: float32(0.58 * ca), Y: 1.07, Z: float32(0.58 * sa)},
			{X: float32(0.66 * ca), Y: float32(pedTopY - 0.01), Z: float32(0.66 * sa)},
		}
		pal.wood.addTubePath(corbelPts, 0.034, 8, true)
		pal.trim.addCylinder(0.64*ca, 0.64*sa, 0.022, 0.008, pedTopY-0.06, pedTopY-0.01, 10, true, true)
	}

	// 3. Elevated octagonal paneled preacher's enclosure (y = 1.16 to 2.22).
	// Floor deck and lower molded cornice band.
	pal.wood.addPolygonPrism(0, 0, pulpitR*1.04, pulpitR*1.06, pedTopY, pedTopY+0.08, sides, rotOff, true, true)
	pal.trim.addTorus(0, pedTopY+0.085, 0, pulpitR*0.97, 0.014, 32, 8)

	// 7 paneled wall facets (skipping entryIdx for staircase entry).
	panelBotY := pedTopY + 0.08
	panelTopY := boxTopY - 0.08
	panelMidY := 0.5 * (panelBotY + panelTopY)
	panelH := panelTopY - panelBotY
	facetR := pulpitR * math.Cos(math.Pi/float64(sides))
	facetW := 2.0 * pulpitR * math.Sin(math.Pi/float64(sides))

	for i := range sides {
		if i == entryIdx {
			continue
		}
		midAng := rotOff + (float64(i)+0.5)*2*math.Pi/float64(sides)
		out := math3d.Vec3{X: float32(math.Cos(midAng)), Y: 0, Z: float32(math.Sin(midAng))}
		up := math3d.Vec3{Y: 1}
		right := mplptNormalize(mplptCross(up, out))

		// Main oak panel slab.
		pCenter := math3d.Vec3{
			X: float32(math.Cos(midAng) * (facetR - wallT*0.45)),
			Y: float32(panelMidY),
			Z: float32(math.Sin(midAng) * (facetR - wallT*0.45)),
		}
		pal.wood.addOrientedBox(pCenter, right, up, out, facetW*0.50, panelH*0.50, wallT*0.50)

		// Recessed oak molding stiles & rails.
		faceSurf := mplptAdd(pCenter, mplptScale(out, float32(wallT*0.52)))
		pal.wood.addOrientedBox(mplptAdd(faceSurf, mplptScale(up, float32(panelH*0.43))), right, up, out, facetW*0.46, 0.036, 0.022)
		pal.wood.addOrientedBox(mplptAdd(faceSurf, mplptScale(up, float32(-panelH*0.43))), right, up, out, facetW*0.46, 0.036, 0.022)

		// Gilt Gothic tracery blind arch relief on every exterior panel.
		mplptAddPointedArchRelief(pal.trim, faceSurf, right, up, out, facetW*0.86, panelH*0.82, 0.024, true)

		// Broad overhanging oak handrail coping on top of each wall facet.
		capCenter := math3d.Vec3{
			X: float32(math.Cos(midAng) * (facetR - wallT*0.30)),
			Y: float32(boxTopY - 0.04),
			Z: float32(math.Sin(midAng) * (facetR - wallT*0.30)),
		}
		pal.wood.addOrientedBox(capCenter, right, up, out, facetW*0.55, 0.045, wallT*0.85)
	}

	// Octagonal corner pilasters with gilt capitals.
	for i := range sides {
		ang := rotOff + 2*math.Pi*float64(i)/float64(sides)
		px, pz := pulpitR*math.Cos(ang), pulpitR*math.Sin(ang)
		pal.wood.addCylinder(px, pz, 0.038, 0.036, panelBotY, panelTopY+0.02, 10, true, true)
		pal.trim.addCylinder(px, pz, 0.046, 0.052, panelTopY-0.02, panelTopY+0.03, 10, true, true)
	}

	// 4. Angled oak reading desk on front facet (+Z, facet index 1 -> midAng = pi/2).
	deskCenter := math3d.Vec3{X: 0, Y: float32(boxTopY + 0.095), Z: float32(facetR + 0.06)}
	deskTilt := 0.34 // tilted toward the preacher (-Z)
	deskRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
	deskUp := mplptNormalize(math3d.Vec3{X: 0, Y: float32(math.Cos(deskTilt)), Z: float32(-math.Sin(deskTilt))})
	deskFwd := mplptNormalize(math3d.Vec3{X: 0, Y: float32(-math.Sin(deskTilt)), Z: float32(-math.Cos(deskTilt))})

	// Carved desk support pedestal & brass scroll brackets.
	pal.wood.addBox(0, boxTopY+0.03, facetR+0.02, 0.24, 0.055, 0.14)
	pal.wood.addOrientedBox(deskCenter, deskRight, deskUp, deskFwd, 0.32, 0.018, 0.22)
	// Book-stop lip along lower edge of desk.
	lipPos := mplptAdd(deskCenter, mplptAdd(mplptScale(deskFwd, 0.205), mplptScale(deskUp, 0.024)))
	pal.trim.addOrientedBox(lipPos, deskRight, deskUp, deskFwd, 0.31, 0.014, 0.012)
	// Crimson velvet pulpit frontal drape & cushion pad.
	velvetPos := mplptAdd(deskCenter, mplptScale(deskUp, 0.019))
	pal.velvet.addOrientedBox(velvetPos, deskRight, deskUp, deskFwd, 0.29, 0.005, 0.195)
	// Hanging crimson velvet frontal banner with gilt fringe on front wall.
	pal.velvet.addBox(0, boxTopY-0.25, facetR+0.022, 0.21, 0.22, 0.014)
	pal.trim.addBox(0, boxTopY-0.48, facetR+0.024, 0.215, 0.018, 0.016)

	if book {
		tomeBase := mplptAdd(deskCenter, mplptScale(deskUp, 0.025))
		mplptAddOpenTome(pal, rng, tomeBase, deskRight, deskUp, deskFwd, 1.02)
	}

	// 5. Sweeping curved winding oak staircase wrapping around rear-right up to entryIdx.
	const numSteps = 8
	startAng := -0.35 * math.Pi // bottom of stairs (right-rear)
	endAng := rotOff + (float64(entryIdx)+0.5)*2*math.Pi/float64(sides)
	innerR := 0.56
	outerR := 1.06
	stepH := (pedTopY + 0.04) / float64(numSteps)
	railPts := make([]math3d.Vec3, 0, numSteps+2)

	for s := range numSteps {
		t0 := float64(s) / float64(numSteps)
		t1 := float64(s+1) / float64(numSteps)
		midA := startAng + (endAng-startAng)*(t0+0.5/float64(numSteps))
		yTop := float64(s+1) * stepH
		yBot := float64(s) * stepH
		radMid := 0.5 * (innerR + outerR)
		stepArc := math.Abs(endAng-startAng) * (t1 - t0) * radMid * 1.18
		stepDepth := outerR - innerR

		// Solid riser block + overhanging tread nosing.
		sx := radMid * math.Cos(midA)
		sz := radMid * math.Sin(midA)
		pal.wood.addRotatedBox(sx, 0.5*(yBot+yTop), sz, stepDepth*0.48, 0.5*(yTop-yBot), stepArc*0.52, -midA)
		pal.wood.addRotatedBox(sx, yTop-0.015, sz, stepDepth*0.52, 0.018, stepArc*0.56, -midA)
		// Supporting post down to floor under outer edge.
		ox := (outerR - 0.04) * math.Cos(midA)
		oz := (outerR - 0.04) * math.Sin(midA)
		if s == 0 || s == numSteps/2 || s == numSteps-1 {
			pal.wood.addCylinder(ox, oz, 0.036, 0.032, 0.0, yTop, 10, true, true)
		}

		// Turned oak baluster on each step.
		balBaseY := yTop
		balTopY := yTop + 0.86
		balProfile := [][2]float64{
			{0.026, balBaseY},
			{0.026, balBaseY + 0.08},
			{0.016, balBaseY + 0.16},
			{0.028, balBaseY + 0.42},
			{0.015, balBaseY + 0.68},
			{0.024, balTopY},
		}
		pal.wood.addLathe(ox, oz, balProfile, 10)
		railPts = append(railPts, math3d.Vec3{X: float32(ox), Y: float32(balTopY + 0.02), Z: float32(oz)})
	}

	// Bottom newel post with turned gilt finial.
	nAng := startAng - 0.08
	nx, nz := (outerR-0.04)*math.Cos(nAng), (outerR-0.04)*math.Sin(nAng)
	pal.wood.addCylinder(nx, nz, 0.055, 0.048, 0.0, 1.05, 12, true, true)
	pal.trim.addLathe(nx, nz, [][2]float64{
		{0.048, 1.05}, {0.062, 1.09}, {0.038, 1.15}, {0.046, 1.20}, {0.012, 1.28}, {0.002, 1.31},
	}, 12)
	fullRail := append([]math3d.Vec3{{X: float32(nx), Y: 1.04, Z: float32(nz)}}, railPts...)
	// Connect handrail seamlessly into pulpit rim.
	endRailAng := rotOff + float64(entryIdx+1)*2*math.Pi/float64(sides)
	fullRail = append(fullRail, math3d.Vec3{
		X: float32(pulpitR * math.Cos(endRailAng)),
		Y: float32(boxTopY - 0.04),
		Z: float32(pulpitR * math.Sin(endRailAng)),
	})
	pal.wood.addTubePath(fullRail, 0.034, 10, true)

	// 6. Tall carved oak backboard pillar & suspended octagonal sounding-board canopy (tester).
	backZ := -facetR - 0.06
	pal.wood.addBox(0, 2.25, backZ, 0.34, 1.08, 0.075)
	pal.wood.addBox(-0.32, 2.25, backZ+0.02, 0.055, 1.12, 0.085)
	pal.wood.addBox(0.32, 2.25, backZ+0.02, 0.055, 1.12, 0.085)
	// Gilt backboard panel arch.
	mplptAddPointedArchRelief(pal.trim,
		math3d.Vec3{X: 0, Y: 2.55, Z: float32(backZ + 0.08)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{Y: 1},
		math3d.Vec3{Z: 1},
		0.54, 0.88, 0.025, true,
	)

	// Overhead octagonal sounding-board canopy (y = 3.16 to 3.85).
	canopyR := pulpitR * 1.18
	canopyY := 3.16
	pal.wood.addPolygonPrism(0, 0, canopyR, canopyR*1.04, canopyY, canopyY+0.12, sides, rotOff, true, true)
	pal.wood.addPolygonPrism(0, 0, canopyR*1.06, canopyR*0.92, canopyY+0.12, canopyY+0.24, sides, rotOff, true, true)
	// Stepped ogee octagonal crown roof.
	pal.wood.addPolygonPrism(0, 0, canopyR*0.86, canopyR*0.42, canopyY+0.24, canopyY+0.44, sides, rotOff, true, true)
	pal.wood.addPolygonPrism(0, 0, canopyR*0.40, 0.10, canopyY+0.44, canopyY+0.56, sides, rotOff, true, true)
	// Gilt canopy cornice ring, underside starburst rosette, pendant drops, and apex spire finial.
	pal.trim.addTorus(0, canopyY+0.12, 0, canopyR*1.03, 0.018, 32, 8)
	pal.trim.addCylinder(0, 0, 0.22, 0.14, canopyY-0.02, canopyY+0.005, 16, true, true)
	for i := range sides {
		ang := rotOff + 2*math.Pi*float64(i)/float64(sides)
		fx, fz := canopyR*0.98*math.Cos(ang), canopyR*0.98*math.Sin(ang)
		dropLen := rng.rangeF(0.11, 0.14)
		// Pendant drop finial hanging from each canopy corner.
		pal.trim.addLathe(fx, fz, [][2]float64{
			{0.028, canopyY}, {0.034, canopyY - 0.03}, {0.016, canopyY - 0.07}, {0.024, canopyY - dropLen + 0.03}, {0.003, canopyY - dropLen},
		}, 10)
		// Upper corner pinnacle crocket on the canopy crown.
		pal.trim.addCylinder(fx*0.92, fz*0.92, 0.026, 0.004, canopyY+0.24, canopyY+0.42, 8, true, true)
	}
	// Tall turned gilt spire finial at canopy apex.
	pal.trim.addLathe(0, 0, [][2]float64{
		{0.085, canopyY + 0.55}, {0.055, canopyY + 0.62}, {0.072, canopyY + 0.67},
		{0.024, canopyY + 0.74}, {0.006, canopyY + 0.88},
	}, 14)

	// 7. Flanking ornate brass candle sconces when lit.
	if lit {
		for _, sx := range []float64{-0.46, 0.46} {
			sconceArm := []math3d.Vec3{
				{X: float32(sx * 0.86), Y: float32(boxTopY - 0.06), Z: float32(facetR - 0.02)},
				{X: float32(sx * 1.04), Y: float32(boxTopY - 0.02), Z: float32(facetR + 0.11)},
				{X: float32(sx * 1.08), Y: float32(boxTopY + 0.04), Z: float32(facetR + 0.13)},
			}
			pal.trim.addTubePath(sconceArm, 0.012, 8, true)
			mplptAddCandleSconce(pal, rng, sconceArm[len(sconceArm)-1], 0.21, 0.024)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Gothic (Chiseled Limestone Monastery Pulpit + Trefoil Arches + Iron Spikes)
// -----------------------------------------------------------------------------

func mplptBuildGothic(pal *mplptPalette, rng *mplptRNG, book, lit bool) {
	const (
		sides    = 8
		rotOff   = math.Pi / 8.0
		plinthH  = 0.26
		pedTopY  = 1.12
		boxTopY  = 2.12
		pulpitR  = 0.66
		wallT    = 0.11
		entryIdx = 5
	)

	// 1. Heavy two-tier chiseled limestone plinth grounded at y = 0.
	pal.stone.addPolygonPrism(0, 0, 0.88, 0.85, 0.0, 0.13, sides, rotOff, true, true)
	pal.stone.addPolygonPrism(0, 0, 0.74, 0.70, 0.13, plinthH, sides, rotOff, true, true)

	// 2. Clustered Gothic stone pier (central core + 8 engaged cylindrical shafts + stepped corbels).
	pal.stone.addPolygonPrism(0, 0, 0.34, 0.34, plinthH, 0.90, sides, rotOff, true, true)
	for i := range sides {
		ang := rotOff + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx, sz := 0.34*ca, 0.34*sa
		// Engaged Gothic colonnette with base ring and carved capital.
		pal.stone.addCylinder(sx, sz, 0.072, 0.068, plinthH, plinthH+0.08, 12, true, true)
		pal.stone.addCylinder(sx, sz, 0.056, 0.054, plinthH+0.08, 0.86, 12, true, true)
		pal.stone.addCylinder(sx, sz, 0.062, 0.084, 0.86, 0.94, 12, true, true)

		// Deeply stepped carved stone corbels flaring outward to carry the cantilevered gallery.
		for tier := range 3 {
			rad := 0.42 + float64(tier)*0.095
			y0 := 0.90 + float64(tier)*0.072
			y1 := y0 + 0.076
			pal.stone.addRotatedBox(rad*ca, 0.5*(y0+y1), rad*sa, 0.075, 0.5*(y1-y0), 0.065, -ang)
		}
	}

	// 3. Cantilevered octagonal stone gallery deck and parapet.
	pal.stone.addPolygonPrism(0, 0, pulpitR*0.98, pulpitR*1.06, pedTopY, pedTopY+0.11, sides, rotOff, true, true)

	panelBotY := pedTopY + 0.11
	panelTopY := boxTopY - 0.10
	panelMidY := 0.5 * (panelBotY + panelTopY)
	panelH := panelTopY - panelBotY
	facetR := pulpitR * math.Cos(math.Pi/float64(sides))
	facetW := 2.0 * pulpitR * math.Sin(math.Pi/float64(sides))

	for i := range sides {
		if i == entryIdx {
			continue
		}
		midAng := rotOff + (float64(i)+0.5)*2*math.Pi/float64(sides)
		out := math3d.Vec3{X: float32(math.Cos(midAng)), Y: 0, Z: float32(math.Sin(midAng))}
		up := math3d.Vec3{Y: 1}
		right := mplptNormalize(mplptCross(up, out))

		pCenter := math3d.Vec3{
			X: float32(math.Cos(midAng) * (facetR - wallT*0.45)),
			Y: float32(panelMidY),
			Z: float32(math.Sin(midAng) * (facetR - wallT*0.45)),
		}
		pal.stone.addOrientedBox(pCenter, right, up, out, facetW*0.50, panelH*0.50, wallT*0.50)

		// Chiseled recessed stone trefoil blind arch on each parapet face.
		faceSurf := mplptAdd(pCenter, mplptScale(out, float32(wallT*0.52)))
		mplptAddPointedArchRelief(pal.stone, faceSurf, right, up, out, facetW*0.84, panelH*0.84, 0.032, true)

		// Bevel-edged overhanging limestone parapet coping.
		capCenter := math3d.Vec3{
			X: float32(math.Cos(midAng) * (facetR - wallT*0.32)),
			Y: float32(boxTopY - 0.05),
			Z: float32(math.Sin(midAng) * (facetR - wallT*0.32)),
		}
		pal.stone.addOrientedBox(capCenter, right, up, out, facetW*0.56, 0.055, wallT*0.78)
	}

	// Corner Gothic stone buttresses topped with miniature carved pinnacles.
	for i := range sides {
		ang := rotOff + 2*math.Pi*float64(i)/float64(sides)
		px, pz := (pulpitR+0.02)*math.Cos(ang), (pulpitR+0.02)*math.Sin(ang)
		pal.stone.addRotatedBox(px, panelMidY, pz, 0.055, panelH*0.52, 0.055, -ang)
		pinH := rng.rangeF(0.20, 0.25)
		pal.stone.addPolygonPrism(px, pz, 0.052, 0.008, boxTopY, boxTopY+pinH, 4, ang, true, true)
	}

	// 4. Sculpted stone lectern corbel & aged walnut reading desk on front facet (+Z).
	pal.stone.addBox(0, boxTopY-0.02, facetR+0.08, 0.16, 0.11, 0.12)
	pal.stone.addBox(0, boxTopY+0.07, facetR+0.12, 0.22, 0.05, 0.14)

	deskCenter := math3d.Vec3{X: 0, Y: float32(boxTopY + 0.14), Z: float32(facetR + 0.12)}
	deskTilt := 0.36
	deskRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
	deskUp := mplptNormalize(math3d.Vec3{X: 0, Y: float32(math.Cos(deskTilt)), Z: float32(-math.Sin(deskTilt))})
	deskFwd := mplptNormalize(math3d.Vec3{X: 0, Y: float32(-math.Sin(deskTilt)), Z: float32(-math.Cos(deskTilt))})

	pal.wood.addOrientedBox(deskCenter, deskRight, deskUp, deskFwd, 0.30, 0.022, 0.21)
	lipPos := mplptAdd(deskCenter, mplptAdd(mplptScale(deskFwd, 0.195), mplptScale(deskUp, 0.026)))
	pal.trim.addOrientedBox(lipPos, deskRight, deskUp, deskFwd, 0.29, 0.014, 0.012)

	// Burgundy monastery cloth runner draped over the front parapet edge.
	pal.velvet.addOrientedBox(mplptAdd(deskCenter, mplptScale(deskUp, 0.023)), deskRight, deskUp, deskFwd, 0.25, 0.005, 0.185)
	pal.velvet.addBox(0, boxTopY-0.28, facetR+0.048, 0.19, 0.26, 0.012)

	if book {
		tomeBase := mplptAdd(deskCenter, mplptScale(deskUp, 0.029))
		mplptAddOpenTome(pal, rng, tomeBase, deskRight, deskUp, deskFwd, 0.96)
	}

	// 5. Straight/angled chiseled limestone monastery steps with forged-iron handrail.
	entryAng := rotOff + (float64(entryIdx)+0.5)*2*math.Pi/float64(sides)
	dirX, dirZ := math.Cos(entryAng), math.Sin(entryAng)
	perpX, perpZ := -dirZ, dirX
	const numSteps = 6
	stepRun := 0.21
	stepW := 0.56
	stepRise := (pedTopY + 0.06) / float64(numSteps)
	railPts := make([]math3d.Vec3, 0, numSteps+2)

	for s := range numSteps {
		dist := facetR + float64(numSteps-s)*stepRun - 0.08
		yTop := float64(s+1) * stepRise
		cx := dirX * dist
		cz := dirZ * dist
		// Solid masonry stair block extending down to y = 0.
		pal.stone.addRotatedBox(cx, yTop*0.5, cz, stepRun*0.54, yTop*0.5, stepW*0.5, -entryAng)
		// Slightly overhanging stone tread slab.
		pal.stone.addRotatedBox(cx, yTop-0.022, cz, stepRun*0.58, 0.024, stepW*0.53, -entryAng)

		// Forged-iron handrail baluster posts on outer edge of steps.
		px := cx + perpX*(stepW*0.44)
		pz := cz + perpZ*(stepW*0.44)
		postTop := yTop + 0.86
		pal.trim.addCylinder(px, pz, 0.015, 0.014, yTop, postTop, 8, true, true)
		pal.trim.addTorus(px, yTop+0.42, pz, 0.024, 0.008, 12, 6)
		railPts = append(railPts, math3d.Vec3{X: float32(px), Y: float32(postTop), Z: float32(pz)})
	}

	// Forged-iron handrail bar running up into the stone gallery parapet.
	topAttach := math3d.Vec3{
		X: float32(dirX*(facetR-0.02) + perpX*(stepW*0.44)),
		Y: float32(boxTopY - 0.04),
		Z: float32(dirZ*(facetR-0.02) + perpZ*(stepW*0.44)),
	}
	railPts = append(railPts, topAttach)
	pal.trim.addTubePath(railPts, 0.020, 8, true)

	// 6. Flanking forged-iron candle spikes when lit.
	if lit {
		for _, sx := range []float64{-0.48, 0.48} {
			bracket := []math3d.Vec3{
				{X: float32(sx * 0.86), Y: float32(boxTopY - 0.14), Z: float32(facetR + 0.01)},
				{X: float32(sx * 1.05), Y: float32(boxTopY - 0.04), Z: float32(facetR + 0.14)},
				{X: float32(sx * 1.08), Y: float32(boxTopY + 0.05), Z: float32(facetR + 0.16)},
			}
			pal.trim.addTubePath(bracket, 0.014, 8, true)
			mplptAddCandleSconce(pal, rng, bracket[len(bracket)-1], 0.24, 0.026)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Rostrum (Grand Mahogany Courtroom / Academy Speaker Rostrum)
// -----------------------------------------------------------------------------

func mplptBuildRostrum(pal *mplptPalette, rng *mplptRNG, book, lit bool) {
	const (
		daisH     = 0.26
		enclTopY  = 1.40
		enclHalfW = 0.64
		enclHalfD = 0.36
	)

	// 1. Two-tier stepped rectangular dark-marble & mahogany dais platform (grounded at y = 0).
	pal.stone.addBox(0, 0.065, -0.05, 0.85, 0.065, 0.66)
	pal.wood.addBox(0, 0.132, -0.05, 0.86, 0.012, 0.67)
	pal.trim.addBox(0, 0.132, 0.622, 0.86, 0.010, 0.008)

	pal.stone.addBox(0, 0.195, -0.02, 0.74, 0.065, 0.54)
	pal.wood.addBox(0, daisH-0.01, -0.02, 0.75, 0.014, 0.55)
	pal.trim.addBox(0, daisH-0.01, 0.532, 0.75, 0.010, 0.008)

	// 2. Grand mahogany architectural speaker enclosure (front + left/right wings).
	bodyMidY := 0.5 * (daisH + enclTopY)
	bodyH := enclTopY - daisH

	// Molded base plinth of the rostrum cabinet.
	pal.wood.addBox(0, daisH+0.05, 0.06, enclHalfW+0.04, 0.05, enclHalfD+0.04)

	// Front paneled mahogany facade wall.
	frontZ := 0.06 + enclHalfD - 0.04
	pal.wood.addBox(0, bodyMidY, frontZ, enclHalfW, bodyH*0.5, 0.055)
	// Raised beveled mitered panel frames on front wall (left, center, right).
	for _, px := range []float64{-0.42, 0.0, 0.42} {
		pw := 0.16
		if px == 0 {
			pw = 0.21
		}
		pal.wood.addBox(px, bodyMidY-0.04, frontZ+0.058, pw, bodyH*0.34, 0.016)
		pal.trim.addBox(px, bodyMidY-0.04, frontZ+0.072, pw*0.92, bodyH*0.30, 0.006)
	}

	// Left and right mahogany side wing walls (enclosing the speaker).
	for _, sx := range []float64{-1.0, 1.0} {
		wx := sx * (enclHalfW - 0.045)
		pal.wood.addBox(wx, bodyMidY, 0.06, 0.05, bodyH*0.5, enclHalfD)
		// Side recessed decorative panel.
		pal.wood.addBox(wx+sx*0.052, bodyMidY-0.04, 0.06, 0.014, bodyH*0.33, enclHalfD*0.66)
		// Fluted mahogany corner pilasters with brass capitals.
		for _, sz := range []float64{-enclHalfD + 0.02, enclHalfD - 0.02} {
			pal.wood.addCylinder(sx*(enclHalfW+0.01), 0.06+sz, 0.042, 0.038, daisH+0.08, enclTopY-0.06, 12, true, true)
			pal.trim.addCylinder(sx*(enclHalfW+0.01), 0.06+sz, 0.046, 0.052, enclTopY-0.08, enclTopY-0.02, 12, true, true)
		}
	}

	// Internal mahogany note shelf for the speaker.
	pal.wood.addBox(0, daisH+0.68, 0.08, enclHalfW-0.09, 0.018, enclHalfD-0.10)

	// Heavy overhanging crown cornice.
	pal.wood.addBox(0, enclTopY+0.03, 0.06, enclHalfW+0.07, 0.042, enclHalfD+0.07)
	pal.trim.addBox(0, enclTopY-0.012, frontZ+0.09, enclHalfW+0.06, 0.012, 0.012)

	// 3. Pleated crimson velvet drape valance hung beneath front cornice with brass tassels.
	valanceY := enclTopY - 0.14
	pal.velvet.addBox(0, valanceY, frontZ+0.078, enclHalfW-0.04, 0.11, 0.018)
	const pleats = 11
	for i := range pleats {
		frac := float64(i)/float64(pleats-1)*2.0 - 1.0
		px := frac * (enclHalfW - 0.08)
		sway := rng.rangeF(-0.004, 0.004)
		pal.velvet.addCylinder(px+sway, frontZ+0.092, 0.018, 0.014, valanceY-0.11, valanceY+0.10, 8, true, true)
		// Brass fringe / tassel drop along bottom hem.
		pal.trim.addCylinder(px+sway, frontZ+0.092, 0.011, 0.006, valanceY-0.145, valanceY-0.105, 8, true, true)
	}
	pal.trim.addBox(0, valanceY-0.11, frontZ+0.092, enclHalfW-0.04, 0.010, 0.012)

	// 4. Carved circular brass seal plaque centered on the front mahogany panel.
	sealY := bodyMidY - 0.14
	sealZ := frontZ + 0.082
	// Circular mahogany backing frame & embossed brass seal medallion (oriented facing +Z).
	sealRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
	sealUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
	sealFwd := math3d.Vec3{X: 0, Y: 0, Z: 1}
	for k := range 12 {
		ang := float64(k) * 2 * math.Pi / 12.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pt := math3d.Vec3{X: float32(0.14 * ca), Y: float32(sealY + 0.14*sa), Z: float32(sealZ)}
		pal.trim.addOrientedBox(pt, sealRight, sealUp, sealFwd, 0.022, 0.022, 0.014)
	}
	// Central heraldic boss & horizontal balance beam motif.
	pal.wood.addBox(0, sealY, sealZ-0.004, 0.135, 0.135, 0.010)
	pal.trim.addBox(0, sealY, sealZ+0.010, 0.095, 0.014, 0.012)
	pal.trim.addBox(0, sealY, sealZ+0.010, 0.016, 0.095, 0.012)
	pal.trim.addBox(0, sealY, sealZ+0.014, 0.045, 0.045, 0.012)

	// 5. Sloped mahogany reading desk with brass book-stop rail and velvet blotter.
	deskCenter := math3d.Vec3{X: 0, Y: float32(enclTopY + 0.11), Z: 0.08}
	deskTilt := 0.28
	deskRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
	deskUp := mplptNormalize(math3d.Vec3{X: 0, Y: float32(math.Cos(deskTilt)), Z: float32(-math.Sin(deskTilt))})
	deskFwd := mplptNormalize(math3d.Vec3{X: 0, Y: float32(-math.Sin(deskTilt)), Z: float32(-math.Cos(deskTilt))})

	pal.wood.addOrientedBox(deskCenter, deskRight, deskUp, deskFwd, enclHalfW+0.02, 0.022, 0.28)
	// Brass book-stop lip along lower reader edge.
	lipPos := mplptAdd(deskCenter, mplptAdd(mplptScale(deskFwd, 0.262), mplptScale(deskUp, 0.026)))
	pal.trim.addOrientedBox(lipPos, deskRight, deskUp, deskFwd, enclHalfW-0.02, 0.014, 0.012)
	// Crimson velvet blotter inlay.
	blotterPos := mplptAdd(deskCenter, mplptScale(deskUp, 0.023))
	pal.velvet.addOrientedBox(blotterPos, deskRight, deskUp, deskFwd, 0.44, 0.004, 0.22)

	if book {
		tomeBase := mplptAdd(deskCenter, mplptScale(deskUp, 0.028))
		mplptAddOpenTome(pal, rng, tomeBase, deskRight, deskUp, deskFwd, 1.05)
	}

	// 6. Rear mahogany access steps & brass-topped balustrade handrails flanking rear entry.
	for _, sx := range []float64{-1.0, 1.0} {
		railX := sx * (enclHalfW - 0.04)
		// Rear brass-rail balustrade posts stepping down the two dais tiers.
		p1 := math3d.Vec3{X: float32(railX), Y: float32(daisH + 0.72), Z: -0.32}
		p2 := math3d.Vec3{X: float32(railX), Y: float32(daisH + 0.62), Z: -0.52}
		p3 := math3d.Vec3{X: float32(railX), Y: float32(daisH + 0.52), Z: -0.66}

		for _, pt := range []math3d.Vec3{p1, p2, p3} {
			baseY := 0.13
			if pt.Z > -0.50 {
				baseY = daisH
			}
			pal.wood.addLathe(float64(pt.X), float64(pt.Z), [][2]float64{
				{0.026, baseY}, {0.018, baseY + 0.14}, {0.028, 0.5 * (baseY + float64(pt.Y))},
				{0.016, float64(pt.Y) - 0.08}, {0.024, float64(pt.Y)},
			}, 10)
		}
		// Polished brass handrail curving down from rostrum wing to rear newel.
		pal.trim.addTubePath([]math3d.Vec3{
			{X: float32(railX), Y: float32(enclTopY + 0.02), Z: -0.26},
			p1, p2, p3,
		}, 0.020, 10, true)
		// Rear brass newel finial orb.
		pal.trim.addCylinder(float64(p3.X), float64(p3.Z), 0.032, 0.032, float64(p3.Y)-0.02, float64(p3.Y)+0.04, 10, true, true)
	}

	// 7. Twin brass gooseneck reading lamps & flanking microphone stalks when lit.
	if lit {
		for _, sx := range []float64{-1.0, 1.0} {
			lampBase := math3d.Vec3{X: float32(sx * 0.52), Y: float32(enclTopY + 0.11), Z: 0.27}
			mplptAddGooseneckLamp(pal, rng, lampBase, -sx*0.95, -0.85)

			// Slim brass gooseneck microphone stalk flanking desk center.
			mx := sx * 0.22
			micPts := []math3d.Vec3{
				{X: float32(mx), Y: float32(enclTopY + 0.12), Z: 0.25},
				{X: float32(mx * 0.92), Y: float32(enclTopY + 0.24), Z: 0.21},
				{X: float32(mx * 0.80), Y: float32(enclTopY + 0.31), Z: 0.11},
				{X: float32(mx * 0.72), Y: float32(enclTopY + 0.30), Z: 0.04},
			}
			pal.trim.addTubePath(micPts, 0.0055, 8, true)
			tip := micPts[len(micPts)-1]
			pal.trim.addCylinder(float64(tip.X), float64(tip.Z), 0.011, 0.009, float64(tip.Y)-0.012, float64(tip.Y)+0.016, 10, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Assembly, scaling, grounding, and GLB export
// -----------------------------------------------------------------------------

func mplptBuild(opts mplptOptions) (*scenemodel.Built, mplptReport, error) {
	defW, defD, defH := mplptDefaultDims(opts.Style)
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

	rng := mplptNewRNG(opts.Seed)
	pal := mplptNewPalette(opts.Style)

	switch opts.Style {
	case "cathedral":
		mplptBuildCathedral(pal, rng, opts.Book, opts.Lit)
	case "gothic":
		mplptBuildGothic(pal, rng, opts.Book, opts.Lit)
	case "rostrum":
		mplptBuildRostrum(pal, rng, opts.Book, opts.Lit)
	default:
		return nil, mplptReport{}, fmt.Errorf("gen mesh pulpit: unknown style %q", opts.Style)
	}

	// Compute raw bounds to derive exact scaling and grounding.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range pal.slots {
		for _, p := range sl.builder.pos {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < rawMin[0] {
				rawMin[0] = px
			}
			if py < rawMin[1] {
				rawMin[1] = py
			}
			if pz < rawMin[2] {
				rawMin[2] = pz
			}
			if px > rawMax[0] {
				rawMax[0] = px
			}
			if py > rawMax[1] {
				rawMax[1] = py
			}
			if pz > rawMax[2] {
				rawMax[2] = pz
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-4)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-4)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-4)

	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	// Apply centering on X/Z, grounding at Y=0, scaling, and inverse-transpose normal normalization.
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
			b.nrm[i] = mplptNormalize(math3d.Vec3{
				X: float32(float64(n.X) / sx),
				Y: float32(float64(n.Y) / sy),
				Z: float32(float64(n.Z) / sz),
			})
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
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
		if sl.spec.emissive.X > 0 || sl.spec.emissive.Y > 0 || sl.spec.emissive.Z > 0 {
			hasEmissive = true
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
				Emissive:    sl.spec.emissive,
				AlphaMode:   sl.spec.alphaMode,
				DoubleSided: sl.spec.doubleSided || sl.spec.name == "gilded_brass",
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mplptCleanZero(bMin[axis])
		bMax[axis] = mplptCleanZero(bMax[axis])
	}

	nodeName := "pulpit_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mplptReport{}, err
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

	rep := mplptReport{
		Style:       opts.Style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
		Book:        opts.Book,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mplptWriteGLB(outPath string, opts mplptOptions) (mplptReport, error) {
	built, rep, err := mplptBuild(opts)
	if err != nil {
		return mplptReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplptReport{}, fmt.Errorf("gen mesh pulpit: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplptReport{}, err
	}
	if err := mplptWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplptReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mplptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpulpit-*.tmp")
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

func mplptCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mplptAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mplptSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mplptScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mplptDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mplptCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mplptLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mplptNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mplptLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
