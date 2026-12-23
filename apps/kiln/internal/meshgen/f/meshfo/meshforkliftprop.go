package meshfo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mflkpDefaultStyle    = "warehouse"
	mflkpDefaultLift     = 0.15
	mflkpDefaultLit      = true
	mflkpDefaultSeed     = int64(1)
	mflkpDefaultMaterial = ""

	mflkpMinWidth  = 0.7
	mflkpMaxWidth  = 4.0
	mflkpMinLength = 1.4
	mflkpMaxLength = 7.0
	mflkpMinHeight = 1.4
	mflkpMaxHeight = 5.5
)

var MeshforkliftpropCommand = &clikit.Command{
	Name:    "meshforkliftprop",
	Summary: "Generate procedural warehouse electric, rough-terrain yard, and sci-fi zero-G cargo exoloader forklift GLBs (warehouse, yard, scifi)",
	Define:  mflkpDefine,
}

type mflkpOptions struct {
	Style    string
	Width    float64
	Length   float64
	Height   float64
	Lift     float64
	Material string
	Lit      bool
	Seed     int64
}

type mflkpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Length    float64    `json:"length"`
	Height    float64    `json:"height"`
	Lift      float64    `json:"lift"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mflkpResult struct {
	clikit.Result
	mflkpReport
}

func mflkpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		length   float64
		height   float64
		lift     float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mflkpDefaultStyle, "forklift `style`: warehouse, yard, or scifi")
	fs.Float64Var(&width, "width", 0, "overall chassis `width` in meters (0 uses style default, else 0.7..4.0)")
	fs.Float64Var(&length, "length", 0, "overall forklift `length` in meters (0 uses style default, else 1.4..7.0)")
	fs.Float64Var(&height, "height", 0, "overall canopy/mast `height` in meters (0 uses style default, else 1.4..5.5)")
	fs.Float64Var(&lift, "lift", mflkpDefaultLift, "normalized fork carriage `elevation` (0.0..1.0)")
	fs.StringVar(&material, "material", mflkpDefaultMaterial, "body finish `preset`: safety-yellow, industrial-orange, military-olive, steel-grey, or scifi-white (empty uses style default)")
	fs.BoolVar(&lit, "lit", mflkpDefaultLit, "enable emissive amber strobe beacon and work headlights")
	fs.Int64Var(&seed, "seed", mflkpDefaultSeed, "deterministic PRNG `seed` for tire tread and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh forkliftprop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh forkliftprop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "warehouse", "yard", "scifi":
		default:
			return clikit.Usagef("-style must be warehouse, yard, or scifi, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			if _, ok := mflkpMaterialPreset(material); !ok {
				return clikit.Usagef("-material must be safety-yellow, industrial-orange, military-olive, steel-grey, or scifi-white, got %q", material)
			}
		}

		if !mflkpIsFinite(width) || (width != 0 && (width < mflkpMinWidth || width > mflkpMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mflkpMinWidth, mflkpMaxWidth, width)
		}
		if !mflkpIsFinite(length) || (length != 0 && (length < mflkpMinLength || length > mflkpMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mflkpMinLength, mflkpMaxLength, length)
		}
		if !mflkpIsFinite(height) || (height != 0 && (height < mflkpMinHeight || height > mflkpMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mflkpMinHeight, mflkpMaxHeight, height)
		}
		if !mflkpIsFinite(lift) || lift < 0 || lift > 1 {
			return clikit.Usagef("-lift must be in [0.0, 1.0], got %v", lift)
		}

		opts := mflkpOptions{
			Style:    style,
			Width:    width,
			Length:   length,
			Height:   height,
			Lift:     lift,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mflkpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflkpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshforkliftprop"},
			mflkpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, length=%.2f, height=%.2f, lift=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Length, rep.Height, rep.Lift, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mflkpStyleDefaults struct {
	width    float64
	length   float64
	height   float64
	material string
}

func mflkpDefaultsForStyle(style string) mflkpStyleDefaults {
	switch style {
	case "yard":
		return mflkpStyleDefaults{
			width:    1.85,
			length:   3.80,
			height:   2.55,
			material: "industrial-orange",
		}
	case "scifi":
		return mflkpStyleDefaults{
			width:    1.65,
			length:   3.50,
			height:   2.40,
			material: "scifi-white",
		}
	default: // warehouse
		return mflkpStyleDefaults{
			width:    1.22,
			length:   3.10,
			height:   2.18,
			material: "safety-yellow",
		}
	}
}

type mflkpPaintPreset struct {
	color     math3d.Vec4
	roughness float32
	metallic  float32
	clearcoat float32
}

func mflkpMaterialPreset(name string) (mflkpPaintPreset, bool) {
	switch name {
	case "safety-yellow":
		return mflkpPaintPreset{
			color:     math3d.Vec4{X: 0.94, Y: 0.68, Z: 0.05, W: 1.0},
			roughness: 0.36,
			metallic:  0.14,
			clearcoat: 0.32,
		}, true
	case "industrial-orange":
		return mflkpPaintPreset{
			color:     math3d.Vec4{X: 0.89, Y: 0.34, Z: 0.05, W: 1.0},
			roughness: 0.44,
			metallic:  0.18,
			clearcoat: 0.18,
		}, true
	case "military-olive":
		return mflkpPaintPreset{
			color:     math3d.Vec4{X: 0.27, Y: 0.32, Z: 0.20, W: 1.0},
			roughness: 0.66,
			metallic:  0.12,
			clearcoat: 0.04,
		}, true
	case "steel-grey":
		return mflkpPaintPreset{
			color:     math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1.0},
			roughness: 0.42,
			metallic:  0.64,
			clearcoat: 0.12,
		}, true
	case "scifi-white":
		return mflkpPaintPreset{
			color:     math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
			roughness: 0.28,
			metallic:  0.22,
			clearcoat: 0.45,
		}, true
	default:
		return mflkpPaintPreset{}, false
	}
}

type mflkpMaterials struct {
	body      *mflkpSubmesh
	steel     *mflkpSubmesh
	chrome    *mflkpSubmesh
	rubber    *mflkpSubmesh
	cabin     *mflkpSubmesh
	beacon    *mflkpSubmesh
	headlight *mflkpSubmesh
}

type mflkpMatDef struct {
	sub *mflkpSubmesh
	mat scenemodel.Material
}

func mflkpMaterialDefs(style, matPreset string, lit bool, mats *mflkpMaterials) []mflkpMatDef {
	paint, ok := mflkpMaterialPreset(matPreset)
	if !ok {
		paint, _ = mflkpMaterialPreset("safety-yellow")
	}

	steelColor := math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1.0}
	steelRough := float32(0.46)
	steelMetal := float32(0.84)

	cabinColor := math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0}
	cabinRough := float32(0.76)

	if style == "scifi" {
		steelColor = math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.31, W: 1.0}
		steelRough = 0.34
		steelMetal = 0.88
		cabinColor = math3d.Vec4{X: 0.12, Y: 0.16, Z: 0.22, W: 1.0}
		cabinRough = 0.62
	} else if style == "yard" {
		steelColor = math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0}
		steelRough = 0.56
		steelMetal = 0.80
	}

	beaconBase := math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.04, W: 1.0}
	beaconEmissive := math3d.Vec3{}
	headBase := math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.32, W: 1.0}
	headEmissive := math3d.Vec3{}

	if lit {
		beaconBase = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.06, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 3.4, Y: 1.75, Z: 0.12}
		if style == "scifi" {
			headBase = math3d.Vec4{X: 0.72, Y: 0.94, Z: 1.0, W: 1.0}
			headEmissive = math3d.Vec3{X: 1.6, Y: 2.8, Z: 3.4}
		} else {
			headBase = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.86, W: 1.0}
			headEmissive = math3d.Vec3{X: 2.9, Y: 2.7, Z: 2.2}
		}
	}

	return []mflkpMatDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "forklift_body",
				BaseColor: paint.color,
				Roughness: paint.roughness,
				Metallic:  paint.metallic,
				Clearcoat: paint.clearcoat,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "forklift_steel",
				BaseColor: steelColor,
				Roughness: steelRough,
				Metallic:  steelMetal,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "forklift_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.96,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "forklift_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.09, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.cabin,
			mat: scenemodel.Material{
				Name:      "forklift_cabin",
				BaseColor: cabinColor,
				Roughness: cabinRough,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "forklift_beacon",
				BaseColor: beaconBase,
				Emissive:  beaconEmissive,
				Roughness: 0.22,
				Metallic:  0.05,
				Clearcoat: 0.55,
			},
		},
		{
			sub: mats.headlight,
			mat: scenemodel.Material{
				Name:      "forklift_headlight",
				BaseColor: headBase,
				Emissive:  headEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
				Clearcoat: 0.48,
			},
		},
	}
}

func mflkpBuild(opts mflkpOptions) (*scenemodel.Built, mflkpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mflkpDefaultStyle
	}
	switch style {
	case "warehouse", "yard", "scifi":
	default:
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: unsupported style %q", opts.Style)
	}

	defs := mflkpDefaultsForStyle(style)
	width := opts.Width
	if width == 0 {
		width = defs.width
	}
	length := opts.Length
	if length == 0 {
		length = defs.length
	}
	height := opts.Height
	if height == 0 {
		height = defs.height
	}
	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = defs.material
	}
	if _, ok := mflkpMaterialPreset(matPreset); !ok {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: unsupported material preset %q", opts.Material)
	}

	if !mflkpIsFinite(width) || width < mflkpMinWidth || width > mflkpMaxWidth {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: width out of range: %v", width)
	}
	if !mflkpIsFinite(length) || length < mflkpMinLength || length > mflkpMaxLength {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: length out of range: %v", length)
	}
	if !mflkpIsFinite(height) || height < mflkpMinHeight || height > mflkpMaxHeight {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: height out of range: %v", height)
	}
	if !mflkpIsFinite(opts.Lift) || opts.Lift < 0 || opts.Lift > 1 {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: lift out of range: %v", opts.Lift)
	}

	resolved := mflkpOptions{
		Style:    style,
		Width:    width,
		Length:   length,
		Height:   height,
		Lift:     opts.Lift,
		Material: matPreset,
		Lit:      opts.Lit,
		Seed:     opts.Seed,
	}

	mats := &mflkpMaterials{
		body:      &mflkpSubmesh{},
		steel:     &mflkpSubmesh{},
		chrome:    &mflkpSubmesh{},
		rubber:    &mflkpSubmesh{},
		cabin:     &mflkpSubmesh{},
		beacon:    &mflkpSubmesh{},
		headlight: &mflkpSubmesh{},
	}
	rng := mflkpNewRNG(resolved.Seed)

	mflkpBuildForklift(resolved, rng, mats)
	mflkpGroundAssembly(mats)

	matDefs := mflkpMaterialDefs(style, matPreset, resolved.Lit, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forklift")
	if err := root.AddChild(node); err != nil {
		return nil, mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forklift": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forklift",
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

	rep := mflkpReport{
		Style:     style,
		Material:  matPreset,
		Width:     width,
		Length:    length,
		Height:    height,
		Lift:      opts.Lift,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mflkpCleanVec3(bMin),
		BoundsMax: mflkpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mflkpWriteGLB(outPath string, opts mflkpOptions) (mflkpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mflkpReport{}, errors.New("gen mesh forkliftprop: output path is required")
	}
	built, rep, err := mflkpBuild(opts)
	if err != nil {
		return mflkpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: mkdir: %w", err)
	}
	if err := mflkpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflkpReport{}, fmt.Errorf("gen mesh forkliftprop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Procedural Forklift Geometry Builder
// ============================================================================

type mflkpLayout struct {
	style      string
	W, L, H    float64
	bodyLen    float64
	forkLen    float64
	zRear      float64
	zFront     float64
	zMast      float64
	zFrontAxle float64
	zRearAxle  float64
	frontWheel float64
	rearWheel  float64
	frontTireW float64
	rearTireW  float64
	groundClr  float64
	deckY      float64
	hoodTopY   float64
	canopyY    float64
	mastBaseY  float64
	mastTopY   float64
	lift       float64
}

func mflkpComputeLayout(opts mflkpOptions) mflkpLayout {
	W, L, H := opts.Width, opts.Length, opts.Height
	bodyFrac := 0.64
	frontRFrac := 0.14
	rearRFrac := 0.105
	frontWFrac := 0.16
	rearWFrac := 0.13
	groundFrac := 0.085

	switch opts.Style {
	case "yard":
		bodyFrac = 0.66
		frontRFrac = 0.205
		rearRFrac = 0.155
		frontWFrac = 0.21
		rearWFrac = 0.17
		groundFrac = 0.145
	case "scifi":
		bodyFrac = 0.65
		frontRFrac = 0.165
		rearRFrac = 0.145
		frontWFrac = 0.17
		rearWFrac = 0.16
		groundFrac = 0.12
	}

	bodyLen := L * bodyFrac
	forkLen := L - bodyLen
	zRear := -bodyLen * 0.56
	zFront := bodyLen * 0.44
	zMast := zFront + 0.07*bodyLen

	frontWheel := H * frontRFrac
	rearWheel := H * rearRFrac
	frontTireW := W * frontWFrac
	rearTireW := W * rearWFrac
	groundClr := H * groundFrac

	zFrontAxle := zFront - frontWheel*0.85
	zRearAxle := zRear + rearWheel*1.12
	deckY := groundClr + H*0.14
	hoodTopY := deckY + H*0.21
	canopyY := H * 0.96
	mastBaseY := groundClr + H*0.04
	mastTopY := H * 0.99

	return mflkpLayout{
		style:      opts.Style,
		W:          W,
		L:          L,
		H:          H,
		bodyLen:    bodyLen,
		forkLen:    forkLen,
		zRear:      zRear,
		zFront:     zFront,
		zMast:      zMast,
		zFrontAxle: zFrontAxle,
		zRearAxle:  zRearAxle,
		frontWheel: frontWheel,
		rearWheel:  rearWheel,
		frontTireW: frontTireW,
		rearTireW:  rearTireW,
		groundClr:  groundClr,
		deckY:      deckY,
		hoodTopY:   hoodTopY,
		canopyY:    canopyY,
		mastBaseY:  mastBaseY,
		mastTopY:   mastTopY,
		lift:       opts.Lift,
	}
}

func mflkpBuildForklift(opts mflkpOptions, rng *mflkpRNG, mats *mflkpMaterials) {
	lay := mflkpComputeLayout(opts)

	mflkpBuildWheelsAndAxles(lay, rng, mats)
	mflkpBuildChassisAndCounterweight(lay, rng, mats)
	mflkpBuildOperatorStation(lay, rng, mats)
	mflkpBuildROPSCanopy(lay, rng, mats)
	mflkpBuildMastAndForks(lay, rng, mats)
	mflkpBuildLightsAndBeacon(lay, rng, mats)
}

func mflkpBuildWheelsAndAxles(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	halfTrackFront := lay.W*0.5 - lay.frontTireW*0.48
	rearInset := 0.56
	if lay.style == "yard" {
		rearInset = 0.50
	} else if lay.style == "scifi" {
		rearInset = 0.52
	}
	halfTrackRear := lay.W*0.5 - lay.rearTireW*rearInset

	// Solid axle beams.
	mflkpAddCylinder(mats.steel,
		mflkpV3(-halfTrackFront, lay.frontWheel, lay.zFrontAxle),
		mflkpV3(halfTrackFront, lay.frontWheel, lay.zFrontAxle),
		lay.frontWheel*0.18, lay.frontWheel*0.18, 12, true)
	mflkpAddCylinder(mats.steel,
		mflkpV3(-halfTrackRear, lay.rearWheel, lay.zRearAxle),
		mflkpV3(halfTrackRear, lay.rearWheel, lay.zRearAxle),
		lay.rearWheel*0.17, lay.rearWheel*0.17, 12, true)

	// Central differential housing on front drive axle.
	mflkpAddSphere(mats.steel, mflkpV3(0, lay.frontWheel, lay.zFrontAxle), lay.frontWheel*0.30, 12, 8)

	// 4 wheels.
	treadPhase := rng.Float64() * 0.4
	for _, side := range []float64{-1, 1} {
		mflkpAddWheel(mats, lay.style, mflkpV3(side*halfTrackFront, lay.frontWheel, lay.zFrontAxle),
			lay.frontWheel, lay.frontTireW, side, treadPhase, true)
		mflkpAddWheel(mats, lay.style, mflkpV3(side*halfTrackRear, lay.rearWheel, lay.zRearAxle),
			lay.rearWheel, lay.rearTireW, side, treadPhase+0.2, false)
	}
}

func mflkpAddWheel(mats *mflkpMaterials, style string, center math3d.Vec3, radius, width, side, phase float64, isFront bool) {
	halfW := width * 0.5
	xIn := float64(center.X) - side*halfW
	xOut := float64(center.X) + side*halfW
	yC := float64(center.Y)
	zC := float64(center.Z)

	// Main rubber tire carcass.
	mflkpAddCylinder(mats.rubber, mflkpV3(xIn, yC, zC), mflkpV3(xOut, yC, zC), radius*0.97, radius*0.97, 24, true)
	// Rounded outer sidewall shoulder rings.
	mflkpAddTorus(mats.rubber, mflkpV3(float64(center.X)+side*halfW*0.72, yC, zC), mflkpV3(1, 0, 0), radius*0.82, radius*0.16, 22, 8)
	mflkpAddTorus(mats.rubber, mflkpV3(float64(center.X)-side*halfW*0.72, yC, zC), mflkpV3(1, 0, 0), radius*0.82, radius*0.16, 22, 8)

	// Tread lugs around tire circumference.
	lugCount := 14
	lugHeight := radius * 0.035
	lugThick := radius * 0.09
	if style == "yard" {
		lugCount = 16
		lugHeight = radius * 0.085
		lugThick = radius * 0.13
	} else if style == "scifi" {
		lugCount = 12
		lugHeight = radius * 0.055
		lugThick = radius * 0.12
	}
	for i := 0; i < lugCount; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(lugCount)
		ny := math.Cos(ang)
		nz := math.Sin(ang)
		rLug := radius*0.96 + lugHeight*0.45
		pos := mflkpV3(float64(center.X), yC+ny*rLug, zC+nz*rLug)
		radDir := mflkpV3(0, ny, nz)
		tanDir := mflkpV3(0, -nz, ny)
		mflkpAddOrientedBox(mats.rubber, pos, mflkpV3(1, 0, 0), radDir, tanDir, width*0.88, lugHeight, lugThick)
	}

	// Metallic wheel rim & recessed dish.
	rimR := radius * 0.56
	if style == "warehouse" {
		rimR = radius * 0.54
	} else if style == "scifi" {
		rimR = radius * 0.62
	}
	mflkpAddCylinder(mats.steel,
		mflkpV3(float64(center.X)-side*halfW*0.92, yC, zC),
		mflkpV3(float64(center.X)+side*halfW*0.94, yC, zC),
		rimR, rimR, 18, true)

	// Outer rim lip ring.
	mflkpAddTorus(mats.chrome,
		mflkpV3(float64(center.X)+side*halfW*0.90, yC, zC),
		mflkpV3(1, 0, 0), rimR*0.92, rimR*0.08, 18, 6)

	// Center axle hub cap.
	mflkpAddCylinder(mats.chrome,
		mflkpV3(float64(center.X)+side*halfW*0.86, yC, zC),
		mflkpV3(float64(center.X)+side*halfW*1.08, yC, zC),
		rimR*0.34, rimR*0.26, 12, true)

	// Lug nuts arranged in bolt circle.
	lugBolts := 6
	if isFront {
		lugBolts = 8
	}
	boltR := rimR * 0.58
	for i := 0; i < lugBolts; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(lugBolts)
		by := yC + math.Cos(ang)*boltR
		bz := zC + math.Sin(ang)*boltR
		mflkpAddCylinder(mats.chrome,
			mflkpV3(float64(center.X)+side*halfW*0.90, by, bz),
			mflkpV3(float64(center.X)+side*halfW*1.03, by, bz),
			rimR*0.075, rimR*0.065, 6, true)
	}

	// Sci-fi armored wheel fender/grav-ring accent.
	if style == "scifi" {
		mflkpAddTorus(mats.headlight,
			mflkpV3(float64(center.X)+side*halfW*0.98, yC, zC),
			mflkpV3(1, 0, 0), rimR*0.76, rimR*0.045, 18, 6)
	}
}

func mflkpBuildChassisAndCounterweight(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	innerW := lay.W - 2.0*lay.frontTireW - 0.04
	if innerW < lay.W*0.44 {
		innerW = lay.W * 0.44
	}
	chassisW := lay.W * 0.86
	if lay.style == "yard" {
		chassisW = lay.W * 0.72
	}

	// Lower steel underbody frame rails.
	railH := (lay.deckY - lay.groundClr) * 0.65
	railY := lay.groundClr + railH*0.5
	mflkpAddBox(mats.steel, mflkpV3(0, railY, (lay.zRear+lay.zFront)*0.5), innerW*0.92, railH, lay.bodyLen*0.92)

	// Main painted chassis side skirts between front & rear wheel wells.
	midZ := (lay.zFrontAxle + lay.zRearAxle) * 0.5
	midLen := (lay.zFrontAxle - lay.zRearAxle) - (lay.frontWheel+lay.rearWheel)*0.92
	if midLen < lay.bodyLen*0.22 {
		midLen = lay.bodyLen * 0.22
	}
	sideH := lay.hoodTopY - lay.groundClr
	mflkpAddBox(mats.body, mflkpV3(0, lay.groundClr+sideH*0.42, midZ), chassisW, sideH*0.64, midLen)

	// Operator entry step cutouts (steel anti-slip step plates on both sides).
	stepW := lay.W * 0.12
	stepY := lay.groundClr + (lay.deckY-lay.groundClr)*0.45
	for _, side := range []float64{-1, 1} {
		mflkpAddBox(mats.steel, mflkpV3(side*(chassisW*0.5+stepW*0.25), stepY, midZ+midLen*0.14), stepW, 0.035, midLen*0.46)
	}

	// Front cowl / dash bulkhead rising behind mast.
	cowlZ := lay.zFront - lay.bodyLen*0.09
	cowlH := lay.hoodTopY - lay.deckY + lay.H*0.13
	mflkpAddBox(mats.body, mflkpV3(0, lay.deckY+cowlH*0.45, cowlZ), chassisW*0.92, cowlH*0.90, lay.bodyLen*0.18)

	// Front wheel fenders / mudguards.
	fenderY := lay.frontWheel*2.0 + 0.055
	for _, side := range []float64{-1, 1} {
		fx := side * (lay.W*0.5 - lay.frontTireW*0.48)
		mflkpAddBox(mats.body, mflkpV3(fx, fenderY, lay.zFrontAxle), lay.frontTireW*1.08, 0.04, lay.frontWheel*1.55)
		if lay.style == "yard" {
			// Rear mudguards on rough-terrain yard forklift.
			rx := side * (lay.W*0.5 - lay.rearTireW*0.50)
			mflkpAddBox(mats.body, mflkpV3(rx, lay.rearWheel*2.0+0.05, lay.zRearAxle), lay.rearTireW*1.08, 0.04, lay.rearWheel*1.45)
		}
	}

	// Heavy cast counterweight block at rear (-Z).
	cwLen := lay.bodyLen * 0.30
	cwZ := lay.zRear + cwLen*0.48
	cwH := (lay.hoodTopY - lay.groundClr) * 1.05
	cwBaseY := lay.groundClr + 0.04
	// Lower counterweight core.
	mflkpAddBox(mats.body, mflkpV3(0, cwBaseY+cwH*0.42, cwZ), chassisW*0.96, cwH*0.84, cwLen*0.88)
	// Rounded rear counterweight curve (vertical cylinder blending rear corners).
	cwCurveR := chassisW * 0.46
	mflkpAddCylinder(mats.body,
		mflkpV3(0, cwBaseY+0.02, lay.zRear+cwCurveR*0.52),
		mflkpV3(0, cwBaseY+cwH*0.88, lay.zRear+cwCurveR*0.52),
		cwCurveR, cwCurveR*0.94, 20, true)
	// Upper chamfered counterweight deck.
	mflkpAddBox(mats.body, mflkpV3(0, cwBaseY+cwH*0.90, cwZ+cwLen*0.06), chassisW*0.86, cwH*0.18, cwLen*0.76)

	// Rear counterweight cooling exhaust louver slats & tow pin recess.
	louverZ := lay.zRear - cwCurveR*0.42
	for i := 0; i < 4; i++ {
		ly := cwBaseY + cwH*(0.28+float64(i)*0.12)
		mflkpAddBox(mats.steel, mflkpV3(0, ly, louverZ), chassisW*0.46, 0.024, 0.04)
	}
	// Heavy rear steel tow pin.
	mflkpAddCylinder(mats.chrome,
		mflkpV3(0, cwBaseY+cwH*0.26, louverZ-0.02),
		mflkpV3(0, cwBaseY+cwH*0.48, louverZ-0.02),
		0.024, 0.024, 10, true)

	// Rubber rear bumper strips.
	for _, side := range []float64{-1, 1} {
		mflkpAddBox(mats.rubber, mflkpV3(side*chassisW*0.36, cwBaseY+cwH*0.14, louverZ+0.03), chassisW*0.18, 0.07, 0.06)
	}

	// Engine / battery compartment hood behind operator seat.
	hoodZ := (cwZ + midZ) * 0.52
	hoodLen := lay.bodyLen * 0.34
	hoodH := lay.hoodTopY - lay.deckY
	mflkpAddBox(mats.body, mflkpV3(0, lay.deckY+hoodH*0.5, hoodZ), chassisW*0.78, hoodH, hoodLen)

	// Side ventilation louvers on engine/battery hood.
	ventCount := 4 + int(rng.Float64()*2.0)
	for _, side := range []float64{-1, 1} {
		vx := side * (chassisW*0.39 + 0.01)
		for i := 0; i < ventCount; i++ {
			vz := hoodZ - hoodLen*0.30 + float64(i)*hoodLen*0.60/float64(ventCount-1)
			mflkpAddBox(mats.steel, mflkpV3(vx, lay.deckY+hoodH*0.52, vz), 0.025, hoodH*0.46, 0.025)
		}
	}

	// Style-specific powerpack details.
	switch lay.style {
	case "yard":
		// Vertical chrome diesel exhaust stack + muffler + air intake pre-cleaner.
		exX := chassisW * 0.36
		exZ := lay.zRear + cwLen*0.55
		mflkpAddCylinder(mats.steel, mflkpV3(exX, lay.hoodTopY, exZ), mflkpV3(exX, lay.hoodTopY+lay.H*0.20, exZ), 0.055, 0.055, 12, true)
		mflkpAddCylinder(mats.chrome, mflkpV3(exX, lay.hoodTopY+lay.H*0.18, exZ), mflkpV3(exX, lay.canopyY-0.06, exZ), 0.032, 0.030, 12, true)
		// Angled exhaust tip.
		mflkpAddCylinder(mats.chrome, mflkpV3(exX, lay.canopyY-0.08, exZ), mflkpV3(exX+0.05, lay.canopyY+0.02, exZ-0.05), 0.030, 0.028, 10, true)
		// Cylindrical air filter canister on opposite side.
		mflkpAddCylinder(mats.steel, mflkpV3(-exX, lay.hoodTopY+0.08, exZ), mflkpV3(-exX, lay.hoodTopY+0.34, exZ), 0.085, 0.085, 14, true)
	case "scifi":
		// Twin rear zero-G thruster nozzles & armored dorsal capacitor ribs.
		for _, side := range []float64{-1, 1} {
			tx := side * chassisW * 0.28
			ty := cwBaseY + cwH*0.62
			mflkpAddCylinder(mats.steel, mflkpV3(tx, ty, louverZ+0.08), mflkpV3(tx, ty, louverZ-0.12), 0.11, 0.085, 16, true)
			mflkpAddCylinder(mats.headlight, mflkpV3(tx, ty, louverZ-0.07), mflkpV3(tx, ty, louverZ-0.13), 0.072, 0.062, 14, true)
		}
		// Under-chassis grav-stabilizer pad.
		mflkpAddCylinder(mats.steel, mflkpV3(0, lay.groundClr+0.02, midZ), mflkpV3(0, lay.groundClr-0.03, midZ), innerW*0.32, innerW*0.26, 16, true)
		mflkpAddCylinder(mats.headlight, mflkpV3(0, lay.groundClr-0.02, midZ), mflkpV3(0, lay.groundClr-0.04, midZ), innerW*0.22, innerW*0.20, 16, true)
	default: // warehouse
		// Rear overhead grab handle & recessed battery charge port.
		mflkpAddBox(mats.steel, mflkpV3(chassisW*0.30, lay.hoodTopY+0.02, hoodZ-hoodLen*0.18), 0.11, 0.03, 0.14)
	}
}

func mflkpBuildOperatorStation(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	cabinW := lay.W * 0.64
	if lay.style == "yard" {
		cabinW = lay.W * 0.56
	}

	// Non-slip rubber floorboard mat.
	floorZ := lay.zFront - lay.bodyLen*0.28
	mflkpAddBox(mats.rubber, mflkpV3(0, lay.deckY+0.015, floorZ), cabinW*0.92, 0.03, lay.bodyLen*0.30)

	// Foot pedals (accelerator & brake).
	for _, px := range []float64{-0.10, 0.10} {
		mflkpAddOrientedBox(mats.rubber,
			mflkpV3(px, lay.deckY+0.09, floorZ+lay.bodyLen*0.11),
			mflkpV3(1, 0, 0),
			mflkpV3Norm(mflkpV3(0, 0.85, -0.52)),
			mflkpV3Norm(mflkpV3(0, 0.52, 0.85)),
			0.065, 0.022, 0.12)
	}

	// Contoured operator bucket seat mounted on hood deck.
	seatZ := lay.zRear + lay.bodyLen*0.44
	seatY := lay.hoodTopY + 0.06
	seatW := cabinW * 0.58
	if seatW > 0.54 {
		seatW = 0.54
	}
	// Suspension pedestal.
	mflkpAddBox(mats.steel, mflkpV3(0, lay.hoodTopY+0.03, seatZ), seatW*0.64, 0.07, 0.28)
	// Seat bottom cushion.
	mflkpAddBox(mats.cabin, mflkpV3(0, seatY+0.055, seatZ+0.02), seatW, 0.09, 0.42)
	// Side bolsters on cushion.
	for _, side := range []float64{-1, 1} {
		mflkpAddBox(mats.cabin, mflkpV3(side*seatW*0.48, seatY+0.10, seatZ+0.02), 0.06, 0.08, 0.40)
	}
	// Reclined backrest.
	backDir := mflkpV3Norm(mflkpV3(0, 0.96, -0.28))
	backFwd := mflkpV3Norm(mflkpV3(0, 0.28, 0.96))
	backH := lay.H * 0.23
	backCenter := mflkpV3(0, seatY+0.09+backH*0.48, seatZ-0.18-backH*0.13)
	mflkpAddOrientedBox(mats.cabin, backCenter, mflkpV3(1, 0, 0), backDir, backFwd, seatW*0.92, backH, 0.09)

	// Headrest on yard and scifi styles.
	if lay.style == "yard" || lay.style == "scifi" {
		headPos := mflkpV3Add(backCenter, mflkpV3Scale(backDir, backH*0.58))
		mflkpAddOrientedBox(mats.cabin, headPos, mflkpV3(1, 0, 0), backDir, backFwd, seatW*0.52, 0.14, 0.08)
	}

	// Angled steering column + steering wheel.
	colBase := mflkpV3(0, lay.deckY+0.12, lay.zFront-lay.bodyLen*0.13)
	colTop := mflkpV3(0, lay.hoodTopY+lay.H*0.19, lay.zFront-lay.bodyLen*0.23)
	mflkpAddCylinder(mats.steel, colBase, colTop, 0.042, 0.036, 12, true)
	mflkpAddCylinder(mats.chrome, colTop, mflkpV3Add(colTop, mflkpV3Norm(mflkpV3Sub(colTop, colBase))), 0.018, 0.018, 10, true)

	// Dashboard instrument binnacle.
	mflkpAddBox(mats.cabin, mflkpV3(0, lay.hoodTopY+lay.H*0.12, lay.zFront-lay.bodyLen*0.14), cabinW*0.52, 0.13, 0.18)

	// Steering wheel rim + center hub + 3 spokes + spinner knob.
	colAxis := mflkpV3Norm(mflkpV3Sub(colTop, colBase))
	wheelCenter := mflkpV3Add(colTop, mflkpV3Scale(colAxis, 0.06))
	wheelR := 0.17
	if lay.W > 1.5 {
		wheelR = 0.20
	}
	mflkpAddTorus(mats.rubber, wheelCenter, colAxis, wheelR, 0.020, 20, 8)
	mflkpAddCylinder(mats.cabin,
		mflkpV3Sub(wheelCenter, mflkpV3Scale(colAxis, 0.025)),
		mflkpV3Add(wheelCenter, mflkpV3Scale(colAxis, 0.025)),
		0.048, 0.042, 12, true)

	// 3 spokes connecting hub to rim.
	ref := mflkpV3(1, 0, 0)
	uAx := mflkpV3Norm(mflkpV3Cross(colAxis, ref))
	vAx := mflkpV3Norm(mflkpV3Cross(uAx, colAxis))
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + rng.Float64()*0.15
		dir := mflkpV3Add(mflkpV3Scale(uAx, math.Cos(ang)), mflkpV3Scale(vAx, math.Sin(ang)))
		mflkpAddCylinder(mats.steel, wheelCenter, mflkpV3Add(wheelCenter, mflkpV3Scale(dir, wheelR)), 0.012, 0.010, 8, true)
	}

	// Hydraulic control console + 3 levers (lift, tilt, side-shift) on right side.
	ctrlX := cabinW * 0.34
	ctrlZ := lay.zFront - lay.bodyLen*0.19
	ctrlY := lay.hoodTopY + lay.H*0.10
	mflkpAddBox(mats.cabin, mflkpV3(ctrlX, ctrlY, ctrlZ), 0.16, 0.12, 0.24)
	for i := 0; i < 3; i++ {
		lx := ctrlX - 0.045 + float64(i)*0.045
		tiltZ := -0.04 + float64(i)*0.025 + (rng.Float64()-0.5)*0.02
		base := mflkpV3(lx, ctrlY+0.05, ctrlZ)
		tip := mflkpV3(lx, ctrlY+0.24, ctrlZ+tiltZ)
		mflkpAddCylinder(mats.chrome, base, tip, 0.009, 0.008, 8, true)
		mflkpAddSphere(mats.cabin, tip, 0.022, 10, 6)
	}
}

func mflkpBuildROPSCanopy(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	_ = rng
	postR := 0.032
	if lay.style == "yard" {
		postR = 0.042
	} else if lay.style == "scifi" {
		postR = 0.038
	}

	baseHalfX := lay.W * 0.40
	topHalfX := lay.W * 0.35
	if lay.style == "yard" {
		baseHalfX = lay.W * 0.34
		topHalfX = lay.W * 0.30
	}

	zFrontBase := lay.zFront - lay.bodyLen*0.09
	zFrontTop := lay.zFront - lay.bodyLen*0.18
	zRearBase := lay.zRear + lay.bodyLen*0.16
	zRearTop := lay.zRear + lay.bodyLen*0.21

	yFrontBase := lay.hoodTopY + lay.H*0.04
	yRearBase := lay.hoodTopY + lay.H*0.02
	yRoof := lay.canopyY

	// 4 corner tubular roll-cage pillars.
	for _, side := range []float64{-1, 1} {
		fBot := mflkpV3(side*baseHalfX, yFrontBase, zFrontBase)
		fTop := mflkpV3(side*topHalfX, yRoof, zFrontTop)
		rBot := mflkpV3(side*baseHalfX, yRearBase, zRearBase)
		rTop := mflkpV3(side*topHalfX, yRoof, zRearTop)

		mflkpAddCylinder(mats.steel, fBot, fTop, postR, postR, 12, true)
		mflkpAddCylinder(mats.steel, rBot, rTop, postR*1.08, postR, 12, true)
		// Longitudinal top side rail.
		mflkpAddCylinder(mats.steel, rTop, fTop, postR, postR, 12, true)

		// Boarding grab handle on front-left pillar.
		if side < 0 {
			g0 := mflkpV3Lerp(fBot, fTop, 0.25)
			g1 := mflkpV3Lerp(fBot, fTop, 0.62)
			off := mflkpV3(-0.06, 0, -0.04)
			mflkpAddCylinder(mats.steel, mflkpV3Add(g0, off), mflkpV3Add(g1, off), 0.013, 0.013, 8, true)
			mflkpAddCylinder(mats.steel, g0, mflkpV3Add(g0, off), 0.011, 0.011, 8, true)
			mflkpAddCylinder(mats.steel, g1, mflkpV3Add(g1, off), 0.011, 0.011, 8, true)
		}

		// Style-specific diagonal bracing / shoulder armor.
		if lay.style == "yard" {
			// Rear diagonal ROPS brace and side brush guard rail.
			mMid := mflkpV3Lerp(rBot, rTop, 0.45)
			tMid := mflkpV3Lerp(rTop, fTop, 0.35)
			mflkpAddCylinder(mats.steel, mMid, tMid, postR*0.65, postR*0.65, 10, true)
		} else if lay.style == "scifi" {
			// Armored canopy shoulder pods with attitude thrusters.
			podPos := mflkpV3(side*(topHalfX+0.07), yRoof-0.02, (zFrontTop+zRearTop)*0.5)
			mflkpAddBox(mats.body, podPos, 0.14, 0.11, (zFrontTop-zRearTop)*0.55)
			mflkpAddCylinder(mats.steel,
				mflkpV3(side*(topHalfX+0.13), yRoof-0.02, (zFrontTop+zRearTop)*0.5),
				mflkpV3(side*(topHalfX+0.19), yRoof-0.02, (zFrontTop+zRearTop)*0.5),
				0.042, 0.034, 12, true)
		}
	}

	// Front and rear roof crossbars.
	mflkpAddCylinder(mats.steel, mflkpV3(-topHalfX, yRoof, zFrontTop), mflkpV3(topHalfX, yRoof, zFrontTop), postR, postR, 12, true)
	mflkpAddCylinder(mats.steel, mflkpV3(-topHalfX, yRoof, zRearTop), mflkpV3(topHalfX, yRoof, zRearTop), postR, postR, 12, true)

	// Overhead FOPS protective guard slats (longitudinal steel bars).
	slatCount := 5
	for i := 0; i < slatCount; i++ {
		t := float64(i+1) / float64(slatCount+1)
		sx := -topHalfX + t*(2.0*topHalfX)
		mflkpAddBox(mats.steel, mflkpV3(sx, yRoof+0.008, (zFrontTop+zRearTop)*0.5), 0.024, 0.036, zFrontTop-zRearTop)
	}

	// Transverse tie-bar across overhead guard.
	mflkpAddBox(mats.steel, mflkpV3(0, yRoof+0.015, (zFrontTop+zRearTop)*0.5), topHalfX*2.0, 0.028, 0.045)

	// Yard weather visor / sci-fi dorsal sensor spine.
	if lay.style == "yard" {
		mflkpAddBox(mats.body, mflkpV3(0, yRoof+0.045, zFrontTop-0.06), topHalfX*2.15, 0.032, 0.24)
	} else if lay.style == "scifi" {
		mflkpAddBox(mats.body, mflkpV3(0, yRoof+0.055, (zFrontTop+zRearTop)*0.5), topHalfX*0.52, 0.065, (zFrontTop-zRearTop)*0.86)
	}
}

func mflkpBuildMastAndForks(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	_ = rng
	mastSpan := lay.W * 0.48
	if lay.style == "yard" {
		mastSpan = lay.W * 0.44
	}
	halfMast := mastSpan * 0.5
	railW := 0.085
	railD := 0.13
	if lay.style == "yard" {
		railW = 0.11
		railD = 0.16
	}

	mastH := lay.mastTopY - lay.mastBaseY
	outerTopY := lay.mastBaseY + mastH
	zMast := lay.zMast

	// Outer fixed telescopic mast channels (left & right).
	for _, side := range []float64{-1, 1} {
		rx := side * halfMast
		// C-channel web + front/rear flanges.
		mflkpAddBox(mats.steel, mflkpV3(rx, lay.mastBaseY+mastH*0.5, zMast), railW*0.42, mastH, railD)
		mflkpAddBox(mats.steel, mflkpV3(rx-side*railW*0.32, lay.mastBaseY+mastH*0.5, zMast+railD*0.42), railW*0.65, mastH, railD*0.24)
		mflkpAddBox(mats.steel, mflkpV3(rx-side*railW*0.32, lay.mastBaseY+mastH*0.5, zMast-railD*0.42), railW*0.65, mastH, railD*0.24)

		// Lower mast pivot mount bracket to front axle/chassis.
		mflkpAddBox(mats.steel, mflkpV3(rx, lay.frontWheel+0.04, (zMast+lay.zFrontAxle)*0.5), railW*0.85, 0.16, zMast-lay.zFrontAxle+0.08)

		// Hydraulic tilt cylinder linking chassis bulkhead to lower mast.
		tiltRear := mflkpV3(side*halfMast*0.82, lay.deckY+0.14, lay.zFront-lay.bodyLen*0.18)
		tiltMid := mflkpV3(side*halfMast*0.86, lay.deckY+0.16, lay.zFront-0.02)
		tiltFront := mflkpV3(side*halfMast*0.90, lay.deckY+0.17, zMast-railD*0.45)
		mflkpAddCylinder(mats.steel, tiltRear, tiltMid, 0.042, 0.042, 10, true)
		mflkpAddCylinder(mats.chrome, tiltMid, tiltFront, 0.024, 0.024, 10, true)
	}

	// Outer mast cross-ties (bottom, middle, top).
	for _, frac := range []float64{0.08, 0.52, 0.96} {
		cy := lay.mastBaseY + mastH*frac
		mflkpAddBox(mats.steel, mflkpV3(0, cy, zMast-railD*0.34), mastSpan, 0.09, 0.05)
	}

	// Inner telescoping mast stage: extends upward as -lift rises past 0.35.
	innerExt := 0.0
	if lay.lift > 0.35 {
		innerExt = (lay.lift - 0.35) / 0.65 * mastH * 0.72
	}
	innerBaseY := lay.mastBaseY + 0.08 + innerExt
	innerH := mastH * 0.92
	innerTopY := innerBaseY + innerH
	innerHalf := halfMast - railW*0.62

	for _, side := range []float64{-1, 1} {
		ix := side * innerHalf
		mflkpAddBox(mats.steel, mflkpV3(ix, innerBaseY+innerH*0.5, zMast+0.02), railW*0.55, innerH, railD*0.76)
	}
	mflkpAddBox(mats.steel, mflkpV3(0, innerTopY-0.05, zMast+0.02), innerHalf*2.0, 0.08, railD*0.65)
	mflkpAddBox(mats.steel, mflkpV3(0, innerBaseY+0.06, zMast+0.02), innerHalf*2.0, 0.07, railD*0.55)

	// Central vertical hydraulic lift cylinder (barrel + polished chrome piston rod).
	cylBaseY := lay.mastBaseY + 0.06
	cylBarrelTopY := lay.mastBaseY + mastH*0.86
	pistonTopY := cylBarrelTopY + 0.10 + innerExt*0.95
	if pistonTopY < outerTopY-0.05 {
		pistonTopY = outerTopY - 0.05 + lay.lift*0.25
	}
	mflkpAddCylinder(mats.steel, mflkpV3(0, cylBaseY, zMast-0.01), mflkpV3(0, cylBarrelTopY, zMast-0.01), 0.058, 0.058, 16, true)
	mflkpAddCylinder(mats.chrome, mflkpV3(0, cylBarrelTopY-0.02, zMast-0.01), mflkpV3(0, pistonTopY, zMast-0.01), 0.036, 0.036, 16, true)

	// Dual lift chain sheaves & vertical leaf chains.
	sheaveY := pistonTopY - 0.03
	for _, side := range []float64{-1, 1} {
		sx := side * 0.11
		mflkpAddCylinder(mats.steel, mflkpV3(sx-0.025, sheaveY, zMast+0.01), mflkpV3(sx+0.025, sheaveY, zMast+0.01), 0.062, 0.062, 14, true)
		mflkpAddBox(mats.steel, mflkpV3(sx, (lay.mastBaseY+sheaveY)*0.5, zMast+0.04), 0.022, sheaveY-lay.mastBaseY, 0.018)
	}

	// Fork carriage elevation driven by -lift (0..1).
	forkMinY := 0.075
	forkMaxY := innerTopY - 0.42
	if forkMaxY < forkMinY+0.6 {
		forkMaxY = forkMinY + 0.6
	}
	forkY := forkMinY + lay.lift*(forkMaxY-forkMinY)

	carriageZ := zMast + railD*0.62
	carriageW := mastSpan * 1.16
	carriageH := 0.42
	if lay.style == "yard" {
		carriageH = 0.48
	}

	// Upper and lower ITA fork carriage horizontal steel rails.
	mflkpAddBox(mats.steel, mflkpV3(0, forkY+0.08, carriageZ), carriageW, 0.09, 0.065)
	mflkpAddBox(mats.steel, mflkpV3(0, forkY+carriageH, carriageZ), carriageW, 0.09, 0.065)
	for _, side := range []float64{-1, 1} {
		mflkpAddBox(mats.steel, mflkpV3(side*(carriageW*0.48), forkY+carriageH*0.54, carriageZ), 0.06, carriageH, 0.07)
	}

	// Load backrest guard frame above carriage.
	backrestH := lay.H * 0.28
	brBaseY := forkY + carriageH + 0.04
	brTopY := brBaseY + backrestH
	mflkpAddBox(mats.steel, mflkpV3(0, brTopY, carriageZ), carriageW, 0.05, 0.045)
	mflkpAddBox(mats.steel, mflkpV3(0, (brBaseY+brTopY)*0.5, carriageZ), carriageW, 0.036, 0.036)
	vertBars := 5
	for i := 0; i < vertBars; i++ {
		t := float64(i) / float64(vertBars-1)
		bx := -carriageW*0.47 + t*(carriageW*0.94)
		mflkpAddBox(mats.steel, mflkpV3(bx, (brBaseY+brTopY)*0.5, carriageZ), 0.034, backrestH, 0.036)
	}

	// Sci-fi glowing alignment strips on fork carriage.
	if lay.style == "scifi" {
		for _, side := range []float64{-1, 1} {
			mflkpAddBox(mats.headlight, mflkpV3(side*(carriageW*0.42), forkY+carriageH*0.54, carriageZ+0.042), 0.03, carriageH*0.72, 0.018)
		}
	}

	// Twin forged tapered steel fork tines.
	tineSpread := carriageW * 0.28
	tineW := 0.11
	tineHeelThick := 0.052
	tineTipThick := 0.014
	if lay.style == "yard" {
		tineW = 0.14
		tineHeelThick = 0.064
		tineTipThick = 0.018
	}
	tineZStart := carriageZ + 0.04
	for _, side := range []float64{-1, 1} {
		tx := side * tineSpread
		// Vertical fork shank hooked onto upper/lower carriage rails.
		mflkpAddBox(mats.steel, mflkpV3(tx, forkY+carriageH*0.56, tineZStart), tineW, carriageH+0.06, tineHeelThick*1.15)
		// Forged heel reinforcement block.
		mflkpAddBox(mats.steel, mflkpV3(tx, forkY+tineHeelThick*0.5, tineZStart+0.04), tineW*1.02, tineHeelThick*1.15, 0.12)
		// Tapered horizontal steel fork blade extending toward +Z.
		mflkpAddTaperedBlade(mats.steel, tx, forkY, tineZStart+0.04, tineW, tineHeelThick, tineTipThick, lay.forkLen)

		// Sci-fi magnetic cargo clamp rail along fork outer edges.
		if lay.style == "scifi" {
			mflkpAddBox(mats.body, mflkpV3(tx+side*tineW*0.58, forkY+tineHeelThick*0.6, tineZStart+lay.forkLen*0.32), 0.028, 0.042, lay.forkLen*0.55)
		}
	}
}

func mflkpBuildLightsAndBeacon(lay mflkpLayout, rng *mflkpRNG, mats *mflkpMaterials) {
	_ = rng
	topHalfX := lay.W * 0.35
	if lay.style == "yard" {
		topHalfX = lay.W * 0.30
	}
	zFrontTop := lay.zFront - lay.bodyLen*0.18
	zRearTop := lay.zRear + lay.bodyLen*0.21
	yRoof := lay.canopyY

	// Roof-mounted amber strobe beacon at rear center of ROPS canopy.
	beaconZ := zRearTop + 0.08
	beaconBaseY := yRoof + 0.03
	mflkpAddCylinder(mats.steel, mflkpV3(0, beaconBaseY, beaconZ), mflkpV3(0, beaconBaseY+0.055, beaconZ), 0.065, 0.058, 16, true)
	mflkpAddCylinder(mats.beacon, mflkpV3(0, beaconBaseY+0.055, beaconZ), mflkpV3(0, beaconBaseY+0.135, beaconZ), 0.054, 0.048, 16, false)
	mflkpAddHemiDome(mats.beacon, mflkpV3(0, beaconBaseY+0.135, beaconZ), 0.048, 16, 8)
	// Protective wire-guard ring around strobe beacon.
	mflkpAddTorus(mats.steel, mflkpV3(0, beaconBaseY+0.11, beaconZ), mflkpV3(0, 1, 0), 0.072, 0.008, 16, 6)

	// Dual front work headlights mounted on upper front ROPS corners.
	for _, side := range []float64{-1, 1} {
		hx := side * (topHalfX + 0.055)
		hy := yRoof - 0.08
		hz := zFrontTop + 0.05
		// Mounting bracket.
		mflkpAddBox(mats.steel, mflkpV3(side*(topHalfX+0.025), hy, zFrontTop+0.02), 0.06, 0.03, 0.04)
		// Headlight housing + emissive lens facing +Z.
		if lay.style == "scifi" {
			mflkpAddBox(mats.steel, mflkpV3(hx, hy, hz), 0.12, 0.065, 0.08)
			mflkpAddBox(mats.headlight, mflkpV3(hx, hy, hz+0.042), 0.10, 0.048, 0.016)
		} else {
			mflkpAddCylinder(mats.steel, mflkpV3(hx, hy, hz-0.04), mflkpV3(hx, hy, hz+0.03), 0.056, 0.062, 14, true)
			mflkpAddCylinder(mats.headlight, mflkpV3(hx, hy, hz+0.028), mflkpV3(hx, hy, hz+0.042), 0.054, 0.050, 14, true)
		}
	}

	// Rear counterweight tail/reverse lamps.
	cwCurveR := lay.W * 0.86 * 0.46
	if lay.style == "yard" {
		cwCurveR = lay.W * 0.72 * 0.46
	}
	rearLampZ := lay.zRear - cwCurveR*0.36
	rearLampY := lay.hoodTopY - 0.06
	for _, side := range []float64{-1, 1} {
		rx := side * lay.W * 0.26
		mflkpAddBox(mats.steel, mflkpV3(rx, rearLampY, rearLampZ+0.03), 0.13, 0.065, 0.05)
		mflkpAddBox(mats.beacon, mflkpV3(rx, rearLampY, rearLampZ+0.002), 0.105, 0.046, 0.018)
	}
}

// ============================================================================
// Procedural Mesh Primitives & Math Helpers
// ============================================================================

type mflkpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mflkpSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mflkpV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mflkpV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mflkpV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mflkpV3Scale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mflkpV3Lerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mflkpV3Add(a, mflkpV3Scale(mflkpV3Sub(b, a), t))
}

func mflkpV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mflkpV3Len(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mflkpV3Norm(a math3d.Vec3) math3d.Vec3 {
	l := mflkpV3Len(a)
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mflkpAddQuad(sub *mflkpSubmesh, p0, p1, p2, p3, n math3d.Vec3) {
	i0 := sub.addVertex(p0, n, 0, 0)
	i1 := sub.addVertex(p1, n, 1, 0)
	i2 := sub.addVertex(p2, n, 1, 1)
	i3 := sub.addVertex(p3, n, 0, 1)
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func mflkpAddBox(sub *mflkpSubmesh, center math3d.Vec3, sx, sy, sz float64) {
	mflkpAddOrientedBox(sub, center, mflkpV3(1, 0, 0), mflkpV3(0, 1, 0), mflkpV3(0, 0, 1), sx, sy, sz)
}

func mflkpAddOrientedBox(sub *mflkpSubmesh, center, ax, ay, az math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux := mflkpV3Norm(ax)
	uy := mflkpV3Norm(ay)
	uz := mflkpV3Norm(az)
	// Ensure right-handed basis.
	if mflkpV3Dot(mflkpV3Cross(ux, uy), uz) < 0 {
		uz = mflkpV3Scale(uz, -1)
	}

	hx := mflkpV3Scale(ux, sx*0.5)
	hy := mflkpV3Scale(uy, sy*0.5)
	hz := mflkpV3Scale(uz, sz*0.5)

	pt := func(dx, dy, dz float64) math3d.Vec3 {
		return mflkpV3Add(center, mflkpV3Add(mflkpV3Scale(hx, dx), mflkpV3Add(mflkpV3Scale(hy, dy), mflkpV3Scale(hz, dz))))
	}

	// +Z face
	mflkpAddQuad(sub, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	// -Z face
	mflkpAddQuad(sub, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mflkpV3Scale(uz, -1))
	// +X face
	mflkpAddQuad(sub, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	// -X face
	mflkpAddQuad(sub, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mflkpV3Scale(ux, -1))
	// +Y face
	mflkpAddQuad(sub, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	// -Y face
	mflkpAddQuad(sub, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mflkpV3Scale(uy, -1))
}

func mflkpV3Dot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

// mflkpAddTaperedBlade creates a forged steel fork tine whose bottom rests on yBottom
// and whose top surface tapers smoothly from heelThick at zStart to tipThick at zStart+length.
func mflkpAddTaperedBlade(sub *mflkpSubmesh, xCenter, yBottom, zStart, width, heelThick, tipThick, length float64) {
	if width <= 1e-6 || length <= 1e-6 || heelThick <= 1e-6 {
		return
	}
	x0 := xCenter - width*0.5
	x1 := xCenter + width*0.5
	z0 := zStart
	z1 := zStart + length
	y0 := yBottom
	yTop0 := yBottom + heelThick
	yTop1 := yBottom + tipThick

	b00 := mflkpV3(x0, y0, z0)
	b10 := mflkpV3(x1, y0, z0)
	b11 := mflkpV3(x1, y0, z1)
	b01 := mflkpV3(x0, y0, z1)

	t00 := mflkpV3(x0, yTop0, z0)
	t10 := mflkpV3(x1, yTop0, z0)
	t11 := mflkpV3(x1, yTop1, z1)
	t01 := mflkpV3(x0, yTop1, z1)

	// Bottom face (-Y)
	mflkpAddQuad(sub, b00, b10, b11, b01, mflkpV3(0, -1, 0))
	// Tapered top face
	topNorm := mflkpV3Norm(mflkpV3(0, length, heelThick-tipThick))
	mflkpAddQuad(sub, t01, t11, t10, t00, topNorm)
	// Front tip face (+Z)
	mflkpAddQuad(sub, b01, b11, t11, t01, mflkpV3(0, 0, 1))
	// Rear heel face (-Z)
	mflkpAddQuad(sub, b10, b00, t00, t10, mflkpV3(0, 0, -1))
	// +X side face
	mflkpAddQuad(sub, b11, b10, t10, t11, mflkpV3(1, 0, 0))
	// -X side face
	mflkpAddQuad(sub, b00, b01, t01, t00, mflkpV3(-1, 0, 0))
}

func mflkpAddCylinder(sub *mflkpSubmesh, a, b math3d.Vec3, rA, rB float64, segs int, capped bool) {
	if segs < 4 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	axisVec := mflkpV3Sub(b, a)
	length := mflkpV3Len(axisVec)
	if length <= 1e-6 {
		return
	}
	yAxis := mflkpV3Norm(axisVec)
	ref := mflkpV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.92 {
		ref = mflkpV3(1, 0, 0)
	}
	u := mflkpV3Norm(mflkpV3Cross(ref, yAxis))
	v := mflkpV3Norm(mflkpV3Cross(yAxis, u))

	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		return mflkpV3Add(c, mflkpV3Add(mflkpV3Scale(u, math.Cos(ang)*r), mflkpV3Scale(v, math.Sin(ang)*r)))
	}
	slope := (rA - rB) / length
	sideNorm := func(ang float64) math3d.Vec3 {
		rad := mflkpV3Add(mflkpV3Scale(u, math.Cos(ang)), mflkpV3Scale(v, math.Sin(ang)))
		return mflkpV3Norm(mflkpV3Add(rad, mflkpV3Scale(yAxis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		p00 := ringPos(a, rA, ang0)
		p10 := ringPos(a, rA, ang1)
		p11 := ringPos(b, rB, ang1)
		p01 := ringPos(b, rB, ang0)

		n0 := sideNorm(ang0)
		n1 := sideNorm(ang1)

		i00 := sub.addVertex(p00, n0, u0, 0)
		i10 := sub.addVertex(p10, n1, u1, 0)
		i11 := sub.addVertex(p11, n1, u1, 1)
		i01 := sub.addVertex(p01, n0, u0, 1)
		sub.indices = append(sub.indices, i00, i11, i10, i00, i01, i11)
	}

	if !capped {
		return
	}
	if rA > 1e-6 {
		negY := mflkpV3Scale(yAxis, -1)
		cIdx := sub.addVertex(a, negY, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(a, rA, ang0), negY, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(a, rA, ang1), negY, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
	if rB > 1e-6 {
		cIdx := sub.addVertex(b, yAxis, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(b, rB, ang0), yAxis, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(b, rB, ang1), yAxis, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v1, v0)
		}
	}
}

func mflkpAddSphere(sub *mflkpSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi
		phi1 := v1 * math.Pi
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			dir := func(phi, th float64) math3d.Vec3 {
				sp := math.Sin(phi)
				return mflkpV3Norm(mflkpV3(sp*math.Cos(th), math.Cos(phi), sp*math.Sin(th)))
			}
			n00 := dir(phi0, th0)
			n10 := dir(phi0, th1)
			n11 := dir(phi1, th1)
			n01 := dir(phi1, th0)

			p00 := mflkpV3Add(center, mflkpV3Scale(n00, radius))
			p10 := mflkpV3Add(center, mflkpV3Scale(n10, radius))
			p11 := mflkpV3Add(center, mflkpV3Scale(n11, radius))
			p01 := mflkpV3Add(center, mflkpV3Scale(n01, radius))

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i11, i10)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i01, i11)
			}
		}
	}
}

func mflkpAddHemiDome(sub *mflkpSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * (math.Pi * 0.5)
		phi1 := v1 * (math.Pi * 0.5)
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			dir := func(phi, th float64) math3d.Vec3 {
				sp := math.Sin(phi)
				return mflkpV3Norm(mflkpV3(sp*math.Cos(th), math.Cos(phi), sp*math.Sin(th)))
			}
			n00 := dir(phi0, th0)
			n10 := dir(phi0, th1)
			n11 := dir(phi1, th1)
			n01 := dir(phi1, th0)

			p00 := mflkpV3Add(center, mflkpV3Scale(n00, radius))
			p10 := mflkpV3Add(center, mflkpV3Scale(n10, radius))
			p11 := mflkpV3Add(center, mflkpV3Scale(n11, radius))
			p01 := mflkpV3Add(center, mflkpV3Scale(n01, radius))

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

func mflkpAddTorus(sub *mflkpSubmesh, center, axis math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	a := mflkpV3Norm(axis)
	ref := mflkpV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = mflkpV3(1, 0, 0)
	}
	u := mflkpV3Norm(mflkpV3Cross(ref, a))
	v := mflkpV3Norm(mflkpV3Cross(a, u))

	ptNorm := func(th, ph float64) (math3d.Vec3, math3d.Vec3) {
		rad := mflkpV3Add(mflkpV3Scale(u, math.Cos(th)), mflkpV3Scale(v, math.Sin(th)))
		n := mflkpV3Norm(mflkpV3Add(mflkpV3Scale(rad, math.Cos(ph)), mflkpV3Scale(a, math.Sin(ph))))
		ringC := mflkpV3Add(center, mflkpV3Scale(rad, majorR))
		p := mflkpV3Add(ringC, mflkpV3Scale(n, minorR))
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
			sub.indices = append(sub.indices, i00, i11, i10, i00, i01, i11)
		}
	}
}

func mflkpGroundAssembly(mats *mflkpMaterials) {
	subs := []*mflkpSubmesh{
		mats.body, mats.steel, mats.chrome, mats.rubber,
		mats.cabin, mats.beacon, mats.headlight,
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

type mflkpRNG struct {
	state uint64
}

func mflkpNewRNG(seed int64) *mflkpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mflkpRNG{state: s}
}

func (r *mflkpRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mflkpRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func mflkpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mflkpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mflkpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshforkliftprop-*.tmp")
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
