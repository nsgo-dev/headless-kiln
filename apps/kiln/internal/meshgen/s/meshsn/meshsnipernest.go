package meshsn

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
	msnpnDefaultStyle = "urban"
	msnpnDefaultSeed  = int64(1)

	msnpnMinWidth  = 1.2
	msnpnMaxWidth  = 10.0
	msnpnMinDepth  = 1.4
	msnpnMaxDepth  = 12.0
	msnpnMinHeight = 0.8
	msnpnMaxHeight = 10.0
)

var MeshsnipernestCommand = &clikit.Command{
	Name:    "meshsnipernest",
	Summary: "Generate procedural tactical sniper hide and overwatch nest GLBs (urban, forest, desert)",
	Define:  msnpnDefine,
}

type msnpnOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Material string
	CamoNet  bool
	Props    bool
	Seed     int64
}

type msnpnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	CamoNet   bool       `json:"camoNet"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msnpnResult struct {
	clikit.Result
	msnpnReport
}

func msnpnStyleDefaults(style string) (width, depth, height float64, matPreset string) {
	switch style {
	case "forest":
		return 2.6, 2.8, 3.6, "woodland"
	case "desert":
		return 3.0, 3.4, 1.75, "arid"
	default: // urban
		return 2.8, 3.2, 1.85, "urban"
	}
}

func msnpnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		material string
		camoNet  bool
		props    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msnpnDefaultStyle, "sniper nest `style`: urban, forest, or desert")
	fs.Float64Var(&width, "width", 0, "overall nest `width` in meters (0 uses style default; 1.2..10.0)")
	fs.Float64Var(&depth, "depth", 0, "overall nest `depth` in meters (0 uses style default; 1.4..12.0)")
	fs.Float64Var(&height, "height", 0, "overall nest `height` in meters (0 uses style default; 0.8..10.0)")
	fs.StringVar(&material, "material", "", "material `preset`: urban, woodland, arid, winter, or night (default: style preset)")
	fs.BoolVar(&camoNet, "camo-net", true, "include draped camouflage netting canopy and support poles")
	fs.BoolVar(&props, "props", true, "include shooting mat, tripod spotting scope, ammo box, and radio pack props")
	fs.Int64Var(&seed, "seed", msnpnDefaultSeed, "deterministic PRNG `seed` for cover and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh snipernest takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh snipernest needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "urban", "forest", "desert":
		default:
			return clikit.Usagef("-style must be urban, forest, or desert, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			switch material {
			case "urban", "woodland", "arid", "winter", "night":
			default:
				return clikit.Usagef("-material must be urban, woodland, arid, winter, or night, got %q", material)
			}
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		defW, defD, defH, _ := msnpnStyleDefaults(style)
		if !visited["width"] {
			width = defW
		} else if !msnpnIsFinite(width) || width < msnpnMinWidth || width > msnpnMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", msnpnMinWidth, msnpnMaxWidth, width)
		}
		if !visited["depth"] {
			depth = defD
		} else if !msnpnIsFinite(depth) || depth < msnpnMinDepth || depth > msnpnMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", msnpnMinDepth, msnpnMaxDepth, depth)
		}
		if !visited["height"] {
			height = defH
		} else if !msnpnIsFinite(height) || height < msnpnMinHeight || height > msnpnMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", msnpnMinHeight, msnpnMaxHeight, height)
		}

		opts := msnpnOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Material: material,
			CamoNet:  camoNet,
			Props:    props,
			Seed:     seed,
		}

		rep, err := msnpnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msnpnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsnipernest"},
			msnpnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, camoNet=%t, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.CamoNet, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msnpnMaterials struct {
	parapet    *msnpnSubmesh // Sandbags, timber parapet logs, or sandstone boulders
	structure  *msnpnSubmesh // Concrete rooftop deck, timber stilt platform/ladder, or scree berm
	camoNet    *msnpnSubmesh // Draped camouflage netting canopy and overhang scrims
	poles      *msnpnSubmesh // Camo support poles, stakes, tripod legs, and whip antenna
	mat        *msnpnSubmesh // Padded prone shooting mat and elbow rests
	opticsBody *msnpnSubmesh // Spotting scope housing, sunshade, and tripod head
	opticsLens *msnpnSubmesh // Coated optical glass objective and eyepiece lenses
	ammoBox    *msnpnSubmesh // Military steel ammo box and spare clips
	radioPack  *msnpnSubmesh // Tactical field radio pack, handset, and battery
	accent     *msnpnSubmesh // Brass casings, latches, buckles, and hardware
}

func msnpnAllSubmeshes(mats *msnpnMaterials) []*msnpnSubmesh {
	return []*msnpnSubmesh{
		mats.parapet,
		mats.structure,
		mats.camoNet,
		mats.poles,
		mats.mat,
		mats.opticsBody,
		mats.opticsLens,
		mats.ammoBox,
		mats.radioPack,
		mats.accent,
	}
}

type msnpnPalette struct {
	parapetColor   math3d.Vec4
	parapetRough   float32
	structureColor math3d.Vec4
	structureRough float32
	camoColor      math3d.Vec4
	matColor       math3d.Vec4
	ammoColor      math3d.Vec4
	radioColor     math3d.Vec4
}

func msnpnPaletteFor(preset, style string) msnpnPalette {
	switch preset {
	case "woodland":
		return msnpnPalette{
			parapetColor:   math3d.Vec4{X: 0.34, Y: 0.25, Z: 0.16, W: 1.0}, // weathered forest timber
			parapetRough:   0.85,
			structureColor: math3d.Vec4{X: 0.27, Y: 0.20, Z: 0.13, W: 1.0}, // dark creosote stilts & deck
			structureRough: 0.88,
			camoColor:      math3d.Vec4{X: 0.20, Y: 0.30, Z: 0.17, W: 1.0}, // pine woodland camo net
			matColor:       math3d.Vec4{X: 0.23, Y: 0.28, Z: 0.19, W: 1.0}, // olive shooting mat
			ammoColor:      math3d.Vec4{X: 0.22, Y: 0.29, Z: 0.18, W: 1.0}, // OD green steel ammo can
			radioColor:     math3d.Vec4{X: 0.19, Y: 0.24, Z: 0.17, W: 1.0}, // field green radio pack
		}
	case "arid":
		return msnpnPalette{
			parapetColor:   math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.40, W: 1.0}, // desert sandstone rock
			parapetRough:   0.91,
			structureColor: math3d.Vec4{X: 0.59, Y: 0.49, Z: 0.35, W: 1.0}, // packed sand & gravel berm
			structureRough: 0.93,
			camoColor:      math3d.Vec4{X: 0.64, Y: 0.55, Z: 0.38, W: 1.0}, // tan desert camo netting
			matColor:       math3d.Vec4{X: 0.54, Y: 0.46, Z: 0.33, W: 1.0}, // coyote tan shooting mat
			ammoColor:      math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.30, W: 1.0}, // flat dark earth ammo can
			radioColor:     math3d.Vec4{X: 0.42, Y: 0.37, Z: 0.28, W: 1.0}, // desert tactical radio pack
		}
	case "winter":
		return msnpnPalette{
			parapetColor:   math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0}, // snow-dusted cover
			parapetRough:   0.86,
			structureColor: math3d.Vec4{X: 0.56, Y: 0.60, Z: 0.64, W: 1.0}, // frosted concrete/timber
			structureRough: 0.84,
			camoColor:      math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0}, // alpine white camo net
			matColor:       math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.50, W: 1.0}, // slate winter mat
			ammoColor:      math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.40, W: 1.0}, // cold grey steel can
			radioColor:     math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.34, W: 1.0}, // charcoal winter radio
		}
	case "night":
		return msnpnPalette{
			parapetColor:   math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0}, // dark urban charcoal cover
			parapetRough:   0.86,
			structureColor: math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.20, W: 1.0}, // dark concrete/metal base
			structureRough: 0.84,
			camoColor:      math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1.0}, // stealth shadow camo net
			matColor:       math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0}, // matte black shooting mat
			ammoColor:      math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.17, W: 1.0}, // blacked-out ammo can
			radioColor:     math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0}, // matte black radio pack
		}
	default: // urban
		pColor := math3d.Vec4{X: 0.58, Y: 0.53, Z: 0.42, W: 1.0} // burlap sandbags
		if style == "forest" {
			pColor = math3d.Vec4{X: 0.44, Y: 0.37, Z: 0.29, W: 1.0}
		}
		return msnpnPalette{
			parapetColor:   pColor,
			parapetRough:   0.88,
			structureColor: math3d.Vec4{X: 0.46, Y: 0.47, Z: 0.48, W: 1.0}, // rooftop concrete slab
			structureRough: 0.84,
			camoColor:      math3d.Vec4{X: 0.31, Y: 0.36, Z: 0.27, W: 1.0}, // olive-grey urban camo net
			matColor:       math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.24, W: 1.0}, // ranger green shooting mat
			ammoColor:      math3d.Vec4{X: 0.24, Y: 0.30, Z: 0.20, W: 1.0}, // OD military ammo can
			radioColor:     math3d.Vec4{X: 0.21, Y: 0.23, Z: 0.22, W: 1.0}, // tactical grey-green radio
		}
	}
}

func msnpnBuild(opts msnpnOptions) (*scenemodel.Built, msnpnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msnpnDefaultStyle
	}
	switch style {
	case "urban", "forest", "desert":
	default:
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defMat := msnpnStyleDefaults(style)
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
	if !msnpnIsFinite(w) || w < msnpnMinWidth || w > msnpnMaxWidth {
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: width out of range: %v", w)
	}
	if !msnpnIsFinite(d) || d < msnpnMinDepth || d > msnpnMaxDepth {
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: depth out of range: %v", d)
	}
	if !msnpnIsFinite(h) || h < msnpnMinHeight || h > msnpnMaxHeight {
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: height out of range: %v", h)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = defMat
	}
	switch matPreset {
	case "urban", "woodland", "arid", "winter", "night":
	default:
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: unsupported material preset %q", opts.Material)
	}

	mats := &msnpnMaterials{
		parapet:    &msnpnSubmesh{},
		structure:  &msnpnSubmesh{},
		camoNet:    &msnpnSubmesh{},
		poles:      &msnpnSubmesh{},
		mat:        &msnpnSubmesh{},
		opticsBody: &msnpnSubmesh{},
		opticsLens: &msnpnSubmesh{},
		ammoBox:    &msnpnSubmesh{},
		radioPack:  &msnpnSubmesh{},
		accent:     &msnpnSubmesh{},
	}
	rng := msnpnNewRNG(opts.Seed)

	switch style {
	case "urban":
		msnpnBuildUrban(mats, opts.CamoNet, opts.Props, rng)
	case "forest":
		msnpnBuildForest(mats, opts.CamoNet, opts.Props, rng)
	case "desert":
		msnpnBuildDesert(mats, opts.CamoNet, opts.Props, rng)
	}

	// Normalize to requested dimensions, centered on XZ and grounded at minY == 0.
	msnpnFitAndGround(mats, w, h, d)

	pal := msnpnPaletteFor(matPreset, style)
	matDefs := []struct {
		sub *msnpnSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.parapet,
			mat: scenemodel.Material{
				Name:      "snipernest_parapet",
				BaseColor: pal.parapetColor,
				Roughness: pal.parapetRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.structure,
			mat: scenemodel.Material{
				Name:      "snipernest_structure",
				BaseColor: pal.structureColor,
				Roughness: pal.structureRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.camoNet,
			mat: scenemodel.Material{
				Name:        "snipernest_camo_net",
				DoubleSided: true,
				BaseColor:   pal.camoColor,
				Roughness:   0.90,
				Metallic:    0.02,
			},
		},
		{
			sub: mats.poles,
			mat: scenemodel.Material{
				Name:      "snipernest_poles",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.34, Z: 0.35, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.72,
			},
		},
		{
			sub: mats.mat,
			mat: scenemodel.Material{
				Name:      "snipernest_shooting_mat",
				BaseColor: pal.matColor,
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.opticsBody,
			mat: scenemodel.Material{
				Name:      "snipernest_optics_body",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.58,
			},
		},
		{
			sub: mats.opticsLens,
			mat: scenemodel.Material{
				Name:      "snipernest_optics_lens",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.30, Z: 0.36, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.25,
			},
		},
		{
			sub: mats.ammoBox,
			mat: scenemodel.Material{
				Name:      "snipernest_ammo_box",
				BaseColor: pal.ammoColor,
				Roughness: 0.56,
				Metallic:  0.48,
			},
		},
		{
			sub: mats.radioPack,
			mat: scenemodel.Material{
				Name:      "snipernest_radio_pack",
				BaseColor: pal.radioColor,
				Roughness: 0.62,
				Metallic:  0.28,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "snipernest_hardware_brass",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.62, Z: 0.28, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.84,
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
	node := scene3d.NewNode("snipernest")
	if err := root.AddChild(node); err != nil {
		return nil, msnpnReport{}, fmt.Errorf("gen mesh snipernest: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"snipernest": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "snipernest",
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

	rep := msnpnReport{
		Style:     style,
		Material:  matPreset,
		Width:     w,
		Depth:     d,
		Height:    h,
		CamoNet:   opts.CamoNet,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msnpnCleanVec3(bMin),
		BoundsMax: msnpnCleanVec3(bMax),
	}
	return built, rep, nil
}

func msnpnWriteGLB(outPath string, opts msnpnOptions) (msnpnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msnpnReport{}, errors.New("gen mesh snipernest: output path is required")
	}
	built, rep, err := msnpnBuild(opts)
	if err != nil {
		return msnpnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msnpnReport{}, fmt.Errorf("gen mesh snipernest: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msnpnReport{}, fmt.Errorf("gen mesh snipernest: mkdir: %w", err)
	}
	if err := msnpnWriteFileAtomic(outPath, glbBytes); err != nil {
		return msnpnReport{}, fmt.Errorf("gen mesh snipernest: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// Style 1: Urban Rooftop Sandbag & Camo-Net Sniper Hide.
func msnpnBuildUrban(mats *msnpnMaterials, camoNet, props bool, rng *msnpnRNG) {
	floorY := 0.14
	// Rooftop concrete slab with low front/side parapet curb.
	mats.structure.addBox(0, floorY*0.5, 0, 2.8, floorY, 3.2)
	// Front concrete rooftop edge coping.
	mats.structure.addBox(0, floorY+0.09, 1.48, 2.8, 0.18, 0.24)
	// Side concrete curbs.
	mats.structure.addBox(-1.32, floorY+0.06, 0.25, 0.16, 0.12, 2.45)
	mats.structure.addBox(1.32, floorY+0.06, 0.25, 0.16, 0.12, 2.45)

	// U-shaped sandbag firing parapet with a narrow horizontal shooting slit at Z = +1.18.
	frontZ := 1.16
	bagL := 0.44
	bagW := 0.26
	bagH := 0.14
	slitHalfW := 0.42 // 0.84m wide horizontal firing loophole

	// 5 courses along the front; courses 2 and 3 leave the narrow shooting slit open.
	for course := 0; course < 5; course++ {
		y := floorY + 0.07 + float64(course)*(bagH*0.90)
		stagger := 0.0
		if course%2 == 1 {
			stagger = bagL * 0.35
		}
		for x := -1.10 + stagger; x <= 1.12; x += bagL * 0.92 {
			if (course == 2 || course == 3) && math.Abs(x) < slitHalfW+bagL*0.30 {
				continue
			}
			jx := (rng.float64() - 0.5) * 0.025
			jz := (rng.float64() - 0.5) * 0.03
			yaw := (rng.float64() - 0.5) * 0.14
			mats.parapet.addSandbag(x+jx, y, frontZ+jz, bagL, bagH, bagW, yaw)
		}
	}

	// Steel/timber lintel beams bridging the shooting slit so overhead bags stay supported.
	lintelY := floorY + 0.07 + 3.45*(bagH*0.90)
	mats.structure.addBox(0, lintelY, frontZ-0.06, 1.38, 0.06, 0.10)
	mats.structure.addBox(0, lintelY, frontZ+0.06, 1.38, 0.06, 0.10)
	// Top row of sandbags across the lintel for overhead firing-slit concealment.
	for _, x := range []float64{-0.46, 0.0, 0.46} {
		jx := (rng.float64() - 0.5) * 0.02
		yaw := (rng.float64() - 0.5) * 0.10
		mats.parapet.addSandbag(x+jx, lintelY+0.09, frontZ, bagL*1.04, bagH, bagW, yaw)
	}

	// Left and right flanking sandbag wing walls (4 courses tapering down toward rear entry).
	for _, side := range []float64{-1, 1} {
		wallX := side * 1.14
		for course := 0; course < 4; course++ {
			y := floorY + 0.07 + float64(course)*(bagH*0.90)
			zStart := 0.86 - float64(course%2)*0.14
			zEnd := -0.92 + float64(course)*0.22
			for z := zStart; z >= zEnd; z -= bagL * 0.92 {
				jx := (rng.float64() - 0.5) * 0.025
				jz := (rng.float64() - 0.5) * 0.025
				yaw := math.Pi*0.5 + (rng.float64()-0.5)*0.12
				mats.parapet.addSandbag(wallX+jx, y, z+jz, bagL, bagH, bagW, yaw)
			}
		}
	}

	// Camo netting support poles, guy-lines, and draped netting canopy.
	if camoNet {
		pFL := msnpnV3(-1.24, floorY+1.48, 1.24)
		pFR := msnpnV3(1.24, floorY+1.48, 1.24)
		pRL := msnpnV3(-1.26, floorY+1.68, -1.28)
		pRR := msnpnV3(1.26, floorY+1.68, -1.28)
		msnpnAddCamoPoleFrame(mats, floorY, pFL, pFR, pRL, pRR, true)
		msnpnAddDrapedCanopy(mats.camoNet, pFL, pFR, pRL, pRR, 0.16, 0.46, rng)
	}

	// Interior tactical gear props.
	if props {
		msnpnAddTacticalProps(mats, floorY, 0.0, -0.05, 1.0, rng)
	}
}

// Style 2: Timber Forest Elevated Overwatch Blind.
func msnpnBuildForest(mats *msnpnMaterials, camoNet, props bool, rng *msnpnRNG) {
	deckY := 1.72
	halfW := 1.20
	halfD := 1.26

	// 4 corner timber stilt posts extending from ground up to roof/canopy level.
	postTopFront := deckY + 1.48
	postTopRear := deckY + 1.66
	corners := [][3]float64{
		{-halfW, halfD, postTopFront},
		{halfW, halfD, postTopFront},
		{-halfW, -halfD, postTopRear},
		{halfW, -halfD, postTopRear},
	}
	for _, c := range corners {
		mats.structure.addCylinder(msnpnV3(c[0], 0, c[1]), msnpnV3(c[0], c[2], c[1]), 0.085, 0.075, 10, true, true)
		// Base footing pad.
		mats.structure.addBox(c[0], 0.05, c[1], 0.24, 0.10, 0.24)
	}

	// Horizontal deck perimeter joists and sub-joists.
	mats.structure.addBox(0, deckY-0.08, halfD, halfW*2+0.18, 0.14, 0.12)
	mats.structure.addBox(0, deckY-0.08, -halfD, halfW*2+0.18, 0.14, 0.12)
	mats.structure.addBox(-halfW, deckY-0.08, 0, 0.12, 0.14, halfD*2+0.18)
	mats.structure.addBox(halfW, deckY-0.08, 0, 0.12, 0.14, halfD*2+0.18)
	mats.structure.addBox(0, deckY-0.08, 0, halfW*2, 0.10, 0.10)

	// Diagonal timber X-bracing between stilts on front, left, and right bays.
	msnpnAddBeam(mats.structure, msnpnV3(-halfW, 0.14, halfD), msnpnV3(halfW, deckY-0.12, halfD), 0.045)
	msnpnAddBeam(mats.structure, msnpnV3(halfW, 0.14, halfD), msnpnV3(-halfW, deckY-0.12, halfD), 0.045)
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		msnpnAddBeam(mats.structure, msnpnV3(x, 0.14, halfD), msnpnV3(x, deckY-0.12, -halfD), 0.045)
		msnpnAddBeam(mats.structure, msnpnV3(x, 0.14, -halfD), msnpnV3(x, deckY-0.12, halfD), 0.045)
	}

	// Planked wooden floor deck.
	plankCount := 13
	plankD := (halfD*2 - 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		z := -halfD + 0.04 + (float64(i)+0.5)*plankD
		jy := (rng.float64() - 0.5) * 0.008
		mats.structure.addBox(0, deckY+0.025+jy, z, halfW*2+0.06, 0.048, plankD*0.88)
	}

	// Rear access ladder angled from ground to deck edge.
	ladX := 0.52
	ladBotZ := -halfD - 0.58
	ladTopZ := -halfD - 0.04
	for _, dx := range []float64{-0.22, 0.22} {
		msnpnAddBeam(mats.structure, msnpnV3(ladX+dx, 0.0, ladBotZ), msnpnV3(ladX+dx, deckY+0.12, ladTopZ), 0.032)
	}
	rungs := 6
	for r := 1; r <= rungs; r++ {
		t := float64(r) / float64(rungs+1)
		ry := t * (deckY + 0.04)
		rz := ladBotZ + t*(ladTopZ-ladBotZ)
		mats.structure.addCylinder(msnpnV3(ladX-0.22, ry, rz), msnpnV3(ladX+0.22, ry, rz), 0.022, 0.022, 8, true, true)
	}

	// Timber parapet walls on front and sides with a narrow horizontal shooting slit in front.
	floorTop := deckY + 0.05
	// Lower front log parapet (below shooting slit).
	for i := 0; i < 4; i++ {
		ly := floorTop + 0.08 + float64(i)*0.13
		jz := (rng.float64() - 0.5) * 0.015
		mats.parapet.addCylinder(msnpnV3(-halfW+0.02, ly, halfD+jz), msnpnV3(halfW-0.02, ly, halfD+jz), 0.072, 0.070, 10, true, true)
	}
	// Side cheeks flanking the shooting slit.
	slitY0 := floorTop + 0.56
	slitY1 := floorTop + 0.80
	mats.parapet.addBox(-0.84, 0.5*(slitY0+slitY1), halfD, 0.64, slitY1-slitY0, 0.13)
	mats.parapet.addBox(0.84, 0.5*(slitY0+slitY1), halfD, 0.64, slitY1-slitY0, 0.13)
	// Upper front timber header logs above the shooting slit.
	for i := 0; i < 3; i++ {
		ly := slitY1 + 0.07 + float64(i)*0.13
		mats.parapet.addCylinder(msnpnV3(-halfW+0.02, ly, halfD), msnpnV3(halfW-0.02, ly, halfD), 0.070, 0.068, 10, true, true)
	}
	// Side timber plank walls.
	for _, side := range []float64{-1, 1} {
		wx := side * halfW
		for i := 0; i < 6; i++ {
			ly := floorTop + 0.09 + float64(i)*0.155
			mats.parapet.addBox(wx, ly, 0.06, 0.10, 0.14, halfD*1.86)
		}
	}
	// Low rear safety rail on the non-ladder side.
	mats.parapet.addBox(-0.46, floorTop+0.42, -halfD, 1.32, 0.10, 0.09)
	mats.parapet.addBox(-0.46, floorTop+0.82, -halfD, 1.32, 0.10, 0.09)

	// Overhead timber roof frame & draped woodland camo netting.
	if camoNet {
		pFL := msnpnV3(-halfW-0.08, postTopFront, halfD+0.08)
		pFR := msnpnV3(halfW+0.08, postTopFront, halfD+0.08)
		pRL := msnpnV3(-halfW-0.08, postTopRear, -halfD-0.08)
		pRR := msnpnV3(halfW+0.08, postTopRear, -halfD-0.08)
		// Roof ridge/rafter poles.
		mats.poles.addCylinder(pFL, pFR, 0.032, 0.032, 8, true, true)
		mats.poles.addCylinder(pRL, pRR, 0.032, 0.032, 8, true, true)
		mats.poles.addCylinder(pFL, pRL, 0.032, 0.032, 8, true, true)
		mats.poles.addCylinder(pFR, pRR, 0.032, 0.032, 8, true, true)
		mats.poles.addCylinder(msnpnLerp(pFL, pFR, 0.5), msnpnLerp(pRL, pRR, 0.5), 0.028, 0.028, 8, true, true)

		msnpnAddDrapedCanopy(mats.camoNet, pFL, pFR, pRL, pRR, 0.13, 0.42, rng)
	}

	// Interior props on the elevated deck.
	if props {
		msnpnAddTacticalProps(mats, floorTop, -0.05, -0.04, 0.92, rng)
	}
}

// Style 3: Desert Rock-Blind Spotting Post.
func msnpnBuildDesert(mats *msnpnMaterials, camoNet, props bool, rng *msnpnRNG) {
	floorY := 0.10
	// Low compacted desert sand/gravel floor pad.
	mats.structure.addCylinder(msnpnV3(0, 0, 0), msnpnV3(0, floorY, 0), 1.62, 1.50, 20, true, true)

	// Horseshoe-shaped natural sandstone boulder rock-blind parapet around front (+Z) and sides.
	// Leave a narrow horizontal shooting slit facing +Z between heavy flanking rock outcrops.
	frontRocks := []struct {
		x, y, z    float64
		rx, ry, rz float64
	}{
		// Lower sill rocks under the shooting slit.
		{-0.22, floorY + 0.14, 1.18, 0.30, 0.17, 0.28},
		{0.22, floorY + 0.14, 1.20, 0.32, 0.16, 0.27},
		// Heavy flanking rock outcrops framing the shooting slit.
		{-0.82, floorY + 0.34, 1.12, 0.44, 0.38, 0.36},
		{0.84, floorY + 0.35, 1.10, 0.45, 0.40, 0.36},
		{-0.76, floorY + 0.62, 1.08, 0.34, 0.24, 0.30},
		{0.78, floorY + 0.64, 1.06, 0.36, 0.25, 0.30},
		// Flat sandstone lintel boulder bridging over the shooting slit.
		{0.0, floorY + 0.68, 1.16, 0.66, 0.14, 0.34},
		// Cap stones on top of the lintel to break the silhouette.
		{-0.32, floorY + 0.82, 1.12, 0.30, 0.12, 0.24},
		{0.28, floorY + 0.83, 1.14, 0.32, 0.13, 0.25},
	}
	for _, r := range frontRocks {
		mats.parapet.addBoulder(r.x, r.y, r.z, r.rx, r.ry, r.rz, 12, 8, rng)
	}

	// Curved left and right boulder wings tapering toward the rear entry.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			t := float64(i) / 5.0
			ang := 0.52 + t*1.25 // sweep from front-side toward rear
			rad := 1.26 + (rng.float64()-0.5)*0.10
			x := side * math.Sin(ang) * rad
			z := math.Cos(ang) * rad
			ry := 0.34*(1.0-0.38*t) + 0.06
			rx := 0.34 + (rng.float64()-0.5)*0.08
			rz := 0.34 + (rng.float64()-0.5)*0.08
			mats.parapet.addBoulder(x, floorY+ry*0.72, z, rx, ry, rz, 10, 7, rng)
			if i < 3 {
				// Second stacked stone tier near the front.
				mats.parapet.addBoulder(x*0.97, floorY+ry*1.45, z*0.97, rx*0.80, ry*0.62, rz*0.80, 10, 6, rng)
			}
		}
	}

	// Interior reinforcing sandbags tucked along the firing sill and front corners.
	for _, bx := range []float64{-0.20, 0.20} {
		mats.structure.addSandbag(bx, floorY+0.26, 0.94, 0.38, 0.12, 0.22, (rng.float64()-0.5)*0.14)
	}
	mats.structure.addSandbag(-0.62, floorY+0.12, 0.84, 0.40, 0.13, 0.22, 0.45)
	mats.structure.addSandbag(0.62, floorY+0.12, 0.84, 0.40, 0.13, 0.22, -0.45)

	// Angled desert sun-shade camo poles and wide draped netting canopy.
	if camoNet {
		pFL := msnpnV3(-1.32, floorY+1.34, 1.18)
		pFR := msnpnV3(1.32, floorY+1.34, 1.18)
		pRL := msnpnV3(-1.38, floorY+1.58, -1.36)
		pRR := msnpnV3(1.38, floorY+1.58, -1.36)
		msnpnAddCamoPoleFrame(mats, floorY, pFL, pFR, pRL, pRR, true)
		msnpnAddDrapedCanopy(mats.camoNet, pFL, pFR, pRL, pRR, 0.20, 0.50, rng)
	}

	// Interior spotting post props.
	if props {
		msnpnAddTacticalProps(mats, floorY, 0.0, -0.10, 1.0, rng)
	}
}

// Adds 4 corner support poles, top ridge cables, and anchored guy-lines.
func msnpnAddCamoPoleFrame(mats *msnpnMaterials, floorY float64, pFL, pFR, pRL, pRR math3d.Vec3, addGuyLines bool) {
	tops := []math3d.Vec3{pFL, pFR, pRL, pRR}
	for _, top := range tops {
		base := msnpnV3(float64(top.X)*0.96, floorY, float64(top.Z)*0.96)
		mats.poles.addCylinder(base, top, 0.024, 0.020, 8, true, true)
		// Top pole cap / spreader disc.
		mats.accent.addCylinder(msnpnAdd(top, msnpnV3(0, -0.02, 0)), msnpnAdd(top, msnpnV3(0, 0.02, 0)), 0.055, 0.048, 8, true, true)
		if addGuyLines {
			sx := 1.0
			if top.X < 0 {
				sx = -1.0
			}
			sz := 1.0
			if top.Z < 0 {
				sz = -1.0
			}
			stake := msnpnV3(float64(top.X)+sx*0.20, floorY, float64(top.Z)+sz*0.18)
			mats.poles.addCylinder(top, stake, 0.007, 0.007, 6, false, false)
			mats.accent.addCylinder(stake, msnpnAdd(stake, msnpnV3(0, 0.10, 0)), 0.016, 0.010, 6, true, true)
		}
	}
	// Perimeter tension cables & diagonal X-spreader lines supporting the netting.
	mats.poles.addCylinder(pFL, pFR, 0.010, 0.010, 6, false, false)
	mats.poles.addCylinder(pRL, pRR, 0.010, 0.010, 6, false, false)
	mats.poles.addCylinder(pFL, pRL, 0.010, 0.010, 6, false, false)
	mats.poles.addCylinder(pFR, pRR, 0.010, 0.010, 6, false, false)
	mats.poles.addCylinder(pFL, pRR, 0.008, 0.008, 6, false, false)
	mats.poles.addCylinder(pFR, pRL, 0.008, 0.008, 6, false, false)
}

// Adds a double-sided catenary-draped camouflage netting canopy with hanging edge skirts.
func msnpnAddDrapedCanopy(sub *msnpnSubmesh, pFL, pFR, pRL, pRR math3d.Vec3, sag, skirtDrop float64, rng *msnpnRNG) {
	nx, nz := 14, 14
	topGrid := make([][]math3d.Vec3, nx+1)
	botGrid := make([][]math3d.Vec3, nx+1)
	phaseX := rng.float64() * math.Pi * 2
	phaseZ := rng.float64() * math.Pi * 2

	for i := 0; i <= nx; i++ {
		u := float64(i) / float64(nx)
		topGrid[i] = make([]math3d.Vec3, nz+1)
		botGrid[i] = make([]math3d.Vec3, nz+1)
		for j := 0; j <= nz; j++ {
			v := float64(j) / float64(nz)
			front := msnpnLerp(pFL, pFR, u)
			rear := msnpnLerp(pRL, pRR, u)
			p := msnpnLerp(rear, front, v)

			// Natural catenary sag deepest at center, zero at corners.
			edgeU := 4.0 * u * (1.0 - u)
			edgeV := 4.0 * v * (1.0 - v)
			centerSag := sag * (0.35*(edgeU+edgeV) + 0.65*edgeU*edgeV)
			ripple := 0.025 * math.Sin(u*math.Pi*5.0+phaseX) * math.Cos(v*math.Pi*5.0+phaseZ) * (0.25 + 0.75*edgeU*edgeV)
			p.Y -= float32(centerSag + ripple)

			topGrid[i][j] = p
			botGrid[i][j] = msnpnAdd(p, msnpnV3(0, -0.018, 0))
		}
	}
	sub.addLoftedGrid(topGrid, false)
	sub.addLoftedGrid(botGrid, true)

	// Draped scalloped valance skirts hanging along front (+Z), left (-X), and right (+X) edges.
	msnpnAddNetSkirt(sub, pFL, pFR, skirtDrop*0.68, msnpnV3(0, 0, 0.08), rng)
	msnpnAddNetSkirt(sub, pRL, pFL, skirtDrop, msnpnV3(-0.08, 0, 0), rng)
	msnpnAddNetSkirt(sub, pFR, pRR, skirtDrop, msnpnV3(0.08, 0, 0), rng)
}

func msnpnAddNetSkirt(sub *msnpnSubmesh, p0, p1 math3d.Vec3, drop float64, outOffset math3d.Vec3, rng *msnpnRNG) {
	cols := 12
	rows := 4
	gridA := make([][]math3d.Vec3, cols+1)
	gridB := make([][]math3d.Vec3, cols+1)
	phase := rng.float64() * math.Pi * 2

	for i := 0; i <= cols; i++ {
		u := float64(i) / float64(cols)
		top := msnpnLerp(p0, p1, u)
		// Scalloped hem depth so the camouflage netting breaks straight silhouettes.
		localDrop := drop * (0.72 + 0.28*math.Abs(math.Sin(u*math.Pi*4.0+phase)))
		gridA[i] = make([]math3d.Vec3, rows+1)
		gridB[i] = make([]math3d.Vec3, rows+1)
		for j := 0; j <= rows; j++ {
			v := float64(j) / float64(rows)
			flutter := 0.03 * v * math.Sin(u*math.Pi*6.0+phase)
			p := msnpnAdd(top, msnpnV3(0, -localDrop*v, 0))
			p = msnpnAdd(p, msnpnScale(outOffset, v+flutter))
			gridA[i][j] = p
			gridB[i][j] = msnpnAdd(p, msnpnScale(outOffset, -0.18))
		}
	}
	sub.addLoftedGrid(gridA, false)
	sub.addLoftedGrid(gridB, true)
}

// Adds interior tactical props: shooting mat, tripod spotting scope, ammo box, and radio pack.
func msnpnAddTacticalProps(mats *msnpnMaterials, floorY, offsetX, offsetZ, scale float64, rng *msnpnRNG) {
	// 1. Padded prone shooting mat aligned with the front firing slit.
	matX := offsetX - 0.14*scale
	matZ := offsetZ - 0.12*scale
	matW := 0.78 * scale
	matL := 1.72 * scale
	matH := 0.032 * scale
	mats.mat.addBox(matX, floorY+matH*0.5, matZ, matW, matH, matL)
	// Padded elbow/chest reinforcement panel near the front of the mat.
	mats.mat.addBox(matX, floorY+matH+0.010*scale, matZ+0.34*scale, matW*0.86, 0.020*scale, 0.48*scale)
	// Front rolled bipod/muzzle bolster roll.
	mats.mat.addCylinder(
		msnpnV3(matX-matW*0.48, floorY+0.045*scale, matZ+matL*0.48),
		msnpnV3(matX+matW*0.48, floorY+0.045*scale, matZ+matL*0.48),
		0.045*scale, 0.045*scale, 10, true, true,
	)
	// Rear rolled carry straps.
	for _, sx := range []float64{-0.22, 0.22} {
		mats.accent.addBox(matX+sx*scale, floorY+matH+0.008*scale, matZ-matL*0.42, 0.04*scale, 0.012*scale, 0.14*scale)
	}

	// 2. Tripod-mounted tactical spotting scope positioned to the right, aimed through the slit (+Z).
	scopeX := offsetX + 0.48*scale + (rng.float64()-0.5)*0.04
	scopeZ := offsetZ + 0.56*scale + (rng.float64()-0.5)*0.04
	headY := floorY + 0.44*scale
	msnpnAddSpottingScope(mats, scopeX, floorY, scopeZ, headY, scale)

	// 3. Military steel ammo box placed to the left of the shooter's forward reach.
	ammoX := offsetX - 0.72*scale + (rng.float64()-0.5)*0.04
	ammoZ := offsetZ + 0.44*scale + (rng.float64()-0.5)*0.04
	ammoYaw := 0.24 + (rng.float64()-0.5)*0.18
	msnpnAddAmmoBox(mats, ammoX, floorY, ammoZ, ammoYaw, scale)

	// 4. Tactical field radio pack with handset & whip antenna near the rear-left.
	radioX := offsetX - 0.70*scale + (rng.float64()-0.5)*0.04
	radioZ := offsetZ - 0.42*scale + (rng.float64()-0.5)*0.04
	radioYaw := -0.35 + (rng.float64()-0.5)*0.20
	msnpnAddRadioPack(mats, radioX, floorY, radioZ, radioYaw, scale)

	// 5. Scattered spent brass shell casings beside the right side of the shooting mat.
	for i := 0; i < 4; i++ {
		cx := matX + 0.44*scale + (rng.float64()-0.5)*0.18*scale
		cz := matZ + 0.30*scale + (rng.float64()-0.5)*0.32*scale
		ang := rng.float64() * math.Pi * 2
		dx := math.Cos(ang) * 0.032 * scale
		dz := math.Sin(ang) * 0.032 * scale
		mats.accent.addCylinder(
			msnpnV3(cx-dx, floorY+0.008*scale, cz-dz),
			msnpnV3(cx+dx, floorY+0.008*scale, cz+dz),
			0.007*scale, 0.005*scale, 6, true, true,
		)
	}
}

func msnpnAddSpottingScope(mats *msnpnMaterials, cx, floorY, cz, headY, scale float64) {
	// 3 splayed tripod legs.
	spread := 0.24 * scale
	apex := msnpnV3(cx, headY-0.06*scale, cz)
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2.0*math.Pi/3.0) + 0.35
		foot := msnpnV3(cx+math.Cos(ang)*spread, floorY, cz+math.Sin(ang)*spread)
		mats.poles.addCylinder(foot, apex, 0.011*scale, 0.014*scale, 8, true, true)
		// Rubber foot tip.
		mats.opticsBody.addSphere(float64(foot.X), floorY+0.012*scale, float64(foot.Z), 0.016*scale, 0.014*scale, 0.016*scale, 8, 6)
	}
	// Center column & pan-tilt head.
	mats.opticsBody.addCylinder(msnpnV3(cx, headY-0.14*scale, cz), msnpnV3(cx, headY+0.02*scale, cz), 0.018*scale, 0.018*scale, 8, true, true)
	mats.opticsBody.addBox(cx, headY+0.03*scale, cz, 0.06*scale, 0.05*scale, 0.07*scale)

	// Main optical tube aimed forward (+Z) with slight upward elevation.
	tubeStart := msnpnV3(cx, headY+0.06*scale, cz-0.12*scale)
	tubeMid := msnpnV3(cx, headY+0.07*scale, cz+0.04*scale)
	tubeFront := msnpnV3(cx, headY+0.08*scale, cz+0.20*scale)
	mats.opticsBody.addCylinder(tubeStart, tubeMid, 0.026*scale, 0.034*scale, 12, true, true)
	mats.opticsBody.addCylinder(tubeMid, tubeFront, 0.034*scale, 0.044*scale, 12, true, true)
	// Angled eyepiece at the rear.
	eyeEnd := msnpnV3(cx, headY+0.11*scale, cz-0.20*scale)
	mats.opticsBody.addCylinder(tubeStart, eyeEnd, 0.020*scale, 0.018*scale, 10, true, true)
	// Focus ring collar.
	mats.accent.addCylinder(
		msnpnV3(cx, headY+0.068*scale, cz-0.01*scale),
		msnpnV3(cx, headY+0.072*scale, cz+0.03*scale),
		0.038*scale, 0.038*scale, 12, true, true,
	)
	// Front objective lens & rear eyepiece glass.
	mats.opticsLens.addCylinder(
		msnpnAdd(tubeFront, msnpnV3(0, 0, -0.008*scale)),
		msnpnAdd(tubeFront, msnpnV3(0, 0, 0.004*scale)),
		0.039*scale, 0.039*scale, 12, false, true,
	)
	mats.opticsLens.addCylinder(
		eyeEnd,
		msnpnAdd(eyeEnd, msnpnV3(0, 0.006*scale, -0.008*scale)),
		0.015*scale, 0.014*scale, 10, false, true,
	)
}

func msnpnAddAmmoBox(mats *msnpnMaterials, cx, floorY, cz, yaw, scale float64) {
	ax := msnpnV3(math.Cos(yaw), 0, -math.Sin(yaw))
	ay := msnpnV3(0, 1, 0)
	az := msnpnV3(math.Sin(yaw), 0, math.Cos(yaw))

	bw := 0.16 * scale
	bh := 0.20 * scale
	bl := 0.31 * scale
	center := msnpnV3(cx, floorY+bh*0.5, cz)
	mats.ammoBox.addOrientedBox(center, ax, ay, az, bw, bh, bl)
	// Overlapping hinged lid.
	lidCenter := msnpnV3(cx, floorY+bh+0.012*scale, cz)
	mats.ammoBox.addOrientedBox(lidCenter, ax, ay, az, bw+0.016*scale, 0.034*scale, bl+0.016*scale)
	// Front flip latch and top carry handle.
	latchPos := msnpnAdd(msnpnV3(cx, floorY+bh*0.76, cz), msnpnScale(az, bl*0.5+0.012*scale))
	mats.accent.addOrientedBox(latchPos, ax, ay, az, 0.042*scale, 0.062*scale, 0.018*scale)
	handleA := msnpnAdd(lidCenter, msnpnAdd(msnpnScale(az, -0.06*scale), msnpnV3(0, 0.025*scale, 0)))
	handleB := msnpnAdd(lidCenter, msnpnAdd(msnpnScale(az, 0.06*scale), msnpnV3(0, 0.025*scale, 0)))
	mats.accent.addCylinder(handleA, handleB, 0.009*scale, 0.009*scale, 6, true, true)
}

func msnpnAddRadioPack(mats *msnpnMaterials, cx, floorY, cz, yaw, scale float64) {
	ax := msnpnV3(math.Cos(yaw), 0, -math.Sin(yaw))
	ay := msnpnV3(0, 1, 0)
	az := msnpnV3(math.Sin(yaw), 0, math.Cos(yaw))

	rw := 0.28 * scale
	rh := 0.34 * scale
	rd := 0.15 * scale
	bodyCenter := msnpnV3(cx, floorY+rh*0.5, cz)
	mats.radioPack.addOrientedBox(bodyCenter, ax, ay, az, rw, rh, rd)
	// Lower battery module ridge.
	batCenter := msnpnV3(cx, floorY+0.055*scale, cz)
	mats.radioPack.addOrientedBox(batCenter, ax, ay, az, rw+0.016*scale, 0.11*scale, rd+0.014*scale)

	// Top control knobs.
	for _, kx := range []float64{-0.06, 0.01} {
		kBase := msnpnAdd(msnpnV3(cx, floorY+rh, cz), msnpnScale(ax, kx*scale))
		mats.accent.addCylinder(kBase, msnpnAdd(kBase, msnpnV3(0, 0.026*scale, 0)), 0.018*scale, 0.016*scale, 8, true, true)
	}
	// Whip antenna extending upward from top-right corner of the radio pack.
	antBase := msnpnAdd(msnpnV3(cx, floorY+rh, cz), msnpnScale(ax, 0.09*scale))
	antMid := msnpnAdd(antBase, msnpnV3(0.02*scale, 0.42*scale, -0.02*scale))
	antTip := msnpnAdd(antMid, msnpnV3(0.05*scale, 0.40*scale, -0.04*scale))
	mats.accent.addCylinder(antBase, msnpnAdd(antBase, msnpnV3(0, 0.045*scale, 0)), 0.016*scale, 0.012*scale, 8, true, true)
	mats.poles.addCylinder(msnpnAdd(antBase, msnpnV3(0, 0.04*scale, 0)), antMid, 0.008*scale, 0.005*scale, 6, true, true)
	mats.poles.addCylinder(antMid, antTip, 0.005*scale, 0.003*scale, 6, true, true)

	// Clipped handset resting on the side of the radio pack.
	handsetCenter := msnpnAdd(msnpnV3(cx, floorY+rh*0.60, cz), msnpnScale(ax, -rw*0.5-0.025*scale))
	mats.opticsBody.addOrientedBox(handsetCenter, ax, ay, az, 0.042*scale, 0.16*scale, 0.052*scale)
}

func msnpnAddBeam(sub *msnpnSubmesh, p0, p1 math3d.Vec3, radius float64) {
	sub.addCylinder(p0, p1, radius, radius, 6, true, true)
}

func msnpnFitAndGround(mats *msnpnMaterials, targetW, targetH, targetD float64) {
	subs := msnpnAllSubmeshes(mats)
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
			nx, ny, nz := msnpnNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = msnpnV3(nx, ny, nz)
		}
	}
}

type msnpnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msnpnSubmesh) addVertex(pos, norm math3d.Vec3, u, v float32) uint32 {
	nx, ny, nz := msnpnNormalize3(float64(norm.X), float64(norm.Y), float64(norm.Z))
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, msnpnV3(nx, ny, nz))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *msnpnSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := msnpnSub(p1, p0)
	e2 := msnpnSub(p2, p0)
	n := msnpnCross(e1, e2)
	if msnpnLenVec3(n) < 1e-10 {
		n = msnpnCross(msnpnSub(p2, p0), msnpnSub(p3, p0))
	}
	if msnpnLenVec3(n) < 1e-10 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *msnpnSubmesh) addLoftedGrid(grid [][]math3d.Vec3, flip bool) {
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
				m.addQuad(p01, p00, p10, p11, u1, v0, u0, v1)
			} else {
				m.addQuad(p10, p00, p01, p11, u1, v0, u0, v1)
			}
		}
	}
}

func (m *msnpnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		msnpnV3(cx, cy, cz),
		msnpnV3(1, 0, 0),
		msnpnV3(0, 1, 0),
		msnpnV3(0, 0, 1),
		sx, sy, sz,
	)
}

func (m *msnpnSubmesh) addOrientedBox(center, ax, ay, az math3d.Vec3, sx, sy, sz float64) {
	hx := msnpnScale(msnpnNormalizeVec3(ax), sx*0.5)
	hy := msnpnScale(msnpnNormalizeVec3(ay), sy*0.5)
	hz := msnpnScale(msnpnNormalizeVec3(az), sz*0.5)

	pt := func(ix, iy, iz float64) math3d.Vec3 {
		return msnpnAdd(center, msnpnAdd(msnpnScale(hx, ix), msnpnAdd(msnpnScale(hy, iy), msnpnScale(hz, iz))))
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

// Adds a pillowed sandbag oriented by yaw around Y.
func (m *msnpnSubmesh) addSandbag(cx, cy, cz, length, height, width, yaw float64) {
	rx, ry, rz := length*0.5, height*0.5, width*0.5
	segs, rings := 10, 6
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)

	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			// Flatten the underside slightly and pinch ends like a filled burlap sack.
			lx := rx * sp * ct
			ly := ry * cp
			if ly < 0 {
				ly *= 0.78
			}
			lz := rz * sp * st * (1.0 - 0.12*ct*ct)
			// Rotate around Y.
			px := cx + lx*cyaw + lz*syaw
			py := cy + ly
			pz := cz - lx*syaw + lz*cyaw

			nlx := sp * ct / math.Max(rx, 1e-6)
			nly := cp / math.Max(ry, 1e-6)
			nlz := sp * st / math.Max(rz, 1e-6)
			nx := nlx*cyaw + nlz*syaw
			nz := -nlx*syaw + nlz*cyaw
			m.addVertex(msnpnV3(px, py, pz), msnpnV3(nx, nly, nz), float32(u), float32(v))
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

// Adds a displaced desert sandstone boulder using deterministic harmonic facets.
func (m *msnpnSubmesh) addBoulder(cx, cy, cz, rx, ry, rz float64, segs, rings int, rng *msnpnRNG) {
	if segs < 5 || rings < 4 {
		return
	}
	p1 := rng.float64() * math.Pi * 2
	p2 := rng.float64() * math.Pi * 2
	p3 := rng.float64() * math.Pi * 2

	grid := make([][]math3d.Vec3, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]math3d.Vec3, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			disp := 1.0 +
				0.14*math.Sin(3.0*theta+p1)*sp +
				0.10*math.Cos(2.0*phi+p2) +
				0.08*math.Sin(5.0*theta-3.0*phi+p3)*sp
			if dy < -0.25 {
				dy = -0.25 + (dy+0.25)*0.45 // flatter base
			}
			grid[r][s] = msnpnV3(cx+dx*rx*disp, cy+dy*ry*disp, cz+dz*rz*disp)
		}
	}
	// Flat-shaded boulder quads for crisp rocky facets.
	for r := 0; r < rings; r++ {
		v0 := float32(r) / float32(rings)
		v1 := float32(r+1) / float32(rings)
		for s := 0; s < segs; s++ {
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			m.addQuad(grid[r][s], grid[r][s+1], grid[r+1][s+1], grid[r+1][s], u0, v0, u1, v1)
		}
	}
}

func (m *msnpnSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msnpnSub(p1, p0)
	length := msnpnLenVec3(axis)
	if length < 1e-8 {
		return
	}
	dir := msnpnScale(axis, 1.0/length)
	u, v := msnpnOrthoBasis(dir)

	base := uint32(len(m.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msnpnAdd(msnpnScale(u, ca), msnpnScale(v, sa))
		norm := msnpnNormalizeVec3(msnpnAdd(radial, msnpnScale(dir, slope)))
		q0 := msnpnAdd(p0, msnpnScale(radial, r0))
		q1 := msnpnAdd(p1, msnpnScale(radial, r1))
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
		n0 := msnpnScale(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msnpnAdd(msnpnScale(u, ca), msnpnScale(v, sa))
			q := msnpnAdd(p0, msnpnScale(radial, r0))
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
			radial := msnpnAdd(msnpnScale(u, ca), msnpnScale(v, sa))
			q := msnpnAdd(p1, msnpnScale(radial, r1))
			m.addVertex(q, dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *msnpnSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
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
			m.addVertex(msnpnV3(px, py, pz), msnpnV3(nx, ny, nz), float32(u), float32(v))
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

// Deterministic SplitMix64 PRNG.
type msnpnRNG struct {
	state uint64
}

func msnpnNewRNG(seed int64) *msnpnRNG {
	return &msnpnRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *msnpnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msnpnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func msnpnV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msnpnAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msnpnSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msnpnScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(float64(v.X) * s),
		Y: float32(float64(v.Y) * s),
		Z: float32(float64(v.Z) * s),
	}
}

func msnpnLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return msnpnAdd(msnpnScale(a, 1-t), msnpnScale(b, t))
}

func msnpnCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return msnpnV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func msnpnLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func msnpnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msnpnNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := msnpnNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return msnpnV3(nx, ny, nz)
}

func msnpnOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := msnpnV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = msnpnV3(1, 0, 0)
	}
	u := msnpnNormalizeVec3(msnpnCross(up, n))
	v := msnpnNormalizeVec3(msnpnCross(n, u))
	return u, v
}

func msnpnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msnpnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msnpnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsnipernest-*.tmp")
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
