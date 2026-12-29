package meshhy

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

var MeshhydroponicsCommand = &clikit.Command{
	Name:    "meshhydroponics",
	Summary: "Generate procedural sci-fi hydroponics grow pod, aeroponic tower, and Mars bio-dome planter GLBs (rack, tower, pod)",
	Define:  mhydpDefine,
}

const (
	mhydpDefaultStyle  = "rack"
	mhydpDefaultLit    = true
	mhydpDefaultGlass  = true
	mhydpDefaultPlants = true
	mhydpDefaultSeed   = int64(1)
	mhydpMinTiers      = 1
	mhydpMaxTiers      = 6
)

type mhydpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Lit    bool
	Glass  bool
	Plants bool
	Seed   int64
}

type mhydpReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Tiers       int        `json:"tiers"`
	Lit         bool       `json:"lit"`
	Glass       bool       `json:"glass"`
	Plants      bool       `json:"plants"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhydpResult struct {
	clikit.Result
	mhydpReport
}

func mhydpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		lit     bool
		glass   bool
		plants  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhydpDefaultStyle, "hydroponics `style`: rack, tower, or pod")
	fs.Float64Var(&width, "width", 0, "overall bay `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall bay `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall bay `height` in meters (0 uses style default)")
	fs.IntVar(&tiers, "tiers", 0, "number of vertical grow `tiers` (1..6, 0 uses style default)")
	fs.BoolVar(&lit, "lit", mhydpDefaultLit, "enable emissive grow LED bars, halos, and climate display")
	fs.BoolVar(&glass, "glass", mhydpDefaultGlass, "include translucent glass enclosure or mist chamber panels")
	fs.BoolVar(&plants, "plants", mhydpDefaultPlants, "include procedural leafy crop clusters and sprouts")
	fs.Int64Var(&seed, "seed", mhydpDefaultSeed, "deterministic PRNG `seed` for foliage and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hydroponics takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hydroponics needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhydpValidStyle(style) {
			return clikit.Usagef("-style must be rack, tower, or pod, got %q", style)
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
		if tiers < 0 || tiers > mhydpMaxTiers {
			return clikit.Usagef("-tiers must be in [0, %d], got %d", mhydpMaxTiers, tiers)
		}

		opts := mhydpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  tiers,
			Lit:    lit,
			Glass:  glass,
			Plants: plants,
			Seed:   seed,
		}

		rep, err := mhydpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhydpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhydroponics"},
			mhydpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, tiers=%d, lit=%v, glass=%v, plants=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Lit, rep.Glass, rep.Plants, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhydpValidStyle(s string) bool {
	switch s {
	case "rack", "tower", "pod":
		return true
	default:
		return false
	}
}

type mhydpConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	tiers  int
	lit    bool
	glass  bool
	plants bool
	seed   int64
}

func mhydpDefaultsForStyle(style string) (width, depth, height float64, tiers int) {
	switch style {
	case "tower":
		return 1.15, 1.15, 2.45, 5
	case "pod":
		return 2.10, 1.15, 1.55, 1
	default: // rack
		return 2.20, 0.90, 2.35, 3
	}
}

func mhydpResolveConfig(opts mhydpOptions) (mhydpConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhydpDefaultStyle
	}
	if !mhydpValidStyle(style) {
		return mhydpConfig{}, fmt.Errorf("gen mesh hydroponics: unknown style %q", style)
	}

	defW, defD, defH, defT := mhydpDefaultsForStyle(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	t := opts.Tiers
	if t == 0 {
		t = defT
	}

	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return mhydpConfig{}, fmt.Errorf("gen mesh hydroponics: invalid width %v", w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return mhydpConfig{}, fmt.Errorf("gen mesh hydroponics: invalid depth %v", d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mhydpConfig{}, fmt.Errorf("gen mesh hydroponics: invalid height %v", h)
	}
	if t < mhydpMinTiers || t > mhydpMaxTiers {
		return mhydpConfig{}, fmt.Errorf("gen mesh hydroponics: tiers must be in [%d, %d], got %d", mhydpMinTiers, mhydpMaxTiers, t)
	}

	return mhydpConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		tiers:  t,
		lit:    opts.Lit,
		glass:  opts.Glass,
		plants: opts.Plants,
		seed:   opts.Seed,
	}, nil
}

// --- Deterministic PRNG ---

type mhydpRNG struct {
	state uint64
}

func mhydpNewRNG(seed int64) *mhydpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mhydpRNG{state: s}
}

func (r *mhydpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhydpRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhydpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- 3D Vector Math ---

type mhydpVec3 struct {
	x, y, z float64
}

func (v mhydpVec3) add(o mhydpVec3) mhydpVec3 { return mhydpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhydpVec3) sub(o mhydpVec3) mhydpVec3 { return mhydpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhydpVec3) scale(s float64) mhydpVec3 { return mhydpVec3{v.x * s, v.y * s, v.z * s} }
func (v mhydpVec3) dot(o mhydpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mhydpVec3) cross(o mhydpVec3) mhydpVec3 {
	return mhydpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhydpVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhydpVec3) norm() mhydpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mhydpVec3{0, 1, 0}
	}
	return mhydpVec3{v.x / l, v.y / l, v.z / l}
}

func mhydpBasis(axis mhydpVec3) (mhydpVec3, mhydpVec3, mhydpVec3) {
	w := axis.norm()
	ref := mhydpVec3{0, 1, 0}
	if math.Abs(w.dot(ref)) > 0.92 {
		ref = mhydpVec3{1, 0, 0}
	}
	u := ref.cross(w).norm()
	v := w.cross(u).norm()
	return u, v, w
}

// --- Submesh Builder ---

type mhydpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhydpSubmesh) addVert(p, n mhydpVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhydpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mhydpSubmesh) addQuad(p0, p1, p2, p3, n mhydpVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mhydpSubmesh) addBox(center, size mhydpVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	cx, cy, cz := center.x, center.y, center.z

	// +Z front
	s.addQuad(
		mhydpVec3{cx - hx, cy - hy, cz + hz},
		mhydpVec3{cx + hx, cy - hy, cz + hz},
		mhydpVec3{cx + hx, cy + hy, cz + hz},
		mhydpVec3{cx - hx, cy + hy, cz + hz},
		mhydpVec3{0, 0, 1}, 0, 0, size.x, size.y,
	)
	// -Z back
	s.addQuad(
		mhydpVec3{cx + hx, cy - hy, cz - hz},
		mhydpVec3{cx - hx, cy - hy, cz - hz},
		mhydpVec3{cx - hx, cy + hy, cz - hz},
		mhydpVec3{cx + hx, cy + hy, cz - hz},
		mhydpVec3{0, 0, -1}, 0, 0, size.x, size.y,
	)
	// +X right
	s.addQuad(
		mhydpVec3{cx + hx, cy - hy, cz + hz},
		mhydpVec3{cx + hx, cy - hy, cz - hz},
		mhydpVec3{cx + hx, cy + hy, cz - hz},
		mhydpVec3{cx + hx, cy + hy, cz + hz},
		mhydpVec3{1, 0, 0}, 0, 0, size.z, size.y,
	)
	// -X left
	s.addQuad(
		mhydpVec3{cx - hx, cy - hy, cz - hz},
		mhydpVec3{cx - hx, cy - hy, cz + hz},
		mhydpVec3{cx - hx, cy + hy, cz + hz},
		mhydpVec3{cx - hx, cy + hy, cz - hz},
		mhydpVec3{-1, 0, 0}, 0, 0, size.z, size.y,
	)
	// +Y top
	s.addQuad(
		mhydpVec3{cx - hx, cy + hy, cz + hz},
		mhydpVec3{cx + hx, cy + hy, cz + hz},
		mhydpVec3{cx + hx, cy + hy, cz - hz},
		mhydpVec3{cx - hx, cy + hy, cz - hz},
		mhydpVec3{0, 1, 0}, 0, 0, size.x, size.z,
	)
	// -Y bottom
	s.addQuad(
		mhydpVec3{cx - hx, cy - hy, cz - hz},
		mhydpVec3{cx + hx, cy - hy, cz - hz},
		mhydpVec3{cx + hx, cy - hy, cz + hz},
		mhydpVec3{cx - hx, cy - hy, cz + hz},
		mhydpVec3{0, -1, 0}, 0, 0, size.x, size.z,
	)
}

func (s *mhydpSubmesh) addOrientedBox(p0, p1 mhydpVec3, width, thickness float64, upHint mhydpVec3) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 || width <= 1e-7 || thickness <= 1e-7 {
		return
	}
	dir := d.scale(1.0 / length)
	up := upHint
	if up.len() < 1e-6 || math.Abs(dir.dot(up.norm())) > 0.96 {
		up = mhydpVec3{0, 1, 0}
		if math.Abs(dir.dot(up)) > 0.96 {
			up = mhydpVec3{1, 0, 0}
		}
	}
	right := dir.cross(up).norm()
	realUp := right.cross(dir).norm()

	hw := right.scale(width * 0.5)
	ht := realUp.scale(thickness * 0.5)

	c000 := p0.sub(hw).sub(ht)
	c010 := p0.add(hw).sub(ht)
	c011 := p0.add(hw).add(ht)
	c001 := p0.sub(hw).add(ht)

	c100 := p1.sub(hw).sub(ht)
	c110 := p1.add(hw).sub(ht)
	c111 := p1.add(hw).add(ht)
	c101 := p1.sub(hw).add(ht)

	// Top (+realUp)
	s.addQuad(c001, c011, c111, c101, realUp, 0, 0, width, length)
	// Bottom (-realUp)
	s.addQuad(c100, c110, c010, c000, realUp.scale(-1), 0, 0, width, length)
	// Right (+right)
	s.addQuad(c010, c110, c111, c011, right, 0, 0, length, thickness)
	// Left (-right)
	s.addQuad(c100, c000, c001, c101, right.scale(-1), 0, 0, length, thickness)
	// Start cap (-dir)
	s.addQuad(c000, c010, c011, c001, dir.scale(-1), 0, 0, width, thickness)
	// End cap (+dir)
	s.addQuad(c110, c100, c101, c111, dir, 0, 0, width, thickness)
}

func (s *mhydpSubmesh) addCylinder(p0, p1 mhydpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	u, v, w := mhydpBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(w.scale(slope)).norm()
		pos0 := p0.add(radial.scale(r0))
		pos1 := p1.add(radial.scale(r1))
		ring0[i] = s.addVert(pos0, n, frac, 0)
		ring1[i] = s.addVert(pos1, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := w.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			capVerts[i] = s.addVert(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := w
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			capVerts[i] = s.addVert(pos, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (s *mhydpSubmesh) addHollowCylinder(p0, p1 mhydpVec3, rOuter, rInner float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || rOuter <= rInner+1e-6 {
		return
	}
	u, v, w := mhydpBasis(axis)

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		out0[i] = s.addVert(p0.add(rad.scale(rOuter)), rad, frac, 0)
		out1[i] = s.addVert(p1.add(rad.scale(rOuter)), rad, frac, length)
		in0[i] = s.addVert(p0.add(rad.scale(rInner)), rad.scale(-1), frac, 0)
		in1[i] = s.addVert(p1.add(rad.scale(rInner)), rad.scale(-1), frac, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(out0[i], out0[i+1], out1[i+1])
		s.addTri(out0[i], out1[i+1], out1[i])
		s.addTri(in0[i], in1[i+1], in0[i+1])
		s.addTri(in0[i], in1[i], in1[i+1])
	}

	// Top and bottom annular rims.
	n0 := w.scale(-1)
	n1 := w
	bOut := make([]uint32, segs+1)
	bIn := make([]uint32, segs+1)
	tOut := make([]uint32, segs+1)
	tIn := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		bOut[i] = s.addVert(p0.add(rad.scale(rOuter)), n0, frac, 1)
		bIn[i] = s.addVert(p0.add(rad.scale(rInner)), n0, frac, 0)
		tOut[i] = s.addVert(p1.add(rad.scale(rOuter)), n1, frac, 1)
		tIn[i] = s.addVert(p1.add(rad.scale(rInner)), n1, frac, 0)
	}
	for i := 0; i < segs; i++ {
		s.addTri(bOut[i], bIn[i+1], bOut[i+1])
		s.addTri(bOut[i], bIn[i], bIn[i+1])
		s.addTri(tOut[i], tOut[i+1], tIn[i+1])
		s.addTri(tOut[i], tIn[i+1], tIn[i])
	}
}

func (s *mhydpSubmesh) addTorus(center, axis mhydpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	u, v, w := mhydpBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		grid[i] = make([]uint32, minorSegs+1)
		uFrac := float64(i) / float64(majorSegs)
		theta := uFrac * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(rad.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			vFrac := float64(j) / float64(minorSegs)
			phi := vFrac * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := rad.scale(cp).add(w.scale(sp)).norm()
			pos := ringCenter.add(n.scale(minorR))
			grid[i][j] = s.addVert(pos, n, uFrac*4.0, vFrac)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mhydpSubmesh) addSphere(center mhydpVec3, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	grid := make([][]uint32, segsV+1)
	for j := 0; j <= segsV; j++ {
		grid[j] = make([]uint32, segsU+1)
		vFrac := float64(j) / float64(segsV)
		phi := (vFrac - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for i := 0; i <= segsU; i++ {
			uFrac := float64(i) / float64(segsU)
			theta := uFrac * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := cp*ct, sp, cp*st
			pos := mhydpVec3{center.x + dx*rx, center.y + dy*ry, center.z + dz*rz}
			n := mhydpVec3{dx / rx, dy / ry, dz / rz}.norm()
			grid[j][i] = s.addVert(pos, n, uFrac, vFrac)
		}
	}
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}
}

// addArchTube sweeps a circular cross-section along an elliptical arch in the YZ plane at a fixed X.
func (s *mhydpSubmesh) addArchTube(xPos, baseY, radiusZ, radiusY, tubeR float64, arcSegs, tubeSegs int) {
	if arcSegs < 6 {
		arcSegs = 6
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	grid := make([][]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		grid[i] = make([]uint32, tubeSegs+1)
		t := float64(i) / float64(arcSegs)
		ang := t * math.Pi // 0 (+Z) to pi (-Z)
		cz, sy := math.Cos(ang), math.Sin(ang)
		p := mhydpVec3{xPos, baseY + sy*radiusY, cz * radiusZ}
		tang := mhydpVec3{0, cz * radiusY, -sy * radiusZ}.norm()
		side := mhydpVec3{1, 0, 0}
		outN := tang.cross(side).norm()
		for j := 0; j <= tubeSegs; j++ {
			vf := float64(j) / float64(tubeSegs)
			phi := vf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := outN.scale(cp).add(side.scale(sp)).norm()
			pos := p.add(n.scale(tubeR))
			grid[i][j] = s.addVert(pos, n, t*2.0, vf)
		}
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addArchCanopy builds a single-sided arched translucent canopy shell spanning [-halfW, +halfW] in X.
func (s *mhydpSubmesh) addArchCanopy(baseY, halfW, radiusZ, radiusY float64, arcSegs int) {
	if arcSegs < 8 {
		arcSegs = 8
	}
	ringL := make([]uint32, arcSegs+1)
	ringR := make([]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := t * math.Pi
		cz, sy := math.Cos(ang), math.Sin(ang)
		n := mhydpVec3{0, sy / radiusY, cz / radiusZ}.norm()
		pL := mhydpVec3{-halfW, baseY + sy*radiusY, cz * radiusZ}
		pR := mhydpVec3{halfW, baseY + sy*radiusY, cz * radiusZ}
		ringL[i] = s.addVert(pL, n, 0, t)
		ringR[i] = s.addVert(pR, n, 1, t)
	}
	for i := 0; i < arcSegs; i++ {
		s.addTri(ringL[i], ringR[i], ringR[i+1])
		s.addTri(ringL[i], ringR[i+1], ringL[i+1])
	}

	// End lunette caps at -halfW and +halfW.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		n := mhydpVec3{side, 0, 0}
		centerIdx := s.addVert(mhydpVec3{x, baseY, 0}, n, 0.5, 0)
		rim := make([]uint32, arcSegs+1)
		for i := 0; i <= arcSegs; i++ {
			t := float64(i) / float64(arcSegs)
			ang := t * math.Pi
			cz, sy := math.Cos(ang), math.Sin(ang)
			rim[i] = s.addVert(mhydpVec3{x, baseY + sy*radiusY, cz * radiusZ}, n, 0.5+0.5*cz, sy)
		}
		for i := 0; i < arcSegs; i++ {
			if side > 0 {
				s.addTri(centerIdx, rim[i], rim[i+1])
			} else {
				s.addTri(centerIdx, rim[i+1], rim[i])
			}
		}
	}
}

// addLeafBlade builds a curved organic leaf blade with central crease and tapered tip.
func (s *mhydpSubmesh) addLeafBlade(base, dir, side mhydpVec3, length, width, lift, droop float64) {
	d := dir.norm()
	sd := side.norm()
	up := sd.cross(d).norm()

	const segs = 4
	leftIdx := make([]uint32, segs+1)
	midIdx := make([]uint32, segs+1)
	rightIdx := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Broaden rapidly then taper cleanly to a point.
		wFactor := math.Sin(math.Pow(t, 0.65) * math.Pi)
		hw := width * 0.5 * wFactor
		// Arc upward from base then gracefully droop toward the tip.
		yOff := lift*math.Sin(t*math.Pi*0.75) - droop*t*t
		center := base.add(d.scale(length * t)).add(up.scale(yOff))
		cup := up.scale(hw * 0.22)
		pL := center.sub(sd.scale(hw)).add(cup)
		pM := center
		pR := center.add(sd.scale(hw)).add(cup)

		nM := up.sub(d.scale(0.15 - 0.35*t)).norm()
		nL := nM.add(sd.scale(0.22)).norm()
		nR := nM.sub(sd.scale(0.22)).norm()

		leftIdx[i] = s.addVert(pL, nL, 0, t)
		midIdx[i] = s.addVert(pM, nM, 0.5, t)
		rightIdx[i] = s.addVert(pR, nR, 1, t)
	}
	for i := 0; i < segs; i++ {
		s.addTri(leftIdx[i], midIdx[i], midIdx[i+1])
		s.addTri(leftIdx[i], midIdx[i+1], leftIdx[i+1])
		s.addTri(midIdx[i], rightIdx[i], rightIdx[i+1])
		s.addTri(midIdx[i], rightIdx[i+1], midIdx[i+1])
	}
}

// addPlantCluster builds a lush multi-ring rosette of leafy greens & inner young sprouts.
func mhydpAddPlantCluster(darkLeaf, brightLeaf *mhydpSubmesh, base, upAxis mhydpVec3, radius, height float64, rng *mhydpRNG) {
	u, v, w := mhydpBasis(upAxis)

	// Outer broad leaves (6..8 blades).
	outerCount := 6 + int(rng.nextU64()%3)
	baseAngle := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < outerCount; i++ {
		ang := baseAngle + float64(i)/float64(outerCount)*2.0*math.Pi + rng.rangeF(-0.18, 0.18)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		side := u.scale(-sa).add(v.scale(ca))
		pitch := rng.rangeF(0.28, 0.52)
		dir := rad.scale(math.Cos(pitch)).add(w.scale(math.Sin(pitch))).norm()
		bladeLen := radius * rng.rangeF(0.85, 1.18)
		bladeW := bladeLen * rng.rangeF(0.42, 0.56)
		lift := height * rng.rangeF(0.22, 0.38)
		droop := height * rng.rangeF(0.25, 0.45)
		origin := base.add(w.scale(height * 0.06))
		darkLeaf.addLeafBlade(origin, dir, side, bladeLen, bladeW, lift, droop)
	}

	// Inner young sprout leaves (4..6 upright blades).
	innerCount := 4 + int(rng.nextU64()%3)
	innerAngle := baseAngle + 0.55
	for i := 0; i < innerCount; i++ {
		ang := innerAngle + float64(i)/float64(innerCount)*2.0*math.Pi + rng.rangeF(-0.22, 0.22)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		side := u.scale(-sa).add(v.scale(ca))
		pitch := rng.rangeF(0.75, 1.12)
		dir := rad.scale(math.Cos(pitch)).add(w.scale(math.Sin(pitch))).norm()
		bladeLen := radius * rng.rangeF(0.55, 0.80)
		bladeW := bladeLen * rng.rangeF(0.40, 0.52)
		lift := height * rng.rangeF(0.28, 0.45)
		droop := height * rng.rangeF(0.10, 0.22)
		origin := base.add(w.scale(height * 0.10))
		brightLeaf.addLeafBlade(origin, dir, side, bladeLen, bladeW, lift, droop)
	}
}

// --- Material Bucket Collection ---

type mhydpMats struct {
	composite    *mhydpSubmesh
	aluminum     *mhydpSubmesh
	darkMetal    *mhydpSubmesh
	substrate    *mhydpSubmesh
	foliage      *mhydpSubmesh
	foliageLight *mhydpSubmesh
	glass        *mhydpSubmesh
	ledMagenta   *mhydpSubmesh
	ledWhite     *mhydpSubmesh
}

func mhydpNewMats() *mhydpMats {
	return &mhydpMats{
		composite:    &mhydpSubmesh{},
		aluminum:     &mhydpSubmesh{},
		darkMetal:    &mhydpSubmesh{},
		substrate:    &mhydpSubmesh{},
		foliage:      &mhydpSubmesh{},
		foliageLight: &mhydpSubmesh{},
		glass:        &mhydpSubmesh{},
		ledMagenta:   &mhydpSubmesh{},
		ledWhite:     &mhydpSubmesh{},
	}
}

func (m *mhydpMats) allSubmeshes() []*mhydpSubmesh {
	return []*mhydpSubmesh{
		m.composite,
		m.aluminum,
		m.darkMetal,
		m.substrate,
		m.foliage,
		m.foliageLight,
		m.glass,
		m.ledMagenta,
		m.ledWhite,
	}
}

func (m *mhydpMats) groundAndCenter() {
	minY := math.Inf(1)
	minX, maxX := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	hasVerts := false
	for _, sub := range m.allSubmeshes() {
		for _, p := range sub.positions {
			hasVerts = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if y < minY {
				minY = y
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !hasVerts {
		return
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	for _, sub := range m.allSubmeshes() {
		for i := range sub.positions {
			sub.positions[i].X -= float32(cx)
			sub.positions[i].Y -= float32(minY)
			sub.positions[i].Z -= float32(cz)
		}
	}
}

// --- Style 1: Colony Ship Multi-Tier Hydroponic Grow Bay Rack ---

func mhydpBuildRack(ms *mhydpMats, cfg mhydpConfig, rng *mhydpRNG) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	tiers := cfg.tiers

	postR := math.Min(0.028, math.Min(w, d)*0.032)
	halfW := w*0.5 - postR
	halfD := d*0.5 - postR
	footH := 0.055
	plinthH := 0.065
	plinthTopY := footH + plinthH

	// Four leveling feet and lower structural skid beams.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*halfW, sz*halfD
			ms.darkMetal.addCylinder(mhydpVec3{px, 0, pz}, mhydpVec3{px, footH, pz}, postR*1.45, postR*1.1, 12, true, true)
			// Vertical stainless/aluminum corner uprights.
			ms.aluminum.addBox(mhydpVec3{px, footH + (h-footH)*0.5, pz}, mhydpVec3{postR * 2, h - footH, postR * 2})
		}
	}

	// Lower and top perimeter frame crossbars.
	barT := postR * 1.6
	for _, y := range []float64{footH + plinthH*0.5, h - barT*0.5} {
		ms.aluminum.addBox(mhydpVec3{0, y, halfD}, mhydpVec3{w, barT, barT})
		ms.aluminum.addBox(mhydpVec3{0, y, -halfD}, mhydpVec3{w, barT, barT})
		ms.aluminum.addBox(mhydpVec3{-halfW, y, 0}, mhydpVec3{barT, barT, d})
		ms.aluminum.addBox(mhydpVec3{halfW, y, 0}, mhydpVec3{barT, barT, d})
	}

	// Base deck plate.
	ms.composite.addBox(mhydpVec3{0, footH + plinthH*0.65, 0}, mhydpVec3{w - postR*2.2, plinthH * 0.55, d - postR*2.2})

	// Rear diagonal X-bracing rods for industrial rigidity.
	ms.aluminum.addOrientedBox(mhydpVec3{-halfW, plinthTopY, -halfD}, mhydpVec3{halfW, h - barT, -halfD}, 0.018, 0.018, mhydpVec3{0, 0, 1})
	ms.aluminum.addOrientedBox(mhydpVec3{halfW, plinthTopY, -halfD}, mhydpVec3{-halfW, h - barT, -halfD}, 0.018, 0.018, mhydpVec3{0, 0, 1})

	// Lower nutrient reservoir tank & circulation pump assembly.
	tankH := math.Min(0.34, h*0.17)
	tankW := w * 0.58
	tankD := d * 0.68
	tankX := -w * 0.12
	tankCenterY := plinthTopY + tankH*0.5
	ms.composite.addBox(mhydpVec3{tankX, tankCenterY, 0}, mhydpVec3{tankW, tankH, tankD})
	// Reservoir lid trim & dark intake cap.
	ms.aluminum.addBox(mhydpVec3{tankX, plinthTopY + tankH + 0.012, 0}, mhydpVec3{tankW + 0.02, 0.024, tankD + 0.02})
	ms.darkMetal.addCylinder(
		mhydpVec3{tankX - tankW*0.25, plinthTopY + tankH + 0.024, tankD * 0.15},
		mhydpVec3{tankX - tankW*0.25, plinthTopY + tankH + 0.075, tankD * 0.15},
		0.055, 0.050, 14, true, true,
	)
	// Translucent sight-glass nutrient level window on front of tank.
	if cfg.glass {
		ms.glass.addBox(mhydpVec3{tankX + tankW*0.18, tankCenterY, tankD*0.5 + 0.008}, mhydpVec3{0.08, tankH * 0.68, 0.012})
	}
	ms.darkMetal.addBox(mhydpVec3{tankX + tankW*0.18, tankCenterY, tankD*0.5 + 0.004}, mhydpVec3{0.105, tankH * 0.74, 0.008})

	// Circulation pump motor & manifold beside the tank.
	pumpX := tankX + tankW*0.5 + math.Min(0.22, w*0.11)
	pumpR := math.Min(0.085, tankH*0.30)
	ms.darkMetal.addCylinder(
		mhydpVec3{pumpX - 0.09, plinthTopY + pumpR + 0.02, 0},
		mhydpVec3{pumpX + 0.09, plinthTopY + pumpR + 0.02, 0},
		pumpR, pumpR, 14, true, true,
	)
	ms.darkMetal.addBox(mhydpVec3{pumpX, plinthTopY + 0.02, 0}, mhydpVec3{0.16, 0.04, 0.14})
	// Connecting pipe from reservoir to pump.
	ms.aluminum.addCylinder(
		mhydpVec3{tankX + tankW*0.5, plinthTopY + pumpR + 0.02, 0},
		mhydpVec3{pumpX - 0.08, plinthTopY + pumpR + 0.02, 0},
		0.022, 0.022, 10, true, true,
	)

	// Vertical supply (right) & return drain (left) circulation risers.
	pipeR := 0.018
	riserTopY := h - 0.14
	supplyX := halfW - 0.055
	drainX := -halfW + 0.055
	pipeZ := -halfD + 0.055
	ms.aluminum.addCylinder(mhydpVec3{supplyX, plinthTopY + pumpR + 0.02, pipeZ}, mhydpVec3{supplyX, riserTopY, pipeZ}, pipeR, pipeR, 10, true, true)
	ms.aluminum.addCylinder(mhydpVec3{drainX, plinthTopY + tankH*0.7, pipeZ}, mhydpVec3{drainX, riserTopY, pipeZ}, pipeR, pipeR, 10, true, true)
	// Connect pump to supply riser.
	ms.aluminum.addCylinder(mhydpVec3{pumpX + 0.08, plinthTopY + pumpR + 0.02, 0}, mhydpVec3{supplyX, plinthTopY + pumpR + 0.02, pipeZ}, pipeR, pipeR, 10, true, true)
	// Valve handwheel on supply riser.
	ms.darkMetal.addTorus(mhydpVec3{supplyX, plinthTopY + tankH + 0.08, pipeZ + 0.045}, mhydpVec3{0, 0, 1}, 0.045, 0.009, 14, 8)

	// Grow tiers: water-trough trays, substrate beds, net-pots, crops, and overhead LED light bars.
	zoneBottom := plinthTopY + tankH + 0.10
	zoneTop := h - 0.08
	tierSpacing := (zoneTop - zoneBottom) / float64(tiers)
	trayW := w - postR*4.4
	trayD := d - postR*3.4
	trayH := math.Min(0.11, tierSpacing*0.24)
	wallT := 0.024

	potsX := int(math.Max(3, math.Round(trayW/0.34)))
	potsZ := int(math.Max(2, math.Round(trayD/0.34)))

	for ti := 0; ti < tiers; ti++ {
		trayY := zoneBottom + float64(ti)*tierSpacing

		// Aluminum tray support rails.
		ms.aluminum.addBox(mhydpVec3{0, trayY - 0.015, halfD - 0.02}, mhydpVec3{w - postR*2, 0.026, 0.026})
		ms.aluminum.addBox(mhydpVec3{0, trayY - 0.015, -halfD + 0.02}, mhydpVec3{w - postR*2, 0.026, 0.026})

		// White composite water-trough tray (floor + 4 raised walls).
		ms.composite.addBox(mhydpVec3{0, trayY + wallT*0.5, 0}, mhydpVec3{trayW, wallT, trayD})
		ms.composite.addBox(mhydpVec3{0, trayY + trayH*0.5, trayD*0.5 - wallT*0.5}, mhydpVec3{trayW, trayH, wallT})
		ms.composite.addBox(mhydpVec3{0, trayY + trayH*0.5, -trayD*0.5 + wallT*0.5}, mhydpVec3{trayW, trayH, wallT})
		ms.composite.addBox(mhydpVec3{-trayW*0.5 + wallT*0.5, trayY + trayH*0.5, 0}, mhydpVec3{wallT, trayH, trayD - wallT*2})
		ms.composite.addBox(mhydpVec3{trayW*0.5 - wallT*0.5, trayY + trayH*0.5, 0}, mhydpVec3{wallT, trayH, trayD - wallT*2})

		// Dark nutrient substrate / hydroton bed inside the trough.
		subTopY := trayY + trayH - 0.018
		ms.substrate.addBox(mhydpVec3{0, trayY + wallT + (subTopY-trayY-wallT)*0.5, 0}, mhydpVec3{trayW - wallT*2.1, subTopY - trayY - wallT, trayD - wallT*2.1})

		// Feed & drain branch stubs from risers into each tray.
		ms.aluminum.addCylinder(mhydpVec3{supplyX, trayY + trayH*0.5, pipeZ}, mhydpVec3{trayW * 0.48, trayY + trayH*0.5, pipeZ + 0.05}, 0.012, 0.012, 8, true, true)
		ms.aluminum.addCylinder(mhydpVec3{drainX, trayY + trayH*0.35, pipeZ}, mhydpVec3{-trayW * 0.48, trayY + trayH*0.35, pipeZ + 0.05}, 0.012, 0.012, 8, true, true)

		// Net-pot collars & leafy crop clusters.
		innerW := trayW - wallT*2 - 0.14
		innerD := trayD - wallT*2 - 0.12
		plantR := math.Min(0.14, math.Min(innerW/float64(potsX), innerD/float64(potsZ))*0.56)
		plantH := math.Min(0.24, (tierSpacing-trayH)*0.52)
		for ix := 0; ix < potsX; ix++ {
			fx := 0.0
			if potsX > 1 {
				fx = (float64(ix)/float64(potsX-1) - 0.5) * innerW
			}
			for iz := 0; iz < potsZ; iz++ {
				fz := 0.0
				if potsZ > 1 {
					fz = (float64(iz)/float64(potsZ-1) - 0.5) * innerD
				}
				jx := fx + rng.rangeF(-0.015, 0.015)
				jz := fz + rng.rangeF(-0.015, 0.015)
				ms.darkMetal.addHollowCylinder(
					mhydpVec3{jx, subTopY - 0.005, jz},
					mhydpVec3{jx, subTopY + 0.018, jz},
					plantR*0.42, plantR*0.31, 10,
				)
				if cfg.plants {
					mhydpAddPlantCluster(ms.foliage, ms.foliageLight, mhydpVec3{jx, subTopY + 0.01, jz}, mhydpVec3{0, 1, 0}, plantR*rng.rangeF(0.88, 1.15), plantH*rng.rangeF(0.85, 1.15), rng)
				}
			}
		}

		// Overhead LED grow light fixture bar suspended beneath the next tier (or top frame).
		lightY := trayY + tierSpacing - 0.055
		barLen := trayW - 0.04
		for _, lz := range []float64{-trayD * 0.24, trayD * 0.24} {
			// Aluminum heatsink body.
			ms.aluminum.addBox(mhydpVec3{0, lightY + 0.016, lz}, mhydpVec3{barLen, 0.024, 0.068})
			// End mounting brackets.
			ms.darkMetal.addBox(mhydpVec3{-barLen * 0.48, lightY + 0.032, lz}, mhydpVec3{0.025, 0.035, 0.072})
			ms.darkMetal.addBox(mhydpVec3{barLen * 0.48, lightY + 0.032, lz}, mhydpVec3{0.025, 0.035, 0.072})
			// Dual emissive LED strips (magenta full-spectrum + daylight fill).
			ms.ledMagenta.addBox(mhydpVec3{0, lightY + 0.001, lz - 0.014}, mhydpVec3{barLen - 0.06, 0.008, 0.018})
			ms.ledWhite.addBox(mhydpVec3{0, lightY + 0.001, lz + 0.014}, mhydpVec3{barLen - 0.06, 0.008, 0.018})
		}
	}

	// Side-mounted digital climate & nutrient telemetry panel on the right front post.
	ctrlY := math.Min(1.38, h*0.58)
	ctrlX := halfW + postR + 0.032
	ms.composite.addBox(mhydpVec3{ctrlX, ctrlY, halfD * 0.45}, mhydpVec3{0.062, 0.24, 0.18})
	ms.darkMetal.addBox(mhydpVec3{ctrlX + 0.030, ctrlY + 0.02, halfD * 0.45}, mhydpVec3{0.010, 0.14, 0.14})
	ms.ledWhite.addBox(mhydpVec3{ctrlX + 0.036, ctrlY + 0.02, halfD * 0.45}, mhydpVec3{0.006, 0.11, 0.115})
	ms.ledMagenta.addBox(mhydpVec3{ctrlX + 0.036, ctrlY - 0.075, halfD*0.45 - 0.04}, mhydpVec3{0.006, 0.018, 0.03})

	// Optional translucent humidity-retention side glass panels.
	if cfg.glass {
		panelH := zoneTop - zoneBottom - 0.04
		panelY := zoneBottom + panelH*0.5 + 0.02
		panelD := d - postR*4.0
		ms.glass.addBox(mhydpVec3{-halfW, panelY, 0}, mhydpVec3{0.010, panelH, panelD})
		ms.glass.addBox(mhydpVec3{halfW, panelY, 0}, mhydpVec3{0.010, panelH, panelD})
	}
}

// --- Style 2: Vertical Cylindrical Aeroponic Farm Tower ---

func mhydpBuildTower(ms *mhydpMats, cfg mhydpConfig, rng *mhydpRNG) {
	radius := math.Min(cfg.width, cfg.depth) * 0.5
	h := cfg.height
	tiers := cfg.tiers

	baseH := math.Min(0.42, h*0.19)
	footH := 0.045
	coreR := radius * 0.34
	haloR := radius * 0.90

	// Rubberized leveling feet (6 around base).
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2.0 * math.Pi
		fx, fz := math.Cos(ang)*(radius*0.84), math.Sin(ang)*(radius*0.84)
		ms.darkMetal.addCylinder(mhydpVec3{fx, 0, fz}, mhydpVec3{fx, footH, fz}, 0.055, 0.045, 10, true, true)
	}

	// Base cylindrical nutrient reservoir sump.
	ms.composite.addCylinder(mhydpVec3{0, footH, 0}, mhydpVec3{0, footH + baseH, 0}, radius*0.95, radius*0.88, 28, true, true)
	ms.aluminum.addTorus(mhydpVec3{0, footH + 0.04, 0}, mhydpVec3{0, 1, 0}, radius*0.95, 0.018, 28, 10)
	ms.aluminum.addTorus(mhydpVec3{0, footH + baseH, 0}, mhydpVec3{0, 1, 0}, radius*0.88, 0.022, 28, 10)

	// External base water pump & pressure manifold on +X side.
	pumpY := footH + baseH*0.42
	ms.darkMetal.addCylinder(mhydpVec3{radius * 0.85, pumpY, -0.09}, mhydpVec3{radius * 0.85, pumpY, 0.09}, 0.072, 0.072, 14, true, true)
	ms.aluminum.addCylinder(mhydpVec3{radius * 0.85, pumpY + 0.06, 0}, mhydpVec3{radius * 0.62, footH + baseH + 0.08, 0}, 0.022, 0.022, 10, true, true)
	ms.darkMetal.addCylinder(mhydpVec3{radius * 0.85, pumpY + 0.12, 0.04}, mhydpVec3{radius * 0.85, pumpY + 0.15, 0.04}, 0.032, 0.032, 12, true, true)

	// Base digital climate/mist control panel on +Z front.
	ms.composite.addBox(mhydpVec3{0, footH + baseH*0.58, radius * 0.90}, mhydpVec3{0.22, 0.15, 0.06})
	ms.darkMetal.addBox(mhydpVec3{0, footH + baseH*0.58, radius*0.90 + 0.028}, mhydpVec3{0.17, 0.105, 0.012})
	ms.ledWhite.addBox(mhydpVec3{0, footH + baseH*0.59, radius*0.90 + 0.036}, mhydpVec3{0.145, 0.075, 0.006})
	ms.ledMagenta.addBox(mhydpVec3{-0.05, footH + baseH*0.52, radius*0.90 + 0.036}, mhydpVec3{0.028, 0.012, 0.006})

	// Central vertical aeroponic column & top mist-manifold cap.
	colBottom := footH + baseH
	colTop := h - 0.18
	ms.composite.addCylinder(mhydpVec3{0, colBottom, 0}, mhydpVec3{0, colTop, 0}, coreR, coreR*0.92, 24, true, true)
	ms.aluminum.addCylinder(mhydpVec3{0, colTop, 0}, mhydpVec3{0, colTop + 0.08, 0}, coreR*1.06, coreR*0.75, 24, true, true)
	ms.darkMetal.addSphere(mhydpVec3{0, colTop + 0.08, 0}, coreR*0.65, 0.05, coreR*0.65, 16, 8)

	// Staggered plant pods spiraling up the core column.
	podZoneBottom := colBottom + 0.14
	podZoneTop := colTop - 0.14
	tierStep := (podZoneTop - podZoneBottom) / float64(tiers)
	podsPerRing := 6

	for ti := 0; ti < tiers; ti++ {
		ringY := podZoneBottom + (float64(ti)+0.5)*tierStep
		// Modular segment flange ring.
		ms.aluminum.addTorus(mhydpVec3{0, ringY - tierStep*0.48, 0}, mhydpVec3{0, 1, 0}, coreR*0.99, 0.012, 24, 8)

		angleOffset := float64(ti) * (math.Pi / float64(podsPerRing))
		for pi := 0; pi < podsPerRing; pi++ {
			ang := angleOffset + float64(pi)/float64(podsPerRing)*2.0*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mhydpVec3{ca, 0, sa}
			podStart := mhydpVec3{ca * (coreR * 0.80), ringY - 0.02, sa * (coreR * 0.80)}
			podDir := rad.scale(0.80).add(mhydpVec3{0, 0.60, 0}).norm()
			podLen := math.Min(0.16, radius*0.26)
			podEnd := podStart.add(podDir.scale(podLen))
			podR := math.Min(0.062, tierStep*0.24)

			// Angled white composite planting pod cup.
			ms.composite.addCylinder(podStart, podEnd, podR*0.78, podR, 12, false, false)
			ms.aluminum.addTorus(podEnd, podDir, podR*0.98, 0.008, 12, 6)
			// Dark root-plug substrate disk inside pod mouth.
			ms.substrate.addCylinder(podStart.add(podDir.scale(podLen*0.72)), podEnd.sub(podDir.scale(0.006)), podR*0.78, podR*0.84, 10, false, true)

			if cfg.plants {
				plantR := math.Min(0.14, podR*2.1)
				plantH := math.Min(0.18, tierStep*0.55)
				mhydpAddPlantCluster(ms.foliage, ms.foliageLight, podEnd, podDir, plantR*rng.rangeF(0.85, 1.15), plantH*rng.rangeF(0.85, 1.15), rng)
			}
		}
	}

	// Three vertical brushed-aluminum support struts rising to the ring LED halo.
	haloY := h - 0.06
	for i := 0; i < 3; i++ {
		ang := float64(i)/3.0*2.0*math.Pi + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mhydpVec3{ca * haloR * 0.94, colBottom, sa * haloR * 0.94}
		pTop := mhydpVec3{ca * haloR, haloY, sa * haloR}
		ms.aluminum.addCylinder(pBot, pTop, 0.018, 0.016, 10, true, true)
		// Vertical inward-facing supplemental LED strip along each strut.
		stripBot := pBot.add(mhydpVec3{-ca * 0.020, 0.16, -sa * 0.020})
		stripTop := pTop.add(mhydpVec3{-ca * 0.020, -0.14, -sa * 0.020})
		ms.ledMagenta.addOrientedBox(stripBot, stripTop, 0.014, 0.010, mhydpVec3{-ca, 0, -sa})
		// Radial spider arm connecting strut top to central column cap.
		ms.aluminum.addCylinder(pTop, mhydpVec3{0, colTop + 0.05, 0}, 0.014, 0.014, 8, true, true)
	}

	// Overhead ring LED halo housing & dual emissive LED rings.
	ms.aluminum.addTorus(mhydpVec3{0, haloY, 0}, mhydpVec3{0, 1, 0}, haloR, 0.032, 32, 12)
	ms.ledMagenta.addTorus(mhydpVec3{0, haloY - 0.026, 0}, mhydpVec3{0, 1, 0}, haloR*0.98, 0.011, 32, 8)
	ms.ledWhite.addTorus(mhydpVec3{0, haloY - 0.028, 0}, mhydpVec3{0, 1, 0}, haloR*0.94, 0.009, 32, 8)

	// Translucent cylindrical mist chamber glass skirt around the aeroponic column.
	if cfg.glass {
		skirtR := haloR * 0.88
		skirtBot := colBottom + 0.04
		skirtTop := colTop - 0.06
		ms.glass.addHollowCylinder(mhydpVec3{0, skirtBot, 0}, mhydpVec3{0, skirtTop, 0}, skirtR, skirtR-0.010, 32)
		ms.aluminum.addTorus(mhydpVec3{0, skirtBot, 0}, mhydpVec3{0, 1, 0}, skirtR, 0.014, 32, 8)
		ms.aluminum.addTorus(mhydpVec3{0, skirtTop, 0}, mhydpVec3{0, 1, 0}, skirtR, 0.014, 32, 8)
	}
}

// --- Style 3: Enclosed Curved Glass Mars Bio-Planter Incubator Bed ---

func mhydpBuildPod(ms *mhydpMats, cfg mhydpConfig, rng *mhydpRNG) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	legH := math.Min(0.36, h*0.24)
	tubH := math.Min(0.38, h*0.26)
	tubBottomY := legH
	tubTopY := legH + tubH
	archH := math.Max(0.35, h-tubTopY-0.04)

	halfW := w * 0.5
	halfD := d * 0.5

	// Heavy-duty landing-module legs & horizontal aluminum skid rails.
	legX := halfW * 0.78
	legZ := halfD * 0.78
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := mhydpVec3{sx * legX, 0.03, sz * legZ}
			pTop := mhydpVec3{sx * (legX * 0.90), tubBottomY + 0.02, sz * (legZ * 0.86)}
			ms.darkMetal.addOrientedBox(pBot, pTop, 0.065, 0.065, mhydpVec3{0, 0, 1})
			ms.darkMetal.addCylinder(mhydpVec3{pBot.x, 0, pBot.z}, mhydpVec3{pBot.x, 0.035, pBot.z}, 0.06, 0.05, 12, true, true)
		}
		// Longitudinal skid rail linking front and back legs.
		ms.aluminum.addBox(mhydpVec3{sx * legX, 0.055, 0}, mhydpVec3{0.045, 0.035, legZ * 2.0})
	}
	// Cross brace under the tub.
	ms.aluminum.addBox(mhydpVec3{0, legH * 0.45, 0}, mhydpVec3{legX * 1.85, 0.04, 0.05})

	// Raised sterile white composite incubator tub (floor + thick beveled walls).
	wallT := 0.075
	ms.composite.addBox(mhydpVec3{0, tubBottomY + 0.05, 0}, mhydpVec3{w - 0.04, 0.10, d - 0.04})
	ms.composite.addBox(mhydpVec3{0, tubBottomY + tubH*0.5, halfD - wallT*0.5}, mhydpVec3{w, tubH, wallT})
	ms.composite.addBox(mhydpVec3{0, tubBottomY + tubH*0.5, -halfD + wallT*0.5}, mhydpVec3{w, tubH, wallT})
	ms.composite.addBox(mhydpVec3{-halfW + wallT*0.5, tubBottomY + tubH*0.5, 0}, mhydpVec3{wallT, tubH, d - wallT*2})
	ms.composite.addBox(mhydpVec3{halfW - wallT*0.5, tubBottomY + tubH*0.5, 0}, mhydpVec3{wallT, tubH, d - wallT*2})

	// Brushed-aluminum pressurized seal rim around the tub perimeter.
	rimH := 0.028
	ms.aluminum.addBox(mhydpVec3{0, tubTopY + rimH*0.5, halfD - wallT*0.4}, mhydpVec3{w + 0.03, rimH, wallT * 0.9})
	ms.aluminum.addBox(mhydpVec3{0, tubTopY + rimH*0.5, -halfD + wallT*0.4}, mhydpVec3{w + 0.03, rimH, wallT * 0.9})
	ms.aluminum.addBox(mhydpVec3{-halfW + wallT*0.4, tubTopY + rimH*0.5, 0}, mhydpVec3{wallT * 0.9, rimH, d + 0.03})
	ms.aluminum.addBox(mhydpVec3{halfW - wallT*0.4, tubTopY + rimH*0.5, 0}, mhydpVec3{wallT * 0.9, rimH, d + 0.03})

	// Rich dark soil / substrate bed inside the tub.
	bedW := w - wallT*2.1
	bedD := d - wallT*2.1
	bedTopY := tubTopY - 0.035
	bedH := tubH - 0.12
	ms.substrate.addBox(mhydpVec3{0, bedTopY - bedH*0.5, 0}, mhydpVec3{bedW, bedH, bedD})

	// Drip-irrigation aluminum pipes along front and back inner walls.
	for _, sz := range []float64{-1, 1} {
		ms.aluminum.addCylinder(
			mhydpVec3{-bedW * 0.48, bedTopY + 0.02, sz * (bedD*0.5 - 0.03)},
			mhydpVec3{bedW * 0.48, bedTopY + 0.02, sz * (bedD*0.5 - 0.03)},
			0.012, 0.012, 10, true, true,
		)
	}

	// Thriving rows of leafy crops & sprouts across the planter bed.
	colsX := int(math.Max(4, math.Round(bedW/0.30)))
	rowsZ := int(math.Max(2, math.Round(bedD/0.30)))
	innerW := bedW - 0.18
	innerD := bedD - 0.18
	plantR := math.Min(0.16, math.Min(innerW/float64(colsX), innerD/float64(rowsZ))*0.62)
	plantH := math.Min(0.28, archH*0.44)

	for ix := 0; ix < colsX; ix++ {
		fx := 0.0
		if colsX > 1 {
			fx = (float64(ix)/float64(colsX-1) - 0.5) * innerW
		}
		for iz := 0; iz < rowsZ; iz++ {
			fz := 0.0
			if rowsZ > 1 {
				fz = (float64(iz)/float64(rowsZ-1) - 0.5) * innerD
			}
			jx := fx + rng.rangeF(-0.02, 0.02)
			jz := fz + rng.rangeF(-0.02, 0.02)
			// Small soil mound around each plant base.
			ms.substrate.addSphere(mhydpVec3{jx, bedTopY, jz}, plantR*0.45, 0.025, plantR*0.45, 8, 5)
			if cfg.plants {
				mhydpAddPlantCluster(ms.foliage, ms.foliageLight, mhydpVec3{jx, bedTopY + 0.015, jz}, mhydpVec3{0, 1, 0}, plantR*rng.rangeF(0.85, 1.22), plantH*rng.rangeF(0.85, 1.20), rng)
			}
		}
	}

	// Arched brushed-aluminum UV lighting frame ribs & overhead spine.
	archBaseY := tubTopY + rimH
	archRadZ := halfD - wallT*0.45
	ribCount := 3
	if w > 2.6 {
		ribCount = 4
	}
	for i := 0; i < ribCount; i++ {
		fx := (float64(i)/float64(ribCount-1) - 0.5) * (w - wallT*1.1)
		ms.aluminum.addArchTube(fx, archBaseY, archRadZ, archH, 0.020, 20, 10)
	}
	// Longitudinal overhead spine housing.
	spineY := archBaseY + archH
	ms.aluminum.addBox(mhydpVec3{0, spineY, 0}, mhydpVec3{w - wallT, 0.036, 0.11})
	// Dual emissive UV magenta + warm-white grow-light tubes under the arch spine.
	tubeLen := w - wallT*1.6
	ms.ledMagenta.addCylinder(mhydpVec3{-tubeLen * 0.5, spineY - 0.026, -0.028}, mhydpVec3{tubeLen * 0.5, spineY - 0.026, -0.028}, 0.012, 0.012, 10, true, true)
	ms.ledWhite.addCylinder(mhydpVec3{-tubeLen * 0.5, spineY - 0.026, 0.028}, mhydpVec3{tubeLen * 0.5, spineY - 0.026, 0.028}, 0.012, 0.012, 10, true, true)

	// Enclosed curved translucent glass canopy shell.
	if cfg.glass {
		ms.glass.addArchCanopy(archBaseY, halfW-wallT*0.55, archRadZ-0.012, archH-0.012, 22)
	}

	// Digital climate control panel on the front-right apron of the incubator tub.
	ctrlX := halfW * 0.45
	ctrlY := tubBottomY + tubH*0.56
	ctrlZ := halfD + 0.028
	ms.composite.addBox(mhydpVec3{ctrlX, ctrlY, ctrlZ}, mhydpVec3{0.28, 0.18, 0.055})
	ms.darkMetal.addBox(mhydpVec3{ctrlX, ctrlY + 0.01, ctrlZ + 0.025}, mhydpVec3{0.22, 0.11, 0.012})
	ms.ledWhite.addBox(mhydpVec3{ctrlX, ctrlY + 0.012, ctrlZ + 0.033}, mhydpVec3{0.19, 0.085, 0.006})
	ms.ledMagenta.addBox(mhydpVec3{ctrlX - 0.075, ctrlY - 0.06, ctrlZ + 0.031}, mhydpVec3{0.032, 0.015, 0.006})

	// Rear atmospheric scrubber / water-reclaim canister mounted on the back face.
	canR := math.Min(0.09, tubH*0.26)
	ms.darkMetal.addCylinder(mhydpVec3{-halfW * 0.45, tubBottomY + 0.04, -halfD - canR - 0.01}, mhydpVec3{-halfW * 0.45, tubTopY - 0.02, -halfD - canR - 0.01}, canR, canR, 14, true, true)
	ms.aluminum.addCylinder(mhydpVec3{-halfW * 0.45, tubBottomY + tubH*0.72, -halfD - canR}, mhydpVec3{-halfW * 0.45, tubBottomY + tubH*0.72, -halfD + 0.02}, 0.022, 0.022, 10, true, true)
}

// --- Assembly & GLB Export ---

func mhydpBuild(opts mhydpOptions) (*scenemodel.Built, mhydpReport, error) {
	cfg, err := mhydpResolveConfig(opts)
	if err != nil {
		return nil, mhydpReport{}, err
	}

	ms := mhydpNewMats()
	rng := mhydpNewRNG(cfg.seed)

	switch cfg.style {
	case "rack":
		mhydpBuildRack(ms, cfg, rng)
	case "tower":
		mhydpBuildTower(ms, cfg, rng)
	case "pod":
		mhydpBuildPod(ms, cfg, rng)
	default:
		return nil, mhydpReport{}, fmt.Errorf("gen mesh hydroponics: unsupported style %q", cfg.style)
	}

	ms.groundAndCenter()

	magEmissive := math3d.Vec3{}
	whiteEmissive := math3d.Vec3{}
	if cfg.lit {
		magEmissive = math3d.Vec3{X: 1.80, Y: 0.35, Z: 1.35}
		whiteEmissive = math3d.Vec3{X: 0.65, Y: 1.35, Z: 1.45}
	}

	type mhydpMatDef struct {
		sub *mhydpSubmesh
		mat scenemodel.Material
	}
	matDefs := []mhydpMatDef{
		{
			sub: ms.composite,
			mat: scenemodel.Material{
				Name:        "hydroponics_composite",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1.0},
				Roughness:   0.30,
				Metallic:    0.05,
			},
		},
		{
			sub: ms.aluminum,
			mat: scenemodel.Material{
				Name:      "hydroponics_aluminum",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.78, Z: 0.82, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.darkMetal,
			mat: scenemodel.Material{
				Name:      "hydroponics_dark_metal",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.24, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.72,
			},
		},
		{
			sub: ms.substrate,
			mat: scenemodel.Material{
				Name:      "hydroponics_substrate",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.15, Z: 0.12, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.foliage,
			mat: scenemodel.Material{
				Name:        "hydroponics_foliage",
				BaseColor:   math3d.Vec4{X: 0.18, Y: 0.54, Z: 0.26, W: 1.0},
				Roughness:   0.56,
				Metallic:    0.02,
				DoubleSided: true,
			},
		},
		{
			sub: ms.foliageLight,
			mat: scenemodel.Material{
				Name:        "hydroponics_foliage_bright",
				BaseColor:   math3d.Vec4{X: 0.35, Y: 0.72, Z: 0.30, W: 1.0},
				Roughness:   0.50,
				Metallic:    0.02,
				DoubleSided: true,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:        "hydroponics_glass",
				BaseColor:   math3d.Vec4{X: 0.80, Y: 0.92, Z: 0.96, W: 0.24},
				Roughness:   0.08,
				Metallic:    0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.ledMagenta,
			mat: scenemodel.Material{
				Name:      "hydroponics_led_magenta",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.30, Z: 0.78, W: 1.0},
				Emissive:  magEmissive,
				Roughness: 0.20,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.ledWhite,
			mat: scenemodel.Material{
				Name:      "hydroponics_led_white",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.94, Z: 1.00, W: 1.0},
				Emissive:  whiteEmissive,
				Roughness: 0.20,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hydroponics")
	if err := root.AddChild(node); err != nil {
		return nil, mhydpReport{}, fmt.Errorf("gen mesh hydroponics: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hydroponics": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hydroponics",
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

	rep := mhydpReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Tiers:       cfg.tiers,
		Lit:         cfg.lit,
		Glass:       cfg.glass,
		Plants:      cfg.plants,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mhydpCleanVec3(bMin),
		BoundsMax:   mhydpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhydpCleanVec3(v [3]float64) [3]float64 {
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

func mhydpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mhydp-*.tmp")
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

func mhydpWriteGLB(outPath string, opts mhydpOptions) (mhydpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhydpReport{}, errors.New("gen mesh hydroponics: output path is required")
	}

	built, rep, err := mhydpBuild(opts)
	if err != nil {
		return mhydpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhydpReport{}, fmt.Errorf("gen mesh hydroponics: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhydpReport{}, fmt.Errorf("gen mesh hydroponics: mkdir: %w", err)
	}
	if err := mhydpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhydpReport{}, fmt.Errorf("gen mesh hydroponics: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
