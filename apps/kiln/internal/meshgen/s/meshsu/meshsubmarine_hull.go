package meshsu

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	msbmhStyleNuclear  = "nuclear"
	msbmhStyleWWII     = "wwii"
	msbmhStyleResearch = "research"

	msbmhMatStealth      = "stealth"
	msbmhMatKriegsmarine = "kriegsmarine"
	msbmhMatYellow       = "yellow"
	msbmhMatWeathered    = "weathered"
	msbmhMatArctic       = "arctic"

	msbmhDefaultStyle  = msbmhStyleNuclear
	msbmhDefaultCradle = true
	msbmhDefaultLit    = true
	msbmhDefaultSeed   = int64(1)
)

type msbmhOptions struct {
	Style    string
	Length   float64
	Beam     float64
	Height   float64
	Material string
	Cradle   bool
	Lit      bool
	Seed     int64
}

type msbmhReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Beam        float64    `json:"beam"`
	Height      float64    `json:"height"`
	Cradle      bool       `json:"cradle"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   int        `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msbmhResult struct {
	clikit.Result
	msbmhReport
}

func msbmhValidStyle(s string) bool {
	switch s {
	case msbmhStyleNuclear, msbmhStyleWWII, msbmhStyleResearch:
		return true
	default:
		return false
	}
}

func msbmhValidMaterial(m string) bool {
	switch m {
	case msbmhMatStealth, msbmhMatKriegsmarine, msbmhMatYellow, msbmhMatWeathered, msbmhMatArctic:
		return true
	default:
		return false
	}
}

func msbmhDefaultMaterialForStyle(style string) string {
	switch style {
	case msbmhStyleWWII:
		return msbmhMatKriegsmarine
	case msbmhStyleResearch:
		return msbmhMatYellow
	default:
		return msbmhMatStealth
	}
}

// msbmhStyles are the -style values of gen mesh submarine that build the hulls kiln gen mesh submarinehull built before it was merged into submarine, each naming the submarinehull style it builds.
var msbmhStyles = map[string]string{
	"nuclear":              msbmhStyleNuclear,
	"wwii":                 msbmhStyleWWII,
	"bathyscaphe-explorer": msbmhStyleResearch,
}

// msbmhStyleNames lists msbmhStyles in help order.
var msbmhStyleNames = []string{"nuclear", "wwii", "bathyscaphe-explorer"}

// msubVariantOnly are the flags gen mesh submarine reads only for the styles merged from submarinehull and submersible.
var msubVariantOnly = []string{"beam", "height", "material", "cradle", "arms", "seed"}

// msubVariantFlags are the flags of the styles merged from submarinehull and submersible.
type msubVariantFlags struct {
	beam, height float64
	material     string
	cradle, arms bool
	seed         int64
}

func (f *msubVariantFlags) define(fs *flag.FlagSet) {
	hull := strings.Join(msbmhStyleNames, ", ")
	sub := strings.Join(msbmsStyleNames, ", ")
	fs.Float64Var(&f.beam, "beam", 0, fmt.Sprintf("with %s, overall X-axis hull `beam` in meters (0 uses style default); with %s, %.1f..%.1f, default %.1f", hull, sub, msbmsMinWidth, msbmsMaxWidth, msbmsDefaultWidth))
	fs.Float64Var(&f.height, "height", 0, fmt.Sprintf("with %s, overall Y-axis `height` in meters including sail and cradle (0 uses style default); with %s, %.1f..%.1f, default %.1f", hull, sub, msbmsMinHeight, msbmsMaxHeight, msbmsDefaultHeight))
	fs.StringVar(&f.material, "material", "", "with "+hull+", material `preset`: stealth, kriegsmarine, yellow, weathered, or arctic (empty uses style default)")
	fs.BoolVar(&f.cradle, "cradle", msbmhDefaultCradle, "with "+hull+", include drydock timber-and-steel keel cradle blocks supporting the hull")
	fs.BoolVar(&f.arms, "arms", msbmsDefaultArms, "with "+sub+", deploy twin articulated hydraulic manipulator arms")
	fs.Int64Var(&f.seed, "seed", msbmhDefaultSeed, "with "+hull+", "+sub+", deterministic PRNG `seed` for layout and pose variation")
}

// msubVariantArgs are the submarine flags the styles merged from submarinehull and submersible read.
type msubVariantArgs struct {
	style  string
	length float64
	lit    bool
	out    string
	asJSON bool
	own    msubVariantFlags
}

// msbmhRun builds a submarinehull style with its own builder: -length, -beam, -height, -material, -cradle, -lit and -seed keep their names and submarinehull's defaults.
func msbmhRun(a *clikit.IO, set map[string]bool, v msubVariantArgs) error {
	for _, name := range []string{"arms", "hull-color", "trim-color", "glass-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	var length float64
	if set["length"] {
		length = v.length
	}
	lit := msbmhDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	beam, height, material := v.own.beam, v.own.height, v.own.material
	matNorm := strings.ToLower(strings.TrimSpace(material))
	if matNorm != "" && !msbmhValidMaterial(matNorm) {
		return clikit.Usagef("-material must be stealth, kriegsmarine, yellow, weathered, or arctic, got %q", material)
	}
	if !msbmhIsFinite(length) || length < 0 {
		return clikit.Usagef("-length must be finite and >= 0, got %v", length)
	}
	if !msbmhIsFinite(beam) || beam < 0 {
		return clikit.Usagef("-beam must be finite and >= 0, got %v", beam)
	}
	if !msbmhIsFinite(height) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}

	opts := msbmhOptions{
		Style:    msbmhStyles[v.style],
		Length:   length,
		Beam:     beam,
		Height:   height,
		Material: matNorm,
		Cradle:   v.own.cradle,
		Lit:      lit,
		Seed:     v.own.seed,
	}

	rep, err := msbmhWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := msbmhResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmarine"},
		msbmhReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, cradle=%t, lit=%t, mats=%d, verts=%d, tris=%d)\n",
			rep.Output, v.style, rep.Material, rep.Beam, rep.Height, rep.Length, rep.Cradle, rep.Lit, rep.Materials, rep.Vertices, rep.Triangles)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

type msbmhNormalizedOpts struct {
	style    string
	material string
	length   float64
	beam     float64
	height   float64
	cradle   bool
	lit      bool
	seed     int64
}

func msbmhNormalizeOptions(opts msbmhOptions) (msbmhNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msbmhDefaultStyle
	}
	if !msbmhValidStyle(style) {
		return msbmhNormalizedOpts{}, fmt.Errorf("gen mesh submarinehull: unsupported style %q", opts.Style)
	}
	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = msbmhDefaultMaterialForStyle(style)
	}
	if !msbmhValidMaterial(mat) {
		return msbmhNormalizedOpts{}, fmt.Errorf("gen mesh submarinehull: unsupported material %q", opts.Material)
	}
	if !msbmhIsFinite(opts.Length) || opts.Length < 0 {
		return msbmhNormalizedOpts{}, fmt.Errorf("gen mesh submarinehull: length must be finite and >= 0, got %v", opts.Length)
	}
	if !msbmhIsFinite(opts.Beam) || opts.Beam < 0 {
		return msbmhNormalizedOpts{}, fmt.Errorf("gen mesh submarinehull: beam must be finite and >= 0, got %v", opts.Beam)
	}
	if !msbmhIsFinite(opts.Height) || opts.Height < 0 {
		return msbmhNormalizedOpts{}, fmt.Errorf("gen mesh submarinehull: height must be finite and >= 0, got %v", opts.Height)
	}
	return msbmhNormalizedOpts{
		style:    style,
		material: mat,
		length:   opts.Length,
		beam:     opts.Beam,
		height:   opts.Height,
		cradle:   opts.Cradle,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Mesh builder & material buckets
// -----------------------------------------------------------------------------

type msbmhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msbmhSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msbmhNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msbmhSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msbmhSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	nx, ny, nz := msbmhTriNormal(p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], p2[0], p2[1], p2[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

type msbmhBuckets struct {
	hullPrimary   *msbmhSubmesh
	hullSecondary *msbmhSubmesh
	deckCasing    *msbmhSubmesh
	darkMetal     *msbmhSubmesh
	chromeMast    *msbmhSubmesh
	bronzeProp    *msbmhSubmesh
	acrylicGlass  *msbmhSubmesh
	cradleTimber  *msbmhSubmesh
	cradleSteel   *msbmhSubmesh
	navPort       *msbmhSubmesh
	navStarboard  *msbmhSubmesh
	floodlight    *msbmhSubmesh
}

func msbmhNewBuckets() *msbmhBuckets {
	return &msbmhBuckets{
		hullPrimary:   &msbmhSubmesh{},
		hullSecondary: &msbmhSubmesh{},
		deckCasing:    &msbmhSubmesh{},
		darkMetal:     &msbmhSubmesh{},
		chromeMast:    &msbmhSubmesh{},
		bronzeProp:    &msbmhSubmesh{},
		acrylicGlass:  &msbmhSubmesh{},
		cradleTimber:  &msbmhSubmesh{},
		cradleSteel:   &msbmhSubmesh{},
		navPort:       &msbmhSubmesh{},
		navStarboard:  &msbmhSubmesh{},
		floodlight:    &msbmhSubmesh{},
	}
}

func (b *msbmhBuckets) all() []*msbmhSubmesh {
	return []*msbmhSubmesh{
		b.hullPrimary, b.hullSecondary, b.deckCasing, b.darkMetal,
		b.chromeMast, b.bronzeProp, b.acrylicGlass, b.cradleTimber,
		b.cradleSteel, b.navPort, b.navStarboard, b.floodlight,
	}
}

func msbmhGroundAndFit(b *msbmhBuckets, targetBeam, targetHeight, targetLength float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if math.IsInf(bMin[1], 1) {
		return
	}

	curBeam := bMax[0] - bMin[0]
	curHeight := bMax[1] - bMin[1]
	curLength := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetBeam > 0 && curBeam > 1e-6 {
		sx = targetBeam / curBeam
	}
	if targetHeight > 0 && curHeight > 1e-6 {
		sy = targetHeight / curHeight
	}
	if targetLength > 0 && curLength > 1e-6 {
		sz = targetLength / curLength
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sm := range b.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sm.normals[i]
				nx, ny, nz := msbmhNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Material presets & scene construction
// -----------------------------------------------------------------------------

type msbmhPalette struct {
	primaryHex     string
	primaryMetal   float32
	primaryRough   float32
	primaryCoat    float32
	secondaryHex   string
	secondaryMetal float32
	secondaryRough float32
	deckHex        string
	deckMetal      float32
	deckRough      float32
	darkMetalHex   string
	chromeHex      string
	bronzeHex      string
	bronzeRough    float32
	glassHex       string
	timberHex      string
	cradleSteelHex string
}

func msbmhResolvePalette(preset string) msbmhPalette {
	switch preset {
	case msbmhMatKriegsmarine:
		return msbmhPalette{
			primaryHex:     "#58636d",
			primaryMetal:   0.52,
			primaryRough:   0.56,
			primaryCoat:    0.0,
			secondaryHex:   "#2e363d",
			secondaryMetal: 0.46,
			secondaryRough: 0.64,
			deckHex:        "#4b443b",
			deckMetal:      0.18,
			deckRough:      0.78,
			darkMetalHex:   "#1f2428",
			chromeHex:      "#b8c2cc",
			bronzeHex:      "#a87c3e",
			bronzeRough:    0.34,
			glassHex:       "#193040",
			timberHex:      "#6e5136",
			cradleSteelHex: "#3a4048",
		}
	case msbmhMatYellow:
		return msbmhPalette{
			primaryHex:     "#e6b31a",
			primaryMetal:   0.22,
			primaryRough:   0.28,
			primaryCoat:    0.80,
			secondaryHex:   "#d4dce3",
			secondaryMetal: 0.25,
			secondaryRough: 0.34,
			deckHex:        "#2d343b",
			deckMetal:      0.24,
			deckRough:      0.72,
			darkMetalHex:   "#20262c",
			chromeHex:      "#d0d8e0",
			bronzeHex:      "#c28d3e",
			bronzeRough:    0.26,
			glassHex:       "#1b4e6e",
			timberHex:      "#78573a",
			cradleSteelHex: "#353c45",
		}
	case msbmhMatWeathered:
		return msbmhPalette{
			primaryHex:     "#46565b",
			primaryMetal:   0.45,
			primaryRough:   0.74,
			primaryCoat:    0.0,
			secondaryHex:   "#6b3a2b",
			secondaryMetal: 0.32,
			secondaryRough: 0.80,
			deckHex:        "#313638",
			deckMetal:      0.30,
			deckRough:      0.84,
			darkMetalHex:   "#1c2023",
			chromeHex:      "#9ea8b0",
			bronzeHex:      "#846d46",
			bronzeRough:    0.48,
			glassHex:       "#182d38",
			timberHex:      "#5c4632",
			cradleSteelHex: "#3a3634",
		}
	case msbmhMatArctic:
		return msbmhPalette{
			primaryHex:     "#cdd8e2",
			primaryMetal:   0.28,
			primaryRough:   0.38,
			primaryCoat:    0.45,
			secondaryHex:   "#d84c18",
			secondaryMetal: 0.18,
			secondaryRough: 0.36,
			deckHex:        "#293138",
			deckMetal:      0.28,
			deckRough:      0.74,
			darkMetalHex:   "#1e252c",
			chromeHex:      "#d4dce4",
			bronzeHex:      "#ba8940",
			bronzeRough:    0.28,
			glassHex:       "#16384e",
			timberHex:      "#70543a",
			cradleSteelHex: "#3b444e",
		}
	default: // stealth
		return msbmhPalette{
			primaryHex:     "#23282e",
			primaryMetal:   0.16,
			primaryRough:   0.78,
			primaryCoat:    0.0,
			secondaryHex:   "#191d22",
			secondaryMetal: 0.34,
			secondaryRough: 0.68,
			deckHex:        "#1d2227",
			deckMetal:      0.20,
			deckRough:      0.84,
			darkMetalHex:   "#13171b",
			chromeHex:      "#c2cbd4",
			bronzeHex:      "#bd8a3c",
			bronzeRough:    0.24,
			glassHex:       "#122432",
			timberHex:      "#6c5036",
			cradleSteelHex: "#363c44",
		}
	}
}

func msbmhBuildScene(opts msbmhOptions) (*scenemodel.Built, msbmhReport, error) {
	cfg, err := msbmhNormalizeOptions(opts)
	if err != nil {
		return nil, msbmhReport{}, err
	}

	b := msbmhNewBuckets()
	rng := msbmhNewRNG(cfg.seed)

	switch cfg.style {
	case msbmhStyleWWII:
		msbmhBuildWWII(cfg, rng, b)
	case msbmhStyleResearch:
		msbmhBuildResearch(cfg, rng, b)
	default:
		msbmhBuildNuclear(cfg, rng, b)
	}

	msbmhGroundAndFit(b, cfg.beam, cfg.height, cfg.length)

	pal := msbmhResolvePalette(cfg.material)
	primaryRGB := msbmhMustHexLinear(pal.primaryHex)
	secondaryRGB := msbmhMustHexLinear(pal.secondaryHex)
	deckRGB := msbmhMustHexLinear(pal.deckHex)
	darkMetalRGB := msbmhMustHexLinear(pal.darkMetalHex)
	chromeRGB := msbmhMustHexLinear(pal.chromeHex)
	bronzeRGB := msbmhMustHexLinear(pal.bronzeHex)
	glassRGB := msbmhMustHexLinear(pal.glassHex)
	timberRGB := msbmhMustHexLinear(pal.timberHex)
	cradleSteelRGB := msbmhMustHexLinear(pal.cradleSteelHex)

	portRGB := msbmhMustHexLinear("#8a1818")
	stbdRGB := msbmhMustHexLinear("#167a36")
	floodRGB := msbmhMustHexLinear("#dce6ee")

	var portEmissive, stbdEmissive, floodEmissive math3d.Vec3
	if cfg.lit {
		portEmissive = math3d.Vec3{X: 2.6, Y: 0.14, Z: 0.10}
		stbdEmissive = math3d.Vec3{X: 0.12, Y: 2.5, Z: 0.36}
		floodEmissive = math3d.Vec3{X: 2.8, Y: 2.65, Z: 2.3}
	}

	specs := []struct {
		mesh *msbmhSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.hullPrimary,
			mat: scenemodel.Material{
				Name:               "sub_hull_primary",
				DoubleSided:        true,
				BaseColor:          math3d.Vec4{X: float32(primaryRGB[0]), Y: float32(primaryRGB[1]), Z: float32(primaryRGB[2]), W: 1.0},
				Metallic:           pal.primaryMetal,
				Roughness:          pal.primaryRough,
				Clearcoat:          pal.primaryCoat,
				ClearcoatRoughness: 0.14,
			},
		},
		{
			mesh: b.hullSecondary,
			mat: scenemodel.Material{
				Name:        "sub_hull_secondary",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(secondaryRGB[0]), Y: float32(secondaryRGB[1]), Z: float32(secondaryRGB[2]), W: 1.0},
				Metallic:    pal.secondaryMetal,
				Roughness:   pal.secondaryRough,
			},
		},
		{
			mesh: b.deckCasing,
			mat: scenemodel.Material{
				Name:      "sub_deck_casing",
				BaseColor: math3d.Vec4{X: float32(deckRGB[0]), Y: float32(deckRGB[1]), Z: float32(deckRGB[2]), W: 1.0},
				Metallic:  pal.deckMetal,
				Roughness: pal.deckRough,
			},
		},
		{
			mesh: b.darkMetal,
			mat: scenemodel.Material{
				Name:      "sub_dark_metal",
				BaseColor: math3d.Vec4{X: float32(darkMetalRGB[0]), Y: float32(darkMetalRGB[1]), Z: float32(darkMetalRGB[2]), W: 1.0},
				Metallic:  0.76,
				Roughness: 0.46,
			},
		},
		{
			mesh: b.chromeMast,
			mat: scenemodel.Material{
				Name:      "sub_chrome_mast",
				BaseColor: math3d.Vec4{X: float32(chromeRGB[0]), Y: float32(chromeRGB[1]), Z: float32(chromeRGB[2]), W: 1.0},
				Metallic:  0.94,
				Roughness: 0.18,
			},
		},
		{
			mesh: b.bronzeProp,
			mat: scenemodel.Material{
				Name:        "sub_bronze_propeller",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(bronzeRGB[0]), Y: float32(bronzeRGB[1]), Z: float32(bronzeRGB[2]), W: 1.0},
				Metallic:    0.92,
				Roughness:   pal.bronzeRough,
			},
		},
		{
			mesh: b.acrylicGlass,
			mat: scenemodel.Material{
				Name:               "sub_acrylic_viewport",
				BaseColor:          math3d.Vec4{X: float32(glassRGB[0]), Y: float32(glassRGB[1]), Z: float32(glassRGB[2]), W: 1.0},
				Metallic:           0.08,
				Roughness:          0.06,
				Clearcoat:          1.0,
				ClearcoatRoughness: 0.04,
			},
		},
		{
			mesh: b.cradleTimber,
			mat: scenemodel.Material{
				Name:      "sub_cradle_timber",
				BaseColor: math3d.Vec4{X: float32(timberRGB[0]), Y: float32(timberRGB[1]), Z: float32(timberRGB[2]), W: 1.0},
				Metallic:  0.02,
				Roughness: 0.86,
			},
		},
		{
			mesh: b.cradleSteel,
			mat: scenemodel.Material{
				Name:      "sub_cradle_steel",
				BaseColor: math3d.Vec4{X: float32(cradleSteelRGB[0]), Y: float32(cradleSteelRGB[1]), Z: float32(cradleSteelRGB[2]), W: 1.0},
				Metallic:  0.78,
				Roughness: 0.52,
			},
		},
		{
			mesh: b.navPort,
			mat: scenemodel.Material{
				Name:      "sub_nav_port_red",
				BaseColor: math3d.Vec4{X: float32(portRGB[0]), Y: float32(portRGB[1]), Z: float32(portRGB[2]), W: 1.0},
				Metallic:  0.05,
				Roughness: 0.16,
				Emissive:  portEmissive,
			},
		},
		{
			mesh: b.navStarboard,
			mat: scenemodel.Material{
				Name:      "sub_nav_starboard_green",
				BaseColor: math3d.Vec4{X: float32(stbdRGB[0]), Y: float32(stbdRGB[1]), Z: float32(stbdRGB[2]), W: 1.0},
				Metallic:  0.05,
				Roughness: 0.16,
				Emissive:  stbdEmissive,
			},
		},
		{
			mesh: b.floodlight,
			mat: scenemodel.Material{
				Name:      "sub_floodlight",
				BaseColor: math3d.Vec4{X: float32(floodRGB[0]), Y: float32(floodRGB[1]), Z: float32(floodRGB[2]), W: 1.0},
				Metallic:  0.05,
				Roughness: 0.14,
				Emissive:  floodEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("submarine_hull")
	if err := root.AddChild(node); err != nil {
		return nil, msbmhReport{}, fmt.Errorf("gen mesh submarinehull: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"submarine_hull": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "submarine_hull",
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

	cleanMin := msbmhCleanVec3(bMin)
	cleanMax := msbmhCleanVec3(bMax)
	rep := msbmhReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Length:      msbmhRound4(cleanMax[2] - cleanMin[2]),
		Beam:        msbmhRound4(cleanMax[0] - cleanMin[0]),
		Height:      msbmhRound4(cleanMax[1] - cleanMin[1]),
		Cradle:      cfg.cradle,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   len(parts),
		BoundsMin:   cleanMin,
		BoundsMax:   cleanMax,
	}
	return built, rep, nil
}

func msbmhWriteGLB(outPath string, opts msbmhOptions) (msbmhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbmhReport{}, errors.New("gen mesh submarinehull: output path is required")
	}
	built, rep, err := msbmhBuildScene(opts)
	if err != nil {
		return msbmhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbmhReport{}, fmt.Errorf("gen mesh submarinehull: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msbmhReport{}, fmt.Errorf("gen mesh submarinehull: mkdir: %w", err)
	}
	if err := msbmhWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbmhReport{}, fmt.Errorf("gen mesh submarinehull: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Modern Nuclear Attack Teardrop Submarine (SSN)
// -----------------------------------------------------------------------------

func msbmhNuclearHullRadius(u float64, maxR float64) float64 {
	// u in [0, 1] from stern (0) to bow (1).
	// Albacore teardrop profile: parabolic stern taper, parallel midbody, elliptical sonar dome bow.
	if u <= 0 || u >= 1 {
		return 0
	}
	if u < 0.34 {
		t := u / 0.34
		// Smooth parabolic run from tail cone into midbody.
		return maxR * math.Pow(t, 0.58)
	}
	if u <= 0.78 {
		return maxR
	}
	// Elliptical bow dome (Myring n=2.1).
	t := (u - 0.78) / 0.22
	v := 1.0 - math.Pow(t, 2.1)
	if v <= 0 {
		return 0
	}
	return maxR * math.Pow(v, 0.48)
}

func msbmhBuildNuclear(cfg msbmhNormalizedOpts, rng *msbmhRNG, b *msbmhBuckets) {
	hullLen := 38.0
	maxR := 2.30
	centerY := 3.10
	zStern := -0.5 * hullLen
	zBow := 0.5 * hullLen

	// 1. Main teardrop pressure hull (lathed body of revolution).
	stations := 38
	ring := make([]msbmhLatheRing, stations+1)
	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations)
		z := zStern + u*hullLen
		r := msbmhNuclearHullRadius(u, maxR)
		ring[i] = msbmhLatheRing{z: z, rx: r, ry: r, yOff: centerY}
	}
	msbmhAddLathe(b.hullPrimary, ring, 28)

	// Subtle circumferential hull weld / anechoic section seam rings.
	for _, u := range []float64{0.24, 0.40, 0.56, 0.72, 0.84} {
		r := msbmhNuclearHullRadius(u, maxR)
		z := zStern + u*hullLen
		msbmhAddLathe(b.hullSecondary, []msbmhLatheRing{
			{z: z - 0.08, rx: r * 0.995, ry: r * 0.995, yOff: centerY},
			{z: z - 0.04, rx: r + 0.035, ry: r + 0.035, yOff: centerY},
			{z: z + 0.04, rx: r + 0.035, ry: r + 0.035, yOff: centerY},
			{z: z + 0.08, rx: r * 0.995, ry: r * 0.995, yOff: centerY},
		}, 28)
	}

	// Lower dark anti-fouling keel strake along the parallel midbody.
	msbmhAddBox(b.hullSecondary, [3]float64{0, centerY - maxR - 0.04, 0.4}, [3]float64{0.55, 0.20, hullLen * 0.46}, msbmhMat3Identity())

	// 2. Flat dorsal walking casing / deck spine with escape hatches and cleats.
	deckY := centerY + maxR*0.90
	deckZ0 := zStern + hullLen*0.18
	deckZ1 := zStern + hullLen*0.84
	deckLen := deckZ1 - deckZ0
	msbmhAddBox(b.deckCasing, [3]float64{0, deckY + 0.10, 0.5 * (deckZ0 + deckZ1)}, [3]float64{1.45, 0.34, deckLen}, msbmhMat3Identity())
	// Tapered nose and tail fairings on the dorsal casing.
	msbmhAddBox(b.hullSecondary, [3]float64{0, deckY + 0.02, deckZ1 + 0.65}, [3]float64{1.10, 0.24, 1.35}, msbmhRotX(0.14))
	msbmhAddBox(b.hullSecondary, [3]float64{0, deckY - 0.02, deckZ0 - 0.75}, [3]float64{1.05, 0.22, 1.50}, msbmhRotX(-0.14))

	// Dorsal escape trunk hatches (fore & aft of sail).
	for _, hz := range []float64{zStern + hullLen*0.30, zStern + hullLen*0.76} {
		msbmhAddCylinderY(b.hullSecondary, 0, deckY+0.26, hz, 0.48, 0.44, 0.14, 18)
		msbmhAddCylinderY(b.chromeMast, 0, deckY+0.40, hz, 0.20, 0.20, 0.05, 14)
		msbmhAddTorusY(b.darkMetal, 0, deckY+0.39, hz, 0.32, 0.03, 16, 8)
	}

	// Retractable deck cleats and safety stanchion sockets along the walking deck.
	for i := 0; i < 6; i++ {
		z := deckZ0 + 1.8 + float64(i)*(deckLen-3.6)/5.0
		if z > 3.2 && z < 10.6 {
			continue // skip sail footprint
		}
		for _, side := range []float64{-1, 1} {
			msbmhAddBox(b.darkMetal, [3]float64{side * 0.62, deckY + 0.29, z}, [3]float64{0.10, 0.08, 0.22}, msbmhMat3Identity())
		}
	}

	// Ballast flood vents (limber slots) along both lower casing flanks.
	ventCount := 9 + int(rng.nextUint64()%3)
	for i := 0; i < ventCount; i++ {
		u := 0.24 + 0.54*float64(i)/float64(ventCount-1)
		z := zStern + u*hullLen
		r := msbmhNuclearHullRadius(u, maxR)
		for _, side := range []float64{-1, 1} {
			msbmhAddBox(b.darkMetal, [3]float64{side * (r * 0.86), centerY + r*0.52, z}, [3]float64{0.10, 0.18, 0.72}, msbmhRotZ(side*-0.52))
		}
	}

	// 3. Recessed torpedo tube bow doors (2 per side on forward lower bow quarters).
	for _, side := range []float64{-1, 1} {
		for row := 0; row < 2; row++ {
			u := 0.855 + float64(row)*0.032
			z := zStern + u*hullLen
			r := msbmhNuclearHullRadius(u, maxR)
			ang := 0.22 + float64(row)*0.34
			x := side * r * math.Cos(ang) * 0.96
			y := centerY - r*math.Sin(ang)*0.62
			rot := msbmhMat3Mul(msbmhRotY(side*0.28), msbmhRotZ(side*0.24))
			// Outer beveled frame
			msbmhAddBox(b.hullSecondary, [3]float64{x, y, z}, [3]float64{0.14, 0.44, 0.62}, rot)
			// Dark recessed muzzle pocket
			msbmhAddBox(b.darkMetal, [3]float64{x + side*0.04, y, z}, [3]float64{0.10, 0.32, 0.48}, rot)
		}
	}

	// 4. Hydrofoil conning tower / sail with fairwater diving planes & periscope/radar masts.
	sailZ := zStern + hullLen*0.64
	sailChord := 6.2
	sailThick := 1.48
	sailH := 3.15
	sailBaseY := centerY + maxR*0.76
	msbmhAddVerticalAirfoil(b.hullPrimary, 0, sailBaseY, sailZ, sailChord, sailThick, sailH, 0.82, 0.18, 20)
	// Sail top coaming lip & bridge recess.
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, sailBaseY+sailH-0.14, sailZ-0.08, sailChord*0.84, sailThick*0.86, 0.24, 0.96, 0.0, 18)
	msbmhAddBox(b.darkMetal, [3]float64{0, sailBaseY + sailH + 0.06, sailZ + 1.05}, [3]float64{0.72, 0.10, 1.35}, msbmhMat3Identity())
	// Small bridge windscreen visor on forward sail lip.
	msbmhAddBox(b.acrylicGlass, [3]float64{0, sailBaseY + sailH - 0.30, sailZ + sailChord*0.36}, [3]float64{0.76, 0.24, 0.22}, msbmhRotX(-0.22))

	// Sail-mounted fairwater diving planes (port & starboard hydrofoils).
	planeY := sailBaseY + sailH*0.58
	planeZ := sailZ + 0.55
	for _, side := range []float64{-1, 1} {
		msbmhAddHorizontalFin(b.hullSecondary, side*0.55, planeY, planeZ, side*2.35, 1.35, 0.24, 0.68, -0.35)
		// Wingtip fairing pod
		msbmhAddCylinderZ(b.darkMetal, side*2.90, planeY, planeZ-0.25, 0.09, 0.07, 0.95, 10)
	}

	// Telescoping periscope, radar scanner, snorkel mast, and whip comms mast.
	mastBaseY := sailBaseY + sailH
	pHeight := 1.55 + rng.rangeF(-0.15, 0.35)
	rHeight := 1.25 + rng.rangeF(-0.12, 0.25)
	sHeight := 0.95 + rng.rangeF(-0.10, 0.20)
	// Attack periscope
	msbmhAddCylinderY(b.chromeMast, -0.18, mastBaseY, sailZ+0.70, 0.085, 0.065, pHeight, 12)
	msbmhAddBox(b.darkMetal, [3]float64{-0.18, mastBaseY + pHeight + 0.12, sailZ + 0.78}, [3]float64{0.18, 0.24, 0.30}, msbmhMat3Identity())
	msbmhAddBox(b.acrylicGlass, [3]float64{-0.18, mastBaseY + pHeight + 0.14, sailZ + 0.94}, [3]float64{0.12, 0.12, 0.05}, msbmhMat3Identity())
	// Photonics / radar mast with slotted X-band scanner bar
	msbmhAddCylinderY(b.chromeMast, 0.20, mastBaseY, sailZ-0.05, 0.095, 0.075, rHeight, 12)
	msbmhAddBox(b.darkMetal, [3]float64{0.20, mastBaseY + rHeight + 0.10, sailZ - 0.05}, [3]float64{0.82, 0.14, 0.18}, msbmhMat3Identity())
	// Snorkel induction mast
	msbmhAddCylinderY(b.hullSecondary, 0.0, mastBaseY, sailZ-0.85, 0.13, 0.11, sHeight, 12)
	msbmhAddBox(b.darkMetal, [3]float64{0.0, mastBaseY + sHeight + 0.10, sailZ - 0.85}, [3]float64{0.30, 0.22, 0.36}, msbmhMat3Identity())
	// Slim whip comms antenna
	msbmhAddCylinderY(b.chromeMast, 0.0, mastBaseY, sailZ-1.55, 0.032, 0.015, pHeight+0.55, 8)

	// 5. Cruciform stern stabilizers (upper/lower vertical rudders + port/starboard diving planes).
	sternFinZ := zStern + 2.85
	// Upper vertical rudder
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, centerY+0.35, sternFinZ, 2.55, 0.34, 2.35, 0.56, -0.55, 14)
	// Lower vertical ventral stabilizer fin
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, centerY-2.25, sternFinZ, 2.35, 0.32, 1.95, 0.58, 0.42, 14)
	// Port & starboard horizontal stern diving planes + tip sonar pods
	for _, side := range []float64{-1, 1} {
		msbmhAddHorizontalFin(b.hullSecondary, side*0.42, centerY, sternFinZ, side*2.45, 2.30, 0.30, 0.58, -0.45)
		msbmhAddCylinderZ(b.darkMetal, side*2.86, centerY, sternFinZ-0.30, 0.12, 0.09, 1.45, 12)
	}

	// 6. Multi-blade skewed bronze propeller (7 scimitar blades) on stern tail shaft.
	msbmhAddPropeller(b.bronzeProp, b.darkMetal, 0, centerY, zStern-0.35, 1.28, 7, 0.55, false)

	// 7. Navigation & docking lights (-lit controls emissive glow).
	// Port (red) and starboard (green) navigation lamps on sail flanks.
	msbmhAddBox(b.darkMetal, [3]float64{-0.76, sailBaseY + sailH*0.78, sailZ + 1.35}, [3]float64{0.14, 0.16, 0.22}, msbmhMat3Identity())
	msbmhAddBox(b.navPort, [3]float64{-0.82, sailBaseY + sailH*0.78, sailZ + 1.42}, [3]float64{0.08, 0.10, 0.12}, msbmhMat3Identity())
	msbmhAddBox(b.darkMetal, [3]float64{0.76, sailBaseY + sailH*0.78, sailZ + 1.35}, [3]float64{0.14, 0.16, 0.22}, msbmhMat3Identity())
	msbmhAddBox(b.navStarboard, [3]float64{0.82, sailBaseY + sailH*0.78, sailZ + 1.42}, [3]float64{0.08, 0.10, 0.12}, msbmhMat3Identity())
	// Masthead white navigation beacon & bow docking floodlight.
	msbmhAddCylinderY(b.floodlight, 0.20, mastBaseY+rHeight+0.18, sailZ-0.05, 0.06, 0.06, 0.12, 10)
	msbmhAddCylinderZ(b.floodlight, 0, centerY+maxR*0.64, zBow-2.45, 0.11, 0.11, 0.12, 10)

	// 8. Drydock keel cradle blocks (-cradle).
	if cfg.cradle {
		msbmhAddDrydockCradles(b, []float64{-11.0, -4.5, 2.0, 8.5, 13.0}, func(z float64) (float64, float64) {
			u := (z - zStern) / hullLen
			r := msbmhNuclearHullRadius(u, maxR)
			return centerY - r, r
		}, 0.0)
	}
}

// -----------------------------------------------------------------------------
// Style 2: WWII U-Boat Diesel-Electric Saddle-Tank Submarine (Type VII)
// -----------------------------------------------------------------------------

func msbmhWWIIHullProfile(u float64, maxRX, maxRY float64) (rx, ry float64) {
	if u <= 0 || u >= 1 {
		return 0, 0
	}
	if u < 0.22 {
		t := u / 0.22
		f := math.Pow(t, 0.65)
		return maxRX * f, maxRY * f
	}
	if u <= 0.78 {
		return maxRX, maxRY
	}
	// Sharp Atlantic knife-edge bow taper (narrower beam than height).
	t := (u - 0.78) / 0.22
	fx := math.Pow(1.0-t, 0.92)
	fy := math.Pow(1.0-t*0.65, 0.55)
	return maxRX * fx, maxRY * fy
}

func msbmhBuildWWII(cfg msbmhNormalizedOpts, rng *msbmhRNG, b *msbmhBuckets) {
	hullLen := 34.0
	maxRX := 1.48
	maxRY := 1.78
	centerY := 2.75
	zStern := -0.5 * hullLen
	zBow := 0.5 * hullLen

	// 1. Inner cylindrical/elliptical pressure hull tapering to a knife-edge bow.
	stations := 38
	ring := make([]msbmhLatheRing, stations+1)
	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations)
		z := zStern + u*hullLen
		rx, ry := msbmhWWIIHullProfile(u, maxRX, maxRY)
		ring[i] = msbmhLatheRing{z: z, rx: rx, ry: ry, yOff: centerY}
	}
	msbmhAddLathe(b.hullPrimary, ring, 24)

	// Raked Atlantic bow prow blade & net-cutter sawtooth.
	msbmhAddBox(b.hullSecondary, [3]float64{0, centerY + 0.55, zBow - 0.25}, [3]float64{0.22, 2.35, 1.65}, msbmhRotX(-0.24))
	msbmhAddBox(b.darkMetal, [3]float64{0, centerY + 1.25, zBow + 0.45}, [3]float64{0.08, 0.95, 0.45}, msbmhRotX(-0.28))

	// Prominent external port & starboard saddle ballast tanks bulging along midbody.
	tankStations := 20
	for _, side := range []float64{-1, 1} {
		tRings := make([]msbmhLatheRing, tankStations+1)
		for i := 0; i <= tankStations; i++ {
			t := float64(i) / float64(tankStations)
			z := zStern + (0.20+0.58*t)*hullLen
			bulge := math.Sin(math.Pi * t)
			bulge = math.Pow(math.Max(0, bulge), 0.42)
			tRings[i] = msbmhLatheRing{
				z:    z,
				rx:   0.62 * bulge,
				ry:   0.88 * bulge,
				xOff: side * (maxRX*0.86 + 0.14*bulge),
				yOff: centerY - 0.12,
			}
		}
		msbmhAddLathe(b.hullSecondary, tRings, 16)
	}

	// 2. Wide flat upper casing deck running nearly bow-to-stern with slatted planks.
	deckY := centerY + maxRY*0.92
	deckZ0 := zStern + 2.2
	deckZ1 := zBow - 1.0
	deckLen := deckZ1 - deckZ0
	msbmhAddBox(b.hullPrimary, [3]float64{0, deckY - 0.12, 0.5 * (deckZ0 + deckZ1)}, [3]float64{1.92, 0.42, deckLen}, msbmhMat3Identity())
	msbmhAddBox(b.deckCasing, [3]float64{0, deckY + 0.12, 0.5 * (deckZ0 + deckZ1)}, [3]float64{1.78, 0.10, deckLen - 0.3}, msbmhMat3Identity())

	// Extensive row of recessed ballast flood vents (free-flooding limber slots) along casing flanks.
	ventCount := 14 + int(rng.nextUint64()%3)
	for i := 0; i < ventCount; i++ {
		z := deckZ0 + 1.4 + float64(i)*(deckLen-2.8)/float64(ventCount-1)
		for _, side := range []float64{-1, 1} {
			msbmhAddBox(b.darkMetal, [3]float64{side * 0.96, deckY - 0.12, z}, [3]float64{0.08, 0.18, 0.52}, msbmhMat3Identity())
		}
	}

	// Deck railings (stanchions + upper/lower wire rails) along fore & aft casing edges.
	msbmhAddDeckRailings(b.darkMetal, -0.82, 0.82, deckY+0.17, deckZ0+1.2, -3.4, 7)
	msbmhAddDeckRailings(b.darkMetal, -0.82, 0.82, deckY+0.17, 4.4, deckZ1-3.2, 6)

	// 3. Recessed bow torpedo tube shutters (2 per side) + forward bow hydroplanes.
	for _, side := range []float64{-1, 1} {
		for row := 0; row < 2; row++ {
			z := zBow - 2.6 - float64(row)*0.95
			y := centerY - 0.35 + float64(row)*0.48
			x := side * (0.68 + float64(row)*0.18)
			msbmhAddBox(b.hullSecondary, [3]float64{x, y, z}, [3]float64{0.14, 0.36, 0.55}, msbmhRotY(side*0.32))
			msbmhAddBox(b.darkMetal, [3]float64{x + side*0.04, y, z}, [3]float64{0.09, 0.24, 0.42}, msbmhRotY(side*0.32))
		}
		// Forward bow diving planes
		msbmhAddHorizontalFin(b.hullSecondary, side*0.82, centerY+0.35, zBow-4.2, side*1.35, 0.95, 0.14, 0.72, -0.18)
	}

	// Foredeck 88mm-style naval deck gun on pedestal mount ahead of conning tower.
	gunZ := 6.8
	msbmhAddCylinderY(b.darkMetal, 0, deckY+0.17, gunZ, 0.34, 0.28, 0.72, 14)
	msbmhAddBox(b.hullSecondary, [3]float64{0, deckY + 1.05, gunZ + 0.18}, [3]float64{0.82, 0.68, 0.14}, msbmhRotX(-0.20))
	msbmhAddBox(b.darkMetal, [3]float64{0, deckY + 1.02, gunZ - 0.18}, [3]float64{0.34, 0.32, 0.78}, msbmhMat3Identity())
	msbmhAddFrustumSegment(b.darkMetal, [3]float64{0, deckY + 1.08, gunZ + 0.15}, [3]float64{0, deckY + 1.28, gunZ + 2.45}, 0.085, 0.055, 12)

	// 4. Stepped conning tower with spray deflector lip and aft wintergarten AA platform.
	towerZ := 0.8
	towerBaseY := deckY + 0.10
	towerH := 2.45
	msbmhAddVerticalAirfoil(b.hullPrimary, 0, towerBaseY, towerZ, 5.4, 1.56, towerH, 0.88, 0.08, 20)
	// Spray deflector "windscoop" lip around top of bridge.
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, towerBaseY+towerH-0.22, towerZ+0.08, 5.6, 1.72, 0.24, 0.98, 0.0, 20)
	// Aft wintergarten gun platform + perimeter railing.
	wgZ := towerZ - 2.65
	wgY := towerBaseY + 1.25
	msbmhAddBox(b.hullSecondary, [3]float64{0, wgY, wgZ}, [3]float64{1.46, 0.28, 1.85}, msbmhMat3Identity())
	msbmhAddBox(b.darkMetal, [3]float64{0, wgY + 0.44, wgZ - 0.88}, [3]float64{1.42, 0.62, 0.10}, msbmhMat3Identity())
	for _, side := range []float64{-1, 1} {
		msbmhAddBox(b.darkMetal, [3]float64{side * 0.70, wgY + 0.44, wgZ}, [3]float64{0.10, 0.62, 1.78}, msbmhMat3Identity())
	}
	// Twin AA gun mount in wintergarten.
	msbmhAddCylinderY(b.darkMetal, 0, wgY+0.14, wgZ-0.10, 0.18, 0.14, 0.58, 10)
	msbmhAddFrustumSegment(b.darkMetal, [3]float64{-0.08, wgY + 0.72, wgZ - 0.10}, [3]float64{-0.08, wgY + 1.22, wgZ - 1.15}, 0.035, 0.025, 8)
	msbmhAddFrustumSegment(b.darkMetal, [3]float64{0.08, wgY + 0.72, wgZ - 0.10}, [3]float64{0.08, wgY + 1.22, wgZ - 1.15}, 0.035, 0.025, 8)

	// Twin periscope standards, attack/sky periscopes & circular DF loop antenna.
	mastBaseY := towerBaseY + towerH
	p1 := 1.40 + rng.rangeF(-0.12, 0.28)
	p2 := 1.15 + rng.rangeF(-0.10, 0.24)
	msbmhAddCylinderY(b.hullSecondary, 0, mastBaseY-0.1, towerZ+0.75, 0.20, 0.15, 0.65, 12)
	msbmhAddCylinderY(b.chromeMast, 0, mastBaseY+0.55, towerZ+0.75, 0.075, 0.06, p1, 12)
	msbmhAddBox(b.darkMetal, [3]float64{0, mastBaseY + 0.55 + p1 + 0.10, towerZ + 0.82}, [3]float64{0.16, 0.22, 0.26}, msbmhMat3Identity())
	msbmhAddBox(b.acrylicGlass, [3]float64{0, mastBaseY + 0.55 + p1 + 0.12, towerZ + 0.96}, [3]float64{0.10, 0.10, 0.04}, msbmhMat3Identity())
	msbmhAddCylinderY(b.chromeMast, 0, mastBaseY, towerZ-0.15, 0.07, 0.055, p2, 12)
	// Direction-finder (DF) loop ring on forward bridge.
	msbmhAddCylinderY(b.chromeMast, 0, mastBaseY, towerZ+1.65, 0.035, 0.035, 0.45, 8)
	msbmhAddTorusZ(b.chromeMast, 0, mastBaseY+0.68, towerZ+1.65, 0.26, 0.03, 18, 8)

	// 5. Stern stabilizers, twin angled propeller shafts with A-frame struts, and twin 3-blade bronze screws.
	sternZ := zStern + 1.85
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, centerY-1.35, sternZ, 1.85, 0.22, 2.55, 0.72, -0.18, 12)
	for _, side := range []float64{-1, 1} {
		msbmhAddHorizontalFin(b.hullSecondary, side*0.35, centerY-0.05, sternZ+0.55, side*1.65, 1.45, 0.20, 0.66, -0.25)
		// Propeller shaft + A-frame strut + 3-blade skewed bronze screw
		shaftStart := [3]float64{side * 0.55, centerY - 0.52, sternZ + 2.6}
		shaftEnd := [3]float64{side * 0.92, centerY - 0.58, zStern - 0.15}
		msbmhAddFrustumSegment(b.darkMetal, shaftStart, shaftEnd, 0.10, 0.085, 10)
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * 0.25, centerY - 0.05, sternZ + 0.35}, [3]float64{side * 0.86, centerY - 0.56, zStern + 0.45}, 0.06, 0.06, 8)
		msbmhAddPropeller(b.bronzeProp, b.darkMetal, shaftEnd[0], shaftEnd[1], shaftEnd[2]-0.15, 0.74, 3, 0.28, false)
	}

	// 6. Bridge navigation & signal searchlight (-lit).
	msbmhAddBox(b.darkMetal, [3]float64{-0.86, towerBaseY + towerH*0.80, towerZ + 1.15}, [3]float64{0.14, 0.16, 0.22}, msbmhMat3Identity())
	msbmhAddBox(b.navPort, [3]float64{-0.92, towerBaseY + towerH*0.80, towerZ + 1.22}, [3]float64{0.08, 0.10, 0.12}, msbmhMat3Identity())
	msbmhAddBox(b.darkMetal, [3]float64{0.86, towerBaseY + towerH*0.80, towerZ + 1.15}, [3]float64{0.14, 0.16, 0.22}, msbmhMat3Identity())
	msbmhAddBox(b.navStarboard, [3]float64{0.92, towerBaseY + towerH*0.80, towerZ + 1.22}, [3]float64{0.08, 0.10, 0.12}, msbmhMat3Identity())
	// Conning tower forward signal lamp
	msbmhAddCylinderZ(b.darkMetal, 0, towerBaseY+towerH+0.12, towerZ+2.15, 0.14, 0.12, 0.26, 12)
	msbmhAddCylinderZ(b.floodlight, 0, towerBaseY+towerH+0.12, towerZ+2.28, 0.11, 0.11, 0.06, 12)

	// 7. Drydock keel cradle blocks (-cradle).
	if cfg.cradle {
		msbmhAddDrydockCradles(b, []float64{-10.5, -4.0, 2.5, 9.0}, func(z float64) (float64, float64) {
			u := (z - zStern) / hullLen
			rx, ry := msbmhWWIIHullProfile(u, maxRX, maxRY)
			return centerY - ry, rx
		}, 0.0)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Deep-Sea Yellow Scientific Bathyscaphe Explorer Sub
// -----------------------------------------------------------------------------

func msbmhResearchHullProfile(u float64, maxRX, maxRY float64) (rx, ry float64) {
	if u <= 0 || u >= 1 {
		return 0, 0
	}
	if u < 0.38 {
		t := u / 0.38
		f := math.Pow(t, 0.56)
		return maxRX * f, maxRY * f
	}
	if u <= 0.80 {
		return maxRX, maxRY
	}
	t := (u - 0.80) / 0.20
	v := 1.0 - math.Pow(t, 2.2)
	if v <= 0 {
		return 0, 0
	}
	f := math.Pow(v, 0.45)
	return maxRX * f, maxRY * f
}

func msbmhBuildResearch(cfg msbmhNormalizedOpts, rng *msbmhRNG, b *msbmhBuckets) {
	hullLen := 14.0
	maxRX := 1.85
	maxRY := 1.52
	centerY := 2.35
	zStern := -0.5 * hullLen
	zBow := 0.5 * hullLen

	// 1. Main scientific buoyancy float hull (slightly wider than tall).
	stations := 32
	ring := make([]msbmhLatheRing, stations+1)
	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations)
		z := zStern + u*hullLen
		rx, ry := msbmhResearchHullProfile(u, maxRX, maxRY)
		ring[i] = msbmhLatheRing{z: z, rx: rx, ry: ry, yOff: centerY}
	}
	msbmhAddLathe(b.hullPrimary, ring, 26)

	// Side rub-rail bumper sponsons + titanium high-pressure air/ballast cylinders.
	for _, side := range []float64{-1, 1} {
		msbmhAddBox(b.hullSecondary, [3]float64{side * (maxRX - 0.05), centerY - 0.08, 0.65}, [3]float64{0.34, 0.42, 6.4}, msbmhMat3Identity())
		// External ballast bottles tucked under side sponsons
		msbmhAddCylinderZ(b.chromeMast, side*(maxRX-0.28), centerY-0.68, 0.4, 0.24, 0.24, 3.4, 14)
		// Ballast flood louver vents along upper shoulders
		for i := 0; i < 6; i++ {
			z := -2.2 + float64(i)*1.10
			msbmhAddBox(b.darkMetal, [3]float64{side * (maxRX * 0.80), centerY + maxRY*0.58, z}, [3]float64{0.10, 0.16, 0.54}, msbmhRotZ(side*-0.55))
		}
	}

	// 2. Forward panoramic acrylic viewport dome with bolted titanium flange collar.
	domeZ := zBow - 0.72
	domeY := centerY - 0.06
	domeR := 1.06
	// Heavy titanium bezel collar ring
	msbmhAddTorusZ(b.chromeMast, 0, domeY, domeZ, domeR*1.03, 0.14, 28, 10)
	// Fastener bolts around viewport collar
	for i := 0; i < 12; i++ {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		bx := math.Cos(ang) * domeR * 1.05
		by := domeY + math.Sin(ang)*domeR*1.05
		msbmhAddCylinderZ(b.darkMetal, bx, by, domeZ+0.12, 0.045, 0.045, 0.08, 8)
	}
	// Smooth hemispherical acrylic viewport dome protruding forward (+Z)
	msbmhAddDomeZ(b.acrylicGlass, 0, domeY, domeZ, domeR, 24, 12)

	// Lower tubular scientific bumper skid & sample basket frame beneath the bow.
	skidY := centerY - maxRY - 0.18
	for _, side := range []float64{-1, 1} {
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * 0.92, skidY, -1.8}, [3]float64{side * 0.92, skidY, zBow - 0.35}, 0.08, 0.08, 10)
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * 0.92, skidY, zBow - 0.35}, [3]float64{side * 0.78, domeY - 0.82, zBow + 0.55}, 0.07, 0.07, 10)
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * 0.92, skidY, 1.4}, [3]float64{side * 0.82, centerY - 0.95, 1.4}, 0.065, 0.065, 8)
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * 0.92, skidY, -1.4}, [3]float64{side * 0.82, centerY - 0.95, -1.4}, 0.065, 0.065, 8)
	}
	msbmhAddFrustumSegment(b.darkMetal, [3]float64{-0.78, domeY - 0.82, zBow + 0.55}, [3]float64{0.78, domeY - 0.82, zBow + 0.55}, 0.07, 0.07, 10)

	// 3. Upper walking deck catwalk + safety railings + streamlined access conning tower / sail.
	deckY := centerY + maxRY*0.92
	msbmhAddBox(b.deckCasing, [3]float64{0, deckY + 0.06, 0.55}, [3]float64{1.65, 0.16, 7.6}, msbmhMat3Identity())
	msbmhAddDeckRailings(b.chromeMast, -0.78, 0.78, deckY+0.14, -3.0, 4.1, 6)

	sailZ := 1.45
	sailBaseY := deckY + 0.08
	sailH := 1.58
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, sailBaseY, sailZ, 3.1, 1.24, sailH, 0.84, 0.06, 20)
	// Top personnel access hatch dome & lifting bail
	msbmhAddCylinderY(b.hullPrimary, 0, sailBaseY+sailH, sailZ+0.12, 0.46, 0.40, 0.22, 16)
	msbmhAddTorusY(b.chromeMast, 0, sailBaseY+sailH+0.18, sailZ+0.12, 0.34, 0.035, 16, 8)
	// Compact sail fairwater diving planes
	for _, side := range []float64{-1, 1} {
		msbmhAddHorizontalFin(b.hullPrimary, side*0.48, sailBaseY+sailH*0.56, sailZ+0.18, side*1.10, 0.82, 0.15, 0.72, -0.18)
	}

	// Scientific sonar/acoustic mast, strobe beacon mast, and VHF whip antenna.
	mastBaseY := sailBaseY + sailH
	sonarH := 0.88 + rng.rangeF(-0.08, 0.22)
	msbmhAddCylinderY(b.chromeMast, 0, mastBaseY, sailZ-0.68, 0.06, 0.05, sonarH, 10)
	msbmhAddCylinderY(b.darkMetal, 0, mastBaseY+sonarH, sailZ-0.68, 0.16, 0.16, 0.18, 12)
	msbmhAddCylinderY(b.chromeMast, -0.26, mastBaseY, sailZ-0.95, 0.03, 0.015, sonarH+0.55, 8)
	// Strobe beacon on top of acoustic mast
	msbmhAddCylinderY(b.floodlight, 0, mastBaseY+sonarH+0.18, sailZ-0.68, 0.075, 0.075, 0.12, 10)

	// 4. Forward scientific floodlight brow bar above acrylic viewport dome (-lit).
	browY := domeY + domeR + 0.26
	browZ := domeZ + 0.38
	msbmhAddFrustumSegment(b.chromeMast, [3]float64{-0.96, browY, browZ}, [3]float64{0.96, browY, browZ}, 0.045, 0.045, 10)
	for _, side := range []float64{-1, 1} {
		msbmhAddFrustumSegment(b.chromeMast, [3]float64{side * 0.90, browY, browZ}, [3]float64{side * 0.82, centerY + maxRY*0.72, domeZ - 0.55}, 0.045, 0.045, 8)
	}
	for _, lx := range []float64{-0.72, -0.26, 0.26, 0.72} {
		msbmhAddCylinderZ(b.darkMetal, lx, browY-0.02, browZ+0.06, 0.11, 0.09, 0.22, 12)
		msbmhAddCylinderZ(b.floodlight, lx, browY-0.02, browZ+0.18, 0.09, 0.09, 0.05, 12)
	}
	// Port & starboard navigation lamps on sail flanks.
	msbmhAddBox(b.darkMetal, [3]float64{-0.64, sailBaseY + sailH*0.76, sailZ + 0.65}, [3]float64{0.12, 0.14, 0.18}, msbmhMat3Identity())
	msbmhAddBox(b.navPort, [3]float64{-0.70, sailBaseY + sailH*0.76, sailZ + 0.70}, [3]float64{0.07, 0.09, 0.10}, msbmhMat3Identity())
	msbmhAddBox(b.darkMetal, [3]float64{0.64, sailBaseY + sailH*0.76, sailZ + 0.65}, [3]float64{0.12, 0.14, 0.18}, msbmhMat3Identity())
	msbmhAddBox(b.navStarboard, [3]float64{0.70, sailBaseY + sailH*0.76, sailZ + 0.70}, [3]float64{0.07, 0.09, 0.10}, msbmhMat3Identity())

	// 5. Port/starboard vectored thruster pods, cruciform stern stabilizers, and shrouded 5-blade bronze propeller.
	for _, side := range []float64{-1, 1} {
		msbmhAddFrustumSegment(b.darkMetal, [3]float64{side * (maxRX - 0.35), centerY - 0.05, -2.0}, [3]float64{side * (maxRX + 0.45), centerY - 0.05, -2.0}, 0.09, 0.09, 10)
		msbmhAddTorusZ(b.hullSecondary, side*(maxRX+0.55), centerY-0.05, -2.0, 0.34, 0.07, 18, 8)
		msbmhAddCylinderZ(b.darkMetal, side*(maxRX+0.55), centerY-0.05, -2.0, 0.10, 0.08, 0.44, 10)
	}

	sternFinZ := zStern + 1.55
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, centerY+0.25, sternFinZ, 1.45, 0.22, 1.38, 0.64, -0.32, 12)
	msbmhAddVerticalAirfoil(b.hullSecondary, 0, centerY-1.45, sternFinZ, 1.35, 0.20, 1.22, 0.64, 0.24, 12)
	for _, side := range []float64{-1, 1} {
		msbmhAddHorizontalFin(b.hullSecondary, side*0.32, centerY, sternFinZ, side*1.38, 1.35, 0.20, 0.64, -0.26)
	}
	msbmhAddPropeller(b.bronzeProp, b.darkMetal, 0, centerY, zStern-0.28, 0.82, 5, 0.42, true)

	// 6. Drydock keel cradle blocks (-cradle).
	if cfg.cradle {
		msbmhAddDrydockCradles(b, []float64{-3.6, 0.0, 3.6}, func(z float64) (float64, float64) {
			u := (z - zStern) / hullLen
			rx, ry := msbmhResearchHullProfile(u, maxRX, maxRY)
			return centerY - ry, rx
		}, 0.0)
	}
}

// -----------------------------------------------------------------------------
// Shared nautical sub-assemblies (cradles, railings, propellers, hydrofoils)
// -----------------------------------------------------------------------------

func msbmhAddDrydockCradles(b *msbmhBuckets, zPositions []float64, keelFn func(z float64) (keelY, halfBeam float64), floorY float64) {
	for _, z := range zPositions {
		keelY, halfBeam := keelFn(z)
		if halfBeam < 0.35 {
			continue
		}
		baseW := math.Max(2.2, halfBeam*1.85)
		blockH := math.Max(0.45, keelY-floorY)
		// Heavy steel plinth base plate flush on floorY.
		msbmhAddBox(b.cradleSteel, [3]float64{0, floorY + 0.10, z}, [3]float64{baseW, 0.20, 1.05}, msbmhMat3Identity())
		// Central steel cribbing pedestal + oak keel cap block.
		pedH := math.Max(0.20, blockH-0.42)
		msbmhAddBox(b.cradleSteel, [3]float64{0, floorY + 0.20 + 0.5*pedH, z}, [3]float64{baseW * 0.46, pedH, 0.78}, msbmhMat3Identity())
		msbmhAddBox(b.cradleTimber, [3]float64{0, keelY - 0.10, z}, [3]float64{baseW * 0.42, 0.24, 0.84}, msbmhMat3Identity())
		// Port & starboard angled steel struts and timber bilge chocks hugging the lower hull.
		for _, side := range []float64{-1, 1} {
			footX := side * (baseW * 0.40)
			topX := side * (halfBeam * 0.62)
			topY := keelY + halfBeam*0.24
			msbmhAddFrustumSegment(b.cradleSteel, [3]float64{footX, floorY + 0.18, z}, [3]float64{topX, topY, z}, 0.14, 0.12, 8)
			msbmhAddBox(b.cradleTimber, [3]float64{topX, topY + 0.06, z}, [3]float64{0.42, 0.20, 0.80}, msbmhRotZ(side*0.42))
		}
	}
}

func msbmhAddDeckRailings(dst *msbmhSubmesh, xLeft, xRight, deckY, z0, z1 float64, posts int) {
	if posts < 2 || z1 <= z0 {
		return
	}
	railH := 0.72
	for _, x := range []float64{xLeft, xRight} {
		for i := 0; i < posts; i++ {
			z := z0 + (z1-z0)*float64(i)/float64(posts-1)
			msbmhAddCylinderY(dst, x, deckY, z, 0.024, 0.024, railH, 6)
		}
		// Upper & mid horizontal wire rails.
		msbmhAddFrustumSegment(dst, [3]float64{x, deckY + railH, z0}, [3]float64{x, deckY + railH, z1}, 0.020, 0.020, 6)
		msbmhAddFrustumSegment(dst, [3]float64{x, deckY + railH*0.52, z0}, [3]float64{x, deckY + railH*0.52, z1}, 0.016, 0.016, 6)
	}
}

func msbmhAddPropeller(bronze, metal *msbmhSubmesh, cx, cy, cz, radius float64, blades int, skew float64, shrouded bool) {
	// Tapered bronze boss hub & cap cone pointing aft (-Z).
	hubR := radius * 0.24
	hubLen := radius * 0.62
	msbmhAddLathe(bronze, []msbmhLatheRing{
		{z: cz - hubLen*0.65, rx: 0, ry: 0, xOff: cx, yOff: cy},
		{z: cz - hubLen*0.35, rx: hubR * 0.78, ry: hubR * 0.78, xOff: cx, yOff: cy},
		{z: cz + hubLen*0.18, rx: hubR, ry: hubR, xOff: cx, yOff: cy},
		{z: cz + hubLen*0.55, rx: hubR * 0.92, ry: hubR * 0.92, xOff: cx, yOff: cy},
	}, 16)

	// Skewed scimitar hydrofoil blades.
	for i := 0; i < blades; i++ {
		baseAng := 2.0 * math.Pi * float64(i) / float64(blades)
		msbmhAddSkewedBlade(bronze, cx, cy, cz, baseAng, hubR*0.75, radius, skew)
	}

	// Optional Kort nozzle shroud ring + 4 radial support struts.
	if shrouded {
		shroudR := radius * 1.12
		msbmhAddLathe(metal, []msbmhLatheRing{
			{z: cz - 0.34, rx: shroudR, ry: shroudR, xOff: cx, yOff: cy},
			{z: cz + 0.34, rx: shroudR * 1.04, ry: shroudR * 1.04, xOff: cx, yOff: cy},
			{z: cz + 0.34, rx: shroudR * 0.94, ry: shroudR * 0.94, xOff: cx, yOff: cy},
			{z: cz - 0.34, rx: shroudR * 0.92, ry: shroudR * 0.92, xOff: cx, yOff: cy},
			{z: cz - 0.34, rx: shroudR, ry: shroudR, xOff: cx, yOff: cy},
		}, 24)
		for k := 0; k < 4; k++ {
			a := math.Pi * 0.5 * float64(k)
			p0 := [3]float64{cx + math.Cos(a)*hubR*0.9, cy + math.Sin(a)*hubR*0.9, cz + 0.22}
			p1 := [3]float64{cx + math.Cos(a)*shroudR*0.94, cy + math.Sin(a)*shroudR*0.94, cz + 0.22}
			msbmhAddFrustumSegment(metal, p0, p1, 0.045, 0.045, 6)
		}
	}
}

func msbmhAddSkewedBlade(dst *msbmhSubmesh, cx, cy, cz, baseAng, rInner, rOuter, skew float64) {
	// Lofted skewed propeller blade with pitch twist from root to tip.
	const spanSteps = 6
	var prevLE, prevTE, prevMidTop, prevMidBot [3]float64
	for s := 0; s <= spanSteps; s++ {
		t := float64(s) / float64(spanSteps)
		r := rInner + (rOuter-rInner)*t
		// Scimitar sweep angle increases toward tip.
		ang := baseAng + skew*t*t
		// Chord profile: widest around mid-span, rounded tip.
		chord := (rOuter - rInner) * (0.28 + 0.34*math.Sin(math.Pi*math.Pow(t, 0.72)))
		thick := chord * (0.14 * (1.0 - 0.65*t))
		pitch := 0.52 + 0.42*(1.0-t) // steeper pitch at root, flatter at tip

		rx, ry := math.Cos(ang), math.Sin(ang)
		tx, ty := -math.Sin(ang), math.Cos(ang)

		// Chord direction lies in (tangent, Z) plane rotated by pitch.
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		cVec := [3]float64{tx * cp, ty * cp, sp}
		nVec := [3]float64{-tx * sp, -ty * sp, cp}

		mid := [3]float64{cx + rx*r, cy + ry*r, cz}
		le := [3]float64{mid[0] + cVec[0]*0.5*chord, mid[1] + cVec[1]*0.5*chord, mid[2] + cVec[2]*0.5*chord}
		te := [3]float64{mid[0] - cVec[0]*0.5*chord, mid[1] - cVec[1]*0.5*chord, mid[2] - cVec[2]*0.5*chord}
		top := [3]float64{mid[0] + nVec[0]*0.5*thick, mid[1] + nVec[1]*0.5*thick, mid[2] + nVec[2]*0.5*thick}
		bot := [3]float64{mid[0] - nVec[0]*0.5*thick, mid[1] - nVec[1]*0.5*thick, mid[2] - nVec[2]*0.5*thick}

		if s > 0 {
			dst.addFlatQuad(le, prevLE, prevMidTop, top, 1, 1)
			dst.addFlatQuad(top, prevMidTop, prevTE, te, 1, 1)
			dst.addFlatQuad(te, prevTE, prevMidBot, bot, 1, 1)
			dst.addFlatQuad(bot, prevMidBot, prevLE, le, 1, 1)
		}
		prevLE, prevTE, prevMidTop, prevMidBot = le, te, top, bot
	}
	// Close blade tip cap.
	dst.addFlatQuad(prevLE, prevMidTop, prevTE, prevMidBot, 1, 1)
}

// -----------------------------------------------------------------------------
// Geometry primitives (lathe, airfoil, dome, torus, cylinder, box)
// -----------------------------------------------------------------------------

type msbmhLatheRing struct {
	z    float64
	rx   float64
	ry   float64
	xOff float64
	yOff float64
}

func msbmhAddLathe(dst *msbmhSubmesh, rings []msbmhLatheRing, segs int) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	nRings := len(rings)
	stride := segs + 1
	baseIdx := uint32(len(dst.positions))

	for r := 0; r < nRings; r++ {
		cur := rings[r]
		v := float64(r) / float64(nRings-1)

		// Longitudinal tangent for smooth outward normal estimation.
		var prev, next msbmhLatheRing
		if r == 0 {
			prev, next = rings[0], rings[1]
		} else if r == nRings-1 {
			prev, next = rings[nRings-2], rings[nRings-1]
		} else {
			prev, next = rings[r-1], rings[r+1]
		}
		dz := next.z - prev.z
		drx := next.rx - prev.rx
		dry := next.ry - prev.ry

		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := 2.0 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)

			x := cur.xOff + cur.rx*ca
			y := cur.yOff + cur.ry*sa
			z := cur.z

			// Outward normal for elliptical cross-section with longitudinal slope.
			var nx, ny, nz float64
			if cur.rx < 1e-6 && cur.ry < 1e-6 {
				if r == 0 {
					nx, ny, nz = 0, 0, -1
				} else {
					nx, ny, nz = 0, 0, 1
				}
			} else {
				// Tangent along angle: (-rx*sin, ry*cos, 0)
				// Tangent along z: (drx*cos, dry*sin, dz)
				// Outward = T_z x T_ang
				tx1, ty1, tz1 := drx*ca, dry*sa, dz
				tx2, ty2, tz2 := -cur.rx*sa, cur.ry*ca, 0.0
				nx, ny, nz = msbmhCross3(tx1, ty1, tz1, tx2, ty2, tz2)
				if nx*ca+ny*sa < 0 && math.Abs(dz) > 1e-6 {
					nx, ny, nz = -nx, -ny, -nz
				}
			}
			dst.addVertex(x, y, z, nx, ny, nz, u, v)
		}
	}

	for r := 0; r < nRings-1; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r*stride+s)
			i1 := baseIdx + uint32(r*stride+s+1)
			i2 := baseIdx + uint32((r+1)*stride+s+1)
			i3 := baseIdx + uint32((r+1)*stride+s)
			if rings[r].rx > 1e-6 || rings[r].ry > 1e-6 {
				dst.addTri(i0, i1, i3)
			}
			if rings[r+1].rx > 1e-6 || rings[r+1].ry > 1e-6 {
				dst.addTri(i1, i2, i3)
			}
		}
	}
}

func msbmhAirfoilProfile(n int) [][2]float64 {
	// Closed symmetric hydrofoil contour in (x_thick, z_chord) normalized to x in [-0.5, 0.5], z in [-0.5, 0.5] (bow at +0.5).
	pts := make([][2]float64, n)
	for i := 0; i < n; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(n)
		// Map angle so s in [0, 1] runs from leading edge (z=+0.5) to trailing edge (z=-0.5).
		s := 0.5 * (1.0 - math.Cos(ang))
		// NACA-00xx-like thickness distribution
		halfT := 0.5 * (1.4845*math.Sqrt(math.Max(0, s)) - 0.630*s - 1.758*s*s + 1.4215*s*s*s - 0.5075*s*s*s*s)
		if halfT < 0.015 {
			halfT = 0.015
		}
		sign := 1.0
		if math.Sin(ang) < 0 {
			sign = -1.0
		}
		pts[i] = [2]float64{sign * halfT, 0.5 - s}
	}
	return pts
}

func msbmhAddVerticalAirfoil(dst *msbmhSubmesh, cx, baseY, cz, chord, thick, height, topScale, sweepZ float64, segs int) {
	prof := msbmhAirfoilProfile(segs)
	n := len(prof)
	botPts := make([][3]float64, n)
	topPts := make([][3]float64, n)
	for i, p := range prof {
		botPts[i] = [3]float64{cx + p[0]*thick, baseY, cz + p[1]*chord}
		topPts[i] = [3]float64{cx + p[0]*thick*topScale, baseY + height, cz + sweepZ + p[1]*chord*topScale}
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		dst.addFlatQuad(botPts[i], botPts[j], topPts[j], topPts[i], 1, 1)
	}
	// Top and bottom caps (fan from center).
	topC := dst.addVertex(cx, baseY+height, cz+sweepZ, 0, 1, 0, 0.5, 0.5)
	botC := dst.addVertex(cx, baseY, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		t0 := dst.addVertex(topPts[i][0], topPts[i][1], topPts[i][2], 0, 1, 0, 0, 0)
		t1 := dst.addVertex(topPts[j][0], topPts[j][1], topPts[j][2], 0, 1, 0, 1, 0)
		dst.addTri(topC, t0, t1)

		b0 := dst.addVertex(botPts[i][0], botPts[i][1], botPts[i][2], 0, -1, 0, 0, 0)
		b1 := dst.addVertex(botPts[j][0], botPts[j][1], botPts[j][2], 0, -1, 0, 1, 0)
		dst.addTri(botC, b1, b0)
	}
}

func msbmhAddHorizontalFin(dst *msbmhSubmesh, rootX, cy, cz, spanX, chord, thick, tipScale, sweepZ float64) {
	// Horizontal hydrofoil extending from rootX to rootX+spanX along X.
	prof := msbmhAirfoilProfile(14)
	n := len(prof)
	rootPts := make([][3]float64, n)
	tipPts := make([][3]float64, n)
	for i, p := range prof {
		rootPts[i] = [3]float64{rootX, cy + p[0]*thick, cz + p[1]*chord}
		tipPts[i] = [3]float64{rootX + spanX, cy + p[0]*thick*tipScale, cz + sweepZ + p[1]*chord*tipScale}
	}
	flip := spanX < 0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		if flip {
			dst.addFlatQuad(rootPts[i], rootPts[j], tipPts[j], tipPts[i], 1, 1)
		} else {
			dst.addFlatQuad(rootPts[j], rootPts[i], tipPts[i], tipPts[j], 1, 1)
		}
	}
	// Tip cap
	nx := 1.0
	if flip {
		nx = -1.0
	}
	tipC := dst.addVertex(rootX+spanX, cy, cz+sweepZ, nx, 0, 0, 0.5, 0.5)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		v0 := dst.addVertex(tipPts[i][0], tipPts[i][1], tipPts[i][2], nx, 0, 0, 0, 0)
		v1 := dst.addVertex(tipPts[j][0], tipPts[j][1], tipPts[j][2], nx, 0, 0, 1, 0)
		if flip {
			dst.addTri(tipC, v0, v1)
		} else {
			dst.addTri(tipC, v1, v0)
		}
	}
}

func msbmhAddDomeZ(dst *msbmhSubmesh, cx, cy, cz, radius float64, segs, rings int) {
	// Hemispherical dome protruding toward +Z.
	lathe := make([]msbmhLatheRing, rings+1)
	for i := 0; i <= rings; i++ {
		phi := 0.5 * math.Pi * float64(i) / float64(rings)
		r := radius * math.Cos(phi)
		z := cz + radius*math.Sin(phi)
		lathe[i] = msbmhLatheRing{z: z, rx: r, ry: r, xOff: cx, yOff: cy}
	}
	msbmhAddLathe(dst, lathe, segs)
}

func msbmhAddTorusY(dst *msbmhSubmesh, cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	base := uint32(len(dst.positions))
	stride := tubeSegs + 1
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			x := cx + r*ct
			y := cy + minorR*sp
			z := cz + r*st
			nx, ny, nz := cp*ct, sp, cp*st
			dst.addVertex(x, y, z, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := base + uint32(i*stride+j)
			i1 := base + uint32((i+1)*stride+j)
			i2 := base + uint32((i+1)*stride+j+1)
			i3 := base + uint32(i*stride+j+1)
			dst.addTri(i0, i2, i1)
			dst.addTri(i0, i3, i2)
		}
	}
}

func msbmhAddTorusZ(dst *msbmhSubmesh, cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	base := uint32(len(dst.positions))
	stride := tubeSegs + 1
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			x := cx + r*ct
			y := cy + r*st
			z := cz + minorR*sp
			nx, ny, nz := cp*ct, cp*st, sp
			dst.addVertex(x, y, z, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := base + uint32(i*stride+j)
			i1 := base + uint32((i+1)*stride+j)
			i2 := base + uint32((i+1)*stride+j+1)
			i3 := base + uint32(i*stride+j+1)
			dst.addTri(i0, i1, i2)
			dst.addTri(i0, i2, i3)
		}
	}
}

func msbmhAddBox(dst *msbmhSubmesh, center, size [3]float64, rot msbmhMat3) {
	hx, hy, hz := 0.5*size[0], 0.5*size[1], 0.5*size[2]
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		v := msbmhMat3Vec(rot, corners[i])
		corners[i] = [3]float64{center[0] + v[0], center[1] + v[1], center[2] + v[2]}
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		dst.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 1, 1)
	}
}

func msbmhAddCylinderY(dst *msbmhSubmesh, cx, baseY, cz, rBot, rTop, height float64, segs int) {
	msbmhAddFrustumSegment(dst, [3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, rBot, rTop, segs)
}

func msbmhAddCylinderZ(dst *msbmhSubmesh, cx, cy, cz, rBack, rFront, length float64, segs int) {
	msbmhAddFrustumSegment(dst, [3]float64{cx, cy, cz - 0.5*length}, [3]float64{cx, cy, cz + 0.5*length}, rBack, rFront, segs)
}

func msbmhAddFrustumSegment(dst *msbmhSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	axisLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if axisLen < 1e-8 {
		return
	}
	ax, ay, az := dx/axisLen, dy/axisLen, dz/axisLen

	// Construct orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := msbmhCross3(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = msbmhNormalize3(ux, uy, uz)
	vx, vy, vz := msbmhCross3(ax, ay, az, ux, uy, uz)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		dst.addFlatQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1, 1)
	}

	// End caps
	if r0 > 1e-6 {
		c0 := dst.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a := dst.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], -ax, -ay, -az, 0, 0)
			b := dst.addVertex(ring0[j][0], ring0[j][1], ring0[j][2], -ax, -ay, -az, 1, 0)
			dst.addTri(c0, b, a)
		}
	}
	if r1 > 1e-6 {
		c1 := dst.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a := dst.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], ax, ay, az, 0, 0)
			b := dst.addVertex(ring1[j][0], ring1[j][1], ring1[j][2], ax, ay, az, 1, 0)
			dst.addTri(c1, a, b)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color & file helpers
// -----------------------------------------------------------------------------

type msbmhMat3 [9]float64

func msbmhMat3Identity() msbmhMat3 {
	return msbmhMat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
}

func msbmhRotX(a float64) msbmhMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return msbmhMat3{1, 0, 0, 0, c, -s, 0, s, c}
}

func msbmhRotY(a float64) msbmhMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return msbmhMat3{c, 0, s, 0, 1, 0, -s, 0, c}
}

func msbmhRotZ(a float64) msbmhMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return msbmhMat3{c, -s, 0, s, c, 0, 0, 0, 1}
}

func msbmhMat3Mul(a, b msbmhMat3) msbmhMat3 {
	var out msbmhMat3
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out[r*3+c] = a[r*3+0]*b[0*3+c] + a[r*3+1]*b[1*3+c] + a[r*3+2]*b[2*3+c]
		}
	}
	return out
}

func msbmhMat3Vec(m msbmhMat3, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func msbmhCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func msbmhNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !msbmhIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msbmhTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx, ny, nz := msbmhCross3(ux, uy, uz, vx, vy, vz)
	return msbmhNormalize3(nx, ny, nz)
}

func msbmhIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msbmhRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func msbmhCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msbmhRound4(v[0]), msbmhRound4(v[1]), msbmhRound4(v[2])}
}

type msbmhRNG struct {
	state uint64
}

func msbmhNewRNG(seed int64) *msbmhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msbmhRNG{state: s}
}

func (r *msbmhRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msbmhRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *msbmhRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func msbmhSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msbmhParseHexLinear(hex string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected 6-digit hex color, got %q", hex)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", hex, err)
	}
	r := msbmhSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := msbmhSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := msbmhSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func msbmhMustHexLinear(hex string) [3]float64 {
	rgb, err := msbmhParseHexLinear(hex)
	if err != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return rgb
}

func msbmhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsubmarinehull-*.tmp")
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
