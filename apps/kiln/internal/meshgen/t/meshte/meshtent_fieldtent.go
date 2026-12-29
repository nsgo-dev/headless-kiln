package meshte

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
	mfldtDefaultStyle    = "military"
	mfldtDefaultMaterial = "auto"
	mfldtDefaultSeed     = int64(1)

	mfldtMinWidth  = 1.8
	mfldtMaxWidth  = 24.0
	mfldtMinDepth  = 1.8
	mfldtMaxDepth  = 32.0
	mfldtMinHeight = 1.6
	mfldtMaxHeight = 14.0
)

// mfldtCommand builds the military, medical and war-pavilion styles of kiln gen mesh tent, the models kiln gen mesh fieldtent made before it was merged into tent.
var mfldtCommand = &clikit.Command{
	Name:   "meshtent",
	Define: mfldtDefine,
}

type mfldtOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Open     bool
	Material string
	Seed     int64
}

type mfldtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfldtResult struct {
	clikit.Result
	mfldtReport
}

func mfldtStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "medical":
		return 6.2, 9.6, 3.2
	case "pavilion":
		return 5.4, 5.4, 4.6
	default: // military
		return 5.2, 8.4, 3.4
	}
}

func mfldtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		open     bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfldtDefaultStyle, "field tent `style`: military, medical, or pavilion")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters including guy-lines (0 uses style default; 1.8..24.0)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters including guy-lines (0 uses style default; 1.8..32.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters including chimney/finial (0 uses style default; 1.6..14.0)")
	fs.BoolVar(&open, "open-front", true, "roll back the entrance flaps to open the tent doorway")
	fs.StringVar(&material, "material", mfldtDefaultMaterial, "canopy material `preset`: auto, olive, tan, white, crimson, royal, or weathered")
	fs.Int64Var(&seed, "seed", mfldtDefaultSeed, "deterministic PRNG `seed` for cloth sag, stake tilt, and banner wave")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tent takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tent needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "military", "medical", "pavilion":
		default:
			return clikit.Usagef("-style must be military, medical, or pavilion, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "olive", "tan", "white", "crimson", "royal", "weathered":
		default:
			return clikit.Usagef("-material must be auto, olive, tan, white, crimson, royal, or weathered, got %q", material)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		defW, defD, defH := mfldtStyleDefaults(style)
		if !visited["width"] {
			width = defW
		} else if !mfldtIsFinite(width) || width < mfldtMinWidth || width > mfldtMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mfldtMinWidth, mfldtMaxWidth, width)
		}
		if !visited["depth"] {
			depth = defD
		} else if !mfldtIsFinite(depth) || depth < mfldtMinDepth || depth > mfldtMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mfldtMinDepth, mfldtMaxDepth, depth)
		}
		if !visited["height"] {
			height = defH
		} else if !mfldtIsFinite(height) || height < mfldtMinHeight || height > mfldtMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mfldtMinHeight, mfldtMaxHeight, height)
		}

		opts := mfldtOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Material: material,
			Seed:     seed,
		}

		rep, err := mfldtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfldtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtent"},
			mfldtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, open=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfldtMaterials struct {
	canopy      *mfldtSubmesh // Primary canvas, coated PVC, or pavilion fabric
	canopyTrim  *mfldtSubmesh // Secondary panels, mudflap skirt, valance, window trim
	canopyInner *mfldtSubmesh // Interior canvas lining and groundsheet floor
	frame       *mfldtSubmesh // Ridge/eave poles, inflatable pneumatic arch ribs, or turned timber mast
	hardware    *mfldtSubmesh // Ground stakes, grommets, stovepipe chimney, blower, brass finial
	rope        *mfldtSubmesh // Taut guy-lines, tensioner sliders, tie-back cords, door lacing
	windowMesh  *mfldtSubmesh // Side screened window insect mesh and lattice mullions
	emblem      *mfldtSubmesh // Red-cross medical insignia, streaming roof banner, or stovepipe collar/patch
}

func mfldtAllSubmeshes(mats *mfldtMaterials) []*mfldtSubmesh {
	return []*mfldtSubmesh{
		mats.canopy,
		mats.canopyTrim,
		mats.canopyInner,
		mats.frame,
		mats.hardware,
		mats.rope,
		mats.windowMesh,
		mats.emblem,
	}
}

type mfldtPalette struct {
	canopyColor math3d.Vec4
	canopyRough float32
	trimColor   math3d.Vec4
	trimRough   float32
	innerColor  math3d.Vec4
	frameColor  math3d.Vec4
	frameRough  float32
	frameMetal  float32
	hardColor   math3d.Vec4
	hardRough   float32
	hardMetal   float32
	ropeColor   math3d.Vec4
	emblemColor math3d.Vec4
	emblemRough float32
}

func mfldtResolvePalette(style, preset string) mfldtPalette {
	if preset == "" || preset == "auto" {
		switch style {
		case "medical":
			preset = "white"
		case "pavilion":
			preset = "crimson"
		default:
			preset = "olive"
		}
	}

	p := mfldtPalette{
		canopyColor: math3d.Vec4{X: 0.27, Y: 0.31, Z: 0.20, W: 1.0}, // olive drab canvas
		canopyRough: 0.86,
		trimColor:   math3d.Vec4{X: 0.21, Y: 0.24, Z: 0.16, W: 1.0}, // darker olive reinforcement
		trimRough:   0.88,
		innerColor:  math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.15, W: 1.0}, // shaded interior cloth
		frameColor:  math3d.Vec4{X: 0.34, Y: 0.27, Z: 0.19, W: 1.0}, // seasoned timber/painted pole
		frameRough:  0.68,
		frameMetal:  0.14,
		hardColor:   math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1.0}, // gunmetal steel hardware & stovepipe
		hardRough:   0.44,
		hardMetal:   0.78,
		ropeColor:   math3d.Vec4{X: 0.56, Y: 0.49, Z: 0.35, W: 1.0}, // braided hemp guy-line
		emblemColor: math3d.Vec4{X: 0.64, Y: 0.58, Z: 0.38, W: 1.0}, // tactical stencil / heat-shield plate
		emblemRough: 0.58,
	}

	switch preset {
	case "tan":
		p.canopyColor = math3d.Vec4{X: 0.68, Y: 0.60, Z: 0.45, W: 1.0}
		p.trimColor = math3d.Vec4{X: 0.54, Y: 0.46, Z: 0.34, W: 1.0}
		p.innerColor = math3d.Vec4{X: 0.40, Y: 0.35, Z: 0.26, W: 1.0}
		p.emblemColor = math3d.Vec4{X: 0.32, Y: 0.29, Z: 0.22, W: 1.0}
	case "white":
		p.canopyColor = math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.89, W: 1.0}
		p.canopyRough = 0.50
		p.trimColor = math3d.Vec4{X: 0.22, Y: 0.30, Z: 0.36, W: 1.0}
		p.trimRough = 0.58
		p.innerColor = math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.75, W: 1.0}
		p.frameColor = math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.81, W: 1.0}
		p.frameRough = 0.44
		p.frameMetal = 0.06
		p.emblemColor = math3d.Vec4{X: 0.78, Y: 0.13, Z: 0.12, W: 1.0} // medical red cross
		p.emblemRough = 0.46
	case "crimson":
		p.canopyColor = math3d.Vec4{X: 0.58, Y: 0.12, Z: 0.13, W: 1.0} // heraldic crimson
		p.trimColor = math3d.Vec4{X: 0.84, Y: 0.79, Z: 0.67, W: 1.0}   // cream heraldic stripes & valance
		p.innerColor = math3d.Vec4{X: 0.32, Y: 0.14, Z: 0.13, W: 1.0}
		p.emblemColor = math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.16, W: 1.0} // gilded war-banner
		p.emblemRough = 0.62
	case "royal":
		p.canopyColor = math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.48, W: 1.0} // royal navy
		p.trimColor = math3d.Vec4{X: 0.82, Y: 0.75, Z: 0.54, W: 1.0}   // gold-cream stripe
		p.innerColor = math3d.Vec4{X: 0.12, Y: 0.17, Z: 0.30, W: 1.0}
		p.emblemColor = math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.18, W: 1.0} // royal gold pennant
		p.emblemRough = 0.56
	case "weathered":
		p.canopyColor = math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.34, W: 1.0}
		p.canopyRough = 0.92
		p.trimColor = math3d.Vec4{X: 0.30, Y: 0.28, Z: 0.23, W: 1.0}
		p.innerColor = math3d.Vec4{X: 0.24, Y: 0.22, Z: 0.18, W: 1.0}
		p.ropeColor = math3d.Vec4{X: 0.44, Y: 0.39, Z: 0.30, W: 1.0}
		p.emblemColor = math3d.Vec4{X: 0.50, Y: 0.34, Z: 0.24, W: 1.0}
	}

	// Style-specific finish refinements.
	switch style {
	case "medical":
		if preset != "white" {
			p.canopyRough = 0.52
			p.frameRough = 0.44
			p.frameMetal = 0.08
		}
		p.emblemColor = math3d.Vec4{X: 0.80, Y: 0.12, Z: 0.12, W: 1.0}
		p.emblemRough = 0.42
	case "pavilion":
		p.hardColor = math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.24, W: 1.0} // burnished brass finial & ferrules
		p.hardRough = 0.32
		p.hardMetal = 0.86
		p.frameColor = math3d.Vec4{X: 0.38, Y: 0.26, Z: 0.16, W: 1.0} // turned oak mast & eave poles
		p.frameRough = 0.72
		p.frameMetal = 0.04
	}
	return p
}

func mfldtBuild(opts mfldtOptions) (*scenemodel.Built, mfldtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfldtDefaultStyle
	}
	switch style {
	case "military", "medical", "pavilion":
	default:
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: unsupported style %q", opts.Style)
	}

	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = mfldtDefaultMaterial
	}
	switch material {
	case "auto", "olive", "tan", "white", "crimson", "royal", "weathered":
	default:
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: unsupported material %q", opts.Material)
	}

	defW, defD, defH := mfldtStyleDefaults(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mfldtIsFinite(w) || w < mfldtMinWidth || w > mfldtMaxWidth {
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: width out of range: %v", w)
	}
	if !mfldtIsFinite(d) || d < mfldtMinDepth || d > mfldtMaxDepth {
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: depth out of range: %v", d)
	}
	if !mfldtIsFinite(h) || h < mfldtMinHeight || h > mfldtMaxHeight {
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: height out of range: %v", h)
	}

	mats := &mfldtMaterials{
		canopy:      &mfldtSubmesh{},
		canopyTrim:  &mfldtSubmesh{},
		canopyInner: &mfldtSubmesh{},
		frame:       &mfldtSubmesh{},
		hardware:    &mfldtSubmesh{},
		rope:        &mfldtSubmesh{},
		windowMesh:  &mfldtSubmesh{},
		emblem:      &mfldtSubmesh{},
	}
	rng := mfldtNewRNG(opts.Seed)

	switch style {
	case "military":
		mfldtBuildMilitary(mats, opts.Open, rng)
	case "medical":
		mfldtBuildMedical(mats, opts.Open, rng)
	case "pavilion":
		mfldtBuildPavilion(mats, opts.Open, rng)
	}

	mfldtFitAndGround(mats, w, h, d)

	pal := mfldtResolvePalette(style, material)
	matDefs := []struct {
		sub *mfldtSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.canopy,
			mat: scenemodel.Material{
				Name:      "tent_canopy",
				BaseColor: pal.canopyColor,
				Roughness: pal.canopyRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.canopyTrim,
			mat: scenemodel.Material{
				Name:      "tent_canopy_trim",
				BaseColor: pal.trimColor,
				Roughness: pal.trimRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.canopyInner,
			mat: scenemodel.Material{
				Name:      "tent_canopy_inner",
				BaseColor: pal.innerColor,
				Roughness: 0.90,
				Metallic:  0.01,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "tent_frame",
				BaseColor: pal.frameColor,
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name:      "tent_hardware",
				BaseColor: pal.hardColor,
				Roughness: pal.hardRough,
				Metallic:  pal.hardMetal,
			},
		},
		{
			sub: mats.rope,
			mat: scenemodel.Material{
				Name:      "tent_guyline_rope",
				BaseColor: pal.ropeColor,
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.windowMesh,
			mat: scenemodel.Material{
				Name:      "tent_window_screen",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.17, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.18,
			},
		},
		{
			sub: mats.emblem,
			mat: scenemodel.Material{
				Name:      "tent_emblem_banner",
				BaseColor: pal.emblemColor,
				Roughness: pal.emblemRough,
				Metallic:  0.06,
			},
		},
	}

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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fieldtent")
	if err := root.AddChild(node); err != nil {
		return nil, mfldtReport{}, fmt.Errorf("gen mesh tent: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fieldtent": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fieldtent",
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

	rep := mfldtReport{
		Style:     style,
		Material:  material,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfldtCleanVec3(bMin),
		BoundsMax: mfldtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfldtWriteGLB(outPath string, opts mfldtOptions) (mfldtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfldtReport{}, errors.New("gen mesh tent: output path is required")
	}
	built, rep, err := mfldtBuild(opts)
	if err != nil {
		return mfldtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfldtReport{}, fmt.Errorf("gen mesh tent: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfldtReport{}, fmt.Errorf("gen mesh tent: mkdir: %w", err)
	}
	if err := mfldtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfldtReport{}, fmt.Errorf("gen mesh tent: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mfldtBuildMilitary constructs a canvas A-frame GP Medium military command tent
// with ridge & eave poles, sagged canvas roof/walls, screened side windows,
// stovepipe chimney with rain cap, taut guy-lines & stakes, and open/closed entrance flaps.
func mfldtBuildMilitary(mats *mfldtMaterials, open bool, rng *mfldtRNG) {
	const (
		halfW  = 1.90
		halfD  = 3.40
		eaveY  = 1.48
		ridgeY = 2.95
		bays   = 4
		zSteps = 20
		sSteps = 8
	)
	sagAmp := 0.045 + 0.015*rng.float64()
	wallThick := 0.024

	// Groundsheet floor mat.
	mats.canopyInner.addBox(0, 0.015, 0, halfW*1.92, 0.03, halfD*1.94)

	// Lofted A-frame roof slopes (left and right), outer + inner surfaces.
	for _, side := range []float64{-1.0, 1.0} {
		outerGrid := make([][]math3d.Vec3, zSteps+1)
		innerGrid := make([][]math3d.Vec3, zSteps+1)
		for iz := 0; iz <= zSteps; iz++ {
			tz := float64(iz) / float64(zSteps)
			z := -halfD + tz*(2.0*halfD)
			// Bay sag between structural frames along Z.
			bayPhase := math.Abs(math.Sin(tz * float64(bays) * math.Pi))
			outerGrid[iz] = make([]math3d.Vec3, sSteps+1)
			innerGrid[iz] = make([]math3d.Vec3, sSteps+1)
			for is := 0; is <= sSteps; is++ {
				ts := float64(is) / float64(sSteps) // 0=ridge, 1=eave
				x := side * (ts * (halfW + 0.10))
				baseY := ridgeY*(1.0-ts) + (eaveY-0.05)*ts
				slopeSag := math.Sin(ts*math.Pi) * (sagAmp*0.65 + sagAmp*0.60*bayPhase)
				y := baseY - slopeSag
				outerGrid[iz][is] = mfldtV3(x, y, z)
				innerGrid[iz][is] = mfldtV3(x-side*wallThick*0.65, y-wallThick, z)
			}
		}
		// Outward winding: for +X side, +Z x +slope (+X, -Y) points outward (+X, +Y).
		if side > 0 {
			mats.canopy.addLoftedGrid(outerGrid, true)
			mats.canopyInner.addLoftedGrid(innerGrid, false)
		} else {
			mats.canopy.addLoftedGrid(outerGrid, false)
			mats.canopyInner.addLoftedGrid(innerGrid, true)
		}
	}

	// Ridge cap reinforcement strip & eave trim strips.
	mats.canopyTrim.addBox(0, ridgeY+0.018, 0, 0.22, 0.036, halfD*2.02)
	for _, side := range []float64{-1.0, 1.0} {
		mats.canopyTrim.addBox(side*(halfW+0.09), eaveY-0.06, 0, 0.06, 0.14, halfD*2.02)
	}

	// Vertical sidewalls (outer + inner) with lower mudflap skirt.
	for _, side := range []float64{-1.0, 1.0} {
		outerWall := make([][]math3d.Vec3, zSteps+1)
		innerWall := make([][]math3d.Vec3, zSteps+1)
		for iz := 0; iz <= zSteps; iz++ {
			tz := float64(iz) / float64(zSteps)
			z := -halfD + tz*(2.0*halfD)
			bayWave := 0.018 * math.Sin(tz*float64(bays)*math.Pi)
			outerWall[iz] = make([]math3d.Vec3, 5)
			innerWall[iz] = make([]math3d.Vec3, 5)
			for iy := 0; iy <= 4; iy++ {
				ty := float64(iy) / 4.0
				y := 0.04 + ty*(eaveY-0.08)
				bow := math.Sin(ty*math.Pi) * bayWave
				x := side * (halfW - bow)
				outerWall[iz][iy] = mfldtV3(x, y, z)
				innerWall[iz][iy] = mfldtV3(x-side*wallThick, y, z)
			}
		}
		if side > 0 {
			mats.canopy.addLoftedGrid(outerWall, false)
			mats.canopyInner.addLoftedGrid(innerWall, true)
		} else {
			mats.canopy.addLoftedGrid(outerWall, true)
			mats.canopyInner.addLoftedGrid(innerWall, false)
		}
		// Mudflap skirt hugging the ground.
		mats.canopyTrim.addBox(side*(halfW+0.04), 0.05, 0, 0.12, 0.10, halfD*2.0)
	}

	// Rear gable wall (-Z, closed).
	mfldtAddGableWall(mats.canopy, mats.canopyInner, -halfD, halfW, eaveY, ridgeY, -1.0, wallThick)
	// Rear triangular attic vent louver.
	mats.windowMesh.addBox(0, eaveY+0.88, -halfD-0.02, 0.62, 0.34, 0.04)
	mats.canopyTrim.addBox(0, eaveY+1.07, -halfD-0.05, 0.72, 0.07, 0.10)

	// Front gable wall (+Z): upper pediment + either open rolled-back flaps or closed laced doors.
	doorHalfW := 0.72
	doorTopY := 2.02
	mfldtAddFrontMilitaryEntrance(mats, halfW, halfD, eaveY, ridgeY, doorHalfW, doorTopY, wallThick, open)

	// Structural ridge pole, center uprights, and eave poles.
	mats.frame.addCylinder(mfldtV3(0, ridgeY-0.07, -halfD-0.06), mfldtV3(0, ridgeY-0.07, halfD+0.06), 0.042, 0.042, 10, true, true)
	for i := 0; i <= bays; i++ {
		z := -halfD + float64(i)*(2.0*halfD/float64(bays))
		// Center upright poles at rear, middle, and front (skip front doorway center when open).
		if i == 0 || i == bays/2 || (!open && i == bays) {
			mats.frame.addCylinder(mfldtV3(0, 0.02, z), mfldtV3(0, ridgeY-0.06, z), 0.038, 0.036, 10, true, true)
			mats.hardware.addCylinder(mfldtV3(0, 0.0, z), mfldtV3(0, 0.05, z), 0.08, 0.06, 10, true, true)
			mats.hardware.addBox(0, ridgeY-0.07, z, 0.12, 0.10, 0.12)
		}
		// Side eave poles with top grommet pins.
		for _, side := range []float64{-1.0, 1.0} {
			px := side * (halfW - 0.04)
			mats.frame.addCylinder(mfldtV3(px, 0.02, z), mfldtV3(px, eaveY-0.02, z), 0.026, 0.024, 8, true, true)
			mats.hardware.addCylinder(mfldtV3(px, eaveY-0.02, z), mfldtV3(px, eaveY+0.07, z), 0.012, 0.008, 8, true, true)
		}
	}
	// Doorway flanking poles at front.
	for _, side := range []float64{-1.0, 1.0} {
		mats.frame.addCylinder(mfldtV3(side*doorHalfW, 0.02, halfD-0.03), mfldtV3(side*doorHalfW, doorTopY, halfD-0.03), 0.028, 0.026, 8, true, true)
	}

	// Side screened windows (3 per side) with cross-mullions and rolled storm flaps.
	winZs := []float64{-halfD * 0.56, 0.0, halfD * 0.56}
	for _, side := range []float64{-1.0, 1.0} {
		for _, wz := range winZs {
			mfldtAddSideScreenedWindow(mats, side*(halfW+0.01), 0.96, wz, side, 0.78, 0.56, true)
		}
	}

	// Stovepipe chimney with heat-shield jack plate and rain/spark-arrestor cap.
	chimX := halfW * 0.42
	chimZ := -halfD * 0.34
	chimRoofY := ridgeY*(1.0-0.42) + (eaveY-0.05)*0.42
	// Heat-shield plate tilted along roof slope.
	slopeDir := mfldtNormalizeVec3(mfldtV3(halfW+0.10, (eaveY-0.05)-ridgeY, 0))
	slopeNorm := mfldtNormalizeVec3(mfldtCross(mfldtV3(0, 0, 1), slopeDir))
	mats.emblem.addOrientedBox(mfldtV3(chimX, chimRoofY+0.01, chimZ), slopeDir, slopeNorm, mfldtV3(0, 0, 1), 0.42, 0.03, 0.42)
	// Vertical stovepipe rising above ridge.
	chimTopY := ridgeY + 0.52
	mats.hardware.addCylinder(mfldtV3(chimX, chimRoofY-0.18, chimZ), mfldtV3(chimX, chimTopY, chimZ), 0.085, 0.082, 12, true, true)
	mats.hardware.addCylinder(mfldtV3(chimX, chimRoofY+0.04, chimZ), mfldtV3(chimX, chimRoofY+0.14, chimZ), 0.115, 0.095, 12, true, true)
	// Conical rain cap & 3 struts.
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2.0 * math.Pi / 3.0)
		sx := chimX + 0.075*math.Cos(ang)
		sz := chimZ + 0.075*math.Sin(ang)
		mats.hardware.addCylinder(mfldtV3(sx, chimTopY-0.02, sz), mfldtV3(sx, chimTopY+0.11, sz), 0.008, 0.008, 6, true, true)
	}
	mats.hardware.addCylinder(mfldtV3(chimX, chimTopY+0.09, chimZ), mfldtV3(chimX, chimTopY+0.20, chimZ), 0.16, 0.015, 12, true, true)

	// Unit patch stencil plate on front gable pediment.
	mats.emblem.addBox(0, doorTopY+0.34, halfD+0.025, 0.54, 0.24, 0.02)

	// Taut guy-lines & angled ground stakes along both sides and 4 corners.
	for i := 0; i <= bays; i++ {
		z := -halfD + float64(i)*(2.0*halfD/float64(bays))
		for _, side := range []float64{-1.0, 1.0} {
			anchor := mfldtV3(side*(halfW+0.08), eaveY-0.04, z)
			stakeX := side * (halfW + 0.72 + 0.06*(rng.float64()-0.5))
			stakeZ := z + 0.05*(rng.float64()-0.5)
			if i == 0 {
				stakeZ -= 0.45
			} else if i == bays {
				stakeZ += 0.45
			}
			mfldtAddGuyLineAndStake(mats, anchor, mfldtV3(stakeX, 0.0, stakeZ), side, rng)
		}
	}
	// Front and rear ridge guy-lines.
	mfldtAddGuyLineAndStake(mats, mfldtV3(0, ridgeY-0.02, -halfD-0.04), mfldtV3(0, 0, -halfD-0.82), 0, rng)
	if !open {
		mfldtAddGuyLineAndStake(mats, mfldtV3(0, ridgeY-0.02, halfD+0.04), mfldtV3(0, 0, halfD+0.82), 0, rng)
	}
}

// mfldtAddGableWall creates a closed double-sided gable end wall (rectangular lower + triangular upper).
func mfldtAddGableWall(outer, inner *mfldtSubmesh, z, halfW, eaveY, ridgeY, dirZ, thick float64) {
	pBL := mfldtV3(-halfW, 0.03, z)
	pBR := mfldtV3(halfW, 0.03, z)
	pER := mfldtV3(halfW, eaveY, z)
	pEL := mfldtV3(-halfW, eaveY, z)
	pTop := mfldtV3(0, ridgeY, z)

	inZ := z - dirZ*thick
	iBL := mfldtV3(-halfW, 0.03, inZ)
	iBR := mfldtV3(halfW, 0.03, inZ)
	iER := mfldtV3(halfW, eaveY, inZ)
	iEL := mfldtV3(-halfW, eaveY, inZ)
	iTop := mfldtV3(0, ridgeY, inZ)

	if dirZ > 0 {
		outer.addQuad(pBL, pBR, pER, pEL, 0, 0, 1, 1)
		outer.addTri(pEL, pER, pTop, 0, 0, 1, 0, 0.5, 1)
		inner.addQuad(iBR, iBL, iEL, iER, 0, 0, 1, 1)
		inner.addTri(iER, iEL, iTop, 0, 0, 1, 0, 0.5, 1)
	} else {
		outer.addQuad(pBR, pBL, pEL, pER, 0, 0, 1, 1)
		outer.addTri(pER, pEL, pTop, 0, 0, 1, 0, 0.5, 1)
		inner.addQuad(iBL, iBR, iER, iEL, 0, 0, 1, 1)
		inner.addTri(iEL, iER, iTop, 0, 0, 1, 0, 0.5, 1)
	}
}

func mfldtAddFrontMilitaryEntrance(mats *mfldtMaterials, halfW, halfD, eaveY, ridgeY, doorHalfW, doorTopY, thick float64, open bool) {
	z := halfD
	inZ := halfD - thick

	// Side cheek walls flanking the doorway.
	for _, side := range []float64{-1.0, 1.0} {
		x0 := side * doorHalfW
		x1 := side * halfW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Outer cheek wall (+Z facing).
		mats.canopy.addQuad(mfldtV3(x0, 0.03, z), mfldtV3(x1, 0.03, z), mfldtV3(x1, eaveY, z), mfldtV3(x0, eaveY, z), 0, 0, 1, 1)
		mats.canopyInner.addQuad(mfldtV3(x1, 0.03, inZ), mfldtV3(x0, 0.03, inZ), mfldtV3(x0, eaveY, inZ), mfldtV3(x1, eaveY, inZ), 0, 0, 1, 1)

		// Side triangular gable cheeks between eaveY and doorTopY.
		slopeAtDoorY := ridgeY*(1.0-doorHalfW/halfW) + eaveY*(doorHalfW/halfW)
		topX := side * doorHalfW
		outerX := side * halfW
		if side > 0 {
			mats.canopy.addTri(mfldtV3(topX, eaveY, z), mfldtV3(outerX, eaveY, z), mfldtV3(topX, slopeAtDoorY, z), 0, 0, 1, 0, 0, 1)
			mats.canopyInner.addTri(mfldtV3(outerX, eaveY, inZ), mfldtV3(topX, eaveY, inZ), mfldtV3(topX, slopeAtDoorY, inZ), 0, 0, 1, 0, 0, 1)
		} else {
			mats.canopy.addTri(mfldtV3(outerX, eaveY, z), mfldtV3(topX, eaveY, z), mfldtV3(topX, slopeAtDoorY, z), 0, 0, 1, 0, 1, 1)
			mats.canopyInner.addTri(mfldtV3(topX, eaveY, inZ), mfldtV3(outerX, eaveY, inZ), mfldtV3(topX, slopeAtDoorY, inZ), 0, 0, 1, 0, 1, 1)
		}
	}

	// Upper gable pediment above doorway.
	slopeAtDoorY := ridgeY*(1.0-doorHalfW/halfW) + eaveY*(doorHalfW/halfW)
	mats.canopy.addQuad(mfldtV3(-doorHalfW, doorTopY, z), mfldtV3(doorHalfW, doorTopY, z), mfldtV3(doorHalfW, slopeAtDoorY, z), mfldtV3(-doorHalfW, slopeAtDoorY, z), 0, 0, 1, 1)
	mats.canopyInner.addQuad(mfldtV3(doorHalfW, doorTopY, inZ), mfldtV3(-doorHalfW, doorTopY, inZ), mfldtV3(-doorHalfW, slopeAtDoorY, inZ), mfldtV3(doorHalfW, slopeAtDoorY, inZ), 0, 0, 1, 1)
	mats.canopy.addTri(mfldtV3(-doorHalfW, slopeAtDoorY, z), mfldtV3(doorHalfW, slopeAtDoorY, z), mfldtV3(0, ridgeY, z), 0, 0, 1, 0, 0.5, 1)
	mats.canopyInner.addTri(mfldtV3(doorHalfW, slopeAtDoorY, inZ), mfldtV3(-doorHalfW, slopeAtDoorY, inZ), mfldtV3(0, ridgeY, inZ), 0, 0, 1, 0, 0.5, 1)

	// Doorway lintel trim.
	mats.canopyTrim.addBox(0, doorTopY+0.02, z+0.02, doorHalfW*2.06, 0.08, 0.06)

	if open {
		// Rolled-back entrance canvas flaps tied to doorway uprights.
		for _, side := range []float64{-1.0, 1.0} {
			rx := side * (doorHalfW + 0.11)
			mats.canopyTrim.addCylinder(mfldtV3(rx, 0.06, z+0.08), mfldtV3(rx, doorTopY-0.04, z+0.08), 0.105, 0.092, 12, true, true)
			// Spiral cloth folds / tie-back rope straps.
			for _, ty := range []float64{0.48, 1.12, 1.68} {
				mats.rope.addTorus(rx, ty, z+0.08, mfldtV3(0, 1, 0), 0.108, 0.014, 12, 6)
			}
		}
	} else {
		// Closed overlapping canvas door flaps with central storm strip & criss-cross lacing.
		mats.canopy.addQuad(mfldtV3(-doorHalfW, 0.03, z+0.01), mfldtV3(0.03, 0.03, z+0.01), mfldtV3(0.03, doorTopY, z+0.01), mfldtV3(-doorHalfW, doorTopY, z+0.01), 0, 0, 1, 1)
		mats.canopy.addQuad(mfldtV3(-0.03, 0.03, z+0.025), mfldtV3(doorHalfW, 0.03, z+0.025), mfldtV3(doorHalfW, doorTopY, z+0.025), mfldtV3(-0.03, doorTopY, z+0.025), 0, 0, 1, 1)
		mats.canopyTrim.addBox(0, doorTopY*0.5, z+0.035, 0.10, doorTopY-0.04, 0.025)
		for k := 0; k < 5; k++ {
			ly := 0.28 + float64(k)*0.36
			mats.hardware.addSphere(-0.08, ly, z+0.045, 0.016, 0.016, 0.012, 8, 5)
			mats.hardware.addSphere(0.08, ly, z+0.045, 0.016, 0.016, 0.012, 8, 5)
			mats.rope.addCylinder(mfldtV3(-0.08, ly, z+0.05), mfldtV3(0.08, ly+0.14, z+0.05), 0.008, 0.008, 6, true, true)
			mats.rope.addCylinder(mfldtV3(0.08, ly, z+0.05), mfldtV3(-0.08, ly+0.14, z+0.05), 0.008, 0.008, 6, true, true)
		}
	}
}

// mfldtBuildMedical constructs an inflatable tactical field hospital shelter with
// pressurized pneumatic arch ribs, longitudinal air-beams, inflation blower,
// red-cross roof & side insignia, screened tactical windows, vestibule entrance, and storm guy-lines.
func mfldtBuildMedical(mats *mfldtMaterials, open bool, rng *mfldtRNG) {
	const (
		halfW  = 2.35
		halfD  = 4.10
		wallY  = 1.30
		archH  = 1.80
		arches = 5
		zSteps = 24
		aSteps = 18
	)
	wallThick := 0.035

	// Profile function for the barrel-vault cross-section: s in [0..1] goes from left ground over crown to right ground.
	profileAt := func(s float64) (x, y float64) {
		if s < 0.2 {
			t := s / 0.2
			return -halfW, 0.05 + t*(wallY-0.05)
		}
		if s > 0.8 {
			t := (1.0 - s) / 0.2
			return halfW, 0.05 + t*(wallY-0.05)
		}
		u := (s - 0.2) / 0.6 // 0..1 across arch
		ang := math.Pi * (1.0 - u)
		return halfW * math.Cos(ang), wallY + archH*math.Sin(ang)
	}

	// Waterproof raised floor tub.
	mats.canopyTrim.addBox(0, 0.04, 0, halfW*1.96, 0.08, halfD*1.96)
	mats.canopyInner.addBox(0, 0.085, 0, halfW*1.88, 0.02, halfD*1.90)

	// Lofted barrel-vault canopy skin (outer + inner).
	outerGrid := make([][]math3d.Vec3, zSteps+1)
	innerGrid := make([][]math3d.Vec3, zSteps+1)
	for iz := 0; iz <= zSteps; iz++ {
		tz := float64(iz) / float64(zSteps)
		z := -halfD + tz*(2.0*halfD)
		// Subtle pneumatic pillowing between arch ribs.
		ribWave := 0.028 * math.Abs(math.Sin(tz*float64(arches-1)*math.Pi))
		outerGrid[iz] = make([]math3d.Vec3, aSteps+1)
		innerGrid[iz] = make([]math3d.Vec3, aSteps+1)
		for ia := 0; ia <= aSteps; ia++ {
			ts := float64(ia) / float64(aSteps)
			px, py := profileAt(ts)
			// Outward radial direction from vault center (0, wallY*0.6).
			rx, ry, _ := mfldtNormalize3(px, py-wallY*0.5, 0)
			outerGrid[iz][ia] = mfldtV3(px-rx*ribWave, py-ry*ribWave, z)
			innerGrid[iz][ia] = mfldtV3(px-rx*(wallThick+ribWave), py-ry*(wallThick+ribWave), z)
		}
	}
	mats.canopy.addLoftedGrid(outerGrid, true)
	mats.canopyInner.addLoftedGrid(innerGrid, false)

	// Lower high-visibility trim band along both flanks.
	for _, side := range []float64{-1.0, 1.0} {
		mats.canopyTrim.addBox(side*(halfW+0.02), 0.24, 0, 0.05, 0.32, halfD*1.98)
	}

	// Pressurized inflatable arch ribs (tube sweeps following the vault profile).
	ribRadius := 0.115
	for i := 0; i < arches; i++ {
		tz := float64(i) / float64(arches-1)
		z := -halfD + 0.12 + tz*(2.0*halfD-0.24)
		pts := make([]math3d.Vec3, aSteps+1)
		for ia := 0; ia <= aSteps; ia++ {
			ts := float64(ia) / float64(aSteps)
			px, py := profileAt(ts)
			rx, ry, _ := mfldtNormalize3(px, py-wallY*0.5, 0)
			pts[ia] = mfldtV3(px+rx*0.04, py+ry*0.04, z)
		}
		mats.frame.addTubePath(pts, ribRadius, 10, true)
	}

	// Longitudinal pressurized air-beams along crown and shoulders.
	for _, sPos := range []float64{0.25, 0.50, 0.75} {
		bx, by := profileAt(sPos)
		rx, ry, _ := mfldtNormalize3(bx, by-wallY*0.5, 0)
		p0 := mfldtV3(bx+rx*0.05, by+ry*0.05, -halfD+0.10)
		p1 := mfldtV3(bx+rx*0.05, by+ry*0.05, halfD-0.10)
		mats.frame.addCylinder(p0, p1, 0.082, 0.082, 10, true, true)
	}

	// Rear bulkhead (-Z, closed) with HVAC duct port.
	mfldtAddArchBulkhead(mats.canopy, mats.canopyInner, -halfD, profileAt, aSteps, -1.0, wallThick)
	mats.hardware.addCylinder(mfldtV3(-0.85, 0.62, -halfD-0.02), mfldtV3(-0.85, 0.62, -halfD-0.34), 0.24, 0.22, 12, true, true)
	mats.hardware.addTorus(-0.85, 0.62, -halfD-0.04, mfldtV3(0, 0, 1), 0.25, 0.03, 12, 6)

	// Inflation blower unit + air hose on rear-left exterior.
	mats.hardware.addBox(-halfW-0.44, 0.28, -halfD+0.78, 0.52, 0.48, 0.44)
	mats.hardware.addCylinder(mfldtV3(-halfW-0.20, 0.34, -halfD+0.78), mfldtV3(-halfW+0.02, 0.48, -halfD+0.42), 0.075, 0.070, 10, true, true)

	// Front bulkhead (+Z) with extended tactical vestibule & open/closed flaps.
	mfldtAddMedicalVestibule(mats, halfW, halfD, wallY, archH, profileAt, aSteps, wallThick, open)

	// Prominent Red-Cross medical emblems on roof crown and both flanks.
	roofY := wallY + archH + 0.09
	mfldtAddCrossEmblem(mats.emblem, mfldtV3(0, roofY, 0), mfldtV3(1, 0, 0), mfldtV3(0, 1, 0), mfldtV3(0, 0, 1), 1.35, 0.42, 0.04)
	for _, side := range []float64{-1.0, 1.0} {
		// Upper shoulder cross on each side.
		sx, sy := profileAt(0.32)
		if side > 0 {
			sx, sy = profileAt(0.68)
		}
		rx, ry, _ := mfldtNormalize3(sx, sy-wallY*0.5, 0)
		norm := mfldtV3(rx, ry, 0)
		tan := mfldtNormalizeVec3(mfldtCross(mfldtV3(0, 0, 1), norm))
		if side < 0 {
			tan = mfldtScale(tan, -1)
		}
		mfldtAddCrossEmblem(mats.emblem, mfldtV3(sx+rx*0.05, sy+ry*0.05, 0), mfldtV3(0, 0, 1), norm, tan, 0.88, 0.28, 0.035)
	}

	// Side screened tactical windows (3 per side).
	winZs := []float64{-halfD * 0.54, 0.0, halfD * 0.54}
	for _, side := range []float64{-1.0, 1.0} {
		for _, wz := range winZs {
			mfldtAddSideScreenedWindow(mats, side*(halfW+0.02), 0.86, wz, side, 0.88, 0.52, true)
		}
	}

	// Storm anchor guy-lines & steel ground stakes from each arch rib shoulder.
	for i := 0; i < arches; i++ {
		tz := float64(i) / float64(arches-1)
		z := -halfD + 0.12 + tz*(2.0*halfD-0.24)
		for _, side := range []float64{-1.0, 1.0} {
			sPos := 0.24
			if side > 0 {
				sPos = 0.76
			}
			ax, ay := profileAt(sPos)
			anchor := mfldtV3(ax+side*0.08, ay, z)
			stakeX := side * (halfW + 0.76 + 0.05*(rng.float64()-0.5))
			stakeZ := z + 0.05*(rng.float64()-0.5)
			if i == 0 {
				stakeZ -= 0.42
			} else if i == arches-1 {
				stakeZ += 0.42
			}
			mfldtAddGuyLineAndStake(mats, anchor, mfldtV3(stakeX, 0.0, stakeZ), side, rng)
		}
	}
}

func mfldtAddArchBulkhead(outer, inner *mfldtSubmesh, z float64, profileAt func(float64) (float64, float64), segs int, dirZ, thick float64) {
	inZ := z - dirZ*thick
	cOut := mfldtV3(0, 0.05, z)
	cIn := mfldtV3(0, 0.05, inZ)
	for i := 0; i < segs; i++ {
		x0, y0 := profileAt(float64(i) / float64(segs))
		x1, y1 := profileAt(float64(i+1) / float64(segs))
		p0 := mfldtV3(x0, y0, z)
		p1 := mfldtV3(x1, y1, z)
		q0 := mfldtV3(x0, y0, inZ)
		q1 := mfldtV3(x1, y1, inZ)
		if dirZ > 0 {
			outer.addTri(cOut, p1, p0, 0.5, 0, 1, 1, 0, 1)
			inner.addTri(cIn, q0, q1, 0.5, 0, 0, 1, 1, 1)
		} else {
			outer.addTri(cOut, p0, p1, 0.5, 0, 0, 1, 1, 1)
			inner.addTri(cIn, q1, q0, 0.5, 0, 1, 1, 0, 1)
		}
	}
}

func mfldtAddMedicalVestibule(mats *mfldtMaterials, halfW, halfD, wallY, archH float64, profileAt func(float64) (float64, float64), segs int, thick float64, open bool) {
	doorHalfW := 0.92
	doorTopY := 2.08
	vestDepth := 0.72
	zFront := halfD + vestDepth

	// Front bulkhead around doorway opening (upper arch fan + left/right side panels).
	for i := 0; i < segs; i++ {
		x0, y0 := profileAt(float64(i) / float64(segs))
		x1, y1 := profileAt(float64(i+1) / float64(segs))
		// Anchor point on doorway frame perimeter.
		ax0 := mfldtClamp(x0, -doorHalfW, doorHalfW)
		ay0 := mfldtClamp(y0, 0.05, doorTopY)
		ax1 := mfldtClamp(x1, -doorHalfW, doorHalfW)
		ay1 := mfldtClamp(y1, 0.05, doorTopY)
		mats.canopy.addQuad(
			mfldtV3(ax0, ay0, halfD),
			mfldtV3(ax1, ay1, halfD),
			mfldtV3(x1, y1, halfD),
			mfldtV3(x0, y0, halfD),
			0, 0, 1, 1,
		)
		mats.canopyInner.addQuad(
			mfldtV3(x0, y0, halfD-thick),
			mfldtV3(x1, y1, halfD-thick),
			mfldtV3(ax1, ay1, halfD-thick),
			mfldtV3(ax0, ay0, halfD-thick),
			0, 0, 1, 1,
		)
	}

	// Extended vestibule tunnel walls & roof.
	mats.canopy.addBox(-doorHalfW-0.04, doorTopY*0.5+0.02, halfD+vestDepth*0.5, 0.08, doorTopY, vestDepth)
	mats.canopy.addBox(doorHalfW+0.04, doorTopY*0.5+0.02, halfD+vestDepth*0.5, 0.08, doorTopY, vestDepth)
	mats.canopy.addBox(0, doorTopY+0.04, halfD+vestDepth*0.5, doorHalfW*2.0+0.16, 0.10, vestDepth)
	mats.canopyTrim.addBox(0, 0.04, halfD+vestDepth*0.5, doorHalfW*2.08, 0.08, vestDepth)
	// Vestibule front inflatable arch collar.
	mats.frame.addCylinder(mfldtV3(-doorHalfW-0.02, 0.04, zFront), mfldtV3(-doorHalfW-0.02, doorTopY+0.02, zFront), 0.075, 0.075, 10, true, true)
	mats.frame.addCylinder(mfldtV3(doorHalfW+0.02, 0.04, zFront), mfldtV3(doorHalfW+0.02, doorTopY+0.02, zFront), 0.075, 0.075, 10, true, true)
	mats.frame.addCylinder(mfldtV3(-doorHalfW-0.06, doorTopY+0.04, zFront), mfldtV3(doorHalfW+0.06, doorTopY+0.04, zFront), 0.075, 0.075, 10, true, true)

	if open {
		// Rolled-back vestibule entrance flaps strapped on each side.
		for _, side := range []float64{-1.0, 1.0} {
			rx := side * (doorHalfW - 0.08)
			mats.canopyTrim.addCylinder(mfldtV3(rx, 0.08, zFront+0.08), mfldtV3(rx, doorTopY-0.04, zFront+0.08), 0.11, 0.10, 12, true, true)
			for _, ty := range []float64{0.55, 1.25, 1.78} {
				mats.rope.addTorus(rx, ty, zFront+0.08, mfldtV3(0, 1, 0), 0.115, 0.014, 12, 6)
			}
		}
	} else {
		// Sealed double-zippered tactical airlock door.
		mats.canopy.addBox(0, doorTopY*0.5+0.02, zFront+0.01, doorHalfW*1.96, doorTopY-0.04, 0.04)
		mats.hardware.addBox(0, doorTopY*0.5+0.02, zFront+0.038, 0.06, doorTopY-0.12, 0.02)
		mats.windowMesh.addBox(0, doorTopY*0.66, zFront+0.035, 0.62, 0.44, 0.025)
		mats.canopyTrim.addBox(0, doorTopY*0.66, zFront+0.03, 0.72, 0.54, 0.018)
	}
}

func mfldtAddCrossEmblem(m *mfldtSubmesh, center, ax, ay, az math3d.Vec3, armLen, armWidth, thick float64) {
	m.addOrientedBox(center, ax, ay, az, armLen, thick, armWidth)
	m.addOrientedBox(center, ax, ay, az, armWidth, thick, armLen)
}

// mfldtBuildPavilion constructs an octagonal medieval/fantasy war-camp pavilion tent
// with alternating heraldic roof & wall panels, scalloped valance, turned timber center mast
// & eave poles, brass spire finial with streaming war banner, screened side windows,
// draped open/closed entrance curtains, and 8 radial guy-lines & stakes.
func mfldtBuildPavilion(mats *mfldtMaterials, open bool, rng *mfldtRNG) {
	const (
		sides  = 8
		rad    = 2.15
		eaveY  = 1.92
		apexY  = 3.68
		rSteps = 8
	)
	wallThick := 0.024
	sagAmp := 0.08 + 0.03*rng.float64()

	// Octagon vertex angles rotated by pi/8 so face 0 sits squarely at +Z (front entrance).
	vertXY := func(i int, r float64) (float64, float64) {
		ang := (float64(i) - 0.5) * (2.0 * math.Pi / float64(sides))
		// Place face 0 centered on +Z (x=sin, z=cos).
		return r * math.Sin(ang), r * math.Cos(ang)
	}

	// Interior woven camp rug / floor mat.
	mats.canopyInner.addCylinder(mfldtV3(0, 0.0, 0), mfldtV3(0, 0.03, 0), rad*0.92, rad*0.92, sides, true, true)

	// Center turned timber mast & radial rafters.
	mats.frame.addCylinder(mfldtV3(0, 0.02, 0), mfldtV3(0, apexY+0.12, 0), 0.068, 0.056, 12, true, true)
	mats.hardware.addCylinder(mfldtV3(0, 0.0, 0), mfldtV3(0, 0.08, 0), 0.13, 0.09, 12, true, true)

	// 8 roof facets (concave swept conical pyramid with alternating heraldic colors) + scalloped valance.
	for i := 0; i < sides; i++ {
		x0, z0 := vertXY(i, rad+0.12)
		x1, z1 := vertXY(i+1, rad+0.12)
		roofMat := mats.canopy
		if i%2 == 1 {
			roofMat = mats.canopyTrim
		}

		outerGrid := make([][]math3d.Vec3, 5)
		innerGrid := make([][]math3d.Vec3, 5)
		for iu := 0; iu <= 4; iu++ {
			tu := float64(iu) / 4.0
			ex := x0*(1.0-tu) + x1*tu
			ez := z0*(1.0-tu) + z1*tu
			outerGrid[iu] = make([]math3d.Vec3, rSteps+1)
			innerGrid[iu] = make([]math3d.Vec3, rSteps+1)
			for ir := 0; ir <= rSteps; ir++ {
				tr := float64(ir) / float64(rSteps) // 0=apex, 1=eave
				px := ex * tr
				pz := ez * tr
				// Graceful concave medieval pavilion sweep.
				py := apexY*(1.0-tr) + (eaveY-0.04)*tr - math.Sin(tr*math.Pi)*sagAmp
				outerGrid[iu][ir] = mfldtV3(px, py, pz)
				innerGrid[iu][ir] = mfldtV3(px*0.985, py-wallThick, pz*0.985)
			}
		}
		roofMat.addLoftedGrid(outerGrid, false)
		mats.canopyInner.addLoftedGrid(innerGrid, true)

		// Scalloped hanging valance along the eave edge.
		valMat := mats.canopyTrim
		if i%2 == 1 {
			valMat = mats.canopy
		}
		const scallops = 4
		for sc := 0; sc < scallops; sc++ {
			u0 := float64(sc) / float64(scallops)
			u1 := float64(sc+1) / float64(scallops)
			um := 0.5 * (u0 + u1)
			p0 := mfldtV3(x0*(1-u0)+x1*u0, eaveY-0.02, z0*(1-u0)+z1*u0)
			p1 := mfldtV3(x0*(1-u1)+x1*u1, eaveY-0.02, z0*(1-u1)+z1*u1)
			pm := mfldtV3(x0*(1-um)+x1*um, eaveY-0.28, z0*(1-um)+z1*um)
			valMat.addTri(p0, p1, pm, 0, 1, 1, 1, 0.5, 0)
			valMat.addTri(p1, p0, pm, 1, 1, 0, 1, 0.5, 0)
		}

		// Perimeter eave pole & interior rafter.
		px, pz := vertXY(i, rad-0.04)
		mats.frame.addCylinder(mfldtV3(px, 0.02, pz), mfldtV3(px, eaveY-0.02, pz), 0.030, 0.026, 8, true, true)
		mats.frame.addCylinder(mfldtV3(px, eaveY-0.04, pz), mfldtV3(0, apexY-0.14, 0), 0.022, 0.022, 6, true, true)
		mats.hardware.addSphere(px, eaveY+0.03, pz, 0.036, 0.044, 0.036, 8, 6)

		// Wall panel for facet i (facet 0 is front entrance on +Z).
		wx0, wz0 := vertXY(i, rad)
		wx1, wz1 := vertXY(i+1, rad)
		if i == 0 {
			mfldtAddPavilionEntrance(mats, wx0, wz0, wx1, wz1, eaveY, wallThick, open)
		} else {
			wallMat := mats.canopy
			if i%2 == 1 {
				wallMat = mats.canopyTrim
			}
			inX0, inZ0 := vertXY(i, rad-wallThick)
			inX1, inZ1 := vertXY(i+1, rad-wallThick)
			wallMat.addQuad(
				mfldtV3(wx0, 0.03, wz0),
				mfldtV3(wx1, 0.03, wz1),
				mfldtV3(wx1, eaveY, wz1),
				mfldtV3(wx0, eaveY, wz0),
				0, 0, 1, 1,
			)
			mats.canopyInner.addQuad(
				mfldtV3(inX1, 0.03, inZ1),
				mfldtV3(inX0, 0.03, inZ0),
				mfldtV3(inX0, eaveY, inZ0),
				mfldtV3(inX1, eaveY, inZ1),
				0, 0, 1, 1,
			)
			// Screened medieval windows on the left (+X/-X) side facets (facets 2 and 6).
			if i == 2 || i == 6 {
				mx := 0.5 * (wx0 + wx1)
				mz := 0.5 * (wz0 + wz1)
				sideSign := 1.0
				if mx < 0 {
					sideSign = -1.0
				}
				mfldtAddSideScreenedWindow(mats, mx+sideSign*0.02, 1.12, mz, sideSign, 0.72, 0.54, true)
			}
		}

		// Radial taut guy-line & stake from vertex i.
		ex, ez := vertXY(i, rad+0.10)
		sx, sz := vertXY(i, rad+0.88+0.06*(rng.float64()-0.5))
		mfldtAddGuyLineAndStake(mats, mfldtV3(ex, eaveY-0.02, ez), mfldtV3(sx, 0.0, sz), 0, rng)
	}

	// Ornate brass roof finial & streaming heraldic war-banner at apex.
	finialBaseY := apexY + 0.04
	finialTopY := apexY + 0.92
	mats.hardware.addCylinder(mfldtV3(0, apexY-0.06, 0), mfldtV3(0, finialBaseY+0.06, 0), 0.14, 0.07, 12, true, true)
	mats.hardware.addSphere(0, finialBaseY+0.12, 0, 0.095, 0.095, 0.095, 12, 8)
	mats.hardware.addCylinder(mfldtV3(0, finialBaseY+0.16, 0), mfldtV3(0, finialTopY, 0), 0.024, 0.008, 10, true, true)
	mats.hardware.addSphere(0, finialTopY, 0, 0.032, 0.055, 0.032, 10, 6)

	// Streaming swallowtail heraldic pennant waving along +X/-Z breeze.
	const bSteps = 10
	bannerLen := 1.15
	bannerTopY := finialTopY - 0.12
	bannerH := 0.28
	phase := rng.float64() * 2.0 * math.Pi
	frontGrid := make([][]math3d.Vec3, bSteps+1)
	backGrid := make([][]math3d.Vec3, bSteps+1)
	for i := 0; i <= bSteps; i++ {
		t := float64(i) / float64(bSteps)
		bx := 0.02 + t*bannerLen
		waveZ := 0.09 * math.Sin(t*4.5+phase) * t
		taperH := bannerH * (1.0 - 0.55*t)
		cy := bannerTopY - 0.5*bannerH - 0.05*t*t
		frontGrid[i] = []math3d.Vec3{
			mfldtV3(bx, cy-0.5*taperH, waveZ+0.008),
			mfldtV3(bx, cy+0.5*taperH, waveZ+0.008),
		}
		backGrid[i] = []math3d.Vec3{
			mfldtV3(bx, cy-0.5*taperH, waveZ-0.008),
			mfldtV3(bx, cy+0.5*taperH, waveZ-0.008),
		}
	}
	mats.emblem.addLoftedGrid(frontGrid, true)
	mats.emblem.addLoftedGrid(backGrid, false)
}

func mfldtAddPavilionEntrance(mats *mfldtMaterials, x0, z0, x1, z1, eaveY, thick float64, open bool) {
	// x0 < x1 along +Z face (z0 == z1).
	z := 0.5 * (z0 + z1)
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if open {
		// Parted & rolled-back pavilion curtains tied to left and right doorway poles.
		for _, side := range []float64{-1.0, 1.0} {
			rx := x0 + 0.10
			if side > 0 {
				rx = x1 - 0.10
			}
			mats.canopy.addCylinder(mfldtV3(rx, 0.05, z+0.08), mfldtV3(rx, eaveY-0.05, z+0.08), 0.12, 0.095, 12, true, true)
			for _, ty := range []float64{0.52, 1.18} {
				mats.rope.addTorus(rx, ty, z+0.08, mfldtV3(0, 1, 0), 0.115, 0.015, 12, 6)
			}
		}
	} else {
		// Closed overlapping pavilion entrance curtains with central lacing.
		midX := 0.5 * (x0 + x1)
		mats.canopy.addQuad(mfldtV3(x0, 0.03, z+0.01), mfldtV3(midX+0.03, 0.03, z+0.01), mfldtV3(midX+0.03, eaveY, z+0.01), mfldtV3(x0, eaveY, z+0.01), 0, 0, 1, 1)
		mats.canopy.addQuad(mfldtV3(midX-0.03, 0.03, z+0.025), mfldtV3(x1, 0.03, z+0.025), mfldtV3(x1, eaveY, z+0.025), mfldtV3(midX-0.03, eaveY, z+0.025), 0, 0, 1, 1)
		mats.canopyInner.addQuad(mfldtV3(x1, 0.03, z-thick), mfldtV3(x0, 0.03, z-thick), mfldtV3(x0, eaveY, z-thick), mfldtV3(x1, eaveY, z-thick), 0, 0, 1, 1)
		for k := 0; k < 5; k++ {
			ly := 0.25 + float64(k)*0.34
			mats.rope.addCylinder(mfldtV3(midX-0.07, ly, z+0.045), mfldtV3(midX+0.07, ly+0.12, z+0.045), 0.008, 0.008, 6, true, true)
			mats.rope.addCylinder(mfldtV3(midX+0.07, ly, z+0.045), mfldtV3(midX-0.07, ly+0.12, z+0.045), 0.008, 0.008, 6, true, true)
		}
	}
}

// mfldtAddSideScreenedWindow builds a framed side insect-screen window with mullions and rolled storm flap.
func mfldtAddSideScreenedWindow(mats *mfldtMaterials, wx, wy, wz, sideSign, winW, winH float64, rolledFlap bool) {
	// Recessed screen pane.
	mats.windowMesh.addBox(wx+sideSign*0.015, wy, wz, 0.025, winH, winW)
	// Outer canvas frame border.
	frameT := 0.045
	mats.canopyTrim.addBox(wx+sideSign*0.028, wy+winH*0.5, wz, 0.035, frameT, winW+frameT*2)
	mats.canopyTrim.addBox(wx+sideSign*0.028, wy-winH*0.5, wz, 0.035, frameT, winW+frameT*2)
	mats.canopyTrim.addBox(wx+sideSign*0.028, wy, wz-winW*0.5, 0.035, winH, frameT)
	mats.canopyTrim.addBox(wx+sideSign*0.028, wy, wz+winW*0.5, 0.035, winH, frameT)
	// Cross-mullions.
	mats.canopyTrim.addBox(wx+sideSign*0.032, wy, wz, 0.024, 0.024, winW)
	mats.canopyTrim.addBox(wx+sideSign*0.032, wy, wz, 0.024, winH, 0.024)

	if rolledFlap {
		// Rolled-up canvas storm flap tied above the window.
		flapY := wy + winH*0.5 + 0.075
		flapX := wx + sideSign*0.065
		mats.canopy.addCylinder(mfldtV3(flapX, flapY, wz-winW*0.52), mfldtV3(flapX, flapY, wz+winW*0.52), 0.052, 0.052, 10, true, true)
		for _, offZ := range []float64{-winW * 0.28, winW * 0.28} {
			mats.rope.addTorus(flapX, flapY, wz+offZ, mfldtV3(0, 0, 1), 0.056, 0.010, 10, 6)
		}
	}
}

// mfldtAddGuyLineAndStake builds a taut guy-line rope, tensioner slider, and angled ground stake.
func mfldtAddGuyLineAndStake(mats *mfldtMaterials, anchor, groundPt math3d.Vec3, _ float64, rng *mfldtRNG) {
	// Direction pointing outward from anchor to ground stake in XZ.
	dx := float64(groundPt.X - anchor.X)
	dz := float64(groundPt.Z - anchor.Z)
	horiz := math.Sqrt(dx*dx + dz*dz)
	if horiz < 1e-4 {
		dx, dz, horiz = 1, 0, 1
	}
	ux, uz := dx/horiz, dz/horiz

	// Angled ground stake leaning away from the tent pull.
	tilt := 0.08 + 0.03*rng.float64()
	stakeBase := mfldtV3(float64(groundPt.X), 0.0, float64(groundPt.Z))
	stakeTop := mfldtV3(float64(groundPt.X)+ux*tilt, 0.26, float64(groundPt.Z)+uz*tilt)
	stakeTie := mfldtLerp(stakeBase, stakeTop, 0.72)

	mats.hardware.addCylinder(stakeBase, stakeTop, 0.016, 0.022, 6, true, true)
	mats.hardware.addSphere(float64(stakeTop.X), float64(stakeTop.Y), float64(stakeTop.Z), 0.024, 0.014, 0.024, 6, 4)

	// Taut guy-line rope.
	mats.rope.addCylinder(anchor, stakeTie, 0.008, 0.008, 6, true, true)
	// Tensioner slider block at ~35% up from stake.
	sliderPos := mfldtLerp(stakeTie, anchor, 0.35)
	mats.hardware.addCylinder(mfldtLerp(stakeTie, anchor, 0.32), mfldtLerp(stakeTie, anchor, 0.38), 0.016, 0.016, 6, true, true)
	_ = sliderPos
}

func mfldtFitAndGround(mats *mfldtMaterials, targetW, targetH, targetD float64) {
	subs := mfldtAllSubmeshes(mats)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, s := range subs {
		for i, p := range s.positions {
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mfldtNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = mfldtV3(nx, ny, nz)
		}
	}
}

type mfldtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfldtSubmesh) addVertex(pos, norm math3d.Vec3, u, v float32) uint32 {
	nx, ny, nz := mfldtNormalize3(float64(norm.X), float64(norm.Y), float64(norm.Z))
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, mfldtV3(nx, ny, nz))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mfldtSubmesh) addTri(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mfldtCross(mfldtSub(p1, p0), mfldtSub(p2, p0))
	if mfldtLenVec3(n) < 1e-10 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mfldtSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := mfldtSub(p1, p0)
	e2 := mfldtSub(p2, p0)
	n := mfldtCross(e1, e2)
	if mfldtLenVec3(n) < 1e-10 {
		n = mfldtCross(mfldtSub(p2, p0), mfldtSub(p3, p0))
	}
	if mfldtLenVec3(n) < 1e-10 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfldtSubmesh) addLoftedGrid(grid [][]math3d.Vec3, flip bool) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	for i := 0; i < rows-1; i++ {
		u0 := float32(i) / float32(rows-1)
		u1 := float32(i+1) / float32(rows-1)
		for j := 0; j < cols-1; j++ {
			v0 := float32(j) / float32(cols-1)
			v1 := float32(j+1) / float32(cols-1)
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p11 := grid[i+1][j+1]
			p01 := grid[i][j+1]
			if flip {
				m.addQuad(p00, p10, p11, p01, u0, v0, u1, v1)
			} else {
				m.addQuad(p10, p00, p01, p11, u1, v0, u0, v1)
			}
		}
	}
}

func (m *mfldtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mfldtV3(cx, cy, cz),
		mfldtV3(1, 0, 0),
		mfldtV3(0, 1, 0),
		mfldtV3(0, 0, 1),
		sx, sy, sz,
	)
}

func (m *mfldtSubmesh) addOrientedBox(center, ax, ay, az math3d.Vec3, sx, sy, sz float64) {
	hx := mfldtScale(mfldtNormalizeVec3(ax), sx*0.5)
	hy := mfldtScale(mfldtNormalizeVec3(ay), sy*0.5)
	hz := mfldtScale(mfldtNormalizeVec3(az), sz*0.5)

	pt := func(ix, iy, iz float64) math3d.Vec3 {
		return mfldtAdd(center, mfldtAdd(mfldtScale(hx, ix), mfldtAdd(mfldtScale(hy, iy), mfldtScale(hz, iz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func (m *mfldtSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mfldtSub(p1, p0)
	length := mfldtLenVec3(axis)
	if length < 1e-8 {
		return
	}
	dir := mfldtScale(axis, 1.0/length)
	u, v := mfldtOrthoBasis(dir)

	base := uint32(len(m.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mfldtAdd(mfldtScale(u, ca), mfldtScale(v, sa))
		norm := mfldtNormalizeVec3(mfldtAdd(radial, mfldtScale(dir, slope)))
		q0 := mfldtAdd(p0, mfldtScale(radial, r0))
		q1 := mfldtAdd(p1, mfldtScale(radial, r1))
		m.addVertex(q0, norm, float32(frac), 0)
		m.addVertex(q1, norm, float32(frac), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mfldtScale(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfldtAdd(mfldtScale(u, ca), mfldtScale(v, sa))
			q := mfldtAdd(p0, mfldtScale(radial, r0))
			m.addVertex(q, n0, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfldtAdd(mfldtScale(u, ca), mfldtScale(v, sa))
			q := mfldtAdd(p1, mfldtScale(radial, r1))
			m.addVertex(q, dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mfldtSubmesh) addTubePath(pts []math3d.Vec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, c0, c1)
		if i > 0 {
			m.addSphere(float64(pts[i].X), float64(pts[i].Y), float64(pts[i].Z), radius*1.01, radius*1.01, radius*1.01, segs, 5)
		}
	}
}

func (m *mfldtSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(mfldtV3(px, py, pz), mfldtV3(nx, ny, nz), float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if r < rings-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mfldtSubmesh) addTorus(cx, cy, cz float64, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	nAxis := mfldtNormalizeVec3(axis)
	u, v := mfldtOrthoBasis(nAxis)
	center := mfldtV3(cx, cy, cz)
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := mfldtAdd(mfldtScale(u, ct), mfldtScale(v, st))
		ringCenter := mfldtAdd(center, mfldtScale(ringDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			tubeDir := mfldtAdd(mfldtScale(ringDir, cp), mfldtScale(nAxis, sp))
			pos := mfldtAdd(ringCenter, mfldtScale(tubeDir, minorR))
			m.addVertex(pos, tubeDir, float32(uf), float32(vf))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
		}
	}
}

// Deterministic SplitMix64 PRNG.
type mfldtRNG struct {
	state uint64
}

func mfldtNewRNG(seed int64) *mfldtRNG {
	return &mfldtRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mfldtRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfldtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mfldtV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mfldtAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mfldtSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mfldtScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(float64(v.X) * s),
		Y: float32(float64(v.Y) * s),
		Z: float32(float64(v.Z) * s),
	}
}

func mfldtLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mfldtAdd(mfldtScale(a, 1-t), mfldtScale(b, t))
}

func mfldtCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mfldtV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mfldtLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mfldtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfldtNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mfldtNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mfldtV3(nx, ny, nz)
}

func mfldtOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mfldtV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mfldtV3(1, 0, 0)
	}
	u := mfldtNormalizeVec3(mfldtCross(up, n))
	v := mfldtNormalizeVec3(mfldtCross(n, u))
	return u, v
}

func mfldtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mfldtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfldtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mfldtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtent-*.tmp")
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
