package meshch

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

var MeshchaiseloungeCommand = &clikit.Command{
	Name:    "meshchaiselounge",
	Summary: "Generate procedural chaise lounge furniture GLBs (victorian, modern, resort) with sculpted cushions, style frames, and optional bolster pillow",
	Define:  mchslDefine,
}

type mchslResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pillow    bool       `json:"pillow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchslOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	pillow bool
	seed   int64
}

func mchslDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pillow  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", "victorian", "chaise lounge `style`: victorian, modern, or resort")
	fs.Float64Var(&width, "width", 0, "overall seat `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall head-to-foot `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall backrest `height` above floor in meters (0 uses style default)")
	fs.BoolVar(&pillow, "pillow", true, "include cylindrical bolster pillow or headrest cushion at head end")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for upholstery and finish variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chaiselounge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chaiselounge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "victorian", "modern", "resort":
		default:
			return clikit.Usagef("-style must be victorian, modern, or resort, got %q", style)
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

		opts := mchslOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			pillow: pillow,
			seed:   seed,
		}

		rep, err := mchslWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshchaiselounge"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, pillow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Pillow, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Style Configuration
// ============================================================================

type mchslRNG struct {
	state uint64
}

func mchslNewRNG(seed int64) *mchslRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchslRNG{state: s}
}

func (r *mchslRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mchslRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mchslRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mchslPalette struct {
	frameWoodName   string
	frameWoodColor  [3]float64
	frameWoodRough  float64
	darkMetalName   string
	darkMetalColor  [3]float64
	darkMetalRough  float64
	chromeColor     [3]float64
	brassColor      [3]float64
	upholsteryName  string
	upholsteryColor [3]float64
	upholsteryRough float64
	accentName      string
	accentColor     [3]float64
	accentRough     float64
	pillowName      string
	pillowColor     [3]float64
	pillowRough     float64
	rubberColor     [3]float64
}

func mchslResolveDimensions(opts mchslOptions) (width, depth, height float64) {
	switch opts.style {
	case "modern":
		width, depth, height = 0.62, 1.64, 0.78
	case "resort":
		width, depth, height = 0.76, 1.98, 0.86
	default: // victorian
		width, depth, height = 0.78, 1.78, 0.94
	}
	if opts.width > 0 {
		width = opts.width
	}
	if opts.depth > 0 {
		depth = opts.depth
	}
	if opts.height > 0 {
		height = opts.height
	}
	return width, depth, height
}

func mchslBuildPalette(style string, rng *mchslRNG) mchslPalette {
	tint := rng.rangeFloat(-0.025, 0.025)
	p := mchslPalette{
		frameWoodName:  "frame_wood",
		frameWoodColor: [3]float64{0.24, 0.09, 0.05},
		frameWoodRough: 0.34,
		darkMetalName:  "matte_steel",
		darkMetalColor: [3]float64{0.10, 0.10, 0.11},
		darkMetalRough: 0.52,
		chromeColor:    [3]float64{0.88, 0.90, 0.92},
		brassColor:     [3]float64{0.83, 0.66, 0.27},
		rubberColor:    [3]float64{0.13, 0.13, 0.14},
	}

	switch style {
	case "modern":
		p.upholsteryName = "black_leather"
		p.upholsteryColor = [3]float64{
			mchslClamp01(0.10 + tint*0.3),
			mchslClamp01(0.10 + tint*0.3),
			mchslClamp01(0.11 + tint*0.3),
		}
		p.upholsteryRough = 0.36
		p.accentName = "leather_stitch_trim"
		p.accentColor = [3]float64{0.17, 0.17, 0.19}
		p.accentRough = 0.50
		p.pillowName = "leather_headrest"
		p.pillowColor = [3]float64{
			mchslClamp01(0.12 + tint*0.3),
			mchslClamp01(0.12 + tint*0.3),
			mchslClamp01(0.13 + tint*0.3),
		}
		p.pillowRough = 0.34

	case "resort":
		p.frameWoodName = "oiled_teak"
		p.frameWoodColor = [3]float64{
			mchslClamp01(0.54 + tint),
			mchslClamp01(0.34 + tint*0.7),
			mchslClamp01(0.16 + tint*0.4),
		}
		p.frameWoodRough = 0.48
		p.darkMetalName = "bronze_hardware"
		p.darkMetalColor = [3]float64{0.25, 0.22, 0.19}
		p.darkMetalRough = 0.40
		p.upholsteryName = "cream_canvas"
		p.upholsteryColor = [3]float64{
			mchslClamp01(0.92 + tint*0.4),
			mchslClamp01(0.89 + tint*0.4),
			mchslClamp01(0.81 + tint*0.4),
		}
		p.upholsteryRough = 0.84
		p.accentName = "coastal_stripe"
		// Pick coastal accent stripe hue deterministically from seed.
		pick := rng.float64()
		switch {
		case pick < 0.34:
			p.accentColor = [3]float64{0.12, 0.31, 0.46} // maritime navy
		case pick < 0.67:
			p.accentColor = [3]float64{0.16, 0.44, 0.42} // lagoon teal
		default:
			p.accentColor = [3]float64{0.68, 0.31, 0.18} // terracotta sun
		}
		p.accentRough = 0.80
		p.pillowName = "bolster_canvas"
		p.pillowColor = [3]float64{0.94, 0.91, 0.84}
		p.pillowRough = 0.82

	default: // victorian
		p.frameWoodName = "carved_mahogany"
		p.frameWoodColor = [3]float64{
			mchslClamp01(0.24 + tint),
			mchslClamp01(0.09 + tint*0.4),
			0.05,
		}
		p.frameWoodRough = 0.32
		p.upholsteryName = "crimson_velvet"
		p.upholsteryColor = [3]float64{
			mchslClamp01(0.45 + tint),
			0.06,
			mchslClamp01(0.10 + tint*0.4),
		}
		p.upholsteryRough = 0.88
		p.accentName = "burgundy_tuft_trim"
		p.accentColor = [3]float64{
			mchslClamp01(0.30 + tint*0.6),
			0.04,
			0.07,
		}
		p.accentRough = 0.82
		p.pillowName = "bolster_velvet"
		p.pillowColor = [3]float64{
			mchslClamp01(0.50 + tint),
			0.08,
			0.12,
		}
		p.pillowRough = 0.86
	}
	return p
}

func mchslClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mchslSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mchslBuckets struct {
	frameWood        *mchslSubmesh
	darkMetal        *mchslSubmesh
	chromeMetal      *mchslSubmesh
	brassMetal       *mchslSubmesh
	upholstery       *mchslSubmesh
	upholsteryAccent *mchslSubmesh
	pillowFabric     *mchslSubmesh
	rubberTread      *mchslSubmesh
}

func mchslNewBuckets() *mchslBuckets {
	return &mchslBuckets{
		frameWood:        &mchslSubmesh{},
		darkMetal:        &mchslSubmesh{},
		chromeMetal:      &mchslSubmesh{},
		brassMetal:       &mchslSubmesh{},
		upholstery:       &mchslSubmesh{},
		upholsteryAccent: &mchslSubmesh{},
		pillowFabric:     &mchslSubmesh{},
		rubberTread:      &mchslSubmesh{},
	}
}

func (b *mchslBuckets) all() []*mchslSubmesh {
	return []*mchslSubmesh{
		b.frameWood, b.darkMetal, b.chromeMetal, b.brassMetal,
		b.upholstery, b.upholsteryAccent, b.pillowFabric, b.rubberTread,
	}
}

func mchslV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mchslV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mchslNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mchslCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mchslAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mchslSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mchslScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mchslUnit3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-9 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func (s *mchslSubmesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mchslSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	s.addQuadFlatUV(p0, p1, p2, p3, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func (s *mchslSubmesh) addQuadFlatUV(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mchslCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mchslNorm3(nx, ny, nz)
	i0 := s.addVert(mchslV3(p0[0], p0[1], p0[2]), n, mchslV2(uv0[0], uv0[1]))
	i1 := s.addVert(mchslV3(p1[0], p1[1], p1[2]), n, mchslV2(uv1[0], uv1[1]))
	i2 := s.addVert(mchslV3(p2[0], p2[1], p2[2]), n, mchslV2(uv2[0], uv2[1]))
	i3 := s.addVert(mchslV3(p3[0], p3[1], p3[2]), n, mchslV2(uv3[0], uv3[1]))
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (s *mchslSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	s.addQuadFlat([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	s.addQuadFlat([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	// +Z front
	s.addQuadFlat([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	s.addQuadFlat([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	s.addQuadFlat([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	s.addQuadFlat([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
}

// addOrientedBox appends a box rotated around the X axis by angleX (radians) centered at (cx, cy, cz).
func (s *mchslSubmesh) addOrientedBoxX(cx, cy, cz, sx, sy, sz, angleX float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(angleX), math.Sin(angleX)
	xf := func(lx, ly, lz float64) [3]float64 {
		ry := ly*ca - lz*sa
		rz := ly*sa + lz*ca
		return [3]float64{cx + lx, cy + ry, cz + rz}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuadFlat(p011, p111, p110, p010) // +Y
	s.addQuadFlat(p000, p100, p101, p001) // -Y
	s.addQuadFlat(p001, p101, p111, p011) // +Z
	s.addQuadFlat(p100, p000, p010, p110) // -Z
	s.addQuadFlat(p101, p100, p110, p111) // +X
	s.addQuadFlat(p000, p001, p011, p010) // -X
}

// addSphere appends a UV sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func (s *mchslSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(s.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			n := mchslNorm3(nx/math.Max(rx, 1e-5), ny/math.Max(ry, 1e-5), nz/math.Max(rz, 1e-5))
			s.addVert(mchslV3(px, py, pz), n, mchslV2(u, v))
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			s.indices = append(s.indices, a, b, d, a, d, c)
		}
	}
}

// addCylinderSegment appends a capped cylinder from p0 to p1 with radii r0 and r1.
func (s *mchslSubmesh) addCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mchslSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 {
		return
	}
	dir := mchslScale3(axis, 1.0/length)

	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mchslCross(dir[0], dir[1], dir[2], ref[0], ref[1], ref[2])
	uAxis := mchslUnit3([3]float64{ux, uy, uz})
	vx, vy, vz := mchslCross(dir[0], dir[1], dir[2], uAxis[0], uAxis[1], uAxis[2])
	vAxis := mchslUnit3([3]float64{vx, vy, vz})

	slope := (r0 - r1) / length
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mchslAdd3(mchslScale3(uAxis, ca), mchslScale3(vAxis, sa))
		n := mchslNorm3(radDir[0]+dir[0]*slope, radDir[1]+dir[1]*slope, radDir[2]+dir[2]*slope)

		q0 := mchslAdd3(p0, mchslScale3(radDir, r0))
		q1 := mchslAdd3(p1, mchslScale3(radDir, r1))
		s.addVert(mchslV3(q0[0], q0[1], q0[2]), n, mchslV2(u, 0))
		s.addVert(mchslV3(q1[0], q1[1], q1[2]), n, mchslV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if capEnds {
		if r0 > 1e-6 {
			n0 := mchslNorm3(-dir[0], -dir[1], -dir[2])
			c0 := s.addVert(mchslV3(p0[0], p0[1], p0[2]), n0, mchslV2(0.5, 0.5))
			ring0 := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mchslAdd3(mchslScale3(uAxis, ca), mchslScale3(vAxis, sa))
				q := mchslAdd3(p0, mchslScale3(radDir, r0))
				s.addVert(mchslV3(q[0], q[1], q[2]), n0, mchslV2(0.5+0.5*ca, 0.5+0.5*sa))
			}
			for i := 0; i < segs; i++ {
				s.indices = append(s.indices, c0, ring0+uint32(i+1), ring0+uint32(i))
			}
		}
		if r1 > 1e-6 {
			n1 := mchslNorm3(dir[0], dir[1], dir[2])
			c1 := s.addVert(mchslV3(p1[0], p1[1], p1[2]), n1, mchslV2(0.5, 0.5))
			ring1 := uint32(len(s.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mchslAdd3(mchslScale3(uAxis, ca), mchslScale3(vAxis, sa))
				q := mchslAdd3(p1, mchslScale3(radDir, r1))
				s.addVert(mchslV3(q[0], q[1], q[2]), n1, mchslV2(0.5+0.5*ca, 0.5+0.5*sa))
			}
			for i := 0; i < segs; i++ {
				s.indices = append(s.indices, c1, ring1+uint32(i), ring1+uint32(i+1))
			}
		}
	}
}

type mchslCurvePt struct {
	pos [3]float64
	rx  float64
	ry  float64
}

// addTubePath sweeps a smooth elliptical tube along a sequence of 3D points with parallel-transport frames.
func (s *mchslSubmesh) addTubePath(pts []mchslCurvePt, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	if segs < 6 {
		segs = 6
	}

	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var t [3]float64
		switch {
		case i == 0:
			t = mchslSub3(pts[1].pos, pts[0].pos)
		case i == nPts-1:
			t = mchslSub3(pts[nPts-1].pos, pts[nPts-2].pos)
		default:
			t = mchslSub3(pts[i+1].pos, pts[i-1].pos)
		}
		tangents[i] = mchslUnit3(t)
	}

	// Build stable parallel-transport frames along the path.
	uAxes := make([][3]float64, nPts)
	vAxes := make([][3]float64, nPts)
	ref := [3]float64{1, 0, 0}
	if math.Abs(tangents[0][0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	ux, uy, uz := mchslCross(tangents[0][0], tangents[0][1], tangents[0][2], ref[0], ref[1], ref[2])
	uAxes[0] = mchslUnit3([3]float64{ux, uy, uz})
	vx, vy, vz := mchslCross(tangents[0][0], tangents[0][1], tangents[0][2], uAxes[0][0], uAxes[0][1], uAxes[0][2])
	vAxes[0] = mchslUnit3([3]float64{vx, vy, vz})

	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevU := uAxes[i-1]
		dot := prevU[0]*t[0] + prevU[1]*t[1] + prevU[2]*t[2]
		proj := mchslSub3(prevU, mchslScale3(t, dot))
		if math.Sqrt(proj[0]*proj[0]+proj[1]*proj[1]+proj[2]*proj[2]) < 1e-6 {
			r := [3]float64{0, 1, 0}
			if math.Abs(t[1]) > 0.9 {
				r = [3]float64{1, 0, 0}
			}
			cx, cy, cz := mchslCross(t[0], t[1], t[2], r[0], r[1], r[2])
			proj = [3]float64{cx, cy, cz}
		}
		uAxes[i] = mchslUnit3(proj)
		cx, cy, cz := mchslCross(t[0], t[1], t[2], uAxes[i][0], uAxes[i][1], uAxes[i][2])
		vAxes[i] = mchslUnit3([3]float64{cx, cy, cz})
	}

	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		vCoord := float64(j) / float64(nPts-1)
		p := pts[j]
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mchslAdd3(mchslScale3(uAxes[j], ca*p.rx), mchslScale3(vAxes[j], sa*p.ry))
			pos := mchslAdd3(p.pos, off)
			nVec := mchslAdd3(mchslScale3(uAxes[j], ca/math.Max(p.rx, 1e-5)), mchslScale3(vAxes[j], sa/math.Max(p.ry, 1e-5)))
			n := mchslNorm3(nVec[0], nVec[1], nVec[2])
			s.addVert(mchslV3(pos[0], pos[1], pos[2]), n, mchslV2(uCoord, vCoord))
		}
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			s.indices = append(s.indices, a, b, d, a, d, c)
		}
	}

	if capEnds {
		// Start cap
		t0 := tangents[0]
		n0 := mchslNorm3(-t0[0], -t0[1], -t0[2])
		c0 := s.addVert(mchslV3(pts[0].pos[0], pts[0].pos[1], pts[0].pos[2]), n0, mchslV2(0.5, 0.5))
		r0 := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mchslAdd3(mchslScale3(uAxes[0], ca*pts[0].rx), mchslScale3(vAxes[0], sa*pts[0].ry))
			pos := mchslAdd3(pts[0].pos, off)
			s.addVert(mchslV3(pos[0], pos[1], pos[2]), n0, mchslV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c0, r0+uint32(i+1), r0+uint32(i))
		}

		// End cap
		last := nPts - 1
		t1 := tangents[last]
		n1 := mchslNorm3(t1[0], t1[1], t1[2])
		c1 := s.addVert(mchslV3(pts[last].pos[0], pts[last].pos[1], pts[last].pos[2]), n1, mchslV2(0.5, 0.5))
		r1 := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mchslAdd3(mchslScale3(uAxes[last], ca*pts[last].rx), mchslScale3(vAxes[last], sa*pts[last].ry))
			pos := mchslAdd3(pts[last].pos, off)
			s.addVert(mchslV3(pos[0], pos[1], pos[2]), n1, mchslV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c1, r1+uint32(i), r1+uint32(i+1))
		}
	}
}

// addCushionGrid builds a smooth rounded pillowed cushion pad on a grid with optional tufted dimples.
func (s *mchslSubmesh) addCushionGrid(
	cx, cy, cz, sx, sy, sz float64,
	nxSegs, nzSegs int,
	crown float64,
	tiltX float64,
	tuftDimples [][2]float64,
) {
	if nxSegs < 4 {
		nxSegs = 4
	}
	if nzSegs < 4 {
		nzSegs = 4
	}
	ca, sa := math.Cos(tiltX), math.Sin(tiltX)
	xf := func(lx, ly, lz float64) [3]float64 {
		ry := ly*ca - lz*sa
		rz := ly*sa + lz*ca
		return [3]float64{cx + lx, cy + ry, cz + rz}
	}

	evalTop := func(u, v float64) [3]float64 {
		// u, v in [-1, 1]
		lx := u * sx * 0.5
		lz := v * sz * 0.5
		edgeX := math.Sqrt(math.Max(0, 1.0-math.Pow(math.Abs(u), 6)))
		edgeZ := math.Sqrt(math.Max(0, 1.0-math.Pow(math.Abs(v), 6)))
		edge := edgeX * edgeZ
		ly := sy*0.5*edge + crown*(1-u*u)*(1-v*v)
		for _, d := range tuftDimples {
			du := (lx - d[0]) / (sx * 0.14)
			dv := (lz - d[1]) / (sz * 0.10)
			dist2 := du*du + dv*dv
			if dist2 < 2.2 {
				ly -= 0.022 * math.Exp(-dist2*2.0)
			}
		}
		return xf(lx, ly, lz)
	}

	evalBot := func(u, v float64) [3]float64 {
		lx := u * sx * 0.5
		lz := v * sz * 0.5
		edgeX := math.Sqrt(math.Max(0, 1.0-math.Pow(math.Abs(u), 6)))
		edgeZ := math.Sqrt(math.Max(0, 1.0-math.Pow(math.Abs(v), 6)))
		ly := -sy * 0.5 * edgeX * edgeZ
		return xf(lx, ly, lz)
	}

	// Build top surface grid
	topGrid := make([][][3]float64, nzSegs+1)
	botGrid := make([][][3]float64, nzSegs+1)
	for j := 0; j <= nzSegs; j++ {
		v := -1.0 + 2.0*float64(j)/float64(nzSegs)
		topGrid[j] = make([][3]float64, nxSegs+1)
		botGrid[j] = make([][3]float64, nxSegs+1)
		for i := 0; i <= nxSegs; i++ {
			u := -1.0 + 2.0*float64(i)/float64(nxSegs)
			topGrid[j][i] = evalTop(u, v)
			botGrid[j][i] = evalBot(u, v)
		}
	}

	// Emit smooth-normal top grid
	addGrid := func(grid [][][3]float64, flip bool) {
		base := uint32(len(s.positions))
		stride := uint32(nxSegs + 1)
		for j := 0; j <= nzSegs; j++ {
			for i := 0; i <= nxSegs; i++ {
				im := i - 1
				if im < 0 {
					im = 0
				}
				ip := i + 1
				if ip > nxSegs {
					ip = nxSegs
				}
				jm := j - 1
				if jm < 0 {
					jm = 0
				}
				jp := j + 1
				if jp > nzSegs {
					jp = nzSegs
				}
				du := mchslSub3(grid[j][ip], grid[j][im])
				dv := mchslSub3(grid[jp][i], grid[jm][i])
				nx, ny, nz := mchslCross(dv[0], dv[1], dv[2], du[0], du[1], du[2])
				if flip {
					nx, ny, nz = -nx, -ny, -nz
				}
				p := grid[j][i]
				s.addVert(
					mchslV3(p[0], p[1], p[2]),
					mchslNorm3(nx, ny, nz),
					mchslV2(float64(i)/float64(nxSegs), float64(j)/float64(nzSegs)),
				)
			}
		}
		for j := 0; j < nzSegs; j++ {
			for i := 0; i < nxSegs; i++ {
				a := base + uint32(j)*stride + uint32(i)
				b := a + 1
				c := a + stride
				d := c + 1
				if flip {
					s.indices = append(s.indices, a, b, d, a, d, c)
				} else {
					s.indices = append(s.indices, a, d, b, a, c, d)
				}
			}
		}
	}
	addGrid(topGrid, false)
	addGrid(botGrid, true)

	// Stitch perimeter walls between top and bottom grids
	for i := 0; i < nxSegs; i++ {
		// -Z edge
		s.addQuadFlat(botGrid[0][i+1], botGrid[0][i], topGrid[0][i], topGrid[0][i+1])
		// +Z edge
		s.addQuadFlat(botGrid[nzSegs][i], botGrid[nzSegs][i+1], topGrid[nzSegs][i+1], topGrid[nzSegs][i])
	}
	for j := 0; j < nzSegs; j++ {
		// -X edge
		s.addQuadFlat(botGrid[j][0], botGrid[j+1][0], topGrid[j+1][0], topGrid[j][0])
		// +X edge
		s.addQuadFlat(botGrid[j+1][nxSegs], botGrid[j][nxSegs], topGrid[j][nxSegs], topGrid[j+1][nxSegs])
	}
}

// mchslAddBolsterPillow builds a cylindrical bolster pillow along the X axis with gathered ends.
func mchslAddBolsterPillow(
	mainSub, accentSub, metalSub *mchslSubmesh,
	cx, cy, cz, length, radius float64,
	striped bool,
) {
	halfLen := length * 0.5
	const segs = 20
	const rings = 10

	if striped && accentSub != nil {
		// Alternating 5 bands along the bolster length (cream, stripe, cream, stripe, cream).
		bands := 5
		for bi := 0; bi < bands; bi++ {
			t0 := float64(bi) / float64(bands)
			t1 := float64(bi+1) / float64(bands)
			x0 := cx - halfLen + t0*length
			x1 := cx - halfLen + t1*length
			r0 := radius * (0.86 + 0.14*math.Sin(t0*math.Pi))
			r1 := radius * (0.86 + 0.14*math.Sin(t1*math.Pi))
			target := mainSub
			if bi%2 == 1 {
				target = accentSub
			}
			capStart := bi == 0
			capEnd := bi == bands-1
			target.addCylinderSegment([3]float64{x0, cy, cz}, [3]float64{x1, cy, cz}, r0, r1, segs, capStart || capEnd)
		}
		return
	}

	// Smooth slightly barrel-shaped bolster body
	pts := make([]mchslCurvePt, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		x := cx - halfLen + t*length
		bulge := 0.88 + 0.12*math.Sin(t*math.Pi)
		pts[i] = mchslCurvePt{
			pos: [3]float64{x, cy, cz},
			rx:  radius * bulge,
			ry:  radius * bulge * 0.94,
		}
	}
	mainSub.addTubePath(pts, segs, true)

	// Decorative end piping rings and center buttons
	if accentSub != nil {
		for _, side := range []float64{-1, 1} {
			ex := cx + side*(halfLen-0.012)
			ringPts := make([]mchslCurvePt, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ringPts[i] = mchslCurvePt{
					pos: [3]float64{ex, cy + math.Cos(ang)*radius*0.88, cz + math.Sin(ang)*radius*0.84},
					rx:  0.008,
					ry:  0.008,
				}
			}
			accentSub.addTubePath(ringPts, 8, false)
		}
	}
	if metalSub != nil {
		for _, side := range []float64{-1, 1} {
			metalSub.addSphere(cx+side*(halfLen+0.004), cy, cz, 0.012, 0.016, 0.016, 10, 6)
		}
	}
}

// ============================================================================
// Style 1: Victorian Tufted Velvet Fainting Chaise Lounge
// ============================================================================

func mchslAddVictorianLeg(b *mchslBuckets, x, z, seatY, outX, outZ float64) {
	// Cabriole S-curve leg descending from seat apron to brass caster wheel at y=0.
	wheelR := 0.022
	casterTop := wheelR*2 + 0.018
	legH := seatY - casterTop
	if legH < 0.12 {
		legH = 0.12
	}

	const steps = 12
	pts := make([]mchslCurvePt, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps) // 0=top at apron, 1=ankle
		y := seatY - t*legH
		// S-curve: bows outward at the carved knee (t~0.25), tucks inward at ankle (t~0.85), flares slightly at foot
		sway := 0.036*math.Sin(t*math.Pi*1.35) - 0.014*t
		rad := 0.034*(1-t) + 0.017*t + 0.008*math.Exp(-math.Pow((t-0.22)/0.14, 2))
		pts[i] = mchslCurvePt{
			pos: [3]float64{x + outX*sway, y, z + outZ*sway},
			rx:  rad,
			ry:  rad,
		}
	}
	b.frameWood.addTubePath(pts, 12, true)

	// Carved scroll foot pad
	footPos := pts[steps].pos
	b.frameWood.addSphere(footPos[0], footPos[1]-0.005, footPos[2], 0.024, 0.016, 0.024, 10, 6)

	// Brass caster collar & fork
	b.brassMetal.addCylinderSegment(
		[3]float64{footPos[0], footPos[1] - 0.012, footPos[2]},
		[3]float64{footPos[0], wheelR + 0.006, footPos[2]},
		0.015, 0.011, 10, true,
	)
	// Caster wheel
	b.rubberTread.addCylinderSegment(
		[3]float64{footPos[0] - 0.008, wheelR, footPos[2]},
		[3]float64{footPos[0] + 0.008, wheelR, footPos[2]},
		wheelR, wheelR, 14, true,
	)
	b.brassMetal.addCylinderSegment(
		[3]float64{footPos[0] - 0.011, wheelR, footPos[2]},
		[3]float64{footPos[0] + 0.011, wheelR, footPos[2]},
		0.006, 0.006, 8, true,
	)
}

func mchslBuildVictorian(b *mchslBuckets, width, depth, height float64, pillow bool, rng *mchslRNG) {
	halfW := width * 0.5
	halfD := depth * 0.5
	seatBaseY := math.Max(0.24, height*0.33)
	apronH := math.Max(0.06, height*0.075)
	cushionH := math.Max(0.11, height*0.14)
	seatTopY := seatBaseY + apronH + cushionH

	// 1. Four carved cabriole legs with brass casters
	legX := halfW - 0.055
	legZ := halfD - 0.085
	mchslAddVictorianLeg(b, -legX, -legZ, seatBaseY+apronH*0.5, -1, -1)
	mchslAddVictorianLeg(b, legX, -legZ, seatBaseY+apronH*0.5, 1, -1)
	mchslAddVictorianLeg(b, -legX, legZ, seatBaseY+apronH*0.5, -1, 1)
	mchslAddVictorianLeg(b, legX, legZ, seatBaseY+apronH*0.5, 1, 1)

	// 2. Scalloped mahogany apron frame rails
	railT := 0.036
	const apronSegs = 20
	for _, sideX := range []float64{-1, 1} {
		rx := sideX * (halfW - railT*0.5)
		for i := 0; i < apronSegs; i++ {
			t0 := float64(i) / float64(apronSegs)
			t1 := float64(i+1) / float64(apronSegs)
			z0 := -halfD + 0.03 + t0*(depth-0.06)
			z1 := -halfD + 0.03 + t1*(depth-0.06)
			scallop := 0.018 * math.Sin(t0*math.Pi*3)
			h := apronH + scallop
			b.frameWood.addBox(rx, seatBaseY+apronH-h*0.5, (z0+z1)*0.5, railT, h, (z1-z0)+0.002)
		}
	}
	// Head & foot cross rails
	b.frameWood.addBox(0, seatBaseY+apronH*0.5, -halfD+0.045, width-0.04, apronH, railT)
	b.frameWood.addBox(0, seatBaseY+apronH*0.5, halfD-0.045, width-0.04, apronH, railT)
	// Central carved mahogany medallion on front (+X) apron
	b.frameWood.addSphere(halfW-0.006, seatBaseY+apronH*0.35, 0, 0.018, apronH*0.52, 0.09, 12, 8)
	// Internal support slats under seat
	for i := 0; i < 4; i++ {
		z := -halfD*0.65 + float64(i)*(halfD*0.43)
		b.frameWood.addBox(0, seatBaseY+apronH*0.6, z, width-0.08, 0.025, 0.05)
	}

	// 3. Contoured diamond-tufted burgundy velvet seat cushion
	tuftCols := 3
	tuftRows := 6
	dimples := make([][2]float64, 0, tuftCols*tuftRows)
	for r := 0; r < tuftRows; r++ {
		lz := -depth*0.34 + float64(r)*(depth*0.68/float64(tuftRows-1))
		for c := 0; c < tuftCols; c++ {
			offset := 0.0
			if r%2 == 1 {
				offset = width * 0.08
			}
			lx := -width*0.24 + float64(c)*(width*0.24) + offset
			if math.Abs(lx) < width*0.38 {
				dimples = append(dimples, [2]float64{lx, lz})
			}
		}
	}
	seatCushionCY := seatBaseY + apronH + cushionH*0.5
	b.upholstery.addCushionGrid(
		0, seatCushionCY, 0.02,
		width-0.04, cushionH, depth-0.08,
		18, 28,
		0.028, 0, dimples,
	)

	// Tuft buttons in each seat dimple
	for _, d := range dimples {
		b.upholsteryAccent.addSphere(d[0], seatTopY-0.002, 0.02+d[1], 0.012, 0.007, 0.012, 8, 6)
	}

	// Piped velvet welt around seat perimeter
	weltY := seatBaseY + apronH + 0.012
	b.upholsteryAccent.addCylinderSegment([3]float64{halfW - 0.02, weltY, -halfD + 0.05}, [3]float64{halfW - 0.02, weltY, halfD - 0.05}, 0.009, 0.009, 8, true)
	b.upholsteryAccent.addCylinderSegment([3]float64{-halfW + 0.02, weltY, -halfD + 0.05}, [3]float64{-halfW + 0.02, weltY, halfD - 0.05}, 0.009, 0.009, 8, true)
	b.upholsteryAccent.addCylinderSegment([3]float64{-halfW + 0.02, weltY, halfD - 0.045}, [3]float64{halfW - 0.02, weltY, halfD - 0.045}, 0.009, 0.009, 8, true)

	// Brass nailhead studs along front (+X) and foot (+Z) apron junction
	for i := 0; i <= 26; i++ {
		z := -halfD + 0.06 + float64(i)/26.0*(depth-0.12)
		b.brassMetal.addSphere(halfW-0.014, seatBaseY+apronH-0.006, z, 0.006, 0.006, 0.006, 6, 4)
	}
	for i := 0; i <= 12; i++ {
		x := -halfW + 0.06 + float64(i)/12.0*(width-0.12)
		b.brassMetal.addSphere(x, seatBaseY+apronH-0.006, halfD-0.028, 0.006, 0.006, 0.006, 6, 4)
	}

	// 4. Rolled Scroll Armrest at Head End (-Z)
	scrollR := math.Min(0.115, height*0.13)
	scrollY := seatTopY + (height-seatTopY)*0.55
	scrollZ := -halfD + scrollR + 0.01
	// Rising upholstered head panel connecting seat to rolled scroll
	backTilt := -0.28 // reclined backward
	panelH := scrollY - seatTopY + scrollR*0.6
	b.upholstery.addCushionGrid(
		0, seatTopY+panelH*0.48, -halfD+0.13,
		width-0.05, 0.13, panelH,
		14, 14,
		0.022, math.Pi*0.5+backTilt, nil,
	)
	// Rolled cylindrical velvet scroll at top of head end
	b.upholstery.addCylinderSegment(
		[3]float64{-halfW + 0.03, scrollY, scrollZ},
		[3]float64{halfW - 0.03, scrollY, scrollZ},
		scrollR, scrollR, 18, true,
	)
	// Carved mahogany scroll end volutes & brass rosettes on front/back of rolled arm
	for _, sideX := range []float64{-1, 1} {
		sx := sideX * (halfW - 0.024)
		b.frameWood.addCylinderSegment(
			[3]float64{sx - sideX*0.014, scrollY, scrollZ},
			[3]float64{sx + sideX*0.014, scrollY, scrollZ},
			scrollR*0.86, scrollR*0.86, 16, true,
		)
		b.brassMetal.addSphere(sx+sideX*0.016, scrollY, scrollZ, 0.014, 0.028, 0.028, 10, 6)
		// Curved mahogany arm-face support rail from scroll down to apron
		armPts := make([]mchslCurvePt, 9)
		for i := 0; i <= 8; i++ {
			t := float64(i) / 8.0
			y := scrollY*(1-t) + (seatBaseY+apronH)*t
			z := scrollZ*(1-t) + (-halfD+0.18)*t - 0.035*math.Sin(t*math.Pi)
			armPts[i] = mchslCurvePt{pos: [3]float64{sx, y, z}, rx: 0.022, ry: 0.026}
		}
		b.frameWood.addTubePath(armPts, 10, true)
	}

	// 5. Asymmetric Sweeping Curved Backrest along the -X side (classic fainting couch profile)
	backLen := depth * 0.68
	zStart := -halfD + 0.08
	backX := -halfW + 0.065
	crestHeight := height - seatTopY
	const backSegs = 22
	crestPts := make([]mchslCurvePt, backSegs+1)
	for i := 0; i <= backSegs; i++ {
		t := float64(i) / float64(backSegs)
		z := zStart + t*backLen
		// Graceful S-curve descending from crest apex at head end down to seat level
		profile := 0.5*(1+math.Cos(t*math.Pi)) + 0.14*math.Sin(t*math.Pi*2)*(1-t)
		profile = mchslClamp01(profile)
		topY := seatTopY + crestHeight*profile
		crestPts[i] = mchslCurvePt{
			pos: [3]float64{backX - 0.025*profile, topY, z},
			rx:  0.024,
			ry:  0.028,
		}
		if i < backSegs {
			tNext := float64(i+1) / float64(backSegs)
			zNext := zStart + tNext*backLen
			pNext := mchslClamp01(0.5*(1+math.Cos(tNext*math.Pi)) + 0.14*math.Sin(tNext*math.Pi*2)*(1-tNext))
			topYNext := seatTopY + crestHeight*pNext
			hMid := (topY+topYNext)*0.5 - seatTopY
			if hMid > 0.03 {
				// Upholstered velvet backrest slice
				midZ := (z + zNext) * 0.5
				midY := seatTopY + hMid*0.5
				thick := 0.085 + 0.02*profile
				b.upholstery.addBox(backX+0.015, midY, midZ, thick, hMid, (zNext-z)+0.008)
				// Diamond tuft buttons along inner (+X) face of backrest
				if i%3 == 1 && hMid > 0.14 {
					b.upholsteryAccent.addSphere(backX+0.015+thick*0.5+0.004, seatTopY+hMid*0.58, midZ, 0.008, 0.012, 0.012, 8, 6)
					if hMid > 0.28 {
						b.upholsteryAccent.addSphere(backX+0.015+thick*0.5+0.004, seatTopY+hMid*0.28, midZ, 0.008, 0.012, 0.012, 8, 6)
					}
				}
			}
		}
		// Brass nailhead studs tracing the inner mahogany crest molding
		if i%2 == 0 {
			b.brassMetal.addSphere(backX+0.02, topY-0.028, z, 0.006, 0.006, 0.006, 6, 4)
		}
	}
	// Carved mahogany sweeping crest rail
	b.frameWood.addTubePath(crestPts, 12, true)
	// Carved crown finial at the highest point of the crest
	b.frameWood.addSphere(crestPts[2].pos[0], crestPts[2].pos[1]+0.024, crestPts[2].pos[2], 0.028, 0.032, 0.055, 10, 6)
	// Lower scroll volute at the mid-chaise drop-off
	endPt := crestPts[backSegs].pos
	b.frameWood.addSphere(endPt[0]+0.01, endPt[1]+0.01, endPt[2], 0.030, 0.030, 0.030, 10, 6)

	// 6. Optional velvet bolster pillow nestled at the head scroll
	if pillow {
		bolsterR := math.Min(0.085, width*0.115) * rng.rangeFloat(0.96, 1.04)
		bolsterLen := width * 0.68
		mchslAddBolsterPillow(
			b.pillowFabric, b.upholsteryAccent, b.brassMetal,
			0.03, seatTopY+bolsterR*0.92, -halfD+0.27,
			bolsterLen, bolsterR, false,
		)
	}
}

// ============================================================================
// Style 2: Mid-Century S-Curved Black-Leather & Chrome Ergonomic Chaise
// ============================================================================

// mchslModernProfile returns the (y, z) spine point and outward surface normal (ny, nz)
// for parameter t in [0, 1] along the iconic S-curved ergonomic lounge shell.
func mchslModernProfile(t, depth, height float64) (y, z, ny, nz float64) {
	halfD := depth * 0.5
	z = -halfD + t*depth

	// Ergonomic S-curve:
	// t=0.00 (head): high at y ≈ 0.94*height
	// t=0.38 (lumbar/hip pocket): low dip at y ≈ 0.34*height
	// t=0.68 (knee crest): raised arch at y ≈ 0.60*height
	// t=1.00 (foot tip): curves down to y ≈ 0.44*height
	headH := height * 0.95
	hipH := height * 0.33
	kneeH := height * 0.60
	footH := height * 0.43

	// Smooth C2 composite curve
	var baseY float64
	switch {
	case t < 0.38:
		u := t / 0.38
		s := 0.5 * (1 + math.Cos(u*math.Pi))
		baseY = hipH + (headH-hipH)*s
	case t < 0.70:
		u := (t - 0.38) / 0.32
		s := 0.5 * (1 - math.Cos(u*math.Pi))
		baseY = hipH + (kneeH-hipH)*s
	default:
		u := (t - 0.70) / 0.30
		s := 0.5 * (1 - math.Cos(u*math.Pi))
		baseY = kneeH + (footH-kneeH)*s
	}

	// Compute numeric tangent for unit upward normal
	eps := 0.002
	t0 := math.Max(0, t-eps)
	t1 := math.Min(1, t+eps)
	evalY := func(tt float64) float64 {
		switch {
		case tt < 0.38:
			u := tt / 0.38
			return hipH + (headH-hipH)*0.5*(1+math.Cos(u*math.Pi))
		case tt < 0.70:
			u := (tt - 0.38) / 0.32
			return hipH + (kneeH-hipH)*0.5*(1-math.Cos(u*math.Pi))
		default:
			u := (tt - 0.70) / 0.30
			return kneeH + (footH-kneeH)*0.5*(1-math.Cos(u*math.Pi))
		}
	}
	dy := evalY(t1) - evalY(t0)
	dz := (t1 - t0) * depth
	l := math.Sqrt(dy*dy + dz*dz)
	if l < 1e-9 {
		return baseY, z, 1, 0
	}
	// Upward normal perpendicular to (dy, dz)
	ny = dz / l
	nz = -dy / l
	return baseY, z, ny, nz
}

func mchslBuildModern(b *mchslBuckets, width, depth, height float64, pillow bool, rng *mchslRNG) {
	halfW := width * 0.5
	railHalfW := halfW * 0.86
	baseHalfW := halfW * 0.78
	baseHalfD := depth * 0.30
	footPadH := 0.016
	runnerH := 0.036
	runnerW := 0.040
	runnerCY := footPadH + runnerH*0.5

	// 1. Matte-black steel H-base with rubber floor glides
	for _, sideX := range []float64{-1, 1} {
		rx := sideX * baseHalfW
		b.darkMetal.addBox(rx, runnerCY, 0, runnerW, runnerH, baseHalfD*2)
		// Rubber leveling pads at front and rear of each runner
		for _, sideZ := range []float64{-1, 1} {
			b.rubberTread.addCylinderSegment(
				[3]float64{rx, 0, sideZ * (baseHalfD - 0.04)},
				[3]float64{rx, footPadH, sideZ * (baseHalfD - 0.04)},
				0.022, 0.020, 12, true,
			)
		}
	}

	// Two raised curved steel cross-saddles supporting the chrome arc rails
	saddleZ := []float64{-baseHalfD * 0.62, baseHalfD * 0.62}
	for _, sz := range saddleZ {
		// Vertical steel risers from runners up to the chrome rail height
		tAtZ := (sz + depth*0.5) / depth
		railY, _, _, _ := mchslModernProfile(tAtZ, depth, height)
		saddleY := math.Max(runnerCY+0.08, railY-0.055)
		for _, sideX := range []float64{-1, 1} {
			rx := sideX * baseHalfW
			b.darkMetal.addCylinderSegment(
				[3]float64{rx, runnerCY + runnerH*0.4, sz},
				[3]float64{sideX * railHalfW, saddleY, sz},
				0.018, 0.016, 10, true,
			)
			// Rubber friction grip cradle sleeves where chrome arc rests
			b.rubberTread.addCylinderSegment(
				[3]float64{sideX * railHalfW, saddleY, sz - 0.035},
				[3]float64{sideX * railHalfW, saddleY, sz + 0.035},
				0.022, 0.022, 12, true,
			)
		}
		// Horizontal steel crossbar linking left and right risers
		b.darkMetal.addBox(0, runnerCY+0.03, sz, baseHalfW*2-runnerW, 0.030, 0.034)
		b.darkMetal.addCylinderSegment(
			[3]float64{-railHalfW, saddleY - 0.02, sz},
			[3]float64{railHalfW, saddleY - 0.02, sz},
			0.014, 0.014, 10, true,
		)
	}

	// 2. Gleaming Chrome Tubular Arc Rails (S-curved upper frame + lower cradle arc)
	const curveSamples = 28
	tubeR := 0.015
	for _, sideX := range []float64{-1, 1} {
		rx := sideX * railHalfW
		upperPts := make([]mchslCurvePt, curveSamples+1)
		for i := 0; i <= curveSamples; i++ {
			t := float64(i) / float64(curveSamples)
			y, z, ny, nz := mchslModernProfile(t, depth, height)
			upperPts[i] = mchslCurvePt{
				pos: [3]float64{rx, y - ny*0.022, z - nz*0.022},
				rx:  tubeR,
				ry:  tubeR,
			}
		}
		b.chromeMetal.addTubePath(upperPts, 12, true)

		// Lower elliptical chrome arc rail that glides on the H-base saddles
		arcPts := make([]mchslCurvePt, 15)
		for i := 0; i <= 14; i++ {
			u := float64(i) / 14.0
			t := 0.14 + u*0.72
			y, z, _, _ := mchslModernProfile(t, depth, height)
			sag := 0.11 * math.Sin(u*math.Pi)
			arcPts[i] = mchslCurvePt{
				pos: [3]float64{rx, math.Max(runnerCY+0.07, y-0.04-sag), z},
				rx:  tubeR * 0.92,
				ry:  tubeR * 0.92,
			}
		}
		b.chromeMetal.addTubePath(arcPts, 10, true)
	}

	// Closed chrome transverse end bars & structural cross-tubes
	for _, tBar := range []float64{0.0, 0.22, 0.45, 0.72, 1.0} {
		y, z, ny, nz := mchslModernProfile(tBar, depth, height)
		b.chromeMetal.addCylinderSegment(
			[3]float64{-railHalfW, y - ny*0.022, z - nz*0.022},
			[3]float64{railHalfW, y - ny*0.022, z - nz*0.022},
			tubeR, tubeR, 12, true,
		)
	}

	// 3. S-Curved Ribbed Black-Leather Lounge Shell (20 plump stitched bolster ribs)
	const ribCount = 20
	ribR := math.Max(0.024, (depth/float64(ribCount))*0.56)
	ribWidth := width - 0.02
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		y, z, ny, nz := mchslModernProfile(t, depth, height)
		cy := y + ny*0.018
		cz := z + nz*0.018

		// Slightly crowned stadium-profile leather rib along X
		pts := make([]mchslCurvePt, 7)
		for k := 0; k <= 6; k++ {
			u := -1.0 + 2.0*float64(k)/6.0
			x := u * ribWidth * 0.5
			edgeScale := 0.84 + 0.16*math.Sqrt(math.Max(0, 1.0-u*u*0.65))
			pts[k] = mchslCurvePt{
				pos: [3]float64{x, cy, cz},
				rx:  ribR * edgeScale * 0.92,
				ry:  ribR * edgeScale * 0.78,
			}
		}
		b.upholstery.addTubePath(pts, 12, true)

		// Recessed stitch piping cord & side welt along each edge
		if i%2 == 0 {
			for _, sideX := range []float64{-1, 1} {
				// Leather tension loop wrapping around chrome side rail
				b.upholsteryAccent.addCylinderSegment(
					[3]float64{sideX * (ribWidth * 0.46), cy - ny*0.012, cz - nz*0.012},
					[3]float64{sideX * railHalfW, y - ny*0.022, z - nz*0.022},
					0.008, 0.008, 8, true,
				)
			}
		}
	}

	// Continuous stitched side leather welt rails tracing both edges of the ribbed mat
	for _, sideX := range []float64{-1, 1} {
		weltPts := make([]mchslCurvePt, curveSamples+1)
		for i := 0; i <= curveSamples; i++ {
			t := float64(i) / float64(curveSamples)
			y, z, ny, nz := mchslModernProfile(t, depth, height)
			weltPts[i] = mchslCurvePt{
				pos: [3]float64{sideX * (ribWidth * 0.49), y + ny*0.020, z + nz*0.020},
				rx:  0.011,
				ry:  0.011,
			}
		}
		b.upholsteryAccent.addTubePath(weltPts, 8, true)
	}

	// 4. Optional Cylindrical Black-Leather Headrest Bolster with Counterweight Straps
	if pillow {
		tHead := 0.08
		hy, hz, ny, nz := mchslModernProfile(tHead, depth, height)
		bolsterR := math.Min(0.068, width*0.115) * rng.rangeFloat(0.96, 1.04)
		bolsterLen := width * 0.82
		px := 0.0
		py := hy + ny*(bolsterR+0.024)
		pz := hz + nz*(bolsterR+0.024)

		mchslAddBolsterPillow(
			b.pillowFabric, b.upholsteryAccent, b.chromeMetal,
			px, py, pz, bolsterLen, bolsterR, false,
		)

		// Two leather counterweight straps looping over the top chrome end rail
		topY, topZ, _, _ := mchslModernProfile(0.0, depth, height)
		for _, sx := range []float64{-bolsterLen * 0.28, bolsterLen * 0.28} {
			strapPts := []mchslCurvePt{
				{pos: [3]float64{sx, py, pz - bolsterR*0.6}, rx: 0.016, ry: 0.005},
				{pos: [3]float64{sx, topY + 0.020, topZ}, rx: 0.016, ry: 0.005},
				{pos: [3]float64{sx, topY - 0.035, topZ - 0.026}, rx: 0.016, ry: 0.005},
				{pos: [3]float64{sx, topY - 0.14, topZ - 0.020}, rx: 0.016, ry: 0.005},
			}
			b.upholsteryAccent.addTubePath(strapPts, 8, true)
		}
	}
}

// ============================================================================
// Style 3: Slatted Oiled-Teak Poolside Resort Sun Lounger
// ============================================================================

func mchslBuildResort(b *mchslBuckets, width, depth, height float64, pillow bool, rng *mchslRNG) {
	halfW := width * 0.5
	halfD := depth * 0.5
	frameY := math.Max(0.24, height*0.35)
	railH := 0.068
	railT := 0.042
	wheelR := math.Min(0.11, frameY*0.36)

	// 1. Oiled-Teak Longitudinal Side Rails & Structural Stretchers
	for _, sideX := range []float64{-1, 1} {
		rx := sideX * (halfW - railT*0.5)
		b.frameWood.addBox(rx, frameY, 0, railT, railH, depth)
	}
	// Front and rear teak end rails
	b.frameWood.addBox(0, frameY, -halfD+railT*0.5, width-railT*2, railH, railT)
	b.frameWood.addBox(0, frameY, halfD-railT*0.5, width-railT*2, railH, railT)

	// 2. Front Tapered Square Teak Legs (+Z foot end) grounded at y=0
	frontLegZ := halfD - 0.14
	for _, sideX := range []float64{-1, 1} {
		lx := sideX * (halfW - railT*0.65)
		b.frameWood.addBox(lx, frameY*0.5, frontLegZ, 0.052, frameY, 0.052)
		// Dark bronze protective foot ferrule
		b.darkMetal.addBox(lx, 0.012, frontLegZ, 0.054, 0.024, 0.054)
	}
	// Front lower stretcher bar
	b.frameWood.addBox(0, frameY*0.36, frontLegZ, width-railT*2, 0.036, 0.034)

	// 3. Rear Leg Uprights & Wooden Roller Wheels with Rubber Treads (-Z head end)
	rearAxleZ := -halfD + 0.16
	for _, sideX := range []float64{-1, 1} {
		lx := sideX * (halfW - railT*0.65)
		// Rear leg descending to axle hub
		legH := frameY - wheelR
		if legH > 0.04 {
			b.frameWood.addBox(lx, wheelR+legH*0.5, rearAxleZ, 0.050, legH, 0.052)
		}
		// Wooden roller wheel mounted outboard of rear leg
		wx := sideX * (halfW + 0.018)
		wheelW := 0.028
		// Rubber tread outer tire
		b.rubberTread.addCylinderSegment(
			[3]float64{wx - wheelW*0.5, wheelR, rearAxleZ},
			[3]float64{wx + wheelW*0.5, wheelR, rearAxleZ},
			wheelR, wheelR, 20, true,
		)
		// Oiled-teak wooden wheel disc slightly inset
		b.frameWood.addCylinderSegment(
			[3]float64{wx - wheelW*0.54, wheelR, rearAxleZ},
			[3]float64{wx + wheelW*0.54, wheelR, rearAxleZ},
			wheelR*0.84, wheelR*0.84, 18, true,
		)
		// Brass hub cap
		b.brassMetal.addCylinderSegment(
			[3]float64{wx - wheelW*0.62, wheelR, rearAxleZ},
			[3]float64{wx + wheelW*0.62, wheelR, rearAxleZ},
			wheelR*0.24, wheelR*0.24, 12, true,
		)
	}
	// Full-width brass axle rod connecting both rear wheels
	b.brassMetal.addCylinderSegment(
		[3]float64{-(halfW + 0.035), wheelR, rearAxleZ},
		[3]float64{halfW + 0.035, wheelR, rearAxleZ},
		0.011, 0.011, 10, true,
	)

	// 4. Slatted Teak Horizontal Seat/Leg Deck (front ~62% of length)
	hingeZ := -halfD + depth*0.38
	deckLen := halfD - railT - hingeZ
	slatCount := 14
	slatW := width - railT*2 - 0.012
	slatStep := deckLen / float64(slatCount)
	slatD := slatStep * 0.72
	for i := 0; i < slatCount; i++ {
		sz := hingeZ + (float64(i)+0.5)*slatStep
		b.frameWood.addBox(0, frameY+railH*0.26, sz, slatW, 0.018, slatD)
	}

	// Pull-out side drink tray tucked on the right (+X) side rail
	b.frameWood.addBox(halfW+0.075, frameY-0.004, 0.08, 0.16, 0.016, 0.24)
	b.frameWood.addBox(halfW+0.15, frameY+0.004, 0.08, 0.016, 0.026, 0.24)

	// 5. Multi-Position Notched Reclining Backrest & Prop Bail
	backLen := depth * 0.36
	// Compute reclining angle so backrest top reaches target height
	targetRise := math.Max(0.24, height-(frameY+railH*0.5+0.08))
	sinAng := mchslClamp01(targetRise / math.Max(backLen, 0.3))
	if sinAng < 0.40 {
		sinAng = 0.40
	}
	if sinAng > 0.82 {
		sinAng = 0.82
	}
	reclineAng := math.Asin(sinAng) // angle above horizontal
	cosA, sinA := math.Cos(reclineAng), math.Sin(reclineAng)

	// Backrest side stiles rotated upward from hingeZ
	backW := width - railT*2 - 0.024
	hingeY := frameY + railH*0.32
	midBackY := hingeY + (backLen*0.5)*sinA
	midBackZ := hingeZ - (backLen*0.5)*cosA

	for _, sideX := range []float64{-1, 1} {
		bx := sideX * (backW*0.5 - 0.018)
		b.frameWood.addOrientedBoxX(bx, midBackY, midBackZ, 0.036, 0.034, backLen, reclineAng)
		// Brass hinge pin at pivot
		b.brassMetal.addCylinderSegment(
			[3]float64{sideX * (halfW - railT*1.3), hingeY, hingeZ},
			[3]float64{sideX * (halfW + 0.004), hingeY, hingeZ},
			0.010, 0.010, 10, true,
		)
	}
	// Backrest slats
	backSlats := 9
	for i := 0; i < backSlats; i++ {
		dist := (float64(i) + 0.5) / float64(backSlats) * backLen
		sy := hingeY + dist*sinA
		sz := hingeZ - dist*cosA
		b.frameWood.addOrientedBoxX(0, sy, sz, backW-0.05, 0.016, (backLen/float64(backSlats))*0.70, reclineAng)
	}

	// Twin multi-position notched ratchet tracks inside rear side rails
	notchTrackLen := depth * 0.28
	for _, sideX := range []float64{-1, 1} {
		tx := sideX * (halfW - railT - 0.014)
		b.darkMetal.addBox(tx, frameY+0.008, -halfD+0.08+notchTrackLen*0.5, 0.016, 0.026, notchTrackLen)
		// 5 distinct carved ratchet notches
		for ni := 0; ni < 5; ni++ {
			nz := -halfD + 0.11 + float64(ni)*(notchTrackLen*0.18)
			b.darkMetal.addBox(tx, frameY+0.024, nz, 0.016, 0.014, 0.020)
		}
	}

	// Hinged bronze prop bail resting from backrest mid-point down into the ratchet notch
	propAttachDist := backLen * 0.56
	propTopY := hingeY + propAttachDist*sinA
	propTopZ := hingeZ - propAttachDist*cosA
	propBotZ := -halfD + 0.11 + 2.0*(notchTrackLen*0.18)
	propBotY := frameY + 0.020
	for _, sideX := range []float64{-1, 1} {
		px := sideX * (halfW - railT - 0.018)
		b.darkMetal.addCylinderSegment(
			[3]float64{px, propTopY - 0.015, propTopZ},
			[3]float64{px, propBotY, propBotZ},
			0.010, 0.010, 8, true,
		)
	}
	b.darkMetal.addCylinderSegment(
		[3]float64{-(halfW - railT - 0.018), propBotY, propBotZ},
		[3]float64{halfW - railT - 0.018, propBotY, propBotZ},
		0.010, 0.010, 8, true,
	)

	// 6. Plush Cream Canvas Two-Section Mattress Pad with Coastal Welt Piping
	padH := 0.072
	padW := width - railT*1.6
	// Horizontal seat/leg mattress section
	seatPadLen := deckLen + 0.02
	seatPadCZ := hingeZ + seatPadLen*0.5
	seatPadCY := frameY + railH*0.40 + padH*0.5
	b.upholstery.addCushionGrid(
		0, seatPadCY, seatPadCZ,
		padW, padH, seatPadLen,
		14, 20,
		0.016, 0, nil,
	)
	// Reclined backrest mattress section
	backPadLen := backLen - 0.02
	backPadCY := hingeY + (backPadLen*0.5)*sinA + (padH*0.55)*cosA
	backPadCZ := hingeZ - (backPadLen*0.5)*cosA + (padH*0.55)*sinA
	b.upholstery.addCushionGrid(
		0, backPadCY, backPadCZ,
		padW, padH, backPadLen,
		14, 14,
		0.016, reclineAng, nil,
	)

	// Contrasting coastal accent welt piping along the seat mattress edges & hinge crease
	weltY := seatPadCY + padH*0.32
	for _, sideX := range []float64{-1, 1} {
		wx := sideX * (padW * 0.49)
		b.upholsteryAccent.addCylinderSegment(
			[3]float64{wx, weltY, hingeZ + 0.01},
			[3]float64{wx, weltY, halfD - railT + 0.01},
			0.008, 0.008, 8, true,
		)
	}
	// Transverse accent welt at foot edge and hinge crease
	b.upholsteryAccent.addCylinderSegment(
		[3]float64{-padW * 0.49, weltY, halfD - railT + 0.01},
		[3]float64{padW * 0.49, weltY, halfD - railT + 0.01},
		0.008, 0.008, 8, true,
	)
	b.upholsteryAccent.addCylinderSegment(
		[3]float64{-padW * 0.49, seatPadCY + padH*0.25, hingeZ + 0.01},
		[3]float64{padW * 0.49, seatPadCY + padH*0.25, hingeZ + 0.01},
		0.009, 0.009, 8, true,
	)

	// 7. Optional Striped Bolster Pillow resting at upper end of reclined backrest
	if pillow {
		bolsterDist := backPadLen * 0.78
		bolsterR := math.Min(0.072, width*0.10) * rng.rangeFloat(0.96, 1.04)
		bolsterLen := padW * 0.84
		by := hingeY + bolsterDist*sinA + (padH+bolsterR*0.86)*cosA
		bz := hingeZ - bolsterDist*cosA + (padH+bolsterR*0.86)*sinA
		mchslAddBolsterPillow(
			b.pillowFabric, b.upholsteryAccent, nil,
			0, by, bz, bolsterLen, bolsterR, true,
		)
		// Elastic retaining band wrapping behind backrest top
		bandY := hingeY + bolsterDist*sinA - 0.018*cosA
		bandZ := hingeZ - bolsterDist*cosA - 0.018*sinA
		b.upholsteryAccent.addCylinderSegment(
			[3]float64{-backW * 0.48, bandY, bandZ},
			[3]float64{backW * 0.48, bandY, bandZ},
			0.007, 0.007, 8, true,
		)
	}
}

// ============================================================================
// Scene Assembly, Grounding & GLB Export
// ============================================================================

func mchslBuildScene(opts mchslOptions) (*scenemodel.Built, mchslResult, error) {
	width, depth, height := mchslResolveDimensions(opts)
	rng := mchslNewRNG(opts.seed)
	pal := mchslBuildPalette(opts.style, rng)
	b := mchslNewBuckets()

	switch opts.style {
	case "modern":
		mchslBuildModern(b, width, depth, height, opts.pillow, rng)
	case "resort":
		mchslBuildResort(b, width, depth, height, opts.pillow, rng)
	default: // victorian
		mchslBuildVictorian(b, width, depth, height, opts.pillow, rng)
	}

	// Ground the entire chaise lounge so minY == 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, pos := range sub.positions {
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}

	vec4 := func(c [3]float64, a float64) math3d.Vec4 {
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(a)}
	}

	type mchslEntry struct {
		sub *mchslSubmesh
		mat scenemodel.Material
	}
	entries := []mchslEntry{
		{
			sub: b.frameWood,
			mat: scenemodel.Material{
				Name:      pal.frameWoodName,
				BaseColor: vec4(pal.frameWoodColor, 1),
				Roughness: float32(pal.frameWoodRough),
				Metallic:  0.02,
			},
		},
		{
			sub: b.darkMetal,
			mat: scenemodel.Material{
				Name:      pal.darkMetalName,
				BaseColor: vec4(pal.darkMetalColor, 1),
				Roughness: float32(pal.darkMetalRough),
				Metallic:  0.80,
			},
		},
		{
			sub: b.chromeMetal,
			mat: scenemodel.Material{
				Name:      "polished_chrome",
				BaseColor: vec4(pal.chromeColor, 1),
				Roughness: 0.12,
				Metallic:  0.98,
			},
		},
		{
			sub: b.brassMetal,
			mat: scenemodel.Material{
				Name:      "antique_brass",
				BaseColor: vec4(pal.brassColor, 1),
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: b.upholstery,
			mat: scenemodel.Material{
				Name:      pal.upholsteryName,
				BaseColor: vec4(pal.upholsteryColor, 1),
				Roughness: float32(pal.upholsteryRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.upholsteryAccent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: vec4(pal.accentColor, 1),
				Roughness: float32(pal.accentRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.pillowFabric,
			mat: scenemodel.Material{
				Name:      pal.pillowName,
				BaseColor: vec4(pal.pillowColor, 1),
				Roughness: float32(pal.pillowRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.rubberTread,
			mat: scenemodel.Material{
				Name:      "rubber_tread",
				BaseColor: vec4(pal.rubberColor, 1),
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chaiselounge")
	if err := root.AddChild(node); err != nil {
		return nil, mchslResult{}, fmt.Errorf("gen mesh chaiselounge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chaiselounge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chaiselounge",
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

	rep := mchslResult{
		Style:     opts.style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Pillow:    opts.pillow,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchslCleanVec3(bMin),
		BoundsMax: mchslCleanVec3(bMax),
	}
	return built, rep, nil
}

func mchslCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mchslWriteGLB(outPath string, opts mchslOptions) (mchslResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mchslResult{}, errors.New("gen mesh chaiselounge: output path is required")
	}
	built, rep, err := mchslBuildScene(opts)
	if err != nil {
		return mchslResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mchslResult{}, fmt.Errorf("gen mesh chaiselounge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mchslResult{}, fmt.Errorf("gen mesh chaiselounge: mkdir: %w", err)
	}
	if err := mchslWriteFileAtomic(outPath, glbBytes); err != nil {
		return mchslResult{}, fmt.Errorf("gen mesh chaiselounge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mchslWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchaiselounge-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
