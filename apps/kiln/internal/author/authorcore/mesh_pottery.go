package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mpotDefaultStyle     = "amphora"
	mpotDefaultHeight    = 0.65
	mpotDefaultRadius    = 0.24
	mpotDefaultSegments  = 24
	mpotMinSegments      = 6
	mpotMaxSegments      = 128
	mpotDefaultBodyColor = "#B85D3B"
	mpotDefaultTrimColor = "#D4A373"
	mpotSoilColor        = "#3B2A1E"
	mpotCreaseCosLimit   = 0.766044443118978 // cos(40 deg)
	mpotAxisEps          = 1e-6
	mpotMinArea          = 1e-12
)

var mpotStyleOrder = []string{
	"amphora",
	"urn",
	"pot",
	"vase",
	"planter",
}

// MeshPotteryOptions configures BuildMeshPottery and MeshPotteryGLB.
type MeshPotteryOptions struct {
	// Style selects the vessel silhouette: amphora, urn, pot, vase, or planter (default "amphora").
	Style string
	// Height is the overall vessel body height in meters (> 0, default 0.65).
	Height float64
	// Radius is the maximum belly radius in meters (> 0, default 0.24).
	Radius float64
	// Segments is the number of radial lathe segments (range 6..128, default 24).
	Segments int
	// Handles adds curved twin loop handles on opposite sides (default true for amphora/urn).
	Handles bool
	// HandlesExplicit marks Handles as explicitly provided so false overrides style defaults.
	HandlesExplicit bool
	// Lid adds a fitted domed knobbed lid atop the vessel rim (default false).
	Lid bool
	// BodyColor is the main clay/ceramic PBR material hex color #RRGGBB (default "#B85D3B").
	BodyColor string
	// TrimColor is the painted decorative collar/glaze band PBR hex color #RRGGBB (default "#D4A373").
	TrimColor string
	// Seed controls deterministic subtle handmade ceramic profile variation (default 0).
	Seed int64
}

// DefaultMeshPotteryOptions returns the default procedural pottery vessel options.
func DefaultMeshPotteryOptions() MeshPotteryOptions {
	return MeshPotteryOptions{
		Style:     mpotDefaultStyle,
		Height:    mpotDefaultHeight,
		Radius:    mpotDefaultRadius,
		Segments:  mpotDefaultSegments,
		Handles:   true,
		Lid:       false,
		BodyColor: mpotDefaultBodyColor,
		TrimColor: mpotDefaultTrimColor,
		Seed:      0,
	}
}

// MeshPotteryStyles returns the supported pottery style names in canonical order.
func MeshPotteryStyles() []string {
	out := make([]string, len(mpotStyleOrder))
	copy(out, mpotStyleOrder)
	return out
}

// ParseMeshPotteryStyle validates and normalizes a pottery style name.
func ParseMeshPotteryStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range mpotStyleOrder {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("unknown style %q (expected one of: %s)", s, strings.Join(mpotStyleOrder, ", "))
}

// ParseMeshPotteryColor parses a #RRGGBB hex string into linear RGB [0, 1].
func ParseMeshPotteryColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	if !strings.HasPrefix(raw, "#") || len(raw) != 7 {
		return [3]float32{}, fmt.Errorf("expected hex color #RRGGBB, got %q", s)
	}
	v, err := strconv.ParseUint(raw[1:], 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mpotSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mpotSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mpotSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float32{float32(r), float32(g), float32(b)}, nil
}

// MeshPotteryReport summarizes a BuildMeshPottery or MeshPotteryGLB run.
type MeshPotteryReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Radius    float64    `json:"radius"`
	Segments  int        `json:"segments"`
	Handles   bool       `json:"handles"`
	Lid       bool       `json:"lid"`
	Seed      int64      `json:"seed"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpotConfig struct {
	style    string
	height   float64
	radius   float64
	segments int
	handles  bool
	lid      bool
	bodyLin  [3]float32
	trimLin  [3]float32
	seed     int64
}

func mpotNormalizeOptions(o MeshPotteryOptions) (mpotConfig, error) {
	var cfg mpotConfig

	styleStr := strings.TrimSpace(o.Style)
	if styleStr == "" {
		styleStr = mpotDefaultStyle
	}
	style, err := ParseMeshPotteryStyle(styleStr)
	if err != nil {
		return cfg, fmt.Errorf("gen mesh pottery: %w", err)
	}
	cfg.style = style

	if !mpotIsFinite(o.Height) || o.Height <= 0 {
		return cfg, fmt.Errorf("gen mesh pottery: height must be finite and > 0, got %v", o.Height)
	}
	cfg.height = o.Height

	if !mpotIsFinite(o.Radius) || o.Radius <= 0 {
		return cfg, fmt.Errorf("gen mesh pottery: radius must be finite and > 0, got %v", o.Radius)
	}
	cfg.radius = o.Radius

	if o.Segments < mpotMinSegments || o.Segments > mpotMaxSegments {
		return cfg, fmt.Errorf("gen mesh pottery: segments must be in [%d, %d], got %d", mpotMinSegments, mpotMaxSegments, o.Segments)
	}
	cfg.segments = o.Segments

	if o.HandlesExplicit {
		cfg.handles = o.Handles
	} else {
		cfg.handles = style == "amphora" || style == "urn"
	}

	cfg.lid = o.Lid
	cfg.seed = o.Seed

	bodyHex := strings.TrimSpace(o.BodyColor)
	if bodyHex == "" {
		bodyHex = mpotDefaultBodyColor
	}
	bodyLin, err := ParseMeshPotteryColor(bodyHex)
	if err != nil {
		return cfg, diag.Usagef("-body-color: %v", err)
	}
	cfg.bodyLin = bodyLin

	trimHex := strings.TrimSpace(o.TrimColor)
	if trimHex == "" {
		trimHex = mpotDefaultTrimColor
	}
	trimLin, err := ParseMeshPotteryColor(trimHex)
	if err != nil {
		return cfg, diag.Usagef("-trim-color: %v", err)
	}
	cfg.trimLin = trimLin

	return cfg, nil
}

// BuildMeshPottery generates a procedural pottery vessel scene and returns a
// self-contained multi-material scenemodel.Built along with its MeshPotteryReport.
func BuildMeshPottery(opts MeshPotteryOptions) (*scenemodel.Built, MeshPotteryReport, error) {
	cfg, err := mpotNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPotteryReport{}, err
	}

	bodyBuilder := &mpotMeshBuilder{}
	trimBuilder := &mpotMeshBuilder{}
	var soilBuilder *mpotMeshBuilder

	extProfile, innerRimR, outerRimR, wallThick, baseThick := mpotBuildExteriorProfile(cfg)
	fullProfile := mpotBuildHollowProfile(extProfile, wallThick, baseThick)
	mpotRevolveProfile(bodyBuilder, fullProfile, cfg.segments, 1.0)

	// Add style-specific decorative glaze/relief trim bands.
	mpotAddTrimBands(trimBuilder, cfg, extProfile)

	// Add curved twin loop handles when enabled.
	if cfg.handles {
		mpotAddTwinHandles(bodyBuilder, cfg, extProfile, wallThick)
	}

	// Add fitted domed knobbed lid atop the rim when enabled.
	if cfg.lid {
		mpotAddDomedLid(bodyBuilder, trimBuilder, cfg, innerRimR, outerRimR)
	}

	// Add potting soil disc inside courtyard planters.
	if cfg.style == "planter" {
		soilBuilder = &mpotMeshBuilder{}
		mpotAddPlanterSoil(soilBuilder, cfg, extProfile, wallThick)
	}

	builders := []*mpotMeshBuilder{bodyBuilder, trimBuilder}
	if soilBuilder != nil && len(soilBuilder.positions) > 0 {
		builders = append(builders, soilBuilder)
	}

	// Ground all submeshes together so global minimum Y is exactly 0.
	bMin, bMax := mpotGroundAndMeasure(builders)

	bodyRough := float32(0.78)
	bodyMetal := float32(0.02)
	trimRough := float32(0.36)
	trimMetal := float32(0.06)
	if cfg.style == "vase" {
		bodyRough = 0.30
		bodyMetal = 0.04
		trimRough = 0.22
		trimMetal = 0.10
	} else if cfg.style == "planter" {
		bodyRough = 0.86
		bodyMetal = 0.01
		trimRough = 0.72
		trimMetal = 0.02
	}

	bodyMatName := "pottery_" + cfg.style + "_body"
	trimMatName := "pottery_" + cfg.style + "_trim"
	bodyMat := scenemodel.Material{
		DoubleSided: true,
		Name:        bodyMatName,
		BaseColor:   math3d.Vec4{X: cfg.bodyLin[0], Y: cfg.bodyLin[1], Z: cfg.bodyLin[2], W: 1},
		Metallic:    bodyMetal,
		Roughness:   bodyRough,
	}
	trimMat := scenemodel.Material{
		Name:      trimMatName,
		BaseColor: math3d.Vec4{X: cfg.trimLin[0], Y: cfg.trimLin[1], Z: cfg.trimLin[2], W: 1},
		Metallic:  trimMetal,
		Roughness: trimRough,
	}

	parts := make([]scenemodel.Part, 0, 3)
	matNames := make(map[uint32]string, 3)
	var totalVerts, totalTris int

	bodyMesh := bodyBuilder.ToMesh()
	totalVerts += len(bodyMesh.Positions)
	totalTris += len(bodyMesh.Indices) / 3
	parts = append(parts, scenemodel.Part{
		Mesh:       bodyMesh,
		MeshID:     1,
		Material:   bodyMat,
		MaterialID: 1,
	})
	matNames[1] = bodyMatName

	trimMesh := trimBuilder.ToMesh()
	if len(trimMesh.Positions) > 0 && len(trimMesh.Indices) > 0 {
		totalVerts += len(trimMesh.Positions)
		totalTris += len(trimMesh.Indices) / 3
		parts = append(parts, scenemodel.Part{
			Mesh:       trimMesh,
			MeshID:     2,
			Material:   trimMat,
			MaterialID: 2,
		})
		matNames[2] = trimMatName
	}

	if soilBuilder != nil && len(soilBuilder.positions) > 0 {
		soilLin, _ := ParseMeshPotteryColor(mpotSoilColor)
		soilMatName := "pottery_planter_soil"
		soilMat := scenemodel.Material{
			Name:      soilMatName,
			BaseColor: math3d.Vec4{X: soilLin[0], Y: soilLin[1], Z: soilLin[2], W: 1},
			Metallic:  0.0,
			Roughness: 0.95,
		}
		soilMesh := soilBuilder.ToMesh()
		totalVerts += len(soilMesh.Positions)
		totalTris += len(soilMesh.Indices) / 3
		parts = append(parts, scenemodel.Part{
			Mesh:       soilMesh,
			MeshID:     uint32(len(parts) + 1),
			Material:   soilMat,
			MaterialID: uint32(len(parts) + 1),
		})
		matNames[uint32(len(parts))] = soilMatName
	}

	root := scene3d.NewNode("main")
	nodeName := "meshpottery_" + cfg.style
	n := scene3d.NewNode(nodeName)
	_ = root.AddChild(n)

	d := &scenemodel.Drawable{
		Node:  n,
		Parts: parts,
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{nodeName: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(parts),
		Materials: len(matNames),
	}
	scenelod.NameMaterials(built, matNames)

	rep := MeshPotteryReport{
		Style:     cfg.style,
		Height:    mpotCleanZero(cfg.height),
		Radius:    mpotCleanZero(cfg.radius),
		Segments:  cfg.segments,
		Handles:   cfg.handles,
		Lid:       cfg.lid,
		Seed:      cfg.seed,
		Submeshes: len(parts),
		Materials: len(matNames),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// MeshPotteryGLB builds the pottery vessel from opts and writes it atomically as a GLB to outPath.
func MeshPotteryGLB(outPath string, opts MeshPotteryOptions) (MeshPotteryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPotteryReport{}, errors.New("gen mesh pottery: output path is required")
	}
	b, rep, err := BuildMeshPottery(opts)
	if err != nil {
		return MeshPotteryReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return MeshPotteryReport{}, fmt.Errorf("gen mesh pottery: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPotteryReport{}, fmt.Errorf("gen mesh pottery: mkdir: %w", err)
	}
	if err := mpotWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPotteryReport{}, fmt.Errorf("gen mesh pottery: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mpotPoint struct {
	r float64
	y float64
}

type mpotRNG struct {
	state uint64
}

func mpotNewRNG(seed int64) *mpotRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mpotRNG{state: s}
}

func (g *mpotRNG) NextUint64() uint64 {
	g.state += 0x9e3779b97f4a7c15
	z := g.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// signed returns a deterministic float64 in [-1, 1].
func (g *mpotRNG) Signed() float64 {
	u := float64(g.NextUint64()>>11) / float64(uint64(1)<<53)
	return u*2.0 - 1.0
}

// mpotBuildExteriorProfile returns scaled exterior profile points (r, y) from base edge to outer rim top,
// along with inner rim radius, outer rim radius, wall thickness, and base thickness.
func mpotBuildExteriorProfile(cfg mpotConfig) ([]mpotPoint, float64, float64, float64, float64) {
	var raw []mpotPoint
	var wallFrac, baseFrac float64

	switch cfg.style {
	case "amphora":
		// Classical Greek/Roman tall two-handled storage amphora: tapered foot, full ovoid belly, narrow neck, rolled rim.
		raw = []mpotPoint{
			{0.34, 0.00},
			{0.38, 0.03},
			{0.32, 0.07},
			{0.44, 0.16},
			{0.68, 0.30},
			{0.92, 0.45},
			{1.00, 0.56},
			{0.95, 0.66},
			{0.72, 0.75},
			{0.42, 0.81},
			{0.34, 0.87},
			{0.35, 0.93},
			{0.44, 0.97},
			{0.47, 0.99},
			{0.43, 1.00},
		}
		wallFrac = 0.085
		baseFrac = 0.065

	case "urn":
		// Ornate dungeon/temple funerary urn: stepped pedestal base, wide rounded shoulder, collared neck.
		raw = []mpotPoint{
			{0.56, 0.00},
			{0.58, 0.04},
			{0.50, 0.07},
			{0.36, 0.12},
			{0.40, 0.17},
			{0.64, 0.28},
			{0.88, 0.44},
			{1.00, 0.60},
			{0.98, 0.71},
			{0.84, 0.80},
			{0.62, 0.87},
			{0.56, 0.92},
			{0.64, 0.96},
			{0.66, 0.99},
			{0.61, 1.00},
		}
		wallFrac = 0.095
		baseFrac = 0.090

	case "pot":
		// Classic RPG breakable bulbous clay storage pot / jar with thick rolled lip.
		raw = []mpotPoint{
			{0.52, 0.00},
			{0.58, 0.05},
			{0.78, 0.16},
			{0.95, 0.32},
			{1.00, 0.48},
			{0.96, 0.64},
			{0.84, 0.77},
			{0.68, 0.86},
			{0.64, 0.91},
			{0.74, 0.95},
			{0.77, 0.98},
			{0.72, 1.00},
		}
		wallFrac = 0.11
		baseFrac = 0.07

	case "vase":
		// Slender glazed porcelain/ceramic decorative vase with S-curve profile and flared neck.
		raw = []mpotPoint{
			{0.48, 0.00},
			{0.52, 0.04},
			{0.46, 0.09},
			{0.66, 0.20},
			{0.92, 0.34},
			{1.00, 0.46},
			{0.90, 0.58},
			{0.62, 0.70},
			{0.40, 0.79},
			{0.36, 0.86},
			{0.45, 0.93},
			{0.58, 0.98},
			{0.60, 1.00},
		}
		wallFrac = 0.075
		baseFrac = 0.06

	case "planter":
		// Wide tapered terracotta courtyard flower pot with thick collar rim.
		raw = []mpotPoint{
			{0.58, 0.00},
			{0.62, 0.04},
			{0.67, 0.18},
			{0.74, 0.38},
			{0.82, 0.58},
			{0.89, 0.76},
			{0.91, 0.82},
			{0.99, 0.84},
			{1.00, 0.92},
			{0.99, 0.98},
			{0.95, 1.00},
		}
		wallFrac = 0.105
		baseFrac = 0.075
	}

	// Apply subtle deterministic handmade variation when seed != 0.
	pts := make([]mpotPoint, len(raw))
	var bellyScale, phase, wobbleAmp, yShift float64
	if cfg.seed != 0 {
		rng := mpotNewRNG(cfg.seed)
		bellyScale = 1.0 + 0.035*rng.Signed()
		phase = rng.Signed() * math.Pi
		wobbleAmp = 0.025 * (0.5 + 0.5*math.Abs(rng.Signed()))
		yShift = 0.022 * rng.Signed()
	}

	for i, p := range raw {
		rf := p.r
		yf := p.y
		if cfg.seed != 0 && i > 0 && i < len(raw)-1 {
			env := math.Sin(math.Pi * yf)
			rf *= 1.0 + (bellyScale-1.0)*env + wobbleAmp*env*math.Sin(2.0*math.Pi*yf+phase)
			if rf < 0.15 {
				rf = 0.15
			}
			yf += yShift * env * (1.0 - yf)
			if yf <= pts[i-1].y+1e-4 {
				yf = pts[i-1].y + 1e-4
			}
			if yf >= 0.995 {
				yf = 0.995
			}
		}
		pts[i] = mpotPoint{r: rf, y: yf}
	}

	// Normalize max radius back to 1.0 so -radius always controls the exact max belly radius.
	maxR := 0.0
	for _, p := range pts {
		if p.r > maxR {
			maxR = p.r
		}
	}
	if maxR <= mpotAxisEps {
		maxR = 1.0
	}
	for i := range pts {
		pts[i].r = (pts[i].r / maxR) * cfg.radius
		pts[i].y = pts[i].y * cfg.height
	}

	wallThick := cfg.radius * wallFrac
	if wallThick > cfg.height*0.08 {
		wallThick = cfg.height * 0.08
	}
	if wallThick < 0.004 {
		wallThick = 0.004
	}
	baseThick := cfg.height * baseFrac
	if baseThick < wallThick {
		baseThick = wallThick
	}
	if baseThick > cfg.height*0.25 {
		baseThick = cfg.height * 0.25
	}

	outerRimR := pts[len(pts)-1].r
	innerRimR := outerRimR - wallThick
	minInner := outerRimR * 0.55
	if innerRimR < minInner {
		innerRimR = minInner
	}

	return pts, innerRimR, outerRimR, wallThick, baseThick
}

// mpotBuildHollowProfile turns an exterior vessel profile into a closed manifold hollow profile:
// bottom center -> exterior wall -> rounded lip -> interior wall -> interior bottom center.
func mpotBuildHollowProfile(ext []mpotPoint, wallThick, baseThick float64) []mpotPoint {
	full := make([]mpotPoint, 0, len(ext)*2+6)

	// Start at center of grounded exterior base (0, 0).
	full = append(full, mpotPoint{r: 0, y: 0})
	full = append(full, ext...)

	// Rounded top lip transition from exterior rim into interior wall.
	rim := ext[len(ext)-1]
	innerRimR := rim.r - wallThick
	if innerRimR < rim.r*0.55 {
		innerRimR = rim.r * 0.55
	}
	lipMidR := 0.5 * (rim.r + innerRimR)
	lipDrop := math.Min(wallThick*0.45, (rim.y-baseThick)*0.15)
	if lipDrop < 0 {
		lipDrop = 0
	}
	full = append(full,
		mpotPoint{r: lipMidR, y: rim.y + lipDrop*0.18},
		mpotPoint{r: innerRimR, y: rim.y - lipDrop*0.35},
	)

	// Interior wall descending from rim down to baseThick.
	for i := len(ext) - 2; i >= 1; i-- {
		p := ext[i]
		if p.y <= baseThick+1e-4 {
			continue
		}
		ir := p.r - wallThick
		minIR := math.Min(p.r*0.55, innerRimR*0.75)
		if ir < minIR {
			ir = minIR
		}
		if ir < 0.005 {
			ir = 0.005
		}
		full = append(full, mpotPoint{r: ir, y: p.y})
	}

	// Interior floor corner and center.
	floorR := ext[0].r - wallThick
	if floorR < ext[0].r*0.45 {
		floorR = ext[0].r * 0.45
	}
	if floorR < 0.005 {
		floorR = 0.005
	}
	full = append(full,
		mpotPoint{r: floorR, y: baseThick},
		mpotPoint{r: 0, y: baseThick},
	)
	return full
}

// mpotSampleProfileRadius linearly interpolates the exterior profile radius at height y.
func mpotSampleProfileRadius(ext []mpotPoint, y float64) float64 {
	if len(ext) == 0 {
		return 0
	}
	if y <= ext[0].y {
		return ext[0].r
	}
	for i := 1; i < len(ext); i++ {
		if y <= ext[i].y {
			dy := ext[i].y - ext[i-1].y
			if dy <= 1e-9 {
				return ext[i].r
			}
			t := (y - ext[i-1].y) / dy
			return ext[i-1].r + t*(ext[i].r-ext[i-1].r)
		}
	}
	return ext[len(ext)-1].r
}

// mpotAddTrimBands generates decorative raised glaze/relief bands around the exterior of the vessel.
func mpotAddTrimBands(tb *mpotMeshBuilder, cfg mpotConfig, ext []mpotPoint) {
	type bandSpec struct {
		y0Frac float64
		y1Frac float64
		relief float64
	}
	var bands []bandSpec
	switch cfg.style {
	case "amphora":
		bands = []bandSpec{
			{0.62, 0.72, cfg.radius * 0.022},
			{0.83, 0.88, cfg.radius * 0.018},
		}
	case "urn":
		bands = []bandSpec{
			{0.58, 0.74, cfg.radius * 0.032},
			{0.05, 0.09, cfg.radius * 0.020},
		}
	case "pot":
		bands = []bandSpec{
			{0.58, 0.70, cfg.radius * 0.024},
		}
	case "vase":
		bands = []bandSpec{
			{0.76, 0.85, cfg.radius * 0.020},
			{0.44, 0.50, cfg.radius * 0.016},
		}
	case "planter":
		bands = []bandSpec{
			{0.85, 0.95, cfg.radius * 0.022},
		}
	}

	for _, band := range bands {
		y0 := band.y0Frac * cfg.height
		y1 := band.y1Frac * cfg.height
		if y1 <= y0+1e-4 {
			continue
		}
		bevel := math.Min((y1-y0)*0.16, band.relief*1.4)
		steps := 5
		prof := make([]mpotPoint, 0, steps+4)

		// Anchor inside/flush with the vessel surface, step outward, follow exterior curve, step back in.
		rStart := mpotSampleProfileRadius(ext, y0)
		prof = append(prof, mpotPoint{r: math.Max(0.002, rStart-band.relief*0.35), y: y0})
		for k := 0; k <= steps; k++ {
			t := float64(k) / float64(steps)
			y := y0 + bevel + t*(y1-y0-2*bevel)
			r := mpotSampleProfileRadius(ext, y) + band.relief
			prof = append(prof, mpotPoint{r: r, y: y})
		}
		rEnd := mpotSampleProfileRadius(ext, y1)
		prof = append(prof, mpotPoint{r: math.Max(0.002, rEnd-band.relief*0.35), y: y1})

		mpotRevolveProfile(tb, prof, cfg.segments, 1.0)
	}
}

// mpotAddTwinHandles builds two curved loop handles on +X and -X sides.
func mpotAddTwinHandles(b *mpotMeshBuilder, cfg mpotConfig, ext []mpotPoint, wallThick float64) {
	var yLowFrac, yHighFrac, archOutFrac, archLiftFrac, tubeRFrac float64
	switch cfg.style {
	case "amphora":
		yLowFrac, yHighFrac = 0.62, 0.91
		archOutFrac, archLiftFrac = 0.42, 0.04
		tubeRFrac = 0.095
	case "urn":
		yLowFrac, yHighFrac = 0.56, 0.84
		archOutFrac, archLiftFrac = 0.36, 0.05
		tubeRFrac = 0.105
	case "pot":
		yLowFrac, yHighFrac = 0.52, 0.82
		archOutFrac, archLiftFrac = 0.32, 0.02
		tubeRFrac = 0.105
	case "vase":
		yLowFrac, yHighFrac = 0.52, 0.84
		archOutFrac, archLiftFrac = 0.34, 0.03
		tubeRFrac = 0.08
	case "planter":
		yLowFrac, yHighFrac = 0.55, 0.84
		archOutFrac, archLiftFrac = 0.28, 0.02
		tubeRFrac = 0.10
	}

	yLow := yLowFrac * cfg.height
	yHigh := yHighFrac * cfg.height
	rLow := mpotSampleProfileRadius(ext, yLow) - wallThick*0.35
	rHigh := mpotSampleProfileRadius(ext, yHigh) - wallThick*0.35
	if rLow < 0.005 {
		rLow = 0.005
	}
	if rHigh < 0.005 {
		rHigh = 0.005
	}

	maxExtR := math.Max(mpotSampleProfileRadius(ext, yLow), mpotSampleProfileRadius(ext, yHigh))
	reach := maxExtR + cfg.radius*archOutFrac
	tubeRx := cfg.radius * tubeRFrac
	tubeRz := tubeRx * 1.25 // Slightly strap-like ceramic handle cross-section.
	if tubeRx < 0.005 {
		tubeRx = 0.005
		tubeRz = 0.006
	}

	const pathSteps = 16
	tubeSegs := 10
	if cfg.segments < 12 {
		tubeSegs = 8
	}

	for _, side := range []float64{1.0, -1.0} {
		p0 := [3]float64{side * rLow, yLow, 0}
		p1 := [3]float64{side * reach, yLow + (yHigh-yLow)*0.22, 0}
		p2 := [3]float64{side * (reach * 0.96), yHigh + cfg.height*archLiftFrac, 0}
		p3 := [3]float64{side * rHigh, yHigh, 0}

		pts := make([][3]float64, pathSteps+1)
		tans := make([][3]float64, pathSteps+1)
		for i := 0; i <= pathSteps; i++ {
			t := float64(i) / float64(pathSteps)
			pts[i] = mpotCubicBezier(p0, p1, p2, p3, t)
			tans[i] = mpotNormalize3(mpotCubicBezierDeriv(p0, p1, p2, p3, t))
		}

		// Stable frame in XY plane: binormal is +Z for +X side, -Z for -X side so normal points outward.
		ringIdx := make([][]uint32, pathSteps+1)
		binormal := [3]float64{0, 0, side}
		for i := 0; i <= pathSteps; i++ {
			t := float64(i) / float64(pathSteps)
			// Slight flare at attachment roots for authentic hand-joined clay look.
			flare := 1.0 + 0.22*math.Pow(2.0*t-1.0, 4.0)
			rx := tubeRx * flare
			rz := tubeRz * flare

			tan := tans[i]
			nrmDir := mpotNormalize3(mpotCross3(binormal, tan))
			biDir := mpotNormalize3(mpotCross3(tan, nrmDir))

			ring := make([]uint32, tubeSegs+1)
			for s := 0; s <= tubeSegs; s++ {
				phi := 2.0 * math.Pi * float64(s) / float64(tubeSegs)
				cp := math.Cos(phi)
				sp := math.Sin(phi)
				pos := [3]float64{
					pts[i][0] + nrmDir[0]*rx*cp + biDir[0]*rz*sp,
					pts[i][1] + nrmDir[1]*rx*cp + biDir[1]*rz*sp,
					pts[i][2] + nrmDir[2]*rx*cp + biDir[2]*rz*sp,
				}
				// Elliptical outward normal.
				nrm := mpotNormalize3([3]float64{
					nrmDir[0]*(cp/rx) + biDir[0]*(sp/rz),
					nrmDir[1]*(cp/rx) + biDir[1]*(sp/rz),
					nrmDir[2]*(cp/rx) + biDir[2]*(sp/rz),
				})
				u := float64(s) / float64(tubeSegs)
				ring[s] = b.AddVertex(pos, nrm, u, t)
			}
			ringIdx[i] = ring
		}

		for i := 0; i < pathSteps; i++ {
			for s := 0; s < tubeSegs; s++ {
				v00 := ringIdx[i][s]
				v01 := ringIdx[i][s+1]
				v10 := ringIdx[i+1][s]
				v11 := ringIdx[i+1][s+1]
				// Check winding against outward normal at v00.
				b.AddTriOriented(v00, v10, v11)
				b.AddTriOriented(v00, v11, v01)
			}
		}
	}
}

// mpotAddDomedLid builds a fitted domed ceramic lid with a turned finial knob atop the rim.
func mpotAddDomedLid(bodyB, trimB *mpotMeshBuilder, cfg mpotConfig, innerRimR, outerRimR float64) {
	yRim := cfg.height
	flangeR := innerRimR * 0.94
	if flangeR < 0.005 {
		flangeR = 0.005
	}
	flangeDepth := math.Min(cfg.height*0.045, outerRimR*0.22)
	overhangR := outerRimR * 1.04
	domeH := cfg.height * 0.13
	if domeH > outerRimR*0.75 {
		domeH = outerRimR * 0.75
	}
	knobNeckR := outerRimR * 0.16
	knobHeadR := outerRimR * 0.24
	knobH := domeH * 0.75

	// Main domed lid body (with inner seating flange).
	lidProf := []mpotPoint{
		{0.0, yRim - flangeDepth},
		{flangeR, yRim - flangeDepth},
		{flangeR, yRim - flangeDepth*0.12},
		{overhangR, yRim - flangeDepth*0.05},
		{overhangR, yRim + domeH*0.18},
		{outerRimR * 0.88, yRim + domeH*0.42},
		{outerRimR * 0.65, yRim + domeH*0.72},
		{outerRimR * 0.36, yRim + domeH*0.92},
		{knobNeckR * 0.95, yRim + domeH},
		{0.0, yRim + domeH},
	}
	mpotRevolveProfile(bodyB, lidProf, cfg.segments, 1.0)

	// Turned decorative finial knob on trim material.
	yKnob := yRim + domeH - domeH*0.04
	knobProf := []mpotPoint{
		{0.0, yKnob},
		{knobNeckR * 1.15, yKnob},
		{knobNeckR * 0.85, yKnob + knobH*0.28},
		{knobHeadR, yKnob + knobH*0.58},
		{knobHeadR * 0.82, yKnob + knobH*0.84},
		{knobHeadR * 0.35, yKnob + knobH*0.97},
		{0.0, yKnob + knobH},
	}
	mpotRevolveProfile(trimB, knobProf, cfg.segments, 1.0)
}

// mpotAddPlanterSoil builds a slightly mounded potting soil disc inside a terracotta planter.
func mpotAddPlanterSoil(sb *mpotMeshBuilder, cfg mpotConfig, ext []mpotPoint, wallThick float64) {
	soilY := cfg.height * 0.84
	soilR := mpotSampleProfileRadius(ext, soilY) - wallThick*0.75
	if soilR < 0.01 {
		soilR = 0.01
	}
	moundH := cfg.height * 0.045
	if cfg.seed != 0 {
		rng := mpotNewRNG(cfg.seed + 7919)
		moundH *= 1.0 + 0.25*rng.Signed()
	}

	const rings = 5
	prof := make([]mpotPoint, 0, rings+2)
	prof = append(prof, mpotPoint{r: soilR, y: soilY - cfg.height*0.02})
	for k := rings; k >= 0; k-- {
		frac := float64(k) / float64(rings)
		r := soilR * frac
		// Gentle dome mound rising toward center.
		y := soilY + moundH*(1.0-frac*frac)
		prof = append(prof, mpotPoint{r: r, y: y})
	}
	mpotRevolveProfile(sb, prof, cfg.segments, 1.0)
}

type mpotStripNode struct {
	pt   mpotPoint
	n2   [2]float64
	vTex float64
}

// mpotRevolveProfile revolves a 2D (r, y) profile 360 degrees around the Y axis
// with automatic crease splitting and outward unit normals.
func mpotRevolveProfile(b *mpotMeshBuilder, rawPts []mpotPoint, segments int, vScale float64) {
	// Deduplicate coincident consecutive points.
	pts := make([]mpotPoint, 0, len(rawPts))
	for _, p := range rawPts {
		if len(pts) > 0 && math.Hypot(p.r-pts[len(pts)-1].r, p.y-pts[len(pts)-1].y) <= 1e-7 {
			continue
		}
		pts = append(pts, p)
	}
	m := len(pts)
	if m < 2 {
		return
	}

	// Cumulative arc length for clean V texture coordinates.
	arcV := make([]float64, m)
	totalLen := 0.0
	for i := 1; i < m; i++ {
		totalLen += math.Hypot(pts[i].r-pts[i-1].r, pts[i].y-pts[i-1].y)
		arcV[i] = totalLen
	}
	if totalLen > 1e-9 {
		for i := range arcV {
			arcV[i] = (arcV[i] / totalLen) * vScale
		}
	}

	// Segment outward 2D normals: for (dr, dy) along profile, outward normal is (dy, -dr).
	segN := make([][2]float64, m-1)
	for i := 0; i < m-1; i++ {
		dr := pts[i+1].r - pts[i].r
		dy := pts[i+1].y - pts[i].y
		segN[i] = mpotNormalize2([2]float64{dy, -dr})
	}

	// Split profile into smooth strips at sharp corners (crease angle > 40 deg).
	var strips [][]mpotStripNode
	stripStart := 0
	for i := 1; i < m-1; i++ {
		dot := segN[i-1][0]*segN[i][0] + segN[i-1][1]*segN[i][1]
		if dot < mpotCreaseCosLimit {
			strips = append(strips, mpotMakeStrip(pts, segN, arcV, stripStart, i))
			stripStart = i
		}
	}
	strips = append(strips, mpotMakeStrip(pts, segN, arcV, stripStart, m-1))

	for _, strip := range strips {
		nNodes := len(strip)
		if nNodes < 2 {
			continue
		}
		grid := make([][]uint32, nNodes)
		for k, node := range strip {
			row := make([]uint32, segments+1)
			for s := 0; s <= segments; s++ {
				u := float64(s) / float64(segments)
				theta := 2.0 * math.Pi * u
				pos := mpotMapPoint(node.pt.r, node.pt.y, theta)
				nrm := mpotMapNormal(node.n2[0], node.n2[1], theta)
				row[s] = b.AddVertex(pos, nrm, u, node.vTex)
			}
			grid[k] = row
		}

		for k := 0; k < nNodes-1; k++ {
			for s := 0; s < segments; s++ {
				v00 := grid[k][s]
				v01 := grid[k][s+1]
				v10 := grid[k+1][s]
				v11 := grid[k+1][s+1]
				b.AddTri(v00, v01, v11)
				b.AddTri(v00, v11, v10)
			}
		}
	}
}

func mpotMakeStrip(pts []mpotPoint, segN [][2]float64, arcV []float64, segStart, segEnd int) []mpotStripNode {
	count := segEnd - segStart + 1
	out := make([]mpotStripNode, count)
	for k := 0; k < count; k++ {
		vi := segStart + k
		var n2 [2]float64
		switch {
		case k == 0:
			n2 = segN[segStart]
		case k == count-1:
			n2 = segN[segEnd-1]
		default:
			n2 = mpotNormalize2([2]float64{
				segN[vi-1][0] + segN[vi][0],
				segN[vi-1][1] + segN[vi][1],
			})
		}
		out[k] = mpotStripNode{
			pt:   pts[vi],
			n2:   n2,
			vTex: arcV[vi],
		}
	}
	return out
}

func mpotMapPoint(r, y, theta float64) [3]float64 {
	return [3]float64{r * math.Cos(theta), y, -r * math.Sin(theta)}
}

func mpotMapNormal(nr, ny, theta float64) [3]float64 {
	return mpotNormalize3([3]float64{nr * math.Cos(theta), ny, -nr * math.Sin(theta)})
}

type mpotMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *mpotMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, mpotNormalize3(n))
	b.uvs = append(b.uvs, [2]float64{u, v})
	return idx
}

func (b *mpotMeshBuilder) AddTri(i0, i1, i2 uint32) {
	p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
	if mpotTriArea(p0, p1, p2) <= mpotMinArea {
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

// addTriOriented adds a triangle whose winding matches the average of its vertex normals.
func (b *mpotMeshBuilder) AddTriOriented(i0, i1, i2 uint32) {
	p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	faceN := mpotCross3(e1, e2)
	if mpotLen3(faceN) <= 2.0*mpotMinArea {
		return
	}
	n0, n1, n2 := b.normals[i0], b.normals[i1], b.normals[i2]
	avgN := [3]float64{n0[0] + n1[0] + n2[0], n0[1] + n1[1] + n2[1], n0[2] + n1[2] + n2[2]}
	if mpotDot3(faceN, avgN) < 0 {
		b.indices = append(b.indices, i0, i2, i1)
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mpotMeshBuilder) ToMesh() render3d.Mesh {
	nVerts := len(b.positions)
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	for i := 0; i < nVerts; i++ {
		p := b.positions[i]
		n := b.normals[i]
		uv := b.uvs[i]
		pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		uvs[i] = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
	}
	m := sceneuvupright.Mesh(render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   b.indices,
	})
	mpotComputeTangents(&m)
	return m
}

func mpotGroundAndMeasure(builders []*mpotMeshBuilder) ([3]float64, [3]float64) {
	first := true
	minY := 0.0
	for _, b := range builders {
		for _, p := range b.positions {
			if first || p[1] < minY {
				minY = p[1]
				first = false
			}
		}
	}
	if !first && minY != 0 {
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i][1] -= minY
			}
		}
	}

	var bMin, bMax [3]float64
	first = true
	for _, b := range builders {
		for _, p := range b.positions {
			if first {
				bMin = p
				bMax = p
				first = false
				continue
			}
			for k := 0; k < 3; k++ {
				if p[k] < bMin[k] {
					bMin[k] = p[k]
				}
				if p[k] > bMax[k] {
					bMax[k] = p[k]
				}
			}
		}
	}
	return mpotCleanVec3(bMin), mpotCleanVec3(bMax)
}

func mpotComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.Normals) != n || len(m.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(uv1.X - uv0.X)
		t1 := float64(uv1.Y - uv0.Y)
		s2 := float64(uv2.X - uv0.X)
		t2 := float64(uv2.Y - uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) <= 1e-12 {
			continue
		}
		invDet := 1.0 / det
		sdir := [3]float64{
			(t2*x1 - t1*x2) * invDet,
			(t2*y1 - t1*y2) * invDet,
			(t2*z1 - t1*z2) * invDet,
		}
		tdir := [3]float64{
			(s1*x2 - s2*x1) * invDet,
			(s1*y2 - s2*y1) * invDet,
			(s1*z2 - s2*z1) * invDet,
		}
		for _, idx := range []uint32{i0, i1, i2} {
			tan1[idx][0] += sdir[0]
			tan1[idx][1] += sdir[1]
			tan1[idx][2] += sdir[2]
			tan2[idx][0] += tdir[0]
			tan2[idx][1] += tdir[1]
			tan2[idx][2] += tdir[2]
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nv := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
		tv := tan1[i]
		dot := mpotDot3(nv, tv)
		ortho := [3]float64{tv[0] - nv[0]*dot, tv[1] - nv[1]*dot, tv[2] - nv[2]*dot}
		if mpotLen3(ortho) <= 1e-9 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(nv[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho = mpotCross3(nv, ref)
		}
		ortho = mpotNormalize3(ortho)
		w := 1.0
		if mpotDot3(mpotCross3(nv, tv), tan2[i]) < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{
			X: float32(ortho[0]),
			Y: float32(ortho[1]),
			Z: float32(ortho[2]),
			W: float32(w),
		}
	}
	m.Tangents = tangents
}

func mpotCubicBezier(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3.0 * u * u * t
	b2 := 3.0 * u * t * t
	b3 := t * t * t
	return [3]float64{
		b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
		b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
		b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
	}
}

func mpotCubicBezierDeriv(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	return [3]float64{
		3.0*u*u*(p1[0]-p0[0]) + 6.0*u*t*(p2[0]-p1[0]) + 3.0*t*t*(p3[0]-p2[0]),
		3.0*u*u*(p1[1]-p0[1]) + 6.0*u*t*(p2[1]-p1[1]) + 3.0*t*t*(p3[1]-p2[1]),
		3.0*u*u*(p1[2]-p0[2]) + 6.0*u*t*(p2[2]-p1[2]) + 3.0*t*t*(p3[2]-p2[2]),
	}
}

func mpotWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpottery-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func mpotIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpotNormalize2(v [2]float64) [2]float64 {
	l := math.Hypot(v[0], v[1])
	if l <= 1e-12 {
		return [2]float64{1, 0}
	}
	return [2]float64{v[0] / l, v[1] / l}
}

func mpotLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mpotDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mpotNormalize3(v [3]float64) [3]float64 {
	l := mpotLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mpotCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpotTriArea(a, b, c [3]float64) float64 {
	e1 := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	return 0.5 * mpotLen3(mpotCross3(e1, e2))
}

func mpotCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpotCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpotCleanZero(v[0]), mpotCleanZero(v[1]), mpotCleanZero(v[2])}
}

func mpotSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
