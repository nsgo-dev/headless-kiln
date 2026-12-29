package meshho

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
	mhvrbDefaultStyle = "cyberpunk"
	mhvrbDefaultSkids = true
	mhvrbDefaultLit   = true
	mhvrbDefaultSeed  = int64(1)

	mhvrbMinLength = 1.8
	mhvrbMaxLength = 6.0
	mhvrbMinWidth  = 0.6
	mhvrbMaxWidth  = 2.5
	mhvrbMinHeight = 0.6
	mhvrbMaxHeight = 2.2
)

var MeshhoverbikeCommand = &clikit.Command{
	Name:    "meshhoverbike",
	Summary: "Generate procedural sci-fi and cyberpunk hoverbike speeder GLBs (cyberpunk, recon, wasteland)",
	Define:  mhvrbDefine,
}

type mhvrbOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Material string
	Skids    bool
	Lit      bool
	Seed     int64
}

type mhvrbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Skids     bool       `json:"skids"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhvrbResult struct {
	clikit.Result
	mhvrbReport
}

func mhvrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		material string
		skids    bool
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhvrbDefaultStyle, "hoverbike `style`: cyberpunk, recon, or wasteland")
	fs.Float64Var(&length, "length", 0, "overall speeder `length` in meters (0 uses style default; else in [1.8, 6.0])")
	fs.Float64Var(&width, "width", 0, "overall speeder `width` in meters (0 uses style default; else in [0.6, 2.5])")
	fs.Float64Var(&height, "height", 0, "overall speeder `height` in meters (0 uses style default; else in [0.6, 2.2])")
	fs.StringVar(&material, "material", "", "material `preset`: carbon, desert, rust, chrome, matte, or neon (empty uses style default)")
	fs.BoolVar(&skids, "skids", mhvrbDefaultSkids, "deploy retractable landing skids (false retracts skids into underbelly)")
	fs.BoolVar(&lit, "lit", mhvrbDefaultLit, "enable glowing plasma vents, anti-grav repulsor rings, headlights, and HUD")
	fs.Int64Var(&seed, "seed", mhvrbDefaultSeed, "deterministic PRNG `seed` for panel, vent, and greeble variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hoverbike takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hoverbike needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhvrbValidStyle(style) {
			return clikit.Usagef("-style must be cyberpunk, recon, or wasteland, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mhvrbValidMaterial(material) {
			return clikit.Usagef("-material must be carbon, desert, rust, chrome, matte, or neon, got %q", material)
		}

		if !mhvrbIsFinite(length) || length < 0 || (length > 0 && (length < mhvrbMinLength || length > mhvrbMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mhvrbMinLength, mhvrbMaxLength, length)
		}
		if !mhvrbIsFinite(width) || width < 0 || (width > 0 && (width < mhvrbMinWidth || width > mhvrbMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mhvrbMinWidth, mhvrbMaxWidth, width)
		}
		if !mhvrbIsFinite(height) || height < 0 || (height > 0 && (height < mhvrbMinHeight || height > mhvrbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mhvrbMinHeight, mhvrbMaxHeight, height)
		}

		opts := mhvrbOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Material: material,
			Skids:    skids,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mhvrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhvrbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhoverbike"},
			mhvrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, skids=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Skids, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhvrbValidStyle(s string) bool {
	switch s {
	case "cyberpunk", "recon", "wasteland":
		return true
	default:
		return false
	}
}

func mhvrbValidMaterial(m string) bool {
	switch m {
	case "carbon", "desert", "rust", "chrome", "matte", "neon":
		return true
	default:
		return false
	}
}

func mhvrbResolveOptions(opts mhvrbOptions) (mhvrbOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhvrbDefaultStyle
	}
	if !mhvrbValidStyle(style) {
		return mhvrbOptions{}, fmt.Errorf("gen mesh hoverbike: unsupported style %q", opts.Style)
	}
	opts.Style = style

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		switch style {
		case "cyberpunk":
			mat = "carbon"
		case "recon":
			mat = "desert"
		case "wasteland":
			mat = "rust"
		}
	}
	if !mhvrbValidMaterial(mat) {
		return mhvrbOptions{}, fmt.Errorf("gen mesh hoverbike: unsupported material %q", opts.Material)
	}
	opts.Material = mat

	defL, defW, defH := 3.4, 1.15, 1.12
	switch style {
	case "recon":
		defL, defW, defH = 3.6, 1.25, 1.20
	case "wasteland":
		defL, defW, defH = 3.5, 1.30, 1.25
	}

	if opts.Length == 0 {
		opts.Length = defL
	}
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Height == 0 {
		opts.Height = defH
	}

	if !mhvrbIsFinite(opts.Length) || opts.Length < mhvrbMinLength || opts.Length > mhvrbMaxLength {
		return mhvrbOptions{}, fmt.Errorf("gen mesh hoverbike: length out of range: %v", opts.Length)
	}
	if !mhvrbIsFinite(opts.Width) || opts.Width < mhvrbMinWidth || opts.Width > mhvrbMaxWidth {
		return mhvrbOptions{}, fmt.Errorf("gen mesh hoverbike: width out of range: %v", opts.Width)
	}
	if !mhvrbIsFinite(opts.Height) || opts.Height < mhvrbMinHeight || opts.Height > mhvrbMaxHeight {
		return mhvrbOptions{}, fmt.Errorf("gen mesh hoverbike: height out of range: %v", opts.Height)
	}
	return opts, nil
}

type mhvrbMaterials struct {
	body   *mhvrbSubmesh
	frame  *mhvrbSubmesh
	metal  *mhvrbSubmesh
	accent *mhvrbSubmesh
	saddle *mhvrbSubmesh
	glass  *mhvrbSubmesh
	plasma *mhvrbSubmesh
	lights *mhvrbSubmesh
}

func mhvrbBuild(rawOpts mhvrbOptions) (*scenemodel.Built, mhvrbReport, error) {
	opts, err := mhvrbResolveOptions(rawOpts)
	if err != nil {
		return nil, mhvrbReport{}, err
	}

	mats := &mhvrbMaterials{
		body:   &mhvrbSubmesh{},
		frame:  &mhvrbSubmesh{},
		metal:  &mhvrbSubmesh{},
		accent: &mhvrbSubmesh{},
		saddle: &mhvrbSubmesh{},
		glass:  &mhvrbSubmesh{},
		plasma: &mhvrbSubmesh{},
		lights: &mhvrbSubmesh{},
	}
	rng := mhvrbNewRNG(opts.Seed)

	switch opts.Style {
	case "cyberpunk":
		mhvrbBuildCyberpunk(opts, rng, mats)
	case "recon":
		mhvrbBuildRecon(opts, rng, mats)
	case "wasteland":
		mhvrbBuildWasteland(opts, rng, mats)
	}

	mhvrbGroundAssembly(mats)

	matDefs := mhvrbMaterialDefs(opts.Material, opts.Lit, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hoverbike")
	if err := root.AddChild(node); err != nil {
		return nil, mhvrbReport{}, fmt.Errorf("gen mesh hoverbike: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hoverbike": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hoverbike",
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

	rep := mhvrbReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Length:    opts.Length,
		Width:     opts.Width,
		Height:    opts.Height,
		Skids:     opts.Skids,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhvrbCleanVec3(bMin),
		BoundsMax: mhvrbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhvrbWriteGLB(outPath string, opts mhvrbOptions) (mhvrbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhvrbReport{}, errors.New("gen mesh hoverbike: output path is required")
	}
	built, rep, err := mhvrbBuild(opts)
	if err != nil {
		return mhvrbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhvrbReport{}, fmt.Errorf("gen mesh hoverbike: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhvrbReport{}, fmt.Errorf("gen mesh hoverbike: mkdir: %w", err)
	}
	if err := mhvrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhvrbReport{}, fmt.Errorf("gen mesh hoverbike: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mhvrbMatDef struct {
	sub *mhvrbSubmesh
	mat scenemodel.Material
}

func mhvrbMaterialDefs(preset string, lit bool, mats *mhvrbMaterials) []mhvrbMatDef {
	// Default preset: carbon (glossy carbon-obsidian fairing, crimson accent, cyan plasma).
	bodyColor := math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0}
	bodyRough := float32(0.22)
	bodyMetal := float32(0.32)
	bodyClearcoat := float32(0.75)

	frameColor := math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0}
	frameRough := float32(0.42)
	frameMetal := float32(0.78)

	metalColor := math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.80, W: 1.0}
	metalRough := float32(0.24)
	metalMetal := float32(0.92)

	accentColor := math3d.Vec4{X: 0.90, Y: 0.12, Z: 0.28, W: 1.0}
	accentRough := float32(0.28)
	accentMetal := float32(0.25)

	saddleColor := math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.12, W: 1.0}
	saddleRough := float32(0.72)

	glassColor := math3d.Vec4{X: 0.06, Y: 0.22, Z: 0.32, W: 1.0}

	plasmaBase := math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.22, W: 1.0}
	plasmaEmissive := math3d.Vec3{}
	lightsBase := math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0}
	lightsEmissive := math3d.Vec3{}

	if lit {
		plasmaBase = math3d.Vec4{X: 0.22, Y: 0.92, Z: 1.00, W: 1.0}
		plasmaEmissive = math3d.Vec3{X: 0.45, Y: 2.60, Z: 3.40}
		lightsBase = math3d.Vec4{X: 0.92, Y: 0.97, Z: 1.00, W: 1.0}
		lightsEmissive = math3d.Vec3{X: 2.80, Y: 3.00, Z: 3.40}
	}

	switch preset {
	case "desert":
		bodyColor = math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.42, W: 1.0}
		bodyRough = 0.62
		bodyMetal = 0.14
		bodyClearcoat = 0.04
		frameColor = math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.20, W: 1.0}
		frameRough = 0.55
		frameMetal = 0.68
		metalColor = math3d.Vec4{X: 0.46, Y: 0.48, Z: 0.50, W: 1.0}
		metalRough = 0.36
		metalMetal = 0.85
		accentColor = math3d.Vec4{X: 0.44, Y: 0.34, Z: 0.22, W: 1.0}
		accentRough = 0.70
		accentMetal = 0.08
		saddleColor = math3d.Vec4{X: 0.22, Y: 0.17, Z: 0.12, W: 1.0}
		glassColor = math3d.Vec4{X: 0.16, Y: 0.22, Z: 0.18, W: 1.0}
		if lit {
			plasmaBase = math3d.Vec4{X: 0.36, Y: 0.86, Z: 1.00, W: 1.0}
			plasmaEmissive = math3d.Vec3{X: 0.75, Y: 2.20, Z: 2.90}
			lightsBase = math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.62, W: 1.0}
			lightsEmissive = math3d.Vec3{X: 3.00, Y: 2.30, Z: 1.15}
		}
	case "rust":
		bodyColor = math3d.Vec4{X: 0.52, Y: 0.25, Z: 0.14, W: 1.0}
		bodyRough = 0.78
		bodyMetal = 0.42
		bodyClearcoat = 0.0
		frameColor = math3d.Vec4{X: 0.16, Y: 0.14, Z: 0.13, W: 1.0}
		frameRough = 0.68
		frameMetal = 0.74
		metalColor = math3d.Vec4{X: 0.54, Y: 0.50, Z: 0.46, W: 1.0}
		metalRough = 0.48
		metalMetal = 0.82
		accentColor = math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.10, W: 1.0}
		accentRough = 0.64
		accentMetal = 0.18
		saddleColor = math3d.Vec4{X: 0.26, Y: 0.16, Z: 0.10, W: 1.0}
		glassColor = math3d.Vec4{X: 0.22, Y: 0.18, Z: 0.12, W: 1.0}
		if lit {
			plasmaBase = math3d.Vec4{X: 1.00, Y: 0.54, Z: 0.14, W: 1.0}
			plasmaEmissive = math3d.Vec3{X: 3.40, Y: 1.45, Z: 0.28}
			lightsBase = math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.46, W: 1.0}
			lightsEmissive = math3d.Vec3{X: 3.10, Y: 2.05, Z: 0.75}
		}
	case "chrome":
		bodyColor = math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.91, W: 1.0}
		bodyRough = 0.12
		bodyMetal = 0.96
		bodyClearcoat = 0.88
		frameColor = math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0}
		frameRough = 0.32
		frameMetal = 0.86
		metalColor = math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.96, W: 1.0}
		metalRough = 0.14
		metalMetal = 0.98
		accentColor = math3d.Vec4{X: 0.10, Y: 0.42, Z: 0.92, W: 1.0}
		accentRough = 0.20
		accentMetal = 0.55
		if lit {
			plasmaBase = math3d.Vec4{X: 0.30, Y: 0.78, Z: 1.00, W: 1.0}
			plasmaEmissive = math3d.Vec3{X: 0.60, Y: 2.25, Z: 3.50}
			lightsBase = math3d.Vec4{X: 0.95, Y: 0.98, Z: 1.00, W: 1.0}
			lightsEmissive = math3d.Vec3{X: 3.00, Y: 3.10, Z: 3.40}
		}
	case "matte":
		bodyColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0}
		bodyRough = 0.74
		bodyMetal = 0.18
		bodyClearcoat = 0.0
		frameColor = math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0}
		frameRough = 0.58
		frameMetal = 0.72
		metalColor = math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.52, W: 1.0}
		metalRough = 0.38
		metalMetal = 0.86
		accentColor = math3d.Vec4{X: 0.92, Y: 0.32, Z: 0.08, W: 1.0}
		accentRough = 0.48
		accentMetal = 0.14
		if lit {
			plasmaBase = math3d.Vec4{X: 0.55, Y: 0.40, Z: 1.00, W: 1.0}
			plasmaEmissive = math3d.Vec3{X: 1.45, Y: 0.95, Z: 3.30}
			lightsBase = math3d.Vec4{X: 0.94, Y: 0.96, Z: 1.00, W: 1.0}
			lightsEmissive = math3d.Vec3{X: 2.90, Y: 3.00, Z: 3.20}
		}
	case "neon":
		bodyColor = math3d.Vec4{X: 0.09, Y: 0.08, Z: 0.22, W: 1.0}
		bodyRough = 0.18
		bodyMetal = 0.42
		bodyClearcoat = 0.92
		frameColor = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.20, W: 1.0}
		frameRough = 0.36
		frameMetal = 0.82
		accentColor = math3d.Vec4{X: 0.96, Y: 0.16, Z: 0.72, W: 1.0}
		accentRough = 0.22
		accentMetal = 0.20
		if lit {
			plasmaBase = math3d.Vec4{X: 0.16, Y: 0.98, Z: 0.92, W: 1.0}
			plasmaEmissive = math3d.Vec3{X: 0.35, Y: 3.10, Z: 2.95}
			lightsBase = math3d.Vec4{X: 1.00, Y: 0.28, Z: 0.82, W: 1.0}
			lightsEmissive = math3d.Vec3{X: 3.20, Y: 0.65, Z: 2.45}
		}
	}

	return []mhvrbMatDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:               "hoverbike_body",
				BaseColor:          bodyColor,
				Roughness:          bodyRough,
				Metallic:           bodyMetal,
				Clearcoat:          bodyClearcoat,
				ClearcoatRoughness: 0.16,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "hoverbike_frame",
				BaseColor: frameColor,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "hoverbike_metal",
				BaseColor: metalColor,
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "hoverbike_accent",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: mats.saddle,
			mat: scenemodel.Material{
				Name:      "hoverbike_saddle",
				BaseColor: saddleColor,
				Roughness: saddleRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:               "hoverbike_glass",
				BaseColor:          glassColor,
				Roughness:          0.08,
				Metallic:           0.14,
				Clearcoat:          0.95,
				ClearcoatRoughness: 0.05,
			},
		},
		{
			sub: mats.plasma,
			mat: scenemodel.Material{
				Name:      "hoverbike_plasma",
				BaseColor: plasmaBase,
				Emissive:  plasmaEmissive,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.lights,
			mat: scenemodel.Material{
				Name:      "hoverbike_lights",
				BaseColor: lightsBase,
				Emissive:  lightsEmissive,
				Roughness: 0.14,
				Metallic:  0.04,
			},
		},
	}
}

// ============================================================================
// Style 1: Sleek Cyberpunk Street Speeder Hoverbike
// ============================================================================

func mhvrbBuildCyberpunk(opts mhvrbOptions, rng *mhvrbRNG, mats *mhvrbMaterials) {
	L := opts.Length
	W := opts.Width
	H := opts.Height

	// Hull vertical datum: higher when landing skids are deployed.
	baseY := H * 0.24
	if opts.Skids {
		baseY = H * 0.34
	}
	deckY := baseY + H*0.26

	// 1. Streamlined needle-nose sculpted fuselage along Z (+Z forward, -Z rear).
	stations := []mhvrbZStation{
		{z: -L * 0.44, cy: deckY + H*0.04, rx: W * 0.14, ry: H * 0.08},
		{z: -L * 0.34, cy: deckY + H*0.02, rx: W * 0.24, ry: H * 0.14},
		{z: -L * 0.16, cy: deckY - H*0.02, rx: W * 0.26, ry: H * 0.16},
		{z: L * 0.04, cy: deckY + H*0.01, rx: W * 0.28, ry: H * 0.18},
		{z: L * 0.20, cy: deckY + H*0.05, rx: W * 0.25, ry: H * 0.17},
		{z: L * 0.34, cy: deckY + H*0.02, rx: W * 0.16, ry: H * 0.12},
		{z: L * 0.46, cy: deckY - H*0.02, rx: W * 0.06, ry: H * 0.05},
	}
	mhvrbAddZLoft(mats.body, stations, 20, true, true)

	// Underbelly armored spine keel & side aero intake fairings.
	mhvrbAddBox(mats.frame, mhvrbV3(0, baseY+H*0.06, -L*0.02), mhvrbV3(W*0.30, H*0.10, L*0.64))
	for _, side := range []float64{-1, 1} {
		// Sculpted side cowling cheek with air intake recess.
		mhvrbAddOrientedBox(mats.body,
			mhvrbV3(side*W*0.27, deckY-H*0.01, L*0.08),
			mhvrbV3(1, 0, -side*0.18), mhvrbV3(0, 1, 0),
			W*0.06, H*0.11, L*0.28)
		// Glowing accent light strip along side fairing.
		mhvrbAddOrientedBox(mats.accent,
			mhvrbV3(side*W*0.32, deckY+H*0.02, L*0.07),
			mhvrbV3(1, 0, -side*0.18), mhvrbV3(0, 1, 0),
			W*0.015, H*0.022, L*0.24)
		// Metallic intake duct lip.
		mhvrbAddBox(mats.metal, mhvrbV3(side*W*0.25, deckY-H*0.02, L*0.23), mhvrbV3(W*0.09, H*0.10, L*0.04))
		// Rider footpeg & heel guard.
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*W*0.18, baseY+H*0.08, -L*0.06),
			mhvrbV3(side*W*0.34, baseY+H*0.06, -L*0.06),
			W*0.020, W*0.018, 10, true, true)
	}

	// 2. Twin forward outrigger steering vanes + dual recessed LED headlights.
	mhvrbBuildOutriggerVanes(mats, "cyberpunk", L, W, H, deckY, rng)

	// 3. Sculpted racing saddle, spine cowl, clip-on handlebars, and holographic HUD.
	mhvrbBuildCockpitAndHUD(mats, "cyberpunk", L, W, H, deckY, rng)

	// 4. Downward anti-grav repulsor rings (fore & aft underbelly).
	mhvrbBuildRepulsorRings(mats, "cyberpunk", L, W, H, baseY)

	// 5. Rear twin vectoring turbine thrusters with glowing plasma vents & swept tail fins.
	mhvrbBuildTwinThrusters(mats, "cyberpunk", L, W, H, deckY, rng)

	// Swept twin tail stabilizers + glowing rear brake bar.
	for _, side := range []float64{-1, 1} {
		mhvrbAddOrientedBox(mats.body,
			mhvrbV3(side*W*0.22, deckY+H*0.16, -L*0.37),
			mhvrbV3(0.92, side*0.39, 0), mhvrbV3(-side*0.39, 0.92, 0),
			W*0.022, H*0.14, L*0.16)
		mhvrbAddOrientedBox(mats.accent,
			mhvrbV3(side*W*0.26, deckY+H*0.22, -L*0.40),
			mhvrbV3(0.92, side*0.39, 0), mhvrbV3(-side*0.39, 0.92, 0),
			W*0.012, H*0.05, L*0.12)
	}
	mhvrbAddBox(mats.lights, mhvrbV3(0, deckY+H*0.11, -L*0.44), mhvrbV3(W*0.26, H*0.025, L*0.02))

	// 6. Retractable landing skids (deployed vs retracted).
	mhvrbBuildLandingSkids(mats, "cyberpunk", L, W, H, baseY, opts.Skids)

	// 7. Seed-driven micro-greebles: recessed cooling louver ribs along rear dorsal spine.
	louverCount := 3 + int(rng.Float64()*3)
	for i := 0; i < louverCount; i++ {
		z := -L*0.26 - float64(i)*L*0.032
		mhvrbAddBox(mats.metal, mhvrbV3(0, deckY+H*0.15, z), mhvrbV3(W*0.16, H*0.016, L*0.014))
	}
}

// ============================================================================
// Style 2: Military Recon Desert Speeder Bike
// ============================================================================

func mhvrbBuildRecon(opts mhvrbOptions, rng *mhvrbRNG, mats *mhvrbMaterials) {
	L := opts.Length
	W := opts.Width
	H := opts.Height

	baseY := H * 0.25
	if opts.Skids {
		baseY = H * 0.36
	}
	deckY := baseY + H*0.25

	// 1. Utilitarian armored faceted fuselage core.
	stations := []mhvrbZStation{
		{z: -L * 0.42, cy: deckY + H*0.03, rx: W * 0.18, ry: H * 0.11},
		{z: -L * 0.28, cy: deckY + H*0.01, rx: W * 0.23, ry: H * 0.15},
		{z: -L * 0.08, cy: deckY - H*0.01, rx: W * 0.24, ry: H * 0.16},
		{z: L * 0.12, cy: deckY + H*0.02, rx: W * 0.22, ry: H * 0.15},
		{z: L * 0.26, cy: deckY + H*0.00, rx: W * 0.14, ry: H * 0.11},
	}
	mhvrbAddZLoft(mats.body, stations, 10, true, true)

	// Armored central chassis spine & side desert armor plates.
	mhvrbAddBox(mats.frame, mhvrbV3(0, baseY+H*0.07, -L*0.04), mhvrbV3(W*0.32, H*0.12, L*0.66))
	for _, side := range []float64{-1, 1} {
		// Sloped side armor skirt.
		mhvrbAddOrientedBox(mats.body,
			mhvrbV3(side*W*0.25, deckY-H*0.01, L*0.04),
			mhvrbV3(0.95, -side*0.30, 0), mhvrbV3(side*0.30, 0.95, 0),
			W*0.04, H*0.12, L*0.30)
		// Tactical canvas/leather saddlebag pannier on rear flanks.
		mhvrbAddBox(mats.accent, mhvrbV3(side*W*0.28, deckY+H*0.02, -L*0.23), mhvrbV3(W*0.12, H*0.16, L*0.20))
		mhvrbAddBox(mats.frame, mhvrbV3(side*W*0.29, deckY+H*0.08, -L*0.23), mhvrbV3(W*0.13, H*0.022, L*0.04))
		// Heavy foot stirrup.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*W*0.16, baseY+H*0.08, -L*0.05),
			mhvrbV3(side*W*0.34, baseY+H*0.06, -L*0.05),
			W*0.022, W*0.020, 8, true, true)
	}

	// Forward optical sensor pod / laser rangefinder under nose brow.
	mhvrbAddCylinder(mats.frame,
		mhvrbV3(0, deckY-H*0.04, L*0.22),
		mhvrbV3(0, deckY-H*0.04, L*0.34),
		W*0.065, W*0.055, 12, true, true)
	mhvrbAddEllipsoid(mats.glass, mhvrbV3(0, deckY-H*0.04, L*0.345), W*0.045, W*0.045, W*0.028, 12, 8)

	// 2. Elongated military twin forward outrigger steering vanes + armored floodlights.
	mhvrbBuildOutriggerVanes(mats, "recon", L, W, H, deckY, rng)

	// 3. Upright scout saddle, rear cargo rack, comms whip antenna, braced handlebars & HUD scope.
	mhvrbBuildCockpitAndHUD(mats, "recon", L, W, H, deckY, rng)

	// Rear tubular cargo rack + seed-varied comms whip antenna.
	mhvrbAddBox(mats.frame, mhvrbV3(0, deckY+H*0.17, -L*0.33), mhvrbV3(W*0.32, H*0.025, L*0.16))
	antLean := -0.10 - rng.Float64()*0.12
	antH := H * (0.42 + rng.Float64()*0.14)
	mhvrbAddCylinder(mats.metal,
		mhvrbV3(-W*0.14, deckY+H*0.18, -L*0.39),
		mhvrbV3(-W*0.14, deckY+H*0.18+antH, -L*0.39+antLean*L*0.30),
		W*0.012, W*0.005, 8, true, true)
	mhvrbAddSphere(mats.lights,
		mhvrbV3(-W*0.14, deckY+H*0.18+antH, -L*0.39+antLean*L*0.30),
		W*0.016, 8, 6)

	// 4. Armored downward anti-grav repulsor rings.
	mhvrbBuildRepulsorRings(mats, "recon", L, W, H, baseY)

	// 5. Rugged twin cylindrical rear turbine thrusters with exhaust baffles.
	mhvrbBuildTwinThrusters(mats, "recon", L, W, H, deckY, rng)

	// Tail warning beacon strip.
	mhvrbAddBox(mats.lights, mhvrbV3(0, deckY+H*0.12, -L*0.43), mhvrbV3(W*0.20, H*0.030, L*0.02))

	// 6. Heavy-duty retractable desert landing skids.
	mhvrbBuildLandingSkids(mats, "recon", L, W, H, baseY, opts.Skids)
}

// ============================================================================
// Style 3: Junkyard Wasteland Scrap Hover-Chopper
// ============================================================================

func mhvrbBuildWasteland(opts mhvrbOptions, rng *mhvrbRNG, mats *mhvrbMaterials) {
	L := opts.Length
	W := opts.Width
	H := opts.Height

	baseY := H * 0.25
	if opts.Skids {
		baseY = H * 0.36
	}
	deckY := baseY + H*0.26

	// 1. Exposed welded tubular pipe frame & salvage core.
	for _, side := range []float64{-1, 1} {
		// Upper & lower frame rails.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*W*0.14, baseY+H*0.10, -L*0.38),
			mhvrbV3(side*W*0.12, baseY+H*0.16, L*0.26),
			W*0.026, W*0.024, 10, true, true)
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*W*0.16, deckY+H*0.08, -L*0.34),
			mhvrbV3(side*W*0.14, deckY+H*0.16, L*0.20),
			W*0.024, W*0.022, 10, true, true)
		// Diagonal truss struts.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*W*0.14, baseY+H*0.10, -L*0.22),
			mhvrbV3(side*W*0.14, deckY+H*0.13, L*0.04),
			W*0.018, W*0.018, 8, true, true)
		// Welded footpeg bar.
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*W*0.14, baseY+H*0.10, L*0.02),
			mhvrbV3(side*W*0.34, baseY+H*0.08, L*0.04),
			W*0.022, W*0.020, 8, true, true)
	}
	// Core engine block & armored radiator belly.
	mhvrbAddBox(mats.frame, mhvrbV3(0, deckY-H*0.02, -L*0.04), mhvrbV3(W*0.28, H*0.24, L*0.48))
	// Exposed cylindrical fuel/plasma tank mounted forward of rider.
	mhvrbAddCylinder(mats.body,
		mhvrbV3(0, deckY+H*0.14, L*0.02),
		mhvrbV3(0, deckY+H*0.19, L*0.22),
		W*0.13, W*0.11, 14, true, true)
	mhvrbAddTorus(mats.metal, mhvrbV3(0, deckY+H*0.165, L*0.12), mhvrbV3(0, 0.24, 0.97), W*0.125, W*0.014, 14, 8)

	// Bolted asymmetrical scrap armor plates (seed-varied tilt/placement).
	for _, side := range []float64{-1, 1} {
		jitterZ := (rng.Float64() - 0.5) * L * 0.04
		jitterY := (rng.Float64() - 0.5) * H * 0.03
		mhvrbAddOrientedBox(mats.body,
			mhvrbV3(side*W*0.22, deckY+H*0.02+jitterY, L*0.06+jitterZ),
			mhvrbV3(0.94, -side*0.34, 0), mhvrbV3(side*0.34, 0.94, 0),
			W*0.028, H*0.14, L*0.22)
		// Hazard-painted patched scrap fender plate.
		mhvrbAddOrientedBox(mats.accent,
			mhvrbV3(side*W*0.24, deckY+H*0.06-jitterY, -L*0.18-jitterZ),
			mhvrbV3(0.96, side*0.26, 0), mhvrbV3(-side*0.26, 0.96, 0),
			W*0.022, H*0.10, L*0.18)
	}
	// Exposed side pressurized canister & copper conduit pipe on right flank.
	mhvrbAddCylinder(mats.accent,
		mhvrbV3(W*0.24, deckY-H*0.05, -L*0.04),
		mhvrbV3(W*0.24, deckY-H*0.05, L*0.14),
		W*0.052, W*0.052, 12, true, true)
	mhvrbAddCylinder(mats.metal,
		mhvrbV3(-W*0.22, deckY-H*0.04, -L*0.20),
		mhvrbV3(-W*0.24, deckY+H*0.04, L*0.12),
		W*0.022, W*0.022, 8, true, true)

	// 2. Jagged twin forward outrigger steering forks with spiked bumper & salvaged headlights.
	mhvrbBuildOutriggerVanes(mats, "wasteland", L, W, H, deckY, rng)

	// 3. Stitched chopper saddle with tall welded sissy-bar backrest, tall riser handlebars & CRT HUD.
	mhvrbBuildCockpitAndHUD(mats, "wasteland", L, W, H, deckY, rng)

	// Tall welded sissy-bar backrest behind saddle.
	for _, side := range []float64{-1, 1} {
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*W*0.12, deckY+H*0.12, -L*0.28),
			mhvrbV3(side*W*0.10, deckY+H*0.44, -L*0.36),
			W*0.018, W*0.016, 8, true, true)
	}
	mhvrbAddCylinder(mats.metal,
		mhvrbV3(-W*0.10, deckY+H*0.44, -L*0.36),
		mhvrbV3(W*0.10, deckY+H*0.44, -L*0.36),
		W*0.016, W*0.016, 8, true, true)
	mhvrbAddOrientedBox(mats.saddle,
		mhvrbV3(0, deckY+H*0.32, -L*0.33),
		mhvrbV3(1, 0, 0), mhvrbV3(0, 0.96, -0.28),
		W*0.11, H*0.08, L*0.03)

	// 4. Exposed industrial heavy-coil downward anti-grav repulsor rings.
	mhvrbBuildRepulsorRings(mats, "wasteland", L, W, H, baseY)

	// 5. Oversized salvaged twin turbine thrusters with side exhaust stacks.
	mhvrbBuildTwinThrusters(mats, "wasteland", L, W, H, deckY, rng)

	// Salvaged rear brake lamp.
	mhvrbAddCylinder(mats.metal,
		mhvrbV3(0, deckY+H*0.16, -L*0.36),
		mhvrbV3(0, deckY+H*0.16, -L*0.41),
		W*0.048, W*0.044, 10, true, true)
	mhvrbAddEllipsoid(mats.lights, mhvrbV3(0, deckY+H*0.16, -L*0.415), W*0.038, W*0.038, W*0.020, 10, 8)

	// 6. Rugged bolted retractable landing skids.
	mhvrbBuildLandingSkids(mats, "wasteland", L, W, H, baseY, opts.Skids)
}

// ============================================================================
// Shared Sub-Assemblies (Outrigger Vanes, Cockpit/HUD, Repulsors, Thrusters, Skids)
// ============================================================================

func mhvrbBuildOutriggerVanes(mats *mhvrbMaterials, style string, L, W, H, deckY float64, rng *mhvrbRNG) {
	switch style {
	case "cyberpunk":
		// Sleek twin forward outrigger steering booms with swept canard vanes & LED headlights.
		for _, side := range []float64{-1, 1} {
			// Tapered aerodynamic boom arm extending from nose cheeks to +L*0.50.
			mhvrbAddOrientedBox(mats.body,
				mhvrbV3(side*W*0.24, deckY-H*0.01, L*0.36),
				mhvrbV3(1, 0, -side*0.14), mhvrbV3(0, 1, 0),
				W*0.048, H*0.052, L*0.19)
			// Horizontal outer steering vane blade.
			mhvrbAddOrientedBox(mats.body,
				mhvrbV3(side*W*0.36, deckY-H*0.02, L*0.44),
				mhvrbV3(0.95, side*0.30, 0), mhvrbV3(-side*0.30, 0.95, 0),
				W*0.11, H*0.018, L*0.12)
			// Vertical winglet tip fin + glowing accent edge.
			mhvrbAddOrientedBox(mats.accent,
				mhvrbV3(side*W*0.44, deckY+H*0.03, L*0.46),
				mhvrbV3(1, 0, 0), mhvrbV3(0, 0.94, 0.34),
				W*0.014, H*0.075, L*0.08)
			// Structural linkage strut to nose.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*W*0.12, deckY-H*0.03, L*0.36),
				mhvrbV3(side*W*0.24, deckY-H*0.02, L*0.44),
				W*0.018, W*0.015, 8, true, true)
			// Recessed twin forward LED headlights & clear lens bezel.
			mhvrbAddOrientedBox(mats.lights,
				mhvrbV3(side*W*0.15, deckY+H*0.02, L*0.39),
				mhvrbV3(1, 0, -side*0.28), mhvrbV3(0, 1, 0),
				W*0.055, H*0.022, L*0.025)
			mhvrbAddOrientedBox(mats.glass,
				mhvrbV3(side*W*0.15, deckY+H*0.02, L*0.405),
				mhvrbV3(1, 0, -side*0.28), mhvrbV3(0, 1, 0),
				W*0.058, H*0.026, L*0.008)
		}
	case "recon":
		// Classic elongated desert speeder twin steering booms + cross-brace + angled paddles.
		vanePitch := 0.22 + rng.Float64()*0.10
		for _, side := range []float64{-1, 1} {
			// Long tubular outrigger fork boom.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*W*0.18, deckY+H*0.01, L*0.16),
				mhvrbV3(side*W*0.22, deckY+H*0.03, L*0.50),
				W*0.030, W*0.022, 10, true, true)
			// Lower stabilizer rod.
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*W*0.15, deckY-H*0.06, L*0.18),
				mhvrbV3(side*W*0.22, deckY+H*0.01, L*0.46),
				W*0.016, W*0.014, 8, true, true)
			// Angled steering vane control paddle at boom tip.
			mhvrbAddOrientedBox(mats.body,
				mhvrbV3(side*W*0.32, deckY+H*0.04, L*0.48),
				mhvrbV3(math.Cos(vanePitch), side*math.Sin(vanePitch), 0),
				mhvrbV3(-side*math.Sin(vanePitch), math.Cos(vanePitch), 0),
				W*0.12, H*0.020, L*0.10)
			// Metallic steering actuator hinge.
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*W*0.22, deckY-H*0.01, L*0.48),
				mhvrbV3(side*W*0.22, deckY+H*0.07, L*0.48),
				W*0.020, W*0.020, 8, true, true)
			// Armored dual floodlight pods mounted on forward booms.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*W*0.19, deckY+H*0.07, L*0.26),
				mhvrbV3(side*W*0.19, deckY+H*0.07, L*0.34),
				W*0.044, W*0.046, 10, true, true)
			mhvrbAddEllipsoid(mats.lights, mhvrbV3(side*W*0.19, deckY+H*0.07, L*0.344), W*0.036, W*0.036, W*0.015, 10, 6)
		}
		// Forward tubular cross-brace linking the twin booms.
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(-W*0.22, deckY+H*0.02, L*0.42),
			mhvrbV3(W*0.22, deckY+H*0.02, L*0.42),
			W*0.016, W*0.016, 8, true, true)
	case "wasteland":
		// High-rake welded scrap chopper forks + mismatched steering vanes + bullbar + twin round headlights.
		for _, side := range []float64{-1, 1} {
			// Heavy raked front fork boom.
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*W*0.16, deckY+H*0.10, L*0.14),
				mhvrbV3(side*W*0.26, deckY-H*0.02, L*0.49),
				W*0.032, W*0.026, 10, true, true)
			// Secondary welded lower brace pipe.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*W*0.14, mhvrbClampY(deckY-H*0.14), L*0.14),
				mhvrbV3(side*W*0.24, deckY-H*0.03, L*0.44),
				W*0.022, W*0.020, 8, true, true)
			// Jagged bolted steering vane fin.
			tilt := 0.25 + (rng.Float64()-0.5)*0.12
			mhvrbAddOrientedBox(mats.body,
				mhvrbV3(side*W*0.37, deckY-H*0.01, L*0.45),
				mhvrbV3(math.Cos(tilt), side*math.Sin(tilt), 0),
				mhvrbV3(-side*math.Sin(tilt), math.Cos(tilt), 0),
				W*0.12, H*0.022, L*0.11)
			// Welded bumper spike at fork tip.
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*W*0.26, deckY-H*0.02, L*0.48),
				mhvrbV3(side*W*0.28, deckY-H*0.02, L*0.56),
				W*0.020, W*0.004, 8, true, true)
			// Salvaged round halogen headlight with protective cage bezel.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*W*0.14, deckY+H*0.12, L*0.22),
				mhvrbV3(side*W*0.14, deckY+H*0.12, L*0.30),
				W*0.056, W*0.060, 12, true, true)
			mhvrbAddEllipsoid(mats.lights, mhvrbV3(side*W*0.14, deckY+H*0.12, L*0.304), W*0.048, W*0.048, W*0.018, 12, 8)
			mhvrbAddTorus(mats.metal, mhvrbV3(side*W*0.14, deckY+H*0.12, L*0.302), mhvrbV3(0, 0, 1), W*0.058, W*0.008, 12, 6)
		}
		// Welded rebar bullbar across front forks.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(-W*0.26, deckY-H*0.02, L*0.44),
			mhvrbV3(W*0.26, deckY-H*0.02, L*0.44),
			W*0.020, W*0.020, 8, true, true)
	}
}

func mhvrbClampY(y float64) float64 {
	if y < 0.05 {
		return 0.05
	}
	return y
}

func mhvrbBuildCockpitAndHUD(mats *mhvrbMaterials, style string, L, W, H, deckY float64, rng *mhvrbRNG) {
	// Sculpted rider saddle along Z.
	seatZ := -L * 0.14
	seatY := deckY + H*0.16
	seatStations := []mhvrbZStation{
		{z: seatZ - L*0.13, cy: seatY + H*0.03, rx: W * 0.14, ry: H * 0.055},
		{z: seatZ - L*0.04, cy: seatY, rx: W * 0.17, ry: H * 0.052},
		{z: seatZ + L*0.06, cy: seatY + H*0.01, rx: W * 0.14, ry: H * 0.048},
		{z: seatZ + L*0.14, cy: seatY + H*0.05, rx: W * 0.10, ry: H * 0.040},
	}
	mhvrbAddZLoft(mats.saddle, seatStations, 14, true, true)

	// Side knee grip pads.
	for _, side := range []float64{-1, 1} {
		mhvrbAddBox(mats.saddle, mhvrbV3(side*W*0.18, deckY+H*0.10, L*0.02), mhvrbV3(W*0.032, H*0.075, L*0.14))
	}

	// Handlebars & Instrument HUD tailored by style.
	stemZ := L * 0.14
	stemTopY := deckY + H*0.30
	gripSpan := W * 0.36
	gripZ := stemZ - L*0.05
	gripY := stemTopY - H*0.02

	switch style {
	case "cyberpunk":
		// Low aggressive clip-on handlebars + aerodynamic smoked windscreen + floating holographic HUD.
		stemTopY = deckY + H*0.26
		gripY = stemTopY - H*0.02
		gripSpan = W * 0.34
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(0, deckY+H*0.14, stemZ+L*0.03),
			mhvrbV3(0, stemTopY, stemZ),
			W*0.034, W*0.028, 10, true, true)
		// Swept aerodynamic smoked windscreen visor.
		mhvrbAddOrientedBox(mats.glass,
			mhvrbV3(0, deckY+H*0.26, stemZ+L*0.08),
			mhvrbV3(1, 0, 0), mhvrbV3(0, 0.72, 0.69),
			W*0.18, H*0.12, L*0.014)
		// Floating holographic HUD emitter bezel + glowing telemetry display plane.
		mhvrbAddBox(mats.frame, mhvrbV3(0, stemTopY+H*0.01, stemZ+L*0.02), mhvrbV3(W*0.20, H*0.025, L*0.04))
		mhvrbAddOrientedBox(mats.lights,
			mhvrbV3(0, stemTopY+H*0.075, stemZ+L*0.02),
			mhvrbV3(1, 0, 0), mhvrbV3(0, 0.92, -0.39),
			W*0.17, H*0.055, L*0.008)
	case "recon":
		// Braced wide tactical handlebars with handguards + armored HUD console scope.
		stemTopY = deckY + H*0.34
		gripY = stemTopY + H*0.01
		gripSpan = W * 0.42
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(0, deckY+H*0.14, stemZ+L*0.02),
			mhvrbV3(0, stemTopY, stemZ),
			W*0.038, W*0.032, 10, true, true)
		// Crossbar brace between risers.
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(-gripSpan*0.65, gripY+H*0.03, gripZ+L*0.02),
			mhvrbV3(gripSpan*0.65, gripY+H*0.03, gripZ+L*0.02),
			W*0.012, W*0.012, 8, true, true)
		// Armored tactical HUD housing + screen + protective visor.
		mhvrbAddOrientedBox(mats.frame,
			mhvrbV3(0, stemTopY+H*0.05, stemZ+L*0.03),
			mhvrbV3(1, 0, 0), mhvrbV3(0, 0.86, -0.51),
			W*0.16, H*0.075, L*0.04)
		mhvrbAddOrientedBox(mats.lights,
			mhvrbV3(0, stemTopY+H*0.05, stemZ+L*0.008),
			mhvrbV3(1, 0, 0), mhvrbV3(0, 0.86, -0.51),
			W*0.13, H*0.050, L*0.008)
		mhvrbAddOrientedBox(mats.glass,
			mhvrbV3(0, stemTopY+H*0.12, stemZ+L*0.06),
			mhvrbV3(1, 0, 0), mhvrbV3(0, 0.82, 0.57),
			W*0.17, H*0.09, L*0.012)
		// Armored handguards at grip tips.
		for _, side := range []float64{-1, 1} {
			mhvrbAddBox(mats.body, mhvrbV3(side*gripSpan*0.92, gripY, gripZ+L*0.035), mhvrbV3(W*0.10, H*0.055, L*0.022))
		}
	case "wasteland":
		// Tall chopper riser handlebars + salvaged asymmetrical CRT/gauge HUD cluster.
		stemTopY = deckY + H*0.40
		gripY = stemTopY + H*0.04
		gripSpan = W * 0.44
		for _, side := range []float64{-1, 1} {
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*W*0.06, deckY+H*0.16, stemZ+L*0.02),
				mhvrbV3(side*W*0.08, stemTopY, stemZ),
				W*0.022, W*0.020, 8, true, true)
		}
		// Salvaged boxy CRT instrument cluster + round analog dial gauge.
		hudTilt := 0.12 + (rng.Float64()-0.5)*0.08
		mhvrbAddOrientedBox(mats.frame,
			mhvrbV3(-W*0.03, stemTopY-H*0.02, stemZ+L*0.04),
			mhvrbV3(math.Cos(hudTilt), math.Sin(hudTilt), 0),
			mhvrbV3(-math.Sin(hudTilt), math.Cos(hudTilt), 0),
			W*0.14, H*0.085, L*0.055)
		mhvrbAddOrientedBox(mats.lights,
			mhvrbV3(-W*0.03, stemTopY-H*0.02, stemZ+L*0.010),
			mhvrbV3(math.Cos(hudTilt), math.Sin(hudTilt), 0),
			mhvrbV3(-math.Sin(hudTilt), math.Cos(hudTilt), 0),
			W*0.11, H*0.060, L*0.008)
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(W*0.09, stemTopY-H*0.01, stemZ+L*0.05),
			mhvrbV3(W*0.09, stemTopY-H*0.01, stemZ+L*0.01),
			W*0.042, W*0.042, 10, true, true)
		mhvrbAddEllipsoid(mats.glass, mhvrbV3(W*0.09, stemTopY-H*0.01, stemZ+L*0.008), W*0.036, W*0.036, W*0.010, 10, 6)
	}

	// Left & right handlebar arms + knurled rubber throttle grips.
	for _, side := range []float64{-1, 1} {
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*W*0.04, stemTopY, stemZ),
			mhvrbV3(side*gripSpan*0.68, gripY, gripZ+L*0.02),
			W*0.018, W*0.016, 10, true, true)
		mhvrbAddCylinder(mats.saddle,
			mhvrbV3(side*gripSpan*0.66, gripY, gripZ+L*0.02),
			mhvrbV3(side*gripSpan, gripY-H*0.01, gripZ),
			W*0.024, W*0.022, 10, true, true)
	}
}

func mhvrbBuildRepulsorRings(mats *mhvrbMaterials, style string, L, W, H, baseY float64) {
	// Fore & aft downward anti-grav repulsor units under the hull.
	ringY := baseY + H*0.02
	positions := []struct {
		z      float64
		radius float64
	}{
		{z: L * 0.16, radius: W * 0.17},
		{z: -L * 0.18, radius: W * 0.21},
	}
	if style == "wasteland" {
		positions[0].radius = W * 0.19
		positions[1].radius = W * 0.23
	}

	for _, rp := range positions {
		// Outer armored annular shroud facing downward (-Y).
		mhvrbAddHollowRing(mats.frame,
			mhvrbV3(0, ringY, rp.z), mhvrbV3(0, 1, 0),
			rp.radius*1.05, rp.radius*0.76, H*0.09, 20)
		// Metallic inner emitter bezel ring.
		mhvrbAddTorus(mats.metal,
			mhvrbV3(0, ringY-H*0.035, rp.z), mhvrbV3(0, 1, 0),
			rp.radius*0.86, H*0.018, 20, 8)
		// Glowing downward anti-grav plasma repulsor ring & central emitter core.
		mhvrbAddTorus(mats.plasma,
			mhvrbV3(0, ringY-H*0.048, rp.z), mhvrbV3(0, 1, 0),
			rp.radius*0.68, H*0.020, 20, 8)
		mhvrbAddEllipsoid(mats.plasma,
			mhvrbV3(0, ringY-H*0.035, rp.z),
			rp.radius*0.30, H*0.025, rp.radius*0.30, 14, 8)
		// Cross stator vanes inside repulsor cavity.
		mhvrbAddBox(mats.metal, mhvrbV3(0, ringY-H*0.015, rp.z), mhvrbV3(rp.radius*1.40, H*0.018, H*0.020))
		mhvrbAddBox(mats.metal, mhvrbV3(0, ringY-H*0.015, rp.z), mhvrbV3(H*0.020, H*0.018, rp.radius*1.40))
	}
}

func mhvrbBuildTwinThrusters(mats *mhvrbMaterials, style string, L, W, H, deckY float64, rng *mhvrbRNG) {
	spreadX := W * 0.22
	thrY := deckY + H*0.01
	frontZ := -L * 0.24
	rearZ := -L * 0.48
	outerR := W * 0.115
	if style == "wasteland" {
		spreadX = W * 0.25
		outerR = W * 0.132
	} else if style == "recon" {
		spreadX = W * 0.23
		outerR = W * 0.120
	}

	for _, side := range []float64{-1, 1} {
		// Slight seed-driven asymmetry on wasteland salvage turbines.
		rScale := 1.0
		if style == "wasteland" && side > 0 {
			rScale = 0.94 + rng.Float64()*0.12
		}
		r := outerR * rScale

		// Structural pylon attaching turbine nacelle to rear fuselage.
		mhvrbAddBox(mats.frame,
			mhvrbV3(side*spreadX*0.55, thrY, (frontZ+rearZ)*0.5+L*0.04),
			mhvrbV3(spreadX*0.95, H*0.075, L*0.14))

		// Turbine outer metallic barrel casing.
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*spreadX, thrY, frontZ),
			mhvrbV3(side*spreadX, thrY, rearZ+L*0.05),
			r*0.92, r*1.02, 18, true, true)

		// Rear hollow exhaust nozzle shroud.
		mhvrbAddHollowRing(mats.frame,
			mhvrbV3(side*spreadX, thrY, rearZ+L*0.015), mhvrbV3(0, 0, 1),
			r*1.04, r*0.74, L*0.09, 18)

		// Cooling ring band around nacelle.
		mhvrbAddTorus(mats.accent,
			mhvrbV3(side*spreadX, thrY, (frontZ+rearZ)*0.5), mhvrbV3(0, 0, 1),
			r*1.00, r*0.11, 18, 8)

		// Forward intake lip & turbine spinner cone.
		mhvrbAddTorus(mats.frame,
			mhvrbV3(side*spreadX, thrY, frontZ), mhvrbV3(0, 0, 1),
			r*0.88, r*0.12, 16, 8)
		mhvrbAddCylinder(mats.metal,
			mhvrbV3(side*spreadX, thrY, frontZ-L*0.01),
			mhvrbV3(side*spreadX, thrY, frontZ+L*0.05),
			r*0.42, r*0.08, 12, true, true)

		// Glowing plasma thruster vent core & exhaust ring.
		mhvrbAddTorus(mats.plasma,
			mhvrbV3(side*spreadX, thrY, rearZ-L*0.025), mhvrbV3(0, 0, 1),
			r*0.68, r*0.12, 18, 8)
		mhvrbAddEllipsoid(mats.plasma,
			mhvrbV3(side*spreadX, thrY, rearZ-L*0.015),
			r*0.58, r*0.58, L*0.035, 14, 8)

		// Wasteland side exhaust heat stacks.
		if style == "wasteland" {
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*(spreadX+r*0.85), thrY+r*0.30, frontZ+L*0.04),
				mhvrbV3(side*(spreadX+r*1.15), thrY+r*1.15, rearZ+L*0.06),
				W*0.028, W*0.024, 10, true, true)
		}
	}
}

func mhvrbBuildLandingSkids(mats *mhvrbMaterials, style string, L, W, H, baseY float64, deployed bool) {
	skidSpan := W * 0.28
	if style == "recon" {
		skidSpan = W * 0.32
	} else if style == "wasteland" {
		skidSpan = W * 0.34
	}
	foreZ := L * 0.24
	aftZ := -L * 0.28

	if !deployed {
		// Retracted: landing skids folded flush into underbelly stowage channels.
		stowY := baseY + H*0.03
		for _, side := range []float64{-1, 1} {
			mhvrbAddBox(mats.frame,
				mhvrbV3(side*skidSpan*0.72, stowY, (foreZ+aftZ)*0.5),
				mhvrbV3(W*0.036, H*0.028, (foreZ-aftZ)*0.86))
		}
		return
	}

	// Deployed: extended retractable hydraulic legs, cross-braces, and ground runner skids.
	runnerY := baseY - H*0.26
	if runnerY < 0.02 {
		runnerY = 0.02
	}
	for _, side := range []float64{-1, 1} {
		// Main horizontal ground runner rail.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*skidSpan, runnerY, aftZ),
			mhvrbV3(side*skidSpan, runnerY, foreZ),
			W*0.022, W*0.022, 10, true, true)
		// Upturned ski nose tip.
		mhvrbAddCylinder(mats.frame,
			mhvrbV3(side*skidSpan, runnerY, foreZ),
			mhvrbV3(side*skidSpan, runnerY+H*0.06, foreZ+L*0.06),
			W*0.022, W*0.016, 8, true, true)

		// Fore & aft angled hydraulic deployment struts.
		for _, zOff := range []float64{L * 0.16, -L * 0.18} {
			mhvrbAddCylinder(mats.metal,
				mhvrbV3(side*skidSpan*0.62, baseY+H*0.04, zOff),
				mhvrbV3(side*skidSpan, runnerY+H*0.01, zOff),
				W*0.018, W*0.015, 8, true, true)
			// Hydraulic shock collar sleeve.
			mhvrbAddCylinder(mats.frame,
				mhvrbV3(side*skidSpan*0.70, baseY-H*0.04, zOff),
				mhvrbV3(side*skidSpan*0.86, baseY-H*0.14, zOff),
				W*0.025, W*0.024, 8, true, true)
		}

		// Wide desert/scrap footpad shoes on recon & wasteland styles.
		if style == "recon" || style == "wasteland" {
			for _, zPad := range []float64{foreZ - L*0.04, aftZ + L*0.04} {
				mhvrbAddBox(mats.metal,
					mhvrbV3(side*skidSpan, runnerY-H*0.010, zPad),
					mhvrbV3(W*0.095, H*0.020, L*0.09))
			}
		}
	}
	// Transverse stabilizer cross-brace bar between fore struts.
	mhvrbAddCylinder(mats.frame,
		mhvrbV3(-skidSpan*0.86, runnerY+H*0.10, L*0.16),
		mhvrbV3(skidSpan*0.86, runnerY+H*0.10, L*0.16),
		W*0.014, W*0.014, 8, true, true)
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mhvrbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhvrbSubmesh) addVertex(pos, norm math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, mhvrbV3Norm(norm))
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

type mhvrbZStation struct {
	z  float64
	cy float64
	rx float64
	ry float64
}

func mhvrbV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mhvrbV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mhvrbV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mhvrbV3Scale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mhvrbV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mhvrbV3Len(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
}

func mhvrbV3Norm(a math3d.Vec3) math3d.Vec3 {
	l := mhvrbV3Len(a)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mhvrbAddQuad(sub *mhvrbSubmesh, p0, p1, p2, p3, norm math3d.Vec3) {
	n := mhvrbV3Norm(norm)
	i0 := sub.addVertex(p0, n, 0, 0)
	i1 := sub.addVertex(p1, n, 1, 0)
	i2 := sub.addVertex(p2, n, 1, 1)
	i3 := sub.addVertex(p3, n, 0, 1)
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

// mhvrbAddBox adds an axis-aligned box with full dimensions size centered at center.
func mhvrbAddBox(sub *mhvrbSubmesh, center, size math3d.Vec3) {
	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	mhvrbAddOrientedBox(sub, center, mhvrbV3(1, 0, 0), mhvrbV3(0, 1, 0), hx, hy, hz)
}

// mhvrbAddOrientedBox adds an oriented box with half-extents (hx, hy, hz) along orthonormal basis (u, v, w).
func mhvrbAddOrientedBox(sub *mhvrbSubmesh, center, uHint, vHint math3d.Vec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	u := mhvrbV3Norm(uHint)
	w := mhvrbV3Norm(mhvrbV3Cross(u, vHint))
	if mhvrbV3Len(w) < 1e-6 {
		w = mhvrbV3(0, 0, 1)
	}
	v := mhvrbV3Norm(mhvrbV3Cross(w, u))

	ux := mhvrbV3Scale(u, hx)
	vy := mhvrbV3Scale(v, hy)
	wz := mhvrbV3Scale(w, hz)

	pt := func(sx, sy, sz float64) math3d.Vec3 {
		p := center
		p = mhvrbV3Add(p, mhvrbV3Scale(ux, sx))
		p = mhvrbV3Add(p, mhvrbV3Scale(vy, sy))
		p = mhvrbV3Add(p, mhvrbV3Scale(wz, sz))
		return p
	}

	// +Z face
	mhvrbAddQuad(sub, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	// -Z face
	mhvrbAddQuad(sub, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mhvrbV3Scale(w, -1))
	// +X face
	mhvrbAddQuad(sub, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u)
	// -X face
	mhvrbAddQuad(sub, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mhvrbV3Scale(u, -1))
	// +Y face
	mhvrbAddQuad(sub, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v)
	// -Y face
	mhvrbAddQuad(sub, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mhvrbV3Scale(v, -1))
}

// mhvrbAddCylinder builds a tapered cylinder/frustum between a and b.
func mhvrbAddCylinder(sub *mhvrbSubmesh, a, b math3d.Vec3, rA, rB float64, segs int, capA, capB bool) {
	axis := mhvrbV3Sub(b, a)
	length := mhvrbV3Len(axis)
	if length <= 1e-6 || segs < 3 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	yAxis := mhvrbV3Norm(axis)
	ref := mhvrbV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.92 {
		ref = mhvrbV3(1, 0, 0)
	}
	xAxis := mhvrbV3Norm(mhvrbV3Cross(ref, yAxis))
	zAxis := mhvrbV3Norm(mhvrbV3Cross(yAxis, xAxis))
	slope := (rA - rB) / length

	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		return mhvrbV3Add(c, mhvrbV3Add(mhvrbV3Scale(xAxis, math.Cos(ang)*r), mhvrbV3Scale(zAxis, math.Sin(ang)*r)))
	}
	sideNorm := func(ang float64) math3d.Vec3 {
		rad := mhvrbV3Add(mhvrbV3Scale(xAxis, math.Cos(ang)), mhvrbV3Scale(zAxis, math.Sin(ang)))
		return mhvrbV3Norm(mhvrbV3Add(rad, mhvrbV3Scale(yAxis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		n0, n1 := sideNorm(ang0), sideNorm(ang1)
		p0 := ringPos(a, rA, ang0)
		p1 := ringPos(a, rA, ang1)
		p2 := ringPos(b, rB, ang1)
		p3 := ringPos(b, rB, ang0)

		i0 := sub.addVertex(p0, n0, u0, 0)
		i1 := sub.addVertex(p1, n1, u1, 0)
		i2 := sub.addVertex(p2, n1, u1, 1)
		i3 := sub.addVertex(p3, n0, u0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	if capA && rA > 1e-6 {
		n := mhvrbV3Scale(yAxis, -1)
		cIdx := sub.addVertex(a, n, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(a, rA, ang0), n, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(a, rA, ang1), n, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v1, v0)
		}
	}
	if capB && rB > 1e-6 {
		cIdx := sub.addVertex(b, yAxis, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(b, rB, ang0), yAxis, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(b, rB, ang1), yAxis, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

// mhvrbAddHollowRing builds a thick-walled open cylindrical shroud/bezel.
func mhvrbAddHollowRing(sub *mhvrbSubmesh, center, axis math3d.Vec3, rOut, rIn, length float64, segs int) {
	if segs < 6 || length <= 1e-6 || rOut <= rIn || rIn <= 1e-6 {
		return
	}
	a := mhvrbV3Norm(axis)
	ref := mhvrbV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mhvrbV3(1, 0, 0)
	}
	u := mhvrbV3Norm(mhvrbV3Cross(ref, a))
	v := mhvrbV3Norm(mhvrbV3Cross(a, u))

	cBack := mhvrbV3Sub(center, mhvrbV3Scale(a, length*0.5))
	cFront := mhvrbV3Add(center, mhvrbV3Scale(a, length*0.5))
	negA := mhvrbV3Scale(a, -1)

	ringPt := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		return mhvrbV3Add(c, mhvrbV3Add(mhvrbV3Scale(u, math.Cos(ang)*r), mhvrbV3Scale(v, math.Sin(ang)*r)))
	}
	radNorm := func(ang float64) math3d.Vec3 {
		return mhvrbV3Norm(mhvrbV3Add(mhvrbV3Scale(u, math.Cos(ang)), mhvrbV3Scale(v, math.Sin(ang))))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		n0, n1 := radNorm(ang0), radNorm(ang1)
		in0, in1 := mhvrbV3Scale(n0, -1), mhvrbV3Scale(n1, -1)

		ob0, ob1 := ringPt(cBack, rOut, ang0), ringPt(cBack, rOut, ang1)
		of0, of1 := ringPt(cFront, rOut, ang0), ringPt(cFront, rOut, ang1)
		ib0, ib1 := ringPt(cBack, rIn, ang0), ringPt(cBack, rIn, ang1)
		if0, if1 := ringPt(cFront, rIn, ang0), ringPt(cFront, rIn, ang1)

		o0 := sub.addVertex(ob0, n0, u0, 0)
		o1 := sub.addVertex(ob1, n1, u1, 0)
		o2 := sub.addVertex(of1, n1, u1, 1)
		o3 := sub.addVertex(of0, n0, u0, 1)
		sub.indices = append(sub.indices, o0, o1, o2, o0, o2, o3)

		nI0 := sub.addVertex(ib0, in0, u0, 0)
		nI1 := sub.addVertex(ib1, in1, u1, 0)
		nI2 := sub.addVertex(if1, in1, u1, 1)
		nI3 := sub.addVertex(if0, in0, u0, 1)
		sub.indices = append(sub.indices, nI0, nI2, nI1, nI0, nI3, nI2)

		f0 := sub.addVertex(if0, a, u0, 0)
		f1 := sub.addVertex(if1, a, u1, 0)
		f2 := sub.addVertex(of1, a, u1, 1)
		f3 := sub.addVertex(of0, a, u0, 1)
		sub.indices = append(sub.indices, f0, f2, f1, f0, f3, f2)

		b0 := sub.addVertex(ib0, negA, u0, 0)
		b1 := sub.addVertex(ib1, negA, u1, 0)
		b2 := sub.addVertex(ob1, negA, u1, 1)
		b3 := sub.addVertex(ob0, negA, u0, 1)
		sub.indices = append(sub.indices, b0, b1, b2, b0, b2, b3)
	}
}

func mhvrbAddSphere(sub *mhvrbSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	mhvrbAddEllipsoid(sub, center, radius, radius, radius, segs, rings)
}

func mhvrbAddEllipsoid(sub *mhvrbSubmesh, center math3d.Vec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0, phi1 := v0*math.Pi, v1*math.Pi
		y0, sr0 := math.Cos(phi0), math.Sin(phi0)
		y1, sr1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0, th1 := u0*2.0*math.Pi, u1*2.0*math.Pi

			ptNorm := func(sr, y, th float64) (math3d.Vec3, math3d.Vec3) {
				nx, ny, nz := sr*math.Cos(th), y, sr*math.Sin(th)
				p := mhvrbV3Add(center, mhvrbV3(nx*rx, ny*ry, nz*rz))
				n := mhvrbV3Norm(mhvrbV3(nx/rx, ny/ry, nz/rz))
				return p, n
			}

			p00, n00 := ptNorm(sr0, y0, th0)
			p10, n10 := ptNorm(sr0, y0, th1)
			p11, n11 := ptNorm(sr1, y1, th1)
			p01, n01 := ptNorm(sr1, y1, th0)

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i11, i01)
			}
		}
	}
}

// mhvrbAddTorus builds a torus centered at center whose ring lies perpendicular to axis.
func mhvrbAddTorus(sub *mhvrbSubmesh, center, axis math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	a := mhvrbV3Norm(axis)
	ref := mhvrbV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mhvrbV3(1, 0, 0)
	}
	u := mhvrbV3Norm(mhvrbV3Cross(ref, a))
	v := mhvrbV3Norm(mhvrbV3Cross(a, u))

	ptNorm := func(th, ph float64) (math3d.Vec3, math3d.Vec3) {
		rad := mhvrbV3Add(mhvrbV3Scale(u, math.Cos(th)), mhvrbV3Scale(v, math.Sin(th)))
		n := mhvrbV3Norm(mhvrbV3Add(mhvrbV3Scale(rad, math.Cos(ph)), mhvrbV3Scale(a, math.Sin(ph))))
		ringC := mhvrbV3Add(center, mhvrbV3Scale(rad, majorR))
		p := mhvrbV3Add(ringC, mhvrbV3Scale(n, minorR))
		return p, n
	}

	for i := 0; i < majSegs; i++ {
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		th0, th1 := u0*2.0*math.Pi, u1*2.0*math.Pi
		for j := 0; j < minSegs; j++ {
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			ph0, ph1 := v0*2.0*math.Pi, v1*2.0*math.Pi

			p00, n00 := ptNorm(th0, ph0)
			p10, n10 := ptNorm(th1, ph0)
			p11, n11 := ptNorm(th1, ph1)
			p01, n01 := ptNorm(th0, ph1)

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)
			sub.indices = append(sub.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

// mhvrbAddZLoft sweeps elliptical cross-sections along the Z axis.
func mhvrbAddZLoft(sub *mhvrbSubmesh, stations []mhvrbZStation, segs int, capStart, capEnd bool) {
	if len(stations) < 2 || segs < 4 {
		return
	}
	for r := 0; r < len(stations)-1; r++ {
		a, b := stations[r], stations[r+1]
		v0 := float64(r) / float64(len(stations)-1)
		v1 := float64(r+1) / float64(len(stations)-1)
		dz := b.z - a.z
		dr := 0.5 * ((b.rx - a.rx) + (b.ry - a.ry))

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			ang0, ang1 := u0*2.0*math.Pi, u1*2.0*math.Pi

			p00 := mhvrbV3(math.Cos(ang0)*a.rx, a.cy+math.Sin(ang0)*a.ry, a.z)
			p10 := mhvrbV3(math.Cos(ang1)*a.rx, a.cy+math.Sin(ang1)*a.ry, a.z)
			p11 := mhvrbV3(math.Cos(ang1)*b.rx, b.cy+math.Sin(ang1)*b.ry, b.z)
			p01 := mhvrbV3(math.Cos(ang0)*b.rx, b.cy+math.Sin(ang0)*b.ry, b.z)

			nAt := func(ang float64) math3d.Vec3 {
				ca, sa := math.Cos(ang), math.Sin(ang)
				return mhvrbV3Norm(mhvrbV3(ca*dz, sa*dz, -dr))
			}
			n0, n1 := nAt(ang0), nAt(ang1)
			i00 := sub.addVertex(p00, n0, u0, v0)
			i10 := sub.addVertex(p10, n1, u1, v0)
			i11 := sub.addVertex(p11, n1, u1, v1)
			i01 := sub.addVertex(p01, n0, u0, v1)
			sub.indices = append(sub.indices, i00, i10, i11, i00, i11, i01)
		}
	}

	if capStart {
		st := stations[0]
		n := mhvrbV3(0, 0, -1)
		cIdx := sub.addVertex(mhvrbV3(0, st.cy, st.z), n, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(mhvrbV3(math.Cos(ang0)*st.rx, st.cy+math.Sin(ang0)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(mhvrbV3(math.Cos(ang1)*st.rx, st.cy+math.Sin(ang1)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v1, v0)
		}
	}
	if capEnd {
		st := stations[len(stations)-1]
		n := mhvrbV3(0, 0, 1)
		cIdx := sub.addVertex(mhvrbV3(0, st.cy, st.z), n, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(mhvrbV3(math.Cos(ang0)*st.rx, st.cy+math.Sin(ang0)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(mhvrbV3(math.Cos(ang1)*st.rx, st.cy+math.Sin(ang1)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

func mhvrbGroundAssembly(mats *mhvrbMaterials) {
	subs := []*mhvrbSubmesh{
		mats.body, mats.frame, mats.metal, mats.accent,
		mats.saddle, mats.glass, mats.plasma, mats.lights,
	}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// ============================================================================
// Deterministic PRNG & Utility Helpers
// ============================================================================

type mhvrbRNG struct {
	state uint64
}

func mhvrbNewRNG(seed int64) *mhvrbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mhvrbRNG{state: s}
}

func (r *mhvrbRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhvrbRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func mhvrbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhvrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mhvrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhoverbike-*.tmp")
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
