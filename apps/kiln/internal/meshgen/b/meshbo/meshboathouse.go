package meshbo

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbthsStyleLakeside = "lakeside"
	mbthsStyleNordic   = "nordic"
	mbthsStyleHarbor   = "harbor"

	mbthsDefaultStyle        = mbthsStyleLakeside
	mbthsDefaultWidth        = 6.0
	mbthsDefaultDepth        = 8.5
	mbthsDefaultHeight       = 4.8
	mbthsDefaultPilingHeight = 1.6
	mbthsDefaultLit          = true
	mbthsDefaultSeed         = int64(1)

	mbthsMinWidth        = 3.5
	mbthsMaxWidth        = 16.0
	mbthsMinDepth        = 4.5
	mbthsMaxDepth        = 22.0
	mbthsMinHeight       = 2.8
	mbthsMaxHeight       = 10.0
	mbthsMinPilingHeight = 0.5
	mbthsMaxPilingHeight = 4.5
)

var MeshboathouseCommand = &clikit.Command{
	Name:    "meshboathouse",
	Summary: "Generate procedural lakeside timber boathouse, Nordic fjord naust, and coastal harbor slipway boathouse GLBs",
	Define:  mbthsDefine,
}

type mbthsOptions struct {
	Style        string
	Width        float64
	Depth        float64
	Height       float64
	PilingHeight float64
	Lit          bool
	Seed         int64
}

type mbthsReport struct {
	Output       string     `json:"output,omitempty"`
	Style        string     `json:"style"`
	Width        float64    `json:"width"`
	Depth        float64    `json:"depth"`
	Height       float64    `json:"height"`
	PilingHeight float64    `json:"pilingHeight"`
	Lit          bool       `json:"lit"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	Materials    []string   `json:"materials"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mbthsResult struct {
	clikit.Result
	mbthsReport
}

func mbthsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath      string
		style        string
		width        float64
		depth        float64
		height       float64
		pilingHeight float64
		lit          bool
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbthsDefaultStyle, "boathouse `style`: lakeside, nordic, or harbor")
	fs.Float64Var(&width, "width", mbthsDefaultWidth, "boathouse shed width along X in `metres` in [3.5, 16.0]")
	fs.Float64Var(&depth, "depth", mbthsDefaultDepth, "boathouse shed depth along Z in `metres` in [4.5, 22.0]")
	fs.Float64Var(&height, "height", mbthsDefaultHeight, "boathouse peak height above deck in `metres` in [2.8, 10.0]")
	fs.Float64Var(&pilingHeight, "piling-height", mbthsDefaultPilingHeight, "dock piling height from Y=0 to deck level in `metres` in [0.5, 4.5]")
	fs.BoolVar(&lit, "lit", mbthsDefaultLit, "illuminate dock lantern, beacon lamp, and interior windows with emissive glow")
	fs.Int64Var(&seed, "seed", mbthsDefaultSeed, "deterministic PRNG `seed` for plank, shingle, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boathouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boathouse needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mbthsStyleLakeside, mbthsStyleNordic, mbthsStyleHarbor:
		default:
			return clikit.Usagef("-style must be lakeside, nordic, or harbor, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mbthsMinWidth || width > mbthsMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mbthsMinWidth, mbthsMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbthsMinDepth || depth > mbthsMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mbthsMinDepth, mbthsMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mbthsMinHeight || height > mbthsMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mbthsMinHeight, mbthsMaxHeight, height)
		}
		if math.IsNaN(pilingHeight) || math.IsInf(pilingHeight, 0) || pilingHeight < mbthsMinPilingHeight || pilingHeight > mbthsMaxPilingHeight {
			return clikit.Usagef("-piling-height must be finite and in [%.1f, %.1f], got %v", mbthsMinPilingHeight, mbthsMaxPilingHeight, pilingHeight)
		}

		opts := mbthsOptions{
			Style:        style,
			Width:        width,
			Depth:        depth,
			Height:       height,
			PilingHeight: pilingHeight,
			Lit:          lit,
			Seed:         seed,
		}

		rep, err := mbthsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbthsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboathouse"},
			mbthsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, pilings=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.PilingHeight, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbthsNormalizeOptions(opts mbthsOptions) (mbthsOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbthsDefaultStyle
	}
	switch style {
	case mbthsStyleLakeside, mbthsStyleNordic, mbthsStyleHarbor:
	default:
		return mbthsOptions{}, fmt.Errorf("gen mesh boathouse: unsupported style %q", opts.Style)
	}

	width := opts.Width
	if width == 0 {
		width = mbthsDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mbthsMinWidth || width > mbthsMaxWidth {
		return mbthsOptions{}, fmt.Errorf("gen mesh boathouse: width must be in [%.1f, %.1f], got %v", mbthsMinWidth, mbthsMaxWidth, opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = mbthsDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbthsMinDepth || depth > mbthsMaxDepth {
		return mbthsOptions{}, fmt.Errorf("gen mesh boathouse: depth must be in [%.1f, %.1f], got %v", mbthsMinDepth, mbthsMaxDepth, opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = mbthsDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mbthsMinHeight || height > mbthsMaxHeight {
		return mbthsOptions{}, fmt.Errorf("gen mesh boathouse: height must be in [%.1f, %.1f], got %v", mbthsMinHeight, mbthsMaxHeight, opts.Height)
	}

	pilingHeight := opts.PilingHeight
	if pilingHeight == 0 {
		pilingHeight = mbthsDefaultPilingHeight
	}
	if math.IsNaN(pilingHeight) || math.IsInf(pilingHeight, 0) || pilingHeight < mbthsMinPilingHeight || pilingHeight > mbthsMaxPilingHeight {
		return mbthsOptions{}, fmt.Errorf("gen mesh boathouse: piling-height must be in [%.1f, %.1f], got %v", mbthsMinPilingHeight, mbthsMaxPilingHeight, opts.PilingHeight)
	}

	return mbthsOptions{
		Style:        style,
		Width:        width,
		Depth:        depth,
		Height:       height,
		PilingHeight: pilingHeight,
		Lit:          opts.Lit,
		Seed:         opts.Seed,
	}, nil
}

// ---------------------------------------------------------------------------
// Deterministic RNG (splitmix64)
// ---------------------------------------------------------------------------

type mbthsRNG struct {
	state uint64
}

func mbthsNewRNG(seed int64) *mbthsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbthsRNG{state: s}
}

func (r *mbthsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbthsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbthsRNG) rangeF(minV, maxV float64) float64 {
	return minV + (maxV-minV)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh & Procedural Geometry Primitives
// ---------------------------------------------------------------------------

type mbthsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbthsMeshGroups struct {
	wall     *mbthsSubmesh
	trim     *mbthsSubmesh
	roof     *mbthsSubmesh
	pilings  *mbthsSubmesh
	deck     *mbthsSubmesh
	metal    *mbthsSubmesh
	accent   *mbthsSubmesh
	rope     *mbthsSubmesh
	glass    *mbthsSubmesh
	emissive *mbthsSubmesh
}

func mbthsVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbthsAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbthsSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbthsScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mbthsCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbthsLen3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mbthsNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mbthsLen3(v)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbthsOrthonormalBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	n := mbthsNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(n.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mbthsNormalize3(mbthsCross3(ref, n))
	v := mbthsNormalize3(mbthsCross3(n, u))
	return u, v, n
}

func (m *mbthsSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mbthsNormalize3(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbthsSubmesh) addQuad(a, b, c, d math3d.Vec3, u0, v0, u1, v1 float64) {
	n := mbthsNormalize3(mbthsCross3(mbthsSub3(b, a), mbthsSub3(c, a)))
	i0 := m.addVertex(a, n, u0, v0)
	i1 := m.addVertex(b, n, u1, v0)
	i2 := m.addVertex(c, n, u1, v1)
	i3 := m.addVertex(d, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mbthsSubmesh) addTri(a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	n := mbthsNormalize3(mbthsCross3(mbthsSub3(b, a), mbthsSub3(c, a)))
	i0 := m.addVertex(a, n, float64(uvA.X), float64(uvA.Y))
	i1 := m.addVertex(b, n, float64(uvB.X), float64(uvB.Y))
	i2 := m.addVertex(c, n, float64(uvC.X), float64(uvC.Y))
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mbthsSubmesh) addOrientedBox(center, right, up, forward math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	r := mbthsScale3(mbthsNormalize3(right), sx*0.5)
	u := mbthsScale3(mbthsNormalize3(up), sy*0.5)
	f := mbthsScale3(mbthsNormalize3(forward), sz*0.5)

	p := func(sr, su, sf float64) math3d.Vec3 {
		return mbthsAdd3(center, mbthsAdd3(mbthsAdd3(mbthsScale3(r, sr), mbthsScale3(u, su)), mbthsScale3(f, sf)))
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

func (m *mbthsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mbthsVec3(cx, cy, cz),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx, sy, sz,
	)
}

func (m *mbthsSubmesh) addBeam(p0, p1 math3d.Vec3, width, height float64) {
	diff := mbthsSub3(p1, p0)
	length := mbthsLen3(diff)
	if length < 1e-6 {
		return
	}
	fwd := mbthsNormalize3(diff)
	refUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		refUp = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	right := mbthsNormalize3(mbthsCross3(refUp, fwd))
	up := mbthsNormalize3(mbthsCross3(fwd, right))
	mid := mbthsScale3(mbthsAdd3(p0, p1), 0.5)
	m.addOrientedBox(mid, right, up, fwd, width, height, length)
}

func (m *mbthsSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mbthsSub3(p1, p0)
	length := mbthsLen3(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, n := mbthsOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbthsAdd3(mbthsScale3(u, ca), mbthsScale3(v, sa))
		norm := mbthsNormalize3(mbthsAdd3(radial, mbthsScale3(n, slope)))
		pos0 := mbthsAdd3(p0, mbthsScale3(radial, r0))
		pos1 := mbthsAdd3(p1, mbthsScale3(radial, r1))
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
		n0 := mbthsScale3(n, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbthsAdd3(mbthsScale3(u, ca), mbthsScale3(v, sa))
			capVerts[i] = m.addVertex(mbthsAdd3(p0, mbthsScale3(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radial := mbthsAdd3(mbthsScale3(u, ca), mbthsScale3(v, sa))
			capVerts[i] = m.addVertex(mbthsAdd3(p1, mbthsScale3(radial, r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capVerts[i], capVerts[next])
		}
	}
}

func (m *mbthsSubmesh) addTorusArc(center, axis math3d.Vec3, majorR, minorR float64, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 3 {
		minorSegs = 3
	}
	u, v, n := mbthsOrthonormalBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		ft := float64(i) / float64(majorSegs)
		theta := startAng + (endAng-startAng)*ft
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mbthsAdd3(mbthsScale3(u, ct), mbthsScale3(v, st))
		ringCenter := mbthsAdd3(center, mbthsScale3(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			fp := float64(j) / float64(minorSegs)
			phi := fp * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			outDir := mbthsNormalize3(mbthsAdd3(mbthsScale3(radial, cp), mbthsScale3(n, sp)))
			pos := mbthsAdd3(ringCenter, mbthsScale3(outDir, minorR))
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

func (m *mbthsSubmesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	m.addTorusArc(center, axis, majorR, minorR, 0, 2.0*math.Pi, majorSegs, minorSegs)
}

func (m *mbthsSubmesh) addSphere(center math3d.Vec3, radius float64, stacks, slices int) {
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
			norm := mbthsNormalize3(mbthsVec3(nx, ny, nz))
			pos := mbthsAdd3(center, mbthsScale3(norm, radius))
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

func (m *mbthsSubmesh) addGablePrism(x0, x1, yBase, yPeak, z0, z1 float64) {
	xm := (x0 + x1) * 0.5
	w := x1 - x0
	h := yPeak - yBase
	d := z1 - z0
	if w <= 1e-6 || h <= 1e-6 || d <= 1e-6 {
		return
	}
	// Front triangle (+Z)
	m.addTri(
		mbthsVec3(x0, yBase, z1),
		mbthsVec3(x1, yBase, z1),
		mbthsVec3(xm, yPeak, z1),
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(w), Y: 0},
		math3d.Vec2{X: float32(w * 0.5), Y: float32(h)},
	)
	// Back triangle (-Z)
	m.addTri(
		mbthsVec3(x1, yBase, z0),
		mbthsVec3(x0, yBase, z0),
		mbthsVec3(xm, yPeak, z0),
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(w), Y: 0},
		math3d.Vec2{X: float32(w * 0.5), Y: float32(h)},
	)
	// Left slope
	m.addQuad(
		mbthsVec3(x0, yBase, z0),
		mbthsVec3(x0, yBase, z1),
		mbthsVec3(xm, yPeak, z1),
		mbthsVec3(xm, yPeak, z0),
		0, 0, d, math.Hypot(w*0.5, h),
	)
	// Right slope
	m.addQuad(
		mbthsVec3(x1, yBase, z1),
		mbthsVec3(x1, yBase, z0),
		mbthsVec3(xm, yPeak, z0),
		mbthsVec3(xm, yPeak, z1),
		0, 0, d, math.Hypot(w*0.5, h),
	)
	// Bottom face
	m.addQuad(
		mbthsVec3(x0, yBase, z0),
		mbthsVec3(x1, yBase, z0),
		mbthsVec3(x1, yBase, z1),
		mbthsVec3(x0, yBase, z1),
		0, 0, w, d,
	)
}

// ---------------------------------------------------------------------------
// Shared Architectural & Prop Builders
// ---------------------------------------------------------------------------

type mbthsLayout struct {
	w, d         float64 // main shed width & depth
	deckY        float64 // top surface of pier/walkway deck
	eaveY        float64 // top of side walls
	peakY        float64 // roof ridge apex
	pierFrontZ   float64 // front edge of protruding pier (+Z)
	shedBackZ    float64 // -d/2
	shedFrontZ   float64 // +d/2
	slipHalfW    float64 // half-width of central boat slip water channel
	slipBackZ    float64 // back end of interior boat slip well
	sideWalkW    float64 // width of interior side walkways
	extraRightX  float64 // extra side work platform width on +X (harbor)
	roofOverhang float64 // horizontal roof overhang past walls
	wallThick    float64
}

func mbthsComputeLayout(opts mbthsOptions) mbthsLayout {
	w := opts.Width
	d := opts.Depth
	deckY := opts.PilingHeight
	var eaveFrac float64
	var pierExt float64
	var extraRight float64
	var overhang float64
	switch opts.Style {
	case mbthsStyleNordic:
		eaveFrac = 0.54
		pierExt = math.Max(2.0, d*0.26)
		overhang = 0.45
	case mbthsStyleHarbor:
		eaveFrac = 0.68
		pierExt = math.Max(2.4, d*0.30)
		extraRight = math.Max(1.8, w*0.34)
		overhang = 0.40
	default: // lakeside
		eaveFrac = 0.60
		pierExt = math.Max(2.4, d*0.30)
		overhang = 0.55
	}
	eaveY := deckY + opts.Height*eaveFrac
	peakY := deckY + opts.Height
	slipHalfW := math.Min(w*0.30, math.Max(1.05, w*0.28))
	sideWalkW := w*0.5 - slipHalfW
	if sideWalkW < 0.70 {
		sideWalkW = 0.70
		slipHalfW = math.Max(0.75, w*0.5-sideWalkW)
	}
	return mbthsLayout{
		w:            w,
		d:            d,
		deckY:        deckY,
		eaveY:        eaveY,
		peakY:        peakY,
		pierFrontZ:   d*0.5 + pierExt,
		shedBackZ:    -d * 0.5,
		shedFrontZ:   d * 0.5,
		slipHalfW:    slipHalfW,
		slipBackZ:    -d*0.5 + math.Max(1.1, d*0.16),
		sideWalkW:    sideWalkW,
		extraRightX:  extraRight,
		roofOverhang: overhang,
		wallThick:    0.18,
	}
}

func mbthsBuildFoundationAndPier(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	deckThick := 0.08
	deckBotY := lay.deckY - deckThick
	beamH := 0.18
	beamW := 0.16
	pilingR := 0.14
	if opts.Style == mbthsStyleHarbor {
		pilingR = 0.17
		beamH = 0.22
		beamW = 0.20
	}

	// Determine X and Z grid lines for pilings.
	xLeft := -halfW + 0.18
	xSlipL := -lay.slipHalfW - 0.12
	xSlipR := lay.slipHalfW + 0.12
	xRight := halfW - 0.18

	zStart := lay.shedBackZ + 0.20
	zEnd := lay.pierFrontZ - 0.22
	nZ := int(math.Round((zEnd - zStart) / 2.4))
	if nZ < 3 {
		nZ = 3
	}
	zLines := make([]float64, nZ+1)
	for i := 0; i <= nZ; i++ {
		zLines[i] = zStart + (zEnd-zStart)*float64(i)/float64(nZ)
	}

	xCols := []float64{xLeft, xSlipL, xSlipR, xRight}
	if lay.extraRightX > 0 {
		xCols = append(xCols, halfW+lay.extraRightX-0.20)
	}

	// Place cylindrical tarred pilings from Y=0 up to deck underside (with taller bollards at pier front).
	for ci, x := range xCols {
		for zi, z := range zLines {
			// Skip extraRightX pilings behind the shed or past pier front if needed.
			isFrontBollard := zi == len(zLines)-1 && (ci == 0 || ci == 1 || ci == 2 || ci == 3 || (lay.extraRightX > 0 && ci == 4))
			topY := deckBotY
			if isFrontBollard {
				topY = lay.deckY + 0.68 + rng.rangeF(-0.04, 0.06)
			}
			rTop := pilingR * rng.rangeF(0.92, 1.02)
			rBot := pilingR * rng.rangeF(1.04, 1.14)
			g.pilings.addCylinder(mbthsVec3(x, 0, z), mbthsVec3(x, topY, z), rBot, rTop, 12, true, true)
			if isFrontBollard {
				// Iron collar ring near top of bollard piling
				g.metal.addCylinder(mbthsVec3(x, topY-0.14, z), mbthsVec3(x, topY-0.06, z), rTop+0.015, rTop+0.015, 12, false, false)
			}
		}
	}

	// Longitudinal stringer beams under each piling column.
	beamY := deckBotY - beamH*0.5
	totalZLen := lay.pierFrontZ - lay.shedBackZ
	midZ := (lay.shedBackZ + lay.pierFrontZ) * 0.5
	for _, x := range xCols {
		g.pilings.addBox(x, beamY, midZ, beamW, beamH, totalZLen)
	}

	// Transverse cross-beams connecting left walkway, right walkway, rear deck, and harbor side platform.
	for _, z := range zLines {
		// Left walkway crossbeam
		g.pilings.addBox((xLeft+xSlipL)*0.5, beamY-0.06, z, (xSlipL-xLeft)+0.4, beamH*0.85, beamW*0.9)
		// Right walkway crossbeam
		g.pilings.addBox((xSlipR+xRight)*0.5, beamY-0.06, z, (xRight-xSlipR)+0.4, beamH*0.85, beamW*0.9)
		// Full rear crossbeam behind slip well
		if z <= lay.slipBackZ {
			g.pilings.addBox(0, beamY-0.06, z, lay.w, beamH*0.85, beamW*0.9)
		}
		if lay.extraRightX > 0 {
			g.pilings.addBox(halfW+lay.extraRightX*0.5, beamY-0.06, z, lay.extraRightX+0.2, beamH*0.85, beamW*0.9)
		}
	}

	// Diagonal cross-bracing between pilings (especially robust on harbor style).
	braceY0 := math.Min(0.28, lay.deckY*0.25)
	braceY1 := deckBotY - beamH*0.6
	braceW := 0.09
	if opts.Style == mbthsStyleHarbor {
		braceW = 0.13
	}
	if braceY1 > braceY0+0.25 {
		for i := 0; i < len(zLines)-1; i++ {
			z0, z1 := zLines[i], zLines[i+1]
			// Outer left & outer right sway braces
			g.pilings.addBeam(mbthsVec3(xLeft, braceY0, z0), mbthsVec3(xLeft, braceY1, z1), braceW, braceW)
			g.pilings.addBeam(mbthsVec3(xRight, braceY0, z0), mbthsVec3(xRight, braceY1, z1), braceW, braceW)
			if opts.Style == mbthsStyleHarbor || i%2 == 0 {
				g.pilings.addBeam(mbthsVec3(xLeft, braceY1, z0), mbthsVec3(xLeft, braceY0, z1), braceW, braceW)
				g.pilings.addBeam(mbthsVec3(xRight, braceY1, z0), mbthsVec3(xRight, braceY0, z1), braceW, braceW)
			}
			if lay.extraRightX > 0 {
				xExt := halfW + lay.extraRightX - 0.20
				g.pilings.addBeam(mbthsVec3(xExt, braceY0, z0), mbthsVec3(xExt, braceY1, z1), braceW, braceW)
				g.pilings.addBeam(mbthsVec3(xExt, braceY1, z0), mbthsVec3(xExt, braceY0, z1), braceW, braceW)
				// Transverse X-brace under side platform
				g.pilings.addBeam(mbthsVec3(xRight, braceY0, z0), mbthsVec3(xExt, braceY1, z0), braceW, braceW)
				g.pilings.addBeam(mbthsVec3(xRight, braceY1, z0), mbthsVec3(xExt, braceY0, z0), braceW, braceW)
			}
		}
	}

	// Individual weathered dock planks forming the U-shaped interior slipway walkway + front pier arms.
	plankPitch := 0.22
	plankW := 0.195
	plankY := lay.deckY - deckThick*0.5
	for z := lay.shedBackZ + plankPitch*0.5; z <= lay.pierFrontZ-plankPitch*0.4; z += plankPitch {
		yJit := rng.rangeF(-0.004, 0.004)
		if z < lay.slipBackZ {
			// Full-width rear deck plank behind the boat slip
			spanX := lay.w + lay.extraRightX
			cx := lay.extraRightX * 0.5
			g.deck.addBox(cx, plankY+yJit, z, spanX, deckThick, plankW)
		} else {
			// Left walkway & left pier arm
			leftW := halfW - lay.slipHalfW
			g.deck.addBox(-halfW+leftW*0.5, plankY+yJit, z, leftW, deckThick, plankW)
			// Right walkway + right pier arm (+ harbor extra work platform)
			rightW := (halfW - lay.slipHalfW) + lay.extraRightX
			g.deck.addBox(lay.slipHalfW+rightW*0.5, plankY+yJit, z, rightW, deckThick, plankW)
		}
	}

	// Edge curb rub-rails along the boat slip opening.
	slipLen := lay.pierFrontZ - lay.slipBackZ
	slipMidZ := (lay.slipBackZ + lay.pierFrontZ) * 0.5
	g.trim.addBox(-lay.slipHalfW+0.04, lay.deckY+0.04, slipMidZ, 0.09, 0.08, slipLen)
	g.trim.addBox(lay.slipHalfW-0.04, lay.deckY+0.04, slipMidZ, 0.09, 0.08, slipLen)
}

func mbthsAddWindow(cx, cy, cz, w, h, wallT float64, onXWall bool, sign float64, lit bool, g *mbthsMeshGroups) {
	frameT := 0.06
	frameD := wallT + 0.06
	paneTarget := g.glass
	if lit {
		paneTarget = g.emissive
	}
	if onXWall {
		// Window on left (-1) or right (+1) side wall facing +/-X.
		outX := cx + sign*(wallT*0.5+0.015)
		paneTarget.addBox(outX, cy, cz, 0.025, h-frameT*1.4, w-frameT*1.4)
		// Outer frame: top, bottom, left, right
		g.trim.addBox(cx+sign*0.02, cy+h*0.5-frameT*0.5, cz, frameD, frameT, w+0.06)
		g.trim.addBox(cx+sign*0.02, cy-h*0.5+frameT*0.5, cz, frameD+0.04, frameT*1.3, w+0.12) // sill
		g.trim.addBox(cx+sign*0.02, cy, cz-w*0.5+frameT*0.5, frameD, h, frameT)
		g.trim.addBox(cx+sign*0.02, cy, cz+w*0.5-frameT*0.5, frameD, h, frameT)
		// Cross mullions
		g.trim.addBox(outX+sign*0.012, cy, cz, 0.03, 0.035, w-frameT)
		g.trim.addBox(outX+sign*0.012, cy, cz, 0.03, h-frameT, 0.035)
	} else {
		// Window on front (+1) or back (-1) wall facing +/-Z.
		outZ := cz + sign*(wallT*0.5+0.015)
		paneTarget.addBox(cx, cy, outZ, w-frameT*1.4, h-frameT*1.4, 0.025)
		g.trim.addBox(cx, cy+h*0.5-frameT*0.5, cz+sign*0.02, w+0.06, frameT, frameD)
		g.trim.addBox(cx, cy-h*0.5+frameT*0.5, cz+sign*0.02, w+0.12, frameT*1.3, frameD+0.04)
		g.trim.addBox(cx-w*0.5+frameT*0.5, cy, cz+sign*0.02, frameT, h, frameD)
		g.trim.addBox(cx+w*0.5-frameT*0.5, cy, cz+sign*0.02, frameT, h, frameD)
		g.trim.addBox(cx, cy, outZ+sign*0.012, w-frameT, 0.035, 0.03)
		g.trim.addBox(cx, cy, outZ+sign*0.012, 0.035, h-frameT, 0.03)
	}
}

func mbthsAddMooringCleat(x, y, z float64, rotY float64, g *mbthsMeshGroups) {
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	right := mbthsVec3(ca, 0, -sa)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	fwd := mbthsVec3(sa, 0, ca)
	// Base plate
	g.metal.addOrientedBox(mbthsVec3(x, y+0.015, z), right, up, fwd, 0.24, 0.03, 0.11)
	// Two stems
	g.metal.addOrientedBox(mbthsAdd3(mbthsVec3(x, y+0.065, z), mbthsScale3(right, -0.055)), right, up, fwd, 0.045, 0.08, 0.05)
	g.metal.addOrientedBox(mbthsAdd3(mbthsVec3(x, y+0.065, z), mbthsScale3(right, 0.055)), right, up, fwd, 0.045, 0.08, 0.05)
	// Horned top bar
	g.metal.addOrientedBox(mbthsVec3(x, y+0.115, z), right, up, fwd, 0.36, 0.04, 0.065)
}

func mbthsAddLifebuoy(cx, cy, cz float64, normalAxis math3d.Vec3, g *mbthsMeshGroups) {
	majorR := 0.30
	minorR := 0.075
	// 8 alternating white & red segments around the torus.
	for i := 0; i < 8; i++ {
		a0 := float64(i) * (math.Pi / 4.0)
		a1 := float64(i+1) * (math.Pi / 4.0)
		target := g.accent
		if i%2 == 1 {
			target = g.trim
		}
		target.addTorusArc(mbthsVec3(cx, cy, cz), normalAxis, majorR, minorR, a0, a1, 5, 10)
	}
	// Four dark grab-line straps around the ring
	u, v, n := mbthsOrthonormalBasis(normalAxis)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dir := mbthsAdd3(mbthsScale3(u, math.Cos(ang)), mbthsScale3(v, math.Sin(ang)))
		strapC := mbthsAdd3(mbthsVec3(cx, cy, cz), mbthsScale3(dir, majorR))
		g.rope.addOrientedBox(strapC, dir, n, mbthsCross3(dir, n), minorR*2.15, minorR*2.15, 0.04)
	}
}

func mbthsAddCoiledRope(cx, yDeck, cz float64, baseR float64, layers int, g *mbthsMeshGroups) {
	tubeR := 0.028
	for l := 0; l < layers; l++ {
		y := yDeck + tubeR + float64(l)*tubeR*1.75
		for ring := 0; ring < 3; ring++ {
			r := baseR - float64(ring)*tubeR*1.85 - float64(l)*0.02
			if r < 0.06 {
				continue
			}
			g.rope.addTorus(mbthsVec3(cx, y, cz), math3d.Vec3{X: 0, Y: 1, Z: 0}, r, tubeR, 18, 8)
		}
	}
}

func mbthsAddOar(baseX, baseY, baseZ, leanAngle, yawAngle, length float64, g *mbthsMeshGroups) {
	cy, sy := math.Cos(yawAngle), math.Sin(yawAngle)
	cl, sl := math.Cos(leanAngle), math.Sin(leanAngle)
	// Shaft direction leaning slightly back (-Z) and up (+Y)
	axis := mbthsNormalize3(mbthsVec3(sy*sl, cl, -cy*sl))
	p0 := mbthsVec3(baseX, baseY, baseZ)
	pBladeEnd := mbthsAdd3(p0, mbthsScale3(axis, length*0.30))
	pTop := mbthsAdd3(p0, mbthsScale3(axis, length))

	// Shaft cylinder
	g.trim.addCylinder(pBladeEnd, pTop, 0.026, 0.022, 8, true, true)
	// Leather oarlock collar
	pCol0 := mbthsAdd3(p0, mbthsScale3(axis, length*0.66))
	pCol1 := mbthsAdd3(p0, mbthsScale3(axis, length*0.74))
	g.pilings.addCylinder(pCol0, pCol1, 0.034, 0.034, 8, true, true)
	// Tapered flat blade at lower end
	bladeMid := mbthsAdd3(p0, mbthsScale3(axis, length*0.16))
	right := mbthsNormalize3(mbthsCross3(math3d.Vec3{X: 0, Y: 1, Z: 0}, axis))
	if mbthsLen3(right) < 1e-4 {
		right = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	fwd := mbthsNormalize3(mbthsCross3(right, axis))
	g.trim.addOrientedBox(bladeMid, right, axis, fwd, 0.14, length*0.32, 0.022)
}

func mbthsAddHangingLantern(cx, mountY, cz float64, lit bool, g *mbthsMeshGroups) {
	// Wall bracket arm protruding along +Z
	g.metal.addBox(cx, mountY, cz-0.18, 0.05, 0.05, 0.42)
	g.metal.addBeam(mbthsVec3(cx, mountY-0.22, cz-0.38), mbthsVec3(cx, mountY-0.02, cz-0.04), 0.035, 0.035)
	// Hanging chain / rod
	g.metal.addCylinder(mbthsVec3(cx, mountY-0.24, cz), mbthsVec3(cx, mountY, cz), 0.015, 0.015, 6, true, true)
	// Lantern hood & base
	lanY := mountY - 0.42
	g.metal.addCylinder(mbthsVec3(cx, lanY+0.12, cz), mbthsVec3(cx, lanY+0.20, cz), 0.16, 0.04, 10, true, true)
	g.metal.addCylinder(mbthsVec3(cx, lanY-0.16, cz), mbthsVec3(cx, lanY-0.11, cz), 0.10, 0.13, 10, true, true)
	// Four cage bars
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := cx + math.Cos(ang)*0.115
		bz := cz + math.Sin(ang)*0.115
		g.metal.addCylinder(mbthsVec3(bx, lanY-0.12, bz), mbthsVec3(bx, lanY+0.12, bz), 0.01, 0.01, 6, false, false)
	}
	// Glowing glass core or dark glass
	target := g.glass
	if lit {
		target = g.emissive
	}
	target.addCylinder(mbthsVec3(cx, lanY-0.11, cz), mbthsVec3(cx, lanY+0.11, cz), 0.085, 0.095, 10, true, true)
}

func mbthsBuildGableRoof(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	ovX := lay.roofOverhang
	ovZ := lay.roofOverhang + 0.15
	z0 := lay.shedBackZ - ovZ
	z1 := lay.shedFrontZ + ovZ
	roofLen := z1 - z0
	midZ := (z0 + z1) * 0.5

	runX := halfW + ovX
	riseY := lay.peakY - lay.eaveY
	// Extend slope down slightly along overhang
	slopeAngle := math.Atan2(riseY, halfW)
	eaveDrop := ovX * math.Tan(slopeAngle)
	slopeLen := math.Hypot(runX, riseY+eaveDrop)
	roofThick := 0.12

	// Left & right roof slabs
	for _, side := range []float64{-1, 1} {
		// Center of slope panel
		cx := side * runX * 0.5
		cy := lay.peakY - (riseY+eaveDrop)*0.5 + roofThick*0.5
		// Slope direction from ridge outward & downward
		downSlope := mbthsNormalize3(mbthsVec3(side*runX, -(riseY + eaveDrop), 0))
		normalUp := mbthsNormalize3(mbthsVec3(side*(riseY+eaveDrop), runX, 0))
		fwd := math3d.Vec3{X: 0, Y: 0, Z: 1}
		if side < 0 {
			downSlope = mbthsScale3(downSlope, -1)
		}
		g.roof.addOrientedBox(mbthsVec3(cx, cy, midZ), downSlope, normalUp, fwd, slopeLen, roofThick, roofLen)

		// Layered shingle courses or standing-seam metal ribs
		if opts.Style == mbthsStyleHarbor {
			// Standing-seam metal ribs running down slope
			nRibs := int(math.Max(6, math.Round(roofLen/0.65)))
			for i := 0; i <= nRibs; i++ {
				rz := z0 + 0.12 + (roofLen-0.24)*float64(i)/float64(nRibs)
				ribCenter := mbthsAdd3(mbthsVec3(cx, cy, rz), mbthsScale3(normalUp, roofThick*0.5+0.025))
				g.metal.addOrientedBox(ribCenter, downSlope, normalUp, fwd, slopeLen-0.06, 0.045, 0.04)
			}
		} else {
			// Horizontal shingle courses along slope
			courses := int(math.Max(5, math.Round(slopeLen/0.42)))
			for c := 0; c < courses; c++ {
				frac := (float64(c) + 0.5) / float64(courses)
				px := side * runX * frac
				py := lay.peakY - (riseY+eaveDrop)*frac + roofThick*0.5
				cPos := mbthsAdd3(mbthsVec3(px, py, midZ), mbthsScale3(normalUp, roofThick*0.5+0.012+rng.rangeF(-0.004, 0.004)))
				g.roof.addOrientedBox(cPos, downSlope, normalUp, fwd, slopeLen/float64(courses)*0.88, 0.028, roofLen+0.02)
			}
		}

		// Exposed rafter tails under eaves
		nRafters := int(math.Max(5, math.Round(lay.d/1.1)))
		for i := 0; i <= nRafters; i++ {
			rz := lay.shedBackZ + 0.25 + (lay.d-0.50)*float64(i)/float64(nRafters)
			pIn := mbthsVec3(side*(halfW-0.12), lay.eaveY-0.04, rz)
			pOut := mbthsVec3(side*(halfW+ovX-0.06), lay.eaveY-eaveDrop-0.04, rz)
			g.trim.addBeam(pIn, pOut, 0.07, 0.11)
		}

		// Front & rear bargeboards (fascia trim)
		for _, fz := range []float64{z0 + 0.04, z1 - 0.04} {
			pTop := mbthsVec3(0, lay.peakY+0.08, fz)
			pBot := mbthsVec3(side*(halfW+ovX), lay.eaveY-eaveDrop+0.06, fz)
			g.trim.addBeam(pTop, pBot, 0.07, 0.18)
		}
	}

	// Ridge cap beam along roof apex
	g.trim.addBox(0, lay.peakY+roofThick*0.85, midZ, 0.22, 0.16, roofLen+0.08)

	// Gable attic louver vent on front & rear gables (for lakeside & nordic)
	if opts.Style != mbthsStyleHarbor {
		ventY := lay.eaveY + riseY*0.48
		for _, fz := range []float64{lay.shedFrontZ + 0.03, lay.shedBackZ - 0.03} {
			g.trim.addBox(0, ventY, fz, 0.56, 0.42, 0.07)
			for s := -2; s <= 2; s++ {
				g.pilings.addBox(0, ventY+float64(s)*0.065, fz+math.Copysign(0.03, fz), 0.44, 0.025, 0.04)
			}
		}
	}
}

func mbthsBuildCoreWalls(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	wallH := lay.eaveY - lay.deckY
	wallMidY := lay.deckY + wallH*0.5
	wt := lay.wallThick

	// Rear solid wall (-Z)
	g.wall.addBox(0, wallMidY, lay.shedBackZ+wt*0.5, lay.w, wallH, wt)
	// Left and right side walls
	g.wall.addBox(-halfW+wt*0.5, wallMidY, 0, wt, wallH, lay.d)
	g.wall.addBox(halfW-wt*0.5, wallMidY, 0, wt, wallH, lay.d)

	// Front wall flanking the wide central boat-slip opening (+Z)
	openHalfW := lay.slipHalfW + 0.08
	openH := math.Min(wallH-0.35, math.Max(2.0, wallH*0.84))
	flankW := halfW - openHalfW
	if flankW > 0.15 {
		g.wall.addBox(-halfW+flankW*0.5, wallMidY, lay.shedFrontZ-wt*0.5, flankW, wallH, wt)
		g.wall.addBox(halfW-flankW*0.5, wallMidY, lay.shedFrontZ-wt*0.5, flankW, wallH, wt)
	}
	// Front header above boat-slip opening
	headerH := wallH - openH
	if headerH > 0.08 {
		g.wall.addBox(0, lay.deckY+openH+headerH*0.5, lay.shedFrontZ-wt*0.5, openHalfW*2.0, headerH, wt)
	}

	// Front & rear triangular gable pediments
	g.wall.addGablePrism(-halfW, halfW, lay.eaveY, lay.peakY, lay.shedFrontZ-wt, lay.shedFrontZ)
	g.wall.addGablePrism(-halfW, halfW, lay.eaveY, lay.peakY, lay.shedBackZ, lay.shedBackZ+wt)

	// Corner trim posts
	postW := 0.22
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			g.trim.addBox(sx*(halfW-0.02), wallMidY, sz*(lay.d*0.5-0.02), postW, wallH+0.04, postW)
		}
	}

	// Slipway jamb posts & header lintel
	g.trim.addBox(-openHalfW, lay.deckY+openH*0.5, lay.shedFrontZ, 0.14, openH, wt+0.06)
	g.trim.addBox(openHalfW, lay.deckY+openH*0.5, lay.shedFrontZ, 0.14, openH, wt+0.06)
	g.trim.addBox(0, lay.deckY+openH+0.06, lay.shedFrontZ, openHalfW*2.0+0.24, 0.14, wt+0.08)

	// Style-specific cladding relief (clapboard courses, vertical battens, or corrugated panels)
	switch opts.Style {
	case mbthsStyleLakeside:
		// Horizontal cedar clapboard plank relief along side walls
		courses := int(math.Max(6, math.Round(wallH/0.24)))
		stepY := wallH / float64(courses)
		for i := 0; i < courses; i++ {
			py := lay.deckY + (float64(i)+0.5)*stepY
			jit := rng.rangeF(-0.005, 0.005)
			g.wall.addBox(-halfW-0.015+jit, py, 0, 0.03, stepY*0.78, lay.d-0.18)
			g.wall.addBox(halfW+0.015+jit, py, 0, 0.03, stepY*0.78, lay.d-0.18)
			g.wall.addBox(0, py, lay.shedBackZ-0.015+jit, lay.w-0.18, stepY*0.78, 0.03)
		}
	case mbthsStyleNordic:
		// Vertical board-and-batten ribs along sides & rear
		nSide := int(math.Max(8, math.Round(lay.d/0.45)))
		for i := 1; i < nSide; i++ {
			z := lay.shedBackZ + lay.d*float64(i)/float64(nSide)
			g.wall.addBox(-halfW-0.02, wallMidY, z, 0.04, wallH-0.06, 0.05)
			g.wall.addBox(halfW+0.02, wallMidY, z, 0.04, wallH-0.06, 0.05)
		}
		nRear := int(math.Max(6, math.Round(lay.w/0.45)))
		for i := 1; i < nRear; i++ {
			x := -halfW + lay.w*float64(i)/float64(nRear)
			g.wall.addBox(x, wallMidY, lay.shedBackZ-0.02, 0.05, wallH-0.06, 0.04)
		}
	case mbthsStyleHarbor:
		// Upper corrugated iron sheet ribs over timber wainscot
		wainscotY := lay.deckY + wallH*0.36
		corrugH := wallH * 0.62
		corrugY := wainscotY + corrugH*0.5
		nRibs := int(math.Max(10, math.Round(lay.d/0.32)))
		for i := 1; i < nRibs; i++ {
			z := lay.shedBackZ + lay.d*float64(i)/float64(nRibs)
			g.metal.addBox(-halfW-0.025, corrugY, z, 0.04, corrugH, 0.08)
			g.metal.addBox(halfW+0.025, corrugY, z, 0.04, corrugH, 0.08)
		}
		// Horizontal wainscot belt rail
		g.trim.addBox(-halfW-0.02, wainscotY, 0, 0.06, 0.10, lay.d)
		g.trim.addBox(halfW+0.02, wainscotY, 0, 0.06, 0.10, lay.d)
	}

	// Side windows (2 per side wall) + rear window
	winY := lay.deckY + wallH*0.54
	winW := math.Min(1.05, lay.d*0.14)
	winH := math.Min(1.05, wallH*0.38)
	for _, zOff := range []float64{-lay.d * 0.24, lay.d * 0.22} {
		mbthsAddWindow(-halfW+wt*0.5, winY, zOff, winW, winH, wt, true, -1, opts.Lit, g)
		mbthsAddWindow(halfW-wt*0.5, winY, zOff, winW, winH, wt, true, 1, opts.Lit, g)
	}
	mbthsAddWindow(0, winY, lay.shedBackZ+wt*0.5, winW*1.15, winH, wt, false, -1, opts.Lit, g)
}

// ---------------------------------------------------------------------------
// Style-Specific Builders
// ---------------------------------------------------------------------------

func mbthsBuildLakeside(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	wallH := lay.eaveY - lay.deckY
	openHalfW := lay.slipHalfW + 0.08
	openH := math.Min(wallH-0.35, math.Max(2.0, wallH*0.84))

	// Curved timber archway ribs framing the front boat-slip opening
	archSegs := 10
	archR := openHalfW * 0.42
	for _, side := range []float64{-1, 1} {
		cx := side * (openHalfW - archR)
		cy := lay.deckY + openH - archR
		for i := 0; i < archSegs; i++ {
			a0 := float64(i) / float64(archSegs) * (math.Pi * 0.5)
			a1 := float64(i+1) / float64(archSegs) * (math.Pi * 0.5)
			p0 := mbthsVec3(cx+side*math.Cos(a0)*archR, cy+math.Sin(a0)*archR, lay.shedFrontZ+0.02)
			p1 := mbthsVec3(cx+side*math.Cos(a1)*archR, cy+math.Sin(a1)*archR, lay.shedFrontZ+0.02)
			g.trim.addBeam(p0, p1, 0.13, 0.14)
		}
	}

	// Warm hanging dock lantern over front boat-slip archway
	mbthsAddHangingLantern(0, lay.deckY+openH+0.42, lay.shedFrontZ+0.36, opts.Lit, g)

	// Lifebuoy ring mounted on front left wall flank
	flankLeftX := -(openHalfW + halfW) * 0.5
	if halfW-openHalfW > 0.72 {
		mbthsAddLifebuoy(flankLeftX, lay.deckY+wallH*0.52, lay.shedFrontZ+0.08, math3d.Vec3{X: 0, Y: 0, Z: 1}, g)
	}

	// Pair of wooden oars leaning against the right front wall flank
	flankRightX := (openHalfW + halfW) * 0.5
	if halfW-openHalfW > 0.65 {
		mbthsAddOar(flankRightX-0.14, lay.deckY, lay.shedFrontZ+0.38, 0.16+rng.rangeF(-0.02, 0.02), -0.08, 2.25, g)
		mbthsAddOar(flankRightX+0.12, lay.deckY, lay.shedFrontZ+0.42, 0.19+rng.rangeF(-0.02, 0.02), 0.10, 2.15, g)
	}

	// Mooring cleats bolted along front pier arms
	pierMidZ := (lay.shedFrontZ + lay.pierFrontZ) * 0.5
	mbthsAddMooringCleat(-lay.slipHalfW-0.18, lay.deckY, pierMidZ, math.Pi*0.5, g)
	mbthsAddMooringCleat(lay.slipHalfW+0.18, lay.deckY, pierMidZ, math.Pi*0.5, g)
	mbthsAddMooringCleat(-halfW+0.25, lay.deckY, lay.pierFrontZ-0.55, math.Pi*0.5, g)
	mbthsAddMooringCleat(halfW-0.25, lay.deckY, lay.pierFrontZ-0.55, math.Pi*0.5, g)

	// Coiled mooring rope on left front pier arm
	mbthsAddCoiledRope(-halfW+0.55, lay.deckY, lay.pierFrontZ-0.95+rng.rangeF(-0.1, 0.1), 0.24, 3, g)
}

func mbthsBuildNordic(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	wallH := lay.eaveY - lay.deckY
	openHalfW := lay.slipHalfW + 0.08
	openH := math.Min(wallH-0.35, math.Max(2.0, wallH*0.84))

	// Decorative crossed Nordic gable windboards (vindskier) protruding above the peak
	for _, fz := range []float64{lay.shedFrontZ + lay.roofOverhang + 0.14, lay.shedBackZ - lay.roofOverhang - 0.14} {
		g.trim.addBeam(mbthsVec3(-0.32, lay.peakY-0.18, fz), mbthsVec3(0.28, lay.peakY+0.46, fz), 0.06, 0.12)
		g.trim.addBeam(mbthsVec3(0.32, lay.peakY-0.18, fz), mbthsVec3(-0.28, lay.peakY+0.46, fz), 0.06, 0.12)
	}

	// Wide hinged double slipway doors swung outward open (~110 deg) with Z-bracing & forged iron strap hinges
	doorW := openHalfW * 0.96
	doorH := openH - 0.06
	doorT := 0.07
	for _, side := range []float64{-1, 1} {
		hingeX := side * openHalfW
		hingeZ := lay.shedFrontZ + 0.05
		swingAng := side * (1.85 + rng.rangeF(-0.08, 0.08)) // swung open outward
		// Direction along door leaf width from hinge
		leafDir := mbthsVec3(-side*math.Cos(swingAng), 0, math.Sin(math.Abs(swingAng)))
		leafNorm := mbthsNormalize3(mbthsCross3(math3d.Vec3{X: 0, Y: 1, Z: 0}, leafDir))
		if side < 0 {
			leafNorm = mbthsScale3(leafNorm, -1)
		}
		leafCenter := mbthsAdd3(mbthsVec3(hingeX, lay.deckY+doorH*0.5+0.02, hingeZ), mbthsScale3(leafDir, doorW*0.5))
		// Main red-ochre plank leaf
		g.wall.addOrientedBox(leafCenter, leafDir, math3d.Vec3{X: 0, Y: 1, Z: 0}, leafNorm, doorW, doorH, doorT)
		// White horizontal top/bottom Z-brace rails & diagonal brace
		topRailC := mbthsAdd3(leafCenter, mbthsVec3(0, doorH*0.36, 0))
		botRailC := mbthsAdd3(leafCenter, mbthsVec3(0, -doorH*0.36, 0))
		g.trim.addOrientedBox(mbthsAdd3(topRailC, mbthsScale3(leafNorm, doorT*0.55)), leafDir, math3d.Vec3{X: 0, Y: 1, Z: 0}, leafNorm, doorW*0.92, 0.12, 0.035)
		g.trim.addOrientedBox(mbthsAdd3(botRailC, mbthsScale3(leafNorm, doorT*0.55)), leafDir, math3d.Vec3{X: 0, Y: 1, Z: 0}, leafNorm, doorW*0.92, 0.12, 0.035)
		// Forged iron strap hinges
		for _, hy := range []float64{lay.deckY + doorH*0.20, lay.deckY + doorH*0.80} {
			hPos := mbthsAdd3(mbthsVec3(hingeX, hy, hingeZ), mbthsScale3(leafDir, doorW*0.28))
			g.metal.addOrientedBox(mbthsAdd3(hPos, mbthsScale3(leafNorm, doorT*0.62)), leafDir, math3d.Vec3{X: 0, Y: 1, Z: 0}, leafNorm, doorW*0.54, 0.07, 0.025)
		}
	}

	// Wooden boat-launch slipway rails & cylindrical rollers sloping into the water
	railX := lay.slipHalfW * 0.62
	zBack := lay.slipBackZ + 0.35
	zFront := lay.pierFrontZ + 0.45
	yBack := lay.deckY - 0.18
	yFront := math.Max(0.22, lay.deckY-0.95)
	for _, sx := range []float64{-railX, railX} {
		g.pilings.addBeam(mbthsVec3(sx, yBack, zBack), mbthsVec3(sx, yFront, zFront), 0.14, 0.14)
	}
	nRollers := int(math.Max(4, math.Round((zFront-zBack)/1.1)))
	for i := 0; i <= nRollers; i++ {
		t := float64(i) / float64(nRollers)
		rz := zBack + (zFront-zBack)*t
		ry := yBack + (yFront-yBack)*t + 0.09
		// Wooden roller cylinder
		g.deck.addCylinder(mbthsVec3(-railX+0.06, ry, rz), mbthsVec3(railX-0.06, ry, rz), 0.085, 0.085, 10, true, true)
		// Iron axle rod & side brackets
		g.metal.addCylinder(mbthsVec3(-railX-0.08, ry, rz), mbthsVec3(railX+0.08, ry, rz), 0.024, 0.024, 8, true, true)
	}

	// Traditional Nordic fish drying rack (hjell) on the right pier arm
	rackX := (lay.slipHalfW + halfW) * 0.5
	rackZ0 := lay.shedFrontZ + 0.55
	rackZ1 := lay.pierFrontZ - 0.55
	if rackZ1-rackZ0 > 0.8 {
		rackH := 1.48
		spread := math.Min(0.32, (halfW-lay.slipHalfW)*0.26)
		for _, rz := range []float64{rackZ0, rackZ1} {
			g.pilings.addBeam(mbthsVec3(rackX-spread, lay.deckY, rz), mbthsVec3(rackX, lay.deckY+rackH, rz), 0.06, 0.06)
			g.pilings.addBeam(mbthsVec3(rackX+spread, lay.deckY, rz), mbthsVec3(rackX, lay.deckY+rackH, rz), 0.06, 0.06)
		}
		// Horizontal ridge pole
		g.pilings.addCylinder(mbthsVec3(rackX, lay.deckY+rackH-0.04, rackZ0-0.18), mbthsVec3(rackX, lay.deckY+rackH-0.04, rackZ1+0.18), 0.032, 0.032, 8, true, true)
		// Hanging dried stockfish bundles
		nFish := int(math.Max(3, math.Round((rackZ1-rackZ0)/0.34)))
		for i := 0; i < nFish; i++ {
			fz := rackZ0 + 0.18 + (rackZ1-rackZ0-0.36)*float64(i)/float64(math.Max(1, float64(nFish-1)))
			fy := lay.deckY + rackH - 0.34 + rng.rangeF(-0.04, 0.04)
			g.rope.addCylinder(mbthsVec3(rackX, fy+0.16, fz), mbthsVec3(rackX, lay.deckY+rackH-0.04, fz), 0.008, 0.008, 6, false, false)
			g.deck.addCylinder(mbthsVec3(rackX, fy-0.22, fz), mbthsVec3(rackX, fy+0.16, fz), 0.055, 0.022, 6, true, true)
		}
	}

	// Hanging fjord lantern over entrance, mooring cleats & coiled rope
	mbthsAddHangingLantern(0, lay.deckY+openH+0.44, lay.shedFrontZ+0.34, opts.Lit, g)
	mbthsAddMooringCleat(-lay.slipHalfW-0.18, lay.deckY, lay.pierFrontZ-0.70, math.Pi*0.5, g)
	mbthsAddMooringCleat(lay.slipHalfW+0.18, lay.deckY, lay.pierFrontZ-0.70, math.Pi*0.5, g)
	mbthsAddCoiledRope(-halfW+0.50, lay.deckY, lay.pierFrontZ-0.85, 0.22, 3, g)
}

func mbthsAddWoodenCrate(cx, yDeck, cz, sx, sy, sz, yaw float64, g *mbthsMeshGroups) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	right := mbthsVec3(ca, 0, -sa)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	fwd := mbthsVec3(sa, 0, ca)
	center := mbthsVec3(cx, yDeck+sy*0.5, cz)
	// Core crate body
	g.deck.addOrientedBox(center, right, up, fwd, sx*0.92, sy*0.92, sz*0.92)
	// Corner frame battens
	b := 0.055
	for _, rx := range []float64{-1, 1} {
		for _, rz := range []float64{-1, 1} {
			p := mbthsAdd3(center, mbthsAdd3(mbthsScale3(right, rx*(sx*0.5-b*0.5)), mbthsScale3(fwd, rz*(sz*0.5-b*0.5))))
			g.trim.addOrientedBox(p, right, up, fwd, b, sy, b)
		}
	}
	// Top & bottom perimeter bands
	for _, uy := range []float64{-1, 1} {
		py := mbthsAdd3(center, mbthsScale3(up, uy*(sy*0.5-b*0.5)))
		g.trim.addOrientedBox(mbthsAdd3(py, mbthsScale3(fwd, sz*0.5-b*0.5)), right, up, fwd, sx, b, b)
		g.trim.addOrientedBox(mbthsAdd3(py, mbthsScale3(fwd, -(sz*0.5-b*0.5))), right, up, fwd, sx, b, b)
		g.trim.addOrientedBox(mbthsAdd3(py, mbthsScale3(right, sx*0.5-b*0.5)), right, up, fwd, b, b, sz)
		g.trim.addOrientedBox(mbthsAdd3(py, mbthsScale3(right, -(sx*0.5-b*0.5))), right, up, fwd, b, b, sz)
	}
}

func mbthsBuildHarbor(opts mbthsOptions, lay mbthsLayout, rng *mbthsRNG, g *mbthsMeshGroups) {
	halfW := lay.w * 0.5
	wallH := lay.eaveY - lay.deckY
	openHalfW := lay.slipHalfW + 0.08
	openH := math.Min(wallH-0.35, math.Max(2.0, wallH*0.84))

	// Overhead steel hoist I-beam cantilevered from the front gable out over the boat slip
	hoistY := lay.deckY + openH + 0.55
	beamZ0 := lay.shedFrontZ - 1.2
	beamZ1 := lay.pierFrontZ - 0.35
	beamLen := beamZ1 - beamZ0
	beamMidZ := (beamZ0 + beamZ1) * 0.5
	// I-beam web + top/bottom flanges
	g.metal.addBox(0, hoistY, beamMidZ, 0.05, 0.24, beamLen)
	g.metal.addBox(0, hoistY+0.12, beamMidZ, 0.20, 0.04, beamLen)
	g.metal.addBox(0, hoistY-0.12, beamMidZ, 0.20, 0.04, beamLen)
	// Diagonal steel tension strut from gable peak to outer hoist beam
	g.metal.addBeam(mbthsVec3(0, lay.peakY-0.15, lay.shedFrontZ), mbthsVec3(0, hoistY+0.10, beamZ1-0.35), 0.055, 0.055)
	// Hoist trolley carriage, pulley wheel, hanging chain, and iron lifting hook
	trolleyZ := lay.shedFrontZ + (beamZ1-lay.shedFrontZ)*0.55
	g.metal.addBox(0, hoistY-0.18, trolleyZ, 0.28, 0.14, 0.34)
	g.metal.addTorus(mbthsVec3(0, hoistY-0.32, trolleyZ), math3d.Vec3{X: 1, Y: 0, Z: 0}, 0.11, 0.03, 14, 8)
	hookY := hoistY - 1.35
	g.metal.addCylinder(mbthsVec3(0, hookY+0.12, trolleyZ), mbthsVec3(0, hoistY-0.34, trolleyZ), 0.018, 0.018, 8, false, false)
	g.metal.addTorusArc(mbthsVec3(0, hookY, trolleyZ), math3d.Vec3{X: 1, Y: 0, Z: 0}, 0.11, 0.028, -math.Pi*0.25, math.Pi*1.15, 10, 8)

	// Roof monitor skylight / ridge vent box along apex
	monLen := lay.d * 0.52
	g.metal.addBox(0, lay.peakY+0.26, 0, 0.85, 0.34, monLen)
	g.roof.addBox(0, lay.peakY+0.46, 0, 1.05, 0.07, monLen+0.20)

	// Side work platform timber safety railings along the outer +X edge
	if lay.extraRightX > 0 {
		railX := halfW + lay.extraRightX - 0.10
		railH := 0.96
		nPosts := int(math.Max(4, math.Round((lay.pierFrontZ-lay.shedBackZ)/2.2)))
		for i := 0; i <= nPosts; i++ {
			rz := lay.shedBackZ + 0.15 + (lay.pierFrontZ-lay.shedBackZ-0.30)*float64(i)/float64(nPosts)
			g.pilings.addBox(railX, lay.deckY+railH*0.5, rz, 0.10, railH, 0.10)
		}
		totalLen := lay.pierFrontZ - lay.shedBackZ - 0.20
		midZ := (lay.shedBackZ + lay.pierFrontZ) * 0.5
		g.trim.addBox(railX, lay.deckY+railH, midZ, 0.12, 0.07, totalLen)
		g.trim.addBox(railX, lay.deckY+railH*0.52, midZ, 0.08, 0.06, totalLen)

		// Stacked wooden cargo crates on the side work platform
		crateX := halfW + lay.extraRightX*0.48
		crateZ := 0.4 + rng.rangeF(-0.35, 0.35)
		mbthsAddWoodenCrate(crateX, lay.deckY, crateZ, 0.92, 0.82, 0.92, rng.rangeF(-0.14, 0.14), g)
		mbthsAddWoodenCrate(crateX+0.08, lay.deckY, crateZ+1.15, 0.78, 0.72, 0.82, rng.rangeF(-0.18, 0.18), g)
		mbthsAddWoodenCrate(crateX-0.02, lay.deckY+0.82, crateZ+0.12, 0.68, 0.62, 0.68, rng.rangeF(-0.22, 0.22), g)
		mbthsAddWoodenCrate(crateX-0.05, lay.deckY, crateZ-1.25, 0.85, 0.68, 0.74, rng.rangeF(-0.12, 0.12), g)
	}

	// Industrial coastal beacon lamp mounted on a steel mast above the front gable
	mastZ := lay.shedFrontZ + 0.16
	g.metal.addCylinder(mbthsVec3(0, lay.peakY-0.1, mastZ), mbthsVec3(0, lay.peakY+0.92, mastZ), 0.045, 0.038, 8, true, true)
	g.metal.addCylinder(mbthsVec3(0, lay.peakY+0.88, mastZ), mbthsVec3(0, lay.peakY+0.96, mastZ), 0.18, 0.16, 12, true, true)
	g.metal.addCylinder(mbthsVec3(0, lay.peakY+1.22, mastZ), mbthsVec3(0, lay.peakY+1.30, mastZ), 0.18, 0.06, 12, true, true)
	beaconTarget := g.glass
	if opts.Lit {
		beaconTarget = g.emissive
	}
	beaconTarget.addSphere(mbthsVec3(0, lay.peakY+1.09, mastZ), 0.14, 10, 14)

	// Lifebuoy on front right wall, heavy mooring cleats & hawser rope coil
	if halfW-openHalfW > 0.72 {
		mbthsAddLifebuoy((openHalfW+halfW)*0.5, lay.deckY+wallH*0.52, lay.shedFrontZ+0.08, math3d.Vec3{X: 0, Y: 0, Z: 1}, g)
	}
	pierMidZ := (lay.shedFrontZ + lay.pierFrontZ) * 0.5
	mbthsAddMooringCleat(-lay.slipHalfW-0.20, lay.deckY, pierMidZ, math.Pi*0.5, g)
	mbthsAddMooringCleat(lay.slipHalfW+0.20, lay.deckY, pierMidZ, math.Pi*0.5, g)
	mbthsAddMooringCleat(-halfW+0.28, lay.deckY, lay.pierFrontZ-0.60, math.Pi*0.5, g)
	mbthsAddCoiledRope(-halfW+0.58, lay.deckY, lay.pierFrontZ-0.95, 0.28, 4, g)
}

// ---------------------------------------------------------------------------
// Material Palette & Scene Assembly
// ---------------------------------------------------------------------------

type mbthsPalette struct {
	wallColor     [3]float32
	wallRough     float32
	wallMetal     float32
	trimColor     [3]float32
	trimRough     float32
	roofColor     [3]float32
	roofRough     float32
	roofMetal     float32
	pilingsColor  [3]float32
	deckColor     [3]float32
	metalColor    [3]float32
	metalRough    float32
	metalMetal    float32
	accentColor   [3]float32
	ropeColor     [3]float32
	emissiveColor [3]float32
	emissiveGlow  [3]float32
}

func mbthsPaletteForStyle(style string) mbthsPalette {
	switch style {
	case mbthsStyleNordic:
		return mbthsPalette{
			wallColor:     [3]float32{0.50, 0.13, 0.10}, // Falu red-ochre painted clapboard
			wallRough:     0.78,
			wallMetal:     0.02,
			trimColor:     [3]float32{0.92, 0.91, 0.88}, // crisp white Nordic trim
			trimRough:     0.65,
			roofColor:     [3]float32{0.16, 0.18, 0.21}, // dark slate shingles
			roofRough:     0.82,
			roofMetal:     0.06,
			pilingsColor:  [3]float32{0.16, 0.13, 0.11}, // tarred dark pilings
			deckColor:     [3]float32{0.46, 0.42, 0.36}, // weathered Nordic pine planks
			metalColor:    [3]float32{0.18, 0.19, 0.20}, // forged dark iron
			metalRough:    0.48,
			metalMetal:    0.82,
			accentColor:   [3]float32{0.78, 0.16, 0.12},
			ropeColor:     [3]float32{0.66, 0.56, 0.38}, // natural hemp rope
			emissiveColor: [3]float32{1.0, 0.84, 0.50},
			emissiveGlow:  [3]float32{2.6, 1.85, 0.72},
		}
	case mbthsStyleHarbor:
		return mbthsPalette{
			wallColor:     [3]float32{0.34, 0.33, 0.31}, // weathered coastal timber siding
			wallRough:     0.84,
			wallMetal:     0.05,
			trimColor:     [3]float32{0.25, 0.28, 0.30}, // industrial slate trim
			trimRough:     0.72,
			roofColor:     [3]float32{0.30, 0.34, 0.37}, // weathered corrugated iron roof
			roofRough:     0.55,
			roofMetal:     0.62,
			pilingsColor:  [3]float32{0.14, 0.12, 0.10}, // heavy creosote pilings
			deckColor:     [3]float32{0.40, 0.36, 0.31}, // heavy harbor planks
			metalColor:    [3]float32{0.42, 0.45, 0.48}, // galvanized corrugated & hoist steel
			metalRough:    0.42,
			metalMetal:    0.84,
			accentColor:   [3]float32{0.82, 0.18, 0.12}, // safety red lifebuoy
			ropeColor:     [3]float32{0.62, 0.52, 0.36}, // hawser hemp rope
			emissiveColor: [3]float32{1.0, 0.88, 0.58},
			emissiveGlow:  [3]float32{3.0, 2.2, 0.85},
		}
	default: // lakeside
		return mbthsPalette{
			wallColor:     [3]float32{0.46, 0.31, 0.20}, // weathered cedar planks
			wallRough:     0.82,
			wallMetal:     0.02,
			trimColor:     [3]float32{0.64, 0.48, 0.33}, // warm cedar trim & oars
			trimRough:     0.74,
			roofColor:     [3]float32{0.21, 0.19, 0.18}, // dark weathered roof shingles
			roofRough:     0.86,
			roofMetal:     0.04,
			pilingsColor:  [3]float32{0.17, 0.14, 0.11}, // tarred pilings
			deckColor:     [3]float32{0.50, 0.42, 0.33}, // sun-bleached pier planks
			metalColor:    [3]float32{0.20, 0.21, 0.23}, // cast iron cleats & lantern
			metalRough:    0.46,
			metalMetal:    0.80,
			accentColor:   [3]float32{0.82, 0.17, 0.13}, // lifebuoy safety red
			ropeColor:     [3]float32{0.68, 0.58, 0.40}, // hemp rope
			emissiveColor: [3]float32{1.0, 0.82, 0.48},
			emissiveGlow:  [3]float32{2.8, 1.9, 0.70},
		}
	}
}

func mbthsBuildModel(rawOpts mbthsOptions) (*scenemodel.Built, mbthsReport, error) {
	opts, err := mbthsNormalizeOptions(rawOpts)
	if err != nil {
		return nil, mbthsReport{}, err
	}

	g := &mbthsMeshGroups{
		wall:     &mbthsSubmesh{},
		trim:     &mbthsSubmesh{},
		roof:     &mbthsSubmesh{},
		pilings:  &mbthsSubmesh{},
		deck:     &mbthsSubmesh{},
		metal:    &mbthsSubmesh{},
		accent:   &mbthsSubmesh{},
		rope:     &mbthsSubmesh{},
		glass:    &mbthsSubmesh{},
		emissive: &mbthsSubmesh{},
	}
	rng := mbthsNewRNG(opts.Seed)
	lay := mbthsComputeLayout(opts)

	mbthsBuildFoundationAndPier(opts, lay, rng, g)
	mbthsBuildCoreWalls(opts, lay, rng, g)
	mbthsBuildGableRoof(opts, lay, rng, g)

	switch opts.Style {
	case mbthsStyleLakeside:
		mbthsBuildLakeside(opts, lay, rng, g)
	case mbthsStyleNordic:
		mbthsBuildNordic(opts, lay, rng, g)
	case mbthsStyleHarbor:
		mbthsBuildHarbor(opts, lay, rng, g)
	}

	allMeshes := []*mbthsSubmesh{
		g.wall, g.trim, g.roof, g.pilings, g.deck,
		g.metal, g.accent, g.rope, g.glass, g.emissive,
	}

	// Ground cleanly at Y = 0.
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

	pal := mbthsPaletteForStyle(opts.Style)
	type mbthsPartSpec struct {
		mesh *mbthsSubmesh
		mat  scenemodel.Material
	}
	specs := []mbthsPartSpec{
		{
			mesh: g.wall,
			mat: scenemodel.Material{
				Name:      "boathouse_wall",
				BaseColor: math3d.Vec4{X: pal.wallColor[0], Y: pal.wallColor[1], Z: pal.wallColor[2], W: 1},
				Roughness: pal.wallRough,
				Metallic:  pal.wallMetal,
			},
		},
		{
			mesh: g.trim,
			mat: scenemodel.Material{
				Name:      "boathouse_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
				Roughness: pal.trimRough,
				Metallic:  0.02,
			},
		},
		{
			mesh: g.roof,
			mat: scenemodel.Material{
				Name:      "boathouse_roof",
				BaseColor: math3d.Vec4{X: pal.roofColor[0], Y: pal.roofColor[1], Z: pal.roofColor[2], W: 1},
				Roughness: pal.roofRough,
				Metallic:  pal.roofMetal,
			},
		},
		{
			mesh: g.pilings,
			mat: scenemodel.Material{
				Name:      "boathouse_pilings",
				BaseColor: math3d.Vec4{X: pal.pilingsColor[0], Y: pal.pilingsColor[1], Z: pal.pilingsColor[2], W: 1},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			mesh: g.deck,
			mat: scenemodel.Material{
				Name:      "boathouse_deck",
				BaseColor: math3d.Vec4{X: pal.deckColor[0], Y: pal.deckColor[1], Z: pal.deckColor[2], W: 1},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			mesh: g.metal,
			mat: scenemodel.Material{
				Name:      "boathouse_metal",
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: g.accent,
			mat: scenemodel.Material{
				Name:      "boathouse_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: 0.58,
				Metallic:  0.04,
			},
		},
		{
			mesh: g.rope,
			mat: scenemodel.Material{
				Name:      "boathouse_rope",
				BaseColor: math3d.Vec4{X: pal.ropeColor[0], Y: pal.ropeColor[1], Z: pal.ropeColor[2], W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			mesh: g.glass,
			mat: scenemodel.Material{
				Name:      "boathouse_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.26, W: 1},
				Roughness: 0.12,
				Metallic:  0.15,
			},
		},
		{
			mesh: g.emissive,
			mat: scenemodel.Material{
				Name:      "boathouse_emissive",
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
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boathouse")
	if err := root.AddChild(node); err != nil {
		return nil, mbthsReport{}, fmt.Errorf("gen mesh boathouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boathouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boathouse",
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

	rep := mbthsReport{
		Style:        opts.Style,
		Width:        opts.Width,
		Depth:        opts.Depth,
		Height:       opts.Height,
		PilingHeight: opts.PilingHeight,
		Lit:          opts.Lit,
		Seed:         opts.Seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		Materials:    matNames,
		BoundsMin:    mbthsCleanVec3(bMin),
		BoundsMax:    mbthsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbthsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbthsWriteGLB(outPath string, opts mbthsOptions) (mbthsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbthsReport{}, errors.New("gen mesh boathouse: output path is required")
	}

	built, rep, err := mbthsBuildModel(opts)
	if err != nil {
		return mbthsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbthsReport{}, fmt.Errorf("gen mesh boathouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbthsReport{}, fmt.Errorf("gen mesh boathouse: mkdir: %w", err)
	}
	if err := mbthsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbthsReport{}, fmt.Errorf("gen mesh boathouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbthsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshboathouse-*.tmp")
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
