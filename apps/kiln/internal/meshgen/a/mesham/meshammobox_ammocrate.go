package mesham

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
	mammcDefaultStyle = "wood"
	mammcDefaultOpen  = 0.65
	mammcDefaultSeed  = int64(1)
	mammcMinDim       = 0.15
	mammcMaxDim       = 10.0
	mammcMaxOpenRad   = 100.0 * math.Pi / 180.0
)

// mammcCommand builds the wood-crate, tactical-case and scifi-crate styles of kiln gen mesh ammobox, the models kiln gen mesh ammocrate made before it was merged into ammobox.
var mammcCommand = &clikit.Command{
	Name:   "meshammobox",
	Define: mammcDefine,
}

type mammcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mammcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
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

type mammcResult struct {
	clikit.Result
	mammcReport
}

func mammcDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "tactical":
		return 0.78, 0.48, 0.30
	case "scifi":
		return 0.92, 0.54, 0.44
	default:
		return 0.88, 0.44, 0.36
	}
}

func mammcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mammcDefaultStyle, "ammo crate `style`: wood, tactical, or scifi")
	fs.Float64Var(&width, "width", 0, "crate body `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "crate body `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "closed crate `height` in meters (0 uses style default)")
	fs.Float64Var(&openFrac, "open", mammcDefaultOpen, "hinged lid opening `fraction` in [0, 1] (0 closed, 1 wide open)")
	fs.BoolVar(&lit, "lit", true, "enable glowing status lock LEDs and plasma charge canisters on scifi style")
	fs.Int64Var(&seed, "seed", mammcDefaultSeed, "deterministic PRNG `seed` for interior ordnance and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ammobox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ammobox needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wood", "tactical", "scifi":
		default:
			return clikit.Usagef("-style must be wood, tactical, or scifi, got %q", style)
		}

		if err := mammcValidateDim("width", width); err != nil {
			return err
		}
		if err := mammcValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mammcValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openFrac)
		}

		opts := mammcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openFrac,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mammcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mammcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshammobox"},
			mammcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mammcValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mammcMinDim || v > mammcMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mammcMinDim, mammcMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mammcRNG struct {
	state uint64
}

func mammcNewRNG(seed int64) *mammcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mammcRNG{state: s}
}

func (r *mammcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mammcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mammcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material definitions & style palettes
// -----------------------------------------------------------------------------

type mammcMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mammcSlot struct {
	spec    mammcMatSpec
	builder *mammcMeshBuilder
}

type mammcPalette struct {
	slots []mammcSlot
	byKey map[string]*mammcMeshBuilder
}

func mammcNewPalette() *mammcPalette {
	return &mammcPalette{
		byKey: make(map[string]*mammcMeshBuilder),
	}
}

func (p *mammcPalette) add(spec mammcMatSpec) *mammcMeshBuilder {
	b := &mammcMeshBuilder{}
	p.slots = append(p.slots, mammcSlot{spec: spec, builder: b})
	p.byKey[spec.name] = b
	return b
}

func (p *mammcPalette) snapshotCounts() []int {
	counts := make([]int, len(p.slots))
	for i, sl := range p.slots {
		counts[i] = len(sl.builder.pos)
	}
	return counts
}

// rotateFrom pivots every vertex and normal appended after the snapshot around
// the horizontal rear hinge axis (y = hingeY, z = hingeZ) by angle theta (rad).
func (p *mammcPalette) rotateFrom(counts []int, hingeY, hingeZ, theta float64) {
	if math.Abs(theta) < 1e-9 {
		return
	}
	ct, st := math.Cos(theta), math.Sin(theta)
	for i, sl := range p.slots {
		b := sl.builder
		start := counts[i]
		for v := start; v < len(b.pos); v++ {
			pt := b.pos[v]
			dy := float64(pt.Y) - hingeY
			dz := float64(pt.Z) - hingeZ
			b.pos[v] = math3d.Vec3{
				X: pt.X,
				Y: float32(hingeY + dy*ct + dz*st),
				Z: float32(hingeZ - dy*st + dz*ct),
			}
			n := b.nrm[v]
			ny := float64(n.Y)
			nz := float64(n.Z)
			b.nrm[v] = mammcNormalize(math3d.Vec3{
				X: n.X,
				Y: float32(ny*ct + nz*st),
				Z: float32(-ny*st + nz*ct),
			})
		}
	}
}

func mammcRotatePt(pt math3d.Vec3, hingeY, hingeZ, theta float64) math3d.Vec3 {
	ct, st := math.Cos(theta), math.Sin(theta)
	dy := float64(pt.Y) - hingeY
	dz := float64(pt.Z) - hingeZ
	return math3d.Vec3{
		X: pt.X,
		Y: float32(hingeY + dy*ct + dz*st),
		Z: float32(hingeZ - dy*st + dz*ct),
	}
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mammcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mammcMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mammcMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mammcNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mammcMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mammcMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mammcSub(p1, p0)
	e2 := mammcSub(p2, p0)
	n := mammcNormalize(mammcCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with half-extents (hx, hy, hz).
func (b *mammcMeshBuilder) addBox(cx, cy, cz, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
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

// addBeveledBox builds a rectangular prism with chamfered vertical corners and top/bottom bevels.
func (b *mammcMeshBuilder) addBeveledBox(cx, y0, y1, cz, hx, hz, chamfer, bevel float64) {
	if hx <= 1e-5 || hz <= 1e-5 || y1-y0 <= 1e-5 {
		return
	}
	if chamfer > hx*0.38 {
		chamfer = hx * 0.38
	}
	if chamfer > hz*0.38 {
		chamfer = hz * 0.38
	}
	if bevel > (y1-y0)*0.32 {
		bevel = (y1 - y0) * 0.32
	}
	ring := func(inset float64) [][2]float64 {
		ax := hx - inset
		az := hz - inset
		c := math.Max(0.002, chamfer-inset*0.45)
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
	rBot := ring(bevel)
	rLow := ring(0)
	rHi := ring(0)
	rTop := ring(bevel)
	yLow := y0 + bevel
	yHi := y1 - bevel

	levels := [][][2]float64{rBot, rLow, rHi, rTop}
	ys := []float64{y0, yLow, yHi, y1}
	n := len(rBot)
	for li := 0; li < len(levels)-1; li++ {
		ya, yb := ys[li], ys[li+1]
		if math.Abs(yb-ya) < 1e-6 {
			continue
		}
		ra, rb := levels[li], levels[li+1]
		for i := range n {
			j := (i + 1) % n
			b.addFlatQuad(
				math3d.Vec3{X: float32(ra[i][0]), Y: float32(ya), Z: float32(ra[i][1])},
				math3d.Vec3{X: float32(ra[j][0]), Y: float32(ya), Z: float32(ra[j][1])},
				math3d.Vec3{X: float32(rb[j][0]), Y: float32(yb), Z: float32(rb[j][1])},
				math3d.Vec3{X: float32(rb[i][0]), Y: float32(yb), Z: float32(rb[i][1])},
			)
		}
	}

	topCenter := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
	botCenter := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
	topRing := make([]uint32, n)
	botRing := make([]uint32, n)
	for i := range n {
		u := float32(0.5 + (rTop[i][0]-cx)/(2*hx))
		v := float32(0.5 + (rTop[i][1]-cz)/(2*hz))
		topRing[i] = b.addVertex(math3d.Vec3{X: float32(rTop[i][0]), Y: float32(y1), Z: float32(rTop[i][1])}, math3d.Vec3{Y: 1}, u, v)
		botRing[i] = b.addVertex(math3d.Vec3{X: float32(rBot[i][0]), Y: float32(y0), Z: float32(rBot[i][1])}, math3d.Vec3{Y: -1}, u, v)
	}
	for i := range n {
		j := (i + 1) % n
		b.addTri(topCenter, topRing[i], topRing[j])
		b.addTri(botCenter, botRing[j], botRing[i])
	}
}

type mammcLathePt struct {
	r float64
	t float64 // position along revolution axis
}

// addLatheY revolves a (radius, y) profile around a vertical axis at (cx, cz).
func (b *mammcMeshBuilder) addLatheY(cx, cz float64, profile []mammcLathePt, segs int, capBottom, capTop bool) {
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
			dy = profile[1].t - profile[0].t
		case i == rings-1:
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].t - profile[i-1].t
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].t - profile[i-1].t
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
				Y: float32(pt.t),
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
		cIdx := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(pt.t), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + pt.r*ca), Y: float32(pt.t), Z: float32(cz + pt.r*sa)},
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
		cIdx := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(pt.t), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + pt.r*ca), Y: float32(pt.t), Z: float32(cz + pt.r*sa)},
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

// addLatheX revolves a (radius, x) profile around a horizontal X axis at (cy, cz).
func (b *mammcMeshBuilder) addLatheX(cy, cz float64, profile []mammcLathePt, segs int, capMin, capMax bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	profNR := make([]float64, rings)
	profNX := make([]float64, rings)
	for i := range rings {
		var dr, dx float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dx = profile[1].t - profile[0].t
		case i == rings-1:
			dr = profile[i].r - profile[i-1].r
			dx = profile[i].t - profile[i-1].t
		default:
			dr = profile[i+1].r - profile[i-1].r
			dx = profile[i+1].t - profile[i-1].t
		}
		nr, nx := dx, -dr
		l := math.Hypot(nr, nx)
		if l < 1e-8 {
			nr, nx = 1, 0
		} else {
			nr /= l
			nx /= l
		}
		profNR[i] = nr
		profNX[i] = nx
	}

	ringStart := make([]uint32, rings)
	for i, pt := range profile {
		ringStart[i] = uint32(len(b.pos))
		vc := float32(i) / float32(rings-1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(pt.t),
				Y: float32(cy + pt.r*ca),
				Z: float32(cz + pt.r*sa),
			}
			n := math3d.Vec3{
				X: float32(profNX[i]),
				Y: float32(profNR[i] * ca),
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
			b.addTri(v00, v11, v10)
			b.addTri(v00, v01, v11)
		}
	}

	if capMin && profile[0].r > 1e-5 {
		pt := profile[0]
		cIdx := b.addVertex(math3d.Vec3{X: float32(pt.t), Y: float32(cy), Z: float32(cz)}, math3d.Vec3{X: -1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(pt.t), Y: float32(cy + pt.r*ca), Z: float32(cz + pt.r*sa)},
				math3d.Vec3{X: -1},
				float32(0.5+0.5*ca),
				float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(cIdx, ring[(s+1)%segs], ring[s])
		}
	}

	if capMax && profile[rings-1].r > 1e-5 {
		pt := profile[rings-1]
		cIdx := b.addVertex(math3d.Vec3{X: float32(pt.t), Y: float32(cy), Z: float32(cz)}, math3d.Vec3{X: 1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(pt.t), Y: float32(cy + pt.r*ca), Z: float32(cz + pt.r*sa)},
				math3d.Vec3{X: 1},
				float32(0.5+0.5*ca),
				float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(cIdx, ring[s], ring[(s+1)%segs])
		}
	}
}

// addTube sweeps a circular cross-section between arbitrary 3D points p0 and p1.
func (b *mammcMeshBuilder) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, capEnds bool) {
	axis := mammcSub(p1, p0)
	length := mammcLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mammcScale(axis, float32(1.0/length))
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(mammcDot(dir, up))) > 0.92 {
		up = math3d.Vec3{X: 1}
	}
	t1 := mammcNormalize(mammcCross(dir, up))
	t2 := mammcNormalize(mammcCross(dir, t1))

	start0 := uint32(len(b.pos))
	for s := 0; s <= segs; s++ {
		ang := 2 * math.Pi * float64(s) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mammcAdd(mammcScale(t1, ca), mammcScale(t2, sa))
		u := float32(s) / float32(segs)
		b.addVertex(mammcAdd(p0, mammcScale(radial, float32(r0))), radial, u, 0)
		b.addVertex(mammcAdd(p1, mammcScale(radial, float32(r1))), radial, u, 1)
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
			negDir := mammcScale(dir, -1)
			c0 := b.addVertex(p0, negDir, 0.5, 0.5)
			ring := make([]uint32, segs)
			for s := range segs {
				ang := 2 * math.Pi * float64(s) / float64(segs)
				ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
				radial := mammcAdd(mammcScale(t1, ca), mammcScale(t2, sa))
				ring[s] = b.addVertex(mammcAdd(p0, mammcScale(radial, float32(r0))), negDir, float32(0.5+0.5*float64(ca)), float32(0.5+0.5*float64(sa)))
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
				radial := mammcAdd(mammcScale(t1, ca), mammcScale(t2, sa))
				ring[s] = b.addVertex(mammcAdd(p1, mammcScale(radial, float32(r1))), dir, float32(0.5+0.5*float64(ca)), float32(0.5+0.5*float64(sa)))
			}
			for s := range segs {
				b.addTri(c1, ring[s], ring[(s+1)%segs])
			}
		}
	}
}

func (b *mammcMeshBuilder) addPathTube(pts []math3d.Vec3, r float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.addTube(pts[i], pts[i+1], r, r, segs, i == 0 || i == len(pts)-2)
	}
}

// addSphere adds a UV ellipsoid at (cx, cy, cz).
func (b *mammcMeshBuilder) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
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

// -----------------------------------------------------------------------------
// Style 1: Wood — Olive-drab stenciled military timber artillery ammo crate
// -----------------------------------------------------------------------------

func mammcBuildWood(pal *mammcPalette, w, d, h, openAngle float64, rng *mammcRNG) {
	oliveWood := pal.add(mammcMatSpec{
		name:      "olive_wood",
		color:     math3d.Vec4{X: 0.29, Y: 0.33, Z: 0.22, W: 1},
		roughness: 0.84,
		metallic:  0.02,
	})
	darkWood := pal.add(mammcMatSpec{
		name:      "dark_wood",
		color:     math3d.Vec4{X: 0.21, Y: 0.24, Z: 0.16, W: 1},
		roughness: 0.87,
		metallic:  0.02,
	})
	stencil := pal.add(mammcMatSpec{
		name:      "stencil_cream",
		color:     math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.66, W: 1},
		roughness: 0.78,
		metallic:  0.02,
	})
	iron := pal.add(mammcMatSpec{
		name:      "forged_iron",
		color:     math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1},
		roughness: 0.48,
		metallic:  0.84,
	})
	rope := pal.add(mammcMatSpec{
		name:      "manila_rope",
		color:     math3d.Vec4{X: 0.65, Y: 0.54, Z: 0.35, W: 1},
		roughness: 0.92,
		metallic:  0.0,
	})
	brass := pal.add(mammcMatSpec{
		name:      "brass_casing",
		color:     math3d.Vec4{X: 0.82, Y: 0.65, Z: 0.28, W: 1},
		roughness: 0.24,
		metallic:  0.92,
	})
	copper := pal.add(mammcMatSpec{
		name:      "copper_band",
		color:     math3d.Vec4{X: 0.74, Y: 0.42, Z: 0.26, W: 1},
		roughness: 0.28,
		metallic:  0.90,
	})
	ordGreen := pal.add(mammcMatSpec{
		name:      "ordnance_green",
		color:     math3d.Vec4{X: 0.24, Y: 0.32, Z: 0.19, W: 1},
		roughness: 0.52,
		metallic:  0.24,
	})

	hw := w * 0.5
	hd := d * 0.5
	skidH := h * 0.10
	lidThick := h * 0.12
	bodyY0 := skidH
	bodyY1 := h - lidThick
	bodyH := bodyY1 - bodyY0
	wallT := math.Min(w, d) * 0.065
	floorT := bodyH * 0.11

	// Bottom runner skids grounded at y = 0.
	skidW := w * 0.085
	for _, sx := range []float64{-hw + skidW*1.3, hw - skidW*1.3} {
		darkWood.addBeveledBox(sx, 0, skidH, 0, skidW*0.5, hd*0.96, skidW*0.12, skidH*0.12)
	}

	// Hollow lower crate body: floor planks + 4 planked walls.
	floorTop := bodyY0 + floorT
	oliveWood.addBox(0, bodyY0+floorT*0.5, 0, hw-wallT*0.2, floorT*0.5, hd-wallT*0.2)

	nPlanks := 3
	plankH := bodyH / float64(nPlanks)
	gap := plankH * 0.04
	for i := range nPlanks {
		py := bodyY0 + (float64(i)+0.5)*plankH
		ph := (plankH - gap) * 0.5
		jitter := rng.rangeF(-0.0012, 0.0012)
		// Front & back walls
		oliveWood.addBox(0, py, hd-wallT*0.5+jitter, hw, ph, wallT*0.5)
		oliveWood.addBox(0, py, -hd+wallT*0.5-jitter, hw, ph, wallT*0.5)
		// Left & right walls
		oliveWood.addBox(-hw+wallT*0.5-jitter, py, 0, wallT*0.5, ph, hd-wallT)
		oliveWood.addBox(hw-wallT*0.5+jitter, py, 0, wallT*0.5, ph, hd-wallT)
	}

	// Exterior reinforcing frame battens (vertical corner cleats + horizontal rails).
	battenT := wallT * 0.55
	battenW := math.Min(w, d) * 0.11
	for _, sx := range []float64{-hw + battenW*0.5, hw - battenW*0.5} {
		darkWood.addBox(sx, bodyY0+bodyH*0.5, hd+battenT*0.5, battenW*0.5, bodyH*0.5, battenT*0.5)
		darkWood.addBox(sx, bodyY0+bodyH*0.5, -hd-battenT*0.5, battenW*0.5, bodyH*0.5, battenT*0.5)
	}
	for _, sz := range []float64{-hd + battenW*0.5, hd - battenW*0.5} {
		darkWood.addBox(-hw-battenT*0.5, bodyY0+bodyH*0.5, sz, battenT*0.5, bodyH*0.5, battenW*0.5)
		darkWood.addBox(hw+battenT*0.5, bodyY0+bodyH*0.5, sz, battenT*0.5, bodyH*0.5, battenW*0.5)
	}
	// Top and bottom horizontal trim battens on front and back.
	railH := bodyH * 0.13
	for _, ry := range []float64{bodyY0 + railH*0.5, bodyY1 - railH*0.5} {
		darkWood.addBox(0, ry, hd+battenT*0.42, hw-battenW, railH*0.5, battenT*0.42)
		darkWood.addBox(0, ry, -hd-battenT*0.42, hw-battenW, railH*0.5, battenT*0.42)
	}

	// Stenciled military markings (thin raised stencil bars/stripes on front & sides).
	stZ := hd + 0.0025
	stencil.addBox(0, bodyY0+bodyH*0.62, stZ, w*0.20, bodyH*0.045, 0.002)
	stencil.addBox(-w*0.09, bodyY0+bodyH*0.46, stZ, w*0.07, bodyH*0.032, 0.002)
	stencil.addBox(w*0.09, bodyY0+bodyH*0.46, stZ, w*0.08, bodyH*0.032, 0.002)
	stencil.addBox(0, bodyY0+bodyH*0.33, stZ, w*0.14, bodyH*0.024, 0.002)

	// Forged iron corner L-brackets with rivets.
	brThick := 0.006
	brLen := battenW * 0.95
	brH := bodyH * 0.24
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			for _, yPos := range []float64{bodyY0 + brH*0.55, bodyY1 - brH*0.55} {
				cx := xSign * (hw + battenT)
				cz := zSign * (hd + battenT)
				iron.addBox(cx-xSign*brLen*0.5, yPos, cz+zSign*brThick*0.5, brLen*0.5, brH*0.5, brThick*0.5)
				iron.addBox(cx+xSign*brThick*0.5, yPos, cz-zSign*brLen*0.5, brThick*0.5, brH*0.5, brLen*0.5)
				// Dome bolts
				iron.addSphere(cx-xSign*brLen*0.65, yPos, cz+zSign*(brThick+0.002), 0.005, 0.005, 0.004, 5, 8)
				iron.addSphere(cx+xSign*(brThick+0.002), yPos, cz-zSign*brLen*0.65, 0.004, 0.005, 0.005, 5, 8)
			}
		}
	}

	// Side rope carry handles (wooden cleats + braided catenary rope loops).
	cleatY := bodyY0 + bodyH*0.66
	ropeR := math.Min(w, d) * 0.022
	for _, xSign := range []float64{-1, 1} {
		cx := xSign * (hw + battenT*0.95)
		darkWood.addBox(cx+xSign*0.012, cleatY, 0, 0.012, bodyH*0.12, d*0.24)
		// Rope loop hanging down in a natural U curve.
		var pts []math3d.Vec3
		segs := 10
		spanZ := d * 0.18
		dropY := bodyH * 0.30
		outX := cx + xSign*(0.022+ropeR)
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			u := t*2 - 1 // -1..1
			z := u * spanZ
			y := cleatY - dropY*(1-u*u)
			x := outX + xSign*(0.014*(1-u*u))
			pts = append(pts, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
		}
		rope.addPathTube(pts, ropeR, 8)
	}

	// Front lower latch base plates & staples.
	latchXs := []float64{-w * 0.27, w * 0.27}
	for _, lx := range latchXs {
		lz := hd + battenT + 0.004
		iron.addBox(lx, bodyY1-bodyH*0.17, lz, 0.022, bodyH*0.13, 0.005)
		// Wire bail loop
		p0 := math3d.Vec3{X: float32(lx - 0.012), Y: float32(bodyY1 - bodyH*0.12), Z: float32(lz + 0.006)}
		p1 := math3d.Vec3{X: float32(lx + 0.012), Y: float32(bodyY1 - bodyH*0.12), Z: float32(lz + 0.006)}
		iron.addTube(p0, p1, 0.0035, 0.0035, 6, true)
	}

	// Rear hinge knuckles along hinge axis (y = bodyY1, z = -hd - battenT).
	hingeY := bodyY1
	hingeZ := -hd - battenT*0.75
	for _, hxPos := range []float64{-w * 0.28, w * 0.28} {
		// Lower strap on body back
		iron.addBox(hxPos, bodyY1-bodyH*0.16, -hd-battenT-0.004, 0.020, bodyH*0.16, 0.004)
		// Cylindrical hinge barrel
		p0 := math3d.Vec3{X: float32(hxPos - 0.024), Y: float32(hingeY), Z: float32(hingeZ)}
		p1 := math3d.Vec3{X: float32(hxPos + 0.024), Y: float32(hingeY), Z: float32(hingeZ)}
		iron.addTube(p0, p1, 0.009, 0.009, 10, true)
	}

	// Interior wooden cradles + artillery shells + fragmentation grenades.
	innerW := w - 2*wallT
	innerD := d - 2*wallT
	innerH := bodyY1 - floorTop

	// Partition wall separating shell bay (left ~70%) and grenade bay (right ~30%).
	partX := -innerW*0.5 + innerW*0.68
	darkWood.addBox(partX, floorTop+innerH*0.44, 0, wallT*0.38, innerH*0.44, innerD*0.48)

	// Two notched timber cradle saddles in shell bay.
	shellBayX0 := -innerW * 0.48
	shellBayX1 := partX - wallT*0.5
	shellLen := (shellBayX1 - shellBayX0) * 0.90
	shellCenterX := 0.5 * (shellBayX0 + shellBayX1)
	cradleH := innerH * 0.26
	for _, cx := range []float64{shellCenterX - shellLen*0.28, shellCenterX + shellLen*0.24} {
		darkWood.addBox(cx, floorTop+cradleH*0.5, 0, wallT*0.32, cradleH*0.5, innerD*0.47)
	}

	// 3 brass artillery shells nestled horizontally along X.
	nShells := 3
	shellR := math.Min(innerD/(float64(nShells)*2.55), innerH*0.27)
	shellY := floorTop + cradleH + shellR*0.85
	for i := range nShells {
		frac := (float64(i) + 0.5) / float64(nShells)
		sz := -innerD*0.44 + frac*innerD*0.88 + rng.rangeF(-0.003, 0.003)
		xMin := shellCenterX - shellLen*0.5 + rng.rangeF(-0.004, 0.004)
		xCasingEnd := xMin + shellLen*0.62
		xBandEnd := xCasingEnd + shellLen*0.07
		xOgiveEnd := xMin + shellLen*0.92
		xTip := xMin + shellLen

		// Brass rimmed cartridge casing
		brass.addLatheX(shellY, sz, []mammcLathePt{
			{r: shellR * 1.08, t: xMin},
			{r: shellR * 1.08, t: xMin + shellLen*0.03},
			{r: shellR * 0.96, t: xMin + shellLen*0.04},
			{r: shellR * 0.98, t: xMin + shellLen*0.46},
			{r: shellR * 0.88, t: xCasingEnd},
		}, 14, true, false)

		// Copper driving band
		copper.addLatheX(shellY, sz, []mammcLathePt{
			{r: shellR * 0.92, t: xCasingEnd},
			{r: shellR * 0.94, t: 0.5 * (xCasingEnd + xBandEnd)},
			{r: shellR * 0.88, t: xBandEnd},
		}, 14, false, false)

		// Olive-green ogive warhead
		ordGreen.addLatheX(shellY, sz, []mammcLathePt{
			{r: shellR * 0.88, t: xBandEnd},
			{r: shellR * 0.82, t: xBandEnd + (xOgiveEnd-xBandEnd)*0.35},
			{r: shellR * 0.62, t: xBandEnd + (xOgiveEnd-xBandEnd)*0.72},
			{r: shellR * 0.34, t: xOgiveEnd},
		}, 14, false, false)

		// Brass nose fuze tip
		brass.addLatheX(shellY, sz, []mammcLathePt{
			{r: shellR * 0.34, t: xOgiveEnd},
			{r: shellR * 0.18, t: xOgiveEnd + (xTip-xOgiveEnd)*0.65},
			{r: shellR * 0.05, t: xTip},
		}, 12, false, true)
	}

	// Fragmentation grenades in right compartment.
	grenX := 0.5 * (partX + wallT*0.5 + innerW*0.48)
	grenR := math.Min((innerW*0.48-partX-wallT)*0.34, innerH*0.24)
	nGrens := 3
	for i := range nGrens {
		frac := (float64(i) + 0.5) / float64(nGrens)
		gz := -innerD*0.42 + frac*innerD*0.84
		gx := grenX + rng.rangeF(-grenR*0.18, grenR*0.18)
		gy := floorTop + grenR*1.15
		// Ribbed egg body
		ordGreen.addSphere(gx, gy, gz, grenR, grenR*1.18, grenR, 8, 12)
		// Fuze collar & neck
		iron.addLatheY(gx, gz, []mammcLathePt{
			{r: grenR * 0.42, t: gy + grenR*1.02},
			{r: grenR * 0.45, t: gy + grenR*1.38},
			{r: grenR * 0.32, t: gy + grenR*1.46},
		}, 10, false, true)
		// Spoon lever on side
		iron.addBox(gx+grenR*0.72, gy+grenR*0.65, gz, grenR*0.12, grenR*0.62, grenR*0.20)
		// Pull ring
		p0 := math3d.Vec3{X: float32(gx - grenR*0.48), Y: float32(gy + grenR*1.32), Z: float32(gz)}
		p1 := math3d.Vec3{X: float32(gx - grenR*0.82), Y: float32(gy + grenR*1.18), Z: float32(gz)}
		iron.addTube(p0, p1, grenR*0.09, grenR*0.09, 6, true)
	}

	// ---- Hinged battened wooden lid ----
	lidSnap := pal.snapshotCounts()

	// Main multi-plank lid panel
	lidPlanks := 3
	lidPlankD := d / float64(lidPlanks)
	for i := range lidPlanks {
		pz := -hd + (float64(i)+0.5)*lidPlankD
		oliveWood.addBox(0, bodyY1+lidThick*0.42, pz, hw+battenT*0.2, lidThick*0.42, lidPlankD*0.485)
	}
	// Transverse top lid battens
	for _, bx := range []float64{-hw + battenW*1.1, 0, hw - battenW*1.1} {
		darkWood.addBox(bx, bodyY1+lidThick*0.86, 0, battenW*0.55, lidThick*0.24, hd+battenT*0.45)
	}
	// Underside perimeter sealing lip
	lipH := lidThick * 0.25
	darkWood.addBox(0, bodyY1-lipH*0.4, hd-wallT*0.8, hw-wallT*1.1, lipH*0.5, wallT*0.35)
	darkWood.addBox(0, bodyY1-lipH*0.4, -hd+wallT*0.8, hw-wallT*1.1, lipH*0.5, wallT*0.35)
	// Top stencil strip
	stencil.addBox(0, bodyY1+lidThick*0.86, 0, w*0.22, 0.0025, d*0.16)
	// Lid corner iron straps & upper hinge straps & upper hasp clasps
	for _, lx := range latchXs {
		iron.addBox(lx, bodyY1+lidThick*0.35, hd+battenT+0.004, 0.020, lidThick*0.45, 0.005)
	}
	for _, hxPos := range []float64{-w * 0.28, w * 0.28} {
		iron.addBox(hxPos, bodyY1+lidThick*0.92, -hd+d*0.12, 0.020, 0.005, d*0.14)
	}

	pal.rotateFrom(lidSnap, hingeY, hingeZ, openAngle)
}

// -----------------------------------------------------------------------------
// Style 2: Tactical — Rugged ribbed polymer pelican waterproof case
// -----------------------------------------------------------------------------

func mammcBuildTactical(pal *mammcPalette, w, d, h, openAngle float64, rng *mammcRNG) {
	polyTan := pal.add(mammcMatSpec{
		name:      "polymer_tan",
		color:     math3d.Vec4{X: 0.60, Y: 0.52, Z: 0.39, W: 1},
		roughness: 0.62,
		metallic:  0.04,
	})
	polyDark := pal.add(mammcMatSpec{
		name:      "polymer_charcoal",
		color:     math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1},
		roughness: 0.72,
		metallic:  0.05,
	})
	steel := pal.add(mammcMatSpec{
		name:      "steel_hardware",
		color:     math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.28, W: 1},
		roughness: 0.36,
		metallic:  0.88,
	})
	foam := pal.add(mammcMatSpec{
		name:      "tactical_foam",
		color:     math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.105, W: 1},
		roughness: 0.94,
		metallic:  0.0,
	})
	gunmetal := pal.add(mammcMatSpec{
		name:      "gunmetal",
		color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
		roughness: 0.40,
		metallic:  0.78,
	})
	brass := pal.add(mammcMatSpec{
		name:      "brass_casing",
		color:     math3d.Vec4{X: 0.83, Y: 0.66, Z: 0.30, W: 1},
		roughness: 0.22,
		metallic:  0.92,
	})
	copper := pal.add(mammcMatSpec{
		name:      "copper_jacket",
		color:     math3d.Vec4{X: 0.72, Y: 0.40, Z: 0.24, W: 1},
		roughness: 0.26,
		metallic:  0.90,
	})
	orange := pal.add(mammcMatSpec{
		name:      "safety_orange",
		color:     math3d.Vec4{X: 0.86, Y: 0.36, Z: 0.08, W: 1},
		roughness: 0.50,
		metallic:  0.04,
	})

	hw := w * 0.5
	hd := d * 0.5
	footH := h * 0.06
	lidH := h * 0.28
	bodyY0 := footH
	bodyY1 := h - lidH
	bodyH := bodyY1 - bodyY0
	wallT := math.Min(w, d) * 0.075
	chamfer := math.Min(w, d) * 0.08

	// 4 rubberized corner bumper feet grounded at y = 0.
	const proud = 0.0005 // how far the dark parts stand out of the tub they are set into
	footW := w * 0.12
	footD := d * 0.16
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			polyDark.addBeveledBox(
				xSign*(hw-footW*0.55), 0, footH+bodyH*0.14-0.001,
				zSign*(hd-footD*0.55), footW*0.55+proud, footD*0.55+proud, chamfer*0.45, footH*0.25,
			)
		}
	}

	// Lower waterproof polymer tub (hollow).
	floorT := bodyH * 0.14
	floorTop := bodyY0 + floorT
	polyTan.addBeveledBox(0, bodyY0, floorTop, 0, hw, hd, chamfer, floorT*0.25)

	// 4 lower walls
	polyTan.addBox(0, bodyY0+bodyH*0.5, hd-wallT*0.5, hw-chamfer*0.5, bodyH*0.5, wallT*0.5)
	polyTan.addBox(0, bodyY0+bodyH*0.5, -hd+wallT*0.5, hw-chamfer*0.5, bodyH*0.5, wallT*0.5)
	polyTan.addBox(-hw+wallT*0.5, bodyY0+bodyH*0.5, 0, wallT*0.5, bodyH*0.5, hd-chamfer*0.5)
	polyTan.addBox(hw-wallT*0.5, bodyY0+bodyH*0.5, 0, wallT*0.5, bodyH*0.5, hd-chamfer*0.5)

	// Corner polymer pillars
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			polyTan.addBeveledBox(
				xSign*(hw-wallT*0.7), bodyY0, bodyY1,
				zSign*(hd-wallT*0.7), wallT*0.75, wallT*0.75, wallT*0.28, 0.003,
			)
		}
	}

	// External structural reinforcement ribs along front, back, and sides.
	ribDepth := wallT * 0.35
	ribW := w * 0.028
	nFrontRibs := 6
	for i := range nFrontRibs {
		rx := -hw*0.72 + float64(i)*(w*0.72)/float64(nFrontRibs-1)
		polyTan.addBox(rx, bodyY0+bodyH*0.50, hd+ribDepth*0.5, ribW*0.5, bodyH*0.44, ribDepth*0.5)
		polyTan.addBox(rx, bodyY0+bodyH*0.50, -hd-ribDepth*0.5, ribW*0.5, bodyH*0.44, ribDepth*0.5)
	}
	for _, rz := range []float64{-hd * 0.48, 0, hd * 0.48} {
		polyTan.addBox(-hw-ribDepth*0.5, bodyY0+bodyH*0.50, rz, ribDepth*0.5, bodyH*0.44, ribW*0.5)
		polyTan.addBox(hw+ribDepth*0.5, bodyY0+bodyH*0.50, rz, ribDepth*0.5, bodyH*0.44, ribW*0.5)
	}

	// Waterproof perimeter lip + safety-orange O-ring gasket.
	rimH := 0.008
	polyDark.addBox(0, bodyY1+proud-rimH*0.5, hd-wallT*0.25, hw-wallT*0.3, rimH*0.5, wallT*0.25+proud)
	polyDark.addBox(0, bodyY1+proud-rimH*0.5, -hd+wallT*0.25, hw-wallT*0.3, rimH*0.5, wallT*0.25+proud)
	polyDark.addBox(-hw+wallT*0.25, bodyY1+proud-rimH*0.5, 0, wallT*0.25+proud, rimH*0.5, hd-wallT*0.3)
	polyDark.addBox(hw-wallT*0.25, bodyY1+proud-rimH*0.5, 0, wallT*0.25+proud, rimH*0.5, hd-wallT*0.3)

	gasketR := 0.0035
	gy := bodyY1 + gasketR*0.35
	gW := hw - wallT*0.45
	gD := hd - wallT*0.45
	orange.addTube(math3d.Vec3{X: float32(-gW), Y: float32(gy), Z: float32(gD)}, math3d.Vec3{X: float32(gW), Y: float32(gy), Z: float32(gD)}, gasketR, gasketR, 6, true)
	orange.addTube(math3d.Vec3{X: float32(-gW), Y: float32(gy), Z: float32(-gD)}, math3d.Vec3{X: float32(gW), Y: float32(gy), Z: float32(-gD)}, gasketR, gasketR, 6, true)
	orange.addTube(math3d.Vec3{X: float32(-gW), Y: float32(gy), Z: float32(-gD)}, math3d.Vec3{X: float32(-gW), Y: float32(gy), Z: float32(gD)}, gasketR, gasketR, 6, true)
	orange.addTube(math3d.Vec3{X: float32(gW), Y: float32(gy), Z: float32(-gD)}, math3d.Vec3{X: float32(gW), Y: float32(gy), Z: float32(gD)}, gasketR, gasketR, 6, true)

	// Front pressure-equalization purge valve (center-left under handle).
	valveX := -w * 0.14
	valveY := bodyY0 + bodyH*0.42
	valveZ := hd + ribDepth
	steel.addTube(
		math3d.Vec3{X: float32(valveX), Y: float32(valveY), Z: float32(valveZ - 0.005)},
		math3d.Vec3{X: float32(valveX), Y: float32(valveY), Z: float32(valveZ + 0.012)},
		0.018, 0.016, 12, true,
	)
	orange.addTube(
		math3d.Vec3{X: float32(valveX), Y: float32(valveY), Z: float32(valveZ + 0.012)},
		math3d.Vec3{X: float32(valveX), Y: float32(valveY), Z: float32(valveZ + 0.016)},
		0.011, 0.010, 10, true,
	)

	// Heavy front carry handle.
	hSpan := w * 0.16
	hY := bodyY0 + bodyH*0.58
	hZ := hd + ribDepth + 0.028
	for _, sx := range []float64{-hSpan, hSpan} {
		polyDark.addBox(sx, hY, hd+ribDepth+0.012, 0.014, 0.018, 0.018)
	}
	polyDark.addTube(
		math3d.Vec3{X: float32(-hSpan), Y: float32(hY), Z: float32(hZ)},
		math3d.Vec3{X: float32(hSpan), Y: float32(hY), Z: float32(hZ)},
		0.014, 0.014, 10, true,
	)

	// Front double-throw snap latches & steel padlock hasps.
	latchXs := []float64{-w * 0.32, w * 0.32}
	for _, lx := range latchXs {
		lz := hd + ribDepth + 0.010
		polyDark.addBeveledBox(lx, bodyY1-bodyH*0.36, bodyY1+0.005, lz, 0.028, 0.012, 0.005, 0.003)
		steel.addBox(lx+0.042, bodyY1-0.012, hd+ribDepth+0.008, 0.008, 0.014, 0.010)
	}

	// Rear molded hinges with steel pins.
	hingeY := bodyY1
	hingeZ := -hd - ribDepth*0.6
	for _, hxPos := range []float64{-w * 0.30, 0, w * 0.30} {
		polyDark.addBox(hxPos, hingeY-0.012, hingeZ, 0.030, 0.014, 0.012)
		steel.addTube(
			math3d.Vec3{X: float32(hxPos - 0.034), Y: float32(hingeY), Z: float32(hingeZ)},
			math3d.Vec3{X: float32(hxPos + 0.034), Y: float32(hingeY), Z: float32(hingeZ)},
			0.006, 0.006, 8, true,
		)
	}

	// Die-cut charcoal foam interior holding rifle magazines & cartridges.
	innerW := w - 2*wallT
	innerD := d - 2*wallT
	innerH := bodyY1 - floorTop
	foamTop := floorTop + innerH*0.78

	// Base foam tray under everything.
	foamBaseTop := floorTop + innerH*0.26
	foam.addBox(0, 0.5*(floorTop+foamBaseTop), 0, innerW*0.49, 0.5*(foamBaseTop-floorTop), innerD*0.49)
	// Perimeter foam walls & center divider creating recessed cutouts.
	fRim := innerW * 0.055
	fWallH := foamTop - foamBaseTop
	fWallCY := 0.5 * (foamBaseTop + foamTop)
	foam.addBox(0, fWallCY, innerD*0.49-fRim*0.5, innerW*0.49, fWallH*0.5, fRim*0.5)
	foam.addBox(0, fWallCY, -innerD*0.49+fRim*0.5, innerW*0.49, fWallH*0.5, fRim*0.5)
	foam.addBox(-innerW*0.49+fRim*0.5, fWallCY, 0, fRim*0.5, fWallH*0.5, innerD*0.49-fRim)
	foam.addBox(innerW*0.49-fRim*0.5, fWallCY, 0, fRim*0.5, fWallH*0.5, innerD*0.49-fRim)
	divX := innerW * 0.06
	foam.addBox(divX, fWallCY, 0, fRim*0.45, fWallH*0.5, innerD*0.46)

	// Left bay: 3 tactical rifle magazines nestled in foam slots.
	magBayX0 := -innerW*0.49 + fRim*1.2
	magBayX1 := divX - fRim*0.6
	magSpan := magBayX1 - magBayX0
	nMags := 3
	for i := range nMags {
		frac := (float64(i) + 0.5) / float64(nMags)
		mx := magBayX0 + frac*magSpan
		magW := magSpan / float64(nMags) * 0.54
		magD := innerD * 0.56
		magH := innerH * 0.50
		my := foamBaseTop + magH*0.52 + rng.rangeF(-0.002, 0.002)
		// Main magazine body + baseplate + ribbing
		gunmetal.addBox(mx, my, 0, magW*0.5, magH*0.5, magD*0.44)
		polyDark.addBox(mx, my, -magD*0.46, magW*0.56, magH*0.54, magD*0.06)
		for _, rz := range []float64{-magD * 0.18, 0, magD * 0.18} {
			polyDark.addBox(mx, my+magH*0.48, rz, magW*0.52, 0.003, 0.008)
		}
		// Top visible brass round in feed lips
		brass.addLatheX(my+magH*0.46, magD*0.36, []mammcLathePt{
			{r: magW * 0.16, t: mx - magW*0.42},
			{r: magW * 0.16, t: mx + magW*0.20},
		}, 8, true, true)
		copper.addLatheX(my+magH*0.46, magD*0.36, []mammcLathePt{
			{r: magW * 0.14, t: mx + magW*0.20},
			{r: magW * 0.04, t: mx + magW*0.44},
		}, 8, false, true)
	}

	// Right bay: neat 2x6 matrix of standing rifle cartridges in foam tray.
	cartX0 := divX + fRim*0.7
	cartX1 := innerW*0.49 - fRim*1.2
	cartW := cartX1 - cartX0
	cols := 6
	rows := 2
	cRad := math.Min(cartW/(float64(cols)*2.8), innerD/(float64(rows)*6.0))
	cHeight := innerH * 0.62
	for r := range rows {
		cz := -innerD*0.20 + float64(r)*innerD*0.40
		for c := range cols {
			cx := cartX0 + (float64(c)+0.5)*cartW/float64(cols) + rng.rangeF(-0.001, 0.001)
			y0 := foamBaseTop
			yNeck := y0 + cHeight*0.66
			yTip := y0 + cHeight
			brass.addLatheY(cx, cz, []mammcLathePt{
				{r: cRad * 1.05, t: y0},
				{r: cRad * 0.96, t: y0 + cHeight*0.52},
				{r: cRad * 0.68, t: yNeck},
			}, 10, true, false)
			copper.addLatheY(cx, cz, []mammcLathePt{
				{r: cRad * 0.66, t: yNeck},
				{r: cRad * 0.56, t: yNeck + (yTip-yNeck)*0.45},
				{r: cRad * 0.12, t: yTip},
			}, 10, false, true)
		}
	}

	// ---- Hinged ribbed polymer lid ----
	lidSnap := pal.snapshotCounts()

	polyTan.addBeveledBox(0, bodyY1, h, 0, hw, hd, chamfer, lidH*0.18)
	// Longitudinal structural ribs across lid top.
	nTopRibs := 5
	for i := range nTopRibs {
		rz := -hd*0.66 + float64(i)*(d*0.66)/float64(nTopRibs-1)
		polyTan.addBox(0, h+0.005, rz, hw*0.78, 0.006, d*0.032)
	}
	// Corner stacking bumper pads on lid.
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			polyDark.addBeveledBox(
				xSign*(hw-footW*0.55), bodyY1+lidH*0.25, h+0.007,
				zSign*(hd-footD*0.55), footW*0.50, footD*0.50, chamfer*0.40, 0.004,
			)
		}
	}
	// Upper latch catch tabs on lid front.
	for _, lx := range latchXs {
		polyDark.addBox(lx, bodyY1+lidH*0.35, hd+ribDepth+0.006, 0.026, lidH*0.24, 0.009)
	}
	// Convoluted egg-crate charcoal foam liner on lid underside.
	foam.addBox(0, bodyY1+0.0075, 0, innerW*0.46, 0.0085, innerD*0.46) // half a millimetre proud of the lid it is glued into
	eggRows := 4
	eggCols := 7
	for r := range eggRows {
		ez := -innerD*0.36 + float64(r)*(innerD*0.72)/float64(eggRows-1)
		for c := range eggCols {
			ex := -innerW*0.39 + float64(c)*(innerW*0.78)/float64(eggCols-1)
			foam.addSphere(ex, bodyY1+0.002, ez, innerW*0.042, 0.011, innerD*0.075, 4, 6)
		}
	}

	pal.rotateFrom(lidSnap, hingeY, hingeZ, openAngle)
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi — Chamfered titanium & yellow hazard-striped orbital supply pod
// -----------------------------------------------------------------------------

func mammcBuildSciFi(pal *mammcPalette, w, d, h, openAngle float64, lit bool, rng *mammcRNG) {
	titanium := pal.add(mammcMatSpec{
		name:      "titanium_hull",
		color:     math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.51, W: 1},
		roughness: 0.38,
		metallic:  0.80,
	})
	darkAlloy := pal.add(mammcMatSpec{
		name:      "dark_alloy",
		color:     math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.17, W: 1},
		roughness: 0.48,
		metallic:  0.72,
	})
	hazardYellow := pal.add(mammcMatSpec{
		name:      "hazard_yellow",
		color:     math3d.Vec4{X: 0.88, Y: 0.66, Z: 0.12, W: 1},
		roughness: 0.42,
		metallic:  0.18,
	})
	chrome := pal.add(mammcMatSpec{
		name:      "chrome_piston",
		color:     math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.86, W: 1},
		roughness: 0.16,
		metallic:  0.96,
	})
	cushion := pal.add(mammcMatSpec{
		name:      "cushion_pad",
		color:     math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.21, W: 1},
		roughness: 0.85,
		metallic:  0.05,
	})
	cellGlass := pal.add(mammcMatSpec{
		name:        "cell_glass",
		color:       math3d.Vec4{X: 0.22, Y: 0.72, Z: 0.86, W: 0.36},
		roughness:   0.12,
		metallic:    0.10,
		alphaMode:   render3d.AlphaBlend,
		doubleSided: true,
	})

	var cyanEmissive, amberEmissive math3d.Vec3
	cyanColor := math3d.Vec4{X: 0.14, Y: 0.34, Z: 0.40, W: 1}
	amberColor := math3d.Vec4{X: 0.38, Y: 0.24, Z: 0.08, W: 1}
	if lit {
		cyanColor = math3d.Vec4{X: 0.28, Y: 0.92, Z: 1.0, W: 1}
		cyanEmissive = math3d.Vec3{X: 0.25, Y: 2.2, Z: 2.8}
		amberColor = math3d.Vec4{X: 1.0, Y: 0.65, Z: 0.12, W: 1}
		amberEmissive = math3d.Vec3{X: 2.4, Y: 1.3, Z: 0.15}
	}
	plasmaCyan := pal.add(mammcMatSpec{
		name:      "plasma_cyan",
		color:     cyanColor,
		roughness: 0.22,
		metallic:  0.05,
		emissive:  cyanEmissive,
	})
	statusAmber := pal.add(mammcMatSpec{
		name:      "status_amber",
		color:     amberColor,
		roughness: 0.25,
		metallic:  0.05,
		emissive:  amberEmissive,
	})

	hw := w * 0.5
	hd := d * 0.5
	footH := h * 0.09
	lidH := h * 0.27
	bodyY0 := footH
	bodyY1 := h - lidH
	bodyH := bodyY1 - bodyY0
	wallT := math.Min(w, d) * 0.08
	chamfer := math.Min(w, d) * 0.12

	// 4 armored landing pads grounded at y = 0.
	padW := w * 0.14
	padD := d * 0.20
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			px := xSign * (hw - padW*0.58)
			pz := zSign * (hd - padD*0.58)
			darkAlloy.addBeveledBox(px, 0, footH, pz, padW*0.55, padD*0.55, chamfer*0.3, footH*0.25)
			hazardYellow.addBox(px, footH*0.55, pz+zSign*padD*0.54, padW*0.36, footH*0.24, 0.004)
		}
	}

	// Armored hollow lower pod chassis.
	floorT := bodyH * 0.15
	floorTop := bodyY0 + floorT
	darkAlloy.addBeveledBox(0, bodyY0, floorTop, 0, hw*0.98, hd*0.98, chamfer, floorT*0.28)

	// Exterior titanium armor walls.
	titanium.addBox(0, bodyY0+bodyH*0.5, hd-wallT*0.5, hw-chamfer*0.65, bodyH*0.5, wallT*0.5)
	titanium.addBox(0, bodyY0+bodyH*0.5, -hd+wallT*0.5, hw-chamfer*0.65, bodyH*0.5, wallT*0.5)
	titanium.addBox(-hw+wallT*0.5, bodyY0+bodyH*0.5, 0, wallT*0.5, bodyH*0.5, hd-chamfer*0.65)
	titanium.addBox(hw-wallT*0.5, bodyY0+bodyH*0.5, 0, wallT*0.5, bodyH*0.5, hd-chamfer*0.65)

	// Chamfered corner armor bumpers with yellow hazard accent bands.
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			cx := xSign * (hw - wallT*0.65)
			cz := zSign * (hd - wallT*0.65)
			darkAlloy.addBeveledBox(cx, bodyY0, bodyY1, cz, wallT*0.92, wallT*0.92, wallT*0.42, 0.005)
			hazardYellow.addBeveledBox(cx, bodyY0+bodyH*0.18, bodyY0+bodyH*0.34, cz, wallT*0.97, wallT*0.97, wallT*0.42, 0.003)
		}
	}

	// Front hazard stripes flanking the central biometric lock console.
	for _, xSign := range []float64{-1, 1} {
		for i := range 3 {
			sx := xSign * (w*0.21 + float64(i)*w*0.055)
			hazardYellow.addBox(sx, bodyY0+bodyH*0.52, hd+0.004, w*0.018, bodyH*0.26, 0.004)
		}
	}

	// Central electronic mag-lock console + glowing cyan status bar + amber lock LEDs.
	darkAlloy.addBeveledBox(0, bodyY0+bodyH*0.22, bodyY1-bodyH*0.08, hd+0.010, w*0.14, 0.014, 0.012, 0.004)
	plasmaCyan.addBox(0, bodyY0+bodyH*0.62, hd+0.025, w*0.095, bodyH*0.075, 0.004)
	for _, xSign := range []float64{-1, 1} {
		statusAmber.addBox(xSign*w*0.11, bodyY0+bodyH*0.40, hd+0.025, w*0.014, bodyH*0.045, 0.004)
		// Mag-lock clamp bars
		chrome.addBox(xSign*w*0.16, bodyY1-bodyH*0.14, hd+0.012, 0.012, bodyH*0.14, 0.010)
	}

	// Side recessed carry handles (chrome grip bars inside dark alloy housings).
	for _, xSign := range []float64{-1, 1} {
		hx := xSign * (hw + 0.010)
		darkAlloy.addBeveledBox(hx, bodyY0+bodyH*0.34, bodyY0+bodyH*0.72, 0, 0.014, d*0.22, 0.006, 0.004)
		chrome.addTube(
			math3d.Vec3{X: float32(hx + xSign*0.014), Y: float32(bodyY0 + bodyH*0.53), Z: float32(-d * 0.16)},
			math3d.Vec3{X: float32(hx + xSign*0.014), Y: float32(bodyY0 + bodyH*0.53), Z: float32(d * 0.16)},
			0.010, 0.010, 10, true,
		)
	}

	// Rear armored hinge knuckles.
	hingeY := bodyY1
	hingeZ := -hd - 0.008
	for _, hxPos := range []float64{-w * 0.28, w * 0.28} {
		darkAlloy.addBox(hxPos, hingeY-0.012, hingeZ, 0.036, 0.016, 0.014)
		chrome.addTube(
			math3d.Vec3{X: float32(hxPos - 0.042), Y: float32(hingeY), Z: float32(hingeZ)},
			math3d.Vec3{X: float32(hxPos + 0.042), Y: float32(hingeY), Z: float32(hingeZ)},
			0.009, 0.009, 10, true,
		)
	}

	// Interior bay: 4 luminous plasma energy cells nestled in padded cradles.
	innerW := w - 2*wallT
	innerD := d - 2*wallT
	innerH := bodyY1 - floorTop

	// Interior deck plate with cooling grooves.
	darkAlloy.addBox(0, floorTop+0.006, 0, innerW*0.48, 0.006, innerD*0.48)

	nCells := 4
	cellSpanW := innerW * 0.86
	cellLen := innerD * 0.72
	cellR := math.Min(cellSpanW/(float64(nCells)*2.6), innerH*0.30)
	cellY := floorTop + cellR*1.22

	for i := range nCells {
		frac := (float64(i) + 0.5) / float64(nCells)
		cx := -cellSpanW*0.5 + frac*cellSpanW
		zOff := rng.rangeF(-0.004, 0.004)
		z0 := -cellLen*0.5 + zOff
		z1 := cellLen*0.5 + zOff

		// Front & rear padded shock-absorber cradles.
		for _, cz := range []float64{z0 + cellLen*0.18, z1 - cellLen*0.18} {
			cushion.addBox(cx, floorTop+cellR*0.45, cz, cellR*1.12, cellR*0.45, 0.018)
			cushion.addBox(cx-cellR*0.95, cellY-cellR*0.15, cz, cellR*0.18, cellR*0.55, 0.018)
			cushion.addBox(cx+cellR*0.95, cellY-cellR*0.15, cz, cellR*0.18, cellR*0.55, 0.018)
		}

		// Titanium end-caps (front & back along Z).
		capLen := cellLen * 0.18
		titanium.addTube(
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z0)},
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z0 + capLen)},
			cellR*0.96, cellR*1.04, 14, true,
		)
		titanium.addTube(
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z1 - capLen)},
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z1)},
			cellR*1.04, cellR*0.96, 14, true,
		)

		// Glowing cyan plasma core inside.
		plasmaCyan.addTube(
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z0 + capLen)},
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z1 - capLen)},
			cellR*0.52, cellR*0.52, 12, true,
		)

		// Translucent armored glass containment sleeve.
		cellGlass.addTube(
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z0 + capLen)},
			math3d.Vec3{X: float32(cx), Y: float32(cellY), Z: float32(z1 - capLen)},
			cellR*0.86, cellR*0.86, 14, false,
		)

		// Dual chrome external stabilizer rods along each plasma cell.
		for _, rSign := range []float64{-1, 1} {
			rx := cx + rSign*cellR*0.92
			chrome.addTube(
				math3d.Vec3{X: float32(rx), Y: float32(cellY + cellR*0.28), Z: float32(z0 + capLen*0.5)},
				math3d.Vec3{X: float32(rx), Y: float32(cellY + cellR*0.28), Z: float32(z1 - capLen*0.5)},
				cellR*0.09, cellR*0.09, 6, true,
			)
		}
	}

	// ---- Chamfered armored hinged lid ----
	lidSnap := pal.snapshotCounts()

	titanium.addBeveledBox(0, bodyY1, h, 0, hw, hd, chamfer, lidH*0.24)
	// Central armored spine ridge & diagnostic light strip.
	darkAlloy.addBeveledBox(0, h-0.004, h+lidH*0.18, 0, w*0.26, d*0.36, 0.018, 0.006)
	plasmaCyan.addBox(0, h+lidH*0.185, 0, w*0.14, 0.004, d*0.06)
	// Yellow hazard corner chevrons on lid.
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			hazardYellow.addBeveledBox(
				xSign*(hw-chamfer*1.15), bodyY1+lidH*0.52, h+0.005,
				zSign*(hd-chamfer*1.15), chamfer*0.65, chamfer*0.65, chamfer*0.25, 0.003,
			)
		}
	}
	// Interior shock-absorbing lid ribs.
	for _, rx := range []float64{-innerW * 0.25, 0, innerW * 0.25} {
		cushion.addBox(rx, bodyY1+0.010, 0, 0.016, 0.010, innerD*0.40)
	}

	pal.rotateFrom(lidSnap, hingeY, hingeZ, openAngle)

	// ---- Articulated hydraulic lid struts (left & right interior walls) ----
	strutInsetX := innerW*0.46 - 0.008
	for _, xSign := range []float64{-1, 1} {
		sx := xSign * strutInsetX
		basePt := math3d.Vec3{
			X: float32(sx),
			Y: float32(floorTop + innerH*0.24),
			Z: float32(-innerD * 0.14),
		}
		lidLocalPt := math3d.Vec3{
			X: float32(sx),
			Y: float32(bodyY1 + lidH*0.10),
			Z: float32(-innerD * 0.02),
		}
		lidWorldPt := mammcRotatePt(lidLocalPt, hingeY, hingeZ, openAngle)
		midPt := mammcAdd(basePt, mammcScale(mammcSub(lidWorldPt, basePt), 0.54))

		// Outer hydraulic cylinder (lower half) + chrome piston rod (upper half)
		darkAlloy.addTube(basePt, midPt, 0.010, 0.010, 8, true)
		chrome.addTube(midPt, lidWorldPt, 0.006, 0.006, 8, true)
		// Pivot knuckles at both ends
		darkAlloy.addSphere(float64(basePt.X), float64(basePt.Y), float64(basePt.Z), 0.013, 0.013, 0.013, 5, 8)
		darkAlloy.addSphere(float64(lidWorldPt.X), float64(lidWorldPt.Y), float64(lidWorldPt.Z), 0.012, 0.012, 0.012, 5, 8)
	}
}

// -----------------------------------------------------------------------------
// Build pipeline & GLB export
// -----------------------------------------------------------------------------

func mammcBuild(opts mammcOptions) (*scenemodel.Built, mammcReport, error) {
	defW, defD, defH := mammcDefaultDims(opts.Style)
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

	rng := mammcNewRNG(opts.Seed)
	pal := mammcNewPalette()
	openAngle := opts.Open * mammcMaxOpenRad

	switch opts.Style {
	case "wood":
		mammcBuildWood(pal, targetW, targetD, targetH, openAngle, rng)
	case "tactical":
		mammcBuildTactical(pal, targetW, targetD, targetH, openAngle, rng)
	case "scifi":
		mammcBuildSciFi(pal, targetW, targetD, targetH, openAngle, opts.Lit, rng)
	default:
		return nil, mammcReport{}, fmt.Errorf("gen mesh ammobox: unknown style %q", opts.Style)
	}

	// Ground strictly at y = 0 and center X around 0.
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

	cx := 0.5 * (rawMin[0] + rawMax[0])
	minY := rawMin[1]

	for _, sl := range pal.slots {
		b := sl.builder
		for i := range b.pos {
			p := b.pos[i]
			b.pos[i] = math3d.Vec3{
				X: float32(float64(p.X) - cx),
				Y: float32(float64(p.Y) - minY),
				Z: p.Z,
			}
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
			Indices:   authorwinding.WithArea(sl.builder.pos, sl.builder.idx),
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
		bMin[axis] = mammcCleanZero(bMin[axis])
		bMax[axis] = mammcCleanZero(bMax[axis])
	}

	nodeName := "ammocrate_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mammcReport{}, err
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

	rep := mammcReport{
		Style:       opts.Style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
		Open:        opts.Open,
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

func mammcWriteGLB(outPath string, opts mammcOptions) (mammcReport, error) {
	built, rep, err := mammcBuild(opts)
	if err != nil {
		return mammcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mammcReport{}, fmt.Errorf("gen mesh ammobox: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mammcReport{}, err
	}
	if err := mammcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mammcReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mammcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshammobox-*.tmp")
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

func mammcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mammcAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mammcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mammcScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mammcDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mammcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mammcLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mammcNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mammcLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
