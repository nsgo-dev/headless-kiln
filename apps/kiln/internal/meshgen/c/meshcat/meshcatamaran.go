package meshcat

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
	mctmrDefaultStyle   = "beach"
	mctmrDefaultSails   = true
	mctmrDefaultRudders = 0.0
	mctmrDefaultSeed    = int64(1)

	mctmrMinWidth  = 1.0
	mctmrMaxWidth  = 40.0
	mctmrMinDepth  = 2.0
	mctmrMaxDepth  = 60.0
	mctmrMinHeight = 1.5
	mctmrMaxHeight = 45.0

	mctmrMinRudderDeg = -30.0
	mctmrMaxRudderDeg = 30.0
)

var MeshcatamaranCommand = &clikit.Command{
	Name:    "meshcatamaran",
	Summary: "Generate procedural sailing catamaran GLBs (beach, cruiser, polynesian)",
	Define:  mctmrDefine,
}

type mctmrOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Sails   bool
	Rudders float64
	Seed    int64
}

type mctmrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sails     bool       `json:"sails"`
	Rudders   float64    `json:"rudders"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctmrResult struct {
	clikit.Result
	mctmrReport
}

func mctmrDefaultDimensions(style string) (width, depth, height float64) {
	switch style {
	case "cruiser":
		return 6.8, 13.5, 17.5
	case "polynesian":
		return 4.2, 11.0, 9.6
	default: // beach
		return 2.5, 5.2, 7.8
	}
}

func mctmrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sails   bool
		rudders float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mctmrDefaultStyle, "catamaran `style`: beach, cruiser, or polynesian")
	fs.Float64Var(&width, "width", 0, "overall beam `width` in meters (0 uses style default; or 1.0..40.0)")
	fs.Float64Var(&depth, "depth", 0, "overall hull length `depth` in meters (0 uses style default; or 2.0..60.0)")
	fs.Float64Var(&height, "height", 0, "overall mast `height` in meters (0 uses style default; or 1.5..45.0)")
	fs.BoolVar(&sails, "sails", mctmrDefaultSails, "hoist full mainsail and jib (false for bare mast and spars)")
	fs.Float64Var(&rudders, "rudders", mctmrDefaultRudders, "twin rudder steering `angle` in degrees (-30..30)")
	fs.Int64Var(&seed, "seed", mctmrDefaultSeed, "deterministic PRNG `seed` for sail stripes, rigging, and deck details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh catamaran takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh catamaran needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "beach", "cruiser", "polynesian":
		default:
			return clikit.Usagef("-style must be beach, cruiser, or polynesian, got %q", style)
		}

		if !mctmrIsFinite(width) || (width != 0 && (width < mctmrMinWidth || width > mctmrMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mctmrMinWidth, mctmrMaxWidth, width)
		}
		if !mctmrIsFinite(depth) || (depth != 0 && (depth < mctmrMinDepth || depth > mctmrMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mctmrMinDepth, mctmrMaxDepth, depth)
		}
		if !mctmrIsFinite(height) || (height != 0 && (height < mctmrMinHeight || height > mctmrMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mctmrMinHeight, mctmrMaxHeight, height)
		}
		if !mctmrIsFinite(rudders) || rudders < mctmrMinRudderDeg || rudders > mctmrMaxRudderDeg {
			return clikit.Usagef("-rudders must be in [%.0f, %.0f], got %v", mctmrMinRudderDeg, mctmrMaxRudderDeg, rudders)
		}

		opts := mctmrOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Sails:   sails,
			Rudders: rudders,
			Seed:    seed,
		}

		rep, err := mctmrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctmrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcatamaran"},
			mctmrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, sails=%t, rudders=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sails, rep.Rudders, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mctmrMaterials struct {
	hull       *mctmrSubmesh // Primary fiberglass or carved hardwood twin hulls
	accent     *mctmrSubmesh // Waterline racing stripes, sail graphics, navy fascia, ochre motifs
	spar       *mctmrSubmesh // Anodized aluminum or lashed hardwood crossbeams, mast, boom, spreaders
	trampoline *mctmrSubmesh // Taut woven trampoline mesh, bow nets, coir lashings, battens
	sail       *mctmrSubmesh // Crisp Dacron mainsail & jib or woven pandanus crab-claw mat sail
	deck       *mctmrSubmesh // Non-skid hull pads, teak cockpit decking, or pandanus thatch shelter
	glass      *mctmrSubmesh // Tinted panoramic salon windows, portlights, and hatches
	hardware   *mctmrSubmesh // Stainless twin rudders, tiller bar, wheels, winches, shrouds, paddles
}

func mctmrAllSubmeshes(mats *mctmrMaterials) []*mctmrSubmesh {
	return []*mctmrSubmesh{
		mats.hull,
		mats.accent,
		mats.spar,
		mats.trampoline,
		mats.sail,
		mats.deck,
		mats.glass,
		mats.hardware,
	}
}

func mctmrMaterialDefs(style string, mats *mctmrMaterials) []struct {
	sub *mctmrSubmesh
	mat scenemodel.Material
} {
	switch style {
	case "cruiser":
		return []struct {
			sub *mctmrSubmesh
			mat scenemodel.Material
		}{
			{
				sub: mats.hull,
				mat: scenemodel.Material{
					Name:      "catamaran_fiberglass_hull",
					BaseColor: math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.97, W: 1.0},
					Roughness: 0.18,
					Metallic:  0.06,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "catamaran_navy_trim",
					BaseColor: math3d.Vec4{X: 0.08, Y: 0.17, Z: 0.29, W: 1.0},
					Roughness: 0.24,
					Metallic:  0.10,
				},
			},
			{
				sub: mats.spar,
				mat: scenemodel.Material{
					Name:      "catamaran_aluminum_spar",
					BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.83, W: 1.0},
					Roughness: 0.26,
					Metallic:  0.86,
				},
			},
			{
				sub: mats.trampoline,
				mat: scenemodel.Material{
					Name:      "catamaran_bow_net",
					BaseColor: math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.17, W: 1.0},
					Roughness: 0.78,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.sail,
				mat: scenemodel.Material{
					Name:        "catamaran_dacron_sail",
					DoubleSided: true,
					BaseColor:   math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.90, W: 1.0},
					Roughness:   0.58,
					Metallic:    0.02,
				},
			},
			{
				sub: mats.deck,
				mat: scenemodel.Material{
					Name:      "catamaran_teak_deck",
					BaseColor: math3d.Vec4{X: 0.65, Y: 0.46, Z: 0.26, W: 1.0},
					Roughness: 0.52,
					Metallic:  0.03,
				},
			},
			{
				sub: mats.glass,
				mat: scenemodel.Material{
					Name:      "catamaran_tinted_glass",
					BaseColor: math3d.Vec4{X: 0.06, Y: 0.13, Z: 0.20, W: 1.0},
					Roughness: 0.07,
					Metallic:  0.24,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "catamaran_stainless_hardware",
					BaseColor: math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.86, W: 1.0},
					Roughness: 0.20,
					Metallic:  0.92,
				},
			},
		}
	case "polynesian":
		return []struct {
			sub *mctmrSubmesh
			mat scenemodel.Material
		}{
			{
				sub: mats.hull,
				mat: scenemodel.Material{
					Name:      "catamaran_carved_timber",
					BaseColor: math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.13, W: 1.0},
					Roughness: 0.62,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "catamaran_ochre_motif",
					BaseColor: math3d.Vec4{X: 0.62, Y: 0.23, Z: 0.13, W: 1.0},
					Roughness: 0.70,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.spar,
				mat: scenemodel.Material{
					Name:      "catamaran_hardwood_spar",
					BaseColor: math3d.Vec4{X: 0.54, Y: 0.40, Z: 0.24, W: 1.0},
					Roughness: 0.68,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.trampoline,
				mat: scenemodel.Material{
					Name:      "catamaran_coir_lashing",
					BaseColor: math3d.Vec4{X: 0.55, Y: 0.44, Z: 0.29, W: 1.0},
					Roughness: 0.88,
					Metallic:  0.00,
				},
			},
			{
				sub: mats.sail,
				mat: scenemodel.Material{
					Name:      "catamaran_pandanus_sail",
					BaseColor: math3d.Vec4{X: 0.79, Y: 0.68, Z: 0.47, W: 1.0},
					Roughness: 0.84,
					Metallic:  0.00,
				},
			},
			{
				sub: mats.deck,
				mat: scenemodel.Material{
					Name:      "catamaran_thatch_deck",
					BaseColor: math3d.Vec4{X: 0.70, Y: 0.58, Z: 0.36, W: 1.0},
					Roughness: 0.88,
					Metallic:  0.00,
				},
			},
			{
				sub: mats.glass,
				mat: scenemodel.Material{
					Name:      "catamaran_shell_inlay",
					BaseColor: math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.80, W: 1.0},
					Roughness: 0.28,
					Metallic:  0.12,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "catamaran_ironwood_paddle",
					BaseColor: math3d.Vec4{X: 0.25, Y: 0.15, Z: 0.09, W: 1.0},
					Roughness: 0.58,
					Metallic:  0.02,
				},
			},
		}
	default: // beach
		return []struct {
			sub *mctmrSubmesh
			mat scenemodel.Material
		}{
			{
				sub: mats.hull,
				mat: scenemodel.Material{
					Name:      "catamaran_gelcoat_hull",
					BaseColor: math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.97, W: 1.0},
					Roughness: 0.22,
					Metallic:  0.05,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "catamaran_racing_stripe",
					BaseColor: math3d.Vec4{X: 0.10, Y: 0.32, Z: 0.58, W: 1.0},
					Roughness: 0.30,
					Metallic:  0.08,
				},
			},
			{
				sub: mats.spar,
				mat: scenemodel.Material{
					Name:      "catamaran_aluminum_spar",
					BaseColor: math3d.Vec4{X: 0.74, Y: 0.78, Z: 0.82, W: 1.0},
					Roughness: 0.26,
					Metallic:  0.86,
				},
			},
			{
				sub: mats.trampoline,
				mat: scenemodel.Material{
					Name:      "catamaran_trampoline_mesh",
					BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0},
					Roughness: 0.80,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.sail,
				mat: scenemodel.Material{
					Name:        "catamaran_dacron_sail",
					DoubleSided: true,
					BaseColor:   math3d.Vec4{X: 0.96, Y: 0.96, Z: 0.94, W: 1.0},
					Roughness:   0.56,
					Metallic:    0.02,
				},
			},
			{
				sub: mats.deck,
				mat: scenemodel.Material{
					Name:      "catamaran_nonskid_pad",
					BaseColor: math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.86, W: 1.0},
					Roughness: 0.68,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.glass,
				mat: scenemodel.Material{
					Name:      "catamaran_compass_lens",
					BaseColor: math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.32, W: 1.0},
					Roughness: 0.08,
					Metallic:  0.20,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "catamaran_stainless_hardware",
					BaseColor: math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.86, W: 1.0},
					Roughness: 0.20,
					Metallic:  0.92,
				},
			},
		}
	}
}

func mctmrBuild(opts mctmrOptions) (*scenemodel.Built, mctmrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mctmrDefaultStyle
	}
	switch style {
	case "beach", "cruiser", "polynesian":
	default:
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mctmrDefaultDimensions(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}

	if !mctmrIsFinite(width) || width < mctmrMinWidth || width > mctmrMaxWidth {
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: width out of range: %v", width)
	}
	if !mctmrIsFinite(depth) || depth < mctmrMinDepth || depth > mctmrMaxDepth {
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: depth out of range: %v", depth)
	}
	if !mctmrIsFinite(height) || height < mctmrMinHeight || height > mctmrMaxHeight {
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: height out of range: %v", height)
	}
	if !mctmrIsFinite(opts.Rudders) || opts.Rudders < mctmrMinRudderDeg || opts.Rudders > mctmrMaxRudderDeg {
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: rudders angle out of range: %v", opts.Rudders)
	}

	mats := &mctmrMaterials{
		hull:       &mctmrSubmesh{},
		accent:     &mctmrSubmesh{},
		spar:       &mctmrSubmesh{},
		trampoline: &mctmrSubmesh{},
		sail:       &mctmrSubmesh{},
		deck:       &mctmrSubmesh{},
		glass:      &mctmrSubmesh{},
		hardware:   &mctmrSubmesh{},
	}
	rng := mctmrNewRNG(opts.Seed)
	rudderRad := opts.Rudders * math.Pi / 180.0

	switch style {
	case "beach":
		mctmrBuildBeach(mats, opts.Sails, rudderRad, rng)
	case "cruiser":
		mctmrBuildCruiser(mats, opts.Sails, rudderRad, rng)
	case "polynesian":
		mctmrBuildPolynesian(mats, opts.Sails, rudderRad, rng)
	}

	// Fit to requested dimensions, centered on XZ and grounded at minY == 0.
	mctmrFitAndGround(mats, width, height, depth)

	matDefs := mctmrMaterialDefs(style, mats)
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("catamaran")
	if err := root.AddChild(node); err != nil {
		return nil, mctmrReport{}, fmt.Errorf("gen mesh catamaran: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"catamaran": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "catamaran",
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

	rep := mctmrReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Sails:     opts.Sails,
		Rudders:   opts.Rudders,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mctmrCleanVec3(bMin),
		BoundsMax: mctmrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mctmrWriteGLB(outPath string, opts mctmrOptions) (mctmrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mctmrReport{}, errors.New("gen mesh catamaran: output path is required")
	}
	built, rep, err := mctmrBuild(opts)
	if err != nil {
		return mctmrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctmrReport{}, fmt.Errorf("gen mesh catamaran: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctmrReport{}, fmt.Errorf("gen mesh catamaran: mkdir: %w", err)
	}
	if err := mctmrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctmrReport{}, fmt.Errorf("gen mesh catamaran: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mctmrBuildBeach builds a nimble Hobie-style twin-hull beach racing catamaran
// with sleek banana hulls, anodized aluminum crossbeams and dolphin striker,
// taut black trampoline mesh deck, tall tapered mast, battened Dacron mainsail
// with racing stripes, jib, and steerable twin kick-up rudders with tiller bar.
func mctmrBuildBeach(mats *mctmrMaterials, sails bool, rudderRad float64, rng *mctmrRNG) {
	const (
		hullX      = 1.02
		hullLen    = 5.10 // z from -2.55 (stern) to +2.55 (bow)
		halfLen    = hullLen * 0.5
		deckY      = 0.62
		beamFrontZ = 0.72
		beamAftZ   = -1.42
		beamY      = 0.78
		mastBaseY  = 0.82
		mastTopY   = 7.80
		boomY      = 1.48
		boomEndZ   = -1.78
	)

	// 1. Twin asymmetrical banana hulls (+X starboard, -X port).
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		mctmrAddBananaHull(mats.hull, mats.accent, mats.deck, cx, side, halfLen, 0.24, deckY)
	}

	// 2. Corner pylons, forward/aft crossbeams, sidebars, and dolphin striker.
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		// Cast aluminum pylons rising from hull decks to crossbeams.
		mats.spar.addCylinder(mctmrV3(cx, deckY-0.06, beamFrontZ), mctmrV3(cx, beamY, beamFrontZ), 0.055, 0.048, 10, true, true)
		mats.spar.addCylinder(mctmrV3(cx, deckY-0.06, beamAftZ), mctmrV3(cx, beamY, beamAftZ), 0.055, 0.048, 10, true, true)
		// Longitudinal trampoline sidebar rails.
		mats.spar.addCylinder(mctmrV3(cx*0.92, beamY, beamAftZ-0.04), mctmrV3(cx*0.92, beamY, beamFrontZ+0.04), 0.032, 0.032, 10, true, true)
	}

	// Forward & aft transverse crossbeams.
	mats.spar.addCylinder(mctmrV3(-hullX-0.06, beamY, beamFrontZ), mctmrV3(hullX+0.06, beamY, beamFrontZ), 0.052, 0.052, 12, true, true)
	mats.spar.addCylinder(mctmrV3(-hullX-0.06, beamY, beamAftZ), mctmrV3(hullX+0.06, beamY, beamAftZ), 0.048, 0.048, 12, true, true)

	// Mainsheet traveler track atop aft crossbar.
	mats.hardware.addBox(0, beamY+0.055, beamAftZ, hullX*1.75, 0.025, 0.032)
	mats.hardware.addBox(0, beamY+0.075, beamAftZ, 0.09, 0.045, 0.065)

	// Under-beam dolphin striker post & tension rods under the front crossbar.
	strikerY := beamY - 0.24
	mats.spar.addCylinder(mctmrV3(0, beamY, beamFrontZ), mctmrV3(0, strikerY, beamFrontZ), 0.030, 0.024, 8, true, true)
	mats.hardware.addCylinder(mctmrV3(-hullX+0.04, beamY-0.02, beamFrontZ), mctmrV3(0, strikerY, beamFrontZ), 0.012, 0.012, 6, true, true)
	mats.hardware.addCylinder(mctmrV3(hullX-0.04, beamY-0.02, beamFrontZ), mctmrV3(0, strikerY, beamFrontZ), 0.012, 0.012, 6, true, true)

	// 3. Taut black woven trampoline mesh deck.
	trampHalfW := hullX*0.92 - 0.03
	trampMinZ := beamAftZ + 0.04
	trampMaxZ := beamFrontZ - 0.04
	trampLen := trampMaxZ - trampMinZ
	trampMidZ := (trampMinZ + trampMaxZ) * 0.5
	mats.trampoline.addBox(0, beamY, trampMidZ, trampHalfW*2.0, 0.022, trampLen)

	// Tactile woven mesh ribs and central hiking straps.
	for i := -3; i <= 3; i++ {
		z := trampMidZ + float64(i)*(trampLen/7.5)
		mats.trampoline.addBox(0, beamY+0.014, z, trampHalfW*1.96, 0.008, 0.024)
	}
	for i := -3; i <= 3; i++ {
		x := float64(i) * (trampHalfW / 3.4)
		mats.trampoline.addBox(x, beamY+0.014, trampMidZ, 0.024, 0.008, trampLen*0.96)
	}
	// Hiking straps & fore-trampoline pocket.
	mats.accent.addBox(-0.42, beamY+0.024, trampMidZ-0.18, 0.06, 0.016, trampLen*0.62)
	mats.accent.addBox(0.42, beamY+0.024, trampMidZ-0.18, 0.06, 0.016, trampLen*0.62)
	mats.trampoline.addBox(0, beamY+0.035, trampMaxZ-0.22, 0.44, 0.045, 0.28)

	// 4. Mast, spreaders, boom, and standing rigging.
	mats.hardware.addCylinder(mctmrV3(0, beamY+0.02, beamFrontZ), mctmrV3(0, mastBaseY+0.08, beamFrontZ), 0.062, 0.056, 12, true, true)
	mats.spar.addCylinder(mctmrV3(0, mastBaseY, beamFrontZ), mctmrV3(0, mastTopY, beamFrontZ), 0.058, 0.034, 12, true, true)
	// Masthead crane & wind vane.
	mats.hardware.addBox(0, mastTopY-0.04, beamFrontZ-0.08, 0.035, 0.045, 0.22)
	mats.glass.addSphere(0, mastTopY+0.02, beamFrontZ, 0.04, 0.04, 0.04, 8, 6)

	// Twin diamond spreaders at ~56% mast height.
	spreaderY := mastBaseY + (mastTopY-mastBaseY)*0.56
	for _, side := range []float64{-1.0, 1.0} {
		tip := mctmrV3(side*0.48, spreaderY+0.04, beamFrontZ-0.14)
		mats.spar.addCylinder(mctmrV3(0, spreaderY, beamFrontZ), tip, 0.018, 0.012, 8, true, true)
		// Diamond wire from masthead through spreader tip to lower mast.
		mats.hardware.addCylinder(mctmrV3(0, mastTopY-0.25, beamFrontZ), tip, 0.007, 0.007, 6, true, true)
		mats.hardware.addCylinder(tip, mctmrV3(0, boomY+0.25, beamFrontZ), 0.007, 0.007, 6, true, true)
	}

	// Boom & gooseneck + mainsheet tackle.
	mats.spar.addCylinder(mctmrV3(0, boomY, beamFrontZ-0.02), mctmrV3(0, boomY-0.06, boomEndZ), 0.042, 0.034, 10, true, true)
	mats.hardware.addBox(0, boomY, beamFrontZ-0.04, 0.08, 0.09, 0.10)
	mats.hardware.addCylinder(mctmrV3(0, boomY-0.08, beamAftZ), mctmrV3(0, beamY+0.09, beamAftZ), 0.010, 0.010, 6, true, true)

	// Side shrouds & forestay bridle.
	shroudTopY := mastBaseY + (mastTopY-mastBaseY)*0.76
	for _, side := range []float64{-1.0, 1.0} {
		mats.hardware.addCylinder(
			mctmrV3(0, shroudTopY, beamFrontZ),
			mctmrV3(side*(hullX+0.12), deckY+0.02, beamFrontZ-0.78),
			0.009, 0.009, 6, true, true,
		)
	}
	bridleApex := mctmrV3(0, deckY+0.42, halfLen-0.24)
	mats.hardware.addCylinder(mctmrV3(0, shroudTopY+0.15, beamFrontZ), bridleApex, 0.009, 0.009, 6, true, true)
	for _, side := range []float64{-1.0, 1.0} {
		mats.hardware.addCylinder(bridleApex, mctmrV3(side*hullX, deckY+0.02, halfLen-0.12), 0.008, 0.008, 6, true, true)
	}

	// 5. Hoisted mainsail (with horizontal battens & racing stripe) and jib.
	if sails {
		windDir := 1.0
		if rng.float64() < 0.5 {
			windDir = -1.0
		}
		sailBaseY := boomY + 0.04
		sailHeadY := mastTopY - 0.16
		luffZ := beamFrontZ - 0.05
		clewZ := boomEndZ + 0.08
		headZ := beamFrontZ - 0.52 // Square-top racing roach

		// Mainsail canvas with camber & horizontal battens.
		mctmrAddBillowingSail(
			mats.sail, mats.trampoline, mats.accent,
			mctmrV3(0, sailBaseY, luffZ),
			mctmrV3(0, sailBaseY-0.05, clewZ),
			mctmrV3(0, sailHeadY, luffZ),
			mctmrV3(0, sailHeadY-0.06, headZ),
			0.26*windDir,
			6,                       // horizontal battens
			10,                      // u segments
			16,                      // v segments
			0.35+rng.float64()*0.15, // stripe band center
			0.16,                    // stripe band width
		)

		// Triangular racing jib along the forestay.
		jibHead := mctmrV3(0, shroudTopY+0.08, beamFrontZ+0.04)
		jibTack := mctmrV3(0, deckY+0.48, halfLen-0.28)
		jibClew := mctmrV3(0.14*windDir, beamY+0.52, beamFrontZ-0.18)
		mctmrAddTriangularSail(mats.sail, jibTack, jibClew, jibHead, 0.16*windDir, 8, 12)
	}

	// 6. Twin kick-up rudders, gudgeon castings, tiller arms, and tiller crossbar.
	transomZ := -halfLen + 0.04
	tillerFwd := 0.58
	tillerY := deckY + 0.16
	var portTip, stbdTip math3d.Vec3
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		// Upper & lower gudgeon brackets on transom.
		mats.hardware.addBox(cx, deckY-0.08, transomZ-0.04, 0.08, 0.06, 0.10)
		mats.hardware.addBox(cx, deckY-0.34, transomZ-0.04, 0.08, 0.06, 0.10)
		// Vertical pintle rod.
		mats.hardware.addCylinder(mctmrV3(cx, deckY-0.42, transomZ-0.08), mctmrV3(cx, tillerY+0.04, transomZ-0.08), 0.016, 0.016, 8, true, true)

		// Steered rudder head & swept hydrodynamic blade.
		pivot := mctmrV3(cx, 0, transomZ-0.08)
		mctmrAddSteeredRudder(mats.hardware, mats.accent, pivot, deckY-0.02, 0.06, 0.24, 0.036, rudderRad)

		// Tiller arm extending forward from rudder head, rotated by rudderRad.
		armDx := math.Sin(rudderRad) * tillerFwd
		armDz := math.Cos(rudderRad) * tillerFwd
		tip := mctmrV3(cx+armDx, tillerY, transomZ-0.08+armDz)
		mats.spar.addCylinder(mctmrV3(cx, tillerY, transomZ-0.08), tip, 0.020, 0.018, 8, true, true)
		if side < 0 {
			portTip = tip
		} else {
			stbdTip = tip
		}
	}
	// Stainless tiller crossbar connecting both rudders + hiking stick extension.
	mats.hardware.addCylinder(portTip, stbdTip, 0.016, 0.016, 8, true, true)
	midTiller := mctmrLerp(portTip, stbdTip, 0.5)
	extEnd := mctmrAdd(midTiller, mctmrV3(0.32, 0.08, 0.72))
	mats.hardware.addCylinder(midTiller, extEnd, 0.012, 0.010, 6, true, true)
}

// mctmrAddBananaHull lofts a sleek wave-piercing banana hull along Z.
func mctmrAddBananaHull(hull, accent, deck *mctmrSubmesh, cx, side, halfLen, halfBeam, deckY float64) {
	const stations = 18
	const ringPts = 12
	rings := make([][]math3d.Vec3, stations+1)

	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations) // 0 = stern (-halfLen), 1 = bow (+halfLen)
		z := -halfLen + t*2.0*halfLen

		// Longitudinal width envelope: broad midship, fine wave-piercing bow, tapered stern.
		var wScale float64
		if t < 0.12 {
			u := t / 0.12
			wScale = 0.52 + 0.34*math.Sin(u*math.Pi*0.5)
		} else if t < 0.58 {
			wScale = 0.86 + 0.14*math.Sin(((t-0.12)/0.46)*math.Pi)
		} else {
			u := (t - 0.58) / 0.42
			wScale = math.Max(0.06, 0.86*math.Pow(math.Max(0, 1.0-u), 1.35))
		}

		// Banana rocker curve: keel lowest midships, sweeping upward at bow and stern.
		rocker := 0.24 * math.Pow((t-0.46)/0.54, 2.0)
		keelY := 0.02 + rocker
		sheerY := deckY + 0.08*math.Pow(math.Max(0, t-0.55)/0.45, 1.6) - 0.04*math.Pow(math.Max(0, 0.25-t)/0.25, 1.5)
		bw := halfBeam * wScale

		ring := make([]math3d.Vec3, ringPts)
		for j := 0; j < ringPts; j++ {
			ang := float64(j) / float64(ringPts) * 2.0 * math.Pi
			// Parameterize cross section: bottom V-keel at -pi/2, rounded bilge, flat crowned deck at +pi/2.
			sa := math.Sin(ang)
			ca := math.Cos(ang)
			// Slight inward asymmetry on beach hulls.
			asym := 1.0
			if ca*side < 0 {
				asym = 0.88
			}
			px := cx + ca*bw*asym
			var py float64
			if sa < 0 {
				// Deep V-bottom
				py = keelY + (sheerY-keelY)*0.55*(1.0-math.Pow(-sa, 0.72))
			} else {
				// Freeboard & crowned foredeck
				py = keelY + (sheerY-keelY)*(0.55+0.45*math.Pow(sa, 0.65))
			}
			ring[j] = mctmrV3(px, py, z)
		}
		rings[i] = ring
	}
	hull.addLoft(rings, true, true)

	// Racing waterline/flank accent stripe along outer hull side.
	stripeRings := make([][]math3d.Vec3, 0, 12)
	for i := 2; i <= stations-2; i++ {
		t := float64(i) / float64(stations)
		z := -halfLen + t*2.0*halfLen
		wScale := 0.86 + 0.14*math.Sin(t*math.Pi)
		if t > 0.58 {
			u := (t - 0.58) / 0.42
			wScale = math.Max(0.10, 0.86*math.Pow(math.Max(0, 1.0-u), 1.35))
		}
		ox := cx + side*(halfBeam*wScale+0.008)
		yMid := deckY - 0.12
		stripeRings = append(stripeRings, []math3d.Vec3{
			mctmrV3(ox, yMid-0.045, z),
			mctmrV3(ox+side*0.010, yMid-0.045, z),
			mctmrV3(ox+side*0.010, yMid+0.045, z),
			mctmrV3(ox, yMid+0.045, z),
		})
	}
	accent.addLoft(stripeRings, true, true)

	// Non-skid top deck pad along mid-hull.
	deck.addBox(cx, deckY+0.01, -0.30, halfBeam*1.1, 0.025, halfLen*1.05)
}

// mctmrBuildCruiser builds a luxury tropical charter sailing catamaran with
// wide high-freeboard twin yacht hulls, aft swim steps, bridgedeck salon cabin
// with tinted panoramic windows, cantilevered hardtop coachroof, aft teak
// cockpit with dining table and dual helm stations, bow nets, mast, and sails.
func mctmrBuildCruiser(mats *mctmrMaterials, sails bool, rudderRad float64, rng *mctmrRNG) {
	const (
		hullX      = 2.38
		hullHalfW  = 0.96
		halfLen    = 6.65 // z from -6.65 (stern) to +6.65 (bow)
		hullTopY   = 1.82
		bridgeBotY = 1.18
		bridgeTopY = 1.62
		cabinTopY  = 3.22
		mastZ      = 1.65
		mastTopY   = 17.40
		boomY      = 3.95
		boomEndZ   = -4.40
	)

	// 1. Twin wide yacht hulls with aft swim-step transoms & side portlights.
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		mctmrAddCruiserHull(mats.hull, mats.accent, mats.deck, mats.glass, cx, side, halfLen, hullHalfW, hullTopY)
	}

	// 2. Bridgedeck base structure & aft teak cockpit sole.
	mats.hull.addBox(0, (bridgeBotY+bridgeTopY)*0.5, -0.75, hullX*2.0-0.25, bridgeTopY-bridgeBotY, 8.90)
	// Aft teak cockpit decking.
	mats.deck.addBox(0, bridgeTopY+0.025, -3.55, hullX*2.0-0.60, 0.05, 3.60)
	// Sidewalk teak inlays along both hull decks.
	for _, side := range []float64{-1.0, 1.0} {
		mats.deck.addBox(side*hullX, hullTopY+0.02, -0.20, hullHalfW*1.15, 0.04, 8.40)
	}

	// 3. Bridgedeck salon cabin with raked panoramic tinted windows & coachroof.
	cabinW := hullX*2.0 - 1.35
	cabinFrontZ := 2.45
	cabinAftZ := -2.05
	cabinMidZ := (cabinFrontZ + cabinAftZ) * 0.5
	cabinLen := cabinFrontZ - cabinAftZ

	// Lower cabin coaming wall.
	mats.hull.addBox(0, bridgeTopY+0.26, cabinMidZ, cabinW, 0.52, cabinLen)
	// Panoramic tinted glass wrap-around band (slightly inset with raked front).
	winBotY := bridgeTopY + 0.50
	winTopY := cabinTopY - 0.18
	mats.glass.addBox(0, (winBotY+winTopY)*0.5, cabinMidZ-0.06, cabinW-0.12, winTopY-winBotY, cabinLen-0.22)

	// Raked panoramic forward windshield & corner mullions.
	mctmrAddRakedWindshield(mats.glass, mats.accent, cabinW-0.16, winBotY, winTopY, cabinFrontZ+0.28, cabinFrontZ-0.36)
	for _, side := range []float64{-1.0, 1.0} {
		for _, pz := range []float64{-1.95, -0.60, 0.75} {
			mats.accent.addBox(side*(cabinW*0.5-0.04), (winBotY+winTopY)*0.5, pz, 0.09, winTopY-winBotY+0.04, 0.14)
		}
	}

	// Cantilevered hardtop coachroof extending over the aft cockpit.
	roofZMin := -4.95
	roofZMax := cabinFrontZ - 0.15
	roofMidZ := (roofZMin + roofZMax) * 0.5
	roofLen := roofZMax - roofZMin
	mats.hull.addBox(0, cabinTopY, roofMidZ, cabinW+0.24, 0.18, roofLen)
	// Navy trim fascia along roof edge.
	mats.accent.addBox(0, cabinTopY+0.02, roofMidZ, cabinW+0.30, 0.08, roofLen+0.06)

	// Roof aft support pillars & skylight hatches.
	for _, side := range []float64{-1.0, 1.0} {
		mats.hull.addCylinder(
			mctmrV3(side*(cabinW*0.5-0.10), bridgeTopY+0.04, -4.75),
			mctmrV3(side*(cabinW*0.5-0.10), cabinTopY-0.06, -4.65),
			0.09, 0.08, 10, true, true,
		)
	}
	for _, sx := range []float64{-1.05, 0.0, 1.05} {
		mats.glass.addBox(sx, cabinTopY+0.11, 0.15, 0.76, 0.04, 0.96)
		mats.accent.addBox(sx, cabinTopY+0.10, 0.15, 0.84, 0.03, 1.04)
	}
	// Stainless roof grab rails.
	for _, side := range []float64{-1.0, 1.0} {
		rx := side * (cabinW*0.5 - 0.18)
		mats.hardware.addCylinder(mctmrV3(rx, cabinTopY+0.22, -4.40), mctmrV3(rx, cabinTopY+0.22, 1.60), 0.025, 0.025, 8, true, true)
		for _, pz := range []float64{-4.30, -2.40, -0.40, 1.50} {
			mats.hardware.addCylinder(mctmrV3(rx, cabinTopY+0.08, pz), mctmrV3(rx, cabinTopY+0.22, pz), 0.020, 0.020, 6, true, true)
		}
	}

	// 4. Aft teak cockpit furniture & dual helm stations with steering wheels.
	// Aft U-bench seat & teak dining table.
	mats.hull.addBox(0, bridgeTopY+0.28, -4.85, cabinW-0.50, 0.48, 0.65)
	mats.deck.addBox(0, bridgeTopY+0.54, -4.85, cabinW-0.56, 0.08, 0.58)
	mats.deck.addBox(0, bridgeTopY+0.74, -3.55, 1.55, 0.07, 0.95)
	mats.hardware.addCylinder(mctmrV3(-0.42, bridgeTopY+0.04, -3.55), mctmrV3(-0.42, bridgeTopY+0.72, -3.55), 0.05, 0.05, 8, true, true)
	mats.hardware.addCylinder(mctmrV3(0.42, bridgeTopY+0.04, -3.55), mctmrV3(0.42, bridgeTopY+0.72, -3.55), 0.05, 0.05, 8, true, true)

	// Dual helm stations on port & starboard aft corners.
	for _, side := range []float64{-1.0, 1.0} {
		hx := side * (hullX - 0.32)
		hz := -2.55
		// Helm pedestal & instrument binnacle.
		mats.hull.addBox(hx, bridgeTopY+0.54, hz, 0.46, 0.96, 0.44)
		mats.glass.addBox(hx, bridgeTopY+0.96, hz-0.14, 0.34, 0.22, 0.12)
		// Spoked stainless steering wheel rotated proportionally to rudderRad.
		wheelCenter := mctmrV3(hx, bridgeTopY+0.98, hz-0.32)
		mctmrAddSteeringWheel(mats.hardware, wheelCenter, 0.34, 0.022, 6, rudderRad*2.5)
	}

	// 5. Foredeck compression beam, bowsprit, dual bow trampoline nets & stanchions.
	bowBeamZ := 5.45
	mats.spar.addCylinder(mctmrV3(-hullX, hullTopY-0.06, bowBeamZ), mctmrV3(hullX, hullTopY-0.06, bowBeamZ), 0.11, 0.11, 12, true, true)
	// Central foredeck walkway beam & bowsprit.
	mats.hull.addBox(0, hullTopY-0.06, 4.30, 0.56, 0.16, 2.75)
	mats.spar.addCylinder(mctmrV3(0, hullTopY-0.04, bowBeamZ-0.10), mctmrV3(0, hullTopY+0.12, halfLen+0.70), 0.065, 0.042, 10, true, true)
	// Martingale strut under bow beam.
	mats.spar.addCylinder(mctmrV3(0, hullTopY-0.08, bowBeamZ), mctmrV3(0, hullTopY-0.68, bowBeamZ), 0.045, 0.038, 8, true, true)
	mats.hardware.addCylinder(mctmrV3(0, hullTopY-0.68, bowBeamZ), mctmrV3(0, hullTopY+0.10, halfLen+0.62), 0.016, 0.016, 6, true, true)

	// Dual stretched black bow trampoline nets flanking the central walkway.
	netW := hullX - hullHalfW*0.55 - 0.32
	netLen := 2.40
	netZ := 4.10
	for _, side := range []float64{-1.0, 1.0} {
		nx := side * (0.34 + netW*0.5)
		mats.trampoline.addBox(nx, hullTopY-0.06, netZ, netW, 0.028, netLen)
		for k := -2; k <= 2; k++ {
			mats.trampoline.addBox(nx, hullTopY-0.042, netZ+float64(k)*0.45, netW*0.96, 0.012, 0.03)
		}
	}

	// Perimeter stainless stanchions & lifelines along both hulls.
	for _, side := range []float64{-1.0, 1.0} {
		ox := side * (hullX + hullHalfW*0.72)
		prevTop := mctmrV3(ox, hullTopY+0.68, -4.60)
		for idx, pz := range []float64{-4.60, -2.50, -0.40, 1.70, 3.80, 5.55} {
			curTop := mctmrV3(ox, hullTopY+0.68, pz)
			mats.hardware.addCylinder(mctmrV3(ox, hullTopY-0.02, pz), curTop, 0.020, 0.018, 6, true, true)
			if idx > 0 {
				mats.hardware.addCylinder(prevTop, curTop, 0.012, 0.012, 6, true, true)
				mats.hardware.addCylinder(
					mctmrV3(ox, hullTopY+0.36, float64(prevTop.Z)),
					mctmrV3(ox, hullTopY+0.36, float64(curTop.Z)),
					0.010, 0.010, 6, true, true,
				)
			}
			prevTop = curTop
		}
	}

	// 6. Cruising mast, double spreaders, boom, standing rigging & sails.
	mats.spar.addCylinder(mctmrV3(0, cabinTopY-0.10, mastZ), mctmrV3(0, mastTopY, mastZ), 0.145, 0.075, 14, true, true)
	// Double spreaders.
	for _, frac := range []float64{0.38, 0.68} {
		sy := cabinTopY + (mastTopY-cabinTopY)*frac
		span := 1.45 * (1.15 - frac*0.55)
		for _, side := range []float64{-1.0, 1.0} {
			tip := mctmrV3(side*span, sy+0.12, mastZ-0.24)
			mats.spar.addCylinder(mctmrV3(0, sy, mastZ), tip, 0.042, 0.024, 8, true, true)
		}
	}
	// Boom & stack-pack cradle.
	mats.spar.addCylinder(mctmrV3(0, boomY, mastZ-0.06), mctmrV3(0, boomY-0.14, boomEndZ), 0.095, 0.075, 12, true, true)
	mats.accent.addBox(0, boomY+0.09, (mastZ+boomEndZ)*0.5, 0.20, 0.16, mastZ-boomEndZ-0.30)

	// Cap shrouds & forestay.
	for _, side := range []float64{-1.0, 1.0} {
		mats.hardware.addCylinder(
			mctmrV3(0, mastTopY-0.60, mastZ),
			mctmrV3(side*(hullX+hullHalfW*0.60), hullTopY, mastZ-0.85),
			0.018, 0.018, 6, true, true,
		)
	}
	mats.hardware.addCylinder(
		mctmrV3(0, mastTopY-0.80, mastZ+0.08),
		mctmrV3(0, hullTopY+0.08, halfLen+0.55),
		0.020, 0.020, 6, true, true,
	)

	if sails {
		windDir := 1.0
		if rng.float64() < 0.5 {
			windDir = -1.0
		}
		// Full-battened cruising mainsail.
		mctmrAddBillowingSail(
			mats.sail, mats.trampoline, mats.accent,
			mctmrV3(0, boomY+0.16, mastZ-0.12),
			mctmrV3(0, boomY+0.04, boomEndZ+0.18),
			mctmrV3(0, mastTopY-0.35, mastZ-0.12),
			mctmrV3(0, mastTopY-0.55, mastZ-1.45),
			0.62*windDir,
			5,
			10,
			16,
			0.22+rng.float64()*0.14,
			0.09,
		)
		// Billowing genoa jib.
		jibHead := mctmrV3(0, mastTopY-0.95, mastZ+0.14)
		jibTack := mctmrV3(0, hullTopY+0.25, halfLen+0.35)
		jibClew := mctmrV3(0.45*windDir, hullTopY+1.40, mastZ-0.35)
		mctmrAddTriangularSail(mats.sail, jibTack, jibClew, jibHead, 0.42*windDir, 8, 12)
	}

	// 7. Twin under-hull balanced spade rudders steered by rudderRad.
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		pivot := mctmrV3(cx, 0, -halfLen+1.65)
		mctmrAddSteeredRudder(mats.hardware, mats.accent, pivot, 0.68, 0.02, 0.58, 0.085, rudderRad)
	}
}

// mctmrAddCruiserHull lofts a wide high-freeboard catamaran yacht hull with
// molded aft transom swim steps, navy sheer stripe, and cabin portlights.
func mctmrAddCruiserHull(hull, accent, deck, glass *mctmrSubmesh, cx, side, halfLen, halfBeam, topY float64) {
	const stations = 20
	const ringPts = 14
	rings := make([][]math3d.Vec3, stations+1)

	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations)
		z := -halfLen + t*2.0*halfLen

		var wScale float64
		if t < 0.14 {
			u := t / 0.14
			wScale = 0.72 + 0.24*math.Sin(u*math.Pi*0.5)
		} else if t < 0.62 {
			wScale = 0.96 + 0.04*math.Sin(((t-0.14)/0.48)*math.Pi)
		} else {
			u := (t - 0.62) / 0.38
			wScale = math.Max(0.08, 0.96*math.Pow(math.Max(0, 1.0-u), 1.28))
		}

		// Flat bottom midship with subtle forefoot rocker and stern lift.
		keelY := 0.04 + 0.32*math.Pow(math.Max(0, t-0.68)/0.32, 2.0) + 0.22*math.Pow(math.Max(0, 0.16-t)/0.16, 1.8)
		sheerY := topY + 0.18*math.Pow(math.Max(0, t-0.65)/0.35, 1.4)
		bw := halfBeam * wScale

		ring := make([]math3d.Vec3, ringPts)
		for j := 0; j < ringPts; j++ {
			ang := float64(j) / float64(ringPts) * 2.0 * math.Pi
			sa := math.Sin(ang)
			ca := math.Cos(ang)
			px := cx + ca*bw
			var py float64
			if sa < 0 {
				py = keelY + (sheerY-keelY)*0.42*(1.0-math.Pow(-sa, 0.65))
			} else {
				py = keelY + (sheerY-keelY)*(0.42+0.58*math.Pow(sa, 0.45))
			}
			ring[j] = mctmrV3(px, py, z)
		}
		rings[i] = ring
	}
	hull.addLoft(rings, true, true)

	// Aft molded swim-step stairs at transom.
	for step := 0; step < 3; step++ {
		sy := 0.38 + float64(step)*0.34
		sz := -halfLen - 0.18 + float64(step)*0.24
		hull.addBox(cx, sy, sz, halfBeam*1.28, 0.18, 0.34)
		deck.addBox(cx, sy+0.10, sz, halfBeam*1.20, 0.03, 0.30)
	}

	// Navy waterline sheer stripe & elongated hull cabin portlights on outer flank.
	ox := cx + side*(halfBeam*0.98)
	accent.addBox(ox, topY-0.28, -0.35, 0.04, 0.18, halfLen*1.35)
	for _, pz := range []float64{-2.20, 0.30, 2.50} {
		glass.addBox(ox+side*0.02, topY-0.58, pz, 0.05, 0.30, 1.35)
		accent.addBox(ox+side*0.01, topY-0.58, pz, 0.04, 0.36, 1.42)
	}
}

// mctmrAddRakedWindshield adds a forward-sloped panoramic cabin windshield with corner mullions.
func mctmrAddRakedWindshield(glass, trim *mctmrSubmesh, width, botY, topY, botZ, topZ float64) {
	hw := width * 0.5
	bl := mctmrV3(-hw, botY, botZ)
	br := mctmrV3(hw, botY, botZ)
	tr := mctmrV3(hw*0.94, topY, topZ)
	tl := mctmrV3(-hw*0.94, topY, topZ)
	n := mctmrNormalizeVec3(mctmrCross(mctmrSub(br, bl), mctmrSub(tl, bl)))
	if n.Z < 0 {
		n = mctmrScale(n, -1)
	}
	glass.addQuad(bl, br, tr, tl, n)
	glass.addQuad(tl, tr, br, bl, mctmrScale(n, -1))

	// Center & side mullions.
	for _, frac := range []float64{-1.0, -0.35, 0.35, 1.0} {
		p0 := mctmrV3(frac*hw, botY, botZ+0.02)
		p1 := mctmrV3(frac*hw*0.94, topY, topZ+0.02)
		trim.addCylinder(p0, p1, 0.042, 0.038, 6, true, true)
	}
}

// mctmrAddSteeringWheel builds a spoked stainless steel marine helm wheel.
func mctmrAddSteeringWheel(m *mctmrSubmesh, center math3d.Vec3, radius, tubeR float64, spokes int, rotRad float64) {
	const rimSegs = 20
	for i := 0; i < rimSegs; i++ {
		a0 := rotRad + float64(i)/float64(rimSegs)*2.0*math.Pi
		a1 := rotRad + float64(i+1)/float64(rimSegs)*2.0*math.Pi
		p0 := mctmrV3(float64(center.X)+math.Cos(a0)*radius, float64(center.Y)+math.Sin(a0)*radius, float64(center.Z))
		p1 := mctmrV3(float64(center.X)+math.Cos(a1)*radius, float64(center.Y)+math.Sin(a1)*radius, float64(center.Z))
		m.addCylinder(p0, p1, tubeR, tubeR, 6, true, true)
	}
	// Hub & radial spokes.
	m.addCylinder(mctmrAdd(center, mctmrV3(0, 0, -0.05)), mctmrAdd(center, mctmrV3(0, 0, 0.14)), 0.055, 0.045, 10, true, true)
	for s := 0; s < spokes; s++ {
		ang := rotRad + float64(s)/float64(spokes)*2.0*math.Pi
		p1 := mctmrV3(float64(center.X)+math.Cos(ang)*radius, float64(center.Y)+math.Sin(ang)*radius, float64(center.Z))
		m.addCylinder(center, p1, tubeR*0.65, tubeR*0.55, 6, true, true)
	}
}

// mctmrBuildPolynesian builds a traditional Pacific double-hulled voyaging
// catamaran (wa'a kaulua) with carved double-ended hardwood hulls, lashed
// crossbeams ('iako), slatted deck with thatched shelter (hale), crab-claw
// woven pandanus sail, and carved twin steering paddles (hoe uli).
func mctmrBuildPolynesian(mats *mctmrMaterials, sails bool, rudderRad float64, rng *mctmrRNG) {
	const (
		hullX    = 1.56
		halfLen  = 5.45 // z from -5.45 to +5.45
		hullTopY = 1.05
		beamY    = 1.18
		deckY    = 1.28
		mastZ    = 1.35
		mastTopY = 9.45
	)

	// 1. Twin carved hardwood double-ended dugout hulls with upturned prows.
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * hullX
		mctmrAddPolynesianHull(mats.hull, mats.accent, cx, side, halfLen, 0.44, hullTopY)
	}

	// 2. Lashed hardwood crossbeams ('iako) with braided coir lashing collars.
	beamZs := []float64{-2.65, -1.55, -0.45, 0.65, 1.75, 2.75}
	for _, bz := range beamZs {
		// Slightly arched crossbeam spanning both hulls.
		mats.spar.addCylinder(mctmrV3(-hullX-0.36, beamY-0.06, bz), mctmrV3(0, beamY+0.08, bz), 0.068, 0.075, 10, true, true)
		mats.spar.addCylinder(mctmrV3(0, beamY+0.08, bz), mctmrV3(hullX+0.36, beamY-0.06, bz), 0.075, 0.068, 10, true, true)
		// Thick coir lashing collars where each crossbeam binds to the hulls.
		for _, side := range []float64{-1.0, 1.0} {
			mats.trampoline.addCylinder(
				mctmrV3(side*hullX-0.14, beamY-0.05, bz),
				mctmrV3(side*hullX+0.14, beamY-0.05, bz),
				0.105, 0.105, 10, true, true,
			)
		}
	}

	// Longitudinal stringers & slatted hardwood central deck platform.
	for _, sx := range []float64{-1.05, -0.52, 0.0, 0.52, 1.05} {
		mats.spar.addCylinder(mctmrV3(sx, deckY-0.04, -2.85), mctmrV3(sx, deckY-0.04, 2.95), 0.042, 0.042, 8, true, true)
	}
	for i := 0; i < 19; i++ {
		pz := -2.55 + float64(i)*0.285
		mats.deck.addBox(0, deckY+0.02, pz, hullX*1.72, 0.045, 0.19)
	}

	// 3. Thatched pandanus deck shelter (hale) aft of the mast.
	haleZMin := -2.15
	haleZMax := 0.25
	haleMidZ := (haleZMin + haleZMax) * 0.5
	haleLen := haleZMax - haleZMin
	haleHalfW := 0.92
	eaveY := deckY + 0.88
	ridgeY := deckY + 1.56

	// Corner hardwood posts & ridgepole.
	for _, sx := range []float64{-haleHalfW, haleHalfW} {
		for _, sz := range []float64{haleZMin + 0.12, haleMidZ, haleZMax - 0.12} {
			mats.spar.addCylinder(mctmrV3(sx, deckY+0.02, sz), mctmrV3(sx, eaveY, sz), 0.045, 0.040, 8, true, true)
		}
		mats.spar.addCylinder(mctmrV3(sx, eaveY, haleZMin-0.08), mctmrV3(sx, eaveY, haleZMax+0.08), 0.045, 0.045, 8, true, true)
	}
	mats.spar.addCylinder(mctmrV3(0, ridgeY, haleZMin-0.18), mctmrV3(0, ridgeY, haleZMax+0.18), 0.052, 0.052, 8, true, true)

	// Pitched thatched roof panels on port & starboard slopes.
	for _, side := range []float64{-1.0, 1.0} {
		pEaveA := mctmrV3(side*(haleHalfW+0.18), eaveY-0.08, haleZMin-0.14)
		pEaveB := mctmrV3(side*(haleHalfW+0.18), eaveY-0.08, haleZMax+0.14)
		pRidgeA := mctmrV3(0, ridgeY+0.05, haleZMin-0.14)
		pRidgeB := mctmrV3(0, ridgeY+0.05, haleZMax+0.14)
		mctmrAddThickQuad(mats.deck, pEaveA, pEaveB, pRidgeB, pRidgeA, 0.09)
	}
	// Decorative ochre ridge cap & lashed doorway frame.
	mats.accent.addBox(0, ridgeY+0.09, haleMidZ, 0.16, 0.09, haleLen+0.32)

	// 4. Raked hardwood mast, crab-claw yard & boom, and coir standing stays.
	mastBase := mctmrV3(0, deckY+0.04, mastZ)
	mastTop := mctmrV3(0, mastTopY-1.60, mastZ+0.38)
	mats.spar.addCylinder(mastBase, mastTop, 0.095, 0.062, 12, true, true)
	// Lashed mast-step collar.
	mats.trampoline.addCylinder(mctmrV3(0, deckY+0.02, mastZ), mctmrV3(0, deckY+0.34, mastZ), 0.14, 0.12, 10, true, true)

	// Coir stays to port/starboard hulls and bow/stern.
	for _, side := range []float64{-1.0, 1.0} {
		mats.trampoline.addCylinder(mastTop, mctmrV3(side*hullX, hullTopY, mastZ-0.55), 0.018, 0.018, 6, true, true)
	}
	mats.trampoline.addCylinder(mastTop, mctmrV3(0, hullTopY+0.15, 2.85), 0.018, 0.018, 6, true, true)

	// Crab-claw rig spars (upper curved yard reaching mastTopY & lower curved boom).
	tack := mctmrV3(0, deckY+0.55, mastZ+0.95)
	upperPeak := mctmrV3(0, mastTopY, mastZ-1.45)
	lowerClew := mctmrV3(0, deckY+2.95, -3.25)

	mctmrAddCurvedSpar(mats.spar, tack, upperPeak, mctmrV3(0, 0.65, 0.45), 0.052, 0.028, 12)
	mctmrAddCurvedSpar(mats.spar, tack, lowerClew, mctmrV3(0, -0.55, 0.15), 0.048, 0.026, 12)

	// Woven pandanus crab-claw mat sail.
	if sails {
		windDir := 1.0
		if rng.float64() < 0.5 {
			windDir = -1.0
		}
		mctmrAddCrabClawSail(mats.sail, mats.trampoline, mats.accent, tack, upperPeak, lowerClew, 0.48*windDir, 10, 14)
	}

	// 5. Carved twin ironwood steering paddles (hoe uli) lashed to aft quarters.
	for _, side := range []float64{-1.0, 1.0} {
		pivot := mctmrV3(side*(hullX+0.26), hullTopY+0.08, -halfLen+1.65)
		// Coir lashing pivot loop.
		mats.trampoline.addSphere(float64(pivot.X), float64(pivot.Y), float64(pivot.Z), 0.09, 0.09, 0.09, 8, 6)
		// Handle rising forward-upward, long carved blade descending aft-downward, steered by rudderRad.
		sinR := math.Sin(rudderRad)
		cosR := math.Cos(rudderRad)
		handleTop := mctmrV3(float64(pivot.X)+sinR*0.55, float64(pivot.Y)+0.65, float64(pivot.Z)+cosR*0.65)
		bladeTip := mctmrV3(float64(pivot.X)-sinR*0.95, 0.06, float64(pivot.Z)-cosR*1.25)
		mats.hardware.addCylinder(handleTop, bladeTip, 0.036, 0.028, 8, true, true)
		// Broad carved steering blade at the lower half of the oar.
		bladeTop := mctmrLerp(pivot, bladeTip, 0.35)
		bladeMid := mctmrLerp(pivot, bladeTip, 0.72)
		mctmrAddPaddleBlade(mats.hardware, mats.accent, bladeTop, bladeMid, bladeTip, 0.24, 0.045, rudderRad)
	}
}

// mctmrAddPolynesianHull lofts a traditional double-ended Pacific dugout hull
// with upturned bow and stern prows and crimson-ochre sheer accent bands.
func mctmrAddPolynesianHull(hull, accent *mctmrSubmesh, cx, side, halfLen, halfBeam, topY float64) {
	const stations = 22
	const ringPts = 12
	rings := make([][]math3d.Vec3, stations+1)

	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations)
		z := -halfLen + t*2.0*halfLen

		// Symmetric double-ended canoe beam profile.
		s := math.Sin(t * math.Pi)
		wScale := math.Max(0.05, math.Pow(s, 0.85))

		// Sweeping rocker curving upward at both prows.
		endDist := math.Abs(t-0.5) * 2.0
		keelY := 0.02 + 0.58*math.Pow(endDist, 2.4)
		sheerY := topY + 0.55*math.Pow(endDist, 2.6)
		bw := halfBeam * wScale

		ring := make([]math3d.Vec3, ringPts)
		for j := 0; j < ringPts; j++ {
			ang := float64(j) / float64(ringPts) * 2.0 * math.Pi
			sa := math.Sin(ang)
			ca := math.Cos(ang)
			px := cx + ca*bw
			var py float64
			if sa < 0 {
				py = keelY + (sheerY-keelY)*0.58*(1.0-math.Pow(-sa, 0.78))
			} else {
				py = keelY + (sheerY-keelY)*(0.58+0.42*math.Pow(sa, 0.60))
			}
			ring[j] = mctmrV3(px, py, z)
		}
		rings[i] = ring
	}
	hull.addLoft(rings, true, true)

	// Carved ochre motif stripe along outer gunwale.
	accent.addBox(cx+side*(halfBeam*0.92), topY-0.14, 0, 0.04, 0.11, halfLen*1.12)
	// Decorative upturned prow caps.
	for _, endSign := range []float64{-1.0, 1.0} {
		accent.addCylinder(
			mctmrV3(cx, topY+0.42, endSign*(halfLen-0.12)),
			mctmrV3(cx, topY+0.68, endSign*(halfLen+0.08)),
			0.075, 0.032, 8, true, true,
		)
	}
}

// mctmrAddCurvedSpar builds a quadratic Bezier curved wooden spar.
func mctmrAddCurvedSpar(m *mctmrSubmesh, a, b, ctrlOffset math3d.Vec3, rStart, rEnd float64, segs int) {
	mid := mctmrAdd(mctmrLerp(a, b, 0.5), ctrlOffset)
	prev := a
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		mt := 1.0 - t
		cur := mctmrV3(
			mt*mt*float64(a.X)+2*mt*t*float64(mid.X)+t*t*float64(b.X),
			mt*mt*float64(a.Y)+2*mt*t*float64(mid.Y)+t*t*float64(b.Y),
			mt*mt*float64(a.Z)+2*mt*t*float64(mid.Z)+t*t*float64(b.Z),
		)
		r0 := rStart + (rEnd-rStart)*float64(i-1)/float64(segs)
		r1 := rStart + (rEnd-rStart)*t
		m.addCylinder(prev, cur, r0, r1, 8, true, true)
		prev = cur
	}
}

// mctmrAddSteeredRudder builds a vertical hydrodynamic rudder blade rotated by rudderRad around pivot.
func mctmrAddSteeredRudder(blade, trim *mctmrSubmesh, pivot math3d.Vec3, topY, botY, chord, thick, rudderRad float64) {
	sinR := math.Sin(rudderRad)
	cosR := math.Cos(rudderRad)
	// Local coords: u along chord (-Z aft), v along thickness (+X).
	toWorld := func(u, y, v float64) math3d.Vec3 {
		// Aft is -Z, rotated by rudderRad around Y.
		lx := v
		lz := -u
		wx := float64(pivot.X) + lx*cosR + lz*sinR
		wz := float64(pivot.Z) - lx*sinR + lz*cosR
		return mctmrV3(wx, y, wz)
	}

	const ySegs = 6
	const profPts = 8
	rings := make([][]math3d.Vec3, ySegs+1)
	for i := 0; i <= ySegs; i++ {
		t := float64(i) / float64(ySegs) // 0 = bottom, 1 = top
		y := botY + t*(topY-botY)
		c := chord * (0.72 + 0.28*math.Sin(t*math.Pi*0.75))
		th := thick * (0.65 + 0.35*t)
		rake := (1.0 - t) * chord * 0.35

		ring := make([]math3d.Vec3, profPts)
		for j := 0; j < profPts; j++ {
			ang := float64(j) / float64(profPts) * 2.0 * math.Pi
			// Symmetric foil cross-section.
			u := rake + (0.5-0.5*math.Cos(ang))*c
			v := math.Sin(ang) * th * 0.5
			ring[j] = toWorld(u, y, v)
		}
		rings[i] = ring
	}
	blade.addLoft(rings, true, true)
	// Accent stripe near top of rudder blade.
	trim.addBox(float64(pivot.X)-sinR*chord*0.45, topY-0.06, float64(pivot.Z)-cosR*chord*0.45, thick*1.15, 0.05, chord*0.42)
}

// mctmrAddPaddleBlade builds a flat carved steering oar blade along an angled shaft.
func mctmrAddPaddleBlade(blade, trim *mctmrSubmesh, top, mid, tip math3d.Vec3, width, thick, rudderRad float64) {
	sinR := math.Sin(rudderRad)
	cosR := math.Cos(rudderRad)
	sideVec := mctmrV3(cosR, 0, -sinR)
	thickVec := mctmrV3(sinR, 0, cosR)

	ringAt := func(c math3d.Vec3, w, th float64) []math3d.Vec3 {
		return []math3d.Vec3{
			mctmrAdd(mctmrAdd(c, mctmrScale(sideVec, -w*0.5)), mctmrScale(thickVec, -th*0.5)),
			mctmrAdd(mctmrAdd(c, mctmrScale(sideVec, w*0.5)), mctmrScale(thickVec, -th*0.5)),
			mctmrAdd(mctmrAdd(c, mctmrScale(sideVec, w*0.5)), mctmrScale(thickVec, th*0.5)),
			mctmrAdd(mctmrAdd(c, mctmrScale(sideVec, -w*0.5)), mctmrScale(thickVec, th*0.5)),
		}
	}
	rings := [][]math3d.Vec3{
		ringAt(top, width*0.35, thick),
		ringAt(mid, width, thick*0.85),
		ringAt(tip, width*0.42, thick*0.50),
	}
	blade.addLoft(rings, true, true)
	trim.addSphere(float64(mid.X), float64(mid.Y), float64(mid.Z), width*0.20, width*0.18, thick*0.85, 8, 6)
}

// mctmrAddBillowingSail creates a double-sided curved quadrilateral mainsail with
// realistic wind camber, optional horizontal battens, and an optional accent stripe band.
func mctmrAddBillowingSail(
	sail, batten, accent *mctmrSubmesh,
	tack, clew, headLuff, headLeech math3d.Vec3,
	camber float64,
	battenCount, uSegs, vSegs int,
	stripeCenter, stripeWidth float64,
) {
	pointAt := func(u, v float64) math3d.Vec3 {
		bot := mctmrLerp(tack, clew, u)
		top := mctmrLerp(headLuff, headLeech, u)
		p := mctmrLerp(bot, top, v)
		// Roach outward curve along leech (u == 1).
		roach := math.Sin(v*math.Pi) * u * 0.18
		p.Z -= float32(roach)
		// Parabolic wind belly peaking near 42% chord & mid-height.
		draftU := math.Sin(math.Pow(u, 0.82) * math.Pi)
		draftV := 0.28 + 0.72*math.Sin(v*math.Pi)
		p.X += float32(camber * draftU * draftV)
		return p
	}

	mctmrEmitDoubleSidedGrid(sail, accent, pointAt, uSegs, vSegs, stripeCenter, stripeWidth)

	// Horizontal full-length sail battens.
	for b := 1; b <= battenCount; b++ {
		v := float64(b) / float64(battenCount+1)
		prev := pointAt(0.02, v)
		for i := 1; i <= uSegs; i++ {
			u := 0.02 + 0.96*float64(i)/float64(uSegs)
			cur := pointAt(u, v)
			batten.addCylinder(prev, cur, 0.012, 0.012, 6, true, true)
			prev = cur
		}
	}
}

// mctmrAddTriangularSail creates a billowing triangular foresail (jib) with double-sided faces.
func mctmrAddTriangularSail(sail *mctmrSubmesh, tack, clew, head math3d.Vec3, camber float64, uSegs, vSegs int) {
	pointAt := func(u, v float64) math3d.Vec3 {
		// At v=0: tack..clew; at v=1: converges cleanly near head (small tip avoids degenerate zero-area quads).
		topL := mctmrLerp(tack, head, v)
		topR := mctmrLerp(clew, head, v)
		p := mctmrLerp(topL, topR, u)
		draft := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
		p.X += float32(camber * draft)
		return p
	}
	mctmrEmitDoubleSidedGrid(sail, nil, pointAt, uSegs, vSegs, -1, 0)
}

// mctmrAddCrabClawSail builds a traditional crescent/crab-claw woven pandanus sail
// stretched between the curved upper yard and lower boom with woven rib seams.
func mctmrAddCrabClawSail(
	sail, seam, accent *mctmrSubmesh,
	tack, upperPeak, lowerClew math3d.Vec3,
	camber float64,
	uSegs, vSegs int,
) {
	upperCtrl := mctmrAdd(mctmrLerp(tack, upperPeak, 0.5), mctmrV3(0, 0.65, 0.45))
	lowerCtrl := mctmrAdd(mctmrLerp(tack, lowerClew, 0.5), mctmrV3(0, -0.55, 0.15))

	quadBezier := func(a, c, b math3d.Vec3, t float64) math3d.Vec3 {
		mt := 1.0 - t
		return mctmrV3(
			mt*mt*float64(a.X)+2*mt*t*float64(c.X)+t*t*float64(b.X),
			mt*mt*float64(a.Y)+2*mt*t*float64(c.Y)+t*t*float64(b.Y),
			mt*mt*float64(a.Z)+2*mt*t*float64(c.Z)+t*t*float64(b.Z),
		)
	}

	pointAt := func(u, v float64) math3d.Vec3 {
		// v runs from 0 (lower boom) to 1 (upper yard); u runs from 0 (tack) to 1 (trailing edge).
		// Keep u >= 0.02 so the tack end isn't degenerate.
		uu := 0.02 + 0.98*u
		pLow := quadBezier(tack, lowerCtrl, lowerClew, uu)
		pUp := quadBezier(tack, upperCtrl, upperPeak, uu)
		p := mctmrLerp(pLow, pUp, v)
		// Classic crab-claw concave scallop along the trailing leech (u -> 1).
		scallop := math.Sin(v*math.Pi) * math.Pow(u, 2.0) * 0.55
		p.Z += float32(scallop)
		// Windward belly.
		draft := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
		p.X += float32(camber * draft)
		return p
	}

	mctmrEmitDoubleSidedGrid(sail, accent, pointAt, uSegs, vSegs, 0.50, 0.14)

	// Woven pandanus mat panel seam ribs.
	for s := 1; s <= 4; s++ {
		u := float64(s) / 5.0
		prev := pointAt(u, 0.0)
		for j := 1; j <= vSegs; j++ {
			v := float64(j) / float64(vSegs)
			cur := pointAt(u, v)
			seam.addCylinder(prev, cur, 0.011, 0.011, 5, true, true)
			prev = cur
		}
	}
}

// mctmrEmitDoubleSidedGrid tessellates a parametric surface into front and back
// faces with clean unit normals, routing an optional horizontal band to accent.
func mctmrEmitDoubleSidedGrid(
	mainSub, accentSub *mctmrSubmesh,
	pointAt func(u, v float64) math3d.Vec3,
	uSegs, vSegs int,
	stripeCenter, stripeWidth float64,
) {
	grid := make([][]math3d.Vec3, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		grid[j] = make([]math3d.Vec3, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			grid[j][i] = pointAt(u, v)
		}
	}

	for j := 0; j < vSegs; j++ {
		vMid := (float64(j) + 0.5) / float64(vSegs)
		target := mainSub
		if accentSub != nil && stripeWidth > 0 && math.Abs(vMid-stripeCenter) <= stripeWidth*0.5 {
			target = accentSub
		}
		for i := 0; i < uSegs; i++ {
			p00 := grid[j][i]
			p10 := grid[j][i+1]
			p11 := grid[j+1][i+1]
			p01 := grid[j+1][i]

			// Compute face normal; skip degenerate triangles near a pointed apex.
			n1 := mctmrCross(mctmrSub(p10, p00), mctmrSub(p11, p00))
			n2 := mctmrCross(mctmrSub(p11, p00), mctmrSub(p01, p00))
			nSum := mctmrAdd(n1, n2)
			if mctmrLenVec3(nSum) < 1e-8 {
				continue
			}
			n := mctmrNormalizeVec3(nSum)
			off := mctmrScale(n, 0.004)
			f00, f10, f11, f01 := mctmrAdd(p00, off), mctmrAdd(p10, off), mctmrAdd(p11, off), mctmrAdd(p01, off)
			b00, b10, b11, b01 := mctmrSub(p00, off), mctmrSub(p10, off), mctmrSub(p11, off), mctmrSub(p01, off)

			target.addQuad(f00, f10, f11, f01, n)
			target.addQuad(b01, b11, b10, b00, mctmrScale(n, -1))
		}
	}
}

// mctmrAddThickQuad creates a thin solid slab from a 4-vertex quad.
func mctmrAddThickQuad(m *mctmrSubmesh, a, b, c, d math3d.Vec3, thickness float64) {
	n := mctmrNormalizeVec3(mctmrCross(mctmrSub(b, a), mctmrSub(c, a)))
	off := mctmrScale(n, thickness*0.5)
	a1, b1, c1, d1 := mctmrAdd(a, off), mctmrAdd(b, off), mctmrAdd(c, off), mctmrAdd(d, off)
	a0, b0, c0, d0 := mctmrSub(a, off), mctmrSub(b, off), mctmrSub(c, off), mctmrSub(d, off)

	m.addQuad(a1, b1, c1, d1, n)
	m.addQuad(d0, c0, b0, a0, mctmrScale(n, -1))
	m.addQuad(a0, b0, b1, a1, mctmrNormalizeVec3(mctmrCross(mctmrSub(b0, a0), mctmrSub(b1, a0))))
	m.addQuad(b0, c0, c1, b1, mctmrNormalizeVec3(mctmrCross(mctmrSub(c0, b0), mctmrSub(c1, b0))))
	m.addQuad(c0, d0, d1, c1, mctmrNormalizeVec3(mctmrCross(mctmrSub(d0, c0), mctmrSub(d1, c0))))
	m.addQuad(d0, a0, a1, d1, mctmrNormalizeVec3(mctmrCross(mctmrSub(a0, d0), mctmrSub(a1, d0))))
}

// mctmrFitAndGround scales all submeshes to match (targetW, targetH, targetD),
// centers on X and Z, grounds minY to 0, and re-normalizes normals.
func mctmrFitAndGround(mats *mctmrMaterials, targetW, targetH, targetD float64) {
	subs := mctmrAllSubmeshes(mats)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)

	found := false
	for _, s := range subs {
		for _, p := range s.positions {
			found = true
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
		}
	}
	if !found {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mctmrNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
			s.normals[i] = mctmrV3(nx, ny, nz)
		}
	}
}

// Geometry accumulator for one PBR material submesh.
type mctmrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mctmrSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mctmrNormalizeVec3(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mctmrSubmesh) addQuad(a, b, c, d, normal math3d.Vec3) {
	n := mctmrNormalizeVec3(normal)
	// Ensure CCW winding matches normal.
	cross := mctmrCross(mctmrSub(b, a), mctmrSub(c, a))
	if mctmrDot(cross, n) < 0 {
		b, d = d, b
	}
	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, 1, 0)
	i2 := m.addVertex(c, n, 1, 1)
	i3 := m.addVertex(d, n, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mctmrSubmesh) addBox(cx, cy, cz, w, h, d float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	x0, x1 := cx-hw, cx+hw
	y0, y1 := cy-hh, cy+hh
	z0, z1 := cz-hd, cz+hd

	// +Z front
	m.addQuad(mctmrV3(x0, y0, z1), mctmrV3(x1, y0, z1), mctmrV3(x1, y1, z1), mctmrV3(x0, y1, z1), mctmrV3(0, 0, 1))
	// -Z back
	m.addQuad(mctmrV3(x1, y0, z0), mctmrV3(x0, y0, z0), mctmrV3(x0, y1, z0), mctmrV3(x1, y1, z0), mctmrV3(0, 0, -1))
	// +X right
	m.addQuad(mctmrV3(x1, y0, z1), mctmrV3(x1, y0, z0), mctmrV3(x1, y1, z0), mctmrV3(x1, y1, z1), mctmrV3(1, 0, 0))
	// -X left
	m.addQuad(mctmrV3(x0, y0, z0), mctmrV3(x0, y0, z1), mctmrV3(x0, y1, z1), mctmrV3(x0, y1, z0), mctmrV3(-1, 0, 0))
	// +Y top
	m.addQuad(mctmrV3(x0, y1, z1), mctmrV3(x1, y1, z1), mctmrV3(x1, y1, z0), mctmrV3(x0, y1, z0), mctmrV3(0, 1, 0))
	// -Y bottom
	m.addQuad(mctmrV3(x0, y0, z0), mctmrV3(x1, y0, z0), mctmrV3(x1, y0, z1), mctmrV3(x0, y0, z1), mctmrV3(0, -1, 0))
}

func (m *mctmrSubmesh) addCylinder(a, b math3d.Vec3, rA, rB float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mctmrSub(b, a)
	length := mctmrLenVec3(axis)
	if length < 1e-6 {
		return
	}
	dir := mctmrScale(axis, 1.0/length)
	u, v := mctmrOrthoBasis(dir)
	slope := (rA - rB) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mctmrAdd(mctmrScale(u, ca), mctmrScale(v, sa))
		n := mctmrNormalizeVec3(mctmrAdd(radial, mctmrScale(dir, slope)))
		pa := mctmrAdd(a, mctmrScale(radial, rA))
		pb := mctmrAdd(b, mctmrScale(radial, rB))
		m.addVertex(pa, n, float32(frac), 0)
		m.addVertex(pb, n, float32(frac), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if capA && rA > 1e-6 {
		nA := mctmrScale(dir, -1)
		cIdx := m.addVertex(a, nA, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mctmrAdd(mctmrScale(u, ca), mctmrScale(v, sa))
			m.addVertex(mctmrAdd(a, mctmrScale(radial, rA)), nA, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if capB && rB > 1e-6 {
		nB := dir
		cIdx := m.addVertex(b, nB, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mctmrAdd(mctmrScale(u, ca), mctmrScale(v, sa))
			m.addVertex(mctmrAdd(b, mctmrScale(radial, rB)), nB, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mctmrSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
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
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			unx, uny, unz := mctmrNormalize3(nx/rx, ny/ry, nz/rz)
			m.addVertex(mctmrV3(px, py, pz), mctmrV3(unx, uny, unz), float32(u), float32(v))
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

// addLoft connects a sequence of closed rings with outward-facing quads and optional end caps.
func (m *mctmrSubmesh) addLoft(rings [][]math3d.Vec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	ringLen := len(rings[0])
	if ringLen < 3 {
		return
	}

	ringCenter := func(ring []math3d.Vec3) math3d.Vec3 {
		var sx, sy, sz float64
		for _, p := range ring {
			sx += float64(p.X)
			sy += float64(p.Y)
			sz += float64(p.Z)
		}
		inv := 1.0 / float64(len(ring))
		return mctmrV3(sx*inv, sy*inv, sz*inv)
	}

	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		cMid := mctmrLerp(ringCenter(r0), ringCenter(r1), 0.5)
		for j := 0; j < ringLen; j++ {
			jn := (j + 1) % ringLen
			a, b, c, d := r0[j], r0[jn], r1[jn], r1[j]
			n := mctmrCross(mctmrSub(b, a), mctmrSub(c, a))
			if mctmrLenVec3(n) < 1e-9 {
				n = mctmrCross(mctmrSub(c, a), mctmrSub(d, a))
			}
			if mctmrLenVec3(n) < 1e-9 {
				continue
			}
			n = mctmrNormalizeVec3(n)
			faceCenter := mctmrScale(mctmrAdd(mctmrAdd(a, b), mctmrAdd(c, d)), 0.25)
			outward := mctmrSub(faceCenter, cMid)
			if mctmrDot(n, outward) < 0 {
				n = mctmrScale(n, -1)
			}
			m.addQuad(a, b, c, d, n)
		}
	}

	if capStart {
		c0 := ringCenter(rings[0])
		c1 := ringCenter(rings[1])
		nStart := mctmrNormalizeVec3(mctmrSub(c0, c1))
		m.addCapFan(rings[0], c0, nStart)
	}
	if capEnd {
		last := len(rings) - 1
		cEnd := ringCenter(rings[last])
		cPrev := ringCenter(rings[last-1])
		nEnd := mctmrNormalizeVec3(mctmrSub(cEnd, cPrev))
		m.addCapFan(rings[last], cEnd, nEnd)
	}
}

func (m *mctmrSubmesh) addCapFan(ring []math3d.Vec3, center, normal math3d.Vec3) {
	n := mctmrNormalizeVec3(normal)
	cIdx := m.addVertex(center, n, 0.5, 0.5)
	ringLen := len(ring)
	for j := 0; j < ringLen; j++ {
		a := ring[j]
		b := ring[(j+1)%ringLen]
		cross := mctmrCross(mctmrSub(a, center), mctmrSub(b, center))
		if mctmrLenVec3(cross) < 1e-10 {
			continue
		}
		if mctmrDot(cross, n) < 0 {
			a, b = b, a
		}
		ia := m.addVertex(a, n, float32(j)/float32(ringLen), 0)
		ib := m.addVertex(b, n, float32(j+1)/float32(ringLen), 1)
		m.indices = append(m.indices, cIdx, ia, ib)
	}
}

// Deterministic SplitMix64 PRNG.
type mctmrRNG struct {
	state uint64
}

func mctmrNewRNG(seed int64) *mctmrRNG {
	return &mctmrRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mctmrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctmrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mctmrV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mctmrAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mctmrSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mctmrScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(float64(v.X) * s), Y: float32(float64(v.Y) * s), Z: float32(float64(v.Z) * s)}
}

func mctmrLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mctmrAdd(mctmrScale(a, 1-t), mctmrScale(b, t))
}

func mctmrDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mctmrCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mctmrV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mctmrLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mctmrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mctmrNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mctmrNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mctmrV3(nx, ny, nz)
}

func mctmrOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mctmrV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mctmrV3(1, 0, 0)
	}
	u := mctmrNormalizeVec3(mctmrCross(up, n))
	v := mctmrNormalizeVec3(mctmrCross(n, u))
	return u, v
}

func mctmrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mctmrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mctmrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcatamaran-*.tmp")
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
