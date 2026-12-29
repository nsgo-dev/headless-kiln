package meshfr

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshfridgeCommand = &clikit.Command{
	Name:    "meshfridge",
	Summary: "Generate procedural refrigerator and beverage cooler GLBs (retro, modern, store, commercial, mini, abandoned)",
	Define:  mfrgFridgeDefine,
}

const (
	mfrgDefaultPreset = "retro"
	mfrgDefaultScale  = 1.0
	mfrgDefaultSeed   = int64(1)
)

type mfrgOptions struct {
	Preset string
	Color  string
	Scale  float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mfrgReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Color       string     `json:"color"`
	Scale       float64    `json:"scale"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfrgFridgeResult struct {
	clikit.Result
	mfrgReport
}

func mfrgFridgeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfrgDefaultPreset, "refrigerator `style`: retro, modern, store, commercial, mini, or abandoned")
	fs.Float64Var(&scale, "scale", mfrgDefaultScale, "uniform scale `factor` (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: swing door open to reveal interior shelves and stocked drinks/food")
	fs.BoolVar(&lit, "lit", true, "include interior lighting, backlit marquee, or digital display glow")
	fs.StringVar(&color, "color", "", "exterior finish `color`: steel, mint, red, cream, black, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mfrgDefaultSeed, "deterministic PRNG `seed` for stocked items and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fridge needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "retro", "modern", "store", "commercial", "mini", "abandoned":
		default:
			return clikit.Usagef("-style must be retro, modern, store, commercial, mini, or abandoned, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "steel", "mint", "red", "cream", "black", "rusted":
		default:
			return clikit.Usagef("-color must be steel, mint, red, cream, black, or rusted, got %q", color)
		}

		opts := mfrgOptions{
			Preset: preset,
			Color:  color,
			Scale:  scale,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mfrgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrgFridgeResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfridge"},
			mfrgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mfrgRNG struct {
	state uint64
}

func mfrgNewRNG(seed int64) *mfrgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mfrgRNG{state: s}
}

func (r *mfrgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mfrgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *mfrgRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Geometry accumulator
// -----------------------------------------------------------------------------

type mfrgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfrgBuilders struct {
	body      *mfrgSubmesh
	chrome    *mfrgSubmesh
	dark      *mfrgSubmesh
	interior  *mfrgSubmesh
	glass     *mfrgSubmesh
	itemsRed  *mfrgSubmesh
	itemsCool *mfrgSubmesh
	itemsWarm *mfrgSubmesh
	light     *mfrgSubmesh
}

func mfrgNewBuilders() *mfrgBuilders {
	return &mfrgBuilders{
		body:      &mfrgSubmesh{},
		chrome:    &mfrgSubmesh{},
		dark:      &mfrgSubmesh{},
		interior:  &mfrgSubmesh{},
		glass:     &mfrgSubmesh{},
		itemsRed:  &mfrgSubmesh{},
		itemsCool: &mfrgSubmesh{},
		itemsWarm: &mfrgSubmesh{},
		light:     &mfrgSubmesh{},
	}
}

func (b *mfrgBuilders) all() []*mfrgSubmesh {
	return []*mfrgSubmesh{
		b.body, b.chrome, b.dark, b.interior, b.glass,
		b.itemsRed, b.itemsCool, b.itemsWarm, b.light,
	}
}

func (b *mfrgBuilders) pickItem(rng *mfrgRNG) *mfrgSubmesh {
	switch rng.intN(3) {
	case 0:
		return b.itemsRed
	case 1:
		return b.itemsCool
	default:
		return b.itemsWarm
	}
}

func (s *mfrgSubmesh) addVert(p [3]float64, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mfrgSubmesh) addQuad(a, b, c, d [3]float64, n [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	ia := s.addVert(a, n, uvA)
	ib := s.addVert(b, n, uvB)
	ic := s.addVert(c, n, uvC)
	id := s.addVert(d, n, uvD)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mfrgSubmesh) addTri(a, b, c [3]float64, n [3]float64, uvA, uvB, uvC [2]float64) {
	ia := s.addVert(a, n, uvA)
	ib := s.addVert(b, n, uvB)
	ic := s.addVert(c, n, uvC)
	s.indices = append(s.indices, ia, ib, ic)
}

func mfrgNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mfrgCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfrgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfrgRotY(p [3]float64, pivot [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	dx := p[0] - pivot[0]
	dz := p[2] - pivot[2]
	return [3]float64{
		pivot[0] + dx*ca + dz*sa,
		p[1],
		pivot[2] - dx*sa + dz*ca,
	}
}

func mfrgRotDirY(v [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return v
	}
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return [3]float64{
		v[0]*ca + v[2]*sa,
		v[1],
		-v[0]*sa + v[2]*ca,
	}
}

func mfrgRotEuler(p [3]float64, center [3]float64, pitchX, yawY, rollZ float64) [3]float64 {
	x := p[0] - center[0]
	y := p[1] - center[1]
	z := p[2] - center[2]

	// Roll around Z
	if math.Abs(rollZ) > 1e-12 {
		c, s := math.Cos(rollZ), math.Sin(rollZ)
		x, y = x*c-y*s, x*s+y*c
	}
	// Pitch around X
	if math.Abs(pitchX) > 1e-12 {
		c, s := math.Cos(pitchX), math.Sin(pitchX)
		y, z = y*c-z*s, y*s+z*c
	}
	// Yaw around Y
	if math.Abs(yawY) > 1e-12 {
		c, s := math.Cos(yawY), math.Sin(yawY)
		x, z = x*c+z*s, -x*s+z*c
	}
	return [3]float64{center[0] + x, center[1] + y, center[2] + z}
}

// addBox appends an axis-aligned box [x0..x1] x [y0..y1] x [z0..z1].
func (s *mfrgSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	u0, v0 := [2]float64{0, 0}, [2]float64{1, 0}
	u1, v1 := [2]float64{1, 1}, [2]float64{0, 1}
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, u0, v0, u1, v1)
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, u0, v0, u1, v1)
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, u0, v0, u1, v1)
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, u0, v0, u1, v1)
	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, u0, v0, u1, v1)
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, u0, v0, u1, v1)
}

// addHingedBox appends a box rotated around a vertical hinge pivot by angleY (radians) and optional door sag rollZ.
func (s *mfrgSubmesh) addHingedBox(x0, y0, z0, x1, y1, z1 float64, pivot [3]float64, angleY, sagRollZ float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		if math.Abs(sagRollZ) > 1e-12 {
			p = mfrgRotEuler(p, pivot, 0, 0, sagRollZ)
		}
		return mfrgRotY(p, pivot, angleY)
	}
	nf := func(n [3]float64) [3]float64 {
		if math.Abs(sagRollZ) > 1e-12 {
			n = mfrgRotEuler(n, [3]float64{}, 0, 0, sagRollZ)
		}
		return mfrgNorm3(mfrgRotDirY(n, angleY))
	}
	u0, v0 := [2]float64{0, 0}, [2]float64{1, 0}
	u1, v1 := [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(xf([3]float64{x0, y0, z1}), xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x0, y1, z1}), nf([3]float64{0, 0, 1}), u0, v0, u1, v1)
	s.addQuad(xf([3]float64{x1, y0, z0}), xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y1, z0}), xf([3]float64{x1, y1, z0}), nf([3]float64{0, 0, -1}), u0, v0, u1, v1)
	s.addQuad(xf([3]float64{x1, y0, z1}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y1, z0}), xf([3]float64{x1, y1, z1}), nf([3]float64{1, 0, 0}), u0, v0, u1, v1)
	s.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x0, y0, z1}), xf([3]float64{x0, y1, z1}), xf([3]float64{x0, y1, z0}), nf([3]float64{-1, 0, 0}), u0, v0, u1, v1)
	s.addQuad(xf([3]float64{x0, y1, z1}), xf([3]float64{x1, y1, z1}), xf([3]float64{x1, y1, z0}), xf([3]float64{x0, y1, z0}), nf([3]float64{0, 1, 0}), u0, v0, u1, v1)
	s.addQuad(xf([3]float64{x0, y0, z0}), xf([3]float64{x1, y0, z0}), xf([3]float64{x1, y0, z1}), xf([3]float64{x0, y0, z1}), nf([3]float64{0, -1, 0}), u0, v0, u1, v1)
}

// addTiltedBox appends a box centered at (cx, cy, cz) with size (sx, sy, sz) and Euler rotation.
func (s *mfrgSubmesh) addTiltedBox(cx, cy, cz, sx, sy, sz, pitchX, yawY, rollZ float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := [3]float64{cx, cy, cz}
	xf := func(dx, dy, dz float64) [3]float64 {
		return mfrgRotEuler([3]float64{cx + dx, cy + dy, cz + dz}, center, pitchX, yawY, rollZ)
	}
	nf := func(nx, ny, nz float64) [3]float64 {
		return mfrgNorm3(mfrgRotEuler([3]float64{nx, ny, nz}, [3]float64{}, pitchX, yawY, rollZ))
	}
	u0, v0 := [2]float64{0, 0}, [2]float64{1, 0}
	u1, v1 := [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), u0, v0, u1, v1)
	s.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), u0, v0, u1, v1)
	s.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), u0, v0, u1, v1)
	s.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), u0, v0, u1, v1)
	s.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), u0, v0, u1, v1)
	s.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), u0, v0, u1, v1)
}

// addRoundedTopBox builds an iconic 1950s rounded-shoulder box extruded along Z from z0 to z1,
// optionally rotated around a vertical hinge pivot.
func (s *mfrgSubmesh) addRoundedTopBox(x0, y0, z0, x1, y1, z1, radius float64, segs int, pivot [3]float64, angleY, sagRollZ float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w := x1 - x0
	h := y1 - y0
	r := math.Min(radius, math.Min(w*0.42, h*0.35))
	if r < 1e-4 || segs < 2 {
		s.addHingedBox(x0, y0, z0, x1, y1, z1, pivot, angleY, sagRollZ)
		return
	}

	xf := func(p [3]float64) [3]float64 {
		if math.Abs(sagRollZ) > 1e-12 {
			p = mfrgRotEuler(p, pivot, 0, 0, sagRollZ)
		}
		return mfrgRotY(p, pivot, angleY)
	}
	nf := func(n [3]float64) [3]float64 {
		if math.Abs(sagRollZ) > 1e-12 {
			n = mfrgRotEuler(n, [3]float64{}, 0, 0, sagRollZ)
		}
		return mfrgNorm3(mfrgRotDirY(n, angleY))
	}

	// Build CCW 2D profile in XY plane starting at bottom-left, going right, up right side,
	// around top-right arc, across top, around top-left arc, down left side.
	type pt2 struct{ x, y float64 }
	pts := make([]pt2, 0, 4+2*(segs+1))
	pts = append(pts, pt2{x0, y0}, pt2{x1, y0})
	// Top-right arc: angle from 0 to pi/2 centered at (x1-r, y1-r)
	for i := 0; i <= segs; i++ {
		a := (math.Pi * 0.5) * float64(i) / float64(segs)
		pts = append(pts, pt2{x1 - r + r*math.Cos(a), y1 - r + r*math.Sin(a)})
	}
	// Top-left arc: angle from pi/2 to pi centered at (x0+r, y1-r)
	for i := 0; i <= segs; i++ {
		a := math.Pi*0.5 + (math.Pi*0.5)*float64(i)/float64(segs)
		pts = append(pts, pt2{x0 + r + r*math.Cos(a), y1 - r + r*math.Sin(a)})
	}

	// Extrude perimeter quads.
	nPts := len(pts)
	for i := 0; i < nPts; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%nPts]
		dx := p1.x - p0.x
		dy := p1.y - p0.y
		segLen := math.Hypot(dx, dy)
		if segLen < 1e-9 {
			continue
		}
		// Outward normal for CCW profile in XY is (dy, -dx, 0).
		outN := nf([3]float64{dy / segLen, -dx / segLen, 0})
		u0 := float64(i) / float64(nPts)
		u1 := float64(i+1) / float64(nPts)
		s.addQuad(
			xf([3]float64{p0.x, p0.y, z1}),
			xf([3]float64{p0.x, p0.y, z0}),
			xf([3]float64{p1.x, p1.y, z0}),
			xf([3]float64{p1.x, p1.y, z1}),
			outN,
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0},
		)
	}

	// Front (+Z) and back (-Z) caps via fan from profile centroid.
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	frontN := nf([3]float64{0, 0, 1})
	backN := nf([3]float64{0, 0, -1})
	cFront := xf([3]float64{cx, cy, z1})
	cBack := xf([3]float64{cx, cy, z0})
	for i := 0; i < nPts; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%nPts]
		if math.Hypot(p1.x-p0.x, p1.y-p0.y) < 1e-9 {
			continue
		}
		uv0 := [2]float64{(p0.x - x0) / w, (p0.y - y0) / h}
		uv1 := [2]float64{(p1.x - x0) / w, (p1.y - y0) / h}
		uvC := [2]float64{0.5, 0.5}
		s.addTri(cFront, xf([3]float64{p0.x, p0.y, z1}), xf([3]float64{p1.x, p1.y, z1}), frontN, uvC, uv0, uv1)
		s.addTri(cBack, xf([3]float64{p1.x, p1.y, z0}), xf([3]float64{p0.x, p0.y, z0}), backN, uvC, uv1, uv0)
	}
}

// addCylinderY appends a vertical cylinder or frustum along Y from y0 to y1.
func (s *mfrgSubmesh) addCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if y1 <= y0 || (rBot <= 0 && rTop <= 0) || segs < 3 {
		return
	}
	slope := (rBot - rTop) / (y1 - y0)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := mfrgNorm3([3]float64{c0, slope, s0})
		n1 := mfrgNorm3([3]float64{c1, slope, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Reverse order so outward normal faces radially outward in right-handed Y-up coordinates.
		i00 := s.addVert(p00, n0, [2]float64{u0, 0})
		i01 := s.addVert(p01, n0, [2]float64{u0, 1})
		i11 := s.addVert(p11, n1, [2]float64{u1, 1})
		i10 := s.addVert(p10, n1, [2]float64{u1, 0})
		s.indices = append(s.indices, i00, i01, i11, i00, i11, i10)

		if capTop && rTop > 1e-6 {
			s.addTri(
				[3]float64{cx, y1, cz},
				p11, p01,
				[3]float64{0, 1, 0},
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1},
				[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
			)
		}
		if capBot && rBot > 1e-6 {
			s.addTri(
				[3]float64{cx, y0, cz},
				p00, p10,
				[3]float64{0, -1, 0},
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
				[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1},
			)
		}
	}
}

// addCylinderAxis appends a cylinder/frustum between arbitrary 3D endpoints p0 and p1.
func (s *mfrgSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mfrgSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 0 && r1 <= 0) || segs < 3 {
		return
	}
	w := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mfrgNorm3(mfrgCross(ref, w))
	v := mfrgNorm3(mfrgCross(w, u))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, rad, c, sn float64) [3]float64 {
		return [3]float64{
			base[0] + rad*(u[0]*c+v[0]*sn),
			base[1] + rad*(u[1]*c+v[1]*sn),
			base[2] + rad*(u[2]*c+v[2]*sn),
		}
	}
	ringN := func(c, sn float64) [3]float64 {
		return mfrgNorm3([3]float64{
			u[0]*c + v[0]*sn + w[0]*slope,
			u[1]*c + v[1]*sn + w[1]*slope,
			u[2]*c + v[2]*sn + w[2]*slope,
		})
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		q00 := ringPt(p0, r0, c0, s0)
		q10 := ringPt(p0, r0, c1, s1)
		q11 := ringPt(p1, r1, c1, s1)
		q01 := ringPt(p1, r1, c0, s0)
		n0 := ringN(c0, s0)
		n1 := ringN(c1, s1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := s.addVert(q00, n0, [2]float64{u0, 0})
		i10 := s.addVert(q10, n1, [2]float64{u1, 0})
		i11 := s.addVert(q11, n1, [2]float64{u1, 1})
		i01 := s.addVert(q01, n0, [2]float64{u0, 1})
		s.indices = append(s.indices, i00, i10, i11, i00, i11, i01)

		if cap1 && r1 > 1e-6 {
			s.addTri(p1, q01, q11, w, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
		if cap0 && r0 > 1e-6 {
			negW := [3]float64{-w[0], -w[1], -w[2]}
			s.addTri(p0, q10, q00, negW, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
	}
}

// addHollowCabinet builds a 5-sided open-front outer shell and a matching white interior liner.
func mfrgAddHollowCabinet(outer, liner *mfrgSubmesh, x0, y0, z0, x1, y1, z1, wallT float64) {
	// Outer 5 walls
	outer.addBox(x0, y0, z0, x1, y1, z0+wallT)       // back
	outer.addBox(x0, y0, z0+wallT, x0+wallT, y1, z1) // left
	outer.addBox(x1-wallT, y0, z0+wallT, x1, y1, z1) // right
	outer.addBox(x0+wallT, y1-wallT, z0+wallT, x1-wallT, y1, z1)
	outer.addBox(x0+wallT, y0, z0+wallT, x1-wallT, y0+wallT, z1)

	// Inner molded liner skin (recessed slightly inside the wall thickness)
	lt := 0.008
	ix0, ix1 := x0+wallT, x1-wallT
	iy0, iy1 := y0+wallT, y1-wallT
	iz0, iz1 := z0+wallT, z1-0.004
	if ix1-ix0 > 2*lt && iy1-iy0 > 2*lt && iz1-iz0 > lt {
		liner.addBox(ix0, iy0, iz0, ix1, iy1, iz0+lt)          // rear liner
		liner.addBox(ix0, iy0, iz0+lt, ix0+lt, iy1, iz1)       // left liner
		liner.addBox(ix1-lt, iy0, iz0+lt, ix1, iy1, iz1)       // right liner
		liner.addBox(ix0+lt, iy1-lt, iz0+lt, ix1-lt, iy1, iz1) // ceiling liner
		liner.addBox(ix0+lt, iy0, iz0+lt, ix1-lt, iy0+lt, iz1) // floor liner
	}
}

// -----------------------------------------------------------------------------
// Stocked food & drink prop helpers
// -----------------------------------------------------------------------------

func mfrgAddBottle(sub, capSub *mfrgSubmesh, cx, y0, cz, radius, height float64) {
	bodyH := height * 0.62
	neckH := height * 0.28
	capH := height * 0.10
	sub.addCylinderY(cx, y0, y0+bodyH, cz, radius, radius, 10, true, false)
	sub.addCylinderY(cx, y0+bodyH, y0+bodyH+neckH, cz, radius, radius*0.40, 10, false, false)
	capSub.addCylinderY(cx, y0+bodyH+neckH, y0+bodyH+neckH+capH, cz, radius*0.44, radius*0.44, 8, false, true)
}

func mfrgAddCan(sub, topSub *mfrgSubmesh, cx, y0, cz, radius, height float64) {
	sub.addCylinderY(cx, y0, y0+height*0.92, cz, radius, radius, 10, true, false)
	topSub.addCylinderY(cx, y0+height*0.92, y0+height, cz, radius*0.92, radius*0.86, 10, false, true)
}

func mfrgAddCarton(sub *mfrgSubmesh, cx, y0, cz, w, h, d float64) {
	bodyH := h * 0.80
	sub.addBox(cx-w*0.5, y0, cz-d*0.5, cx+w*0.5, y0+bodyH, cz+d*0.5)
	// Gable top ridge
	sub.addBox(cx-w*0.44, y0+bodyH, cz-d*0.26, cx+w*0.44, y0+h*0.94, cz+d*0.26)
	sub.addBox(cx-w*0.46, y0+h*0.94, cz-d*0.08, cx+w*0.46, y0+h, cz+d*0.08)
}

// mfrgStockShelf populates a horizontal shelf with deterministic drinks and cartons.
func mfrgStockShelf(b *mfrgBuilders, rng *mfrgRNG, x0, x1, shelfY, z0, z1 float64, dense bool) {
	availW := x1 - x0
	availD := z1 - z0
	if availW < 0.10 || availD < 0.10 {
		return
	}
	cols := int(availW / 0.095)
	if dense {
		cols = int(availW / 0.082)
	}
	if cols < 2 {
		cols = 2
	}
	if cols > 8 {
		cols = 8
	}
	rows := 2
	if dense && availD > 0.30 {
		rows = 3
	}
	if availD < 0.22 {
		rows = 1
	}

	dx := availW / float64(cols)
	dz := availD / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			skipProb := 0.22
			if dense {
				skipProb = 0.08
			}
			if rng.float01() < skipProb {
				continue
			}
			cx := x0 + (float64(c)+0.5)*dx + rng.rangeF(-dx*0.12, dx*0.12)
			cz := z0 + (float64(r)+0.5)*dz + rng.rangeF(-dz*0.12, dz*0.12)
			mat := b.pickItem(rng)
			kind := rng.intN(3)
			switch kind {
			case 0:
				rad := rng.rangeF(0.026, 0.034)
				h := rng.rangeF(0.11, 0.145)
				mfrgAddCan(mat, b.chrome, cx, shelfY, cz, rad, h)
			case 1:
				rad := rng.rangeF(0.028, 0.036)
				h := rng.rangeF(0.19, 0.24)
				mfrgAddBottle(mat, b.chrome, cx, shelfY, cz, rad, h)
			default:
				cw := rng.rangeF(0.062, 0.076)
				ch := rng.rangeF(0.16, 0.21)
				mfrgAddCarton(mat, cx, shelfY, cz, cw, ch, cw)
			}
		}
	}
}

// mfrgAddWireShelf adds a chrome wire rack shelf with front trim bar and side rails.
func mfrgAddWireShelf(b *mfrgBuilders, x0, x1, y, z0, z1 float64) {
	// Front and rear bars
	b.chrome.addBox(x0, y-0.012, z1-0.016, x1, y, z1)
	b.chrome.addBox(x0, y-0.010, z0, x1, y, z0+0.012)
	// Side rails
	b.chrome.addBox(x0, y-0.010, z0, x0+0.012, y, z1)
	b.chrome.addBox(x1-0.012, y-0.010, z0, x1, y, z1)
	// Longitudinal wire slats
	bars := int((x1 - x0) / 0.042)
	if bars < 4 {
		bars = 4
	}
	for i := 1; i < bars; i++ {
		bx := x0 + (x1-x0)*float64(i)/float64(bars)
		b.chrome.addBox(bx-0.0025, y-0.006, z0+0.01, bx+0.0025, y, z1-0.012)
	}
}

// mfrgAddFeet adds 4 rubberized leveling feet grounded at y=0.
func mfrgAddFeet(dark *mfrgSubmesh, hw, hd, footH, footR float64) {
	insetX := hw - footR*1.6
	insetZ := hd - footR*1.6
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			dark.addCylinderY(sx*insetX, 0, footH, sz*insetZ, footR, footR*0.85, 10, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mfrgBuildRetro builds an iconic 1950s rounded-shoulder enameled refrigerator with
// sweeping curved chrome latch handle, winged chrome badge, and lower compressor grille.
func mfrgBuildRetro(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 0.78, 0.72, 1.68
	hw, hd := W*0.5, D*0.5
	footH := 0.035
	baseH := 0.11
	wallT := 0.055
	doorT := 0.095
	cabFrontZ := hd - doorT
	cabBackZ := -hd

	// Leveling feet & recessed dark toe-kick plinth
	mfrgAddFeet(b.dark, hw, hd, footH, 0.032)
	b.dark.addBox(-hw+0.03, footH, cabBackZ+0.03, hw-0.03, baseH, cabFrontZ-0.01)

	// Subtle lower front compressor louver grille
	for i := 0; i < 3; i++ {
		ly := footH + 0.014 + float64(i)*0.020
		b.chrome.addBox(-hw+0.09, ly, cabFrontZ-0.012, hw-0.09, ly+0.007, cabFrontZ+0.006)
	}

	// Main rounded-shoulder cabinet body
	if opts.Open {
		// Hollow cabinet with rounded crown cap on top so interior is fully visible
		crownH := 0.12
		mfrgAddHollowCabinet(b.body, b.interior, -hw, baseH, cabBackZ, hw, H-crownH, cabFrontZ, wallT)
		b.body.addRoundedTopBox(-hw, H-crownH-0.01, cabBackZ, hw, H, cabFrontZ, 0.11, 10, [3]float64{}, 0, 0)
	} else {
		b.body.addRoundedTopBox(-hw, baseH, cabBackZ, hw, H, cabFrontZ, 0.11, 10, [3]float64{}, 0, 0)
	}

	// Interior layout when open
	if opts.Open {
		ix0, ix1 := -hw+wallT+0.012, hw-wallT-0.012
		iz0, iz1 := cabBackZ+wallT+0.016, cabFrontZ-0.024
		// Upper freezer box with chrome flap
		freezerY0 := H - 0.36
		freezerY1 := H - 0.14
		b.interior.addBox(ix0, freezerY0, iz0, ix1, freezerY0+0.014, iz1-0.02)
		b.chrome.addBox(ix0+0.01, freezerY0+0.015, iz1-0.025, ix1-0.01, freezerY1, iz1-0.01)
		b.chrome.addBox(-0.07, freezerY0+0.09, iz1-0.01, 0.07, freezerY0+0.115, iz1+0.008)

		// 3 wire shelves with stocked drinks/food
		shelfYs := []float64{baseH + 0.38, baseH + 0.72, baseH + 1.04}
		for _, sy := range shelfYs {
			mfrgAddWireShelf(b, ix0, ix1, sy, iz0, iz1)
			mfrgStockShelf(b, rng, ix0+0.01, ix1-0.01, sy, iz0+0.02, iz1-0.02, false)
		}

		// Bottom transparent crisper drawer
		b.glass.addBox(ix0+0.01, baseH+wallT+0.012, iz0+0.02, ix1-0.01, baseH+0.32, iz1-0.01)
		b.chrome.addBox(-0.10, baseH+0.26, iz1-0.01, 0.10, baseH+0.285, iz1+0.008)

		// Warm tungsten ceiling lamp
		if opts.Lit {
			b.light.addBox(-0.08, freezerY0-0.024, iz0+0.08, 0.08, freezerY0, iz0+0.16)
		}
	}

	// Hinged puffy 1950s rounded door (hinged on +X right side)
	pivot := [3]float64{hw - 0.015, baseH, cabFrontZ + 0.01}
	angle := 0.0
	if opts.Open {
		angle = -68.0 * math.Pi / 180.0
	}

	// Rubber gasket around door back
	b.dark.addHingedBox(-hw+0.015, baseH+0.015, cabFrontZ-0.004, hw-0.015, H-0.06, cabFrontZ+0.016, pivot, angle, 0)
	// Puffy rounded-shoulder door panel + stepped dome front face
	b.body.addRoundedTopBox(-hw+0.005, baseH+0.005, cabFrontZ+0.014, hw-0.005, H-0.005, hd-0.018, 0.105, 10, pivot, angle, 0)
	b.body.addRoundedTopBox(-hw+0.028, baseH+0.028, hd-0.018, hw-0.028, H-0.025, hd, 0.092, 10, pivot, angle, 0)

	// Right-side chrome barrel hinges
	for _, hy := range []float64{baseH + 0.20, H - 0.24} {
		b.chrome.addBox(hw-0.015, hy-0.032, cabFrontZ-0.018, hw+0.014, hy+0.032, cabFrontZ+0.022)
		b.chrome.addCylinderY(hw+0.008, hy-0.038, hy+0.038, cabFrontZ+0.012, 0.013, 0.013, 10, true, true)
	}

	// Sweeping curved 1950s chrome latch handle on left side of door
	hx := -hw + 0.075
	handlePts := [][3]float64{
		{hx, 0.90, hd + 0.002},
		{hx, 0.92, hd + 0.052},
		{hx, 1.00, hd + 0.064},
		{hx, 1.10, hd + 0.060},
		{hx, 1.18, hd + 0.044},
		{hx, 1.21, hd + 0.002},
	}
	for i := 0; i < len(handlePts)-1; i++ {
		p0 := mfrgRotY(handlePts[i], pivot, angle)
		p1 := mfrgRotY(handlePts[i+1], pivot, angle)
		r0 := 0.014
		r1 := 0.014
		if i == 0 || i == len(handlePts)-2 {
			r0 = 0.018
		}
		b.chrome.addCylinderAxis(p0, p1, r0, r1, 10, true, true)
	}
	// Chrome handle escutcheon backplate
	b.chrome.addHingedBox(hx-0.026, 0.87, hd-0.002, hx+0.026, 1.24, hd+0.010, pivot, angle, 0)

	// Classic winged chrome emblem badge near upper center of door
	b.chrome.addHingedBox(-0.125, H-0.29, hd-0.002, 0.125, H-0.255, hd+0.012, pivot, angle, 0)
	b.chrome.addHingedBox(-0.075, H-0.305, hd+0.004, 0.075, H-0.240, hd+0.016, pivot, angle, 0)

	// Interior door bottle racks (visible when open)
	if opts.Open {
		for _, ry := range []float64{baseH + 0.36, baseH + 0.78, baseH + 1.16} {
			b.interior.addHingedBox(-hw+0.07, ry, cabFrontZ-0.085, hw-0.07, ry+0.014, cabFrontZ+0.012, pivot, angle, 0)
			b.chrome.addHingedBox(-hw+0.07, ry+0.045, cabFrontZ-0.085, hw-0.07, ry+0.057, cabFrontZ-0.073, pivot, angle, 0)
		}
	}
}

// mfrgBuildModern builds a sleek brushed stainless-steel 3-door French-door kitchen
// refrigerator with bottom freezer drawer, recessed ice/water dispenser alcove with
// blue LED readout, and tubular handles.
func mfrgBuildModern(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 0.92, 0.78, 1.80
	hw, hd := W*0.5, D*0.5
	footH := 0.03
	kickH := 0.065
	wallT := 0.05
	doorT := 0.075
	cabFrontZ := hd - doorT
	cabBackZ := -hd
	splitY := 0.62

	// Leveling feet and front kickplate vent grille
	mfrgAddFeet(b.dark, hw, hd, footH, 0.028)
	b.dark.addBox(-hw+0.01, footH, cabBackZ+0.02, hw-0.01, kickH, cabFrontZ+0.02)
	for i := 0; i < 2; i++ {
		ly := footH + 0.008 + float64(i)*0.014
		b.chrome.addBox(-hw+0.06, ly, cabFrontZ+0.018, hw-0.06, ly+0.005, cabFrontZ+0.026)
	}

	// Main rectangular cabinet body + top hinge covers
	if opts.Open {
		mfrgAddHollowCabinet(b.body, b.interior, -hw, kickH, cabBackZ, hw, H, cabFrontZ, wallT)
		// Horizontal divider between fresh-food and freezer compartments
		b.interior.addBox(-hw+wallT, splitY-0.025, cabBackZ+wallT, hw-wallT, splitY+0.025, cabFrontZ-0.005)
	} else {
		b.body.addBox(-hw, kickH, cabBackZ, hw, H, cabFrontZ)
	}
	b.dark.addBox(-hw+0.01, H, cabFrontZ-0.09, -hw+0.09, H+0.022, cabFrontZ+0.015)
	b.dark.addBox(hw-0.09, H, cabFrontZ-0.09, hw-0.01, H+0.022, cabFrontZ+0.015)

	// Interior when open
	if opts.Open {
		ix0, ix1 := -hw+wallT+0.01, hw-wallT-0.01
		iz0, iz1 := cabBackZ+wallT+0.014, cabFrontZ-0.02
		// 3 tempered glass shelves with white trim
		for _, sy := range []float64{splitY + 0.30, splitY + 0.58, splitY + 0.86} {
			b.glass.addBox(ix0+0.01, sy-0.008, iz0+0.01, ix1-0.01, sy, iz1-0.01)
			b.interior.addBox(ix0, sy-0.012, iz1-0.015, ix1, sy+0.002, iz1)
			mfrgStockShelf(b, rng, ix0+0.015, ix1-0.015, sy, iz0+0.02, iz1-0.02, false)
		}
		// Dual transparent crisper drawers above freezer divider
		b.glass.addBox(ix0+0.01, splitY+0.03, iz0+0.02, -0.01, splitY+0.24, iz1-0.01)
		b.glass.addBox(0.01, splitY+0.03, iz0+0.02, ix1-0.01, splitY+0.24, iz1-0.01)

		// Cool-white LED ceiling strip
		if opts.Lit {
			b.light.addBox(ix0+0.06, H-wallT-0.022, iz0+0.12, ix1-0.06, H-wallT-0.006, iz0+0.20)
		}
	}

	// Bottom pull-out freezer drawer
	drawerPull := 0.0
	if opts.Open {
		drawerPull = 0.18
		// Freezer basket box sliding out
		b.interior.addBox(-hw+wallT+0.02, kickH+0.04, cabFrontZ-0.38+drawerPull, hw-wallT-0.02, splitY-0.06, cabFrontZ+drawerPull)
		mfrgStockShelf(b, rng, -hw+0.10, hw-0.10, kickH+0.06, cabFrontZ-0.30+drawerPull, cabFrontZ-0.04+drawerPull, false)
	}
	b.dark.addBox(-hw+0.008, kickH+0.008, cabFrontZ-0.003+drawerPull, hw-0.008, splitY-0.008, cabFrontZ+0.014+drawerPull)
	b.body.addBox(-hw+0.002, kickH+0.004, cabFrontZ+0.012+drawerPull, hw-0.002, splitY-0.006, hd+drawerPull)
	// Horizontal tubular stainless handle on freezer drawer
	fhy := splitY - 0.075
	b.chrome.addCylinderAxis([3]float64{-hw + 0.08, fhy, hd + 0.042 + drawerPull}, [3]float64{hw - 0.08, fhy, hd + 0.042 + drawerPull}, 0.012, 0.012, 10, true, true)
	b.chrome.addCylinderAxis([3]float64{-hw + 0.10, fhy, hd + drawerPull}, [3]float64{-hw + 0.10, fhy, hd + 0.042 + drawerPull}, 0.010, 0.010, 8, true, true)
	b.chrome.addCylinderAxis([3]float64{hw - 0.10, fhy, hd + drawerPull}, [3]float64{hw - 0.10, fhy, hd + 0.042 + drawerPull}, 0.010, 0.010, 8, true, true)

	// Upper French doors (left door hinged at -hw, right door hinged at +hw)
	gap := 0.008
	leftPivot := [3]float64{-hw + 0.01, splitY, cabFrontZ + 0.01}
	rightPivot := [3]float64{hw - 0.01, splitY, cabFrontZ + 0.01}
	leftAngle, rightAngle := 0.0, 0.0
	if opts.Open {
		leftAngle = 60.0 * math.Pi / 180.0
		rightAngle = -55.0 * math.Pi / 180.0
	}

	// Left French door with recessed ice/water dispenser alcove
	lx0, lx1 := -hw+0.002, -gap*0.5
	ly0, ly1 := splitY+0.008, H-0.004
	b.dark.addHingedBox(lx0+0.006, ly0+0.006, cabFrontZ-0.003, lx1-0.006, ly1-0.006, cabFrontZ+0.014, leftPivot, leftAngle, 0)
	// Build left door around recessed dispenser alcove (x: -0.34..-0.12, y: 1.00..1.38)
	alcX0, alcX1 := -0.34, -0.12
	alcY0, alcY1 := 1.00, 1.38
	alcZ := hd - 0.042
	// Rear door slab behind alcove
	b.body.addHingedBox(lx0, ly0, cabFrontZ+0.012, lx1, ly1, alcZ, leftPivot, leftAngle, 0)
	// Front cheeks around alcove
	b.body.addHingedBox(lx0, ly0, alcZ, lx1, alcY0, hd, leftPivot, leftAngle, 0)     // below alcove
	b.body.addHingedBox(lx0, alcY1, alcZ, lx1, ly1, hd, leftPivot, leftAngle, 0)     // above alcove
	b.body.addHingedBox(lx0, alcY0, alcZ, alcX0, alcY1, hd, leftPivot, leftAngle, 0) // left of alcove
	b.body.addHingedBox(alcX1, alcY0, alcZ, lx1, alcY1, hd, leftPivot, leftAngle, 0) // right of alcove
	// Dispenser dark interior backplate, paddle, drip tray, and nozzle
	b.dark.addHingedBox(alcX0, alcY0, alcZ, alcX1, alcY1, alcZ+0.008, leftPivot, leftAngle, 0)
	b.dark.addHingedBox(alcX0+0.04, alcY0+0.04, alcZ+0.008, alcX1-0.04, alcY0+0.19, alcZ+0.022, leftPivot, leftAngle, 0)
	b.chrome.addHingedBox(alcX0+0.006, alcY0, alcZ+0.006, alcX1-0.006, alcY0+0.016, hd-0.004, leftPivot, leftAngle, 0)
	b.chrome.addHingedBox((alcX0+alcX1)*0.5-0.018, alcY1-0.09, alcZ+0.010, (alcX0+alcX1)*0.5+0.018, alcY1-0.055, alcZ+0.032, leftPivot, leftAngle, 0)
	// Blue LED dispenser readout strip above alcove
	if opts.Lit {
		b.light.addHingedBox(alcX0+0.018, alcY1-0.045, alcZ+0.010, alcX1-0.018, alcY1-0.014, hd-0.002, leftPivot, leftAngle, 0)
	} else {
		b.dark.addHingedBox(alcX0+0.018, alcY1-0.045, alcZ+0.010, alcX1-0.018, alcY1-0.014, hd-0.002, leftPivot, leftAngle, 0)
	}

	// Left door vertical tubular stainless handle
	lhx := lx1 - 0.042
	mfrgAddHingedTubularHandle(b.chrome, lhx, splitY+0.12, H-0.16, hd, 0.042, leftPivot, leftAngle)

	// Right French door
	rx0, rx1 := gap*0.5, hw-0.002
	b.dark.addHingedBox(rx0+0.006, ly0+0.006, cabFrontZ-0.003, rx1-0.006, ly1-0.006, cabFrontZ+0.014, rightPivot, rightAngle, 0)
	b.body.addHingedBox(rx0, ly0, cabFrontZ+0.012, rx1, ly1, hd, rightPivot, rightAngle, 0)
	// Right door vertical tubular stainless handle
	rhx := rx0 + 0.042
	mfrgAddHingedTubularHandle(b.chrome, rhx, splitY+0.12, H-0.16, hd, 0.042, rightPivot, rightAngle)
}

func mfrgAddHingedTubularHandle(sub *mfrgSubmesh, hx, y0, y1, frontZ, standoff float64, pivot [3]float64, angle float64) {
	pBot := mfrgRotY([3]float64{hx, y0, frontZ + standoff}, pivot, angle)
	pTop := mfrgRotY([3]float64{hx, y1, frontZ + standoff}, pivot, angle)
	sub.addCylinderAxis(pBot, pTop, 0.012, 0.012, 10, true, true)
	for _, sy := range []float64{y0 + 0.04, y1 - 0.04} {
		s0 := mfrgRotY([3]float64{hx, sy, frontZ}, pivot, angle)
		s1 := mfrgRotY([3]float64{hx, sy, frontZ + standoff}, pivot, angle)
		sub.addCylinderAxis(s0, s1, 0.009, 0.009, 8, true, true)
	}
}

// mfrgBuildStore builds a convenience-store / gas-station tall glass-door beverage
// merchandiser with backlit top marquee, illuminated wire shelves packed with drinks,
// and lower compressor louver.
func mfrgBuildStore(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 0.80, 0.72, 2.05
	hw, hd := W*0.5, D*0.5
	footH := 0.035
	compTopY := 0.34
	marqueeBotY := 1.82
	wallT := 0.048
	doorT := 0.055
	cabFrontZ := hd - doorT
	cabBackZ := -hd

	// Heavy rubber feet
	mfrgAddFeet(b.dark, hw, hd, footH, 0.030)

	// Lower compressor housing with horizontal louvered vents
	b.body.addBox(-hw, footH, cabBackZ, hw, compTopY, hd-0.01)
	b.dark.addBox(-hw+0.04, footH+0.03, hd-0.015, hw-0.04, compTopY-0.035, hd-0.004)
	for i := 0; i < 6; i++ {
		ly := footH + 0.048 + float64(i)*0.036
		b.body.addBox(-hw+0.05, ly, hd-0.012, hw-0.05, ly+0.012, hd+0.004)
	}
	// Stainless bumper strip between compressor and glass door
	b.chrome.addBox(-hw, compTopY-0.016, cabFrontZ, hw, compTopY, hd+0.006)

	// Main refrigerated hollow showcase cavity (always hollow because door is clear glass!)
	mfrgAddHollowCabinet(b.body, b.interior, -hw, compTopY, cabBackZ, hw, marqueeBotY, cabFrontZ, wallT)

	// Top backlit marquee lightbox header
	b.body.addBox(-hw, marqueeBotY, cabBackZ, hw, H, hd-0.012)
	// Marquee perimeter bezel
	b.chrome.addBox(-hw+0.02, marqueeBotY+0.02, hd-0.014, hw-0.02, H-0.02, hd+0.002)
	if opts.Lit {
		b.light.addBox(-hw+0.038, marqueeBotY+0.036, hd-0.006, hw-0.038, H-0.036, hd+0.008)
	} else {
		b.interior.addBox(-hw+0.038, marqueeBotY+0.036, hd-0.006, hw-0.038, H-0.036, hd+0.008)
	}

	// 5 wire shelves densely packed with colorful beverage cans & bottles
	ix0, ix1 := -hw+wallT+0.012, hw-wallT-0.012
	iz0, iz1 := cabBackZ+wallT+0.016, cabFrontZ-0.024
	for i := 0; i < 5; i++ {
		sy := compTopY + wallT + 0.08 + float64(i)*0.27
		if sy > marqueeBotY-wallT-0.14 {
			break
		}
		mfrgAddWireShelf(b, ix0, ix1, sy, iz0, iz1)
		mfrgStockShelf(b, rng, ix0+0.01, ix1-0.01, sy, iz0+0.015, iz1-0.015, true)
	}

	// Twin vertical interior LED strip lamps along front door jambs
	if opts.Lit {
		b.light.addBox(ix0, compTopY+wallT+0.04, iz1-0.012, ix0+0.018, marqueeBotY-wallT-0.04, iz1+0.006)
		b.light.addBox(ix1-0.018, compTopY+wallT+0.04, iz1-0.012, ix1, marqueeBotY-wallT-0.04, iz1+0.006)
	}

	// Full-height framed glass merchandiser door (hinged on +X right side)
	pivot := [3]float64{hw - 0.012, compTopY, cabFrontZ + 0.01}
	angle := 0.0
	if opts.Open {
		angle = -62.0 * math.Pi / 180.0
	}
	frameW := 0.055
	dy0, dy1 := compTopY+0.004, marqueeBotY-0.004
	// Outer perimeter frame of glass door (4 bars)
	b.dark.addHingedBox(-hw+0.004, dy0, cabFrontZ+0.006, -hw+0.004+frameW, dy1, hd, pivot, angle, 0) // left stile
	b.dark.addHingedBox(hw-0.004-frameW, dy0, cabFrontZ+0.006, hw-0.004, dy1, hd, pivot, angle, 0)   // right stile
	b.dark.addHingedBox(-hw+0.004+frameW, dy1-frameW, cabFrontZ+0.006, hw-0.004-frameW, dy1, hd, pivot, angle, 0)
	b.dark.addHingedBox(-hw+0.004+frameW, dy0, cabFrontZ+0.006, hw-0.004-frameW, dy0+frameW, hd, pivot, angle, 0)
	// Clear double-sided glass pane
	b.glass.addHingedBox(-hw+0.004+frameW, dy0+frameW, cabFrontZ+0.026, hw-0.004-frameW, dy1-frameW, cabFrontZ+0.036, pivot, angle, 0)
	// Long vertical chrome pull handle on left stile
	mfrgAddHingedTubularHandle(b.chrome, -hw+0.032, dy0+0.36, dy1-0.28, hd, 0.044, pivot, angle)
}

// mfrgBuildCommercial builds a heavy restaurant kitchen double-door brushed stainless
// reach-in industrial refrigerator on caster wheels with a top shroud and digital temp gauge.
func mfrgBuildCommercial(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 1.36, 0.82, 2.08
	hw, hd := W*0.5, D*0.5
	casterH := 0.13
	shroudBotY := 1.78
	wallT := 0.055
	doorT := 0.075
	cabFrontZ := hd - doorT
	cabBackZ := -hd

	// 4 heavy-duty swivel caster wheels grounded at y=0
	wheelR := 0.048
	wheelW := 0.034
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.10)
			cz := sz * (hd - 0.10)
			// Rubber wheel (horizontal cylinder along X)
			b.dark.addCylinderAxis([3]float64{cx - wheelW*0.5, wheelR, cz}, [3]float64{cx + wheelW*0.5, wheelR, cz}, wheelR, wheelR, 12, true, true)
			// Chrome caster fork & top plate
			b.chrome.addBox(cx-wheelW*0.5-0.010, wheelR, cz-0.025, cx-wheelW*0.5, casterH-0.015, cz+0.025)
			b.chrome.addBox(cx+wheelW*0.5, wheelR, cz-0.025, cx+wheelW*0.5+0.010, casterH-0.015, cz+0.025)
			b.chrome.addBox(cx-0.045, casterH-0.015, cz-0.045, cx+0.045, casterH, cz+0.045)
		}
	}

	// Main double-bay cabinet
	if opts.Open {
		mfrgAddHollowCabinet(b.body, b.interior, -hw, casterH, cabBackZ, hw, shroudBotY, cabFrontZ, wallT)
		// Vertical center mullion post
		b.body.addBox(-0.026, casterH+wallT, cabFrontZ-0.05, 0.026, shroudBotY-wallT, cabFrontZ)
	} else {
		b.body.addBox(-hw, casterH, cabBackZ, hw, shroudBotY, cabFrontZ)
	}

	// Industrial top compressor shroud with louvered grille and digital temp gauge
	b.body.addBox(-hw, shroudBotY, cabBackZ, hw, H, hd-0.008)
	// Left & right ventilation louvers on shroud
	for _, side := range []float64{-1, 1} {
		gx0 := side*0.14 - 0.24
		gx1 := side*0.14 + 0.24
		if side < 0 {
			gx0, gx1 = -hw+0.06, -0.14
		} else {
			gx0, gx1 = 0.14, hw-0.06
		}
		b.dark.addBox(gx0, shroudBotY+0.05, hd-0.012, gx1, H-0.05, hd-0.004)
		for i := 0; i < 5; i++ {
			ly := shroudBotY + 0.068 + float64(i)*0.036
			b.chrome.addBox(gx0+0.01, ly, hd-0.008, gx1-0.01, ly+0.010, hd+0.004)
		}
	}
	// Centered digital temperature gauge bezel + glowing readout
	b.dark.addBox(-0.095, shroudBotY+0.085, hd-0.010, 0.095, H-0.085, hd+0.008)
	if opts.Lit {
		b.light.addBox(-0.068, shroudBotY+0.115, hd+0.004, 0.068, H-0.115, hd+0.012)
	} else {
		b.chrome.addBox(-0.068, shroudBotY+0.115, hd+0.004, 0.068, H-0.115, hd+0.012)
	}

	// Interior commercial shelves & hotel pans when open
	if opts.Open {
		iz0, iz1 := cabBackZ+wallT+0.02, cabFrontZ-0.03
		for _, bay := range [][2]float64{{-hw + wallT + 0.015, -0.035}, {0.035, hw - wallT - 0.015}} {
			for i := 0; i < 4; i++ {
				sy := casterH + wallT + 0.14 + float64(i)*0.36
				mfrgAddWireShelf(b, bay[0], bay[1], sy, iz0, iz1)
				if i%2 == 0 {
					// Stainless hotel gastro-pans
					b.chrome.addBox(bay[0]+0.03, sy, iz0+0.04, bay[0]+0.28, sy+0.11, iz1-0.06)
					b.chrome.addBox(bay[0]+0.31, sy, iz0+0.04, bay[1]-0.03, sy+0.09, iz1-0.06)
				} else {
					mfrgStockShelf(b, rng, bay[0]+0.015, bay[1]-0.015, sy, iz0+0.02, iz1-0.02, false)
				}
			}
		}
		if opts.Lit {
			b.light.addBox(-0.36, shroudBotY-wallT-0.022, iz0+0.14, 0.36, shroudBotY-wallT-0.004, iz0+0.22)
		}
	}

	// Double heavy stainless doors (left hinged at -hw, right hinged at +hw)
	gap := 0.012
	dy0, dy1 := casterH+0.010, shroudBotY-0.010
	leftPivot := [3]float64{-hw + 0.01, casterH, cabFrontZ + 0.01}
	rightPivot := [3]float64{hw - 0.01, casterH, cabFrontZ + 0.01}
	leftAngle, rightAngle := 0.0, 0.0
	if opts.Open {
		leftAngle = 64.0 * math.Pi / 180.0
		rightAngle = -46.0 * math.Pi / 180.0
	}

	// Left door
	b.dark.addHingedBox(-hw+0.008, dy0+0.006, cabFrontZ-0.004, -gap*0.5-0.006, dy1-0.006, cabFrontZ+0.016, leftPivot, leftAngle, 0)
	b.body.addHingedBox(-hw+0.004, dy0, cabFrontZ+0.014, -gap*0.5, dy1, hd, leftPivot, leftAngle, 0)
	mfrgAddHingedTubularHandle(b.chrome, -gap*0.5-0.055, dy0+0.42, dy1-0.36, hd, 0.048, leftPivot, leftAngle)

	// Right door
	b.dark.addHingedBox(gap*0.5+0.006, dy0+0.006, cabFrontZ-0.004, hw-0.008, dy1-0.006, cabFrontZ+0.016, rightPivot, rightAngle, 0)
	b.body.addHingedBox(gap*0.5, dy0, cabFrontZ+0.014, hw-0.004, dy1, hd, rightPivot, rightAngle, 0)
	mfrgAddHingedTubularHandle(b.chrome, gap*0.5+0.055, dy0+0.42, dy1-0.36, hd, 0.048, rightPivot, rightAngle)

	// Heavy strap hinges on outer edges
	for _, hy := range []float64{dy0 + 0.16, dy1 - 0.16} {
		b.chrome.addBox(-hw-0.012, hy-0.036, cabFrontZ-0.014, -hw+0.020, hy+0.036, cabFrontZ+0.024)
		b.chrome.addBox(hw-0.020, hy-0.036, cabFrontZ-0.014, hw+0.012, hy+0.036, cabFrontZ+0.024)
	}
}

// mfrgBuildMini builds a compact dorm/office/motel under-counter mini-fridge.
func mfrgBuildMini(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 0.52, 0.54, 0.84
	hw, hd := W*0.5, D*0.5
	footH := 0.024
	wallT := 0.040
	doorT := 0.055
	cabFrontZ := hd - doorT
	cabBackZ := -hd

	// Short rubber feet
	mfrgAddFeet(b.dark, hw, hd, footH, 0.022)

	// Compact cabinet shell
	if opts.Open {
		mfrgAddHollowCabinet(b.body, b.interior, -hw, footH, cabBackZ, hw, H, cabFrontZ, wallT)
	} else {
		b.body.addBox(-hw, footH, cabBackZ, hw, H, cabFrontZ)
	}
	// Rear lower compressor recess plate
	b.dark.addBox(-hw+0.04, footH+0.02, cabBackZ-0.008, hw-0.04, footH+0.20, cabBackZ+0.002)

	// Interior when open
	if opts.Open {
		ix0, ix1 := -hw+wallT+0.008, hw-wallT-0.008
		iz0, iz1 := cabBackZ+wallT+0.012, cabFrontZ-0.018
		// Top mini icebox chiller tray
		b.interior.addBox(ix0, H-wallT-0.14, iz0, ix1, H-wallT-0.128, iz1-0.02)
		b.chrome.addBox(ix0+0.01, H-wallT-0.128, iz1-0.024, ix1-0.01, H-wallT-0.012, iz1-0.012)
		// 2 wire shelves with cans & bottles
		for _, sy := range []float64{footH + wallT + 0.20, footH + wallT + 0.44} {
			mfrgAddWireShelf(b, ix0, ix1, sy, iz0, iz1)
			mfrgStockShelf(b, rng, ix0+0.01, ix1-0.01, sy, iz0+0.015, iz1-0.015, false)
		}
		if opts.Lit {
			b.light.addBox(-0.045, H-wallT-0.165, iz0+0.06, 0.045, H-wallT-0.142, iz0+0.12)
		}
	}

	// Single full-height door hinged on +X right side
	pivot := [3]float64{hw - 0.01, footH, cabFrontZ + 0.01}
	angle := 0.0
	if opts.Open {
		angle = -72.0 * math.Pi / 180.0
	}
	b.dark.addHingedBox(-hw+0.008, footH+0.008, cabFrontZ-0.003, hw-0.008, H-0.008, cabFrontZ+0.012, pivot, angle, 0)
	b.body.addHingedBox(-hw+0.002, footH+0.004, cabFrontZ+0.010, hw-0.002, H-0.004, hd, pivot, angle, 0)
	// Recessed top-edge finger-pull pocket & small chrome badge
	b.dark.addHingedBox(-0.10, H-0.026, hd-0.018, 0.10, H-0.004, hd+0.002, pivot, angle, 0)
	b.chrome.addHingedBox(-0.055, H-0.11, hd-0.001, 0.055, H-0.088, hd+0.008, pivot, angle, 0)
}

// mfrgBuildAbandoned builds a rusted, weathered survival-game refrigerator with an
// always-ajar sagging door, tilted shelves, missing handle, and scattered tipped cans.
func mfrgBuildAbandoned(opts mfrgOptions, rng *mfrgRNG, b *mfrgBuilders) {
	W, D, H := 0.78, 0.72, 1.68
	hw, hd := W*0.5, D*0.5
	footH := 0.032
	baseH := 0.11
	wallT := 0.055
	doorT := 0.090
	cabFrontZ := hd - doorT
	cabBackZ := -hd

	// Weathered feet (one slightly worn) & recessed dark plinth
	mfrgAddFeet(b.dark, hw, hd, footH, 0.030)
	b.dark.addBox(-hw+0.03, footH, cabBackZ+0.03, hw-0.03, baseH, cabFrontZ-0.01)

	// Broken/crooked lower grille slats (middle slat missing, top slat tilted)
	b.chrome.addBox(-hw+0.10, footH+0.014, cabFrontZ-0.012, hw-0.12, footH+0.021, cabFrontZ+0.005)
	b.chrome.addTiltedBox(-0.04, footH+0.056, cabFrontZ-0.003, W*0.72, 0.008, 0.016, 0.0, 0.0, -0.07)

	// Always-hollow rounded-shoulder weathered cabinet
	crownH := 0.12
	mfrgAddHollowCabinet(b.body, b.interior, -hw, baseH, cabBackZ, hw, H-crownH, cabFrontZ, wallT)
	b.body.addRoundedTopBox(-hw, H-crownH-0.01, cabBackZ, hw, H, cabFrontZ, 0.11, 10, [3]float64{}, 0, 0)

	// Interior with crooked/tilted wire shelves and sparse tipped-over cans/bottles
	ix0, ix1 := -hw+wallT+0.015, hw-wallT-0.015
	iz0, iz1 := cabBackZ+wallT+0.02, cabFrontZ-0.025
	shelfW := ix1 - ix0 - 0.02
	shelfD := iz1 - iz0 - 0.02

	tilts := []struct {
		y     float64
		rollZ float64
		pitch float64
	}{
		{baseH + 0.42, -0.14 + rng.rangeF(-0.04, 0.04), 0.03},
		{baseH + 0.78, 0.11 + rng.rangeF(-0.04, 0.04), -0.02},
		{baseH + 1.14, -0.08 + rng.rangeF(-0.03, 0.03), 0.04},
	}
	for _, s := range tilts {
		b.chrome.addTiltedBox(0, s.y, (iz0+iz1)*0.5, shelfW, 0.012, shelfD, s.pitch, 0.0, s.rollZ)
		// Sparse upright or tipped-over cans/bottles on the tilted shelf
		cx := rng.rangeF(-shelfW*0.30, shelfW*0.30)
		cz := rng.rangeF(iz0+0.08, iz1-0.08)
		sy := s.y + math.Sin(s.rollZ)*cx + 0.008
		mat := b.pickItem(rng)
		if rng.float01() < 0.55 {
			// Tipped-over can lying on its side
			p0 := [3]float64{cx - 0.055, sy + 0.030, cz}
			p1 := [3]float64{cx + 0.055, sy + 0.030 + math.Sin(s.rollZ)*0.11, cz + 0.02}
			mat.addCylinderAxis(p0, p1, 0.030, 0.030, 10, true, true)
		} else {
			mfrgAddBottle(mat, b.chrome, cx, sy, cz, 0.030, 0.21)
		}
	}

	// Half-pulled crooked crisper tray at bottom
	b.glass.addTiltedBox(0.03, baseH+wallT+0.11, iz1-0.14, shelfW*0.86, 0.18, shelfD*0.72, 0.0, 0.12, 0.0)

	// Dim flickering interior bulb if -lit=true
	if opts.Lit {
		b.light.addBox(-0.06, H-crownH-0.055, iz0+0.08, 0.06, H-crownH-0.025, iz0+0.15)
	}

	// Always-ajar sagging door (28 deg default, 75 deg if -open=true) with MISSING handle
	pivot := [3]float64{hw - 0.015, baseH + 0.06, cabFrontZ + 0.01}
	angle := -28.0 * math.Pi / 180.0
	if opts.Open {
		angle = -75.0 * math.Pi / 180.0
	}
	sagRoll := -0.028 // slight downward sag on free side

	b.dark.addHingedBox(-hw+0.018, baseH+0.025, cabFrontZ-0.003, hw-0.015, H-0.06, cabFrontZ+0.015, pivot, angle, sagRoll)
	b.body.addRoundedTopBox(-hw+0.006, baseH+0.018, cabFrontZ+0.014, hw-0.005, H-0.006, hd-0.014, 0.105, 10, pivot, angle, sagRoll)
	b.body.addRoundedTopBox(-hw+0.028, baseH+0.038, hd-0.014, hw-0.028, H-0.026, hd, 0.092, 10, pivot, angle, sagRoll)

	// Tarnished right-side hinges
	for _, hy := range []float64{baseH + 0.22, H - 0.24} {
		b.chrome.addBox(hw-0.015, hy-0.030, cabFrontZ-0.016, hw+0.014, hy+0.030, cabFrontZ+0.022)
	}

	// Missing handle: only two small empty mounting screw stubs remain on the left side
	hx := -hw + 0.075
	for _, sy := range []float64{0.91, 1.20} {
		b.chrome.addHingedBox(hx-0.010, sy-0.010, hd-0.002, hx+0.010, sy+0.010, hd+0.014, pivot, angle, sagRoll)
	}
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

func mfrgDefaultColorForPreset(preset string) string {
	switch preset {
	case "retro":
		return "mint"
	case "modern":
		return "steel"
	case "store":
		return "black"
	case "commercial":
		return "steel"
	case "mini":
		return "black"
	case "abandoned":
		return "rusted"
	default:
		return "steel"
	}
}

func mfrgBodyMaterial(colorName string) scenemodel.Material {
	switch colorName {
	case "mint":
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.85, Z: 0.78, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.08,
		}
	case "red":
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.14, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.10,
		}
	case "cream":
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.89, Z: 0.78, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.06,
		}
	case "black":
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.22,
		}
	case "rusted":
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.27, Z: 0.18, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.30,
		}
	default: // steel
		return scenemodel.Material{
			Name:      "fridge_body",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.81, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
		}
	}
}

func mfrgLightMaterial(preset string) scenemodel.Material {
	switch preset {
	case "modern":
		return scenemodel.Material{
			Name:      "fridge_light",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.86, Z: 1.0, W: 1.0},
			Emissive:  math3d.Vec3{X: 0.55, Y: 1.15, Z: 1.85},
			Roughness: 0.15,
			Metallic:  0.05,
		}
	case "commercial":
		return scenemodel.Material{
			Name:      "fridge_light",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.96, Z: 0.72, W: 1.0},
			Emissive:  math3d.Vec3{X: 0.30, Y: 1.50, Z: 0.85},
			Roughness: 0.15,
			Metallic:  0.05,
		}
	case "store":
		return scenemodel.Material{
			Name:      "fridge_light",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.98, Z: 1.0, W: 1.0},
			Emissive:  math3d.Vec3{X: 1.45, Y: 1.55, Z: 1.70},
			Roughness: 0.18,
			Metallic:  0.04,
		}
	default: // retro, mini, abandoned: warm tungsten glow
		return scenemodel.Material{
			Name:      "fridge_light",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.70, W: 1.0},
			Emissive:  math3d.Vec3{X: 1.50, Y: 1.12, Z: 0.55},
			Roughness: 0.20,
			Metallic:  0.04,
		}
	}
}

func mfrgBuild(opts mfrgOptions) (*scenemodel.Built, mfrgReport, error) {
	colorName := opts.Color
	if colorName == "" {
		colorName = mfrgDefaultColorForPreset(opts.Preset)
	}

	rng := mfrgNewRNG(opts.Seed)
	b := mfrgNewBuilders()

	switch opts.Preset {
	case "retro":
		mfrgBuildRetro(opts, rng, b)
	case "modern":
		mfrgBuildModern(opts, rng, b)
	case "store":
		mfrgBuildStore(opts, rng, b)
	case "commercial":
		mfrgBuildCommercial(opts, rng, b)
	case "mini":
		mfrgBuildMini(opts, rng, b)
	case "abandoned":
		mfrgBuildAbandoned(opts, rng, b)
	default:
		return nil, mfrgReport{}, fmt.Errorf("gen mesh fridge: unknown style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto y = 0.
	scale := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y *= scale
			sub.positions[i].Z *= scale
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-7 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	chromeRough, chromeMetal := float32(0.14), float32(0.95)
	interiorColor := math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1.0}
	interiorRough := float32(0.30)
	if opts.Preset == "abandoned" {
		chromeRough, chromeMetal = 0.48, 0.65
		interiorColor = math3d.Vec4{X: 0.68, Y: 0.65, Z: 0.56, W: 1.0}
		interiorRough = 0.78
	}

	type mfrgSlot struct {
		sub *mfrgSubmesh
		mat scenemodel.Material
	}
	slots := []mfrgSlot{
		{sub: b.body, mat: mfrgBodyMaterial(colorName)},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "fridge_chrome",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
				Roughness: chromeRough,
				Metallic:  chromeMetal,
			},
		},
		{
			sub: b.dark,
			mat: scenemodel.Material{
				Name:      "fridge_dark",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.12,
			},
		},
		{
			sub: b.interior,
			mat: scenemodel.Material{
				Name:      "fridge_interior",
				BaseColor: interiorColor,
				Roughness: interiorRough,
				Metallic:  0.02,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        "fridge_glass",
				BaseColor:   math3d.Vec4{X: 0.76, Y: 0.88, Z: 0.92, W: 0.34},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.itemsRed,
			mat: scenemodel.Material{
				Name:      "fridge_items_red",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.18, Z: 0.16, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.25,
			},
		},
		{
			sub: b.itemsCool,
			mat: scenemodel.Material{
				Name:      "fridge_items_cool",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.58, Z: 0.76, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.22,
			},
		},
		{
			sub: b.itemsWarm,
			mat: scenemodel.Material{
				Name:      "fridge_items_warm",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.68, Z: 0.18, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.18,
			},
		},
		{sub: b.light, mat: mfrgLightMaterial(opts.Preset)},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fridge")
	if err := root.AddChild(node); err != nil {
		return nil, mfrgReport{}, fmt.Errorf("gen mesh fridge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fridge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fridge",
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

	rep := mfrgReport{
		Preset:      opts.Preset,
		Color:       colorName,
		Scale:       opts.Scale,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mfrgCleanVec3(bMin),
		BoundsMax:   mfrgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfrgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mfrgWriteGLB(outPath string, opts mfrgOptions) (mfrgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfrgReport{}, errors.New("gen mesh fridge: output path is required")
	}
	built, rep, err := mfrgBuild(opts)
	if err != nil {
		return mfrgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfrgReport{}, fmt.Errorf("gen mesh fridge: export glb: %w", err)
	}
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mfrgReport{}, fmt.Errorf("gen mesh fridge: mkdir: %w", err)
	}
	if err := mfrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfrgReport{}, fmt.Errorf("gen mesh fridge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mfrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfridge-*.tmp")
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
