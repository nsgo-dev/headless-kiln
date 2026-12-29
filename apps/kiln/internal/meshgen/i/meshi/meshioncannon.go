package meshi

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	micnDefaultStyle = "planetary"
	micnDefaultCoils = 5
	micnDefaultSeed  = int64(1)

	micnMinElevation = 0.0
	micnMaxElevation = 85.0
	micnMinAzimuth   = -360.0
	micnMaxAzimuth   = 360.0
	micnMinCoils     = 2
	micnMaxCoils     = 12
)

var MeshioncannonCommand = &clikit.Command{
	Name:    "meshioncannon",
	Summary: "Generate procedural planetary defense ion cannon dome, orbital heavy particle battery, and siege plasma cannon GLBs",
	Define:  micnDefine,
}

type micnOptions struct {
	style        string
	width        float64
	depth        float64
	height       float64
	elevation    float64
	elevationSet bool
	azimuth      float64
	coils        int
	seed         int64
}

type micnNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	elevation float64
	azimuth   float64
	coils     int
	seed      int64
}

type micnReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elevation   float64    `json:"elevation"`
	Azimuth     float64    `json:"azimuth"`
	Coils       int        `json:"coils"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type micnResult struct {
	clikit.Result
	micnReport
}

func micnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		elevation float64
		azimuth   float64
		coils     int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", micnDefaultStyle, "ion cannon `style`: planetary, orbital, or siege")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall installation `height` in meters (0 uses style default)")
	fs.Float64Var(&elevation, "elev", 42.0, "barrel elevation pitch `angle` in degrees (0..85; defaults to style angle when omitted)")
	fs.Float64Var(&azimuth, "yaw", 0.0, "turret yaw rotation `angle` in degrees (-360..360)")
	fs.IntVar(&coils, "coils", micnDefaultCoils, "number of accelerator energy `coils` along barrel (2..12)")
	fs.Int64Var(&seed, "seed", micnDefaultSeed, "deterministic PRNG `seed` for structural detailing")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ioncannon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ioncannon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "planetary", "orbital", "siege":
		default:
			return clikit.Usagef("-style must be planetary, orbital, or siege, got %q", style)
		}

		if !micnIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !micnIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !micnIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !micnIsFinite(elevation) || elevation < micnMinElevation || elevation > micnMaxElevation {
			return clikit.Usagef("-elev must be in [0, 85], got %v", elevation)
		}
		if !micnIsFinite(azimuth) || azimuth < micnMinAzimuth || azimuth > micnMaxAzimuth {
			return clikit.Usagef("-yaw must be in [-360, 360], got %v", azimuth)
		}
		if coils < micnMinCoils || coils > micnMaxCoils {
			return clikit.Usagef("-coils must be in [%d, %d], got %d", micnMinCoils, micnMaxCoils, coils)
		}

		elevationSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "elev" {
				elevationSet = true
			}
		})

		opts := micnOptions{
			style:        style,
			width:        width,
			depth:        depth,
			height:       height,
			elevation:    elevation,
			elevationSet: elevationSet,
			azimuth:      azimuth,
			coils:        coils,
			seed:         seed,
		}

		rep, err := micnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := micnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshioncannon"},
			micnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, elev=%.1fdeg, azim=%.1fdeg, coils=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elevation, rep.Azimuth, rep.Coils, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type micnStyleDefaults struct {
	width       float64
	depth       float64
	height      float64
	elevation   float64
	domeHex     string
	gunmetalHex string
	concreteHex string
	steelHex    string
	copperHex   string
	hazardHex   string
	emissiveHex string
	emissiveRGB math3d.Vec3
}

func micnDefaultsForStyle(style string) micnStyleDefaults {
	switch style {
	case "orbital":
		return micnStyleDefaults{
			width:       12.0,
			depth:       13.5,
			height:      9.0,
			elevation:   25.0,
			domeHex:     "#cfd8e2",
			gunmetalHex: "#242a32",
			concreteHex: "#3a424c",
			steelHex:    "#83909e",
			copperHex:   "#c97a38",
			hazardHex:   "#e09a24",
			emissiveHex: "#3ce2ff",
			emissiveRGB: math3d.Vec3{X: 0.22, Y: 1.75, Z: 2.80},
		}
	case "siege":
		return micnStyleDefaults{
			width:       11.0,
			depth:       15.0,
			height:      8.8,
			elevation:   52.0,
			domeHex:     "#b8c0c8",
			gunmetalHex: "#282c32",
			concreteHex: "#4b4f54",
			steelHex:    "#78828c",
			copperHex:   "#c46f2c",
			hazardHex:   "#df8d1a",
			emissiveHex: "#32ccff",
			emissiveRGB: math3d.Vec3{X: 0.25, Y: 1.55, Z: 2.65},
		}
	default: // planetary
		return micnStyleDefaults{
			width:       14.0,
			depth:       14.0,
			height:      11.5,
			elevation:   42.0,
			domeHex:     "#dde3ea",
			gunmetalHex: "#2b313a",
			concreteHex: "#7c8085",
			steelHex:    "#828d99",
			copperHex:   "#cc7734",
			hazardHex:   "#dc921e",
			emissiveHex: "#3ad8ff",
			emissiveRGB: math3d.Vec3{X: 0.24, Y: 1.65, Z: 2.75},
		}
	}
}

func micnNormalizeOptions(opts micnOptions) (micnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.style))
	if style == "" {
		style = micnDefaultStyle
	}
	switch style {
	case "planetary", "orbital", "siege":
	default:
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: unsupported style %q", opts.style)
	}

	defs := micnDefaultsForStyle(style)

	width := opts.width
	if width == 0 {
		width = defs.width
	}
	if !micnIsFinite(width) || width <= 0 {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: width must be finite and > 0, got %v", opts.width)
	}

	depth := opts.depth
	if depth == 0 {
		depth = defs.depth
	}
	if !micnIsFinite(depth) || depth <= 0 {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: depth must be finite and > 0, got %v", opts.depth)
	}

	height := opts.height
	if height == 0 {
		height = defs.height
	}
	if !micnIsFinite(height) || height <= 0 {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: height must be finite and > 0, got %v", opts.height)
	}

	elevation := defs.elevation
	if opts.elevationSet {
		elevation = opts.elevation
	}
	if !micnIsFinite(elevation) || elevation < micnMinElevation || elevation > micnMaxElevation {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: elevation must be in [0, 85], got %v", elevation)
	}

	if !micnIsFinite(opts.azimuth) || opts.azimuth < micnMinAzimuth || opts.azimuth > micnMaxAzimuth {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: azimuth must be in [-360, 360], got %v", opts.azimuth)
	}

	coils := opts.coils
	if coils == 0 {
		coils = micnDefaultCoils
	}
	if coils < micnMinCoils || coils > micnMaxCoils {
		return micnNormalizedOpts{}, fmt.Errorf("gen mesh ioncannon: coils must be in [%d, %d], got %d", micnMinCoils, micnMaxCoils, coils)
	}

	return micnNormalizedOpts{
		style:     style,
		width:     width,
		depth:     depth,
		height:    height,
		elevation: elevation,
		azimuth:   opts.azimuth,
		coils:     coils,
		seed:      opts.seed,
	}, nil
}

type micnMaterials struct {
	dome     *micnSubmesh
	gunmetal *micnSubmesh
	concrete *micnSubmesh
	steel    *micnSubmesh
	copper   *micnSubmesh
	hazard   *micnSubmesh
	emissive *micnSubmesh
}

func (m *micnMaterials) all() []*micnSubmesh {
	return []*micnSubmesh{
		m.dome, m.gunmetal, m.concrete, m.steel, m.copper, m.hazard, m.emissive,
	}
}

func micnBuildModel(opts micnOptions) (*scenemodel.Built, micnReport, error) {
	cfg, err := micnNormalizeOptions(opts)
	if err != nil {
		return nil, micnReport{}, err
	}

	mats := &micnMaterials{
		dome:     &micnSubmesh{},
		gunmetal: &micnSubmesh{},
		concrete: &micnSubmesh{},
		steel:    &micnSubmesh{},
		copper:   &micnSubmesh{},
		hazard:   &micnSubmesh{},
		emissive: &micnSubmesh{},
	}
	rng := micnNewRNG(cfg.seed)

	switch cfg.style {
	case "planetary":
		micnBuildPlanetary(cfg, rng, mats)
	case "orbital":
		micnBuildOrbital(cfg, rng, mats)
	case "siege":
		micnBuildSiege(cfg, rng, mats)
	}

	// Ground cleanly onto y = 0.
	micnGroundAll(mats.all())

	defs := micnDefaultsForStyle(cfg.style)
	domeRGB := micnMustHexRGBLinear(defs.domeHex)
	gunmetalRGB := micnMustHexRGBLinear(defs.gunmetalHex)
	concreteRGB := micnMustHexRGBLinear(defs.concreteHex)
	steelRGB := micnMustHexRGBLinear(defs.steelHex)
	copperRGB := micnMustHexRGBLinear(defs.copperHex)
	hazardRGB := micnMustHexRGBLinear(defs.hazardHex)
	emissiveRGB := micnMustHexRGBLinear(defs.emissiveHex)

	emissiveMat := micnMakeMaterial("ion_cannon_emissive", emissiveRGB, 0.18, 0.10)
	emissiveMat.Emissive = defs.emissiveRGB

	matDefs := []struct {
		sub *micnSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.dome,
			mat: micnMakeMaterial("ion_cannon_dome_armor", domeRGB, 0.34, 0.55),
		},
		{
			sub: mats.gunmetal,
			mat: micnMakeMaterial("ion_cannon_gunmetal", gunmetalRGB, 0.38, 0.86),
		},
		{
			sub: mats.concrete,
			mat: micnMakeMaterial("ion_cannon_concrete", concreteRGB, 0.86, 0.04),
		},
		{
			sub: mats.steel,
			mat: micnMakeMaterial("ion_cannon_steel", steelRGB, 0.30, 0.88),
		},
		{
			sub: mats.copper,
			mat: micnMakeMaterial("ion_cannon_copper", copperRGB, 0.32, 0.90),
		},
		{
			sub: mats.hazard,
			mat: micnMakeMaterial("ion_cannon_hazard", hazardRGB, 0.52, 0.15),
		},
		{
			sub: mats.emissive,
			mat: emissiveMat,
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.sub == mats.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ion_cannon")
	if err := root.AddChild(node); err != nil {
		return nil, micnReport{}, fmt.Errorf("gen mesh ioncannon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ion_cannon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ion_cannon",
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

	rep := micnReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Elevation:   cfg.elevation,
		Azimuth:     cfg.azimuth,
		Coils:       cfg.coils,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   micnCleanVec3(bMin),
		BoundsMax:   micnCleanVec3(bMax),
	}
	return built, rep, nil
}

func micnWriteGLB(outPath string, opts micnOptions) (micnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return micnReport{}, errors.New("gen mesh ioncannon: output path is required")
	}

	built, rep, err := micnBuildModel(opts)
	if err != nil {
		return micnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return micnReport{}, fmt.Errorf("gen mesh ioncannon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return micnReport{}, fmt.Errorf("gen mesh ioncannon: mkdir: %w", err)
	}
	if err := micnWriteFileAtomic(outPath, glbBytes); err != nil {
		return micnReport{}, fmt.Errorf("gen mesh ioncannon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Planetary Defense Ion Cannon Dome
// ============================================================================

func micnBuildPlanetary(cfg micnNormalizedOpts, rng *micnRNG, mats *micnMaterials) {
	footR := 0.5 * math.Min(cfg.width, cfg.depth)
	hScale := cfg.height / 11.5
	azRad := cfg.azimuth * math.Pi / 180.0
	elRad := cfg.elevation * math.Pi / 180.0

	// 1. Octagonal reinforced concrete bunker foundation (2 stepped tiers).
	tier1H := 1.15 * hScale
	tier2H := 0.95 * hScale
	deckY := tier1H + tier2H
	mats.concrete.addPrism(micnVec3{0, 0, 0}, footR, footR*0.95, tier1H, 8, math.Pi/8.0)
	mats.concrete.addPrism(micnVec3{0, tier1H, 0}, footR*0.90, footR*0.84, tier2H, 8, math.Pi/8.0)

	// Angled concrete buttress ribs on all 8 octagonal corners.
	for i := 0; i < 8; i++ {
		ang := math.Pi/8.0 + float64(i)*math.Pi/4.0
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := micnVec3{-math.Sin(ang), 0, math.Cos(ang)}
		buttressCenter := dir.mul(footR * 0.89).add(micnVec3{0, tier1H * 0.72, 0})
		upTilt := micnVec3{0, 1, 0}.mul(0.88).sub(dir.mul(0.47)).norm()
		fwdTilt := tang.cross(upTilt).norm()
		mats.concrete.addOrientedBox(buttressCenter, tang, upTilt, fwdTilt,
			footR*0.055, tier1H*0.78, footR*0.09)

		// Steel anchor bollard atop each corner buttress.
		bollardBase := dir.mul(footR * 0.86).add(micnVec3{0, deckY, 0})
		mats.steel.addCylinder(bollardBase, bollardBase.add(micnVec3{0, 0.35 * hScale, 0}),
			footR*0.025, footR*0.02, 8, true)
	}

	// Rear bunker blast door housing & entry ramp (-Z side).
	doorZ := -footR * 0.90
	mats.concrete.addBox(micnVec3{0, tier1H * 0.65, doorZ}, footR*0.24, tier1H*0.65, footR*0.14)
	mats.gunmetal.addBox(micnVec3{0, tier1H * 0.52, doorZ - footR*0.13}, footR*0.16, tier1H*0.48, footR*0.03)
	mats.hazard.addBox(micnVec3{0, tier1H * 1.06, doorZ - footR*0.14}, footR*0.18, tier1H*0.06, footR*0.025)
	// Side entry frame pilasters.
	mats.steel.addBox(micnVec3{-footR * 0.18, tier1H * 0.55, doorZ - footR*0.13}, footR*0.025, tier1H*0.52, footR*0.04)
	mats.steel.addBox(micnVec3{footR * 0.18, tier1H * 0.55, doorZ - footR*0.13}, footR*0.025, tier1H*0.52, footR*0.04)

	// 2. Perimeter angled blast shields around the bunker deck (6 shields, leaving rear entrance clear).
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		// Skip the -Z entry face (angle ~ 3*pi/2).
		if math.Abs(math.Sin(ang)+1.0) < 0.15 {
			continue
		}
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := micnVec3{-math.Sin(ang), 0, math.Cos(ang)}
		shieldTilt := micnVec3{0, 1, 0}.mul(0.86).add(dir.mul(0.51)).norm()
		shieldNorm := tang.cross(shieldTilt).norm()
		shieldPos := dir.mul(footR * 0.78).add(micnVec3{0, deckY + 0.55*hScale, 0})
		shieldW := footR * 0.20
		shieldH := 0.58 * hScale
		mats.dome.addOrientedBox(shieldPos, tang, shieldTilt, shieldNorm, shieldW, shieldH, footR*0.028)
		// Hazard stripe band along top lip of blast shield.
		topLip := shieldPos.add(shieldTilt.mul(shieldH * 0.82)).add(shieldNorm.mul(footR * 0.015))
		mats.hazard.addOrientedBox(topLip, tang, shieldTilt, shieldNorm, shieldW*0.92, shieldH*0.12, footR*0.02)
		// Twin steel bracing struts behind shield.
		for _, side := range []float64{-0.55, 0.55} {
			pTop := shieldPos.add(tang.mul(shieldW * side)).sub(shieldNorm.mul(footR * 0.03))
			pBot := dir.mul(footR * 0.67).add(tang.mul(shieldW * side)).add(micnVec3{0, deckY, 0})
			mats.steel.addCylinder(pBot, pTop, footR*0.018, footR*0.016, 6, true)
		}
	}

	// 3. Heavy gear-toothed turret azimuth ring & lower power manifold collar.
	domeR := footR * 0.54
	ringH := 0.55 * hScale
	domeBaseY := deckY + ringH
	mats.gunmetal.addCylinder(
		micnVec3{0, deckY, 0},
		micnVec3{0, domeBaseY, 0},
		domeR*1.06, domeR*1.02, 24, true,
	)
	// Azimuth gear teeth around turret ring.
	toothCount := 24
	for i := 0; i < toothCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(toothCount)
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := micnVec3{-math.Sin(ang), 0, math.Cos(ang)}
		tPos := dir.mul(domeR * 1.07).add(micnVec3{0, deckY + ringH*0.45, 0})
		mats.steel.addOrientedBox(tPos, tang, micnVec3{0, 1, 0}, dir,
			domeR*0.04, ringH*0.32, domeR*0.035)
	}
	// Glowing power ring channel around turret base.
	mats.emissive.addTorusRing(
		micnVec3{0, deckY + ringH*0.86, 0},
		micnVec3{0, 1, 0},
		domeR*1.03, ringH*0.08, 28, 8,
	)

	// 4. Iconic armored spherical dome (oblate snow/titanium shell).
	domeCenterY := domeBaseY + domeR*0.36
	domeCenter := micnVec3{0, domeCenterY, 0}
	domeVertScale := 0.94
	mats.dome.addSphericalDome(domeCenter, domeR, domeVertScale, 28, 14, -0.32, 1.0)

	// Equatorial armored seam band & meridian reinforcement ribs.
	mats.gunmetal.addTorusRing(domeCenter, micnVec3{0, 1, 0}, domeR*1.01, domeR*0.045, 28, 8)
	mats.steel.addTorusRing(
		domeCenter.add(micnVec3{0, domeR * 0.42 * domeVertScale, 0}),
		micnVec3{0, 1, 0},
		domeR*0.91, domeR*0.028, 24, 6,
	)
	// Meridian armor panel ribs (rotated by azimuth so firing slot aligns).
	for i := 0; i < 8; i++ {
		ang := azRad + float64(i)*math.Pi/4.0
		// Leave front azimuth firing slot open.
		if i == 0 {
			continue
		}
		for s := 0; s < 6; s++ {
			lat0 := -0.15 + float64(s)*0.22
			lat1 := lat0 + 0.22
			p0 := domeCenter.add(micnVec3{
				math.Sin(ang) * math.Cos(lat0) * domeR * 1.015,
				math.Sin(lat0) * domeR * domeVertScale * 1.015,
				math.Cos(ang) * math.Cos(lat0) * domeR * 1.015,
			})
			p1 := domeCenter.add(micnVec3{
				math.Sin(ang) * math.Cos(lat1) * domeR * 1.015,
				math.Sin(lat1) * domeR * domeVertScale * 1.015,
				math.Cos(ang) * math.Cos(lat1) * domeR * 1.015,
			})
			mats.gunmetal.addCylinder(p0, p1, domeR*0.028, domeR*0.026, 6, true)
		}
	}

	// Armored firing slot cheek frames along barrel elevation plane.
	azFwd := micnVec3{math.Sin(azRad), 0, math.Cos(azRad)}
	azRight := micnVec3{math.Cos(azRad), 0, -math.Sin(azRad)}
	for _, side := range []float64{-1.0, 1.0} {
		for s := 0; s < 5; s++ {
			lat0 := 0.05 + float64(s)*0.24
			lat1 := lat0 + 0.24
			c0 := domeCenter.add(azFwd.mul(math.Cos(lat0) * domeR * 1.03)).
				add(micnVec3{0, math.Sin(lat0) * domeR * domeVertScale * 1.03, 0}).
				add(azRight.mul(side * domeR * 0.26))
			c1 := domeCenter.add(azFwd.mul(math.Cos(lat1) * domeR * 1.03)).
				add(micnVec3{0, math.Sin(lat1) * domeR * domeVertScale * 1.03, 0}).
				add(azRight.mul(side * domeR * 0.26))
			mats.gunmetal.addCylinder(c0, c1, domeR*0.055, domeR*0.055, 8, true)
		}
	}

	// Top sensor cupola & radar mast offset slightly rearward from apex.
	cupolaPos := domeCenter.add(azFwd.mul(-domeR * 0.22)).add(micnVec3{0, domeR * domeVertScale * 0.94, 0})
	mats.gunmetal.addCylinder(cupolaPos, cupolaPos.add(micnVec3{0, 0.35 * hScale, 0}), domeR*0.18, domeR*0.13, 12, true)
	mats.emissive.addTorusRing(cupolaPos.add(micnVec3{0, 0.22 * hScale, 0}), micnVec3{0, 1, 0}, domeR*0.155, domeR*0.02, 16, 6)
	mastBase := cupolaPos.add(micnVec3{0, 0.35 * hScale, 0})
	mats.steel.addCylinder(mastBase, mastBase.add(micnVec3{0, 0.85 * hScale, 0}), domeR*0.025, domeR*0.012, 8, true)

	// 5. Massive elevated fluted particle emitter barrel.
	barrelDir := azFwd.mul(math.Cos(elRad)).add(micnVec3{0, math.Sin(elRad), 0}).norm()
	barrelUp := azRight.cross(barrelDir).norm()
	pivot := domeCenter.add(micnVec3{0, domeR * 0.14, 0}).add(azFwd.mul(domeR * 0.18))
	barrelLen := math.Max(cfg.height*0.72, footR*1.25)
	breechR := domeR * 0.24
	muzzleR := domeR * 0.13

	// Heavy armored breech housing & recoil pistons.
	breechStart := pivot.add(barrelDir.mul(domeR * 0.45))
	breechEnd := pivot.add(barrelDir.mul(domeR * 0.95))
	mats.gunmetal.addCylinder(breechStart, breechEnd, breechR*1.22, breechR*1.08, 12, true)
	mats.dome.addCylinder(
		pivot.add(barrelDir.mul(domeR*0.52)),
		pivot.add(barrelDir.mul(domeR*0.86)),
		breechR*1.32, breechR*1.20, 10, true,
	)
	for _, side := range []float64{-1.0, 1.0} {
		pA := breechStart.add(azRight.mul(side * breechR * 1.15)).sub(barrelUp.mul(breechR * 0.35))
		pB := pA.add(barrelDir.mul(barrelLen * 0.34))
		mats.steel.addCylinder(pA, pB, breechR*0.18, breechR*0.14, 8, true)
		mats.copper.addCylinder(pA.add(barrelDir.mul(barrelLen*0.04)), pA.add(barrelDir.mul(barrelLen*0.18)), breechR*0.23, breechR*0.23, 8, true)
	}

	// Main fluted particle emitter barrel tube.
	tubeStart := breechEnd
	tubeEnd := pivot.add(barrelDir.mul(barrelLen))
	mats.gunmetal.addFlutedBarrel(tubeStart, tubeEnd, breechR*0.92, muzzleR, 12, 0.14)

	// Stacked copper induction coils & glowing electric-blue ion containment rings.
	for i := 0; i < cfg.coils; i++ {
		t := 0.12 + 0.72*float64(i)/float64(math.Max(1, float64(cfg.coils-1)))
		pos := tubeStart.lerp(tubeEnd, t)
		localR := breechR*0.92*(1.0-t) + muzzleR*t
		// Copper coil collar.
		coilHalf := barrelLen * 0.022
		mats.copper.addCylinder(
			pos.sub(barrelDir.mul(coilHalf)),
			pos.add(barrelDir.mul(coilHalf)),
			localR*1.32, localR*1.32, 16, true,
		)
		// Glowing cyan/blue ion accelerator ring.
		mats.emissive.addTorusRing(pos, barrelDir, localR*1.34, localR*0.14, 20, 8)
		// Twin steel rail clamps bridging coils.
		if i < cfg.coils-1 {
			tNext := 0.12 + 0.72*float64(i+1)/float64(math.Max(1, float64(cfg.coils-1)))
			nextPos := tubeStart.lerp(tubeEnd, tNext)
			for _, side := range []float64{-1.0, 1.0} {
				rOff := azRight.mul(side * localR * 1.24)
				mats.steel.addCylinder(pos.add(rOff), nextPos.add(rOff), localR*0.09, localR*0.08, 6, true)
			}
		}
	}

	// Flared magnetic focusing muzzle crown with 4 pronged field-stabilizer vanes & glowing core.
	crownStart := tubeEnd.sub(barrelDir.mul(barrelLen * 0.06))
	crownEnd := tubeEnd.add(barrelDir.mul(barrelLen * 0.08))
	mats.gunmetal.addCylinder(crownStart, crownEnd, muzzleR*1.08, muzzleR*1.48, 16, true)
	mats.emissive.addTorusRing(crownEnd, barrelDir, muzzleR*1.38, muzzleR*0.18, 20, 8)
	mats.emissive.addCylinder(
		tubeEnd.sub(barrelDir.mul(barrelLen*0.02)),
		crownEnd.sub(barrelDir.mul(barrelLen*0.01)),
		muzzleR*0.72, muzzleR*0.86, 14, true,
	)
	for v := 0; v < 4; v++ {
		vang := float64(v)*math.Pi/2.0 + math.Pi/4.0
		vDir := azRight.mul(math.Cos(vang)).add(barrelUp.mul(math.Sin(vang)))
		vTang := barrelDir.cross(vDir).norm()
		vCenter := crownEnd.add(vDir.mul(muzzleR * 1.55)).add(barrelDir.mul(barrelLen * 0.03))
		mats.steel.addOrientedBox(vCenter, vTang, vDir, barrelDir, muzzleR*0.14, muzzleR*0.38, barrelLen*0.075)
	}

	// 6. Radial capacitor cooling towers & power conduit pipes (4 towers around deck).
	towerCount := 4
	if cfg.width >= 18.0 {
		towerCount = 6
	}
	for i := 0; i < towerCount; i++ {
		ang := math.Pi/4.0 + float64(i)*2.0*math.Pi/float64(towerCount) + (rng.float64()-0.5)*0.05
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		tDist := footR * 0.69
		tBase := dir.mul(tDist).add(micnVec3{0, deckY, 0})
		tR := footR * 0.105
		tH := 2.35 * hScale * (0.94 + 0.12*rng.float64())
		tTop := tBase.add(micnVec3{0, tH, 0})

		// Concrete pad & dark gunmetal core silo.
		mats.concrete.addCylinder(tBase, tBase.add(micnVec3{0, 0.18 * hScale, 0}), tR*1.25, tR*1.18, 10, true)
		mats.gunmetal.addCylinder(tBase.add(micnVec3{0, 0.18 * hScale, 0}), tTop, tR*0.86, tR*0.82, 12, true)
		// Stacked steel radiator fins.
		for f := 0; f < 5; f++ {
			fy := deckY + (0.45+float64(f)*0.34)*hScale
			if fy > deckY+tH-0.25*hScale {
				break
			}
			mats.steel.addCylinder(
				dir.mul(tDist).add(micnVec3{0, fy, 0}),
				dir.mul(tDist).add(micnVec3{0, fy + 0.09*hScale, 0}),
				tR*1.16, tR*1.16, 12, true,
			)
		}
		// Copper discharge collar & dome cap.
		mats.copper.addCylinder(tTop.sub(micnVec3{0, 0.24 * hScale, 0}), tTop, tR*0.98, tR*0.98, 12, true)
		mats.dome.addSphericalDome(tTop, tR*0.86, 0.72, 12, 6, 0.0, 1.0)
		// Vertical emissive charge bar facing outward.
		barStart := tBase.add(dir.mul(tR * 0.92)).add(micnVec3{0, 0.40 * hScale, 0})
		barEnd := tBase.add(dir.mul(tR * 0.92)).add(micnVec3{0, tH * 0.78, 0})
		mats.emissive.addCylinder(barStart, barEnd, tR*0.12, tR*0.12, 6, true)

		// Swept power conduit pipe linking capacitor tower into dome base manifold.
		p0 := tBase.add(micnVec3{0, tH * 0.55, 0}).sub(dir.mul(tR * 0.7))
		p1 := dir.mul(tDist * 0.85).add(micnVec3{0, deckY + tH*0.55, 0})
		p2 := dir.mul(domeR * 1.08).add(micnVec3{0, deckY + ringH*0.55, 0})
		p3 := dir.mul(domeR * 0.96).add(micnVec3{0, deckY + ringH*0.55, 0})
		mats.gunmetal.addPipePolyline([]micnVec3{p0, p1, p2, p3}, tR*0.24, 8)
		mats.copper.addTorusRing(p1, dir, tR*0.30, tR*0.09, 10, 6)
		mats.copper.addTorusRing(p2, dir, tR*0.30, tR*0.09, 10, 6)
	}
}

// ============================================================================
// Style 2: Orbital Heavy Particle Battery (Space-Station Twin-Barrel Turret)
// ============================================================================

func micnBuildOrbital(cfg micnNormalizedOpts, rng *micnRNG, mats *micnMaterials) {
	footR := 0.5 * math.Min(cfg.width, cfg.depth)
	hScale := cfg.height / 9.0
	azRad := cfg.azimuth * math.Pi / 180.0
	elRad := cfg.elevation * math.Pi / 180.0

	azFwd := micnVec3{math.Sin(azRad), 0, math.Cos(azRad)}
	azRight := micnVec3{math.Cos(azRad), 0, -math.Sin(azRad)}
	up := micnVec3{0, 1, 0}

	// 1. Space-station hexagonal armored mounting bulkhead & docking clamps.
	deckH := 0.72 * hScale
	mats.concrete.addPrism(micnVec3{0, 0, 0}, footR*0.96, footR*0.88, deckH, 6, 0)
	mats.gunmetal.addPrism(micnVec3{0, deckH, 0}, footR*0.74, footR*0.66, 0.42*hScale, 12, 0)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := micnVec3{-math.Sin(ang), 0, math.Cos(ang)}
		clampPos := dir.mul(footR * 0.86).add(micnVec3{0, deckH * 0.72, 0})
		mats.steel.addOrientedBox(clampPos, tang, up, dir, footR*0.08, deckH*0.48, footR*0.12)
		// Hazard docking beacon strip.
		mats.hazard.addOrientedBox(clampPos.add(up.mul(deckH*0.52)), tang, up, dir, footR*0.06, deckH*0.09, footR*0.09)
	}

	// 2. Cylindrical azimuth gimbal pedestal with gear collar & stabilization struts.
	pedBaseY := deckH + 0.42*hScale
	pedH := 1.45 * hScale
	pedTopY := pedBaseY + pedH
	pedR := footR * 0.44
	mats.gunmetal.addCylinder(micnVec3{0, pedBaseY, 0}, micnVec3{0, pedTopY, 0}, pedR*1.08, pedR*0.94, 20, true)
	mats.steel.addTorusRing(micnVec3{0, pedBaseY + pedH*0.28, 0}, up, pedR*1.08, pedR*0.10, 24, 8)
	mats.emissive.addTorusRing(micnVec3{0, pedTopY - 0.14*hScale, 0}, up, pedR*0.98, pedR*0.065, 24, 8)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		dir := micnVec3{math.Cos(ang), 0, math.Sin(ang)}
		pBot := dir.mul(footR * 0.68).add(micnVec3{0, deckH + 0.18*hScale, 0})
		pTop := dir.mul(pedR * 0.96).add(micnVec3{0, pedTopY - 0.25*hScale, 0})
		mats.steel.addCylinder(pBot, pTop, pedR*0.08, pedR*0.07, 8, true)
	}

	// 3. Rotating armored turret housing (faceted casemate + rear reactor bustle).
	turretW := footR * 0.88
	turretH := 2.15 * hScale
	turretL := cfg.depth * 0.36
	turretCenter := micnVec3{0, pedTopY + turretH*0.52, 0}.add(azFwd.mul(-turretL * 0.08))

	// Main armored casemate body.
	mats.dome.addOrientedBox(turretCenter, azRight, up, azFwd, turretW*0.52, turretH*0.48, turretL*0.52)
	// Sloped upper glacis cap.
	capCenter := turretCenter.add(up.mul(turretH * 0.56))
	mats.dome.addOrientedBox(capCenter, azRight, up, azFwd, turretW*0.38, turretH*0.16, turretL*0.40)
	// Gunmetal armored belly & side sponsons.
	mats.gunmetal.addOrientedBox(turretCenter.sub(up.mul(turretH*0.46)), azRight, up, azFwd, turretW*0.46, turretH*0.14, turretL*0.48)
	for _, side := range []float64{-1.0, 1.0} {
		sponPos := turretCenter.add(azRight.mul(side * turretW * 0.58)).add(azFwd.mul(-turretL * 0.06))
		mats.gunmetal.addOrientedBox(sponPos, azRight, up, azFwd, turretW*0.14, turretH*0.34, turretL*0.38)
		mats.hazard.addOrientedBox(sponPos.add(azFwd.mul(turretL*0.38)), azRight, up, azFwd, turretW*0.12, turretH*0.12, turretL*0.03)
		// Side glowing energy cell vent.
		mats.emissive.addOrientedBox(sponPos.add(azRight.mul(side*turretW*0.15)), azRight, up, azFwd, turretW*0.025, turretH*0.10, turretL*0.24)
	}

	// Rear counterweight reactor bustle with exhaust louvers.
	bustlePos := turretCenter.sub(azFwd.mul(turretL * 0.68))
	mats.gunmetal.addOrientedBox(bustlePos, azRight, up, azFwd, turretW*0.44, turretH*0.40, turretL*0.26)
	mats.copper.addOrientedBox(bustlePos.sub(azFwd.mul(turretL*0.26)), azRight, up, azFwd, turretW*0.34, turretH*0.26, turretL*0.04)
	for l := -2; l <= 2; l++ {
		lPos := bustlePos.sub(azFwd.mul(turretL * 0.29)).add(up.mul(float64(l) * turretH * 0.09))
		mats.steel.addOrientedBox(lPos, azRight, up, azFwd, turretW*0.36, turretH*0.025, turretL*0.03)
	}

	// 4. Twin-barrel heavy particle defense battery.
	barrelDir := azFwd.mul(math.Cos(elRad)).add(up.mul(math.Sin(elRad))).norm()
	barrelUp := azRight.cross(barrelDir).norm()
	barrelLen := math.Max(cfg.depth*0.64, footR*1.45)
	twinOffset := turretW * 0.26
	barrelBaseR := footR * 0.088
	barrelTipR := footR * 0.056

	// Central trunnion yoke bridge.
	yokeCenter := turretCenter.add(azFwd.mul(turretL * 0.44)).add(up.mul(turretH * 0.05))
	mats.gunmetal.addCylinder(
		yokeCenter.sub(azRight.mul(turretW*0.58)),
		yokeCenter.add(azRight.mul(turretW*0.58)),
		turretH*0.22, turretH*0.22, 14, true,
	)

	for _, side := range []float64{-1.0, 1.0} {
		bOrigin := yokeCenter.add(azRight.mul(side * twinOffset))
		// Armored barrel shroud breech.
		shroudEnd := bOrigin.add(barrelDir.mul(barrelLen * 0.26))
		mats.dome.addOrientedBox(
			bOrigin.lerp(shroudEnd, 0.5),
			azRight, barrelUp, barrelDir,
			barrelBaseR*1.55, barrelBaseR*1.65, barrelLen*0.14,
		)
		// Fluted accelerator barrel.
		tubeEnd := bOrigin.add(barrelDir.mul(barrelLen))
		mats.gunmetal.addFlutedBarrel(shroudEnd, tubeEnd, barrelBaseR, barrelTipR, 10, 0.12)

		// Twin side rail stabilizers along each barrel.
		for _, rSide := range []float64{-1.0, 1.0} {
			rA := shroudEnd.add(barrelUp.mul(rSide * barrelBaseR * 1.18))
			rB := tubeEnd.sub(barrelDir.mul(barrelLen * 0.06)).add(barrelUp.mul(rSide * barrelTipR * 1.25))
			mats.steel.addCylinder(rA, rB, barrelTipR*0.22, barrelTipR*0.18, 6, true)
		}

		// Accelerator ring collars & glowing cyan emitter rings.
		for c := 0; c < cfg.coils; c++ {
			t := 0.10 + 0.78*float64(c)/float64(math.Max(1, float64(cfg.coils-1)))
			cPos := shroudEnd.lerp(tubeEnd, t)
			locR := barrelBaseR*(1.0-t) + barrelTipR*t
			mats.copper.addCylinder(
				cPos.sub(barrelDir.mul(barrelLen*0.018)),
				cPos.add(barrelDir.mul(barrelLen*0.018)),
				locR*1.36, locR*1.36, 14, true,
			)
			mats.emissive.addTorusRing(cPos, barrelDir, locR*1.38, locR*0.16, 18, 6)
		}

		// Flared magnetic muzzle nozzle & glowing bore.
		muzStart := tubeEnd.sub(barrelDir.mul(barrelLen * 0.05))
		muzEnd := tubeEnd.add(barrelDir.mul(barrelLen * 0.06))
		mats.gunmetal.addCylinder(muzStart, muzEnd, barrelTipR*1.12, barrelTipR*1.48, 14, true)
		mats.emissive.addTorusRing(muzEnd, barrelDir, barrelTipR*1.38, barrelTipR*0.18, 16, 6)
		mats.emissive.addCylinder(tubeEnd, muzEnd.sub(barrelDir.mul(barrelLen*0.008)), barrelTipR*0.72, barrelTipR*0.85, 12, true)
	}

	// 5. Radiator wing panels extending laterally from rear turret bustle.
	wingSpan := cfg.width * 0.34
	wingChord := turretL * 0.42
	for _, side := range []float64{-1.0, 1.0} {
		wingRoot := bustlePos.add(azRight.mul(side * turretW * 0.44)).add(up.mul(turretH * 0.14))
		wingOut := azRight.mul(side * 0.90).add(up.mul(0.35)).sub(azFwd.mul(0.25)).norm()
		wingNorm := azFwd.cross(wingOut).norm()
		wingFwd := wingOut.cross(wingNorm).norm()

		// Main radiator boom spar.
		wingTip := wingRoot.add(wingOut.mul(wingSpan))
		mats.gunmetal.addCylinder(wingRoot, wingTip, turretH*0.075, turretH*0.045, 8, true)
		// Secondary parallel spar.
		spar2A := wingRoot.sub(wingFwd.mul(wingChord * 0.55))
		spar2B := wingTip.sub(wingFwd.mul(wingChord * 0.35))
		mats.steel.addCylinder(spar2A, spar2B, turretH*0.045, turretH*0.032, 6, true)

		// Slatted copper thermal radiator panels along wing span.
		slats := 5
		for s := 0; s < slats; s++ {
			st := 0.14 + 0.78*float64(s)/float64(slats-1)
			slatC := wingRoot.lerp(wingTip, st).sub(wingFwd.mul(wingChord * 0.28 * (1.0 - 0.3*st)))
			slatW := wingSpan * 0.14
			slatL := wingChord * (0.48 - 0.12*st)
			mats.copper.addOrientedBox(slatC, wingOut, wingNorm, wingFwd, slatW*0.5, turretH*0.022, slatL*0.5)
		}
	}

	// 6. Dorsal phased-array targeting pod & radar dish.
	podPos := capCenter.add(azRight.mul(turretW * 0.24)).add(up.mul(turretH * 0.24))
	mats.gunmetal.addOrientedBox(podPos, azRight, up, azFwd, turretW*0.13, turretH*0.13, turretL*0.16)
	// Glowing cyan lidar targeting lens.
	lensCenter := podPos.add(azFwd.mul(turretL * 0.17))
	mats.emissive.addCylinder(lensCenter.sub(azFwd.mul(0.06)), lensCenter.add(azFwd.mul(0.06)), turretH*0.075, turretH*0.075, 12, true)
	// Radar mast & parabolic dish on opposite side of cupola.
	dishMastBase := capCenter.sub(azRight.mul(turretW * 0.22)).add(up.mul(turretH * 0.16))
	dishMastTop := dishMastBase.add(up.mul(turretH * 0.42 * (0.95 + 0.1*rng.float64())))
	mats.steel.addCylinder(dishMastBase, dishMastTop, turretW*0.032, turretW*0.024, 8, true)
	dishDir := azFwd.mul(0.86).add(up.mul(0.51)).norm()
	mats.dome.addCylinder(dishMastTop.sub(dishDir.mul(0.08)), dishMastTop.add(dishDir.mul(0.14)), turretW*0.06, turretW*0.24, 14, true)
	mats.copper.addCylinder(dishMastTop, dishMastTop.add(dishDir.mul(0.32)), turretW*0.018, turretW*0.01, 6, true)
}

// ============================================================================
// Style 3: Ground Siege Plasma Mortar Cannon
// ============================================================================

func micnBuildSiege(cfg micnNormalizedOpts, rng *micnRNG, mats *micnMaterials) {
	halfW := cfg.width * 0.5
	halfD := cfg.depth * 0.5
	hScale := cfg.height / 8.8
	azRad := cfg.azimuth * math.Pi / 180.0
	elRad := cfg.elevation * math.Pi / 180.0

	azFwd := micnVec3{math.Sin(azRad), 0, math.Cos(azRad)}
	azRight := micnVec3{math.Cos(azRad), 0, -math.Sin(azRad)}
	up := micnVec3{0, 1, 0}

	// 1. Anchored ground siege chassis with twin tracked/outrigger pods.
	chassisY := 0.85 * hScale
	chassisH := 0.92 * hScale
	chassisW := halfW * 0.72
	chassisL := halfD * 0.62
	mats.gunmetal.addBox(micnVec3{0, chassisY + chassisH*0.5, 0}, chassisW, chassisH*0.5, chassisL)
	mats.dome.addBox(micnVec3{0, chassisY + chassisH*0.95, 0}, chassisW*0.86, chassisH*0.18, chassisL*0.88)

	// Twin side heavy track pods with road wheels & tread plates.
	trackY := 0.58 * hScale
	trackW := halfW * 0.22
	trackL := halfD * 0.76
	for _, side := range []float64{-1.0, 1.0} {
		tx := side * (chassisW + trackW*0.72)
		mats.concrete.addBox(micnVec3{tx, trackY, 0}, trackW, trackY*0.82, trackL)
		mats.dome.addBox(micnVec3{tx, trackY*1.65 + 0.14*hScale, 0}, trackW*1.08, 0.18*hScale, trackL*0.96)
		// Hazard front/rear track bumpers.
		mats.hazard.addBox(micnVec3{tx, trackY * 1.15, trackL + 0.08}, trackW*0.86, 0.22*hScale, 0.10)
		mats.hazard.addBox(micnVec3{tx, trackY * 1.15, -trackL - 0.08}, trackW*0.86, 0.22*hScale, 0.10)

		// 5 road wheels per side.
		for w := 0; w < 5; w++ {
			wz := -trackL*0.74 + float64(w)*trackL*1.48/4.0
			wCenter := micnVec3{tx, trackY * 0.62, wz}
			mats.steel.addCylinder(
				wCenter.sub(micnVec3{trackW * 1.05, 0, 0}),
				wCenter.add(micnVec3{trackW * 1.05, 0, 0}),
				trackY*0.56, trackY*0.56, 12, true,
			)
		}
	}

	// 2. Four splayed hydraulic braced recoil spades anchored into Y=0.
	spadeCoords := [][2]float64{
		{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
	}
	for _, sc := range spadeCoords {
		sx, sz := sc[0], sc[1]
		anchorIn := micnVec3{sx * (chassisW + trackW*0.8), chassisY + chassisH*0.55, sz * chassisL * 0.85}
		padPos := micnVec3{sx * halfW * 0.96, 0.16 * hScale, sz * halfD * 0.96}
		legDir := padPos.sub(anchorIn).norm()
		// Heavy angled outrigger boom.
		mats.gunmetal.addCylinder(anchorIn, padPos.add(up.mul(0.24*hScale)), 0.24*hScale, 0.18*hScale, 8, true)
		// Hydraulic brace piston parallel to boom.
		pistA := anchorIn.sub(up.mul(0.32 * hScale))
		pistB := padPos.add(up.mul(0.36 * hScale)).sub(legDir.mul(0.35))
		mats.steel.addCylinder(pistA, pistB, 0.10*hScale, 0.08*hScale, 8, true)
		mats.copper.addCylinder(pistA.lerp(pistB, 0.15), pistA.lerp(pistB, 0.55), 0.13*hScale, 0.13*hScale, 8, true)
		// Ground anchor spade plate + recoil cleats.
		spadeDir := micnVec3{sx, 0, sz}.norm()
		spadeTang := up.cross(spadeDir).norm()
		mats.steel.addOrientedBox(padPos, spadeTang, up, spadeDir, 0.62*hScale, 0.16*hScale, 0.72*hScale)
		mats.hazard.addOrientedBox(padPos.add(up.mul(0.18*hScale)), spadeTang, up, spadeDir, 0.56*hScale, 0.05*hScale, 0.62*hScale)
	}

	// 3. Turntable ring & heavy articulated trunnion cradle cheeks.
	deckY := chassisY + chassisH*1.12
	ringR := math.Min(chassisW, chassisL) * 0.82
	mats.gunmetal.addCylinder(micnVec3{0, deckY, 0}, micnVec3{0, deckY + 0.42*hScale, 0}, ringR*1.04, ringR*0.96, 20, true)

	cradleBaseY := deckY + 0.42*hScale
	cheekH := 2.05 * hScale
	pivot := micnVec3{0, cradleBaseY + cheekH*0.86, 0}.add(azFwd.mul(ringR * 0.12))
	cheekOffset := ringR * 0.58

	for _, side := range []float64{-1.0, 1.0} {
		cheekPos := micnVec3{0, cradleBaseY + cheekH*0.48, 0}.add(azRight.mul(side * cheekOffset))
		mats.dome.addOrientedBox(cheekPos, azRight, up, azFwd, ringR*0.14, cheekH*0.52, ringR*0.56)
		// Trunnion bearing cap.
		capPos := pivot.add(azRight.mul(side * cheekOffset * 1.12))
		mats.steel.addCylinder(
			capPos.sub(azRight.mul(side*ringR*0.16)),
			capPos.add(azRight.mul(side*ringR*0.16)),
			cheekH*0.20, cheekH*0.20, 12, true,
		)
	}

	// 4. Elevated recoil sled, bulbous fusion chamber & siege plasma mortar barrel.
	barrelDir := azFwd.mul(math.Cos(elRad)).add(up.mul(math.Sin(elRad))).norm()
	barrelUp := azRight.cross(barrelDir).norm()
	barrelLen := math.Max(cfg.height*0.66, halfD*0.98)
	boreR := ringR * 0.36

	// Heavy recoil sled under barrel.
	sledCenter := pivot.add(barrelDir.mul(barrelLen * 0.18)).sub(barrelUp.mul(boreR * 1.15))
	mats.gunmetal.addOrientedBox(sledCenter, azRight, barrelUp, barrelDir, boreR*1.18, boreR*0.36, barrelLen*0.34)

	// Dual oversized hydraulic elevation cylinders from cradle base to recoil sled.
	for _, side := range []float64{-1.0, 1.0} {
		eBot := micnVec3{0, cradleBaseY + 0.25*hScale, 0}.add(azFwd.mul(ringR * 0.52)).add(azRight.mul(side * cheekOffset * 0.62))
		eTop := pivot.add(barrelDir.mul(barrelLen * 0.36)).sub(barrelUp.mul(boreR * 1.18)).add(azRight.mul(side * cheekOffset * 0.62))
		mats.steel.addCylinder(eBot, eTop, boreR*0.20, boreR*0.16, 10, true)
		mats.copper.addCylinder(eBot.lerp(eTop, 0.08), eBot.lerp(eTop, 0.52), boreR*0.27, boreR*0.27, 10, true)
	}

	// Bulbous fusion reactor chamber behind barrel throat.
	chamberCenter := pivot.sub(barrelDir.mul(boreR * 1.45))
	chamberR := boreR * 1.52
	mats.dome.addSphericalDome(chamberCenter, chamberR, 0.95, 18, 10, -1.0, 1.0)
	// Containment bands & copper plasma coils wrapping fusion chamber.
	mats.gunmetal.addTorusRing(chamberCenter, barrelDir, chamberR*1.02, chamberR*0.12, 20, 8)
	mats.copper.addTorusRing(chamberCenter.sub(barrelDir.mul(chamberR*0.42)), barrelDir, chamberR*0.92, chamberR*0.11, 18, 8)
	mats.copper.addTorusRing(chamberCenter.add(barrelDir.mul(chamberR*0.42)), barrelDir, chamberR*0.92, chamberR*0.11, 18, 8)
	// Glowing plasma viewport rings around fusion core.
	mats.emissive.addTorusRing(chamberCenter, azRight, chamberR*0.98, chamberR*0.09, 20, 8)
	mats.emissive.addTorusRing(chamberCenter, barrelUp, chamberR*0.98, chamberR*0.09, 20, 8)

	// Siege plasma mortar barrel tube (thick-walled high-caliber bore).
	tubeStart := pivot.add(barrelDir.mul(boreR * 0.15))
	tubeEnd := pivot.add(barrelDir.mul(barrelLen))
	mats.gunmetal.addFlutedBarrel(tubeStart, tubeEnd, boreR*1.05, boreR*0.86, 10, 0.10)

	// Reinforcing barrel hoops & glowing plasma emitter rings.
	for c := 0; c < cfg.coils; c++ {
		t := 0.14 + 0.70*float64(c)/float64(math.Max(1, float64(cfg.coils-1)))
		pos := tubeStart.lerp(tubeEnd, t)
		locR := boreR*1.05*(1.0-t) + boreR*0.86*t
		mats.steel.addCylinder(
			pos.sub(barrelDir.mul(barrelLen*0.025)),
			pos.add(barrelDir.mul(barrelLen*0.025)),
			locR*1.28, locR*1.28, 14, true,
		)
		mats.emissive.addTorusRing(pos, barrelDir, locR*1.30, locR*0.15, 18, 8)
	}

	// Heavy siege muzzle brake baffles & glowing inner plasma throat.
	muzA := tubeEnd.sub(barrelDir.mul(barrelLen * 0.12))
	muzB := tubeEnd.add(barrelDir.mul(barrelLen * 0.08))
	mats.gunmetal.addCylinder(muzA, muzB, boreR*0.98, boreR*1.22, 14, true)
	mats.emissive.addTorusRing(muzB, barrelDir, boreR*1.12, boreR*0.18, 18, 8)
	mats.emissive.addCylinder(
		tubeEnd.sub(barrelDir.mul(barrelLen*0.04)),
		muzB.sub(barrelDir.mul(barrelLen*0.015)),
		boreR*0.64, boreR*0.74, 14, true,
	)
	for _, side := range []float64{-1.0, 1.0} {
		baffleC := tubeEnd.add(azRight.mul(side * boreR * 1.28))
		mats.steel.addOrientedBox(baffleC, azRight, barrelUp, barrelDir, boreR*0.24, boreR*0.72, barrelLen*0.10)
	}

	// 5. Rear capacitor generator pack & power conduits feeding fusion chamber.
	packPos := micnVec3{0, cradleBaseY + 0.65*hScale, 0}.sub(azFwd.mul(ringR * 0.88))
	mats.gunmetal.addOrientedBox(packPos, azRight, up, azFwd, ringR*0.48, 0.58*hScale, ringR*0.32)
	mats.copper.addOrientedBox(packPos.add(up.mul(0.60*hScale)), azRight, up, azFwd, ringR*0.38, 0.12*hScale, ringR*0.22)
	for _, side := range []float64{-1.0, 1.0} {
		c0 := packPos.add(azRight.mul(side * ringR * 0.34)).add(up.mul(0.42 * hScale))
		c1 := c0.add(up.mul(0.65 * hScale * (0.95 + 0.1*rng.float64())))
		c2 := chamberCenter.add(azRight.mul(side * chamberR * 0.85))
		mats.gunmetal.addPipePolyline([]micnVec3{c0, c1, c2}, boreR*0.16, 8)
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type micnVec3 struct {
	x, y, z float64
}

func (v micnVec3) add(o micnVec3) micnVec3 { return micnVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v micnVec3) sub(o micnVec3) micnVec3 { return micnVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v micnVec3) mul(s float64) micnVec3  { return micnVec3{v.x * s, v.y * s, v.z * s} }
func (v micnVec3) dot(o micnVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v micnVec3) cross(o micnVec3) micnVec3 {
	return micnVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v micnVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v micnVec3) norm() micnVec3 {
	l := v.len()
	if l < 1e-12 {
		return micnVec3{0, 1, 0}
	}
	return micnVec3{v.x / l, v.y / l, v.z / l}
}
func (v micnVec3) lerp(o micnVec3, t float64) micnVec3 {
	return micnVec3{
		v.x + (o.x-v.x)*t,
		v.y + (o.y-v.y)*t,
		v.z + (o.z-v.z)*t,
	}
}

type micnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *micnSubmesh) addTri(a, b, c micnVec3, uvScale float64) {
	ab := b.sub(a)
	ac := c.sub(a)
	n := ab.cross(ac)
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	nf := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}

	ref := micnVec3{0, 1, 0}
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = micnVec3{1, 0, 0}
	}
	uAxis := ref.cross(n).norm()
	vAxis := n.cross(uAxis).norm()

	base := uint32(len(m.positions))
	for _, p := range []micnVec3{a, b, c} {
		m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
		m.normals = append(m.normals, nf)
		m.uvs = append(m.uvs, math3d.Vec2{
			X: float32(p.dot(uAxis) * uvScale),
			Y: float32(p.dot(vAxis) * uvScale),
		})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *micnSubmesh) addQuad(a, b, c, d micnVec3, uvScale float64) {
	m.addTri(a, b, c, uvScale)
	m.addTri(a, c, d, uvScale)
}

func (m *micnSubmesh) addBox(center micnVec3, hx, hy, hz float64) {
	m.addOrientedBox(center, micnVec3{1, 0, 0}, micnVec3{0, 1, 0}, micnVec3{0, 0, 1}, hx, hy, hz)
}

func (m *micnSubmesh) addOrientedBox(center, u, v, w micnVec3, hu, hv, hw float64) {
	u = u.norm()
	v = v.norm()
	w = u.cross(v).norm()
	v = w.cross(u).norm()

	du := u.mul(hu)
	dv := v.mul(hv)
	dw := w.mul(hw)

	p000 := center.sub(du).sub(dv).sub(dw)
	p100 := center.add(du).sub(dv).sub(dw)
	p110 := center.add(du).add(dv).sub(dw)
	p010 := center.sub(du).add(dv).sub(dw)
	p001 := center.sub(du).sub(dv).add(dw)
	p101 := center.add(du).sub(dv).add(dw)
	p111 := center.add(du).add(dv).add(dw)
	p011 := center.sub(du).add(dv).add(dw)

	// +w front
	m.addQuad(p001, p101, p111, p011, 0.5)
	// -w back
	m.addQuad(p100, p000, p010, p110, 0.5)
	// +u right
	m.addQuad(p101, p100, p110, p111, 0.5)
	// -u left
	m.addQuad(p000, p001, p011, p010, 0.5)
	// +v top
	m.addQuad(p011, p111, p110, p010, 0.5)
	// -v bottom
	m.addQuad(p000, p100, p101, p001, 0.5)
}

func (m *micnSubmesh) addPrism(baseCenter micnVec3, rBottom, rTop, height float64, sides int, angleOffset float64) {
	if sides < 3 || height <= 0 {
		return
	}
	topCenter := baseCenter.add(micnVec3{0, height, 0})
	botRing := make([]micnVec3, sides)
	topRing := make([]micnVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botRing[i] = baseCenter.add(micnVec3{ca * rBottom, 0, sa * rBottom})
		topRing[i] = topCenter.add(micnVec3{ca * rTop, 0, sa * rTop})
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Outward winding for Y-up prism (counter-clockwise from outside).
		m.addQuad(botRing[j], botRing[i], topRing[i], topRing[j], 0.35)
		// Bottom cap (-Y outward).
		m.addTri(baseCenter, botRing[i], botRing[j], 0.35)
		// Top cap (+Y outward).
		m.addTri(topCenter, topRing[j], topRing[i], 0.35)
	}
}

func (m *micnSubmesh) addCylinder(a, b micnVec3, rA, rB float64, sides int, capped bool) {
	axis := b.sub(a)
	if axis.len() < 1e-8 || sides < 3 {
		return
	}
	dir := axis.norm()
	ref := micnVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = micnVec3{1, 0, 0}
	}
	uVec := ref.cross(dir).norm()
	vVec := dir.cross(uVec).norm()

	ringA := make([]micnVec3, sides)
	ringB := make([]micnVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		rad := uVec.mul(math.Cos(ang)).add(vVec.mul(math.Sin(ang)))
		ringA[i] = a.add(rad.mul(rA))
		ringB[i] = b.add(rad.mul(rB))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addQuad(ringA[i], ringA[j], ringB[j], ringB[i], 0.5)
		if capped {
			m.addTri(a, ringA[j], ringA[i], 0.5)
			m.addTri(b, ringB[i], ringB[j], 0.5)
		}
	}
}

func (m *micnSubmesh) addFlutedBarrel(a, b micnVec3, rA, rB float64, flutes int, depthFrac float64) {
	axis := b.sub(a)
	if axis.len() < 1e-8 || flutes < 3 {
		return
	}
	dir := axis.norm()
	ref := micnVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = micnVec3{1, 0, 0}
	}
	uVec := ref.cross(dir).norm()
	vVec := dir.cross(uVec).norm()

	pts := flutes * 2
	ringA := make([]micnVec3, pts)
	ringB := make([]micnVec3, pts)
	for i := 0; i < pts; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(pts)
		scale := 1.0
		if i%2 == 1 {
			scale = 1.0 - depthFrac
		}
		rad := uVec.mul(math.Cos(ang)).add(vVec.mul(math.Sin(ang)))
		ringA[i] = a.add(rad.mul(rA * scale))
		ringB[i] = b.add(rad.mul(rB * scale))
	}
	for i := 0; i < pts; i++ {
		j := (i + 1) % pts
		m.addQuad(ringA[i], ringA[j], ringB[j], ringB[i], 0.6)
		m.addTri(a, ringA[j], ringA[i], 0.6)
		m.addTri(b, ringB[i], ringB[j], 0.6)
	}
}

func (m *micnSubmesh) addSphericalDome(center micnVec3, radius, vertScale float64, lonSegs, latSegs int, minSinLat, maxSinLat float64) {
	if lonSegs < 4 || latSegs < 2 {
		return
	}
	latMin := math.Asin(micnClamp(minSinLat, -0.999, 0.999))
	latMax := math.Asin(micnClamp(maxSinLat, -0.999, 0.999))
	if latMax <= latMin {
		return
	}

	ringPt := func(latIdx, lonIdx int) micnVec3 {
		tLat := float64(latIdx) / float64(latSegs)
		lat := latMin + (latMax-latMin)*tLat
		lon := 2.0 * math.Pi * float64(lonIdx%lonSegs) / float64(lonSegs)
		cl := math.Cos(lat)
		sl := math.Sin(lat)
		return center.add(micnVec3{
			math.Cos(lon) * cl * radius,
			sl * radius * vertScale,
			math.Sin(lon) * cl * radius,
		})
	}

	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			p00 := ringPt(lat, lon)
			p10 := ringPt(lat, lon+1)
			p11 := ringPt(lat+1, lon+1)
			p01 := ringPt(lat+1, lon)
			// Outward winding for Y-up sphere.
			m.addQuad(p10, p00, p01, p11, 0.4)
		}
	}

	// Cap bottom rim if open.
	if minSinLat > -0.98 {
		botCenter := center.add(micnVec3{0, math.Sin(latMin) * radius * vertScale, 0})
		for lon := 0; lon < lonSegs; lon++ {
			m.addTri(botCenter, ringPt(0, lon), ringPt(0, lon+1), 0.4)
		}
	}
	// Cap top apex if closed near pole.
	if maxSinLat >= 0.98 {
		apex := center.add(micnVec3{0, radius * vertScale, 0})
		for lon := 0; lon < lonSegs; lon++ {
			m.addTri(apex, ringPt(latSegs, lon+1), ringPt(latSegs, lon), 0.4)
		}
	}
}

func (m *micnSubmesh) addTorusRing(center, normal micnVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	n := normal.norm()
	ref := micnVec3{0, 1, 0}
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = micnVec3{1, 0, 0}
	}
	uVec := ref.cross(n).norm()
	vVec := n.cross(uVec).norm()

	ring := func(i, j int) micnVec3 {
		theta := 2.0 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		phi := 2.0 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
		radDir := uVec.mul(math.Cos(theta)).add(vVec.mul(math.Sin(theta)))
		cPt := center.add(radDir.mul(majorR))
		return cPt.add(radDir.mul(math.Cos(phi) * minorR)).add(n.mul(math.Sin(phi) * minorR))
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			p00 := ring(i, j)
			p10 := ring(i+1, j)
			p11 := ring(i+1, j+1)
			p01 := ring(i, j+1)
			m.addQuad(p00, p10, p11, p01, 2.0)
		}
	}
}

func (m *micnSubmesh) addPipePolyline(pts []micnVec3, radius float64, sides int) {
	for i := 0; i+1 < len(pts); i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, sides, true)
	}
}

func micnGroundAll(subs []*micnSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		for _, s := range subs {
			for i := range s.positions {
				if s.positions[i].Y < 0 && s.positions[i].Y > -1e-5 {
					s.positions[i].Y = 0
				}
			}
		}
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
			if s.positions[i].Y < 0 && s.positions[i].Y > -1e-5 {
				s.positions[i].Y = 0
			}
		}
	}
}

func micnMakeMaterial(name string, rgb [3]float64, roughness, metallic float32) scenemodel.Material {
	return scenemodel.Material{
		Name: name,
		BaseColor: math3d.Vec4{
			X: float32(rgb[0]),
			Y: float32(rgb[1]),
			Z: float32(rgb[2]),
			W: 1.0,
		},
		Roughness: roughness,
		Metallic:  metallic,
	}
}

func micnMustHexRGBLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		micnSRGBToLinear(float64(r) / 255.0),
		micnSRGBToLinear(float64(g) / 255.0),
		micnSRGBToLinear(float64(b) / 255.0),
	}
}

func micnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func micnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func micnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func micnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*10000) / 10000
		}
	}
	return v
}

// micnRNG is a deterministic splitmix64 PRNG.
type micnRNG struct {
	state uint64
}

func micnNewRNG(seed int64) *micnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &micnRNG{state: s}
}

func (r *micnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *micnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func micnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-micn-*.tmp")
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
