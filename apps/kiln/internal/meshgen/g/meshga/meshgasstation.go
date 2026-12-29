package meshga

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
	mgsstStyleModern  = "modern"
	mgsstStyleRetro   = "retro"
	mgsstStyleOutpost = "outpost"

	mgsstMatStandard  = "standard"
	mgsstMatCorporate = "corporate"
	mgsstMatDesert    = "desert"
	mgsstMatWeathered = "weathered"

	mgsstDefaultStyle    = mgsstStyleModern
	mgsstDefaultLength   = 18.0
	mgsstDefaultWidth    = 10.0
	mgsstDefaultHeight   = 5.6
	mgsstDefaultIslands  = 2
	mgsstDefaultLit      = true
	mgsstDefaultMaterial = ""
	mgsstDefaultSeed     = int64(1)

	mgsstMinLength  = 8.0
	mgsstMaxLength  = 48.0
	mgsstMinWidth   = 5.0
	mgsstMaxWidth   = 28.0
	mgsstMinHeight  = 3.8
	mgsstMaxHeight  = 10.0
	mgsstMinIslands = 1
	mgsstMaxIslands = 3
)

var MeshgasstationCommand = &clikit.Command{
	Name:    "meshgasstation",
	Summary: "Generate procedural roadside gas station canopy and refueling island GLBs (modern, retro, outpost)",
	Define:  mgsstDefine,
}

type mgsstOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Islands  int
	Lit      bool
	Material string
	Seed     int64
}

type mgsstReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Islands     int        `json:"islands"`
	Pumps       int        `json:"pumps"`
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

type mgsstResult struct {
	clikit.Result
	mgsstReport
}

func mgsstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		islands  int
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgsstDefaultStyle, "gas station canopy `style`: modern, retro, or outpost; kiln gen kit gasstation makes separate pumps, price pylons and workshop props and a whole service station, with an optional scene")
	fs.Float64Var(&length, "length", mgsstDefaultLength, "overall canopy span length along X in `meters` (8.0..48.0)")
	fs.Float64Var(&width, "width", mgsstDefaultWidth, "overall canopy drive-through width along Z in `meters` (5.0..28.0)")
	fs.Float64Var(&height, "height", mgsstDefaultHeight, "overall canopy roofline height along Y in `meters` (3.8..10.0)")
	fs.IntVar(&islands, "islands", mgsstDefaultIslands, "number of refueling pump `islands` under the canopy (1..3)")
	fs.BoolVar(&lit, "lit", mgsstDefaultLit, "enable recessed under-canopy LED fixtures, fascia strip lighting, and pump display glow")
	fs.StringVar(&material, "material", mgsstDefaultMaterial, "colorway `preset`: standard, corporate, desert, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgsstDefaultSeed, "deterministic PRNG `seed` for fixture and accessory variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gasstation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gasstation needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mgsstValidStyle(styleNorm) {
			return clikit.Usagef("-style must be modern, retro, or outpost, got %q", style)
		}
		if !mgsstInRange(length, mgsstMinLength, mgsstMaxLength) {
			return clikit.Usagef("-length must be finite and in [%.1f, %.1f], got %v", mgsstMinLength, mgsstMaxLength, length)
		}
		if !mgsstInRange(width, mgsstMinWidth, mgsstMaxWidth) {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mgsstMinWidth, mgsstMaxWidth, width)
		}
		if !mgsstInRange(height, mgsstMinHeight, mgsstMaxHeight) {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mgsstMinHeight, mgsstMaxHeight, height)
		}
		if islands < mgsstMinIslands || islands > mgsstMaxIslands {
			return clikit.Usagef("-islands must be in [%d, %d], got %d", mgsstMinIslands, mgsstMaxIslands, islands)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm != "" && !mgsstValidMaterial(matNorm) {
			return clikit.Usagef("-material must be standard, corporate, desert, or weathered, got %q", material)
		}

		opts := mgsstOptions{
			Style:    styleNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Islands:  islands,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mgsstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgsstResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgasstation"},
			mgsstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, islands=%d, pumps=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Islands, rep.Pumps, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgsstValidStyle(s string) bool {
	switch s {
	case mgsstStyleModern, mgsstStyleRetro, mgsstStyleOutpost:
		return true
	default:
		return false
	}
}

func mgsstValidMaterial(m string) bool {
	switch m {
	case mgsstMatStandard, mgsstMatCorporate, mgsstMatDesert, mgsstMatWeathered:
		return true
	default:
		return false
	}
}

func mgsstResolveMaterial(style, mat string) string {
	if mat != "" {
		return mat
	}
	switch style {
	case mgsstStyleRetro:
		return mgsstMatDesert
	case mgsstStyleOutpost:
		return mgsstMatWeathered
	default:
		return mgsstMatCorporate
	}
}

func mgsstInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func mgsstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgsstRNG struct {
	state uint64
}

func mgsstNewRNG(seed int64) *mgsstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgsstRNG{state: s}
}

func (r *mgsstRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgsstRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgsstRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math & Submesh Primitives
// -----------------------------------------------------------------------------

type mgsstV3 [3]float64

func mgsstAdd(a, b mgsstV3) mgsstV3           { return mgsstV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mgsstSub(a, b mgsstV3) mgsstV3           { return mgsstV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mgsstScale(a mgsstV3, s float64) mgsstV3 { return mgsstV3{a[0] * s, a[1] * s, a[2] * s} }
func mgsstDot(a, b mgsstV3) float64           { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mgsstCross(a, b mgsstV3) mgsstV3 {
	return mgsstV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mgsstLen(a mgsstV3) float64 { return math.Sqrt(mgsstDot(a, a)) }
func mgsstNorm(a mgsstV3) mgsstV3 {
	l := mgsstLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mgsstV3{0, 1, 0}
	}
	return mgsstScale(a, 1.0/l)
}

func mgsstBasisFromDir(dir mgsstV3) (mgsstV3, mgsstV3, mgsstV3) {
	t := mgsstNorm(dir)
	ref := mgsstV3{0, 1, 0}
	if math.Abs(mgsstDot(t, ref)) > 0.92 {
		ref = mgsstV3{1, 0, 0}
	}
	u := mgsstNorm(mgsstCross(ref, t))
	v := mgsstNorm(mgsstCross(t, u))
	return t, u, v
}

type mgsstMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgsstParts struct {
	canopyShell   *mgsstMesh
	brandFascia   *mgsstMesh
	darkSteel     *mgsstMesh
	columnClad    *mgsstMesh
	concrete      *mgsstMesh
	bollardYellow *mgsstMesh
	pumpBody      *mgsstMesh
	chrome        *mgsstMesh
	rubber        *mgsstMesh
	darkGlass     *mgsstMesh
	ledCeiling    *mgsstMesh
	ledFascia     *mgsstMesh
	pumpGlow      *mgsstMesh
}

func mgsstNewParts() *mgsstParts {
	return &mgsstParts{
		canopyShell:   &mgsstMesh{},
		brandFascia:   &mgsstMesh{},
		darkSteel:     &mgsstMesh{},
		columnClad:    &mgsstMesh{},
		concrete:      &mgsstMesh{},
		bollardYellow: &mgsstMesh{},
		pumpBody:      &mgsstMesh{},
		chrome:        &mgsstMesh{},
		rubber:        &mgsstMesh{},
		darkGlass:     &mgsstMesh{},
		ledCeiling:    &mgsstMesh{},
		ledFascia:     &mgsstMesh{},
		pumpGlow:      &mgsstMesh{},
	}
}

func (p *mgsstParts) allMeshes() []*mgsstMesh {
	return []*mgsstMesh{
		p.canopyShell, p.brandFascia, p.darkSteel, p.columnClad,
		p.concrete, p.bollardYellow, p.pumpBody, p.chrome,
		p.rubber, p.darkGlass, p.ledCeiling, p.ledFascia, p.pumpGlow,
	}
}

func (m *mgsstMesh) addVert(p, n mgsstV3, u, v float64) uint32 {
	n = mgsstNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgsstMesh) addTriFlat(p0, p1, p2 mgsstV3, uv0, uv1, uv2 [2]float64) {
	n := mgsstCross(mgsstSub(p1, p0), mgsstSub(p2, p0))
	if mgsstLen(n) < 1e-12 {
		return
	}
	n = mgsstNorm(n)
	i0 := m.addVert(p0, n, uv0[0], uv0[1])
	i1 := m.addVert(p1, n, uv1[0], uv1[1])
	i2 := m.addVert(p2, n, uv2[0], uv2[1])
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mgsstMesh) addQuadFlat(p0, p1, p2, p3 mgsstV3, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mgsstSub(p1, p0)
	e2 := mgsstSub(p2, p0)
	n := mgsstCross(e1, e2)
	if mgsstLen(n) < 1e-12 {
		e2 = mgsstSub(p3, p0)
		n = mgsstCross(e1, e2)
		if mgsstLen(n) < 1e-12 {
			return
		}
	}
	n = mgsstNorm(n)
	i0 := m.addVert(p0, n, uv0[0], uv0[1])
	i1 := m.addVert(p1, n, uv1[0], uv1[1])
	i2 := m.addVert(p2, n, uv2[0], uv2[1])
	i3 := m.addVert(p3, n, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mgsstMesh) addOrientedBox(center, ax, ay, az, halfExt mgsstV3) {
	if halfExt[0] < 1e-6 || halfExt[1] < 1e-6 || halfExt[2] < 1e-6 {
		return
	}
	ax = mgsstNorm(ax)
	ay = mgsstNorm(ay)
	az = mgsstNorm(az)

	sx := mgsstScale(ax, halfExt[0])
	sy := mgsstScale(ay, halfExt[1])
	sz := mgsstScale(az, halfExt[2])

	pt := func(ix, iy, iz float64) mgsstV3 {
		return mgsstAdd(center, mgsstAdd(mgsstAdd(mgsstScale(sx, ix), mgsstScale(sy, iy)), mgsstScale(sz, iz)))
	}

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Z face
	m.addQuadFlat(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), u00, u10, u11, u01)
	// -Z face
	m.addQuadFlat(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), u00, u10, u11, u01)
	// +X face
	m.addQuadFlat(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u00, u10, u11, u01)
	// -X face
	m.addQuadFlat(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), u00, u10, u11, u01)
	// +Y face
	m.addQuadFlat(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), u00, u10, u11, u01)
	// -Y face
	m.addQuadFlat(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), u00, u10, u11, u01)
}

func (m *mgsstMesh) addBox(center, halfExt mgsstV3) {
	m.addOrientedBox(center, mgsstV3{1, 0, 0}, mgsstV3{0, 1, 0}, mgsstV3{0, 0, 1}, halfExt)
}

func (m *mgsstMesh) addBoxMinMax(minP, maxP mgsstV3) {
	c := mgsstV3{(minP[0] + maxP[0]) * 0.5, (minP[1] + maxP[1]) * 0.5, (minP[2] + maxP[2]) * 0.5}
	h := mgsstV3{math.Abs(maxP[0]-minP[0]) * 0.5, math.Abs(maxP[1]-minP[1]) * 0.5, math.Abs(maxP[2]-minP[2]) * 0.5}
	m.addBox(c, h)
}

// addSlopedSlab builds a box-like slab along X in [x0, x1] and Z in [z0, z1] whose
// top and bottom Y vary linearly between z0 (yBotBack..yTopBack) and z1 (yBotFront..yTopFront).
func (m *mgsstMesh) addSlopedSlab(x0, x1, z0, z1, yBotBack, yTopBack, yBotFront, yTopFront float64) {
	if x1 <= x0+1e-6 || z1 <= z0+1e-6 {
		return
	}
	b00 := mgsstV3{x0, yBotBack, z0}
	b10 := mgsstV3{x1, yBotBack, z0}
	b11 := mgsstV3{x1, yBotFront, z1}
	b01 := mgsstV3{x0, yBotFront, z1}

	t00 := mgsstV3{x0, yTopBack, z0}
	t10 := mgsstV3{x1, yTopBack, z0}
	t11 := mgsstV3{x1, yTopFront, z1}
	t01 := mgsstV3{x0, yTopFront, z1}

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// Front (+Z)
	m.addQuadFlat(b01, b11, t11, t01, u00, u10, u11, u01)
	// Back (-Z)
	m.addQuadFlat(b10, b00, t00, t10, u00, u10, u11, u01)
	// Right (+X)
	m.addQuadFlat(b11, b10, t10, t11, u00, u10, u11, u01)
	// Left (-X)
	m.addQuadFlat(b00, b01, t01, t00, u00, u10, u11, u01)
	// Top (+Y)
	m.addQuadFlat(t01, t11, t10, t00, u00, u10, u11, u01)
	// Bottom (-Y)
	m.addQuadFlat(b00, b10, b11, b01, u00, u10, u11, u01)
}

func (m *mgsstMesh) addCylinder(a, b mgsstV3, rA, rB float64, segs int, capA, capB bool) {
	dir := mgsstSub(b, a)
	length := mgsstLen(dir)
	if length < 1e-6 || segs < 3 || (rA < 1e-6 && rB < 1e-6) {
		return
	}
	t, u, v := mgsstBasisFromDir(dir)
	slope := (rA - rB) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgsstAdd(mgsstScale(u, ca), mgsstScale(v, sa))
		n := mgsstNorm(mgsstAdd(radial, mgsstScale(t, slope)))
		pA := mgsstAdd(a, mgsstScale(radial, rA))
		pB := mgsstAdd(b, mgsstScale(radial, rB))
		uf := float64(i) / float64(segs)
		m.addVert(pA, n, uf, 0)
		m.addVert(pB, n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if capA && rA > 1e-6 {
		nA := mgsstScale(t, -1)
		cIdx := m.addVert(a, nA, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgsstAdd(mgsstScale(u, ca), mgsstScale(v, sa))
			m.addVert(mgsstAdd(a, mgsstScale(radial, rA)), nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capB && rB > 1e-6 {
		nB := t
		cIdx := m.addVert(b, nB, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgsstAdd(mgsstScale(u, ca), mgsstScale(v, sa))
			m.addVert(mgsstAdd(b, mgsstScale(radial, rB)), nB, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mgsstMesh) addDome(center mgsstV3, radius float64, segs, rings int) {
	if radius < 1e-6 || segs < 4 || rings < 2 {
		return
	}
	baseIdx := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		phi := 0.5 * math.Pi * float64(r) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		for s := 0; s <= segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mgsstV3{cp * ct, sp, cp * st}
			p := mgsstAdd(center, mgsstScale(n, radius))
			m.addVert(p, n, float64(s)/float64(segs), float64(r)/float64(rings))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i2, i1, i1, i2, i3)
		}
	}
}

func (m *mgsstMesh) addSphere(center mgsstV3, rx, ry, rz float64, segs, rings int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 || segs < 6 || rings < 4 {
		return
	}
	baseIdx := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		phi := -0.5*math.Pi + math.Pi*float64(r)/float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		for s := 0; s <= segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mgsstV3{center[0] + rx*cp*ct, center[1] + ry*sp, center[2] + rz*cp*st}
			n := mgsstNorm(mgsstV3{cp * ct / rx, sp / ry, cp * st / rz})
			m.addVert(p, n, float64(s)/float64(segs), float64(r)/float64(rings))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i2, i1, i1, i2, i3)
		}
	}
}

// addStadium builds a rounded-end concrete curb island centered at (cx, yBot..yTop, cz),
// with total X width = widthX and total Z length = lenZ (lenZ >= widthX).
func (m *mgsstMesh) addStadium(cx, cz, yBot, yTop, widthX, lenZ float64, arcSegs int) {
	if widthX < 1e-4 || lenZ < widthX || yTop <= yBot+1e-6 || arcSegs < 4 {
		return
	}
	r := widthX * 0.5
	straightHalf := (lenZ - widthX) * 0.5
	pts := make([][2]float64, 0, 2*(arcSegs+1))
	// Front semicircle (+Z), from +X to -X
	for i := 0; i <= arcSegs; i++ {
		ang := math.Pi * float64(i) / float64(arcSegs)
		pts = append(pts, [2]float64{cx + r*math.Cos(ang), cz + straightHalf + r*math.Sin(ang)})
	}
	// Back semicircle (-Z), from -X to +X
	for i := 0; i <= arcSegs; i++ {
		ang := math.Pi + math.Pi*float64(i)/float64(arcSegs)
		pts = append(pts, [2]float64{cx + r*math.Cos(ang), cz - straightHalf + r*math.Sin(ang)})
	}

	n := len(pts)
	// Side perimeter walls
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mgsstV3{pts[i][0], yBot, pts[i][1]}
		p1 := mgsstV3{pts[j][0], yBot, pts[j][1]}
		p2 := mgsstV3{pts[j][0], yTop, pts[j][1]}
		p3 := mgsstV3{pts[i][0], yTop, pts[i][1]}
		if mgsstLen(mgsstSub(p1, p0)) < 1e-6 {
			continue
		}
		m.addQuadFlat(p0, p3, p2, p1, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	}

	// Top cap (fan from center)
	topCenter := m.addVert(mgsstV3{cx, yTop, cz}, mgsstV3{0, 1, 0}, 0.5, 0.5)
	topRing := make([]uint32, n)
	for i := 0; i < n; i++ {
		topRing[i] = m.addVert(mgsstV3{pts[i][0], yTop, pts[i][1]}, mgsstV3{0, 1, 0},
			0.5+(pts[i][0]-cx)/widthX, 0.5+(pts[i][1]-cz)/lenZ)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, topCenter, topRing[j], topRing[i])
	}

	// Bottom cap (fan from center)
	botCenter := m.addVert(mgsstV3{cx, yBot, cz}, mgsstV3{0, -1, 0}, 0.5, 0.5)
	botRing := make([]uint32, n)
	for i := 0; i < n; i++ {
		botRing[i] = m.addVert(mgsstV3{pts[i][0], yBot, pts[i][1]}, mgsstV3{0, -1, 0},
			0.5+(pts[i][0]-cx)/widthX, 0.5+(pts[i][1]-cz)/lenZ)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, botCenter, botRing[i], botRing[j])
	}
}

// addFlutedColumn builds a vertical fluted cylindrical steel column with sculpted vertical grooves.
func (m *mgsstMesh) addFlutedColumn(cx, cz, y0, y1, rBot, rTop, fluteDepth float64, flutes int) {
	if y1 <= y0+1e-6 || flutes < 4 {
		return
	}
	segs := flutes * 4
	ptsBot := make([]mgsstV3, segs)
	ptsTop := make([]mgsstV3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		fluteWave := 0.5 * (1.0 - math.Cos(float64(flutes)*ang))
		rb := rBot - fluteDepth*fluteWave
		rt := rTop - fluteDepth*fluteWave
		ca, sa := math.Cos(ang), math.Sin(ang)
		ptsBot[i] = mgsstV3{cx + rb*ca, y0, cz + rb*sa}
		ptsTop[i] = mgsstV3{cx + rt*ca, y1, cz + rt*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuadFlat(ptsBot[i], ptsTop[i], ptsTop[j], ptsBot[j],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// addIBeam builds a vertical steel H/I-beam column from y0 to y1 centered at (cx, cz).
func (m *mgsstMesh) addIBeam(cx, cz, y0, y1, widthX, depthZ, flangeT, webT float64) {
	if y1 <= y0+1e-6 {
		return
	}
	// Front flange (+Z)
	m.addBoxMinMax(mgsstV3{cx - widthX*0.5, y0, cz + depthZ*0.5 - flangeT}, mgsstV3{cx + widthX*0.5, y1, cz + depthZ*0.5})
	// Back flange (-Z)
	m.addBoxMinMax(mgsstV3{cx - widthX*0.5, y0, cz - depthZ*0.5}, mgsstV3{cx + widthX*0.5, y1, cz - depthZ*0.5 + flangeT})
	// Center web
	m.addBoxMinMax(mgsstV3{cx - webT*0.5, y0, cz - depthZ*0.5 + flangeT}, mgsstV3{cx + webT*0.5, y1, cz + depthZ*0.5 - flangeT})
}

// addTube sweeps a circular tube of radius r along a 3D polyline.
func (m *mgsstMesh) addTube(pts []mgsstV3, radius float64, segs int) {
	if len(pts) < 2 || radius < 1e-6 || segs < 4 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
	}
}

// addBeamBetween connects two 3D points with a rectangular structural beam of half-extents (hx, hy).
func (m *mgsstMesh) addBeamBetween(a, b mgsstV3, halfW, halfH float64) {
	dir := mgsstSub(b, a)
	l := mgsstLen(dir)
	if l < 1e-6 {
		return
	}
	t, u, v := mgsstBasisFromDir(dir)
	mid := mgsstScale(mgsstAdd(a, b), 0.5)
	m.addOrientedBox(mid, u, v, t, mgsstV3{halfW, halfH, l * 0.5})
}

// -----------------------------------------------------------------------------
// Canopy Geometry Builders (Modern, Retro, Outpost)
// -----------------------------------------------------------------------------

// mgsstCanopyY returns the underside soffit Y at a given Z coordinate for the chosen style.
func mgsstCanopySoffitY(opts mgsstOptions, z float64) float64 {
	halfW := opts.Width * 0.5
	t := 0.5
	if halfW > 1e-6 {
		t = mgsstClamp((z+halfW)/(2.0*halfW), 0, 1)
	}
	switch opts.Style {
	case mgsstStyleRetro:
		// Swept mid-century upward tilt toward front (+Z)
		return (opts.Height - 1.05) + t*0.85
	case mgsstStyleOutpost:
		// Industrial shed slope: higher at front (+Z), lower at rear (-Z)
		return (opts.Height - 0.90) + t*0.55
	default:
		// Modern flat soffit
		return opts.Height - 0.95
	}
}

func mgsstBuildModernCanopy(p *mgsstParts, opts mgsstOptions, rng *mgsstRNG) {
	halfL := opts.Length * 0.5
	halfW := opts.Width * 0.5
	soffitY := opts.Height - 0.95
	topY := opts.Height
	deckThick := topY - soffitY

	// Main recessed white aluminum soffit ceiling & structural core deck
	p.canopyShell.addBoxMinMax(
		mgsstV3{-halfL + 0.08, soffitY, -halfW + 0.08},
		mgsstV3{halfL - 0.08, topY - 0.06, halfW - 0.08},
	)

	// Soffit architectural panel seam ribs along Z
	seamCount := int(math.Max(4, math.Round(opts.Length/2.2)))
	for i := 1; i < seamCount; i++ {
		sx := -halfL + opts.Length*float64(i)/float64(seamCount)
		p.darkSteel.addBoxMinMax(
			mgsstV3{sx - 0.015, soffitY - 0.015, -halfW + 0.25},
			mgsstV3{sx + 0.015, soffitY + 0.005, halfW - 0.25},
		)
	}

	// Perimeter fascia cladding (colored brand stripe wrapping all 4 sides)
	fasciaOut := 0.14
	stripeBot := soffitY + deckThick*0.18
	stripeTop := topY - deckThick*0.16
	// Front & back brand fascia bands
	p.brandFascia.addBoxMinMax(mgsstV3{-halfL - fasciaOut, stripeBot, halfW - 0.04}, mgsstV3{halfL + fasciaOut, stripeTop, halfW + fasciaOut})
	p.brandFascia.addBoxMinMax(mgsstV3{-halfL - fasciaOut, stripeBot, -halfW - fasciaOut}, mgsstV3{halfL + fasciaOut, stripeTop, -halfW + 0.04})
	// Left & right brand fascia bands
	p.brandFascia.addBoxMinMax(mgsstV3{-halfL - fasciaOut, stripeBot, -halfW - fasciaOut}, mgsstV3{-halfL + 0.04, stripeTop, halfW + fasciaOut})
	p.brandFascia.addBoxMinMax(mgsstV3{halfL - 0.04, stripeBot, -halfW - fasciaOut}, mgsstV3{halfL + fasciaOut, stripeTop, halfW + fasciaOut})

	// Upper & lower brushed aluminum/chrome fascia trim rails
	railH := 0.12
	for _, ry := range []float64{soffitY, topY - railH} {
		rOut := fasciaOut + 0.03
		p.chrome.addBoxMinMax(mgsstV3{-halfL - rOut, ry, halfW - 0.02}, mgsstV3{halfL + rOut, ry + railH, halfW + rOut})
		p.chrome.addBoxMinMax(mgsstV3{-halfL - rOut, ry, -halfW - rOut}, mgsstV3{halfL + rOut, ry + railH, -halfW + 0.02})
		p.chrome.addBoxMinMax(mgsstV3{-halfL - rOut, ry, -halfW - rOut}, mgsstV3{-halfL + 0.02, ry + railH, halfW + rOut})
		p.chrome.addBoxMinMax(mgsstV3{halfL - 0.02, ry, -halfW - rOut}, mgsstV3{halfL + rOut, ry + railH, halfW + rOut})
	}

	// Continuous glowing LED accent strip along all 4 fascia faces
	ledMidY := soffitY + deckThick*0.42
	ledHalfH := 0.045
	ledOut := fasciaOut + 0.035
	p.ledFascia.addBoxMinMax(mgsstV3{-halfL - ledOut, ledMidY - ledHalfH, halfW + fasciaOut - 0.01}, mgsstV3{halfL + ledOut, ledMidY + ledHalfH, halfW + ledOut})
	p.ledFascia.addBoxMinMax(mgsstV3{-halfL - ledOut, ledMidY - ledHalfH, -halfW - ledOut}, mgsstV3{halfL + ledOut, ledMidY + ledHalfH, -halfW - fasciaOut + 0.01})
	p.ledFascia.addBoxMinMax(mgsstV3{-halfL - ledOut, ledMidY - ledHalfH, -halfW - ledOut}, mgsstV3{-halfL - fasciaOut + 0.01, ledMidY + ledHalfH, halfW + ledOut})
	p.ledFascia.addBoxMinMax(mgsstV3{halfL + fasciaOut - 0.01, ledMidY - ledHalfH, -halfW - ledOut}, mgsstV3{halfL + ledOut, ledMidY + ledHalfH, halfW + ledOut})

	// Rooftop parapet coping & service hatches / rainwater scupper boxes
	parapetH := 0.14
	p.darkSteel.addBoxMinMax(mgsstV3{-halfL + 0.1, topY - 0.04, halfW - 0.25}, mgsstV3{halfL - 0.1, topY + parapetH, halfW - 0.05})
	p.darkSteel.addBoxMinMax(mgsstV3{-halfL + 0.1, topY - 0.04, -halfW + 0.05}, mgsstV3{halfL - 0.1, topY + parapetH, -halfW + 0.25})
	p.darkSteel.addBoxMinMax(mgsstV3{-halfL + 0.05, topY - 0.04, -halfW + 0.05}, mgsstV3{-halfL + 0.25, topY + parapetH, halfW - 0.05})
	p.darkSteel.addBoxMinMax(mgsstV3{halfL - 0.25, topY - 0.04, -halfW + 0.05}, mgsstV3{halfL - 0.05, topY + parapetH, halfW - 0.05})

	// Rooftop electrical junction & ventilation units (seed-varied positions)
	ventCount := 2 + int(rng.nextU64()%2)
	for i := 0; i < ventCount; i++ {
		vx := -halfL*0.55 + opts.Length*0.55*float64(i)/math.Max(1, float64(ventCount-1)) + rng.rangeF(-0.35, 0.35)
		vz := rng.rangeF(-halfW*0.35, halfW*0.35)
		p.darkSteel.addBoxMinMax(mgsstV3{vx - 0.42, topY - 0.04, vz - 0.32}, mgsstV3{vx + 0.42, topY + 0.24, vz + 0.32})
	}

	// Recessed under-canopy ceiling LED fixtures grid
	colsX := int(mgsstClamp(math.Round(opts.Length/4.2), 2, 10))
	rowsZ := int(mgsstClamp(math.Round(opts.Width/4.2), 2, 6))
	for ix := 0; ix < colsX; ix++ {
		fx := -halfL*0.76 + (opts.Length*0.76)*float64(ix)/math.Max(1, float64(colsX-1))
		if colsX == 1 {
			fx = 0
		}
		for iz := 0; iz < rowsZ; iz++ {
			fz := -halfW*0.66 + (opts.Width*0.66)*float64(iz)/math.Max(1, float64(rowsZ-1))
			if rowsZ == 1 {
				fz = 0
			}
			// Recessed dark housing bezel
			p.darkSteel.addBoxMinMax(mgsstV3{fx - 0.42, soffitY - 0.045, fz - 0.28}, mgsstV3{fx + 0.42, soffitY + 0.01, fz + 0.28})
			// Glowing LED diffuser panel
			p.ledCeiling.addBoxMinMax(mgsstV3{fx - 0.35, soffitY - 0.055, fz - 0.21}, mgsstV3{fx + 0.35, soffitY - 0.015, fz + 0.21})
		}
	}

	// Highway clearance sign board hanging below front fascia center
	signW := math.Min(2.1, opts.Length*0.18)
	p.brandFascia.addBoxMinMax(mgsstV3{-signW * 0.5, soffitY - 0.36, halfW + fasciaOut - 0.04}, mgsstV3{signW * 0.5, soffitY - 0.02, halfW + fasciaOut + 0.04})
	p.chrome.addBoxMinMax(mgsstV3{-signW*0.5 - 0.03, soffitY - 0.38, halfW + fasciaOut - 0.05}, mgsstV3{signW*0.5 + 0.03, soffitY - 0.34, halfW + fasciaOut + 0.05})
}

func mgsstBuildRetroCanopy(p *mgsstParts, opts mgsstOptions, rng *mgsstRNG) {
	halfL := opts.Length * 0.5
	halfW := opts.Width * 0.5

	yBotBack := opts.Height - 1.05
	yBotFront := opts.Height - 0.20
	yTopBack := yBotBack + 0.42
	yTopFront := yBotFront + 0.72 // Swept Googie airfoil profile thicker at the leading highway edge

	// Main sloped mid-century awning deck
	p.canopyShell.addSlopedSlab(-halfL, halfL, -halfW, halfW, yBotBack, yTopBack, yBotFront, yTopFront)

	// Exposed underside structural steel ribs running front-to-back
	ribCount := int(mgsstClamp(math.Round(opts.Length/2.6), 4, 16))
	for i := 0; i <= ribCount; i++ {
		rx := -halfL + 0.35 + (opts.Length-0.70)*float64(i)/float64(ribCount)
		p.darkSteel.addSlopedSlab(rx-0.05, rx+0.05, -halfW+0.15, halfW-0.15,
			yBotBack-0.14, yBotBack+0.02, yBotFront-0.14, yBotFront+0.02)
	}

	// Colored retro enamel fascia skirt wrapping front, back, and tapered sides
	fasciaPad := 0.12
	// Front leading fascia (tallest)
	p.brandFascia.addBoxMinMax(
		mgsstV3{-halfL - fasciaPad, yBotFront - 0.04, halfW - 0.02},
		mgsstV3{halfL + fasciaPad, yTopFront + 0.04, halfW + fasciaPad},
	)
	// Rear trailing fascia
	p.brandFascia.addBoxMinMax(
		mgsstV3{-halfL - fasciaPad, yBotBack - 0.04, -halfW - fasciaPad},
		mgsstV3{halfL + fasciaPad, yTopBack + 0.04, -halfW + 0.02},
	)
	// Tapered left & right side fascia plates
	p.brandFascia.addSlopedSlab(-halfL-fasciaPad, -halfL+0.02, -halfW-fasciaPad, halfW+fasciaPad,
		yBotBack-0.04, yTopBack+0.04, yBotFront-0.04, yTopFront+0.04)
	p.brandFascia.addSlopedSlab(halfL-0.02, halfL+fasciaPad, -halfW-fasciaPad, halfW+fasciaPad,
		yBotBack-0.04, yTopBack+0.04, yBotFront-0.04, yTopFront+0.04)

	// Twin horizontal chrome speed-stripes along front & sides
	for _, frac := range []float64{0.28, 0.72} {
		fyF := yBotFront + (yTopFront-yBotFront)*frac
		fyB := yBotBack + (yTopBack-yBotBack)*frac
		p.chrome.addBoxMinMax(
			mgsstV3{-halfL - fasciaPad - 0.04, fyF - 0.035, halfW + fasciaPad - 0.01},
			mgsstV3{halfL + fasciaPad + 0.04, fyF + 0.035, halfW + fasciaPad + 0.05},
		)
		p.chrome.addSlopedSlab(-halfL-fasciaPad-0.04, -halfL-fasciaPad+0.01, -halfW-fasciaPad, halfW+fasciaPad+0.04,
			fyB-0.03, fyB+0.03, fyF-0.03, fyF+0.03)
		p.chrome.addSlopedSlab(halfL+fasciaPad-0.01, halfL+fasciaPad+0.04, -halfW-fasciaPad, halfW+fasciaPad+0.04,
			fyB-0.03, fyB+0.03, fyF-0.03, fyF+0.03)
	}

	// Glowing mid-century neon accent tube centered along the front & side fascia
	neonF := (yBotFront + yTopFront) * 0.5
	neonB := (yBotBack + yTopBack) * 0.5
	p.ledFascia.addCylinder(
		mgsstV3{-halfL - fasciaPad - 0.03, neonF, halfW + fasciaPad + 0.045},
		mgsstV3{halfL + fasciaPad + 0.03, neonF, halfW + fasciaPad + 0.045},
		0.032, 0.032, 10, true, true,
	)
	p.ledFascia.addCylinder(
		mgsstV3{-halfL - fasciaPad - 0.04, neonB, -halfW - fasciaPad},
		mgsstV3{-halfL - fasciaPad - 0.04, neonF, halfW + fasciaPad + 0.04},
		0.028, 0.028, 8, true, true,
	)
	p.ledFascia.addCylinder(
		mgsstV3{halfL + fasciaPad + 0.04, neonB, -halfW - fasciaPad},
		mgsstV3{halfL + fasciaPad + 0.04, neonF, halfW + fasciaPad + 0.04},
		0.028, 0.028, 8, true, true,
	)

	// Iconic 1950s rooftop Googie boomerang sign pylon centered on the front ridge
	signLen := mgsstClamp(opts.Length*0.32, 3.2, 8.0)
	signH := 1.15 + rng.rangeF(-0.08, 0.12)
	signZ := halfW - 0.55
	p.brandFascia.addBoxMinMax(
		mgsstV3{-signLen * 0.5, yTopFront - 0.05, signZ - 0.16},
		mgsstV3{signLen * 0.5, yTopFront + signH, signZ + 0.16},
	)
	// Chrome sign border & angled mid-century side fins
	p.chrome.addBoxMinMax(mgsstV3{-signLen*0.5 - 0.08, yTopFront + signH - 0.06, signZ - 0.20}, mgsstV3{signLen*0.5 + 0.08, yTopFront + signH + 0.06, signZ + 0.20})
	for _, side := range []float64{-1, 1} {
		fx := side * (signLen*0.5 + 0.05)
		p.chrome.addBeamBetween(
			mgsstV3{fx, yTopFront - 0.05, signZ},
			mgsstV3{fx + side*0.45, yTopFront + signH + 0.30, signZ},
			0.05, 0.14,
		)
	}
	// Illuminated front & back sign face panels
	p.ledFascia.addBoxMinMax(
		mgsstV3{-signLen*0.5 + 0.22, yTopFront + 0.16, signZ + 0.14},
		mgsstV3{signLen*0.5 - 0.22, yTopFront + signH - 0.16, signZ + 0.21},
	)
	p.ledFascia.addBoxMinMax(
		mgsstV3{-signLen*0.5 + 0.22, yTopFront + 0.16, signZ - 0.21},
		mgsstV3{signLen*0.5 - 0.22, yTopFront + signH - 0.16, signZ - 0.14},
	)

	// Vintage circular milk-glass canopy ceiling lights with chrome trim rings
	colsX := int(mgsstClamp(math.Round(opts.Length/3.8), 2, 10))
	rowsZ := int(mgsstClamp(math.Round(opts.Width/4.0), 2, 5))
	for ix := 0; ix < colsX; ix++ {
		fx := -halfL*0.76 + (opts.Length*0.76)*float64(ix)/math.Max(1, float64(colsX-1))
		for iz := 0; iz < rowsZ; iz++ {
			fz := -halfW*0.64 + (opts.Width*0.64)*float64(iz)/math.Max(1, float64(rowsZ-1))
			sy := mgsstCanopySoffitY(opts, fz)
			p.chrome.addCylinder(mgsstV3{fx, sy - 0.05, fz}, mgsstV3{fx, sy + 0.02, fz}, 0.28, 0.30, 14, true, true)
			p.ledCeiling.addDome(mgsstV3{fx, sy - 0.05, fz}, 0.23, 12, 5)
			// Downward milk-glass diffuser disc
			p.ledCeiling.addCylinder(mgsstV3{fx, sy - 0.12, fz}, mgsstV3{fx, sy - 0.04, fz}, 0.22, 0.24, 12, true, false)
		}
	}
}

func mgsstBuildOutpostCanopy(p *mgsstParts, opts mgsstOptions, rng *mgsstRNG) {
	halfL := opts.Length * 0.5
	halfW := opts.Width * 0.5

	yBotBack := opts.Height - 0.90
	yBotFront := opts.Height - 0.35
	roofThick := 0.16
	yTopBack := yBotBack + roofThick
	yTopFront := yBotFront + roofThick

	// Corrugated steel shed roof base plate
	p.canopyShell.addSlopedSlab(-halfL, halfL, -halfW, halfW, yBotBack, yTopBack, yBotFront, yTopFront)

	// Corrugated roof ribs running front-to-back along the sloped deck
	corrCount := int(mgsstClamp(math.Round(opts.Length*2.0), 14, 72))
	for i := 0; i < corrCount; i++ {
		cx := -halfL + 0.12 + (opts.Length-0.24)*float64(i)/float64(corrCount-1)
		p.canopyShell.addSlopedSlab(cx-0.06, cx+0.06, -halfW+0.04, halfW-0.04,
			yTopBack-0.02, yTopBack+0.065, yTopFront-0.02, yTopFront+0.065)
	}

	// Exposed steel perimeter angle-iron fascia & hazard brand panels
	fasciaDrop := 0.55
	// Front & back bolted fascia skirts
	p.brandFascia.addBoxMinMax(mgsstV3{-halfL - 0.08, yBotFront - fasciaDrop, halfW - 0.04}, mgsstV3{halfL + 0.08, yTopFront + 0.08, halfW + 0.08})
	p.brandFascia.addBoxMinMax(mgsstV3{-halfL - 0.08, yBotBack - fasciaDrop, -halfW - 0.08}, mgsstV3{halfL + 0.08, yTopBack + 0.08, -halfW + 0.04})
	// Side sloped fascia skirts
	p.brandFascia.addSlopedSlab(-halfL-0.08, -halfL+0.04, -halfW-0.08, halfW+0.08,
		yBotBack-fasciaDrop, yTopBack+0.08, yBotFront-fasciaDrop, yTopFront+0.08)
	p.brandFascia.addSlopedSlab(halfL-0.04, halfL+0.08, -halfW-0.08, halfW+0.08,
		yBotBack-fasciaDrop, yTopBack+0.08, yBotFront-fasciaDrop, yTopFront+0.08)

	// Heavy dark-steel bolted angle-iron top/bottom trim & vertical stiffener ribs on fascia
	p.darkSteel.addBoxMinMax(mgsstV3{-halfL - 0.12, yBotFront - fasciaDrop - 0.05, halfW + 0.02}, mgsstV3{halfL + 0.12, yBotFront - fasciaDrop + 0.05, halfW + 0.12})
	p.darkSteel.addBoxMinMax(mgsstV3{-halfL - 0.12, yTopFront + 0.02, halfW + 0.02}, mgsstV3{halfL + 0.12, yTopFront + 0.12, halfW + 0.12})
	stiffCount := int(mgsstClamp(math.Round(opts.Length/2.5), 4, 16))
	for i := 0; i <= stiffCount; i++ {
		sx := -halfL + opts.Length*float64(i)/float64(stiffCount)
		p.darkSteel.addBoxMinMax(mgsstV3{sx - 0.045, yBotFront - fasciaDrop, halfW + 0.06}, mgsstV3{sx + 0.045, yTopFront + 0.08, halfW + 0.13})
		p.darkSteel.addBoxMinMax(mgsstV3{sx - 0.045, yBotBack - fasciaDrop, -halfW - 0.13}, mgsstV3{sx + 0.045, yTopBack + 0.08, -halfW - 0.06})
	}

	// Exposed under-canopy steel purlins (along X) and trusses (along Z)
	purlinRows := 4
	for r := 0; r < purlinRows; r++ {
		fz := -halfW*0.78 + (opts.Width*0.78)*float64(r)/float64(purlinRows-1)
		sy := mgsstCanopySoffitY(opts, fz)
		p.darkSteel.addBoxMinMax(mgsstV3{-halfL + 0.08, sy - 0.24, fz - 0.07}, mgsstV3{halfL - 0.08, sy, fz + 0.07})
	}
	trussCount := int(mgsstClamp(math.Round(opts.Length/3.6), 3, 12))
	for i := 0; i < trussCount; i++ {
		tx := -halfL*0.84 + (opts.Length*0.84)*float64(i)/math.Max(1, float64(trussCount-1))
		// Lower truss chord
		p.darkSteel.addSlopedSlab(tx-0.06, tx+0.06, -halfW+0.12, halfW-0.12,
			yBotBack-0.48, yBotBack-0.36, yBotFront-0.48, yBotFront-0.36)
		// Vertical web struts
		for s := -1; s <= 1; s++ {
			sz := float64(s) * halfW * 0.52
			sy := mgsstCanopySoffitY(opts, sz)
			p.darkSteel.addBoxMinMax(mgsstV3{tx - 0.04, sy - 0.42, sz - 0.04}, mgsstV3{tx + 0.04, sy, sz + 0.04})
		}
	}

	// Overhead steel fuel supply header pipe running along X beneath the roof
	headerY := mgsstCanopySoffitY(opts, 0) - 0.30
	p.darkSteel.addCylinder(mgsstV3{-halfL + 0.4, headerY, 0}, mgsstV3{halfL - 0.4, headerY, 0}, 0.075, 0.075, 10, true, true)

	// Rooftop industrial exhaust vent stack & comm antenna mast
	ventX := -halfL*0.4 + rng.rangeF(-0.4, 0.4)
	ventZ := -halfW * 0.3
	ventBaseY := mgsstCanopySoffitY(opts, ventZ) + roofThick
	p.darkSteel.addCylinder(mgsstV3{ventX, ventBaseY, ventZ}, mgsstV3{ventX, ventBaseY + 1.15, ventZ}, 0.14, 0.14, 10, false, true)
	p.darkSteel.addCylinder(mgsstV3{ventX, ventBaseY + 1.05, ventZ}, mgsstV3{ventX, ventBaseY + 1.25, ventZ}, 0.26, 0.10, 10, true, true)

	antX := halfL*0.45 + rng.rangeF(-0.3, 0.3)
	antZ := halfW * 0.35
	antBaseY := mgsstCanopySoffitY(opts, antZ) + roofThick
	p.darkSteel.addCylinder(mgsstV3{antX, antBaseY, antZ}, mgsstV3{antX, antBaseY + 1.85, antZ}, 0.035, 0.018, 8, false, true)
	p.darkSteel.addBoxMinMax(mgsstV3{antX - 0.38, antBaseY + 1.35, antZ - 0.025}, mgsstV3{antX + 0.38, antBaseY + 1.40, antZ + 0.025})

	// Industrial caged sodium/amber floodlight fixtures mounted under trusses
	colsX := int(mgsstClamp(math.Round(opts.Length/4.5), 2, 9))
	rowsZ := int(mgsstClamp(math.Round(opts.Width/4.6), 2, 5))
	for ix := 0; ix < colsX; ix++ {
		fx := -halfL*0.72 + (opts.Length*0.72)*float64(ix)/math.Max(1, float64(colsX-1))
		for iz := 0; iz < rowsZ; iz++ {
			fz := -halfW*0.58 + (opts.Width*0.58)*float64(iz)/math.Max(1, float64(rowsZ-1))
			sy := mgsstCanopySoffitY(opts, fz) - 0.38
			// Industrial reflector hood
			p.darkSteel.addBoxMinMax(mgsstV3{fx - 0.32, sy - 0.10, fz - 0.22}, mgsstV3{fx + 0.32, sy + 0.04, fz + 0.22})
			// Glowing sodium lamp lens
			p.ledCeiling.addBoxMinMax(mgsstV3{fx - 0.25, sy - 0.15, fz - 0.16}, mgsstV3{fx + 0.25, sy - 0.08, fz + 0.16})
		}
	}

	// Corner industrial amber beacon lamps & front floodlight bar
	for _, side := range []float64{-1, 1} {
		bx := side * (halfL - 0.35)
		p.darkSteel.addCylinder(mgsstV3{bx, yTopFront + 0.06, halfW - 0.10}, mgsstV3{bx, yTopFront + 0.22, halfW - 0.10}, 0.11, 0.10, 10, true, true)
		p.ledFascia.addDome(mgsstV3{bx, yTopFront + 0.22, halfW - 0.10}, 0.095, 10, 5)
	}
	// Front strip hazard work light bar
	barW := math.Min(3.4, opts.Length*0.24)
	p.darkSteel.addBoxMinMax(mgsstV3{-barW * 0.5, yBotFront - fasciaDrop - 0.12, halfW + 0.02}, mgsstV3{barW * 0.5, yBotFront - fasciaDrop, halfW + 0.14})
	p.ledFascia.addBoxMinMax(mgsstV3{-barW*0.5 + 0.12, yBotFront - fasciaDrop - 0.10, halfW + 0.10}, mgsstV3{barW*0.5 - 0.12, yBotFront - fasciaDrop - 0.02, halfW + 0.16})
}

// -----------------------------------------------------------------------------
// Support Columns, Islands, Fuel Dispensers & Crash Bollards
// -----------------------------------------------------------------------------

func mgsstIslandXPositions(opts mgsstOptions) []float64 {
	switch opts.Islands {
	case 1:
		return []float64{0}
	case 2:
		off := opts.Length * 0.24
		return []float64{-off, off}
	default:
		off := opts.Length * 0.31
		return []float64{-off, 0, off}
	}
}

func mgsstBuildIslandAndEquipment(p *mgsstParts, opts mgsstOptions, ix int, islandX float64, rng *mgsstRNG) int {
	islandW := 1.32
	if opts.Style == mgsstStyleOutpost {
		islandW = 1.44
	}
	islandLenZ := mgsstClamp(opts.Width*0.70, 3.8, 15.0)
	curbH := 0.18
	if opts.Style == mgsstStyleOutpost {
		curbH = 0.22
	}

	// Rounded-end concrete refueling curb island grounded cleanly at Y = 0
	p.concrete.addStadium(islandX, 0, 0, curbH, islandW, islandLenZ, 10)

	// Curb edge trim band
	if opts.Style == mgsstStyleModern {
		p.chrome.addStadium(islandX, 0, curbH-0.035, curbH+0.005, islandW+0.02, islandLenZ+0.02, 10)
	} else if opts.Style == mgsstStyleRetro {
		p.brandFascia.addStadium(islandX, 0, 0.02, curbH-0.02, islandW+0.025, islandLenZ+0.025, 10)
	} else {
		p.darkSteel.addStadium(islandX, 0, curbH-0.045, curbH+0.005, islandW+0.025, islandLenZ+0.025, 10)
	}

	// Support columns on this island (1 central column for compact widths, 2 for wide canopies)
	var colZs []float64
	if opts.Width >= 13.5 {
		cz := islandLenZ * 0.24
		colZs = []float64{-cz, cz}
	} else {
		colZs = []float64{0}
	}
	for _, cz := range colZs {
		mgsstBuildColumn(p, opts, islandX, cz, curbH)
	}

	// Fuel dispenser pump positions along the island
	var pumpZs []float64
	if opts.Width >= 13.5 {
		pumpZs = []float64{-islandLenZ * 0.38, 0, islandLenZ * 0.38}
	} else if opts.Width >= 7.0 {
		pz := math.Max(1.35, islandLenZ*0.28)
		pumpZs = []float64{-pz, pz}
	} else {
		// Single compact dispenser offset slightly from center column
		pumpZs = []float64{math.Min(islandLenZ*0.26, 1.15)}
	}
	for _, pz := range pumpZs {
		// Avoid overlapping a column
		overlap := false
		for _, cz := range colZs {
			if math.Abs(pz-cz) < 0.72 {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		switch opts.Style {
		case mgsstStyleRetro:
			mgsstBuildRetroPump(p, islandX, pz, curbH, rng)
		case mgsstStyleOutpost:
			mgsstBuildOutpostPump(p, opts, islandX, pz, curbH, rng)
		default:
			mgsstBuildModernPump(p, islandX, pz, curbH, rng)
		}
	}

	// Protective yellow crash bollards at both rounded ends of the island
	mgsstBuildIslandBollards(p, opts, islandX, islandW, islandLenZ, curbH)

	// Style-specific island accessories (trash/squeegee bin, retro oil rack, outpost reserve drum)
	mgsstBuildIslandAccessory(p, opts, ix, islandX, islandLenZ, curbH, rng)

	return len(pumpZs)
}

func mgsstBuildColumn(p *mgsstParts, opts mgsstOptions, cx, cz, curbH float64) {
	topY := mgsstCanopySoffitY(opts, cz) + 0.08

	switch opts.Style {
	case mgsstStyleModern:
		colHalf := 0.24
		// Bolted dark-steel base flange & kickplate
		p.darkSteel.addBoxMinMax(mgsstV3{cx - colHalf - 0.07, curbH, cz - colHalf - 0.07}, mgsstV3{cx + colHalf + 0.07, curbH + 0.08, cz + colHalf + 0.07})
		p.darkSteel.addBoxMinMax(mgsstV3{cx - colHalf - 0.02, curbH + 0.08, cz - colHalf - 0.02}, mgsstV3{cx + colHalf + 0.02, curbH + 0.85, cz + colHalf + 0.02})
		// Main square powder-coated steel column shaft
		p.columnClad.addBoxMinMax(mgsstV3{cx - colHalf, curbH + 0.85, cz - colHalf}, mgsstV3{cx + colHalf, topY - 0.14, cz + colHalf})
		// Subtle brand accent ring near top of column
		p.brandFascia.addBoxMinMax(mgsstV3{cx - colHalf - 0.015, topY - 0.62, cz - colHalf - 0.015}, mgsstV3{cx + colHalf + 0.015, topY - 0.42, cz + colHalf + 0.015})
		// Capital collar meeting soffit
		p.darkSteel.addBoxMinMax(mgsstV3{cx - colHalf - 0.06, topY - 0.14, cz - colHalf - 0.06}, mgsstV3{cx + colHalf + 0.06, topY, cz + colHalf + 0.06})

	case mgsstStyleRetro:
		// Stepped concrete pedestal plinth
		p.concrete.addCylinder(mgsstV3{cx, curbH, cz}, mgsstV3{cx, curbH + 0.32, cz}, 0.34, 0.28, 16, true, true)
		// Tapered fluted vintage steel column (12 flutes)
		p.columnClad.addFlutedColumn(cx, cz, curbH+0.32, topY-0.12, 0.24, 0.20, 0.022, 12)
		// Mid-century ornamental chrome collar rings
		for _, ry := range []float64{curbH + 0.36, curbH + 0.56, topY - 0.48, topY - 0.30} {
			p.chrome.addCylinder(mgsstV3{cx, ry, cz}, mgsstV3{cx, ry + 0.06, cz}, 0.26, 0.26, 16, true, true)
		}
		// Flared retro steel gusset brackets supporting the sloped awning along Z
		for _, side := range []float64{-1, 1} {
			p.brandFascia.addBeamBetween(
				mgsstV3{cx, topY - 0.72, cz + side*0.16},
				mgsstV3{cx, mgsstCanopySoffitY(opts, cz+side*0.95) + 0.02, cz + side*0.95},
				0.045, 0.09,
			)
		}

	case mgsstStyleOutpost:
		// Heavy chamfered concrete anchor plinth
		p.concrete.addBoxMinMax(mgsstV3{cx - 0.38, curbH, cz - 0.38}, mgsstV3{cx + 0.38, curbH + 0.28, cz + 0.38})
		// Steel anchor baseplate
		p.darkSteel.addBoxMinMax(mgsstV3{cx - 0.30, curbH + 0.28, cz - 0.30}, mgsstV3{cx + 0.30, curbH + 0.36, cz + 0.30})
		// Exposed structural H/I-beam steel column
		p.columnClad.addIBeam(cx, cz, curbH+0.36, topY-0.06, 0.40, 0.40, 0.065, 0.065)
		// Welded horizontal stiffener plates up the column
		for _, frac := range []float64{0.30, 0.62} {
			sy := curbH + 0.36 + (topY-curbH-0.42)*frac
			p.darkSteel.addBoxMinMax(mgsstV3{cx - 0.22, sy - 0.02, cz - 0.22}, mgsstV3{cx + 0.22, sy + 0.02, cz + 0.22})
		}
		// Diagonal welded knee-braces angling up to roof purlins in X and Z
		for _, side := range []float64{-1, 1} {
			p.darkSteel.addBeamBetween(
				mgsstV3{cx + side*0.18, topY - 1.05, cz},
				mgsstV3{cx + side*1.05, topY - 0.18, cz},
				0.045, 0.045,
			)
			p.darkSteel.addBeamBetween(
				mgsstV3{cx, topY - 0.95, cz + side*0.18},
				mgsstV3{cx, mgsstCanopySoffitY(opts, cz+side*0.95) - 0.18, cz + side*0.95},
				0.045, 0.045,
			)
		}
	}
}

func mgsstBuildModernPump(p *mgsstParts, cx, cz, curbH float64, rng *mgsstRNG) {
	y0 := curbH
	// Lower stainless/dark-steel base cabinet
	p.darkSteel.addBoxMinMax(mgsstV3{cx - 0.44, y0, cz - 0.26}, mgsstV3{cx + 0.44, y0 + 0.88, cz + 0.26})
	// Brushed chrome kickplates on both drive-lane faces (+X and -X)
	p.chrome.addBoxMinMax(mgsstV3{cx - 0.455, y0 + 0.04, cz - 0.22}, mgsstV3{cx + 0.455, y0 + 0.24, cz + 0.22})

	// Painted main dispenser chassis + twin side upright pillars forming the modern arch
	p.pumpBody.addBoxMinMax(mgsstV3{cx - 0.40, y0 + 0.88, cz - 0.24}, mgsstV3{cx + 0.40, y0 + 1.58, cz + 0.24})
	p.pumpBody.addBoxMinMax(mgsstV3{cx - 0.46, y0 + 0.88, cz - 0.27}, mgsstV3{cx - 0.36, y0 + 2.08, cz + 0.27})
	p.pumpBody.addBoxMinMax(mgsstV3{cx + 0.36, y0 + 0.88, cz - 0.27}, mgsstV3{cx + 0.46, y0 + 2.08, cz + 0.27})

	// Overhead dispenser brand valance header
	p.brandFascia.addBoxMinMax(mgsstV3{cx - 0.48, y0 + 1.82, cz - 0.28}, mgsstV3{cx + 0.48, y0 + 2.16, cz + 0.28})
	p.chrome.addBoxMinMax(mgsstV3{cx - 0.49, y0 + 2.14, cz - 0.29}, mgsstV3{cx + 0.49, y0 + 2.19, cz + 0.29})

	// Dual-sided digital LCD display bezel, glowing price screen, and grade buttons (+X and -X)
	for _, side := range []float64{-1, 1} {
		fx := cx + side*0.405
		p.darkGlass.addBoxMinMax(mgsstV3{fx - 0.012, y0 + 1.12, cz - 0.20}, mgsstV3{fx + 0.012, y0 + 1.52, cz + 0.20})
		p.pumpGlow.addBoxMinMax(mgsstV3{fx + side*0.008 - 0.008, y0 + 1.24, cz - 0.16}, mgsstV3{fx + side*0.008 + 0.008, y0 + 1.46, cz + 0.16})
		// Three fuel grade selector buttons
		for b := -1; b <= 1; b++ {
			bz := cz + float64(b)*0.11
			p.bollardYellow.addBoxMinMax(mgsstV3{fx + side*0.01 - 0.01, y0 + 1.00, bz - 0.035}, mgsstV3{fx + side*0.01 + 0.01, y0 + 1.08, bz + 0.035})
		}
		// Nozzle holster pocket & chrome nozzle
		hz := cz + side*0.21
		p.darkSteel.addBoxMinMax(mgsstV3{cx + side*0.41, y0 + 1.08, hz - 0.045}, mgsstV3{cx + side*0.49, y0 + 1.38, hz + 0.045})
		p.chrome.addCylinder(
			mgsstV3{cx + side*0.47, y0 + 1.20, hz},
			mgsstV3{cx + side*0.52, y0 + 1.36, hz},
			0.022, 0.016, 8, true, true,
		)
		// Draped rubber fuel hose from overhead arch down to nozzle
		droop := 0.82 + rng.rangeF(-0.06, 0.06)
		hosePts := []mgsstV3{
			{cx + side*0.32, y0 + 1.84, hz},
			{cx + side*0.54, y0 + 1.56, hz + side*0.05},
			{cx + side*0.58, y0 + droop, hz + side*0.08},
			{cx + side*0.50, y0 + 1.18, hz},
		}
		p.rubber.addTube(hosePts, 0.019, 8)
	}
}

func mgsstBuildRetroPump(p *mgsstParts, cx, cz, curbH float64, rng *mgsstRNG) {
	y0 := curbH
	// Stepped enameled base skirt
	p.brandFascia.addBoxMinMax(mgsstV3{cx - 0.34, y0, cz - 0.24}, mgsstV3{cx + 0.34, y0 + 0.16, cz + 0.24})
	// Main streamlined 1950s pump cabinet
	p.pumpBody.addBoxMinMax(mgsstV3{cx - 0.30, y0 + 0.16, cz - 0.21}, mgsstV3{cx + 0.30, y0 + 1.48, cz + 0.21})
	// Rounded retro top shoulders
	p.pumpBody.addBoxMinMax(mgsstV3{cx - 0.25, y0 + 1.48, cz - 0.18}, mgsstV3{cx + 0.25, y0 + 1.62, cz + 0.18})
	p.chrome.addBoxMinMax(mgsstV3{cx - 0.315, y0 + 0.86, cz - 0.22}, mgsstV3{cx + 0.315, y0 + 0.91, cz + 0.22})

	// Recessed vintage dial glass & backlit analog counter on +X and -X faces
	for _, side := range []float64{-1, 1} {
		fx := cx + side*0.305
		p.chrome.addBoxMinMax(mgsstV3{fx - 0.014, y0 + 1.02, cz - 0.16}, mgsstV3{fx + 0.014, y0 + 1.40, cz + 0.16})
		p.darkGlass.addBoxMinMax(mgsstV3{fx + side*0.008 - 0.008, y0 + 1.06, cz - 0.13}, mgsstV3{fx + side*0.008 + 0.008, y0 + 1.36, cz + 0.13})
		p.pumpGlow.addBoxMinMax(mgsstV3{fx + side*0.014 - 0.006, y0 + 1.12, cz - 0.10}, mgsstV3{fx + side*0.014 + 0.006, y0 + 1.30, cz + 0.10})
	}

	// Iconic 1950s illuminated glass brand globe topper
	p.chrome.addCylinder(mgsstV3{cx, y0 + 1.62, cz}, mgsstV3{cx, y0 + 1.72, cz}, 0.10, 0.09, 12, true, true)
	p.pumpGlow.addSphere(mgsstV3{cx, y0 + 1.94, cz}, 0.11, 0.22, 0.22, 14, 8)
	p.chrome.addCylinder(mgsstV3{cx - 0.03, y0 + 1.94, cz}, mgsstV3{cx + 0.03, y0 + 1.94, cz}, 0.235, 0.235, 16, false, false)

	// Side hose loop and vintage chrome nozzle on +Z side of pump
	droop := 0.52 + rng.rangeF(-0.06, 0.06)
	hosePts := []mgsstV3{
		{cx, y0 + 1.18, cz + 0.21},
		{cx + 0.06, y0 + 0.92, cz + 0.34},
		{cx + 0.05, y0 + droop, cz + 0.36},
		{cx, y0 + 0.88, cz + 0.26},
		{cx, y0 + 1.12, cz + 0.24},
	}
	p.rubber.addTube(hosePts, 0.018, 8)
	p.chrome.addCylinder(mgsstV3{cx, y0 + 1.10, cz + 0.24}, mgsstV3{cx, y0 + 1.28, cz + 0.27}, 0.022, 0.014, 8, true, true)
}

func mgsstBuildOutpostPump(p *mgsstParts, opts mgsstOptions, cx, cz, curbH float64, rng *mgsstRNG) {
	y0 := curbH
	// Heavy riveted industrial dispenser steel cabinet
	p.pumpBody.addBoxMinMax(mgsstV3{cx - 0.38, y0, cz - 0.28}, mgsstV3{cx + 0.38, y0 + 1.56, cz + 0.28})
	// Dark steel protective roll-cage bars around cabinet corners
	for _, sx := range []float64{-0.41, 0.41} {
		for _, sz := range []float64{-0.31, 0.31} {
			p.darkSteel.addCylinder(mgsstV3{cx + sx, y0, cz + sz}, mgsstV3{cx + sx, y0 + 1.62, cz + sz}, 0.028, 0.028, 8, true, true)
		}
	}
	p.darkSteel.addBoxMinMax(mgsstV3{cx - 0.44, y0 + 1.58, cz - 0.34}, mgsstV3{cx + 0.44, y0 + 1.66, cz + 0.34})

	// Overhead steel fuel riser pipe connecting dispenser top up to canopy manifold
	headerY := mgsstCanopySoffitY(opts, cz) - 0.28
	p.darkSteel.addCylinder(mgsstV3{cx, y0 + 1.66, cz}, mgsstV3{cx, headerY, cz}, 0.048, 0.048, 8, false, true)

	// Dual-sided armored analog gauge & status indicator lamp
	for _, side := range []float64{-1, 1} {
		fx := cx + side*0.385
		p.darkSteel.addBoxMinMax(mgsstV3{fx - 0.015, y0 + 1.02, cz - 0.18}, mgsstV3{fx + 0.015, y0 + 1.42, cz + 0.18})
		p.darkGlass.addBoxMinMax(mgsstV3{fx + side*0.01 - 0.008, y0 + 1.08, cz - 0.14}, mgsstV3{fx + side*0.01 + 0.008, y0 + 1.36, cz + 0.14})
		p.pumpGlow.addBoxMinMax(mgsstV3{fx + side*0.016 - 0.006, y0 + 1.14, cz - 0.10}, mgsstV3{fx + side*0.016 + 0.006, y0 + 1.30, cz + 0.10})
	}

	// Side-mounted industrial hose reel drum & heavy rubber hose
	reelZ := cz + 0.34
	p.darkSteel.addCylinder(mgsstV3{cx - 0.10, y0 + 1.02, reelZ}, mgsstV3{cx + 0.10, y0 + 1.02, reelZ}, 0.18, 0.18, 12, true, true)
	p.rubber.addCylinder(mgsstV3{cx - 0.07, y0 + 1.02, reelZ}, mgsstV3{cx + 0.07, y0 + 1.02, reelZ}, 0.15, 0.15, 12, false, false)
	droop := 0.42 + rng.rangeF(-0.05, 0.05)
	hosePts := []mgsstV3{
		{cx, y0 + 0.90, reelZ + 0.12},
		{cx + 0.05, y0 + droop, reelZ + 0.22},
		{cx, y0 + 0.82, reelZ + 0.06},
	}
	p.rubber.addTube(hosePts, 0.024, 8)
	p.chrome.addCylinder(mgsstV3{cx, y0 + 0.80, reelZ + 0.06}, mgsstV3{cx, y0 + 0.98, reelZ + 0.08}, 0.025, 0.018, 8, true, true)
}

func mgsstBuildIslandBollards(p *mgsstParts, opts mgsstOptions, islandX, islandW, islandLenZ, curbH float64) {
	halfLen := islandLenZ * 0.5
	bollardH := 0.96
	bollardR := 0.078
	if opts.Style == mgsstStyleOutpost {
		bollardH = 1.04
		bollardR = 0.088
	}

	for _, endSign := range []float64{-1, 1} {
		tipZ := endSign * (halfLen - 0.22)
		// 3 protective yellow crash bollards wrapping each rounded island nose
		offsets := [][2]float64{
			{0, endSign * 0.08},
			{-islandW * 0.36, -endSign * 0.16},
			{islandW * 0.36, -endSign * 0.16},
		}
		for _, off := range offsets {
			bx := islandX + off[0]
			bz := tipZ + off[1]
			// Dark base collar ring sitting on the island curb
			p.darkSteel.addCylinder(mgsstV3{bx, curbH, bz}, mgsstV3{bx, curbH + 0.06, bz}, bollardR+0.024, bollardR+0.018, 12, true, true)
			// Yellow steel bollard post
			p.bollardYellow.addCylinder(mgsstV3{bx, curbH + 0.06, bz}, mgsstV3{bx, curbH + bollardH - bollardR, bz}, bollardR, bollardR, 12, false, false)
			// Domed top cap
			p.bollardYellow.addDome(mgsstV3{bx, curbH + bollardH - bollardR, bz}, bollardR, 12, 5)
			// Reflective/chrome upper stripe band
			if opts.Style == mgsstStyleRetro {
				p.chrome.addCylinder(mgsstV3{bx, curbH + bollardH - 0.26, bz}, mgsstV3{bx, curbH + bollardH - 0.18, bz}, bollardR+0.005, bollardR+0.005, 12, false, false)
			} else {
				p.darkSteel.addCylinder(mgsstV3{bx, curbH + bollardH - 0.26, bz}, mgsstV3{bx, curbH + bollardH - 0.18, bz}, bollardR+0.005, bollardR+0.005, 12, false, false)
			}
		}

		// Outpost style: welded horizontal steel crash rail linking the side bollards
		if opts.Style == mgsstStyleOutpost {
			railY := curbH + bollardH*0.58
			p.bollardYellow.addTube([]mgsstV3{
				{islandX - islandW*0.36, railY, tipZ - endSign*0.16},
				{islandX, railY, tipZ + endSign*0.08},
				{islandX + islandW*0.36, railY, tipZ - endSign*0.16},
			}, 0.042, 8)
		}
	}
}

func mgsstBuildIslandAccessory(p *mgsstParts, opts mgsstOptions, ix int, islandX, islandLenZ, curbH float64, rng *mgsstRNG) {
	// Place compact functional accessory near the +Z end of the island (clear of pumps and bollards)
	accZ := islandLenZ*0.5 - 0.85
	if accZ < 0.7 {
		return
	}
	sideSign := 1.0
	if (ix+int(rng.nextU64()%2))%2 == 1 {
		sideSign = -1.0
	}
	accZ *= sideSign

	switch opts.Style {
	case mgsstStyleModern:
		// Windshield squeegee & trash bin station
		p.darkSteel.addBoxMinMax(mgsstV3{islandX - 0.22, curbH, accZ - 0.20}, mgsstV3{islandX + 0.22, curbH + 0.78, accZ + 0.20})
		p.brandFascia.addBoxMinMax(mgsstV3{islandX - 0.23, curbH + 0.72, accZ - 0.21}, mgsstV3{islandX + 0.23, curbH + 0.84, accZ + 0.21})
		// Squeegee bucket handle
		p.chrome.addCylinder(mgsstV3{islandX + 0.14, curbH + 0.78, accZ}, mgsstV3{islandX + 0.14, curbH + 1.08, accZ}, 0.012, 0.012, 6, false, true)

	case mgsstStyleRetro:
		// 1950s tiered motor-oil can display rack
		p.chrome.addBoxMinMax(mgsstV3{islandX - 0.24, curbH, accZ - 0.16}, mgsstV3{islandX + 0.24, curbH + 0.92, accZ + 0.16})
		for tier := 0; tier < 3; tier++ {
			ty := curbH + 0.16 + float64(tier)*0.24
			for c := -1; c <= 1; c++ {
				p.brandFascia.addCylinder(
					mgsstV3{islandX + float64(c)*0.12, ty, accZ},
					mgsstV3{islandX + float64(c)*0.12, ty + 0.16, accZ},
					0.045, 0.045, 8, true, true,
				)
			}
		}

	case mgsstStyleOutpost:
		// Cylindrical reserve pressure fuel drum with valve wheel on cradle legs
		p.darkSteel.addBoxMinMax(mgsstV3{islandX - 0.24, curbH, accZ - 0.14}, mgsstV3{islandX - 0.18, curbH + 0.28, accZ + 0.14})
		p.darkSteel.addBoxMinMax(mgsstV3{islandX + 0.18, curbH, accZ - 0.14}, mgsstV3{islandX + 0.24, curbH + 0.28, accZ + 0.14})
		p.brandFascia.addCylinder(
			mgsstV3{islandX - 0.30, curbH + 0.42, accZ},
			mgsstV3{islandX + 0.30, curbH + 0.42, accZ},
			0.19, 0.19, 12, true, true,
		)
		p.bollardYellow.addCylinder(
			mgsstV3{islandX, curbH + 0.61, accZ},
			mgsstV3{islandX, curbH + 0.72, accZ},
			0.025, 0.025, 8, false, true,
		)
		p.bollardYellow.addCylinder(
			mgsstV3{islandX, curbH + 0.71, accZ},
			mgsstV3{islandX, curbH + 0.75, accZ},
			0.09, 0.09, 10, true, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Scene Assembly
// -----------------------------------------------------------------------------

type mgsstPalette struct {
	canopyShell   scenemodel.Material
	brandFascia   scenemodel.Material
	darkSteel     scenemodel.Material
	columnClad    scenemodel.Material
	concrete      scenemodel.Material
	bollardYellow scenemodel.Material
	pumpBody      scenemodel.Material
	chrome        scenemodel.Material
	rubber        scenemodel.Material
	darkGlass     scenemodel.Material
	ledCeiling    scenemodel.Material
	ledFascia     scenemodel.Material
	pumpGlow      scenemodel.Material
}

func mgsstBuildPalette(style, matPreset string, lit bool) mgsstPalette {
	pal := mgsstPalette{
		canopyShell: scenemodel.Material{
			Name:      "gasstation_canopy_shell",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.93, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.18,
		},
		brandFascia: scenemodel.Material{
			Name:      "gasstation_brand_fascia",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.16, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.12,
		},
		darkSteel: scenemodel.Material{
			Name:      "gasstation_dark_steel",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.78,
		},
		columnClad: scenemodel.Material{
			Name:      "gasstation_column_clad",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.30,
		},
		concrete: scenemodel.Material{
			Name:      "gasstation_concrete",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.58, Z: 0.56, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.0,
		},
		bollardYellow: scenemodel.Material{
			Name:      "gasstation_bollard_yellow",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.08, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.12,
		},
		pumpBody: scenemodel.Material{
			Name:      "gasstation_pump_body",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.89, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.22,
		},
		chrome: scenemodel.Material{
			Name:      "gasstation_chrome",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.94,
		},
		rubber: scenemodel.Material{
			Name:      "gasstation_rubber",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		},
		darkGlass: scenemodel.Material{
			Name:      "gasstation_dark_glass",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.14, W: 1.0},
			Roughness: 0.12,
			Metallic:  0.18,
		},
		ledCeiling: scenemodel.Material{
			Name:      "gasstation_led_ceiling",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1.0},
			Roughness: 0.25,
			Metallic:  0.05,
		},
		ledFascia: scenemodel.Material{
			Name:      "gasstation_led_fascia",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.05,
		},
		pumpGlow: scenemodel.Material{
			Name:      "gasstation_pump_glow",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.05,
		},
	}

	switch matPreset {
	case mgsstMatCorporate:
		pal.canopyShell.BaseColor = math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.96, W: 1.0}
		pal.brandFascia.BaseColor = math3d.Vec4{X: 0.08, Y: 0.34, Z: 0.76, W: 1.0}
		pal.columnClad.BaseColor = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0}
		pal.pumpBody.BaseColor = math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.93, W: 1.0}
	case mgsstMatDesert:
		pal.canopyShell.BaseColor = math3d.Vec4{X: 0.92, Y: 0.87, Z: 0.76, W: 1.0}
		pal.canopyShell.Roughness = 0.44
		pal.brandFascia.BaseColor = math3d.Vec4{X: 0.14, Y: 0.62, Z: 0.60, W: 1.0}
		pal.columnClad.BaseColor = math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.70, W: 1.0}
		pal.concrete.BaseColor = math3d.Vec4{X: 0.68, Y: 0.61, Z: 0.52, W: 1.0}
		pal.pumpBody.BaseColor = math3d.Vec4{X: 0.86, Y: 0.28, Z: 0.22, W: 1.0}
		pal.bollardYellow.BaseColor = math3d.Vec4{X: 0.90, Y: 0.64, Z: 0.14, W: 1.0}
	case mgsstMatWeathered:
		pal.canopyShell.BaseColor = math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.44, W: 1.0}
		pal.canopyShell.Roughness = 0.74
		pal.canopyShell.Metallic = 0.56
		pal.brandFascia.BaseColor = math3d.Vec4{X: 0.56, Y: 0.26, Z: 0.13, W: 1.0}
		pal.brandFascia.Roughness = 0.78
		pal.brandFascia.Metallic = 0.28
		pal.columnClad.BaseColor = math3d.Vec4{X: 0.34, Y: 0.33, Z: 0.31, W: 1.0}
		pal.columnClad.Roughness = 0.72
		pal.columnClad.Metallic = 0.66
		pal.concrete.BaseColor = math3d.Vec4{X: 0.43, Y: 0.42, Z: 0.39, W: 1.0}
		pal.concrete.Roughness = 0.94
		pal.bollardYellow.BaseColor = math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.12, W: 1.0}
		pal.bollardYellow.Roughness = 0.68
		pal.pumpBody.BaseColor = math3d.Vec4{X: 0.48, Y: 0.43, Z: 0.36, W: 1.0}
		pal.pumpBody.Roughness = 0.74
		pal.chrome.Roughness = 0.42
		pal.chrome.Metallic = 0.78
	}

	if lit {
		switch style {
		case mgsstStyleRetro:
			pal.ledCeiling.BaseColor = math3d.Vec4{X: 1.0, Y: 0.93, Z: 0.78, W: 1.0}
			pal.ledCeiling.Emissive = math3d.Vec3{X: 2.6, Y: 2.25, Z: 1.55}
			pal.ledCeiling.Roughness = 0.12

			pal.ledFascia.BaseColor = math3d.Vec4{X: 1.0, Y: 0.42, Z: 0.32, W: 1.0}
			pal.ledFascia.Emissive = math3d.Vec3{X: 3.1, Y: 1.05, Z: 0.65}
			pal.ledFascia.Roughness = 0.10

			pal.pumpGlow.BaseColor = math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.80, W: 1.0}
			pal.pumpGlow.Emissive = math3d.Vec3{X: 2.4, Y: 2.05, Z: 1.40}
			pal.pumpGlow.Roughness = 0.12

		case mgsstStyleOutpost:
			pal.ledCeiling.BaseColor = math3d.Vec4{X: 1.0, Y: 0.74, Z: 0.28, W: 1.0}
			pal.ledCeiling.Emissive = math3d.Vec3{X: 2.8, Y: 1.65, Z: 0.45}
			pal.ledCeiling.Roughness = 0.16

			pal.ledFascia.BaseColor = math3d.Vec4{X: 1.0, Y: 0.58, Z: 0.12, W: 1.0}
			pal.ledFascia.Emissive = math3d.Vec3{X: 3.0, Y: 1.35, Z: 0.22}
			pal.ledFascia.Roughness = 0.16

			pal.pumpGlow.BaseColor = math3d.Vec4{X: 0.85, Y: 0.96, Z: 0.64, W: 1.0}
			pal.pumpGlow.Emissive = math3d.Vec3{X: 1.25, Y: 1.85, Z: 0.75}
			pal.pumpGlow.Roughness = 0.16

		default:
			pal.ledCeiling.BaseColor = math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0}
			pal.ledCeiling.Emissive = math3d.Vec3{X: 3.0, Y: 3.15, Z: 3.3}
			pal.ledCeiling.Roughness = 0.10

			pal.ledFascia.BaseColor = math3d.Vec4{X: 0.35, Y: 0.78, Z: 1.0, W: 1.0}
			pal.ledFascia.Emissive = math3d.Vec3{X: 0.75, Y: 2.1, Z: 3.2}
			if matPreset == mgsstMatStandard {
				pal.ledFascia.BaseColor = math3d.Vec4{X: 1.0, Y: 0.32, Z: 0.28, W: 1.0}
				pal.ledFascia.Emissive = math3d.Vec3{X: 3.0, Y: 0.75, Z: 0.60}
			}
			pal.ledFascia.Roughness = 0.10

			pal.pumpGlow.BaseColor = math3d.Vec4{X: 0.78, Y: 0.94, Z: 1.0, W: 1.0}
			pal.pumpGlow.Emissive = math3d.Vec3{X: 1.4, Y: 2.1, Z: 2.5}
			pal.pumpGlow.Roughness = 0.12
		}
	}

	return pal
}

func mgsstBuildScene(opts mgsstOptions) (*scenemodel.Built, mgsstReport, error) {
	rng := mgsstNewRNG(opts.Seed)
	matResolved := mgsstResolveMaterial(opts.Style, opts.Material)
	parts := mgsstNewParts()

	switch opts.Style {
	case mgsstStyleRetro:
		mgsstBuildRetroCanopy(parts, opts, rng)
	case mgsstStyleOutpost:
		mgsstBuildOutpostCanopy(parts, opts, rng)
	default:
		mgsstBuildModernCanopy(parts, opts, rng)
	}

	islandXs := mgsstIslandXPositions(opts)
	totalPumps := 0
	for ix, x := range islandXs {
		totalPumps += mgsstBuildIslandAndEquipment(parts, opts, ix, x, rng)
	}

	// Ground strictly to Y = 0 if floating-point rounding produced any slight offset
	minY := math.Inf(1)
	for _, sub := range parts.allMeshes() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sub := range parts.allMeshes() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mgsstBuildPalette(opts.Style, matResolved, opts.Lit)
	type mgsstEntry struct {
		sub *mgsstMesh
		mat scenemodel.Material
	}
	entries := []mgsstEntry{
		{sub: parts.canopyShell, mat: pal.canopyShell},
		{sub: parts.brandFascia, mat: pal.brandFascia},
		{sub: parts.darkSteel, mat: pal.darkSteel},
		{sub: parts.columnClad, mat: pal.columnClad},
		{sub: parts.concrete, mat: pal.concrete},
		{sub: parts.bollardYellow, mat: pal.bollardYellow},
		{sub: parts.pumpBody, mat: pal.pumpBody},
		{sub: parts.chrome, mat: pal.chrome},
		{sub: parts.rubber, mat: pal.rubber},
		{sub: parts.darkGlass, mat: pal.darkGlass},
		{sub: parts.ledCeiling, mat: pal.ledCeiling},
		{sub: parts.ledFascia, mat: pal.ledFascia},
		{sub: parts.pumpGlow, mat: pal.pumpGlow},
	}

	sceneParts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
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
	node := scene3d.NewNode("gasstation")
	if err := root.AddChild(node); err != nil {
		return nil, mgsstReport{}, fmt.Errorf("gen mesh gasstation: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gasstation": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gasstation",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sp := range sceneParts {
		totalVerts += len(sp.Mesh.Positions)
		totalTris += len(sp.Mesh.Indices) / 3
		for _, v := range sp.Mesh.Positions {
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

	rep := mgsstReport{
		Style:       opts.Style,
		Material:    matResolved,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Islands:     opts.Islands,
		Pumps:       totalPumps,
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(sceneParts),
		Materials:   matNames,
		BoundsMin:   mgsstCleanVec3(bMin),
		BoundsMax:   mgsstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgsstCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mgsstWriteGLB(outPath string, opts mgsstOptions) (mgsstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgsstReport{}, errors.New("gen mesh gasstation: output path is required")
	}

	built, rep, err := mgsstBuildScene(opts)
	if err != nil {
		return mgsstReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgsstReport{}, fmt.Errorf("gen mesh gasstation: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgsstReport{}, fmt.Errorf("gen mesh gasstation: mkdir: %w", err)
	}
	if err := mgsstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgsstReport{}, fmt.Errorf("gen mesh gasstation: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgsstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgasstation-*.tmp")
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
