package meshsu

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
	msbmsDefaultStyle  = "research"
	msbmsDefaultWidth  = 2.6
	msbmsDefaultDepth  = 4.6
	msbmsDefaultHeight = 2.4
	msbmsDefaultArms   = true
	msbmsDefaultLit    = true
	msbmsDefaultSeed   = int64(1)

	msbmsMinWidth  = 1.0
	msbmsMaxWidth  = 12.0
	msbmsMinDepth  = 1.2
	msbmsMaxDepth  = 16.0
	msbmsMinHeight = 1.0
	msbmsMaxHeight = 10.0
)

var MeshsubmersibleCommand = &clikit.Command{
	Name:    "meshsubmersible",
	Summary: "Generate procedural deep-sea research submersible, vintage bathysphere, and ROV exploration pod GLBs (research, bathysphere, rover)",
	Define:  msbmsDefine,
}

type msbmsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Arms   bool
	Lit    bool
	Seed   int64
}

type msbmsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Arms      bool       `json:"arms"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msbmsResult struct {
	clikit.Result
	msbmsReport
}

func msbmsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		arms    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msbmsDefaultStyle, "submersible `style`: research, bathysphere, or rover")
	fs.Float64Var(&width, "width", msbmsDefaultWidth, "overall hull beam `width` in meters (1.0..12.0)")
	fs.Float64Var(&depth, "depth", msbmsDefaultDepth, "overall hull length `depth` in meters (1.2..16.0)")
	fs.Float64Var(&height, "height", msbmsDefaultHeight, "overall hull `height` in meters (1.0..10.0)")
	fs.BoolVar(&arms, "arms", msbmsDefaultArms, "deploy twin articulated hydraulic manipulator arms")
	fs.BoolVar(&lit, "lit", msbmsDefaultLit, "enable glowing underwater LED floodlights and interior cabin glow")
	fs.Int64Var(&seed, "seed", msbmsDefaultSeed, "deterministic PRNG `seed` for structural and arm pose variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh submersible takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh submersible needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "research", "bathysphere", "rover":
		default:
			return clikit.Usagef("-style must be research, bathysphere, or rover, got %q", style)
		}

		if !msbmsIsFinite(width) || width < msbmsMinWidth || width > msbmsMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", msbmsMinWidth, msbmsMaxWidth, width)
		}
		if !msbmsIsFinite(depth) || depth < msbmsMinDepth || depth > msbmsMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", msbmsMinDepth, msbmsMaxDepth, depth)
		}
		if !msbmsIsFinite(height) || height < msbmsMinHeight || height > msbmsMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", msbmsMinHeight, msbmsMaxHeight, height)
		}

		opts := msbmsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Arms:   arms,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msbmsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msbmsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmersible"},
			msbmsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, arms=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Arms, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msbmsMaterials struct {
	hull       *msbmsSubmesh
	frame      *msbmsSubmesh
	steel      *msbmsSubmesh
	accent     *msbmsSubmesh
	acrylic    *msbmsSubmesh
	floodlight *msbmsSubmesh
	cabin      *msbmsSubmesh
}

func msbmsBuild(opts msbmsOptions) (*scenemodel.Built, msbmsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msbmsDefaultStyle
	}
	switch style {
	case "research", "bathysphere", "rover":
	default:
		return nil, msbmsReport{}, fmt.Errorf("gen mesh submersible: unsupported style %q", opts.Style)
	}
	if !msbmsIsFinite(opts.Width) || opts.Width < msbmsMinWidth || opts.Width > msbmsMaxWidth {
		return nil, msbmsReport{}, fmt.Errorf("gen mesh submersible: width out of range: %v", opts.Width)
	}
	if !msbmsIsFinite(opts.Depth) || opts.Depth < msbmsMinDepth || opts.Depth > msbmsMaxDepth {
		return nil, msbmsReport{}, fmt.Errorf("gen mesh submersible: depth out of range: %v", opts.Depth)
	}
	if !msbmsIsFinite(opts.Height) || opts.Height < msbmsMinHeight || opts.Height > msbmsMaxHeight {
		return nil, msbmsReport{}, fmt.Errorf("gen mesh submersible: height out of range: %v", opts.Height)
	}

	mats := &msbmsMaterials{
		hull:       &msbmsSubmesh{},
		frame:      &msbmsSubmesh{},
		steel:      &msbmsSubmesh{},
		accent:     &msbmsSubmesh{},
		acrylic:    &msbmsSubmesh{},
		floodlight: &msbmsSubmesh{},
		cabin:      &msbmsSubmesh{},
	}
	rng := msbmsNewRNG(opts.Seed)

	switch style {
	case "research":
		msbmsBuildResearch(opts, rng, mats)
	case "bathysphere":
		msbmsBuildBathysphere(opts, rng, mats)
	case "rover":
		msbmsBuildRover(opts, rng, mats)
	}

	msbmsGroundAssembly(mats)

	matDefs := msbmsMaterialDefs(style, opts.Lit, mats)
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
	node := scene3d.NewNode("submersible")
	if err := root.AddChild(node); err != nil {
		return nil, msbmsReport{}, fmt.Errorf("gen mesh submersible: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"submersible": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "submersible",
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

	rep := msbmsReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Arms:      opts.Arms,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msbmsCleanVec3(bMin),
		BoundsMax: msbmsCleanVec3(bMax),
	}
	return built, rep, nil
}

func msbmsWriteGLB(outPath string, opts msbmsOptions) (msbmsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbmsReport{}, errors.New("gen mesh submersible: output path is required")
	}
	built, rep, err := msbmsBuild(opts)
	if err != nil {
		return msbmsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbmsReport{}, fmt.Errorf("gen mesh submersible: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msbmsReport{}, fmt.Errorf("gen mesh submersible: mkdir: %w", err)
	}
	if err := msbmsWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbmsReport{}, fmt.Errorf("gen mesh submersible: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type msbmsMatDef struct {
	sub *msbmsSubmesh
	mat scenemodel.Material
}

func msbmsMaterialDefs(style string, lit bool, mats *msbmsMaterials) []msbmsMatDef {
	// Default: research submersible high-visibility syntactic foam yellow & dark titanium.
	hullColor := math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.08, W: 1.0}
	hullRough := float32(0.34)
	hullMetal := float32(0.08)
	hullClearcoat := float32(0.32)

	frameColor := math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.22, W: 1.0}
	frameRough := float32(0.38)
	frameMetal := float32(0.84)

	accentColor := math3d.Vec4{X: 0.88, Y: 0.28, Z: 0.06, W: 1.0}
	accentRough := float32(0.36)
	accentMetal := float32(0.14)

	floodBase := math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.28, W: 1.0}
	floodEmissive := math3d.Vec3{}
	cabinBase := math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.14, W: 1.0}
	cabinEmissive := math3d.Vec3{}

	if lit {
		floodBase = math3d.Vec4{X: 0.90, Y: 0.96, Z: 1.0, W: 1.0}
		floodEmissive = math3d.Vec3{X: 2.6, Y: 2.9, Z: 3.2}
		cabinBase = math3d.Vec4{X: 0.24, Y: 0.76, Z: 0.88, W: 1.0}
		cabinEmissive = math3d.Vec3{X: 0.36, Y: 1.15, Z: 1.35}
	}

	switch style {
	case "bathysphere":
		// 1930s riveted cast-steel pressure sphere & maritime brass fittings.
		hullColor = math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.30, W: 1.0}
		hullRough = 0.56
		hullMetal = 0.76
		hullClearcoat = 0.06
		frameColor = math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0}
		frameRough = 0.52
		frameMetal = 0.82
		accentColor = math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.22, W: 1.0}
		accentRough = 0.30
		accentMetal = 0.86
		if lit {
			floodBase = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.52, W: 1.0}
			floodEmissive = math3d.Vec3{X: 3.0, Y: 2.1, Z: 0.85}
			cabinBase = math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.28, W: 1.0}
			cabinEmissive = math3d.Vec3{X: 1.45, Y: 0.88, Z: 0.26}
		}
	case "rover":
		// High-visibility safety amber-yellow ROV buoyancy foam & anodized titanium cage.
		hullColor = math3d.Vec4{X: 0.96, Y: 0.64, Z: 0.06, W: 1.0}
		hullRough = 0.36
		hullMetal = 0.06
		hullClearcoat = 0.28
		frameColor = math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.21, W: 1.0}
		frameRough = 0.34
		frameMetal = 0.88
		accentColor = math3d.Vec4{X: 0.92, Y: 0.24, Z: 0.08, W: 1.0}
		accentRough = 0.38
		accentMetal = 0.12
		if lit {
			floodBase = math3d.Vec4{X: 0.86, Y: 0.98, Z: 1.0, W: 1.0}
			floodEmissive = math3d.Vec3{X: 2.4, Y: 3.0, Z: 3.4}
			cabinBase = math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.76, W: 1.0}
			cabinEmissive = math3d.Vec3{X: 0.22, Y: 1.25, Z: 1.05}
		}
	}

	return []msbmsMatDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:               "submersible_hull",
				BaseColor:          hullColor,
				Roughness:          hullRough,
				Metallic:           hullMetal,
				Clearcoat:          hullClearcoat,
				ClearcoatRoughness: 0.24,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "submersible_titanium_frame",
				BaseColor: frameColor,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "submersible_stainless_steel",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.81, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "submersible_accent_trim",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: mats.acrylic,
			mat: scenemodel.Material{
				Name:               "submersible_acrylic_dome",
				BaseColor:          math3d.Vec4{X: 0.10, Y: 0.28, Z: 0.38, W: 1.0},
				Roughness:          0.06,
				Metallic:           0.12,
				Clearcoat:          0.96,
				ClearcoatRoughness: 0.04,
			},
		},
		{
			sub: mats.floodlight,
			mat: scenemodel.Material{
				Name:      "submersible_floodlight",
				BaseColor: floodBase,
				Emissive:  floodEmissive,
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.cabin,
			mat: scenemodel.Material{
				Name:      "submersible_cabin_glow",
				BaseColor: cabinBase,
				Emissive:  cabinEmissive,
				Roughness: 0.30,
				Metallic:  0.06,
			},
		},
	}
}

// ============================================================================
// Style 1: Deep-Sea Research Submersible (Alvin / Triton-style)
// ============================================================================

func msbmsBuildResearch(opts msbmsOptions, rng *msbmsRNG, mats *msbmsMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	skidR := math.Max(0.045, w*0.022)
	skidY := skidR
	skidX := w * 0.34
	skidZFront := d * 0.36
	skidZBack := -d * 0.36

	// Twin tubular crash skids with upturned ski tips.
	for _, side := range []float64{-1, 1} {
		sx := side * skidX
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, skidZBack), msbmsV3(sx, skidY, skidZFront), skidR, skidR, 12)
		// Upturned front tip.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, skidZFront), msbmsV3(sx, skidY+h*0.10, skidZFront+d*0.09), skidR, skidR*0.85, 10)
		msbmsAddSphere(mats.frame, msbmsV3(sx, skidY+h*0.10, skidZFront+d*0.09), skidR*0.85, 10, 6)
		// Upturned rear tip.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, skidZBack), msbmsV3(sx, skidY+h*0.07, skidZBack-d*0.06), skidR, skidR*0.85, 10)
		msbmsAddSphere(mats.frame, msbmsV3(sx, skidY+h*0.07, skidZBack-d*0.06), skidR*0.85, 10, 6)
		// Skid wear pads.
		msbmsAddOrientedBox(mats.steel, msbmsV3(sx, skidY*0.45, 0), msbmsV3(skidR*1.6, skidR*0.5, d*0.58), 0, 0, 0)
	}

	// Cross-braces between skids.
	for _, zFrac := range []float64{-0.28, 0.0, 0.24} {
		zb := d * zFrac
		msbmsAddCylinderBetween(mats.frame, msbmsV3(-skidX, skidY, zb), msbmsV3(skidX, skidY, zb), skidR*0.75, skidR*0.75, 10)
	}

	// Main hull elevation and dimensions.
	hullCY := h * 0.44
	hullRX := w * 0.38
	hullRY := h * 0.29

	// Angled titanium support struts from skids up to hull chassis.
	for _, side := range []float64{-1, 1} {
		sx := side * skidX
		for _, zFrac := range []float64{-0.26, 0.02, 0.24} {
			zb := d * zFrac
			msbmsAddCylinderBetween(mats.frame,
				msbmsV3(sx, skidY+skidR*0.4, zb),
				msbmsV3(side*hullRX*0.62, hullCY-hullRY*0.55, zb*0.92),
				skidR*0.72, skidR*0.68, 10)
		}
	}

	// Titanium pressure sphere nested in the forward-mid section.
	sphereR := math.Min(hullRX*0.92, hullRY*0.98)
	sphereZ := d * 0.14
	msbmsAddSphere(mats.frame, msbmsV3(0, hullCY, sphereZ), sphereR, 24, 14)

	// Sculpted hydrodynamic syntactic-foam hull fairing (swept along Z from nose to tail).
	hullStations := []msbmsZStation{
		{z: -d * 0.46, cy: hullCY + hullRY*0.05, rx: hullRX * 0.16, ry: hullRY * 0.18},
		{z: -d * 0.34, cy: hullCY + hullRY*0.04, rx: hullRX * 0.46, ry: hullRY * 0.50},
		{z: -d * 0.16, cy: hullCY + hullRY*0.02, rx: hullRX * 0.84, ry: hullRY * 0.84},
		{z: d * 0.02, cy: hullCY + hullRY*0.02, rx: hullRX * 1.00, ry: hullRY * 0.96},
		{z: d * 0.16, cy: hullCY + hullRY*0.02, rx: hullRX * 0.96, ry: hullRY * 0.94},
		{z: d * 0.28, cy: hullCY, rx: hullRX * 0.72, ry: hullRY * 0.74},
	}
	msbmsAddZLoft(mats.hull, hullStations, 24, true, true)

	// Hazard-orange side trim stripes and ballast tank fairings along flanks.
	for _, side := range []float64{-1, 1} {
		// Side ballast pod.
		msbmsAddEllipsoid(mats.accent,
			msbmsV3(side*hullRX*0.86, hullCY-hullRY*0.10, -d*0.04),
			hullRX*0.20, hullRY*0.26, d*0.26, 16, 10)
		// Side grab rail along hull.
		msbmsAddCylinderBetween(mats.steel,
			msbmsV3(side*hullRX*0.98, hullCY+hullRY*0.28, -d*0.18),
			msbmsV3(side*hullRX*0.96, hullCY+hullRY*0.28, d*0.18),
			0.022, 0.022, 8)
		for _, gz := range []float64{-0.15, 0.0, 0.15} {
			msbmsAddCylinderBetween(mats.steel,
				msbmsV3(side*hullRX*0.82, hullCY+hullRY*0.26, d*gz),
				msbmsV3(side*hullRX*0.97, hullCY+hullRY*0.28, d*gz),
				0.018, 0.018, 8)
		}
	}

	// Forward crystal-clear acrylic bubble viewport dome (+Z nose).
	domeR := sphereR * 0.76
	domeZ := d * 0.27
	// Heavy titanium viewport bezel ring.
	msbmsAddHollowRing(mats.frame, msbmsV3(0, hullCY, domeZ-domeR*0.08), msbmsV3(0, 0, 1), domeR*1.12, domeR*0.92, domeR*0.22, 24)
	// Fastener bolts around viewport flange.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		bx := math.Cos(ang) * domeR * 1.03
		by := hullCY + math.Sin(ang)*domeR*1.03
		msbmsAddCylinderBetween(mats.steel,
			msbmsV3(bx, by, domeZ+domeR*0.01),
			msbmsV3(bx, by, domeZ+domeR*0.08),
			0.020, 0.020, 6)
	}
	// Interior pilot cabin glow recessed behind the acrylic bubble.
	msbmsAddHemisphere(mats.cabin, msbmsV3(0, hullCY, domeZ-domeR*0.04), msbmsV3(0, 0, 1), domeR*0.78, 18, 8)
	// Thick curved acrylic viewport dome protruding forward.
	msbmsAddHemisphere(mats.acrylic, msbmsV3(0, hullCY, domeZ+domeR*0.02), msbmsV3(0, 0, 1), domeR, 24, 12)

	// Upper conning sail / hatch tower.
	sailBaseY := hullCY + hullRY*0.78
	sailTopY := h * 0.90
	sailZ := d * 0.08
	sailRX := hullRX * 0.42
	sailRZ := d * 0.13
	msbmsAddEllipsoid(mats.hull, msbmsV3(0, sailBaseY+(sailTopY-sailBaseY)*0.45, sailZ), sailRX, (sailTopY-sailBaseY)*0.65, sailRZ, 18, 10)
	// Conning hatch collar and orange visibility band.
	hatchR := math.Min(sailRX*0.78, sailRZ*0.72)
	msbmsAddCylinderBetween(mats.accent, msbmsV3(0, sailTopY-h*0.06, sailZ), msbmsV3(0, sailTopY, sailZ), hatchR*1.06, hatchR*1.02, 20)
	msbmsAddCylinderBetween(mats.frame, msbmsV3(0, sailTopY, sailZ), msbmsV3(0, sailTopY+h*0.035, sailZ), hatchR*0.92, hatchR*0.86, 20)
	// Hatch pressure handwheel (torus + 4 spokes).
	wheelY := sailTopY + h*0.065
	wheelR := hatchR * 0.48
	msbmsAddCylinderBetween(mats.steel, msbmsV3(0, sailTopY+h*0.03, sailZ), msbmsV3(0, wheelY, sailZ), 0.024, 0.024, 8)
	msbmsAddTorus(mats.steel, msbmsV3(0, wheelY, sailZ), msbmsV3(0, 1, 0), wheelR, 0.018, 18, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		msbmsAddCylinderBetween(mats.steel,
			msbmsV3(0, wheelY, sailZ),
			msbmsV3(math.Cos(ang)*wheelR, wheelY, sailZ+math.Sin(ang)*wheelR),
			0.014, 0.014, 6)
	}

	// Dorsal sonar mast and recovery strobe beacon.
	mastZ := -d * 0.08
	mastTopY := h * 0.98
	msbmsAddCylinderBetween(mats.frame, msbmsV3(0, hullCY+hullRY*0.75, mastZ), msbmsV3(0, mastTopY, mastZ), 0.032, 0.020, 10)
	msbmsAddSphere(mats.floodlight, msbmsV3(0, mastTopY+0.03, mastZ), 0.042, 12, 8)
	// Forward acoustic transducer fin.
	msbmsAddOrientedBox(mats.accent, msbmsV3(0, hullCY+hullRY*0.90, -d*0.24), msbmsV3(0.06, h*0.18, d*0.16), -0.18, 0, 0)

	// Stern shrouded main propeller thruster + cruciform stabilizer fins.
	sternZ := -d * 0.48
	sternR := math.Min(hullRX*0.36, hullRY*0.42)
	msbmsAddHollowRing(mats.frame, msbmsV3(0, hullCY+hullRY*0.05, sternZ), msbmsV3(0, 0, 1), sternR*1.16, sternR*0.96, d*0.09, 20)
	msbmsAddPropeller(mats.steel, msbmsV3(0, hullCY+hullRY*0.05, sternZ), msbmsV3(0, 0, 1), sternR*0.88, 4, rng.Float64()*math.Pi)
	// Stabilizer fins.
	msbmsAddOrientedBox(mats.accent, msbmsV3(0, hullCY+hullRY*0.05, sternZ+d*0.04), msbmsV3(sternR*2.9, 0.045, d*0.12), 0, 0, 0)
	msbmsAddOrientedBox(mats.accent, msbmsV3(0, hullCY+hullRY*0.05, sternZ+d*0.04), msbmsV3(0.045, sternR*2.6, d*0.12), 0, 0, 0)

	// Twin port/starboard shrouded vectoring side thrusters.
	sideThrusterR := sternR * 0.72
	for _, side := range []float64{-1, 1} {
		tx := side * (hullRX*1.12 + sideThrusterR*0.55)
		ty := hullCY + hullRY*0.08
		tz := -d * 0.14
		// Outrigger pylon.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(side*hullRX*0.74, ty, tz), msbmsV3(tx-side*sideThrusterR*0.95, ty, tz), 0.055, 0.045, 10)
		// Shroud duct + propeller.
		msbmsAddHollowRing(mats.frame, msbmsV3(tx, ty, tz), msbmsV3(0, 0, 1), sideThrusterR*1.16, sideThrusterR*0.94, d*0.07, 18)
		msbmsAddPropeller(mats.steel, msbmsV3(tx, ty, tz), msbmsV3(0, 0, 1), sideThrusterR*0.86, 4, rng.Float64()*math.Pi)
	}

	// Forward sample basket mounted between the front skids.
	trayY := skidY + h*0.07
	trayZ := skidZFront - d*0.04
	trayW := skidX * 1.45
	trayD := d * 0.16
	trayH := h * 0.08
	msbmsAddOrientedBox(mats.frame, msbmsV3(0, trayY, trayZ), msbmsV3(trayW, 0.03, trayD), 0, 0, 0)
	msbmsAddOrientedBox(mats.steel, msbmsV3(0, trayY+trayH*0.5, trayZ+trayD*0.48), msbmsV3(trayW, trayH, 0.022), 0, 0, 0)
	msbmsAddOrientedBox(mats.steel, msbmsV3(0, trayY+trayH*0.5, trayZ-trayD*0.48), msbmsV3(trayW, trayH, 0.022), 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		msbmsAddOrientedBox(mats.steel, msbmsV3(side*trayW*0.48, trayY+trayH*0.5, trayZ), msbmsV3(0.022, trayH, trayD), 0, 0, 0)
	}
	// Core sample cylinders sitting inside the basket.
	for i := -1; i <= 1; i++ {
		cx := float64(i) * trayW * 0.24
		msbmsAddCylinderBetween(mats.accent, msbmsV3(cx, trayY+0.02, trayZ), msbmsV3(cx, trayY+trayH*1.45, trayZ), 0.042, 0.042, 10)
		msbmsAddCylinderBetween(mats.steel, msbmsV3(cx, trayY+trayH*1.45, trayZ), msbmsV3(cx, trayY+trayH*1.75, trayZ), 0.022, 0.022, 8)
	}

	// Overhead curved floodlight bar with 4 aimed LED pods + 2 lower skid spot lamps.
	barY := hullCY + hullRY*0.78
	barZ := domeZ + domeR*0.18
	barHalfW := hullRX * 0.78
	msbmsAddCylinderBetween(mats.frame, msbmsV3(-barHalfW, barY, barZ), msbmsV3(barHalfW, barY, barZ), 0.028, 0.028, 10)
	for _, side := range []float64{-1, 1} {
		msbmsAddCylinderBetween(mats.frame,
			msbmsV3(side*hullRX*0.55, hullCY+hullRY*0.58, domeZ-domeR*0.12),
			msbmsV3(side*barHalfW*0.88, barY, barZ),
			0.024, 0.024, 8)
	}
	for _, xFrac := range []float64{-0.78, -0.28, 0.28, 0.78} {
		lx := xFrac * barHalfW
		msbmsAddFloodlightPod(mats, msbmsV3(lx, barY-0.02, barZ+0.05), msbmsV3(xFrac*0.15, -0.18, 1.0), 0.068, 0.13)
	}
	for _, side := range []float64{-1, 1} {
		msbmsAddFloodlightPod(mats, msbmsV3(side*skidX*0.88, skidY+h*0.12, skidZFront+d*0.03), msbmsV3(side*0.12, -0.08, 1.0), 0.055, 0.11)
	}

	// Twin articulated hydraulic manipulator arms (optional via -arms).
	armScale := math.Min(w, d) * 0.24
	for _, side := range []float64{-1, 1} {
		shoulder := msbmsV3(side*hullRX*0.72, hullCY-hullRY*0.42, domeZ-domeR*0.10)
		// Shoulder mounting turret (always present).
		msbmsAddSphere(mats.frame, shoulder, armScale*0.16, 12, 8)
		if opts.Arms {
			poseJitter := (rng.Float64() - 0.5) * 0.14
			msbmsAddManipulatorArm(mats, shoulder, side, armScale, poseJitter)
		}
	}
}

// ============================================================================
// Style 2: Vintage 1930s Steel Bathysphere on Tubular Deck Cradle
// ============================================================================

func msbmsBuildBathysphere(opts msbmsOptions, rng *msbmsRNG, mats *msbmsMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Spherical diving bell radius derived from overall bounds.
	sphereR := math.Min(math.Min(w, d)*0.34, h*0.33)
	cradleH := h * 0.20
	sphereCY := cradleH + sphereR*0.86

	// Tubular steel deck cradle resting on y = 0.
	tubeR := math.Max(0.04, sphereR*0.052)
	baseHalfX := sphereR * 1.18
	baseHalfZ := sphereR * 1.18
	baseY := tubeR

	// Perimeter base rails.
	msbmsAddCylinderBetween(mats.frame, msbmsV3(-baseHalfX, baseY, -baseHalfZ), msbmsV3(baseHalfX, baseY, -baseHalfZ), tubeR, tubeR, 10)
	msbmsAddCylinderBetween(mats.frame, msbmsV3(-baseHalfX, baseY, baseHalfZ), msbmsV3(baseHalfX, baseY, baseHalfZ), tubeR, tubeR, 10)
	msbmsAddCylinderBetween(mats.frame, msbmsV3(-baseHalfX, baseY, -baseHalfZ), msbmsV3(-baseHalfX, baseY, baseHalfZ), tubeR, tubeR, 10)
	msbmsAddCylinderBetween(mats.frame, msbmsV3(baseHalfX, baseY, -baseHalfZ), msbmsV3(baseHalfX, baseY, baseHalfZ), tubeR, tubeR, 10)
	// Corner deck foot pads.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			msbmsAddOrientedBox(mats.steel, msbmsV3(sx*baseHalfX, tubeR*0.5, sz*baseHalfZ), msbmsV3(tubeR*3.2, tubeR, tubeR*3.2), 0, 0, 0)
		}
	}
	// Cradle saddle ring supporting the lower hemisphere of the bathysphere.
	saddleY := sphereCY - sphereR*0.64
	saddleR := sphereR * 0.80
	msbmsAddTorus(mats.frame, msbmsV3(0, saddleY, 0), msbmsV3(0, 1, 0), saddleR, tubeR*1.05, 24, 10)
	// 4 angled cradle support legs from corners up to saddle ring.
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		cx, cz := math.Cos(ang), math.Sin(ang)
		foot := msbmsV3(math.Copysign(baseHalfX, cx), baseY, math.Copysign(baseHalfZ, cz))
		top := msbmsV3(cx*saddleR, saddleY, cz*saddleR)
		msbmsAddCylinderBetween(mats.frame, foot, top, tubeR*0.92, tubeR*0.86, 10)
		// Mid cross-brace to center hub.
		msbmsAddCylinderBetween(mats.frame, foot, msbmsV3(0, baseY+cradleH*0.25, 0), tubeR*0.68, tubeR*0.68, 8)
	}
	msbmsAddSphere(mats.frame, msbmsV3(0, baseY+cradleH*0.25, 0), tubeR*1.2, 10, 8)

	// Main riveted cast-steel pressure sphere.
	msbmsAddSphere(mats.hull, msbmsV3(0, sphereCY, 0), sphereR, 28, 18)

	// Equatorial bolted reinforcement flange and brass rivets.
	msbmsAddHollowRing(mats.frame, msbmsV3(0, sphereCY, 0), msbmsV3(0, 1, 0), sphereR*1.045, sphereR*0.96, sphereR*0.10, 28)
	for i := 0; i < 20; i++ {
		ang := float64(i) * 2.0 * math.Pi / 20.0
		rx := math.Cos(ang) * sphereR * 1.045
		rz := math.Sin(ang) * sphereR * 1.045
		msbmsAddSphere(mats.accent, msbmsV3(rx, sphereCY+sphereR*0.025, rz), sphereR*0.022, 8, 6)
		msbmsAddSphere(mats.accent, msbmsV3(rx, sphereCY-sphereR*0.025, rz), sphereR*0.022, 8, 6)
	}

	// Three heavy bolted quartz portholes facing forward (+Z and ±34 degrees).
	portholeAngles := []float64{0, -0.58, 0.58}
	for idx, yaw := range portholeAngles {
		dir := msbmsV3(math.Sin(yaw), 0.04, math.Cos(yaw))
		dir = msbmsV3Norm(dir)
		portR := sphereR * 0.24
		if idx != 0 {
			portR = sphereR * 0.19
		}
		portBase := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(dir, sphereR*0.94))
		portTip := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(dir, sphereR*1.14))
		// Cast-steel gunport sleeve.
		msbmsAddCylinderBetween(mats.frame, portBase, portTip, portR*1.22, portR*1.12, 18)
		// Heavy bolted maritime brass bezel ring.
		msbmsAddHollowRing(mats.accent, portTip, dir, portR*1.26, portR*0.86, sphereR*0.075, 18)
		// Warm interior cabin glow behind quartz lens.
		cabinPos := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(dir, sphereR*1.08))
		msbmsAddHemisphere(mats.cabin, cabinPos, dir, portR*0.72, 14, 6)
		// Thick curved quartz porthole glass.
		glassPos := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(dir, sphereR*1.13))
		msbmsAddHemisphere(mats.acrylic, glassPos, dir, portR*0.86, 16, 8)
		// Brass clamping bolts around the bezel.
		ref := msbmsV3(0, 1, 0)
		right := msbmsV3Norm(msbmsV3Cross(ref, dir))
		up := msbmsV3Norm(msbmsV3Cross(dir, right))
		for b := 0; b < 8; b++ {
			bang := float64(b) * 2.0 * math.Pi / 8.0
			offset := msbmsV3Add(msbmsV3Scale(right, math.Cos(bang)*portR*1.08), msbmsV3Scale(up, math.Sin(bang)*portR*1.08))
			bPos := msbmsV3Add(portTip, msbmsV3Add(offset, msbmsV3Scale(dir, sphereR*0.04)))
			msbmsAddSphere(mats.steel, bPos, portR*0.08, 6, 4)
		}
	}

	// Rear bolted circular entrance manhole hatch (-Z) with central locking wheel.
	hatchDir := msbmsV3(0, 0.08, -1)
	hatchDir = msbmsV3Norm(hatchDir)
	hatchR := sphereR * 0.34
	hatchBase := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(hatchDir, sphereR*0.92))
	hatchTip := msbmsV3Add(msbmsV3(0, sphereCY, 0), msbmsV3Scale(hatchDir, sphereR*1.08))
	msbmsAddCylinderBetween(mats.frame, hatchBase, hatchTip, hatchR*1.08, hatchR*0.98, 20)
	wheelPos := msbmsV3Add(hatchTip, msbmsV3Scale(hatchDir, sphereR*0.09))
	msbmsAddCylinderBetween(mats.steel, hatchTip, wheelPos, 0.028, 0.028, 8)
	msbmsAddTorus(mats.steel, wheelPos, hatchDir, hatchR*0.52, 0.022, 18, 8)

	// Top forged tether shackle, lifting bail, and armored umbilical cable gland.
	apexY := sphereCY + sphereR
	msbmsAddCylinderBetween(mats.frame, msbmsV3(0, apexY-sphereR*0.08, 0), msbmsV3(0, apexY+sphereR*0.12, 0), sphereR*0.20, sphereR*0.16, 16)
	msbmsAddTorus(mats.steel, msbmsV3(0, apexY+sphereR*0.24, 0), msbmsV3(0, 0, 1), sphereR*0.14, sphereR*0.036, 18, 8)
	// Umbilical cable entry gland beside apex.
	msbmsAddCylinderBetween(mats.accent,
		msbmsV3(sphereR*0.26, apexY-sphereR*0.06, -sphereR*0.10),
		msbmsV3(sphereR*0.32, apexY+sphereR*0.20, -sphereR*0.14),
		sphereR*0.065, sphereR*0.048, 12)

	// Brass exterior searchlight lamp mounted on upper-right brow.
	lampMount := msbmsV3(sphereR*0.44, sphereCY+sphereR*0.64, sphereR*0.58)
	msbmsAddCylinderBetween(mats.accent,
		msbmsV3(sphereR*0.34, sphereCY+sphereR*0.56, sphereR*0.44),
		lampMount, 0.030, 0.026, 8)
	msbmsAddBrassLamp(mats, lampMount, msbmsV3(0.14, -0.16, 1.0), sphereR*0.15, sphereR*0.26)

	// Twin external compressed-air / ballast cylinders strapped to lower-rear flanks.
	for _, side := range []float64{-1, 1} {
		tx := side * sphereR * 0.88
		tz := -sphereR * 0.56
		msbmsAddCylinderBetween(mats.frame, msbmsV3(tx, sphereCY-sphereR*0.44, tz), msbmsV3(tx, sphereCY+sphereR*0.30, tz), sphereR*0.13, sphereR*0.13, 14)
		msbmsAddSphere(mats.frame, msbmsV3(tx, sphereCY+sphereR*0.30, tz), sphereR*0.13, 12, 8)
		msbmsAddSphere(mats.frame, msbmsV3(tx, sphereCY-sphereR*0.44, tz), sphereR*0.13, 12, 8)
		// Brass mounting straps.
		for _, sy := range []float64{-0.22, 0.10} {
			msbmsAddTorus(mats.accent, msbmsV3(tx, sphereCY+sphereR*sy, tz), msbmsV3(0, 1, 0), sphereR*0.138, 0.016, 14, 6)
		}
	}

	// Optional articulated vintage mechanical grabber arms.
	armScale := sphereR * 0.72
	for _, side := range []float64{-1, 1} {
		shoulder := msbmsV3(side*sphereR*0.86, sphereCY-sphereR*0.26, sphereR*0.44)
		msbmsAddSphere(mats.accent, shoulder, armScale*0.15, 10, 8)
		if opts.Arms {
			poseJitter := (rng.Float64() - 0.5) * 0.16
			msbmsAddManipulatorArm(mats, shoulder, side, armScale, poseJitter)
		}
	}
}

// ============================================================================
// Style 3: Compact Yellow ROV Exploration Pod (Open Titanium Frame)
// ============================================================================

func msbmsBuildRover(opts msbmsOptions, rng *msbmsRNG, mats *msbmsMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	tubeR := math.Max(0.032, math.Min(w, h)*0.024)
	halfW := w * 0.40
	halfD := d * 0.42
	skidY := tubeR
	midY := h * 0.48
	topY := h * 0.88

	// Open tubular titanium roll cage & landing skids.
	for _, side := range []float64{-1, 1} {
		sx := side * halfW
		// Bottom skid runner.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, -halfD), msbmsV3(sx, skidY, halfD), tubeR*1.15, tubeR*1.15, 10)
		// Mid & top longitudinal rails.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, midY, -halfD*0.92), msbmsV3(sx, midY, halfD*0.92), tubeR*0.90, tubeR*0.90, 10)
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx*0.92, topY, -halfD*0.86), msbmsV3(sx*0.92, topY, halfD*0.86), tubeR*0.95, tubeR*0.95, 10)
		// Vertical & angled corner uprights.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, -halfD*0.92), msbmsV3(sx*0.92, topY, -halfD*0.86), tubeR, tubeR, 10)
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, halfD*0.92), msbmsV3(sx*0.92, topY, halfD*0.86), tubeR, tubeR, 10)
		// Diagonal side truss strut.
		msbmsAddCylinderBetween(mats.frame, msbmsV3(sx, skidY, -halfD*0.88), msbmsV3(sx, midY, halfD*0.88), tubeR*0.72, tubeR*0.72, 8)
		// Skid wear strip.
		msbmsAddOrientedBox(mats.steel, msbmsV3(sx, skidY*0.4, 0), msbmsV3(tubeR*1.8, tubeR*0.5, halfD*1.8), 0, 0, 0)
	}

	// Transverse cross-bars connecting port & starboard cage frames.
	for _, zFrac := range []float64{-0.90, 0.0, 0.90} {
		zb := halfD * zFrac
		msbmsAddCylinderBetween(mats.frame, msbmsV3(-halfW, skidY, zb), msbmsV3(halfW, skidY, zb), tubeR*0.85, tubeR*0.85, 10)
		msbmsAddCylinderBetween(mats.frame, msbmsV3(-halfW*0.92, topY, zb*0.94), msbmsV3(halfW*0.92, topY, zb*0.94), tubeR*0.88, tubeR*0.88, 10)
	}

	// Yellow syntactic-foam buoyancy top block nested inside upper roll cage.
	foamH := h * 0.34
	foamCY := topY - foamH*0.44
	msbmsAddOrientedBox(mats.hull, msbmsV3(0, foamCY, 0), msbmsV3(halfW*1.76, foamH, halfD*1.64), 0, 0, 0)
	// Rounded forward & aft foam nose bevels.
	msbmsAddCylinderBetween(mats.hull, msbmsV3(-halfW*0.84, foamCY, halfD*0.82), msbmsV3(halfW*0.84, foamCY, halfD*0.82), foamH*0.48, foamH*0.48, 14)
	msbmsAddCylinderBetween(mats.hull, msbmsV3(-halfW*0.84, foamCY, -halfD*0.82), msbmsV3(halfW*0.84, foamCY, -halfD*0.82), foamH*0.48, foamH*0.48, 14)
	// Hazard-orange corner bumper strips on buoyancy block.
	for _, side := range []float64{-1, 1} {
		msbmsAddOrientedBox(mats.accent, msbmsV3(side*halfW*0.91, foamCY, 0), msbmsV3(tubeR*1.6, foamH*0.36, halfD*1.58), 0, 0, 0)
	}
	// Top lifting bail & acoustic transponder beacon.
	msbmsAddTorus(mats.steel, msbmsV3(0, topY+h*0.06, 0), msbmsV3(0, 0, 1), h*0.08, tubeR*0.75, 16, 8)
	msbmsAddCylinderBetween(mats.frame, msbmsV3(halfW*0.48, topY, -halfD*0.42), msbmsV3(halfW*0.48, topY+h*0.14, -halfD*0.42), 0.032, 0.022, 10)
	msbmsAddSphere(mats.floodlight, msbmsV3(halfW*0.48, topY+h*0.16, -halfD*0.42), 0.036, 10, 6)

	// Lower titanium electronics pressure cylinder and twin battery pods.
	coreR := math.Min(halfW*0.46, h*0.20)
	coreY := h * 0.34
	msbmsAddCylinderBetween(mats.frame, msbmsV3(0, coreY, -halfD*0.72), msbmsV3(0, coreY, halfD*0.64), coreR, coreR, 20)
	msbmsAddCylinderBetween(mats.steel, msbmsV3(0, coreY, -halfD*0.76), msbmsV3(0, coreY, -halfD*0.70), coreR*1.06, coreR*1.06, 20)
	for _, side := range []float64{-1, 1} {
		msbmsAddCylinderBetween(mats.frame,
			msbmsV3(side*halfW*0.64, skidY+h*0.12, -halfD*0.58),
			msbmsV3(side*halfW*0.64, skidY+h*0.12, halfD*0.36),
			coreR*0.44, coreR*0.44, 14)
	}

	// Forward hemispherical camera / viewport dome (+Z).
	domeR := coreR * 0.94
	domeZ := halfD * 0.66
	msbmsAddHollowRing(mats.frame, msbmsV3(0, coreY, domeZ), msbmsV3(0, 0, 1), domeR*1.16, domeR*0.92, domeR*0.24, 22)
	msbmsAddHemisphere(mats.cabin, msbmsV3(0, coreY, domeZ-domeR*0.04), msbmsV3(0, 0, 1), domeR*0.76, 16, 8)
	msbmsAddHemisphere(mats.acrylic, msbmsV3(0, coreY, domeZ+domeR*0.04), msbmsV3(0, 0, 1), domeR, 22, 10)

	// Four shrouded vector thrusters (2 aft horizontal + 2 lateral/vertical angled).
	thrusterR := math.Min(halfW*0.30, h*0.18)
	for _, side := range []float64{-1, 1} {
		// Aft main thrusters.
		aftPos := msbmsV3(side*halfW*0.62, midY, -halfD*0.96)
		msbmsAddHollowRing(mats.frame, aftPos, msbmsV3(0, 0, 1), thrusterR*1.16, thrusterR*0.94, d*0.075, 18)
		msbmsAddPropeller(mats.steel, aftPos, msbmsV3(0, 0, 1), thrusterR*0.86, 4, rng.Float64()*math.Pi)

		// Vertical heave thrusters tucked into upper flanks.
		vertPos := msbmsV3(side*halfW*0.72, midY+h*0.06, halfD*0.18)
		msbmsAddHollowRing(mats.frame, vertPos, msbmsV3(0, 1, 0), thrusterR*0.96, thrusterR*0.78, h*0.09, 16)
		msbmsAddPropeller(mats.steel, vertPos, msbmsV3(0, 1, 0), thrusterR*0.72, 4, rng.Float64()*math.Pi)
	}

	// Forward LED floodlight array (4 upper brow pods + 2 lower side pods).
	browY := foamCY - foamH*0.36
	browZ := halfD * 0.92
	for _, xFrac := range []float64{-0.68, -0.26, 0.26, 0.68} {
		msbmsAddFloodlightPod(mats, msbmsV3(xFrac*halfW, browY, browZ), msbmsV3(xFrac*0.12, -0.14, 1.0), 0.056, 0.11)
	}
	for _, side := range []float64{-1, 1} {
		msbmsAddFloodlightPod(mats, msbmsV3(side*halfW*0.74, coreY, halfD*0.82), msbmsV3(side*0.16, -0.06, 1.0), 0.048, 0.10)
	}

	// Twin compact hydraulic manipulator arms & under-slung sample tray.
	armScale := math.Min(w, d) * 0.23
	for _, side := range []float64{-1, 1} {
		shoulder := msbmsV3(side*halfW*0.64, skidY+h*0.14, halfD*0.66)
		msbmsAddSphere(mats.frame, shoulder, armScale*0.15, 10, 8)
		if opts.Arms {
			poseJitter := (rng.Float64() - 0.5) * 0.14
			msbmsAddManipulatorArm(mats, shoulder, side, armScale, poseJitter)
		}
	}
}

// ============================================================================
// Reusable Submersible Sub-Assemblies
// ============================================================================

// msbmsAddManipulatorArm builds an articulated 3-segment hydraulic manipulator
// arm with shoulder joint, upper boom, hydraulic actuator cylinder, elbow,
// forearm, wrist collar, and twin pincer claw jaws.
func msbmsAddManipulatorArm(mats *msbmsMaterials, shoulder math3d.Vec3, side, scale, poseJitter float64) {
	rMain := math.Max(0.024, scale*0.072)
	rFore := rMain * 0.80

	elbow := msbmsV3Add(shoulder, msbmsV3(
		side*scale*(0.24+poseJitter*0.25),
		-scale*(0.16-poseJitter*0.20),
		scale*(0.52+poseJitter*0.20),
	))
	wrist := msbmsV3Add(elbow, msbmsV3(
		-side*scale*(0.18+poseJitter*0.15),
		scale*(0.06+poseJitter*0.15),
		scale*(0.56+poseJitter*0.15),
	))

	// Upper boom & hydraulic piston actuator.
	msbmsAddCylinderBetween(mats.steel, shoulder, elbow, rMain, rMain*0.92, 10)
	pistonA := msbmsV3Add(shoulder, msbmsV3(0, rMain*2.0, 0))
	pistonB := msbmsV3Add(elbow, msbmsV3(0, rMain*1.6, -scale*0.08))
	pistonMid := msbmsV3Scale(msbmsV3Add(pistonA, pistonB), 0.5)
	msbmsAddCylinderBetween(mats.frame, pistonA, pistonMid, rMain*0.62, rMain*0.62, 8)
	msbmsAddCylinderBetween(mats.steel, pistonMid, pistonB, rMain*0.36, rMain*0.36, 8)

	// Elbow rotary joint.
	msbmsAddSphere(mats.frame, elbow, rMain*1.35, 10, 8)

	// Forearm & wrist collar.
	msbmsAddCylinderBetween(mats.steel, elbow, wrist, rFore, rFore*0.86, 10)
	msbmsAddSphere(mats.frame, wrist, rFore*1.25, 10, 8)

	// Twin pincer claw jaws extending forward from wrist.
	clawDir := msbmsV3Norm(msbmsV3Sub(wrist, elbow))
	right := msbmsV3Norm(msbmsV3Cross(msbmsV3(0, 1, 0), clawDir))
	if msbmsV3Len(right) < 1e-4 {
		right = msbmsV3(1, 0, 0)
	}
	jawLen := scale * 0.24
	jawSpread := scale * 0.11
	for _, jSide := range []float64{-1, 1} {
		knuckle := msbmsV3Add(wrist, msbmsV3Add(
			msbmsV3Scale(clawDir, jawLen*0.55),
			msbmsV3Scale(right, jSide*jawSpread),
		))
		tip := msbmsV3Add(wrist, msbmsV3Add(
			msbmsV3Scale(clawDir, jawLen*1.12),
			msbmsV3Scale(right, jSide*jawSpread*0.35),
		))
		msbmsAddCylinderBetween(mats.steel, wrist, knuckle, rFore*0.48, rFore*0.42, 8)
		msbmsAddCylinderBetween(mats.steel, knuckle, tip, rFore*0.42, rFore*0.20, 8)
	}
}

// msbmsAddFloodlightPod builds an underwater LED floodlight housing with
// bezel and emissive lens aimed along dir.
func msbmsAddFloodlightPod(mats *msbmsMaterials, center, dir math3d.Vec3, radius, length float64) {
	axis := msbmsV3Norm(dir)
	back := msbmsV3Sub(center, msbmsV3Scale(axis, length*0.5))
	front := msbmsV3Add(center, msbmsV3Scale(axis, length*0.5))
	msbmsAddCylinderBetween(mats.frame, back, front, radius*0.82, radius*1.04, 14)
	msbmsAddHollowRing(mats.steel, front, axis, radius*1.08, radius*0.86, length*0.18, 14)
	msbmsAddHemisphere(mats.floodlight, msbmsV3Add(front, msbmsV3Scale(axis, length*0.02)), axis, radius*0.84, 14, 6)
}

// msbmsAddBrassLamp builds a vintage maritime brass exterior searchlight.
func msbmsAddBrassLamp(mats *msbmsMaterials, center, dir math3d.Vec3, radius, length float64) {
	axis := msbmsV3Norm(dir)
	back := msbmsV3Sub(center, msbmsV3Scale(axis, length*0.55))
	front := msbmsV3Add(center, msbmsV3Scale(axis, length*0.45))
	msbmsAddCylinderBetween(mats.accent, back, front, radius*0.62, radius*1.08, 16)
	msbmsAddHollowRing(mats.accent, front, axis, radius*1.15, radius*0.90, length*0.18, 16)
	msbmsAddHemisphere(mats.floodlight, msbmsV3Add(front, msbmsV3Scale(axis, length*0.02)), axis, radius*0.88, 14, 6)
}

// msbmsAddPropeller builds a hub and pitched propeller blades around axis.
func msbmsAddPropeller(sub *msbmsSubmesh, center, axis math3d.Vec3, radius float64, blades int, phase float64) {
	if blades < 2 || radius <= 1e-6 {
		return
	}
	a := msbmsV3Norm(axis)
	ref := msbmsV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = msbmsV3(1, 0, 0)
	}
	u := msbmsV3Norm(msbmsV3Cross(ref, a))
	v := msbmsV3Norm(msbmsV3Cross(a, u))

	hubR := radius * 0.22
	hubHalfL := radius * 0.24
	msbmsAddCylinderBetween(sub,
		msbmsV3Sub(center, msbmsV3Scale(a, hubHalfL)),
		msbmsV3Add(center, msbmsV3Scale(a, hubHalfL)),
		hubR, hubR*0.65, 12)

	for i := 0; i < blades; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(blades)
		radDir := msbmsV3Add(msbmsV3Scale(u, math.Cos(ang)), msbmsV3Scale(v, math.Sin(ang)))
		tanDir := msbmsV3Add(msbmsV3Scale(u, -math.Sin(ang)), msbmsV3Scale(v, math.Cos(ang)))
		// Pitch blade at ~30 deg.
		chordDir := msbmsV3Norm(msbmsV3Add(msbmsV3Scale(tanDir, 0.86), msbmsV3Scale(a, 0.50)))
		bladeNorm := msbmsV3Norm(msbmsV3Cross(radDir, chordDir))

		pRoot := msbmsV3Add(center, msbmsV3Scale(radDir, hubR*0.85))
		pTip := msbmsV3Add(center, msbmsV3Scale(radDir, radius))
		halfWRoot := radius * 0.13
		halfWTip := radius * 0.19
		halfThick := radius * 0.028

		// Front and back faces of a thin pitched blade slab.
		r0 := msbmsV3Sub(pRoot, msbmsV3Scale(chordDir, halfWRoot))
		r1 := msbmsV3Add(pRoot, msbmsV3Scale(chordDir, halfWRoot))
		t0 := msbmsV3Sub(pTip, msbmsV3Scale(chordDir, halfWTip))
		t1 := msbmsV3Add(pTip, msbmsV3Scale(chordDir, halfWTip))

		offP := msbmsV3Scale(bladeNorm, halfThick)
		offN := msbmsV3Scale(bladeNorm, -halfThick)
		negNorm := msbmsV3Scale(bladeNorm, -1)

		sub.addQuad(msbmsV3Add(r0, offP), msbmsV3Add(r1, offP), msbmsV3Add(t1, offP), msbmsV3Add(t0, offP), bladeNorm)
		sub.addQuad(msbmsV3Add(r1, offN), msbmsV3Add(r0, offN), msbmsV3Add(t0, offN), msbmsV3Add(t1, offN), negNorm)
		// Tip & edges.
		sub.addQuad(msbmsV3Add(t0, offP), msbmsV3Add(t1, offP), msbmsV3Add(t1, offN), msbmsV3Add(t0, offN), radDir)
		sub.addQuad(msbmsV3Add(r1, offP), msbmsV3Add(r1, offN), msbmsV3Add(t1, offN), msbmsV3Add(t1, offP), chordDir)
		sub.addQuad(msbmsV3Add(r0, offN), msbmsV3Add(r0, offP), msbmsV3Add(t0, offP), msbmsV3Add(t0, offN), msbmsV3Scale(chordDir, -1))
	}
}

// ============================================================================
// Core Procedural Geometry Primitives
// ============================================================================

type msbmsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msbmsZStation struct {
	z  float64
	cy float64
	rx float64
	ry float64
}

func msbmsV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msbmsV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msbmsV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msbmsV3Scale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func msbmsV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msbmsV3Len(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func msbmsV3Norm(v math3d.Vec3) math3d.Vec3 {
	l := msbmsV3Len(v)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (s *msbmsSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, msbmsV3Norm(n))
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msbmsSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3) {
	n = msbmsV3Norm(n)
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func msbmsRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	return msbmsV3(x, y, z)
}

func msbmsAddOrientedBox(sub *msbmsSubmesh, center, size math3d.Vec3, rx, ry, rz float64) {
	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xform := func(x, y, z float64) math3d.Vec3 {
		return msbmsV3Add(center, msbmsRotateEuler(msbmsV3(x, y, z), rx, ry, rz))
	}
	xnorm := func(x, y, z float64) math3d.Vec3 {
		return msbmsV3Norm(msbmsRotateEuler(msbmsV3(x, y, z), rx, ry, rz))
	}
	sub.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), xnorm(0, 0, 1))
	sub.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), xnorm(0, 0, -1))
	sub.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), xnorm(1, 0, 0))
	sub.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), xnorm(-1, 0, 0))
	sub.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), xnorm(0, 1, 0))
	sub.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), xnorm(0, -1, 0))
}

func msbmsAddCylinderBetween(sub *msbmsSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	if segs < 3 {
		segs = 6
	}
	dir := msbmsV3Sub(b, a)
	length := msbmsV3Len(dir)
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	yAxis := msbmsV3Norm(dir)
	ref := msbmsV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.95 {
		ref = msbmsV3(1, 0, 0)
	}
	xAxis := msbmsV3Norm(msbmsV3Cross(ref, yAxis))
	zAxis := msbmsV3Norm(msbmsV3Cross(yAxis, xAxis))

	slope := (rA - rB) / length
	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return msbmsV3Add(c, msbmsV3Add(msbmsV3Scale(xAxis, ca*r), msbmsV3Scale(zAxis, sa*r)))
	}
	ringNorm := func(ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := msbmsV3Add(msbmsV3Scale(xAxis, ca), msbmsV3Scale(zAxis, sa))
		return msbmsV3Norm(msbmsV3Add(rad, msbmsV3Scale(yAxis, slope)))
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
		sub.indices = append(sub.indices, i0, i2, i1, i0, i3, i2)
	}

	if rA > 1e-6 {
		negY := msbmsV3Scale(yAxis, -1)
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

// msbmsAddHollowRing builds a thick-walled open cylindrical shroud/bezel centered
// at center with axis direction, outer/inner radii, and axial length.
func msbmsAddHollowRing(sub *msbmsSubmesh, center, axis math3d.Vec3, rOut, rIn, length float64, segs int) {
	if segs < 6 || length <= 1e-6 || rOut <= rIn || rIn <= 1e-6 {
		return
	}
	a := msbmsV3Norm(axis)
	ref := msbmsV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = msbmsV3(1, 0, 0)
	}
	u := msbmsV3Norm(msbmsV3Cross(ref, a))
	v := msbmsV3Norm(msbmsV3Cross(a, u))

	cBack := msbmsV3Sub(center, msbmsV3Scale(a, length*0.5))
	cFront := msbmsV3Add(center, msbmsV3Scale(a, length*0.5))
	negA := msbmsV3Scale(a, -1)

	ringPt := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		return msbmsV3Add(c, msbmsV3Add(msbmsV3Scale(u, math.Cos(ang)*r), msbmsV3Scale(v, math.Sin(ang)*r)))
	}
	radNorm := func(ang float64) math3d.Vec3 {
		return msbmsV3Norm(msbmsV3Add(msbmsV3Scale(u, math.Cos(ang)), msbmsV3Scale(v, math.Sin(ang))))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		n0 := radNorm(ang0)
		n1 := radNorm(ang1)
		in0 := msbmsV3Scale(n0, -1)
		in1 := msbmsV3Scale(n1, -1)

		ob0, ob1 := ringPt(cBack, rOut, ang0), ringPt(cBack, rOut, ang1)
		of0, of1 := ringPt(cFront, rOut, ang0), ringPt(cFront, rOut, ang1)
		ib0, ib1 := ringPt(cBack, rIn, ang0), ringPt(cBack, rIn, ang1)
		if0, if1 := ringPt(cFront, rIn, ang0), ringPt(cFront, rIn, ang1)

		// Outer cylindrical wall.
		o0 := sub.addVertex(ob0, n0, u0, 0)
		o1 := sub.addVertex(ob1, n1, u1, 0)
		o2 := sub.addVertex(of1, n1, u1, 1)
		o3 := sub.addVertex(of0, n0, u0, 1)
		sub.indices = append(sub.indices, o0, o2, o1, o0, o3, o2)

		// Inner cylindrical wall (reversed winding).
		nI0 := sub.addVertex(ib0, in0, u0, 0)
		nI1 := sub.addVertex(ib1, in1, u1, 0)
		nI2 := sub.addVertex(if1, in1, u1, 1)
		nI3 := sub.addVertex(if0, in0, u0, 1)
		sub.indices = append(sub.indices, nI0, nI1, nI2, nI0, nI2, nI3)

		// Front annular rim (+axis).
		f0 := sub.addVertex(if0, a, u0, 0)
		f1 := sub.addVertex(if1, a, u1, 0)
		f2 := sub.addVertex(of1, a, u1, 1)
		f3 := sub.addVertex(of0, a, u0, 1)
		sub.indices = append(sub.indices, f0, f2, f1, f0, f3, f2)

		// Back annular rim (-axis).
		b0 := sub.addVertex(ib0, negA, u0, 0)
		b1 := sub.addVertex(ib1, negA, u1, 0)
		b2 := sub.addVertex(ob1, negA, u1, 1)
		b3 := sub.addVertex(ob0, negA, u0, 1)
		sub.indices = append(sub.indices, b0, b1, b2, b0, b2, b3)
	}
}

func msbmsAddSphere(sub *msbmsSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	msbmsAddEllipsoid(sub, center, radius, radius, radius, segs, rings)
}

func msbmsAddEllipsoid(sub *msbmsSubmesh, center math3d.Vec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 4 || rings < 3 {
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
				nx, ny, nz := sr*math.Cos(th), y, sr*math.Sin(th)
				p := msbmsV3Add(center, msbmsV3(nx*rx, ny*ry, nz*rz))
				n := msbmsV3Norm(msbmsV3(nx/rx, ny/ry, nz/rz))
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

// msbmsAddHemisphere builds an outward-facing dome oriented along axis.
func msbmsAddHemisphere(sub *msbmsSubmesh, center, axis math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 2 {
		return
	}
	a := msbmsV3Norm(axis)
	ref := msbmsV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = msbmsV3(1, 0, 0)
	}
	u := msbmsV3Norm(msbmsV3Cross(ref, a))
	v := msbmsV3Norm(msbmsV3Cross(a, u))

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
				return msbmsV3Norm(msbmsV3Add(
					msbmsV3Scale(a, cp),
					msbmsV3Add(msbmsV3Scale(u, sp*math.Cos(th)), msbmsV3Scale(v, sp*math.Sin(th))),
				))
			}

			n00 := dirAt(c0, s0, th0)
			n10 := dirAt(c0, s0, th1)
			n11 := dirAt(c1, s1, th1)
			n01 := dirAt(c1, s1, th0)

			p00 := msbmsV3Add(center, msbmsV3Scale(n00, radius))
			p10 := msbmsV3Add(center, msbmsV3Scale(n10, radius))
			p11 := msbmsV3Add(center, msbmsV3Scale(n11, radius))
			p01 := msbmsV3Add(center, msbmsV3Scale(n01, radius))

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

// msbmsAddTorus builds a torus centered at center whose ring lies in the plane
// perpendicular to axis.
func msbmsAddTorus(sub *msbmsSubmesh, center, axis math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	a := msbmsV3Norm(axis)
	ref := msbmsV3(0, 1, 0)
	if math.Abs(float64(a.Y)) > 0.92 {
		ref = msbmsV3(1, 0, 0)
	}
	u := msbmsV3Norm(msbmsV3Cross(ref, a))
	v := msbmsV3Norm(msbmsV3Cross(a, u))

	ptNorm := func(th, ph float64) (math3d.Vec3, math3d.Vec3) {
		rad := msbmsV3Add(msbmsV3Scale(u, math.Cos(th)), msbmsV3Scale(v, math.Sin(th)))
		n := msbmsV3Norm(msbmsV3Add(msbmsV3Scale(rad, math.Cos(ph)), msbmsV3Scale(a, math.Sin(ph))))
		ringC := msbmsV3Add(center, msbmsV3Scale(rad, majorR))
		p := msbmsV3Add(ringC, msbmsV3Scale(n, minorR))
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

// msbmsAddZLoft sweeps elliptical cross-sections along the Z axis.
func msbmsAddZLoft(sub *msbmsSubmesh, stations []msbmsZStation, segs int, capStart, capEnd bool) {
	if len(stations) < 2 || segs < 4 {
		return
	}
	for r := 0; r < len(stations)-1; r++ {
		a, b := stations[r], stations[r+1]
		v0 := float64(r) / float64(len(stations)-1)
		v1 := float64(r+1) / float64(len(stations)-1)
		dz := b.z - a.z
		dr := 0.5 * ((b.rx - a.rx) + (b.ry - a.ry))

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			ang0, ang1 := u0*2.0*math.Pi, u1*2.0*math.Pi

			p00 := msbmsV3(math.Cos(ang0)*a.rx, a.cy+math.Sin(ang0)*a.ry, a.z)
			p10 := msbmsV3(math.Cos(ang1)*a.rx, a.cy+math.Sin(ang1)*a.ry, a.z)
			p11 := msbmsV3(math.Cos(ang1)*b.rx, b.cy+math.Sin(ang1)*b.ry, b.z)
			p01 := msbmsV3(math.Cos(ang0)*b.rx, b.cy+math.Sin(ang0)*b.ry, b.z)

			nAt := func(ang float64) math3d.Vec3 {
				ca, sa := math.Cos(ang), math.Sin(ang)
				return msbmsV3Norm(msbmsV3(ca*dz, sa*dz, -dr))
			}
			n0, n1 := nAt(ang0), nAt(ang1)
			i00 := sub.addVertex(p00, n0, u0, v0)
			i10 := sub.addVertex(p10, n1, u1, v0)
			i11 := sub.addVertex(p11, n1, u1, v1)
			i01 := sub.addVertex(p01, n0, u0, v1)
			sub.indices = append(sub.indices, i00, i11, i10, i00, i01, i11)
		}
	}

	if capStart {
		st := stations[0]
		n := msbmsV3(0, 0, -1)
		cIdx := sub.addVertex(msbmsV3(0, st.cy, st.z), n, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(msbmsV3(math.Cos(ang0)*st.rx, st.cy+math.Sin(ang0)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(msbmsV3(math.Cos(ang1)*st.rx, st.cy+math.Sin(ang1)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v1, v0)
		}
	}
	if capEnd {
		st := stations[len(stations)-1]
		n := msbmsV3(0, 0, 1)
		cIdx := sub.addVertex(msbmsV3(0, st.cy, st.z), n, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(msbmsV3(math.Cos(ang0)*st.rx, st.cy+math.Sin(ang0)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(msbmsV3(math.Cos(ang1)*st.rx, st.cy+math.Sin(ang1)*st.ry, st.z), n, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

func msbmsGroundAssembly(mats *msbmsMaterials) {
	subs := []*msbmsSubmesh{
		mats.hull, mats.frame, mats.steel, mats.accent,
		mats.acrylic, mats.floodlight, mats.cabin,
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

type msbmsRNG struct {
	state uint64
}

func msbmsNewRNG(seed int64) *msbmsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msbmsRNG{state: s}
}

func (r *msbmsRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msbmsRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func msbmsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msbmsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func msbmsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshsubmersible-*.tmp")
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
