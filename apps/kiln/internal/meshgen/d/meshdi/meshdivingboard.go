package meshdi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MeshdivingboardCommand = &clikit.Command{
	Name:    "meshdivingboard",
	Summary: "Generate procedural diving board, platform tower, starting block, lifeguard chair, and waterpark jump GLBs (springboard, tower, backyard, startingblock, lifeguard, waterpark)",
	Define:  mdvbDefine,
}

const (
	mdvbDefaultPreset   = "springboard"
	mdvbDefaultScale    = 1.0
	mdvbDefaultTiers    = 3
	mdvbDefaultRails    = true
	mdvbDefaultFulcrum  = true
	mdvbDefaultMaterial = ""
	mdvbDefaultSeed     = int64(1)
)

type mdvbOptions struct {
	Preset         string
	Scale          float64
	PlatformHeight float64
	Tiers          int
	Rails          bool
	Fulcrum        bool
	Material       string
	Seed           int64
}

type mdvbReport struct {
	Output         string     `json:"output"`
	Preset         string     `json:"preset"`
	Material       string     `json:"material"`
	Scale          float64    `json:"scale"`
	PlatformHeight float64    `json:"platformHeight"`
	Tiers          int        `json:"tiers"`
	Rails          bool       `json:"rails"`
	Fulcrum        bool       `json:"fulcrum"`
	Seed           int64      `json:"seed"`
	Vertices       int        `json:"vertices"`
	Triangles      int        `json:"triangles"`
	Submeshes      int        `json:"submeshes"`
	BoundsMin      [3]float64 `json:"boundsMin"`
	BoundsMax      [3]float64 `json:"boundsMax"`
}

type mdvbResult struct {
	clikit.Result
	mdvbReport
}

func mdvbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath        string
		preset         string
		scale          float64
		platformHeight float64
		tiers          int
		rails          bool
		fulcrum        bool
		material       string
		seed           int64
		asJSON         bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", mdvbDefaultPreset, "diving prop `preset`: springboard, tower, backyard, startingblock, lifeguard, or waterpark")
	fs.Float64Var(&scale, "scale", mdvbDefaultScale, "uniform scale `factor` (> 0)")
	fs.Float64Var(&platformHeight, "platform-height", 0, "platform or board elevation `height` in meters (0 uses preset default)")
	fs.IntVar(&tiers, "tiers", mdvbDefaultTiers, "number of diving platform `tiers` for tower preset (1..3)")
	fs.BoolVar(&rails, "rails", mdvbDefaultRails, "include safety handrails and guardrails")
	fs.BoolVar(&fulcrum, "fulcrum", mdvbDefaultFulcrum, "include adjustable fulcrum wheel or track-start wedge adjuster")
	fs.StringVar(&material, "material", mdvbDefaultMaterial, "primary structural `material`: concrete, steel, fiberglass, or wood (empty uses preset default)")
	fs.Int64Var(&seed, "seed", mdvbDefaultSeed, "deterministic PRNG `seed` for subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh divingboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh divingboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mdvbValidPreset(preset) {
			return clikit.Usagef("-preset must be springboard, tower, backyard, startingblock, lifeguard, or waterpark, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(platformHeight) || math.IsInf(platformHeight, 0) || platformHeight < 0 {
			return clikit.Usagef("-platform-height must be finite and >= 0, got %v", platformHeight)
		}
		if tiers < 1 || tiers > 3 {
			return clikit.Usagef("-tiers must be in [1, 3], got %d", tiers)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mdvbValidMaterial(material) {
			return clikit.Usagef("-material must be concrete, steel, fiberglass, or wood, got %q", material)
		}

		opts := mdvbOptions{
			Preset:         preset,
			Scale:          scale,
			PlatformHeight: platformHeight,
			Tiers:          tiers,
			Rails:          rails,
			Fulcrum:        fulcrum,
			Material:       material,
			Seed:           seed,
		}

		rep, err := mdvbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdvbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdivingboard"},
			mdvbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, material=%s, height=%.2fm, scale=%.2f, tiers=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Material, rep.PlatformHeight, rep.Scale, rep.Tiers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdvbValidPreset(p string) bool {
	switch p {
	case "springboard", "tower", "backyard", "startingblock", "lifeguard", "waterpark":
		return true
	default:
		return false
	}
}

func mdvbValidMaterial(m string) bool {
	switch m {
	case "concrete", "steel", "fiberglass", "wood":
		return true
	default:
		return false
	}
}

func mdvbDefaultHeightForPreset(preset string) float64 {
	switch preset {
	case "springboard":
		return 3.0
	case "tower":
		return 10.0
	case "backyard":
		return 0.65
	case "startingblock":
		return 0.75
	case "lifeguard":
		return 1.85
	case "waterpark":
		return 4.5
	default:
		return 3.0
	}
}

func mdvbDefaultMaterialForPreset(preset string) string {
	switch preset {
	case "springboard", "tower":
		return "concrete"
	case "backyard", "startingblock":
		return "fiberglass"
	case "lifeguard":
		return "steel"
	case "waterpark":
		return "wood"
	default:
		return "concrete"
	}
}

type mdvbConfig struct {
	preset         string
	material       string
	scale          float64
	platformHeight float64
	tiers          int
	rails          bool
	fulcrum        bool
	seed           int64
}

func mdvbResolveConfig(opts mdvbOptions) (mdvbConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdvbDefaultPreset
	}
	if !mdvbValidPreset(preset) {
		return mdvbConfig{}, fmt.Errorf("gen mesh divingboard: unknown preset %q", preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mdvbDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mdvbConfig{}, fmt.Errorf("gen mesh divingboard: invalid scale %v", scale)
	}
	height := opts.PlatformHeight
	if height == 0 {
		height = mdvbDefaultHeightForPreset(preset)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mdvbConfig{}, fmt.Errorf("gen mesh divingboard: invalid platform-height %v", height)
	}
	tiers := opts.Tiers
	if tiers == 0 {
		tiers = mdvbDefaultTiers
	}
	if tiers < 1 || tiers > 3 {
		return mdvbConfig{}, fmt.Errorf("gen mesh divingboard: tiers must be in [1, 3], got %d", tiers)
	}
	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mdvbDefaultMaterialForPreset(preset)
	}
	if !mdvbValidMaterial(mat) {
		return mdvbConfig{}, fmt.Errorf("gen mesh divingboard: unknown material %q", mat)
	}
	return mdvbConfig{
		preset:         preset,
		material:       mat,
		scale:          scale,
		platformHeight: height,
		tiers:          tiers,
		rails:          opts.Rails,
		fulcrum:        opts.Fulcrum,
		seed:           opts.Seed,
	}, nil
}

// mdvbRNG is a deterministic SplitMix64 PRNG.
type mdvbRNG struct {
	state uint64
}

func mdvbNewRNG(seed int64) *mdvbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdvbRNG{state: s}
}

func (r *mdvbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdvbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdvbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdvbVec3 struct {
	x, y, z float64
}

func mdvbAdd(a, b mdvbVec3) mdvbVec3              { return mdvbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdvbSub(a, b mdvbVec3) mdvbVec3              { return mdvbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdvbScaleVec(a mdvbVec3, s float64) mdvbVec3 { return mdvbVec3{a.x * s, a.y * s, a.z * s} }

func mdvbCross(a, b mdvbVec3) mdvbVec3 {
	return mdvbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdvbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mdvbUnit(a mdvbVec3) mdvbVec3 {
	nx, ny, nz := mdvbNormalize3(a.x, a.y, a.z)
	return mdvbVec3{nx, ny, nz}
}

func mdvbLen(a mdvbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mdvbOrthoBasis(axis mdvbVec3) (mdvbVec3, mdvbVec3, mdvbVec3) {
	w := mdvbUnit(axis)
	ref := mdvbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdvbVec3{1, 0, 0}
	}
	u := mdvbUnit(mdvbCross(ref, w))
	v := mdvbUnit(mdvbCross(w, u))
	return u, v, w
}

// mdvbSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mdvbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdvbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdvbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdvbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdvbSubmesh) addQuad(a, b, c, d, n mdvbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *mdvbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mdvbVec3{x0, y0, z1}, mdvbVec3{x1, y0, z1}, mdvbVec3{x1, y1, z1}, mdvbVec3{x0, y1, z1}, mdvbVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mdvbVec3{x1, y0, z0}, mdvbVec3{x0, y0, z0}, mdvbVec3{x0, y1, z0}, mdvbVec3{x1, y1, z0}, mdvbVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mdvbVec3{x1, y0, z1}, mdvbVec3{x1, y0, z0}, mdvbVec3{x1, y1, z0}, mdvbVec3{x1, y1, z1}, mdvbVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mdvbVec3{x0, y0, z0}, mdvbVec3{x0, y0, z1}, mdvbVec3{x0, y1, z1}, mdvbVec3{x0, y1, z0}, mdvbVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mdvbVec3{x0, y1, z1}, mdvbVec3{x1, y1, z1}, mdvbVec3{x1, y1, z0}, mdvbVec3{x0, y1, z0}, mdvbVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mdvbVec3{x0, y0, z0}, mdvbVec3{x1, y0, z0}, mdvbVec3{x1, y0, z1}, mdvbVec3{x0, y0, z1}, mdvbVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addTaperedBox appends a vertical frustum/tapered block from y0 to y1.
func (m *mdvbSubmesh) addTaperedBox(cx, y0, cz, sx0, sz0, cx1, y1, cz1, sx1, sz1 float64) {
	if y1 <= y0+1e-6 {
		return
	}
	b0 := mdvbVec3{cx - sx0*0.5, y0, cz - sz0*0.5}
	b1 := mdvbVec3{cx + sx0*0.5, y0, cz - sz0*0.5}
	b2 := mdvbVec3{cx + sx0*0.5, y0, cz + sz0*0.5}
	b3 := mdvbVec3{cx - sx0*0.5, y0, cz + sz0*0.5}

	t0 := mdvbVec3{cx1 - sx1*0.5, y1, cz1 - sz1*0.5}
	t1 := mdvbVec3{cx1 + sx1*0.5, y1, cz1 - sz1*0.5}
	t2 := mdvbVec3{cx1 + sx1*0.5, y1, cz1 + sz1*0.5}
	t3 := mdvbVec3{cx1 - sx1*0.5, y1, cz1 + sz1*0.5}

	h := y1 - y0
	face := func(a, b, c, d mdvbVec3, uw, vh float64) {
		n := mdvbUnit(mdvbCross(mdvbSub(b, a), mdvbSub(d, a)))
		m.addQuad(a, b, c, d, n, 0, 0, uw, vh)
	}
	// Sides
	face(b3, b2, t2, t3, sx0, h) // +Z
	face(b1, b0, t0, t1, sx0, h) // -Z
	face(b2, b1, t1, t2, sz0, h) // +X
	face(b0, b3, t3, t0, sz0, h) // -X
	// Top and bottom
	m.addQuad(t3, t2, t1, t0, mdvbVec3{0, 1, 0}, 0, 0, sx1, sz1)
	m.addQuad(b0, b1, b2, b3, mdvbVec3{0, -1, 0}, 0, 0, sx0, sz0)
}

// addBeam appends an oriented rectangular beam from p0 to p1 with cross-section (width, height).
func (m *mdvbSubmesh) addBeam(p0, p1 mdvbVec3, width, height float64) {
	axis := mdvbSub(p1, p0)
	length := mdvbLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mdvbOrthoBasis(axis)
	hu := mdvbScaleVec(u, width*0.5)
	hv := mdvbScaleVec(v, height*0.5)

	c00 := mdvbSub(mdvbSub(p0, hu), hv)
	c10 := mdvbSub(mdvbAdd(p0, hu), hv)
	c11 := mdvbAdd(mdvbAdd(p0, hu), hv)
	c01 := mdvbAdd(mdvbSub(p0, hu), hv)

	d00 := mdvbSub(mdvbSub(p1, hu), hv)
	d10 := mdvbSub(mdvbAdd(p1, hu), hv)
	d11 := mdvbAdd(mdvbAdd(p1, hu), hv)
	d01 := mdvbAdd(mdvbSub(p1, hu), hv)

	negU := mdvbScaleVec(u, -1)
	negV := mdvbScaleVec(v, -1)
	negW := mdvbScaleVec(w, -1)

	m.addQuad(c00, c10, d10, d00, negV, 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c01, c00, d00, d01, negU, 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, negW, 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

// addCylinder appends a cylinder/frustum between p0 and p1 with radii r0, r1.
func (m *mdvbSubmesh) addCylinder(p0, p1 mdvbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mdvbSub(p1, p0)
	length := mdvbLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mdvbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mdvbAdd(mdvbScaleVec(u, ca), mdvbScaleVec(v, sa))
		norm := mdvbUnit(mdvbAdd(radDir, mdvbScaleVec(w, slope)))
		q0 := mdvbAdd(p0, mdvbScaleVec(radDir, r0))
		q1 := mdvbAdd(p1, mdvbScaleVec(radDir, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, norm.x, norm.y, norm.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, norm.x, norm.y, norm.z, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mdvbScaleVec(w, -1)
		ci := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capIdx := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := mdvbAdd(p0, mdvbScaleVec(mdvbAdd(mdvbScaleVec(u, ca), mdvbScaleVec(v, sa)), r0))
			capIdx[i] = m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, capIdx[i+1], capIdx[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		ci := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capIdx := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := mdvbAdd(p1, mdvbScaleVec(mdvbAdd(mdvbScaleVec(u, ca), mdvbScaleVec(v, sa)), r1))
			capIdx[i] = m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, capIdx[i], capIdx[i+1])
		}
	}
}

// addTorus appends a torus centered at center whose hole axis is axis.
func (m *mdvbSubmesh) addTorus(center, axis mdvbVec3, majorR, minorR float64, segU, segV int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if segU < 8 {
		segU = 8
	}
	if segV < 6 {
		segV = 6
	}
	u, v, w := mdvbOrthoBasis(axis)
	grid := make([][]uint32, segU+1)
	for i := 0; i <= segU; i++ {
		tu := float64(i) / float64(segU)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mdvbAdd(mdvbScaleVec(u, ct), mdvbScaleVec(v, st))
		ringCenter := mdvbAdd(center, mdvbScaleVec(rad, majorR))
		grid[i] = make([]uint32, segV+1)
		for j := 0; j <= segV; j++ {
			tv := float64(j) / float64(segV)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mdvbAdd(mdvbScaleVec(rad, cp), mdvbScaleVec(w, sp))
			p := mdvbAdd(ringCenter, mdvbScaleVec(n, minorR))
			grid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < segU; i++ {
		for j := 0; j < segV; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addTubePath appends a continuous segmented tube along a polyline.
func (m *mdvbSubmesh) addTubePath(pts []mdvbVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		cap0 := i == 0
		cap1 := i == len(pts)-2
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, cap0, cap1)
	}
}

type mdvbMats struct {
	structure *mdvbSubmesh // architectural concrete / steel / fiberglass / wood
	stainless *mdvbSubmesh // brushed stainless steel rails, ladders, axles, poles
	tread     *mdvbSubmesh // non-slip blue/white textured board tread
	aluminum  *mdvbSubmesh // ribbed aluminum springboard / starting block wedge
	safety    *mdvbSubmesh // bright red/orange safety gear, fulcrum wheel, life ring
	tile      *mdvbSubmesh // pool-deck ceramic tile coping trim
}

func mdvbNewMats() *mdvbMats {
	return &mdvbMats{
		structure: &mdvbSubmesh{},
		stainless: &mdvbSubmesh{},
		tread:     &mdvbSubmesh{},
		aluminum:  &mdvbSubmesh{},
		safety:    &mdvbSubmesh{},
		tile:      &mdvbSubmesh{},
	}
}

func (ms *mdvbMats) all() []*mdvbSubmesh {
	return []*mdvbSubmesh{ms.structure, ms.stainless, ms.tread, ms.aluminum, ms.safety, ms.tile}
}

// applyScaleAndGround scales all vertices uniformly and shifts Y so minY == 0.
func (ms *mdvbMats) applyScaleAndGround(scale float64) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

// mdvbBuildSpringboard builds a 3-meter Olympic competition springboard diving stand.
// +Z faces the pool (cantilever direction); -Z is the rear ladder side.
func mdvbBuildSpringboard(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	h := cfg.platformHeight
	baseH := 0.12
	standTopY := h - 0.16
	if standTopY < baseH+0.35 {
		standTopY = baseH + 0.35
	}

	// Grounded pool-deck coping and ceramic tile trim pad.
	ms.tile.addBox(0, baseH*0.5, -0.35, 1.55, baseH, 3.10)
	ms.tile.addBox(0, baseH+0.025, 1.05, 1.65, 0.05, 0.34) // front pool coping edge

	// Architectural tapered pedestal stand.
	pedH := standTopY - baseH
	ms.structure.addTaperedBox(0, baseH, -0.45, 0.92, 2.25, 0, standTopY, -0.25, 0.78, 2.65)
	// Front cantilever haunch supporting the fulcrum carriage.
	ms.structure.addTaperedBox(0, baseH+pedH*0.42, 0.55, 0.72, 0.65, 0, standTopY, 0.92, 0.78, 0.95)
	// Top deck slab overhanging slightly.
	deckThick := 0.14
	deckY := standTopY + deckThick*0.5
	ms.structure.addBox(0, deckY, -0.10, 0.92, deckThick, 3.05)
	// Non-slip platform top mat behind the board anchor.
	ms.tread.addBox(0, standTopY+deckThick+0.012, -1.10, 0.78, 0.024, 0.95)

	// Rear stainless-steel access ladder climbing from y=baseH to standTopY+deckThick.
	ladBotZ := -2.05
	ladTopZ := -1.55
	ladHalfW := 0.24
	ladTopY := standTopY + deckThick + 0.72
	for _, side := range []float64{-1, 1} {
		x := side * ladHalfW
		// Angled main stringer + top curved return onto the stand.
		ms.stainless.addTubePath([]mdvbVec3{
			{x, baseH, ladBotZ},
			{x, standTopY + deckThick, ladTopZ},
			{x, ladTopY, ladTopZ},
			{x, ladTopY, ladTopZ + 0.38},
			{x, standTopY + deckThick, ladTopZ + 0.38},
		}, 0.024, 10)
	}
	rungCount := int(math.Max(3, math.Round((standTopY-baseH)/0.30)))
	for i := 1; i <= rungCount; i++ {
		t := float64(i) / float64(rungCount+1)
		ry := baseH + t*(standTopY+deckThick-baseH)
		rz := ladBotZ + t*(ladTopZ-ladBotZ)
		ms.stainless.addCylinder(mdvbVec3{-ladHalfW, ry, rz}, mdvbVec3{ladHalfW, ry, rz}, 0.018, 0.018, 8, true, true)
		ms.tread.addBox(0, ry+0.016, rz, ladHalfW*1.65, 0.012, 0.045)
	}

	// Board hinge anchor at rear of deck.
	boardLen := 4.80
	boardW := 0.50
	boardThick := 0.055
	hingeZ := -1.32
	boardBaseY := standTopY + deckThick + 0.09
	ms.aluminum.addBox(0, standTopY+deckThick+0.045, hingeZ, 0.58, 0.09, 0.24)
	ms.stainless.addCylinder(mdvbVec3{-0.32, standTopY + deckThick + 0.06, hingeZ}, mdvbVec3{0.32, standTopY + deckThick + 0.06, hingeZ}, 0.026, 0.026, 10, true, true)

	// Adjustable fulcrum carriage and handwheel.
	fulcrumZ := 0.65 + rng.rangeF(-0.12, 0.12)
	if cfg.fulcrum {
		// Twin gear-rack slide rails along the deck.
		for _, side := range []float64{-1, 1} {
			ms.aluminum.addBox(side*0.33, standTopY+deckThick+0.035, 0.45, 0.07, 0.07, 1.35)
		}
		// Fulcrum roller bar supporting the underside of the springboard.
		rollerY := boardBaseY - 0.055
		ms.stainless.addCylinder(mdvbVec3{-0.36, rollerY, fulcrumZ}, mdvbVec3{0.36, rollerY, fulcrumZ}, 0.042, 0.042, 14, true, true)
		ms.tread.addCylinder(mdvbVec3{-0.26, rollerY, fulcrumZ}, mdvbVec3{0.26, rollerY, fulcrumZ}, 0.048, 0.048, 14, true, true)
		// Side gear housing and bright red/orange spoked fulcrum adjustment wheel.
		wheelX := 0.44
		ms.aluminum.addBox(0.36, rollerY, fulcrumZ, 0.10, 0.14, 0.20)
		ms.stainless.addCylinder(mdvbVec3{0.32, rollerY, fulcrumZ}, mdvbVec3{wheelX + 0.04, rollerY, fulcrumZ}, 0.022, 0.022, 10, true, true)
		ms.safety.addTorus(mdvbVec3{wheelX, rollerY, fulcrumZ}, mdvbVec3{1, 0, 0}, 0.20, 0.024, 20, 10)
		for k := 0; k < 4; k++ {
			ang := float64(k) * math.Pi * 0.25
			dy, dz := math.Cos(ang)*0.19, math.Sin(ang)*0.19
			ms.stainless.addCylinder(
				mdvbVec3{wheelX, rollerY - dy, fulcrumZ - dz},
				mdvbVec3{wheelX, rollerY + dy, fulcrumZ + dz},
				0.012, 0.012, 8, true, true,
			)
		}
	} else {
		// Fixed rubber fulcrum block when -fulcrum=false.
		ms.tread.addBox(0, boardBaseY-0.05, fulcrumZ, 0.56, 0.08, 0.14)
	}

	// Cantilevered flexible ribbed aluminum springboard with gentle upward camber.
	segs := 14
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		z0 := hingeZ + t0*boardLen
		z1 := hingeZ + t1*boardLen
		// Slight springboard flex arch and tip taper.
		y0 := boardBaseY + 0.035*math.Sin(t0*math.Pi*0.85)
		y1 := boardBaseY + 0.035*math.Sin(t1*math.Pi*0.85)
		thick := boardThick * (1.0 - 0.35*t0)
		ms.aluminum.addBeam(mdvbVec3{0, y0, z0}, mdvbVec3{0, y1, z1}, boardW, thick)
		// Non-slip blue tread on top surface.
		ms.tread.addBeam(mdvbVec3{0, y0 + thick*0.5 + 0.008, z0}, mdvbVec3{0, y1 + thick*0.5 + 0.008, z1}, boardW*0.88, 0.014)
	}
	// Longitudinal underside aluminum stiffening ribs.
	for _, rx := range []float64{-0.18, -0.06, 0.06, 0.18} {
		ms.aluminum.addBeam(
			mdvbVec3{rx, boardBaseY - 0.032, hingeZ + 0.15},
			mdvbVec3{rx, boardBaseY + 0.005, hingeZ + boardLen*0.78},
			0.024, 0.028,
		)
	}
	// Red safety tip marker stripe at front edge of board.
	tipZ := hingeZ + boardLen
	tipY := boardBaseY + 0.035*math.Sin(0.85*math.Pi)
	ms.safety.addBox(0, tipY+0.022, tipZ-0.06, boardW*0.92, 0.018, 0.11)

	// Optional chrome/stainless safety handrails on both sides of the stand.
	if cfg.rails {
		railH := 0.96
		railZ0 := -1.52
		railZ1 := 1.22
		deckTopY := standTopY + deckThick
		for _, side := range []float64{-1, 1} {
			rx := side * 0.44
			// Top rail with front downward return loop.
			ms.stainless.addTubePath([]mdvbVec3{
				{rx, deckTopY, railZ0},
				{rx, deckTopY + railH, railZ0},
				{rx, deckTopY + railH, railZ1},
				{rx, deckTopY + railH*0.55, railZ1 + 0.16},
				{rx, deckTopY, railZ1},
			}, 0.022, 10)
			// Mid-rail.
			ms.stainless.addCylinder(
				mdvbVec3{rx, deckTopY + railH*0.50, railZ0},
				mdvbVec3{rx, deckTopY + railH*0.50, railZ1},
				0.016, 0.016, 8, true, true,
			)
			// Intermediate vertical stanchions.
			for _, sz := range []float64{-0.80, -0.05, 0.68} {
				ms.stainless.addCylinder(
					mdvbVec3{rx, deckTopY, sz},
					mdvbVec3{rx, deckTopY + railH, sz},
					0.018, 0.018, 8, true, true,
				)
			}
		}
	}
}

// mdvbBuildTower builds a multi-tier architectural concrete Olympic diving platform tower.
func mdvbBuildTower(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	topH := cfg.platformHeight
	if topH < 2.5 {
		topH = 2.5
	}
	baseH := 0.24

	// Pool-deck ceramic tile foundation plinth.
	ms.tile.addBox(0, baseH*0.5, -0.60, 4.40, baseH, 5.20)
	ms.tile.addBox(0, baseH+0.03, 1.85, 4.50, 0.06, 0.36)

	// Sculpted architectural central core spine with rear stair shaft.
	coreTopY := topH - 0.18
	ms.structure.addTaperedBox(0, baseH, -1.15, 2.30, 2.60, 0, coreTopY, -0.95, 1.85, 2.15)
	// Side architectural concrete buttress fins.
	for _, side := range []float64{-1, 1} {
		ms.structure.addTaperedBox(side*1.28, baseH, -1.35, 0.32, 1.85, side*1.02, coreTopY*0.92, -1.15, 0.24, 1.20)
	}

	// Compute tier elevations (e.g., 5m / 7.5m / 10m for 3 tiers at 10m).
	var tierFracs []float64
	switch cfg.tiers {
	case 1:
		tierFracs = []float64{1.0}
	case 2:
		tierFracs = []float64{0.60, 1.0}
	default:
		tierFracs = []float64{0.50, 0.75, 1.0}
	}

	// Lateral offsets for lower tiers so divers have unobstructed drop zones.
	tierOffsets := []float64{-1.25, 1.25, 0.0}
	if cfg.tiers == 1 {
		tierOffsets = []float64{0.0}
	} else if cfg.tiers == 2 {
		tierOffsets = []float64{-1.15, 0.0}
	}

	// Build each cantilevered platform slab.
	for idx, frac := range tierFracs {
		py := topH * frac
		if py < baseH+0.8 {
			py = baseH + 0.8
		}
		ox := tierOffsets[idx]
		platW := 2.10
		if idx == len(tierFracs)-1 {
			platW = 2.40 // widest top Olympic 10m platform
		}
		platLen := 4.40 + 0.25*float64(idx)
		slabThick := 0.26
		zCenter := 0.35 + 0.20*float64(idx)

		// Cantilevered structural concrete slab.
		ms.structure.addBox(ox, py-slabThick*0.5, zCenter, platW, slabThick, platLen)
		// Tapered underside haunch connecting back to core.
		ms.structure.addTaperedBox(ox*0.55, py-slabThick-0.55, -0.55, platW*0.72, 1.45, ox, py-slabThick, zCenter-0.35, platW*0.94, platLen*0.72)

		// Non-slip blue tread mat across top of platform.
		ms.tread.addBox(ox, py+0.015, zCenter+0.05, platW-0.18, 0.03, platLen-0.22)
		// Bright red/orange front diving edge safety strip.
		frontZ := zCenter + platLen*0.5
		ms.safety.addBox(ox, py+0.018, frontZ-0.08, platW-0.16, 0.032, 0.14)
		// Brushed stainless edge trim along sides.
		for _, side := range []float64{-1, 1} {
			ms.aluminum.addBox(ox+side*(platW*0.5+0.015), py-slabThick*0.5, zCenter, 0.03, slabThick*0.85, platLen)
		}

		// Optional perimeter safety guardrails (sides and rear, leaving front open).
		if cfg.rails {
			railH := 1.05
			rearZ := zCenter - platLen*0.5 + 0.08
			sideFrontZ := frontZ - 0.85 // stop rails short of the front jump edge
			for _, side := range []float64{-1, 1} {
				rx := ox + side*(platW*0.5-0.07)
				// Top and mid side rails.
				ms.stainless.addCylinder(mdvbVec3{rx, py + railH, rearZ}, mdvbVec3{rx, py + railH, sideFrontZ}, 0.024, 0.024, 10, true, true)
				ms.stainless.addCylinder(mdvbVec3{rx, py + railH*0.52, rearZ}, mdvbVec3{rx, py + railH*0.52, sideFrontZ}, 0.016, 0.016, 8, true, true)
				// Stanchions along side.
				posts := 4
				for p := 0; p < posts; p++ {
					t := float64(p) / float64(posts-1)
					pz := rearZ + t*(sideFrontZ-rearZ)
					ms.stainless.addCylinder(mdvbVec3{rx, py, pz}, mdvbVec3{rx, py + railH, pz}, 0.020, 0.020, 8, true, true)
				}
			}
			// Rear cross rail.
			lx := ox - (platW*0.5 - 0.07)
			rx := ox + (platW*0.5 - 0.07)
			ms.stainless.addCylinder(mdvbVec3{lx, py + railH, rearZ}, mdvbVec3{rx, py + railH, rearZ}, 0.024, 0.024, 10, true, true)
			ms.stainless.addCylinder(mdvbVec3{lx, py + railH*0.52, rearZ}, mdvbVec3{rx, py + railH*0.52, rearZ}, 0.016, 0.016, 8, true, true)
		}
	}

	// Switchback rear stair flights climbing from baseH up to topH.
	flights := int(math.Max(2, math.Round(topH/2.4)))
	stairZ := -2.55
	stairW := 0.95
	flightSpanX := 1.90
	jitter := rng.rangeF(-0.04, 0.04)
	for f := 0; f < flights; f++ {
		y0 := baseH + (float64(f)/float64(flights))*(topH-baseH)
		y1 := baseH + (float64(f+1)/float64(flights))*(topH-baseH)
		dir := 1.0
		if f%2 == 1 {
			dir = -1.0
		}
		x0 := -dir * flightSpanX * 0.5
		x1 := dir * flightSpanX * 0.5
		fz := stairZ + jitter - float64(f%2)*0.45

		// Inclined stair stringer beam.
		ms.structure.addBeam(mdvbVec3{x0, y0, fz}, mdvbVec3{x1, y1, fz}, stairW, 0.16)
		// Individual stair treads.
		steps := 7
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps+1)
			sx := x0 + t*(x1-x0)
			sy := y0 + t*(y1-y0) + 0.09
			ms.tread.addBox(sx, sy, fz, 0.24, 0.03, stairW*0.86)
		}
		// Intermediate landing slab at top of flight.
		ms.structure.addBox(x1, y1-0.08, stairZ-0.22, 1.05, 0.16, 1.45)
		ms.tread.addBox(x1, y1+0.01, stairZ-0.22, 0.92, 0.02, 1.30)

		if cfg.rails {
			outerZ := fz - stairW*0.48
			ms.stainless.addCylinder(mdvbVec3{x0, y0 + 0.95, outerZ}, mdvbVec3{x1, y1 + 0.95, outerZ}, 0.020, 0.020, 8, true, true)
			ms.stainless.addCylinder(mdvbVec3{x0, y0, outerZ}, mdvbVec3{x0, y0 + 0.95, outerZ}, 0.018, 0.018, 8, true, true)
			ms.stainless.addCylinder(mdvbVec3{x1, y1, outerZ}, mdvbVec3{x1, y1 + 0.95, outerZ}, 0.018, 0.018, 8, true, true)
		}
	}
}

// mdvbBuildBackyard builds a low residential fiberglass springboard on curved U-frame base.
func mdvbBuildBackyard(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	h := cfg.platformHeight
	copingH := 0.07

	// Pool deck ceramic tile coping strip along the front pool edge.
	ms.tile.addBox(0, copingH*0.5, 0.10, 1.50, copingH, 1.65)
	ms.tile.addBox(0, copingH+0.018, 0.82, 1.56, 0.036, 0.26)

	// Twin curved stainless-steel U-frame base brackets bolted to deck.
	boardY := h
	if boardY < copingH+0.22 {
		boardY = copingH + 0.22
	}
	uRearZ := -0.58
	uFrontZ := 0.34
	for _, side := range []float64{-1, 1} {
		ux := side * 0.20
		// Bolted base anchor flange.
		ms.stainless.addBox(ux, copingH+0.015, -0.12, 0.12, 0.03, 0.98)
		// Curved U-frame tube loop.
		uPts := []mdvbVec3{
			{ux, copingH + 0.03, uRearZ},
			{ux, copingH + (boardY-copingH)*0.55, uRearZ - 0.08},
			{ux, boardY - 0.06, uRearZ + 0.05},
			{ux, boardY - 0.05, uFrontZ - 0.04},
			{ux, copingH + (boardY-copingH)*0.55, uFrontZ + 0.07},
			{ux, copingH + 0.03, uFrontZ},
		}
		ms.stainless.addTubePath(uPts, 0.028, 12)
	}
	// Cross tie bars between the two U-frames.
	ms.stainless.addCylinder(mdvbVec3{-0.20, boardY - 0.06, uRearZ + 0.05}, mdvbVec3{0.20, boardY - 0.06, uRearZ + 0.05}, 0.022, 0.022, 10, true, true)
	ms.stainless.addCylinder(mdvbVec3{-0.20, boardY - 0.05, uFrontZ - 0.04}, mdvbVec3{0.20, boardY - 0.05, uFrontZ - 0.04}, 0.022, 0.022, 10, true, true)

	// Fulcrum rubber pad and optional side adjustment wheel.
	fulcrumZ := uFrontZ - 0.04
	ms.tread.addBox(0, boardY-0.028, fulcrumZ, 0.46, 0.042, 0.10)
	if cfg.fulcrum {
		ms.stainless.addCylinder(mdvbVec3{-0.24, boardY - 0.05, fulcrumZ}, mdvbVec3{0.31, boardY - 0.05, fulcrumZ}, 0.016, 0.016, 8, true, true)
		ms.safety.addTorus(mdvbVec3{0.31, boardY - 0.05, fulcrumZ}, mdvbVec3{1, 0, 0}, 0.095, 0.016, 16, 8)
	}

	// Molded residential fiberglass springboard with subtle upward arch.
	boardLen := 2.45 + rng.rangeF(-0.06, 0.06)
	boardW := 0.46
	rearZ := -0.68
	segs := 10
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		z0 := rearZ + t0*boardLen
		z1 := rearZ + t1*boardLen
		y0 := boardY + 0.028*math.Sin(t0*math.Pi*0.9)
		y1 := boardY + 0.028*math.Sin(t1*math.Pi*0.9)
		thick := 0.052 * (1.0 - 0.25*t0)
		ms.structure.addBeam(mdvbVec3{0, y0, z0}, mdvbVec3{0, y1, z1}, boardW, thick)
		ms.tread.addBeam(mdvbVec3{0, y0 + thick*0.5 + 0.006, z0}, mdvbVec3{0, y1 + thick*0.5 + 0.006, z1}, boardW*0.82, 0.010)
	}
	// Rear stainless mounting bolts.
	for _, bx := range []float64{-0.14, 0.14} {
		ms.stainless.addCylinder(mdvbVec3{bx, boardY - 0.04, uRearZ + 0.05}, mdvbVec3{bx, boardY + 0.042, uRearZ + 0.05}, 0.016, 0.016, 8, true, true)
	}
	// Front edge safety accent trim.
	tipZ := rearZ + boardLen
	ms.safety.addBox(0, boardY+0.018, tipZ-0.045, boardW*0.84, 0.014, 0.08)

	// Optional low poolside assist grab rail beside the base.
	if cfg.rails {
		rx := -0.46
		ms.stainless.addTubePath([]mdvbVec3{
			{rx, copingH, -0.52},
			{rx, boardY + 0.62, -0.52},
			{rx, boardY + 0.62, 0.24},
			{rx, copingH, 0.24},
		}, 0.020, 10)
	}
}

// mdvbBuildStartingBlock builds a slanted Olympic competition swim starting block.
func mdvbBuildStartingBlock(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	h := cfg.platformHeight
	if h < 0.35 {
		h = 0.35
	}
	baseH := 0.06

	// Pool-deck tile trim and stainless anchor flange.
	ms.tile.addBox(0, baseH*0.5, 0, 0.96, baseH, 1.06)
	ms.stainless.addBox(0, baseH+0.015, -0.04, 0.44, 0.03, 0.50)

	// Forward-leaning competition pedestal column.
	pedTopY := h - 0.08
	ms.structure.addTaperedBox(0, baseH+0.03, -0.10, 0.36, 0.42, 0, pedTopY, 0.06, 0.30, 0.34)
	// Rear step-up footplate on the pedestal.
	ms.structure.addBox(0, baseH+(pedTopY-baseH)*0.42, -0.32, 0.38, 0.05, 0.20)
	ms.tread.addBox(0, baseH+(pedTopY-baseH)*0.42+0.03, -0.32, 0.34, 0.014, 0.16)

	// Slanted (~10 deg) competition starting platform top.
	platLen := 0.72
	platW := 0.56
	tilt := 0.175 // ~10 degrees downward toward +Z pool
	pRear := mdvbVec3{0, h + math.Sin(tilt)*platLen*0.5, -platLen * 0.5}
	pFront := mdvbVec3{0, h - math.Sin(tilt)*platLen*0.5, platLen * 0.5}
	ms.structure.addBeam(pRear, pFront, platW, 0.075)
	// Non-slip blue textured grip surface on top.
	treadOff := mdvbVec3{0, 0.044, 0}
	ms.tread.addBeam(mdvbAdd(pRear, treadOff), mdvbAdd(pFront, treadOff), platW*0.92, 0.016)
	// Side lane-number trim plates.
	for _, side := range []float64{-1, 1} {
		ms.safety.addBox(side*(platW*0.5+0.008), h, 0, 0.016, 0.09, platLen*0.42)
	}

	// Track-start angled rear footrest wedge on sliding aluminum rails.
	wedgeZ := -0.20 + rng.rangeF(-0.04, 0.04)
	wedgeY := h + 0.07
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addBeam(
			mdvbVec3{side * 0.22, pRear.y + 0.03, pRear.z + 0.06},
			mdvbVec3{side * 0.22, pFront.y + 0.03, 0.04},
			0.028, 0.024,
		)
	}
	ms.aluminum.addBeam(
		mdvbVec3{0, wedgeY + 0.10, wedgeZ - 0.10},
		mdvbVec3{0, wedgeY + 0.01, wedgeZ + 0.08},
		platW*0.76, 0.055,
	)
	ms.tread.addBeam(
		mdvbVec3{0, wedgeY + 0.125, wedgeZ - 0.08},
		mdvbVec3{0, wedgeY + 0.04, wedgeZ + 0.07},
		platW*0.68, 0.014,
	)
	if cfg.fulcrum {
		// Red wedge position release knob/wheel on the side rail.
		ms.safety.addTorus(mdvbVec3{0.27, wedgeY + 0.04, wedgeZ}, mdvbVec3{1, 0, 0}, 0.042, 0.012, 14, 8)
	}

	// Stainless-steel backstroke handgrips mounted on front face of pedestal.
	gripY := baseH + (pedTopY-baseH)*0.58
	gripZ := 0.28
	ms.stainless.addCylinder(mdvbVec3{-0.22, gripY, gripZ}, mdvbVec3{0.22, gripY, gripZ}, 0.016, 0.016, 10, true, true)
	for _, side := range []float64{-1, 1} {
		gx := side * 0.22
		ms.stainless.addCylinder(mdvbVec3{gx, gripY, 0.04}, mdvbVec3{gx, gripY, gripZ}, 0.016, 0.016, 8, true, true)
		// Vertical lower backstroke grip option.
		ms.stainless.addCylinder(mdvbVec3{gx * 0.72, gripY - 0.20, gripZ - 0.02}, mdvbVec3{gx * 0.72, gripY, gripZ - 0.02}, 0.015, 0.015, 8, true, true)
	}

	// Optional side launch grab handles.
	if cfg.rails {
		for _, side := range []float64{-1, 1} {
			gx := side * (platW*0.5 + 0.04)
			ms.stainless.addTubePath([]mdvbVec3{
				{side * platW * 0.46, h - 0.02, 0.02},
				{gx, h - 0.02, 0.02},
				{gx, h - 0.05, 0.26},
				{side * platW * 0.46, h - 0.05, 0.26},
			}, 0.015, 8)
		}
	}
}

// mdvbBuildLifeguard builds an elevated stainless-steel poolside lifeguard chair with umbrella, rescue tube, and life ring.
func mdvbBuildLifeguard(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	seatY := cfg.platformHeight
	if seatY < 0.90 {
		seatY = 0.90
	}
	baseH := 0.06

	// Grounded pool-deck tile base pad.
	ms.tile.addBox(0, baseH*0.5, 0, 1.55, baseH, 1.65)

	// Four splayed tubular stainless-steel legs.
	botHalfW := 0.56
	botHalfD := 0.62
	topHalfW := 0.36
	topHalfD := 0.34
	footY := baseH + 0.02
	legCorners := [][4]float64{
		{-botHalfW, -botHalfD, -topHalfW, -topHalfD},
		{botHalfW, -botHalfD, topHalfW, -topHalfD},
		{botHalfW, botHalfD, topHalfW, topHalfD},
		{-botHalfW, botHalfD, -topHalfW, topHalfD},
	}
	for _, c := range legCorners {
		ms.stainless.addCylinder(mdvbVec3{c[0], footY, c[1]}, mdvbVec3{c[2], seatY, c[3]}, 0.024, 0.024, 10, true, true)
		// Rubber foot cap.
		ms.tread.addCylinder(mdvbVec3{c[0], baseH, c[1]}, mdvbVec3{c[0], footY + 0.02, c[1]}, 0.032, 0.028, 10, true, true)
	}

	// Side and rear cross-braces.
	midY := footY + (seatY-footY)*0.48
	midW := (botHalfW + topHalfW) * 0.5
	midD := (botHalfD + topHalfD) * 0.5
	ms.stainless.addCylinder(mdvbVec3{-midW, midY, -midD}, mdvbVec3{midW, midY, -midD}, 0.016, 0.016, 8, true, true)
	ms.stainless.addCylinder(mdvbVec3{-midW, midY, -midD}, mdvbVec3{-midW, midY, midD}, 0.016, 0.016, 8, true, true)
	ms.stainless.addCylinder(mdvbVec3{midW, midY, -midD}, mdvbVec3{midW, midY, midD}, 0.016, 0.016, 8, true, true)

	// Integrated front climbing ladder rungs between the front two legs.
	rungs := int(math.Max(3, math.Round((seatY-footY)/0.34)))
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs+1)
		ry := footY + t*(seatY-footY)
		rw := botHalfW + t*(topHalfW-botHalfW)
		rz := botHalfD + t*(topHalfD-botHalfD)
		ms.stainless.addCylinder(mdvbVec3{-rw, ry, rz}, mdvbVec3{rw, ry, rz}, 0.018, 0.018, 8, true, true)
		ms.tread.addBox(0, ry+0.015, rz, rw*1.5, 0.012, 0.042)
	}

	// Footrest deck protruding in front of the seat.
	footDeckY := seatY - 0.36
	ms.structure.addBox(0, footDeckY, 0.44, 0.72, 0.05, 0.32)
	ms.tread.addBox(0, footDeckY+0.032, 0.44, 0.64, 0.014, 0.26)

	// Seat frame, molded contoured bucket seat and backrest.
	ms.structure.addBox(0, seatY+0.035, 0.0, 0.66, 0.07, 0.58)
	ms.tread.addBox(0, seatY+0.078, 0.02, 0.58, 0.018, 0.48)
	// Slightly reclined backrest.
	ms.structure.addBeam(
		mdvbVec3{0, seatY + 0.06, -0.26},
		mdvbVec3{0, seatY + 0.62, -0.34},
		0.62, 0.065,
	)

	// Optional wrap-around stainless armrests / side safety rails.
	if cfg.rails {
		armY := seatY + 0.28
		for _, side := range []float64{-1, 1} {
			ax := side * 0.35
			ms.stainless.addTubePath([]mdvbVec3{
				{ax, seatY + 0.04, -0.24},
				{ax, armY, -0.24},
				{ax, armY, 0.24},
				{ax, seatY + 0.04, 0.24},
			}, 0.018, 8)
		}
	}

	// Rear-mounted stainless-steel umbrella mast and 8-panel sun canopy.
	mastX := 0.0
	mastZ := -0.40
	mastTopY := seatY + 1.52
	ms.stainless.addCylinder(mdvbVec3{mastX, seatY - 0.30, mastZ}, mdvbVec3{mastX, mastTopY, mastZ}, 0.022, 0.020, 12, true, true)
	if cfg.fulcrum {
		// Umbrella tilt/height locking collar knob.
		ms.safety.addTorus(mdvbVec3{mastX + 0.04, seatY + 0.35, mastZ}, mdvbVec3{1, 0, 0}, 0.04, 0.012, 12, 8)
	}
	// Octagonal sun umbrella canopy with alternating white/structure & red/safety panels.
	canopyR := 0.92
	canopyRimY := mastTopY - 0.24
	rotOff := rng.rangeF(0, math.Pi*0.25)
	panels := 8
	apex := mdvbVec3{mastX, mastTopY + 0.02, mastZ}
	for i := 0; i < panels; i++ {
		a0 := rotOff + float64(i)*2.0*math.Pi/float64(panels)
		a1 := rotOff + float64(i+1)*2.0*math.Pi/float64(panels)
		p0 := mdvbVec3{mastX + math.Cos(a0)*canopyR, canopyRimY, mastZ + math.Sin(a0)*canopyR}
		p1 := mdvbVec3{mastX + math.Cos(a1)*canopyR, canopyRimY, mastZ + math.Sin(a1)*canopyR}
		// Rib strut.
		ms.aluminum.addCylinder(apex, p0, 0.008, 0.008, 6, false, true)
		// Canopy panel (thickened slightly as a thin quad/triangle pair top+bottom).
		sub := ms.safety
		if i%2 == 1 {
			sub = ms.structure
		}
		nTop := mdvbUnit(mdvbCross(mdvbSub(p1, apex), mdvbSub(p0, apex)))
		if nTop.y < 0 {
			nTop = mdvbScaleVec(nTop, -1)
		}
		ia := sub.addVertex(apex.x, apex.y, apex.z, nTop.x, nTop.y, nTop.z, 0.5, 1.0)
		ib := sub.addVertex(p0.x, p0.y, p0.z, nTop.x, nTop.y, nTop.z, 0.0, 0.0)
		ic := sub.addVertex(p1.x, p1.y, p1.z, nTop.x, nTop.y, nTop.z, 1.0, 0.0)
		sub.addTri(ia, ic, ib)
		// Underside face so canopy is visible from below.
		nBot := mdvbScaleVec(nTop, -1)
		ja := sub.addVertex(apex.x, apex.y-0.01, apex.z, nBot.x, nBot.y, nBot.z, 0.5, 1.0)
		jb := sub.addVertex(p0.x, p0.y-0.01, p0.z, nBot.x, nBot.y, nBot.z, 0.0, 0.0)
		jc := sub.addVertex(p1.x, p1.y-0.01, p1.z, nBot.x, nBot.y, nBot.z, 1.0, 0.0)
		sub.addTri(ja, jb, jc)
	}

	// Side-mounted bright red/orange life ring buoy on left side.
	ringCenter := mdvbVec3{-0.46, seatY - 0.42, -0.04}
	ms.stainless.addCylinder(mdvbVec3{-0.34, ringCenter.y + 0.22, ringCenter.z}, mdvbVec3{-0.48, ringCenter.y + 0.22, ringCenter.z}, 0.012, 0.012, 8, true, true)
	ms.safety.addTorus(ringCenter, mdvbVec3{1, 0, 0}, 0.26, 0.062, 20, 12)
	// Four reflective white bands around the life ring.
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		by := ringCenter.y + math.Cos(ang)*0.26
		bz := ringCenter.z + math.Sin(ang)*0.26
		ms.structure.addBox(ringCenter.x, by, bz, 0.135, 0.055, 0.055)
	}

	// Side-mounted rescue tube (torpedo buoy) on right side.
	tubeX := 0.46
	ms.safety.addCylinder(
		mdvbVec3{tubeX, seatY - 0.72, 0.08},
		mdvbVec3{tubeX, seatY + 0.06, -0.06},
		0.072, 0.072, 12, true, true,
	)
	ms.tread.addCylinder(
		mdvbVec3{tubeX, seatY - 0.36, 0.02},
		mdvbVec3{tubeX, seatY - 0.30, 0.01},
		0.078, 0.078, 12, true, true,
	)
}

// mdvbBuildWaterpark builds a high timber/steel cliff-dive jump platform with safety rails and rope ladder.
func mdvbBuildWaterpark(ms *mdvbMats, cfg mdvbConfig, rng *mdvbRNG) {
	h := cfg.platformHeight
	if h < 1.8 {
		h = 1.8
	}
	baseH := 0.16

	// Wet-deck stone/tile base footing.
	ms.tile.addBox(0, baseH*0.5, 0, 3.10, baseH, 3.20)
	ms.tile.addBox(0, baseH+0.025, 1.48, 3.16, 0.05, 0.30)

	// Four heavy vertical timber/steel corner posts.
	postHalfX := 1.05
	postHalfZ := 1.05
	postTopY := h
	if cfg.rails {
		postTopY = h + 1.05
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postHalfX, sz*postHalfZ
			ms.structure.addCylinder(mdvbVec3{px, baseH, pz}, mdvbVec3{px, postTopY, pz}, 0.125, 0.115, 12, true, true)
			// Steel base anchor collar.
			ms.stainless.addCylinder(mdvbVec3{px, baseH, pz}, mdvbVec3{px, baseH + 0.18, pz}, 0.145, 0.145, 12, true, true)
		}
	}

	// Horizontal stringers and X-bracing bays up the tower.
	bays := int(math.Max(1, math.Round((h-baseH)/1.6)))
	for b := 0; b < bays; b++ {
		y0 := baseH + (float64(b)/float64(bays))*(h-baseH-0.18)
		y1 := baseH + (float64(b+1)/float64(bays))*(h-baseH-0.18)
		// Horizontal ledger beams around all 4 sides at y1.
		ms.structure.addBeam(mdvbVec3{-postHalfX, y1, postHalfZ}, mdvbVec3{postHalfX, y1, postHalfZ}, 0.12, 0.16)
		ms.structure.addBeam(mdvbVec3{-postHalfX, y1, -postHalfZ}, mdvbVec3{postHalfX, y1, -postHalfZ}, 0.12, 0.16)
		ms.structure.addBeam(mdvbVec3{-postHalfX, y1, -postHalfZ}, mdvbVec3{-postHalfX, y1, postHalfZ}, 0.12, 0.16)
		ms.structure.addBeam(mdvbVec3{postHalfX, y1, -postHalfZ}, mdvbVec3{postHalfX, y1, postHalfZ}, 0.12, 0.16)

		// Diagonal X-braces on left, right, and front faces.
		for _, side := range []float64{-1, 1} {
			sx := side * postHalfX
			ms.structure.addBeam(mdvbVec3{sx, y0, -postHalfZ}, mdvbVec3{sx, y1, postHalfZ}, 0.08, 0.08)
			ms.structure.addBeam(mdvbVec3{sx, y0, postHalfZ}, mdvbVec3{sx, y1, -postHalfZ}, 0.08, 0.08)
		}
		ms.structure.addBeam(mdvbVec3{-postHalfX, y0, postHalfZ}, mdvbVec3{postHalfX, y1, postHalfZ}, 0.08, 0.08)
		ms.structure.addBeam(mdvbVec3{postHalfX, y0, postHalfZ}, mdvbVec3{-postHalfX, y1, postHalfZ}, 0.08, 0.08)
	}

	// Planked main jump deck at height h.
	planks := 9
	deckW := 2.40
	deckD := 2.40
	plankStep := deckD / float64(planks)
	for i := 0; i < planks; i++ {
		pz := -deckD*0.5 + (float64(i)+0.5)*plankStep
		jitterY := rng.rangeF(-0.004, 0.004)
		ms.structure.addBox(0, h-0.04+jitterY, pz, deckW, 0.075, plankStep*0.88)
	}
	// Non-slip jump mat on main deck.
	ms.tread.addBox(0, h+0.008, 0.15, deckW*0.76, 0.016, deckD*0.72)

	// Cantilevered forward jump plank extension (+Z).
	extLen := 1.45
	extW := 0.72
	ms.structure.addBox(0, h-0.035, deckD*0.5+extLen*0.5-0.15, extW, 0.07, extLen)
	ms.tread.addBox(0, h+0.008, deckD*0.5+extLen*0.5-0.12, extW*0.86, 0.016, extLen*0.88)
	ms.safety.addBox(0, h+0.012, deckD*0.5+extLen-0.21, extW*0.90, 0.020, 0.12)
	// Underside diagonal knee braces supporting the jump plank.
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addBeam(
			mdvbVec3{side * 0.28, h - 0.85, postHalfZ},
			mdvbVec3{side * 0.28, h - 0.06, deckD*0.5 + extLen*0.65},
			0.07, 0.07,
		)
	}

	// Optional perimeter safety railings on left, right, and rear (open front jump gate).
	if cfg.rails {
		railTopY := h + 0.98
		railMidY := h + 0.50
		for _, side := range []float64{-1, 1} {
			rx := side * postHalfX
			ms.stainless.addCylinder(mdvbVec3{rx, railTopY, -postHalfZ}, mdvbVec3{rx, railTopY, postHalfZ}, 0.026, 0.026, 10, true, true)
			ms.stainless.addCylinder(mdvbVec3{rx, railMidY, -postHalfZ}, mdvbVec3{rx, railMidY, postHalfZ}, 0.018, 0.018, 8, true, true)
		}
		// Rear rail with ladder entry gap on left half.
		ms.stainless.addCylinder(mdvbVec3{0.25, railTopY, -postHalfZ}, mdvbVec3{postHalfX, railTopY, -postHalfZ}, 0.026, 0.026, 10, true, true)
		ms.stainless.addCylinder(mdvbVec3{0.25, railMidY, -postHalfZ}, mdvbVec3{postHalfX, railMidY, -postHalfZ}, 0.018, 0.018, 8, true, true)
		ms.stainless.addCylinder(mdvbVec3{0.25, h, -postHalfZ}, mdvbVec3{0.25, railTopY, -postHalfZ}, 0.022, 0.022, 8, true, true)
	}

	// Rear climbing rope ladder hanging down the -Z face.
	ladCenterX := -0.40
	ladHalfW := 0.26
	ladZ := -postHalfZ - 0.14
	for _, side := range []float64{-1, 1} {
		rx := ladCenterX + side*ladHalfW
		ms.aluminum.addCylinder(mdvbVec3{rx, baseH + 0.05, ladZ}, mdvbVec3{rx, h, ladZ}, 0.016, 0.016, 8, true, true)
	}
	rungs := int(math.Max(4, math.Round((h-baseH)/0.34)))
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs+1)
		ry := baseH + t*(h-baseH)
		ms.structure.addCylinder(
			mdvbVec3{ladCenterX - ladHalfW - 0.04, ry, ladZ},
			mdvbVec3{ladCenterX + ladHalfW + 0.04, ry, ladZ},
			0.022, 0.022, 8, true, true,
		)
	}

	// Side-mounted bright red/orange safety life ring buoy.
	ringY := baseH + math.Min(1.55, (h-baseH)*0.45)
	ringPos := mdvbVec3{postHalfX + 0.16, ringY, 0.0}
	ms.safety.addTorus(ringPos, mdvbVec3{1, 0, 0}, 0.28, 0.064, 20, 12)
	if cfg.fulcrum {
		// Tension winch wheel on opposite post for rope ladder / safety line.
		ms.safety.addTorus(mdvbVec3{-postHalfX - 0.14, ringY, -0.35}, mdvbVec3{1, 0, 0}, 0.16, 0.022, 16, 8)
	}
}

func mdvbStructureMaterial(matName string) scenemodel.Material {
	switch matName {
	case "steel":
		return scenemodel.Material{
			Name:      "divingboard_structure_steel",
			BaseColor: math3d.Vec4{X: 0.60, Y: 0.64, Z: 0.68, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.82,
		}
	case "fiberglass":
		return scenemodel.Material{
			Name:      "divingboard_structure_fiberglass",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.95, Z: 0.97, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.05,
		}
	case "wood":
		return scenemodel.Material{
			Name:      "divingboard_structure_wood",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.38, Z: 0.24, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.02,
		}
	default: // concrete
		return scenemodel.Material{
			Name:      "divingboard_structure_concrete",
			BaseColor: math3d.Vec4{X: 0.83, Y: 0.82, Z: 0.79, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.02,
		}
	}
}

func mdvbBuild(opts mdvbOptions) (*scenemodel.Built, mdvbReport, error) {
	cfg, err := mdvbResolveConfig(opts)
	if err != nil {
		return nil, mdvbReport{}, err
	}

	ms := mdvbNewMats()
	rng := mdvbNewRNG(cfg.seed)

	switch cfg.preset {
	case "springboard":
		mdvbBuildSpringboard(ms, cfg, rng)
	case "tower":
		mdvbBuildTower(ms, cfg, rng)
	case "backyard":
		mdvbBuildBackyard(ms, cfg, rng)
	case "startingblock":
		mdvbBuildStartingBlock(ms, cfg, rng)
	case "lifeguard":
		mdvbBuildLifeguard(ms, cfg, rng)
	case "waterpark":
		mdvbBuildWaterpark(ms, cfg, rng)
	default:
		return nil, mdvbReport{}, fmt.Errorf("gen mesh divingboard: unsupported preset %q", cfg.preset)
	}

	ms.applyScaleAndGround(cfg.scale)

	type mdvbMatDef struct {
		sub *mdvbSubmesh
		mat scenemodel.Material
	}
	matDefs := []mdvbMatDef{
		{
			sub: ms.structure,
			mat: mdvbStructureMaterial(cfg.material),
		},
		{
			sub: ms.stainless,
			mat: scenemodel.Material{
				Name:      "divingboard_stainless",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.89, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.tread,
			mat: scenemodel.Material{
				Name:      "divingboard_tread",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.44, Z: 0.65, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.aluminum,
			mat: scenemodel.Material{
				Name:      "divingboard_aluminum",
				BaseColor: math3d.Vec4{X: 0.81, Y: 0.84, Z: 0.86, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.85,
			},
		},
		{
			sub: ms.safety,
			mat: scenemodel.Material{
				Name:      "divingboard_safety",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.24, Z: 0.16, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.tile,
			mat: scenemodel.Material{
				Name:      "divingboard_tile",
				BaseColor: math3d.Vec4{X: 0.31, Y: 0.65, Z: 0.79, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.04,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("divingboard")
	if err := root.AddChild(node); err != nil {
		return nil, mdvbReport{}, fmt.Errorf("gen mesh divingboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"divingboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "divingboard",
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

	rep := mdvbReport{
		Preset:         cfg.preset,
		Material:       cfg.material,
		Scale:          cfg.scale,
		PlatformHeight: cfg.platformHeight,
		Tiers:          cfg.tiers,
		Rails:          cfg.rails,
		Fulcrum:        cfg.fulcrum,
		Seed:           cfg.seed,
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Submeshes:      len(parts),
		BoundsMin:      mdvbCleanVec3(bMin),
		BoundsMax:      mdvbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdvbCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return out
}

func mdvbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".mdvb-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mdvbWriteGLB(outPath string, opts mdvbOptions) (mdvbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdvbReport{}, errors.New("gen mesh divingboard: output path is required")
	}

	built, rep, err := mdvbBuild(opts)
	if err != nil {
		return mdvbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdvbReport{}, fmt.Errorf("gen mesh divingboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdvbReport{}, fmt.Errorf("gen mesh divingboard: mkdir: %w", err)
	}
	if err := mdvbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdvbReport{}, fmt.Errorf("gen mesh divingboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
