package meshdr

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
	mdrlrDefaultStyle    = "core"
	mdrlrDefaultMaterial = ""
	mdrlrDefaultWidth    = 3.2
	mdrlrDefaultDepth    = 4.4
	mdrlrDefaultHeight   = 6.2
	mdrlrDefaultLit      = true
	mdrlrDefaultSeed     = int64(1)

	mdrlrMinWidth  = 1.2
	mdrlrMaxWidth  = 16.0
	mdrlrMinDepth  = 1.5
	mdrlrMaxDepth  = 20.0
	mdrlrMinHeight = 2.0
	mdrlrMaxHeight = 24.0
)

var MeshdrillrigCommand = &clikit.Command{
	Name:    "meshdrillrig",
	Summary: "Generate procedural mining and deep-core drill rig GLBs (core, quarry, asteroid)",
	Define:  mdrlrDefine,
}

type mdrlrOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mdrlrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrlrResult struct {
	clikit.Result
	mdrlrReport
}

func mdrlrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrlrDefaultStyle, "drill rig `style`: core, quarry, or asteroid")
	fs.StringVar(&material, "material", mdrlrDefaultMaterial, "material `preset`: industrial, weathered, military, or scifi (empty uses style default)")
	fs.Float64Var(&width, "width", mdrlrDefaultWidth, "overall rig footprint `width` in meters (1.2..16.0)")
	fs.Float64Var(&depth, "depth", mdrlrDefaultDepth, "overall rig chassis `depth` in meters (1.5..20.0)")
	fs.Float64Var(&height, "height", mdrlrDefaultHeight, "derrick mast `height` in meters (2.0..24.0)")
	fs.BoolVar(&lit, "lit", mdrlrDefaultLit, "enable glowing warning beacon, work lamps, and plasma/console emissives")
	fs.Int64Var(&seed, "seed", mdrlrDefaultSeed, "deterministic PRNG `seed` for structural and auger rotation variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh drillrig takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh drillrig needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "core", "quarry", "asteroid":
		default:
			return clikit.Usagef("-style must be core, quarry, or asteroid, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "", "industrial", "weathered", "military", "scifi":
		default:
			return clikit.Usagef("-material must be industrial, weathered, military, or scifi, got %q", material)
		}

		if !mdrlrIsFinite(width) || width < mdrlrMinWidth || width > mdrlrMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mdrlrMinWidth, mdrlrMaxWidth, width)
		}
		if !mdrlrIsFinite(depth) || depth < mdrlrMinDepth || depth > mdrlrMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mdrlrMinDepth, mdrlrMaxDepth, depth)
		}
		if !mdrlrIsFinite(height) || height < mdrlrMinHeight || height > mdrlrMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mdrlrMinHeight, mdrlrMaxHeight, height)
		}

		opts := mdrlrOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mdrlrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrlrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdrillrig"},
			mdrlrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mdrlrMaterials struct {
	body   *mdrlrSubmesh
	frame  *mdrlrSubmesh
	steel  *mdrlrSubmesh
	accent *mdrlrSubmesh
	rubber *mdrlrSubmesh
	beacon *mdrlrSubmesh
	energy *mdrlrSubmesh
}

func mdrlrResolveMaterialPreset(style, material string) string {
	m := strings.ToLower(strings.TrimSpace(material))
	if m != "" {
		return m
	}
	switch style {
	case "quarry":
		return "weathered"
	case "asteroid":
		return "scifi"
	default:
		return "industrial"
	}
}

func mdrlrBuild(opts mdrlrOptions) (*scenemodel.Built, mdrlrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdrlrDefaultStyle
	}
	switch style {
	case "core", "quarry", "asteroid":
	default:
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: unsupported style %q", opts.Style)
	}

	matPreset := mdrlrResolveMaterialPreset(style, opts.Material)
	switch matPreset {
	case "industrial", "weathered", "military", "scifi":
	default:
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: unsupported material preset %q", opts.Material)
	}

	if !mdrlrIsFinite(opts.Width) || opts.Width < mdrlrMinWidth || opts.Width > mdrlrMaxWidth {
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: width out of range: %v", opts.Width)
	}
	if !mdrlrIsFinite(opts.Depth) || opts.Depth < mdrlrMinDepth || opts.Depth > mdrlrMaxDepth {
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: depth out of range: %v", opts.Depth)
	}
	if !mdrlrIsFinite(opts.Height) || opts.Height < mdrlrMinHeight || opts.Height > mdrlrMaxHeight {
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: height out of range: %v", opts.Height)
	}

	mats := &mdrlrMaterials{
		body:   &mdrlrSubmesh{},
		frame:  &mdrlrSubmesh{},
		steel:  &mdrlrSubmesh{},
		accent: &mdrlrSubmesh{},
		rubber: &mdrlrSubmesh{},
		beacon: &mdrlrSubmesh{},
		energy: &mdrlrSubmesh{},
	}
	rng := mdrlrNewRNG(opts.Seed)

	switch style {
	case "core":
		mdrlrBuildCoreRig(opts, rng, mats)
	case "quarry":
		mdrlrBuildQuarryRig(opts, rng, mats)
	case "asteroid":
		mdrlrBuildAsteroidRig(opts, rng, mats)
	}

	mdrlrGroundAssembly(mats)

	matDefs := mdrlrMaterialDefs(matPreset, opts.Lit, mats)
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
	node := scene3d.NewNode("drillrig")
	if err := root.AddChild(node); err != nil {
		return nil, mdrlrReport{}, fmt.Errorf("gen mesh drillrig: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"drillrig": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "drillrig",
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

	rep := mdrlrReport{
		Style:     style,
		Material:  matPreset,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdrlrCleanVec3(bMin),
		BoundsMax: mdrlrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrlrWriteGLB(outPath string, opts mdrlrOptions) (mdrlrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdrlrReport{}, errors.New("gen mesh drillrig: output path is required")
	}
	built, rep, err := mdrlrBuild(opts)
	if err != nil {
		return mdrlrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrlrReport{}, fmt.Errorf("gen mesh drillrig: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrlrReport{}, fmt.Errorf("gen mesh drillrig: mkdir: %w", err)
	}
	if err := mdrlrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrlrReport{}, fmt.Errorf("gen mesh drillrig: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mdrlrMatDef struct {
	sub *mdrlrSubmesh
	mat scenemodel.Material
}

func mdrlrMaterialDefs(preset string, lit bool, mats *mdrlrMaterials) []mdrlrMatDef {
	// Default: industrial Caterpillar yellow & dark structural steel.
	bodyColor := math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.08, W: 1.0}
	bodyRough := float32(0.38)
	bodyMetal := float32(0.18)
	bodyClearcoat := float32(0.24)

	frameColor := math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0}
	frameRough := float32(0.46)
	frameMetal := float32(0.82)

	steelColor := math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.83, W: 1.0}
	steelRough := float32(0.22)
	steelMetal := float32(0.92)

	accentColor := math3d.Vec4{X: 0.86, Y: 0.24, Z: 0.08, W: 1.0}
	accentRough := float32(0.40)
	accentMetal := float32(0.16)

	rubberColor := math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0}
	rubberRough := float32(0.86)

	beaconBase := math3d.Vec4{X: 0.32, Y: 0.20, Z: 0.06, W: 1.0}
	beaconEmissive := math3d.Vec3{}
	energyBase := math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.16, W: 1.0}
	energyEmissive := math3d.Vec3{}

	if lit {
		beaconBase = math3d.Vec4{X: 1.0, Y: 0.66, Z: 0.08, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 3.2, Y: 1.75, Z: 0.18}
		energyBase = math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.62, W: 1.0}
		energyEmissive = math3d.Vec3{X: 0.24, Y: 1.45, Z: 0.95}
	}

	switch preset {
	case "weathered":
		bodyColor = math3d.Vec4{X: 0.76, Y: 0.44, Z: 0.14, W: 1.0}
		bodyRough = 0.64
		bodyMetal = 0.28
		bodyClearcoat = 0.05
		frameColor = math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.19, W: 1.0}
		frameRough = 0.68
		frameMetal = 0.72
		steelColor = math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.59, W: 1.0}
		steelRough = 0.36
		steelMetal = 0.84
		accentColor = math3d.Vec4{X: 0.88, Y: 0.66, Z: 0.12, W: 1.0}
		accentRough = 0.56
		if lit {
			beaconBase = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.10, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 3.0, Y: 1.60, Z: 0.20}
			energyBase = math3d.Vec4{X: 0.96, Y: 0.72, Z: 0.26, W: 1.0}
			energyEmissive = math3d.Vec3{X: 1.55, Y: 1.05, Z: 0.30}
		}
	case "military":
		bodyColor = math3d.Vec4{X: 0.27, Y: 0.32, Z: 0.22, W: 1.0}
		bodyRough = 0.62
		bodyMetal = 0.24
		bodyClearcoat = 0.04
		frameColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.15, W: 1.0}
		frameRough = 0.54
		frameMetal = 0.78
		steelColor = math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.52, W: 1.0}
		steelRough = 0.34
		steelMetal = 0.88
		accentColor = math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.24, W: 1.0}
		accentRough = 0.50
		if lit {
			beaconBase = math3d.Vec4{X: 1.0, Y: 0.28, Z: 0.10, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 3.1, Y: 0.65, Z: 0.18}
			energyBase = math3d.Vec4{X: 0.28, Y: 0.92, Z: 0.34, W: 1.0}
			energyEmissive = math3d.Vec3{X: 0.32, Y: 1.65, Z: 0.42}
		}
	case "scifi":
		bodyColor = math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.86, W: 1.0}
		bodyRough = 0.28
		bodyMetal = 0.38
		bodyClearcoat = 0.36
		frameColor = math3d.Vec4{X: 0.13, Y: 0.16, Z: 0.22, W: 1.0}
		frameRough = 0.34
		frameMetal = 0.88
		steelColor = math3d.Vec4{X: 0.70, Y: 0.76, Z: 0.84, W: 1.0}
		steelRough = 0.20
		steelMetal = 0.94
		accentColor = math3d.Vec4{X: 0.94, Y: 0.56, Z: 0.08, W: 1.0}
		accentRough = 0.32
		accentMetal = 0.26
		if lit {
			beaconBase = math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.14, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 3.2, Y: 1.95, Z: 0.28}
			energyBase = math3d.Vec4{X: 0.16, Y: 0.86, Z: 1.0, W: 1.0}
			energyEmissive = math3d.Vec3{X: 0.38, Y: 2.35, Z: 3.40}
		}
	}

	return []mdrlrMatDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:               "drillrig_body",
				BaseColor:          bodyColor,
				Roughness:          bodyRough,
				Metallic:           bodyMetal,
				Clearcoat:          bodyClearcoat,
				ClearcoatRoughness: 0.24,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "drillrig_frame",
				BaseColor: frameColor,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:        "drillrig_steel",
				DoubleSided: true,
				BaseColor:   steelColor,
				Roughness:   steelRough,
				Metallic:    steelMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "drillrig_accent",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "drillrig_rubber",
				BaseColor: rubberColor,
				Roughness: rubberRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "drillrig_beacon",
				BaseColor: beaconBase,
				Roughness: 0.16,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			},
		},
		{
			sub: mats.energy,
			mat: scenemodel.Material{
				Name:        "drillrig_energy",
				DoubleSided: true,
				BaseColor:   energyBase,
				Roughness:   0.18,
				Metallic:    0.12,
				Emissive:    energyEmissive,
			},
		},
	}
}

// ============================================================================
// Style 1: Portable Hydraulic Core-Sampling Drill Rig ("core")
// ============================================================================

func mdrlrBuildCoreRig(opts mdrlrOptions, rng *mdrlrRNG, mats *mdrlrMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	deckY := math.Max(0.42, math.Min(0.72, h*0.095))
	skidW := w * 0.54
	skidD := d * 0.72
	beamT := math.Max(0.08, math.Min(0.18, w*0.045))

	// Heavy steel sled/skid base with upturned front tow runners.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (skidW * 0.44)
		mdrlrAddBox(mats.frame, mdrlrV3(rx, deckY-beamT*1.1, 0), beamT*1.2, beamT*1.3, skidD*0.92)
		// Front and rear upturned skid shoes.
		mdrlrAddCylBetween(mats.frame,
			mdrlrV3(rx, deckY-beamT*1.1, skidD*0.46),
			mdrlrV3(rx, deckY-beamT*0.2, skidD*0.56),
			beamT*0.65, beamT*0.55, 8)
		mdrlrAddCylBetween(mats.frame,
			mdrlrV3(rx, deckY-beamT*1.1, -skidD*0.46),
			mdrlrV3(rx, deckY-beamT*0.2, -skidD*0.54),
			beamT*0.65, beamT*0.55, 8)
		// Rubber skid damper pads underneath.
		mdrlrAddBox(mats.rubber, mdrlrV3(rx, deckY-beamT*1.85, 0), beamT*1.25, beamT*0.28, skidD*0.82)
	}
	// Transverse crossbeams & deck plate.
	for i := 0; i < 4; i++ {
		tz := -skidD*0.40 + float64(i)*(skidD*0.80/3.0)
		mdrlrAddBox(mats.frame, mdrlrV3(0, deckY-beamT*0.55, tz), skidW, beamT*0.85, beamT*0.9)
	}
	mdrlrAddBox(mats.body, mdrlrV3(0, deckY, -skidD*0.04), skidW*1.04, beamT*0.55, skidD*0.88)
	// Front tow tongue & clevis ring.
	mdrlrAddCylBetween(mats.frame, mdrlrV3(-skidW*0.32, deckY-beamT*0.6, skidD*0.42), mdrlrV3(0, deckY-beamT*0.6, skidD*0.64), beamT*0.32, beamT*0.32, 8)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(skidW*0.32, deckY-beamT*0.6, skidD*0.42), mdrlrV3(0, deckY-beamT*0.6, skidD*0.64), beamT*0.32, beamT*0.32, 8)
	mdrlrAddTorus(mats.steel, mdrlrV3(0, deckY-beamT*0.6, skidD*0.68), mdrlrV3(0, 1, 0), beamT*0.55, beamT*0.18, 12, 6)

	// 4 hydraulic outrigger stabilizer jacks extending to full footprint.
	outriggerX := w * 0.48
	outriggerZ := d * 0.44
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdrlrAddOutriggerJack(mats,
				mdrlrV3(sx*skidW*0.46, deckY-beamT*0.2, sz*skidD*0.38),
				mdrlrV3(sx*outriggerX, 0, sz*outriggerZ),
				deckY+beamT*1.6,
				math.Max(0.06, w*0.028),
				false,
			)
		}
	}

	// Vertical open-lattice truss derrick mast at front-center.
	drillZ := skidD * 0.30
	mastW := math.Max(0.46, w*0.20)
	mastD := math.Max(0.40, d*0.12)
	mastBaseY := deckY + beamT*0.25
	mastTopY := h
	mastChordR := math.Max(0.026, mastW*0.055)
	bays := int(math.Max(5, math.Round((mastTopY-mastBaseY)/math.Max(0.55, mastW*1.05))))
	if bays > 14 {
		bays = 14
	}
	mdrlrAddTrussDerrick(mats, mdrlrV3(0, mastBaseY, drillZ-mastD*0.45), mastW, mastD, mastTopY-mastBaseY, bays, mastChordR, false)

	// Twin diagonal mast support struts anchored back to the skid deck.
	for _, sx := range []float64{-1, 1} {
		mdrlrAddCylBetween(mats.frame,
			mdrlrV3(sx*mastW*0.50, mastBaseY+(mastTopY-mastBaseY)*0.42, drillZ-mastD*0.90),
			mdrlrV3(sx*skidW*0.44, deckY+beamT*0.2, -skidD*0.18),
			mastChordR*1.15, mastChordR*1.15, 8)
		// Hydraulic mast-raise cylinder alongside strut.
		midA := mdrlrV3(sx*skidW*0.36, deckY+beamT*0.35, -skidD*0.02)
		midB := mdrlrV3(sx*mastW*0.46, mastBaseY+(mastTopY-mastBaseY)*0.26, drillZ-mastD*0.86)
		midM := mdrlrV3Lerp(midA, midB, 0.56)
		mdrlrAddCylBetween(mats.accent, midA, midM, mastChordR*1.5, mastChordR*1.5, 10)
		mdrlrAddCylBetween(mats.steel, midM, midB, mastChordR*0.85, mastChordR*0.85, 10)
	}

	// Crown block pulley sheave & hoist swivel at top of mast.
	mdrlrAddBox(mats.accent, mdrlrV3(0, mastTopY+mastChordR*1.4, drillZ-mastD*0.30), mastW*1.16, mastChordR*3.2, mastD*1.18)
	mdrlrAddTorus(mats.steel, mdrlrV3(0, mastTopY+mastChordR*4.5, drillZ-mastD*0.10), mdrlrV3(1, 0, 0), mastW*0.28, mastChordR*0.95, 16, 8)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(-mastW*0.34, mastTopY+mastChordR*4.5, drillZ-mastD*0.10), mdrlrV3(mastW*0.34, mastTopY+mastChordR*4.5, drillZ-mastD*0.10), mastChordR*0.7, mastChordR*0.7, 8)

	// Rotary head drive carriage sliding along the mast face.
	carriageFrac := 0.44 + (rng.Float64()-0.5)*0.14
	carriageY := mastBaseY + (mastTopY-mastBaseY)*carriageFrac
	kellyR := math.Max(0.045, mastW*0.105)
	mdrlrAddBox(mats.body, mdrlrV3(0, carriageY, drillZ+mastD*0.04), mastW*0.92, mastW*0.64, mastD*0.92)
	mdrlrAddBox(mats.frame, mdrlrV3(0, carriageY+mastW*0.36, drillZ-mastD*0.18), mastW*0.72, mastW*0.34, mastD*0.56)
	mdrlrAddCylBetween(mats.steel, mdrlrV3(0, carriageY-mastW*0.42, drillZ+mastD*0.14), mdrlrV3(0, carriageY+mastW*0.54, drillZ+mastD*0.14), kellyR*1.75, kellyR*1.75, 14)
	// Hoist cable from crown block down to rotary swivel.
	mdrlrAddCylBetween(mats.steel, mdrlrV3(0, mastTopY+mastChordR*3.0, drillZ+mastD*0.14), mdrlrV3(0, carriageY+mastW*0.54, drillZ+mastD*0.14), kellyR*0.24, kellyR*0.24, 6)

	// Rotating kelly pipe, helical core-sampling auger, and ground borehole collar.
	drillX := 0.0
	drillAxisZ := drillZ + mastD*0.14
	augerPhase := rng.Float64() * 2.0 * math.Pi
	// Upper smooth kelly shaft.
	mdrlrAddCylBetween(mats.steel, mdrlrV3(drillX, deckY*0.65, drillAxisZ), mdrlrV3(drillX, carriageY-mastW*0.35, drillAxisZ), kellyR, kellyR, 14)
	// Lower helical auger flight section descending into ground collar.
	augerTopY := math.Min(carriageY-mastW*0.45, deckY+mastW*1.65)
	if augerTopY < deckY+0.45 {
		augerTopY = deckY + 0.45
	}
	mdrlrAddHelicalAuger(mats.steel, mdrlrV3(drillX, 0.04, drillAxisZ), augerTopY-0.04, kellyR*0.88, kellyR*2.35, 5.5, augerPhase, 42)
	// Ground drill collar & casing clamp.
	mdrlrAddHollowRing(mats.frame, mdrlrV3(drillX, 0.09, drillAxisZ), mdrlrV3(0, 1, 0), kellyR*3.4, kellyR*2.45, 0.18, 18)
	mdrlrAddHollowRing(mats.accent, mdrlrV3(drillX, 0.21, drillAxisZ), mdrlrV3(0, 1, 0), kellyR*3.1, kellyR*2.50, 0.08, 18)

	// Diesel hydraulic power pack mounted on rear deck.
	packW := skidW * 0.78
	packH := math.Max(0.72, math.Min(1.35, h*0.18))
	packD := skidD * 0.42
	packZ := -skidD * 0.22
	packCenterY := deckY + beamT*0.25 + packH*0.5
	mdrlrAddBox(mats.body, mdrlrV3(0, packCenterY, packZ), packW, packH, packD)
	mdrlrAddBox(mats.frame, mdrlrV3(0, packCenterY+packH*0.5+0.04, packZ), packW*0.96, 0.08, packD*0.96)
	// Radiator louver slats on rear face.
	for i := 0; i < 5; i++ {
		ly := packCenterY - packH*0.28 + float64(i)*(packH*0.56/4.0)
		mdrlrAddBox(mats.frame, mdrlrV3(0, ly, packZ-packD*0.51), packW*0.64, packH*0.055, 0.04)
	}
	// Vertical diesel exhaust muffler stack with rain flap.
	exX := -packW * 0.34
	exZ := packZ - packD*0.24
	exBaseY := packCenterY + packH*0.5
	exTopY := exBaseY + packH*0.88
	mdrlrAddCylBetween(mats.steel, mdrlrV3(exX, exBaseY, exZ), mdrlrV3(exX, exTopY, exZ), 0.055, 0.055, 10)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(exX, exBaseY+packH*0.18, exZ), mdrlrV3(exX, exBaseY+packH*0.60, exZ), 0.105, 0.105, 12)
	mdrlrAddCylBetween(mats.steel, mdrlrV3(exX, exTopY, exZ), mdrlrV3(exX-0.08, exTopY+0.12, exZ-0.06), 0.055, 0.048, 8)
	// Cylindrical hydraulic fluid reservoir & diesel fuel tank on sides.
	mdrlrAddCylBetween(mats.accent, mdrlrV3(packW*0.36, deckY+beamT*0.5+packH*0.28, packZ-packD*0.36), mdrlrV3(packW*0.36, deckY+beamT*0.5+packH*0.28, packZ+packD*0.36), packH*0.22, packH*0.22, 12)
	// Hydraulic feed hoses looping from power pack to mast carriage.
	for i, hx := range []float64{-0.09, 0.09} {
		p0 := mdrlrV3(hx, packCenterY+packH*0.2, packZ+packD*0.5)
		p1 := mdrlrV3(hx*1.4, packCenterY+packH*0.65+float64(i)*0.08, (packZ+drillZ)*0.5)
		p2 := mdrlrV3(hx, carriageY, drillZ-mastD*0.2)
		mdrlrAddCurvedHose(mats.rubber, p0, p1, p2, 0.026, 12)
	}

	// Spare core-sample drill rod rack along the port side.
	rackX := -skidW * 0.56
	for _, rz := range []float64{-skidD * 0.32, skidD * 0.04} {
		mdrlrAddBox(mats.frame, mdrlrV3(rackX, deckY+0.26, rz), 0.22, 0.44, 0.06)
	}
	for i := 0; i < 3; i++ {
		ry := deckY + 0.14 + float64(i)*0.11
		mdrlrAddCylBetween(mats.steel, mdrlrV3(rackX, ry, -skidD*0.42), mdrlrV3(rackX, ry, skidD*0.18), 0.036, 0.036, 8)
	}

	// Operator control lever stand & warning beacon on starboard side.
	ctrlX := skidW * 0.56
	ctrlZ := skidD * 0.10
	mdrlrAddOperatorStand(mats, mdrlrV3(ctrlX, deckY+beamT*0.25, ctrlZ), 0.72, 0.52, 1.08, false)
	// Masthead warning beacon + work lamp.
	mdrlrAddBeaconAssembly(mats, mdrlrV3(mastW*0.38, mastTopY+mastChordR*3.1, drillZ-mastD*0.22), math.Max(0.09, mastW*0.18))
	mdrlrAddWorkLamp(mats, mdrlrV3(-mastW*0.42, mastBaseY+(mastTopY-mastBaseY)*0.72, drillZ+mastD*0.10), mdrlrV3(0, -0.35, 1), math.Max(0.08, mastW*0.16))
}

// ============================================================================
// Style 2: Heavy Industrial Quarry Borehole Tower ("quarry")
// ============================================================================

func mdrlrBuildQuarryRig(opts mdrlrOptions, rng *mdrlrRNG, mats *mdrlrMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	trackH := math.Max(0.56, math.Min(1.05, h*0.13))
	trackW := math.Max(0.42, w*0.20)
	trackL := d * 0.78
	trackSpan := w * 0.36
	deckY := trackH + math.Max(0.16, h*0.03)
	chassisW := w * 0.74
	chassisD := d * 0.74

	// Twin caterpillar crawler tracks.
	for _, sx := range []float64{-1, 1} {
		tx := sx * trackSpan
		mdrlrAddCrawlerTrack(mats, mdrlrV3(tx, 0, -d*0.04), trackW, trackH, trackL)
	}

	// Heavy undercarriage bridge & main deck platform.
	mdrlrAddBox(mats.frame, mdrlrV3(0, trackH*0.64, -d*0.04), trackSpan*1.9, trackH*0.36, trackL*0.58)
	mdrlrAddBox(mats.frame, mdrlrV3(0, deckY, -d*0.04), chassisW, trackH*0.28, chassisD)
	// Side service catwalk grate & hazard handrail on port side.
	walkX := -chassisW*0.5 - trackW*0.26
	mdrlrAddBox(mats.frame, mdrlrV3(walkX, deckY+0.02, -d*0.08), trackW*0.55, 0.06, chassisD*0.72)
	for _, rz := range []float64{-chassisD * 0.42, -chassisD * 0.08, chassisD * 0.24} {
		mdrlrAddCylBetween(mats.accent, mdrlrV3(walkX-trackW*0.22, deckY+0.05, rz), mdrlrV3(walkX-trackW*0.22, deckY+0.92, rz), 0.024, 0.024, 6)
	}
	mdrlrAddCylBetween(mats.accent, mdrlrV3(walkX-trackW*0.22, deckY+0.92, -chassisD*0.42), mdrlrV3(walkX-trackW*0.22, deckY+0.92, chassisD*0.24), 0.026, 0.026, 6)
	mdrlrAddCylBetween(mats.accent, mdrlrV3(walkX-trackW*0.22, deckY+0.52, -chassisD*0.42), mdrlrV3(walkX-trackW*0.22, deckY+0.52, chassisD*0.24), 0.022, 0.022, 6)

	// 4 heavy-duty hydraulic outrigger stabilizer jacks with wide blast pads.
	outriggerX := w * 0.49
	outriggerZ := d * 0.46
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdrlrAddOutriggerJack(mats,
				mdrlrV3(sx*chassisW*0.48, deckY, sz*chassisD*0.42),
				mdrlrV3(sx*outriggerX, 0, sz*outriggerZ),
				deckY+trackH*0.85,
				math.Max(0.08, w*0.032),
				true,
			)
		}
	}

	// Tall heavy industrial borehole truss tower at front of chassis.
	drillZ := chassisD * 0.40
	mastW := math.Max(0.64, w*0.26)
	mastD := math.Max(0.54, d*0.15)
	mastBaseY := deckY + trackH*0.14
	mastTopY := h
	mastChordR := math.Max(0.034, mastW*0.058)
	bays := int(math.Max(6, math.Round((mastTopY-mastBaseY)/math.Max(0.65, mastW*0.95))))
	if bays > 16 {
		bays = 16
	}
	mdrlrAddTrussDerrick(mats, mdrlrV3(0, mastBaseY, drillZ-mastD*0.35), mastW, mastD, mastTopY-mastBaseY, bays, mastChordR, true)

	// Twin hydraulic feed cylinders flanking the derrick tower.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (mastW*0.56 + mastChordR*1.4)
		fz := drillZ - mastD*0.08
		feedTop := mastBaseY + (mastTopY-mastBaseY)*0.78
		mdrlrAddCylBetween(mats.accent, mdrlrV3(fx, mastBaseY, fz), mdrlrV3(fx, mastBaseY+(feedTop-mastBaseY)*0.62, fz), mastChordR*1.55, mastChordR*1.55, 10)
		mdrlrAddCylBetween(mats.steel, mdrlrV3(fx, mastBaseY+(feedTop-mastBaseY)*0.62, fz), mdrlrV3(fx, feedTop, fz), mastChordR*0.92, mastChordR*0.92, 10)
	}

	// Rear diagonal A-frame buttresses anchoring tower to deck.
	for _, sx := range []float64{-1, 1} {
		mdrlrAddCylBetween(mats.frame,
			mdrlrV3(sx*mastW*0.50, mastBaseY+(mastTopY-mastBaseY)*0.48, drillZ-mastD*0.85),
			mdrlrV3(sx*chassisW*0.42, deckY+0.12, -chassisD*0.06),
			mastChordR*1.35, mastChordR*1.35, 8)
	}

	// Mid-mast rotary drill rod carousel (pipe changer) on starboard side of tower.
	carX := mastW*0.72 + 0.14
	carZ := drillZ - mastD*0.28
	carBotY := mastBaseY + (mastTopY-mastBaseY)*0.12
	carTopY := mastBaseY + (mastTopY-mastBaseY)*0.64
	carR := math.Max(0.16, mastW*0.24)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(carX, carBotY, carZ), mdrlrV3(carX, carBotY+0.07, carZ), carR, carR, 14)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(carX, carTopY-0.07, carZ), mdrlrV3(carX, carTopY, carZ), carR, carR, 14)
	for i := 0; i < 5; i++ {
		ang := float64(i) * 2.0 * math.Pi / 5.0
		px := carX + math.Cos(ang)*carR*0.64
		pz := carZ + math.Sin(ang)*carR*0.64
		mdrlrAddCylBetween(mats.steel, mdrlrV3(px, carBotY+0.05, pz), mdrlrV3(px, carTopY-0.05, pz), carR*0.18, carR*0.18, 8)
	}

	// Heavy rotary head, thick kelly pipe, and industrial tricone roller-cone drill bit.
	carriageY := mastBaseY + (mastTopY-mastBaseY)*(0.52+(rng.Float64()-0.5)*0.12)
	kellyR := math.Max(0.068, mastW*0.115)
	drillAxisZ := drillZ + mastD*0.20
	mdrlrAddBox(mats.body, mdrlrV3(0, carriageY, drillZ+mastD*0.06), mastW*1.04, mastW*0.76, mastD*0.95)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(0, carriageY+mastW*0.38, drillAxisZ), mdrlrV3(0, carriageY+mastW*0.82, drillAxisZ), kellyR*2.2, kellyR*1.85, 14)
	mdrlrAddCylBetween(mats.steel, mdrlrV3(0, 0.36, drillAxisZ), mdrlrV3(0, carriageY-mastW*0.36, drillAxisZ), kellyR, kellyR, 14)
	// Spiral stabilizers along lower kelly string.
	mdrlrAddHelicalAuger(mats.steel, mdrlrV3(0, 0.42, drillAxisZ), math.Max(0.85, deckY*0.95), kellyR*0.95, kellyR*1.95, 3.0, rng.Float64()*2*math.Pi, 30)
	// Industrial tricone roller-cone drill bit at borehole base.
	mdrlrAddTriconeBit(mats, mdrlrV3(0, 0.04, drillAxisZ), kellyR*2.45, 0.36, rng.Float64()*2*math.Pi)
	// Heavy dust collector shroud collar at ground.
	mdrlrAddHollowRing(mats.rubber, mdrlrV3(0, 0.14, drillAxisZ), mdrlrV3(0, 1, 0), kellyR*3.6, kellyR*2.7, 0.28, 18)
	mdrlrAddHollowRing(mats.frame, mdrlrV3(0, 0.31, drillAxisZ), mdrlrV3(0, 1, 0), kellyR*3.7, kellyR*2.6, 0.09, 18)

	// Large enclosed industrial diesel compressor & power pack house on rear deck.
	houseW := chassisW * 0.88
	houseH := math.Max(1.05, math.Min(1.95, h*0.24))
	houseD := chassisD * 0.48
	houseZ := -chassisD * 0.22
	houseY := deckY + trackH*0.14 + houseH*0.5
	mdrlrAddBox(mats.body, mdrlrV3(0, houseY, houseZ), houseW, houseH, houseD)
	mdrlrAddBox(mats.frame, mdrlrV3(0, houseY+houseH*0.5+0.05, houseZ), houseW*0.98, 0.10, houseD*0.98)
	// Heavy radiator grille & twin exhaust stacks.
	mdrlrAddBox(mats.frame, mdrlrV3(0, houseY, houseZ-houseD*0.52), houseW*0.72, houseH*0.64, 0.08)
	for _, sx := range []float64{-1, 1} {
		exX := sx * houseW * 0.34
		exZ := houseZ - houseD*0.28
		exBase := houseY + houseH*0.5
		mdrlrAddCylBetween(mats.steel, mdrlrV3(exX, exBase, exZ), mdrlrV3(exX, exBase+houseH*0.75, exZ), 0.075, 0.075, 10)
		mdrlrAddCylBetween(mats.frame, mdrlrV3(exX, exBase+houseH*0.14, exZ), mdrlrV3(exX, exBase+houseH*0.54, exZ), 0.13, 0.13, 12)
	}
	// Horizontal compressed air receiver tank on top of power house.
	tankR := math.Min(0.26, houseH*0.20)
	mdrlrAddCylBetween(mats.accent, mdrlrV3(-houseW*0.36, houseY+houseH*0.5+tankR+0.12, houseZ+houseD*0.18), mdrlrV3(houseW*0.36, houseY+houseH*0.5+tankR+0.12, houseZ+houseD*0.18), tankR, tankR, 14)

	// Operator control lever stand + overhead ROPS canopy on starboard front deck.
	ctrlX := chassisW * 0.36
	ctrlZ := chassisD * 0.18
	mdrlrAddOperatorStand(mats, mdrlrV3(ctrlX, deckY+trackH*0.14, ctrlZ), 0.86, 0.64, 1.18, false)
	// ROPS canopy posts & roof over operator station.
	canopyH := math.Max(1.85, houseH*1.12)
	for _, sx := range []float64{-0.46, 0.46} {
		for _, sz := range []float64{-0.42, 0.42} {
			mdrlrAddCylBetween(mats.frame,
				mdrlrV3(ctrlX+sx, deckY+trackH*0.14, ctrlZ+sz),
				mdrlrV3(ctrlX+sx, deckY+trackH*0.14+canopyH, ctrlZ+sz),
				0.036, 0.036, 8)
		}
	}
	mdrlrAddBox(mats.body, mdrlrV3(ctrlX, deckY+trackH*0.14+canopyH+0.04, ctrlZ), 1.04, 0.09, 0.98)

	// Warning beacons on operator canopy and derrick crown + twin floodlights.
	mdrlrAddBeaconAssembly(mats, mdrlrV3(ctrlX, deckY+trackH*0.14+canopyH+0.09, ctrlZ+0.26), 0.11)
	mdrlrAddBeaconAssembly(mats, mdrlrV3(0, mastTopY+mastChordR*3.4, drillZ-mastD*0.35), math.Max(0.11, mastW*0.16))
	for _, sx := range []float64{-1, 1} {
		mdrlrAddWorkLamp(mats, mdrlrV3(sx*mastW*0.52, mastBaseY+(mastTopY-mastBaseY)*0.76, drillZ+mastD*0.14), mdrlrV3(0, -0.35, 1), math.Max(0.09, mastW*0.14))
	}
}

// ============================================================================
// Style 3: Sci-Fi Asteroid Plasma-Auger Mining Rig ("asteroid")
// ============================================================================

func mdrlrBuildAsteroidRig(opts mdrlrOptions, rng *mdrlrRNG, mats *mdrlrMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	deckY := math.Max(0.64, math.Min(1.25, h*0.14))
	coreR := math.Min(w, d) * 0.30
	deckThick := math.Max(0.24, coreR*0.26)

	// Octagonal armored spaceframe central mining chassis.
	mdrlrAddCylBetween(mats.frame, mdrlrV3(0, deckY-deckThick*0.5, 0), mdrlrV3(0, deckY+deckThick*0.5, 0), coreR*1.06, coreR*0.98, 8)
	mdrlrAddCylBetween(mats.body, mdrlrV3(0, deckY+deckThick*0.25, 0), mdrlrV3(0, deckY+deckThick*0.72, 0), coreR*0.96, coreR*0.84, 8)
	// Central glowing plasma borehole containment ring around deck aperture.
	mdrlrAddHollowRing(mats.frame, mdrlrV3(0, deckY+deckThick*0.76, 0), mdrlrV3(0, 1, 0), coreR*0.52, coreR*0.34, 0.14, 16)
	mdrlrAddTorus(mats.energy, mdrlrV3(0, deckY+deckThick*0.78, 0), mdrlrV3(0, 1, 0), coreR*0.43, 0.036, 20, 8)

	// 4 articulated spider-like hydraulic/magnetic grappling outrigger anchor legs.
	legSpanX := w * 0.49
	legSpanZ := d * 0.49
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		hip := mdrlrV3(ca*coreR*0.88, deckY+deckThick*0.10, sa*coreR*0.88)
		knee := mdrlrV3(ca*legSpanX*0.76, deckY+deckThick*0.85, sa*legSpanZ*0.76)
		foot := mdrlrV3(ca*legSpanX, 0.08, sa*legSpanZ)
		legR := math.Max(0.055, coreR*0.072)

		// Upper armored femur strut & hydraulic actuator.
		mdrlrAddCylBetween(mats.frame, hip, knee, legR*1.15, legR*0.95, 10)
		mdrlrAddCylBetween(mats.body, mdrlrV3Lerp(hip, knee, 0.18), mdrlrV3Lerp(hip, knee, 0.78), legR*1.38, legR*1.18, 6)
		mdrlrAddSphere(mats.accent, knee, legR*1.55, 10, 6)

		// Lower telescoping tibia piston & claw anchor footpad.
		midShin := mdrlrV3Lerp(knee, foot, 0.54)
		mdrlrAddCylBetween(mats.frame, knee, midShin, legR*1.10, legR*0.95, 10)
		mdrlrAddCylBetween(mats.steel, midShin, foot, legR*0.64, legR*0.60, 10)

		// Magnetic anchor footpad + 3 gripping claws.
		padR := math.Max(0.18, legR*3.0)
		mdrlrAddCylBetween(mats.frame, mdrlrV3(float64(foot.X), 0.0, float64(foot.Z)), mdrlrV3(float64(foot.X), 0.09, float64(foot.Z)), padR, padR*0.76, 8)
		mdrlrAddCylBetween(mats.rubber, mdrlrV3(float64(foot.X), 0.0, float64(foot.Z)), mdrlrV3(float64(foot.X), 0.03, float64(foot.Z)), padR*1.04, padR*1.04, 8)
		for c := 0; c < 3; c++ {
			cAng := ang + (float64(c)-1.0)*0.95
			cTip := mdrlrV3(float64(foot.X)+math.Cos(cAng)*padR*1.38, 0.01, float64(foot.Z)+math.Sin(cAng)*padR*1.38)
			mdrlrAddCylBetween(mats.steel, mdrlrV3(float64(foot.X), 0.07, float64(foot.Z)), cTip, legR*0.36, legR*0.16, 6)
		}
	}

	// Tri-chord sci-fi plasma containment truss derrick mast rising from chassis center.
	mastBaseY := deckY + deckThick*0.72
	mastTopY := h
	mastR := math.Max(0.38, coreR*0.54)
	chordR := math.Max(0.032, mastR*0.082)
	bays := int(math.Max(5, math.Round((mastTopY-mastBaseY)/math.Max(0.70, mastR*1.45))))
	if bays > 14 {
		bays = 14
	}
	mdrlrAddTriTrussDerrick(mats, mdrlrV3(0, mastBaseY, 0), mastR, mastR*0.78, mastTopY-mastBaseY, bays, chordR)

	// Glowing magnetic containment accelerator rings along the plasma mast.
	ringCount := 4
	for i := 0; i < ringCount; i++ {
		frac := 0.22 + float64(i)*(0.62/float64(ringCount-1))
		ry := mastBaseY + (mastTopY-mastBaseY)*frac
		curR := mastR * (1.0 - 0.22*frac) * 0.72
		mdrlrAddHollowRing(mats.frame, mdrlrV3(0, ry, 0), mdrlrV3(0, 1, 0), curR*1.12, curR*0.86, 0.09, 18)
		mdrlrAddTorus(mats.energy, mdrlrV3(0, ry, 0), mdrlrV3(0, 1, 0), curR*0.84, 0.030, 18, 8)
	}

	// Plasma emitter crown cap + top warning beacon.
	mdrlrAddCylBetween(mats.body, mdrlrV3(0, mastTopY-0.14, 0), mdrlrV3(0, mastTopY+0.10, 0), mastR*0.86, mastR*0.58, 6)
	mdrlrAddBeaconAssembly(mats, mdrlrV3(0, mastTopY+0.10, 0), math.Max(0.10, mastR*0.22))

	// Plasma-auger rotary drive carriage, glowing core kelly shaft, and helical plasma cutter fins.
	carriageY := mastBaseY + (mastTopY-mastBaseY)*(0.50+(rng.Float64()-0.5)*0.12)
	kellyR := math.Max(0.062, mastR*0.16)
	mdrlrAddCylBetween(mats.body, mdrlrV3(0, carriageY-0.24, 0), mdrlrV3(0, carriageY+0.24, 0), mastR*0.64, mastR*0.56, 6)
	mdrlrAddTorus(mats.accent, mdrlrV3(0, carriageY, 0), mdrlrV3(0, 1, 0), mastR*0.66, 0.042, 16, 8)
	// Central titanium kelly shaft + glowing plasma core column.
	mdrlrAddCylBetween(mats.steel, mdrlrV3(0, 0.26, 0), mdrlrV3(0, carriageY+0.42, 0), kellyR, kellyR, 14)
	mdrlrAddCylBetween(mats.energy, mdrlrV3(0, 0.04, 0), mdrlrV3(0, deckY+0.35, 0), kellyR*0.52, kellyR*0.52, 12)
	// Helical plasma-auger cutter blades & focused plasma tricone emitter tip.
	augerPhase := rng.Float64() * 2.0 * math.Pi
	mdrlrAddHelicalAuger(mats.steel, mdrlrV3(0, 0.24, 0), math.Max(1.0, carriageY-0.46), kellyR*0.95, kellyR*2.25, 4.5, augerPhase, 40)
	mdrlrAddHelicalAuger(mats.energy, mdrlrV3(0, 0.28, 0), math.Max(0.92, carriageY-0.54), kellyR*2.05, kellyR*2.42, 4.5, augerPhase+math.Pi, 36)
	mdrlrAddTriconeBit(mats, mdrlrV3(0, 0.04, 0), kellyR*2.35, 0.28, augerPhase)

	// Rear fusion/plasma reactor power pack with cylindrical containment cells and radiator fins.
	packZ := -coreR * 1.10
	packW := coreR * 1.15
	packH := math.Max(0.84, math.Min(1.55, h*0.20))
	packD := coreR * 0.84
	packY := deckY + packH*0.42
	mdrlrAddBox(mats.body, mdrlrV3(0, packY, packZ), packW, packH, packD)
	mdrlrAddBox(mats.frame, mdrlrV3(0, packY-packH*0.44, packZ+packD*0.20), packW*0.92, packH*0.22, packD*1.12)
	// Twin glowing plasma reactor cells.
	for _, sx := range []float64{-1, 1} {
		cx := sx * packW * 0.28
		mdrlrAddCylBetween(mats.energy, mdrlrV3(cx, packY-packH*0.30, packZ-packD*0.46), mdrlrV3(cx, packY+packH*0.36, packZ-packD*0.46), packW*0.14, packW*0.14, 14)
		mdrlrAddHollowRing(mats.frame, mdrlrV3(cx, packY+packH*0.16, packZ-packD*0.46), mdrlrV3(0, 1, 0), packW*0.175, packW*0.135, 0.07, 14)
		mdrlrAddHollowRing(mats.frame, mdrlrV3(cx, packY-packH*0.12, packZ-packD*0.46), mdrlrV3(0, 1, 0), packW*0.175, packW*0.135, 0.07, 14)
	}
	// Thermal radiator fins fanning out from sides of reactor.
	for _, sx := range []float64{-1, 1} {
		for f := 0; f < 4; f++ {
			fy := packY - packH*0.28 + float64(f)*(packH*0.56/3.0)
			mdrlrAddBox(mats.steel, mdrlrV3(sx*(packW*0.56+0.14), fy, packZ), 0.28, 0.028, packD*0.72)
		}
	}
	// Curved plasma conduits from reactor to mast.
	for _, sx := range []float64{-1, 1} {
		mdrlrAddCurvedHose(mats.rubber,
			mdrlrV3(sx*packW*0.24, packY+packH*0.38, packZ+packD*0.42),
			mdrlrV3(sx*packW*0.34, packY+packH*0.82, packZ*0.42),
			mdrlrV3(sx*mastR*0.62, mastBaseY+(mastTopY-mastBaseY)*0.24, -mastR*0.42),
			0.036, 12)
	}

	// Ruggedized sci-fi operator control lever stand on front-starboard deck wing.
	ctrlX := coreR * 0.78
	ctrlZ := coreR * 0.56
	mdrlrAddBox(mats.frame, mdrlrV3(ctrlX, deckY+deckThick*0.16, ctrlZ), 0.86, 0.12, 0.72)
	mdrlrAddOperatorStand(mats, mdrlrV3(ctrlX, deckY+deckThick*0.22, ctrlZ), 0.76, 0.52, 1.06, true)
	mdrlrAddWorkLamp(mats, mdrlrV3(-mastR*0.78, mastBaseY+(mastTopY-mastBaseY)*0.68, mastR*0.45), mdrlrV3(0, -0.45, 1), math.Max(0.08, mastR*0.18))
}

// ============================================================================
// Shared Mechanical Sub-Assemblies
// ============================================================================

func mdrlrAddOutriggerJack(mats *mdrlrMaterials, anchor, foot math3d.Vec3, cylTopY, tubeR float64, heavy bool) {
	// Horizontal/angled outrigger beam from chassis anchor to jack barrel.
	jackX, jackZ := float64(foot.X), float64(foot.Z)
	beamEnd := mdrlrV3(jackX, float64(anchor.Y), jackZ)
	mdrlrAddCylBetween(mats.frame, anchor, beamEnd, tubeR*1.25, tubeR*1.12, 8)
	// Diagonal gusset brace underneath outrigger arm.
	braceStart := mdrlrV3(float64(anchor.X), math.Max(0.18, float64(anchor.Y)-tubeR*3.2), float64(anchor.Z))
	mdrlrAddCylBetween(mats.frame, braceStart, mdrlrV3Lerp(anchor, beamEnd, 0.72), tubeR*0.72, tubeR*0.72, 6)

	// Vertical hydraulic jack housing barrel & chrome telescoping piston.
	padH := math.Max(0.06, tubeR*0.95)
	pistonTopY := math.Max(padH+0.12, float64(anchor.Y)-tubeR*1.6)
	mdrlrAddCylBetween(mats.accent, mdrlrV3(jackX, pistonTopY, jackZ), mdrlrV3(jackX, cylTopY, jackZ), tubeR*1.32, tubeR*1.32, 12)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(jackX, cylTopY, jackZ), mdrlrV3(jackX, cylTopY+tubeR*0.75, jackZ), tubeR*1.48, tubeR*1.20, 12)
	mdrlrAddCylBetween(mats.steel, mdrlrV3(jackX, padH, jackZ), mdrlrV3(jackX, pistonTopY+0.04, jackZ), tubeR*0.76, tubeR*0.76, 12)

	// Ground stabilizer footpad & rubber tread plate.
	padW := tubeR * 5.2
	if heavy {
		padW = tubeR * 6.4
	}
	mdrlrAddBox(mats.frame, mdrlrV3(jackX, padH*0.65, jackZ), padW, padH*0.70, padW)
	mdrlrAddBox(mats.rubber, mdrlrV3(jackX, padH*0.18, jackZ), padW*1.04, padH*0.36, padW*1.04)
}

func mdrlrAddTrussDerrick(mats *mdrlrMaterials, baseCenter math3d.Vec3, w, d, height float64, bays int, chordR float64, withLadder bool) {
	bx, by, bz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	hw, hd := w*0.5, d*0.5

	corners := [4][2]float64{
		{-hw, -hd},
		{hw, -hd},
		{hw, hd},
		{-hw, hd},
	}
	// 4 vertical corner chords.
	for _, c := range corners {
		mdrlrAddCylBetween(mats.frame,
			mdrlrV3(bx+c[0], by, bz+c[1]),
			mdrlrV3(bx+c[0], by+height, bz+c[1]),
			chordR, chordR, 8)
	}

	// Horizontal crossbars & diagonal X-bracing per bay (front face left open for rotary head carriage).
	bayH := height / float64(bays)
	braceR := chordR * 0.62
	for b := 0; b <= bays; b++ {
		y := by + float64(b)*bayH
		// Left, right, and rear horizontal crossbars; top and bottom also get front tie bar.
		mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz-hd), mdrlrV3(bx+hw, y, bz-hd), braceR*1.1, braceR*1.1, 6)
		mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz-hd), mdrlrV3(bx-hw, y, bz+hd), braceR*1.1, braceR*1.1, 6)
		mdrlrAddCylBetween(mats.frame, mdrlrV3(bx+hw, y, bz-hd), mdrlrV3(bx+hw, y, bz+hd), braceR*1.1, braceR*1.1, 6)
		if b == 0 || b == bays {
			mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz+hd), mdrlrV3(bx+hw, y, bz+hd), braceR*1.1, braceR*1.1, 6)
		}

		if b < bays {
			yNext := by + float64(b+1)*bayH
			// Rear face X-bracing.
			mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz-hd), mdrlrV3(bx+hw, yNext, bz-hd), braceR, braceR, 6)
			mdrlrAddCylBetween(mats.frame, mdrlrV3(bx+hw, y, bz-hd), mdrlrV3(bx-hw, yNext, bz-hd), braceR, braceR, 6)
			// Left & right alternating diagonal braces.
			if b%2 == 0 {
				mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz-hd), mdrlrV3(bx-hw, yNext, bz+hd), braceR, braceR, 6)
				mdrlrAddCylBetween(mats.frame, mdrlrV3(bx+hw, y, bz-hd), mdrlrV3(bx+hw, yNext, bz+hd), braceR, braceR, 6)
			} else {
				mdrlrAddCylBetween(mats.frame, mdrlrV3(bx-hw, y, bz+hd), mdrlrV3(bx-hw, yNext, bz-hd), braceR, braceR, 6)
				mdrlrAddCylBetween(mats.frame, mdrlrV3(bx+hw, y, bz+hd), mdrlrV3(bx+hw, yNext, bz-hd), braceR, braceR, 6)
			}
		}
	}

	// Front machined steel guide rails for rotary head carriage.
	for _, sx := range []float64{-1, 1} {
		mdrlrAddBox(mats.steel, mdrlrV3(bx+sx*(hw+chordR*0.65), by+height*0.5, bz+hd+chordR*0.35), chordR*0.95, height*0.96, chordR*1.4)
	}

	// Optional industrial climbing ladder on rear face.
	if withLadder {
		ladZ := bz - hd - chordR*2.4
		ladHW := math.Min(0.20, hw*0.55)
		for _, sx := range []float64{-1, 1} {
			mdrlrAddCylBetween(mats.accent, mdrlrV3(bx+sx*ladHW, by, ladZ), mdrlrV3(bx+sx*ladHW, by+height*0.96, ladZ), chordR*0.48, chordR*0.48, 6)
		}
		rungs := int(math.Max(6, height/0.34))
		if rungs > 28 {
			rungs = 28
		}
		for r := 1; r < rungs; r++ {
			ry := by + float64(r)*(height*0.94/float64(rungs))
			mdrlrAddCylBetween(mats.steel, mdrlrV3(bx-ladHW, ry, ladZ), mdrlrV3(bx+ladHW, ry, ladZ), chordR*0.34, chordR*0.34, 6)
		}
	}
}

func mdrlrAddTriTrussDerrick(mats *mdrlrMaterials, baseCenter math3d.Vec3, rBottom, rTop, height float64, bays int, chordR float64) {
	bx, by, bz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	ptAt := func(idx int, frac float64) math3d.Vec3 {
		ang := -math.Pi*0.5 + float64(idx)*2.0*math.Pi/3.0
		r := rBottom + (rTop-rBottom)*frac
		return mdrlrV3(bx+math.Cos(ang)*r, by+height*frac, bz+math.Sin(ang)*r)
	}

	// 3 tapered main chords.
	for i := 0; i < 3; i++ {
		mdrlrAddCylBetween(mats.frame, ptAt(i, 0), ptAt(i, 1), chordR, chordR*0.86, 8)
	}

	braceR := chordR * 0.58
	for b := 0; b <= bays; b++ {
		f0 := float64(b) / float64(bays)
		for i := 0; i < 3; i++ {
			mdrlrAddCylBetween(mats.frame, ptAt(i, f0), ptAt((i+1)%3, f0), braceR*1.05, braceR*1.05, 6)
		}
		if b < bays {
			f1 := float64(b+1) / float64(bays)
			for i := 0; i < 3; i++ {
				if (b+i)%2 == 0 {
					mdrlrAddCylBetween(mats.steel, ptAt(i, f0), ptAt((i+1)%3, f1), braceR*0.85, braceR*0.85, 6)
				} else {
					mdrlrAddCylBetween(mats.steel, ptAt((i+1)%3, f0), ptAt(i, f1), braceR*0.85, braceR*0.85, 6)
				}
			}
		}
	}
}

func mdrlrAddCrawlerTrack(mats *mdrlrMaterials, baseCenter math3d.Vec3, w, h, length float64) {
	cx, cy, cz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	wheelR := h * 0.48
	wheelCenterY := cy + wheelR + 0.03
	wheelSpan := math.Max(wheelR*1.5, length*0.5-wheelR)

	// Main track chassis beam between sprocket and idler.
	mdrlrAddBox(mats.frame, mdrlrV3(cx, wheelCenterY, cz), w*0.72, h*0.58, wheelSpan*2.0)

	// Front idler & rear drive sprocket drums.
	for _, sz := range []float64{-1, 1} {
		wz := cz + sz*wheelSpan
		mdrlrAddCylBetween(mats.steel, mdrlrV3(cx-w*0.44, wheelCenterY, wz), mdrlrV3(cx+w*0.44, wheelCenterY, wz), wheelR*0.86, wheelR*0.86, 14)
		mdrlrAddCylBetween(mats.accent, mdrlrV3(cx-w*0.49, wheelCenterY, wz), mdrlrV3(cx+w*0.49, wheelCenterY, wz), wheelR*0.34, wheelR*0.34, 10)
	}
	// Bottom track rollers.
	for i := 0; i < 4; i++ {
		rz := cz - wheelSpan*0.64 + float64(i)*(wheelSpan*1.28/3.0)
		mdrlrAddCylBetween(mats.steel, mdrlrV3(cx-w*0.42, cy+wheelR*0.46, rz), mdrlrV3(cx+w*0.42, cy+wheelR*0.46, rz), wheelR*0.36, wheelR*0.36, 10)
	}

	// Continuous rubber/steel track belt (top, bottom, and rounded end caps).
	beltT := math.Max(0.055, h*0.11)
	mdrlrAddBox(mats.rubber, mdrlrV3(cx, cy+beltT*0.5, cz), w, beltT, wheelSpan*2.0)
	mdrlrAddBox(mats.rubber, mdrlrV3(cx, wheelCenterY+wheelR, cz), w, beltT, wheelSpan*2.0)
	for _, sz := range []float64{-1, 1} {
		wz := cz + sz*wheelSpan
		mdrlrAddCylBetween(mats.rubber, mdrlrV3(cx-w*0.5, wheelCenterY, wz), mdrlrV3(cx+w*0.5, wheelCenterY, wz), wheelR+beltT*0.5, wheelR+beltT*0.5, 14)
	}
	// Grouser cleats along top & bottom runs.
	cleats := 10
	for i := 0; i < cleats; i++ {
		tz := cz - wheelSpan*0.92 + float64(i)*(wheelSpan*1.84/float64(cleats-1))
		mdrlrAddBox(mats.frame, mdrlrV3(cx, cy+beltT*0.15, tz), w*1.04, beltT*0.35, 0.045)
		mdrlrAddBox(mats.frame, mdrlrV3(cx, wheelCenterY+wheelR+beltT*0.55, tz), w*1.04, beltT*0.35, 0.045)
	}
}

func mdrlrAddHelicalAuger(sub *mdrlrSubmesh, base math3d.Vec3, height, innerR, outerR, turns, phase float64, steps int) {
	if height <= 1e-4 || outerR <= innerR || steps < 8 {
		return
	}
	bx, by, bz := float64(base.X), float64(base.Y), float64(base.Z)
	thick := math.Max(0.016, (outerR-innerR)*0.22)
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		a0 := phase + t0*turns*2.0*math.Pi
		a1 := phase + t1*turns*2.0*math.Pi
		y0 := by + t0*height
		y1 := by + t1*height

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Top ribbon quad.
		i0 := mdrlrV3(bx+c0*innerR, y0+thick*0.5, bz+s0*innerR)
		o0 := mdrlrV3(bx+c0*outerR, y0+thick*0.5, bz+s0*outerR)
		o1 := mdrlrV3(bx+c1*outerR, y1+thick*0.5, bz+s1*outerR)
		i1 := mdrlrV3(bx+c1*innerR, y1+thick*0.5, bz+s1*innerR)
		mdrlrAddQuad(sub, i0, i1, o1, o0, t1, t0)

		// Bottom ribbon quad (reversed winding).
		bi0 := mdrlrV3(bx+c0*innerR, y0-thick*0.5, bz+s0*innerR)
		bo0 := mdrlrV3(bx+c0*outerR, y0-thick*0.5, bz+s0*outerR)
		bo1 := mdrlrV3(bx+c1*outerR, y1-thick*0.5, bz+s1*outerR)
		bi1 := mdrlrV3(bx+c1*innerR, y1-thick*0.5, bz+s1*innerR)
		mdrlrAddQuad(sub, bo0, bo1, bi1, bi0, t0, t1)

		// Outer cutting edge quad.
		mdrlrAddQuad(sub, bo1, bo0, o0, o1, t1, t0)
	}
}

func mdrlrAddTriconeBit(mats *mdrlrMaterials, tipBase math3d.Vec3, radius, height, phase float64) {
	bx, by, bz := float64(tipBase.X), float64(tipBase.Y), float64(tipBase.Z)
	// Upper bit shank collar.
	mdrlrAddCylBetween(mats.frame, mdrlrV3(bx, by+height*0.58, bz), mdrlrV3(bx, by+height, bz), radius*0.76, radius*0.52, 12)
	// 3 angled roller cones with carbide cutter teeth.
	for i := 0; i < 3; i++ {
		ang := phase + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		coneBase := mdrlrV3(bx+ca*radius*0.72, by+height*0.54, bz+sa*radius*0.72)
		coneTip := mdrlrV3(bx+ca*radius*0.08, by+0.02, bz+sa*radius*0.08)
		mdrlrAddCylBetween(mats.steel, coneBase, coneTip, radius*0.44, radius*0.08, 10)
		// Carbide button tooth rings around each cone.
		for _, frac := range []float64{0.32, 0.64} {
			rc := mdrlrV3Lerp(coneBase, coneTip, frac)
			mdrlrAddTorus(mats.accent, rc, mdrlrV3Sub(coneTip, coneBase), radius*0.42*(1.0-frac*0.65), radius*0.065, 10, 6)
		}
	}
}

func mdrlrAddOperatorStand(mats *mdrlrMaterials, base math3d.Vec3, w, d, h float64, scifi bool) {
	bx, by, bz := float64(base.X), float64(base.Y), float64(base.Z)
	// Pedestal cabinet & angled instrument desk.
	mdrlrAddBox(mats.frame, mdrlrV3(bx, by+h*0.42, bz), w*0.78, h*0.84, d*0.74)
	mdrlrAddBox(mats.body, mdrlrV3(bx, by+h*0.86, bz), w, h*0.18, d)
	// Emissive status display / pressure gauge cluster.
	mdrlrAddBox(mats.energy, mdrlrV3(bx, by+h*0.97, bz-d*0.22), w*0.68, 0.04, d*0.28)

	// Control lever bank (4 hydraulic levers or 2 sci-fi flight sticks).
	leverCount := 4
	if scifi {
		leverCount = 2
	}
	for i := 0; i < leverCount; i++ {
		frac := 0.5
		if leverCount > 1 {
			frac = float64(i) / float64(leverCount-1)
		}
		lx := bx - w*0.32 + frac*(w*0.64)
		lz := bz + d*0.16
		tilt := (frac - 0.5) * 0.08
		top := mdrlrV3(lx, by+h*1.18, lz+tilt)
		mdrlrAddCylBetween(mats.steel, mdrlrV3(lx, by+h*0.94, lz), top, 0.016, 0.014, 6)
		mdrlrAddSphere(mats.accent, top, 0.036, 8, 6)
	}
	// Emergency stop mushroom button.
	mdrlrAddCylBetween(mats.accent, mdrlrV3(bx+w*0.36, by+h*0.95, bz-d*0.24), mdrlrV3(bx+w*0.36, by+h*1.01, bz-d*0.24), 0.042, 0.042, 10)
}

func mdrlrAddBeaconAssembly(mats *mdrlrMaterials, base math3d.Vec3, r float64) {
	bx, by, bz := float64(base.X), float64(base.Y), float64(base.Z)
	mdrlrAddCylBetween(mats.frame, mdrlrV3(bx, by, bz), mdrlrV3(bx, by+r*0.65, bz), r*1.05, r*0.95, 12)
	mdrlrAddCylBetween(mats.beacon, mdrlrV3(bx, by+r*0.65, bz), mdrlrV3(bx, by+r*1.65, bz), r*0.84, r*0.78, 12)
	mdrlrAddHemisphere(mats.beacon, mdrlrV3(bx, by+r*1.65, bz), mdrlrV3(0, 1, 0), r*0.78, 12, 6)
	// Protective wire cage ring around beacon.
	mdrlrAddTorus(mats.frame, mdrlrV3(bx, by+r*1.35, bz), mdrlrV3(0, 1, 0), r*0.98, r*0.09, 14, 6)
}

func mdrlrAddWorkLamp(mats *mdrlrMaterials, pos, aim math3d.Vec3, r float64) {
	dir := mdrlrV3Norm(aim)
	back := mdrlrV3Sub(pos, mdrlrV3Scale(dir, r*1.1))
	front := mdrlrV3Add(pos, mdrlrV3Scale(dir, r*0.45))
	mdrlrAddCylBetween(mats.frame, back, front, r*0.78, r*1.08, 12)
	mdrlrAddCylBetween(mats.beacon, mdrlrV3Add(pos, mdrlrV3Scale(dir, r*0.30)), mdrlrV3Add(pos, mdrlrV3Scale(dir, r*0.50)), r*0.88, r*0.88, 12)
}

func mdrlrAddCurvedHose(sub *mdrlrSubmesh, p0, p1, p2 math3d.Vec3, radius float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := 1.0 - t
		pt := mdrlrV3Add(
			mdrlrV3Add(mdrlrV3Scale(p0, u*u), mdrlrV3Scale(p1, 2.0*u*t)),
			mdrlrV3Scale(p2, t*t),
		)
		mdrlrAddCylBetween(sub, prev, pt, radius, radius, 8)
		prev = pt
	}
}

// ============================================================================
// Low-Level Geometry Primitives & Submesh Builder
// ============================================================================

type mdrlrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdrlrSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mdrlrV3Norm(n))
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mdrlrV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdrlrV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mdrlrV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mdrlrV3Scale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mdrlrV3Lerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mdrlrV3Add(a, mdrlrV3Scale(mdrlrV3Sub(b, a), t))
}

func mdrlrV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdrlrV3Len(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
}

func mdrlrV3Norm(a math3d.Vec3) math3d.Vec3 {
	l := mdrlrV3Len(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mdrlrAddQuad(sub *mdrlrSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, u1 float64) {
	n := mdrlrV3Norm(mdrlrV3Cross(mdrlrV3Sub(p1, p0), mdrlrV3Sub(p2, p0)))
	i0 := sub.addVertex(p0, n, u0, 0)
	i1 := sub.addVertex(p1, n, u1, 0)
	i2 := sub.addVertex(p2, n, u1, 1)
	i3 := sub.addVertex(p3, n, u0, 1)
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func mdrlrAddBox(sub *mdrlrSubmesh, center math3d.Vec3, w, h, d float64) {
	if w <= 1e-6 || h <= 1e-6 || d <= 1e-6 {
		return
	}
	cx, cy, cz := float64(center.X), float64(center.Y), float64(center.Z)
	hw, hh, hd := w*0.5, h*0.5, d*0.5

	faces := []struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}{
		// +Z front
		{mdrlrV3(0, 0, 1), [4]math3d.Vec3{
			mdrlrV3(cx-hw, cy-hh, cz+hd), mdrlrV3(cx+hw, cy-hh, cz+hd),
			mdrlrV3(cx+hw, cy+hh, cz+hd), mdrlrV3(cx-hw, cy+hh, cz+hd),
		}},
		// -Z back
		{mdrlrV3(0, 0, -1), [4]math3d.Vec3{
			mdrlrV3(cx+hw, cy-hh, cz-hd), mdrlrV3(cx-hw, cy-hh, cz-hd),
			mdrlrV3(cx-hw, cy+hh, cz-hd), mdrlrV3(cx+hw, cy+hh, cz-hd),
		}},
		// +X right
		{mdrlrV3(1, 0, 0), [4]math3d.Vec3{
			mdrlrV3(cx+hw, cy-hh, cz+hd), mdrlrV3(cx+hw, cy-hh, cz-hd),
			mdrlrV3(cx+hw, cy+hh, cz-hd), mdrlrV3(cx+hw, cy+hh, cz+hd),
		}},
		// -X left
		{mdrlrV3(-1, 0, 0), [4]math3d.Vec3{
			mdrlrV3(cx-hw, cy-hh, cz-hd), mdrlrV3(cx-hw, cy-hh, cz+hd),
			mdrlrV3(cx-hw, cy+hh, cz+hd), mdrlrV3(cx-hw, cy+hh, cz-hd),
		}},
		// +Y top
		{mdrlrV3(0, 1, 0), [4]math3d.Vec3{
			mdrlrV3(cx-hw, cy+hh, cz+hd), mdrlrV3(cx+hw, cy+hh, cz+hd),
			mdrlrV3(cx+hw, cy+hh, cz-hd), mdrlrV3(cx-hw, cy+hh, cz-hd),
		}},
		// -Y bottom
		{mdrlrV3(0, -1, 0), [4]math3d.Vec3{
			mdrlrV3(cx-hw, cy-hh, cz-hd), mdrlrV3(cx+hw, cy-hh, cz-hd),
			mdrlrV3(cx+hw, cy-hh, cz+hd), mdrlrV3(cx-hw, cy-hh, cz+hd),
		}},
	}
	for _, f := range faces {
		i0 := sub.addVertex(f.p[0], f.n, 0, 0)
		i1 := sub.addVertex(f.p[1], f.n, 1, 0)
		i2 := sub.addVertex(f.p[2], f.n, 1, 1)
		i3 := sub.addVertex(f.p[3], f.n, 0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}
}

func mdrlrAddCylBetween(sub *mdrlrSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dir := mdrlrV3Sub(b, a)
	length := mdrlrV3Len(dir)
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	yAxis := mdrlrV3Norm(dir)
	ref := mdrlrV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.95 {
		ref = mdrlrV3(1, 0, 0)
	}
	xAxis := mdrlrV3Norm(mdrlrV3Cross(ref, yAxis))
	zAxis := mdrlrV3Norm(mdrlrV3Cross(yAxis, xAxis))

	slope := (rA - rB) / length
	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return mdrlrV3Add(c, mdrlrV3Add(mdrlrV3Scale(xAxis, ca*r), mdrlrV3Scale(zAxis, sa*r)))
	}
	ringNorm := func(ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mdrlrV3Add(mdrlrV3Scale(xAxis, ca), mdrlrV3Scale(zAxis, sa))
		return mdrlrV3Norm(mdrlrV3Add(rad, mdrlrV3Scale(yAxis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		p0 := ringPos(a, rA, ang0)
		p1 := ringPos(a, rA, ang1)
		p2 := ringPos(b, rB, ang1)
		p3 := ringPos(b, rB, ang0)
		n0 := ringNorm(ang0)
		n1 := ringNorm(ang1)

		i0 := sub.addVertex(p0, n0, u0, 0)
		i1 := sub.addVertex(p1, n1, u1, 0)
		i2 := sub.addVertex(p2, n1, u1, 1)
		i3 := sub.addVertex(p3, n0, u0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	if rA > 1e-6 {
		negY := mdrlrV3Scale(yAxis, -1)
		cIdx := sub.addVertex(a, negY, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(a, rA, ang0), negY, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(a, rA, ang1), negY, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v1, v0)
		}
	}

	if rB > 1e-6 {
		cIdx := sub.addVertex(b, yAxis, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(b, rB, ang0), yAxis, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(b, rB, ang1), yAxis, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

func mdrlrAddHollowRing(sub *mdrlrSubmesh, center, axis math3d.Vec3, rOut, rIn, length float64, segs int) {
	if segs < 6 || length <= 1e-6 || rOut <= rIn || rIn <= 1e-6 {
		return
	}
	a := mdrlrV3Norm(axis)
	ref := mdrlrV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mdrlrV3(1, 0, 0)
	}
	u := mdrlrV3Norm(mdrlrV3Cross(ref, a))
	v := mdrlrV3Norm(mdrlrV3Cross(a, u))

	cBack := mdrlrV3Sub(center, mdrlrV3Scale(a, length*0.5))
	cFront := mdrlrV3Add(center, mdrlrV3Scale(a, length*0.5))
	negA := mdrlrV3Scale(a, -1)

	ringPt := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		return mdrlrV3Add(c, mdrlrV3Add(mdrlrV3Scale(u, math.Cos(ang)*r), mdrlrV3Scale(v, math.Sin(ang)*r)))
	}
	radNorm := func(ang float64) math3d.Vec3 {
		return mdrlrV3Norm(mdrlrV3Add(mdrlrV3Scale(u, math.Cos(ang)), mdrlrV3Scale(v, math.Sin(ang))))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		n0 := radNorm(ang0)
		n1 := radNorm(ang1)
		in0 := mdrlrV3Scale(n0, -1)
		in1 := mdrlrV3Scale(n1, -1)

		ob0, ob1 := ringPt(cBack, rOut, ang0), ringPt(cBack, rOut, ang1)
		of0, of1 := ringPt(cFront, rOut, ang0), ringPt(cFront, rOut, ang1)
		ib0, ib1 := ringPt(cBack, rIn, ang0), ringPt(cBack, rIn, ang1)
		if0, if1 := ringPt(cFront, rIn, ang0), ringPt(cFront, rIn, ang1)

		o0 := sub.addVertex(ob0, n0, u0, 0)
		o1 := sub.addVertex(ob1, n1, u1, 0)
		o2 := sub.addVertex(of1, n1, u1, 1)
		o3 := sub.addVertex(of0, n0, u0, 1)
		sub.indices = append(sub.indices, o0, o1, o2, o0, o2, o3)

		nI0 := sub.addVertex(ib0, in0, u0, 0)
		nI1 := sub.addVertex(ib1, in1, u1, 0)
		nI2 := sub.addVertex(if1, in1, u1, 1)
		nI3 := sub.addVertex(if0, in0, u0, 1)
		sub.indices = append(sub.indices, nI0, nI2, nI1, nI0, nI3, nI2)

		f0 := sub.addVertex(if0, a, u0, 0)
		f1 := sub.addVertex(if1, a, u1, 0)
		f2 := sub.addVertex(of1, a, u1, 1)
		f3 := sub.addVertex(of0, a, u0, 1)
		sub.indices = append(sub.indices, f0, f2, f1, f0, f3, f2)

		b0 := sub.addVertex(ib0, negA, u0, 0)
		b1 := sub.addVertex(ib1, negA, u1, 0)
		b2 := sub.addVertex(ob1, negA, u1, 1)
		b3 := sub.addVertex(ob0, negA, u0, 1)
		sub.indices = append(sub.indices, b0, b1, b2, b0, b2, b3)
	}
}

func mdrlrAddSphere(sub *mdrlrSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi
		phi1 := v1 * math.Pi
		y0, sr0 := math.Cos(phi0), math.Sin(phi0)
		y1, sr1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			ptNorm := func(sr, y, th float64) (math3d.Vec3, math3d.Vec3) {
				n := mdrlrV3Norm(mdrlrV3(sr*math.Cos(th), y, sr*math.Sin(th)))
				p := mdrlrV3Add(center, mdrlrV3Scale(n, radius))
				return p, n
			}

			p00, n00 := ptNorm(sr0, y0, th0)
			p10, n10 := ptNorm(sr0, y0, th1)
			p11, n11 := ptNorm(sr1, y1, th1)
			p01, n01 := ptNorm(sr1, y1, th0)

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i11, i01)
			}
		}
	}
}

func mdrlrAddHemisphere(sub *mdrlrSubmesh, center, axis math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 2 {
		return
	}
	a := mdrlrV3Norm(axis)
	ref := mdrlrV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mdrlrV3(1, 0, 0)
	}
	u := mdrlrV3Norm(mdrlrV3Cross(ref, a))
	v := mdrlrV3Norm(mdrlrV3Cross(a, u))

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi * 0.5
		phi1 := v1 * math.Pi * 0.5
		c0, s0 := math.Cos(phi0), math.Sin(phi0)
		c1, s1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			dirAt := func(cp, sp, th float64) math3d.Vec3 {
				return mdrlrV3Norm(mdrlrV3Add(
					mdrlrV3Scale(a, cp),
					mdrlrV3Add(mdrlrV3Scale(u, sp*math.Cos(th)), mdrlrV3Scale(v, sp*math.Sin(th))),
				))
			}

			n00 := dirAt(c0, s0, th0)
			n10 := dirAt(c0, s0, th1)
			n11 := dirAt(c1, s1, th1)
			n01 := dirAt(c1, s1, th0)

			p00 := mdrlrV3Add(center, mdrlrV3Scale(n00, radius))
			p10 := mdrlrV3Add(center, mdrlrV3Scale(n10, radius))
			p11 := mdrlrV3Add(center, mdrlrV3Scale(n11, radius))
			p01 := mdrlrV3Add(center, mdrlrV3Scale(n01, radius))

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i11, i10)
			}
			sub.indices = append(sub.indices, i00, i01, i11)
		}
	}
}

func mdrlrAddTorus(sub *mdrlrSubmesh, center, axis math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	a := mdrlrV3Norm(axis)
	ref := mdrlrV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mdrlrV3(1, 0, 0)
	}
	u := mdrlrV3Norm(mdrlrV3Cross(ref, a))
	v := mdrlrV3Norm(mdrlrV3Cross(a, u))

	ptNorm := func(th, ph float64) (math3d.Vec3, math3d.Vec3) {
		rad := mdrlrV3Add(mdrlrV3Scale(u, math.Cos(th)), mdrlrV3Scale(v, math.Sin(th)))
		n := mdrlrV3Norm(mdrlrV3Add(mdrlrV3Scale(rad, math.Cos(ph)), mdrlrV3Scale(a, math.Sin(ph))))
		ringC := mdrlrV3Add(center, mdrlrV3Scale(rad, majorR))
		p := mdrlrV3Add(ringC, mdrlrV3Scale(n, minorR))
		return p, n
	}

	for i := 0; i < majSegs; i++ {
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		th0, th1 := u0*2.0*math.Pi, u1*2.0*math.Pi
		for j := 0; j < minSegs; j++ {
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			ph0, ph1 := v0*2.0*math.Pi, v1*2.0*math.Pi

			p00, n00 := ptNorm(th0, ph0)
			p10, n10 := ptNorm(th1, ph0)
			p11, n11 := ptNorm(th1, ph1)
			p01, n01 := ptNorm(th0, ph1)

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)
			sub.indices = append(sub.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

func mdrlrGroundAssembly(mats *mdrlrMaterials) {
	subs := []*mdrlrSubmesh{
		mats.body, mats.frame, mats.steel, mats.accent,
		mats.rubber, mats.beacon, mats.energy,
	}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// ============================================================================
// Deterministic PRNG & Utility Helpers
// ============================================================================

type mdrlrRNG struct {
	state uint64
}

func mdrlrNewRNG(seed int64) *mdrlrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdrlrRNG{state: s}
}

func (r *mdrlrRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrlrRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func mdrlrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdrlrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mdrlrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdrillrig-*.tmp")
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
