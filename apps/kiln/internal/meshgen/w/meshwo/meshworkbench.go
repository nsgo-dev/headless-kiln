package meshwo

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

var MeshworkbenchCommand = &clikit.Command{
	Name:    "meshworkbench",
	Summary: "Generate procedural crafting workbench prop GLBs (garage, carpenter, weapon, electronics, alchemist, scifi)",
	Define:  mwbhDefine,
}

const (
	mwbhDefaultPreset = "garage"
	mwbhDefaultScale  = 1.0
	mwbhDefaultSeed   = int64(1)
	mwbhMinScale      = 0.1
	mwbhMaxScale      = 10.0
	mwbhCylSegs       = 14
)

type mwbhOptions struct {
	Preset   string
	Finish   string
	Scale    float64
	Pegboard bool
	Vise     bool
	Tools    bool
	Seed     int64
}

type mwbhReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Pegboard  bool       `json:"pegboard"`
	Vise      bool       `json:"vise"`
	Tools     bool       `json:"tools"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwbhResult struct {
	clikit.Result
	mwbhReport
}

func mwbhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		pegboard bool
		vise     bool
		tools    bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwbhDefaultPreset, "workbench `style`: garage, carpenter, weapon, electronics, alchemist, or scifi; kiln gen mesh alchemystand is the full version of alchemist")
	fs.Float64Var(&scale, "scale", mwbhDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&pegboard, "pegboard", true, "include vertical tool pegboard, hutch, or gantry with overhead light")
	fs.BoolVar(&vise, "vise", true, "include cast-iron, wooden, or pneumatic bench vise")
	fs.BoolVar(&tools, "tools", true, "populate desktop and backpanel with hand tools and station props")
	fs.StringVar(&finish, "finish", "", "material `finish`: garage, oak, industrial, weathered, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwbhDefaultSeed, "deterministic PRNG `seed` for subtle prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh workbench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh workbench needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwbhValidPreset(preset) {
			return clikit.Usagef("-style must be garage, carpenter, weapon, electronics, alchemist, or scifi, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwbhValidFinish(finish) {
			return clikit.Usagef("-finish must be garage, oak, industrial, weathered, or scifi, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mwbhMinScale || scale > mwbhMaxScale {
			return clikit.Usagef("-scale must be in [%v, %v], got %v", mwbhMinScale, mwbhMaxScale, scale)
		}

		opts := mwbhOptions{
			Preset:   preset,
			Finish:   finish,
			Scale:    scale,
			Pegboard: pegboard,
			Vise:     vise,
			Tools:    tools,
			Seed:     seed,
		}

		rep, err := mwbhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwbhResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshworkbench"},
			mwbhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, pegboard=%t, vise=%t, tools=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Pegboard, rep.Vise, rep.Tools, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwbhValidPreset(preset string) bool {
	switch preset {
	case "garage", "carpenter", "weapon", "electronics", "alchemist", "scifi":
		return true
	default:
		return false
	}
}

func mwbhValidFinish(finish string) bool {
	switch finish {
	case "garage", "oak", "industrial", "weathered", "scifi":
		return true
	default:
		return false
	}
}

func mwbhResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "garage":
		return "garage"
	case "carpenter":
		return "oak"
	case "weapon", "electronics":
		return "industrial"
	case "alchemist":
		return "weathered"
	case "scifi":
		return "scifi"
	default:
		return "garage"
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mwbhRNG struct {
	state uint64
}

func mwbhNewRNG(seed int64) *mwbhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwbhRNG{state: s}
}

func (r *mwbhRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwbhRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwbhRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mwbhMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mwbhPalette struct {
	top      mwbhMatSpec
	frame    mwbhMatSpec
	pegboard mwbhMatSpec
	vise     mwbhMatSpec
	tools    mwbhMatSpec
	light    mwbhMatSpec
	accent   mwbhMatSpec
}

func mwbhPaletteForFinish(finish string) mwbhPalette {
	switch finish {
	case "oak":
		return mwbhPalette{
			top:      mwbhMatSpec{color: [3]float32{0.62, 0.44, 0.25}, roughness: 0.58, metallic: 0.0},
			frame:    mwbhMatSpec{color: [3]float32{0.44, 0.29, 0.16}, roughness: 0.68, metallic: 0.0},
			pegboard: mwbhMatSpec{color: [3]float32{0.52, 0.37, 0.22}, roughness: 0.72, metallic: 0.0},
			vise:     mwbhMatSpec{color: [3]float32{0.34, 0.22, 0.12}, roughness: 0.62, metallic: 0.08},
			tools:    mwbhMatSpec{color: [3]float32{0.76, 0.78, 0.80}, roughness: 0.28, metallic: 0.88},
			light:    mwbhMatSpec{color: [3]float32{1.00, 0.92, 0.76}, emissive: [3]float32{1.35, 1.15, 0.80}, roughness: 0.22, metallic: 0.0},
			accent:   mwbhMatSpec{color: [3]float32{0.19, 0.38, 0.24}, roughness: 0.65, metallic: 0.04},
		}
	case "industrial":
		return mwbhPalette{
			top:      mwbhMatSpec{color: [3]float32{0.25, 0.27, 0.29}, roughness: 0.52, metallic: 0.35},
			frame:    mwbhMatSpec{color: [3]float32{0.16, 0.18, 0.20}, roughness: 0.48, metallic: 0.72},
			pegboard: mwbhMatSpec{color: [3]float32{0.32, 0.35, 0.38}, roughness: 0.55, metallic: 0.62},
			vise:     mwbhMatSpec{color: [3]float32{0.22, 0.31, 0.40}, roughness: 0.46, metallic: 0.76},
			tools:    mwbhMatSpec{color: [3]float32{0.78, 0.80, 0.83}, roughness: 0.24, metallic: 0.92},
			light:    mwbhMatSpec{color: [3]float32{0.92, 0.97, 1.00}, emissive: [3]float32{1.25, 1.40, 1.55}, roughness: 0.18, metallic: 0.0},
			accent:   mwbhMatSpec{color: [3]float32{0.24, 0.33, 0.21}, roughness: 0.60, metallic: 0.18},
		}
	case "weathered":
		return mwbhPalette{
			top:      mwbhMatSpec{color: [3]float32{0.38, 0.28, 0.19}, roughness: 0.82, metallic: 0.0},
			frame:    mwbhMatSpec{color: [3]float32{0.26, 0.19, 0.13}, roughness: 0.86, metallic: 0.04},
			pegboard: mwbhMatSpec{color: [3]float32{0.31, 0.23, 0.16}, roughness: 0.84, metallic: 0.0},
			vise:     mwbhMatSpec{color: [3]float32{0.28, 0.24, 0.21}, roughness: 0.74, metallic: 0.58},
			tools:    mwbhMatSpec{color: [3]float32{0.62, 0.52, 0.34}, roughness: 0.42, metallic: 0.78},
			light:    mwbhMatSpec{color: [3]float32{1.00, 0.78, 0.38}, emissive: [3]float32{1.55, 1.05, 0.35}, roughness: 0.25, metallic: 0.0},
			accent:   mwbhMatSpec{color: [3]float32{0.78, 0.71, 0.54}, roughness: 0.70, metallic: 0.05},
		}
	case "scifi":
		return mwbhPalette{
			top:      mwbhMatSpec{color: [3]float32{0.18, 0.21, 0.25}, roughness: 0.34, metallic: 0.64},
			frame:    mwbhMatSpec{color: [3]float32{0.11, 0.13, 0.17}, roughness: 0.38, metallic: 0.78},
			pegboard: mwbhMatSpec{color: [3]float32{0.15, 0.18, 0.23}, roughness: 0.42, metallic: 0.68},
			vise:     mwbhMatSpec{color: [3]float32{0.25, 0.32, 0.38}, roughness: 0.30, metallic: 0.84},
			tools:    mwbhMatSpec{color: [3]float32{0.72, 0.78, 0.85}, roughness: 0.22, metallic: 0.92},
			light:    mwbhMatSpec{color: [3]float32{0.28, 0.90, 1.00}, emissive: [3]float32{0.35, 1.45, 1.85}, roughness: 0.14, metallic: 0.0},
			accent:   mwbhMatSpec{color: [3]float32{0.16, 0.68, 0.86}, emissive: [3]float32{0.14, 0.58, 0.78}, roughness: 0.20, metallic: 0.15},
		}
	default: // garage
		return mwbhPalette{
			top:      mwbhMatSpec{color: [3]float32{0.76, 0.59, 0.36}, roughness: 0.48, metallic: 0.0},
			frame:    mwbhMatSpec{color: [3]float32{0.68, 0.12, 0.11}, roughness: 0.40, metallic: 0.58},
			pegboard: mwbhMatSpec{color: [3]float32{0.16, 0.17, 0.19}, roughness: 0.58, metallic: 0.52},
			vise:     mwbhMatSpec{color: [3]float32{0.20, 0.34, 0.46}, roughness: 0.46, metallic: 0.72},
			tools:    mwbhMatSpec{color: [3]float32{0.82, 0.84, 0.87}, roughness: 0.20, metallic: 0.94},
			light:    mwbhMatSpec{color: [3]float32{0.96, 0.98, 1.00}, emissive: [3]float32{1.40, 1.45, 1.55}, roughness: 0.16, metallic: 0.0},
			accent:   mwbhMatSpec{color: [3]float32{0.14, 0.30, 0.56}, roughness: 0.56, metallic: 0.08},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mwbhMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwbhParts struct {
	top      *mwbhMesh
	frame    *mwbhMesh
	pegboard *mwbhMesh
	vise     *mwbhMesh
	tools    *mwbhMesh
	light    *mwbhMesh
	accent   *mwbhMesh
}

func mwbhNewParts() *mwbhParts {
	return &mwbhParts{
		top:      &mwbhMesh{},
		frame:    &mwbhMesh{},
		pegboard: &mwbhMesh{},
		vise:     &mwbhMesh{},
		tools:    &mwbhMesh{},
		light:    &mwbhMesh{},
		accent:   &mwbhMesh{},
	}
}

func (m *mwbhMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mwbhMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mwbhMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xform := func(lx, ly, lz float64) [3]float64 {
		// Z then X then Y Euler rotation.
		x1 := lx*crz - ly*srz
		y1 := lx*srz + ly*crz
		z1 := lz

		y2 := y1*crx - z1*srx
		z2 := y1*srx + z1*crx
		x2 := x1

		x3 := x2*cry + z2*sry
		z3 := -x2*sry + z2*cry
		y3 := y2
		return [3]float64{cx + x3, cy + y3, cz + z3}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mwbhMesh) addCylY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBot, rTop = rTop, rBot
	}
	h := y1 - y0
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	ringBot := make([][3]float64, segs)
	ringTop := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringBot[i] = [3]float64{cx + rBot*ca, y0, cz + rBot*sa}
		ringTop[i] = [3]float64{cx + rTop*ca, y1, cz + rTop*sa}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ringBot[ni], ringBot[i], ringTop[i], ringTop[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, h}, [2]float64{u0, h})
	}
	if rTop > 1e-6 {
		m.addCapFan([3]float64{cx, y1, cz}, ringTop, [3]float64{0, 1, 0}, true)
	}
	if rBot > 1e-6 {
		m.addCapFan([3]float64{cx, y0, cz}, ringBot, [3]float64{0, -1, 0}, false)
	}
}

func (m *mwbhMesh) addCylX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	l := x1 - x0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{x0, cy + r0*ca, cz + r0*sa}
		ring1[i] = [3]float64{x1, cy + r1*ca, cz + r1*sa}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{x1, cy, cz}, ring1, [3]float64{1, 0, 0}, false)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{x0, cy, cz}, ring0, [3]float64{-1, 0, 0}, true)
	}
}

func (m *mwbhMesh) addCylZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	l := z1 - z0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*ca, cy + r0*sa, z0}
		ring1[i] = [3]float64{cx + r1*ca, cy + r1*sa, z1}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[ni], ring0[i], ring1[i], ring1[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z1}, ring1, [3]float64{0, 0, 1}, true)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z0}, ring0, [3]float64{0, 0, -1}, false)
	}
}

func (m *mwbhMesh) addCapFan(center [3]float64, ring [][3]float64, normal [3]float64, reverse bool) {
	n := math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])}
	centerIdx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringStart := uint32(len(m.positions))
	segs := len(ring)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(ring[i][0]),
			Y: float32(ring[i][1]),
			Z: float32(ring[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{
			X: float32(0.5 + 0.5*math.Cos(ang)),
			Y: float32(0.5 + 0.5*math.Sin(ang)),
		})
	}
	for i := 0; i < segs; i++ {
		a := ringStart + uint32(i)
		b := ringStart + uint32((i+1)%segs)
		if reverse {
			m.indices = append(m.indices, centerIdx, b, a)
		} else {
			m.indices = append(m.indices, centerIdx, a, b)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Sub-Assemblies (Vise, Pegboard, Hand Tools)
// -----------------------------------------------------------------------------

func mwbhAddCastIronVise(p *mwbhParts, x, topY, frontZ float64) {
	// Swivel base plate bolted to benchtop.
	p.vise.addCylY(x, topY, topY+0.022, frontZ-0.06, 0.082, 0.078, mwbhCylSegs)
	// Fixed body & anvil horn.
	p.vise.addBox(x, topY+0.065, frontZ-0.055, 0.11, 0.088, 0.12)
	p.vise.addBox(x, topY+0.118, frontZ-0.028, 0.13, 0.055, 0.036)
	p.tools.addBox(x, topY+0.120, frontZ-0.008, 0.128, 0.032, 0.010) // serrated jaw plate
	// Anvil horn behind fixed jaw.
	p.vise.addBox(x, topY+0.098, frontZ-0.115, 0.08, 0.032, 0.06)

	// Sliding beam & dynamic front jaw.
	p.vise.addBox(x, topY+0.058, frontZ+0.032, 0.052, 0.048, 0.125)
	p.vise.addBox(x, topY+0.118, frontZ+0.055, 0.13, 0.055, 0.034)
	p.tools.addBox(x, topY+0.120, frontZ+0.036, 0.128, 0.032, 0.010) // serrated jaw plate

	// Lead screw hub & chrome T-handle.
	p.tools.addCylZ(x, topY+0.062, frontZ+0.072, frontZ+0.125, 0.016, 0.016, mwbhCylSegs)
	p.tools.addCylX(x-0.105, x+0.105, topY+0.062, frontZ+0.112, 0.008, 0.008, 10)
	p.tools.addCylY(x-0.105, topY+0.048, topY+0.076, frontZ+0.112, 0.013, 0.013, 10)
	p.tools.addCylY(x+0.105, topY+0.048, topY+0.076, frontZ+0.112, 0.013, 0.013, 10)
}

func mwbhAddHangingGarageTools(p *mwbhParts, boardZ, boardY0, boardH float64, rng *mwbhRNG) {
	zTool := boardZ + 0.022
	// Three graduated open-end wrenches on left side of pegboard.
	wrenchLens := []float64{0.24, 0.20, 0.16}
	for i, wl := range wrenchLens {
		wx := -0.62 + float64(i)*0.11 + rng.rangeF(-0.008, 0.008)
		wy := boardY0 + boardH*0.58
		p.tools.addCylZ(wx, wy+wl*0.48, boardZ, zTool+0.012, 0.004, 0.004, 8)
		p.tools.addBox(wx, wy, zTool, 0.018, wl, 0.007)
		p.tools.addBox(wx, wy+wl*0.48, zTool, 0.042, 0.032, 0.008)
		p.tools.addBox(wx, wy-wl*0.48, zTool, 0.036, 0.028, 0.008)
	}

	// Claw hammer in center-left.
	hx := -0.18 + rng.rangeF(-0.012, 0.012)
	hy := boardY0 + boardH*0.52
	p.accent.addBox(hx, hy-0.02, zTool, 0.024, 0.26, 0.018)
	p.tools.addBox(hx+0.01, hy+0.12, zTool, 0.115, 0.032, 0.028)

	// Row of 4 screwdrivers on center-right.
	for i := 0; i < 4; i++ {
		sx := 0.12 + float64(i)*0.075
		sy := boardY0 + boardH*0.56
		p.accent.addCylY(sx, sy+0.03, sy+0.12, zTool, 0.012, 0.013, 10)
		p.tools.addCylY(sx, sy-0.11, sy+0.03, zTool, 0.0035, 0.0035, 8)
	}

	// Hacksaw hanging on right side.
	rx := 0.56 + rng.rangeF(-0.01, 0.01)
	ry := boardY0 + boardH*0.44
	p.tools.addBox(rx, ry+0.09, zTool, 0.34, 0.014, 0.008)
	p.tools.addBox(rx-0.16, ry+0.04, zTool, 0.014, 0.11, 0.008)
	p.tools.addBox(rx+0.16, ry+0.04, zTool, 0.014, 0.11, 0.008)
	p.tools.addBox(rx, ry-0.01, zTool, 0.32, 0.008, 0.004)
	p.accent.addBox(rx+0.18, ry+0.01, zTool, 0.038, 0.095, 0.020)
}

func mwbhAddPegboardBackpanel(p *mwbhParts, w, topY, backZ, topH float64, withLight bool) {
	postH := topH - topY
	// Rear steel upright posts.
	for _, sx := range []float64{-w*0.5 + 0.035, w*0.5 - 0.035} {
		p.frame.addBox(sx, topY+postH*0.5, backZ, 0.045, postH, 0.045)
	}
	// Pegboard panel.
	boardY0 := topY + 0.08
	boardH := postH * 0.68
	boardCY := boardY0 + boardH*0.5
	p.pegboard.addBox(0, boardCY, backZ+0.012, w-0.09, boardH, 0.022)
	// Subtle perforated panel relief ribs.
	for r := 1; r <= 4; r++ {
		ry := boardY0 + boardH*float64(r)/5.0
		p.frame.addBox(0, ry, backZ+0.024, w-0.12, 0.006, 0.006)
	}
	// Upper storage shelf above pegboard.
	shelfY := boardY0 + boardH + 0.035
	p.frame.addBox(0, shelfY, backZ+0.11, w-0.04, 0.026, 0.24)
	for _, sx := range []float64{-w*0.5 + 0.06, w*0.5 - 0.06} {
		p.frame.addBox(sx, shelfY-0.06, backZ+0.09, 0.022, 0.10, 0.18)
	}

	if withLight {
		// Cantilevered overhead fluorescent shop lamp hood + glowing tubes.
		hoodY := topH - 0.03
		hoodZ := backZ + 0.28
		for _, sx := range []float64{-w*0.5 + 0.035, w*0.5 - 0.035} {
			p.frame.addBox(sx, topH-0.015, backZ+0.15, 0.036, 0.032, 0.32)
		}
		p.frame.addBox(0, hoodY+0.022, hoodZ, w-0.22, 0.034, 0.15)
		p.light.addCylX(-w*0.5+0.16, w*0.5-0.16, hoodY-0.004, hoodZ-0.025, 0.014, 0.014, 10)
		p.light.addCylX(-w*0.5+0.16, w*0.5-0.16, hoodY-0.004, hoodZ+0.025, 0.014, 0.014, 10)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: Garage Heavy Steel Workbench
// -----------------------------------------------------------------------------

func mwbhBuildGarage(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.80, 0.76, 0.88
	topThick := 0.052
	legW := 0.055
	legH := topY - topThick

	// Four steel legs with rubber leveling feet.
	for _, sx := range []float64{-w*0.5 + 0.05, w*0.5 - 0.05} {
		for _, sz := range []float64{-d*0.5 + 0.05, d*0.5 - 0.05} {
			p.pegboard.addCylY(sx, 0, 0.025, sz, 0.034, 0.030, 10)
			p.frame.addBox(sx, 0.025+(legH-0.025)*0.5, sz, legW, legH-0.025, legW)
		}
	}
	// Upper steel apron rails & lower cross-rails.
	p.frame.addBox(0, topY-topThick-0.03, d*0.5-0.05, w-0.10, 0.06, 0.035)
	p.frame.addBox(0, topY-topThick-0.03, -d*0.5+0.05, w-0.10, 0.06, 0.035)
	for _, sx := range []float64{-w*0.5 + 0.05, w*0.5 - 0.05} {
		p.frame.addBox(sx, topY-topThick-0.03, 0, 0.035, 0.06, d-0.10)
		p.frame.addBox(sx, 0.18, 0, 0.035, 0.04, d-0.10)
	}
	p.frame.addBox(0, 0.18, -d*0.5+0.05, w-0.10, 0.04, 0.035)
	// Lower left footrest / storage shelf.
	p.pegboard.addBox(-w*0.23, 0.20, 0, w*0.44, 0.022, d-0.14)

	// Butcher-block maple top with chamfered steel edge trim strip.
	p.top.addBox(0, topY-topThick*0.5, 0, w, topThick, d)
	p.pegboard.addBox(0, topY-topThick*0.5, d*0.5+0.005, w+0.008, topThick*0.7, 0.010)

	// Red rolling tool drawer cabinet under right half (4 stacked drawers).
	cabW := w * 0.43
	cabX := w*0.5 - cabW*0.5 - 0.075
	cabH := legH - 0.10
	cabY0 := 0.09
	p.frame.addBox(cabX, cabY0+cabH*0.5, 0, cabW, cabH, d-0.12)
	// Four casters under the rolling cabinet.
	for _, cx := range []float64{cabX - cabW*0.38, cabX + cabW*0.38} {
		for _, cz := range []float64{-d * 0.32, d * 0.32} {
			p.pegboard.addCylX(cx-0.016, cx+0.016, 0.042, cz, 0.042, 0.042, 10)
		}
	}
	// Drawer faces + chrome handles.
	drawerCount := 4
	drawerH := (cabH - 0.06) / float64(drawerCount)
	for i := 0; i < drawerCount; i++ {
		dy := cabY0 + 0.03 + (float64(i)+0.5)*drawerH
		p.frame.addBox(cabX, dy, d*0.5-0.055, cabW-0.04, drawerH-0.016, 0.020)
		p.tools.addBox(cabX, dy+drawerH*0.18, d*0.5-0.038, cabW*0.66, 0.014, 0.018)
	}

	if opts.Pegboard {
		mwbhAddPegboardBackpanel(p, w, topY, -d*0.5+0.025, 1.88, true)
	}
	if opts.Vise {
		mwbhAddCastIronVise(p, -w*0.5+0.20, topY, d*0.5-0.02)
	}
	if opts.Tools {
		if opts.Pegboard {
			mwbhAddHangingGarageTools(p, -d*0.5+0.048, topY+0.08, (1.88-topY)*0.68, rng)
		}
		// Desktop parts organizer tray & rolled blueprint.
		p.accent.addBox(0.18+rng.rangeF(-0.03, 0.03), topY+0.022, -0.08, 0.28, 0.044, 0.18)
		p.tools.addBox(0.18, topY+0.046, -0.08, 0.24, 0.008, 0.14)
		// Oil can & socket wrench on desktop.
		p.accent.addCylY(0.58+rng.rangeF(-0.02, 0.02), topY, topY+0.13, 0.08, 0.040, 0.032, 12)
		p.tools.addCylY(0.58, topY+0.13, topY+0.21, 0.08, 0.012, 0.004, 8)
		p.tools.addBoxRot(0.32, topY+0.010, 0.16, 0.24, 0.014, 0.024, 0, rng.rangeF(-0.25, 0.25), 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Traditional Roubo Oak Carpenter's Bench
// -----------------------------------------------------------------------------

func mwbhBuildCarpenter(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.90, 0.72, 0.86
	slabH := 0.095
	legW := 0.11
	legH := topY - slabH

	// Massive solid oak Roubo legs with mortised lower stretchers.
	lx := w*0.5 - 0.20
	lz := d*0.5 - 0.11
	for _, sx := range []float64{-lx, lx} {
		for _, sz := range []float64{-lz, lz} {
			p.frame.addBox(sx, legH*0.5, sz, legW, legH, legW)
		}
		p.frame.addBox(sx, 0.22, 0, legW*0.72, 0.085, d-0.22)
	}
	// Long front/back stretchers & slatted timber storage shelf.
	p.frame.addBox(0, 0.22, lz, lx*2-legW, 0.085, 0.055)
	p.frame.addBox(0, 0.22, -lz, lx*2-legW, 0.085, 0.055)
	for i := 0; i < 4; i++ {
		sz := -d*0.24 + float64(i)*0.16
		p.top.addBox(0, 0.272, sz, lx*2-0.08, 0.026, 0.12)
	}

	// Thick Roubo timber top slab + recessed rear sawdust / tool well.
	frontD := d * 0.78
	p.top.addBox(0, topY-slabH*0.5, d*0.5-frontD*0.5, w, slabH, frontD)
	// Rear tool well trough.
	wellD := d - frontD
	wellZ := -d*0.5 + wellD*0.5
	p.frame.addBox(0, topY-slabH+0.022, wellZ, w, 0.044, wellD)
	p.top.addBox(0, topY-slabH*0.5, -d*0.5+0.018, w, slabH, 0.036)
	for _, sx := range []float64{-w*0.5 + 0.018, w*0.5 - 0.018} {
		p.top.addBox(sx, topY-slabH*0.5, wellZ, 0.036, slabH, wellD)
	}

	// Row of rectangular bench dog hole markers along front edge.
	for i := 0; i < 6; i++ {
		dx := -0.68 + float64(i)*0.27
		p.pegboard.addBox(dx, topY+0.002, d*0.5-0.11, 0.026, 0.005, 0.026)
	}

	if opts.Vise {
		// Front-left wooden leg vise (thick oak chop + screw + turned handle).
		vx := -lx
		p.vise.addBox(vx, topY-0.28, d*0.5+0.035, 0.20, 0.56, 0.065)
		p.tools.addCylZ(vx, topY-0.18, d*0.5+0.05, d*0.5+0.13, 0.024, 0.024, 12)
		p.vise.addCylX(vx-0.16, vx+0.16, topY-0.18, d*0.5+0.11, 0.012, 0.012, 10)

		// Right-end wooden tail vise.
		p.vise.addBox(w*0.5+0.045, topY-slabH*0.55, d*0.5-0.14, 0.075, slabH*0.95, 0.24)
		p.tools.addCylX(w*0.5+0.06, w*0.5+0.15, topY-slabH*0.55, d*0.5-0.14, 0.020, 0.020, 10)
		p.vise.addCylZ(w*0.5+0.13, topY-slabH*0.55, d*0.5-0.27, d*0.5-0.01, 0.011, 0.011, 10)
	}

	if opts.Pegboard {
		// Timber tool rack backboard + overhead workshop pendant lamp.
		backZ := -d*0.5 + 0.025
		topH := 1.78
		for _, sx := range []float64{-lx, lx} {
			p.frame.addBox(sx, topY+(topH-topY)*0.5, backZ, 0.065, topH-topY, 0.055)
		}
		p.pegboard.addBox(0, topY+0.42, backZ+0.018, w-0.24, 0.62, 0.026)
		// Horizontal chisel rack rail.
		p.frame.addBox(0, topY+0.34, backZ+0.055, w-0.40, 0.035, 0.065)
		// Overhead wood beam + warm workshop shade lamp.
		p.frame.addBox(0, topH-0.03, backZ+0.18, w-0.16, 0.05, 0.36)
		p.accent.addCylY(0, topH-0.14, topH-0.04, backZ+0.30, 0.14, 0.055, mwbhCylSegs)
		p.light.addCylY(0, topH-0.16, topH-0.11, backZ+0.30, 0.045, 0.045, 12)
	}

	if opts.Tools {
		// Hand plane resting on desktop.
		px := 0.10 + rng.rangeF(-0.04, 0.04)
		pz := 0.04 + rng.rangeF(-0.03, 0.03)
		yaw := rng.rangeF(-0.18, 0.18)
		p.tools.addBoxRot(px, topY+0.020, pz, 0.26, 0.040, 0.068, 0, yaw, 0)
		p.vise.addBoxRot(px-0.08, topY+0.070, pz, 0.038, 0.095, 0.026, 0, yaw, -0.25)
		p.vise.addCylY(px+0.09, topY+0.040, topY+0.085, pz, 0.018, 0.022, 10)
		p.tools.addBoxRot(px-0.01, topY+0.075, pz, 0.055, 0.11, 0.008, 0, yaw, -0.55)

		// Wooden joiner's mallet.
		mx := -0.34 + rng.rangeF(-0.03, 0.03)
		p.vise.addBoxRot(mx, topY+0.042, -0.05, 0.14, 0.084, 0.075, 0, 0.22, 0)
		p.top.addBoxRot(mx+0.14, topY+0.020, -0.08, 0.26, 0.024, 0.032, 0, 0.22, 0)

		// Steel framing square.
		p.tools.addBox(0.54, topY+0.004, 0.05, 0.34, 0.006, 0.035)
		p.tools.addBox(0.69, topY+0.004, -0.08, 0.035, 0.006, 0.26)

		// Chisels standing in rack if pegboard enabled.
		if opts.Pegboard {
			for i := 0; i < 5; i++ {
				cx := -0.35 + float64(i)*0.11
				p.vise.addCylY(cx, topY+0.36, topY+0.47, -d*0.5+0.08, 0.014, 0.016, 10)
				p.tools.addBox(cx, topY+0.27, -d*0.5+0.08, 0.016, 0.14, 0.006)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Survival / FPS Weapon-Crafting Station
// -----------------------------------------------------------------------------

func mwbhBuildWeapon(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.85, 0.78, 0.89
	topThick := 0.055
	legH := topY - topThick

	// Heavy angle-iron industrial frame.
	for _, sx := range []float64{-w*0.5 + 0.05, w*0.5 - 0.05} {
		for _, sz := range []float64{-d*0.5 + 0.05, d*0.5 - 0.05} {
			p.frame.addBox(sx, legH*0.5, sz, 0.06, legH, 0.06)
		}
		p.frame.addBox(sx, 0.20, 0, 0.04, 0.045, d-0.10)
	}
	p.frame.addBox(0, 0.20, -d*0.5+0.05, w-0.10, 0.045, 0.04)
	p.frame.addBox(0, 0.20, d*0.5-0.05, w-0.10, 0.045, 0.04)
	// Lower grated shelf.
	p.pegboard.addBox(0, 0.23, 0, w-0.14, 0.025, d-0.14)

	// Reinforced worktop + protective front lip.
	p.top.addBox(0, topY-topThick*0.5, 0, w, topThick, d)
	p.frame.addBox(0, topY-topThick*0.5, d*0.5+0.006, w+0.01, topThick+0.01, 0.012)

	// Tactical cleaning/blueprint mat on center deck.
	p.accent.addBox(0.08, topY+0.005, 0.04, 0.88, 0.009, 0.44)

	// Two military ammo cans + rugged toolbox on lower shelf.
	for i := 0; i < 2; i++ {
		ax := -0.58 + float64(i)*0.22
		yaw := rng.rangeF(-0.10, 0.10)
		p.accent.addBoxRot(ax, 0.37, 0.02, 0.16, 0.24, 0.30, 0, yaw, 0)
		p.frame.addBoxRot(ax, 0.50, 0.02, 0.17, 0.028, 0.31, 0, yaw, 0)
		p.tools.addBoxRot(ax, 0.525, 0.02, 0.02, 0.022, 0.12, 0, yaw, 0)
	}
	// Heavy metal toolbox on right lower shelf.
	p.frame.addBox(0.42, 0.38, 0.0, 0.52, 0.26, 0.28)
	p.tools.addBox(0.42, 0.52, 0.0, 0.20, 0.025, 0.03)
	p.tools.addBox(0.28, 0.42, 0.145, 0.035, 0.055, 0.016)
	p.tools.addBox(0.56, 0.42, 0.145, 0.035, 0.055, 0.016)

	if opts.Pegboard {
		mwbhAddPegboardBackpanel(p, w, topY, -d*0.5+0.025, 1.92, true)
		// Rifle mounting hooks on pegboard.
		for _, hx := range []float64{-0.38, 0.24} {
			p.tools.addCylZ(hx, topY+0.44, -d*0.5+0.04, -d*0.5+0.13, 0.007, 0.007, 8)
			p.tools.addCylY(hx, topY+0.44, topY+0.48, -d*0.5+0.125, 0.007, 0.007, 8)
		}
	}
	if opts.Vise {
		mwbhAddCastIronVise(p, -w*0.5+0.22, topY, d*0.5-0.02)
	}
	if opts.Tools {
		// Stylized rifle silhouette mounted on pegboard if present.
		if opts.Pegboard {
			rz := -d*0.5 + 0.095
			ry := topY + 0.49
			p.frame.addBox(-0.08, ry, rz, 0.44, 0.068, 0.042) // receiver
			p.frame.addBox(-0.42, ry-0.01, rz, 0.26, 0.088, 0.038)
			p.tools.addCylX(0.14, 0.56, ry+0.01, rz, 0.014, 0.012, 10) // barrel
			p.frame.addBox(0.24, ry+0.005, rz, 0.24, 0.048, 0.044)     // handguard
			p.tools.addBox(-0.06, ry+0.065, rz, 0.18, 0.034, 0.034)    // optic scope
			p.frame.addBoxRot(0.02, ry-0.09, rz, 0.055, 0.15, 0.028, 0, 0, 0.18)
		}
		// Desktop receiver assembly & spare magazines on blueprint mat.
		p.frame.addBoxRot(0.08, topY+0.035, 0.05, 0.46, 0.048, 0.055, 0, rng.rangeF(-0.08, 0.08), 0)
		p.tools.addCylX(0.30, 0.58, topY+0.035, 0.05, 0.012, 0.012, 10)
		for i := 0; i < 2; i++ {
			p.frame.addBoxRot(-0.22+float64(i)*0.075, topY+0.022, 0.16, 0.045, 0.026, 0.12, 0, 0.15, 0)
		}
		// Precision wrench & solvent bottle.
		p.tools.addBoxRot(0.56, topY+0.010, -0.14, 0.22, 0.012, 0.024, 0, 0.35, 0)
		p.accent.addCylY(0.72, topY, topY+0.11, -0.15, 0.028, 0.026, 10)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Electronics Soldering & ESD Lab Workbench
// -----------------------------------------------------------------------------

func mwbhBuildElectronics(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.68, 0.78, 0.84
	topThick := 0.042
	legH := topY - topThick

	// Cantilevered steel lab legs + rear crossbeam.
	for _, sx := range []float64{-w*0.5 + 0.07, w*0.5 - 0.07} {
		p.frame.addBox(sx, 0.025, 0, 0.06, 0.05, d-0.08)          // floor foot rail
		p.frame.addBox(sx, legH*0.5, -d*0.24, 0.055, legH, 0.075) // main upright
		p.frame.addBox(sx, legH-0.03, 0.04, 0.05, 0.055, d-0.12)  // top support arm
	}
	p.frame.addBox(0, 0.24, -d*0.24, w-0.14, 0.05, 0.04)

	// Lab benchtop + blue/green ESD anti-static work mat.
	p.top.addBox(0, topY-topThick*0.5, 0, w, topThick, d)
	p.accent.addBox(0, topY+0.004, 0.08, w*0.68, 0.008, d*0.54)
	// Under-desk shallow parts drawer on left.
	p.frame.addBox(-w*0.28, topY-topThick-0.075, 0.08, 0.52, 0.11, 0.44)
	p.tools.addBox(-w*0.28, topY-topThick-0.075, 0.31, 0.22, 0.016, 0.018)

	// Upper instrument shelf riser (always present on electronics bench, extended if pegboard=true).
	riserY := topY + 0.36
	riserZ := -d*0.5 + 0.18
	for _, sx := range []float64{-w*0.5 + 0.06, w*0.5 - 0.06} {
		p.frame.addBox(sx, topY+0.18, riserZ, 0.04, 0.36, 0.04)
	}
	p.top.addBox(0, riserY, riserZ, w-0.06, 0.032, 0.32)

	// Oscilloscope & DC power supply on instrument riser.
	oscX := -0.34
	p.frame.addBox(oscX, riserY+0.125, riserZ, 0.36, 0.22, 0.22)
	p.light.addBox(oscX-0.055, riserY+0.135, riserZ+0.113, 0.17, 0.13, 0.008) // glowing CRT/LCD screen
	for i := 0; i < 3; i++ {
		p.tools.addCylZ(oscX+0.10, riserY+0.08+float64(i)*0.05, riserZ+0.11, riserZ+0.135, 0.014, 0.012, 10)
	}
	// DC power supply unit.
	psuX := 0.24
	p.frame.addBox(psuX, riserY+0.105, riserZ, 0.28, 0.18, 0.24)
	p.light.addBox(psuX, riserY+0.14, riserZ+0.122, 0.18, 0.045, 0.008) // digital readout
	p.tools.addCylZ(psuX-0.06, riserY+0.065, riserZ+0.12, riserZ+0.145, 0.012, 0.012, 8)
	p.tools.addCylZ(psuX+0.06, riserY+0.065, riserZ+0.12, riserZ+0.145, 0.012, 0.012, 8)

	if opts.Pegboard {
		// Rear power strip bar + overhead LED task light gantry.
		topH := 1.74
		backZ := -d*0.5 + 0.04
		for _, sx := range []float64{-w*0.5 + 0.06, w*0.5 - 0.06} {
			p.frame.addBox(sx, riserY+(topH-riserY)*0.5, backZ, 0.042, topH-riserY, 0.042)
			p.frame.addBox(sx, topH-0.02, backZ+0.18, 0.038, 0.036, 0.36)
		}
		p.pegboard.addBox(0, topY+0.18, backZ+0.02, w-0.14, 0.30, 0.024)
		p.frame.addBox(0, topH-0.04, backZ+0.32, w-0.20, 0.034, 0.12)
		p.light.addBox(0, topH-0.06, backZ+0.32, w-0.28, 0.012, 0.08)
	}

	if opts.Vise {
		// Precision PCB panavise clamp on front-left of ESD mat.
		vx := -0.58
		vz := 0.14
		p.vise.addCylY(vx, topY, topY+0.035, vz, 0.055, 0.042, 12)
		p.tools.addCylY(vx, topY+0.035, topY+0.11, vz, 0.014, 0.014, 10)
		p.vise.addBox(vx, topY+0.12, vz, 0.16, 0.022, 0.032)
		p.vise.addBox(vx-0.065, topY+0.155, vz, 0.022, 0.055, 0.035)
		p.vise.addBox(vx+0.065, topY+0.155, vz, 0.022, 0.055, 0.035)
	}

	if opts.Tools {
		// Row of tilted component bins under the riser shelf.
		for i := 0; i < 6; i++ {
			bx := -0.52 + float64(i)*0.16
			p.accent.addBox(bx, topY+0.055, -0.18, 0.13, 0.095, 0.14)
		}
		// Soldering station + angled iron stand on right side.
		sx := 0.56 + rng.rangeF(-0.02, 0.02)
		p.frame.addBox(sx, topY+0.048, 0.06, 0.14, 0.092, 0.16)
		p.light.addBox(sx, topY+0.062, 0.143, 0.075, 0.032, 0.006)
		p.tools.addBoxRot(sx+0.11, topY+0.095, 0.08, 0.018, 0.19, 0.018, 0.35, 0, -0.25)

		// Articulated magnifying lamp on right rear corner.
		p.frame.addBox(w*0.5-0.14, topY+0.18, -0.08, 0.024, 0.34, 0.024)
		p.frame.addBoxRot(w*0.5-0.28, topY+0.39, 0.02, 0.30, 0.024, 0.024, 0, -0.35, 0.35)
		p.frame.addCylY(w*0.5-0.40, topY+0.42, topY+0.46, 0.08, 0.095, 0.090, mwbhCylSegs)
		p.light.addCylY(w*0.5-0.40, topY+0.408, topY+0.422, 0.08, 0.078, 0.078, mwbhCylSegs)

		// PCB board in progress on ESD mat + solder wire spool.
		p.accent.addBoxRot(0.02, topY+0.014, 0.10, 0.20, 0.008, 0.14, 0, rng.rangeF(-0.12, 0.12), 0)
		p.tools.addCylY(0.32, topY+0.008, topY+0.075, 0.16, 0.032, 0.032, 12)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Weathered Medieval Alchemist's Crafting Table
// -----------------------------------------------------------------------------

func mwbhBuildAlchemist(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.65, 0.76, 0.85
	plankH := 0.065
	legH := topY - plankH

	// Heavy medieval trestle legs with bottom skids and pegged stretcher.
	lx := w*0.5 - 0.24
	for _, sx := range []float64{-lx, lx} {
		p.frame.addBox(sx, 0.045, 0, 0.10, 0.09, d-0.10)       // floor skid
		p.frame.addBox(sx, legH*0.5, 0, 0.11, legH-0.06, 0.14) // central trestle post
		// Diagonal knee braces.
		p.frame.addBoxRot(sx, legH*0.62, 0.18, 0.065, 0.34, 0.065, 0.55, 0, 0)
		p.frame.addBoxRot(sx, legH*0.62, -0.18, 0.065, 0.34, 0.065, -0.55, 0, 0)
	}
	p.frame.addBox(0, 0.26, 0, w-0.22, 0.085, 0.075) // long through-tenon stretcher

	// Planked rustic tabletop (4 thick planks with slight seam relief).
	plankD := (d - 0.02) / 4.0
	for i := 0; i < 4; i++ {
		pz := -d*0.5 + 0.01 + (float64(i)+0.5)*plankD
		p.top.addBox(0, topY-plankH*0.5, pz, w, plankH, plankD-0.008)
	}

	if opts.Pegboard {
		// Stepped wooden apothecary shelf hutch + glowing lantern/candles.
		backZ := -d*0.5 + 0.11
		hutchH := 0.78
		p.pegboard.addBox(0, topY+hutchH*0.5, -d*0.5+0.02, w-0.08, hutchH, 0.032)
		for _, sx := range []float64{-w*0.5 + 0.06, -0.25, 0.25, w*0.5 - 0.06} {
			p.frame.addBox(sx, topY+hutchH*0.5, backZ, 0.036, hutchH, 0.20)
		}
		for _, sy := range []float64{topY + 0.28, topY + 0.54, topY + hutchH} {
			p.top.addBox(0, sy, backZ, w-0.06, 0.032, 0.22)
		}
		// Hanging iron lantern bracket + warm candle glow.
		p.vise.addBox(w*0.5-0.10, topY+hutchH+0.14, backZ+0.08, 0.03, 0.28, 0.03)
		p.vise.addBox(w*0.5-0.10, topY+hutchH+0.26, backZ+0.20, 0.03, 0.03, 0.26)
		p.light.addCylY(w*0.5-0.10, topY+hutchH+0.08, topY+hutchH+0.21, backZ+0.30, 0.055, 0.048, 10)
		p.vise.addCylY(w*0.5-0.10, topY+hutchH+0.21, topY+hutchH+0.25, backZ+0.30, 0.068, 0.015, 10)
	}

	if opts.Vise {
		// Rustic iron-and-wood herb press / screw clamp on front-left.
		vx := -w*0.5 + 0.18
		vz := d*0.5 - 0.14
		p.vise.addBox(vx, topY+0.025, vz, 0.18, 0.05, 0.18)
		p.vise.addBox(vx-0.075, topY+0.14, vz, 0.028, 0.22, 0.045)
		p.vise.addBox(vx+0.075, topY+0.14, vz, 0.028, 0.22, 0.045)
		p.vise.addBox(vx, topY+0.24, vz, 0.18, 0.036, 0.05)
		p.tools.addCylY(vx, topY+0.08, topY+0.31, vz, 0.016, 0.016, 10)
		p.tools.addCylX(vx-0.11, vx+0.11, topY+0.30, vz, 0.009, 0.009, 8)
		p.top.addCylY(vx, topY+0.065, topY+0.095, vz, 0.055, 0.055, 12)
	}

	if opts.Tools {
		// Stone mortar & angled pestle.
		mx := -0.24 + rng.rangeF(-0.03, 0.03)
		mz := 0.12 + rng.rangeF(-0.03, 0.03)
		p.vise.addCylY(mx, topY, topY+0.10, mz, 0.058, 0.082, mwbhCylSegs)
		p.tools.addBoxRot(mx+0.02, topY+0.12, mz, 0.024, 0.16, 0.024, 0.2, 0.3, -0.45)

		// Unrolled parchment scroll with wooden scroll rods.
		scX := 0.12 + rng.rangeF(-0.03, 0.03)
		scZ := 0.14 + rng.rangeF(-0.02, 0.02)
		scYaw := rng.rangeF(-0.14, 0.14)
		p.accent.addBoxRot(scX, topY+0.006, scZ, 0.32, 0.008, 0.22, 0, scYaw, 0)
		p.frame.addCylZ(scX-0.16, topY+0.018, scZ-0.13, scZ+0.13, 0.016, 0.016, 10)
		p.frame.addCylZ(scX+0.16, topY+0.018, scZ-0.13, scZ+0.13, 0.016, 0.016, 10)

		// Clustered alchemical glass flasks (with glowing potion cores).
		flaskPos := [][3]float64{
			{0.46, 0.04, 0.11},
			{0.58, 0.12, 0.09},
			{0.52, -0.06, 0.13},
		}
		for i, fp := range flaskPos {
			fx := fp[0] + rng.rangeF(-0.015, 0.015)
			fz := fp[1] + rng.rangeF(-0.015, 0.015)
			fh := fp[2]
			p.light.addCylY(fx, topY, topY+fh*0.55, fz, 0.044, 0.036, 12)
			p.accent.addCylY(fx, topY+fh*0.55, topY+fh, fz, 0.032, 0.015, 12)
			p.frame.addCylY(fx, topY+fh, topY+fh+0.022, fz, 0.016, 0.018, 8)
			if opts.Pegboard && i < 2 {
				// Extra small vials on apothecary shelf.
				vx := -0.45 + float64(i)*0.12
				p.light.addCylY(vx, topY+0.30, topY+0.38, -d*0.5+0.12, 0.024, 0.018, 10)
				p.accent.addCylY(vx+0.80, topY+0.56, topY+0.64, -d*0.5+0.12, 0.022, 0.022, 10)
			}
		}

		// Open grimoire book on left-center.
		p.frame.addBoxRot(-0.02, topY+0.016, -0.10, 0.24, 0.024, 0.17, 0, -0.18, 0)
		p.accent.addBoxRot(-0.02, topY+0.030, -0.10, 0.22, 0.010, 0.15, 0, -0.18, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: Sci-Fi Cyber-Fabricator Workbench
// -----------------------------------------------------------------------------

func mwbhBuildSciFi(opts mwbhOptions, rng *mwbhRNG, p *mwbhParts) {
	w, d, topY := 1.92, 0.84, 0.88
	topThick := 0.068
	legH := topY - topThick

	// Angled sci-fi pedestal legs + central power core module.
	for _, sx := range []float64{-w*0.5 + 0.14, w*0.5 - 0.14} {
		p.frame.addBox(sx, 0.04, 0, 0.22, 0.08, d-0.06)
		p.frame.addBox(sx, legH*0.5, -0.04, 0.14, legH, d-0.22)
		p.light.addBox(sx, legH*0.5, d*0.5-0.14, 0.03, legH*0.65, 0.02)
	}
	// Recessed under-bench reactor/power core box.
	p.frame.addBox(0, 0.28, -0.10, 0.72, 0.42, 0.46)
	p.light.addBox(0, 0.30, 0.135, 0.48, 0.055, 0.014)

	// Sleek composite worktop + glowing front energy rail.
	p.top.addBox(0, topY-topThick*0.5, 0, w, topThick, d)
	p.light.addBox(0, topY-topThick*0.5, d*0.5+0.008, w-0.12, 0.018, 0.016)
	// Recessed fabrication pad on center deck.
	p.pegboard.addBox(-0.04, topY+0.005, 0.04, 0.86, 0.010, 0.48)
	p.light.addBox(-0.04, topY+0.007, 0.285, 0.84, 0.008, 0.012)
	p.light.addBox(-0.04, topY+0.007, -0.205, 0.84, 0.008, 0.012)

	if opts.Pegboard {
		// Cantilevered cyber-gantry backpanel + plasma light bar + status strips.
		backZ := -d*0.5 + 0.06
		topH := 1.94
		for _, sx := range []float64{-w*0.5 + 0.12, w*0.5 - 0.12} {
			p.frame.addBox(sx, topY+(topH-topY)*0.5, backZ, 0.08, topH-topY, 0.09)
			p.frame.addBox(sx, topH-0.035, backZ+0.20, 0.07, 0.06, 0.42)
		}
		p.pegboard.addBox(0, topY+0.48, backZ+0.02, w-0.30, 0.72, 0.038)
		// Glowing diagnostic horizontal telemetry bars.
		p.light.addBox(-0.34, topY+0.64, backZ+0.044, 0.56, 0.022, 0.012)
		p.accent.addBox(0.36, topY+0.64, backZ+0.044, 0.42, 0.022, 0.012)
		// Overhead plasma light bar.
		p.frame.addBox(0, topH-0.04, backZ+0.36, w-0.28, 0.048, 0.16)
		p.light.addBox(0, topH-0.07, backZ+0.36, w-0.36, 0.016, 0.09)
	}

	if opts.Vise {
		// Pneumatic magnetic clamping vise on front-left.
		vx := -w*0.5 + 0.22
		vz := d*0.5 - 0.14
		p.vise.addBox(vx, topY+0.025, vz, 0.22, 0.045, 0.14)
		p.vise.addBox(vx-0.07, topY+0.085, vz, 0.038, 0.085, 0.11)
		p.vise.addBox(vx+0.07, topY+0.085, vz, 0.038, 0.085, 0.11)
		p.tools.addCylX(vx-0.11, vx+0.11, topY+0.055, vz, 0.012, 0.012, 10)
		p.light.addBox(vx, topY+0.052, vz+0.072, 0.10, 0.012, 0.008)
	}

	if opts.Tools {
		// Articulated robotic assembly arm mounted on rear-right corner.
		ax := w*0.5 - 0.28
		az := -0.14
		p.frame.addCylY(ax, topY, topY+0.09, az, 0.085, 0.075, mwbhCylSegs)
		p.tools.addCylY(ax, topY+0.09, topY+0.15, az, 0.055, 0.055, 12)
		// Lower arm boom angled up-left.
		p.frame.addBoxRot(ax-0.11, topY+0.29, az+0.03, 0.068, 0.34, 0.068, 0.12, 0, 0.48)
		// Elbow servo joint.
		p.tools.addCylZ(ax-0.20, topY+0.44, az-0.01, az+0.09, 0.042, 0.042, 12)
		// Upper arm boom angled down toward fabrication pad.
		p.frame.addBoxRot(ax-0.36, topY+0.39, az+0.12, 0.36, 0.052, 0.052, 0, -0.32, 0.28)
		// Precision emitter/laser head.
		p.tools.addCylY(ax-0.52, topY+0.27, topY+0.35, az+0.19, 0.022, 0.036, 10)
		p.light.addCylY(ax-0.52, topY+0.24, topY+0.27, az+0.19, 0.012, 0.020, 10)

		// Holographic blueprint projector + glowing floating blueprint prism over center pad.
		hx := -0.06 + rng.rangeF(-0.02, 0.02)
		hz := 0.04 + rng.rangeF(-0.02, 0.02)
		p.frame.addCylY(hx, topY+0.01, topY+0.045, hz, 0.075, 0.060, 12)
		p.light.addCylY(hx, topY+0.045, topY+0.058, hz, 0.048, 0.048, 12)
		// Floating wireframe-like holographic blueprint slab + geometric target.
		p.accent.addBoxRot(hx, topY+0.23, hz, 0.38, 0.22, 0.012, -0.18, rng.rangeF(-0.12, 0.12), 0)
		p.light.addBoxRot(hx, topY+0.23, hz+0.014, 0.24, 0.014, 0.014, -0.18, 0, 0)

		// Modular energy cells docked on right front corner.
		for i := 0; i < 2; i++ {
			ex := 0.62 + float64(i)*0.11
			p.frame.addCylY(ex, topY, topY+0.14, 0.22, 0.032, 0.032, 12)
			p.light.addCylY(ex, topY+0.04, topY+0.10, 0.22, 0.034, 0.034, 12)
		}
	}
}

// -----------------------------------------------------------------------------
// Build, Ground, Scale & Export GLB
// -----------------------------------------------------------------------------

func mwbhBuild(opts mwbhOptions) (*scenemodel.Built, mwbhReport, error) {
	if !mwbhValidPreset(opts.Preset) {
		return nil, mwbhReport{}, fmt.Errorf("gen mesh workbench: unsupported style %q", opts.Preset)
	}
	if opts.Finish != "" && !mwbhValidFinish(opts.Finish) {
		return nil, mwbhReport{}, fmt.Errorf("gen mesh workbench: unsupported finish %q", opts.Finish)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale < mwbhMinScale || opts.Scale > mwbhMaxScale {
		return nil, mwbhReport{}, fmt.Errorf("gen mesh workbench: scale must be in [%v, %v], got %v", mwbhMinScale, mwbhMaxScale, opts.Scale)
	}

	finish := mwbhResolveFinish(opts.Preset, opts.Finish)
	pal := mwbhPaletteForFinish(finish)
	rng := mwbhNewRNG(opts.Seed)
	p := mwbhNewParts()

	switch opts.Preset {
	case "garage":
		mwbhBuildGarage(opts, rng, p)
	case "carpenter":
		mwbhBuildCarpenter(opts, rng, p)
	case "weapon":
		mwbhBuildWeapon(opts, rng, p)
	case "electronics":
		mwbhBuildElectronics(opts, rng, p)
	case "alchemist":
		mwbhBuildAlchemist(opts, rng, p)
	case "scifi":
		mwbhBuildSciFi(opts, rng, p)
	}

	type mwbhEntry struct {
		sub  *mwbhMesh
		name string
		spec mwbhMatSpec
	}
	entries := []mwbhEntry{
		{sub: p.top, name: "workbench_top", spec: pal.top},
		{sub: p.frame, name: "workbench_frame", spec: pal.frame},
		{sub: p.pegboard, name: "workbench_pegboard", spec: pal.pegboard},
		{sub: p.vise, name: "workbench_vise", spec: pal.vise},
		{sub: p.tools, name: "workbench_tools", spec: pal.tools},
		{sub: p.light, name: "workbench_light", spec: pal.light},
		{sub: p.accent, name: "workbench_accent", spec: pal.accent},
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.Scale)
	yOff := float32(minY)
	for _, e := range entries {
		for i := range e.sub.positions {
			v := e.sub.positions[i]
			e.sub.positions[i] = math3d.Vec3{
				X: v.X * sc,
				Y: (v.Y - yOff) * sc,
				Z: v.Z * sc,
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: e.spec.emissive[0],
				Y: e.spec.emissive[1],
				Z: e.spec.emissive[2],
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("workbench")
	if err := root.AddChild(node); err != nil {
		return nil, mwbhReport{}, fmt.Errorf("gen mesh workbench: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"workbench": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "workbench",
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

	rep := mwbhReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Pegboard:  opts.Pegboard,
		Vise:      opts.Vise,
		Tools:     opts.Tools,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwbhCleanVec3(bMin),
		BoundsMax: mwbhCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwbhCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mwbhWriteGLB(outPath string, opts mwbhOptions) (mwbhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwbhReport{}, errors.New("gen mesh workbench: output path is required")
	}

	built, rep, err := mwbhBuild(opts)
	if err != nil {
		return mwbhReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwbhReport{}, fmt.Errorf("gen mesh workbench: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwbhReport{}, fmt.Errorf("gen mesh workbench: mkdir: %w", err)
	}
	if err := mwbhWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwbhReport{}, fmt.Errorf("gen mesh workbench: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwbhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshworkbench-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
