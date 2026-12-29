package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtaxDefaultPreset   = "nyc"
	mtaxDefaultSegments = 18
	mtaxDefaultSeed     = int64(1)

	mtaxMinSegments = 8
	mtaxMaxSegments = 48
)

// MeshTaxiOptions configures BuildMeshTaxi and WriteMeshTaxiGLB.
type MeshTaxiOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	WheelRadius float64
	RoofSign    bool
	Checkered   bool
	Segments    int
	Seed        int64
	PaintColor  string
	TrimColor   string
	ChromeColor string
	TireColor   string
	LightColor  string
}

// DefaultMeshTaxiOptions returns the default procedural urban taxi generator options.
// Zero values for Length, Width, Height, WheelRadius, and colors resolve to each preset's authentic defaults.
func DefaultMeshTaxiOptions() MeshTaxiOptions {
	return MeshTaxiOptions{
		Preset:    mtaxDefaultPreset,
		RoofSign:  true,
		Checkered: true,
		Segments:  mtaxDefaultSegments,
		Seed:      mtaxDefaultSeed,
	}
}

// MeshTaxiReport summarizes a BuildMeshTaxi or WriteMeshTaxiGLB run.
type MeshTaxiReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	RoofSign    bool       `json:"roofSign"`
	Checkered   bool       `json:"checkered"`
	Segments    int        `json:"segments"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtaxPresetSpec struct {
	length         float64
	width          float64
	height         float64
	wheelRadius    float64
	paintHex       string
	trimHex        string
	chromeHex      string
	tireHex        string
	lightHex       string
	glassHex       string
	paintRoughness float32
	paintMetallic  float32
	lightStrength  float32
}

func mtaxSpecForPreset(preset string) mtaxPresetSpec {
	switch preset {
	case "nyc":
		return mtaxPresetSpec{
			length:         4.65,
			width:          1.86,
			height:         1.54,
			wheelRadius:    0.33,
			paintHex:       "#f5b800",
			trimHex:        "#181a1e",
			chromeHex:      "#d6dce2",
			tireHex:        "#1c1d20",
			lightHex:       "#ffe270",
			glassHex:       "#15222e",
			paintRoughness: 0.20,
			paintMetallic:  0.18,
			lightStrength:  2.6,
		}
	case "london":
		return mtaxPresetSpec{
			length:         4.58,
			width:          1.78,
			height:         1.82,
			wheelRadius:    0.34,
			paintHex:       "#14161a",
			trimHex:        "#25282e",
			chromeHex:      "#dde2e8",
			tireHex:        "#191a1d",
			lightHex:       "#ff9e1b",
			glassHex:       "#17232d",
			paintRoughness: 0.16,
			paintMetallic:  0.24,
			lightStrength:  2.8,
		}
	case "tokyo":
		return mtaxPresetSpec{
			length:         4.60,
			width:          1.74,
			height:         1.50,
			wheelRadius:    0.31,
			paintHex:       "#1c7c6c",
			trimHex:        "#1e2329",
			chromeHex:      "#d8dee4",
			tireHex:        "#1a1b1f",
			lightHex:       "#ffcf48",
			glassHex:       "#162632",
			paintRoughness: 0.22,
			paintMetallic:  0.20,
			lightStrength:  2.6,
		}
	case "tuktuk":
		return mtaxPresetSpec{
			length:         2.68,
			width:          1.34,
			height:         1.76,
			wheelRadius:    0.24,
			paintHex:       "#0d74b8",
			trimHex:        "#e8b414",
			chromeHex:      "#cfd6dc",
			tireHex:        "#1b1c1f",
			lightHex:       "#ffe066",
			glassHex:       "#1c2d3a",
			paintRoughness: 0.28,
			paintMetallic:  0.16,
			lightStrength:  2.4,
		}
	case "hovercab":
		return mtaxPresetSpec{
			length:         4.82,
			width:          2.08,
			height:         1.50,
			wheelRadius:    0.30,
			paintHex:       "#f2b400",
			trimHex:        "#1b1f26",
			chromeHex:      "#9ea8b5",
			tireHex:        "#232830",
			lightHex:       "#22e8ff",
			glassHex:       "#0e1c28",
			paintRoughness: 0.24,
			paintMetallic:  0.38,
			lightStrength:  3.2,
		}
	default:
		return mtaxSpecForPreset(mtaxDefaultPreset)
	}
}

type mtaxNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	roofSign    bool
	checkered   bool
	segments    int
	seed        int64
	paintColor  [3]float64
	trimColor   [3]float64
	chromeColor [3]float64
	tireColor   [3]float64
	lightColor  [3]float64
	glassColor  [3]float64
	spec        mtaxPresetSpec
}

func mtaxNormalizeOptions(opts MeshTaxiOptions) (mtaxNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtaxDefaultPreset
	}
	switch preset {
	case "nyc", "london", "tokyo", "tuktuk", "hovercab":
	default:
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: unsupported preset %q (want nyc, london, tokyo, tuktuk, or hovercab)", opts.Preset)
	}

	spec := mtaxSpecForPreset(preset)

	length := opts.Length
	if length == 0 {
		length = spec.length
	}
	if !mtaxIsFinite(length) || length <= 0 {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: length must be finite and > 0, got %v", opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = spec.width
	}
	if !mtaxIsFinite(width) || width <= 0 {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: width must be finite and > 0, got %v", opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = spec.height
	}
	if !mtaxIsFinite(height) || height <= 0 {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: height must be finite and > 0, got %v", opts.Height)
	}

	wheelRadius := opts.WheelRadius
	if wheelRadius == 0 {
		wheelRadius = spec.wheelRadius
	}
	if !mtaxIsFinite(wheelRadius) || wheelRadius <= 0 {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if wheelRadius >= height*0.55 {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: wheel-radius (%v) must be smaller than 0.55*height (%v)", wheelRadius, height*0.55)
	}

	segs := opts.Segments
	if segs == 0 {
		segs = mtaxDefaultSegments
	}
	if segs < mtaxMinSegments || segs > mtaxMaxSegments {
		return mtaxNormalizedOpts{}, fmt.Errorf("gen mesh taxi: segments must be in [%d, %d], got %d", mtaxMinSegments, mtaxMaxSegments, opts.Segments)
	}

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		v := strings.TrimSpace(raw)
		if v == "" {
			v = fallback
		}
		rgb, err := mtaxParseHexRGBLinear(v)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	paintCol, err := parseColor(opts.PaintColor, spec.paintHex, "paint-color")
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}
	trimCol, err := parseColor(opts.TrimColor, spec.trimHex, "trim-color")
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}
	chromeCol, err := parseColor(opts.ChromeColor, spec.chromeHex, "chrome-color")
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}
	tireCol, err := parseColor(opts.TireColor, spec.tireHex, "tire-color")
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}
	lightCol, err := parseColor(opts.LightColor, spec.lightHex, "light-color")
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}
	glassCol, err := mtaxParseHexRGBLinear(spec.glassHex)
	if err != nil {
		return mtaxNormalizedOpts{}, err
	}

	return mtaxNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		wheelRadius: wheelRadius,
		roofSign:    opts.RoofSign,
		checkered:   opts.Checkered,
		segments:    segs,
		seed:        opts.Seed,
		paintColor:  paintCol,
		trimColor:   trimCol,
		chromeColor: chromeCol,
		tireColor:   tireCol,
		lightColor:  lightCol,
		glassColor:  glassCol,
		spec:        spec,
	}, nil
}

type mtaxBuckets struct {
	paint     *mtaxSubmesh
	trim      *mtaxSubmesh
	white     *mtaxSubmesh
	chrome    *mtaxSubmesh
	tire      *mtaxSubmesh
	glass     *mtaxSubmesh
	signLight *mtaxSubmesh
	headlight *mtaxSubmesh
	taillight *mtaxSubmesh
}

func mtaxNewBuckets() *mtaxBuckets {
	return &mtaxBuckets{
		paint:     &mtaxSubmesh{},
		trim:      &mtaxSubmesh{},
		white:     &mtaxSubmesh{},
		chrome:    &mtaxSubmesh{},
		tire:      &mtaxSubmesh{},
		glass:     &mtaxSubmesh{},
		signLight: &mtaxSubmesh{},
		headlight: &mtaxSubmesh{},
		taillight: &mtaxSubmesh{},
	}
}

// BuildMeshTaxi constructs a deterministic procedural multi-material urban taxi model.
func BuildMeshTaxi(opts MeshTaxiOptions) (*scenemodel.Built, MeshTaxiReport, error) {
	cfg, err := mtaxNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTaxiReport{}, err
	}

	b := mtaxNewBuckets()
	rng := mtaxNewRNG(cfg.seed)

	switch cfg.preset {
	case "nyc":
		mtaxBuildNYC(cfg, rng, b)
	case "london":
		mtaxBuildLondon(cfg, rng, b)
	case "tokyo":
		mtaxBuildTokyo(cfg, rng, b)
	case "tuktuk":
		mtaxBuildTukTuk(cfg, rng, b)
	case "hovercab":
		mtaxBuildHoverCab(cfg, rng, b)
	}

	// Ground the assembled taxi cleanly at Y = 0.
	all := []*mtaxSubmesh{b.paint, b.trim, b.white, b.chrome, b.tire, b.glass, b.signLight, b.headlight, b.taillight}
	minY := math.Inf(1)
	for _, m := range all {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshTaxiReport{}, fmt.Errorf("gen mesh taxi: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	type mtaxSlot struct {
		mesh *mtaxSubmesh
		mat  scenemodel.Material
	}

	headCol := math3d.Vec3{X: 1.0, Y: 0.94, Z: 0.80}
	tailCol := math3d.Vec3{X: 0.95, Y: 0.08, Z: 0.05}

	slots := []mtaxSlot{
		{
			mesh: b.paint,
			mat: scenemodel.Material{
				Name: "taxi_paint",
				BaseColor: math3d.Vec4{
					X: float32(cfg.paintColor[0]),
					Y: float32(cfg.paintColor[1]),
					Z: float32(cfg.paintColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.paintRoughness,
				Metallic:  cfg.spec.paintMetallic,
			},
		},
		{
			mesh: b.trim,
			mat: scenemodel.Material{
				Name: "taxi_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: 0.52,
				Metallic:  0.14,
			},
		},
		{
			mesh: b.white,
			mat: scenemodel.Material{
				Name:      "taxi_check_white",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.90, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.chrome,
			mat: scenemodel.Material{
				Name: "taxi_chrome",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chromeColor[0]),
					Y: float32(cfg.chromeColor[1]),
					Z: float32(cfg.chromeColor[2]),
					W: 1.0,
				},
				Roughness: 0.16,
				Metallic:  0.92,
			},
		},
		{
			mesh: b.tire,
			mat: scenemodel.Material{
				Name: "taxi_tire",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tireColor[0]),
					Y: float32(cfg.tireColor[1]),
					Z: float32(cfg.tireColor[2]),
					W: 1.0,
				},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name: "taxi_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.06,
				Metallic:  0.18,
			},
		},
		{
			mesh: b.signLight,
			mat: scenemodel.Material{
				Name: "taxi_sign_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * cfg.spec.lightStrength,
					Y: float32(cfg.lightColor[1]) * cfg.spec.lightStrength,
					Z: float32(cfg.lightColor[2]) * cfg.spec.lightStrength,
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			mesh: b.headlight,
			mat: scenemodel.Material{
				Name:      "taxi_headlight",
				BaseColor: math3d.Vec4{X: headCol.X, Y: headCol.Y, Z: headCol.Z, W: 1.0},
				Emissive:  math3d.Vec3{X: headCol.X * 2.8, Y: headCol.Y * 2.8, Z: headCol.Z * 2.8},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			mesh: b.taillight,
			mat: scenemodel.Material{
				Name:      "taxi_taillight",
				BaseColor: math3d.Vec4{X: tailCol.X, Y: tailCol.Y, Z: tailCol.Z, W: 1.0},
				Emissive:  math3d.Vec3{X: tailCol.X * 2.4, Y: tailCol.Y * 2.4, Z: tailCol.Z * 2.4},
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 {
			continue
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
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("taxi")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTaxiReport{}, fmt.Errorf("gen mesh taxi: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"taxi": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "taxi",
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

	rep := MeshTaxiReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		RoofSign:    cfg.roofSign,
		Checkered:   cfg.checkered,
		Segments:    cfg.segments,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mtaxCleanVec3(bMin),
		BoundsMax:   mtaxCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTaxiGLB generates a procedural urban taxi and writes it atomically to outPath.
func WriteMeshTaxiGLB(outPath string, opts MeshTaxiOptions) (MeshTaxiReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTaxiReport{}, errors.New("gen mesh taxi: output path is required")
	}

	built, rep, err := BuildMeshTaxi(opts)
	if err != nil {
		return MeshTaxiReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTaxiReport{}, fmt.Errorf("gen mesh taxi: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTaxiReport{}, fmt.Errorf("gen mesh taxi: mkdir: %w", err)
	}
	if err := mtaxWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTaxiReport{}, fmt.Errorf("gen mesh taxi: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mtaxBuildNYC constructs a classic New York glossy yellow checkered cab sedan
// with chrome grille & bumpers, black-and-white checkered beltline, alloy wheels,
// side mirrors, headlights, taillights, and glowing rooftop TAXI lightbox.
func mtaxBuildNYC(cfg mtaxNormalizedOpts, rng *mtaxRNG, b *mtaxBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hw := W * 0.5
	hl := L * 0.5
	wr := cfg.wheelRadius
	wheelW := math.Min(W*0.135, wr*0.72)

	clearance := wr * 0.54
	beltY := clearance + (H-clearance)*0.48
	hoodY := beltY - 0.04*H
	trunkY := beltY - 0.02*H
	roofY := H
	if cfg.roofSign {
		roofY = H - 0.13*H
	}

	// Underbody chassis pan & wheel well dark backing.
	mtaxAddBox(b.trim, 0, clearance+0.04, 0, W*0.84, 0.08, L*0.86)

	// Main lower body sill to beltline (three-box American sedan silhouette).
	mtaxAddTaperedBox(b.paint,
		clearance, beltY,
		-hl*0.95, hl*0.96, -hw*0.97, hw*0.97,
		-hl*0.93, hl*0.94, -hw*0.94, hw*0.94,
	)

	// Sculpted front hood with subtle central power bulge.
	mtaxAddTaperedBox(b.paint,
		hoodY, beltY+0.025*H,
		hl*0.26, hl*0.93, -hw*0.90, hw*0.90,
		hl*0.28, hl*0.89, -hw*0.82, hw*0.82,
	)

	// Rear trunk deck.
	mtaxAddTaperedBox(b.paint,
		trunkY, beltY+0.015*H,
		-hl*0.93, -hl*0.44, -hw*0.90, hw*0.90,
		-hl*0.90, -hl*0.46, -hw*0.84, hw*0.84,
	)

	// Cabin greenhouse (windshield, side windows, rear window) with painted pillars & roof.
	cabZ0, cabZ1 := -hl*0.48, hl*0.30
	roofZ0, roofZ1 := -hl*0.34, hl*0.14
	cabHW := hw * 0.86
	roofHW := hw * 0.72

	// Inner dark tinted glass core.
	mtaxAddTaperedBox(b.glass,
		beltY-0.01, roofY-0.035*H,
		cabZ0, cabZ1, -cabHW, cabHW,
		roofZ0, roofZ1, -roofHW, roofHW,
	)

	// Painted roof cap.
	mtaxAddTaperedBox(b.paint,
		roofY-0.045*H, roofY,
		roofZ0-0.02, roofZ1+0.02, -roofHW-0.015, roofHW+0.015,
		roofZ0+0.04, roofZ1-0.04, -roofHW*0.94, roofHW*0.94,
	)

	// A, B, and C pillars framing the cabin glass.
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, cabZ1-0.02, roofZ1, cabHW*0.98, roofHW*0.98, 0.042, 0.055)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, -hl*0.09, -hl*0.09, cabHW*0.99, roofHW*0.99, 0.036, 0.065)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, cabZ0+0.02, roofZ0, cabHW*0.98, roofHW*0.98, 0.045, 0.095)

	// Front & rear chrome bumpers with rubber overriders.
	bumperY := clearance + 0.13*H
	mtaxAddBox(b.chrome, 0, bumperY, hl*0.98, W*0.96, 0.11*H, 0.09*L*0.35)
	mtaxAddBox(b.chrome, 0, bumperY, -hl*0.98, W*0.96, 0.11*H, 0.09*L*0.35)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.trim, s*hw*0.42, bumperY+0.01, hl*1.005, 0.065, 0.13*H, 0.05)
		mtaxAddBox(b.trim, s*hw*0.42, bumperY+0.01, -hl*1.005, 0.065, 0.13*H, 0.05)
	}

	// Front chrome grille surround + horizontal slats.
	grilleY := clearance + 0.28*H
	grilleW := W * 0.44
	grilleH := 0.17 * H
	mtaxAddBox(b.trim, 0, grilleY, hl*0.958, grilleW, grilleH, 0.03)
	mtaxAddBox(b.chrome, 0, grilleY+grilleH*0.5, hl*0.968, grilleW+0.04, 0.024, 0.03)
	mtaxAddBox(b.chrome, 0, grilleY-grilleH*0.5, hl*0.968, grilleW+0.04, 0.024, 0.03)
	for i := 0; i < 4; i++ {
		sy := grilleY - grilleH*0.32 + float64(i)*grilleH*0.21
		mtaxAddBox(b.chrome, 0, sy, hl*0.972, grilleW*0.96, 0.014, 0.02)
	}

	// Front headlights & amber corner markers + rear taillights.
	for _, s := range []float64{-1, 1} {
		// Headlight housing + glowing lens.
		mtaxAddBox(b.chrome, s*hw*0.72, grilleY+0.01, hl*0.955, W*0.18, 0.12*H, 0.035)
		mtaxAddBox(b.headlight, s*hw*0.72, grilleY+0.01, hl*0.968, W*0.15, 0.095*H, 0.024)
		// Taillight cluster.
		mtaxAddBox(b.chrome, s*hw*0.73, grilleY+0.03, -hl*0.952, W*0.19, 0.12*H, 0.035)
		mtaxAddBox(b.taillight, s*hw*0.73, grilleY+0.03, -hl*0.965, W*0.16, 0.095*H, 0.024)
	}

	// License plates front & rear.
	mtaxAddBox(b.white, 0, bumperY+0.02, hl*1.008, 0.30, 0.14, 0.014)
	mtaxAddBox(b.white, 0, grilleY-0.02, -hl*0.965, 0.30, 0.14, 0.014)

	// Side mirrors & door handles.
	mirrorTilt := (rng.Float64() - 0.5) * 0.04
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.trim, s*(hw*0.97+0.04), beltY+0.04, hl*0.18, 0.08, 0.026, 0.045)
		mtaxAddBox(b.paint, s*(hw*0.97+0.10), beltY+0.06+mirrorTilt, hl*0.17, 0.11, 0.075, 0.065)
		mtaxAddBox(b.chrome, s*(hw*0.97+0.10), beltY+0.06+mirrorTilt, hl*0.138, 0.095, 0.06, 0.012)
		// Front & rear chrome door handles.
		mtaxAddBox(b.chrome, s*hw*0.958, beltY-0.08, hl*0.02, 0.024, 0.022, 0.11)
		mtaxAddBox(b.chrome, s*hw*0.958, beltY-0.08, -hl*0.30, 0.024, 0.022, 0.11)
	}

	// Iconic NYC black-and-white checkered beltline trim on both sides.
	if cfg.checkered {
		checkY0 := beltY - 0.13*H
		checkY1 := beltY - 0.045*H
		for _, s := range []float64{-1, 1} {
			mtaxAddCheckeredBand(b.trim, b.white, s*hw*0.962, checkY0, checkY1, -hl*0.84, hl*0.84, 2, 22, 0.014, s > 0)
		}
	}

	// Four alloy wheels with rubber tires and wheel arch flares.
	wheelZs := []float64{hl * 0.58, -hl * 0.58}
	wheelX := hw - wheelW*0.42
	for _, wz := range wheelZs {
		for _, s := range []float64{-1, 1} {
			spokeRot := rng.Float64() * math.Pi * 2.0 / 5.0
			mtaxAddWheel(b.tire, b.chrome, s*wheelX, wr, wz, wr, wheelW, cfg.segments, spokeRot)
			mtaxAddWheelArch(b.trim, s*(hw*0.965), wr, wz, wr*1.12, 0.045, cfg.segments/2, s > 0)
		}
	}

	// Illuminated rooftop TAXI sign lightbox.
	if cfg.roofSign {
		mtaxAddRoofTaxiSign(b.paint, b.chrome, b.signLight, roofY, -hl*0.08, W*0.34, H-roofY, 0.24, "nyc", cfg.segments)
	}
}

// mtaxBuildLondon constructs an iconic rounded black London FX4/TX4 hackney carriage cab
// with tall upright roofline, vertical chrome radiator grille, amber "FOR HIRE" roof light,
// and round headlamps.
func mtaxBuildLondon(cfg mtaxNormalizedOpts, rng *mtaxRNG, b *mtaxBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hw := W * 0.5
	hl := L * 0.5
	wr := cfg.wheelRadius
	wheelW := math.Min(W*0.135, wr*0.70)

	clearance := wr * 0.58
	beltY := clearance + (H-clearance)*0.44
	roofY := H
	if cfg.roofSign {
		roofY = H - 0.095*H
	}

	// Chassis pan.
	mtaxAddBox(b.trim, 0, clearance+0.04, 0, W*0.84, 0.08, L*0.86)

	// Rounded lower body hull with slight tumblehome and prominent front fenders.
	mtaxAddTaperedBox(b.paint,
		clearance, beltY,
		-hl*0.94, hl*0.92, -hw*0.96, hw*0.96,
		-hl*0.91, hl*0.90, -hw*0.92, hw*0.92,
	)

	// Sculpted rounded London bonnet tapering toward vertical radiator grille.
	mtaxAddTaperedBox(b.paint,
		beltY-0.05*H, beltY+0.045*H,
		hl*0.26, hl*0.92, -hw*0.64, hw*0.64,
		hl*0.28, hl*0.88, -hw*0.50, hw*0.50,
	)
	// Swept front fender shoulders flanking the bonnet.
	for _, s := range []float64{-1, 1} {
		mtaxAddTaperedBox(b.paint,
			beltY-0.06*H, beltY+0.015*H,
			hl*0.28, hl*0.92, s*hw*0.58, s*hw*0.92,
			hl*0.30, hl*0.86, s*hw*0.60, s*hw*0.86,
		)
	}

	// Tall upright hackney passenger cabin with generous headroom.
	cabZ0, cabZ1 := -hl*0.72, hl*0.32
	roofZ0, roofZ1 := -hl*0.62, hl*0.22
	cabHW := hw * 0.88
	roofHW := hw * 0.78

	mtaxAddTaperedBox(b.glass,
		beltY-0.01, roofY-0.055*H,
		cabZ0, cabZ1, -cabHW, cabHW,
		roofZ0, roofZ1, -roofHW, roofHW,
	)

	// Domed two-stage roof cap for the classic FX4/TX4 curved roofline.
	mtaxAddTaperedBox(b.paint,
		roofY-0.065*H, roofY-0.025*H,
		roofZ0-0.02, roofZ1+0.03, -roofHW-0.02, roofHW+0.02,
		roofZ0+0.03, roofZ1-0.01, -roofHW*0.93, roofHW*0.93,
	)
	mtaxAddTaperedBox(b.paint,
		roofY-0.025*H, roofY,
		roofZ0+0.03, roofZ1-0.01, -roofHW*0.93, roofHW*0.93,
		roofZ0+0.12, roofZ1-0.08, -roofHW*0.76, roofHW*0.76,
	)

	// Thick upright A, B, and wide C pillars.
	mtaxAddPillarPair(b.paint, beltY, roofY-0.05*H, cabZ1-0.02, roofZ1, cabHW*0.99, roofHW*0.99, 0.045, 0.06)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.05*H, -hl*0.12, -hl*0.12, cabHW*0.99, roofHW*0.99, 0.040, 0.07)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.05*H, cabZ0+0.03, roofZ0+0.02, cabHW*0.99, roofHW*0.99, 0.052, 0.14)

	// Tall vertical chrome radiator grille.
	grilleY0 := clearance + 0.14*H
	grilleY1 := beltY + 0.03*H
	grilleCY := 0.5 * (grilleY0 + grilleY1)
	grilleH := grilleY1 - grilleY0
	grilleW := W * 0.30
	mtaxAddBox(b.trim, 0, grilleCY, hl*0.922, grilleW, grilleH, 0.04)
	// Outer chrome bezel.
	mtaxAddBox(b.chrome, 0, grilleY1, hl*0.938, grilleW+0.05, 0.032, 0.04)
	mtaxAddBox(b.chrome, 0, grilleY0, hl*0.938, grilleW+0.05, 0.032, 0.04)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.chrome, s*(grilleW*0.5+0.015), grilleCY, hl*0.938, 0.03, grilleH+0.03, 0.04)
	}
	// Vertical chrome slats.
	for i := -3; i <= 3; i++ {
		sx := float64(i) * grilleW * 0.13
		mtaxAddBox(b.chrome, sx, grilleCY, hl*0.942, 0.014, grilleH*0.94, 0.022)
	}

	// Iconic round headlamps with chrome bezels.
	lampY := clearance + 0.31*H
	lampR := 0.088 * W
	for _, s := range []float64{-1, 1} {
		lx := s * hw * 0.72
		mtaxAddCylinder(b.chrome, mtaxVec3{lx, lampY, hl * 0.88}, mtaxVec3{lx, lampY, hl * 0.945}, lampR*1.12, lampR*1.08, cfg.segments, 0, false, true, true)
		mtaxAddCylinder(b.headlight, mtaxVec3{lx, lampY, hl * 0.935}, mtaxVec3{lx, lampY, hl * 0.958}, lampR*0.92, lampR*0.86, cfg.segments, 0, false, false, true)
		// Vertical rear taillight columns.
		mtaxAddBox(b.chrome, s*hw*0.78, clearance+0.30*H, -hl*0.935, 0.085, 0.24*H, 0.035)
		mtaxAddBox(b.taillight, s*hw*0.78, clearance+0.30*H, -hl*0.948, 0.062, 0.21*H, 0.025)
	}

	// Chrome bumpers.
	bumperY := clearance + 0.10*H
	mtaxAddBox(b.chrome, 0, bumperY, hl*0.965, W*0.94, 0.085*H, 0.085)
	mtaxAddBox(b.chrome, 0, bumperY, -hl*0.965, W*0.94, 0.085*H, 0.085)

	// Chrome waist molding (or checkered accent when enabled).
	for _, s := range []float64{-1, 1} {
		if cfg.checkered {
			mtaxAddBox(b.chrome, s*hw*0.945, beltY-0.06*H, -hl*0.04, 0.022, 0.026, L*0.82)
		}
		// Side mirrors & handles.
		mtaxAddBox(b.chrome, s*(hw*0.95+0.07), beltY+0.06, hl*0.22, 0.10, 0.09, 0.06)
		mtaxAddBox(b.chrome, s*hw*0.948, beltY-0.09, hl*0.04, 0.024, 0.022, 0.10)
		mtaxAddBox(b.chrome, s*hw*0.948, beltY-0.09, -hl*0.32, 0.024, 0.022, 0.10)
	}

	// Four classic wheels with chrome hubcaps.
	wheelZs := []float64{hl * 0.57, -hl * 0.56}
	wheelX := hw - wheelW*0.42
	for _, wz := range wheelZs {
		for _, s := range []float64{-1, 1} {
			mtaxAddWheel(b.tire, b.chrome, s*wheelX, wr, wz, wr, wheelW, cfg.segments, rng.Float64()*math.Pi)
			mtaxAddWheelArch(b.paint, s*hw*0.955, wr, wz, wr*1.12, 0.045, cfg.segments/2, s > 0)
		}
	}

	// Amber "FOR HIRE" roof light above the windshield brow.
	if cfg.roofSign {
		mtaxAddRoofTaxiSign(b.paint, b.chrome, b.signLight, roofY-0.025*H, roofZ1-0.06, W*0.26, H-(roofY-0.025*H), 0.18, "london", cfg.segments)
	}
}

// mtaxBuildTokyo constructs a crisp boxy retro Japanese Crown sedan taxi with
// fender-mounted side mirrors, white lace-trim roofline accent, and glowing roof lantern badge.
func mtaxBuildTokyo(cfg mtaxNormalizedOpts, rng *mtaxRNG, b *mtaxBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hw := W * 0.5
	hl := L * 0.5
	wr := cfg.wheelRadius
	wheelW := math.Min(W*0.13, wr*0.70)

	clearance := wr * 0.52
	beltY := clearance + (H-clearance)*0.49
	roofY := H
	if cfg.roofSign {
		roofY = H - 0.14*H
	}

	// Chassis pan.
	mtaxAddBox(b.trim, 0, clearance+0.04, 0, W*0.84, 0.08, L*0.88)

	// Crisp boxy Japanese 3-box lower hull.
	mtaxAddTaperedBox(b.paint,
		clearance, beltY,
		-hl*0.96, hl*0.96, -hw*0.97, hw*0.97,
		-hl*0.95, hl*0.95, -hw*0.95, hw*0.95,
	)

	// Crisp flat hood & trunk ledges.
	mtaxAddBox(b.paint, 0, beltY+0.012*H, hl*0.60, W*0.90, 0.03*H, L*0.33)
	mtaxAddBox(b.paint, 0, beltY+0.010*H, -hl*0.70, W*0.90, 0.028*H, L*0.24)

	// Crisp boxy greenhouse with upright pillars.
	cabZ0, cabZ1 := -hl*0.48, hl*0.28
	roofZ0, roofZ1 := -hl*0.38, hl*0.17
	cabHW := hw * 0.87
	roofHW := hw * 0.77

	mtaxAddTaperedBox(b.glass,
		beltY-0.01, roofY-0.035*H,
		cabZ0, cabZ1, -cabHW, cabHW,
		roofZ0, roofZ1, -roofHW, roofHW,
	)

	// Crisp flat roof with subtle chrome rain gutters.
	mtaxAddTaperedBox(b.paint,
		roofY-0.042*H, roofY,
		roofZ0-0.02, roofZ1+0.02, -roofHW-0.015, roofHW+0.015,
		roofZ0+0.01, roofZ1-0.01, -roofHW*0.96, roofHW*0.96,
	)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.chrome, s*(roofHW+0.02), roofY-0.038*H, 0.5*(roofZ0+roofZ1), 0.018, 0.018, roofZ1-roofZ0+0.04)
	}

	// White lace-trim roofline & side accent stripe (signature Tokyo taxi detail).
	if cfg.checkered {
		mtaxAddBox(b.white, 0, roofY-0.052*H, 0.5*(roofZ0+roofZ1), (roofHW+0.022)*2, 0.024, roofZ1-roofZ0+0.01)
		for _, s := range []float64{-1, 1} {
			mtaxAddBox(b.white, s*hw*0.962, beltY-0.075*H, -hl*0.02, 0.016, 0.042*H, L*0.88)
			mtaxAddCheckeredBand(b.trim, b.white, s*hw*0.966, beltY-0.125*H, beltY-0.085*H, -hl*0.48, hl*0.28, 1, 12, 0.012, s > 0)
		}
	}

	// Slim crisp A, B, C pillars.
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, cabZ1-0.01, roofZ1, cabHW*0.99, roofHW*0.99, 0.034, 0.048)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, -hl*0.10, -hl*0.10, cabHW*0.99, roofHW*0.99, 0.032, 0.056)
	mtaxAddPillarPair(b.paint, beltY, roofY-0.03*H, cabZ0+0.01, roofZ0, cabHW*0.99, roofHW*0.99, 0.038, 0.085)

	// Signature Tokyo fender-mounted side mirrors on tall chrome stalks.
	mirrorZ := hl * 0.68
	for _, s := range []float64{-1, 1} {
		fx := s * hw * 0.80
		mtaxAddCylinder(b.chrome, mtaxVec3{fx, beltY + 0.01, mirrorZ}, mtaxVec3{fx + s*0.04, beltY + 0.14, mirrorZ - 0.02}, 0.012, 0.010, 8, 0, false, true, true)
		mtaxAddBox(b.chrome, fx+s*0.05, beltY+0.16, mirrorZ-0.03, 0.095, 0.068, 0.045)
		mtaxAddBox(b.trim, fx+s*0.05, beltY+0.16, mirrorZ-0.052, 0.082, 0.055, 0.012)
		// Chrome door handles.
		mtaxAddBox(b.chrome, s*hw*0.96, beltY-0.05, hl*0.02, 0.022, 0.020, 0.10)
		mtaxAddBox(b.chrome, s*hw*0.96, beltY-0.05, -hl*0.28, 0.022, 0.020, 0.10)
	}

	// Boxy chrome grille + rectangular headlights & wide rear taillights.
	grilleY := clearance + 0.27*H
	mtaxAddBox(b.trim, 0, grilleY, hl*0.962, W*0.48, 0.15*H, 0.028)
	mtaxAddBox(b.chrome, 0, grilleY+0.075*H, hl*0.972, W*0.50, 0.020, 0.028)
	mtaxAddBox(b.chrome, 0, grilleY-0.075*H, hl*0.972, W*0.50, 0.020, 0.028)
	for i := -4; i <= 4; i++ {
		mtaxAddBox(b.chrome, float64(i)*W*0.048, grilleY, hl*0.974, 0.012, 0.14*H, 0.02)
	}
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.chrome, s*hw*0.74, grilleY, hl*0.962, W*0.18, 0.13*H, 0.03)
		mtaxAddBox(b.headlight, s*hw*0.74, grilleY, hl*0.974, W*0.155, 0.105*H, 0.02)
		mtaxAddBox(b.chrome, s*hw*0.72, grilleY+0.02, -hl*0.962, W*0.22, 0.12*H, 0.03)
		mtaxAddBox(b.taillight, s*hw*0.72, grilleY+0.02, -hl*0.974, W*0.195, 0.095*H, 0.02)
	}

	// Clean chrome bumpers & Japanese plates.
	bumperY := clearance + 0.10*H
	mtaxAddBox(b.chrome, 0, bumperY, hl*0.985, W*0.96, 0.09*H, 0.075)
	mtaxAddBox(b.chrome, 0, bumperY, -hl*0.985, W*0.96, 0.09*H, 0.075)
	mtaxAddBox(b.white, 0, bumperY+0.01, hl*1.022, 0.28, 0.13, 0.012)
	mtaxAddBox(b.white, 0, grilleY-0.02, -hl*0.975, 0.28, 0.13, 0.012)

	// Four wheels.
	wheelZs := []float64{hl * 0.59, -hl * 0.57}
	wheelX := hw - wheelW*0.42
	for _, wz := range wheelZs {
		for _, s := range []float64{-1, 1} {
			mtaxAddWheel(b.tire, b.chrome, s*wheelX, wr, wz, wr, wheelW, cfg.segments, rng.Float64()*math.Pi)
			mtaxAddWheelArch(b.trim, s*hw*0.962, wr, wz, wr*1.12, 0.04, cfg.segments/2, s > 0)
		}
	}

	// Glowing Tokyo roof lantern badge.
	if cfg.roofSign {
		mtaxAddRoofTaxiSign(b.paint, b.chrome, b.signLight, roofY, -hl*0.04, W*0.24, H-roofY, 0.22, "tokyo", cfg.segments)
	}
}

// mtaxBuildTukTuk constructs a compact 3-wheeled open-sided Southeast Asian auto-rickshaw taxi
// with curved canopy roof, single front wheel fork, handlebar cowl, and rear passenger bench.
func mtaxBuildTukTuk(cfg mtaxNormalizedOpts, rng *mtaxRNG, b *mtaxBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hw := W * 0.5
	hl := L * 0.5
	wr := cfg.wheelRadius
	wheelW := math.Min(W*0.13, wr*0.62)

	floorY := wr * 0.85
	beltY := floorY + (H-floorY)*0.34
	roofY := H
	if cfg.roofSign {
		roofY = H - 0.08*H
	}

	// Flat steel floorboard chassis.
	mtaxAddBox(b.trim, 0, floorY, -hl*0.06, W*0.86, 0.065, L*0.76)

	// Front fairing cowl & dashboard nose.
	mtaxAddTaperedBox(b.paint,
		floorY+0.02, beltY+0.10*H,
		hl*0.28, hl*0.82, -hw*0.58, hw*0.58,
		hl*0.24, hl*0.68, -hw*0.46, hw*0.46,
	)
	// Front windshield frame & tilted glass.
	mtaxAddTaperedBox(b.glass,
		beltY+0.08*H, roofY-0.08*H,
		hl*0.28, hl*0.64, -hw*0.44, hw*0.44,
		hl*0.18, hl*0.46, -hw*0.42, hw*0.42,
	)
	mtaxAddPillarPair(b.chrome, beltY+0.08*H, roofY-0.06*H, hl*0.60, hl*0.44, hw*0.46, hw*0.44, 0.026, 0.028)

	// Handlebar & steering column inside the driver compartment.
	mtaxAddCylinder(b.chrome, mtaxVec3{0, floorY + 0.05, hl * 0.56}, mtaxVec3{0, beltY + 0.14*H, hl * 0.34}, 0.022, 0.020, 10, 0, false, true, true)
	mtaxAddCylinder(b.chrome, mtaxVec3{-hw * 0.34, beltY + 0.14*H, hl * 0.32}, mtaxVec3{hw * 0.34, beltY + 0.14*H, hl * 0.32}, 0.016, 0.016, 10, 0, false, true, true)
	for _, s := range []float64{-1, 1} {
		mtaxAddCylinder(b.tire, mtaxVec3{s * hw * 0.24, beltY + 0.14*H, hl * 0.32}, mtaxVec3{s * hw * 0.36, beltY + 0.14*H, hl * 0.32}, 0.022, 0.022, 10, 0, false, true, true)
	}
	// Driver saddle seat.
	mtaxAddBox(b.trim, 0, floorY+0.26*H, hl*0.08, W*0.32, 0.08, 0.34)
	mtaxAddBox(b.trim, 0, floorY+0.39*H, -hl*0.04, W*0.30, 0.22, 0.07)

	// Rear open-sided passenger tub (rear wall + low side panels).
	mtaxAddBox(b.paint, 0, floorY+0.22*H, -hl*0.82, W*0.92, 0.38*H, 0.12)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.paint, s*hw*0.90, floorY+0.15*H, -hl*0.46, 0.08, 0.24*H, L*0.42)
		// Chrome safety side rails.
		mtaxAddCylinder(b.chrome,
			mtaxVec3{s * hw * 0.88, floorY + 0.34*H, -hl * 0.78},
			mtaxVec3{s * hw * 0.88, floorY + 0.34*H, -hl * 0.14},
			0.016, 0.016, 8, 0, false, true, true)
		// Rear canopy roof struts (open-sided).
		mtaxAddCylinder(b.chrome,
			mtaxVec3{s * hw * 0.88, floorY + 0.32*H, -hl * 0.80},
			mtaxVec3{s * hw * 0.76, roofY - 0.06*H, -hl * 0.74},
			0.020, 0.018, 8, 0, false, true, true)
		mtaxAddCylinder(b.chrome,
			mtaxVec3{s * hw * 0.88, floorY + 0.26*H, -hl * 0.16},
			mtaxVec3{s * hw * 0.78, roofY - 0.06*H, -hl * 0.16},
			0.020, 0.018, 8, 0, false, true, true)
	}

	// Rear passenger upholstered bench seat & backrest.
	mtaxAddBox(b.trim, 0, floorY+0.21*H, -hl*0.56, W*0.78, 0.10, L*0.24)
	mtaxAddBox(b.trim, 0, floorY+0.36*H, -hl*0.72, W*0.78, 0.26*H, 0.10)

	// Curved arched canopy roof (multi-segment arch across X).
	canopyZ0, canopyZ1 := -hl*0.84, hl*0.50
	canopyW := W * 0.86
	archSteps := 6
	for i := 0; i < archSteps; i++ {
		t0 := float64(i)/float64(archSteps)*2.0 - 1.0
		t1 := float64(i+1)/float64(archSteps)*2.0 - 1.0
		x0 := t0 * canopyW * 0.5
		x1 := t1 * canopyW * 0.5
		y0 := roofY - 0.08*H + (1.0-t0*t0)*0.08*H
		y1 := roofY - 0.08*H + (1.0-t1*t1)*0.08*H
		xm := 0.5 * (x0 + x1)
		ym := 0.5 * (y0 + y1)
		segW := math.Hypot(x1-x0, y1-y0)
		dx := (x1 - x0) / segW
		dy := (y1 - y0) / segW
		right := mtaxVec3{dx, dy, 0}
		up := mtaxVec3{-dy, dx, 0}
		fwd := mtaxVec3{0, 0, 1}
		mtaxAddOrientedBox(b.trim, mtaxVec3{xm, ym, 0.5 * (canopyZ0 + canopyZ1)}, right, up, fwd, segW+0.015, 0.045, canopyZ1-canopyZ0)
	}

	// Checkered or accent trim strip along the rear side panels.
	if cfg.checkered {
		for _, s := range []float64{-1, 1} {
			mtaxAddCheckeredBand(b.trim, b.white, s*hw*0.945, floorY+0.12*H, floorY+0.19*H, -hl*0.80, -hl*0.22, 2, 10, 0.012, s > 0)
		}
	}

	// Single front wheel with twin chrome fork tubes & mudguard.
	frontZ := hl * 0.68
	mtaxAddWheel(b.tire, b.chrome, 0, wr, frontZ, wr, wheelW, cfg.segments, rng.Float64()*math.Pi)
	for _, s := range []float64{-1, 1} {
		mtaxAddCylinder(b.chrome,
			mtaxVec3{s * (wheelW*0.65 + 0.02), wr, frontZ},
			mtaxVec3{s * 0.08, beltY, hl * 0.54},
			0.020, 0.018, 8, 0, false, true, true)
	}
	// Front fender mudguard over single wheel.
	mtaxAddBox(b.paint, 0, wr*2.05, frontZ, wheelW*1.35, 0.04, wr*1.15)

	// Twin rear wheels & chrome rear bumper.
	rearZ := -hl * 0.60
	rearX := hw - wheelW*0.45
	for _, s := range []float64{-1, 1} {
		mtaxAddWheel(b.tire, b.chrome, s*rearX, wr, rearZ, wr, wheelW, cfg.segments, rng.Float64()*math.Pi)
	}
	mtaxAddBox(b.chrome, 0, floorY+0.04, -hl*0.92, W*0.90, 0.06, 0.06)

	// Single central round headlamp + twin rear taillights.
	headY := floorY + 0.25*H
	mtaxAddCylinder(b.chrome, mtaxVec3{0, headY, hl * 0.78}, mtaxVec3{0, headY, hl * 0.85}, 0.095, 0.090, cfg.segments, 0, false, true, true)
	mtaxAddCylinder(b.headlight, mtaxVec3{0, headY, hl * 0.84}, mtaxVec3{0, headY, hl * 0.865}, 0.078, 0.074, cfg.segments, 0, false, false, true)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.taillight, s*hw*0.72, floorY+0.18*H, -hl*0.89, 0.10, 0.08, 0.025)
	}

	// Glowing front canopy TAXI sign header.
	if cfg.roofSign {
		mtaxAddRoofTaxiSign(b.paint, b.chrome, b.signLight, roofY-0.01*H, hl*0.36, W*0.42, H-(roofY-0.01*H), 0.14, "tuktuk", cfg.segments)
	}
}

// mtaxBuildHoverCab constructs a cyberpunk Fifth-Element-inspired hovering yellow-and-checkered
// air-taxi with angled side hover-thruster pods, glowing cyan underside repulsors, and
// illuminated rooftop holo-taxi beacon.
func mtaxBuildHoverCab(cfg mtaxNormalizedOpts, rng *mtaxRNG, b *mtaxBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hw := W * 0.5
	hl := L * 0.5
	podR := cfg.wheelRadius

	hoverBaseY := 0.0
	hullBottomY := podR * 0.45
	beltY := hullBottomY + (H-hullBottomY)*0.48
	roofY := H
	if cfg.roofSign {
		roofY = H - 0.15*H
	}

	// Armored dark underbelly chassis.
	mtaxAddTaperedBox(b.trim,
		hullBottomY, hullBottomY+0.14*H,
		-hl*0.88, hl*0.90, -hw*0.70, hw*0.70,
		-hl*0.95, hl*0.97, -hw*0.82, hw*0.82,
	)

	// Main aerodynamic wedge fuselage in bright yellow taxi paint.
	mtaxAddTaperedBox(b.paint,
		hullBottomY+0.12*H, beltY,
		-hl*0.96, hl*0.98, -hw*0.82, hw*0.82,
		-hl*0.92, hl*0.94, -hw*0.78, hw*0.78,
	)
	// Sleek forward nose cone & rear engine cowling.
	mtaxAddTaperedBox(b.paint,
		beltY-0.04*H, beltY+0.03*H,
		hl*0.32, hl*0.95, -hw*0.74, hw*0.74,
		hl*0.34, hl*0.86, -hw*0.64, hw*0.64,
	)
	mtaxAddTaperedBox(b.trim,
		beltY-0.02*H, beltY+0.06*H,
		-hl*0.92, -hl*0.44, -hw*0.70, hw*0.70,
		-hl*0.86, -hl*0.46, -hw*0.60, hw*0.60,
	)

	// Swept canopy greenhouse.
	cabZ0, cabZ1 := -hl*0.48, hl*0.38
	roofZ0, roofZ1 := -hl*0.34, hl*0.12
	mtaxAddTaperedBox(b.glass,
		beltY-0.01, roofY-0.035*H,
		cabZ0, cabZ1, -hw*0.72, hw*0.72,
		roofZ0, roofZ1, -hw*0.58, hw*0.58,
	)
	mtaxAddTaperedBox(b.paint,
		roofY-0.045*H, roofY,
		roofZ0-0.02, roofZ1+0.02, -hw*0.60, hw*0.60,
		roofZ0+0.06, roofZ1-0.04, -hw*0.52, hw*0.52,
	)
	mtaxAddPillarPair(b.trim, beltY, roofY-0.03*H, cabZ1-0.02, roofZ1, hw*0.73, hw*0.59, 0.038, 0.055)
	mtaxAddPillarPair(b.trim, beltY, roofY-0.03*H, cabZ0+0.02, roofZ0, hw*0.73, hw*0.59, 0.042, 0.085)

	// Iconic checkered cyberpunk beltline along both fuselage flanks.
	if cfg.checkered {
		for _, s := range []float64{-1, 1} {
			mtaxAddCheckeredBand(b.trim, b.white, s*hw*0.805, beltY-0.13*H, beltY-0.045*H, -hl*0.82, hl*0.82, 2, 20, 0.016, s > 0)
		}
	}

	// Four angled side hover-thruster pods with glowing underside repulsors.
	podZs := []float64{hl * 0.56, -hl * 0.54}
	podX := hw * 0.86
	podY := hoverBaseY + podR*0.62
	for _, pz := range podZs {
		for _, s := range []float64{-1, 1} {
			// Connecting pylon strut from fuselage to pod.
			mtaxAddBox(b.chrome, s*hw*0.78, podY+0.06, pz, hw*0.22, 0.08, podR*0.95)
			// Angled outer cowling shroud.
			tilt := s * 0.22
			c, sn := math.Cos(tilt), math.Sin(tilt)
			right := mtaxVec3{c, -sn, 0}
			up := mtaxVec3{sn, c, 0}
			fwd := mtaxVec3{0, 0, 1}
			mtaxAddOrientedBox(b.tire, mtaxVec3{s * podX, podY + 0.05, pz}, right, up, fwd, podR*0.95, podR*0.75, podR*1.65)
			mtaxAddOrientedBox(b.paint, mtaxVec3{s * (podX + s*0.03), podY + 0.14, pz}, right, up, fwd, podR*0.86, podR*0.28, podR*1.52)
			// Underside cylindrical repulsor nozzle + glowing cyan emitter ring grounded at Y = 0.
			nozTop := mtaxVec3{s * podX, podY - 0.02, pz}
			nozBot := mtaxVec3{s * podX, hoverBaseY + 0.02, pz}
			mtaxAddCylinder(b.chrome, nozBot, nozTop, podR*0.56, podR*0.66, cfg.segments, 0, false, true, true)
			mtaxAddCylinder(b.signLight, mtaxVec3{s * podX, hoverBaseY, pz}, mtaxVec3{s * podX, hoverBaseY + 0.035, pz}, podR*0.46, podR*0.48, cfg.segments, 0, false, true, true)
		}
	}

	// Twin rear jet booster exhausts.
	for _, s := range []float64{-1, 1} {
		ex := s * hw * 0.34
		ey := hullBottomY + 0.24*H
		mtaxAddCylinder(b.chrome, mtaxVec3{ex, ey, -hl * 0.90}, mtaxVec3{ex, ey, -hl * 1.01}, 0.12*W, 0.10*W, cfg.segments, 0, false, true, true)
		mtaxAddCylinder(b.signLight, mtaxVec3{ex, ey, -hl * 0.99}, mtaxVec3{ex, ey, -hl * 1.02}, 0.08*W, 0.075*W, cfg.segments, 0, false, false, true)
	}

	// Front dual sci-fi headlight bar & rear full-width taillight bar.
	mtaxAddBox(b.chrome, 0, beltY-0.12*H, hl*0.975, W*0.72, 0.08*H, 0.04)
	for _, s := range []float64{-1, 1} {
		mtaxAddBox(b.headlight, s*hw*0.52, beltY-0.12*H, hl*0.99, W*0.24, 0.055*H, 0.025)
	}
	mtaxAddBox(b.taillight, 0, beltY-0.06*H, -hl*0.96, W*0.72, 0.055*H, 0.028)

	// Subtle seed-driven roof sensor fin offset.
	finX := (rng.Float64() - 0.5) * 0.04
	mtaxAddBox(b.chrome, finX, roofY+0.04, roofZ0+0.05, 0.02, 0.09, 0.16)

	// Illuminated rooftop holo-taxi beacon.
	if cfg.roofSign {
		mtaxAddRoofTaxiSign(b.paint, b.chrome, b.signLight, roofY, -hl*0.06, W*0.36, H-roofY, 0.22, "hovercab", cfg.segments)
	}
}

// -----------------------------------------------------------------------------
// Shared vehicle component helpers
// -----------------------------------------------------------------------------

func mtaxAddPillarPair(m *mtaxSubmesh, y0, y1, z0, z1, x0, x1, thickX, thickZ float64) {
	for _, s := range []float64{-1, 1} {
		bx := s * x0
		tx := s * x1
		mtaxAddTaperedBox(m,
			y0, y1,
			z0-thickZ*0.5, z0+thickZ*0.5, bx-thickX*0.5, bx+thickX*0.5,
			z1-thickZ*0.5, z1+thickZ*0.5, tx-thickX*0.5, tx+thickX*0.5,
		)
	}
}

func mtaxAddWheel(tire, chrome *mtaxSubmesh, cx, cy, cz, radius, width float64, segs int, spokeRot float64) {
	if segs < 8 {
		segs = 8
	}
	hw := width * 0.5
	rimR := radius * 0.62
	hubR := radius * 0.20

	// Main rubber tire tread cylinder.
	mtaxAddCylinder(tire,
		mtaxVec3{cx - hw, cy, cz},
		mtaxVec3{cx + hw, cy, cz},
		radius, radius, segs, 0, false, true, true)

	// Sidewall torus rings for rounded tire shoulder.
	sideMinor := math.Min(width*0.18, radius*0.14)
	sideMajor := radius - sideMinor
	for _, s := range []float64{-1, 1} {
		mtaxAddTorus(tire, mtaxVec3{cx + s*(hw-sideMinor*0.4), cy, cz}, mtaxVec3{1, 0, 0}, sideMajor, sideMinor, segs, 6)
	}

	// Alloy rim disc & center hubcap protruding slightly on both faces.
	mtaxAddCylinder(chrome,
		mtaxVec3{cx - hw*1.03, cy, cz},
		mtaxVec3{cx + hw*1.03, cy, cz},
		rimR, rimR, segs, 0, false, true, true)
	mtaxAddCylinder(chrome,
		mtaxVec3{cx - hw*1.08, cy, cz},
		mtaxVec3{cx + hw*1.08, cy, cz},
		hubR, hubR, 10, 0, false, true, true)

	// 5 alloy wheel spokes on the outward-facing side.
	outSign := 1.0
	if cx < 0 {
		outSign = -1.0
	}
	spokeX := cx + outSign*hw*1.04
	for i := 0; i < 5; i++ {
		ang := spokeRot + 2.0*math.Pi*float64(i)/5.0
		p0 := mtaxVec3{spokeX, cy + hubR*0.6*math.Cos(ang), cz + hubR*0.6*math.Sin(ang)}
		p1 := mtaxVec3{spokeX, cy + rimR*0.94*math.Cos(ang), cz + rimR*0.94*math.Sin(ang)}
		mtaxAddCylinder(chrome, p0, p1, radius*0.045, radius*0.038, 6, 0, true, true, true)
	}
}

func mtaxAddWheelArch(m *mtaxSubmesh, x, cy, cz, radius, thick float64, segs int, outwardPosX bool) {
	if segs < 6 {
		segs = 6
	}
	inX := x - thick*0.5
	outX := x + thick*0.5
	if !outwardPosX {
		inX, outX = x+thick*0.5, x-thick*0.5
	}
	_ = inX
	_ = outX
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		y := cy + radius*math.Sin(am)
		z := cz + radius*math.Cos(am)
		segLen := radius * (a1 - a0) * 1.08
		// Tangent along arch in YZ plane.
		ty := math.Cos(am)
		tz := -math.Sin(am)
		ny := math.Sin(am)
		nz := math.Cos(am)
		right := mtaxVec3{1, 0, 0}
		up := mtaxVec3{0, ny, nz}
		fwd := mtaxVec3{0, ty, tz}
		mtaxAddOrientedBox(m, mtaxVec3{x, y, z}, right, up, fwd, thick, thick*0.75, segLen)
	}
}

func mtaxAddCheckeredBand(trim, white *mtaxSubmesh, xSide, y0, y1, z0, z1 float64, rows, cols int, thick float64, posX bool) {
	if rows <= 0 || cols <= 0 {
		return
	}
	dy := (y1 - y0) / float64(rows)
	dz := (z1 - z0) / float64(cols)
	cx := xSide + thick*0.5
	if !posX {
		cx = xSide - thick*0.5
	}
	for r := 0; r < rows; r++ {
		cy := y0 + (float64(r)+0.5)*dy
		for c := 0; c < cols; c++ {
			cz := z0 + (float64(c)+0.5)*dz
			target := trim
			if (r+c)%2 == 1 {
				target = white
			}
			mtaxAddBox(target, cx, cy, cz, thick, dy*0.98, dz*0.98)
		}
	}
}

func mtaxAddRoofTaxiSign(paint, chrome, light *mtaxSubmesh, yBase, zCenter, w, h, d float64, style string, segs int) {
	if h <= 0.02 {
		h = 0.16
	}
	switch style {
	case "london":
		// Rounded amber "FOR HIRE" visor housing above windshield.
		mtaxAddTaperedBox(paint,
			yBase, yBase+h*0.92,
			zCenter-d*0.5, zCenter+d*0.5, -w*0.52, w*0.52,
			zCenter-d*0.36, zCenter+d*0.34, -w*0.44, w*0.44,
		)
		mtaxAddBox(light, 0, yBase+h*0.48, zCenter+d*0.44, w*0.80, h*0.52, d*0.18)
	case "tokyo":
		// Iconic glowing roof lantern globe/pill on chrome pedestal.
		pedH := h * 0.28
		mtaxAddCylinder(chrome, mtaxVec3{0, yBase, zCenter}, mtaxVec3{0, yBase + pedH, zCenter}, w*0.26, w*0.22, segs, 0, false, true, true)
		mtaxAddTaperedBox(light,
			yBase+pedH, yBase+h*0.88,
			zCenter-d*0.45, zCenter+d*0.45, -w*0.48, w*0.48,
			zCenter-d*0.36, zCenter+d*0.36, -w*0.38, w*0.38,
		)
		mtaxAddTaperedBox(paint,
			yBase+h*0.86, yBase+h,
			zCenter-d*0.36, zCenter+d*0.36, -w*0.38, w*0.38,
			zCenter-d*0.24, zCenter+d*0.24, -w*0.26, w*0.26,
		)
	case "tuktuk":
		// Compact front canopy glowing TAXI header bar.
		mtaxAddBox(chrome, 0, yBase+h*0.18, zCenter, w*1.04, h*0.22, d*0.95)
		mtaxAddBox(light, 0, yBase+h*0.60, zCenter, w*0.96, h*0.64, d*0.82)
		mtaxAddBox(paint, 0, yBase+h*0.94, zCenter, w*1.02, h*0.12, d*0.92)
	case "hovercab":
		// Cyberpunk holo-taxi beacon with twin chrome brackets & glowing energy bar.
		for _, s := range []float64{-1, 1} {
			mtaxAddBox(chrome, s*w*0.44, yBase+h*0.42, zCenter, 0.04, h*0.84, d*0.75)
		}
		mtaxAddTaperedBox(light,
			yBase+h*0.18, yBase+h*0.92,
			zCenter-d*0.42, zCenter+d*0.42, -w*0.44, w*0.44,
			zCenter-d*0.28, zCenter+d*0.28, -w*0.38, w*0.38,
		)
		mtaxAddBox(chrome, 0, yBase+h*0.95, zCenter, w*0.84, h*0.10, d*0.42)
	default:
		// Classic NYC trapezoidal illuminated TAXI lightbox with chrome mounting feet.
		for _, s := range []float64{-1, 1} {
			mtaxAddBox(chrome, s*w*0.36, yBase+h*0.12, zCenter, 0.06, h*0.24, d*0.76)
		}
		mtaxAddTaperedBox(light,
			yBase+h*0.20, yBase+h*0.90,
			zCenter-d*0.48, zCenter+d*0.48, -w*0.50, w*0.50,
			zCenter-d*0.34, zCenter+d*0.34, -w*0.42, w*0.42,
		)
		mtaxAddTaperedBox(paint,
			yBase+h*0.88, yBase+h,
			zCenter-d*0.36, zCenter+d*0.36, -w*0.44, w*0.44,
			zCenter-d*0.30, zCenter+d*0.30, -w*0.38, w*0.38,
		)
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder primitives (unique mtax prefix)
// -----------------------------------------------------------------------------

type mtaxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtaxSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtaxNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtaxSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtaxSubmesh) AddFlatQuad(p0, p1, p2, p3 mtaxVec3) {
	nx, ny, nz := mtaxTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
	d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

type mtaxVec3 struct {
	x, y, z float64
}

func mtaxAdd(a, b mtaxVec3) mtaxVec3 { return mtaxVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtaxSub(a, b mtaxVec3) mtaxVec3 { return mtaxVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtaxScale(a mtaxVec3, s float64) mtaxVec3 { return mtaxVec3{a.x * s, a.y * s, a.z * s} }

func mtaxCross(a, b mtaxVec3) mtaxVec3 {
	return mtaxVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtaxUnit(a mtaxVec3) mtaxVec3 {
	nx, ny, nz := mtaxNormalize3(a.x, a.y, a.z)
	return mtaxVec3{nx, ny, nz}
}

func mtaxOrthoBasis(axis mtaxVec3) (mtaxVec3, mtaxVec3, mtaxVec3) {
	w := mtaxUnit(axis)
	ref := mtaxVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mtaxVec3{1, 0, 0}
	}
	u := mtaxUnit(mtaxCross(ref, w))
	v := mtaxUnit(mtaxCross(w, u))
	return u, v, w
}

func mtaxAddBox(m *mtaxSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	mtaxAddTaperedBox(m, cy-hy, cy+hy, cz-hz, cz+hz, cx-hx, cx+hx, cz-hz, cz+hz, cx-hx, cx+hx)
}

func mtaxAddOrientedBox(m *mtaxSubmesh, center, right, up, fwd mtaxVec3, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	r := mtaxScale(mtaxUnit(right), sx*0.5)
	u := mtaxScale(mtaxUnit(up), sy*0.5)
	f := mtaxScale(mtaxUnit(fwd), sz*0.5)
	pt := func(sr, su, sf float64) mtaxVec3 {
		return mtaxAdd(center, mtaxAdd(mtaxScale(r, sr), mtaxAdd(mtaxScale(u, su), mtaxScale(f, sf))))
	}
	// 6 outward CCW faces.
	m.AddFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))     // +fwd
	m.AddFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1)) // -fwd
	m.AddFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))     // +right
	m.AddFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1)) // -right
	m.AddFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))     // +up
	m.AddFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1)) // -up
}

func mtaxAddTaperedBox(m *mtaxSubmesh, y0, y1, z0b, z1b, x0b, x1b, z0t, z1t, x0t, x1t float64) {
	if y1 <= y0+1e-9 {
		return
	}
	if x0b > x1b {
		x0b, x1b = x1b, x0b
	}
	if x0t > x1t {
		x0t, x1t = x1t, x0t
	}
	if z0b > z1b {
		z0b, z1b = z1b, z0b
	}
	if z0t > z1t {
		z0t, z1t = z1t, z0t
	}

	b00 := mtaxVec3{x0b, y0, z0b}
	b10 := mtaxVec3{x1b, y0, z0b}
	b11 := mtaxVec3{x1b, y0, z1b}
	b01 := mtaxVec3{x0b, y0, z1b}

	t00 := mtaxVec3{x0t, y1, z0t}
	t10 := mtaxVec3{x1t, y1, z0t}
	t11 := mtaxVec3{x1t, y1, z1t}
	t01 := mtaxVec3{x0t, y1, z1t}

	m.AddFlatQuad(b00, b10, b11, b01) // bottom (-Y)
	m.AddFlatQuad(t00, t01, t11, t10) // top (+Y)
	m.AddFlatQuad(b01, b11, t11, t01) // front (+Z)
	m.AddFlatQuad(b10, b00, t00, t10) // back (-Z)
	m.AddFlatQuad(b11, b10, t10, t11) // right (+X)
	m.AddFlatQuad(b00, b01, t01, t00) // left (-X)
}

func mtaxAddCylinder(m *mtaxSubmesh, p0, p1 mtaxVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mtaxSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mtaxOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mtaxVec3, rad, angle float64) mtaxVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mtaxAdd(base, mtaxAdd(mtaxScale(uAxis, rad*c), mtaxScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mtaxVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mtaxAdd(mtaxScale(uAxis, c), mtaxScale(vAxis, s))
		return mtaxUnit(mtaxAdd(mtaxScale(radDir, nr), mtaxScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mtaxScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func mtaxAddTorus(m *mtaxSubmesh, center, axis mtaxVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mtaxOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mtaxVec3, mtaxVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mtaxAdd(mtaxScale(uAxis, ca), mtaxScale(vAxis, sa))
		n := mtaxUnit(mtaxAdd(mtaxScale(radDir, cb), mtaxScale(wAxis, sb)))
		p := mtaxAdd(center, mtaxAdd(mtaxScale(radDir, majorR+minorR*cb), mtaxScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

func mtaxTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mtaxNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mtaxNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mtaxRNG struct {
	state uint64
}

func mtaxNewRNG(seed int64) *mtaxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtaxRNG{state: s}
}

func (r *mtaxRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtaxRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtaxCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtaxCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtaxCleanZero(v[0]), mtaxCleanZero(v[1]), mtaxCleanZero(v[2])}
}

func mtaxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtaxParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtaxSRGBToLinear(float64(r) / 255.0),
		mtaxSRGBToLinear(float64(g) / 255.0),
		mtaxSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtaxSRGBToLinear(c float64) float64 {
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

func mtaxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtaxi-*.tmp")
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
