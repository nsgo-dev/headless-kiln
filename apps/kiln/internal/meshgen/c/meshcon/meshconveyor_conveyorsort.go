package meshcon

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
	mcnvsStyleDiverter = "diverter"
	mcnvsStyleIncline  = "incline"
	mcnvsStyleCurve    = "curve"

	mcnvsMatIndustrial   = "industrial"
	mcnvsMatGalvanized   = "galvanized"
	mcnvsMatSafetyYellow = "safety-yellow"
	mcnvsMatStainless    = "stainless"
	mcnvsMatWeathered    = "weathered"

	mcnvsDefaultStyle    = mcnvsStyleDiverter
	mcnvsDefaultMaterial = mcnvsMatIndustrial
	mcnvsDefaultParcels  = 3
	mcnvsDefaultLit      = true
	mcnvsDefaultSeed     = int64(1)

	mcnvsMinLength  = 1.6
	mcnvsMaxLength  = 10.0
	mcnvsMinWidth   = 0.45
	mcnvsMaxWidth   = 2.0
	mcnvsMinHeight  = 0.45
	mcnvsMaxHeight  = 1.8
	mcnvsMinParcels = 0
	mcnvsMaxParcels = 5
)

// mcnvsCommand builds the diverter, sort-incline and sort-curve styles of kiln gen mesh conveyor, the models kiln gen mesh conveyorsort made before it was merged into conveyor.
var mcnvsCommand = &clikit.Command{
	Name:   "meshconveyor",
	Define: mcnvsDefine,
}

type mcnvsOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Parcels  int
	Lit      bool
	Material string
	Seed     int64
}

type mcnvsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Parcels     int        `json:"parcels"`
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

type mcnvsResult struct {
	clikit.Result
	mcnvsReport
}

func mcnvsValidStyle(s string) bool {
	switch s {
	case mcnvsStyleDiverter, mcnvsStyleIncline, mcnvsStyleCurve:
		return true
	default:
		return false
	}
}

func mcnvsValidMaterial(m string) bool {
	switch m {
	case mcnvsMatIndustrial, mcnvsMatGalvanized, mcnvsMatSafetyYellow, mcnvsMatStainless, mcnvsMatWeathered:
		return true
	default:
		return false
	}
}

func mcnvsDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mcnvsStyleIncline:
		return 4.2, 0.85, 0.85
	case mcnvsStyleCurve:
		return 2.6, 0.85, 0.85
	default: // diverter
		return 3.6, 0.90, 0.85
	}
}

func mcnvsInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func mcnvsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		parcels  int
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnvsDefaultStyle, "conveyor junction `style`: diverter, incline, or curve")
	fs.Float64Var(&length, "length", 0, "conveyor bed run `length` or curve span in metres (0 uses style default; 1.6..10.0)")
	fs.Float64Var(&width, "width", 0, "conveyor bed `width` in metres (0 uses style default; 0.45..2.0)")
	fs.Float64Var(&height, "height", 0, "conveyor deck `height` above floor in metres (0 uses style default; 0.45..1.8)")
	fs.IntVar(&parcels, "crates", mcnvsDefaultParcels, "number of cardboard shipping `parcels` on the belt (0..5)")
	fs.BoolVar(&lit, "lit", mcnvsDefaultLit, "enable glowing laser barcode scanner beam and Andon stack-light tower")
	fs.StringVar(&material, "material", mcnvsDefaultMaterial, "frame `material` preset: industrial, galvanized, safety-yellow, stainless, or weathered")
	fs.Int64Var(&seed, "seed", mcnvsDefaultSeed, "deterministic PRNG `seed` for parcel placement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh conveyor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh conveyor needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcnvsValidStyle(styleNorm) {
			return clikit.Usagef("-style must be diverter, incline, or curve, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mcnvsValidMaterial(matNorm) {
			return clikit.Usagef("-material must be industrial, galvanized, safety-yellow, stainless, or weathered, got %q", material)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && !mcnvsInRange(length, mcnvsMinLength, mcnvsMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%v, %v], got %v", mcnvsMinLength, mcnvsMaxLength, length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && !mcnvsInRange(width, mcnvsMinWidth, mcnvsMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mcnvsMinWidth, mcnvsMaxWidth, width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && !mcnvsInRange(height, mcnvsMinHeight, mcnvsMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mcnvsMinHeight, mcnvsMaxHeight, height)
		}
		if parcels < mcnvsMinParcels || parcels > mcnvsMaxParcels {
			return clikit.Usagef("-crates must be in [%d, %d], got %d", mcnvsMinParcels, mcnvsMaxParcels, parcels)
		}

		opts := mcnvsOptions{
			Style:    styleNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Parcels:  parcels,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mcnvsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnvsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshconveyor"},
			mcnvsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, %.2fx%.2fx%.2fm, parcels=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height,
				rep.Parcels, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mcnvsRNG struct {
	state uint64
}

func mcnvsNewRNG(seed int64) *mcnvsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnvsRNG{state: s}
}

func (r *mcnvsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnvsRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcnvsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & Submesh Accumulator
// -----------------------------------------------------------------------------

type mcnvsMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mcnvsPalette struct {
	frameRail       mcnvsMatSpec
	galvanizedSteel mcnvsMatSpec
	rollerSteel     mcnvsMatSpec
	beltRubber      mcnvsMatSpec
	bumperGuard     mcnvsMatSpec
	motorHousing    mcnvsMatSpec
	scannerBody     mcnvsMatSpec
	cardboardBox    mcnvsMatSpec
	packingTape     mcnvsMatSpec
	shippingLabel   mcnvsMatSpec
	stackLightGreen mcnvsMatSpec
	stackLightAmber mcnvsMatSpec
	stackLightRed   mcnvsMatSpec
	laserBeam       mcnvsMatSpec
}

func mcnvsMakePalette(preset string, lit bool) mcnvsPalette {
	p := mcnvsPalette{
		frameRail:       mcnvsMatSpec{color: [3]float32{0.11, 0.29, 0.52}, roughness: 0.38, metallic: 0.65},
		galvanizedSteel: mcnvsMatSpec{color: [3]float32{0.62, 0.65, 0.68}, roughness: 0.40, metallic: 0.82},
		rollerSteel:     mcnvsMatSpec{color: [3]float32{0.76, 0.78, 0.81}, roughness: 0.22, metallic: 0.92},
		beltRubber:      mcnvsMatSpec{color: [3]float32{0.10, 0.12, 0.14}, roughness: 0.84, metallic: 0.04},
		bumperGuard:     mcnvsMatSpec{color: [3]float32{0.92, 0.68, 0.08}, roughness: 0.45, metallic: 0.12},
		motorHousing:    mcnvsMatSpec{color: [3]float32{0.18, 0.24, 0.28}, roughness: 0.46, metallic: 0.72},
		scannerBody:     mcnvsMatSpec{color: [3]float32{0.12, 0.13, 0.15}, roughness: 0.36, metallic: 0.35},
		cardboardBox:    mcnvsMatSpec{color: [3]float32{0.66, 0.48, 0.30}, roughness: 0.88, metallic: 0.00},
		packingTape:     mcnvsMatSpec{color: [3]float32{0.74, 0.59, 0.40}, roughness: 0.52, metallic: 0.00},
		shippingLabel:   mcnvsMatSpec{color: [3]float32{0.92, 0.91, 0.88}, roughness: 0.72, metallic: 0.00},
		stackLightGreen: mcnvsMatSpec{color: [3]float32{0.10, 0.52, 0.20}, roughness: 0.25, metallic: 0.05},
		stackLightAmber: mcnvsMatSpec{color: [3]float32{0.75, 0.45, 0.06}, roughness: 0.25, metallic: 0.05},
		stackLightRed:   mcnvsMatSpec{color: [3]float32{0.68, 0.12, 0.10}, roughness: 0.28, metallic: 0.05},
		laserBeam:       mcnvsMatSpec{color: [3]float32{0.55, 0.05, 0.05}, roughness: 0.20, metallic: 0.05},
	}

	switch preset {
	case mcnvsMatGalvanized:
		p.frameRail = mcnvsMatSpec{color: [3]float32{0.66, 0.69, 0.72}, roughness: 0.36, metallic: 0.86}
		p.bumperGuard = mcnvsMatSpec{color: [3]float32{0.20, 0.22, 0.25}, roughness: 0.65, metallic: 0.08}
	case mcnvsMatSafetyYellow:
		p.frameRail = mcnvsMatSpec{color: [3]float32{0.88, 0.64, 0.07}, roughness: 0.40, metallic: 0.52}
		p.galvanizedSteel = mcnvsMatSpec{color: [3]float32{0.22, 0.24, 0.27}, roughness: 0.48, metallic: 0.74}
		p.bumperGuard = mcnvsMatSpec{color: [3]float32{0.14, 0.15, 0.17}, roughness: 0.55, metallic: 0.15}
	case mcnvsMatStainless:
		p.frameRail = mcnvsMatSpec{color: [3]float32{0.78, 0.80, 0.82}, roughness: 0.24, metallic: 0.94}
		p.galvanizedSteel = mcnvsMatSpec{color: [3]float32{0.74, 0.76, 0.79}, roughness: 0.28, metallic: 0.92}
		p.beltRubber = mcnvsMatSpec{color: [3]float32{0.16, 0.34, 0.42}, roughness: 0.62, metallic: 0.04}
		p.bumperGuard = mcnvsMatSpec{color: [3]float32{0.86, 0.88, 0.90}, roughness: 0.35, metallic: 0.05}
	case mcnvsMatWeathered:
		p.frameRail = mcnvsMatSpec{color: [3]float32{0.22, 0.31, 0.40}, roughness: 0.62, metallic: 0.50}
		p.galvanizedSteel = mcnvsMatSpec{color: [3]float32{0.48, 0.50, 0.51}, roughness: 0.60, metallic: 0.70}
		p.rollerSteel = mcnvsMatSpec{color: [3]float32{0.58, 0.59, 0.60}, roughness: 0.42, metallic: 0.82}
		p.beltRubber = mcnvsMatSpec{color: [3]float32{0.15, 0.15, 0.16}, roughness: 0.90, metallic: 0.02}
		p.bumperGuard = mcnvsMatSpec{color: [3]float32{0.76, 0.55, 0.14}, roughness: 0.66, metallic: 0.10}
	}

	if lit {
		p.stackLightGreen.emissive = [3]float32{0.15, 1.35, 0.32}
		p.stackLightAmber.emissive = [3]float32{1.25, 0.72, 0.08}
		p.laserBeam.color = [3]float32{1.0, 0.12, 0.10}
		p.laserBeam.emissive = [3]float32{2.2, 0.14, 0.10}
	}
	return p
}

type mcnvsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcnvsEntry struct {
	name string
	spec mcnvsMatSpec
	sub  *mcnvsSubmesh
}

type mcnvsBuilder struct {
	entries map[string]*mcnvsEntry
	order   []string
}

func mcnvsNewBuilder() *mcnvsBuilder {
	return &mcnvsBuilder{
		entries: make(map[string]*mcnvsEntry),
	}
}

func (b *mcnvsBuilder) mat(name string, spec mcnvsMatSpec) *mcnvsSubmesh {
	if e, ok := b.entries[name]; ok {
		return e.sub
	}
	sub := &mcnvsSubmesh{}
	b.entries[name] = &mcnvsEntry{
		name: name,
		spec: spec,
		sub:  sub,
	}
	b.order = append(b.order, name)
	return sub
}

// -----------------------------------------------------------------------------
// Vector & Geometry Primitives
// -----------------------------------------------------------------------------

func mcnvsV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mcnvsV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mcnvsAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mcnvsSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mcnvsScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func mcnvsCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcnvsDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mcnvsLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
}

func mcnvsNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mcnvsLen(v)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mcnvsRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return mcnvsV3(x, y, z)
}

func (s *mcnvsSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	gn := mcnvsCross(mcnvsSub(p1, p0), mcnvsSub(p2, p0))
	if mcnvsLen(gn) < 1e-10 {
		return
	}
	n = mcnvsNormalize(n)
	if mcnvsDot(gn, n) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mcnvsSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	gn := mcnvsCross(mcnvsSub(p1, p0), mcnvsSub(p2, p0))
	if mcnvsLen(gn) < 1e-10 {
		return
	}
	n = mcnvsNormalize(n)
	if mcnvsDot(gn, n) < 0 {
		p1, p3 = p3, p1
		uv1, uv3 = uv3, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mcnvsSubmesh) addQuadSmooth(p0, p1, p2, p3, n0, n1, n2, n3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	gn := mcnvsCross(mcnvsSub(p1, p0), mcnvsSub(p2, p0))
	if mcnvsLen(gn) < 1e-10 {
		return
	}
	n0 = mcnvsNormalize(n0)
	n1 = mcnvsNormalize(n1)
	n2 = mcnvsNormalize(n2)
	n3 = mcnvsNormalize(n3)
	avgN := mcnvsNormalize(mcnvsAdd(mcnvsAdd(n0, n1), mcnvsAdd(n2, n3)))
	if mcnvsDot(gn, avgN) < 0 {
		p1, p3 = p3, p1
		n1, n3 = n3, n1
		uv1, uv3 = uv3, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n0, n1, n2, n3)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mcnvsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mcnvsSubmesh) addOrientedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	center := mcnvsV3(cx, cy, cz)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mcnvsAdd(center, mcnvsRotateEuler(mcnvsV3(lx, ly, lz), rx, ry, rz))
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		return mcnvsNormalize(mcnvsRotateEuler(mcnvsV3(nx, ny, nz), rx, ry, rz))
	}

	c000 := xf(-hx, -hy, -hz)
	c100 := xf(hx, -hy, -hz)
	c110 := xf(hx, hy, -hz)
	c010 := xf(-hx, hy, -hz)
	c001 := xf(-hx, -hy, hz)
	c101 := xf(hx, -hy, hz)
	c111 := xf(hx, hy, hz)
	c011 := xf(-hx, hy, hz)

	u00, u10, u11, u01 := mcnvsV2(0, 0), mcnvsV2(1, 0), mcnvsV2(1, 1), mcnvsV2(0, 1)
	// +Z
	s.addQuad(c001, c101, c111, c011, nf(0, 0, 1), u00, u10, u11, u01)
	// -Z
	s.addQuad(c100, c000, c010, c110, nf(0, 0, -1), u00, u10, u11, u01)
	// +X
	s.addQuad(c101, c100, c110, c111, nf(1, 0, 0), u00, u10, u11, u01)
	// -X
	s.addQuad(c000, c001, c011, c010, nf(-1, 0, 0), u00, u10, u11, u01)
	// +Y
	s.addQuad(c011, c111, c110, c010, nf(0, 1, 0), u00, u10, u11, u01)
	// -Y
	s.addQuad(c000, c100, c101, c001, nf(0, -1, 0), u00, u10, u11, u01)
}

func (s *mcnvsSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcnvsSub(p1, p0)
	length := mcnvsLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	dir := mcnvsScale(axis, float32(1.0/length))
	up := mcnvsV3(0, 1, 0)
	if math.Abs(float64(mcnvsDot(dir, up))) > 0.95 {
		up = mcnvsV3(1, 0, 0)
	}
	uAxis := mcnvsNormalize(mcnvsCross(up, dir))
	vAxis := mcnvsNormalize(mcnvsCross(dir, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	radialFactor := length / slopeLen
	axialFactor := dr / slopeLen

	ring0 := make([]math3d.Vec3, segs+1)
	ring1 := make([]math3d.Vec3, segs+1)
	norms := make([]math3d.Vec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := mcnvsAdd(mcnvsScale(uAxis, ca), mcnvsScale(vAxis, sa))
		ring0[i] = mcnvsAdd(p0, mcnvsScale(rad, float32(r0)))
		ring1[i] = mcnvsAdd(p1, mcnvsScale(rad, float32(r1)))
		norms[i] = mcnvsNormalize(mcnvsAdd(
			mcnvsScale(rad, float32(radialFactor)),
			mcnvsScale(dir, float32(axialFactor)),
		))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadSmooth(
			ring0[i], ring0[i+1], ring1[i+1], ring1[i],
			norms[i], norms[i+1], norms[i+1], norms[i],
			mcnvsV2(u0, 0), mcnvsV2(u1, 0), mcnvsV2(u1, 1), mcnvsV2(u0, 1),
		)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mcnvsScale(dir, -1)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			s.addTri(
				p0, ring0[i+1], ring0[i], n0,
				mcnvsV2(0.5, 0.5),
				mcnvsV2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)),
				mcnvsV2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)),
			)
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			s.addTri(
				p1, ring1[i], ring1[i+1], n1,
				mcnvsV2(0.5, 0.5),
				mcnvsV2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)),
				mcnvsV2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)),
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Reusable Conveyor Subassemblies
// -----------------------------------------------------------------------------

// mcnvsAddHLegSupport builds an adjustable industrial H-leg floor support pair
// oriented along local X (width span) at a given world center (cx, cz), yaw ry,
// supporting a conveyor frame whose bottom sits at frameBottomY down to y=0.
func mcnvsAddHLegSupport(b *mcnvsBuilder, pal mcnvsPalette, cx, cz, spanW, frameBottomY, ry float64) {
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	rub := b.mat("belt_rubber", pal.beltRubber)

	footPadH := 0.024
	levelRodH := 0.055
	innerLegH := math.Min(0.18, math.Max(0.08, frameBottomY*0.22))
	outerLegY0 := footPadH + levelRodH + innerLegH*0.5
	outerLegH := math.Max(0.12, frameBottomY-outerLegY0)

	halfSpan := spanW * 0.5
	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), 0, ry, 0)
		return cx + float64(p.X), float64(p.Y), cz + float64(p.Z)
	}

	for _, side := range []float64{-1, 1} {
		lx := side * halfSpan
		// Rubber leveling foot pad grounded at y=0
		px, _, pz := xf(lx, 0, 0)
		rub.addCylinder(mcnvsV3(px, 0, pz), mcnvsV3(px, footPadH, pz), 0.048, 0.044, 12, true, true)
		// Anchor flange plate on top of pad
		galv.addCylinder(mcnvsV3(px, footPadH, pz), mcnvsV3(px, footPadH+0.012, pz), 0.052, 0.052, 12, true, true)
		// Threaded leveling rod
		galv.addCylinder(mcnvsV3(px, footPadH+0.012, pz), mcnvsV3(px, footPadH+levelRodH, pz), 0.014, 0.014, 8, true, true)
		// Telescoping inner square tube
		tx, ty, tz := xf(lx, footPadH+levelRodH+innerLegH*0.5, 0)
		galv.addOrientedBox(tx, ty, tz, 0.046, innerLegH, 0.046, 0, ry, 0)
		// Outer square leg column
		ox, oy, oz := xf(lx, outerLegY0+outerLegH*0.5, 0)
		galv.addOrientedBox(ox, oy, oz, 0.062, outerLegH, 0.062, 0, ry, 0)
		// Top mounting saddle plate under conveyor side channel
		mx, my, mz := xf(lx, frameBottomY-0.010, 0)
		galv.addOrientedBox(mx, my, mz, 0.095, 0.020, 0.14, 0, ry, 0)
	}

	// Horizontal H-crossbar at ~38% of leg height
	barY := math.Max(footPadH+levelRodH+0.12, frameBottomY*0.38)
	bx, by, bz := xf(0, barY, 0)
	galv.addOrientedBox(bx, by, bz, spanW-0.04, 0.048, 0.042, 0, ry, 0)

	// Upper tie bar just below the frame
	if frameBottomY > 0.50 {
		ux, uy, uz := xf(0, frameBottomY-0.055, 0)
		galv.addOrientedBox(ux, uy, uz, spanW-0.04, 0.040, 0.036, 0, ry, 0)
	}

	// Extra X-bracing for tall incline legs
	if frameBottomY > 1.05 {
		midY := (barY + frameBottomY - 0.08) * 0.5
		pA := mcnvsV3(xf(-halfSpan+0.03, barY, 0))
		pB := mcnvsV3(xf(halfSpan-0.03, frameBottomY-0.08, 0))
		pC := mcnvsV3(xf(halfSpan-0.03, barY, 0))
		pD := mcnvsV3(xf(-halfSpan+0.03, frameBottomY-0.08, 0))
		galv.addCylinder(pA, pB, 0.014, 0.014, 8, true, true)
		galv.addCylinder(pC, pD, 0.014, 0.014, 8, true, true)
		// Mid horizontal brace
		mx, my, mz := xf(0, midY, 0)
		galv.addOrientedBox(mx, my, mz, spanW-0.04, 0.034, 0.032, 0, ry, 0)
	}
}

// mcnvsAddSideCChannel builds a straight C-channel steel side rail along local Z,
// centered at (cx, cy, cz) with pitch rx and yaw ry.
// side = -1 for left (-X) rail (flanges facing inward +X), +1 for right (+X) rail (flanges facing -X).
func mcnvsAddSideCChannel(b *mcnvsBuilder, pal mcnvsPalette, cx, cy, cz, length, channelH, flangeW, side, rx, ry float64) {
	rail := b.mat("frame_rail", pal.frameRail)
	webT := 0.016
	flangeT := 0.016

	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), rx, ry, 0)
		return cx + float64(p.X), cy + float64(p.Y), cz + float64(p.Z)
	}

	// Outer vertical web
	wx, wy, wz := xf(side*(flangeW*0.5-webT*0.5), 0, 0)
	rail.addOrientedBox(wx, wy, wz, webT, channelH, length, rx, ry, 0)
	// Top flange
	tx, ty, tz := xf(0, channelH*0.5-flangeT*0.5, 0)
	rail.addOrientedBox(tx, ty, tz, flangeW, flangeT, length, rx, ry, 0)
	// Bottom flange
	bx, by, bz := xf(0, -channelH*0.5+flangeT*0.5, 0)
	rail.addOrientedBox(bx, by, bz, flangeW, flangeT, length, rx, ry, 0)
}

// mcnvsAddBumperGuard adds a raised side bumper guide rail with mounting brackets along a straight run.
func mcnvsAddBumperGuard(b *mcnvsBuilder, pal mcnvsPalette, cx, cy, cz, length, guardH, side, rx, ry float64) {
	bumper := b.mat("bumper_guard", pal.bumperGuard)
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)

	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), rx, ry, 0)
		return cx + float64(p.X), cy + float64(p.Y), cz + float64(p.Z)
	}

	// Main horizontal bumper bar
	bx, by, bz := xf(0, guardH, 0)
	bumper.addOrientedBox(bx, by, bz, 0.026, 0.044, length, rx, ry, 0)

	// Vertical mounting posts along length
	postCount := int(math.Max(2, math.Round(length/0.75)+1))
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		lz := -length*0.44 + t*length*0.88
		px, py, pz := xf(side*0.022, guardH*0.5, lz)
		galv.addOrientedBox(px, py, pz, 0.018, guardH+0.02, 0.024, rx, ry, 0)
	}
}

// mcnvsAddDriveMotor builds a side-mounted industrial AC gearmotor, cooling fins,
// junction box, and electrical control cabinet with E-stop.
func mcnvsAddDriveMotor(b *mcnvsBuilder, pal mcnvsPalette, cx, cy, cz, side, ry float64) {
	motor := b.mat("motor_housing", pal.motorHousing)
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	scan := b.mat("scanner_body", pal.scannerBody)
	bumper := b.mat("bumper_guard", pal.bumperGuard)
	redCap := b.mat("stack_light_red", pal.stackLightRed)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), 0, ry, 0)
		return mcnvsV3(cx+float64(p.X), cy+float64(p.Y), cz+float64(p.Z))
	}

	// Gearbox housing bolted to side rail
	gb := xf(side*0.075, -0.02, 0)
	motor.addOrientedBox(float64(gb.X), float64(gb.Y), float64(gb.Z), 0.14, 0.16, 0.16, 0, ry, 0)

	// Drive shaft coupling collar
	galv.addCylinder(xf(0, -0.02, 0), xf(side*0.07, -0.02, 0), 0.028, 0.028, 10, true, true)

	// Motor cylindrical body oriented along Z beside the gearbox
	m0 := xf(side*0.16, -0.02, 0.04)
	m1 := xf(side*0.16, -0.02, 0.34)
	motor.addCylinder(m0, m1, 0.082, 0.082, 16, true, true)

	// Fan shroud rear cap
	m2 := xf(side*0.16, -0.02, 0.39)
	motor.addCylinder(m1, m2, 0.084, 0.068, 16, true, true)

	// Cooling fin rings along motor barrel
	for i := 0; i < 6; i++ {
		zOff := 0.08 + float64(i)*0.042
		f0 := xf(side*0.16, -0.02, zOff)
		f1 := xf(side*0.16, -0.02, zOff+0.012)
		motor.addCylinder(f0, f1, 0.092, 0.092, 14, true, true)
	}

	// Terminal junction box on top of motor
	jb := xf(side*0.16, 0.085, 0.18)
	scan.addOrientedBox(float64(jb.X), float64(jb.Y), float64(jb.Z), 0.085, 0.055, 0.095, 0, ry, 0)

	// Side-mounted control cabinet upstream of motor
	cb := xf(side*0.10, -0.08, -0.34)
	scan.addOrientedBox(float64(cb.X), float64(cb.Y), float64(cb.Z), 0.13, 0.24, 0.20, 0, ry, 0)
	// E-stop yellow collar and red mushroom button on cabinet outer face
	es0 := xf(side*0.165, -0.03, -0.34)
	es1 := xf(side*0.185, -0.03, -0.34)
	es2 := xf(side*0.212, -0.03, -0.34)
	bumper.addCylinder(es0, es1, 0.026, 0.026, 12, true, true)
	redCap.addCylinder(es1, es2, 0.022, 0.024, 12, true, true)
}

// mcnvsAddScannerArch builds the overhead laser barcode scanner portal arch,
// optical visor, photoelectric belt sensors, glowing scan beam (when lit),
// and a 3-tier industrial Andon stack-light tower.
func mcnvsAddScannerArch(b *mcnvsBuilder, pal mcnvsPalette, cx, deckY, cz, bedW, ry float64, lit bool) {
	rail := b.mat("frame_rail", pal.frameRail)
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	scan := b.mat("scanner_body", pal.scannerBody)
	green := b.mat("stack_light_green", pal.stackLightGreen)
	amber := b.mat("stack_light_amber", pal.stackLightAmber)
	red := b.mat("stack_light_red", pal.stackLightRed)
	laser := b.mat("laser_beam", pal.laserBeam)

	postSpan := bedW + 0.16
	archClearH := 0.88
	topY := deckY + archClearH

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), 0, ry, 0)
		return mcnvsV3(cx+float64(p.X), float64(p.Y), cz+float64(p.Z))
	}

	// Twin upright gantry columns bolted to outer side channels
	for _, side := range []float64{-1, 1} {
		lx := side * (postSpan * 0.5)
		p := xf(lx, deckY+archClearH*0.5-0.04, 0)
		galv.addOrientedBox(float64(p.X), float64(p.Y), float64(p.Z), 0.056, archClearH+0.08, 0.068, 0, ry, 0)

		// Base mounting gusset flange
		bf := xf(lx-side*0.02, deckY-0.02, 0)
		rail.addOrientedBox(float64(bf.X), float64(bf.Y), float64(bf.Z), 0.09, 0.11, 0.12, 0, ry, 0)

		// Photoelectric parcel trigger sensor near belt level
		ps := xf(lx-side*0.042, deckY+0.09, 0.04)
		scan.addOrientedBox(float64(ps.X), float64(ps.Y), float64(ps.Z), 0.036, 0.052, 0.044, 0, ry, 0)

		// Mid-height side-read barcode camera pod
		sc := xf(lx-side*0.055, deckY+0.42, 0)
		scan.addOrientedBox(float64(sc.X), float64(sc.Y), float64(sc.Z), 0.068, 0.095, 0.088, 0, ry, 0)

		// Top corner diagonal gusset
		g0 := xf(lx-side*0.03, topY-0.16, 0)
		g1 := xf(lx-side*0.18, topY-0.02, 0)
		galv.addCylinder(g0, g1, 0.016, 0.016, 8, true, true)
	}

	// Top horizontal gantry crossbeam
	cb := xf(0, topY+0.028, 0)
	rail.addOrientedBox(float64(cb.X), float64(cb.Y), float64(cb.Z), postSpan+0.08, 0.068, 0.084, 0, ry, 0)

	// Overhead laser barcode scanner head housing mounted under crossbeam
	shW := math.Min(bedW*0.62, 0.56)
	sh := xf(0, topY-0.068, 0)
	scan.addOrientedBox(float64(sh.X), float64(sh.Y), float64(sh.Z), shW, 0.11, 0.15, 0, ry, 0)

	// Angled optical visor hood
	vh := xf(0, topY-0.125, 0)
	scan.addOrientedBox(float64(vh.X), float64(vh.Y), float64(vh.Z), shW*0.86, 0.032, 0.11, 0, ry, 0)

	// Laser emitter window strip
	ew := xf(0, topY-0.142, 0)
	laser.addOrientedBox(float64(ew.X), float64(ew.Y), float64(ew.Z), shW*0.72, 0.012, 0.026, 0, ry, 0)

	// Glowing laser scan fan ribbons angling down onto the parcel zone when lit
	if lit {
		fanTopY := topY - 0.148
		fanBotY := deckY + 0.035
		topHalfW := shW * 0.34
		botHalfW := bedW * 0.44

		// Thin double-sided laser curtain sheet (two closely spaced quads)
		for _, dz := range []float64{-0.004, 0.004} {
			p0 := xf(-topHalfW, fanTopY, dz)
			p1 := xf(topHalfW, fanTopY, dz)
			p2 := xf(botHalfW, fanBotY, dz*2.5)
			p3 := xf(-botHalfW, fanBotY, dz*2.5)
			n := mcnvsNormalize(mcnvsRotateEuler(mcnvsV3(0, 0, math.Copysign(1, dz)), 0, ry, 0))
			laser.addQuad(p0, p1, p2, p3, n, mcnvsV2(0, 0), mcnvsV2(1, 0), mcnvsV2(1, 1), mcnvsV2(0, 1))
		}
		// Subtle glowing laser line projected across the deck
		ll := xf(0, deckY+0.012, 0)
		laser.addOrientedBox(float64(ll.X), float64(ll.Y), float64(ll.Z), bedW*0.88, 0.006, 0.014, 0, ry, 0)
	}

	// Andon 3-tier industrial stack-light tower on the +X upright
	slX := postSpan * 0.5
	poleBase := topY + 0.062
	poleTop := poleBase + 0.18
	galv.addCylinder(xf(slX, poleBase, 0), xf(slX, poleTop, 0), 0.012, 0.012, 10, true, true)
	scan.addCylinder(xf(slX, poleBase, 0), xf(slX, poleBase+0.025, 0), 0.032, 0.026, 12, true, true)

	tierH := 0.068
	tierR := 0.034
	// Base collar
	scan.addCylinder(xf(slX, poleTop, 0), xf(slX, poleTop+0.022, 0), tierR+0.002, tierR+0.002, 14, true, true)
	// Green tier (bottom)
	yG0 := poleTop + 0.022
	green.addCylinder(xf(slX, yG0, 0), xf(slX, yG0+tierH, 0), tierR, tierR, 14, true, true)
	// Amber tier (middle)
	yA0 := yG0 + tierH + 0.008
	scan.addCylinder(xf(slX, yG0+tierH, 0), xf(slX, yA0, 0), tierR+0.002, tierR+0.002, 14, true, true)
	amber.addCylinder(xf(slX, yA0, 0), xf(slX, yA0+tierH, 0), tierR, tierR, 14, true, true)
	// Red tier (top)
	yR0 := yA0 + tierH + 0.008
	scan.addCylinder(xf(slX, yA0+tierH, 0), xf(slX, yR0, 0), tierR+0.002, tierR+0.002, 14, true, true)
	red.addCylinder(xf(slX, yR0, 0), xf(slX, yR0+tierH, 0), tierR, tierR, 14, true, true)
	// Top weather cap
	scan.addCylinder(xf(slX, yR0+tierH, 0), xf(slX, yR0+tierH+0.022, 0), tierR+0.003, tierR*0.75, 14, true, true)
}

// mcnvsAddParcel places a detailed corrugated cardboard shipping box with
// center packing tape strip and white barcode shipping label.
// The box bottom center sits at (cx, baseY, cz), rotated by pitch rx and yaw ry.
func mcnvsAddParcel(b *mcnvsBuilder, pal mcnvsPalette, cx, baseY, cz, sx, sy, sz, rx, ry float64) {
	box := b.mat("cardboard_box", pal.cardboardBox)
	tape := b.mat("packing_tape", pal.packingTape)
	label := b.mat("shipping_label", pal.shippingLabel)

	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		p := mcnvsRotateEuler(mcnvsV3(lx, ly, lz), rx, ry, 0)
		return cx + float64(p.X), baseY + float64(p.Y), cz + float64(p.Z)
	}

	// Main cardboard carton
	bx, by, bz := xf(0, sy*0.5, 0)
	box.addOrientedBox(bx, by, bz, sx, sy, sz, rx, ry, 0)

	// Center packing tape along top and lapping down front/back edges
	tx, ty, tz := xf(0, sy+0.0025, 0)
	tape.addOrientedBox(tx, ty, tz, 0.052, 0.005, sz+0.004, rx, ry, 0)
	for _, end := range []float64{-1, 1} {
		fx, fy, fz := xf(0, sy-0.032, end*(sz*0.5+0.0025))
		tape.addOrientedBox(fx, fy, fz, 0.052, 0.064, 0.005, rx, ry, 0)
	}

	// White thermal shipping barcode label on top corner
	lblW := math.Min(0.14, sx*0.38)
	lblL := math.Min(0.18, sz*0.42)
	lx, ly, lz := xf(sx*0.22, sy+0.003, -sz*0.16)
	label.addOrientedBox(lx, ly, lz, lblW, 0.004, lblL, rx, ry, 0)

	// Side barcode label on front face
	slx, sly, slz := xf(-sx*0.18, sy*0.56, sz*0.5+0.0025)
	label.addOrientedBox(slx, sly, slz, math.Min(0.12, sx*0.36), math.Min(0.08, sy*0.38), 0.004, rx, ry, 0)
}

// -----------------------------------------------------------------------------
// Style 1: Diverter (Motorized Roller-Belt Diverter Sortation Table)
// -----------------------------------------------------------------------------

func mcnvsBuildDiverter(b *mcnvsBuilder, pal mcnvsPalette, opts mcnvsOptions, rng *mcnvsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	channelH := 0.13
	flangeW := 0.055
	rollerR := 0.028
	bedCenterY := H - rollerR - 0.015
	frameBottomY := bedCenterY - channelH*0.5

	railSpan := W + flangeW
	// Main left & right C-channel side rails (split right rail around diverter takeaway opening)
	mcnvsAddSideCChannel(b, pal, -railSpan*0.5, bedCenterY, 0, L, channelH, flangeW, -1, 0, 0)

	spurW := math.Min(W*0.86, 0.78)
	spurLen := math.Max(0.85, W*1.05)
	spurZ0 := -spurW * 0.5
	spurZ1 := spurW * 0.5
	// Right rail split into upstream and downstream segments around the +X takeaway spur
	upLen := (L * 0.5) + spurZ0
	if upLen > 0.12 {
		mcnvsAddSideCChannel(b, pal, railSpan*0.5, bedCenterY, -L*0.5+upLen*0.5, upLen, channelH, flangeW, 1, 0, 0)
	}
	dnLen := (L * 0.5) - spurZ1
	if dnLen > 0.12 {
		mcnvsAddSideCChannel(b, pal, railSpan*0.5, bedCenterY, spurZ1+dnLen*0.5, dnLen, channelH, flangeW, 1, 0, 0)
	}

	// Under-bed structural cross ties
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	tieCount := int(math.Max(3, math.Round(L/0.9)+1))
	for i := 0; i < tieCount; i++ {
		z := -L*0.46 + float64(i)/float64(tieCount-1)*L*0.92
		galv.addBox(0, frameBottomY+0.025, z, W, 0.032, 0.042)
	}

	// Main steel drive rollers along Z
	roller := b.mat("roller_steel", pal.rollerSteel)
	belt := b.mat("belt_rubber", pal.beltRubber)
	rollerPitch := 0.095
	nRollers := int(math.Max(8, math.Floor((L-0.14)/rollerPitch)))
	actualPitch := (L - 0.14) / float64(nRollers-1)
	rollerHalfW := W*0.5 - 0.012
	for i := 0; i < nRollers; i++ {
		z := -L*0.5 + 0.07 + float64(i)*actualPitch
		roller.addCylinder(
			mcnvsV3(-rollerHalfW, H-rollerR, z),
			mcnvsV3(rollerHalfW, H-rollerR, z),
			rollerR, rollerR, 14, true, true,
		)
		// Bearing collars at ends
		galv.addCylinder(
			mcnvsV3(-rollerHalfW-0.015, H-rollerR, z),
			mcnvsV3(-rollerHalfW, H-rollerR, z),
			0.016, 0.016, 8, true, true,
		)
		galv.addCylinder(
			mcnvsV3(rollerHalfW, H-rollerR, z),
			mcnvsV3(rollerHalfW+0.015, H-rollerR, z),
			0.016, 0.016, 8, true, true,
		)
		// Rubber O-ring traction bands on diverter zone rollers
		if math.Abs(z) <= spurW*0.46 {
			for _, bandX := range []float64{-W * 0.28, 0, W * 0.28} {
				belt.addCylinder(
					mcnvsV3(bandX-0.014, H-rollerR, z),
					mcnvsV3(bandX+0.014, H-rollerR, z),
					rollerR+0.003, rollerR+0.003, 14, true, true,
				)
			}
		}
	}

	// Side bumper guards on main run
	guardH := 0.095
	mcnvsAddBumperGuard(b, pal, -W*0.5-0.015, H-0.02, 0, L-0.08, guardH, -1, 0, 0)
	if upLen > 0.20 {
		mcnvsAddBumperGuard(b, pal, W*0.5+0.015, H-0.02, -L*0.5+upLen*0.5, upLen-0.06, guardH, 1, 0, 0)
	}
	if dnLen > 0.20 {
		mcnvsAddBumperGuard(b, pal, W*0.5+0.015, H-0.02, spurZ1+dnLen*0.5, dnLen-0.06, guardH, 1, 0, 0)
	}

	// Right-side (+X) perpendicular takeaway chute / spur roller table
	spurStartX := W*0.5 + flangeW
	spurCenterX := spurStartX + spurLen*0.5
	mcnvsAddSideCChannel(b, pal, spurCenterX, bedCenterY, -(spurW+flangeW)*0.5, spurLen, channelH, flangeW, 1, 0, math.Pi*0.5)
	mcnvsAddSideCChannel(b, pal, spurCenterX, bedCenterY, (spurW+flangeW)*0.5, spurLen, channelH, flangeW, -1, 0, math.Pi*0.5)
	mcnvsAddBumperGuard(b, pal, spurCenterX, H-0.02, -spurW*0.5-0.015, spurLen-0.06, guardH, 1, 0, math.Pi*0.5)
	mcnvsAddBumperGuard(b, pal, spurCenterX, H-0.02, spurW*0.5+0.015, spurLen-0.06, guardH, -1, 0, math.Pi*0.5)

	nSpurRollers := int(math.Max(4, math.Floor((spurLen-0.08)/rollerPitch)))
	spurPitch := (spurLen - 0.08) / float64(nSpurRollers-1)
	for i := 0; i < nSpurRollers; i++ {
		x := spurStartX + 0.04 + float64(i)*spurPitch
		roller.addCylinder(
			mcnvsV3(x, H-rollerR, -spurW*0.5+0.012),
			mcnvsV3(x, H-rollerR, spurW*0.5-0.012),
			rollerR, rollerR, 12, true, true,
		)
	}
	// Outer H-leg support for the takeaway spur
	mcnvsAddHLegSupport(b, pal, spurStartX+spurLen-0.14, 0, spurW+0.04, frameBottomY, math.Pi*0.5)

	// Left-side (-X) Pneumatic Pusher Assembly at Z = 0
	mcnvsAddPneumaticPusher(b, pal, -W*0.5-flangeW, H, 0, spurW*0.72, frameBottomY)

	// Main H-leg floor supports along Z
	legPositions := []float64{-L * 0.42, 0, L * 0.42}
	if L > 5.5 {
		legPositions = []float64{-L * 0.44, -L * 0.15, L * 0.15, L * 0.44}
	}
	for _, lz := range legPositions {
		mcnvsAddHLegSupport(b, pal, 0, lz, W+0.04, frameBottomY, 0)
	}

	// Side-mounted drive motor and control cabinet
	mcnvsAddDriveMotor(b, pal, -W*0.5-flangeW, bedCenterY, L*0.26, -1, 0)

	// Overhead barcode scanner arch upstream of the diverter zone
	archZ := -math.Max(spurW*0.5+0.36, L*0.26)
	if archZ < -L*0.42 {
		archZ = -L * 0.34
	}
	mcnvsAddScannerArch(b, pal, 0, H, archZ, W, 0, opts.Lit)

	// Optional cardboard shipping parcels
	if opts.Parcels > 0 {
		slots := []struct {
			x, z, yaw float64
		}{
			{0, -L * 0.34, 0},
			{0, -L * 0.08, 0.04},
			{0, L * 0.28, -0.05},
			{spurStartX + spurLen*0.45, 0.0, math.Pi*0.5 + 0.03},
			{0, L * 0.10, 0.02},
		}
		for i := 0; i < opts.Parcels && i < len(slots); i++ {
			sl := slots[i]
			pw := math.Min(W*0.62, rng.rangeF(0.26, 0.46))
			pl := math.Min(0.54, rng.rangeF(0.30, 0.50))
			ph := rng.rangeF(0.18, 0.34)
			jitterX := rng.rangeF(-0.04, 0.04)
			jitterYaw := sl.yaw + rng.rangeF(-0.10, 0.10)
			if i == 3 {
				// Parcel on the takeaway spur
				pw = math.Min(spurW*0.62, pw)
				jitterX = 0
			}
			mcnvsAddParcel(b, pal, sl.x+jitterX, H, sl.z, pw, ph, pl, 0, jitterYaw)
		}
	}
}

func mcnvsAddPneumaticPusher(b *mcnvsBuilder, pal mcnvsPalette, railOuterX, deckY, cz, paddleW, frameBottomY float64) {
	rail := b.mat("frame_rail", pal.frameRail)
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	roller := b.mat("roller_steel", pal.rollerSteel)
	bumper := b.mat("bumper_guard", pal.bumperGuard)
	scan := b.mat("scanner_body", pal.scannerBody)

	cylLen := 0.54
	cylY := deckY + 0.11
	mountX := railOuterX - 0.04

	// Heavy steel mounting frame housing bolted to -X side rail
	rail.addBox(mountX-cylLen*0.45, deckY+0.02, cz, cylLen*0.95, 0.12, paddleW+0.12)
	// Support leg under outer end of pneumatic pusher frame
	outerLegX := mountX - cylLen*0.82
	galv.addCylinder(mcnvsV3(outerLegX, 0.02, cz), mcnvsV3(outerLegX, deckY-0.04, cz), 0.024, 0.024, 10, true, true)
	b.mat("belt_rubber", pal.beltRubber).addCylinder(mcnvsV3(outerLegX, 0, cz), mcnvsV3(outerLegX, 0.024, cz), 0.044, 0.042, 10, true, true)

	// Main pneumatic air cylinder barrel
	galv.addCylinder(
		mcnvsV3(mountX-cylLen, cylY, cz),
		mcnvsV3(mountX, cylY, cz),
		0.042, 0.042, 14, true, true,
	)
	// Cylinder end caps (high-vis anodized / yellow)
	bumper.addBox(mountX-cylLen-0.015, cylY, cz, 0.036, 0.10, 0.10)
	bumper.addBox(mountX+0.012, cylY, cz, 0.036, 0.10, 0.10)

	// Twin stabilizer guide rods flanking the piston
	for _, dz := range []float64{-paddleW * 0.34, paddleW * 0.34} {
		roller.addCylinder(
			mcnvsV3(mountX-cylLen*0.85, cylY, cz+dz),
			mcnvsV3(mountX+0.12, cylY, cz+dz),
			0.012, 0.012, 8, true, true,
		)
	}

	// Extended chrome piston rod
	roller.addCylinder(
		mcnvsV3(mountX+0.02, cylY, cz),
		mcnvsV3(mountX+0.14, cylY, cz),
		0.018, 0.018, 12, true, true,
	)

	// Wide UHMW pusher paddle plate facing +X
	bumper.addBox(mountX+0.155, cylY, cz, 0.030, 0.14, paddleW)
	// Solenoid valve manifold on top of cylinder
	scan.addBox(mountX-cylLen*0.5, cylY+0.068, cz, 0.12, 0.055, 0.085)
}

// -----------------------------------------------------------------------------
// Style 2: Incline (Inclined Cleated-Belt Parcel Elevation Conveyor)
// -----------------------------------------------------------------------------

func mcnvsBuildIncline(b *mcnvsBuilder, pal mcnvsPalette, opts mcnvsOptions, rng *mcnvsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	channelH := 0.14
	flangeW := 0.055
	beltThick := 0.032

	infeedLen := math.Min(0.85, L*0.22)
	outfeedLen := math.Min(0.75, L*0.20)
	rampHoriz := math.Max(0.6, L-infeedLen-outfeedLen)

	// 18 degree incline angle, clamped so elevation stays reasonable
	inclineAngle := 18.0 * math.Pi / 180.0
	rise := math.Min(1.65, rampHoriz*math.Tan(inclineAngle))
	inclineAngle = math.Atan2(rise, rampHoriz)
	rampSlopeLen := math.Hypot(rampHoriz, rise)

	zInStart := -L * 0.5
	zInEnd := zInStart + infeedLen
	zRampMid := zInEnd + rampHoriz*0.5
	zOutStart := zInEnd + rampHoriz
	zOutEnd := L * 0.5

	yLow := H
	yHigh := H + rise
	yRampMid := (yLow + yHigh) * 0.5
	// Pitch angle rx: negative rx tilts +Z upward in right-handed Y-up (y' = y*cos - z*sin => -sin(rx)*z > 0 when rx < 0)
	pitch := -inclineAngle

	belt := b.mat("belt_rubber", pal.beltRubber)
	roller := b.mat("roller_steel", pal.rollerSteel)
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)

	railSpan := W + flangeW
	bedOff := channelH * 0.5

	// 1. Horizontal infeed section
	for _, side := range []float64{-1, 1} {
		mcnvsAddSideCChannel(b, pal, side*railSpan*0.5, yLow-bedOff, zInStart+infeedLen*0.5, infeedLen, channelH, flangeW, side, 0, 0)
		mcnvsAddBumperGuard(b, pal, side*(W*0.5+0.015), yLow-0.01, zInStart+infeedLen*0.5, infeedLen-0.04, 0.10, side, 0, 0)
	}
	belt.addBox(0, yLow-beltThick*0.5, zInStart+infeedLen*0.5, W-0.02, beltThick, infeedLen)
	// Return belt underneath infeed
	belt.addBox(0, yLow-channelH+0.02, zInStart+infeedLen*0.5, W-0.04, 0.014, infeedLen-0.06)

	// Tail pulley drum at infeed nose
	roller.addCylinder(
		mcnvsV3(-W*0.5, yLow-channelH*0.5, zInStart),
		mcnvsV3(W*0.5, yLow-channelH*0.5, zInStart),
		channelH*0.44, channelH*0.44, 16, true, true,
	)

	// 2. Inclined cleated-belt ramp section
	for _, side := range []float64{-1, 1} {
		mcnvsAddSideCChannel(b, pal, side*railSpan*0.5, yRampMid-bedOff, zRampMid, rampSlopeLen+0.06, channelH, flangeW, side, pitch, 0)
		mcnvsAddBumperGuard(b, pal, side*(W*0.5+0.015), yRampMid-0.01, zRampMid, rampSlopeLen, 0.11, side, pitch, 0)
	}
	// Top carry belt & slider pan
	belt.addOrientedBox(0, yRampMid-beltThick*0.5, zRampMid, W-0.02, beltThick, rampSlopeLen+0.04, pitch, 0, 0)
	galv.addOrientedBox(0, yRampMid-beltThick-0.012, zRampMid, W-0.01, 0.018, rampSlopeLen, pitch, 0, 0)
	// Return belt run underneath
	belt.addOrientedBox(0, yRampMid-channelH+0.02, zRampMid, W-0.04, 0.014, rampSlopeLen-0.04, pitch, 0, 0)

	// Transverse rubber cleats (flights) spaced along the inclined belt
	cleatStep := 0.28
	nCleats := int(math.Max(4, math.Floor(rampSlopeLen/cleatStep)))
	for i := 0; i < nCleats; i++ {
		t := (float64(i) + 0.5) / float64(nCleats)
		localZ := (t - 0.5) * (rampSlopeLen - 0.14)
		p := mcnvsRotateEuler(mcnvsV3(0, 0.016, localZ), pitch, 0, 0)
		belt.addOrientedBox(float64(p.X), yRampMid+float64(p.Y), zRampMid+float64(p.Z), W-0.05, 0.032, 0.022, pitch, 0, 0)
	}

	// Bend rollers at lower and upper transitions
	roller.addCylinder(
		mcnvsV3(-W*0.5, yLow-channelH*0.5, zInEnd),
		mcnvsV3(W*0.5, yLow-channelH*0.5, zInEnd),
		0.036, 0.036, 12, true, true,
	)
	roller.addCylinder(
		mcnvsV3(-W*0.5, yHigh-channelH*0.5, zOutStart),
		mcnvsV3(W*0.5, yHigh-channelH*0.5, zOutStart),
		0.036, 0.036, 12, true, true,
	)

	// 3. Horizontal outfeed nose
	for _, side := range []float64{-1, 1} {
		mcnvsAddSideCChannel(b, pal, side*railSpan*0.5, yHigh-bedOff, zOutStart+outfeedLen*0.5, outfeedLen, channelH, flangeW, side, 0, 0)
		mcnvsAddBumperGuard(b, pal, side*(W*0.5+0.015), yHigh-0.01, zOutStart+outfeedLen*0.5, outfeedLen-0.04, 0.10, side, 0, 0)
	}
	belt.addBox(0, yHigh-beltThick*0.5, zOutStart+outfeedLen*0.5, W-0.02, beltThick, outfeedLen)
	belt.addBox(0, yHigh-channelH+0.02, zOutStart+outfeedLen*0.5, W-0.04, 0.014, outfeedLen-0.06)

	// Head drive pulley drum at outfeed nose
	roller.addCylinder(
		mcnvsV3(-W*0.5, yHigh-channelH*0.5, zOutEnd),
		mcnvsV3(W*0.5, yHigh-channelH*0.5, zOutEnd),
		channelH*0.46, channelH*0.46, 16, true, true,
	)

	// Graduated height H-leg supports grounded at y = 0
	mcnvsAddHLegSupport(b, pal, 0, zInStart+0.20, W+0.04, yLow-channelH, 0)
	mcnvsAddHLegSupport(b, pal, 0, zInEnd+rampHoriz*0.33, W+0.04, yLow+rise*0.33-channelH, 0)
	mcnvsAddHLegSupport(b, pal, 0, zInEnd+rampHoriz*0.72, W+0.04, yLow+rise*0.72-channelH, 0)
	mcnvsAddHLegSupport(b, pal, 0, zOutEnd-0.20, W+0.04, yHigh-channelH, 0)

	// Heavy-duty drive motor at elevated outfeed head
	mcnvsAddDriveMotor(b, pal, W*0.5+flangeW, yHigh-bedOff, zOutEnd-0.22, 1, 0)

	// Overhead barcode scanner arch on the horizontal infeed section
	mcnvsAddScannerArch(b, pal, 0, yLow, zInStart+infeedLen*0.52, W, 0, opts.Lit)

	// Optional cardboard shipping parcels riding up the incline
	if opts.Parcels > 0 {
		for i := 0; i < opts.Parcels; i++ {
			pw := math.Min(W*0.60, rng.rangeF(0.24, 0.42))
			pl := math.Min(0.46, rng.rangeF(0.26, 0.42))
			ph := rng.rangeF(0.18, 0.30)
			jx := rng.rangeF(-0.04, 0.04)
			jyaw := rng.rangeF(-0.06, 0.06)

			if i == 0 {
				// First parcel on the horizontal infeed under/near scanner
				mcnvsAddParcel(b, pal, jx, yLow, zInStart+infeedLen*0.50, pw, ph, pl, 0, jyaw)
			} else if i == opts.Parcels-1 && opts.Parcels >= 3 {
				// Last parcel on the elevated outfeed nose
				mcnvsAddParcel(b, pal, jx, yHigh, zOutStart+outfeedLen*0.50, pw, ph, pl, 0, jyaw)
			} else {
				// Parcels spaced evenly along the inclined cleated ramp
				rampCount := opts.Parcels - 1
				if opts.Parcels >= 3 {
					rampCount = opts.Parcels - 2
				}
				idx := i - 1
				frac := (float64(idx) + 0.5) / float64(rampCount)
				zPos := zInEnd + 0.18 + frac*(rampHoriz-0.36)
				yPos := yLow + (zPos-zInEnd)/rampHoriz*rise + 0.008
				mcnvsAddParcel(b, pal, jx, yPos, zPos, pw, ph, pl, pitch, jyaw)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Curve (Curved 90-Degree Tapered-Roller Corner Conveyor Module)
// -----------------------------------------------------------------------------

func mcnvsBuildCurve(b *mcnvsBuilder, pal mcnvsPalette, opts mcnvsOptions, rng *mcnvsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	channelH := 0.13
	flangeW := 0.055
	rollerRIn := 0.022
	rollerROut := 0.036
	bedCenterY := H - rollerROut - 0.015
	frameBottomY := bedCenterY - channelH*0.5

	// Inner and outer curve radii sized from Length (overall outer radius span) and Width
	rOuter := math.Max(W+0.55, L*0.72)
	rInner := rOuter - W
	rMid := (rInner + rOuter) * 0.5

	// Center the 90-degree arc around the world origin in XZ
	// Arc sweeps theta from 0 to pi/2: x = r*cos(theta) - offset, z = r*sin(theta) - offset
	arcOffset := rMid * 0.55
	arcPt := func(r, theta float64) (float64, float64) {
		return r*math.Cos(theta) - arcOffset, r*math.Sin(theta) - arcOffset
	}

	// Curved inner & outer C-channel side rails (segmented along 90 deg arc)
	segs := 20
	dTheta := (math.Pi * 0.5) / float64(segs)
	for i := 0; i < segs; i++ {
		tMid := (float64(i) + 0.5) * dTheta
		// Tangent yaw so local +Z points along increasing theta (-sin(t), cos(t))
		yaw := math.Atan2(-math.Sin(tMid), math.Cos(tMid))

		// Inner rail
		rInRail := rInner - flangeW*0.5
		segLenIn := rInRail*dTheta + 0.014
		ix, iz := arcPt(rInRail, tMid)
		mcnvsAddSideCChannel(b, pal, ix, bedCenterY, iz, segLenIn, channelH, flangeW, 1, 0, yaw)

		// Outer rail
		rOutRail := rOuter + flangeW*0.5
		segLenOut := rOutRail*dTheta + 0.018
		ox, oz := arcPt(rOutRail, tMid)
		mcnvsAddSideCChannel(b, pal, ox, bedCenterY, oz, segLenOut, channelH, flangeW, -1, 0, yaw)

		// Inner and taller outer curved bumper guards
		bumper := b.mat("bumper_guard", pal.bumperGuard)
		bix, biz := arcPt(rInner-0.015, tMid)
		bumper.addOrientedBox(bix, H+0.065, biz, 0.024, 0.040, segLenIn, 0, yaw, 0)

		box, boz := arcPt(rOuter+0.015, tMid)
		bumper.addOrientedBox(box, H+0.088, boz, 0.028, 0.056, segLenOut, 0, yaw, 0)
	}

	// Bumper guard mounting posts at intervals
	galv := b.mat("galvanized_steel", pal.galvanizedSteel)
	for i := 0; i <= 4; i++ {
		th := float64(i) * (math.Pi * 0.5) / 4.0
		yaw := math.Atan2(-math.Sin(th), math.Cos(th))
		ix, iz := arcPt(rInner-0.032, th)
		galv.addOrientedBox(ix, H+0.025, iz, 0.018, 0.11, 0.022, 0, yaw, 0)
		ox, oz := arcPt(rOuter+0.032, th)
		galv.addOrientedBox(ox, H+0.035, oz, 0.018, 0.13, 0.022, 0, yaw, 0)
	}

	// Radial tapered conical steel rollers (smaller radius inside, larger outside)
	roller := b.mat("roller_steel", pal.rollerSteel)
	arcLenOut := rOuter * math.Pi * 0.5
	nRollers := int(math.Max(10, math.Floor(arcLenOut/0.125)))
	for i := 0; i < nRollers; i++ {
		th := (float64(i) + 0.5) / float64(nRollers) * (math.Pi * 0.5)
		x0, z0 := arcPt(rInner+0.016, th)
		x1, z1 := arcPt(rOuter-0.016, th)
		// Align roller tops flush at y = H
		roller.addCylinder(
			mcnvsV3(x0, H-rollerRIn, z0),
			mcnvsV3(x1, H-rollerROut, z1),
			rollerRIn, rollerROut, 14, true, true,
		)
		// Bearing collars
		xi0, zi0 := arcPt(rInner, th)
		xo1, zo1 := arcPt(rOuter, th)
		galv.addCylinder(mcnvsV3(xi0, H-rollerRIn, zi0), mcnvsV3(x0, H-rollerRIn, z0), 0.014, 0.014, 8, true, true)
		galv.addCylinder(mcnvsV3(x1, H-rollerROut, z1), mcnvsV3(xo1, H-rollerROut, zo1), 0.016, 0.016, 8, true, true)
	}

	// Radial under-bed structural tie beams & H-leg floor supports at 0, 45, 90 degrees
	for _, frac := range []float64{0.06, 0.50, 0.94} {
		th := frac * math.Pi * 0.5
		mx, mz := arcPt(rMid, th)
		// Local X of H-leg aligns radially along (cos(th), sin(th)); local Z is tangent (-sin(th), cos(th))
		yaw := math.Atan2(-math.Sin(th), math.Cos(th))
		galv.addOrientedBox(mx, frameBottomY+0.025, mz, W, 0.032, 0.044, 0, yaw, 0)
		mcnvsAddHLegSupport(b, pal, mx, mz, W+0.04, frameBottomY, yaw)
	}

	// Drive motor & control cabinet mounted on the outer curve at 25 degrees
	mTh := 0.26 * math.Pi * 0.5
	mYaw := math.Atan2(-math.Sin(mTh), math.Cos(mTh))
	mx, mz := arcPt(rOuter+flangeW, mTh)
	mcnvsAddDriveMotor(b, pal, mx, bedCenterY, mz, -1, mYaw)

	// Overhead barcode scanner arch straddling the 45-degree midpoint of the curve
	archTh := math.Pi * 0.25
	archYaw := math.Atan2(-math.Sin(archTh), math.Cos(archTh))
	ax, az := arcPt(rMid, archTh)
	mcnvsAddScannerArch(b, pal, ax, H, az, W, archYaw, opts.Lit)

	// Optional cardboard shipping parcels following the 90-degree curve
	if opts.Parcels > 0 {
		for i := 0; i < opts.Parcels; i++ {
			frac := (float64(i) + 0.5) / float64(opts.Parcels)
			th := 0.08*(math.Pi*0.5) + frac*0.84*(math.Pi*0.5)
			yaw := math.Atan2(-math.Sin(th), math.Cos(th)) + rng.rangeF(-0.08, 0.08)
			rPos := rMid + rng.rangeF(-W*0.08, W*0.08)
			px, pz := arcPt(rPos, th)
			pw := math.Min(W*0.56, rng.rangeF(0.24, 0.40))
			pl := math.Min(0.44, rng.rangeF(0.26, 0.40))
			ph := rng.rangeF(0.18, 0.32)
			mcnvsAddParcel(b, pal, px, H, pz, pw, ph, pl, 0, yaw)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mcnvsBuildScene(opts mcnvsOptions) (*scenemodel.Built, mcnvsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcnvsDefaultStyle
	}
	if !mcnvsValidStyle(style) {
		return nil, mcnvsReport{}, fmt.Errorf("gen mesh conveyor: invalid style %q", opts.Style)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mcnvsDefaultMaterial
	}
	if !mcnvsValidMaterial(matPreset) {
		return nil, mcnvsReport{}, fmt.Errorf("gen mesh conveyor: invalid material %q", opts.Material)
	}

	defL, defW, defH := mcnvsDefaultDims(style)
	if opts.Length <= 0 {
		opts.Length = defL
	}
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.Height <= 0 {
		opts.Height = defH
	}
	opts.Style = style
	opts.Material = matPreset

	rng := mcnvsNewRNG(opts.Seed)
	pal := mcnvsMakePalette(opts.Material, opts.Lit)
	builder := mcnvsNewBuilder()

	switch opts.Style {
	case mcnvsStyleIncline:
		mcnvsBuildIncline(builder, pal, opts, rng)
	case mcnvsStyleCurve:
		mcnvsBuildCurve(builder, pal, opts, rng)
	default:
		mcnvsBuildDiverter(builder, pal, opts, rng)
	}

	// Ground mesh cleanly on y = 0
	minY := math.Inf(1)
	for _, name := range builder.order {
		e := builder.entries[name]
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		yOff := float32(minY)
		for _, name := range builder.order {
			e := builder.entries[name]
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= yOff
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(builder.order))
	matNames := make([]string, 0, len(builder.order))
	hasEmissive := false
	for _, name := range builder.order {
		e := builder.entries[name]
		if len(e.sub.positions) == 0 {
			continue
		}
		if e.spec.emissive[0] > 0 || e.spec.emissive[1] > 0 || e.spec.emissive[2] > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        e.name,
			DoubleSided: e.name == "laser_beam", // seen from both sides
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
	node := scene3d.NewNode("conveyorsort")
	if err := root.AddChild(node); err != nil {
		return nil, mcnvsReport{}, fmt.Errorf("gen mesh conveyor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"conveyorsort": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "conveyorsort",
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

	rep := mcnvsReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      mcnvsRound5(opts.Length),
		Width:       mcnvsRound5(opts.Width),
		Height:      mcnvsRound5(opts.Height),
		Parcels:     opts.Parcels,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcnvsCleanVec3(bMin),
		BoundsMax:   mcnvsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcnvsRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mcnvsCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		v[i] = mcnvsRound5(v[i])
	}
	return v
}

func mcnvsWriteGLB(outPath string, opts mcnvsOptions) (mcnvsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnvsReport{}, errors.New("gen mesh conveyor: output path is required")
	}

	built, rep, err := mcnvsBuildScene(opts)
	if err != nil {
		return mcnvsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnvsReport{}, fmt.Errorf("gen mesh conveyor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnvsReport{}, fmt.Errorf("gen mesh conveyor: mkdir: %w", err)
	}
	if err := mcnvsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnvsReport{}, fmt.Errorf("gen mesh conveyor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnvsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshconveyor-*.tmp")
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
