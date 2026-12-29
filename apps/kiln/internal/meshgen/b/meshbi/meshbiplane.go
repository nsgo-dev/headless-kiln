package meshbi

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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
	mbplnDefaultStyle = "fighter"
	mbplnDefaultProp  = 22.0
	mbplnDefaultSeed  = int64(1)

	mbplnMinWidth  = 4.0
	mbplnMaxWidth  = 18.0
	mbplnMinDepth  = 3.5
	mbplnMaxDepth  = 14.0
	mbplnMinHeight = 1.8
	mbplnMaxHeight = 6.0
)

var MeshbiplaneCommand = &clikit.Command{
	Name:    "meshbiplane",
	Summary: "Generate procedural biplane aircraft GLBs (fighter, stunt, duster)",
	Define:  mbplnDefine,
}

type mbplnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Prop   float64
	Seed   int64
}

type mbplnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Prop      float64    `json:"prop"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbplnResult struct {
	clikit.Result
	mbplnReport
}

func mbplnStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "stunt":
		return 7.60, 5.90, 2.55
	case "duster":
		return 10.80, 7.40, 3.20
	default: // fighter
		return 8.50, 6.20, 2.70
	}
}

func mbplnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		prop    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbplnDefaultStyle, "biplane `style`: fighter, stunt, or duster")
	fs.Float64Var(&width, "width", 0, "wingspan `width` in meters (0 = style default, or 4.0..18.0)")
	fs.Float64Var(&depth, "depth", 0, "fuselage length `depth` in meters (0 = style default, or 3.5..14.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 = style default, or 1.8..6.0)")
	fs.Float64Var(&prop, "prop", mbplnDefaultProp, "propeller rotation `degrees`")
	fs.Int64Var(&seed, "seed", mbplnDefaultSeed, "deterministic PRNG `seed` for livery and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh biplane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh biplane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "fighter", "stunt", "duster":
		default:
			return clikit.Usagef("-style must be fighter, stunt, or duster, got %q", style)
		}

		defW, defD, defH := mbplnStyleDefaults(style)
		if !mbplnIsFinite(width) || width < 0 || (width > 0 && (width < mbplnMinWidth || width > mbplnMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mbplnMinWidth, mbplnMaxWidth, width)
		}
		if !mbplnIsFinite(depth) || depth < 0 || (depth > 0 && (depth < mbplnMinDepth || depth > mbplnMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mbplnMinDepth, mbplnMaxDepth, depth)
		}
		if !mbplnIsFinite(height) || height < 0 || (height > 0 && (height < mbplnMinHeight || height > mbplnMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mbplnMinHeight, mbplnMaxHeight, height)
		}
		if !mbplnIsFinite(prop) {
			return clikit.Usagef("-prop must be a finite number, got %v", prop)
		}
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mbplnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Prop:   prop,
			Seed:   seed,
		}

		rep, err := mbplnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbplnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbiplane"},
			mbplnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, prop=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Prop, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mbplnMaterials struct {
	fabric   *mbplnSubmesh // Doped linen wings, aft fuselage, tail surfaces
	trim     *mbplnSubmesh // Painted roundels, racing stripes, wingtip bands, rudder accents
	aluminum *mbplnSubmesh // Brushed aluminum engine cowling, forward panels, radial cylinders, spray boom
	wood     *mbplnSubmesh // Laminated mahogany propeller blades, varnished spruce struts, tail skid
	brass    *mbplnSubmesh // Propeller hub boss, spinner cap, instrument bezels, spray nozzles
	steel    *mbplnSubmesh // Gunmetal exhausts, machine guns, rigging wires, landing gear legs, spokes
	leather  *mbplnSubmesh // Stitched cockpit coaming, seat cushion, headrest
	rubber   *mbplnSubmesh // Main landing gear tires and tail wheel
	glass    *mbplnSubmesh // Angled windscreen and agricultural canopy glazing
}

func (m *mbplnMaterials) all() []*mbplnSubmesh {
	return []*mbplnSubmesh{
		m.fabric,
		m.trim,
		m.aluminum,
		m.wood,
		m.brass,
		m.steel,
		m.leather,
		m.rubber,
		m.glass,
	}
}

type mbplnLayout struct {
	span         float64 // Total wingspan (X)
	length       float64 // Total fuselage length (Z)
	height       float64 // Target overall height (Y)
	fuseHalfW    float64 // Max fuselage half-width
	fuseHalfH    float64 // Max fuselage half-height
	noseZ        float64 // Firewall / front cowling Z
	tailZ        float64 // Tailpost Z
	wingZ        float64 // Lower wing quarter-chord Z
	stagger      float64 // Forward offset of upper wing relative to lower wing
	wingGap      float64 // Vertical separation between lower and upper wing
	upperWingY   float64 // Upper wing root Y in local frame
	lowerWingY   float64 // Lower wing root Y in local frame
	chord        float64 // Wing chord
	dihedral     float64 // Lower wing dihedral angle (radians)
	cockpitZ     float64 // Cockpit center Z
	wheelZ       float64 // Main wheel axle Z
	wheelY       float64 // Main wheel axle Y (negative in local frame)
	wheelRadius  float64 // Main wheel outer radius
	wheelTrack   float64 // Half-track width of main landing gear
	tailSkidZ    float64 // Tail skid/wheel contact Z
	tailSkidY    float64 // Tail skid/wheel bottom Y in local frame
	propZ        float64 // Propeller hub Z
	propRadius   float64 // Propeller blade radius
	propAngleRad float64 // Propeller rotation angle in radians
	cowlRadius   float64 // Engine cowling radius
	cowlLength   float64 // Engine cowling length
}

func mbplnBuild(opts mbplnOptions) (*scenemodel.Built, mbplnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbplnDefaultStyle
	}
	switch style {
	case "fighter", "stunt", "duster":
	default:
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mbplnStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if !mbplnIsFinite(w) || w < mbplnMinWidth || w > mbplnMaxWidth {
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: width out of range: %v", w)
	}
	if !mbplnIsFinite(d) || d < mbplnMinDepth || d > mbplnMaxDepth {
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: depth out of range: %v", d)
	}
	if !mbplnIsFinite(h) || h < mbplnMinHeight || h > mbplnMaxHeight {
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: height out of range: %v", h)
	}
	if !mbplnIsFinite(opts.Prop) {
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: prop angle must be finite: %v", opts.Prop)
	}

	opts.Style = style
	opts.Width = w
	opts.Depth = d
	opts.Height = h

	mats := &mbplnMaterials{
		fabric:   &mbplnSubmesh{},
		trim:     &mbplnSubmesh{},
		aluminum: &mbplnSubmesh{},
		wood:     &mbplnSubmesh{},
		brass:    &mbplnSubmesh{},
		steel:    &mbplnSubmesh{},
		leather:  &mbplnSubmesh{},
		rubber:   &mbplnSubmesh{},
		glass:    &mbplnSubmesh{},
	}
	rng := mbplnNewRNG(opts.Seed)

	lay := mbplnComputeLayout(opts)

	// Build shared airframe and style-specific features in aircraft-local coordinates (+Z nose, +Y up).
	mbplnBuildFuselage(opts, lay, rng, mats)
	mbplnBuildCockpit(opts, lay, mats)
	mbplnBuildEngineAndCowling(opts, lay, rng, mats)
	mbplnBuildPropeller(opts, lay, mats)
	mbplnBuildWings(opts, lay, rng, mats)
	mbplnBuildStrutsAndRigging(opts, lay, mats)
	mbplnBuildEmpennage(opts, lay, mats)
	mbplnBuildUndercarriage(opts, lay, mats)

	switch style {
	case "fighter":
		mbplnBuildFighterEquipment(lay, mats)
	case "stunt":
		mbplnBuildStuntEquipment(lay, mats)
	case "duster":
		mbplnBuildDusterEquipment(lay, mats)
	}

	// Pitch the assembled tail-dragger nose-up so both main wheels and tail skid rest level on y = 0.
	mainBottomY := lay.wheelY - lay.wheelRadius
	tailBottomY := lay.tailSkidY
	dz := lay.wheelZ - lay.tailSkidZ
	dy := tailBottomY - mainBottomY
	pitchAngle := 0.0
	if dz > 1e-4 {
		// Positive rotation around -X lifts +Z (nose) upward relative to -Z (tail).
		pitchAngle = math.Atan2(dy, dz)
	}
	if math.Abs(pitchAngle) > 1e-6 {
		mbplnPitchAssembly(mats, -pitchAngle)
	}

	// Ground the entire assembly cleanly so minY == 0.
	mbplnGroundAssembly(mats)

	fabricCol, fabricRough, trimCol, trimRough := mbplnStylePalette(style, rng)

	matDefs := []struct {
		sub *mbplnSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.fabric,
			mat: scenemodel.Material{
				Name:      "biplane_fabric",
				BaseColor: fabricCol,
				Roughness: fabricRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "biplane_trim",
				BaseColor: trimCol,
				Roughness: trimRough,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.aluminum,
			mat: scenemodel.Material{
				Name:      "biplane_aluminum",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "biplane_wood",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.10, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "biplane_brass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.24, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "biplane_steel",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.26, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.leather,
			mat: scenemodel.Material{
				Name:      "biplane_leather",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.15, Z: 0.09, W: 1.0},
				Roughness: 0.66,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "biplane_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "biplane_glass",
				BaseColor:   math3d.Vec4{X: 0.68, Y: 0.84, Z: 0.92, W: 0.42},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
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
	node := scene3d.NewNode("biplane")
	if err := root.AddChild(node); err != nil {
		return nil, mbplnReport{}, fmt.Errorf("gen mesh biplane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"biplane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "biplane",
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

	rep := mbplnReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Prop:      opts.Prop,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbplnCleanVec3(bMin),
		BoundsMax: mbplnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbplnWriteGLB(outPath string, opts mbplnOptions) (mbplnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbplnReport{}, errors.New("gen mesh biplane: output path is required")
	}
	built, rep, err := mbplnBuild(opts)
	if err != nil {
		return mbplnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbplnReport{}, fmt.Errorf("gen mesh biplane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbplnReport{}, fmt.Errorf("gen mesh biplane: mkdir: %w", err)
	}
	if err := mbplnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbplnReport{}, fmt.Errorf("gen mesh biplane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbplnStylePalette(style string, rng *mbplnRNG) (fabricCol math3d.Vec4, fabricRough float32, trimCol math3d.Vec4, trimRough float32) {
	jitter := (rng.float64() - 0.5) * 0.04
	switch style {
	case "stunt":
		return math3d.Vec4{X: float32(mbplnClamp(0.92+jitter, 0.80, 0.98)), Y: float32(mbplnClamp(0.71+jitter*0.5, 0.60, 0.82)), Z: 0.10, W: 1.0},
			0.34,
			math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.10, W: 1.0},
			0.30
	case "duster":
		return math3d.Vec4{X: float32(mbplnClamp(0.86+jitter, 0.76, 0.95)), Y: float32(mbplnClamp(0.56+jitter*0.5, 0.46, 0.66)), Z: 0.08, W: 1.0},
			0.54,
			math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.18, W: 1.0},
			0.52
	default: // fighter: classic WWI crimson or olive drab based on seed parity
		if rng.nextUint64()%2 == 0 {
			return math3d.Vec4{X: float32(mbplnClamp(0.62+jitter, 0.50, 0.72)), Y: 0.11, Z: 0.10, W: 1.0},
				0.58,
				math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.70, W: 1.0},
				0.50
		}
		return math3d.Vec4{X: float32(mbplnClamp(0.28+jitter, 0.22, 0.36)), Y: float32(mbplnClamp(0.32+jitter, 0.26, 0.40)), Z: 0.19, W: 1.0},
			0.60,
			math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.70, W: 1.0},
			0.52
	}
}

func mbplnComputeLayout(opts mbplnOptions) mbplnLayout {
	L := opts.Depth
	W := opts.Width
	H := opts.Height

	fuseHalfW := L * 0.072
	fuseHalfH := H * 0.175
	cowlRadius := math.Max(fuseHalfW*1.04, fuseHalfH*0.92)
	cowlLen := L * 0.115
	if opts.Style == "stunt" {
		fuseHalfW = L * 0.068
		fuseHalfH = H * 0.165
		cowlRadius = math.Max(fuseHalfW*1.02, fuseHalfH*0.90)
		cowlLen = L * 0.135
	} else if opts.Style == "duster" {
		fuseHalfW = L * 0.080
		fuseHalfH = H * 0.195
		cowlRadius = math.Max(fuseHalfW*1.06, fuseHalfH*0.96)
		cowlLen = L * 0.105
	}

	noseZ := L * 0.44
	tailZ := -L * 0.50
	chord := W * 0.155
	if opts.Style == "duster" {
		chord = W * 0.150
	}
	wingZ := L * 0.15
	stagger := chord * 0.24
	if opts.Style == "stunt" {
		stagger = chord * 0.28
	}
	wingGap := H * 0.44
	lowerWingY := -fuseHalfH * 0.76
	upperWingY := lowerWingY + wingGap

	cockpitZ := -L * 0.03
	if opts.Style == "duster" {
		cockpitZ = -L * 0.09
	}

	wheelRadius := H * 0.125
	if opts.Style == "duster" {
		wheelRadius = H * 0.140
	}
	wheelZ := L * 0.24
	wheelY := -fuseHalfH - H*0.23
	wheelTrack := math.Max(fuseHalfW*2.2, W*0.105)
	if opts.Style == "duster" {
		wheelTrack = math.Max(fuseHalfW*2.5, W*0.115)
	}

	tailSkidZ := tailZ + L*0.045
	tailSkidY := -fuseHalfH*0.36 - H*0.095

	propZ := noseZ + cowlLen + L*0.035
	propRadius := math.Min(H*0.39, cowlRadius*2.25)

	return mbplnLayout{
		span:         W,
		length:       L,
		height:       H,
		fuseHalfW:    fuseHalfW,
		fuseHalfH:    fuseHalfH,
		noseZ:        noseZ,
		tailZ:        tailZ,
		wingZ:        wingZ,
		stagger:      stagger,
		wingGap:      wingGap,
		upperWingY:   upperWingY,
		lowerWingY:   lowerWingY,
		chord:        chord,
		dihedral:     0.035,
		cockpitZ:     cockpitZ,
		wheelZ:       wheelZ,
		wheelY:       wheelY,
		wheelRadius:  wheelRadius,
		wheelTrack:   wheelTrack,
		tailSkidZ:    tailSkidZ,
		tailSkidY:    tailSkidY,
		propZ:        propZ,
		propRadius:   propRadius,
		propAngleRad: opts.Prop * math.Pi / 180.0,
		cowlRadius:   cowlRadius,
		cowlLength:   cowlLen,
	}
}

// =============================================================================
// Fuselage & Cockpit
// =============================================================================

type mbplnFuseStation struct {
	z        float64
	hw       float64
	topY     float64
	botY     float64
	roundTop float64 // 0 = boxy, 1 = rounded turtledeck
}

func mbplnFuseRing(st mbplnFuseStation, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	midY := 0.5 * (st.topY + st.botY)
	hh := 0.5 * (st.topY - st.botY)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Superellipse shaping: flatter sides and bottom, rounded turtledeck top.
		exp := 0.72
		if sa > 0 {
			exp = 0.72 + 0.28*st.roundTop
		}
		sx := mbplnSignPow(ca, exp)
		sy := mbplnSignPow(sa, exp)
		x := sx * st.hw
		y := midY + sy*hh
		ring[i] = [3]float64{x, y, st.z}
	}
	return ring
}

func mbplnBuildFuselage(opts mbplnOptions, lay mbplnLayout, rng *mbplnRNG, mats *mbplnMaterials) {
	hw := lay.fuseHalfW
	hh := lay.fuseHalfH
	L := lay.length

	// Forward aluminum fuselage panel section (firewall back to cockpit front).
	fwdEndZ := lay.cockpitZ + L*0.11
	fwdStations := []mbplnFuseStation{
		{z: lay.noseZ, hw: lay.cowlRadius * 0.94, topY: lay.cowlRadius * 0.94, botY: -lay.cowlRadius * 0.94, roundTop: 1.0},
		{z: lay.noseZ - L*0.07, hw: hw * 1.02, topY: hh * 1.02, botY: -hh * 0.98, roundTop: 0.90},
		{z: fwdEndZ, hw: hw, topY: hh * 1.04, botY: -hh, roundTop: 0.85},
	}
	if opts.Style == "duster" {
		// Raised agricultural chemical hopper hump ahead of the cockpit.
		fwdStations[1].topY = hh * 1.18
		fwdStations[2].topY = hh * 1.24
	}

	const segs = 16
	fwdRings := make([][][3]float64, len(fwdStations))
	for i, st := range fwdStations {
		fwdRings[i] = mbplnFuseRing(st, segs)
	}
	mats.aluminum.addLoftClosed(fwdRings, true, false)

	// Aft fabric-covered fuselage tapering to a vertical knife-edge tailpost.
	aftStations := []mbplnFuseStation{
		{z: fwdEndZ, hw: hw, topY: fwdStations[2].topY, botY: -hh, roundTop: 0.85},
		{z: lay.cockpitZ, hw: hw * 0.98, topY: hh * 1.02, botY: -hh * 0.98, roundTop: 0.82},
		{z: lay.cockpitZ - L*0.14, hw: hw * 0.84, topY: hh * 0.92, botY: -hh * 0.82, roundTop: 0.78},
		{z: lay.tailZ + L*0.20, hw: hw * 0.52, topY: hh * 0.66, botY: -hh * 0.52, roundTop: 0.70},
		{z: lay.tailZ + L*0.06, hw: hw * 0.22, topY: hh * 0.44, botY: -hh * 0.28, roundTop: 0.55},
		{z: lay.tailZ, hw: hw * 0.08, topY: hh * 0.34, botY: -hh * 0.16, roundTop: 0.40},
	}
	aftRings := make([][][3]float64, len(aftStations))
	for i, st := range aftStations {
		aftRings[i] = mbplnFuseRing(st, segs)
	}
	mats.fabric.addLoftClosed(aftRings, false, true)

	// Side livery / racing stripe bands along the fuselage flanks.
	stripeH := hh * 0.24
	if opts.Style == "stunt" {
		stripeH = hh * 0.32
	}
	stripeZ0 := lay.tailZ + L*0.10
	stripeZ1 := fwdEndZ - L*0.01
	for _, side := range []float64{-1, 1} {
		nMid := 6
		for i := 0; i < nMid; i++ {
			t0 := float64(i) / float64(nMid)
			t1 := float64(i+1) / float64(nMid)
			z0 := stripeZ0 + (stripeZ1-stripeZ0)*t0
			z1 := stripeZ0 + (stripeZ1-stripeZ0)*t1
			w0 := mbplnInterpFuseHalfW(aftStations, z0) + 0.008
			w1 := mbplnInterpFuseHalfW(aftStations, z1) + 0.008
			y0 := hh * 0.06 * (1.0 - t0)
			y1 := hh * 0.06 * (1.0 - t1)
			sh0 := stripeH * (0.45 + 0.55*t0)
			sh1 := stripeH * (0.45 + 0.55*t1)
			p0 := [3]float64{side * w0, y0 - sh0*0.5, z0}
			p1 := [3]float64{side * w1, y1 - sh1*0.5, z1}
			p2 := [3]float64{side * w1, y1 + sh1*0.5, z1}
			p3 := [3]float64{side * w0, y0 + sh0*0.5, z0}
			if side > 0 {
				mats.trim.addQuadAuto(p0, p3, p2, p1)
			} else {
				mats.trim.addQuadAuto(p0, p1, p2, p3)
			}
		}
	}

	// Subtle side fuselage roundel / emblem disc (deterministic placement jitter).
	embZ := lay.cockpitZ - L*0.21 + (rng.float64()-0.5)*L*0.02
	embR := hh * 0.42
	embW := mbplnInterpFuseHalfW(aftStations, embZ) + 0.012
	for _, side := range []float64{-1, 1} {
		mats.trim.addDiscX(side*embW, hh*0.05, embZ, embR, side, 16)
	}
}

func mbplnInterpFuseHalfW(stations []mbplnFuseStation, z float64) float64 {
	if len(stations) == 0 {
		return 0.3
	}
	for i := 0; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		if (z <= a.z && z >= b.z) || (z >= a.z && z <= b.z) {
			den := b.z - a.z
			if math.Abs(den) < 1e-9 {
				return a.hw
			}
			t := (z - a.z) / den
			return a.hw + (b.hw-a.hw)*t
		}
	}
	return stations[len(stations)-1].hw
}

func mbplnBuildCockpit(opts mbplnOptions, lay mbplnLayout, mats *mbplnMaterials) {
	hw := lay.fuseHalfW
	hh := lay.fuseHalfH
	cz := lay.cockpitZ
	coamingY := hh * 0.99
	coamingRX := hw * 0.62
	coamingRZ := lay.length * 0.072
	tubeR := hw * 0.11

	// Stitched leather open-cockpit coaming ring.
	mats.leather.addOvalTorusY(0, coamingY, cz, coamingRX, coamingRZ, tubeR, 20, 10)

	// Pilot seat back & cushion recessed inside the coaming.
	mats.leather.addBox(0, coamingY-hh*0.22, cz-coamingRZ*0.48, coamingRX*1.15, hh*0.42, hw*0.16)
	mats.leather.addBox(0, coamingY-hh*0.42, cz-coamingRZ*0.08, coamingRX*1.10, hh*0.14, coamingRZ*0.85)

	// Padded headrest fairing behind cockpit.
	mats.leather.addEllipsoid(0, coamingY+hh*0.12, cz-coamingRZ*1.05, hw*0.22, hh*0.18, coamingRZ*0.55, 10, 8)

	// Instrument panel & brass gauge bezels at front of cockpit.
	panelZ := cz + coamingRZ*0.72
	mats.wood.addBox(0, coamingY-hh*0.08, panelZ, coamingRX*1.35, hh*0.30, hw*0.08)
	for _, gx := range []float64{-coamingRX * 0.38, 0, coamingRX * 0.38} {
		mats.brass.addCylinderZ(gx, coamingY-hh*0.05, panelZ-hw*0.06, hw*0.09, hw*0.04, 12)
	}

	// Control stick inside cockpit.
	mats.steel.addStrut([3]float64{0, coamingY - hh*0.45, cz + coamingRZ*0.18}, [3]float64{0, coamingY + hh*0.02, cz + coamingRZ*0.06}, hw*0.04, 8)
	mats.leather.addCylinderY(0, coamingY-hh*0.02, cz+coamingRZ*0.06, hw*0.055, hh*0.12, 8)

	// Framed angled windscreen ahead of cockpit.
	wsZ := cz + coamingRZ*0.92
	wsH := hh * 0.42
	wsW := coamingRX * 1.15
	wsTilt := wsH * 0.42

	pBL := [3]float64{-wsW * 0.5, coamingY, wsZ}
	pBR := [3]float64{wsW * 0.5, coamingY, wsZ}
	pTR := [3]float64{wsW * 0.36, coamingY + wsH, wsZ - wsTilt}
	pTL := [3]float64{-wsW * 0.36, coamingY + wsH, wsZ - wsTilt}
	mats.glass.addQuadAuto(pBL, pBR, pTR, pTL)

	frameR := hw * 0.032
	mats.steel.addStrut(pBL, pTL, frameR, 8)
	mats.steel.addStrut(pBR, pTR, frameR, 8)
	mats.steel.addStrut(pTL, pTR, frameR, 8)
	mats.steel.addStrut(pBL, pBR, frameR, 8)

	if opts.Style == "duster" {
		// High-visibility raised canopy & protective roll-cage over the duster pilot cockpit.
		canopyH := hh * 0.78
		frontZ := wsZ
		rearZ := cz - coamingRZ*1.18
		topW := coamingRX * 0.85
		botW := coamingRX * 1.25
		topY := coamingY + canopyH

		fTL := [3]float64{-topW * 0.5, topY, cz + coamingRZ*0.35}
		fTR := [3]float64{topW * 0.5, topY, cz + coamingRZ*0.35}
		rTL := [3]float64{-topW * 0.45, topY * 0.96, rearZ}
		rTR := [3]float64{topW * 0.45, topY * 0.96, rearZ}
		fBL := [3]float64{-botW * 0.5, coamingY, frontZ}
		fBR := [3]float64{botW * 0.5, coamingY, frontZ}
		rBL := [3]float64{-botW * 0.48, coamingY, rearZ}
		rBR := [3]float64{botW * 0.48, coamingY, rearZ}

		cageR := hw * 0.045
		mats.steel.addStrut(fBL, fTL, cageR, 8)
		mats.steel.addStrut(fBR, fTR, cageR, 8)
		mats.steel.addStrut(rBL, rTL, cageR, 8)
		mats.steel.addStrut(rBR, rTR, cageR, 8)
		mats.steel.addStrut(fTL, fTR, cageR, 8)
		mats.steel.addStrut(rTL, rTR, cageR, 8)
		mats.steel.addStrut(fTL, rTL, cageR, 8)
		mats.steel.addStrut(fTR, rTR, cageR, 8)

		// Canopy glazing panels (front, top, left, right).
		mats.glass.addQuadAuto(fBL, fBR, fTR, fTL)
		mats.glass.addQuadAuto(fTL, fTR, rTR, rTL)
		mats.glass.addQuadAuto(rBL, fBL, fTL, rTL)
		mats.glass.addQuadAuto(fBR, rBR, rTR, fTR)
	}
}

// =============================================================================
// Radial / Rotary Engine & Cowling
// =============================================================================

func mbplnBuildEngineAndCowling(opts mbplnOptions, lay mbplnLayout, rng *mbplnRNG, mats *mbplnMaterials) {
	cowlZ0 := lay.noseZ
	cowlZ1 := lay.noseZ + lay.cowlLength
	cowlR := lay.cowlRadius

	switch opts.Style {
	case "duster":
		// Exposed 7-cylinder agricultural radial engine mounted ahead of firewall.
		mbplnBuildRadialEngine(cowlZ0+lay.cowlLength*0.42, cowlR*0.98, 7, true, mats)
		// Rear aluminum mounting firewall ring.
		mats.aluminum.addTaperedCylinderZ(0, 0, cowlZ0-lay.cowlLength*0.15, cowlR*0.95, cowlR*0.82, lay.cowlLength*0.35, 20)
		// Exhaust collector ring behind the cylinders.
		mats.steel.addTorusZ(0, 0, cowlZ0+lay.cowlLength*0.18, cowlR*0.64, cowlR*0.075, 20, 8)
		// Downswept side exhaust stack.
		mats.steel.addStrut(
			[3]float64{cowlR * 0.62, -cowlR * 0.25, cowlZ0 + lay.cowlLength*0.18},
			[3]float64{cowlR * 0.82, -cowlR * 0.72, cowlZ0 - lay.cowlLength*1.1},
			cowlR*0.085, 10,
		)

	case "stunt":
		// Streamlined teardrop nose cowling with recessed cooling cheeks and brass intake lip.
		cowlRings := make([][][3]float64, 5)
		radii := []float64{cowlR * 0.96, cowlR * 1.03, cowlR * 0.98, cowlR * 0.84, cowlR * 0.56}
		zPos := []float64{
			cowlZ0,
			cowlZ0 + lay.cowlLength*0.28,
			cowlZ0 + lay.cowlLength*0.60,
			cowlZ0 + lay.cowlLength*0.86,
			cowlZ1,
		}
		const segs = 22
		for rIdx := range radii {
			ring := make([][3]float64, segs)
			for i := 0; i < segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ring[i] = [3]float64{math.Cos(ang) * radii[rIdx], math.Sin(ang) * radii[rIdx], zPos[rIdx]}
			}
			cowlRings[rIdx] = ring
		}
		mats.aluminum.addLoftClosed(cowlRings, false, true)
		// Painted racing nose band around cowling.
		mats.trim.addTaperedCylinderZ(0, 0, cowlZ0+lay.cowlLength*0.35, cowlR*1.04, cowlR*0.99, lay.cowlLength*0.24, 22)
		// Cheek cooling intake scoops.
		for _, side := range []float64{-1, 1} {
			mats.steel.addBox(side*cowlR*0.42, -cowlR*0.18, cowlZ1-lay.cowlLength*0.10, cowlR*0.32, cowlR*0.20, lay.cowlLength*0.14)
		}
		// Dual swept-back steel exhaust pipes along lower cheeks.
		for _, side := range []float64{-1, 1} {
			mats.steel.addStrut(
				[3]float64{side * cowlR * 0.62, -cowlR * 0.52, cowlZ0 + lay.cowlLength*0.45},
				[3]float64{side * cowlR * 0.86, -cowlR * 0.72, cowlZ0 - lay.length*0.14},
				cowlR*0.07, 10,
			)
		}

	default: // fighter: WWI rotary engine cowling with visible 9-cylinder radial engine inside.
		cowlRings := make([][][3]float64, 4)
		radii := []float64{cowlR * 0.96, cowlR * 1.04, cowlR * 1.02, cowlR * 0.86}
		zPos := []float64{
			cowlZ0,
			cowlZ0 + lay.cowlLength*0.25,
			cowlZ0 + lay.cowlLength*0.78,
			cowlZ1,
		}
		const segs = 22
		for rIdx := range radii {
			ring := make([][3]float64, segs)
			for i := 0; i < segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ring[i] = [3]float64{math.Cos(ang) * radii[rIdx], math.Sin(ang) * radii[rIdx], zPos[rIdx]}
			}
			cowlRings[rIdx] = ring
		}
		mats.aluminum.addLoftClosed(cowlRings, false, false)
		// Front rolled lip around open cowling face.
		mats.aluminum.addTorusZ(0, 0, cowlZ1, cowlR*0.80, cowlR*0.075, 22, 8)
		// Recessed dark firewall backing plate inside cowling.
		mats.steel.addDiscZ(0, 0, cowlZ0+lay.cowlLength*0.15, cowlR*0.86, 1, 20)
		// 7 or 9 radial finned cylinders visible inside cowling mouth.
		cylCount := 7
		if rng.nextUint64()%2 == 0 {
			cylCount = 9
		}
		mbplnBuildRadialEngine(cowlZ0+lay.cowlLength*0.56, cowlR*0.82, cylCount, false, mats)
	}
}

func mbplnBuildRadialEngine(centerZ, outerR float64, cylCount int, exposed bool, mats *mbplnMaterials) {
	hubR := outerR * 0.34
	hubLen := outerR * 0.42
	// Central crankcase hub.
	mats.aluminum.addCylinderZ(0, 0, centerZ-hubLen*0.5, hubR, hubLen, 16)
	mats.brass.addCylinderZ(0, 0, centerZ+hubLen*0.42, hubR*0.62, hubLen*0.28, 14)

	cylR := outerR * 0.145
	if cylCount >= 9 {
		cylR = outerR * 0.125
	}
	for i := 0; i < cylCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(cylCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * hubR * 0.85, sa * hubR * 0.85, centerZ}
		p1 := [3]float64{ca * outerR, sa * outerR, centerZ}
		// Cylinder barrel.
		mats.steel.addStrut(p0, p1, cylR, 10)
		// Cooling fin rings along cylinder barrel.
		finCount := 3
		if exposed {
			finCount = 5
		}
		for f := 1; f <= finCount; f++ {
			t := 0.25 + 0.62*float64(f)/float64(finCount)
			fp0 := [3]float64{
				p0[0] + (p1[0]-p0[0])*(t-0.03),
				p0[1] + (p1[1]-p0[1])*(t-0.03),
				centerZ,
			}
			fp1 := [3]float64{
				p0[0] + (p1[0]-p0[0])*(t+0.03),
				p0[1] + (p1[1]-p0[1])*(t+0.03),
				centerZ,
			}
			mats.aluminum.addStrut(fp0, fp1, cylR*1.28, 10)
		}
		// Rocker box cap at cylinder head.
		headP0 := [3]float64{ca * outerR * 0.94, sa * outerR * 0.94, centerZ}
		headP1 := [3]float64{ca * outerR * 1.04, sa * outerR * 1.04, centerZ}
		mats.aluminum.addStrut(headP0, headP1, cylR*0.85, 8)

		if exposed {
			// Dual pushrod tubes in front of each cylinder.
			prOffset := cylR * 0.72
			for _, side := range []float64{-1, 1} {
				tx, ty := -sa*side*prOffset*0.45, ca*side*prOffset*0.45
				mats.steel.addStrut(
					[3]float64{ca*hubR*0.9 + tx, sa*hubR*0.9 + ty, centerZ + cylR*0.75},
					[3]float64{ca*outerR*0.95 + tx, sa*outerR*0.95 + ty, centerZ + cylR*0.55},
					cylR*0.14, 6,
				)
			}
		}
	}
}

// =============================================================================
// Laminated Two-Blade Propeller (rotated by -prop degrees)
// =============================================================================

func mbplnBuildPropeller(opts mbplnOptions, lay mbplnLayout, mats *mbplnMaterials) {
	pz := lay.propZ
	rMax := lay.propRadius
	hubR := lay.cowlRadius * 0.24
	hubLen := lay.length * 0.032

	// Shaft connecting engine hub to propeller.
	mats.steel.addCylinderZ(0, 0, lay.noseZ+lay.cowlLength*0.70, hubR*0.42, pz-(lay.noseZ+lay.cowlLength*0.70), 12)

	// Bolted brass hub boss.
	mats.brass.addCylinderZ(0, 0, pz-hubLen*0.5, hubR, hubLen, 16)
	if opts.Style == "stunt" {
		// Sleek aerodynamic spinner cone on stunt biplane.
		mats.trim.addTaperedCylinderZ(0, 0, pz-hubLen*0.2, hubR*1.55, hubR*0.18, hubLen*2.6, 16)
		mats.brass.addEllipsoid(0, 0, pz+hubLen*2.4, hubR*0.19, hubR*0.19, hubLen*0.45, 10, 6)
	} else {
		// Domed brass hub cap + 6 perimeter hub bolts.
		mats.brass.addEllipsoid(0, 0, pz+hubLen*0.5, hubR*0.78, hubR*0.78, hubLen*0.65, 12, 8)
		for i := 0; i < 6; i++ {
			ang := lay.propAngleRad + 2.0*math.Pi*float64(i)/6.0
			bx := math.Cos(ang) * hubR * 0.68
			by := math.Sin(ang) * hubR * 0.68
			mats.steel.addCylinderZ(bx, by, pz+hubLen*0.42, hubR*0.11, hubLen*0.26, 6)
		}
	}

	// Two sculpted, twisted laminated-mahogany propeller blades with brass tip sheathing.
	const stations = 8
	const profSegs = 10
	for blade := 0; blade < 2; blade++ {
		baseAng := lay.propAngleRad + float64(blade)*math.Pi
		cosB, sinB := math.Cos(baseAng), math.Sin(baseAng)
		// Radial direction u = (cosB, sinB, 0), tangent direction v = (-sinB, cosB, 0).
		woodRings := make([][][3]float64, stations)
		for s := 0; s < stations; s++ {
			t := float64(s) / float64(stations-1)
			rad := hubR*0.75 + (rMax*0.86-hubR*0.75)*t
			// Blade chord widens to mid-blade then tapers toward tip.
			chordW := rMax * (0.065 + 0.085*math.Sin(math.Pi*math.Pow(t, 0.72)))
			thick := chordW * (0.28*(1.0-t) + 0.09)
			// Pitch twist decreases from root to tip.
			twist := 0.52*(1.0-t) + 0.16
			ct, st := math.Cos(twist), math.Sin(twist)

			ring := make([][3]float64, profSegs)
			for i := 0; i < profSegs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(profSegs)
				lx := math.Cos(ang) * chordW * 0.5
				lz := math.Sin(ang) * thick * 0.5
				// Rotate profile by blade pitch twist in the (tangent, Z) plane.
				tv := lx*ct - lz*st
				tz := lx*st + lz*ct
				px := cosB*rad - sinB*tv
				py := sinB*rad + cosB*tv
				ring[i] = [3]float64{px, py, pz + tz}
			}
			woodRings[s] = ring
		}
		mats.wood.addLoftClosed(woodRings, false, false)

		// Brass tip sheathing on the outer 14% of each blade.
		tipRings := make([][][3]float64, 3)
		for s := 0; s < 3; s++ {
			t := 0.86 + 0.14*float64(s)/2.0
			rad := hubR*0.75 + (rMax-hubR*0.75)*t
			chordW := rMax * (0.065 + 0.085*math.Sin(math.Pi*math.Pow(t, 0.72)))
			if s == 2 {
				chordW *= 0.35
			}
			thick := chordW * 0.12
			twist := 0.16
			ct, st := math.Cos(twist), math.Sin(twist)

			ring := make([][3]float64, profSegs)
			for i := 0; i < profSegs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(profSegs)
				lx := math.Cos(ang) * chordW * 0.5
				lz := math.Sin(ang) * thick * 0.5
				tv := lx*ct - lz*st
				tz := lx*st + lz*ct
				px := cosB*rad - sinB*tv
				py := sinB*rad + cosB*tv
				ring[i] = [3]float64{px, py, pz + tz}
			}
			tipRings[s] = ring
		}
		mats.brass.addLoftClosed(tipRings, false, true)
	}
}

// =============================================================================
// Stacked Airfoil Wings (Upper & Lower)
// =============================================================================

func mbplnAirfoilProfile(chord, thick float64, segs int) [][2]float64 {
	// Returns (zLocal, yLocal) pairs around a cambered biplane airfoil,
	// with leading edge at +chord*0.35 and trailing edge at -chord*0.65.
	pts := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		// xFrac in [0, 1] from leading edge (0) to trailing edge (1).
		xFrac := 0.5 * (1.0 - math.Cos(theta))
		// Classic NACA-like thickness distribution.
		yt := 5.0 * thick * (0.2969*math.Sqrt(math.Max(xFrac, 0)) - 0.1260*xFrac - 0.3516*xFrac*xFrac + 0.2843*xFrac*xFrac*xFrac - 0.1015*xFrac*xFrac*xFrac*xFrac)
		// Subtle positive camber (4% of chord).
		camber := 0.04 * chord * math.Sin(math.Pi*xFrac)
		var y float64
		if math.Sin(theta) >= 0 {
			y = camber + yt
		} else {
			y = camber - yt*0.65
		}
		z := (0.35 - xFrac) * chord
		pts[i] = [2]float64{z, y}
	}
	return pts
}

func mbplnBuildWingPanel(
	sub *mbplnSubmesh,
	trim *mbplnSubmesh,
	halfSpan, rootX, rootY, rootZ, chord, thick, dihedral float64,
	side float64, // -1 left, +1 right
	addRoundel bool,
	roundelR float64,
) {
	const profSegs = 16
	baseProf := mbplnAirfoilProfile(chord, thick, profSegs)

	// Spanwise stations from root to rounded wingtip.
	spanFracs := []float64{0.0, 0.25, 0.55, 0.84, 0.93, 0.98, 1.0}
	chordScales := []float64{1.0, 1.0, 1.0, 0.99, 0.92, 0.72, 0.34}
	thickScales := []float64{1.0, 1.0, 1.0, 0.96, 0.85, 0.62, 0.28}

	rings := make([][][3]float64, len(spanFracs))
	for s, f := range spanFracs {
		x := side * (rootX + (halfSpan-rootX)*f)
		yOff := (halfSpan - rootX) * f * math.Tan(dihedral)
		cs := chordScales[s]
		ts := thickScales[s]
		ring := make([][3]float64, profSegs)
		for i := 0; i < profSegs; i++ {
			// Keep winding outward for both left (-1) and right (+1) panels.
			idx := i
			if side < 0 {
				idx = (profSegs - i) % profSegs
			}
			pz := rootZ + baseProf[idx][0]*cs
			py := rootY + yOff + baseProf[idx][1]*ts
			ring[i] = [3]float64{x, py, pz}
		}
		rings[s] = ring
	}
	sub.addLoftClosed(rings, true, true)

	// Wingtip accent stripe band near 86%..92% span.
	bandX0 := side * (rootX + (halfSpan-rootX)*0.84)
	bandX1 := side * (rootX + (halfSpan-rootX)*0.91)
	bandY0 := rootY + (halfSpan-rootX)*0.84*math.Tan(dihedral) + thick*0.66 + 0.008
	bandY1 := rootY + (halfSpan-rootX)*0.91*math.Tan(dihedral) + thick*0.64 + 0.008
	zLead := rootZ + chord*0.26
	zTrail := rootZ - chord*0.56
	if side > 0 {
		trim.addQuadAuto(
			[3]float64{bandX0, bandY0, zTrail},
			[3]float64{bandX0, bandY0, zLead},
			[3]float64{bandX1, bandY1, zLead},
			[3]float64{bandX1, bandY1, zTrail},
		)
	} else {
		trim.addQuadAuto(
			[3]float64{bandX1, bandY1, zTrail},
			[3]float64{bandX1, bandY1, zLead},
			[3]float64{bandX0, bandY0, zLead},
			[3]float64{bandX0, bandY0, zTrail},
		)
	}

	// Painted upper-wing roundel / star disc.
	if addRoundel && roundelR > 0 {
		rx := side * (rootX + (halfSpan-rootX)*0.68)
		ry := rootY + (halfSpan-rootX)*0.68*math.Tan(dihedral) + thick*0.68 + 0.010
		trim.addDiscY(rx, ry, rootZ-chord*0.08, roundelR, 1, 18)
	}
}

func mbplnBuildWings(opts mbplnOptions, lay mbplnLayout, rng *mbplnRNG, mats *mbplnMaterials) {
	halfSpan := lay.span * 0.5
	chord := lay.chord
	thick := chord * 0.115
	upperZ := lay.wingZ + lay.stagger
	lowerZ := lay.wingZ

	// Upper wing spans continuously across the center section.
	// Slight center-section chord cutout above cockpit is approximated via a recessed center panel.
	centerHalfW := lay.fuseHalfW * 0.95
	mats.fabric.addBox(0, lay.upperWingY+thick*0.18, upperZ+chord*0.04, centerHalfW*2.02, thick*0.86, chord*0.78)
	// Center wing stripe accent.
	mats.trim.addBox(0, lay.upperWingY+thick*0.63, upperZ+chord*0.04, centerHalfW*0.60, 0.012, chord*0.76)

	roundelR := chord * 0.34
	if opts.Style == "stunt" {
		roundelR = chord * 0.30
	}
	_ = rng // Reserved for future rib variation; keeps deterministic signature consistent.

	for _, side := range []float64{-1, 1} {
		// Upper wing left & right panels.
		mbplnBuildWingPanel(mats.fabric, mats.trim, halfSpan, centerHalfW*0.92, lay.upperWingY, upperZ, chord, thick, lay.dihedral*0.35, side, true, roundelR)

		// Lower wing (slightly shorter span on fighter & stunt, full span on duster).
		lowerHalfSpan := halfSpan * 0.94
		if opts.Style == "duster" {
			lowerHalfSpan = halfSpan * 0.98
		}
		lowerRootX := lay.fuseHalfW * 0.82
		mbplnBuildWingPanel(mats.fabric, mats.trim, lowerHalfSpan, lowerRootX, lay.lowerWingY, lowerZ, chord*0.96, thick*0.95, lay.dihedral, side, false, 0)
	}
}

// =============================================================================
// Interplane Struts, Cabane Struts & X-Bracing Rigging Wires
// =============================================================================

func mbplnBuildStrutsAndRigging(opts mbplnOptions, lay mbplnLayout, mats *mbplnMaterials) {
	halfSpan := lay.span * 0.5
	upperZ := lay.wingZ + lay.stagger
	lowerZ := lay.wingZ
	strutR := lay.chord * 0.030
	wireR := lay.chord * 0.008

	// Helper to compute wing surface attachment point at given span X.
	upperPt := func(x, zOff float64) [3]float64 {
		y := lay.upperWingY + math.Max(0, math.Abs(x)-lay.fuseHalfW*0.9)*math.Tan(lay.dihedral*0.35)
		return [3]float64{x, y, upperZ + zOff}
	}
	lowerPt := func(x, zOff float64) [3]float64 {
		y := lay.lowerWingY + math.Max(0, math.Abs(x)-lay.fuseHalfW*0.8)*math.Tan(lay.dihedral)
		return [3]float64{x, y, lowerZ + zOff}
	}

	zFront := lay.chord * 0.22
	zRear := -lay.chord * 0.28

	// Outer interplane N-struts (left & right).
	outerX := halfSpan * 0.68
	innerX := halfSpan * 0.34
	for _, side := range []float64{-1, 1} {
		ox := side * outerX
		uF := upperPt(ox, zFront)
		uR := upperPt(ox, zRear)
		lF := lowerPt(ox, zFront)
		lR := lowerPt(ox, zRear)

		// Front and rear vertical interplane struts + diagonal N-brace.
		mats.wood.addStrut(lF, uF, strutR, 10)
		mats.wood.addStrut(lR, uR, strutR, 10)
		mats.wood.addStrut(lF, uR, strutR*0.82, 8)

		// Fighter & duster add an inner bay strut pair on wider spans.
		if opts.Style == "fighter" || opts.Style == "duster" {
			ix := side * innerX
			iuF := upperPt(ix, zFront)
			iuR := upperPt(ix, zRear)
			ilF := lowerPt(ix, zFront)
			ilR := lowerPt(ix, zRear)
			mats.wood.addStrut(ilF, iuF, strutR*0.92, 10)
			mats.wood.addStrut(ilR, iuR, strutR*0.92, 10)

			// Outer bay X-bracing rigging wires (front and rear planes).
			mats.steel.addStrut(ilF, uF, wireR, 6)
			mats.steel.addStrut(iuF, lF, wireR, 6)
			mats.steel.addStrut(ilR, uR, wireR, 6)
			mats.steel.addStrut(iuR, lR, wireR, 6)
		}

		// Inner bay flying & landing wires from fuselage root to outer/inner bay.
		bayX := outerX
		if opts.Style == "fighter" || opts.Style == "duster" {
			bayX = innerX
		}
		bx := side * bayX
		rootTop := [3]float64{side * lay.fuseHalfW * 0.85, lay.upperWingY, upperZ + zFront}
		rootBot := [3]float64{side * lay.fuseHalfW * 0.85, lay.lowerWingY, lowerZ + zFront}
		mats.steel.addStrut(rootBot, upperPt(bx, zFront), wireR, 6)
		mats.steel.addStrut(rootTop, lowerPt(bx, zFront), wireR, 6)
		mats.steel.addStrut(
			[3]float64{side * lay.fuseHalfW * 0.85, lay.lowerWingY, lowerZ + zRear},
			upperPt(bx, zRear), wireR, 6,
		)
		mats.steel.addStrut(
			[3]float64{side * lay.fuseHalfW * 0.85, lay.upperWingY, upperZ + zRear},
			lowerPt(bx, zRear), wireR, 6,
		)

		// Cabane struts supporting the upper wing center section above the fuselage.
		cabFuseX := side * lay.fuseHalfW * 0.78
		cabTopX := side * lay.fuseHalfW * 0.92
		fuseTopY := lay.fuseHalfH * 0.82
		mats.wood.addStrut([3]float64{cabFuseX, fuseTopY, upperZ + zFront*0.9}, [3]float64{cabTopX, lay.upperWingY, upperZ + zFront*0.9}, strutR*0.90, 8)
		mats.wood.addStrut([3]float64{cabFuseX, fuseTopY, upperZ + zRear*0.9}, [3]float64{cabTopX, lay.upperWingY, upperZ + zRear*0.9}, strutR*0.90, 8)
		mats.steel.addStrut([3]float64{cabFuseX, fuseTopY, upperZ + zFront*0.9}, [3]float64{cabTopX, lay.upperWingY, upperZ + zRear*0.9}, wireR*1.4, 6)
	}
}

// =============================================================================
// Empennage (Horizontal Stabilizer, Elevator, Vertical Fin & Rudder)
// =============================================================================

func mbplnBuildEmpennage(opts mbplnOptions, lay mbplnLayout, mats *mbplnMaterials) {
	tailZ := lay.tailZ
	hSpan := lay.span * 0.28
	hChord := lay.chord * 0.62
	hThick := hChord * 0.10
	hY := lay.fuseHalfH * 0.26

	// Horizontal stabilizer & elevator (left and right airfoil panels).
	for _, side := range []float64{-1, 1} {
		mbplnBuildWingPanel(mats.fabric, mats.trim, hSpan*0.5, 0.02, hY, tailZ+hChord*0.32, hChord, hThick, 0, side, false, 0)
		// Diagonal tailplane bracing strut underneath.
		mats.steel.addStrut(
			[3]float64{side * lay.fuseHalfW * 0.14, -lay.fuseHalfH * 0.14, tailZ + hChord*0.26},
			[3]float64{side * hSpan * 0.34, hY - hThick*0.2, tailZ + hChord*0.28},
			lay.chord*0.016, 6,
		)
	}

	// Vertical fin & swept rounded rudder built as a lofted vertical airfoil.
	finH := lay.height * 0.38
	if opts.Style == "duster" {
		finH = lay.height * 0.42
	}
	finChord := lay.chord * 0.68
	finThick := finChord * 0.10
	const profSegs = 14
	baseProf := mbplnAirfoilProfile(finChord, finThick, profSegs)

	yFracs := []float64{0.0, 0.30, 0.65, 0.88, 1.0}
	cScales := []float64{1.0, 0.95, 0.80, 0.54, 0.22}
	zShifts := []float64{0.0, -finChord * 0.06, -finChord * 0.14, -finChord * 0.22, -finChord * 0.28}

	rings := make([][][3]float64, len(yFracs))
	for s, f := range yFracs {
		y := hY + finH*f
		cs := cScales[s]
		zs := tailZ + finChord*0.28 + zShifts[s]
		ring := make([][3]float64, profSegs)
		for i := 0; i < profSegs; i++ {
			pz := zs + baseProf[i][0]*cs
			px := baseProf[i][1] * cs
			ring[i] = [3]float64{px, y, pz}
		}
		rings[s] = ring
	}
	mats.fabric.addLoftClosed(rings, true, true)

	// Painted rudder accent stripe on both sides of vertical tail.
	stripeY0 := hY + finH*0.18
	stripeY1 := hY + finH*0.76
	stripeZ0 := tailZ - finChord*0.22
	stripeZ1 := tailZ + finChord*0.06
	for _, side := range []float64{-1, 1} {
		x := side * (finThick*0.58 + 0.008)
		p0 := [3]float64{x, stripeY0, stripeZ0}
		p1 := [3]float64{x, stripeY0, stripeZ1}
		p2 := [3]float64{x, stripeY1, stripeZ1 - finChord*0.14}
		p3 := [3]float64{x, stripeY1, stripeZ0 - finChord*0.06}
		if side > 0 {
			mats.trim.addQuadAuto(p0, p3, p2, p1)
		} else {
			mats.trim.addQuadAuto(p0, p1, p2, p3)
		}
	}
}

// =============================================================================
// Undercarriage (Main Landing Gear Wheels, Wheel Spats & Tail Skid/Wheel)
// =============================================================================

func mbplnBuildUndercarriage(opts mbplnOptions, lay mbplnLayout, mats *mbplnMaterials) {
	wz := lay.wheelZ
	wy := lay.wheelY
	wR := lay.wheelRadius
	track := lay.wheelTrack
	strutR := lay.fuseHalfW * 0.085
	if opts.Style == "duster" {
		strutR = lay.fuseHalfW * 0.115
	}

	// Main axle bar connecting left and right wheels.
	mats.steel.addCylinderX(-track-wR*0.28, wy, wz, strutR*0.85, 2.0*(track+wR*0.28), 10)

	// V-strut landing gear legs from fuselage lower longerons to axle.
	fuseBotY := -lay.fuseHalfH * 0.88
	fwdZ := wz + lay.length*0.075
	aftZ := wz - lay.length*0.085
	for _, side := range []float64{-1, 1} {
		fx := side * lay.fuseHalfW * 0.78
		ax := side * track
		mats.steel.addStrut([3]float64{fx, fuseBotY, fwdZ}, [3]float64{ax, wy, wz}, strutR, 8)
		mats.steel.addStrut([3]float64{fx, fuseBotY, aftZ}, [3]float64{ax, wy, wz}, strutR, 8)

		// Cross-bracing wire between opposite gear legs.
		mats.steel.addStrut([3]float64{fx, fuseBotY, fwdZ}, [3]float64{-ax, wy, wz}, strutR*0.28, 6)

		// Main wheel: rubber tire torus + brushed aluminum hub disc + spokes.
		tireTubeR := wR * 0.26
		tireMajorR := wR - tireTubeR
		wheelX := side * (track + tireTubeR*0.6)
		mats.rubber.addTorusX(wheelX, wy, wz, tireMajorR, tireTubeR, 20, 10)
		// Inner & outer wheel cover discs.
		mats.aluminum.addCylinderX(wheelX-tireTubeR*0.55, wy, wz, tireMajorR*0.88, tireTubeR*1.10, 16)
		// Hub nut cap.
		mats.brass.addCylinderX(wheelX-tireTubeR*0.72, wy, wz, tireMajorR*0.26, tireTubeR*1.44, 10)
		// Radial spokes on outer face.
		spokeX := wheelX + side*tireTubeR*0.62
		for sp := 0; sp < 6; sp++ {
			ang := math.Pi * float64(sp) / 6.0
			dy := math.Sin(ang) * tireMajorR * 0.82
			dz := math.Cos(ang) * tireMajorR * 0.82
			mats.steel.addStrut([3]float64{spokeX, wy - dy, wz - dz}, [3]float64{spokeX, wy + dy, wz + dz}, strutR*0.22, 6)
		}

		// Streamlined teardrop wheel spats on stunt biplane.
		if opts.Style == "stunt" {
			spatCenterY := wy + wR*0.22
			mats.fabric.addEllipsoid(wheelX, spatCenterY, wz-wR*0.18, tireTubeR*1.55, wR*0.76, wR*1.55, 14, 10)
			mats.trim.addEllipsoid(wheelX, spatCenterY+wR*0.02, wz-wR*0.22, tireTubeR*1.60, wR*0.24, wR*1.48, 12, 8)
		}
	}

	// Aft tail skid (fighter) or steerable tail wheel (stunt & duster).
	tsz := lay.tailSkidZ
	tsy := lay.tailSkidY
	if opts.Style == "fighter" {
		// Varnished spruce tail skid with steel ground shoe.
		mats.wood.addStrut(
			[3]float64{0, -lay.fuseHalfH * 0.22, tsz + lay.length*0.06},
			[3]float64{0, tsy + 0.025, tsz},
			strutR*0.72, 8,
		)
		mats.steel.addBox(0, tsy+0.015, tsz, strutR*1.6, 0.03, lay.length*0.04)
	} else {
		// Tail wheel fork & small rubber tire.
		twR := wR * 0.34
		twTube := twR * 0.32
		twCenterY := tsy + twR
		mats.steel.addStrut(
			[3]float64{0, -lay.fuseHalfH * 0.20, tsz + lay.length*0.04},
			[3]float64{0, twCenterY, tsz},
			strutR*0.65, 8,
		)
		mats.rubber.addTorusX(0, twCenterY, tsz, twR-twTube, twTube, 14, 8)
		mats.aluminum.addCylinderX(-twTube*0.6, twCenterY, tsz, (twR-twTube)*0.85, twTube*1.2, 10)
	}
}

// =============================================================================
// Style-Specific Mission Equipment
// =============================================================================

func mbplnBuildFighterEquipment(lay mbplnLayout, mats *mbplnMaterials) {
	// Twin synchronized cowling-mounted machine guns ahead of the windscreen.
	gunY := lay.fuseHalfH * 1.08
	gunZ0 := lay.cockpitZ + lay.length*0.10
	gunZ1 := lay.noseZ + lay.cowlLength*0.18
	gunR := lay.fuseHalfW * 0.095
	gunSpacing := lay.fuseHalfW * 0.34

	for _, side := range []float64{-1, 1} {
		gx := side * gunSpacing
		// Breech receiver box.
		mats.steel.addBox(gx, gunY, gunZ0+lay.length*0.04, gunR*2.4, gunR*2.4, lay.length*0.10)
		// Perforated cooling barrel jacket.
		mats.steel.addCylinderZ(gx, gunY+gunR*0.15, gunZ0+lay.length*0.08, gunR, gunZ1-(gunZ0+lay.length*0.08), 10)
		// Brass muzzle flash cone & feed chute.
		mats.brass.addTaperedCylinderZ(gx, gunY+gunR*0.15, gunZ1, gunR*0.75, gunR*1.15, lay.length*0.025, 10)
		mats.brass.addBox(gx, gunY-gunR*1.1, gunZ0+lay.length*0.04, gunR*1.2, gunR*1.4, lay.length*0.06)
	}

	// Ring-and-bead Aldis-style gunsight centered between the machine guns.
	sightZ := gunZ0 + lay.length*0.08
	mats.brass.addCylinderZ(0, gunY+gunR*1.3, sightZ, gunR*0.48, lay.length*0.10, 10)
	mats.steel.addStrut([3]float64{0, gunY - gunR*0.4, sightZ + lay.length*0.05}, [3]float64{0, gunY + gunR*1.2, sightZ + lay.length*0.05}, gunR*0.24, 6)
}

func mbplnBuildStuntEquipment(lay mbplnLayout, mats *mbplnMaterials) {
	// Wingtip smoke-oil injector pods & aerobatic sight triangles on outer struts.
	halfSpan := lay.span * 0.5
	upperZ := lay.wingZ + lay.stagger
	podR := lay.chord * 0.032
	for _, side := range []float64{-1, 1} {
		tipX := side * halfSpan * 0.96
		tipY := lay.upperWingY + halfSpan*0.90*math.Tan(lay.dihedral*0.35) - lay.chord*0.04
		mats.aluminum.addCylinderZ(tipX, tipY, upperZ-lay.chord*0.58, podR, lay.chord*0.48, 10)
		mats.brass.addTaperedCylinderZ(tipX, tipY, upperZ-lay.chord*0.66, podR*0.45, podR*0.95, lay.chord*0.10, 8)
	}
	// Racing dorsal spine fairing behind headrest.
	mats.trim.addTaperedBox(
		0, lay.fuseHalfH*0.96, lay.cockpitZ-lay.length*0.22,
		lay.fuseHalfW*0.36, lay.fuseHalfW*0.10, lay.fuseHalfH*0.26,
		lay.length*0.26, lay.length*0.22,
	)
}

func mbplnBuildDusterEquipment(lay mbplnLayout, mats *mbplnMaterials) {
	// Trailing-edge underwing chemical spray booms with evenly spaced brass atomizing nozzles.
	lowerHalfSpan := lay.span * 0.5 * 0.92
	boomZ := lay.wingZ - lay.chord*0.52
	boomDrop := lay.chord * 0.16
	boomR := lay.chord * 0.024

	for _, side := range []float64{-1, 1} {
		x0 := side * lay.fuseHalfW * 0.95
		x1 := side * lowerHalfSpan * 0.94
		y0 := lay.lowerWingY - boomDrop
		y1 := lay.lowerWingY + (lowerHalfSpan*0.94-lay.fuseHalfW*0.8)*math.Tan(lay.dihedral) - boomDrop

		// Main aluminum spray boom pipe.
		mats.aluminum.addStrut([3]float64{x0, y0, boomZ}, [3]float64{x1, y1, boomZ}, boomR, 10)

		// Vertical mounting brackets to the lower wing underside.
		const brackets = 4
		for b := 0; b < brackets; b++ {
			t := float64(b) / float64(brackets-1)
			bx := x0 + (x1-x0)*t
			by := y0 + (y1-y0)*t
			mats.steel.addStrut([3]float64{bx, by, boomZ}, [3]float64{bx, by + boomDrop, boomZ + lay.chord*0.06}, boomR*0.48, 6)
		}

		// Brass atomizing spray nozzles distributed along the boom.
		const nozzles = 9
		for n := 0; n < nozzles; n++ {
			t := 0.06 + 0.88*float64(n)/float64(nozzles-1)
			nx := x0 + (x1-x0)*t
			ny := y0 + (y1-y0)*t
			mats.brass.addStrut([3]float64{nx, ny, boomZ}, [3]float64{nx, ny - boomR*2.4, boomZ - boomR*1.4}, boomR*0.52, 6)
		}
	}

	// Wind-driven chemical pump fan mounted under the fuselage belly.
	pumpY := -lay.fuseHalfH * 1.15
	pumpZ := lay.wingZ + lay.chord*0.10
	mats.aluminum.addCylinderZ(0, pumpY, pumpZ-lay.length*0.03, lay.fuseHalfW*0.18, lay.length*0.06, 10)
	mats.steel.addStrut([3]float64{0, -lay.fuseHalfH * 0.88, pumpZ}, [3]float64{0, pumpY, pumpZ}, lay.fuseHalfW*0.06, 6)
	mats.brass.addBox(0, pumpY, pumpZ+lay.length*0.04, lay.fuseHalfW*0.46, lay.fuseHalfW*0.08, lay.length*0.012)
}

// =============================================================================
// Grounding & Pitch Attitude Helpers
// =============================================================================

func mbplnPitchAssembly(mats *mbplnMaterials, angleRad float64) {
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	for _, s := range mats.all() {
		for i := range s.positions {
			y := float64(s.positions[i].Y)
			z := float64(s.positions[i].Z)
			s.positions[i].Y = float32(y*ca - z*sa)
			s.positions[i].Z = float32(y*sa + z*ca)

			ny := float64(s.normals[i].Y)
			nz := float64(s.normals[i].Z)
			nx := float64(s.normals[i].X)
			nx, ny, nz = mbplnNormalize3(nx, ny*ca-nz*sa, ny*sa+nz*ca)
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mbplnGroundAssembly(mats *mbplnMaterials) {
	minY := math.Inf(1)
	for _, s := range mats.all() {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// =============================================================================
// Geometry Primitives & Deterministic Helpers
// =============================================================================

type mbplnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbplnSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbplnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbplnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbplnSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mbplnSubmesh) addQuadAuto(p0, p1, p2, p3 [3]float64) {
	n := mbplnFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n)
}

func (m *mbplnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p0 := [3]float64{cx - hx, cy - hy, cz - hz}
	p1 := [3]float64{cx + hx, cy - hy, cz - hz}
	p2 := [3]float64{cx + hx, cy + hy, cz - hz}
	p3 := [3]float64{cx - hx, cy + hy, cz - hz}
	p4 := [3]float64{cx - hx, cy - hy, cz + hz}
	p5 := [3]float64{cx + hx, cy - hy, cz + hz}
	p6 := [3]float64{cx + hx, cy + hy, cz + hz}
	p7 := [3]float64{cx - hx, cy + hy, cz + hz}

	m.addQuad(p7, p6, p2, p3, [3]float64{0, 1, 0})
	m.addQuad(p0, p1, p5, p4, [3]float64{0, -1, 0})
	m.addQuad(p4, p5, p6, p7, [3]float64{0, 0, 1})
	m.addQuad(p1, p0, p3, p2, [3]float64{0, 0, -1})
	m.addQuad(p5, p1, p2, p6, [3]float64{1, 0, 0})
	m.addQuad(p0, p4, p7, p3, [3]float64{-1, 0, 0})
}

func (m *mbplnSubmesh) addTaperedBox(cx, cy, cz, botW, topW, hY, botD, topD float64) {
	hy := hY * 0.5
	bhx, bhz := botW*0.5, botD*0.5
	thx, thz := topW*0.5, topD*0.5

	p0 := [3]float64{cx - bhx, cy - hy, cz - bhz}
	p1 := [3]float64{cx + bhx, cy - hy, cz - bhz}
	p2 := [3]float64{cx + thx, cy + hy, cz - thz}
	p3 := [3]float64{cx - thx, cy + hy, cz - thz}
	p4 := [3]float64{cx - bhx, cy - hy, cz + bhz}
	p5 := [3]float64{cx + bhx, cy - hy, cz + bhz}
	p6 := [3]float64{cx + thx, cy + hy, cz + thz}
	p7 := [3]float64{cx - thx, cy + hy, cz + thz}

	m.addQuad(p7, p6, p2, p3, [3]float64{0, 1, 0})
	m.addQuad(p0, p1, p5, p4, [3]float64{0, -1, 0})
	m.addQuadAuto(p4, p5, p6, p7)
	m.addQuadAuto(p1, p0, p3, p2)
	m.addQuadAuto(p5, p1, p2, p6)
	m.addQuadAuto(p0, p4, p7, p3)
}

// addLoftClosed lofts a sequence of equal-length closed rings with optional start/end caps.
func (m *mbplnSubmesh) addLoftClosed(rings [][][3]float64, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	// Rings run either way round and the loft towards the nose or the tail: turn them so that its sides face away from its axis.
	outward := 0.0
	for r := 0; r < len(rings)-1; r++ {
		r0, r1 := rings[r], rings[r+1]
		if len(r0) != nSeg || len(r1) != nSeg {
			continue
		}
		var c [3]float64
		for _, p := range r0 {
			for k := range c {
				c[k] += p[k] / float64(nSeg)
			}
		}
		for i, p := range r0 {
			n := mbplnFaceNormal(p, r0[(i+1)%nSeg], r1[(i+1)%nSeg])
			for k := range c {
				outward += n[k] * (p[k] - c[k])
			}
		}
	}
	if outward < 0 {
		turned := make([][][3]float64, len(rings))
		for r, ring := range rings {
			turned[r] = slices.Clone(ring)
			slices.Reverse(turned[r])
		}
		rings = turned
	}
	for r := 0; r < len(rings)-1; r++ {
		r0, r1 := rings[r], rings[r+1]
		if len(r0) != nSeg || len(r1) != nSeg {
			continue
		}
		for i := 0; i < nSeg; i++ {
			next := (i + 1) % nSeg
			p0, p1, p2, p3 := r0[i], r0[next], r1[next], r1[i]
			n := mbplnFaceNormal(p0, p1, p2)
			u0 := float64(i) / float64(nSeg)
			u1 := float64(i+1) / float64(nSeg)
			v0 := float64(r) / float64(len(rings)-1)
			v1 := float64(r+1) / float64(len(rings)-1)
			i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], u0, v0)
			i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], u1, v0)
			i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], u1, v1)
			i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], u0, v1)
			m.addTri(i0, i1, i2)
			m.addTri(i0, i2, i3)
		}
	}
	if capStart {
		m.addRingCap(rings[0], true)
	}
	if capEnd {
		m.addRingCap(rings[len(rings)-1], false)
	}
}

func (m *mbplnSubmesh) addRingCap(ring [][3]float64, flip bool) {
	nSeg := len(ring)
	if nSeg < 3 {
		return
	}
	var cx, cy, cz float64
	for _, p := range ring {
		cx += p[0]
		cy += p[1]
		cz += p[2]
	}
	inv := 1.0 / float64(nSeg)
	center := [3]float64{cx * inv, cy * inv, cz * inv}

	// Compute average cap normal from Newell-like fan around center.
	var nx, ny, nz float64
	for i := 0; i < nSeg; i++ {
		next := (i + 1) % nSeg
		a, b := ring[i], ring[next]
		if flip {
			a, b = b, a
		}
		fn := mbplnFaceNormal(center, a, b)
		nx += fn[0]
		ny += fn[1]
		nz += fn[2]
	}
	nx, ny, nz = mbplnNormalize3(nx, ny, nz)

	cIdx := m.addVertex(center[0], center[1], center[2], nx, ny, nz, 0.5, 0.5)
	verts := make([]uint32, nSeg)
	for i, p := range ring {
		ang := 2.0 * math.Pi * float64(i) / float64(nSeg)
		verts[i] = m.addVertex(p[0], p[1], p[2], nx, ny, nz, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < nSeg; i++ {
		next := (i + 1) % nSeg
		if flip {
			m.addTri(cIdx, verts[next], verts[i])
		} else {
			m.addTri(cIdx, verts[i], verts[next])
		}
	}
}

func (m *mbplnSubmesh) addCylinderY(cx, baseY, cz, radius, height float64, segs int) {
	m.addStrut([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, segs)
}

func (m *mbplnSubmesh) addCylinderX(startX, cy, cz, radius, length float64, segs int) {
	m.addStrut([3]float64{startX, cy, cz}, [3]float64{startX + length, cy, cz}, radius, segs)
}

func (m *mbplnSubmesh) addCylinderZ(cx, cy, startZ, radius, length float64, segs int) {
	m.addStrut([3]float64{cx, cy, startZ}, [3]float64{cx, cy, startZ + length}, radius, segs)
}

func (m *mbplnSubmesh) addTaperedCylinderZ(cx, cy, startZ, r0, r1, length float64, segs int) {
	if segs < 3 || math.Abs(length) < 1e-6 {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + ca*r0, cy + sa*r0, startZ}
		ring1[i] = [3]float64{cx + ca*r1, cy + sa*r1, startZ + length}
	}
	m.addLoftClosed([][][3]float64{ring0, ring1}, true, true)
}

func (m *mbplnSubmesh) addStrut(p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mbplnNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		ring0[i] = m.addVertex(p0[0]+nx*radius, p0[1]+ny*radius, p0[2]+nz*radius, nx, ny, nz, uFrac, 0)
		ring1[i] = m.addVertex(p1[0]+nx*radius, p1[1]+ny*radius, p1[2]+nz*radius, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	botCenter := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
	botRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		botRing[i] = m.addVertex(p0[0]+rx*radius, p0[1]+ry*radius, p0[2]+rz*radius, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(botCenter, botRing[next], botRing[i])
	}

	topCenter := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
	topRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		topRing[i] = m.addVertex(p1[0]+rx*radius, p1[1]+ry*radius, p1[2]+rz*radius, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(topCenter, topRing[i], topRing[next])
	}
}

func (m *mbplnSubmesh) addTorusX(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + minorR*sp
			py := cy + r*st
			pz := cz + r*ct
			nx := sp
			ny := cp * st
			nz := cp * ct
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
			m.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
		}
	}
}

func (m *mbplnSubmesh) addTorusZ(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mbplnSubmesh) addOvalTorusY(cx, cy, cz, rx, rz, minorR float64, majSegs, minSegs int) {
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		// Outward radial direction in XZ plane.
		radX, _, radZ := mbplnNormalize3(ct/math.Max(rx, 1e-4), 0, st/math.Max(rz, 1e-4))
		bx := cx + rx*ct
		bz := cz + rz*st
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			px := bx + radX*minorR*cp
			py := cy + minorR*sp
			pz := bz + radZ*minorR*cp
			nx := radX * cp
			ny := sp
			nz := radZ * cp
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
			m.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
		}
	}
}

func (m *mbplnSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, lonSegs, latSegs int) {
	grid := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := math.Pi * (v - 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[lat] = make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := cp * ct / math.Max(rx, 1e-4)
			ny := sp / math.Max(ry, 1e-4)
			nz := cp * st / math.Max(rz, 1e-4)
			grid[lat][lon] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			m.addTri(grid[lat][lon], grid[lat+1][lon+1], grid[lat][lon+1])
			m.addTri(grid[lat][lon], grid[lat+1][lon], grid[lat+1][lon+1])
		}
	}
}

func (m *mbplnSubmesh) addDiscY(cx, cy, cz, radius, normalSign float64, segs int) {
	ny := 1.0
	if normalSign < 0 {
		ny = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, 0, ny, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx+ca*radius, cy, cz+sa*radius, 0, ny, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if ny > 0 {
			m.addTri(cIdx, ring[next], ring[i])
		} else {
			m.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (m *mbplnSubmesh) addDiscX(cx, cy, cz, radius, normalSign float64, segs int) {
	nx := 1.0
	if normalSign < 0 {
		nx = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, nx, 0, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx, cy+sa*radius, cz+ca*radius, nx, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if nx > 0 {
			m.addTri(cIdx, ring[next], ring[i])
		} else {
			m.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (m *mbplnSubmesh) addDiscZ(cx, cy, cz, radius, normalSign float64, segs int) {
	nz := 1.0
	if normalSign < 0 {
		nz = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, 0, 0, nz, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx+ca*radius, cy+sa*radius, cz, 0, 0, nz, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if nz > 0 {
			m.addTri(cIdx, ring[i], ring[next])
		} else {
			m.addTri(cIdx, ring[next], ring[i])
		}
	}
}

func mbplnFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mbplnNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

func mbplnSignPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mbplnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mbplnRNG struct {
	state uint64
}

func mbplnNewRNG(seed int64) *mbplnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbplnRNG{state: s}
}

func (r *mbplnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbplnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mbplnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbplnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbplnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbplnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbiplane-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
