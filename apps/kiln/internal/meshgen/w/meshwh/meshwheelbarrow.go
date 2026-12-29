package meshwh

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
	mwhbDefaultPreset = "steel"
	mwhbDefaultScale  = 1.0
	mwhbDefaultSeed   = int64(1)
)

var MeshwheelbarrowCommand = &clikit.Command{
	Name:    "meshwheelbarrow",
	Summary: "Generate procedural construction steel, medieval wooden, dual-wheel garden, mining ore, concrete, and tipped wheelbarrow GLBs",
	Define:  mwhbDefine,
}

type mwhbOptions struct {
	Preset string
	Scale  float64
	Load   string
	Shovel *bool
	Color  string
	Seed   int64
}

type mwhbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Load      string     `json:"load"`
	Shovel    bool       `json:"shovel"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwhbResult struct {
	clikit.Result
	mwhbReport
}

func mwhbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		load    string
		shovel  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwhbDefaultPreset, "wheelbarrow `style`: steel, medieval, garden, mining, concrete, or tipped")
	fs.Float64Var(&scale, "scale", mwhbDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.StringVar(&load, "load", "", "tray `load` fill: none, dirt, bricks, ore, logs, or concrete (empty uses style default)")
	fs.BoolVar(&shovel, "shovel", false, "include leaning spade/shovel resting in tray (defaults true for concrete and garden)")
	fs.StringVar(&color, "color", "", "tray finish `color`: blue, red, yellow, wood, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwhbDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wheelbarrow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wheelbarrow needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "steel", "medieval", "garden", "mining", "concrete", "tipped":
		default:
			return clikit.Usagef("-style must be steel, medieval, garden, mining, concrete, or tipped, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		loadNorm := strings.ToLower(strings.TrimSpace(load))
		if loadNorm != "" {
			switch loadNorm {
			case "none", "dirt", "bricks", "ore", "logs", "concrete":
			default:
				return clikit.Usagef("-load must be none, dirt, bricks, ore, logs, or concrete, got %q", load)
			}
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" {
			switch colorNorm {
			case "blue", "red", "yellow", "wood", "rusted":
			default:
				return clikit.Usagef("-color must be blue, red, yellow, wood, or rusted, got %q", color)
			}
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		opts := mwhbOptions{
			Preset: presetNorm,
			Scale:  scale,
			Load:   loadNorm,
			Color:  colorNorm,
			Seed:   seed,
		}
		if visited["shovel"] {
			v := shovel
			opts.Shovel = &v
		}

		rep, err := mwhbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwhbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwheelbarrow"},
			mwhbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, load=%s, color=%s, shovel=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Load, rep.Color, rep.Shovel, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mwhbConfig struct {
	preset string
	scale  float64
	load   string
	shovel bool
	color  string
	seed   int64
}

func mwhbNormalizeOptions(opts mwhbOptions) (mwhbConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwhbDefaultPreset
	}
	switch preset {
	case "steel", "medieval", "garden", "mining", "concrete", "tipped":
	default:
		return mwhbConfig{}, fmt.Errorf("gen mesh wheelbarrow: unsupported style %q", opts.Preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mwhbDefaultScale
	}
	if !mwhbIsFinite(scale) || scale <= 0 {
		return mwhbConfig{}, fmt.Errorf("gen mesh wheelbarrow: scale must be finite and > 0, got %v", opts.Scale)
	}

	load := strings.ToLower(strings.TrimSpace(opts.Load))
	if load == "" {
		switch preset {
		case "steel":
			load = "dirt"
		case "medieval":
			load = "logs"
		case "garden":
			load = "dirt"
		case "mining":
			load = "ore"
		case "concrete":
			load = "concrete"
		case "tipped":
			load = "dirt"
		}
	}
	switch load {
	case "none", "dirt", "bricks", "ore", "logs", "concrete":
	default:
		return mwhbConfig{}, fmt.Errorf("gen mesh wheelbarrow: unsupported load %q", opts.Load)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		switch preset {
		case "steel":
			color = "blue"
		case "medieval":
			color = "wood"
		case "garden":
			color = "red"
		case "mining":
			color = "rusted"
		case "concrete":
			color = "yellow"
		case "tipped":
			color = "blue"
		}
	}
	switch color {
	case "blue", "red", "yellow", "wood", "rusted":
	default:
		return mwhbConfig{}, fmt.Errorf("gen mesh wheelbarrow: unsupported color %q", opts.Color)
	}

	shovel := preset == "concrete" || preset == "garden"
	if opts.Shovel != nil {
		shovel = *opts.Shovel
	}

	return mwhbConfig{
		preset: preset,
		scale:  scale,
		load:   load,
		shovel: shovel,
		color:  color,
		seed:   opts.Seed,
	}, nil
}

type mwhbVec3 struct {
	x, y, z float64
}

func mwhbAdd(a, b mwhbVec3) mwhbVec3 { return mwhbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mwhbSub(a, b mwhbVec3) mwhbVec3 { return mwhbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mwhbMul(a mwhbVec3, s float64) mwhbVec3 {
	return mwhbVec3{a.x * s, a.y * s, a.z * s}
}
func mwhbDot(a, b mwhbVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mwhbCross(a, b mwhbVec3) mwhbVec3 {
	return mwhbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mwhbLen(a mwhbVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mwhbNorm(a mwhbVec3) mwhbVec3 {
	l := mwhbLen(a)
	if l <= 1e-12 {
		return mwhbVec3{0, 1, 0}
	}
	return mwhbVec3{a.x / l, a.y / l, a.z / l}
}

type mwhbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwhbSubmesh) addVert(p, n mwhbVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mwhbNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwhbSubmesh) addTri(a, b, c mwhbVec3, ua, va, ub, vb, uc, vc float64) {
	n := mwhbCross(mwhbSub(b, a), mwhbSub(c, a))
	if mwhbLen(n) <= 1e-12 {
		return
	}
	nn := mwhbNorm(n)
	i0 := s.addVert(a, nn, ua, va)
	i1 := s.addVert(b, nn, ub, vb)
	i2 := s.addVert(c, nn, uc, vc)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mwhbSubmesh) addQuad(p0, p1, p2, p3 mwhbVec3) {
	s.addTri(p0, p1, p2, 0, 0, 1, 0, 1, 1)
	s.addTri(p0, p2, p3, 0, 0, 1, 1, 0, 1)
}

// addBox adds an axis-aligned box with center c and half-extents (hx, hy, hz).
func (s *mwhbSubmesh) addBox(c mwhbVec3, hx, hy, hz float64) {
	s.addOrientedBox(c, mwhbVec3{1, 0, 0}, mwhbVec3{0, 1, 0}, mwhbVec3{0, 0, 1}, hx, hy, hz)
}

// addOrientedBox adds an oriented box centered at c with orthonormal axes ux, uy, uz and half-extents hx, hy, hz.
func (s *mwhbSubmesh) addOrientedBox(c, ux, uy, uz mwhbVec3, hx, hy, hz float64) {
	vx := mwhbMul(ux, hx)
	vy := mwhbMul(uy, hy)
	vz := mwhbMul(uz, hz)
	pt := func(sx, sy, sz float64) mwhbVec3 {
		return mwhbAdd(c, mwhbAdd(mwhbMul(vx, sx), mwhbAdd(mwhbMul(vy, sy), mwhbMul(vz, sz))))
	}
	// +X
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))
	// -X
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1))
	// +Y
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))
	// -Y
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1))
	// +Z
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))
	// -Z
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1))
}

// addBeam adds a rectangular strut from p0 to p1 with thickness w (lateral) and h (vertical-ish).
func (s *mwhbSubmesh) addBeam(p0, p1 mwhbVec3, w, h float64) {
	dir := mwhbSub(p1, p0)
	length := mwhbLen(dir)
	if length <= 1e-9 {
		return
	}
	uz := mwhbMul(dir, 1.0/length)
	upRef := mwhbVec3{0, 1, 0}
	if math.Abs(mwhbDot(uz, upRef)) > 0.95 {
		upRef = mwhbVec3{1, 0, 0}
	}
	ux := mwhbNorm(mwhbCross(upRef, uz))
	uy := mwhbCross(uz, ux)
	center := mwhbMul(mwhbAdd(p0, p1), 0.5)
	s.addOrientedBox(center, ux, uy, uz, w*0.5, h*0.5, length*0.5)
}

// addCylinder adds a tapered cylinder from p0 (radius r0) to p1 (radius r1) with radial segments segs.
func (s *mwhbSubmesh) addCylinder(p0, p1 mwhbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := mwhbSub(p1, p0)
	length := mwhbLen(dir)
	if length <= 1e-9 || segs < 3 {
		return
	}
	uz := mwhbMul(dir, 1.0/length)
	ref := mwhbVec3{0, 1, 0}
	if math.Abs(mwhbDot(uz, ref)) > 0.95 {
		ref = mwhbVec3{1, 0, 0}
	}
	ux := mwhbNorm(mwhbCross(ref, uz))
	uy := mwhbCross(uz, ux)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mwhbAdd(mwhbMul(ux, ca), mwhbMul(uy, sa))
		n := mwhbNorm(mwhbAdd(radDir, mwhbMul(uz, slope)))
		v0 := mwhbAdd(p0, mwhbMul(radDir, r0))
		v1 := mwhbAdd(p1, mwhbMul(radDir, r1))
		ring0[i] = s.addVert(v0, n, u, 0)
		ring1[i] = s.addVert(v1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1])
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i])
	}
	if cap0 && r0 > 1e-9 {
		n0 := mwhbMul(uz, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mwhbAdd(mwhbMul(ux, ca), mwhbMul(uy, sa))
			capRing[i] = s.addVert(mwhbAdd(p0, mwhbMul(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := s.addVert(p1, uz, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mwhbAdd(mwhbMul(ux, ca), mwhbMul(uy, sa))
			capRing[i] = s.addVert(mwhbAdd(p1, mwhbMul(radDir, r1)), uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addTorus adds a torus centered at c with axis normal, major radius R, tube radius r.
func (s *mwhbSubmesh) addTorus(c, axis mwhbVec3, majorR, tubeR float64, majorSegs, minorSegs int) {
	uz := mwhbNorm(axis)
	ref := mwhbVec3{0, 1, 0}
	if math.Abs(mwhbDot(uz, ref)) > 0.95 {
		ref = mwhbVec3{1, 0, 0}
	}
	ux := mwhbNorm(mwhbCross(ref, uz))
	uy := mwhbCross(uz, ux)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mwhbAdd(mwhbMul(ux, ct), mwhbMul(uy, st))
		ringCenter := mwhbAdd(c, mwhbMul(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mwhbNorm(mwhbAdd(mwhbMul(radDir, cp), mwhbMul(uz, sp)))
			p := mwhbAdd(ringCenter, mwhbMul(n, tubeR))
			grid[i][j] = s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			s.indices = append(s.indices, a, b, cIdx)
			s.indices = append(s.indices, a, cIdx, d)
		}
	}
}

// addSphere adds an ellipsoid centered at c with radii (rx, ry, rz).
func (s *mwhbSubmesh) addSphere(c mwhbVec3, rx, ry, rz float64, lonSegs, latSegs int) {
	grid := make([][]uint32, latSegs+1)
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := math.Pi * (v - 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[j] = make([]uint32, lonSegs+1)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			p := mwhbVec3{c.x + rx*nx, c.y + ry*ny, c.z + rz*nz}
			n := mwhbNorm(mwhbVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)})
			grid[j][i] = s.addVert(p, n, u, v)
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			cIdx := grid[j+1][i+1]
			d := grid[j+1][i]
			if j > 0 {
				s.indices = append(s.indices, a, cIdx, b)
			}
			if j < latSegs-1 {
				s.indices = append(s.indices, a, d, cIdx)
			}
		}
	}
}

// addRock adds a faceted, deterministically displaced mineral boulder centered at c.
func (s *mwhbSubmesh) addRock(c mwhbVec3, rx, ry, rz float64, rng *mwhbRNG) {
	lonSegs, latSegs := 8, 5
	// Build perturbed ring positions then emit flat-shaded triangles for crisp jagged rock facets.
	pts := make([][]mwhbVec3, latSegs+1)
	p1 := rng.float64() * 6.28
	p2 := rng.float64() * 6.28
	p3 := rng.float64() * 6.28
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := math.Pi * (v - 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		pts[j] = make([]mwhbVec3, lonSegs+1)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i%lonSegs) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			dx, dy, dz := cp*math.Cos(theta), sp, cp*math.Sin(theta)
			jag := 1.0 + 0.22*math.Sin(3*theta+p1)*math.Cos(2*phi+p2) + 0.14*math.Cos(5*theta-3*phi+p3)
			if dy < -0.5 {
				jag *= 0.85
			}
			pts[j][i] = mwhbVec3{
				c.x + rx*dx*jag,
				c.y + ry*dy*jag,
				c.z + rz*dz*jag,
			}
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := pts[j][i]
			b := pts[j][i+1]
			cPt := pts[j+1][i+1]
			d := pts[j+1][i]
			if j > 0 {
				s.addTri(a, cPt, b, 0, 0, 1, 1, 1, 0)
			}
			if j < latSegs-1 {
				s.addTri(a, d, cPt, 0, 0, 0, 1, 1, 1)
			}
		}
	}
}

// addThickWallQuad emits a thin solid slab between 4 corner points (p0..p3 in CCW order looking at outer face)
// extruded inward by thickness along -normal.
func (s *mwhbSubmesh) addThickWallQuad(p0, p1, p2, p3 mwhbVec3, thickness float64) {
	n := mwhbNorm(mwhbCross(mwhbSub(p1, p0), mwhbSub(p2, p0)))
	off := mwhbMul(n, -thickness)
	q0 := mwhbAdd(p0, off)
	q1 := mwhbAdd(p1, off)
	q2 := mwhbAdd(p2, off)
	q3 := mwhbAdd(p3, off)
	// Outer face
	s.addQuad(p0, p1, p2, p3)
	// Inner face (reversed winding)
	s.addQuad(q3, q2, q1, q0)
	// Four edge caps
	s.addQuad(p0, q0, q1, p1)
	s.addQuad(p1, q1, q2, p2)
	s.addQuad(p2, q2, q3, p3)
	s.addQuad(p3, q3, q0, p0)
}

type mwhbMaterials struct {
	tray     *mwhbSubmesh
	frame    *mwhbSubmesh
	tire     *mwhbSubmesh
	metal    *mwhbSubmesh
	load     *mwhbSubmesh
	toolWood *mwhbSubmesh
	accent   *mwhbSubmesh
}

// mwhbTrayDims defines the parametric open-top trapezoidal basin dimensions.
type mwhbTrayDims struct {
	botY      float64
	topY      float64
	botZBack  float64
	botZFront float64
	topZBack  float64
	topZFront float64
	botHalfW  float64
	topHalfW  float64
	wallThick float64
}

func mwhbBuildPressedTray(mats *mwhbMaterials, d mwhbTrayDims, riveted bool) {
	// Bottom corners
	bBL := mwhbVec3{-d.botHalfW, d.botY, d.botZBack}
	bBR := mwhbVec3{d.botHalfW, d.botY, d.botZBack}
	bFL := mwhbVec3{-d.botHalfW * 0.92, d.botY, d.botZFront}
	bFR := mwhbVec3{d.botHalfW * 0.92, d.botY, d.botZFront}
	// Top rim corners
	tBL := mwhbVec3{-d.topHalfW, d.topY, d.topZBack}
	tBR := mwhbVec3{d.topHalfW, d.topY, d.topZBack}
	tFL := mwhbVec3{-d.topHalfW * 0.95, d.topY + 0.03, d.topZFront}
	tFR := mwhbVec3{d.topHalfW * 0.95, d.topY + 0.03, d.topZFront}

	t := d.wallThick
	// Floor (outer normal points -Y)
	mats.tray.addThickWallQuad(bBL, bBR, bFR, bFL, t)
	// Rear wall (outer normal points -Z)
	mats.tray.addThickWallQuad(bBR, bBL, tBL, tBR, t)
	// Front sloped nose wall (outer normal points +Z/+Y)
	mats.tray.addThickWallQuad(bFL, bFR, tFR, tFL, t)
	// Left flared wall (outer normal points -X)
	mats.tray.addThickWallQuad(bBL, bFL, tFL, tBL, t)
	// Right flared wall (outer normal points +X)
	mats.tray.addThickWallQuad(bFR, bBR, tBR, tFR, t)

	// Rolled tubular top lip around the perimeter.
	lipR := 0.014
	if riveted {
		lipR = 0.018
	}
	rimSub := mats.tray
	rimSub.addCylinder(tBL, tBR, lipR, lipR, 8, true, true)
	rimSub.addCylinder(tBR, tFR, lipR, lipR, 8, true, true)
	rimSub.addCylinder(tFR, tFL, lipR, lipR, 8, true, true)
	rimSub.addCylinder(tFL, tBL, lipR, lipR, 8, true, true)
	for _, corner := range []mwhbVec3{tBL, tBR, tFL, tFR} {
		rimSub.addSphere(corner, lipR*1.08, lipR*1.08, lipR*1.08, 8, 6)
	}

	if riveted {
		// Heavy mining reinforcement ribs & corner gussets + rivets.
		for _, side := range []float64{-1, 1} {
			for k := 0; k < 3; k++ {
				frac := 0.22 + 0.28*float64(k)
				bx := side * (d.botHalfW*(1-frac) + d.botHalfW*0.92*frac)
				tx := side * (d.topHalfW*(1-frac) + d.topHalfW*0.95*frac)
				bz := d.botZBack*(1-frac) + d.botZFront*frac
				tz := d.topZBack*(1-frac) + d.topZFront*frac
				ty := d.topY + 0.03*frac
				mats.metal.addBeam(mwhbVec3{bx, d.botY + 0.01, bz}, mwhbVec3{tx, ty - 0.01, tz}, 0.022, 0.016)
			}
		}
		// Corner iron bands and rivet studs.
		corners := [][2]mwhbVec3{
			{bBL, tBL}, {bBR, tBR}, {bFL, tFL}, {bFR, tFR},
		}
		for _, pair := range corners {
			mats.metal.addBeam(pair[0], pair[1], 0.028, 0.028)
			for r := 1; r <= 4; r++ {
				f := float64(r) / 5.0
				rp := mwhbAdd(mwhbMul(pair[0], 1-f), mwhbMul(pair[1], f))
				mats.metal.addSphere(rp, 0.011, 0.011, 0.011, 6, 4)
			}
		}
	}
}

func mwhbBuildMedievalTray(mats *mwhbMaterials, d mwhbTrayDims, rng *mwhbRNG) {
	// Floor planks running longitudinally.
	floorPlanks := 5
	for i := 0; i < floorPlanks; i++ {
		f0 := -1.0 + 2.0*float64(i)/float64(floorPlanks)
		f1 := -1.0 + 2.0*float64(i+1)/float64(floorPlanks)
		cx := (f0 + f1) * 0.5 * d.botHalfW
		pw := (f1 - f0) * 0.48 * d.botHalfW
		jitterY := (rng.float64() - 0.5) * 0.004
		zLen := d.botZFront - d.botZBack
		cz := (d.botZFront + d.botZBack) * 0.5
		mats.tray.addBox(mwhbVec3{cx, d.botY + jitterY, cz}, pw, 0.014, zLen*0.5)
	}

	// Side wall planks (3 planks high per side, flared outward).
	tiers := 3
	for _, side := range []float64{-1, 1} {
		for k := 0; k < tiers; k++ {
			t0 := float64(k) / float64(tiers)
			t1 := float64(k+1) / float64(tiers)
			y0 := d.botY + (d.topY-d.botY)*t0 + 0.004
			y1 := d.botY + (d.topY-d.botY)*t1 - 0.004
			x0 := side * (d.botHalfW*(1-t0) + d.topHalfW*t0)
			x1 := side * (d.botHalfW*(1-t1) + d.topHalfW*t1)
			zb0 := d.botZBack*(1-t0) + d.topZBack*t0
			zb1 := d.botZBack*(1-t1) + d.topZBack*t1
			zf0 := d.botZFront*(1-t0) + d.topZFront*t0
			zf1 := d.botZFront*(1-t1) + d.topZFront*t1
			p0 := mwhbVec3{x0, y0, zb0}
			p1 := mwhbVec3{x0, y0, zf0}
			p2 := mwhbVec3{x1, y1, zf1}
			p3 := mwhbVec3{x1, y1, zb1}
			if side > 0 {
				mats.tray.addThickWallQuad(p1, p0, p3, p2, 0.024)
			} else {
				mats.tray.addThickWallQuad(p0, p1, p2, p3, 0.024)
			}
		}
		// Vertical outer timber staves reinforcing the side planks.
		for sIdx := 0; sIdx < 3; sIdx++ {
			sf := 0.12 + 0.38*float64(sIdx)
			bz := d.botZBack*(1-sf) + d.botZFront*sf
			tz := d.topZBack*(1-sf) + d.topZFront*sf
			mats.frame.addBeam(
				mwhbVec3{side * (d.botHalfW + 0.012), d.botY - 0.01, bz},
				mwhbVec3{side * (d.topHalfW + 0.012), d.topY + 0.015, tz},
				0.028, 0.024,
			)
		}
	}

	// Front and rear timber headboards (2 planks each).
	for k := 0; k < 2; k++ {
		t0 := float64(k) * 0.5
		t1 := float64(k+1) * 0.5
		y0 := d.botY + (d.topY-d.botY)*t0 + 0.004
		y1 := d.botY + (d.topY-d.botY)*t1 - 0.004
		hw0 := d.botHalfW*(1-t0) + d.topHalfW*t0
		hw1 := d.botHalfW*(1-t1) + d.topHalfW*t1
		// Rear board
		zb0 := d.botZBack*(1-t0) + d.topZBack*t0
		zb1 := d.botZBack*(1-t1) + d.topZBack*t1
		mats.tray.addThickWallQuad(
			mwhbVec3{hw0, y0, zb0}, mwhbVec3{-hw0, y0, zb0},
			mwhbVec3{-hw1, y1, zb1}, mwhbVec3{hw1, y1, zb1}, 0.024,
		)
		// Front board
		zf0 := d.botZFront*(1-t0) + d.topZFront*t0
		zf1 := d.botZFront*(1-t1) + d.topZFront*t1
		mats.tray.addThickWallQuad(
			mwhbVec3{-hw0, y0, zf0}, mwhbVec3{hw0, y0, zf0},
			mwhbVec3{hw1, y1, zf1}, mwhbVec3{-hw1, y1, zf1}, 0.024,
		)
	}

	// Wrought-iron corner brackets and nails.
	for _, side := range []float64{-1, 1} {
		for _, zEnd := range [2][2]float64{{d.botZBack, d.topZBack}, {d.botZFront, d.topZFront}} {
			pBot := mwhbVec3{side * (d.botHalfW + 0.005), d.botY, zEnd[0]}
			pTop := mwhbVec3{side * (d.topHalfW + 0.005), d.topY, zEnd[1]}
			mats.metal.addBeam(pBot, pTop, 0.022, 0.012)
		}
	}
}

func mwhbBuildPneumaticWheel(mats *mwhbMaterials, center mwhbVec3, wheelR, tireTubeR float64, segs int) {
	majorR := wheelR - tireTubeR
	// Pneumatic rubber tire torus (axis along X).
	mats.tire.addTorus(center, mwhbVec3{1, 0, 0}, majorR, tireTubeR, segs, 10)
	// Subtle tread lugs around the outer tire circumference.
	lugCount := 16
	for i := 0; i < lugCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugCount)
		ly := center.y + (wheelR-0.004)*math.Cos(ang)
		lz := center.z + (wheelR-0.004)*math.Sin(ang)
		ux := mwhbVec3{1, 0, 0}
		uy := mwhbVec3{0, math.Cos(ang), math.Sin(ang)}
		uz := mwhbVec3{0, -math.Sin(ang), math.Cos(ang)}
		mats.tire.addOrientedBox(mwhbVec3{center.x, ly, lz}, ux, uy, uz, tireTubeR*0.65, 0.006, 0.011)
	}
	// Steel rim disc and hub boss.
	rimR := majorR - tireTubeR*0.62
	mats.metal.addCylinder(
		mwhbVec3{center.x - tireTubeR*0.52, center.y, center.z},
		mwhbVec3{center.x + tireTubeR*0.52, center.y, center.z},
		rimR, rimR, segs, true, true,
	)
	mats.metal.addCylinder(
		mwhbVec3{center.x - tireTubeR*0.95, center.y, center.z},
		mwhbVec3{center.x + tireTubeR*0.95, center.y, center.z},
		0.032, 0.032, 12, true, true,
	)
}

func mwhbBuildSpokedWheel(mats *mwhbMaterials, center mwhbVec3, wheelR float64, wooden bool) {
	tireThick := 0.018
	rimWidth := 0.055
	felloeR := wheelR - tireThick
	// Outer wrought-iron tire band.
	mats.tire.addTorus(center, mwhbVec3{1, 0, 0}, wheelR-tireThick*0.5, tireThick*0.95, 24, 8)
	// Inner felloe rim (wooden or cast iron).
	felloeSub := mats.metal
	spokeSub := mats.metal
	spokeCount := 6
	if wooden {
		felloeSub = mats.frame
		spokeSub = mats.frame
		spokeCount = 8
	}
	felloeSub.addTorus(center, mwhbVec3{1, 0, 0}, felloeR-0.018, 0.022, 24, 8)
	// Hub cylinder.
	felloeSub.addCylinder(
		mwhbVec3{center.x - rimWidth*0.85, center.y, center.z},
		mwhbVec3{center.x + rimWidth*0.85, center.y, center.z},
		0.044, 0.044, 12, true, true,
	)
	// Iron hub collars.
	mats.metal.addCylinder(
		mwhbVec3{center.x - rimWidth*0.95, center.y, center.z},
		mwhbVec3{center.x + rimWidth*0.95, center.y, center.z},
		0.024, 0.024, 10, true, true,
	)
	// Radial spokes.
	for i := 0; i < spokeCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokeCount)
		p0 := mwhbVec3{center.x, center.y + 0.035*math.Cos(ang), center.z + 0.035*math.Sin(ang)}
		p1 := mwhbVec3{center.x, center.y + (felloeR-0.015)*math.Cos(ang), center.z + (felloeR-0.015)*math.Sin(ang)}
		spokeSub.addCylinder(p0, p1, 0.015, 0.013, 6, false, false)
	}
}

func mwhbBuildChassisAndLegs(mats *mwhbMaterials, cfg mwhbConfig, d mwhbTrayDims, wheelR float64) {
	axleZ := 0.46
	axleY := wheelR
	gripZ := -0.82
	gripY := 0.46
	gripX := 0.25
	railFrontX := 0.115
	if cfg.preset == "garden" {
		axleZ = 0.42
		railFrontX = 0.16
		gripX = 0.27
	}

	// Twin long handle/chassis rails running from rear grips forward to axle forks.
	for _, side := range []float64{-1, 1} {
		pGrip := mwhbVec3{side * gripX, gripY, gripZ}
		pUnderRear := mwhbVec3{side * (d.botHalfW * 0.72), d.botY - 0.022, d.botZBack + 0.04}
		pUnderFront := mwhbVec3{side * railFrontX, axleY + 0.04, d.botZFront - 0.04}
		pAxle := mwhbVec3{side * railFrontX, axleY, axleZ}

		if cfg.preset == "medieval" {
			mats.frame.addBeam(pGrip, pUnderRear, 0.042, 0.046)
			mats.frame.addBeam(pUnderRear, pAxle, 0.046, 0.050)
		} else {
			rRail := 0.018
			if cfg.preset == "mining" {
				rRail = 0.022
			}
			mats.frame.addCylinder(pGrip, pUnderRear, rRail, rRail, 10, true, true)
			mats.frame.addCylinder(pUnderRear, pUnderFront, rRail, rRail, 10, true, true)
			mats.frame.addCylinder(pUnderFront, pAxle, rRail, rRail*0.95, 10, true, true)
			// Ergonomic rear handle rubber grip sleeve.
			pGripEnd := mwhbAdd(pGrip, mwhbMul(mwhbNorm(mwhbSub(pUnderRear, pGrip)), 0.16))
			mats.tire.addCylinder(pGrip, pGripEnd, rRail*1.28, rRail*1.22, 10, true, true)
		}

		// Front tray support strut from axle fork up to front underside of tray.
		pTrayNose := mwhbVec3{side * (d.botHalfW * 0.78), d.botY + 0.12, d.botZFront + 0.08}
		mats.metal.addCylinder(pAxle, pTrayNose, 0.011, 0.011, 8, true, true)
	}

	// Cross-braces under the tray floor.
	mats.frame.addBeam(
		mwhbVec3{-d.botHalfW * 0.72, d.botY - 0.024, d.botZBack + 0.08},
		mwhbVec3{d.botHalfW * 0.72, d.botY - 0.024, d.botZBack + 0.08},
		0.032, 0.024,
	)
	mats.frame.addBeam(
		mwhbVec3{-d.botHalfW * 0.62, d.botY - 0.024, d.botZFront - 0.06},
		mwhbVec3{d.botHalfW * 0.62, d.botY - 0.024, d.botZFront - 0.06},
		0.032, 0.024,
	)

	// Front nose bumper loop for steel, concrete, mining, tipped.
	if cfg.preset != "medieval" && cfg.preset != "garden" {
		bL0 := mwhbVec3{-railFrontX, axleY, axleZ}
		bL1 := mwhbVec3{-railFrontX * 0.92, axleY + 0.04, axleZ + 0.20}
		bR1 := mwhbVec3{railFrontX * 0.92, axleY + 0.04, axleZ + 0.20}
		bR0 := mwhbVec3{railFrontX, axleY, axleZ}
		mats.metal.addCylinder(bL0, bL1, 0.013, 0.013, 8, true, true)
		mats.metal.addCylinder(bL1, bR1, 0.013, 0.013, 8, true, true)
		mats.metal.addCylinder(bR1, bR0, 0.013, 0.013, 8, true, true)
		mats.metal.addSphere(bL1, 0.014, 0.014, 0.014, 6, 4)
		mats.metal.addSphere(bR1, 0.014, 0.014, 0.014, 6, 4)
	}

	// Axle rod and wheel(s).
	if cfg.preset == "garden" {
		dualX := 0.23
		mats.metal.addCylinder(
			mwhbVec3{-dualX - 0.05, axleY, axleZ},
			mwhbVec3{dualX + 0.05, axleY, axleZ},
			0.014, 0.014, 10, true, true,
		)
		mwhbBuildPneumaticWheel(mats, mwhbVec3{-dualX, axleY, axleZ}, wheelR, 0.048, 20)
		mwhbBuildPneumaticWheel(mats, mwhbVec3{dualX, axleY, axleZ}, wheelR, 0.048, 20)
	} else {
		mats.metal.addCylinder(
			mwhbVec3{-railFrontX - 0.03, axleY, axleZ},
			mwhbVec3{railFrontX + 0.03, axleY, axleZ},
			0.015, 0.015, 10, true, true,
		)
		switch cfg.preset {
		case "medieval":
			mwhbBuildSpokedWheel(mats, mwhbVec3{0, axleY, axleZ}, wheelR, true)
		case "mining":
			mwhbBuildSpokedWheel(mats, mwhbVec3{0, axleY, axleZ}, wheelR, false)
		default:
			mwhbBuildPneumaticWheel(mats, mwhbVec3{0, axleY, axleZ}, wheelR, 0.054, 24)
		}
	}

	// Rear support legs descending to Y = 0.
	legZRear := d.botZBack + 0.04
	legZFront := d.botZBack + 0.24
	footY := 0.014
	for _, side := range []float64{-1, 1} {
		topX := side * (d.botHalfW * 0.72)
		footX := side * (d.botHalfW * 0.84)
		if cfg.preset == "medieval" {
			// Sturdy angled oak timber leg.
			mats.frame.addBeam(
				mwhbVec3{topX, d.botY - 0.01, legZRear + 0.04},
				mwhbVec3{footX, 0.0, legZRear - 0.02},
				0.044, 0.044,
			)
		} else {
			// Bent flat-steel U-leg with horizontal ground shoe.
			pTopRear := mwhbVec3{topX, d.botY - 0.02, legZRear}
			pBotRear := mwhbVec3{footX, footY, legZRear + 0.03}
			pBotFront := mwhbVec3{footX, footY, legZFront - 0.04}
			pTopFront := mwhbVec3{topX * 0.92, d.botY - 0.02, legZFront + 0.04}
			mats.frame.addBeam(pTopRear, pBotRear, 0.028, 0.012)
			mats.frame.addBeam(pBotRear, pBotFront, 0.032, 0.024)
			mats.frame.addBeam(pBotFront, pTopFront, 0.028, 0.012)
		}
	}
	// Cross-stretcher bar connecting left and right legs.
	braceY := d.botY * 0.42
	mats.frame.addBeam(
		mwhbVec3{-d.botHalfW * 0.78, braceY, legZRear + 0.02},
		mwhbVec3{d.botHalfW * 0.78, braceY, legZRear + 0.02},
		0.024, 0.020,
	)
}

func mwhbBuildLoad(mats *mwhbMaterials, cfg mwhbConfig, d mwhbTrayDims, rng *mwhbRNG) {
	if cfg.load == "none" {
		return
	}

	cx := 0.0
	cz := (d.botZBack + d.botZFront) * 0.5
	spanX := d.topHalfW * 0.86
	spanZ := (d.topZFront - d.topZBack) * 0.44
	baseY := d.botY + 0.02

	switch cfg.load {
	case "dirt":
		// Organic heaped soil mound using a displaced dome grid.
		lonSegs, latSegs := 16, 7
		peakH := (d.topY - d.botY) + 0.14
		pts := make([][]mwhbVec3, latSegs+1)
		p1 := rng.float64() * 6.28
		p2 := rng.float64() * 6.28
		for j := 0; j <= latSegs; j++ {
			v := float64(j) / float64(latSegs)
			elev := v * math.Pi * 0.5
			rFrac := math.Cos(elev)
			yFrac := math.Sin(elev)
			pts[j] = make([]mwhbVec3, lonSegs+1)
			for i := 0; i <= lonSegs; i++ {
				u := float64(i%lonSegs) / float64(lonSegs)
				theta := 2.0 * math.Pi * u
				bump := 1.0 + 0.08*math.Sin(3*theta+p1)*rFrac + 0.06*math.Cos(5*theta+p2)*yFrac
				px := cx + spanX*rFrac*math.Cos(theta)*bump
				pz := cz + spanZ*rFrac*math.Sin(theta)*bump
				py := baseY + peakH*yFrac*bump
				pts[j][i] = mwhbVec3{px, py, pz}
			}
		}
		for j := 0; j < latSegs; j++ {
			for i := 0; i < lonSegs; i++ {
				a := pts[j][i]
				b := pts[j][i+1]
				cPt := pts[j+1][i+1]
				dPt := pts[j+1][i]
				mats.load.addTri(a, cPt, b, 0, 0, 1, 1, 1, 0)
				if j < latSegs-1 {
					mats.load.addTri(a, dPt, cPt, 0, 0, 0, 1, 1, 1)
				}
			}
		}
		// Scatter small dirt clods & pebbles on top of the mound.
		for k := 0; k < 10; k++ {
			ang := rng.float64() * 2.0 * math.Pi
			rad := 0.25 + rng.float64()*0.55
			clodX := cx + spanX*rad*math.Cos(ang)
			clodZ := cz + spanZ*rad*math.Sin(ang)
			clodY := baseY + peakH*(1.0-rad*rad*0.65)
			cr := 0.025 + rng.float64()*0.025
			mats.load.addRock(mwhbVec3{clodX, clodY, clodZ}, cr*1.2, cr*0.8, cr, rng)
		}

		// Potted flowers nestled in the soil for the garden style.
		if cfg.preset == "garden" {
			potPositions := []mwhbVec3{
				{-0.11, d.topY - 0.02, cz - 0.06},
				{0.10, d.topY - 0.01, cz + 0.08},
			}
			for _, pp := range potPositions {
				// Terracotta pot
				mats.accent.addCylinder(
					mwhbVec3{pp.x, pp.y, pp.z},
					mwhbVec3{pp.x, pp.y + 0.11, pp.z},
					0.048, 0.068, 10, true, true,
				)
				// Flower stems and cluster blooms
				for b := 0; b < 3; b++ {
					ba := float64(b) * 2.1
					bx := pp.x + 0.025*math.Cos(ba)
					bz := pp.z + 0.025*math.Sin(ba)
					stemTop := mwhbVec3{bx, pp.y + 0.21 + 0.02*float64(b), bz}
					mats.toolWood.addCylinder(mwhbVec3{pp.x, pp.y + 0.10, pp.z}, stemTop, 0.006, 0.005, 6, false, false)
					mats.accent.addSphere(stemTop, 0.032, 0.024, 0.032, 8, 6)
				}
			}
		}

	case "bricks":
		// Stacked courses of standard clay bricks heaped inside the tray.
		bw, bh, bl := 0.095, 0.060, 0.195
		for layer := 0; layer < 4; layer++ {
			ly := baseY + bh*0.5 + float64(layer)*(bh+0.004)
			cols := 4
			rows := 3
			if layer == 3 {
				cols = 2
				rows = 2
			}
			for r := 0; r < rows; r++ {
				for c := 0; c < cols; c++ {
					fx := (float64(c) - float64(cols-1)*0.5) * (bw + 0.008)
					fz := cz + (float64(r)-float64(rows-1)*0.5)*(bl+0.008)
					yaw := (rng.float64() - 0.5) * 0.18
					if layer%2 == 1 {
						yaw += 0.08
					}
					jx := (rng.float64() - 0.5) * 0.012
					jz := (rng.float64() - 0.5) * 0.012
					ux := mwhbVec3{math.Cos(yaw), 0, math.Sin(yaw)}
					uy := mwhbVec3{0, 1, 0}
					uz := mwhbVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
					mats.load.addOrientedBox(mwhbVec3{fx + jx, ly, fz + jz}, ux, uy, uz, bw*0.48, bh*0.48, bl*0.48)
				}
			}
		}

	case "ore":
		// Heaped jagged mineral ore boulders + metallic ore nuggets.
		for k := 0; k < 18; k++ {
			ang := rng.float64() * 2.0 * math.Pi
			rad := math.Sqrt(rng.float64()) * 0.78
			ox := cx + spanX*rad*math.Cos(ang)
			oz := cz + spanZ*rad*math.Sin(ang)
			oy := baseY + 0.06 + (1.0-rad*0.65)*(d.topY-d.botY+0.12)*rng.float64()
			rScale := 0.055 + rng.float64()*0.065
			mats.load.addRock(mwhbVec3{ox, oy, oz}, rScale*1.15, rScale*0.85, rScale, rng)
			if k%3 == 0 {
				// Glinting mineral crystal vein/nugget.
				mats.accent.addRock(mwhbVec3{ox + 0.02, oy + rScale*0.5, oz}, rScale*0.42, rScale*0.38, rScale*0.42, rng)
			}
		}

	case "logs":
		// Stacked split and round firewood logs resting lengthwise in the tray.
		logLen := (d.topZFront - d.topZBack) * 0.84
		for layer := 0; layer < 4; layer++ {
			count := 5 - layer
			if count < 2 {
				count = 2
			}
			ly := baseY + 0.045 + float64(layer)*0.072
			for i := 0; i < count; i++ {
				lx := (float64(i) - float64(count-1)*0.5) * 0.088
				r0 := 0.036 + rng.float64()*0.010
				r1 := 0.034 + rng.float64()*0.010
				yaw := (rng.float64() - 0.5) * 0.10
				halfL := logLen * 0.5 * (0.90 + rng.float64()*0.14)
				p0 := mwhbVec3{lx - math.Sin(yaw)*halfL, ly, cz - math.Cos(yaw)*halfL}
				p1 := mwhbVec3{lx + math.Sin(yaw)*halfL, ly + (rng.float64()-0.5)*0.015, cz + math.Cos(yaw)*halfL}
				mats.load.addCylinder(p0, p1, r0, r1, 8, true, true)
			}
		}

	case "concrete":
		// Smooth slightly slumped wet gray concrete mortar filling the basin to ~78% depth.
		fillFrac := 0.78
		fy := d.botY + (d.topY-d.botY)*fillFrac
		hw := d.botHalfW*(1-fillFrac) + d.topHalfW*fillFrac - 0.015
		zb := d.botZBack*(1-fillFrac) + d.topZBack*fillFrac + 0.015
		zf := d.botZFront*(1-fillFrac) + d.topZFront*fillFrac - 0.015
		nx, nz := 8, 8
		grid := make([][]mwhbVec3, nz+1)
		for iz := 0; iz <= nz; iz++ {
			fz := float64(iz) / float64(nz)
			z := zb + (zf-zb)*fz
			grid[iz] = make([]mwhbVec3, nx+1)
			for ix := 0; ix <= nx; ix++ {
				fx := float64(ix) / float64(nx)
				x := -hw + 2*hw*fx
				edge := 4.0 * fx * (1.0 - fx) * 4.0 * fz * (1.0 - fz)
				ripple := 0.018*edge + 0.005*math.Sin(fx*9.0+fz*7.0)*edge
				grid[iz][ix] = mwhbVec3{x, fy + ripple, z}
			}
		}
		for iz := 0; iz < nz; iz++ {
			for ix := 0; ix < nx; ix++ {
				mats.load.addQuad(grid[iz][ix], grid[iz+1][ix], grid[iz+1][ix+1], grid[iz][ix+1])
			}
		}
	}

	// Resting miner's pickaxe across the ore tray for the mining style.
	if cfg.preset == "mining" {
		p0 := mwhbVec3{-0.26, d.topY + 0.04, cz - 0.14}
		p1 := mwhbVec3{0.34, d.topY + 0.18, cz + 0.18}
		mats.toolWood.addCylinder(p0, p1, 0.016, 0.018, 8, true, true)
		headCenter := mwhbAdd(mwhbMul(p0, 0.20), mwhbMul(p1, 0.80))
		// Curved double-ended pickaxe head.
		mats.metal.addBox(headCenter, 0.032, 0.024, 0.026)
		mats.metal.addCylinder(headCenter, mwhbAdd(headCenter, mwhbVec3{-0.06, -0.04, 0.20}), 0.020, 0.004, 6, false, true)
		mats.metal.addCylinder(headCenter, mwhbAdd(headCenter, mwhbVec3{0.06, -0.03, -0.18}), 0.020, 0.005, 6, false, true)
	}
}

func mwhbBuildLeaningShovel(mats *mwhbMaterials, d mwhbTrayDims) {
	// Shovel resting diagonally: blade inside front-right of tray, shaft leaning back over rear rim.
	bladeBase := mwhbVec3{0.06, d.botY + 0.08, (d.botZBack+d.botZFront)*0.5 + 0.12}
	handleTop := mwhbVec3{0.18, d.topY + 0.56, d.topZBack - 0.28}
	dir := mwhbNorm(mwhbSub(handleTop, bladeBase))
	ref := mwhbVec3{1, 0, 0}
	ux := mwhbNorm(mwhbCross(dir, ref))
	uy := mwhbCross(ux, dir)

	// Pointed steel spade blade.
	bladeTip := mwhbAdd(bladeBase, mwhbMul(dir, -0.20))
	bladeNeck := mwhbAdd(bladeBase, mwhbMul(dir, 0.04))
	bladeCenter := mwhbMul(mwhbAdd(bladeTip, bladeNeck), 0.5)
	mats.metal.addOrientedBox(bladeCenter, uy, ux, dir, 0.095, 0.007, 0.115)
	// Tapered shovel tip triangle prism.
	mats.metal.addCylinder(bladeBase, bladeTip, 0.075, 0.012, 4, true, true)
	// Steel ferrule socket collar.
	socketTop := mwhbAdd(bladeBase, mwhbMul(dir, 0.14))
	mats.metal.addCylinder(bladeNeck, socketTop, 0.022, 0.018, 8, true, true)
	// Wooden shaft.
	gripBase := mwhbAdd(handleTop, mwhbMul(dir, -0.10))
	mats.toolWood.addCylinder(socketTop, gripBase, 0.016, 0.015, 8, true, true)
	// D-grip handle at top.
	gripL := mwhbAdd(gripBase, mwhbMul(uy, -0.055))
	gripR := mwhbAdd(gripBase, mwhbMul(uy, 0.055))
	topL := mwhbAdd(handleTop, mwhbMul(uy, -0.055))
	topR := mwhbAdd(handleTop, mwhbMul(uy, 0.055))
	mats.metal.addCylinder(gripBase, gripL, 0.011, 0.011, 6, true, true)
	mats.metal.addCylinder(gripBase, gripR, 0.011, 0.011, 6, true, true)
	mats.metal.addCylinder(gripL, topL, 0.011, 0.011, 6, true, true)
	mats.metal.addCylinder(gripR, topR, 0.011, 0.011, 6, true, true)
	mats.toolWood.addCylinder(topL, topR, 0.014, 0.014, 8, true, true)
}

func mwhbBuildSpilledMound(mats *mwhbMaterials, rng *mwhbRNG) {
	// Spilled dirt and rubble heap resting on Y = 0 next to the tipped wheelbarrow (+X side).
	cx, cz := 0.58, 0.02
	rx, rz, peakH := 0.42, 0.48, 0.24
	lonSegs, latSegs := 18, 7
	pts := make([][]mwhbVec3, latSegs+1)
	p1 := rng.float64() * 6.28
	p2 := rng.float64() * 6.28
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		elev := v * math.Pi * 0.5
		rFrac := math.Cos(elev)
		yFrac := math.Sin(elev)
		pts[j] = make([]mwhbVec3, lonSegs+1)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i%lonSegs) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			bump := 1.0 + 0.14*math.Sin(3*theta+p1)*rFrac + 0.08*math.Cos(5*theta+p2)*yFrac
			px := cx + rx*rFrac*math.Cos(theta)*bump
			pz := cz + rz*rFrac*math.Sin(theta)*bump
			py := peakH * yFrac * bump
			if j == 0 {
				py = 0
			}
			pts[j][i] = mwhbVec3{px, py, pz}
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := pts[j][i]
			b := pts[j][i+1]
			cPt := pts[j+1][i+1]
			dPt := pts[j+1][i]
			mats.load.addTri(a, cPt, b, 0, 0, 1, 1, 1, 0)
			if j < latSegs-1 {
				mats.load.addTri(a, dPt, cPt, 0, 0, 0, 1, 1, 1)
			}
		}
	}
	// Scattered spilled stones around the mound.
	for k := 0; k < 12; k++ {
		ang := rng.float64() * 2.0 * math.Pi
		rad := 0.45 + rng.float64()*0.75
		sx := cx + rx*rad*math.Cos(ang)
		sz := cz + rz*rad*math.Sin(ang)
		sr := 0.025 + rng.float64()*0.032
		mats.accent.addRock(mwhbVec3{sx, sr * 0.65, sz}, sr*1.2, sr*0.75, sr, rng)
	}
}

func mwhbTransformSubmesh(s *mwhbSubmesh, fn func(mwhbVec3) mwhbVec3, nfn func(mwhbVec3) mwhbVec3) {
	for i := range s.positions {
		p := fn(mwhbVec3{float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)})
		s.positions[i] = math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)}
		n := mwhbNorm(nfn(mwhbVec3{float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)}))
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func mwhbRotateZ(v mwhbVec3, rad float64) mwhbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwhbVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mwhbRotateX(v mwhbVec3, rad float64) mwhbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwhbVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mwhbBuildWheelbarrow(opts mwhbOptions) (*scenemodel.Built, mwhbReport, error) {
	cfg, err := mwhbNormalizeOptions(opts)
	if err != nil {
		return nil, mwhbReport{}, err
	}

	mats := &mwhbMaterials{
		tray:     &mwhbSubmesh{},
		frame:    &mwhbSubmesh{},
		tire:     &mwhbSubmesh{},
		metal:    &mwhbSubmesh{},
		load:     &mwhbSubmesh{},
		toolWood: &mwhbSubmesh{},
		accent:   &mwhbSubmesh{},
	}
	rng := mwhbNewRNG(cfg.seed)

	// Tray dimensions and wheel radius tuned per style.
	wheelR := 0.20
	dims := mwhbTrayDims{
		botY:      0.34,
		topY:      0.66,
		botZBack:  -0.36,
		botZFront: 0.26,
		topZBack:  -0.44,
		topZFront: 0.52,
		botHalfW:  0.22,
		topHalfW:  0.31,
		wallThick: 0.012,
	}
	switch cfg.preset {
	case "medieval":
		wheelR = 0.22
		dims.botY = 0.35
		dims.topY = 0.65
		dims.topZFront = 0.44
		dims.botHalfW = 0.21
		dims.topHalfW = 0.28
	case "garden":
		wheelR = 0.18
		dims.botY = 0.32
		dims.topY = 0.70
		dims.botHalfW = 0.25
		dims.topHalfW = 0.34
	case "mining":
		wheelR = 0.21
		dims.botY = 0.35
		dims.topY = 0.69
		dims.wallThick = 0.018
	}

	// Build tray.
	if cfg.preset == "medieval" {
		mwhbBuildMedievalTray(mats, dims, rng)
	} else {
		mwhbBuildPressedTray(mats, dims, cfg.preset == "mining")
	}

	// Build chassis, handles, legs, and wheel(s).
	mwhbBuildChassisAndLegs(mats, cfg, dims, wheelR)

	// Build tray load (for tipped style, put a partial remnant in tray plus a large spilled mound on the ground).
	if cfg.preset != "tipped" {
		mwhbBuildLoad(mats, cfg, dims, rng)
	}

	// Optional leaning shovel.
	if cfg.shovel {
		mwhbBuildLeaningShovel(mats, dims)
	}

	allSubs := []*mwhbSubmesh{
		mats.tray, mats.frame, mats.tire, mats.metal, mats.load, mats.toolWood, mats.accent,
	}

	// For tipped style, roll the wheelbarrow ~80 degrees onto its right (+X) side and pitch slightly forward,
	// ground it on Y=0, then place the spilled dirt/stone mound beside the open tray.
	if cfg.preset == "tipped" {
		rollRad := -80.0 * math.Pi / 180.0
		pitchRad := 6.0 * math.Pi / 180.0
		xform := func(v mwhbVec3) mwhbVec3 {
			return mwhbRotateX(mwhbRotateZ(v, rollRad), pitchRad)
		}
		for _, sub := range allSubs {
			mwhbTransformSubmesh(sub, xform, xform)
		}
		// Ground the tipped barrow to Y = 0 before adding the ground-level spilled mound.
		minY := math.Inf(1)
		for _, sub := range allSubs {
			for _, p := range sub.positions {
				if float64(p.Y) < minY {
					minY = float64(p.Y)
				}
			}
		}
		if !math.IsInf(minY, 1) {
			for _, sub := range allSubs {
				for i := range sub.positions {
					sub.positions[i].Y -= float32(minY)
				}
			}
		}
		if cfg.load != "none" {
			mwhbBuildSpilledMound(mats, rng)
		}
	}

	// Apply uniform scale and exact grounding to Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for i := range sub.positions {
			sub.positions[i].X *= float32(cfg.scale)
			sub.positions[i].Y *= float32(cfg.scale)
			sub.positions[i].Z *= float32(cfg.scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y -= float32(minY)
			}
		}
	}

	// Build PBR materials.
	trayRGB, trayRough, trayMetal := mwhbTrayMaterialParams(cfg.color)
	frameRGB, frameRough, frameMetal := mwhbFrameMaterialParams(cfg.preset)
	tireRGB, tireRough, tireMetal := mwhbTireMaterialParams(cfg.preset)
	metalRGB, metalRough, metalMetal := mwhbHardwareMaterialParams(cfg.preset)
	loadRGB, loadRough, loadMetal := mwhbLoadMaterialParams(cfg.load)
	accentRGB, accentRough, accentMetal := mwhbAccentMaterialParams(cfg.preset)

	matDefs := []struct {
		sub *mwhbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.tray,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_tray",
				BaseColor: mwhbVec4(trayRGB),
				Roughness: trayRough,
				Metallic:  trayMetal,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_frame",
				BaseColor: mwhbVec4(frameRGB),
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			sub: mats.tire,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_tire",
				BaseColor: mwhbVec4(tireRGB),
				Roughness: tireRough,
				Metallic:  tireMetal,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_hardware",
				BaseColor: mwhbVec4(metalRGB),
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			sub: mats.load,
			mat: scenemodel.Material{
				Name:        "wheelbarrow_load_" + cfg.load,
				DoubleSided: true,
				BaseColor:   mwhbVec4(loadRGB),
				Roughness:   loadRough,
				Metallic:    loadMetal,
			},
		},
		{
			sub: mats.toolWood,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_tool_wood",
				BaseColor: mwhbVec4(mwhbHexLinear("#9c7248")),
				Roughness: 0.76,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "wheelbarrow_accent",
				BaseColor: mwhbVec4(accentRGB),
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wheelbarrow")
	if err := root.AddChild(node); err != nil {
		return nil, mwhbReport{}, fmt.Errorf("gen mesh wheelbarrow: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wheelbarrow": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "wheelbarrow",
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

	rep := mwhbReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Load:      cfg.load,
		Shovel:    cfg.shovel,
		Color:     cfg.color,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwhbCleanVec3(bMin),
		BoundsMax: mwhbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwhbWriteGLB(outPath string, opts mwhbOptions) (mwhbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwhbReport{}, errors.New("gen mesh wheelbarrow: output path is required")
	}
	built, rep, err := mwhbBuildWheelbarrow(opts)
	if err != nil {
		return mwhbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwhbReport{}, fmt.Errorf("gen mesh wheelbarrow: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwhbReport{}, fmt.Errorf("gen mesh wheelbarrow: mkdir: %w", err)
	}
	if err := mwhbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwhbReport{}, fmt.Errorf("gen mesh wheelbarrow: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwhbTrayMaterialParams(color string) ([3]float64, float32, float32) {
	switch color {
	case "red":
		return mwhbHexLinear("#b82924"), 0.42, 0.35
	case "yellow":
		return mwhbHexLinear("#d9a41a"), 0.44, 0.32
	case "wood":
		return mwhbHexLinear("#7a5230"), 0.82, 0.02
	case "rusted":
		return mwhbHexLinear("#6e3c24"), 0.78, 0.55
	default: // blue
		return mwhbHexLinear("#1f5c99"), 0.40, 0.36
	}
}

func mwhbFrameMaterialParams(preset string) ([3]float64, float32, float32) {
	switch preset {
	case "medieval":
		return mwhbHexLinear("#6b492c"), 0.84, 0.02
	case "steel":
		return mwhbHexLinear("#b58d5c"), 0.74, 0.02
	case "mining":
		return mwhbHexLinear("#3d3530"), 0.68, 0.72
	default:
		return mwhbHexLinear("#2b3036"), 0.46, 0.78
	}
}

func mwhbTireMaterialParams(preset string) ([3]float64, float32, float32) {
	if preset == "medieval" || preset == "mining" {
		return mwhbHexLinear("#3a3d40"), 0.52, 0.85
	}
	return mwhbHexLinear("#1c1e21"), 0.88, 0.02
}

func mwhbHardwareMaterialParams(preset string) ([3]float64, float32, float32) {
	if preset == "medieval" || preset == "mining" {
		return mwhbHexLinear("#4b4f54"), 0.54, 0.84
	}
	return mwhbHexLinear("#aeb6bf"), 0.34, 0.86
}

func mwhbLoadMaterialParams(load string) ([3]float64, float32, float32) {
	switch load {
	case "bricks":
		return mwhbHexLinear("#a8422d"), 0.84, 0.02
	case "ore":
		return mwhbHexLinear("#484c54"), 0.62, 0.45
	case "logs":
		return mwhbHexLinear("#6e4b2e"), 0.86, 0.02
	case "concrete":
		return mwhbHexLinear("#878b8e"), 0.58, 0.05
	default: // dirt
		return mwhbHexLinear("#523a28"), 0.92, 0.02
	}
}

func mwhbAccentMaterialParams(preset string) ([3]float64, float32, float32) {
	switch preset {
	case "garden":
		return mwhbHexLinear("#d15b47"), 0.76, 0.02
	case "mining":
		return mwhbHexLinear("#c49a3a"), 0.36, 0.78
	default:
		return mwhbHexLinear("#6b6862"), 0.86, 0.04
	}
}

func mwhbVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: 1.0,
	}
}

func mwhbHexLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	parseByte := func(sub string) float64 {
		var v uint8
		for i := 0; i < 2; i++ {
			c := sub[i]
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		return mwhbSRGBToLinear(float64(v) / 255.0)
	}
	return [3]float64{parseByte(s[0:2]), parseByte(s[2:4]), parseByte(s[4:6])}
}

func mwhbSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mwhbRNG struct {
	state uint64
}

func mwhbNewRNG(seed int64) *mwhbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwhbRNG{state: s}
}

func (r *mwhbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwhbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mwhbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwhbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwhbCleanZero(v[0]), mwhbCleanZero(v[1]), mwhbCleanZero(v[2])}
}

func mwhbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwhbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwheelbarrow-*.tmp")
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
