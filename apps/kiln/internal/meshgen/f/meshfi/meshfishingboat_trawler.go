package meshfi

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
	mtrwlStyleStern  = "stern"
	mtrwlStyleShrimp = "shrimp"
	mtrwlStyleWooden = "wooden"

	mtrwlDefaultStyle  = mtrwlStyleStern
	mtrwlDefaultWidth  = 5.4
	mtrwlDefaultDepth  = 14.5
	mtrwlDefaultHeight = 6.2
	mtrwlDefaultBooms  = 0.7
	mtrwlDefaultLit    = true
	mtrwlDefaultSeed   = int64(1)

	mtrwlMinWidth  = 2.5
	mtrwlMaxWidth  = 14.0
	mtrwlMinDepth  = 6.5
	mtrwlMaxDepth  = 36.0
	mtrwlMinHeight = 3.2
	mtrwlMaxHeight = 16.0
	mtrwlMinBooms  = 0.0
	mtrwlMaxBooms  = 1.0
)

// mtrwlCommand builds the stern-trawler, shrimp-trawler and wooden-trawler styles of kiln gen mesh fishingboat, the models kiln gen mesh trawler made before it was merged into fishingboat.
var mtrwlCommand = &clikit.Command{
	Name:   "meshfishingboat",
	Define: mtrwlDefine,
}

type mtrwlOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Booms  float64
	Lit    bool
	Seed   int64
}

type mtrwlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Booms     float64    `json:"booms"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrwlResult struct {
	clikit.Result
	mtrwlReport
}

func mtrwlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		booms   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtrwlDefaultStyle, "trawler `style`: stern, shrimp, or wooden")
	fs.Float64Var(&width, "width", mtrwlDefaultWidth, "trawler hull beam width along X in `metres` in [2.5, 14.0]")
	fs.Float64Var(&depth, "depth", mtrwlDefaultDepth, "trawler overall length along Z in `metres` in [6.5, 36.0]")
	fs.Float64Var(&height, "height", mtrwlDefaultHeight, "trawler overall height from keel to masthead in `metres` in [3.2, 16.0]")
	fs.Float64Var(&booms, "booms", mtrwlDefaultBooms, "outrigger or derrick boom deployment `factor` in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", mtrwlDefaultLit, "illuminate wheelhouse windows, deck floodlights, and mast navigation lights")
	fs.Int64Var(&seed, "seed", mtrwlDefaultSeed, "deterministic PRNG `seed` for deck crates, fenders, and buoy variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fishingboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fishingboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mtrwlStyleStern, mtrwlStyleShrimp, mtrwlStyleWooden:
		default:
			return clikit.Usagef("-style must be stern, shrimp, or wooden, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mtrwlMinWidth || width > mtrwlMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mtrwlMinWidth, mtrwlMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtrwlMinDepth || depth > mtrwlMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mtrwlMinDepth, mtrwlMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mtrwlMinHeight || height > mtrwlMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mtrwlMinHeight, mtrwlMaxHeight, height)
		}
		if math.IsNaN(booms) || math.IsInf(booms, 0) || booms < mtrwlMinBooms || booms > mtrwlMaxBooms {
			return clikit.Usagef("-booms must be finite and in [%.1f, %.1f], got %v", mtrwlMinBooms, mtrwlMaxBooms, booms)
		}

		opts := mtrwlOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Booms:  booms,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtrwlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrwlResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfishingboat"},
			mtrwlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, booms=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Booms, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrwlNormalizeOptions(opts mtrwlOptions) (mtrwlOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrwlDefaultStyle
	}
	switch style {
	case mtrwlStyleStern, mtrwlStyleShrimp, mtrwlStyleWooden:
	default:
		return mtrwlOptions{}, fmt.Errorf("gen mesh fishingboat: unsupported style %q", opts.Style)
	}

	width := opts.Width
	if width == 0 {
		width = mtrwlDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mtrwlMinWidth || width > mtrwlMaxWidth {
		return mtrwlOptions{}, fmt.Errorf("gen mesh fishingboat: width must be in [%.1f, %.1f], got %v", mtrwlMinWidth, mtrwlMaxWidth, opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = mtrwlDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtrwlMinDepth || depth > mtrwlMaxDepth {
		return mtrwlOptions{}, fmt.Errorf("gen mesh fishingboat: depth must be in [%.1f, %.1f], got %v", mtrwlMinDepth, mtrwlMaxDepth, opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = mtrwlDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mtrwlMinHeight || height > mtrwlMaxHeight {
		return mtrwlOptions{}, fmt.Errorf("gen mesh fishingboat: height must be in [%.1f, %.1f], got %v", mtrwlMinHeight, mtrwlMaxHeight, opts.Height)
	}

	booms := opts.Booms
	if math.IsNaN(booms) || math.IsInf(booms, 0) || booms < mtrwlMinBooms || booms > mtrwlMaxBooms {
		return mtrwlOptions{}, fmt.Errorf("gen mesh fishingboat: booms must be in [%.1f, %.1f], got %v", mtrwlMinBooms, mtrwlMaxBooms, opts.Booms)
	}

	return mtrwlOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Booms:  booms,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}, nil
}

// ---------------------------------------------------------------------------
// Deterministic RNG (splitmix64)
// ---------------------------------------------------------------------------

type mtrwlRNG struct {
	state uint64
}

func mtrwlNewRNG(seed int64) *mtrwlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrwlRNG{state: s}
}

func (r *mtrwlRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrwlRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtrwlRNG) rangeF(minV, maxV float64) float64 {
	return minV + (maxV-minV)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh & Procedural Geometry Primitives
// ---------------------------------------------------------------------------

type mtrwlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrwlMeshGroups struct {
	hull     *mtrwlSubmesh
	antifoul *mtrwlSubmesh
	deck     *mtrwlSubmesh
	cabin    *mtrwlSubmesh
	trim     *mtrwlSubmesh
	metal    *mtrwlSubmesh
	rubber   *mtrwlSubmesh
	crate    *mtrwlSubmesh
	rope     *mtrwlSubmesh
	glass    *mtrwlSubmesh
	emissive *mtrwlSubmesh
}

func mtrwlVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mtrwlAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtrwlSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtrwlScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mtrwlCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mtrwlLen3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mtrwlNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mtrwlLen3(v)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mtrwlOrthonormalBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	n := mtrwlNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(n.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mtrwlNormalize3(mtrwlCross3(ref, n))
	v := mtrwlNormalize3(mtrwlCross3(n, u))
	return u, v, n
}

func (m *mtrwlSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mtrwlNormalize3(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrwlSubmesh) addQuad(a, b, c, d math3d.Vec3, u0, v0, u1, v1 float64) {
	n := mtrwlNormalize3(mtrwlCross3(mtrwlSub3(b, a), mtrwlSub3(c, a)))
	i0 := m.addVertex(a, n, u0, v0)
	i1 := m.addVertex(b, n, u1, v0)
	i2 := m.addVertex(c, n, u1, v1)
	i3 := m.addVertex(d, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mtrwlSubmesh) addTri(a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	n := mtrwlNormalize3(mtrwlCross3(mtrwlSub3(b, a), mtrwlSub3(c, a)))
	i0 := m.addVertex(a, n, float64(uvA.X), float64(uvA.Y))
	i1 := m.addVertex(b, n, float64(uvB.X), float64(uvB.Y))
	i2 := m.addVertex(c, n, float64(uvC.X), float64(uvC.Y))
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mtrwlSubmesh) addOrientedBox(center, right, up, forward math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	r := mtrwlScale3(mtrwlNormalize3(right), sx*0.5)
	u := mtrwlScale3(mtrwlNormalize3(up), sy*0.5)
	f := mtrwlScale3(mtrwlNormalize3(forward), sz*0.5)

	p := func(sr, su, sf float64) math3d.Vec3 {
		return mtrwlAdd3(center, mtrwlAdd3(mtrwlAdd3(mtrwlScale3(r, sr), mtrwlScale3(u, su)), mtrwlScale3(f, sf)))
	}

	// +forward
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, sx, sy)
	// -forward
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, sx, sy)
	// +right
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, sz, sy)
	// -right
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, sz, sy)
	// +up
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, sx, sz)
	// -up
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, sx, sz)
}

func (m *mtrwlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mtrwlVec3(cx, cy, cz),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx, sy, sz,
	)
}

func (m *mtrwlSubmesh) addRotatedBoxY(cx, cy, cz, sx, sy, sz, yaw float64) {
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	right := mtrwlVec3(cyaw, 0, -syaw)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	fwd := mtrwlVec3(syaw, 0, cyaw)
	m.addOrientedBox(mtrwlVec3(cx, cy, cz), right, up, fwd, sx, sy, sz)
}

func (m *mtrwlSubmesh) addBeam(p0, p1 math3d.Vec3, width, height float64) {
	diff := mtrwlSub3(p1, p0)
	length := mtrwlLen3(diff)
	if length < 1e-6 {
		return
	}
	fwd := mtrwlNormalize3(diff)
	refUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		refUp = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	right := mtrwlNormalize3(mtrwlCross3(refUp, fwd))
	up := mtrwlNormalize3(mtrwlCross3(fwd, right))
	mid := mtrwlScale3(mtrwlAdd3(p0, p1), 0.5)
	m.addOrientedBox(mid, right, up, fwd, width, height, length)
}

func (m *mtrwlSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mtrwlSub3(p1, p0)
	length := mtrwlLen3(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, n := mtrwlOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrwlAdd3(mtrwlScale3(u, ca), mtrwlScale3(v, sa))
		norm := mtrwlNormalize3(mtrwlAdd3(radial, mtrwlScale3(n, slope)))
		pos0 := mtrwlAdd3(p0, mtrwlScale3(radial, r0))
		pos1 := mtrwlAdd3(p1, mtrwlScale3(radial, r1))
		ring0[i] = m.addVertex(pos0, norm, t*2.0*math.Pi*math.Max(r0, r1), 0)
		ring1[i] = m.addVertex(pos1, norm, t*2.0*math.Pi*math.Max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mtrwlScale3(n, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrwlAdd3(mtrwlScale3(u, ca), mtrwlScale3(v, sa))
			capVerts[i] = m.addVertex(mtrwlAdd3(p0, mtrwlScale3(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capVerts[next], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, n, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrwlAdd3(mtrwlScale3(u, ca), mtrwlScale3(v, sa))
			capVerts[i] = m.addVertex(mtrwlAdd3(p1, mtrwlScale3(radial, r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capVerts[i], capVerts[next])
		}
	}
}

func (m *mtrwlSubmesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 3 {
		minorSegs = 3
	}
	u, v, n := mtrwlOrthonormalBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		ft := float64(i) / float64(majorSegs)
		theta := ft * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mtrwlAdd3(mtrwlScale3(u, ct), mtrwlScale3(v, st))
		ringCenter := mtrwlAdd3(center, mtrwlScale3(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			fp := float64(j) / float64(minorSegs)
			phi := fp * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			outDir := mtrwlNormalize3(mtrwlAdd3(mtrwlScale3(radial, cp), mtrwlScale3(n, sp)))
			pos := mtrwlAdd3(ringCenter, mtrwlScale3(outDir, minorR))
			grid[i][j] = m.addVertex(pos, outDir, ft*2.0*math.Pi*majorR, fp*2.0*math.Pi*minorR)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.indices = append(m.indices,
				grid[i][j], grid[i+1][j], grid[i+1][j+1],
				grid[i][j], grid[i+1][j+1], grid[i][j+1],
			)
		}
	}
}

func (m *mtrwlSubmesh) addSphere(center math3d.Vec3, radius float64, stacks, slices int) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			norm := mtrwlNormalize3(mtrwlVec3(nx, ny, nz))
			pos := mtrwlAdd3(center, mtrwlScale3(norm, radius))
			grid[i][j] = m.addVertex(pos, norm, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			m.indices = append(m.indices,
				grid[i][j], grid[i+1][j+1], grid[i+1][j],
				grid[i][j], grid[i][j+1], grid[i+1][j+1],
			)
		}
	}
}

func (m *mtrwlSubmesh) addRopeCurve(p0, p1 math3d.Vec3, sag, radius float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		curr := mtrwlAdd3(mtrwlScale3(p0, 1.0-t), mtrwlScale3(p1, t))
		curr.Y -= float32(4.0 * sag * t * (1.0 - t))
		m.addCylinder(prev, curr, radius, radius, 6, i == 1, i == segs)
		prev = curr
	}
}

// ---------------------------------------------------------------------------
// Parametric Hull Shape Functions
// ---------------------------------------------------------------------------

// mtrwlHullParams defines the naval architecture envelope of the trawler.
type mtrwlHullParams struct {
	beam       float64
	length     float64
	hullDepth  float64 // keel to main deck at midship
	waterlineY float64 // height of anti-fouling paint line above keel
	bulwarkH   float64 // bulwark height above main deck
	bowFlare   float64 // extra outward flare at bow gunwale
	sheerBow   float64 // extra sheer rise at bow
	sheerStern float64 // sheer rise at stern
	sternFull  float64 // transom width ratio (0..1)
}

func mtrwlMakeHullParams(opts mtrwlOptions) mtrwlHullParams {
	hullDepth := math.Max(1.15, math.Min(opts.Height*0.36, opts.Width*0.44))
	bulwarkH := math.Max(0.48, hullDepth*0.34)
	hp := mtrwlHullParams{
		beam:       opts.Width,
		length:     opts.Depth,
		hullDepth:  hullDepth,
		waterlineY: hullDepth * 0.56,
		bulwarkH:   bulwarkH,
		bowFlare:   0.22,
		sheerBow:   hullDepth * 0.44,
		sheerStern: hullDepth * 0.14,
		sternFull:  0.78,
	}
	switch opts.Style {
	case mtrwlStyleShrimp:
		hp.bowFlare = 0.28
		hp.sheerBow = hullDepth * 0.50
		hp.sheerStern = hullDepth * 0.10
		hp.sternFull = 0.72
	case mtrwlStyleWooden:
		hp.bowFlare = 0.18
		hp.sheerBow = hullDepth * 0.40
		hp.sheerStern = hullDepth * 0.16
		hp.sternFull = 0.66
	}
	return hp
}

// mtrwlHalfBeamAt returns half-beam at longitudinal coordinate u in [0,1] (0=stern, 1=bow).
func (hp mtrwlHullParams) halfBeamAt(u float64) float64 {
	if u < 0 {
		u = 0
	}
	if u > 1 {
		u = 1
	}
	halfB := hp.beam * 0.5
	if u >= 0.55 {
		// Smooth full bow entry tapering to stem.
		t := (u - 0.55) / 0.45
		// Full-bodied trawler bow: sin-shaped curve with bluntness.
		w := math.Pow(math.Max(0, 1.0-t*t), 0.58)
		return halfB * math.Max(0.035, w)
	}
	// Midship to transom stern taper.
	t := (0.55 - u) / 0.55
	w := 1.0 - (1.0-hp.sternFull)*t*t
	return halfB * w
}

// mtrwlDeckYAt returns the main deck height at u in [0,1] (0=stern, 1=bow).
func (hp mtrwlHullParams) deckYAt(u float64) float64 {
	if u < 0 {
		u = 0
	}
	if u > 1 {
		u = 1
	}
	// Low point slightly aft of midship (u = 0.35), rising gracefully to bow.
	if u >= 0.35 {
		t := (u - 0.35) / 0.65
		return hp.hullDepth + hp.sheerBow*t*t
	}
	t := (0.35 - u) / 0.35
	return hp.hullDepth + hp.sheerStern*t*t
}

// mtrwlKeelYAt returns keel baseline height at u in [0,1].
func (hp mtrwlHullParams) keelYAt(u float64) float64 {
	if u < 0 {
		u = 0
	}
	if u > 1 {
		u = 1
	}
	// Flat heavy trawler keel through midbody, sweeping up at forefoot (bow) and stern skeg.
	if u > 0.80 {
		t := (u - 0.80) / 0.20
		return hp.hullDepth * 0.42 * t * t
	}
	if u < 0.14 {
		t := (0.14 - u) / 0.14
		return hp.hullDepth * 0.24 * t * t
	}
	return 0.0
}

func (hp mtrwlHullParams) zAt(u float64) float64 {
	return (u - 0.5) * hp.length
}

// mtrwlHullPoint evaluates a point on the starboard hull surface (mirror X for port).
// u in [0,1] (stern to bow), v in [0,1] (keel to deck sheer).
func (hp mtrwlHullParams) hullPoint(u, v float64) (x, y, z float64) {
	z = hp.zAt(u)
	keelY := hp.keelYAt(u)
	deckY := hp.deckYAt(u)
	hb := hp.halfBeamAt(u)

	// Deep-bellied bilge cross-section: full underwater belly + bow flare above waterline.
	y = keelY + (deckY-keelY)*v

	// Bilge fullness curve.
	belly := math.Pow(math.Sin(math.Min(1.0, v)*math.Pi*0.5), 0.52)
	// Slight tumblehome aft, pronounced outward bow flare forward.
	flareFactor := 0.0
	if v > 0.55 {
		fv := (v - 0.55) / 0.45
		bowWeight := math.Max(0, (u-0.45)/0.55)
		flareFactor = hp.bowFlare * bowWeight * fv * fv
	}
	// Pinch keel tightly at stem.
	if u > 0.94 {
		stemT := (u - 0.94) / 0.06
		belly *= 1.0 - 0.85*stemT*(1.0-v*0.5)
	}
	x = hb * (belly + flareFactor)
	if u > 0.995 {
		x = math.Min(x, 0.04)
	}
	return x, y, z
}

// ---------------------------------------------------------------------------
// Hull, Deck, Bulwarks, Fenders, Rudder & Propeller
// ---------------------------------------------------------------------------

func mtrwlBuildHull(g *mtrwlMeshGroups, hp mtrwlHullParams, opts mtrwlOptions, rng *mtrwlRNG) {
	const (
		uSegs      = 22
		vLowerSegs = 6
		vUpperSegs = 6
		vSplit     = 0.52
	)

	// Helper to loft a strip of the hull for both starboard (+1) and port (-1).
	loftBand := func(target *mtrwlSubmesh, vStart, vEnd float64, vSegs int) {
		for _, side := range []float64{1.0, -1.0} {
			grid := make([][]math3d.Vec3, uSegs+1)
			for iu := 0; iu <= uSegs; iu++ {
				u := float64(iu) / float64(uSegs)
				grid[iu] = make([]math3d.Vec3, vSegs+1)
				for iv := 0; iv <= vSegs; iv++ {
					v := vStart + (vEnd-vStart)*float64(iv)/float64(vSegs)
					x, y, z := hp.hullPoint(u, v)
					grid[iu][iv] = mtrwlVec3(side*x, y, z)
				}
			}
			for iu := 0; iu < uSegs; iu++ {
				u0 := float64(iu) / float64(uSegs) * hp.length
				u1 := float64(iu+1) / float64(uSegs) * hp.length
				for iv := 0; iv < vSegs; iv++ {
					v0 := (vStart + (vEnd-vStart)*float64(iv)/float64(vSegs)) * hp.hullDepth
					v1 := (vStart + (vEnd-vStart)*float64(iv+1)/float64(vSegs)) * hp.hullDepth
					p00 := grid[iu][iv]
					p10 := grid[iu+1][iv]
					p11 := grid[iu+1][iv+1]
					p01 := grid[iu][iv+1]
					if side > 0 {
						target.addQuad(p00, p01, p11, p10, u0, v0, u1, v1)
					} else {
						target.addQuad(p00, p10, p11, p01, u0, v0, u1, v1)
					}
				}
			}
		}
	}

	// Lower anti-fouling hull belt and upper topsides.
	loftBand(g.antifoul, 0.0, vSplit, vLowerSegs)
	loftBand(g.hull, vSplit, 1.0, vUpperSegs)

	// Transom closing (stern at u=0), split into anti-fouling lower and hull upper.
	buildTransomBand := func(target *mtrwlSubmesh, vStart, vEnd float64, vSegs int) {
		for iv := 0; iv < vSegs; iv++ {
			va := vStart + (vEnd-vStart)*float64(iv)/float64(vSegs)
			vb := vStart + (vEnd-vStart)*float64(iv+1)/float64(vSegs)
			xa, ya, za := hp.hullPoint(0, va)
			xb, yb, zb := hp.hullPoint(0, vb)
			// Outward normal faces -Z.
			target.addQuad(
				mtrwlVec3(xa, ya, za),
				mtrwlVec3(-xa, ya, za),
				mtrwlVec3(-xb, yb, zb),
				mtrwlVec3(xb, yb, zb),
				xa*2, va*hp.hullDepth, 0, vb*hp.hullDepth,
			)
		}
	}
	buildTransomBand(g.antifoul, 0.0, vSplit, vLowerSegs)
	buildTransomBand(g.hull, vSplit, 1.0, vUpperSegs)

	// Wooden style: exterior plank strake ribs along upper hull.
	if opts.Style == mtrwlStyleWooden {
		for _, vr := range []float64{0.62, 0.74, 0.86, 0.96} {
			for _, side := range []float64{1.0, -1.0} {
				for iu := 0; iu < uSegs; iu++ {
					u0 := float64(iu) / float64(uSegs)
					u1 := float64(iu+1) / float64(uSegs)
					x0, y0, z0 := hp.hullPoint(u0, vr)
					x1, y1, z1 := hp.hullPoint(u1, vr)
					g.hull.addBeam(
						mtrwlVec3(side*(x0+0.025), y0, z0),
						mtrwlVec3(side*(x1+0.025), y1, z1),
						0.055, 0.065,
					)
				}
			}
		}
	}

	// Main working deck surface (deck planks/plates at v=1.0).
	for iu := 0; iu < uSegs; iu++ {
		u0 := float64(iu) / float64(uSegs)
		u1 := float64(iu+1) / float64(uSegs)
		x0, y0, z0 := hp.hullPoint(u0, 1.0)
		x1, y1, z1 := hp.hullPoint(u1, 1.0)
		g.deck.addQuad(
			mtrwlVec3(-x0, y0, z0),
			mtrwlVec3(-x1, y1, z1),
			mtrwlVec3(x1, y1, z1),
			mtrwlVec3(x0, y0, z0),
			0, u0*hp.length, x0*2, u1*hp.length,
		)
	}

	// Raised bulwark walls and trim cap rails around the perimeter.
	bulwThick := math.Max(0.11, hp.beam*0.026)
	for _, side := range []float64{1.0, -1.0} {
		for iu := 0; iu < uSegs; iu++ {
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)
			x0, y0, z0 := hp.hullPoint(u0, 1.0)
			x1, y1, z1 := hp.hullPoint(u1, 1.0)
			bh0 := hp.bulwarkH * (0.92 + 0.25*math.Max(0, (u0-0.65)/0.35))
			bh1 := hp.bulwarkH * (0.92 + 0.25*math.Max(0, (u1-0.65)/0.35))

			p0 := mtrwlVec3(side*(x0-bulwThick*0.4), y0+bh0*0.5, z0)
			p1 := mtrwlVec3(side*(x1-bulwThick*0.4), y1+bh1*0.5, z1)
			g.hull.addBeam(p0, p1, bulwThick, (bh0+bh1)*0.5)

			// Painted cap rail along top of bulwark.
			c0 := mtrwlVec3(side*(x0-bulwThick*0.35), y0+bh0+0.04, z0)
			c1 := mtrwlVec3(side*(x1-bulwThick*0.35), y1+bh1+0.04, z1)
			g.trim.addBeam(c0, c1, bulwThick*1.45, 0.085)

			// Exterior rubber rub strake along sheer line.
			r0 := mtrwlVec3(side*(x0+0.04), y0-0.02, z0)
			r1 := mtrwlVec3(side*(x1+0.04), y1-0.02, z1)
			g.rubber.addBeam(r0, r1, 0.09, 0.11)
		}
	}

	// Stern bulwark or sloped trawl ramp depending on style.
	sx0, sy0, sz0 := hp.hullPoint(0, 1.0)
	if opts.Style == mtrwlStyleStern {
		// Sloped stern trawl ramp in center, flanked by heavy steel stern bulwark wings.
		rampHalfW := sx0 * 0.44
		wingW := sx0 - rampHalfW
		for _, side := range []float64{1.0, -1.0} {
			cx := side * (rampHalfW + wingW*0.5)
			g.hull.addBox(cx, sy0+hp.bulwarkH*0.48, sz0+bulwThick*0.5, wingW, hp.bulwarkH*0.96, bulwThick*1.3)
			g.trim.addBox(cx, sy0+hp.bulwarkH+0.04, sz0+bulwThick*0.5, wingW+0.04, 0.09, bulwThick*1.6)
		}
		// Sloped trawl ramp chute descending from main deck into transom.
		rampLen := hp.length * 0.16
		rampBottomY := sy0 - hp.hullDepth*0.36
		pTopL := mtrwlVec3(-rampHalfW, sy0+0.05, sz0+rampLen)
		pTopR := mtrwlVec3(rampHalfW, sy0+0.05, sz0+rampLen)
		pBotL := mtrwlVec3(-rampHalfW, rampBottomY, sz0-0.08)
		pBotR := mtrwlVec3(rampHalfW, rampBottomY, sz0-0.08)
		g.metal.addQuad(pBotL, pTopL, pTopR, pBotR, 0, 0, rampHalfW*2, rampLen)
		// Heavy steel ramp cheek rails & stern roller bar.
		for _, side := range []float64{1.0, -1.0} {
			g.metal.addBeam(
				mtrwlVec3(side*rampHalfW, rampBottomY+0.12, sz0-0.06),
				mtrwlVec3(side*rampHalfW, sy0+0.24, sz0+rampLen),
				0.14, 0.24,
			)
		}
		g.metal.addCylinder(
			mtrwlVec3(-rampHalfW, sy0+0.12, sz0+0.10),
			mtrwlVec3(rampHalfW, sy0+0.12, sz0+0.10),
			0.11, 0.11, 10, true, true,
		)
	} else {
		// Full transom bulwark with cap rail and rear rubber bumper.
		g.hull.addBox(0, sy0+hp.bulwarkH*0.46, sz0+bulwThick*0.5, sx0*2.0, hp.bulwarkH*0.92, bulwThick)
		g.trim.addBox(0, sy0+hp.bulwarkH*0.92+0.04, sz0+bulwThick*0.5, sx0*2.0+0.06, 0.085, bulwThick*1.4)
		g.rubber.addBox(0, sy0-0.02, sz0-0.05, sx0*1.92, 0.12, 0.10)
	}

	// Keel bar, skeg, rudder & 4-blade propeller at stern underwater.
	keelStartZ := hp.zAt(0.14)
	keelEndZ := hp.zAt(0.82)
	g.antifoul.addBox(0, 0.10, (keelStartZ+keelEndZ)*0.5, math.Max(0.16, hp.beam*0.036), 0.20, keelEndZ-keelStartZ)
	// Rudder blade & stock at stern.
	rudderZ := hp.zAt(0.06)
	rudderH := hp.hullDepth * 0.42
	g.antifoul.addBox(0, rudderH*0.52+0.08, rudderZ, 0.10, rudderH, hp.length*0.055)
	g.metal.addCylinder(mtrwlVec3(0, rudderH+0.05, rudderZ), mtrwlVec3(0, hp.deckYAt(0.06), rudderZ), 0.055, 0.055, 8, true, true)
	// Propeller hub & 4 pitched blades ahead of rudder.
	propZ := hp.zAt(0.11)
	propY := rudderH*0.48 + 0.10
	propR := math.Min(rudderH*0.42, 0.46)
	g.metal.addCylinder(mtrwlVec3(0, propY, propZ-0.14), mtrwlVec3(0, propY, propZ+0.26), 0.09, 0.07, 10, true, true)
	for b := 0; b < 4; b++ {
		ang := float64(b) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		tip := mtrwlVec3(ca*propR, propY+sa*propR, propZ+0.03)
		hub := mtrwlVec3(ca*0.07, propY+sa*0.07, propZ+0.03)
		g.metal.addBeam(hub, tip, 0.03, propR*0.36)
	}

	// Rubber tire fenders hung along port & starboard gunwales.
	fenderUs := []float64{0.18, 0.34, 0.50, 0.66, 0.80}
	tireMajor := math.Max(0.18, math.Min(0.32, hp.hullDepth*0.16))
	tireMinor := tireMajor * 0.38
	for _, side := range []float64{1.0, -1.0} {
		for _, fu := range fenderUs {
			u := fu + rng.rangeF(-0.015, 0.015)
			x, y, z := hp.hullPoint(u, 0.86)
			deckY := hp.deckYAt(u)
			center := mtrwlVec3(side*(x+tireMinor*1.05), y+rng.rangeF(-0.04, 0.04), z)
			axis := mtrwlNormalize3(mtrwlVec3(side, rng.rangeF(-0.08, 0.08), rng.rangeF(-0.10, 0.10)))
			g.rubber.addTorus(center, axis, tireMajor, tireMinor, 14, 8)
			// Short rope lanyard tying fender to bulwark rail.
			railPt := mtrwlVec3(side*(x-0.02), deckY+hp.bulwarkH+0.03, z)
			tireTop := mtrwlVec3(float64(center.X), float64(center.Y)+tireMajor*0.85, z)
			g.rope.addCylinder(tireTop, railPt, 0.022, 0.022, 6, true, true)
		}
	}

	// Bow anchor roller, windlass, hanging anchor & mooring bollards.
	bowX, bowY, bowZ := hp.hullPoint(0.95, 1.0)
	g.metal.addBox(0, bowY+hp.bulwarkH*0.85, bowZ+0.08, 0.24, 0.18, 0.55)
	// Anchor windlass on foredeck.
	windZ := hp.zAt(0.86)
	windY := hp.deckYAt(0.86)
	g.metal.addBox(0, windY+0.26, windZ, 0.62, 0.42, 0.44)
	g.metal.addCylinder(mtrwlVec3(-0.46, windY+0.34, windZ), mtrwlVec3(0.46, windY+0.34, windZ), 0.16, 0.16, 12, true, true)
	g.rope.addCylinder(mtrwlVec3(-0.22, windY+0.34, windZ), mtrwlVec3(0.22, windY+0.34, windZ), 0.18, 0.18, 12, false, false)
	// Hanging anchor at starboard hawsepipe.
	ax, ay, az := hp.hullPoint(0.90, 0.78)
	g.metal.addCylinder(mtrwlVec3(ax+0.09, ay+0.12, az), mtrwlVec3(ax+0.09, ay-0.36, az), 0.035, 0.035, 8, true, true)
	g.metal.addBeam(mtrwlVec3(ax+0.09, ay-0.34, az-0.22), mtrwlVec3(ax+0.09, ay-0.18, az+0.22), 0.06, 0.08)
	// Mooring bollards along bulwarks.
	for _, bu := range []float64{0.14, 0.52, 0.84} {
		bx, by, bz := hp.hullPoint(bu, 1.0)
		for _, side := range []float64{1.0, -1.0} {
			px := side * math.Max(0.25, bx-bulwThick*1.6)
			g.metal.addBox(px, by+0.05, bz, 0.18, 0.08, 0.36)
			g.metal.addCylinder(mtrwlVec3(px, by+0.08, bz-0.09), mtrwlVec3(px, by+0.30, bz-0.09), 0.048, 0.048, 8, true, true)
			g.metal.addCylinder(mtrwlVec3(px, by+0.08, bz+0.09), mtrwlVec3(px, by+0.30, bz+0.09), 0.048, 0.048, 8, true, true)
		}
	}
	_ = bowX

	// Flush fish-hold deck hatch with raised coaming & wooden/steel battens.
	hatchU := 0.34
	if opts.Style == mtrwlStyleWooden {
		hatchU = 0.62
	}
	hatchZ := hp.zAt(hatchU)
	hatchY := hp.deckYAt(hatchU)
	hatchW := hp.beam * 0.36
	hatchL := hp.length * 0.13
	g.trim.addBox(0, hatchY+0.14, hatchZ, hatchW+0.16, 0.28, hatchL+0.16)
	g.deck.addBox(0, hatchY+0.29, hatchZ, hatchW, 0.08, hatchL)
	for i := -1; i <= 1; i++ {
		g.metal.addBox(float64(i)*hatchW*0.32, hatchY+0.34, hatchZ, 0.06, 0.04, hatchL*0.95)
	}
}

// ---------------------------------------------------------------------------
// Wheelhouse Cabin, Raked Bridge Windows, Funnel & Radar Mast
// ---------------------------------------------------------------------------

type mtrwlCabinGeom struct {
	centerZ  float64
	width    float64
	length   float64
	baseY    float64
	roofY    float64
	mastTopY float64
}

func mtrwlBuildSuperstructure(g *mtrwlMeshGroups, hp mtrwlHullParams, opts mtrwlOptions) mtrwlCabinGeom {
	// Wheelhouse placement varies by trawler style.
	cabinU := 0.64
	cabinWFrac := 0.56
	cabinLFrac := 0.25
	if opts.Style == mtrwlStyleShrimp {
		cabinU = 0.62
		cabinWFrac = 0.54
		cabinLFrac = 0.24
	} else if opts.Style == mtrwlStyleWooden {
		cabinU = 0.42
		cabinWFrac = 0.52
		cabinLFrac = 0.24
	}

	cabZ := hp.zAt(cabinU)
	cabW := hp.beam * cabinWFrac
	cabL := hp.length * cabinLFrac
	baseY := hp.deckYAt(cabinU)

	// Scale cabin & mast heights to honor opts.Height.
	availH := math.Max(2.0, opts.Height-baseY)
	cabH := math.Max(1.65, math.Min(availH*0.52, 3.2))
	if opts.Style == mtrwlStyleWooden {
		cabH = math.Max(1.55, math.Min(availH*0.46, 2.6))
	}
	roofY := baseY + cabH

	// Lower cabin house (slight deck sill to window belt).
	lowerH := cabH * 0.48
	upperH := cabH - lowerH
	g.cabin.addBox(0, baseY+lowerH*0.5, cabZ, cabW, lowerH, cabL)

	// Upper bridge house with forward-raked windshield (top overhangs front by rakeAmt).
	rakeAmt := math.Min(0.32, cabL*0.10)
	yBot := baseY + lowerH
	yTop := roofY
	zBack := cabZ - cabL*0.5
	zFrontBot := cabZ + cabL*0.5
	zFrontTop := zFrontBot + rakeAmt
	halfW := cabW * 0.5

	// Back wall of upper bridge.
	g.cabin.addQuad(
		mtrwlVec3(halfW, yBot, zBack),
		mtrwlVec3(-halfW, yBot, zBack),
		mtrwlVec3(-halfW, yTop, zBack),
		mtrwlVec3(halfW, yTop, zBack),
		0, 0, cabW, upperH,
	)
	// Starboard & port upper walls (trapezoid due to raked front).
	g.cabin.addQuad(
		mtrwlVec3(halfW, yBot, zFrontBot),
		mtrwlVec3(halfW, yBot, zBack),
		mtrwlVec3(halfW, yTop, zBack),
		mtrwlVec3(halfW, yTop, zFrontTop),
		0, 0, cabL, upperH,
	)
	g.cabin.addQuad(
		mtrwlVec3(-halfW, yBot, zBack),
		mtrwlVec3(-halfW, yBot, zFrontBot),
		mtrwlVec3(-halfW, yTop, zFrontTop),
		mtrwlVec3(-halfW, yTop, zBack),
		0, 0, cabL, upperH,
	)
	// Front raked bridge wall.
	g.cabin.addQuad(
		mtrwlVec3(-halfW, yBot, zFrontBot),
		mtrwlVec3(halfW, yBot, zFrontBot),
		mtrwlVec3(halfW, yTop, zFrontTop),
		mtrwlVec3(-halfW, yTop, zFrontTop),
		0, 0, cabW, upperH,
	)

	// Roof slab with visor overhang & accent trim band.
	visorOver := 0.24
	roofL := cabL + rakeAmt + visorOver
	roofCenterZ := (zBack + zFrontTop + visorOver) * 0.5
	g.cabin.addBox(0, roofY+0.07, roofCenterZ, cabW+0.26, 0.14, roofL)
	g.trim.addBox(0, roofY+0.03, roofCenterZ, cabW+0.30, 0.08, roofL+0.04)
	// Decorative trim stripe around cabin waist.
	g.trim.addBox(0, yBot, cabZ, cabW+0.06, 0.09, cabL+0.06)

	// Roof safety handrail posts & bars.
	railY := roofY + 0.14
	railH := 0.52
	for _, side := range []float64{1.0, -1.0} {
		rx := side * (halfW + 0.04)
		g.metal.addCylinder(mtrwlVec3(rx, railY+railH, zBack+0.12), mtrwlVec3(rx, railY+railH, zFrontTop-0.08), 0.024, 0.024, 6, true, true)
		for k := 0; k < 3; k++ {
			t := float64(k) / 2.0
			pz := (zBack + 0.12) + t*(zFrontTop-0.08-(zBack+0.12))
			g.metal.addCylinder(mtrwlVec3(rx, railY, pz), mtrwlVec3(rx, railY+railH, pz), 0.022, 0.022, 6, true, true)
		}
	}
	g.metal.addCylinder(mtrwlVec3(-halfW-0.04, railY+railH, zBack+0.12), mtrwlVec3(halfW+0.04, railY+railH, zBack+0.12), 0.024, 0.024, 6, true, true)

	// Window target: emissive when lit, dark glass when unlit.
	winMesh := g.glass
	if opts.Lit {
		winMesh = g.emissive
	}

	// Front 3-pane raked bridge windshield with mullions.
	winMarginY := upperH * 0.16
	winY0 := yBot + winMarginY
	winY1 := yTop - winMarginY*0.9
	t0 := (winY0 - yBot) / upperH
	t1 := (winY1 - yBot) / upperH
	zW0 := zFrontBot + rakeAmt*t0 + 0.03
	zW1 := zFrontBot + rakeAmt*t1 + 0.03
	paneCount := 3
	totalWinW := cabW * 0.82
	paneGap := 0.09
	paneW := (totalWinW - paneGap*float64(paneCount-1)) / float64(paneCount)
	startX := -totalWinW * 0.5
	for i := 0; i < paneCount; i++ {
		x0 := startX + float64(i)*(paneW+paneGap)
		x1 := x0 + paneW
		winMesh.addQuad(
			mtrwlVec3(x0, winY0, zW0),
			mtrwlVec3(x1, winY0, zW0),
			mtrwlVec3(x1, winY1, zW1),
			mtrwlVec3(x0, winY1, zW1),
			0, 0, 1, 1,
		)
		// Window frame bars.
		g.metal.addBeam(mtrwlVec3(x0, winY0, zW0+0.01), mtrwlVec3(x0, winY1, zW1+0.01), 0.04, 0.04)
		g.metal.addBeam(mtrwlVec3(x1, winY0, zW0+0.01), mtrwlVec3(x1, winY1, zW1+0.01), 0.04, 0.04)
	}
	g.metal.addBeam(mtrwlVec3(startX, winY0, zW0+0.01), mtrwlVec3(startX+totalWinW, winY0, zW0+0.01), 0.05, 0.05)
	g.metal.addBeam(mtrwlVec3(startX, winY1, zW1+0.01), mtrwlVec3(startX+totalWinW, winY1, zW1+0.01), 0.05, 0.05)

	// Side bridge windows & lower portholes.
	for _, side := range []float64{1.0, -1.0} {
		sx := side * (halfW + 0.025)
		swZ0 := cabZ - cabL*0.18
		swZ1 := cabZ + cabL*0.36
		if side > 0 {
			winMesh.addQuad(
				mtrwlVec3(sx, winY0, swZ1),
				mtrwlVec3(sx, winY0, swZ0),
				mtrwlVec3(sx, winY1, swZ0),
				mtrwlVec3(sx, winY1, swZ1),
				0, 0, 1, 1,
			)
		} else {
			winMesh.addQuad(
				mtrwlVec3(sx, winY0, swZ0),
				mtrwlVec3(sx, winY0, swZ1),
				mtrwlVec3(sx, winY1, swZ1),
				mtrwlVec3(sx, winY1, swZ0),
				0, 0, 1, 1,
			)
		}
		g.metal.addBox(sx, (winY0+winY1)*0.5, (swZ0+swZ1)*0.5, 0.03, winY1-winY0+0.06, 0.05)

		// Lower cabin brass/steel porthole.
		portY := baseY + lowerH*0.58
		portZ := cabZ + cabL*0.22
		g.metal.addTorus(mtrwlVec3(side*(halfW+0.02), portY, portZ), mtrwlVec3(side, 0, 0), 0.14, 0.032, 12, 6)
		winMesh.addCylinder(mtrwlVec3(side*(halfW-0.01), portY, portZ), mtrwlVec3(side*(halfW+0.025), portY, portZ), 0.12, 0.12, 12, true, true)

		// Lifebuoy ring mounted on cabin side.
		g.trim.addTorus(mtrwlVec3(side*(halfW+0.07), baseY+lowerH*0.55, cabZ-cabL*0.26), mtrwlVec3(side, 0, 0), 0.26, 0.065, 14, 8)
	}

	// Aft deck-watch window & watertight wheelhouse door.
	aftWinW := cabW * 0.44
	winMesh.addQuad(
		mtrwlVec3(aftWinW*0.5, winY0, zBack-0.025),
		mtrwlVec3(-aftWinW*0.5, winY0, zBack-0.025),
		mtrwlVec3(-aftWinW*0.5, winY1, zBack-0.025),
		mtrwlVec3(aftWinW*0.5, winY1, zBack-0.025),
		0, 0, 1, 1,
	)
	// Watertight door on aft bulkhead.
	doorW := math.Min(0.74, cabW*0.28)
	doorH := math.Min(lowerH*0.92, 1.55)
	g.trim.addBox(-cabW*0.18, baseY+doorH*0.5+0.08, zBack-0.03, doorW, doorH, 0.06)
	g.metal.addBox(-cabW*0.18+doorW*0.32, baseY+doorH*0.5+0.08, zBack-0.07, 0.05, 0.16, 0.05)

	// Access ladder to wheelhouse roof on aft starboard side.
	ladX := cabW * 0.28
	ladZ := zBack - 0.10
	for _, dx := range []float64{-0.16, 0.16} {
		g.metal.addCylinder(mtrwlVec3(ladX+dx, baseY+0.05, ladZ), mtrwlVec3(ladX+dx, roofY+0.35, ladZ), 0.022, 0.022, 6, true, true)
	}
	rungs := 6
	for r := 1; r <= rungs; r++ {
		ry := baseY + float64(r)*(cabH/float64(rungs+1))
		g.metal.addCylinder(mtrwlVec3(ladX-0.16, ry, ladZ), mtrwlVec3(ladX+0.16, ry, ladZ), 0.018, 0.018, 6, true, true)
	}

	// Exhaust funnel stack aft of wheelhouse.
	funnelZ := zBack - math.Max(0.45, cabL*0.16)
	funnelH := cabH * 0.92
	funnelW := math.Min(0.75, cabW*0.24)
	funnelL := math.Min(0.95, cabL*0.26)
	g.cabin.addBox(0, baseY+funnelH*0.5, funnelZ, funnelW, funnelH, funnelL)
	g.trim.addBox(0, baseY+funnelH*0.76, funnelZ, funnelW+0.04, funnelH*0.20, funnelL+0.04)
	// Twin steel exhaust pipes rising from funnel casing.
	pipeTopY := baseY + funnelH + 0.58
	for _, dx := range []float64{-funnelW * 0.22, funnelW * 0.22} {
		g.metal.addCylinder(mtrwlVec3(dx, baseY+funnelH*0.85, funnelZ), mtrwlVec3(dx, pipeTopY, funnelZ), 0.085, 0.075, 10, false, true)
		g.metal.addBox(dx, pipeTopY+0.05, funnelZ-0.04, 0.19, 0.03, 0.22)
	}

	// Radar mast, marine radome, whip antennas, navigation lights & deck floodlights.
	mastZ := cabZ + cabL*0.08
	mastBaseY := roofY + 0.14
	mastTopY := math.Max(mastBaseY+1.4, opts.Height)
	mastH := mastTopY - mastBaseY
	// Tripod/A-frame mast legs.
	g.metal.addCylinder(mtrwlVec3(0, mastBaseY, mastZ+0.15), mtrwlVec3(0, mastTopY-0.15, mastZ-0.12), 0.068, 0.042, 10, true, true)
	for _, side := range []float64{1.0, -1.0} {
		g.metal.addCylinder(
			mtrwlVec3(side*cabW*0.24, mastBaseY, mastZ-0.28),
			mtrwlVec3(0, mastBaseY+mastH*0.62, mastZ-0.02),
			0.045, 0.032, 8, true, true,
		)
	}
	// Crosstree yardarm.
	yardY := mastBaseY + mastH*0.58
	yardHalfW := math.Max(0.75, cabW*0.38)
	g.metal.addCylinder(mtrwlVec3(-yardHalfW, yardY, mastZ-0.02), mtrwlVec3(yardHalfW, yardY, mastZ-0.02), 0.032, 0.032, 8, true, true)

	// Radar scanner platform & marine radome.
	radY := mastBaseY + mastH*0.34
	g.metal.addBox(0, radY, mastZ+0.26, 0.56, 0.06, 0.48)
	if opts.Style == mtrwlStyleStern {
		// Open-array rotating radar bar for North Atlantic stern trawler.
		g.cabin.addBox(0, radY+0.12, mastZ+0.28, 0.34, 0.18, 0.24)
		g.cabin.addBox(0, radY+0.24, mastZ+0.28, 1.15, 0.09, 0.13)
	} else {
		// Enclosed marine radome drum.
		g.cabin.addCylinder(mtrwlVec3(0, radY+0.03, mastZ+0.28), mtrwlVec3(0, radY+0.28, mastZ+0.28), 0.30, 0.27, 14, true, true)
	}

	// Twin VHF whip antennas.
	for _, side := range []float64{1.0, -1.0} {
		g.metal.addCylinder(
			mtrwlVec3(side*yardHalfW*0.85, yardY, mastZ-0.02),
			mtrwlVec3(side*yardHalfW*0.92, mastTopY+0.35, mastZ-0.12),
			0.014, 0.008, 6, true, true,
		)
	}

	// Lamp lens mesh: emissive when lit, glass when unlit.
	lampMesh := g.glass
	if opts.Lit {
		lampMesh = g.emissive
	}

	// Masthead steaming beacon light.
	g.metal.addCylinder(mtrwlVec3(0, mastTopY-0.18, mastZ-0.12), mtrwlVec3(0, mastTopY-0.06, mastZ-0.12), 0.065, 0.065, 10, true, true)
	lampMesh.addSphere(mtrwlVec3(0, mastTopY, mastZ-0.12), 0.085, 8, 12)

	// Port & starboard navigation light housings on bridge wings.
	for _, side := range []float64{1.0, -1.0} {
		nx := side * (halfW + 0.12)
		ny := roofY + 0.22
		nz := zFrontTop - 0.16
		g.metal.addBox(nx, ny, nz, 0.14, 0.18, 0.18)
		lampMesh.addSphere(mtrwlVec3(nx+side*0.04, ny, nz+0.07), 0.06, 6, 10)
	}

	// Aft-facing deck floodlight pods mounted on crosstree & cabin roof brow.
	for _, side := range []float64{1.0, -1.0} {
		fx := side * yardHalfW * 0.55
		g.metal.addBox(fx, yardY-0.09, mastZ-0.10, 0.24, 0.16, 0.14)
		lampMesh.addBox(fx, yardY-0.09, mastZ-0.18, 0.20, 0.12, 0.03)
	}
	// Roof-edge aft work floodlight.
	g.metal.addBox(0, roofY+0.12, zBack-0.04, 0.34, 0.14, 0.14)
	lampMesh.addBox(0, roofY+0.12, zBack-0.12, 0.28, 0.10, 0.03)

	// Stern style: white/orange inflatable life-raft canister on cabin roof.
	if opts.Style == mtrwlStyleStern {
		g.cabin.addCylinder(
			mtrwlVec3(-halfW*0.58, roofY+0.34, zBack+0.35),
			mtrwlVec3(-halfW*0.58, roofY+0.34, zBack+1.05),
			0.22, 0.22, 12, true, true,
		)
		g.trim.addTorus(mtrwlVec3(-halfW*0.58, roofY+0.34, zBack+0.70), math3d.Vec3{X: 0, Y: 0, Z: 1}, 0.225, 0.025, 12, 6)
	}

	return mtrwlCabinGeom{
		centerZ:  cabZ,
		width:    cabW,
		length:   cabL,
		baseY:    baseY,
		roofY:    roofY,
		mastTopY: mastTopY,
	}
}

// ---------------------------------------------------------------------------
// Twin Trawl Winch Drums & Rigging (A-frame Gantry / Outrigger Booms / Derrick)
// ---------------------------------------------------------------------------

func mtrwlBuildWinchAndRigging(g *mtrwlMeshGroups, hp mtrwlHullParams, cab mtrwlCabinGeom, opts mtrwlOptions) {
	// Twin trawl net winch drums with wound cable positioned on aft working deck.
	winchU := 0.44
	if opts.Style == mtrwlStyleWooden {
		winchU = 0.26
	}
	winchZ := hp.zAt(winchU)
	winchY := hp.deckYAt(winchU)
	winchSpan := math.Min(hp.beam*0.54, 2.8)
	drumR := math.Max(0.24, math.Min(0.42, hp.beam*0.072))
	drumY := winchY + drumR + 0.16

	// Heavy steel winch bedplate & 3 stanchion frames.
	g.metal.addBox(0, winchY+0.08, winchZ, winchSpan+0.36, 0.16, drumR*2.1)
	for _, fx := range []float64{-winchSpan * 0.5, 0, winchSpan * 0.5} {
		g.metal.addBox(fx, winchY+drumR+0.12, winchZ, 0.11, drumR*2.0+0.18, drumR*1.9)
	}
	// Central drive axle shaft.
	g.metal.addCylinder(
		mtrwlVec3(-winchSpan*0.56, drumY, winchZ),
		mtrwlVec3(winchSpan*0.56, drumY, winchZ),
		0.075, 0.075, 10, true, true,
	)

	// Twin side-by-side drums with flanges and wound trawl cable wraps.
	drumHalf := winchSpan*0.25 - 0.10
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * winchSpan * 0.25
		x0 := cx - drumHalf
		x1 := cx + drumHalf
		// End flanges.
		g.metal.addCylinder(mtrwlVec3(x0, drumY, winchZ), mtrwlVec3(x0+0.05, drumY, winchZ), drumR*1.12, drumR*1.12, 14, true, true)
		g.metal.addCylinder(mtrwlVec3(x1-0.05, drumY, winchZ), mtrwlVec3(x1, drumY, winchZ), drumR*1.12, drumR*1.12, 14, true, true)
		// Wound trawl cable coil rings.
		wraps := 6
		for w := 0; w < wraps; w++ {
			t := float64(w) / float64(wraps-1)
			wx := (x0 + 0.08) + t*((x1-0.08)-(x0+0.08))
			g.rope.addTorus(mtrwlVec3(wx, drumY, winchZ), math3d.Vec3{X: 1, Y: 0, Z: 0}, drumR*0.76, drumR*0.18, 14, 6)
		}
	}
	// Handwheel brake on starboard side.
	g.trim.addTorus(mtrwlVec3(winchSpan*0.58, drumY, winchZ), math3d.Vec3{X: 1, Y: 0, Z: 0}, drumR*0.58, 0.032, 12, 6)

	// Style-specific trawl gantry / outrigger booms / wooden derrick controlled by opts.Booms.
	switch opts.Style {
	case mtrwlStyleStern:
		mtrwlBuildSternGantry(g, hp, opts, winchZ, winchSpan, drumY, drumR)
	case mtrwlStyleShrimp:
		mtrwlBuildShrimpOutriggers(g, hp, cab, opts, winchZ, winchSpan, drumY)
	case mtrwlStyleWooden:
		mtrwlBuildWoodenDerrick(g, hp, cab, opts, winchZ, drumY)
	}
}

func mtrwlBuildSternGantry(g *mtrwlMeshGroups, hp mtrwlHullParams, opts mtrwlOptions, winchZ, winchSpan, drumY, drumR float64) {
	// Heavy aft A-frame stern gantry straddling the sloped trawl ramp.
	// opts.Booms pivots the gantry aft from upright (0.0 -> 8 deg aft) to deployed (1.0 -> 38 deg aft).
	gantryU := 0.08
	gx, gy, gz := hp.hullPoint(gantryU, 1.0)
	baseHalfW := gx * 0.84
	topHalfW := gx * 0.62
	gantryH := math.Max(2.6, math.Min(opts.Height*0.64, hp.beam*0.78))
	tiltRad := (8.0 + 30.0*opts.Booms) * math.Pi / 180.0
	topY := gy + gantryH*math.Cos(tiltRad)
	topZ := gz - gantryH*math.Sin(tiltRad)

	// Twin inclined A-frame legs (main leg + forward diagonal brace) on port & starboard.
	for _, side := range []float64{1.0, -1.0} {
		footMain := mtrwlVec3(side*baseHalfW, gy+0.05, gz)
		footBrace := mtrwlVec3(side*baseHalfW, gy+0.05, gz+hp.length*0.09)
		head := mtrwlVec3(side*topHalfW, topY, topZ)
		g.trim.addBeam(footMain, head, 0.20, 0.24)
		g.metal.addBeam(footBrace, head, 0.13, 0.15)
		// Pivot hinge block at deck.
		g.metal.addBox(side*baseHalfW, gy+0.18, gz, 0.34, 0.36, 0.42)
	}

	// Heavy overhead crossbeam arch & stiffening gussets.
	g.trim.addBeam(mtrwlVec3(-topHalfW-0.14, topY, topZ), mtrwlVec3(topHalfW+0.14, topY, topZ), 0.24, 0.26)
	g.metal.addBeam(mtrwlVec3(-topHalfW*0.92, topY-0.42, topZ+0.08), mtrwlVec3(topHalfW*0.92, topY-0.42, topZ+0.08), 0.11, 0.11)

	// Hanging trawl blocks (pulleys), warp cables from winch drums, and twin trawl doors (otter boards).
	for _, side := range []float64{-1.0, 1.0} {
		blockX := side * topHalfW * 0.58
		blockPos := mtrwlVec3(blockX, topY-0.36, topZ)
		g.metal.addCylinder(mtrwlVec3(blockX-0.08, topY-0.36, topZ), mtrwlVec3(blockX+0.08, topY-0.36, topZ), 0.17, 0.17, 12, true, true)
		g.metal.addCylinder(mtrwlVec3(blockX, topY-0.10, topZ), mtrwlVec3(blockX, topY-0.24, topZ), 0.04, 0.04, 8, true, true)

		// Warp cable from winch drum to gantry block and down the stern ramp.
		winchExit := mtrwlVec3(side*winchSpan*0.25, drumY+drumR*0.65, winchZ-drumR*0.5)
		g.rope.addRopeCurve(winchExit, blockPos, 0.14, 0.026, 8)
		rampEnd := mtrwlVec3(blockX*0.85, gy-hp.hullDepth*0.22, gz-0.20)
		g.rope.addCylinder(blockPos, rampEnd, 0.024, 0.024, 6, true, true)

		// Heavy steel otter board (trawl door) hung at stern quarter.
		doorX := side * (baseHalfW - 0.10)
		doorY := gy + hp.bulwarkH*0.55
		doorZ := gz + 0.35
		g.metal.addBox(doorX, doorY, doorZ, 0.14, 0.92, 1.25)
		g.trim.addBox(doorX+side*0.06, doorY, doorZ, 0.04, 0.72, 1.05)
	}
}

func mtrwlBuildShrimpOutriggers(g *mtrwlMeshGroups, hp mtrwlHullParams, cab mtrwlCabinGeom, opts mtrwlOptions, winchZ, winchSpan, drumY float64) {
	// Stout midship kingpost mast aft of wheelhouse supporting wide twin splayed outrigger booms.
	mastZ := cab.centerZ - cab.length*0.5 - hp.length*0.07
	mastBaseY := hp.deckYAt(0.45)
	mastTopY := math.Max(cab.roofY+2.4, opts.Height*0.95)

	// Twin A-frame kingpost legs + top crosshead.
	g.trim.addCylinder(mtrwlVec3(-0.36, mastBaseY, mastZ), mtrwlVec3(-0.18, mastTopY, mastZ), 0.10, 0.075, 10, true, true)
	g.trim.addCylinder(mtrwlVec3(0.36, mastBaseY, mastZ), mtrwlVec3(0.18, mastTopY, mastZ), 0.10, 0.075, 10, true, true)
	g.metal.addBeam(mtrwlVec3(-0.55, mastTopY-0.08, mastZ), mtrwlVec3(0.55, mastTopY-0.08, mastZ), 0.12, 0.14)

	// Outrigger boom length & deployment angle controlled by opts.Booms (0.0 stowed upright ~12 deg, 1.0 splayed ~74 deg).
	boomLen := math.Max(hp.beam*0.95, hp.length*0.36)
	splayRad := (12.0 + 62.0*opts.Booms) * math.Pi / 180.0
	hingeY := mastBaseY + hp.bulwarkH + 0.15
	hingeX := hp.halfBeamAt(0.45) * 0.88

	for _, side := range []float64{1.0, -1.0} {
		pBase := mtrwlVec3(side*hingeX, hingeY, mastZ)
		tipX := side * (hingeX + boomLen*math.Sin(splayRad))
		tipY := hingeY + boomLen*math.Cos(splayRad)
		tipZ := mastZ - boomLen*0.08*opts.Booms
		pTip := mtrwlVec3(tipX, tipY, tipZ)

		// Main steel outrigger boom + twin stabilizer spreader struts.
		g.trim.addCylinder(pBase, pTip, 0.072, 0.044, 10, true, true)
		midPt := mtrwlAdd3(mtrwlScale3(pBase, 0.45), mtrwlScale3(pTip, 0.55))
		g.metal.addCylinder(mtrwlVec3(side*hingeX, hingeY, mastZ+0.75), midPt, 0.032, 0.026, 8, true, true)
		g.metal.addCylinder(mtrwlVec3(side*hingeX, hingeY, mastZ-0.75), midPt, 0.032, 0.026, 8, true, true)

		// Topping-lift stay cables from kingpost head to boom mid & tip.
		mastHead := mtrwlVec3(side*0.42, mastTopY-0.08, mastZ)
		g.rope.addRopeCurve(mastHead, pTip, 0.08, 0.020, 6)
		g.rope.addRopeCurve(mastHead, midPt, 0.05, 0.018, 5)

		// Hanging net pulley block & suspended shrimp trawl net bag at boom tip.
		blockPos := mtrwlVec3(tipX, tipY-0.28, tipZ)
		g.metal.addCylinder(mtrwlVec3(tipX, tipY-0.28, tipZ-0.07), mtrwlVec3(tipX, tipY-0.28, tipZ+0.07), 0.13, 0.13, 10, true, true)
		g.metal.addCylinder(pTip, blockPos, 0.025, 0.025, 6, true, true)

		// Cable from winch drum up to kingpost & out to pulley block.
		g.rope.addRopeCurve(mtrwlVec3(side*winchSpan*0.25, drumY+0.20, winchZ), blockPos, 0.16, 0.018, 6)

		// Hanging furled shrimp trawl net cone dangling below boom tip (kept safely above Y=0.35).
		netTopY := tipY - 0.36
		netLen := math.Min(1.65, math.Max(0.55, netTopY-0.45))
		netBotY := netTopY - netLen
		g.rope.addCylinder(mtrwlVec3(tipX, netTopY, tipZ), mtrwlVec3(tipX, netBotY, tipZ), 0.24, 0.06, 10, true, true)
		g.trim.addTorus(mtrwlVec3(tipX, netTopY-0.08, tipZ), math3d.Vec3{X: 0, Y: 1, Z: 0}, 0.24, 0.028, 12, 6)
	}
}

func mtrwlBuildWoodenDerrick(g *mtrwlMeshGroups, hp mtrwlHullParams, cab mtrwlCabinGeom, opts mtrwlOptions, winchZ, drumY float64) {
	// Stout timber foremast stepped forward of the midship wheelhouse with swinging wooden boom derrick.
	mastU := 0.68
	mastZ := hp.zAt(mastU)
	mastBaseY := hp.deckYAt(mastU)
	mastTopY := math.Max(cab.roofY+2.2, opts.Height*0.94)

	// Tapered wooden mast with iron collar bands.
	g.hull.addCylinder(mtrwlVec3(0, mastBaseY, mastZ), mtrwlVec3(0, mastTopY, mastZ), 0.14, 0.085, 12, true, true)
	for _, f := range []float64{0.25, 0.55, 0.88} {
		by := mastBaseY + (mastTopY-mastBaseY)*f
		g.metal.addTorus(mtrwlVec3(0, by, mastZ), math3d.Vec3{X: 0, Y: 1, Z: 0}, 0.13-0.03*f, 0.025, 12, 6)
	}
	// Standing rigging shrouds to port & starboard gunwales.
	mx, my, _ := hp.hullPoint(mastU, 1.0)
	for _, side := range []float64{1.0, -1.0} {
		g.rope.addCylinder(mtrwlVec3(side*(mx-0.12), my+hp.bulwarkH, mastZ-0.25), mtrwlVec3(side*0.09, mastTopY-0.28, mastZ), 0.018, 0.018, 6, true, true)
	}
	// Forestay to bow stem.
	_, bowY, bowZ := hp.hullPoint(0.95, 1.0)
	g.rope.addCylinder(mtrwlVec3(0, bowY+hp.bulwarkH, bowZ), mtrwlVec3(0, mastTopY-0.20, mastZ), 0.020, 0.020, 6, true, true)

	// Wooden boom derrick hinged on mast, slewed outward/elevated by opts.Booms.
	boomBase := mtrwlVec3(0, mastBaseY+0.95, mastZ-0.16)
	boomLen := math.Max(hp.beam*0.72, hp.length*0.26)
	elevRad := (58.0 - 34.0*opts.Booms) * math.Pi / 180.0
	slewRad := (8.0 + 48.0*opts.Booms) * math.Pi / 180.0
	horiz := boomLen * math.Cos(elevRad)
	tipX := horiz * math.Sin(slewRad)
	tipY := float64(boomBase.Y) + boomLen*math.Sin(elevRad)
	tipZ := float64(boomBase.Z) - horiz*math.Cos(slewRad)
	boomTip := mtrwlVec3(tipX, tipY, tipZ)

	g.crate.addCylinder(boomBase, boomTip, 0.085, 0.058, 10, true, true)
	// Topping-lift tackle & hanging cargo/net hoist hook.
	g.rope.addRopeCurve(mtrwlVec3(0, mastTopY-0.25, mastZ), boomTip, 0.06, 0.020, 6)
	hoistDrop := math.Min(1.35, math.Max(0.45, tipY-mastBaseY-0.75))
	hookPos := mtrwlVec3(tipX, tipY-hoistDrop, tipZ)
	g.rope.addCylinder(boomTip, hookPos, 0.018, 0.018, 6, true, true)
	g.metal.addCylinder(mtrwlVec3(tipX-0.06, tipY-0.20, tipZ), mtrwlVec3(tipX+0.06, tipY-0.20, tipZ), 0.11, 0.11, 10, true, true)
	g.metal.addTorus(hookPos, math3d.Vec3{X: 0, Y: 0, Z: 1}, 0.10, 0.028, 10, 6)

	// Aft gallows frame on starboard quarter for hauling coastal trawl/pots.
	galU := 0.14
	gx, gy, gz := hp.hullPoint(galU, 1.0)
	galH := 1.65
	g.metal.addCylinder(mtrwlVec3(gx-0.22, gy+0.05, gz-0.55), mtrwlVec3(gx-0.38, gy+galH, gz-0.35), 0.055, 0.048, 8, true, true)
	g.metal.addCylinder(mtrwlVec3(gx-0.22, gy+0.05, gz+0.55), mtrwlVec3(gx-0.38, gy+galH, gz+0.35), 0.055, 0.048, 8, true, true)
	g.metal.addBeam(mtrwlVec3(gx-0.38, gy+galH, gz-0.38), mtrwlVec3(gx-0.38, gy+galH, gz+0.38), 0.09, 0.11)
	g.rope.addRopeCurve(mtrwlVec3(0.35, drumY+0.15, winchZ), mtrwlVec3(gx-0.38, gy+galH-0.12, gz), 0.10, 0.018, 6)
}

// ---------------------------------------------------------------------------
// Deck Cargo: Stacked Fish-Catch Crates, Lobster Pots, Coiled Ropes & Buoys
// ---------------------------------------------------------------------------

func mtrwlBuildDeckProps(g *mtrwlMeshGroups, hp mtrwlHullParams, opts mtrwlOptions, rng *mtrwlRNG) {
	// Helper to add a ribbed fish-catch crate.
	addFishCrate := func(cx, baseY, cz, yaw float64) {
		cw, ch, cl := 0.68, 0.34, 0.46
		g.crate.addRotatedBoxY(cx, baseY+ch*0.5, cz, cw, ch, cl, yaw)
		// Top rim & corner reinforcement ribs.
		g.trim.addRotatedBoxY(cx, baseY+ch-0.03, cz, cw+0.04, 0.06, cl+0.04, yaw)
	}

	// Stacked fish-catch crates on port & starboard working deck.
	crateZoneU := 0.24
	if opts.Style == mtrwlStyleWooden {
		crateZoneU = 0.72
	}
	cz := hp.zAt(crateZoneU)
	cy := hp.deckYAt(crateZoneU)
	halfB := hp.halfBeamAt(crateZoneU)

	// Port stack (2 tiers) and starboard stack (1-2 tiers).
	portX := -(halfB - 0.72)
	if portX < -0.55 {
		addFishCrate(portX, cy, cz-0.26, rng.rangeF(-0.14, 0.14))
		addFishCrate(portX+0.04, cy+0.34, cz-0.22, rng.rangeF(-0.18, 0.18))
		addFishCrate(portX+0.06, cy, cz+0.34, rng.rangeF(-0.12, 0.12))
	}
	stbdX := halfB - 0.72
	if stbdX > 0.55 {
		addFishCrate(stbdX, cy, cz+0.12, rng.rangeF(-0.16, 0.16))
		addFishCrate(stbdX-0.03, cy+0.34, cz+0.14, rng.rangeF(-0.20, 0.20))
	}

	// Wooden style: slatted lobster pots stacked on aft stern deck.
	if opts.Style == mtrwlStyleWooden {
		potZ := hp.zAt(0.14)
		potY := hp.deckYAt(0.14)
		potHalfB := hp.halfBeamAt(0.14)
		addLobsterPot := func(px, py, pz, yaw float64) {
			pw, ph, pl := 0.86, 0.44, 0.54
			// Bottom base & wooden frame rails.
			g.crate.addRotatedBoxY(px, py+0.04, pz, pw, 0.08, pl, yaw)
			g.crate.addRotatedBoxY(px, py+ph-0.03, pz, pw, 0.06, pl, yaw)
			// Slatted vertical ribs & netting core.
			g.rope.addRotatedBoxY(px, py+ph*0.5, pz, pw*0.90, ph*0.80, pl*0.86, yaw)
			for s := -2; s <= 2; s++ {
				off := float64(s) * pw * 0.21
				cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
				sx := px + off*cyaw
				sz := pz - off*syaw
				g.crate.addRotatedBoxY(sx, py+ph*0.5, sz, 0.045, ph, pl+0.02, yaw)
			}
		}
		if potHalfB > 1.0 {
			addLobsterPot(-potHalfB*0.42, potY, potZ, rng.rangeF(-0.15, 0.15))
			addLobsterPot(-potHalfB*0.40, potY+0.44, potZ+0.04, rng.rangeF(-0.22, 0.22))
			addLobsterPot(potHalfB*0.34, potY, potZ+0.35, rng.rangeF(-0.18, 0.18))
		}
	}

	// Shrimp style: sorting table on aft working deck.
	if opts.Style == mtrwlStyleShrimp {
		tabZ := hp.zAt(0.18)
		tabY := hp.deckYAt(0.18)
		tabW := math.Min(1.6, hp.beam*0.32)
		g.crate.addBox(0, tabY+0.78, tabZ, tabW, 0.08, 0.96)
		g.trim.addBox(0, tabY+0.86, tabZ-0.46, tabW, 0.16, 0.05)
		g.trim.addBox(0, tabY+0.86, tabZ+0.46, tabW, 0.16, 0.05)
		for _, sx := range []float64{-tabW * 0.44, tabW * 0.44} {
			for _, sz := range []float64{-0.40, 0.40} {
				g.metal.addCylinder(mtrwlVec3(sx, tabY, tabZ+sz), mtrwlVec3(sx, tabY+0.76, tabZ+sz), 0.032, 0.032, 8, true, true)
			}
		}
	}

	// Coiled hawser ropes on foredeck and aft corner.
	coilSpots := [][2]float64{
		{0.80, -0.35},
		{0.18, 0.48},
	}
	for _, spot := range coilSpots {
		cu := spot[0]
		cx := hp.halfBeamAt(cu) * spot[1]
		cyDeck := hp.deckYAt(cu)
		czDeck := hp.zAt(cu)
		for layer := 0; layer < 3; layer++ {
			rMaj := 0.28 - float64(layer)*0.045
			g.rope.addTorus(
				mtrwlVec3(cx, cyDeck+0.045+float64(layer)*0.075, czDeck),
				math3d.Vec3{X: 0, Y: 1, Z: 0},
				rMaj, 0.042, 14, 7,
			)
		}
	}

	// Clustered fishing buoy floats tucked along bulwarks.
	buoyU := 0.30
	bx := -(hp.halfBeamAt(buoyU) - 0.42)
	by := hp.deckYAt(buoyU)
	bz := hp.zAt(buoyU) + 0.85
	for i := 0; i < 4; i++ {
		ang := float64(i) * 1.55
		rad := 0.15 + rng.rangeF(-0.02, 0.025)
		ox := math.Cos(ang) * 0.22
		oz := math.Sin(ang) * 0.22
		oy := rad
		if i == 3 {
			ox, oz, oy = 0, 0, rad*2.2
		}
		g.trim.addSphere(mtrwlVec3(bx+ox, by+oy, bz+oz), rad, 8, 12)
		g.rope.addTorus(mtrwlVec3(bx+ox, by+oy+rad*0.85, bz+oz), math3d.Vec3{X: 1, Y: 0, Z: 0}, 0.04, 0.015, 8, 5)
	}
}

// ---------------------------------------------------------------------------
// Style Material Palettes
// ---------------------------------------------------------------------------

type mtrwlPalette struct {
	hullColor     [3]float32
	hullRough     float32
	hullMetal     float32
	antifoulColor [3]float32
	deckColor     [3]float32
	deckRough     float32
	deckMetal     float32
	cabinColor    [3]float32
	trimColor     [3]float32
	trimRough     float32
	metalColor    [3]float32
	metalRough    float32
	metalMetal    float32
	crateColor    [3]float32
	ropeColor     [3]float32
	emissiveColor [3]float32
	emissiveGlow  [3]float32
}

func mtrwlPaletteForStyle(style string) mtrwlPalette {
	switch style {
	case mtrwlStyleShrimp:
		// White-and-teal Gulf shrimper.
		return mtrwlPalette{
			hullColor:     [3]float32{0.89, 0.91, 0.92},
			hullRough:     0.46,
			hullMetal:     0.06,
			antifoulColor: [3]float32{0.44, 0.14, 0.12},
			deckColor:     [3]float32{0.56, 0.60, 0.62},
			deckRough:     0.78,
			deckMetal:     0.12,
			cabinColor:    [3]float32{0.93, 0.94, 0.92},
			trimColor:     [3]float32{0.10, 0.48, 0.50},
			trimRough:     0.42,
			metalColor:    [3]float32{0.54, 0.58, 0.60},
			metalRough:    0.42,
			metalMetal:    0.76,
			crateColor:    [3]float32{0.22, 0.52, 0.66},
			ropeColor:     [3]float32{0.68, 0.60, 0.44},
			emissiveColor: [3]float32{1.00, 0.92, 0.72},
			emissiveGlow:  [3]float32{1.85, 1.55, 0.95},
		}
	case mtrwlStyleWooden:
		// Weathered planked coastal wooden trawler with cream cabin.
		return mtrwlPalette{
			hullColor:     [3]float32{0.24, 0.30, 0.36},
			hullRough:     0.82,
			hullMetal:     0.02,
			antifoulColor: [3]float32{0.38, 0.15, 0.11},
			deckColor:     [3]float32{0.50, 0.41, 0.30},
			deckRough:     0.86,
			deckMetal:     0.02,
			cabinColor:    [3]float32{0.88, 0.84, 0.74},
			trimColor:     [3]float32{0.58, 0.19, 0.14},
			trimRough:     0.64,
			metalColor:    [3]float32{0.34, 0.35, 0.36},
			metalRough:    0.58,
			metalMetal:    0.72,
			crateColor:    [3]float32{0.62, 0.48, 0.30},
			ropeColor:     [3]float32{0.64, 0.55, 0.39},
			emissiveColor: [3]float32{1.00, 0.86, 0.58},
			emissiveGlow:  [3]float32{1.90, 1.40, 0.72},
		}
	default:
		// North Atlantic steel blue-and-orange stern trawler.
		return mtrwlPalette{
			hullColor:     [3]float32{0.14, 0.28, 0.44},
			hullRough:     0.52,
			hullMetal:     0.38,
			antifoulColor: [3]float32{0.46, 0.12, 0.10},
			deckColor:     [3]float32{0.28, 0.33, 0.36},
			deckRough:     0.76,
			deckMetal:     0.32,
			cabinColor:    [3]float32{0.90, 0.91, 0.90},
			trimColor:     [3]float32{0.86, 0.36, 0.10},
			trimRough:     0.44,
			metalColor:    [3]float32{0.38, 0.42, 0.45},
			metalRough:    0.46,
			metalMetal:    0.82,
			crateColor:    [3]float32{0.18, 0.44, 0.64},
			ropeColor:     [3]float32{0.52, 0.48, 0.40},
			emissiveColor: [3]float32{1.00, 0.90, 0.68},
			emissiveGlow:  [3]float32{2.00, 1.65, 1.00},
		}
	}
}

// ---------------------------------------------------------------------------
// Full Assembly, Grounding & GLB Export
// ---------------------------------------------------------------------------

func mtrwlBuildModel(rawOpts mtrwlOptions) (*scenemodel.Built, mtrwlReport, error) {
	opts, err := mtrwlNormalizeOptions(rawOpts)
	if err != nil {
		return nil, mtrwlReport{}, err
	}

	rng := mtrwlNewRNG(opts.Seed)
	g := &mtrwlMeshGroups{
		hull:     &mtrwlSubmesh{},
		antifoul: &mtrwlSubmesh{},
		deck:     &mtrwlSubmesh{},
		cabin:    &mtrwlSubmesh{},
		trim:     &mtrwlSubmesh{},
		metal:    &mtrwlSubmesh{},
		rubber:   &mtrwlSubmesh{},
		crate:    &mtrwlSubmesh{},
		rope:     &mtrwlSubmesh{},
		glass:    &mtrwlSubmesh{},
		emissive: &mtrwlSubmesh{},
	}

	hp := mtrwlMakeHullParams(opts)
	mtrwlBuildHull(g, hp, opts, rng)
	cab := mtrwlBuildSuperstructure(g, hp, opts)
	mtrwlBuildWinchAndRigging(g, hp, cab, opts)
	mtrwlBuildDeckProps(g, hp, opts, rng)

	// Ground model strictly at y = 0.
	allMeshes := []*mtrwlSubmesh{
		g.hull, g.antifoul, g.deck, g.cabin, g.trim,
		g.metal, g.rubber, g.crate, g.rope, g.glass, g.emissive,
	}
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yShift := float32(-minY)
	if math.Abs(minY) > 1e-9 {
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].Y += yShift
			}
		}
	}

	pal := mtrwlPaletteForStyle(opts.Style)
	type mtrwlPartSpec struct {
		mesh *mtrwlSubmesh
		mat  scenemodel.Material
	}
	specs := []mtrwlPartSpec{
		{
			mesh: g.hull,
			mat: scenemodel.Material{
				Name:      "trawler_hull",
				BaseColor: math3d.Vec4{X: pal.hullColor[0], Y: pal.hullColor[1], Z: pal.hullColor[2], W: 1},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			mesh: g.antifoul,
			mat: scenemodel.Material{
				Name:      "trawler_antifoul",
				BaseColor: math3d.Vec4{X: pal.antifoulColor[0], Y: pal.antifoulColor[1], Z: pal.antifoulColor[2], W: 1},
				Roughness: 0.72,
				Metallic:  0.08,
			},
		},
		{
			mesh: g.deck,
			mat: scenemodel.Material{
				Name:      "trawler_deck",
				BaseColor: math3d.Vec4{X: pal.deckColor[0], Y: pal.deckColor[1], Z: pal.deckColor[2], W: 1},
				Roughness: pal.deckRough,
				Metallic:  pal.deckMetal,
			},
		},
		{
			mesh: g.cabin,
			mat: scenemodel.Material{
				Name:      "trawler_cabin",
				BaseColor: math3d.Vec4{X: pal.cabinColor[0], Y: pal.cabinColor[1], Z: pal.cabinColor[2], W: 1},
				Roughness: 0.48,
				Metallic:  0.08,
			},
		},
		{
			mesh: g.trim,
			mat: scenemodel.Material{
				Name:      "trawler_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
				Roughness: pal.trimRough,
				Metallic:  0.14,
			},
		},
		{
			mesh: g.metal,
			mat: scenemodel.Material{
				Name:      "trawler_metal",
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: g.rubber,
			mat: scenemodel.Material{
				Name:      "trawler_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			mesh: g.crate,
			mat: scenemodel.Material{
				Name:      "trawler_crate",
				BaseColor: math3d.Vec4{X: pal.crateColor[0], Y: pal.crateColor[1], Z: pal.crateColor[2], W: 1},
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			mesh: g.rope,
			mat: scenemodel.Material{
				Name:      "trawler_rope",
				BaseColor: math3d.Vec4{X: pal.ropeColor[0], Y: pal.ropeColor[1], Z: pal.ropeColor[2], W: 1},
				Roughness: 0.90,
				Metallic:  0.04,
			},
		},
		{
			mesh: g.glass,
			mat: scenemodel.Material{
				Name:      "trawler_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.22, W: 1},
				Roughness: 0.12,
				Metallic:  0.18,
			},
		},
		{
			mesh: g.emissive,
			mat: scenemodel.Material{
				Name:      "trawler_emissive",
				BaseColor: math3d.Vec4{X: pal.emissiveColor[0], Y: pal.emissiveColor[1], Z: pal.emissiveColor[2], W: 1},
				Roughness: 0.18,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: pal.emissiveGlow[0], Y: pal.emissiveGlow[1], Z: pal.emissiveGlow[2]},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.WithArea(sp.mesh.positions, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trawler")
	if err := root.AddChild(node); err != nil {
		return nil, mtrwlReport{}, fmt.Errorf("gen mesh fishingboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trawler": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trawler",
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

	rep := mtrwlReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Booms:     opts.Booms,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrwlCleanVec3(bMin),
		BoundsMax: mtrwlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrwlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtrwlWriteGLB(outPath string, opts mtrwlOptions) (mtrwlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrwlReport{}, errors.New("gen mesh fishingboat: output path is required")
	}

	built, rep, err := mtrwlBuildModel(opts)
	if err != nil {
		return mtrwlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrwlReport{}, fmt.Errorf("gen mesh fishingboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrwlReport{}, fmt.Errorf("gen mesh fishingboat: mkdir: %w", err)
	}
	if err := mtrwlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrwlReport{}, fmt.Errorf("gen mesh fishingboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrwlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfishingboat-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
