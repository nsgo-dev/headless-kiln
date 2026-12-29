package meshbo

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

const (
	mbwlnDefaultStyle  = "retro"
	mbwlnDefaultWidth  = 2.0
	mbwlnDefaultDepth  = 8.5
	mbwlnDefaultHeight = 2.4
	mbwlnDefaultPins   = 10
	mbwlnDefaultBalls  = 4
	mbwlnDefaultLit    = true
	mbwlnDefaultSeed   = int64(1)
	mbwlnMinPins       = 0
	mbwlnMaxPins       = 10
	mbwlnMinBalls      = 0
	mbwlnMaxBalls      = 8
)

// mbwlnCommand builds the retro, cosmic-alley and vintage styles of kiln gen mesh bowling, the models kiln gen mesh bowlinglane made before it was merged into bowling.
var mbwlnCommand = &clikit.Command{
	Name:   "meshbowling",
	Define: mbwlnDefine,
}

type mbwlnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Pins   int
	Balls  int
	Lit    bool
	Seed   int64
}

type mbwlnReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pins      int        `json:"pins"`
	Balls     int        `json:"balls"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbwlnResult struct {
	clikit.Result
	mbwlnReport
}

func mbwlnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pins    int
		balls   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbwlnDefaultStyle, "bowling alley `style`: retro, cosmic, or vintage")
	fs.Float64Var(&width, "width", mbwlnDefaultWidth, "total lane bay `width` including gutters and ball return in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbwlnDefaultDepth, "lane section `depth` from approach to pinsetter back wall in meters (> 0)")
	fs.Float64Var(&height, "height", mbwlnDefaultHeight, "overhead masking unit and scoring console `height` in meters (> 0)")
	fs.IntVar(&pins, "pins", mbwlnDefaultPins, "number of standing ten-pin bowling `pins` in triangle rack (0..10)")
	fs.IntVar(&balls, "balls", mbwlnDefaultBalls, "number of bowling `balls` on the return rack (0..8)")
	fs.BoolVar(&lit, "lit", mbwlnDefaultLit, "enable backlit masking unit, neon gutter strips, foul light, and scoring monitor glow")
	fs.Int64Var(&seed, "seed", mbwlnDefaultSeed, "deterministic PRNG `seed` for bowling ball colors and subtle pin placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bowling takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bowling needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "retro", "cosmic", "vintage":
		default:
			return clikit.Usagef("-style must be retro, cosmic, or vintage, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if pins < mbwlnMinPins || pins > mbwlnMaxPins {
			return clikit.Usagef("-pins must be in [%d, %d], got %d", mbwlnMinPins, mbwlnMaxPins, pins)
		}
		if balls < mbwlnMinBalls || balls > mbwlnMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mbwlnMinBalls, mbwlnMaxBalls, balls)
		}

		opts := mbwlnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Pins:   pins,
			Balls:  balls,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbwlnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbwlnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbowling"},
			mbwlnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, pins=%d, balls=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Pins, rep.Balls, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Style Palette
// ============================================================================

type mbwlnRNG struct {
	state uint64
}

func mbwlnNewRNG(seed int64) *mbwlnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbwlnRNG{state: s}
}

func (r *mbwlnRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbwlnRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mbwlnRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mbwlnRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mbwlnPalette struct {
	lanePrimary       [3]float64
	lanePrimaryRough  float64
	laneAccent        [3]float64
	laneAccentRough   float64
	inlayDark         [3]float64
	gutterColor       [3]float64
	gutterRough       float64
	pinBody           [3]float64
	pinBodyEmissive   [3]float64
	pinNeck           [3]float64
	pinNeckEmissive   [3]float64
	returnHood        [3]float64
	returnHoodRough   float64
	chromeColor       [3]float64
	chromeRough       float64
	chromeMetal       float64
	maskingBody       [3]float64
	maskingRough      float64
	ballPrimary       [3]float64
	ballSecondary     [3]float64
	ballTertiary      [3]float64
	ballRough         float64
	neonPrimaryBase   [3]float64
	neonPrimaryEmit   [3]float64
	neonSecondaryBase [3]float64
	neonSecondaryEmit [3]float64
	neonOffBase       [3]float64
	pitDark           [3]float64
}

func mbwlnBuildPalette(style string) mbwlnPalette {
	switch style {
	case "cosmic":
		return mbwlnPalette{
			lanePrimary:       [3]float64{0.18, 0.14, 0.22}, // dark UV-lit lacquered maple
			lanePrimaryRough:  0.14,
			laneAccent:        [3]float64{0.23, 0.17, 0.29},
			laneAccentRough:   0.16,
			inlayDark:         [3]float64{0.05, 0.04, 0.08},
			gutterColor:       [3]float64{0.06, 0.06, 0.09},
			gutterRough:       0.32,
			pinBody:           [3]float64{0.92, 0.98, 1.00}, // UV-reactive bright white-cyan pins
			pinBodyEmissive:   [3]float64{0.16, 0.28, 0.36},
			pinNeck:           [3]float64{0.98, 0.14, 0.68}, // UV hot magenta neck stripes
			pinNeckEmissive:   [3]float64{0.42, 0.05, 0.28},
			returnHood:        [3]float64{0.09, 0.08, 0.14}, // sleek midnight shell
			returnHoodRough:   0.22,
			chromeColor:       [3]float64{0.72, 0.76, 0.84}, // brushed titanium
			chromeRough:       0.20,
			chromeMetal:       0.92,
			maskingBody:       [3]float64{0.07, 0.06, 0.12}, // blacklight casing
			maskingRough:      0.34,
			ballPrimary:       [3]float64{0.96, 0.12, 0.62}, // neon magenta ball
			ballSecondary:     [3]float64{0.08, 0.88, 0.96}, // neon cyan ball
			ballTertiary:      [3]float64{0.48, 0.96, 0.14}, // neon lime ball
			ballRough:         0.10,
			neonPrimaryBase:   [3]float64{0.12, 0.94, 1.00}, // electric cyan strips
			neonPrimaryEmit:   [3]float64{0.35, 1.85, 2.20},
			neonSecondaryBase: [3]float64{1.00, 0.18, 0.74}, // hot magenta accents & score screen
			neonSecondaryEmit: [3]float64{2.10, 0.30, 1.35},
			neonOffBase:       [3]float64{0.16, 0.18, 0.22},
			pitDark:           [3]float64{0.03, 0.03, 0.05},
		}
	case "vintage":
		return mbwlnPalette{
			lanePrimary:       [3]float64{0.52, 0.34, 0.18}, // aged waxed oak planks
			lanePrimaryRough:  0.34,
			laneAccent:        [3]float64{0.42, 0.26, 0.13}, // darker walnut alternating strips
			laneAccentRough:   0.38,
			inlayDark:         [3]float64{0.14, 0.08, 0.05}, // ebonized wood inlays
			gutterColor:       [3]float64{0.19, 0.11, 0.06}, // timber-lined walnut troughs
			gutterRough:       0.56,
			pinBody:           [3]float64{0.82, 0.68, 0.48}, // hand-turned oiled maple pins
			pinNeck:           [3]float64{0.38, 0.12, 0.07}, // burnt sienna painted band
			returnHood:        [3]float64{0.25, 0.14, 0.08}, // dark walnut timber return frame
			returnHoodRough:   0.52,
			chromeColor:       [3]float64{0.72, 0.56, 0.26}, // aged cast brass rails & trim
			chromeRough:       0.32,
			chromeMetal:       0.86,
			maskingBody:       [3]float64{0.21, 0.12, 0.07}, // carved cellar oak backstop & header
			maskingRough:      0.58,
			ballPrimary:       [3]float64{0.18, 0.09, 0.06}, // lignum vitae dark mahogany ball
			ballSecondary:     [3]float64{0.28, 0.15, 0.08}, // oiled walnut ball
			ballTertiary:      [3]float64{0.11, 0.09, 0.08}, // ebonized ironwood ball
			ballRough:         0.26,
			neonPrimaryBase:   [3]float64{0.98, 0.78, 0.42}, // warm tungsten lantern glass
			neonPrimaryEmit:   [3]float64{1.65, 1.15, 0.42},
			neonSecondaryBase: [3]float64{0.10, 0.13, 0.11}, // slate chalkboard score panel
			neonSecondaryEmit: [3]float64{0.35, 0.26, 0.14}, // warm sconce wash on slate
			neonOffBase:       [3]float64{0.26, 0.24, 0.20},
			pitDark:           [3]float64{0.08, 0.05, 0.04},
		}
	default: // "retro"
		return mbwlnPalette{
			lanePrimary:       [3]float64{0.82, 0.64, 0.38}, // glossy lacquered honey maple
			lanePrimaryRough:  0.15,
			laneAccent:        [3]float64{0.74, 0.54, 0.30}, // warm amber maple boards
			laneAccentRough:   0.18,
			inlayDark:         [3]float64{0.12, 0.08, 0.06}, // dark hardwood arrows & foul line
			gutterColor:       [3]float64{0.11, 0.12, 0.14}, // dark charcoal curved gutters
			gutterRough:       0.36,
			pinBody:           [3]float64{0.95, 0.94, 0.90}, // glossy ivory-white enamel pins
			pinNeck:           [3]float64{0.76, 0.07, 0.07}, // classic crimson red neck stripes
			returnHood:        [3]float64{0.12, 0.48, 0.52}, // 1960s turquoise molded fiberglass hood
			returnHoodRough:   0.22,
			chromeColor:       [3]float64{0.88, 0.90, 0.93}, // mirror-polished chrome trim & rails
			chromeRough:       0.12,
			chromeMetal:       0.95,
			maskingBody:       [3]float64{0.88, 0.84, 0.74}, // mid-century cream & coral masking unit
			maskingRough:      0.30,
			ballPrimary:       [3]float64{0.68, 0.07, 0.12}, // glossy ruby marbled ball
			ballSecondary:     [3]float64{0.07, 0.24, 0.66}, // glossy cobalt blue ball
			ballTertiary:      [3]float64{0.10, 0.48, 0.24}, // glossy emerald green ball
			ballRough:         0.10,
			neonPrimaryBase:   [3]float64{1.00, 0.88, 0.64}, // warm backlit marquee light panel
			neonPrimaryEmit:   [3]float64{1.55, 1.28, 0.76},
			neonSecondaryBase: [3]float64{0.26, 0.86, 0.68}, // CRT phosphor scoring monitor & foul glow
			neonSecondaryEmit: [3]float64{0.35, 1.35, 1.05},
			neonOffBase:       [3]float64{0.20, 0.22, 0.24},
			pitDark:           [3]float64{0.06, 0.06, 0.07},
		}
	}
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mbwlnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbwlnSubmesh) addVertex(pos, nrm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, mbwlnNormalize(nrm))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mbwlnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbwlnSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mbwlnNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-9 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbwlnCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbwlnSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbwlnVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbwlnVec4(rgb [3]float64, a float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: float32(a)}
}

// mbwlnAddBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1]
// with outward-facing CCW triangles and tiled UVs.
func mbwlnAddBox(s *mbwlnSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}

	dx, dy, dz := float32(x1-x0), float32(y1-y0), float32(z1-z0)
	addFace := func(p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3, uScale, vScale float32) {
		i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
		i1 := s.addVertex(p1, n, math3d.Vec2{X: uScale, Y: 0})
		i2 := s.addVertex(p2, n, math3d.Vec2{X: uScale, Y: vScale})
		i3 := s.addVertex(p3, n, math3d.Vec2{X: 0, Y: vScale})
		s.addQuad(i0, i1, i2, i3)
	}

	// +Z front
	addFace(mbwlnVec3(x0, y0, z1), mbwlnVec3(x1, y0, z1), mbwlnVec3(x1, y1, z1), mbwlnVec3(x0, y1, z1), math3d.Vec3{Z: 1}, dx, dy)
	// -Z back
	addFace(mbwlnVec3(x1, y0, z0), mbwlnVec3(x0, y0, z0), mbwlnVec3(x0, y1, z0), mbwlnVec3(x1, y1, z0), math3d.Vec3{Z: -1}, dx, dy)
	// +X right
	addFace(mbwlnVec3(x1, y0, z1), mbwlnVec3(x1, y0, z0), mbwlnVec3(x1, y1, z0), mbwlnVec3(x1, y1, z1), math3d.Vec3{X: 1}, dz, dy)
	// -X left
	addFace(mbwlnVec3(x0, y0, z0), mbwlnVec3(x0, y0, z1), mbwlnVec3(x0, y1, z1), mbwlnVec3(x0, y1, z0), math3d.Vec3{X: -1}, dz, dy)
	// +Y top
	addFace(mbwlnVec3(x0, y1, z1), mbwlnVec3(x1, y1, z1), mbwlnVec3(x1, y1, z0), mbwlnVec3(x0, y1, z0), math3d.Vec3{Y: 1}, dx, dz)
	// -Y bottom
	addFace(mbwlnVec3(x0, y0, z0), mbwlnVec3(x1, y0, z0), mbwlnVec3(x1, y0, z1), mbwlnVec3(x0, y0, z1), math3d.Vec3{Y: -1}, dx, dz)
}

// mbwlnAddQuad3D adds a flat quad with computed normal from (p0,p1,p2,p3) CCW.
func mbwlnAddQuad3D(s *mbwlnSubmesh, p0, p1, p2, p3 math3d.Vec3) {
	n := mbwlnNormalize(mbwlnCross(mbwlnSub(p1, p0), mbwlnSub(p2, p0)))
	i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(p2, n, math3d.Vec2{X: 1, Y: 1})
	i3 := s.addVertex(p3, n, math3d.Vec2{X: 0, Y: 1})
	s.addQuad(i0, i1, i2, i3)
}

// mbwlnAddTri3D adds a flat triangle with computed normal from (p0,p1,p2) CCW.
func mbwlnAddTri3D(s *mbwlnSubmesh, p0, p1, p2 math3d.Vec3) {
	n := mbwlnNormalize(mbwlnCross(mbwlnSub(p1, p0), mbwlnSub(p2, p0)))
	i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(p2, n, math3d.Vec2{X: 0.5, Y: 1})
	s.addTri(i0, i1, i2)
}

// mbwlnAddCylinderZ appends a horizontal cylinder along the Z axis from z0 to z1.
func mbwlnAddCylinderZ(s *mbwlnSubmesh, cx, cy, z0, z1, radius float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if radius <= 1e-6 || z1-z0 <= 1e-6 {
		return
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		nx, ny := math.Cos(ang), math.Sin(ang)
		x := cx + radius*nx
		y := cy + radius*ny
		nrm := mbwlnVec3(nx, ny, 0)
		ring0[i] = s.addVertex(mbwlnVec3(x, y, z0), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(mbwlnVec3(x, y, z1), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capEnds {
		c0 := s.addVertex(mbwlnVec3(cx, cy, z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
		c1 := s.addVertex(mbwlnVec3(cx, cy, z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0a := s.addVertex(mbwlnVec3(cx+radius*math.Cos(a0), cy+radius*math.Sin(a0), z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p0b := s.addVertex(mbwlnVec3(cx+radius*math.Cos(a1), cy+radius*math.Sin(a1), z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(c0, p0b, p0a)

			p1a := s.addVertex(mbwlnVec3(cx+radius*math.Cos(a0), cy+radius*math.Sin(a0), z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p1b := s.addVertex(mbwlnVec3(cx+radius*math.Cos(a1), cy+radius*math.Sin(a1), z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(c1, p1a, p1b)
		}
	}
}

// mbwlnAddCylinderY appends a vertical cylinder along the Y axis from y0 to y1.
func mbwlnAddCylinderY(s *mbwlnSubmesh, cx, cz, y0, y1, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBottom, rTop = rTop, rBottom
	}
	h := y1 - y0
	if h <= 1e-6 {
		return
	}

	dr := rBottom - rTop
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nrm := mbwlnNormalize(mbwlnVec3(ca*h, dr, sa*h))
		ring0[i] = s.addVertex(mbwlnVec3(cx+rBottom*ca, y0, cz+rBottom*sa), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(mbwlnVec3(cx+rTop*ca, y1, cz+rTop*sa), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring1[i], ring1[i+1], ring0[i+1])
	}

	if capBottom && rBottom > 1e-6 {
		cb := s.addVertex(mbwlnVec3(cx, y0, cz), math3d.Vec3{Y: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := s.addVertex(mbwlnVec3(cx+rBottom*math.Cos(a0), y0, cz+rBottom*math.Sin(a0)), math3d.Vec3{Y: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p1 := s.addVertex(mbwlnVec3(cx+rBottom*math.Cos(a1), y0, cz+rBottom*math.Sin(a1)), math3d.Vec3{Y: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(cb, p0, p1)
		}
	}
	if capTop && rTop > 1e-6 {
		ct := s.addVertex(mbwlnVec3(cx, y1, cz), math3d.Vec3{Y: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := s.addVertex(mbwlnVec3(cx+rTop*math.Cos(a0), y1, cz+rTop*math.Sin(a0)), math3d.Vec3{Y: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p1 := s.addVertex(mbwlnVec3(cx+rTop*math.Cos(a1), y1, cz+rTop*math.Sin(a1)), math3d.Vec3{Y: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(ct, p1, p0)
		}
	}
}

// mbwlnAddSphere appends a UV sphere centered at (cx, cy, cz) with radius r.
func mbwlnAddSphere(s *mbwlnSubmesh, cx, cy, cz, r float64, stacks, slices int) {
	if stacks < 6 {
		stacks = 6
	}
	if slices < 8 {
		slices = 8
	}
	if r <= 1e-6 {
		return
	}

	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi // 0 at +Y pole, Pi at -Y pole
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			pos := mbwlnVec3(cx+r*nx, cy+r*ny, cz+r*nz)
			nrm := mbwlnVec3(nx, ny, nz)
			row[sl] = s.addVertex(pos, nrm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[st] = row
	}

	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := grid[st][sl]
			b := grid[st+1][sl]
			c := grid[st+1][sl+1]
			d := grid[st][sl+1]
			if st != 0 {
				s.addTri(a, d, b)
			}
			if st != stacks-1 {
				s.addTri(d, c, b)
			}
		}
	}
}

// mbwlnAddConcaveGutter appends a curved concave gutter trough along Z from z0 to z1.
// The trough spans [xCenter - halfW, xCenter + halfW] with top lip at yTop and bottom at yTop - drop.
func mbwlnAddConcaveGutter(s *mbwlnSubmesh, xCenter, halfW, yTop, drop, z0, z1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	ringFront := make([]uint32, segs+1)
	ringBack := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		// Angle from Pi (left lip) to 2*Pi (right lip) through 3*Pi/2 (bottom center)
		ang := math.Pi + u*math.Pi
		ca := math.Cos(ang)
		sa := math.Sin(ang) // negative in (Pi, 2*Pi)
		x := xCenter + halfW*ca
		y := yTop + drop*sa
		// Inward-pointing upward normal for concave trough
		nrm := mbwlnNormalize(mbwlnVec3(-ca*drop, -sa*halfW, 0))
		ringBack[i] = s.addVertex(mbwlnVec3(x, y, z0), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ringFront[i] = s.addVertex(mbwlnVec3(x, y, z1), nrm, math3d.Vec2{X: float32(u), Y: float32(z1 - z0)})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ringBack[i], ringFront[i], ringFront[i+1], ringBack[i+1])
	}
	// Close front and back end caps so gutter ends have clean geometry
	cBack := s.addVertex(mbwlnVec3(xCenter, yTop, z0), math3d.Vec3{Z: 1}, math3d.Vec2{X: 0.5, Y: 1})
	cFront := s.addVertex(mbwlnVec3(xCenter, yTop, z1), math3d.Vec3{Z: -1}, math3d.Vec2{X: 0.5, Y: 1})
	for i := 0; i < segs; i++ {
		a0 := math.Pi + float64(i)/float64(segs)*math.Pi
		a1 := math.Pi + float64(i+1)/float64(segs)*math.Pi
		pb0 := s.addVertex(mbwlnVec3(xCenter+halfW*math.Cos(a0), yTop+drop*math.Sin(a0), z0), math3d.Vec3{Z: 1}, math3d.Vec2{X: 0, Y: 0})
		pb1 := s.addVertex(mbwlnVec3(xCenter+halfW*math.Cos(a1), yTop+drop*math.Sin(a1), z0), math3d.Vec3{Z: 1}, math3d.Vec2{X: 1, Y: 0})
		s.addTri(cBack, pb0, pb1)

		pf0 := s.addVertex(mbwlnVec3(xCenter+halfW*math.Cos(a0), yTop+drop*math.Sin(a0), z1), math3d.Vec3{Z: -1}, math3d.Vec2{X: 0, Y: 0})
		pf1 := s.addVertex(mbwlnVec3(xCenter+halfW*math.Cos(a1), yTop+drop*math.Sin(a1), z1), math3d.Vec3{Z: -1}, math3d.Vec2{X: 1, Y: 0})
		s.addTri(cFront, pf1, pf0)
	}
}

// mbwlnAddLatheBand appends a revolved surface band around (cx, cz) from profile points (y, r).
func mbwlnAddLatheBand(s *mbwlnSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][]uint32, len(profile))
	for k, pt := range profile {
		y, r := pt[0], pt[1]
		// Estimate radial/vertical slope for smooth outward normal
		var dy, dr float64
		switch {
		case k == 0:
			dy = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		case k == len(profile)-1:
			dy = profile[k][0] - profile[k-1][0]
			dr = profile[k][1] - profile[k-1][1]
		default:
			dy = profile[k+1][0] - profile[k-1][0]
			dr = profile[k+1][1] - profile[k-1][1]
		}
		vCoord := float32(k) / float32(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mbwlnNormalize(mbwlnVec3(ca*dy, -dr, sa*dy))
			ring[i] = s.addVertex(mbwlnVec3(cx+r*ca, y, cz+r*sa), nrm, math3d.Vec2{X: float32(u), Y: vCoord})
		}
		rings[k] = ring
	}
	for k := 0; k < len(profile)-1; k++ {
		for i := 0; i < segs; i++ {
			s.addQuad(rings[k][i], rings[k+1][i], rings[k+1][i+1], rings[k][i+1])
		}
	}
}

// mbwlnAddBowlingPin builds a regulation-proportioned ten-pin bowling pin resting at yBase
// with separate body and twin crimson neck-stripe submeshes.
func mbwlnAddBowlingPin(bodySub, stripeSub *mbwlnSubmesh, cx, yBase, cz, pinH, pinR float64) {
	const segs = 14
	// Normalized (heightFrac, radiusFrac) profile for a classic ten-pin silhouette
	lowerBody := [][2]float64{
		{yBase + pinH*0.00, pinR * 0.48},
		{yBase + pinH*0.08, pinR * 0.68},
		{yBase + pinH*0.22, pinR * 0.94},
		{yBase + pinH*0.32, pinR * 1.00}, // widest belly
		{yBase + pinH*0.44, pinR * 0.90},
		{yBase + pinH*0.56, pinR * 0.64},
		{yBase + pinH*0.64, pinR * 0.44},
	}
	stripeLower := [][2]float64{
		{yBase + pinH*0.64, pinR * 0.44},
		{yBase + pinH*0.69, pinR * 0.39},
	}
	midNeck := [][2]float64{
		{yBase + pinH*0.69, pinR * 0.39},
		{yBase + pinH*0.73, pinR * 0.39},
	}
	stripeUpper := [][2]float64{
		{yBase + pinH*0.73, pinR * 0.39},
		{yBase + pinH*0.78, pinR * 0.43},
	}
	headCrown := [][2]float64{
		{yBase + pinH*0.78, pinR * 0.43},
		{yBase + pinH*0.85, pinR * 0.54},
		{yBase + pinH*0.92, pinR * 0.53},
		{yBase + pinH*0.97, pinR * 0.38},
		{yBase + pinH*1.00, pinR * 0.14},
	}

	mbwlnAddLatheBand(bodySub, cx, cz, lowerBody, segs)
	mbwlnAddLatheBand(stripeSub, cx, cz, stripeLower, segs)
	mbwlnAddLatheBand(bodySub, cx, cz, midNeck, segs)
	mbwlnAddLatheBand(stripeSub, cx, cz, stripeUpper, segs)
	mbwlnAddLatheBand(bodySub, cx, cz, headCrown, segs)

	// Cap flat base & crown top
	mbwlnAddCylinderY(bodySub, cx, cz, yBase, yBase+pinH*0.004, pinR*0.48, pinR*0.48, segs, true, false)
	mbwlnAddCylinderY(bodySub, cx, cz, yBase+pinH*0.996, yBase+pinH*1.00, pinR*0.14, pinR*0.02, segs, false, true)
}

// ============================================================================
// Scene Builder
// ============================================================================

type mbwlnBuilder struct {
	lanePrimary   *mbwlnSubmesh
	laneAccent    *mbwlnSubmesh
	inlayDark     *mbwlnSubmesh
	gutter        *mbwlnSubmesh
	pinBody       *mbwlnSubmesh
	pinNeck       *mbwlnSubmesh
	returnHood    *mbwlnSubmesh
	chrome        *mbwlnSubmesh
	maskingBody   *mbwlnSubmesh
	ballPrimary   *mbwlnSubmesh
	ballSecondary *mbwlnSubmesh
	ballTertiary  *mbwlnSubmesh
	neonPrimary   *mbwlnSubmesh
	neonSecondary *mbwlnSubmesh
	pitDark       *mbwlnSubmesh
}

func mbwlnNewBuilder() *mbwlnBuilder {
	return &mbwlnBuilder{
		lanePrimary:   &mbwlnSubmesh{},
		laneAccent:    &mbwlnSubmesh{},
		inlayDark:     &mbwlnSubmesh{},
		gutter:        &mbwlnSubmesh{},
		pinBody:       &mbwlnSubmesh{},
		pinNeck:       &mbwlnSubmesh{},
		returnHood:    &mbwlnSubmesh{},
		chrome:        &mbwlnSubmesh{},
		maskingBody:   &mbwlnSubmesh{},
		ballPrimary:   &mbwlnSubmesh{},
		ballSecondary: &mbwlnSubmesh{},
		ballTertiary:  &mbwlnSubmesh{},
		neonPrimary:   &mbwlnSubmesh{},
		neonSecondary: &mbwlnSubmesh{},
		pitDark:       &mbwlnSubmesh{},
	}
}

func mbwlnBuildScene(opts mbwlnOptions) (*scenemodel.Built, mbwlnReport, error) {
	rng := mbwlnNewRNG(opts.Seed)
	pal := mbwlnBuildPalette(opts.Style)
	b := mbwlnNewBuilder()

	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Master layout proportions
	halfW := W * 0.5
	halfD := D * 0.5
	laneY := math.Min(0.16, H*0.12)
	if laneY < 0.06 {
		laneY = 0.06
	}
	gutterDrop := math.Min(0.055, laneY*0.42)

	// Lateral layout: left side apron/capping holds the ball return; center-right holds lane + twin gutters
	ballSideW := W * 0.16
	rightCapW := W * 0.08
	usableLaneZone := W - ballSideW - rightCapW
	gutterW := usableLaneZone * 0.14
	laneW := usableLaneZone - 2.0*gutterW

	laneCenterX := -halfW + ballSideW + gutterW + laneW*0.5
	laneX0 := laneCenterX - laneW*0.5
	laneX1 := laneCenterX + laneW*0.5
	leftGutterCX := laneX0 - gutterW*0.5
	rightGutterCX := laneX1 + gutterW*0.5

	// Longitudinal layout along Z: front (+halfD) = approach, back (-halfD) = pinsetter wall
	zFront := halfD
	zBack := -halfD
	approachLen := D * 0.17
	pitLen := D * 0.12
	pinDeckLen := D * 0.16

	zFoul := zFront - approachLen
	zPitFront := zBack + pitLen
	zPinDeckFront := zPitFront + pinDeckLen

	// 1. Subfloor plinth & side aprons (grounded at y = 0)
	mbwlnAddBaseAndAprons(b, opts, halfW, laneY, gutterDrop, zBack, zFront, zFoul, zPitFront, laneX0, laneX1, leftGutterCX, rightGutterCX, gutterW)

	// 2. Lacquered maple lane planks, approach dots, foul line & aiming arrows
	mbwlnAddLaneSurface(b, opts, laneX0, laneX1, laneY, zPitFront, zFoul, zFront, rng)

	// 3. Twin concave curved side gutters & cosmic neon gutter strips
	mbwlnAddGutters(b, opts, leftGutterCX, rightGutterCX, gutterW, laneY, gutterDrop, zPitFront, zFoul)

	// 4. Pin pit, kickback walls, and standing ten-pin triangle rack
	mbwlnAddPinDeckAndPins(b, opts, laneCenterX, laneX0, laneX1, laneW, laneY, gutterW, zBack, zPitFront, zPinDeckFront, H, rng)

	// 5. Overhead pinsetter masking unit & scoring monitor
	mbwlnAddMaskingUnitAndMonitor(b, opts, halfW, laneY, H, zBack, zPitFront, zPinDeckFront)

	// 6. Ball return hood, twin chrome/brass rails & bowling balls
	mbwlnAddBallReturnAndBalls(b, opts, -halfW, -halfW+ballSideW, laneY, zFoul, zFront, rng)

	// Assemble PBR materials
	pinBodyMat := scenemodel.Material{
		Name:      "pin_body",
		BaseColor: mbwlnVec4(pal.pinBody, 1),
		Roughness: 0.16,
		Metallic:  0.0,
	}
	pinNeckMat := scenemodel.Material{
		Name:      "pin_neck_stripe",
		BaseColor: mbwlnVec4(pal.pinNeck, 1),
		Roughness: 0.18,
		Metallic:  0.0,
	}
	if opts.Style == "vintage" {
		pinBodyMat.Roughness = 0.36
		pinNeckMat.Roughness = 0.42
	}
	if opts.Lit && opts.Style == "cosmic" {
		pinBodyMat.Emissive = mbwlnVec3(pal.pinBodyEmissive[0], pal.pinBodyEmissive[1], pal.pinBodyEmissive[2])
		pinNeckMat.Emissive = mbwlnVec3(pal.pinNeckEmissive[0], pal.pinNeckEmissive[1], pal.pinNeckEmissive[2])
	}

	neonPriMat := scenemodel.Material{
		Name:      "neon_accent_primary",
		BaseColor: mbwlnVec4(pal.neonOffBase, 1),
		Roughness: 0.25,
		Metallic:  0.05,
	}
	neonSecMat := scenemodel.Material{
		Name:      "neon_accent_secondary",
		BaseColor: mbwlnVec4(pal.neonOffBase, 1),
		Roughness: 0.22,
		Metallic:  0.05,
	}
	if opts.Lit {
		neonPriMat.BaseColor = mbwlnVec4(pal.neonPrimaryBase, 1)
		neonPriMat.Roughness = 0.12
		neonPriMat.Emissive = mbwlnVec3(pal.neonPrimaryEmit[0], pal.neonPrimaryEmit[1], pal.neonPrimaryEmit[2])

		neonSecMat.BaseColor = mbwlnVec4(pal.neonSecondaryBase, 1)
		neonSecMat.Roughness = 0.14
		neonSecMat.Emissive = mbwlnVec3(pal.neonSecondaryEmit[0], pal.neonSecondaryEmit[1], pal.neonSecondaryEmit[2])
	}

	type mbwlnSpec struct {
		sub *mbwlnSubmesh
		mat scenemodel.Material
	}
	entries := []mbwlnSpec{
		{
			sub: b.lanePrimary,
			mat: scenemodel.Material{
				Name:      "lane_maple_primary",
				BaseColor: mbwlnVec4(pal.lanePrimary, 1),
				Roughness: float32(pal.lanePrimaryRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.laneAccent,
			mat: scenemodel.Material{
				Name:      "lane_maple_accent",
				BaseColor: mbwlnVec4(pal.laneAccent, 1),
				Roughness: float32(pal.laneAccentRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.inlayDark,
			mat: scenemodel.Material{
				Name:      "lane_inlay_dark",
				BaseColor: mbwlnVec4(pal.inlayDark, 1),
				Roughness: 0.30,
				Metallic:  0.0,
			},
		},
		{
			sub: b.gutter,
			mat: scenemodel.Material{
				Name:      "gutter_trough",
				BaseColor: mbwlnVec4(pal.gutterColor, 1),
				Roughness: float32(pal.gutterRough),
				Metallic:  0.08,
			},
		},
		{
			sub: b.pinBody,
			mat: pinBodyMat,
		},
		{
			sub: b.pinNeck,
			mat: pinNeckMat,
		},
		{
			sub: b.returnHood,
			mat: scenemodel.Material{
				Name:      "ball_return_hood",
				BaseColor: mbwlnVec4(pal.returnHood, 1),
				Roughness: float32(pal.returnHoodRough),
				Metallic:  0.05,
			},
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "chrome_metal",
				BaseColor: mbwlnVec4(pal.chromeColor, 1),
				Roughness: float32(pal.chromeRough),
				Metallic:  float32(pal.chromeMetal),
			},
		},
		{
			sub: b.maskingBody,
			mat: scenemodel.Material{
				Name:      "masking_unit_body",
				BaseColor: mbwlnVec4(pal.maskingBody, 1),
				Roughness: float32(pal.maskingRough),
				Metallic:  0.04,
			},
		},
		{
			sub: b.ballPrimary,
			mat: scenemodel.Material{
				Name:      "ball_primary",
				BaseColor: mbwlnVec4(pal.ballPrimary, 1),
				Roughness: float32(pal.ballRough),
				Metallic:  0.04,
			},
		},
		{
			sub: b.ballSecondary,
			mat: scenemodel.Material{
				Name:      "ball_secondary",
				BaseColor: mbwlnVec4(pal.ballSecondary, 1),
				Roughness: float32(pal.ballRough),
				Metallic:  0.04,
			},
		},
		{
			sub: b.ballTertiary,
			mat: scenemodel.Material{
				Name:      "ball_tertiary",
				BaseColor: mbwlnVec4(pal.ballTertiary, 1),
				Roughness: float32(pal.ballRough),
				Metallic:  0.04,
			},
		},
		{
			sub: b.neonPrimary,
			mat: neonPriMat,
		},
		{
			sub: b.neonSecondary,
			mat: neonSecMat,
		},
		{
			sub: b.pitDark,
			mat: scenemodel.Material{
				Name:      "pin_pit_cushion",
				BaseColor: mbwlnVec4(pal.pitDark, 1),
				Roughness: 0.86,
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	// Ground strictly at y = 0 in case any sub-element sits slightly above/below 0.
	minY := math.Inf(1)
	for _, p := range parts {
		for _, v := range p.Mesh.Positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for i := range parts {
			for j := range parts[i].Mesh.Positions {
				parts[i].Mesh.Positions[j].Y += shift
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bowling_lane")
	if err := root.AddChild(node); err != nil {
		return nil, mbwlnReport{}, fmt.Errorf("gen mesh bowling: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bowling_lane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bowling_lane",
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

	rep := mbwlnReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Pins:      opts.Pins,
		Balls:     opts.Balls,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbwlnCleanVec3(bMin),
		BoundsMax: mbwlnCleanVec3(bMax),
	}
	return built, rep, nil
}

// ============================================================================
// Component Builders
// ============================================================================

func mbwlnAddBaseAndAprons(b *mbwlnBuilder, opts mbwlnOptions, halfW, laneY, gutterDrop, zBack, zFront, zFoul, zPitFront, laneX0, laneX1, leftGutterCX, rightGutterCX, gutterW float64) {
	gutterBottomY := laneY - gutterDrop
	// Solid lower subfloor plinth resting directly at y = 0
	mbwlnAddBox(b.pitDark, -halfW, 0, zBack, halfW, gutterBottomY, zFront)

	// Under-lane structural bed from gutterBottomY to laneY-0.012
	mbwlnAddBox(b.inlayDark, laneX0, gutterBottomY, zPitFront, laneX1, laneY-0.012, zFoul)

	// Full-width approach sub-deck behind approach boards
	mbwlnAddBox(b.inlayDark, -halfW, gutterBottomY, zFoul, halfW, laneY-0.012, zFront)

	// Left division capping / ball-return deck rail
	leftCapX1 := leftGutterCX - gutterW*0.5
	capTopY := laneY + 0.045
	if opts.Style == "vintage" {
		capTopY = laneY + 0.065
	}
	mbwlnAddBox(b.maskingBody, -halfW, gutterBottomY, zBack, leftCapX1, capTopY, zFoul)
	// Smooth approach transition apron on the left side
	mbwlnAddBox(b.laneAccent, -halfW, laneY-0.012, zFoul, leftCapX1, laneY, zFront)

	// Right division capping rail
	rightCapX0 := rightGutterCX + gutterW*0.5
	mbwlnAddBox(b.maskingBody, rightCapX0, gutterBottomY, zBack, halfW, capTopY, zFoul)
	mbwlnAddBox(b.laneAccent, rightCapX0, laneY-0.012, zFoul, halfW, laneY, zFront)

	// Chrome or brass trim edge strips along the outer division caps
	trimThick := 0.014
	mbwlnAddBox(b.chrome, leftCapX1-trimThick, capTopY, zPitFront, leftCapX1, capTopY+0.010, zFoul)
	mbwlnAddBox(b.chrome, rightCapX0, capTopY, zPitFront, rightCapX0+trimThick, capTopY+0.010, zFoul)

	// Foul-detector sensor pods on left and right capping rails right at zFoul
	podW := math.Min(0.055, (rightCapX0-halfW)*-0.7)
	if podW < 0.03 {
		podW = 0.03
	}
	podH := 0.055
	podD := 0.09
	mbwlnAddBox(b.inlayDark, leftCapX1-podW, capTopY, zFoul-podD*0.5, leftCapX1, capTopY+podH, zFoul+podD*0.5)
	mbwlnAddBox(b.inlayDark, rightCapX0, capTopY, zFoul-podD*0.5, rightCapX0+podW, capTopY+podH, zFoul+podD*0.5)
	// Foul indicator light lens on top of left sensor pod
	mbwlnAddBox(b.neonSecondary, leftCapX1-podW*0.75, capTopY+podH, zFoul-podD*0.25, leftCapX1-podW*0.25, capTopY+podH+0.018, zFoul+podD*0.25)
}

func mbwlnAddLaneSurface(b *mbwlnBuilder, opts mbwlnOptions, laneX0, laneX1, laneY, zPitFront, zFoul, zFront float64, rng *mbwlnRNG) {
	laneW := laneX1 - laneX0
	plankCount := 13
	plankW := laneW / float64(plankCount)
	boardThick := 0.012

	// Alternating maple planks along the lane & approach
	for i := 0; i < plankCount; i++ {
		px0 := laneX0 + float64(i)*plankW
		px1 := px0 + plankW
		sub := b.lanePrimary
		if (i+rng.intn(2))%2 == 1 {
			sub = b.laneAccent
		}
		// Main lane section (from pin deck back to foul line)
		mbwlnAddBox(sub, px0, laneY-boardThick, zPitFront, px1, laneY, zFoul-0.015)
		// Approach section (in front of foul line)
		mbwlnAddBox(sub, px0, laneY-boardThick, zFoul+0.015, px1, laneY, zFront)
	}

	// Crisp foul line bar inlaid flush across the lane
	mbwlnAddBox(b.inlayDark, laneX0, laneY-boardThick, zFoul-0.015, laneX1, laneY+0.002, zFoul+0.015)
	if opts.Style == "cosmic" {
		// Glowing foul line accent strip
		mbwlnAddBox(b.neonSecondary, laneX0, laneY+0.001, zFoul-0.006, laneX1, laneY+0.005, zFoul+0.006)
	}

	// Approach stance dots (5 inlaid dots across approach)
	dotZ := zFoul + (zFront-zFoul)*0.48
	dotR := math.Min(0.018, laneW*0.018)
	for i := -2; i <= 2; i++ {
		dx := (laneX0+laneX1)*0.5 + float64(i)*(laneW*0.18)
		mbwlnAddCylinderY(b.inlayDark, dx, dotZ, laneY-0.002, laneY+0.003, dotR, dotR, 10, false, true)
	}

	// 7 aiming arrows in classic V-chevron formation down the lane
	arrowSub := b.inlayDark
	if opts.Style == "cosmic" {
		arrowSub = b.neonPrimary
	}
	laneLen := zFoul - zPitFront
	arrowBaseZ := zFoul - laneLen*0.26
	arrowW := math.Min(0.032, laneW*0.032)
	arrowL := math.Min(0.16, laneLen*0.04)
	arrowY := laneY + 0.003

	for i := -3; i <= 3; i++ {
		ax := (laneX0+laneX1)*0.5 + float64(i)*(laneW*0.115)
		az := arrowBaseZ - float64(3-mbwlnAbsInt(i))*(arrowL*0.42)
		// Pointed chevron arrow pointing toward pins (-Z)
		pTip := mbwlnVec3(ax, arrowY, az-arrowL*0.65)
		pLeft := mbwlnVec3(ax-arrowW*0.5, arrowY, az+arrowL*0.35)
		pRight := mbwlnVec3(ax+arrowW*0.5, arrowY, az+arrowL*0.35)
		mbwlnAddTri3D(arrowSub, pTip, pLeft, pRight)
	}
}

func mbwlnAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func mbwlnAddGutters(b *mbwlnBuilder, opts mbwlnOptions, leftCX, rightCX, gutterW, laneY, gutterDrop, zPitFront, zFoul float64) {
	halfG := gutterW * 0.5
	mbwlnAddConcaveGutter(b.gutter, leftCX, halfG, laneY, gutterDrop, zPitFront, zFoul, 10)
	mbwlnAddConcaveGutter(b.gutter, rightCX, halfG, laneY, gutterDrop, zPitFront, zFoul, 10)

	// Cosmic style: glowing cyan & magenta LED gutter rail strips along both sides
	if opts.Style == "cosmic" {
		stripW := math.Min(0.016, gutterW*0.12)
		stripH := 0.014
		mbwlnAddBox(b.neonPrimary, leftCX-halfG, laneY+0.002, zPitFront, leftCX-halfG+stripW, laneY+0.002+stripH, zFoul)
		mbwlnAddBox(b.neonPrimary, rightCX+halfG-stripW, laneY+0.002, zPitFront, rightCX+halfG, laneY+0.002+stripH, zFoul)
		// Inner bumper-edge magenta tracer strips
		mbwlnAddBox(b.neonSecondary, leftCX+halfG-stripW*0.6, laneY+0.001, zPitFront, leftCX+halfG, laneY+0.008, zFoul)
		mbwlnAddBox(b.neonSecondary, rightCX-halfG, laneY+0.001, zPitFront, rightCX-halfG+stripW*0.6, laneY+0.008, zFoul)
	}
}

func mbwlnAddPinDeckAndPins(b *mbwlnBuilder, opts mbwlnOptions, laneCenterX, laneX0, laneX1, laneW, laneY, gutterW, zBack, zPitFront, zPinDeckFront, H float64, rng *mbwlnRNG) {
	// Rear cushioned pin pit & padded back curtain wall
	pitWallH := math.Min(H*0.58, 1.35)
	mbwlnAddBox(b.pitDark, laneX0-gutterW, 0, zBack+0.01, laneX1+gutterW, pitWallH, zBack+0.10)
	// Recessed pit floor carpet/cushion
	mbwlnAddBox(b.pitDark, laneX0-gutterW, 0, zBack+0.10, laneX1+gutterW, laneY*0.35, zPitFront)

	// Side kickback walls flanking the pin deck and pit
	kickH := math.Min(H*0.42, 0.72)
	kickThick := 0.055
	mbwlnAddBox(b.maskingBody, laneX0-gutterW-kickThick, laneY-0.02, zBack, laneX0-gutterW, laneY+kickH, zPinDeckFront)
	mbwlnAddBox(b.maskingBody, laneX1+gutterW, laneY-0.02, zBack, laneX1+gutterW+kickThick, laneY+kickH, zPinDeckFront)

	// Vintage style: carved oak/walnut backstop panels and turned finial posts
	if opts.Style == "vintage" {
		mbwlnAddBox(b.maskingBody, laneX0-gutterW-kickThick, laneY, zBack, laneX1+gutterW+kickThick, pitWallH+0.18, zBack+0.14)
		// Decorative vertical wainscot ribs on backstop
		for i := 0; i < 5; i++ {
			t := float64(i) / 4.0
			rx := (laneX0 - gutterW*0.5) + t*(laneW+gutterW)
			mbwlnAddBox(b.returnHood, rx-0.025, laneY, zBack+0.14, rx+0.025, pitWallH+0.10, zBack+0.175)
		}
		// Turned finial posts at pin deck front corners
		mbwlnAddCylinderY(b.returnHood, laneX0-gutterW-kickThick*0.5, zPinDeckFront, laneY+kickH, laneY+kickH+0.14, 0.036, 0.022, 12, false, true)
		mbwlnAddSphere(b.chrome, laneX0-gutterW-kickThick*0.5, laneY+kickH+0.16, zPinDeckFront, 0.034, 8, 12)
		mbwlnAddCylinderY(b.returnHood, laneX1+gutterW+kickThick*0.5, zPinDeckFront, laneY+kickH, laneY+kickH+0.14, 0.036, 0.022, 12, false, true)
		mbwlnAddSphere(b.chrome, laneX1+gutterW+kickThick*0.5, laneY+kickH+0.16, zPinDeckFront, 0.034, 8, 12)
	}

	// Standing bowling pins in standard 4-row triangle rack (0..10)
	if opts.Pins <= 0 {
		return
	}
	pinH := math.Min(0.381, math.Min(laneW*0.38, H*0.24))
	pinR := pinH * 0.158
	if opts.Style == "vintage" {
		// Slightly stockier skittle/duckpin proportions
		pinH *= 0.88
		pinR = pinH * 0.185
	}

	// Triangle spacing scaled cleanly to lane width and pin deck depth
	colSpace := math.Min(laneW*0.24, pinR*4.4)
	rowSpace := math.Min((zPinDeckFront-zPitFront)*0.24, colSpace*0.866)
	headPinZ := zPitFront + (zPinDeckFront-zPitFront)*0.78

	placed := 0
	for row := 0; row < 4 && placed < opts.Pins; row++ {
		pinsInRow := row + 1
		zRow := headPinZ - float64(row)*rowSpace
		for col := 0; col < pinsInRow && placed < opts.Pins; col++ {
			offsetIdx := float64(col) - float64(pinsInRow-1)*0.5
			px := laneCenterX + offsetIdx*colSpace + rng.rangeFloat(-0.003, 0.003)
			pz := zRow + rng.rangeFloat(-0.003, 0.003)
			mbwlnAddBowlingPin(b.pinBody, b.pinNeck, px, laneY, pz, pinH, pinR)
			placed++
		}
	}
}

func mbwlnAddMaskingUnitAndMonitor(b *mbwlnBuilder, opts mbwlnOptions, halfW, laneY, H, zBack, zPitFront, zPinDeckFront float64) {
	colW := math.Min(0.11, halfW*0.14)
	colD := math.Min(0.24, (zPinDeckFront-zBack)*0.18)
	zMaskFront := zPitFront + (zPinDeckFront-zPitFront)*0.32
	zMaskBack := zBack

	// Support columns on left and right edges carrying the overhead masking unit
	maskBottomY := laneY + (H-laneY)*0.48
	if maskBottomY < laneY+0.62 {
		maskBottomY = math.Min(H*0.62, laneY+0.62)
	}
	mbwlnAddBox(b.maskingBody, -halfW, laneY, zMaskFront-colD, -halfW+colW, maskBottomY, zMaskFront)
	mbwlnAddBox(b.maskingBody, halfW-colW, laneY, zMaskFront-colD, halfW, maskBottomY, zMaskFront)

	// Main overhead pinsetter masking unit casing (spans full width up to H)
	maskTopY := H
	headerH := maskTopY - maskBottomY
	if headerH < 0.20 {
		maskBottomY = H - 0.20
		headerH = 0.20
	}

	switch opts.Style {
	case "vintage":
		// Heavy timber beam header with carved cornice & corbel brackets
		mbwlnAddBox(b.maskingBody, -halfW, maskBottomY, zMaskBack, halfW, maskTopY-0.08, zMaskFront)
		// Crown molding overhang reaching exact H
		mbwlnAddBox(b.returnHood, -halfW-0.02, maskTopY-0.08, zMaskBack, halfW+0.02, maskTopY, zMaskFront+0.06)
		// Decorative corbel brackets under the beam
		mbwlnAddBox(b.returnHood, -halfW+colW, maskBottomY-0.14, zMaskFront-0.12, -halfW+colW+0.12, maskBottomY, zMaskFront)
		mbwlnAddBox(b.returnHood, halfW-colW-0.12, maskBottomY-0.14, zMaskFront-0.12, halfW-colW, maskBottomY, zMaskFront)

		// Center wooden slate manual score frame
		boardW := halfW * 1.05
		boardH := headerH * 0.62
		boardY0 := maskBottomY + headerH*0.16
		mbwlnAddBox(b.returnHood, -boardW*0.5-0.03, boardY0-0.03, zMaskFront, boardW*0.5+0.03, boardY0+boardH+0.03, zMaskFront+0.04)
		mbwlnAddBox(b.neonSecondary, -boardW*0.5, boardY0, zMaskFront+0.02, boardW*0.5, boardY0+boardH, zMaskFront+0.05)

		// Twin brass lantern sconces flanking the vintage score board
		for _, sx := range []float64{-halfW * 0.72, halfW * 0.72} {
			ly := maskBottomY + headerH*0.48
			mbwlnAddBox(b.chrome, sx-0.03, ly-0.03, zMaskFront, sx+0.03, ly+0.03, zMaskFront+0.09)
			mbwlnAddCylinderY(b.neonPrimary, sx, zMaskFront+0.09, ly-0.08, ly+0.06, 0.042, 0.052, 10, true, true)
			mbwlnAddCylinderY(b.chrome, sx, zMaskFront+0.09, ly+0.06, ly+0.11, 0.062, 0.018, 10, true, true)
		}

	case "cosmic":
		// Sleek angled blacklight masking hood
		mbwlnAddBox(b.maskingBody, -halfW, maskBottomY, zMaskBack, halfW, maskTopY, zMaskFront)
		// Glowing horizontal neon light-tube bars across the masking face
		barY1 := maskBottomY + headerH*0.22
		barY2 := maskBottomY + headerH*0.78
		mbwlnAddBox(b.neonPrimary, -halfW+0.06, barY1, zMaskFront, halfW-0.06, barY1+0.032, zMaskFront+0.035)
		mbwlnAddBox(b.neonSecondary, -halfW+0.06, barY2, zMaskFront, halfW-0.06, barY2+0.032, zMaskFront+0.035)

		// Wide glowing digital LED score screen recessed in center
		scrW := halfW * 1.15
		scrH := headerH * 0.42
		scrY0 := maskBottomY + headerH*0.30
		mbwlnAddBox(b.chrome, -scrW*0.5-0.025, scrY0-0.025, zMaskFront, scrW*0.5+0.025, scrY0+scrH+0.025, zMaskFront+0.045)
		mbwlnAddBox(b.neonSecondary, -scrW*0.5, scrY0, zMaskFront+0.02, scrW*0.5, scrY0+scrH, zMaskFront+0.055)

		// Overhead UV blacklight bar suspended slightly forward of the masking unit
		uvZ := zMaskFront + 0.24
		uvY := maskTopY - 0.14
		mbwlnAddCylinderZ(b.chrome, -halfW*0.55, uvY, zMaskFront, uvZ, 0.016, 8, true)
		mbwlnAddCylinderZ(b.chrome, halfW*0.55, uvY, zMaskFront, uvZ, 0.016, 8, true)
		mbwlnAddBox(b.maskingBody, -halfW*0.70, uvY-0.03, uvZ-0.04, halfW*0.70, uvY+0.03, uvZ+0.04)
		mbwlnAddBox(b.neonPrimary, -halfW*0.64, uvY-0.042, uvZ-0.022, halfW*0.64, uvY-0.024, uvZ+0.022)

	default: // "retro"
		// Classic 1960s mid-century angled trapezoid masking unit with chrome trim & backlit marquee
		mbwlnAddBox(b.maskingBody, -halfW, maskBottomY, zMaskBack, halfW, maskTopY, zMaskFront)
		// Angled front valance overhang
		mbwlnAddBox(b.returnHood, -halfW, maskTopY-headerH*0.26, zMaskFront, halfW, maskTopY, zMaskFront+0.08)
		// Horizontal chrome molding strips
		mbwlnAddBox(b.chrome, -halfW, maskBottomY, zMaskFront, halfW, maskBottomY+0.028, zMaskFront+0.04)
		mbwlnAddBox(b.chrome, -halfW, maskTopY-headerH*0.28, zMaskFront, halfW, maskTopY-headerH*0.25, zMaskFront+0.09)

		// Backlit translucent marquee light panel across the masking face
		marqW := halfW * 1.45
		marqH := headerH * 0.44
		marqY0 := maskBottomY + headerH*0.18
		mbwlnAddBox(b.chrome, -marqW*0.5-0.025, marqY0-0.025, zMaskFront, marqW*0.5+0.025, marqY0+marqH+0.025, zMaskFront+0.04)
		mbwlnAddBox(b.neonPrimary, -marqW*0.5, marqY0, zMaskFront+0.02, marqW*0.5, marqY0+marqH, zMaskFront+0.05)

		// Cantilevered retro CRT overhead scoring monitor suspended forward on a chrome arm
		monW := math.Min(0.54, halfW*0.62)
		monH := math.Min(0.36, headerH*0.42)
		monD := 0.24
		monCX := 0.0
		monY0 := maskBottomY - monH*0.55
		if monY0 < laneY+0.85 {
			monY0 = maskBottomY + 0.06
		}
		monZFront := zMaskFront + 0.34
		// Chrome suspension boom arm
		mbwlnAddCylinderZ(b.chrome, monCX, monY0+monH*0.85, zMaskFront, monZFront-monD*0.5, 0.022, 10, true)
		// CRT monitor housing & glowing phosphor screen
		mbwlnAddBox(b.returnHood, monCX-monW*0.5, monY0, monZFront-monD, monCX+monW*0.5, monY0+monH, monZFront)
		mbwlnAddBox(b.chrome, monCX-monW*0.46, monY0+monH*0.10, monZFront, monCX+monW*0.46, monY0+monH*0.90, monZFront+0.018)
		mbwlnAddBox(b.neonSecondary, monCX-monW*0.42, monY0+monH*0.14, monZFront+0.012, monCX+monW*0.42, monY0+monH*0.86, monZFront+0.026)
	}
}

func mbwlnAddBallReturnAndBalls(b *mbwlnBuilder, opts mbwlnOptions, x0, x1, laneY, zFoul, zFront float64, rng *mbwlnRNG) {
	cx := (x0 + x1) * 0.5
	availW := x1 - x0
	rackW := math.Min(availW*0.86, 0.30)
	if rackW < 0.16 {
		rackW = availW * 0.90
	}

	// Ball return occupies the approach apron just in front of the foul line
	approachLen := zFront - zFoul
	zHoodBack := zFoul + 0.04
	zHoodFront := zHoodBack + math.Min(0.42, approachLen*0.34)
	zRackFront := zFront - math.Min(0.14, approachLen*0.10)
	if zRackFront <= zHoodFront+0.25 {
		zRackFront = zFront - 0.04
	}

	railY := laneY + 0.36
	railSep := rackW * 0.52
	railR := 0.016

	// Vertical support legs for the return rack
	legPositions := []float64{zHoodFront + 0.06, zRackFront - 0.06}
	for _, lz := range legPositions {
		mbwlnAddBox(b.chrome, cx-railSep*0.55, laneY, lz-0.025, cx-railSep*0.55+0.03, railY, lz+0.025)
		mbwlnAddBox(b.chrome, cx+railSep*0.55-0.03, laneY, lz-0.025, cx+railSep*0.55, railY, lz+0.025)
		// Crossbar tie
		mbwlnAddBox(b.chrome, cx-railSep*0.55, laneY+0.12, lz-0.018, cx+railSep*0.55, laneY+0.15, lz+0.018)
	}

	// Twin parallel return rails (upper tier + lower overflow tier when balls > 4)
	mbwlnAddCylinderZ(b.chrome, cx-railSep*0.5, railY, zHoodFront-0.04, zRackFront, railR, 10, true)
	mbwlnAddCylinderZ(b.chrome, cx+railSep*0.5, railY, zHoodFront-0.04, zRackFront, railR, 10, true)
	// Front bumper end-stop bar
	mbwlnAddBox(b.inlayDark, cx-railSep*0.62, railY-0.02, zRackFront-0.025, cx+railSep*0.62, railY+0.045, zRackFront+0.025)

	lowerRailY := laneY + 0.14
	if opts.Balls > 4 {
		mbwlnAddCylinderZ(b.chrome, cx-railSep*0.5, lowerRailY, zHoodFront-0.02, zRackFront-0.04, railR*0.85, 8, true)
		mbwlnAddCylinderZ(b.chrome, cx+railSep*0.5, lowerRailY, zHoodFront-0.02, zRackFront-0.04, railR*0.85, 8, true)
	}

	// Ball-return hood unit at the foul-line end of the rack
	hoodH := 0.56
	switch opts.Style {
	case "vintage":
		// Carved timber gravity return box with brass corner brackets
		mbwlnAddBox(b.returnHood, cx-rackW*0.52, laneY, zHoodBack, cx+rackW*0.52, laneY+hoodH, zHoodFront)
		mbwlnAddBox(b.maskingBody, cx-rackW*0.56, laneY+hoodH, zHoodBack-0.02, cx+rackW*0.56, laneY+hoodH+0.045, zHoodFront+0.02)
		// Dark recessed ball exit mouth
		mbwlnAddBox(b.pitDark, cx-rackW*0.32, railY-0.04, zHoodFront-0.02, cx+rackW*0.32, laneY+hoodH-0.08, zHoodFront+0.01)
		// Brass corner accents
		mbwlnAddBox(b.chrome, cx-rackW*0.53, laneY+hoodH-0.05, zHoodFront-0.04, cx+rackW*0.53, laneY+hoodH-0.02, zHoodFront+0.01)
	default:
		// Molded fiberglass retro / aerodynamic cosmic dome hood
		mbwlnAddBox(b.returnHood, cx-rackW*0.50, laneY, zHoodBack, cx+rackW*0.50, laneY+hoodH*0.72, zHoodFront)
		// Rounded top dome along Z
		mbwlnAddCylinderZ(b.returnHood, cx, laneY+hoodH*0.72, zHoodBack, zHoodFront, rackW*0.50, 14, true)
		// Dark arched ball exit mouth facing the rack
		mbwlnAddBox(b.pitDark, cx-rackW*0.30, railY-0.02, zHoodFront-0.02, cx+rackW*0.30, laneY+hoodH*0.74, zHoodFront+0.012)
		// Chrome or neon center fin/trim rib along top of hood
		ribSub := b.chrome
		if opts.Style == "cosmic" {
			ribSub = b.neonPrimary
		}
		mbwlnAddBox(ribSub, cx-0.018, laneY+hoodH*0.72+rackW*0.48, zHoodBack+0.02, cx+0.018, laneY+hoodH*0.72+rackW*0.55, zHoodFront-0.02)
		// Side chrome molding strip
		mbwlnAddBox(b.chrome, cx-rackW*0.52, laneY+hoodH*0.42, zHoodBack+0.02, cx+rackW*0.52, laneY+hoodH*0.46, zHoodFront-0.01)
	}

	// Bowling balls resting on the twin rails (up to 4 on top tier, 4 on lower tier)
	if opts.Balls <= 0 {
		return
	}
	ballR := math.Min(0.108, rackW*0.46)
	if opts.Style == "vintage" {
		ballR *= 0.86 // smaller duckpin / skittle wooden balls
	}
	ballSubs := []*mbwlnSubmesh{b.ballPrimary, b.ballSecondary, b.ballTertiary}
	rackLen := zRackFront - zHoodFront - 0.06
	if rackLen < ballR*2.2 {
		rackLen = ballR * 2.2
	}

	topCount := opts.Balls
	if topCount > 4 {
		topCount = 4
	}
	bottomCount := opts.Balls - topCount

	placeBall := func(idx int, tierCount int, railTopY float64) {
		t := 0.5
		if tierCount > 1 {
			t = float64(idx) / float64(tierCount-1)
		}
		bz := zHoodFront + 0.04 + ballR + t*math.Max(0, rackLen-2.0*ballR)
		// Ball settles slightly between the two rails
		sag := math.Sqrt(math.Max(0.0, ballR*ballR-(railSep*0.5)*(railSep*0.5)))
		by := railTopY + railR + sag*0.92
		sub := ballSubs[(idx+rng.intn(len(ballSubs)))%len(ballSubs)]
		mbwlnAddSphere(sub, cx, by, bz, ballR, 10, 14)

		// Subtle 3-hole finger grip cluster near top of ball
		holeR := ballR * 0.11
		holeY := by + ballR*0.93
		mbwlnAddCylinderY(b.pitDark, cx-ballR*0.18, bz-ballR*0.14, holeY, holeY+0.008, holeR, holeR, 8, false, true)
		mbwlnAddCylinderY(b.pitDark, cx+ballR*0.18, bz-ballR*0.14, holeY, holeY+0.008, holeR, holeR, 8, false, true)
		mbwlnAddCylinderY(b.pitDark, cx, bz+ballR*0.24, holeY, holeY+0.008, holeR*1.15, holeR*1.15, 8, false, true)
	}

	for i := 0; i < topCount; i++ {
		placeBall(i, topCount, railY)
	}
	for i := 0; i < bottomCount; i++ {
		placeBall(i, bottomCount, lowerRailY)
	}
}

// ============================================================================
// GLB Export & Atomic Write
// ============================================================================

func mbwlnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbwlnWriteGLB(outPath string, opts mbwlnOptions) (mbwlnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbwlnReport{}, errors.New("gen mesh bowling: output path is required")
	}
	built, rep, err := mbwlnBuildScene(opts)
	if err != nil {
		return mbwlnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbwlnReport{}, fmt.Errorf("gen mesh bowling: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbwlnReport{}, fmt.Errorf("gen mesh bowling: mkdir: %w", err)
	}
	if err := mbwlnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbwlnReport{}, fmt.Errorf("gen mesh bowling: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbwlnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbowling-*.tmp")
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
