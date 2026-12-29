package meshj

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
	mjkxpStyleClassic = "classic"
	mjkxpStyleDiner   = "diner"
	mjkxpStyleCyber   = "cyber"

	mjkxpMatWalnut    = "walnut"
	mjkxpMatCherry    = "cherry"
	mjkxpMatTurquoise = "turquoise"
	mjkxpMatChrome    = "chrome"
	mjkxpMatObsidian  = "obsidian"

	mjkxpDefaultWidth  = 0.0
	mjkxpDefaultDepth  = 0.0
	mjkxpDefaultHeight = 0.0
	mjkxpDefaultLit    = true
	mjkxpDefaultSeed   = int64(1)
)

type mjkxpOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mjkxpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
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

type mjkxpResult struct {
	clikit.Result
	mjkxpReport
}

func mjkxpDefaultMaterialForStyle(style string) string {
	switch style {
	case mjkxpStyleDiner:
		return mjkxpMatTurquoise
	case mjkxpStyleCyber:
		return mjkxpMatObsidian
	default:
		return mjkxpMatWalnut
	}
}

func mjkxpValidStyle(s string) bool {
	switch s {
	case mjkxpStyleClassic, mjkxpStyleDiner, mjkxpStyleCyber:
		return true
	default:
		return false
	}
}

func mjkxpValidMaterial(m string) bool {
	switch m {
	case mjkxpMatWalnut, mjkxpMatCherry, mjkxpMatTurquoise, mjkxpMatChrome, mjkxpMatObsidian:
		return true
	default:
		return false
	}
}

// mjkxpPresets maps the -style values of gen mesh jukebox that build the 1950s arched bubble-tube, 1970s diner vinyl and cyberpunk holographic wall-mount jukeboxes kiln gen mesh jukeboxprop made, before it was merged into jukebox, to that builder's own style names.
var mjkxpPresets = map[string]string{"classic": mjkxpStyleClassic, "diner": mjkxpStyleDiner, "holographic": mjkxpStyleCyber}

// mjkxpOnly are the flags that only those presets read.
var mjkxpOnly = []string{"material", "lit"}

// mjkxpFlags are those presets' own flags.
type mjkxpFlags struct {
	material string
	lit      bool
}

func (f *mjkxpFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", "", "with -style classic, diner or holographic, cabinet `material` preset: walnut, cherry, turquoise, chrome, or obsidian (empty uses style default)")
	fs.BoolVar(&f.lit, "lit", mjkxpDefaultLit, "with -style classic, diner or holographic, illuminate rainbow/neon pilasters, bubble-tube trim, and backlit song-title strip")
}

// mjkxpArgs are the jukebox flags those presets read besides their own.
type mjkxpArgs struct {
	preset string
	width  float64
	depth  float64
	height float64
	seed   int64
	out    string
	asJSON bool
	flags  mjkxpFlags
}

// mjkxpRun builds -style classic, diner or holographic with that builder's own defaults for the flags left unset: the style's own size and material, -lit and -seed 1.
func mjkxpRun(a *clikit.IO, set map[string]bool, v mjkxpArgs) error {
	for _, name := range []string{"buttons", "records", "segments", "wood-color", "chrome-color", "grille-color", "neon-a-color", "neon-b-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	style := mjkxpPresets[v.preset]
	width, depth, height := mjkxpDefaultWidth, mjkxpDefaultDepth, mjkxpDefaultHeight
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	seed := mjkxpDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	material := strings.ToLower(strings.TrimSpace(v.flags.material))
	if material == "" {
		material = mjkxpDefaultMaterialForStyle(style)
	} else if !mjkxpValidMaterial(material) {
		return clikit.Usagef("-material must be walnut, cherry, turquoise, chrome, or obsidian, got %q", material)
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

	opts := mjkxpOptions{
		Style:    style,
		Material: material,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Lit:      v.flags.lit,
		Seed:     seed,
	}

	rep, err := mjkxpWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mjkxpResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshjukebox"},
		mjkxpReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Width, rep.Height, rep.Depth, rep.Lit,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mjkxpRNG struct {
	state uint64
}

func mjkxpNewRNG(seed int64) *mjkxpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjkxpRNG{state: s}
}

func (r *mjkxpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mjkxpRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mjkxpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Vector & Math Helpers
// ============================================================================

func mjkxpAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mjkxpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mjkxpScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mjkxpDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mjkxpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mjkxpLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mjkxpNorm3(a [3]float64) [3]float64 {
	l := mjkxpLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mjkxpBasisFromDir(dir [3]float64) ([3]float64, [3]float64, [3]float64) {
	t := mjkxpNorm3(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mjkxpDot3(t, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mjkxpNorm3(mjkxpCross3(ref, t))
	v := mjkxpNorm3(mjkxpCross3(t, u))
	return t, u, v
}

func mjkxpCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mjkxpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mjkxpCleanFloat(v[0]), mjkxpCleanFloat(v[1]), mjkxpCleanFloat(v[2])}
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type mjkxpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mjkxpMeshSet struct {
	cabinet        *mjkxpSubmesh
	trimChrome     *mjkxpSubmesh
	grilleCloth    *mjkxpSubmesh
	darkMetal      *mjkxpSubmesh
	glass          *mjkxpSubmesh
	vinyl          *mjkxpSubmesh
	recordLabel    *mjkxpSubmesh
	keys           *mjkxpSubmesh
	neonWarm       *mjkxpSubmesh
	neonCool       *mjkxpSubmesh
	titleBacklight *mjkxpSubmesh
}

func mjkxpNewMeshSet() *mjkxpMeshSet {
	return &mjkxpMeshSet{
		cabinet:        &mjkxpSubmesh{},
		trimChrome:     &mjkxpSubmesh{},
		grilleCloth:    &mjkxpSubmesh{},
		darkMetal:      &mjkxpSubmesh{},
		glass:          &mjkxpSubmesh{},
		vinyl:          &mjkxpSubmesh{},
		recordLabel:    &mjkxpSubmesh{},
		keys:           &mjkxpSubmesh{},
		neonWarm:       &mjkxpSubmesh{},
		neonCool:       &mjkxpSubmesh{},
		titleBacklight: &mjkxpSubmesh{},
	}
}

func (ms *mjkxpMeshSet) allSubmeshes() []*mjkxpSubmesh {
	return []*mjkxpSubmesh{
		ms.cabinet, ms.trimChrome, ms.grilleCloth, ms.darkMetal,
		ms.glass, ms.vinyl, ms.recordLabel, ms.keys,
		ms.neonWarm, ms.neonCool, ms.titleBacklight,
	}
}

func (s *mjkxpSubmesh) addTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	nv := mjkxpNorm3(n)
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

func (s *mjkxpSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := mjkxpNorm3(n)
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

func (s *mjkxpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

func (s *mjkxpSubmesh) addOrientedBox(c, ax, ay, az [3]float64, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	rx := mjkxpNorm3(ax)
	ry := mjkxpNorm3(ay)
	rz := mjkxpNorm3(az)
	hx := mjkxpScale3(rx, sx*0.5)
	hy := mjkxpScale3(ry, sy*0.5)
	hz := mjkxpScale3(rz, sz*0.5)

	pt := func(ix, iy, iz float64) [3]float64 {
		return [3]float64{
			c[0] + hx[0]*ix + hy[0]*iy + hz[0]*iz,
			c[1] + hx[1]*ix + hy[1]*iy + hz[1]*iz,
			c[2] + hx[2]*ix + hy[2]*iy + hz[2]*iz,
		}
	}

	// +Y top
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ry,
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mjkxpScale3(ry, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), rz,
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mjkxpScale3(rz, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), rx,
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mjkxpScale3(rx, -1),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

func (s *mjkxpSubmesh) addTiltedBoxX(cx, cy, cz, sx, sy, sz, tiltXRad float64) {
	c, sn := math.Cos(tiltXRad), math.Sin(tiltXRad)
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, c, sn}
	az := [3]float64{0, -sn, c}
	s.addOrientedBox([3]float64{cx, cy, cz}, ax, ay, az, sx, sy, sz)
}

func (s *mjkxpSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mjkxpSub3(p1, p0)
	length := mjkxpLen3(axis)
	if length < 1e-6 {
		return
	}
	t, u, v := mjkxpBasisFromDir(axis)
	slope := (r0 - r1) / length

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mjkxpAdd3(mjkxpScale3(u, ca), mjkxpScale3(v, sa))
		n := mjkxpNorm3(mjkxpAdd3(radial, mjkxpScale3(t, slope)))
		n32 := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

		q0 := mjkxpAdd3(p0, mjkxpScale3(radial, r0))
		q1 := mjkxpAdd3(p1, mjkxpScale3(radial, r1))
		uCoord := float32(i) / float32(segs)

		s.positions = append(s.positions,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
		)
		s.normals = append(s.normals, n32, n32)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}

	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		negT := mjkxpScale3(t, -1)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			rA := mjkxpAdd3(mjkxpScale3(u, math.Cos(a0)*r0), mjkxpScale3(v, math.Sin(a0)*r0))
			rB := mjkxpAdd3(mjkxpScale3(u, math.Cos(a1)*r0), mjkxpScale3(v, math.Sin(a1)*r0))
			s.addTri(p0, mjkxpAdd3(p0, rB), mjkxpAdd3(p0, rA), negT,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			rA := mjkxpAdd3(mjkxpScale3(u, math.Cos(a0)*r1), mjkxpScale3(v, math.Sin(a0)*r1))
			rB := mjkxpAdd3(mjkxpScale3(u, math.Cos(a1)*r1), mjkxpScale3(v, math.Sin(a1)*r1))
			s.addTri(p1, mjkxpAdd3(p1, rA), mjkxpAdd3(p1, rB), t,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

func (s *mjkxpSubmesh) addSphere(center [3]float64, r float64, rings, segs int) {
	if r <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(s.positions))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := 2 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(center[0] + r*nx),
				Y: float32(center[1] + r*ny),
				Z: float32(center[2] + r*nz),
			})
			s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := a + 1
			d := b + 1
			s.indices = append(s.indices, a, d, b, a, c, d)
		}
	}
}

func (s *mjkxpSubmesh) addTube(pts [][3]float64, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = mjkxpNorm3(mjkxpSub3(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = mjkxpNorm3(mjkxpSub3(pts[nPts-1], pts[nPts-2]))
		} else {
			d0 := mjkxpNorm3(mjkxpSub3(pts[i], pts[i-1]))
			d1 := mjkxpNorm3(mjkxpSub3(pts[i+1], pts[i]))
			sum := mjkxpAdd3(d0, d1)
			if mjkxpLen3(sum) < 1e-6 {
				tangents[i] = d1
			} else {
				tangents[i] = mjkxpNorm3(sum)
			}
		}
	}

	us := make([][3]float64, nPts)
	vs := make([][3]float64, nPts)
	_, us[0], vs[0] = mjkxpBasisFromDir(tangents[0])
	for i := 1; i < nPts; i++ {
		tCur := tangents[i]
		uPrev := us[i-1]
		proj := mjkxpSub3(uPrev, mjkxpScale3(tCur, mjkxpDot3(uPrev, tCur)))
		if mjkxpLen3(proj) < 1e-5 {
			_, us[i], vs[i] = mjkxpBasisFromDir(tCur)
		} else {
			us[i] = mjkxpNorm3(proj)
			vs[i] = mjkxpNorm3(mjkxpCross3(tCur, us[i]))
		}
	}

	base := uint32(len(s.positions))
	vAccum := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			vAccum += mjkxpLen3(mjkxpSub3(pts[i], pts[i-1]))
		}
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mjkxpAdd3(mjkxpScale3(us[i], ca), mjkxpScale3(vs[i], sa))
			p := mjkxpAdd3(pts[i], mjkxpScale3(n, r))
			s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(j) / float32(segs), Y: float32(vAccum)})
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < nPts-1; i++ {
		row0 := base + uint32(i)*stride
		row1 := base + uint32(i+1)*stride
		for j := 0; j < segs; j++ {
			a := row0 + uint32(j)
			b := row1 + uint32(j)
			c := row0 + uint32(j+1)
			d := row1 + uint32(j+1)
			s.indices = append(s.indices, a, c, d, a, d, b)
		}
	}

	if capEnds {
		negT := mjkxpScale3(tangents[0], -1)
		for j := 0; j < segs; j++ {
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(j+1) / float64(segs)
			pA := mjkxpAdd3(pts[0], mjkxpAdd3(mjkxpScale3(us[0], math.Cos(a0)*r), mjkxpScale3(vs[0], math.Sin(a0)*r)))
			pB := mjkxpAdd3(pts[0], mjkxpAdd3(mjkxpScale3(us[0], math.Cos(a1)*r), mjkxpScale3(vs[0], math.Sin(a1)*r)))
			s.addTri(pts[0], pB, pA, negT, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
		last := nPts - 1
		for j := 0; j < segs; j++ {
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(j+1) / float64(segs)
			pA := mjkxpAdd3(pts[last], mjkxpAdd3(mjkxpScale3(us[last], math.Cos(a0)*r), mjkxpScale3(vs[last], math.Sin(a0)*r)))
			pB := mjkxpAdd3(pts[last], mjkxpAdd3(mjkxpScale3(us[last], math.Cos(a1)*r), mjkxpScale3(vs[last], math.Sin(a1)*r)))
			s.addTri(pts[last], pA, pB, tangents[last], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

// addArchBand builds an extruded semi-circular arch band between inner radius rIn and outer radius rOut
// centered at (0, yBase) spanning from zBack to zFront.
func (s *mjkxpSubmesh) addArchBand(yBase, rIn, rOut, zBack, zFront float64, segs int) {
	if segs < 6 || rOut <= rIn+1e-5 || zFront <= zBack+1e-5 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Right-to-left along arch (a=0 is +X, a=pi is -X)
		out0F := [3]float64{c0 * rOut, yBase + s0*rOut, zFront}
		out1F := [3]float64{c1 * rOut, yBase + s1*rOut, zFront}
		in0F := [3]float64{c0 * rIn, yBase + s0*rIn, zFront}
		in1F := [3]float64{c1 * rIn, yBase + s1*rIn, zFront}

		out0B := [3]float64{c0 * rOut, yBase + s0*rOut, zBack}
		out1B := [3]float64{c1 * rOut, yBase + s1*rOut, zBack}
		in0B := [3]float64{c0 * rIn, yBase + s0*rIn, zBack}
		in1B := [3]float64{c1 * rIn, yBase + s1*rIn, zBack}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		depth := zFront - zBack

		// Front face (+Z)
		s.addQuad(in0F, out0F, out1F, in1F, [3]float64{0, 0, 1},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back face (-Z)
		s.addQuad(out0B, in0B, in1B, out1B, [3]float64{0, 0, -1},
			[2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})

		// Outer rim
		nOut := mjkxpNorm3([3]float64{(c0 + c1) * 0.5, (s0 + s1) * 0.5, 0})
		s.addQuad(out0B, out1B, out1F, out0F, nOut,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, depth}, [2]float64{u0, depth})

		// Inner rim
		nIn := mjkxpScale3(nOut, -1)
		s.addQuad(in0F, in1F, in1B, in0B, nIn,
			[2]float64{u0, depth}, [2]float64{u1, depth}, [2]float64{u1, 0}, [2]float64{u0, 0})
	}
	// End caps at yBase (right +X and left -X)
	s.addQuad(
		[3]float64{rIn, yBase, zFront}, [3]float64{rIn, yBase, zBack},
		[3]float64{rOut, yBase, zBack}, [3]float64{rOut, yBase, zFront},
		[3]float64{0, -1, 0},
		[2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1},
	)
	s.addQuad(
		[3]float64{-rOut, yBase, zFront}, [3]float64{-rOut, yBase, zBack},
		[3]float64{-rIn, yBase, zBack}, [3]float64{-rIn, yBase, zFront},
		[3]float64{0, -1, 0},
		[2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1},
	)
}

// addArchDisk builds a filled semi-circular arch slab of radius r centered at (0, yBase) spanning zBack..zFront.
func (s *mjkxpSubmesh) addArchDisk(yBase, r, zBack, zFront float64, segs int) {
	if segs < 6 || r <= 1e-5 || zFront <= zBack+1e-5 {
		return
	}
	cF := [3]float64{0, yBase, zFront}
	cB := [3]float64{0, yBase, zBack}
	depth := zFront - zBack
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0F := [3]float64{c0 * r, yBase + s0*r, zFront}
		p1F := [3]float64{c1 * r, yBase + s1*r, zFront}
		p0B := [3]float64{c0 * r, yBase + s0*r, zBack}
		p1B := [3]float64{c1 * r, yBase + s1*r, zBack}

		s.addTri(cF, p0F, p1F, [3]float64{0, 0, 1},
			[2]float64{0.5, 0}, [2]float64{0.5 + 0.5*c0, s0}, [2]float64{0.5 + 0.5*c1, s1})
		s.addTri(cB, p1B, p0B, [3]float64{0, 0, -1},
			[2]float64{0.5, 0}, [2]float64{0.5 + 0.5*c1, s1}, [2]float64{0.5 + 0.5*c0, s0})

		nOut := mjkxpNorm3([3]float64{(c0 + c1) * 0.5, (s0 + s1) * 0.5, 0})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(p0B, p1B, p1F, p0F, nOut,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, depth}, [2]float64{u0, depth})
	}
	s.addQuad(
		[3]float64{-r, yBase, zFront}, [3]float64{-r, yBase, zBack},
		[3]float64{r, yBase, zBack}, [3]float64{r, yBase, zFront},
		[3]float64{0, -1, 0},
		[2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1},
	)
}

// ============================================================================
// Shared Jukebox Sub-Assembly Helpers
// ============================================================================

// mjkxpAddVinylDisc adds a glossy black vinyl record with a colored center label and chrome spindle hole.
func mjkxpAddVinylDisc(ms *mjkxpMeshSet, center, axis [3]float64, radius, thickness float64, segs int) {
	ax := mjkxpNorm3(axis)
	half := mjkxpScale3(ax, thickness*0.5)
	p0 := mjkxpSub3(center, half)
	p1 := mjkxpAdd3(center, half)
	ms.vinyl.addCylinder(p0, p1, radius, radius, segs, true, true)

	// Raised center paper label on both faces
	lblHalf := mjkxpScale3(ax, thickness*0.5+0.0012)
	lp0 := mjkxpSub3(center, lblHalf)
	lp1 := mjkxpAdd3(center, lblHalf)
	ms.recordLabel.addCylinder(lp0, lp1, radius*0.36, radius*0.36, segs, true, true)

	// Center spindle cap
	spHalf := mjkxpScale3(ax, thickness*0.5+0.0024)
	ms.trimChrome.addCylinder(mjkxpSub3(center, spHalf), mjkxpAdd3(center, spHalf), radius*0.075, radius*0.075, 10, true, true)
}

// mjkxpAddTonearm adds an articulated chrome tonearm with gimbal pivot, S-curved arm, counterweight, and cartridge headshell.
func mjkxpAddTonearm(ms *mjkxpMeshSet, pivot, tip [3]float64) {
	// Gimbal base pedestal
	ms.darkMetal.addCylinder(
		[3]float64{pivot[0], pivot[1] - 0.025, pivot[2]},
		[3]float64{pivot[0], pivot[1] + 0.012, pivot[2]},
		0.020, 0.017, 12, true, true,
	)
	ms.trimChrome.addSphere(pivot, 0.014, 6, 10)

	// Rear counterweight stub
	dir := mjkxpNorm3(mjkxpSub3(tip, pivot))
	tail := mjkxpSub3(pivot, mjkxpScale3(dir, 0.042))
	ms.trimChrome.addCylinder(pivot, tail, 0.0045, 0.0045, 8, true, true)
	cw0 := mjkxpSub3(pivot, mjkxpScale3(dir, 0.024))
	cw1 := mjkxpSub3(pivot, mjkxpScale3(dir, 0.046))
	ms.trimChrome.addCylinder(cw0, cw1, 0.012, 0.012, 10, true, true)

	// S-curved tubular chrome arm from pivot to tip
	mid1 := mjkxpAdd3(mjkxpScale3(pivot, 0.65), mjkxpScale3(tip, 0.35))
	mid1[1] += 0.016
	mid1[0] += 0.012
	mid2 := mjkxpAdd3(mjkxpScale3(pivot, 0.25), mjkxpScale3(tip, 0.75))
	mid2[1] += 0.010
	mid2[0] -= 0.008
	ms.trimChrome.addTube([][3]float64{pivot, mid1, mid2, tip}, 0.0042, 8, true)

	// Headshell cartridge resting over vinyl groove
	headCenter := mjkxpAdd3(tip, [3]float64{0, -0.005, 0})
	ms.darkMetal.addBox(headCenter[0], headCenter[1], headCenter[2], 0.022, 0.012, 0.032)
	ms.trimChrome.addBox(headCenter[0], headCenter[1]+0.007, headCenter[2], 0.024, 0.004, 0.034)
}

// mjkxpAddCoinSlot adds a chrome coin-entry plate, dark coin slot, denomination plaque, and recessed return cup.
func mjkxpAddCoinSlot(ms *mjkxpMeshSet, cx, cy, zFront float64) {
	// Outer chrome bezel plate
	ms.trimChrome.addBox(cx, cy, zFront+0.008, 0.068, 0.112, 0.016)
	// Upper denomination plaque
	ms.keys.addBox(cx, cy+0.036, zFront+0.017, 0.050, 0.020, 0.004)
	// Vertical coin slot recess
	ms.darkMetal.addBox(cx, cy+0.008, zFront+0.017, 0.008, 0.028, 0.005)
	// Chrome coin reject button
	ms.recordLabel.addBox(cx+0.018, cy+0.008, zFront+0.019, 0.012, 0.014, 0.008)
	// Lower coin return pocket
	ms.darkMetal.addBox(cx, cy-0.032, zFront+0.015, 0.038, 0.028, 0.010)
	ms.trimChrome.addBox(cx, cy-0.046, zFront+0.020, 0.044, 0.006, 0.014)
}

// mjkxpAddBubbleBeads adds deterministic glowing bubble beads inside a vertical glass bubble tube.
func mjkxpAddBubbleBeads(ms *mjkxpMeshSet, x, y0, y1, z, beadR float64, count int, rng *mjkxpRNG) {
	if count <= 0 || y1 <= y0 {
		return
	}
	span := y1 - y0
	for i := 0; i < count; i++ {
		frac := (float64(i) + 0.25 + rng.float64()*0.5) / float64(count)
		by := y0 + span*frac
		r := beadR * rng.rangeFloat(0.75, 1.20)
		ms.titleBacklight.addSphere([3]float64{x, by, z}, r, 5, 8)
	}
}

// mjkxpAddFlipCardStrip adds a backlit song-title flip-card strip with chrome page dividers and label strips.
func mjkxpAddFlipCardStrip(ms *mjkxpMeshSet, cx, cy, zFront, w, h, tiltXRad float64, panels int) {
	// Recessed frame
	ms.darkMetal.addTiltedBoxX(cx, cy, zFront, w+0.024, h+0.024, 0.018, tiltXRad)
	// Backlit translucent song-title sheet
	ms.titleBacklight.addTiltedBoxX(cx, cy, zFront+0.008, w, h, 0.008, tiltXRad)
	// Horizontal title-strip accent rows (red/gold printed bands)
	rows := 4
	for r := 0; r < rows; r++ {
		offsetY := -h*0.36 + float64(r)*(h*0.72/float64(rows-1))
		dy := offsetY * math.Cos(tiltXRad)
		dz := offsetY * math.Sin(tiltXRad)
		ms.recordLabel.addTiltedBoxX(cx, cy+dy, zFront+0.013+dz, w*0.94, h*0.075, 0.003, tiltXRad)
	}
	// Chrome vertical flip-card page mullions
	for i := 0; i <= panels; i++ {
		px := cx - w*0.5 + w*float64(i)/float64(panels)
		ms.trimChrome.addTiltedBoxX(px, cy, zFront+0.014, 0.009, h+0.016, 0.010, tiltXRad)
	}
	// Top and bottom chrome rails
	for _, sign := range []float64{-1, 1} {
		off := sign * (h*0.5 + 0.008)
		ms.trimChrome.addTiltedBoxX(cx, cy+off*math.Cos(tiltXRad), zFront+0.012+off*math.Sin(tiltXRad), w+0.028, 0.012, 0.014, tiltXRad)
	}
}

// mjkxpAddSelectorKeyboard adds a two-bank push-button selector keyboard (letter bank + number bank).
func mjkxpAddSelectorKeyboard(ms *mjkxpMeshSet, cx, cy, zFront, w, tiltXRad float64, cols int) {
	// Dark keybed well + chrome surround
	ms.trimChrome.addTiltedBoxX(cx, cy, zFront, w+0.028, 0.068, 0.022, tiltXRad)
	ms.darkMetal.addTiltedBoxX(cx, cy, zFront+0.009, w+0.012, 0.052, 0.012, tiltXRad)

	if cols < 6 {
		cols = 6
	}
	step := (w - 0.024) / float64(cols-1)
	for row := 0; row < 2; row++ {
		rowOff := (float64(row) - 0.5) * 0.024
		ry := cy + rowOff*math.Cos(tiltXRad)
		rz := zFront + 0.018 + rowOff*math.Sin(tiltXRad)
		for c := 0; c < cols; c++ {
			kx := cx - (w-0.024)*0.5 + float64(c)*step
			sub := ms.keys
			if row == 1 && c%2 == 0 {
				sub = ms.recordLabel
			}
			sub.addTiltedBoxX(kx, ry, rz, step*0.64, 0.016, 0.014, tiltXRad)
		}
	}
}

// ============================================================================
// Style 1: Classic 1950s Arched-Top Wurlitzer & Bubble-Tube Jukebox
// ============================================================================

func mjkxpBuildClassic(ms *mjkxpMeshSet, rng *mjkxpRNG) {
	const (
		cabW      = 0.78
		cabD      = 0.58
		plinthH   = 0.12
		waistY    = 0.78
		archBaseY = 1.02
		archR     = 0.39 // outer arch radius -> top at ~1.41 + neon crown to 1.54
	)
	zBack := -cabD * 0.5
	zFront := cabD * 0.5

	// 1. Stepped plinth base & chrome kickplate
	ms.darkMetal.addBox(0, 0.02, 0, cabW*0.92, 0.04, cabD*0.90)
	ms.cabinet.addBox(0, 0.08, 0, cabW+0.04, 0.08, cabD+0.04)
	ms.trimChrome.addBox(0, 0.055, zFront+0.026, cabW+0.05, 0.032, 0.016)
	for _, side := range []float64{-1, 1} {
		ms.trimChrome.addBox(side*(cabW*0.5+0.024), 0.055, 0, 0.014, 0.032, cabD+0.04)
	}

	// 2. Main lower cabinet body (y = 0.12 .. 1.02)
	// Rear & side cabinet walls enclosing the speaker bay and carousel
	ms.cabinet.addBox(0, 0.57, -0.04, cabW, 0.90, cabD-0.08)
	// Left & right side cheeks extending to front
	for _, side := range []float64{-1, 1} {
		ms.cabinet.addBox(side*(cabW*0.5-0.045), 0.57, zFront-0.04, 0.09, 0.90, 0.08)
	}

	// 3. Lower Art-Deco Speaker Bay & Chrome Grille (y = 0.14 .. 0.72)
	// Acoustic woven cloth backing
	ms.grilleCloth.addBox(0, 0.43, zFront-0.045, cabW-0.18, 0.54, 0.02)
	// Chrome arch surround framing speaker bay
	ms.trimChrome.addBox(0, 0.15, zFront-0.015, cabW-0.14, 0.026, 0.045)
	ms.trimChrome.addBox(0, 0.71, zFront-0.015, cabW-0.14, 0.028, 0.048)
	for _, side := range []float64{-1, 1} {
		ms.trimChrome.addBox(side*(cabW*0.5-0.08), 0.43, zFront-0.015, 0.028, 0.56, 0.045)
	}
	// Vertical art-deco chrome speaker grille ribs
	ribCount := 11
	ribSpan := cabW - 0.22
	for i := 0; i < ribCount; i++ {
		rx := -ribSpan*0.5 + ribSpan*float64(i)/float64(ribCount-1)
		// Central ribs slightly proud for art-deco waterfall effect
		protrude := 0.016 * (1.0 - math.Abs(float64(i)-float64(ribCount-1)*0.5)/(float64(ribCount-1)*0.5))
		ms.trimChrome.addBox(rx, 0.43, zFront-0.024+protrude*0.5, 0.014, 0.53, 0.020+protrude)
	}
	// Horizontal art-deco chrome accent bands across grille
	for _, gy := range []float64{0.28, 0.43, 0.58} {
		ms.trimChrome.addBox(0, gy, zFront-0.008, cabW-0.18, 0.016, 0.020)
	}
	// Central art-deco chrome medallion & warm neon jewel
	ms.trimChrome.addCylinder(
		[3]float64{0, 0.43, zFront - 0.018},
		[3]float64{0, 0.43, zFront + 0.018},
		0.072, 0.056, 16, true, true,
	)
	ms.neonWarm.addCylinder(
		[3]float64{0, 0.43, zFront + 0.014},
		[3]float64{0, 0.43, zFront + 0.026},
		0.036, 0.028, 16, true, true,
	)
	// Glowing lower speaker cove strip
	ms.neonCool.addBox(0, 0.688, zFront-0.024, cabW-0.22, 0.018, 0.016)

	// 4. Waist Control Console: Song-Title Flip-Card Strip, Selector Keyboard & Coin Slot (y = 0.72 .. 1.00)
	ms.cabinet.addBox(0, 0.85, zFront+0.022, cabW-0.10, 0.24, 0.075)
	ms.trimChrome.addBox(0, 0.975, zFront+0.030, cabW-0.08, 0.022, 0.095)
	ms.trimChrome.addBox(0, 0.730, zFront+0.026, cabW-0.08, 0.020, 0.085)

	// Backlit song-title flip-card strip
	mjkxpAddFlipCardStrip(ms, -0.035, 0.905, zFront+0.056, 0.46, 0.088, 0.22, 4)
	// Selector push-button keyboard right below title strip
	mjkxpAddSelectorKeyboard(ms, -0.035, 0.798, zFront+0.064, 0.46, 0.34, 10)
	// Coin slot assembly on right side of waist console
	mjkxpAddCoinSlot(ms, 0.265, 0.855, zFront+0.054)

	// 5. Upper Arched Cabinet Shell & Glazed Carousel Showcase (y = 1.02 .. 1.41)
	// Solid walnut rear arch bulkhead
	ms.cabinet.addArchDisk(archBaseY, archR, zBack, zBack+0.08, 22)
	// Hollow arched walnut outer shell forming the carousel bay
	ms.cabinet.addArchBand(archBaseY, archR-0.065, archR, zBack+0.08, zFront-0.02, 22)
	// Interior dark chamber floor & recessed arch backliner
	ms.darkMetal.addBox(0, archBaseY-0.01, -0.02, cabW-0.14, 0.028, cabD-0.12)
	ms.darkMetal.addArchDisk(archBaseY, archR-0.068, zBack+0.082, zBack+0.115, 20)
	// Polished chrome vertical reflector flutes inside the showcase bay
	for i := -3; i <= 3; i++ {
		fx := float64(i) * 0.072
		maxH := math.Sqrt(math.Max(0.01, (archR-0.08)*(archR-0.08)-fx*fx))
		ms.trimChrome.addCylinder(
			[3]float64{fx, archBaseY + 0.01, zBack + 0.125},
			[3]float64{fx, archBaseY + maxH*0.92, zBack + 0.125},
			0.008, 0.008, 8, true, true,
		)
	}

	// 6. Stacked Black Vinyl Records, Rotary Carousel & Tonearm inside Upper Window
	// Turntable deck & spindle housing
	ms.darkMetal.addBox(0, archBaseY+0.032, 0.02, 0.42, 0.052, 0.28)
	ms.trimChrome.addCylinder(
		[3]float64{-0.06, archBaseY + 0.058, 0.04},
		[3]float64{-0.06, archBaseY + 0.245, 0.04},
		0.014, 0.012, 10, true, true,
	)
	// Vertical stack of 7 black vinyl records in carousel magazine (left-center)
	stackCount := 7
	for i := 0; i < stackCount; i++ {
		vy := archBaseY + 0.082 + float64(i)*0.020
		vx := -0.06 + rng.rangeFloat(-0.003, 0.003)
		mjkxpAddVinylDisc(ms, [3]float64{vx, vy, 0.04}, [3]float64{0, 1, 0}, 0.112, 0.0065, 20)
	}
	// Playing vinyl record raised onto front-tilted chrome platter for visual clarity
	platterCenter := [3]float64{0.08, archBaseY + 0.185, 0.10}
	platterAxis := mjkxpNorm3([3]float64{0, 0.88, 0.47})
	ms.trimChrome.addCylinder(
		mjkxpSub3(platterCenter, mjkxpScale3(platterAxis, 0.014)),
		mjkxpSub3(platterCenter, mjkxpScale3(platterAxis, 0.004)),
		0.118, 0.118, 22, true, true,
	)
	mjkxpAddVinylDisc(ms, platterCenter, platterAxis, 0.115, 0.007, 22)
	// Chrome tonearm sweeping from right pivot onto playing vinyl record
	mjkxpAddTonearm(ms, [3]float64{0.22, archBaseY + 0.16, 0.05}, [3]float64{0.11, archBaseY + 0.205, 0.125})

	// 7. Glazed Upper Carousel Window & Chrome Arch Bezel
	ms.glass.addArchDisk(archBaseY, archR-0.058, zFront-0.026, zFront-0.014, 22)
	ms.trimChrome.addArchBand(archBaseY, archR-0.072, archR-0.042, zFront-0.028, zFront+0.008, 22)
	// Decorative chrome grille bar at bottom of showcase window
	ms.trimChrome.addBox(0, archBaseY+0.005, zFront-0.004, (archR-0.04)*2, 0.022, 0.028)

	// 8. Arched Glowing Rainbow/Neon Pilasters & Bubble-Tube Trim
	// Outer warm neon arch + side pilasters
	outerPts := mjkxpBuildArchPilasterPath(cabW*0.5+0.026, 0.14, archBaseY, archR+0.026, zFront-0.006, 24)
	ms.neonWarm.addTube(outerPts, 0.022, 10, true)
	// Clear outer glass bubble-tube sleeve wrapping the warm neon arch
	ms.glass.addTube(outerPts, 0.032, 10, false)

	// Inner cool neon arch + side pilasters
	innerPts := mjkxpBuildArchPilasterPath(cabW*0.5-0.022, 0.15, archBaseY, archR-0.018, zFront+0.014, 24)
	ms.neonCool.addTube(innerPts, 0.016, 10, true)

	// Rising glowing bubble beads inside left and right vertical glass bubble tubes
	for _, side := range []float64{-1, 1} {
		bx := side * (cabW*0.5 + 0.026)
		mjkxpAddBubbleBeads(ms, bx, 0.18, archBaseY-0.04, zFront+0.014, 0.011, 7, rng)
		// Ribbed chrome pilaster collar bands clamping the bubble tubes
		for _, cy := range []float64{0.15, 0.44, 0.72, archBaseY} {
			ms.trimChrome.addBox(bx, cy, zFront-0.004, 0.076, 0.032, 0.076)
		}
	}

	// Art-deco chrome crown keystone crest at apex of the arch
	apexY := archBaseY + archR + 0.032
	ms.trimChrome.addBox(0, apexY, zFront-0.002, 0.13, 0.064, 0.088)
	ms.trimChrome.addBox(0, apexY+0.042, zFront-0.002, 0.072, 0.034, 0.072)
	ms.neonWarm.addBox(0, apexY+0.004, zFront+0.044, 0.082, 0.024, 0.010)
}

// mjkxpBuildArchPilasterPath builds a continuous polyline up the right pilaster, over the semi-circular arch, and down the left pilaster.
func mjkxpBuildArchPilasterPath(xSide, yBottom, yArchBase, archR, z float64, archSegs int) [][3]float64 {
	pts := make([][3]float64, 0, archSegs+5)
	pts = append(pts, [3]float64{xSide, yBottom, z})
	pts = append(pts, [3]float64{xSide, yArchBase, z})
	for i := 1; i < archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		pts = append(pts, [3]float64{
			math.Cos(ang) * archR,
			yArchBase + math.Sin(ang)*archR,
			z,
		})
	}
	pts = append(pts, [3]float64{-xSide, yArchBase, z})
	pts = append(pts, [3]float64{-xSide, yBottom, z})
	return pts
}

// ============================================================================
// Style 2: 1970s Rectangular Diner 45-RPM Vinyl Jukebox with Glass Showcase
// ============================================================================

func mjkxpBuildDiner(ms *mjkxpMeshSet, rng *mjkxpRNG) {
	const (
		cabW = 0.98
		cabD = 0.62
	)
	zBack := -cabD * 0.5
	zFront := cabD * 0.5

	// 1. Tapered chrome diner feet & steel kickplate (y = 0.00 .. 0.11)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (cabW*0.5 - 0.08)
			fz := sz * (cabD*0.5 - 0.08)
			ms.darkMetal.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, 0.018, fz}, 0.026, 0.026, 10, true, true)
			ms.trimChrome.addCylinder([3]float64{fx, 0.018, fz}, [3]float64{fx, 0.11, fz}, 0.020, 0.032, 12, true, true)
		}
	}
	ms.darkMetal.addBox(0, 0.095, 0, cabW-0.06, 0.03, cabD-0.06)

	// 2. Lower Rectangular Stereo Speaker Cabinet (y = 0.11 .. 0.64)
	ms.cabinet.addBox(0, 0.375, -0.02, cabW, 0.53, cabD-0.04)
	// Chrome lower bumper rail wrapping front & sides
	ms.trimChrome.addBox(0, 0.135, zFront+0.008, cabW+0.024, 0.034, 0.024)
	for _, side := range []float64{-1, 1} {
		ms.trimChrome.addBox(side*(cabW*0.5+0.008), 0.135, 0, 0.020, 0.034, cabD+0.016)
		// Brushed chrome vertical corner trim
		ms.trimChrome.addBox(side*(cabW*0.5+0.006), 0.72, zFront-0.01, 0.024, 1.22, 0.036)
	}

	// Wide twin-bay stereo speaker grille
	ms.grilleCloth.addBox(0, 0.375, zFront-0.018, cabW-0.14, 0.42, 0.016)
	ms.trimChrome.addBox(0, 0.165, zFront, cabW-0.12, 0.022, 0.028)
	ms.trimChrome.addBox(0, 0.585, zFront, cabW-0.12, 0.024, 0.032)
	// Center stereo divider & chrome badge bar
	ms.trimChrome.addBox(0, 0.375, zFront+0.004, 0.044, 0.42, 0.030)
	ms.recordLabel.addBox(0, 0.375, zFront+0.020, 0.16, 0.042, 0.008)
	ms.trimChrome.addBox(0, 0.375, zFront+0.016, 0.175, 0.052, 0.008)

	// Horizontal chrome speaker louvers across left & right stereo bays
	for i := 0; i < 8; i++ {
		ly := 0.20 + float64(i)*0.048
		ms.trimChrome.addBox(0, ly, zFront-0.004, cabW-0.16, 0.011, 0.018)
	}
	// Horizontal glowing neon valance under the control console
	ms.neonCool.addBox(0, 0.612, zFront+0.004, cabW-0.16, 0.020, 0.018)

	// 3. Mid Sloped Control Console: Wide 3-Panel Flip-Card Strip, Keyboard & Coin Slot (y = 0.64 .. 0.92)
	ms.cabinet.addBox(0, 0.77, 0.02, cabW, 0.26, cabD+0.04)
	ms.trimChrome.addBox(0, 0.645, zFront+0.038, cabW+0.016, 0.024, 0.038)
	ms.trimChrome.addBox(0, 0.905, zFront+0.024, cabW+0.016, 0.022, 0.034)

	// Wide 3-panel backlit song-title flip-card strip behind sloped glass
	mjkxpAddFlipCardStrip(ms, -0.055, 0.835, zFront+0.038, 0.68, 0.095, 0.32, 6)
	ms.glass.addTiltedBoxX(-0.055, 0.835, zFront+0.055, 0.70, 0.105, 0.006, 0.32)

	// Dual-bank push-button selector keyboard
	mjkxpAddSelectorKeyboard(ms, -0.055, 0.715, zFront+0.054, 0.66, 0.42, 12)
	// Coin slot assembly on right side
	mjkxpAddCoinSlot(ms, 0.375, 0.775, zFront+0.040)

	// 4. Upper Rectangular Glass 45-RPM Vinyl Record Showcase (y = 0.92 .. 1.32)
	// Rear wall, left/right side cheeks, and top roof framing the showcase
	ms.cabinet.addBox(0, 1.12, zBack+0.06, cabW, 0.40, 0.12)
	for _, side := range []float64{-1, 1} {
		ms.cabinet.addBox(side*(cabW*0.5-0.045), 1.12, -0.02, 0.09, 0.40, cabD-0.04)
	}
	ms.cabinet.addBox(0, 1.34, 0, cabW, 0.06, cabD)

	// Interior dark steel showcase deck & reflective backwall
	ms.darkMetal.addBox(0, 0.935, 0.02, cabW-0.16, 0.032, cabD-0.14)
	ms.darkMetal.addBox(0, 1.12, zBack+0.125, cabW-0.18, 0.36, 0.016)

	// Horizontal 45-RPM vinyl record carousel rack (14 edge-on stacked records!)
	rackCount := 14
	rackStartX := -0.34
	rackStep := 0.036
	// Slotted steel magazine base
	ms.darkMetal.addBox(rackStartX+rackStep*float64(rackCount-1)*0.5, 0.968, -0.02, rackStep*float64(rackCount)+0.04, 0.042, 0.24)
	for i := 0; i < rackCount; i++ {
		rx := rackStartX + float64(i)*rackStep
		ry := 1.075 + rng.rangeFloat(-0.004, 0.004)
		mjkxpAddVinylDisc(ms, [3]float64{rx, ry, -0.02}, [3]float64{1, 0, 0}, 0.098, 0.006, 18)
	}

	// Twin horizontal chrome guide rails & record-gripper carriage
	for _, rz := range []float64{-0.14, 0.10} {
		ms.trimChrome.addCylinder(
			[3]float64{-cabW*0.5 + 0.10, 1.24, rz},
			[3]float64{cabW*0.5 - 0.10, 1.24, rz},
			0.008, 0.008, 8, true, true,
		)
	}
	// Record-gripper gantry carriage positioned above the rack
	ms.trimChrome.addBox(0.02, 1.24, -0.02, 0.085, 0.045, 0.27)
	ms.darkMetal.addBox(0.02, 1.205, -0.02, 0.052, 0.038, 0.08)

	// Right-side playing turntable platter + tilted 45-RPM vinyl + chrome tonearm
	playCenter := [3]float64{0.27, 1.06, 0.05}
	playAxis := mjkxpNorm3([3]float64{0, 0.94, 0.34})
	ms.trimChrome.addCylinder(
		mjkxpSub3(playCenter, mjkxpScale3(playAxis, 0.015)),
		mjkxpSub3(playCenter, mjkxpScale3(playAxis, 0.004)),
		0.104, 0.104, 20, true, true,
	)
	mjkxpAddVinylDisc(ms, playCenter, playAxis, 0.100, 0.0065, 20)
	mjkxpAddTonearm(ms, [3]float64{0.39, 1.04, -0.02}, [3]float64{0.295, 1.075, 0.07})

	// Panoramic front glazed showcase window & chrome window mullions
	ms.glass.addBox(0, 1.12, zFront-0.014, cabW-0.16, 0.37, 0.010)
	ms.trimChrome.addBox(0, 1.312, zFront-0.002, cabW-0.12, 0.022, 0.032)
	for _, mx := range []float64{-cabW*0.5 + 0.08, cabW*0.5 - 0.08} {
		ms.trimChrome.addBox(mx, 1.12, zFront-0.002, 0.022, 0.39, 0.032)
	}

	// 5. Top Illuminated Marquee Header & Glowing Side Neon Pilasters (y = 1.32 .. 1.42)
	ms.trimChrome.addBox(0, 1.385, zFront-0.01, cabW+0.02, 0.072, 0.068)
	ms.titleBacklight.addBox(0, 1.385, zFront+0.020, cabW-0.12, 0.048, 0.012)
	ms.neonWarm.addBox(0, 1.418, zFront+0.014, cabW-0.04, 0.018, 0.022)

	// Vertical side neon bubble-tube pilasters on left & right flanks
	for _, side := range []float64{-1, 1} {
		px := side * (cabW*0.5 + 0.022)
		ms.neonWarm.addCylinder([3]float64{px, 0.16, zFront - 0.01}, [3]float64{px, 1.38, zFront - 0.01}, 0.016, 0.016, 10, true, true)
		ms.glass.addCylinder([3]float64{px, 0.16, zFront - 0.01}, [3]float64{px, 1.38, zFront - 0.01}, 0.025, 0.025, 10, false, false)
		mjkxpAddBubbleBeads(ms, px, 0.20, 1.34, zFront+0.006, 0.009, 6, rng)
		for _, cy := range []float64{0.16, 0.64, 0.92, 1.38} {
			ms.trimChrome.addBox(px, cy, zFront-0.01, 0.056, 0.026, 0.056)
		}
	}
}

// ============================================================================
// Style 3: Cyberpunk Holographic Synth-Club Wall-Mount Digital Jukebox
// ============================================================================

func mjkxpBuildCyber(ms *mjkxpMeshSet, rng *mjkxpRNG) {
	const (
		cabW      = 0.72
		cabD      = 0.34
		archBaseY = 0.86
		archR     = 0.36
	)
	zBack := -cabD * 0.5
	zFront := cabD * 0.5

	// 1. Rear Wall-Mount Bracket Plate & Standoffs
	ms.darkMetal.addBox(0, 0.60, zBack-0.032, cabW*0.76, 0.92, 0.026)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{0.22, 0.98} {
			ms.trimChrome.addCylinder(
				[3]float64{sx * (cabW * 0.32), sy, zBack - 0.048},
				[3]float64{sx * (cabW * 0.32), sy, zBack},
				0.024, 0.024, 8, true, true,
			)
		}
	}

	// 2. Main Chamfered Wall-Mount Chassis (y = 0.00 .. 0.86)
	// Lower tapered chin & main chassis
	ms.cabinet.addBox(0, 0.06, -0.02, cabW*0.80, 0.12, cabD*0.82)
	ms.cabinet.addBox(0, 0.49, -0.01, cabW, 0.74, cabD-0.02)
	// Side armor fins & dark cooling vents
	for _, side := range []float64{-1, 1} {
		ms.darkMetal.addBox(side*(cabW*0.5+0.012), 0.48, -0.02, 0.024, 0.68, cabD*0.66)
		for i := 0; i < 6; i++ {
			fy := 0.22 + float64(i)*0.10
			ms.trimChrome.addBox(side*(cabW*0.5+0.026), fy, -0.02, 0.016, 0.016, cabD*0.54)
		}
	}

	// 3. Lower Subwoofer Grille & Credit-Chip / Coin Slot (y = 0.08 .. 0.44)
	ms.grilleCloth.addBox(0, 0.26, zFront-0.012, cabW-0.16, 0.30, 0.016)
	ms.trimChrome.addBox(0, 0.105, zFront+0.004, cabW-0.12, 0.020, 0.026)
	ms.trimChrome.addBox(0, 0.415, zFront+0.004, cabW-0.12, 0.020, 0.026)
	// Angled metallic subwoofer louvers
	for i := 0; i < 6; i++ {
		ly := 0.145 + float64(i)*0.046
		ms.trimChrome.addTiltedBoxX(0, ly, zFront+0.004, cabW-0.18, 0.014, 0.024, -0.35)
	}
	// Under-grille glowing cyber neon accent strips
	ms.neonCool.addBox(0, 0.085, zFront+0.010, cabW*0.64, 0.016, 0.016)
	ms.neonWarm.addBox(0, 0.432, zFront+0.012, cabW-0.16, 0.014, 0.014)

	// 4. Mid Cantilevered Synth-Deck: Digital Track-Title Strip, Touch Matrix & Coin/Credit Slot (y = 0.45 .. 0.68)
	ms.darkMetal.addBox(0, 0.565, zFront+0.024, cabW-0.06, 0.22, 0.068)
	ms.trimChrome.addBox(0, 0.678, zFront+0.028, cabW-0.04, 0.016, 0.076)
	// Backlit digital track-title strip
	mjkxpAddFlipCardStrip(ms, -0.045, 0.622, zFront+0.052, 0.44, 0.076, 0.24, 4)
	// Illuminated tactile synth selector keyboard
	mjkxpAddSelectorKeyboard(ms, -0.045, 0.520, zFront+0.062, 0.44, 0.38, 10)
	// Recessed credit-chip & coin slot on right
	mjkxpAddCoinSlot(ms, 0.248, 0.570, zFront+0.048)

	// 5. Upper Glazed Holographic Carousel Bay (y = 0.68 .. 1.20)
	ms.cabinet.addArchDisk(archBaseY, archR, zBack, zBack+0.06, 12)
	ms.cabinet.addArchBand(archBaseY, archR-0.055, archR, zBack+0.06, zFront-0.01, 12)
	// Lower rectangular extension of the showcase bay (y = 0.68 .. 0.86)
	ms.darkMetal.addBox(0, 0.77, -0.02, cabW-0.12, 0.18, cabD-0.10)
	ms.darkMetal.addArchDisk(archBaseY, archR-0.058, zBack+0.062, zBack+0.095, 12)

	// Glowing holographic equalizer spectrum bars along the back of the showcase bay
	eqBars := 9
	eqSpan := 0.44
	for i := 0; i < eqBars; i++ {
		bx := -eqSpan*0.5 + eqSpan*float64(i)/float64(eqBars-1)
		barH := rng.rangeFloat(0.08, 0.26)
		sub := ms.neonCool
		if i%3 == 1 {
			sub = ms.neonWarm
		}
		sub.addBox(bx, 0.72+barH*0.5, zBack+0.115, 0.024, barH, 0.016)
	}

	// Stacked holographic/retro-future black vinyl records & floating tilted platter
	for i := 0; i < 5; i++ {
		vy := 0.745 + float64(i)*0.022
		mjkxpAddVinylDisc(ms, [3]float64{-0.08, vy, 0.02}, [3]float64{0, 1, 0}, 0.095, 0.006, 18)
	}
	holoCenter := [3]float64{0.05, 0.96, 0.04}
	holoAxis := mjkxpNorm3([3]float64{0, 0.82, 0.57})
	mjkxpAddVinylDisc(ms, holoCenter, holoAxis, 0.112, 0.007, 22)
	// Dual-rail chrome laser optical tonearm
	mjkxpAddTonearm(ms, [3]float64{0.20, 0.94, 0.00}, [3]float64{0.08, 0.98, 0.065})
	ms.neonWarm.addSphere([3]float64{0.08, 0.975, 0.068}, 0.009, 5, 8)

	// Smoked-glass upper visor window & machined chrome frame
	ms.glass.addBox(0, 0.77, zFront-0.012, cabW-0.11, 0.18, 0.010)
	ms.glass.addArchDisk(archBaseY, archR-0.052, zFront-0.018, zFront-0.008, 12)
	ms.trimChrome.addArchBand(archBaseY, archR-0.066, archR-0.036, zFront-0.022, zFront+0.010, 12)

	// 6. Arched Cyber-Halo Neon Pilasters & Energy Conduits
	outerPts := mjkxpBuildArchPilasterPath(cabW*0.5+0.024, 0.12, archBaseY, archR+0.024, zFront+0.004, 12)
	ms.neonWarm.addTube(outerPts, 0.018, 8, true)
	ms.glass.addTube(outerPts, 0.028, 8, false)

	innerPts := mjkxpBuildArchPilasterPath(cabW*0.5-0.018, 0.14, archBaseY, archR-0.016, zFront+0.018, 12)
	ms.neonCool.addTube(innerPts, 0.013, 8, true)

	// Pulsing conduit nodes along vertical side tubes + machined collar clamps
	for _, side := range []float64{-1, 1} {
		px := side * (cabW*0.5 + 0.024)
		mjkxpAddBubbleBeads(ms, px, 0.18, archBaseY-0.04, zFront+0.018, 0.009, 5, rng)
		for _, cy := range []float64{0.14, 0.46, 0.68, archBaseY} {
			ms.trimChrome.addBox(px, cy, zFront+0.002, 0.062, 0.026, 0.060)
		}
	}

	// Overhead cyber crown antenna/projector node at apex
	apexY := archBaseY + archR + 0.028
	ms.trimChrome.addBox(0, apexY, zFront, 0.14, 0.044, 0.064)
	ms.neonCool.addBox(0, apexY+0.026, zFront+0.016, 0.092, 0.014, 0.020)
}

// ============================================================================
// Style Specifications & PBR Materials
// ============================================================================

type mjkxpSpec struct {
	defaultH float64
}

func mjkxpSpecForStyle(style string) mjkxpSpec {
	switch style {
	case mjkxpStyleDiner:
		return mjkxpSpec{defaultH: 1.42}
	case mjkxpStyleCyber:
		return mjkxpSpec{defaultH: 1.28}
	default:
		return mjkxpSpec{defaultH: 1.54}
	}
}

func mjkxpMaterials(opts mjkxpOptions) (
	cabinetMat, chromeMat, clothMat, darkMetalMat,
	glassMat, vinylMat, labelMat, keysMat,
	neonWarmMat, neonCoolMat, titleMat scenemodel.Material,
) {
	switch opts.Material {
	case mjkxpMatCherry:
		cabinetMat = scenemodel.Material{
			Name:      "jukebox_cherry_wood",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.12, Z: 0.09, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.04,
		}
	case mjkxpMatTurquoise:
		cabinetMat = scenemodel.Material{
			Name:      "jukebox_turquoise_lacquer",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.58, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.18,
		}
	case mjkxpMatChrome:
		cabinetMat = scenemodel.Material{
			Name:      "jukebox_brushed_chrome",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.92,
		}
	case mjkxpMatObsidian:
		cabinetMat = scenemodel.Material{
			Name:      "jukebox_obsidian_chassis",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.13, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.48,
		}
	default: // walnut
		cabinetMat = scenemodel.Material{
			Name:      "jukebox_walnut_wood",
			BaseColor: math3d.Vec4{X: 0.29, Y: 0.16, Z: 0.08, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.03,
		}
	}

	chromeMat = scenemodel.Material{
		Name:      "jukebox_polished_chrome",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.96,
	}

	switch opts.Style {
	case mjkxpStyleDiner:
		clothMat = scenemodel.Material{
			Name:      "jukebox_speaker_cloth",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.31, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.08,
		}
	case mjkxpStyleCyber:
		clothMat = scenemodel.Material{
			Name:      "jukebox_speaker_cloth",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.16, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.32,
		}
	default:
		clothMat = scenemodel.Material{
			Name:      "jukebox_speaker_cloth",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.24, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.05,
		}
	}

	darkMetalMat = scenemodel.Material{
		Name:      "jukebox_dark_metal",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
		Roughness: 0.46,
		Metallic:  0.72,
	}

	glassAlpha := float32(0.28)
	glassTint := math3d.Vec4{X: 0.84, Y: 0.92, Z: 0.96, W: glassAlpha}
	if opts.Style == mjkxpStyleCyber {
		glassTint = math3d.Vec4{X: 0.46, Y: 0.62, Z: 0.78, W: 0.34}
	}
	glassMat = scenemodel.Material{
		Name:        "jukebox_showcase_glass",
		BaseColor:   glassTint,
		Roughness:   0.06,
		Metallic:    0.04,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	vinylMat = scenemodel.Material{
		Name:      "jukebox_vinyl_record",
		BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.06,
	}

	labelColor := math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.14, W: 1.0}
	if opts.Style == mjkxpStyleDiner {
		labelColor = math3d.Vec4{X: 0.86, Y: 0.64, Z: 0.12, W: 1.0}
	} else if opts.Style == mjkxpStyleCyber {
		labelColor = math3d.Vec4{X: 0.88, Y: 0.14, Z: 0.56, W: 1.0}
	}
	labelMat = scenemodel.Material{
		Name:      "jukebox_record_label",
		BaseColor: labelColor,
		Roughness: 0.52,
		Metallic:  0.04,
	}

	keysMat = scenemodel.Material{
		Name:      "jukebox_selector_keys",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.81, W: 1.0},
		Roughness: 0.30,
		Metallic:  0.05,
	}

	if opts.Lit {
		if opts.Style == mjkxpStyleCyber {
			neonWarmMat = scenemodel.Material{
				Name:      "jukebox_neon_warm",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.16, Z: 0.68, W: 1.0},
				Emissive:  math3d.Vec3{X: 3.4, Y: 0.45, Z: 2.4},
				Roughness: 0.14,
				Metallic:  0.04,
			}
			neonCoolMat = scenemodel.Material{
				Name:      "jukebox_neon_cool",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.92, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.35, Y: 2.9, Z: 3.5},
				Roughness: 0.14,
				Metallic:  0.04,
			}
			titleMat = scenemodel.Material{
				Name:      "jukebox_title_backlight",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.94, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 1.4, Y: 2.0, Z: 2.5},
				Roughness: 0.20,
				Metallic:  0.02,
			}
		} else {
			neonWarmMat = scenemodel.Material{
				Name:      "jukebox_neon_warm",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.46, Z: 0.12, W: 1.0},
				Emissive:  math3d.Vec3{X: 3.3, Y: 1.35, Z: 0.32},
				Roughness: 0.16,
				Metallic:  0.04,
			}
			neonCoolMat = scenemodel.Material{
				Name:      "jukebox_neon_cool",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.86, Z: 0.92, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.45, Y: 2.4, Z: 2.7},
				Roughness: 0.16,
				Metallic:  0.04,
			}
			titleMat = scenemodel.Material{
				Name:      "jukebox_title_backlight",
				BaseColor: math3d.Vec4{X: 0.99, Y: 0.94, Z: 0.78, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.1, Y: 1.85, Z: 1.25},
				Roughness: 0.24,
				Metallic:  0.02,
			}
		}
	} else {
		neonWarmMat = scenemodel.Material{
			Name:      "jukebox_neon_warm",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.28, Z: 0.18, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.04,
		}
		neonCoolMat = scenemodel.Material{
			Name:      "jukebox_neon_cool",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.48, Z: 0.52, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.04,
		}
		titleMat = scenemodel.Material{
			Name:      "jukebox_title_backlight",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.73, Z: 0.65, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.02,
		}
	}
	return
}

// ============================================================================
// Scene Assembly & GLB Export
// ============================================================================

func mjkxpBuild(opts mjkxpOptions) (*scenemodel.Built, mjkxpReport, error) {
	if !mjkxpValidStyle(opts.Style) {
		return nil, mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: unknown style %q", opts.Style)
	}
	if opts.Material == "" {
		opts.Material = mjkxpDefaultMaterialForStyle(opts.Style)
	}
	if !mjkxpValidMaterial(opts.Material) {
		return nil, mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: unknown material %q", opts.Material)
	}

	ms := mjkxpNewMeshSet()
	rng := mjkxpNewRNG(opts.Seed)
	spec := mjkxpSpecForStyle(opts.Style)

	switch opts.Style {
	case mjkxpStyleDiner:
		mjkxpBuildDiner(ms, rng)
	case mjkxpStyleCyber:
		mjkxpBuildCyber(ms, rng)
	default:
		mjkxpBuildClassic(ms, rng)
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
		targetH = spec.defaultH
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

	// Scale vertices (transforming normals by inverse transpose) and ground onto Y = 0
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
			nv := mjkxpNorm3([3]float64{float64(n.X) * invSX, float64(n.Y) * invSY, float64(n.Z) * invSZ})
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

	cabMat, chromeMat, clothMat, darkMat, glassMat, vinylMat, labelMat, keysMat, neonWMat, neonCMat, titleMat := mjkxpMaterials(opts)

	type mjkxpEntry struct {
		sub *mjkxpSubmesh
		mat scenemodel.Material
	}
	entries := []mjkxpEntry{
		{sub: ms.cabinet, mat: cabMat},
		{sub: ms.trimChrome, mat: chromeMat},
		{sub: ms.grilleCloth, mat: clothMat},
		{sub: ms.darkMetal, mat: darkMat},
		{sub: ms.glass, mat: glassMat},
		{sub: ms.vinyl, mat: vinylMat},
		{sub: ms.recordLabel, mat: labelMat},
		{sub: ms.keys, mat: keysMat},
		{sub: ms.neonWarm, mat: neonWMat},
		{sub: ms.neonCool, mat: neonCMat},
		{sub: ms.titleBacklight, mat: titleMat},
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
	node := scene3d.NewNode("jukebox")
	if err := root.AddChild(node); err != nil {
		return nil, mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jukebox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jukebox",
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

	rep := mjkxpReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       mjkxpCleanFloat(bMax[0] - bMin[0]),
		Depth:       mjkxpCleanFloat(bMax[2] - bMin[2]),
		Height:      mjkxpCleanFloat(bMax[1] - bMin[1]),
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mjkxpCleanVec3(bMin),
		BoundsMax:   mjkxpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mjkxpWriteGLB(outPath string, opts mjkxpOptions) (mjkxpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mjkxpReport{}, errors.New("gen mesh jukeboxprop: output path is required")
	}
	built, rep, err := mjkxpBuild(opts)
	if err != nil {
		return mjkxpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: mkdir: %w", err)
	}
	if err := mjkxpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mjkxpReport{}, fmt.Errorf("gen mesh jukeboxprop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mjkxpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshjukeboxprop-*.tmp")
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
