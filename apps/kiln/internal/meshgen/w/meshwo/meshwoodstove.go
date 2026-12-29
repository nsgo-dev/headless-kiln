package meshwo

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
	mwdsDefaultStyle = "potbelly"
	mwdsDefaultSeed  = int64(1)
	mwdsMinDim       = 0.15
	mwdsMaxDim       = 20.0
)

var MeshwoodstoveCommand = &clikit.Command{
	Name:    "meshwoodstove",
	Summary: "Generate procedural antique potbelly woodstove, homestead cookstove range, and Nordic modern glass-door woodstove GLBs",
	Define:  mwdsDefine,
}

type mwdsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mwdsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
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

type mwdsResult struct {
	clikit.Result
	mwdsReport
}

func mwdsDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "range":
		return 1.38, 0.80, 1.65
	case "nordic":
		return 0.78, 0.68, 2.05
	default:
		return 0.86, 0.86, 2.10
	}
}

func mwdsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwdsDefaultStyle, "woodstove `style`: potbelly, range, or nordic")
	fs.Float64Var(&width, "width", 0, "overall stove `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall stove `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall stove `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "illuminate firebox with glowing embers and flames")
	fs.Int64Var(&seed, "seed", mwdsDefaultSeed, "deterministic PRNG `seed` for firewood and ember variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh woodstove takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh woodstove needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "potbelly", "range", "nordic":
		default:
			return clikit.Usagef("-style must be potbelly, range, or nordic, got %q", style)
		}

		if err := mwdsValidateDim("width", width); err != nil {
			return err
		}
		if err := mwdsValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mwdsValidateDim("height", height); err != nil {
			return err
		}

		opts := mwdsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mwdsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwdsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwoodstove"},
			mwdsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwdsValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mwdsMinDim || v > mwdsMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mwdsMinDim, mwdsMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mwdsRNG struct {
	state uint64
}

func mwdsNewRNG(seed int64) *mwdsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mwdsRNG{state: s}
}

func (r *mwdsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwdsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mwdsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material definitions
// -----------------------------------------------------------------------------

type mwdsMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mwdsSlot struct {
	spec    mwdsMatSpec
	builder *mwdsMeshBuilder
}

type mwdsPalette struct {
	iron   *mwdsMeshBuilder
	nickel *mwdsMeshBuilder
	stone  *mwdsMeshBuilder
	bark   *mwdsMeshBuilder
	birch  *mwdsMeshBuilder
	coal   *mwdsMeshBuilder
	glass  *mwdsMeshBuilder
	glow   *mwdsMeshBuilder
	slots  []mwdsSlot
}

func mwdsNewPalette(lit bool) *mwdsPalette {
	glassColor := math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.22, W: 0.36}
	if lit {
		glassColor = math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.12, W: 0.32}
	}

	p := &mwdsPalette{
		iron:   &mwdsMeshBuilder{},
		nickel: &mwdsMeshBuilder{},
		stone:  &mwdsMeshBuilder{},
		bark:   &mwdsMeshBuilder{},
		birch:  &mwdsMeshBuilder{},
		coal:   &mwdsMeshBuilder{},
		glass:  &mwdsMeshBuilder{},
		glow:   &mwdsMeshBuilder{},
	}

	p.slots = []mwdsSlot{
		{
			spec: mwdsMatSpec{
				name:      "cast_iron",
				color:     math3d.Vec4{X: 0.10, Y: 0.105, Z: 0.115, W: 1},
				roughness: 0.58,
				metallic:  0.78,
			},
			builder: p.iron,
		},
		{
			spec: mwdsMatSpec{
				name:      "nickel_trim",
				color:     math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1},
				roughness: 0.18,
				metallic:  0.95,
			},
			builder: p.nickel,
		},
		{
			spec: mwdsMatSpec{
				name:      "hearth_stone",
				color:     math3d.Vec4{X: 0.33, Y: 0.32, Z: 0.31, W: 1},
				roughness: 0.88,
				metallic:  0.03,
			},
			builder: p.stone,
		},
		{
			spec: mwdsMatSpec{
				name:      "firewood_bark",
				color:     math3d.Vec4{X: 0.48, Y: 0.35, Z: 0.24, W: 1},
				roughness: 0.86,
				metallic:  0.02,
			},
			builder: p.bark,
		},
		{
			spec: mwdsMatSpec{
				name:      "birch_wood",
				color:     math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.65, W: 1},
				roughness: 0.78,
				metallic:  0.02,
			},
			builder: p.birch,
		},
		{
			spec: mwdsMatSpec{
				name:      "charred_coal",
				color:     math3d.Vec4{X: 0.08, Y: 0.075, Z: 0.075, W: 1},
				roughness: 0.92,
				metallic:  0.04,
			},
			builder: p.coal,
		},
		{
			spec: mwdsMatSpec{
				name:        "stove_glass",
				color:       glassColor,
				roughness:   0.10,
				metallic:    0.08,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			builder: p.glass,
		},
		{
			spec: mwdsMatSpec{
				name:      "firebox_glow",
				color:     math3d.Vec4{X: 1.0, Y: 0.48, Z: 0.10, W: 1},
				roughness: 0.42,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.4, Y: 0.92, Z: 0.18},
			},
			builder: p.glow,
		},
	}

	return p
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mwdsMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mwdsMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mwdsMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mwdsNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mwdsMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mwdsMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mwdsSub(p1, p0)
	e2 := mwdsSub(p2, p0)
	n := mwdsNormalize(mwdsCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mwdsMeshBuilder) addFlatTri(p0, p1, p2 math3d.Vec3) {
	e1 := mwdsSub(p1, p0)
	e2 := mwdsSub(p2, p0)
	n := mwdsNormalize(mwdsCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with half-extents (hx, hy, hz).
func (b *mwdsMeshBuilder) addBox(cx, cy, cz, hx, hy, hz float64) {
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
func (b *mwdsMeshBuilder) addRotatedBox(cx, cy, cz, hx, hy, hz, yaw float64) {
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

// addChamferedSlab builds a rectangular hearth pad with chamfered corners and beveled top rim.
func (b *mwdsMeshBuilder) addChamferedSlab(cx, y0, y1, cz, hx, hz, chamfer float64) {
	if chamfer > hx*0.4 {
		chamfer = hx * 0.4
	}
	if chamfer > hz*0.4 {
		chamfer = hz * 0.4
	}
	bevel := math.Min(0.012, (y1-y0)*0.3)
	ring := func(inset float64) [][2]float64 {
		ax := hx - inset
		az := hz - inset
		c := math.Max(0.005, chamfer-inset*0.5)
		return [][2]float64{
			{cx - ax + c, cz + az},
			{cx + ax - c, cz + az},
			{cx + ax, cz + az - c},
			{cx + ax, cz - az + c},
			{cx + ax - c, cz - az},
			{cx - ax + c, cz - az},
			{cx - ax, cz - az + c},
			{cx - ax, cz + az - c},
		}
	}
	bot := ring(0)
	mid := ring(0)
	top := ring(bevel)
	yMid := y1 - bevel

	n := len(bot)
	for i := range n {
		j := (i + 1) % n
		// Side wall
		b.addFlatQuad(
			math3d.Vec3{X: float32(bot[i][0]), Y: float32(y0), Z: float32(bot[i][1])},
			math3d.Vec3{X: float32(bot[j][0]), Y: float32(y0), Z: float32(bot[j][1])},
			math3d.Vec3{X: float32(mid[j][0]), Y: float32(yMid), Z: float32(mid[j][1])},
			math3d.Vec3{X: float32(mid[i][0]), Y: float32(yMid), Z: float32(mid[i][1])},
		)
		// Top bevel
		b.addFlatQuad(
			math3d.Vec3{X: float32(mid[i][0]), Y: float32(yMid), Z: float32(mid[i][1])},
			math3d.Vec3{X: float32(mid[j][0]), Y: float32(yMid), Z: float32(mid[j][1])},
			math3d.Vec3{X: float32(top[j][0]), Y: float32(y1), Z: float32(top[j][1])},
			math3d.Vec3{X: float32(top[i][0]), Y: float32(y1), Z: float32(top[i][1])},
		)
	}
	// Top and bottom fans
	topCenter := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
	botCenter := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
	topRing := make([]uint32, n)
	botRing := make([]uint32, n)
	for i := range n {
		u := float32(0.5 + (top[i][0]-cx)/(2*hx))
		v := float32(0.5 + (top[i][1]-cz)/(2*hz))
		topRing[i] = b.addVertex(math3d.Vec3{X: float32(top[i][0]), Y: float32(y1), Z: float32(top[i][1])}, math3d.Vec3{Y: 1}, u, v)
		botRing[i] = b.addVertex(math3d.Vec3{X: float32(bot[i][0]), Y: float32(y0), Z: float32(bot[i][1])}, math3d.Vec3{Y: -1}, u, v)
	}
	for i := range n {
		j := (i + 1) % n
		b.addTri(topCenter, topRing[i], topRing[j])
		b.addTri(botCenter, botRing[j], botRing[i])
	}
}

type mwdsLathePt struct {
	r float64
	y float64
}

// addLathe revolves a (radius, y) profile around a vertical axis at (cx, cz).
func (b *mwdsMeshBuilder) addLathe(cx, cz float64, profile []mwdsLathePt, segs int, capBottom, capTop bool, mod func(ang float64) float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	profNR := make([]float64, rings)
	profNY := make([]float64, rings)
	for i := range rings {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case i == rings-1:
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].y - profile[i-1].y
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		profNR[i] = nr
		profNY[i] = ny
	}

	ringStart := make([]uint32, rings)
	for i, pt := range profile {
		ringStart[i] = uint32(len(b.pos))
		vc := float32(i) / float32(rings-1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			r := pt.r * scale
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(pt.y),
				Z: float32(cz + r*sa),
			}
			n := math3d.Vec3{
				X: float32(profNR[i] * ca),
				Y: float32(profNY[i]),
				Z: float32(profNR[i] * sa),
			}
			b.addVertex(p, n, float32(s)/float32(segs), vc)
		}
	}

	for i := 0; i < rings-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := 0; s < segs; s++ {
			u := uint32(s)
			v00 := r0 + u
			v01 := r0 + u + 1
			v10 := r1 + u
			v11 := r1 + u + 1
			b.addTri(v00, v10, v11)
			b.addTri(v00, v11, v01)
		}
	}

	if capBottom && profile[0].r > 1e-5 {
		pt := profile[0]
		cIdx := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(pt.y), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			r := pt.r * scale
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + r*ca), Y: float32(pt.y), Z: float32(cz + r*sa)},
				math3d.Vec3{Y: -1},
				float32(0.5+0.5*ca),
				float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(cIdx, ring[s], ring[(s+1)%segs])
		}
	}

	if capTop && profile[rings-1].r > 1e-5 {
		pt := profile[rings-1]
		cIdx := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(pt.y), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			r := pt.r * scale
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + r*ca), Y: float32(pt.y), Z: float32(cz + r*sa)},
				math3d.Vec3{Y: 1},
				float32(0.5+0.5*ca),
				float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(cIdx, ring[(s+1)%segs], ring[s])
		}
	}
}

// addCylinder builds a vertical tapered cylinder between y0 and y1.
func (b *mwdsMeshBuilder) addCylinder(cx, cz, r0, r1, y0, y1 float64, segs int, capBottom, capTop bool) {
	b.addLathe(cx, cz, []mwdsLathePt{
		{r: r0, y: y0},
		{r: r1, y: y1},
	}, segs, capBottom, capTop, nil)
}

// addTube sweeps a circular cross-section between arbitrary 3D points p0 and p1.
func (b *mwdsMeshBuilder) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, capEnds bool) {
	axis := mwdsSub(p1, p0)
	length := mwdsLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mwdsScale(axis, float32(1.0/length))
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(mwdsDot(dir, up))) > 0.92 {
		up = math3d.Vec3{X: 1}
	}
	t1 := mwdsNormalize(mwdsCross(dir, up))
	t2 := mwdsNormalize(mwdsCross(dir, t1))

	start0 := uint32(len(b.pos))
	for s := 0; s <= segs; s++ {
		ang := 2 * math.Pi * float64(s) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mwdsAdd(mwdsScale(t1, ca), mwdsScale(t2, sa))
		u := float32(s) / float32(segs)
		b.addVertex(mwdsAdd(p0, mwdsScale(radial, float32(r0))), radial, u, 0)
		b.addVertex(mwdsAdd(p1, mwdsScale(radial, float32(r1))), radial, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := start0 + uint32(s*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.addTri(i0, i2, i3)
		b.addTri(i0, i3, i1)
	}

	if capEnds {
		if r0 > 1e-5 {
			negDir := mwdsScale(dir, -1)
			c0 := b.addVertex(p0, negDir, 0.5, 0.5)
			ring := make([]uint32, segs)
			for s := range segs {
				ang := 2 * math.Pi * float64(s) / float64(segs)
				ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
				radial := mwdsAdd(mwdsScale(t1, ca), mwdsScale(t2, sa))
				ring[s] = b.addVertex(mwdsAdd(p0, mwdsScale(radial, float32(r0))), negDir, float32(0.5+0.5*float64(ca)), float32(0.5+0.5*float64(sa)))
			}
			for s := range segs {
				b.addTri(c0, ring[(s+1)%segs], ring[s])
			}
		}
		if r1 > 1e-5 {
			c1 := b.addVertex(p1, dir, 0.5, 0.5)
			ring := make([]uint32, segs)
			for s := range segs {
				ang := 2 * math.Pi * float64(s) / float64(segs)
				ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
				radial := mwdsAdd(mwdsScale(t1, ca), mwdsScale(t2, sa))
				ring[s] = b.addVertex(mwdsAdd(p1, mwdsScale(radial, float32(r1))), dir, float32(0.5+0.5*float64(ca)), float32(0.5+0.5*float64(sa)))
			}
			for s := range segs {
				b.addTri(c1, ring[s], ring[(s+1)%segs])
			}
		}
	}
}

// addPathTube sweeps a smooth connected tube along a 3D polyline.
func (b *mwdsMeshBuilder) addPathTube(pts []math3d.Vec3, radii []float64, segs int) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.addTube(pts[i], pts[i+1], radii[i], radii[i+1], segs, i == 0 || i == len(pts)-2)
	}
}

// addTorus adds a horizontal ring centered at (cx, cy, cz) with major radius R and minor radius r.
func (b *mwdsMeshBuilder) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	base := uint32(len(b.pos))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		phi := 2 * math.Pi * u
		cp, sp := math.Cos(phi), math.Sin(phi)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			theta := 2 * math.Pi * v
			ct, st := math.Cos(theta), math.Sin(theta)
			rr := majorR + minorR*ct
			p := math3d.Vec3{
				X: float32(cx + rr*cp),
				Y: float32(cy + minorR*st),
				Z: float32(cz + rr*sp),
			}
			n := math3d.Vec3{
				X: float32(ct * cp),
				Y: float32(st),
				Z: float32(ct * sp),
			}
			b.addVertex(p, n, float32(u), float32(v))
		}
	}
	stride := uint32(minSegs + 1)
	for i := range majSegs {
		for j := range minSegs {
			v00 := base + uint32(i)*stride + uint32(j)
			v10 := base + uint32(i+1)*stride + uint32(j)
			v01 := v00 + 1
			v11 := v10 + 1
			b.addTri(v00, v11, v10)
			b.addTri(v00, v01, v11)
		}
	}
}

// addSphere adds a UV sphere (optionally squashed in Y) at (cx, cy, cz).
func (b *mwdsMeshBuilder) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(b.pos))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		theta := math.Pi * v
		st, ct := math.Sin(theta), math.Cos(theta)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			phi := 2 * math.Pi * u
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := st * cp
			ny := ct
			nz := st * sp
			p := math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			}
			n := math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-4)),
				Y: float32(ny / math.Max(ry, 1e-4)),
				Z: float32(nz / math.Max(rz, 1e-4)),
			}
			b.addVertex(p, n, float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for i := range rings {
		for j := range segs {
			v00 := base + uint32(i)*stride + uint32(j)
			v10 := base + uint32(i+1)*stride + uint32(j)
			v01 := v00 + 1
			v11 := v10 + 1
			b.addTri(v00, v11, v10)
			b.addTri(v00, v01, v11)
		}
	}
}

// addCurvedPanel builds a vertical cylindrical arc shell (e.g., curved Nordic stove glass).
func (b *mwdsMeshBuilder) addCurvedPanel(cx, cz, radius, y0, y1, angStart, angEnd float64, segs int) {
	if segs < 2 {
		return
	}
	base := uint32(len(b.pos))
	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		ang := angStart + (angEnd-angStart)*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		x := float32(cx + radius*ca)
		z := float32(cz + radius*sa)
		n := math3d.Vec3{X: float32(ca), Y: 0, Z: float32(sa)}
		b.addVertex(math3d.Vec3{X: x, Y: float32(y0), Z: z}, n, float32(t), 0)
		b.addVertex(math3d.Vec3{X: x, Y: float32(y1), Z: z}, n, float32(t), 1)
	}
	for s := range segs {
		i0 := base + uint32(s*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.addTri(i0, i2, i3)
		b.addTri(i0, i3, i1)
	}
}

// addFlameTongue builds a stylized tapering flame plume at (cx, y0, cz).
func (b *mwdsMeshBuilder) addFlameTongue(cx, y0, cz, radius, height, leanX, leanZ float64, segs int) {
	layers := 6
	ringStart := make([]uint32, layers)
	for i := range layers {
		t := float64(i) / float64(layers-1)
		r := radius * math.Sin(math.Pi*(0.15+0.85*(1-t))) * (1 - 0.72*t*t)
		if i == layers-1 {
			r = 0.002
		}
		y := y0 + height*t
		ox := cx + leanX*t*t + math.Sin(t*math.Pi*1.5)*radius*0.25
		oz := cz + leanZ*t*t
		ringStart[i] = uint32(len(b.pos))
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(ox + r*ca),
				Y: float32(y),
				Z: float32(oz + r*sa),
			}
			n := math3d.Vec3{X: float32(ca), Y: 0.25, Z: float32(sa)}
			b.addVertex(p, n, float32(s)/float32(segs), float32(t))
		}
	}
	for i := 0; i < layers-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := range segs {
			u := uint32(s)
			b.addTri(r0+u, r1+u, r1+u+1)
			b.addTri(r0+u, r1+u+1, r0+u+1)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared detail builders (firewood logs, embers/flames, stovepipe flue, kettle)
// -----------------------------------------------------------------------------

func mwdsAddFirewoodLog(pal *mwdsPalette, p0, p1 math3d.Vec3, radius float64, segs int) {
	// Outer bark cylinder without end caps, then pale birch cut-wood end discs.
	pal.bark.addTube(p0, p1, radius, radius*0.95, segs, false)

	axis := mwdsSub(p1, p0)
	l := mwdsLen(axis)
	if l < 1e-6 {
		return
	}
	dir := mwdsScale(axis, float32(1.0/l))
	capThick := float32(0.004)
	pal.birch.addTube(p0, mwdsAdd(p0, mwdsScale(dir, capThick)), radius*0.97, radius*0.97, segs, true)
	pal.birch.addTube(mwdsSub(p1, mwdsScale(dir, capThick)), p1, radius*0.93, radius*0.93, segs, true)
}

func mwdsAddFireboxContents(pal *mwdsPalette, rng *mwdsRNG, cx, yBase, cz, radius float64, lit bool) {
	// Bed of charred coal chunks.
	coalCount := 10
	for i := range coalCount {
		ang := 2*math.Pi*float64(i)/float64(coalCount) + rng.rangeF(-0.22, 0.22)
		dist := radius * rng.rangeF(0.15, 0.72)
		rx := radius * rng.rangeF(0.18, 0.30)
		ry := rx * rng.rangeF(0.55, 0.85)
		pal.coal.addSphere(cx+dist*math.Cos(ang), yBase+ry*0.7, cz+dist*math.Sin(ang), rx, ry, rx*0.9, 5, 7)
	}

	// Crossed logs inside firebox.
	logLen := radius * 1.45
	logR := radius * 0.20
	for i := range 3 {
		yaw := float64(i)*1.05 + rng.rangeF(-0.2, 0.2)
		dx := math.Cos(yaw) * logLen * 0.5
		dz := math.Sin(yaw) * logLen * 0.5
		y0 := yBase + logR + float64(i)*logR*0.45
		y1 := y0 + rng.rangeF(0.02, 0.06)
		p0 := math3d.Vec3{X: float32(cx - dx), Y: float32(y0), Z: float32(cz - dz)}
		p1 := math3d.Vec3{X: float32(cx + dx), Y: float32(y1), Z: float32(cz + dz)}
		mwdsAddFirewoodLog(pal, p0, p1, logR, 8)
	}

	if !lit {
		return
	}

	// Glowing ember bed and stylized flame tongues.
	pal.glow.addSphere(cx, yBase+0.022, cz, radius*0.76, 0.032, radius*0.70, 6, 10)
	for i := range 5 {
		ang := 2*math.Pi*float64(i)/5.0 + rng.rangeF(-0.25, 0.25)
		dist := radius * rng.rangeF(0.05, 0.45)
		flH := radius * rng.rangeF(0.85, 1.45)
		flR := radius * rng.rangeF(0.16, 0.26)
		pal.glow.addFlameTongue(
			cx+dist*math.Cos(ang),
			yBase+0.03,
			cz+dist*math.Sin(ang),
			flR,
			flH,
			rng.rangeF(-0.025, 0.025),
			rng.rangeF(-0.025, 0.025),
			8,
		)
	}
}

func mwdsAddStovepipe(pal *mwdsPalette, cx, cz, y0, y1, radius float64, segments int) {
	// Base flue collar flange.
	pal.iron.addCylinder(cx, cz, radius*1.28, radius*1.12, y0, y0+0.045, 20, true, true)
	span := y1 - (y0 + 0.04)
	if span <= 0.05 {
		return
	}
	if segments < 1 {
		segments = 1
	}
	segH := span / float64(segments)
	for i := range segments {
		sy0 := y0 + 0.04 + float64(i)*segH
		sy1 := sy0 + segH
		r := radius * (1.0 - float64(i%2)*0.018)
		pal.iron.addCylinder(cx, cz, r, r, sy0, sy1, 20, false, i == segments-1)
		if i > 0 {
			// Overlapping crimp ring between segments.
			pal.iron.addTorus(cx, sy0, cz, r*1.04, 0.009, 20, 8)
		}
	}

	// Damper rod and nickel key handle.
	damperY := y0 + span*0.28
	pal.nickel.addTube(
		math3d.Vec3{X: float32(cx - radius*1.15), Y: float32(damperY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + radius*1.62), Y: float32(damperY), Z: float32(cz)},
		0.007, 0.007, 8, true,
	)
	pal.nickel.addTorus(cx+radius*1.72, damperY, cz, 0.024, 0.006, 12, 6)

	// Top ceiling escutcheon collar.
	pal.iron.addCylinder(cx, cz, radius*1.42, radius*1.42, y1-0.024, y1, 20, true, true)
	pal.nickel.addTorus(cx, y1-0.024, cz, radius*1.36, 0.007, 20, 8)
}

func mwdsAddKettle(pal *mwdsPalette, cx, yBase, cz, scale float64) {
	s := scale
	// Kettle bulbous body via lathe.
	pal.iron.addLathe(cx, cz, []mwdsLathePt{
		{r: 0.085 * s, y: yBase},
		{r: 0.115 * s, y: yBase + 0.045*s},
		{r: 0.110 * s, y: yBase + 0.095*s},
		{r: 0.072 * s, y: yBase + 0.140*s},
		{r: 0.068 * s, y: yBase + 0.155*s},
		{r: 0.048 * s, y: yBase + 0.175*s},
		{r: 0.015 * s, y: yBase + 0.184*s},
	}, 18, true, true, nil)

	// Nickel lid finial knob.
	pal.nickel.addSphere(cx, yBase+0.194*s, cz, 0.016*s, 0.014*s, 0.016*s, 6, 10)

	// Curved pouring spout (+X).
	pal.iron.addPathTube([]math3d.Vec3{
		{X: float32(cx + 0.095*s), Y: float32(yBase + 0.065*s), Z: float32(cz)},
		{X: float32(cx + 0.145*s), Y: float32(yBase + 0.105*s), Z: float32(cz)},
		{X: float32(cx + 0.172*s), Y: float32(yBase + 0.162*s), Z: float32(cz)},
	}, []float64{0.020 * s, 0.015 * s, 0.011 * s}, 10)

	// Arched bail handle.
	var handlePts []math3d.Vec3
	var handleRadii []float64
	steps := 10
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := math.Pi * t
		hx := cx + math.Cos(ang)*0.105*s
		hy := yBase + 0.130*s + math.Sin(ang)*0.115*s
		handlePts = append(handlePts, math3d.Vec3{X: float32(hx), Y: float32(hy), Z: float32(cz)})
		handleRadii = append(handleRadii, 0.006*s)
	}
	pal.iron.addPathTube(handlePts, handleRadii, 8)
	pal.nickel.addTube(
		math3d.Vec3{X: float32(cx - 0.035*s), Y: float32(yBase + 0.244*s), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + 0.035*s), Y: float32(yBase + 0.244*s), Z: float32(cz)},
		0.012*s, 0.012*s, 10, true,
	)
}

// -----------------------------------------------------------------------------
// Style 1: Antique Cast-Iron Potbelly Stove
// -----------------------------------------------------------------------------

func mwdsBuildPotbelly(pal *mwdsPalette, rng *mwdsRNG, lit bool) {
	// Stone hearth pad (0.86 x 0.86 x 0.055).
	pal.stone.addChamferedSlab(0, 0, 0.055, 0, 0.43, 0.43, 0.11)

	// 4 cabriole legs sweeping from hearth pad up to base skirt.
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := []math3d.Vec3{
			{X: float32(0.285 * ca), Y: 0.055, Z: float32(0.285 * sa)},
			{X: float32(0.260 * ca), Y: 0.105, Z: float32(0.260 * sa)},
			{X: float32(0.290 * ca), Y: 0.165, Z: float32(0.290 * sa)},
			{X: float32(0.215 * ca), Y: 0.225, Z: float32(0.215 * sa)},
		}
		pal.iron.addPathTube(pts, []float64{0.024, 0.020, 0.026, 0.022}, 10)
		// Claw foot pad.
		pal.iron.addSphere(0.295*ca, 0.068, 0.295*sa, 0.030, 0.018, 0.030, 5, 8)
	}

	// Lower ash-pan skirt and protruding ash drawer.
	pal.iron.addLathe(0, 0, []mwdsLathePt{
		{r: 0.245, y: 0.205},
		{r: 0.262, y: 0.230},
		{r: 0.225, y: 0.340},
	}, 24, true, true, nil)

	// Ash drawer protruding on +Z.
	pal.iron.addBox(0, 0.275, 0.245, 0.095, 0.042, 0.052)
	pal.nickel.addBox(0, 0.275, 0.299, 0.084, 0.032, 0.006)
	pal.nickel.addSphere(0, 0.275, 0.316, 0.016, 0.016, 0.016, 6, 10)
	// Twin draft vents on ash drawer.
	pal.iron.addBox(-0.048, 0.275, 0.303, 0.018, 0.012, 0.005)
	pal.iron.addBox(0.048, 0.275, 0.303, 0.018, 0.012, 0.005)

	// Bulbous ribbed fire-bowl belly.
	ribMod := func(ang float64) float64 {
		return 1.0 + 0.032*math.Cos(16*ang)
	}
	pal.iron.addLathe(0, 0, []mwdsLathePt{
		{r: 0.220, y: 0.340},
		{r: 0.268, y: 0.440},
		{r: 0.292, y: 0.560},
		{r: 0.280, y: 0.680},
		{r: 0.236, y: 0.800},
		{r: 0.214, y: 0.940},
		{r: 0.232, y: 1.030},
		{r: 0.258, y: 1.065},
		{r: 0.250, y: 1.105},
	}, 32, true, true, ribMod)

	// Decorative nickel waist band & upper crown ring.
	pal.nickel.addTorus(0, 0.565, 0, 0.298, 0.012, 32, 10)
	pal.nickel.addTorus(0, 0.945, 0, 0.220, 0.010, 28, 8)
	pal.nickel.addTorus(0, 1.072, 0, 0.262, 0.011, 32, 10)

	// Firebox door assembly on +Z face (y=0.52..0.82).
	doorZ := 0.268
	// Outer door surround frame.
	pal.iron.addBox(0, 0.805, doorZ, 0.130, 0.020, 0.034)      // top rail
	pal.iron.addBox(0, 0.515, doorZ, 0.130, 0.020, 0.034)      // bottom rail
	pal.iron.addBox(-0.112, 0.660, doorZ, 0.020, 0.145, 0.034) // left stile
	pal.iron.addBox(0.112, 0.660, doorZ, 0.020, 0.145, 0.034)  // right stile
	// Mullion crossbars over mica window.
	pal.iron.addBox(0, 0.660, doorZ+0.014, 0.100, 0.010, 0.012)
	pal.iron.addBox(-0.038, 0.660, doorZ+0.014, 0.009, 0.125, 0.012)
	pal.iron.addBox(0.038, 0.660, doorZ+0.014, 0.009, 0.125, 0.012)
	// Hinges on left, nickel latch on right.
	pal.nickel.addCylinder(-0.132, doorZ+0.016, 0.010, 0.010, 0.56, 0.61, 10, true, true)
	pal.nickel.addCylinder(-0.132, doorZ+0.016, 0.010, 0.010, 0.71, 0.76, 10, true, true)
	pal.nickel.addBox(0.135, 0.660, doorZ+0.022, 0.014, 0.042, 0.012)
	pal.nickel.addTube(
		math3d.Vec3{X: 0.138, Y: 0.660, Z: float32(doorZ + 0.025)},
		math3d.Vec3{X: 0.168, Y: 0.638, Z: float32(doorZ + 0.048)},
		0.009, 0.011, 8, true,
	)

	// Translucent mica viewing glass panes.
	pal.glass.addBox(0, 0.660, doorZ+0.002, 0.095, 0.124, 0.004)

	// Interior firebox backing, coals, logs, and glowing flames.
	mwdsAddFireboxContents(pal, rng, 0, 0.535, 0.165, 0.115, lit)
	if lit {
		// Warm glowing firebox window backlight plane right behind the mica glass.
		pal.glow.addBox(0, 0.655, doorZ-0.026, 0.088, 0.112, 0.008)
	}

	// Top boiling plate & burner lid ring.
	pal.iron.addCylinder(0, 0.02, 0.145, 0.145, 1.105, 1.116, 22, true, true)
	pal.nickel.addTorus(0, 1.116, 0.02, 0.142, 0.006, 22, 8)
	// Cast-iron tea kettle on the top boiling plate.
	mwdsAddKettle(pal, 0.02, 1.116, 0.045, 0.92)

	// Tall segmented stovepipe flue rising from rear-top collar up to 2.10m.
	mwdsAddStovepipe(pal, 0, -0.145, 1.100, 2.100, 0.072, 3)

	// Small stack of split firewood on the right-front corner of the hearth pad.
	for i := range 3 {
		ox := 0.305 + float64(i%2)*0.055 + rng.rangeF(-0.008, 0.008)
		oy := 0.082 + float64(i/2)*0.048
		oz := 0.16 + rng.rangeF(-0.02, 0.02)
		yaw := rng.rangeF(-0.14, 0.14)
		dx := math.Sin(yaw) * 0.14
		dz := math.Cos(yaw) * 0.14
		mwdsAddFirewoodLog(
			pal,
			math3d.Vec3{X: float32(ox - dx), Y: float32(oy), Z: float32(oz - dz)},
			math3d.Vec3{X: float32(ox + dx), Y: float32(oy), Z: float32(oz + dz)},
			0.028, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Homestead Wood-Burning Cookstove Range
// -----------------------------------------------------------------------------

func mwdsBuildRange(pal *mwdsPalette, rng *mwdsRNG, lit bool) {
	// Wide chamfered stone hearth pad (1.38 x 0.80 x 0.05).
	pal.stone.addChamferedSlab(0, 0, 0.050, 0, 0.69, 0.40, 0.07)

	// Shift stove body slightly left (-X) so the birch firewood basket sits neatly on the right (+X).
	sx := -0.16

	// 4 ornate cast-iron legs under the range body.
	legOffsets := [][2]float64{
		{sx - 0.40, -0.26},
		{sx + 0.40, -0.26},
		{sx - 0.40, 0.26},
		{sx + 0.40, 0.26},
	}
	for _, lo := range legOffsets {
		dx := 0.025
		if lo[0] < sx {
			dx = -0.025
		}
		dz := 0.025
		if lo[1] < 0 {
			dz = -0.025
		}
		pts := []math3d.Vec3{
			{X: float32(lo[0] + dx), Y: 0.050, Z: float32(lo[1] + dz)},
			{X: float32(lo[0] + dx*1.4), Y: 0.125, Z: float32(lo[1] + dz*1.4)},
			{X: float32(lo[0]), Y: 0.220, Z: float32(lo[1])},
		}
		pal.iron.addPathTube(pts, []float64{0.028, 0.032, 0.030}, 10)
	}

	// Base apron skirt & nickel corner trim.
	pal.iron.addBox(sx, 0.235, 0, 0.445, 0.032, 0.305)
	pal.nickel.addBox(sx, 0.225, 0.310, 0.435, 0.012, 0.008)

	// Main cast-iron cookstove cabinet (y=0.25..0.84).
	pal.iron.addBox(sx, 0.545, -0.015, 0.435, 0.295, 0.285)

	// Left firebox door with mica peep window & draft slider.
	fbX := sx - 0.255
	pal.iron.addBox(fbX, 0.655, 0.285, 0.135, 0.125, 0.022)
	pal.nickel.addBox(fbX, 0.772, 0.298, 0.128, 0.010, 0.008)
	pal.nickel.addBox(fbX, 0.538, 0.298, 0.128, 0.010, 0.008)
	// Mica viewing window & glowing firebox behind it.
	pal.glass.addBox(fbX, 0.665, 0.302, 0.072, 0.058, 0.004)
	mwdsAddFireboxContents(pal, rng, fbX, 0.580, 0.205, 0.085, lit)
	if lit {
		pal.glow.addBox(fbX, 0.665, 0.286, 0.068, 0.054, 0.008)
	}
	// Firebox nickel spring handle.
	pal.nickel.addTube(
		math3d.Vec3{X: float32(fbX + 0.105), Y: 0.615, Z: 0.318},
		math3d.Vec3{X: float32(fbX + 0.105), Y: 0.715, Z: 0.318},
		0.010, 0.010, 8, true,
	)

	// Lower ash cleanout door below firebox.
	pal.iron.addBox(fbX, 0.395, 0.285, 0.135, 0.095, 0.022)
	pal.nickel.addBox(fbX, 0.395, 0.302, 0.065, 0.014, 0.008)

	// Right oven door with nickel trim panel, bar handle & temperature dial.
	ovX := sx + 0.145
	pal.iron.addBox(ovX, 0.535, 0.285, 0.235, 0.215, 0.024)
	pal.nickel.addBox(ovX, 0.738, 0.300, 0.220, 0.012, 0.008)
	pal.nickel.addBox(ovX, 0.332, 0.300, 0.220, 0.012, 0.008)
	pal.nickel.addBox(ovX-0.214, 0.535, 0.300, 0.012, 0.210, 0.008)
	pal.nickel.addBox(ovX+0.214, 0.535, 0.300, 0.012, 0.210, 0.008)
	// Horizontal oven bar handle.
	pal.nickel.addTube(
		math3d.Vec3{X: float32(ovX - 0.155), Y: 0.688, Z: 0.332},
		math3d.Vec3{X: float32(ovX + 0.155), Y: 0.688, Z: 0.332},
		0.011, 0.011, 10, true,
	)
	pal.nickel.addBox(ovX-0.140, 0.688, 0.315, 0.010, 0.012, 0.018)
	pal.nickel.addBox(ovX+0.140, 0.688, 0.315, 0.010, 0.012, 0.018)

	// Oven temperature dial (circular nickel bezel + glass face + needle).
	pal.nickel.addTube(
		math3d.Vec3{X: float32(ovX), Y: 0.535, Z: 0.296},
		math3d.Vec3{X: float32(ovX), Y: 0.535, Z: 0.314},
		0.056, 0.056, 18, true,
	)
	pal.glass.addTube(
		math3d.Vec3{X: float32(ovX), Y: 0.535, Z: 0.314},
		math3d.Vec3{X: float32(ovX), Y: 0.535, Z: 0.319},
		0.044, 0.044, 16, true,
	)
	pal.iron.addRotatedBox(ovX+0.010, 0.542, 0.317, 0.022, 0.004, 0.003, 0.55)

	// Overhanging cooktop deck & front nickel towel rail.
	pal.iron.addBox(sx, 0.858, 0.005, 0.475, 0.024, 0.325)
	pal.nickel.addBox(sx, 0.858, 0.334, 0.478, 0.016, 0.008)
	// Full-width towel rail.
	pal.nickel.addTube(
		math3d.Vec3{X: float32(sx - 0.445), Y: 0.842, Z: 0.378},
		math3d.Vec3{X: float32(sx + 0.445), Y: 0.842, Z: 0.378},
		0.010, 0.010, 10, true,
	)
	pal.nickel.addBox(sx-0.420, 0.842, 0.354, 0.010, 0.012, 0.026)
	pal.nickel.addBox(sx+0.420, 0.842, 0.354, 0.010, 0.012, 0.026)

	// 4 cast-iron burner lids on cooktop.
	burners := [][2]float64{
		{sx - 0.27, 0.11},
		{sx - 0.27, -0.11},
		{sx + 0.02, 0.11},
		{sx + 0.02, -0.11},
	}
	for _, bp := range burners {
		pal.iron.addCylinder(bp[0], bp[1], 0.095, 0.095, 0.882, 0.892, 18, true, true)
		pal.nickel.addTorus(bp[0], 0.892, bp[1], 0.092, 0.005, 18, 6)
	}
	// Cast-iron kettle on the back-left burner.
	mwdsAddKettle(pal, sx-0.27, 0.892, -0.11, 0.82)

	// Rear splashback & overhead warming shelf (y=0.88..1.42).
	pal.iron.addBox(sx, 1.140, -0.285, 0.455, 0.260, 0.024)
	pal.nickel.addBox(sx-0.440, 1.140, -0.262, 0.016, 0.255, 0.014)
	pal.nickel.addBox(sx+0.440, 1.140, -0.262, 0.016, 0.255, 0.014)
	// Overhead warming shelf with twin warming closet doors.
	pal.iron.addBox(sx, 1.370, -0.165, 0.458, 0.072, 0.138)
	pal.nickel.addBox(sx, 1.442, -0.024, 0.460, 0.012, 0.008)
	pal.nickel.addBox(sx-0.210, 1.370, -0.024, 0.165, 0.048, 0.008)
	pal.nickel.addBox(sx+0.210, 1.370, -0.024, 0.165, 0.048, 0.008)
	pal.nickel.addSphere(sx-0.080, 1.370, -0.010, 0.011, 0.011, 0.011, 5, 8)
	pal.nickel.addSphere(sx+0.080, 1.370, -0.010, 0.011, 0.011, 0.011, 5, 8)

	// Rear stovepipe flue rising from cooktop to 1.65m.
	mwdsAddStovepipe(pal, sx+0.24, -0.18, 0.880, 1.650, 0.068, 2)

	// Right-side cast-iron firewood basket filled with stacked birch logs.
	bx := 0.48
	bz := 0.02
	// Basket U-cradle hoops.
	for _, dz := range []float64{-0.15, 0.15} {
		var hoop []math3d.Vec3
		var radii []float64
		for i := 0; i <= 10; i++ {
			t := float64(i) / 10.0
			ang := math.Pi + math.Pi*t
			hx := bx + math.Cos(ang)*0.165
			hy := 0.235 + math.Sin(ang)*0.155
			hoop = append(hoop, math3d.Vec3{X: float32(hx), Y: float32(hy), Z: float32(bz + dz)})
			radii = append(radii, 0.010)
		}
		pal.iron.addPathTube(hoop, radii, 8)
		// Basket legs to hearth pad.
		pal.iron.addTube(
			math3d.Vec3{X: float32(bx - 0.11), Y: 0.050, Z: float32(bz + dz)},
			math3d.Vec3{X: float32(bx - 0.09), Y: 0.110, Z: float32(bz + dz)},
			0.010, 0.010, 8, true,
		)
		pal.iron.addTube(
			math3d.Vec3{X: float32(bx + 0.11), Y: 0.050, Z: float32(bz + dz)},
			math3d.Vec3{X: float32(bx + 0.09), Y: 0.110, Z: float32(bz + dz)},
			0.010, 0.010, 8, true,
		)
	}
	// Longitudinal basket bars.
	for _, off := range [][2]float64{{-0.16, 0.22}, {-0.10, 0.11}, {0, 0.085}, {0.10, 0.11}, {0.16, 0.22}} {
		pal.iron.addTube(
			math3d.Vec3{X: float32(bx + off[0]), Y: float32(off[1]), Z: float32(bz - 0.165)},
			math3d.Vec3{X: float32(bx + off[0]), Y: float32(off[1]), Z: float32(bz + 0.165)},
			0.008, 0.008, 8, true,
		)
	}

	// Stacked birch firewood logs inside basket.
	rows := []struct {
		y     float64
		count int
		span  float64
	}{
		{0.125, 3, 0.15},
		{0.185, 4, 0.21},
		{0.245, 3, 0.16},
		{0.300, 2, 0.09},
	}
	for _, row := range rows {
		for j := range row.count {
			t := 0.5
			if row.count > 1 {
				t = float64(j) / float64(row.count-1)
			}
			lx := bx + (t-0.5)*row.span + rng.rangeF(-0.008, 0.008)
			ly := row.y + rng.rangeF(-0.005, 0.005)
			halfLen := 0.185 + rng.rangeF(-0.015, 0.015)
			yaw := rng.rangeF(-0.06, 0.06)
			dx := math.Sin(yaw) * halfLen
			dz := math.Cos(yaw) * halfLen
			mwdsAddFirewoodLog(
				pal,
				math3d.Vec3{X: float32(lx - dx), Y: float32(ly), Z: float32(bz - dz)},
				math3d.Vec3{X: float32(lx + dx), Y: float32(ly), Z: float32(bz + dz)},
				0.030, 8,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Nordic Modern Glass-Door Woodstove
// -----------------------------------------------------------------------------

func mwdsBuildNordic(pal *mwdsPalette, rng *mwdsRNG, lit bool) {
	// Sleek dark-slate hearth pad (0.78 x 0.68 x 0.032).
	pal.stone.addChamferedSlab(0, 0, 0.032, 0, 0.39, 0.34, 0.10)

	// Cylindrical matte-black steel stove body radius.
	bodyR := 0.245

	// Recessed plinth base (y=0.032..0.078).
	pal.iron.addCylinder(0, -0.02, bodyR*0.92, bodyR*0.96, 0.032, 0.078, 28, true, true)

	// Under-hearth log niche (y=0.078..0.440): back/side curved steel walls open at the front (+Z).
	// Build curved outer wall covering back 230 degrees (from -0.25*pi to +1.25*pi around -Z).
	nicheWallSegs := 18
	for s := range nicheWallSegs {
		a0 := -math.Pi*0.18 - float64(s)*(math.Pi*1.36/float64(nicheWallSegs))
		a1 := -math.Pi*0.18 - float64(s+1)*(math.Pi*1.36/float64(nicheWallSegs))
		rOut := bodyR
		rIn := bodyR - 0.026
		x0o, z0o := rOut*math.Cos(a0), -0.02+rOut*math.Sin(a0)
		x1o, z1o := rOut*math.Cos(a1), -0.02+rOut*math.Sin(a1)
		x0i, z0i := rIn*math.Cos(a0), -0.02+rIn*math.Sin(a0)
		x1i, z1i := rIn*math.Cos(a1), -0.02+rIn*math.Sin(a1)
		// Outer face
		pal.iron.addFlatQuad(
			math3d.Vec3{X: float32(x0o), Y: 0.078, Z: float32(z0o)},
			math3d.Vec3{X: float32(x1o), Y: 0.078, Z: float32(z1o)},
			math3d.Vec3{X: float32(x1o), Y: 0.440, Z: float32(z1o)},
			math3d.Vec3{X: float32(x0o), Y: 0.440, Z: float32(z0o)},
		)
		// Inner face
		pal.iron.addFlatQuad(
			math3d.Vec3{X: float32(x1i), Y: 0.078, Z: float32(z1i)},
			math3d.Vec3{X: float32(x0i), Y: 0.078, Z: float32(z0i)},
			math3d.Vec3{X: float32(x0i), Y: 0.440, Z: float32(z0i)},
			math3d.Vec3{X: float32(x1i), Y: 0.440, Z: float32(z1i)},
		)
	}
	// Front vertical stile posts flanking the log niche.
	pal.iron.addBox(-0.185, 0.259, 0.125, 0.018, 0.181, 0.028)
	pal.iron.addBox(0.185, 0.259, 0.125, 0.018, 0.181, 0.028)

	// Stacked birch firewood logs inside under-hearth niche.
	nicheRows := []struct {
		y     float64
		count int
		span  float64
	}{
		{0.118, 4, 0.23},
		{0.182, 4, 0.22},
		{0.246, 3, 0.16},
		{0.310, 3, 0.15},
	}
	for _, row := range nicheRows {
		for j := range row.count {
			t := 0.5
			if row.count > 1 {
				t = float64(j) / float64(row.count-1)
			}
			lx := (t-0.5)*row.span + rng.rangeF(-0.008, 0.008)
			ly := row.y + rng.rangeF(-0.004, 0.004)
			yaw := rng.rangeF(-0.07, 0.07)
			dx := math.Sin(yaw) * 0.145
			dz := math.Cos(yaw) * 0.145
			mwdsAddFirewoodLog(
				pal,
				math3d.Vec3{X: float32(lx - dx), Y: float32(ly), Z: float32(0.01 - dz)},
				math3d.Vec3{X: float32(lx + dx), Y: float32(ly), Z: float32(0.01 + dz)},
				0.030, 8,
			)
		}
	}

	// Hearth divider deck between log niche and firebox (y=0.440..0.485).
	pal.iron.addCylinder(0, -0.02, bodyR, bodyR, 0.440, 0.485, 28, true, true)
	// Brushed-nickel air-wash intake slider on the divider deck.
	pal.nickel.addBox(0, 0.462, bodyR-0.012, 0.048, 0.009, 0.014)

	// Upper firebox chamber back/side steel jacket (y=0.485..1.185), open across front 110-degree arc.
	boxSegs := 18
	for s := range boxSegs {
		// Map angles so the opening faces +Z (ang = +pi/2).
		ang0 := math.Pi*0.81 + float64(s)*(math.Pi*1.38/float64(boxSegs))
		ang1 := math.Pi*0.81 + float64(s+1)*(math.Pi*1.38/float64(boxSegs))
		rOut := bodyR
		rIn := bodyR - 0.028
		x0o, z0o := rOut*math.Cos(ang0), -0.02+rOut*math.Sin(ang0)
		x1o, z1o := rOut*math.Cos(ang1), -0.02+rOut*math.Sin(ang1)
		x0i, z0i := rIn*math.Cos(ang0), -0.02+rIn*math.Sin(ang0)
		x1i, z1i := rIn*math.Cos(ang1), -0.02+rIn*math.Sin(ang1)
		pal.iron.addFlatQuad(
			math3d.Vec3{X: float32(x0o), Y: 0.485, Z: float32(z0o)},
			math3d.Vec3{X: float32(x0o), Y: 1.185, Z: float32(z0o)},
			math3d.Vec3{X: float32(x1o), Y: 1.185, Z: float32(z1o)},
			math3d.Vec3{X: float32(x1o), Y: 0.485, Z: float32(z1o)},
		)
		pal.iron.addFlatQuad(
			math3d.Vec3{X: float32(x1i), Y: 0.485, Z: float32(z1i)},
			math3d.Vec3{X: float32(x0i), Y: 0.485, Z: float32(z0i)},
			math3d.Vec3{X: float32(x0i), Y: 1.185, Z: float32(z0i)},
			math3d.Vec3{X: float32(x1i), Y: 1.185, Z: float32(z1i)},
		)
	}

	// Curved panoramic glass viewing door across the front arc (ang = 0.21*pi .. 0.79*pi).
	angLeft := math.Pi * 0.79
	angRight := math.Pi * 0.21
	pal.glass.addCurvedPanel(0, -0.02, bodyR-0.004, 0.525, 1.145, angRight, angLeft, 14)

	// Sleek vertical door frame stiles and top/bottom curved door bezels.
	pal.iron.addBox(bodyR*math.Cos(angLeft), 0.835, -0.02+bodyR*math.Sin(angLeft), 0.020, 0.345, 0.020)
	pal.iron.addBox(bodyR*math.Cos(angRight), 0.835, -0.02+bodyR*math.Sin(angRight), 0.020, 0.345, 0.020)
	pal.iron.addCylinder(0, -0.02, bodyR+0.004, bodyR+0.004, 0.485, 0.525, 28, false, true)
	pal.iron.addCylinder(0, -0.02, bodyR+0.004, bodyR+0.004, 1.145, 1.195, 28, true, true)

	// Brushed-nickel vertical Scandinavian door handle on the right stile.
	hx := (bodyR + 0.028) * math.Cos(angRight-0.04)
	hz := -0.02 + (bodyR+0.028)*math.Sin(angRight-0.04)
	pal.nickel.addTube(
		math3d.Vec3{X: float32(hx), Y: 0.720, Z: float32(hz)},
		math3d.Vec3{X: float32(hx), Y: 0.990, Z: float32(hz)},
		0.009, 0.009, 10, true,
	)
	pal.nickel.addTube(
		math3d.Vec3{X: float32(hx * 0.90), Y: 0.745, Z: float32(-0.02 + (hz+0.02)*0.90)},
		math3d.Vec3{X: float32(hx), Y: 0.745, Z: float32(hz)},
		0.007, 0.007, 8, true,
	)
	pal.nickel.addTube(
		math3d.Vec3{X: float32(hx * 0.90), Y: 0.965, Z: float32(-0.02 + (hz+0.02)*0.90)},
		math3d.Vec3{X: float32(hx), Y: 0.965, Z: float32(hz)},
		0.007, 0.007, 8, true,
	)

	// Interior firebox: glowing birch logs & tall flames clearly visible through curved glass.
	mwdsAddFireboxContents(pal, rng, 0, 0.495, 0.02, 0.145, lit)
	if lit {
		// Tall central Scandinavian flame plume inside the viewing chamber.
		pal.glow.addFlameTongue(0, 0.54, 0.03, 0.055, 0.36, rng.rangeF(-0.02, 0.02), rng.rangeF(-0.01, 0.02), 10)
	}

	// Shadow-gap convection top cap (y=1.195..1.315).
	pal.iron.addCylinder(0, -0.02, bodyR*0.86, bodyR*0.86, 1.195, 1.245, 28, true, true)
	pal.iron.addCylinder(0, -0.02, bodyR*1.01, bodyR*0.99, 1.245, 1.315, 28, true, true)
	pal.nickel.addTorus(0, 1.245, -0.02, bodyR*0.97, 0.005, 28, 8)

	// Sleek vertical center flue pipe rising to 2.05m.
	mwdsAddStovepipe(pal, 0, -0.02, 1.310, 2.050, 0.075, 2)
}

// -----------------------------------------------------------------------------
// Assembly, scaling, grounding, and GLB export
// -----------------------------------------------------------------------------

func mwdsBuild(opts mwdsOptions) (*scenemodel.Built, mwdsReport, error) {
	defW, defD, defH := mwdsDefaultDims(opts.Style)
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

	rng := mwdsNewRNG(opts.Seed)
	pal := mwdsNewPalette(opts.Lit)

	switch opts.Style {
	case "potbelly":
		mwdsBuildPotbelly(pal, rng, opts.Lit)
	case "range":
		mwdsBuildRange(pal, rng, opts.Lit)
	case "nordic":
		mwdsBuildNordic(pal, rng, opts.Lit)
	default:
		return nil, mwdsReport{}, fmt.Errorf("gen mesh woodstove: unknown style %q", opts.Style)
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
			b.nrm[i] = mwdsNormalize(math3d.Vec3{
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
				DoubleSided: sl.spec.doubleSided || sl.spec.name == "cast_iron",
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mwdsCleanZero(bMin[axis])
		bMax[axis] = mwdsCleanZero(bMax[axis])
	}

	nodeName := "woodstove_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mwdsReport{}, err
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

	rep := mwdsReport{
		Style:       opts.Style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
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

func mwdsWriteGLB(outPath string, opts mwdsOptions) (mwdsReport, error) {
	built, rep, err := mwdsBuild(opts)
	if err != nil {
		return mwdsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwdsReport{}, fmt.Errorf("gen mesh woodstove: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwdsReport{}, err
	}
	if err := mwdsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwdsReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mwdsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwoodstove-*.tmp")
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

func mwdsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mwdsAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mwdsSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mwdsScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mwdsDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mwdsCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwdsLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mwdsNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mwdsLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
