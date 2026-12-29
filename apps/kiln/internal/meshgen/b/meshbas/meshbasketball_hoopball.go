package meshbas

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

// mhpblCommand builds the padded-arena, slatted-street and yard styles of kiln gen mesh basketball, the models kiln gen mesh hoopball made before it was merged into basketball.
var mhpblCommand = &clikit.Command{
	Name:   "meshbasketball",
	Define: mhpblDefine,
}

const (
	mhpblStyleArena  = "arena"
	mhpblStyleStreet = "street"
	mhpblStyleYard   = "yard"

	mhpblDefaultStyle = mhpblStyleArena
	mhpblDefaultSeed  = int64(1)
	mhpblCylSegs      = 12
)

type mhpblOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Ball   bool
	Lit    bool
	Seed   int64
}

type mhpblReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ball      bool       `json:"ball"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhpblResult struct {
	clikit.Result
	mhpblReport
}

func mhpblDefaultOptions() mhpblOptions {
	return mhpblOptions{
		Style:  mhpblDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Ball:   true,
		Lit:    true,
		Seed:   mhpblDefaultSeed,
	}
}

func mhpblStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case mhpblStyleStreet:
		return 1.37, 1.85, 3.95
	case mhpblStyleYard:
		return 1.32, 1.25, 3.85
	default: // arena
		return 1.83, 3.20, 4.45
	}
}

func mhpblValidStyle(style string) bool {
	switch style {
	case mhpblStyleArena, mhpblStyleStreet, mhpblStyleYard:
		return true
	default:
		return false
	}
}

func mhpblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mhpblDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ball    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "basketball hoop `style`: arena, street, or yard")
	fs.Float64Var(&width, "width", defaults.Width, "backboard `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "stanchion reach `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall hoop `height` in meters (0 uses style default)")
	fs.BoolVar(&ball, "ball", defaults.Ball, "include a pebbled orange basketball resting beside the base")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate red LED shot-clock digits and backboard perimeter buzzer strip on arena")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for net drape and basketball placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh basketball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh basketball needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhpblValidStyle(style) {
			return clikit.Usagef("-style must be arena, street, or yard, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mhpblOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Ball:   ball,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhpblWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhpblResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbasketball"},
			mhpblReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, ball=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ball, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Materials & Rig
// -----------------------------------------------------------------------------

type mhpblMaterialSpec struct {
	name         string
	baseColor    [3]float64
	alpha        float64
	metallic     float32
	roughness    float32
	emissive     [3]float64
	transmission float32
	ior          float32
	alphaBlend   bool
	doubleSided  bool
}

type mhpblRig struct {
	steelDark      *mhpblMesh
	steelGalv      *mhpblMesh
	chrome         *mhpblMesh
	padFoam        *mhpblMesh
	concrete       *mhpblMesh
	rubber         *mhpblMesh
	backboardGlass *mhpblMesh
	backboardSolid *mhpblMesh
	woodTrim       *mhpblMesh
	rimOrange      *mhpblMesh
	netWhite       *mhpblMesh
	netChain       *mhpblMesh
	ballOrange     *mhpblMesh
	ledRedLit      *mhpblMesh
	ledRedOff      *mhpblMesh
}

func mhpblNewRig() *mhpblRig {
	return &mhpblRig{
		steelDark:      &mhpblMesh{},
		steelGalv:      &mhpblMesh{},
		chrome:         &mhpblMesh{},
		padFoam:        &mhpblMesh{},
		concrete:       &mhpblMesh{},
		rubber:         &mhpblMesh{},
		backboardGlass: &mhpblMesh{},
		backboardSolid: &mhpblMesh{},
		woodTrim:       &mhpblMesh{},
		rimOrange:      &mhpblMesh{},
		netWhite:       &mhpblMesh{},
		netChain:       &mhpblMesh{},
		ballOrange:     &mhpblMesh{},
		ledRedLit:      &mhpblMesh{},
		ledRedOff:      &mhpblMesh{},
	}
}

func mhpblMaterialSlots(rig *mhpblRig, style string) []struct {
	mesh *mhpblMesh
	spec mhpblMaterialSpec
} {
	steelDarkSpec := mhpblMaterialSpec{
		name:      "powder_coated_steel",
		baseColor: mhpblRGB(0x20, 0x23, 0x28),
		alpha:     1.0,
		metallic:  0.72,
		roughness: 0.42,
	}
	padFoamSpec := mhpblMaterialSpec{
		name:      "arena_stanchion_padding",
		baseColor: mhpblRGB(0x18, 0x2a, 0x4c),
		alpha:     1.0,
		metallic:  0.0,
		roughness: 0.78,
	}
	backboardSolidSpec := mhpblMaterialSpec{
		name:      "backboard_white_paint",
		baseColor: mhpblRGB(0xf2, 0xf4, 0xf6),
		alpha:     1.0,
		metallic:  0.0,
		roughness: 0.44,
	}
	netWhiteSpec := mhpblMaterialSpec{
		name:      "woven_nylon_net",
		baseColor: mhpblRGB(0xf4, 0xf2, 0xec),
		alpha:     1.0,
		metallic:  0.0,
		roughness: 0.88,
	}

	switch style {
	case mhpblStyleStreet:
		padFoamSpec = mhpblMaterialSpec{
			name:      "park_pole_pad",
			baseColor: mhpblRGB(0x25, 0x2a, 0x30),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.84,
		}
		backboardSolidSpec = mhpblMaterialSpec{
			name:      "perforated_white_steel",
			baseColor: mhpblRGB(0xe2, 0xe4, 0xe6),
			alpha:     1.0,
			metallic:  0.28,
			roughness: 0.52,
		}
	case mhpblStyleYard:
		steelDarkSpec = mhpblMaterialSpec{
			name:      "weathered_yard_pole",
			baseColor: mhpblRGB(0x2a, 0x3c, 0x30),
			alpha:     1.0,
			metallic:  0.58,
			roughness: 0.56,
		}
		backboardSolidSpec = mhpblMaterialSpec{
			name:      "painted_wood_fanboard",
			baseColor: mhpblRGB(0xeb, 0xe6, 0xd8),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.72,
		}
		netWhiteSpec = mhpblMaterialSpec{
			name:      "worn_cotton_net",
			baseColor: mhpblRGB(0xdc, 0xd5, 0xc2),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.94,
		}
	}

	return []struct {
		mesh *mhpblMesh
		spec mhpblMaterialSpec
	}{
		{rig.steelDark, steelDarkSpec},
		{rig.steelGalv, mhpblMaterialSpec{
			name:      "galvanized_steel",
			baseColor: mhpblRGB(0x9e, 0xa5, 0xad),
			alpha:     1.0,
			metallic:  0.86,
			roughness: 0.34,
		}},
		{rig.chrome, mhpblMaterialSpec{
			name:      "polished_chrome_steel",
			baseColor: mhpblRGB(0xd6, 0xdc, 0xe2),
			alpha:     1.0,
			metallic:  0.96,
			roughness: 0.14,
		}},
		{rig.padFoam, padFoamSpec},
		{rig.concrete, mhpblMaterialSpec{
			name:      "weathered_concrete",
			baseColor: mhpblRGB(0x96, 0x94, 0x8e),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.90,
		}},
		{rig.rubber, mhpblMaterialSpec{
			name:      "black_vulcanized_rubber",
			baseColor: mhpblRGB(0x18, 0x19, 0x1b),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.82,
		}},
		{rig.backboardGlass, mhpblMaterialSpec{
			name:         "tempered_backboard_glass",
			baseColor:    mhpblRGB(0xc8, 0xe2, 0xe8),
			alpha:        0.30,
			metallic:     0.0,
			roughness:    0.06,
			transmission: 0.72,
			ior:          1.52,
			alphaBlend:   true,
			doubleSided:  true,
		}},
		{rig.backboardSolid, backboardSolidSpec},
		{rig.woodTrim, mhpblMaterialSpec{
			name:      "weathered_wood_backing",
			baseColor: mhpblRGB(0x80, 0x5c, 0x3b),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.80,
		}},
		{rig.rimOrange, mhpblMaterialSpec{
			name:      "safety_orange_rim",
			baseColor: mhpblRGB(0xe6, 0x45, 0x12),
			alpha:     1.0,
			metallic:  0.42,
			roughness: 0.32,
		}},
		{rig.netWhite, netWhiteSpec},
		{rig.netChain, mhpblMaterialSpec{
			name:      "galvanized_chain_net",
			baseColor: mhpblRGB(0xb4, 0xbb, 0xc2),
			alpha:     1.0,
			metallic:  0.92,
			roughness: 0.28,
		}},
		{rig.ballOrange, mhpblMaterialSpec{
			name:      "pebbled_basketball_leather",
			baseColor: mhpblRGB(0xd4, 0x55, 0x1a),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.78,
		}},
		{rig.ledRedLit, mhpblMaterialSpec{
			name:      "emissive_red_led",
			baseColor: mhpblRGB(0xff, 0x26, 0x1c),
			alpha:     1.0,
			metallic:  0.0,
			roughness: 0.22,
			emissive:  [3]float64{3.2, 0.28, 0.16},
		}},
		{rig.ledRedOff, mhpblMaterialSpec{
			name:      "unlit_red_led",
			baseColor: mhpblRGB(0x4a, 0x12, 0x12),
			alpha:     1.0,
			metallic:  0.05,
			roughness: 0.32,
		}},
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mhpblBuild(opts mhpblOptions) (*scenemodel.Built, mhpblReport, error) {
	if !mhpblValidStyle(opts.Style) {
		return nil, mhpblReport{}, fmt.Errorf("gen mesh basketball: unknown style %q", opts.Style)
	}
	defW, defD, defH := mhpblStyleDefaults(opts.Style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}

	resolved := opts
	resolved.Width = w
	resolved.Depth = d
	resolved.Height = h

	rig := mhpblNewRig()
	rng := mhpblNewRNG(opts.Seed)

	switch opts.Style {
	case mhpblStyleArena:
		mhpblBuildArena(rig, rng, resolved)
	case mhpblStyleStreet:
		mhpblBuildStreet(rig, rng, resolved)
	case mhpblStyleYard:
		mhpblBuildYard(rig, rng, resolved)
	}

	slots := mhpblMaterialSlots(rig, opts.Style)

	hasVerts := false
	minY := math.Inf(1)
	for _, s := range slots {
		for _, p := range s.mesh.pos {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, mhpblReport{}, errors.New("gen mesh basketball: generated empty mesh")
	}

	shiftY := -minY
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)

	for _, s := range slots {
		if len(s.mesh.pos) == 0 || len(s.mesh.idx) == 0 {
			continue
		}
		s.mesh.ground(shiftY)
		for _, p := range s.mesh.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

		alpha := s.spec.alpha
		if alpha <= 0 {
			alpha = 1.0
		}
		mat := scenemodel.Material{
			Name: s.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(s.spec.baseColor[0]),
				Y: float32(s.spec.baseColor[1]),
				Z: float32(s.spec.baseColor[2]),
				W: float32(alpha),
			},
			Metallic:     s.spec.metallic,
			Roughness:    s.spec.roughness,
			Transmission: s.spec.transmission,
			IOR:          s.spec.ior,
			DoubleSided:  s.spec.doubleSided,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}
		if s.spec.alphaBlend {
			mat.AlphaMode = render3d.AlphaBlend
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       s.mesh.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		matNames = append(matNames, s.spec.name)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "hoopball_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mhpblReport{}, fmt.Errorf("gen mesh basketball: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mhpblReport{
		Style:     opts.Style,
		Width:     resolved.Width,
		Depth:     resolved.Depth,
		Height:    resolved.Height,
		Ball:      resolved.Ball,
		Lit:       resolved.Lit,
		Seed:      resolved.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhpblCleanVec3(bMin),
		BoundsMax: mhpblCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhpblWriteGLB(outPath string, opts mhpblOptions) (mhpblReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhpblReport{}, errors.New("gen mesh basketball: output path is required")
	}
	built, rep, err := mhpblBuild(opts)
	if err != nil {
		return mhpblReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhpblReport{}, fmt.Errorf("gen mesh basketball: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhpblReport{}, fmt.Errorf("gen mesh basketball: mkdir: %w", err)
	}
	if err := mhpblWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhpblReport{}, fmt.Errorf("gen mesh basketball: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Pro Arena Hydraulic Glass-Backboard Stanchion with Shot Clock
// -----------------------------------------------------------------------------

func mhpblBuildArena(rig *mhpblRig, rng *mhpblRNG, opts mhpblOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	scaleH := h / 4.45
	rimY := h * 0.685
	boardH := math.Max(0.75, 1.07*scaleH)
	boardW := math.Max(1.10, w)
	boardBotY := rimY - boardH*0.14
	boardTopY := boardBotY + boardH
	boardCenterY := (boardBotY + boardTopY) * 0.5
	boardT := 0.024

	// Coordinate layout along Z: rear counterweight at -Z, backboard & rim extending toward +Z.
	rimR := math.Min(0.2286, math.Max(0.16, boardW*0.125))
	rimCenterZ := d*0.5 - rimR - 0.04
	boardZ := rimCenterZ - rimR - 0.15
	baseZBack := -d * 0.5
	baseLen := math.Max(0.95, math.Min(1.55, d*0.44))
	baseZFront := baseZBack + baseLen
	baseZC := (baseZBack + baseZFront) * 0.5
	baseW := math.Max(0.86, math.Min(1.24, boardW*0.60))
	baseH := math.Max(0.78, h*0.22)

	// 1. Grounded rolling counterweight base with floor leveling jacks & 4 transport casters.
	wheelR := 0.075
	wheelW := 0.048
	wheelY := wheelR
	for _, sx := range []float64{-1, 1} {
		wx := sx * (baseW*0.5 - 0.12)
		for _, wz := range []float64{baseZBack + 0.20, baseZFront - 0.22} {
			// Rubber caster tire (axis along X).
			rig.rubber.addCylinder([3]float64{wx - wheelW*0.5, wheelY, wz}, [3]float64{wx + wheelW*0.5, wheelY, wz}, wheelR, wheelR, 14, true, true)
			// Steel hub & fork bracket.
			rig.steelGalv.addCylinder([3]float64{wx - wheelW*0.6, wheelY, wz}, [3]float64{wx + wheelW*0.6, wheelY, wz}, wheelR*0.42, wheelR*0.42, 10, true, true)
			rig.steelDark.addBox(wx, wheelY+wheelR*0.65, wz, wheelW+0.03, wheelR*0.9, 0.09)
		}
		// Floor stabilizer screw jacks grounded at y = 0.
		jackX := sx * (baseW*0.5 - 0.08)
		jackZ := baseZFront - 0.08
		rig.rubber.addCylinder([3]float64{jackX, 0, jackZ}, [3]float64{jackX, 0.025, jackZ}, 0.065, 0.055, 10, true, true)
		rig.chrome.addCylinder([3]float64{jackX, 0.025, jackZ}, [3]float64{jackX, wheelY + 0.08, jackZ}, 0.022, 0.022, 8, true, true)
	}

	// Main steel ballast cabinet resting above caster clearance.
	chassisY0 := wheelR * 1.45
	chassisH := baseH - chassisY0
	rig.steelDark.addBox(0, chassisY0+chassisH*0.5, baseZC, baseW, chassisH, baseLen)
	// Concrete ballast weight slab recessed inside rear deck.
	rig.concrete.addBox(0, chassisY0+chassisH*0.55, baseZBack+baseLen*0.24, baseW*0.86, chassisH*0.72, baseLen*0.36)
	// Rear tow bar & corner bumper guards.
	rig.steelGalv.addCylinder([3]float64{-baseW * 0.28, chassisY0 + chassisH*0.36, baseZBack - 0.06}, [3]float64{baseW * 0.28, chassisY0 + chassisH*0.36, baseZBack - 0.06}, 0.018, 0.018, 8, true, true)
	for _, sx := range []float64{-1, 1} {
		rig.steelDark.addBox(sx*baseW*0.28, chassisY0+chassisH*0.36, baseZBack-0.03, 0.03, 0.04, 0.07)
	}

	// Protective high-density foam padding wrapping front & sides of base.
	padT := 0.095
	rig.padFoam.addBox(0, chassisY0+chassisH*0.52, baseZFront+padT*0.5, baseW+padT*1.6, chassisH*1.04, padT)
	for _, sx := range []float64{-1, 1} {
		rig.padFoam.addBox(sx*(baseW*0.5+padT*0.42), chassisY0+chassisH*0.50, baseZC+baseLen*0.08, padT*0.84, chassisH*0.96, baseLen*0.86)
	}
	// Top protective deck cap.
	rig.padFoam.addBox(0, baseH+0.045, baseZC+baseLen*0.14, baseW+padT*1.4, 0.09, baseLen*0.78)

	// 2. Angled hydraulic cantilever boom arm, foam wrap, and dual chrome lift cylinders.
	mastBaseZ := baseZFront - 0.14
	mastTopY := rimY - 0.10
	mastTopZ := boardZ - 0.56
	// Vertical front support mast with thick foam wrap.
	mastMidY := baseH + (mastTopY-baseH)*0.55
	rig.steelDark.addBox(0, (baseH+mastMidY)*0.5, mastBaseZ, 0.18, mastMidY-baseH, 0.18)
	rig.padFoam.addBox(0, (baseH+mastMidY)*0.5, mastBaseZ+0.03, 0.28, (mastMidY-baseH)*0.96, 0.26)

	// Main angled steel cantilever boom beam from rear base pivot up to behind backboard.
	boomStart := [3]float64{0, baseH + 0.06, baseZC - 0.08}
	boomElbow := [3]float64{0, mastTopY + 0.06, mastTopZ}
	boomEnd := [3]float64{0, rimY + 0.08, boardZ - 0.12}
	mhpblAddBeam(rig.steelDark, boomStart, boomElbow, 0.17, 0.17)
	mhpblAddBeam(rig.steelDark, boomElbow, boomEnd, 0.15, 0.15)

	// Ribbed foam sleeve wrapping the cantilever boom neck.
	boomPadStart := mhpblLerp3(boomStart, boomElbow, 0.18)
	boomPadEnd := mhpblLerp3(boomStart, boomElbow, 0.92)
	mhpblAddBeam(rig.padFoam, boomPadStart, boomPadEnd, 0.25, 0.25)
	mhpblAddBeam(rig.padFoam, boomElbow, mhpblLerp3(boomElbow, boomEnd, 0.72), 0.22, 0.22)

	// Dual hydraulic lift cylinders & chrome piston rods beneath the boom.
	for _, sx := range []float64{-0.16, 0.16} {
		cylBot := [3]float64{sx, baseH + 0.02, baseZFront - 0.06}
		cylMid := mhpblLerp3(cylBot, [3]float64{sx, mastTopY - 0.06, mastTopZ + 0.04}, 0.55)
		cylTop := [3]float64{sx, mastTopY - 0.06, mastTopZ + 0.04}
		rig.steelDark.addCylinder(cylBot, cylMid, 0.038, 0.038, 10, true, true)
		rig.chrome.addCylinder(cylMid, cylTop, 0.021, 0.021, 10, true, true)
		// Pivot clevis pins.
		rig.steelGalv.addCylinder([3]float64{sx - 0.035, cylBot[1], cylBot[2]}, [3]float64{sx + 0.035, cylBot[1], cylBot[2]}, 0.014, 0.014, 8, true, true)
		rig.steelGalv.addCylinder([3]float64{sx - 0.035, cylTop[1], cylTop[2]}, [3]float64{sx + 0.035, cylTop[1], cylTop[2]}, 0.014, 0.014, 8, true, true)
	}

	// Rear H-frame steel cradle & diagonal tension rods anchoring the backboard.
	cradleZ := boardZ - 0.07
	rig.steelDark.addBox(0, boardCenterY, cradleZ, boardW*0.72, 0.075, 0.075)
	for _, sx := range []float64{-1, 1} {
		rx := sx * boardW * 0.34
		rig.steelDark.addBox(rx, boardCenterY, cradleZ, 0.065, boardH*0.82, 0.065)
		// Diagonal tension brace rods from boom elbow to upper/lower cradle corners.
		rig.steelGalv.addCylinder([3]float64{sx * 0.08, boomElbow[1], boomElbow[2]}, [3]float64{rx, boardTopY - 0.12, cradleZ}, 0.018, 0.018, 8, true, true)
		rig.steelGalv.addCylinder([3]float64{sx * 0.08, boomElbow[1] - 0.06, boomElbow[2]}, [3]float64{rx, boardBotY + 0.12, cradleZ}, 0.016, 0.016, 8, true, true)
	}

	// 3. Tempered clear-glass backboard, anodized aluminum perimeter frame, bottom foam padding & painted markings.
	frameT := 0.048
	frameD := 0.056
	// Clear tempered glass pane inside the aluminum frame.
	rig.backboardGlass.addBox(0, boardCenterY, boardZ, boardW-frameT*1.6, boardH-frameT*1.6, boardT)

	// Brushed anodized aluminum outer perimeter frame.
	rig.steelGalv.addBox(0, boardTopY-frameT*0.5, boardZ, boardW, frameT, frameD)
	rig.steelGalv.addBox(0, boardBotY+frameT*0.5, boardZ, boardW, frameT, frameD)
	rig.steelGalv.addBox(-boardW*0.5+frameT*0.5, boardCenterY, boardZ, frameT, boardH-frameT*2, frameD)
	rig.steelGalv.addBox(boardW*0.5-frameT*0.5, boardCenterY, boardZ, frameT, boardH-frameT*2, frameD)

	// Molded urethane bottom-edge & lower-side protective backboard padding.
	bPadT := 0.052
	bPadD := frameD + 0.032
	rig.padFoam.addBox(0, boardBotY-bPadT*0.35, boardZ, boardW+bPadT*0.8, bPadT, bPadD)
	sidePadH := boardH * 0.36
	for _, sx := range []float64{-1, 1} {
		rig.padFoam.addBox(sx*(boardW*0.5+bPadT*0.22), boardBotY+sidePadH*0.5-bPadT*0.2, boardZ, bPadT*0.75, sidePadH, bPadD)
	}

	// Painted white outer border rectangle & shooter's square on front glass face.
	frontZ := boardZ + boardT*0.5 + 0.003
	lineW := 0.042
	mhpblAddRectOutline(rig.backboardSolid, 0, boardCenterY, frontZ, boardW-frameT*2.1, boardH-frameT*2.1, lineW, 0.004)
	mhpblBuildShootersSquare(rig.backboardSolid, 0, rimY, frontZ, boardW, boardH)

	// 4. Red LED buzzer perimeter light strip around the inner backboard frame.
	ledMesh := rig.ledRedLit
	if !opts.Lit {
		ledMesh = rig.ledRedOff
	}
	ledZ := boardZ + frameD*0.5 + 0.003
	mhpblAddRectOutline(ledMesh, 0, boardCenterY, ledZ, boardW-frameT*0.9, boardH-frameT*0.9, 0.018, 0.010)

	// 5. Top-mounted digital 24-second shot-clock unit.
	scW := math.Min(boardW*0.42, 0.68)
	scH := math.Max(0.32, h-boardTopY-0.14)
	if scH > 0.48 {
		scH = 0.48
	}
	scD := 0.22
	scBotY := boardTopY + 0.08
	scCY := scBotY + scH*0.5
	scZ := boardZ - 0.02

	// Twin steel riser posts connecting backboard top frame to shot-clock box.
	for _, sx := range []float64{-1, 1} {
		px := sx * scW * 0.32
		rig.steelDark.addBox(px, boardTopY+0.045, scZ, 0.042, 0.11, 0.048)
		rig.steelGalv.addBox(px, boardTopY+0.01, scZ, 0.072, 0.018, 0.072)
	}
	// Shot-clock main housing & sun-visor hood.
	rig.steelDark.addBox(0, scCY, scZ, scW, scH, scD)
	rig.steelDark.addBox(0, scBotY+scH+0.012, scZ+0.035, scW+0.02, 0.022, scD+0.07)
	// Matte dark display face recessed slightly.
	rig.rubber.addBox(0, scCY, scZ+scD*0.5+0.003, scW*0.88, scH*0.82, 0.008)
	// Glowing (or unlit) red 7-segment LED digits "24" on the front display face.
	digitH := scH * 0.56
	digitW := scW * 0.24
	digitZ := scZ + scD*0.5 + 0.011
	mhpblAddSevenSegDigit(ledMesh, '2', -scW*0.18, scCY+scH*0.04, digitZ, digitW, digitH, 0.016, 0.008)
	mhpblAddSevenSegDigit(ledMesh, '4', scW*0.18, scCY+scH*0.04, digitZ, digitW, digitH, 0.016, 0.008)
	// Lower red LED game-clock indicator strip & top buzzer strobe dome.
	ledMesh.addBox(0, scBotY+scH*0.14, digitZ, scW*0.56, 0.018, 0.008)
	rig.steelGalv.addCylinder([3]float64{0, scBotY + scH + 0.022, scZ}, [3]float64{0, scBotY + scH + 0.048, scZ}, 0.042, 0.036, 10, true, true)
	ledMesh.addSphere(0, scBotY+scH+0.062, scZ, 0.034, 0.032, 0.034, 10, 6)

	// 6. Pro breakaway rim + 12 wire net loops + tapered white woven nylon net.
	mhpblBuildRimAndNet(rig, rng, [3]float64{0, rimY, rimCenterZ}, boardZ+boardT*0.5, rimR, mhpblStyleArena)

	// 7. Optional pebbled orange basketball resting on court beside the base.
	if opts.Ball {
		bx := baseW*0.5 + 0.28 + (rng.float64()-0.5)*0.10
		bz := baseZFront + 0.26 + (rng.float64()-0.5)*0.12
		mhpblBuildBasketball(rig, rng, bx, bz, rng.float64()*2*math.Pi)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Urban Street-Park Gooseneck Steel Hoop with Chain Net
// -----------------------------------------------------------------------------

func mhpblBuildStreet(rig *mhpblRig, rng *mhpblRNG, opts mhpblOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	scaleH := h / 3.95
	rimY := h * 0.772
	boardW := math.Max(0.95, w)
	boardH := math.Max(0.70, 0.96*scaleH)
	boardBotY := rimY - boardH*0.16
	boardTopY := boardBotY + boardH
	boardCenterY := (boardBotY + boardTopY) * 0.5
	boardT := 0.032

	rimR := math.Min(0.2286, math.Max(0.16, boardW*0.165))
	rimCenterZ := d*0.5 - rimR - 0.04
	boardZ := rimCenterZ - rimR - 0.13
	poleZ := -d*0.5 + 0.24
	poleR := 0.068

	// 1. Embedded poured-concrete cylindrical footing at y = 0 + galvanized flange & anchor bolts.
	footR := 0.22
	footH := 0.14
	rig.concrete.addCylinder([3]float64{0, 0, poleZ}, [3]float64{0, footH, poleZ}, footR*1.06, footR, 14, true, true)
	rig.steelGalv.addCylinder([3]float64{0, footH, poleZ}, [3]float64{0, footH + 0.024, poleZ}, footR*0.66, footR*0.66, 12, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := math.Cos(ang) * footR * 0.48
		bz := poleZ + math.Sin(ang)*footR*0.48
		rig.chrome.addCylinder([3]float64{bx, footH + 0.024, bz}, [3]float64{bx, footH + 0.056, bz}, 0.014, 0.014, 6, true, true)
	}

	// 2. Heavy galvanized steel gooseneck pole curving smoothly from vertical mast to backboard.
	bendR := math.Min(0.44, math.Max(0.20, (boardZ-poleZ)*0.42))
	armY := boardCenterY - 0.04
	bendCenterY := armY - bendR
	bendCenterZ := poleZ + bendR
	var goosePts [][3]float64
	goosePts = append(goosePts, [3]float64{0, footH + 0.02, poleZ})
	goosePts = append(goosePts, [3]float64{0, bendCenterY, poleZ})
	arcSteps := 8
	for i := 1; i <= arcSteps; i++ {
		t := float64(i) / float64(arcSteps)
		ang := math.Pi - t*(math.Pi*0.5)
		y := bendCenterY + math.Sin(ang)*bendR
		z := bendCenterZ + math.Cos(ang)*bendR
		goosePts = append(goosePts, [3]float64{0, y, z})
	}
	goosePts = append(goosePts, [3]float64{0, armY, boardZ - boardT*0.5 - 0.02})
	rig.steelGalv.addTubePath(goosePts, poleR, mhpblCylSegs, true, true)

	// Protective wrap-around foam pole pad with black rubber cinch straps.
	padY0 := footH + 0.16
	padY1 := math.Min(bendCenterY-0.12, padY0+1.55*scaleH)
	if padY1 > padY0+0.20 {
		rig.padFoam.addCylinder([3]float64{0, padY0, poleZ}, [3]float64{0, padY1, poleZ}, poleR+0.036, poleR+0.036, 12, true, true)
		for i := 0; i < 4; i++ {
			sy := padY0 + (padY1-padY0)*(0.12+float64(i)*0.25)
			rig.rubber.addCylinder([3]float64{0, sy - 0.016, poleZ}, [3]float64{0, sy + 0.016, poleZ}, poleR+0.040, poleR+0.040, 12, true, true)
		}
	}

	// Welded steel backboard mounting hub & dual diagonal V-brace struts.
	rig.steelDark.addBox(0, armY, boardZ-boardT*0.5-0.035, 0.24, 0.24, 0.055)
	braceStartZ := math.Min(boardZ-0.36, bendCenterZ+0.06)
	for _, sx := range []float64{-1, 1} {
		rig.steelGalv.addCylinder(
			[3]float64{sx * 0.05, armY - 0.02, braceStartZ},
			[3]float64{sx * boardW * 0.36, boardTopY - 0.14, boardZ - boardT*0.5 - 0.01},
			0.019, 0.019, 8, true, true,
		)
		rig.steelGalv.addCylinder(
			[3]float64{sx * 0.05, armY - 0.02, braceStartZ},
			[3]float64{sx * boardW * 0.36, boardBotY + 0.14, boardZ - boardT*0.5 - 0.01},
			0.019, 0.019, 8, true, true,
		)
	}

	// 3. Rugged perforated white-painted steel park backboard with dark angle-iron perimeter.
	rig.backboardSolid.addBox(0, boardCenterY, boardZ, boardW, boardH, boardT)
	// Rear horizontal stiffening ribs.
	for _, ry := range []float64{boardBotY + boardH*0.24, boardTopY - boardH*0.24} {
		rig.steelDark.addBox(0, ry, boardZ-boardT*0.5-0.018, boardW*0.92, 0.045, 0.032)
	}
	// Outer angle-iron steel trim frame.
	trimT := 0.034
	trimD := boardT + 0.016
	rig.steelDark.addBox(0, boardTopY-trimT*0.5, boardZ, boardW+0.01, trimT, trimD)
	rig.steelDark.addBox(0, boardBotY+trimT*0.5, boardZ, boardW+0.01, trimT, trimD)
	rig.steelDark.addBox(-boardW*0.5+trimT*0.5, boardCenterY, boardZ, trimT, boardH-trimT*2, trimD)
	rig.steelDark.addBox(boardW*0.5-trimT*0.5, boardCenterY, boardZ, trimT, boardH-trimT*2, trimD)

	// Subtle perforated-steel louver rib detail bands on front face.
	frontZ := boardZ + boardT*0.5 + 0.003
	for row := 0; row < 4; row++ {
		ly := boardBotY + boardH*(0.22+float64(row)*0.18)
		for _, sx := range []float64{-1, 1} {
			rig.steelGalv.addBox(sx*boardW*0.33, ly, frontZ-0.001, boardW*0.18, 0.012, 0.004)
		}
	}

	// Painted safety-orange border stripe & shooter's square.
	mhpblAddRectOutline(rig.rimOrange, 0, boardCenterY, frontZ, boardW-trimT*2.2, boardH-trimT*2.2, 0.032, 0.004)
	mhpblBuildShootersSquare(rig.rimOrange, 0, rimY, frontZ, boardW, boardH)

	// 4. Heavy-duty double-rim safety-orange playground rim + galvanized chain-link net.
	mhpblBuildRimAndNet(rig, rng, [3]float64{0, rimY, rimCenterZ}, boardZ+boardT*0.5, rimR, mhpblStyleStreet)

	// 5. Optional pebbled orange basketball resting beside the concrete footing.
	if opts.Ball {
		bx := footR + 0.24 + (rng.float64()-0.5)*0.08
		bz := poleZ + 0.34 + (rng.float64()-0.5)*0.10
		mhpblBuildBasketball(rig, rng, bx, bz, rng.float64()*2*math.Pi)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Classic School-Yard / Driveway Wooden Fan-Backboard Hoop
// -----------------------------------------------------------------------------

func mhpblBuildYard(rig *mhpblRig, rng *mhpblRNG, opts mhpblOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	scaleH := h / 3.85
	rimY := h * 0.792
	boardW := math.Max(0.92, w)
	boardH := math.Max(0.68, 0.90*scaleH)
	boardBotY := rimY - boardH*0.15
	boardTopY := boardBotY + boardH
	boardT := 0.036

	rimR := math.Min(0.2286, math.Max(0.16, boardW*0.172))
	rimCenterZ := d*0.5 - rimR - 0.04
	boardZ := rimCenterZ - rimR - 0.12
	poleZ := -d*0.5 + 0.18
	poleW := 0.105

	// 1. Weathered square concrete driveway footing pad at y = 0 + steel base sleeve.
	footW := 0.44
	footH := 0.10
	rig.concrete.addBox(0, footH*0.5, poleZ, footW, footH, footW)
	rig.steelDark.addBox(0, footH+0.02, poleZ, poleW+0.07, 0.04, poleW+0.07)
	rig.rubber.addBox(0, footH+0.055, poleZ, poleW+0.04, 0.03, poleW+0.04)

	// 2. Weathered painted-steel telescoping square pole with adjustment collar & crank.
	poleTopY := boardBotY + boardH*0.64
	midY := poleTopY * 0.48
	rig.steelDark.addBox(0, (footH+midY)*0.5, poleZ, poleW, midY-footH, poleW)
	rig.steelDark.addBox(0, (midY+poleTopY)*0.5, poleZ, poleW*0.84, poleTopY-midY, poleW*0.84)
	// Telescoping clamp collar & locking pin.
	rig.steelGalv.addBox(0, midY, poleZ, poleW+0.026, 0.09, poleW+0.026)
	rig.chrome.addCylinder([3]float64{poleW * 0.5, midY, poleZ}, [3]float64{poleW*0.5 + 0.07, midY, poleZ}, 0.011, 0.011, 8, true, true)
	rig.rubber.addSphere(poleW*0.5+0.075, midY, poleZ, 0.020, 0.020, 0.020, 8, 6)
	// Pole top weather cap.
	rig.rubber.addBox(0, poleTopY+0.015, poleZ, poleW*0.92, 0.03, poleW*0.92)

	// Horizontal mounting arm & twin diagonal galvanized steel support struts.
	armY := rimY + 0.02
	mhpblAddBeam(rig.steelDark, [3]float64{0, armY, poleZ}, [3]float64{0, armY, boardZ - boardT*0.5 - 0.01}, 0.072, 0.072)
	rig.steelDark.addBox(0, armY, boardZ-boardT*0.5-0.025, 0.22, 0.16, 0.042)
	strutY0 := armY - 0.42*scaleH
	rig.steelGalv.addBox(0, strutY0, poleZ, poleW*0.96, 0.06, poleW*0.96)
	for _, sx := range []float64{-1, 1} {
		// Lower diagonal support struts up to backboard outer wings.
		rig.steelGalv.addCylinder(
			[3]float64{sx * poleW * 0.42, strutY0, poleZ + poleW*0.35},
			[3]float64{sx * boardW * 0.34, boardBotY + boardH*0.48, boardZ - boardT*0.5 - 0.02},
			0.016, 0.016, 8, true, true,
		)
		// Upper diagonal braces from pole top to upper arch battens.
		rig.steelGalv.addCylinder(
			[3]float64{sx * poleW * 0.38, poleTopY - 0.04, poleZ + poleW*0.35},
			[3]float64{sx * boardW * 0.26, boardTopY - boardH*0.20, boardZ - boardT*0.5 - 0.02},
			0.014, 0.014, 8, true, true,
		)
	}

	// 3. Classic painted-white wooden fan-shaped backboard with rear timber battens.
	rig.backboardSolid.addFanBoard(0, boardBotY, boardZ, boardW, boardH, boardT, 16)
	// Rear wooden cross-battens & bottom wood ledge trim.
	rig.woodTrim.addBox(0, boardBotY+boardH*0.22, boardZ-boardT*0.5-0.016, boardW*0.82, 0.055, 0.028)
	rig.woodTrim.addBox(0, boardBotY+boardH*0.56, boardZ-boardT*0.5-0.016, boardW*0.64, 0.055, 0.028)
	rig.woodTrim.addBox(0, boardBotY-0.012, boardZ, boardW*0.94, 0.024, boardT+0.012)

	// Painted orange-red shooter's square & fan-arch accent stripe on front face.
	frontZ := boardZ + boardT*0.5 + 0.003
	mhpblBuildShootersSquare(rig.rimOrange, 0, rimY, frontZ, boardW, boardH)
	mhpblAddFanArchStripe(rig.rimOrange, 0, boardBotY, frontZ, boardW*0.92, boardH*0.92, 0.028, 0.004, 16)

	// 4. Classic safety-orange rim + 12 net loops + worn cotton woven net.
	mhpblBuildRimAndNet(rig, rng, [3]float64{0, rimY, rimCenterZ}, boardZ+boardT*0.5, rimR, mhpblStyleYard)

	// 5. Optional pebbled orange basketball resting beside the driveway footing.
	if opts.Ball {
		bx := -footW*0.5 - 0.24 + (rng.float64()-0.5)*0.08
		bz := poleZ + 0.28 + (rng.float64()-0.5)*0.10
		mhpblBuildBasketball(rig, rng, bx, bz, rng.float64()*2*math.Pi)
	}
}

// -----------------------------------------------------------------------------
// Shared Basketball Sub-Assemblies (Rim, Net, Shooter's Square, Shot Clock, Ball)
// -----------------------------------------------------------------------------

func mhpblBuildRimAndNet(rig *mhpblRig, rng *mhpblRNG, rimCenter [3]float64, boardFrontZ, rimR float64, style string) {
	rx, ry, rz := rimCenter[0], rimCenter[1], rimCenter[2]
	tubeR := 0.0105
	if style == mhpblStyleStreet {
		tubeR = 0.0115
	}

	// Steel mounting flange plate bolted to backboard face.
	plateW := 0.145
	plateH := 0.125
	rig.rimOrange.addBox(rx, ry-0.025, boardFrontZ+0.010, plateW, plateH, 0.016)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			rig.chrome.addCylinder(
				[3]float64{rx + sx*0.048, ry - 0.025 + sy*0.038, boardFrontZ + 0.016},
				[3]float64{rx + sx*0.048, ry - 0.025 + sy*0.038, boardFrontZ + 0.028},
				0.008, 0.008, 6, true, true,
			)
		}
	}

	// Neck arm & breakaway spring box connecting backboard plate to rear of rim.
	neckZ0 := boardFrontZ + 0.016
	neckZ1 := rz - rimR + 0.012
	neckLen := math.Max(0.06, neckZ1-neckZ0)
	neckZC := (neckZ0 + neckZ1) * 0.5
	rig.rimOrange.addBox(rx, ry-0.016, neckZC, 0.105, 0.048, neckLen)
	if style == mhpblStyleArena {
		// Enclosed breakaway spring housing box under neck.
		rig.steelDark.addBox(rx, ry-0.052, neckZC, 0.112, 0.056, neckLen*0.92)
	} else {
		// Twin angled support gussets under rim neck.
		for _, sx := range []float64{-0.042, 0.042} {
			rig.rimOrange.addCylinder(
				[3]float64{rx + sx, ry - 0.078, neckZ0 + 0.006},
				[3]float64{rx + sx, ry - 0.008, neckZ1 + 0.02},
				0.009, 0.009, 6, true, true,
			)
		}
	}

	// Primary safety-orange steel rim torus.
	rig.rimOrange.addTorus(rimCenter, rimR, tubeR, 28, 10)
	// Street playground style adds a heavy-duty double rim ring.
	if style == mhpblStyleStreet {
		rig.rimOrange.addTorus([3]float64{rx, ry - 0.024, rz}, rimR, tubeR*0.92, 28, 8)
		for i := 0; i < 6; i++ {
			ang := float64(i) * (2 * math.Pi / 6.0)
			px := rx + math.Cos(ang)*rimR
			pz := rz + math.Sin(ang)*rimR
			rig.rimOrange.addCylinder([3]float64{px, ry - 0.024, pz}, [3]float64{px, ry, pz}, 0.007, 0.007, 6, true, true)
		}
	}

	// 12 welded wire net loops around the underside of the rim.
	const numLoops = 12
	loopY := ry - tubeR - 0.008
	if style == mhpblStyleStreet {
		loopY = ry - 0.024 - tubeR - 0.006
	}
	for i := 0; i < numLoops; i++ {
		ang := float64(i) * (2 * math.Pi / numLoops)
		lx := rx + math.Cos(ang)*(rimR-0.004)
		lz := rz + math.Sin(ang)*(rimR-0.004)
		rig.rimOrange.addCylinder([3]float64{lx, loopY + 0.012, lz}, [3]float64{lx, loopY - 0.010, lz}, 0.0045, 0.0045, 6, true, true)
	}

	// Tapered 12-strand diamond-weave net (woven nylon/cotton or galvanized steel chain links).
	netMesh := rig.netWhite
	strandR := 0.0036
	if style == mhpblStyleStreet {
		netMesh = rig.netChain
		strandR = 0.0042
	}
	netH := 0.44
	const tiers = 4
	tierRadii := [tiers + 1]float64{
		rimR * 0.96,
		rimR * 0.80,
		rimR * 0.66,
		rimR * 0.56,
		rimR * 0.59,
	}
	// Subtle deterministic sag/sway from seed.
	swayX := (rng.float64() - 0.5) * 0.016
	swayZ := (rng.float64() - 0.5) * 0.016

	ringPts := make([][numLoops][3]float64, tiers+1)
	for t := 0; t <= tiers; t++ {
		frac := float64(t) / float64(tiers)
		y := loopY - 0.008 - frac*netH
		r := tierRadii[t]
		phase := float64(t%2) * (math.Pi / numLoops)
		for i := 0; i < numLoops; i++ {
			ang := float64(i)*(2*math.Pi/numLoops) + phase
			jitter := (rng.float64() - 0.5) * 0.006 * frac
			ringPts[t][i] = [3]float64{
				rx + math.Cos(ang)*(r+jitter) + swayX*frac,
				y,
				rz + math.Sin(ang)*(r+jitter) + swayZ*frac,
			}
		}
	}

	for t := 0; t < tiers; t++ {
		for i := 0; i < numLoops; i++ {
			pTop := ringPts[t][i]
			nextIdx := i
			prevIdx := (i + numLoops - 1) % numLoops
			if t%2 == 1 {
				nextIdx = (i + 1) % numLoops
				prevIdx = i
			}
			netMesh.addCylinder(pTop, ringPts[t+1][nextIdx], strandR, strandR, 6, true, true)
			netMesh.addCylinder(pTop, ringPts[t+1][prevIdx], strandR, strandR, 6, true, true)
			// Knot / chain link bead at each diamond intersection.
			if t > 0 {
				netMesh.addSphere(pTop[0], pTop[1], pTop[2], strandR*1.45, strandR*1.45, strandR*1.45, 6, 4)
			}
		}
	}
	// Bottom hem / chain ring links.
	for i := 0; i < numLoops; i++ {
		p0 := ringPts[tiers][i]
		p1 := ringPts[tiers][(i+1)%numLoops]
		netMesh.addCylinder(p0, p1, strandR*0.95, strandR*0.95, 6, true, true)
	}
}

func mhpblBuildShootersSquare(m *mhpblMesh, cx, rimY, frontZ, boardW, boardH float64) {
	sqW := math.Min(0.61, boardW*0.36)
	sqH := math.Min(0.45, boardH*0.44)
	sqCY := rimY + sqH*0.5 - 0.015
	mhpblAddRectOutline(m, cx, sqCY, frontZ, sqW, sqH, 0.036, 0.004)
}

func mhpblAddRectOutline(m *mhpblMesh, cx, cy, z, w, h, lineW, depth float64) {
	if w <= lineW*2 || h <= lineW*2 {
		return
	}
	// Top & bottom bars.
	m.addBox(cx, cy+h*0.5-lineW*0.5, z, w, lineW, depth)
	m.addBox(cx, cy-h*0.5+lineW*0.5, z, w, lineW, depth)
	// Left & right bars.
	m.addBox(cx-w*0.5+lineW*0.5, cy, z, lineW, h-lineW*2, depth)
	m.addBox(cx+w*0.5-lineW*0.5, cy, z, lineW, h-lineW*2, depth)
}

func mhpblAddFanArchStripe(m *mhpblMesh, cx, yBot, z, w, h, lineW, depth float64, segs int) {
	halfW := w * 0.5
	sideH := h * 0.36
	archRY := h - sideH
	archCY := yBot + sideH
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		p0 := [3]float64{cx + math.Cos(a0)*halfW, archCY + math.Sin(a0)*archRY, z}
		p1 := [3]float64{cx + math.Cos(a1)*halfW, archCY + math.Sin(a1)*archRY, z}
		mhpblAddBeam(m, p0, p1, lineW, depth)
	}
}

// mhpblAddSevenSegDigit builds a 3D 7-segment LED digit centered at (cx, cy, z).
func mhpblAddSevenSegDigit(m *mhpblMesh, digit byte, cx, cy, z, w, h, barT, depth float64) {
	// Segments: a(top), b(top-right), c(bot-right), d(bottom), e(bot-left), f(top-left), g(middle).
	var mask uint8
	switch digit {
	case '0':
		mask = 0b0111111
	case '1':
		mask = 0b0000110
	case '2':
		mask = 0b1011011
	case '3':
		mask = 0b1001111
	case '4':
		mask = 0b1100110
	case '5':
		mask = 0b1101101
	case '6':
		mask = 0b1111101
	case '7':
		mask = 0b0000111
	case '8':
		mask = 0b1111111
	case '9':
		mask = 0b1101111
	default:
		mask = 0b1011011
	}

	hw := w * 0.5
	hh := h * 0.5
	hBarW := w - barT*1.1
	vBarH := hh - barT*1.1

	if mask&(1<<0) != 0 { // a: top
		m.addBox(cx, cy+hh, z, hBarW, barT, depth)
	}
	if mask&(1<<1) != 0 { // b: top-right
		m.addBox(cx+hw, cy+hh*0.5, z, barT, vBarH, depth)
	}
	if mask&(1<<2) != 0 { // c: bot-right
		m.addBox(cx+hw, cy-hh*0.5, z, barT, vBarH, depth)
	}
	if mask&(1<<3) != 0 { // d: bottom
		m.addBox(cx, cy-hh, z, hBarW, barT, depth)
	}
	if mask&(1<<4) != 0 { // e: bot-left
		m.addBox(cx-hw, cy-hh*0.5, z, barT, vBarH, depth)
	}
	if mask&(1<<5) != 0 { // f: top-left
		m.addBox(cx-hw, cy+hh*0.5, z, barT, vBarH, depth)
	}
	if mask&(1<<6) != 0 { // g: middle
		m.addBox(cx, cy, z, hBarW, barT, depth)
	}
}

func mhpblBuildBasketball(rig *mhpblRig, rng *mhpblRNG, cx, cz, yaw float64) {
	const r = 0.121 // regulation basketball radius (m)
	cy := r
	rig.ballOrange.addSphere(cx, cy, cz, r, r, r, 20, 14)

	// Black vulcanized rubber channel seams wrapped around the sphere.
	seamR := r * 1.006
	tubeR := 0.0028
	tiltX := (rng.float64() - 0.5) * 0.35
	rot := [3]float64{tiltX, yaw, 0}

	addSeamLoop := func(fn func(t float64) [3]float64, steps int) {
		pts := make([][3]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps) * 2 * math.Pi
			p := mhpblNorm(fn(t))
			p = mhpblRotEuler(mhpblScale(p, seamR), rot)
			pts[i] = [3]float64{cx + p[0], cy + p[1], cz + p[2]}
		}
		rig.rubber.addTubePath(pts, tubeR, 6, false, false)
	}

	// Equatorial seam.
	addSeamLoop(func(t float64) [3]float64 {
		return [3]float64{math.Cos(t), 0, math.Sin(t)}
	}, 28)
	// Meridian seam.
	addSeamLoop(func(t float64) [3]float64 {
		return [3]float64{math.Cos(t), math.Sin(t), 0}
	}, 28)
	// Signature curved side-rib seam #1.
	addSeamLoop(func(t float64) [3]float64 {
		return [3]float64{math.Cos(t), math.Sin(t) * 0.62, 0.55 + 0.25*math.Cos(2*t)}
	}, 28)
	// Signature curved side-rib seam #2.
	addSeamLoop(func(t float64) [3]float64 {
		return [3]float64{math.Cos(t), math.Sin(t) * 0.62, -0.55 - 0.25*math.Cos(2*t)}
	}, 28)
}

// -----------------------------------------------------------------------------
// Procedural mesh primitives
// -----------------------------------------------------------------------------

type mhpblMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mhpblMesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mhpblNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mhpblMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mhpblMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mhpblMesh) ground(shiftY float64) {
	dy := float32(shiftY)
	for i := range m.pos {
		m.pos[i].Y += dy
	}
}

func (m *mhpblMesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.FaceOutward(m.pos, m.nrm, m.idx),
	})
}

func (m *mhpblMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, [3]float64{0, 0, 0})
}

func (m *mhpblMesh) addOrientedBox(center, size, rotXYZ [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	faces := []struct {
		n     [3]float64
		verts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mhpblRotEuler(f.n, rotXYZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mhpblAdd(center, mhpblRotEuler(f.verts[i], rotXYZ))
			ids[i] = m.addVert(rp, rn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

// mhpblAddBeam adds a rectangular box beam connecting p0 to p1 with cross-section w x h.
func mhpblAddBeam(m *mhpblMesh, p0, p1 [3]float64, w, h float64) {
	axis := mhpblSub(p1, p0)
	length := mhpblLen(axis)
	if length < 1e-8 || w <= 0 || h <= 0 {
		return
	}
	fwd := mhpblScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhpblDot(fwd, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	right := mhpblNorm(mhpblCross(ref, fwd))
	up := mhpblNorm(mhpblCross(fwd, right))
	hw, hh := w*0.5, h*0.5

	corner := func(base [3]float64, sx, sy float64) [3]float64 {
		return mhpblAdd(base, mhpblAdd(mhpblScale(right, sx*hw), mhpblScale(up, sy*hh)))
	}

	c00 := corner(p0, -1, -1)
	c10 := corner(p0, 1, -1)
	c11 := corner(p0, 1, 1)
	c01 := corner(p0, -1, 1)
	d00 := corner(p1, -1, -1)
	d10 := corner(p1, 1, -1)
	d11 := corner(p1, 1, 1)
	d01 := corner(p1, -1, 1)

	addFace := func(a, b, c, d, n [3]float64) {
		v0 := m.addVert(a, n, 0, 0)
		v1 := m.addVert(b, n, 1, 0)
		v2 := m.addVert(c, n, 1, 1)
		v3 := m.addVert(d, n, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	addFace(c01, c11, d11, d01, up)
	addFace(c10, c00, d00, d10, mhpblScale(up, -1))
	addFace(c10, d10, d11, c11, right)
	addFace(d00, c00, c01, d01, mhpblScale(right, -1))
	addFace(c00, c10, c11, c01, mhpblScale(fwd, -1))
	addFace(d10, d00, d01, d11, fwd)
}

func (m *mhpblMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mhpblSub(p1, p0)
	length := mhpblLen(axis)
	if length < 1e-8 {
		return
	}
	up := mhpblScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhpblDot(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	right := mhpblNorm(mhpblCross(ref, up))
	fwd := mhpblNorm(mhpblCross(up, right))

	slope := (r0 - r1) / length
	row0 := make([]uint32, segs+1)
	row1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mhpblAdd(mhpblScale(right, ca), mhpblScale(fwd, sa))
		nrm := mhpblNorm(mhpblAdd(radial, mhpblScale(up, slope)))
		v0 := mhpblAdd(p0, mhpblScale(radial, r0))
		v1 := mhpblAdd(p1, mhpblScale(radial, r1))
		row0[i] = m.addVert(v0, nrm, u, 0)
		row1[i] = m.addVert(v1, nrm, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
	}

	if cap0 && r0 > 1e-6 {
		nDown := mhpblScale(up, -1)
		cID := m.addVert(p0, nDown, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mhpblAdd(mhpblScale(right, ca), mhpblScale(fwd, sa))
			ring[i] = m.addVert(mhpblAdd(p0, mhpblScale(radial, r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i+1], ring[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cID := m.addVert(p1, up, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mhpblAdd(mhpblScale(right, ca), mhpblScale(fwd, sa))
			ring[i] = m.addVert(mhpblAdd(p1, mhpblScale(radial, r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i], ring[i+1])
		}
	}
}

// addTorus builds a horizontal torus in the XZ plane around center with Y as axis.
func (m *mhpblMesh) addTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := [3]float64{
				center[0] + r*ct,
				center[1] + minorR*sp,
				center[2] + r*st,
			}
			n := [3]float64{cp * ct, sp, cp * st}
			ring[j] = m.addVert(p, n, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

// addTubePath sweeps a circular tube of constant radius along a polyline path.
func (m *mhpblMesh) addTubePath(pts [][3]float64, radius float64, segs int, cap0, cap1 bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var t [3]float64
		switch {
		case i == 0:
			t = mhpblSub(pts[1], pts[0])
		case i == nPts-1:
			t = mhpblSub(pts[nPts-1], pts[nPts-2])
		default:
			t = mhpblAdd(mhpblNorm(mhpblSub(pts[i], pts[i-1])), mhpblNorm(mhpblSub(pts[i+1], pts[i])))
		}
		tangents[i] = mhpblNorm(t)
	}

	// Parallel-transport frame along the polyline to avoid twist artifacts.
	ref := [3]float64{1, 0, 0}
	if math.Abs(mhpblDot(tangents[0], ref)) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	right := mhpblNorm(mhpblCross(ref, tangents[0]))
	up := mhpblNorm(mhpblCross(tangents[0], right))

	rings := make([][]uint32, nPts)
	for k := 0; k < nPts; k++ {
		if k > 0 {
			// Project previous right onto plane perpendicular to tangents[k].
			proj := mhpblSub(right, mhpblScale(tangents[k], mhpblDot(right, tangents[k])))
			if mhpblLen(proj) < 1e-6 {
				alt := [3]float64{1, 0, 0}
				if math.Abs(mhpblDot(tangents[k], alt)) > 0.9 {
					alt = [3]float64{0, 1, 0}
				}
				right = mhpblNorm(mhpblCross(alt, tangents[k]))
			} else {
				right = mhpblNorm(proj)
			}
			up = mhpblNorm(mhpblCross(tangents[k], right))
		}
		v := float64(k) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mhpblAdd(mhpblScale(right, ca), mhpblScale(up, sa))
			pos := mhpblAdd(pts[k], mhpblScale(nrm, radius))
			ring[i] = m.addVert(pos, nrm, u, v)
		}
		rings[k] = ring
	}

	for k := 0; k < nPts-1; k++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[k][i], rings[k][i+1], rings[k+1][i+1], rings[k+1][i])
		}
	}

	if cap0 {
		nDown := mhpblScale(tangents[0], -1)
		cID := m.addVert(pts[0], nDown, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			m.addTri(cID, rings[0][i+1], rings[0][i])
		}
	}
	if cap1 {
		last := nPts - 1
		cID := m.addVert(pts[last], tangents[last], 0.5, 0.5)
		for i := 0; i < segs; i++ {
			m.addTri(cID, rings[last][i], rings[last][i+1])
		}
	}
}

func (m *mhpblMesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	rows := make([][]uint32, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{cx + nx*rx, cy + ny*ry, cz + nz*rz}
			n := [3]float64{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}
			row[i] = m.addVert(p, n, u, v)
		}
		rows[j] = row
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
		}
	}
}

// addFanBoard builds an extruded classic wooden fan-shaped backboard in the XY plane.
func (m *mhpblMesh) addFanBoard(cx, yBot, zCenter, width, height, thickness float64, archSegs int) {
	if archSegs < 6 {
		archSegs = 6
	}
	halfW := width * 0.5
	botHalfW := halfW * 0.88
	sideH := height * 0.36
	archRY := height - sideH
	archCY := yBot + sideH
	hz := thickness * 0.5

	// Perimeter vertices ordered counter-clockwise in XY plane.
	var poly [][2]float64
	poly = append(poly, [2]float64{cx - botHalfW, yBot})
	poly = append(poly, [2]float64{cx + botHalfW, yBot})
	for i := 0; i <= archSegs; i++ {
		a := float64(i) / float64(archSegs) * math.Pi
		poly = append(poly, [2]float64{
			cx + math.Cos(a)*halfW,
			archCY + math.Sin(a)*archRY,
		})
	}

	nVerts := len(poly)
	centerY := yBot + height*0.42
	fCenter := m.addVert([3]float64{cx, centerY, zCenter + hz}, [3]float64{0, 0, 1}, 0.5, 0.5)
	bCenter := m.addVert([3]float64{cx, centerY, zCenter - hz}, [3]float64{0, 0, -1}, 0.5, 0.5)

	fRing := make([]uint32, nVerts)
	bRing := make([]uint32, nVerts)
	for i, pt := range poly {
		u := (pt[0] - (cx - halfW)) / math.Max(width, 1e-6)
		v := (pt[1] - yBot) / math.Max(height, 1e-6)
		fRing[i] = m.addVert([3]float64{pt[0], pt[1], zCenter + hz}, [3]float64{0, 0, 1}, u, v)
		bRing[i] = m.addVert([3]float64{pt[0], pt[1], zCenter - hz}, [3]float64{0, 0, -1}, u, v)
	}

	for i := 0; i < nVerts; i++ {
		next := (i + 1) % nVerts
		// Front face (+Z).
		m.addTri(fCenter, fRing[i], fRing[next])
		// Back face (-Z).
		m.addTri(bCenter, bRing[next], bRing[i])

		// Perimeter side strip.
		p0 := poly[i]
		p1 := poly[next]
		edge := [2]float64{p1[0] - p0[0], p1[1] - p0[1]}
		nOut := mhpblNorm([3]float64{edge[1], -edge[0], 0})
		u0 := float64(i) / float64(nVerts)
		u1 := float64(i+1) / float64(nVerts)
		s0 := m.addVert([3]float64{p0[0], p0[1], zCenter + hz}, nOut, u0, 0)
		s1 := m.addVert([3]float64{p0[0], p0[1], zCenter - hz}, nOut, u0, 1)
		s2 := m.addVert([3]float64{p1[0], p1[1], zCenter - hz}, nOut, u1, 1)
		s3 := m.addVert([3]float64{p1[0], p1[1], zCenter + hz}, nOut, u1, 0)
		m.addQuad(s0, s1, s2, s3)
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, Color & Atomic File Helpers
// -----------------------------------------------------------------------------

type mhpblRNG struct {
	state uint64
}

func mhpblNewRNG(seed int64) *mhpblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mhpblRNG{state: s}
}

func (r *mhpblRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhpblRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mhpblRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mhpblSRGBToLinear(float64(r) / 255.0),
		mhpblSRGBToLinear(float64(g) / 255.0),
		mhpblSRGBToLinear(float64(b) / 255.0),
	}
}

func mhpblSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhpblCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mhpblAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mhpblSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mhpblScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mhpblLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mhpblDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mhpblCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mhpblLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mhpblNorm(a [3]float64) [3]float64 {
	l := mhpblLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mhpblRotX(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
}

func mhpblRotY(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
}

func mhpblRotZ(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
}

func mhpblRotEuler(v, rotXYZ [3]float64) [3]float64 {
	out := v
	if rotXYZ[0] != 0 {
		out = mhpblRotX(out, rotXYZ[0])
	}
	if rotXYZ[1] != 0 {
		out = mhpblRotY(out, rotXYZ[1])
	}
	if rotXYZ[2] != 0 {
		out = mhpblRotZ(out, rotXYZ[2])
	}
	return out
}

func mhpblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbasketball-*.tmp")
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
