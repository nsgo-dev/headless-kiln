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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshfirepitCommand = &clikit.Command{
	Name:    "meshfirepit",
	Summary: "Generate procedural 3D fire pit and hearth prop GLBs (stone, viking, modern)",
	Define:  mfptDefine,
}

const (
	mfptDefaultStyle = "stone"
	mfptDefaultSeed  = int64(1)
	mfptMinDim       = 0.3
	mfptMaxDim       = 12.0
	mfptMinHeight    = 0.15
	mfptMaxHeight    = 4.0
)

type mfptOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mfptReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfptResult struct {
	clikit.Result
	mfptReport
}

func mfptDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "viking":
		return 2.40, 1.15, 0.38
	case "modern":
		return 1.60, 1.60, 0.48
	default: // stone
		return 1.40, 1.40, 0.45
	}
}

func mfptValidStyle(style string) bool {
	switch style {
	case "stone", "viking", "modern":
		return true
	default:
		return false
	}
}

func mfptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfptDefaultStyle, "fire pit `style`: stone, viking, or modern")
	fs.Float64Var(&width, "width", 0, "overall pit `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall pit `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "pit rim `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "include glowing ember bed and sculpted flames")
	fs.Int64Var(&seed, "seed", mfptDefaultSeed, "deterministic PRNG `seed` for stone, log, rock, and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh firepit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh firepit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mfptValidStyle(style) {
			return clikit.Usagef("-style must be stone, viking, or modern, got %q", style)
		}

		defW, defD, defH := mfptDefaultDims(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mfptMinDim || width > mfptMaxDim {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mfptMinDim, mfptMaxDim, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mfptMinDim || depth > mfptMaxDim {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mfptMinDim, mfptMaxDim, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mfptMinHeight || height > mfptMaxHeight {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mfptMinHeight, mfptMaxHeight, height)
		}

		opts := mfptOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mfptWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfptResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfirepit"},
			mfptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mfptRNG struct {
	state uint64
}

func mfptNewRNG(seed int64) *mfptRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfptRNG{state: s}
}

func (r *mfptRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfptRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfptRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Definitions & Mesh Builder
// -----------------------------------------------------------------------------

type mfptMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mfptSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfptEntry struct {
	spec mfptMatSpec
	sub  *mfptSubmesh
}

type mfptBuilder struct {
	flagstone   *mfptSubmesh
	capstone    *mfptSubmesh
	iron        *mfptSubmesh
	corten      *mfptSubmesh
	concrete    *mfptSubmesh
	charredWood *mfptSubmesh
	ashBed      *mfptSubmesh
	lavaRock    *mfptSubmesh
	emberGlow   *mfptSubmesh
	flameCore   *mfptSubmesh
}

func mfptNewBuilder() *mfptBuilder {
	return &mfptBuilder{
		flagstone:   &mfptSubmesh{},
		capstone:    &mfptSubmesh{},
		iron:        &mfptSubmesh{},
		corten:      &mfptSubmesh{},
		concrete:    &mfptSubmesh{},
		charredWood: &mfptSubmesh{},
		ashBed:      &mfptSubmesh{},
		lavaRock:    &mfptSubmesh{},
		emberGlow:   &mfptSubmesh{},
		flameCore:   &mfptSubmesh{},
	}
}

func (b *mfptBuilder) entries() []mfptEntry {
	return []mfptEntry{
		{
			spec: mfptMatSpec{name: "flagstone", color: [3]float32{0.44, 0.41, 0.37}, roughness: 0.88, metallic: 0.0},
			sub:  b.flagstone,
		},
		{
			spec: mfptMatSpec{name: "capstone", color: [3]float32{0.55, 0.52, 0.47}, roughness: 0.80, metallic: 0.0},
			sub:  b.capstone,
		},
		{
			spec: mfptMatSpec{name: "forged_iron", color: [3]float32{0.14, 0.14, 0.16}, roughness: 0.46, metallic: 0.86},
			sub:  b.iron,
		},
		{
			spec: mfptMatSpec{name: "corten_steel", color: [3]float32{0.55, 0.24, 0.12}, roughness: 0.72, metallic: 0.56},
			sub:  b.corten,
		},
		{
			spec: mfptMatSpec{name: "concrete", color: [3]float32{0.58, 0.57, 0.54}, roughness: 0.82, metallic: 0.0},
			sub:  b.concrete,
		},
		{
			spec: mfptMatSpec{name: "charred_timber", color: [3]float32{0.18, 0.12, 0.09}, roughness: 0.90, metallic: 0.0},
			sub:  b.charredWood,
		},
		{
			spec: mfptMatSpec{name: "ash_bed", color: [3]float32{0.20, 0.19, 0.18}, roughness: 0.96, metallic: 0.0},
			sub:  b.ashBed,
		},
		{
			spec: mfptMatSpec{name: "lava_rock", color: [3]float32{0.11, 0.10, 0.11}, roughness: 0.94, metallic: 0.02},
			sub:  b.lavaRock,
		},
		{
			spec: mfptMatSpec{name: "ember_glow", color: [3]float32{0.96, 0.32, 0.06}, emissive: [3]float32{1.85, 0.52, 0.08}, roughness: 0.78, metallic: 0.0},
			sub:  b.emberGlow,
		},
		{
			spec: mfptMatSpec{name: "flame_core", color: [3]float32{1.00, 0.70, 0.18}, emissive: [3]float32{2.10, 1.15, 0.24}, roughness: 0.32, metallic: 0.0},
			sub:  b.flameCore,
		},
	}
}

// -----------------------------------------------------------------------------
// Low-Level Vector & Geometry Primitives
// -----------------------------------------------------------------------------

func mfptV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mfptV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mfptNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mfptCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (s *mfptSubmesh) addVertex(p math3d.Vec3, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mfptSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mfptSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mfptSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mfptCross(ux, uy, uz, vx, vy, vz)
	n := mfptNorm3(nx, ny, nz)
	i0 := s.addVertex(mfptV3(p0[0], p0[1], p0[2]), n, mfptV2(u0, v0))
	i1 := s.addVertex(mfptV3(p1[0], p1[1], p1[2]), n, mfptV2(u1, v0))
	i2 := s.addVertex(mfptV3(p2[0], p2[1], p2[2]), n, mfptV2(u1, v1))
	i3 := s.addVertex(mfptV3(p3[0], p3[1], p3[2]), n, mfptV2(u0, v1))
	s.addQuad(i0, i1, i2, i3)
}

func (s *mfptSubmesh) addFlatTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mfptCross(ux, uy, uz, vx, vy, vz)
	n := mfptNorm3(nx, ny, nz)
	i0 := s.addVertex(mfptV3(p0[0], p0[1], p0[2]), n, mfptV2(uv0[0], uv0[1]))
	i1 := s.addVertex(mfptV3(p1[0], p1[1], p1[2]), n, mfptV2(uv1[0], uv1[1]))
	i2 := s.addVertex(mfptV3(p2[0], p2[1], p2[2]), n, mfptV2(uv2[0], uv2[1]))
	s.addTri(i0, i1, i2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (s *mfptSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addFlatQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, sx, sy)
	// -Z back
	s.addFlatQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, sx, sy)
	// +X right
	s.addFlatQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 0, 0, sz, sy)
	// -X left
	s.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 0, 0, sz, sy)
	// +Y top
	s.addFlatQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 0, sx, sz)
	// -Y bottom
	s.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, 0, sx, sz)
}

// addRotatedBoxY appends a box rotated around the Y axis by yaw radians.
func (s *mfptSubmesh) addRotatedBoxY(cx, cy, cz, sx, sy, sz, yaw float64) {
	c, sn := math.Cos(yaw), math.Sin(yaw)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*c - lz*sn,
			cy + ly,
			cz + lx*sn + lz*c,
		}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	s.addFlatQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	s.addFlatQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	s.addFlatQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	s.addFlatQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	s.addFlatQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	s.addFlatQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

// addWedgeArc appends a curved masonry/bench block spanning angle [a0, a1] and radius [rIn, rOut].
func (s *mfptSubmesh) addWedgeArc(rIn, rOut, y0, y1, a0, a1 float64, segs int) {
	if segs < 1 {
		segs = 1
	}
	h := y1 - y0
	da := (a1 - a0) / float64(segs)

	for i := 0; i < segs; i++ {
		t0 := a0 + float64(i)*da
		t1 := a0 + float64(i+1)*da
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		in0b := [3]float64{rIn * c0, y0, rIn * s0}
		in1b := [3]float64{rIn * c1, y0, rIn * s1}
		in0t := [3]float64{rIn * c0, y1, rIn * s0}
		in1t := [3]float64{rIn * c1, y1, rIn * s1}

		out0b := [3]float64{rOut * c0, y0, rOut * s0}
		out1b := [3]float64{rOut * c1, y0, rOut * s1}
		out0t := [3]float64{rOut * c0, y1, rOut * s0}
		out1t := [3]float64{rOut * c1, y1, rOut * s1}

		arcOut := rOut * da
		arcIn := rIn * da

		// Outer face (outward normal)
		s.addFlatQuad(out1b, out0b, out0t, out1t, 0, 0, arcOut, h)
		// Inner face (inward normal)
		s.addFlatQuad(in0b, in1b, in1t, in0t, 0, 0, arcIn, h)
		// Top face (+Y)
		s.addFlatQuad(in0t, in1t, out1t, out0t, 0, 0, arcOut, rOut-rIn)
		// Bottom face (-Y)
		s.addFlatQuad(out0b, out1b, in1b, in0b, 0, 0, arcOut, rOut-rIn)
	}

	// End caps at a0 and a1
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	s.addFlatQuad(
		[3]float64{rOut * c0, y0, rOut * s0},
		[3]float64{rIn * c0, y0, rIn * s0},
		[3]float64{rIn * c0, y1, rIn * s0},
		[3]float64{rOut * c0, y1, rOut * s0},
		0, 0, rOut-rIn, h,
	)
	s.addFlatQuad(
		[3]float64{rIn * c1, y0, rIn * s1},
		[3]float64{rOut * c1, y0, rOut * s1},
		[3]float64{rOut * c1, y1, rOut * s1},
		[3]float64{rIn * c1, y1, rIn * s1},
		0, 0, rOut-rIn, h,
	)
}

// addRing appends a closed circular ring centered at (0, y0..y1, 0).
func (s *mfptSubmesh) addRing(rIn, rOut, y0, y1 float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	da := 2.0 * math.Pi / float64(segs)
	h := y1 - y0
	for i := 0; i < segs; i++ {
		t0 := float64(i) * da
		t1 := float64(i+1) * da
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		in0b := [3]float64{rIn * c0, y0, rIn * s0}
		in1b := [3]float64{rIn * c1, y0, rIn * s1}
		in0t := [3]float64{rIn * c0, y1, rIn * s0}
		in1t := [3]float64{rIn * c1, y1, rIn * s1}

		out0b := [3]float64{rOut * c0, y0, rOut * s0}
		out1b := [3]float64{rOut * c1, y0, rOut * s1}
		out0t := [3]float64{rOut * c0, y1, rOut * s0}
		out1t := [3]float64{rOut * c1, y1, rOut * s1}

		arcOut := rOut * da
		arcIn := rIn * da

		s.addFlatQuad(out1b, out0b, out0t, out1t, 0, 0, arcOut, h)
		s.addFlatQuad(in0b, in1b, in1t, in0t, 0, 0, arcIn, h)
		s.addFlatQuad(in0t, in1t, out1t, out0t, 0, 0, arcOut, rOut-rIn)
		s.addFlatQuad(out0b, out1b, in1b, in0b, 0, 0, arcOut, rOut-rIn)
	}
}

// addCylinder appends a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (s *mfptSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 5 {
		segs = 5
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal frame (u, v, axis)
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mfptCross(refX, refY, refZ, ax, ay, az)
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx, vy, vz := mfptCross(ax, ay, az, ux, uy, uz)

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + r*(ca*ux+sa*vx),
			base[1] + r*(ca*uy+sa*vy),
			base[2] + r*(ca*uz+sa*vz),
		}
	}

	slope := (r0 - r1) / length
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ca*ux + sa*vx + slope*ax
		ny := ca*uy + sa*vy + slope*ay
		nz := ca*uz + sa*vz + slope*az
		n := mfptNorm3(nx, ny, nz)

		q0 := ringPt(p0, r0, ang)
		q1 := ringPt(p1, r1, ang)
		s.addVertex(mfptV3(q0[0], q0[1], q0[2]), n, mfptV2(frac, 0))
		s.addVertex(mfptV3(q1[0], q1[1], q1[2]), n, mfptV2(frac, length))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addQuad(i0, i2, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mfptNorm3(-ax, -ay, -az)
		cIdx := s.addVertex(mfptV3(p0[0], p0[1], p0[2]), n0, mfptV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			q := ringPt(p0, r0, ang)
			s.addVertex(mfptV3(q[0], q[1], q[2]), n0, mfptV2(0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang)))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := mfptNorm3(ax, ay, az)
		cIdx := s.addVertex(mfptV3(p1[0], p1[1], p1[2]), n1, mfptV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			q := ringPt(p1, r1, ang)
			s.addVertex(mfptV3(q[0], q[1], q[2]), n1, mfptV2(0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang)))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addRevolvedProfile revolves a closed or open (radius, y) profile around the Y axis.
// Profile points must be ordered so outward normals point to the right of the directed segment.
func (s *mfptSubmesh) addRevolvedProfile(profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	da := 2.0 * math.Pi / float64(segs)
	for p := 0; p < len(profile)-1; p++ {
		r0, y0 := profile[p][0], profile[p][1]
		r1, y1 := profile[p+1][0], profile[p+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Sqrt(dr*dr + dy*dy)
		if segLen < 1e-6 {
			continue
		}
		// Outward normal in (r, y) plane: (dy, -dr)
		nr := dy / segLen
		ny := -dr / segLen

		baseIdx := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * da
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mfptNorm3(nr*ca, ny, nr*sa)
			u := float64(i) / float64(segs)
			s.addVertex(mfptV3(r0*ca, y0, r0*sa), n, mfptV2(u, float64(p)*0.25))
			s.addVertex(mfptV3(r1*ca, y1, r1*sa), n, mfptV2(u, float64(p+1)*0.25))
		}
		for i := 0; i < segs; i++ {
			i0 := baseIdx + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			s.addQuad(i0, i1, i3, i2)
		}
	}
}

// addRock appends a faceted organic rock/coal chunk centered at (cx, cy, cz).
func (s *mfptSubmesh) addRock(cx, cy, cz, rx, ry, rz float64, rng *mfptRNG) {
	const rings = 3
	const segs = 7

	// Generate displaced spherical grid
	pts := make([][3]float64, (rings+1)*segs)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j < segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			jitter := rng.rangeF(0.78, 1.18)
			if r == 0 || r == rings {
				jitter = rng.rangeF(0.85, 1.10)
			}
			x := cx + rx*sp*math.Cos(theta)*jitter
			y := cy + ry*cp*jitter
			z := cz + rz*sp*math.Sin(theta)*jitter
			pts[r*segs+j] = [3]float64{x, y, z}
		}
	}
	topPole := [3]float64{cx, cy + ry*rng.rangeF(0.85, 1.10), cz}
	botPole := [3]float64{cx, cy - ry*rng.rangeF(0.85, 1.10), cz}

	// Top cap
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		p1 := pts[1*segs+j]
		p2 := pts[1*segs+jn]
		s.addFlatTri(topPole, p2, p1, [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})
	}
	// Middle band
	for r := 1; r < rings-1; r++ {
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			p00 := pts[r*segs+j]
			p01 := pts[r*segs+jn]
			p10 := pts[(r+1)*segs+j]
			p11 := pts[(r+1)*segs+jn]
			s.addFlatQuad(p11, p10, p00, p01, 1, 0, 0, 1)
		}
	}
	// Bottom cap
	lastRing := (rings - 1) * segs
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		p1 := pts[lastRing+j]
		p2 := pts[lastRing+jn]
		s.addFlatTri(botPole, p1, p2, [2]float64{0.5, 0}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

// addFlameTongue appends a sculpted tapered wavy flame tongue rising from (cx, cy, cz).
func (s *mfptSubmesh) addFlameTongue(cx, cy, cz, baseR, h, leanX, leanZ, twist float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	const levels = 5
	ringPts := make([][3]float64, levels*segs)
	for lv := 0; lv < levels; lv++ {
		t := float64(lv) / float64(levels)
		// Teardrop profile: widest around t=0.22, tapers smoothly toward apex
		rad := baseR * math.Sin(math.Pow(1.0-t, 0.72)*math.Pi*0.78+0.12) * (1.0 - 0.88*t*t)
		if rad < baseR*0.08 {
			rad = baseR * 0.08
		}
		y := cy + h*t
		wave := math.Sin(t * math.Pi * 1.6)
		ox := cx + leanX*t*t + 0.14*baseR*wave*math.Cos(twist)
		oz := cz + leanZ*t*t + 0.14*baseR*wave*math.Sin(twist)
		for j := 0; j < segs; j++ {
			ang := float64(j)/float64(segs)*2.0*math.Pi + twist*t
			// Slight elliptical cross section for organic flame ribbon look
			rx := rad * (1.0 + 0.25*math.Cos(ang*2.0))
			rz := rad * (1.0 - 0.15*math.Cos(ang*2.0))
			ringPts[lv*segs+j] = [3]float64{
				ox + rx*math.Cos(ang),
				y,
				oz + rz*math.Sin(ang),
			}
		}
	}
	apex := [3]float64{cx + leanX, cy + h, cz + leanZ}

	for lv := 0; lv < levels-1; lv++ {
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			p00 := ringPts[lv*segs+j]
			p01 := ringPts[lv*segs+jn]
			p10 := ringPts[(lv+1)*segs+j]
			p11 := ringPts[(lv+1)*segs+jn]
			s.addFlatQuad(p01, p00, p10, p11, 0, float64(lv)/float64(levels), 1, float64(lv+1)/float64(levels))
		}
	}
	topRing := (levels - 1) * segs
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		p0 := ringPts[topRing+j]
		p1 := ringPts[topRing+jn]
		s.addFlatTri(p1, p0, apex, [2]float64{1, 0.8}, [2]float64{0, 0.8}, [2]float64{0.5, 1})
	}
}

// -----------------------------------------------------------------------------
// Style 1: Backyard Stone Patio Fire Pit ("stone")
// -----------------------------------------------------------------------------

func mfptBuildStone(b *mfptBuilder, opts mfptOptions, rng *mfptRNG) {
	outerR := 0.5 * math.Min(opts.Width, opts.Depth)
	wallT := math.Max(0.16, outerR*0.26)
	innerR := math.Max(0.14, outerR-wallT)
	wallH := opts.Height

	// Compacted ash/hearth floor disc inside the pit
	ashH := math.Max(0.05, wallH*0.18)
	b.ashBed.addCylinder([3]float64{0, 0, 0}, [3]float64{0, ashH, 0}, innerR+0.02, innerR+0.01, 20, true, true)

	// Stacked flagstone courses (4 staggered courses)
	courses := 4
	capH := math.Max(0.055, wallH*0.16)
	bodyH := wallH - capH
	courseH := bodyH / float64(courses)
	stonesPerCourse := 14

	for c := 0; c < courses; c++ {
		y0 := float64(c) * courseH
		y1 := y0 + courseH - 0.004
		offset := 0.0
		if c%2 == 1 {
			offset = math.Pi / float64(stonesPerCourse)
		}
		da := 2.0 * math.Pi / float64(stonesPerCourse)
		for i := 0; i < stonesPerCourse; i++ {
			a0 := offset + float64(i)*da + 0.015
			a1 := offset + float64(i+1)*da - 0.015
			rInJ := innerR + rng.rangeF(-0.008, 0.010)
			rOutJ := outerR + rng.rangeF(-0.016, 0.018)
			y1J := y1 + rng.rangeF(-0.004, 0.004)
			b.flagstone.addWedgeArc(rInJ, rOutJ, y0, y1J, a0, a1, 2)
		}
	}

	// Overhanging dressed capstones around the top rim
	capCount := 12
	capDA := 2.0 * math.Pi / float64(capCount)
	for i := 0; i < capCount; i++ {
		a0 := float64(i)*capDA + 0.012
		a1 := float64(i+1)*capDA - 0.012
		rInC := innerR - 0.022
		rOutC := outerR + 0.032 + rng.rangeF(-0.005, 0.005)
		b.capstone.addWedgeArc(rInC, rOutC, bodyH, wallH, a0, a1, 2)
	}

	// Forged-iron inner fire ring liner & spark-screen collar rim
	linerR := innerR - 0.006
	b.iron.addRing(linerR-0.014, linerR, ashH, wallH+0.035, 24)
	// Decorative riveted iron collar band and 4 corner spark-screen tabs
	b.iron.addRing(linerR-0.022, linerR+0.012, wallH+0.02, wallH+0.048, 24)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		tx := (linerR - 0.005) * math.Cos(ang)
		tz := (linerR - 0.005) * math.Sin(ang)
		b.iron.addRotatedBoxY(tx, wallH+0.07, tz, 0.024, 0.06, 0.05, -ang)
	}

	// Swing-away forged-iron cooking grill grate mounted at side of stone ring
	postR := outerR + 0.065
	postX, postZ := postR, 0.0
	postH := wallH + 0.42
	// Ground anchor sleeve + vertical post
	b.iron.addCylinder([3]float64{postX, 0, postZ}, [3]float64{postX, postH, postZ}, 0.022, 0.020, 10, true, true)
	// Collar & swing arm reaching over half of the pit
	grateY := wallH + 0.16
	b.iron.addCylinder([3]float64{postX, grateY - 0.03, postZ}, [3]float64{postX, grateY + 0.03, postZ}, 0.034, 0.034, 10, true, true)
	grateCenterX := innerR * 0.22
	grateR := innerR * 0.62
	b.iron.addCylinder([3]float64{postX, grateY, postZ}, [3]float64{grateCenterX + grateR, grateY, 0}, 0.014, 0.014, 8, true, true)
	// Circular grill grate hoop (positioned at grateCenterX)
	hoopSegs := 20
	hoopDA := 2.0 * math.Pi / float64(hoopSegs)
	for i := 0; i < hoopSegs; i++ {
		t0 := float64(i) * hoopDA
		t1 := float64(i+1) * hoopDA
		p0 := [3]float64{grateCenterX + grateR*math.Cos(t0), grateY, grateR * math.Sin(t0)}
		p1 := [3]float64{grateCenterX + grateR*math.Cos(t1), grateY, grateR * math.Sin(t1)}
		b.iron.addCylinder(p0, p1, 0.011, 0.011, 6, false, false)
	}
	// Parallel grill bars inside the hoop
	barCount := 7
	for i := -barCount / 2; i <= barCount/2; i++ {
		zf := float64(i) * (grateR * 1.65 / float64(barCount))
		if math.Abs(zf) >= grateR*0.92 {
			continue
		}
		halfSpan := math.Sqrt(grateR*grateR - zf*zf)
		b.iron.addCylinder(
			[3]float64{grateCenterX - halfSpan, grateY, zf},
			[3]float64{grateCenterX + halfSpan, grateY, zf},
			0.006, 0.006, 6, true, true,
		)
	}
	// Top finial knob on grill post
	b.iron.addRock(postX, postH+0.02, postZ, 0.032, 0.032, 0.032, rng)

	// Charred split firewood logs stacked in a teepee/star inside the pit
	logCount := 7
	logLen := innerR * 1.15
	for i := 0; i < logCount; i++ {
		ang := float64(i)/float64(logCount)*2.0*math.Pi + rng.rangeF(-0.18, 0.18)
		rStart := innerR * rng.rangeF(0.62, 0.80)
		p0 := [3]float64{rStart * math.Cos(ang), ashH + 0.03, rStart * math.Sin(ang)}
		p1 := [3]float64{
			rng.rangeF(-0.08, 0.08),
			ashH + math.Max(0.18, wallH*0.62) + rng.rangeF(-0.03, 0.06),
			rng.rangeF(-0.08, 0.08),
		}
		// Keep log length proportional
		_ = logLen
		rad := math.Max(0.032, innerR*rng.rangeF(0.085, 0.115))
		b.charredWood.addCylinder(p0, p1, rad, rad*0.86, 7, true, true)
	}

	// Glowing ember bed and sculpted flames when lit
	if opts.Lit {
		emberCount := 18
		for i := 0; i < emberCount; i++ {
			ang := rng.rangeF(0, 2.0*math.Pi)
			rad := math.Sqrt(rng.float01()) * innerR * 0.68
			ex := rad * math.Cos(ang)
			ez := rad * math.Sin(ang)
			sz := innerR * rng.rangeF(0.09, 0.17)
			b.emberGlow.addRock(ex, ashH+sz*0.35, ez, sz, sz*0.55, sz*0.9, rng)
		}
		flameCount := 6
		for i := 0; i < flameCount; i++ {
			ang := float64(i)/float64(flameCount)*2.0*math.Pi + rng.rangeF(-0.25, 0.25)
			dist := innerR * rng.rangeF(0.0, 0.34)
			if i == 0 {
				dist = 0
			}
			fx := dist * math.Cos(ang)
			fz := dist * math.Sin(ang)
			baseR := innerR * rng.rangeF(0.13, 0.21)
			fh := wallH * rng.rangeF(0.75, 1.35)
			if i == 0 {
				baseR = innerR * 0.24
				fh = wallH * 1.55
			}
			b.flameCore.addFlameTongue(fx, ashH+0.08, fz, baseR, fh, rng.rangeF(-0.06, 0.06), rng.rangeF(-0.06, 0.06), rng.rangeF(0, 6.28), 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Nordic Viking Longhouse Hearth Pit ("viking")
// -----------------------------------------------------------------------------

func mfptBuildViking(b *mfptBuilder, opts mfptOptions, rng *mfptRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	wallT := math.Max(0.16, math.Min(w, d)*0.17)
	inW := math.Max(0.40, w-2.0*wallT)
	inD := math.Max(0.28, d-2.0*wallT)

	// Recessed ash/hearth bed floor
	ashH := math.Max(0.05, h*0.20)
	b.ashBed.addBox(0, ashH*0.5, 0, inW+0.04, ashH, inD+0.04)

	// Rectangular stone-curbed hearth walls (2 staggered courses of heavy hewn blocks)
	courses := 2
	courseH := h / float64(courses)
	longCount := int(math.Max(4, math.Round(w/0.38)))
	shortCount := int(math.Max(2, math.Round(inD/0.34)))

	for c := 0; c < courses; c++ {
		cy := (float64(c) + 0.5) * courseH
		// Long sides (+Z and -Z)
		segW := w / float64(longCount)
		for side := -1.0; side <= 1.0; side += 2.0 {
			cz := side * (d*0.5 - wallT*0.5)
			for i := 0; i < longCount; i++ {
				cx := -w*0.5 + (float64(i)+0.5)*segW
				jx := rng.rangeF(-0.008, 0.008)
				jz := rng.rangeF(-0.012, 0.012)
				jh := courseH * rng.rangeF(0.92, 1.04)
				sub := b.flagstone
				if c == courses-1 && (i == 0 || i == longCount-1) {
					sub = b.capstone
				}
				sub.addBox(cx+jx, cy, cz+jz, segW-0.016, jh, wallT+rng.rangeF(-0.012, 0.016))
			}
		}
		// Short sides (+X and -X)
		segD := inD / float64(shortCount)
		for side := -1.0; side <= 1.0; side += 2.0 {
			cx := side * (w*0.5 - wallT*0.5)
			for i := 0; i < shortCount; i++ {
				cz := -inD*0.5 + (float64(i)+0.5)*segD
				jx := rng.rangeF(-0.012, 0.012)
				jz := rng.rangeF(-0.008, 0.008)
				jh := courseH * rng.rangeF(0.92, 1.04)
				b.flagstone.addBox(cx+jx, cy, cz+jz, wallT+rng.rangeF(-0.012, 0.016), jh, segD-0.016)
			}
		}
	}

	// Carved dragon-head forged-iron fire-dogs (andirons) at both ends of the hearth
	andironX := inW * 0.38
	spitY := h + 0.34
	for side := -1.0; side <= 1.0; side += 2.0 {
		ax := side * andironX
		// Splayed arched iron feet
		footSpread := math.Min(inD*0.36, 0.24)
		b.iron.addCylinder([3]float64{ax, ashH + 0.09, 0}, [3]float64{ax, ashH, -footSpread}, 0.022, 0.016, 8, true, true)
		b.iron.addCylinder([3]float64{ax, ashH + 0.09, 0}, [3]float64{ax, ashH, footSpread}, 0.022, 0.016, 8, true, true)
		// Horizontal billet bar pointing toward hearth center to cradle logs
		billetLen := inW * 0.22
		b.iron.addBox(ax-side*billetLen*0.5, ashH+0.10, 0, billetLen, 0.032, 0.040)
		// Rear support leg under billet bar
		b.iron.addCylinder([3]float64{ax - side*billetLen*0.85, ashH + 0.09, 0}, [3]float64{ax - side*billetLen*0.85, ashH, 0}, 0.016, 0.014, 8, true, true)
		// Tall forged-iron vertical standard
		stdTopY := spitY + 0.14
		b.iron.addBox(ax, (ashH+0.09+stdTopY)*0.5, 0, 0.036, stdTopY-(ashH+0.09), 0.036)
		// Spit cradle U-hook bracket at spitY
		b.iron.addBox(ax, spitY-0.025, 0, 0.06, 0.02, 0.065)
		b.iron.addBox(ax, spitY+0.01, -0.028, 0.04, 0.05, 0.016)
		b.iron.addBox(ax, spitY+0.01, 0.028, 0.04, 0.05, 0.016)
		// Stylized Nordic dragon-head finial facing outward
		neckStart := [3]float64{ax, stdTopY, 0}
		neckMid := [3]float64{ax + side*0.045, stdTopY + 0.09, 0}
		snoutTip := [3]float64{ax + side*0.145, stdTopY + 0.075, 0}
		jawTip := [3]float64{ax + side*0.125, stdTopY + 0.035, 0}
		b.iron.addCylinder(neckStart, neckMid, 0.028, 0.024, 8, true, true)
		b.iron.addCylinder(neckMid, snoutTip, 0.026, 0.014, 8, true, true)
		b.iron.addCylinder([3]float64{ax + side*0.055, stdTopY + 0.065, 0}, jawTip, 0.018, 0.010, 6, true, true)
		// Swept dragon horns / crest
		b.iron.addCylinder(neckMid, [3]float64{ax - side*0.035, stdTopY + 0.165, -0.032}, 0.012, 0.005, 6, true, true)
		b.iron.addCylinder(neckMid, [3]float64{ax - side*0.035, stdTopY + 0.165, 0.032}, 0.012, 0.005, 6, true, true)
	}

	// Horizontal iron roasting spit rod spanning between the dragon-head andirons
	spitSpan := andironX + 0.24
	b.iron.addCylinder([3]float64{-spitSpan, spitY, 0}, [3]float64{spitSpan, spitY, 0}, 0.014, 0.014, 10, true, true)
	// Crank handle on +X end of spit
	b.iron.addCylinder([3]float64{spitSpan, spitY, 0}, [3]float64{spitSpan, spitY + 0.11, 0}, 0.012, 0.012, 8, true, true)
	b.iron.addCylinder([3]float64{spitSpan, spitY + 0.11, 0}, [3]float64{spitSpan + 0.12, spitY + 0.11, 0}, 0.014, 0.014, 8, true, true)
	// Twin iron roasting prongs along the spit
	for _, px := range []float64{-inW * 0.14, inW * 0.14} {
		b.iron.addCylinder([3]float64{px, spitY, -0.055}, [3]float64{px, spitY, 0.055}, 0.008, 0.008, 6, true, true)
		b.iron.addCylinder([3]float64{px, spitY, -0.055}, [3]float64{px * 0.5, spitY, -0.045}, 0.006, 0.004, 6, true, true)
		b.iron.addCylinder([3]float64{px, spitY, 0.055}, [3]float64{px * 0.5, spitY, 0.045}, 0.006, 0.004, 6, true, true)
	}

	// Stacked oak firewood logs across the hearth
	logSpan := inW * 0.64
	for i := 0; i < 6; i++ {
		zOff := (float64(i%3)-1.0)*math.Min(inD*0.24, 0.14) + rng.rangeF(-0.02, 0.02)
		yOff := ashH + 0.07 + float64(i/3)*0.085
		xShift := rng.rangeF(-0.08, 0.08)
		rLog := rng.rangeF(0.042, 0.058)
		p0 := [3]float64{-logSpan*0.5 + xShift, yOff, zOff + rng.rangeF(-0.04, 0.04)}
		p1 := [3]float64{logSpan*0.5 + xShift, yOff + rng.rangeF(-0.02, 0.03), zOff + rng.rangeF(-0.04, 0.04)}
		b.charredWood.addCylinder(p0, p1, rLog, rLog*0.90, 8, true, true)
	}
	// Two cross-angled kindling logs
	for i := 0; i < 2; i++ {
		cx := (float64(i) - 0.5) * inW * 0.34
		b.charredWood.addCylinder(
			[3]float64{cx - 0.16, ashH + 0.05, -inD * 0.28},
			[3]float64{cx + 0.14, ashH + 0.22, inD * 0.22},
			0.036, 0.030, 7, true, true,
		)
	}

	// Glowing coals and multi-cluster flames along the elongated hearth when lit
	if opts.Lit {
		emberCount := 24
		for i := 0; i < emberCount; i++ {
			ex := rng.rangeF(-inW*0.36, inW*0.36)
			ez := rng.rangeF(-inD*0.30, inD*0.30)
			sz := rng.rangeF(0.05, 0.10)
			b.emberGlow.addRock(ex, ashH+sz*0.35, ez, sz*1.1, sz*0.5, sz*0.9, rng)
		}
		flameCount := 8
		for i := 0; i < flameCount; i++ {
			t := (float64(i) + 0.5) / float64(flameCount)
			fx := (t-0.5)*inW*0.64 + rng.rangeF(-0.05, 0.05)
			fz := rng.rangeF(-inD*0.18, inD*0.18)
			baseR := rng.rangeF(0.065, 0.11)
			fh := h * rng.rangeF(0.80, 1.45)
			b.flameCore.addFlameTongue(fx, ashH+0.10, fz, baseR, fh, rng.rangeF(-0.05, 0.05), rng.rangeF(-0.05, 0.05), rng.rangeF(0, 6.28), 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Modern Architectural Corten-Steel Fire Bowl ("modern")
// -----------------------------------------------------------------------------

func mfptBuildModern(b *mfptBuilder, opts mfptOptions, rng *mfptRNG) {
	outerR := 0.5 * math.Min(opts.Width, opts.Depth)
	bowlR := outerR * 0.56
	rimH := opts.Height

	// Low-profile architectural concrete hearth plinth pad + recessed shadow pedestal
	padH := math.Max(0.06, rimH*0.15)
	b.concrete.addCylinder([3]float64{0, 0, 0}, [3]float64{0, padH, 0}, bowlR*1.12, bowlR*1.10, 32, true, true)
	pedH := padH + math.Max(0.07, rimH*0.18)
	b.iron.addCylinder([3]float64{0, padH, 0}, [3]float64{0, pedH, 0}, bowlR*0.46, bowlR*0.44, 24, false, true)

	// Weathered Corten-steel low-profile circular fire bowl (revolved thick-walled profile)
	bowlBaseY := pedH - 0.01
	dishFloorY := bowlBaseY + (rimH-bowlBaseY)*0.34
	lipT := math.Max(0.032, bowlR*0.065)
	profile := [][2]float64{
		{0.02, bowlBaseY},
		{bowlR * 0.44, bowlBaseY},
		{bowlR * 0.78, bowlBaseY + (rimH-bowlBaseY)*0.22},
		{bowlR * 0.96, bowlBaseY + (rimH-bowlBaseY)*0.62},
		{bowlR, rimH - 0.015},
		{bowlR - lipT*0.3, rimH},
		{bowlR - lipT, rimH},
		{bowlR - lipT*1.1, rimH - 0.02},
		{bowlR * 0.72, dishFloorY + 0.02},
		{bowlR * 0.36, dishFloorY},
		{0.02, dishFloorY},
	}
	b.corten.addRevolvedProfile(profile, 32)

	// Dark steel burner pan & circular gas flame ring inside the bowl
	panR := bowlR * 0.68
	b.iron.addCylinder([3]float64{0, dishFloorY, 0}, [3]float64{0, dishFloorY + 0.015, 0}, panR, panR, 24, false, true)
	burnerR := bowlR * 0.38
	burnerY := dishFloorY + 0.035
	b.iron.addRing(burnerR-0.014, burnerR+0.014, burnerY-0.012, burnerY+0.012, 24)
	// Cross gas supply bar
	b.iron.addCylinder([3]float64{-burnerR, burnerY, 0}, [3]float64{burnerR, burnerY, 0}, 0.010, 0.010, 8, false, false)

	// Bed of black volcanic lava rocks filling the bowl
	rockCount := 42
	for i := 0; i < rockCount; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		rad := math.Sqrt(rng.float01()) * (bowlR - lipT*1.6)
		rx := rad * math.Cos(ang)
		rz := rad * math.Sin(ang)
		// Follow bowl dish curvature slightly
		yBase := dishFloorY + 0.025 + 0.06*(rad/bowlR)*(rad/bowlR)
		sz := bowlR * rng.rangeF(0.065, 0.115)
		b.lavaRock.addRock(rx, yBase+sz*0.35, rz, sz, sz*0.65, sz*0.88, rng)
	}

	// Three surrounding curved architectural concrete bench blocks with recessed steel feet
	benchInR := bowlR * 1.38
	benchOutR := math.Max(benchInR+0.28, outerR*1.02)
	benchFootH := 0.055
	benchTopH := math.Max(0.38, rimH*0.88)
	arcSpan := 2.0 * math.Pi / 3.0
	gap := 0.24
	for i := 0; i < 3; i++ {
		a0 := float64(i)*arcSpan + gap*0.5
		a1 := float64(i+1)*arcSpan - gap*0.5
		// Recessed dark steel plinth base under bench
		b.iron.addWedgeArc(benchInR+0.04, benchOutR-0.04, 0, benchFootH, a0+0.04, a1-0.04, 6)
		// Curved cast concrete seat block
		b.concrete.addWedgeArc(benchInR, benchOutR, benchFootH, benchTopH, a0, a1, 8)
	}

	// Glowing gas flame ring & heated ember rocks when lit
	if opts.Lit {
		emberCount := 16
		for i := 0; i < emberCount; i++ {
			ang := float64(i)/float64(emberCount)*2.0*math.Pi + rng.rangeF(-0.12, 0.12)
			rad := burnerR + rng.rangeF(-0.05, 0.05)
			sz := bowlR * rng.rangeF(0.05, 0.085)
			b.emberGlow.addRock(rad*math.Cos(ang), burnerY+0.015, rad*math.Sin(ang), sz, sz*0.55, sz*0.85, rng)
		}
		flameCount := 12
		for i := 0; i < flameCount; i++ {
			ang := float64(i)/float64(flameCount)*2.0*math.Pi + rng.rangeF(-0.06, 0.06)
			fx := burnerR * math.Cos(ang)
			fz := burnerR * math.Sin(ang)
			baseR := bowlR * rng.rangeF(0.075, 0.105)
			fh := rimH * rng.rangeF(0.55, 0.90)
			b.flameCore.addFlameTongue(fx, burnerY+0.02, fz, baseR, fh, rng.rangeF(-0.025, 0.025), rng.rangeF(-0.025, 0.025), rng.rangeF(0, 6.28), 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mfptBuild(opts mfptOptions) (*scenemodel.Built, mfptReport, error) {
	if !mfptValidStyle(opts.Style) {
		return nil, mfptReport{}, fmt.Errorf("gen mesh firepit: invalid style %q", opts.Style)
	}
	rng := mfptNewRNG(opts.Seed)
	b := mfptNewBuilder()

	switch opts.Style {
	case "stone":
		mfptBuildStone(b, opts, rng)
	case "viking":
		mfptBuildViking(b, opts, rng)
	case "modern":
		mfptBuildModern(b, opts, rng)
	}

	entries := b.entries()

	// Ground cleanly at y = 0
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
	yOff := float32(minY)
	for _, e := range entries {
		for i := range e.sub.positions {
			e.sub.positions[i].Y -= yOff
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
			Name: e.spec.name,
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("firepit")
	if err := root.AddChild(node); err != nil {
		return nil, mfptReport{}, fmt.Errorf("gen mesh firepit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"firepit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "firepit",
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

	rep := mfptReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfptCleanVec3(bMin),
		BoundsMax: mfptCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfptCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mfptWriteGLB(outPath string, opts mfptOptions) (mfptReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfptReport{}, errors.New("gen mesh firepit: output path is required")
	}

	built, rep, err := mfptBuild(opts)
	if err != nil {
		return mfptReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfptReport{}, fmt.Errorf("gen mesh firepit: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfptReport{}, fmt.Errorf("gen mesh firepit: mkdir: %w", err)
	}
	if err := mfptWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfptReport{}, fmt.Errorf("gen mesh firepit: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfirepit-*.tmp")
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
