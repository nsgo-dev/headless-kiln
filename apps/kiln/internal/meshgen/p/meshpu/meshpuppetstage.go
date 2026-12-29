package meshpu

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

var MeshpuppetstageCommand = &clikit.Command{
	Name:    "meshpuppetstage",
	Summary: "Generate procedural street puppet theater booth, marionette proscenium stage, and kamishibai story theater GLBs",
	Define:  mppsDefine,
}

const (
	mppsStylePunch      = "punch"
	mppsStyleMarionette = "marionette"
	mppsStyleKamishibai = "kamishibai"

	mppsDefaultStyle   = mppsStylePunch
	mppsDefaultCurtain = 0.65
	mppsDefaultSeed    = int64(1)
	mppsCylSegs        = 12
)

type mppsOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Curtain float64
	Lit     bool
	Props   bool
	Seed    int64
}

type mppsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Curtain   float64    `json:"curtain"`
	Lit       bool       `json:"lit"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mppsResult struct {
	clikit.Result
	mppsReport
}

func mppsDefaultOptions() mppsOptions {
	return mppsOptions{
		Style:   mppsDefaultStyle,
		Width:   0,
		Depth:   0,
		Height:  0,
		Curtain: mppsDefaultCurtain,
		Lit:     true,
		Props:   true,
		Seed:    mppsDefaultSeed,
	}
}

func mppsStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case mppsStyleMarionette:
		return 1.65, 1.05, 2.15
	case mppsStyleKamishibai:
		return 0.86, 0.62, 1.52
	default: // punch
		return 1.25, 0.92, 2.45
	}
}

func mppsValidStyle(style string) bool {
	switch style {
	case mppsStylePunch, mppsStyleMarionette, mppsStyleKamishibai:
		return true
	default:
		return false
	}
}

func mppsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mppsDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		curtain float64
		lit     bool
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "puppet theater `style`: punch, marionette, or kamishibai")
	fs.Float64Var(&width, "width", defaults.Width, "theater footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "theater footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall theater `height` in meters (0 uses style default)")
	fs.Float64Var(&curtain, "curtain", defaults.Curtain, "curtain draw or folding door opening `fraction` in [0, 1]")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate stage footlight bulbs or storyteller lantern")
	fs.BoolVar(&props, "props", defaults.Props, "include puppet clapping sticks, marionette cross-bars, or hyoshigi clappers")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for drapery and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh puppetstage takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh puppetstage needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mppsValidStyle(style) {
			return clikit.Usagef("-style must be punch, marionette, or kamishibai, got %q", style)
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
		if math.IsNaN(curtain) || math.IsInf(curtain, 0) || curtain < 0 || curtain > 1 {
			return clikit.Usagef("-curtain must be finite in [0, 1], got %v", curtain)
		}

		opts := mppsOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Curtain: curtain,
			Lit:     lit,
			Props:   props,
			Seed:    seed,
		}

		rep, err := mppsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mppsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpuppetstage"},
			mppsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, curtain=%.2f, lit=%t, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Curtain, rep.Lit, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Materials & Rig
// -----------------------------------------------------------------------------

type mppsMaterialSpec struct {
	name      string
	baseColor [3]float64
	metallic  float32
	roughness float32
	emissive  [3]float64
}

type mppsRig struct {
	timber       *mppsMesh
	darkWood     *mppsMesh
	canvasRed    *mppsMesh
	canvasCream  *mppsMesh
	velvet       *mppsMesh
	gold         *mppsMesh
	brass        *mppsMesh
	backdropSky  *mppsMesh
	backdropArt  *mppsMesh
	paper        *mppsMesh
	footlight    *mppsMesh
	footlightOff *mppsMesh
}

func mppsNewRig() *mppsRig {
	return &mppsRig{
		timber:       &mppsMesh{},
		darkWood:     &mppsMesh{},
		canvasRed:    &mppsMesh{},
		canvasCream:  &mppsMesh{},
		velvet:       &mppsMesh{},
		gold:         &mppsMesh{},
		brass:        &mppsMesh{},
		backdropSky:  &mppsMesh{},
		backdropArt:  &mppsMesh{},
		paper:        &mppsMesh{},
		footlight:    &mppsMesh{},
		footlightOff: &mppsMesh{},
	}
}

func mppsMaterialSlots(rig *mppsRig, style string) []struct {
	mesh *mppsMesh
	spec mppsMaterialSpec
} {
	timberSpec := mppsMaterialSpec{
		name:      "aged_timber",
		baseColor: mppsRGB(0x8c, 0x58, 0x32),
		metallic:  0.0,
		roughness: 0.72,
	}
	darkWoodSpec := mppsMaterialSpec{
		name:      "painted_wood_frame",
		baseColor: mppsRGB(0x2a, 0x1b, 0x16),
		metallic:  0.0,
		roughness: 0.56,
	}
	backdropSkySpec := mppsMaterialSpec{
		name:      "painted_backdrop_sky",
		baseColor: mppsRGB(0x3a, 0x72, 0xa8),
		metallic:  0.0,
		roughness: 0.80,
	}
	backdropArtSpec := mppsMaterialSpec{
		name:      "painted_backdrop_art",
		baseColor: mppsRGB(0xb8, 0xa5, 0x8a),
		metallic:  0.0,
		roughness: 0.78,
	}

	switch style {
	case mppsStyleMarionette:
		timberSpec = mppsMaterialSpec{
			name:      "baroque_mahogany",
			baseColor: mppsRGB(0x5a, 0x24, 0x18),
			metallic:  0.04,
			roughness: 0.42,
		}
		darkWoodSpec = mppsMaterialSpec{
			name:      "ebony_stage_deck",
			baseColor: mppsRGB(0x1f, 0x17, 0x15),
			metallic:  0.0,
			roughness: 0.50,
		}
		backdropSkySpec = mppsMaterialSpec{
			name:      "midnight_backdrop",
			baseColor: mppsRGB(0x18, 0x26, 0x4c),
			metallic:  0.0,
			roughness: 0.82,
		}
		backdropArtSpec = mppsMaterialSpec{
			name:      "storybook_castle_art",
			baseColor: mppsRGB(0x43, 0x5c, 0x4b),
			metallic:  0.0,
			roughness: 0.78,
		}
	case mppsStyleKamishibai:
		timberSpec = mppsMaterialSpec{
			name:      "hinoki_aged_wood",
			baseColor: mppsRGB(0x9b, 0x67, 0x3b),
			metallic:  0.0,
			roughness: 0.70,
		}
		darkWoodSpec = mppsMaterialSpec{
			name:      "lacquer_cedar_trim",
			baseColor: mppsRGB(0x42, 0x24, 0x16),
			metallic:  0.05,
			roughness: 0.46,
		}
		backdropSkySpec = mppsMaterialSpec{
			name:      "ukiyoe_indigo_sky",
			baseColor: mppsRGB(0x28, 0x4e, 0x7a),
			metallic:  0.0,
			roughness: 0.84,
		}
		backdropArtSpec = mppsMaterialSpec{
			name:      "kamishibai_vermilion",
			baseColor: mppsRGB(0xc8, 0x32, 0x24),
			metallic:  0.0,
			roughness: 0.76,
		}
	}

	return []struct {
		mesh *mppsMesh
		spec mppsMaterialSpec
	}{
		{rig.timber, timberSpec},
		{rig.darkWood, darkWoodSpec},
		{rig.canvasRed, mppsMaterialSpec{
			name:      "striped_canvas_red",
			baseColor: mppsRGB(0xb4, 0x1f, 0x24),
			metallic:  0.0,
			roughness: 0.86,
		}},
		{rig.canvasCream, mppsMaterialSpec{
			name:      "striped_canvas_cream",
			baseColor: mppsRGB(0xf0, 0xe4, 0xc8),
			metallic:  0.0,
			roughness: 0.88,
		}},
		{rig.velvet, mppsMaterialSpec{
			name:      "crimson_velvet_curtain",
			baseColor: mppsRGB(0x7c, 0x0f, 0x1c),
			metallic:  0.0,
			roughness: 0.92,
		}},
		{rig.gold, mppsMaterialSpec{
			name:      "gilded_baroque_gold",
			baseColor: mppsRGB(0xdc, 0xad, 0x38),
			metallic:  0.88,
			roughness: 0.28,
		}},
		{rig.brass, mppsMaterialSpec{
			name:      "aged_brass_hardware",
			baseColor: mppsRGB(0xb5, 0x89, 0x36),
			metallic:  0.82,
			roughness: 0.36,
		}},
		{rig.backdropSky, backdropSkySpec},
		{rig.backdropArt, backdropArtSpec},
		{rig.paper, mppsMaterialSpec{
			name:      "illustrated_story_paper",
			baseColor: mppsRGB(0xf2, 0xe9, 0xd2),
			metallic:  0.0,
			roughness: 0.85,
		}},
		{rig.footlight, mppsMaterialSpec{
			name:      "emissive_footlight",
			baseColor: mppsRGB(0xff, 0xd8, 0x88),
			metallic:  0.0,
			roughness: 0.25,
			emissive:  [3]float64{2.8, 1.95, 0.72},
		}},
		{rig.footlightOff, mppsMaterialSpec{
			name:      "unlit_footlight_glass",
			baseColor: mppsRGB(0xd8, 0xd0, 0xb8),
			metallic:  0.05,
			roughness: 0.22,
		}},
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mppsBuild(opts mppsOptions) (*scenemodel.Built, mppsReport, error) {
	if !mppsValidStyle(opts.Style) {
		return nil, mppsReport{}, fmt.Errorf("gen mesh puppetstage: unknown style %q", opts.Style)
	}
	defW, defD, defH := mppsStyleDefaults(opts.Style)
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

	rig := mppsNewRig()
	rng := mppsNewRNG(opts.Seed)

	switch opts.Style {
	case mppsStylePunch:
		mppsBuildPunch(rig, rng, resolved)
	case mppsStyleMarionette:
		mppsBuildMarionette(rig, rng, resolved)
	case mppsStyleKamishibai:
		mppsBuildKamishibai(rig, rng, resolved)
	}

	slots := mppsMaterialSlots(rig, opts.Style)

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
		return nil, mppsReport{}, errors.New("gen mesh puppetstage: generated empty mesh")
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

		mat := scenemodel.Material{
			Name:        s.spec.name,
			DoubleSided: s.spec.name == "crimson_velvet_curtain", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(s.spec.baseColor[0]),
				Y: float32(s.spec.baseColor[1]),
				Z: float32(s.spec.baseColor[2]),
				W: 1,
			},
			Metallic:  s.spec.metallic,
			Roughness: s.spec.roughness,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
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

	nodeName := "puppetstage_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mppsReport{}, fmt.Errorf("gen mesh puppetstage: attach node: %w", err)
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

	rep := mppsReport{
		Style:     opts.Style,
		Width:     resolved.Width,
		Depth:     resolved.Depth,
		Height:    resolved.Height,
		Curtain:   resolved.Curtain,
		Lit:       resolved.Lit,
		Props:     resolved.Props,
		Seed:      resolved.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mppsCleanVec3(bMin),
		BoundsMax: mppsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mppsWriteGLB(outPath string, opts mppsOptions) (mppsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mppsReport{}, errors.New("gen mesh puppetstage: output path is required")
	}
	built, rep, err := mppsBuild(opts)
	if err != nil {
		return mppsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mppsReport{}, fmt.Errorf("gen mesh puppetstage: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mppsReport{}, fmt.Errorf("gen mesh puppetstage: mkdir: %w", err)
	}
	if err := mppsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mppsReport{}, fmt.Errorf("gen mesh puppetstage: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Victorian Punch-and-Judy Street Puppet Theater Booth
// -----------------------------------------------------------------------------

func mppsBuildPunch(rig *mppsRig, rng *mppsRNG, opts mppsOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	postT := math.Max(0.045, w*0.042)
	sillY := h * 0.52
	stageTopY := h * 0.84
	roofY := h * 0.90

	// 1. Four sturdy wooden corner posts with square plinth bases & bottom rails.
	postXs := []float64{-halfW + postT*0.5, halfW - postT*0.5}
	postZs := []float64{-halfD + postT*0.5, halfD - postT*0.5}
	for _, px := range postXs {
		for _, pz := range postZs {
			rig.darkWood.addBox(px, roofY*0.5, pz, postT, roofY, postT)
			rig.timber.addBox(px, 0.035, pz, postT*1.45, 0.07, postT*1.45)
		}
	}
	// Base horizontal stretcher rails.
	rig.darkWood.addBox(0, 0.04, halfD-postT*0.5, w-postT, 0.055, postT*0.85)
	rig.darkWood.addBox(0, 0.04, -halfD+postT*0.5, w-postT, 0.055, postT*0.85)
	rig.darkWood.addBox(-halfW+postT*0.5, 0.04, 0, postT*0.85, 0.055, d-postT)
	rig.darkWood.addBox(halfW-postT*0.5, 0.04, 0, postT*0.85, 0.055, d-postT)

	// 2. Iconic red-and-white vertical striped canvas booth skirt (front, sides, rear).
	// Front skirt runs from base up to sillY; sides and rear run up to roofY.
	canvasT := 0.016
	frontStripes := 9
	if frontStripes%2 == 0 {
		frontStripes++
	}
	innerW := w - postT*1.6
	stripeW := innerW / float64(frontStripes)
	for i := 0; i < frontStripes; i++ {
		sx := -innerW*0.5 + (float64(i)+0.5)*stripeW
		target := rig.canvasRed
		if i%2 == 1 {
			target = rig.canvasCream
		}
		// Subtle organic billow per stripe for lively fabric silhouette.
		billow := (rng.float64() - 0.5) * 0.004
		target.addBox(sx, (0.06+sillY)*0.5, halfD-postT*0.35+billow, stripeW*1.01, sillY-0.06, canvasT)
		// Rear wall full height.
		target.addBox(sx, (0.06+roofY)*0.5, -halfD+postT*0.35-billow, stripeW*1.01, roofY-0.06, canvasT)
	}

	sideStripes := 7
	innerD := d - postT*1.6
	sideStripeW := innerD / float64(sideStripes)
	for i := 0; i < sideStripes; i++ {
		sz := -innerD*0.5 + (float64(i)+0.5)*sideStripeW
		target := rig.canvasRed
		if i%2 == 1 {
			target = rig.canvasCream
		}
		billow := (rng.float64() - 0.5) * 0.004
		target.addBox(-halfW+postT*0.35-billow, (0.06+roofY)*0.5, sz, canvasT, roofY-0.06, sideStripeW*1.01)
		target.addBox(halfW-postT*0.35+billow, (0.06+roofY)*0.5, sz, canvasT, roofY-0.06, sideStripeW*1.01)
	}

	// 3. Elevated projecting proscenium playboard sill with molded trim & brackets.
	sillDepth := d*0.24 + 0.10
	sillCenterZ := halfD + sillDepth*0.22
	rig.timber.addBox(0, sillY, sillCenterZ, w*1.06, 0.048, sillDepth)
	rig.gold.addBox(0, sillY-0.012, sillCenterZ+sillDepth*0.5+0.006, w*1.07, 0.022, 0.014)
	// Decorative corbel brackets supporting the overhanging playboard.
	for _, bx := range []float64{-w * 0.36, w * 0.36} {
		rig.darkWood.addBox(bx, sillY-0.085, halfD+0.045, 0.04, 0.13, 0.11)
		rig.gold.addBox(bx, sillY-0.085, halfD+0.102, 0.026, 0.09, 0.012)
	}
	// Interior puppet-operator shelf / inner frame around opening.
	openW := w - postT*2.8
	openH := stageTopY - (sillY + 0.024)
	rig.timber.addBox(-openW*0.5-0.028, sillY+openH*0.5+0.02, halfD-0.02, 0.056, openH+0.04, 0.075)
	rig.timber.addBox(openW*0.5+0.028, sillY+openH*0.5+0.02, halfD-0.02, 0.056, openH+0.04, 0.075)
	rig.gold.addBox(-openW*0.5-0.028, sillY+openH*0.5+0.02, halfD+0.02, 0.02, openH, 0.012)
	rig.gold.addBox(openW*0.5+0.028, sillY+openH*0.5+0.02, halfD+0.02, 0.02, openH, 0.012)

	// 4. Scalloped valance crown & Victorian crest sign board above the proscenium.
	valanceY := stageTopY + 0.03
	rig.darkWood.addBox(0, valanceY+0.04, halfD+0.01, w*1.04, 0.11, 0.07)
	rig.gold.addBox(0, valanceY+0.095, halfD+0.048, w*1.05, 0.018, 0.016)
	// Scalloped crimson velvet pelmet teeth along the upper edge of the opening.
	scallops := 7
	scW := openW / float64(scallops)
	for i := 0; i < scallops; i++ {
		sx := -openW*0.5 + (float64(i)+0.5)*scW
		rig.velvet.addArchRing(sx, stageTopY+0.005, halfD+0.015, 0.0, scW*0.48, 0.022, math.Pi, 2*math.Pi, 8)
		rig.gold.addSphere(sx, stageTopY-scW*0.48, halfD+0.024, 0.011, 0.014, 0.011, 8, 6)
	}
	// Ornate seaside arched pediment crest ("PUNCH & JUDY" signboard plaque).
	crestH := h - roofY
	rig.darkWood.addArchRing(0, roofY, halfD+0.015, 0.0, w*0.36, 0.055, 0, math.Pi, 16)
	rig.gold.addArchRing(0, roofY, halfD+0.044, w*0.31, w*0.36, 0.016, 0, math.Pi, 16)
	// Decorative central gold crown/medallion on crest.
	rig.gold.addSphere(0, roofY+math.Min(crestH*0.55, w*0.17), halfD+0.052, w*0.065, w*0.065, 0.018, 12, 8)
	// Corner gilded orb finials atop the front posts.
	for _, fx := range []float64{-halfW + postT*0.5, halfW - postT*0.5} {
		rig.gold.addCylinder([3]float64{fx, roofY, halfD + 0.01}, [3]float64{fx, roofY + 0.07, halfD + 0.01}, 0.024, 0.012, 10, true, true)
		rig.gold.addSphere(fx, roofY+0.095, halfD+0.01, 0.032, 0.036, 0.032, 10, 8)
	}

	// 5. Pitched striped canvas canopy roof overhanging the booth.
	roofOverW := w * 1.08
	roofOverD := d * 1.12
	roofMidY := roofY + 0.055
	roofSlope := 0.14
	for i := 0; i < frontStripes; i++ {
		sx := -roofOverW*0.5 + (float64(i)+0.5)*(roofOverW/float64(frontStripes))
		target := rig.canvasRed
		if i%2 == 1 {
			target = rig.canvasCream
		}
		target.addOrientedBox(
			[3]float64{sx, roofMidY, 0.0},
			[3]float64{(roofOverW / float64(frontStripes)) * 1.01, 0.024, roofOverD},
			[3]float64{-roofSlope, 0, 0},
		)
	}

	// 6. Brass curtain rod & pleated crimson velvet side curtains controlled by -curtain.
	rodY := stageTopY - 0.015
	rodZ := halfD - 0.055
	rig.brass.addCylinder(
		[3]float64{-openW*0.5 - 0.02, rodY, rodZ},
		[3]float64{openW*0.5 + 0.02, rodY, rodZ},
		0.012, 0.012, 10, true, true,
	)
	mppsAddStageCurtains(rig, -openW*0.5, openW*0.5, sillY+0.032, rodY-0.01, rodZ, opts.Curtain, 6, rng)

	// 7. Painted fairytale castle backdrop panel inside the rear of the stage opening.
	backZ := -halfD + postT + 0.045
	backY0 := sillY + 0.02
	backY1 := stageTopY + 0.04
	backH := backY1 - backY0
	rig.backdropSky.addBox(0, (backY0+backY1)*0.5, backZ, openW*0.98, backH, 0.018)
	// Raised castle silhouette on backdrop.
	castleY := backY0 + backH*0.28
	rig.backdropArt.addBox(0, castleY, backZ+0.016, openW*0.42, backH*0.44, 0.016)
	// Left and right castle turrets with conical roofs.
	for _, tx := range []float64{-openW * 0.24, openW * 0.24} {
		rig.backdropArt.addBox(tx, backY0+backH*0.36, backZ+0.018, openW*0.13, backH*0.56, 0.018)
		rig.canvasRed.addCylinder(
			[3]float64{tx, backY0 + backH*0.64, backZ + 0.022},
			[3]float64{tx, backY0 + backH*0.84, backZ + 0.022},
			openW*0.085, 0.004, 10, true, true,
		)
	}
	// Central keep spire & arched castle gate.
	rig.backdropArt.addBox(0, backY0+backH*0.56, backZ+0.018, openW*0.14, backH*0.26, 0.018)
	rig.canvasRed.addCylinder(
		[3]float64{0, backY0 + backH*0.69, backZ + 0.022},
		[3]float64{0, backY0 + backH*0.88, backZ + 0.022},
		openW*0.09, 0.004, 10, true, true,
	)
	rig.darkWood.addArchRing(0, backY0+backH*0.10, backZ+0.026, 0, openW*0.075, 0.012, 0, math.Pi, 10)
	// Painted clouds in upper corners.
	rig.paper.addSphere(-openW*0.32, backY0+backH*0.80, backZ+0.015, openW*0.08, backH*0.045, 0.01, 10, 6)
	rig.paper.addSphere(openW*0.30, backY0+backH*0.76, backZ+0.015, openW*0.09, backH*0.048, 0.01, 10, 6)

	// 8. Row of glowing Victorian footlight bulbs in brass hoods along the playboard sill.
	bulbCount := 5
	bulbMesh := rig.footlight
	if !opts.Lit {
		bulbMesh = rig.footlightOff
	}
	footZ := sillCenterZ + sillDepth*0.32
	for i := 0; i < bulbCount; i++ {
		t := float64(i) / float64(bulbCount-1)
		bx := -openW*0.42 + t*(openW*0.84)
		// Brass curved reflector hood facing inward toward the puppets.
		rig.brass.addArchRing(bx, sillY+0.025, footZ+0.016, 0.018, 0.028, 0.026, 0, math.Pi, 10)
		rig.brass.addCylinder([3]float64{bx, sillY + 0.024, footZ}, [3]float64{bx, sillY + 0.036, footZ}, 0.014, 0.012, 8, true, true)
		bulbMesh.addSphere(bx, sillY+0.046, footZ-0.002, 0.014, 0.017, 0.014, 10, 8)
	}

	// 9. Props: Punch wooden clapping sticks (slapstick) on the playboard & brass bell.
	if opts.Props {
		// Slapstick resting diagonally on the right playboard sill.
		stickCenter := [3]float64{openW * 0.24, sillY + 0.036, sillCenterZ - 0.02}
		rig.timber.addOrientedBox(stickCenter, [3]float64{0.34, 0.014, 0.034}, [3]float64{0, 0.26 + (rng.float64()-0.5)*0.08, 0})
		rig.timber.addOrientedBox(
			[3]float64{stickCenter[0] + 0.02, stickCenter[1] + 0.016, stickCenter[2] - 0.005},
			[3]float64{0.28, 0.010, 0.032},
			[3]float64{0, 0.26, 0.06},
		)
		rig.brass.addOrientedBox(
			[3]float64{stickCenter[0] - 0.10, stickCenter[1] + 0.006, stickCenter[2] + 0.026},
			[3]float64{0.025, 0.024, 0.038},
			[3]float64{0, 0.26, 0},
		)
		// Small gilded puppet jester crown prop on the left ledge.
		crownX := -openW * 0.30
		crownZ := sillCenterZ - 0.02
		rig.gold.addCylinder([3]float64{crownX, sillY + 0.025, crownZ}, [3]float64{crownX, sillY + 0.065, crownZ}, 0.038, 0.044, 10, true, true)
		for p := 0; p < 5; p++ {
			ang := float64(p) * 2 * math.Pi / 5
			px := crownX + math.Cos(ang)*0.040
			pz := crownZ + math.Sin(ang)*0.040
			rig.gold.addSphere(px, sillY+0.072, pz, 0.010, 0.010, 0.010, 8, 6)
		}
		// Hanging brass town-crier bell on right front post.
		bellX := halfW + 0.055
		bellY := sillY + 0.14
		rig.brass.addBox(halfW+0.028, bellY+0.055, halfD-0.02, 0.06, 0.014, 0.014)
		rig.brass.addCylinder([3]float64{bellX, bellY + 0.048, halfD - 0.02}, [3]float64{bellX, bellY - 0.01, halfD - 0.02}, 0.014, 0.036, 10, true, true)
		rig.gold.addSphere(bellX, bellY-0.018, halfD-0.02, 0.010, 0.010, 0.010, 8, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Ornate Baroque Fairytale Marionette Proscenium Stage
// -----------------------------------------------------------------------------

func mppsBuildMarionette(rig *mppsRig, rng *mppsRNG, opts mppsOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	plinthH := h * 0.22
	stageDeckY := plinthH
	prosceniumTopY := h * 0.78
	openW := w * 0.68
	pilasterW := (w - openW) * 0.5

	// 1. Elevated baroque carved-wood stage base/plinth with gilded paneling & projecting apron.
	rig.timber.addBox(0, plinthH*0.5, -0.02, w*0.98, plinthH, d*0.92)
	// Base molding skirt & top deck cornice.
	rig.darkWood.addBox(0, 0.035, 0, w*1.04, 0.07, d*0.98)
	rig.darkWood.addBox(0, stageDeckY+0.02, 0.04, w*1.04, 0.042, d*1.04)
	rig.gold.addBox(0, stageDeckY+0.02, halfD+0.062, w*1.04, 0.018, 0.016)
	// Recessed decorative panels with gilded frames along the front plinth.
	panelCount := 3
	panelSpan := w * 0.88
	panelW := panelSpan/float64(panelCount) - 0.05
	for i := 0; i < panelCount; i++ {
		px := -panelSpan*0.5 + (float64(i)+0.5)*(panelSpan/float64(panelCount))
		rig.darkWood.addBox(px, plinthH*0.52, halfD*0.92-0.01, panelW, plinthH*0.56, 0.022)
		rig.gold.addBox(px, plinthH*0.52+plinthH*0.28, halfD*0.92+0.005, panelW+0.02, 0.016, 0.016)
		rig.gold.addBox(px, plinthH*0.52-plinthH*0.28, halfD*0.92+0.005, panelW+0.02, 0.016, 0.016)
		rig.gold.addBox(px-panelW*0.5, plinthH*0.52, halfD*0.92+0.005, 0.016, plinthH*0.58, 0.016)
		rig.gold.addBox(px+panelW*0.5, plinthH*0.52, halfD*0.92+0.005, 0.016, plinthH*0.58, 0.016)
	}

	// 2. Stage house side & rear walls + planked stage deck floor.
	wallH := prosceniumTopY - stageDeckY
	rig.darkWood.addBox(-halfW+0.035, stageDeckY+wallH*0.5, -0.04, 0.07, wallH, d*0.86)
	rig.darkWood.addBox(halfW-0.035, stageDeckY+wallH*0.5, -0.04, 0.07, wallH, d*0.86)
	rig.darkWood.addBox(0, stageDeckY+wallH*0.5, -halfD+0.04, w*0.96, wallH, 0.07)

	// 3. Twin fluted baroque proscenium pilasters with gilded capitals & plinths.
	pilasterH := prosceniumTopY - stageDeckY
	for _, side := range []float64{-1, 1} {
		px := side * (openW*0.5 + pilasterW*0.5)
		pz := halfD - 0.07
		rig.timber.addBox(px, stageDeckY+pilasterH*0.5, pz, pilasterW*0.92, pilasterH, 0.14)
		// Fluted vertical half-columns on front face of each pilaster.
		for _, off := range []float64{-pilasterW * 0.24, 0, pilasterW * 0.24} {
			rig.gold.addCylinder(
				[3]float64{px + off, stageDeckY + 0.12, pz + 0.072},
				[3]float64{px + off, prosceniumTopY - 0.10, pz + 0.072},
				0.018, 0.016, 8, true, true,
			)
		}
		// Pilaster base plinth & gilded baroque capital.
		rig.gold.addBox(px, stageDeckY+0.08, pz+0.01, pilasterW*1.04, 0.09, 0.17)
		rig.gold.addBox(px, prosceniumTopY-0.05, pz+0.01, pilasterW*1.08, 0.10, 0.18)
	}

	// 4. Grand raised arched baroque pediment crest with gilded scrollwork & sunburst medallion.
	archZ := halfD - 0.06
	entabY := prosceniumTopY + 0.055
	rig.timber.addBox(0, entabY, archZ, w*1.04, 0.11, 0.18)
	rig.gold.addBox(0, entabY+0.062, archZ+0.02, w*1.08, 0.026, 0.20)
	rig.gold.addBox(0, entabY-0.058, archZ+0.02, w*1.04, 0.022, 0.19)

	// Semicircular raised baroque arch crest above the entablature.
	crestR := math.Min(w*0.32, (h-entabY)*0.82)
	rig.timber.addArchRing(0, entabY+0.05, archZ, 0.0, crestR, 0.12, 0, math.Pi, 18)
	rig.gold.addArchRing(0, entabY+0.05, archZ+0.055, crestR*0.78, crestR*1.03, 0.032, 0, math.Pi, 18)
	// Central sunburst medallion with radiating gilded rays.
	sunY := entabY + 0.05 + crestR*0.44
	rig.gold.addSphere(0, sunY, archZ+0.065, crestR*0.20, crestR*0.20, 0.035, 12, 8)
	for i := 0; i < 9; i++ {
		ang := math.Pi*0.1 + float64(i)*(math.Pi*0.8/8.0)
		p0 := [3]float64{math.Cos(ang) * crestR * 0.18, sunY + math.Sin(ang)*crestR*0.18, archZ + 0.068}
		p1 := [3]float64{math.Cos(ang) * crestR * 0.56, sunY + math.Sin(ang)*crestR*0.56, archZ + 0.068}
		rig.gold.addCylinder(p0, p1, 0.012, 0.004, 6, true, true)
	}
	// Turned gilded corner urn finials on top of the entablature.
	for _, side := range []float64{-1, 1} {
		fx := side * (halfW - pilasterW*0.35)
		fy := entabY + 0.075
		rig.gold.addCylinder([3]float64{fx, fy, archZ + 0.01}, [3]float64{fx, fy + 0.06, archZ + 0.01}, 0.042, 0.022, 10, true, true)
		rig.gold.addSphere(fx, fy+0.105, archZ+0.01, 0.046, 0.055, 0.046, 10, 8)
		rig.gold.addCylinder([3]float64{fx, fy + 0.15, archZ + 0.01}, [3]float64{fx, fy + 0.21, archZ + 0.01}, 0.018, 0.005, 8, true, true)
	}

	// 5. Swagged crimson velvet top valance with gilded fringe tassels & pleated side curtains.
	valanceY := prosceniumTopY - 0.02
	swagCount := 3
	swagW := openW / float64(swagCount)
	for i := 0; i < swagCount; i++ {
		sx := -openW*0.5 + (float64(i)+0.5)*swagW
		rig.velvet.addArchRing(sx, valanceY, archZ-0.04, swagW*0.18, swagW*0.50, 0.036, math.Pi, 2*math.Pi, 12)
		rig.gold.addArchRing(sx, valanceY, archZ-0.02, swagW*0.46, swagW*0.51, 0.016, math.Pi, 2*math.Pi, 12)
		// Hanging gold tassels at swag junctions.
		if i > 0 {
			jx := -openW*0.5 + float64(i)*swagW
			rig.gold.addCylinder([3]float64{jx, valanceY, archZ - 0.02}, [3]float64{jx, valanceY - 0.11, archZ - 0.02}, 0.010, 0.018, 8, true, true)
		}
	}
	// Pleated crimson velvet stage curtains controlled by -curtain.
	mppsAddStageCurtains(rig, -openW*0.5, openW*0.5, stageDeckY+0.045, prosceniumTopY-0.03, archZ-0.09, opts.Curtain, 8, rng)

	// 6. Layered fairytale midnight backdrop inside the stage house.
	backZ := -halfD + 0.10
	backH := wallH * 0.92
	backCY := stageDeckY + backH*0.5 + 0.04
	rig.backdropSky.addBox(0, backCY, backZ, openW*1.12, backH, 0.02)
	// Gilded crescent moon & star accents in upper backdrop.
	rig.gold.addArchRing(openW*0.26, stageDeckY+backH*0.76, backZ+0.018, 0.05, 0.09, 0.012, 0.4, math.Pi*1.65, 12)
	for _, st := range [][2]float64{{-0.28, 0.80}, {-0.10, 0.84}, {0.06, 0.78}, {-0.20, 0.68}} {
		rig.gold.addSphere(openW*st[0], stageDeckY+backH*st[1], backZ+0.018, 0.016, 0.016, 0.008, 6, 4)
	}
	// Layered painted hills / fairytale woods silhouette.
	rig.backdropArt.addArchRing(-openW*0.22, stageDeckY+0.05, backZ+0.022, 0, openW*0.36, 0.018, 0, math.Pi, 14)
	rig.backdropArt.addArchRing(openW*0.24, stageDeckY+0.05, backZ+0.028, 0, openW*0.32, 0.018, 0, math.Pi, 14)
	// Distant painted fairytale spire.
	rig.paper.addBox(0, stageDeckY+backH*0.32, backZ+0.034, openW*0.14, backH*0.36, 0.014)
	rig.velvet.addCylinder(
		[3]float64{0, stageDeckY + backH*0.50, backZ + 0.038},
		[3]float64{0, stageDeckY + backH*0.66, backZ + 0.038},
		openW*0.085, 0.004, 10, true, true,
	)

	// 7. Row of brass scallop-shell footlight hoods along the front apron.
	shellCount := 7
	bulbMesh := rig.footlight
	if !opts.Lit {
		bulbMesh = rig.footlightOff
	}
	apronZ := halfD + 0.015
	for i := 0; i < shellCount; i++ {
		t := float64(i) / float64(shellCount-1)
		fx := -openW*0.46 + t*(openW*0.92)
		curveZ := apronZ + math.Sin(t*math.Pi)*0.035
		rig.brass.addArchRing(fx, stageDeckY+0.042, curveZ+0.014, 0.014, 0.034, 0.024, 0, math.Pi, 10)
		bulbMesh.addSphere(fx, stageDeckY+0.060, curveZ-0.004, 0.014, 0.016, 0.014, 10, 8)
	}

	// 8. Props: Overhead rigging batten & suspended wooden marionette control cross-bars.
	if opts.Props {
		battenY := prosceniumTopY - 0.06
		rig.darkWood.addBox(0, battenY, -0.05, openW*1.08, 0.035, 0.04)
		// Two hanging wooden marionette cross-bar controllers with vertical strings.
		for idx, cx := range []float64{-openW * 0.20, openW * 0.22} {
			ctrlY := prosceniumTopY - 0.26 - float64(idx)*0.05
			ctrlZ := -0.04 + float64(idx)*0.08
			yaw := (rng.float64() - 0.5) * 0.35
			// Support cord from batten to controller.
			rig.brass.addCylinder([3]float64{cx, battenY, ctrlZ}, [3]float64{cx, ctrlY + 0.02, ctrlZ}, 0.004, 0.004, 6, false, false)
			// Cross-bar controller (long spine + perpendicular arm bar).
			rig.timber.addOrientedBox([3]float64{cx, ctrlY, ctrlZ}, [3]float64{0.24, 0.016, 0.022}, [3]float64{0, yaw, 0})
			rig.timber.addOrientedBox([3]float64{cx, ctrlY, ctrlZ}, [3]float64{0.022, 0.016, 0.18}, [3]float64{0, yaw, 0})
			rig.gold.addSphere(cx, ctrlY+0.016, ctrlZ, 0.012, 0.012, 0.012, 8, 6)
			// Four marionette control strings descending into the stage.
			stringBottomY := stageDeckY + 0.22
			for _, off := range [][2]float64{{-0.10, 0}, {0.10, 0}, {0, -0.08}, {0, 0.08}} {
				ro := mppsRotY([3]float64{off[0], 0, off[1]}, yaw)
				rig.paper.addCylinder(
					[3]float64{cx + ro[0], ctrlY - 0.008, ctrlZ + ro[2]},
					[3]float64{cx + ro[0]*0.65, stringBottomY, ctrlZ + ro[2]*0.65},
					0.0025, 0.0025, 5, false, false,
				)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Showa-Era Japanese Kamishibai Picture-Story Theater
// -----------------------------------------------------------------------------

func mppsBuildKamishibai(rig *mppsRig, rng *mppsRNG, opts mppsOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	trestleH := h * 0.58
	boxW := w * 0.78
	boxD := d * 0.44
	boxH := h * 0.36
	boxBaseY := trestleH

	// 1. Splayed four-legged wooden display trestle stand with cross-braces & candy drawer.
	legTopW := boxW * 0.44
	legBotW := w * 0.46
	legTopD := boxD * 0.65
	legBotD := d * 0.46
	legR := math.Max(0.020, w*0.026)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := [3]float64{sx * legBotW, 0, sz * legBotD}
			pTop := [3]float64{sx * legTopW, trestleH, sz * legTopD}
			rig.timber.addCylinder(pBot, pTop, legR, legR*0.92, 8, true, true)
			// Protective dark wood foot cap.
			rig.darkWood.addCylinder(pBot, [3]float64{
				pBot[0] + (pTop[0]-pBot[0])*0.07,
				trestleH * 0.07,
				pBot[2] + (pTop[2]-pBot[2])*0.07,
			}, legR*1.12, legR*1.08, 8, true, true)
		}
	}
	// Horizontal side and front/rear trestle stretchers.
	midY := trestleH * 0.34
	midX := legBotW + (legTopW-legBotW)*0.34
	midZ := legBotD + (legTopD-legBotD)*0.34
	rig.timber.addBox(0, midY, midZ, midX*2, 0.032, 0.032)
	rig.timber.addBox(0, midY, -midZ, midX*2, 0.032, 0.032)
	rig.timber.addBox(-midX, midY, 0, 0.032, 0.032, midZ*2)
	rig.timber.addBox(midX, midY, 0, 0.032, 0.032, midZ*2)

	// Storyteller's candy-tray drawer box & top mounting table deck.
	trayY := trestleH - 0.11
	rig.timber.addBox(0, trayY, 0, boxW*0.96, 0.14, boxD*1.48)
	rig.darkWood.addBox(0, trayY, boxD*0.74+0.012, boxW*0.82, 0.10, 0.018)
	rig.brass.addSphere(0, trayY, boxD*0.74+0.032, 0.016, 0.016, 0.016, 10, 8)
	// Top mounting shelf/ledge extending forward for clappers.
	rig.darkWood.addBox(0, trestleH, 0.03, boxW*1.14, 0.036, boxD*1.68)

	// 2. Traditional Japanese wooden kamishibai theater box (butai) with roof eaves.
	boxCY := boxBaseY + 0.018 + boxH*0.5
	frameT := 0.042
	// Rear panel, top, bottom, and side walls of the theater box (right side has card slot).
	rig.timber.addBox(0, boxCY, -boxD*0.5+0.014, boxW, boxH, 0.028)
	rig.timber.addBox(0, boxBaseY+0.018+frameT*0.5, 0, boxW, frameT, boxD)
	rig.timber.addBox(0, boxBaseY+0.018+boxH-frameT*0.5, 0, boxW, frameT, boxD)
	rig.timber.addBox(-boxW*0.5+frameT*0.5, boxCY, 0, frameT, boxH, boxD)
	// Right wall split into front/rear posts leaving a vertical card-sliding slot.
	rig.timber.addBox(boxW*0.5-frameT*0.5, boxCY, boxD*0.28, frameT, boxH, boxD*0.36)
	rig.timber.addBox(boxW*0.5-frameT*0.5, boxCY, -boxD*0.28, frameT, boxH, boxD*0.36)

	// Stepped Japanese gable eaves (hisashi) & brass corner brackets.
	eaveY := boxBaseY + 0.018 + boxH + 0.022
	rig.darkWood.addBox(0, eaveY, 0.01, boxW*1.14, 0.032, boxD*1.26)
	rig.darkWood.addBox(0, eaveY+0.028, 0.0, boxW*1.02, 0.028, boxD*1.04)
	rig.timber.addBox(0, eaveY+0.052, 0.0, boxW*0.92, 0.024, 0.055)
	// Brass decorative corner brackets on the front box frame.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{boxBaseY + 0.04, boxBaseY + boxH - 0.01} {
			rig.brass.addBox(sx*(boxW*0.5-0.018), sy, boxD*0.5+0.004, 0.044, 0.032, 0.010)
		}
	}

	// 3. Framed illustrated kamishibai story card recessed inside the theater box.
	cardW := boxW - frameT*2.2
	cardH := boxH - frameT*2.2
	cardZ := -boxD*0.5 + 0.052
	rig.paper.addBox(0, boxCY, cardZ, cardW, cardH, 0.012)
	// Painted indigo sky inner rectangle.
	rig.backdropSky.addBox(0, boxCY+cardH*0.04, cardZ+0.009, cardW*0.88, cardH*0.78, 0.008)
	// Rising vermilion sun disc.
	rig.backdropArt.addSphere(cardW*0.22, boxCY+cardH*0.20, cardZ+0.015, cardW*0.10, cardW*0.10, 0.006, 12, 8)
	// Mount Fuji layered silhouette (indigo base + snow-white paper cap).
	rig.darkWood.addCylinder(
		[3]float64{-cardW * 0.06, boxCY - cardH*0.32, cardZ + 0.014},
		[3]float64{-cardW * 0.06, boxCY + cardH*0.14, cardZ + 0.014},
		cardW*0.30, cardW*0.075, 4, true, true,
	)
	rig.paper.addCylinder(
		[3]float64{-cardW * 0.06, boxCY + cardH*0.02, cardZ + 0.016},
		[3]float64{-cardW * 0.06, boxCY + cardH*0.15, cardZ + 0.016},
		cardW*0.135, cardW*0.072, 4, true, true,
	)
	// Stylized wave crests along the bottom of the story card.
	for i := 0; i < 4; i++ {
		wx := -cardW*0.32 + float64(i)*(cardW*0.21)
		rig.paper.addArchRing(wx, boxCY-cardH*0.34, cardZ+0.017, cardW*0.04, cardW*0.085, 0.008, 0, math.Pi, 8)
	}

	// 4. Hinged folding wooden doors (left, right, and top flip-up header) driven by -curtain (0..1).
	doorOpenAngle := opts.Curtain * (math.Pi * 0.72) // up to ~130 deg swing open
	doorH := boxH - frameT*1.6
	doorW := (boxW - frameT*1.6) * 0.5
	doorT := 0.022
	doorZ := boxD*0.5 + 0.008

	// Left wing door hinged along left frame edge.
	leftHinge := [3]float64{-boxW*0.5 + frameT*0.8, boxCY, doorZ}
	rig.darkWood.addHingedBox(leftHinge, [3]float64{doorW * 0.5, 0, 0}, [3]float64{doorW, doorH, doorT}, 'y', -doorOpenAngle)
	rig.timber.addHingedBox(leftHinge, [3]float64{doorW * 0.5, 0, doorT * 0.38}, [3]float64{doorW * 0.78, doorH * 0.80, doorT * 0.45}, 'y', -doorOpenAngle)
	rig.brass.addHingedBox(leftHinge, [3]float64{0.035, doorH * 0.30, doorT * 0.55}, [3]float64{0.065, 0.022, 0.008}, 'y', -doorOpenAngle)
	rig.brass.addHingedBox(leftHinge, [3]float64{0.035, -doorH * 0.30, doorT * 0.55}, [3]float64{0.065, 0.022, 0.008}, 'y', -doorOpenAngle)

	// Right wing door hinged along right frame edge.
	rightHinge := [3]float64{boxW*0.5 - frameT*0.8, boxCY, doorZ}
	rig.darkWood.addHingedBox(rightHinge, [3]float64{-doorW * 0.5, 0, 0}, [3]float64{doorW, doorH, doorT}, 'y', doorOpenAngle)
	rig.timber.addHingedBox(rightHinge, [3]float64{-doorW * 0.5, 0, doorT * 0.38}, [3]float64{doorW * 0.78, doorH * 0.80, doorT * 0.45}, 'y', doorOpenAngle)
	rig.brass.addHingedBox(rightHinge, [3]float64{-0.035, doorH * 0.30, doorT * 0.55}, [3]float64{0.065, 0.022, 0.008}, 'y', doorOpenAngle)
	rig.brass.addHingedBox(rightHinge, [3]float64{-0.035, -doorH * 0.30, doorT * 0.55}, [3]float64{0.065, 0.022, 0.008}, 'y', doorOpenAngle)

	// Top flip-up decorative header board hinged along top front edge.
	topHinge := [3]float64{0, boxBaseY + 0.018 + boxH - frameT*0.4, doorZ + 0.012}
	topFlipAngle := opts.Curtain * (math.Pi * 0.62)
	topPanelH := boxH * 0.24
	rig.darkWood.addHingedBox(topHinge, [3]float64{0, -topPanelH * 0.5, 0}, [3]float64{boxW * 0.94, topPanelH, 0.018}, 'x', -topFlipAngle)
	rig.gold.addHingedBox(topHinge, [3]float64{0, -topPanelH * 0.5, 0.011}, [3]float64{boxW * 0.72, topPanelH * 0.45, 0.008}, 'x', -topFlipAngle)

	// 5. Warm hanging Japanese paper lantern (chochin) on an iron/brass arm on the left side.
	armY := boxBaseY + boxH*0.86
	armX := -boxW*0.5 - 0.14
	rig.brass.addCylinder([3]float64{-boxW * 0.5, armY, 0.02}, [3]float64{armX, armY + 0.03, 0.06}, 0.009, 0.008, 8, true, true)
	rig.brass.addCylinder([3]float64{armX, armY + 0.03, 0.06}, [3]float64{armX, armY - 0.05, 0.06}, 0.005, 0.005, 6, true, true)
	lanternY := armY - 0.14
	lanternMesh := rig.footlight
	if !opts.Lit {
		lanternMesh = rig.footlightOff
	}
	lanternMesh.addSphere(armX, lanternY, 0.06, 0.068, 0.095, 0.068, 12, 8)
	rig.darkWood.addCylinder([3]float64{armX, lanternY + 0.088, 0.06}, [3]float64{armX, lanternY + 0.106, 0.06}, 0.034, 0.030, 10, true, true)
	rig.darkWood.addCylinder([3]float64{armX, lanternY - 0.106, 0.06}, [3]float64{armX, lanternY - 0.088, 0.06}, 0.030, 0.034, 10, true, true)

	// 6. Props: Traditional wooden hyoshigi clappers with crimson cord & spare story card stack.
	if opts.Props {
		ledgeY := trestleH + 0.032
		ledgeZ := boxD*0.5 + 0.10
		jitter := (rng.float64() - 0.5) * 0.06
		// Pair of hardwood hyoshigi clappers resting on the front ledge.
		rig.timber.addOrientedBox([3]float64{-0.10, ledgeY, ledgeZ}, [3]float64{0.18, 0.026, 0.032}, [3]float64{0, 0.18 + jitter, 0})
		rig.timber.addOrientedBox([3]float64{0.10, ledgeY, ledgeZ + 0.01}, [3]float64{0.18, 0.026, 0.032}, [3]float64{0, -0.22 + jitter, 0})
		// Connecting braided crimson cord between the two clappers.
		rig.velvet.addCylinder([3]float64{-0.02, ledgeY + 0.006, ledgeZ + 0.012}, [3]float64{0.02, ledgeY + 0.006, ledgeZ + 0.016}, 0.006, 0.006, 6, true, true)
		// Spare stack of story cards protruding slightly from the right sliding slot.
		rig.paper.addBox(boxW*0.5+0.025, boxCY, 0.0, 0.075, cardH*0.92, 0.028)
	}
}

// -----------------------------------------------------------------------------
// Shared pleated crimson velvet stage curtains
// -----------------------------------------------------------------------------

func mppsAddStageCurtains(rig *mppsRig, xMin, xMax, y0, y1, zFront, openFrac float64, pleatsPerSide int, rng *mppsRNG) {
	span := xMax - xMin
	halfSpan := span * 0.5
	// At openFrac=0, each curtain covers halfSpan (meeting cleanly in the center).
	// At openFrac=1, each curtain bunches tightly to 22% of halfSpan on its side.
	panelW := halfSpan * (1.0 - 0.78*openFrac)
	if panelW < halfSpan*0.18 {
		panelW = halfSpan * 0.18
	}
	depthAmp := 0.018 + 0.022*openFrac
	tieback := openFrac * 0.55
	phaseL := rng.float64() * 2 * math.Pi
	phaseR := rng.float64() * 2 * math.Pi

	// Left curtain panel.
	rig.velvet.addCurtainPanel(xMin, xMin+panelW, y0, y1, zFront, depthAmp, pleatsPerSide, -1.0, tieback, phaseL)
	// Right curtain panel.
	rig.velvet.addCurtainPanel(xMax-panelW, xMax, y0, y1, zFront, depthAmp, pleatsPerSide, 1.0, tieback, phaseR)

	// Gilded tieback cords when curtains are drawn open.
	if openFrac > 0.18 {
		tieY := y0 + (y1-y0)*0.38
		leftEdge := xMin + panelW*(1.0-0.30*tieback)
		rightEdge := xMax - panelW*(1.0-0.30*tieback)
		rig.gold.addCylinder([3]float64{xMin, tieY, zFront + depthAmp*0.9}, [3]float64{leftEdge, tieY, zFront + depthAmp*0.9}, 0.010, 0.010, 8, true, true)
		rig.gold.addCylinder([3]float64{xMax, tieY, zFront + depthAmp*0.9}, [3]float64{rightEdge, tieY, zFront + depthAmp*0.9}, 0.010, 0.010, 8, true, true)
		rig.gold.addSphere(leftEdge, tieY-0.022, zFront+depthAmp*0.9, 0.014, 0.024, 0.014, 8, 6)
		rig.gold.addSphere(rightEdge, tieY-0.022, zFront+depthAmp*0.9, 0.014, 0.024, 0.014, 8, 6)
	}
}

// -----------------------------------------------------------------------------
// Procedural mesh primitives
// -----------------------------------------------------------------------------

type mppsMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mppsMesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mppsNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mppsMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mppsMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mppsMesh) ground(shiftY float64) {
	dy := float32(shiftY)
	for i := range m.pos {
		m.pos[i].Y += dy
	}
}

func (m *mppsMesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.FaceOutward(m.pos, m.nrm, m.idx),
	})
}

func (m *mppsMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, [3]float64{0, 0, 0})
}

func (m *mppsMesh) addOrientedBox(center, size, rotXYZ [3]float64) {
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
		rn := mppsRotEuler(f.n, rotXYZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mppsAdd(center, mppsRotEuler(f.verts[i], rotXYZ))
			ids[i] = m.addVert(rp, rn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (m *mppsMesh) addHingedBox(hinge, localCenter, size [3]float64, axis byte, angle float64) {
	var rot [3]float64
	switch axis {
	case 'x':
		rot = [3]float64{angle, 0, 0}
	case 'y':
		rot = [3]float64{0, angle, 0}
	default:
		rot = [3]float64{0, 0, angle}
	}
	worldCenter := mppsAdd(hinge, mppsRotEuler(localCenter, rot))
	m.addOrientedBox(worldCenter, size, rot)
}

func (m *mppsMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mppsSub(p1, p0)
	length := mppsLen(axis)
	if length < 1e-8 {
		return
	}
	up := mppsScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mppsDot(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	right := mppsNorm(mppsCross(ref, up))
	fwd := mppsNorm(mppsCross(up, right))

	slope := (r0 - r1) / length
	row0 := make([]uint32, segs+1)
	row1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mppsAdd(mppsScale(right, ca), mppsScale(fwd, sa))
		nrm := mppsNorm(mppsAdd(radial, mppsScale(up, slope)))
		v0 := mppsAdd(p0, mppsScale(radial, r0))
		v1 := mppsAdd(p1, mppsScale(radial, r1))
		row0[i] = m.addVert(v0, nrm, u, 0)
		row1[i] = m.addVert(v1, nrm, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
	}

	if cap0 && r0 > 1e-6 {
		nDown := mppsScale(up, -1)
		cID := m.addVert(p0, nDown, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mppsAdd(mppsScale(right, ca), mppsScale(fwd, sa))
			ring[i] = m.addVert(mppsAdd(p0, mppsScale(radial, r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radial := mppsAdd(mppsScale(right, ca), mppsScale(fwd, sa))
			ring[i] = m.addVert(mppsAdd(p1, mppsScale(radial, r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i], ring[i+1])
		}
	}
}

func (m *mppsMesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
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

// addArchRing builds a solid 3D extruded circular arch segment in the XY plane centered at (cx, cy, cz).
func (m *mppsMesh) addArchRing(cx, cy, cz, rInner, rOuter, thickness, aStart, aEnd float64, segs int) {
	if segs < 3 || rOuter <= rInner || thickness <= 0 {
		return
	}
	hz := thickness * 0.5
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := aStart + (aEnd-aStart)*u0
		a1 := aStart + (aEnd-aStart)*u1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0iF := [3]float64{cx + c0*rInner, cy + s0*rInner, cz + hz}
		p0oF := [3]float64{cx + c0*rOuter, cy + s0*rOuter, cz + hz}
		p1oF := [3]float64{cx + c1*rOuter, cy + s1*rOuter, cz + hz}
		p1iF := [3]float64{cx + c1*rInner, cy + s1*rInner, cz + hz}

		p0iB := [3]float64{p0iF[0], p0iF[1], cz - hz}
		p0oB := [3]float64{p0oF[0], p0oF[1], cz - hz}
		p1oB := [3]float64{p1oF[0], p1oF[1], cz - hz}
		p1iB := [3]float64{p1iF[0], p1iF[1], cz - hz}

		// Front face (+Z)
		f0 := m.addVert(p0iF, [3]float64{0, 0, 1}, u0, 0)
		f1 := m.addVert(p0oF, [3]float64{0, 0, 1}, u0, 1)
		f2 := m.addVert(p1oF, [3]float64{0, 0, 1}, u1, 1)
		f3 := m.addVert(p1iF, [3]float64{0, 0, 1}, u1, 0)
		m.addQuad(f0, f1, f2, f3)

		// Back face (-Z)
		b0 := m.addVert(p1iB, [3]float64{0, 0, -1}, u1, 0)
		b1 := m.addVert(p1oB, [3]float64{0, 0, -1}, u1, 1)
		b2 := m.addVert(p0oB, [3]float64{0, 0, -1}, u0, 1)
		b3 := m.addVert(p0iB, [3]float64{0, 0, -1}, u0, 0)
		m.addQuad(b0, b1, b2, b3)

		// Outer rim
		nOut0 := [3]float64{c0, s0, 0}
		nOut1 := [3]float64{c1, s1, 0}
		o0 := m.addVert(p0oF, nOut0, u0, 0)
		o1 := m.addVert(p0oB, nOut0, u0, 1)
		o2 := m.addVert(p1oB, nOut1, u1, 1)
		o3 := m.addVert(p1oF, nOut1, u1, 0)
		m.addQuad(o0, o1, o2, o3)

		// Inner rim (when rInner > 0)
		if rInner > 1e-5 {
			nIn0 := [3]float64{-c0, -s0, 0}
			nIn1 := [3]float64{-c1, -s1, 0}
			i0 := m.addVert(p1iF, nIn1, u1, 0)
			i1 := m.addVert(p1iB, nIn1, u1, 1)
			i2 := m.addVert(p0iB, nIn0, u0, 1)
			i3 := m.addVert(p0iF, nIn0, u0, 0)
			m.addQuad(i0, i1, i2, i3)
		}
	}
}

// addCurtainPanel generates a thickened double-sided pleated velvet curtain panel
// with sinusoidal folds and optional tieback waist cinching.
func (m *mppsMesh) addCurtainPanel(x0, x1, y0, y1, zCenter, depthAmp float64, pleats int, gatherBias, tiebackAmount, phase float64) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	uSegs := pleats * 4
	if uSegs < 8 {
		uSegs = 8
	}
	vSegs := 10
	clothT := 0.010

	evalPos := func(u, v float64, zOff float64) [3]float64 {
		// Waist cinching toward the outer wall when drawn open.
		cinch := math.Sin(v*math.Pi) * tiebackAmount
		effU := u
		if gatherBias < 0 {
			// Pull toward x0 (left edge).
			effU = u * (1.0 - 0.32*cinch)
		} else {
			// Pull toward x1 (right edge).
			effU = 1.0 - (1.0-u)*(1.0-0.32*cinch)
		}
		x := x0 + (x1-x0)*effU
		y := y0 + (y1-y0)*v
		pleat := math.Sin(u*float64(pleats)*2*math.Pi + phase)
		// Slightly softer pleats near top rod, fuller folds below.
		amp := depthAmp * (0.55 + 0.45*(1.0-v*0.5))
		z := zCenter + pleat*amp + zOff
		return [3]float64{x, y, z}
	}

	buildSurface := func(zOff float64, flip bool) {
		rows := make([][]uint32, vSegs+1)
		for j := 0; j <= vSegs; j++ {
			v := float64(j) / float64(vSegs)
			row := make([]uint32, uSegs+1)
			for i := 0; i <= uSegs; i++ {
				u := float64(i) / float64(uSegs)
				p := evalPos(u, v, zOff)
				// Approximate tangent normal via finite differences.
				du := 1.0 / float64(uSegs) * 0.5
				dv := 1.0 / float64(vSegs) * 0.5
				pU0 := evalPos(math.Max(0, u-du), v, zOff)
				pU1 := evalPos(math.Min(1, u+du), v, zOff)
				pV0 := evalPos(u, math.Max(0, v-dv), zOff)
				pV1 := evalPos(u, math.Min(1, v+dv), zOff)
				n := mppsNorm(mppsCross(mppsSub(pU1, pU0), mppsSub(pV1, pV0)))
				if flip {
					n = mppsScale(n, -1)
				}
				row[i] = m.addVert(p, n, u, v)
			}
			rows[j] = row
		}
		for j := 0; j < vSegs; j++ {
			for i := 0; i < uSegs; i++ {
				if flip {
					m.addQuad(rows[j][i], rows[j+1][i], rows[j+1][i+1], rows[j][i+1])
				} else {
					m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
				}
			}
		}
	}

	buildSurface(clothT*0.5, false)
	buildSurface(-clothT*0.5, true)
}

// -----------------------------------------------------------------------------
// Math, PRNG, Color & Atomic File Helpers
// -----------------------------------------------------------------------------

type mppsRNG struct {
	state uint64
}

func mppsNewRNG(seed int64) *mppsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mppsRNG{state: s}
}

func (r *mppsRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mppsRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mppsRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mppsSRGBToLinear(float64(r) / 255.0),
		mppsSRGBToLinear(float64(g) / 255.0),
		mppsSRGBToLinear(float64(b) / 255.0),
	}
}

func mppsSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mppsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mppsAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mppsSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mppsScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mppsDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mppsCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mppsLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mppsNorm(a [3]float64) [3]float64 {
	l := mppsLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mppsRotX(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
}

func mppsRotY(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
}

func mppsRotZ(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
}

func mppsRotEuler(v, rotXYZ [3]float64) [3]float64 {
	out := v
	if rotXYZ[0] != 0 {
		out = mppsRotX(out, rotXYZ[0])
	}
	if rotXYZ[1] != 0 {
		out = mppsRotY(out, rotXYZ[1])
	}
	if rotXYZ[2] != 0 {
		out = mppsRotZ(out, rotXYZ[2])
	}
	return out
}

func mppsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpuppetstage-*.tmp")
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
