package meshhy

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhydplStyleFloatplane = "floatplane"
	mhydplStyleRacer      = "racer"
	mhydplStyleFlyingBoat = "flyingboat"

	mhydplDefaultStyle  = mhydplStyleFloatplane
	mhydplDefaultWidth  = 9.6
	mhydplDefaultDepth  = 7.8
	mhydplDefaultHeight = 2.9
	mhydplDefaultProp   = 0.0
	mhydplDefaultLit    = true
	mhydplDefaultSeed   = int64(1)

	mhydplMinWidth  = 1.5
	mhydplMaxWidth  = 40.0
	mhydplMinDepth  = 1.5
	mhydplMaxDepth  = 40.0
	mhydplMinHeight = 0.8
	mhydplMaxHeight = 15.0
)

var MeshhydroplaneCommand = &clikit.Command{
	Name:    "meshhydroplane",
	Summary: "Generate procedural twin-float bush seaplane, racing hydroplane boat, and amphibious flying boat GLBs (floatplane, racer, flyingboat)",
	Define:  mhydplDefine,
}

type mhydplOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Prop   float64
	Lit    bool
	Seed   int64
}

type mhydplReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Prop      float64    `json:"prop"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhydplResult struct {
	clikit.Result
	mhydplReport
}

func mhydplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		prop    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhydplDefaultStyle, "hydroplane `style`: floatplane, racer, or flyingboat")
	fs.Float64Var(&width, "width", mhydplDefaultWidth, "overall wingspan or beam `width` in meters (1.5..40.0)")
	fs.Float64Var(&depth, "depth", mhydplDefaultDepth, "overall fuselage or hull `depth` in meters (1.5..40.0)")
	fs.Float64Var(&height, "height", mhydplDefaultHeight, "overall aircraft `height` in meters (0.8..15.0)")
	fs.Float64Var(&prop, "prop", mhydplDefaultProp, "propeller blade rotation `angle` in degrees")
	fs.BoolVar(&lit, "lit", mhydplDefaultLit, "illuminate wingtip navigation lights and nose landing lamp")
	fs.Int64Var(&seed, "seed", mhydplDefaultSeed, "deterministic PRNG `seed` for panel and livery variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hydroplane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hydroplane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mhydplStyleFloatplane, mhydplStyleRacer, mhydplStyleFlyingBoat:
		default:
			return clikit.Usagef("-style must be floatplane, racer, or flyingboat, got %q", style)
		}

		if !mhydplIsFinite(width) || width < mhydplMinWidth || width > mhydplMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mhydplMinWidth, mhydplMaxWidth, width)
		}
		if !mhydplIsFinite(depth) || depth < mhydplMinDepth || depth > mhydplMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mhydplMinDepth, mhydplMaxDepth, depth)
		}
		if !mhydplIsFinite(height) || height < mhydplMinHeight || height > mhydplMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mhydplMinHeight, mhydplMaxHeight, height)
		}
		if !mhydplIsFinite(prop) {
			return clikit.Usagef("-prop must be finite, got %v", prop)
		}

		opts := mhydplOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Prop:   prop,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhydplWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhydplResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "meshhydroplane"},
			mhydplReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, prop=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Prop, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mhydplMaterials struct {
	hull     *mhydplSubmesh
	livery   *mhydplSubmesh
	aluminum *mhydplSubmesh
	gunmetal *mhydplSubmesh
	chrome   *mhydplSubmesh
	canopy   *mhydplSubmesh
	walkway  *mhydplSubmesh
	navRed   *mhydplSubmesh
	navGreen *mhydplSubmesh
	lamp     *mhydplSubmesh
}

func mhydplBuild(opts mhydplOptions) (*scenemodel.Built, mhydplReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhydplDefaultStyle
	}
	switch style {
	case mhydplStyleFloatplane, mhydplStyleRacer, mhydplStyleFlyingBoat:
	default:
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: unsupported style %q", opts.Style)
	}
	if !mhydplIsFinite(opts.Width) || opts.Width < mhydplMinWidth || opts.Width > mhydplMaxWidth {
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: width out of range: %v", opts.Width)
	}
	if !mhydplIsFinite(opts.Depth) || opts.Depth < mhydplMinDepth || opts.Depth > mhydplMaxDepth {
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: depth out of range: %v", opts.Depth)
	}
	if !mhydplIsFinite(opts.Height) || opts.Height < mhydplMinHeight || opts.Height > mhydplMaxHeight {
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: height out of range: %v", opts.Height)
	}
	if !mhydplIsFinite(opts.Prop) {
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: prop angle must be finite: %v", opts.Prop)
	}

	mats := &mhydplMaterials{
		hull:     &mhydplSubmesh{},
		livery:   &mhydplSubmesh{},
		aluminum: &mhydplSubmesh{},
		gunmetal: &mhydplSubmesh{},
		chrome:   &mhydplSubmesh{},
		canopy:   &mhydplSubmesh{},
		walkway:  &mhydplSubmesh{},
		navRed:   &mhydplSubmesh{},
		navGreen: &mhydplSubmesh{},
		lamp:     &mhydplSubmesh{},
	}
	rng := mhydplNewRNG(opts.Seed)

	switch style {
	case mhydplStyleFloatplane:
		mhydplBuildFloatplane(opts, rng, mats)
	case mhydplStyleRacer:
		mhydplBuildRacer(opts, rng, mats)
	case mhydplStyleFlyingBoat:
		mhydplBuildFlyingBoat(opts, rng, mats)
	}

	mhydplGroundAssembly(mats)

	matDefs := mhydplMaterialDefs(style, opts.Lit, mats)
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
	node := scene3d.NewNode("hydroplane")
	if err := root.AddChild(node); err != nil {
		return nil, mhydplReport{}, fmt.Errorf("gen mesh hydroplane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hydroplane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hydroplane",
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

	rep := mhydplReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Prop:      opts.Prop,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhydplCleanVec3(bMin),
		BoundsMax: mhydplCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhydplWriteGLB(outPath string, opts mhydplOptions) (mhydplReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhydplReport{}, errors.New("gen mesh hydroplane: output path is required")
	}
	built, rep, err := mhydplBuild(opts)
	if err != nil {
		return mhydplReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhydplReport{}, fmt.Errorf("gen mesh hydroplane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhydplReport{}, fmt.Errorf("gen mesh hydroplane: mkdir: %w", err)
	}
	if err := mhydplWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhydplReport{}, fmt.Errorf("gen mesh hydroplane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mhydplMatDef struct {
	sub *mhydplSubmesh
	mat scenemodel.Material
}

func mhydplMaterialDefs(style string, lit bool, mats *mhydplMaterials) []mhydplMatDef {
	// Default: classic bush floatplane cream/ochre hull with crimson livery.
	hullColor := math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.66, W: 1.0}
	liveryColor := math3d.Vec4{X: 0.76, Y: 0.14, Z: 0.12, W: 1.0}
	hullRough := float32(0.26)
	hullMetal := float32(0.24)

	switch style {
	case mhydplStyleRacer:
		// 1930s Schneider-Trophy scarlet red hull with vintage gold-cream racing stripe.
		hullColor = math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.09, W: 1.0}
		liveryColor = math3d.Vec4{X: 0.94, Y: 0.78, Z: 0.34, W: 1.0}
		hullRough = 0.20
		hullMetal = 0.28
	case mhydplStyleFlyingBoat:
		// Vintage maritime navy-cream hull with aviation orange-red accent stripe.
		hullColor = math3d.Vec4{X: 0.16, Y: 0.27, Z: 0.42, W: 1.0}
		liveryColor = math3d.Vec4{X: 0.92, Y: 0.36, Z: 0.10, W: 1.0}
		hullRough = 0.28
		hullMetal = 0.22
	}

	navRedColor := math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.06, W: 1.0}
	navRedEmissive := math3d.Vec3{}
	navGreenColor := math3d.Vec4{X: 0.06, Y: 0.38, Z: 0.14, W: 1.0}
	navGreenEmissive := math3d.Vec3{}
	lampColor := math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.62, W: 1.0}
	lampEmissive := math3d.Vec3{}

	if lit {
		navRedColor = math3d.Vec4{X: 1.0, Y: 0.14, Z: 0.10, W: 1.0}
		navRedEmissive = math3d.Vec3{X: 2.8, Y: 0.22, Z: 0.12}
		navGreenColor = math3d.Vec4{X: 0.14, Y: 0.98, Z: 0.32, W: 1.0}
		navGreenEmissive = math3d.Vec3{X: 0.20, Y: 2.6, Z: 0.55}
		lampColor = math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.78, W: 1.0}
		lampEmissive = math3d.Vec3{X: 3.0, Y: 2.6, Z: 1.8}
	}

	return []mhydplMatDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:               "hydroplane_hull",
				BaseColor:          hullColor,
				Roughness:          hullRough,
				Metallic:           hullMetal,
				Clearcoat:          0.65,
				ClearcoatRoughness: 0.16,
			},
		},
		{
			sub: mats.livery,
			mat: scenemodel.Material{
				Name:               "hydroplane_livery",
				BaseColor:          liveryColor,
				Roughness:          0.24,
				Metallic:           0.22,
				Clearcoat:          0.60,
				ClearcoatRoughness: 0.18,
			},
		},
		{
			sub: mats.aluminum,
			mat: scenemodel.Material{
				Name:      "hydroplane_aluminum",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.gunmetal,
			mat: scenemodel.Material{
				Name:      "hydroplane_gunmetal",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "hydroplane_chrome",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.95, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.96,
			},
		},
		{
			sub: mats.canopy,
			mat: scenemodel.Material{
				Name:               "hydroplane_canopy",
				BaseColor:          math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.26, W: 1.0},
				Roughness:          0.08,
				Metallic:           0.20,
				Clearcoat:          0.94,
				ClearcoatRoughness: 0.05,
			},
		},
		{
			sub: mats.walkway,
			mat: scenemodel.Material{
				Name:      "hydroplane_walkway",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.navRed,
			mat: scenemodel.Material{
				Name:      "hydroplane_nav_red",
				BaseColor: navRedColor,
				Emissive:  navRedEmissive,
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.navGreen,
			mat: scenemodel.Material{
				Name:      "hydroplane_nav_green",
				BaseColor: navGreenColor,
				Emissive:  navGreenEmissive,
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.lamp,
			mat: scenemodel.Material{
				Name:      "hydroplane_lamp",
				BaseColor: lampColor,
				Emissive:  lampEmissive,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
	}
}

// ============================================================================
// Style 1: Floatplane (Classic Bush High-Wing Twin-Float Seaplane)
// ============================================================================

func mhydplBuildFloatplane(opts mhydplOptions, rng *mhydplRNG, mats *mhydplMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	stripeJitter := 1.0 + (rng.Float64()-0.5)*0.12
	strutAngleMod := (rng.Float64() - 0.5) * 0.03

	// 1. Twin stepped aluminum pontoon floats resting at y = 0.
	floatTrack := w * 0.155
	floatLen := d * 0.64
	floatW := math.Max(0.28, w*0.055)
	floatH := h * 0.21
	floatZMid := d * 0.05

	for _, side := range []float64{-1, 1} {
		fx := side * floatTrack
		mhydplAddSteppedFloat(mats, fx, 0.0, floatZMid, floatW, floatH, floatLen, true)
		// Water rudder blade at stern of each float.
		rudZ := floatZMid - floatLen*0.52
		mhydplAddBox(mats.aluminum, mhydplV3(fx, floatH*0.26, rudZ), mhydplV3(floatW*0.08, floatH*0.42, floatLen*0.06))
		mhydplAddBox(mats.gunmetal, mhydplV3(fx, floatH*0.50, rudZ+floatLen*0.025), mhydplV3(floatW*0.16, floatH*0.10, floatLen*0.03))
	}

	// Horizontal spreader bars & diagonal cross-bracing between floats.
	spreaderY := floatH * 0.90
	frontSpreadZ := floatZMid + floatLen*0.22
	rearSpreadZ := floatZMid - floatLen*0.18
	mhydplAddStrut(mats.aluminum, mhydplV3(-floatTrack, spreaderY, frontSpreadZ), mhydplV3(floatTrack, spreaderY, frontSpreadZ), floatW*0.14, floatH*0.16)
	mhydplAddStrut(mats.aluminum, mhydplV3(-floatTrack, spreaderY, rearSpreadZ), mhydplV3(floatTrack, spreaderY, rearSpreadZ), floatW*0.14, floatH*0.16)
	// Cross wires between spreader bars.
	mhydplAddCylinderBetween(mats.chrome, mhydplV3(-floatTrack*0.92, spreaderY, frontSpreadZ), mhydplV3(floatTrack*0.92, spreaderY, rearSpreadZ), floatW*0.022, floatW*0.022, 8)
	mhydplAddCylinderBetween(mats.chrome, mhydplV3(floatTrack*0.92, spreaderY, frontSpreadZ), mhydplV3(-floatTrack*0.92, spreaderY, rearSpreadZ), floatW*0.022, floatW*0.022, 8)

	// 2. Main tapered bush fuselage elevated on V-struts.
	fuseBaseY := h * 0.36
	fuseTopY := h * 0.72
	fuseMidY := 0.5 * (fuseBaseY + fuseTopY)
	fuseR := math.Min(w*0.072, h*0.19)
	fuseZFront := d * 0.40
	fuseZBack := -d * 0.46

	fuseStations := []mhydplLoftStation{
		{z: fuseZBack, cy: fuseMidY + h*0.03, rx: fuseR * 0.10, ryTop: fuseR * 0.16, ryBot: fuseR * 0.12},
		{z: -d * 0.34, cy: fuseMidY + h*0.01, rx: fuseR * 0.38, ryTop: fuseR * 0.46, ryBot: fuseR * 0.40},
		{z: -d * 0.14, cy: fuseMidY, rx: fuseR * 0.78, ryTop: fuseR * 0.86, ryBot: fuseR * 0.78},
		{z: d * 0.04, cy: fuseMidY, rx: fuseR * 1.00, ryTop: fuseR * 1.04, ryBot: fuseR * 0.96},
		{z: d * 0.22, cy: fuseMidY - h*0.01, rx: fuseR * 0.96, ryTop: fuseR * 0.96, ryBot: fuseR * 0.92},
		{z: d * 0.34, cy: fuseMidY - h*0.02, rx: fuseR * 0.82, ryTop: fuseR * 0.80, ryBot: fuseR * 0.80},
		{z: fuseZFront, cy: fuseMidY - h*0.02, rx: fuseR * 0.72, ryTop: fuseR * 0.72, ryBot: fuseR * 0.72},
	}
	mhydplAddLoftZ(mats.hull, 0, fuseStations, 18)

	// Fuselage side livery stripes.
	stripeH := fuseR * 0.26 * stripeJitter
	for _, side := range []float64{-1, 1} {
		mhydplAddBox(mats.livery, mhydplV3(side*(fuseR*0.95), fuseMidY-fuseR*0.12, d*0.07), mhydplV3(fuseR*0.12, stripeH, d*0.42))
		mhydplAddStrut(mats.livery,
			mhydplV3(side*(fuseR*0.86), fuseMidY-fuseR*0.12, -d*0.12),
			mhydplV3(side*(fuseR*0.24), fuseMidY+h*0.01, -d*0.38),
			fuseR*0.10, stripeH*0.72)
	}

	// Diagonal aluminum V-struts connecting floats to lower fuselage.
	strutW := math.Max(0.05, floatW*0.16)
	strutD := strutW * 1.6
	for _, side := range []float64{-1, 1} {
		fx := side * floatTrack
		bx := side * fuseR * 0.72
		mhydplAddStrut(mats.aluminum, mhydplV3(fx, spreaderY, frontSpreadZ), mhydplV3(bx, fuseBaseY+h*0.03, d*0.20+strutAngleMod*d), strutW, strutD)
		mhydplAddStrut(mats.aluminum, mhydplV3(fx, spreaderY, rearSpreadZ), mhydplV3(bx, fuseBaseY+h*0.03, -d*0.06), strutW, strutD)
		// Diagonal brace from rear float to front fuselage attach.
		mhydplAddStrut(mats.aluminum, mhydplV3(fx, spreaderY, rearSpreadZ), mhydplV3(bx, fuseBaseY+h*0.04, d*0.16), strutW*0.75, strutD*0.75)
		// Boarding step on float strut.
		mhydplAddBox(mats.walkway, mhydplV3(side*(floatTrack*0.75), fuseBaseY-h*0.06, d*0.02), mhydplV3(floatW*0.36, 0.04, 0.26))
	}

	// 3. Glazed bush cockpit windshield, side windows & frame mullions.
	canopyY := fuseMidY + fuseR*0.44
	mhydplAddBox(mats.canopy, mhydplV3(0, canopyY, d*0.15), mhydplV3(fuseR*1.64, fuseR*0.64, d*0.17))
	// Sloped front windshield pane.
	mhydplAddOrientedBox(mats.canopy,
		mhydplV3(0, canopyY+fuseR*0.02, d*0.255),
		mhydplV3(1, 0, 0),
		mhydplV3(0, 0.80, 0.60),
		mhydplV3(0, -0.60, 0.80),
		mhydplV3(fuseR*1.52, fuseR*0.64, fuseR*0.16))
	// Center windshield mullion and side cabin frames.
	mhydplAddStrut(mats.gunmetal, mhydplV3(0, canopyY-fuseR*0.24, d*0.29), mhydplV3(0, canopyY+fuseR*0.32, d*0.22), 0.05, 0.05)
	for _, side := range []float64{-1, 1} {
		mhydplAddBox(mats.canopy, mhydplV3(side*(fuseR*0.92), canopyY-fuseR*0.08, -d*0.02), mhydplV3(fuseR*0.16, fuseR*0.44, d*0.14))
		mhydplAddBox(mats.gunmetal, mhydplV3(side*(fuseR*0.94), canopyY-fuseR*0.08, d*0.06), mhydplV3(0.05, fuseR*0.52, 0.05))
	}

	// 4. Radial engine cowling, cylinders, exhaust stubs & 3-blade propeller.
	cowlR := fuseR * 0.78
	cowlZBack := fuseZFront - d*0.01
	cowlZFront := fuseZFront + d*0.09
	cowlY := fuseMidY - h*0.02
	mhydplAddRadialEngine(mats, mhydplV3(0, cowlY, cowlZBack), cowlZFront-cowlZBack, cowlR, opts.Prop, 3, true)

	// Nose / cowling chin landing lamp.
	lampCenter := mhydplV3(0, cowlY-cowlR*0.86, cowlZFront-0.02)
	mhydplAddCylinderBetween(mats.gunmetal, mhydplV3(0, cowlY-cowlR*0.86, cowlZBack+0.04), lampCenter, cowlR*0.18, cowlR*0.20, 12)
	mhydplAddSphere(mats.lamp, mhydplV3(0, cowlY-cowlR*0.86, cowlZFront+0.01), cowlR*0.17, cowlR*0.17, cowlR*0.10, 12, 8)

	// 5. High-mounted airfoil wing with lift struts, walkway root pads & wingtip nav lights.
	wingY := fuseTopY + h*0.02
	wingZ := d * 0.12
	halfSpan := w * 0.50
	rootChord := d * 0.21
	tipChord := rootChord * 0.74
	rootThick := h * 0.075
	tipThick := rootThick * 0.58

	// Center wing carry-through box over cabin roof.
	mhydplAddBox(mats.hull, mhydplV3(0, wingY, wingZ), mhydplV3(fuseR*1.85, rootThick*0.95, rootChord*0.98))
	mhydplAddBox(mats.livery, mhydplV3(0, wingY+rootThick*0.49, wingZ-rootChord*0.18), mhydplV3(w*0.94, 0.022, rootChord*0.18*stripeJitter))

	for _, side := range []float64{-1, 1} {
		rootC := mhydplV3(side*fuseR*0.75, wingY, wingZ)
		span := halfSpan - fuseR*0.75
		mhydplAddAirfoilWing(mats.hull, rootC, span, rootChord, tipChord, rootThick, tipThick, -d*0.02, h*0.035, side)
		// Livery wingtip band.
		tipX := side * (halfSpan - span*0.08)
		mhydplAddBox(mats.livery, mhydplV3(tipX, wingY+h*0.032, wingZ-d*0.018), mhydplV3(span*0.14, tipThick*0.92, tipChord*0.92))
		// Diagonal wing lift strut from lower fuselage to mid-wing.
		mhydplAddStrut(mats.aluminum,
			mhydplV3(side*fuseR*0.78, fuseBaseY+h*0.04, wingZ+rootChord*0.06),
			mhydplV3(side*(halfSpan*0.56), wingY+h*0.012, wingZ+rootChord*0.04),
			strutW*0.85, strutD*1.15)
		// Secondary jury strut.
		mhydplAddStrut(mats.aluminum,
			mhydplV3(side*fuseR*0.78, fuseBaseY+h*0.04, wingZ-rootChord*0.20),
			mhydplV3(side*(halfSpan*0.56), wingY+h*0.012, wingZ-rootChord*0.12),
			strutW*0.65, strutD*0.90)
		// Anti-slip walkway pad on wing root.
		mhydplAddBox(mats.walkway, mhydplV3(side*(fuseR*1.18), wingY+rootThick*0.52, wingZ-rootChord*0.05), mhydplV3(span*0.10, 0.025, rootChord*0.56))
		// Wingtip navigation light (port = red, starboard = green).
		navSub := mats.navGreen
		if side < 0 {
			navSub = mats.navRed
		}
		navPos := mhydplV3(side*(halfSpan+0.04), wingY+h*0.035, wingZ+tipChord*0.16)
		mhydplAddBox(mats.chrome, mhydplV3(side*(halfSpan-0.02), wingY+h*0.035, wingZ+tipChord*0.16), mhydplV3(0.10, tipThick*0.55, tipChord*0.24))
		mhydplAddSphere(navSub, navPos, 0.075, 0.065, 0.11, 10, 8)
	}

	// 6. Tail empennage: horizontal stabilizer + tall swept vertical fin.
	tailZ := -d * 0.40
	tailY := fuseMidY + h*0.05
	stabHalf := w * 0.18
	stabChord := d * 0.11
	stabThick := h * 0.035
	for _, side := range []float64{-1, 1} {
		mhydplAddAirfoilWing(mats.hull, mhydplV3(side*fuseR*0.16, tailY, tailZ), stabHalf, stabChord, stabChord*0.65, stabThick, stabThick*0.65, -d*0.03, 0, side)
		mhydplAddBox(mats.livery, mhydplV3(side*(stabHalf*0.82), tailY, tailZ-d*0.025), mhydplV3(stabHalf*0.24, stabThick*0.85, stabChord*0.60))
		// Tailplane support strut.
		mhydplAddStrut(mats.aluminum, mhydplV3(side*fuseR*0.22, tailY-h*0.07, tailZ+stabChord*0.1), mhydplV3(side*stabHalf*0.55, tailY-stabThick*0.3, tailZ), strutW*0.5, strutW*0.8)
	}
	// Swept vertical tailfin & rudder.
	finH := h * 0.30
	finChord := d * 0.15
	mhydplAddVerticalFin(mats.hull, mhydplV3(0, tailY, tailZ+d*0.02), finH, finChord, finChord*0.52, fuseR*0.16, -d*0.055)
	mhydplAddVerticalFin(mats.livery, mhydplV3(0, tailY+finH*0.62, tailZ-d*0.025), finH*0.28, finChord*0.64, finChord*0.52, fuseR*0.18, -d*0.018)
}

// ============================================================================
// Style 2: Racer (1930s Schneider-Trophy / Unlimited 3-Point Racing Hydroplane)
// ============================================================================

func mhydplBuildRacer(opts mhydplOptions, rng *mhydplRNG, mats *mhydplMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	stripeMod := 1.0 + (rng.Float64()-0.5)*0.10
	pipeRake := 0.24 + rng.Float64()*0.08

	// 1. Low-slung sculpted central racing hull resting on y = 0.
	hullW := w * 0.30
	hullH := h * 0.34
	hullStations := []mhydplLoftStation{
		{z: -d * 0.48, cy: hullH * 0.56, rx: hullW * 0.38, ryTop: hullH * 0.36, ryBot: hullH * 0.42, keelV: 0.22},
		{z: -d * 0.28, cy: hullH * 0.54, rx: hullW * 0.48, ryTop: hullH * 0.44, ryBot: hullH * 0.46, keelV: 0.32},
		{z: -d * 0.04, cy: hullH * 0.52, rx: hullW * 0.54, ryTop: hullH * 0.52, ryBot: hullH * 0.48, keelV: 0.38},
		{z: d * 0.20, cy: hullH * 0.50, rx: hullW * 0.46, ryTop: hullH * 0.48, ryBot: hullH * 0.46, keelV: 0.45},
		{z: d * 0.38, cy: hullH * 0.46, rx: hullW * 0.28, ryTop: hullH * 0.34, ryBot: hullH * 0.34, keelV: 0.50},
		{z: d * 0.48, cy: hullH * 0.44, rx: hullW * 0.08, ryTop: hullH * 0.14, ryBot: hullH * 0.14, keelV: 0.35},
	}
	mhydplAddLoftZ(mats.hull, 0, hullStations, 18)

	// Brushed aluminum planing keel plate along hull bottom.
	mhydplAddBox(mats.aluminum, mhydplV3(0, hullH*0.05, -d*0.04), mhydplV3(hullW*0.62, hullH*0.09, d*0.72))

	// Bold longitudinal racing livery stripes along center deck & flanks.
	mhydplAddBox(mats.livery, mhydplV3(0, hullH*1.02, d*0.14), mhydplV3(hullW*0.26*stripeMod, hullH*0.08, d*0.56))
	for _, side := range []float64{-1, 1} {
		mhydplAddBox(mats.livery, mhydplV3(side*hullW*0.51, hullH*0.62, -d*0.06), mhydplV3(hullW*0.07, hullH*0.18, d*0.58))
	}

	// 2. Twin forward outrigger sponsons (3-point hydroplane stance) resting on y = 0.
	sponsonX := w * 0.36
	sponsonW := w * 0.22
	sponsonH := h * 0.25
	sponsonLen := d * 0.42
	sponsonZMid := d * 0.14

	for _, side := range []float64{-1, 1} {
		sx := side * sponsonX
		sponsonStations := []mhydplLoftStation{
			{z: sponsonZMid - sponsonLen*0.50, cy: sponsonH * 0.48, rx: sponsonW * 0.44, ryTop: sponsonH * 0.34, ryBot: sponsonH * 0.46, keelV: 0.18},
			{z: sponsonZMid - sponsonLen*0.15, cy: sponsonH * 0.50, rx: sponsonW * 0.50, ryTop: sponsonH * 0.46, ryBot: sponsonH * 0.50, keelV: 0.26},
			{z: sponsonZMid + sponsonLen*0.22, cy: sponsonH * 0.52, rx: sponsonW * 0.42, ryTop: sponsonH * 0.42, ryBot: sponsonH * 0.40, keelV: 0.34},
			{z: sponsonZMid + sponsonLen*0.50, cy: sponsonH * 0.56, rx: sponsonW * 0.10, ryTop: sponsonH * 0.16, ryBot: sponsonH * 0.14, keelV: 0.25},
		}
		mhydplAddLoftZ(mats.hull, sx, sponsonStations, 14)

		// Aluminum planing chine under each sponson.
		mhydplAddBox(mats.aluminum, mhydplV3(sx, sponsonH*0.05, sponsonZMid-sponsonLen*0.06), mhydplV3(sponsonW*0.78, sponsonH*0.09, sponsonLen*0.72))
		// Livery racing flash on sponson deck.
		mhydplAddBox(mats.livery, mhydplV3(sx, sponsonH*0.92, sponsonZMid), mhydplV3(sponsonW*0.34, sponsonH*0.08, sponsonLen*0.66))
		// Anti-slip walkway strip on inner sponson shoulder.
		mhydplAddBox(mats.walkway, mhydplV3(sx-side*sponsonW*0.32, sponsonH*0.86, sponsonZMid-sponsonLen*0.05), mhydplV3(sponsonW*0.18, 0.03, sponsonLen*0.48))

		// Brushed aluminum airfoil cross-deck / winglet connecting sponson to main hull.
		deckSpan := sponsonX - sponsonW*0.38 - hullW*0.44
		if deckSpan > 0.05 {
			mhydplAddAirfoilWing(mats.aluminum, mhydplV3(side*hullW*0.44, hullH*0.58, sponsonZMid+sponsonLen*0.04),
				deckSpan, sponsonLen*0.48, sponsonLen*0.40, sponsonH*0.24, sponsonH*0.20, -d*0.02, 0, side)
		}
		// Forward & aft tubular aluminum tie-struts.
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.42, hullH*0.72, sponsonZMid+sponsonLen*0.26), mhydplV3(sx-side*sponsonW*0.25, sponsonH*0.72, sponsonZMid+sponsonLen*0.24), 0.06, 0.12)
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.44, hullH*0.68, sponsonZMid-sponsonLen*0.30), mhydplV3(sx-side*sponsonW*0.25, sponsonH*0.68, sponsonZMid-sponsonLen*0.32), 0.06, 0.12)

		// Sponson tip navigation lights (port = red, starboard = green).
		navSub := mats.navGreen
		if side < 0 {
			navSub = mats.navRed
		}
		tipX := sx + side*(sponsonW*0.50)
		mhydplAddBox(mats.chrome, mhydplV3(tipX-side*0.04, sponsonH*0.64, sponsonZMid+sponsonLen*0.20), mhydplV3(0.09, 0.09, 0.16))
		mhydplAddSphere(navSub, mhydplV3(tipX+side*0.03, sponsonH*0.64, sponsonZMid+sponsonLen*0.22), 0.07, 0.06, 0.10, 10, 8)
	}

	// 3. Sculpted V12 engine cowling, twin banks of 6 chrome exhaust stacks & nose propeller.
	cowlY := hullH * 0.98
	cowlZ := d * 0.16
	mhydplAddBox(mats.gunmetal, mhydplV3(0, cowlY+h*0.07, cowlZ), mhydplV3(hullW*0.54, h*0.18, d*0.36))
	// Rounded cowl fairing top.
	mhydplAddCylinderBetween(mats.hull, mhydplV3(0, cowlY+h*0.14, cowlZ-d*0.17), mhydplV3(0, cowlY+h*0.11, cowlZ+d*0.20), hullW*0.26, hullW*0.18, 16)
	// Supercharger intake scoop on top of engine hood.
	mhydplAddBox(mats.chrome, mhydplV3(0, cowlY+h*0.22, cowlZ+d*0.04), mhydplV3(hullW*0.22, h*0.07, d*0.14))
	mhydplAddBox(mats.gunmetal, mhydplV3(0, cowlY+h*0.22, cowlZ+d*0.112), mhydplV3(hullW*0.18, h*0.05, 0.03))

	// Twin banks of 6 angled chrome V12 exhaust stacks.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			t := float64(i) / 5.0
			ez := (cowlZ + d*0.13) - t*d*0.26
			base := mhydplV3(side*(hullW*0.25), cowlY+h*0.10, ez)
			tip := mhydplV3(side*(hullW*0.42), cowlY+h*0.15, ez-d*0.055*pipeRake)
			mhydplAddCylinderBetween(mats.chrome, base, tip, hullW*0.026, hullW*0.022, 10)
		}
	}

	// Forward nose spinner & 3-blade racing propeller driven by -prop.
	propHub := mhydplV3(0, hullH*0.58, d*0.47)
	mhydplAddPropeller(mats, propHub, d*0.10, math.Min(h*0.34, w*0.12), 3, opts.Prop)

	// Bow landing / racing spotlight lamp.
	mhydplAddCylinderBetween(mats.gunmetal, mhydplV3(0, hullH*0.92, d*0.34), mhydplV3(0, hullH*0.90, d*0.42), 0.08, 0.09, 12)
	mhydplAddSphere(mats.lamp, mhydplV3(0, hullH*0.90, d*0.43), 0.08, 0.08, 0.05, 12, 8)

	// 4. Sculpted cockpit & teardrop tinted canopy aft of engine bay.
	cockpitZ := -d * 0.14
	cockpitY := hullH * 0.98
	mhydplAddBox(mats.walkway, mhydplV3(0, cockpitY+0.02, cockpitZ), mhydplV3(hullW*0.66, 0.05, d*0.24))
	mhydplAddSphere(mats.canopy, mhydplV3(0, cockpitY+h*0.11, cockpitZ+d*0.01), hullW*0.28, h*0.18, d*0.16, 16, 10)
	// Canopy roll-hoop arch frame.
	mhydplAddStrut(mats.gunmetal, mhydplV3(-hullW*0.24, cockpitY, cockpitZ+d*0.04), mhydplV3(0, cockpitY+h*0.26, cockpitZ), 0.045, 0.045)
	mhydplAddStrut(mats.gunmetal, mhydplV3(hullW*0.24, cockpitY, cockpitZ+d*0.04), mhydplV3(0, cockpitY+h*0.26, cockpitZ), 0.045, 0.045)
	// Streamlined headrest fairing tapering into the vertical tailfin.
	mhydplAddCylinderBetween(mats.hull, mhydplV3(0, cockpitY+h*0.12, cockpitZ-d*0.08), mhydplV3(0, cockpitY+h*0.06, -d*0.40), hullW*0.18, hullW*0.08, 12)

	// 5. Towering swept vertical tailfin & elevated horizontal racing wing.
	finBaseY := hullH * 0.90
	finH := h * 0.64
	finChord := d * 0.28
	mhydplAddVerticalFin(mats.hull, mhydplV3(0, finBaseY, -d*0.28), finH, finChord, finChord*0.44, hullW*0.14, -d*0.14)
	mhydplAddVerticalFin(mats.livery, mhydplV3(0, finBaseY+finH*0.58, -d*0.36), finH*0.30, finChord*0.64, finChord*0.46, hullW*0.16, -d*0.04)

	// High-mounted horizontal hydro-stabilizer wing across twin rear endplates.
	wingY := finBaseY + finH*0.52
	wingZ := -d * 0.41
	stabHalf := w * 0.24
	for _, side := range []float64{-1, 1} {
		mhydplAddAirfoilWing(mats.aluminum, mhydplV3(side*hullW*0.06, wingY, wingZ), stabHalf-hullW*0.06, d*0.11, d*0.09, h*0.035, h*0.03, -d*0.015, 0, side)
		// Endplate fin at stabilizer tips.
		mhydplAddBox(mats.livery, mhydplV3(side*stabHalf, wingY, wingZ-d*0.01), mhydplV3(0.045, h*0.16, d*0.13))
		// Support strut from rear hull to stabilizer.
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.34, hullH*0.86, -d*0.38), mhydplV3(side*stabHalf*0.72, wingY-0.02, wingZ), 0.05, 0.09)
	}
}

// ============================================================================
// Style 3: Flying Boat (Vintage Amphibious Boat-Hulled Twin-Engine Seaplane)
// ============================================================================

func mhydplBuildFlyingBoat(opts mhydplOptions, rng *mhydplRNG, mats *mhydplMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	stripeMod := 1.0 + (rng.Float64()-0.5)*0.12

	// 1. Stepped amphibious boat-hull fuselage resting directly on y = 0.
	hullW := math.Min(w*0.18, h*0.56)
	hullH := h * 0.44
	// Two-stage loft: fore-hull down to hydrodynamic step, then upswept aft-hull.
	foreStations := []mhydplLoftStation{
		{z: -d * 0.02, cy: hullH * 0.52, rx: hullW * 0.50, ryTop: hullH * 0.50, ryBot: hullH * 0.52, keelV: 0.34},
		{z: d * 0.14, cy: hullH * 0.52, rx: hullW * 0.52, ryTop: hullH * 0.50, ryBot: hullH * 0.52, keelV: 0.40},
		{z: d * 0.30, cy: hullH * 0.54, rx: hullW * 0.44, ryTop: hullH * 0.46, ryBot: hullH * 0.46, keelV: 0.48},
		{z: d * 0.42, cy: hullH * 0.58, rx: hullW * 0.28, ryTop: hullH * 0.36, ryBot: hullH * 0.34, keelV: 0.52},
		{z: d * 0.48, cy: hullH * 0.62, rx: hullW * 0.10, ryTop: hullH * 0.18, ryBot: hullH * 0.16, keelV: 0.40},
	}
	mhydplAddLoftZ(mats.hull, 0, foreStations, 18)

	aftStations := []mhydplLoftStation{
		{z: -d * 0.48, cy: hullH * 0.88, rx: hullW * 0.10, ryTop: hullH * 0.16, ryBot: hullH * 0.14, keelV: 0.15},
		{z: -d * 0.34, cy: hullH * 0.74, rx: hullW * 0.26, ryTop: hullH * 0.32, ryBot: hullH * 0.28, keelV: 0.24},
		{z: -d * 0.18, cy: hullH * 0.64, rx: hullW * 0.40, ryTop: hullH * 0.42, ryBot: hullH * 0.38, keelV: 0.30},
		{z: -d * 0.02, cy: hullH * 0.58, rx: hullW * 0.49, ryTop: hullH * 0.44, ryBot: hullH * 0.42, keelV: 0.32},
	}
	mhydplAddLoftZ(mats.hull, 0, aftStations, 18)

	// Brushed aluminum stepped planing hull keel & spray rails.
	mhydplAddBox(mats.aluminum, mhydplV3(0, hullH*0.05, d*0.14), mhydplV3(hullW*0.64, hullH*0.10, d*0.38))
	// Longitudinal livery waterline band on both hull flanks.
	for _, side := range []float64{-1, 1} {
		mhydplAddBox(mats.livery, mhydplV3(side*hullW*0.50, hullH*0.56, d*0.12), mhydplV3(hullW*0.08, hullH*0.14*stripeMod, d*0.44))
		mhydplAddStrut(mats.livery,
			mhydplV3(side*hullW*0.46, hullH*0.56, -d*0.06),
			mhydplV3(side*hullW*0.14, hullH*0.84, -d*0.42),
			hullW*0.07, hullH*0.11)
	}
	// Anti-slip foredeck walkway pad.
	mhydplAddBox(mats.walkway, mhydplV3(0, hullH*0.99, d*0.30), mhydplV3(hullW*0.42, 0.03, d*0.16))

	// 2. Glazed flight-deck cockpit & forward observation bow turret.
	cockpitY := hullH * 1.04
	mhydplAddBox(mats.canopy, mhydplV3(0, cockpitY+h*0.04, d*0.18), mhydplV3(hullW*0.82, h*0.13, d*0.14))
	mhydplAddOrientedBox(mats.canopy,
		mhydplV3(0, cockpitY+h*0.03, d*0.26),
		mhydplV3(1, 0, 0),
		mhydplV3(0, 0.78, 0.62),
		mhydplV3(0, -0.62, 0.78),
		mhydplV3(hullW*0.76, h*0.13, 0.14))
	mhydplAddStrut(mats.gunmetal, mhydplV3(0, cockpitY-0.02, d*0.30), mhydplV3(0, cockpitY+h*0.11, d*0.23), 0.05, 0.05)

	// Bow observation turret dome with gunmetal framing ring.
	turretPos := mhydplV3(0, hullH*0.80, d*0.44)
	mhydplAddSphere(mats.canopy, turretPos, hullW*0.24, hullH*0.22, hullW*0.26, 14, 10)
	mhydplAddCylinderBetween(mats.gunmetal, mhydplV3(0, hullH*0.80, d*0.39), mhydplV3(0, hullH*0.80, d*0.42), hullW*0.26, hullW*0.25, 14)

	// Nose landing lamp below the bow turret.
	mhydplAddCylinderBetween(mats.gunmetal, mhydplV3(0, hullH*0.54, d*0.42), mhydplV3(0, hullH*0.54, d*0.48), 0.08, 0.09, 12)
	mhydplAddSphere(mats.lamp, mhydplV3(0, hullH*0.54, d*0.49), 0.08, 0.08, 0.05, 12, 8)

	// 3. Parasol high wing on central cabane pylon & diagonal aluminum struts.
	wingY := h * 0.70
	wingZ := d * 0.06
	halfSpan := w * 0.50
	rootChord := d * 0.22
	tipChord := rootChord * 0.68
	rootThick := h * 0.078
	tipThick := rootThick * 0.55

	// Central cabane pylon fairing between boat hull and parasol wing.
	mhydplAddBox(mats.hull, mhydplV3(0, 0.5*(hullH+wingY), wingZ-d*0.01), mhydplV3(hullW*0.44, wingY-hullH+0.06, rootChord*0.76))
	mhydplAddBox(mats.hull, mhydplV3(0, wingY, wingZ), mhydplV3(hullW*1.15, rootThick*0.95, rootChord))
	mhydplAddBox(mats.livery, mhydplV3(0, wingY+rootThick*0.50, wingZ-rootChord*0.18), mhydplV3(w*0.94, 0.024, rootChord*0.16*stripeMod))

	strutW := math.Max(0.055, w*0.008)
	for _, side := range []float64{-1, 1} {
		span := halfSpan - hullW*0.50
		mhydplAddAirfoilWing(mats.hull, mhydplV3(side*hullW*0.50, wingY, wingZ), span, rootChord, tipChord, rootThick, tipThick, -d*0.025, h*0.03, side)
		// Wingtip livery accent band.
		mhydplAddBox(mats.livery, mhydplV3(side*(halfSpan-span*0.08), wingY+h*0.028, wingZ-d*0.022), mhydplV3(span*0.14, tipThick*0.92, tipChord*0.90))
		// Parasol wing bracing struts from upper hull shoulder to wing.
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.46, hullH*0.92, wingZ+rootChord*0.20), mhydplV3(side*(halfSpan*0.44), wingY+h*0.01, wingZ+rootChord*0.12), strutW, strutW*1.6)
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.46, hullH*0.92, wingZ-rootChord*0.20), mhydplV3(side*(halfSpan*0.44), wingY+h*0.01, wingZ-rootChord*0.16), strutW, strutW*1.6)
		// Wingtip navigation lights (port = red, starboard = green).
		navSub := mats.navGreen
		if side < 0 {
			navSub = mats.navRed
		}
		mhydplAddBox(mats.chrome, mhydplV3(side*(halfSpan-0.02), wingY+h*0.03, wingZ+tipChord*0.15), mhydplV3(0.10, tipThick*0.55, tipChord*0.24))
		mhydplAddSphere(navSub, mhydplV3(side*(halfSpan+0.04), wingY+h*0.03, wingZ+tipChord*0.15), 0.075, 0.065, 0.11, 10, 8)
	}

	// 4. Twin wing-mounted radial engines & counter-rotating 3-blade propellers.
	engX := w * 0.21
	engR := math.Min(w*0.048, h*0.13)
	engLen := d * 0.13
	for _, side := range []float64{-1, 1} {
		ex := side * engX
		ey := wingY + h*0.015
		ezBack := wingZ + rootChord*0.18
		// Engine nacelle pod blended into wing leading edge.
		mhydplAddCylinderBetween(mats.aluminum, mhydplV3(ex, ey, wingZ-rootChord*0.26), mhydplV3(ex, ey, ezBack), engR*0.62, engR*0.96, 14)
		// Radial engine cowling + counter-rotating propeller.
		mhydplAddRadialEngine(mats, mhydplV3(ex, ey, ezBack), engLen, engR, side*opts.Prop, 3, false)
	}

	// 5. Under-wing stabilizing tip floats suspended on vertical & diagonal struts.
	tipFloatX := w * 0.37
	tipFloatY := h * 0.18
	tipFloatW := math.Max(0.22, w*0.038)
	tipFloatH := h * 0.12
	tipFloatLen := d * 0.22
	for _, side := range []float64{-1, 1} {
		fx := side * tipFloatX
		mhydplAddSteppedFloat(mats, fx, tipFloatY, wingZ+d*0.02, tipFloatW, tipFloatH, tipFloatLen, false)
		// Vertical N-struts from tip float to underside of outer wing.
		wingAttachY := wingY + h*0.022
		mhydplAddStrut(mats.aluminum, mhydplV3(fx, tipFloatY+tipFloatH*0.86, wingZ+tipFloatLen*0.20), mhydplV3(fx, wingAttachY, wingZ+rootChord*0.12), strutW*0.85, strutW*1.3)
		mhydplAddStrut(mats.aluminum, mhydplV3(fx, tipFloatY+tipFloatH*0.86, wingZ-tipFloatLen*0.16), mhydplV3(fx, wingAttachY, wingZ-rootChord*0.14), strutW*0.85, strutW*1.3)
		mhydplAddStrut(mats.aluminum, mhydplV3(fx-side*tipFloatW*0.2, tipFloatY+tipFloatH*0.82, wingZ), mhydplV3(fx-side*w*0.06, wingAttachY, wingZ), strutW*0.7, strutW*1.0)
	}

	// 6. Cruciform tail empennage raised above water spray.
	tailZ := -d * 0.42
	tailBaseY := hullH * 0.90
	finH := h * 0.52
	finChord := d * 0.17
	mhydplAddVerticalFin(mats.hull, mhydplV3(0, tailBaseY, tailZ+d*0.02), finH, finChord, finChord*0.50, hullW*0.18, -d*0.06)
	mhydplAddVerticalFin(mats.livery, mhydplV3(0, tailBaseY+finH*0.64, tailZ-d*0.025), finH*0.26, finChord*0.60, finChord*0.50, hullW*0.20, -d*0.015)

	stabY := tailBaseY + finH*0.44
	stabHalf := w * 0.19
	stabChord := d * 0.11
	stabThick := h * 0.036
	for _, side := range []float64{-1, 1} {
		mhydplAddAirfoilWing(mats.hull, mhydplV3(side*hullW*0.08, stabY, tailZ-d*0.01), stabHalf, stabChord, stabChord*0.62, stabThick, stabThick*0.60, -d*0.025, 0, side)
		mhydplAddBox(mats.livery, mhydplV3(side*stabHalf*0.82, stabY, tailZ-d*0.03), mhydplV3(stabHalf*0.22, stabThick*0.88, stabChord*0.58))
		mhydplAddStrut(mats.aluminum, mhydplV3(side*hullW*0.18, tailBaseY+finH*0.06, tailZ), mhydplV3(side*stabHalf*0.52, stabY-0.02, tailZ-d*0.01), strutW*0.65, strutW*1.0)
	}
}

// ============================================================================
// Reusable Aircraft & Marine Sub-Assemblies
// ============================================================================

// mhydplAddSteppedFloat builds a brushed-aluminum stepped pontoon float with V-bottom chine,
// anti-slip walkway deck, livery flank stripe, and chrome bow bumper.
func mhydplAddSteppedFloat(mats *mhydplMaterials, cx, baseY, cz, width, height, length float64, withLivery bool) {
	rx := width * 0.5
	// Fore section (bow to mid-step).
	fore := []mhydplLoftStation{
		{z: cz - length*0.02, cy: baseY + height*0.52, rx: rx, ryTop: height * 0.48, ryBot: height * 0.52, keelV: 0.42},
		{z: cz + length*0.22, cy: baseY + height*0.52, rx: rx * 0.96, ryTop: height * 0.48, ryBot: height * 0.52, keelV: 0.46},
		{z: cz + length*0.40, cy: baseY + height*0.56, rx: rx * 0.64, ryTop: height * 0.38, ryBot: height * 0.42, keelV: 0.52},
		{z: cz + length*0.50, cy: baseY + height*0.62, rx: rx * 0.14, ryTop: height * 0.16, ryBot: height * 0.16, keelV: 0.40},
	}
	mhydplAddLoftZ(mats.aluminum, cx, fore, 14)

	// Aft section (stepped slightly upward for hydrodynamic lift).
	aft := []mhydplLoftStation{
		{z: cz - length*0.50, cy: baseY + height*0.72, rx: rx * 0.22, ryTop: height * 0.22, ryBot: height * 0.20, keelV: 0.25},
		{z: cz - length*0.28, cy: baseY + height*0.62, rx: rx * 0.72, ryTop: height * 0.36, ryBot: height * 0.38, keelV: 0.32},
		{z: cz - length*0.02, cy: baseY + height*0.58, rx: rx * 0.96, ryTop: height * 0.42, ryBot: height * 0.44, keelV: 0.38},
	}
	mhydplAddLoftZ(mats.aluminum, cx, aft, 14)

	// Matte black anti-slip walkway strip along float deck.
	mhydplAddBox(mats.walkway, mhydplV3(cx, baseY+height*0.99, cz+length*0.04), mhydplV3(width*0.44, 0.024, length*0.58))
	// Chrome bow bumper tip.
	mhydplAddSphere(mats.chrome, mhydplV3(cx, baseY+height*0.62, cz+length*0.50), rx*0.18, height*0.18, length*0.025, 10, 8)
	if withLivery {
		for _, side := range []float64{-1, 1} {
			mhydplAddBox(mats.livery, mhydplV3(cx+side*rx*0.94, baseY+height*0.66, cz+length*0.06), mhydplV3(rx*0.12, height*0.16, length*0.52))
		}
	}
}

// mhydplAddRadialEngine builds a dark gunmetal NACA radial cowling, 7 cylinder heads,
// chrome exhaust stubs, and a multi-blade chrome propeller rotated by propDeg.
func mhydplAddRadialEngine(mats *mhydplMaterials, backCenter math3d.Vec3, length, radius, propDeg float64, blades int, withExhaustRing bool) {
	frontCenter := mhydplV3(float64(backCenter.X), float64(backCenter.Y), float64(backCenter.Z)+length)
	// Outer tapered cowling drum.
	mhydplAddCylinderBetween(mats.gunmetal, backCenter, frontCenter, radius*1.04, radius*0.94, 18)
	// Front cowl lip ring.
	lipFront := mhydplV3(float64(frontCenter.X), float64(frontCenter.Y), float64(frontCenter.Z)+length*0.10)
	mhydplAddCylinderBetween(mats.gunmetal, frontCenter, lipFront, radius*0.94, radius*0.76, 18)

	// 7 radial cooling cylinder heads peeking inside the cowl mouth.
	cylZ := float64(frontCenter.Z) - length*0.08
	for i := 0; i < 7; i++ {
		ang := float64(i) * 2.0 * math.Pi / 7.0
		a := mhydplV3(float64(backCenter.X)+math.Cos(ang)*radius*0.28, float64(backCenter.Y)+math.Sin(ang)*radius*0.28, cylZ)
		b := mhydplV3(float64(backCenter.X)+math.Cos(ang)*radius*0.80, float64(backCenter.Y)+math.Sin(ang)*radius*0.80, cylZ)
		mhydplAddCylinderBetween(mats.aluminum, a, b, radius*0.13, radius*0.11, 8)
	}

	if withExhaustRing {
		// Twin lower-flank chrome exhaust stubs behind the radial cowling.
		for _, side := range []float64{-1, 1} {
			a := mhydplV3(float64(backCenter.X)+side*radius*0.78, float64(backCenter.Y)-radius*0.42, float64(backCenter.Z)+length*0.18)
			b := mhydplV3(float64(backCenter.X)+side*radius*1.08, float64(backCenter.Y)-radius*0.64, float64(backCenter.Z)-length*0.42)
			mhydplAddCylinderBetween(mats.chrome, a, b, radius*0.10, radius*0.09, 10)
		}
	}

	// Propeller hub & blades mounted ahead of cowl lip.
	propRadius := radius * 2.15
	mhydplAddPropeller(mats, lipFront, length*0.42, propRadius, blades, propDeg)
}

// mhydplAddPropeller builds a gunmetal hub, polished chrome spinner cone, and N twisted chrome blades.
func mhydplAddPropeller(mats *mhydplMaterials, hubCenter math3d.Vec3, spinnerLen, bladeRadius float64, blades int, propDeg float64) {
	if blades < 2 {
		blades = 2
	}
	hubR := bladeRadius * 0.16
	spinnerBase := mhydplV3(float64(hubCenter.X), float64(hubCenter.Y), float64(hubCenter.Z)+spinnerLen*0.22)
	spinnerTip := mhydplV3(float64(hubCenter.X), float64(hubCenter.Y), float64(hubCenter.Z)+spinnerLen)

	mhydplAddCylinderBetween(mats.gunmetal, hubCenter, spinnerBase, hubR*1.05, hubR, 14)
	mhydplAddCylinderBetween(mats.chrome, spinnerBase, spinnerTip, hubR, hubR*0.08, 14)

	baseRad := propDeg * math.Pi / 180.0
	bladeZ := float64(hubCenter.Z) + spinnerLen*0.30
	bladeChord := bladeRadius * 0.17
	bladeThick := bladeRadius * 0.032

	for i := 0; i < blades; i++ {
		ang := baseRad + float64(i)*2.0*math.Pi/float64(blades)
		radDir := mhydplV3(math.Cos(ang), math.Sin(ang), 0)
		tanDir := mhydplV3(-math.Sin(ang), math.Cos(ang), 0)
		// Slight aerodynamic pitch twist (~18 deg) around radial axis.
		pitch := 0.31
		chordDir := mhydplV3Norm(mhydplV3Add(mhydplV3Scale(tanDir, math.Cos(pitch)), mhydplV3(0, 0, math.Sin(pitch))))
		thickDir := mhydplV3Norm(mhydplV3Cross(radDir, chordDir))

		// Blade root shank + main airfoil paddle + yellow/livery safety tip.
		midDist := hubR*0.75 + (bladeRadius-hubR*0.75)*0.48
		bladeLen := bladeRadius - hubR*0.75
		midPos := mhydplV3(
			float64(hubCenter.X)+float64(radDir.X)*midDist,
			float64(hubCenter.Y)+float64(radDir.Y)*midDist,
			bladeZ,
		)
		mhydplAddOrientedBox(mats.chrome, midPos, radDir, chordDir, thickDir, mhydplV3(bladeLen*0.86, bladeChord, bladeThick))

		tipDist := hubR*0.75 + bladeLen*0.92
		tipPos := mhydplV3(
			float64(hubCenter.X)+float64(radDir.X)*tipDist,
			float64(hubCenter.Y)+float64(radDir.Y)*tipDist,
			bladeZ,
		)
		mhydplAddOrientedBox(mats.livery, tipPos, radDir, chordDir, thickDir, mhydplV3(bladeLen*0.16, bladeChord*0.72, bladeThick*0.80))
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mhydplSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhydplSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	nn := mhydplV3Norm(n)
	if mhydplV3Len(nn) < 1e-6 {
		nn = math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, nn)
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhydplSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mhydplSubmesh) addTri(p0, p1, p2, n math3d.Vec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

type mhydplLoftStation struct {
	z     float64
	cy    float64
	rx    float64
	ryTop float64
	ryBot float64
	keelV float64 // 0 = elliptical bottom, 0.5 = pronounced V-bottom chine
}

// mhydplAddLoftZ sweeps a closed marine/aviation cross-section along the Z axis,
// capping both ends cleanly with outward normals.
func mhydplAddLoftZ(sub *mhydplSubmesh, cx float64, stations []mhydplLoftStation, segs int) {
	if len(stations) < 2 || segs < 6 {
		return
	}

	ringPt := func(st mhydplLoftStation, ang float64) math3d.Vec3 {
		ca := math.Cos(ang)
		sa := math.Sin(ang)
		px := cx + ca*st.rx
		var py float64
		if sa >= 0 {
			py = st.cy + sa*st.ryTop
		} else {
			// Blend between rounded belly and V-keel chine below waterline.
			vShape := -(1.0 - math.Abs(ca))
			ellip := sa
			py = st.cy + ((1.0-st.keelV)*ellip+st.keelV*vShape)*st.ryBot
		}
		return mhydplV3(px, py, st.z)
	}

	for r := 0; r < len(stations)-1; r++ {
		a, b := stations[r], stations[r+1]
		v0 := float64(r) / float64(len(stations)-1)
		v1 := float64(r+1) / float64(len(stations)-1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			ang0 := u0 * 2.0 * math.Pi
			ang1 := u1 * 2.0 * math.Pi

			p00 := ringPt(a, ang0)
			p10 := ringPt(a, ang1)
			p11 := ringPt(b, ang1)
			p01 := ringPt(b, ang0)

			// Compute outward face normal from quad edges.
			e1 := mhydplV3Sub(p10, p00)
			e2 := mhydplV3Sub(p01, p00)
			n := mhydplV3Cross(e1, e2)
			// Verify normal points outward from section centerline.
			mid := mhydplV3Scale(mhydplV3Add(mhydplV3Add(p00, p10), mhydplV3Add(p11, p01)), 0.25)
			outRef := mhydplV3(float64(mid.X)-cx, float64(mid.Y)-0.5*(a.cy+b.cy), 0)
			if mhydplV3Dot(n, outRef) < 0 {
				n = mhydplV3Scale(n, -1)
				n = mhydplV3Norm(n)
				i00 := sub.addVertex(p00, n, u0, v0)
				i10 := sub.addVertex(p10, n, u1, v0)
				i11 := sub.addVertex(p11, n, u1, v1)
				i01 := sub.addVertex(p01, n, u0, v1)
				sub.indices = append(sub.indices, i00, i01, i11, i00, i11, i10)
			} else {
				n = mhydplV3Norm(n)
				i00 := sub.addVertex(p00, n, u0, v0)
				i10 := sub.addVertex(p10, n, u1, v0)
				i11 := sub.addVertex(p11, n, u1, v1)
				i01 := sub.addVertex(p01, n, u0, v1)
				sub.indices = append(sub.indices, i00, i10, i11, i00, i11, i01)
			}
		}
	}

	// Cap first station (normal pointing away from interior along Z).
	first := stations[0]
	last := stations[len(stations)-1]
	signZ := 1.0
	if last.z < first.z {
		signZ = -1.0
	}
	capFirstN := mhydplV3(0, 0, -signZ)
	cFirst := sub.addVertex(mhydplV3(cx, first.cy, first.z), capFirstN, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
		ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
		v0 := sub.addVertex(ringPt(first, ang0), capFirstN, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
		v1 := sub.addVertex(ringPt(first, ang1), capFirstN, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
		if signZ > 0 {
			sub.indices = append(sub.indices, cFirst, v1, v0)
		} else {
			sub.indices = append(sub.indices, cFirst, v0, v1)
		}
	}

	// Cap last station.
	capLastN := mhydplV3(0, 0, signZ)
	cLast := sub.addVertex(mhydplV3(cx, last.cy, last.z), capLastN, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		ang0 := float64(s) * 2.0 * math.Pi / float64(segs)
		ang1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
		v0 := sub.addVertex(ringPt(last, ang0), capLastN, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
		v1 := sub.addVertex(ringPt(last, ang1), capLastN, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
		if signZ > 0 {
			sub.indices = append(sub.indices, cLast, v0, v1)
		} else {
			sub.indices = append(sub.indices, cLast, v1, v0)
		}
	}
}

// mhydplAddAirfoilWing builds a tapered, swept, cambered airfoil wing extending along +X (side=1) or -X (side=-1).
func mhydplAddAirfoilWing(sub *mhydplSubmesh, rootCenter math3d.Vec3, span, rootChord, tipChord, rootThick, tipThick, sweepZ, dihedralY, side float64) {
	if span <= 1e-5 || rootChord <= 1e-5 || rootThick <= 1e-5 {
		return
	}
	// 8-point closed airfoil profile in local (chordFrac in [-0.5..0.5], thickFrac).
	type profPt struct{ z, y float64 }
	profile := []profPt{
		{0.50, 0.00},  // leading edge
		{0.28, 0.44},  // upper front
		{-0.05, 0.50}, // upper crown
		{-0.50, 0.04}, // trailing edge upper
		{-0.50, -0.04},
		{-0.05, -0.34}, // lower belly
		{0.28, -0.32},  // lower front
	}

	tipCenter := mhydplV3(float64(rootCenter.X)+side*span, float64(rootCenter.Y)+dihedralY, float64(rootCenter.Z)+sweepZ)
	nProf := len(profile)

	ptAt := func(c math3d.Vec3, chord, thick float64, i int) math3d.Vec3 {
		pp := profile[i%nProf]
		return mhydplV3(float64(c.X), float64(c.Y)+pp.y*thick, float64(c.Z)+pp.z*chord)
	}

	for i := 0; i < nProf; i++ {
		r0 := ptAt(rootCenter, rootChord, rootThick, i)
		r1 := ptAt(rootCenter, rootChord, rootThick, i+1)
		t1 := ptAt(tipCenter, tipChord, tipThick, i+1)
		t0 := ptAt(tipCenter, tipChord, tipThick, i)

		e1 := mhydplV3Sub(t0, r0)
		e2 := mhydplV3Sub(r1, r0)
		n := mhydplV3Cross(e1, e2)
		mid := mhydplV3Scale(mhydplV3Add(mhydplV3Add(r0, r1), mhydplV3Add(t0, t1)), 0.25)
		midC := mhydplV3Scale(mhydplV3Add(rootCenter, tipCenter), 0.5)
		outRef := mhydplV3(0, float64(mid.Y-midC.Y), float64(mid.Z-midC.Z))
		if mhydplV3Dot(n, outRef) < 0 {
			n = mhydplV3Norm(mhydplV3Scale(n, -1))
			sub.addQuad(r0, r1, t1, t0, n)
		} else {
			n = mhydplV3Norm(n)
			sub.addQuad(r0, t0, t1, r1, n)
		}
	}

	// Root & tip caps.
	rootN := mhydplV3(-side, 0, 0)
	tipN := mhydplV3(side, 0, 0)
	for i := 1; i < nProf-1; i++ {
		r0 := ptAt(rootCenter, rootChord, rootThick, 0)
		r1 := ptAt(rootCenter, rootChord, rootThick, i)
		r2 := ptAt(rootCenter, rootChord, rootThick, i+1)
		if side > 0 {
			sub.addTri(r0, r1, r2, rootN)
		} else {
			sub.addTri(r0, r2, r1, rootN)
		}

		t0 := ptAt(tipCenter, tipChord, tipThick, 0)
		t1 := ptAt(tipCenter, tipChord, tipThick, i)
		t2 := ptAt(tipCenter, tipChord, tipThick, i+1)
		if side > 0 {
			sub.addTri(t0, t2, t1, tipN)
		} else {
			sub.addTri(t0, t1, t2, tipN)
		}
	}
}

// mhydplAddVerticalFin builds a swept vertical tailfin rising along +Y from baseCenter.
func mhydplAddVerticalFin(sub *mhydplSubmesh, baseCenter math3d.Vec3, height, rootChord, tipChord, thickness, sweepZ float64) {
	if height <= 1e-5 || rootChord <= 1e-5 || thickness <= 1e-5 {
		return
	}
	topCenter := mhydplV3(float64(baseCenter.X), float64(baseCenter.Y)+height, float64(baseCenter.Z)+sweepZ)
	ht := thickness * 0.5
	topHT := ht * 0.65

	bFront := float64(baseCenter.Z) + rootChord*0.5
	bBack := float64(baseCenter.Z) - rootChord*0.5
	tFront := float64(topCenter.Z) + tipChord*0.5
	tBack := float64(topCenter.Z) - tipChord*0.5
	bx := float64(baseCenter.X)
	by := float64(baseCenter.Y)
	ty := float64(topCenter.Y)

	// Starboard (+X) and port (-X) faces.
	p0 := mhydplV3(bx+ht, by, bFront)
	p1 := mhydplV3(bx+ht, by, bBack)
	p2 := mhydplV3(bx+topHT, ty, tBack)
	p3 := mhydplV3(bx+topHT, ty, tFront)
	sub.addQuad(p0, p1, p2, p3, mhydplV3(1, 0, 0))

	q0 := mhydplV3(bx-ht, by, bBack)
	q1 := mhydplV3(bx-ht, by, bFront)
	q2 := mhydplV3(bx-topHT, ty, tFront)
	q3 := mhydplV3(bx-topHT, ty, tBack)
	sub.addQuad(q0, q1, q2, q3, mhydplV3(-1, 0, 0))

	// Leading edge (+Z), trailing edge (-Z), top (+Y), and base (-Y).
	leN := mhydplV3Norm(mhydplV3(0, -(tFront - bFront), height))
	sub.addQuad(q1, p0, p3, q2, leN)
	teN := mhydplV3Norm(mhydplV3(0, (tBack - bBack), -height))
	sub.addQuad(p1, q0, q3, p2, teN)
	sub.addQuad(q2, p3, p2, q3, mhydplV3(0, 1, 0))
	sub.addQuad(p0, q1, q0, p1, mhydplV3(0, -1, 0))
}

func mhydplAddBox(sub *mhydplSubmesh, center, size math3d.Vec3) {
	mhydplAddOrientedBox(sub, center, mhydplV3(1, 0, 0), mhydplV3(0, 1, 0), mhydplV3(0, 0, 1), size)
}

func mhydplAddOrientedBox(sub *mhydplSubmesh, center, xAxis, yAxis, zAxis, size math3d.Vec3) {
	xA := mhydplV3Norm(xAxis)
	yA := mhydplV3Norm(yAxis)
	zA := mhydplV3Norm(mhydplV3Cross(xA, yA))
	if mhydplV3Len(zA) < 1e-6 {
		return
	}
	yA = mhydplV3Norm(mhydplV3Cross(zA, xA))

	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return mhydplV3Add(center, mhydplV3Add(mhydplV3Add(mhydplV3Scale(xA, sx), mhydplV3Scale(yA, sy)), mhydplV3Scale(zA, sz)))
	}
	negX := mhydplV3Scale(xA, -1)
	negY := mhydplV3Scale(yA, -1)
	negZ := mhydplV3Scale(zA, -1)

	sub.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), zA)
	sub.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), negZ)
	sub.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), xA)
	sub.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), negX)
	sub.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), yA)
	sub.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), negY)
}

func mhydplAddStrut(sub *mhydplSubmesh, a, b math3d.Vec3, width, depth float64) {
	dir := mhydplV3Sub(b, a)
	length := mhydplV3Len(dir)
	if length < 1e-6 || width <= 1e-6 || depth <= 1e-6 {
		return
	}
	yAxis := mhydplV3Norm(dir)
	ref := mhydplV3(0, 0, 1)
	if math.Abs(float64(yAxis.Z)) > 0.92 {
		ref = mhydplV3(1, 0, 0)
	}
	xAxis := mhydplV3Norm(mhydplV3Cross(yAxis, ref))
	zAxis := mhydplV3Norm(mhydplV3Cross(xAxis, yAxis))
	mid := mhydplV3Scale(mhydplV3Add(a, b), 0.5)
	mhydplAddOrientedBox(sub, mid, xAxis, yAxis, zAxis, mhydplV3(width, length, depth))
}

func mhydplAddCylinderBetween(sub *mhydplSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	if segs < 3 {
		segs = 6
	}
	dir := mhydplV3Sub(b, a)
	length := mhydplV3Len(dir)
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	yAxis := mhydplV3Norm(dir)
	ref := mhydplV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.95 {
		ref = mhydplV3(1, 0, 0)
	}
	xAxis := mhydplV3Norm(mhydplV3Cross(ref, yAxis))
	zAxis := mhydplV3Norm(mhydplV3Cross(yAxis, xAxis))

	slope := (rA - rB) / length
	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return mhydplV3Add(c, mhydplV3Add(mhydplV3Scale(xAxis, ca*r), mhydplV3Scale(zAxis, sa*r)))
	}
	ringNorm := func(ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mhydplV3Add(mhydplV3Scale(xAxis, ca), mhydplV3Scale(zAxis, sa))
		return mhydplV3Norm(mhydplV3Add(rad, mhydplV3Scale(yAxis, slope)))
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
		negY := mhydplV3Scale(yAxis, -1)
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

func mhydplAddSphere(sub *mhydplSubmesh, center math3d.Vec3, rx, ry, rz float64, segs, rings int) {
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

			d00 := mhydplV3(sr0*math.Cos(th0), y0, sr0*math.Sin(th0))
			d10 := mhydplV3(sr0*math.Cos(th1), y0, sr0*math.Sin(th1))
			d11 := mhydplV3(sr1*math.Cos(th1), y1, sr1*math.Sin(th1))
			d01 := mhydplV3(sr1*math.Cos(th0), y1, sr1*math.Sin(th0))

			nAt := func(d math3d.Vec3) math3d.Vec3 {
				return mhydplV3Norm(mhydplV3(float64(d.X)/rx, float64(d.Y)/ry, float64(d.Z)/rz))
			}
			pAt := func(d math3d.Vec3) math3d.Vec3 {
				return mhydplV3(float64(center.X)+float64(d.X)*rx, float64(center.Y)+float64(d.Y)*ry, float64(center.Z)+float64(d.Z)*rz)
			}

			i00 := sub.addVertex(pAt(d00), nAt(d00), u0, v0)
			i10 := sub.addVertex(pAt(d10), nAt(d10), u1, v0)
			i11 := sub.addVertex(pAt(d11), nAt(d11), u1, v1)
			i01 := sub.addVertex(pAt(d01), nAt(d01), u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i11, i01)
			}
		}
	}
}

func mhydplGroundAssembly(mats *mhydplMaterials) {
	subs := []*mhydplSubmesh{
		mats.hull, mats.livery, mats.aluminum, mats.gunmetal, mats.chrome,
		mats.canopy, mats.walkway, mats.navRed, mats.navGreen, mats.lamp,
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
// Vector Math, Deterministic PRNG & File Helpers
// ============================================================================

func mhydplV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mhydplV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mhydplV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mhydplV3Scale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mhydplV3Dot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mhydplV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mhydplV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mhydplV3Len(a math3d.Vec3) float64 {
	return math.Sqrt(mhydplV3Dot(a, a))
}

func mhydplV3Norm(a math3d.Vec3) math3d.Vec3 {
	l := mhydplV3Len(a)
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := 1.0 / l
	return mhydplV3(float64(a.X)*inv, float64(a.Y)*inv, float64(a.Z)*inv)
}

type mhydplRNG struct {
	state uint64
}

func mhydplNewRNG(seed int64) *mhydplRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mhydplRNG{state: s}
}

func (r *mhydplRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhydplRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func mhydplIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhydplCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mhydplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhydroplane-*.tmp")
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
