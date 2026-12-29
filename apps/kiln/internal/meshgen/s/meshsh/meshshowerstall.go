package meshsh

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshshowerstallCommand = &clikit.Command{
	Name:    "meshshowerstall",
	Summary: "Generate procedural walk-in shower stall GLBs (modern, locker, vintage) with tiled walls, drain pan, plumbing, niche, and glass door or curtain",
	Define:  mshwsDefine,
}

type mshwsResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshwsOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   float64
	seed   int64
}

func mshwsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", "modern", "shower stall `style`: modern, locker, or vintage")
	fs.Float64Var(&width, "width", 0, "overall stall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall stall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "enclosure wall `height` in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", 0.25, "glass door swing or curtain pull-back `open` factor in [0.0, 1.0]")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for tile and finish variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh showerstall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh showerstall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "modern", "locker", "vintage":
		default:
			return clikit.Usagef("-style must be modern, locker, or vintage, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", openAmt)
		}

		opts := mshwsOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			open:   openAmt,
			seed:   seed,
		}

		rep, err := mshwsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshshowerstall"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Style Configuration
// ============================================================================

type mshwsRNG struct {
	state uint64
}

func mshwsNewRNG(seed int64) *mshwsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshwsRNG{state: s}
}

func (r *mshwsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mshwsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mshwsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mshwsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mshwsResolveDimensions(opts mshwsOptions) (width, depth, height float64) {
	switch opts.style {
	case "locker":
		width, depth, height = 0.98, 0.98, 2.15
	case "vintage":
		width, depth, height = 1.08, 1.08, 2.20
	default: // modern
		width, depth, height = 1.24, 0.96, 2.25
	}
	if opts.width > 0 {
		width = opts.width
	}
	if opts.depth > 0 {
		depth = opts.depth
	}
	if opts.height > 0 {
		height = opts.height
	}
	if width < 0.65 {
		width = 0.65
	}
	if depth < 0.65 {
		depth = 0.65
	}
	if height < 1.75 {
		height = 1.75
	}
	return width, depth, height
}

type mshwsPalette struct {
	panColor        [3]float64
	panRough        float64
	tileColor       [3]float64
	tileRough       float64
	groutColor      [3]float64
	groutRough      float64
	metalColor      [3]float64
	metalRough      float64
	metalMetallic   float64
	drainColor      [3]float64
	drainRough      float64
	glassColor      [4]float64
	curtainColor    [3]float64
	curtainRough    float64
	bottle1Color    [3]float64
	bottle2Color    [3]float64
	rubberColor     [3]float64
	wallThickness   float64
	panHeight       float64
	panCurbWidth    float64
	hasGlassDoor    bool
	hasRightWall    bool
	isCornerAlcove  bool
	isSubwayPattern bool
}

func mshwsBuildPalette(style string, rng *mshwsRNG) mshwsPalette {
	tint := rng.rangeFloat(-0.018, 0.018)
	switch style {
	case "locker":
		return mshwsPalette{
			panColor:       [3]float64{mshwsClamp01(0.60 + tint), mshwsClamp01(0.61 + tint), mshwsClamp01(0.59 + tint)},
			panRough:       0.68,
			tileColor:      [3]float64{mshwsClamp01(0.73 + tint), mshwsClamp01(0.76 + tint), mshwsClamp01(0.72 + tint)},
			tileRough:      0.42,
			groutColor:     [3]float64{0.38, 0.39, 0.37},
			groutRough:     0.86,
			metalColor:     [3]float64{0.66, 0.68, 0.70},
			metalRough:     0.38,
			metalMetallic:  0.88,
			drainColor:     [3]float64{0.74, 0.76, 0.78},
			drainRough:     0.30,
			glassColor:     [4]float64{0.76, 0.88, 0.90, 0.25},
			curtainColor:   [3]float64{mshwsClamp01(0.68 + tint), mshwsClamp01(0.74 + tint), mshwsClamp01(0.77 + tint)},
			curtainRough:   0.52,
			bottle1Color:   [3]float64{0.18, 0.44, 0.68},
			bottle2Color:   [3]float64{0.82, 0.46, 0.16},
			rubberColor:    [3]float64{0.15, 0.16, 0.17},
			wallThickness:  0.075,
			panHeight:      0.13,
			panCurbWidth:   0.075,
			hasGlassDoor:   false,
			hasRightWall:   true,
			isCornerAlcove: false,
		}
	case "vintage":
		return mshwsPalette{
			panColor:        [3]float64{mshwsClamp01(0.93 + tint), mshwsClamp01(0.91 + tint), mshwsClamp01(0.85 + tint)},
			panRough:        0.18,
			tileColor:       [3]float64{mshwsClamp01(0.91 + tint), mshwsClamp01(0.90 + tint), mshwsClamp01(0.86 + tint)},
			tileRough:       0.20,
			groutColor:      [3]float64{0.58, 0.56, 0.52},
			groutRough:      0.78,
			metalColor:      [3]float64{0.84, 0.67, 0.28},
			metalRough:      0.22,
			metalMetallic:   0.94,
			drainColor:      [3]float64{0.78, 0.62, 0.26},
			drainRough:      0.26,
			glassColor:      [4]float64{0.78, 0.88, 0.86, 0.24},
			curtainColor:    [3]float64{mshwsClamp01(0.92 + tint), mshwsClamp01(0.88 + tint), mshwsClamp01(0.79 + tint)},
			curtainRough:    0.78,
			bottle1Color:    [3]float64{0.46, 0.24, 0.09},
			bottle2Color:    [3]float64{0.88, 0.82, 0.68},
			rubberColor:     [3]float64{0.22, 0.19, 0.17},
			wallThickness:   0.08,
			panHeight:       0.145,
			panCurbWidth:    0.08,
			hasGlassDoor:    false,
			hasRightWall:    false,
			isCornerAlcove:  true,
			isSubwayPattern: true,
		}
	default: // modern
		return mshwsPalette{
			panColor:       [3]float64{mshwsClamp01(0.95 + tint*0.5), mshwsClamp01(0.95 + tint*0.5), mshwsClamp01(0.96 + tint*0.5)},
			panRough:       0.14,
			tileColor:      [3]float64{mshwsClamp01(0.24 + tint), mshwsClamp01(0.26 + tint), mshwsClamp01(0.29 + tint)},
			tileRough:      0.46,
			groutColor:     [3]float64{0.15, 0.16, 0.18},
			groutRough:     0.80,
			metalColor:     [3]float64{0.82, 0.84, 0.86},
			metalRough:     0.20,
			metalMetallic:  0.95,
			drainColor:     [3]float64{0.78, 0.80, 0.83},
			drainRough:     0.24,
			glassColor:     [4]float64{0.74, 0.90, 0.93, 0.24},
			curtainColor:   [3]float64{0.90, 0.90, 0.90},
			curtainRough:   0.70,
			bottle1Color:   [3]float64{0.16, 0.36, 0.38},
			bottle2Color:   [3]float64{0.84, 0.82, 0.78},
			rubberColor:    [3]float64{0.12, 0.13, 0.14},
			wallThickness:  0.07,
			panHeight:      0.105,
			panCurbWidth:   0.065,
			hasGlassDoor:   true,
			hasRightWall:   false,
			isCornerAlcove: false,
		}
	}
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mshwsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mshwsBuckets struct {
	pan      *mshwsSubmesh
	tile     *mshwsSubmesh
	grout    *mshwsSubmesh
	plumbing *mshwsSubmesh
	drain    *mshwsSubmesh
	glass    *mshwsSubmesh
	curtain  *mshwsSubmesh
	bottle1  *mshwsSubmesh
	bottle2  *mshwsSubmesh
	rubber   *mshwsSubmesh
}

func mshwsNewBuckets() *mshwsBuckets {
	return &mshwsBuckets{
		pan:      &mshwsSubmesh{},
		tile:     &mshwsSubmesh{},
		grout:    &mshwsSubmesh{},
		plumbing: &mshwsSubmesh{},
		drain:    &mshwsSubmesh{},
		glass:    &mshwsSubmesh{},
		curtain:  &mshwsSubmesh{},
		bottle1:  &mshwsSubmesh{},
		bottle2:  &mshwsSubmesh{},
		rubber:   &mshwsSubmesh{},
	}
}

func mshwsAllSubmeshes(b *mshwsBuckets) []*mshwsSubmesh {
	return []*mshwsSubmesh{
		b.pan, b.tile, b.grout, b.plumbing, b.drain,
		b.glass, b.curtain, b.bottle1, b.bottle2, b.rubber,
	}
}

func mshwsVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mshwsVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mshwsSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mshwsAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mshwsScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(float64(a.X) * s), Y: float32(float64(a.Y) * s), Z: float32(float64(a.Z) * s)}
}

func mshwsCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mshwsNormalize3(v math3d.Vec3) (math3d.Vec3, bool) {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}, false
	}
	inv := 1.0 / l
	return math3d.Vec3{
		X: float32(float64(v.X) * inv),
		Y: float32(float64(v.Y) * inv),
		Z: float32(float64(v.Z) * inv),
	}, true
}

func mshwsRotateY(p math3d.Vec3, pivotX, pivotZ, angle float64) math3d.Vec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	c := math.Cos(angle)
	s := math.Sin(angle)
	dx := float64(p.X) - pivotX
	dz := float64(p.Z) - pivotZ
	rx := dx*c + dz*s
	rz := -dx*s + dz*c
	return math3d.Vec3{
		X: float32(pivotX + rx),
		Y: p.Y,
		Z: float32(pivotZ + rz),
	}
}

func (m *mshwsSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := mshwsSub3(p1, p0)
	e2 := mshwsSub3(p2, p0)
	n, ok := mshwsNormalize3(mshwsCross3(e1, e2))
	if !ok {
		e2 = mshwsSub3(p3, p0)
		n, ok = mshwsNormalize3(mshwsCross3(e1, e2))
		if !ok {
			return
		}
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mshwsSubmesh) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mshwsSub3(p1, p0)
	e2 := mshwsSub3(p2, p0)
	n, ok := mshwsNormalize3(mshwsCross3(e1, e2))
	if !ok {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mshwsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mshwsSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rotY, pivotX, pivotZ float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	pts := [8]math3d.Vec3{
		mshwsRotateY(mshwsVec3(x0, y0, z0), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x1, y0, z0), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x1, y1, z0), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x0, y1, z0), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x0, y0, z1), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x1, y0, z1), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x1, y1, z1), pivotX, pivotZ, rotY),
		mshwsRotateY(mshwsVec3(x0, y1, z1), pivotX, pivotZ, rotY),
	}

	uX := math.Max(0.1, sx)
	uY := math.Max(0.1, sy)
	uZ := math.Max(0.1, sz)

	// +Z front
	m.addQuad(pts[4], pts[5], pts[6], pts[7], mshwsVec2(0, 0), mshwsVec2(uX, 0), mshwsVec2(uX, uY), mshwsVec2(0, uY))
	// -Z back
	m.addQuad(pts[1], pts[0], pts[3], pts[2], mshwsVec2(0, 0), mshwsVec2(uX, 0), mshwsVec2(uX, uY), mshwsVec2(0, uY))
	// +X right
	m.addQuad(pts[5], pts[1], pts[2], pts[6], mshwsVec2(0, 0), mshwsVec2(uZ, 0), mshwsVec2(uZ, uY), mshwsVec2(0, uY))
	// -X left
	m.addQuad(pts[0], pts[4], pts[7], pts[3], mshwsVec2(0, 0), mshwsVec2(uZ, 0), mshwsVec2(uZ, uY), mshwsVec2(0, uY))
	// +Y top
	m.addQuad(pts[7], pts[6], pts[2], pts[3], mshwsVec2(0, 0), mshwsVec2(uX, 0), mshwsVec2(uX, uZ), mshwsVec2(0, uZ))
	// -Y bottom
	m.addQuad(pts[0], pts[1], pts[5], pts[4], mshwsVec2(0, 0), mshwsVec2(uX, 0), mshwsVec2(uX, uZ), mshwsVec2(0, uZ))
}

func mshwsBasis(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	w, ok := mshwsNormalize3(dir)
	if !ok {
		return math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}
	}
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(w.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u, _ := mshwsNormalize3(mshwsCross3(ref, w))
	v, _ := mshwsNormalize3(mshwsCross3(w, u))
	return u, v, w
}

func (m *mshwsSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mshwsSub3(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-6 {
		return
	}
	u, v, w := mshwsBasis(axis)

	slope := (r0 - r1) / length
	ring0 := make([]math3d.Vec3, segs+1)
	ring1 := make([]math3d.Vec3, segs+1)
	norms := make([]math3d.Vec3, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mshwsAdd3(mshwsScale3(u, ca), mshwsScale3(v, sa))
		ring0[i] = mshwsAdd3(p0, mshwsScale3(radial, r0))
		ring1[i] = mshwsAdd3(p1, mshwsScale3(radial, r1))
		n, _ := mshwsNormalize3(mshwsAdd3(radial, mshwsScale3(w, slope)))
		norms[i] = n
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		m.positions = append(m.positions, ring0[i], ring1[i])
		m.normals = append(m.normals, norms[i], norms[i])
		m.uvs = append(m.uvs, mshwsVec2(uCoord, 0), mshwsVec2(uCoord, length))
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		negW := mshwsScale3(w, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, negW)
		m.uvs = append(m.uvs, mshwsVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			m.positions = append(m.positions, ring0[i])
			m.normals = append(m.normals, negW)
			m.uvs = append(m.uvs, mshwsVec2(0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang)))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, w)
		m.uvs = append(m.uvs, mshwsVec2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			m.positions = append(m.positions, ring1[i])
			m.normals = append(m.normals, w)
			m.uvs = append(m.uvs, mshwsVec2(0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang)))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func (m *mshwsSubmesh) addPipePath(pts []math3d.Vec3, radius float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capStart && i == 0
		c1 := capEnd && i == len(pts)-2
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, c0, c1)
	}
}

func (m *mshwsSubmesh) addTorusRing(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u, v, w := mshwsBasis(axis)
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		phi := 2 * math.Pi * float64(i) / float64(majorSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := mshwsAdd3(mshwsScale3(u, cp), mshwsScale3(v, sp))
		ringCenter := mshwsAdd3(center, mshwsScale3(rad, majorR))
		for j := 0; j <= minorSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(minorSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			n, _ := mshwsNormalize3(mshwsAdd3(mshwsScale3(rad, ct), mshwsScale3(w, st)))
			p := mshwsAdd3(ringCenter, mshwsScale3(n, minorR))
			m.positions = append(m.positions, p)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, mshwsVec2(float64(i)/float64(majorSegs), float64(j)/float64(minorSegs)))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// ============================================================================
// Shower Stall Sub-Assemblies
// ============================================================================

// mshwsBuildReceptorPan builds the grounded waterproof shower receptor pan with
// raised perimeter curb, sloped interior floor, central recessed drain pocket,
// slotted drain grate, and anti-slip strips.
func mshwsBuildReceptorPan(b *mshwsBuckets, width, depth float64, pal mshwsPalette) {
	panH := pal.panHeight
	curbW := pal.panCurbWidth
	halfW := width * 0.5
	halfD := depth * 0.5

	// Perimeter curb walls grounded at y = 0.
	// Back curb
	b.pan.addBox(0, panH*0.5, -halfD+curbW*0.5, width, panH, curbW)
	// Front entry curb (slightly chamfered top step)
	b.pan.addBox(0, panH*0.5, halfD-curbW*0.5, width, panH, curbW)
	b.pan.addBox(0, panH+0.005, halfD-curbW*0.5, width-0.01, 0.01, curbW*0.78)
	// Left curb
	innerD := depth - 2*curbW
	b.pan.addBox(-halfW+curbW*0.5, panH*0.5, 0, curbW, panH, innerD)
	// Right curb
	b.pan.addBox(halfW-curbW*0.5, panH*0.5, 0, curbW, panH, innerD)

	// Solid sub-floor slab underneath the sloped basin (grounded at y = 0).
	innerW := width - 2*curbW
	baseSlabH := panH * 0.42
	b.pan.addBox(0, baseSlabH*0.5, 0, innerW+0.004, baseSlabH, innerD+0.004)

	// Four sloped basin panels draining toward the central drain pocket.
	edgeY := panH * 0.66
	drainY := panH * 0.48
	drainHalf := 0.065
	ix0, ix1 := -halfW+curbW, halfW-curbW
	iz0, iz1 := -halfD+curbW, halfD-curbW

	// Back slope
	b.pan.addQuad(
		mshwsVec3(ix0, edgeY, iz0),
		mshwsVec3(-drainHalf, drainY, -drainHalf),
		mshwsVec3(drainHalf, drainY, -drainHalf),
		mshwsVec3(ix1, edgeY, iz0),
		mshwsVec2(0, 0), mshwsVec2(0.4, 0.4), mshwsVec2(0.6, 0.4), mshwsVec2(1, 0),
	)
	// Front slope
	b.pan.addQuad(
		mshwsVec3(-drainHalf, drainY, drainHalf),
		mshwsVec3(ix0, edgeY, iz1),
		mshwsVec3(ix1, edgeY, iz1),
		mshwsVec3(drainHalf, drainY, drainHalf),
		mshwsVec2(0.4, 0.6), mshwsVec2(0, 1), mshwsVec2(1, 1), mshwsVec2(0.6, 0.6),
	)
	// Left slope
	b.pan.addQuad(
		mshwsVec3(ix0, edgeY, iz1),
		mshwsVec3(-drainHalf, drainY, drainHalf),
		mshwsVec3(-drainHalf, drainY, -drainHalf),
		mshwsVec3(ix0, edgeY, iz0),
		mshwsVec2(0, 1), mshwsVec2(0.4, 0.6), mshwsVec2(0.4, 0.4), mshwsVec2(0, 0),
	)
	// Right slope
	b.pan.addQuad(
		mshwsVec3(drainHalf, drainY, drainHalf),
		mshwsVec3(ix1, edgeY, iz1),
		mshwsVec3(ix1, edgeY, iz0),
		mshwsVec3(drainHalf, drainY, -drainHalf),
		mshwsVec2(0.6, 0.6), mshwsVec2(1, 1), mshwsVec2(1, 0), mshwsVec2(0.6, 0.4),
	)

	// Dark recessed drain well interior underneath the grate.
	b.rubber.addBox(0, drainY-0.012, 0, drainHalf*1.75, 0.016, drainHalf*1.75)

	// Drain bezel frame & slotted grate bars.
	frameW := drainHalf * 2.0
	rimT := 0.012
	grateY := drainY + 0.003
	b.drain.addBox(0, grateY, -drainHalf+rimT*0.5, frameW, 0.008, rimT)
	b.drain.addBox(0, grateY, drainHalf-rimT*0.5, frameW, 0.008, rimT)
	b.drain.addBox(-drainHalf+rimT*0.5, grateY, 0, rimT, 0.008, frameW-2*rimT)
	b.drain.addBox(drainHalf-rimT*0.5, grateY, 0, rimT, 0.008, frameW-2*rimT)

	// Parallel slotted grate bars.
	numBars := 5
	usableSpan := frameW - 2*rimT - 0.014
	for i := 0; i < numBars; i++ {
		t := (float64(i)/float64(numBars-1) - 0.5) * usableSpan
		b.drain.addBox(0, grateY+0.001, t, frameW-2*rimT-0.006, 0.006, 0.007)
	}
	// Central cross rib for structural rigidity.
	b.drain.addBox(0, grateY, 0, 0.008, 0.006, frameW-2*rimT)

	// Subtle anti-slip floor strips flanking the drain.
	stripLen := math.Min(innerW*0.55, 0.42)
	for _, zOff := range []float64{-innerD * 0.28, innerD * 0.28} {
		b.rubber.addBox(0, edgeY*0.5+drainY*0.5+0.003, zOff, stripLen, 0.004, 0.014)
	}
}

type mshwsRect2D struct {
	u0, u1 float64
	v0, v1 float64
}

func mshwsRectOverlaps(a, b mshwsRect2D) bool {
	return a.u0 < b.u1 && a.u1 > b.u0 && a.v0 < b.v1 && a.v1 > b.v0
}

// mshwsBuildTiledWall builds a structural backing wall, top cap trim, silicone
// base bead, and 3D beveled tile grid on the interior face, optionally carving
// a recessed soap/shampoo niche opening.
func mshwsBuildTiledWall(
	b *mshwsBuckets,
	side string, // "back", "left", "right"
	width, depth, height float64,
	pal mshwsPalette,
	niche *mshwsRect2D, // in wall local (u from -span/2..+span/2, v from panH..height)
	rng *mshwsRNG,
) {
	halfW := width * 0.5
	halfD := depth * 0.5
	wt := pal.wallThickness
	panH := pal.panHeight
	wallH := height - panH
	if wallH < 0.5 {
		wallH = 0.5
	}

	var span float64
	switch side {
	case "back":
		span = width
	case "left", "right":
		span = depth - wt
	}

	// Helper to place a box in wall-local coordinates:
	// u: along wall [-span/2, +span/2]
	// v: vertical [panH, height]
	// d: depth from interior face (d=0 is interior grout plane, d>0 protrudes into stall, d<0 recesses into wall)
	placeWallBox := func(sub *mshwsSubmesh, uC, vC, dC, uS, vS, dS float64) {
		switch side {
		case "back":
			inZ := -halfD + wt
			sub.addBox(uC, vC, inZ+dC, uS, vS, dS)
		case "left":
			inX := -halfW + wt
			zCenter := wt * 0.5
			sub.addBox(inX+dC, vC, zCenter+uC, dS, vS, uS)
		case "right":
			inX := halfW - wt
			zCenter := wt * 0.5
			sub.addBox(inX-dC, vC, zCenter+uC, dS, vS, uS)
		}
	}

	// Structural grout backing wall (carved around recessed niche if present).
	if niche == nil {
		placeWallBox(b.grout, 0, panH+wallH*0.5, -wt*0.5, span, wallH, wt)
	} else {
		nDepth := wt * 0.68
		backThick := wt - nDepth
		// Left of niche
		leftW := niche.u0 - (-span * 0.5)
		if leftW > 0.01 {
			placeWallBox(b.grout, -span*0.5+leftW*0.5, panH+wallH*0.5, -wt*0.5, leftW, wallH, wt)
		}
		// Right of niche
		rightW := span*0.5 - niche.u1
		if rightW > 0.01 {
			placeWallBox(b.grout, niche.u1+rightW*0.5, panH+wallH*0.5, -wt*0.5, rightW, wallH, wt)
		}
		// Below niche
		botH := niche.v0 - panH
		nW := niche.u1 - niche.u0
		if botH > 0.01 {
			placeWallBox(b.grout, (niche.u0+niche.u1)*0.5, panH+botH*0.5, -wt*0.5, nW, botH, wt)
		}
		// Above niche
		topH := height - niche.v1
		if topH > 0.01 {
			placeWallBox(b.grout, (niche.u0+niche.u1)*0.5, niche.v1+topH*0.5, -wt*0.5, nW, topH, wt)
		}
		// Thin backing behind the recessed niche cavity
		nH := niche.v1 - niche.v0
		placeWallBox(b.grout, (niche.u0+niche.u1)*0.5, (niche.v0+niche.v1)*0.5, -nDepth-backThick*0.5, nW, nH, backThick)

		// Recessed niche interior tiled backplate & perimeter mitered trim
		nUC := (niche.u0 + niche.u1) * 0.5
		nVC := (niche.v0 + niche.v1) * 0.5
		placeWallBox(b.tile, nUC, nVC, -nDepth+0.004, nW-0.012, nH-0.012, 0.008)
		trimT := 0.014
		// Niche bottom sill shelf (protruding slightly for drainage)
		placeWallBox(b.tile, nUC, niche.v0+trimT*0.5, -nDepth*0.5+0.008, nW+0.01, trimT, nDepth+0.018)
		// Niche top lintel
		placeWallBox(b.tile, nUC, niche.v1-trimT*0.5, -nDepth*0.5+0.004, nW+0.01, trimT, nDepth+0.01)
		// Niche left/right jambs
		placeWallBox(b.tile, niche.u0+trimT*0.5, nVC, -nDepth*0.5+0.004, trimT, nH, nDepth+0.01)
		placeWallBox(b.tile, niche.u1-trimT*0.5, nVC, -nDepth*0.5+0.004, trimT, nH, nDepth+0.01)
	}

	// Top cap trim rail & base waterproof cove bead.
	placeWallBox(b.grout, 0, height+0.01, -wt*0.5+0.005, span+0.008, 0.02, wt+0.012)
	placeWallBox(b.grout, 0, panH+0.008, 0.006, span-0.01, 0.016, 0.014)

	// 3D tile relief grid on the interior face.
	var cols, rows int
	var groutGap, tileThick float64
	if pal.isSubwayPattern {
		// Vintage running-bond subway tiles
		cols = int(math.Max(4, math.Round(span/0.20)))
		rows = int(math.Max(10, math.Round(wallH/0.11)))
		groutGap = 0.005
		tileThick = 0.009
	} else if pal.hasGlassDoor {
		// Modern large-format slate tiles
		cols = int(math.Max(2, math.Round(span/0.38)))
		rows = int(math.Max(5, math.Round(wallH/0.32)))
		groutGap = 0.006
		tileThick = 0.010
	} else {
		// Locker institutional square ceramic tiles
		cols = int(math.Max(5, math.Round(span/0.16)))
		rows = int(math.Max(10, math.Round(wallH/0.16)))
		groutGap = 0.006
		tileThick = 0.008
	}

	tileW := span / float64(cols)
	tileH := wallH / float64(rows)
	uStart := -span * 0.5

	for r := 0; r < rows; r++ {
		v0 := panH + float64(r)*tileH
		v1 := v0 + tileH
		rowOffset := 0.0
		extraCol := 0
		if pal.isSubwayPattern && r%2 == 1 {
			rowOffset = -tileW * 0.5
			extraCol = 1
		}
		for c := 0; c < cols+extraCol; c++ {
			u0 := math.Max(uStart, uStart+rowOffset+float64(c)*tileW)
			u1 := math.Min(uStart+span, uStart+rowOffset+float64(c+1)*tileW)
			if u1-u0 < groutGap*2.2 {
				continue
			}
			tu0 := u0 + groutGap*0.5
			tu1 := u1 - groutGap*0.5
			tv0 := v0 + groutGap*0.5
			tv1 := v1 - groutGap*0.5
			rect := mshwsRect2D{u0: tu0, u1: tu1, v0: tv0, v1: tv1}
			if niche != nil && mshwsRectOverlaps(rect, *niche) {
				continue
			}
			jitter := rng.rangeFloat(-0.0008, 0.0008)
			tDepth := tileThick + jitter
			placeWallBox(b.tile, (tu0+tu1)*0.5, (tv0+tv1)*0.5, tDepth*0.5, tu1-tu0, tv1-tv0, tDepth)
		}
	}

	// Vintage chair-rail bullnose molding band at mid-height.
	if pal.isSubwayPattern {
		railY := panH + wallH*0.56
		if niche == nil || railY < niche.v0-0.03 || railY > niche.v1+0.03 {
			placeWallBox(b.tile, 0, railY, 0.011, span-0.006, 0.032, 0.022)
		}
	}
}

// mshwsBuildBottle adds a cylindrical shampoo/conditioner bottle with tapered
// shoulder and pump or flip-cap nozzle.
func mshwsBuildBottle(sub, capSub *mshwsSubmesh, x, yBase, z, radius, bodyH float64, withPump bool) {
	p0 := mshwsVec3(x, yBase, z)
	p1 := mshwsVec3(x, yBase+bodyH, z)
	sub.addCylinder(p0, p1, radius, radius*0.98, 12, true, false)

	// Tapered shoulder
	p2 := mshwsVec3(x, yBase+bodyH+radius*0.65, z)
	sub.addCylinder(p1, p2, radius*0.98, radius*0.40, 12, false, true)

	// Cap / neck collar
	neckTop := yBase + bodyH + radius*0.65 + 0.018
	capSub.addCylinder(p2, mshwsVec3(x, neckTop, z), radius*0.42, radius*0.42, 10, false, true)

	if withPump {
		stemTop := neckTop + 0.020
		capSub.addCylinder(mshwsVec3(x, neckTop, z), mshwsVec3(x, stemTop, z), radius*0.16, radius*0.16, 8, false, true)
		capSub.addCylinder(mshwsVec3(x, stemTop-0.003, z), mshwsVec3(x, stemTop-0.003, z+radius*0.95), radius*0.14, radius*0.10, 8, true, true)
	}
}

// mshwsBuildSoapBar adds a ribbed soap dish and beveled bar of soap.
func mshwsBuildSoapBar(dishSub, soapSub *mshwsSubmesh, x, yBase, z float64) {
	dishSub.addBox(x, yBase+0.004, z, 0.095, 0.008, 0.068)
	soapSub.addBox(x, yBase+0.018, z, 0.078, 0.020, 0.050)
}

// mshwsBuildNicheBottles populates the recessed caddy niche with toiletries.
func mshwsBuildNicheBottles(b *mshwsBuckets, width, depth float64, pal mshwsPalette, niche mshwsRect2D) {
	halfD := depth * 0.5
	inZ := -halfD + pal.wallThickness
	nDepth := pal.wallThickness * 0.68
	bottleZ := inZ - nDepth*0.48
	shelfY := niche.v0 + 0.014
	uC := (niche.u0 + niche.u1) * 0.5
	nW := niche.u1 - niche.u0

	mshwsBuildBottle(b.bottle1, b.plumbing, uC-nW*0.28, shelfY, bottleZ, 0.026, 0.145, true)
	mshwsBuildBottle(b.bottle2, b.rubber, uC+nW*0.02, shelfY, bottleZ, 0.023, 0.120, false)
	mshwsBuildSoapBar(b.drain, b.bottle2, uC+nW*0.29, shelfY, bottleZ+0.004)
}

// mshwsBuildLockerCornerShelf builds a bolted stainless-steel triangular corner
// shelf with guard rail and toiletries for the institutional locker stall.
func mshwsBuildLockerCornerShelf(b *mshwsBuckets, width, depth, height float64, pal mshwsPalette) {
	halfW := width * 0.5
	halfD := depth * 0.5
	wt := pal.wallThickness
	cx := -halfW + wt + 0.012
	cz := -halfD + wt + 0.012
	shelfY := pal.panHeight + (height-pal.panHeight)*0.52
	arm := 0.22

	// Triangular shelf plate (top & bottom faces + front hypotenuse lip).
	t := 0.008
	pA := mshwsVec3(cx, shelfY, cz)
	pB := mshwsVec3(cx+arm, shelfY, cz)
	pC := mshwsVec3(cx, shelfY, cz+arm)
	pA0 := mshwsVec3(cx, shelfY-t, cz)
	pB0 := mshwsVec3(cx+arm, shelfY-t, cz)
	pC0 := mshwsVec3(cx, shelfY-t, cz+arm)

	b.drain.addTri(pA, pC, pB, mshwsVec2(0, 0), mshwsVec2(0, 1), mshwsVec2(1, 0))
	b.drain.addTri(pA0, pB0, pC0, mshwsVec2(0, 0), mshwsVec2(1, 0), mshwsVec2(0, 1))
	b.drain.addQuad(pC0, pB0, pB, pC, mshwsVec2(0, 0), mshwsVec2(1, 0), mshwsVec2(1, 0.1), mshwsVec2(0, 0.1))

	// Retaining guard rail along the diagonal front edge.
	railH := 0.032
	b.drain.addCylinder(mshwsVec3(cx+arm-0.012, shelfY+railH, cz+0.012), mshwsVec3(cx+0.012, shelfY+railH, cz+arm-0.012), 0.005, 0.005, 8, true, true)
	b.drain.addCylinder(mshwsVec3(cx+arm-0.012, shelfY, cz+0.012), mshwsVec3(cx+arm-0.012, shelfY+railH, cz+0.012), 0.005, 0.005, 8, true, true)
	b.drain.addCylinder(mshwsVec3(cx+0.012, shelfY, cz+arm-0.012), mshwsVec3(cx+0.012, shelfY+railH, cz+arm-0.012), 0.005, 0.005, 8, true, true)

	// Under-shelf wall mounting brackets.
	b.drain.addBox(cx+0.055, shelfY-0.026, cz+0.008, 0.09, 0.044, 0.014)
	b.drain.addBox(cx+0.008, shelfY-0.026, cz+0.055, 0.014, 0.044, 0.09)

	// Utilitarian squeeze bottles & soap on shelf.
	mshwsBuildBottle(b.bottle1, b.rubber, cx+0.055, shelfY, cz+0.055, 0.022, 0.125, false)
	mshwsBuildBottle(b.bottle2, b.rubber, cx+0.115, shelfY, cz+0.048, 0.020, 0.105, false)
	mshwsBuildSoapBar(b.drain, b.bottle2, cx+0.055, shelfY, cz+0.130)
}

// ============================================================================
// Plumbing Fixtures (Style-Specific)
// ============================================================================

// mshwsBuildModernPlumbing builds the concealed thermostatic mixer, wide
// rainfall showerhead on wall arm, and secondary slide-bar handheld wand.
func mshwsBuildModernPlumbing(b *mshwsBuckets, width, depth, height float64, pal mshwsPalette) {
	halfW := width * 0.5
	wallX := -halfW + pal.wallThickness + 0.010
	panH := pal.panHeight
	midZ := 0.0

	// Rectangular flush thermostatic mixing plate with dual knurled dials.
	valveY := panH + 1.02
	b.plumbing.addBox(wallX+0.007, valveY, midZ, 0.014, 0.22, 0.11)
	// Upper flow diverter dial
	b.plumbing.addCylinder(mshwsVec3(wallX+0.014, valveY+0.052, midZ), mshwsVec3(wallX+0.058, valveY+0.052, midZ), 0.022, 0.022, 16, false, true)
	b.plumbing.addBox(wallX+0.046, valveY+0.052, midZ+0.024, 0.012, 0.010, 0.024)
	// Lower temperature dial with rubber grip ring
	b.plumbing.addCylinder(mshwsVec3(wallX+0.014, valveY-0.052, midZ), mshwsVec3(wallX+0.058, valveY-0.052, midZ), 0.024, 0.024, 16, false, true)
	b.rubber.addTorusRing(mshwsVec3(wallX+0.040, valveY-0.052, midZ), mshwsVec3(1, 0, 0), 0.024, 0.003, 16, 6)

	// Overhead rainfall shower arm extending out from upper left wall.
	armY := height - 0.16
	armReach := math.Min(width*0.36, 0.42)
	b.plumbing.addBox(wallX+0.008, armY, midZ, 0.016, 0.068, 0.068)
	b.plumbing.addCylinder(mshwsVec3(wallX+0.012, armY, midZ), mshwsVec3(wallX+armReach, armY, midZ), 0.012, 0.012, 12, false, true)
	// Vertical drop stem to rainfall head
	headY := armY - 0.055
	b.plumbing.addCylinder(mshwsVec3(wallX+armReach, armY, midZ), mshwsVec3(wallX+armReach, headY+0.012, midZ), 0.012, 0.016, 12, true, true)

	// Wide square ultra-slim rainfall showerhead with rubber spray nozzles.
	headSize := 0.25
	b.plumbing.addBox(wallX+armReach, headY, midZ, headSize, 0.014, headSize)
	b.drain.addBox(wallX+armReach, headY-0.008, midZ, headSize-0.024, 0.004, headSize-0.024)
	for ix := -2; ix <= 2; ix++ {
		for iz := -2; iz <= 2; iz++ {
			nx := wallX + armReach + float64(ix)*0.042
			nz := midZ + float64(iz)*0.042
			b.rubber.addCylinder(mshwsVec3(nx, headY-0.010, nz), mshwsVec3(nx, headY-0.016, nz), 0.0032, 0.0022, 6, false, true)
		}
	}

	// Secondary slide bar with handheld wand & looped flexible hose.
	barZ := midZ + 0.18
	barBot := panH + 0.88
	barTop := panH + 1.56
	b.plumbing.addCylinder(mshwsVec3(wallX+0.045, barBot, barZ), mshwsVec3(wallX+0.045, barTop, barZ), 0.010, 0.010, 10, true, true)
	b.plumbing.addCylinder(mshwsVec3(wallX, barBot+0.02, barZ), mshwsVec3(wallX+0.048, barBot+0.02, barZ), 0.014, 0.012, 10, true, true)
	b.plumbing.addCylinder(mshwsVec3(wallX, barTop-0.02, barZ), mshwsVec3(wallX+0.048, barTop-0.02, barZ), 0.014, 0.012, 10, true, true)

	// Handheld wand resting in slider cradle.
	cradleY := panH + 1.34
	b.plumbing.addBox(wallX+0.056, cradleY, barZ, 0.036, 0.042, 0.032)
	b.plumbing.addCylinder(mshwsVec3(wallX+0.068, cradleY-0.06, barZ), mshwsVec3(wallX+0.095, cradleY+0.12, barZ), 0.011, 0.014, 10, true, true)
	b.plumbing.addCylinder(mshwsVec3(wallX+0.095, cradleY+0.12, barZ), mshwsVec3(wallX+0.118, cradleY+0.15, barZ), 0.014, 0.038, 12, false, true)
	b.rubber.addCylinder(mshwsVec3(wallX+0.116, cradleY+0.148, barZ), mshwsVec3(wallX+0.121, cradleY+0.154, barZ), 0.032, 0.032, 12, false, true)

	// Looped chrome shower hose from wall outlet to wand base.
	hosePts := []math3d.Vec3{
		mshwsVec3(wallX+0.016, valveY-0.14, barZ-0.04),
		mshwsVec3(wallX+0.055, valveY-0.24, barZ-0.02),
		mshwsVec3(wallX+0.072, valveY-0.36, barZ+0.02),
		mshwsVec3(wallX+0.078, valveY-0.24, barZ+0.03),
		mshwsVec3(wallX+0.072, cradleY-0.06, barZ),
	}
	b.drain.addPipePath(hosePts, 0.007, 8, true, true)
}

// mshwsBuildLockerPlumbing builds the exposed galvanized steel riser pipe,
// pipe-clamp brackets, institutional push-button mixing valve, and angled
// vandal-resistant cone showerhead on the rear wall.
func mshwsBuildLockerPlumbing(b *mshwsBuckets, width, depth, height float64, pal mshwsPalette) {
	halfD := depth * 0.5
	wallZ := -halfD + pal.wallThickness + 0.010
	panH := pal.panHeight
	pipeZ := wallZ + 0.036

	// Exposed galvanized vertical riser pipe from pan curb up to head height.
	riserBot := panH + 0.02
	riserTop := height - 0.24
	b.plumbing.addCylinder(mshwsVec3(0, riserBot, pipeZ), mshwsVec3(0, riserTop, pipeZ), 0.014, 0.014, 12, true, true)
	// Base flange at pan junction
	b.plumbing.addCylinder(mshwsVec3(0, riserBot-0.01, pipeZ), mshwsVec3(0, riserBot+0.018, pipeZ), 0.028, 0.024, 12, true, true)

	// Pipe clamp brackets bolted to the rear tiled wall.
	for _, yFrac := range []float64{0.22, 0.55, 0.82} {
		by := panH + (height-panH)*yFrac
		b.plumbing.addBox(0, by, wallZ+0.018, 0.082, 0.026, 0.038)
		b.drain.addCylinder(mshwsVec3(-0.028, by, wallZ+0.002), mshwsVec3(-0.028, by, wallZ+0.040), 0.005, 0.005, 8, true, true)
		b.drain.addCylinder(mshwsVec3(0.028, by, wallZ+0.002), mshwsVec3(0.028, by, wallZ+0.040), 0.005, 0.005, 8, true, true)
	}

	// Institutional push-button mixing valve & escutcheon plate.
	valveY := panH + 1.06
	b.plumbing.addCylinder(mshwsVec3(0, valveY, wallZ+0.002), mshwsVec3(0, valveY, wallZ+0.022), 0.068, 0.062, 18, false, true)
	b.plumbing.addCylinder(mshwsVec3(0, valveY, wallZ+0.020), mshwsVec3(0, valveY, wallZ+0.064), 0.028, 0.026, 14, false, true)
	// Push-button actuator cap
	b.drain.addCylinder(mshwsVec3(0, valveY, wallZ+0.062), mshwsVec3(0, valveY, wallZ+0.082), 0.020, 0.018, 14, false, true)
	b.rubber.addTorusRing(mshwsVec3(0, valveY, wallZ+0.062), mshwsVec3(0, 0, 1), 0.022, 0.003, 14, 6)

	// Top elbow fitting & angled institutional cone showerhead.
	b.plumbing.addCylinder(mshwsVec3(0, riserTop, wallZ+0.004), mshwsVec3(0, riserTop, pipeZ+0.075), 0.020, 0.016, 12, true, true)
	// Ball-joint collar and flared cone nozzle
	headStart := mshwsVec3(0, riserTop, pipeZ+0.072)
	headMid := mshwsVec3(0, riserTop-0.024, pipeZ+0.105)
	headEnd := mshwsVec3(0, riserTop-0.068, pipeZ+0.148)
	b.plumbing.addCylinder(headStart, headMid, 0.018, 0.022, 12, true, true)
	b.plumbing.addCylinder(headMid, headEnd, 0.022, 0.056, 16, false, true)
	b.rubber.addCylinder(
		mshwsVec3(0, riserTop-0.066, pipeZ+0.146),
		mshwsVec3(0, riserTop-0.072, pipeZ+0.152),
		0.046, 0.046, 16, false, true,
	)
}

// mshwsBuildVintagePlumbing builds exposed polished brass hot/cold supply
// risers, classic cross-handle taps, a tall gooseneck riser pipe with stay rod,
// and a large sunflower brass showerhead.
func mshwsBuildVintagePlumbing(b *mshwsBuckets, width, depth, height float64, pal mshwsPalette) {
	halfW := width * 0.5
	wallX := -halfW + pal.wallThickness + 0.010
	panH := pal.panHeight
	midZ := 0.0
	pipeX := wallX + 0.042

	// Exposed twin hot/cold supply lines entering bridge mixer at waist height.
	valveY := panH + 0.98
	tapSep := 0.095
	for _, zOff := range []float64{-tapSep, tapSep} {
		// Wall flange escutcheon
		b.plumbing.addCylinder(mshwsVec3(wallX, valveY, midZ+zOff), mshwsVec3(wallX+0.016, valveY, midZ+zOff), 0.032, 0.026, 14, false, true)
		// Horizontal supply stub
		b.plumbing.addCylinder(mshwsVec3(wallX+0.014, valveY, midZ+zOff), mshwsVec3(pipeX+0.028, valveY, midZ+zOff), 0.013, 0.013, 12, false, true)
		// Valve bonnet
		b.plumbing.addCylinder(mshwsVec3(pipeX+0.024, valveY, midZ+zOff), mshwsVec3(pipeX+0.058, valveY, midZ+zOff), 0.016, 0.012, 12, false, true)
		// Classic four-spoke brass cross handle
		hx := pipeX + 0.064
		b.plumbing.addCylinder(mshwsVec3(hx, valveY-0.042, midZ+zOff), mshwsVec3(hx, valveY+0.042, midZ+zOff), 0.006, 0.006, 8, true, true)
		b.plumbing.addCylinder(mshwsVec3(hx, valveY, midZ+zOff-0.042), mshwsVec3(hx, valveY, midZ+zOff+0.042), 0.006, 0.006, 8, true, true)
		// Porcelain H/C index cap at center of cross handle
		b.pan.addCylinder(mshwsVec3(hx+0.004, valveY, midZ+zOff), mshwsVec3(hx+0.013, valveY, midZ+zOff), 0.011, 0.010, 12, false, true)
	}

	// Horizontal brass bridge manifold connecting hot & cold valves.
	b.plumbing.addCylinder(mshwsVec3(pipeX, valveY, midZ-tapSep), mshwsVec3(pipeX, valveY, midZ+tapSep), 0.014, 0.014, 12, true, true)
	// Central tee union
	b.plumbing.addCylinder(mshwsVec3(pipeX, valveY-0.024, midZ), mshwsVec3(pipeX, valveY+0.032, midZ), 0.020, 0.020, 14, true, true)

	// Tall exposed polished brass riser pipe curving into a gooseneck overhead.
	gooseStartY := height - 0.24
	goosePeakY := height - 0.06
	headX := pipeX + math.Min(width*0.34, 0.34)

	b.plumbing.addCylinder(mshwsVec3(pipeX, valveY+0.028, midZ), mshwsVec3(pipeX, gooseStartY, midZ), 0.012, 0.012, 12, true, true)

	// Wall stay bracket bracing the tall riser pipe.
	stayY := panH + (height-panH)*0.76
	b.plumbing.addCylinder(mshwsVec3(wallX, stayY, midZ), mshwsVec3(pipeX+0.012, stayY, midZ), 0.008, 0.008, 10, true, true)
	b.plumbing.addCylinder(mshwsVec3(wallX, stayY, midZ), mshwsVec3(wallX+0.012, stayY, midZ), 0.024, 0.022, 12, false, true)

	// Curved gooseneck arch from riser top to sunflower head.
	archSegs := 10
	archPts := make([]math3d.Vec3, 0, archSegs+1)
	archRad := (headX - pipeX) * 0.5
	archCX := pipeX + archRad
	archCY := gooseStartY
	archRY := goosePeakY - gooseStartY
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi - math.Pi*float64(i)/float64(archSegs)
		px := archCX + archRad*math.Cos(ang)
		py := archCY + archRY*math.Sin(ang)
		archPts = append(archPts, mshwsVec3(px, py, midZ))
	}
	b.plumbing.addPipePath(archPts, 0.011, 10, true, true)

	// Large flared sunflower brass showerhead.
	bellTop := mshwsVec3(headX, gooseStartY, midZ)
	bellMid := mshwsVec3(headX, gooseStartY-0.042, midZ)
	bellBot := mshwsVec3(headX, gooseStartY-0.072, midZ)
	b.plumbing.addCylinder(bellTop, bellMid, 0.016, 0.036, 16, true, false)
	b.plumbing.addCylinder(bellMid, bellBot, 0.036, 0.115, 20, false, true)
	// Decorative beaded rim around sunflower spray face
	b.plumbing.addTorusRing(bellBot, mshwsVec3(0, 1, 0), 0.115, 0.008, 20, 8)
	// Inner spray face plate & concentric nozzle ring
	b.drain.addCylinder(mshwsVec3(headX, gooseStartY-0.070, midZ), mshwsVec3(headX, gooseStartY-0.076, midZ), 0.102, 0.102, 18, false, true)
	for i := 0; i < 12; i++ {
		ang := 2 * math.Pi * float64(i) / 12.0
		nx := headX + 0.072*math.Cos(ang)
		nz := midZ + 0.072*math.Sin(ang)
		b.rubber.addCylinder(mshwsVec3(nx, gooseStartY-0.076, nz), mshwsVec3(nx, gooseStartY-0.082, nz), 0.003, 0.002, 6, false, true)
	}
}

// ============================================================================
// Glass Door & Pleated Curtain Enclosures (Modulated by -open)
// ============================================================================

// mshwsBuildModernGlassEnclosure builds the frameless tempered-glass right
// return panel, front fixed sidelight, top chrome stabilizer bar, and hinged
// swinging glass door with tubular pull handle rotated by openAmt.
func mshwsBuildModernGlassEnclosure(b *mshwsBuckets, width, depth, height, openAmt float64, pal mshwsPalette) {
	halfW := width * 0.5
	halfD := depth * 0.5
	panH := pal.panHeight
	curbW := pal.panCurbWidth
	wt := pal.wallThickness

	glassH := height - panH - 0.06
	if glassH < 1.2 {
		glassH = 1.2
	}
	glassCY := panH + glassH*0.5 + 0.006
	glassT := 0.010

	// Right frameless glass return wall centered on right curb.
	rightX := halfW - curbW*0.5
	rightZ0 := -halfD + wt
	rightZ1 := halfD - curbW*0.5
	rightSpan := rightZ1 - rightZ0
	rightCZ := (rightZ0 + rightZ1) * 0.5
	b.glass.addBox(rightX, glassCY, rightCZ, glassT, glassH, rightSpan)

	// Brushed-chrome U-channel floor & back-wall mounting tracks for right glass.
	b.plumbing.addBox(rightX, panH+0.012, rightCZ, 0.022, 0.024, rightSpan+0.01)
	b.plumbing.addBox(rightX, glassCY, rightZ0+0.010, 0.022, glassH, 0.020)

	// Front glass opening spans from left tiled wall interior to right glass panel.
	frontZ := halfD - curbW*0.5
	leftX := -halfW + wt + 0.010
	openingSpan := rightX - leftX
	doorRatio := 0.62
	doorW := openingSpan * doorRatio
	fixedW := openingSpan - doorW

	// Right fixed front sidelight glass panel.
	if fixedW > 0.08 {
		fixedCX := rightX - fixedW*0.5
		b.glass.addBox(fixedCX, glassCY, frontZ, fixedW-0.006, glassH, glassT)
		// Bottom U-channel & corner 90-degree glass clamps
		b.plumbing.addBox(fixedCX, panH+0.012, frontZ, fixedW, 0.024, 0.022)
		for _, cy := range []float64{panH + 0.34, panH + glassH - 0.28} {
			b.plumbing.addBox(rightX-0.012, cy, frontZ-0.012, 0.044, 0.052, 0.044)
		}
	}

	// Top horizontal brushed-chrome stabilizer header bar across full opening.
	headerY := panH + glassH + 0.012
	b.plumbing.addBox((leftX+rightX)*0.5, headerY, frontZ, openingSpan+0.02, 0.026, 0.028)
	// Corner return stabilizer brace to back wall
	b.plumbing.addBox(rightX, headerY, rightCZ, 0.026, 0.026, rightSpan+0.02)

	// Hinged swinging tempered-glass door on the left side.
	// Pivots outward (+Z) around (hingeX, frontZ) by angle = openAmt * 82 deg.
	hingeX := leftX + 0.006
	swingAngle := -openAmt * (82.0 * math.Pi / 180.0)
	doorGlassW := doorW - 0.016
	doorCX := hingeX + doorGlassW*0.5 + 0.004

	// Door glass panel
	b.glass.addRotatedBox(doorCX, glassCY+0.004, frontZ, doorGlassW, glassH-0.016, glassT, swingAngle, hingeX, frontZ)
	// Bottom rubber water sweep & latch-side magnetic gasket seal
	b.rubber.addRotatedBox(doorCX, panH+0.010, frontZ, doorGlassW, 0.018, 0.016, swingAngle, hingeX, frontZ)
	b.rubber.addRotatedBox(hingeX+doorGlassW+0.006, glassCY+0.004, frontZ, 0.010, glassH-0.016, 0.014, swingAngle, hingeX, frontZ)

	// Two wall-to-glass chrome hinges along the left jamb.
	for _, hy := range []float64{panH + 0.32, panH + glassH - 0.30} {
		// Wall plate
		b.plumbing.addBox(leftX-0.004, hy, frontZ, 0.016, 0.072, 0.048)
		// Rotating glass clamp leaf
		b.plumbing.addRotatedBox(hingeX+0.024, hy, frontZ, 0.048, 0.064, 0.028, swingAngle, hingeX, frontZ)
	}

	// Tubular C-shaped chrome pull handle (both exterior and interior sides).
	handleX := hingeX + doorGlassW - 0.068
	handleY := panH + glassH*0.48
	handleH := 0.24
	for _, zSide := range []float64{-1.0, 1.0} {
		// Vertical grip bar
		b.plumbing.addRotatedBox(handleX, handleY, frontZ+zSide*0.046, 0.016, handleH, 0.016, swingAngle, hingeX, frontZ)
		// Top & bottom standoffs
		b.plumbing.addRotatedBox(handleX, handleY+handleH*0.42, frontZ+zSide*0.024, 0.016, 0.016, 0.042, swingAngle, hingeX, frontZ)
		b.plumbing.addRotatedBox(handleX, handleY-handleH*0.42, frontZ+zSide*0.024, 0.016, 0.016, 0.042, swingAngle, hingeX, frontZ)
	}
}

// mshwsBuildPleatedCurtain builds a curtain rod, sliding curtain rings, and a
// double-sided pleated waterproof shower curtain modulated by openAmt.
func mshwsBuildPleatedCurtain(
	b *mshwsBuckets,
	width, depth, height, openAmt float64,
	pal mshwsPalette,
	isVintage bool,
) {
	halfW := width * 0.5
	halfD := depth * 0.5
	panH := pal.panHeight
	wt := pal.wallThickness

	rodY := height - 0.14
	frontZ := halfD - pal.panCurbWidth*0.5
	xStart := -halfW + wt + 0.015
	xEnd := halfW - wt - 0.015
	if isVintage {
		xEnd = halfW - pal.panCurbWidth*0.5
	}

	// Main front curtain rod & flanged wall mounts.
	b.plumbing.addCylinder(mshwsVec3(xStart-0.015, rodY, frontZ), mshwsVec3(xEnd+0.015, rodY, frontZ), 0.012, 0.012, 12, true, true)
	b.plumbing.addCylinder(mshwsVec3(xStart-0.018, rodY, frontZ), mshwsVec3(xStart+0.004, rodY, frontZ), 0.028, 0.022, 12, true, true)

	if isVintage {
		// Vintage L-shaped corner curtain rod returning to the back wall + ceiling stay rod.
		backZ := -halfD + wt
		b.plumbing.addCylinder(mshwsVec3(xEnd, rodY, frontZ), mshwsVec3(xEnd, rodY, backZ), 0.012, 0.012, 12, true, true)
		b.plumbing.addCylinder(mshwsVec3(xEnd, rodY, backZ), mshwsVec3(xEnd, rodY, backZ+0.022), 0.028, 0.022, 12, true, true)
		// Corner brass elbow finial & vertical ceiling brace rod
		b.plumbing.addCylinder(mshwsVec3(xEnd, rodY-0.016, frontZ), mshwsVec3(xEnd, rodY+0.016, frontZ), 0.018, 0.018, 12, true, true)
		b.plumbing.addCylinder(mshwsVec3(xEnd, rodY, frontZ), mshwsVec3(xEnd, height+0.04, frontZ), 0.008, 0.008, 10, true, true)
		// Vintage corner return panel curtain along right side (stays fixed while front curtain opens)
		mshwsAddCurtainSheet(
			b.curtain,
			mshwsVec3(xEnd, rodY-0.038, backZ+0.03),
			mshwsVec3(xEnd, rodY-0.038, frontZ-0.02),
			panH+0.025,
			12, 10, 0.026,
		)
	} else {
		// Right wall flange for 3-wall locker stall
		b.plumbing.addCylinder(mshwsVec3(xEnd-0.004, rodY, frontZ), mshwsVec3(xEnd+0.018, rodY, frontZ), 0.022, 0.028, 12, true, true)
	}

	// Front curtain modulated by openAmt:
	// open=0.0 spans full opening; open=1.0 pulls back toward xStart (26% compressed width).
	fullSpan := xEnd - xStart
	activeSpan := fullSpan * (1.0 - 0.74*openAmt)
	if activeSpan < 0.14 {
		activeSpan = 0.14
	}
	curtainEndX := xStart + activeSpan

	// Pleat amplitude increases slightly as the curtain bunches up.
	pleatAmp := 0.024 + 0.022*openAmt
	pleatWaves := 7
	if isVintage {
		pleatWaves = 9
		pleatAmp = 0.028 + 0.024*openAmt
	}

	curtainTopY := rodY - 0.038
	curtainBotY := panH + 0.025
	mshwsAddCurtainSheet(
		b.curtain,
		mshwsVec3(xStart+0.01, curtainTopY, frontZ),
		mshwsVec3(curtainEndX, curtainTopY, frontZ),
		curtainBotY,
		pleatWaves, 12, pleatAmp,
	)

	// Sliding curtain rings / grommets distributed along active span.
	numRings := pleatWaves + 1
	for i := 0; i < numRings; i++ {
		t := float64(i) / float64(numRings-1)
		rx := (xStart + 0.01) + t*(curtainEndX-(xStart+0.01))
		b.plumbing.addTorusRing(mshwsVec3(rx, rodY-0.010, frontZ), mshwsVec3(1, 0, 0), 0.020, 0.0032, 12, 6)
	}
}

// mshwsAddCurtainSheet generates a thickened pleated cloth sheet hanging from
// topStart..topEnd down to botY with sinusoidal pleats perpendicular to the
// curtain span.
func mshwsAddCurtainSheet(
	sub *mshwsSubmesh,
	topStart, topEnd math3d.Vec3,
	botY float64,
	pleatWaves, vSegs int,
	pleatAmp float64,
) {
	spanVec := mshwsSub3(topEnd, topStart)
	spanLen := math.Sqrt(float64(spanVec.X)*float64(spanVec.X) + float64(spanVec.Z)*float64(spanVec.Z))
	if spanLen < 1e-4 {
		return
	}
	dirX := float64(spanVec.X) / spanLen
	dirZ := float64(spanVec.Z) / spanLen
	// Outward perpendicular in XZ plane
	perpX := -dirZ
	perpZ := dirX

	uSegs := pleatWaves * 6
	if uSegs < 18 {
		uSegs = 18
	}
	if vSegs < 4 {
		vSegs = 4
	}
	topY := float64(topStart.Y)
	curtainH := topY - botY
	if curtainH < 0.2 {
		return
	}

	grid := make([][]math3d.Vec3, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		vf := float64(j) / float64(vSegs) // 0 at top, 1 at bottom
		y := topY - vf*curtainH
		// Pleats flare slightly wider toward the bottom hem
		amp := pleatAmp * (0.65 + 0.45*vf)
		row := make([]math3d.Vec3, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			uf := float64(i) / float64(uSegs)
			bx := float64(topStart.X) + uf*float64(spanVec.X)
			bz := float64(topStart.Z) + uf*float64(spanVec.Z)
			wave := math.Sin(uf * float64(pleatWaves) * 2 * math.Pi)
			// Subtle gentle bottom billow
			billow := 0.012 * math.Sin(vf*math.Pi)
			off := wave*amp + billow
			row[i] = mshwsVec3(bx+perpX*off, y, bz+perpZ*off)
		}
		grid[j] = row
	}

	for j := 0; j < vSegs; j++ {
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		for i := 0; i < uSegs; i++ {
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			sub.addQuad(
				grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i],
				mshwsVec2(u0, v0), mshwsVec2(u1, v0), mshwsVec2(u1, v1), mshwsVec2(u0, v1),
			)
		}
	}
}

// ============================================================================
// Scene Assembly, Grounding & GLB Export
// ============================================================================

func mshwsGroundAll(subs []*mshwsSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func mshwsBuildScene(opts mshwsOptions) (*scenemodel.Built, mshwsResult, error) {
	width, depth, height := mshwsResolveDimensions(opts)
	rng := mshwsNewRNG(opts.seed)
	pal := mshwsBuildPalette(opts.style, rng)
	b := mshwsNewBuckets()

	// 1. Grounded waterproof receptor pan with central slotted drain grate.
	mshwsBuildReceptorPan(b, width, depth, pal)

	// 2. Tiled enclosure walls & recessed caddy niche (or locker corner shelf).
	var rearNiche *mshwsRect2D
	if opts.style == "modern" || opts.style == "vintage" {
		nW := math.Min(width*0.42, 0.44)
		nH := 0.30
		nBot := pal.panHeight + (height-pal.panHeight)*0.48
		rearNiche = &mshwsRect2D{
			u0: -nW * 0.5,
			u1: nW * 0.5,
			v0: nBot,
			v1: nBot + nH,
		}
	}

	mshwsBuildTiledWall(b, "back", width, depth, height, pal, rearNiche, rng)
	mshwsBuildTiledWall(b, "left", width, depth, height, pal, nil, rng)
	if pal.hasRightWall {
		mshwsBuildTiledWall(b, "right", width, depth, height, pal, nil, rng)
	}

	if rearNiche != nil {
		mshwsBuildNicheBottles(b, width, depth, pal, *rearNiche)
	} else {
		mshwsBuildLockerCornerShelf(b, width, depth, height, pal)
	}

	// 3. Style-specific plumbing, mixing valve & overhead showerhead.
	switch opts.style {
	case "locker":
		mshwsBuildLockerPlumbing(b, width, depth, height, pal)
	case "vintage":
		mshwsBuildVintagePlumbing(b, width, depth, height, pal)
	default:
		mshwsBuildModernPlumbing(b, width, depth, height, pal)
	}

	// 4. Door / curtain enclosure modulated by -open.
	if pal.hasGlassDoor {
		mshwsBuildModernGlassEnclosure(b, width, depth, height, opts.open, pal)
	} else {
		mshwsBuildPleatedCurtain(b, width, depth, height, opts.open, pal, opts.style == "vintage")
	}

	// 5. Ensure exact grounding at y = 0.
	mshwsGroundAll(mshwsAllSubmeshes(b))

	type mshwsMatEntry struct {
		sub *mshwsSubmesh
		mat scenemodel.Material
	}

	entries := []mshwsMatEntry{
		{
			sub: b.pan,
			mat: scenemodel.Material{
				Name:      "receptor_pan",
				BaseColor: math3d.Vec4{X: float32(pal.panColor[0]), Y: float32(pal.panColor[1]), Z: float32(pal.panColor[2]), W: 1},
				Roughness: float32(pal.panRough),
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.tile,
			mat: scenemodel.Material{
				Name:      "wall_tile",
				BaseColor: math3d.Vec4{X: float32(pal.tileColor[0]), Y: float32(pal.tileColor[1]), Z: float32(pal.tileColor[2]), W: 1},
				Roughness: float32(pal.tileRough),
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.grout,
			mat: scenemodel.Material{
				Name:      "grout_trim",
				BaseColor: math3d.Vec4{X: float32(pal.groutColor[0]), Y: float32(pal.groutColor[1]), Z: float32(pal.groutColor[2]), W: 1},
				Roughness: float32(pal.groutRough),
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.plumbing,
			mat: scenemodel.Material{
				Name:      "plumbing_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metalColor[0]), Y: float32(pal.metalColor[1]), Z: float32(pal.metalColor[2]), W: 1},
				Roughness: float32(pal.metalRough),
				Metallic:  float32(pal.metalMetallic),
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.drain,
			mat: scenemodel.Material{
				Name:      "drain_chrome",
				BaseColor: math3d.Vec4{X: float32(pal.drainColor[0]), Y: float32(pal.drainColor[1]), Z: float32(pal.drainColor[2]), W: 1},
				Roughness: float32(pal.drainRough),
				Metallic:  0.92,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        "tempered_glass",
				BaseColor:   math3d.Vec4{X: float32(pal.glassColor[0]), Y: float32(pal.glassColor[1]), Z: float32(pal.glassColor[2]), W: float32(pal.glassColor[3])},
				Roughness:   0.06,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.curtain,
			mat: scenemodel.Material{
				Name:        "shower_curtain",
				BaseColor:   math3d.Vec4{X: float32(pal.curtainColor[0]), Y: float32(pal.curtainColor[1]), Z: float32(pal.curtainColor[2]), W: 1},
				Roughness:   float32(pal.curtainRough),
				Metallic:    0.0,
				AlphaMode:   render3d.AlphaOpaque,
				DoubleSided: true,
			},
		},
		{
			sub: b.bottle1,
			mat: scenemodel.Material{
				Name:      "bottle_primary",
				BaseColor: math3d.Vec4{X: float32(pal.bottle1Color[0]), Y: float32(pal.bottle1Color[1]), Z: float32(pal.bottle1Color[2]), W: 1},
				Roughness: 0.34,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.bottle2,
			mat: scenemodel.Material{
				Name:      "bottle_secondary",
				BaseColor: math3d.Vec4{X: float32(pal.bottle2Color[0]), Y: float32(pal.bottle2Color[1]), Z: float32(pal.bottle2Color[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.rubber,
			mat: scenemodel.Material{
				Name:      "rubber_seal",
				BaseColor: math3d.Vec4{X: float32(pal.rubberColor[0]), Y: float32(pal.rubberColor[1]), Z: float32(pal.rubberColor[2]), W: 1},
				Roughness: 0.85,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shower_stall")
	if err := root.AddChild(node); err != nil {
		return nil, mshwsResult{}, fmt.Errorf("gen mesh showerstall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shower_stall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shower_stall",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mshwsResult{
		Style:     opts.style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Open:      opts.open,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mshwsCleanVec3(bMin),
		BoundsMax: mshwsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mshwsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mshwsWriteGLB(outPath string, opts mshwsOptions) (mshwsResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshwsResult{}, errors.New("gen mesh showerstall: output path is required")
	}
	built, rep, err := mshwsBuildScene(opts)
	if err != nil {
		return mshwsResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshwsResult{}, fmt.Errorf("gen mesh showerstall: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshwsResult{}, fmt.Errorf("gen mesh showerstall: mkdir: %w", err)
	}
	if err := mshwsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshwsResult{}, fmt.Errorf("gen mesh showerstall: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mshwsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshowerstall-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
