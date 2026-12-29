package meshsk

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
	mskeDefaultPreset  = "classic"
	mskeDefaultScale   = 1.0
	mskeDefaultLength  = 0.0
	mskeDefaultBalls   = 5
	mskeDefaultCage    = true
	mskeDefaultTickets = true
	mskeDefaultTheme   = ""
	mskeDefaultSeed    = int64(1)

	mskeClassicLength = 3.05
	mskeCompactLength = 2.13
	mskeMinLength     = 1.5
	mskeMaxLength     = 6.0
	mskeMinScale      = 0.05
	mskeMaxScale      = 20.0
	mskeMinBalls      = 0
	mskeMaxBalls      = 9
)

var MeshskeeCommand = &clikit.Command{
	Name:    "meshskee",
	Summary: "Generate procedural arcade skee-ball alley cabinet GLBs (classic, neon, vintage, double, compact, carnival)",
	Define:  mskeDefine,
}

type mskeOptions struct {
	Preset  string
	Scale   float64
	Length  float64
	Balls   int
	Cage    bool
	Tickets bool
	Theme   string
	Seed    int64
}

type mskeReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Theme     string     `json:"theme"`
	Scale     float64    `json:"scale"`
	Length    float64    `json:"length"`
	Lanes     int        `json:"lanes"`
	Balls     int        `json:"balls"`
	Cage      bool       `json:"cage"`
	Tickets   bool       `json:"tickets"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mskeResult struct {
	clikit.Result
	mskeReport
}

func mskeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		length  float64
		balls   int
		cage    bool
		tickets bool
		theme   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mskeDefaultPreset, "skee-ball `style`: classic, neon, vintage, double, compact, or carnival")
	fs.Float64Var(&scale, "scale", mskeDefaultScale, "uniform mesh `scale` factor in [0.05, 20]")
	fs.Float64Var(&length, "length", mskeDefaultLength, "lane `length` in meters (0 uses style default, or in [1.5, 6.0])")
	fs.IntVar(&balls, "balls", mskeDefaultBalls, "number of skee-`balls` in return chute and ramp (0..9)")
	fs.BoolVar(&cage, "cage", mskeDefaultCage, "include protective target wire or acrylic cage")
	fs.BoolVar(&tickets, "tickets", mskeDefaultTickets, "include front ticket dispenser and coin box")
	fs.StringVar(&theme, "theme", mskeDefaultTheme, "material palette `theme`: boardwalk, neon, vintage, or carnival (empty uses style default)")
	fs.Int64Var(&seed, "seed", mskeDefaultSeed, "deterministic PRNG `seed` for ball placement and score display")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skee takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skee needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "classic", "neon", "vintage", "double", "compact", "carnival":
		default:
			return clikit.Usagef("-style must be classic, neon, vintage, double, compact, or carnival, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mskeMinScale || scale > mskeMaxScale {
			return clikit.Usagef("-scale must be finite and in [%v, %v], got %v", mskeMinScale, mskeMaxScale, scale)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < mskeMinLength || length > mskeMaxLength)) {
			return clikit.Usagef("-length must be 0 or finite in [%v, %v], got %v", mskeMinLength, mskeMaxLength, length)
		}

		if balls < mskeMinBalls || balls > mskeMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mskeMinBalls, mskeMaxBalls, balls)
		}

		themeNorm := strings.ToLower(strings.TrimSpace(theme))
		if themeNorm != "" {
			switch themeNorm {
			case "boardwalk", "neon", "vintage", "carnival":
			default:
				return clikit.Usagef("-theme must be boardwalk, neon, vintage, or carnival, got %q", theme)
			}
		}

		opts := mskeOptions{
			Preset:  presetNorm,
			Scale:   scale,
			Length:  length,
			Balls:   balls,
			Cage:    cage,
			Tickets: tickets,
			Theme:   themeNorm,
			Seed:    seed,
		}

		rep, err := mskeWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskeResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshskee"},
			mskeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, lanes=%d, length=%.2fm, scale=%.2f, balls=%d, cage=%t, tickets=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Lanes, rep.Length, rep.Scale,
				rep.Balls, rep.Cage, rep.Tickets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mskeRNG struct {
	state uint64
}

func mskeNewRNG(seed int64) *mskeRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mskeRNG{state: s}
}

func (r *mskeRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mskeRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mskeRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Geometry accumulator
// -----------------------------------------------------------------------------

type mskeSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mskeParts struct {
	wood    *mskeSubmesh
	cork    *mskeSubmesh
	rings   *mskeSubmesh
	cage    *mskeSubmesh
	marquee *mskeSubmesh
	balls   *mskeSubmesh
	chrome  *mskeSubmesh
}

func mskeNewParts() *mskeParts {
	return &mskeParts{
		wood:    &mskeSubmesh{},
		cork:    &mskeSubmesh{},
		rings:   &mskeSubmesh{},
		cage:    &mskeSubmesh{},
		marquee: &mskeSubmesh{},
		balls:   &mskeSubmesh{},
		chrome:  &mskeSubmesh{},
	}
}

func (mp *mskeParts) scaleAll(s float64) {
	if s == 1.0 {
		return
	}
	fs := float32(s)
	for _, sm := range []*mskeSubmesh{mp.wood, mp.cork, mp.rings, mp.cage, mp.marquee, mp.balls, mp.chrome} {
		for i := range sm.positions {
			sm.positions[i].X *= fs
			sm.positions[i].Y *= fs
			sm.positions[i].Z *= fs
		}
	}
}

func (sm *mskeSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mskeSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mskeSubmesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx, ny, nz := mskeCrossNorm(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	i0 := sm.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, uv0[0], uv0[1])
	i1 := sm.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uv1[0], uv1[1])
	i2 := sm.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uv2[0], uv2[1])
	i3 := sm.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, uv3[0], uv3[1])
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned box spanning [x0, x1] x [y0, y1] x [z0, z1].
func (sm *mskeSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx <= 1e-6 || dy <= 1e-6 || dz <= 1e-6 {
		return
	}
	// +Z face
	sm.addQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// -Z face
	sm.addQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// +X face
	sm.addQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// -X face
	sm.addQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// +Y face
	sm.addQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// -Y face
	sm.addQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

// addPrismYZ extrudes a convex 4-corner YZ quad across [x0, x1].
// Quad corners (y, z) must be ordered counter-clockwise when viewed from +X.
func (sm *mskeSubmesh) addPrismYZ(x0, x1 float64, pts [4][2]float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if x1-x0 <= 1e-6 {
		return
	}
	// +X cap (CCW from +X: p0, p1, p2, p3)
	sm.addQuad(
		[3]float64{x1, pts[0][0], pts[0][1]},
		[3]float64{x1, pts[1][0], pts[1][1]},
		[3]float64{x1, pts[2][0], pts[2][1]},
		[3]float64{x1, pts[3][0], pts[3][1]},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
	)
	// -X cap (CCW from -X: p3, p2, p1, p0)
	sm.addQuad(
		[3]float64{x0, pts[3][0], pts[3][1]},
		[3]float64{x0, pts[2][0], pts[2][1]},
		[3]float64{x0, pts[1][0], pts[1][1]},
		[3]float64{x0, pts[0][0], pts[0][1]},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
	)
	// Side walls around the perimeter.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		sm.addQuad(
			[3]float64{x0, pts[i][0], pts[i][1]},
			[3]float64{x1, pts[i][0], pts[i][1]},
			[3]float64{x1, pts[j][0], pts[j][1]},
			[3]float64{x0, pts[j][0], pts[j][1]},
			[2]float64{0, 0}, [2]float64{x1 - x0, 0}, [2]float64{x1 - x0, 1}, [2]float64{0, 1},
		)
	}
}

// addCylinderY adds a vertical capped cylinder centered at (cx, y0..y0+h, cz).
func (sm *mskeSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, h float64, segs int) {
	if h <= 1e-6 || segs < 3 {
		return
	}
	y1 := y0 + h
	// Side wall
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p2 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p3 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		// Outward winding: swap p1 and p3 so normal faces radially outward.
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		sm.addQuad(p0, p3, p2, p1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
	// Top cap (+Y)
	topCenter := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		v0 := sm.addVertex(cx+rTop*math.Cos(a0), y1, cz+rTop*math.Sin(a0), 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := sm.addVertex(cx+rTop*math.Cos(a1), y1, cz+rTop*math.Sin(a1), 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		sm.addTri(topCenter, v1, v0)
	}
	// Bottom cap (-Y)
	botCenter := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		v0 := sm.addVertex(cx+rBot*math.Cos(a0), y0, cz+rBot*math.Sin(a0), 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := sm.addVertex(cx+rBot*math.Cos(a1), y0, cz+rBot*math.Sin(a1), 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		sm.addTri(botCenter, v0, v1)
	}
}

// addSphere appends a smooth UV sphere centered at (cx, cy, cz).
func (sm *mskeSubmesh) addSphere(cx, cy, cz, radius float64, rings, slices int) {
	if radius <= 1e-6 || rings < 3 || slices < 4 {
		return
	}
	base := uint32(len(sm.positions))
	stride := uint32(slices + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= slices; s++ {
			u := float64(s) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			sm.addVertex(cx+radius*nx, cy+radius*ny, cz+radius*nz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < slices; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				sm.addTri(i0, i1, i2)
			}
			if r < rings-1 {
				sm.addTri(i1, i3, i2)
			}
		}
	}
}

// mskeFrame represents a local right-handed 3D frame (Origin, Right, Up, Normal).
type mskeFrame struct {
	origin [3]float64
	right  [3]float64
	up     [3]float64
	normal [3]float64
}

func (f mskeFrame) point(u, v, w float64) [3]float64 {
	return [3]float64{
		f.origin[0] + u*f.right[0] + v*f.up[0] + w*f.normal[0],
		f.origin[1] + u*f.right[1] + v*f.up[1] + w*f.normal[1],
		f.origin[2] + u*f.right[2] + v*f.up[2] + w*f.normal[2],
	}
}

// addRingOnFrame builds a raised 3D annular scoring ring on a tilted local frame.
func (sm *mskeSubmesh) addRingOnFrame(f mskeFrame, cu, cv, rInner, rOuter, wBase, wTop float64, segs int) {
	if rOuter <= rInner+1e-6 || wTop <= wBase+1e-6 || segs < 6 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer wall
		ob0 := f.point(cu+rOuter*c0, cv+rOuter*s0, wBase)
		ob1 := f.point(cu+rOuter*c1, cv+rOuter*s1, wBase)
		ot1 := f.point(cu+rOuter*c1, cv+rOuter*s1, wTop)
		ot0 := f.point(cu+rOuter*c0, cv+rOuter*s0, wTop)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		sm.addQuad(ob0, ob1, ot1, ot0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})

		// Inner wall (facing center)
		ib0 := f.point(cu+rInner*c0, cv+rInner*s0, wBase)
		ib1 := f.point(cu+rInner*c1, cv+rInner*s1, wBase)
		it1 := f.point(cu+rInner*c1, cv+rInner*s1, wTop)
		it0 := f.point(cu+rInner*c0, cv+rInner*s0, wTop)
		sm.addQuad(ib1, ib0, it0, it1, [2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})

		// Top rim (facing +normal)
		sm.addQuad(ot0, ot1, it1, it0, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0}, [2]float64{u0, 0})
	}
}

// addRecessedDiscOnFrame adds a circular disc facing +normal on the local frame.
func (sm *mskeSubmesh) addRecessedDiscOnFrame(f mskeFrame, cu, cv, radius, w float64, segs int) {
	if radius <= 1e-6 || segs < 6 {
		return
	}
	c := f.point(cu, cv, w)
	centerIdx := sm.addVertex(c[0], c[1], c[2], f.normal[0], f.normal[1], f.normal[2], 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := f.point(cu+radius*math.Cos(a0), cv+radius*math.Sin(a0), w)
		p1 := f.point(cu+radius*math.Cos(a1), cv+radius*math.Sin(a1), w)
		v0 := sm.addVertex(p0[0], p0[1], p0[2], f.normal[0], f.normal[1], f.normal[2], 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := sm.addVertex(p1[0], p1[1], p1[2], f.normal[0], f.normal[1], f.normal[2], 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		sm.addTri(centerIdx, v0, v1)
	}
}

func mskeCrossNorm(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	nx := ay*bz - az*by
	ny := az*bx - ax*bz
	nz := ax*by - ay*bx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

// -----------------------------------------------------------------------------
// Theme palettes & materials
// -----------------------------------------------------------------------------

type mskePalette struct {
	woodColor      [3]float64
	woodRough      float32
	corkColor      [3]float64
	corkRough      float32
	ringColor      [3]float64
	cageColor      [3]float64
	cageRough      float32
	cageMetal      float32
	cageAlpha      float32
	marqueeColor   [3]float64
	marqueeGlow    float64
	ballColor      [3]float64
	chromeColor    [3]float64
	chromeMetal    float32
	chromeRough    float32
	useAcrylicCage bool
	hasNeonRails   bool
}

func mskeResolveTheme(preset, theme string) string {
	if theme != "" {
		return theme
	}
	switch preset {
	case "neon":
		return "neon"
	case "vintage":
		return "vintage"
	case "carnival":
		return "carnival"
	default:
		return "boardwalk"
	}
}

func mskeBuildPalette(preset, theme string) mskePalette {
	var p mskePalette
	switch theme {
	case "neon":
		p = mskePalette{
			woodColor:      [3]float64{0.08, 0.09, 0.14},
			woodRough:      0.34,
			corkColor:      [3]float64{0.14, 0.16, 0.24},
			corkRough:      0.58,
			ringColor:      [3]float64{0.92, 0.14, 0.56},
			cageColor:      [3]float64{0.18, 0.44, 0.62},
			cageRough:      0.14,
			cageMetal:      0.08,
			cageAlpha:      1.0,
			marqueeColor:   [3]float64{0.12, 0.90, 1.00},
			marqueeGlow:    2.2,
			ballColor:      [3]float64{0.95, 0.30, 0.72},
			chromeColor:    [3]float64{0.78, 0.82, 0.88},
			chromeMetal:    0.92,
			chromeRough:    0.18,
			useAcrylicCage: true,
			hasNeonRails:   true,
		}
	case "vintage":
		p = mskePalette{
			woodColor:      [3]float64{0.34, 0.19, 0.09},
			woodRough:      0.52,
			corkColor:      [3]float64{0.58, 0.43, 0.25},
			corkRough:      0.80,
			ringColor:      [3]float64{0.68, 0.16, 0.12},
			cageColor:      [3]float64{0.20, 0.19, 0.17},
			cageRough:      0.48,
			cageMetal:      0.78,
			cageAlpha:      1.0,
			marqueeColor:   [3]float64{1.00, 0.78, 0.36},
			marqueeGlow:    1.6,
			ballColor:      [3]float64{0.72, 0.50, 0.24},
			chromeColor:    [3]float64{0.76, 0.60, 0.26}, // Warm vintage brass
			chromeMetal:    0.86,
			chromeRough:    0.28,
			useAcrylicCage: false,
			hasNeonRails:   false,
		}
	case "carnival":
		p = mskePalette{
			woodColor:      [3]float64{0.74, 0.13, 0.14},
			woodRough:      0.40,
			corkColor:      [3]float64{0.72, 0.56, 0.34},
			corkRough:      0.74,
			ringColor:      [3]float64{0.96, 0.78, 0.16},
			cageColor:      [3]float64{0.22, 0.24, 0.28},
			cageRough:      0.42,
			cageMetal:      0.82,
			cageAlpha:      1.0,
			marqueeColor:   [3]float64{1.00, 0.88, 0.46},
			marqueeGlow:    2.0,
			ballColor:      [3]float64{0.92, 0.86, 0.68},
			chromeColor:    [3]float64{0.82, 0.83, 0.86},
			chromeMetal:    0.90,
			chromeRough:    0.20,
			useAcrylicCage: false,
			hasNeonRails:   false,
		}
	default: // boardwalk
		p = mskePalette{
			woodColor:      [3]float64{0.46, 0.26, 0.12},
			woodRough:      0.42,
			corkColor:      [3]float64{0.68, 0.53, 0.34},
			corkRough:      0.76,
			ringColor:      [3]float64{0.80, 0.14, 0.14},
			cageColor:      [3]float64{0.18, 0.20, 0.22},
			cageRough:      0.44,
			cageMetal:      0.82,
			cageAlpha:      1.0,
			marqueeColor:   [3]float64{1.00, 0.82, 0.32},
			marqueeGlow:    1.9,
			ballColor:      [3]float64{0.78, 0.58, 0.30},
			chromeColor:    [3]float64{0.80, 0.82, 0.86},
			chromeMetal:    0.90,
			chromeRough:    0.20,
			useAcrylicCage: false,
			hasNeonRails:   false,
		}
	}
	if preset == "neon" {
		p.useAcrylicCage = true
		p.hasNeonRails = true
	}
	return p
}

// -----------------------------------------------------------------------------
// Procedural Skee-Ball Alley Builder
// -----------------------------------------------------------------------------

func mskeBuild(opts mskeOptions) (*scenemodel.Built, mskeReport, error) {
	laneLen := opts.Length
	if laneLen == 0 {
		if opts.Preset == "compact" {
			laneLen = mskeCompactLength
		} else {
			laneLen = mskeClassicLength
		}
	}
	theme := mskeResolveTheme(opts.Preset, opts.Theme)
	pal := mskeBuildPalette(opts.Preset, theme)
	rng := mskeNewRNG(opts.Seed)
	mp := mskeNewParts()

	lanes := 1
	if opts.Preset == "double" {
		lanes = 2
	}

	alleyW := 0.78
	laneGap := 0.04
	if lanes == 1 {
		mskeBuildSingleLane(mp, 0.0, laneLen, alleyW, opts, pal, rng, opts.Balls, true)
	} else {
		offset := (alleyW + laneGap) * 0.5
		leftBalls := opts.Balls / 2
		rightBalls := opts.Balls - leftBalls
		mskeBuildSingleLane(mp, -offset, laneLen, alleyW, opts, pal, rng, leftBalls, false)
		mskeBuildSingleLane(mp, +offset, laneLen, alleyW, opts, pal, rng, rightBalls, false)
		mskeBuildSharedDoubleMarquee(mp, offset, laneLen, alleyW, rng)
		// Linking bridge beams between twin cabinets.
		zBack := -laneLen * 0.5
		zFront := laneLen * 0.5
		mp.wood.addBox(-laneGap*0.6, 0.04, zBack+0.08, laneGap*0.6, 0.84, zBack+0.68)
		mp.wood.addBox(-laneGap*0.6, 0.04, zFront-0.42, laneGap*0.6, 0.74, zFront-0.08)
	}

	mp.scaleAll(opts.Scale)

	// Build PBR materials for the 7 distinct material slots.
	woodMat := scenemodel.Material{
		Name:               "skee_cabinet_wood",
		BaseColor:          math3d.Vec4{X: float32(pal.woodColor[0]), Y: float32(pal.woodColor[1]), Z: float32(pal.woodColor[2]), W: 1.0},
		Roughness:          pal.woodRough,
		Metallic:           0.04,
		Clearcoat:          0.35,
		ClearcoatRoughness: 0.18,
	}
	corkMat := scenemodel.Material{
		Name:      "skee_ramp_cork",
		BaseColor: math3d.Vec4{X: float32(pal.corkColor[0]), Y: float32(pal.corkColor[1]), Z: float32(pal.corkColor[2]), W: 1.0},
		Roughness: pal.corkRough,
		Metallic:  0.0,
	}
	ringsMat := scenemodel.Material{
		Name:               "skee_target_rings",
		BaseColor:          math3d.Vec4{X: float32(pal.ringColor[0]), Y: float32(pal.ringColor[1]), Z: float32(pal.ringColor[2]), W: 1.0},
		Roughness:          0.30,
		Metallic:           0.05,
		Clearcoat:          0.40,
		ClearcoatRoughness: 0.12,
	}
	cageMat := scenemodel.Material{
		Name:      "skee_cage",
		BaseColor: math3d.Vec4{X: float32(pal.cageColor[0]), Y: float32(pal.cageColor[1]), Z: float32(pal.cageColor[2]), W: pal.cageAlpha},
		Roughness: pal.cageRough,
		Metallic:  pal.cageMetal,
	}
	if pal.useAcrylicCage {
		cageMat.Clearcoat = 0.80
		cageMat.ClearcoatRoughness = 0.06
	}
	marqueeMat := scenemodel.Material{
		Name:               "skee_marquee_emissive",
		BaseColor:          math3d.Vec4{X: float32(pal.marqueeColor[0]), Y: float32(pal.marqueeColor[1]), Z: float32(pal.marqueeColor[2]), W: 1.0},
		Roughness:          0.16,
		Metallic:           0.0,
		Clearcoat:          0.45,
		ClearcoatRoughness: 0.10,
		Emissive: math3d.Vec3{
			X: float32(pal.marqueeColor[0] * pal.marqueeGlow),
			Y: float32(pal.marqueeColor[1] * pal.marqueeGlow),
			Z: float32(pal.marqueeColor[2] * pal.marqueeGlow),
		},
	}
	ballsMat := scenemodel.Material{
		Name:               "skee_balls",
		BaseColor:          math3d.Vec4{X: float32(pal.ballColor[0]), Y: float32(pal.ballColor[1]), Z: float32(pal.ballColor[2]), W: 1.0},
		Roughness:          0.22,
		Metallic:           0.02,
		Clearcoat:          0.65,
		ClearcoatRoughness: 0.08,
	}
	chromeMat := scenemodel.Material{
		Name:      "skee_chrome_hardware",
		BaseColor: math3d.Vec4{X: float32(pal.chromeColor[0]), Y: float32(pal.chromeColor[1]), Z: float32(pal.chromeColor[2]), W: 1.0},
		Roughness: pal.chromeRough,
		Metallic:  pal.chromeMetal,
	}

	entries := []struct {
		sm  *mskeSubmesh
		mat scenemodel.Material
	}{
		{mp.wood, woodMat},
		{mp.cork, corkMat},
		{mp.rings, ringsMat},
		{mp.cage, cageMat},
		{mp.marquee, marqueeMat},
		{mp.balls, ballsMat},
		{mp.chrome, chromeMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("skeeball_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mskeReport{}, fmt.Errorf("gen mesh skee: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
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

	rep := mskeReport{
		Preset:    opts.Preset,
		Theme:     theme,
		Scale:     opts.Scale,
		Length:    mskeRound4(laneLen * opts.Scale),
		Lanes:     lanes,
		Balls:     opts.Balls,
		Cage:      opts.Cage,
		Tickets:   opts.Tickets,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mskeCleanVec3(bMin),
		BoundsMax: mskeCleanVec3(bMax),
	}
	return built, rep, nil
}

func mskeBuildSingleLane(
	mp *mskeParts,
	cx, laneLen, alleyW float64,
	opts mskeOptions,
	pal mskePalette,
	rng *mskeRNG,
	ballCount int,
	buildOwnMarquee bool,
) {
	halfW := alleyW * 0.5
	railT := 0.055
	innerHalfW := halfW - railT

	zBack := -laneLen * 0.5
	zFront := laneLen * 0.5
	backboxDepth := math.Min(0.74, laneLen*0.30)
	zTargetFront := zBack + backboxDepth
	jumpLen := math.Min(0.36, laneLen*0.14)
	zJumpStart := zTargetFront + jumpLen
	zRampFront := zFront - 0.06

	footH := 0.04
	rampFrontY := 0.74
	rampJumpStartY := 0.79
	rampJumpTipY := 0.93

	// 1. Leveler feet grounded cleanly at y = 0.0..footH.
	footZs := []float64{zBack + 0.12, zTargetFront, (zTargetFront + zFront) * 0.5, zFront - 0.12}
	for _, fz := range footZs {
		mp.chrome.addCylinderY(cx-halfW+0.06, 0.0, fz, 0.032, 0.026, footH, 10)
		mp.chrome.addCylinderY(cx+halfW-0.06, 0.0, fz, 0.032, 0.026, footH, 10)
	}

	// 2. Lower wooden cabinet base & front/back plinth panels.
	// Rear target cabinet box (supports target board and marquee).
	mp.wood.addBox(cx-halfW, footH, zBack, cx+halfW, 0.92, zTargetFront)
	// Rear backwall rising behind target board up to marquee base.
	mp.wood.addBox(cx-halfW, 0.92, zBack, cx+halfW, 1.92, zBack+0.06)
	// Side wing panels of the target backbox.
	mp.wood.addBox(cx-halfW, 0.92, zBack+0.06, cx-innerHalfW, 1.56, zTargetFront)
	mp.wood.addBox(cx+innerHalfW, 0.92, zBack+0.06, cx+halfW, 1.56, zTargetFront)

	// Under-ramp wooden cabinet apron (front support pedestal + enclosed body).
	mp.wood.addBox(cx-halfW+0.02, footH, zTargetFront, cx+halfW-0.02, rampFrontY-0.04, zFront)
	// Front bumper bolster rail at player end.
	mp.wood.addBox(cx-halfW, rampFrontY-0.06, zRampFront, cx+halfW, rampFrontY+0.06, zFront)
	// Chrome corner guards on the front apron.
	mp.chrome.addBox(cx-halfW-0.006, rampFrontY-0.07, zFront-0.05, cx-halfW+0.015, rampFrontY+0.07, zFront+0.008)
	mp.chrome.addBox(cx+halfW-0.015, rampFrontY-0.07, zFront-0.05, cx+halfW+0.006, rampFrontY+0.07, zFront+0.008)

	// Side wooden lane rails along the roll ramp.
	railPts := [4][2]float64{
		{rampFrontY - 0.04, zRampFront},
		{rampFrontY + 0.12, zRampFront},
		{rampJumpTipY + 0.05, zTargetFront},
		{rampFrontY - 0.04, zTargetFront},
	}
	mp.wood.addPrismYZ(cx-halfW, cx-innerHalfW, railPts)
	mp.wood.addPrismYZ(cx+innerHalfW, cx+halfW, railPts)

	// Optional neon LED rail strips along both lane rails.
	if pal.hasNeonRails {
		stripPts := [4][2]float64{
			{rampFrontY + 0.12, zRampFront - 0.02},
			{rampFrontY + 0.145, zRampFront - 0.02},
			{rampJumpTipY + 0.075, zTargetFront + 0.02},
			{rampJumpTipY + 0.05, zTargetFront + 0.02},
		}
		mp.marquee.addPrismYZ(cx-halfW+0.012, cx-innerHalfW-0.012, stripPts)
		mp.marquee.addPrismYZ(cx+innerHalfW+0.012, cx+halfW-0.012, stripPts)
	}

	// 3. Cork/felt roll ramp surface (gently inclined).
	rampThick := 0.035
	rampPts := [4][2]float64{
		{rampFrontY - rampThick, zRampFront},
		{rampFrontY, zRampFront},
		{rampJumpStartY, zJumpStart},
		{rampJumpStartY - rampThick, zJumpStart},
	}
	mp.cork.addPrismYZ(cx-innerHalfW, cx+innerHalfW, rampPts)

	// 4. Curved launch jump lip (smooth quadratic spline from zJumpStart to zTargetFront).
	jumpSegs := 10
	for i := 0; i < jumpSegs; i++ {
		t0 := float64(i) / float64(jumpSegs)
		t1 := float64(i+1) / float64(jumpSegs)
		z0 := zJumpStart + (zTargetFront-zJumpStart)*t0
		z1 := zJumpStart + (zTargetFront-zJumpStart)*t1
		y0 := rampJumpStartY + (rampJumpTipY-rampJumpStartY)*(t0*t0)
		y1 := rampJumpStartY + (rampJumpTipY-rampJumpStartY)*(t1*t1)
		segPts := [4][2]float64{
			{y0 - rampThick, z0},
			{y0, z0},
			{y1, z1},
			{y1 - rampThick, z1},
		}
		mp.cork.addPrismYZ(cx-innerHalfW, cx+innerHalfW, segPts)
	}

	// 5. Sloped cork target board + concentric scoring target rings (10/20/30/40/50/100).
	tbBotZ := zTargetFront - 0.05
	tbBotY := 0.90
	tbTopZ := zBack + 0.09
	tbTopY := 1.54
	tbThick := 0.03
	tbPts := [4][2]float64{
		{tbBotY - tbThick, tbBotZ},
		{tbBotY, tbBotZ},
		{tbTopY, tbTopZ},
		{tbTopY - tbThick, tbTopZ},
	}
	mp.cork.addPrismYZ(cx-innerHalfW, cx+innerHalfW, tbPts)

	// Compute orthonormal frame lying flush on the sloped target board.
	upY := tbTopY - tbBotY
	upZ := tbTopZ - tbBotZ
	upLen := math.Sqrt(upY*upY + upZ*upZ)
	upVec := [3]float64{0, upY / upLen, upZ / upLen}
	rightVec := [3]float64{1, 0, 0}
	// Normal = Right x Up -> points forward (+Z) and upward (+Y).
	nx, ny, nz := mskeCrossNorm(rightVec[0], rightVec[1], rightVec[2], upVec[0], upVec[1], upVec[2])
	targetFrame := mskeFrame{
		origin: [3]float64{cx, tbBotY, tbBotZ},
		right:  rightVec,
		up:     upVec,
		normal: [3]float64{nx, ny, nz},
	}

	// Main concentric scoring rings (10, 20, 30, 40, 50) centered on the target board.
	ringCenterV := upLen * 0.44
	ringSpecs := []struct {
		rInner float64
		rOuter float64
		height float64
	}{
		{0.238, 0.258, 0.030}, // 10-point outer ring
		{0.188, 0.208, 0.032}, // 20-point ring
		{0.140, 0.158, 0.034}, // 30-point ring
		{0.094, 0.110, 0.036}, // 40-point ring
		{0.048, 0.062, 0.040}, // 50-point center pocket
	}
	for _, rs := range ringSpecs {
		mp.rings.addRingOnFrame(targetFrame, 0.0, ringCenterV, rs.rInner, rs.rOuter, 0.0, rs.height, 24)
	}
	// Dark recessed center 50-point pocket floor.
	mp.cage.addRecessedDiscOnFrame(targetFrame, 0.0, ringCenterV, 0.047, 0.005, 18)

	// Twin upper-corner 100-point pockets.
	cornerU := innerHalfW * 0.62
	cornerV := upLen * 0.80
	for _, sign := range []float64{-1.0, 1.0} {
		mp.rings.addRingOnFrame(targetFrame, sign*cornerU, cornerV, 0.042, 0.056, 0.0, 0.042, 20)
		mp.cage.addRecessedDiscOnFrame(targetFrame, sign*cornerU, cornerV, 0.041, 0.005, 16)
	}

	// 6. Right-side wooden ball return chute & front catch trough.
	chuteX0 := cx + halfW
	chuteX1 := cx + halfW + 0.088
	chuteBackY := 0.82
	chuteFrontY := 0.68
	chuteFloorPts := [4][2]float64{
		{chuteFrontY - 0.02, zFront - 0.08},
		{chuteFrontY, zFront - 0.08},
		{chuteBackY, zTargetFront},
		{chuteBackY - 0.02, zTargetFront},
	}
	mp.wood.addPrismYZ(chuteX0, chuteX1, chuteFloorPts)
	// Outer lip wall of return chute so balls stay cradled.
	chuteWallPts := [4][2]float64{
		{chuteFrontY - 0.02, zFront - 0.08},
		{chuteFrontY + 0.055, zFront - 0.08},
		{chuteBackY + 0.055, zTargetFront},
		{chuteBackY - 0.02, zTargetFront},
	}
	mp.wood.addPrismYZ(chuteX1-0.016, chuteX1, chuteWallPts)
	// Front catch pocket stopper plate (chrome gate).
	mp.chrome.addBox(chuteX0, chuteFrontY-0.02, zFront-0.095, chuteX1, chuteFrontY+0.065, zFront-0.072)

	// 7. Protective target cage (when -cage is true).
	if opts.Cage {
		mskeBuildTargetCage(mp, cx, halfW, zBack, zTargetFront, pal.useAcrylicCage)
	}

	// 8. Overhead marquee scoreboard (single lanes, or carnival awning).
	if buildOwnMarquee {
		mskeBuildSingleMarquee(mp, cx, halfW, zBack, zTargetFront, opts.Preset, rng)
	}

	// 9. Ticket dispenser & coin box on front apron (when -tickets is true).
	if opts.Tickets {
		mskeBuildCoinAndTickets(mp, cx, zFront, rampFrontY)
	}

	// 10. Skee-balls in return chute and rolling on the ramp.
	if ballCount > 0 {
		mskeBuildBalls(mp, cx, halfW, innerHalfW, zFront, zJumpStart, zTargetFront, rampFrontY, rampJumpStartY, chuteFrontY, chuteBackY, ballCount, rng)
	}
}

func mskeBuildTargetCage(mp *mskeParts, cx, halfW, zBack, zTargetFront float64, acrylic bool) {
	zCageFront := zTargetFront + 0.12
	zCageBack := zBack + 0.05
	yBot := 0.92
	yTop := 1.92
	postR := 0.014

	// Vertical corner and mid-span frame posts.
	for _, sx := range []float64{-halfW + 0.018, halfW - 0.018} {
		mp.chrome.addCylinderY(cx+sx, yBot, zCageFront, postR, postR, yTop-yBot, 8)
		mp.chrome.addCylinderY(cx+sx, yBot, zCageBack, postR, postR, yTop-yBot, 8)
	}
	// Top perimeter frame bars.
	mp.chrome.addBox(cx-halfW+0.01, yTop-0.024, zCageFront-0.014, cx+halfW-0.01, yTop, zCageFront+0.014)
	mp.chrome.addBox(cx-halfW+0.01, yTop-0.024, zCageBack, cx-halfW+0.034, yTop, zCageFront)
	mp.chrome.addBox(cx+halfW-0.034, yTop-0.024, zCageBack, cx+halfW-0.01, yTop, zCageFront)

	if acrylic {
		// Modern sleek acrylic side shields and top baffle panel.
		panelT := 0.012
		mp.cage.addBox(cx-halfW+0.014, yBot+0.02, zCageBack+0.02, cx-halfW+0.014+panelT, yTop-0.02, zCageFront-0.01)
		mp.cage.addBox(cx+halfW-0.014-panelT, yBot+0.02, zCageBack+0.02, cx+halfW-0.014, yTop-0.02, zCageFront-0.01)
		mp.cage.addBox(cx-halfW+0.02, yTop-0.018, zCageBack+0.02, cx+halfW-0.02, yTop-0.006, zCageFront-0.01)
		return
	}

	// Classic wire netting grid on left, right, and top.
	wireR := 0.0045
	hRows := 7
	vCols := 5
	for _, sideX := range []float64{cx - halfW + 0.018, cx + halfW - 0.018} {
		for r := 1; r < hRows; r++ {
			t := float64(r) / float64(hRows)
			y := yBot + t*(yTop-yBot)
			mp.cage.addBox(sideX-wireR, y-wireR, zCageBack+0.01, sideX+wireR, y+wireR, zCageFront-0.01)
		}
		for c := 1; c < vCols; c++ {
			t := float64(c) / float64(vCols)
			z := zCageBack + t*(zCageFront-zCageBack)
			mp.cage.addBox(sideX-wireR, yBot+0.01, z-wireR, sideX+wireR, yTop-0.01, z+wireR)
		}
	}
	// Top netting grid bars.
	topCols := 5
	for c := 1; c < topCols; c++ {
		t := float64(c) / float64(topCols)
		x := (cx - halfW + 0.02) + t*(2*halfW-0.04)
		mp.cage.addBox(x-wireR, yTop-0.016, zCageBack+0.01, x+wireR, yTop-0.008, zCageFront-0.01)
	}
	for r := 1; r < vCols; r++ {
		t := float64(r) / float64(vCols)
		z := zCageBack + t*(zCageFront-zCageBack)
		mp.cage.addBox(cx-halfW+0.02, yTop-0.016, z-wireR, cx+halfW-0.02, yTop-0.008, z+wireR)
	}
}

func mskeBuildSingleMarquee(mp *mskeParts, cx, halfW, zBack, zTargetFront float64, preset string, rng *mskeRNG) {
	yBot := 1.92
	yTop := 2.34
	if preset == "classic" {
		yTop = 2.40
	} else if preset == "compact" {
		yTop = 2.26
	}
	zFront := zBack + 0.24

	// Overhead wooden/metal marquee header box.
	mp.wood.addBox(cx-halfW, yBot, zBack, cx+halfW, yTop, zFront)
	// Emissive marquee fascia panel on front face.
	mp.marquee.addBox(cx-halfW+0.045, yBot+0.045, zFront, cx+halfW-0.045, yTop-0.045, zFront+0.018)

	// Scoreboard sub-panel with 3 glowing 7-segment LED digits below the marquee header.
	sbY0 := yBot - 0.16
	sbY1 := yBot
	sbZ := zBack + 0.20
	mp.wood.addBox(cx-halfW+0.04, sbY0, zBack+0.05, cx+halfW-0.04, sbY1, sbZ)
	score := (rng.intn(7) + 2) * 100
	score += rng.intn(9) * 10
	mskeAddScoreDigits(mp.marquee, cx, (sbY0+sbY1)*0.5, sbZ+0.008, score, 0.085)

	// Carnival preset: festive striped pitched fairground awning + emissive bulbs.
	if preset == "carnival" {
		awnFrontZ := zTargetFront + 0.28
		awnFrontY := yBot + 0.04
		awnBackY := yTop + 0.08
		stripes := 6
		wSpan := 2.0 * (halfW + 0.04)
		xStart := cx - halfW - 0.04
		stripeW := wSpan / float64(stripes)
		awnPts := [4][2]float64{
			{awnFrontY - 0.03, awnFrontZ},
			{awnFrontY, awnFrontZ},
			{awnBackY, zBack},
			{awnBackY - 0.03, zBack},
		}
		for i := 0; i < stripes; i++ {
			sx0 := xStart + float64(i)*stripeW
			sx1 := sx0 + stripeW
			if i%2 == 0 {
				mp.wood.addPrismYZ(sx0, sx1, awnPts)
			} else {
				mp.rings.addPrismYZ(sx0, sx1, awnPts)
			}
		}
		// Warm emissive marquee bulbs along the front awning valance.
		bulbCount := 7
		for i := 0; i < bulbCount; i++ {
			t := float64(i) / float64(bulbCount-1)
			bx := (cx - halfW) + t*(2.0*halfW)
			mp.marquee.addSphere(bx, awnFrontY-0.025, awnFrontZ+0.012, 0.018, 6, 8)
		}
	}
}

func mskeBuildSharedDoubleMarquee(mp *mskeParts, offset, laneLen, alleyW float64, rng *mskeRNG) {
	halfTotalW := offset + alleyW*0.5
	zBack := -laneLen * 0.5
	zFront := zBack + 0.26
	yBot := 1.92
	yTop := 2.46

	// Wide shared prize marquee header spanning both alleys.
	mp.wood.addBox(-halfTotalW, yBot, zBack, halfTotalW, yTop, zFront)
	mp.marquee.addBox(-halfTotalW+0.06, yBot+0.06, zFront, halfTotalW-0.06, yTop-0.06, zFront+0.02)
	// Decorative chrome top crown trim bar.
	mp.chrome.addBox(-halfTotalW-0.02, yTop, zBack-0.01, halfTotalW+0.02, yTop+0.035, zFront+0.02)

	// Per-lane digital scoreboard panels underneath the shared marquee.
	sbY0 := yBot - 0.16
	sbY1 := yBot
	sbZ := zBack + 0.21
	for _, cx := range []float64{-offset, offset} {
		mp.wood.addBox(cx-alleyW*0.42, sbY0, zBack+0.05, cx+alleyW*0.42, sbY1, sbZ)
		score := (rng.intn(7) + 2) * 100
		score += rng.intn(9) * 10
		mskeAddScoreDigits(mp.marquee, cx, (sbY0+sbY1)*0.5, sbZ+0.008, score, 0.082)
	}
}

// mskeAddScoreDigits renders a 3-digit 7-segment LED score centered at (cx, cy, z).
func mskeAddScoreDigits(sm *mskeSubmesh, cx, cy, z float64, score int, digitH float64) {
	if score < 0 {
		score = 0
	}
	if score > 999 {
		score = 999
	}
	digits := [3]int{(score / 100) % 10, (score / 10) % 10, score % 10}
	digitW := digitH * 0.54
	spacing := digitW * 1.45
	barT := digitH * 0.11
	depth := 0.012

	// 7-segment bitmask: bit0=top, bit1=topRight, bit2=botRight, bit3=bot, bit4=botLeft, bit5=topLeft, bit6=mid.
	masks := [10]uint8{
		0b0111111, // 0
		0b0000110, // 1
		0b1011011, // 2
		0b1001111, // 3
		0b1100110, // 4
		0b1101101, // 5
		0b1111101, // 6
		0b0000111, // 7
		0b1111111, // 8
		0b1101111, // 9
	}

	for idx, d := range digits {
		dx := cx + float64(idx-1)*spacing
		m := masks[d]
		hw := digitW * 0.5
		hh := digitH * 0.5
		ht := barT * 0.5
		if m&(1<<0) != 0 { // top
			sm.addBox(dx-hw, cy+hh-barT, z, dx+hw, cy+hh, z+depth)
		}
		if m&(1<<1) != 0 { // top-right
			sm.addBox(dx+hw-barT, cy, z, dx+hw, cy+hh, z+depth)
		}
		if m&(1<<2) != 0 { // bottom-right
			sm.addBox(dx+hw-barT, cy-hh, z, dx+hw, cy, z+depth)
		}
		if m&(1<<3) != 0 { // bottom
			sm.addBox(dx-hw, cy-hh, z, dx+hw, cy-hh+barT, z+depth)
		}
		if m&(1<<4) != 0 { // bottom-left
			sm.addBox(dx-hw, cy-hh, z, dx-hw+barT, cy, z+depth)
		}
		if m&(1<<5) != 0 { // top-left
			sm.addBox(dx-hw, cy, z, dx-hw+barT, cy+hh, z+depth)
		}
		if m&(1<<6) != 0 { // middle
			sm.addBox(dx-hw, cy-ht, z, dx+hw, cy+ht, z+depth)
		}
	}
}

func mskeBuildCoinAndTickets(mp *mskeParts, cx, zFront, rampFrontY float64) {
	// Coin box door on left-center of front apron.
	coinX := cx - 0.14
	coinY0 := 0.24
	coinY1 := 0.56
	mp.chrome.addBox(coinX-0.11, coinY0, zFront, coinX+0.11, coinY1, zFront+0.025)
	// Twin coin entry bezels.
	mp.wood.addBox(coinX-0.06, coinY1-0.10, zFront+0.025, coinX-0.015, coinY1-0.035, zFront+0.042)
	mp.wood.addBox(coinX+0.015, coinY1-0.10, zFront+0.025, coinX+0.06, coinY1-0.035, zFront+0.042)
	// Coin return pocket recess.
	mp.chrome.addBox(coinX-0.055, coinY0+0.04, zFront+0.025, coinX+0.055, coinY0+0.11, zFront+0.045)

	// Ticket dispenser assembly on right-center of front apron.
	tktX := cx + 0.15
	tktY0 := 0.30
	tktY1 := 0.54
	mp.chrome.addBox(tktX-0.095, tktY0, zFront, tktX+0.095, tktY1, zFront+0.028)
	// Ticket exit slot bezel.
	mp.wood.addBox(tktX-0.065, tktY0+0.09, zFront+0.028, tktX+0.065, tktY0+0.13, zFront+0.048)
	// Emerging redemption ticket strip (colored accent).
	mp.rings.addBox(tktX-0.026, tktY0+0.10, zFront+0.048, tktX+0.026, tktY0+0.115, zFront+0.088)
	// Upper coin/credit trim strip beneath front bolster.
	mp.chrome.addBox(cx-0.28, rampFrontY-0.14, zFront, cx+0.28, rampFrontY-0.10, zFront+0.018)
}

func mskeBuildBalls(
	mp *mskeParts,
	cx, halfW, innerHalfW, zFront, zJumpStart, zTargetFront, rampFrontY, rampJumpStartY, chuteFrontY, chuteBackY float64,
	count int,
	rng *mskeRNG,
) {
	ballR := 0.039
	// Place up to 7 balls queued in the right-side return chute, and up to 2 rolling on the ramp.
	rampBalls := 0
	if count >= 6 {
		rampBalls = 1
	}
	if count >= 8 {
		rampBalls = 2
	}
	chuteBalls := count - rampBalls

	chuteX := cx + halfW + 0.040
	chuteZFront := zFront - 0.14
	chuteZSpan := chuteZFront - zTargetFront
	for i := 0; i < chuteBalls; i++ {
		bz := chuteZFront - float64(i)*(ballR*2.15)
		if bz < zTargetFront+ballR {
			bz = zTargetFront + ballR
		}
		t := 0.0
		if chuteZSpan > 1e-6 {
			t = (chuteZFront - bz) / chuteZSpan
		}
		by := chuteFrontY + t*(chuteBackY-chuteFrontY) + ballR
		mp.balls.addSphere(chuteX, by, bz, ballR, 10, 14)
	}

	zRampFront := zFront - 0.06
	rampZSpan := zRampFront - zJumpStart
	for i := 0; i < rampBalls; i++ {
		t := 0.35 + float64(i)*0.38 + (rng.float64()-0.5)*0.08
		if t < 0.15 {
			t = 0.15
		}
		if t > 0.90 {
			t = 0.90
		}
		bz := zRampFront - t*rampZSpan
		by := rampFrontY + t*(rampJumpStartY-rampFrontY) + ballR
		bx := cx + (rng.float64()-0.5)*(innerHalfW*0.9)
		mp.balls.addSphere(bx, by, bz, ballR, 10, 14)
	}
}

// -----------------------------------------------------------------------------
// GLB export & helpers
// -----------------------------------------------------------------------------

func mskeWriteGLB(outPath string, opts mskeOptions) (mskeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mskeReport{}, errors.New("gen mesh skee: output path is required")
	}

	built, rep, err := mskeBuild(opts)
	if err != nil {
		return mskeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskeReport{}, fmt.Errorf("gen mesh skee: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskeReport{}, fmt.Errorf("gen mesh skee: mkdir: %w", err)
	}
	if err := mskeWriteFileAtomic(outPath, glbBytes); err != nil {
		return mskeReport{}, fmt.Errorf("gen mesh skee: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mskeWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskee-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

func mskeRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mskeCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mskeRound4(v[0]), mskeRound4(v[1]), mskeRound4(v[2])}
}
