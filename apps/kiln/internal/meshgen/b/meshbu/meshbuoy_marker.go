package meshbu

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
	mbuymStyleChannel = "channel"
	mbuymStyleWeather = "weather"
	mbuymStyleMooring = "mooring"

	mbuymMatPresetPortRed        = "port-red"
	mbuymMatPresetStarboardGreen = "starboard-green"
	mbuymMatPresetHazardYellow   = "hazard-yellow"
	mbuymMatPresetNavalGrey      = "naval-grey"
	mbuymMatPresetWeatheredSteel = "weathered-steel"

	mbuymDefaultStyle = mbuymStyleChannel
	mbuymDefaultLit   = true
	mbuymDefaultSeed  = int64(1)

	mbuymMinDiameter = 0.8
	mbuymMaxDiameter = 8.0
	mbuymMinHeight   = 1.5
	mbuymMaxHeight   = 14.0
)

type mbuymOptions struct {
	Style    string
	Diameter float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mbuymReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Diameter    float64    `json:"diameter"`
	Height      float64    `json:"height"`
	Material    string     `json:"material"`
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

type mbuymResult struct {
	clikit.Result
	mbuymReport
}

func mbuymValidStyle(s string) bool {
	switch s {
	case mbuymStyleChannel, mbuymStyleWeather, mbuymStyleMooring:
		return true
	default:
		return false
	}
}

func mbuymValidMaterial(m string) bool {
	switch m {
	case mbuymMatPresetPortRed, mbuymMatPresetStarboardGreen, mbuymMatPresetHazardYellow, mbuymMatPresetNavalGrey, mbuymMatPresetWeatheredSteel:
		return true
	default:
		return false
	}
}

func mbuymDefaultMaterialForStyle(style string) string {
	switch style {
	case mbuymStyleWeather:
		return mbuymMatPresetHazardYellow
	case mbuymStyleMooring:
		return mbuymMatPresetNavalGrey
	default:
		return mbuymMatPresetPortRed
	}
}

func mbuymDefaultDims(style string) (diameter, height float64) {
	switch style {
	case mbuymStyleWeather:
		return 3.0, 4.6
	case mbuymStyleMooring:
		return 2.2, 3.6
	default:
		return 2.4, 5.4
	}
}

// mbuymPresets are the -style values of gen mesh buoy that build the buoys kiln gen mesh buoymarker built before it was merged into buoy, each naming the buoymarker style it builds.
var mbuymPresets = map[string]string{
	"channel-lantern": mbuymStyleChannel,
	"weather-sensor":  mbuymStyleWeather,
	"naval-mooring":   mbuymStyleMooring,
}

// mbuymPresetNames lists mbuymPresets in help order.
var mbuymPresetNames = []string{"channel-lantern", "weather-sensor", "naval-mooring"}

// mbuyVariantOnly are the flags gen mesh buoy reads only for the presets merged from buoymarker and buoybell.
var mbuyVariantOnly = []string{"diameter", "width", "depth", "height"}

// mbuyVariantFlags are the flags of the presets merged from buoymarker and buoybell.
type mbuyVariantFlags struct {
	diameter, width, depth, height float64
}

func (f *mbuyVariantFlags) define(fs *flag.FlagSet) {
	marker := strings.Join(mbuymPresetNames, ", ")
	bell := strings.Join(mbblPresetNames, ", ")
	fs.Float64Var(&f.diameter, "diameter", 0, fmt.Sprintf("with %s, float hull `diameter` in meters (0 uses style default; %.1f..%.1f)", marker, mbuymMinDiameter, mbuymMaxDiameter))
	fs.Float64Var(&f.width, "width", mbblDefaultWidth, fmt.Sprintf("with %s, hull X footprint in `meters` (%.1f..%.1f)", bell, mbblMinWidth, mbblMaxWidth))
	fs.Float64Var(&f.depth, "depth", mbblDefaultDepth, fmt.Sprintf("with %s, hull Z footprint in `meters` (%.1f..%.1f)", bell, mbblMinWidth, mbblMaxWidth))
	fs.Float64Var(&f.height, "height", 0, fmt.Sprintf("overall buoy `height` in meters: with %s, 0 uses style default, %.1f..%.1f; with %s, %.1f..%.1f, default %.1f", marker, mbuymMinHeight, mbuymMaxHeight, bell, mbblMinHeight, mbblMaxHeight, mbblDefaultHeight))
}

// mbuyVariantArgs are the buoy flags the presets merged from buoymarker and buoybell read.
type mbuyVariantArgs struct {
	preset string
	color  string
	lit    bool
	seed   int64
	out    string
	asJSON bool
	own    mbuyVariantFlags
}

// mbuymRun builds a buoymarker preset with its own builder: -color is its -material, taking port-red, starboard-green, hazard-yellow, naval-grey or weathered-steel, and -diameter, -height, -lit and -seed keep their names and buoymarker's defaults.
func mbuymRun(a *clikit.IO, set map[string]bool, v mbuyVariantArgs) error {
	for _, name := range []string{"scale", "bell", "width", "depth"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	diameter, height := v.own.diameter, v.own.height
	lit := mbuymDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mbuymDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	if !mbuymIsFinite(diameter) || diameter < 0 || (diameter > 0 && (diameter < mbuymMinDiameter || diameter > mbuymMaxDiameter)) {
		return clikit.Usagef("-diameter must be 0 or finite in [%.1f, %.1f], got %v", mbuymMinDiameter, mbuymMaxDiameter, diameter)
	}
	if !mbuymIsFinite(height) || height < 0 || (height > 0 && (height < mbuymMinHeight || height > mbuymMaxHeight)) {
		return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f] with -style %s, got %v", mbuymMinHeight, mbuymMaxHeight, v.preset, height)
	}

	matNorm := strings.ToLower(strings.TrimSpace(v.color))
	if matNorm != "" && !mbuymValidMaterial(matNorm) {
		return clikit.Usagef("-color must be port-red, starboard-green, hazard-yellow, naval-grey, or weathered-steel with -style %s, got %q", v.preset, v.color)
	}

	opts := mbuymOptions{
		Style:    mbuymPresets[v.preset],
		Diameter: diameter,
		Height:   height,
		Material: matNorm,
		Lit:      lit,
		Seed:     seed,
	}

	rep, err := mbuymWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mbuymResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbuoy"},
		mbuymReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, diameter=%.2f, height=%.2f, material=%s, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
			rep.Output, v.preset, rep.Diameter, rep.Height, rep.Material, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ============================================================================
// Materials
// ============================================================================

type mbuymMatSlot int

const (
	mbuymMatHull mbuymMatSlot = iota
	mbuymMatTrim
	mbuymMatSteel
	mbuymMatDarkIron
	mbuymMatRubber
	mbuymMatBrass
	mbuymMatSolar
	mbuymMatGlass
	mbuymMatBeacon
	mbuymMatCount
)

func mbuymBuildMaterials(preset string, lit bool) [mbuymMatCount]scenemodel.Material {
	var (
		hullCol     [3]float64
		hullMetal   float32
		hullRough   float32
		trimCol     [3]float64
		steelCol    [3]float64
		ironCol     [3]float64
		rubberCol   = mbuymRGB(26, 28, 31)
		brassCol    = mbuymRGB(198, 156, 68)
		brassRough  = float32(0.28)
		solarCol    = mbuymRGB(20, 38, 76)
		glassCol    = mbuymRGB(210, 232, 240)
		beaconCol   [3]float64
		beaconEmiss math3d.Vec3
	)

	switch preset {
	case mbuymMatPresetStarboardGreen:
		hullCol = mbuymRGB(24, 128, 72)
		hullMetal = 0.22
		hullRough = 0.42
		trimCol = mbuymRGB(236, 238, 234)
		steelCol = mbuymRGB(168, 176, 182)
		ironCol = mbuymRGB(52, 56, 60)
		beaconCol = mbuymRGB(72, 242, 130)
		if lit {
			beaconEmiss = math3d.Vec3{X: 0.25, Y: 2.20, Z: 0.55}
		}
	case mbuymMatPresetHazardYellow:
		hullCol = mbuymRGB(232, 178, 22)
		hullMetal = 0.18
		hullRough = 0.38
		trimCol = mbuymRGB(36, 40, 44)
		steelCol = mbuymRGB(186, 194, 200)
		ironCol = mbuymRGB(48, 52, 56)
		beaconCol = mbuymRGB(255, 196, 44)
		if lit {
			beaconEmiss = math3d.Vec3{X: 2.30, Y: 1.55, Z: 0.18}
		}
	case mbuymMatPresetNavalGrey:
		hullCol = mbuymRGB(92, 102, 112)
		hullMetal = 0.48
		hullRough = 0.50
		trimCol = mbuymRGB(206, 62, 36)
		steelCol = mbuymRGB(122, 132, 140)
		ironCol = mbuymRGB(44, 48, 52)
		beaconCol = mbuymRGB(248, 92, 42)
		if lit {
			beaconEmiss = math3d.Vec3{X: 2.35, Y: 0.55, Z: 0.15}
		}
	case mbuymMatPresetWeatheredSteel:
		hullCol = mbuymRGB(124, 78, 56)
		hullMetal = 0.56
		hullRough = 0.68
		trimCol = mbuymRGB(162, 112, 72)
		steelCol = mbuymRGB(110, 106, 98)
		ironCol = mbuymRGB(56, 48, 44)
		brassCol = mbuymRGB(148, 122, 66)
		brassRough = 0.48
		beaconCol = mbuymRGB(246, 172, 64)
		if lit {
			beaconEmiss = math3d.Vec3{X: 2.15, Y: 1.25, Z: 0.25}
		}
	default: // port-red
		hullCol = mbuymRGB(192, 34, 32)
		hullMetal = 0.22
		hullRough = 0.42
		trimCol = mbuymRGB(238, 236, 230)
		steelCol = mbuymRGB(168, 175, 182)
		ironCol = mbuymRGB(50, 54, 58)
		beaconCol = mbuymRGB(252, 68, 46)
		if lit {
			beaconEmiss = math3d.Vec3{X: 2.40, Y: 0.35, Z: 0.18}
		}
	}

	if !lit {
		beaconCol = mbuymRGB(94, 102, 108)
	}

	return [mbuymMatCount]scenemodel.Material{
		mbuymMatHull: {
			Name:      "buoymarker_hull",
			BaseColor: math3d.Vec4{X: float32(hullCol[0]), Y: float32(hullCol[1]), Z: float32(hullCol[2]), W: 1},
			Metallic:  hullMetal,
			Roughness: hullRough,
		},
		mbuymMatTrim: {
			Name:      "buoymarker_trim",
			BaseColor: math3d.Vec4{X: float32(trimCol[0]), Y: float32(trimCol[1]), Z: float32(trimCol[2]), W: 1},
			Metallic:  0.18,
			Roughness: 0.44,
		},
		mbuymMatSteel: {
			Name:      "buoymarker_steel",
			BaseColor: math3d.Vec4{X: float32(steelCol[0]), Y: float32(steelCol[1]), Z: float32(steelCol[2]), W: 1},
			Metallic:  0.78,
			Roughness: 0.36,
		},
		mbuymMatDarkIron: {
			Name:      "buoymarker_dark_iron",
			BaseColor: math3d.Vec4{X: float32(ironCol[0]), Y: float32(ironCol[1]), Z: float32(ironCol[2]), W: 1},
			Metallic:  0.72,
			Roughness: 0.56,
		},
		mbuymMatRubber: {
			Name:      "buoymarker_rubber",
			BaseColor: math3d.Vec4{X: float32(rubberCol[0]), Y: float32(rubberCol[1]), Z: float32(rubberCol[2]), W: 1},
			Metallic:  0.04,
			Roughness: 0.88,
		},
		mbuymMatBrass: {
			Name:      "buoymarker_brass",
			BaseColor: math3d.Vec4{X: float32(brassCol[0]), Y: float32(brassCol[1]), Z: float32(brassCol[2]), W: 1},
			Metallic:  0.88,
			Roughness: brassRough,
		},
		mbuymMatSolar: {
			Name:      "buoymarker_solar",
			BaseColor: math3d.Vec4{X: float32(solarCol[0]), Y: float32(solarCol[1]), Z: float32(solarCol[2]), W: 1},
			Metallic:  0.34,
			Roughness: 0.16,
		},
		mbuymMatGlass: {
			Name:      "buoymarker_glass",
			BaseColor: math3d.Vec4{X: float32(glassCol[0]), Y: float32(glassCol[1]), Z: float32(glassCol[2]), W: 0.62},
			Metallic:  0.12,
			Roughness: 0.08,
			AlphaMode: render3d.AlphaBlend,
		},
		mbuymMatBeacon: {
			Name:      "buoymarker_beacon",
			BaseColor: math3d.Vec4{X: float32(beaconCol[0]), Y: float32(beaconCol[1]), Z: float32(beaconCol[2]), W: 1},
			Emissive:  beaconEmiss,
			Metallic:  0.10,
			Roughness: 0.18,
		},
	}
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func mbuymBuildBuoyMarker(opts mbuymOptions) (*scenemodel.Built, mbuymReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbuymDefaultStyle
	}
	if !mbuymValidStyle(style) {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: invalid style %q", style)
	}
	if !mbuymIsFinite(opts.Diameter) || opts.Diameter < 0 || (opts.Diameter > 0 && (opts.Diameter < mbuymMinDiameter || opts.Diameter > mbuymMaxDiameter)) {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: diameter must be 0 or in [%.1f, %.1f], got %v", mbuymMinDiameter, mbuymMaxDiameter, opts.Diameter)
	}
	if !mbuymIsFinite(opts.Height) || opts.Height < 0 || (opts.Height > 0 && (opts.Height < mbuymMinHeight || opts.Height > mbuymMaxHeight)) {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: height must be 0 or in [%.1f, %.1f], got %v", mbuymMinHeight, mbuymMaxHeight, opts.Height)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mbuymDefaultMaterialForStyle(style)
	} else if !mbuymValidMaterial(matPreset) {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: invalid material preset %q", opts.Material)
	}

	defD, defH := mbuymDefaultDims(style)
	diam := opts.Diameter
	if diam == 0 {
		diam = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}

	resolved := opts
	resolved.Style = style
	resolved.Diameter = diam
	resolved.Height = h
	resolved.Material = matPreset

	mats := mbuymBuildMaterials(matPreset, resolved.Lit)
	b := mbuymNewBuilder(resolved.Seed)

	switch style {
	case mbuymStyleChannel:
		mbuymBuildStyleChannel(b, resolved)
	case mbuymStyleWeather:
		mbuymBuildStyleWeather(b, resolved)
	case mbuymStyleMooring:
		mbuymBuildStyleMooring(b, resolved)
	}

	b.ground()

	parts := make([]scenemodel.Part, 0, mbuymMatCount)
	matNames := make([]string, 0, mbuymMatCount)
	hasEmissive := false
	for slot := mbuymMatSlot(0); slot < mbuymMatCount; slot++ {
		sm := b.slots[slot]
		if len(sm.pos) == 0 || len(sm.idx) == 0 {
			continue
		}
		idx := len(parts)
		mat := mats[slot]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       sm.toMesh(),
			MeshID:     uint32(idx),
			MaterialID: uint32(idx),
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}
	if len(parts) == 0 {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("buoymarker")
	if err := root.AddChild(node); err != nil {
		return nil, mbuymReport{}, fmt.Errorf("gen mesh buoymarker: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"buoymarker": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "buoymarker",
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

	rep := mbuymReport{
		Style:       style,
		Diameter:    diam,
		Height:      h,
		Material:    matPreset,
		Lit:         resolved.Lit,
		HasEmissive: hasEmissive,
		Seed:        resolved.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbuymCleanVec3(bMin),
		BoundsMax:   mbuymCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbuymWriteGLB(outPath string, opts mbuymOptions) (mbuymReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbuymReport{}, errors.New("gen mesh buoymarker: output path is required")
	}
	built, rep, err := mbuymBuildBuoyMarker(opts)
	if err != nil {
		return mbuymReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbuymReport{}, fmt.Errorf("gen mesh buoymarker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbuymReport{}, fmt.Errorf("gen mesh buoymarker: mkdir: %w", err)
	}
	if err := mbuymWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbuymReport{}, fmt.Errorf("gen mesh buoymarker: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Channel — Classic Red/Green Channel Bell & Lantern Buoy
// ============================================================================

func mbuymBuildStyleChannel(b *mbuymBuilder, opts mbuymOptions) {
	r := opts.Diameter * 0.5
	h := opts.Height

	// Vertical budget (relative to y=0 at bottom mooring eye before grounding):
	// Counterweight skirt: 0.0 -> 0.25*h
	// Float hull:          0.25*h -> 0.45*h
	// Open-lattice tower:  0.45*h -> 0.85*h
	// Top Fresnel lantern: 0.85*h -> 1.00*h
	skirtH := h * 0.23
	hullBot := skirtH
	hullH := h * 0.21
	deckY := hullBot + hullH
	towerH := h * 0.40
	galleryY := deckY + towerH
	lanternH := h * 0.16

	// Counterweight ballast tube, cruciform keel fins, and heavy mooring eye.
	mbuymAddCounterweightSkirt(b, r*0.36, r*0.20, hullBot, 4, true)

	// Riveted steel float hull with welded plate seams and chamfered deck.
	hullProfile := [][2]float64{
		{r * 0.36, hullBot},
		{r * 0.78, hullBot + hullH*0.18},
		{r * 0.98, hullBot + hullH*0.42},
		{r * 1.00, hullBot + hullH*0.62},
		{r * 0.96, hullBot + hullH*0.86},
		{r * 0.82, deckY},
	}
	b.slot(mbuymMatHull).addLathe(hullProfile, 28, true, true)

	// Contrast trim band around upper hull shoulder.
	trimProfile := [][2]float64{
		{r * 0.99, hullBot + hullH*0.66},
		{r * 0.98, hullBot + hullH*0.80},
	}
	b.slot(mbuymMatTrim).addLathe(trimProfile, 28, false, false)

	// Rivet rings along hull plate seams.
	rivetPhase := b.rng.float64() * 0.15
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.99, hullBot+hullH*0.44, 24, r*0.022, rivetPhase)
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.965, hullBot+hullH*0.84, 24, r*0.020, rivetPhase+0.07)
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.80, deckY-hullH*0.02, 20, r*0.018, rivetPhase)

	// Heavy rubber waterline bumper fender ring with rub-strakes.
	mbuymAddWaterlineBumper(b, r*1.01, hullBot+hullH*0.52, math.Max(0.06, r*0.075), 12)

	// Deck inspection hatch with bolted rim and dogs, plus 4 lifting shackles.
	mbuymAddDeckHatch(b, r*0.32, deckY, r*0.24, r*0.06)
	mbuymAddLiftingShackles(b, r*0.72, deckY, 4, r*0.085, math.Pi*0.25)

	// 4-legged tapered open-lattice steel tower mast.
	baseRad := r * 0.60
	topRad := r * 0.30
	legR := math.Max(0.028, r*0.036)
	strutR := math.Max(0.018, r*0.022)
	bays := 3
	legCount := 4

	// Base gusset feet on deck.
	for i := 0; i < legCount; i++ {
		ang := float64(i)*2*math.Pi/float64(legCount) + math.Pi*0.25
		bx, bz := math.Cos(ang)*baseRad, math.Sin(ang)*baseRad
		tx, tz := math.Cos(ang)*topRad, math.Sin(ang)*topRad
		pBot := mbuymV3(bx, deckY, bz)
		pTop := mbuymV3(tx, galleryY, tz)

		b.slot(mbuymMatHull).addStrut(pBot, pTop, legR, 8)
		b.slot(mbuymMatDarkIron).addCylinder(pBot, legR*2.2, legR*1.4, 8)
	}

	// Horizontal collar rings and X-bracing diagonals for each bay.
	for bay := 0; bay < bays; bay++ {
		t0 := float64(bay) / float64(bays)
		t1 := float64(bay+1) / float64(bays)
		y0 := deckY + towerH*t0
		y1 := deckY + towerH*t1
		r0 := baseRad + (topRad-baseRad)*t0
		r1 := baseRad + (topRad-baseRad)*t1

		for i := 0; i < legCount; i++ {
			a0 := float64(i)*2*math.Pi/float64(legCount) + math.Pi*0.25
			a1 := float64((i+1)%legCount)*2*math.Pi/float64(legCount) + math.Pi*0.25

			p00 := mbuymV3(math.Cos(a0)*r0, y0, math.Sin(a0)*r0)
			p10 := mbuymV3(math.Cos(a1)*r0, y0, math.Sin(a1)*r0)
			p01 := mbuymV3(math.Cos(a0)*r1, y1, math.Sin(a0)*r1)
			p11 := mbuymV3(math.Cos(a1)*r1, y1, math.Sin(a1)*r1)

			// Upper horizontal rail of bay.
			b.slot(mbuymMatSteel).addStrut(p01, p11, strutR*1.1, 6)
			// X-bracing on bays 0 and 2 (leave middle bay open for bell visibility & strikers).
			if bay != 1 {
				b.slot(mbuymMatSteel).addStrut(p00, p11, strutR*0.85, 6)
				b.slot(mbuymMatSteel).addStrut(p10, p01, strutR*0.85, 6)
			}
		}
	}

	// Service ladder along one face (+X side).
	ladderR0 := baseRad*0.76 + r*0.04
	ladderR1 := topRad*0.76 + r*0.04
	ladderW := math.Max(0.24, r*0.20)
	b.slot(mbuymMatSteel).addStrut(mbuymV3(ladderR0, deckY, -ladderW*0.5), mbuymV3(ladderR1, galleryY, -ladderW*0.5), strutR*0.85, 6)
	b.slot(mbuymMatSteel).addStrut(mbuymV3(ladderR0, deckY, ladderW*0.5), mbuymV3(ladderR1, galleryY, ladderW*0.5), strutR*0.85, 6)
	rungs := 7
	for k := 1; k <= rungs; k++ {
		f := float64(k) / float64(rungs+1)
		rx := ladderR0 + (ladderR1-ladderR0)*f
		ry := deckY + towerH*f
		b.slot(mbuymMatSteel).addStrut(mbuymV3(rx, ry, -ladderW*0.5), mbuymV3(rx, ry, ladderW*0.5), strutR*0.65, 6)
	}

	// Suspended cast brass fog bell with 4 wave-actuated clapper hammers inside middle bay.
	bellTopY := deckY + towerH*0.64
	bellH := towerH * 0.30
	bellR := math.Min(r*0.28, bellH*0.56)
	mbuymAddBrassFogBell(b, bellTopY, bellH, bellR, b.rng.float64()*math.Pi*0.5)

	// Top gallery platform with circular handrail and stanchions.
	galR := topRad * 1.42
	galThick := math.Max(0.04, h*0.012)
	b.slot(mbuymMatSteel).addCylinder(mbuymV3(0, galleryY, 0), galR, galThick, 20)
	railH := math.Max(0.22, lanternH*0.42)
	b.slot(mbuymMatTrim).addTorus(mbuymV3(0, galleryY+railH, 0), galR*0.95, strutR*0.9, 20, 8)
	for i := 0; i < 8; i++ {
		ang := float64(i) * 2 * math.Pi / 8.0
		sx, sz := math.Cos(ang)*galR*0.95, math.Sin(ang)*galR*0.95
		b.slot(mbuymMatTrim).addStrut(mbuymV3(sx, galleryY+galThick, sz), mbuymV3(sx, galleryY+railH, sz), strutR*0.75, 6)
	}

	// Octahedral radar reflector mounted just below gallery deck.
	mbuymAddRadarReflector(b, galleryY-towerH*0.14, r*0.20)

	// Top Fresnel beacon lantern on pedestal.
	mbuymAddFresnelLantern(b, galleryY+galThick, lanternH, math.Max(0.16, r*0.20), opts.Lit)
}

// ============================================================================
// Style 2: Weather — Yellow Offshore Weather / Oceanographic Sensor Buoy
// ============================================================================

func mbuymBuildStyleWeather(b *mbuymBuilder, opts mbuymOptions) {
	r := opts.Diameter * 0.5
	h := opts.Height

	skirtH := h * 0.20
	hullBot := skirtH
	hullH := h * 0.18
	deckY := hullBot + hullH
	mastH := h * 0.46
	topY := deckY + mastH
	lanternH := h * 0.16

	// Compact counterweight ballast column & stabilizing tripod bridle with heavy mooring eye.
	mbuymAddCounterweightSkirt(b, r*0.30, r*0.16, hullBot, 3, false)

	// Wide discus oceanographic float hull.
	discusProfile := [][2]float64{
		{r * 0.30, hullBot},
		{r * 0.72, hullBot + hullH*0.16},
		{r * 0.98, hullBot + hullH*0.46},
		{r * 1.00, hullBot + hullH*0.64},
		{r * 0.94, hullBot + hullH*0.88},
		{r * 0.84, deckY},
	}
	b.slot(mbuymMatHull).addLathe(discusProfile, 32, true, true)

	// Dark contrast identification band on upper discus bevel.
	bandProfile := [][2]float64{
		{r * 0.97, hullBot + hullH*0.74},
		{r * 0.94, hullBot + hullH*0.87},
	}
	b.slot(mbuymMatTrim).addLathe(bandProfile, 32, false, false)

	// Rivet bands around discus flange.
	rivetPhase := b.rng.float64() * 0.2
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.99, hullBot+hullH*0.50, 28, r*0.018, rivetPhase)
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.83, deckY-hullH*0.02, 24, r*0.016, rivetPhase+0.05)

	// Heavy rubber perimeter fender bumper ring.
	mbuymAddWaterlineBumper(b, r*1.01, hullBot+hullH*0.56, math.Max(0.065, r*0.068), 16)

	// Central watertight electronics compartment dome & 3 deck battery lockers.
	b.slot(mbuymMatTrim).addCylinder(mbuymV3(0, deckY, 0), r*0.36, hullH*0.28, 16)
	mbuymAddRivetRing(b, mbuymMatSteel, r*0.355, deckY+hullH*0.26, 12, r*0.014, 0)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/3.0
		lx, lz := math.Cos(ang)*r*0.58, math.Sin(ang)*r*0.58
		b.slot(mbuymMatSteel).addOrientedBox(mbuymV3(lx, deckY+hullH*0.14, lz), mbuymV3(r*0.22, hullH*0.28, r*0.16), ang)
	}

	// 3 heavy deck lifting shackles.
	mbuymAddLiftingShackles(b, r*0.76, deckY, 3, r*0.075, 0)

	// 3-legged aluminum open-lattice oceanographic instrument tower.
	baseRad := r * 0.48
	topRad := r * 0.24
	legR := math.Max(0.026, r*0.028)
	strutR := math.Max(0.016, r*0.018)
	legCount := 3
	bays := 3

	for i := 0; i < legCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(legCount)
		pBot := mbuymV3(math.Cos(ang)*baseRad, deckY, math.Sin(ang)*baseRad)
		pTop := mbuymV3(math.Cos(ang)*topRad, topY, math.Sin(ang)*topRad)
		b.slot(mbuymMatSteel).addStrut(pBot, pTop, legR, 8)
		b.slot(mbuymMatDarkIron).addCylinder(pBot, legR*2.1, legR*1.4, 8)
	}

	for bay := 0; bay < bays; bay++ {
		t0 := float64(bay) / float64(bays)
		t1 := float64(bay+1) / float64(bays)
		y0 := deckY + mastH*t0
		y1 := deckY + mastH*t1
		r0 := baseRad + (topRad-baseRad)*t0
		r1 := baseRad + (topRad-baseRad)*t1
		for i := 0; i < legCount; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(legCount)
			a1 := float64((i+1)%legCount) * 2 * math.Pi / float64(legCount)
			p00 := mbuymV3(math.Cos(a0)*r0, y0, math.Sin(a0)*r0)
			p10 := mbuymV3(math.Cos(a1)*r0, y0, math.Sin(a1)*r0)
			p01 := mbuymV3(math.Cos(a0)*r1, y1, math.Sin(a0)*r1)
			p11 := mbuymV3(math.Cos(a1)*r1, y1, math.Sin(a1)*r1)
			b.slot(mbuymMatSteel).addStrut(p01, p11, strutR*1.1, 6)
			b.slot(mbuymMatSteel).addStrut(p00, p11, strutR*0.85, 6)
			b.slot(mbuymMatSteel).addStrut(p10, p01, strutR*0.85, 6)
		}
	}

	// Angled 3-panel photovoltaic solar array mounted around lower mast.
	mbuymAddSolarPanelArray(b, deckY+mastH*0.26, r*0.50, r*0.44, mastH*0.28, 3)

	// Top instrument plate, anemometers, wind vane, radiation shield, telemetry dome & whip antennas.
	plateR := topRad * 1.35
	plateThick := math.Max(0.035, h*0.010)
	b.slot(mbuymMatSteel).addCylinder(mbuymV3(0, topY, 0), plateR, plateThick, 18)

	sensorYaw := b.rng.float64() * 2 * math.Pi
	mbuymAddWeatherSensors(b, topY+plateThick, r, mastH, sensorYaw)

	// Top Fresnel warning beacon lantern.
	mbuymAddFresnelLantern(b, topY+plateThick, lanternH, math.Max(0.14, r*0.15), opts.Lit)
}

// ============================================================================
// Style 3: Mooring — Naval Mooring / Mine-Warning Float Buoy
// ============================================================================

func mbuymBuildStyleMooring(b *mbuymBuilder, opts mbuymOptions) {
	r := opts.Diameter * 0.5
	h := opts.Height

	skirtH := h * 0.24
	hullBot := skirtH
	hullH := h * 0.36
	deckY := hullBot + hullH
	cageH := h * 0.24
	cageTopY := deckY + cageH
	lanternH := h * 0.16

	// Heavy armored counterweight skirt with 4 thick fins and forged mooring eye.
	mbuymAddCounterweightSkirt(b, r*0.42, r*0.24, hullBot, 4, true)

	// Heavy spherical-barrel riveted naval steel float hull.
	barrelProfile := [][2]float64{
		{r * 0.42, hullBot},
		{r * 0.80, hullBot + hullH*0.14},
		{r * 0.98, hullBot + hullH*0.32},
		{r * 1.00, hullBot + hullH*0.50},
		{r * 0.98, hullBot + hullH*0.68},
		{r * 0.84, hullBot + hullH*0.88},
		{r * 0.68, deckY},
	}
	b.slot(mbuymMatHull).addLathe(barrelProfile, 28, true, true)

	// High-visibility hazard waist band.
	hazardProfile := [][2]float64{
		{r * 1.005, hullBot + hullH*0.42},
		{r * 1.005, hullBot + hullH*0.58},
	}
	b.slot(mbuymMatTrim).addLathe(hazardProfile, 28, false, false)

	// Heavy rivet bands on upper and lower weld seams.
	rivetPhase := b.rng.float64() * 0.12
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.985, hullBot+hullH*0.33, 24, r*0.025, rivetPhase)
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.985, hullBot+hullH*0.67, 24, r*0.025, rivetPhase+0.06)
	mbuymAddRivetRing(b, mbuymMatDarkIron, r*0.67, deckY-hullH*0.02, 16, r*0.022, rivetPhase)

	// Twin heavy rubber fender bumper rings (lower & upper waterline guards).
	mbuymAddWaterlineBumper(b, r*1.01, hullBot+hullH*0.36, math.Max(0.055, r*0.062), 10)
	mbuymAddWaterlineBumper(b, r*1.01, hullBot+hullH*0.64, math.Max(0.055, r*0.062), 10)

	// Bolted warning / naval ID plaques around the waist.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		px, pz := math.Cos(ang)*r*0.94, math.Sin(ang)*r*0.94
		b.slot(mbuymMatTrim).addOrientedBox(mbuymV3(px, hullBot+hullH*0.76, pz), mbuymV3(r*0.05, hullH*0.14, r*0.34), ang)
	}

	// Heavy deck mooring swivel boss & hawser ring on +X deck offset, plus 4 lifting shackles.
	swivelX := r * 0.42
	b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(swivelX, deckY, 0), r*0.14, hullH*0.12, 12)
	b.slot(mbuymMatDarkIron).addTorus(mbuymV3(swivelX, deckY+hullH*0.18, 0), r*0.13, r*0.036, 16, 8)
	mbuymAddLiftingShackles(b, r*0.58, deckY, 4, r*0.095, math.Pi*0.25)

	// Squat armored 4-post lattice guard cage protecting radar reflector and lantern.
	baseRad := r * 0.42
	topRad := r * 0.28
	postR := math.Max(0.030, r*0.038)
	ringR := math.Max(0.020, r*0.025)

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		pBot := mbuymV3(math.Cos(ang)*baseRad, deckY, math.Sin(ang)*baseRad)
		pTop := mbuymV3(math.Cos(ang)*topRad, cageTopY, math.Sin(ang)*topRad)
		b.slot(mbuymMatDarkIron).addStrut(pBot, pTop, postR, 8)
		b.slot(mbuymMatDarkIron).addCylinder(pBot, postR*2.0, postR*1.4, 8)
	}
	// Two heavy armored guard hoops around the cage.
	b.slot(mbuymMatSteel).addTorus(mbuymV3(0, deckY+cageH*0.48, 0), (baseRad+topRad)*0.52, ringR, 20, 8)
	b.slot(mbuymMatSteel).addTorus(mbuymV3(0, cageTopY, 0), topRad*1.06, ringR*1.1, 20, 8)

	// Diagonal reinforcement struts on cage.
	for i := 0; i < 4; i++ {
		a0 := float64(i)*math.Pi*0.5 + math.Pi*0.25
		a1 := float64((i+1)%4)*math.Pi*0.5 + math.Pi*0.25
		p00 := mbuymV3(math.Cos(a0)*baseRad, deckY+cageH*0.06, math.Sin(a0)*baseRad)
		p11 := mbuymV3(math.Cos(a1)*topRad, cageTopY-cageH*0.04, math.Sin(a1)*topRad)
		b.slot(mbuymMatDarkIron).addStrut(p00, p11, ringR*0.85, 6)
	}

	// Internal radar reflector inside the armored cage.
	mbuymAddRadarReflector(b, deckY+cageH*0.52, r*0.22)

	// Top mounting cap & armored Fresnel warning lantern.
	capThick := math.Max(0.04, h*0.014)
	b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(0, cageTopY, 0), topRad*1.12, capThick, 16)
	mbuymAddFresnelLantern(b, cageTopY+capThick, lanternH, math.Max(0.15, r*0.18), opts.Lit)
}

// ============================================================================
// Shared Maritime Sub-Assemblies
// ============================================================================

func mbuymAddCounterweightSkirt(b *mbuymBuilder, topR, botR, height float64, finCount int, heavyBallast bool) {
	eyeR := math.Max(0.075, botR*0.42)
	eyeTube := math.Max(0.026, eyeR*0.30)
	eyeCenterY := eyeR + eyeTube

	tubeBotY := eyeCenterY + eyeR*0.75
	if tubeBotY >= height*0.85 {
		tubeBotY = height * 0.25
	}

	// Tapered submerged counterweight skirt tube.
	profile := [][2]float64{
		{botR * 0.72, tubeBotY},
		{botR, tubeBotY + (height-tubeBotY)*0.18},
		{topR * 0.92, height * 0.86},
		{topR, height},
	}
	b.slot(mbuymMatDarkIron).addLathe(profile, 20, true, false)

	// Heavy cast-iron ballast collar at bottom of skirt.
	if heavyBallast {
		b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(0, tubeBotY, 0), botR*1.28, (height-tubeBotY)*0.16, 16)
	}

	// Cruciform / tri-fin stabilizing keel fins.
	finH := (height - tubeBotY) * 0.72
	finY := tubeBotY + finH*0.52
	finThick := math.Max(0.025, topR*0.09)
	finSpan := topR * 0.72
	for i := 0; i < finCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(finCount)
		fx := math.Cos(ang) * (botR*0.75 + finSpan*0.45)
		fz := math.Sin(ang) * (botR*0.75 + finSpan*0.45)
		b.slot(mbuymMatHull).addOrientedBox(mbuymV3(fx, finY, fz), mbuymV3(finSpan, finH, finThick), ang)
	}

	// Heavy forged bottom mooring eye & clevis lug.
	b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(0, eyeCenterY+eyeR*0.45, 0), eyeR*0.55, eyeR*0.65, 10)
	b.slot(mbuymMatDarkIron).addVerticalTorus(mbuymV3(0, eyeCenterY, 0), eyeR, eyeTube, 18, 8, 0)
}

func mbuymAddWaterlineBumper(b *mbuymBuilder, radius, y, tubeR float64, ribCount int) {
	b.slot(mbuymMatRubber).addTorus(mbuymV3(0, y, 0), radius, tubeR, 32, 10)
	for i := 0; i < ribCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(ribCount)
		rx := math.Cos(ang) * (radius + tubeR*0.35)
		rz := math.Sin(ang) * (radius + tubeR*0.35)
		b.slot(mbuymMatDarkIron).addOrientedBox(mbuymV3(rx, y, rz), mbuymV3(tubeR*1.1, tubeR*2.25, tubeR*0.48), ang)
	}
}

func mbuymAddRivetRing(b *mbuymBuilder, mat mbuymMatSlot, radius, y float64, count int, rivetR, phase float64) {
	sm := b.slot(mat)
	for i := 0; i < count; i++ {
		ang := float64(i)*2*math.Pi/float64(count) + phase
		cx, cz := math.Cos(ang)*radius, math.Sin(ang)*radius
		sm.addSphere(mbuymV3(cx, y, cz), rivetR, 6, 4)
	}
}

func mbuymAddDeckHatch(b *mbuymBuilder, offsetX, deckY, hatchR, hatchH float64) {
	center := mbuymV3(offsetX, deckY, 0)
	b.slot(mbuymMatDarkIron).addCylinder(center, hatchR*1.12, hatchH*0.65, 14)
	b.slot(mbuymMatSteel).addCylinder(mbuymV3(offsetX, deckY+hatchH*0.60, 0), hatchR, hatchH*0.45, 14)
	// Four hatch locking dogs.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx := offsetX + math.Cos(ang)*hatchR*1.04
		dz := math.Sin(ang) * hatchR * 1.04
		b.slot(mbuymMatBrass).addOrientedBox(mbuymV3(dx, deckY+hatchH*0.95, dz), mbuymV3(hatchR*0.24, hatchH*0.40, hatchR*0.12), ang)
	}
}

func mbuymAddLiftingShackles(b *mbuymBuilder, ringR, deckY float64, count int, shackleR, phase float64) {
	tubeR := math.Max(0.018, shackleR*0.26)
	for i := 0; i < count; i++ {
		ang := float64(i)*2*math.Pi/float64(count) + phase
		cx, cz := math.Cos(ang)*ringR, math.Sin(ang)*ringR
		// Welded pad-eye base lug.
		b.slot(mbuymMatDarkIron).addOrientedBox(mbuymV3(cx, deckY+shackleR*0.35, cz), mbuymV3(shackleR*1.15, shackleR*0.75, tubeR*1.6), ang)
		// Bow shackle loop standing vertically.
		b.slot(mbuymMatSteel).addVerticalTorus(mbuymV3(cx, deckY+shackleR*1.15, cz), shackleR*0.85, tubeR, 14, 7, ang)
		// Shackle pin bolt.
		b.slot(mbuymMatBrass).addOrientedBox(mbuymV3(cx, deckY+shackleR*0.48, cz), mbuymV3(tubeR*1.2, tubeR*1.2, shackleR*1.6), ang)
	}
}

func mbuymAddBrassFogBell(b *mbuymBuilder, topY, bellH, bellR, yaw float64) {
	// Suspension yoke bracket.
	b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(0, topY, 0), bellR*0.26, bellH*0.14, 10)
	b.slot(mbuymMatDarkIron).addStrut(mbuymV3(-bellR*1.35, topY+bellH*0.08, 0), mbuymV3(bellR*1.35, topY+bellH*0.08, 0), bellR*0.08, 6)

	// Classic bronze fog bell revolved profile (top down to flared lip).
	lipY := topY - bellH
	bellProfile := [][2]float64{
		{bellR * 0.24, topY},
		{bellR * 0.44, topY - bellH*0.14},
		{bellR * 0.52, topY - bellH*0.38},
		{bellR * 0.64, topY - bellH*0.66},
		{bellR * 0.88, topY - bellH*0.88},
		{bellR * 1.00, lipY},
		{bellR * 0.88, lipY + bellH*0.04},
	}
	b.slot(mbuymMatBrass).addLathe(bellProfile, 24, false, true)

	// Central interior clapper rod and ball.
	b.slot(mbuymMatDarkIron).addStrut(mbuymV3(0, topY-bellH*0.15, 0), mbuymV3(0, lipY-bellH*0.10, 0), bellR*0.06, 6)
	b.slot(mbuymMatBrass).addSphere(mbuymV3(0, lipY-bellH*0.06, 0), bellR*0.17, 10, 8)

	// Four wave-actuated exterior striker hammers on pivoted arms.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + yaw
		pivotR := bellR * 1.38
		px, pz := math.Cos(ang)*pivotR, math.Sin(ang)*pivotR
		hx, hz := math.Cos(ang)*(bellR*1.08), math.Sin(ang)*(bellR*1.08)
		pPivot := mbuymV3(px, topY-bellH*0.35, pz)
		pHead := mbuymV3(hx, lipY+bellH*0.08, hz)
		b.slot(mbuymMatDarkIron).addStrut(pPivot, pHead, bellR*0.055, 6)
		b.slot(mbuymMatBrass).addSphere(pHead, bellR*0.13, 8, 6)
	}
}

func mbuymAddRadarReflector(b *mbuymBuilder, centerY, size float64) {
	thick := math.Max(0.014, size*0.06)
	sm := b.slot(mbuymMatSteel)
	// Three mutually perpendicular intersecting corner-reflector plates.
	sm.addOrientedBox(mbuymV3(0, centerY, 0), mbuymV3(size*1.8, size*1.5, thick), 0)
	sm.addOrientedBox(mbuymV3(0, centerY, 0), mbuymV3(size*1.8, size*1.5, thick), math.Pi*0.5)
	sm.addOrientedBox(mbuymV3(0, centerY, 0), mbuymV3(size*1.6, thick, size*1.6), math.Pi*0.25)
}

func mbuymAddFresnelLantern(b *mbuymBuilder, baseY, height, radius float64, lit bool) {
	pedH := height * 0.22
	lensH := height * 0.50
	capH := height * 0.22

	// Cast brass/steel lantern pedestal base.
	b.slot(mbuymMatBrass).addCylinder(mbuymV3(0, baseY, 0), radius*1.18, pedH*0.45, 16)
	b.slot(mbuymMatDarkIron).addCylinder(mbuymV3(0, baseY+pedH*0.45, 0), radius*0.95, pedH*0.55, 16)

	lensBot := baseY + pedH
	lensTop := lensBot + lensH

	// Inner glowing beacon emitter core (emissive when lit=true, dark bulb when lit=false).
	coreR := radius * 0.56
	if !lit {
		coreR = radius * 0.44
	}
	b.slot(mbuymMatBeacon).addCylinder(mbuymV3(0, lensBot+lensH*0.08, 0), coreR, lensH*0.84, 16)

	// Ribbed cylindrical Fresnel glass lens housing.
	fresnelProfile := [][2]float64{
		{radius * 0.88, lensBot},
		{radius * 0.96, lensBot + lensH*0.18},
		{radius * 0.88, lensBot + lensH*0.30},
		{radius * 1.00, lensBot + lensH*0.50},
		{radius * 0.88, lensBot + lensH*0.70},
		{radius * 0.96, lensBot + lensH*0.82},
		{radius * 0.88, lensTop},
	}
	b.slot(mbuymMatGlass).addLathe(fresnelProfile, 22, false, false)

	// 4 vertical brass lantern guard bars around the Fresnel lens.
	barR := math.Max(0.012, radius*0.075)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx, bz := math.Cos(ang)*radius*1.08, math.Sin(ang)*radius*1.08
		b.slot(mbuymMatBrass).addStrut(mbuymV3(bx, lensBot, bz), mbuymV3(bx, lensTop, bz), barR, 6)
	}

	// Vented lantern dome cap and anti-bird spikes.
	capProfile := [][2]float64{
		{radius * 1.16, lensTop},
		{radius * 1.12, lensTop + capH*0.35},
		{radius * 0.72, lensTop + capH*0.78},
		{radius * 0.24, lensTop + capH},
	}
	b.slot(mbuymMatBrass).addLathe(capProfile, 18, true, true)

	// Top lightning / bird spike needle.
	spikeH := height * 0.14
	b.slot(mbuymMatSteel).addCone(mbuymV3(0, lensTop+capH, 0), radius*0.09, spikeH, 8)
}

func mbuymAddSolarPanelArray(b *mbuymBuilder, centerY, ringR, panelW, panelH float64, count int) {
	frameThick := math.Max(0.025, panelW*0.06)
	tiltRad := 0.52 // ~30 deg tilt toward sun
	cosT, sinT := math.Cos(tiltRad), math.Sin(tiltRad)

	for i := 0; i < count; i++ {
		ang := float64(i)*2*math.Pi/float64(count) + math.Pi/3.0
		dirX, dirZ := math.Cos(ang), math.Sin(ang)
		tanX, tanZ := -dirZ, dirX

		cx := dirX * ringR
		cz := dirZ * ringR
		center := mbuymV3(cx, centerY, cz)

		// Support strut back to mast center.
		b.slot(mbuymMatDarkIron).addStrut(mbuymV3(dirX*ringR*0.45, centerY-panelH*0.18, dirZ*ringR*0.45), center, frameThick*0.65, 6)

		// Tilted basis: right = tangent, up = tilted along panel slope, normal = outward/upward.
		right := mbuymV3(tanX, 0, tanZ)
		up := mbuymV3(-dirX*sinT, cosT, -dirZ*sinT)
		fwd := mbuymV3(dirX*cosT, sinT, dirZ*cosT)

		// Aluminum panel frame backing.
		b.slot(mbuymMatSteel).addBasisBox(center, right, up, fwd, panelW, panelH, frameThick)
		// Photovoltaic dark blue silicon face slightly proud of frame.
		faceCenter := center.add(fwd.scale(frameThick * 0.52))
		b.slot(mbuymMatSolar).addBasisBox(faceCenter, right, up, fwd, panelW*0.90, panelH*0.88, frameThick*0.24)
	}
}

func mbuymAddWeatherSensors(b *mbuymBuilder, baseY, hullR, mastH, yaw float64) {
	armLen := hullR * 0.44
	armR := math.Max(0.016, hullR*0.016)
	armY := baseY + mastH*0.05

	// Horizontal sensor cross-boom.
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	pLeft := mbuymV3(-dx*armLen, armY, -dz*armLen)
	pRight := mbuymV3(dx*armLen, armY, dz*armLen)
	b.slot(mbuymMatSteel).addStrut(pLeft, pRight, armR, 8)
	b.slot(mbuymMatSteel).addStrut(mbuymV3(0, baseY, 0), mbuymV3(0, armY, 0), armR*1.2, 8)

	// Dual 3-cup spinning anemometers on left and right cross-arm tips.
	cupArm := math.Max(0.09, hullR*0.10)
	cupR := math.Max(0.032, hullR*0.036)
	for _, tip := range []mbuymVec3{pLeft, pRight} {
		stemTop := mbuymV3(tip.x, tip.y+mastH*0.09, tip.z)
		b.slot(mbuymMatSteel).addStrut(tip, stemTop, armR*0.75, 6)
		b.slot(mbuymMatDarkIron).addCylinder(stemTop, cupR*0.7, cupR*0.8, 8)
		for c := 0; c < 3; c++ {
			ca := yaw + float64(c)*2*math.Pi/3.0
			cx, cz := stemTop.x+math.Cos(ca)*cupArm, stemTop.z+math.Sin(ca)*cupArm
			b.slot(mbuymMatSteel).addStrut(stemTop, mbuymV3(cx, stemTop.y, cz), armR*0.45, 6)
			b.slot(mbuymMatTrim).addSphere(mbuymV3(cx, stemTop.y, cz), cupR, 8, 6)
		}
	}

	// Wind direction vane fin on perpendicular boom.
	px, pz := -dz*armLen*0.78, dx*armLen*0.78
	vaneBase := mbuymV3(px, armY, pz)
	b.slot(mbuymMatSteel).addStrut(mbuymV3(0, armY, 0), vaneBase, armR*0.9, 6)
	vaneTop := mbuymV3(px, armY+mastH*0.11, pz)
	b.slot(mbuymMatSteel).addStrut(vaneBase, vaneTop, armR*0.65, 6)
	b.slot(mbuymMatTrim).addOrientedBox(mbuymV3(px+dx*cupArm*0.6, vaneTop.y, pz+dz*cupArm*0.6), mbuymV3(cupArm*1.4, cupR*2.2, armR*0.6), yaw)

	// Louvered Stevenson radiation shield (temperature/humidity sensor) on opposite side.
	shX, shZ := dz*armLen*0.62, -dx*armLen*0.62
	b.slot(mbuymMatSteel).addStrut(mbuymV3(0, armY, 0), mbuymV3(shX, armY, shZ), armR*0.85, 6)
	for plate := 0; plate < 4; plate++ {
		py := armY - mastH*0.02 - float64(plate)*cupR*0.95
		b.slot(mbuymMatTrim).addCylinder(mbuymV3(shX, py, shZ), cupR*2.0, cupR*0.35, 12)
	}

	// Telemetry GPS dome & twin whip antennas.
	b.slot(mbuymMatTrim).addSphere(mbuymV3(shX, armY+cupR*1.1, shZ), cupR*1.4, 10, 8)
	whipBase := mbuymV3(-shX*0.75, baseY, -shZ*0.75)
	whipTop := mbuymV3(-shX*0.75, baseY+mastH*0.42, -shZ*0.75)
	b.slot(mbuymMatDarkIron).addStrut(whipBase, whipTop, armR*0.42, 6)
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mbuymVec3 struct {
	x, y, z float64
}

func mbuymV3(x, y, z float64) mbuymVec3 {
	return mbuymVec3{x: x, y: y, z: z}
}

func (v mbuymVec3) add(o mbuymVec3) mbuymVec3 {
	return mbuymVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mbuymVec3) sub(o mbuymVec3) mbuymVec3 {
	return mbuymVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mbuymVec3) scale(s float64) mbuymVec3 {
	return mbuymVec3{v.x * s, v.y * s, v.z * s}
}

func (v mbuymVec3) cross(o mbuymVec3) mbuymVec3 {
	return mbuymVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mbuymVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mbuymVec3) norm() mbuymVec3 {
	l := v.length()
	if l < 1e-12 {
		return mbuymVec3{0, 1, 0}
	}
	return mbuymVec3{v.x / l, v.y / l, v.z / l}
}

type mbuymSubmesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mbuymSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.FaceOutward(m.pos, m.nrm, m.idx),
	})
}

func (m *mbuymSubmesh) addVertex(p, n mbuymVec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	nn := n.norm()
	m.pos = append(m.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mbuymSubmesh) addTri(a, b, c mbuymVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-12 {
		return
	}
	nn := n.norm()
	i0 := m.addVertex(a, nn, ua, va)
	i1 := m.addVertex(b, nn, ub, vb)
	i2 := m.addVertex(c, nn, uc, vc)
	m.idx = append(m.idx, i0, i1, i2)
}

func (m *mbuymSubmesh) addQuad(a, b, c, d mbuymVec3) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-12 {
		return
	}
	nn := n.norm()
	i0 := m.addVertex(a, nn, 0, 0)
	i1 := m.addVertex(b, nn, 1, 0)
	i2 := m.addVertex(c, nn, 1, 1)
	i3 := m.addVertex(d, nn, 0, 1)
	m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)
}

func (m *mbuymSubmesh) addOrientedBox(center, size mbuymVec3, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := mbuymV3(c, 0, s)
	up := mbuymV3(0, 1, 0)
	fwd := mbuymV3(-s, 0, c)
	m.addBasisBox(center, right, up, fwd, size.x, size.y, size.z)
}

func (m *mbuymSubmesh) addBasisBox(center, right, up, fwd mbuymVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rx := right.scale(hx)
	uy := up.scale(hy)
	fz := fwd.scale(hz)

	p := [8]mbuymVec3{
		center.sub(rx).sub(uy).sub(fz), // 0: ---
		center.add(rx).sub(uy).sub(fz), // 1: +--
		center.add(rx).add(uy).sub(fz), // 2: ++-
		center.sub(rx).add(uy).sub(fz), // 3: -+-
		center.sub(rx).sub(uy).add(fz), // 4: --+
		center.add(rx).sub(uy).add(fz), // 5: +-+
		center.add(rx).add(uy).add(fz), // 6: +++
		center.sub(rx).add(uy).add(fz), // 7: -++
	}
	m.addQuad(p[4], p[5], p[6], p[7]) // +fwd
	m.addQuad(p[1], p[0], p[3], p[2]) // -fwd
	m.addQuad(p[5], p[1], p[2], p[6]) // +right
	m.addQuad(p[0], p[4], p[7], p[3]) // -right
	m.addQuad(p[3], p[7], p[6], p[2]) // +up
	m.addQuad(p[0], p[1], p[5], p[4]) // -up
}

func (m *mbuymSubmesh) addCylinder(base mbuymVec3, radius, height float64, segs int) {
	if radius <= 0 || height <= 0 || segs < 3 {
		return
	}
	m.addStrut(base, mbuymV3(base.x, base.y+height, base.z), radius, segs)
}

func (m *mbuymSubmesh) addCone(base mbuymVec3, radius, height float64, segs int) {
	if radius <= 0 || height <= 0 || segs < 3 {
		return
	}
	apex := mbuymV3(base.x, base.y+height, base.z)
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		p0 := mbuymV3(base.x+math.Cos(a0)*radius, base.y, base.z+math.Sin(a0)*radius)
		p1 := mbuymV3(base.x+math.Cos(a1)*radius, base.y, base.z+math.Sin(a1)*radius)
		m.addTri(p1, p0, apex, float64(i+1)/float64(segs), 0, float64(i)/float64(segs), 0, 0.5, 1)
		m.addTri(base, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
	}
}

func (m *mbuymSubmesh) addStrut(p0, p1 mbuymVec3, radius float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-8 || radius <= 0 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	ref := mbuymV3(0, 1, 0)
	if math.Abs(dir.y) > 0.92 {
		ref = mbuymV3(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := uAxis.scale(math.Cos(a0)).add(vAxis.scale(math.Sin(a0)))
		n1 := uAxis.scale(math.Cos(a1)).add(vAxis.scale(math.Sin(a1)))

		q00 := p0.add(n0.scale(radius))
		q10 := p0.add(n1.scale(radius))
		q11 := p1.add(n1.scale(radius))
		q01 := p1.add(n0.scale(radius))

		i0 := m.addVertex(q00, n0, u0, 0)
		i1 := m.addVertex(q10, n1, u1, 0)
		i2 := m.addVertex(q11, n1, u1, 1)
		i3 := m.addVertex(q01, n0, u0, 1)
		m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)

		m.addTri(p1, q01, q11, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(p0, q10, q00, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
	}
}

func (m *mbuymSubmesh) addLathe(profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Compute per-ring 2D outward normals (dr, dy).
	ringN := make([][2]float64, rings)
	for r := 0; r < rings; r++ {
		var dr, dy float64
		if r == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if r == rings-1 {
			dr = profile[rings-1][0] - profile[rings-2][0]
			dy = profile[rings-1][1] - profile[rings-2][1]
		} else {
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		// Outward normal for ascending profile is (dy, -dr); flip if descending.
		nr, ny := dy, -dr
		if profile[rings-1][1] < profile[0][1] {
			nr, ny = -dy, dr
		}
		l := math.Hypot(nr, ny)
		if l < 1e-9 {
			ringN[r] = [2]float64{1, 0}
		} else {
			ringN[r] = [2]float64{nr / l, ny / l}
		}
	}

	baseIdx := uint32(len(m.pos))
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		rad, y := profile[r][0], profile[r][1]
		v := float64(r) / float64(rings-1)
		nr, ny := ringN[r][0], ringN[r][1]
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mbuymV3(ca*rad, y, sa*rad)
			nrm := mbuymV3(ca*nr, ny, sa*nr)
			m.addVertex(pos, nrm, u, v)
		}
	}

	ascending := profile[rings-1][1] >= profile[0][1]
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			i00 := baseIdx + uint32(r)*stride + uint32(s)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			if ascending {
				m.idx = append(m.idx, i00, i01, i11, i00, i11, i10)
			} else {
				m.idx = append(m.idx, i00, i11, i01, i00, i10, i11)
			}
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		rad, y := profile[0][0], profile[0][1]
		center := mbuymV3(0, y, 0)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * 2 * math.Pi / float64(segs)
			a1 := float64(s+1) * 2 * math.Pi / float64(segs)
			p0 := mbuymV3(math.Cos(a0)*rad, y, math.Sin(a0)*rad)
			p1 := mbuymV3(math.Cos(a1)*rad, y, math.Sin(a1)*rad)
			m.addTri(center, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
	if capTop && profile[rings-1][0] > 1e-6 {
		rad, y := profile[rings-1][0], profile[rings-1][1]
		center := mbuymV3(0, y, 0)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * 2 * math.Pi / float64(segs)
			a1 := float64(s+1) * 2 * math.Pi / float64(segs)
			p0 := mbuymV3(math.Cos(a0)*rad, y, math.Sin(a0)*rad)
			p1 := mbuymV3(math.Cos(a1)*rad, y, math.Sin(a1)*rad)
			m.addTri(center, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

func (m *mbuymSubmesh) addTorus(center mbuymVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	baseIdx := uint32(len(m.pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			pos := mbuymV3(center.x+ct*r, center.y+minorR*sp, center.z+st*r)
			nrm := mbuymV3(ct*cp, sp, st*cp)
			m.addVertex(pos, nrm, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := baseIdx + uint32(i)*stride + uint32(j)
			i10 := i00 + stride
			i01 := i00 + 1
			i11 := i10 + 1
			m.idx = append(m.idx, i00, i01, i11, i00, i11, i10)
		}
	}
}

func (m *mbuymSubmesh) addVerticalTorus(center mbuymVec3, majorR, minorR float64, majorSegs, minorSegs int, yaw float64) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	right := mbuymV3(cy, 0, sy)
	up := mbuymV3(0, 1, 0)
	fwd := mbuymV3(-sy, 0, cy)

	baseIdx := uint32(len(m.pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := right.scale(ct).add(up.scale(st))
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := radDir.scale(cp).add(fwd.scale(sp))
			pos := center.add(radDir.scale(majorR)).add(nrm.scale(minorR))
			m.addVertex(pos, nrm, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := baseIdx + uint32(i)*stride + uint32(j)
			i10 := i00 + stride
			i01 := i00 + 1
			i11 := i10 + 1
			m.idx = append(m.idx, i00, i10, i11, i00, i11, i01)
		}
	}
}

func (m *mbuymSubmesh) addSphere(center mbuymVec3, radius float64, slices, stacks int) {
	if radius <= 0 || slices < 3 || stacks < 2 {
		return
	}
	baseIdx := uint32(len(m.pos))
	stride := uint32(slices + 1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			nrm := mbuymV3(nx, ny, nz)
			pos := center.add(nrm.scale(radius))
			m.addVertex(pos, nrm, u, v)
		}
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			i00 := baseIdx + uint32(st)*stride + uint32(sl)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			if st != 0 {
				m.idx = append(m.idx, i00, i10, i11)
			}
			if st != stacks-1 {
				m.idx = append(m.idx, i00, i11, i01)
			}
		}
	}
}

type mbuymBuilder struct {
	slots [mbuymMatCount]*mbuymSubmesh
	rng   *mbuymRNG
}

func mbuymNewBuilder(seed int64) *mbuymBuilder {
	b := &mbuymBuilder{rng: mbuymNewRNG(seed)}
	for i := mbuymMatSlot(0); i < mbuymMatCount; i++ {
		b.slots[i] = &mbuymSubmesh{}
	}
	return b
}

func (b *mbuymBuilder) slot(s mbuymMatSlot) *mbuymSubmesh {
	return b.slots[s]
}

func (b *mbuymBuilder) ground() {
	minY := math.Inf(1)
	for _, sm := range b.slots {
		for _, p := range sm.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shiftY := float32(-minY)
	for _, sm := range b.slots {
		for i := range sm.pos {
			sm.pos[i].Y += shiftY
		}
	}
}

// ============================================================================
// Deterministic PRNG, Color & IO Helpers
// ============================================================================

type mbuymRNG struct {
	state uint64
}

func mbuymNewRNG(seed int64) *mbuymRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbuymRNG{state: s}
}

func (r *mbuymRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbuymRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mbuymRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbuymSRGBToLinear(float64(r) / 255.0),
		mbuymSRGBToLinear(float64(g) / 255.0),
		mbuymSRGBToLinear(float64(b) / 255.0),
	}
}

func mbuymSRGBToLinear(c float64) float64 {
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

func mbuymIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbuymCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbuymCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbuymCleanZero(v[0]), mbuymCleanZero(v[1]), mbuymCleanZero(v[2])}
}

func mbuymWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbuoymarker-*.tmp")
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
