package meshk

import (
	"errors"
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
	mkykbDefaultStyle  = "touring"
	mkykbDefaultPaddle = true
	mkykbDefaultSeed   = int64(1)

	mkykbMinWidth  = 0.40
	mkykbMaxWidth  = 1.80
	mkykbMinDepth  = 1.50
	mkykbMaxDepth  = 7.50
	mkykbMinHeight = 0.22
	mkykbMaxHeight = 0.90
)

type mkykbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Paddle bool
	Seed   int64
}

type mkykbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Paddle    bool       `json:"paddle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mkykbResult struct {
	clikit.Result
	mkykbReport
}

func mkykbStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "whitewater":
		return 0.66, 2.35, 0.36
	case "fishing":
		return 0.88, 3.60, 0.40
	default: // touring
		return 0.62, 4.80, 0.38
	}
}

// mkykbPresets are the -style values of gen mesh kayak that build the kayaks kiln gen mesh kayakboat built before it was merged into kayak, each naming the kayakboat style it builds.
var mkykbPresets = map[string]string{
	"sea-touring": "touring",
	"playboat":    "whitewater",
	"sit-on-top":  "fishing",
}

// mkykbPresetNames lists mkykbPresets in help order.
var mkykbPresetNames = []string{"sea-touring", "playboat", "sit-on-top"}

// mkykbArgs are the kayak flags the kayakboat presets read.
type mkykbArgs struct {
	preset               string
	width, length, depth float64
	paddle               bool
	seed                 int64
	out                  string
	asJSON               bool
}

// mkykbRun builds a kayakboat preset with its own builder: -width is its beam, -length its hull length and -hull-depth its height, each taking the style's default when unset and kayakboat's range when set.
func mkykbRun(a *clikit.IO, set map[string]bool, v mkykbArgs) error {
	for _, name := range []string{"rocker", "cockpits", "segments", "hull-color", "deck-color", "trim-color", "seat-color", "paddle-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	var width, depth, height float64
	if set["width"] {
		width = v.width
		if !mkykbIsFinite(width) || width < mkykbMinWidth || width > mkykbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f] with -style %s, got %v", mkykbMinWidth, mkykbMaxWidth, v.preset, width)
		}
	}
	if set["length"] {
		depth = v.length
		if !mkykbIsFinite(depth) || depth < mkykbMinDepth || depth > mkykbMaxDepth {
			return clikit.Usagef("-length must be finite and in [%.2f, %.2f] with -style %s, got %v", mkykbMinDepth, mkykbMaxDepth, v.preset, depth)
		}
	}
	if set["hull-depth"] {
		height = v.depth
		if !mkykbIsFinite(height) || height < mkykbMinHeight || height > mkykbMaxHeight {
			return clikit.Usagef("-hull-depth must be finite and in [%.2f, %.2f] with -style %s, got %v", mkykbMinHeight, mkykbMaxHeight, v.preset, height)
		}
	}
	paddle := mkykbDefaultPaddle
	if set["paddle"] {
		paddle = v.paddle
	}
	seed := mkykbDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts := mkykbOptions{
		Style:  mkykbPresets[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Paddle: paddle,
		Seed:   seed,
	}

	rep, err := mkykbWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mkykbResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshkayak"},
		mkykbReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, paddle=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Width, rep.Depth, rep.Height, rep.Paddle, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mkykbNormalizeOptions(opts mkykbOptions) (mkykbOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mkykbDefaultStyle
	}
	switch opts.Style {
	case "touring", "whitewater", "fishing":
	default:
		return mkykbOptions{}, fmt.Errorf("gen mesh kayakboat: unsupported style %q", opts.Style)
	}
	defW, defD, defH := mkykbStyleDefaults(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if !mkykbIsFinite(opts.Width) || opts.Width < mkykbMinWidth || opts.Width > mkykbMaxWidth {
		return mkykbOptions{}, fmt.Errorf("gen mesh kayakboat: width must be in [%.2f, %.2f], got %v", mkykbMinWidth, mkykbMaxWidth, opts.Width)
	}
	if !mkykbIsFinite(opts.Depth) || opts.Depth < mkykbMinDepth || opts.Depth > mkykbMaxDepth {
		return mkykbOptions{}, fmt.Errorf("gen mesh kayakboat: depth must be in [%.2f, %.2f], got %v", mkykbMinDepth, mkykbMaxDepth, opts.Depth)
	}
	if !mkykbIsFinite(opts.Height) || opts.Height < mkykbMinHeight || opts.Height > mkykbMaxHeight {
		return mkykbOptions{}, fmt.Errorf("gen mesh kayakboat: height must be in [%.2f, %.2f], got %v", mkykbMinHeight, mkykbMaxHeight, opts.Height)
	}
	return opts, nil
}

type mkykbVec3 struct {
	x, y, z float64
}

type mkykbSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mkykbNewSubmesh(mat scenemodel.Material) *mkykbSubmesh {
	return &mkykbSubmesh{material: mat}
}

type mkykbMaterials struct {
	hullUpper     *mkykbSubmesh
	hullLower     *mkykbSubmesh
	trimRubber    *mkykbSubmesh
	seatFoam      *mkykbSubmesh
	hardwareMetal *mkykbSubmesh
	riggingCord   *mkykbSubmesh
	paddleBlade   *mkykbSubmesh
	accentGear    *mkykbSubmesh
}

func (m mkykbMaterials) list() []*mkykbSubmesh {
	return []*mkykbSubmesh{
		m.hullUpper,
		m.hullLower,
		m.trimRubber,
		m.seatFoam,
		m.hardwareMetal,
		m.riggingCord,
		m.paddleBlade,
		m.accentGear,
	}
}

func mkykbNewMaterials(style string) mkykbMaterials {
	var (
		upperRGB    [3]float64
		upperRough  float32
		lowerRGB    [3]float64
		lowerRough  float32
		seatRGB     [3]float64
		metalRGB    [3]float64
		metalRough  float32
		cordRGB     [3]float64
		bladeRGB    [3]float64
		bladeRough  float32
		accentRGB   [3]float64
		accentRough float32
	)

	switch style {
	case "whitewater":
		// High-visibility river orange-red rotomolded polyethylene with charcoal bottom & yellow bumper.
		upperRGB, upperRough = mkykbHexLinear(0xE0, 0x42, 0x24), 0.34
		lowerRGB, lowerRough = mkykbHexLinear(0x2B, 0x30, 0x38), 0.42
		seatRGB = mkykbHexLinear(0x36, 0x39, 0x40)
		metalRGB, metalRough = mkykbHexLinear(0xC2, 0xCA, 0xD2), 0.30
		cordRGB = mkykbHexLinear(0xC8, 0xDE, 0x32)
		bladeRGB, bladeRough = mkykbHexLinear(0x24, 0x88, 0xC8), 0.30
		accentRGB, accentRough = mkykbHexLinear(0xF2, 0xB8, 0x24), 0.38
	case "fishing":
		// Marsh-olive sit-on-top HDPE hull, dark earth lower chine, tan mesh seat, orange bungees.
		upperRGB, upperRough = mkykbHexLinear(0x48, 0x60, 0x42), 0.46
		lowerRGB, lowerRough = mkykbHexLinear(0x30, 0x3A, 0x2E), 0.50
		seatRGB = mkykbHexLinear(0x6B, 0x66, 0x4C)
		metalRGB, metalRough = mkykbHexLinear(0x3A, 0x40, 0x48), 0.36
		cordRGB = mkykbHexLinear(0xD9, 0x6B, 0x27)
		bladeRGB, bladeRough = mkykbHexLinear(0x8C, 0x7B, 0x4A), 0.40
		accentRGB, accentRough = mkykbHexLinear(0x2B, 0x32, 0x38), 0.52
	default: // touring
		// Saffron-yellow glossy fiberglass sea deck, marine off-white lower hull, red rudder accent.
		upperRGB, upperRough = mkykbHexLinear(0xE6, 0x9F, 0x1E), 0.24
		lowerRGB, lowerRough = mkykbHexLinear(0xEA, 0xEC, 0xE8), 0.22
		seatRGB = mkykbHexLinear(0x2C, 0x3A, 0x4A)
		metalRGB, metalRough = mkykbHexLinear(0xBE, 0xC6, 0xCE), 0.28
		cordRGB = mkykbHexLinear(0xD8, 0xDC, 0xE0)
		bladeRGB, bladeRough = mkykbHexLinear(0x1E, 0x6E, 0x78), 0.28
		accentRGB, accentRough = mkykbHexLinear(0xD4, 0x3B, 0x28), 0.34
	}

	rubberRGB := mkykbHexLinear(0x1E, 0x20, 0x24)

	return mkykbMaterials{
		hullUpper: mkykbNewSubmesh(scenemodel.Material{
			Name:      "kayak_hull_upper",
			BaseColor: mkykbVec4Color(upperRGB),
			Roughness: upperRough,
			Metallic:  0.0,
		}),
		hullLower: mkykbNewSubmesh(scenemodel.Material{
			Name:      "kayak_hull_lower",
			BaseColor: mkykbVec4Color(lowerRGB),
			Roughness: lowerRough,
			Metallic:  0.0,
		}),
		trimRubber: mkykbNewSubmesh(scenemodel.Material{
			Name:        "kayak_trim_rubber",
			DoubleSided: true,
			BaseColor:   mkykbVec4Color(rubberRGB),
			Roughness:   0.72,
			Metallic:    0.0,
		}),
		seatFoam: mkykbNewSubmesh(scenemodel.Material{
			Name:      "kayak_seat_foam",
			BaseColor: mkykbVec4Color(seatRGB),
			Roughness: 0.80,
			Metallic:  0.0,
		}),
		hardwareMetal: mkykbNewSubmesh(scenemodel.Material{
			Name:        "kayak_hardware_metal",
			DoubleSided: true,
			BaseColor:   mkykbVec4Color(metalRGB),
			Roughness:   metalRough,
			Metallic:    0.85,
		}),
		riggingCord: mkykbNewSubmesh(scenemodel.Material{
			Name:        "kayak_rigging_cord",
			DoubleSided: true,
			BaseColor:   mkykbVec4Color(cordRGB),
			Roughness:   0.82,
			Metallic:    0.0,
		}),
		paddleBlade: mkykbNewSubmesh(scenemodel.Material{
			Name:      "kayak_paddle_blade",
			BaseColor: mkykbVec4Color(bladeRGB),
			Roughness: bladeRough,
			Metallic:  0.04,
		}),
		accentGear: mkykbNewSubmesh(scenemodel.Material{
			Name:      "kayak_accent_gear",
			BaseColor: mkykbVec4Color(accentRGB),
			Roughness: accentRough,
			Metallic:  0.08,
		}),
	}
}

// mkykbHullSpec holds parametric hull shape curves for a kayak style.
type mkykbHullSpec struct {
	width       float64
	length      float64
	height      float64
	style       string
	cockpitZ0   float64 // rear of cockpit / seat well (negative Z)
	cockpitZ1   float64 // front of cockpit / footwell (positive Z)
	cockpitHalf float64 // half-width of cockpit opening
}

func mkykbNewHullSpec(cfg mkykbOptions) mkykbHullSpec {
	spec := mkykbHullSpec{
		width:  cfg.Width,
		length: cfg.Depth,
		height: cfg.Height,
		style:  cfg.Style,
	}
	switch cfg.Style {
	case "whitewater":
		spec.cockpitZ0 = -0.22 * cfg.Depth
		spec.cockpitZ1 = 0.16 * cfg.Depth
		spec.cockpitHalf = 0.34 * cfg.Width
	case "fishing":
		spec.cockpitZ0 = -0.24 * cfg.Depth
		spec.cockpitZ1 = 0.28 * cfg.Depth
		spec.cockpitHalf = 0.36 * cfg.Width
	default: // touring
		spec.cockpitZ0 = -0.14 * cfg.Depth
		spec.cockpitZ1 = 0.08 * cfg.Depth
		spec.cockpitHalf = 0.34 * cfg.Width
	}
	return spec
}

// halfBeam returns the half-width at normalized longitudinal coordinate u in [-1, 1].
func (h mkykbHullSpec) halfBeam(u float64) float64 {
	u = mkykbClamp(u, -1, 1)
	au := math.Abs(u)
	var base float64
	switch h.style {
	case "whitewater":
		// Fuller planing midship with rounded playboat ends.
		base = math.Pow(math.Max(0, 1.0-math.Pow(au, 2.35)), 0.54)
	case "fishing":
		// Wide stable shoulder with moderate bow entry.
		shift := mkykbClamp(u+0.03, -1, 1)
		base = math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(shift), 2.55)), 0.56)
	default: // touring
		// Sleek Swede-form sea kayak (widest slightly aft of center).
		shift := mkykbClamp(u+0.04, -1, 1)
		base = math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(shift), 2.05)), 0.72)
	}
	minTip := 0.010 * h.width
	return minTip + (0.5*h.width-minTip)*base
}

// keelY returns the keel elevation at normalized u in [-1, 1].
func (h mkykbHullSpec) keelY(u float64) float64 {
	u = mkykbClamp(u, -1, 1)
	u2 := u * u
	u4 := u2 * u2
	switch h.style {
	case "whitewater":
		// High-rocker banana hull for rapid maneuverability.
		return h.height * (0.24*u2 + 0.24*u4)
	case "fishing":
		// Flat stable tracking keel with slight bow lift.
		bowLift := 0.0
		if u > 0 {
			bowLift = 0.06 * u2
		}
		return h.height * (0.04*u2 + 0.06*u4 + bowLift)
	default: // touring
		return h.height * (0.06*u2 + 0.10*u4)
	}
}

// sheerY returns the sheerline (hull-to-deck seam) height at normalized u in [-1, 1].
func (h mkykbHullSpec) sheerY(u float64) float64 {
	u = mkykbClamp(u, -1, 1)
	ky := h.keelY(u)
	au := math.Abs(u)
	taper := 1.0 - 0.55*au*au
	var sideH float64
	switch h.style {
	case "whitewater":
		sideH = h.height * 0.50 * taper
	case "fishing":
		sideH = h.height * 0.68 * (1.0 - 0.38*au*au)
	default: // touring
		sideH = h.height * 0.56 * taper
	}
	bowFlare := 0.0
	if u > 0 {
		bowFlare = h.height * 0.14 * u * u
	} else {
		bowFlare = h.height * 0.08 * u * u
	}
	return ky + sideH + bowFlare
}

// deckCrownY returns the centerline deck height at normalized u in [-1, 1].
func (h mkykbHullSpec) deckCrownY(u float64) float64 {
	sy := h.sheerY(u)
	au := math.Abs(u)
	camber := 1.0 - au*au
	var crown float64
	switch h.style {
	case "whitewater":
		// Pronounced foredeck knee dome ahead of cockpit.
		kneeBump := 0.12 * h.height * math.Exp(-math.Pow((u-0.16)/0.28, 2))
		crown = h.height*0.34*camber + kneeBump
	case "fishing":
		// Flatter sit-on-top deck with raised bow splash hood.
		bowHood := 0.10 * h.height * math.Exp(-math.Pow((u-0.55)/0.30, 2))
		crown = h.height*0.18*camber + bowHood
	default: // touring
		kneeBump := 0.09 * h.height * math.Exp(-math.Pow((u-0.14)/0.25, 2))
		crown = h.height*0.30*camber + kneeBump
	}
	return sy + crown
}

// deckSurfaceY estimates the upper deck Y at world (x, z).
func (h mkykbHullSpec) deckSurfaceY(x, z float64) float64 {
	u := mkykbClamp(z/(0.5*h.length), -1, 1)
	hb := h.halfBeam(u)
	sy := h.sheerY(u)
	dy := h.deckCrownY(u)
	if hb < 1e-4 {
		return dy
	}
	frac := mkykbClamp(math.Abs(x)/hb, 0, 1)
	return sy + (dy-sy)*math.Cos(frac*0.5*math.Pi)
}

func mkykbBuild(opts mkykbOptions) (*scenemodel.Built, mkykbReport, error) {
	cfg, err := mkykbNormalizeOptions(opts)
	if err != nil {
		return nil, mkykbReport{}, err
	}

	rng := mkykbNewRNG(cfg.Seed)
	mats := mkykbNewMaterials(cfg.Style)
	spec := mkykbNewHullSpec(cfg)

	// 1. Lofted double-ended kayak hull with keel chine, deck camber, and sheer rub-rail.
	mkykbBuildHull(spec, mats)

	// 2. Cockpit / sit-on-top interior, coaming rim, contoured padded seat & backrest.
	mkykbBuildCockpitAndSeat(spec, mats)

	// 3. Bow & stern carry toggles and bungee deck rigging lines.
	mkykbBuildRiggingAndToggles(spec, rng, mats)

	// 4. Style-specific signature watercraft equipment.
	switch cfg.Style {
	case "touring":
		mkykbBuildTouringDetails(spec, rng, mats)
	case "whitewater":
		mkykbBuildWhitewaterDetails(spec, rng, mats)
	case "fishing":
		mkykbBuildFishingDetails(spec, rng, mats)
	}

	// 5. Optional stowed double-bladed feathered paddle.
	if cfg.Paddle {
		mkykbBuildPaddle(spec, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for i := range sm.positions {
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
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
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mkykbReport{}, fmt.Errorf("gen mesh kayakboat: style %q produced no geometry", cfg.Style)
	}

	nodeName := "kayak_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mkykbReport{}, fmt.Errorf("gen mesh kayakboat: build scene graph: %w", err)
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

	rep := mkykbReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Paddle:    cfg.Paddle,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mkykbCleanVec3(bMin),
		BoundsMax: mkykbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mkykbWriteGLB(outPath string, opts mkykbOptions) (mkykbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mkykbReport{}, errors.New("gen mesh kayakboat: output path is required")
	}

	built, rep, err := mkykbBuild(opts)
	if err != nil {
		return mkykbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mkykbReport{}, fmt.Errorf("gen mesh kayakboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mkykbReport{}, fmt.Errorf("gen mesh kayakboat: mkdir: %w", err)
	}
	if err := mkykbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mkykbReport{}, fmt.Errorf("gen mesh kayakboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// 1. Lofted Double-Ended Kayak Hull, Chine, Cambered Deck & Rub-Rail
// ---------------------------------------------------------------------------

func mkykbBuildHull(h mkykbHullSpec, m mkykbMaterials) {
	const (
		nz         = 36
		lowerSteps = 6 // keel -> chine -> sheer per side
		deckSteps  = 6 // sheer -> crown per side
	)

	// Build longitudinal stations u in [-1, 1].
	lowerPort := make([][]mkykbVec3, nz+1)
	lowerStbd := make([][]mkykbVec3, nz+1)
	deckPort := make([][]mkykbVec3, nz+1)
	deckStbd := make([][]mkykbVec3, nz+1)

	sheerPort := make([]mkykbVec3, nz+1)
	sheerStbd := make([]mkykbVec3, nz+1)
	keelLine := make([]mkykbVec3, nz+1)

	for i := 0; i <= nz; i++ {
		u := -1.0 + 2.0*float64(i)/float64(nz)
		z := u * 0.5 * h.length
		hb := h.halfBeam(u)
		ky := h.keelY(u)
		sy := h.sheerY(u)
		dy := h.deckCrownY(u)
		sideH := sy - ky

		lp := make([]mkykbVec3, lowerSteps+1)
		ls := make([]mkykbVec3, lowerSteps+1)
		for k := 0; k <= lowerSteps; k++ {
			t := float64(k) / float64(lowerSteps)
			xFrac, yFrac := mkykbLowerProfile(h.style, t)
			x := hb * xFrac
			y := ky + sideH*yFrac
			ls[k] = mkykbVec3{x, y, z}
			lp[k] = mkykbVec3{-x, y, z}
		}
		lowerStbd[i] = ls
		lowerPort[i] = lp

		sheerStbd[i] = ls[lowerSteps]
		sheerPort[i] = lp[lowerSteps]
		keelLine[i] = mkykbVec3{0, ky, z}

		// Upper deck profile from sheer (k=0) to centerline (k=deckSteps).
		// In the cockpit / sit-on-top well zone, recess the inner deck down into the cockpit floor.
		recessDepth := mkykbCockpitRecess(h, z)

		dp := make([]mkykbVec3, deckSteps+1)
		ds := make([]mkykbVec3, deckSteps+1)
		for k := 0; k <= deckSteps; k++ {
			t := float64(k) / float64(deckSteps)
			// xFrac goes from 1.0 (sheer) to 0.0 (centerline).
			xFrac := 1.0 - t
			x := hb * xFrac
			y := sy + (dy-sy)*math.Sin(t*0.5*math.Pi)

			if recessDepth > 0 && hb > 0.04 {
				innerEdge := mkykbMin(h.cockpitHalf, hb*0.76)
				if x < innerEdge {
					// Smooth wall drop into the recessed cockpit / footwell floor.
					wallT := mkykbClamp((innerEdge-x)/(0.055*h.width+0.015), 0, 1)
					wallT = wallT * wallT * (3.0 - 2.0*wallT)
					floorY := ky + 0.14*h.height
					targetY := y - recessDepth*(y-floorY)
					y = y*(1.0-wallT) + targetY*wallT
				}
			}

			ds[k] = mkykbVec3{x, y, z}
			dp[k] = mkykbVec3{-x, y, z}
		}
		deckStbd[i] = ds
		deckPort[i] = dp
	}

	// Stitch lower hull quads (outward normals).
	for i := 0; i < nz; i++ {
		for k := 0; k < lowerSteps; k++ {
			// Starboard (+X): outward is (p00, p01, p11, p10)
			mkykbAddQuad(m.hullLower,
				lowerStbd[i][k],
				lowerStbd[i][k+1],
				lowerStbd[i+1][k+1],
				lowerStbd[i+1][k],
			)
			// Port (-X): outward is (p00, p10, p11, p01)
			mkykbAddQuad(m.hullLower,
				lowerPort[i][k],
				lowerPort[i+1][k],
				lowerPort[i+1][k+1],
				lowerPort[i][k+1],
			)
		}
	}

	// Stitch upper deck quads (outward normals).
	for i := 0; i < nz; i++ {
		for k := 0; k < deckSteps; k++ {
			// Starboard deck: outward is (p00, p01, p11, p10)
			mkykbAddQuad(m.hullUpper,
				deckStbd[i][k],
				deckStbd[i][k+1],
				deckStbd[i+1][k+1],
				deckStbd[i+1][k],
			)
			// Port deck: outward is (p00, p10, p11, p01)
			mkykbAddQuad(m.hullUpper,
				deckPort[i][k],
				deckPort[i+1][k],
				deckPort[i+1][k+1],
				deckPort[i][k+1],
			)
		}
	}

	// Cap stern (i=0, normal -Z) and bow (i=nz, normal +Z) cleanly.
	mkykbCapEnd(m.hullLower, lowerPort[0], lowerStbd[0], deckPort[0], deckStbd[0], true)
	mkykbCapEnd(m.hullLower, lowerPort[nz], lowerStbd[nz], deckPort[nz], deckStbd[nz], false)

	// Continuous sheerline rub-rail bead (crisp seam between upper deck and lower hull).
	railR := 0.008 * h.width
	mkykbAddTube(m.trimRubber, sheerStbd, railR, railR, 6)
	mkykbAddTube(m.trimRubber, sheerPort, railR, railR, 6)

	// Keel wear strip along bottom centerline.
	keelR := 0.009 * h.width
	mkykbAddTube(m.trimRubber, keelLine, keelR, keelR, 6)
}

// mkykbLowerProfile maps t in [0,1] (keel to sheer) to (xFrac, yFrac) with style-specific chine.
func mkykbLowerProfile(style string, t float64) (float64, float64) {
	switch style {
	case "whitewater":
		// Flat planing bottom with crisp carving chine around t=0.55 and flared sidewalls.
		if t <= 0.55 {
			s := t / 0.55
			return 0.78 * s, 0.14 * s * s
		}
		s := (t - 0.55) / 0.45
		return 0.78 + 0.22*math.Sin(s*0.5*math.Pi), 0.14 + 0.86*math.Pow(s, 0.85)
	case "fishing":
		// Wide cathedral tri-hull stability profile with twin side chines.
		if t <= 0.60 {
			s := t / 0.60
			sponsonDip := -0.04 * math.Sin(s*math.Pi)
			return 0.84 * s, math.Max(0, 0.20*s*s+sponsonDip)
		}
		s := (t - 0.60) / 0.40
		return 0.84 + 0.16*math.Sin(s*0.5*math.Pi), 0.20 + 0.80*math.Pow(s, 0.9)
	default: // touring
		// Shallow-V sea kayak hull with soft chine knuckle around t=0.58.
		if t <= 0.58 {
			s := t / 0.58
			return 0.74 * s, 0.30 * math.Pow(s, 1.35)
		}
		s := (t - 0.58) / 0.42
		return 0.74 + 0.26*math.Sin(s*0.5*math.Pi), 0.30 + 0.70*math.Pow(s, 0.90)
	}
}

// mkykbCockpitRecess returns [0, 1] recess factor at longitudinal coordinate z.
func mkykbCockpitRecess(h mkykbHullSpec, z float64) float64 {
	// Main cockpit / seat well.
	if z >= h.cockpitZ0 && z <= h.cockpitZ1 {
		fade := 0.06 * h.length
		d0 := mkykbClamp((z-h.cockpitZ0)/fade, 0, 1)
		d1 := mkykbClamp((h.cockpitZ1-z)/fade, 0, 1)
		e := mkykbMin(d0, d1)
		return e * e * (3.0 - 2.0*e)
	}
	// Fishing kayak also has a recessed rear tankwell behind the seat for the tackle crate.
	if h.style == "fishing" {
		twZ0 := -0.44 * h.length
		twZ1 := -0.26 * h.length
		if z >= twZ0 && z <= twZ1 {
			fade := 0.03 * h.length
			d0 := mkykbClamp((z-twZ0)/fade, 0, 1)
			d1 := mkykbClamp((twZ1-z)/fade, 0, 1)
			e := mkykbMin(d0, d1)
			return 0.68 * e * e * (3.0 - 2.0*e)
		}
	}
	return 0
}

func mkykbCapEnd(sm *mkykbSubmesh, lp, ls, dp, ds []mkykbVec3, isStern bool) {
	// Collect perimeter loop: keel -> stbd lower -> stbd deck -> crown -> port deck -> port lower.
	loop := make([]mkykbVec3, 0, len(ls)+len(ds)+len(dp)+len(lp))
	loop = append(loop, ls...)
	for k := 1; k < len(ds); k++ {
		loop = append(loop, ds[k])
	}
	for k := len(dp) - 2; k >= 0; k-- {
		loop = append(loop, dp[k])
	}
	for k := len(lp) - 2; k >= 1; k-- {
		loop = append(loop, lp[k])
	}
	if len(loop) < 3 {
		return
	}
	center := mkykbVec3{}
	for _, p := range loop {
		center = mkykbAdd(center, p)
	}
	center = mkykbScale(center, 1.0/float64(len(loop)))
	for i := 0; i < len(loop); i++ {
		p0 := loop[i]
		p1 := loop[(i+1)%len(loop)]
		if isStern {
			mkykbAddTri(sm, center, p1, p0)
		} else {
			mkykbAddTri(sm, center, p0, p1)
		}
	}
}

// ---------------------------------------------------------------------------
// 2. Cockpit Coaming Rim, Contoured Padded Seat & Backrest
// ---------------------------------------------------------------------------

func mkykbBuildCockpitAndSeat(h mkykbHullSpec, m mkykbMaterials) {
	if h.style == "fishing" {
		mkykbBuildFishingSeatAndFootwells(h, m)
		return
	}

	// Sit-inside cockpit coaming rim (teardrop/elliptical raised lip around opening).
	zCenter := 0.5 * (h.cockpitZ0 + h.cockpitZ1)
	zHalf := 0.48 * (h.cockpitZ1 - h.cockpitZ0)
	xHalf := h.cockpitHalf * 0.96

	const rimSegs = 28
	rimPts := make([]mkykbVec3, rimSegs+1)
	flangePts := make([]mkykbVec3, rimSegs+1)
	for i := 0; i <= rimSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(rimSegs)
		ca := math.Cos(a)
		sa := math.Sin(a)
		// Keyhole teardrop shape: slightly narrower forward.
		keyhole := 1.0 - 0.12*sa
		x := xHalf * ca * keyhole
		z := zCenter + zHalf*sa
		dy := h.deckSurfaceY(x, z)
		rimPts[i] = mkykbVec3{x, dy + 0.022*h.height, z}
		flangePts[i] = mkykbVec3{x * 1.06, dy + 0.055*h.height, z}
	}
	mkykbAddTube(m.trimRubber, rimPts, 0.022*h.height, 0.022*h.height, 8)
	mkykbAddTube(m.trimRubber, flangePts, 0.018*h.height, 0.018*h.height, 8)

	// Padded thigh braces tucked under forward port & starboard coaming.
	for _, side := range []float64{-1, 1} {
		bx := side * xHalf * 0.84
		bz := zCenter + zHalf*0.36
		by := h.deckSurfaceY(bx, bz) - 0.04*h.height
		mkykbAddBox(m.seatFoam, mkykbVec3{bx, by, bz}, mkykbVec3{0.07 * h.width, 0.05 * h.height, 0.16 * zHalf}, 0, side*0.18, 0)
	}

	// Contoured padded seat pan inside cockpit.
	seatZ := h.cockpitZ0 + 0.34*(h.cockpitZ1-h.cockpitZ0)
	seatU := seatZ / (0.5 * h.length)
	floorY := h.keelY(seatU) + 0.16*h.height
	seatW := xHalf * 1.48
	seatD := 0.34 * (h.cockpitZ1 - h.cockpitZ0)

	// Seat base cushion + raised front thigh bolster + side hip wings.
	mkykbAddBox(m.seatFoam, mkykbVec3{0, floorY + 0.03*h.height, seatZ}, mkykbVec3{seatW, 0.06 * h.height, seatD}, 0, 0, 0)
	mkykbAddCylinder(m.seatFoam,
		mkykbVec3{-seatW * 0.48, floorY + 0.045*h.height, seatZ + seatD*0.44},
		mkykbVec3{seatW * 0.48, floorY + 0.045*h.height, seatZ + seatD*0.44},
		0.035*h.height, 10, true)
	for _, side := range []float64{-1, 1} {
		// Side hip bolsters & aluminum seat hanger straps.
		mkykbAddBox(m.seatFoam,
			mkykbVec3{side * seatW * 0.46, floorY + 0.14*h.height, seatZ - seatD*0.05},
			mkykbVec3{0.05 * h.width, 0.18 * h.height, seatD * 0.78}, 0, 0, side*0.15)
		mkykbAddBox(m.hardwareMetal,
			mkykbVec3{side * seatW * 0.52, floorY + 0.24*h.height, seatZ},
			mkykbVec3{0.015 * h.width, 0.24 * h.height, 0.03 * h.width}, 0, 0, 0)
	}

	// Curved lumbar backrest pad + tension straps.
	backZ := seatZ - seatD*0.56
	backY := floorY + 0.30*h.height
	const backSegs = 8
	backPts := make([]mkykbVec3, backSegs+1)
	for i := 0; i <= backSegs; i++ {
		t := -1.0 + 2.0*float64(i)/float64(backSegs)
		bx := t * seatW * 0.46
		bz := backZ + 0.05*h.width*t*t
		backPts[i] = mkykbVec3{bx, backY, bz}
	}
	mkykbAddRibbon(m.seatFoam, backPts, 0.18*h.height, 0.035*h.width)

	// Tension cords connecting backrest to cockpit coaming sides.
	for _, side := range []float64{-1, 1} {
		p0 := mkykbVec3{side * seatW * 0.44, backY, backZ + 0.04*h.width}
		p1 := mkykbVec3{side * xHalf * 0.90, backY + 0.03*h.height, seatZ + seatD*0.20}
		mkykbAddCylinder(m.riggingCord, p0, p1, 0.006*h.width, 6, false)
	}

	// Internal footpegs on side tracks in forward cockpit footwell.
	footZ := h.cockpitZ1 - 0.18*(h.cockpitZ1-h.cockpitZ0)
	footY := floorY + 0.18*h.height
	for _, side := range []float64{-1, 1} {
		fx := side * xHalf * 0.78
		mkykbAddBox(m.hardwareMetal, mkykbVec3{fx, footY, footZ}, mkykbVec3{0.018 * h.width, 0.03 * h.height, 0.24 * (h.cockpitZ1 - h.cockpitZ0)}, 0, 0, 0)
		mkykbAddBox(m.trimRubber, mkykbVec3{fx - side*0.03*h.width, footY + 0.02*h.height, footZ + 0.02*h.length}, mkykbVec3{0.055 * h.width, 0.11 * h.height, 0.025 * h.width}, 0, 0, 0)
	}
}

func mkykbBuildFishingSeatAndFootwells(h mkykbHullSpec, m mkykbMaterials) {
	// Elevated aluminum-frame stadium fishing seat in the sit-on-top cockpit.
	seatZ := -0.10 * h.length
	seatU := seatZ / (0.5 * h.length)
	floorY := h.keelY(seatU) + 0.22*h.height
	seatW := 0.56 * h.width
	seatD := 0.42 * h.width
	frameR := 0.014 * h.width

	// Tubular aluminum side frames (port & starboard).
	for _, side := range []float64{-1, 1} {
		fx := side * seatW * 0.5
		// Bottom ski rail resting on cockpit deck.
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{fx, floorY + frameR, seatZ - seatD*0.48},
			mkykbVec3{fx, floorY + frameR, seatZ + seatD*0.48},
			frameR, 8, true)
		// Front & rear legs rising to seat pan height.
		seatY := floorY + 0.26*h.height
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{fx, floorY + frameR, seatZ + seatD*0.42},
			mkykbVec3{fx, seatY, seatZ + seatD*0.42},
			frameR, 8, true)
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{fx, floorY + frameR, seatZ - seatD*0.42},
			mkykbVec3{fx, seatY, seatZ - seatD*0.42},
			frameR, 8, true)
		// Seat pan side rail.
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{fx, seatY, seatZ - seatD*0.45},
			mkykbVec3{fx, seatY, seatZ + seatD*0.48},
			frameR, 8, true)
		// Reclined backrest upright frame.
		topBack := mkykbVec3{fx, seatY + 0.78*h.height, seatZ - seatD*0.64}
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{fx, seatY, seatZ - seatD*0.42},
			topBack,
			frameR, 8, true)
	}

	// Crossbars & contoured padded seat pan + slatted backrest.
	seatY := floorY + 0.26*h.height
	mkykbAddCylinder(m.hardwareMetal,
		mkykbVec3{-seatW * 0.5, seatY, seatZ + seatD*0.44},
		mkykbVec3{seatW * 0.5, seatY, seatZ + seatD*0.44},
		frameR, 8, true)
	mkykbAddCylinder(m.hardwareMetal,
		mkykbVec3{-seatW * 0.5, seatY + 0.78*h.height, seatZ - seatD*0.64},
		mkykbVec3{seatW * 0.5, seatY + 0.78*h.height, seatZ - seatD*0.64},
		frameR, 8, true)

	// Padded seat cushion & angled backrest cushion.
	mkykbAddBox(m.seatFoam,
		mkykbVec3{0, seatY + 0.025*h.height, seatZ + 0.02*seatD},
		mkykbVec3{seatW * 0.94, 0.075 * h.height, seatD * 0.90},
		-0.05, 0, 0)
	mkykbAddBox(m.seatFoam,
		mkykbVec3{0, seatY + 0.42*h.height, seatZ - seatD*0.52},
		mkykbVec3{seatW * 0.92, 0.68 * h.height, 0.065 * h.width},
		-0.24, 0, 0)

	// Molded footrest tracks & adjustable footpegs along forward footwell walls.
	footZ0 := 0.04 * h.length
	footZ1 := 0.26 * h.length
	footMidZ := 0.5 * (footZ0 + footZ1)
	footY := floorY + 0.22*h.height
	for _, side := range []float64{-1, 1} {
		fx := side * 0.34 * h.width
		// Aluminum slide track.
		mkykbAddBox(m.hardwareMetal,
			mkykbVec3{fx, footY, footMidZ},
			mkykbVec3{0.022 * h.width, 0.055 * h.height, footZ1 - footZ0},
			0, 0, 0)
		// Stepped rubber footrest notches along track.
		for step := 0; step < 4; step++ {
			sz := footZ0 + (footZ1-footZ0)*(float64(step)+0.5)/4.0
			mkykbAddBox(m.trimRubber,
				mkykbVec3{fx - side*0.022*h.width, footY, sz},
				mkykbVec3{0.036 * h.width, 0.09 * h.height, 0.035 * h.width},
				0, 0, 0)
		}
	}

	// Scupper drain grommets in footwell floor.
	for _, zFrac := range []float64{0.08, 0.20} {
		sz := zFrac * h.length
		sy := h.keelY(sz/(0.5*h.length)) + 0.16*h.height
		for _, side := range []float64{-1, 1} {
			mkykbAddCylinder(m.trimRubber,
				mkykbVec3{side * 0.16 * h.width, sy, sz},
				mkykbVec3{side * 0.16 * h.width, sy + 0.025*h.height, sz},
				0.028*h.width, 10, true)
		}
	}
}

// ---------------------------------------------------------------------------
// 3. Bow & Stern Carry Toggles and Bungee Deck Rigging
// ---------------------------------------------------------------------------

func mkykbBuildRiggingAndToggles(h mkykbHullSpec, rng *mkykbRNG, m mkykbMaterials) {
	// Bow (+Z) and stern (-Z) ergonomic carry toggles.
	for _, dir := range []float64{-1, 1} {
		tipZ := dir * 0.485 * h.length
		u := mkykbClamp(tipZ/(0.5*h.length), -1, 1)
		anchorY := h.deckCrownY(u) + 0.01*h.height

		// Deck pad-eye loop.
		mkykbAddBox(m.hardwareMetal, mkykbVec3{0, anchorY, tipZ - dir*0.02*h.length}, mkykbVec3{0.04 * h.width, 0.025 * h.height, 0.04 * h.width}, 0, 0, 0)

		// Short cord extending off bow/stern tip with slight seed-driven dangle angle.
		dangle := 0.12 + 0.14*rng.Float64()
		handlePos := mkykbVec3{
			(rng.Float64() - 0.5) * 0.02 * h.width,
			anchorY - dangle*h.height,
			tipZ + dir*0.045*h.length,
		}
		mkykbAddCylinder(m.riggingCord,
			mkykbVec3{0, anchorY, tipZ - dir*0.015*h.length},
			handlePos,
			0.007*h.width, 6, false)

		// Molded rubber T-bar carry handle.
		handleHalf := 0.085 * h.width
		mkykbAddCylinder(m.trimRubber,
			mkykbVec3{handlePos.x - handleHalf, handlePos.y, handlePos.z},
			mkykbVec3{handlePos.x + handleHalf, handlePos.y, handlePos.z},
			0.018*h.width, 8, true)
	}

	// Bungee deck rigging criss-cross lines on foredeck (and aft deck for touring/whitewater).
	foreZ0 := h.cockpitZ1 + 0.06*h.length
	foreZ1 := 0.40 * h.length
	if foreZ1 > foreZ0+0.08*h.length {
		mkykbAddBungeeGrid(h, m, foreZ0, foreZ1, 3)
	}

	if h.style != "fishing" {
		aftZ0 := -0.38 * h.length
		aftZ1 := h.cockpitZ0 - 0.06*h.length
		if aftZ1 > aftZ0+0.08*h.length {
			mkykbAddBungeeGrid(h, m, aftZ0, aftZ1, 2)
		}
	}
}

func mkykbAddBungeeGrid(h mkykbHullSpec, m mkykbMaterials, z0, z1 float64, bays int) {
	cordR := 0.006 * h.width
	clearY := 0.016 * h.height

	anchorsL := make([]mkykbVec3, bays+1)
	anchorsR := make([]mkykbVec3, bays+1)
	for i := 0; i <= bays; i++ {
		t := float64(i) / float64(bays)
		z := z0 + (z1-z0)*t
		u := mkykbClamp(z/(0.5*h.length), -1, 1)
		hb := h.halfBeam(u) * 0.72
		yl := h.deckSurfaceY(-hb, z) + clearY
		yr := h.deckSurfaceY(hb, z) + clearY
		anchorsL[i] = mkykbVec3{-hb, yl, z}
		anchorsR[i] = mkykbVec3{hb, yr, z}

		// Low-profile deck pad-eyes.
		mkykbAddBox(m.hardwareMetal, anchorsL[i], mkykbVec3{0.025 * h.width, 0.02 * h.height, 0.025 * h.width}, 0, 0, 0)
		mkykbAddBox(m.hardwareMetal, anchorsR[i], mkykbVec3{0.025 * h.width, 0.02 * h.height, 0.025 * h.width}, 0, 0, 0)
	}

	// Longitudinal side cords + diagonal X-bungees hugging the deck camber.
	for i := 0; i < bays; i++ {
		mkykbAddDeckCord(h, m.riggingCord, anchorsL[i], anchorsL[i+1], cordR, clearY)
		mkykbAddDeckCord(h, m.riggingCord, anchorsR[i], anchorsR[i+1], cordR, clearY)
		mkykbAddDeckCord(h, m.riggingCord, anchorsL[i], anchorsR[i+1], cordR, clearY)
		mkykbAddDeckCord(h, m.riggingCord, anchorsR[i], anchorsL[i+1], cordR, clearY)
	}
	// Transverse end cords.
	mkykbAddDeckCord(h, m.riggingCord, anchorsL[0], anchorsR[0], cordR, clearY)
	mkykbAddDeckCord(h, m.riggingCord, anchorsL[bays], anchorsR[bays], cordR, clearY)
}

func mkykbAddDeckCord(h mkykbHullSpec, sm *mkykbSubmesh, a, b mkykbVec3, r, clearY float64) {
	const steps = 6
	pts := make([]mkykbVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := a.x + (b.x-a.x)*t
		z := a.z + (b.z-a.z)*t
		y := h.deckSurfaceY(x, z) + clearY
		pts[i] = mkykbVec3{x, y, z}
	}
	mkykbAddTube(sm, pts, r, r, 6)
}

// ---------------------------------------------------------------------------
// 4. Style-Specific Signature Details
// ---------------------------------------------------------------------------

// Touring sea kayak: watertight bow/stern/day hatch covers, perimeter lines & flip-up stern rudder.
func mkykbBuildTouringDetails(h mkykbHullSpec, rng *mkykbRNG, m mkykbMaterials) {
	// Fore watertight oval hatch cover.
	mkykbAddHatchCover(h, m, 0.25*h.length, 0.22*h.width, 0.085*h.length)
	// Aft watertight oval hatch cover.
	mkykbAddHatchCover(h, m, -0.29*h.length, 0.24*h.width, 0.095*h.length)
	// Small round day-hatch right behind cockpit.
	mkykbAddHatchCover(h, m, h.cockpitZ0-0.055*h.length, 0.14*h.width, 0.032*h.length)

	// Perimeter safety deck lines along port & starboard sheer.
	const lineSegs = 12
	for _, side := range []float64{-1, 1} {
		pts := make([]mkykbVec3, lineSegs+1)
		for i := 0; i <= lineSegs; i++ {
			u := -0.82 + 1.64*float64(i)/float64(lineSegs)
			z := u * 0.5 * h.length
			x := side * h.halfBeam(u) * 0.94
			y := h.sheerY(u) + 0.03*h.height
			pts[i] = mkykbVec3{x, y, z}
		}
		mkykbAddTube(m.riggingCord, pts, 0.005*h.width, 0.005*h.width, 5)
	}

	// Flip-up stern rudder assembly at Z = -L/2.
	sternZ := -0.50 * h.length
	sternY := h.sheerY(-1.0)
	// Stainless gudgeon mounting bracket.
	mkykbAddBox(m.hardwareMetal,
		mkykbVec3{0, sternY, sternZ - 0.015*h.length},
		mkykbVec3{0.05 * h.width, 0.14 * h.height, 0.04 * h.length},
		0, 0, 0)
	// Pivoting rudder housing yoke.
	pivot := mkykbVec3{0, sternY + 0.04*h.height, sternZ - 0.032*h.length}
	mkykbAddCylinder(m.hardwareMetal,
		mkykbVec3{pivot.x, pivot.y - 0.08*h.height, pivot.z},
		mkykbVec3{pivot.x, pivot.y + 0.08*h.height, pivot.z},
		0.022*h.width, 8, true)

	// Hydrofoil rudder blade (partially deployed / angled back so it stays above keel Y=0).
	rudderTilt := 0.28 + 0.12*rng.Float64()
	bladeLen := 0.62 * h.height
	bladeChord := 0.18 * h.width
	bladeCenter := mkykbVec3{
		0,
		pivot.y - 0.26*h.height,
		pivot.z - 0.50*bladeLen*math.Sin(rudderTilt) - 0.04*h.width,
	}
	mkykbAddBox(m.accentGear, bladeCenter, mkykbVec3{0.018 * h.width, bladeLen, bladeChord}, -rudderTilt, 0, 0)

	// Rudder steering crossbar & twin control cables into stern deck fairleads.
	mkykbAddCylinder(m.hardwareMetal,
		mkykbVec3{-0.09 * h.width, pivot.y + 0.04*h.height, pivot.z},
		mkykbVec3{0.09 * h.width, pivot.y + 0.04*h.height, pivot.z},
		0.008*h.width, 6, true)
	for _, side := range []float64{-1, 1} {
		fairZ := -0.40 * h.length
		fairX := side * h.halfBeam(-0.80) * 0.72
		fairY := h.deckSurfaceY(fairX, fairZ) + 0.015*h.height
		mkykbAddCylinder(m.riggingCord,
			mkykbVec3{side * 0.08 * h.width, pivot.y + 0.04*h.height, pivot.z},
			mkykbVec3{fairX, fairY, fairZ},
			0.0045*h.width, 5, false)
	}
}

func mkykbAddHatchCover(h mkykbHullSpec, m mkykbMaterials, cz, rx, rz float64) {
	u := mkykbClamp(cz/(0.5*h.length), -1, 1)
	hb := h.halfBeam(u)
	if rx > hb*0.72 {
		rx = hb * 0.72
	}
	const segs = 18
	rimPts := make([]mkykbVec3, segs+1)
	domePts := make([]mkykbVec3, segs)
	centerY := h.deckSurfaceY(0, cz) + 0.055*h.height

	for i := 0; i <= segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		x := rx * math.Cos(a)
		z := cz + rz*math.Sin(a)
		y := h.deckSurfaceY(x, z) + 0.025*h.height
		rimPts[i] = mkykbVec3{x, y, z}
		if i < segs {
			domePts[i] = mkykbVec3{x * 0.94, y + 0.022*h.height, z}
		}
	}
	mkykbAddTube(m.trimRubber, rimPts, 0.014*h.height, 0.014*h.height, 6)

	// Domed rubber cover cap.
	apex := mkykbVec3{0, centerY, cz}
	for i := 0; i < segs; i++ {
		p0 := domePts[i]
		p1 := domePts[(i+1)%segs]
		mkykbAddTri(m.trimRubber, apex, p1, p0)
	}

	// Cross-strap buckle tabs.
	mkykbAddBox(m.accentGear, mkykbVec3{0, centerY + 0.006*h.height, cz}, mkykbVec3{rx * 1.85, 0.012 * h.height, 0.03 * h.width}, 0, 0, 0)
}

// Whitewater playboat kayak: heavy-duty rescue grab handles, armored bow/stern bumper & deck ridge.
func mkykbBuildWhitewaterDetails(h mkykbHullSpec, rng *mkykbRNG, m mkykbMaterials) {
	// 4 heavy-duty anodized rescue grab handles (2 fore, 2 aft of cockpit).
	handleSpecs := []struct {
		z    float64
		xOff float64
	}{
		{h.cockpitZ1 + 0.06*h.length, -0.24 * h.width},
		{h.cockpitZ1 + 0.06*h.length, 0.24 * h.width},
		{h.cockpitZ0 - 0.07*h.length, -0.22 * h.width},
		{h.cockpitZ0 - 0.07*h.length, 0.22 * h.width},
	}
	for _, hs := range handleSpecs {
		y0 := h.deckSurfaceY(hs.xOff, hs.z-0.045*h.length)
		y1 := h.deckSurfaceY(hs.xOff, hs.z+0.045*h.length)
		topY := math.Max(y0, y1) + 0.085*h.height
		pA := mkykbVec3{hs.xOff, y0, hs.z - 0.045*h.length}
		pB := mkykbVec3{hs.xOff, topY, hs.z - 0.032*h.length}
		pC := mkykbVec3{hs.xOff, topY, hs.z + 0.032*h.length}
		pD := mkykbVec3{hs.xOff, y1, hs.z + 0.045*h.length}
		mkykbAddTube(m.hardwareMetal, []mkykbVec3{pA, pB, pC, pD}, 0.014*h.width, 0.014*h.width, 7)
		// Colored rubber grip sleeve on center bar.
		mkykbAddCylinder(m.accentGear, pB, pC, 0.020*h.width, 8, true)
	}

	// Protective wrap-around bow & stern skid bumpers with rivet studs.
	for _, dir := range []float64{-1, 1} {
		tipZ := dir * 0.495 * h.length
		u := dir * 0.96
		by := 0.5 * (h.keelY(u) + h.deckCrownY(u))
		bumpW := h.halfBeam(u)*2.3 + 0.04*h.width
		bumpH := (h.deckCrownY(u)-h.keelY(u))*1.12 + 0.05*h.height
		bumpD := 0.075 * h.length
		mkykbAddBox(m.accentGear, mkykbVec3{0, by, tipZ - dir*0.015*h.length}, mkykbVec3{bumpW, bumpH, bumpD}, dir*0.18, 0, 0)
		// Inner rubber shock collar.
		mkykbAddBox(m.trimRubber, mkykbVec3{0, by, tipZ - dir*0.045*h.length}, mkykbVec3{bumpW * 1.04, bumpH * 0.85, 0.025 * h.length}, dir*0.14, 0, 0)
		// Rivet studs on port & starboard bumper flanks.
		for _, side := range []float64{-1, 1} {
			mkykbAddCylinder(m.hardwareMetal,
				mkykbVec3{side * bumpW * 0.48, by + 0.01*h.height, tipZ - dir*0.02*h.length},
				mkykbVec3{side * bumpW * 0.56, by + 0.01*h.height, tipZ - dir*0.02*h.length},
				0.011*h.width, 6, true)
		}
	}

	// Sculpted center foredeck drainage spine ridge.
	spinePts := make([]mkykbVec3, 6)
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		z := (h.cockpitZ1 + 0.04*h.length) + t*(0.42*h.length-(h.cockpitZ1+0.04*h.length))
		y := h.deckSurfaceY(0, z) + 0.022*h.height*(1.0-0.4*t) + 0.004*h.height*rng.Float64()
		spinePts[i] = mkykbVec3{0, y, z}
	}
	mkykbAddTube(m.trimRubber, spinePts, 0.016*h.width, 0.009*h.width, 6)
}

// Sit-on-top fishing kayak: recessed rod holders, rear tackle crate, gear tracks & center console.
func mkykbBuildFishingDetails(h mkykbHullSpec, rng *mkykbRNG, m mkykbMaterials) {
	// 2 flush-mount angled rod holders behind the seat (port & starboard).
	for _, side := range []float64{-1, 1} {
		rz := -0.23 * h.length
		u := rz / (0.5 * h.length)
		rx := side * h.halfBeam(u) * 0.72
		ry := h.deckSurfaceY(rx, rz)
		base := mkykbVec3{rx, ry - 0.04*h.height, rz}
		top := mkykbVec3{rx + side*0.07*h.width, ry + 0.24*h.height, rz - 0.06*h.width}
		mkykbAddCylinder(m.trimRubber, base, top, 0.028*h.width, 10, true)
		// Flush deck mounting flange.
		mkykbAddCylinder(m.hardwareMetal,
			mkykbVec3{rx, ry - 0.005*h.height, rz},
			mkykbVec3{rx, ry + 0.025*h.height, rz},
			0.044*h.width, 10, true)
	}

	// Slotted aluminum accessory gear tracks along both forward gunwales + 1 rail-mounted rod holder.
	trackZ0 := 0.04 * h.length
	trackZ1 := 0.24 * h.length
	trackMidZ := 0.5 * (trackZ0 + trackZ1)
	for _, side := range []float64{-1, 1} {
		u := trackMidZ / (0.5 * h.length)
		tx := side * h.halfBeam(u) * 0.84
		ty := h.deckSurfaceY(tx, trackMidZ) + 0.018*h.height
		mkykbAddBox(m.hardwareMetal, mkykbVec3{tx, ty, trackMidZ}, mkykbVec3{0.032 * h.width, 0.022 * h.height, trackZ1 - trackZ0}, 0, 0, 0)
	}
	// Forward swivel rod holder mounted on port gear track.
	fRodZ := 0.14 * h.length
	fRodX := -h.halfBeam(fRodZ/(0.5*h.length)) * 0.84
	fRodY := h.deckSurfaceY(fRodX, fRodZ) + 0.03*h.height
	mkykbAddCylinder(m.hardwareMetal, mkykbVec3{fRodX, fRodY, fRodZ}, mkykbVec3{fRodX, fRodY + 0.14*h.height, fRodZ}, 0.018*h.width, 8, true)
	mkykbAddCylinder(m.trimRubber,
		mkykbVec3{fRodX, fRodY + 0.12*h.height, fRodZ - 0.04*h.width},
		mkykbVec3{fRodX - 0.04*h.width, fRodY + 0.28*h.height, fRodZ + 0.12*h.width},
		0.026*h.width, 10, true)

	// Center dry-storage console hatch between footwells.
	conZ := 0.15 * h.length
	conY := h.keelY(conZ/(0.5*h.length)) + 0.26*h.height
	mkykbAddBox(m.trimRubber, mkykbVec3{0, conY, conZ}, mkykbVec3{0.18 * h.width, 0.10 * h.height, 0.18 * h.length}, 0, 0, 0)
	mkykbAddBox(m.hardwareMetal, mkykbVec3{0, conY + 0.055*h.height, conZ + 0.06*h.length}, mkykbVec3{0.05 * h.width, 0.018 * h.height, 0.03 * h.width}, 0, 0, 0)

	// Rear tankwell tackle crate with vertical rod tubes & retention bungees.
	crateZ := -0.35 * h.length
	crateU := crateZ / (0.5 * h.length)
	crateFloor := h.keelY(crateU) + 0.20*h.height
	crateW := 0.44 * h.width
	crateH := 0.62 * h.height
	crateD := 0.14 * h.length
	crateYaw := (rng.Float64() - 0.5) * 0.06

	// Main molded crate body + recessed top lid rim.
	mkykbAddBox(m.accentGear, mkykbVec3{0, crateFloor + 0.5*crateH, crateZ}, mkykbVec3{crateW, crateH, crateD}, 0, crateYaw, 0)
	mkykbAddBox(m.trimRubber, mkykbVec3{0, crateFloor + crateH + 0.025*h.height, crateZ}, mkykbVec3{crateW * 1.03, 0.05 * h.height, crateD * 1.03}, 0, crateYaw, 0)
	// Lid latches.
	for _, side := range []float64{-1, 1} {
		mkykbAddBox(m.hardwareMetal, mkykbVec3{side * crateW * 0.30, crateFloor + crateH, crateZ + crateD*0.51}, mkykbVec3{0.04 * h.width, 0.06 * h.height, 0.02 * h.width}, 0, 0, 0)
	}
	// 3 vertical tackle-crate rod holder tubes on rear crate face.
	for _, offset := range []float64{-0.32, 0.0, 0.32} {
		tx := offset * crateW
		tz := crateZ - crateD*0.56
		mkykbAddCylinder(m.trimRubber,
			mkykbVec3{tx, crateFloor + 0.10*crateH, tz},
			mkykbVec3{tx, crateFloor + 1.06*crateH, tz},
			0.026*h.width, 8, true)
	}
	// Diagonal tankwell retention bungees over the crate.
	for _, side := range []float64{-1, 1} {
		gunX := side * h.halfBeam(crateU) * 0.78
		gunY := h.deckSurfaceY(gunX, crateZ) + 0.015*h.height
		topPt := mkykbVec3{side * crateW * 0.46, crateFloor + crateH + 0.05*h.height, crateZ}
		mkykbAddCylinder(m.riggingCord, mkykbVec3{gunX, gunY, crateZ + crateD*0.42}, topPt, 0.006*h.width, 6, false)
		mkykbAddCylinder(m.riggingCord, mkykbVec3{gunX, gunY, crateZ - crateD*0.42}, topPt, 0.006*h.width, 6, false)
	}
}

// ---------------------------------------------------------------------------
// 5. Optional Stowed Double-Bladed Feathered Paddle
// ---------------------------------------------------------------------------

func mkykbBuildPaddle(h mkykbHullSpec, rng *mkykbRNG, m mkykbMaterials) {
	// Stow paddle along the starboard side deck, angled gently to follow hull sheer.
	paddleLen := mkykbClamp(h.length*0.56, 1.85, 2.35)
	if h.style == "whitewater" {
		paddleLen = mkykbClamp(h.length*0.80, 1.75, 2.05)
	}

	midZ := 0.05*h.length + (rng.Float64()-0.5)*0.03*h.length
	z0 := midZ - 0.5*paddleLen
	z1 := midZ + 0.5*paddleLen

	u0 := mkykbClamp(z0/(0.5*h.length), -0.95, 0.95)
	u1 := mkykbClamp(z1/(0.5*h.length), -0.95, 0.95)
	uMid := mkykbClamp(midZ/(0.5*h.length), -0.95, 0.95)

	xMid := h.halfBeam(uMid) * 0.88
	x0 := xMid - 0.04*h.width
	x1 := xMid - 0.06*h.width

	shaftR := 0.015 * mkykbClamp(h.width/0.65, 0.8, 1.3)
	yBase := math.Max(h.deckSurfaceY(xMid, midZ), math.Max(h.sheerY(u0), h.sheerY(u1))) + 0.14*h.height

	pStart := mkykbVec3{x0, yBase, z0}
	pEnd := mkykbVec3{x1, yBase + 0.04*h.height, z1}
	dir := mkykbNormalizeVec(mkykbSub(pEnd, pStart))

	// Main aluminum/carbon two-piece shaft (between blade necks).
	bladeLen := 0.21 * paddleLen
	shaftA := mkykbAdd(pStart, mkykbScale(dir, bladeLen*0.85))
	shaftB := mkykbAdd(pEnd, mkykbScale(dir, -bladeLen*0.85))
	mkykbAddCylinder(m.hardwareMetal, shaftA, shaftB, shaftR, 10, true)

	// Center ferrule coupler sleeve.
	midPt := mkykbScale(mkykbAdd(pStart, pEnd), 0.5)
	mkykbAddCylinder(m.trimRubber,
		mkykbAdd(midPt, mkykbScale(dir, -0.055*paddleLen)),
		mkykbAdd(midPt, mkykbScale(dir, 0.055*paddleLen)),
		shaftR*1.28, 10, true)

	// Twin molded rubber drip rings near each blade neck.
	for _, frac := range []float64{0.24, 0.76} {
		dp := mkykbAdd(pStart, mkykbScale(dir, frac*paddleLen))
		mkykbAddCylinder(m.trimRubber,
			mkykbAdd(dp, mkykbScale(dir, -0.012)),
			mkykbAdd(dp, mkykbScale(dir, 0.012)),
			shaftR*2.15, 10, true)
	}

	// Two asymmetric feathered dihedral blades (60-degree feather offset between ends).
	bladeW := 0.16 * mkykbClamp(h.width/0.65, 0.85, 1.25)
	featherRad := (60.0 + (rng.Float64()-0.5)*6.0) * math.Pi / 180.0
	mkykbAddPaddleBlade(m.paddleBlade, pStart, dir, bladeLen, bladeW, 0.010, 0.35)
	mkykbAddPaddleBlade(m.paddleBlade, pEnd, mkykbScale(dir, -1), bladeLen, bladeW, 0.010, 0.35+featherRad)

	// Paddle-park deck clip & bungee loop holding shaft to starboard gunwale.
	for _, frac := range []float64{0.36, 0.64} {
		clipPt := mkykbAdd(pStart, mkykbScale(dir, frac*paddleLen))
		deckY := h.deckSurfaceY(clipPt.x*0.92, clipPt.z)
		mkykbAddCylinder(m.riggingCord,
			mkykbVec3{clipPt.x * 0.90, deckY, clipPt.z},
			clipPt,
			0.006*h.width, 6, false)
		mkykbAddBox(m.trimRubber,
			mkykbVec3{clipPt.x * 0.90, deckY + 0.012*h.height, clipPt.z},
			mkykbVec3{0.03 * h.width, 0.025 * h.height, 0.03 * h.width},
			0, 0, 0)
	}
}

// mkykbAddPaddleBlade lofts a sculpted asymmetric kayak paddle blade starting at tip and extending along inwardDir.
func mkykbAddPaddleBlade(sm *mkykbSubmesh, tip, inwardDir mkykbVec3, length, maxWidth, thickness, rollAngle float64) {
	fwd := mkykbNormalizeVec(inwardDir)
	ref := mkykbVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.9 {
		ref = mkykbVec3{1, 0, 0}
	}
	rawRight := mkykbNormalizeVec(mkykbCross(fwd, ref))
	rawUp := mkykbNormalizeVec(mkykbCross(rawRight, fwd))

	// Apply feather roll around shaft axis.
	cr, sr := math.Cos(rollAngle), math.Sin(rollAngle)
	right := mkykbAdd(mkykbScale(rawRight, cr), mkykbScale(rawUp, sr))
	up := mkykbAdd(mkykbScale(rawRight, -sr), mkykbScale(rawUp, cr))

	const stations = 7
	// Each station has 4 perimeter points: (+right edge, +up spine, -right edge, -up spine).
	rings := make([][4]mkykbVec3, stations+1)
	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations) // 0 = blade tip, 1 = shaft neck
		// Asymmetric tear-drop blade width profile.
		var wFrac float64
		if t < 0.72 {
			wFrac = math.Sin((t / 0.72) * 0.75 * math.Pi)
		} else {
			s := (t - 0.72) / 0.28
			wFrac = 0.707*(1.0-s) + 0.14*s
		}
		if i == 0 {
			wFrac = 0.12
		}
		hw := 0.5 * maxWidth * wFrac
		ht := 0.5 * thickness * (0.55 + 0.65*t)
		// Slight spoon scoop along blade face.
		scoop := 0.012 * math.Sin(t*math.Pi)
		center := mkykbAdd(tip, mkykbScale(fwd, t*length))
		center = mkykbAdd(center, mkykbScale(up, scoop))

		// Asymmetric offset (wider on upper edge of asymmetric touring/river blade).
		asym := 0.08 * maxWidth * wFrac
		rings[i][0] = mkykbAdd(center, mkykbScale(right, hw+asym))
		rings[i][1] = mkykbAdd(center, mkykbScale(up, ht))
		rings[i][2] = mkykbAdd(center, mkykbScale(right, -hw+asym))
		rings[i][3] = mkykbAdd(center, mkykbScale(up, -ht))
	}

	for i := 0; i < stations; i++ {
		for s := 0; s < 4; s++ {
			sn := (s + 1) % 4
			mkykbAddQuad(sm, rings[i][s], rings[i][sn], rings[i+1][sn], rings[i+1][s])
		}
	}
	// Cap tip & neck.
	mkykbAddQuad(sm, rings[0][0], rings[0][3], rings[0][2], rings[0][1])
	mkykbAddQuad(sm, rings[stations][0], rings[stations][1], rings[stations][2], rings[stations][3])
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

func mkykbAddBox(sm *mkykbSubmesh, center, size mkykbVec3, rx, ry, rz float64) {
	hx, hy, hz := 0.5*size.x, 0.5*size.y, 0.5*size.z
	corners := [8]mkykbVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i, c := range corners {
		corners[i] = mkykbAdd(center, mkykbRotateEuler(c, rx, ry, rz))
	}
	// 6 faces with outward CCW winding.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		mkykbAddQuad(sm, corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

func mkykbAddCylinder(sm *mkykbSubmesh, a, b mkykbVec3, r float64, segs int, capped bool) {
	if segs < 3 || r <= 1e-6 {
		return
	}
	axis := mkykbSub(b, a)
	if mkykbLen(axis) < 1e-6 {
		return
	}
	fwd := mkykbNormalizeVec(axis)
	ref := mkykbVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		ref = mkykbVec3{1, 0, 0}
	}
	right := mkykbNormalizeVec(mkykbCross(fwd, ref))
	up := mkykbNormalizeVec(mkykbCross(right, fwd))

	ringA := make([]mkykbVec3, segs)
	ringB := make([]mkykbVec3, segs)
	for s := 0; s < segs; s++ {
		ang := 2.0 * math.Pi * float64(s) / float64(segs)
		off := mkykbAdd(mkykbScale(right, math.Cos(ang)*r), mkykbScale(up, math.Sin(ang)*r))
		ringA[s] = mkykbAdd(a, off)
		ringB[s] = mkykbAdd(b, off)
	}

	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		mkykbAddQuad(sm, ringA[s], ringA[sn], ringB[sn], ringB[s])
	}
	if capped {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			mkykbAddTri(sm, a, ringA[sn], ringA[s])
			mkykbAddTri(sm, b, ringB[s], ringB[sn])
		}
	}
}

func mkykbAddTube(sm *mkykbSubmesh, pts []mkykbVec3, rStart, rEnd float64, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	rings := make([][]mkykbVec3, len(pts))
	for i, p := range pts {
		var tangent mkykbVec3
		if i == 0 {
			tangent = mkykbSub(pts[1], pts[0])
		} else if i == len(pts)-1 {
			tangent = mkykbSub(pts[i], pts[i-1])
		} else {
			tangent = mkykbSub(pts[i+1], pts[i-1])
		}
		fwd := mkykbNormalizeVec(tangent)
		ref := mkykbVec3{0, 1, 0}
		if math.Abs(fwd.y) > 0.92 {
			ref = mkykbVec3{1, 0, 0}
		}
		right := mkykbNormalizeVec(mkykbCross(fwd, ref))
		up := mkykbNormalizeVec(mkykbCross(right, fwd))

		t := float64(i) / float64(len(pts)-1)
		r := rStart + (rEnd-rStart)*t
		ring := make([]mkykbVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			off := mkykbAdd(mkykbScale(right, math.Cos(a)*r), mkykbScale(up, math.Sin(a)*r))
			ring[s] = mkykbAdd(p, off)
		}
		rings[i] = ring
	}

	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			mkykbAddQuad(sm, r0[s], r1[s], r1[sn], r0[sn])
		}
	}
}

// mkykbAddRibbon extrudes a curved band (used for lumbar backrest cushion).
func mkykbAddRibbon(sm *mkykbSubmesh, pts []mkykbVec3, height, thickness float64) {
	if len(pts) < 2 {
		return
	}
	hh := 0.5 * height
	ht := 0.5 * thickness
	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dir := mkykbNormalizeVec(mkykbSub(p1, p0))
		// Normal in XZ plane.
		nrm := mkykbNormalizeVec(mkykbVec3{-dir.z, 0, dir.x})
		f0b := mkykbAdd(mkykbAdd(p0, mkykbVec3{0, -hh, 0}), mkykbScale(nrm, ht))
		f1b := mkykbAdd(mkykbAdd(p1, mkykbVec3{0, -hh, 0}), mkykbScale(nrm, ht))
		f1t := mkykbAdd(mkykbAdd(p1, mkykbVec3{0, hh, 0}), mkykbScale(nrm, ht))
		f0t := mkykbAdd(mkykbAdd(p0, mkykbVec3{0, hh, 0}), mkykbScale(nrm, ht))

		b0b := mkykbAdd(mkykbAdd(p0, mkykbVec3{0, -hh, 0}), mkykbScale(nrm, -ht))
		b1b := mkykbAdd(mkykbAdd(p1, mkykbVec3{0, -hh, 0}), mkykbScale(nrm, -ht))
		b1t := mkykbAdd(mkykbAdd(p1, mkykbVec3{0, hh, 0}), mkykbScale(nrm, -ht))
		b0t := mkykbAdd(mkykbAdd(p0, mkykbVec3{0, hh, 0}), mkykbScale(nrm, -ht))

		mkykbAddQuad(sm, f0b, f1b, f1t, f0t)
		mkykbAddQuad(sm, b1b, b0b, b0t, b1t)
		mkykbAddQuad(sm, f0t, f1t, b1t, b0t)
		mkykbAddQuad(sm, b0b, b1b, f1b, f0b)
		if i == 0 {
			mkykbAddQuad(sm, b0b, f0b, f0t, b0t)
		}
		if i == len(pts)-2 {
			mkykbAddQuad(sm, f1b, b1b, b1t, f1t)
		}
	}
}

func mkykbAddQuad(sm *mkykbSubmesh, a, b, c, d mkykbVec3) {
	nx, ny, nz := mkykbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	uLen := float32(mkykbLen(mkykbSub(b, a)))
	vLen := float32(mkykbLen(mkykbSub(d, a)))
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uLen, Y: 0},
		math3d.Vec2{X: uLen, Y: vLen},
		math3d.Vec2{X: 0, Y: vLen},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mkykbAddTri(sm *mkykbSubmesh, a, b, c mkykbVec3) {
	nx, ny, nz := mkykbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and IO Helpers
// ---------------------------------------------------------------------------

func mkykbAdd(a, b mkykbVec3) mkykbVec3           { return mkykbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mkykbSub(a, b mkykbVec3) mkykbVec3           { return mkykbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mkykbScale(a mkykbVec3, s float64) mkykbVec3 { return mkykbVec3{a.x * s, a.y * s, a.z * s} }
func mkykbLen(a mkykbVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mkykbCross(a, b mkykbVec3) mkykbVec3 {
	return mkykbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mkykbRotateEuler(v mkykbVec3, rx, ry, rz float64) mkykbVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mkykbVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mkykbVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mkykbVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func mkykbNormalizeVec(v mkykbVec3) mkykbVec3 {
	nx, ny, nz := mkykbNormalize3(v.x, v.y, v.z)
	return mkykbVec3{nx, ny, nz}
}

func mkykbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mkykbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mkykbNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mkykbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mkykbMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func mkykbHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mkykbSRGBToLinear(float64(r) / 255.0),
		mkykbSRGBToLinear(float64(g) / 255.0),
		mkykbSRGBToLinear(float64(b) / 255.0),
	}
}

func mkykbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mkykbVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mkykbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mkykbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mkykbRNG is a deterministic xorshift64* PRNG.
type mkykbRNG struct {
	state uint64
}

func mkykbNewRNG(seed int64) *mkykbRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mkykbRNG{state: s}
}

func (r *mkykbRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mkykbRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mkykbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshkayakboat-*.tmp")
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
