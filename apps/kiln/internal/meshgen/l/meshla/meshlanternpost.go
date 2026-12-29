package meshla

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
	mlnpDefaultStyle  = "timber"
	mlnpDefaultHeight = 0.0
	mlnpDefaultWidth  = 0.0
	mlnpDefaultDepth  = 0.0
	mlnpDefaultLit    = true
	mlnpDefaultSeed   = int64(1)
)

var MeshlanternpostCommand = &clikit.Command{
	Name:    "meshlanternpost",
	Summary: "Generate procedural medieval timber crossroads, Victorian gaslight, and fantasy elven twin-arm lantern post GLBs",
	Define:  mlnpDefine,
}

type mlnpOptions struct {
	Style  string
	Height float64
	Width  float64
	Depth  float64
	Lit    bool
	Seed   int64
}

type mlnpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlnpResult struct {
	clikit.Result
	mlnpReport
}

func mlnpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		height  float64
		width   float64
		depth   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlnpDefaultStyle, "lantern post `style`: timber, victorian, or elven; kiln gen mesh streetlamp is the full version of victorian")
	fs.Float64Var(&height, "height", mlnpDefaultHeight, "overall post `height` in metres (0 uses style default: 3.2 timber, 3.6 victorian, 3.8 elven)")
	fs.Float64Var(&width, "width", mlnpDefaultWidth, "overall lateral `width` in metres (0 preserves style proportion)")
	fs.Float64Var(&depth, "depth", mlnpDefaultDepth, "overall `depth` in metres (0 preserves style proportion)")
	fs.BoolVar(&lit, "lit", mlnpDefaultLit, "illuminate the candle flame, gas mantle, or elven crystal core")
	fs.Int64Var(&seed, "seed", mlnpDefaultSeed, "deterministic PRNG `seed` for organic detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lanternpost takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lanternpost needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "timber", "victorian", "elven":
		default:
			return clikit.Usagef("-style must be timber, victorian, or elven, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}

		opts := mlnpOptions{
			Style:  style,
			Height: height,
			Width:  width,
			Depth:  depth,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mlnpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlnpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlanternpost"},
			mlnpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mlnpRNG struct {
	state uint64
}

func mlnpNewRNG(seed int64) *mlnpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlnpRNG{state: s}
}

func (r *mlnpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlnpRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mlnpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Vector Math Helpers
// ============================================================================

func mlnpAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlnpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlnpScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlnpDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlnpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlnpLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlnpNorm3(a [3]float64) [3]float64 {
	l := mlnpLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mlnpBezier3(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	tt := t * t
	uu := u * u
	uuu := uu * u
	ttt := tt * t
	return [3]float64{
		uuu*p0[0] + 3*uu*t*p1[0] + 3*u*tt*p2[0] + ttt*p3[0],
		uuu*p0[1] + 3*uu*t*p1[1] + 3*u*tt*p2[1] + ttt*p3[1],
		uuu*p0[2] + 3*uu*t*p1[2] + 3*u*tt*p2[2] + ttt*p3[2],
	}
}

func mlnpBasisFromDir(dir [3]float64) ([3]float64, [3]float64, [3]float64) {
	t := mlnpNorm3(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlnpDot3(t, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mlnpNorm3(mlnpCross3(ref, t))
	v := mlnpNorm3(mlnpCross3(t, u))
	return t, u, v
}

func mlnpCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mlnpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlnpCleanFloat(v[0]), mlnpCleanFloat(v[1]), mlnpCleanFloat(v[2])}
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type mlnpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlnpMeshSet struct {
	timber *mlnpSubmesh
	stone  *mlnpSubmesh
	iron   *mlnpSubmesh
	copper *mlnpSubmesh
	brass  *mlnpSubmesh
	ivory  *mlnpSubmesh
	silver *mlnpSubmesh
	glass  *mlnpSubmesh
	glow   *mlnpSubmesh
}

func mlnpNewMeshSet() *mlnpMeshSet {
	return &mlnpMeshSet{
		timber: &mlnpSubmesh{},
		stone:  &mlnpSubmesh{},
		iron:   &mlnpSubmesh{},
		copper: &mlnpSubmesh{},
		brass:  &mlnpSubmesh{},
		ivory:  &mlnpSubmesh{},
		silver: &mlnpSubmesh{},
		glass:  &mlnpSubmesh{},
		glow:   &mlnpSubmesh{},
	}
}

func (ms *mlnpMeshSet) allSubmeshes() []*mlnpSubmesh {
	return []*mlnpSubmesh{
		ms.timber, ms.stone, ms.iron, ms.copper, ms.brass,
		ms.ivory, ms.silver, ms.glass, ms.glow,
	}
}

func (s *mlnpSubmesh) addTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	nv := mlnpNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	s.normals = append(s.normals, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mlnpSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := mlnpNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals, n32, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mlnpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

func (s *mlnpSubmesh) addOrientedBox(a, b [3]float64, w, d float64) {
	dir := mlnpSub3(b, a)
	length := mlnpLen3(dir)
	if length <= 1e-6 || w <= 1e-6 || d <= 1e-6 {
		return
	}
	t, u, v := mlnpBasisFromDir(dir)
	hw, hd := w*0.5, d*0.5

	corner := func(base [3]float64, su, sv float64) [3]float64 {
		return mlnpAdd3(base, mlnpAdd3(mlnpScale3(u, su*hw), mlnpScale3(v, sv*hd)))
	}

	a00 := corner(a, -1, -1)
	a10 := corner(a, 1, -1)
	a11 := corner(a, 1, 1)
	a01 := corner(a, -1, 1)

	b00 := corner(b, -1, -1)
	b10 := corner(b, 1, -1)
	b11 := corner(b, 1, 1)
	b01 := corner(b, -1, 1)

	// Four long faces
	s.addQuad(a00, a10, b10, b00, mlnpScale3(v, -1), [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a10, a11, b11, b10, u, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, length}, [2]float64{0, length})
	s.addQuad(a11, a01, b01, b11, v, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a01, a00, b00, b01, mlnpScale3(u, -1), [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, length}, [2]float64{0, length})
	// End caps
	s.addQuad(a01, a11, a10, a00, mlnpScale3(t, -1), [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, d}, [2]float64{0, d})
	s.addQuad(b00, b10, b11, b01, t, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, d}, [2]float64{0, d})
}

func (s *mlnpSubmesh) addCylinder(cx, y0, cz, r0, r1, h float64, segs int, capBottom, capTop bool) {
	if h <= 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	y1 := y0 + h
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p2 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p3 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := mlnpNorm3([3]float64{c0, slope, s0})
		n1 := mlnpNorm3([3]float64{c1, slope, s1})

		base := uint32(len(s.positions))
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
			math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
		)
		s.normals = append(s.normals,
			math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
			math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
			math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
		)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(u0), Y: 0},
			math3d.Vec2{X: float32(u1), Y: 0},
			math3d.Vec2{X: float32(u1), Y: float32(h)},
			math3d.Vec2{X: float32(u0), Y: float32(h)},
		)
		// Outward winding for +Y axis with angle increasing around +X -> +Z
		s.indices = append(s.indices, base, base+3, base+2, base, base+2, base+1)

		if capBottom && r0 > 1e-6 {
			s.addTri([3]float64{cx, y0, cz}, p0, p1, [3]float64{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
		if capTop && r1 > 1e-6 {
			s.addTri([3]float64{cx, y1, cz}, p2, p3, [3]float64{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
	}
}

func (s *mlnpSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	vCoord := 0.0
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-7 {
			continue
		}
		vNext := vCoord + segLen
		// Outward normal in (r, y) plane: (dy, -dr)
		nr, ny := dy/segLen, -dr/segLen
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			p0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p2 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p3 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := mlnpNorm3([3]float64{nr * c0, ny, nr * s0})
			n1 := mlnpNorm3([3]float64{nr * c1, ny, nr * s1})

			base := uint32(len(s.positions))
			s.positions = append(s.positions,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			s.normals = append(s.normals,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			)
			s.uvs = append(s.uvs,
				math3d.Vec2{X: float32(u0), Y: float32(vCoord)},
				math3d.Vec2{X: float32(u1), Y: float32(vCoord)},
				math3d.Vec2{X: float32(u1), Y: float32(vNext)},
				math3d.Vec2{X: float32(u0), Y: float32(vNext)},
			)
			s.indices = append(s.indices, base, base+3, base+2, base, base+2, base+1)
		}
		vCoord = vNext
	}
	if capBottom && profile[0][0] > 1e-6 {
		r, y := profile[0][0], profile[0][1]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			s.addTri([3]float64{cx, y, cz}, p0, p1, [3]float64{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r, y := profile[len(profile)-1][0], profile[len(profile)-1][1]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			s.addTri([3]float64{cx, y, cz}, p1, p0, [3]float64{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
}

func (s *mlnpSubmesh) addFlutedColumn(cx, y0, cz, r0, r1, h float64, flutes int, fluteDepth float64, rings int) {
	if h <= 1e-6 || flutes < 3 || rings < 1 {
		return
	}
	segs := flutes * 4
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		ya := y0 + h*t0
		yb := y0 + h*t1
		raBase := r0 + (r1-r0)*t0
		rbBase := r0 + (r1-r0)*t1
		// Fade flutes gently at top and bottom ends
		fade0 := math.Sin(math.Pi * math.Min(1, math.Max(0, (t0-0.02)/0.96)))
		fade1 := math.Sin(math.Pi * math.Min(1, math.Max(0, (t1-0.02)/0.96)))
		fade0 = math.Pow(fade0, 0.35)
		fade1 = math.Pow(fade1, 0.35)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			f0 := 0.5 * (1.0 - math.Cos(float64(flutes)*a0))
			f1 := 0.5 * (1.0 - math.Cos(float64(flutes)*a1))

			rad00 := raBase - fluteDepth*fade0*f0
			rad01 := raBase - fluteDepth*fade0*f1
			rad10 := rbBase - fluteDepth*fade1*f0
			rad11 := rbBase - fluteDepth*fade1*f1

			p0 := [3]float64{cx + rad00*math.Cos(a0), ya, cz + rad00*math.Sin(a0)}
			p1 := [3]float64{cx + rad01*math.Cos(a1), ya, cz + rad01*math.Sin(a1)}
			p2 := [3]float64{cx + rad11*math.Cos(a1), yb, cz + rad11*math.Sin(a1)}
			p3 := [3]float64{cx + rad10*math.Cos(a0), yb, cz + rad10*math.Sin(a0)}

			n := mlnpNorm3(mlnpCross3(mlnpSub3(p3, p0), mlnpSub3(p1, p0)))
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			s.addQuad(p0, p3, p2, p1, n,
				[2]float64{u0, ya}, [2]float64{u0, yb}, [2]float64{u1, yb}, [2]float64{u1, ya})
		}
	}
}

func (s *mlnpSubmesh) addTube(points [][3]float64, radii []float64, segs int, capEnds bool) {
	nPts := len(points)
	if nPts < 2 || len(radii) != nPts || segs < 3 {
		return
	}

	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = mlnpNorm3(mlnpSub3(points[1], points[0]))
		case i == nPts-1:
			tangents[i] = mlnpNorm3(mlnpSub3(points[nPts-1], points[nPts-2]))
		default:
			tangents[i] = mlnpNorm3(mlnpSub3(points[i+1], points[i-1]))
		}
	}

	// Parallel transport frames to avoid twist flips
	uFrames := make([][3]float64, nPts)
	vFrames := make([][3]float64, nPts)
	_, u0, v0 := mlnpBasisFromDir(tangents[0])
	uFrames[0], vFrames[0] = u0, v0
	for i := 1; i < nPts; i++ {
		tCurr := tangents[i]
		uPrev := uFrames[i-1]
		// Project previous u onto plane perpendicular to tCurr
		dot := mlnpDot3(uPrev, tCurr)
		uProj := mlnpSub3(uPrev, mlnpScale3(tCurr, dot))
		if mlnpLen3(uProj) < 1e-6 {
			_, uProj, _ = mlnpBasisFromDir(tCurr)
		} else {
			uProj = mlnpNorm3(uProj)
		}
		uFrames[i] = uProj
		vFrames[i] = mlnpNorm3(mlnpCross3(tCurr, uProj))
	}

	arcLen := 0.0
	for k := 0; k < nPts-1; k++ {
		segLen := mlnpLen3(mlnpSub3(points[k+1], points[k]))
		if segLen < 1e-7 {
			continue
		}
		arcNext := arcLen + segLen
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			dir00 := mlnpNorm3(mlnpAdd3(mlnpScale3(uFrames[k], c0), mlnpScale3(vFrames[k], s0)))
			dir01 := mlnpNorm3(mlnpAdd3(mlnpScale3(uFrames[k], c1), mlnpScale3(vFrames[k], s1)))
			dir10 := mlnpNorm3(mlnpAdd3(mlnpScale3(uFrames[k+1], c0), mlnpScale3(vFrames[k+1], s0)))
			dir11 := mlnpNorm3(mlnpAdd3(mlnpScale3(uFrames[k+1], c1), mlnpScale3(vFrames[k+1], s1)))

			p0 := mlnpAdd3(points[k], mlnpScale3(dir00, radii[k]))
			p1 := mlnpAdd3(points[k], mlnpScale3(dir01, radii[k]))
			p2 := mlnpAdd3(points[k+1], mlnpScale3(dir11, radii[k+1]))
			p3 := mlnpAdd3(points[k+1], mlnpScale3(dir10, radii[k+1]))

			uCoord0 := float64(i) / float64(segs)
			uCoord1 := float64(i+1) / float64(segs)

			base := uint32(len(s.positions))
			s.positions = append(s.positions,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			s.normals = append(s.normals,
				math3d.Vec3{X: float32(dir00[0]), Y: float32(dir00[1]), Z: float32(dir00[2])},
				math3d.Vec3{X: float32(dir01[0]), Y: float32(dir01[1]), Z: float32(dir01[2])},
				math3d.Vec3{X: float32(dir11[0]), Y: float32(dir11[1]), Z: float32(dir11[2])},
				math3d.Vec3{X: float32(dir10[0]), Y: float32(dir10[1]), Z: float32(dir10[2])},
			)
			s.uvs = append(s.uvs,
				math3d.Vec2{X: float32(uCoord0), Y: float32(arcLen)},
				math3d.Vec2{X: float32(uCoord1), Y: float32(arcLen)},
				math3d.Vec2{X: float32(uCoord1), Y: float32(arcNext)},
				math3d.Vec2{X: float32(uCoord0), Y: float32(arcNext)},
			)
			s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
		}
		arcLen = arcNext
	}

	if capEnds {
		if radii[0] > 1e-6 {
			nStart := mlnpScale3(tangents[0], -1)
			for i := 0; i < segs; i++ {
				a0 := 2 * math.Pi * float64(i) / float64(segs)
				a1 := 2 * math.Pi * float64(i+1) / float64(segs)
				p0 := mlnpAdd3(points[0], mlnpScale3(mlnpAdd3(mlnpScale3(uFrames[0], math.Cos(a0)), mlnpScale3(vFrames[0], math.Sin(a0))), radii[0]))
				p1 := mlnpAdd3(points[0], mlnpScale3(mlnpAdd3(mlnpScale3(uFrames[0], math.Cos(a1)), mlnpScale3(vFrames[0], math.Sin(a1))), radii[0]))
				s.addTri(points[0], p1, p0, nStart, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			}
		}
		last := nPts - 1
		if radii[last] > 1e-6 {
			nEnd := tangents[last]
			for i := 0; i < segs; i++ {
				a0 := 2 * math.Pi * float64(i) / float64(segs)
				a1 := 2 * math.Pi * float64(i+1) / float64(segs)
				p0 := mlnpAdd3(points[last], mlnpScale3(mlnpAdd3(mlnpScale3(uFrames[last], math.Cos(a0)), mlnpScale3(vFrames[last], math.Sin(a0))), radii[last]))
				p1 := mlnpAdd3(points[last], mlnpScale3(mlnpAdd3(mlnpScale3(uFrames[last], math.Cos(a1)), mlnpScale3(vFrames[last], math.Sin(a1))), radii[last]))
				s.addTri(points[last], p0, p1, nEnd, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			}
		}
	}
}

func (s *mlnpSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 4 || minorSegs < 3 {
		return
	}
	t, u, v := mlnpBasisFromDir(axis)
	for i := 0; i < majorSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(majorSegs)
		rDir0 := mlnpAdd3(mlnpScale3(u, math.Cos(a0)), mlnpScale3(v, math.Sin(a0)))
		rDir1 := mlnpAdd3(mlnpScale3(u, math.Cos(a1)), mlnpScale3(v, math.Sin(a1)))
		c0 := mlnpAdd3(center, mlnpScale3(rDir0, majorR))
		c1 := mlnpAdd3(center, mlnpScale3(rDir1, majorR))

		for j := 0; j < minorSegs; j++ {
			b0 := 2 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2 * math.Pi * float64(j+1) / float64(minorSegs)

			n00 := mlnpNorm3(mlnpAdd3(mlnpScale3(rDir0, math.Cos(b0)), mlnpScale3(t, math.Sin(b0))))
			n01 := mlnpNorm3(mlnpAdd3(mlnpScale3(rDir0, math.Cos(b1)), mlnpScale3(t, math.Sin(b1))))
			n10 := mlnpNorm3(mlnpAdd3(mlnpScale3(rDir1, math.Cos(b0)), mlnpScale3(t, math.Sin(b0))))
			n11 := mlnpNorm3(mlnpAdd3(mlnpScale3(rDir1, math.Cos(b1)), mlnpScale3(t, math.Sin(b1))))

			p0 := mlnpAdd3(c0, mlnpScale3(n00, minorR))
			p1 := mlnpAdd3(c1, mlnpScale3(n10, minorR))
			p2 := mlnpAdd3(c1, mlnpScale3(n11, minorR))
			p3 := mlnpAdd3(c0, mlnpScale3(n01, minorR))

			u0, u1 := float64(i)/float64(majorSegs), float64(i+1)/float64(majorSegs)
			v0, v1 := float64(j)/float64(minorSegs), float64(j+1)/float64(minorSegs)

			base := uint32(len(s.positions))
			s.positions = append(s.positions,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			s.normals = append(s.normals,
				math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
				math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
				math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
				math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
			)
			s.uvs = append(s.uvs,
				math3d.Vec2{X: float32(u0), Y: float32(v0)},
				math3d.Vec2{X: float32(u1), Y: float32(v0)},
				math3d.Vec2{X: float32(u1), Y: float32(v1)},
				math3d.Vec2{X: float32(u0), Y: float32(v1)},
			)
			s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (s *mlnpSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(r)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(r+1)/float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		for i := 0; i < segs; i++ {
			th0 := 2 * math.Pi * float64(i) / float64(segs)
			th1 := 2 * math.Pi * float64(i+1) / float64(segs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			p0 := [3]float64{cx + rx*cp0*ct0, cy + ry*sp0, cz + rz*cp0*st0}
			p1 := [3]float64{cx + rx*cp0*ct1, cy + ry*sp0, cz + rz*cp0*st1}
			p2 := [3]float64{cx + rx*cp1*ct1, cy + ry*sp1, cz + rz*cp1*st1}
			p3 := [3]float64{cx + rx*cp1*ct0, cy + ry*sp1, cz + rz*cp1*st0}

			n0 := mlnpNorm3([3]float64{cp0 * ct0 / rx, sp0 / ry, cp0 * st0 / rz})
			n1 := mlnpNorm3([3]float64{cp0 * ct1 / rx, sp0 / ry, cp0 * st1 / rz})
			n2 := mlnpNorm3([3]float64{cp1 * ct1 / rx, sp1 / ry, cp1 * st1 / rz})
			n3 := mlnpNorm3([3]float64{cp1 * ct0 / rx, sp1 / ry, cp1 * st0 / rz})

			base := uint32(len(s.positions))
			s.positions = append(s.positions,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			s.normals = append(s.normals,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
				math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])},
			)
			s.uvs = append(s.uvs,
				math3d.Vec2{X: float32(u0), Y: float32(v0)},
				math3d.Vec2{X: float32(u1), Y: float32(v0)},
				math3d.Vec2{X: float32(u1), Y: float32(v1)},
				math3d.Vec2{X: float32(u0), Y: float32(v1)},
			)
			s.indices = append(s.indices, base, base+3, base+2, base, base+2, base+1)
		}
	}
}

// mlnpAddChain builds a vertical chain of interlocking oval links from yTop down to yBottom.
func mlnpAddChain(sub *mlnpSubmesh, cx, cz, yTop, yBottom, linkH, linkW, wireR float64, rng *mlnpRNG) {
	span := yTop - yBottom
	if span <= linkH*0.5 {
		return
	}
	step := linkH * 0.72
	count := int(math.Round(span / step))
	if count < 2 {
		count = 2
	}
	step = span / float64(count)
	for i := 0; i < count; i++ {
		yc := yTop - (float64(i)+0.5)*step
		// Alternate link plane 0° / 90° around Y, with subtle organic twist
		twist := float64(i%2) * math.Pi * 0.5
		if rng != nil {
			twist += rng.rangeFloat(-0.08, 0.08)
		}
		// Oval link approximated by 12-point closed loop tube
		const nSeg = 12
		pts := make([][3]float64, nSeg+1)
		rads := make([]float64, nSeg+1)
		inPlane := [3]float64{-math.Sin(twist), 0, math.Cos(twist)}
		for k := 0; k <= nSeg; k++ {
			ang := 2 * math.Pi * float64(k) / float64(nSeg)
			rx := linkW * 0.5 * math.Cos(ang)
			ry := linkH * 0.5 * math.Sin(ang)
			pts[k] = [3]float64{
				cx + inPlane[0]*rx,
				yc + ry,
				cz + inPlane[2]*rx,
			}
			rads[k] = wireR
		}
		sub.addTube(pts, rads, 6, false)
	}
}

// ============================================================================
// Style 1: Medieval Timber Crossroads Lantern Post
// ============================================================================

func mlnpBuildTimber(ms *mlnpMeshSet, opts mlnpOptions, rng *mlnpRNG) {
	// 1. Carved octagonal stone collar plinth (y = 0..0.46)
	ms.stone.addCylinder(0, 0.0, 0, 0.34, 0.31, 0.14, 8, true, true)
	ms.stone.addCylinder(0, 0.14, 0, 0.28, 0.24, 0.24, 8, false, true)
	ms.stone.addCylinder(0, 0.38, 0, 0.25, 0.18, 0.08, 8, false, true)

	// Hand-chiseled ring of cobble wedge blocks around base collar
	for i := 0; i < 8; i++ {
		ang := 2 * math.Pi * float64(i) / 8.0
		rad := 0.275 + rng.rangeFloat(-0.012, 0.012)
		bh := 0.19 + rng.rangeFloat(-0.025, 0.025)
		bw := 0.15 + rng.rangeFloat(-0.01, 0.01)
		bd := 0.11 + rng.rangeFloat(-0.01, 0.01)
		a := [3]float64{rad * math.Cos(ang), 0.0, rad * math.Sin(ang)}
		b := [3]float64{rad * math.Cos(ang), bh, rad * math.Sin(ang)}
		ms.stone.addOrientedBox(a, b, bw, bd)
	}

	// 2. Rough-hewn tapered oak vertical post (y = 0.05..3.06)
	const postSegs = 6
	postH := 3.06
	for k := 0; k < postSegs; k++ {
		t0 := float64(k) / float64(postSegs)
		t1 := float64(k+1) / float64(postSegs)
		y0 := 0.04 + (postH-0.04)*t0
		y1 := 0.04 + (postH-0.04)*t1
		// Slight taper from 0.185m square-chamfered beam to 0.145m
		w0 := 0.185 - 0.04*t0 + rng.rangeFloat(-0.004, 0.004)
		d0 := 0.185 - 0.04*t0 + rng.rangeFloat(-0.004, 0.004)
		cx := rng.rangeFloat(-0.004, 0.004) * t0
		cz := rng.rangeFloat(-0.004, 0.004) * t0
		ms.timber.addBox(cx, (y0+y1)*0.5, cz, w0, y1-y0+0.006, d0)
	}
	// Pyramidal chamfered timber top cap & iron weather plate
	ms.timber.addCylinder(0, postH, 0, 0.11, 0.03, 0.10, 4, false, true)
	ms.iron.addCylinder(0, postH+0.095, 0, 0.055, 0.012, 0.045, 4, true, true)
	ms.iron.addSphere(0, postH+0.145, 0, 0.022, 0.026, 0.022, 8, 6)

	// Forged wrought-iron strap bands & rivets around oak post
	for _, bandY := range []float64{0.52, 1.98, 2.66} {
		bw := 0.19 - 0.035*(bandY/postH)
		ms.iron.addBox(0, bandY, 0, bw+0.024, 0.048, bw+0.024)
		// Corner rivet heads
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.iron.addSphere(sx*(bw*0.5+0.015), bandY, sz*(bw*0.5+0.015), 0.012, 0.012, 0.012, 6, 4)
			}
		}
	}

	// 3. Mortised horizontal cross-arm (+X reach = 0.86m, pegged tail = -0.22m)
	armY := 2.74
	ms.timber.addBox(0.32, armY, 0, 1.08, 0.125, 0.115)
	// Chamfered arm end cap & wooden through-peg
	ms.timber.addBox(-0.20, armY, 0, 0.04, 0.16, 0.04)
	ms.iron.addBox(0.84, armY, 0, 0.04, 0.14, 0.13)
	// Hanging eye-bolt & iron hook at tip of arm
	hangX := 0.78
	ms.iron.addCylinder(hangX, armY-0.11, 0, 0.014, 0.014, 0.24, 8, true, true)
	ms.iron.addTorus([3]float64{hangX, armY - 0.125, 0}, [3]float64{0, 0, 1}, 0.032, 0.011, 12, 6)

	// 4. Angled oak knee-brace strut & forged iron brackets
	braceStart := [3]float64{0.07, 2.08, 0}
	braceEnd := [3]float64{0.62, armY - 0.05, 0}
	ms.timber.addOrientedBox(braceStart, braceEnd, 0.095, 0.095)
	// Iron L-strap bolts at brace joints
	ms.iron.addBox(0.10, 2.08, 0, 0.12, 0.045, 0.12)
	ms.iron.addBox(0.60, armY-0.05, 0, 0.10, 0.05, 0.12)

	// 5. Hanging wrought-iron chain from arm eye-bolt down to lantern bail
	chainTop := armY - 0.15
	chainBot := armY - 0.44
	mlnpAddChain(ms.iron, hangX, 0, chainTop, chainBot, 0.068, 0.038, 0.0085, rng)

	// 6. Hexagonal glass-and-iron candle lantern suspended at (hangX, chainBot)
	mlnpAddMedievalHexLantern(ms, hangX, chainBot, 0, opts.Lit)
}

func mlnpAddMedievalHexLantern(ms *mlnpMeshSet, cx, topY, cz float64, lit bool) {
	// Bail suspension ring
	ms.iron.addTorus([3]float64{cx, topY - 0.025, cz}, [3]float64{1, 0, 0}, 0.032, 0.009, 12, 6)

	// Vented chimney cap & sloped hexagonal hood
	roofPeak := topY - 0.05
	ms.iron.addCylinder(cx, roofPeak-0.06, cz, 0.055, 0.032, 0.06, 6, true, true)
	ms.copper.addCylinder(cx, roofPeak-0.19, cz, 0.195, 0.058, 0.135, 6, true, true)
	// Hexagonal iron eaves rim
	ms.iron.addCylinder(cx, roofPeak-0.215, cz, 0.205, 0.198, 0.03, 6, true, true)

	// Lantern cage body (y from cageBot to cageTop)
	cageTop := roofPeak - 0.215
	cageH := 0.34
	cageBot := cageTop - cageH
	rTop := 0.165
	rBot := 0.125

	// 6 vertical iron corner ribs & 6 translucent glass panes
	for i := 0; i < 6; i++ {
		a0 := 2 * math.Pi * float64(i) / 6.0
		a1 := 2 * math.Pi * float64(i+1) / 6.0
		b0 := [3]float64{cx + rBot*math.Cos(a0), cageBot, cz + rBot*math.Sin(a0)}
		t0 := [3]float64{cx + rTop*math.Cos(a0), cageTop, cz + rTop*math.Sin(a0)}
		ms.iron.addOrientedBox(b0, t0, 0.022, 0.022)

		// Mid-height decorative cross-mullion bar
		m0 := [3]float64{cx + (rBot+rTop)*0.5*math.Cos(a0), (cageBot + cageTop) * 0.5, cz + (rBot+rTop)*0.5*math.Sin(a0)}
		m1 := [3]float64{cx + (rBot+rTop)*0.5*math.Cos(a1), (cageBot + cageTop) * 0.5, cz + (rBot+rTop)*0.5*math.Sin(a1)}
		ms.iron.addOrientedBox(m0, m1, 0.012, 0.012)

		// Inset translucent glass pane
		gBot := rBot * 0.90
		gTop := rTop * 0.90
		gp0 := [3]float64{cx + gBot*math.Cos(a0), cageBot + 0.015, cz + gBot*math.Sin(a0)}
		gp1 := [3]float64{cx + gBot*math.Cos(a1), cageBot + 0.015, cz + gBot*math.Sin(a1)}
		gp2 := [3]float64{cx + gTop*math.Cos(a1), cageTop - 0.015, cz + gTop*math.Sin(a1)}
		gp3 := [3]float64{cx + gTop*math.Cos(a0), cageTop - 0.015, cz + gTop*math.Sin(a0)}
		n := mlnpNorm3(mlnpCross3(mlnpSub3(gp3, gp0), mlnpSub3(gp1, gp0)))
		ms.glass.addQuad(gp0, gp3, gp2, gp1, n, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	}

	// Bottom hexagonal iron pan & decorative underside drop finial
	ms.iron.addCylinder(cx, cageBot-0.032, cz, rBot*1.08, rBot*1.12, 0.035, 6, true, true)
	ms.iron.addCylinder(cx, cageBot-0.095, cz, 0.012, 0.045, 0.065, 6, true, true)
	ms.iron.addSphere(cx, cageBot-0.108, cz, 0.018, 0.022, 0.018, 8, 6)

	// Interior brass candle saucer, wax pillar, and sculpted teardrop flame
	ms.brass.addCylinder(cx, cageBot+0.005, cz, 0.065, 0.075, 0.02, 12, true, true)
	ms.ivory.addCylinder(cx, cageBot+0.022, cz, 0.034, 0.031, 0.125, 10, true, true)
	flameY := cageBot + 0.155
	flameH := 0.095
	if !lit {
		flameH = 0.042
	}
	flameProfile := [][2]float64{
		{0.004, flameY},
		{0.026, flameY + flameH*0.26},
		{0.024, flameY + flameH*0.54},
		{0.013, flameY + flameH*0.80},
		{0.002, flameY + flameH},
	}
	ms.glow.addLathe(cx, cz, flameProfile, 10, true, true)
}

// ============================================================================
// Style 2: Victorian Wrought-Iron Gaslight Streetlamp Post
// ============================================================================

func mlnpBuildVictorian(ms *mlnpMeshSet, opts mlnpOptions, rng *mlnpRNG) {
	// 1. Cobblestone granite plinth curb (y = 0..0.13)
	ms.stone.addCylinder(0, 0.0, 0, 0.30, 0.28, 0.13, 8, true, true)

	// 2. Moulded Victorian cast-iron pedestal base (y = 0.13..0.96)
	baseProfile := [][2]float64{
		{0.245, 0.13},
		{0.245, 0.20},
		{0.210, 0.24},
		{0.185, 0.28},
		{0.172, 0.56},
		{0.192, 0.60},
		{0.152, 0.65},
		{0.132, 0.80},
		{0.148, 0.84},
		{0.118, 0.90},
		{0.092, 0.96},
	}
	ms.iron.addLathe(0, 0, baseProfile, 8, true, true)

	// Subtle decorative vertical ribs on the octagonal cast-iron pedestal
	for i := 0; i < 8; i++ {
		ang := 2 * math.Pi * float64(i) / 8.0
		a := [3]float64{0.175 * math.Cos(ang), 0.27, 0.175 * math.Sin(ang)}
		b := [3]float64{0.165 * math.Cos(ang), 0.57, 0.165 * math.Sin(ang)}
		ms.iron.addOrientedBox(a, b, 0.022, 0.022)
	}

	// 3. Fluted cast-iron column shaft (y = 0.96..2.66)
	ms.iron.addFlutedColumn(0, 0.96, 0, 0.088, 0.056, 1.70, 12, 0.011, 10)
	// Mid-shaft moulded iron & brass trim rings
	ms.iron.addTorus([3]float64{0, 1.78, 0}, [3]float64{0, 1, 0}, 0.075, 0.016, 16, 8)
	ms.brass.addTorus([3]float64{0, 1.81, 0}, [3]float64{0, 1, 0}, 0.073, 0.008, 16, 6)

	// 4. Decorative ladder-rest crossbar & turned brass ball finials (y = 2.54)
	barY := 2.54
	barHalf := 0.34 + rng.rangeFloat(-0.01, 0.01)
	ms.iron.addOrientedBox([3]float64{-barHalf, barY, 0}, [3]float64{barHalf, barY, 0}, 0.026, 0.026)
	ms.iron.addCylinder(0, barY-0.04, 0, 0.082, 0.082, 0.08, 12, true, true)
	for _, side := range []float64{-1, 1} {
		ms.brass.addSphere(side*(barHalf+0.02), barY, 0, 0.028, 0.028, 0.028, 10, 8)
		ms.iron.addTorus([3]float64{side * (barHalf - 0.03), barY, 0}, [3]float64{1, 0, 0}, 0.022, 0.008, 10, 6)

		// S-curved wrought-iron scroll bracket below ladder rest
		const nScroll = 14
		pts := make([][3]float64, nScroll)
		rads := make([]float64, nScroll)
		p0 := [3]float64{side * 0.062, barY - 0.32, 0}
		p1 := [3]float64{side * 0.24, barY - 0.28, 0}
		p2 := [3]float64{side * 0.14, barY - 0.06, 0}
		p3 := [3]float64{side * (barHalf - 0.05), barY - 0.01, 0}
		for k := 0; k < nScroll; k++ {
			t := float64(k) / float64(nScroll-1)
			pts[k] = mlnpBezier3(p0, p1, p2, p3, t)
			rads[k] = 0.011 - 0.002*t
		}
		ms.iron.addTube(pts, rads, 8, true)
	}

	// 5. Corinthian-inspired capital & 6-arm frog lantern cradle (y = 2.66..2.88)
	capProfile := [][2]float64{
		{0.058, 2.66},
		{0.095, 2.71},
		{0.072, 2.75},
		{0.115, 2.82},
		{0.088, 2.86},
	}
	ms.iron.addLathe(0, 0, capProfile, 12, true, true)
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		a := [3]float64{0.06 * math.Cos(ang), 2.76, 0.06 * math.Sin(ang)}
		b := [3]float64{0.13 * math.Cos(ang), 2.88, 0.13 * math.Sin(ang)}
		ms.iron.addOrientedBox(a, b, 0.018, 0.018)
	}

	// 6. Hexagonal Victorian gaslight lantern cage (y = 2.88..3.32)
	cageBot := 2.88
	cageTop := 3.32
	rBot := 0.125
	rTop := 0.215
	ms.iron.addCylinder(0, cageBot-0.025, 0, rBot*0.98, rBot*1.06, 0.03, 6, true, true)
	ms.iron.addCylinder(0, cageTop-0.01, 0, rTop*1.04, rTop*1.08, 0.03, 6, true, true)

	for i := 0; i < 6; i++ {
		a0 := 2 * math.Pi * float64(i) / 6.0
		a1 := 2 * math.Pi * float64(i+1) / 6.0
		b0 := [3]float64{rBot * math.Cos(a0), cageBot, rBot * math.Sin(a0)}
		t0 := [3]float64{rTop * math.Cos(a0), cageTop, rTop * math.Sin(a0)}
		ms.iron.addOrientedBox(b0, t0, 0.019, 0.019)

		// Decorative horizontal brass glazing bar at upper third
		glazeT := 0.72
		rG := rBot + (rTop-rBot)*glazeT
		yG := cageBot + (cageTop-cageBot)*glazeT
		ms.brass.addOrientedBox(
			[3]float64{rG * math.Cos(a0), yG, rG * math.Sin(a0)},
			[3]float64{rG * math.Cos(a1), yG, rG * math.Sin(a1)},
			0.011, 0.011,
		)

		// Translucent glass pane
		gBot, gTop := rBot*0.91, rTop*0.91
		gp0 := [3]float64{gBot * math.Cos(a0), cageBot + 0.012, gBot * math.Sin(a0)}
		gp1 := [3]float64{gBot * math.Cos(a1), cageBot + 0.012, gBot * math.Sin(a1)}
		gp2 := [3]float64{gTop * math.Cos(a1), cageTop - 0.012, gTop * math.Sin(a1)}
		gp3 := [3]float64{gTop * math.Cos(a0), cageTop - 0.012, gTop * math.Sin(a0)}
		n := mlnpNorm3(mlnpCross3(mlnpSub3(gp3, gp0), mlnpSub3(gp1, gp0)))
		ms.glass.addQuad(gp0, gp3, gp2, gp1, n, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	}

	// 7. Tiered weathered-copper pagoda hood, vented cupola & brass spire finial (y = 3.32..3.68)
	ms.copper.addCylinder(0, cageTop+0.015, 0, rTop*1.16, rTop*0.62, 0.14, 6, true, true)
	ms.brass.addCylinder(0, cageTop+0.155, 0, rTop*0.64, rTop*0.58, 0.035, 6, true, true)
	ms.copper.addCylinder(0, cageTop+0.19, 0, rTop*0.54, 0.045, 0.095, 6, true, true)
	// Turned brass spire finial
	finialProfile := [][2]float64{
		{0.046, cageTop + 0.28},
		{0.036, cageTop + 0.305},
		{0.044, cageTop + 0.325},
		{0.018, cageTop + 0.365},
		{0.003, cageTop + 0.42},
	}
	ms.brass.addLathe(0, 0, finialProfile, 10, true, true)

	// 8. Interior brass gas riser pipe & glowing incandescent gas mantle
	ms.brass.addCylinder(0, cageBot+0.005, 0, 0.016, 0.014, 0.17, 10, true, true)
	ms.brass.addCylinder(0, cageBot+0.17, 0, 0.032, 0.028, 0.022, 10, true, true)
	mantleY := cageBot + 0.192
	mantleProfile := [][2]float64{
		{0.022, mantleY},
		{0.038, mantleY + 0.025},
		{0.036, mantleY + 0.082},
		{0.026, mantleY + 0.105},
		{0.004, mantleY + 0.118},
	}
	ms.glow.addLathe(0, 0, mantleProfile, 12, true, true)
}

// ============================================================================
// Style 3: Fantasy Elven Swept Silver-and-Ivory Twin-Arm Arch Post
// ============================================================================

func mlnpBuildElven(ms *mlnpMeshSet, opts mlnpOptions, rng *mlnpRNG) {
	// 1. Sculpted moonstone stepped base (y = 0..0.24)
	stoneProfile := [][2]float64{
		{0.31, 0.0},
		{0.30, 0.07},
		{0.25, 0.11},
		{0.23, 0.18},
		{0.17, 0.24},
	}
	ms.stone.addLathe(0, 0, stoneProfile, 12, true, true)

	// 6 sweeping burnished-silver root buttress petals embracing the base
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		c, s := math.Cos(ang), math.Sin(ang)
		const nPts = 10
		pts := make([][3]float64, nPts)
		rads := make([]float64, nPts)
		p0 := [3]float64{0.26 * c, 0.07, 0.26 * s}
		p1 := [3]float64{0.21 * c, 0.24, 0.21 * s}
		p2 := [3]float64{0.10 * c, 0.36, 0.10 * s}
		p3 := [3]float64{0.072 * c, 0.62, 0.072 * s}
		for k := 0; k < nPts; k++ {
			t := float64(k) / float64(nPts-1)
			pts[k] = mlnpBezier3(p0, p1, p2, p3, t)
			rads[k] = 0.022*(1-0.55*t) + 0.004
		}
		ms.silver.addTube(pts, rads, 8, true)
	}

	// 2. Slender gracefully waisted ivory column (y = 0.22..2.62)
	colProfile := [][2]float64{
		{0.115, 0.22},
		{0.088, 0.55},
		{0.068, 1.25},
		{0.058, 1.95},
		{0.066, 2.42},
		{0.088, 2.62},
	}
	ms.ivory.addLathe(0, 0, colProfile, 14, true, true)

	// 3 spiralling burnished-silver vine ribbons twining around the ivory column
	twistOffset := rng.rangeFloat(0, 2*math.Pi/3.0)
	for vIdx := 0; vIdx < 3; vIdx++ {
		baseAng := twistOffset + 2*math.Pi*float64(vIdx)/3.0
		const nVine = 28
		pts := make([][3]float64, nVine)
		rads := make([]float64, nVine)
		for k := 0; k < nVine; k++ {
			t := float64(k) / float64(nVine-1)
			y := 0.36 + 2.22*t
			ang := baseAng + 2.5*math.Pi*t
			// Hug the waisted ivory shaft radius
			colR := 0.095*(1-t) + 0.062*t - 0.018*math.Sin(math.Pi*t)
			pts[k] = [3]float64{(colR + 0.012) * math.Cos(ang), y, (colR + 0.012) * math.Sin(ang)}
			rads[k] = 0.011 * (0.7 + 0.3*math.Sin(math.Pi*t))
		}
		ms.silver.addTube(pts, rads, 6, true)
	}

	// Sculpted silver floral collar rings
	ms.silver.addTorus([3]float64{0, 1.38, 0}, [3]float64{0, 1, 0}, 0.072, 0.013, 16, 8)
	ms.silver.addTorus([3]float64{0, 2.56, 0}, [3]float64{0, 1, 0}, 0.088, 0.018, 16, 8)

	// 3. Central silver spire crest rising between the twin arches (y = 2.60..3.76)
	crestProfile := [][2]float64{
		{0.065, 2.60},
		{0.032, 2.86},
		{0.042, 3.04},
		{0.018, 3.38},
		{0.003, 3.76},
	}
	ms.silver.addLathe(0, 0, crestProfile, 12, true, true)
	ms.ivory.addSphere(0, 3.04, 0, 0.048, 0.062, 0.048, 12, 8)

	// 4. Swept twin-arm silver-and-ivory arches reaching ±X and suspending dual fairy lanterns
	for _, side := range []float64{-1, 1} {
		// Primary swept ivory arch beam
		const nArm = 20
		armPts := make([][3]float64, nArm)
		armRads := make([]float64, nArm)
		p0 := [3]float64{side * 0.04, 2.54, 0}
		p1 := [3]float64{side * 0.22, 3.38, 0}
		p2 := [3]float64{side * 0.72, 3.62, 0}
		p3 := [3]float64{side * 0.62, 3.22, 0}
		for k := 0; k < nArm; k++ {
			t := float64(k) / float64(nArm-1)
			armPts[k] = mlnpBezier3(p0, p1, p2, p3, t)
			armRads[k] = 0.034*(1-0.55*t) + 0.009
		}
		ms.ivory.addTube(armPts, armRads, 10, true)

		// Outer burnished-silver crest rib tracing the top of each arch
		ribPts := make([][3]float64, nArm)
		ribRads := make([]float64, nArm)
		for k := 0; k < nArm; k++ {
			t := float64(k) / float64(nArm-1)
			q := mlnpBezier3(
				[3]float64{side * 0.05, 2.62, 0},
				[3]float64{side * 0.24, 3.48, 0},
				[3]float64{side * 0.78, 3.68, 0},
				[3]float64{side * 0.62, 3.20, 0},
				t,
			)
			ribPts[k] = q
			ribRads[k] = 0.012 * (1.1 - 0.35*t)
		}
		ms.silver.addTube(ribPts, ribRads, 8, true)

		// Inner filigree scroll strut connecting column to underside of arch
		const nFil = 14
		filPts := make([][3]float64, nFil)
		filRads := make([]float64, nFil)
		for k := 0; k < nFil; k++ {
			t := float64(k) / float64(nFil-1)
			filPts[k] = mlnpBezier3(
				[3]float64{side * 0.06, 2.26, 0},
				[3]float64{side * 0.34, 2.48, 0},
				[3]float64{side * 0.22, 2.98, 0},
				[3]float64{side * 0.44, 3.24, 0},
				t,
			)
			filRads[k] = 0.010 - 0.002*t
		}
		ms.silver.addTube(filPts, filRads, 6, true)

		// Hanging silver ring, short chain & teardrop crystal-and-filigree fairy lantern
		hangX := side * 0.62
		hookY := 3.20
		ms.silver.addTorus([3]float64{hangX, hookY - 0.02, 0}, [3]float64{0, 0, 1}, 0.024, 0.007, 10, 6)
		chainBot := hookY - 0.22
		mlnpAddChain(ms.silver, hangX, 0, hookY-0.04, chainBot, 0.052, 0.028, 0.0065, rng)
		mlnpAddElvenFairyLantern(ms, hangX, chainBot, 0, opts.Lit)
	}
}

func mlnpAddElvenFairyLantern(ms *mlnpMeshSet, cx, topY, cz float64, lit bool) {
	// Fluted silver lotus-bud cap
	capProfile := [][2]float64{
		{0.016, topY},
		{0.036, topY - 0.035},
		{0.072, topY - 0.085},
		{0.082, topY - 0.115},
		{0.052, topY - 0.125},
	}
	ms.silver.addLathe(cx, cz, capProfile, 12, true, true)

	// 6 curved silver petal-filigree ribs bowing gracefully around the teardrop crystal
	bodyTop := topY - 0.105
	bodyBot := topY - 0.46
	midY := (bodyTop + bodyBot) * 0.5
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		c, s := math.Cos(ang), math.Sin(ang)
		const nRib = 12
		pts := make([][3]float64, nRib)
		rads := make([]float64, nRib)
		for k := 0; k < nRib; k++ {
			t := float64(k) / float64(nRib-1)
			y := bodyTop + (bodyBot-bodyTop)*t
			// Teardrop swell: fuller in upper-middle, tapering to delicate point below
			r := 0.022 + 0.115*math.Sin(math.Pi*t)*math.Pow(1.0-0.35*t, 0.7)
			pts[k] = [3]float64{cx + r*c, y, cz + r*s}
			rads[k] = 0.0085 * (0.65 + 0.35*math.Sin(math.Pi*t))
		}
		ms.silver.addTube(pts, rads, 6, true)
	}
	// Delicate equatorial silver filigree collar
	ms.silver.addTorus([3]float64{cx, midY + 0.02, cz}, [3]float64{0, 1, 0}, 0.116, 0.007, 18, 6)

	// Translucent faceted teardrop glass/crystal aura shell
	shellProfile := [][2]float64{
		{0.015, bodyTop - 0.01},
		{0.088, bodyTop - 0.08},
		{0.102, midY + 0.02},
		{0.072, bodyBot + 0.10},
		{0.012, bodyBot + 0.015},
	}
	ms.glass.addLathe(cx, cz, shellProfile, 6, true, true)

	// Inner faceted glowing fairy crystal core (elven cyan-aqua when lit)
	coreScale := 1.0
	if !lit {
		coreScale = 0.88
	}
	coreProfile := [][2]float64{
		{0.004, bodyTop - 0.045},
		{0.056 * coreScale, midY + 0.03},
		{0.044 * coreScale, midY - 0.055},
		{0.004, bodyBot + 0.055},
	}
	ms.glow.addLathe(cx, cz, coreProfile, 6, true, true)

	// Lower silver dewdrop finial pendant
	pendantProfile := [][2]float64{
		{0.036, bodyBot + 0.01},
		{0.024, bodyBot - 0.04},
		{0.014, bodyBot - 0.095},
		{0.003, bodyBot - 0.145},
	}
	ms.silver.addLathe(cx, cz, pendantProfile, 10, true, true)
}

// ============================================================================
// Scene Assembly, Scaling, Grounding, and GLB Export
// ============================================================================

func mlnpDefaultStyleHeight(style string) float64 {
	switch style {
	case "victorian":
		return 3.6
	case "elven":
		return 3.8
	default:
		return 3.2
	}
}

func mlnpBuild(opts mlnpOptions) (*scenemodel.Built, mlnpReport, error) {
	ms := mlnpNewMeshSet()
	rng := mlnpNewRNG(opts.Seed)

	switch opts.Style {
	case "timber":
		mlnpBuildTimber(ms, opts, rng)
	case "victorian":
		mlnpBuildVictorian(ms, opts, rng)
	case "elven":
		mlnpBuildElven(ms, opts, rng)
	default:
		return nil, mlnpReport{}, fmt.Errorf("gen mesh lanternpost: unknown style %q", opts.Style)
	}

	subs := ms.allSubmeshes()

	// Measure natural bounding box
	natMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	natMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < natMin[0] {
				natMin[0] = x
			}
			if y < natMin[1] {
				natMin[1] = y
			}
			if z < natMin[2] {
				natMin[2] = z
			}
			if x > natMax[0] {
				natMax[0] = x
			}
			if y > natMax[1] {
				natMax[1] = y
			}
			if z > natMax[2] {
				natMax[2] = z
			}
		}
	}

	natW := math.Max(natMax[0]-natMin[0], 1e-6)
	natH := math.Max(natMax[1]-natMin[1], 1e-6)
	natD := math.Max(natMax[2]-natMin[2], 1e-6)

	targetH := opts.Height
	if targetH <= 0 {
		targetH = mlnpDefaultStyleHeight(opts.Style)
	}
	scaleY := targetH / natH
	scaleX := scaleY
	scaleZ := scaleY
	if opts.Width > 0 {
		scaleX = opts.Width / natW
	}
	if opts.Depth > 0 {
		scaleZ = opts.Depth / natD
	}

	// Apply scaling (transforming normals by inverse transpose) and ground onto Y = 0
	minY := math.Inf(1)
	invSX, invSY, invSZ := 1.0/scaleX, 1.0/scaleY, 1.0/scaleZ
	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			p.X = float32(float64(p.X) * scaleX)
			p.Y = float32(float64(p.Y) * scaleY)
			p.Z = float32(float64(p.Z) * scaleZ)
			sub.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := sub.normals[i]
			nv := mlnpNorm3([3]float64{float64(n.X) * invSX, float64(n.Y) * invSY, float64(n.Z) * invSZ})
			sub.normals[i] = math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sub := range subs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	// Build PBR material set
	glassColor := math3d.Vec4{X: 0.84, Y: 0.89, Z: 0.92, W: 0.28}
	if opts.Lit {
		switch opts.Style {
		case "timber":
			glassColor = math3d.Vec4{X: 0.96, Y: 0.88, Z: 0.72, W: 0.34}
		case "victorian":
			glassColor = math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.84, W: 0.32}
		case "elven":
			glassColor = math3d.Vec4{X: 0.76, Y: 0.95, Z: 0.98, W: 0.30}
		}
	}

	glowMat := scenemodel.Material{
		Name:      "lanternpost_flame_glow",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.62, W: 1.0},
		Roughness: 0.45,
		Metallic:  0.0,
	}
	switch opts.Style {
	case "timber":
		glowMat.Name = "lanternpost_flame_glow"
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.34, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 2.8, Y: 1.55, Z: 0.38}
			glowMat.Roughness = 0.15
		}
	case "victorian":
		glowMat.Name = "lanternpost_gas_mantle"
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.93, Z: 0.74, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 2.9, Y: 2.25, Z: 1.15}
			glowMat.Roughness = 0.18
		} else {
			glowMat.BaseColor = math3d.Vec4{X: 0.76, Y: 0.74, Z: 0.68, W: 1.0}
		}
	case "elven":
		glowMat.Name = "lanternpost_elven_glow"
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 0.58, Y: 0.96, Z: 1.0, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 0.75, Y: 2.35, Z: 2.75}
			glowMat.Roughness = 0.12
			glowMat.Metallic = 0.05
		} else {
			glowMat.BaseColor = math3d.Vec4{X: 0.62, Y: 0.74, Z: 0.78, W: 1.0}
			glowMat.Roughness = 0.25
		}
	}

	type mlnpEntry struct {
		sub *mlnpSubmesh
		mat scenemodel.Material
	}
	entries := []mlnpEntry{
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "lanternpost_oak_timber",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.19, Z: 0.12, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.stone,
			mat: scenemodel.Material{
				Name:      "lanternpost_carved_stone",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.42, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.iron,
			mat: scenemodel.Material{
				Name:      "lanternpost_wrought_iron",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.86,
			},
		},
		{
			sub: ms.copper,
			mat: scenemodel.Material{
				Name:      "lanternpost_weathered_copper",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.49, Z: 0.42, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.74,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "lanternpost_aged_brass",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.58, Z: 0.28, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.ivory,
			mat: scenemodel.Material{
				Name:      "lanternpost_elven_ivory",
				BaseColor: math3d.Vec4{X: 0.89, Y: 0.87, Z: 0.81, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.06,
			},
		},
		{
			sub: ms.silver,
			mat: scenemodel.Material{
				Name:      "lanternpost_elven_silver",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.88, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.94,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:        "lanternpost_glass_pane",
				BaseColor:   glassColor,
				Roughness:   0.10,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.glow,
			mat: glowMat,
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
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lanternpost")
	if err := root.AddChild(node); err != nil {
		return nil, mlnpReport{}, fmt.Errorf("gen mesh lanternpost: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lanternpost": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lanternpost",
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

	rep := mlnpReport{
		Style:       opts.Style,
		Height:      mlnpCleanFloat(bMax[1] - bMin[1]),
		Width:       mlnpCleanFloat(bMax[0] - bMin[0]),
		Depth:       mlnpCleanFloat(bMax[2] - bMin[2]),
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mlnpCleanVec3(bMin),
		BoundsMax:   mlnpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlnpWriteGLB(outPath string, opts mlnpOptions) (mlnpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlnpReport{}, errors.New("gen mesh lanternpost: output path is required")
	}
	built, rep, err := mlnpBuild(opts)
	if err != nil {
		return mlnpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlnpReport{}, fmt.Errorf("gen mesh lanternpost: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlnpReport{}, fmt.Errorf("gen mesh lanternpost: mkdir: %w", err)
	}
	if err := mlnpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlnpReport{}, fmt.Errorf("gen mesh lanternpost: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlnpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlanternpost-*.tmp")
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
