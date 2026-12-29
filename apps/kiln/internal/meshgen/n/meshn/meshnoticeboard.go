package meshn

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
	mntbDefaultStyle = "village"
	mntbDefaultSeed  = int64(1)

	mntbMinWidth   = 0.8
	mntbMaxWidth   = 5.0
	mntbMinDepth   = 0.35
	mntbMaxDepth   = 2.5
	mntbMinHeight  = 1.4
	mntbMaxHeight  = 4.5
	mntbMaxNotices = 60
)

var MeshnoticeboardCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshnoticeboard",
	Summary: "Generate procedural public noticeboard and shrine ema-rack GLBs (village, trailhead, shrine), and bounty boards: a medieval quest board, a sheriff's wanted board and a cyberpunk bounty terminal",
	Define:  mntbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"medieval", "medieval"}, {"western", "western"}, {"cyberpunk", "cyberpunk"}},
	Command: mbnbCommand,
})

type mntbOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Notices int
	Glass   bool
	Lit     bool
	Seed    int64
}

type mntbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Notices   int        `json:"notices"`
	Glass     bool       `json:"glass"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mntbResult struct {
	clikit.Result
	mntbReport
}

func mntbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		notices int
		glass   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mntbDefaultStyle, "noticeboard `style`: village, trailhead, or shrine")
	fs.Float64Var(&width, "width", 0, "overall board `width` in meters (0 uses style default; 0.8..5.0)")
	fs.Float64Var(&depth, "depth", 0, "overall roof/shelter `depth` in meters (0 uses style default; 0.35..2.5)")
	fs.Float64Var(&height, "height", 0, "overall structure `height` in meters (0 uses style default; 1.4..4.5)")
	fs.IntVar(&notices, "notices", 0, "number of pinned `notices` or hanging ema plaques (0 uses style default; 0..60)")
	fs.BoolVar(&glass, "glass", true, "include translucent glass front pane on village and trailhead cases")
	fs.BoolVar(&lit, "lit", true, "illuminate overhead reading lamp or shrine eaves lantern")
	fs.Int64Var(&seed, "seed", mntbDefaultSeed, "deterministic PRNG `seed` for flyer/plaque placement and shake variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh noticeboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh noticeboard needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mntbValidStyle(style) {
			return clikit.Usagef("-style must be village, trailhead, or shrine, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mntbMinWidth || width > mntbMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mntbMinWidth, mntbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mntbMinDepth || depth > mntbMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mntbMinDepth, mntbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mntbMinHeight || height > mntbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mntbMinHeight, mntbMaxHeight, height)
		}
		if notices < 0 || notices > mntbMaxNotices {
			return clikit.Usagef("-notices must be in [0, %d], got %d", mntbMaxNotices, notices)
		}

		opts := mntbOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Notices: notices,
			Glass:   glass,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mntbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mntbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshnoticeboard"},
			mntbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, notices=%d, glass=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Notices, rep.Glass, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mntbValidStyle(style string) bool {
	switch style {
	case "village", "trailhead", "shrine":
		return true
	default:
		return false
	}
}

func mntbResolveOptions(in mntbOptions) (mntbOptions, error) {
	opts := in
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mntbDefaultStyle
	}
	if !mntbValidStyle(opts.Style) {
		return opts, fmt.Errorf("gen mesh noticeboard: invalid style %q", opts.Style)
	}

	var defW, defD, defH float64
	var defNotices int
	switch opts.Style {
	case "village":
		defW, defD, defH, defNotices = 1.65, 0.68, 2.35, 7
	case "trailhead":
		defW, defD, defH, defNotices = 2.05, 0.96, 2.48, 5
	case "shrine":
		defW, defD, defH, defNotices = 2.25, 0.88, 2.32, 28
		opts.Glass = false
	}

	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if opts.Notices == 0 {
		opts.Notices = defNotices
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mntbMinWidth || opts.Width > mntbMaxWidth {
		return opts, fmt.Errorf("gen mesh noticeboard: width %v out of range [%v, %v]", opts.Width, mntbMinWidth, mntbMaxWidth)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mntbMinDepth || opts.Depth > mntbMaxDepth {
		return opts, fmt.Errorf("gen mesh noticeboard: depth %v out of range [%v, %v]", opts.Depth, mntbMinDepth, mntbMaxDepth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mntbMinHeight || opts.Height > mntbMaxHeight {
		return opts, fmt.Errorf("gen mesh noticeboard: height %v out of range [%v, %v]", opts.Height, mntbMinHeight, mntbMaxHeight)
	}
	if opts.Notices < 0 || opts.Notices > mntbMaxNotices {
		return opts, fmt.Errorf("gen mesh noticeboard: notices %d out of range [0, %d]", opts.Notices, mntbMaxNotices)
	}
	return opts, nil
}

type mntbPalette struct {
	timberName  string
	timberColor [3]float32
	timberRough float32
	timberMetal float32

	shingleName  string
	shingleColor [3]float32
	shingleRough float32
	shingleMetal float32

	corkName  string
	corkColor [3]float32
	corkRough float32

	paperName  string
	paperColor [3]float32
	paperRough float32

	accentName  string
	accentColor [3]float32
	accentRough float32
	accentMetal float32

	metalName  string
	metalColor [3]float32
	metalRough float32
	metalMetal float32

	glassName  string
	glassColor [4]float32
	glassRough float32

	lampName     string
	lampColor    [3]float32
	lampEmissive [3]float32
	lampRough    float32
}

func mntbResolvePalette(style string, lit bool) mntbPalette {
	p := mntbPalette{
		timberName:   "noticeboard_oak",
		timberColor:  [3]float32{0.34, 0.22, 0.13},
		timberRough:  0.78,
		timberMetal:  0.02,
		shingleName:  "noticeboard_shingle",
		shingleColor: [3]float32{0.24, 0.25, 0.28},
		shingleRough: 0.80,
		shingleMetal: 0.06,
		corkName:     "noticeboard_cork",
		corkColor:    [3]float32{0.62, 0.45, 0.27},
		corkRough:    0.90,
		paperName:    "noticeboard_parchment",
		paperColor:   [3]float32{0.89, 0.84, 0.72},
		paperRough:   0.82,
		accentName:   "noticeboard_accent",
		accentColor:  [3]float32{0.70, 0.16, 0.14},
		accentRough:  0.62,
		accentMetal:  0.05,
		metalName:    "noticeboard_brass",
		metalColor:   [3]float32{0.74, 0.57, 0.26},
		metalRough:   0.32,
		metalMetal:   0.86,
		glassName:    "noticeboard_glass",
		glassColor:   [4]float32{0.78, 0.88, 0.92, 0.26},
		glassRough:   0.07,
		lampName:     "noticeboard_lamp",
		lampColor:    [3]float32{0.96, 0.90, 0.76},
		lampRough:    0.24,
	}

	switch style {
	case "trailhead":
		p.timberName = "trailhead_cedar"
		p.timberColor = [3]float32{0.42, 0.25, 0.15}
		p.timberRough = 0.84
		p.shingleName = "trailhead_shake"
		p.shingleColor = [3]float32{0.36, 0.26, 0.19}
		p.shingleRough = 0.86
		p.shingleMetal = 0.02
		p.corkName = "trailhead_backing"
		p.corkColor = [3]float32{0.17, 0.26, 0.19}
		p.corkRough = 0.88
		p.paperName = "trailhead_map_paper"
		p.paperColor = [3]float32{0.92, 0.90, 0.83}
		p.accentName = "trailhead_sign_green"
		p.accentColor = [3]float32{0.14, 0.36, 0.22}
		p.accentRough = 0.56
		p.metalName = "trailhead_iron"
		p.metalColor = [3]float32{0.26, 0.28, 0.30}
		p.metalRough = 0.46
		p.metalMetal = 0.80
	case "shrine":
		p.timberName = "shrine_hinoki"
		p.timberColor = [3]float32{0.56, 0.40, 0.24}
		p.timberRough = 0.74
		p.shingleName = "shrine_bark_shingle"
		p.shingleColor = [3]float32{0.20, 0.19, 0.19}
		p.shingleRough = 0.80
		p.shingleMetal = 0.05
		p.corkName = "shrine_dark_cedar"
		p.corkColor = [3]float32{0.28, 0.19, 0.13}
		p.corkRough = 0.82
		p.paperName = "shrine_ema_wood"
		p.paperColor = [3]float32{0.87, 0.76, 0.56}
		p.paperRough = 0.76
		p.accentName = "shrine_red_cord"
		p.accentColor = [3]float32{0.78, 0.14, 0.12}
		p.accentRough = 0.64
		p.metalName = "shrine_gilt_brass"
		p.metalColor = [3]float32{0.78, 0.62, 0.24}
		p.metalRough = 0.28
		p.metalMetal = 0.88
	}

	if lit {
		p.lampEmissive = [3]float32{1.85, 1.38, 0.72}
	}
	return p
}

// mntbRNG is a deterministic SplitMix64 generator.
type mntbRNG struct {
	state uint64
}

func mntbNewRNG(seed int64) *mntbRNG {
	u := uint64(seed) ^ 0x9e3779b97f4a7c15
	if u == 0 {
		u = 0xbf58476d1ce4e5b9
	}
	return &mntbRNG{state: u}
}

func (r *mntbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mntbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mntbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mntbMesh accumulates indexed triangle geometry for a single PBR material slot.
type mntbMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mntbBuilder struct {
	timber  *mntbMesh
	shingle *mntbMesh
	cork    *mntbMesh
	paper   *mntbMesh
	accent  *mntbMesh
	metal   *mntbMesh
	glass   *mntbMesh
	lamp    *mntbMesh
}

func mntbNewBuilder() *mntbBuilder {
	return &mntbBuilder{
		timber:  &mntbMesh{},
		shingle: &mntbMesh{},
		cork:    &mntbMesh{},
		paper:   &mntbMesh{},
		accent:  &mntbMesh{},
		metal:   &mntbMesh{},
		glass:   &mntbMesh{},
		lamp:    &mntbMesh{},
	}
}

func (b *mntbBuilder) allMeshes() []*mntbMesh {
	return []*mntbMesh{b.timber, b.shingle, b.cork, b.paper, b.accent, b.metal, b.glass, b.lamp}
}

func (m *mntbMesh) addVert(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mntbMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mntbMesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uScale, vScale float64) {
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, uScale, 0)
	i2 := m.addVert(p2, n, uScale, vScale)
	i3 := m.addVert(p3, n, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mntbVec(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mntbVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mntbVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mntbVecScale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mntbVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mntbVecLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
}

func mntbVecNorm(a math3d.Vec3) math3d.Vec3 {
	l := mntbVecLen(a)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mntbOrthonormalBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	w := mntbVecNorm(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mntbVecNorm(mntbVecCross(ref, w))
	v := mntbVecNorm(mntbVecCross(w, u))
	return u, v, w
}

// mntbAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mntbAddBox(m *mntbMesh, cx, cy, cz, sx, sy, sz float64) {
	mntbAddOrientedBox(
		m,
		mntbVec(cx, cy, cz),
		math3d.Vec3{X: 1},
		math3d.Vec3{Y: 1},
		math3d.Vec3{Z: 1},
		sx, sy, sz,
	)
}

// mntbAddOrientedBox adds a box with local right-handed orthonormal axes (ux, uy, uz) and full sizes (sx, sy, sz).
func mntbAddOrientedBox(m *mntbMesh, center, ux, uy, uz math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	vx := mntbVecScale(ux, hx)
	vy := mntbVecScale(uy, hy)
	vz := mntbVecScale(uz, hz)

	pt := func(ax, ay, az float64) math3d.Vec3 {
		p := center
		if ax > 0 {
			p = mntbVecAdd(p, vx)
		} else {
			p = mntbVecSub(p, vx)
		}
		if ay > 0 {
			p = mntbVecAdd(p, vy)
		} else {
			p = mntbVecSub(p, vy)
		}
		if az > 0 {
			p = mntbVecAdd(p, vz)
		} else {
			p = mntbVecSub(p, vz)
		}
		return p
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	nx := mntbVecNorm(ux)
	ny := mntbVecNorm(uy)
	nz := mntbVecNorm(uz)
	mnx := mntbVecScale(nx, -1)
	mny := mntbVecScale(ny, -1)
	mnz := mntbVecScale(nz, -1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, nz, sx, sy)
	// -Z back
	m.addQuad(p100, p000, p010, p110, mnz, sx, sy)
	// +X right
	m.addQuad(p101, p100, p110, p111, nx, sz, sy)
	// -X left
	m.addQuad(p000, p001, p011, p010, mnx, sz, sy)
	// +Y top
	m.addQuad(p011, p111, p110, p010, ny, sx, sz)
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mny, sx, sz)
}

// mntbAddCylinder adds a tapered cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func mntbAddCylinder(m *mntbMesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mntbVecSub(p1, p0)
	length := mntbVecLen(axis)
	if length < 1e-6 {
		return
	}
	u, v, w := mntbOrthonormalBasis(axis)
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nr := length / slopeLen
	nw := dr / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mntbVecAdd(mntbVecScale(u, ca), mntbVecScale(v, sa))
		n := mntbVecNorm(mntbVecAdd(mntbVecScale(radial, nr), mntbVecScale(w, nw)))
		q0 := mntbVecAdd(p0, mntbVecScale(radial, r0))
		q1 := mntbVecAdd(p1, mntbVecScale(radial, r1))
		ring0[i] = m.addVert(q0, n, t, 0)
		ring1[i] = m.addVert(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mntbVecScale(w, -1)
		c0 := m.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mntbVecAdd(mntbVecScale(u, ca), mntbVecScale(v, sa))
			q := mntbVecAdd(p0, mntbVecScale(radial, r0))
			capVerts[i] = m.addVert(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c0, capVerts[next], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		c1 := m.addVert(p1, w, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mntbVecAdd(mntbVecScale(u, ca), mntbVecScale(v, sa))
			q := mntbVecAdd(p1, mntbVecScale(radial, r1))
			capVerts[i] = m.addVert(q, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c1, capVerts[i], capVerts[next])
		}
	}
}

// mntbAddLathe revolves a 2D profile of (radius, y) pairs around vertical axis (cx, *, cz).
func mntbAddLathe(m *mntbMesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		if math.Abs(y1-y0) < 1e-6 {
			// Flat horizontal annulus or cap
			if math.Abs(r1-r0) < 1e-6 {
				continue
			}
			up := r1 < r0
			n := math3d.Vec3{Y: 1}
			if !up {
				n = math3d.Vec3{Y: -1}
			}
			for s := 0; s < segs; s++ {
				a0 := float64(s) / float64(segs) * 2.0 * math.Pi
				a1 := float64(s+1) / float64(segs) * 2.0 * math.Pi
				c0, s0 := math.Cos(a0), math.Sin(a0)
				c1, s1 := math.Cos(a1), math.Sin(a1)
				p00 := mntbVec(cx+r0*c0, y0, cz+r0*s0)
				p01 := mntbVec(cx+r0*c1, y0, cz+r0*s1)
				p10 := mntbVec(cx+r1*c0, y0, cz+r1*s0)
				p11 := mntbVec(cx+r1*c1, y0, cz+r1*s1)
				if up {
					m.addQuad(p00, p01, p11, p10, n, 1, 1)
				} else {
					m.addQuad(p01, p00, p10, p11, n, 1, 1)
				}
			}
			continue
		}
		p0 := mntbVec(cx, y0, cz)
		p1 := mntbVec(cx, y1, cz)
		mntbAddCylinder(m, p0, p1, r0, r1, segs, i == 0 && r0 > 1e-5, i == len(profile)-2 && r1 > 1e-5)
	}
}

// mntbAddTube sweeps a cylinder chain along a 3D polyline.
func mntbAddTube(m *mntbMesh, pts []math3d.Vec3, radius float64, segs int) {
	for i := 0; i < len(pts)-1; i++ {
		mntbAddCylinder(m, pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
	}
}

// mntbAddGablePrism adds a triangular prism whose ridge runs along X (front/back slopes along Z).
func mntbAddGablePrism(m *mntbMesh, cx, yBase, cz, lengthX, depthZ, ridgeH float64) {
	hx := lengthX * 0.5
	hz := depthZ * 0.5
	xL, xR := cx-hx, cx+hx
	zB, zF := cz-hz, cz+hz
	yT := yBase + ridgeH

	// Left triangle (-X)
	pLB := mntbVec(xL, yBase, zB)
	pLF := mntbVec(xL, yBase, zF)
	pLT := mntbVec(xL, yT, cz)
	nL := math3d.Vec3{X: -1}
	i0 := m.addVert(pLB, nL, 0, 0)
	i1 := m.addVert(pLF, nL, depthZ, 0)
	i2 := m.addVert(pLT, nL, hz, ridgeH)
	m.addTri(i0, i1, i2)

	// Right triangle (+X)
	pRB := mntbVec(xR, yBase, zB)
	pRF := mntbVec(xR, yBase, zF)
	pRT := mntbVec(xR, yT, cz)
	nR := math3d.Vec3{X: 1}
	j0 := m.addVert(pRF, nR, 0, 0)
	j1 := m.addVert(pRB, nR, depthZ, 0)
	j2 := m.addVert(pRT, nR, hz, ridgeH)
	m.addTri(j0, j1, j2)

	// Bottom (-Y)
	m.addQuad(pLB, pRB, pRF, pLF, math3d.Vec3{Y: -1}, lengthX, depthZ)

	// Front slope (+Z, +Y)
	nF := mntbVecNorm(mntbVec(0, hz, ridgeH))
	slopeLen := math.Hypot(hz, ridgeH)
	m.addQuad(pLF, pRF, pRT, pLT, nF, lengthX, slopeLen)

	// Back slope (-Z, +Y)
	nB := mntbVecNorm(mntbVec(0, hz, -ridgeH))
	m.addQuad(pRB, pLB, pLT, pRT, nB, lengthX, slopeLen)
}

// mntbAddPentagonPlaque builds an extruded traditional Japanese pentagonal ema wish tablet.
// Local origin is the center of the rectangular body; peak extends along +uy above +h/2 by peakH.
func mntbAddPentagonPlaque(m *mntbMesh, center, ux, uy, uz math3d.Vec3, w, h, peakH, thick float64) {
	hw := w * 0.5
	hh := h * 0.5
	ht := thick * 0.5

	// 5 2D perimeter vertices in CCW order looking down +uz:
	// 0: bottom-left, 1: bottom-right, 2: shoulder-right, 3: top-peak, 4: shoulder-left
	pts2D := [5][2]float64{
		{-hw, -hh},
		{hw, -hh},
		{hw, hh},
		{0, hh + peakH},
		{-hw, hh},
	}

	toWorld := func(x, y, z float64) math3d.Vec3 {
		p := center
		p = mntbVecAdd(p, mntbVecScale(ux, x))
		p = mntbVecAdd(p, mntbVecScale(uy, y))
		p = mntbVecAdd(p, mntbVecScale(uz, z))
		return p
	}

	nz := mntbVecNorm(uz)
	mnz := mntbVecScale(nz, -1)

	// Front face (+uz) fan from vertex 0
	var fIdx [5]uint32
	for i, pt := range pts2D {
		u := (pt[0] + hw) / w
		v := (pt[1] + hh) / (h + peakH)
		fIdx[i] = m.addVert(toWorld(pt[0], pt[1], ht), nz, u, v)
	}
	m.addTri(fIdx[0], fIdx[1], fIdx[2])
	m.addTri(fIdx[0], fIdx[2], fIdx[3])
	m.addTri(fIdx[0], fIdx[3], fIdx[4])

	// Back face (-uz) fan reversed
	var bIdx [5]uint32
	for i, pt := range pts2D {
		u := 1.0 - (pt[0]+hw)/w
		v := (pt[1] + hh) / (h + peakH)
		bIdx[i] = m.addVert(toWorld(pt[0], pt[1], -ht), mnz, u, v)
	}
	m.addTri(bIdx[0], bIdx[2], bIdx[1])
	m.addTri(bIdx[0], bIdx[3], bIdx[2])
	m.addTri(bIdx[0], bIdx[4], bIdx[3])

	// 5 perimeter side quads
	for i := 0; i < 5; i++ {
		j := (i + 1) % 5
		p0 := pts2D[i]
		p1 := pts2D[j]
		ex, ey := p1[0]-p0[0], p1[1]-p0[1]
		eLen := math.Hypot(ex, ey)
		if eLen < 1e-6 {
			continue
		}
		// Outward 2D normal for CCW polygon is (ey, -ex)
		nx2, ny2 := ey/eLen, -ex/eLen
		nSide := mntbVecNorm(mntbVecAdd(mntbVecScale(ux, nx2), mntbVecScale(uy, ny2)))
		q0 := toWorld(p0[0], p0[1], -ht)
		q1 := toWorld(p1[0], p1[1], -ht)
		q2 := toWorld(p1[0], p1[1], ht)
		q3 := toWorld(p0[0], p0[1], ht)
		m.addQuad(q0, q1, q2, q3, nSide, eLen, thick)
	}
}

// mntbBuildVillage constructs a classic European/fantasy town-square glass-fronted wooden bulletin kiosk.
func mntbBuildVillage(b *mntbBuilder, opts mntbOptions, rng *mntbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	postSpan := W * 0.80
	postX := postSpan * 0.5
	postR := math.Min(0.065, W*0.045)
	roofPeakY := H
	roofRidgeH := math.Min(0.46, math.Max(0.28, D*0.56))
	eaveY := roofPeakY - roofRidgeH
	caseTopY := eaveY - 0.08
	caseH := math.Min(1.08, math.Max(0.68, eaveY*0.54))
	caseBotY := caseTopY - caseH
	if caseBotY < 0.72 {
		caseBotY = 0.72
		caseH = caseTopY - caseBotY
	}
	caseCY := (caseBotY + caseTopY) * 0.5
	caseW := postSpan - postR*2.2
	caseD := 0.14

	// Grounded iron/stone stepped post plinths + turned oak posts.
	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Stepped iron base shoe at y = 0
		mntbAddBox(b.metal, px, 0.04, 0, postR*3.4, 0.08, postR*3.4)
		mntbAddBox(b.metal, px, 0.10, 0, postR*2.7, 0.04, postR*2.7)

		// Lathe-turned oak post with decorative waist & capital rings
		prof := [][2]float64{
			{postR * 1.15, 0.12},
			{postR * 1.15, 0.24},
			{postR * 0.96, 0.28},
			{postR * 1.04, 0.34},
			{postR * 0.90, 0.42},
			{postR * 0.90, caseBotY - 0.06},
			{postR * 1.14, caseBotY - 0.02},
			{postR * 1.14, caseBotY + 0.04},
			{postR * 0.96, caseBotY + 0.08},
			{postR * 0.96, caseTopY - 0.05},
			{postR * 1.16, caseTopY},
			{postR * 1.16, caseTopY + 0.05},
			{postR * 0.95, caseTopY + 0.08},
			{postR * 1.05, eaveY + 0.02},
		}
		mntbAddLathe(b.timber, px, 0, prof, 12)

		// Angled knee braces supporting roof overhang
		braceTop := mntbVec(px, eaveY-0.02, 0)
		braceIn := mntbVec(px-side*0.20, eaveY-0.02, 0)
		braceDown := mntbVec(px, eaveY-0.24, 0)
		mntbAddCylinder(b.timber, braceDown, braceIn, postR*0.42, postR*0.42, 8, true, true)
		// Front & back eave brackets
		for _, zs := range []float64{-1, 1} {
			pA := mntbVec(px, eaveY-0.22, 0)
			pB := mntbVec(px, eaveY-0.02, zs*(D*0.36))
			mntbAddCylinder(b.timber, pA, pB, postR*0.38, postR*0.38, 8, true, true)
		}
		_ = braceTop
	}

	// Lower decorative apron beam & finial drops between posts.
	apronY := caseBotY - 0.10
	mntbAddBox(b.timber, 0, apronY, 0, postSpan, 0.07, 0.08)
	for _, fx := range []float64{-postX * 0.55, 0, postX * 0.55} {
		finial := [][2]float64{
			{0.008, apronY - 0.14},
			{0.026, apronY - 0.09},
			{0.014, apronY - 0.05},
			{0.024, apronY - 0.03},
		}
		mntbAddLathe(b.timber, fx, 0, finial, 10)
	}

	// Bulletin display box (recessed oak cabinet).
	frameT := 0.065
	// Back wood board
	mntbAddBox(b.timber, 0, caseCY, -caseD*0.5+0.015, caseW, caseH, 0.03)
	// Outer cabinet walls (top, bottom, left, right)
	mntbAddBox(b.timber, 0, caseTopY-frameT*0.5, 0, caseW, frameT, caseD)
	mntbAddBox(b.timber, 0, caseBotY+frameT*0.5, 0, caseW, frameT, caseD)
	mntbAddBox(b.timber, -caseW*0.5+frameT*0.5, caseCY, 0, frameT, caseH-frameT*2, caseD)
	mntbAddBox(b.timber, caseW*0.5-frameT*0.5, caseCY, 0, frameT, caseH-frameT*2, caseD)

	// Molded decorative sill & header trim
	mntbAddBox(b.timber, 0, caseBotY-0.01, 0.015, caseW+0.07, 0.04, caseD+0.05)
	mntbAddBox(b.timber, 0, caseTopY+0.015, 0.015, caseW+0.08, 0.045, caseD+0.06)

	// Brass corner L-brackets on the display frame
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			bx := sx * (caseW*0.5 - 0.025)
			by := caseCY + sy*(caseH*0.5-0.025)
			mntbAddBox(b.metal, bx, by, caseD*0.5+0.006, 0.055, 0.055, 0.012)
		}
	}

	// Corkboard interior backing
	corkW := caseW - frameT*2 - 0.01
	corkH := caseH - frameT*2 - 0.01
	corkZ := -0.015
	mntbAddBox(b.cork, 0, caseCY, corkZ, corkW, corkH, 0.022)

	// Pinned village map sheet & flyers on corkboard
	paperBaseZ := corkZ + 0.014
	if opts.Notices > 0 {
		// Featured town map sheet on the left/center-left
		mapW := math.Min(corkW*0.36, 0.42)
		mapH := math.Min(corkH*0.52, 0.44)
		mapX := -corkW*0.24 + rng.rangeF(-0.02, 0.02)
		mapY := caseCY + rng.rangeF(-0.04, 0.05)
		mapTilt := rng.rangeF(-0.04, 0.04)
		ux := mntbVec(math.Cos(mapTilt), math.Sin(mapTilt), 0)
		uy := mntbVec(-math.Sin(mapTilt), math.Cos(mapTilt), 0)
		uz := math3d.Vec3{Z: 1}
		mntbAddOrientedBox(b.paper, mntbVec(mapX, mapY, paperBaseZ+0.003), ux, uy, uz, mapW, mapH, 0.004)
		// Wax seal & ribbon border accent on map
		mntbAddOrientedBox(b.accent, mntbVec(mapX, mapY-mapH*0.32, paperBaseZ+0.006), ux, uy, uz, mapW*0.72, 0.016, 0.003)
		mntbAddCylinder(b.accent, mntbVec(mapX+mapW*0.28, mapY-mapH*0.30, paperBaseZ+0.005), mntbVec(mapX+mapW*0.28, mapY-mapH*0.30, paperBaseZ+0.011), 0.016, 0.014, 10, false, true)
		// Brass corner pins on map
		for _, pxOff := range []float64{-mapW * 0.42, mapW * 0.42} {
			pinP := mntbVecAdd(mntbVec(mapX, mapY, paperBaseZ+0.005), mntbVecAdd(mntbVecScale(ux, pxOff), mntbVecScale(uy, mapH*0.42)))
			mntbAddCylinder(b.metal, pinP, mntbVecAdd(pinP, mntbVec(0, 0, 0.012)), 0.007, 0.005, 8, false, true)
		}

		// Remaining pinned notices arranged across the corkboard
		rem := opts.Notices - 1
		if rem > 0 {
			cols := int(math.Ceil(math.Sqrt(float64(rem) * (corkW / math.Max(0.2, corkH)))))
			if cols < 2 {
				cols = 2
			}
			rows := int(math.Ceil(float64(rem) / float64(cols)))
			for i := 0; i < rem; i++ {
				col := i % cols
				row := i / cols
				// Concentrate notices more on the right and top/bottom around the map
				fx := -corkW*0.38 + (float64(col)+0.5)/float64(cols)*corkW*0.78 + rng.rangeF(-0.04, 0.04)
				fy := caseCY + corkH*0.38 - (float64(row)+0.5)/float64(rows)*corkH*0.76 + rng.rangeF(-0.03, 0.03)
				fw := math.Min(corkW*0.26, rng.rangeF(0.14, 0.24))
				fh := math.Min(corkH*0.38, rng.rangeF(0.17, 0.28))
				// Clamp inside cork bounds
				fx = math.Max(-corkW*0.48+fw*0.5, math.Min(corkW*0.48-fw*0.5, fx))
				fy = math.Max(caseCY-corkH*0.48+fh*0.5, math.Min(caseCY+corkH*0.48-fh*0.5, fy))
				fz := paperBaseZ + 0.007 + float64(i%5)*0.0018
				tilt := rng.rangeF(-0.14, 0.14)
				nux := mntbVec(math.Cos(tilt), math.Sin(tilt), 0)
				nuy := mntbVec(-math.Sin(tilt), math.Cos(tilt), 0)
				mntbAddOrientedBox(b.paper, mntbVec(fx, fy, fz), nux, nuy, uz, fw, fh, 0.003)

				// Occasional red header strip or seal
				if i%3 == 0 {
					stripP := mntbVecAdd(mntbVec(fx, fy, fz+0.0022), mntbVecScale(nuy, fh*0.34))
					mntbAddOrientedBox(b.accent, stripP, nux, nuy, uz, fw*0.78, 0.014, 0.002)
				}
				// Pushpin at top center of flyer
				pinP := mntbVecAdd(mntbVec(fx, fy, fz+0.002), mntbVecScale(nuy, fh*0.40))
				pinMesh := b.accent
				if i%2 == 0 {
					pinMesh = b.metal
				}
				mntbAddCylinder(pinMesh, pinP, mntbVecAdd(pinP, mntbVec(0, 0, 0.011)), 0.007, 0.005, 8, false, true)
			}
		}
	}

	// Hinged glazed door frame on the front
	doorZ := caseD*0.5 - 0.012
	doorBar := 0.032
	mntbAddBox(b.timber, 0, caseTopY-frameT-doorBar*0.5, doorZ, corkW, doorBar, 0.022)
	mntbAddBox(b.timber, 0, caseBotY+frameT+doorBar*0.5, doorZ, corkW, doorBar, 0.022)
	mntbAddBox(b.timber, -corkW*0.5+doorBar*0.5, caseCY, doorZ, doorBar, corkH-doorBar*2, 0.022)
	mntbAddBox(b.timber, corkW*0.5-doorBar*0.5, caseCY, doorZ, doorBar, corkH-doorBar*2, 0.022)
	// Brass hinges (left) and brass latch clasp (right)
	for _, hy := range []float64{caseCY - corkH*0.30, caseCY + corkH*0.30} {
		mntbAddCylinder(b.metal, mntbVec(-corkW*0.5-0.006, hy-0.032, doorZ+0.012), mntbVec(-corkW*0.5-0.006, hy+0.032, doorZ+0.012), 0.009, 0.009, 8, true, true)
	}
	mntbAddBox(b.metal, corkW*0.5-0.012, caseCY, doorZ+0.016, 0.028, 0.055, 0.016)

	if opts.Glass {
		mntbAddBox(b.glass, 0, caseCY, doorZ, corkW-doorBar*2+0.006, corkH-doorBar*2+0.006, 0.006)
	}

	// Pitched gabled roof with layered shingle courses
	roofW := W
	roofD := D
	// Structural timber gable prism inside roof
	mntbAddGablePrism(b.timber, 0, eaveY, 0, roofW-0.06, roofD-0.08, roofRidgeH-0.04)
	// Gable bargeboard trims on left & right ends
	slopeAngle := math.Atan2(roofRidgeH, roofD*0.5)
	slopeLen := math.Hypot(roofD*0.5, roofRidgeH) + 0.04
	for _, sideZ := range []float64{-1, 1} {
		// Basis for sloped roof plane: ux = +X, uy = outward roof normal, uz = down-slope
		cosA, sinA := math.Cos(slopeAngle), math.Sin(slopeAngle)
		ux := math3d.Vec3{X: 1}
		uy := mntbVec(0, cosA, sideZ*sinA)
		uz := mntbVec(0, -sinA, sideZ*cosA)

		// Main roof sheathing slab
		midY := eaveY + roofRidgeH*0.5
		midZ := sideZ * (roofD * 0.25)
		mntbAddOrientedBox(b.timber, mntbVec(0, midY, midZ), ux, uy, uz, roofW, 0.035, slopeLen)

		// Overlapping horizontal courses of roof shingles
		courses := 5
		courseLen := slopeLen / float64(courses)
		for c := 0; c < courses; c++ {
			t := (float64(c) + 0.5) / float64(courses)
			distFromRidge := (float64(c) + 0.5) * courseLen
			cy := roofPeakY - distFromRidge*sinA + 0.028*cosA
			cz := sideZ * (distFromRidge*cosA + 0.028*sinA)
			// Slight pitch lift for overlapping shingle step
			mntbAddOrientedBox(b.shingle, mntbVec(0, cy, cz), ux, uy, uz, roofW+0.02, 0.018, courseLen*1.12)
			_ = t
		}
	}
	// Timber ridge beam + brass ridge cap & end finials
	mntbAddBox(b.timber, 0, roofPeakY+0.012, 0, roofW+0.04, 0.055, 0.065)
	mntbAddBox(b.metal, 0, roofPeakY+0.045, 0, roofW+0.05, 0.018, 0.075)
	for _, sx := range []float64{-1, 1} {
		mntbAddCylinder(b.metal, mntbVec(sx*(roofW*0.5), roofPeakY+0.04, 0), mntbVec(sx*(roofW*0.5), roofPeakY+0.13, 0), 0.022, 0.004, 10, true, true)
	}

	// Small brass gooseneck reading lamp mounted above center of board
	lampBaseY := caseTopY + 0.025
	lampZ0 := caseD*0.5 + 0.02
	mntbAddCylinder(b.metal, mntbVec(0, lampBaseY, lampZ0-0.01), mntbVec(0, lampBaseY, lampZ0+0.02), 0.032, 0.026, 10, true, true)
	armPts := []math3d.Vec3{
		mntbVec(0, lampBaseY, lampZ0+0.015),
		mntbVec(0, lampBaseY+0.04, lampZ0+0.11),
		mntbVec(0, lampBaseY+0.055, lampZ0+0.21),
		mntbVec(0, lampBaseY+0.01, lampZ0+0.27),
		mntbVec(0, lampBaseY-0.04, lampZ0+0.28),
	}
	mntbAddTube(b.metal, armPts, 0.010, 8)
	// Conical brass lampshade
	shadeX, shadeZ := 0.0, lampZ0+0.28
	shadeTopY := lampBaseY - 0.035
	shadeProf := [][2]float64{
		{0.088, shadeTopY - 0.075},
		{0.055, shadeTopY - 0.032},
		{0.022, shadeTopY},
	}
	mntbAddLathe(b.metal, shadeX, shadeZ, shadeProf, 14)
	// Warm glowing bulb nestled under shade
	bulbProf := [][2]float64{
		{0.004, shadeTopY - 0.088},
		{0.026, shadeTopY - 0.072},
		{0.028, shadeTopY - 0.052},
		{0.014, shadeTopY - 0.036},
	}
	mntbAddLathe(b.lamp, shadeX, shadeZ, bulbProf, 12)
}

// mntbBuildTrailhead constructs a national-park timber trail-map shelter board with heavy log posts,
// cedar shake roof, glass map case, brochure dispenser box, and trail sign plaque.
func mntbBuildTrailhead(b *mntbBuilder, opts mntbOptions, rng *mntbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	postSpan := W * 0.78
	postX := postSpan * 0.5
	logR := math.Min(0.095, W*0.055)
	roofPeakY := H
	roofRidgeH := math.Min(0.48, math.Max(0.30, D*0.44))
	eaveY := roofPeakY - roofRidgeH

	headerY := eaveY - 0.16
	caseTopY := headerY - 0.14
	caseH := math.Min(1.06, math.Max(0.68, eaveY*0.48))
	caseBotY := caseTopY - caseH
	if caseBotY < 0.72 {
		caseBotY = 0.72
		caseH = caseTopY - caseBotY
	}
	caseCY := (caseBotY + caseTopY) * 0.5
	caseW := postSpan - logR*2.3
	caseD := 0.15

	// Heavy cylindrical peeled-cedar log posts with stone/iron anchor footings
	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Iron/stone ground footing bracket
		mntbAddBox(b.metal, px, 0.05, 0, logR*2.8, 0.10, logR*2.8)
		mntbAddBox(b.metal, px, 0.14, 0, logR*2.25, 0.08, logR*2.25)
		// Slightly tapered heavy cedar log post
		mntbAddCylinder(b.timber, mntbVec(px, 0.08, 0), mntbVec(px, eaveY+0.08, 0), logR, logR*0.92, 12, true, true)
		// Heavy angled timber knee braces (inward & front/back for deep shelter overhang)
		mntbAddCylinder(b.timber, mntbVec(px, eaveY-0.34, 0), mntbVec(px-side*0.28, eaveY-0.02, 0), logR*0.46, logR*0.44, 10, true, true)
		for _, zs := range []float64{-1, 1} {
			mntbAddCylinder(b.timber, mntbVec(px, eaveY-0.32, 0), mntbVec(px, eaveY-0.02, zs*D*0.38), logR*0.44, logR*0.42, 10, true, true)
		}
		// Iron bolt plates at brace joints
		mntbAddBox(b.metal, px, eaveY-0.33, logR*0.92, 0.06, 0.06, 0.015)
	}

	// Lower tie rail & upper header beam spanning between log posts
	mntbAddCylinder(b.timber, mntbVec(-postX-0.06, caseBotY-0.12, 0), mntbVec(postX+0.06, caseBotY-0.12, 0), logR*0.52, logR*0.52, 10, true, true)
	mntbAddBox(b.timber, 0, eaveY-0.03, 0, postSpan+0.26, 0.10, 0.12)

	// National-park trail sign header plaque above the map case
	signW := caseW * 0.92
	signH := 0.20
	mntbAddBox(b.timber, 0, headerY, 0.02, signW+0.06, signH+0.04, 0.06)
	mntbAddBox(b.accent, 0, headerY, 0.052, signW, signH, 0.016)
	// Raised light wood lettering bar strips on trail sign
	mntbAddBox(b.paper, 0, headerY+0.032, 0.063, signW*0.72, 0.026, 0.008)
	mntbAddBox(b.paper, 0, headerY-0.032, 0.063, signW*0.48, 0.018, 0.008)

	// Heavy cedar map display case
	frameT := 0.075
	mntbAddBox(b.timber, 0, caseCY, -caseD*0.5+0.018, caseW, caseH, 0.036)
	mntbAddBox(b.timber, 0, caseTopY-frameT*0.5, 0, caseW, frameT, caseD)
	mntbAddBox(b.timber, 0, caseBotY+frameT*0.5, 0, caseW, frameT, caseD)
	mntbAddBox(b.timber, -caseW*0.5+frameT*0.5, caseCY, 0, frameT, caseH-frameT*2, caseD)
	mntbAddBox(b.timber, caseW*0.5-frameT*0.5, caseCY, 0, frameT, caseH-frameT*2, caseD)
	// Iron corner straps & bottom padlock hasp
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			mntbAddBox(b.metal, sx*(caseW*0.5-0.03), caseCY+sy*(caseH*0.5-0.03), caseD*0.5+0.006, 0.065, 0.065, 0.012)
		}
	}
	mntbAddBox(b.metal, 0, caseBotY+0.025, caseD*0.5+0.015, 0.042, 0.058, 0.022)

	// Dark green park backing board inside case
	backW := caseW - frameT*2 - 0.01
	backH := caseH - frameT*2 - 0.01
	backZ := -0.014
	mntbAddBox(b.cork, 0, caseCY, backZ, backW, backH, 0.022)

	// Large centerpiece topographic trail map + side safety bulletins
	paperZ := backZ + 0.015
	if opts.Notices > 0 {
		mapW := backW * 0.56
		mapH := backH * 0.84
		mapX := -backW * 0.16
		mntbAddBox(b.paper, mapX, caseCY, paperZ+0.002, mapW, mapH, 0.005)
		// Topographic trail route & legend strips on map
		mntbAddBox(b.accent, mapX, caseCY+mapH*0.41, paperZ+0.006, mapW*0.92, 0.038, 0.003)
		mntbAddBox(b.accent, mapX-mapW*0.26, caseCY-mapH*0.34, paperZ+0.006, mapW*0.36, mapH*0.18, 0.003)
		// Diagonal trail line across map
		trailA := mntbVec(mapX-mapW*0.34, caseCY-mapH*0.12, paperZ+0.007)
		trailB := mntbVec(mapX+mapW*0.02, caseCY+mapH*0.08, paperZ+0.007)
		trailC := mntbVec(mapX+mapW*0.34, caseCY+mapH*0.24, paperZ+0.007)
		mntbAddTube(b.accent, []math3d.Vec3{trailA, trailB, trailC}, 0.008, 6)

		// Park safety & wildlife notices stacked on right side
		rem := opts.Notices - 1
		if rem > 0 {
			colX := backW * 0.30
			slotH := (backH * 0.86) / float64(rem)
			for i := 0; i < rem; i++ {
				ny := caseCY + backH*0.43 - (float64(i)+0.5)*slotH + rng.rangeF(-0.012, 0.012)
				nw := math.Min(backW*0.32, rng.rangeF(0.20, 0.30))
				nh := math.Min(slotH*0.82, 0.24)
				nx := colX + rng.rangeF(-0.025, 0.025)
				tilt := rng.rangeF(-0.05, 0.05)
				nux := mntbVec(math.Cos(tilt), math.Sin(tilt), 0)
				nuy := mntbVec(-math.Sin(tilt), math.Cos(tilt), 0)
				nz := math3d.Vec3{Z: 1}
				mntbAddOrientedBox(b.paper, mntbVec(nx, ny, paperZ+0.004+float64(i%3)*0.0015), nux, nuy, nz, nw, nh, 0.003)
				// Header bar on bulletin
				hdrP := mntbVecAdd(mntbVec(nx, ny, paperZ+0.007+float64(i%3)*0.0015), mntbVecScale(nuy, nh*0.35))
				mntbAddOrientedBox(b.accent, hdrP, nux, nuy, nz, nw*0.86, 0.018, 0.002)
			}
		}
	}

	if opts.Glass {
		mntbAddBox(b.glass, 0, caseCY, caseD*0.5-0.014, backW+0.01, backH+0.01, 0.007)
	}

	// Brochure dispenser box mounted on the right log post
	boxX := postX + logR + 0.085
	boxY := caseBotY + 0.20
	boxZ := 0.05
	mntbAddBox(b.timber, boxX, boxY, boxZ, 0.16, 0.26, 0.10)
	// Angled flip-lid
	lidTilt := -0.22
	lux := math3d.Vec3{X: 1}
	luy := mntbVec(0, math.Cos(lidTilt), -math.Sin(lidTilt))
	luz := mntbVec(0, math.Sin(lidTilt), math.Cos(lidTilt))
	mntbAddOrientedBox(b.timber, mntbVec(boxX, boxY+0.14, boxZ+0.01), lux, luy, luz, 0.18, 0.022, 0.13)
	// Iron mounting strap around right post
	mntbAddBox(b.metal, postX+logR*0.65, boxY, boxZ, logR*1.5, 0.032, 0.08)
	// Stack of folded trail brochures peeking out
	for k := 0; k < 3; k++ {
		mntbAddBox(b.paper, boxX, boxY+0.05, boxZ+0.022-float64(k)*0.012, 0.115, 0.19, 0.007)
	}

	// Deep overhanging cedar shake shelter roof with exposed rafters
	roofW := W
	roofD := D
	slopeAngle := math.Atan2(roofRidgeH, roofD*0.5)
	slopeLen := math.Hypot(roofD*0.5, roofRidgeH) + 0.06
	cosA, sinA := math.Cos(slopeAngle), math.Sin(slopeAngle)

	// Exposed timber rafters running across roof width
	numRafters := 5
	for i := 0; i < numRafters; i++ {
		rx := -roofW*0.44 + float64(i)/float64(numRafters-1)*roofW*0.88
		for _, sideZ := range []float64{-1, 1} {
			pTop := mntbVec(rx, roofPeakY-0.04, 0)
			pEave := mntbVec(rx, eaveY-0.02, sideZ*roofD*0.48)
			mntbAddCylinder(b.timber, pTop, pEave, 0.032, 0.030, 8, true, true)
		}
	}

	// Roof decking + staggered split cedar shakes
	for _, sideZ := range []float64{-1, 1} {
		ux := math3d.Vec3{X: 1}
		uy := mntbVec(0, cosA, sideZ*sinA)
		uz := mntbVec(0, -sinA, sideZ*cosA)

		midY := eaveY + roofRidgeH*0.5
		midZ := sideZ * (roofD * 0.25)
		mntbAddOrientedBox(b.timber, mntbVec(0, midY, midZ), ux, uy, uz, roofW, 0.038, slopeLen)

		// Individual staggered cedar shakes across courses for authentic texture
		courses := 5
		shakesPerCourse := int(math.Max(6, math.Round(roofW/0.22)))
		courseLen := slopeLen / float64(courses)
		shakeW := (roofW + 0.02) / float64(shakesPerCourse)
		for c := 0; c < courses; c++ {
			distFromRidge := (float64(c) + 0.5) * courseLen
			for s := 0; s < shakesPerCourse; s++ {
				sx := -(roofW+0.02)*0.5 + (float64(s)+0.5)*shakeW
				jitterD := rng.rangeF(-0.012, 0.012)
				thick := rng.rangeF(0.016, 0.026)
				cy := roofPeakY - (distFromRidge+jitterD)*sinA + 0.032*cosA
				cz := sideZ * ((distFromRidge+jitterD)*cosA + 0.032*sinA)
				mntbAddOrientedBox(b.shingle, mntbVec(sx, cy, cz), ux, uy, uz, shakeW*0.95, thick, courseLen*1.12)
			}
		}
	}
	// Heavy cedar ridge cap
	mntbAddBox(b.timber, 0, roofPeakY+0.025, 0, roofW+0.06, 0.068, 0.095)

	// Rugged hooded park lamp under front eave
	lampY := eaveY - 0.04
	lampZ := D*0.32 + 0.04
	mntbAddCylinder(b.metal, mntbVec(0, lampY+0.05, lampZ), mntbVec(0, lampY-0.02, lampZ), 0.014, 0.014, 8, true, true)
	hoodProf := [][2]float64{
		{0.105, lampY - 0.07},
		{0.065, lampY - 0.03},
		{0.024, lampY - 0.01},
	}
	mntbAddLathe(b.metal, 0, lampZ, hoodProf, 12)
	bulbProf := [][2]float64{
		{0.006, lampY - 0.095},
		{0.032, lampY - 0.075},
		{0.032, lampY - 0.052},
		{0.018, lampY - 0.035},
	}
	mntbAddLathe(b.lamp, 0, lampZ, bulbProf, 10)
}

// mntbBuildShrine constructs a traditional Japanese Shinto shrine wooden ema-kake wish-plaque rack
// with curved shingled eaves and rows of horizontal crossbars hung with pentagonal wooden wish tablets on red cords.
func mntbBuildShrine(b *mntbBuilder, opts mntbOptions, rng *mntbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	postSpan := W * 0.76
	postX := postSpan * 0.5
	postW := math.Min(0.11, W*0.052)
	roofPeakY := H
	roofRidgeH := math.Min(0.46, math.Max(0.28, D*0.44))
	eaveY := roofPeakY - roofRidgeH

	// Stepped dark stone/metal foundation shoes & square chamfered hinoki posts
	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Stepped dark stone base plinth at y = 0
		mntbAddBox(b.shingle, px, 0.045, 0, postW*2.2, 0.09, postW*2.2)
		mntbAddBox(b.shingle, px, 0.11, 0, postW*1.65, 0.04, postW*1.65)
		// Gilt brass base collar (kazari-kanagu)
		mntbAddBox(b.metal, px, 0.16, 0, postW*1.12, 0.06, postW*1.12)
		// Main hinoki cypress vertical post
		mntbAddBox(b.timber, px, (0.14+eaveY)*0.5, 0, postW, eaveY-0.14, postW)
		// Top brass collar under lintel
		mntbAddBox(b.metal, px, eaveY-0.08, 0, postW*1.12, 0.05, postW*1.12)

		// Front/back eave support brackets (hijiki)
		mntbAddBox(b.timber, px, eaveY-0.04, 0, postW*0.85, 0.075, D*0.64)
		for _, zs := range []float64{-1, 1} {
			mntbAddCylinder(b.timber, mntbVec(px, eaveY-0.22, 0), mntbVec(px, eaveY-0.05, zs*D*0.26), postW*0.30, postW*0.28, 8, true, true)
		}
	}

	// Lower tie beam (nuki) & upper double shrine lintels (kasagi / shimaki)
	lowerBeamY := 0.42
	mntbAddBox(b.timber, 0, lowerBeamY, 0, postSpan+0.34, 0.075, postW*0.78)
	// Decorative gilt end-caps on tie beam
	for _, side := range []float64{-1, 1} {
		mntbAddBox(b.metal, side*(postSpan*0.5+0.17), lowerBeamY, 0, 0.018, 0.082, postW*0.84)
	}
	// Upper lintel beam & red shrine trim band
	mntbAddBox(b.timber, 0, eaveY-0.06, 0, postSpan+0.42, 0.09, postW*1.05)
	mntbAddBox(b.accent, 0, eaveY-0.115, 0, postSpan+0.32, 0.028, postW*0.88)

	// Open wooden backing slats (subtle rear lattice behind the ema rows)
	rackBotY := lowerBeamY + 0.16
	rackTopY := eaveY - 0.24
	rackH := rackTopY - rackBotY
	rackW := postSpan - postW*1.3

	// Horizontal wooden crossbars for hanging ema plaques
	numRows := 4
	if rackH < 0.95 {
		numRows = 3
	}
	rowYs := make([]float64, numRows)
	for r := 0; r < numRows; r++ {
		t := (float64(r) + 0.35) / float64(numRows)
		ry := rackTopY - t*rackH
		rowYs[r] = ry
		// Front and back horizontal peg rails
		mntbAddBox(b.timber, 0, ry, 0.032, rackW+postW*0.6, 0.032, 0.028)
		mntbAddBox(b.cork, 0, ry, -0.032, rackW+postW*0.6, 0.028, 0.024)
	}

	// Hang pentagonal wooden ema wish tablets on red cords across the crossbars
	if opts.Notices > 0 {
		perRow := int(math.Ceil(float64(opts.Notices) / float64(numRows)))
		if perRow < 1 {
			perRow = 1
		}
		emaW := math.Min(0.145, (rackW*0.92)/float64(perRow)*1.08)
		emaW = math.Max(0.085, emaW)
		emaH := emaW * 0.62
		emaPeakH := emaW * 0.24
		emaThick := 0.011

		placed := 0
		for r := 0; r < numRows && placed < opts.Notices; r++ {
			barY := rowYs[r]
			rowCount := perRow
			if opts.Notices-placed < rowCount {
				rowCount = opts.Notices - placed
			}
			usableW := rackW - emaW*0.9
			for c := 0; c < rowCount; c++ {
				var frac float64
				if rowCount == 1 {
					frac = 0.5
				} else {
					frac = float64(c) / float64(rowCount-1)
				}
				px := -usableW*0.5 + frac*usableW + rng.rangeF(-0.012, 0.012)
				cordDrop := rng.rangeF(0.045, 0.072)
				// Slight alternating Z offset so overlapping plaques don't z-fight
				pz := 0.042 + float64((r+c)%2)*0.016 + rng.rangeF(-0.004, 0.004)
				plaqueCY := barY - cordDrop - emaH*0.5 - emaPeakH*0.65

				// Small brass peg on crossbar
				mntbAddCylinder(b.metal, mntbVec(px, barY, 0.044), mntbVec(px, barY, 0.062), 0.0045, 0.0045, 6, false, true)

				// Natural hand-hung yaw & roll variation
				yaw := rng.rangeF(-0.18, 0.18)
				roll := rng.rangeF(-0.09, 0.09)
				cy, sy := math.Cos(yaw), math.Sin(yaw)
				cr, sr := math.Cos(roll), math.Sin(roll)
				// Combined basis: rotate around Z by roll, then around Y by yaw
				ux := mntbVecNorm(mntbVec(cy*cr, sr, -sy*cr))
				uy := mntbVecNorm(mntbVec(-cy*sr, cr, sy*sr))
				uz := mntbVecNorm(mntbVecCross(ux, uy))

				center := mntbVec(px, plaqueCY, pz)
				mntbAddPentagonPlaque(b.paper, center, ux, uy, uz, emaW, emaH, emaPeakH, emaThick)

				// Subtle decorative crest/stamp strip on front of some ema tablets
				if (placed+r)%2 == 0 {
					stampP := mntbVecAdd(center, mntbVecAdd(mntbVecScale(uz, emaThick*0.5+0.0015), mntbVecScale(uy, emaH*0.08)))
					mntbAddOrientedBox(b.accent, stampP, ux, uy, uz, emaW*0.24, emaH*0.28, 0.002)
				}

				// Red hanging cord loop from crossbar peg to top hole of ema tablet
				holeP := mntbVecAdd(center, mntbVecScale(uy, emaH*0.5+emaPeakH*0.55))
				pegP := mntbVec(px, barY+0.004, 0.052)
				midY := float64(pegP.Y+holeP.Y) * 0.5
				midZ := float64(pegP.Z+holeP.Z)*0.5 + 0.004
				midL := mntbVec(px-0.008, midY, midZ)
				midR := mntbVec(px+0.008, midY, midZ)
				mntbAddTube(b.accent, []math3d.Vec3{pegP, midL, holeP}, 0.0032, 6)
				mntbAddTube(b.accent, []math3d.Vec3{pegP, midR, holeP}, 0.0032, 6)
				// Small red cord knot at peg
				mntbAddBox(b.accent, px, barY+0.012, 0.050, 0.014, 0.012, 0.014)

				placed++
			}
		}
	}

	// Curved Japanese shingled shrine roof (parabolic concave slope)
	roofW := W
	roofD := D
	halfD := roofD * 0.5
	segs := 5
	// Exposed underside rafters (taruki)
	numRafters := 7
	for i := 0; i < numRafters; i++ {
		rx := -roofW*0.46 + float64(i)/float64(numRafters-1)*roofW*0.92
		for _, sideZ := range []float64{-1, 1} {
			var rPts []math3d.Vec3
			for s := 0; s <= segs; s++ {
				t := float64(s) / float64(segs)
				z := sideZ * t * halfD
				// Concave parabolic sag: steep near ridge, flattening toward upturned eave
				y := roofPeakY - roofRidgeH*(1.0-math.Pow(1.0-t, 1.65)) - 0.045
				rPts = append(rPts, mntbVec(rx, y, z))
			}
			mntbAddTube(b.timber, rPts, 0.020, 6)
		}
	}

	// Curved shingled roof panels on front & back
	for _, sideZ := range []float64{-1, 1} {
		for s := 0; s < segs; s++ {
			t0 := float64(s) / float64(segs)
			t1 := float64(s+1) / float64(segs)
			z0, z1 := sideZ*t0*halfD, sideZ*t1*halfD
			y0 := roofPeakY - roofRidgeH*(1.0-math.Pow(1.0-t0, 1.65))
			y1 := roofPeakY - roofRidgeH*(1.0-math.Pow(1.0-t1, 1.65))
			dz := z1 - z0
			dy := y1 - y0
			segLen := math.Hypot(dz, dy)
			uz := mntbVecNorm(mntbVec(0, dy, dz))
			ux := math3d.Vec3{X: 1}
			uy := mntbVecNorm(mntbVecCross(uz, ux))
			if uy.Y < 0 {
				uy = mntbVecScale(uy, -1)
				uz = mntbVecScale(uz, -1)
			}
			mid := mntbVec(0, (y0+y1)*0.5, (z0+z1)*0.5)
			// Timber underside sheathing
			mntbAddOrientedBox(b.timber, mid, ux, uy, uz, roofW, 0.026, segLen+0.015)
			// Layered dark shrine bark shingles on top
			shinglePos := mntbVecAdd(mid, mntbVecScale(uy, 0.022))
			mntbAddOrientedBox(b.shingle, shinglePos, ux, uy, uz, roofW+0.03, 0.022, segLen*1.08)
		}
	}

	// Gable end triangular fascia & upturned bargeboards
	mntbAddGablePrism(b.cork, 0, eaveY+0.02, 0, roofW-0.18, roofD*0.76, roofRidgeH-0.06)
	// Thick raised shrine ridge beam (mune) with gilt brass ornaments
	mntbAddBox(b.shingle, 0, roofPeakY+0.038, 0, roofW+0.10, 0.085, 0.11)
	mntbAddBox(b.metal, 0, roofPeakY+0.086, 0, roofW+0.12, 0.020, 0.12)
	for _, side := range []float64{-1, 1} {
		// Upturned ridge end-cap (onigawara / gilt ornament)
		ex := side * (roofW*0.5 + 0.04)
		mntbAddBox(b.metal, ex, roofPeakY+0.065, 0, 0.036, 0.12, 0.13)
	}

	// Hanging wooden shrine eaves lantern under center front eave
	if opts.Lit {
		lanY := eaveY - 0.12
		lanZ := halfD * 0.62
		mntbAddCylinder(b.metal, mntbVec(0, eaveY-0.01, lanZ), mntbVec(0, lanY+0.08, lanZ), 0.008, 0.008, 8, true, true)
		// Wooden lantern cap & base
		mntbAddBox(b.timber, 0, lanY+0.075, lanZ, 0.15, 0.025, 0.15)
		mntbAddBox(b.timber, 0, lanY-0.075, lanZ, 0.13, 0.022, 0.13)
		// Glowing paper core
		mntbAddBox(b.lamp, 0, lanY, lanZ, 0.10, 0.125, 0.10)
		// Corner wooden mullions
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mntbAddBox(b.timber, sx*0.056, lanY, lanZ+sz*0.056, 0.014, 0.14, 0.014)
			}
		}
	}
}

func mntbBuild(in mntbOptions) (*scenemodel.Built, mntbReport, error) {
	opts, err := mntbResolveOptions(in)
	if err != nil {
		return nil, mntbReport{}, err
	}

	b := mntbNewBuilder()
	rng := mntbNewRNG(opts.Seed)

	switch opts.Style {
	case "village":
		mntbBuildVillage(b, opts, rng)
	case "trailhead":
		mntbBuildTrailhead(b, opts, rng)
	case "shrine":
		mntbBuildShrine(b, opts, rng)
	}

	// Ground mesh so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, m := range b.allMeshes() {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, m := range b.allMeshes() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mntbResolvePalette(opts.Style, opts.Lit)
	type mntbSlot struct {
		sub *mntbMesh
		mat scenemodel.Material
	}
	slots := []mntbSlot{
		{
			sub: b.timber,
			mat: scenemodel.Material{
				Name:      pal.timberName,
				BaseColor: math3d.Vec4{X: pal.timberColor[0], Y: pal.timberColor[1], Z: pal.timberColor[2], W: 1},
				Roughness: pal.timberRough,
				Metallic:  pal.timberMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.shingle,
			mat: scenemodel.Material{
				Name:      pal.shingleName,
				BaseColor: math3d.Vec4{X: pal.shingleColor[0], Y: pal.shingleColor[1], Z: pal.shingleColor[2], W: 1},
				Roughness: pal.shingleRough,
				Metallic:  pal.shingleMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.cork,
			mat: scenemodel.Material{
				Name:      pal.corkName,
				BaseColor: math3d.Vec4{X: pal.corkColor[0], Y: pal.corkColor[1], Z: pal.corkColor[2], W: 1},
				Roughness: pal.corkRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.paper,
			mat: scenemodel.Material{
				Name:      pal.paperName,
				BaseColor: math3d.Vec4{X: pal.paperColor[0], Y: pal.paperColor[1], Z: pal.paperColor[2], W: 1},
				Roughness: pal.paperRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      pal.metalName,
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        pal.glassName,
				BaseColor:   math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: pal.glassColor[3]},
				Roughness:   pal.glassRough,
				Metallic:    0.05,
				IOR:         1.52,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.lamp,
			mat: scenemodel.Material{
				Name:      pal.lampName,
				BaseColor: math3d.Vec4{X: pal.lampColor[0], Y: pal.lampColor[1], Z: pal.lampColor[2], W: 1},
				Emissive:  math3d.Vec3{X: pal.lampEmissive[0], Y: pal.lampEmissive[1], Z: pal.lampEmissive[2]},
				Roughness: pal.lampRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("noticeboard")
	if err := root.AddChild(node); err != nil {
		return nil, mntbReport{}, fmt.Errorf("gen mesh noticeboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"noticeboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "noticeboard",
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mntbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Notices:   opts.Notices,
		Glass:     opts.Glass,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mntbCleanVec3(bMin),
		BoundsMax: mntbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mntbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mntbWriteGLB(outPath string, opts mntbOptions) (mntbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mntbReport{}, errors.New("gen mesh noticeboard: output path is required")
	}

	built, rep, err := mntbBuild(opts)
	if err != nil {
		return mntbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mntbReport{}, fmt.Errorf("gen mesh noticeboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mntbReport{}, fmt.Errorf("gen mesh noticeboard: mkdir: %w", err)
	}
	if err := mntbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mntbReport{}, fmt.Errorf("gen mesh noticeboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mntbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshnoticeboard-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
