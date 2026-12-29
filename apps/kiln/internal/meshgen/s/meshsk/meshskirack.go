package meshsk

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
	mskrkDefaultStyle = "lodge"
	mskrkDefaultFill  = 0.8
	mskrkDefaultSeed  = int64(1)

	mskrkMinDim  = 0.40
	mskrkMaxDim  = 12.0
	mskrkMinFill = 0.0
	mskrkMaxFill = 1.0
)

var MeshskirackCommand = &clikit.Command{
	Name:    "meshskirack",
	Summary: "Generate procedural alpine ski and snowboard rack GLBs (lodge chalet, resort steel corral, vintage backcountry)",
	Define:  mskrkDefine,
}

type mskrkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Fill   float64
	Seed   int64
}

type mskrkStats struct {
	SkiPairs   int
	Snowboards int
	Poles      int
	Snowshoes  int
	Slots      int
}

type mskrkReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Fill       float64    `json:"fill"`
	Seed       int64      `json:"seed"`
	Slots      int        `json:"slots"`
	SkiPairs   int        `json:"skiPairs"`
	Snowboards int        `json:"snowboards"`
	Poles      int        `json:"poles"`
	Snowshoes  int        `json:"snowshoes"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mskrkResult struct {
	clikit.Result
	mskrkReport
}

func mskrkDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "resort":
		return 3.00, 1.12, 1.88
	case "vintage":
		return 2.24, 0.98, 1.96
	default: // lodge
		return 2.64, 1.16, 2.26
	}
}

func mskrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		fill    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mskrkDefaultStyle, "ski rack `style`: lodge, resort, or vintage")
	fs.Float64Var(&width, "width", 0, "overall rack `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall rack `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall rack `height` in meters (0 uses style default)")
	fs.Float64Var(&fill, "fill", mskrkDefaultFill, "rack slot occupancy `fraction` of skis, snowboards, and poles (0.0..1.0)")
	fs.Int64Var(&seed, "seed", mskrkDefaultSeed, "deterministic PRNG `seed` for equipment layout, colors, and lean angles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skirack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skirack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "lodge", "resort", "vintage":
		default:
			return clikit.Usagef("-style must be lodge, resort, or vintage, got %q", style)
		}

		if err := mskrkValidateDim("width", width); err != nil {
			return err
		}
		if err := mskrkValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mskrkValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < mskrkMinFill || fill > mskrkMaxFill {
			return clikit.Usagef("-fill must be finite and in [%.1f, %.1f], got %v", mskrkMinFill, mskrkMaxFill, fill)
		}

		opts := mskrkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Fill:   fill,
			Seed:   seed,
		}

		rep, err := mskrkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshskirack"},
			mskrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, fill=%.2f, skis=%d, boards=%d, snowshoes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Fill,
				rep.SkiPairs, rep.Snowboards, rep.Snowshoes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mskrkValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mskrkMinDim || v > mskrkMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.2f, %.2f], got %.2f", name, mskrkMinDim, mskrkMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mskrkRNG struct {
	state uint64
}

func mskrkNewRNG(seed int64) *mskrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mskrkRNG{state: s}
}

func (r *mskrkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mskrkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mskrkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mskrkRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Material definitions
// -----------------------------------------------------------------------------

type mskrkMatSpec struct {
	name        string
	color       math3d.Vec4
	roughness   float64
	metallic    float64
	doubleSided bool
}

type mskrkSlot struct {
	spec    mskrkMatSpec
	builder *mskrkMeshBuilder
}

type mskrkPalette struct {
	pine      *mskrkMeshBuilder
	darkWood  *mskrkMeshBuilder
	cedar     *mskrkMeshBuilder
	redSteel  *mskrkMeshBuilder
	gunmetal  *mskrkMeshBuilder
	chrome    *mskrkMeshBuilder
	snow      *mskrkMeshBuilder
	signCream *mskrkMeshBuilder
	skiRed    *mskrkMeshBuilder
	skiBlue   *mskrkMeshBuilder
	skiLime   *mskrkMeshBuilder
	skiGold   *mskrkMeshBuilder
	skiTeal   *mskrkMeshBuilder
	binding   *mskrkMeshBuilder
	hickory   *mskrkMeshBuilder
	leather   *mskrkMeshBuilder
	bamboo    *mskrkMeshBuilder
	slots     []mskrkSlot
}

func mskrkNewPalette() *mskrkPalette {
	p := &mskrkPalette{
		pine:      &mskrkMeshBuilder{},
		darkWood:  &mskrkMeshBuilder{},
		cedar:     &mskrkMeshBuilder{},
		redSteel:  &mskrkMeshBuilder{},
		gunmetal:  &mskrkMeshBuilder{},
		chrome:    &mskrkMeshBuilder{},
		snow:      &mskrkMeshBuilder{},
		signCream: &mskrkMeshBuilder{},
		skiRed:    &mskrkMeshBuilder{},
		skiBlue:   &mskrkMeshBuilder{},
		skiLime:   &mskrkMeshBuilder{},
		skiGold:   &mskrkMeshBuilder{},
		skiTeal:   &mskrkMeshBuilder{},
		binding:   &mskrkMeshBuilder{},
		hickory:   &mskrkMeshBuilder{},
		leather:   &mskrkMeshBuilder{},
		bamboo:    &mskrkMeshBuilder{},
	}

	p.slots = []mskrkSlot{
		{
			spec: mskrkMatSpec{
				name:      "peeled_pine",
				color:     math3d.Vec4{X: 0.64, Y: 0.45, Z: 0.25, W: 1},
				roughness: 0.76,
				metallic:  0.02,
			},
			builder: p.pine,
		},
		{
			spec: mskrkMatSpec{
				name:      "dark_timber",
				color:     math3d.Vec4{X: 0.27, Y: 0.17, Z: 0.10, W: 1},
				roughness: 0.80,
				metallic:  0.02,
			},
			builder: p.darkWood,
		},
		{
			spec: mskrkMatSpec{
				name:      "weathered_cedar",
				color:     math3d.Vec4{X: 0.46, Y: 0.41, Z: 0.35, W: 1},
				roughness: 0.88,
				metallic:  0.02,
			},
			builder: p.cedar,
		},
		{
			spec: mskrkMatSpec{
				name:      "powder_red_steel",
				color:     math3d.Vec4{X: 0.76, Y: 0.13, Z: 0.12, W: 1},
				roughness: 0.36,
				metallic:  0.48,
			},
			builder: p.redSteel,
		},
		{
			spec: mskrkMatSpec{
				name:      "gunmetal_steel",
				color:     math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.24, W: 1},
				roughness: 0.42,
				metallic:  0.84,
			},
			builder: p.gunmetal,
		},
		{
			spec: mskrkMatSpec{
				name:      "chrome_steel",
				color:     math3d.Vec4{X: 0.83, Y: 0.86, Z: 0.89, W: 1},
				roughness: 0.18,
				metallic:  0.94,
			},
			builder: p.chrome,
		},
		{
			spec: mskrkMatSpec{
				name:      "snow_drift",
				color:     math3d.Vec4{X: 0.93, Y: 0.95, Z: 0.98, W: 1},
				roughness: 0.84,
				metallic:  0.0,
			},
			builder: p.snow,
		},
		{
			spec: mskrkMatSpec{
				name:      "sign_cream",
				color:     math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.82, W: 1},
				roughness: 0.56,
				metallic:  0.02,
			},
			builder: p.signCream,
		},
		{
			spec: mskrkMatSpec{
				name:      "ski_crimson",
				color:     math3d.Vec4{X: 0.84, Y: 0.15, Z: 0.14, W: 1},
				roughness: 0.22,
				metallic:  0.12,
			},
			builder: p.skiRed,
		},
		{
			spec: mskrkMatSpec{
				name:      "ski_cobalt",
				color:     math3d.Vec4{X: 0.12, Y: 0.38, Z: 0.80, W: 1},
				roughness: 0.22,
				metallic:  0.12,
			},
			builder: p.skiBlue,
		},
		{
			spec: mskrkMatSpec{
				name:      "ski_lime",
				color:     math3d.Vec4{X: 0.56, Y: 0.82, Z: 0.14, W: 1},
				roughness: 0.24,
				metallic:  0.08,
			},
			builder: p.skiLime,
		},
		{
			spec: mskrkMatSpec{
				name:      "ski_gold",
				color:     math3d.Vec4{X: 0.93, Y: 0.58, Z: 0.10, W: 1},
				roughness: 0.24,
				metallic:  0.10,
			},
			builder: p.skiGold,
		},
		{
			spec: mskrkMatSpec{
				name:      "ski_teal",
				color:     math3d.Vec4{X: 0.10, Y: 0.62, Z: 0.66, W: 1},
				roughness: 0.24,
				metallic:  0.10,
			},
			builder: p.skiTeal,
		},
		{
			spec: mskrkMatSpec{
				name:      "binding_black",
				color:     math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1},
				roughness: 0.62,
				metallic:  0.12,
			},
			builder: p.binding,
		},
		{
			spec: mskrkMatSpec{
				name:      "hickory_wood",
				color:     math3d.Vec4{X: 0.58, Y: 0.35, Z: 0.16, W: 1},
				roughness: 0.38,
				metallic:  0.03,
			},
			builder: p.hickory,
		},
		{
			spec: mskrkMatSpec{
				name:      "vintage_leather",
				color:     math3d.Vec4{X: 0.36, Y: 0.20, Z: 0.10, W: 1},
				roughness: 0.68,
				metallic:  0.02,
			},
			builder: p.leather,
		},
		{
			spec: mskrkMatSpec{
				name:      "bamboo_cane",
				color:     math3d.Vec4{X: 0.78, Y: 0.66, Z: 0.39, W: 1},
				roughness: 0.52,
				metallic:  0.02,
			},
			builder: p.bamboo,
		},
	}

	return p
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mskrkMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mskrkMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mskrkMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mskrkNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mskrkMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mskrkMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mskrkSub(p1, p0)
	e2 := mskrkSub(p2, p0)
	n := mskrkNormalize(mskrkCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mskrkMeshBuilder) addFlatTri(p0, p1, p2 math3d.Vec3) {
	e1 := mskrkSub(p1, p0)
	e2 := mskrkSub(p2, p0)
	n := mskrkNormalize(mskrkCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (b *mskrkMeshBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	b.addOrientedBox(
		mskrkV(cx, cy, cz),
		math3d.Vec3{X: 1},
		math3d.Vec3{Y: 1},
		math3d.Vec3{Z: 1},
		sx, sy, sz,
	)
}

// addOrientedBox appends a box with arbitrary orthonormal axes (rx, ry, rz).
func (b *mskrkMeshBuilder) addOrientedBox(center, rx, ry, rz math3d.Vec3, sx, sy, sz float64) {
	rx = mskrkNormalize(rx)
	ry = mskrkNormalize(ry)
	rz = mskrkNormalize(rz)
	hx := mskrkScale(rx, float32(0.5*sx))
	hy := mskrkScale(ry, float32(0.5*sy))
	hz := mskrkScale(rz, float32(0.5*sz))

	pt := func(ax, ay, az float32) math3d.Vec3 {
		return mskrkAdd(center, mskrkAdd(mskrkScale(hx, ax), mskrkAdd(mskrkScale(hy, ay), mskrkScale(hz, az))))
	}

	// +Z face
	b.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))
	// -Z face
	b.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1))
	// +X face
	b.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))
	// -X face
	b.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1))
	// +Y face
	b.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))
	// -Y face
	b.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1))
}

// addCylinder appends a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (b *mskrkMeshBuilder) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mskrkSub(p1, p0)
	length := mskrkLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mskrkScale(axis, float32(1.0/length))
	u, v := mskrkOrthoBasis(dir)

	slope := float32((r0 - r1) / length)
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mskrkAdd(mskrkScale(u, ca), mskrkScale(v, sa))
		n := mskrkNormalize(mskrkAdd(radDir, mskrkScale(dir, slope)))
		q0 := mskrkAdd(p0, mskrkScale(radDir, float32(r0)))
		q1 := mskrkAdd(p1, mskrkScale(radDir, float32(r1)))
		ring0[i] = b.addVertex(q0, n, float32(t), 0)
		ring1[i] = b.addVertex(q1, n, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mskrkScale(dir, -1)
		c0 := b.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mskrkAdd(mskrkScale(u, ca), mskrkScale(v, sa))
			q := mskrkAdd(p0, mskrkScale(radDir, float32(r0)))
			capRing[i] = b.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.addTri(c0, capRing[next], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		c1 := b.addVertex(p1, dir, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mskrkAdd(mskrkScale(u, ca), mskrkScale(v, sa))
			q := mskrkAdd(p1, mskrkScale(radDir, float32(r1)))
			capRing[i] = b.addVertex(q, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.addTri(c1, capRing[i], capRing[next])
		}
	}
}

// addSphere appends an ellipsoid centered at c with radii (rx, ry, rz).
func (b *mskrkMeshBuilder) addEllipsoid(c math3d.Vec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 3 {
		return
	}
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		ring := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st := math.Sin(theta)
			ct := math.Cos(theta)
			dx := sp * ct
			dy := cp
			dz := sp * st
			p := math3d.Vec3{
				X: c.X + float32(rx*dx),
				Y: c.Y + float32(ry*dy),
				Z: c.Z + float32(rz*dz),
			}
			n := mskrkNormalize(math3d.Vec3{
				X: float32(dx / math.Max(rx, 1e-5)),
				Y: float32(dy / math.Max(ry, 1e-5)),
				Z: float32(dz / math.Max(rz, 1e-5)),
			})
			ring[j] = b.addVertex(p, n, float32(u), float32(v))
		}
		rings[i] = ring
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := rings[i][j]
			bIdx := rings[i+1][j]
			cIdx := rings[i+1][j+1]
			d := rings[i][j+1]
			b.addTri(a, cIdx, bIdx)
			b.addTri(a, d, cIdx)
		}
	}
}

// addTubePath sweeps a circular tube of radius r along a 3D polyline.
func (b *mskrkMeshBuilder) addTubePath(pts []math3d.Vec3, r float64, segs int, closed bool) {
	nPts := len(pts)
	if nPts < 2 || segs < 3 || r <= 1e-6 {
		return
	}
	tangents := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		var prev, next math3d.Vec3
		if closed {
			prev = pts[(i-1+nPts)%nPts]
			next = pts[(i+1)%nPts]
		} else {
			if i == 0 {
				prev = pts[0]
				next = pts[1]
			} else if i == nPts-1 {
				prev = pts[nPts-2]
				next = pts[nPts-1]
			} else {
				prev = pts[i-1]
				next = pts[i+1]
			}
		}
		tangents[i] = mskrkNormalize(mskrkSub(next, prev))
	}

	u, v := mskrkOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		t := tangents[i]
		// Parallel-transport frame to avoid twisting.
		if i > 0 {
			u = mskrkSub(u, mskrkScale(t, mskrkDot(u, t)))
			if mskrkLen(u) < 1e-4 {
				u, v = mskrkOrthoBasis(t)
			} else {
				u = mskrkNormalize(u)
				v = mskrkNormalize(mskrkCross(t, u))
			}
		}
		ring := make([]uint32, segs+1)
		vf := float32(i) / float32(nPts-1)
		for j := 0; j <= segs; j++ {
			uf := float64(j) / float64(segs)
			ang := uf * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			n := mskrkNormalize(mskrkAdd(mskrkScale(u, ca), mskrkScale(v, sa)))
			p := mskrkAdd(pts[i], mskrkScale(n, float32(r)))
			ring[j] = b.addVertex(p, n, float32(uf), vf)
		}
		rings[i] = ring
	}

	limit := nPts - 1
	if closed {
		limit = nPts
	}
	for i := 0; i < limit; i++ {
		rA := rings[i]
		rB := rings[(i+1)%nPts]
		for j := 0; j < segs; j++ {
			b.addTri(rA[j], rA[j+1], rB[j+1])
			b.addTri(rA[j], rB[j+1], rB[j])
		}
	}

	if !closed {
		// End caps
		addCap := func(pt, dir math3d.Vec3, uVec, vVec math3d.Vec3, flip bool) {
			nCap := dir
			if flip {
				nCap = mskrkScale(dir, -1)
			}
			cID := b.addVertex(pt, nCap, 0.5, 0.5)
			cRing := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2 * math.Pi
				ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
				rad := mskrkAdd(mskrkScale(uVec, ca), mskrkScale(vVec, sa))
				p := mskrkAdd(pt, mskrkScale(rad, float32(r)))
				cRing[j] = b.addVertex(p, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				next := (j + 1) % segs
				if flip {
					b.addTri(cID, cRing[next], cRing[j])
				} else {
					b.addTri(cID, cRing[j], cRing[next])
				}
			}
		}
		u0, v0 := mskrkOrthoBasis(tangents[0])
		addCap(pts[0], tangents[0], u0, v0, true)
		u1, v1 := mskrkOrthoBasis(tangents[nPts-1])
		addCap(pts[nPts-1], tangents[nPts-1], u1, v1, false)
	}
}

// addSnowDrift adds an organic rounded snow accumulation along a horizontal beam from p0 to p1.
func (b *mskrkMeshBuilder) addSnowDrift(p0, p1 math3d.Vec3, width, height float64, rng *mskrkRNG) {
	span := mskrkSub(p1, p0)
	length := mskrkLen(span)
	if length < 0.05 {
		return
	}
	steps := int(math.Max(5, math.Round(length/0.22)))
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		edgeTaper := math.Sin(t * math.Pi)
		if edgeTaper < 0.28 {
			edgeTaper = 0.28
		}
		c := mskrkAdd(p0, mskrkScale(span, float32(t)))
		c.Y += float32(height * 0.35 * edgeTaper)
		rx := (length/float64(steps))*0.82 + rng.rangeF(-0.01, 0.02)
		ry := height * (0.65 + 0.35*edgeTaper) * rng.rangeF(0.85, 1.15)
		rz := width * (0.52 + 0.14*edgeTaper) * rng.rangeF(0.90, 1.10)
		b.addEllipsoid(c, rx, ry, rz, 6, 10)
	}
}

// -----------------------------------------------------------------------------
// Equipment builders: Skis, Poles, Snowboards, Snowshoes
// -----------------------------------------------------------------------------

// mskrkFrame represents a local 3D coordinate frame for placing leaning equipment.
// origin is the ground/tail contact point, up points along the ski/board length,
// fwd points outward from the topsheet, right points across the ski/board width.
type mskrkFrame struct {
	origin math3d.Vec3
	right  math3d.Vec3
	up     math3d.Vec3
	fwd    math3d.Vec3
}

func mskrkMakeLeaningFrame(base math3d.Vec3, leanZ, yawY, rollZ float64) mskrkFrame {
	// Start with canonical upright frame: right=(1,0,0), up=(0,1,0), fwd=(0,0,1).
	// Pitch around X by leanZ (positive tilts top toward -Z, negative toward +Z).
	cp, sp := math.Cos(leanZ), math.Sin(leanZ)
	up1 := mskrkV(0, cp, -sp)
	fwd1 := mskrkV(0, sp, cp)
	right1 := mskrkV(1, 0, 0)

	// Roll slightly around fwd axis for natural hand-placed variation.
	cr, sr := math.Cos(rollZ), math.Sin(rollZ)
	right2 := mskrkAdd(mskrkScale(right1, float32(cr)), mskrkScale(up1, float32(sr)))
	up2 := mskrkAdd(mskrkScale(right1, float32(-sr)), mskrkScale(up1, float32(cr)))
	fwd2 := fwd1

	// Yaw around world Y.
	cy, sy := math.Cos(yawY), math.Sin(yawY)
	rotY := func(v math3d.Vec3) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(float64(v.X)*cy + float64(v.Z)*sy),
			Y: v.Y,
			Z: float32(-float64(v.X)*sy + float64(v.Z)*cy),
		}
	}

	return mskrkFrame{
		origin: base,
		right:  mskrkNormalize(rotY(right2)),
		up:     mskrkNormalize(rotY(up2)),
		fwd:    mskrkNormalize(rotY(fwd2)),
	}
}

func (f mskrkFrame) pt(x, y, z float64) math3d.Vec3 {
	return mskrkAdd(f.origin,
		mskrkAdd(mskrkScale(f.right, float32(x)),
			mskrkAdd(mskrkScale(f.up, float32(y)), mskrkScale(f.fwd, float32(z)))))
}

// mskrkAddDownhillSki builds a single curved-tip alpine ski with step-in binding or vintage cable binding.
func mskrkAddDownhillSki(pal *mskrkPalette, f mskrkFrame, length, waistW float64, topMat *mskrkMeshBuilder, vintage bool) {
	const segs = 16
	thick := 0.015
	if vintage {
		thick = 0.018
	}

	type crossSec struct {
		y, z, halfW, th float64
	}
	secs := make([]crossSec, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		y := t * length

		// Sidecut width profile: wider shovel & tail, narrower waist.
		var w float64
		if t < 0.12 {
			u := t / 0.12
			w = waistW * (0.95 + 0.25*math.Sin(u*math.Pi*0.5))
		} else if t < 0.80 {
			u := (t - 0.12) / 0.68
			w = waistW * (1.20 - 0.22*math.Sin(u*math.Pi))
		} else {
			u := (t - 0.80) / 0.20
			w = waistW * 1.26 * math.Cos(u*math.Pi*0.48)
			if w < 0.008 {
				w = 0.008
			}
		}

		// Subtle camber in middle + dramatic upward shovel curve at tip.
		z := 0.010 * math.Sin(t*math.Pi)
		if t > 0.78 {
			u := (t - 0.78) / 0.22
			curve := 0.095
			if vintage {
				curve = 0.135
			}
			z += curve * u * u
		}
		th := thick * (0.65 + 0.35*math.Sin(t*math.Pi))
		secs[i] = crossSec{y: y, z: z, halfW: 0.5 * w, th: th}
	}

	baseMat := pal.binding
	edgeMat := pal.chrome
	if vintage {
		baseMat = pal.darkWood
		edgeMat = pal.hickory
	}

	for i := 0; i < segs; i++ {
		s0, s1 := secs[i], secs[i+1]
		tl0 := f.pt(-s0.halfW, s0.y, s0.z+s0.th)
		tr0 := f.pt(s0.halfW, s0.y, s0.z+s0.th)
		bl0 := f.pt(-s0.halfW, s0.y, s0.z)
		br0 := f.pt(s0.halfW, s0.y, s0.z)

		tl1 := f.pt(-s1.halfW, s1.y, s1.z+s1.th)
		tr1 := f.pt(s1.halfW, s1.y, s1.z+s1.th)
		bl1 := f.pt(-s1.halfW, s1.y, s1.z)
		br1 := f.pt(s1.halfW, s1.y, s1.z)

		// Topsheet (+fwd)
		topMat.addFlatQuad(tl0, tr0, tr1, tl1)
		// Running base (-fwd)
		baseMat.addFlatQuad(br0, bl0, bl1, br1)
		// Steel / wood edges (-right and +right)
		edgeMat.addFlatQuad(bl0, tl0, tl1, bl1)
		edgeMat.addFlatQuad(tr0, br0, br1, tr1)
	}
	// Tail & tip caps
	sStart := secs[0]
	edgeMat.addFlatQuad(
		f.pt(-sStart.halfW, sStart.y, sStart.z),
		f.pt(sStart.halfW, sStart.y, sStart.z),
		f.pt(sStart.halfW, sStart.y, sStart.z+sStart.th),
		f.pt(-sStart.halfW, sStart.y, sStart.z+sStart.th),
	)
	sEnd := secs[segs]
	topMat.addFlatQuad(
		f.pt(-sEnd.halfW, sEnd.y, sEnd.z+sEnd.th),
		f.pt(sEnd.halfW, sEnd.y, sEnd.z+sEnd.th),
		f.pt(sEnd.halfW, sEnd.y, sEnd.z),
		f.pt(-sEnd.halfW, sEnd.y, sEnd.z),
	)

	// Bindings mounted at ~44% of ski length.
	bindY := length * 0.44
	bindZ := 0.010 + thick
	if vintage {
		// Vintage steel toe-iron, leather toe strap, and heel cable loop.
		pal.gunmetal.addOrientedBox(f.pt(0, bindY+0.07, bindZ+0.014), f.right, f.up, f.fwd, waistW*0.86, 0.06, 0.026)
		pal.leather.addOrientedBox(f.pt(0, bindY+0.08, bindZ+0.036), f.right, f.up, f.fwd, waistW*0.92, 0.035, 0.016)
		pal.leather.addOrientedBox(f.pt(0, bindY-0.02, bindZ+0.008), f.right, f.up, f.fwd, waistW*0.72, 0.16, 0.010)
		// Heel spring cable loop
		cablePts := []math3d.Vec3{
			f.pt(-waistW*0.42, bindY+0.06, bindZ+0.018),
			f.pt(-waistW*0.48, bindY-0.06, bindZ+0.024),
			f.pt(-waistW*0.30, bindY-0.16, bindZ+0.026),
			f.pt(0, bindY-0.18, bindZ+0.026),
			f.pt(waistW*0.30, bindY-0.16, bindZ+0.026),
			f.pt(waistW*0.48, bindY-0.06, bindZ+0.024),
			f.pt(waistW*0.42, bindY+0.06, bindZ+0.018),
		}
		pal.chrome.addTubePath(cablePts, 0.0045, 6, false)
	} else {
		// Modern alpine step-in binding: base rail, toe piece, heel tower, ski brake prongs.
		pal.binding.addOrientedBox(f.pt(0, bindY, bindZ+0.008), f.right, f.up, f.fwd, waistW*0.78, 0.34, 0.016)
		// Toe piece
		pal.binding.addOrientedBox(f.pt(0, bindY+0.13, bindZ+0.028), f.right, f.up, f.fwd, waistW*0.84, 0.09, 0.042)
		pal.chrome.addOrientedBox(f.pt(0, bindY+0.14, bindZ+0.052), f.right, f.up, f.fwd, waistW*0.52, 0.04, 0.012)
		// Heel piece
		pal.binding.addOrientedBox(f.pt(0, bindY-0.12, bindZ+0.036), f.right, f.up, f.fwd, waistW*0.82, 0.11, 0.056)
		pal.chrome.addOrientedBox(f.pt(0, bindY-0.15, bindZ+0.062), f.right, f.up, f.fwd, waistW*0.48, 0.05, 0.016)
		// Twin brake prongs
		pal.gunmetal.addCylinder(f.pt(-waistW*0.44, bindY-0.06, bindZ+0.02), f.pt(-waistW*0.58, bindY-0.13, bindZ-0.02), 0.0035, 0.0035, 5, true, true)
		pal.gunmetal.addCylinder(f.pt(waistW*0.44, bindY-0.06, bindZ+0.02), f.pt(waistW*0.58, bindY-0.13, bindZ-0.02), 0.0035, 0.0035, 5, true, true)
	}
}

// mskrkAddSkiPole builds a ski pole with shaft, grip, wrist strap, and snow basket.
func mskrkAddSkiPole(pal *mskrkPalette, base, top math3d.Vec3, vintage bool) {
	dir := mskrkNormalize(mskrkSub(top, base))
	length := mskrkLen(mskrkSub(top, base))
	if length < 0.3 {
		return
	}
	shaftMat := pal.chrome
	gripMat := pal.binding
	basketMat := pal.binding
	rShaft := 0.0085
	basketR := 0.038
	if vintage {
		shaftMat = pal.bamboo
		gripMat = pal.leather
		basketMat = pal.bamboo
		rShaft = 0.011
		basketR = 0.055
	}

	// Steel tip spike at bottom
	tipEnd := mskrkAdd(base, mskrkScale(dir, 0.05))
	pal.gunmetal.addCylinder(base, tipEnd, 0.0025, rShaft*0.85, 6, true, false)

	// Main shaft
	gripStart := mskrkAdd(top, mskrkScale(dir, -0.15))
	shaftMat.addCylinder(tipEnd, gripStart, rShaft*0.82, rShaft, 8, false, false)

	// Bamboo nodes for vintage poles
	if vintage {
		for k := 1; k <= 4; k++ {
			nodeP := mskrkAdd(base, mskrkScale(dir, float32(length*float64(k)/5.0)))
			pal.darkWood.addCylinder(
				mskrkAdd(nodeP, mskrkScale(dir, -0.006)),
				mskrkAdd(nodeP, mskrkScale(dir, 0.006)),
				rShaft*1.16, rShaft*1.16, 8, true, true,
			)
		}
	}

	// Ergonomic grip & pommel cap
	gripMat.addCylinder(gripStart, top, rShaft*1.35, rShaft*1.65, 8, true, true)
	// Wrist strap loop
	u, _ := mskrkOrthoBasis(dir)
	strapPts := []math3d.Vec3{
		mskrkAdd(top, mskrkScale(dir, -0.02)),
		mskrkAdd(mskrkAdd(top, mskrkScale(dir, -0.05)), mskrkScale(u, 0.055)),
		mskrkAdd(mskrkAdd(top, mskrkScale(dir, -0.14)), mskrkScale(u, 0.045)),
		mskrkAdd(top, mskrkScale(dir, -0.12)),
	}
	gripMat.addTubePath(strapPts, 0.004, 5, false)

	// Snow basket ring + spokes near bottom
	basketC := mskrkAdd(base, mskrkScale(dir, 0.085))
	bu, bv := mskrkOrthoBasis(dir)
	const bSegs = 12
	ringPts := make([]math3d.Vec3, bSegs)
	for i := 0; i < bSegs; i++ {
		ang := float64(i) / float64(bSegs) * 2 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		ringPts[i] = mskrkAdd(basketC, mskrkAdd(mskrkScale(bu, float32(basketR)*ca), mskrkScale(bv, float32(basketR)*sa)))
	}
	basketMat.addTubePath(ringPts, 0.0045, 5, true)
	// Cross spokes
	spokeMat := basketMat
	if vintage {
		spokeMat = pal.leather
	}
	spokeMat.addCylinder(ringPts[0], ringPts[bSegs/2], 0.0035, 0.0035, 4, false, false)
	spokeMat.addCylinder(ringPts[bSegs/4], ringPts[3*bSegs/4], 0.0035, 0.0035, 4, false, false)
}

// mskrkAddSnowboard builds a twin-tip snowboard with upturned nose/tail and strapped highback bindings.
func mskrkAddSnowboard(pal *mskrkPalette, f mskrkFrame, length, waistW float64, topMat, stripeMat *mskrkMeshBuilder) {
	const segs = 18
	thick := 0.016

	type sbSec struct {
		y, z, halfW float64
	}
	secs := make([]sbSec, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		y := t * length

		// Symmetrical twin-tip shape: rounded ends, slight hourglass waist.
		var w float64
		if t < 0.14 {
			u := t / 0.14
			w = waistW * 1.14 * math.Sin(u*math.Pi*0.5)
		} else if t > 0.86 {
			u := (1.0 - t) / 0.14
			w = waistW * 1.14 * math.Sin(u*math.Pi*0.5)
		} else {
			u := (t - 0.14) / 0.72
			w = waistW * (1.14 - 0.14*math.Sin(u*math.Pi))
		}
		if w < 0.025 {
			w = 0.025
		}

		// Upturned nose & tail kickers
		z := 0.0
		if t < 0.16 {
			u := (0.16 - t) / 0.16
			z = 0.055 * u * u
		} else if t > 0.84 {
			u := (t - 0.84) / 0.16
			z = 0.055 * u * u
		}
		secs[i] = sbSec{y: y, z: z, halfW: 0.5 * w}
	}

	for i := 0; i < segs; i++ {
		s0, s1 := secs[i], secs[i+1]
		tl0 := f.pt(-s0.halfW, s0.y, s0.z+thick)
		tr0 := f.pt(s0.halfW, s0.y, s0.z+thick)
		bl0 := f.pt(-s0.halfW, s0.y, s0.z)
		br0 := f.pt(s0.halfW, s0.y, s0.z)

		tl1 := f.pt(-s1.halfW, s1.y, s1.z+thick)
		tr1 := f.pt(s1.halfW, s1.y, s1.z+thick)
		bl1 := f.pt(-s1.halfW, s1.y, s1.z)
		br1 := f.pt(s1.halfW, s1.y, s1.z)

		topMat.addFlatQuad(tl0, tr0, tr1, tl1)
		pal.binding.addFlatQuad(br0, bl0, bl1, br1)
		pal.chrome.addFlatQuad(bl0, tl0, tl1, bl1)
		pal.chrome.addFlatQuad(tr0, br0, br1, tr1)
	}

	// Graphic accent stripe across center of topsheet
	stripeMat.addOrientedBox(f.pt(0, length*0.50, thick+0.002), f.right, f.up, f.fwd, waistW*0.92, length*0.24, 0.003)

	// Dual canted strapped bindings at 32% and 68% length
	for _, bSpec := range []struct {
		frac  float64
		angle float64
	}{
		{0.32, -0.22},
		{0.68, 0.22},
	} {
		by := length * bSpec.frac
		ca, sa := float32(math.Cos(bSpec.angle)), float32(math.Sin(bSpec.angle))
		br := mskrkNormalize(mskrkAdd(mskrkScale(f.right, ca), mskrkScale(f.up, sa)))
		bu := mskrkNormalize(mskrkAdd(mskrkScale(f.right, -sa), mskrkScale(f.up, ca)))
		bf := f.fwd

		bc := f.pt(0, by, thick+0.012)
		// Baseplate
		pal.binding.addOrientedBox(bc, br, bu, bf, waistW*0.86, 0.13, 0.022)
		// Highback spoiler tilted slightly outward
		hbPos := mskrkAdd(bc, mskrkAdd(mskrkScale(br, -float32(waistW*0.36)), mskrkScale(bf, 0.068)))
		pal.binding.addOrientedBox(hbPos, br, bu, bf, 0.018, 0.115, 0.135)
		// Ankle strap & toe strap arching over boot zone
		anklePos := mskrkAdd(bc, mskrkAdd(mskrkScale(br, 0.01), mskrkScale(bf, 0.056)))
		pal.binding.addOrientedBox(anklePos, br, bu, bf, 0.075, 0.125, 0.016)
		toePos := mskrkAdd(bc, mskrkAdd(mskrkScale(br, float32(waistW*0.24)), mskrkScale(bf, 0.036)))
		pal.binding.addOrientedBox(toePos, br, bu, bf, 0.052, 0.115, 0.014)
		// Ratchet buckle accent
		pal.chrome.addOrientedBox(mskrkAdd(anklePos, mskrkScale(bu, 0.055)), br, bu, bf, 0.024, 0.020, 0.022)
	}
}

// mskrkAddSnowshoe builds a classic teardrop steam-bent hickory wooden snowshoe with rawhide/bamboo lacing.
func mskrkAddSnowshoe(pal *mskrkPalette, f mskrkFrame, length, width float64) {
	// Teardrop perimeter loop in frame (x, y, z)
	const nPts = 20
	pts := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		ang := float64(i) / float64(nPts) * 2 * math.Pi
		// Map angle to teardrop: rounded wide toe near top, tapered tail at bottom.
		// u in [-1, 1] along y: +1 at toe (y=length), -1 at tail (y=0).
		cy := math.Cos(ang) // +1 at i=0 (toe), -1 at i=nPts/2 (tail)
		sx := math.Sin(ang)
		t := 0.5 * (cy + 1.0) // 0 at tail, 1 at toe
		halfW := 0.5 * width * math.Pow(t, 0.58) * math.Sin(math.Pow(t, 0.72)*math.Pi)
		if t > 0.72 {
			// Fuller rounded toe
			halfW = 0.5 * width * math.Sqrt(math.Max(0, 1.0-math.Pow((t-0.72)/0.28, 2)))
		}
		x := sx * halfW
		if sx < 0 {
			x = -math.Abs(sx) * halfW
		}
		y := t * length
		// Upturned toe rocker
		z := 0.0
		if t > 0.76 {
			u := (t - 0.76) / 0.24
			z = 0.055 * u * u
		}
		pts[i] = f.pt(x, y, z)
	}
	pal.hickory.addTubePath(pts, 0.011, 7, true)

	// Front and rear wooden crossbars
	for _, yf := range []float64{0.34, 0.72} {
		barW := width * (0.58 + 0.34*yf)
		pL := f.pt(-0.46*barW, yf*length, 0)
		pR := f.pt(0.46*barW, yf*length, 0)
		pal.hickory.addCylinder(pL, pR, 0.0085, 0.0085, 6, true, true)
	}

	// Crisscross rawhide/bamboo webbing lattice
	for k := 1; k <= 5; k++ {
		yf := 0.18 + 0.68*float64(k)/6.0
		halfSpan := 0.44 * width * math.Sin(yf*math.Pi)
		if halfSpan < 0.02 {
			continue
		}
		pal.bamboo.addCylinder(f.pt(-halfSpan, yf*length, 0), f.pt(halfSpan, yf*length, 0), 0.0032, 0.0032, 4, false, false)
	}
	for k := -2; k <= 2; k++ {
		xf := float64(k) * width * 0.14
		yLo := 0.16 + 0.08*math.Abs(float64(k))
		yHi := 0.88 - 0.05*math.Abs(float64(k))
		pal.bamboo.addCylinder(f.pt(xf, yLo*length, 0), f.pt(xf, yHi*length, 0), 0.0032, 0.0032, 4, false, false)
	}

	// Leather toe harness in center
	pal.leather.addOrientedBox(f.pt(0, 0.56*length, 0.018), f.right, f.up, f.fwd, width*0.38, 0.08, 0.022)
	pal.leather.addOrientedBox(f.pt(0, 0.46*length, 0.012), f.right, f.up, f.fwd, width*0.30, 0.04, 0.016)
}

// -----------------------------------------------------------------------------
// Rack Style Builders
// -----------------------------------------------------------------------------

func mskrkPickSkiColor(pal *mskrkPalette, rng *mskrkRNG) *mskrkMeshBuilder {
	choices := []*mskrkMeshBuilder{pal.skiRed, pal.skiBlue, pal.skiLime, pal.skiGold, pal.skiTeal}
	return choices[rng.intn(len(choices))]
}

func mskrkPickBoardColors(pal *mskrkPalette, rng *mskrkRNG) (*mskrkMeshBuilder, *mskrkMeshBuilder) {
	choices := []*mskrkMeshBuilder{pal.skiTeal, pal.skiGold, pal.skiRed, pal.skiBlue, pal.skiLime}
	i := rng.intn(len(choices))
	j := (i + 1 + rng.intn(len(choices)-1)) % len(choices)
	return choices[i], choices[j]
}

// mskrkBuildLodge builds the rustic peeled-pine alpine chalet rack with carved gable sign-board,
// snow-dusted top beam, and bright carving skis + snowboards.
func mskrkBuildLodge(pal *mskrkPalette, w, d, h, fill float64, rng *mskrkRNG) mskrkStats {
	halfW := 0.5 * w
	halfD := 0.5 * d
	frameX := halfW * 0.88
	skidZ := halfD * 0.86
	skidR := 0.052
	ridgeY := h * 0.72
	barY := h * 0.50
	barZ := halfD * 0.46

	// 1. Snow-clearing base skids (peeled pine logs grounded at y = 0) with upturned sled ends.
	for _, sz := range []float64{-skidZ, skidZ} {
		pal.pine.addCylinder(mskrkV(-halfW+0.08, skidR, sz), mskrkV(halfW-0.08, skidR, sz), skidR, skidR, 10, true, true)
		// Upturned sled nose tips
		pal.pine.addCylinder(mskrkV(-halfW+0.08, skidR, sz), mskrkV(-halfW, skidR+0.07, sz), skidR*0.92, skidR*0.62, 8, true, true)
		pal.pine.addCylinder(mskrkV(halfW-0.08, skidR, sz), mskrkV(halfW, skidR+0.07, sz), skidR*0.92, skidR*0.62, 8, true, true)
	}
	// Transverse base sleepers & heel-rest battens
	for _, sx := range []float64{-frameX, 0, frameX} {
		pal.pine.addBox(sx, skidR*1.65, 0, 0.09, 0.065, skidZ*2.04)
	}
	// Front & back tail-stop rails
	for _, sz := range []float64{-halfD * 0.72, halfD * 0.72} {
		pal.darkWood.addBox(0, skidR*1.95, sz, frameX*2.02, 0.045, 0.055)
	}

	// 2. Left & right peeled-pine A-frame trusses
	for _, sx := range []float64{-frameX, frameX} {
		pal.pine.addCylinder(mskrkV(sx, skidR*1.4, -skidZ*0.94), mskrkV(sx, ridgeY, 0), 0.052, 0.046, 10, true, true)
		pal.pine.addCylinder(mskrkV(sx, skidR*1.4, skidZ*0.94), mskrkV(sx, ridgeY, 0), 0.052, 0.046, 10, true, true)
		// Collar tie beam
		pal.darkWood.addBox(sx, barY, 0, 0.075, 0.075, barZ*2.25)
		// Steel gusset bolt plates at apex
		pal.gunmetal.addBox(sx, ridgeY-0.06, 0, 0.115, 0.11, 0.11)
	}

	// 3. Ridge beam & notched double-sided upper retaining bars
	pal.pine.addCylinder(mskrkV(-halfW*0.95, ridgeY, 0), mskrkV(halfW*0.95, ridgeY, 0), 0.052, 0.052, 10, true, true)
	for _, sz := range []float64{-barZ, barZ} {
		pal.pine.addBox(0, barY, sz, frameX*2.06, 0.068, 0.065)
	}

	// Divider pegs along both retaining bars
	slotsPerSide := int(math.Max(4, math.Round((frameX*1.78)/0.34)))
	slotSpan := (frameX * 1.72) / float64(slotsPerSide)
	startX := -frameX*0.86 + 0.5*slotSpan
	for i := 0; i <= slotsPerSide; i++ {
		px := -frameX*0.86 + float64(i)*slotSpan
		for _, sign := range []float64{-1, 1} {
			p0 := mskrkV(px, barY, sign*barZ)
			p1 := mskrkV(px, barY+0.02, sign*(barZ+0.11))
			pal.darkWood.addCylinder(p0, p1, 0.016, 0.013, 6, true, true)
		}
	}

	// 4. Carved alpine gable sign-board above the ridge beam
	signW := w * 0.64
	signBaseY := ridgeY + 0.06
	signTopY := h * 0.90
	signMidY := 0.5 * (signBaseY + signTopY)
	signH := signTopY - signBaseY
	// Support posts for sign
	for _, sx := range []float64{-signW * 0.42, signW * 0.42} {
		pal.darkWood.addBox(sx, ridgeY+0.04, 0, 0.065, 0.14, 0.065)
	}
	// Carved dark-timber frame & cream sign board
	pal.darkWood.addBox(0, signMidY, 0, signW, signH, 0.055)
	pal.signCream.addBox(0, signMidY, 0, signW-0.08, signH-0.08, 0.068)
	// Raised alpine mountain chevron & crossed-skis relief on both sign faces
	for _, sign := range []float64{-1, 1} {
		fz := sign * 0.038
		pal.darkWood.addCylinder(mskrkV(-0.22, signMidY-0.08, fz), mskrkV(-0.04, signMidY+0.09, fz), 0.012, 0.012, 6, true, true)
		pal.darkWood.addCylinder(mskrkV(-0.04, signMidY+0.09, fz), mskrkV(0.10, signMidY-0.08, fz), 0.012, 0.012, 6, true, true)
		pal.darkWood.addCylinder(mskrkV(0.02, signMidY-0.02, fz), mskrkV(0.18, signMidY+0.07, fz), 0.011, 0.011, 6, true, true)
		pal.darkWood.addCylinder(mskrkV(0.18, signMidY+0.07, fz), mskrkV(0.30, signMidY-0.08, fz), 0.011, 0.011, 6, true, true)
		// Decorative red ski accent bars flanking emblem
		pal.skiRed.addBox(-signW*0.33, signMidY, fz, 0.14, 0.025, 0.012)
		pal.skiRed.addBox(signW*0.33, signMidY, fz, 0.14, 0.025, 0.012)
	}
	// Pitched chalet mini-roof over the sign-board
	roofPeakY := h * 0.985
	roofEaveY := signTopY - 0.02
	roofOverhangZ := 0.24
	roofLenX := signW + 0.22
	slopeLen := math.Hypot(roofOverhangZ, roofPeakY-roofEaveY)
	slopeAng := math.Atan2(roofPeakY-roofEaveY, roofOverhangZ)
	for _, sign := range []float64{-1, 1} {
		cy := 0.5 * (roofPeakY + roofEaveY)
		cz := sign * 0.5 * roofOverhangZ
		ca, sa := math.Cos(slopeAng), math.Sin(slopeAng)
		ry := mskrkV(0, ca, sign*sa)
		rz := mskrkV(0, -sign*sa, ca)
		pal.darkWood.addOrientedBox(mskrkV(0, cy, cz), mskrkV(1, 0, 0), ry, rz, roofLenX, 0.036, slopeLen)
	}

	// 5. Snow-dusted top gable ridge & beam drifts
	pal.snow.addSnowDrift(mskrkV(-roofLenX*0.48, roofPeakY+0.005, 0), mskrkV(roofLenX*0.48, roofPeakY+0.005, 0), 0.18, 0.055, rng)
	pal.snow.addSnowDrift(mskrkV(-halfW*0.90, ridgeY+0.04, 0), mskrkV(-signW*0.52, ridgeY+0.04, 0), 0.10, 0.035, rng)
	pal.snow.addSnowDrift(mskrkV(signW*0.52, ridgeY+0.04, 0), mskrkV(halfW*0.90, ridgeY+0.04, 0), 0.10, 0.035, rng)

	// 6. Populate slots with carving skis + twin poles and colorful twin-tip snowboards
	stats := mskrkStats{Slots: slotsPerSide * 2}
	for sideIdx, sideSign := range []float64{1, -1} {
		for s := 0; s < slotsPerSide; s++ {
			if rng.float64() > fill {
				continue
			}
			cx := startX + float64(s)*slotSpan + rng.rangeF(-0.025, 0.025)
			baseZ := sideSign * (halfD*0.58 + rng.rangeF(-0.03, 0.03))
			lean := sideSign * (0.20 + rng.rangeF(-0.025, 0.025))
			yaw := 0.0
			if sideSign < 0 {
				yaw = math.Pi
			}
			yaw += rng.rangeF(-0.06, 0.06)
			roll := rng.rangeF(-0.03, 0.03)

			// ~35% snowboards, ~65% carving ski pairs
			isBoard := (s+sideIdx)%3 == 1
			if isBoard {
				bLen := math.Min(h*0.72, rng.rangeF(1.46, 1.62))
				bW := rng.rangeF(0.24, 0.27)
				topMat, stripeMat := mskrkPickBoardColors(pal, rng)
				f := mskrkMakeLeaningFrame(mskrkV(cx, skidR*2.05, baseZ), lean, yaw, roll)
				mskrkAddSnowboard(pal, f, bLen, bW, topMat, stripeMat)
				stats.Snowboards++
			} else {
				sLen := math.Min(h*0.76, rng.rangeF(1.56, 1.72))
				sW := rng.rangeF(0.088, 0.104)
				topMat := mskrkPickSkiColor(pal, rng)
				for _, pairOff := range []float64{-0.056, 0.056} {
					f := mskrkMakeLeaningFrame(mskrkV(cx+pairOff, skidR*2.05, baseZ), lean, yaw+rng.rangeF(-0.03, 0.03), roll)
					mskrkAddDownhillSki(pal, f, sLen, sW, topMat, false)
				}
				stats.SkiPairs++
				// Twin ski poles resting alongside the skis
				if rng.float64() < 0.80 {
					poleLen := math.Min(h*0.58, rng.rangeF(1.12, 1.24))
					for _, po := range []float64{-0.115, 0.115} {
						pBase := mskrkV(cx+po, skidR*1.95, baseZ+sideSign*0.04)
						pTop := mskrkV(cx+po*0.7, skidR*1.95+poleLen*0.97, baseZ-sideSign*(poleLen*0.20))
						mskrkAddSkiPole(pal, pBase, pTop, false)
						stats.Poles++
					}
				}
			}
		}
	}

	return stats
}

// mskrkBuildResort builds the heavy powder-coated red-and-gunmetal tubular steel ski-area corral rack
// with numbered slot dividers & racing skis.
func mskrkBuildResort(pal *mskrkPalette, w, d, h, fill float64, rng *mskrkRNG) mskrkStats {
	halfW := 0.5 * w
	halfD := 0.5 * d
	frameX := halfW * 0.92
	skidZ := halfD * 0.88
	tubeR := 0.028
	barY := h * 0.54
	headerY := h * 0.90
	barZ := halfD * 0.42

	// 1. Heavy gunmetal steel base skids & bolted foot plates grounded at y = 0
	for _, sz := range []float64{-skidZ, skidZ} {
		// Flat steel foot pads at y = 0
		for _, fx := range []float64{-frameX, 0, frameX} {
			pal.gunmetal.addBox(fx, 0.008, sz, 0.18, 0.016, 0.14)
		}
		// Longitudinal rectangular steel base runner
		pal.gunmetal.addBox(0, 0.042, sz, w*0.96, 0.052, 0.065)
		// Upturned tubular bumper ends
		pal.redSteel.addCylinder(mskrkV(-halfW*0.96, 0.042, sz), mskrkV(-halfW, 0.11, sz), tubeR*0.9, tubeR*0.8, 8, true, true)
		pal.redSteel.addCylinder(mskrkV(halfW*0.96, 0.042, sz), mskrkV(halfW, 0.11, sz), tubeR*0.9, tubeR*0.8, 8, true, true)
	}
	// Cross-tie channels & rubberized black ski-tail deck slats
	for _, sx := range []float64{-frameX, -frameX * 0.33, frameX * 0.33, frameX} {
		pal.gunmetal.addBox(sx, 0.042, 0, 0.06, 0.048, skidZ*1.96)
	}
	for _, sz := range []float64{-halfD * 0.62, halfD * 0.62} {
		pal.binding.addBox(0, 0.072, sz, frameX*2.02, 0.022, 0.16)
	}

	// 2. Powder-coated red tubular steel A-frame corral hoops (left, center, right)
	for _, sx := range []float64{-frameX, 0, frameX} {
		loopPts := []math3d.Vec3{
			mskrkV(sx, 0.06, -skidZ*0.92),
			mskrkV(sx, barY*0.65, -barZ*1.32),
			mskrkV(sx, headerY*0.88, -0.14),
			mskrkV(sx, headerY, 0),
			mskrkV(sx, headerY*0.88, 0.14),
			mskrkV(sx, barY*0.65, barZ*1.32),
			mskrkV(sx, 0.06, skidZ*0.92),
		}
		pal.redSteel.addTubePath(loopPts, tubeR, 10, false)
		// Horizontal gunmetal cross-brace
		pal.gunmetal.addCylinder(mskrkV(sx, barY, -barZ*1.05), mskrkV(sx, barY, barZ*1.05), 0.020, 0.020, 8, true, true)
	}

	// 3. Longitudinal tubular retaining rails & top header bar
	for _, sz := range []float64{-barZ, barZ} {
		pal.redSteel.addCylinder(mskrkV(-frameX, barY, sz), mskrkV(frameX, barY, sz), tubeR*0.92, tubeR*0.92, 10, true, true)
		// Rubber bumper sleeve along front of retaining rail
		pal.binding.addCylinder(mskrkV(-frameX*0.96, barY, sz+math.Copysign(0.022, sz)), mskrkV(frameX*0.96, barY, sz+math.Copysign(0.022, sz)), 0.012, 0.012, 6, true, true)
	}
	pal.gunmetal.addCylinder(mskrkV(-frameX, headerY, 0), mskrkV(frameX, headerY, 0), tubeR*0.95, tubeR*0.95, 10, true, true)

	// 4. Bent-steel U-loop slot dividers + numbered slot plaques
	slotsPerSide := int(math.Max(5, math.Round((frameX*1.82)/0.30)))
	slotSpan := (frameX * 1.78) / float64(slotsPerSide)
	startX := -frameX*0.89 + 0.5*slotSpan

	for i := 0; i <= slotsPerSide; i++ {
		dx := -frameX*0.89 + float64(i)*slotSpan
		for _, sign := range []float64{-1, 1} {
			uPts := []math3d.Vec3{
				mskrkV(dx, barY-0.02, sign*barZ),
				mskrkV(dx, barY-0.02, sign*(barZ+0.13)),
				mskrkV(dx, barY+0.055, sign*(barZ+0.13)),
				mskrkV(dx, barY+0.055, sign*barZ),
			}
			pal.gunmetal.addTubePath(uPts, 0.0095, 6, false)
		}
	}

	// Numbered slot plaques mounted along a slim top number-bar
	plaqueY := headerY + 0.06
	pal.gunmetal.addBox(0, plaqueY, 0, frameX*1.90, 0.095, 0.036)
	for s := 0; s < slotsPerSide; s++ {
		px := startX + float64(s)*slotSpan
		pal.signCream.addBox(px, plaqueY, 0, slotSpan*0.66, 0.068, 0.044)
		// Raised relief slot number indicator bars (binary/tally pattern so each slot looks distinct)
		bars := (s % 4) + 1
		for b := 0; b < bars; b++ {
			bx := px - 0.024 + float64(b)*0.016
			for _, sign := range []float64{-1, 1} {
				pal.redSteel.addBox(bx, plaqueY, sign*0.024, 0.009, 0.038, 0.008)
			}
		}
	}
	// Central resort diamond trail-sign header plate
	pal.redSteel.addBox(0, h*0.97, 0, 0.56, 0.09, 0.046)
	pal.signCream.addBox(0, h*0.97, 0, 0.48, 0.058, 0.052)

	// 5. Populate slots with racing skis + poles and resort snowboards
	stats := mskrkStats{Slots: slotsPerSide * 2}
	for sideIdx, sideSign := range []float64{1, -1} {
		for s := 0; s < slotsPerSide; s++ {
			if rng.float64() > fill {
				continue
			}
			cx := startX + float64(s)*slotSpan + rng.rangeF(-0.015, 0.015)
			baseZ := sideSign * (halfD*0.58 + rng.rangeF(-0.025, 0.025))
			lean := sideSign * (0.18 + rng.rangeF(-0.02, 0.02))
			yaw := 0.0
			if sideSign < 0 {
				yaw = math.Pi
			}
			yaw += rng.rangeF(-0.04, 0.04)
			roll := rng.rangeF(-0.02, 0.02)

			// ~25% snowboards, ~75% racing skis
			isBoard := (s+sideIdx)%4 == 2
			if isBoard {
				bLen := math.Min(h*0.82, rng.rangeF(1.44, 1.56))
				bW := rng.rangeF(0.24, 0.265)
				topMat, stripeMat := mskrkPickBoardColors(pal, rng)
				f := mskrkMakeLeaningFrame(mskrkV(cx, 0.084, baseZ), lean, yaw, roll)
				mskrkAddSnowboard(pal, f, bLen, bW, topMat, stripeMat)
				stats.Snowboards++
			} else {
				sLen := math.Min(h*0.86, rng.rangeF(1.54, 1.66))
				sW := rng.rangeF(0.082, 0.096)
				topMat := mskrkPickSkiColor(pal, rng)
				for _, pairOff := range []float64{-0.052, 0.052} {
					f := mskrkMakeLeaningFrame(mskrkV(cx+pairOff, 0.084, baseZ), lean, yaw+rng.rangeF(-0.025, 0.025), roll)
					mskrkAddDownhillSki(pal, f, sLen, sW, topMat, false)
				}
				stats.SkiPairs++
				if rng.float64() < 0.85 {
					poleLen := math.Min(h*0.64, rng.rangeF(1.10, 1.22))
					for _, po := range []float64{-0.105, 0.105} {
						pBase := mskrkV(cx+po, 0.082, baseZ+sideSign*0.035)
						pTop := mskrkV(cx+po*0.75, 0.082+poleLen*0.97, baseZ-sideSign*(poleLen*0.18))
						mskrkAddSkiPole(pal, pBase, pTop, false)
						stats.Poles++
					}
				}
			}
		}
	}

	return stats
}

// mskrkBuildVintage builds the weathered cedar backcountry cabin rack holding classic steam-bent
// hickory wooden skis with leather cable bindings, bamboo poles & laced wooden snowshoes.
func mskrkBuildVintage(pal *mskrkPalette, w, d, h, fill float64, rng *mskrkRNG) mskrkStats {
	halfW := 0.5 * w
	halfD := 0.5 * d
	frameX := halfW * 0.86
	skidZ := halfD * 0.84
	barY := h * 0.52
	topY := h * 0.84
	barZ := halfD * 0.38

	// 1. Weathered cedar base runners grounded at y = 0 & mortised sills
	for _, sz := range []float64{-skidZ, skidZ} {
		pal.cedar.addBox(0, 0.042, sz, w*0.96, 0.084, 0.09)
	}
	for _, sx := range []float64{-frameX, 0, frameX} {
		pal.cedar.addBox(sx, 0.075, 0, 0.085, 0.068, skidZ*2.04)
	}
	// Heel-rest floor boards
	for _, sz := range []float64{-halfD * 0.54, halfD * 0.54} {
		pal.darkWood.addBox(0, 0.115, sz, frameX*2.0, 0.032, 0.14)
	}

	// 2. Weathered cedar end posts with slight rustic A-frame rake & mortise pegs
	for _, sx := range []float64{-frameX, frameX} {
		pal.cedar.addOrientedBox(mskrkV(sx, 0.5*(0.08+topY), -skidZ*0.44), mskrkV(1, 0, 0), mskrkNormalize(mskrkV(0, topY-0.08, skidZ*0.66)), mskrkNormalize(mskrkV(0, -skidZ*0.66, topY-0.08)), 0.082, math.Hypot(topY-0.08, skidZ*0.66), 0.082)
		pal.cedar.addOrientedBox(mskrkV(sx, 0.5*(0.08+topY), skidZ*0.44), mskrkV(1, 0, 0), mskrkNormalize(mskrkV(0, topY-0.08, -skidZ*0.66)), mskrkNormalize(mskrkV(0, skidZ*0.66, topY-0.08)), 0.082, math.Hypot(topY-0.08, skidZ*0.66), 0.082)
		// Cross-ties
		pal.cedar.addBox(sx, barY, 0, 0.072, 0.072, barZ*2.2)
		pal.darkWood.addBox(sx, topY-0.05, 0, 0.09, 0.09, 0.22)
	}

	// 3. Notched retaining rails with hand-whittled wooden pegs + upper gear rail
	for _, sz := range []float64{-barZ, barZ} {
		pal.cedar.addBox(0, barY, sz, frameX*2.08, 0.065, 0.055)
	}
	pal.cedar.addBox(0, topY, 0, w*0.92, 0.075, 0.085)

	// Small rustic slanted cedar snow-hood awning over top beam
	hoodY := h * 0.94
	pal.cedar.addOrientedBox(mskrkV(0, hoodY, 0), mskrkV(1, 0, 0), mskrkNormalize(mskrkV(0, 0.96, 0.28)), mskrkNormalize(mskrkV(0, -0.28, 0.96)), w*0.98, 0.038, 0.42)
	// Light alpine snow dusting on the hood
	pal.snow.addSnowDrift(mskrkV(-halfW*0.92, hoodY+0.025, 0), mskrkV(halfW*0.92, hoodY+0.025, 0), 0.22, 0.045, rng)

	// Slots & wooden divider pegs
	slotsPerSide := int(math.Max(4, math.Round((frameX*1.72)/0.36)))
	slotSpan := (frameX * 1.68) / float64(slotsPerSide)
	startX := -frameX*0.84 + 0.5*slotSpan
	for i := 0; i <= slotsPerSide; i++ {
		px := -frameX*0.84 + float64(i)*slotSpan
		for _, sign := range []float64{-1, 1} {
			pal.hickory.addCylinder(mskrkV(px, barY, sign*barZ), mskrkV(px, barY+0.025, sign*(barZ+0.11)), 0.015, 0.012, 6, true, true)
		}
	}

	// 4. Populate slots with steam-bent hickory wooden skis, bamboo poles & laced wooden snowshoes
	stats := mskrkStats{Slots: slotsPerSide * 2}
	for sideIdx, sideSign := range []float64{1, -1} {
		for s := 0; s < slotsPerSide; s++ {
			if rng.float64() > fill {
				continue
			}
			cx := startX + float64(s)*slotSpan + rng.rangeF(-0.02, 0.02)
			baseZ := sideSign * (halfD*0.56 + rng.rangeF(-0.025, 0.025))
			lean := sideSign * (0.19 + rng.rangeF(-0.025, 0.025))
			yaw := 0.0
			if sideSign < 0 {
				yaw = math.Pi
			}
			yaw += rng.rangeF(-0.06, 0.06)
			roll := rng.rangeF(-0.03, 0.03)

			// ~35% laced wooden snowshoes (pair), ~65% steam-bent hickory skis + bamboo poles
			isSnowshoe := (s+sideIdx)%3 == 0
			if isSnowshoe {
				ssLen := math.Min(h*0.46, rng.rangeF(0.76, 0.88))
				ssW := rng.rangeF(0.24, 0.28)
				// Leaning pair of snowshoes slightly staggered
				for k, off := range []float64{-0.06, 0.06} {
					f := mskrkMakeLeaningFrame(
						mskrkV(cx+off, 0.13, baseZ+sideSign*float64(k)*0.035),
						lean*1.15,
						yaw+float64(k)*0.12,
						roll,
					)
					mskrkAddSnowshoe(pal, f, ssLen, ssW)
					stats.Snowshoes++
				}
			} else {
				sLen := math.Min(h*0.84, rng.rangeF(1.56, 1.68))
				sW := rng.rangeF(0.082, 0.094)
				for _, pairOff := range []float64{-0.052, 0.052} {
					f := mskrkMakeLeaningFrame(mskrkV(cx+pairOff, 0.13, baseZ), lean, yaw+rng.rangeF(-0.03, 0.03), roll)
					mskrkAddDownhillSki(pal, f, sLen, sW, pal.hickory, true)
				}
				stats.SkiPairs++
				if rng.float64() < 0.85 {
					poleLen := math.Min(h*0.64, rng.rangeF(1.14, 1.26))
					for _, po := range []float64{-0.105, 0.105} {
						pBase := mskrkV(cx+po, 0.13, baseZ+sideSign*0.03)
						pTop := mskrkV(cx+po*0.75, 0.13+poleLen*0.97, baseZ-sideSign*(poleLen*0.19))
						mskrkAddSkiPole(pal, pBase, pTop, true)
						stats.Poles++
					}
				}
			}
		}
	}

	// Hanging decorative snowshoe on left end-post peg when fill > 0.25
	if fill > 0.25 {
		pegPos := mskrkV(-frameX-0.045, topY-0.16, 0)
		pal.hickory.addCylinder(mskrkV(-frameX, topY-0.16, 0), mskrkV(-frameX-0.10, topY-0.14, 0), 0.013, 0.011, 6, true, true)
		hangFrame := mskrkFrame{
			origin: mskrkAdd(pegPos, mskrkV(-0.04, -0.74, 0)),
			right:  mskrkV(0, 0, 1),
			up:     mskrkV(0, 1, 0),
			fwd:    mskrkV(-1, 0, 0),
		}
		mskrkAddSnowshoe(pal, hangFrame, 0.78, 0.25)
		stats.Snowshoes++
	}

	return stats
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mskrkBuild(opts mskrkOptions) (*scenemodel.Built, mskrkReport, error) {
	defW, defD, defH := mskrkDefaultDims(opts.Style)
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

	rng := mskrkNewRNG(opts.Seed)
	pal := mskrkNewPalette()

	var stats mskrkStats
	switch opts.Style {
	case "resort":
		stats = mskrkBuildResort(pal, targetW, targetD, targetH, opts.Fill, rng)
	case "vintage":
		stats = mskrkBuildVintage(pal, targetW, targetD, targetH, opts.Fill, rng)
	default:
		stats = mskrkBuildLodge(pal, targetW, targetD, targetH, opts.Fill, rng)
	}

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

	// Center on X/Z, ground at Y = 0, scale to exact requested dimensions, and renormalize normals.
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
			b.nrm[i] = mskrkNormalize(math3d.Vec3{
				X: float32(float64(n.X) / sx),
				Y: float32(float64(n.Y) / sy),
				Z: float32(float64(n.Z) / sz),
			})
		}
	}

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
		bMin[axis] = mskrkCleanZero(bMin[axis])
		bMax[axis] = mskrkCleanZero(bMax[axis])
	}

	nodeName := "skirack_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mskrkReport{}, err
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

	rep := mskrkReport{
		Style:      opts.Style,
		Width:      targetW,
		Depth:      targetD,
		Height:     targetH,
		Fill:       opts.Fill,
		Seed:       opts.Seed,
		Slots:      stats.Slots,
		SkiPairs:   stats.SkiPairs,
		Snowboards: stats.Snowboards,
		Poles:      stats.Poles,
		Snowshoes:  stats.Snowshoes,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

func mskrkWriteGLB(outPath string, opts mskrkOptions) (mskrkReport, error) {
	built, rep, err := mskrkBuild(opts)
	if err != nil {
		return mskrkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskrkReport{}, fmt.Errorf("gen mesh skirack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskrkReport{}, err
	}
	if err := mskrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mskrkReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mskrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskirack-*.tmp")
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

func mskrkV(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mskrkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mskrkAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mskrkSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mskrkScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mskrkDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mskrkCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mskrkLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mskrkNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mskrkLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mskrkOrthoBasis(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u := mskrkNormalize(mskrkCross(ref, dir))
	v := mskrkNormalize(mskrkCross(dir, u))
	return u, v
}
