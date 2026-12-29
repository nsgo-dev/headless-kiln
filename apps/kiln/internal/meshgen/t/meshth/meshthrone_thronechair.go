package meshth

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
	mthrcDefaultStyle = "royal"
	mthrcDefaultSeed  = int64(1)
	mthrcMinDim       = 0.25
	mthrcMaxDim       = 25.0
)

// mthrcCommand builds the tufted-royal, iron and dwarven styles of kiln gen mesh throne, the models kiln gen mesh thronechair made before it was merged into throne.
var mthrcCommand = &clikit.Command{
	Name:   "meshthrone",
	Define: mthrcDefine,
}

type mthrcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Dais   bool
	Seed   int64
}

type mthrcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Dais        bool       `json:"dais"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mthrcResult struct {
	clikit.Result
	mthrcReport
}

func mthrcDefaultDims(style string, dais bool) (w, d, h float64) {
	if dais {
		switch style {
		case "iron":
			return 2.75, 2.55, 3.35
		case "dwarven":
			return 2.85, 2.50, 3.10
		default:
			return 2.60, 2.40, 2.95
		}
	}
	switch style {
	case "iron":
		return 1.42, 1.22, 2.75
	case "dwarven":
		return 1.52, 1.25, 2.45
	default:
		return 1.28, 1.10, 2.35
	}
}

func mthrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dais    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mthrcDefaultStyle, "throne `style`: royal, iron, or dwarven")
	fs.Float64Var(&width, "width", 0, "overall throne `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall throne `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall throne `height` in meters (0 uses style default)")
	fs.BoolVar(&dais, "dais", true, "mount throne atop a stepped carpet-draped royal dais platform")
	fs.Int64Var(&seed, "seed", mthrcDefaultSeed, "deterministic PRNG `seed` for ornamental variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh throne takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh throne needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "royal", "iron", "dwarven":
		default:
			return clikit.Usagef("-style must be royal, iron, or dwarven, got %q", style)
		}

		if err := mthrcValidateDim("width", width); err != nil {
			return err
		}
		if err := mthrcValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mthrcValidateDim("height", height); err != nil {
			return err
		}

		opts := mthrcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Dais:   dais,
			Seed:   seed,
		}

		rep, err := mthrcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mthrcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshthrone"},
			mthrcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, dais=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Dais, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mthrcValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mthrcMinDim || v > mthrcMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mthrcMinDim, mthrcMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mthrcRNG struct {
	state uint64
}

func mthrcNewRNG(seed int64) *mthrcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mthrcRNG{state: s}
}

func (r *mthrcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mthrcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mthrcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material definitions
// -----------------------------------------------------------------------------

type mthrcMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mthrcSlot struct {
	spec    mthrcMatSpec
	builder *mthrcMeshBuilder
}

type mthrcPalette struct {
	daisStone *mthrcMeshBuilder
	carpet    *mthrcMeshBuilder
	primary   *mthrcMeshBuilder
	secondary *mthrcMeshBuilder
	accent    *mthrcMeshBuilder
	cushion   *mthrcMeshBuilder
	detail    *mthrcMeshBuilder
	slots     []mthrcSlot
}

func mthrcNewPalette(style string) *mthrcPalette {
	p := &mthrcPalette{
		daisStone: &mthrcMeshBuilder{},
		carpet:    &mthrcMeshBuilder{},
		primary:   &mthrcMeshBuilder{},
		secondary: &mthrcMeshBuilder{},
		accent:    &mthrcMeshBuilder{},
		cushion:   &mthrcMeshBuilder{},
		detail:    &mthrcMeshBuilder{},
	}

	switch style {
	case "iron":
		p.slots = []mthrcSlot{
			{
				spec: mthrcMatSpec{
					name:      "basalt_dais",
					color:     math3d.Vec4{X: 0.14, Y: 0.145, Z: 0.16, W: 1},
					roughness: 0.84,
					metallic:  0.06,
				},
				builder: p.daisStone,
			},
			{
				spec: mthrcMatSpec{
					name:      "war_crimson_carpet",
					color:     math3d.Vec4{X: 0.36, Y: 0.045, Z: 0.055, W: 1},
					roughness: 0.90,
					metallic:  0.02,
				},
				builder: p.carpet,
			},
			{
				spec: mthrcMatSpec{
					name:      "forged_dark_iron",
					color:     math3d.Vec4{X: 0.12, Y: 0.125, Z: 0.14, W: 1},
					roughness: 0.52,
					metallic:  0.86,
				},
				builder: p.primary,
			},
			{
				spec: mthrcMatSpec{
					name:      "honed_blade_steel",
					color:     math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.50, W: 1},
					roughness: 0.24,
					metallic:  0.95,
				},
				builder: p.secondary,
			},
			{
				spec: mthrcMatSpec{
					name:      "weathered_bronze",
					color:     math3d.Vec4{X: 0.38, Y: 0.26, Z: 0.15, W: 1},
					roughness: 0.54,
					metallic:  0.80,
				},
				builder: p.accent,
			},
			{
				spec: mthrcMatSpec{
					name:      "charred_leather",
					color:     math3d.Vec4{X: 0.14, Y: 0.09, Z: 0.07, W: 1},
					roughness: 0.74,
					metallic:  0.04,
				},
				builder: p.cushion,
			},
			{
				spec: mthrcMatSpec{
					name:      "rivet_steel",
					color:     math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.32, W: 1},
					roughness: 0.38,
					metallic:  0.90,
				},
				builder: p.detail,
			},
		}
	case "dwarven":
		p.slots = []mthrcSlot{
			{
				spec: mthrcMatSpec{
					name:      "granite_dais",
					color:     math3d.Vec4{X: 0.29, Y: 0.30, Z: 0.32, W: 1},
					roughness: 0.84,
					metallic:  0.04,
				},
				builder: p.daisStone,
			},
			{
				spec: mthrcMatSpec{
					name:      "mountain_carpet",
					color:     math3d.Vec4{X: 0.42, Y: 0.09, Z: 0.07, W: 1},
					roughness: 0.88,
					metallic:  0.02,
				},
				builder: p.carpet,
			},
			{
				spec: mthrcMatSpec{
					name:      "dark_granite",
					color:     math3d.Vec4{X: 0.21, Y: 0.22, Z: 0.24, W: 1},
					roughness: 0.78,
					metallic:  0.05,
				},
				builder: p.primary,
			},
			{
				spec: mthrcMatSpec{
					name:      "carved_slate",
					color:     math3d.Vec4{X: 0.35, Y: 0.36, Z: 0.38, W: 1},
					roughness: 0.72,
					metallic:  0.05,
				},
				builder: p.secondary,
			},
			{
				spec: mthrcMatSpec{
					name:      "burnished_bronze",
					color:     math3d.Vec4{X: 0.72, Y: 0.48, Z: 0.21, W: 1},
					roughness: 0.28,
					metallic:  0.92,
				},
				builder: p.accent,
			},
			{
				spec: mthrcMatSpec{
					name:      "deep_burgundy_pelt",
					color:     math3d.Vec4{X: 0.34, Y: 0.08, Z: 0.07, W: 1},
					roughness: 0.86,
					metallic:  0.02,
				},
				builder: p.cushion,
			},
			{
				spec: mthrcMatSpec{
					name:      "rune_amber",
					color:     math3d.Vec4{X: 0.94, Y: 0.58, Z: 0.14, W: 1},
					roughness: 0.28,
					metallic:  0.15,
					emissive:  math3d.Vec3{X: 0.65, Y: 0.32, Z: 0.06},
				},
				builder: p.detail,
			},
		}
	default: // royal
		p.slots = []mthrcSlot{
			{
				spec: mthrcMatSpec{
					name:      "royal_marble_dais",
					color:     math3d.Vec4{X: 0.82, Y: 0.79, Z: 0.74, W: 1},
					roughness: 0.34,
					metallic:  0.02,
				},
				builder: p.daisStone,
			},
			{
				spec: mthrcMatSpec{
					name:      "royal_runner_carpet",
					color:     math3d.Vec4{X: 0.52, Y: 0.055, Z: 0.08, W: 1},
					roughness: 0.88,
					metallic:  0.02,
				},
				builder: p.carpet,
			},
			{
				spec: mthrcMatSpec{
					name:      "carved_walnut",
					color:     math3d.Vec4{X: 0.22, Y: 0.12, Z: 0.07, W: 1},
					roughness: 0.42,
					metallic:  0.04,
				},
				builder: p.primary,
			},
			{
				spec: mthrcMatSpec{
					name:      "gilded_gold",
					color:     math3d.Vec4{X: 0.88, Y: 0.69, Z: 0.22, W: 1},
					roughness: 0.22,
					metallic:  0.94,
				},
				builder: p.accent,
			},
			{
				spec: mthrcMatSpec{
					name:      "crimson_velvet",
					color:     math3d.Vec4{X: 0.56, Y: 0.05, Z: 0.09, W: 1},
					roughness: 0.84,
					metallic:  0.02,
				},
				builder: p.cushion,
			},
			{
				spec: mthrcMatSpec{
					name:      "gold_brocade",
					color:     math3d.Vec4{X: 0.84, Y: 0.64, Z: 0.20, W: 1},
					roughness: 0.46,
					metallic:  0.55,
				},
				builder: p.secondary,
			},
			{
				spec: mthrcMatSpec{
					name:      "crown_ruby",
					color:     math3d.Vec4{X: 0.80, Y: 0.05, Z: 0.12, W: 1},
					roughness: 0.12,
					metallic:  0.10,
					emissive:  math3d.Vec3{X: 0.22, Y: 0.015, Z: 0.035},
				},
				builder: p.detail,
			},
		}
	}

	return p
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mthrcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mthrcMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mthrcMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mthrcNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mthrcMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mthrcMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mthrcSub(p1, p0)
	e2 := mthrcSub(p2, p0)
	n := mthrcNormalize(mthrcCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mthrcMeshBuilder) addFlatTri(p0, p1, p2 math3d.Vec3) {
	e1 := mthrcSub(p1, p0)
	e2 := mthrcSub(p2, p0)
	n := mthrcNormalize(mthrcCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with half-extents (hx, hy, hz).
func (b *mthrcMeshBuilder) addBox(cx, cy, cz, hx, hy, hz float64) {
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

// addOrientedBox appends a box centered at center with orthonormal local axes ux, uy, uz and half-extents hx, hy, hz.
func (b *mthrcMeshBuilder) addOrientedBox(center, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + ux.X*float32(lx) + uy.X*float32(ly) + uz.X*float32(lz),
			Y: center.Y + ux.Y*float32(lx) + uy.Y*float32(ly) + uz.Y*float32(lz),
			Z: center.Z + ux.Z*float32(lx) + uy.Z*float32(ly) + uz.Z*float32(lz),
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

// addChamferedSlab builds a rectangular slab with chamfered corners and a beveled top rim.
func (b *mthrcMeshBuilder) addChamferedSlab(cx, y0, y1, cz, hx, hz, chamfer float64) {
	if chamfer > hx*0.4 {
		chamfer = hx * 0.4
	}
	if chamfer > hz*0.4 {
		chamfer = hz * 0.4
	}
	bevel := math.Min(0.016, (y1-y0)*0.25)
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
		b.addFlatQuad(
			math3d.Vec3{X: float32(bot[i][0]), Y: float32(y0), Z: float32(bot[i][1])},
			math3d.Vec3{X: float32(bot[j][0]), Y: float32(y0), Z: float32(bot[j][1])},
			math3d.Vec3{X: float32(mid[j][0]), Y: float32(yMid), Z: float32(mid[j][1])},
			math3d.Vec3{X: float32(mid[i][0]), Y: float32(yMid), Z: float32(mid[i][1])},
		)
		b.addFlatQuad(
			math3d.Vec3{X: float32(mid[i][0]), Y: float32(yMid), Z: float32(mid[i][1])},
			math3d.Vec3{X: float32(mid[j][0]), Y: float32(yMid), Z: float32(mid[j][1])},
			math3d.Vec3{X: float32(top[j][0]), Y: float32(y1), Z: float32(top[j][1])},
			math3d.Vec3{X: float32(top[i][0]), Y: float32(y1), Z: float32(top[i][1])},
		)
	}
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

type mthrcLathePt struct {
	r float64
	y float64
}

func (b *mthrcMeshBuilder) addLathe(cx, cz float64, profile []mthrcLathePt, segs int, capBottom, capTop bool) {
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
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(cx + pt.r*ca),
				Y: float32(pt.y),
				Z: float32(cz + pt.r*sa),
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
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + pt.r*ca), Y: float32(pt.y), Z: float32(cz + pt.r*sa)},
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
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + pt.r*ca), Y: float32(pt.y), Z: float32(cz + pt.r*sa)},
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

func (b *mthrcMeshBuilder) addCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	b.addLathe(cx, cz, []mthrcLathePt{{r: rBot, y: y0}, {r: rTop, y: y1}}, segs, true, true)
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *mthrcMeshBuilder) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	base := uint32(len(b.pos))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := 2 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			p := math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			}
			n := math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-5)),
				Y: float32(ny / math.Max(ry, 1e-5)),
				Z: float32(nz / math.Max(rz, 1e-5)),
			}
			b.addVertex(p, n, float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			b.addTri(a, a+1, c+1)
			b.addTri(a, c+1, c)
		}
	}
}

// addTube sweeps a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (b *mthrcMeshBuilder) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.addSweptTube([]math3d.Vec3{p0, p1}, []float64{r0, r1}, segs, cap0, cap1)
}

// addSweptTube sweeps a circular cross-section along a 3D polyline pts with per-point radii.
func (b *mthrcMeshBuilder) addSweptTube(pts []math3d.Vec3, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	nPts := len(pts)
	tangents := make([]math3d.Vec3, nPts)
	for i := range nPts {
		switch {
		case i == 0:
			tangents[i] = mthrcNormalize(mthrcSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mthrcNormalize(mthrcSub(pts[i], pts[i-1]))
		default:
			t := mthrcAdd(mthrcNormalize(mthrcSub(pts[i], pts[i-1])), mthrcNormalize(mthrcSub(pts[i+1], pts[i])))
			if mthrcLen(t) < 1e-5 {
				t = mthrcNormalize(mthrcSub(pts[i+1], pts[i-1]))
			}
			tangents[i] = mthrcNormalize(t)
		}
	}

	// Build parallel-transport frame to avoid twist flips.
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(mthrcDot(tangents[0], up))) > 0.92 {
		up = math3d.Vec3{X: 1}
	}
	uAxis := make([]math3d.Vec3, nPts)
	vAxis := make([]math3d.Vec3, nPts)
	uAxis[0] = mthrcNormalize(mthrcCross(up, tangents[0]))
	vAxis[0] = mthrcNormalize(mthrcCross(tangents[0], uAxis[0]))
	for i := 1; i < nPts; i++ {
		prevU := uAxis[i-1]
		proj := mthrcDot(prevU, tangents[i])
		cand := mthrcSub(prevU, mthrcScale(tangents[i], proj))
		if mthrcLen(cand) < 1e-5 {
			alt := math3d.Vec3{Y: 1}
			if math.Abs(float64(mthrcDot(tangents[i], alt))) > 0.92 {
				alt = math3d.Vec3{X: 1}
			}
			cand = mthrcCross(alt, tangents[i])
		}
		uAxis[i] = mthrcNormalize(cand)
		vAxis[i] = mthrcNormalize(mthrcCross(tangents[i], uAxis[i]))
	}

	ringStart := make([]uint32, nPts)
	for i := range nPts {
		ringStart[i] = uint32(len(b.pos))
		vc := float32(i) / float32(nPts-1)
		r := radii[i]
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mthrcAdd(mthrcScale(uAxis[i], ca), mthrcScale(vAxis[i], sa))
			p := mthrcAdd(pts[i], mthrcScale(radial, float32(r)))
			b.addVertex(p, radial, float32(s)/float32(segs), vc)
		}
	}

	for i := 0; i < nPts-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := 0; s < segs; s++ {
			u := uint32(s)
			v00 := r0 + u
			v01 := r0 + u + 1
			v10 := r1 + u
			v11 := r1 + u + 1
			b.addTri(v00, v01, v11)
			b.addTri(v00, v11, v10)
		}
	}

	if capStart && radii[0] > 1e-5 {
		nCap := mthrcScale(tangents[0], -1)
		cIdx := b.addVertex(pts[0], nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mthrcAdd(mthrcScale(uAxis[0], ca), mthrcScale(vAxis[0], sa))
			p := mthrcAdd(pts[0], mthrcScale(radial, float32(radii[0])))
			ring[s] = b.addVertex(p, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := range segs {
			b.addTri(cIdx, ring[(s+1)%segs], ring[s])
		}
	}

	if capEnd && radii[nPts-1] > 1e-5 {
		last := nPts - 1
		nCap := tangents[last]
		cIdx := b.addVertex(pts[last], nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mthrcAdd(mthrcScale(uAxis[last], ca), mthrcScale(vAxis[last], sa))
			p := mthrcAdd(pts[last], mthrcScale(radial, float32(radii[last])))
			ring[s] = b.addVertex(p, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := range segs {
			b.addTri(cIdx, ring[s], ring[(s+1)%segs])
		}
	}
}

// addBlade builds a diamond-section forged sword blade from origin along dir with width along side and thickness along thickDir.
func (b *mthrcMeshBuilder) addBlade(origin, dir, side, thickDir math3d.Vec3, length, baseW, midW, thick float64) {
	dir = mthrcNormalize(dir)
	side = mthrcNormalize(side)
	thickDir = mthrcNormalize(thickDir)

	pt := func(along, across, depth float64) math3d.Vec3 {
		return math3d.Vec3{
			X: origin.X + dir.X*float32(along) + side.X*float32(across) + thickDir.X*float32(depth),
			Y: origin.Y + dir.Y*float32(along) + side.Y*float32(across) + thickDir.Y*float32(depth),
			Z: origin.Z + dir.Z*float32(along) + side.Z*float32(across) + thickDir.Z*float32(depth),
		}
	}

	midL := length * 0.78
	// Base diamond ring
	bL := pt(0, -baseW, 0)
	bR := pt(0, baseW, 0)
	bF := pt(0, 0, thick)
	bB := pt(0, 0, -thick)
	// Shoulder diamond ring
	mL := pt(midL, -midW, 0)
	mR := pt(midL, midW, 0)
	mF := pt(midL, 0, thick*0.72)
	mB := pt(midL, 0, -thick*0.72)
	// Sharp point
	tip := pt(length, 0, 0)

	// 4 beveled faces from base to shoulder
	b.addFlatQuad(bL, bF, mF, mL)
	b.addFlatQuad(bF, bR, mR, mF)
	b.addFlatQuad(bR, bB, mB, mR)
	b.addFlatQuad(bB, bL, mL, mB)

	// 4 tapering faces to tip
	b.addFlatTri(mL, mF, tip)
	b.addFlatTri(mF, mR, tip)
	b.addFlatTri(mR, mB, tip)
	b.addFlatTri(mB, mL, tip)

	// Base cap
	b.addFlatQuad(bL, bB, bR, bF)
}

// -----------------------------------------------------------------------------
// Stepped Dais & Carpet Runner
// -----------------------------------------------------------------------------

func mthrcBuildDais(p *mthrcPalette, style string) float64 {
	const (
		stepH  = 0.14
		daisH  = stepH * 3 // 0.42
		carpW  = 0.48
		carpTh = 0.014
	)

	// Three stepped tiers ascending toward the rear-centered throne.
	tiers := []struct {
		hx, hz, cz, chamfer float64
	}{
		{hx: 1.24, hz: 1.14, cz: 0.06, chamfer: 0.16},
		{hx: 1.02, hz: 0.92, cz: -0.02, chamfer: 0.12},
		{hx: 0.80, hz: 0.72, cz: -0.10, chamfer: 0.09},
	}

	if style == "dwarven" {
		tiers[0].chamfer = 0.22
		tiers[1].chamfer = 0.18
		tiers[2].chamfer = 0.14
	} else if style == "iron" {
		tiers[0].chamfer = 0.14
		tiers[1].chamfer = 0.10
		tiers[2].chamfer = 0.08
	}

	for i, t := range tiers {
		y0 := float64(i) * stepH
		y1 := y0 + stepH
		p.daisStone.addChamferedSlab(0, y0, y1, t.cz, t.hx, t.hz, t.chamfer)

		// Front step accent molding / bronze-gold nosing.
		frontZ := t.cz + t.hz
		p.accent.addBox(0, y1-0.012, frontZ-0.008, t.hx-t.chamfer, 0.014, 0.016)

		// Corner guards or decorative balusters on bottom and middle tiers.
		if i < 2 {
			for _, sx := range []float64{-1, 1} {
				cx := sx * (t.hx - t.chamfer*0.55)
				cz := frontZ - t.chamfer*0.55
				switch style {
				case "royal":
					p.accent.addLathe(cx, cz, []mthrcLathePt{
						{r: 0.055, y: y1},
						{r: 0.042, y: y1 + 0.04},
						{r: 0.032, y: y1 + 0.14},
						{r: 0.048, y: y1 + 0.20},
						{r: 0.024, y: y1 + 0.25},
					}, 12, true, true)
					p.accent.addSphere(cx, y1+0.285, cz, 0.042, 0.042, 0.042, 8, 12)
				case "iron":
					// Forged iron corner spike bollards.
					p.primary.addBox(cx, y1+0.08, cz, 0.045, 0.08, 0.045)
					p.secondary.addCylinder(cx, y1+0.16, y1+0.34, cz, 0.032, 0.004, 6)
					p.detail.addSphere(cx, y1+0.08, cz+0.045, 0.012, 0.012, 0.012, 5, 8)
				case "dwarven":
					// Heavy chiseled granite & bronze corner plinths.
					p.primary.addBox(cx, y1+0.09, cz, 0.072, 0.09, 0.072)
					p.accent.addBox(cx, y1+0.185, cz, 0.080, 0.018, 0.080)
					p.accent.addBox(cx, y1+0.02, cz, 0.078, 0.02, 0.078)
				}
			}
		}
	}

	// Crimson/Royal runner carpet draping over all 3 risers and across the top platform.
	// Floor tail extending slightly forward of tier 0.
	t0Front := tiers[0].cz + tiers[0].hz
	t1Front := tiers[1].cz + tiers[1].hz
	t2Front := tiers[2].cz + tiers[2].hz
	t2Back := tiers[2].cz - tiers[2].hz

	// Floor apron in front of step 0
	p.carpet.addBox(0, carpTh*0.5, t0Front+0.10, carpW, carpTh*0.5, 0.10)
	// Step 0 riser & tread
	p.carpet.addBox(0, stepH*0.5, t0Front+carpTh*0.5, carpW, stepH*0.5, carpTh*0.5)
	p.carpet.addBox(0, stepH+carpTh*0.5, 0.5*(t0Front+t1Front), carpW, carpTh*0.5, 0.5*(t0Front-t1Front)+carpTh)
	// Step 1 riser & tread
	p.carpet.addBox(0, stepH*1.5, t1Front+carpTh*0.5, carpW, stepH*0.5, carpTh*0.5)
	p.carpet.addBox(0, stepH*2+carpTh*0.5, 0.5*(t1Front+t2Front), carpW, carpTh*0.5, 0.5*(t1Front-t2Front)+carpTh)
	// Step 2 riser & top platform runner
	p.carpet.addBox(0, stepH*2.5, t2Front+carpTh*0.5, carpW, stepH*0.5, carpTh*0.5)
	p.carpet.addBox(0, daisH+carpTh*0.5, 0.5*(t2Front+t2Back+0.12), carpW, carpTh*0.5, 0.5*(t2Front-(t2Back+0.12)))

	// Gold/bronze trim border along the runner carpet edges + stair rods at each step crease.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (carpW - 0.032)
		p.accent.addBox(ex, daisH+carpTh+0.004, 0.5*(t2Front+t2Back+0.12), 0.022, 0.005, 0.5*(t2Front-(t2Back+0.12)))
		p.accent.addBox(ex, stepH*2+carpTh+0.004, 0.5*(t1Front+t2Front), 0.022, 0.005, 0.5*(t1Front-t2Front))
		p.accent.addBox(ex, stepH+carpTh+0.004, 0.5*(t0Front+t1Front), 0.022, 0.005, 0.5*(t0Front-t1Front))
	}
	for i, fz := range []float64{t0Front, t1Front, t2Front} {
		rodY := float64(i)*stepH + 0.016
		p.accent.addTube(
			math3d.Vec3{X: float32(-carpW - 0.06), Y: float32(rodY), Z: float32(fz + 0.018)},
			math3d.Vec3{X: float32(carpW + 0.06), Y: float32(rodY), Z: float32(fz + 0.018)},
			0.011, 0.011, 8, true, true,
		)
	}

	return daisH + carpTh
}

// -----------------------------------------------------------------------------
// Style 1: Royal Baroque Gilded Velvet Throne
// -----------------------------------------------------------------------------

func mthrcBuildRoyal(p *mthrcPalette, baseY float64, rng *mthrcRNG) {
	const (
		seatY = 0.50
		seatW = 0.44 // half-width
		seatD = 0.38 // half-depth
		cz    = -0.10
	)
	sy := baseY + seatY

	// 1. Four turned Baroque walnut legs with gilded ball-and-claw feet & knee rings.
	legCoords := [][2]float64{
		{-seatW + 0.06, cz + seatD - 0.06},
		{seatW - 0.06, cz + seatD - 0.06},
		{-seatW + 0.06, cz - seatD + 0.06},
		{seatW - 0.06, cz - seatD + 0.06},
	}
	for _, lc := range legCoords {
		lx, lz := lc[0], lc[1]
		// Gilded foot ball
		p.accent.addSphere(lx, baseY+0.042, lz, 0.056, 0.044, 0.056, 8, 12)
		// Carved walnut turned leg column
		p.primary.addLathe(lx, lz, []mthrcLathePt{
			{r: 0.036, y: baseY + 0.075},
			{r: 0.052, y: baseY + 0.14},
			{r: 0.034, y: baseY + 0.24},
			{r: 0.058, y: baseY + 0.34},
			{r: 0.064, y: baseY + 0.42},
			{r: 0.055, y: sy},
		}, 12, true, true)
		// Gilded knee collar
		p.accent.addCylinder(lx, baseY+0.39, baseY+0.44, lz, 0.068, 0.068, 12)
	}

	// Ornate H-stretcher connecting legs with central gilded finial.
	stretchY := baseY + 0.17
	p.primary.addBox(-seatW+0.06, stretchY, cz, 0.026, 0.026, seatD-0.08)
	p.primary.addBox(seatW-0.06, stretchY, cz, 0.026, 0.026, seatD-0.08)
	p.primary.addBox(0, stretchY, cz, seatW-0.06, 0.028, 0.028)
	p.accent.addLathe(0, cz, []mthrcLathePt{
		{r: 0.05, y: stretchY - 0.02},
		{r: 0.062, y: stretchY + 0.02},
		{r: 0.028, y: stretchY + 0.08},
		{r: 0.045, y: stretchY + 0.12},
		{r: 0.008, y: stretchY + 0.16},
	}, 12, true, true)

	// 2. Seat apron frame with carved gilded molding & central front cartouche medallion.
	p.primary.addChamferedSlab(0, sy-0.11, sy+0.02, cz, seatW+0.02, seatD+0.02, 0.06)
	p.accent.addBox(0, sy-0.105, cz+seatD+0.024, seatW-0.04, 0.018, 0.014)
	p.accent.addBox(0, sy+0.012, cz+seatD+0.024, seatW-0.02, 0.016, 0.014)
	// Front medallion & ruby cabochon
	p.accent.addSphere(0, sy-0.045, cz+seatD+0.032, 0.095, 0.058, 0.024, 8, 14)
	p.detail.addSphere(0, sy-0.045, cz+seatD+0.052, 0.034, 0.024, 0.016, 6, 10)

	// 3. Plush crimson velvet seat cushion with diamond tufting & gold buttons.
	cushY := sy + 0.065
	p.cushion.addChamferedSlab(0, sy+0.015, sy+0.125, cz+0.01, seatW-0.03, seatD-0.03, 0.06)
	// Sculpted pillowed top domes on seat cushion
	for ix := -2; ix <= 2; ix++ {
		for iz := -1; iz <= 1; iz++ {
			px := float64(ix) * 0.145
			pz := cz + 0.01 + float64(iz)*0.175
			puff := 0.034 + rng.rangeF(-0.004, 0.005)
			p.cushion.addSphere(px, sy+0.118, pz, 0.088, puff, 0.105, 6, 10)
		}
	}
	// Gold button tufts in seat dimples
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			px := (float64(ix) + 0.5) * 0.145
			pz := cz + 0.01 + (float64(iz)+0.5)*0.175
			if math.Abs(px) < seatW-0.08 && math.Abs(pz-cz) < seatD-0.08 {
				p.secondary.addSphere(px, sy+0.132, pz, 0.014, 0.009, 0.014, 5, 8)
			}
		}
	}
	// Gold braided piping around cushion perimeter
	p.secondary.addTube(
		math3d.Vec3{X: float32(-seatW + 0.05), Y: float32(cushY + 0.055), Z: float32(cz + seatD - 0.02)},
		math3d.Vec3{X: float32(seatW - 0.05), Y: float32(cushY + 0.055), Z: float32(cz + seatD - 0.02)},
		0.012, 0.012, 8, true, true,
	)

	// 4. Sculpted Baroque armrests with velvet elbow pads and gilded lion-head terminals.
	armY := sy + 0.34
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW + 0.02)
		// Rear & front turned armrest balusters
		p.primary.addLathe(ax, cz+seatD-0.07, []mthrcLathePt{
			{r: 0.044, y: sy},
			{r: 0.032, y: sy + 0.08},
			{r: 0.048, y: sy + 0.17},
			{r: 0.030, y: sy + 0.26},
			{r: 0.045, y: armY - 0.02},
		}, 10, true, true)
		p.primary.addLathe(ax, cz-0.04, []mthrcLathePt{
			{r: 0.036, y: sy},
			{r: 0.026, y: sy + 0.14},
			{r: 0.038, y: armY - 0.02},
		}, 10, true, true)

		// Swept walnut armrest rail
		pts := []math3d.Vec3{
			{X: float32(ax), Y: float32(armY + 0.03), Z: float32(cz - seatD + 0.06)},
			{X: float32(ax), Y: float32(armY + 0.01), Z: float32(cz - 0.08)},
			{X: float32(ax), Y: float32(armY), Z: float32(cz + 0.14)},
			{X: float32(ax), Y: float32(armY - 0.01), Z: float32(cz + seatD - 0.04)},
		}
		p.primary.addSweptTube(pts, []float64{0.048, 0.046, 0.050, 0.054}, 10, true, true)

		// Plush crimson velvet elbow pad on top of armrest
		p.cushion.addSphere(ax, armY+0.042, cz+0.04, 0.048, 0.026, 0.19, 6, 10)
		p.secondary.addBox(ax, armY+0.028, cz+0.04, 0.050, 0.008, 0.185)

		// Sculpted gilded lion-head finial at front of armrest
		lz := cz + seatD + 0.035
		ly := armY - 0.01
		// Lion cranium & snout
		p.accent.addSphere(ax, ly, lz, 0.064, 0.068, 0.070, 8, 12)
		p.accent.addSphere(ax, ly-0.018, lz+0.052, 0.038, 0.032, 0.038, 6, 10)
		// Ears
		p.accent.addSphere(ax-0.036, ly+0.055, lz-0.005, 0.018, 0.022, 0.016, 5, 8)
		p.accent.addSphere(ax+0.036, ly+0.055, lz-0.005, 0.018, 0.022, 0.016, 5, 8)
		// Radial sculpted mane tufts
		for m := range 10 {
			ang := 2 * math.Pi * float64(m) / 10.0
			jitter := rng.rangeF(0.92, 1.08)
			mx := ax + math.Cos(ang)*0.062*jitter
			my := ly + math.Sin(ang)*0.066*jitter
			p.accent.addSphere(mx, my, lz-0.018, 0.026, 0.026, 0.034, 5, 8)
		}
		// Ruby eyes
		p.detail.addSphere(ax-0.024, ly+0.014, lz+0.058, 0.009, 0.009, 0.009, 4, 6)
		p.detail.addSphere(ax+0.024, ly+0.014, lz+0.058, 0.009, 0.009, 0.009, 4, 6)
	}

	// 5. Towering high-backed ceremonial backrest with fluted pilasters & tufted velvet panel.
	backZ := cz - seatD + 0.05
	backBotY := sy + 0.06
	backTopY := sy + 1.48
	backHalfW := seatW + 0.03

	// Rear solid walnut backing shell
	p.primary.addChamferedSlab(0, backBotY, backTopY, backZ-0.035, backHalfW, 0.045, 0.04)

	// Twin fluted gilded side pilasters + turned urn finials
	for _, sx := range []float64{-1, 1} {
		px := sx * (backHalfW + 0.01)
		p.primary.addBox(px, 0.5*(backBotY+backTopY), backZ, 0.052, 0.5*(backTopY-backBotY), 0.056)
		p.accent.addCylinder(px, backBotY+0.02, backTopY-0.02, backZ+0.042, 0.036, 0.032, 10)
		// Pilaster capital & gilded urn finial
		p.accent.addLathe(px, backZ+0.01, []mthrcLathePt{
			{r: 0.058, y: backTopY},
			{r: 0.066, y: backTopY + 0.04},
			{r: 0.034, y: backTopY + 0.08},
			{r: 0.054, y: backTopY + 0.15},
			{r: 0.042, y: backTopY + 0.21},
			{r: 0.014, y: backTopY + 0.26},
			{r: 0.003, y: backTopY + 0.30},
		}, 12, true, true)
	}

	// Inner gilded Baroque frame border around velvet backrest
	frameW := backHalfW - 0.055
	p.accent.addBox(0, backBotY+0.03, backZ+0.028, frameW, 0.028, 0.026)
	p.accent.addBox(0, backTopY-0.03, backZ+0.028, frameW, 0.028, 0.026)
	for _, sx := range []float64{-1, 1} {
		p.accent.addBox(sx*(frameW-0.02), 0.5*(backBotY+backTopY), backZ+0.028, 0.026, 0.5*(backTopY-backBotY)-0.02, 0.026)
	}

	// Tufted crimson velvet backrest panel (4 columns x 5 rows of sculpted diamond puffs + gold buttons).
	p.cushion.addBox(0, 0.5*(backBotY+backTopY), backZ+0.024, frameW-0.03, 0.5*(backTopY-backBotY)-0.04, 0.028)
	const cols, rows = 4, 5
	panelW := (frameW - 0.06) * 2
	panelH := (backTopY - backBotY) - 0.10
	for r := range rows {
		for c := range cols {
			tx := -(panelW * 0.5) + (float64(c)+0.5)*(panelW/float64(cols))
			ty := (backBotY + 0.05) + (float64(r)+0.5)*(panelH/float64(rows))
			depth := 0.038 + rng.rangeF(-0.004, 0.006)
			p.cushion.addSphere(tx, ty, backZ+0.044, panelW/(float64(cols)*1.75), panelH/(float64(rows)*1.75), depth, 6, 10)
		}
	}
	for r := 1; r < rows; r++ {
		for c := 1; c < cols; c++ {
			bx := -(panelW * 0.5) + float64(c)*(panelW/float64(cols))
			by := (backBotY + 0.05) + float64(r)*(panelH/float64(rows))
			p.secondary.addSphere(bx, by, backZ+0.066, 0.015, 0.015, 0.012, 5, 8)
		}
	}

	// 6. Radiant Imperial Crown Crest Finial atop backrest.
	crestY := backTopY + 0.02
	// Arched Baroque pediment scrolls flanking the crown
	for _, sx := range []float64{-1, 1} {
		scrollPts := []math3d.Vec3{
			{X: float32(sx * 0.44), Y: float32(crestY), Z: float32(backZ + 0.01)},
			{X: float32(sx * 0.34), Y: float32(crestY + 0.14), Z: float32(backZ + 0.02)},
			{X: float32(sx * 0.22), Y: float32(crestY + 0.22), Z: float32(backZ + 0.025)},
			{X: float32(sx * 0.12), Y: float32(crestY + 0.18), Z: float32(backZ + 0.02)},
		}
		p.accent.addSweptTube(scrollPts, []float64{0.034, 0.038, 0.032, 0.022}, 8, true, true)
	}
	// Radiant sunburst rays behind the crown
	const rayCount = 9
	for i := range rayCount {
		ang := -0.44*math.Pi + 0.88*math.Pi*float64(i)/float64(rayCount-1)
		rayLen := 0.34 + 0.08*math.Cos(ang*2) + rng.rangeF(-0.015, 0.02)
		p0 := math3d.Vec3{X: 0, Y: float32(crestY + 0.12), Z: float32(backZ - 0.01)}
		p1 := math3d.Vec3{
			X: float32(math.Sin(ang) * rayLen),
			Y: float32(crestY + 0.12 + math.Cos(ang)*rayLen),
			Z: float32(backZ - 0.015),
		}
		p.accent.addTube(p0, p1, 0.018, 0.004, 6, true, true)
	}
	// 3D Imperial Crown: crimson velvet cap + gilded circlet + 6 arches + ruby gems + orb & cross
	crownBaseY := crestY + 0.04
	crownZ := backZ + 0.04
	p.accent.addLathe(0, crownZ, []mthrcLathePt{
		{r: 0.115, y: crownBaseY},
		{r: 0.125, y: crownBaseY + 0.035},
		{r: 0.135, y: crownBaseY + 0.075},
		{r: 0.120, y: crownBaseY + 0.095},
	}, 16, true, true)
	p.cushion.addSphere(0, crownBaseY+0.125, crownZ, 0.110, 0.085, 0.105, 8, 14)
	for a := range 6 {
		ang := 2 * math.Pi * float64(a) / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		archPts := []math3d.Vec3{
			{X: float32(0.122 * ca), Y: float32(crownBaseY + 0.085), Z: float32(crownZ + 0.122*sa)},
			{X: float32(0.132 * ca), Y: float32(crownBaseY + 0.175), Z: float32(crownZ + 0.132*sa)},
			{X: float32(0.068 * ca), Y: float32(crownBaseY + 0.235), Z: float32(crownZ + 0.068*sa)},
			{X: 0, Y: float32(crownBaseY + 0.250), Z: float32(crownZ)},
		}
		p.accent.addSweptTube(archPts, []float64{0.014, 0.013, 0.012, 0.012}, 6, true, true)
		// Ruby gem on circlet band
		p.detail.addSphere(0.136*ca, crownBaseY+0.052, crownZ+0.136*sa, 0.016, 0.018, 0.016, 5, 8)
	}
	// Globus cruciger orb & cross finial
	orbY := crownBaseY + 0.285
	p.accent.addSphere(0, orbY, crownZ, 0.036, 0.036, 0.036, 8, 12)
	p.accent.addBox(0, orbY+0.068, crownZ, 0.011, 0.044, 0.011)
	p.accent.addBox(0, orbY+0.078, crownZ, 0.034, 0.011, 0.011)
}

// -----------------------------------------------------------------------------
// Style 2: Forged-Iron Gothic Warlord Throne
// -----------------------------------------------------------------------------

func mthrcBuildIron(p *mthrcPalette, baseY float64, rng *mthrcRNG) {
	const (
		seatY = 0.52
		seatW = 0.46
		seatD = 0.40
		cz    = -0.10
	)
	sy := baseY + seatY

	// 1. Riveted forged-steel plate plinth with overlapping armor plates & iron claws.
	p.primary.addChamferedSlab(0, baseY, baseY+0.14, cz, seatW+0.08, seatD+0.08, 0.09)
	p.primary.addChamferedSlab(0, baseY+0.14, sy, cz, seatW+0.02, seatD+0.02, 0.07)

	// Overlapping vertical armor plates & rivet rows across front & sides of plinth
	for i := -2; i <= 2; i++ {
		px := float64(i) * 0.165
		p.primary.addBox(px, baseY+0.33, cz+seatD+0.028, 0.068, 0.16, 0.016)
		p.detail.addSphere(px-0.042, baseY+0.44, cz+seatD+0.045, 0.011, 0.011, 0.010, 4, 6)
		p.detail.addSphere(px+0.042, baseY+0.44, cz+seatD+0.045, 0.011, 0.011, 0.010, 4, 6)
		p.detail.addSphere(px-0.042, baseY+0.22, cz+seatD+0.045, 0.011, 0.011, 0.010, 4, 6)
		p.detail.addSphere(px+0.042, baseY+0.22, cz+seatD+0.045, 0.011, 0.011, 0.010, 4, 6)
	}
	// Front corner forged claw spurs
	for _, sx := range []float64{-1, 1} {
		p.secondary.addBlade(
			math3d.Vec3{X: float32(sx * (seatW + 0.04)), Y: float32(baseY + 0.05), Z: float32(cz + seatD + 0.02)},
			math3d.Vec3{X: float32(sx * 0.45), Y: -0.10, Z: 0.88},
			math3d.Vec3{X: float32(-sx * 0.88), Y: 0, Z: 0.45},
			math3d.Vec3{Y: 1},
			0.18, 0.042, 0.024, 0.026,
		)
	}

	// 2. Riveted charred-leather warlord seat cushion & iron strapwork.
	p.cushion.addChamferedSlab(0, sy, sy+0.095, cz+0.01, seatW-0.05, seatD-0.05, 0.05)
	// Crossed forged iron straps over seat
	for _, sx := range []float64{-0.22, 0.22} {
		p.accent.addBox(sx, sy+0.098, cz+0.01, 0.024, 0.008, seatD-0.06)
	}
	p.accent.addBox(0, sy+0.098, cz+seatD-0.08, seatW-0.06, 0.008, 0.022)

	// 3. Iron-ribbed gothic armrests with serrated blade flanges & pommel terminals.
	armY := sy + 0.36
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW + 0.04)
		// Swept iron rib-cage supports curving up from plinth to armrest
		for r := range 4 {
			rz := cz - seatD + 0.14 + float64(r)*0.20
			ribPts := []math3d.Vec3{
				{X: float32(ax - sx*0.02), Y: float32(sy - 0.06), Z: float32(rz)},
				{X: float32(ax + sx*0.05), Y: float32(sy + 0.14), Z: float32(rz + 0.02)},
				{X: float32(ax + sx*0.02), Y: float32(armY - 0.02), Z: float32(rz + 0.01)},
			}
			p.primary.addSweptTube(ribPts, []float64{0.032, 0.026, 0.028}, 8, true, true)
		}
		// Heavy forged armrest top bar with riveted plates
		p.primary.addBox(ax+sx*0.01, armY, cz+0.02, 0.065, 0.036, seatD+0.02)
		p.detail.addBox(ax+sx*0.01, armY+0.038, cz+0.02, 0.044, 0.009, seatD-0.02)

		// Outer serrated blade flanges projecting from armrest
		for k := range 3 {
			kz := cz - 0.16 + float64(k)*0.22
			p.secondary.addBlade(
				math3d.Vec3{X: float32(ax + sx*0.06), Y: float32(armY + 0.01), Z: float32(kz)},
				math3d.Vec3{X: float32(sx * 0.65), Y: 0.45, Z: 0.35},
				math3d.Vec3{X: 0, Y: 0.40, Z: -0.90},
				math3d.Vec3{X: float32(-sx * 0.65), Y: 0.72, Z: 0.25},
				0.22, 0.036, 0.022, 0.012,
			)
		}

		// Front forged-sword-hilt armrest terminal (crossguard + wrapped grip + spiked pommel)
		fz := cz + seatD + 0.06
		p.accent.addBox(ax+sx*0.01, armY, fz-0.02, 0.095, 0.024, 0.022)
		p.primary.addCylinder(ax+sx*0.01, armY-0.04, armY+0.05, fz+0.04, 0.034, 0.034, 8)
		p.secondary.addBlade(
			math3d.Vec3{X: float32(ax + sx*0.01), Y: float32(armY), Z: float32(fz + 0.04)},
			math3d.Vec3{X: float32(sx * 0.15), Y: -0.25, Z: 0.95},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 1, Z: 0.25},
			0.22, 0.034, 0.018, 0.016,
		)
	}

	// 4. Forged-steel gothic backrest core with vertical iron ribs & leather backing.
	backZ := cz - seatD + 0.04
	backBotY := sy + 0.04
	backTopY := sy + 1.44
	p.primary.addChamferedSlab(0, backBotY, backTopY, backZ-0.04, seatW+0.01, 0.05, 0.08)
	p.cushion.addBox(0, 0.5*(backBotY+backTopY)-0.04, backZ+0.018, seatW-0.10, 0.5*(backTopY-backBotY)-0.12, 0.022)
	// Vertical forged iron spine ribs & horizontal cross-bands
	for _, rx := range []float64{-0.30, -0.15, 0, 0.15, 0.30} {
		p.primary.addBox(rx, 0.5*(backBotY+backTopY), backZ+0.036, 0.018, 0.5*(backTopY-backBotY)-0.04, 0.016)
	}
	for _, ry := range []float64{backBotY + 0.25, backBotY + 0.68, backBotY + 1.10} {
		p.accent.addBox(0, ry, backZ+0.044, seatW-0.02, 0.022, 0.014)
		for _, rx := range []float64{-0.30, -0.15, 0, 0.15, 0.30} {
			p.detail.addSphere(rx, ry, backZ+0.060, 0.012, 0.012, 0.010, 4, 6)
		}
	}

	// 5. Fanning radial sword-blade backrest array (15 battle-forged swords fanning behind & above).
	const bladeCount = 15
	pivotY := sy + 0.58
	for i := range bladeCount {
		t := float64(i)/float64(bladeCount-1)*2.0 - 1.0 // -1 .. +1
		baseAng := t * 0.46 * math.Pi
		ang := baseAng + rng.rangeF(-0.025, 0.025)

		// Center blades rise tallest like a jagged crown; side blades fan wider.
		heightProfile := 1.0 - 0.36*t*t
		bladeLen := (1.18 + 0.42*heightProfile) + rng.rangeF(-0.07, 0.09)
		baseW := 0.044 + 0.014*heightProfile
		midW := baseW * 0.62
		thick := 0.016

		dirX := math.Sin(ang)
		dirY := math.Cos(ang)
		dirZ := -0.06 + 0.05*math.Abs(t) + rng.rangeF(-0.02, 0.02)
		dir := mthrcNormalize(math3d.Vec3{X: float32(dirX), Y: float32(dirY), Z: float32(dirZ)})
		side := mthrcNormalize(mthrcCross(math3d.Vec3{Z: 1}, dir))
		thickDir := mthrcNormalize(mthrcCross(dir, side))

		startR := 0.26
		origin := math3d.Vec3{
			X: float32(dirX * startR),
			Y: float32(pivotY + dirY*startR),
			Z: float32(backZ - 0.07 - 0.018*float64(i%2)),
		}
		p.secondary.addBlade(origin, dir, side, thickDir, bladeLen, baseW, midW, thick)

		// Forged crossguard & hilt stub near the blade base for authentic sword silhouettes
		guardCenter := mthrcAdd(origin, mthrcScale(dir, 0.08))
		p.accent.addOrientedBox(guardCenter, side, dir, thickDir, baseW*2.2, 0.018, 0.022)
	}

	// 6. Central towering warlord broadsword crest & spiked gothic crown collar.
	crestBase := math3d.Vec3{X: 0, Y: float32(backTopY - 0.04), Z: float32(backZ + 0.01)}
	p.accent.addBox(0, backTopY+0.02, backZ+0.02, 0.24, 0.045, 0.045)
	for _, sx := range []float64{-0.18, -0.09, 0.09, 0.18} {
		p.secondary.addCylinder(sx, backTopY+0.06, backTopY+0.24, backZ+0.02, 0.020, 0.003, 6)
	}
	p.secondary.addBlade(
		crestBase,
		math3d.Vec3{Y: 1},
		math3d.Vec3{X: 1},
		math3d.Vec3{Z: 1},
		0.72, 0.068, 0.042, 0.024,
	)
	p.accent.addBox(0, backTopY+0.08, backZ+0.01, 0.18, 0.026, 0.032)
}

// -----------------------------------------------------------------------------
// Style 3: Dwarven Carved-Granite & Burnished-Bronze Mountain King Throne
// -----------------------------------------------------------------------------

func mthrcBuildDwarven(p *mthrcPalette, baseY float64, rng *mthrcRNG) {
	const (
		seatY = 0.50
		seatW = 0.50
		seatD = 0.42
		cz    = -0.10
	)
	sy := baseY + seatY

	// 1. Massive angular stepped dark-granite monolith base with bronze chevron apron.
	p.primary.addChamferedSlab(0, baseY, baseY+0.16, cz, seatW+0.10, seatD+0.08, 0.10)
	p.primary.addChamferedSlab(0, baseY+0.16, sy, cz, seatW+0.04, seatD+0.03, 0.08)

	// Carved slate recessed front apron panel with geometric bronze chevron relief
	apronZ := cz + seatD + 0.034
	p.secondary.addBox(0, baseY+0.33, apronZ, seatW-0.08, 0.13, 0.016)
	p.accent.addBox(0, baseY+0.46, apronZ+0.01, seatW-0.05, 0.018, 0.018)
	p.accent.addBox(0, baseY+0.19, apronZ+0.01, seatW-0.05, 0.018, 0.018)
	mthrcAddChevronRelief(p.accent, 0, baseY+0.33, apronZ+0.018, 0.34, 0.09, 0.024, 0.016, 3)

	// 2. Chiseled stone seat with deep burgundy pelt/cushion inlay & bronze seat trim.
	p.secondary.addChamferedSlab(0, sy, sy+0.065, cz, seatW-0.02, seatD-0.02, 0.05)
	p.cushion.addChamferedSlab(0, sy+0.055, sy+0.11, cz+0.01, seatW-0.11, seatD-0.09, 0.04)
	p.accent.addBox(0, sy+0.06, cz+seatD-0.02, seatW-0.06, 0.014, 0.016)

	// 3. Fortress-like angular granite armrests with twin burnished-bronze ram-head finials.
	armTopY := sy + 0.38
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW + 0.03)
		// Heavy stepped dark-granite armrest monolith
		p.primary.addBox(ax, 0.5*(baseY+0.16+armTopY), cz+0.01, 0.105, 0.5*(armTopY-(baseY+0.16)), seatD+0.02)
		// Stepped bronze cap slab on armrest
		p.accent.addChamferedSlab(ax, armTopY, armTopY+0.045, cz+0.01, 0.115, seatD+0.03, 0.03)
		// Outer recessed slate panel & bronze chevron stripe on armrest side
		outerX := ax + sx*0.108
		p.secondary.addBox(outerX, sy+0.14, cz+0.01, 0.012, 0.18, seatD-0.08)
		p.accent.addBox(outerX+sx*0.008, sy+0.24, cz+0.01, 0.010, 0.018, seatD-0.05)
		p.accent.addBox(outerX+sx*0.008, sy+0.04, cz+0.01, 0.010, 0.018, seatD-0.05)

		// Sculpted burnished-bronze ram-head finial at front of armrest
		rz := cz + seatD + 0.06
		ry := armTopY - 0.04
		// Angular faceted dwarven ram skull & muzzle
		p.accent.addBox(ax, ry+0.02, rz, 0.078, 0.078, 0.072)
		p.accent.addOrientedBox(
			math3d.Vec3{X: float32(ax), Y: float32(ry - 0.035), Z: float32(rz + 0.075)},
			math3d.Vec3{X: 1},
			mthrcNormalize(math3d.Vec3{Y: 0.90, Z: 0.44}),
			mthrcNormalize(math3d.Vec3{Y: -0.44, Z: 0.90}),
			0.052, 0.048, 0.062,
		)
		// Brow crest plate
		p.accent.addBox(ax, ry+0.085, rz+0.02, 0.086, 0.022, 0.058)
		// Glowing amber eyes
		p.detail.addSphere(ax-0.046, ry+0.032, rz+0.066, 0.013, 0.011, 0.012, 5, 8)
		p.detail.addSphere(ax+0.046, ry+0.032, rz+0.066, 0.013, 0.011, 0.012, 5, 8)

		// Swept spiraled bronze ram horns curving outward, back, and down on both sides of each head
		for _, hx := range []float64{-1, 1} {
			hornPts := make([]math3d.Vec3, 10)
			hornRad := make([]float64, 10)
			for s := range 10 {
				u := float64(s) / 9.0
				ang := u * 1.45 * math.Pi
				radOut := 0.055 + 0.085*math.Sin(u*math.Pi*0.72)
				x := ax + hx*(0.062+radOut*(0.55+0.45*math.Sin(ang*0.5)))
				y := ry + 0.075 + 0.072*math.Sin(ang) - 0.055*u
				z := rz + 0.015 - 0.072*(1.0-math.Cos(ang))
				hornPts[s] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
				hornRad[s] = 0.030*(1.0-0.78*u) + 0.005
			}
			p.accent.addSweptTube(hornPts, hornRad, 8, true, true)
		}
	}

	// 4. Twin massive rune-carved granite pillars flanking the backrest.
	backZ := cz - seatD + 0.04
	backBotY := sy + 0.04
	backTopY := sy + 1.48
	pillarTopY := backTopY + 0.14

	for _, sx := range []float64{-1, 1} {
		px := sx * (seatW + 0.04)
		// Massive square-chamfered granite column
		p.primary.addChamferedSlab(px, baseY, pillarTopY, backZ-0.02, 0.125, 0.125, 0.035)
		// Bronze base & capital collars
		p.accent.addChamferedSlab(px, baseY+0.12, baseY+0.20, backZ-0.02, 0.14, 0.14, 0.035)
		p.accent.addChamferedSlab(px, pillarTopY, pillarTopY+0.08, backZ-0.02, 0.15, 0.15, 0.04)
		// Stepped dwarven anvil cap finial
		p.primary.addChamferedSlab(px, pillarTopY+0.08, pillarTopY+0.18, backZ-0.02, 0.11, 0.11, 0.03)
		p.accent.addBox(px, pillarTopY+0.20, backZ-0.02, 0.08, 0.022, 0.08)

		// Recessed vertical rune channel on front face of each pillar + procedural amber rune glyphs
		frontZ := backZ + 0.106
		p.secondary.addBox(px, 0.5*(armTopY+backTopY), frontZ-0.006, 0.068, 0.5*(backTopY-armTopY)-0.04, 0.010)
		// 5 deterministic geometric Dwarven rune glyphs stacked vertically
		const runeCount = 5
		spanH := (backTopY - armTopY) - 0.18
		for g := range runeCount {
			ry := armTopY + 0.09 + (float64(g)+0.5)*(spanH/float64(runeCount))
			mthrcAddDwarvenRune(p.detail, px, ry, frontZ+0.008, 0.044, 0.062, rng)
		}
	}

	// 5. Angular monolith backrest with layered geometric chevron relief.
	p.primary.addChamferedSlab(0, backBotY, backTopY, backZ-0.04, seatW-0.06, 0.075, 0.04)
	p.secondary.addBox(0, 0.5*(backBotY+backTopY), backZ+0.038, seatW-0.14, 0.5*(backTopY-backBotY)-0.08, 0.016)
	// Bronze frame molding around backrest panel
	p.accent.addBox(0, backBotY+0.05, backZ+0.048, seatW-0.10, 0.026, 0.020)
	p.accent.addBox(0, backTopY-0.05, backZ+0.048, seatW-0.10, 0.026, 0.020)
	// Tall stack of geometric bronze & stone chevrons up the center of the backrest
	const chevRows = 5
	for r := range chevRows {
		cy := backBotY + 0.20 + float64(r)*0.24 + rng.rangeF(-0.006, 0.006)
		mthrcAddChevronRelief(p.accent, 0, cy, backZ+0.058, 0.34, 0.11, 0.026, 0.018, 1)
	}

	// 6. Stepped Mountain-King geometric crown crest with amber rune hearth core.
	crestY := backTopY
	p.primary.addChamferedSlab(0, crestY, crestY+0.14, backZ-0.03, 0.42, 0.085, 0.05)
	p.primary.addChamferedSlab(0, crestY+0.14, crestY+0.28, backZ-0.03, 0.28, 0.078, 0.04)
	p.accent.addChamferedSlab(0, crestY+0.28, crestY+0.36, backZ-0.03, 0.17, 0.072, 0.03)
	// Central angular mountain-peak bronze emblem & glowing amber diamond core
	mthrcAddChevronRelief(p.accent, 0, crestY+0.12, backZ+0.062, 0.32, 0.13, 0.030, 0.022, 1)
	p.detail.addOrientedBox(
		math3d.Vec3{X: 0, Y: float32(crestY + 0.18), Z: float32(backZ + 0.068)},
		mthrcNormalize(math3d.Vec3{X: 1, Y: 1}),
		mthrcNormalize(math3d.Vec3{X: -1, Y: 1}),
		math3d.Vec3{Z: 1},
		0.052, 0.052, 0.018,
	)
}

// mthrcAddChevronRelief adds one or more nested V-shaped angular chevron bars centered at (cx, cy, cz).
func mthrcAddChevronRelief(b *mthrcMeshBuilder, cx, cy, cz, halfW, rise, barThick, depth float64, count int) {
	if count < 1 {
		count = 1
	}
	step := 0.0
	if count > 1 {
		step = (halfW * 1.4) / float64(count)
	}
	for i := range count {
		xOff := cx
		hw := halfW
		if count > 1 {
			xOff = cx - halfW*0.7 + (float64(i)+0.5)*step
			hw = step * 0.42
		}
		// Left diagonal arm
		lMid := math3d.Vec3{X: float32(xOff - hw*0.5), Y: float32(cy), Z: float32(cz)}
		lDir := mthrcNormalize(math3d.Vec3{X: float32(hw), Y: float32(rise)})
		lPerp := math3d.Vec3{X: -lDir.Y, Y: lDir.X}
		armLen := math.Hypot(hw, rise) * 0.52
		b.addOrientedBox(lMid, lDir, lPerp, math3d.Vec3{Z: 1}, armLen, barThick*0.5, depth*0.5)

		// Right diagonal arm
		rMid := math3d.Vec3{X: float32(xOff + hw*0.5), Y: float32(cy), Z: float32(cz)}
		rDir := mthrcNormalize(math3d.Vec3{X: float32(hw), Y: float32(-rise)})
		rPerp := math3d.Vec3{X: -rDir.Y, Y: rDir.X}
		b.addOrientedBox(rMid, rDir, rPerp, math3d.Vec3{Z: 1}, armLen, barThick*0.5, depth*0.5)
	}
}

// mthrcAddDwarvenRune carves a deterministic angular rune glyph out of thin boxes.
func mthrcAddDwarvenRune(b *mthrcMeshBuilder, cx, cy, cz, hw, hh float64, rng *mthrcRNG) {
	const stroke = 0.0065
	const depth = 0.008
	// Central vertical stave
	b.addBox(cx, cy, cz, stroke, hh, depth)
	// Deterministic diagonal and horizontal branches
	pattern := int(rng.nextU64() % 4)
	switch pattern {
	case 0: // Ansuz/Fehu-like twin right branches
		b.addOrientedBox(
			math3d.Vec3{X: float32(cx + hw*0.45), Y: float32(cy + hh*0.45), Z: float32(cz)},
			mthrcNormalize(math3d.Vec3{X: 1, Y: -0.65}),
			mthrcNormalize(math3d.Vec3{X: 0.65, Y: 1}),
			math3d.Vec3{Z: 1},
			hw*0.55, stroke, depth,
		)
		b.addOrientedBox(
			math3d.Vec3{X: float32(cx + hw*0.45), Y: float32(cy - hh*0.05), Z: float32(cz)},
			mthrcNormalize(math3d.Vec3{X: 1, Y: -0.65}),
			mthrcNormalize(math3d.Vec3{X: 0.65, Y: 1}),
			math3d.Vec3{Z: 1},
			hw*0.55, stroke, depth,
		)
	case 1: // Algiz-like twin upward fork
		for _, sx := range []float64{-1, 1} {
			b.addOrientedBox(
				math3d.Vec3{X: float32(cx + sx*hw*0.45), Y: float32(cy + hh*0.35), Z: float32(cz)},
				mthrcNormalize(math3d.Vec3{X: float32(sx), Y: 0.85}),
				mthrcNormalize(math3d.Vec3{X: -0.85, Y: float32(sx)}),
				math3d.Vec3{Z: 1},
				hw*0.55, stroke, depth,
			)
		}
	case 2: // Othala/Diamond rune
		b.addOrientedBox(
			math3d.Vec3{X: float32(cx), Y: float32(cy + hh*0.15), Z: float32(cz)},
			mthrcNormalize(math3d.Vec3{X: 1, Y: 1}),
			mthrcNormalize(math3d.Vec3{X: -1, Y: 1}),
			math3d.Vec3{Z: 1},
			hw*0.55, hw*0.55, depth*0.8,
		)
	default: // Crossed spear rune
		b.addBox(cx, cy+hh*0.25, cz, hw*0.85, stroke, depth)
		b.addOrientedBox(
			math3d.Vec3{X: float32(cx), Y: float32(cy - hh*0.25), Z: float32(cz)},
			mthrcNormalize(math3d.Vec3{X: 1, Y: 0.7}),
			mthrcNormalize(math3d.Vec3{X: -0.7, Y: 1}),
			math3d.Vec3{Z: 1},
			hw*0.82, stroke, depth,
		)
	}
}

// -----------------------------------------------------------------------------
// Build & GLB export
// -----------------------------------------------------------------------------

func mthrcBuild(opts mthrcOptions) (*scenemodel.Built, mthrcReport, error) {
	style := opts.Style
	if style == "" {
		style = mthrcDefaultStyle
	}
	defW, defD, defH := mthrcDefaultDims(style, opts.Dais)
	targetW := opts.Width
	if targetW == 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD == 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH == 0 {
		targetH = defH
	}

	rng := mthrcNewRNG(opts.Seed)
	pal := mthrcNewPalette(style)

	baseY := 0.0
	if opts.Dais {
		baseY = mthrcBuildDais(pal, style)
	}

	switch style {
	case "iron":
		mthrcBuildIron(pal, baseY, rng)
	case "dwarven":
		mthrcBuildDwarven(pal, baseY, rng)
	default:
		mthrcBuildRoyal(pal, baseY, rng)
	}

	// Measure raw bounds across all non-empty submeshes.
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

	// Center on X/Z, ground at Y=0, apply target scaling, and re-normalize normals via inverse-transpose.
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
			b.nrm[i] = mthrcNormalize(math3d.Vec3{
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
				DoubleSided: sl.spec.doubleSided,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mthrcCleanZero(bMin[axis])
		bMax[axis] = mthrcCleanZero(bMax[axis])
	}

	nodeName := "thronechair_" + style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mthrcReport{}, err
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

	rep := mthrcReport{
		Style:       style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
		Dais:        opts.Dais,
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

func mthrcWriteGLB(outPath string, opts mthrcOptions) (mthrcReport, error) {
	built, rep, err := mthrcBuild(opts)
	if err != nil {
		return mthrcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mthrcReport{}, fmt.Errorf("gen mesh throne: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mthrcReport{}, err
	}
	if err := mthrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mthrcReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mthrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshthrone-*.tmp")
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

func mthrcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mthrcAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mthrcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mthrcScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mthrcDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mthrcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mthrcLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mthrcNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mthrcLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
