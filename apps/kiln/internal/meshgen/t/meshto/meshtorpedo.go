package meshto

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
	mtpdDefaultPreset = "ww2"
	mtpdDefaultScale  = 1.0
	mtpdDefaultCradle = true
	mtpdDefaultFins   = 4
	mtpdDefaultSeed   = int64(1)
)

var MeshtorpedoCommand = &clikit.Command{
	Name:    "meshtorpedo",
	Summary: "Generate procedural submarine torpedo, stowage rack, triple-tube deck launcher, and sci-fi photon torpedo GLBs (ww2, modern, rack, launcher, mini, photon)",
	Define:  mtpdDefine,
}

type mtpdOptions struct {
	preset string
	scale  float64
	cradle bool
	fins   int
	finish string
	seed   int64
}

type mtpdReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Cradle    bool       `json:"cradle"`
	Fins      int        `json:"fins"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtpdResult struct {
	clikit.Result
	mtpdReport
}

func mtpdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		cradle  bool
		fins    int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtpdDefaultPreset, "torpedo `style`: ww2, modern, rack, launcher, mini, or photon; kiln gen mesh torpedorack is the full version of rack")
	fs.Float64Var(&scale, "scale", mtpdDefaultScale, "uniform world `scale` factor (> 0)")
	fs.BoolVar(&cradle, "cradle", mtpdDefaultCradle, "include wheeled loading dolly or magnetic cradle")
	fs.IntVar(&fins, "fins", mtpdDefaultFins, "number of stabilizer `fins` (4 or 6)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: naval, olive, black, brass, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mtpdDefaultSeed, "deterministic PRNG `seed` for hardware and banding variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh torpedo takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh torpedo needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ww2", "modern", "rack", "launcher", "mini", "photon":
		default:
			return clikit.Usagef("-style must be ww2, modern, rack, launcher, mini, or photon, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if fins != 4 && fins != 6 {
			return clikit.Usagef("-fins must be 4 or 6, got %d", fins)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "", "naval", "olive", "black", "brass", "scifi":
		default:
			return clikit.Usagef("-finish must be naval, olive, black, brass, or scifi, got %q", finish)
		}

		opts := mtpdOptions{
			preset: preset,
			scale:  scale,
			cradle: cradle,
			fins:   fins,
			finish: finish,
			seed:   seed,
		}

		rep, err := mtpdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtpdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtorpedo"},
			mtpdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, cradle=%t, fins=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Cradle, rep.Fins, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mtpdRNG is a deterministic splitmix64 PRNG for hardware and detail variation.
type mtpdRNG struct {
	state uint64
}

func mtpdNewRNG(seed int64) *mtpdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtpdRNG{state: s}
}

func (r *mtpdRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtpdRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mtpdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mtpdPalette struct {
	hullColor     [3]float64
	hullRough     float32
	hullMetal     float32
	warheadColor  [3]float64
	warheadRough  float32
	warheadMetal  float32
	bronzeColor   [3]float64
	bronzeRough   float32
	bronzeMetal   float32
	steelColor    [3]float64
	steelRough    float32
	steelMetal    float32
	emissiveColor [3]float64
	emissiveBoost float64
}

func mtpdResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "ww2", "mini":
		return "olive"
	case "modern":
		return "black"
	case "rack", "launcher":
		return "naval"
	case "photon":
		return "scifi"
	default:
		return "naval"
	}
}

func mtpdPaletteForFinish(finish string) mtpdPalette {
	switch finish {
	case "olive":
		return mtpdPalette{
			hullColor:     [3]float64{0.25, 0.30, 0.21},
			hullRough:     0.52,
			hullMetal:     0.45,
			warheadColor:  [3]float64{0.76, 0.22, 0.14},
			warheadRough:  0.42,
			warheadMetal:  0.20,
			bronzeColor:   [3]float64{0.78, 0.57, 0.24},
			bronzeRough:   0.26,
			bronzeMetal:   0.92,
			steelColor:    [3]float64{0.24, 0.27, 0.29},
			steelRough:    0.50,
			steelMetal:    0.78,
			emissiveColor: [3]float64{1.00, 0.65, 0.18},
			emissiveBoost: 1.5,
		}
	case "black":
		return mtpdPalette{
			hullColor:     [3]float64{0.11, 0.12, 0.14},
			hullRough:     0.44,
			hullMetal:     0.55,
			warheadColor:  [3]float64{0.85, 0.66, 0.12},
			warheadRough:  0.38,
			warheadMetal:  0.25,
			bronzeColor:   [3]float64{0.68, 0.52, 0.25},
			bronzeRough:   0.30,
			bronzeMetal:   0.88,
			steelColor:    [3]float64{0.20, 0.22, 0.25},
			steelRough:    0.48,
			steelMetal:    0.80,
			emissiveColor: [3]float64{0.18, 0.85, 1.00},
			emissiveBoost: 1.8,
		}
	case "brass":
		return mtpdPalette{
			hullColor:     [3]float64{0.64, 0.51, 0.24},
			hullRough:     0.32,
			hullMetal:     0.88,
			warheadColor:  [3]float64{0.72, 0.16, 0.12},
			warheadRough:  0.36,
			warheadMetal:  0.35,
			bronzeColor:   [3]float64{0.85, 0.65, 0.28},
			bronzeRough:   0.22,
			bronzeMetal:   0.95,
			steelColor:    [3]float64{0.25, 0.24, 0.23},
			steelRough:    0.46,
			steelMetal:    0.82,
			emissiveColor: [3]float64{1.00, 0.78, 0.25},
			emissiveBoost: 1.6,
		}
	case "scifi":
		return mtpdPalette{
			hullColor:     [3]float64{0.13, 0.15, 0.19},
			hullRough:     0.30,
			hullMetal:     0.82,
			warheadColor:  [3]float64{0.62, 0.66, 0.72},
			warheadRough:  0.26,
			warheadMetal:  0.90,
			bronzeColor:   [3]float64{0.74, 0.58, 0.34},
			bronzeRough:   0.28,
			bronzeMetal:   0.90,
			steelColor:    [3]float64{0.26, 0.29, 0.34},
			steelRough:    0.38,
			steelMetal:    0.85,
			emissiveColor: [3]float64{0.16, 0.86, 1.00},
			emissiveBoost: 2.4,
		}
	default: // "naval"
		return mtpdPalette{
			hullColor:     [3]float64{0.31, 0.35, 0.39},
			hullRough:     0.46,
			hullMetal:     0.60,
			warheadColor:  [3]float64{0.82, 0.60, 0.12},
			warheadRough:  0.40,
			warheadMetal:  0.22,
			bronzeColor:   [3]float64{0.80, 0.58, 0.24},
			bronzeRough:   0.25,
			bronzeMetal:   0.93,
			steelColor:    [3]float64{0.23, 0.26, 0.30},
			steelRough:    0.48,
			steelMetal:    0.80,
			emissiveColor: [3]float64{0.95, 0.48, 0.14},
			emissiveBoost: 1.6,
		}
	}
}

type mtpdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtpdMaterials struct {
	hull     *mtpdSubmesh
	warhead  *mtpdSubmesh
	bronze   *mtpdSubmesh
	steel    *mtpdSubmesh
	emissive *mtpdSubmesh
}

func mtpdNewMaterials() *mtpdMaterials {
	return &mtpdMaterials{
		hull:     &mtpdSubmesh{},
		warhead:  &mtpdSubmesh{},
		bronze:   &mtpdSubmesh{},
		steel:    &mtpdSubmesh{},
		emissive: &mtpdSubmesh{},
	}
}

func (ms *mtpdMaterials) all() []*mtpdSubmesh {
	return []*mtpdSubmesh{ms.hull, ms.warhead, ms.bronze, ms.steel, ms.emissive}
}

func mtpdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtpdCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (m *mtpdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtpdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtpdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtpdSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// mtpdAddBox appends an axis-aligned box centered at (cx, cy, cz) with sizes (sx, sy, sz).
func mtpdAddBox(m *mtpdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mtpdAddOrientedBox(m, [3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, sx, sy, sz)
}

// mtpdAddOrientedBox appends a box centered at c with orthonormal axes ux, uy, uz and full extents sx, sy, sz.
func mtpdAddOrientedBox(m *mtpdSubmesh, c, ux, uy, uz [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) (float64, float64, float64) {
		return c[0] + ux[0]*lx + uy[0]*ly + uz[0]*lz,
			c[1] + ux[1]*lx + uy[1]*ly + uz[1]*lz,
			c[2] + ux[2]*lx + uy[2]*ly + uz[2]*lz
	}
	addFace := func(nx, ny, nz float64, p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
		x0, y0, z0 := pt(p0[0], p0[1], p0[2])
		x1, y1, z1 := pt(p1[0], p1[1], p1[2])
		x2, y2, z2 := pt(p2[0], p2[1], p2[2])
		x3, y3, z3 := pt(p3[0], p3[1], p3[2])
		i0 := m.addVertex(x0, y0, z0, nx, ny, nz, 0, 0)
		i1 := m.addVertex(x1, y1, z1, nx, ny, nz, uScale, 0)
		i2 := m.addVertex(x2, y2, z2, nx, ny, nz, uScale, vScale)
		i3 := m.addVertex(x3, y3, z3, nx, ny, nz, 0, vScale)
		m.addQuad(i0, i1, i2, i3)
	}

	// +X
	addFace(ux[0], ux[1], ux[2], [3]float64{hx, -hy, hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{hx, hy, hz}, sz, sy)
	// -X
	addFace(-ux[0], -ux[1], -ux[2], [3]float64{-hx, -hy, -hz}, [3]float64{-hx, -hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{-hx, hy, -hz}, sz, sy)
	// +Y
	addFace(uy[0], uy[1], uy[2], [3]float64{-hx, hy, hz}, [3]float64{hx, hy, hz}, [3]float64{hx, hy, -hz}, [3]float64{-hx, hy, -hz}, sx, sz)
	// -Y
	addFace(-uy[0], -uy[1], -uy[2], [3]float64{-hx, -hy, -hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, -hy, hz}, [3]float64{-hx, -hy, hz}, sx, sz)
	// +Z
	addFace(uz[0], uz[1], uz[2], [3]float64{-hx, -hy, hz}, [3]float64{hx, -hy, hz}, [3]float64{hx, hy, hz}, [3]float64{-hx, hy, hz}, sx, sy)
	// -Z
	addFace(-uz[0], -uz[1], -uz[2], [3]float64{hx, -hy, -hz}, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{hx, hy, -hz}, sx, sy)
}

// mtpdAddLatheX revolves a profile of (x, r) pairs around the axis (y=cy, z=cz) from tail (-X) to nose (+X).
// Profile points should be ordered with increasing x (from tail to nose).
func mtpdAddLatheX(m *mtpdSubmesh, profile [][2]float64, radialSegs int, cy, cz, angleOffset float64) {
	if len(profile) < 2 || radialSegs < 3 {
		return
	}
	rings := len(profile)
	// Compute per-ring outward profile normals (nx, nr).
	pNorm := make([][2]float64, rings)
	for i := 0; i < rings; i++ {
		var dx, dr float64
		if i == 0 {
			dx = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		} else if i == rings-1 {
			dx = profile[i][0] - profile[i-1][0]
			dr = profile[i][1] - profile[i-1][1]
		} else {
			dx = profile[i+1][0] - profile[i-1][0]
			dr = profile[i+1][1] - profile[i-1][1]
		}
		// Tangent is (dx, dr); outward normal in (x, r) plane is (-dr, dx).
		nx, nr := -dr, dx
		l := math.Sqrt(nx*nx + nr*nr)
		if l < 1e-12 {
			nx, nr = 0, 1
		} else {
			nx, nr = nx/l, nr/l
		}
		pNorm[i] = [2]float64{nx, nr}
	}

	xMin, xMax := profile[0][0], profile[rings-1][0]
	xSpan := xMax - xMin
	if xSpan < 1e-6 {
		xSpan = 1
	}

	stride := radialSegs + 1
	base := uint32(len(m.positions))
	for i := 0; i < rings; i++ {
		x, r := profile[i][0], profile[i][1]
		if r < 0 {
			r = 0
		}
		nx, nr := pNorm[i][0], pNorm[i][1]
		vCoord := (x - xMin) / xSpan
		for s := 0; s <= radialSegs; s++ {
			uCoord := float64(s) / float64(radialSegs)
			ang := angleOffset + uCoord*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			py := cy + r*ca
			pz := cz + r*sa
			m.addVertex(x, py, pz, nx, nr*ca, nr*sa, uCoord, vCoord)
		}
	}

	for i := 0; i < rings-1; i++ {
		r0 := base + uint32(i*stride)
		r1 := base + uint32((i+1)*stride)
		for s := 0; s < radialSegs; s++ {
			a := r0 + uint32(s)
			b := r1 + uint32(s)
			c := r1 + uint32(s+1)
			d := r0 + uint32(s+1)
			// Outward CCW winding when viewed from outside (+r).
			m.addQuad(a, d, c, b)
		}
	}
}

// mtpdAddCylinderAxis appends a cylinder or frustum from p0 to p1 with radii r0 and r1.
func mtpdAddCylinderAxis(m *mtpdSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (bx, by, bz) and (tx, ty, tz) perpendicular to axis.
	var rx, ry, rz float64
	if math.Abs(ay) < 0.9 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	bx, by, bz := mtpdCross(rx, ry, rz, ax, ay, az)
	bx, by, bz = mtpdNormalize3(bx, by, bz)
	tx, ty, tz := mtpdCross(ax, ay, az, bx, by, bz)
	tx, ty, tz = mtpdNormalize3(tx, ty, tz)

	// Side wall
	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxis := dr / slopeLen
	nRad := length / slopeLen

	base := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rxDir := bx*ca + tx*sa
		ryDir := by*ca + ty*sa
		rzDir := bz*ca + tz*sa
		nx := rxDir*nRad + ax*nAxis
		ny := ryDir*nRad + ay*nAxis
		nz := rzDir*nRad + az*nAxis

		m.addVertex(x0+rxDir*r0, y0+ryDir*r0, z0+rzDir*r0, nx, ny, nz, u, 0)
		m.addVertex(x1+rxDir*r1, y1+ryDir*r1, z1+rzDir*r1, nx, ny, nz, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := base + uint32(s*2)
		i1 := i0 + 1
		i2 := i0 + 3
		i3 := i0 + 2
		m.addQuad(i0, i3, i2, i1)
	}

	if cap0 && r0 > 1e-8 {
		cIdx := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(
				x0+(bx*ca+tx*sa)*r0,
				y0+(by*ca+ty*sa)*r0,
				z0+(bz*ca+tz*sa)*r0,
				-ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa,
			)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, ringBase+uint32(s+1), ringBase+uint32(s))
		}
	}

	if cap1 && r1 > 1e-8 {
		cIdx := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(
				x1+(bx*ca+tx*sa)*r1,
				y1+(by*ca+ty*sa)*r1,
				z1+(bz*ca+tz*sa)*r1,
				ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa,
			)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, ringBase+uint32(s), ringBase+uint32(s+1))
		}
	}
}

// mtpdAddTubeX appends a hollow annular cylinder (shroud or ring) aligned along X from x0 to x1.
func mtpdAddTubeX(m *mtpdSubmesh, x0, x1, rInner, rOuter float64, segs int, cy, cz, angleOffset float64) {
	if x1 <= x0 || rOuter <= rInner || segs < 3 {
		return
	}
	// Outer wall
	outBase := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := angleOffset + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(x0, cy+rOuter*ca, cz+rOuter*sa, 0, ca, sa, u, 0)
		m.addVertex(x1, cy+rOuter*ca, cz+rOuter*sa, 0, ca, sa, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := outBase + uint32(s*2)
		m.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Inner wall (inward normals)
	inBase := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := angleOffset + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(x0, cy+rInner*ca, cz+rInner*sa, 0, -ca, -sa, u, 0)
		m.addVertex(x1, cy+rInner*ca, cz+rInner*sa, 0, -ca, -sa, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := inBase + uint32(s*2)
		m.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Back ring cap (-X)
	backBase := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := angleOffset + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(x0, cy+rInner*ca, cz+rInner*sa, -1, 0, 0, u, 0)
		m.addVertex(x0, cy+rOuter*ca, cz+rOuter*sa, -1, 0, 0, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := backBase + uint32(s*2)
		m.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Front ring cap (+X)
	frontBase := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := angleOffset + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(x1, cy+rInner*ca, cz+rInner*sa, 1, 0, 0, u, 0)
		m.addVertex(x1, cy+rOuter*ca, cz+rOuter*sa, 1, 0, 0, u, 1)
	}
	for s := 0; s < segs; s++ {
		i0 := frontBase + uint32(s*2)
		m.addQuad(i0, i0+1, i0+3, i0+2)
	}
}

// mtpdAddPropeller adds a pitched multi-blade propeller centered at (x, cy, cz).
func mtpdAddPropeller(m *mtpdSubmesh, x, cy, cz, hubR, bladeR, hubLen float64, blades int, pitchSign, phase float64) {
	mtpdAddCylinderAxis(m, x-hubLen*0.5, cy, cz, x+hubLen*0.5, cy, cz, hubR*0.92, hubR, 14, true, true)
	pitch := 0.52 * pitchSign
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	span := bladeR - hubR*0.75
	chord := bladeR * 0.42
	thick := math.Max(0.008, bladeR*0.07)

	for i := 0; i < blades; i++ {
		ang := phase + float64(i)*2*math.Pi/float64(blades)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Radial direction along blade span.
		rad := [3]float64{0, ca, sa}
		// Tangential direction.
		tan := [3]float64{0, -sa, ca}
		// Pitched blade chord and normal.
		ux := [3]float64{cp, sp * tan[1], sp * tan[2]}
		uz := [3]float64{-sp, cp * tan[1], cp * tan[2]}
		midR := hubR*0.75 + span*0.5
		center := [3]float64{x, cy + midR*ca, cz + midR*sa}
		mtpdAddOrientedBox(m, center, ux, rad, uz, chord, span, thick)
	}
}

// mtpdAddStabilizerFins adds radial stabilizer fins around the tailcone at xStart..xEnd.
func mtpdAddStabilizerFins(m *mtpdSubmesh, xStart, xEnd, innerR, outerR, thickness, cy, cz, phase float64, finCount int) {
	finLen := xEnd - xStart
	span := outerR - innerR
	cx := (xStart + xEnd) * 0.5
	midR := (innerR + outerR) * 0.5
	for i := 0; i < finCount; i++ {
		ang := phase + float64(i)*2*math.Pi/float64(finCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ux := [3]float64{1, 0, 0}
		uy := [3]float64{0, ca, sa}
		uz := [3]float64{0, -sa, ca}
		center := [3]float64{cx, cy + midR*ca, cz + midR*sa}
		mtpdAddOrientedBox(m, center, ux, uy, uz, finLen, span, thickness)
	}
}

// mtpdAddWW2TorpedoBody builds a classic 533mm naval torpedo centered at (cx, cy, cz), pointing along +X.
func mtpdAddWW2TorpedoBody(mats *mtpdMaterials, cx, cy, cz, length, radius float64, fins int, rng *mtpdRNG) {
	halfL := length * 0.5
	noseTip := cx + halfL
	noseBase := noseTip - radius*1.45
	tailStart := cx - halfL + length*0.26
	tailEnd := cx - halfL + length*0.04
	segs := 24

	// Hemispherical/ogive warhead nose cone (warhead material).
	noseProfile := make([][2]float64, 0, 10)
	const noseSteps = 8
	for i := 0; i <= noseSteps; i++ {
		t := float64(i) / float64(noseSteps)
		ang := t * math.Pi * 0.5
		x := noseBase + math.Sin(ang)*(noseTip-noseBase)
		r := radius * math.Cos(ang)
		if i == noseSteps {
			r = 0.002
		}
		noseProfile = append(noseProfile, [2]float64{x, r})
	}
	mtpdAddLatheX(mats.warhead, noseProfile, segs, cy, cz, 0)

	// Bronze contact exploder pistol & whiskers at nose tip.
	mtpdAddCylinderAxis(mats.bronze, noseTip-0.02, cy, cz, noseTip+radius*0.22, cy, cz, radius*0.18, radius*0.10, 12, true, true)
	mtpdAddPropeller(mats.bronze, noseTip+radius*0.18, cy, cz, radius*0.07, radius*0.24, radius*0.07, 4, 1, rng.rangeF(0, math.Pi))

	// Cylindrical hull body + tapered tailcone (hull material).
	hullProfile := [][2]float64{
		{tailEnd, radius * 0.24},
		{tailEnd + (tailStart-tailEnd)*0.30, radius * 0.56},
		{tailEnd + (tailStart-tailEnd)*0.68, radius * 0.88},
		{tailStart, radius},
		{noseBase, radius},
	}
	mtpdAddLatheX(mats.hull, hullProfile, segs, cy, cz, 0)

	// Stenciled warhead collar band & body reinforcement rings.
	bandW := length * 0.032
	bandJitter := rng.rangeF(-0.02, 0.02) * length
	mtpdAddTubeX(mats.warhead, noseBase-bandW*1.6, noseBase-bandW*0.3, radius*0.99, radius*1.022, segs, cy, cz, 0)
	mtpdAddTubeX(mats.bronze, cx+bandJitter-bandW*0.5, cx+bandJitter+bandW*0.5, radius*0.99, radius*1.025, segs, cy, cz, 0)
	mtpdAddTubeX(mats.bronze, tailStart-bandW*0.4, tailStart+bandW*0.4, radius*0.99, radius*1.022, segs, cy, cz, 0)

	// Top charging valve / lifting lug on hull spine.
	mtpdAddBox(mats.bronze, cx+length*0.06, cy+radius*1.03, cz, length*0.045, radius*0.14, radius*0.16)
	mtpdAddCylinderAxis(mats.steel, cx-length*0.08, cy+radius*0.98, cz, cx-length*0.08, cy+radius*1.12, cz, radius*0.08, radius*0.08, 10, true, true)

	// Cruciform or 6-fin tail stabilizer assembly + protective shroud ring.
	finX0 := tailEnd + length*0.015
	finX1 := tailStart - length*0.03
	mtpdAddStabilizerFins(mats.hull, finX0, finX1, radius*0.26, radius*0.98, radius*0.075, cy, cz, 0, fins)
	// Box/ring stabilizer shroud around fin tips.
	shroudX0 := finX0
	shroudX1 := finX0 + (finX1-finX0)*0.48
	mtpdAddTubeX(mats.bronze, shroudX0, shroudX1, radius*0.95, radius*1.02, segs, cy, cz, 0)

	// Twin counter-rotating bronze propellers behind tailcone.
	prop1X := tailEnd - radius*0.14
	prop2X := tailEnd - radius*0.38
	mtpdAddCylinderAxis(mats.bronze, prop2X-radius*0.14, cy, cz, tailEnd+radius*0.08, cy, cz, radius*0.12, radius*0.18, 12, true, true)
	mtpdAddPropeller(mats.bronze, prop1X, cy, cz, radius*0.20, radius*0.82, radius*0.12, 4, +1, 0.2)
	mtpdAddPropeller(mats.bronze, prop2X, cy, cz, radius*0.17, radius*0.76, radius*0.11, 4, -1, 0.6)
}

// mtpdAddModernTorpedoBody builds a sleek heavyweight acoustic homing torpedo with sonar nose dome and shrouded pump-jet thruster.
func mtpdAddModernTorpedoBody(mats *mtpdMaterials, cx, cy, cz, length, radius float64, fins int, rng *mtpdRNG) {
	halfL := length * 0.5
	noseTip := cx + halfL
	noseBase := noseTip - radius*1.15
	tailStart := cx - halfL + length*0.20
	tailEnd := cx - halfL + length*0.04
	segs := 28

	// Acoustic sonar transducer nose dome (blunter ellipsoidal array).
	noseProfile := make([][2]float64, 0, 10)
	const noseSteps = 8
	for i := 0; i <= noseSteps; i++ {
		t := float64(i) / float64(noseSteps)
		ang := t * math.Pi * 0.5
		x := noseBase + math.Pow(math.Sin(ang), 0.78)*(noseTip-noseBase)
		r := radius * math.Cos(ang)
		if i == noseSteps {
			r = 0.002
		}
		noseProfile = append(noseProfile, [2]float64{x, r})
	}
	mtpdAddLatheX(mats.warhead, noseProfile, segs, cy, cz, 0)
	// Acoustic sensor collar ring.
	mtpdAddTubeX(mats.bronze, noseBase-0.04, noseBase+0.05, radius*0.99, radius*1.028, segs, cy, cz, 0)

	// Sleek cylindrical matte hull + smooth hydrodynamic tail taper.
	hullProfile := [][2]float64{
		{tailEnd, radius * 0.20},
		{tailEnd + (tailStart-tailEnd)*0.32, radius * 0.52},
		{tailEnd + (tailStart-tailEnd)*0.70, radius * 0.88},
		{tailStart, radius},
		{noseBase, radius},
	}
	mtpdAddLatheX(mats.hull, hullProfile, segs, cy, cz, 0)

	// Exercise / warhead identification stripe and wire-guidance dispenser port.
	stripeX := cx + length*0.22 + rng.rangeF(-0.02, 0.02)*length
	mtpdAddTubeX(mats.warhead, stripeX-0.09, stripeX+0.09, radius*0.99, radius*1.016, segs, cy, cz, 0)
	mtpdAddTubeX(mats.steel, cx-length*0.18, cx-length*0.15, radius*0.99, radius*1.018, segs, cy, cz, 0)

	// Shrouded pump-jet thruster duct + stator vanes + internal multi-blade rotor.
	ductX0 := tailEnd - radius*0.10
	ductX1 := tailEnd + (tailStart-tailEnd)*0.64
	mtpdAddTubeX(mats.steel, ductX0, ductX1, radius*0.80, radius*0.96, segs, cy, cz, 0)
	// Tapered nozzle lip at aft end of pump-jet.
	mtpdAddTubeX(mats.bronze, ductX0-radius*0.12, ductX0+0.01, radius*0.72, radius*0.86, segs, cy, cz, 0)
	// Stator fins connecting hull to pump-jet shroud.
	mtpdAddStabilizerFins(mats.hull, ductX0+0.06, ductX1-0.06, radius*0.28, radius*0.84, radius*0.065, cy, cz, 0, fins)
	// Internal high-blade-count bronze pump-jet rotor.
	mtpdAddPropeller(mats.bronze, ductX0+0.12, cy, cz, radius*0.22, radius*0.74, radius*0.14, 7, +1, rng.rangeF(0, math.Pi))
}

// mtpdAddMiniTorpedoBody builds a compact lightweight air-dropped ASW torpedo with detachable tail parachute pack.
func mtpdAddMiniTorpedoBody(mats *mtpdMaterials, cx, cy, cz, length, radius float64, fins int, rng *mtpdRNG) {
	halfL := length * 0.5
	// Reserve aft 20% for detachable parachute stabilizer canister.
	chuteX0 := cx - halfL
	chuteX1 := chuteX0 + length*0.20
	bodyX0 := chuteX1 + 0.02
	noseTip := cx + halfL
	noseBase := noseTip - radius*1.10
	tailStart := bodyX0 + length*0.14
	segs := 22

	// Compact sonar nose.
	noseProfile := make([][2]float64, 0, 8)
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		ang := t * math.Pi * 0.5
		x := noseBase + math.Sin(ang)*(noseTip-noseBase)
		r := radius * math.Cos(ang)
		if i == 6 {
			r = 0.002
		}
		noseProfile = append(noseProfile, [2]float64{x, r})
	}
	mtpdAddLatheX(mats.warhead, noseProfile, segs, cy, cz, 0)

	// Main lightweight hull.
	hullProfile := [][2]float64{
		{bodyX0, radius * 0.35},
		{bodyX0 + (tailStart-bodyX0)*0.5, radius * 0.78},
		{tailStart, radius},
		{noseBase, radius},
	}
	mtpdAddLatheX(mats.hull, hullProfile, segs, cy, cz, 0)

	// Air-drop suspension lugs on top spine.
	lugSpacing := length * 0.14
	mtpdAddBox(mats.steel, cx+lugSpacing, cy+radius*1.06, cz, 0.08, 0.06, 0.05)
	mtpdAddBox(mats.steel, cx-lugSpacing*0.4, cy+radius*1.06, cz, 0.08, 0.06, 0.05)

	// Bright yellow/red identification band.
	mtpdAddTubeX(mats.warhead, cx+length*0.10, cx+length*0.15, radius*0.99, radius*1.022, segs, cy, cz, 0)

	// Compact fins and bronze propulsor ring.
	mtpdAddStabilizerFins(mats.hull, bodyX0+0.02, tailStart-0.02, radius*0.38, radius*0.98, radius*0.08, cy, cz, 0, fins)
	mtpdAddTubeX(mats.bronze, bodyX0, bodyX0+0.12, radius*0.92, radius*1.02, segs, cy, cz, 0)
	mtpdAddPropeller(mats.bronze, bodyX0+0.05, cy, cz, radius*0.24, radius*0.84, radius*0.10, 5, +1, rng.rangeF(0, math.Pi))

	// Detachable cylindrical parachute canister + release straps at tail.
	mtpdAddCylinderAxis(mats.steel, chuteX0, cy, cz, chuteX1, cy, cz, radius*0.88, radius*0.96, segs, true, true)
	mtpdAddTubeX(mats.warhead, chuteX0+0.04, chuteX0+0.11, radius*0.87, radius*0.94, segs, cy, cz, 0)
	// Four release clamp straps bridging canister to shroud.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		mtpdAddBox(mats.bronze, (chuteX1+bodyX0)*0.5, cy+radius*0.94*ca, cz+radius*0.94*sa, 0.10, 0.025, 0.025)
	}
}

// mtpdAddPhotonTorpedoBody builds a beveled black-and-titanium sci-fi photon torpedo casing with glowing plasma core ribs.
func mtpdAddPhotonTorpedoBody(mats *mtpdMaterials, cx, cy, cz, length, radius float64, fins int, rng *mtpdRNG) {
	halfL := length * 0.5
	x0 := cx - halfL
	x1 := cx + halfL
	// Faceted octagonal casing for unmistakable sci-fi bevel silhouette.
	segs := 8
	angleOff := math.Pi / 8.0

	casingProfile := [][2]float64{
		{x0, radius * 0.18},
		{x0 + length*0.08, radius * 0.62},
		{x0 + length*0.22, radius * 0.94},
		{x0 + length*0.36, radius * 1.00},
		{x0 + length*0.66, radius * 1.00},
		{x0 + length*0.82, radius * 0.90},
		{x0 + length*0.94, radius * 0.58},
		{x1, radius * 0.16},
	}
	mtpdAddLatheX(mats.hull, casingProfile, segs, cy, cz, angleOff)

	// Titanium armor collar chevrons fore and aft (warhead slot holds bright titanium in scifi palette).
	mtpdAddTubeX(mats.warhead, x0+length*0.20, x0+length*0.28, radius*0.92, radius*1.05, segs, cy, cz, angleOff)
	mtpdAddTubeX(mats.warhead, x0+length*0.72, x0+length*0.80, radius*0.90, radius*1.05, segs, cy, cz, angleOff)

	// Top & bottom dorsal spine rails.
	mtpdAddBox(mats.warhead, cx, cy+radius*0.98, cz, length*0.58, radius*0.14, radius*0.26)
	mtpdAddBox(mats.warhead, cx, cy-radius*0.98, cz, length*0.54, radius*0.12, radius*0.26)

	// Glowing plasma core ribs recessed along both flanks and circumferential containment rings.
	ribCount := 5
	ribSpan := length * 0.36
	ribStart := cx - ribSpan*0.5 + rng.rangeF(-0.015, 0.015)*length
	for i := 0; i < ribCount; i++ {
		rx := ribStart + float64(i)*ribSpan/float64(ribCount-1)
		mtpdAddTubeX(mats.emissive, rx-0.022, rx+0.022, radius*0.98, radius*1.045, segs, cy, cz, angleOff)
	}
	// Longitudinal plasma conduit strips on port and starboard flanks.
	mtpdAddBox(mats.emissive, cx, cy, cz+radius*0.97, length*0.44, radius*0.16, radius*0.07)
	mtpdAddBox(mats.emissive, cx, cy, cz-radius*0.97, length*0.44, radius*0.16, radius*0.07)

	// Forward glowing sensor emitter lens + bronze/titanium aperture ring.
	mtpdAddTubeX(mats.bronze, x1-0.08, x1+0.02, radius*0.20, radius*0.36, 16, cy, cz, 0)
	mtpdAddCylinderAxis(mats.emissive, x1-0.02, cy, cz, x1+0.05, cy, cz, radius*0.20, radius*0.12, 16, true, true)

	// Aft impulse thruster core & beveled magnetic stabilizer vanes.
	mtpdAddTubeX(mats.steel, x0-0.05, x0+0.06, radius*0.24, radius*0.44, 16, cy, cz, 0)
	mtpdAddCylinderAxis(mats.emissive, x0-0.04, cy, cz, x0+0.02, cy, cz, radius*0.22, radius*0.22, 16, true, true)
	mtpdAddStabilizerFins(mats.warhead, x0+0.06, x0+length*0.24, radius*0.56, radius*1.12, radius*0.07, cy, cz, math.Pi/4, fins)
}

// mtpdAddCradleDolly builds a wheeled naval torpedo loading dolly (or sci-fi magnetic cradle when isSciFi is true).
func mtpdAddCradleDolly(mats *mtpdMaterials, cx, hullR, torpedoLen, centerY float64, isSciFi bool, rng *mtpdRNG) {
	cradleLen := torpedoLen * 0.54
	frameHalfW := hullR * 1.18
	wheelR := math.Max(0.08, hullR*0.36)
	axleY := wheelR
	frameY := axleY + wheelR*0.65

	if isSciFi {
		// Sleek angled sci-fi magnetic levitation handling cradle.
		baseY := 0.08
		mtpdAddBox(mats.steel, cx, baseY, 0, cradleLen*1.08, 0.14, frameHalfW*2.2)
		// Angled side magnetic stanchions.
		for _, sx := range []float64{-cradleLen * 0.34, cradleLen * 0.34} {
			for _, side := range []float64{-1, 1} {
				ux := [3]float64{1, 0, 0}
				ang := side * 0.35
				uy := [3]float64{0, math.Cos(ang), math.Sin(ang)}
				uz := [3]float64{0, -math.Sin(ang), math.Cos(ang)}
				strutH := (centerY - hullR*0.65) - baseY
				if strutH < 0.14 {
					strutH = 0.14
				}
				mtpdAddOrientedBox(mats.steel,
					[3]float64{cx + sx, baseY + strutH*0.55, side * frameHalfW * 0.85},
					ux, uy, uz, 0.14, strutH*1.15, 0.09)
				// Glowing magnetic containment pad at top of stanchion.
				mtpdAddOrientedBox(mats.emissive,
					[3]float64{cx + sx, centerY - hullR*0.68, side * hullR * 0.72},
					ux, uy, uz, 0.16, 0.06, 0.12)
			}
		}
		// Central glowing levitation emitter strip on base deck.
		mtpdAddBox(mats.emissive, cx, baseY+0.08, 0, cradleLen*0.72, 0.03, frameHalfW*0.5)
		return
	}

	// Longitudinal heavy steel C-channel rails.
	railH := 0.08
	railW := 0.065
	for _, side := range []float64{-1, 1} {
		mtpdAddBox(mats.steel, cx, frameY, side*frameHalfW, cradleLen, railH, railW)
	}
	// Cross-members and curved saddle cradles at two stations.
	for _, sx := range []float64{-cradleLen * 0.35, cradleLen * 0.35} {
		mtpdAddBox(mats.steel, cx+sx, frameY, 0, 0.10, railH, frameHalfW*2.0+railW)
		// Segmented U-saddle hugging the lower 120 degrees of the torpedo hull.
		const saddleSegs = 6
		for i := 0; i < saddleSegs; i++ {
			a0 := -math.Pi*0.85 + float64(i)*math.Pi*0.70/float64(saddleSegs)
			a1 := -math.Pi*0.85 + float64(i+1)*math.Pi*0.70/float64(saddleSegs)
			am := (a0 + a1) * 0.5
			rMid := hullR * 1.05
			py := centerY + rMid*math.Sin(am)
			pz := rMid * math.Cos(am)
			ux := [3]float64{1, 0, 0}
			uy := [3]float64{0, math.Sin(am), math.Cos(am)}
			uz := [3]float64{0, -math.Cos(am), math.Sin(am)}
			arcLen := rMid * (a1 - a0) * 1.08
			mtpdAddOrientedBox(mats.steel, [3]float64{cx + sx, py, pz}, ux, uy, uz, 0.11, 0.045, arcLen)
		}
		// Vertical bolster posts from frame up to saddle horns.
		postTop := centerY - hullR*0.42
		postH := postTop - frameY
		if postH > 0.04 {
			for _, side := range []float64{-1, 1} {
				mtpdAddBox(mats.steel, cx+sx, frameY+postH*0.5, side*frameHalfW*0.88, 0.08, postH, 0.07)
			}
		}
		// Bronze tie-down clamp buckle on each side.
		for _, side := range []float64{-1, 1} {
			mtpdAddBox(mats.bronze, cx+sx, centerY-hullR*0.30, side*hullR*1.08, 0.05, 0.07, 0.04)
		}
	}

	// Front towing handle bar.
	towX := cx + cradleLen*0.5 + 0.14
	mtpdAddCylinderAxis(mats.steel, cx+cradleLen*0.48, frameY, -frameHalfW*0.6, towX, frameY+0.10, -frameHalfW*0.45, 0.02, 0.02, 8, true, true)
	mtpdAddCylinderAxis(mats.steel, cx+cradleLen*0.48, frameY, frameHalfW*0.6, towX, frameY+0.10, frameHalfW*0.45, 0.02, 0.02, 8, true, true)
	mtpdAddCylinderAxis(mats.bronze, towX, frameY+0.10, -frameHalfW*0.50, towX, frameY+0.10, frameHalfW*0.50, 0.022, 0.022, 10, true, true)

	// 4 cast-iron/steel dolly wheels on twin axles.
	axleOffset := cradleLen * 0.36
	wheelThick := wheelR * 0.42
	_ = rng.rangeF(0, 0.1) // consume deterministic state
	for _, ax := range []float64{-axleOffset, axleOffset} {
		// Axle shaft.
		mtpdAddCylinderAxis(mats.steel, cx+ax, axleY, -frameHalfW*1.12, cx+ax, axleY, frameHalfW*1.12, wheelR*0.20, wheelR*0.20, 10, true, true)
		// Axle bearing blocks.
		for _, side := range []float64{-1, 1} {
			mtpdAddBox(mats.steel, cx+ax, (axleY+frameY)*0.5, side*frameHalfW, 0.09, frameY-axleY, 0.08)
			wz0 := side * (frameHalfW + wheelThick*0.45)
			wz1 := side * (frameHalfW + wheelThick*1.45)
			if wz0 > wz1 {
				wz0, wz1 = wz1, wz0
			}
			mtpdAddCylinderAxis(mats.steel, cx+ax, axleY, wz0, cx+ax, axleY, wz1, wheelR, wheelR, 18, true, true)
			// Bronze hubcap.
			mtpdAddCylinderAxis(mats.bronze, cx+ax, axleY, side*(frameHalfW+wheelThick*1.45), cx+ax, axleY, side*(frameHalfW+wheelThick*1.65), wheelR*0.36, wheelR*0.28, 12, true, true)
		}
	}
}

// mtpdBuildRack constructs a submarine torpedo-room 2-tier heavy steel stowage rack holding 2 torpedoes with overhead hoist rails.
func mtpdBuildRack(mats *mtpdMaterials, fins int, rng *mtpdRNG) {
	torpLen := 5.2
	torpR := 0.265
	rackLen := 3.6
	rackHalfW := 0.62
	tier1Y := 0.68
	tier2Y := 1.52
	hoistY := 2.38

	// Heavy steel floor baseplates & longitudinal runner rails.
	for _, side := range []float64{-1, 1} {
		mtpdAddBox(mats.steel, 0, 0.03, side*rackHalfW, rackLen+0.5, 0.06, 0.16)
	}
	// Vertical stanchions at 3 stations along the rack.
	stations := []float64{-rackLen * 0.45, 0, rackLen * 0.45}
	for _, sx := range stations {
		// Floor cross-tie.
		mtpdAddBox(mats.steel, sx, 0.04, 0, 0.14, 0.08, rackHalfW*2.2)
		for _, side := range []float64{-1, 1} {
			// Vertical H-post.
			mtpdAddBox(mats.steel, sx, hoistY*0.5, side*rackHalfW, 0.10, hoistY, 0.10)
			// Corner gusset foot.
			mtpdAddBox(mats.steel, sx, 0.11, side*(rackHalfW-0.08), 0.12, 0.10, 0.16)
		}
		// Top cross-beam supporting overhead hoist rail.
		mtpdAddBox(mats.steel, sx, hoistY, 0, 0.12, 0.12, rackHalfW*2.25)

		// Tier cross-beams and padded cradles on both tiers.
		for _, ty := range []float64{tier1Y, tier2Y} {
			beamY := ty - torpR - 0.07
			mtpdAddBox(mats.steel, sx, beamY, 0, 0.10, 0.09, rackHalfW*2.05)
			// Curved cradle horns hugging torpedo lower arc.
			for _, side := range []float64{-1, 1} {
				ux := [3]float64{1, 0, 0}
				ang := side * 0.65
				uy := [3]float64{0, math.Cos(ang), math.Sin(ang)}
				uz := [3]float64{0, -math.Sin(ang), math.Cos(ang)}
				mtpdAddOrientedBox(mats.steel, [3]float64{sx, ty - torpR*0.62, side * torpR * 0.85}, ux, uy, uz, 0.11, 0.24, 0.06)
				mtpdAddBox(mats.bronze, sx, ty-torpR*0.25, side*(torpR*1.05), 0.06, 0.08, 0.04)
			}
		}
	}

	// Longitudinal side guard rails and diagonal cross-bracing.
	for _, side := range []float64{-1, 1} {
		mtpdAddBox(mats.steel, 0, tier1Y-torpR-0.07, side*rackHalfW, rackLen, 0.07, 0.07)
		mtpdAddBox(mats.steel, 0, tier2Y-torpR-0.07, side*rackHalfW, rackLen, 0.07, 0.07)
		mtpdAddBox(mats.steel, 0, hoistY-0.02, side*rackHalfW, rackLen+0.4, 0.09, 0.09)
	}

	// Overhead I-beam hoist rail along centerline + sliding hoist trolley & chain hooks.
	mtpdAddBox(mats.steel, 0, hoistY-0.12, 0, torpLen*0.96, 0.14, 0.045)
	mtpdAddBox(mats.steel, 0, hoistY-0.05, 0, torpLen*0.96, 0.035, 0.14)
	mtpdAddBox(mats.steel, 0, hoistY-0.19, 0, torpLen*0.96, 0.035, 0.14)
	// Sliding hoist trolley + bronze pulley & chain drop.
	trolleyX := rng.rangeF(-0.45, 0.45)
	mtpdAddBox(mats.steel, trolleyX, hoistY-0.24, 0, 0.34, 0.12, 0.22)
	mtpdAddCylinderAxis(mats.bronze, trolleyX, hoistY-0.28, -0.06, trolleyX, hoistY-0.28, 0.06, 0.07, 0.07, 14, true, true)
	mtpdAddCylinderAxis(mats.bronze, trolleyX, hoistY-0.30, 0, trolleyX, tier2Y+torpR+0.12, 0, 0.014, 0.014, 8, true, true)
	mtpdAddBox(mats.bronze, trolleyX, tier2Y+torpR+0.10, 0, 0.07, 0.09, 0.04)

	// Two full submarine torpedoes seated cleanly in tier 1 and tier 2.
	mtpdAddWW2TorpedoBody(mats, 0, tier1Y, 0, torpLen, torpR, fins, rng)
	mtpdAddWW2TorpedoBody(mats, 0, tier2Y, 0, torpLen, torpR, fins, rng)
}

// mtpdBuildLauncher constructs a triple-tube deck-mounted naval torpedo launcher turret on a rotating pedestal.
func mtpdBuildLauncher(mats *mtpdMaterials, fins int, rng *mtpdRNG) {
	_ = fins
	// Circular bolted deck ring + rotating pedestal column.
	mtpdAddCylinderAxis(mats.steel, 0, 0, 0, 0, 0.12, 0, 1.18, 1.12, 28, true, true)
	// Perimeter deck bolts.
	for i := 0; i < 16; i++ {
		ang := float64(i) * 2 * math.Pi / 16.0
		bx, bz := 1.04*math.Cos(ang), 1.04*math.Sin(ang)
		mtpdAddCylinderAxis(mats.bronze, bx, 0.10, bz, bx, 0.16, bz, 0.035, 0.035, 6, true, true)
	}
	// Rotating pedestal drum & turntable collar.
	mtpdAddCylinderAxis(mats.steel, 0, 0.12, 0, 0, 0.92, 0, 0.82, 0.76, 24, true, true)
	mtpdAddCylinderAxis(mats.bronze, 0, 0.88, 0, 0, 0.98, 0, 0.86, 0.86, 24, true, true)

	// Armored turntable carriage deck & trunnion cheeks.
	deckY := 1.04
	mtpdAddBox(mats.steel, 0, deckY, 0, 2.50, 0.14, 2.20)
	for _, side := range []float64{-1, 1} {
		mtpdAddBox(mats.steel, 0, deckY+0.36, side*1.04, 2.15, 0.64, 0.12)
	}

	// Three parallel heavy naval launch tubes along X.
	tubeLen := 5.70
	tubeX0 := -tubeLen * 0.5
	tubeX1 := tubeLen * 0.5
	tubeR := 0.31
	tubeInnerR := 0.272
	tubeY := deckY + 0.44
	tubeZOffsets := []float64{-0.68, 0.0, 0.68}

	for _, tz := range tubeZOffsets {
		// Hollow launch tube barrel.
		mtpdAddTubeX(mats.hull, tubeX0, tubeX1, tubeInnerR, tubeR, 24, tubeY, tz, 0)
		// Heavy bronze/steel reinforcing collar bands along the tube.
		for _, bx := range []float64{-2.2, -1.0, 0.2, 1.4, 2.55} {
			mtpdAddTubeX(mats.steel, bx-0.06, bx+0.06, tubeR*0.99, tubeR*1.09, 24, tubeY, tz, 0)
		}
		// Muzzle lip ring.
		mtpdAddTubeX(mats.bronze, tubeX1-0.10, tubeX1+0.04, tubeInnerR, tubeR*1.12, 24, tubeY, tz, 0)

		// Rear hinged breech door + locking handwheel.
		mtpdAddCylinderAxis(mats.steel, tubeX0-0.10, tubeY, tz, tubeX0+0.02, tubeY, tz, tubeR*1.06, tubeR*1.06, 20, true, true)
		mtpdAddCylinderAxis(mats.bronze, tubeX0-0.20, tubeY, tz, tubeX0-0.10, tubeY, tz, 0.04, 0.04, 10, true, true)
		mtpdAddTubeX(mats.bronze, tubeX0-0.22, tubeX0-0.17, 0.13, 0.17, 16, tubeY, tz, 0)

		// Seated torpedo warhead nose peeking cleanly inside the muzzle.
		noseTip := tubeX1 - 0.04
		noseBase := noseTip - 0.36
		noseProfile := make([][2]float64, 0, 8)
		for i := 0; i <= 6; i++ {
			t := float64(i) / 6.0
			ang := t * math.Pi * 0.5
			x := noseBase + math.Sin(ang)*(noseTip-noseBase)
			r := (tubeInnerR * 0.94) * math.Cos(ang)
			if i == 6 {
				r = 0.002
			}
			noseProfile = append(noseProfile, [2]float64{x, r})
		}
		mtpdAddLatheX(mats.warhead, noseProfile, 20, tubeY, tz, 0)
		mtpdAddCylinderAxis(mats.bronze, noseTip-0.01, tubeY, tz, noseTip+0.06, tubeY, tz, 0.045, 0.025, 10, true, true)
	}

	// Tie-bar bridges clamping the 3 tubes together.
	for _, bx := range []float64{-1.4, 0.0, 1.4} {
		mtpdAddBox(mats.steel, bx, tubeY-tubeR-0.04, 0, 0.18, 0.10, 1.96)
		mtpdAddBox(mats.steel, bx, tubeY+tubeR+0.04, 0, 0.16, 0.08, 1.80)
	}

	// Top compressed-air impulse flask cylinders.
	flaskY := tubeY + tubeR + 0.19
	for _, fz := range []float64{-0.34, 0.34} {
		mtpdAddCylinderAxis(mats.bronze, -1.6, flaskY, fz, 0.9, flaskY, fz, 0.11, 0.11, 14, true, true)
	}

	// Side operator aiming station & brass optical sight housing.
	sightZ := 1.24
	sightX := 0.25 + rng.rangeF(-0.08, 0.08)
	mtpdAddBox(mats.steel, sightX, deckY+0.24, sightZ, 0.56, 0.08, 0.38)
	mtpdAddBox(mats.steel, sightX, deckY+0.64, sightZ+0.12, 0.42, 0.72, 0.07)
	mtpdAddCylinderAxis(mats.bronze, sightX-0.18, deckY+0.96, sightZ+0.02, sightX+0.34, deckY+0.96, sightZ+0.02, 0.055, 0.065, 12, true, true)
}

func mtpdBuildScene(opts mtpdOptions) (*scenemodel.Built, mtpdReport, error) {
	finish := mtpdResolveFinish(opts.preset, opts.finish)
	pal := mtpdPaletteForFinish(finish)
	mats := mtpdNewMaterials()
	rng := mtpdNewRNG(opts.seed)

	isSciFi := opts.preset == "photon" || finish == "scifi"

	switch opts.preset {
	case "ww2":
		torpLen := 5.2
		torpR := 0.265
		centerY := torpR
		if opts.cradle {
			centerY = 0.58
			mtpdAddCradleDolly(mats, 0, torpR, torpLen, centerY, isSciFi, rng)
		}
		mtpdAddWW2TorpedoBody(mats, 0, centerY, 0, torpLen, torpR, opts.fins, rng)

	case "modern":
		torpLen := 5.8
		torpR := 0.267
		centerY := torpR
		if opts.cradle {
			centerY = 0.60
			mtpdAddCradleDolly(mats, 0, torpR, torpLen, centerY, isSciFi, rng)
		}
		mtpdAddModernTorpedoBody(mats, 0, centerY, 0, torpLen, torpR, opts.fins, rng)

	case "rack":
		mtpdBuildRack(mats, opts.fins, rng)

	case "launcher":
		mtpdBuildLauncher(mats, opts.fins, rng)

	case "mini":
		torpLen := 2.6
		torpR := 0.162
		centerY := torpR
		if opts.cradle {
			centerY = 0.38
			mtpdAddCradleDolly(mats, 0, torpR, torpLen, centerY, isSciFi, rng)
		}
		mtpdAddMiniTorpedoBody(mats, 0, centerY, 0, torpLen, torpR, opts.fins, rng)

	case "photon":
		torpLen := 2.15
		torpR := 0.36
		centerY := torpR
		if opts.cradle {
			centerY = 0.66
			mtpdAddCradleDolly(mats, 0, torpR, torpLen, centerY, true, rng)
		}
		mtpdAddPhotonTorpedoBody(mats, 0, centerY, 0, torpLen, torpR, opts.fins, rng)

	default:
		return nil, mtpdReport{}, fmt.Errorf("gen mesh torpedo: unsupported style %q", opts.preset)
	}

	// Apply uniform scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * opts.scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * opts.scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * opts.scale)
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
			}
		}
	}

	type mtpdMatDef struct {
		sub *mtpdSubmesh
		mat scenemodel.Material
	}
	matDefs := []mtpdMatDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name: "torpedo_hull",
				BaseColor: math3d.Vec4{
					X: float32(pal.hullColor[0]),
					Y: float32(pal.hullColor[1]),
					Z: float32(pal.hullColor[2]),
					W: 1.0,
				},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			sub: mats.warhead,
			mat: scenemodel.Material{
				Name: "torpedo_warhead",
				BaseColor: math3d.Vec4{
					X: float32(pal.warheadColor[0]),
					Y: float32(pal.warheadColor[1]),
					Z: float32(pal.warheadColor[2]),
					W: 1.0,
				},
				Roughness: pal.warheadRough,
				Metallic:  pal.warheadMetal,
			},
		},
		{
			sub: mats.bronze,
			mat: scenemodel.Material{
				Name: "torpedo_bronze",
				BaseColor: math3d.Vec4{
					X: float32(pal.bronzeColor[0]),
					Y: float32(pal.bronzeColor[1]),
					Z: float32(pal.bronzeColor[2]),
					W: 1.0,
				},
				Roughness: pal.bronzeRough,
				Metallic:  pal.bronzeMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name: "torpedo_steel",
				BaseColor: math3d.Vec4{
					X: float32(pal.steelColor[0]),
					Y: float32(pal.steelColor[1]),
					Z: float32(pal.steelColor[2]),
					W: 1.0,
				},
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name: "torpedo_emissive",
				BaseColor: math3d.Vec4{
					X: float32(pal.emissiveColor[0]),
					Y: float32(pal.emissiveColor[1]),
					Z: float32(pal.emissiveColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(pal.emissiveColor[0] * pal.emissiveBoost),
					Y: float32(pal.emissiveColor[1] * pal.emissiveBoost),
					Z: float32(pal.emissiveColor[2] * pal.emissiveBoost),
				},
				Roughness: 0.16,
				Metallic:  0.08,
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
	node := scene3d.NewNode("torpedo")
	if err := root.AddChild(node); err != nil {
		return nil, mtpdReport{}, fmt.Errorf("gen mesh torpedo: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"torpedo": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "torpedo",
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

	rep := mtpdReport{
		Preset:    opts.preset,
		Finish:    finish,
		Scale:     opts.scale,
		Cradle:    opts.cradle,
		Fins:      opts.fins,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtpdCleanVec3(bMin),
		BoundsMax: mtpdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtpdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mtpdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtorpedo-*.tmp")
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

func mtpdWriteGLB(outPath string, opts mtpdOptions) (mtpdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtpdReport{}, errors.New("gen mesh torpedo: output path is required")
	}

	built, rep, err := mtpdBuildScene(opts)
	if err != nil {
		return mtpdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtpdReport{}, fmt.Errorf("gen mesh torpedo: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtpdReport{}, fmt.Errorf("gen mesh torpedo: mkdir: %w", err)
	}
	if err := mtpdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtpdReport{}, fmt.Errorf("gen mesh torpedo: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
