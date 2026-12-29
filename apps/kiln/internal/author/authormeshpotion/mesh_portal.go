package authormeshpotion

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mprtDefaultStyle    = "stargate"
	mprtDefaultRadius   = 1.5
	mprtDefaultChevrons = 7
	mprtDefaultSeed     = int64(1)

	mprtMinChevrons = 4
	mprtMaxChevrons = 12
	mprtEps         = 1e-12
)

// MeshPortalOptions configures BuildMeshPortal and WriteMeshPortalGLB.
type MeshPortalOptions struct {
	Style       string
	Radius      float64
	Active      bool
	Steps       bool
	Chevrons    int
	FrameColor  string
	VortexColor string
	AccentColor string
	Seed        int64
}

// DefaultMeshPortalOptions returns the default options for procedural portal generation.
func DefaultMeshPortalOptions() MeshPortalOptions {
	return MeshPortalOptions{
		Style:    mprtDefaultStyle,
		Radius:   mprtDefaultRadius,
		Active:   true,
		Steps:    true,
		Chevrons: mprtDefaultChevrons,
		Seed:     mprtDefaultSeed,
	}
}

// MeshPortalReport summarizes a BuildMeshPortal or WriteMeshPortalGLB run.
type MeshPortalReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Active    bool       `json:"active"`
	Steps     bool       `json:"steps"`
	Chevrons  int        `json:"chevrons"`
	Seed      int64      `json:"seed"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprtStylePalette struct {
	frameHex        string
	vortexHex       string
	accentHex       string
	frameRoughness  float32
	frameMetallic   float32
	accentRoughness float32
	accentMetallic  float32
	accentGlow      float32
}

func mprtPaletteForStyle(style string) mprtStylePalette {
	switch style {
	case "stargate":
		return mprtStylePalette{
			frameHex:        "#5c6470",
			vortexHex:       "#22c8ff",
			accentHex:       "#d4a44a",
			frameRoughness:  0.55,
			frameMetallic:   0.38,
			accentRoughness: 0.32,
			accentMetallic:  0.75,
			accentGlow:      0.25,
		}
	case "arcane":
		return mprtStylePalette{
			frameHex:        "#6e6a62",
			vortexHex:       "#7b4dff",
			accentHex:       "#58e6ff",
			frameRoughness:  0.82,
			frameMetallic:   0.05,
			accentRoughness: 0.22,
			accentMetallic:  0.15,
			accentGlow:      0.85,
		}
	case "obsidian":
		return mprtStylePalette{
			frameHex:        "#231d2b",
			vortexHex:       "#b23aff",
			accentHex:       "#ff5e2b",
			frameRoughness:  0.68,
			frameMetallic:   0.18,
			accentRoughness: 0.35,
			accentMetallic:  0.25,
			accentGlow:      0.65,
		}
	case "scifi":
		return mprtStylePalette{
			frameHex:        "#3a4554",
			vortexHex:       "#00e5ff",
			accentHex:       "#ff8a24",
			frameRoughness:  0.34,
			frameMetallic:   0.82,
			accentRoughness: 0.25,
			accentMetallic:  0.70,
			accentGlow:      0.55,
		}
	case "telepad":
		return mprtStylePalette{
			frameHex:        "#434d5b",
			vortexHex:       "#19f0d8",
			accentHex:       "#f0b63a",
			frameRoughness:  0.36,
			frameMetallic:   0.78,
			accentRoughness: 0.28,
			accentMetallic:  0.72,
			accentGlow:      0.50,
		}
	default:
		return mprtStylePalette{
			frameHex:        "#5c6470",
			vortexHex:       "#22c8ff",
			accentHex:       "#d4a44a",
			frameRoughness:  0.55,
			frameMetallic:   0.35,
			accentRoughness: 0.35,
			accentMetallic:  0.60,
			accentGlow:      0.25,
		}
	}
}

type mprtNormalizedOpts struct {
	style       string
	radius      float64
	active      bool
	steps       bool
	chevrons    int
	frameColor  [3]float64
	vortexColor [3]float64
	accentColor [3]float64
	palette     mprtStylePalette
	seed        int64
}

func mprtNormalizeOptions(opts MeshPortalOptions) (mprtNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mprtDefaultStyle
	}
	switch style {
	case "stargate", "arcane", "obsidian", "scifi", "telepad":
	default:
		return mprtNormalizedOpts{}, fmt.Errorf("gen mesh portal: unsupported style %q (want stargate, arcane, obsidian, scifi, or telepad)", opts.Style)
	}

	if !mprtIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mprtNormalizedOpts{}, fmt.Errorf("gen mesh portal: radius must be finite and > 0, got %v", opts.Radius)
	}

	chevrons := opts.Chevrons
	if chevrons < mprtMinChevrons || chevrons > mprtMaxChevrons {
		return mprtNormalizedOpts{}, fmt.Errorf("gen mesh portal: chevrons must be in [%d, %d], got %d", mprtMinChevrons, mprtMaxChevrons, chevrons)
	}

	pal := mprtPaletteForStyle(style)

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = pal.frameHex
	}
	frameCol, err := mprtParseHexRGBLinear(frameHex)
	if err != nil {
		return mprtNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	vortexHex := strings.TrimSpace(opts.VortexColor)
	if vortexHex == "" {
		vortexHex = pal.vortexHex
	}
	vortexCol, err := mprtParseHexRGBLinear(vortexHex)
	if err != nil {
		return mprtNormalizedOpts{}, diag.Usagef("-vortex-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = pal.accentHex
	}
	accentCol, err := mprtParseHexRGBLinear(accentHex)
	if err != nil {
		return mprtNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mprtNormalizedOpts{
		style:       style,
		radius:      opts.Radius,
		active:      opts.Active,
		steps:       opts.Steps,
		chevrons:    chevrons,
		frameColor:  frameCol,
		vortexColor: vortexCol,
		accentColor: accentCol,
		palette:     pal,
		seed:        opts.Seed,
	}, nil
}

// BuildMeshPortal generates a procedural multi-material portal scene graph and report.
func BuildMeshPortal(opts MeshPortalOptions) (*scenemodel.Built, MeshPortalReport, error) {
	cfg, err := mprtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPortalReport{}, err
	}

	rng := mprtNewRNG(cfg.seed)
	frame := &mprtBuilder{}
	accent := &mprtBuilder{}
	vortex := &mprtBuilder{}

	switch cfg.style {
	case "stargate":
		mprtBuildStargate(cfg, rng, frame, accent, vortex)
	case "arcane":
		mprtBuildArcane(cfg, rng, frame, accent, vortex)
	case "obsidian":
		mprtBuildObsidian(cfg, rng, frame, accent, vortex)
	case "scifi":
		mprtBuildSciFi(cfg, rng, frame, accent, vortex)
	case "telepad":
		mprtBuildTelepad(cfg, rng, frame, accent, vortex)
	}

	// Ground the assembled portal cleanly at Y = 0.
	builders := []*mprtBuilder{frame, accent, vortex}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshPortalReport{}, fmt.Errorf("gen mesh portal: style %q produced no geometry", cfg.style)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	type mprtSlot struct {
		name    string
		builder *mprtBuilder
		mat     scenemodel.Material
	}

	slots := []mprtSlot{
		{
			name:    "portal_frame",
			builder: frame,
			mat: scenemodel.Material{
				Name: "portal_frame",
				BaseColor: math3d.Vec4{
					X: float32(cfg.frameColor[0]),
					Y: float32(cfg.frameColor[1]),
					Z: float32(cfg.frameColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.frameRoughness,
				Metallic:  cfg.palette.frameMetallic,
			},
		},
		{
			name:    "portal_accent",
			builder: accent,
			mat: scenemodel.Material{
				Name: "portal_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.accentRoughness,
				Metallic:  cfg.palette.accentMetallic,
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * cfg.palette.accentGlow,
					Y: float32(cfg.accentColor[1]) * cfg.palette.accentGlow,
					Z: float32(cfg.accentColor[2]) * cfg.palette.accentGlow,
				},
			},
		},
	}
	if cfg.active && len(vortex.pos) > 0 {
		slots = append(slots, mprtSlot{
			name:    "portal_vortex",
			builder: vortex,
			mat: scenemodel.Material{
				Name: "portal_vortex",
				BaseColor: math3d.Vec4{
					X: float32(cfg.vortexColor[0]),
					Y: float32(cfg.vortexColor[1]),
					Z: float32(cfg.vortexColor[2]),
					W: 0.85,
				},
				Roughness:   0.15,
				Metallic:    0.0,
				Emissive:    math3d.Vec3{X: float32(cfg.vortexColor[0]) * 1.5, Y: float32(cfg.vortexColor[1]) * 1.5, Z: float32(cfg.vortexColor[2]) * 1.5},
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "portal_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshPortalReport{}, fmt.Errorf("gen mesh portal: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshPortalReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Active:    cfg.active,
		Steps:     cfg.steps,
		Chevrons:  cfg.chevrons,
		Seed:      cfg.seed,
		Submeshes: len(parts),
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mprtCleanVec3(bMin),
		BoundsMax: mprtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPortalGLB generates a procedural portal mesh and writes it atomically to outPath.
func WriteMeshPortalGLB(outPath string, opts MeshPortalOptions) (MeshPortalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPortalReport{}, errors.New("gen mesh portal: output path is required")
	}

	built, rep, err := BuildMeshPortal(opts)
	if err != nil {
		return MeshPortalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPortalReport{}, fmt.Errorf("gen mesh portal: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPortalReport{}, fmt.Errorf("gen mesh portal: mkdir: %w", err)
	}
	if err := mprtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPortalReport{}, fmt.Errorf("gen mesh portal: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Stargate ---
// Massive circular segmented ring gate mounted on a stepped ramp dais, studded
// with radial chevron lock blocks and a double-sided glowing vortex membrane.
func mprtBuildStargate(cfg mprtNormalizedOpts, rng *mprtRNG, frame, accent, vortex *mprtBuilder) {
	r := cfg.radius
	ringThickness := r * 0.30
	ringDepth := r * 0.34
	outerR := r + ringThickness

	daisH := r * 0.36
	if !cfg.steps {
		daisH = r * 0.16
	}
	centerY := daisH + r*0.86

	// Base dais or cradle.
	if cfg.steps {
		mprtAddSteppedDais(frame, accent, r*1.75, r*1.45, daisH, 3)
	} else {
		// Compact cradle saddle supporting the lower arc of the ring.
		frame.AddTaperedBox([3]float64{0, daisH * 0.5, 0}, [2]float64{r * 1.45, ringDepth * 1.65}, [2]float64{r * 1.25, ringDepth * 1.35}, daisH, 0, 0, 0)
	}

	// Segmented stone/metal main ring.
	segs := max(24, cfg.chevrons*4)
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		jitterR := (rng.Float64()*2.0 - 1.0) * r * 0.012
		jitterD := (rng.Float64()*2.0 - 1.0) * r * 0.008
		frame.addRingArc([3]float64{0, centerY, 0}, r, outerR+jitterR, ringDepth*0.5+jitterD, a0, a1, 1, false)
	}

	// Inner glyph track rim (recessed accent band).
	accent.addRingArc([3]float64{0, centerY, 0}, r*0.97, r*1.05, ringDepth*0.54, 0, 2.0*math.Pi, max(32, segs), false)

	// Radial chevron lock blocks evenly distributed around the ring, starting from top (pi/2).
	chevW := r * 0.24
	chevH := ringThickness * 1.28
	chevD := ringDepth * 1.32
	midR := r + ringThickness*0.55
	for i := 0; i < cfg.chevrons; i++ {
		ang := math.Pi*0.5 + float64(i)*2.0*math.Pi/float64(cfg.chevrons)
		cx := math.Cos(ang) * midR
		cy := centerY + math.Sin(ang)*midR
		// Housing bracket (frame).
		frame.AddBox([3]float64{cx, cy, 0}, [3]float64{chevH, chevW * 1.15, chevD}, 0, 0, ang)
		// Glowing chevron wedge lock pointing inward (accent).
		wx := math.Cos(ang) * (r + ringThickness*0.32)
		wy := centerY + math.Sin(ang)*(r+ringThickness*0.32)
		accent.AddBox([3]float64{wx, wy, 0}, [3]float64{chevH * 0.55, chevW * 0.65, chevD * 1.12}, 0, 0, ang)
	}

	if cfg.active {
		vortex.addVortexDiscXY([3]float64{0, centerY, 0}, r*1.01, r*1.01, 36, 4)
	}
}

// --- Style 2: Arcane ---
// Ancient fantasy carved stone horseshoe arch with stepped stairs, twin flanking
// runestone pillars, floating capstone crystals, and glowing swirling vortex.
func mprtBuildArcane(cfg mprtNormalizedOpts, rng *mprtRNG, frame, accent, vortex *mprtBuilder) {
	r := cfg.radius
	archThick := r * 0.34
	archDepth := r * 0.38
	outerR := r + archThick

	daisH := r * 0.38
	if !cfg.steps {
		daisH = r * 0.14
	}
	centerY := daisH + r*0.82

	// Stepped entrance stairs or threshold slab.
	if cfg.steps {
		mprtAddSteppedDais(frame, accent, r*2.1, r*1.55, daisH, 3)
	} else {
		frame.AddTaperedBox([3]float64{0, daisH * 0.5, 0}, [2]float64{r * 2.5, archDepth * 1.8}, [2]float64{r * 2.35, archDepth * 1.6}, daisH, 0, 0, 0)
	}

	// Horseshoe arch spanning from -24 deg to +204 deg with carved stone voussoirs.
	startAng := -24.0 * math.Pi / 180.0
	endAng := 204.0 * math.Pi / 180.0
	voussoirs := max(14, cfg.chevrons*2)
	for i := 0; i < voussoirs; i++ {
		t0 := float64(i) / float64(voussoirs)
		t1 := float64(i+1) / float64(voussoirs)
		a0 := startAng + t0*(endAng-startAng)
		a1 := startAng + t1*(endAng-startAng)
		// Slightly taller keystone near top.
		peak := math.Exp(-math.Pow((t0+t1)*0.5-0.5, 2) / 0.04)
		radVar := (rng.Float64()*2.0-1.0)*r*0.025 + peak*r*0.08
		depVar := (rng.Float64()*2.0 - 1.0) * r * 0.02
		frame.addRingArc([3]float64{0, centerY, 0}, r, outerR+radVar, archDepth*0.5+depVar, a0, a1, 1, true)
	}

	// Lower stone piers connecting horseshoe springlines down to the dais.
	pierH := centerY - daisH + r*0.12
	pierW := archThick * 1.15
	pierX := r + archThick*0.48
	for _, sign := range []float64{-1, 1} {
		frame.AddTaperedBox([3]float64{sign * pierX, daisH + pierH*0.5, 0}, [2]float64{pierW * 1.15, archDepth * 1.25}, [2]float64{pierW * 0.95, archDepth * 1.05}, pierH, 0, 0, 0)
	}

	// Twin flanking runestone pillars.
	pillarX := r * 1.72
	pillarH := r * 1.75
	for _, sign := range []float64{-1, 1} {
		px := sign * pillarX
		// Stepped base.
		frame.AddTaperedBox([3]float64{px, daisH * 0.5, 0}, [2]float64{r * 0.52, r * 0.52}, [2]float64{r * 0.42, r * 0.42}, daisH, 0, 0, 0)
		// Carved monolithic shaft.
		shaftY := daisH + pillarH*0.5
		frame.AddTaperedBox([3]float64{px, shaftY, 0}, [2]float64{r * 0.36, r * 0.36}, [2]float64{r * 0.26, r * 0.26}, pillarH, 0, 0, 0)
		// Cap cornice.
		frame.AddTaperedBox([3]float64{px, daisH + pillarH + r*0.08, 0}, [2]float64{r * 0.34, r * 0.34}, [2]float64{r * 0.20, r * 0.20}, r*0.16, 0, 0, 0)
		// Inlaid glowing rune strip on front and back of pillar.
		accent.AddBox([3]float64{px, shaftY, 0}, [3]float64{r * 0.08, pillarH * 0.65, r * 0.35}, 0, 0, 0)
		// Small floating crystal above each flanking pillar.
		accent.AddCrystal([3]float64{px, daisH + pillarH + r*0.38, 0}, r*0.11, r*0.36, 6, sign*0.4, 0, 0)
	}

	// Floating capstone crystals above the arch keystone.
	keystoneY := centerY + outerR + r*0.42
	accent.AddCrystal([3]float64{0, keystoneY, 0}, r*0.18, r*0.58, 6, 0.25, 0, 0)
	accent.AddCrystal([3]float64{-r * 0.32, keystoneY - r*0.14, 0}, r*0.10, r*0.34, 6, -0.3, 0, 0.22)
	accent.AddCrystal([3]float64{r * 0.32, keystoneY - r*0.14, 0}, r*0.10, r*0.34, 6, 0.3, 0, -0.22)

	// Radial rune medallions inlaid around the horseshoe arch.
	for i := 0; i < cfg.chevrons; i++ {
		t := (float64(i) + 0.5) / float64(cfg.chevrons)
		ang := startAng + t*(endAng-startAng)
		rx := math.Cos(ang) * (r + archThick*0.5)
		ry := centerY + math.Sin(ang)*(r+archThick*0.5)
		accent.AddBox([3]float64{rx, ry, 0}, [3]float64{r * 0.14, r * 0.10, archDepth * 1.08}, 0, 0, ang)
	}

	if cfg.active {
		vortex.addVortexDiscXY([3]float64{0, centerY, 0}, r*1.01, r*1.01, 36, 4)
	}
}

// --- Style 3: Obsidian ---
// Jagged dark monolithic rectangular/pointed nether-style volcanic stone frame
// with beveled obsidian blocks and vertical glowing energy curtain.
func mprtBuildObsidian(cfg mprtNormalizedOpts, rng *mprtRNG, frame, accent, vortex *mprtBuilder) {
	r := cfg.radius
	openW := r * 2.0
	openH := r * 2.35
	blockW := r * 0.42
	blockD := r * 0.46

	daisH := r * 0.36
	if !cfg.steps {
		daisH = r * 0.18
	}

	if cfg.steps {
		mprtAddSteppedDais(frame, accent, openW*0.95+blockW, r*1.45, daisH, 3)
	} else {
		frame.AddTaperedBox([3]float64{0, daisH * 0.5, 0}, [2]float64{openW + blockW*2.2, blockD * 1.55}, [2]float64{openW + blockW*1.9, blockD * 1.35}, daisH, 0, 0, 0)
	}

	// Left and right monolithic obsidian pillars composed of stacked beveled blocks.
	stackCount := 5
	segH := openH / float64(stackCount)
	pillarX := openW*0.5 + blockW*0.5
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < stackCount; i++ {
			jy := daisH + (float64(i)+0.5)*segH
			jx := (rng.Float64()*2.0 - 1.0) * r * 0.025
			jw := blockW * (0.94 + rng.Float64()*0.14)
			jd := blockD * (0.94 + rng.Float64()*0.14)
			frame.AddTaperedBox([3]float64{sign*pillarX + jx, jy, 0}, [2]float64{jw * 1.06, jd * 1.06}, [2]float64{jw * 0.94, jd * 0.94}, segH*0.98, 0, 0, 0)
		}
		// Jagged volcanic corner spire atop each pillar.
		spireY := daisH + openH + blockW*0.55
		frame.AddTaperedBox([3]float64{sign * (pillarX + blockW*0.08), spireY, 0}, [2]float64{blockW * 0.95, blockD * 0.95}, [2]float64{blockW * 0.25, blockD * 0.25}, blockW*1.15, 0, 0, -sign*0.14)
	}

	// Pointed / stepped volcanic lintel beam across the top.
	lintelY := daisH + openH + blockW*0.42
	lintelBlocks := 5
	lintelSpan := openW + blockW*1.4
	lbW := lintelSpan / float64(lintelBlocks)
	for i := 0; i < lintelBlocks; i++ {
		t := (float64(i)+0.5)/float64(lintelBlocks) - 0.5
		bx := t * lintelSpan
		peak := (1.0 - math.Abs(t)*2.0) * blockW * 0.55
		bh := blockW*0.85 + peak + (rng.Float64()*2.0-1.0)*r*0.02
		frame.AddTaperedBox([3]float64{bx, lintelY + peak*0.4, 0}, [2]float64{lbW * 1.02, blockD * 1.08}, [2]float64{lbW * 0.88, blockD * 0.90}, bh, 0, 0, 0)
	}

	// Carved ember / rune accent blocks along the pillars and lintel.
	perimeterPts := make([][3]float64, 0, cfg.chevrons)
	leftCount := cfg.chevrons / 2
	rightCount := cfg.chevrons / 2
	topCount := cfg.chevrons - leftCount - rightCount
	for i := 0; i < leftCount; i++ {
		frac := (float64(i) + 0.5) / float64(max(1, leftCount))
		perimeterPts = append(perimeterPts, [3]float64{-pillarX, daisH + frac*openH, 0})
	}
	for i := 0; i < topCount; i++ {
		perimeterPts = append(perimeterPts, [3]float64{0, lintelY + blockW*0.25, 0})
	}
	for i := 0; i < rightCount; i++ {
		frac := (float64(i) + 0.5) / float64(max(1, rightCount))
		perimeterPts = append(perimeterPts, [3]float64{pillarX, daisH + frac*openH, 0})
	}
	for _, pt := range perimeterPts {
		accent.AddBox(pt, [3]float64{blockW * 0.42, blockW * 0.34, blockD * 1.12}, 0, 0, 0)
	}

	if cfg.active {
		vortex.addVortexCurtainXY([3]float64{0, daisH + openH*0.5, 0}, openW*1.01, openH*1.01, 8, 12)
	}
}

// --- Style 4: Sci-Fi ---
// Sleek futuristic octagonal metallic warp ring with 4 structural stabilizer
// pylons, recessed emitter conduits, and holographic energy membrane.
func mprtBuildSciFi(cfg mprtNormalizedOpts, _ *mprtRNG, frame, accent, vortex *mprtBuilder) {
	r := cfg.radius
	ringThick := r * 0.28
	ringDepth := r * 0.32
	outerR := r + ringThick

	daisH := r * 0.28
	if !cfg.steps {
		daisH = r * 0.14
	}
	centerY := daisH + r*0.92

	// Deck platform / stepped ramp.
	if cfg.steps {
		mprtAddSteppedDais(frame, accent, r*1.75, r*1.35, daisH, 2)
	} else {
		frame.AddTaperedBox([3]float64{0, daisH * 0.5, 0}, [2]float64{r * 1.6, ringDepth * 1.9}, [2]float64{r * 1.45, ringDepth * 1.65}, daisH, 0, 0, 0)
	}

	// Octagonal metallic warp ring (8 flat segments rotated by pi/8 so top/bottom/sides are horizontal/vertical).
	octOffset := math.Pi / 8.0
	frame.addRingArc([3]float64{0, centerY, 0}, r, outerR, ringDepth*0.5, octOffset, octOffset+2.0*math.Pi, 8, false)

	// Recessed inner emitter conduit channel.
	accent.addRingArc([3]float64{0, centerY, 0}, r*0.96, r*1.04, ringDepth*0.56, octOffset, octOffset+2.0*math.Pi, 8, false)

	// 4 structural stabilizer pylons at 45, 135, 225, 315 degrees.
	pylonAngles := []float64{
		math.Pi * 0.25,
		math.Pi * 0.75,
		math.Pi * 1.25,
		math.Pi * 1.75,
	}
	for _, ang := range pylonAngles {
		dirX := math.Cos(ang)
		dirY := math.Sin(ang)
		pylonLen := r * 0.62
		px := dirX * (outerR + pylonLen*0.35)
		py := centerY + dirY*(outerR+pylonLen*0.35)
		frame.AddBox([3]float64{px, py, 0}, [3]float64{pylonLen, r * 0.24, ringDepth * 1.25}, 0, 0, ang)
		// Stabilizer conduit accent strip.
		accent.AddBox([3]float64{px, py, 0}, [3]float64{pylonLen * 0.75, r * 0.08, ringDepth * 1.32}, 0, 0, ang)

		// Lower pylons get grounded anchor feet down to Y = 0.
		if dirY < 0 {
			footX := dirX * (outerR + pylonLen*0.55)
			footH := max(daisH, py)
			frame.AddTaperedBox([3]float64{footX, footH * 0.5, 0}, [2]float64{r * 0.42, ringDepth * 1.65}, [2]float64{r * 0.28, ringDepth * 1.30}, footH, 0, 0, 0)
		}
	}

	// Precision emitter nodes arrayed around the warp ring.
	for i := 0; i < cfg.chevrons; i++ {
		ang := octOffset + float64(i)*2.0*math.Pi/float64(cfg.chevrons)
		nx := math.Cos(ang) * (r + ringThick*0.52)
		ny := centerY + math.Sin(ang)*(r+ringThick*0.52)
		accent.AddBox([3]float64{nx, ny, 0}, [3]float64{ringThick * 0.55, r * 0.11, ringDepth * 1.16}, 0, 0, ang)
	}

	if cfg.active {
		// Octagonal holographic energy membrane.
		vortex.addVortexDiscXY([3]float64{0, centerY, 0}, r*1.01, r*1.01, 8, 4)
	}
}

// --- Style 5: Telepad ---
// Low circular floor teleporter pad with stepped bevel ramp, 4 vertical emitter
// prongs around the rim, and glowing circular teleport disc + vertical beam collar.
func mprtBuildTelepad(cfg mprtNormalizedOpts, _ *mprtRNG, frame, accent, vortex *mprtBuilder) {
	r := cfg.radius
	padSegs := 32
	padH := r * 0.20

	// Stepped bevel ramp or clean beveled base cylinder.
	if cfg.steps {
		step1H := padH * 0.36
		step2H := padH * 0.34
		step3H := padH * 0.30
		frame.AddCylinder([3]float64{0, 0, 0}, r*1.52, r*1.42, step1H, padSegs, true, true)
		frame.AddCylinder([3]float64{0, step1H, 0}, r*1.36, r*1.26, step2H, padSegs, true, true)
		frame.AddCylinder([3]float64{0, step1H + step2H, 0}, r*1.18, r*1.08, step3H, padSegs, true, true)
	} else {
		frame.AddCylinder([3]float64{0, 0, 0}, r*1.24, r*1.10, padH, padSegs, true, true)
	}

	// Inner raised metallic collar ring.
	accent.AddCylinder([3]float64{0, padH, 0}, r*1.06, r*1.02, padH*0.18, padSegs, false, true)

	// 4 vertical emitter prongs around the rim.
	prongCount := 4
	prongOrbit := r * 1.14
	prongH := r * 0.72
	for i := 0; i < prongCount; i++ {
		ang := math.Pi*0.25 + float64(i)*2.0*math.Pi/float64(prongCount)
		px := math.Cos(ang) * prongOrbit
		pz := math.Sin(ang) * prongOrbit
		// Structural emitter pylon.
		frame.AddTaperedBox([3]float64{px, padH + prongH*0.5, pz}, [2]float64{r * 0.22, r * 0.16}, [2]float64{r * 0.12, r * 0.10}, prongH, -ang, 0, 0)
		// Glowing emitter head angled slightly inward.
		accent.AddTaperedBox([3]float64{math.Cos(ang) * (prongOrbit - r*0.04), padH + prongH + r*0.08, math.Sin(ang) * (prongOrbit - r*0.04)}, [2]float64{r * 0.14, r * 0.12}, [2]float64{r * 0.08, r * 0.08}, r*0.18, -ang, 0, 0)
	}

	// Radial chevron emitter pads around the pad bevel.
	chevronOrbit := r * 1.24
	for i := 0; i < cfg.chevrons; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.chevrons)
		cx := math.Cos(ang) * chevronOrbit
		cz := math.Sin(ang) * chevronOrbit
		accent.AddBox([3]float64{cx, padH * 0.72, cz}, [3]float64{r * 0.18, padH * 0.22, r * 0.10}, -ang, 0, 0)
	}

	if cfg.active {
		// Horizontal glowing circular teleport disc.
		vortex.addVortexDiscXZ([3]float64{0, padH + padH*0.20, 0}, r*0.98, 36, 4)
		// Vertical glowing energy beam collar around the disc rim.
		vortex.addOpenCylinder([3]float64{0, padH + padH*0.20, 0}, r*0.96, r*0.92, r*1.35, 32)
	}
}

// mprtAddSteppedDais builds a wide grounded stepped entrance dais with front
// and back stair treads and side accent trim.
func mprtAddSteppedDais(frame, accent *mprtBuilder, halfW, halfD, totalH float64, tiers int) {
	if tiers < 1 {
		tiers = 1
	}
	tierH := totalH / float64(tiers)
	for i := 0; i < tiers; i++ {
		shrink := float64(i) * 0.14
		w := halfW * 2.0 * (1.0 - shrink*0.55)
		d := halfD * 2.0 * (1.0 - shrink)
		yMid := (float64(i) + 0.5) * tierH
		frame.AddTaperedBox([3]float64{0, yMid, 0}, [2]float64{w, d}, [2]float64{w * 0.98, d * 0.98}, tierH, 0, 0, 0)
	}
	// Threshold accent trim strip along the top platform.
	accent.AddBox([3]float64{0, totalH + tierH*0.04, 0}, [3]float64{halfW * 1.15, tierH * 0.08, halfD * 0.35}, 0, 0, 0)
}

// --- Geometry Builder ---

type mprtBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mprtBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := mprtSub3(p1, p0)
	e2 := mprtSub3(p2, p0)
	n := mprtNormalize3(mprtCross3(e1, e2))
	base := uint32(len(b.pos))
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mprtBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mprtSub3(p1, p0)
	e2 := mprtSub3(p2, p0)
	n := mprtNormalize3(mprtCross3(e1, e2))
	base := uint32(len(b.pos))
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mprtBuilder) AddBox(center, size [3]float64, yaw, pitch, roll float64) {
	b.AddTaperedBox(center, [2]float64{size[0], size[2]}, [2]float64{size[0], size[2]}, size[1], yaw, pitch, roll)
}

func (b *mprtBuilder) AddTaperedBox(center [3]float64, botSize, topSize [2]float64, height float64, yaw, pitch, roll float64) {
	bx, bz := botSize[0]*0.5, botSize[1]*0.5
	tx, tz := topSize[0]*0.5, topSize[1]*0.5
	hy := height * 0.5

	corners := [8][3]float64{
		{-bx, -hy, -bz}, // 0: bottom back-left
		{+bx, -hy, -bz}, // 1: bottom back-right
		{+bx, -hy, +bz}, // 2: bottom front-right
		{-bx, -hy, +bz}, // 3: bottom front-left
		{-tx, +hy, -tz}, // 4: top back-left
		{+tx, +hy, -tz}, // 5: top back-right
		{+tx, +hy, +tz}, // 6: top front-right
		{-tx, +hy, +tz}, // 7: top front-left
	}
	for i := range corners {
		corners[i] = mprtAdd3(center, mprtRotateEuler(corners[i], yaw, pitch, roll))
	}

	// Outward CCW faces.
	faces := [6][4]int{
		{3, 2, 6, 7}, // +Z front
		{1, 0, 4, 5}, // -Z back
		{2, 1, 5, 6}, // +X right
		{0, 3, 7, 4}, // -X left
		{7, 6, 5, 4}, // +Y top
		{0, 1, 2, 3}, // -Y bottom
	}
	for _, f := range faces {
		b.AddQuad(
			corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]],
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
	}
}

// addRingArc builds a swept ring arc in the XY plane around center with outward normals.
func (b *mprtBuilder) addRingArc(center [3]float64, innerR, outerR, halfD, a0, a1 float64, segs int, capEnds bool) {
	if segs < 1 {
		segs = 1
	}
	pt := func(r, ang, z float64) [3]float64 {
		return [3]float64{
			center[0] + math.Cos(ang)*r,
			center[1] + math.Sin(ang)*r,
			center[2] + z,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		t0 := a0 + u0*(a1-a0)
		t1 := a0 + u1*(a1-a0)

		fi0 := pt(innerR, t0, +halfD)
		fi1 := pt(innerR, t1, +halfD)
		fo0 := pt(outerR, t0, +halfD)
		fo1 := pt(outerR, t1, +halfD)

		bi0 := pt(innerR, t0, -halfD)
		bi1 := pt(innerR, t1, -halfD)
		bo0 := pt(outerR, t0, -halfD)
		bo1 := pt(outerR, t1, -halfD)

		// Front (+Z) face: CCW viewed from +Z.
		b.AddQuad(fi0, fo0, fo1, fi1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back (-Z) face: CCW viewed from -Z.
		b.AddQuad(bo0, bi0, bi1, bo1, [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		// Outer perimeter face: outward radial normal.
		b.AddQuad(bo0, bo1, fo1, fo0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Inner opening face: inward radial normal (facing center).
		b.AddQuad(fi0, fi1, bi1, bi0, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0}, [2]float64{u0, 0})

		if capEnds && i == 0 {
			b.AddQuad(bi0, bo0, fo0, fi0, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		}
		if capEnds && i == segs-1 {
			b.AddQuad(bo1, bi1, fi1, fo1, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		}
	}
}

// addCylinder builds a vertical frustum/cylinder grounded at baseCenter with outward normals.
func (b *mprtBuilder) AddCylinder(baseCenter [3]float64, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	y0 := baseCenter[1]
	y1 := baseCenter[1] + height
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{baseCenter[0] + c0*rBot, y0, baseCenter[2] + s0*rBot}
		pb1 := [3]float64{baseCenter[0] + c1*rBot, y0, baseCenter[2] + s1*rBot}
		pt0 := [3]float64{baseCenter[0] + c0*rTop, y1, baseCenter[2] + s0*rTop}
		pt1 := [3]float64{baseCenter[0] + c1*rTop, y1, baseCenter[2] + s1*rTop}

		// Side quad: CCW from outside (remember XZ angle goes +X -> +Z, which is CW from +Y, so pb1->pb0->pt0->pt1 is outward!).
		b.AddQuad(pb1, pb0, pt0, pt1, [2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})

		if capTop {
			topC := [3]float64{baseCenter[0], y1, baseCenter[2]}
			b.AddTri(topC, pt1, pt0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if capBot {
			botC := [3]float64{baseCenter[0], y0, baseCenter[2]}
			b.AddTri(botC, pb0, pb1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// addOpenCylinder builds a vertical open cylinder sleeve (e.g. teleporter beam collar) with [0,1]^2 UVs.
func (b *mprtBuilder) addOpenCylinder(baseCenter [3]float64, rBot, rTop, height float64, segs int) {
	b.AddCylinder(baseCenter, rBot, rTop, height, segs, false, false)
}

// addCrystal builds a double-terminated faceted crystal prism.
func (b *mprtBuilder) AddCrystal(center [3]float64, radius, height float64, sides int, yaw, pitch, roll float64) {
	if sides < 4 {
		sides = 4
	}
	halfH := height * 0.5
	shaftH := height * 0.24
	xf := func(p [3]float64) [3]float64 {
		return mprtAdd3(center, mprtRotateEuler(p, yaw, pitch, roll))
	}

	topTip := xf([3]float64{0, halfH, 0})
	botTip := xf([3]float64{0, -halfH, 0})

	for i := 0; i < sides; i++ {
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi

		c0, s0 := math.Cos(a0)*radius, math.Sin(a0)*radius
		c1, s1 := math.Cos(a1)*radius, math.Sin(a1)*radius

		pb0 := xf([3]float64{c0, -shaftH, s0})
		pb1 := xf([3]float64{c1, -shaftH, s1})
		pt0 := xf([3]float64{c0, +shaftH, s0})
		pt1 := xf([3]float64{c1, +shaftH, s1})

		// Shaft face.
		b.AddQuad(pb1, pb0, pt0, pt1, [2]float64{u1, 0.25}, [2]float64{u0, 0.25}, [2]float64{u0, 0.75}, [2]float64{u1, 0.75})
		// Upper pyramid facet.
		b.AddTri(pt1, pt0, topTip, [2]float64{u1, 0.75}, [2]float64{u0, 0.75}, [2]float64{0.5 * (u0 + u1), 1.0})
		// Lower pyramid facet.
		b.AddTri(pb0, pb1, botTip, [2]float64{u0, 0.25}, [2]float64{u1, 0.25}, [2]float64{0.5 * (u0 + u1), 0.0})
	}
}

// addVortexDiscXY builds a vertical concentric vortex membrane in the XY plane
// with clean [0, 1]^2 UVs centered at (0.5, 0.5) for shader swirl animation.
func (b *mprtBuilder) addVortexDiscXY(center [3]float64, rx, ry float64, radialSegs, ringSegs int) {
	if radialSegs < 6 {
		radialSegs = 6
	}
	if ringSegs < 1 {
		ringSegs = 1
	}

	base := uint32(len(b.pos))
	// Center vertex.
	b.pos = append(b.pos, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 0, Z: 1})
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})

	for ring := 1; ring <= ringSegs; ring++ {
		frac := float64(ring) / float64(ringSegs)
		for s := 0; s < radialSegs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := center[0] + ca*rx*frac
			py := center[1] + sa*ry*frac
			b.pos = append(b.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(center[2])})
			b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 0, Z: 1})
			b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*frac*ca), Y: float32(0.5 + 0.5*frac*sa)})
		}
	}

	// Inner fan.
	for s := 0; s < radialSegs; s++ {
		sNext := (s + 1) % radialSegs
		b.idx = append(b.idx, base, base+1+uint32(s), base+1+uint32(sNext))
	}
	// Outer rings.
	for ring := 1; ring < ringSegs; ring++ {
		r0 := base + 1 + uint32((ring-1)*radialSegs)
		r1 := base + 1 + uint32(ring*radialSegs)
		for s := 0; s < radialSegs; s++ {
			sNext := (s + 1) % radialSegs
			i00 := r0 + uint32(s)
			i01 := r0 + uint32(sNext)
			i10 := r1 + uint32(s)
			i11 := r1 + uint32(sNext)
			b.idx = append(b.idx, i00, i10, i11, i00, i11, i01)
		}
	}
}

// addVortexDiscXZ builds a horizontal concentric vortex disc in the XZ plane
// facing +Y with clean [0, 1]^2 UVs centered at (0.5, 0.5).
func (b *mprtBuilder) addVortexDiscXZ(center [3]float64, radius float64, radialSegs, ringSegs int) {
	if radialSegs < 6 {
		radialSegs = 6
	}
	if ringSegs < 1 {
		ringSegs = 1
	}

	base := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})

	for ring := 1; ring <= ringSegs; ring++ {
		frac := float64(ring) / float64(ringSegs)
		for s := 0; s < radialSegs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := center[0] + ca*radius*frac
			pz := center[2] + sa*radius*frac
			b.pos = append(b.pos, math3d.Vec3{X: float32(px), Y: float32(center[1]), Z: float32(pz)})
			b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*frac*ca), Y: float32(0.5 + 0.5*frac*sa)})
		}
	}

	for s := 0; s < radialSegs; s++ {
		sNext := (s + 1) % radialSegs
		b.idx = append(b.idx, base, base+1+uint32(sNext), base+1+uint32(s))
	}
	for ring := 1; ring < ringSegs; ring++ {
		r0 := base + 1 + uint32((ring-1)*radialSegs)
		r1 := base + 1 + uint32(ring*radialSegs)
		for s := 0; s < radialSegs; s++ {
			sNext := (s + 1) % radialSegs
			i00 := r0 + uint32(s)
			i01 := r0 + uint32(sNext)
			i10 := r1 + uint32(s)
			i11 := r1 + uint32(sNext)
			b.idx = append(b.idx, i00, i01, i11, i00, i11, i10)
		}
	}
}

// addVortexCurtainXY builds a subdivided vertical energy curtain in the XY plane
// with clean [0, 1]^2 UVs.
func (b *mprtBuilder) addVortexCurtainXY(center [3]float64, width, height float64, segsX, segsY int) {
	if segsX < 1 {
		segsX = 1
	}
	if segsY < 1 {
		segsY = 1
	}
	base := uint32(len(b.pos))
	for iy := 0; iy <= segsY; iy++ {
		v := float64(iy) / float64(segsY)
		py := center[1] + (v-0.5)*height
		for ix := 0; ix <= segsX; ix++ {
			u := float64(ix) / float64(segsX)
			px := center[0] + (u-0.5)*width
			b.pos = append(b.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(center[2])})
			b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 0, Z: 1})
			b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segsX + 1)
	for iy := 0; iy < segsY; iy++ {
		for ix := 0; ix < segsX; ix++ {
			i00 := base + uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			b.idx = append(b.idx, i00, i10, i11, i00, i11, i01)
		}
	}
}

// --- Math, RNG, Color & I/O Helpers ---

type mprtRNG struct {
	state uint64
}

func mprtNewRNG(seed int64) *mprtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprtRNG{state: s}
}

func (r *mprtRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprtRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mprtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mprtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mprtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mprtNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mprtEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// mprtRotateEuler applies roll (Z), then pitch (X), then yaw (Y).
func mprtRotateEuler(p [3]float64, yaw, pitch, roll float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if roll != 0 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		x, y = x*cr-y*sr, x*sr+y*cr
	}
	if pitch != 0 {
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		y, z = y*cp-z*sp, y*sp+z*cp
	}
	if yaw != 0 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	return [3]float64{x, y, z}
}

func mprtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mprtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mprtCleanZero(v[0]), mprtCleanZero(v[1]), mprtCleanZero(v[2])}
}

func mprtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mprtParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mprtSRGBToLinear(float64(r) / 255.0),
		mprtSRGBToLinear(float64(g) / 255.0),
		mprtSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mprtSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mprtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshportal-*.tmp")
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
