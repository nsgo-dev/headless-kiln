package meshhy

import (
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
	mfrhdStyleAmerican   = "american"
	mfrhdStyleEuropean   = "european"
	mfrhdStyleIndustrial = "industrial"

	mfrhdMatRed       = "red"
	mfrhdMatYellow    = "yellow"
	mfrhdMatGreen     = "green"
	mfrhdMatBlue      = "blue"
	mfrhdMatCastIron  = "castiron"
	mfrhdMatWeathered = "weathered"

	mfrhdDefaultStyle    = mfrhdStyleAmerican
	mfrhdDefaultHeight   = 0.88
	mfrhdDefaultRadius   = 0.11
	mfrhdDefaultBollards = false
	mfrhdDefaultChains   = true
	mfrhdDefaultSeed     = int64(1)

	mfrhdMinHeight = 0.40
	mfrhdMaxHeight = 2.50
	mfrhdMinRadius = 0.05
	mfrhdMaxRadius = 0.35
)

// mfrhdCommand builds the chained-american, chained-european and chained-industrial styles of kiln gen mesh hydrant, the models kiln gen mesh firehydrant made before it was merged into hydrant.
var mfrhdCommand = &clikit.Command{
	Name:   "meshhydrant",
	Define: mfrhdDefine,
}

type mfrhdOptions struct {
	Style    string
	Height   float64
	Radius   float64
	Material string
	Bollards bool
	Chains   bool
	Seed     int64
}

type mfrhdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Radius    float64    `json:"radius"`
	Material  string     `json:"material"`
	Bollards  bool       `json:"bollards"`
	Chains    bool       `json:"chains"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfrhdResult struct {
	clikit.Result
	mfrhdReport
}

func mfrhdValidStyle(s string) bool {
	switch s {
	case mfrhdStyleAmerican, mfrhdStyleEuropean, mfrhdStyleIndustrial:
		return true
	default:
		return false
	}
}

func mfrhdValidMaterial(m string) bool {
	switch m {
	case mfrhdMatRed, mfrhdMatYellow, mfrhdMatGreen, mfrhdMatBlue, mfrhdMatCastIron, mfrhdMatWeathered:
		return true
	default:
		return false
	}
}

func mfrhdStyleDefaults(style string) (height, radius float64, mat string) {
	switch style {
	case mfrhdStyleEuropean:
		return 1.05, 0.095, mfrhdMatRed
	case mfrhdStyleIndustrial:
		return 0.94, 0.125, mfrhdMatYellow
	default: // american
		return mfrhdDefaultHeight, mfrhdDefaultRadius, mfrhdMatRed
	}
}

func mfrhdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		height   float64
		radius   float64
		material string
		bollards bool
		chains   bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfrhdDefaultStyle, "fire hydrant `style`: american, european, or industrial")
	fs.Float64Var(&height, "height", mfrhdDefaultHeight, "overall hydrant `height` in meters (0.40..2.50; auto-adjusted per style when unset)")
	fs.Float64Var(&radius, "radius", mfrhdDefaultRadius, "main barrel `radius` in meters (0.05..0.35; auto-adjusted per style when unset)")
	fs.StringVar(&material, "material", "", "paint/material `preset`: red, yellow, green, blue, castiron, or weathered (empty uses style default)")
	fs.BoolVar(&bollards, "bollards", mfrhdDefaultBollards, "include protective sidewalk steel bollard guards flanking the hydrant")
	fs.BoolVar(&chains, "chains", mfrhdDefaultChains, "include hanging brass retention chains attached to nozzle caps")
	fs.Int64Var(&seed, "seed", mfrhdDefaultSeed, "deterministic PRNG `seed` for chain sag, bolt rotation, and rib variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hydrant takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hydrant needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mfrhdValidStyle(styleNorm) {
			return clikit.Usagef("-style must be american, european, or industrial, got %q", style)
		}

		heightSet := false
		radiusSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "height":
				heightSet = true
			case "radius":
				radiusSet = true
			}
		})

		defH, defR, defMat := mfrhdStyleDefaults(styleNorm)
		if !heightSet {
			height = defH
		}
		if !radiusSet {
			radius = defR
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < mfrhdMinHeight || height > mfrhdMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mfrhdMinHeight, mfrhdMaxHeight, height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < mfrhdMinRadius || radius > mfrhdMaxRadius {
			return clikit.Usagef("-radius must be finite and in [%.2f, %.2f], got %v", mfrhdMinRadius, mfrhdMaxRadius, radius)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = defMat
		} else if !mfrhdValidMaterial(matNorm) {
			return clikit.Usagef("-material must be red, yellow, green, blue, castiron, or weathered, got %q", material)
		}

		opts := mfrhdOptions{
			Style:    styleNorm,
			Height:   height,
			Radius:   radius,
			Material: matNorm,
			Bollards: bollards,
			Chains:   chains,
			Seed:     seed,
		}

		rep, err := mfrhdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrhdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhydrant"},
			mfrhdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, radius=%.3fm, material=%s, bollards=%t, chains=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Material, rep.Bollards, rep.Chains, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Materials & Buckets
// -----------------------------------------------------------------------------

type mfrhdMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
}

type mfrhdBuckets struct {
	body          *mfrhdSubmesh
	bonnet        *mfrhdSubmesh
	darkIron      *mfrhdSubmesh
	brass         *mfrhdSubmesh
	steel         *mfrhdSubmesh
	capAccent     *mfrhdSubmesh
	rubber        *mfrhdSubmesh
	bollard       *mfrhdSubmesh
	bollardStripe *mfrhdSubmesh
}

func mfrhdNewBuckets() *mfrhdBuckets {
	return &mfrhdBuckets{
		body:          &mfrhdSubmesh{},
		bonnet:        &mfrhdSubmesh{},
		darkIron:      &mfrhdSubmesh{},
		brass:         &mfrhdSubmesh{},
		steel:         &mfrhdSubmesh{},
		capAccent:     &mfrhdSubmesh{},
		rubber:        &mfrhdSubmesh{},
		bollard:       &mfrhdSubmesh{},
		bollardStripe: &mfrhdSubmesh{},
	}
}

func mfrhdMaterialsFor(style, matPreset string) []mfrhdMatSpec {
	var bodyCol, bonnetCol, capCol [3]float64
	var bodyRough, bodyMetal float32
	var bonnetRough, bonnetMetal float32
	var capRough, capMetal float32

	switch matPreset {
	case mfrhdMatYellow:
		bodyCol = mfrhdSRGBHex(0xe8, 0xb2, 0x16)
		bodyRough, bodyMetal = 0.34, 0.14
		bonnetCol = mfrhdSRGBHex(0x24, 0x28, 0x2e)
		bonnetRough, bonnetMetal = 0.42, 0.25
		capCol = mfrhdSRGBHex(0xd8, 0xa2, 0x14)
		capRough, capMetal = 0.36, 0.18
	case mfrhdMatGreen:
		bodyCol = mfrhdSRGBHex(0x1e, 0x7c, 0x3a)
		bodyRough, bodyMetal = 0.36, 0.14
		bonnetCol = mfrhdSRGBHex(0xe8, 0xec, 0xf0)
		bonnetRough, bonnetMetal = 0.28, 0.22
		capCol = mfrhdSRGBHex(0xd8, 0xde, 0xe4)
		capRough, capMetal = 0.32, 0.55
	case mfrhdMatBlue:
		bodyCol = mfrhdSRGBHex(0x1a, 0x5c, 0xa8)
		bodyRough, bodyMetal = 0.34, 0.15
		bonnetCol = mfrhdSRGBHex(0xe4, 0xe8, 0xee)
		bonnetRough, bonnetMetal = 0.28, 0.24
		capCol = mfrhdSRGBHex(0x1e, 0x62, 0xb0)
		capRough, capMetal = 0.34, 0.18
	case mfrhdMatCastIron:
		bodyCol = mfrhdSRGBHex(0x30, 0x34, 0x3a)
		bodyRough, bodyMetal = 0.62, 0.68
		bonnetCol = mfrhdSRGBHex(0x3c, 0x41, 0x48)
		bonnetRough, bonnetMetal = 0.56, 0.72
		capCol = mfrhdSRGBHex(0x4a, 0x50, 0x58)
		capRough, capMetal = 0.50, 0.75
	case mfrhdMatWeathered:
		bodyCol = mfrhdSRGBHex(0x8e, 0x2c, 0x22)
		bodyRough, bodyMetal = 0.72, 0.26
		bonnetCol = mfrhdSRGBHex(0x74, 0x38, 0x28)
		bonnetRough, bonnetMetal = 0.76, 0.30
		capCol = mfrhdSRGBHex(0x6c, 0x3a, 0x2c)
		capRough, capMetal = 0.74, 0.38
	default: // red
		bodyCol = mfrhdSRGBHex(0xc4, 0x1e, 0x1e)
		bodyRough, bodyMetal = 0.34, 0.14
		bonnetCol = mfrhdSRGBHex(0xd8, 0xde, 0xe4)
		bonnetRough, bonnetMetal = 0.28, 0.38
		capCol = mfrhdSRGBHex(0xb8, 0x1c, 0x1c)
		capRough, capMetal = 0.36, 0.18
	}

	// European pillars feature a high-contrast bright white reflective band on the bonnet/collar.
	if style == mfrhdStyleEuropean && matPreset != mfrhdMatCastIron {
		bonnetCol = mfrhdSRGBHex(0xf0, 0xf2, 0xf4)
		bonnetRough, bonnetMetal = 0.24, 0.12
	}

	brassCol := mfrhdSRGBHex(0xc8, 0x9e, 0x3c)
	brassRough := float32(0.30)
	if matPreset == mfrhdMatWeathered {
		brassCol = mfrhdSRGBHex(0x8e, 0x74, 0x38)
		brassRough = 0.54
	}

	bollardCol := mfrhdSRGBHex(0xea, 0xb4, 0x14)
	bollardStripeCol := mfrhdSRGBHex(0x1c, 0x1e, 0x22)
	if style == mfrhdStyleEuropean {
		bollardCol = mfrhdSRGBHex(0xc8, 0x20, 0x20)
		bollardStripeCol = mfrhdSRGBHex(0xf2, 0xf4, 0xf6)
	}

	return []mfrhdMatSpec{
		{
			name:      "hydrant_body_" + matPreset,
			color:     bodyCol,
			roughness: bodyRough,
			metallic:  bodyMetal,
		},
		{
			name:      "hydrant_bonnet_accent",
			color:     bonnetCol,
			roughness: bonnetRough,
			metallic:  bonnetMetal,
		},
		{
			name:      "hydrant_cast_iron_base",
			color:     mfrhdSRGBHex(0x28, 0x2b, 0x30),
			roughness: 0.64,
			metallic:  0.66,
		},
		{
			name:      "hydrant_machined_brass",
			color:     brassCol,
			roughness: brassRough,
			metallic:  0.88,
		},
		{
			name:      "hydrant_galvanized_steel",
			color:     mfrhdSRGBHex(0xb8, 0xc0, 0xc8),
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "hydrant_nozzle_cap",
			color:     capCol,
			roughness: capRough,
			metallic:  capMetal,
		},
		{
			name:      "hydrant_rubber_gasket",
			color:     mfrhdSRGBHex(0x16, 0x18, 0x1b),
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "hydrant_bollard_guard",
			color:     bollardCol,
			roughness: 0.36,
			metallic:  0.22,
		},
		{
			name:      "hydrant_bollard_stripe",
			color:     bollardStripeCol,
			roughness: 0.28,
			metallic:  0.14,
		},
	}
}

// -----------------------------------------------------------------------------
// Top-level Scene Builder & GLB Writer
// -----------------------------------------------------------------------------

func mfrhdBuildScene(opts mfrhdOptions) (*scenemodel.Built, mfrhdReport, error) {
	b := mfrhdNewBuckets()
	rng := mfrhdNewRNG(opts.Seed)

	switch opts.Style {
	case mfrhdStyleAmerican:
		mfrhdBuildAmerican(opts, rng, b)
	case mfrhdStyleEuropean:
		mfrhdBuildEuropean(opts, rng, b)
	case mfrhdStyleIndustrial:
		mfrhdBuildIndustrial(opts, rng, b)
	default:
		return nil, mfrhdReport{}, fmt.Errorf("gen mesh hydrant: unsupported style %q", opts.Style)
	}

	if opts.Bollards {
		mfrhdBuildBollards(opts, rng, b)
	}

	allBuckets := []*mfrhdSubmesh{
		b.body, b.bonnet, b.darkIron, b.brass, b.steel,
		b.capAccent, b.rubber, b.bollard, b.bollardStripe,
	}
	mfrhdGroundToZero(allBuckets)

	matSpecs := mfrhdMaterialsFor(opts.Style, opts.Material)
	parts := make([]scenemodel.Part, 0, len(allBuckets))
	matNames := make([]string, 0, len(allBuckets))
	for i, m := range allBuckets {
		if len(m.positions) == 0 || len(m.indices) == 0 {
			continue
		}
		spec := matSpecs[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: spec.name,
			BaseColor: math3d.Vec4{
				X: float32(spec.color[0]),
				Y: float32(spec.color[1]),
				Z: float32(spec.color[2]),
				W: 1.0,
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: m.positions,
				Normals:   m.normals,
				UVs:       m.uvs,
				Indices:   m.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fire_hydrant")
	if err := root.AddChild(node); err != nil {
		return nil, mfrhdReport{}, fmt.Errorf("gen mesh hydrant: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fire_hydrant": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fire_hydrant",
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

	rep := mfrhdReport{
		Style:     opts.Style,
		Height:    opts.Height,
		Radius:    opts.Radius,
		Material:  opts.Material,
		Bollards:  opts.Bollards,
		Chains:    opts.Chains,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfrhdCleanVec3(bMin),
		BoundsMax: mfrhdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfrhdWriteGLB(outPath string, opts mfrhdOptions) (mfrhdReport, error) {
	built, rep, err := mfrhdBuildScene(opts)
	if err != nil {
		return mfrhdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfrhdReport{}, fmt.Errorf("gen mesh hydrant: export glb: %w", err)
	}
	if err := mfrhdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfrhdReport{}, fmt.Errorf("gen mesh hydrant: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Classic American Red Cast-Iron Dry-Barrel Fire Hydrant
// -----------------------------------------------------------------------------

func mfrhdBuildAmerican(opts mfrhdOptions, rng *mfrhdRNG, b *mfrhdBuckets) {
	H := opts.Height
	R := opts.Radius

	// 1. Grounded rubber base gasket & bolted octagonal base flange.
	gasketH := 0.010 * H
	baseH := 0.055 * H
	baseR := 1.62 * R
	mfrhdAddPrism(b.rubber, [3]float64{0, 0, 0}, [3]float64{0, gasketH, 0}, baseR*1.01, baseR*1.01, 8, math.Pi/8.0, true, true)
	mfrhdAddPrism(b.darkIron, [3]float64{0, gasketH, 0}, [3]float64{0, gasketH + baseH, 0}, baseR, baseR*0.96, 8, math.Pi/8.0, true, true)

	// 8 anchor bolts around the octagonal base flange.
	boltRingR := baseR * 0.78
	boltR := math.Max(0.008, R*0.105)
	boltH := math.Max(0.007, H*0.014)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		bx := math.Cos(ang) * boltRingR
		bz := math.Sin(ang) * boltRingR
		mfrhdAddBolt(b.steel, [3]float64{bx, gasketH + baseH, bz}, [3]float64{0, 1, 0}, boltR, boltH, boltR*1.32, rng.float64()*math.Pi/3.0)
	}

	// Base transition collar & 4 cast-iron vertical gussets.
	collarY0 := gasketH + baseH
	collarY1 := 0.145 * H
	mfrhdAddLathe(b.darkIron, [][2]float64{
		{R * 1.28, collarY0},
		{R * 1.24, collarY0 + (collarY1-collarY0)*0.35},
		{R * 1.12, collarY0 + (collarY1-collarY0)*0.70},
		{R * 1.18, collarY1},
	}, 28)

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		xf := mfrhdMul(mfrhdTranslate(0, collarY0+(collarY1-collarY0)*0.45, 0), mfrhdRotY(ang))
		xf = mfrhdMul(xf, mfrhdTranslate(R*1.20, 0, 0))
		mfrhdAddOrientedBox(b.darkIron, xf, R*0.24, (collarY1-collarY0)*0.85, R*0.14)
	}

	// 2. Breakaway traffic flange with rubber gasket and 8 bolts.
	breakY0 := collarY1
	breakY1 := breakY0 + 0.032*H
	breakR := R * 1.32
	mfrhdAddCylinder(b.rubber, [3]float64{0, breakY0, 0}, [3]float64{0, breakY0 + 0.006*H, 0}, breakR*0.99, breakR*0.99, 28, false, false)
	mfrhdAddCylinder(b.body, [3]float64{0, breakY0 + 0.006*H, 0}, [3]float64{0, breakY1, 0}, breakR, breakR*0.98, 28, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		bx := math.Cos(ang) * (breakR * 0.87)
		bz := math.Sin(ang) * (breakR * 0.87)
		mfrhdAddBolt(b.steel, [3]float64{bx, breakY1, bz}, [3]float64{0, 1, 0}, boltR*0.86, boltH*0.85, boltR*1.12, rng.float64()*math.Pi/3.0)
	}

	// 3. Vertically fluted cast-iron barrel (lower trunk).
	fluteY0 := breakY1
	fluteY1 := 0.54 * H
	fluteCount := 12 + int(rng.float64()*3.0)*2 // 12, 14, or 16 flutes deterministically
	mfrhdAddFlutedBarrel(b.body, fluteY0, fluteY1, R*1.02, R*0.94, fluteCount, R*0.055, fluteCount*4)

	// Waist bead molding & upper nozzle chamber barrel.
	chamberY0 := fluteY1
	chamberY1 := 0.785 * H
	mfrhdAddLathe(b.body, [][2]float64{
		{R * 0.96, chamberY0},
		{R * 1.07, chamberY0 + 0.018*H},
		{R * 1.08, chamberY0 + 0.030*H},
		{R * 1.01, chamberY0 + 0.045*H},
		{R * 1.02, chamberY1 - 0.030*H},
		{R * 1.08, chamberY1 - 0.012*H},
		{R * 1.05, chamberY1},
	}, 32)

	// Rear cast-iron manufacturer nameplate boss (-Z).
	mfrhdAddBox(b.body, 0, 0.42*H, -R*1.00, R*0.72, 0.10*H, R*0.14)
	mfrhdAddBox(b.steel, 0, 0.42*H, -R*1.07, R*0.58, 0.07*H, R*0.04)

	// 4. Front steamer port (+Z) and twin side hose nozzles (-X, +X) with lugged screw caps.
	steamerY := 0.645 * H
	steamerR := math.Min(R*0.58, 0.095*H)
	steamerTip := mfrhdAddNozzleAssembly(
		b, [3]float64{0, steamerY, R * 0.92}, [3]float64{0, 0, 1},
		steamerR, R*0.62, 4, true,
	)

	hoseY := 0.675 * H
	hoseR := math.Min(R*0.40, 0.068*H)
	leftTip := mfrhdAddNozzleAssembly(
		b, [3]float64{-R * 0.94, hoseY, 0}, [3]float64{-1, 0, 0},
		hoseR, R*0.54, 2, true,
	)
	rightTip := mfrhdAddNozzleAssembly(
		b, [3]float64{R * 0.94, hoseY, 0}, [3]float64{1, 0, 0},
		hoseR, R*0.54, 2, true,
	)

	// 5. Upper bolted bonnet flange & domed bonnet cap.
	bonnetFlangeY0 := chamberY1
	bonnetFlangeY1 := bonnetFlangeY0 + 0.032*H
	bonnetFlangeR := R * 1.24
	mfrhdAddCylinder(b.rubber, [3]float64{0, bonnetFlangeY0, 0}, [3]float64{0, bonnetFlangeY0 + 0.006*H, 0}, bonnetFlangeR*0.99, bonnetFlangeR*0.99, 28, false, false)
	mfrhdAddCylinder(b.bonnet, [3]float64{0, bonnetFlangeY0 + 0.006*H, 0}, [3]float64{0, bonnetFlangeY1, 0}, bonnetFlangeR, bonnetFlangeR*0.98, 28, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		bx := math.Cos(ang) * (bonnetFlangeR * 0.85)
		bz := math.Sin(ang) * (bonnetFlangeR * 0.85)
		mfrhdAddBolt(b.steel, [3]float64{bx, bonnetFlangeY1, bz}, [3]float64{0, 1, 0}, boltR*0.80, boltH*0.80, boltR*1.08, rng.float64()*math.Pi/3.0)
	}

	// Domed bonnet profile rising to 0.935*H.
	domeY0 := bonnetFlangeY1
	domeY1 := 0.935 * H
	domeProfile := make([][2]float64, 0, 12)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		theta := t * math.Pi * 0.48
		rr := R * (0.98*math.Cos(theta) + 0.14*(1.0-t))
		if i == 10 {
			rr = R * 0.34
		}
		yy := domeY0 + (domeY1-domeY0)*math.Sin(theta)
		domeProfile = append(domeProfile, [2]float64{rr, yy})
	}
	mfrhdAddLathe(b.bonnet, domeProfile, 32)

	// 8 radial decorative bonnet ribs.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		xf := mfrhdMul(mfrhdTranslate(0, domeY0+(domeY1-domeY0)*0.45, 0), mfrhdRotY(ang))
		xf = mfrhdMul(xf, mfrhdRotZ(-0.55))
		xf = mfrhdMul(xf, mfrhdTranslate(R*0.76, 0, 0))
		mfrhdAddOrientedBox(b.bonnet, xf, R*0.10, (domeY1-domeY0)*0.78, R*0.09)
	}

	// 6. Brass weather shield collar & pentagonal operating nut crowning H.
	nutBaseY := domeY1
	shieldY1 := nutBaseY + 0.015*H
	mfrhdAddCylinder(b.brass, [3]float64{0, nutBaseY, 0}, [3]float64{0, shieldY1, 0}, R*0.42, R*0.36, 20, true, true)
	mfrhdAddPrism(b.brass, [3]float64{0, shieldY1, 0}, [3]float64{0, H, 0}, R*0.26, R*0.24, 5, 0.0, true, true)

	// 7. Hanging brass retention chains from swivel neck ring to nozzle caps.
	if opts.Chains {
		ringY := chamberY1 - 0.018*H
		ringR := R * 1.12
		mfrhdAddTorus(b.steel, [3]float64{0, ringY, 0}, [3]float64{0, 1, 0}, ringR, math.Max(0.004, R*0.045), 28, 8)
		linkLen := math.Max(0.014, R*0.145)
		linkRad := math.Max(0.0022, R*0.022)

		sagFront := (0.045 + rng.float64()*0.022) * H
		sagLeft := (0.050 + rng.float64()*0.025) * H
		sagRight := (0.050 + rng.float64()*0.025) * H

		mfrhdAddChain(b.brass, [3]float64{R * 0.25, ringY, ringR * 0.97}, steamerTip, sagFront, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{-ringR * 0.97, ringY, R * 0.22}, leftTip, sagLeft, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{ringR * 0.97, ringY, R * 0.22}, rightTip, sagRight, linkLen, linkRad)
	}
}

// -----------------------------------------------------------------------------
// Style 2: European Flanged Twin-Outlet Pillar Hydrant
// -----------------------------------------------------------------------------

func mfrhdBuildEuropean(opts mfrhdOptions, rng *mfrhdRNG, b *mfrhdBuckets) {
	H := opts.Height
	R := opts.Radius

	// 1. Octagonal ground base flange + rubber gasket + 8 anchor bolts.
	gasketH := 0.009 * H
	baseH := 0.048 * H
	baseR := 1.66 * R
	mfrhdAddPrism(b.rubber, [3]float64{0, 0, 0}, [3]float64{0, gasketH, 0}, baseR*1.01, baseR*1.01, 8, math.Pi/8.0, true, true)
	mfrhdAddPrism(b.darkIron, [3]float64{0, gasketH, 0}, [3]float64{0, gasketH + baseH, 0}, baseR, baseR*0.95, 8, math.Pi/8.0, true, true)

	boltR := math.Max(0.0075, R*0.105)
	boltH := math.Max(0.0065, H*0.012)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		bx := math.Cos(ang) * (baseR * 0.79)
		bz := math.Sin(ang) * (baseR * 0.79)
		mfrhdAddBolt(b.steel, [3]float64{bx, gasketH + baseH, bz}, [3]float64{0, 1, 0}, boltR, boltH, boltR*1.30, rng.float64()*math.Pi/3.0)
	}

	// Tapered cast-iron base pedestal.
	pedY0 := gasketH + baseH
	pedY1 := 0.135 * H
	mfrhdAddLathe(b.darkIron, [][2]float64{
		{R * 1.24, pedY0},
		{R * 1.16, pedY0 + (pedY1-pedY0)*0.45},
		{R * 1.02, pedY1},
	}, 28)

	// 2. Lower fluted slender pillar column up to mid-height split flange.
	midFlangeY0 := 0.36 * H
	midFlangeY1 := midFlangeY0 + 0.032*H
	mfrhdAddFlutedBarrel(b.body, pedY1, midFlangeY0, R*1.00, R*0.95, 10, R*0.042, 40)

	// Mid-height bolted split-flange collar (6 bolts).
	midFlangeR := R * 1.34
	mfrhdAddCylinder(b.rubber, [3]float64{0, midFlangeY0, 0}, [3]float64{0, midFlangeY0 + 0.006*H, 0}, midFlangeR*0.98, midFlangeR*0.98, 28, false, false)
	mfrhdAddCylinder(b.darkIron, [3]float64{0, midFlangeY0 + 0.006*H, 0}, [3]float64{0, midFlangeY1, 0}, midFlangeR, midFlangeR*0.97, 28, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		bx := math.Cos(ang) * (midFlangeR * 0.86)
		bz := math.Sin(ang) * (midFlangeR * 0.86)
		mfrhdAddBolt(b.steel, [3]float64{bx, midFlangeY1, bz}, [3]float64{0, 1, 0}, boltR*0.84, boltH*0.84, boltR*1.12, rng.float64()*math.Pi/3.0)
	}

	// Upper pillar shaft + high-visibility reflective collar band.
	bandY0 := 0.52 * H
	bandY1 := 0.59 * H
	headY1 := 0.82 * H
	mfrhdAddCylinder(b.body, [3]float64{0, midFlangeY1, 0}, [3]float64{0, bandY0, 0}, R*0.96, R*0.95, 32, false, false)
	mfrhdAddCylinder(b.bonnet, [3]float64{0, bandY0, 0}, [3]float64{0, bandY1, 0}, R*0.98, R*0.98, 32, true, true)
	mfrhdAddLathe(b.body, [][2]float64{
		{R * 0.96, bandY1},
		{R * 1.03, bandY1 + 0.03*H},
		{R * 1.04, headY1 - 0.03*H},
		{R * 1.12, headY1},
	}, 32)

	// 3. Twin angled Storz-style flanged side hose outlets (+22 deg forward).
	outletY := 0.70 * H
	outletR := math.Min(R*0.46, 0.062*H)
	angleFwd := 22.0 * math.Pi / 180.0

	leftDir := [3]float64{-math.Cos(angleFwd), 0, math.Sin(angleFwd)}
	rightDir := [3]float64{math.Cos(angleFwd), 0, math.Sin(angleFwd)}
	leftOrg := [3]float64{leftDir[0] * R * 0.95, outletY, leftDir[2] * R * 0.95}
	rightOrg := [3]float64{rightDir[0] * R * 0.95, outletY, rightDir[2] * R * 0.95}

	// Bolted square mounting pads for European flanged outlets.
	for _, side := range []struct {
		dir [3]float64
		ang float64
	}{
		{leftDir, math.Pi - angleFwd},
		{rightDir, angleFwd},
	} {
		xf := mfrhdMul(mfrhdTranslate(side.dir[0]*R*1.04, outletY, side.dir[2]*R*1.04), mfrhdRotY(-side.ang))
		mfrhdAddOrientedBox(b.darkIron, xf, R*0.18, outletR*2.45, outletR*2.45)
	}

	leftTip := mfrhdAddNozzleAssembly(b, leftOrg, leftDir, outletR, R*0.66, 3, false)
	rightTip := mfrhdAddNozzleAssembly(b, rightOrg, rightDir, outletR, R*0.66, 3, false)

	// Lower front flush/drain steamer port (+Z).
	drainY := 0.46 * H
	drainR := math.Min(R*0.44, 0.056*H)
	drainTip := mfrhdAddNozzleAssembly(b, [3]float64{0, drainY, R * 0.93}, [3]float64{0, 0, 1}, drainR, R*0.50, 2, true)

	// 4. Wide overhanging rain-skirt bonnet flange, smooth rounded dome, and pentagonal nut.
	skirtY0 := headY1
	skirtY1 := skirtY0 + 0.028*H
	skirtR := R * 1.38
	mfrhdAddCylinder(b.darkIron, [3]float64{0, skirtY0, 0}, [3]float64{0, skirtY1, 0}, skirtR, skirtR*0.95, 32, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		bx := math.Cos(ang) * (skirtR * 0.86)
		bz := math.Sin(ang) * (skirtR * 0.86)
		mfrhdAddBolt(b.steel, [3]float64{bx, skirtY1, bz}, [3]float64{0, 1, 0}, boltR*0.76, boltH*0.75, boltR*1.04, rng.float64()*math.Pi/3.0)
	}

	domeY0 := skirtY1
	domeY1 := 0.942 * H
	domeProfile := make([][2]float64, 0, 12)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		theta := t * math.Pi * 0.50
		rr := R * (1.12 * math.Cos(theta))
		if rr < R*0.32 {
			rr = R * 0.32
		}
		yy := domeY0 + (domeY1-domeY0)*math.Sin(theta)
		domeProfile = append(domeProfile, [2]float64{rr, yy})
	}
	mfrhdAddLathe(b.body, domeProfile, 32)

	// Pentagonal operating spindle nut at apex.
	mfrhdAddCylinder(b.steel, [3]float64{0, domeY1, 0}, [3]float64{0, domeY1 + 0.012*H, 0}, R*0.40, R*0.34, 20, true, true)
	mfrhdAddPrism(b.brass, [3]float64{0, domeY1 + 0.012*H, 0}, [3]float64{0, H, 0}, R*0.25, R*0.23, 5, 0.0, true, true)

	// 5. Hanging brass retention chains.
	if opts.Chains {
		ringY := skirtY0 - 0.016*H
		ringR := R * 1.14
		mfrhdAddTorus(b.steel, [3]float64{0, ringY, 0}, [3]float64{0, 1, 0}, ringR, math.Max(0.0038, R*0.042), 28, 8)
		linkLen := math.Max(0.014, R*0.145)
		linkRad := math.Max(0.0020, R*0.022)

		sagL := (0.048 + rng.float64()*0.020) * H
		sagR := (0.048 + rng.float64()*0.020) * H
		sagD := (0.032 + rng.float64()*0.016) * H

		mfrhdAddChain(b.brass, [3]float64{leftDir[0] * ringR, ringY, leftDir[2] * ringR}, leftTip, sagL, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{rightDir[0] * ringR, ringY, rightDir[2] * ringR}, rightTip, sagR, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{R * 0.18, bandY0, R * 0.98}, drainTip, sagD, linkLen, linkRad)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Industrial Factory Wet-Barrel Yellow Valve Hydrant
// -----------------------------------------------------------------------------

func mfrhdBuildIndustrial(opts mfrhdOptions, rng *mfrhdRNG, b *mfrhdBuckets) {
	H := opts.Height
	R := opts.Radius

	// 1. Heavy-duty wide octagonal base flange + thick rubber pad + 8 anchor bolts + 8 gussets.
	gasketH := 0.012 * H
	baseH := 0.058 * H
	baseR := 1.76 * R
	mfrhdAddPrism(b.rubber, [3]float64{0, 0, 0}, [3]float64{0, gasketH, 0}, baseR*1.01, baseR*1.01, 8, math.Pi/8.0, true, true)
	mfrhdAddPrism(b.darkIron, [3]float64{0, gasketH, 0}, [3]float64{0, gasketH + baseH, 0}, baseR, baseR*0.96, 8, math.Pi/8.0, true, true)

	boltR := math.Max(0.009, R*0.105)
	boltH := math.Max(0.008, H*0.015)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		bx := math.Cos(ang) * (baseR * 0.80)
		bz := math.Sin(ang) * (baseR * 0.80)
		mfrhdAddBolt(b.steel, [3]float64{bx, gasketH + baseH, bz}, [3]float64{0, 1, 0}, boltR, boltH, boltR*1.32, rng.float64()*math.Pi/3.0)
	}

	pedY0 := gasketH + baseH
	pedY1 := 0.155 * H
	mfrhdAddCylinder(b.darkIron, [3]float64{0, pedY0, 0}, [3]float64{0, pedY1, 0}, R*1.28, R*1.12, 28, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		xf := mfrhdMul(mfrhdTranslate(0, pedY0+(pedY1-pedY0)*0.48, 0), mfrhdRotY(ang))
		xf = mfrhdMul(xf, mfrhdTranslate(R*1.24, 0, 0))
		mfrhdAddOrientedBox(b.darkIron, xf, R*0.26, (pedY1-pedY0)*0.86, R*0.12)
	}

	// 2. Thick wet-barrel ribbed body with two horizontal cast-iron reinforcement hoops.
	bodyY0 := pedY1
	bodyY1 := 0.79 * H
	mfrhdAddFlutedBarrel(b.body, bodyY0, bodyY1, R*1.06, R*1.04, 8, R*0.048, 40)

	// Two circumferential reinforcement bands.
	for _, bandFrac := range []float64{0.34, 0.74} {
		by := bandFrac * H
		mfrhdAddCylinder(b.bonnet, [3]float64{0, by - 0.014*H, 0}, [3]float64{0, by + 0.014*H, 0}, R*1.13, R*1.13, 32, true, true)
	}

	// 3. Oversized front steamer port (+Z) & twin side hose nozzles (-X, +X).
	steamerY := 0.50 * H
	steamerR := math.Min(R*0.60, 0.105*H)
	// Bolted circular flange pad on front steamer port.
	mfrhdAddCylinder(b.darkIron, [3]float64{0, steamerY, R * 0.92}, [3]float64{0, steamerY, R * 1.12}, steamerR*1.32, steamerR*1.32, 24, true, true)
	steamerTip := mfrhdAddNozzleAssembly(
		b, [3]float64{0, steamerY, R * 1.02}, [3]float64{0, 0, 1},
		steamerR, R*0.62, 4, true,
	)

	hoseY := 0.635 * H
	hoseR := math.Min(R*0.42, 0.072*H)
	leftTip := mfrhdAddNozzleAssembly(
		b, [3]float64{-R * 0.98, hoseY, 0}, [3]float64{-1, 0, 0},
		hoseR, R*0.58, 2, true,
	)
	rightTip := mfrhdAddNozzleAssembly(
		b, [3]float64{R * 0.98, hoseY, 0}, [3]float64{1, 0, 0},
		hoseR, R*0.58, 2, true,
	)

	// 4. Industrial external wet-barrel gate-valve handwheel on rear (-Z) + pressure gauge boss.
	wheelY := 0.64 * H
	wheelStemEnd := -R * 1.62
	// Valve stuffing-box boss & brass threaded stem.
	mfrhdAddCylinder(b.darkIron, [3]float64{0, wheelY, -R * 0.92}, [3]float64{0, wheelY, -R * 1.28}, R*0.34, R*0.26, 20, true, true)
	mfrhdAddCylinder(b.brass, [3]float64{0, wheelY, -R * 1.24}, [3]float64{0, wheelY, wheelStemEnd - R*0.08}, R*0.11, R*0.11, 16, true, true)
	// Spoked steel handwheel.
	wheelR := math.Min(R*0.86, 0.13*H)
	wheelTube := math.Max(0.010, R*0.095)
	mfrhdAddTorus(b.darkIron, [3]float64{0, wheelY, wheelStemEnd}, [3]float64{0, 0, 1}, wheelR, wheelTube, 28, 10)
	mfrhdAddCylinder(b.steel, [3]float64{0, wheelY, wheelStemEnd - wheelTube*1.1}, [3]float64{0, wheelY, wheelStemEnd + wheelTube*1.1}, R*0.20, R*0.20, 16, true, true)
	spokeRot := rng.float64() * math.Pi / 2.0
	for i := 0; i < 4; i++ {
		ang := spokeRot + float64(i)*math.Pi/2.0
		sx := math.Cos(ang) * wheelR
		sy := math.Sin(ang) * wheelR
		mfrhdAddCylinder(b.darkIron, [3]float64{0, wheelY, wheelStemEnd}, [3]float64{sx, wheelY + sy, wheelStemEnd}, wheelTube*0.58, wheelTube*0.52, 10, false, false)
	}

	// Side-mounted industrial pressure gauge boss (front-right 45 deg).
	gaugeAng := math.Pi / 4.0
	gx := math.Cos(gaugeAng)
	gz := math.Sin(gaugeAng)
	gaugeY := 0.72 * H
	p0 := [3]float64{gx * R * 1.00, gaugeY, gz * R * 1.00}
	p1 := [3]float64{gx * R * 1.32, gaugeY, gz * R * 1.32}
	mfrhdAddCylinder(b.brass, p0, p1, R*0.09, R*0.09, 12, true, true)
	p2 := [3]float64{gx * R * 1.44, gaugeY, gz * R * 1.44}
	mfrhdAddCylinder(b.steel, p1, p2, R*0.26, R*0.26, 20, true, true)
	p3 := [3]float64{gx * R * 1.46, gaugeY, gz * R * 1.46}
	mfrhdAddCylinder(b.bonnet, p2, p3, R*0.21, R*0.21, 20, true, true)

	// 5. Heavy bolted top bonnet flange, flat-crowned dome, and oversized pentagonal operating nut.
	bonnetY0 := bodyY1
	bonnetY1 := bonnetY0 + 0.036*H
	bonnetR := R * 1.32
	mfrhdAddCylinder(b.rubber, [3]float64{0, bonnetY0, 0}, [3]float64{0, bonnetY0 + 0.007*H, 0}, bonnetR*0.99, bonnetR*0.99, 28, false, false)
	mfrhdAddCylinder(b.bonnet, [3]float64{0, bonnetY0 + 0.007*H, 0}, [3]float64{0, bonnetY1, 0}, bonnetR, bonnetR*0.97, 28, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		bx := math.Cos(ang) * (bonnetR * 0.85)
		bz := math.Sin(ang) * (bonnetR * 0.85)
		mfrhdAddBolt(b.steel, [3]float64{bx, bonnetY1, bz}, [3]float64{0, 1, 0}, boltR*0.84, boltH*0.82, boltR*1.12, rng.float64()*math.Pi/3.0)
	}

	domeY0 := bonnetY1
	domeY1 := 0.925 * H
	mfrhdAddLathe(b.bonnet, [][2]float64{
		{R * 1.06, domeY0},
		{R * 1.02, domeY0 + (domeY1-domeY0)*0.45},
		{R * 0.78, domeY0 + (domeY1-domeY0)*0.82},
		{R * 0.48, domeY1},
	}, 28)

	// Brass weather nut collar & heavy pentagonal operating nut crowning H.
	mfrhdAddCylinder(b.brass, [3]float64{0, domeY1, 0}, [3]float64{0, domeY1 + 0.016*H, 0}, R*0.46, R*0.40, 20, true, true)
	mfrhdAddPrism(b.brass, [3]float64{0, domeY1 + 0.016*H, 0}, [3]float64{0, H, 0}, R*0.28, R*0.26, 5, 0.0, true, true)

	// 6. Hanging brass retention chains.
	if opts.Chains {
		ringY := bonnetY0 - 0.020*H
		ringR := R * 1.16
		mfrhdAddTorus(b.steel, [3]float64{0, ringY, 0}, [3]float64{0, 1, 0}, ringR, math.Max(0.0042, R*0.045), 28, 8)
		linkLen := math.Max(0.015, R*0.145)
		linkRad := math.Max(0.0024, R*0.022)

		sagFront := (0.048 + rng.float64()*0.024) * H
		sagLeft := (0.048 + rng.float64()*0.024) * H
		sagRight := (0.048 + rng.float64()*0.024) * H

		mfrhdAddChain(b.brass, [3]float64{R * 0.24, ringY, ringR * 0.97}, steamerTip, sagFront, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{-ringR * 0.97, ringY, R * 0.22}, leftTip, sagLeft, linkLen, linkRad)
		mfrhdAddChain(b.brass, [3]float64{ringR * 0.97, ringY, R * 0.22}, rightTip, sagRight, linkLen, linkRad)
	}
}

// -----------------------------------------------------------------------------
// Nozzle & Lugged Screw Cap Assembly
// -----------------------------------------------------------------------------

// mfrhdAddNozzleAssembly builds a cast-iron outlet boss, threaded brass collar,
// rubber seal ring, lugged screw cap, optional pentagonal wrench nut, and brass
// chain-attachment eyelet. Returns the world-space eyelet position for chains.
func mfrhdAddNozzleAssembly(
	b *mfrhdBuckets,
	origin, dir [3]float64,
	nozzleR, length float64,
	lugCount int,
	hasPentagonNut bool,
) [3]float64 {
	dx, dy, dz := mfrhdNormalize3(dir[0], dir[1], dir[2])
	u, v := mfrhdOrthoBasis([3]float64{dx, dy, dz})

	at := func(d float64) [3]float64 {
		return [3]float64{origin[0] + dx*d, origin[1] + dy*d, origin[2] + dz*d}
	}

	// Cast-iron outlet boss collar.
	bossEnd := length * 0.36
	mfrhdAddCylinder(b.body, origin, at(bossEnd), nozzleR*1.26, nozzleR*1.16, 22, true, true)

	// Machined brass threaded nozzle neck.
	brassEnd := length * 0.64
	mfrhdAddCylinder(b.brass, at(bossEnd), at(brassEnd), nozzleR*1.04, nozzleR*1.02, 22, false, true)
	// Subtle thread rings on brass neck.
	for i := 0; i < 2; i++ {
		td := bossEnd + (brassEnd-bossEnd)*(0.33+0.34*float64(i))
		mfrhdAddTorus(b.brass, at(td), [3]float64{dx, dy, dz}, nozzleR*1.04, nozzleR*0.055, 22, 6)
	}

	// Thin rubber seal gasket between brass neck and cap.
	sealEnd := brassEnd + length*0.06
	mfrhdAddCylinder(b.rubber, at(brassEnd), at(sealEnd), nozzleR*1.08, nozzleR*1.08, 22, false, false)

	// Screw-on nozzle cap.
	capEnd := length * 0.96
	mfrhdAddCylinder(b.capAccent, at(sealEnd), at(capEnd), nozzleR*1.15, nozzleR*1.08, 24, true, true)

	// Radial spanner lugs on the screw cap.
	lugDist := (sealEnd + capEnd) * 0.50
	lugLen := nozzleR * 0.42
	lugRad := math.Max(0.005, nozzleR*0.18)
	for i := 0; i < lugCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(lugCount) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		c := at(lugDist)
		p0 := [3]float64{c[0] + rx*(nozzleR*0.95), c[1] + ry*(nozzleR*0.95), c[2] + rz*(nozzleR*0.95)}
		p1 := [3]float64{c[0] + rx*(nozzleR*1.08+lugLen), c[1] + ry*(nozzleR*1.08+lugLen), c[2] + rz*(nozzleR*1.08+lugLen)}
		mfrhdAddCylinder(b.steel, p0, p1, lugRad, lugRad*0.82, 10, true, true)
	}

	// Front pentagonal wrench nut (American/Industrial) or domed Storz boss (European).
	nutEnd := capEnd + nozzleR*0.36
	if hasPentagonNut {
		mfrhdAddPrism(b.brass, at(capEnd), at(nutEnd), nozzleR*0.42, nozzleR*0.38, 5, 0.0, true, true)
	} else {
		mfrhdAddCylinder(b.steel, at(capEnd), at(nutEnd), nozzleR*0.56, nozzleR*0.36, 18, true, true)
	}

	// Small brass chain-attachment eyelet ring on top/front of cap.
	eyeCenter := at(capEnd + nozzleR*0.14)
	eyeCenter[1] += nozzleR * 0.68
	mfrhdAddTorus(b.brass, eyeCenter, [3]float64{dx, dy, dz}, nozzleR*0.22, math.Max(0.0025, nozzleR*0.065), 14, 6)
	return eyeCenter
}

// -----------------------------------------------------------------------------
// Protective Sidewalk Bollard Guards (-bollards)
// -----------------------------------------------------------------------------

func mfrhdBuildBollards(opts mfrhdOptions, rng *mfrhdRNG, b *mfrhdBuckets) {
	H := opts.Height
	R := opts.Radius

	bollardH := 0.90 * H
	bollardR := math.Max(0.042, math.Min(0.085, R*0.52))
	offsetX := R*2.55 + bollardR*2.2 + 0.08
	offsetZ := R * 0.45

	positions := [][2]float64{
		{-offsetX, offsetZ},
		{offsetX, offsetZ},
	}
	if opts.Style == mfrhdStyleIndustrial {
		// Third rear-guard bollard for factory forklift protection.
		positions = append(positions, [2]float64{0, -(R*2.50 + bollardR*2.0 + 0.08)})
	}

	for _, pos := range positions {
		bx, bz := pos[0], pos[1]
		bootH := 0.030 * bollardH
		baseR := bollardR * 1.55

		// Grounded rubber pad & bolted steel anchor plate.
		mfrhdAddCylinder(b.rubber, [3]float64{bx, 0, bz}, [3]float64{bx, bootH * 0.35, bz}, baseR*1.02, baseR*1.02, 20, true, true)
		mfrhdAddCylinder(b.darkIron, [3]float64{bx, bootH * 0.35, bz}, [3]float64{bx, bootH, bz}, baseR, baseR*0.95, 20, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
			ax := bx + math.Cos(ang)*(baseR*0.76)
			az := bz + math.Sin(ang)*(baseR*0.76)
			mfrhdAddBolt(b.steel, [3]float64{ax, bootH, az}, [3]float64{0, 1, 0}, bollardR*0.16, bollardH*0.015, bollardR*0.22, rng.float64()*math.Pi/3.0)
		}

		// Main steel bollard shaft with two reflective hazard collar stripes.
		shaftTop := bollardH - bollardR
		stripe1Y0 := bollardH * 0.68
		stripe1Y1 := bollardH * 0.75
		stripe2Y0 := bollardH * 0.80
		stripe2Y1 := bollardH * 0.87

		mfrhdAddCylinder(b.bollard, [3]float64{bx, bootH, bz}, [3]float64{bx, stripe1Y0, bz}, bollardR, bollardR, 24, false, false)
		mfrhdAddCylinder(b.bollardStripe, [3]float64{bx, stripe1Y0, bz}, [3]float64{bx, stripe1Y1, bz}, bollardR*1.015, bollardR*1.015, 24, true, true)
		mfrhdAddCylinder(b.bollard, [3]float64{bx, stripe1Y1, bz}, [3]float64{bx, stripe2Y0, bz}, bollardR, bollardR, 24, false, false)
		mfrhdAddCylinder(b.bollardStripe, [3]float64{bx, stripe2Y0, bz}, [3]float64{bx, stripe2Y1, bz}, bollardR*1.015, bollardR*1.015, 24, true, true)
		if shaftTop > stripe2Y1 {
			mfrhdAddCylinder(b.bollard, [3]float64{bx, stripe2Y1, bz}, [3]float64{bx, shaftTop, bz}, bollardR, bollardR, 24, false, false)
		}

		// Hemispherical domed steel top cap.
		domeBase := math.Max(shaftTop, stripe2Y1)
		domeH := bollardH - domeBase
		if domeH > 1e-4 {
			mfrhdAddHemisphereCap(b.bollard, bx, domeBase, bz, bollardR, domeH, 24, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder & Primitives
// -----------------------------------------------------------------------------

type mfrhdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfrhdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfrhdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfrhdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfrhdSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mfrhdGroundToZero(buckets []*mfrhdSubmesh) {
	minY := math.Inf(1)
	for _, m := range buckets {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, m := range buckets {
		for i := range m.positions {
			m.positions[i].Y += dy
		}
	}
}

func mfrhdAddBox(m *mfrhdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mfrhdAddOrientedBox(m, mfrhdTranslate(cx, cy, cz), sx, sy, sz)
}

func mfrhdAddOrientedBox(m *mfrhdSubmesh, xf mfrhdTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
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
		wn := xf.vec(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wp := xf.point(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = m.addVertex(wp[0], wp[1], wp[2], wn[0], wn[1], wn[2], uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mfrhdAddCylinder(m *mfrhdSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mfrhdOrthoBasis([3]float64{ax, ay, az})
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		nx, ny, nz := mfrhdNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, t, 0)
		ring1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capRing[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capRing[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mfrhdAddPrism builds a flat-shaded regular N-gon prism (e.g., octagonal flange,
// hex bolt head, pentagonal operating nut) along axis p0 -> p1.
func mfrhdAddPrism(m *mfrhdSubmesh, p0, p1 [3]float64, r0, r1 float64, sides int, rotOffset float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mfrhdOrthoBasis([3]float64{ax, ay, az})

	pt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (u[0]*ca+v[0]*sa)*r,
			base[1] + (u[1]*ca+v[1]*sa)*r,
			base[2] + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)*2.0*math.Pi/float64(sides)
		a1 := rotOffset + float64(i+1)*2.0*math.Pi/float64(sides)
		q0 := pt(p0, r0, a0)
		q1 := pt(p0, r0, a1)
		q2 := pt(p1, r1, a1)
		q3 := pt(p1, r1, a0)

		e1x, e1y, e1z := q1[0]-q0[0], q1[1]-q0[1], q1[2]-q0[2]
		e2x, e2y, e2z := q3[0]-q0[0], q3[1]-q0[1], q3[2]-q0[2]
		nx, ny, nz := mfrhdCross3(e1x, e1y, e1z, e2x, e2y, e2z)
		nx, ny, nz = mfrhdNormalize3(nx, ny, nz)

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		i0 := m.addVertex(q0[0], q0[1], q0[2], nx, ny, nz, u0, 0)
		i1 := m.addVertex(q1[0], q1[1], q1[2], nx, ny, nz, u1, 0)
		i2 := m.addVertex(q2[0], q2[1], q2[2], nx, ny, nz, u1, 1)
		i3 := m.addVertex(q3[0], q3[1], q3[2], nx, ny, nz, u0, 1)
		m.addQuad(i0, i1, i2, i3)
	}

	if cap0 && r0 > 1e-9 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := rotOffset + float64(i)*2.0*math.Pi/float64(sides)
			q := pt(p0, r0, ang)
			ring[i] = m.addVertex(q[0], q[1], q[2], -ax, -ay, -az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			m.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := rotOffset + float64(i)*2.0*math.Pi/float64(sides)
			q := pt(p1, r1, ang)
			ring[i] = m.addVertex(q[0], q[1], q[2], ax, ay, az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			m.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

// mfrhdAddLathe revolves a (radius, y) profile around the Y axis with smooth normals.
func mfrhdAddLathe(m *mfrhdSubmesh, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == len(profile)-1 {
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward radial normal is perpendicular to tangent (dr, dy): (dy, -dr).
		nr, ny := dy, -dr
		if math.Hypot(nr, ny) < 1e-9 {
			nr, ny = 1, 0
		}
		vCoord := float64(j) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVertex(r*ca, y, r*sa, nr*ca, ny, nr*sa, uCoord, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
}

// mfrhdAddFlutedBarrel creates a vertically fluted/ribbed cast-iron barrel with
// smoothly tapered end transitions and analytical surface normals.
func mfrhdAddFlutedBarrel(m *mfrhdSubmesh, y0, y1, rBottom, rTop float64, flutes int, fluteAmp float64, segs int) {
	if segs < flutes*3 {
		segs = flutes * 3
	}
	vSteps := 8
	rings := make([][]uint32, vSteps+1)
	for j := 0; j <= vSteps; j++ {
		vf := float64(j) / float64(vSteps)
		y := y0 + (y1-y0)*vf
		baseR := rBottom + (rTop-rBottom)*vf
		// Smoothly fade flutes in at the bottom and out at the top.
		env := math.Sin(math.Pi * vf)
		env = math.Min(1.0, env*2.4)
		amp := fluteAmp * env

		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uf := float64(i) / float64(segs)
			ang := uf * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			k := float64(flutes)
			r := baseR + amp*math.Cos(k*ang)
			drdAng := -amp * k * math.Sin(k*ang)

			// Tangent along angle: (-r*sin + dr*cos, 0, r*cos + dr*sin)
			tx := -r*sa + drdAng*ca
			tz := r*ca + drdAng*sa
			// Outward horizontal normal perpendicular to angular tangent: (tz, slopeY, -tx)
			slope := (rBottom - rTop) / math.Max(1e-6, y1-y0)
			nx, ny, nz := mfrhdNormalize3(tz, slope*math.Hypot(tx, tz), -tx)
			ring[i] = m.addVertex(r*ca, y, r*sa, nx, ny, nz, uf, vf)
		}
		rings[j] = ring
	}
	for j := 0; j < vSteps; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
}

// mfrhdAddHemisphereCap adds a smooth domed cap centered at (cx, y0, cz) with height domeH.
func mfrhdAddHemisphereCap(m *mfrhdSubmesh, cx, y0, cz, radius, domeH float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 2 {
		rings = 2
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		phi := (float64(j) / float64(rings)) * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		r := radius * cp
		y := y0 + domeH*sp
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uf := float64(i) / float64(segs)
			ang := uf * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := cp * ca / math.Max(1e-6, radius)
			ny := sp / math.Max(1e-6, domeH)
			nz := cp * sa / math.Max(1e-6, radius)
			row[i] = m.addVertex(cx+r*ca, y, cz+r*sa, nx, ny, nz, uf, float64(j)/float64(rings))
		}
		grid[j] = row
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(grid[j][i], grid[j+1][i], grid[j+1][i+1], grid[j][i+1])
		}
	}
}

// mfrhdAddTorus builds a smooth torus centered at center with normal axis.
func mfrhdAddTorus(m *mfrhdSubmesh, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax, ay, az := mfrhdNormalize3(axis[0], axis[1], axis[2])
	u, v := mfrhdOrthoBasis([3]float64{ax, ay, az})

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rx := u[0]*ct + v[0]*st
		ry := u[1]*ct + v[1]*st
		rz := u[2]*ct + v[2]*st

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := rx*cp + ax*sp
			ny := ry*cp + ay*sp
			nz := rz*cp + az*sp
			px := center[0] + rx*majorR + nx*minorR
			py := center[1] + ry*majorR + ny*minorR
			pz := center[2] + rz*majorR + nz*minorR
			row[j] = m.addVertex(px, py, pz, nx, ny, nz, uf, vf)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mfrhdAddBolt adds a flat washer and hex bolt head seated on a flange at pos.
func mfrhdAddBolt(m *mfrhdSubmesh, pos, normal [3]float64, headR, headH, washerR, rot float64) {
	nx, ny, nz := mfrhdNormalize3(normal[0], normal[1], normal[2])
	washerH := headH * 0.25
	wEnd := [3]float64{pos[0] + nx*washerH, pos[1] + ny*washerH, pos[2] + nz*washerH}
	hEnd := [3]float64{pos[0] + nx*(washerH+headH), pos[1] + ny*(washerH+headH), pos[2] + nz*(washerH+headH)}
	mfrhdAddCylinder(m, pos, wEnd, washerR, washerR, 12, false, true)
	mfrhdAddPrism(m, wEnd, hEnd, headR, headR*0.95, 6, rot, true, true)
}

// mfrhdAddChain builds a catenary-like hanging retention chain between start and
// end made of alternating perpendicular oval/torus links.
func mfrhdAddChain(m *mfrhdSubmesh, start, end [3]float64, sag, linkLen, linkRad float64) {
	dx, dy, dz := end[0]-start[0], end[1]-start[1], end[2]-start[2]
	chord := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if chord < 1e-4 {
		return
	}
	approxLen := chord + 2.2*sag
	nLinks := int(math.Round(approxLen / math.Max(0.006, linkLen*0.72)))
	if nLinks < 4 {
		nLinks = 4
	}
	if nLinks > 26 {
		nLinks = 26
	}

	eval := func(t float64) [3]float64 {
		drop := 4.0 * t * (1.0 - t) * sag
		return [3]float64{
			start[0] + dx*t,
			start[1] + dy*t - drop,
			start[2] + dz*t,
		}
	}

	majorR := linkLen * 0.44
	for i := 0; i < nLinks; i++ {
		t := (float64(i) + 0.5) / float64(nLinks)
		t0 := math.Max(0, t-0.02)
		t1 := math.Min(1, t+0.02)
		c := eval(t)
		p0 := eval(t0)
		p1 := eval(t1)
		tx, ty, tz := mfrhdNormalize3(p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2])
		u, v := mfrhdOrthoBasis([3]float64{tx, ty, tz})
		axis := u
		if i%2 == 1 {
			axis = v
		}
		mfrhdAddTorus(m, c, axis, majorR, linkRad, 10, 6)
	}
}

// -----------------------------------------------------------------------------
// Rigid 3D Transforms, Math, Deterministic PRNG, Color & Atomic File Helpers
// -----------------------------------------------------------------------------

type mfrhdTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mfrhdIdentity() mfrhdTransform {
	return mfrhdTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mfrhdTranslate(x, y, z float64) mfrhdTransform {
	t := mfrhdIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mfrhdRotY(rad float64) mfrhdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mfrhdTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mfrhdRotZ(rad float64) mfrhdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mfrhdTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mfrhdTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mfrhdTransform) point(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func mfrhdMul(a, b mfrhdTransform) mfrhdTransform {
	return mfrhdTransform{
		pos:   a.point(b.pos[0], b.pos[1], b.pos[2]),
		right: a.vec(b.right[0], b.right[1], b.right[2]),
		up:    a.vec(b.up[0], b.up[1], b.up[2]),
		fwd:   a.vec(b.fwd[0], b.fwd[1], b.fwd[2]),
	}
}

func mfrhdCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mfrhdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfrhdOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mfrhdCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mfrhdNormalize3(ux, uy, uz)
	vx, vy, vz := mfrhdCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mfrhdNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

type mfrhdRNG struct {
	state uint64
}

func mfrhdNewRNG(seed int64) *mfrhdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrhdRNG{state: s}
}

func (r *mfrhdRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrhdRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mfrhdSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mfrhdSRGBToLinear(float64(r) / 255.0),
		mfrhdSRGBToLinear(float64(g) / 255.0),
		mfrhdSRGBToLinear(float64(b) / 255.0),
	}
}

func mfrhdSRGBToLinear(c float64) float64 {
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

func mfrhdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfrhdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfrhdCleanZero(v[0]), mfrhdCleanZero(v[1]), mfrhdCleanZero(v[2])}
}

func mfrhdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhydrant-*.tmp")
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
