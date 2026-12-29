package meshbam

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbmfPresetKenninji = "kenninji"
	mbmfPresetYotsume  = "yotsume"
	mbmfPresetGate     = "gate"
	mbmfPresetPalisade = "palisade"
	mbmfPresetCorner   = "corner"
	mbmfPresetRoof     = "roof"

	mbmfFinishFresh   = "fresh"
	mbmfFinishAged    = "aged"
	mbmfFinishCharred = "charred"
	mbmfFinishGolden  = "golden"
	mbmfFinishMossy   = "mossy"

	mbmfDefaultPreset = mbmfPresetKenninji
	mbmfDefaultFinish = mbmfFinishAged
	mbmfDefaultScale  = 1.0
	mbmfDefaultSeed   = int64(1)
)

var MeshbamboofenceCommand = &clikit.Command{
	Name:    "meshbamboofence",
	Summary: "Generate procedural Japanese garden and tropical bamboo fence GLBs (kenninji, yotsume, gate, palisade, corner, roof)",
	Define:  mbmfDefine,
}

type mbmfResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Length      float64    `json:"length"`
	FenceHeight float64    `json:"fenceHeight"`
	Knots       bool       `json:"knots"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbmfOptions struct {
	preset      string
	finish      string
	scale       float64
	length      float64
	fenceHeight float64
	knots       bool
	seed        int64
}

func mbmfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		scale       float64
		length      float64
		fenceHeight float64
		knots       bool
		finish      string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbmfDefaultPreset, "bamboo fence `style`: kenninji, yotsume, gate, palisade, corner, or roof")
	fs.Float64Var(&scale, "scale", mbmfDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&length, "length", 0, "fence panel `length` in meters (0 uses style default, otherwise 0.6..12.0)")
	fs.Float64Var(&fenceHeight, "fence-height", 0, "fence `height` in meters (0 uses style default, otherwise 0.5..5.0)")
	fs.BoolVar(&knots, "knots", true, "include decorative black palm-twine lashing knots")
	fs.StringVar(&finish, "finish", mbmfDefaultFinish, "bamboo `finish` palette: fresh, aged, charred, golden, or mossy")
	fs.Int64Var(&seed, "seed", mbmfDefaultSeed, "deterministic PRNG `seed` for culm node and height variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bamboofence takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bamboofence needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mbmfPresetKenninji, mbmfPresetYotsume, mbmfPresetGate,
			mbmfPresetPalisade, mbmfPresetCorner, mbmfPresetRoof:
		default:
			return clikit.Usagef("-style must be kenninji, yotsume, gate, palisade, corner, or roof, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case mbmfFinishFresh, mbmfFinishAged, mbmfFinishCharred,
			mbmfFinishGolden, mbmfFinishMossy:
		default:
			return clikit.Usagef("-finish must be fresh, aged, charred, golden, or mossy, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite in (0, 100], got %v", scale)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 0.6 || length > 12.0)) {
			return clikit.Usagef("-length must be 0 or finite in [0.6, 12.0], got %v", length)
		}
		if math.IsNaN(fenceHeight) || math.IsInf(fenceHeight, 0) || (fenceHeight != 0 && (fenceHeight < 0.5 || fenceHeight > 5.0)) {
			return clikit.Usagef("-fence-height must be 0 or finite in [0.5, 5.0], got %v", fenceHeight)
		}

		opts := mbmfOptions{
			preset:      preset,
			finish:      finish,
			scale:       scale,
			length:      length,
			fenceHeight: fenceHeight,
			knots:       knots,
			seed:        seed,
		}

		rep, err := mbmfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshbamboofence"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, length=%.2f, height=%.2f, scale=%.2f, knots=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Length, doc.FenceHeight, doc.Scale, doc.Knots, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mbmfRNG struct {
	state uint64
}

func mbmfNewRNG(seed int64) *mbmfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbmfRNG{state: s}
}

func (r *mbmfRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbmfRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbmfRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Material palette ---

type mbmfMaterialSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
}

type mbmfPalette struct {
	culm    mbmfMaterialSpec
	node    mbmfMaterialSpec
	twine   mbmfMaterialSpec
	timber  mbmfMaterialSpec
	footing mbmfMaterialSpec
}

func mbmfPaletteForFinish(finish string) mbmfPalette {
	switch finish {
	case mbmfFinishFresh:
		return mbmfPalette{
			culm:    mbmfMaterialSpec{name: "bamboo_culm", color: [3]float64{0.42, 0.56, 0.24}, roughness: 0.44, metallic: 0.0},
			node:    mbmfMaterialSpec{name: "bamboo_node", color: [3]float64{0.27, 0.38, 0.15}, roughness: 0.62, metallic: 0.0},
			twine:   mbmfMaterialSpec{name: "palm_twine", color: [3]float64{0.09, 0.08, 0.08}, roughness: 0.90, metallic: 0.0},
			timber:  mbmfMaterialSpec{name: "cedar_timber", color: [3]float64{0.24, 0.18, 0.14}, roughness: 0.80, metallic: 0.0},
			footing: mbmfMaterialSpec{name: "stone_footing", color: [3]float64{0.48, 0.49, 0.46}, roughness: 0.86, metallic: 0.0},
		}
	case mbmfFinishCharred:
		return mbmfPalette{
			culm:    mbmfMaterialSpec{name: "bamboo_culm", color: [3]float64{0.23, 0.19, 0.16}, roughness: 0.68, metallic: 0.0},
			node:    mbmfMaterialSpec{name: "bamboo_node", color: [3]float64{0.13, 0.11, 0.09}, roughness: 0.78, metallic: 0.0},
			twine:   mbmfMaterialSpec{name: "palm_twine", color: [3]float64{0.08, 0.07, 0.07}, roughness: 0.92, metallic: 0.0},
			timber:  mbmfMaterialSpec{name: "cedar_timber", color: [3]float64{0.12, 0.10, 0.09}, roughness: 0.86, metallic: 0.0},
			footing: mbmfMaterialSpec{name: "stone_footing", color: [3]float64{0.31, 0.30, 0.29}, roughness: 0.88, metallic: 0.0},
		}
	case mbmfFinishGolden:
		return mbmfPalette{
			culm:    mbmfMaterialSpec{name: "bamboo_culm", color: [3]float64{0.81, 0.64, 0.29}, roughness: 0.38, metallic: 0.0},
			node:    mbmfMaterialSpec{name: "bamboo_node", color: [3]float64{0.56, 0.40, 0.13}, roughness: 0.56, metallic: 0.0},
			twine:   mbmfMaterialSpec{name: "palm_twine", color: [3]float64{0.10, 0.09, 0.08}, roughness: 0.90, metallic: 0.0},
			timber:  mbmfMaterialSpec{name: "cedar_timber", color: [3]float64{0.29, 0.20, 0.13}, roughness: 0.76, metallic: 0.0},
			footing: mbmfMaterialSpec{name: "stone_footing", color: [3]float64{0.55, 0.51, 0.45}, roughness: 0.84, metallic: 0.0},
		}
	case mbmfFinishMossy:
		return mbmfPalette{
			culm:    mbmfMaterialSpec{name: "bamboo_culm", color: [3]float64{0.49, 0.52, 0.33}, roughness: 0.64, metallic: 0.0},
			node:    mbmfMaterialSpec{name: "bamboo_node", color: [3]float64{0.29, 0.34, 0.20}, roughness: 0.76, metallic: 0.0},
			twine:   mbmfMaterialSpec{name: "palm_twine", color: [3]float64{0.09, 0.09, 0.08}, roughness: 0.92, metallic: 0.0},
			timber:  mbmfMaterialSpec{name: "cedar_timber", color: [3]float64{0.18, 0.16, 0.13}, roughness: 0.85, metallic: 0.0},
			footing: mbmfMaterialSpec{name: "stone_footing", color: [3]float64{0.40, 0.44, 0.38}, roughness: 0.88, metallic: 0.0},
		}
	default: // aged
		return mbmfPalette{
			culm:    mbmfMaterialSpec{name: "bamboo_culm", color: [3]float64{0.73, 0.61, 0.39}, roughness: 0.52, metallic: 0.0},
			node:    mbmfMaterialSpec{name: "bamboo_node", color: [3]float64{0.48, 0.37, 0.21}, roughness: 0.68, metallic: 0.0},
			twine:   mbmfMaterialSpec{name: "palm_twine", color: [3]float64{0.10, 0.09, 0.08}, roughness: 0.90, metallic: 0.0},
			timber:  mbmfMaterialSpec{name: "cedar_timber", color: [3]float64{0.21, 0.16, 0.13}, roughness: 0.82, metallic: 0.0},
			footing: mbmfMaterialSpec{name: "stone_footing", color: [3]float64{0.46, 0.45, 0.43}, roughness: 0.86, metallic: 0.0},
		}
	}
}

// --- Preset defaults ---

func mbmfPresetDefaults(preset string) (length, height float64) {
	switch preset {
	case mbmfPresetYotsume:
		return 2.4, 1.15
	case mbmfPresetGate:
		return 1.25, 1.65
	case mbmfPresetPalisade:
		return 2.4, 2.25
	case mbmfPresetCorner:
		return 1.8, 1.75
	case mbmfPresetRoof:
		return 2.4, 1.90
	default: // kenninji
		return 2.4, 1.80
	}
}

// --- Geometry primitives ---

type mbmfVec3 struct {
	x, y, z float64
}

func mbmfAdd(a, b mbmfVec3) mbmfVec3           { return mbmfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbmfSub(a, b mbmfVec3) mbmfVec3           { return mbmfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbmfScale(a mbmfVec3, s float64) mbmfVec3 { return mbmfVec3{a.x * s, a.y * s, a.z * s} }
func mbmfLen(a mbmfVec3) float64               { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mbmfCross(a, b mbmfVec3) mbmfVec3 {
	return mbmfVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbmfNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbmfUnit(a mbmfVec3) mbmfVec3 {
	nx, ny, nz := mbmfNormalize3(a.x, a.y, a.z)
	return mbmfVec3{nx, ny, nz}
}

func mbmfBasisFromDir(dir mbmfVec3) (u, v, w mbmfVec3) {
	w = mbmfUnit(dir)
	ref := mbmfVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbmfVec3{0, 0, 1}
	}
	u = mbmfUnit(mbmfCross(ref, w))
	v = mbmfUnit(mbmfCross(w, u))
	return u, v, w
}

type mbmfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbmfSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbmfNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbmfSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbmfSubmesh) addQuad(p0, p1, p2, p3 mbmfVec3, u0, v0, u1, v1 float64) {
	e1 := mbmfSub(p1, p0)
	e2 := mbmfSub(p2, p0)
	n := mbmfUnit(mbmfCross(e1, e2))
	a := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	b := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	c := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	d := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.addTri(a, b, c)
	m.addTri(a, c, d)
}

// mbmfAddBox adds an axis-aligned box centered at c with half-extents (hx, hy, hz).
func (m *mbmfSubmesh) addBox(c mbmfVec3, hx, hy, hz float64) {
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz
	// +Z front
	m.addQuad(mbmfVec3{x0, y0, z1}, mbmfVec3{x1, y0, z1}, mbmfVec3{x1, y1, z1}, mbmfVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.addQuad(mbmfVec3{x1, y0, z0}, mbmfVec3{x0, y0, z0}, mbmfVec3{x0, y1, z0}, mbmfVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.addQuad(mbmfVec3{x1, y0, z1}, mbmfVec3{x1, y0, z0}, mbmfVec3{x1, y1, z0}, mbmfVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.addQuad(mbmfVec3{x0, y0, z0}, mbmfVec3{x0, y0, z1}, mbmfVec3{x0, y1, z1}, mbmfVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.addQuad(mbmfVec3{x0, y1, z1}, mbmfVec3{x1, y1, z1}, mbmfVec3{x1, y1, z0}, mbmfVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(mbmfVec3{x0, y0, z0}, mbmfVec3{x1, y0, z0}, mbmfVec3{x1, y0, z1}, mbmfVec3{x0, y0, z1}, 0, 0, 1, 1)
}

// mbmfAddOrientedBox adds a box centered at c along orthonormal basis (u, v, w) with half-extents (hu, hv, hw).
func (m *mbmfSubmesh) addOrientedBox(c, u, v, w mbmfVec3, hu, hv, hw float64) {
	pt := func(su, sv, sw float64) mbmfVec3 {
		return mbmfAdd(c, mbmfAdd(mbmfScale(u, su*hu), mbmfAdd(mbmfScale(v, sv*hv), mbmfScale(w, sw*hw))))
	}
	// +w
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -w
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +u
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -u
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +v
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -v
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

// mbmfAddCylinder adds a closed or open frustum from p0 to p1 with radii r0, r1.
func (m *mbmfSubmesh) addCylinder(p0, p1 mbmfVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	diff := mbmfSub(p1, p0)
	length := mbmfLen(diff)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mbmfBasisFromDir(diff)
	slope := (r0 - r1) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mbmfAdd(mbmfScale(u, ca), mbmfScale(v, sa))
		n := mbmfUnit(mbmfAdd(radDir, mbmfScale(w, slope)))
		uCoord := float64(i) / float64(segs)

		q0 := mbmfAdd(p0, mbmfScale(radDir, r0))
		q1 := mbmfAdd(p1, mbmfScale(radDir, r1))
		m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, uCoord, 0)
		m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, uCoord, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		m.addTri(a, c, d)
		m.addTri(a, d, b)
	}

	if capStart && r0 > 1e-6 {
		nw := mbmfScale(w, -1)
		ctr := m.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbmfAdd(mbmfScale(u, ca), mbmfScale(v, sa))
			q := mbmfAdd(p0, mbmfScale(radDir, r0))
			m.addVertex(q.x, q.y, q.z, nw.x, nw.y, nw.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capEnd && r1 > 1e-6 {
		ctr := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbmfAdd(mbmfScale(u, ca), mbmfScale(v, sa))
			q := mbmfAdd(p1, mbmfScale(radDir, r1))
			m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// --- Bamboo & architectural builders ---

type mbmfBuilder struct {
	culm    *mbmfSubmesh
	node    *mbmfSubmesh
	twine   *mbmfSubmesh
	timber  *mbmfSubmesh
	footing *mbmfSubmesh
	knots   bool
	rng     *mbmfRNG
}

func mbmfNewBuilder(knots bool, seed int64) *mbmfBuilder {
	return &mbmfBuilder{
		culm:    &mbmfSubmesh{},
		node:    &mbmfSubmesh{},
		twine:   &mbmfSubmesh{},
		timber:  &mbmfSubmesh{},
		footing: &mbmfSubmesh{},
		knots:   knots,
		rng:     mbmfNewRNG(seed),
	}
}

// addNodalCulm builds a segmented bamboo stalk with periodic raised internode rings.
func (b *mbmfBuilder) addNodalCulm(p0, p1 mbmfVec3, r0, r1 float64, segs int) {
	diff := mbmfSub(p1, p0)
	totalLen := mbmfLen(diff)
	if totalLen < 1e-4 {
		return
	}
	dir := mbmfUnit(diff)

	// Main shaft slightly tapered across internodes.
	b.culm.addCylinder(p0, p1, r0, r1, segs, true, true)

	// Periodic raised internode rings (fushi).
	spacing := b.rng.rangeF(0.28, 0.38)
	pos := b.rng.rangeF(0.14, spacing*0.85)
	for pos < totalLen-0.08 {
		t := pos / totalLen
		r := r0 + (r1-r0)*t
		ringThick := math.Max(0.012, r*0.42)
		ringR := r * 1.14
		c0 := mbmfAdd(p0, mbmfScale(dir, pos-ringThick*0.5))
		c1 := mbmfAdd(p0, mbmfScale(dir, pos+ringThick*0.5))
		b.node.addCylinder(c0, c1, ringR, ringR, segs, true, true)
		pos += spacing * b.rng.rangeF(0.90, 1.12)
	}
}

// addSharpenedCulm builds a vertical bamboo palisade stake with a beveled spear tip.
func (b *mbmfBuilder) addSharpenedCulm(base mbmfVec3, height, radius float64, segs int) {
	tipLen := math.Min(0.24, height*0.18)
	shaftTop := mbmfVec3{base.x, base.y + height - tipLen, base.z}
	b.addNodalCulm(base, shaftTop, radius, radius*0.92, segs)

	// Angled spear bevel on top.
	tipApex := mbmfVec3{base.x, base.y + height, base.z}
	b.culm.addCylinder(shaftTop, tipApex, radius*0.92, radius*0.12, segs, false, true)
	// Darker inner cut face rim ring near bevel start.
	rim0 := mbmfVec3{base.x, shaftTop.y - 0.008, base.z}
	rim1 := mbmfVec3{base.x, shaftTop.y + 0.008, base.z}
	b.node.addCylinder(rim0, rim1, radius*0.98, radius*0.98, segs, false, false)
}

// addSplitBamboo adds a halved-bamboo slat along (p0 -> p1) with convex face pointing toward convexDir.
func (b *mbmfBuilder) addSplitBamboo(p0, p1, convexDir mbmfVec3, width, depth float64, arcSegs int) {
	diff := mbmfSub(p1, p0)
	totalLen := mbmfLen(diff)
	if totalLen < 1e-4 || arcSegs < 3 {
		return
	}
	w := mbmfUnit(diff)
	// Orthogonalize convexDir against w.
	dot := convexDir.x*w.x + convexDir.y*w.y + convexDir.z*w.z
	v := mbmfUnit(mbmfSub(convexDir, mbmfScale(w, dot)))
	u := mbmfUnit(mbmfCross(v, w))

	halfW := width * 0.5
	baseIdx := uint32(len(b.culm.positions))

	// Build convex curved outer surface from -pi/2 to +pi/2 around v.
	for i := 0; i <= arcSegs; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		su := math.Sin(ang)
		sv := math.Cos(ang)
		offset := mbmfAdd(mbmfScale(u, su*halfW), mbmfScale(v, sv*depth))
		n := mbmfUnit(mbmfAdd(mbmfScale(u, su/math.Max(halfW, 1e-4)), mbmfScale(v, sv/math.Max(depth, 1e-4))))
		uCoord := float64(i) / float64(arcSegs)

		q0 := mbmfAdd(p0, offset)
		q1 := mbmfAdd(p1, offset)
		b.culm.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, uCoord, 0)
		b.culm.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, uCoord, totalLen)
	}
	for i := 0; i < arcSegs; i++ {
		idx0 := baseIdx + uint32(2*i)
		idx1 := idx0 + 1
		idx2 := idx0 + 2
		idx3 := idx0 + 3
		b.culm.addTri(idx0, idx3, idx2)
		b.culm.addTri(idx0, idx1, idx3)
	}

	// Flat back face.
	bl := mbmfAdd(p0, mbmfScale(u, -halfW))
	br := mbmfAdd(p0, mbmfScale(u, halfW))
	tl := mbmfAdd(p1, mbmfScale(u, -halfW))
	tr := mbmfAdd(p1, mbmfScale(u, halfW))
	b.culm.addQuad(bl, br, tr, tl, 1, 0, 0, totalLen)

	// End caps (simple triangle fan from back-center).
	nw := mbmfScale(w, -1)
	ctr0 := b.culm.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
	cap0 := uint32(len(b.culm.positions))
	for i := 0; i <= arcSegs; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		offset := mbmfAdd(mbmfScale(u, math.Sin(ang)*halfW), mbmfScale(v, math.Cos(ang)*depth))
		q := mbmfAdd(p0, offset)
		b.culm.addVertex(q.x, q.y, q.z, nw.x, nw.y, nw.z, 0.5+0.5*math.Sin(ang), 0.5*math.Cos(ang))
	}
	for i := 0; i < arcSegs; i++ {
		b.culm.addTri(ctr0, cap0+uint32(i+1), cap0+uint32(i))
	}

	ctr1 := b.culm.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
	cap1 := uint32(len(b.culm.positions))
	for i := 0; i <= arcSegs; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		offset := mbmfAdd(mbmfScale(u, math.Sin(ang)*halfW), mbmfScale(v, math.Cos(ang)*depth))
		q := mbmfAdd(p1, offset)
		b.culm.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*math.Sin(ang), 0.5*math.Cos(ang))
	}
	for i := 0; i < arcSegs; i++ {
		b.culm.addTri(ctr1, cap1+uint32(i+1), cap1+uint32(i))
	}

	// Periodic darker internode ridges across the convex face.
	spacing := b.rng.rangeF(0.32, 0.44)
	pos := b.rng.rangeF(0.14, spacing*0.85)
	for pos < totalLen-0.08 {
		center := mbmfAdd(p0, mbmfScale(w, pos))
		ridgeCtr := mbmfAdd(center, mbmfScale(v, depth*0.55))
		b.node.addOrientedBox(ridgeCtr, u, v, w, halfW*0.96, depth*0.54, 0.008)
		pos += spacing * b.rng.rangeF(0.90, 1.12)
	}
}

// addStoneFooting places a tapered stone base collar resting on Y=0.
func (b *mbmfBuilder) addStoneFooting(x, z, radius, height float64) {
	p0 := mbmfVec3{x, 0, z}
	p1 := mbmfVec3{x, height, z}
	b.footing.addCylinder(p0, p1, radius*1.12, radius*0.92, 8, true, true)
}

// addTimberPost places a square or chamfered cedar post grounded via a stone footing collar.
func (b *mbmfBuilder) addTimberPost(x, z, height, halfWidth float64) {
	footH := math.Min(0.16, height*0.10)
	b.addStoneFooting(x, z, halfWidth*1.45, footH)
	b.timber.addBox(mbmfVec3{x, height * 0.5, z}, halfWidth, height*0.5, halfWidth)
	// Slightly beveled top cap on post.
	b.timber.addBox(mbmfVec3{x, height + 0.012, z}, halfWidth*1.08, 0.012, halfWidth*1.08)
}

// addTwineKnot adds a black shuro-nawa palm-fiber criss-cross lashing knot at center,
// oriented along local tangent (alongFence) and outward normal (outDir).
func (b *mbmfBuilder) addTwineKnot(center, alongFence, outDir mbmfVec3, span, depth float64) {
	if !b.knots {
		return
	}
	u := mbmfUnit(alongFence)
	n := mbmfUnit(outDir)
	v := mbmfUnit(mbmfCross(n, u))
	cordR := math.Max(0.006, span*0.10)

	// Two diagonal X-straps across the front and back faces.
	for _, side := range []float64{1.0, -1.0} {
		face := mbmfAdd(center, mbmfScale(n, side*depth))
		d1a := mbmfAdd(face, mbmfAdd(mbmfScale(u, -span), mbmfScale(v, -span)))
		d1b := mbmfAdd(face, mbmfAdd(mbmfScale(u, span), mbmfScale(v, span)))
		d2a := mbmfAdd(face, mbmfAdd(mbmfScale(u, -span), mbmfScale(v, span)))
		d2b := mbmfAdd(face, mbmfAdd(mbmfScale(u, span), mbmfScale(v, -span)))
		b.twine.addCylinder(d1a, d1b, cordR, cordR, 6, true, true)
		b.twine.addCylinder(d2a, d2b, cordR, cordR, 6, true, true)
	}

	// Collar wrap band binding front to back.
	b.twine.addOrientedBox(center, u, v, n, span*0.42, span*0.36, depth+cordR*0.6)
	// Front knot boss (otoko-musubi).
	boss := mbmfAdd(center, mbmfScale(n, depth+cordR*1.1))
	b.twine.addOrientedBox(boss, u, v, n, cordR*1.5, cordR*1.5, cordR*1.1)
}

// addArchCulm sweeps a curved bamboo culm along an elliptical arch in the XY plane.
func (b *mbmfBuilder) addArchCulm(cx, baseY, z, rx, ry, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	prev := mbmfVec3{cx - rx, baseY, z}
	for i := 1; i <= steps; i++ {
		ang := math.Pi * (1.0 - float64(i)/float64(steps))
		cur := mbmfVec3{
			x: cx + rx*math.Cos(ang),
			y: baseY + ry*math.Sin(ang),
			z: z,
		}
		b.culm.addCylinder(prev, cur, radius, radius, radialSegs, i == 1, i == steps)
		if i > 1 && i < steps && i%3 == 0 {
			dir := mbmfUnit(mbmfSub(cur, prev))
			n0 := mbmfAdd(cur, mbmfScale(dir, -0.010))
			n1 := mbmfAdd(cur, mbmfScale(dir, 0.010))
			b.node.addCylinder(n0, n1, radius*1.15, radius*1.15, radialSegs, true, true)
		}
		prev = cur
	}
}

// --- Preset builders ---

// buildKenninjiPanel builds one straight Kyoto Kenninji-gaki split-bamboo privacy wall bay
// from start to end in the XZ plane with height H.
func (b *mbmfBuilder) buildKenninjiPanel(start, end mbmfVec3, height float64, includeStartPost, includeEndPost bool) {
	spanVec := mbmfSub(end, start)
	panelLen := mbmfLen(spanVec)
	if panelLen < 0.2 {
		return
	}
	along := mbmfUnit(spanVec)
	outDir := mbmfUnit(mbmfVec3{-along.z, 0, along.x})
	up := mbmfVec3{0, 1, 0}

	postHalf := 0.052
	if includeStartPost {
		b.addTimberPost(start.x, start.z, height+0.02, postHalf)
	}
	if includeEndPost {
		b.addTimberPost(end.x, end.z, height+0.02, postHalf)
	}

	// Dense vertical split-bamboo slats filling the bay between posts.
	innerStart := postHalf + 0.015
	innerEnd := panelLen - postHalf - 0.015
	innerLen := innerEnd - innerStart
	if innerLen < 0.1 {
		innerStart = 0.02
		innerEnd = panelLen - 0.02
		innerLen = innerEnd - innerStart
	}

	slatWidth := 0.068
	slatCount := int(math.Max(4, math.Round(innerLen/slatWidth)))
	actualW := innerLen / float64(slatCount)
	slatDepth := 0.022
	slatBottom := 0.04
	slatTop := height - 0.045

	for i := 0; i < slatCount; i++ {
		dist := innerStart + (float64(i)+0.5)*actualW
		base := mbmfAdd(start, mbmfScale(along, dist))
		jitterH := b.rng.rangeF(-0.006, 0.006)
		p0 := mbmfVec3{base.x, slatBottom, base.z}
		p1 := mbmfVec3{base.x, slatTop + jitterH, base.z}
		// Front split bamboo facing +outDir, plus subtle back face.
		b.addSplitBamboo(p0, p1, outDir, actualW*0.97, slatDepth, 5)
	}

	// Horizontal halved-bamboo crossbars (oshi-buchi) on both front and back faces.
	railFracs := []float64{0.18, 0.52, 0.84}
	railW := 0.072
	railD := 0.026
	for _, rf := range railFracs {
		ry := height * rf
		rStart := mbmfAdd(start, mbmfScale(along, postHalf*0.5))
		rEnd := mbmfAdd(end, mbmfScale(along, -postHalf*0.5))

		// Front crossbar.
		f0 := mbmfAdd(mbmfVec3{rStart.x, ry, rStart.z}, mbmfScale(outDir, slatDepth+0.004))
		f1 := mbmfAdd(mbmfVec3{rEnd.x, ry, rEnd.z}, mbmfScale(outDir, slatDepth+0.004))
		b.addSplitBamboo(f0, f1, outDir, railW, railD, 6)

		// Back crossbar.
		b0 := mbmfAdd(mbmfVec3{rStart.x, ry, rStart.z}, mbmfScale(outDir, -0.004))
		b1 := mbmfAdd(mbmfVec3{rEnd.x, ry, rEnd.z}, mbmfScale(outDir, -0.004))
		b.addSplitBamboo(b0, b1, mbmfScale(outDir, -1), railW, railD, 6)

		// Decorative black palm-twine lashings spaced along each crossbar.
		knotCount := int(math.Max(3, math.Round(panelLen/0.62)+1))
		for k := 0; k < knotCount; k++ {
			t := float64(k) / float64(knotCount-1)
			d := postHalf + 0.10 + t*(panelLen-2*(postHalf+0.10))
			kc := mbmfAdd(start, mbmfScale(along, d))
			kc.y = ry
			kc = mbmfAdd(kc, mbmfScale(outDir, slatDepth*0.5))
			b.addTwineKnot(kc, along, outDir, 0.044, slatDepth*0.5+railD+0.008)
		}
	}

	// Rounded thick bamboo top cap rail (tamabuchi) crowning the fence.
	capR := 0.052
	cap0 := mbmfVec3{start.x, height - 0.01, start.z}
	cap1 := mbmfVec3{end.x, height - 0.01, end.z}
	b.addNodalCulm(cap0, cap1, capR, capR, 10)

	// Top cap lashings at quarter points.
	topKnots := int(math.Max(3, math.Round(panelLen/0.75)+1))
	for k := 0; k < topKnots; k++ {
		t := float64(k) / float64(topKnots-1)
		d := postHalf + 0.14 + t*(panelLen-2*(postHalf+0.14))
		kc := mbmfAdd(start, mbmfScale(along, d))
		kc.y = height - 0.01
		b.addTwineKnot(kc, along, outDir, 0.046, capR+0.006)
	}
	_ = up
}

func (b *mbmfBuilder) buildKenninji(length, height float64) {
	half := length * 0.5
	b.buildKenninjiPanel(mbmfVec3{-half, 0, 0}, mbmfVec3{half, 0, 0}, height, true, true)
}

func (b *mbmfBuilder) buildYotsume(length, height float64) {
	half := length * 0.5
	postHalf := 0.046

	// Rustic end posts on stone footings.
	b.addTimberPost(-half, 0, height+0.04, postHalf)
	b.addTimberPost(half, 0, height+0.04, postHalf)

	// Open-grid horizontal bamboo culms (3 or 4 rows depending on height).
	rows := 3
	if height >= 1.45 {
		rows = 4
	}
	rowYs := make([]float64, rows)
	for r := 0; r < rows; r++ {
		t := float64(r) / float64(rows-1)
		y := 0.22 + t*(height-0.30)
		rowYs[r] = y
		b.addNodalCulm(
			mbmfVec3{-half - 0.04, y, 0.022},
			mbmfVec3{half + 0.04, y, 0.022},
			0.024, 0.023, 8,
		)
	}

	// Open-grid vertical bamboo culms (tateko).
	innerSpan := length - 2*(postHalf+0.14)
	cols := int(math.Max(4, math.Round(innerSpan/0.28)+1))
	for c := 0; c < cols; c++ {
		t := float64(c) / float64(cols-1)
		x := -half + postHalf + 0.14 + t*innerSpan
		jit := b.rng.rangeF(-0.008, 0.008)
		b.addNodalCulm(
			mbmfVec3{x, 0.02, -0.020},
			mbmfVec3{x, height + jit, -0.020},
			0.022, 0.020, 8,
		)

		// Black palm-twine knots at every lattice intersection.
		for _, ry := range rowYs {
			b.addTwineKnot(mbmfVec3{x, ry, 0.001}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.036, 0.046)
		}
	}

	// End-post lashing knots where horizontal culms meet the posts.
	for _, ry := range rowYs {
		b.addTwineKnot(mbmfVec3{-half, ry, 0.0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.046, postHalf+0.024)
		b.addTwineKnot(mbmfVec3{half, ry, 0.0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.046, postHalf+0.024)
	}
}

func (b *mbmfBuilder) buildGate(length, height float64) {
	// Shiori-do arched woven bamboo garden gate hung between two rustic posts.
	half := length * 0.5
	postHalf := 0.056
	postH := height * 0.88

	// Left and right timber gate posts on stone footings.
	b.addTimberPost(-half, 0, postH, postHalf)
	b.addTimberPost(half, 0, postH, postHalf)

	gateHalfW := half - postHalf - 0.045
	if gateHalfW < 0.20 {
		gateHalfW = half * 0.72
	}
	gateBot := 0.08
	archSpringY := height * 0.68
	archRy := height - archSpringY
	frameR := 0.024

	// Vertical side stiles of the curved gate frame.
	b.addNodalCulm(mbmfVec3{-gateHalfW, gateBot, 0}, mbmfVec3{-gateHalfW, archSpringY, 0}, frameR, frameR, 8)
	b.addNodalCulm(mbmfVec3{gateHalfW, gateBot, 0}, mbmfVec3{gateHalfW, archSpringY, 0}, frameR, frameR, 8)

	// Arched curved bamboo top rail.
	b.addArchCulm(0, archSpringY, 0, gateHalfW, archRy, frameR, 14, 8)

	// Horizontal woven rails across the gate.
	railYs := []float64{
		gateBot + 0.08,
		gateBot + (archSpringY-gateBot)*0.48,
		archSpringY - 0.04,
	}
	for _, ry := range railYs {
		b.addNodalCulm(mbmfVec3{-gateHalfW - 0.015, ry, 0.018}, mbmfVec3{gateHalfW + 0.015, ry, 0.018}, 0.017, 0.017, 8)
		b.addNodalCulm(mbmfVec3{-gateHalfW - 0.015, ry, -0.018}, mbmfVec3{gateHalfW + 0.015, ry, -0.018}, 0.017, 0.017, 8)
	}

	// Vertical woven bamboo pickets clipped cleanly to the top arch curve.
	picketCount := int(math.Max(5, math.Round((gateHalfW*2)/0.14)))
	for i := 0; i < picketCount; i++ {
		t := (float64(i) + 0.5) / float64(picketCount)
		x := -gateHalfW + t*(gateHalfW*2)
		nx := x / gateHalfW
		archY := archSpringY + archRy*math.Sqrt(math.Max(0, 1.0-nx*nx))
		zOff := 0.006
		if i%2 == 1 {
			zOff = -0.006
		}
		b.addNodalCulm(mbmfVec3{x, gateBot + 0.02, zOff}, mbmfVec3{x, archY - 0.01, zOff}, 0.013, 0.012, 6)

		for _, ry := range railYs {
			if ry < archY-0.06 {
				b.addTwineKnot(mbmfVec3{x, ry, 0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.024, 0.036)
			}
		}
	}

	// Diagonal brace culm for traditional Shiori-do rigidity.
	b.addNodalCulm(
		mbmfVec3{-gateHalfW + 0.04, gateBot + 0.08, 0.022},
		mbmfVec3{gateHalfW - 0.04, archSpringY - 0.04, 0.022},
		0.015, 0.015, 6,
	)

	// Bamboo hinge rings on left post and simple latch loop on right post.
	for _, hy := range []float64{gateBot + 0.20, archSpringY - 0.14} {
		b.addTwineKnot(mbmfVec3{-half + postHalf + 0.02, hy, 0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.040, 0.048)
	}
	b.addTwineKnot(mbmfVec3{half - postHalf - 0.02, gateBot + (archSpringY-gateBot)*0.48, 0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.042, 0.050)
}

func (b *mbmfBuilder) buildPalisade(length, height float64) {
	// Tall sharpened tropical island / jungle village bamboo stockade wall.
	half := length * 0.5
	postHalf := 0.062

	// Heavy corner/end bracing posts on stone footings.
	b.addTimberPost(-half, -0.04, height*0.82, postHalf)
	b.addTimberPost(half, -0.04, height*0.82, postHalf)

	// Dense row of thick sharpened bamboo culms with organic height variation.
	culmR := 0.046
	step := culmR * 1.96
	count := int(math.Max(6, math.Round(length/step)))
	actualStep := length / float64(count)

	for i := 0; i < count; i++ {
		x := -half + (float64(i)+0.5)*actualStep
		hVar := height * b.rng.rangeF(0.88, 1.04)
		rVar := culmR * b.rng.rangeF(0.92, 1.06)
		zVar := b.rng.rangeF(-0.012, 0.012)
		b.addSharpenedCulm(mbmfVec3{x, 0, zVar}, hVar, rVar, 8)
	}

	// Heavy double horizontal lashed rails (front & back).
	railYs := []float64{height * 0.24, height * 0.64}
	railR := 0.036
	for _, ry := range railYs {
		b.addNodalCulm(mbmfVec3{-half - 0.05, ry, culmR + railR*0.75}, mbmfVec3{half + 0.05, ry, culmR + railR*0.75}, railR, railR, 8)
		b.addNodalCulm(mbmfVec3{-half - 0.05, ry, -(culmR + railR*0.75)}, mbmfVec3{half + 0.05, ry, -(culmR + railR*0.75)}, railR, railR, 8)

		knotCount := int(math.Max(4, math.Round(length/0.52)+1))
		for k := 0; k < knotCount; k++ {
			t := float64(k) / float64(knotCount-1)
			x := -half + 0.08 + t*(length-0.16)
			b.addTwineKnot(mbmfVec3{x, ry, 0}, mbmfVec3{1, 0, 0}, mbmfVec3{0, 0, 1}, 0.055, culmR+railR*1.65)
		}
	}

	// Rear diagonal buttress brace post for stockade authenticity.
	b.addNodalCulm(mbmfVec3{0, 0.02, -0.58}, mbmfVec3{0, height * 0.64, -culmR - railR}, 0.038, 0.034, 8)
	b.addStoneFooting(0, -0.58, 0.075, 0.10)
}

func (b *mbmfBuilder) buildCorner(length, height float64) {
	// 90-degree L-shaped modular Japanese garden bamboo fence corner section.
	// Wing 1 runs from (0, 0, 0) along +X to (length, 0, 0).
	// Wing 2 runs from (0, 0, 0) along +Z to (0, 0, length).
	origin := mbmfVec3{0, 0, 0}
	wingX := mbmfVec3{length, 0, 0}
	wingZ := mbmfVec3{0, 0, length}

	// Shared corner post at origin built once by wing 1.
	b.buildKenninjiPanel(origin, wingX, height, true, true)
	b.buildKenninjiPanel(origin, wingZ, height, false, true)
}

func (b *mbmfBuilder) buildRoof(length, height float64) {
	// Temple garden bamboo fence topped with a narrow cedar/bark-shingle rain-cap eave.
	half := length * 0.5
	wallH := height * 0.84
	b.buildKenninjiPanel(mbmfVec3{-half, 0, 0}, mbmfVec3{half, 0, 0}, wallH, true, true)

	// Extend end posts upward to support the rain-cap ridge beam.
	postHalf := 0.052
	ridgeY := height
	eaveY := wallH + 0.06
	overhangX := 0.22
	halfRoofZ := 0.28

	b.timber.addBox(mbmfVec3{-half, (wallH + ridgeY) * 0.5, 0}, postHalf, (ridgeY-wallH)*0.5, postHalf)
	b.timber.addBox(mbmfVec3{half, (wallH + ridgeY) * 0.5, 0}, postHalf, (ridgeY-wallH)*0.5, postHalf)

	// Ridge beam running the full roof span.
	roofHalfX := half + overhangX
	b.timber.addBox(mbmfVec3{0, ridgeY - 0.03, 0}, roofHalfX, 0.032, 0.042)

	// Two pitched cedar shingle roof slopes (+Z and -Z).
	slopeLen := math.Hypot(halfRoofZ, ridgeY-eaveY)
	slopeThick := 0.026
	for _, side := range []float64{1.0, -1.0} {
		midY := (ridgeY + eaveY) * 0.5
		midZ := side * halfRoofZ * 0.5
		alongSlope := mbmfUnit(mbmfVec3{0, eaveY - ridgeY, side * halfRoofZ})
		normal := mbmfUnit(mbmfVec3{0, halfRoofZ, side * (ridgeY - eaveY)})
		u := mbmfVec3{1, 0, 0}
		b.timber.addOrientedBox(mbmfVec3{0, midY, midZ}, u, normal, alongSlope, roofHalfX, slopeThick*0.5, slopeLen*0.52)

		// Layered bark-shingle fascia trim strips for silhouette depth.
		for _, frac := range []float64{0.35, 0.72} {
			sy := ridgeY + (eaveY-ridgeY)*frac + 0.010
			sz := side * halfRoofZ * frac
			b.timber.addOrientedBox(mbmfVec3{0, sy, sz}, u, normal, alongSlope, roofHalfX*0.99, 0.008, slopeLen*0.18)
		}
	}

	// Decorative bamboo ridge cap cylinder on the very top.
	b.addNodalCulm(mbmfVec3{-roofHalfX - 0.02, ridgeY + 0.025, 0}, mbmfVec3{roofHalfX + 0.02, ridgeY + 0.025, 0}, 0.034, 0.034, 10)

	// Under-eave rafters supporting the overhang.
	rafterCount := int(math.Max(3, math.Round(length/0.55)+1))
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rx := -half + t*length
		b.timber.addBox(mbmfVec3{rx, eaveY - 0.01, 0}, 0.020, 0.022, halfRoofZ*0.86)
	}
}

// --- Scene assembly & GLB output ---

func mbmfBuildScene(opts mbmfOptions) (*scenemodel.Built, mbmfResult, error) {
	defLen, defH := mbmfPresetDefaults(opts.preset)
	length := opts.length
	if length == 0 {
		length = defLen
	}
	fenceH := opts.fenceHeight
	if fenceH == 0 {
		fenceH = defH
	}

	b := mbmfNewBuilder(opts.knots, opts.seed)
	switch opts.preset {
	case mbmfPresetKenninji:
		b.buildKenninji(length, fenceH)
	case mbmfPresetYotsume:
		b.buildYotsume(length, fenceH)
	case mbmfPresetGate:
		b.buildGate(length, fenceH)
	case mbmfPresetPalisade:
		b.buildPalisade(length, fenceH)
	case mbmfPresetCorner:
		b.buildCorner(length, fenceH)
	case mbmfPresetRoof:
		b.buildRoof(length, fenceH)
	default:
		return nil, mbmfResult{}, fmt.Errorf("gen mesh bamboofence: unknown style %q", opts.preset)
	}

	pal := mbmfPaletteForFinish(opts.finish)
	type mbmfSlot struct {
		spec mbmfMaterialSpec
		sub  *mbmfSubmesh
	}
	slots := []mbmfSlot{
		{spec: pal.culm, sub: b.culm},
		{spec: pal.node, sub: b.node},
		{spec: pal.twine, sub: b.twine},
		{spec: pal.timber, sub: b.timber},
		{spec: pal.footing, sub: b.footing},
	}

	// Apply uniform scale and ground cleanly on Y=0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for i := range sl.sub.positions {
			if opts.scale != 1.0 {
				sl.sub.positions[i].X = float32(float64(sl.sub.positions[i].X) * opts.scale)
				sl.sub.positions[i].Y = float32(float64(sl.sub.positions[i].Y) * opts.scale)
				sl.sub.positions[i].Z = float32(float64(sl.sub.positions[i].Z) * opts.scale)
			}
			y := float64(sl.sub.positions[i].Y)
			if y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32 = 1
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		mat := scenemodel.Material{
			Name: sl.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.spec.color[0]),
				Y: float32(sl.spec.color[1]),
				Z: float32(sl.spec.color[2]),
				W: 1.0,
			},
			Roughness: sl.spec.roughness,
			Metallic:  sl.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		nextID++
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.sub.positions {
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
		return nil, mbmfResult{}, errors.New("gen mesh bamboofence: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bamboo_fence")
	if err := root.AddChild(node); err != nil {
		return nil, mbmfResult{}, fmt.Errorf("gen mesh bamboofence: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bamboo_fence": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bamboo_fence",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mbmfResult{
		Preset:      opts.preset,
		Finish:      opts.finish,
		Scale:       opts.scale,
		Length:      length * opts.scale,
		FenceHeight: fenceH * opts.scale,
		Knots:       opts.knots,
		Seed:        opts.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbmfCleanVec3(bMin),
		BoundsMax:   mbmfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbmfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mbmfWriteGLB(outPath string, opts mbmfOptions) (mbmfResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbmfResult{}, errors.New("gen mesh bamboofence: output path is required")
	}
	built, rep, err := mbmfBuildScene(opts)
	if err != nil {
		return mbmfResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbmfResult{}, fmt.Errorf("gen mesh bamboofence: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbmfResult{}, fmt.Errorf("gen mesh bamboofence: mkdir: %w", err)
	}
	if err := mbmfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbmfResult{}, fmt.Errorf("gen mesh bamboofence: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbmfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbamboofence-*.tmp")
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
