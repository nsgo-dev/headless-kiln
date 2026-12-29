package meshsp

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
	msspDefaultStyle    = "eva"
	msspDefaultAccent   = "orange"
	msspDefaultWidth    = 1.2
	msspDefaultDepth    = 1.0
	msspDefaultHeight   = 2.1
	msspDefaultSegments = 20
	msspDefaultSeed     = int64(1)

	msspMinWidth    = 0.6
	msspMaxWidth    = 4.0
	msspMinDepth    = 0.5
	msspMaxDepth    = 4.0
	msspMinHeight   = 1.2
	msspMaxHeight   = 4.0
	msspMinSegments = 8
	msspMaxSegments = 48
)

var MeshspacesuitCommand = &clikit.Command{
	Name:    "meshspacesuit",
	Summary: "Generate procedural EVA spacesuit display stand, airlock suit locker, and heavy planetary exosuit GLBs (eva, locker, heavy)",
	Define:  msspDefine,
}

type msspOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Accent    string
	VisorOpen float64
	Segments  int
	Seed      int64
}

type msspReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Accent    string     `json:"accent"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	VisorOpen float64    `json:"visorOpen"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msspResult struct {
	clikit.Result
	msspReport
}

func msspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		accent    string
		visorOpen float64
		segments  int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msspDefaultStyle, "spacesuit `style`: eva, locker, or heavy")
	fs.Float64Var(&width, "width", msspDefaultWidth, "base or locker bay `width` in meters (0.6..4.0)")
	fs.Float64Var(&depth, "depth", msspDefaultDepth, "base or locker bay `depth` in meters (0.5..4.0)")
	fs.Float64Var(&height, "height", msspDefaultHeight, "overall rig `height` in meters (1.2..4.0)")
	fs.StringVar(&accent, "accent", msspDefaultAccent, "mission stripe `accent` palette: orange, blue, red, or gold")
	fs.Float64Var(&visorOpen, "visor-open", 0, "sun visor raise `fraction` in [0, 1]: 1 raises the gold EVA visor shield fully")
	fs.IntVar(&segments, "segments", msspDefaultSegments, "radial subdivision `segments` (8..48)")
	fs.Int64Var(&seed, "seed", msspDefaultSeed, "deterministic PRNG `seed` for hose routing and locker detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spacesuit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spacesuit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "eva", "locker", "heavy":
		default:
			return clikit.Usagef("-style must be eva, locker, or heavy, got %q", style)
		}

		accent = strings.ToLower(strings.TrimSpace(accent))
		switch accent {
		case "orange", "blue", "red", "gold":
		default:
			return clikit.Usagef("-accent must be orange, blue, red, or gold, got %q", accent)
		}

		if !msspIsFinite(width) || width < msspMinWidth || width > msspMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", msspMinWidth, msspMaxWidth, width)
		}
		if !msspIsFinite(depth) || depth < msspMinDepth || depth > msspMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", msspMinDepth, msspMaxDepth, depth)
		}
		if !msspIsFinite(height) || height < msspMinHeight || height > msspMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", msspMinHeight, msspMaxHeight, height)
		}
		if !msspIsFinite(visorOpen) || visorOpen < 0 || visorOpen > 1 {
			return clikit.Usagef("-visor-open must be in [0, 1], got %v", visorOpen)
		}
		if segments < msspMinSegments || segments > msspMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", msspMinSegments, msspMaxSegments, segments)
		}

		opts := msspOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Accent:    accent,
			VisorOpen: visorOpen,
			Segments:  segments,
			Seed:      seed,
		}

		rep, err := msspWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msspResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspacesuit"},
			msspReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, accent=%s, width=%.2f, depth=%.2f, height=%.2f, visorOpen=%g, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Accent, rep.Width, rep.Depth, rep.Height, rep.VisorOpen, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msspMaterials struct {
	fabric   *msspSubmesh
	visor    *msspSubmesh
	metal    *msspSubmesh
	rubber   *msspSubmesh
	accent   *msspSubmesh
	armor    *msspSubmesh
	emissive *msspSubmesh
}

func msspAllSubmeshes(mats *msspMaterials) []*msspSubmesh {
	return []*msspSubmesh{
		mats.fabric,
		mats.visor,
		mats.metal,
		mats.rubber,
		mats.accent,
		mats.armor,
		mats.emissive,
	}
}

func msspBuild(opts msspOptions) (*scenemodel.Built, msspReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msspDefaultStyle
	}
	switch style {
	case "eva", "locker", "heavy":
	default:
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: unsupported style %q", opts.Style)
	}

	accent := strings.ToLower(strings.TrimSpace(opts.Accent))
	if accent == "" {
		accent = msspDefaultAccent
	}
	switch accent {
	case "orange", "blue", "red", "gold":
	default:
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: unsupported accent %q", opts.Accent)
	}

	if !msspIsFinite(opts.Width) || opts.Width < msspMinWidth || opts.Width > msspMaxWidth {
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: width out of range: %v", opts.Width)
	}
	if !msspIsFinite(opts.Depth) || opts.Depth < msspMinDepth || opts.Depth > msspMaxDepth {
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: depth out of range: %v", opts.Depth)
	}
	if !msspIsFinite(opts.Height) || opts.Height < msspMinHeight || opts.Height > msspMaxHeight {
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: height out of range: %v", opts.Height)
	}
	if opts.Segments < msspMinSegments || opts.Segments > msspMaxSegments {
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: segments out of range: %d", opts.Segments)
	}

	mats := &msspMaterials{
		fabric:   &msspSubmesh{},
		visor:    &msspSubmesh{},
		metal:    &msspSubmesh{},
		rubber:   &msspSubmesh{},
		accent:   &msspSubmesh{},
		armor:    &msspSubmesh{},
		emissive: &msspSubmesh{},
	}
	rng := msspNewRNG(opts.Seed)

	switch style {
	case "eva":
		msspBuildEVAStand(mats, opts, rng)
	case "locker":
		msspBuildAirlockLocker(mats, opts, rng)
	case "heavy":
		msspBuildHeavyRig(mats, opts, rng)
	}

	msspGroundAssembly(mats)

	accentCol, emissiveCol := msspAccentPalette(accent)
	fabricCol := math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.95, W: 1.0}
	fabricRough := float32(0.76)
	armorCol := math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1.0}
	armorMetal := float32(0.45)
	armorRough := float32(0.46)
	if style == "heavy" {
		fabricCol = math3d.Vec4{X: 0.88, Y: 0.87, Z: 0.84, W: 1.0}
		fabricRough = 0.68
		armorCol = math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.47, W: 1.0}
		armorMetal = 0.35
		armorRough = 0.38
	}

	matDefs := []struct {
		sub *msspSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.fabric,
			mat: scenemodel.Material{
				Name:      "spacesuit_fabric",
				BaseColor: fabricCol,
				Roughness: fabricRough,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.visor,
			mat: scenemodel.Material{
				Name:               "spacesuit_visor",
				BaseColor:          math3d.Vec4{X: 0.91, Y: 0.71, Z: 0.21, W: 1.0},
				Roughness:          0.08,
				Metallic:           0.96,
				Clearcoat:          0.90,
				ClearcoatRoughness: 0.06,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "spacesuit_metal",
				BaseColor: math3d.Vec4{X: 0.71, Y: 0.74, Z: 0.78, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "spacesuit_rubber",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.16, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "spacesuit_accent",
				BaseColor: accentCol,
				Roughness: 0.42,
				Metallic:  0.14,
			},
		},
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "spacesuit_armor",
				BaseColor: armorCol,
				Roughness: armorRough,
				Metallic:  armorMetal,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "spacesuit_emissive",
				BaseColor: math3d.Vec4{X: emissiveCol.X, Y: emissiveCol.Y, Z: emissiveCol.Z, W: 1.0},
				Emissive:  emissiveCol,
				Roughness: 0.22,
				Metallic:  0.05,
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spacesuit")
	if err := root.AddChild(node); err != nil {
		return nil, msspReport{}, fmt.Errorf("gen mesh spacesuit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spacesuit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spacesuit",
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

	rep := msspReport{
		Style:     style,
		Accent:    accent,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		VisorOpen: opts.VisorOpen,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msspCleanVec3(bMin),
		BoundsMax: msspCleanVec3(bMax),
	}
	return built, rep, nil
}

func msspWriteGLB(outPath string, opts msspOptions) (msspReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msspReport{}, errors.New("gen mesh spacesuit: output path is required")
	}
	built, rep, err := msspBuild(opts)
	if err != nil {
		return msspReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msspReport{}, fmt.Errorf("gen mesh spacesuit: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msspReport{}, fmt.Errorf("gen mesh spacesuit: mkdir: %w", err)
	}
	if err := msspWriteFileAtomic(outPath, glbBytes); err != nil {
		return msspReport{}, fmt.Errorf("gen mesh spacesuit: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msspAccentPalette(accent string) (math3d.Vec4, math3d.Vec3) {
	switch accent {
	case "blue":
		return math3d.Vec4{X: 0.12, Y: 0.40, Z: 0.78, W: 1.0}, math3d.Vec3{X: 0.20, Y: 0.78, Z: 1.00}
	case "red":
		return math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.16, W: 1.0}, math3d.Vec3{X: 1.00, Y: 0.42, Z: 0.24}
	case "gold":
		return math3d.Vec4{X: 0.83, Y: 0.60, Z: 0.14, W: 1.0}, math3d.Vec3{X: 1.00, Y: 0.82, Z: 0.28}
	default: // orange
		return math3d.Vec4{X: 0.88, Y: 0.35, Z: 0.11, W: 1.0}, math3d.Vec3{X: 0.22, Y: 0.86, Z: 0.98}
	}
}

// msspBuildEVAStand constructs a classic pressurized EVA spacesuit mounted on a museum/airlock pedestal.
func msspBuildEVAStand(mats *msspMaterials, opts msspOptions, rng *msspRNG) {
	segs := opts.Segments
	pedH := 0.16 * (opts.Height / msspDefaultHeight)
	suitScale := (opts.Height - pedH) / 1.88

	pedR := math.Max(0.42*suitScale, math.Min(opts.Width, opts.Depth)*0.48)
	// Lower octagonal pedestal plinth.
	mats.armor.addPrismY(0, 0, 0, pedR, pedH*0.58, 8)
	// Upper chamfered display deck.
	mats.metal.addPrismY(0, pedH*0.58, 0, pedR*0.90, pedH*0.32, 8)
	mats.armor.addPrismY(0, pedH*0.90, 0, pedR*0.84, pedH*0.10, 8)
	// Recessed perimeter emissive halo ring.
	mats.emissive.addTorusY(0, pedH*0.58, 0, pedR*0.92, pedH*0.045, segs, 8)
	// Four anchor bolts around the plinth rim.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := math.Cos(ang) * pedR * 0.76
		bz := math.Sin(ang) * pedR * 0.76
		mats.metal.addCylinder([3]float64{bx, pedH * 0.90, bz}, [3]float64{bx, pedH * 1.06, bz}, 0.018*suitScale, 0.016*suitScale, 8)
	}

	// Rear vertical support stanchion holding the PLSS backpack on display.
	stanchionZ := -0.34 * suitScale
	stanchionTop := pedH + 1.24*suitScale
	mats.metal.addCylinder([3]float64{0, pedH, stanchionZ}, [3]float64{0, stanchionTop, stanchionZ}, 0.028*suitScale, 0.024*suitScale, segs)
	mats.armor.addBox(0, pedH+0.03*suitScale, stanchionZ, 0.14*suitScale, 0.06*suitScale, 0.14*suitScale)
	// Support bracket into PLSS lower frame.
	mats.metal.addBox(0, stanchionTop, stanchionZ+0.06*suitScale, 0.16*suitScale, 0.05*suitScale, 0.14*suitScale)

	// Front museum/airlock specification lectern plaque.
	plaqueZ := pedR * 0.80
	plaqueH := pedH + 0.34*suitScale
	mats.metal.addCylinder([3]float64{0, pedH * 0.85, plaqueZ}, [3]float64{0, plaqueH, plaqueZ}, 0.016*suitScale, 0.014*suitScale, 10)
	mats.armor.addRotatedBox(0, plaqueH+0.02*suitScale, plaqueZ+0.01*suitScale, 0.24*suitScale, 0.025*suitScale, 0.15*suitScale, 0, -0.45)
	mats.emissive.addRotatedBox(0, plaqueH+0.035*suitScale, plaqueZ+0.018*suitScale, 0.19*suitScale, 0.008*suitScale, 0.09*suitScale, 0, -0.45)

	// Mounted EVA spacesuit.
	msspBuildSpacesuit(mats, msspSuitConfig{
		baseY:     pedH,
		scale:     suitScale,
		heavy:     false,
		visorOpen: opts.VisorOpen,
		segs:      segs,
		rng:       rng,
	})
}

// msspBuildAirlockLocker constructs a starship airlock open-bay suit locker housing a docked spacesuit.
func msspBuildAirlockLocker(mats *msspMaterials, opts msspOptions, rng *msspRNG) {
	segs := opts.Segments
	floorH := 0.08 * (opts.Height / msspDefaultHeight)
	canopyH := 0.16 * (opts.Height / msspDefaultHeight)
	innerH := opts.Height - floorH - canopyH
	suitScale := (innerH - 0.14) / 1.88
	if suitScale < 0.55 {
		suitScale = 0.55
	}

	bayW := math.Max(opts.Width, 1.08*suitScale)
	bayD := math.Max(opts.Depth, 0.88*suitScale)
	halfW := bayW * 0.5
	halfD := bayD * 0.5
	wallT := 0.055 * suitScale

	// Grounded airlock deck plate with anti-slip grate ribs.
	mats.armor.addBox(0, floorH*0.5, 0, bayW, floorH, bayD)
	grateCount := 5
	for i := 0; i < grateCount; i++ {
		z := -halfD*0.65 + float64(i)*((bayD*0.65)/float64(grateCount-1))
		mats.metal.addBox(0, floorH+0.006, z, bayW-wallT*2.6, 0.012, 0.024)
	}
	// Front threshold accent safety bars.
	stripeCount := 5
	stripeW := (bayW - wallT*2) / float64(stripeCount*2)
	for i := 0; i < stripeCount; i++ {
		sx := -halfW + wallT + stripeW*(float64(i*2)+0.5)
		mats.accent.addBox(sx, floorH+0.005, halfD-0.04, stripeW*0.85, 0.010, 0.05)
	}

	// Back bulkhead wall with recessed vertical reinforcement ribs.
	backZ := -halfD + wallT*0.5
	mats.armor.addBox(0, floorH+innerH*0.5, backZ, bayW, innerH, wallT)
	for _, rx := range []float64{-halfW * 0.55, 0, halfW * 0.55} {
		mats.metal.addBox(rx, floorH+innerH*0.5, backZ+wallT*0.5+0.015, 0.04*suitScale, innerH-0.08, 0.03)
	}

	// Side walls (open front bay) with structural corner stanchions.
	for _, side := range []float64{-1, 1} {
		wx := side * (halfW - wallT*0.5)
		mats.armor.addBox(wx, floorH+innerH*0.5, -0.02*bayD, wallT, innerH, bayD*0.92)
		// Front structural corner pillar.
		mats.metal.addBox(side*(halfW-wallT*0.4), floorH+innerH*0.5, halfD-wallT*0.5, wallT*1.1, innerH, wallT*1.1)
		// Vertical emissive status strip on the inner front pillar face.
		mats.emissive.addBox(side*(halfW-wallT*1.05), floorH+innerH*0.54, halfD-wallT*0.45, 0.014, innerH*0.64, 0.022)
		// Accent header badge on pillar.
		mats.accent.addBox(side*(halfW-wallT*0.4), floorH+innerH*0.88, halfD+0.006, wallT*0.8, 0.09*suitScale, 0.014)
	}

	// Overhead charging gantry & canopy header.
	canopyY := floorH + innerH + canopyH*0.5
	mats.armor.addBox(0, canopyY, 0.02*bayD, bayW+0.04, canopyH, bayD+0.06)
	mats.metal.addBox(0, floorH+innerH+0.015, halfD+0.02, bayW+0.06, 0.035, 0.06)
	// Overhead LED work-light bar.
	mats.emissive.addBox(0, floorH+innerH-0.012, halfD*0.35, bayW*0.62, 0.020, 0.055)
	// Overhead charging gantry docking arm reaching down to the suit PLSS top port.
	gantryZ := -0.22 * suitScale
	gantryBot := floorH + 1.50*suitScale
	mats.metal.addBox(0, floorH+innerH-0.05, gantryZ, 0.22*suitScale, 0.08, 0.16*suitScale)
	mats.metal.addCylinder([3]float64{0, floorH + innerH - 0.06, gantryZ}, [3]float64{0, gantryBot, gantryZ}, 0.026*suitScale, 0.022*suitScale, segs)
	mats.rubber.addCylinder([3]float64{0, gantryBot, gantryZ}, [3]float64{0, gantryBot - 0.05*suitScale, gantryZ}, 0.032*suitScale, 0.028*suitScale, segs)
	mats.emissive.addTorusY(0, gantryBot, gantryZ, 0.030*suitScale, 0.006*suitScale, segs, 6)

	// Right inner wall: cantilevered helmet/equipment shelf with spare comms canister & visor case.
	rightInnerX := halfW - wallT - 0.01
	shelfY := floorH + 1.28*suitScale
	shelfW := 0.20 * suitScale
	shelfD := 0.34 * suitScale
	mats.metal.addBox(rightInnerX-shelfW*0.5, shelfY, -0.02*bayD, shelfW, 0.022, shelfD)
	// Shelf diagonal support brackets.
	mats.metal.addCylinder(
		[3]float64{rightInnerX, shelfY - 0.12*suitScale, -0.10 * bayD},
		[3]float64{rightInnerX - shelfW*0.8, shelfY - 0.01, -0.10 * bayD},
		0.010, 0.010, 8,
	)
	mats.metal.addCylinder(
		[3]float64{rightInnerX, shelfY - 0.12*suitScale, 0.06 * bayD},
		[3]float64{rightInnerX - shelfW*0.8, shelfY - 0.01, 0.06 * bayD},
		0.010, 0.010, 8,
	)
	// Spare helmet dome / pressurized canister resting on the side shelf.
	mats.fabric.addUVSphere(rightInnerX-shelfW*0.52, shelfY+0.09*suitScale, -0.04*bayD, 0.082*suitScale, 0.082*suitScale, 0.082*suitScale, segs, segs/2)
	mats.visor.addVisorDome(rightInnerX-shelfW*0.52, shelfY+0.09*suitScale, -0.04*bayD, 0.085*suitScale, 0.085*suitScale, 0.085*suitScale, segs, segs/2, 0)
	mats.metal.addTorusY(rightInnerX-shelfW*0.52, shelfY+0.02*suitScale, -0.04*bayD, 0.072*suitScale, 0.012*suitScale, segs, 6)

	// Left inner wall: EVA tool rack (rail + hanging tether reel, torque wrench, core sampler).
	leftInnerX := -halfW + wallT + 0.01
	rackY := floorH + 1.16*suitScale
	mats.metal.addBox(leftInnerX+0.015, rackY, 0, 0.022, 0.045, bayD*0.58)
	toolZOff := (rng.float64() - 0.5) * 0.04 * suitScale
	// Tool 1: EVA tether reel.
	mats.armor.addCylinder(
		[3]float64{leftInnerX + 0.015, rackY - 0.10*suitScale, -0.14*suitScale + toolZOff},
		[3]float64{leftInnerX + 0.065*suitScale, rackY - 0.10*suitScale, -0.14*suitScale + toolZOff},
		0.055*suitScale, 0.055*suitScale, segs,
	)
	mats.accent.addCylinder(
		[3]float64{leftInnerX + 0.065*suitScale, rackY - 0.10*suitScale, -0.14*suitScale + toolZOff},
		[3]float64{leftInnerX + 0.078*suitScale, rackY - 0.10*suitScale, -0.14*suitScale + toolZOff},
		0.032*suitScale, 0.032*suitScale, segs,
	)
	// Tool 2: EVA power torque driver.
	mats.metal.addCylinder(
		[3]float64{leftInnerX + 0.035*suitScale, rackY - 0.04*suitScale, 0.02*suitScale + toolZOff},
		[3]float64{leftInnerX + 0.035*suitScale, rackY - 0.24*suitScale, 0.02*suitScale + toolZOff},
		0.014*suitScale, 0.014*suitScale, 10,
	)
	mats.accent.addBox(leftInnerX+0.04*suitScale, rackY-0.18*suitScale, 0.06*suitScale+toolZOff, 0.028*suitScale, 0.07*suitScale, 0.04*suitScale)
	// Tool 3: Planetary core sample tube.
	mats.metal.addCylinder(
		[3]float64{leftInnerX + 0.035*suitScale, rackY - 0.03*suitScale, 0.16*suitScale + toolZOff},
		[3]float64{leftInnerX + 0.035*suitScale, rackY - 0.30*suitScale, 0.16*suitScale + toolZOff},
		0.018*suitScale, 0.018*suitScale, 12,
	)

	// Umbilical coolant hose from left wall manifold looping to suit waist/chest port.
	manifoldY := floorH + 0.88*suitScale
	manifoldZ := -0.18 * suitScale
	mats.metal.addBox(leftInnerX+0.03*suitScale, manifoldY, manifoldZ, 0.06*suitScale, 0.12*suitScale, 0.12*suitScale)
	mats.emissive.addBox(leftInnerX+0.062*suitScale, manifoldY+0.025*suitScale, manifoldZ, 0.008, 0.022*suitScale, 0.05*suitScale)
	hoseSag := (0.06 + rng.float64()*0.05) * suitScale
	hosePts := [][3]float64{
		{leftInnerX + 0.06*suitScale, manifoldY - 0.02*suitScale, manifoldZ + 0.02*suitScale},
		{leftInnerX + 0.16*suitScale, manifoldY - 0.10*suitScale - hoseSag, manifoldZ + 0.12*suitScale},
		{-0.26 * suitScale, floorH + 0.78*suitScale - hoseSag, 0.08 * suitScale},
		{-0.16 * suitScale, floorH + 0.96*suitScale, 0.18 * suitScale},
		{-0.08 * suitScale, floorH + 1.12*suitScale, 0.21 * suitScale},
	}
	mats.rubber.addTubePath(hosePts, 0.018*suitScale, math.Max(8, float64(segs/2)))

	// Docked EVA spacesuit centered in the locker bay.
	msspBuildSpacesuit(mats, msspSuitConfig{
		baseY:     floorH,
		scale:     suitScale,
		heavy:     false,
		visorOpen: opts.VisorOpen,
		segs:      segs,
		rng:       rng,
	})
}

// msspBuildHeavyRig constructs an armored planetary surface exosuit on a rugged charging pad.
func msspBuildHeavyRig(mats *msspMaterials, opts msspOptions, rng *msspRNG) {
	segs := opts.Segments
	padH := 0.12 * (opts.Height / msspDefaultHeight)
	suitScale := (opts.Height - padH) / 1.92

	padW := math.Max(opts.Width, 0.92*suitScale)
	padD := math.Max(opts.Depth, 0.86*suitScale)

	// Rugged beveled heavy planetary deck pad.
	mats.armor.addBox(0, padH*0.35, 0, padW, padH*0.70, padD)
	mats.metal.addBox(0, padH*0.82, 0, padW*0.88, padH*0.24, padD*0.88)
	mats.armor.addBox(0, padH*0.96, 0, padW*0.78, padH*0.08, padD*0.78)

	// Four corner tie-down cleats & glowing pad docking beacons.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * padW * 0.43
			cz := sz * padD * 0.43
			mats.metal.addBox(cx, padH*0.78, cz, 0.08*suitScale, padH*0.36, 0.08*suitScale)
			mats.emissive.addBox(cx, padH*0.98, cz, 0.045*suitScale, 0.018, 0.045*suitScale)
		}
	}
	// Front hazard accent trim.
	mats.accent.addBox(0, padH*0.50, padD*0.5+0.008, padW*0.72, padH*0.26, 0.016)
	mats.accent.addBox(0, padH*0.50, -padD*0.5-0.008, padW*0.72, padH*0.26, 0.016)

	// Armored planetary surface exosuit.
	msspBuildSpacesuit(mats, msspSuitConfig{
		baseY:     padH,
		scale:     suitScale,
		heavy:     true,
		visorOpen: opts.VisorOpen,
		segs:      segs,
		rng:       rng,
	})
}

type msspSuitConfig struct {
	baseY     float64
	scale     float64
	heavy     bool
	visorOpen float64
	segs      int
	rng       *msspRNG
}

// msspBuildSpacesuit constructs the full humanoid pressurized EVA or heavy armored exosuit
// standing on cfg.baseY facing +Z.
func msspBuildSpacesuit(mats *msspMaterials, cfg msspSuitConfig) {
	s := cfg.scale
	y0 := cfg.baseY
	segs := cfg.segs
	armSegs := segs
	if armSegs > 24 {
		armSegs = 24
	}

	// --- 1. Boots & Legs ---
	legX := 0.135 * s
	for _, side := range []float64{-1, 1} {
		lx := side * legX

		// Heavy lugged rubber boot sole.
		soleH := 0.042 * s
		mats.rubber.addBox(lx, y0+soleH*0.5, 0.032*s, 0.135*s, soleH, 0.285*s)
		// Lug treads along sole edge.
		for k := -2; k <= 2; k++ {
			mats.rubber.addBox(lx, y0+0.010*s, (0.032+float64(k)*0.052)*s, 0.145*s, 0.020*s, 0.022*s)
		}

		// Boot upper & rounded reinforced toe cap.
		bootTop := y0 + 0.21*s
		mats.fabric.addBox(lx, y0+soleH+0.048*s, 0.025*s, 0.125*s, 0.096*s, 0.245*s)
		mats.rubber.addUVSphere(lx, y0+soleH+0.038*s, 0.138*s, 0.062*s, 0.042*s, 0.048*s, armSegs, armSegs/2)
		mats.fabric.addCylinder([3]float64{lx, y0 + soleH + 0.06*s, 0}, [3]float64{lx, bootTop, 0}, 0.072*s, 0.070*s, armSegs)
		// Ankle lock ring & accent strap.
		mats.metal.addTorusY(lx, bootTop, 0, 0.073*s, 0.011*s, armSegs, 6)
		mats.accent.addBox(lx, y0+soleH+0.095*s, 0.072*s, 0.130*s, 0.022*s, 0.030*s)

		// Lower leg (shin) pressurized cylinder.
		kneeY := y0 + 0.50*s
		mats.fabric.addCylinder([3]float64{lx, bootTop, 0}, [3]float64{lx, kneeY - 0.04*s, 0}, 0.070*s, 0.084*s, armSegs)

		// Corrugated rubber knee bellows (3 rings) + knee joint sphere.
		mats.rubber.addUVSphere(lx, kneeY, 0.005*s, 0.078*s, 0.065*s, 0.082*s, armSegs, armSegs/2)
		for k := -1; k <= 1; k++ {
			mats.rubber.addTorusY(lx, kneeY+float64(k)*0.024*s, 0.004*s, 0.082*s, 0.012*s, armSegs, 6)
		}

		// Upper leg (thigh) pressurized cylinder.
		hipY := y0 + 0.88*s
		mats.fabric.addCylinder([3]float64{lx, kneeY + 0.04*s, 0}, [3]float64{lx * 0.92, hipY, 0}, 0.086*s, 0.106*s, armSegs)
		// Mission accent band around mid-thigh.
		mats.accent.addTorusY(lx*0.96, y0+0.69*s, 0, 0.097*s, 0.011*s, armSegs, 6)

		// Utility cargo pocket on outer right thigh (side < 0).
		if side < 0 {
			mats.fabric.addBox(lx-0.102*s, y0+0.68*s, 0.01*s, 0.036*s, 0.13*s, 0.10*s)
			mats.accent.addBox(lx-0.121*s, y0+0.72*s, 0.01*s, 0.008*s, 0.022*s, 0.085*s)
		}

		// Heavy planetary exosuit leg armor: shin greaves, articulated knee guards, hydraulic outer braces.
		if cfg.heavy {
			mats.armor.addBox(lx, y0+0.34*s, 0.068*s, 0.125*s, 0.22*s, 0.050*s)
			mats.armor.addRotatedBox(lx, kneeY+0.01*s, 0.092*s, 0.122*s, 0.115*s, 0.048*s, 0, -0.18)
			mats.metal.addCylinder([3]float64{lx + side*0.098*s, bootTop, 0}, [3]float64{lx + side*0.108*s, kneeY, 0}, 0.014*s, 0.014*s, 10)
			mats.metal.addCylinder([3]float64{lx + side*0.108*s, kneeY, 0}, [3]float64{lx + side*0.116*s, hipY - 0.02*s, 0}, 0.015*s, 0.015*s, 10)
			mats.metal.addUVSphere(lx+side*0.108*s, kneeY, 0, 0.026*s, 0.026*s, 0.026*s, 10, 6)
			// Armored thigh plate.
			mats.armor.addBox(lx+side*0.082*s, y0+0.71*s, 0.02*s, 0.055*s, 0.21*s, 0.145*s)
		}
	}

	// --- 2. Pelvis & Waist Disconnect Bearing Ring ---
	pelvisY := y0 + 0.90*s
	mats.fabric.addUVSphere(0, pelvisY, 0, 0.215*s, 0.125*s, 0.155*s, segs, segs/2)
	mats.rubber.addTorusY(0, y0+0.93*s, 0, 0.195*s, 0.018*s, segs, 6)
	// Anodized aluminum waist bearing ring.
	waistY := y0 + 0.98*s
	mats.metal.addTorusY(0, waistY, 0, 0.205*s, 0.020*s, segs, 8)
	// Waist latching clamps.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		mats.metal.addBox(math.Cos(ang)*0.215*s, waistY, math.Sin(ang)*0.165*s, 0.032*s, 0.044*s, 0.032*s)
	}

	// --- 3. Hard Upper Torso (HUT) & Chest DCM ---
	torsoBot := waistY
	torsoTop := y0 + 1.46*s
	// Main sculpted torso volume (slightly wider across shoulders than waist).
	mats.fabric.addUVSphere(0, y0+1.22*s, 0, 0.245*s, 0.255*s, 0.175*s, segs, segs/2)
	mats.fabric.addBox(0, y0+1.24*s, 0, 0.42*s, 0.36*s, 0.25*s)
	// Upper chest accent stripe.
	mats.accent.addBox(0, y0+1.37*s, 0.132*s, 0.30*s, 0.028*s, 0.018*s)

	// Chest Life-Support Display & Control Module (DCM).
	dcmY := y0 + 1.19*s
	dcmZ := 0.175 * s
	mats.armor.addBox(0, dcmY, dcmZ, 0.22*s, 0.17*s, 0.095*s)
	mats.metal.addBox(0, dcmY+0.02*s, dcmZ+0.046*s, 0.19*s, 0.11*s, 0.014*s)
	// Illuminated telemetry readout screen on DCM.
	mats.emissive.addBox(-0.032*s, dcmY+0.025*s, dcmZ+0.055*s, 0.088*s, 0.052*s, 0.008*s)
	// Status indicator LEDs & rotary control dials.
	for k := 0; k < 3; k++ {
		ky := dcmY + (0.045-float64(k)*0.024)*s
		mats.emissive.addBox(0.055*s, ky, dcmZ+0.055*s, 0.026*s, 0.010*s, 0.008*s)
	}
	mats.accent.addCylinder([3]float64{-0.055 * s, dcmY - 0.048*s, dcmZ + 0.045*s}, [3]float64{-0.055 * s, dcmY - 0.048*s, dcmZ + 0.068*s}, 0.016*s, 0.014*s, 10)
	mats.metal.addCylinder([3]float64{0.015 * s, dcmY - 0.048*s, dcmZ + 0.045*s}, [3]float64{0.015 * s, dcmY - 0.048*s, dcmZ + 0.066*s}, 0.014*s, 0.012*s, 10)
	// Quick-disconnect umbilical ports underneath DCM.
	mats.metal.addCylinder([3]float64{-0.06 * s, dcmY - 0.085*s, dcmZ}, [3]float64{-0.06 * s, dcmY - 0.12*s, dcmZ}, 0.018*s, 0.016*s, 10)
	mats.metal.addCylinder([3]float64{0.06 * s, dcmY - 0.085*s, dcmZ}, [3]float64{0.06 * s, dcmY - 0.12*s, dcmZ}, 0.018*s, 0.016*s, 10)

	// Heavy ceramic chest & collar armor plates.
	if cfg.heavy {
		mats.armor.addRotatedBox(0, y0+1.34*s, 0.145*s, 0.44*s, 0.15*s, 0.075*s, 0, 0.14)
		mats.armor.addBox(0, y0+1.06*s, 0.140*s, 0.34*s, 0.12*s, 0.065*s)
		// Armored neck collar shroud.
		mats.armor.addTorusY(0, torsoTop+0.02*s, -0.02*s, 0.175*s, 0.035*s, segs, 8)
		// Dorsal shoulder yoke.
		mats.armor.addBox(0, torsoTop-0.01*s, -0.04*s, 0.50*s, 0.07*s, 0.24*s)
	}

	// --- 4. Shoulders, Arms, Elbows & Pressurized Gloves ---
	shoulderY := y0 + 1.38*s
	for _, side := range []float64{-1, 1} {
		shX := side * 0.245 * s
		elX := side * 0.325 * s
		elY := y0 + 1.10*s
		wrX := side * 0.375 * s
		wrY := y0 + 0.84*s
		wrZ := 0.045 * s

		// Scye (shoulder) anodized bearing ring + rubber shoulder bellows.
		mats.metal.addUVSphere(shX, shoulderY, 0, 0.095*s, 0.090*s, 0.095*s, armSegs, armSegs/2)
		mats.rubber.addCylinder([3]float64{shX, shoulderY, 0}, [3]float64{shX + side*0.03*s, shoulderY - 0.05*s, 0}, 0.084*s, 0.076*s, armSegs)

		// Upper arm pressurized cylinder.
		mats.fabric.addCylinder([3]float64{shX + side*0.02*s, shoulderY - 0.03*s, 0}, [3]float64{elX, elY + 0.02*s, 0.01 * s}, 0.074*s, 0.066*s, armSegs)
		// Mission commander accent stripe on upper arm.
		midArmX := (shX + side*0.02*s + elX) * 0.5
		midArmY := (shoulderY - 0.03*s + elY + 0.02*s) * 0.5
		mats.accent.addCylinder([3]float64{midArmX - side*0.008*s, midArmY + 0.024*s, 0.004 * s}, [3]float64{midArmX + side*0.008*s, midArmY - 0.024*s, 0.006 * s}, 0.074*s, 0.072*s, armSegs)

		// Corrugated rubber elbow bellows.
		mats.rubber.addUVSphere(elX, elY, 0.01*s, 0.064*s, 0.058*s, 0.064*s, armSegs, armSegs/2)
		mats.metal.addTorusY(elX, elY-0.02*s, 0.012*s, 0.064*s, 0.009*s, armSegs, 6)

		// Forearm pressurized cylinder.
		mats.fabric.addCylinder([3]float64{elX, elY - 0.02*s, 0.012 * s}, [3]float64{wrX, wrY, wrZ}, 0.063*s, 0.052*s, armSegs)
		// Anodized wrist disconnect ring.
		mats.metal.addTorusY(wrX, wrY, wrZ, 0.055*s, 0.011*s, armSegs, 6)

		// Left forearm wrist checklist / mini-HUD display (side > 0).
		if side > 0 {
			mats.armor.addBox(wrX+0.035*s, wrY+0.07*s, wrZ+0.025*s, 0.035*s, 0.085*s, 0.055*s)
			mats.emissive.addBox(wrX+0.054*s, wrY+0.07*s, wrZ+0.025*s, 0.008*s, 0.055*s, 0.036*s)
		}

		// Pressurized EVA glove.
		handY := wrY - 0.065*s
		mats.fabric.addBox(wrX, handY, wrZ+0.008*s, 0.056*s, 0.095*s, 0.078*s)
		mats.rubber.addBox(wrX-side*0.018*s, handY-0.01*s, wrZ+0.015*s, 0.028*s, 0.082*s, 0.062*s)
		// Thumb.
		mats.rubber.addCylinder([3]float64{wrX - side*0.015*s, handY + 0.01*s, wrZ + 0.038*s}, [3]float64{wrX - side*0.032*s, handY - 0.035*s, wrZ + 0.062*s}, 0.016*s, 0.013*s, 8)

		// Heavy armored shoulder pauldrons & elbow guards.
		if cfg.heavy {
			mats.armor.addRotatedBox(shX+side*0.055*s, shoulderY+0.045*s, 0, 0.145*s, 0.13*s, 0.195*s, 0, side*0.22)
			mats.accent.addBox(shX+side*0.128*s, shoulderY+0.055*s, 0, 0.012*s, 0.045*s, 0.15*s)
			mats.armor.addBox(elX+side*0.052*s, elY, -0.018*s, 0.052*s, 0.095*s, 0.095*s)
		}
	}

	// --- 5. Neck Ring & Spherical Gold-Visor Helmet ---
	neckY := torsoTop + 0.01*s
	mats.metal.addTorusY(0, neckY, 0, 0.142*s, 0.020*s, segs, 8)
	mats.rubber.addCylinder([3]float64{0, neckY - 0.02*s, 0}, [3]float64{0, neckY + 0.04*s, 0}, 0.132*s, 0.134*s, segs)

	helmetY := y0 + 1.65*s
	helmetR := 0.168 * s
	// Inner dark pressure helmet bubble (visible when visor is raised).
	mats.armor.addUVSphere(0, helmetY, 0.008*s, helmetR*0.90, helmetR*0.94, helmetR*0.90, segs, segs/2)
	// Outer white Extravehicular Visor Assembly (EVVA) protective rear/top shell.
	mats.fabric.addUVSphere(0, helmetY+0.006*s, -0.018*s, helmetR*1.02, helmetR*1.02, helmetR*0.98, segs, segs/2)
	// Top helmet ridge / visor hinge housing.
	mats.fabric.addBox(0, helmetY+helmetR*0.96, -0.01*s, 0.11*s, 0.042*s, 0.18*s)
	mats.accent.addBox(0, helmetY+helmetR*1.05, -0.01*s, 0.042*s, 0.016*s, 0.16*s)

	// Spherical gold-coated sun visor, tilted up by the -visor-open fraction.
	visorTilt := 0.0
	if cfg.visorOpen > 0 {
		visorTilt = -0.92 * cfg.visorOpen
	}
	mats.visor.addVisorDome(0, helmetY, 0.018*s, helmetR*0.99, helmetR*0.98, helmetR*0.99, segs, segs/2, visorTilt)

	// Side helmet comm pods & twin headlamps.
	for _, side := range []float64{-1, 1} {
		podX := side * (helmetR * 1.03)
		mats.metal.addCylinder([3]float64{podX - side*0.02*s, helmetY, 0}, [3]float64{podX + side*0.025*s, helmetY, 0}, 0.046*s, 0.040*s, 12)
		// Helmet headlamp pod.
		lampY := helmetY + 0.042*s
		lampR := 0.022 * s
		if cfg.heavy {
			lampR = 0.030 * s
		}
		mats.metal.addCylinder([3]float64{podX + side*0.01*s, lampY, -0.02 * s}, [3]float64{podX + side*0.01*s, lampY, 0.055 * s}, lampR, lampR*1.08, 12)
		mats.emissive.addCylinder([3]float64{podX + side*0.01*s, lampY, 0.055 * s}, [3]float64{podX + side*0.01*s, lampY, 0.066 * s}, lampR*0.86, lampR*0.86, 12)
	}
	// Heavy exosuit protective roll-bar over helmet crown.
	if cfg.heavy {
		rollPts := [][3]float64{
			{-helmetR * 1.12, helmetY - 0.02*s, 0},
			{-helmetR * 1.02, helmetY + helmetR*1.08, 0},
			{0, helmetY + helmetR*1.26, 0},
			{helmetR * 1.02, helmetY + helmetR*1.08, 0},
			{helmetR * 1.12, helmetY - 0.02*s, 0},
		}
		mats.metal.addTubePath(rollPts, 0.016*s, 10)
	}

	// --- 6. PLSS Backpack, Twin Oxygen Tanks & Umbilical Hoses ---
	plssZ := -0.255 * s
	plssY := y0 + 1.25*s
	plssW := 0.36 * s
	plssH := 0.52 * s
	plssD := 0.19 * s
	if cfg.heavy {
		plssW = 0.42 * s
		plssH = 0.56 * s
		plssD = 0.22 * s
	}
	mats.fabric.addBox(0, plssY, plssZ, plssW, plssH, plssD)
	// Outer anodized frame rails on PLSS.
	mats.metal.addBox(0, plssY+plssH*0.48, plssZ-plssD*0.5, plssW+0.02*s, 0.03*s, 0.03*s)
	mats.metal.addBox(0, plssY-plssH*0.48, plssZ-plssD*0.5, plssW+0.02*s, 0.03*s, 0.03*s)
	// Rear radiator grille & status beacon.
	mats.armor.addBox(0, plssY+0.05*s, plssZ-plssD*0.5-0.012*s, plssW*0.64, plssH*0.44, 0.024*s)
	mats.accent.addBox(0, plssY+plssH*0.36, plssZ-plssD*0.5-0.016*s, plssW*0.72, 0.036*s, 0.018*s)
	mats.emissive.addBox(0, plssY+plssH*0.5+0.018*s, plssZ-0.02*s, 0.06*s, 0.024*s, 0.04*s)

	// Twin primary oxygen tanks strapped to the back/sides of the PLSS.
	for _, side := range []float64{-1, 1} {
		tx := side * (plssW * 0.34)
		tz := plssZ - plssD*0.5 - 0.055*s
		tBot := plssY - plssH*0.40
		tTop := plssY + plssH*0.32
		tR := 0.058 * s
		mats.metal.addCylinder([3]float64{tx, tBot, tz}, [3]float64{tx, tTop, tz}, tR, tR, armSegs)
		mats.metal.addUVSphere(tx, tTop, tz, tR, tR*0.85, tR, armSegs, armSegs/2)
		mats.metal.addUVSphere(tx, tBot, tz, tR, tR*0.85, tR, armSegs, armSegs/2)
		// Tank retaining bands.
		mats.accent.addTorusY(tx, tBot+0.08*s, tz, tR*1.04, 0.008*s, armSegs, 6)
		mats.accent.addTorusY(tx, tTop-0.08*s, tz, tR*1.04, 0.008*s, armSegs, 6)
	}

	// VHF comm antenna whip on top right of PLSS.
	antX := -plssW * 0.38
	antBaseY := plssY + plssH*0.5
	mats.metal.addCylinder([3]float64{antX, antBaseY, plssZ}, [3]float64{antX, antBaseY + 0.28*s, plssZ - 0.02*s}, 0.010*s, 0.004*s, 8)
	mats.accent.addUVSphere(antX, antBaseY+0.28*s, plssZ-0.02*s, 0.010*s, 0.010*s, 0.010*s, 8, 6)

	// Curved rubber life-support umbilical hoses looping from PLSS bottom to front DCM ports.
	for _, side := range []float64{-1, 1} {
		jitter := (cfg.rng.float64() - 0.5) * 0.012 * s
		pts := [][3]float64{
			{side * 0.13 * s, plssY - plssH*0.46, plssZ + 0.03*s},
			{side * 0.23 * s, torsoBot + 0.02*s + jitter, -0.06 * s},
			{side * 0.21 * s, torsoBot + 0.04*s, 0.12 * s},
			{side * 0.06 * s, dcmY - 0.11*s, dcmZ},
		}
		mats.rubber.addTubePath(pts, 0.016*s, 8)
	}

	// Heavy exosuit thruster pack nozzles & heat-sink fins.
	if cfg.heavy {
		for _, side := range []float64{-1, 1} {
			nx := side * (plssW * 0.38)
			nz := plssZ - plssD*0.30
			nTop := plssY - plssH*0.48
			nBot := nTop - 0.16*s
			mats.metal.addCylinder([3]float64{nx, nTop, nz}, [3]float64{nx + side*0.03*s, nBot, nz - 0.05*s}, 0.036*s, 0.064*s, armSegs)
			mats.emissive.addCylinder([3]float64{nx + side*0.025*s, nBot + 0.02*s, nz - 0.042*s}, [3]float64{nx + side*0.03*s, nBot, nz - 0.05*s}, 0.042*s, 0.048*s, armSegs)
			// Upper thruster stabilizer pods.
			mats.armor.addBox(side*(plssW*0.56), plssY+plssH*0.26, plssZ, 0.08*s, 0.22*s, 0.14*s)
		}
	}
}

func msspGroundAssembly(mats *msspMaterials) {
	minY := math.Inf(1)
	subs := msspAllSubmeshes(mats)
	for _, sub := range subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, sub := range subs {
		for i := range sub.positions {
			sub.positions[i].Y += dy
		}
	}
}

// msspSubmesh accumulates indexed triangles with unit normals and UVs.
type msspSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msspSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msspNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msspSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msspSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *msspSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0)
}

func (m *msspSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, yaw, pitch float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	rot := func(x, y, z float64) [3]float64 {
		// Pitch around X, then yaw around Y.
		y1 := y*cp - z*sp
		z1 := y*sp + z*cp
		x2 := x*cyaw + z1*syaw
		z2 := -x*syaw + z1*cyaw
		return [3]float64{x2, y1, z2}
	}
	pt := func(x, y, z float64) [3]float64 {
		r := rot(x, y, z)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}

	p0 := pt(-hx, -hy, -hz)
	p1 := pt(hx, -hy, -hz)
	p2 := pt(hx, hy, -hz)
	p3 := pt(-hx, hy, -hz)
	p4 := pt(-hx, -hy, hz)
	p5 := pt(hx, -hy, hz)
	p6 := pt(hx, hy, hz)
	p7 := pt(-hx, hy, hz)

	m.addQuad(p7, p6, p2, p3, rot(0, 1, 0))
	m.addQuad(p0, p1, p5, p4, rot(0, -1, 0))
	m.addQuad(p4, p5, p6, p7, rot(0, 0, 1))
	m.addQuad(p1, p0, p3, p2, rot(0, 0, -1))
	m.addQuad(p5, p1, p2, p6, rot(1, 0, 0))
	m.addQuad(p0, p4, p7, p3, rot(-1, 0, 0))
}

func (m *msspSubmesh) addPrismY(cx, baseY, cz, radius, height float64, sides int) {
	m.addCylinder([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, radius, sides)
}

// addCylinder adds a capped frustum/cylinder between p0 (radius r0) and p1 (radius r1).
func (m *msspSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := msspNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := msspNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, uFrac, 0)
		ring1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if r0 > 1e-6 {
		botCenter := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		botRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			botRing[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(botCenter, botRing[next], botRing[i])
		}
	}

	if r1 > 1e-6 {
		topCenter := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		topRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			topRing[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(topCenter, topRing[i], topRing[next])
		}
	}
}

// addTorusY adds a torus centered at (cx, cy, cz) lying in the horizontal XZ plane.
func (m *msspSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	stride := minorSegs + 1
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		uFrac := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * uFrac
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			vFrac := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * vFrac
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			m.addVertex(px, py, pz, nx, ny, nz, uFrac, vFrac)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i*stride+j)
			b := base + uint32((i+1)*stride+j)
			c := base + uint32((i+1)*stride+j+1)
			d := base + uint32(i*stride+j+1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// addUVSphere adds an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *msspSubmesh) addUVSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	stride := slices + 1
	base := uint32(len(m.positions))
	for j := 0; j <= stacks; j++ {
		vFrac := float64(j) / float64(stacks)
		phi := math.Pi * vFrac
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for i := 0; i <= slices; i++ {
			uFrac := float64(i) / float64(slices)
			theta := 2.0 * math.Pi * uFrac
			ux := sp * math.Cos(theta)
			uy := cp
			uz := sp * math.Sin(theta)
			nx, ny, nz := msspNormalize3(ux/rx, uy/ry, uz/rz)
			m.addVertex(cx+ux*rx, cy+uy*ry, cz+uz*rz, nx, ny, nz, uFrac, vFrac)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j*stride+i)
			b := base + uint32((j+1)*stride+i)
			c := base + uint32((j+1)*stride+i+1)
			d := base + uint32(j*stride+i+1)
			if j != 0 {
				m.addTri(a, d, b)
			}
			if j != stacks-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// addVisorDome builds the curved gold front EVA sun-visor shield facing +Z, rotated around X by tiltRad.
func (m *msspSubmesh) addVisorDome(cx, cy, cz, rx, ry, rz float64, slices, stacks int, tiltRad float64) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	rotX := func(x, y, z float64) (float64, float64, float64) {
		return x, y*ct - z*st, y*st + z*ct
	}

	stride := slices + 1
	base := uint32(len(m.positions))
	// Front spherical patch: phi in [0.18*Pi, 0.78*Pi], theta around +Z (0.12*Pi .. 0.88*Pi).
	phiMin, phiMax := 0.18*math.Pi, 0.78*math.Pi
	thetaMin, thetaMax := 0.12*math.Pi, 0.88*math.Pi
	for j := 0; j <= stacks; j++ {
		vFrac := float64(j) / float64(stacks)
		phi := phiMin + (phiMax-phiMin)*vFrac
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			uFrac := float64(i) / float64(slices)
			theta := thetaMin + (thetaMax-thetaMin)*uFrac
			ux := sp * math.Cos(theta)
			uy := cp
			uz := sp * math.Sin(theta)
			px, py, pz := rotX(ux*rx, uy*ry, uz*rz)
			nx, ny, nz := rotX(ux/rx, uy/ry, uz/rz)
			m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uFrac, vFrac)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j*stride+i)
			b := base + uint32((j+1)*stride+i)
			c := base + uint32((j+1)*stride+i+1)
			d := base + uint32(j*stride+i+1)
			m.addTri(a, d, b)
			m.addTri(d, c, b)
		}
	}
}

// addTubePath sweeps a smooth cylindrical hose along a polyline with spherical joint knuckles.
func (m *msspSubmesh) addTubePath(pts [][3]float64, radius float64, segs float64) {
	s := int(segs)
	if s < 6 {
		s = 6
	}
	for i := 0; i+1 < len(pts); i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, s)
		if i > 0 {
			m.addUVSphere(pts[i][0], pts[i][1], pts[i][2], radius*1.04, radius*1.04, radius*1.04, s, s/2)
		}
	}
}

// msspRNG is a deterministic SplitMix64 PRNG.
type msspRNG struct {
	state uint64
}

func msspNewRNG(seed int64) *msspRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msspRNG{state: s}
}

func (r *msspRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msspRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msspNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msspIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msspCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspacesuit-*.tmp")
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
