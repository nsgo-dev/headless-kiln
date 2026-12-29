package meshk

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

// mstvCommand builds the ramen-yatai, noodle-bar and crepe styles of kiln gen mesh kiosk, the models kiln gen mesh streetvendor made before it was merged into kiosk.
var mstvCommand = &clikit.Command{
	Name:   "meshkiosk",
	Define: mstvDefine,
}

const (
	mstvStyleYatai     = "yatai"
	mstvStyleCyberpunk = "cyberpunk"
	mstvStyleCrepe     = "crepe"

	mstvDefaultStyle = mstvStyleYatai
	mstvDefaultLit   = true
	mstvDefaultSeed  = int64(1)

	mstvMinDim = 0.6
	mstvMaxDim = 12.0
)

const (
	mstvMatWoodPrimary = iota
	mstvMatWoodDark
	mstvMatMetalDark
	mstvMatSteel
	mstvMatCorrugated
	mstvMatFabricPrimary
	mstvMatFabricAccent
	mstvMatCeramic
	mstvMatGlass
	mstvMatFood
	mstvMatGlowPrimary
	mstvMatGlowSecondary
	mstvMatCount
)

type mstvOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Lit       bool
	Stools    bool
	StoolsSet bool
	Seed      int64
}

type mstvReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Stools    bool       `json:"stools"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mstvResult struct {
	clikit.Result
	mstvReport
}

func mstvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		stools  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstvDefaultStyle, "street vendor cart `style`: yatai, cyberpunk, or crepe")
	fs.Float64Var(&width, "width", 0, "cart `width` in metres (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "cart `depth` in metres (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "cart `height` in metres (0 uses style default)")
	fs.BoolVar(&lit, "lit", mstvDefaultLit, "illuminate chochin paper lanterns, cyberpunk neon sign bars, or cafe string bulbs")
	fs.BoolVar(&stools, "stools", true, "include front customer barstools (defaults true for yatai and cyberpunk, false for crepe unless explicitly set)")
	fs.Int64Var(&seed, "seed", mstvDefaultSeed, "deterministic PRNG `seed` for prop placement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kiosk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kiosk needs -o <output.glb>")
		}

		stoolsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "stools" {
				stoolsSet = true
			}
		})

		opts := mstvOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Lit:       lit,
			Stools:    stools,
			StoolsSet: stoolsSet,
			Seed:      seed,
		}

		rep, err := mstvWriteGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh kiosk:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mstvResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshkiosk"},
			mstvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, stools=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Stools, rep.Seed,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mstvResolvedConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	defW   float64
	defD   float64
	defH   float64
	lit    bool
	stools bool
	seed   int64
}

func mstvDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mstvStyleCyberpunk:
		return 2.60, 1.50, 2.65
	case mstvStyleCrepe:
		return 2.10, 1.15, 2.30
	default: // yatai
		return 2.40, 1.35, 2.35
	}
}

func mstvResolveConfig(opts mstvOptions) (mstvResolvedConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstvDefaultStyle
	}
	switch style {
	case mstvStyleYatai, mstvStyleCyberpunk, mstvStyleCrepe:
	default:
		return mstvResolvedConfig{}, fmt.Errorf("gen mesh kiosk: -style must be yatai, cyberpunk, or crepe, got %q", style)
	}

	defW, defD, defH := mstvDefaultDims(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w < mstvMinDim || w > mstvMaxDim {
		return mstvResolvedConfig{}, fmt.Errorf("gen mesh kiosk: -width must be in [%.1f, %.1f], got %v", mstvMinDim, mstvMaxDim, w)
	}

	d := opts.Depth
	if d == 0 {
		d = defD
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < mstvMinDim || d > mstvMaxDim {
		return mstvResolvedConfig{}, fmt.Errorf("gen mesh kiosk: -depth must be in [%.1f, %.1f], got %v", mstvMinDim, mstvMaxDim, d)
	}

	h := opts.Height
	if h == 0 {
		h = defH
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < mstvMinDim || h > mstvMaxDim {
		return mstvResolvedConfig{}, fmt.Errorf("gen mesh kiosk: -height must be in [%.1f, %.1f], got %v", mstvMinDim, mstvMaxDim, h)
	}

	stools := opts.Stools
	if !opts.StoolsSet {
		stools = style == mstvStyleYatai || style == mstvStyleCyberpunk
	}

	return mstvResolvedConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		defW:   defW,
		defD:   defD,
		defH:   defH,
		lit:    opts.Lit,
		stools: stools,
		seed:   opts.Seed,
	}, nil
}

type mstvMatSlot struct {
	name      string
	color     [4]float32
	roughness float32
	metallic  float32
	emissive  [3]float32
	sub       mstvSubmesh
}

func mstvBuildMaterials(cfg mstvResolvedConfig) [mstvMatCount]mstvMatSlot {
	var slots [mstvMatCount]mstvMatSlot

	switch cfg.style {
	case mstvStyleCyberpunk:
		glowMag := [3]float32{0, 0, 0}
		glowCyan := [3]float32{0, 0, 0}
		magCol := [4]float32{0.34, 0.08, 0.24, 1.0}
		cyanCol := [4]float32{0.08, 0.28, 0.34, 1.0}
		if cfg.lit {
			glowMag = [3]float32{2.60, 0.18, 1.35}
			glowCyan = [3]float32{0.15, 2.20, 2.50}
			magCol = [4]float32{0.96, 0.22, 0.72, 1.0}
			cyanCol = [4]float32{0.18, 0.92, 0.98, 1.0}
		}
		slots = [mstvMatCount]mstvMatSlot{
			mstvMatWoodPrimary: {
				name: "composite_trim", color: [4]float32{0.16, 0.17, 0.19, 1.0}, roughness: 0.52, metallic: 0.28,
			},
			mstvMatWoodDark: {
				name: "rubber_bumper", color: [4]float32{0.055, 0.058, 0.064, 1.0}, roughness: 0.78, metallic: 0.05,
			},
			mstvMatMetalDark: {
				name: "kiosk_gunmetal", color: [4]float32{0.11, 0.12, 0.145, 1.0}, roughness: 0.42, metallic: 0.82,
			},
			mstvMatSteel: {
				name: "brushed_stainless", color: [4]float32{0.68, 0.71, 0.74, 1.0}, roughness: 0.24, metallic: 0.92,
			},
			mstvMatCorrugated: {
				name: "corrugated_shutter", color: [4]float32{0.24, 0.26, 0.29, 1.0}, roughness: 0.48, metallic: 0.78,
			},
			mstvMatFabricPrimary: {
				name: "rainslick_awning", color: [4]float32{0.07, 0.09, 0.13, 1.0}, roughness: 0.14, metallic: 0.12,
			},
			mstvMatFabricAccent: {
				name: "hazard_vinyl", color: [4]float32{0.78, 0.52, 0.06, 1.0}, roughness: 0.36, metallic: 0.10,
			},
			mstvMatCeramic: {
				name: "noodle_bowl_ceramic", color: [4]float32{0.86, 0.84, 0.78, 1.0}, roughness: 0.20, metallic: 0.0,
			},
			mstvMatGlass: {
				name: "tinted_acrylic", color: [4]float32{0.32, 0.42, 0.48, 1.0}, roughness: 0.08, metallic: 0.08,
			},
			mstvMatFood: {
				name: "broth_noodles", color: [4]float32{0.64, 0.38, 0.14, 1.0}, roughness: 0.32, metallic: 0.0,
			},
			mstvMatGlowPrimary: {
				name: "neon_magenta", color: magCol, roughness: 0.15, metallic: 0.05, emissive: glowMag,
			},
			mstvMatGlowSecondary: {
				name: "neon_cyan", color: cyanCol, roughness: 0.15, metallic: 0.05, emissive: glowCyan,
			},
		}

	case mstvStyleCrepe:
		glowBulb := [3]float32{0, 0, 0}
		bulbCol := [4]float32{0.84, 0.80, 0.70, 1.0}
		if cfg.lit {
			glowBulb = [3]float32{2.10, 1.55, 0.75}
			bulbCol = [4]float32{1.0, 0.92, 0.72, 1.0}
		}
		slots = [mstvMatCount]mstvMatSlot{
			mstvMatWoodPrimary: {
				name: "parisian_timber", color: [4]float32{0.14, 0.24, 0.20, 1.0}, roughness: 0.44, metallic: 0.04,
			},
			mstvMatWoodDark: {
				name: "walnut_counter", color: [4]float32{0.20, 0.11, 0.06, 1.0}, roughness: 0.38, metallic: 0.02,
			},
			mstvMatMetalDark: {
				name: "cast_iron_griddle", color: [4]float32{0.08, 0.082, 0.088, 1.0}, roughness: 0.56, metallic: 0.84,
			},
			mstvMatSteel: {
				name: "brushed_stainless", color: [4]float32{0.78, 0.80, 0.82, 1.0}, roughness: 0.18, metallic: 0.94,
			},
			mstvMatCorrugated: {
				name: "chalkboard_slate", color: [4]float32{0.07, 0.08, 0.085, 1.0}, roughness: 0.86, metallic: 0.0,
			},
			mstvMatFabricPrimary: {
				name: "awning_burgundy", color: [4]float32{0.46, 0.07, 0.10, 1.0}, roughness: 0.82, metallic: 0.0,
			},
			mstvMatFabricAccent: {
				name: "awning_cream", color: [4]float32{0.92, 0.88, 0.79, 1.0}, roughness: 0.84, metallic: 0.0,
			},
			mstvMatCeramic: {
				name: "porcelain_cup", color: [4]float32{0.94, 0.93, 0.90, 1.0}, roughness: 0.14, metallic: 0.0,
			},
			mstvMatGlass: {
				name: "display_dome_glass", color: [4]float32{0.78, 0.85, 0.88, 1.0}, roughness: 0.06, metallic: 0.05,
			},
			mstvMatFood: {
				name: "golden_crepe_pastry", color: [4]float32{0.76, 0.54, 0.24, 1.0}, roughness: 0.54, metallic: 0.0,
			},
			mstvMatGlowPrimary: {
				name: "cafe_bulb_glow", color: bulbCol, roughness: 0.18, metallic: 0.0, emissive: glowBulb,
			},
			mstvMatGlowSecondary: {
				name: "aged_brass", color: [4]float32{0.76, 0.56, 0.22, 1.0}, roughness: 0.26, metallic: 0.90,
			},
		}

	default: // yatai
		glowLantern := [3]float32{0, 0, 0}
		glowInterior := [3]float32{0, 0, 0}
		lanternCol := [4]float32{0.62, 0.10, 0.07, 1.0}
		interiorCol := [4]float32{0.82, 0.74, 0.58, 1.0}
		if cfg.lit {
			glowLantern = [3]float32{2.25, 0.42, 0.16}
			glowInterior = [3]float32{1.75, 1.15, 0.48}
			lanternCol = [4]float32{0.95, 0.22, 0.12, 1.0}
			interiorCol = [4]float32{1.0, 0.90, 0.68, 1.0}
		}
		slots = [mstvMatCount]mstvMatSlot{
			mstvMatWoodPrimary: {
				name: "natural_cedar", color: [4]float32{0.48, 0.30, 0.16, 1.0}, roughness: 0.64, metallic: 0.0,
			},
			mstvMatWoodDark: {
				name: "dark_timber", color: [4]float32{0.16, 0.095, 0.055, 1.0}, roughness: 0.58, metallic: 0.02,
			},
			mstvMatMetalDark: {
				name: "forged_iron", color: [4]float32{0.09, 0.092, 0.098, 1.0}, roughness: 0.52, metallic: 0.84,
			},
			mstvMatSteel: {
				name: "brushed_stainless", color: [4]float32{0.72, 0.74, 0.76, 1.0}, roughness: 0.24, metallic: 0.92,
			},
			mstvMatCorrugated: {
				name: "corrugated_roof_tin", color: [4]float32{0.34, 0.36, 0.38, 1.0}, roughness: 0.54, metallic: 0.74,
			},
			mstvMatFabricPrimary: {
				name: "noren_indigo", color: [4]float32{0.09, 0.14, 0.28, 1.0}, roughness: 0.86, metallic: 0.0,
			},
			mstvMatFabricAccent: {
				name: "noren_crimson_trim", color: [4]float32{0.58, 0.10, 0.09, 1.0}, roughness: 0.82, metallic: 0.0,
			},
			mstvMatCeramic: {
				name: "ramen_bowl_ceramic", color: [4]float32{0.14, 0.13, 0.15, 1.0}, roughness: 0.18, metallic: 0.04,
			},
			mstvMatGlass: {
				name: "condiment_glass", color: [4]float32{0.72, 0.78, 0.76, 1.0}, roughness: 0.10, metallic: 0.05,
			},
			mstvMatFood: {
				name: "tonkotsu_broth", color: [4]float32{0.74, 0.56, 0.30, 1.0}, roughness: 0.28, metallic: 0.0,
			},
			mstvMatGlowPrimary: {
				name: "chochin_red_lantern", color: lanternCol, roughness: 0.45, metallic: 0.0, emissive: glowLantern,
			},
			mstvMatGlowSecondary: {
				name: "warm_eave_bulb", color: interiorCol, roughness: 0.22, metallic: 0.0, emissive: glowInterior,
			},
		}
	}

	return slots
}

func mstvBuild(opts mstvOptions) (*scenemodel.Built, mstvReport, error) {
	cfg, err := mstvResolveConfig(opts)
	if err != nil {
		return nil, mstvReport{}, err
	}

	rng := mstvNewRNG(cfg.seed)
	slots := mstvBuildMaterials(cfg)

	switch cfg.style {
	case mstvStyleCyberpunk:
		mstvBuildCyberpunkKiosk(&slots, cfg, rng)
	case mstvStyleCrepe:
		mstvBuildCrepeCart(&slots, cfg, rng)
	default:
		mstvBuildYataiCart(&slots, cfg, rng)
	}

	// Scale proportionally from style's canonical dimensions to requested width/depth/height,
	// then ground cleanly on Y = 0.
	sx := cfg.width / cfg.defW
	sy := cfg.height / cfg.defH
	sz := cfg.depth / cfg.defD

	minY := math.Inf(1)
	for i := range slots {
		for _, v := range slots[i].sub.positions {
			y := float64(v.Y) * sy
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}

	invSx := 1.0 / sx
	invSy := 1.0 / sy
	invSz := 1.0 / sz
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sx-sz) > 1e-6

	for i := range slots {
		pos := slots[i].sub.positions
		nrm := slots[i].sub.normals
		for j := range pos {
			pos[j].X = float32(float64(pos[j].X) * sx)
			pos[j].Y = float32(float64(pos[j].Y)*sy - minY)
			pos[j].Z = float32(float64(pos[j].Z) * sz)
			if nonUniform {
				nx := float64(nrm[j].X) * invSx
				ny := float64(nrm[j].Y) * invSy
				nz := float64(nrm[j].Z) * invSz
				l := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if l > 1e-9 {
					nrm[j] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
				}
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for i := range slots {
		sl := &slots[i]
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "brushed_stainless" || sl.name == "corrugated_shutter", // seen from both sides
				BaseColor:   math3d.Vec4{X: sl.color[0], Y: sl.color[1], Z: sl.color[2], W: sl.color[3]},
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				Emissive:    math3d.Vec3{X: sl.emissive[0], Y: sl.emissive[1], Z: sl.emissive[2]},
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "streetvendor_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mstvReport{}, fmt.Errorf("gen mesh kiosk: build scene graph: %w", err)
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

	rep := mstvReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Lit:       cfg.lit,
		Stools:    cfg.stools,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstvCleanVec3(bMin),
		BoundsMax: mstvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstvWriteGLB(outPath string, opts mstvOptions) (mstvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstvReport{}, errors.New("gen mesh kiosk: output path is required")
	}

	built, rep, err := mstvBuild(opts)
	if err != nil {
		return mstvReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstvReport{}, fmt.Errorf("gen mesh kiosk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstvReport{}, fmt.Errorf("gen mesh kiosk: mkdir: %w", err)
	}
	if err := mstvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstvReport{}, fmt.Errorf("gen mesh kiosk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Japanese Fukuoka Wooden Ramen Yatai Cart
// -----------------------------------------------------------------------------

func mstvBuildYataiCart(slots *[mstvMatCount]mstvMatSlot, cfg mstvResolvedConfig, rng *mstvRNG) {
	wood := &slots[mstvMatWoodPrimary].sub
	dark := &slots[mstvMatWoodDark].sub
	iron := &slots[mstvMatMetalDark].sub
	steel := &slots[mstvMatSteel].sub
	roofTin := &slots[mstvMatCorrugated].sub
	noren := &slots[mstvMatFabricPrimary].sub
	accent := &slots[mstvMatFabricAccent].sub
	ceramic := &slots[mstvMatCeramic].sub
	glass := &slots[mstvMatGlass].sub
	food := &slots[mstvMatFood].sub
	lantern := &slots[mstvMatGlowPrimary].sub
	bulb := &slots[mstvMatGlowSecondary].sub

	// Canonical dimensions: 2.40m wide, 1.35m deep, 2.35m tall.
	// Front customer side is +Z; vendor stands on -Z.
	bodyW := 1.88
	bodyD := 0.86
	wheelR := 0.34
	axleY := wheelR
	baseY := 0.28
	counterY := 0.92
	eaveY := 1.98
	ridgeY := 2.32

	// 1. Spoked wooden cart wheels on left & right sides + steel axle.
	wheelX := bodyW*0.5 + 0.085
	mstvAddSpokedWheel(wood, iron, -wheelX, axleY, 0.04, wheelR, 0.055, 10)
	mstvAddSpokedWheel(wood, iron, wheelX, axleY, 0.04, wheelR, 0.055, 10)
	iron.addCylinderAlong(
		mstvVec3{-wheelX - 0.05, axleY, 0.04},
		mstvVec3{wheelX + 0.05, axleY, 0.04},
		0.024, 0.024, 12, true, true,
	)

	// Four corner stabilizer legs resting on y = 0.
	legX := bodyW*0.5 - 0.09
	legZ := bodyD*0.5 - 0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			dark.addBox(sx*legX, baseY*0.5, sz*legZ, 0.065, baseY, 0.065)
			iron.addBox(sx*legX, 0.015, sz*legZ, 0.075, 0.03, 0.075)
		}
	}

	// Pull-cart handles extending on the left side (-X).
	for _, hz := range []float64{-0.22, 0.22} {
		dark.addBeam(
			mstvVec3{-bodyW*0.5 + 0.05, baseY + 0.22, hz},
			mstvVec3{-bodyW*0.5 - 0.44, baseY + 0.44, hz},
			0.042, 0.048,
		)
		iron.addCylinderAlong(
			mstvVec3{-bodyW*0.5 - 0.44, baseY + 0.44, hz},
			mstvVec3{-bodyW*0.5 - 0.48, baseY + 0.46, hz},
			0.022, 0.022, 10, true, true,
		)
	}
	dark.addCylinderAlong(
		mstvVec3{-bodyW*0.5 - 0.42, baseY + 0.43, -0.24},
		mstvVec3{-bodyW*0.5 - 0.42, baseY + 0.43, 0.24},
		0.018, 0.018, 10, true, true,
	)

	// 2. Main wooden cart cabinet with cedar planks and dark timber frame.
	bodyH := counterY - baseY - 0.04
	bodyCy := baseY + bodyH*0.5
	wood.addBox(0, bodyCy, 0, bodyW-0.04, bodyH, bodyD-0.04)

	// Decorative vertical cedar battens along front and sides.
	plankCount := 11
	for i := 0; i < plankCount; i++ {
		px := -bodyW*0.46 + (bodyW*0.92)*float64(i)/float64(plankCount-1)
		dark.addBox(px, bodyCy, bodyD*0.5-0.012, 0.018, bodyH-0.06, 0.016)
	}
	// Horizontal dark frame rails on front, back, and sides.
	for _, ry := range []float64{baseY + 0.035, baseY + bodyH - 0.035} {
		dark.addBox(0, ry, bodyD*0.5-0.008, bodyW, 0.055, 0.032)
		dark.addBox(0, ry, -bodyD*0.5+0.008, bodyW, 0.055, 0.032)
		dark.addBox(-bodyW*0.5+0.008, ry, 0, 0.032, 0.055, bodyD)
		dark.addBox(bodyW*0.5-0.008, ry, 0, 0.032, 0.055, bodyD)
	}
	// Lower storage shelf on vendor side (-Z).
	wood.addBox(0, baseY+0.04, -bodyD*0.5-0.04, bodyW-0.16, 0.03, 0.16)

	// 3. U-shaped wraparound wooden dining counter (front + left/right wings).
	counterThick := 0.048
	frontShelfD := 0.34
	// Main prep deck.
	wood.addBox(0, counterY-counterThick*0.5, 0, bodyW+0.04, counterThick, bodyD+0.04)
	// Front customer counter overhang (+Z).
	frontCounterZ := bodyD*0.5 + frontShelfD*0.5
	wood.addBox(0, counterY-counterThick*0.5, frontCounterZ, bodyW+0.44, counterThick, frontShelfD)
	// Dark stained front nosing lip.
	dark.addBox(0, counterY-counterThick*0.5, bodyD*0.5+frontShelfD+0.012, bodyW+0.46, counterThick+0.012, 0.026)

	// Left and right wraparound counter wings.
	wingW := 0.24
	wingD := bodyD*0.65 + frontShelfD
	wingZ := bodyD*0.5 + frontShelfD - wingD*0.5
	for _, sx := range []float64{-1, 1} {
		wx := sx * (bodyW*0.5 + wingW*0.5)
		wood.addBox(wx, counterY-counterThick*0.5, wingZ, wingW, counterThick, wingD)
		dark.addBox(sx*(bodyW*0.5+wingW+0.01), counterY-counterThick*0.5, wingZ, 0.022, counterThick+0.01, wingD+0.02)
	}

	// Diagonal wooden knee braces supporting the front counter overhang.
	for _, bx := range []float64{-0.76, -0.25, 0.25, 0.76} {
		dark.addBeam(
			mstvVec3{bx, counterY - 0.34, bodyD*0.5 - 0.02},
			mstvVec3{bx, counterY - counterThick, bodyD*0.5 + frontShelfD - 0.05},
			0.036, 0.042,
		)
	}

	// 4. Four corner roof posts + upper tie beams.
	postH := eaveY - counterY
	postCy := counterY + postH*0.5
	postX := bodyW*0.5 - 0.045
	postZ := bodyD*0.5 - 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			dark.addBox(sx*postX, postCy, sz*postZ, 0.068, postH, 0.068)
			// Corner diagonal gusset brackets near eave.
			dark.addBeam(
				mstvVec3{sx * postX, eaveY - 0.26, sz * postZ},
				mstvVec3{sx * (postX - 0.22), eaveY - 0.03, sz * postZ},
				0.036, 0.036,
			)
		}
	}
	// Top perimeter beams.
	dark.addBox(0, eaveY-0.03, postZ, bodyW+0.24, 0.065, 0.065)
	dark.addBox(0, eaveY-0.03, -postZ, bodyW+0.24, 0.065, 0.065)
	dark.addBox(-postX, eaveY-0.03, 0, 0.065, 0.065, bodyD+0.24)
	dark.addBox(postX, eaveY-0.03, 0, 0.065, 0.065, bodyD+0.24)

	// 5. Pitched overhanging roof with rafters, gable fascia, and corrugated tin panels.
	roofW := 2.40
	roofFrontZ := bodyD*0.5 + 0.42
	roofBackZ := -bodyD*0.5 - 0.24
	roofSpan := roofFrontZ - roofBackZ
	halfSpan := roofSpan * 0.5
	roofMidZ := (roofFrontZ + roofBackZ) * 0.5
	rise := ridgeY - eaveY
	slopeLen := math.Hypot(halfSpan, rise)
	slopeAngle := math.Atan2(rise, halfSpan)

	// Ridge beam and gable triangular infill framing.
	dark.addBox(0, ridgeY-0.02, roofMidZ, roofW+0.04, 0.06, 0.06)
	// Front and back sloped roof decks + rafters.
	frontSlopeMidZ := roofMidZ + halfSpan*0.5
	backSlopeMidZ := roofMidZ - halfSpan*0.5
	slopeMidY := eaveY + rise*0.5

	wood.addBoxRotX(0, slopeMidY, frontSlopeMidZ, roofW, 0.032, slopeLen+0.06, slopeAngle)
	wood.addBoxRotX(0, slopeMidY, backSlopeMidZ, roofW, 0.032, slopeLen+0.06, -slopeAngle)
	// Corrugated tin overlay slightly above wooden roof boards.
	roofTin.addBoxRotX(0, slopeMidY+0.024, frontSlopeMidZ, roofW+0.04, 0.018, slopeLen+0.08, slopeAngle)
	roofTin.addBoxRotX(0, slopeMidY+0.024, backSlopeMidZ, roofW+0.04, 0.018, slopeLen+0.08, -slopeAngle)
	// Ridge cap.
	iron.addBox(0, ridgeY+0.028, roofMidZ, roofW+0.06, 0.034, 0.09)

	// Exposed wooden rafters under the eaves.
	for i := 0; i < 7; i++ {
		rx := -roofW*0.46 + roofW*0.92*float64(i)/6.0
		dark.addBeam(
			mstvVec3{rx, ridgeY - 0.03, roofMidZ},
			mstvVec3{rx, eaveY - 0.01, roofFrontZ},
			0.032, 0.042,
		)
		dark.addBeam(
			mstvVec3{rx, ridgeY - 0.03, roofMidZ},
			mstvVec3{rx, eaveY - 0.01, roofBackZ},
			0.032, 0.042,
		)
	}

	// 6. Split overhanging Noren fabric curtain panels along front eaves.
	norenRodZ := roofFrontZ - 0.08
	norenRodY := eaveY - 0.045
	wood.addCylinderAlong(
		mstvVec3{-roofW * 0.48, norenRodY, norenRodZ},
		mstvVec3{roofW * 0.48, norenRodY, norenRodZ},
		0.014, 0.014, 10, true, true,
	)
	norenPanels := 5
	norenSpan := roofW * 0.88
	gap := 0.032
	panelW := (norenSpan - gap*float64(norenPanels-1)) / float64(norenPanels)
	for i := 0; i < norenPanels; i++ {
		x0 := -norenSpan*0.5 + float64(i)*(panelW+gap)
		x1 := x0 + panelW
		wave := 0.018 + rng.float64()*0.012
		if i%2 == 1 {
			wave = -wave
		}
		noren.addDrapedCloth(x0, x1, norenRodY-0.01, 0.38, norenRodZ, wave, 6, 8)
		// Rod loop tabs & bottom crimson trim strip.
		accent.addBox((x0+x1)*0.5, norenRodY-0.37, norenRodZ+wave*0.6, panelW*0.96, 0.028, 0.012)
		for _, lx := range []float64{x0 + 0.05, x1 - 0.05} {
			accent.addBox(lx, norenRodY, norenRodZ, 0.024, 0.034, 0.034)
		}
	}

	// 7. Twin glowing red Chochin paper lanterns hanging from front eaves corners.
	for idx, sx := range []float64{-1, 1} {
		lx := sx * (roofW * 0.46)
		lz := roofFrontZ + 0.03
		sway := (rng.float64() - 0.5) * 0.02
		if idx == 1 {
			sway = -sway
		}
		mstvAddChochinLantern(lantern, dark, accent, iron, lx+sway, eaveY-0.03, lz, 0.115, 0.30)
	}
	// Warm bare eave bulb centered inside under the roof ridge.
	iron.addCylinderAlong(
		mstvVec3{0, ridgeY - 0.05, roofMidZ + 0.08},
		mstvVec3{0, eaveY + 0.02, roofMidZ + 0.08},
		0.008, 0.008, 8, true, true,
	)
	bulb.addLathe(0, eaveY-0.04, roofMidZ+0.08, [][2]float64{
		{0.001, 0.0}, {0.032, 0.014}, {0.042, 0.038}, {0.028, 0.062}, {0.016, 0.078}, {0.001, 0.08},
	}, 12)

	// 8. Cooking station & counter props: simmering broth pot, strainer pot, ramen bowls, chopstick cups, menu plaques.
	// Large stainless simmering broth pot on the left-center of the prep deck.
	potX, potZ := -0.42, -0.05
	mstvAddBrothPot(steel, iron, food, potX, counterY, potZ, 0.19, 0.24)
	// Secondary noodle boiler pot beside it.
	mstvAddBrothPot(steel, iron, food, 0.02, counterY, -0.08, 0.145, 0.20)
	// Metal ladle leaning in the main broth pot.
	steel.addCylinderAlong(
		mstvVec3{potX + 0.04, counterY + 0.18, potZ + 0.02},
		mstvVec3{potX + 0.16, counterY + 0.38, potZ + 0.10},
		0.007, 0.007, 8, true, true,
	)

	// 3 Ceramic ramen bowls with broth & chopsticks along the front counter.
	bowlXs := []float64{-0.62, 0.04, 0.64}
	for _, bx := range bowlXs {
		jx := (rng.float64() - 0.5) * 0.06
		jz := (rng.float64() - 0.5) * 0.04
		mstvAddRamenBowl(ceramic, food, wood, bx+jx, counterY, frontCounterZ+jz, 0.095, 0.082, rng.float64()*math.Pi)
	}

	// 2 Chopstick cups (hashi-tate) + condiment bottles along the counter inner lip.
	for _, cx := range []float64{-0.30, 0.36} {
		mstvAddChopstickCup(wood, dark, cx, counterY, bodyD*0.5+0.02, rng)
	}
	for _, bx := range []float64{0.52, 0.62} {
		glass.addCylinder(bx, counterY, bodyD*0.5-0.02, 0.024, 0.020, 0.105, 10, true, false)
		glass.addCylinder(bx, counterY+0.105, bodyD*0.5-0.02, 0.020, 0.010, 0.028, 10, false, true)
		accent.addCylinder(bx, counterY+0.133, bodyD*0.5-0.02, 0.012, 0.011, 0.018, 10, true, true)
	}

	// Hanging wooden menu plaques (shinagaki) on the right upper rail.
	for i := 0; i < 4; i++ {
		mx := 0.36 + float64(i)*0.115
		wood.addBox(mx, eaveY-0.19, -postZ+0.04, 0.085, 0.24, 0.014)
		dark.addBox(mx, eaveY-0.19, -postZ+0.048, 0.055, 0.18, 0.004)
	}

	// 9. Three wooden barstools (maru-isu) in front of the counter.
	if cfg.stools {
		stoolZ := bodyD*0.5 + frontShelfD + 0.26
		for _, sx := range []float64{-0.64, 0.0, 0.64} {
			jx := (rng.float64() - 0.5) * 0.05
			jz := (rng.float64() - 0.5) * 0.04
			mstvAddWoodenStool(wood, dark, sx+jx, 0, stoolZ+jz, 0.155, 0.56)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Cyberpunk Neon Alley Noodle Kiosk Booth
// -----------------------------------------------------------------------------

func mstvBuildCyberpunkKiosk(slots *[mstvMatCount]mstvMatSlot, cfg mstvResolvedConfig, rng *mstvRNG) {
	trim := &slots[mstvMatWoodPrimary].sub
	rubber := &slots[mstvMatWoodDark].sub
	gunmetal := &slots[mstvMatMetalDark].sub
	steel := &slots[mstvMatSteel].sub
	corrug := &slots[mstvMatCorrugated].sub
	awning := &slots[mstvMatFabricPrimary].sub
	hazard := &slots[mstvMatFabricAccent].sub
	ceramic := &slots[mstvMatCeramic].sub
	acrylic := &slots[mstvMatGlass].sub
	food := &slots[mstvMatFood].sub
	neonMag := &slots[mstvMatGlowPrimary].sub
	neonCyan := &slots[mstvMatGlowSecondary].sub

	// Canonical dimensions: 2.60m W x 1.50m D x 2.65m H.
	boothW := 2.24
	boothD := 1.04
	counterY := 0.96
	roofY := 2.28

	// 1. Heavy industrial base plinth with corner rubber bumpers & hazard stripe.
	rubber.addBox(0, 0.04, 0, boothW+0.06, 0.08, boothD+0.06)
	gunmetal.addBox(0, (counterY-0.08)*0.5+0.08, 0, boothW, counterY-0.12, boothD)
	// Hazard trim band along bottom front.
	hazard.addBox(0, 0.13, boothD*0.5+0.008, boothW-0.12, 0.06, 0.016)
	// Front corrugated kickplate inset.
	corrug.addCorrugatedPanel(0, 0.50, boothD*0.5+0.008, boothW-0.28, 0.62, 0.014, 18, 2)

	// Vertical corner steel armor columns.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			gunmetal.addBox(sx*(boothW*0.5-0.03), roofY*0.5, sz*(boothD*0.5-0.03), 0.10, roofY, 0.10)
		}
	}

	// 2. Corrugated back wall, side walls, and partially raised roll-up shutter at the serving window.
	wallH := roofY - counterY
	wallCy := counterY + wallH*0.5
	corrug.addCorrugatedPanel(0, wallCy, -boothD*0.5+0.02, boothW-0.16, wallH-0.08, 0.016, 16, 2)
	// Side panels (left & right lower + upper).
	for _, sx := range []float64{-1, 1} {
		gunmetal.addBox(sx*(boothW*0.5-0.025), wallCy, 0, 0.05, wallH, boothD-0.12)
		corrug.addCorrugatedPanel(sx*(boothW*0.5+0.006), wallCy, 0, boothD-0.22, wallH-0.16, 0.014, 10, 0)
	}
	// Partially raised corrugated roll-up shutter housing + slats across the top of the front window.
	gunmetal.addBox(0, roofY-0.09, boothD*0.5-0.02, boothW-0.08, 0.18, 0.16)
	corrug.addCorrugatedPanel(0, roofY-0.28, boothD*0.5+0.01, boothW-0.18, 0.24, 0.015, 18, 2)
	// Heavy bottom shutter lock bar.
	steel.addBox(0, roofY-0.40, boothD*0.5+0.02, boothW-0.16, 0.03, 0.035)

	// 3. Brushed stainless steel counter slab + serving ledge + griddle & noodle vat.
	counterD := 0.36
	steel.addBox(0, counterY-0.025, 0.06, boothW+0.06, 0.05, boothD+0.12)
	frontCounterZ := boothD*0.5 + counterD*0.5
	steel.addBox(0, counterY-0.025, frontCounterZ, boothW+0.08, 0.048, counterD)
	rubber.addBox(0, counterY-0.025, boothD*0.5+counterD+0.012, boothW+0.10, 0.052, 0.024)
	// Counter support brackets.
	for _, bx := range []float64{-0.82, -0.28, 0.28, 0.82} {
		gunmetal.addBeam(
			mstvVec3{bx, counterY - 0.32, boothD*0.5 - 0.02},
			mstvVec3{bx, counterY - 0.04, boothD*0.5 + counterD - 0.04},
			0.036, 0.045,
		)
	}

	// Built-in stainless griddle plate & raised grease surround inside booth.
	steel.addBox(-0.42, counterY+0.03, -0.06, 0.72, 0.06, 0.46)
	gunmetal.addBox(-0.42, counterY+0.064, -0.06, 0.66, 0.016, 0.40)
	// Noodle boiler vat on right side of prep bay.
	mstvAddBrothPot(steel, gunmetal, food, 0.44, counterY, -0.08, 0.17, 0.22)
	// Acrylic sneeze-guard divider on left half of counter.
	acrylic.addBox(-0.46, counterY+0.18, boothD*0.5+0.01, 0.86, 0.32, 0.012)
	steel.addBox(-0.89, counterY+0.18, boothD*0.5+0.01, 0.022, 0.34, 0.024)
	steel.addBox(-0.03, counterY+0.18, boothD*0.5+0.01, 0.022, 0.34, 0.024)

	// Countertop ramen bowls & chopstick cup.
	for _, bx := range []float64{-0.58, 0.10, 0.68} {
		jx := (rng.float64() - 0.5) * 0.05
		mstvAddRamenBowl(ceramic, food, trim, bx+jx, counterY, frontCounterZ-0.02, 0.09, 0.078, rng.float64()*math.Pi)
	}
	mstvAddChopstickCup(gunmetal, trim, 0.40, counterY, boothD*0.5+0.05, rng)

	// 4. Exhaust duct hood above griddle + rooftop blower & curved exhaust stack.
	steel.addBox(-0.42, roofY-0.32, -0.06, 0.84, 0.26, 0.54)
	steel.addBox(-0.42, roofY-0.08, -0.06, 0.48, 0.24, 0.34)
	// Rooftop exhaust fan unit & ribbed flue pipe.
	gunmetal.addBox(-0.42, roofY+0.18, -0.10, 0.56, 0.32, 0.48)
	steel.addCylinder(-0.42, roofY+0.34, -0.10, 0.12, 0.12, 0.30, 14, false, true)
	steel.addTorus(-0.42, roofY+0.48, -0.10, 0.125, 0.014, 14, 8, 1)
	// Side utility conduit pipes.
	for i, px := range []float64{-0.22, -0.10} {
		gunmetal.addCylinderAlong(
			mstvVec3{-boothW*0.5 - 0.04, 0.16, px},
			mstvVec3{-boothW*0.5 - 0.04, roofY - 0.10, px},
			0.022-float64(i)*0.005, 0.022-float64(i)*0.005, 10, true, true,
		)
	}

	// 5. Roof deck & rain-slicked angled awning extending over the customer counter.
	gunmetal.addBox(0, roofY+0.04, 0, boothW+0.12, 0.10, boothD+0.14)
	awningD := 0.68
	awningZ := boothD*0.5 + awningD*0.44
	awningY := roofY - 0.08
	awning.addBoxRotX(0, awningY, awningZ, boothW+0.20, 0.028, awningD, 0.26)
	// Awning front rain-gutter lip & steel support struts.
	steel.addBox(0, awningY-0.095, boothD*0.5+awningD*0.86, boothW+0.22, 0.036, 0.036)
	for _, sx := range []float64{-1, 1} {
		gunmetal.addBeam(
			mstvVec3{sx * (boothW*0.5 - 0.04), roofY - 0.44, boothD*0.5 + 0.02},
			mstvVec3{sx * (boothW*0.5 + 0.02), awningY - 0.06, boothD*0.5 + awningD*0.76},
			0.028, 0.028,
		)
	}

	// 6. Glowing magenta & cyan neon sign bars + vertical blade sign + under-awning LED strip.
	// Roof marquee frame.
	marqueeY := roofY + 0.30
	marqueeZ := boothD*0.5 - 0.02
	gunmetal.addBox(0, marqueeY, marqueeZ, boothW*0.82, 0.42, 0.07)
	// Horizontal magenta neon bars (top & bottom border) + vertical neon glyph strokes.
	neonMag.addCylinderAlong(
		mstvVec3{-boothW * 0.38, marqueeY + 0.15, marqueeZ + 0.05},
		mstvVec3{boothW * 0.38, marqueeY + 0.15, marqueeZ + 0.05},
		0.018, 0.018, 10, true, true,
	)
	neonMag.addCylinderAlong(
		mstvVec3{-boothW * 0.38, marqueeY - 0.15, marqueeZ + 0.05},
		mstvVec3{boothW * 0.38, marqueeY - 0.15, marqueeZ + 0.05},
		0.018, 0.018, 10, true, true,
	)
	// Stylized glowing cyan neon noodle-sign bar motifs across the marquee.
	for i := 0; i < 6; i++ {
		gx := -boothW*0.30 + boothW*0.60*float64(i)/5.0
		hOff := 0.09 + float64(i%2)*0.025
		neonCyan.addCylinderAlong(
			mstvVec3{gx, marqueeY - hOff, marqueeZ + 0.055},
			mstvVec3{gx, marqueeY + hOff, marqueeZ + 0.055},
			0.016, 0.016, 8, true, true,
		)
		if i%2 == 0 {
			neonCyan.addCylinderAlong(
				mstvVec3{gx - 0.06, marqueeY + 0.02, marqueeZ + 0.055},
				mstvVec3{gx + 0.06, marqueeY + 0.02, marqueeZ + 0.055},
				0.014, 0.014, 8, true, true,
			)
		}
	}

	// Under-awning cyan LED accent strip.
	neonCyan.addBox(0, awningY-0.06, boothD*0.5+awningD*0.52, boothW-0.14, 0.022, 0.024)

	// Projecting vertical neon blade sign on right side (+X).
	bladeX := boothW*0.5 + 0.22
	bladeY := 1.72
	bladeZ := boothD*0.5 - 0.06
	gunmetal.addBox(bladeX, bladeY, bladeZ, 0.30, 0.92, 0.055)
	for _, by := range []float64{bladeY - 0.32, bladeY + 0.32} {
		gunmetal.addBox(boothW*0.5+0.04, by, bladeZ, 0.12, 0.036, 0.036)
	}
	neonMag.addCylinderAlong(
		mstvVec3{bladeX + 0.11, bladeY - 0.40, bladeZ + 0.04},
		mstvVec3{bladeX + 0.11, bladeY + 0.40, bladeZ + 0.04},
		0.015, 0.015, 8, true, true,
	)
	neonCyan.addCylinderAlong(
		mstvVec3{bladeX - 0.04, bladeY - 0.34, bladeZ + 0.04},
		mstvVec3{bladeX - 0.04, bladeY + 0.34, bladeZ + 0.04},
		0.015, 0.015, 8, true, true,
	)

	// 7. Three industrial metal-and-vinyl barstools along front counter.
	if cfg.stools {
		stoolZ := boothD*0.5 + counterD + 0.24
		for _, sx := range []float64{-0.70, 0.0, 0.70} {
			jx := (rng.float64() - 0.5) * 0.05
			mstvAddIndustrialStool(gunmetal, steel, hazard, sx+jx, 0, stoolZ, 0.16, 0.60)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Parisian Crepe & Espresso Street Cart
// -----------------------------------------------------------------------------

func mstvBuildCrepeCart(slots *[mstvMatCount]mstvMatSlot, cfg mstvResolvedConfig, rng *mstvRNG) {
	painted := &slots[mstvMatWoodPrimary].sub
	walnut := &slots[mstvMatWoodDark].sub
	iron := &slots[mstvMatMetalDark].sub
	steel := &slots[mstvMatSteel].sub
	slate := &slots[mstvMatCorrugated].sub
	burgundy := &slots[mstvMatFabricPrimary].sub
	cream := &slots[mstvMatFabricAccent].sub
	porcelain := &slots[mstvMatCeramic].sub
	glass := &slots[mstvMatGlass].sub
	pastry := &slots[mstvMatFood].sub
	bulb := &slots[mstvMatGlowPrimary].sub
	brass := &slots[mstvMatGlowSecondary].sub

	// Canonical dimensions: 2.10m W x 1.15m D x 2.30m H.
	cartW := 1.62
	cartD := 0.80
	wheelR := 0.31
	baseY := 0.24
	counterY := 0.92
	eaveY := 1.98
	peakY := 2.28

	// 1. Vintage spoked cart wheels on the left end (-X) + turned wooden legs with brass casters on the right (+X).
	wheelX := -cartW * 0.34
	for _, sz := range []float64{-1, 1} {
		mstvAddSpokedWheel(walnut, iron, wheelX, wheelR, sz*(cartD*0.5+0.055), wheelR, 0.042, 12)
	}
	iron.addCylinderAlong(
		mstvVec3{wheelX, wheelR, -cartD*0.5 - 0.08},
		mstvVec3{wheelX, wheelR, cartD*0.5 + 0.08},
		0.018, 0.018, 10, true, true,
	)

	// Right-side support legs with brass feet.
	legX := cartW * 0.42
	for _, sz := range []float64{-1, 1} {
		lz := sz * (cartD*0.5 - 0.07)
		walnut.addCylinder(legX, 0.04, lz, 0.026, 0.036, baseY-0.02, 10, true, true)
		brass.addCylinder(legX, 0.0, lz, 0.032, 0.026, 0.045, 10, true, true)
	}

	// Curved brass & walnut push handle on the right end (+X).
	for _, hz := range []float64{-0.26, 0.26} {
		brass.addBeam(
			mstvVec3{cartW * 0.5, counterY - 0.14, hz},
			mstvVec3{cartW*0.5 + 0.20, counterY + 0.02, hz},
			0.022, 0.022,
		)
	}
	walnut.addCylinderAlong(
		mstvVec3{cartW*0.5 + 0.20, counterY + 0.02, -0.28},
		mstvVec3{cartW*0.5 + 0.20, counterY + 0.02, 0.28},
		0.018, 0.018, 12, true, true,
	)

	// 2. Painted Parisian timber cart body with recessed wainscot panels & brass trim.
	bodyH := counterY - baseY - 0.04
	bodyCy := baseY + bodyH*0.5
	painted.addBox(0, bodyCy, 0, cartW, bodyH, cartD)
	// Decorative raised molding frames on front (+Z) and back (-Z).
	for _, panelX := range []float64{-cartW * 0.24, cartW * 0.24} {
		walnut.addBox(panelX, bodyCy, cartD*0.5+0.008, cartW*0.40, bodyH*0.72, 0.016)
		painted.addBox(panelX, bodyCy, cartD*0.5+0.015, cartW*0.33, bodyH*0.58, 0.010)
		// Brass drawer/cabinet knobs on vendor side (-Z).
		brass.addCylinderAlong(
			mstvVec3{panelX, bodyCy + 0.08, -cartD * 0.5},
			mstvVec3{panelX, bodyCy + 0.08, -cartD*0.5 - 0.03},
			0.014, 0.018, 10, true, true,
		)
	}
	// Brass corner brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			brass.addBox(sx*(cartW*0.5+0.004), bodyCy, sz*(cartD*0.5+0.004), 0.026, bodyH, 0.026)
		}
	}

	// 3. Walnut & stainless countertop with twin cast-iron crepe griddles, espresso machine, and glass display dome.
	walnut.addBox(0, counterY-0.024, 0, cartW+0.12, 0.048, cartD+0.14)
	brass.addBox(0, counterY-0.024, cartD*0.5+0.075, cartW+0.14, 0.032, 0.018)

	// Twin circular cast-iron crepe griddles (billig) on left-center.
	for i, gx := range []float64{-0.46, -0.04} {
		steel.addCylinder(gx, counterY, 0.02, 0.185, 0.185, 0.034, 20, true, true)
		iron.addCylinder(gx, counterY+0.034, 0.02, 0.172, 0.172, 0.016, 20, true, true)
		// Golden crepe cooking on the first griddle.
		if i == 0 {
			pastry.addCylinder(gx, counterY+0.050, 0.02, 0.145, 0.145, 0.005, 18, true, true)
			// Wooden T-shaped batter spreader (rozell) resting across the griddle.
			yaw := 0.35 + rng.float64()*0.4
			walnut.addBoxRotY(gx+0.04, counterY+0.062, 0.02, 0.16, 0.010, 0.010, yaw)
			walnut.addBoxRotY(gx-0.02, counterY+0.062, 0.02, 0.012, 0.010, 0.11, yaw)
		}
	}

	// Compact brass/chrome espresso machine on the right side of the counter.
	espX, espZ := 0.48, -0.10
	steel.addBox(espX, counterY+0.16, espZ, 0.34, 0.32, 0.28)
	brass.addBox(espX, counterY+0.33, espZ, 0.35, 0.032, 0.29)
	brass.addCylinder(espX, counterY+0.346, espZ-0.02, 0.055, 0.042, 0.07, 14, true, true)
	// Portafilter group head & handle.
	steel.addCylinder(espX-0.06, counterY+0.15, espZ+0.15, 0.032, 0.032, 0.045, 12, true, true)
	walnut.addCylinderAlong(
		mstvVec3{espX - 0.06, counterY + 0.165, espZ + 0.17},
		mstvVec3{espX - 0.06, counterY + 0.15, espZ + 0.28},
		0.012, 0.016, 8, true, true,
	)
	// Stacked porcelain espresso cups on top of the machine.
	for _, cx := range []float64{espX - 0.08, espX + 0.08} {
		porcelain.addCylinder(cx, counterY+0.346, espZ+0.05, 0.026, 0.032, 0.055, 12, true, true)
	}

	// Glass pastry display dome on pedestal stand at front-right.
	domeX, domeZ := 0.42, 0.22
	porcelain.addCylinder(domeX, counterY, domeZ, 0.08, 0.05, 0.03, 14, true, true)
	porcelain.addCylinder(domeX, counterY+0.03, domeZ, 0.145, 0.15, 0.016, 18, true, true)
	// Folded crepes / croissants inside the dome.
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.09 + rng.float64()*0.3
		px := domeX + math.Cos(ang)*0.055
		pz := domeZ + math.Sin(ang)*0.055
		pastry.addBoxRotY(px, counterY+0.065, pz, 0.085, 0.032, 0.048, ang)
	}
	glass.addLathe(domeX, counterY+0.046, domeZ, [][2]float64{
		{0.138, 0.0}, {0.136, 0.06}, {0.122, 0.115}, {0.092, 0.158}, {0.048, 0.184}, {0.014, 0.194}, {0.018, 0.214}, {0.001, 0.224},
	}, 18)

	// 4. Four wrought-iron canopy corner posts + striped Parisian fabric awning.
	postX := cartW*0.5 - 0.04
	postZ := cartD*0.5 - 0.04
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			iron.addCylinder(sx*postX, counterY, sz*postZ, 0.018, 0.018, eaveY-counterY, 10, true, true)
			brass.addCylinder(sx*postX, counterY, sz*postZ, 0.028, 0.024, 0.04, 10, true, true)
			// Scroll-style diagonal brace near top.
			iron.addBeam(
				mstvVec3{sx * postX, eaveY - 0.22, sz * postZ},
				mstvVec3{sx * (postX - 0.18), eaveY - 0.02, sz * postZ},
				0.014, 0.014,
			)
		}
	}

	// Alternating burgundy & cream striped pitched awning with scalloped valance flaps.
	awningW := cartW + 0.34
	awningD := cartD + 0.44
	halfD := awningD * 0.5
	rise := peakY - eaveY
	slopeLen := math.Hypot(halfD, rise)
	slopeAng := math.Atan2(rise, halfD)
	stripes := 9
	stripeW := awningW / float64(stripes)
	for i := 0; i < stripes; i++ {
		sx := -awningW*0.5 + stripeW*(float64(i)+0.5)
		mat := burgundy
		if i%2 == 1 {
			mat = cream
		}
		mat.addBoxRotX(sx, eaveY+rise*0.5, halfD*0.5, stripeW+0.002, 0.024, slopeLen+0.02, slopeAng)
		mat.addBoxRotX(sx, eaveY+rise*0.5, -halfD*0.5, stripeW+0.002, 0.024, slopeLen+0.02, -slopeAng)
		// Front & back scalloped valance flaps.
		mat.addBox(sx, eaveY-0.085, halfD, stripeW-0.004, 0.17, 0.014)
		mat.addBox(sx, eaveY-0.085, -halfD, stripeW-0.004, 0.17, 0.014)
	}
	// Brass ridge finial bar.
	brass.addCylinderAlong(
		mstvVec3{-awningW * 0.5, peakY + 0.018, 0},
		mstvVec3{awningW * 0.5, peakY + 0.018, 0},
		0.016, 0.016, 10, true, true,
	)

	// Warm cafe globe string bulbs under the front awning eaves.
	for i := 0; i < 5; i++ {
		bx := -awningW*0.38 + awningW*0.76*float64(i)/4.0
		iron.addCylinder(bx, eaveY-0.06, halfD-0.06, 0.006, 0.006, 0.05, 6, true, true)
		bulb.addLathe(bx, eaveY-0.115, halfD-0.06, [][2]float64{
			{0.001, 0.0}, {0.022, 0.010}, {0.028, 0.028}, {0.022, 0.046}, {0.001, 0.056},
		}, 10)
	}

	// 5. Freestanding Parisian A-frame chalkboard menu board beside the cart (-X).
	boardX := -cartW*0.5 - 0.36
	boardZ := 0.22 + (rng.float64()-0.5)*0.05
	boardW := 0.44
	boardH := 0.78
	tilt := 0.19
	// Front & back hinged wooden frames + slate writing panels.
	walnut.addBoxRotX(boardX, boardH*0.5, boardZ+0.10, boardW, boardH, 0.026, -tilt)
	slate.addBoxRotX(boardX, boardH*0.53, boardZ+0.115, boardW-0.08, boardH-0.16, 0.010, -tilt)
	walnut.addBoxRotX(boardX, boardH*0.5, boardZ-0.10, boardW, boardH, 0.026, tilt)
	slate.addBoxRotX(boardX, boardH*0.53, boardZ-0.115, boardW-0.08, boardH-0.16, 0.010, tilt)
	// Brass hinge cap at top apex.
	brass.addCylinderAlong(
		mstvVec3{boardX - boardW*0.48, boardH - 0.01, boardZ},
		mstvVec3{boardX + boardW*0.48, boardH - 0.01, boardZ},
		0.012, 0.012, 8, true, true,
	)

	// 6. Optional Parisian bistro stools when -stools is explicitly enabled.
	if cfg.stools {
		stoolZ := cartD*0.5 + 0.36
		for _, sx := range []float64{-0.46, 0.46} {
			mstvAddWoodenStool(walnut, iron, sx, 0, stoolZ, 0.15, 0.56)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Prop Builders
// -----------------------------------------------------------------------------

func mstvAddSpokedWheel(wood, iron *mstvSubmesh, cx, cy, cz, radius, width float64, spokes int) {
	// Outer iron tire band + wooden felloe rim (axis 0 = normal along X, wait:
	// wheel rolls along X, so axle is along Z? Wait: in yatai the cart is wide along X and pulled along -X,
	// so the axle is along X if wheels are on left/right sides, OR wheels face outward along X.
	// Wait: in yatai wheelX = +/- (bodyW/2 + 0.085), axle goes from -wheelX to +wheelX (along X),
	// so the wheel plane is YZ (normal along X -> axis 0)!
	// In crepe cart, axle goes from -Z to +Z (along Z), so the wheel plane is XY (normal along Z -> axis 2).
	// Determine axle direction from whether the wheel is offset more in Z or X? Better: pass explicit helper or detect.
	// Let's keep this function for X-axis axle (wheel in YZ plane) if |cx| > |cz|, or Z-axis axle (wheel in XY plane) otherwise.
	axis := 0
	if math.Abs(cz) > math.Abs(cx) && math.Abs(cz) > 0.25 {
		axis = 2
	}
	iron.addTorus(cx, cy, cz, radius-0.012, 0.016, 22, 8, axis)
	wood.addTorus(cx, cy, cz, radius-0.036, 0.022, 22, 8, axis)

	// Central hub + spokes.
	if axis == 0 {
		wood.addCylinderAlong(
			mstvVec3{cx - width*0.65, cy, cz},
			mstvVec3{cx + width*0.65, cy, cz},
			0.052, 0.052, 12, true, true,
		)
		iron.addCylinderAlong(
			mstvVec3{cx - width*0.75, cy, cz},
			mstvVec3{cx + width*0.75, cy, cz},
			0.028, 0.028, 10, true, true,
		)
		for i := 0; i < spokes; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(spokes)
			dy := math.Cos(ang) * (radius - 0.04)
			dz := math.Sin(ang) * (radius - 0.04)
			wood.addCylinderAlong(
				mstvVec3{cx, cy, cz},
				mstvVec3{cx, cy + dy, cz + dz},
				0.013, 0.010, 6, false, false,
			)
		}
	} else {
		wood.addCylinderAlong(
			mstvVec3{cx, cy, cz - width*0.65},
			mstvVec3{cx, cy, cz + width*0.65},
			0.048, 0.048, 12, true, true,
		)
		iron.addCylinderAlong(
			mstvVec3{cx, cy, cz - width*0.75},
			mstvVec3{cx, cy, cz + width*0.75},
			0.024, 0.024, 10, true, true,
		)
		for i := 0; i < spokes; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(spokes)
			dx := math.Cos(ang) * (radius - 0.04)
			dy := math.Sin(ang) * (radius - 0.04)
			wood.addCylinderAlong(
				mstvVec3{cx, cy, cz},
				mstvVec3{cx + dx, cy + dy, cz},
				0.011, 0.009, 6, false, false,
			)
		}
	}
}

func mstvAddChochinLantern(lantern, dark, accent, iron *mstvSubmesh, cx, topY, cz, radius, height float64) {
	// Hanging wire hook from eave.
	iron.addCylinder(cx, topY-0.06, cz, 0.006, 0.006, 0.06, 6, true, true)
	bodyTop := topY - 0.06
	bodyBot := bodyTop - height

	// Top and bottom black lacquer rims.
	dark.addCylinder(cx, bodyTop-0.025, cz, radius*0.56, radius*0.52, 0.028, 14, true, true)
	dark.addCylinder(cx, bodyBot, cz, radius*0.52, radius*0.56, 0.028, 14, true, true)

	// Ribbed oblate paper lantern body via lathe profile.
	profile := make([][2]float64, 0, 15)
	rings := 12
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		y := t * (height - 0.04)
		// Smooth barrel silhouette with subtle bamboo-rib undulation.
		baseR := radius * (0.52 + 0.48*math.Sin(t*math.Pi))
		rib := 1.0 + 0.04*math.Sin(t*math.Pi*8.0)
		profile = append(profile, [2]float64{baseR * rib, y})
	}
	lantern.addLathe(cx, bodyBot+0.02, cz, profile, 16)

	// Bottom tassel.
	accent.addCylinder(cx, bodyBot-0.085, cz, 0.016, 0.008, 0.085, 8, true, true)
}

func mstvAddBrothPot(steel, iron, food *mstvSubmesh, cx, baseY, cz, radius, height float64) {
	// Pot body + rolled rim.
	steel.addCylinder(cx, baseY, cz, radius*0.96, radius, height, 18, true, false)
	steel.addTorus(cx, baseY+height, cz, radius, 0.011, 18, 8, 1)
	// Simmering broth surface inside.
	food.addCylinder(cx, baseY+height-0.045, cz, radius*0.92, radius*0.92, 0.012, 16, false, true)
	// Twin side loop handles.
	for _, sx := range []float64{-1, 1} {
		iron.addTorus(cx+sx*(radius+0.025), baseY+height*0.76, cz, 0.032, 0.008, 10, 6, 2)
	}
}

func mstvAddRamenBowl(ceramic, food, wood *mstvSubmesh, cx, baseY, cz, radius, height, yaw float64) {
	profile := [][2]float64{
		{radius * 0.44, 0.0},
		{radius * 0.46, height * 0.16},
		{radius * 0.78, height * 0.45},
		{radius * 0.96, height * 0.80},
		{radius * 1.02, height},
		{radius * 0.93, height},
		{radius * 0.84, height * 0.72},
		{radius * 0.56, height * 0.28},
		{0.001, height * 0.22},
	}
	ceramic.addLathe(cx, baseY, cz, profile, 16)
	// Broth surface disc inside the bowl.
	food.addCylinder(cx, baseY+height*0.72, cz, radius*0.82, radius*0.82, 0.008, 14, false, true)

	// Pair of wooden chopsticks resting across the rim.
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	halfL := radius * 1.25
	for _, off := range []float64{-0.012, 0.012} {
		ox, oz := -sa*off, ca*off
		p0 := mstvVec3{cx - ca*halfL + ox, baseY + height + 0.006, cz - sa*halfL + oz}
		p1 := mstvVec3{cx + ca*halfL + ox, baseY + height + 0.006, cz + sa*halfL + oz}
		wood.addCylinderAlong(p0, p1, 0.004, 0.0025, 6, true, true)
	}
}

func mstvAddChopstickCup(wood, dark *mstvSubmesh, cx, baseY, cz float64, rng *mstvRNG) {
	dark.addCylinder(cx, baseY, cz, 0.036, 0.040, 0.11, 12, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.float64()*0.3
		rBot := 0.012 + rng.float64()*0.010
		rTop := 0.024 + rng.float64()*0.014
		p0 := mstvVec3{cx + math.Cos(ang)*rBot, baseY + 0.08, cz + math.Sin(ang)*rBot}
		p1 := mstvVec3{cx + math.Cos(ang+0.2)*rTop, baseY + 0.22 + rng.float64()*0.015, cz + math.Sin(ang+0.2)*rTop}
		wood.addCylinderAlong(p0, p1, 0.0035, 0.0025, 5, true, true)
	}
}

func mstvAddWoodenStool(wood, dark *mstvSubmesh, cx, baseY, cz, seatR, height float64) {
	// Round seat slab.
	wood.addCylinder(cx, baseY+height-0.036, cz, seatR, seatR*1.02, 0.036, 16, true, true)
	// Four splayed legs + cross stretchers.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mstvVec3{cx + ca*seatR*1.05, baseY, cz + sa*seatR*1.05}
		pTop := mstvVec3{cx + ca*seatR*0.66, baseY + height - 0.034, cz + sa*seatR*0.66}
		dark.addCylinderAlong(pBot, pTop, 0.016, 0.020, 8, true, true)
	}
	// Stretcher rungs at 35% height.
	rungY := baseY + height*0.35
	rungR := seatR * 0.90
	dark.addCylinderAlong(
		mstvVec3{cx - rungR, rungY, cz},
		mstvVec3{cx + rungR, rungY, cz},
		0.011, 0.011, 6, true, true,
	)
	dark.addCylinderAlong(
		mstvVec3{cx, rungY, cz - rungR},
		mstvVec3{cx, rungY, cz + rungR},
		0.011, 0.011, 6, true, true,
	)
}

func mstvAddIndustrialStool(gunmetal, steel, cushion *mstvSubmesh, cx, baseY, cz, seatR, height float64) {
	// Heavy circular base + central steel column + footrest ring + padded vinyl seat.
	gunmetal.addCylinder(cx, baseY, cz, seatR*1.08, seatR*0.92, 0.028, 16, true, true)
	steel.addCylinder(cx, baseY+0.028, cz, 0.026, 0.026, height-0.09, 12, false, true)
	steel.addTorus(cx, baseY+height*0.32, cz, seatR*0.86, 0.012, 16, 8, 1)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		gunmetal.addCylinderAlong(
			mstvVec3{cx, baseY + height*0.32, cz},
			mstvVec3{cx + math.Cos(ang)*seatR*0.86, baseY + height*0.32, cz + math.Sin(ang)*seatR*0.86},
			0.009, 0.009, 6, false, false,
		)
	}
	gunmetal.addCylinder(cx, baseY+height-0.068, cz, seatR*0.95, seatR, 0.022, 16, true, true)
	cushion.addCylinder(cx, baseY+height-0.046, cz, seatR, seatR*0.96, 0.046, 16, true, true)
}

// -----------------------------------------------------------------------------
// Low-level Geometry Primitives & Deterministic PRNG
// -----------------------------------------------------------------------------

type mstvVec3 struct {
	x, y, z float64
}

func (v mstvVec3) add(o mstvVec3) mstvVec3 { return mstvVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mstvVec3) sub(o mstvVec3) mstvVec3 { return mstvVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mstvVec3) scale(s float64) mstvVec3 {
	return mstvVec3{v.x * s, v.y * s, v.z * s}
}
func (v mstvVec3) dot(o mstvVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mstvVec3) cross(o mstvVec3) mstvVec3 {
	return mstvVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mstvVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mstvVec3) normalized() mstvVec3 {
	l := v.len()
	if l < 1e-12 {
		return mstvVec3{0, 1, 0}
	}
	return mstvVec3{v.x / l, v.y / l, v.z / l}
}

type mstvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mstvSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-12 || math.IsNaN(nl) {
		nx, ny, nz = 0, 1, 0
	} else {
		nx, ny, nz = nx/nl, ny/nl, nz/nl
	}
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstvSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstvSubmesh) addQuad(p0, p1, p2, p3 mstvVec3) {
	e1 := p1.sub(p0)
	e2 := p3.sub(p0)
	n := e1.cross(e2).normalized()
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mstvSubmesh) addOrientedBox(center, axX, axY, axZ mstvVec3, sx, sy, sz float64) {
	hx := axX.scale(sx * 0.5)
	hy := axY.scale(sy * 0.5)
	hz := axZ.scale(sz * 0.5)

	c := func(dx, dy, dz float64) mstvVec3 {
		return center.add(hx.scale(dx)).add(hy.scale(dy)).add(hz.scale(dz))
	}

	// +Z front
	m.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1))
	// -Z back
	m.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1))
	// +X right
	m.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1))
	// -X left
	m.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1))
	// +Y top
	m.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1))
	// -Y bottom
	m.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1))
}

func (m *mstvSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mstvVec3{cx, cy, cz},
		mstvVec3{1, 0, 0},
		mstvVec3{0, 1, 0},
		mstvVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mstvSubmesh) addBoxRotX(cx, cy, cz, sx, sy, sz, pitch float64) {
	ca, sa := math.Cos(pitch), math.Sin(pitch)
	m.addOrientedBox(
		mstvVec3{cx, cy, cz},
		mstvVec3{1, 0, 0},
		mstvVec3{0, ca, sa},
		mstvVec3{0, -sa, ca},
		sx, sy, sz,
	)
}

func (m *mstvSubmesh) addBoxRotY(cx, cy, cz, sx, sy, sz, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	m.addOrientedBox(
		mstvVec3{cx, cy, cz},
		mstvVec3{ca, 0, -sa},
		mstvVec3{0, 1, 0},
		mstvVec3{sa, 0, ca},
		sx, sy, sz,
	)
}

func (m *mstvSubmesh) addBeam(p0, p1 mstvVec3, width, depth float64) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 {
		return
	}
	axY := d.scale(1.0 / length)
	ref := mstvVec3{0, 1, 0}
	if math.Abs(axY.dot(ref)) > 0.92 {
		ref = mstvVec3{1, 0, 0}
	}
	axX := ref.cross(axY).normalized()
	axZ := axX.cross(axY).normalized()
	mid := p0.add(p1).scale(0.5)
	m.addOrientedBox(mid, axX, axY, axZ, width, length, depth)
}

func (m *mstvSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	m.addCylinderAlong(
		mstvVec3{cx, y0, cz},
		mstvVec3{cx, y0 + h, cz},
		rBot, rTop, segs, capBot, capTop,
	)
}

func (m *mstvSubmesh) addCylinderAlong(p0, p1 mstvVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-7 {
		return
	}
	up := axis.scale(1.0 / h)
	ref := mstvVec3{0, 1, 0}
	if math.Abs(up.dot(ref)) > 0.92 {
		ref = mstvVec3{1, 0, 0}
	}
	uAxis := up.cross(ref).normalized()
	vAxis := up.cross(uAxis).normalized()

	slope := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.scale(ca).add(vAxis.scale(sa))
		n := radial.add(up.scale(slope)).normalized()
		q0 := p0.add(radial.scale(r0))
		q1 := p1.add(radial.scale(r1))
		ring0[s] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[s] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for s := 0; s < segs; s++ {
		m.addTri(ring0[s], ring1[s], ring1[s+1])
		m.addTri(ring0[s], ring1[s+1], ring0[s+1])
	}

	if cap0 && r0 > 1e-6 {
		n := up.scale(-1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			q := p0.add(radial.scale(r0))
			capRing[s] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s], capRing[s+1])
		}
	}
	if cap1 && r1 > 1e-6 {
		n := up
		cIdx := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			q := p1.add(radial.scale(r1))
			capRing[s] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s], capRing[s+1])
		}
	}
}

func (m *mstvSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, segsU, segsV int, axis int) {
	grid := make([][]uint32, segsU+1)
	for iu := 0; iu <= segsU; iu++ {
		u := float64(iu) / float64(segsU)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[iu] = make([]uint32, segsV+1)
		for iv := 0; iv <= segsV; iv++ {
			v := float64(iv) / float64(segsV)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx := r * ct
			ly := minorR * sp
			lz := r * st
			nx := cp * ct
			ny := sp
			nz := cp * st

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // ring normal along X
				px, py, pz = cx+ly, cy+lx, cz+lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // ring normal along Z
				px, py, pz = cx+lx, cy+lz, cz+ly
				rnx, rny, rnz = nx, nz, ny
			default: // ring normal along Y
				px, py, pz = cx+lx, cy+ly, cz+lz
				rnx, rny, rnz = nx, ny, nz
			}
			grid[iu][iv] = m.addVertex(px, py, pz, rnx, rny, rnz, u, v)
		}
	}
	for iu := 0; iu < segsU; iu++ {
		for iv := 0; iv < segsV; iv++ {
			a, b := grid[iu][iv], grid[iu+1][iv]
			c, d := grid[iu+1][iv+1], grid[iu][iv+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mstvSubmesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int) {
	nProf := len(profile)
	if nProf < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, nProf)
	for i := 0; i < nProf; i++ {
		r := profile[i][0]
		y := profile[i][1]
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		} else if i == nProf-1 {
			dr = r - profile[i-1][0]
			dy = y - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal in (r, y) plane: (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}

		v := float64(i) / float64(nProf-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rings[i][s] = m.addVertex(
				cx+r*ca, cy+y, cz+r*sa,
				nr*ca, ny, nr*sa,
				u, v,
			)
		}
	}
	for i := 0; i < nProf-1; i++ {
		for s := 0; s < segs; s++ {
			a, b := rings[i][s], rings[i][s+1]
			c, d := rings[i+1][s+1], rings[i+1][s]
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
}

func (m *mstvSubmesh) addCorrugatedPanel(cx, cy, cz, w, h, amp float64, waves int, facingAxis int) {
	if waves < 2 {
		waves = 2
	}
	steps := waves * 4
	grid := make([][]uint32, steps+1)
	for i := 0; i <= steps; i++ {
		u := float64(i) / float64(steps)
		phase := u * float64(waves) * 2.0 * math.Pi
		off := math.Sin(phase) * amp
		dOff := math.Cos(phase) * amp * float64(waves) * 2.0 * math.Pi / w
		nLen := math.Hypot(1.0, dOff)
		nMain := 1.0 / nLen
		nTan := -dOff / nLen

		grid[i] = make([]uint32, 2)
		for j := 0; j < 2; j++ {
			v := float64(j)
			y := cy + (v-0.5)*h
			sCoord := (u - 0.5) * w
			if facingAxis == 0 {
				// Panel spans Z (w) and Y (h), normal along X.
				sign := 1.0
				if cx < 0 {
					sign = -1.0
				}
				grid[i][j] = m.addVertex(cx+sign*off, y, cz+sCoord, sign*nMain, 0, nTan, u, v)
			} else {
				// Panel spans X (w) and Y (h), normal along Z.
				sign := 1.0
				if cz < 0 {
					sign = -1.0
				}
				grid[i][j] = m.addVertex(cx+sCoord, y, cz+sign*off, nTan, 0, sign*nMain, u, v)
			}
		}
	}
	for i := 0; i < steps; i++ {
		a, b := grid[i][0], grid[i+1][0]
		c, d := grid[i+1][1], grid[i][1]
		m.addTri(a, b, c)
		m.addTri(a, c, d)
	}
}

func (m *mstvSubmesh) addDrapedCloth(x0, x1, topY, height, zFront, waveAmp float64, segsX, segsY int) {
	if segsX < 2 {
		segsX = 2
	}
	if segsY < 2 {
		segsY = 2
	}
	thick := 0.006
	for side := 0; side < 2; side++ {
		sign := 1.0
		if side == 1 {
			sign = -1.0
		}
		grid := make([][]uint32, segsX+1)
		for ix := 0; ix <= segsX; ix++ {
			u := float64(ix) / float64(segsX)
			x := x0 + (x1-x0)*u
			grid[ix] = make([]uint32, segsY+1)
			for iy := 0; iy <= segsY; iy++ {
				v := float64(iy) / float64(segsY)
				y := topY - v*height
				// Gentle breeze billow increasing smoothly from top rod (v=0) to bottom hem (v=1).
				billow := waveAmp * (v * v) * (0.75 + 0.25*math.Sin(u*math.Pi))
				z := zFront + billow + sign*thick*0.5
				grid[ix][iy] = m.addVertex(x, y, z, 0, 0, sign, u, v)
			}
		}
		for ix := 0; ix < segsX; ix++ {
			for iy := 0; iy < segsY; iy++ {
				a, b := grid[ix][iy], grid[ix+1][iy]
				c, d := grid[ix+1][iy+1], grid[ix][iy+1]
				if side == 0 {
					m.addTri(a, d, c)
					m.addTri(a, c, b)
				} else {
					m.addTri(a, c, d)
					m.addTri(a, b, c)
				}
			}
		}
	}
}

// mstvRNG implements a deterministic SplitMix64 generator.
type mstvRNG struct {
	state uint64
}

func mstvNewRNG(seed int64) *mstvRNG {
	return &mstvRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mstvRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstvRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mstvCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstvCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstvCleanZero(v[0]), mstvCleanZero(v[1]), mstvCleanZero(v[2])}
}

func mstvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshkiosk-*.tmp")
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
