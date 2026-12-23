package meshar

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const (
	marcbStyleUpright = "upright"
	marcbStyleCandy   = "candy"
	marcbStyleCyber   = "cyber"

	marcbMatWoodgrain  = "woodgrain"
	marcbMatCandyWhite = "candywhite"
	marcbMatObsidian   = "obsidian"
	marcbMatRetroRed   = "retrored"
	marcbMatNeon       = "neon"

	marcbDefaultStyle = marcbStyleUpright
	marcbDefaultLit   = true
	marcbDefaultSeed  = int64(1)

	marcbMinWidth  = 0.45
	marcbMaxWidth  = 1.60
	marcbMinDepth  = 0.50
	marcbMaxDepth  = 1.60
	marcbMinHeight = 1.10
	marcbMaxHeight = 2.60
)

var MesharcadeboxCommand = &clikit.Command{
	Name:    "mesharcadebox",
	Summary: "Generate procedural retro & Japanese arcade cabinet GLBs (upright, candy, cyber)",
	Define:  marcbDefine,
}

type marcbOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type marcbReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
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

type marcbResult struct {
	clikit.Result
	marcbReport
}

func marcbStyleDefaults(style string) (width, depth, height float64, mat string) {
	switch style {
	case marcbStyleCandy:
		return 0.74, 0.90, 1.44, marcbMatCandyWhite
	case marcbStyleCyber:
		return 0.86, 1.02, 2.08, marcbMatObsidian
	default:
		return 0.68, 0.82, 1.78, marcbMatWoodgrain
	}
}

func marcbValidStyle(s string) bool {
	switch s {
	case marcbStyleUpright, marcbStyleCandy, marcbStyleCyber:
		return true
	default:
		return false
	}
}

func marcbValidMaterial(s string) bool {
	switch s {
	case marcbMatWoodgrain, marcbMatCandyWhite, marcbMatObsidian, marcbMatRetroRed, marcbMatNeon:
		return true
	default:
		return false
	}
}

func marcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", marcbDefaultStyle, "arcade cabinet `style`: upright, candy, or cyber")
	fs.StringVar(&material, "material", "", "material `preset`: woodgrain, candywhite, obsidian, retrored, or neon (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "cabinet `width` in meters [0.45, 1.60] (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` in meters [0.50, 1.60] (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "cabinet `height` in meters [1.10, 2.60] (0 uses style default)")
	fs.BoolVar(&lit, "lit", marcbDefaultLit, "enable emissive CRT screen, backlit marquee, coin reject buttons, and neon accents")
	fs.Int64Var(&seed, "seed", marcbDefaultSeed, "deterministic PRNG `seed` for control deck and trim detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arcadebox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arcadebox needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !marcbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be upright, candy, or cyber, got %q", style)
		}

		defW, defD, defH, defMat := marcbStyleDefaults(styleNorm)

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = defMat
		} else if !marcbValidMaterial(matNorm) {
			return clikit.Usagef("-material must be woodgrain, candywhite, obsidian, retrored, or neon, got %q", material)
		}

		if width == 0 {
			width = defW
		} else if math.IsNaN(width) || math.IsInf(width, 0) || width < marcbMinWidth || width > marcbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", marcbMinWidth, marcbMaxWidth, width)
		}
		if depth == 0 {
			depth = defD
		} else if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < marcbMinDepth || depth > marcbMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", marcbMinDepth, marcbMaxDepth, depth)
		}
		if height == 0 {
			height = defH
		} else if math.IsNaN(height) || math.IsInf(height, 0) || height < marcbMinHeight || height > marcbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", marcbMinHeight, marcbMaxHeight, height)
		}

		opts := marcbOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		built, rep, err := marcbBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh arcadebox: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh arcadebox: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh arcadebox: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := marcbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "mesharcadebox"},
			marcbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Submeshes & PBR material presets
// -----------------------------------------------------------------------------

type marcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type marcbMaterials struct {
	body       *marcbSubmesh
	trim       *marcbSubmesh
	bezel      *marcbSubmesh
	metal      *marcbSubmesh
	crtGlass   *marcbSubmesh
	screenGlow *marcbSubmesh
	marquee    *marcbSubmesh
	controlsP1 *marcbSubmesh
	controlsP2 *marcbSubmesh
	coinReject *marcbSubmesh
}

func marcbNewMaterials() *marcbMaterials {
	return &marcbMaterials{
		body:       &marcbSubmesh{},
		trim:       &marcbSubmesh{},
		bezel:      &marcbSubmesh{},
		metal:      &marcbSubmesh{},
		crtGlass:   &marcbSubmesh{},
		screenGlow: &marcbSubmesh{},
		marquee:    &marcbSubmesh{},
		controlsP1: &marcbSubmesh{},
		controlsP2: &marcbSubmesh{},
		coinReject: &marcbSubmesh{},
	}
}

func (m *marcbMaterials) all() []*marcbSubmesh {
	return []*marcbSubmesh{
		m.body,
		m.trim,
		m.bezel,
		m.metal,
		m.crtGlass,
		m.screenGlow,
		m.marquee,
		m.controlsP1,
		m.controlsP2,
		m.coinReject,
	}
}

type marcbMatDef struct {
	sub *marcbSubmesh
	mat scenemodel.Material
}

func marcbMaterialDefs(opts marcbOptions, m *marcbMaterials, rng *rand.Rand) []marcbMatDef {
	// Default woodgrain 1980s upright cabinet palette.
	bodyCol := math3d.Vec4{X: 0.34, Y: 0.21, Z: 0.12, W: 1.0}
	bodyRough := float32(0.56)
	bodyMetal := float32(0.04)

	trimCol := math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.08, W: 1.0}
	trimRough := float32(0.28)
	trimMetal := float32(0.08)
	trimEmissive := math3d.Vec3{}

	bezelCol := math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0}
	metalCol := math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.54, W: 1.0}
	metalRough := float32(0.32)
	metalMetallic := float32(0.86)

	p1Col := math3d.Vec4{X: 0.88, Y: 0.14, Z: 0.14, W: 1.0}
	p2Col := math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.92, W: 1.0}

	switch opts.Material {
	case marcbMatCandyWhite:
		bodyCol = math3d.Vec4{X: 0.91, Y: 0.90, Z: 0.87, W: 1.0}
		bodyRough = 0.22
		bodyMetal = 0.06
		trimCol = math3d.Vec4{X: 0.14, Y: 0.68, Z: 0.36, W: 1.0}
		trimRough = 0.26
		bezelCol = math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0}
		metalCol = math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0}
		metalRough = 0.22
		metalMetallic = 0.92
		p1Col = math3d.Vec4{X: 0.94, Y: 0.22, Z: 0.48, W: 1.0}
		p2Col = math3d.Vec4{X: 0.18, Y: 0.76, Z: 0.42, W: 1.0}
	case marcbMatObsidian:
		bodyCol = math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.13, W: 1.0}
		bodyRough = 0.34
		bodyMetal = 0.32
		trimCol = math3d.Vec4{X: 0.08, Y: 0.86, Z: 0.96, W: 1.0}
		trimRough = 0.18
		trimMetal = 0.12
		if opts.Lit && opts.Style == marcbStyleCyber {
			trimEmissive = math3d.Vec3{X: 0.16, Y: 1.55, Z: 1.85}
		}
		bezelCol = math3d.Vec4{X: 0.05, Y: 0.06, Z: 0.08, W: 1.0}
		metalCol = math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.44, W: 1.0}
		metalRough = 0.28
		metalMetallic = 0.88
		p1Col = math3d.Vec4{X: 0.08, Y: 0.88, Z: 0.96, W: 1.0}
		p2Col = math3d.Vec4{X: 0.96, Y: 0.18, Z: 0.68, W: 1.0}
	case marcbMatRetroRed:
		bodyCol = math3d.Vec4{X: 0.68, Y: 0.11, Z: 0.12, W: 1.0}
		bodyRough = 0.36
		bodyMetal = 0.10
		trimCol = math3d.Vec4{X: 0.95, Y: 0.95, Z: 0.92, W: 1.0}
		trimRough = 0.25
		p1Col = math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.10, W: 1.0}
		p2Col = math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.94, W: 1.0}
	case marcbMatNeon:
		bodyCol = math3d.Vec4{X: 0.12, Y: 0.07, Z: 0.22, W: 1.0}
		bodyRough = 0.28
		bodyMetal = 0.26
		trimCol = math3d.Vec4{X: 0.98, Y: 0.18, Z: 0.78, W: 1.0}
		trimRough = 0.16
		trimMetal = 0.10
		if opts.Lit {
			trimEmissive = math3d.Vec3{X: 1.85, Y: 0.24, Z: 1.45}
		}
		p1Col = math3d.Vec4{X: 0.10, Y: 0.94, Z: 0.86, W: 1.0}
		p2Col = math3d.Vec4{X: 0.98, Y: 0.84, Z: 0.12, W: 1.0}
	}

	// Deterministic subtle seed tint variation on player control colors.
	if rng != nil {
		hueJitter := float32((rng.Float64() - 0.5) * 0.08)
		p1Col.Y = marcbClampF32(p1Col.Y+hueJitter, 0.06, 0.96)
		p2Col.X = marcbClampF32(p2Col.X-hueJitter, 0.06, 0.96)
	}

	screenCol := math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.13, W: 1.0}
	screenRough := float32(0.14)
	screenEmissive := math3d.Vec3{}

	marqueeCol := math3d.Vec4{X: 0.42, Y: 0.38, Z: 0.34, W: 1.0}
	marqueeRough := float32(0.24)
	marqueeEmissive := math3d.Vec3{}

	rejectCol := math3d.Vec4{X: 0.48, Y: 0.14, Z: 0.06, W: 1.0}
	rejectRough := float32(0.26)
	rejectEmissive := math3d.Vec3{}

	if opts.Lit {
		switch opts.Style {
		case marcbStyleCandy:
			screenCol = math3d.Vec4{X: 0.42, Y: 0.78, Z: 0.98, W: 1.0}
			screenRough = 0.08
			screenEmissive = math3d.Vec3{X: 0.65, Y: 1.35, Z: 1.90}

			marqueeCol = math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.86, W: 1.0}
			marqueeRough = 0.14
			marqueeEmissive = math3d.Vec3{X: 1.95, Y: 1.65, Z: 1.45}

			rejectCol = math3d.Vec4{X: 0.98, Y: 0.42, Z: 0.08, W: 1.0}
			rejectRough = 0.16
			rejectEmissive = math3d.Vec3{X: 2.10, Y: 0.78, Z: 0.12}
		case marcbStyleCyber:
			screenCol = math3d.Vec4{X: 0.24, Y: 0.92, Z: 0.98, W: 1.0}
			screenRough = 0.06
			screenEmissive = math3d.Vec3{X: 0.42, Y: 1.80, Z: 2.15}

			marqueeCol = math3d.Vec4{X: 0.96, Y: 0.22, Z: 0.82, W: 1.0}
			marqueeRough = 0.12
			marqueeEmissive = math3d.Vec3{X: 2.15, Y: 0.36, Z: 1.75}

			rejectCol = math3d.Vec4{X: 0.16, Y: 0.94, Z: 0.98, W: 1.0}
			rejectRough = 0.14
			rejectEmissive = math3d.Vec3{X: 0.28, Y: 1.90, Z: 2.20}
		default: // upright
			screenCol = math3d.Vec4{X: 0.32, Y: 0.76, Z: 0.92, W: 1.0}
			screenRough = 0.09
			screenEmissive = math3d.Vec3{X: 0.55, Y: 1.40, Z: 1.85}

			marqueeCol = math3d.Vec4{X: 0.98, Y: 0.76, Z: 0.28, W: 1.0}
			marqueeRough = 0.14
			marqueeEmissive = math3d.Vec3{X: 2.20, Y: 1.45, Z: 0.38}

			rejectCol = math3d.Vec4{X: 0.98, Y: 0.32, Z: 0.06, W: 1.0}
			rejectRough = 0.16
			rejectEmissive = math3d.Vec3{X: 2.25, Y: 0.62, Z: 0.10}
		}
	}

	return []marcbMatDef{
		{
			sub: m.body,
			mat: scenemodel.Material{
				Name:      "arcade_cabinet_body",
				BaseColor: bodyCol,
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			sub: m.trim,
			mat: scenemodel.Material{
				Name:      "arcade_side_trim",
				BaseColor: trimCol,
				Roughness: trimRough,
				Metallic:  trimMetal,
				Emissive:  trimEmissive,
			},
		},
		{
			sub: m.bezel,
			mat: scenemodel.Material{
				Name:      "arcade_bezel_dark",
				BaseColor: bezelCol,
				Roughness: 0.58,
				Metallic:  0.08,
			},
		},
		{
			sub: m.metal,
			mat: scenemodel.Material{
				Name:      "arcade_metal_hardware",
				BaseColor: metalCol,
				Roughness: metalRough,
				Metallic:  metalMetallic,
			},
		},
		{
			sub: m.crtGlass,
			mat: scenemodel.Material{
				Name:      "arcade_crt_glass",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.09, Z: 0.11, W: 1.0},
				Roughness: 0.06,
				Metallic:  0.14,
			},
		},
		{
			sub: m.screenGlow,
			mat: scenemodel.Material{
				Name:      "arcade_screen_glow",
				BaseColor: screenCol,
				Roughness: screenRough,
				Metallic:  0.04,
				Emissive:  screenEmissive,
			},
		},
		{
			sub: m.marquee,
			mat: scenemodel.Material{
				Name:      "arcade_marquee_glow",
				BaseColor: marqueeCol,
				Roughness: marqueeRough,
				Metallic:  0.04,
				Emissive:  marqueeEmissive,
			},
		},
		{
			sub: m.controlsP1,
			mat: scenemodel.Material{
				Name:      "arcade_controls_p1",
				BaseColor: p1Col,
				Roughness: 0.22,
				Metallic:  0.06,
			},
		},
		{
			sub: m.controlsP2,
			mat: scenemodel.Material{
				Name:      "arcade_controls_p2",
				BaseColor: p2Col,
				Roughness: 0.22,
				Metallic:  0.06,
			},
		},
		{
			sub: m.coinReject,
			mat: scenemodel.Material{
				Name:      "arcade_coin_reject",
				BaseColor: rejectCol,
				Roughness: rejectRough,
				Metallic:  0.05,
				Emissive:  rejectEmissive,
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Scene assembly
// -----------------------------------------------------------------------------

func marcbBuild(opts marcbOptions) (*scenemodel.Built, marcbReport, error) {
	mats := marcbNewMaterials()
	rng := rand.New(rand.NewSource(opts.Seed))

	switch opts.Style {
	case marcbStyleUpright:
		marcbBuildUpright(mats, opts, rng)
	case marcbStyleCandy:
		marcbBuildCandy(mats, opts, rng)
	case marcbStyleCyber:
		marcbBuildCyber(mats, opts, rng)
	default:
		return nil, marcbReport{}, fmt.Errorf("gen mesh arcadebox: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	defs := marcbMaterialDefs(opts, mats, rng)
	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	hasEmissive := false
	for _, d := range defs {
		if len(d.sub.positions) == 0 || len(d.sub.indices) == 0 {
			continue
		}
		if d.mat.Emissive.X > 0 || d.mat.Emissive.Y > 0 || d.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("arcade_cabinet")
	if err := root.AddChild(node); err != nil {
		return nil, marcbReport{}, fmt.Errorf("gen mesh arcadebox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"arcade_cabinet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "arcade_cabinet",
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

	rep := marcbReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: 1980s American Upright Wooden T-Molding Arcade Cabinet
// -----------------------------------------------------------------------------

func marcbBuildUpright(m *marcbMaterials, opts marcbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5
	sideT := marcbClamp(W*0.042, 0.018, 0.040)
	innerW := W - 2*sideT

	footH := marcbClamp(H*0.018, 0.020, 0.040)
	yBase := footH

	// Iconic 1980s upright cabinet 2D side silhouette in (z, y), CCW order.
	zRear := -halfD
	zLowerFront := halfD * 0.62
	zDeckNose := halfD * 1.00
	zDeckBack := halfD * 0.44
	zScreenTop := halfD * 0.14
	zSpeakerFront := halfD * 0.66
	zMarqueeFront := halfD * 0.78
	zRoofBack := -halfD * 0.88

	yUnderDeck := yBase + (H-yBase)*0.41
	yDeckNose := yBase + (H-yBase)*0.48
	yDeckBack := yBase + (H-yBase)*0.525
	yScreenTop := yBase + (H-yBase)*0.815
	ySpeakerFront := yBase + (H-yBase)*0.845
	yMarqueeTop := H
	yRoofBack := yBase + (H-yBase)*0.965

	profile := [][2]float64{
		{zRear, yBase},
		{zLowerFront, yBase},
		{zLowerFront, yUnderDeck},
		{zDeckNose, yDeckNose},
		{zDeckNose, yDeckNose + (H-yBase)*0.028},
		{zDeckBack, yDeckBack},
		{zScreenTop, yScreenTop},
		{zSpeakerFront, ySpeakerFront},
		{zMarqueeFront, yMarqueeTop - (H-yBase)*0.018},
		{zMarqueeFront - D*0.06, yMarqueeTop},
		{zRoofBack, yRoofBack},
		{zRear, yRoofBack - (H-yBase)*0.03},
	}

	// Left and right wooden side walls.
	marcbAddExtrudedProfileX(m.body, profile, -halfW, -halfW+sideT)
	marcbAddExtrudedProfileX(m.body, profile, halfW-sideT, halfW)

	// Continuous T-molding side trim along the entire front/top contour of both side panels.
	trimRadius := marcbClamp(sideT*0.44, 0.008, 0.018)
	for _, sign := range []float64{-1, 1} {
		xTrim := sign * (halfW - sideT*0.5)
		pts := make([][3]float64, 0, len(profile))
		for _, pt := range profile {
			pts = append(pts, [3]float64{xTrim, pt[1], pt[0]})
		}
		marcbAddTubePath(m.trim, pts, trimRadius, 8, true)
	}

	// Rear structural enclosure, plinth floor, and roof cap.
	rearT := marcbClamp(D*0.035, 0.018, 0.036)
	marcbAddBox(m.body, 0, (yBase+yRoofBack)*0.5, zRear+rearT*0.5, innerW, yRoofBack-yBase, rearT)
	marcbAddBox(m.body, 0, yBase+0.025, (zRear+zLowerFront)*0.5, innerW, 0.05, zLowerFront-zRear)

	// Roof panel spanning from marquee top to rear top.
	marcbAddSlabBetween(m.body,
		[2]float64{zMarqueeFront - D*0.06, yMarqueeTop - 0.015},
		[2]float64{zRoofBack, yRoofBack - 0.015},
		innerW, 0.03,
	)

	// Lower front kickplate & coin door wall.
	marcbAddBox(m.body, 0, (yBase+yUnderDeck)*0.5, zLowerFront-0.018, innerW, yUnderDeck-yBase, 0.036)
	// Angled under-deck soffit connecting lower front to control deck nose.
	marcbAddSlabBetween(m.body,
		[2]float64{zLowerFront, yUnderDeck},
		[2]float64{zDeckNose, yDeckNose},
		innerW, 0.024,
	)

	// Lower coin door with twin coin slots, glowing reject buttons, and return flaps.
	coinDoorW := marcbClamp(innerW*0.54, 0.24, 0.44)
	coinDoorH := marcbClamp((yUnderDeck-yBase)*0.52, 0.28, 0.46)
	coinDoorY := yBase + (yUnderDeck-yBase)*0.48
	marcbAddCoinDoor(m, 0, coinDoorY, zLowerFront+0.002, coinDoorW, coinDoorH, true)

	// Sloped 2-player control deck with ball-top joysticks and 6-button clusters.
	deckY0 := yDeckNose + (H-yBase)*0.028
	deckY1 := yDeckBack
	deckZ0 := zDeckNose
	deckZ1 := zDeckBack
	marcbAddControlDeck(m, innerW, deckZ0, deckY0, deckZ1, deckY1, false, rng)

	// Recessed CRT monitor bay + curved bezel + glowing curved CRT screen.
	marcbAddCRTBay(m, innerW, zDeckBack, yDeckBack, zScreenTop, yScreenTop, 0.055, false)

	// Overhead backlit marquee header & underside speaker grille.
	marcbAddMarqueeAndSpeaker(m, innerW, zScreenTop, yScreenTop, zSpeakerFront, ySpeakerFront, zMarqueeFront, yMarqueeTop, false)

	// Rear ventilation louvers & service door trim.
	marcbAddRearServicePanel(m, innerW*0.76, (yRoofBack-yBase)*0.62, yBase+(yRoofBack-yBase)*0.44, zRear-0.004)

	// Four rubber leveling feet at the corners.
	marcbAddLevelingFeet(m, W*0.42, zRear+D*0.12, zLowerFront-D*0.08, footH)
}

// -----------------------------------------------------------------------------
// Style 2: Japanese Candy-Cab Sit-Down CRT Arcade Machine
// -----------------------------------------------------------------------------

func marcbBuildCandy(m *marcbMaterials, opts marcbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5
	sideT := marcbClamp(W*0.055, 0.026, 0.050)
	innerW := W - 2*sideT

	footH := marcbClamp(H*0.025, 0.024, 0.044)
	yBase := footH

	// Rounded fiberglass sit-down candy-cab silhouette (Astro City / Egret II inspired).
	zRear := -halfD
	zKneeFront := halfD * 0.34
	zDeckUnder := halfD * 0.52
	zDeckNose := halfD * 1.00
	zDeckBack := halfD * 0.42
	zScreenTop := halfD * 0.10
	zCrownFront := halfD * 0.40
	zCrownTop := halfD * 0.14
	zBackUpper := -halfD * 0.78

	yKneeTop := yBase + (H-yBase)*0.34
	yDeckNose := yBase + (H-yBase)*0.42
	yDeckTop := yBase + (H-yBase)*0.465
	yDeckBack := yBase + (H-yBase)*0.495
	yScreenTop := yBase + (H-yBase)*0.785
	yCrownFront := yBase + (H-yBase)*0.845
	yCrownTop := yBase + (H-yBase)*0.895
	yBackTop := yBase + (H-yBase)*0.845

	profile := [][2]float64{
		{zRear, yBase},
		{zKneeFront, yBase},
		{zKneeFront, yKneeTop},
		{zDeckUnder, yKneeTop + (H-yBase)*0.04},
		{zDeckNose, yDeckNose},
		{zDeckNose, yDeckTop},
		{zDeckBack, yDeckBack},
		{zScreenTop, yScreenTop},
		{zCrownFront, yCrownFront},
		{zCrownTop, yCrownTop},
		{zBackUpper, yBackTop},
		{zRear, yBase + (H-yBase)*0.64},
	}

	// Sculpted fiberglass side cheeks.
	marcbAddExtrudedProfileX(m.body, profile, -halfW, -halfW+sideT)
	marcbAddExtrudedProfileX(m.body, profile, halfW-sideT, halfW)

	// Candy-cab colored side accent molding along front/top curves.
	trimR := marcbClamp(sideT*0.36, 0.009, 0.018)
	for _, sign := range []float64{-1, 1} {
		xTrim := sign * (halfW - sideT*0.45)
		pts := make([][3]float64, 0, len(profile))
		for _, pt := range profile {
			pts = append(pts, [3]float64{xTrim, pt[1], pt[0]})
		}
		marcbAddTubePath(m.trim, pts, trimR, 8, true)
	}

	// Main lower pedestal core and rear CRT hump housing.
	marcbAddBox(m.body, 0, (yBase+yDeckBack)*0.5, (zRear+zKneeFront)*0.5, innerW, yDeckBack-yBase, zKneeFront-zRear)
	marcbAddBox(m.body, 0, (yDeckBack+yBackTop)*0.5, (zRear+zScreenTop)*0.5, innerW*0.98, yBackTop-yDeckBack, zScreenTop-zRear)

	// Curved overhead speaker crown connecting screen top to upper shell.
	marcbAddSlabBetween(m.body,
		[2]float64{zCrownFront, yCrownFront - 0.015},
		[2]float64{zCrownTop, yCrownTop - 0.015},
		innerW, 0.036,
	)
	marcbAddSlabBetween(m.body,
		[2]float64{zCrownTop, yCrownTop - 0.015},
		[2]float64{zBackUpper, yBackTop - 0.015},
		innerW, 0.036,
	)

	// Twin stereo speaker pods integrated into the candy-cab crown.
	for _, sign := range []float64{-1, 1} {
		sx := sign * innerW * 0.34
		sy := (yScreenTop + yCrownFront) * 0.52
		sz := (zScreenTop + zCrownFront) * 0.55
		marcbAddBox(m.bezel, sx, sy, sz, innerW*0.24, (yCrownFront-yScreenTop)*0.78, 0.045)
		marcbAddCylinder(m.metal,
			math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz + 0.014)},
			math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz + 0.028)},
			marcbClamp(innerW*0.065, 0.03, 0.065), marcbClamp(innerW*0.055, 0.025, 0.055), 14, true, true,
		)
	}

	// Clip-on backlit Japanese marquee topper mounted on twin chrome posts above the crown.
	marqueeH := H - yCrownTop - 0.02
	if marqueeH < 0.09 {
		marqueeH = 0.09
	}
	marqueeW := innerW * 0.88
	marqueeY := yCrownTop + 0.02 + marqueeH*0.5
	marqueeZ := zCrownTop + 0.06
	for _, sign := range []float64{-1, 1} {
		px := sign * marqueeW * 0.36
		marcbAddCylinder(m.metal,
			math3d.Vec3{X: float32(px), Y: float32(yCrownTop - 0.01), Z: float32(marqueeZ)},
			math3d.Vec3{X: float32(px), Y: float32(yCrownTop + 0.03), Z: float32(marqueeZ)},
			0.012, 0.012, 10, true, true,
		)
	}
	marcbAddBox(m.body, 0, marqueeY, marqueeZ-0.012, marqueeW+0.03, marqueeH+0.024, 0.032)
	marcbAddBox(m.trim, 0, marqueeY, marqueeZ+0.002, marqueeW+0.018, marqueeH+0.014, 0.012)
	marcbAddBox(m.marquee, 0, marqueeY, marqueeZ+0.011, marqueeW-0.012, marqueeH-0.014, 0.008)

	// Large 29-inch curved CRT screen in dark recessed candy shroud.
	marcbAddCRTBay(m, innerW*0.96, zDeckBack, yDeckBack, zScreenTop, yScreenTop, 0.068, false)

	// Wide overhanging Japanese 2P control panel with rounded front bolster & instruction strip.
	marcbAddSlabBetween(m.body,
		[2]float64{zDeckUnder, yKneeTop + (H-yBase)*0.04},
		[2]float64{zDeckNose, yDeckNose},
		innerW, 0.028,
	)
	marcbAddControlDeck(m, innerW, zDeckNose, yDeckTop, zDeckBack, yDeckBack, false, rng)

	// Compact lower coin-box door & cashbox drawer in the knee-clearance recess.
	coinW := marcbClamp(innerW*0.42, 0.22, 0.38)
	coinH := marcbClamp((yKneeTop-yBase)*0.68, 0.22, 0.36)
	marcbAddCoinDoor(m, 0, yBase+(yKneeTop-yBase)*0.52, zKneeFront+0.004, coinW, coinH, false)

	// Chrome tubular sit-down footrest bar across the lower front opening.
	footBarY := yBase + 0.065
	footBarZ := zKneeFront + (zDeckNose-zKneeFront)*0.48
	marcbAddCylinder(m.metal,
		math3d.Vec3{X: float32(-halfW + sideT*0.6), Y: float32(footBarY), Z: float32(footBarZ)},
		math3d.Vec3{X: float32(halfW - sideT*0.6), Y: float32(footBarY), Z: float32(footBarZ)},
		0.016, 0.016, 12, true, true,
	)
	for _, sign := range []float64{-1, 1} {
		bx := sign * (halfW - sideT*0.8)
		marcbAddCylinder(m.metal,
			math3d.Vec3{X: float32(bx), Y: float32(footBarY), Z: float32(zKneeFront)},
			math3d.Vec3{X: float32(bx), Y: float32(footBarY), Z: float32(footBarZ)},
			0.014, 0.014, 10, true, true,
		)
	}

	// Rear access panel & leveling feet.
	marcbAddRearServicePanel(m, innerW*0.72, (yBackTop-yBase)*0.56, yBase+(yBackTop-yBase)*0.42, zRear-0.004)
	marcbAddLevelingFeet(m, W*0.42, zRear+D*0.14, zKneeFront-D*0.06, footH)
}

// -----------------------------------------------------------------------------
// Style 3: Cyberpunk VR/Rhythm Neon Stand-Up Arcade Pod
// -----------------------------------------------------------------------------

func marcbBuildCyber(m *marcbMaterials, opts marcbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5
	sideT := marcbClamp(W*0.048, 0.024, 0.048)
	innerW := W - 2*sideT

	plinthH := marcbClamp(H*0.032, 0.045, 0.085)
	yBase := plinthH

	// Heavy beveled floor stabilizer plinth.
	marcbAddBox(m.bezel, 0, plinthH*0.5, 0, W*1.04, plinthH, D*0.96)
	marcbAddBox(m.trim, 0, plinthH*0.82, halfD*0.48, W*0.92, plinthH*0.24, 0.014)

	// Angular chamfered cyber armor side wings wrapping the pod.
	zRear := -halfD * 0.94
	zLowerFront := halfD * 0.54
	zDeckNose := halfD * 1.00
	zDeckBack := halfD * 0.40
	zScreenTop := halfD * 0.18
	zCanopyFront := halfD * 0.88
	zCanopyTop := halfD * 0.62
	zRoofBack := -halfD * 0.82

	yUnderDeck := yBase + (H-yBase)*0.39
	yDeckNose := yBase + (H-yBase)*0.455
	yDeckTop := yBase + (H-yBase)*0.485
	yDeckBack := yBase + (H-yBase)*0.52
	yScreenTop := yBase + (H-yBase)*0.82
	yCanopyLip := yBase + (H-yBase)*0.865
	yCanopyTop := H
	yRoofBack := yBase + (H-yBase)*0.94

	profile := [][2]float64{
		{zRear, yBase},
		{zLowerFront, yBase},
		{zLowerFront + D*0.08, yUnderDeck},
		{zDeckNose, yDeckNose},
		{zDeckNose, yDeckTop},
		{zDeckBack, yDeckBack},
		{zScreenTop, yScreenTop},
		{zCanopyFront, yCanopyLip},
		{zCanopyFront - D*0.04, yCanopyTop - (H-yBase)*0.03},
		{zCanopyTop, yCanopyTop},
		{zRoofBack, yRoofBack},
		{zRear, yBase + (H-yBase)*0.78},
	}

	marcbAddExtrudedProfileX(m.body, profile, -halfW, -halfW+sideT)
	marcbAddExtrudedProfileX(m.body, profile, halfW-sideT, halfW)

	// Continuous glowing neon T-molding edge rails along both cyber side wings.
	railR := marcbClamp(sideT*0.42, 0.010, 0.020)
	for _, sign := range []float64{-1, 1} {
		xRail := sign * (halfW - sideT*0.48)
		pts := make([][3]float64, 0, len(profile))
		for _, pt := range profile {
			pts = append(pts, [3]float64{xRail, pt[1], pt[0]})
		}
		marcbAddTubePath(m.trim, pts, railR, 8, true)

		// Diagonal external armor side strut with metallic bolts.
		marcbAddOrientedBox(m.metal,
			marcbLookAtTransform(
				[3]float64{sign * (halfW + 0.010), yBase + (H-yBase)*0.42, zRear + D*0.24},
				[3]float64{sign * (halfW + 0.010), yBase + (H-yBase)*0.78, zScreenTop},
			),
			0.022, 0.048, (H-yBase)*0.42,
		)
	}

	// Core chassis body, rear bulkhead, and cantilevered overhead visor canopy.
	rearT := marcbClamp(D*0.04, 0.022, 0.042)
	marcbAddBox(m.body, 0, (yBase+yRoofBack)*0.5, zRear+rearT*0.5, innerW, yRoofBack-yBase, rearT)
	marcbAddBox(m.body, 0, (yBase+yUnderDeck)*0.5, zLowerFront-0.016, innerW, yUnderDeck-yBase, 0.036)
	marcbAddSlabBetween(m.body,
		[2]float64{zLowerFront + D*0.08, yUnderDeck},
		[2]float64{zDeckNose, yDeckNose},
		innerW, 0.028,
	)
	marcbAddSlabBetween(m.body,
		[2]float64{zCanopyTop, yCanopyTop - 0.018},
		[2]float64{zRoofBack, yRoofBack - 0.018},
		innerW, 0.036,
	)

	// Recessed curved OLED/CRT display bay with vertical cyber light bars on both sides.
	marcbAddCRTBay(m, innerW*0.92, zDeckBack, yDeckBack, zScreenTop, yScreenTop, 0.048, true)
	for _, sign := range []float64{-1, 1} {
		barX := sign * (innerW * 0.46)
		marcbAddCylinder(m.coinReject,
			math3d.Vec3{X: float32(barX), Y: float32(yDeckBack + 0.04), Z: float32(zDeckBack - 0.02)},
			math3d.Vec3{X: float32(barX), Y: float32(yScreenTop - 0.04), Z: float32(zScreenTop - 0.01)},
			0.011, 0.011, 8, true, true,
		)
	}

	// Overhead holographic backlit marquee & dual angled bass speaker arrays.
	marcbAddMarqueeAndSpeaker(m, innerW, zScreenTop, yScreenTop, zCanopyFront, yCanopyLip, zCanopyFront-D*0.04, yCanopyTop, true)

	// Sloped cyber control deck with 2P joysticks, 6-button clusters & rhythm wrist pads.
	marcbAddControlDeck(m, innerW, zDeckNose, yDeckTop, zDeckBack, yDeckBack, true, rng)

	// Lower cyber coin-door + NFC tap reader + lower subwoofer grille.
	coinW := marcbClamp(innerW*0.46, 0.24, 0.42)
	coinH := marcbClamp((yUnderDeck-yBase)*0.48, 0.26, 0.44)
	marcbAddCoinDoor(m, -innerW*0.14, yBase+(yUnderDeck-yBase)*0.56, zLowerFront+0.004, coinW, coinH, true)

	// Contactless NFC card reader pad on the right of the coin door.
	nfcX := innerW * 0.26
	nfcY := yBase + (yUnderDeck-yBase)*0.62
	marcbAddBox(m.bezel, nfcX, nfcY, zLowerFront+0.014, 0.11, 0.14, 0.028)
	marcbAddBox(m.coinReject, nfcX, nfcY+0.02, zLowerFront+0.030, 0.075, 0.075, 0.006)

	// Lower bass subwoofer grille beneath the coin door.
	subY := yBase + (yUnderDeck-yBase)*0.18
	marcbAddBox(m.bezel, 0, subY, zLowerFront+0.008, innerW*0.72, (yUnderDeck-yBase)*0.22, 0.018)
	for i := -3; i <= 3; i++ {
		sy := subY + float64(i)*0.018
		marcbAddBox(m.metal, 0, sy, zLowerFront+0.019, innerW*0.64, 0.006, 0.006)
	}

	// Rear heat-sink louver panel.
	marcbAddRearServicePanel(m, innerW*0.78, (yRoofBack-yBase)*0.64, yBase+(yRoofBack-yBase)*0.45, zRear-0.005)
}

// -----------------------------------------------------------------------------
// Shared detailed arcade cabinet sub-assemblies
// -----------------------------------------------------------------------------

func marcbAddCRTBay(m *marcbMaterials, innerW, zBot, yBot, zTop, yTop, bulge float64, cyber bool) {
	dz := zTop - zBot
	dy := yTop - yBot
	bayLen := math.Hypot(dz, dy)
	if bayLen < 0.1 {
		return
	}

	// Local frame centered on the monitor bay plane:
	// up runs from bottom to top along the reclined plane, fwd points outward toward the player.
	up := [3]float64{0, dy / bayLen, dz / bayLen}
	fwd := [3]float64{0, -dz / bayLen, dy / bayLen}
	if fwd[2] < 0 {
		fwd = [3]float64{-fwd[0], -fwd[1], -fwd[2]}
	}
	right := [3]float64{1, 0, 0}

	center := [3]float64{0, (yBot + yTop) * 0.5, (zBot + zTop) * 0.5}
	tBay := marcbTransform{pos: center, right: right, up: up, fwd: fwd}

	// Dark backing shroud behind the curved CRT.
	shroudBack := marcbOffsetTransform(tBay, 0, 0, -0.055)
	marcbAddOrientedBox(m.bezel, shroudBack, innerW, bayLen*1.02, 0.032)

	// Stepped 4-sided bezel frame surrounding the recessed curved CRT opening.
	screenW := innerW * 0.78
	screenH := bayLen * 0.74
	if !cyber {
		// Maintain classic ~4:3 CRT aspect ratio within the available bay.
		maxH := screenW * 0.78
		if screenH > maxH {
			screenH = maxH
		}
		maxW := screenH * 1.38
		if screenW > maxW {
			screenW = maxW
		}
	}

	frameDepth := 0.064
	topBarH := (bayLen - screenH) * 0.5
	sideBarW := (innerW - screenW) * 0.5
	if topBarH > 0.008 {
		marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tBay, 0, (screenH+topBarH)*0.5, -0.014), innerW, topBarH, frameDepth)
		marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tBay, 0, -(screenH+topBarH)*0.5, -0.014), innerW, topBarH, frameDepth)
	}
	if sideBarW > 0.008 {
		marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tBay, -(screenW+sideBarW)*0.5, 0, -0.014), sideBarW, screenH, frameDepth)
		marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tBay, (screenW+sideBarW)*0.5, 0, -0.014), sideBarW, screenH, frameDepth)
	}

	// Glossy curved CRT bezel lip surrounding the glowing screen.
	lipT := 0.018
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tBay, 0, (screenH+lipT)*0.5, 0.012), screenW+lipT*2, lipT, 0.022)
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tBay, 0, -(screenH+lipT)*0.5, 0.012), screenW+lipT*2, lipT, 0.022)
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tBay, -(screenW+lipT)*0.5, 0, 0.012), lipT, screenH, 0.022)
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tBay, (screenW+lipT)*0.5, 0, 0.012), lipT, screenH, 0.022)

	// Recessed glowing curved CRT/OLED screen dome.
	tScreen := marcbOffsetTransform(tBay, 0, 0, -0.028)
	marcbAddCurvedScreen(m.screenGlow, tScreen, screenW*0.97, screenH*0.97, bulge, 14, 10)

	// Protective outer curved glass rim strips along top & bottom edges for specular CRT highlight.
	tGlassRim := marcbOffsetTransform(tBay, 0, 0, 0.022)
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tGlassRim, 0, screenH*0.49, 0), screenW*0.98, 0.012, 0.008)
	marcbAddOrientedBox(m.crtGlass, marcbOffsetTransform(tGlassRim, 0, -screenH*0.49, 0), screenW*0.98, 0.012, 0.008)
}

func marcbAddMarqueeAndSpeaker(m *marcbMaterials, innerW, zScreenTop, yScreenTop, zSpeakerFront, ySpeakerFront, zMarqueeFront, yMarqueeTop float64, cyber bool) {
	// Underside speaker soffit connecting screen top to marquee front lip.
	marcbAddSlabBetween(m.bezel,
		[2]float64{zScreenTop, yScreenTop},
		[2]float64{zSpeakerFront, ySpeakerFront},
		innerW, 0.024,
	)

	// Slotted speaker grille louvers & twin speaker cones on the underside overhang.
	dzS := zSpeakerFront - zScreenTop
	dyS := ySpeakerFront - yScreenTop
	sLen := math.Hypot(dzS, dyS)
	if sLen > 0.05 {
		midZ := (zScreenTop + zSpeakerFront) * 0.5
		midY := (yScreenTop + ySpeakerFront) * 0.5
		for _, sign := range []float64{-1, 1} {
			sx := sign * innerW * 0.28
			marcbAddCylinder(m.metal,
				math3d.Vec3{X: float32(sx), Y: float32(midY - 0.016), Z: float32(midZ)},
				math3d.Vec3{X: float32(sx), Y: float32(midY + 0.004), Z: float32(midZ)},
				marcbClamp(innerW*0.09, 0.036, 0.080), marcbClamp(innerW*0.075, 0.030, 0.068), 14, true, true,
			)
		}
		// Horizontal grille louver slats.
		nSlats := 5
		if cyber {
			nSlats = 7
		}
		for i := 0; i < nSlats; i++ {
			frac := 0.18 + 0.64*float64(i)/float64(nSlats-1)
			lz := zScreenTop + dzS*frac
			ly := yScreenTop + dyS*frac - 0.015
			marcbAddBox(m.metal, 0, ly, lz, innerW*0.84, 0.006, 0.010)
		}
	}

	// Backlit marquee header box between (zSpeakerFront, ySpeakerFront) and (zMarqueeFront, yMarqueeTop).
	dzM := zMarqueeFront - zSpeakerFront
	dyM := yMarqueeTop - ySpeakerFront
	mLen := math.Hypot(dzM, dyM)
	if mLen < 0.04 {
		return
	}
	up := [3]float64{0, dyM / mLen, dzM / mLen}
	fwd := [3]float64{0, -dzM / mLen, dyM / mLen}
	if fwd[2] < 0 {
		fwd = [3]float64{-fwd[0], -fwd[1], -fwd[2]}
	}
	tMarq := marcbTransform{
		pos:   [3]float64{0, (ySpeakerFront + yMarqueeTop) * 0.5, (zSpeakerFront + zMarqueeFront) * 0.5},
		right: [3]float64{1, 0, 0},
		up:    up,
		fwd:   fwd,
	}

	// Backing light-box cavity.
	marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tMarq, 0, 0, -0.025), innerW, mLen*0.96, 0.036)
	// Illuminated translucent marquee face.
	marcbAddOrientedBox(m.marquee, marcbOffsetTransform(tMarq, 0, 0, -0.002), innerW*0.96, mLen*0.84, 0.014)
	// Top and bottom chrome/metal marquee retainer brackets.
	retH := marcbClamp(mLen*0.09, 0.012, 0.024)
	marcbAddOrientedBox(m.metal, marcbOffsetTransform(tMarq, 0, mLen*0.46, 0.004), innerW*0.99, retH, 0.022)
	marcbAddOrientedBox(m.metal, marcbOffsetTransform(tMarq, 0, -mLen*0.46, 0.004), innerW*0.99, retH, 0.022)
}

func marcbAddControlDeck(m *marcbMaterials, innerW, zFront, yFront, zBack, yBack float64, cyber bool, rng *rand.Rand) {
	dz := zBack - zFront
	dy := yBack - yFront
	deckD := math.Hypot(dz, dy)
	if deckD < 0.08 {
		return
	}

	// Local deck frame: fwd points toward the back of the deck (away from player), up is normal to the sloped deck.
	backDir := [3]float64{0, dy / deckD, dz / deckD}
	upDir := [3]float64{0, -dz / deckD, dy / deckD}
	if upDir[1] < 0 {
		upDir = [3]float64{-upDir[0], -upDir[1], -upDir[2]}
	}
	tDeck := marcbTransform{
		pos:   [3]float64{0, (yFront + yBack) * 0.5, (zFront + zBack) * 0.5},
		right: [3]float64{1, 0, 0},
		up:    upDir,
		fwd:   backDir,
	}

	// Sloped main control deck plate & dark overlay surface.
	deckT := 0.032
	marcbAddOrientedBox(m.body, marcbOffsetTransform(tDeck, 0, -deckT*0.5, 0), innerW, deckT, deckD)
	marcbAddOrientedBox(m.bezel, marcbOffsetTransform(tDeck, 0, 0.003, 0), innerW*0.96, 0.006, deckD*0.90)

	// Rounded front wrist bolster trim along the player-facing lip.
	marcbAddCylinder(m.trim,
		math3d.Vec3{X: float32(-innerW * 0.5), Y: float32(yFront - 0.012), Z: float32(zFront)},
		math3d.Vec3{X: float32(innerW * 0.5), Y: float32(yFront - 0.012), Z: float32(zFront)},
		0.016, 0.016, 10, true, true,
	)

	// Two-player control layout: left = P1, right = P2.
	clusterSpan := innerW * 0.24
	joyR := marcbClamp(innerW*0.028, 0.015, 0.024)
	shaftH := marcbClamp(deckD*0.20, 0.042, 0.068)
	btnR := marcbClamp(innerW*0.021, 0.012, 0.018)
	btnPitchX := btnR * 2.45
	btnPitchZ := btnR * 2.55

	players := []struct {
		centerX float64
		sub     *marcbSubmesh
	}{
		{-clusterSpan, m.controlsP1},
		{clusterSpan, m.controlsP2},
	}

	for _, pl := range players {
		// Ball-top joystick positioned on the left side of each player's zone.
		joyX := pl.centerX - innerW*0.088
		joyZ := -deckD * 0.04
		// Subtle deterministic joystick lean angle from seed.
		tiltX := 0.0
		tiltZ := 0.0
		if rng != nil {
			tiltX = (rng.Float64() - 0.5) * 0.012
			tiltZ = (rng.Float64() - 0.5) * 0.012
		}

		// Dust washer ring on deck surface.
		wBase := marcbTransformPoint(tDeck, joyX, 0.006, joyZ)
		wTop := marcbTransformPoint(tDeck, joyX, 0.011, joyZ)
		marcbAddCylinder(m.metal, wBase, wTop, joyR*1.42, joyR*1.36, 14, true, true)

		// Chrome joystick shaft.
		sTop := marcbTransformPoint(tDeck, joyX+tiltX, 0.010+shaftH, joyZ+tiltZ)
		marcbAddCylinder(m.metal, wTop, sTop, joyR*0.24, joyR*0.24, 10, true, true)

		// Glossy spherical ball-top.
		ballCenter := marcbTransformPoint(tDeck, joyX+tiltX*1.15, 0.010+shaftH+joyR*0.72, joyZ+tiltZ*1.15)
		marcbAddSphere(pl.sub, float64(ballCenter.X), float64(ballCenter.Y), float64(ballCenter.Z), joyR, joyR, joyR, 14, 10)

		// Ergonomic 6-button cluster (2 rows x 3 columns, slight Japanese Astro arc).
		btnBaseX := pl.centerX + innerW*0.025
		btnBaseZ := -deckD * 0.02
		arcOffsets := [3]float64{-0.004, 0.007, 0.003}
		for row := 0; row < 2; row++ {
			for col := 0; col < 3; col++ {
				bx := btnBaseX + float64(col)*btnPitchX
				bz := btnBaseZ + (float64(row)-0.5)*btnPitchZ + arcOffsets[col]

				// Outer dark button bezel rim.
				r0 := marcbTransformPoint(tDeck, bx, 0.005, bz)
				r1 := marcbTransformPoint(tDeck, bx, 0.012, bz)
				marcbAddCylinder(m.bezel, r0, r1, btnR*1.16, btnR*1.12, 12, true, true)

				// Colored button plunger cap.
				c0 := marcbTransformPoint(tDeck, bx, 0.010, bz)
				c1 := marcbTransformPoint(tDeck, bx, 0.018, bz)
				marcbAddCylinder(pl.sub, c0, c1, btnR*0.92, btnR*0.84, 12, true, true)
			}
		}

		// 1P / 2P Start button near the rear-upper edge of the control deck.
		stX := pl.centerX - innerW*0.02
		stZ := deckD * 0.30
		st0 := marcbTransformPoint(tDeck, stX, 0.006, stZ)
		st1 := marcbTransformPoint(tDeck, stX, 0.016, stZ)
		marcbAddCylinder(m.metal, st0, st1, btnR*0.86, btnR*0.82, 12, true, true)
		st2 := marcbTransformPoint(tDeck, stX, 0.015, stZ)
		st3 := marcbTransformPoint(tDeck, stX, 0.021, stZ)
		marcbAddCylinder(pl.sub, st2, st3, btnR*0.64, btnR*0.58, 10, true, true)
	}

	// Cyber rhythm/macro illuminated pads along the lower wrist deck.
	if cyber {
		for i := -1; i <= 1; i += 2 {
			px := float64(i) * innerW * 0.24
			marcbAddOrientedBox(m.coinReject, marcbOffsetTransform(tDeck, px, 0.009, -deckD*0.33), innerW*0.26, 0.008, deckD*0.14)
		}
	}
}

func marcbAddCoinDoor(m *marcbMaterials, cx, cy, cz, w, h float64, dualSlot bool) {
	// Outer stamped steel coin-door perimeter frame & recessed door leaf.
	marcbAddBox(m.metal, cx, cy, cz+0.008, w, h, 0.018)
	marcbAddBox(m.bezel, cx, cy, cz+0.015, w*0.88, h*0.88, 0.010)

	// Upper and lower coin door division bar.
	marcbAddBox(m.metal, cx, cy-h*0.04, cz+0.021, w*0.90, 0.016, 0.012)

	// Coin slots & glowing translucent coin-reject buttons.
	slotOffsets := []float64{0}
	if dualSlot {
		slotOffsets = []float64{-w * 0.22, w * 0.22}
	}
	slotY := cy + h*0.21
	for _, ox := range slotOffsets {
		sx := cx + ox
		// Chrome coin entry bezel & dark vertical coin slit.
		marcbAddBox(m.metal, sx, slotY+h*0.06, cz+0.024, w*0.16, h*0.14, 0.012)
		marcbAddBox(m.bezel, sx, slotY+h*0.06, cz+0.031, 0.007, h*0.09, 0.004)

		// Glowing coin-reject push button right below the slot.
		marcbAddBox(m.metal, sx, slotY-h*0.08, cz+0.022, w*0.17, h*0.13, 0.010)
		marcbAddBox(m.coinReject, sx, slotY-h*0.08, cz+0.029, w*0.13, h*0.095, 0.010)

		// Lower coin-return pocket with hinged metal flap.
		retY := cy - h*0.25
		marcbAddBox(m.metal, sx, retY, cz+0.022, w*0.20, h*0.20, 0.012)
		marcbAddBox(m.bezel, sx, retY-h*0.02, cz+0.028, w*0.14, h*0.12, 0.006)
	}

	// Tubular key lock cylinder on the right side of the coin door.
	marcbAddCylinder(m.metal,
		math3d.Vec3{X: float32(cx + w*0.36), Y: float32(cy + h*0.32), Z: float32(cz + 0.016)},
		math3d.Vec3{X: float32(cx + w*0.36), Y: float32(cy + h*0.32), Z: float32(cz + 0.032)},
		0.011, 0.011, 10, true, true,
	)
}

func marcbAddRearServicePanel(m *marcbMaterials, w, h, cy, cz float64) {
	marcbAddBox(m.bezel, 0, cy, cz, w, h, 0.012)
	// Ventilation louvers across the upper rear panel.
	nLouvers := 6
	for i := 0; i < nLouvers; i++ {
		ly := cy + h*0.16 + float64(i)*0.026
		if ly > cy+h*0.44 {
			break
		}
		marcbAddBox(m.metal, 0, ly, cz-0.007, w*0.76, 0.009, 0.008)
	}
	// Rear service lock cylinder.
	marcbAddCylinder(m.metal,
		math3d.Vec3{X: 0, Y: float32(cy - h*0.34), Z: float32(cz)},
		math3d.Vec3{X: 0, Y: float32(cy - h*0.34), Z: float32(cz - 0.014)},
		0.011, 0.011, 10, true, true,
	)
}

func marcbAddLevelingFeet(m *marcbMaterials, halfSpanX, zRear, zFront, footH float64) {
	rFoot := marcbClamp(footH*0.95, 0.020, 0.036)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{zRear, zFront} {
			fx := sx * halfSpanX
			marcbAddCylinder(m.bezel,
				math3d.Vec3{X: float32(fx), Y: 0, Z: float32(sz)},
				math3d.Vec3{X: float32(fx), Y: float32(footH * 0.55), Z: float32(sz)},
				rFoot, rFoot*0.85, 12, true, true,
			)
			marcbAddCylinder(m.metal,
				math3d.Vec3{X: float32(fx), Y: float32(footH * 0.55), Z: float32(sz)},
				math3d.Vec3{X: float32(fx), Y: float32(footH + 0.004), Z: float32(sz)},
				rFoot*0.42, rFoot*0.42, 10, true, true,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Rigid transforms & procedural mesh primitives
// -----------------------------------------------------------------------------

type marcbTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func marcbOffsetTransform(t marcbTransform, rx, ry, rz float64) marcbTransform {
	out := t
	out.pos = [3]float64{
		t.pos[0] + t.right[0]*rx + t.up[0]*ry + t.fwd[0]*rz,
		t.pos[1] + t.right[1]*rx + t.up[1]*ry + t.fwd[1]*rz,
		t.pos[2] + t.right[2]*rx + t.up[2]*ry + t.fwd[2]*rz,
	}
	return out
}

func marcbTransformPoint(t marcbTransform, x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(t.pos[0] + t.right[0]*x + t.up[0]*y + t.fwd[0]*z),
		Y: float32(t.pos[1] + t.right[1]*x + t.up[1]*y + t.fwd[1]*z),
		Z: float32(t.pos[2] + t.right[2]*x + t.up[2]*y + t.fwd[2]*z),
	}
}

func marcbTransformDir(t marcbTransform, x, y, z float64) math3d.Vec3 {
	return marcbNorm(math3d.Vec3{
		X: float32(t.right[0]*x + t.up[0]*y + t.fwd[0]*z),
		Y: float32(t.right[1]*x + t.up[1]*y + t.fwd[1]*z),
		Z: float32(t.right[2]*x + t.up[2]*y + t.fwd[2]*z),
	})
}

func marcbLookAtTransform(p0, p1 [3]float64) marcbTransform {
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 {
		return marcbTransform{pos: mid, right: [3]float64{1, 0, 0}, up: [3]float64{0, 1, 0}, fwd: [3]float64{0, 0, 1}}
	}
	fwd := [3]float64{dx / l, dy / l, dz / l}
	ref := [3]float64{1, 0, 0}
	if math.Abs(fwd[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	// up = normalize(fwd x ref)
	ux := fwd[1]*ref[2] - fwd[2]*ref[1]
	uy := fwd[2]*ref[0] - fwd[0]*ref[2]
	uz := fwd[0]*ref[1] - fwd[1]*ref[0]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	up := [3]float64{ux / ul, uy / ul, uz / ul}
	// right = up x fwd
	right := [3]float64{
		up[1]*fwd[2] - up[2]*fwd[1],
		up[2]*fwd[0] - up[0]*fwd[2],
		up[0]*fwd[1] - up[1]*fwd[0],
	}
	return marcbTransform{pos: mid, right: right, up: up, fwd: fwd}
}

func marcbAddSlabBetween(s *marcbSubmesh, a, b [2]float64, width, thickness float64) {
	dz := b[0] - a[0]
	dy := b[1] - a[1]
	length := math.Hypot(dz, dy)
	if length < 1e-5 {
		return
	}
	fwd := [3]float64{0, dy / length, dz / length}
	up := [3]float64{0, -dz / length, dy / length}
	t := marcbTransform{
		pos:   [3]float64{0, (a[1] + b[1]) * 0.5, (a[0] + b[0]) * 0.5},
		right: [3]float64{1, 0, 0},
		up:    up,
		fwd:   fwd,
	}
	marcbAddOrientedBox(s, t, width, thickness, length)
}

func marcbAddBox(s *marcbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	t := marcbTransform{
		pos:   [3]float64{cx, cy, cz},
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
	marcbAddOrientedBox(s, t, sx, sy, sz)
}

func marcbAddOrientedBox(s *marcbSubmesh, t marcbTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	c := [8]math3d.Vec3{
		marcbTransformPoint(t, -hx, -hy, -hz), // 0
		marcbTransformPoint(t, +hx, -hy, -hz), // 1
		marcbTransformPoint(t, +hx, +hy, -hz), // 2
		marcbTransformPoint(t, -hx, +hy, -hz), // 3
		marcbTransformPoint(t, -hx, -hy, +hz), // 4
		marcbTransformPoint(t, +hx, -hy, +hz), // 5
		marcbTransformPoint(t, +hx, +hy, +hz), // 6
		marcbTransformPoint(t, -hx, +hy, +hz), // 7
	}
	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom
	marcbAddQuad(s, c[4], c[5], c[6], c[7], sx, sy)
	marcbAddQuad(s, c[1], c[0], c[3], c[2], sx, sy)
	marcbAddQuad(s, c[5], c[1], c[2], c[6], sz, sy)
	marcbAddQuad(s, c[0], c[4], c[7], c[3], sz, sy)
	marcbAddQuad(s, c[7], c[6], c[2], c[3], sx, sz)
	marcbAddQuad(s, c[0], c[1], c[5], c[4], sx, sz)
}

func marcbAddCurvedScreen(s *marcbSubmesh, t marcbTransform, w, h, bulge float64, segsU, segsV int) {
	if segsU < 2 || segsV < 2 || w <= 1e-4 || h <= 1e-4 {
		return
	}
	base := uint32(len(s.positions))
	for iv := 0; iv <= segsV; iv++ {
		vf := float64(iv) / float64(segsV)
		vn := vf*2.0 - 1.0 // -1 .. +1
		ly := vn * h * 0.5
		for iu := 0; iu <= segsU; iu++ {
			uf := float64(iu) / float64(segsU)
			un := uf*2.0 - 1.0 // -1 .. +1
			lx := un * w * 0.5

			// Smooth parabolic/spherical CRT dome bulge: max at center, 0 at corners.
			r2 := un*un*0.55 + vn*vn*0.45
			lz := bulge * math.Max(0, 1.0-r2)

			// Partial derivatives for exact outward normal.
			dzdx := -bulge * 1.10 * un / (w * 0.5)
			dzdy := -bulge * 0.90 * vn / (h * 0.5)
			nLocal := marcbTransformDir(t, -dzdx, -dzdy, 1.0)

			s.positions = append(s.positions, marcbTransformPoint(t, lx, ly, lz))
			s.normals = append(s.normals, nLocal)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}
	stride := uint32(segsU + 1)
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			i0 := base + uint32(iv)*stride + uint32(iu)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

func marcbAddExtrudedProfileX(s *marcbSubmesh, profile [][2]float64, x0, x1 float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}
	// Ensure CCW winding in (z, y) plane.
	area := 0.0
	for i := 0; i < n; i++ {
		a := profile[i]
		b := profile[(i+1)%n]
		area += a[0]*b[1] - b[0]*a[1]
	}
	poly := make([][2]float64, n)
	copy(poly, profile)
	if area < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			poly[i], poly[j] = poly[j], poly[i]
		}
	}

	// Perimeter quads around the silhouette.
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		p0 := math3d.Vec3{X: float32(x0), Y: float32(a[1]), Z: float32(a[0])}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(a[1]), Z: float32(a[0])}
		p2 := math3d.Vec3{X: float32(x1), Y: float32(b[1]), Z: float32(b[0])}
		p3 := math3d.Vec3{X: float32(x0), Y: float32(b[1]), Z: float32(b[0])}
		edgeLen := math.Hypot(b[0]-a[0], b[1]-a[1])
		marcbAddQuad(s, p0, p1, p2, p3, x1-x0, edgeLen)
	}

	// Ear-clipping triangulation for concave side-panel caps.
	tris := marcbTriangulate2D(poly)
	if len(tris) == 0 {
		return
	}

	// Compute UV bounding box in (z, y).
	minZ, maxZ := poly[0][0], poly[0][0]
	minY, maxY := poly[0][1], poly[0][1]
	for _, pt := range poly {
		if pt[0] < minZ {
			minZ = pt[0]
		}
		if pt[0] > maxZ {
			maxZ = pt[0]
		}
		if pt[1] < minY {
			minY = pt[1]
		}
		if pt[1] > maxY {
			maxY = pt[1]
		}
	}
	spanZ := math.Max(maxZ-minZ, 1e-4)
	spanY := math.Max(maxY-minY, 1e-4)

	// -X cap (normal = (-1, 0, 0)): (z, y) CCW gives outward -X when reversed.
	baseL := uint32(len(s.positions))
	for _, pt := range poly {
		s.positions = append(s.positions, math3d.Vec3{X: float32(x0), Y: float32(pt[1]), Z: float32(pt[0])})
		s.normals = append(s.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
		s.uvs = append(s.uvs, math3d.Vec2{X: float32((pt[0] - minZ) / spanZ), Y: float32((pt[1] - minY) / spanY)})
	}
	for i := 0; i < len(tris); i += 3 {
		s.indices = append(s.indices, baseL+uint32(tris[i]), baseL+uint32(tris[i+1]), baseL+uint32(tris[i+2]))
	}

	// +X cap (normal = (+1, 0, 0)).
	baseR := uint32(len(s.positions))
	for _, pt := range poly {
		s.positions = append(s.positions, math3d.Vec3{X: float32(x1), Y: float32(pt[1]), Z: float32(pt[0])})
		s.normals = append(s.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
		s.uvs = append(s.uvs, math3d.Vec2{X: float32((pt[0] - minZ) / spanZ), Y: float32((pt[1] - minY) / spanY)})
	}
	for i := 0; i < len(tris); i += 3 {
		s.indices = append(s.indices, baseR+uint32(tris[i]), baseR+uint32(tris[i+2]), baseR+uint32(tris[i+1]))
	}
}

func marcbTriangulate2D(poly [][2]float64) []int {
	n := len(poly)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := 0; i < n; i++ {
		idx[i] = i
	}
	tris := make([]int, 0, (n-2)*3)
	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		earFound := false
		m := len(idx)
		for i := 0; i < m; i++ {
			ia := idx[(i+m-1)%m]
			ib := idx[i]
			ic := idx[(i+1)%m]
			a, b, c := poly[ia], poly[ib], poly[ic]
			if marcbCross2D(a, b, c) <= 1e-9 {
				continue
			}
			contains := false
			for j := 0; j < m; j++ {
				ip := idx[j]
				if ip == ia || ip == ib || ip == ic {
					continue
				}
				if marcbPointInTri2D(poly[ip], a, b, c) {
					contains = true
					break
				}
			}
			if !contains {
				tris = append(tris, ia, ib, ic)
				idx = append(idx[:i], idx[i+1:]...)
				earFound = true
				break
			}
		}
		if !earFound {
			break
		}
	}
	if len(idx) == 3 {
		tris = append(tris, idx[0], idx[1], idx[2])
	}
	return tris
}

func marcbCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func marcbPointInTri2D(p, a, b, c [2]float64) bool {
	c1 := marcbCross2D(a, b, p)
	c2 := marcbCross2D(b, c, p)
	c3 := marcbCross2D(c, a, p)
	return c1 >= -1e-9 && c2 >= -1e-9 && c3 >= -1e-9
}

func marcbAddTubePath(s *marcbSubmesh, pts [][3]float64, radius float64, radialSegs int, closed bool) {
	if len(pts) < 2 || radialSegs < 3 || radius <= 1e-5 {
		return
	}
	n := len(pts)
	segCount := n - 1
	if closed {
		segCount = n
	}
	for i := 0; i < segCount; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		v0 := math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])}
		v1 := math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])}
		marcbAddCylinder(s, v0, v1, radius, radius, radialSegs, true, true)
		marcbAddSphere(s, p0[0], p0[1], p0[2], radius, radius, radius, radialSegs, 6)
	}
}

func marcbAddCylinder(s *marcbSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	axis := marcbSub(p1, p0)
	length := marcbLen(axis)
	if length < 1e-6 {
		return
	}
	dir := marcbScale(axis, 1.0/length)
	ref := math3d.Vec3{X: 1, Y: 0, Z: 0}
	if math.Abs(float64(dir.X)) > 0.85 {
		ref = math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	u := marcbNorm(marcbCross(dir, ref))
	v := marcbNorm(marcbCross(dir, u))

	base := uint32(len(s.positions))
	slope := float32((r0 - r1) / float64(length))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2 * math.Pi * uf
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := marcbAdd(marcbScale(u, ca), marcbScale(v, sa))
		n := marcbNorm(marcbAdd(radial, marcbScale(dir, slope)))

		q0 := marcbAdd(p0, marcbScale(radial, float32(r0)))
		q1 := marcbAdd(p1, marcbScale(radial, float32(r1)))
		s.positions = append(s.positions, q0, q1)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(uf), Y: 0}, math3d.Vec2{X: float32(uf), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-5 {
		n0 := marcbNeg(dir)
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, p0)
		s.normals = append(s.normals, n0)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := marcbAdd(marcbScale(u, ca), marcbScale(v, sa))
			s.positions = append(s.positions, marcbAdd(p0, marcbScale(radial, float32(r0))))
			s.normals = append(s.normals, n0)
			s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-5 {
		n1 := dir
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, p1)
		s.normals = append(s.normals, n1)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := marcbAdd(marcbScale(u, ca), marcbScale(v, sa))
			s.positions = append(s.positions, marcbAdd(p1, marcbScale(radial, float32(r1))))
			s.normals = append(s.normals, n1)
			s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func marcbAddSphere(s *marcbSubmesh, cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 3 || segsV < 2 {
		return
	}
	base := uint32(len(s.positions))
	for v := 0; v <= segsV; v++ {
		vf := float64(v) / float64(segsV)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for u := 0; u <= segsU; u++ {
			uf := float64(u) / float64(segsU)
			theta := uf * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			n := marcbNorm(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-4)),
				Y: float32(ny / math.Max(ry, 1e-4)),
				Z: float32(nz / math.Max(rz, 1e-4)),
			})
			s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}
	stride := uint32(segsU + 1)
	for v := 0; v < segsV; v++ {
		for u := 0; u < segsU; u++ {
			i0 := base + uint32(v)*stride + uint32(u)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.indices = append(s.indices, i0, i2, i1, i1, i2, i3)
		}
	}
}

func marcbAddQuad(s *marcbSubmesh, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	e1 := marcbSub(p1, p0)
	e2 := marcbSub(p3, p0)
	n := marcbCross(e1, e2)
	nl := marcbLen(n)
	if nl < 1e-6 {
		n = marcbCross(marcbSub(p2, p1), marcbSub(p0, p1))
		nl = marcbLen(n)
		if nl < 1e-6 {
			return
		}
	}
	n = marcbScale(n, 1.0/nl)
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	u, v := float32(uScale), float32(vScale)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: 0},
		math3d.Vec2{X: u, Y: v},
		math3d.Vec2{X: 0, Y: v},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func marcbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func marcbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func marcbScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func marcbNeg(a math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: -a.X, Y: -a.Y, Z: -a.Z}
}

func marcbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func marcbLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func marcbNorm(a math3d.Vec3) math3d.Vec3 {
	l := marcbLen(a)
	if l < 1e-6 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return marcbScale(a, 1.0/l)
}

func marcbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func marcbClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
