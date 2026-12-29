package meshj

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
	mjskxDefaultStyle = "sport"
	mjskxDefaultSeed  = int64(1)
	mjskxMinWidth     = 0.6
	mjskxMaxWidth     = 3.0
	mjskxMinDepth     = 1.6
	mjskxMaxDepth     = 6.0
	mjskxMinHeight    = 0.6
	mjskxMaxHeight    = 2.8
	mjskxMinSteer     = -25.0
	mjskxMaxSteer     = 25.0
)

type mjskxOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steer  float64
	Lit    bool
	Seed   int64
}

type mjskxReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Steer     float64    `json:"steer"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mjskxResult struct {
	clikit.Result
	mjskxReport
}

// mjskxPresets are the -style values of gen mesh jetski that build the watercraft kiln gen mesh jetskiboat built before it was merged into jetski, each naming the jetskiboat style it builds.
var mjskxPresets = map[string]string{
	"sport":       "sport",
	"coast-guard": "rescue",
	"wave-runner": "touring",
}

// mjskxPresetNames lists mjskxPresets in help order.
var mjskxPresetNames = []string{"sport", "coast-guard", "wave-runner"}

// mjskxOnly are the flags that only the jetskiboat presets read.
var mjskxOnly = []string{"lit"}

// mjskxFlags are the jetskiboat presets' own flags.
type mjskxFlags struct {
	lit bool
}

func (f *mjskxFlags) define(fs *flag.FlagSet) {
	fs.BoolVar(&f.lit, "lit", true, "with "+strings.Join(mjskxPresetNames, ", ")+", illuminate navigation lights, dash display, and rescue strobe beacon")
}

// mjskxArgs are the jetski flags the jetskiboat presets read.
type mjskxArgs struct {
	preset                       string
	width, length, height, steer float64
	seed                         int64
	out                          string
	asJSON                       bool
	own                          mjskxFlags
}

// mjskxRun builds a jetskiboat preset with its own builder: -length is its hull length and -steer-angle its -steer, and -width, -height and -seed keep their names, each taking jetskiboat's default when unset and its range when set.
func mjskxRun(a *clikit.IO, set map[string]bool, v mjskxArgs) error {
	for _, name := range []string{"sponsons", "segments", "hull-color", "deck-color", "accent-color", "seat-color", "trim-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	pickFloat := func(name string, flagValue float64) float64 {
		if set[name] {
			return flagValue
		}
		return 0
	}
	width := pickFloat("width", v.width)
	depth := pickFloat("length", v.length)
	height := pickFloat("height", v.height)
	steer := pickFloat("steer-angle", v.steer)
	seed := mjskxDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	if !mjskxIsFinite(width) || (width != 0 && (width < mjskxMinWidth || width > mjskxMaxWidth)) {
		return clikit.Usagef("-width must be 0 or in [%v, %v] with -style %s, got %v", mjskxMinWidth, mjskxMaxWidth, v.preset, width)
	}
	if !mjskxIsFinite(depth) || (depth != 0 && (depth < mjskxMinDepth || depth > mjskxMaxDepth)) {
		return clikit.Usagef("-length must be 0 or in [%v, %v] with -style %s, got %v", mjskxMinDepth, mjskxMaxDepth, v.preset, depth)
	}
	if !mjskxIsFinite(height) || (height != 0 && (height < mjskxMinHeight || height > mjskxMaxHeight)) {
		return clikit.Usagef("-height must be 0 or in [%v, %v] with -style %s, got %v", mjskxMinHeight, mjskxMaxHeight, v.preset, height)
	}
	if !mjskxIsFinite(steer) || steer < mjskxMinSteer || steer > mjskxMaxSteer {
		return clikit.Usagef("-steer-angle must be in [%v, %v] with -style %s, got %v", mjskxMinSteer, mjskxMaxSteer, v.preset, steer)
	}

	opts := mjskxOptions{
		Style:  mjskxPresets[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Steer:  steer,
		Lit:    v.own.lit,
		Seed:   seed,
	}

	rep, err := mjskxWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mjskxResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshjetski"},
		mjskxReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, steer=%.1fdeg, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Width, rep.Depth, rep.Height, rep.Steer, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mjskxValidStyle(style string) bool {
	switch style {
	case "sport", "rescue", "touring":
		return true
	default:
		return false
	}
}

func mjskxDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "rescue":
		return 1.28, 3.45, 1.45
	case "touring":
		return 1.34, 3.55, 1.38
	default: // sport
		return 1.18, 3.10, 1.08
	}
}

func mjskxNormalizeOptions(opts mjskxOptions) (mjskxOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mjskxDefaultStyle
	}
	if !mjskxValidStyle(opts.Style) {
		return mjskxOptions{}, fmt.Errorf("gen mesh jetskiboat: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mjskxDefaultDims(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if !mjskxIsFinite(opts.Width) || opts.Width < mjskxMinWidth || opts.Width > mjskxMaxWidth {
		return mjskxOptions{}, fmt.Errorf("gen mesh jetskiboat: width must be in [%v, %v], got %v", mjskxMinWidth, mjskxMaxWidth, opts.Width)
	}
	if !mjskxIsFinite(opts.Depth) || opts.Depth < mjskxMinDepth || opts.Depth > mjskxMaxDepth {
		return mjskxOptions{}, fmt.Errorf("gen mesh jetskiboat: depth must be in [%v, %v], got %v", mjskxMinDepth, mjskxMaxDepth, opts.Depth)
	}
	if !mjskxIsFinite(opts.Height) || opts.Height < mjskxMinHeight || opts.Height > mjskxMaxHeight {
		return mjskxOptions{}, fmt.Errorf("gen mesh jetskiboat: height must be in [%v, %v], got %v", mjskxMinHeight, mjskxMaxHeight, opts.Height)
	}
	if !mjskxIsFinite(opts.Steer) || opts.Steer < mjskxMinSteer || opts.Steer > mjskxMaxSteer {
		return mjskxOptions{}, fmt.Errorf("gen mesh jetskiboat: steer must be in [%v, %v], got %v", mjskxMinSteer, mjskxMaxSteer, opts.Steer)
	}
	return opts, nil
}

// ---------------------------------------------------------------------------
// Geometry buffers & PBR materials
// ---------------------------------------------------------------------------

type mjskxVec3 struct {
	x, y, z float64
}

type mjskxSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mjskxNewSubmesh(mat scenemodel.Material) *mjskxSubmesh {
	return &mjskxSubmesh{material: mat}
}

type mjskxMaterials struct {
	hullUpper *mjskxSubmesh
	hullLower *mjskxSubmesh
	accent    *mjskxSubmesh
	rubber    *mjskxSubmesh
	deckMat   *mjskxSubmesh
	seat      *mjskxSubmesh
	metal     *mjskxSubmesh
	glass     *mjskxSubmesh
	navLight  *mjskxSubmesh
	beacon    *mjskxSubmesh
}

func (m mjskxMaterials) list() []*mjskxSubmesh {
	return []*mjskxSubmesh{
		m.hullUpper,
		m.hullLower,
		m.accent,
		m.rubber,
		m.deckMat,
		m.seat,
		m.metal,
		m.glass,
		m.navLight,
		m.beacon,
	}
}

func mjskxNewMaterials(cfg mjskxOptions) mjskxMaterials {
	hullUpperRGB := mjskxHexLinear(0xD6, 0x28, 0x28)
	hullLowerRGB := mjskxHexLinear(0x1C, 0x20, 0x26)
	accentRGB := mjskxHexLinear(0xF5, 0xC4, 0x00)
	rubberRGB := mjskxHexLinear(0x19, 0x1B, 0x1E)
	deckMatRGB := mjskxHexLinear(0x2B, 0x30, 0x38)
	seatRGB := mjskxHexLinear(0x20, 0x23, 0x29)
	metalRGB := mjskxHexLinear(0xB8, 0xC2, 0xCC)
	glassRGB := mjskxHexLinear(0x14, 0x22, 0x2E)

	navBase := mjskxHexLinear(0xE8, 0xF6, 0xFF)
	navStrength := float32(2.8)
	beaconBase := mjskxHexLinear(0xFF, 0x38, 0x24)
	beaconStrength := float32(2.6)

	switch cfg.Style {
	case "rescue":
		// High-visibility coast-guard orange and white livery with amber strobe beacon.
		hullUpperRGB = mjskxHexLinear(0xF2, 0xF4, 0xF7)
		hullLowerRGB = mjskxHexLinear(0xE8, 0x4E, 0x10)
		accentRGB = mjskxHexLinear(0xFF, 0x5C, 0x12)
		deckMatRGB = mjskxHexLinear(0x28, 0x2D, 0x34)
		seatRGB = mjskxHexLinear(0x1E, 0x26, 0x33)
		metalRGB = mjskxHexLinear(0xC8, 0xD0, 0xD8)
		glassRGB = mjskxHexLinear(0x1A, 0x2B, 0x38)
		beaconBase = mjskxHexLinear(0xFF, 0xA8, 0x12)
		beaconStrength = 3.6
	case "touring":
		// Marine navy & pearl touring cruiser with teal accent and warm espresso saddle.
		hullUpperRGB = mjskxHexLinear(0x1B, 0x3B, 0x5F)
		hullLowerRGB = mjskxHexLinear(0xEA, 0xEE, 0xF2)
		accentRGB = mjskxHexLinear(0x2A, 0x9D, 0x8F)
		deckMatRGB = mjskxHexLinear(0x5A, 0x4B, 0x3B)
		seatRGB = mjskxHexLinear(0x4A, 0x34, 0x26)
		metalRGB = mjskxHexLinear(0xC4, 0xCC, 0xD4)
		glassRGB = mjskxHexLinear(0x1C, 0x30, 0x40)
		beaconBase = mjskxHexLinear(0xFF, 0x4A, 0x2E)
		beaconStrength = 2.2
	}

	var navEmissive, beaconEmissive math3d.Vec3
	navColor := navBase
	beaconColor := beaconBase
	if cfg.Lit {
		navEmissive = math3d.Vec3{
			X: float32(navBase[0]) * navStrength,
			Y: float32(navBase[1]) * navStrength,
			Z: float32(navBase[2]) * navStrength,
		}
		beaconEmissive = math3d.Vec3{
			X: float32(beaconBase[0]) * beaconStrength,
			Y: float32(beaconBase[1]) * beaconStrength,
			Z: float32(beaconBase[2]) * beaconStrength,
		}
	} else {
		navColor = mjskxHexLinear(0x70, 0x7A, 0x82)
		beaconColor = mjskxHexLinear(0x7A, 0x56, 0x44)
	}

	return mjskxMaterials{
		hullUpper: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_hull_upper",
			BaseColor: mjskxVec4Color(hullUpperRGB),
			Roughness: 0.22,
			Metallic:  0.08,
		}),
		hullLower: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_hull_lower",
			BaseColor: mjskxVec4Color(hullLowerRGB),
			Roughness: 0.28,
			Metallic:  0.04,
		}),
		accent: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_accent",
			BaseColor: mjskxVec4Color(accentRGB),
			Roughness: 0.26,
			Metallic:  0.14,
		}),
		rubber: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_rubber",
			BaseColor: mjskxVec4Color(rubberRGB),
			Roughness: 0.88,
			Metallic:  0.0,
		}),
		deckMat: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_deck_mat",
			BaseColor: mjskxVec4Color(deckMatRGB),
			Roughness: 0.92,
			Metallic:  0.0,
		}),
		seat: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_seat",
			BaseColor: mjskxVec4Color(seatRGB),
			Roughness: 0.56,
			Metallic:  0.0,
		}),
		metal: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_metal",
			BaseColor: mjskxVec4Color(metalRGB),
			Roughness: 0.28,
			Metallic:  0.88,
		}),
		glass: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_glass",
			BaseColor: mjskxVec4Color(glassRGB),
			Roughness: 0.08,
			Metallic:  0.15,
		}),
		navLight: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_nav_light",
			BaseColor: mjskxVec4Color(navColor),
			Roughness: 0.16,
			Metallic:  0.0,
			Emissive:  navEmissive,
		}),
		beacon: mjskxNewSubmesh(scenemodel.Material{
			Name:      "jetskiboat_beacon",
			BaseColor: mjskxVec4Color(beaconColor),
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive:  beaconEmissive,
		}),
	}
}

// ---------------------------------------------------------------------------
// Top-level build & GLB export
// ---------------------------------------------------------------------------

func mjskxBuild(opts mjskxOptions) (*scenemodel.Built, mjskxReport, error) {
	cfg, err := mjskxNormalizeOptions(opts)
	if err != nil {
		return nil, mjskxReport{}, err
	}

	rng := mjskxNewRNG(cfg.Seed)
	mats := mjskxNewMaterials(cfg)

	mjskxBuildWatercraft(cfg, rng, mats)

	submeshes := mats.list()

	// Measure raw canonical bounds before fitting to requested width/depth/height.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[0], 1) {
		return nil, mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: style %q produced no geometry", cfg.Style)
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-4)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-4)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-4)
	midX := 0.5 * (rawMin[0] + rawMax[0])
	midZ := 0.5 * (rawMin[2] + rawMax[2])
	sx := cfg.Width / rawW
	sy := cfg.Height / rawH
	sz := cfg.Depth / rawD
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	// Fit to exact requested beam/length/height, center on X/Z, and ground cleanly on Y=0.
	for _, sm := range submeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32((float64(sm.positions[i].X) - midX) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - rawMin[1]) * sy)
			sm.positions[i].Z = float32((float64(sm.positions[i].Z) - midZ) * sz)

			nx, ny, nz := mjskxNormalize3(
				float64(sm.normals[i].X)*invSX,
				float64(sm.normals[i].Y)*invSY,
				float64(sm.normals[i].Z)*invSZ,
			)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sm.indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: style %q produced no renderable submeshes", cfg.Style)
	}

	nodeName := "jetskiboat_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: build scene graph: %w", err)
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

	rep := mjskxReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Steer:     cfg.Steer,
		Lit:       cfg.Lit,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mjskxCleanVec3(bMin),
		BoundsMax: mjskxCleanVec3(bMax),
	}
	return built, rep, nil
}

func mjskxWriteGLB(outPath string, opts mjskxOptions) (mjskxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mjskxReport{}, errors.New("gen mesh jetskiboat: output path is required")
	}

	built, rep, err := mjskxBuild(opts)
	if err != nil {
		return mjskxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: mkdir: %w", err)
	}
	if err := mjskxWriteFileAtomic(outPath, glbBytes); err != nil {
		return mjskxReport{}, fmt.Errorf("gen mesh jetskiboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Personal Watercraft Procedural Builder (Bow +Z, Stern -Z, Up +Y)
// ---------------------------------------------------------------------------

type mjskxProfileSpec struct {
	halfLen     float64
	halfBeam    float64
	hullH       float64
	keelDrop    float64
	bowRise     float64
	seatLen     float64
	seatStartZ  float64
	seatW       float64
	cowlPeakY   float64
	cowlPeakZ   float64
	steerPivotZ float64
	steerPivotY float64
}

func mjskxProfileForStyle(style string) mjskxProfileSpec {
	switch style {
	case "rescue":
		return mjskxProfileSpec{
			halfLen:     1.68,
			halfBeam:    0.62,
			hullH:       0.48,
			keelDrop:    0.04,
			bowRise:     0.22,
			seatLen:     1.22,
			seatStartZ:  -0.88,
			seatW:       0.42,
			cowlPeakY:   0.82,
			cowlPeakZ:   0.46,
			steerPivotZ: 0.30,
			steerPivotY: 0.80,
		}
	case "touring":
		return mjskxProfileSpec{
			halfLen:     1.74,
			halfBeam:    0.66,
			hullH:       0.52,
			keelDrop:    0.03,
			bowRise:     0.24,
			seatLen:     1.42,
			seatStartZ:  -0.98,
			seatW:       0.46,
			cowlPeakY:   0.88,
			cowlPeakZ:   0.52,
			steerPivotZ: 0.36,
			steerPivotY: 0.84,
		}
	default: // sport
		return mjskxProfileSpec{
			halfLen:     1.54,
			halfBeam:    0.58,
			hullH:       0.44,
			keelDrop:    0.05,
			bowRise:     0.20,
			seatLen:     1.04,
			seatStartZ:  -0.78,
			seatW:       0.38,
			cowlPeakY:   0.78,
			cowlPeakZ:   0.42,
			steerPivotZ: 0.26,
			steerPivotY: 0.76,
		}
	}
}

func mjskxBuildWatercraft(cfg mjskxOptions, rng *mjskxRNG, m mjskxMaterials) {
	p := mjskxProfileForStyle(cfg.Style)
	steerRad := cfg.Steer * math.Pi / 180.0

	// Subtle seed-driven micro-variations for trim and accessories.
	sponsonJitter := (rng.Float64() - 0.5) * 0.04
	cleatOffset := (rng.Float64() - 0.5) * 0.06
	lanyardSway := (rng.Float64() - 0.5) * 0.05

	// 1. V-shaped stepped planing lower hull & upper gunwale deck shell.
	mjskxBuildHullAndRubRail(cfg, p, m)

	// 2. Hydrodynamic side sponsons mounted along aft hull chines.
	mjskxBuildSponsons(cfg, p, sponsonJitter, m)

	// 3. Recessed footwells, non-slip EVA deck traction mats, and side bolster pads.
	mjskxBuildFootwellsAndDeckMats(cfg, p, m)

	// 4. Sculpted wind-deflector cowling, front hood hatch, and instrument cluster.
	mjskxBuildCowlingAndDash(cfg, p, cleatOffset, m)

	// 5. Contoured saddle seat with thigh cutouts and passenger grab strap.
	mjskxBuildSaddleSeat(cfg, p, m)

	// 6. Steering column, padded handlebars, rubber grips, throttle lever, and kill-switch lanyard.
	mjskxBuildSteeringAssembly(cfg, p, steerRad, lanyardSway, m)

	// 7. Rear jet-pump tunnel, steerable venturi nozzle, reverse bucket, ride plate, and boarding step.
	mjskxBuildJetPumpAndStern(cfg, p, steerRad, m)

	// 8. Style-specific hero packages.
	switch cfg.Style {
	case "sport":
		mjskxBuildSportPackage(p, rng, m)
	case "rescue":
		mjskxBuildRescuePackage(p, rng, m)
	case "touring":
		mjskxBuildTouringPackage(p, rng, m)
	}
}

// mjskxHullBeam returns the normalized half-beam profile [0..1] along t in [0 (stern)..1 (bow)].
func mjskxHullBeam(t float64, style string) float64 {
	if t <= 0 {
		return 0.78
	}
	if t >= 1 {
		return 0.03
	}
	if t < 0.35 {
		// Aft planing section widens gently from transom to midship beam.
		u := t / 0.35
		return 0.78 + 0.22*math.Sin(u*math.Pi*0.5)
	}
	if t < 0.62 {
		// Full midship beam.
		return 1.0
	}
	// Tapered hydrodynamic bow.
	u := (t - 0.62) / 0.38
	power := 1.45
	if style == "sport" {
		power = 1.25
	} else if style == "touring" {
		power = 1.65
	}
	return 0.03 + 0.97*math.Pow(1.0-u, power)
}

// mjskxBuildHullAndRubRail lofts the V-shaped stepped planing lower hull, upper
// hull deck apron, side livery stripes, and wraparound rubber rub-rail bumper.
func mjskxBuildHullAndRubRail(cfg mjskxOptions, p mjskxProfileSpec, m mjskxMaterials) {
	const stations = 18
	lowerRings := make([][]mjskxVec3, 0, stations)
	upperRings := make([][]mjskxVec3, 0, stations)
	rubLeft := make([]mjskxVec3, 0, stations)
	rubRight := make([]mjskxVec3, 0, stations)

	for i := 0; i < stations; i++ {
		t := float64(i) / float64(stations-1) // 0 = stern (-Z), 1 = bow (+Z)
		z := -p.halfLen + t*(2.0*p.halfLen)
		bw := p.halfBeam * mjskxHullBeam(t, cfg.Style)

		// Stepped planing hull: subtle hydrodynamic step drop around t = 0.42.
		stepDrop := 0.0
		if t > 0.42 && t < 0.78 {
			stepDrop = 0.025 * math.Sin(((t-0.42)/0.36)*math.Pi)
		}

		// Keel rises smoothly toward the bow.
		bowCurve := math.Pow(math.Max(0, (t-0.55)/0.45), 1.85)
		keelY := 0.02 + stepDrop + p.bowRise*bowCurve
		chineY := keelY + 0.13 + 0.06*(1.0-t)
		sheerY := p.hullH + 0.09*bowCurve
		if t < 0.12 {
			// Slight stern tumblehome drop for boarding deck.
			sheerY -= 0.05 * (1.0 - t/0.12)
		}

		// Lower V-hull cross-section (CCW viewed from +Z):
		// keel -> right strake -> right chine -> right sheer -> left sheer -> left chine -> left strake
		strakeX := bw * 0.56
		strakeY := keelY + (chineY-keelY)*0.52
		chineX := bw * 0.92
		sheerX := bw

		lowerRings = append(lowerRings, []mjskxVec3{
			{0, keelY, z},
			{strakeX, strakeY, z},
			{chineX, chineY, z},
			{sheerX, sheerY, z},
			{-sheerX, sheerY, z},
			{-chineX, chineY, z},
			{-strakeX, strakeY, z},
		})

		// Upper deck gunwale cap bridging sheer to inner deck shelf.
		deckCrownY := sheerY + 0.06 + 0.05*math.Sin(t*math.Pi)
		if t > 0.65 {
			deckCrownY += 0.06 * ((t - 0.65) / 0.35)
		}
		innerX := bw * 0.76
		upperRings = append(upperRings, []mjskxVec3{
			{sheerX, sheerY - 0.01, z},
			{bw * 0.96, sheerY + 0.04, z},
			{innerX, deckCrownY, z},
			{-innerX, deckCrownY, z},
			{-bw * 0.96, sheerY + 0.04, z},
			{-sheerX, sheerY - 0.01, z},
		})

		rubRight = append(rubRight, mjskxVec3{sheerX + 0.015, sheerY + 0.005, z})
		rubLeft = append(rubLeft, mjskxVec3{-(sheerX + 0.015), sheerY + 0.005, z})
	}

	mjskxAddLoft(m.hullLower, lowerRings, true, true)
	mjskxAddLoft(m.hullUpper, upperRings, true, true)

	// Planing strake ribs along the lower V-hull bottom.
	for _, side := range []float64{-1, 1} {
		strakePath := make([]mjskxVec3, 0, 10)
		for i := 0; i < 10; i++ {
			t := 0.06 + float64(i)/9.0*0.68
			z := -p.halfLen + t*(2.0*p.halfLen)
			bw := p.halfBeam * mjskxHullBeam(t, cfg.Style)
			bowCurve := math.Pow(math.Max(0, (t-0.55)/0.45), 1.85)
			keelY := 0.02 + p.bowRise*bowCurve
			chineY := keelY + 0.13 + 0.06*(1.0-t)
			strakePath = append(strakePath, mjskxVec3{
				x: side * bw * 0.56,
				y: keelY + (chineY-keelY)*0.48,
				z: z,
			})
		}
		mjskxAddTubePath(m.hullLower, strakePath, 0.022, 6, true)
	}

	// Wraparound rubber rub-rail bumper along port, bow nose, and starboard.
	rubFull := make([]mjskxVec3, 0, len(rubLeft)+len(rubRight)+1)
	rubFull = append(rubFull, rubLeft...)
	bowTip := mjskxVec3{0, p.hullH + 0.09 + 0.005, p.halfLen + 0.03}
	rubFull = append(rubFull, bowTip)
	for i := len(rubRight) - 1; i >= 0; i-- {
		rubFull = append(rubFull, rubRight[i])
	}
	mjskxAddTubePath(m.rubber, rubFull, 0.036, 8, true)

	// Molded rubber bow nose bumper cap and stainless bow tow eye.
	mjskxAddBox(m.rubber, 0, p.hullH+0.07, p.halfLen-0.01, 0.14, 0.10, 0.12)
	mjskxAddCylinder(m.metal,
		mjskxVec3{0, p.hullH - 0.05, p.halfLen - 0.07},
		mjskxVec3{0, p.hullH - 0.05, p.halfLen + 0.02},
		0.024, 0.024, 10, true)

	// Side accent livery flash panels along port and starboard hull shoulders.
	for _, side := range []float64{-1, 1} {
		stripePath := make([]mjskxVec3, 0, 8)
		for i := 0; i < 8; i++ {
			t := 0.16 + float64(i)/7.0*0.66
			z := -p.halfLen + t*(2.0*p.halfLen)
			bw := p.halfBeam * mjskxHullBeam(t, cfg.Style)
			bowCurve := math.Pow(math.Max(0, (t-0.55)/0.45), 1.85)
			y := p.hullH + 0.09*bowCurve - 0.07 + 0.03*math.Sin(float64(i)*0.55)
			stripePath = append(stripePath, mjskxVec3{side * (bw - 0.005), y, z})
		}
		mjskxAddTubePath(m.accent, stripePath, 0.028, 6, true)
	}
}

// mjskxBuildSponsons adds left and right stabilizing hydrodynamic fins on the aft hull chines.
func mjskxBuildSponsons(cfg mjskxOptions, p mjskxProfileSpec, jitter float64, m mjskxMaterials) {
	sponsonLen := 0.66 + jitter
	if cfg.Style == "sport" {
		sponsonLen += 0.10
	}
	zCenter := -p.halfLen + 0.56
	for _, side := range []float64{-1, 1} {
		xBase := side * (p.halfBeam*0.87 + 0.02)
		yBase := 0.24
		// Main sponson blade.
		mjskxAddRotatedBox(m.rubber, xBase, yBase, zCenter, 0.055, 0.095, sponsonLen, 0, 0.05, side*0.18)
		// Anodized accent backing plate and mounting bolts.
		mjskxAddRotatedBox(m.accent, xBase-side*0.02, yBase+0.02, zCenter, 0.025, 0.06, sponsonLen*0.82, 0, 0.05, side*0.18)
		for _, dz := range []float64{-sponsonLen * 0.32, 0, sponsonLen * 0.32} {
			mjskxAddCylinder(m.metal,
				mjskxVec3{xBase - side*0.01, yBase, zCenter + dz},
				mjskxVec3{xBase + side*0.035, yBase, zCenter + dz},
				0.012, 0.012, 8, true)
		}
	}
}

// mjskxBuildFootwellsAndDeckMats builds recessed footwell channels, non-slip EVA
// traction mats with transverse grip ribs, and rear swim platform pads.
func mjskxBuildFootwellsAndDeckMats(cfg mjskxOptions, p mjskxProfileSpec, m mjskxMaterials) {
	wellZ0 := -p.halfLen + 0.42
	wellZ1 := p.steerPivotZ + 0.12
	wellLen := wellZ1 - wellZ0
	wellMidZ := 0.5 * (wellZ0 + wellZ1)
	wellY := p.hullH + 0.03

	for _, side := range []float64{-1, 1} {
		wellX := side * (p.seatW*0.5 + 0.14)
		// Footwell floor tray.
		mjskxAddBox(m.deckMat, wellX, wellY, wellMidZ, 0.22, 0.03, wellLen)
		// Outer gunwale bolster rail framing the footwell.
		mjskxAddBox(m.hullUpper, side*(p.halfBeam*0.82), wellY+0.09, wellMidZ, 0.08, 0.15, wellLen*0.96)
		// Non-slip transverse traction ribs.
		const ribs = 9
		for i := 0; i < ribs; i++ {
			rz := wellZ0 + 0.08 + float64(i)/float64(ribs-1)*(wellLen-0.16)
			mjskxAddBox(m.rubber, wellX, wellY+0.019, rz, 0.18, 0.012, 0.022)
		}
		// Angled toe-kick rest at the front of each footwell.
		mjskxAddRotatedBox(m.deckMat, wellX, wellY+0.07, wellZ1+0.05, 0.20, 0.028, 0.18, 0, -0.58, 0)
	}

	// Rear swim platform deck mat across the stern.
	sternMatZ := -p.halfLen + 0.24
	mjskxAddBox(m.deckMat, 0, p.hullH+0.015, sternMatZ, p.halfBeam*1.38, 0.028, 0.36)
	for i := -3; i <= 3; i++ {
		rx := float64(i) * (p.halfBeam * 0.18)
		mjskxAddBox(m.rubber, rx, p.hullH+0.032, sternMatZ, 0.025, 0.010, 0.30)
	}
}

// mjskxBuildCowlingAndDash builds the forward sculpted hood, front storage hatch,
// air intake louvers, wind deflector cowling, bow navigation lights, and dash display.
func mjskxBuildCowlingAndDash(cfg mjskxOptions, p mjskxProfileSpec, cleatOffset float64, m mjskxMaterials) {
	// Lofted front cowling hood from steering console forward to bow nose.
	cowlStations := 10
	cowlRings := make([][]mjskxVec3, 0, cowlStations)
	zStart := p.steerPivotZ - 0.02
	zEnd := p.halfLen - 0.12
	for i := 0; i < cowlStations; i++ {
		u := float64(i) / float64(cowlStations-1) // 0 = helm, 1 = bow tip
		z := zStart + u*(zEnd-zStart)
		tHull := (z + p.halfLen) / (2.0 * p.halfLen)
		bw := p.halfBeam * mjskxHullBeam(tHull, cfg.Style) * (0.76 - 0.14*u)
		baseY := p.hullH + 0.04 + 0.06*u
		peakY := p.cowlPeakY - (p.cowlPeakY-(baseY+0.06))*math.Pow(u, 1.35)
		if u < 0.28 {
			// Gentle crest over instrument nacelle.
			peakY += 0.04 * math.Sin((u/0.28)*math.Pi)
		}
		shoulderY := baseY + (peakY-baseY)*0.68

		cowlRings = append(cowlRings, []mjskxVec3{
			{bw, baseY, z},
			{bw * 0.72, shoulderY, z},
			{bw * 0.24, peakY, z},
			{-bw * 0.24, peakY, z},
			{-bw * 0.72, shoulderY, z},
			{-bw, baseY, z},
		})
	}
	mjskxAddLoft(m.hullUpper, cowlRings, true, true)

	// Sculpted forward storage hatch lid and latch accent.
	hatchZ := zStart + (zEnd-zStart)*0.48
	hatchY := p.hullH + 0.25
	mjskxAddRotatedBox(m.accent, 0, hatchY, hatchZ, p.halfBeam*0.64, 0.038, (zEnd-zStart)*0.42, 0, 0.24, 0)
	mjskxAddBox(m.rubber, 0, hatchY+0.03, hatchZ-(zEnd-zStart)*0.19, 0.10, 0.024, 0.04)

	// Side air intake vent grilles on the cowling cheeks.
	for _, side := range []float64{-1, 1} {
		for v := 0; v < 3; v++ {
			vz := p.cowlPeakZ + 0.10 + float64(v)*0.09
			vy := p.hullH + 0.18 - float64(v)*0.02
			mjskxAddRotatedBox(m.rubber, side*(p.halfBeam*0.58), vy, vz, 0.03, 0.035, 0.065, side*0.25, 0.15, 0)
		}
	}

	// Instrument cluster binnacle & digital LCD screen facing the rider (-Z).
	dashZ := p.steerPivotZ + 0.14
	dashY := p.cowlPeakY - 0.01
	mjskxAddRotatedBox(m.rubber, 0, dashY, dashZ, 0.34, 0.13, 0.12, 0, -0.45, 0)
	mjskxAddRotatedBox(m.glass, 0, dashY+0.005, dashZ-0.056, 0.26, 0.085, 0.02, 0, -0.45, 0)
	// Illuminated dash telemetry bar.
	mjskxAddRotatedBox(m.navLight, 0, dashY+0.006, dashZ-0.066, 0.20, 0.035, 0.01, 0, -0.45, 0)

	// Low aerodynamic wind deflector lip ahead of dash (sport/rescue base; touring adds tall windscreen).
	if cfg.Style != "touring" {
		mjskxAddRotatedBox(m.glass, 0, dashY+0.09, dashZ+0.07, 0.36, 0.12, 0.022, 0, -0.62, 0)
	}

	// Bow navigation lamps / docking headlights embedded in cowling shoulders.
	for _, side := range []float64{-1, 1} {
		lx := side * (p.halfBeam * 0.42)
		ly := p.hullH + 0.18
		lz := zEnd - 0.16
		mjskxAddRotatedBox(m.rubber, lx, ly, lz, 0.09, 0.05, 0.10, side*0.32, 0.15, 0)
		mjskxAddRotatedBox(m.navLight, lx+side*0.01, ly, lz+0.04, 0.065, 0.032, 0.03, side*0.32, 0.15, 0)
	}

	// Stainless mooring cleats on bow shoulders (slightly shifted by seed).
	for _, side := range []float64{-1, 1} {
		cx := side * (p.halfBeam * 0.72)
		cz := p.cowlPeakZ + 0.34 + cleatOffset
		cy := p.hullH + 0.11
		mjskxAddBox(m.metal, cx, cy, cz, 0.03, 0.025, 0.11)
		mjskxAddCylinder(m.metal, mjskxVec3{cx, cy - 0.02, cz - 0.025}, mjskxVec3{cx, cy + 0.01, cz - 0.025}, 0.01, 0.01, 6, true)
		mjskxAddCylinder(m.metal, mjskxVec3{cx, cy - 0.02, cz + 0.025}, mjskxVec3{cx, cy + 0.01, cz + 0.025}, 0.01, 0.01, 6, true)
	}
}

// mjskxBuildSaddleSeat lofts a multi-tier contoured rider/passenger saddle seat
// over the central engine console with side knee bolsters and a grab strap.
func mjskxBuildSaddleSeat(cfg mjskxOptions, p mjskxProfileSpec, m mjskxMaterials) {
	// Central engine compartment pedestal under the seat.
	pedMidZ := p.seatStartZ + p.seatLen*0.5
	mjskxAddBox(m.hullUpper, 0, p.hullH+0.13, pedMidZ, p.seatW*0.92, 0.24, p.seatLen*0.96)

	// Lofted contoured saddle cushion with lumbar step(s).
	const segs = 12
	seatRings := make([][]mjskxVec3, 0, segs)
	for i := 0; i < segs; i++ {
		u := float64(i) / float64(segs-1) // 0 = rear passenger end, 1 = front knee-grip nose
		z := p.seatStartZ + u*p.seatLen

		// Narrower at the front thigh cutout, wider at the rider/passenger cushions.
		wFactor := 0.88 - 0.28*math.Pow(u, 1.6)
		if u < 0.12 {
			wFactor *= 0.86 + 0.14*(u/0.12)
		}
		hw := p.seatW * 0.5 * wFactor

		baseY := p.hullH + 0.22
		topY := p.hullH + 0.36
		// Contoured bolster humps: rider bucket around u=0.55..0.85, raised passenger tier aft.
		if cfg.Style == "touring" {
			// 3-seater tiered cruiser saddle.
			if u < 0.35 {
				topY += 0.08
			} else if u < 0.65 {
				topY += 0.04
			}
		} else if u < 0.42 {
			topY += 0.055 * (1.0 - u/0.42)
		}
		if u > 0.85 {
			// Upswept nose meeting the steering console.
			topY += 0.05 * ((u - 0.85) / 0.15)
		}

		seatRings = append(seatRings, []mjskxVec3{
			{hw, baseY, z},
			{hw * 0.94, topY - 0.035, z},
			{hw * 0.52, topY, z},
			{-hw * 0.52, topY, z},
			{-hw * 0.94, topY - 0.035, z},
			{-hw, baseY, z},
		})
	}
	mjskxAddLoft(m.seat, seatRings, true, true)

	// Accent piping stripe along seat flanks and passenger grab strap across mid-seat.
	strapZ := p.seatStartZ + p.seatLen*0.44
	strapY := p.hullH + 0.405
	if cfg.Style == "touring" {
		strapY += 0.04
	}
	mjskxAddBox(m.rubber, 0, strapY, strapZ, p.seatW*0.86, 0.022, 0.05)

	// Rear seat grab handle loop at the tail of the saddle.
	handleZ := p.seatStartZ - 0.05
	handleY := p.hullH + 0.27
	handlePath := []mjskxVec3{
		{-p.seatW * 0.36, handleY, handleZ + 0.06},
		{-p.seatW * 0.36, handleY, handleZ - 0.04},
		{p.seatW * 0.36, handleY, handleZ - 0.04},
		{p.seatW * 0.36, handleY, handleZ + 0.06},
	}
	mjskxAddTubePath(m.metal, handlePath, 0.018, 8, true)
}

// mjskxBuildSteeringAssembly constructs the steering column, padded center hub,
// swept handlebars, textured rubber grips, right-hand throttle trigger, and safety lanyard,
// all rotated around the steering pivot by steerRad.
func mjskxBuildSteeringAssembly(cfg mjskxOptions, p mjskxProfileSpec, steerRad, lanyardSway float64, m mjskxMaterials) {
	pivot := mjskxVec3{0, p.steerPivotY, p.steerPivotZ}
	rotPt := func(local mjskxVec3) mjskxVec3 {
		// Rotate around the tilted steering column axis (tilted back ~18 deg).
		c, s := math.Cos(steerRad), math.Sin(steerRad)
		rx := local.x*c + local.z*s
		rz := -local.x*s + local.z*c
		return mjskxVec3{pivot.x + rx, pivot.y + local.y, pivot.z + rz}
	}

	// Steering column boot & chrome riser post.
	colBase := mjskxVec3{0, p.hullH + 0.20, p.steerPivotZ + 0.08}
	mjskxAddCylinder(m.rubber, colBase, pivot, 0.055, 0.042, 10, true)
	mjskxAddCylinder(m.metal, rotPt(mjskxVec3{0, -0.02, 0}), rotPt(mjskxVec3{0, 0.09, -0.02}), 0.028, 0.026, 10, true)

	// Padded handlebar center bar pad.
	padC := rotPt(mjskxVec3{0, 0.11, -0.03})
	mjskxAddRotatedBox(m.seat, padC.x, padC.y, padC.z, 0.22, 0.065, 0.075, steerRad, -0.20, 0)
	mjskxAddRotatedBox(m.accent, padC.x, padC.y+0.034, padC.z, 0.14, 0.012, 0.045, steerRad, -0.20, 0)

	// Left and right swept handlebar tubes + rubber grips.
	barHalfSpan := 0.34
	if cfg.Style == "touring" {
		barHalfSpan = 0.38
	}
	for _, side := range []float64{-1, 1} {
		inner := rotPt(mjskxVec3{side * 0.07, 0.11, -0.03})
		elbow := rotPt(mjskxVec3{side * (barHalfSpan * 0.56), 0.125, -0.06})
		tip := rotPt(mjskxVec3{side * barHalfSpan, 0.115, -0.13})
		gripStart := rotPt(mjskxVec3{side * (barHalfSpan * 0.62), 0.122, -0.07})

		mjskxAddTubePath(m.metal, []mjskxVec3{inner, elbow, tip}, 0.016, 8, true)
		mjskxAddCylinder(m.rubber, gripStart, tip, 0.024, 0.024, 10, true)
		// Bar-end cap.
		mjskxAddCylinder(m.accent, tip, rotPt(mjskxVec3{side * (barHalfSpan + 0.018), 0.114, -0.138}), 0.025, 0.020, 8, true)
	}

	// Right-hand (+X) finger throttle lever and left-hand (-X) reverse/brake lever.
	thBase := rotPt(mjskxVec3{barHalfSpan * 0.68, 0.105, -0.075})
	thTip := rotPt(mjskxVec3{barHalfSpan * 0.90, 0.088, -0.045})
	mjskxAddOrientedBox(m.metal, thBase, thTip, 0.016, 0.022)

	rvBase := rotPt(mjskxVec3{-barHalfSpan * 0.68, 0.105, -0.075})
	rvTip := rotPt(mjskxVec3{-barHalfSpan * 0.88, 0.088, -0.048})
	mjskxAddOrientedBox(m.metal, rvBase, rvTip, 0.014, 0.020)

	// Safety kill-switch coiled lanyard hanging from left handlebar switch pod.
	lanPath := []mjskxVec3{
		rotPt(mjskxVec3{-0.11, 0.095, -0.04}),
		rotPt(mjskxVec3{-0.13 + lanyardSway, 0.01, -0.08}),
		rotPt(mjskxVec3{-0.11 - lanyardSway, -0.08, -0.10}),
		rotPt(mjskxVec3{-0.14, -0.14, -0.07}),
	}
	mjskxAddTubePath(m.accent, lanPath, 0.008, 6, true)
}

// mjskxBuildJetPumpAndStern builds the transom recess, intake grate, ride plate,
// steerable venturi jet-pump nozzle, reverse bucket, and rear boarding step.
func mjskxBuildJetPumpAndStern(cfg mjskxOptions, p mjskxProfileSpec, steerRad float64, m mjskxMaterials) {
	sternZ := -p.halfLen

	// Underside aluminum ride plate & water intake grate.
	mjskxAddBox(m.metal, 0, 0.032, sternZ+0.36, 0.24, 0.022, 0.56)
	for i := -2; i <= 2; i++ {
		mjskxAddBox(m.rubber, float64(i)*0.036, 0.024, sternZ+0.78, 0.014, 0.018, 0.26)
	}

	// Transom jet-pump housing tunnel.
	mjskxAddCylinder(m.metal,
		mjskxVec3{0, 0.16, sternZ + 0.12},
		mjskxVec3{0, 0.16, sternZ - 0.06},
		0.115, 0.095, 12, true)

	// Steerable directional jet-pump venturi nozzle (swivels opposite to bow turn).
	nozzleYaw := -steerRad * 0.85
	nozzleLen := 0.18
	nozzleStart := mjskxVec3{0, 0.16, sternZ - 0.05}
	nozzleEnd := mjskxVec3{
		x: -math.Sin(nozzleYaw) * nozzleLen,
		y: 0.16,
		z: sternZ - 0.05 - math.Cos(nozzleYaw)*nozzleLen,
	}
	mjskxAddCylinder(m.metal, nozzleStart, nozzleEnd, 0.082, 0.058, 12, true)
	// Dark inner nozzle throat ring.
	mjskxAddCylinder(m.rubber,
		mjskxVec3{nozzleEnd.x * 0.92, 0.16, nozzleEnd.z + 0.02},
		nozzleEnd,
		0.050, 0.048, 10, true)

	// Overhead reverse deflector bucket above the nozzle.
	mjskxAddRotatedBox(m.rubber, nozzleEnd.x*0.5, 0.25, sternZ-0.12, 0.18, 0.055, 0.14, nozzleYaw, 0.25, 0)

	// Fold-down rear boarding step below the transom deck.
	stepY := 0.28
	stepZ := sternZ - 0.10
	stepPath := []mjskxVec3{
		{-0.22, p.hullH - 0.04, sternZ + 0.02},
		{-0.22, stepY, stepZ},
		{0.22, stepY, stepZ},
		{0.22, p.hullH - 0.04, sternZ + 0.02},
	}
	mjskxAddTubePath(m.metal, stepPath, 0.016, 8, true)
	mjskxAddBox(m.rubber, 0, stepY, stepZ, 0.34, 0.026, 0.06)

	// Stern tow hook ring below rear seat.
	mjskxAddCylinder(m.metal,
		mjskxVec3{0, p.hullH + 0.02, sternZ + 0.04},
		mjskxVec3{0, p.hullH + 0.02, sternZ - 0.05},
		0.022, 0.022, 8, true)
}

// ---------------------------------------------------------------------------
// Style-Specific Hero Packages
// ---------------------------------------------------------------------------

// mjskxBuildSportPackage adds an aggressive racing tail spoiler cowl, twin rear
// exhaust tips, racing number plate fin, and LED stern light strip.
func mjskxBuildSportPackage(p mjskxProfileSpec, rng *mjskxRNG, m mjskxMaterials) {
	sternZ := -p.halfLen
	wingZ := sternZ + 0.26
	wingY := p.hullH + 0.28
	spoilerShift := (rng.Float64() - 0.5) * 0.03

	// Aerodynamic rear spoiler cowl on swept side pylons.
	for _, side := range []float64{-1, 1} {
		p0 := mjskxVec3{side * 0.28, p.hullH + 0.04, wingZ + 0.08}
		p1 := mjskxVec3{side * 0.32, wingY, wingZ + spoilerShift}
		mjskxAddOrientedBox(m.hullUpper, p0, p1, 0.045, 0.11)
	}
	mjskxAddRotatedBox(m.accent, 0, wingY+0.02, wingZ+spoilerShift, 0.72, 0.04, 0.18, 0, 0.18, 0)
	// Rear racing LED light strip integrated under the spoiler lip.
	mjskxAddBox(m.beacon, 0, wingY-0.005, wingZ+spoilerShift-0.085, 0.44, 0.024, 0.02)

	// Twin chrome exhaust ports flanking the jet pump.
	for _, side := range []float64{-1, 1} {
		mjskxAddCylinder(m.metal,
			mjskxVec3{side * 0.24, 0.34, sternZ + 0.08},
			mjskxVec3{side * 0.24, 0.34, sternZ - 0.04},
			0.036, 0.032, 10, true)
	}

	// Forward hood racing aero fin & side intake scoops.
	mjskxAddRotatedBox(m.accent, 0, p.cowlPeakY+0.04, p.cowlPeakZ+0.34, 0.05, 0.07, 0.46, 0, 0.22, 0)
	for _, side := range []float64{-1, 1} {
		mjskxAddRotatedBox(m.rubber, side*0.30, p.hullH+0.19, p.cowlPeakZ+0.12, 0.09, 0.06, 0.24, side*0.18, 0.12, 0)
	}
}

// mjskxBuildRescuePackage adds a coast-guard rescue sled rail, trailing rescue
// board with grab handles, raised strobe mast with amber beacon and VHF antenna,
// and a waterproof medical/throw-bag drybox.
func mjskxBuildRescuePackage(p mjskxProfileSpec, rng *mjskxRNG, m mjskxMaterials) {
	sternZ := -p.halfLen
	dryboxShift := (rng.Float64() - 0.5) * 0.04

	// Wraparound stainless coast-guard grab rail around aft deck.
	railY := p.hullH + 0.19
	railPts := []mjskxVec3{
		{-p.halfBeam * 0.78, p.hullH + 0.04, -0.18},
		{-p.halfBeam * 0.78, railY, -0.22},
		{-p.halfBeam * 0.76, railY, sternZ + 0.18},
		{-p.halfBeam * 0.48, railY, sternZ + 0.04},
		{p.halfBeam * 0.48, railY, sternZ + 0.04},
		{p.halfBeam * 0.76, railY, sternZ + 0.18},
		{p.halfBeam * 0.78, railY, -0.22},
		{p.halfBeam * 0.78, p.hullH + 0.04, -0.18},
	}
	mjskxAddTubePath(m.metal, railPts, 0.018, 8, true)

	// Stanchion posts supporting the rescue rail.
	for _, side := range []float64{-1, 1} {
		for _, rz := range []float64{-0.65, -1.15, sternZ + 0.22} {
			mjskxAddCylinder(m.metal,
				mjskxVec3{side * p.halfBeam * 0.76, p.hullH + 0.03, rz},
				mjskxVec3{side * p.halfBeam * 0.76, railY, rz},
				0.014, 0.014, 6, true)
		}
	}

	// Trailing rigid foam/rubber rescue sled board attached at the stern.
	sledZ := sternZ - 0.34
	sledY := 0.16
	mjskxAddBox(m.accent, 0, sledY, sledZ, 0.84, 0.075, 0.64)
	mjskxAddBox(m.deckMat, 0, sledY+0.042, sledZ, 0.66, 0.016, 0.52)
	// Side rescue sled grab handles & tow linkage bars.
	for _, side := range []float64{-1, 1} {
		mjskxAddCylinder(m.metal,
			mjskxVec3{side * 0.26, 0.24, sternZ + 0.04},
			mjskxVec3{side * 0.26, sledY + 0.02, sledZ + 0.26},
			0.016, 0.016, 6, true)
		for _, hz := range []float64{sledZ - 0.16, sledZ + 0.14} {
			mjskxAddBox(m.rubber, side*0.43, sledY+0.02, hz, 0.04, 0.03, 0.14)
		}
	}

	// Raised stainless rescue arch / mast behind the seat with amber strobe beacon.
	mastZ := p.seatStartZ - 0.16
	mastTopY := p.hullH + 0.86
	archPath := []mjskxVec3{
		{-0.36, p.hullH + 0.04, mastZ},
		{-0.30, mastTopY - 0.08, mastZ - 0.04},
		{0.30, mastTopY - 0.08, mastZ - 0.04},
		{0.36, p.hullH + 0.04, mastZ},
	}
	mjskxAddTubePath(m.metal, archPath, 0.022, 8, true)

	// Amber strobe beacon dome and housing centered on the rescue arch.
	mjskxAddCylinder(m.rubber,
		mjskxVec3{0, mastTopY - 0.08, mastZ - 0.04},
		mjskxVec3{0, mastTopY - 0.02, mastZ - 0.04},
		0.058, 0.054, 12, true)
	mjskxAddCylinder(m.beacon,
		mjskxVec3{0, mastTopY - 0.02, mastZ - 0.04},
		mjskxVec3{0, mastTopY + 0.09, mastZ - 0.04},
		0.050, 0.038, 12, true)
	mjskxAddCylinder(m.rubber,
		mjskxVec3{0, mastTopY + 0.09, mastZ - 0.04},
		mjskxVec3{0, mastTopY + 0.105, mastZ - 0.04},
		0.040, 0.032, 10, true)

	// VHF marine whip antenna on starboard arch shoulder.
	mjskxAddCylinder(m.metal,
		mjskxVec3{0.26, mastTopY - 0.08, mastZ - 0.04},
		mjskxVec3{0.30, mastTopY + 0.24, mastZ - 0.10},
		0.010, 0.004, 6, true)

	// High-vis waterproof medical / throw-bag drybox on rear deck.
	mjskxAddBox(m.hullUpper, dryboxShift, p.hullH+0.12, sternZ+0.34, 0.36, 0.16, 0.22)
	mjskxAddBox(m.accent, dryboxShift, p.hullH+0.14, sternZ+0.228, 0.12, 0.035, 0.012)
	mjskxAddBox(m.accent, dryboxShift, p.hullH+0.14, sternZ+0.228, 0.035, 0.12, 0.012)
}

// mjskxBuildTouringPackage adds a tall tinted touring windscreen with support
// struts, side rear-view mirror pods, passenger backrest bolster, and a rear
// touring storage box with stainless latches and tail beacon.
func mjskxBuildTouringPackage(p mjskxProfileSpec, rng *mjskxRNG, m mjskxMaterials) {
	sternZ := -p.halfLen
	rackShift := (rng.Float64() - 0.5) * 0.03

	// Tall curved tinted touring windscreen mounted forward of the dash.
	wsBaseZ := p.steerPivotZ + 0.26
	wsBaseY := p.cowlPeakY - 0.02
	const wsCols = 7
	const wsRows = 4
	wsRings := make([][]mjskxVec3, 0, wsRows)
	for r := 0; r < wsRows; r++ {
		v := float64(r) / float64(wsRows-1)
		y := wsBaseY + v*0.44
		z := wsBaseZ - v*0.20
		span := 0.44 - v*0.07
		ring := make([]mjskxVec3, 0, wsCols*2)
		for c := 0; c < wsCols; c++ {
			u := -1.0 + 2.0*float64(c)/float64(wsCols-1)
			x := u * span
			zCurve := z - 0.10*u*u
			ring = append(ring, mjskxVec3{x, y, zCurve + 0.012})
		}
		for c := wsCols - 1; c >= 0; c-- {
			u := -1.0 + 2.0*float64(c)/float64(wsCols-1)
			x := u * span
			zCurve := z - 0.10*u*u
			ring = append(ring, mjskxVec3{x, y, zCurve - 0.012})
		}
		wsRings = append(wsRings, ring)
	}
	mjskxAddLoft(m.glass, wsRings, true, true)

	// Windscreen anodized support struts.
	for _, side := range []float64{-1, 1} {
		mjskxAddCylinder(m.metal,
			mjskxVec3{side * 0.34, wsBaseY - 0.02, wsBaseZ - 0.04},
			mjskxVec3{side * 0.30, wsBaseY + 0.36, wsBaseZ - 0.20},
			0.014, 0.012, 6, true)
	}

	// Side rear-view mirror pods flanking the forward cowling.
	for _, side := range []float64{-1, 1} {
		stalkA := mjskxVec3{side * (p.halfBeam * 0.66), p.hullH + 0.24, p.cowlPeakZ - 0.04}
		stalkB := mjskxVec3{side * (p.halfBeam * 0.88), p.hullH + 0.33, p.cowlPeakZ - 0.08}
		mjskxAddCylinder(m.metal, stalkA, stalkB, 0.016, 0.014, 8, true)
		mjskxAddRotatedBox(m.hullUpper, stalkB.x+side*0.04, stalkB.y, stalkB.z, 0.14, 0.085, 0.075, side*0.18, 0, 0)
		mjskxAddRotatedBox(m.glass, stalkB.x+side*0.04, stalkB.y, stalkB.z-0.038, 0.11, 0.062, 0.014, side*0.18, 0, 0)
	}

	// Plush passenger backrest bolster behind the 3-seater saddle.
	backZ := p.seatStartZ - 0.02
	mjskxAddRotatedBox(m.seat, 0, p.hullH+0.44, backZ, 0.36, 0.22, 0.09, 0, -0.22, 0)
	mjskxAddRotatedBox(m.accent, 0, p.hullH+0.44, backZ-0.048, 0.30, 0.16, 0.02, 0, -0.22, 0)

	// Waterproof rear touring storage box / cooler mounted on stern rack.
	boxZ := sternZ + 0.32 + rackShift
	boxY := p.hullH + 0.18
	mjskxAddBox(m.hullLower, 0, boxY, boxZ, 0.68, 0.26, 0.38)
	mjskxAddBox(m.hullUpper, 0, boxY+0.145, boxZ, 0.70, 0.055, 0.40)
	// Stainless lid latches & tie-down rack rails.
	for _, side := range []float64{-1, 1} {
		mjskxAddBox(m.metal, side*0.22, boxY+0.11, boxZ-0.195, 0.04, 0.06, 0.02)
		mjskxAddCylinder(m.metal,
			mjskxVec3{side * 0.37, p.hullH + 0.03, boxZ - 0.18},
			mjskxVec3{side * 0.37, p.hullH + 0.03, boxZ + 0.18},
			0.014, 0.014, 6, true)
	}
	// Rear touring marker / tail beacon bar on storage box.
	mjskxAddBox(m.beacon, 0, boxY+0.145, boxZ-0.205, 0.32, 0.028, 0.018)
}

// ---------------------------------------------------------------------------
// Low-level Geometry Primitives
// ---------------------------------------------------------------------------

func mjskxAppendTri(sm *mjskxSubmesh, a, b, c, n mjskxVec3, ua, va, ub, vb, uc, vc float32) {
	base := uint32(len(sm.positions))
	nf := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, nf, nf, nf)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: ua, Y: va},
		math3d.Vec2{X: ub, Y: vb},
		math3d.Vec2{X: uc, Y: vc},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mjskxAppendQuad(sm *mjskxSubmesh, p0, p1, p2, p3, n mjskxVec3, u0, v0, u1, v1 float32) {
	base := uint32(len(sm.positions))
	nf := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	sm.normals = append(sm.normals, nf, nf, nf, nf)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mjskxAddBox(sm *mjskxSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mjskxAddBasisBox(sm, mjskxVec3{cx, cy, cz},
		mjskxVec3{1, 0, 0}, mjskxVec3{0, 1, 0}, mjskxVec3{0, 0, 1},
		sx, sy, sz)
}

func mjskxAddRotatedBox(sm *mjskxSubmesh, cx, cy, cz, sx, sy, sz, yaw, pitch, roll float64) {
	ux, uy, uz := mjskxBasisFromEuler(yaw, pitch, roll)
	mjskxAddBasisBox(sm, mjskxVec3{cx, cy, cz}, ux, uy, uz, sx, sy, sz)
}

func mjskxAddOrientedBox(sm *mjskxSubmesh, p0, p1 mjskxVec3, w, h float64) {
	diff := mjskxSub(p1, p0)
	length := mjskxLen(diff)
	if length < 1e-6 {
		return
	}
	uz := mjskxScale(diff, 1.0/length)
	up := mjskxVec3{0, 1, 0}
	if math.Abs(uz.y) > 0.92 {
		up = mjskxVec3{1, 0, 0}
	}
	ux := mjskxNormalizeVec(mjskxCross(up, uz))
	uy := mjskxNormalizeVec(mjskxCross(uz, ux))
	center := mjskxScale(mjskxAdd(p0, p1), 0.5)
	mjskxAddBasisBox(sm, center, ux, uy, uz, w, h, length)
}

func mjskxAddBasisBox(sm *mjskxSubmesh, center, ux, uy, uz mjskxVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) mjskxVec3 {
		return mjskxVec3{
			x: center.x + ux.x*x + uy.x*y + uz.x*z,
			y: center.y + ux.y*x + uy.y*y + uz.y*z,
			z: center.z + ux.z*x + uy.z*y + uz.z*z,
		}
	}

	// +Z face
	mjskxAppendQuad(sm, pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), uz, 0, 0, float32(sx), float32(sy))
	// -Z face
	mjskxAppendQuad(sm, pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mjskxScale(uz, -1), 0, 0, float32(sx), float32(sy))
	// +X face
	mjskxAppendQuad(sm, pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ux, 0, 0, float32(sz), float32(sy))
	// -X face
	mjskxAppendQuad(sm, pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mjskxScale(ux, -1), 0, 0, float32(sz), float32(sy))
	// +Y face
	mjskxAppendQuad(sm, pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), uy, 0, 0, float32(sx), float32(sz))
	// -Y face
	mjskxAppendQuad(sm, pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mjskxScale(uy, -1), 0, 0, float32(sx), float32(sz))
}

func mjskxAddCylinder(sm *mjskxSubmesh, p0, p1 mjskxVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mjskxSub(p1, p0)
	length := mjskxLen(axis)
	if length < 1e-6 {
		return
	}
	uz := mjskxScale(axis, 1.0/length)
	ref := mjskxVec3{0, 1, 0}
	if math.Abs(uz.y) > 0.92 {
		ref = mjskxVec3{1, 0, 0}
	}
	ux := mjskxNormalizeVec(mjskxCross(ref, uz))
	uy := mjskxNormalizeVec(mjskxCross(uz, ux))

	ring0 := make([]mjskxVec3, segs)
	ring1 := make([]mjskxVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mjskxAdd(mjskxScale(ux, ca), mjskxScale(uy, sa))
		ring0[i] = mjskxAdd(p0, mjskxScale(dir, r0))
		ring1[i] = mjskxAdd(p1, mjskxScale(dir, r1))
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		a, b, c, d := ring0[i], ring0[next], ring1[next], ring1[i]
		nx, ny, nz := mjskxTriNormal(a, b, c)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		mjskxAppendQuad(sm, a, b, c, d, mjskxVec3{nx, ny, nz}, u0, 0, u1, float32(length))
	}

	if capEnds {
		n0 := mjskxScale(uz, -1)
		n1 := uz
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			mjskxAppendTri(sm, p0, ring0[next], ring0[i], n0, 0.5, 0.5, 1, 0, 0, 0)
			mjskxAppendTri(sm, p1, ring1[i], ring1[next], n1, 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

func mjskxAddTubePath(sm *mjskxSubmesh, pts []mjskxVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mjskxAddCylinder(sm, pts[i], pts[i+1], radius, radius, segs, capEnds)
	}
}

// mjskxAddLoft connects a sequence of closed rings (each ring having the same
// vertex count in consistent CCW order when viewed from +Z) into a solid lofted mesh.
func mjskxAddLoft(sm *mjskxSubmesh, rings [][]mjskxVec3, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nRing := len(rings[0])
	for s := 0; s < len(rings)-1; s++ {
		r0 := rings[s]
		r1 := rings[s+1]
		if len(r0) != nRing || len(r1) != nRing {
			continue
		}
		v0 := float32(float64(s) / float64(len(rings)-1))
		v1 := float32(float64(s+1) / float64(len(rings)-1))
		for i := 0; i < nRing; i++ {
			next := (i + 1) % nRing
			a, b, c, d := r0[i], r0[next], r1[next], r1[i]
			nx, ny, nz := mjskxTriNormal(a, b, c)
			u0 := float32(float64(i) / float64(nRing))
			u1 := float32(float64(i+1) / float64(nRing))
			mjskxAppendQuad(sm, a, b, c, d, mjskxVec3{nx, ny, nz}, u0, v0, u1, v1)
		}
	}

	capRing := func(ring []mjskxVec3, flip bool) {
		var c mjskxVec3
		for _, p := range ring {
			c = mjskxAdd(c, p)
		}
		c = mjskxScale(c, 1.0/float64(len(ring)))
		for i := 0; i < len(ring); i++ {
			next := (i + 1) % len(ring)
			var p0, p1, p2 mjskxVec3
			if flip {
				p0, p1, p2 = c, ring[next], ring[i]
			} else {
				p0, p1, p2 = c, ring[i], ring[next]
			}
			nx, ny, nz := mjskxTriNormal(p0, p1, p2)
			mjskxAppendTri(sm, p0, p1, p2, mjskxVec3{nx, ny, nz}, 0.5, 0.5, 0, 0, 1, 0)
		}
	}
	if capStart {
		capRing(rings[0], true)
	}
	if capEnd {
		capRing(rings[len(rings)-1], false)
	}
}

// ---------------------------------------------------------------------------
// Math, color, deterministic PRNG & atomic IO helpers
// ---------------------------------------------------------------------------

func mjskxBasisFromEuler(yaw, pitch, roll float64) (mjskxVec3, mjskxVec3, mjskxVec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	ux := mjskxVec3{
		x: cy*cr + sy*sp*sr,
		y: cp * sr,
		z: -sy*cr + cy*sp*sr,
	}
	uy := mjskxVec3{
		x: -cy*sr + sy*sp*cr,
		y: cp * cr,
		z: sy*sr + cy*sp*cr,
	}
	uz := mjskxVec3{
		x: sy * cp,
		y: -sp,
		z: cy * cp,
	}
	return mjskxNormalizeVec(ux), mjskxNormalizeVec(uy), mjskxNormalizeVec(uz)
}

func mjskxAdd(a, b mjskxVec3) mjskxVec3           { return mjskxVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mjskxSub(a, b mjskxVec3) mjskxVec3           { return mjskxVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mjskxScale(a mjskxVec3, s float64) mjskxVec3 { return mjskxVec3{a.x * s, a.y * s, a.z * s} }
func mjskxLen(a mjskxVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mjskxCross(a, b mjskxVec3) mjskxVec3 {
	return mjskxVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mjskxNormalizeVec(v mjskxVec3) mjskxVec3 {
	nx, ny, nz := mjskxNormalize3(v.x, v.y, v.z)
	return mjskxVec3{nx, ny, nz}
}

func mjskxNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mjskxTriNormal(a, b, c mjskxVec3) (float64, float64, float64) {
	u := mjskxSub(b, a)
	v := mjskxSub(c, a)
	return mjskxNormalize3(
		u.y*v.z-u.z*v.y,
		u.z*v.x-u.x*v.z,
		u.x*v.y-u.y*v.x,
	)
}

func mjskxHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mjskxSRGBToLinear(float64(r) / 255.0),
		mjskxSRGBToLinear(float64(g) / 255.0),
		mjskxSRGBToLinear(float64(b) / 255.0),
	}
}

func mjskxSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mjskxVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mjskxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mjskxCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

type mjskxRNG struct {
	state uint64
}

func mjskxNewRNG(seed int64) *mjskxRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mjskxRNG{state: s}
}

func (r *mjskxRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mjskxRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mjskxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshjetskiboat-*.tmp")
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
