package meshtr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtrlsStyleArch     = "arch"
	mtrlsStyleVineyard = "vineyard"
	mtrlsStyleWall     = "wall"

	mtrlsDefaultStyle = mtrlsStyleArch
	mtrlsDefaultVines = true
	mtrlsDefaultSeed  = int64(1)

	mtrlsMinWidth  = 0.4
	mtrlsMaxWidth  = 20.0
	mtrlsMinDepth  = 0.2
	mtrlsMaxDepth  = 10.0
	mtrlsMinHeight = 0.8
	mtrlsMaxHeight = 12.0
)

var MeshtrellisCommand = &clikit.Command{
	Name:    "meshtrellis",
	Summary: "Generate procedural garden rose-vine trellis arch, vineyard grape trellis row, and cedar planter wall trellis GLBs",
	Define:  mtrlsDefine,
}

type mtrlsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Vines  bool
	Seed   int64
}

type mtrlsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Vines     bool       `json:"vines"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrlsResult struct {
	clikit.Result
	mtrlsReport
}

func mtrlsStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mtrlsStyleVineyard:
		return 4.0, 0.70, 1.85
	case mtrlsStyleWall:
		return 1.6, 0.55, 2.10
	default: // arch
		return 1.8, 0.90, 2.50
	}
}

func mtrlsValidStyle(style string) bool {
	switch style {
	case mtrlsStyleArch, mtrlsStyleVineyard, mtrlsStyleWall:
		return true
	default:
		return false
	}
}

func mtrlsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		vines   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtrlsDefaultStyle, "trellis `style`: arch, vineyard, or wall")
	fs.Float64Var(&width, "width", 0, "overall trellis `width` in meters (0 uses style default; 0.4..20.0)")
	fs.Float64Var(&depth, "depth", 0, "overall trellis `depth` in meters (0 uses style default; 0.2..10.0)")
	fs.Float64Var(&height, "height", 0, "overall trellis `height` in meters (0 uses style default; 0.8..12.0)")
	fs.BoolVar(&vines, "vines", mtrlsDefaultVines, "include climbing woody vines, foliage clusters, and roses or grape clusters")
	fs.Int64Var(&seed, "seed", mtrlsDefaultSeed, "deterministic PRNG `seed` for vine, leaf, and bloom variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trellis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trellis needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtrlsValidStyle(style) {
			return clikit.Usagef("-style must be arch, vineyard, or wall, got %q", style)
		}

		if !mtrlsIsFinite(width) || (width != 0 && (width < mtrlsMinWidth || width > mtrlsMaxWidth)) {
			return clikit.Usagef("-width must be 0 (style default) or in [%.1f, %.1f], got %v", mtrlsMinWidth, mtrlsMaxWidth, width)
		}
		if !mtrlsIsFinite(depth) || (depth != 0 && (depth < mtrlsMinDepth || depth > mtrlsMaxDepth)) {
			return clikit.Usagef("-depth must be 0 (style default) or in [%.1f, %.1f], got %v", mtrlsMinDepth, mtrlsMaxDepth, depth)
		}
		if !mtrlsIsFinite(height) || (height != 0 && (height < mtrlsMinHeight || height > mtrlsMaxHeight)) {
			return clikit.Usagef("-height must be 0 (style default) or in [%.1f, %.1f], got %v", mtrlsMinHeight, mtrlsMaxHeight, height)
		}

		opts := mtrlsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Vines:  vines,
			Seed:   seed,
		}

		rep, err := mtrlsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrlsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtrellis"},
			mtrlsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, vines=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vines, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// ---------------------------------------------------------------------------

type mtrlsRNG struct {
	state uint64
}

func mtrlsNewRNG(seed int64) *mtrlsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrlsRNG{state: s}
}

func (r *mtrlsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrlsRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mtrlsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// ---------------------------------------------------------------------------
// Math & Mesh Buffer Primitives
// ---------------------------------------------------------------------------

func mtrlsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrlsCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mtrlsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrlsCleanFloat(v[0]), mtrlsCleanFloat(v[1]), mtrlsCleanFloat(v[2])}
}

func mtrlsVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mtrlsAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtrlsSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtrlsScale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mtrlsCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mtrlsDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mtrlsLen(v math3d.Vec3) float64 {
	return math.Sqrt(mtrlsDot(v, v))
}

func mtrlsNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mtrlsLen(v)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mtrlsBasisFromDir(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	d := mtrlsNormalize(dir)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(d.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mtrlsNormalize(mtrlsCross(ref, d))
	v := mtrlsNormalize(mtrlsCross(d, u))
	return u, v
}

func mtrlsSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrlsSRGB(r, g, b float64) [3]float64 {
	return [3]float64{
		mtrlsSRGBToLinear(r),
		mtrlsSRGBToLinear(g),
		mtrlsSRGBToLinear(b),
	}
}

type mtrlsMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrlsBuffers struct {
	whiteTimber mtrlsMeshBuf
	cedarTimber mtrlsMeshBuf
	wireMetal   mtrlsMeshBuf
	vineWood    mtrlsMeshBuf
	foliage     mtrlsMeshBuf
	roseBloom   mtrlsMeshBuf
	grapeFruit  mtrlsMeshBuf
	terracotta  mtrlsMeshBuf
	soilDark    mtrlsMeshBuf
}

func (b *mtrlsMeshBuf) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	c := mtrlsCross(mtrlsSub(p1, p0), mtrlsSub(p2, p0))
	if mtrlsLen(c) < 1e-12 {
		return
	}
	n := mtrlsNormalize(c)
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2)
	b.normals = append(b.normals, n, n, n)
	b.uvs = append(b.uvs, uv0, uv1, uv2)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mtrlsMeshBuf) addQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	c := mtrlsCross(mtrlsSub(p1, p0), mtrlsSub(p2, p0))
	if mtrlsLen(c) < 1e-12 {
		c = mtrlsCross(mtrlsSub(p2, p0), mtrlsSub(p3, p0))
		if mtrlsLen(c) < 1e-12 {
			return
		}
	}
	n := mtrlsNormalize(c)
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2, p3)
	b.normals = append(b.normals, n, n, n, n)
	b.uvs = append(b.uvs, uv0, uv1, uv2, uv3)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mtrlsMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	u00 := math3d.Vec2{X: 0, Y: 0}
	ux, uy, uz := float32(sx), float32(sy), float32(sz)

	// +Z front
	b.addQuad(mtrlsVec3(x0, y0, z1), mtrlsVec3(x1, y0, z1), mtrlsVec3(x1, y1, z1), mtrlsVec3(x0, y1, z1),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// -Z back
	b.addQuad(mtrlsVec3(x1, y0, z0), mtrlsVec3(x0, y0, z0), mtrlsVec3(x0, y1, z0), mtrlsVec3(x1, y1, z0),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// +X right
	b.addQuad(mtrlsVec3(x1, y0, z1), mtrlsVec3(x1, y0, z0), mtrlsVec3(x1, y1, z0), mtrlsVec3(x1, y1, z1),
		u00, math3d.Vec2{X: uz, Y: 0}, math3d.Vec2{X: uz, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// -X left
	b.addQuad(mtrlsVec3(x0, y0, z0), mtrlsVec3(x0, y0, z1), mtrlsVec3(x0, y1, z1), mtrlsVec3(x0, y1, z0),
		u00, math3d.Vec2{X: uz, Y: 0}, math3d.Vec2{X: uz, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// +Y top
	b.addQuad(mtrlsVec3(x0, y1, z1), mtrlsVec3(x1, y1, z1), mtrlsVec3(x1, y1, z0), mtrlsVec3(x0, y1, z0),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uz}, math3d.Vec2{X: 0, Y: uz})
	// -Y bottom
	b.addQuad(mtrlsVec3(x0, y0, z0), mtrlsVec3(x1, y0, z0), mtrlsVec3(x1, y0, z1), mtrlsVec3(x0, y0, z1),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uz}, math3d.Vec2{X: 0, Y: uz})
}

func (b *mtrlsMeshBuf) addOrientedBox(center, ux, uy, uz math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	vx := mtrlsScale(mtrlsNormalize(ux), sx*0.5)
	vy := mtrlsScale(mtrlsNormalize(uy), sy*0.5)
	vz := mtrlsScale(mtrlsNormalize(uz), sz*0.5)

	corner := func(dx, dy, dz float64) math3d.Vec3 {
		return mtrlsAdd(center, mtrlsAdd(mtrlsAdd(mtrlsScale(vx, dx), mtrlsScale(vy, dy)), mtrlsScale(vz, dz)))
	}

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p110 := corner(1, 1, -1)
	p010 := corner(-1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p111 := corner(1, 1, 1)
	p011 := corner(-1, 1, 1)

	u00 := math3d.Vec2{X: 0, Y: 0}
	fx, fy, fz := float32(sx), float32(sy), float32(sz)

	b.addQuad(p001, p011, p111, p101, u00, math3d.Vec2{X: 0, Y: fy}, math3d.Vec2{X: fx, Y: fy}, math3d.Vec2{X: fx, Y: 0})
	b.addQuad(p100, p110, p010, p000, u00, math3d.Vec2{X: 0, Y: fy}, math3d.Vec2{X: fx, Y: fy}, math3d.Vec2{X: fx, Y: 0})
	b.addQuad(p101, p111, p110, p100, u00, math3d.Vec2{X: 0, Y: fy}, math3d.Vec2{X: fz, Y: fy}, math3d.Vec2{X: fz, Y: 0})
	b.addQuad(p000, p010, p011, p001, u00, math3d.Vec2{X: 0, Y: fy}, math3d.Vec2{X: fz, Y: fy}, math3d.Vec2{X: fz, Y: 0})
	b.addQuad(p011, p111, p110, p010, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fz}, math3d.Vec2{X: 0, Y: fz})
	b.addQuad(p000, p100, p101, p001, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fz}, math3d.Vec2{X: 0, Y: fz})
}

func (b *mtrlsMeshBuf) addBeam(p0, p1 math3d.Vec3, w, h float64) {
	diff := mtrlsSub(p1, p0)
	length := mtrlsLen(diff)
	if length < 1e-6 {
		return
	}
	dir := mtrlsNormalize(diff)
	u, v := mtrlsBasisFromDir(dir)
	mid := mtrlsScale(mtrlsAdd(p0, p1), 0.5)
	b.addOrientedBox(mid, u, dir, v, w, length, h)
}

func (b *mtrlsMeshBuf) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	diff := mtrlsSub(p1, p0)
	length := mtrlsLen(diff)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := mtrlsNormalize(diff)
	u, v := mtrlsBasisFromDir(dir)

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrlsAdd(mtrlsScale(u, ca), mtrlsScale(v, sa))
		ring0[i] = mtrlsAdd(p0, mtrlsScale(radial, r0))
		ring1[i] = mtrlsAdd(p1, mtrlsScale(radial, r1))
	}

	fl := float32(length)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		b.addQuad(ring0[i], ring0[j], ring1[j], ring1[i],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: fl}, math3d.Vec2{X: u0, Y: fl})
	}

	// Bottom cap
	if r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.addTri(p0, ring0[j], ring0[i],
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(2*math.Pi*float64(j)/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))},
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))})
		}
	}
	// Top cap
	if r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.addTri(p1, ring1[i], ring1[j],
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))},
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(2*math.Pi*float64(j)/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))})
		}
	}
}

// addTube sweeps a continuous parallel-transported circular cross-section along pts.
func (b *mtrlsMeshBuf) addTube(pts []math3d.Vec3, radii []float64, segs int) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	if segs < 3 {
		segs = 3
	}

	tangents := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = mtrlsNormalize(mtrlsSub(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = mtrlsNormalize(mtrlsSub(pts[n-1], pts[n-2]))
		default:
			tangents[i] = mtrlsNormalize(mtrlsSub(pts[i+1], pts[i-1]))
		}
	}

	us := make([]math3d.Vec3, n)
	vs := make([]math3d.Vec3, n)
	us[0], vs[0] = mtrlsBasisFromDir(tangents[0])
	for i := 1; i < n; i++ {
		// Parallel transport previous u onto plane perpendicular to tangents[i].
		dot := mtrlsDot(us[i-1], tangents[i])
		proj := mtrlsSub(us[i-1], mtrlsScale(tangents[i], dot))
		if mtrlsLen(proj) < 1e-6 {
			us[i], vs[i] = mtrlsBasisFromDir(tangents[i])
		} else {
			us[i] = mtrlsNormalize(proj)
			vs[i] = mtrlsNormalize(mtrlsCross(tangents[i], us[i]))
		}
	}

	rings := make([][]math3d.Vec3, n)
	cumLen := make([]float64, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			cumLen[i] = cumLen[i-1] + mtrlsLen(mtrlsSub(pts[i], pts[i-1]))
		}
		ring := make([]math3d.Vec3, segs)
		r := radii[i]
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrlsAdd(mtrlsScale(us[i], ca), mtrlsScale(vs[i], sa))
			ring[k] = mtrlsAdd(pts[i], mtrlsScale(radial, r))
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float32(cumLen[i])
		v1 := float32(cumLen[i+1])
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			u0 := float32(k) / float32(segs)
			u1 := float32(k+1) / float32(segs)
			b.addQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k],
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
		}
	}

	// End caps
	if radii[0] > 1e-6 {
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			b.addTri(pts[0], rings[0][kn], rings[0][k],
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
	if radii[n-1] > 1e-6 {
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			b.addTri(pts[n-1], rings[n-1][k], rings[n-1][kn],
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

func (b *mtrlsMeshBuf) addEllipsoid(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}

	base := uint32(len(b.positions))
	for iv := 0; iv <= vSegs; iv++ {
		vFrac := float64(iv) / float64(vSegs)
		phi := math.Pi * vFrac
		sp, cp := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu <= uSegs; iu++ {
			uFrac := float64(iu) / float64(uSegs)
			theta := 2.0 * math.Pi * uFrac
			ct, st := math.Cos(theta), math.Sin(theta)

			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st

			nx := (sp * ct) / rx
			ny := cp / ry
			nz := (sp * st) / rz
			nrm := mtrlsNormalize(mtrlsVec3(nx, ny, nz))

			b.positions = append(b.positions, mtrlsVec3(px, py, pz))
			b.normals = append(b.normals, nrm)
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(uFrac), Y: float32(vFrac)})
		}
	}

	stride := uint32(uSegs + 1)
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := base + uint32(iv)*stride + uint32(iu)
			c := a + stride
			d := c + 1
			e := a + 1
			if iv > 0 {
				b.indices = append(b.indices, a, e, c)
			}
			if iv < vSegs-1 {
				b.indices = append(b.indices, e, d, c)
			}
		}
	}
}

// addLeafCluster builds a compact 3D spray of angled diamond leaf blades with clean outward normals.
func (b *mtrlsMeshBuf) addLeafCluster(cx, cy, cz, scale float64, rng *mtrlsRNG) {
	leaves := 5 + int(rng.nextU64()%3)
	for i := 0; i < leaves; i++ {
		yaw := 2.0*math.Pi*float64(i)/float64(leaves) + rng.rangeF(-0.35, 0.35)
		pitch := rng.rangeF(-0.55, 0.55)
		lLen := scale * rng.rangeF(0.085, 0.135)
		lWid := lLen * rng.rangeF(0.45, 0.62)
		lThk := lLen * 0.12

		cyw, syw := math.Cos(yaw), math.Sin(yaw)
		cp, sp := math.Cos(pitch), math.Sin(pitch)

		fwd := mtrlsNormalize(mtrlsVec3(cyw*cp, sp, syw*cp))
		right := mtrlsNormalize(mtrlsVec3(-syw, 0, cyw))
		up := mtrlsNormalize(mtrlsCross(fwd, right))

		stem := mtrlsVec3(
			cx+rng.rangeF(-0.025, 0.025)*scale,
			cy+rng.rangeF(-0.025, 0.025)*scale,
			cz+rng.rangeF(-0.025, 0.025)*scale,
		)
		mid := mtrlsAdd(stem, mtrlsScale(fwd, lLen*0.48))
		tip := mtrlsAdd(stem, mtrlsScale(fwd, lLen))
		topC := mtrlsAdd(mid, mtrlsScale(up, lThk))
		botC := mtrlsAdd(mid, mtrlsScale(up, -lThk*0.6))
		left := mtrlsAdd(mid, mtrlsScale(right, -lWid*0.5))
		rgt := mtrlsAdd(mid, mtrlsScale(right, lWid*0.5))

		uvBase := math3d.Vec2{X: 0.5, Y: 0}
		uvL := math3d.Vec2{X: 0, Y: 0.5}
		uvR := math3d.Vec2{X: 1, Y: 0.5}
		uvMid := math3d.Vec2{X: 0.5, Y: 0.5}
		uvTip := math3d.Vec2{X: 0.5, Y: 1}

		// Upper faceted leaf surface
		b.addTri(stem, topC, rgt, uvBase, uvMid, uvR)
		b.addTri(stem, left, topC, uvBase, uvL, uvMid)
		b.addTri(topC, tip, rgt, uvMid, uvTip, uvR)
		b.addTri(left, tip, topC, uvL, uvTip, uvMid)

		// Lower faceted leaf surface so it is solid from below
		b.addTri(stem, rgt, botC, uvBase, uvR, uvMid)
		b.addTri(stem, botC, left, uvBase, uvMid, uvL)
		b.addTri(botC, rgt, tip, uvMid, uvR, uvTip)
		b.addTri(left, botC, tip, uvL, uvMid, uvTip)
	}
}

// addRoseBloom builds a layered cottage rose rosette (central bud + 5 cupped outer petals).
func (b *mtrlsMeshBuf) addRoseBloom(cx, cy, cz, radius float64, rng *mtrlsRNG) {
	// Inner rosebud core
	b.addEllipsoid(cx, cy, cz, radius*0.52, radius*0.60, radius*0.52, 6, 4)

	// Outer ring of 5 slightly tilted rose petals
	phase := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < 5; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/5.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + ca*radius*0.55
		py := cy + rng.rangeF(-0.12, 0.14)*radius
		pz := cz + sa*radius*0.55
		b.addEllipsoid(px, py, pz, radius*0.44, radius*0.40, radius*0.44, 5, 4)
	}
}

// addGrapeCluster builds a conical hanging bunch of plump grapes below (topX, topY, topZ).
func (b *mtrlsMeshBuf) addGrapeCluster(stemBuf *mtrlsMeshBuf, topX, topY, topZ, scale float64, rng *mtrlsRNG) {
	stemLen := 0.045 * scale
	stemBuf.addCylinder(
		mtrlsVec3(topX, topY, topZ),
		mtrlsVec3(topX, topY-stemLen, topZ),
		0.005*scale, 0.004*scale, 5,
	)

	// 4 vertical tiers tapering downward into a classic vineyard grape cone
	tiers := []struct {
		dy    float64
		ringR float64
		count int
		berR  float64
	}{
		{0.055, 0.032, 6, 0.017},
		{0.088, 0.025, 5, 0.016},
		{0.118, 0.016, 4, 0.015},
		{0.144, 0.000, 1, 0.014},
	}

	phase := rng.rangeF(0, 2.0*math.Pi)
	for ti, tier := range tiers {
		for i := 0; i < tier.count; i++ {
			ang := phase + float64(ti)*0.55 + 2.0*math.Pi*float64(i)/float64(tier.count)
			r := tier.ringR * scale
			bx := topX + math.Cos(ang)*r + rng.rangeF(-0.003, 0.003)*scale
			by := topY - tier.dy*scale + rng.rangeF(-0.004, 0.004)*scale
			bz := topZ + math.Sin(ang)*r + rng.rangeF(-0.003, 0.003)*scale
			br := tier.berR * scale * rng.rangeF(0.92, 1.08)
			b.addEllipsoid(bx, by, bz, br, br*1.12, br, 6, 4)
		}
	}
}

// addTerracottaPot builds a tapered clay flower pot with a rolled rim and soil fill.
func mtrlsAddTerracottaPot(potBuf, soilBuf *mtrlsMeshBuf, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	rimH := h * 0.16
	bodyTop := y0 + h - rimH

	// Tapered body
	potBuf.addCylinder(mtrlsVec3(cx, y0, cz), mtrlsVec3(cx, bodyTop, cz), rBot, rTop*0.95, segs)
	// Rolled lip collar at top
	potBuf.addCylinder(mtrlsVec3(cx, bodyTop, cz), mtrlsVec3(cx, y0+h, cz), rTop*1.04, rTop*1.06, segs)
	// Soil surface slightly recessed beneath the rim
	soilBuf.addCylinder(mtrlsVec3(cx, y0+h-rimH*0.5, cz), mtrlsVec3(cx, y0+h-0.012, cz), rTop*0.88, rTop*0.90, segs)
}

// mtrlsClipSegment2D clips a 2D segment against [minU, maxU] x [minV, maxV] using Liang-Barsky.
func mtrlsClipSegment2D(u0, v0, u1, v1, minU, maxU, minV, maxV float64) (float64, float64, float64, float64, bool) {
	du := u1 - u0
	dv := v1 - v0
	t0, t1 := 0.0, 1.0
	p := [4]float64{-du, du, -dv, dv}
	q := [4]float64{u0 - minU, maxU - u0, v0 - minV, maxV - v0}

	for i := 0; i < 4; i++ {
		if math.Abs(p[i]) < 1e-12 {
			if q[i] < 0 {
				return 0, 0, 0, 0, false
			}
			continue
		}
		r := q[i] / p[i]
		if p[i] < 0 {
			if r > t1 {
				return 0, 0, 0, 0, false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return 0, 0, 0, 0, false
			}
			if r < t1 {
				t1 = r
			}
		}
	}
	if t1-t0 < 1e-4 {
		return 0, 0, 0, 0, false
	}
	return u0 + t0*du, v0 + t0*dv, u0 + t1*du, v0 + t1*dv, true
}

// ---------------------------------------------------------------------------
// Style 1: Cottage Rose-Vine Garden Trellis Arch
// ---------------------------------------------------------------------------

func mtrlsBuildArch(bufs *mtrlsBuffers, w, d, h float64, vines bool, rng *mtrlsRNG) {
	postW := math.Max(0.065, math.Min(0.11, w*0.048))
	halfW := w * 0.5
	halfD := d * 0.5
	postX := halfW - postW*0.5
	postZ := halfD - postW*0.5

	archR := math.Min(postX, h*0.36)
	springY := h - archR
	if springY < h*0.45 {
		springY = h * 0.45
		archR = h - springY
	}

	// 1. Four vertical corner posts with cedar plinth shoes, steel base brackets, and cornice caps
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * postX
			pz := sz * postZ
			// Cedar base plinth
			bufs.cedarTimber.addBox(px, 0.045, pz, postW*1.32, 0.09, postW*1.32)
			// Galvanized steel ground anchor strap
			bufs.wireMetal.addBox(px, 0.095, pz, postW*1.12, 0.025, postW*1.12)
			// Main painted white post
			bufs.whiteTimber.addBox(px, (0.09+springY)*0.5, pz, postW, springY-0.09, postW)
			// Post capital molding at arch springline
			bufs.whiteTimber.addBox(px, springY, pz, postW*1.38, 0.045, postW*1.38)
			// Decorative cedar finial cap on outer shoulder
			bufs.cedarTimber.addCylinder(
				mtrlsVec3(px, springY+0.022, pz),
				mtrlsVec3(px, springY+0.085, pz),
				postW*0.38, postW*0.24, 8,
			)
			bufs.cedarTimber.addEllipsoid(px, springY+0.105, pz, postW*0.32, postW*0.32, postW*0.32, 8, 6)
		}
	}

	// 2. Side lattice panels (left & right) with horizontal rails and clipped 45-degree diamond crisscross slats
	railH := postW * 0.62
	railW := postW * 0.68
	panelY0 := 0.20
	panelY1 := springY - 0.08
	panelZ0 := -postZ + postW*0.5
	panelZ1 := postZ - postW*0.5
	slatW := math.Max(0.018, postW*0.24)
	slatT := math.Max(0.012, postW*0.16)
	latticeStep := math.Max(0.16, math.Min(0.28, (panelZ1-panelZ0)*0.32))

	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		// Bottom, middle, and top horizontal side rails
		bufs.whiteTimber.addBox(px, panelY0, 0, railW, railH, d-postW)
		bufs.whiteTimber.addBox(px, (panelY0+panelY1)*0.5, 0, railW*0.85, railH*0.75, d-postW)
		bufs.whiteTimber.addBox(px, panelY1, 0, railW, railH, d-postW)

		if panelZ1 > panelZ0+0.05 && panelY1 > panelY0+0.1 {
			spanZ := panelZ1 - panelZ0
			spanY := panelY1 - panelY0
			maxDiag := spanZ + spanY
			for off := -spanZ; off <= maxDiag; off += latticeStep {
				// Forward diagonal (+45 deg in Z-Y plane)
				if z0, y0, z1, y1, ok := mtrlsClipSegment2D(
					panelZ0, panelY0+off, panelZ1, panelY0+off+spanZ,
					panelZ0, panelZ1, panelY0, panelY1,
				); ok {
					bufs.whiteTimber.addBeam(mtrlsVec3(px-slatT*0.45, y0, z0), mtrlsVec3(px-slatT*0.45, y1, z1), slatT, slatW)
				}
				// Backward diagonal (-45 deg in Z-Y plane)
				if z0, y0, z1, y1, ok := mtrlsClipSegment2D(
					panelZ0, panelY0+off+spanZ, panelZ1, panelY0+off,
					panelZ0, panelZ1, panelY0, panelY1,
				); ok {
					bufs.whiteTimber.addBeam(mtrlsVec3(px+slatT*0.45, y0, z0), mtrlsVec3(px+slatT*0.45, y1, z1), slatT, slatW)
				}
			}
		}
	}

	// 3. Curved arbor arch ribs (outer + inner concentric ring with radial ladder rungs)
	archSegs := 18
	innerR := math.Max(0.15, archR-0.12)
	innerX := math.Max(0.20, postX-0.12)
	ribW := postW * 0.82
	ribT := postW * 0.72

	for _, sz := range []float64{-1, 1} {
		pz := sz * postZ
		var prevOuter, prevInner math3d.Vec3
		for i := 0; i <= archSegs; i++ {
			t := float64(i) / float64(archSegs)
			ang := math.Pi * (1.0 - t) // pi (left) -> 0 (right)
			ca, sa := math.Cos(ang), math.Sin(ang)

			outerPt := mtrlsVec3(ca*postX, springY+sa*archR, pz)
			innerPt := mtrlsVec3(ca*innerX, springY+sa*innerR, pz)

			if i > 0 {
				bufs.whiteTimber.addBeam(prevOuter, outerPt, ribT, ribW)
				bufs.whiteTimber.addBeam(prevInner, innerPt, ribT*0.72, ribW*0.65)
			}
			// Radial ladder rung connecting inner and outer arch ribs
			if i > 0 && i < archSegs && i%2 == 0 {
				bufs.whiteTimber.addBeam(innerPt, outerPt, ribT*0.55, slatW*1.1)
			}
			prevOuter = outerPt
			prevInner = innerPt
		}
	}

	// 4. Overhead pergola purlins / cross-slats spanning front-to-back over the arch
	purlinCount := 9
	purlinLen := d + 0.16
	for i := 0; i < purlinCount; i++ {
		t := float64(i) / float64(purlinCount-1)
		ang := math.Pi * (0.08 + 0.84*t)
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := ca * (postX + ribW*0.32)
		py := springY + sa*(archR+ribW*0.32)

		// Orient purlin tangent to arch normal
		nrm := mtrlsNormalize(mtrlsVec3(ca/math.Max(postX, 0.1), sa/math.Max(archR, 0.1), 0))
		tan := mtrlsNormalize(mtrlsCross(math3d.Vec3{X: 0, Y: 0, Z: 1}, nrm))
		zAxis := math3d.Vec3{X: 0, Y: 0, Z: 1}
		bufs.whiteTimber.addOrientedBox(mtrlsVec3(px, py, 0), tan, nrm, zAxis, postW*0.56, postW*0.42, purlinLen)
	}

	// 5. Climbing woody rose vines, lush foliage clusters & crimson rose blooms
	if !vines {
		return
	}

	for sideIdx, sx := range []float64{-1, 1} {
		// Two main climbing stems per side weaving up the side panels and over the arch crown
		for vineIdx := 0; vineIdx < 2; vineIdx++ {
			zSign := -1.0
			if vineIdx == 1 {
				zSign = 1.0
			}
			steps := 26
			pts := make([]math3d.Vec3, steps)
			radii := make([]float64, steps)
			phase := rng.rangeF(0, 2.0*math.Pi) + float64(sideIdx)*1.7 + float64(vineIdx)*0.9

			for i := 0; i < steps; i++ {
				u := float64(i) / float64(steps-1)
				var px, py, pz float64
				if u <= 0.56 {
					// Climbing up side lattice panel
					lu := u / 0.56
					py = lu * springY
					px = sx*(postX+0.03) + sx*math.Sin(lu*5.5+phase)*0.035
					pz = zSign*postZ*(1.0-lu*0.45) + math.Cos(lu*6.2+phase)*(d*0.18)
				} else {
					// Arching over the curved canopy toward and slightly past the crown
					au := (u - 0.56) / 0.44
					var ang float64
					if sx < 0 {
						ang = math.Pi * (1.0 - au*0.58)
					} else {
						ang = math.Pi * (au * 0.58)
					}
					ca, sa := math.Cos(ang), math.Sin(ang)
					radialOff := 0.045 + math.Sin(au*5.0+phase)*0.025
					px = ca * (postX + radialOff)
					py = springY + sa*(archR+radialOff)
					pz = zSign*postZ*0.55*(1.0-au*0.4) + math.Sin(au*6.5+phase)*(d*0.22)
				}
				pts[i] = mtrlsVec3(px, py, pz)
				radii[i] = 0.017*(1.0-0.62*u) + 0.005
			}
			bufs.vineWood.addTube(pts, radii, 6)

			// Populate foliage clusters and crimson rose blooms along each climbing vine
			for i := 3; i < steps; i++ {
				p := pts[i]
				u := float64(i) / float64(steps-1)
				leafScale := 0.95 + 0.55*math.Sin(u*math.Pi)
				if i%2 == 0 || u > 0.55 {
					bufs.foliage.addLeafCluster(
						float64(p.X)+rng.rangeF(-0.04, 0.04),
						float64(p.Y)+rng.rangeF(-0.03, 0.04),
						float64(p.Z)+rng.rangeF(-0.04, 0.04),
						leafScale, rng,
					)
				}
				// Crimson rose blooms nestled among foliage
				if i >= 5 && (i%3 == 0 || (u > 0.65 && i%2 == 1)) {
					roseR := rng.rangeF(0.036, 0.056)
					bufs.roseBloom.addRoseBloom(
						float64(p.X)+sx*rng.rangeF(0.01, 0.05),
						float64(p.Y)+rng.rangeF(0.01, 0.05),
						float64(p.Z)+rng.rangeF(-0.05, 0.05),
						roseR, rng,
					)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Tuscan/French Winery Vineyard Grape Trellis Row
// ---------------------------------------------------------------------------

func mtrlsBuildVineyard(bufs *mtrlsBuffers, w, d, h float64, vines bool, rng *mtrlsRNG) {
	bays := int(math.Round(w / 1.85))
	if bays < 2 {
		bays = 2
	}
	if bays > 6 {
		bays = 6
	}

	postCount := bays + 1
	endMargin := 0.18
	rowSpan := math.Max(0.4, w-2*endMargin)
	xStart := -rowSpan * 0.5
	bayLen := rowSpan / float64(bays)

	postR := math.Max(0.038, math.Min(0.065, h*0.028))
	armHalf := math.Max(0.16, math.Min(0.45, d*0.42))
	fruitWireY := h * 0.42
	lowCatchY := h * 0.64
	highCatchY := h * 0.86
	topWireY := h * 0.95

	// 1. Cedar end & line posts with T-bar crossarms, diagonal end stays, and galvanized brackets
	for i := 0; i < postCount; i++ {
		px := xStart + float64(i)*bayLen
		r := postR
		isEnd := i == 0 || i == postCount-1
		if isEnd {
			r = postR * 1.22
		}
		// Main cedar post (octagonal weathered timber)
		bufs.cedarTimber.addCylinder(mtrlsVec3(px, 0, 0), mtrlsVec3(px, h, 0), r*1.06, r*0.92, 8)
		// Slightly chamfered post cap
		bufs.cedarTimber.addCylinder(mtrlsVec3(px, h, 0), mtrlsVec3(px, h+0.025, 0), r*0.92, r*0.55, 8)

		// Lower and upper T-bar crossarms along Z
		bufs.cedarTimber.addBox(px, lowCatchY, 0, r*0.95, 0.045, armHalf*2.0)
		bufs.cedarTimber.addBox(px, highCatchY, 0, r*0.95, 0.045, armHalf*2.25)

		// Galvanized steel T-brackets & staple collars
		bufs.wireMetal.addBox(px, lowCatchY, 0, r*1.45, 0.058, 0.09)
		bufs.wireMetal.addBox(px, highCatchY, 0, r*1.45, 0.058, 0.09)
		bufs.wireMetal.addCylinder(mtrlsVec3(px, fruitWireY-0.015, 0), mtrlsVec3(px, fruitWireY+0.015, 0), r*1.12, r*1.12, 8)

		// Diagonal timber brace stay & anchor stake at both row ends
		if isEnd {
			dirSign := 1.0
			if i == postCount-1 {
				dirSign = -1.0
			}
			braceFootX := px + dirSign*math.Min(bayLen*0.36, 0.62)
			bufs.cedarTimber.addBeam(
				mtrlsVec3(px, h*0.66, 0),
				mtrlsVec3(braceFootX, 0.03, 0),
				r*0.85, r*0.85,
			)
			// Ground anchor block under diagonal brace
			bufs.cedarTimber.addBox(braceFootX, 0.04, 0, 0.14, 0.08, 0.14)
		}
	}

	// 2. Tensioned galvanized steel trellis wires
	wireR := 0.0055
	addWire := func(y, z float64) {
		bufs.wireMetal.addCylinder(
			mtrlsVec3(xStart-0.05, y, z),
			mtrlsVec3(xStart+rowSpan+0.05, y, z),
			wireR, wireR, 6,
		)
	}
	// Center fruiting wire & crown wire
	addWire(fruitWireY, 0)
	addWire(topWireY, 0)
	// Paired lower and upper catch wires
	for _, sz := range []float64{-1, 1} {
		addWire(lowCatchY, sz*(armHalf-0.03))
		addWire(highCatchY, sz*(armHalf*1.12-0.03))
	}

	// 3. Gnarled grapevine trunks, bilateral cordons, leafy canopy & hanging purple grape clusters
	if !vines {
		return
	}

	vinesPerBay := 2
	if bayLen < 1.2 {
		vinesPerBay = 1
	}

	for b := 0; b < bays; b++ {
		bayX0 := xStart + float64(b)*bayLen
		for v := 0; v < vinesPerBay; v++ {
			frac := (float64(v) + 0.5) / float64(vinesPerBay)
			vx := bayX0 + frac*bayLen + rng.rangeF(-0.08, 0.08)

			// Gnarled woody trunk rising from ground to fruiting wire
			trunkSteps := 9
			trunkPts := make([]math3d.Vec3, trunkSteps)
			trunkR := make([]float64, trunkSteps)
			leanX := rng.rangeF(-0.06, 0.06)
			leanZ := rng.rangeF(-0.05, 0.05)
			phase := rng.rangeF(0, 2.0*math.Pi)
			for s := 0; s < trunkSteps; s++ {
				u := float64(s) / float64(trunkSteps-1)
				px := vx + leanX*u + math.Sin(u*4.2+phase)*0.032
				py := u * fruitWireY
				pz := leanZ*u + math.Cos(u*3.7+phase)*0.028
				trunkPts[s] = mtrlsVec3(px, py, pz)
				trunkR[s] = 0.042*(1.0-0.48*u) + 0.008*math.Sin(u*7.0+phase)
			}
			bufs.vineWood.addTube(trunkPts, trunkR, 7)

			crownPt := trunkPts[trunkSteps-1]

			// Bilateral horizontal cordons wrapping left & right along the fruiting wire
			cordonReach := (bayLen / float64(vinesPerBay)) * 0.46
			for _, side := range []float64{-1, 1} {
				cSteps := 8
				cPts := make([]math3d.Vec3, cSteps)
				cR := make([]float64, cSteps)
				for s := 0; s < cSteps; s++ {
					u := float64(s) / float64(cSteps-1)
					cx := float64(crownPt.X) + side*u*cordonReach
					cy := fruitWireY + math.Sin(u*5.0+phase)*0.018
					cz := math.Cos(u*5.0+phase) * 0.022
					cPts[s] = mtrlsVec3(cx, cy, cz)
					cR[s] = 0.021*(1.0-0.45*u) + 0.005
				}
				bufs.vineWood.addTube(cPts, cR, 6)

				// Vertical/arching shoots rising into the catch-wire canopy
				shootCount := 3
				for sh := 0; sh < shootCount; sh++ {
					su := (float64(sh) + 0.35) / float64(shootCount)
					sx := float64(crownPt.X) + side*su*cordonReach
					zLean := rng.rangeF(-armHalf*0.82, armHalf*0.82)
					shSteps := 7
					shPts := make([]math3d.Vec3, shSteps)
					shR := make([]float64, shSteps)
					shTop := h * rng.rangeF(0.84, 0.98)
					for k := 0; k < shSteps; k++ {
						ku := float64(k) / float64(shSteps-1)
						px := sx + math.Sin(ku*4.0+phase+float64(sh))*0.045
						py := fruitWireY + ku*(shTop-fruitWireY)
						pz := zLean*math.Sin(ku*math.Pi*0.75) + rng.rangeF(-0.015, 0.015)
						shPts[k] = mtrlsVec3(px, py, pz)
						shR[k] = 0.009*(1.0-0.55*ku) + 0.003
					}
					bufs.vineWood.addTube(shPts, shR, 5)

					// Lush leafy vineyard canopy along each shoot
					for k := 2; k < shSteps; k++ {
						sp := shPts[k]
						bufs.foliage.addLeafCluster(
							float64(sp.X)+rng.rangeF(-0.06, 0.06),
							float64(sp.Y)+rng.rangeF(-0.04, 0.05),
							float64(sp.Z)+rng.rangeF(-0.07, 0.07),
							rng.rangeF(1.05, 1.45), rng,
						)
					}

					// Hanging purple grape clusters dangling below the fruiting wire
					if sh%2 == 0 || rng.float01() < 0.65 {
						gx := sx + rng.rangeF(-0.06, 0.06)
						gy := fruitWireY + rng.rangeF(-0.02, 0.05)
						gz := zLean*0.35 + rng.rangeF(-0.06, 0.06)
						bufs.grapeFruit.addGrapeCluster(&bufs.vineWood, gx, gy, gz, rng.rangeF(0.95, 1.35), rng)
					}
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Freestanding Planter-Box Cedar Fan/Diamond Garden Trellis Screen
// ---------------------------------------------------------------------------

func mtrlsBuildWall(bufs *mtrlsBuffers, w, d, h float64, vines bool, rng *mtrlsRNG) {
	boxH := math.Max(0.32, math.Min(0.52, h*0.23))
	footH := 0.045
	boxW := w * 0.82 // leave room for flanking terracotta pots within overall width
	boxD := d * 0.88
	wallT := 0.036

	// 1. Cedar planter box on 4 short feet with planked sides, corner pilasters, top lip & steel bands
	footX := boxW*0.5 - 0.07
	footZ := boxD*0.5 - 0.06
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bufs.cedarTimber.addBox(sx*footX, footH*0.5, sz*footZ, 0.08, footH, 0.08)
		}
	}

	// Bottom floor board
	bufs.cedarTimber.addBox(0, footH+0.02, 0, boxW-0.02, 0.04, boxD-0.02)

	// Planked front/back/side walls (4 horizontal cedar planks with slight bevel reveal)
	planks := 4
	plankH := (boxH - footH - 0.04) / float64(planks)
	for p := 0; p < planks; p++ {
		py := footH + 0.04 + (float64(p)+0.5)*plankH
		ph := plankH * 0.90
		// Front & back planks
		bufs.cedarTimber.addBox(0, py, boxD*0.5-wallT*0.5, boxW, ph, wallT)
		bufs.cedarTimber.addBox(0, py, -boxD*0.5+wallT*0.5, boxW, ph, wallT)
		// Left & right planks
		bufs.cedarTimber.addBox(-boxW*0.5+wallT*0.5, py, 0, wallT, ph, boxD-wallT*2)
		bufs.cedarTimber.addBox(boxW*0.5-wallT*0.5, py, 0, wallT, ph, boxD-wallT*2)
	}

	// Corner vertical pilasters & galvanized steel corner straps
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (boxW*0.5 - 0.018)
			cz := sz * (boxD*0.5 - 0.018)
			bufs.cedarTimber.addBox(cx, (footH+boxH)*0.5, cz, 0.055, boxH-footH, 0.055)
			bufs.wireMetal.addBox(cx, footH+0.09, cz, 0.062, 0.028, 0.062)
			bufs.wireMetal.addBox(cx, boxH-0.06, cz, 0.062, 0.028, 0.062)
		}
	}

	// Overhanging beveled planter rim cap
	rimY := boxH + 0.018
	rimOver := 0.035
	bufs.cedarTimber.addBox(0, rimY, boxD*0.5-wallT*0.5+rimOver*0.3, boxW+rimOver*2, 0.036, wallT+rimOver)
	bufs.cedarTimber.addBox(0, rimY, -boxD*0.5+wallT*0.5-rimOver*0.3, boxW+rimOver*2, 0.036, wallT+rimOver)
	bufs.cedarTimber.addBox(-boxW*0.5+wallT*0.5-rimOver*0.3, rimY, 0, wallT+rimOver, 0.036, boxD-wallT*2)
	bufs.cedarTimber.addBox(boxW*0.5-wallT*0.5+rimOver*0.3, rimY, 0, wallT+rimOver, 0.036, boxD-wallT*2)

	// Rich dark soil bed inside the planter box
	soilY := boxH - 0.035
	bufs.soilDark.addBox(0, soilY*0.5+footH*0.5, 0, boxW-wallT*2.1, soilY-footH, boxD-wallT*2.1)
	// Gentle soil mounds around vine root bases
	for i := -1; i <= 1; i++ {
		bufs.soilDark.addEllipsoid(float64(i)*boxW*0.26, soilY, 0.02, boxW*0.18, 0.032, boxD*0.30, 8, 5)
	}

	// 2. Flanking terracotta pots resting on the ground beside the planter box
	potRTop := math.Max(0.09, math.Min(0.15, (w-boxW)*0.42))
	potRBot := potRTop * 0.68
	potH := potRTop * 1.75
	for _, sx := range []float64{-1, 1} {
		px := sx * (boxW*0.5 + potRTop + 0.03)
		pz := boxD * 0.16
		mtrlsAddTerracottaPot(&bufs.terracotta, &bufs.soilDark, px, 0, pz, potRBot, potRTop, potH, 12)
		if vines {
			// Small foliage sprig in each terracotta pot
			bufs.foliage.addLeafCluster(px, potH+0.03, pz, 0.72, rng)
			bufs.roseBloom.addRoseBloom(px+sx*0.02, potH+0.07, pz+0.01, 0.032, rng)
		}
	}

	// 3. Cedar fan & diamond trellis screen rising from the back of the planter box
	screenZ := -boxD*0.5 + wallT + 0.035
	postW := 0.055
	frameW := boxW - 0.06
	frameHalfW := frameW * 0.5
	screenY0 := boxH + 0.02
	screenY1 := h - 0.07

	// Side vertical uprights rising from planter floor to top cap
	for _, sx := range []float64{-1, 1} {
		bufs.cedarTimber.addBox(sx*frameHalfW, (footH+screenY1)*0.5, screenZ, postW, screenY1-footH, postW)
		// Galvanized bracket securing upright to planter back
		bufs.wireMetal.addBox(sx*frameHalfW, boxH-0.02, screenZ, postW*1.25, 0.05, postW*1.25)
	}

	// Bottom rail & stepped pergola top cap beam with overhanging rafter tails
	bufs.cedarTimber.addBox(0, screenY0+0.02, screenZ, frameW, 0.042, postW*0.85)
	bufs.cedarTimber.addBox(0, screenY1, screenZ, frameW+0.16, 0.055, postW*1.25)
	bufs.cedarTimber.addBox(0, h-0.02, screenZ, frameW+0.24, 0.040, postW*1.55)

	// Radiating cedar fan ribs from lower center hub to top/side frame edges
	hub := mtrlsVec3(0, screenY0+0.02, screenZ)
	innerMinX := -frameHalfW + postW*0.5
	innerMaxX := frameHalfW - postW*0.5
	innerMinY := screenY0 + 0.04
	innerMaxY := screenY1 - 0.03
	slatW := 0.024
	slatT := 0.014

	fanRibs := 7
	for i := 0; i < fanRibs; i++ {
		frac := float64(i) / float64(fanRibs-1) // 0..1 left to right
		ang := math.Pi * (0.14 + 0.72*frac)
		rayX := -math.Cos(ang) * 4.0
		rayY := float64(hub.Y) + math.Sin(ang)*4.0
		if x0, y0, x1, y1, ok := mtrlsClipSegment2D(
			0, float64(hub.Y), rayX, rayY,
			innerMinX, innerMaxX, innerMinY, innerMaxY,
		); ok {
			bufs.cedarTimber.addBeam(mtrlsVec3(x0, y0, screenZ-0.008), mtrlsVec3(x1, y1, screenZ-0.008), slatT, slatW)
		}
	}

	// Horizontal & subtle diamond cross-slats woven across the front of the fan ribs
	hBars := 5
	for i := 1; i <= hBars; i++ {
		frac := float64(i) / float64(hBars+1)
		y := innerMinY + frac*(innerMaxY-innerMinY)
		bufs.cedarTimber.addBox(0, y, screenZ+0.008, innerMaxX-innerMinX, slatW*0.82, slatT)
	}
	// Diagonal accent diamond slats
	spanX := innerMaxX - innerMinX
	spanY := innerMaxY - innerMinY
	diagStep := math.Max(0.28, spanX*0.28)
	for off := -spanX; off <= spanX+spanY; off += diagStep {
		if x0, y0, x1, y1, ok := mtrlsClipSegment2D(
			innerMinX, innerMinY+off, innerMaxX, innerMinY+off+spanX,
			innerMinX, innerMaxX, innerMinY, innerMaxY,
		); ok {
			bufs.cedarTimber.addBeam(mtrlsVec3(x0, y0, screenZ+0.016), mtrlsVec3(x1, y1, screenZ+0.016), slatT*0.8, slatW*0.75)
		}
		if x0, y0, x1, y1, ok := mtrlsClipSegment2D(
			innerMinX, innerMinY+off+spanX, innerMaxX, innerMinY+off,
			innerMinX, innerMaxX, innerMinY, innerMaxY,
		); ok {
			bufs.cedarTimber.addBeam(mtrlsVec3(x0, y0, screenZ+0.016), mtrlsVec3(x1, y1, screenZ+0.016), slatT*0.8, slatW*0.75)
		}
	}

	// 4. Climbing flowering vines rooted in the planter soil bed & weaving up the cedar screen
	if !vines {
		return
	}

	vineCount := 3
	for v := 0; v < vineCount; v++ {
		baseFrac := (float64(v)+0.5)/float64(vineCount) - 0.5 // -0.33, 0, +0.33
		startX := baseFrac * (boxW * 0.72)
		targetX := baseFrac*(frameW*0.82) + rng.rangeF(-0.12, 0.12)
		phase := rng.rangeF(0, 2.0*math.Pi) + float64(v)*1.3
		topY := screenY1 + rng.rangeF(-0.14, 0.08)

		steps := 18
		pts := make([]math3d.Vec3, steps)
		radii := make([]float64, steps)
		for i := 0; i < steps; i++ {
			u := float64(i) / float64(steps-1)
			px := startX*(1.0-u) + targetX*u + math.Sin(u*6.0+phase)*0.075
			py := soilY + u*(topY-soilY)
			// Curve smoothly from planter soil center back to the trellis screen and weave front/back
			zBase := (1.0-math.Min(1.0, u*3.0))*0.04 + math.Min(1.0, u*3.0)*(screenZ+0.032)
			pz := zBase + math.Cos(u*7.5+phase)*0.022
			pts[i] = mtrlsVec3(px, py, pz)
			radii[i] = 0.014*(1.0-0.62*u) + 0.004
		}
		bufs.vineWood.addTube(pts, radii, 6)

		for i := 2; i < steps; i++ {
			p := pts[i]
			u := float64(i) / float64(steps-1)
			if i%2 == 0 || u > 0.45 {
				bufs.foliage.addLeafCluster(
					float64(p.X)+rng.rangeF(-0.04, 0.04),
					float64(p.Y)+rng.rangeF(-0.03, 0.04),
					float64(p.Z)+rng.rangeF(0.01, 0.05),
					rng.rangeF(0.85, 1.25), rng,
				)
			}
			if i >= 4 && i%3 == 0 {
				bufs.roseBloom.addRoseBloom(
					float64(p.X)+rng.rangeF(-0.04, 0.04),
					float64(p.Y)+rng.rangeF(-0.02, 0.04),
					float64(p.Z)+rng.rangeF(0.02, 0.06),
					rng.rangeF(0.032, 0.050), rng,
				)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mtrlsBuild(opts mtrlsOptions) (*scenemodel.Built, mtrlsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrlsDefaultStyle
	}
	if !mtrlsValidStyle(style) {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mtrlsStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if !mtrlsIsFinite(w) || w < mtrlsMinWidth || w > mtrlsMaxWidth {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: width must be in [%.1f, %.1f], got %v", mtrlsMinWidth, mtrlsMaxWidth, w)
	}
	if !mtrlsIsFinite(d) || d < mtrlsMinDepth || d > mtrlsMaxDepth {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: depth must be in [%.1f, %.1f], got %v", mtrlsMinDepth, mtrlsMaxDepth, d)
	}
	if !mtrlsIsFinite(h) || h < mtrlsMinHeight || h > mtrlsMaxHeight {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: height must be in [%.1f, %.1f], got %v", mtrlsMinHeight, mtrlsMaxHeight, h)
	}

	bufs := &mtrlsBuffers{}
	rng := mtrlsNewRNG(opts.Seed)

	switch style {
	case mtrlsStyleArch:
		mtrlsBuildArch(bufs, w, d, h, opts.Vines, rng)
	case mtrlsStyleVineyard:
		mtrlsBuildVineyard(bufs, w, d, h, opts.Vines, rng)
	case mtrlsStyleWall:
		mtrlsBuildWall(bufs, w, d, h, opts.Vines, rng)
	}

	type mtrlsSlot struct {
		name      string
		buf       *mtrlsMeshBuf
		color     [3]float64
		roughness float32
		metallic  float32
	}

	slots := []mtrlsSlot{
		{name: "trellis_timber_white", buf: &bufs.whiteTimber, color: mtrlsSRGB(0.91, 0.89, 0.84), roughness: 0.58, metallic: 0.0},
		{name: "trellis_timber_cedar", buf: &bufs.cedarTimber, color: mtrlsSRGB(0.52, 0.30, 0.17), roughness: 0.76, metallic: 0.0},
		{name: "trellis_wire_galvanized", buf: &bufs.wireMetal, color: mtrlsSRGB(0.64, 0.67, 0.70), roughness: 0.36, metallic: 0.86},
		{name: "trellis_vine_wood", buf: &bufs.vineWood, color: mtrlsSRGB(0.26, 0.18, 0.12), roughness: 0.88, metallic: 0.0},
		{name: "trellis_foliage_green", buf: &bufs.foliage, color: mtrlsSRGB(0.18, 0.38, 0.14), roughness: 0.62, metallic: 0.0},
		{name: "trellis_rose_crimson", buf: &bufs.roseBloom, color: mtrlsSRGB(0.76, 0.14, 0.22), roughness: 0.54, metallic: 0.0},
		{name: "trellis_grape_purple", buf: &bufs.grapeFruit, color: mtrlsSRGB(0.24, 0.10, 0.32), roughness: 0.34, metallic: 0.0},
		{name: "trellis_terracotta", buf: &bufs.terracotta, color: mtrlsSRGB(0.72, 0.36, 0.22), roughness: 0.72, metallic: 0.0},
		{name: "trellis_soil_dark", buf: &bufs.soilDark, color: mtrlsSRGB(0.18, 0.13, 0.09), roughness: 0.94, metallic: 0.0},
	}

	// Ground cleanly onto y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.buf.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	shiftY := float32(-minY)
	for _, sl := range slots {
		for i := range sl.buf.positions {
			sl.buf.positions[i].Y += shiftY
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.buf.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.buf.positions,
				Normals:   sl.buf.normals,
				UVs:       sl.buf.uvs,
				Indices:   authorwinding.FaceOutward(sl.buf.positions, sl.buf.normals, sl.buf.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	if len(parts) == 0 {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trellis")
	if err := root.AddChild(node); err != nil {
		return nil, mtrlsReport{}, fmt.Errorf("gen mesh trellis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trellis": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trellis",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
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

	rep := mtrlsReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Vines:     opts.Vines,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrlsCleanVec3(bMin),
		BoundsMax: mtrlsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrlsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtrellis-*.tmp")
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

func mtrlsWriteGLB(outPath string, opts mtrlsOptions) (mtrlsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrlsReport{}, errors.New("gen mesh trellis: output path is required")
	}
	built, rep, err := mtrlsBuild(opts)
	if err != nil {
		return mtrlsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrlsReport{}, fmt.Errorf("gen mesh trellis: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrlsReport{}, fmt.Errorf("gen mesh trellis: mkdir: %w", err)
	}
	if err := mtrlsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrlsReport{}, fmt.Errorf("gen mesh trellis: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
