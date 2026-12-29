package meshfu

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

var MeshfumeCommand = &clikit.Command{
	Name:    "meshfumehood",
	Summary: "Generate procedural laboratory fume hood, cleanroom glovebox, biosafety cabinet, and industrial exhaust hood GLBs",
	Define:  mfumDefine,
}

const (
	mfumDefaultPreset    = "hood"
	mfumDefaultScale     = 1.0
	mfumDefaultSash      = 0.35
	mfumDefaultGlassware = true
	mfumDefaultLit       = true
	mfumDefaultSeed      = int64(1)
)

type mfumSlot int

const (
	mfumSlotEnclosure mfumSlot = iota
	mfumSlotEpoxy
	mfumSlotGlass
	mfumSlotReagent
	mfumSlotSteel
	mfumSlotRubber
	mfumSlotEmissive
	mfumSlotCount
)

type mfumOptions struct {
	Preset    string
	Scale     float64
	Sash      float64
	Glassware bool
	Lit       bool
	Finish    string
	Seed      int64
}

type mfumReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Sash      float64    `json:"sash"`
	Glassware bool       `json:"glassware"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfumResult struct {
	clikit.Result
	mfumReport
}

func mfumDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		sash      float64
		glassware bool
		lit       bool
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfumDefaultPreset, "containment `style`: hood, glovebox, biosafety, industrial, scifi, or abandoned")
	fs.Float64Var(&scale, "scale", mfumDefaultScale, "uniform scale `factor` (> 0)")
	fs.Float64Var(&sash, "sash", mfumDefaultSash, "vertical glass sash open `height` in 0.0..1.0")
	fs.BoolVar(&glassware, "glassware", mfumDefaultGlassware, "populate interior workdeck with flasks, beakers, and reagent bottles")
	fs.BoolVar(&lit, "lit", mfumDefaultLit, "include lit interior fluorescent, UV, or containment task light")
	fs.StringVar(&finish, "finish", "", "surface `finish`: clinical, gray, steel, weathered, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mfumDefaultSeed, "deterministic PRNG `seed` for glassware placement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fumehood takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fumehood needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "hood", "glovebox", "biosafety", "industrial", "scifi", "abandoned":
		default:
			return clikit.Usagef("-style must be hood, glovebox, biosafety, industrial, scifi, or abandoned, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(sash) || math.IsInf(sash, 0) || sash < 0 || sash > 1 {
			return clikit.Usagef("-sash must be finite and in [0, 1], got %v", sash)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" {
			switch finishNorm {
			case "clinical", "gray", "steel", "weathered", "scifi":
			default:
				return clikit.Usagef("-finish must be clinical, gray, steel, weathered, or scifi, got %q", finish)
			}
		}

		opts := mfumOptions{
			Preset:    presetNorm,
			Scale:     scale,
			Sash:      sash,
			Glassware: glassware,
			Lit:       lit,
			Finish:    finishNorm,
			Seed:      seed,
		}

		rep, err := mfumWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfumResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfumehood"},
			mfumReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, sash=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Sash, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfumPalette struct {
	enclosure    [3]float32
	enclosureR   float32
	enclosureM   float32
	epoxy        [3]float32
	epoxyR       float32
	glass        [3]float32
	glassAlpha   float32
	reagent      [3]float32
	reagentEmiss [3]float32
	steel        [3]float32
	steelR       float32
	steelM       float32
	rubber       [3]float32
	rubberR      float32
	lampBase     [3]float32
	lampEmiss    [3]float32
	lampOffBase  [3]float32
}

func mfumDefaultFinishForPreset(preset string) string {
	switch preset {
	case "glovebox", "industrial":
		return "steel"
	case "biosafety":
		return "clinical"
	case "scifi":
		return "scifi"
	case "abandoned":
		return "weathered"
	default:
		return "gray"
	}
}

func mfumPaletteFor(finish, preset string) mfumPalette {
	var p mfumPalette
	switch finish {
	case "clinical":
		p = mfumPalette{
			enclosure:   [3]float32{0.86, 0.90, 0.93},
			enclosureR:  0.34,
			enclosureM:  0.12,
			epoxy:       [3]float32{0.08, 0.16, 0.30},
			epoxyR:      0.26,
			glass:       [3]float32{0.78, 0.92, 0.97},
			glassAlpha:  0.32,
			reagent:     [3]float32{0.10, 0.62, 0.88},
			steel:       [3]float32{0.74, 0.78, 0.81},
			steelR:      0.26,
			steelM:      0.86,
			rubber:      [3]float32{0.06, 0.07, 0.08},
			rubberR:     0.78,
			lampBase:    [3]float32{0.86, 0.95, 1.00},
			lampEmiss:   [3]float32{0.72, 0.88, 1.00},
			lampOffBase: [3]float32{0.58, 0.63, 0.68},
		}
	case "steel":
		p = mfumPalette{
			enclosure:   [3]float32{0.62, 0.66, 0.70},
			enclosureR:  0.32,
			enclosureM:  0.78,
			epoxy:       [3]float32{0.09, 0.10, 0.11},
			epoxyR:      0.34,
			glass:       [3]float32{0.80, 0.90, 0.94},
			glassAlpha:  0.30,
			reagent:     [3]float32{0.18, 0.72, 0.42},
			steel:       [3]float32{0.78, 0.80, 0.83},
			steelR:      0.24,
			steelM:      0.90,
			rubber:      [3]float32{0.05, 0.05, 0.06},
			rubberR:     0.80,
			lampBase:    [3]float32{0.96, 0.98, 1.00},
			lampEmiss:   [3]float32{0.88, 0.94, 1.00},
			lampOffBase: [3]float32{0.55, 0.58, 0.60},
		}
	case "weathered":
		p = mfumPalette{
			enclosure:   [3]float32{0.44, 0.43, 0.37},
			enclosureR:  0.78,
			enclosureM:  0.18,
			epoxy:       [3]float32{0.07, 0.07, 0.06},
			epoxyR:      0.66,
			glass:       [3]float32{0.56, 0.60, 0.54},
			glassAlpha:  0.42,
			reagent:     [3]float32{0.48, 0.54, 0.14},
			steel:       [3]float32{0.42, 0.34, 0.28},
			steelR:      0.68,
			steelM:      0.62,
			rubber:      [3]float32{0.08, 0.08, 0.07},
			rubberR:     0.88,
			lampBase:    [3]float32{0.78, 0.84, 0.64},
			lampEmiss:   [3]float32{0.42, 0.52, 0.28},
			lampOffBase: [3]float32{0.34, 0.36, 0.33},
		}
	case "scifi":
		p = mfumPalette{
			enclosure:    [3]float32{0.84, 0.86, 0.89},
			enclosureR:   0.26,
			enclosureM:   0.25,
			epoxy:        [3]float32{0.08, 0.09, 0.12},
			epoxyR:       0.22,
			glass:        [3]float32{0.68, 0.88, 0.96},
			glassAlpha:   0.28,
			reagent:      [3]float32{0.96, 0.56, 0.08},
			reagentEmiss: [3]float32{0.65, 0.34, 0.04},
			steel:        [3]float32{0.54, 0.58, 0.64},
			steelR:       0.24,
			steelM:       0.88,
			rubber:       [3]float32{0.06, 0.06, 0.08},
			rubberR:      0.72,
			lampBase:     [3]float32{1.00, 0.72, 0.20},
			lampEmiss:    [3]float32{1.00, 0.58, 0.10},
			lampOffBase:  [3]float32{0.46, 0.38, 0.28},
		}
	default: // gray
		p = mfumPalette{
			enclosure:   [3]float32{0.76, 0.74, 0.68},
			enclosureR:  0.42,
			enclosureM:  0.14,
			epoxy:       [3]float32{0.05, 0.05, 0.06},
			epoxyR:      0.24,
			glass:       [3]float32{0.80, 0.90, 0.93},
			glassAlpha:  0.30,
			reagent:     [3]float32{0.14, 0.54, 0.82},
			steel:       [3]float32{0.72, 0.75, 0.78},
			steelR:      0.28,
			steelM:      0.86,
			rubber:      [3]float32{0.05, 0.05, 0.06},
			rubberR:     0.80,
			lampBase:    [3]float32{0.95, 0.98, 1.00},
			lampEmiss:   [3]float32{0.86, 0.94, 1.00},
			lampOffBase: [3]float32{0.56, 0.60, 0.62},
		}
	}

	if preset == "biosafety" && finish == "clinical" {
		p.epoxy = [3]float32{0.12, 0.32, 0.62}
		p.epoxyR = 0.28
	}
	return p
}

// mfumRNG is a deterministic splitmix64 PRNG so outputs never vary across platforms.
type mfumRNG struct {
	state uint64
}

func mfumNewRNG(seed int64) *mfumRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mfumRNG{state: s}
}

func (r *mfumRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfumRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mfumRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mfumSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mfumNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func (m *mfumSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfumNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfumSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfumSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func (m *mfumSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w := x1 - x0
	h := y1 - y0
	d := z1 - z0

	// +Z front
	a := m.addVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := m.addVertex(x1, y0, z1, 0, 0, 1, w, 0)
	c := m.addVertex(x1, y1, z1, 0, 0, 1, w, h)
	e := m.addVertex(x0, y1, z1, 0, 0, 1, 0, h)
	m.addQuad(a, b, c, e)

	// -Z back
	a = m.addVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = m.addVertex(x0, y0, z0, 0, 0, -1, w, 0)
	c = m.addVertex(x0, y1, z0, 0, 0, -1, w, h)
	e = m.addVertex(x1, y1, z0, 0, 0, -1, 0, h)
	m.addQuad(a, b, c, e)

	// +X right
	a = m.addVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 1, 0, 0, d, 0)
	c = m.addVertex(x1, y1, z0, 1, 0, 0, d, h)
	e = m.addVertex(x1, y1, z1, 1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// -X left
	a = m.addVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = m.addVertex(x0, y0, z1, -1, 0, 0, d, 0)
	c = m.addVertex(x0, y1, z1, -1, 0, 0, d, h)
	e = m.addVertex(x0, y1, z0, -1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// +Y top
	a = m.addVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = m.addVertex(x1, y1, z1, 0, 1, 0, w, 0)
	c = m.addVertex(x1, y1, z0, 0, 1, 0, w, d)
	e = m.addVertex(x0, y1, z0, 0, 1, 0, 0, d)
	m.addQuad(a, b, c, e)

	// -Y bottom
	a = m.addVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 0, -1, 0, w, 0)
	c = m.addVertex(x1, y0, z1, 0, -1, 0, w, d)
	e = m.addVertex(x0, y0, z1, 0, -1, 0, 0, d)
	m.addQuad(a, b, c, e)
}

// addRotatedBoxY appends a box centered at (cx, cy, cz) with half-extents (hx, hy, hz) rotated around Y.
func (m *mfumSubmesh) addRotatedBoxY(cx, cy, cz, hx, hy, hz, yaw float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	cs := math.Cos(yaw)
	sn := math.Sin(yaw)
	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cs + lz*sn, cy + ly, cz - lx*sn + lz*cs
	}
	nform := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cs + nz*sn, ny, -nx*sn + nz*cs
	}

	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nform(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xform(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addRotatedBoxX appends a box centered at (cx, cy, cz) with half-extents (hx, hy, hz) pitched around X.
func (m *mfumSubmesh) addRotatedBoxX(cx, cy, cz, hx, hy, hz, pitch float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	cs := math.Cos(pitch)
	sn := math.Sin(pitch)
	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx, cy + ly*cs - lz*sn, cz + ly*sn + lz*cs
	}
	nform := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx, ny*cs - nz*sn, ny*sn + nz*cs
	}

	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nform(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xform(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addRotatedBoxZ appends a box centered at (cx, cy, cz) with half-extents (hx, hy, hz) rolled around Z.
func (m *mfumSubmesh) addRotatedBoxZ(cx, cy, cz, hx, hy, hz, roll float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	cs := math.Cos(roll)
	sn := math.Sin(roll)
	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cs - ly*sn, cy + lx*sn + ly*cs, cz + lz
	}
	nform := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cs - ny*sn, nx*sn + ny*cs, nz
	}

	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nform(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xform(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addFrustumY appends a vertical cylinder or tapered frustum along Y from y0 to y1.
func (m *mfumSubmesh) addFrustumY(cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	h := y1 - y0
	slope := (r0 - r1) / h

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		v0 := m.addVertex(cx+r0*c0, y0, cz+r0*s0, c0, slope, s0, t0, 0)
		v1 := m.addVertex(cx+r0*c1, y0, cz+r0*s1, c1, slope, s1, t1, 0)
		v2 := m.addVertex(cx+r1*c1, y1, cz+r1*s1, c1, slope, s1, t1, 1)
		v3 := m.addVertex(cx+r1*c0, y1, cz+r1*s0, c0, slope, s0, t0, 1)
		m.addQuad(v0, v3, v2, v1)
	}

	if capTop && r1 > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+r1*c, y1, cz+r1*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if capBot && r0 > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+r0*c, y0, cz+r0*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addTube appends a tapered cylindrical segment between arbitrary 3D points p0 and p1.
func (m *mfumSubmesh) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Choose orthogonal basis (u, v) perpendicular to axis a.
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = mfumNormalize3(-az, 0, ax)
	} else {
		ux, uy, uz = mfumNormalize3(0, -az, ay)
	}
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0x, n0y, n0z := ux*c0+vx*s0, uy*c0+vy*s0, uz*c0+vz*s0
		n1x, n1y, n1z := ux*c1+vx*s1, uy*c1+vy*s1, uz*c1+vz*s1

		v0 := m.addVertex(p0[0]+r0*n0x, p0[1]+r0*n0y, p0[2]+r0*n0z, n0x, n0y, n0z, t0, 0)
		v1 := m.addVertex(p0[0]+r0*n1x, p0[1]+r0*n1y, p0[2]+r0*n1z, n1x, n1y, n1z, t1, 0)
		v2 := m.addVertex(p1[0]+r1*n1x, p1[1]+r1*n1y, p1[2]+r1*n1z, n1x, n1y, n1z, t1, 1)
		v3 := m.addVertex(p1[0]+r1*n0x, p1[1]+r1*n0y, p1[2]+r1*n0z, n0x, n0y, n0z, t0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	if cap0 && r0 > 1e-6 {
		center := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			nx, ny, nz := ux*c+vx*s, uy*c+vy*s, uz*c+vz*s
			ring[i] = m.addVertex(p0[0]+r0*nx, p0[1]+r0*ny, p0[2]+r0*nz, -ax, -ay, -az, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		center := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			nx, ny, nz := ux*c+vx*s, uy*c+vy*s, uz*c+vz*s
			ring[i] = m.addVertex(p1[0]+r1*nx, p1[1]+r1*ny, p1[2]+r1*nz, ax, ay, az, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addRingAroundZ appends a circular flange/torus ring lying in a plane perpendicular to Z (with optional pitch around X).
func (m *mfumSubmesh) addPortRing(cx, cy, cz, majorR, minorR, pitch float64, segMajor, segMinor int) {
	csP := math.Cos(pitch)
	snP := math.Sin(pitch)
	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx, cy + ly*csP - lz*snP, cz + ly*snP + lz*csP
	}
	nform := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx, ny*csP - nz*snP, ny*snP + nz*csP
	}

	for i := 0; i < segMajor; i++ {
		u0 := float64(i) / float64(segMajor)
		u1 := float64(i+1) / float64(segMajor)
		a0, a1 := u0*2*math.Pi, u1*2*math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < segMinor; j++ {
			v0 := float64(j) / float64(segMinor)
			v1 := float64(j+1) / float64(segMinor)
			b0, b1 := v0*2*math.Pi, v1*2*math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (float64, float64, float64, float64, float64, float64) {
				r := majorR + minorR*cb
				px, py, pz := xform(r*ca, r*sa, minorR*sb)
				nx, ny, nz := nform(cb*ca, cb*sa, sb)
				return px, py, pz, nx, ny, nz
			}

			p00x, p00y, p00z, n00x, n00y, n00z := pt(ca0, sa0, cb0, sb0)
			p10x, p10y, p10z, n10x, n10y, n10z := pt(ca1, sa1, cb0, sb0)
			p11x, p11y, p11z, n11x, n11y, n11z := pt(ca1, sa1, cb1, sb1)
			p01x, p01y, p01z, n01x, n01y, n01z := pt(ca0, sa0, cb1, sb1)

			q0 := m.addVertex(p00x, p00y, p00z, n00x, n00y, n00z, u0, v0)
			q1 := m.addVertex(p10x, p10y, p10z, n10x, n10y, n10z, u1, v0)
			q2 := m.addVertex(p11x, p11y, p11z, n11x, n11y, n11z, u1, v1)
			q3 := m.addVertex(p01x, p01y, p01z, n01x, n01y, n01z, u0, v1)
			m.addQuad(q0, q1, q2, q3)
		}
	}
}

// addPyramidFrustum appends a 4-sided rectangular frustum from y0 to y1.
func (m *mfumSubmesh) addPyramidFrustum(cx, cz, y0, y1, w0, d0, w1, d1 float64) {
	if y1 <= y0 {
		return
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	b0 := [3]float64{cx - hw0, y0, cz + hd0}
	b1 := [3]float64{cx + hw0, y0, cz + hd0}
	b2 := [3]float64{cx + hw0, y0, cz - hd0}
	b3 := [3]float64{cx - hw0, y0, cz - hd0}

	t0 := [3]float64{cx - hw1, y1, cz + hd1}
	t1 := [3]float64{cx + hw1, y1, cz + hd1}
	t2 := [3]float64{cx + hw1, y1, cz - hd1}
	t3 := [3]float64{cx - hw1, y1, cz - hd1}

	addFace := func(p0, p1, p2, p3 [3]float64) {
		e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		e2x, e2y, e2z := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
		v3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	addFace(b0, b1, t1, t0) // front
	addFace(b1, b2, t2, t1) // right
	addFace(b2, b3, t3, t2) // back
	addFace(b3, b0, t0, t3) // left
	addFace(t0, t1, t2, t3) // top
	addFace(b3, b2, b1, b0) // bottom
}

type mfumBuilder struct {
	slots [mfumSlotCount]*mfumSubmesh
	rng   *mfumRNG
	opts  mfumOptions
}

func mfumNewBuilder(opts mfumOptions) *mfumBuilder {
	b := &mfumBuilder{
		rng:  mfumNewRNG(opts.Seed),
		opts: opts,
	}
	for i := range b.slots {
		b.slots[i] = &mfumSubmesh{}
	}
	return b
}

// mfumAddErlenmeyerFlask places an upright Erlenmeyer flask with liquid reagent inside.
func (b *mfumBuilder) addErlenmeyerFlask(x, y, z, radius, height, fillFrac float64) {
	glass := b.slots[mfumSlotGlass]
	reag := b.slots[mfumSlotReagent]
	bodyH := height * 0.62
	neckR := radius * 0.28
	glass.addFrustumY(x, y, y+bodyH, z, radius, neckR, 14, true, false)
	glass.addFrustumY(x, y+bodyH, y+height, z, neckR, neckR*1.04, 12, false, false)
	glass.addFrustumY(x, y+height, y+height+0.008, z, neckR*1.04, neckR*1.25, 12, false, true)
	if fillFrac > 0.05 {
		lh := bodyH * fillFrac
		topR := radius + (neckR-radius)*(lh/bodyH)
		reag.addFrustumY(x, y+0.004, y+lh, z, radius*0.90, topR*0.90, 12, true, true)
	}
}

// mfumAddBeaker places a cylindrical lab beaker with reagent liquid inside.
func (b *mfumBuilder) addBeaker(x, y, z, radius, height, fillFrac float64) {
	glass := b.slots[mfumSlotGlass]
	reag := b.slots[mfumSlotReagent]
	glass.addFrustumY(x, y, y+height, z, radius, radius, 14, true, false)
	glass.addFrustumY(x, y+height, y+height+0.006, z, radius, radius*1.08, 14, false, true)
	if fillFrac > 0.05 {
		reag.addFrustumY(x, y+0.004, y+height*fillFrac, z, radius*0.89, radius*0.89, 12, true, true)
	}
}

// mfumAddReagentBottle places a glass reagent bottle with a dark cap and liquid level.
func (b *mfumBuilder) addReagentBottle(x, y, z, radius, height, fillFrac float64) {
	glass := b.slots[mfumSlotGlass]
	reag := b.slots[mfumSlotReagent]
	rubber := b.slots[mfumSlotRubber]
	bodyH := height * 0.68
	shoulderH := height * 0.14
	neckR := radius * 0.42
	glass.addFrustumY(x, y, y+bodyH, z, radius, radius, 12, true, false)
	glass.addFrustumY(x, y+bodyH, y+bodyH+shoulderH, z, radius, neckR, 12, false, false)
	glass.addFrustumY(x, y+bodyH+shoulderH, y+height, z, neckR, neckR, 10, false, false)
	rubber.addFrustumY(x, y+height-0.01, y+height+0.022, z, neckR*1.12, neckR*1.12, 10, true, true)
	if fillFrac > 0.05 {
		reag.addFrustumY(x, y+0.004, y+bodyH*fillFrac, z, radius*0.88, radius*0.88, 10, true, true)
	}
}

// mfumAddTippedFlask places a knocked-over flask lying on its side with a reagent puddle.
func (b *mfumBuilder) addTippedFlask(x, y, z, yaw, radius, length float64) {
	glass := b.slots[mfumSlotGlass]
	reag := b.slots[mfumSlotReagent]
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	cy := y + radius*0.82
	p0 := [3]float64{x, cy, z}
	p1 := [3]float64{x + cs*length*0.65, cy, z + sn*length*0.65}
	p2 := [3]float64{x + cs*length, cy, z + sn*length}
	glass.addTube(p0, p1, radius, radius*0.30, 12, true, false)
	glass.addTube(p1, p2, radius*0.30, radius*0.34, 10, false, true)
	// Shallow spilled puddle beside the flask neck.
	reag.addFrustumY(p2[0]+cs*0.04, y+0.001, y+0.005, p2[2]+sn*0.04, radius*1.35, radius*1.25, 12, true, true)
}

// mfumAddUtilityValve places a wall-mounted lab gas/water needle valve knob and nozzle.
func (b *mfumBuilder) addUtilityValve(x, y, z, side float64) {
	steel := b.slots[mfumSlotSteel]
	rubber := b.slots[mfumSlotRubber]
	// Escutcheon plate on front post + turret valve body.
	steel.addTube([3]float64{x, y, z}, [3]float64{x, y, z + 0.035}, 0.020, 0.016, 10, true, true)
	rubber.addTube([3]float64{x, y, z + 0.035}, [3]float64{x, y, z + 0.056}, 0.022, 0.018, 8, true, true)
	// Interior barbed gas/water nozzle pointing inward.
	steel.addTube([3]float64{x - side*0.03, y, z - 0.14}, [3]float64{x - side*0.09, y - 0.03, z - 0.14}, 0.012, 0.008, 8, true, true)
}

// mfumPopulateWorkdeck places deterministic lab glassware inside [x0,x1] x [z0,z1] on surface yDeck.
func (b *mfumBuilder) populateWorkdeck(x0, x1, yDeck, z0, z1 float64, tipped bool) {
	if !b.opts.Glassware {
		return
	}
	spanX := x1 - x0
	spanZ := z1 - z0

	// 1. Large Erlenmeyer flask on left-center.
	fx1 := x0 + spanX*b.rng.rangeF(0.20, 0.30)
	fz1 := z0 + spanZ*b.rng.rangeF(0.45, 0.65)
	if tipped {
		b.addTippedFlask(fx1, yDeck, fz1, b.rng.rangeF(0.2, 1.4), 0.052, 0.16)
	} else {
		b.addErlenmeyerFlask(fx1, yDeck, fz1, 0.055, 0.165, b.rng.rangeF(0.35, 0.68))
	}

	// 2. Cylindrical beaker near center.
	bx := x0 + spanX*b.rng.rangeF(0.42, 0.56)
	bz := z0 + spanZ*b.rng.rangeF(0.50, 0.72)
	b.addBeaker(bx, yDeck, bz, 0.044, 0.115, b.rng.rangeF(0.40, 0.78))

	// 3. Secondary small flask.
	fx2 := x0 + spanX*b.rng.rangeF(0.58, 0.68)
	fz2 := z0 + spanZ*b.rng.rangeF(0.28, 0.48)
	b.addErlenmeyerFlask(fx2, yDeck, fz2, 0.040, 0.125, b.rng.rangeF(0.28, 0.60))

	// 4. Pair of reagent bottles toward the rear right.
	rx1 := x0 + spanX*b.rng.rangeF(0.74, 0.82)
	rz1 := z0 + spanZ*b.rng.rangeF(0.22, 0.38)
	b.addReagentBottle(rx1, yDeck, rz1, 0.036, 0.155, b.rng.rangeF(0.45, 0.82))

	rx2 := x0 + spanX*b.rng.rangeF(0.84, 0.90)
	rz2 := z0 + spanZ*b.rng.rangeF(0.34, 0.52)
	if tipped {
		b.addTippedFlask(rx2-0.06, yDeck, rz2+0.04, b.rng.rangeF(-2.4, -1.2), 0.038, 0.13)
	} else {
		b.addReagentBottle(rx2, yDeck, rz2, 0.032, 0.130, b.rng.rangeF(0.30, 0.75))
	}

	// 5. Simple stainless retort ring stand near rear-left.
	sx := x0 + spanX*0.18
	sz := z0 + spanZ*0.24
	steel := b.slots[mfumSlotSteel]
	steel.addBox(sx-0.065, yDeck, sz-0.045, sx+0.065, yDeck+0.010, sz+0.045)
	steel.addFrustumY(sx-0.04, yDeck+0.010, yDeck+0.36, sz-0.02, 0.006, 0.006, 8, false, true)
	steel.addTube([3]float64{sx - 0.04, yDeck + 0.22, sz - 0.02}, [3]float64{sx + 0.04, yDeck + 0.22, sz + 0.02}, 0.005, 0.005, 6, true, true)
}

// buildClassicHood constructs both the standard "hood" and weathered "abandoned" walk-up fume hoods.
func (b *mfumBuilder) buildClassicHood(abandoned bool) {
	enc := b.slots[mfumSlotEnclosure]
	epx := b.slots[mfumSlotEpoxy]
	gls := b.slots[mfumSlotGlass]
	stl := b.slots[mfumSlotSteel]
	rub := b.slots[mfumSlotRubber]
	ems := b.slots[mfumSlotEmissive]

	w := 1.52
	d := 0.86
	hw := w * 0.5
	hd := d * 0.5

	// Lower chemical storage base cabinet (y: 0.0 .. 0.88).
	kickH := 0.09
	baseH := 0.88
	enc.addBox(-hw+0.03, 0, -hd+0.02, hw-0.03, kickH, hd-0.06)  // recessed toe-kick plinth
	enc.addBox(-hw, kickH, -hd, hw, baseH, hd-0.02)             // main cabinet carcass
	rub.addBox(-hw+0.02, 0, hd-0.065, hw-0.02, kickH, hd-0.055) // black kick strip

	// Double lower cabinet doors with handles.
	doorGap := 0.008
	doorH := baseH - kickH - 0.04
	doorY0 := kickH + 0.02
	doorY1 := doorY0 + doorH
	doorW := (w - 0.06 - doorGap) * 0.5

	// Left door (closed).
	enc.addBox(-hw+0.03, doorY0, hd-0.02, -doorGap*0.5, doorY1, hd+0.006)
	stl.addBox(-0.07, doorY1-0.16, hd+0.006, -0.052, doorY1-0.04, hd+0.028)

	// Right door (ajar/askew on abandoned preset).
	if abandoned {
		enc.addRotatedBoxY(hw-0.03-doorW*0.42, (doorY0+doorY1)*0.5, hd+0.06, doorW*0.5, doorH*0.5, 0.013, 0.42)
		stl.addRotatedBoxY(0.11, doorY1-0.10, hd+0.15, 0.009, 0.06, 0.012, 0.42)
	} else {
		enc.addBox(doorGap*0.5, doorY0, hd-0.02, hw-0.03, doorY1, hd+0.006)
		stl.addBox(0.052, doorY1-0.16, hd+0.006, 0.07, doorY1-0.04, hd+0.028)
	}

	// Black chemical-resistant epoxy worktop with recessed spill lip (y: 0.88 .. 0.93).
	deckTop := 0.93
	epx.addBox(-hw-0.015, baseH, -hd-0.01, hw+0.015, deckTop-0.012, hd+0.025)
	// Raised spill-containment perimeter rim around work surface.
	rimH := deckTop
	epx.addBox(-hw-0.015, deckTop-0.012, -hd-0.01, -hw+0.11, rimH, hd+0.025)
	epx.addBox(hw-0.11, deckTop-0.012, -hd-0.01, hw+0.015, rimH, hd+0.025)
	epx.addBox(-hw+0.11, deckTop-0.012, -hd-0.01, hw-0.11, rimH, -hd+0.10)
	// Front airfoil sill bar raised slightly above epoxy deck for laminar intake.
	stl.addBox(-hw+0.12, deckTop+0.012, hd-0.045, hw-0.12, deckTop+0.038, hd+0.018)
	stl.addBox(-hw+0.12, deckTop-0.005, hd-0.03, -hw+0.15, deckTop+0.012, hd+0.005)
	stl.addBox(hw-0.15, deckTop-0.005, hd-0.03, hw-0.12, deckTop+0.012, hd+0.005)

	// Upper fume hood superstructure (y: 0.93 .. 2.26).
	hoodTop := 2.26
	postW := 0.13
	backT := 0.08
	headerH := 0.34
	openTop := hoodTop - headerH

	// Left & right double-walled side jambs / service chases.
	enc.addBox(-hw, deckTop, -hd, -hw+postW, hoodTop, hd)
	enc.addBox(hw-postW, deckTop, -hd, hw, hoodTop, hd)
	// Rear exterior shell + roof deck.
	enc.addBox(-hw+postW, deckTop, -hd, hw-postW, hoodTop, -hd+backT)
	enc.addBox(-hw, hoodTop-0.06, -hd, hw, hoodTop, hd)
	// Front upper header valance (hides sash counterweight & task light).
	enc.addBox(-hw+postW, openTop, hd-0.14, hw-postW, hoodTop-0.06, hd)
	// Front bypass louver grille on header.
	for i := 0; i < 4; i++ {
		ly := openTop + 0.07 + float64(i)*0.055
		stl.addBox(-hw+postW+0.08, ly, hd-0.005, hw-postW-0.08, ly+0.016, hd+0.012)
	}

	// Interior rear exhaust baffle panel with upper & lower slots.
	baffleZ := -hd + backT + 0.07
	enc.addBox(-hw+postW+0.01, deckTop+0.06, baffleZ, hw-postW-0.01, openTop-0.10, baffleZ+0.025)
	// Baffle standoffs.
	stl.addBox(-hw+postW+0.12, deckTop+0.25, -hd+backT, -hw+postW+0.15, deckTop+0.28, baffleZ)
	stl.addBox(hw-postW-0.15, deckTop+0.25, -hd+backT, hw-postW-0.12, deckTop+0.28, baffleZ)

	// Vertical sash tracks on interior of front posts.
	trackZ0 := hd - 0.085
	trackZ1 := hd - 0.045
	stl.addBox(-hw+postW, deckTop+0.03, trackZ0, -hw+postW+0.022, openTop, trackZ1)
	stl.addBox(hw-postW-0.022, deckTop+0.03, trackZ0, hw-postW, openTop, trackZ1)

	// Sliding vertical glass sash window driven by -sash (0.0 = closed, 1.0 = fully open).
	openSpan := (openTop - (deckTop + 0.04)) * 0.72
	sashBottom := deckTop + 0.04 + b.opts.Sash*openSpan
	sashH := openTop - (deckTop + 0.04)
	sashTop := math.Min(sashBottom+sashH, hoodTop-0.08)
	sashX0 := -hw + postW + 0.018
	sashX1 := hw - postW - 0.018
	sashZ := hd - 0.065

	if abandoned {
		// Slightly crooked sash frame and fractured glass panes.
		sashCY := (sashBottom + sashTop) * 0.5
		sashHalfW := (sashX1 - sashX0) * 0.5
		stl.addRotatedBoxZ(0, sashBottom+0.018, sashZ, sashHalfW, 0.018, 0.018, -0.055)
		gls.addRotatedBoxZ(-sashHalfW*0.35, sashCY, sashZ, sashHalfW*0.58, (sashTop-sashBottom)*0.44, 0.005, -0.055)
		gls.addRotatedBoxZ(sashHalfW*0.42, sashCY+0.05, sashZ, sashHalfW*0.44, (sashTop-sashBottom)*0.34, 0.005, -0.09)
		// Dark crack stress line across pane.
		rub.addRotatedBoxZ(0.05, sashCY, sashZ+0.006, 0.006, (sashTop-sashBottom)*0.38, 0.004, 0.42)
	} else {
		// Clean sash bottom pull rail + side stiles + tempered glass pane.
		stl.addBox(sashX0, sashBottom, sashZ-0.018, sashX1, sashBottom+0.032, sashZ+0.018)
		stl.addBox(sashX0, sashBottom+0.032, sashZ-0.014, sashX0+0.024, sashTop, sashZ+0.014)
		stl.addBox(sashX1-0.024, sashBottom+0.032, sashZ-0.014, sashX1, sashTop, sashZ+0.014)
		rub.addBox(sashX0+0.024, sashBottom+0.030, sashZ-0.008, sashX1-0.024, sashBottom+0.036, sashZ+0.008)
		gls.addBox(sashX0+0.024, sashBottom+0.036, sashZ-0.004, sashX1-0.024, sashTop, sashZ+0.004)
		// Ergonomic sash pull handle.
		stl.addBox(-0.18, sashBottom+0.006, sashZ+0.018, 0.18, sashBottom+0.022, sashZ+0.044)
	}

	// Utility valves on left & right front posts (gas, vacuum, cold water).
	b.addUtilityValve(-hw+postW*0.5, deckTop+0.26, hd, -1)
	b.addUtilityValve(-hw+postW*0.5, deckTop+0.42, hd, -1)
	b.addUtilityValve(hw-postW*0.5, deckTop+0.26, hd, 1)
	// Recessed cup sink + gooseneck water faucet on right interior deck.
	epx.addFrustumY(hw-postW-0.10, deckTop-0.018, deckTop-0.002, -0.08, 0.052, 0.055, 12, true, true)
	stl.addFrustumY(hw-postW-0.10, deckTop-0.012, deckTop+0.24, -0.16, 0.009, 0.009, 8, false, true)
	stl.addTube([3]float64{hw - postW - 0.10, deckTop + 0.24, -0.16}, [3]float64{hw - postW - 0.10, deckTop + 0.26, -0.09}, 0.009, 0.008, 8, true, true)
	stl.addTube([3]float64{hw - postW - 0.10, deckTop + 0.26, -0.09}, [3]float64{hw - postW - 0.10, deckTop + 0.19, -0.08}, 0.008, 0.007, 8, true, true)

	// Interior fluorescent task light fixture on upper chamber ceiling.
	lampY := openTop + 0.02
	stl.addBox(-0.46, lampY+0.02, -0.08, 0.46, lampY+0.06, 0.10)
	ems.addBox(-0.42, lampY, -0.05, 0.42, lampY+0.022, 0.07)

	// Airflow monitor gauge on left upper front post.
	epx.addBox(-hw+0.025, openTop+0.06, hd-0.002, -hw+postW-0.02, openTop+0.19, hd+0.018)
	ems.addBox(-hw+0.036, openTop+0.10, hd+0.018, -hw+postW-0.032, openTop+0.15, hd+0.022)

	// Overhead exhaust duct collar & damper flange on roof (y: 2.26 .. 2.56).
	ductX, ductZ := 0.0, -0.10
	stl.addFrustumY(ductX, hoodTop, hoodTop+0.035, ductZ, 0.175, 0.175, 18, true, true)
	stl.addFrustumY(ductX, hoodTop+0.035, hoodTop+0.28, ductZ, 0.145, 0.145, 18, false, true)
	rub.addFrustumY(ductX, hoodTop+0.26, hoodTop+0.295, ductZ, 0.156, 0.156, 18, true, true)

	// Populate interior workdeck with flasks, beakers, and reagent bottles.
	b.populateWorkdeck(-hw+postW+0.04, hw-postW-0.20, deckTop-0.012, baffleZ+0.05, hd-0.14, abandoned)
}

// buildGlovebox constructs a sealed BSL-3/BSL-4 cleanroom isolator glovebox with dual ports,
// protruding black neoprene gauntlets, side airlock antechamber, and pressure gauges.
func (b *mfumBuilder) buildGlovebox() {
	enc := b.slots[mfumSlotEnclosure]
	epx := b.slots[mfumSlotEpoxy]
	gls := b.slots[mfumSlotGlass]
	stl := b.slots[mfumSlotSteel]
	rub := b.slots[mfumSlotRubber]
	ems := b.slots[mfumSlotEmissive]

	w := 1.44
	d := 0.80
	hw := w * 0.5
	hd := d * 0.5

	// Heavy tubular steel stand frame with rubber leveling feet (y: 0.0 .. 0.90).
	standH := 0.90
	legOffX := hw - 0.07
	legOffZ := hd - 0.07
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legOffX, sz*legOffZ
			rub.addFrustumY(lx, 0, 0.035, lz, 0.038, 0.032, 10, true, true)
			stl.addBox(lx-0.025, 0.035, lz-0.025, lx+0.025, standH, lz+0.025)
		}
	}
	// Lower cross-braces & under-bench vacuum pump shelf.
	stl.addBox(-legOffX, 0.22, -legOffZ-0.02, legOffX, 0.26, -legOffZ+0.02)
	stl.addBox(-legOffX, 0.22, legOffZ-0.02, legOffX, 0.26, legOffZ+0.02)
	stl.addBox(-legOffX-0.02, 0.22, -legOffZ, -legOffX+0.02, 0.26, legOffZ)
	stl.addBox(legOffX-0.02, 0.22, -legOffZ, legOffX+0.02, 0.26, legOffZ)
	enc.addBox(-legOffX+0.03, 0.26, -legOffZ+0.03, legOffX-0.03, 0.29, legOffZ-0.03)
	// Vacuum pump unit sitting on lower shelf.
	epx.addBox(-0.42, 0.29, -0.18, -0.08, 0.50, 0.16)
	stl.addFrustumY(-0.25, 0.50, standH, -0.02, 0.022, 0.022, 10, false, false)

	// Sealed stainless isolator chamber body (y: 0.90 .. 1.82).
	chY0 := standH
	chY1 := 1.82
	wallT := 0.045
	enc.addBox(-hw, chY0, -hd, hw, chY0+0.05, hd)                               // floor plate
	epx.addBox(-hw+wallT, chY0+0.05, -hd+wallT, hw-wallT, chY0+0.068, hd-wallT) // removable work liner
	enc.addBox(-hw, chY0+0.05, -hd, hw, chY1, -hd+wallT)                        // back wall
	enc.addBox(-hw, chY0+0.05, -hd, -hw+wallT, chY1, hd-0.14)                   // left wall
	enc.addBox(hw-wallT, chY0+0.05, -hd, hw, chY1, hd-0.14)                     // right wall
	enc.addBox(-hw, chY1-0.05, -hd, hw, chY1, hd-0.18)                          // roof plate
	// Lower front sill & upper gauge fascia.
	enc.addBox(-hw, chY0+0.05, hd-0.05, hw, chY0+0.14, hd)
	enc.addBox(-hw, chY1-0.16, hd-0.18, hw, chY1, hd-0.12)

	// Slanted acrylic front viewing window (pitched ~14 degrees back from bottom to top).
	pitch := -0.22
	winCY := (chY0 + 0.14 + chY1 - 0.16) * 0.5
	winCZ := hd - 0.085
	winHalfH := (chY1 - chY0 - 0.28) * 0.52
	gls.addRotatedBoxX(0, winCY, winCZ, hw-wallT, winHalfH, 0.008, pitch)
	// Perimeter rubber gasket frame around acrylic viewport.
	rub.addRotatedBoxX(0, winCY+winHalfH, winCZ-0.06, hw-wallT, 0.016, 0.016, pitch)
	rub.addRotatedBoxX(0, winCY-winHalfH, winCZ+0.06, hw-wallT, 0.016, 0.016, pitch)

	// Dual circular glove ports with stainless clamp rings & protruding black neoprene gauntlets.
	portY := chY0 + 0.34
	portZ := hd - 0.055
	for _, px := range []float64{-0.30, 0.30} {
		stl.addPortRing(px, portY, portZ, 0.105, 0.016, pitch, 20, 8)
		rub.addPortRing(px, portY, portZ+0.012, 0.098, 0.012, pitch, 18, 6)
		// Thick black neoprene gauntlet extending inward into the containment chamber.
		pStart := [3]float64{px, portY, portZ - 0.01}
		pMid := [3]float64{px * 0.85, portY - 0.03, portZ - 0.24}
		pWrist := [3]float64{px * 0.72, portY - 0.06, portZ - 0.38}
		rub.addTube(pStart, pMid, 0.086, 0.058, 14, false, false)
		rub.addTube(pMid, pWrist, 0.058, 0.044, 12, false, true)
		// Stylized mitten/finger tips at end of gauntlet.
		rub.addTube(pWrist, [3]float64{pWrist[0] - 0.02, pWrist[1] - 0.02, pWrist[2] - 0.07}, 0.038, 0.024, 10, false, true)
		rub.addTube(pWrist, [3]float64{pWrist[0] + 0.035, pWrist[1] - 0.01, pWrist[2] - 0.055}, 0.022, 0.014, 8, false, true)
	}

	// Side cylindrical airlock transfer antechamber mounted on +X side.
	acX0 := hw
	acX1 := hw + 0.44
	acY := chY0 + 0.38
	acZ := -0.04
	stl.addTube([3]float64{acX0, acY, acZ}, [3]float64{acX1, acY, acZ}, 0.21, 0.21, 20, false, true)
	rub.addTube([3]float64{acX1 - 0.015, acY, acZ}, [3]float64{acX1 + 0.01, acY, acZ}, 0.222, 0.222, 20, true, true)
	// Hinged outer airlock door latch & handwheel.
	stl.addTube([3]float64{acX1 + 0.01, acY, acZ}, [3]float64{acX1 + 0.065, acY, acZ}, 0.018, 0.018, 10, true, true)
	epx.addTube([3]float64{acX1 + 0.055, acY, acZ}, [3]float64{acX1 + 0.075, acY, acZ}, 0.085, 0.085, 14, true, true)
	// Support strut beneath antechamber.
	stl.addTube([3]float64{hw - 0.02, chY0 + 0.04, acZ}, [3]float64{acX1 - 0.08, acY - 0.19, acZ}, 0.018, 0.018, 8, true, true)

	// Dual analog differential pressure gauges on upper fascia.
	for _, gx := range []float64{-0.38, -0.18} {
		stl.addTube([3]float64{gx, chY1 - 0.08, hd - 0.12}, [3]float64{gx, chY1 - 0.08, hd - 0.08}, 0.052, 0.052, 16, true, true)
		ems.addTube([3]float64{gx, chY1 - 0.08, hd - 0.08}, [3]float64{gx, chY1 - 0.08, hd - 0.074}, 0.042, 0.042, 14, false, true)
	}
	// Digital status panel on right upper fascia.
	epx.addBox(0.18, chY1-0.13, hd-0.125, 0.56, chY1-0.03, hd-0.10)
	ems.addBox(0.21, chY1-0.11, hd-0.10, 0.53, chY1-0.05, hd-0.095)

	// Overhead HEPA filter housing, exhaust collar, and interior task light.
	enc.addBox(-0.42, chY1, -0.26, 0.42, chY1+0.20, 0.14)
	stl.addFrustumY(0, chY1+0.20, chY1+0.42, -0.06, 0.11, 0.11, 16, false, true)
	rub.addFrustumY(0, chY1+0.40, chY1+0.43, -0.06, 0.12, 0.12, 16, true, true)
	ems.addBox(-0.46, chY1-0.075, -0.12, 0.46, chY1-0.05, 0.02)

	// Interior lab glassware / sample vials on work liner.
	b.populateWorkdeck(-hw+wallT+0.08, hw-wallT-0.08, chY0+0.068, -hd+wallT+0.08, 0.08, false)
}

// buildBiosafety constructs a slanted-glass Class II hospital microbiology laminar-flow biosafety cabinet.
func (b *mfumBuilder) buildBiosafety() {
	enc := b.slots[mfumSlotEnclosure]
	epx := b.slots[mfumSlotEpoxy]
	gls := b.slots[mfumSlotGlass]
	stl := b.slots[mfumSlotSteel]
	rub := b.slots[mfumSlotRubber]
	ems := b.slots[mfumSlotEmissive]

	w := 1.38
	d := 0.80
	hw := w * 0.5
	hd := d * 0.5

	// Open medical steel leg frame with footrest bar (y: 0.0 .. 0.78).
	standH := 0.78
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.06)
		stl.addBox(lx-0.03, 0.03, -hd+0.08, lx+0.03, standH, -hd+0.14)
		stl.addBox(lx-0.03, 0.03, hd-0.14, lx+0.03, standH, hd-0.08)
		stl.addBox(lx-0.025, 0.03, -hd+0.08, lx+0.025, 0.08, hd-0.08) // side runner
		rub.addFrustumY(lx, 0, 0.03, -hd+0.11, 0.032, 0.028, 10, true, true)
		rub.addFrustumY(lx, 0, 0.03, hd-0.11, 0.032, 0.028, 10, true, true)
	}
	stl.addBox(-hw+0.06, 0.16, -hd+0.12, hw-0.06, 0.20, -hd+0.16) // rear tie bar
	stl.addBox(-hw+0.06, 0.22, hd-0.30, hw-0.06, 0.25, hd-0.25)   // ergonomic footrest bar

	// Lower plenum deck & perforated stainless-steel work tray (y: 0.78 .. 0.90).
	deckY := 0.90
	enc.addBox(-hw, standH, -hd, hw, deckY-0.02, hd)
	stl.addBox(-hw+0.08, deckY-0.02, -hd+0.07, hw-0.08, deckY, hd-0.09)
	// Front laminar-flow intake grille slats & blue armrest pad.
	epx.addBox(-hw+0.06, deckY-0.005, hd-0.085, hw-0.06, deckY+0.015, hd+0.01)
	for i := 0; i < 6; i++ {
		gx := -hw + 0.14 + float64(i)*((w-0.28)/5.5)
		stl.addBox(gx, deckY-0.002, hd-0.12, gx+0.14, deckY+0.005, hd-0.09)
	}

	// Main upper biosafety housing (y: 0.90 .. 2.16).
	cabTop := 2.16
	headerBot := 1.76
	sideW := 0.09
	enc.addBox(-hw, deckY, -hd, -hw+sideW, cabTop, hd-0.06)
	enc.addBox(hw-sideW, deckY, -hd, hw, cabTop, hd-0.06)
	enc.addBox(-hw+sideW, deckY, -hd, hw-sideW, cabTop, -hd+0.09) // laminar rear plenum
	enc.addBox(-hw, headerBot, -hd, hw, cabTop, hd-0.12)          // upper HEPA plenum

	// Hospital-blue angled front header with digital airflow control panel.
	epx.addRotatedBoxX(0, (headerBot+cabTop)*0.5, hd-0.08, hw, (cabTop-headerBot)*0.5, 0.045, -0.14)
	stl.addRotatedBoxX(0, (headerBot+cabTop)*0.5+0.02, hd-0.032, 0.26, 0.085, 0.012, -0.14)
	ems.addRotatedBoxX(-0.04, (headerBot+cabTop)*0.5+0.025, hd-0.02, 0.14, 0.052, 0.008, -0.14)

	// Slanted sliding glass sash driven by -sash.
	pitch := -0.16
	sashMinY := deckY + 0.05
	sashMaxLift := 0.42
	sashBot := sashMinY + b.opts.Sash*sashMaxLift
	sashH := headerBot - sashMinY
	sashTop := math.Min(sashBot+sashH, cabTop-0.10)
	sashCY := (sashBot + sashTop) * 0.5
	sashZ := hd - 0.04 - (sashCY-deckY)*0.16
	gls.addRotatedBoxX(0, sashCY, sashZ, hw-sideW-0.01, (sashTop-sashBot)*0.5, 0.005, pitch)
	stl.addRotatedBoxX(0, sashBot, sashZ+0.055, hw-sideW-0.01, 0.014, 0.014, pitch)

	// Interior UV/fluorescent dual task light strip.
	stl.addBox(-0.48, headerBot-0.03, -0.14, 0.48, headerBot, 0.04)
	ems.addBox(-0.44, headerBot-0.045, -0.11, 0.44, headerBot-0.028, 0.01)

	// Top HEPA exhaust collar.
	stl.addFrustumY(0, cabTop, cabTop+0.20, -0.12, 0.13, 0.13, 16, false, true)
	rub.addFrustumY(0, cabTop+0.18, cabTop+0.21, -0.12, 0.14, 0.14, 16, true, true)

	// Culture flasks / glassware inside work chamber.
	b.populateWorkdeck(-hw+sideW+0.06, hw-sideW-0.06, deckY, -hd+0.14, hd-0.22, false)
}

// buildIndustrial constructs an overhead galvanized steel welding fume extraction canopy hood
// paired with a heavy welding grate bench and an articulated elephant-trunk exhaust arm.
func (b *mfumBuilder) buildIndustrial() {
	enc := b.slots[mfumSlotEnclosure]
	epx := b.slots[mfumSlotEpoxy]
	stl := b.slots[mfumSlotSteel]
	rub := b.slots[mfumSlotRubber]
	ems := b.slots[mfumSlotEmissive]

	w := 1.66
	d := 0.94
	hw := w * 0.5
	hd := d * 0.5

	// Heavy steel welding workbench frame + slotted grate deck (y: 0.0 .. 0.86).
	benchH := 0.86
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*(hw-0.06), sz*(hd-0.06)
			rub.addBox(lx-0.04, 0, lz-0.04, lx+0.04, 0.025, lz+0.04)
			stl.addBox(lx-0.032, 0.025, lz-0.032, lx+0.032, benchH-0.04, lz+0.032)
		}
	}
	// Rear upright gantry columns supporting the overhead canopy hood (y: 0.86 .. 2.38).
	canopyY0 := 1.88
	canopyY1 := 2.38
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.06)
		stl.addBox(lx-0.035, benchH-0.04, -hd+0.02, lx+0.035, canopyY1, -hd+0.09)
		// Gusset brackets under canopy.
		stl.addTube([3]float64{lx, canopyY0 - 0.24, -hd + 0.08}, [3]float64{lx, canopyY0, 0.18}, 0.020, 0.020, 8, true, true)
	}
	// Lower cross tie bars & steel workdeck with dark slag grate.
	stl.addBox(-hw+0.06, 0.22, -hd+0.04, hw-0.06, 0.26, -hd+0.08)
	epx.addBox(-hw, benchH-0.04, -hd, hw, benchH, hd)
	for i := -4; i <= 4; i++ {
		gx := float64(i) * 0.16
		stl.addBox(gx-0.012, benchH, -hd+0.12, gx+0.012, benchH+0.018, hd-0.12)
	}
	// Rear spark-shield splashback wall.
	enc.addBox(-hw+0.02, benchH, -hd+0.02, hw-0.02, canopyY0, -hd+0.05)

	// Flared pyramidal galvanized overhead extraction canopy (y: 1.88 .. 2.38).
	enc.addBox(-hw, canopyY0, -hd, hw, canopyY0+0.10, hd) // vertical intake skirt lip
	enc.addPyramidFrustum(0, 0, canopyY0+0.10, canopyY1, w, d, 0.62, 0.44)
	// Industrial centrifugal exhaust blower & vertical duct stack on top.
	stl.addFrustumY(0, canopyY1, canopyY1+0.34, 0, 0.17, 0.17, 18, false, true)
	rub.addFrustumY(0, canopyY1+0.32, canopyY1+0.36, 0, 0.185, 0.185, 18, true, true)
	// Interior industrial halogen work lamp strip under canopy.
	stl.addBox(-0.52, canopyY0+0.06, -0.08, 0.52, canopyY0+0.11, 0.08)
	ems.addBox(-0.48, canopyY0+0.04, -0.05, 0.48, canopyY0+0.065, 0.05)

	// Flexible articulated elephant-trunk exhaust extraction arm descending from right side of canopy.
	// Adjusts reach slightly using -sash (0 = tucked up, 1 = lowered close to workdeck).
	drop := 0.22 + (1.0-b.opts.Sash)*0.22
	pts := [][3]float64{
		{0.34, canopyY0 + 0.06, -0.10},
		{0.46, canopyY0 - 0.16, 0.04},
		{0.38, canopyY0 - 0.36 - drop*0.4, 0.18},
		{0.20, canopyY0 - 0.48 - drop, 0.16},
	}
	for i := 0; i < len(pts)-1; i++ {
		stl.addTube(pts[i], pts[i+1], 0.072, 0.072, 14, true, true)
		// Accordion rubber joint cuff at each articulation elbow.
		rub.addTube(pts[i], [3]float64{
			pts[i][0] + (pts[i+1][0]-pts[i][0])*0.22,
			pts[i][1] + (pts[i+1][1]-pts[i][1])*0.22,
			pts[i][2] + (pts[i+1][2]-pts[i][2])*0.22,
		}, 0.082, 0.082, 14, true, true)
	}
	// Flared round capture funnel hood at tip of articulated arm.
	tip := pts[len(pts)-1]
	funnelEnd := [3]float64{tip[0] - 0.06, tip[1] - 0.14, tip[2] + 0.02}
	enc.addTube(tip, funnelEnd, 0.074, 0.145, 16, false, true)
	rub.addTube([3]float64{funnelEnd[0] + 0.008, funnelEnd[1] + 0.02, funnelEnd[2] - 0.003}, funnelEnd, 0.148, 0.152, 16, true, true)

	// Optional chemical flux / crucible glassware on the left side of the welding grate.
	b.populateWorkdeck(-hw+0.12, 0.05, benchH+0.018, -hd+0.16, hd-0.16, false)
}

// buildSciFi constructs a sleek white-and-amber futuristic biohazard laser-containment workstation
// with holographic airflow readouts and glowing containment samples.
func (b *mfumBuilder) buildSciFi() {
	enc := b.slots[mfumSlotEnclosure]
	epx := b.slots[mfumSlotEpoxy]
	gls := b.slots[mfumSlotGlass]
	reag := b.slots[mfumSlotReagent]
	stl := b.slots[mfumSlotSteel]
	rub := b.slots[mfumSlotRubber]
	ems := b.slots[mfumSlotEmissive]

	w := 1.62
	d := 0.90
	hw := w * 0.5
	hd := d * 0.5

	// Chamfered pedestal base with glowing amber hazard trim strips (y: 0.0 .. 0.88).
	baseH := 0.88
	epx.addPyramidFrustum(0, 0, 0, 0.10, w*0.92, d*0.90, w*0.98, d*0.96)
	enc.addBox(-hw+0.04, 0.10, -hd+0.04, hw-0.04, baseH-0.04, hd-0.04)
	// Angled front armor panels & amber LED accent channel.
	enc.addRotatedBoxX(0, 0.48, hd-0.02, hw-0.10, 0.30, 0.025, 0.06)
	ems.addBox(-hw+0.14, 0.16, hd-0.02, hw-0.14, 0.185, hd+0.005)
	ems.addBox(-hw+0.14, baseH-0.10, hd-0.02, hw-0.14, baseH-0.075, hd+0.005)

	// Obsidian-like dark containment workdeck with glowing circular containment pads.
	deckY := 0.94
	epx.addBox(-hw, baseH-0.04, -hd, hw, deckY, hd+0.02)
	for _, px := range []float64{-0.34, 0.0, 0.34} {
		stl.addFrustumY(px, deckY, deckY+0.014, -0.04, 0.115, 0.105, 16, false, true)
		ems.addFrustumY(px, deckY+0.014, deckY+0.019, -0.04, 0.095, 0.095, 16, false, true)
	}

	// Swept C-frame side pylons & faceted containment canopy (y: 0.94 .. 2.28).
	topY := 2.28
	headerBot := 1.88
	pylonW := 0.14
	enc.addBox(-hw, deckY, -hd, -hw+pylonW, topY-0.10, hd-0.04)
	enc.addBox(hw-pylonW, deckY, -hd, hw, topY-0.10, hd-0.04)
	enc.addBox(-hw+pylonW, deckY, -hd, hw-pylonW, topY-0.10, -hd+0.12)
	enc.addPyramidFrustum(0, 0, topY-0.10, topY, w, d, w*0.78, d*0.76)
	// Upper cantilevered visor header.
	enc.addBox(-hw+pylonW, headerBot, hd-0.20, hw-pylonW, topY-0.10, hd)
	ems.addBox(-hw+pylonW+0.06, headerBot+0.04, hd-0.01, hw-pylonW-0.06, headerBot+0.075, hd+0.012)

	// Curved/faceted transparent containment shield controlled by -sash.
	shieldMinY := deckY + 0.04
	shieldBot := shieldMinY + b.opts.Sash*0.56
	shieldTop := math.Min(shieldBot+(headerBot-shieldMinY), topY-0.14)
	gls.addBox(-hw+pylonW+0.02, shieldBot, hd-0.07, hw-pylonW-0.02, shieldTop, hd-0.06)
	stl.addBox(-hw+pylonW+0.02, shieldBot-0.012, hd-0.082, hw-pylonW-0.02, shieldBot+0.014, hd-0.048)

	// Holographic airflow readout panels angled off left & right pylons.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (hw + 0.08)
		stl.addBox(sx*(hw-0.01), 1.48, hd-0.14, hx, 1.51, hd-0.10)
		ems.addRotatedBoxY(hx+sx*0.09, 1.56, hd-0.08, 0.11, 0.08, 0.005, -sx*0.32)
	}

	// Overhead hexagonal laser-emitter / bio-scrubber turret.
	stl.addFrustumY(0, topY, topY+0.14, -0.06, 0.24, 0.18, 6, true, true)
	ems.addFrustumY(0, topY+0.14, topY+0.19, -0.06, 0.17, 0.17, 6, false, true)
	stl.addFrustumY(0, topY+0.19, topY+0.34, -0.06, 0.13, 0.11, 6, false, true)
	// Interior overhead containment laser ring & task light.
	stl.addFrustumY(0, headerBot-0.04, headerBot, -0.04, 0.18, 0.18, 12, true, true)
	ems.addFrustumY(0, headerBot-0.055, headerBot-0.038, -0.04, 0.14, 0.14, 12, true, true)

	// Glowing bio-sample containment cylinders on the three pads when -glassware is enabled.
	if b.opts.Glassware {
		for i, px := range []float64{-0.34, 0.0, 0.34} {
			h := 0.20 + float64(i%2)*0.06 + b.rng.rangeF(-0.02, 0.02)
			rub.addFrustumY(px, deckY+0.019, deckY+0.040, -0.04, 0.054, 0.054, 12, true, true)
			gls.addFrustumY(px, deckY+0.040, deckY+0.040+h, -0.04, 0.048, 0.048, 14, false, false)
			reag.addFrustumY(px, deckY+0.046, deckY+0.040+h*b.rng.rangeF(0.45, 0.80), -0.04, 0.038, 0.038, 12, true, true)
			stl.addFrustumY(px, deckY+0.040+h, deckY+0.065+h, -0.04, 0.054, 0.046, 12, true, true)
		}
	}
}

func mfumBuildScene(opts mfumOptions) (*scenemodel.Built, mfumReport, error) {
	finish := opts.Finish
	if finish == "" {
		finish = mfumDefaultFinishForPreset(opts.Preset)
	}
	pal := mfumPaletteFor(finish, opts.Preset)
	b := mfumNewBuilder(opts)

	switch opts.Preset {
	case "hood":
		b.buildClassicHood(false)
	case "abandoned":
		b.buildClassicHood(true)
	case "glovebox":
		b.buildGlovebox()
	case "biosafety":
		b.buildBiosafety()
	case "industrial":
		b.buildIndustrial()
	case "scifi":
		b.buildSciFi()
	default:
		return nil, mfumReport{}, fmt.Errorf("gen mesh fumehood: unknown style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto Y=0.
	scale := float32(opts.Scale)
	minY := math.Inf(1)
	for _, sub := range b.slots {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y *= scale
			sub.positions[i].Z *= scale
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	lampColor := pal.lampOffBase
	lampEmiss := [3]float32{0, 0, 0}
	if opts.Lit {
		lampColor = pal.lampBase
		lampEmiss = pal.lampEmiss
	}

	slotSpecs := [mfumSlotCount]scenemodel.Material{
		mfumSlotEnclosure: {
			Name:      "fume_enclosure",
			BaseColor: math3d.Vec4{X: pal.enclosure[0], Y: pal.enclosure[1], Z: pal.enclosure[2], W: 1},
			Roughness: pal.enclosureR,
			Metallic:  pal.enclosureM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mfumSlotEpoxy: {
			Name:      "fume_epoxy_deck",
			BaseColor: math3d.Vec4{X: pal.epoxy[0], Y: pal.epoxy[1], Z: pal.epoxy[2], W: 1},
			Roughness: pal.epoxyR,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		},
		mfumSlotGlass: {
			Name:        "fume_glass",
			BaseColor:   math3d.Vec4{X: pal.glass[0], Y: pal.glass[1], Z: pal.glass[2], W: pal.glassAlpha},
			Roughness:   0.08,
			Metallic:    0.0,
			IOR:         1.52,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		mfumSlotReagent: {
			Name:      "fume_reagent",
			BaseColor: math3d.Vec4{X: pal.reagent[0], Y: pal.reagent[1], Z: pal.reagent[2], W: 0.92},
			Emissive:  math3d.Vec3{X: pal.reagentEmiss[0], Y: pal.reagentEmiss[1], Z: pal.reagentEmiss[2]},
			Roughness: 0.14,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		},
		mfumSlotSteel: {
			Name:      "fume_steel_hardware",
			BaseColor: math3d.Vec4{X: pal.steel[0], Y: pal.steel[1], Z: pal.steel[2], W: 1},
			Roughness: pal.steelR,
			Metallic:  pal.steelM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mfumSlotRubber: {
			Name:        "fume_rubber_seal",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: pal.rubber[0], Y: pal.rubber[1], Z: pal.rubber[2], W: 1},
			Roughness:   pal.rubberR,
			Metallic:    0.02,
			AlphaMode:   render3d.AlphaOpaque,
		},
		mfumSlotEmissive: {
			Name:      "fume_task_lamp",
			BaseColor: math3d.Vec4{X: lampColor[0], Y: lampColor[1], Z: lampColor[2], W: 1},
			Emissive:  math3d.Vec3{X: lampEmiss[0], Y: lampEmiss[1], Z: lampEmiss[2]},
			Roughness: 0.18,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, mfumSlotCount)
	matNames := make([]string, 0, mfumSlotCount)
	for s := mfumSlot(0); s < mfumSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := slotSpecs[s]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fume_hood")
	if err := root.AddChild(node); err != nil {
		return nil, mfumReport{}, fmt.Errorf("gen mesh fumehood: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fume_hood": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fume_hood",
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

	rep := mfumReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Sash:      opts.Sash,
		Glassware: opts.Glassware,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfumCleanVec3(bMin),
		BoundsMax: mfumCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfumCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mfumWriteGLB(outPath string, opts mfumOptions) (mfumReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfumReport{}, errors.New("gen mesh fumehood: output path is required")
	}

	built, rep, err := mfumBuildScene(opts)
	if err != nil {
		return mfumReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfumReport{}, fmt.Errorf("gen mesh fumehood: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfumReport{}, fmt.Errorf("gen mesh fumehood: mkdir: %w", err)
	}
	if err := mfumWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfumReport{}, fmt.Errorf("gen mesh fumehood: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfumWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfume-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
