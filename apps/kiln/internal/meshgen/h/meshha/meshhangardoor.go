package meshha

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
	mhgdStyleBlast      = "blast"
	mhgdStyleIris       = "iris"
	mhgdStyleForcefield = "forcefield"

	mhgdDefaultStyle  = mhgdStyleBlast
	mhgdDefaultWidth  = 12.0
	mhgdDefaultHeight = 8.0
	mhgdDefaultDepth  = 2.2
	mhgdDefaultOpen   = 0.0
	mhgdDefaultSeed   = int64(1)

	mhgdMinWidth  = 3.0
	mhgdMaxWidth  = 48.0
	mhgdMinHeight = 2.5
	mhgdMaxHeight = 36.0
	mhgdMinDepth  = 0.6
	mhgdMaxDepth  = 10.0
)

var MeshhangardoorCommand = &clikit.Command{
	Name:    "meshhangardoor",
	Summary: "Generate procedural starship armored hangar blast gate, sliding iris bay door, and forcefield launch bay gate GLBs",
	Define:  mhgdDefine,
}

type mhgdOptions struct {
	Style   string
	Width   float64
	Height  float64
	Depth   float64
	Open    float64
	Beacons bool
	Seed    int64
}

type mhgdReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Depth       float64    `json:"depth"`
	Open        float64    `json:"open"`
	Beacons     bool       `json:"beacons"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhgdResult struct {
	clikit.Result
	mhgdReport
}

func mhgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		height  float64
		depth   float64
		open    float64
		beacons bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhgdDefaultStyle, "hangar door `style`: blast, iris, or forcefield; kiln gen mesh forcefield is the full version of forcefield")
	fs.Float64Var(&width, "width", mhgdDefaultWidth, "overall portal frame `width` in meters (3.0..48.0)")
	fs.Float64Var(&height, "height", mhgdDefaultHeight, "overall portal frame `height` in meters (2.5..36.0)")
	fs.Float64Var(&depth, "depth", mhgdDefaultDepth, "bulkhead frame `depth` in meters (0.6..10.0)")
	fs.Float64Var(&open, "open", mhgdDefaultOpen, "door opening `fraction` in [0, 1] (0 = sealed, 1 = fully open)")
	fs.BoolVar(&beacons, "beacons", true, "include warning beacons, alignment lights, and deck guidance strips")
	fs.Int64Var(&seed, "seed", mhgdDefaultSeed, "deterministic PRNG `seed` for panel and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hangardoor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hangardoor needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mhgdValidStyle(styleNorm) {
			return clikit.Usagef("-style must be blast, iris, or forcefield, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mhgdMinWidth || width > mhgdMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mhgdMinWidth, mhgdMaxWidth, width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mhgdMinHeight || height > mhgdMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mhgdMinHeight, mhgdMaxHeight, height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mhgdMinDepth || depth > mhgdMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mhgdMinDepth, mhgdMaxDepth, depth)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}

		opts := mhgdOptions{
			Style:   styleNorm,
			Width:   width,
			Height:  height,
			Depth:   depth,
			Open:    open,
			Beacons: beacons,
			Seed:    seed,
		}

		rep, err := mhgdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhgdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhangardoor"},
			mhgdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, height=%.2f, depth=%.2f, open=%.2f, beacons=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Open, rep.Beacons, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhgdValidStyle(s string) bool {
	switch s {
	case mhgdStyleBlast, mhgdStyleIris, mhgdStyleForcefield:
		return true
	default:
		return false
	}
}

func mhgdNormalizeOptions(opts mhgdOptions) (mhgdOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhgdDefaultStyle
	}
	if !mhgdValidStyle(style) {
		return mhgdOptions{}, fmt.Errorf("gen mesh hangardoor: unsupported style %q", opts.Style)
	}
	w := opts.Width
	if w == 0 {
		w = mhgdDefaultWidth
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w < mhgdMinWidth || w > mhgdMaxWidth {
		return mhgdOptions{}, fmt.Errorf("gen mesh hangardoor: width must be in [%.1f, %.1f], got %v", mhgdMinWidth, mhgdMaxWidth, w)
	}
	h := opts.Height
	if h == 0 {
		h = mhgdDefaultHeight
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < mhgdMinHeight || h > mhgdMaxHeight {
		return mhgdOptions{}, fmt.Errorf("gen mesh hangardoor: height must be in [%.1f, %.1f], got %v", mhgdMinHeight, mhgdMaxHeight, h)
	}
	d := opts.Depth
	if d == 0 {
		d = mhgdDefaultDepth
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < mhgdMinDepth || d > mhgdMaxDepth {
		return mhgdOptions{}, fmt.Errorf("gen mesh hangardoor: depth must be in [%.1f, %.1f], got %v", mhgdMinDepth, mhgdMaxDepth, d)
	}
	o := opts.Open
	if math.IsNaN(o) || math.IsInf(o, 0) || o < 0 || o > 1 {
		return mhgdOptions{}, fmt.Errorf("gen mesh hangardoor: open must be in [0, 1], got %v", o)
	}
	return mhgdOptions{
		Style:   style,
		Width:   w,
		Height:  h,
		Depth:   d,
		Open:    o,
		Beacons: opts.Beacons,
		Seed:    opts.Seed,
	}, nil
}

type mhgdBuilder struct {
	hull       *mhgdSubmesh
	doorPlate  *mhgdSubmesh
	steelRail  *mhgdSubmesh
	darkRecess *mhgdSubmesh
	hazard     *mhgdSubmesh
	amberLight *mhgdSubmesh
	greenLight *mhgdSubmesh
	forcefield *mhgdSubmesh
	rng        *mhgdRNG
}

func mhgdNewBuilder(seed int64) *mhgdBuilder {
	return &mhgdBuilder{
		hull:       &mhgdSubmesh{},
		doorPlate:  &mhgdSubmesh{},
		steelRail:  &mhgdSubmesh{},
		darkRecess: &mhgdSubmesh{},
		hazard:     &mhgdSubmesh{},
		amberLight: &mhgdSubmesh{},
		greenLight: &mhgdSubmesh{},
		forcefield: &mhgdSubmesh{},
		rng:        mhgdNewRNG(seed),
	}
}

func mhgdBuildScene(opts mhgdOptions) (*scenemodel.Built, mhgdReport, error) {
	cfg, err := mhgdNormalizeOptions(opts)
	if err != nil {
		return nil, mhgdReport{}, err
	}

	b := mhgdNewBuilder(cfg.Seed)

	switch cfg.Style {
	case mhgdStyleBlast:
		mhgdBuildBlastGate(cfg, b)
	case mhgdStyleIris:
		mhgdBuildIrisDoor(cfg, b)
	case mhgdStyleForcefield:
		mhgdBuildForcefieldGate(cfg, b)
	}

	allSubs := []*mhgdSubmesh{
		b.hull, b.doorPlate, b.steelRail, b.darkRecess,
		b.hazard, b.amberLight, b.greenLight, b.forcefield,
	}
	mhgdGroundSubmeshes(allSubs)

	matSpecs := []struct {
		sub      *mhgdSubmesh
		emissive bool
		mat      scenemodel.Material
	}{
		{
			sub: b.hull,
			mat: scenemodel.Material{
				Name:      "hangardoor_hull_armor",
				BaseColor: mhgdLinearRGBA(0.20, 0.23, 0.28, 1.0),
				Roughness: 0.44,
				Metallic:  0.78,
			},
		},
		{
			sub: b.doorPlate,
			mat: scenemodel.Material{
				Name:      "hangardoor_door_plate",
				BaseColor: mhgdLinearRGBA(0.31, 0.36, 0.43, 1.0),
				Roughness: 0.38,
				Metallic:  0.72,
			},
		},
		{
			sub: b.steelRail,
			mat: scenemodel.Material{
				Name:      "hangardoor_steel_rail",
				BaseColor: mhgdLinearRGBA(0.62, 0.66, 0.72, 1.0),
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: b.darkRecess,
			mat: scenemodel.Material{
				Name:      "hangardoor_dark_recess",
				BaseColor: mhgdLinearRGBA(0.10, 0.11, 0.14, 1.0),
				Roughness: 0.72,
				Metallic:  0.25,
			},
		},
		{
			sub: b.hazard,
			mat: scenemodel.Material{
				Name:      "hangardoor_hazard_yellow",
				BaseColor: mhgdLinearRGBA(0.92, 0.68, 0.08, 1.0),
				Roughness: 0.42,
				Metallic:  0.12,
			},
		},
		{
			sub:      b.amberLight,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "hangardoor_beacon_amber",
				BaseColor: mhgdLinearRGBA(1.0, 0.64, 0.12, 1.0),
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 3.1, Y: 1.45, Z: 0.16},
			},
		},
		{
			sub:      b.greenLight,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "hangardoor_signal_green",
				BaseColor: mhgdLinearRGBA(0.14, 0.92, 0.56, 1.0),
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.18, Y: 2.5, Z: 1.15},
			},
		},
		{
			sub:      b.forcefield,
			emissive: true,
			mat: scenemodel.Material{
				Name:        "hangardoor_forcefield",
				BaseColor:   mhgdLinearRGBA(0.16, 0.80, 1.0, 0.34),
				Roughness:   0.12,
				Metallic:    0.0,
				Emissive:    math3d.Vec3{X: 0.16, Y: 1.65, Z: 2.65},
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	hasEmissive := false
	for _, spec := range matSpecs {
		if len(spec.sub.positions) == 0 {
			continue
		}
		if spec.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: spec.sub.positions,
				Normals:   spec.sub.normals,
				UVs:       spec.sub.uvs,
				Indices:   spec.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   spec.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hangar_door")
	if err := root.AddChild(node); err != nil {
		return nil, mhgdReport{}, fmt.Errorf("gen mesh hangardoor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hangar_door": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hangar_door",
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

	rep := mhgdReport{
		Style:       cfg.Style,
		Width:       cfg.Width,
		Height:      cfg.Height,
		Depth:       cfg.Depth,
		Open:        cfg.Open,
		Beacons:     cfg.Beacons,
		HasEmissive: hasEmissive,
		Seed:        cfg.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mhgdCleanVec3(bMin),
		BoundsMax:   mhgdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhgdWriteGLB(outPath string, opts mhgdOptions) (mhgdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhgdReport{}, errors.New("gen mesh hangardoor: output path is required")
	}

	built, rep, err := mhgdBuildScene(opts)
	if err != nil {
		return mhgdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhgdReport{}, fmt.Errorf("gen mesh hangardoor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhgdReport{}, fmt.Errorf("gen mesh hangardoor: mkdir: %w", err)
	}
	if err := mhgdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhgdReport{}, fmt.Errorf("gen mesh hangardoor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Armored Bi-Parting Sliding Starship Hangar Blast Gate
// -----------------------------------------------------------------------------

func mhgdBuildBlastGate(cfg mhgdOptions, b *mhgdBuilder) {
	W := cfg.Width
	H := cfg.Height
	D := cfg.Depth

	sillH := math.Max(0.24, H*0.045)
	jambW := math.Max(0.85, W*0.145)
	headerH := math.Max(0.95, H*0.165)

	clearW := W - 2*jambW
	clearH := H - sillH - headerH
	halfW := W * 0.5
	halfClearW := clearW * 0.5

	// 1. Heavy deck threshold sill with recessed track channel and twin guide rails.
	b.hull.addBox(0, sillH*0.5, 0, W*1.04, sillH, D*1.06)
	// Front and rear sloped deck approach aprons.
	apronD := D * 0.22
	for _, zSign := range []float64{-1, 1} {
		zOuter := zSign * (D*0.53 + apronD*0.5)
		b.hull.addBox(0, sillH*0.32, zOuter, W*1.04, sillH*0.64, apronD)
		// Alternating hazard yellow/black stripes along deck threshold edges.
		mhgdAddHazardBar(b, -halfClearW*0.98, halfClearW*0.98, sillH*0.66, zSign*(D*0.53+apronD*0.35), 0.04, apronD*0.58, int(math.Max(8, clearW*1.6)))
	}
	// Recessed center floor sliding channel and twin brushed steel guide rails.
	b.darkRecess.addBox(0, sillH+0.015, 0, clearW+jambW*0.6, 0.05, D*0.30)
	for _, zOff := range []float64{-D * 0.09, D * 0.09} {
		b.steelRail.addBox(0, sillH+0.04, zOff, clearW+jambW*0.6, 0.06, 0.08)
	}

	// 2. Massive armored jamb pylons with sloped exterior buttresses.
	jambH := H - sillH
	jambMidY := sillH + jambH*0.5
	for _, xSign := range []float64{-1, 1} {
		jambX := xSign * (halfClearW + jambW*0.5)
		// Main structural pylon core.
		b.hull.addBox(jambX, jambMidY, 0, jambW, jambH, D)
		// Inner door-pocket seal channel.
		innerX := xSign * (halfClearW + 0.06)
		b.darkRecess.addBox(innerX, sillH+clearH*0.5, 0, 0.14, clearH, D*0.42)
		// Front and rear armored face pilasters.
		for _, zSign := range []float64{-1, 1} {
			b.doorPlate.addBox(jambX, jambMidY, zSign*(D*0.5+0.05), jambW*0.76, jambH*0.92, 0.10)
			// Vertical hazard warning band on lower third of jamb.
			mhgdAddHazardColumn(b, jambX, sillH+0.35, sillH+jambH*0.34, zSign*(D*0.5+0.115), jambW*0.58, 0.04, 6)
			// Rivet / bolt bosses along jamb height.
			bolts := 5
			for i := 0; i < bolts; i++ {
				by := sillH + jambH*(0.14+0.72*float64(i)/float64(bolts-1))
				b.steelRail.addBox(jambX-xSign*jambW*0.28, by, zSign*(D*0.5+0.12), 0.10, 0.10, 0.05)
				b.steelRail.addBox(jambX+xSign*jambW*0.28, by, zSign*(D*0.5+0.12), 0.10, 0.10, 0.05)
			}
		}

		// Sloped outer steel frame buttress ribs stepping outward at the base.
		buttressW := jambW * 0.58
		buttressH := jambH * 0.78
		buttressBaseX := xSign * (halfW + buttressW*0.5)
		for _, zOff := range []float64{-D * 0.30, D * 0.30} {
			mhgdAddSlopedButtress(b.hull, buttressBaseX, sillH, zOff, buttressW, buttressH, D*0.24, xSign)
			// Steel reinforcement edge spine along buttress slope.
			pBot := mhgdVec3{xSign * (halfW + buttressW*0.92), sillH + 0.10, zOff}
			pTop := mhgdVec3{xSign * (halfW + buttressW*0.14), sillH + buttressH*0.94, zOff}
			b.steelRail.addCylinder(pBot, pTop, 0.055, 0.055, 8, true, true)
		}
		// Horizontal tie webs between the front/rear buttresses.
		for _, frac := range []float64{0.25, 0.55} {
			ty := sillH + buttressH*frac
			tw := buttressW * (1.0 - frac*0.72)
			tx := xSign * (halfW + tw*0.48)
			b.darkRecess.addBox(tx, ty, 0, tw*0.86, 0.16, D*0.48)
		}
	}

	// 3. Overhead gantry header beam, track rails, and mechanical housings.
	headerY := H - headerH*0.5
	b.hull.addBox(0, headerY, 0, W*1.06, headerH, D*1.12)
	// Upper chamfered crown cap.
	b.doorPlate.addBox(0, H+headerH*0.12, 0, W*0.92, headerH*0.24, D*0.86)
	// Overhead projecting gantry I-beam track on both front and back faces.
	trackY := H - headerH*0.74
	for _, zSign := range []float64{-1, 1} {
		tz := zSign * (D*0.56 + 0.14)
		b.steelRail.addBox(0, trackY, tz, W*0.96, 0.18, 0.24)
		b.darkRecess.addBox(0, trackY+0.14, tz-zSign*0.04, W*0.94, 0.12, 0.14)
		// Overhead mechanical louver vent boxes.
		for _, xOff := range []float64{-clearW * 0.28, 0, clearW * 0.28} {
			b.darkRecess.addBox(xOff, headerY+headerH*0.10, zSign*(D*0.56+0.04), clearW*0.18, headerH*0.36, 0.10)
			for lv := -1; lv <= 1; lv++ {
				b.steelRail.addBox(xOff, headerY+headerH*0.10+float64(lv)*headerH*0.09, zSign*(D*0.56+0.08), clearW*0.16, 0.035, 0.06)
			}
		}
		// Header hazard trim bar along bottom lip of lintel.
		mhgdAddHazardBar(b, -halfClearW*0.96, halfClearW*0.96, H-headerH+0.09, zSign*(D*0.56+0.03), 0.14, 0.06, int(math.Max(10, clearW*1.8)))
	}

	// 4. Heavy bi-parting interlocking chevron door leaves.
	leafThick := D * 0.34
	leafH := clearH * 0.995
	leafBaseY := sillH + 0.02
	// Maximum travel slides each leaf into its jamb pocket while keeping a visible armored edge.
	maxSlide := halfClearW * 0.88
	slide := cfg.Open * maxSlide
	chevronDepth := math.Min(0.42, clearW*0.045)
	leafBaseW := halfClearW + jambW*0.18

	for _, side := range []float64{-1, 1} {
		// Inner meeting edge X (at open=0, innerEdgeX is 0).
		innerEdgeX := side * slide
		outerEdgeX := innerEdgeX + side*leafBaseW
		leafMidX := (innerEdgeX + outerEdgeX) * 0.5
		leafCenterY := leafBaseY + leafH*0.5

		// Main armored leaf body (recessed slightly from chevron seam).
		bodyInnerX := innerEdgeX + side*chevronDepth*0.5
		bodyW := math.Abs(outerEdgeX - bodyInnerX)
		bodyMidX := (bodyInnerX + outerEdgeX) * 0.5
		b.doorPlate.addBox(bodyMidX, leafCenterY, 0, bodyW, leafH, leafThick)

		// Interlocking chevron teeth along the meeting edge.
		teeth := 3
		toothH := leafH / float64(teeth)
		for ti := 0; ti < teeth; ti++ {
			y0 := leafBaseY + float64(ti)*toothH
			y1 := y0 + toothH
			yMid := (y0 + y1) * 0.5
			if side < 0 {
				// Left leaf projects interlocking chevron tongues into +X.
				pts := [][2]float64{
					{bodyInnerX, y0 + toothH*0.08},
					{innerEdgeX + chevronDepth*0.65, yMid},
					{bodyInnerX, y1 - toothH*0.08},
					{bodyInnerX - 0.12, y1 - toothH*0.08},
					{bodyInnerX - 0.12, y0 + toothH*0.08},
				}
				b.doorPlate.addConvexPrismZ(pts, -leafThick*0.48, leafThick*0.48)
				// Brushed steel interlock edge strip on chevron tip.
				b.steelRail.addBox(innerEdgeX+chevronDepth*0.22, yMid, 0, chevronDepth*0.45, toothH*0.24, leafThick*0.62)
			} else {
				// Right leaf projects complementary upper/lower lugs around left's tongues.
				lugH := toothH * 0.34
				b.doorPlate.addBox(innerEdgeX+chevronDepth*0.15, y0+lugH*0.5, 0, chevronDepth*0.9, lugH, leafThick*0.92)
				b.doorPlate.addBox(innerEdgeX+chevronDepth*0.15, y1-lugH*0.5, 0, chevronDepth*0.9, lugH, leafThick*0.92)
				b.darkRecess.addBox(innerEdgeX+chevronDepth*0.35, yMid, 0, chevronDepth*0.5, toothH*0.36, leafThick*0.80)
			}
		}

		// Multi-layered armor ribs, recessed coffers, and diagonal braces on both front & back faces.
		for _, zSign := range []float64{-1, 1} {
			faceZ := zSign * (leafThick * 0.5)
			// Top & bottom heavy armor rail beams on leaf.
			b.hull.addBox(bodyMidX, leafBaseY+leafH*0.08, faceZ+zSign*0.06, bodyW*0.90, leafH*0.12, 0.12)
			b.hull.addBox(bodyMidX, leafBaseY+leafH*0.92, faceZ+zSign*0.06, bodyW*0.90, leafH*0.12, 0.12)
			// Recessed dark armor coffer panel in middle of leaf.
			b.darkRecess.addBox(bodyMidX, leafCenterY, faceZ+zSign*0.025, bodyW*0.74, leafH*0.58, 0.05)
			// Raised inner armor sub-plate with seed-driven subtle seam variation.
			subScale := 0.56 + b.rng.rangeFloat(-0.03, 0.03)
			b.doorPlate.addBox(bodyMidX, leafCenterY, faceZ+zSign*0.065, bodyW*subScale, leafH*0.40, 0.08)
			// Diagonal chevron structural rib bars across the leaf face.
			pA := mhgdVec3{bodyInnerX + side*bodyW*0.12, leafBaseY + leafH*0.24, faceZ + zSign*0.10}
			pB := mhgdVec3{bodyInnerX + side*bodyW*0.78, leafBaseY + leafH*0.50, faceZ + zSign*0.10}
			pC := mhgdVec3{bodyInnerX + side*bodyW*0.12, leafBaseY + leafH*0.76, faceZ + zSign*0.10}
			b.hull.addBeam(pA, pB, 0.14, 0.10)
			b.hull.addBeam(pB, pC, 0.14, 0.10)
			// Hazard stripe band across lower armor rail of each leaf.
			hx0 := math.Min(bodyInnerX+side*0.20, outerEdgeX-side*0.30)
			hx1 := math.Max(bodyInnerX+side*0.20, outerEdgeX-side*0.30)
			mhgdAddHazardBar(b, hx0, hx1, leafBaseY+leafH*0.18, faceZ+zSign*0.08, leafH*0.065, 0.04, 6)
			// Overhead gantry carriage trolley gripping top of leaf.
			trolleyX := leafMidX - side*bodyW*0.18
			b.steelRail.addBox(trolleyX, trackY, zSign*(D*0.56+0.14), 0.55, 0.30, 0.36)
			b.hull.addBox(trolleyX, (trackY+leafBaseY+leafH)*0.5, zSign*(D*0.36), 0.34, math.Max(0.25, trackY-(leafBaseY+leafH)+0.25), D*0.42)
		}

		// 5. Twin upper and lower hydraulic piston rams per side.
		for _, yFrac := range []float64{0.28, 0.72} {
			ramY := leafBaseY + leafH*yFrac
			for _, zSign := range []float64{-1, 1} {
				ramZ := zSign * (leafThick*0.5 + 0.18)
				jambAnchorX := side * (halfClearW + jambW*0.42)
				leafAnchorX := bodyInnerX + side*bodyW*0.34
				// Cylinder barrel anchored to jamb.
				barrelEndX := jambAnchorX + (leafAnchorX-jambAnchorX)*0.46
				b.darkRecess.addCylinder(
					mhgdVec3{jambAnchorX, ramY, ramZ},
					mhgdVec3{barrelEndX, ramY, ramZ},
					0.13, 0.13, 12, true, true,
				)
				// Yellow hazard collar around hydraulic cylinder.
				collarMidX := jambAnchorX + (barrelEndX-jambAnchorX)*0.82
				b.hazard.addCylinder(
					mhgdVec3{collarMidX - side*0.08, ramY, ramZ},
					mhgdVec3{collarMidX + side*0.08, ramY, ramZ},
					0.145, 0.145, 12, true, true,
				)
				// Brushed steel piston rod extending into leaf mounting bracket.
				b.steelRail.addCylinder(
					mhgdVec3{barrelEndX, ramY, ramZ},
					mhgdVec3{leafAnchorX, ramY, ramZ},
					0.068, 0.068, 10, true, true,
				)
				// Mounting clevis brackets on jamb and door leaf.
				b.hull.addBox(jambAnchorX, ramY, ramZ, 0.24, 0.32, 0.28)
				b.hull.addBox(leafAnchorX, ramY, ramZ, 0.22, 0.30, 0.24)
			}
		}
	}

	// 6. Warning beacons, jamb status bars, and deck approach strips.
	if cfg.Beacons {
		beaconPositions := []mhgdVec3{
			{-halfClearW - jambW*0.5, H + headerH*0.24, D * 0.36},
			{halfClearW + jambW*0.5, H + headerH*0.24, D * 0.36},
			{-halfClearW - jambW*0.5, H + headerH*0.24, -D * 0.36},
			{halfClearW + jambW*0.5, H + headerH*0.24, -D * 0.36},
			{0, H + headerH*0.24, D * 0.38},
			{0, H + headerH*0.24, -D * 0.38},
		}
		for _, bp := range beaconPositions {
			mhgdAddWarningBeacon(b, bp, 0.16, 0.26)
		}
		// Inner jamb status strips (green when mostly open, amber when closed/moving).
		statusSub := b.amberLight
		if cfg.Open >= 0.75 {
			statusSub = b.greenLight
		}
		for _, xSign := range []float64{-1, 1} {
			for _, zSign := range []float64{-1, 1} {
				sx := xSign * (halfClearW + jambW*0.18)
				sz := zSign * (D*0.5 + 0.12)
				statusSub.addBox(sx, sillH+clearH*0.62, sz, 0.10, clearH*0.36, 0.04)
			}
		}
		// Deck approach lane guidance lights.
		for _, xSign := range []float64{-1, 1} {
			for _, zSign := range []float64{-1, 1} {
				b.greenLight.addBox(xSign*halfClearW*0.72, sillH*0.68, zSign*(D*0.53+apronD*0.78), clearW*0.16, 0.04, 0.12)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Giant Circular Armored Orbital Bay Iris Door
// -----------------------------------------------------------------------------

func mhgdBuildIrisDoor(cfg mhgdOptions, b *mhgdBuilder) {
	W := cfg.Width
	H := cfg.Height
	D := cfg.Depth

	// Determine circular bay aperture centered at (0, centerY, 0).
	minSpan := math.Min(W, H)
	outerR := minSpan * 0.49
	innerR := minSpan * 0.35
	centerY := outerR + math.Max(0.18, H*0.03)
	if H > W {
		centerY = H * 0.5
	}

	// 1. Grounded armored plinth deck base supporting the circular bulkhead.
	plinthH := math.Max(0.32, centerY-innerR*0.92)
	b.hull.addBox(0, plinthH*0.5, 0, W*0.96, plinthH, D*1.12)
	// Side wing stabilizer bulkheads tying the circular ring to the full frame width.
	if W > outerR*2.02 {
		wingW := (W - outerR*1.82) * 0.5
		wingH := outerR * 1.45
		for _, xSign := range []float64{-1, 1} {
			wx := xSign * (outerR*0.91 + wingW*0.5)
			b.hull.addBox(wx, plinthH+wingH*0.5, 0, wingW, wingH, D*0.86)
			b.doorPlate.addBox(wx, plinthH+wingH*0.5, D*0.45, wingW*0.74, wingH*0.80, 0.10)
			b.doorPlate.addBox(wx, plinthH+wingH*0.5, -D*0.45, wingW*0.74, wingH*0.80, 0.10)
		}
	}
	// Deck threshold hazard stripes on front and rear plinth aprons.
	for _, zSign := range []float64{-1, 1} {
		mhgdAddHazardBar(b, -innerR*0.95, innerR*0.95, plinthH+0.02, zSign*(D*0.50), 0.04, D*0.16, 10)
	}

	// 2. Hexagonal / octagonal heavy armored outer bulkhead ring (8 flat-faceted segments).
	octSegs := 8
	b.hull.addRingZ(0, centerY, 0, innerR*1.04, outerR, D*0.96, octSegs, math.Pi/8.0)
	// Front and rear beveled collar plates around the circular bay opening.
	for _, zSign := range []float64{-1, 1} {
		b.doorPlate.addRingZ(0, centerY, zSign*(D*0.48), innerR*1.06, outerR*0.94, 0.14, octSegs, math.Pi/8.0)
	}
	// Smooth machined steel inner circular track ring and recessed rubber pressure gasket.
	b.steelRail.addRingZ(0, centerY, 0, innerR*0.97, innerR*1.07, D*0.76, 32, 0)
	b.darkRecess.addRingZ(0, centerY, 0, innerR*0.95, innerR*1.02, D*0.42, 32, 0)

	// 3. Overlapping armored iris shutter blades (8 radial petals).
	blades := 8
	bladeThick := math.Min(0.16, D*0.09)
	// Retraction distance and pivot rotation driven by cfg.Open.
	retractR := cfg.Open * innerR * 0.92
	twistAngle := cfg.Open * 0.62

	for i := 0; i < blades; i++ {
		baseAng := float64(i)*2.0*math.Pi/float64(blades) + twistAngle
		// Alternate Z layer so overlapping blades never z-fight.
		zLayer := float64((i%2)*2-1) * (bladeThick * 0.58)
		rInner := retractR
		rOuter := innerR*1.02 + retractR*0.12
		if rOuter > outerR*0.92 {
			rOuter = outerR * 0.92
		}
		if rOuter <= rInner+0.12 {
			continue
		}

		// Build each curved/tapered wedge petal as an extruded convex quad/pentagon in XY.
		halfSpan := math.Pi/float64(blades) + 0.14*(1.0-cfg.Open*0.5)
		aLeft := baseAng - halfSpan
		aRight := baseAng + halfSpan
		rMid := (rInner + rOuter) * 0.55

		p0 := [2]float64{rInner * math.Cos(baseAng-0.18), centerY + rInner*math.Sin(baseAng-0.18)}
		p1 := [2]float64{rMid * math.Cos(aLeft), centerY + rMid*math.Sin(aLeft)}
		p2 := [2]float64{rOuter * math.Cos(baseAng-halfSpan*0.62), centerY + rOuter*math.Sin(baseAng-halfSpan*0.62)}
		p3 := [2]float64{rOuter * math.Cos(baseAng+halfSpan*0.62), centerY + rOuter*math.Sin(baseAng+halfSpan*0.62)}
		p4 := [2]float64{rMid * math.Cos(aRight), centerY + rMid*math.Sin(aRight)}
		p5 := [2]float64{rInner * math.Cos(baseAng+0.18), centerY + rInner*math.Sin(baseAng+0.18)}

		var pts [][2]float64
		if rInner < 0.06 {
			// When fully closed, meet cleanly at center hub.
			pts = [][2]float64{
				{0, centerY},
				p1, p2, p3, p4,
			}
		} else {
			pts = [][2]float64{p0, p1, p2, p3, p4, p5}
		}
		b.doorPlate.addConvexPrismZ(pts, zLayer-bladeThick*0.5, zLayer+bladeThick*0.5)

		// Raised radial armored spine rib and pivot pin on each shutter blade.
		radialDir := mhgdVec3{math.Cos(baseAng), math.Sin(baseAng), 0}
		spineStart := mhgdVec3{radialDir.x * (rInner + 0.18), centerY + radialDir.y*(rInner+0.18), zLayer}
		spineEnd := mhgdVec3{radialDir.x * (rOuter - 0.14), centerY + radialDir.y*(rOuter-0.14), zLayer}
		if spineEnd.sub(spineStart).len() > 0.15 {
			for _, zSign := range []float64{-1, 1} {
				off := mhgdVec3{0, 0, zSign * (bladeThick*0.5 + 0.035)}
				b.hull.addBeam(spineStart.add(off), spineEnd.add(off), 0.14, 0.07)
			}
		}
		// Pivot hub cylinder near outer rim of blade.
		pivotR := innerR * 0.98
		px := pivotR * math.Cos(baseAng)
		py := centerY + pivotR*math.Sin(baseAng)
		b.steelRail.addCylinder(
			mhgdVec3{px, py, -D * 0.28},
			mhgdVec3{px, py, D * 0.28},
			0.11, 0.11, 10, true, true,
		)
		// Hazard warning accent strip near inner tip of each blade.
		tipR := rInner + (rOuter-rInner)*0.22
		tx := tipR * math.Cos(baseAng)
		ty := centerY + tipR*math.Sin(baseAng)
		ux := radialDir
		uy := mhgdVec3{-radialDir.y, radialDir.x, 0}
		uz := mhgdVec3{0, 0, 1}
		for _, zSign := range []float64{-1, 1} {
			b.hazard.addOrientedBox(mhgdVec3{tx, ty, zLayer + zSign*(bladeThick*0.5+0.02)}, ux, uy, uz, 0.18, 0.42, 0.035)
		}
	}

	// Central hexagonal locking hub cap when sealed (open < 0.06).
	if cfg.Open < 0.06 {
		hubR := innerR * 0.18
		b.hull.addCylinder(
			mhgdVec3{0, centerY, -bladeThick * 1.4},
			mhgdVec3{0, centerY, bladeThick * 1.4},
			hubR, hubR, 6, true, true,
		)
		b.steelRail.addCylinder(
			mhgdVec3{0, centerY, -bladeThick * 1.55},
			mhgdVec3{0, centerY, bladeThick * 1.55},
			hubR*0.58, hubR*0.58, 6, true, true,
		)
	}

	// 4. Perimeter locking actuators distributed around the octagonal bulkhead ring.
	for i := 0; i < octSegs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(octSegs)
		dir := mhgdVec3{math.Cos(ang), math.Sin(ang), 0}
		tan := mhgdVec3{-dir.y, dir.x, 0}
		uz := mhgdVec3{0, 0, 1}

		podR := (innerR + outerR) * 0.52
		podCenter := mhgdVec3{dir.x * podR, centerY + dir.y*podR, 0}
		// Skip bottom center actuator if it overlaps the floor plinth.
		if podCenter.y-0.35 < plinthH*0.6 {
			continue
		}
		for _, zSign := range []float64{-1, 1} {
			cz := zSign * (D*0.50 + 0.10)
			// Actuator housing block.
			b.darkRecess.addOrientedBox(mhgdVec3{podCenter.x, podCenter.y, cz}, dir, tan, uz, (outerR-innerR)*0.68, 0.42, 0.24)
			// Brushed steel locking piston extending radially inward toward shutter track.
			pOut := mhgdVec3{dir.x * (outerR * 0.92), centerY + dir.y*(outerR*0.92), cz}
			pIn := mhgdVec3{dir.x * (innerR * 1.01), centerY + dir.y*(innerR*1.01), cz}
			b.steelRail.addCylinder(pOut, pIn, 0.065, 0.065, 10, true, true)
			// Clamping collar.
			b.hull.addOrientedBox(mhgdVec3{dir.x * (outerR * 0.84), centerY + dir.y*(outerR*0.84), cz}, dir, tan, uz, 0.22, 0.52, 0.30)
		}
	}

	// 5. Perimeter docking alignment lights and top crown beacons.
	if cfg.Beacons {
		for i := 0; i < octSegs; i++ {
			ang := float64(i)*2.0*math.Pi/float64(octSegs) + math.Pi/8.0
			dir := mhgdVec3{math.Cos(ang), math.Sin(ang), 0}
			tan := mhgdVec3{-dir.y, dir.x, 0}
			uz := mhgdVec3{0, 0, 1}
			lightR := innerR * 1.14
			lx := dir.x * lightR
			ly := centerY + dir.y*lightR
			if ly < plinthH+0.15 {
				continue
			}
			lightSub := b.amberLight
			if i%2 == 0 {
				lightSub = b.greenLight
			}
			for _, zSign := range []float64{-1, 1} {
				lightSub.addOrientedBox(mhgdVec3{lx, ly, zSign * (D*0.55 + 0.03)}, dir, tan, uz, 0.12, 0.56, 0.06)
			}
		}
		// Top crown warning beacons.
		topY := centerY + outerR + 0.06
		for _, xOff := range []float64{-outerR * 0.28, outerR * 0.28} {
			mhgdAddWarningBeacon(b, mhgdVec3{xOff, topY, 0}, 0.16, 0.26)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Open Launch-Bay Hangar Portal Frame with Plasma Forcefield Barrier
// -----------------------------------------------------------------------------

func mhgdBuildForcefieldGate(cfg mhgdOptions, b *mhgdBuilder) {
	W := cfg.Width
	H := cfg.Height
	D := cfg.Depth

	sillH := math.Max(0.22, H*0.04)
	pylonW := math.Max(1.0, W*0.15)
	headerH := math.Max(0.90, H*0.15)

	clearW := W - 2*pylonW
	clearH := H - sillH - headerH
	halfW := W * 0.5
	halfClearW := clearW * 0.5

	// 1. Armored launch-bay deck sill with flush emitter trough and beveled approach ramps.
	b.hull.addBox(0, sillH*0.5, 0, W*1.04, sillH, D*1.10)
	b.darkRecess.addBox(0, sillH+0.01, 0, clearW, 0.04, D*0.24)
	// Lower plasma containment emitter strip recessed into deck sill.
	b.steelRail.addBox(0, sillH+0.025, 0, clearW*0.98, 0.04, 0.14)
	b.forcefield.addBox(0, sillH+0.05, 0, clearW*0.96, 0.03, 0.08)

	// 2. Thick armored jamb pylons with exterior power conduits and capacitor banks.
	pylonH := H - sillH
	pylonMidY := sillH + pylonH*0.5
	for _, xSign := range []float64{-1, 1} {
		px := xSign * (halfClearW + pylonW*0.5)
		b.hull.addBox(px, pylonMidY, 0, pylonW, pylonH, D)
		// Chamfered outer structural buttress fin.
		buttressW := pylonW * 0.52
		mhgdAddSlopedButtress(b.hull, xSign*(halfW+buttressW*0.48), sillH, 0, buttressW, pylonH*0.84, D*0.64, xSign)

		// Capacitor power bank housing at exterior base of each pylon.
		capX := xSign * (halfW + buttressW*0.55)
		b.doorPlate.addBox(capX, sillH+pylonH*0.18, 0, buttressW*0.88, pylonH*0.34, D*0.76)
		// Vertical high-voltage steel conduit pipes feeding the plasma emitters.
		for _, zOff := range []float64{-D * 0.24, D * 0.24} {
			b.steelRail.addCylinder(
				mhgdVec3{xSign * (halfW + 0.14), sillH + pylonH*0.34, zOff},
				mhgdVec3{xSign * (halfW + 0.14), H - headerH*0.35, zOff},
				0.075, 0.075, 10, true, true,
			)
		}

		// Recessed inner jamb plasma emitter channel with segmented projector coils.
		innerX := xSign * (halfClearW + 0.06)
		b.darkRecess.addBox(innerX, sillH+clearH*0.5, 0, 0.16, clearH, D*0.46)
		coils := int(math.Max(5, clearH*1.1))
		for ci := 0; ci < coils; ci++ {
			cy := sillH + clearH*(float64(ci)+0.5)/float64(coils)
			b.steelRail.addBox(xSign*(halfClearW+0.02), cy, 0, 0.12, clearH/float64(coils)*0.44, D*0.32)
			// Glowing emitter core strip facing into portal aperture.
			b.forcefield.addBox(xSign*(halfClearW-0.02), cy, 0, 0.06, clearH/float64(coils)*0.68, D*0.14)
		}

		// Front and rear armored face trim and hazard zones.
		for _, zSign := range []float64{-1, 1} {
			b.doorPlate.addBox(px, pylonMidY, zSign*(D*0.5+0.05), pylonW*0.74, pylonH*0.90, 0.10)
			mhgdAddHazardColumn(b, px, sillH+0.30, sillH+pylonH*0.32, zSign*(D*0.5+0.115), pylonW*0.54, 0.04, 6)
		}

		// Secondary armored blast-shutter stub leaves partially retracted into the jambs
		// (retract further as cfg.Open increases).
		stubW := clearW * 0.12 * (1.0 - cfg.Open*0.75)
		if stubW > 0.08 {
			sx := xSign * (halfClearW - stubW*0.5)
			b.doorPlate.addBox(sx, sillH+clearH*0.5, D*0.26, stubW, clearH*0.96, 0.14)
			b.doorPlate.addBox(sx, sillH+clearH*0.5, -D*0.26, stubW, clearH*0.96, 0.14)
		}
	}

	// 3. Cantilevered overhead traffic gantry header and upper plasma emitter rail.
	headerY := H - headerH*0.5
	b.hull.addBox(0, headerY, 0, W*1.06, headerH, D*1.12)
	b.doorPlate.addBox(0, H+headerH*0.10, 0, W*0.86, headerH*0.20, D*0.82)
	// Upper recessed plasma emitter rail along underside of lintel.
	b.darkRecess.addBox(0, H-headerH+0.04, 0, clearW, 0.12, D*0.42)
	topCoils := int(math.Max(6, clearW*0.9))
	for ci := 0; ci < topCoils; ci++ {
		cx := -halfClearW + clearW*(float64(ci)+0.5)/float64(topCoils)
		b.steelRail.addBox(cx, H-headerH-0.01, 0, clearW/float64(topCoils)*0.45, 0.10, D*0.28)
	}

	// 4. Translucent blue atmospheric plasma forcefield barrier spanning the launch bay.
	// When open < 1.0, render full atmospheric containment barrier; even at open=1.0 keep
	// active containment field (starship launch bays hold atmosphere via forcefield).
	fieldW := clearW * 0.995
	fieldH := clearH * 0.995
	fieldY := sillH + clearH*0.5
	// Primary translucent energy membrane (thin double-sided slab).
	b.forcefield.addQuadDoubleSided(
		mhgdVec3{-fieldW * 0.5, sillH + 0.02, 0},
		mhgdVec3{fieldW * 0.5, sillH + 0.02, 0},
		mhgdVec3{fieldW * 0.5, sillH + fieldH, 0},
		mhgdVec3{-fieldW * 0.5, sillH + fieldH, 0},
	)
	// Subtle secondary energy grid ribs framing the containment field.
	hRibs := 4
	for ri := 1; ri <= hRibs; ri++ {
		ry := sillH + fieldH*float64(ri)/float64(hRibs+1)
		b.forcefield.addBox(0, ry, 0, fieldW, 0.045, 0.03)
	}
	vRibs := 5
	for ri := 1; ri <= vRibs; ri++ {
		rx := -fieldW*0.5 + fieldW*float64(ri)/float64(vRibs+1)
		b.forcefield.addBox(rx, fieldY, 0, 0.045, fieldH, 0.03)
	}

	// 5. Deck guidance strips and overhead traffic signal light bank.
	if cfg.Beacons {
		// Overhead gantry traffic signal bank on front and back faces.
		for _, zSign := range []float64{-1, 1} {
			gz := zSign * (D*0.56 + 0.07)
			// Dark signal housing box.
			b.darkRecess.addBox(0, headerY, gz, clearW*0.44, headerH*0.46, 0.12)
			// Central launch-clear green signal bars.
			for _, xOff := range []float64{-clearW * 0.07, 0, clearW * 0.07} {
				b.greenLight.addBox(xOff, headerY, gz+zSign*0.06, clearW*0.048, headerH*0.26, 0.04)
			}
			// Flanking amber caution beacons on gantry.
			for _, xSign := range []float64{-1, 1} {
				b.amberLight.addBox(xSign*clearW*0.165, headerY, gz+zSign*0.06, clearW*0.042, headerH*0.26, 0.04)
			}
			// Pylon vertical status lights.
			for _, xSign := range []float64{-1, 1} {
				b.greenLight.addBox(xSign*(halfClearW+pylonW*0.22), sillH+clearH*0.64, zSign*(D*0.5+0.12), 0.10, clearH*0.32, 0.04)
			}
		}
		// Top roof warning beacons.
		for _, xOff := range []float64{-halfClearW - pylonW*0.5, halfClearW + pylonW*0.5} {
			mhgdAddWarningBeacon(b, mhgdVec3{xOff, H + headerH*0.20, 0}, 0.16, 0.26)
		}
		// Deck launch-bay guidance strips (twin rows leading through the portal).
		lanes := 4
		for li := 0; li < lanes; li++ {
			lx := -halfClearW*0.72 + clearW*0.72*float64(li)/float64(lanes-1)
			for _, zSign := range []float64{-1, 1} {
				b.greenLight.addBox(lx, sillH+0.02, zSign*(D*0.38), clearW*0.08, 0.035, D*0.18)
			}
		}
		// Hazard stripes along front and back threshold aprons.
		for _, zSign := range []float64{-1, 1} {
			mhgdAddHazardBar(b, -halfClearW*0.95, halfClearW*0.95, sillH+0.015, zSign*(D*0.52), 0.03, 0.14, int(math.Max(8, clearW*1.6)))
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Architectural Detail Helpers
// -----------------------------------------------------------------------------

func mhgdAddHazardBar(b *mhgdBuilder, x0, x1, y, z, h, d float64, stripes int) {
	if stripes < 2 || x1 <= x0+1e-4 {
		return
	}
	segW := (x1 - x0) / float64(stripes)
	for i := 0; i < stripes; i++ {
		cx := x0 + (float64(i)+0.5)*segW
		if i%2 == 0 {
			b.hazard.addBox(cx, y, z, segW*0.98, h, d)
		} else {
			b.darkRecess.addBox(cx, y, z, segW*0.98, h, d)
		}
	}
}

func mhgdAddHazardColumn(b *mhgdBuilder, x, y0, y1, z, w, d float64, stripes int) {
	if stripes < 2 || y1 <= y0+1e-4 {
		return
	}
	segH := (y1 - y0) / float64(stripes)
	for i := 0; i < stripes; i++ {
		cy := y0 + (float64(i)+0.5)*segH
		if i%2 == 0 {
			b.hazard.addBox(x, cy, z, w, segH*0.96, d)
		} else {
			b.darkRecess.addBox(x, cy, z, w, segH*0.96, d)
		}
	}
}

func mhgdAddSlopedButtress(m *mhgdSubmesh, baseCenterX, baseY, centerZ, width, height, depth, xSign float64) {
	innerX := baseCenterX - xSign*(width*0.5)
	outerBotX := baseCenterX + xSign*(width*0.5)
	outerTopX := innerX + xSign*(width*0.18)

	var pts [][2]float64
	if xSign > 0 {
		pts = [][2]float64{
			{innerX, baseY},
			{outerBotX, baseY},
			{outerTopX, baseY + height},
			{innerX, baseY + height},
		}
	} else {
		pts = [][2]float64{
			{outerBotX, baseY},
			{innerX, baseY},
			{innerX, baseY + height},
			{outerTopX, baseY + height},
		}
	}
	m.addConvexPrismZ(pts, centerZ-depth*0.5, centerZ+depth*0.5)
}

func mhgdAddWarningBeacon(b *mhgdBuilder, base mhgdVec3, radius, height float64) {
	// Armored steel base pedestal.
	b.hull.addCylinder(base, base.add(mhgdVec3{0, height * 0.28, 0}), radius*1.15, radius*1.02, 12, true, true)
	// Emissive amber beacon lens dome.
	lensBot := base.add(mhgdVec3{0, height * 0.28, 0})
	lensTop := base.add(mhgdVec3{0, height * 0.88, 0})
	b.amberLight.addCylinder(lensBot, lensTop, radius*0.76, radius*0.62, 12, true, true)
	// Protective steel top cap & 4 cage struts.
	capBot := lensTop
	capTop := base.add(mhgdVec3{0, height, 0})
	b.steelRail.addCylinder(capBot, capTop, radius*0.86, radius*0.65, 12, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ox, oz := math.Cos(ang)*radius*0.88, math.Sin(ang)*radius*0.88
		b.steelRail.addCylinder(
			lensBot.add(mhgdVec3{ox, 0, oz}),
			capBot.add(mhgdVec3{ox * 0.85, 0, oz * 0.85}),
			radius*0.09, radius*0.09, 6, true, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Procedural Mesh Primitives
// -----------------------------------------------------------------------------

type mhgdVec3 struct {
	x, y, z float64
}

func (v mhgdVec3) add(o mhgdVec3) mhgdVec3 { return mhgdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhgdVec3) sub(o mhgdVec3) mhgdVec3 { return mhgdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhgdVec3) mul(s float64) mhgdVec3  { return mhgdVec3{v.x * s, v.y * s, v.z * s} }
func (v mhgdVec3) dot(o mhgdVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mhgdVec3) cross(o mhgdVec3) mhgdVec3 {
	return mhgdVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhgdVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhgdVec3) norm() mhgdVec3 {
	l := v.len()
	if l < 1e-12 {
		return mhgdVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

func mhgdBasisFromDir(dir mhgdVec3) (mhgdVec3, mhgdVec3) {
	up := mhgdVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.92 {
		up = mhgdVec3{1, 0, 0}
	}
	u := up.cross(dir).norm()
	v := dir.cross(u).norm()
	return u, v
}

func mhgdSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhgdLinearRGBA(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mhgdSRGBToLinear(r)),
		Y: float32(mhgdSRGBToLinear(g)),
		Z: float32(mhgdSRGBToLinear(b)),
		W: float32(a),
	}
}

type mhgdRNG struct {
	state uint64
}

func mhgdNewRNG(seed int64) *mhgdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mhgdRNG{state: s}
}

func (r *mhgdRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhgdRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mhgdRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhgdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhgdSubmesh) addVertex(p, n mhgdVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhgdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhgdSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mhgdSubmesh) addQuadDoubleSided(p0, p1, p2, p3 mhgdVec3) {
	n := p1.sub(p0).cross(p3.sub(p0)).norm()
	a := m.addVertex(p0, n, 0, 0)
	b := m.addVertex(p1, n, 1, 0)
	c := m.addVertex(p2, n, 1, 1)
	d := m.addVertex(p3, n, 0, 1)
	m.addQuad(a, b, c, d)
	nb := n.mul(-1)
	a2 := m.addVertex(p0, nb, 0, 0)
	b2 := m.addVertex(p3, nb, 0, 1)
	c2 := m.addVertex(p2, nb, 1, 1)
	d2 := m.addVertex(p1, nb, 1, 0)
	m.addQuad(a2, b2, c2, d2)
}

func (m *mhgdSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	m.addOrientedBox(
		mhgdVec3{cx, cy, cz},
		mhgdVec3{1, 0, 0},
		mhgdVec3{0, 1, 0},
		mhgdVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mhgdSubmesh) addOrientedBox(center, ux, uy, uz mhgdVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ex := ux.mul(hx)
	ey := uy.mul(hy)
	ez := uz.mul(hz)

	faces := []struct {
		n     mhgdVec3
		uAxis mhgdVec3
		vAxis mhgdVec3
		su    float64
		sv    float64
		c     mhgdVec3
	}{
		{uz, ux, uy, sx, sy, center.add(ez)},
		{uz.mul(-1), ux.mul(-1), uy, sx, sy, center.sub(ez)},
		{ux, uz.mul(-1), uy, sz, sy, center.add(ex)},
		{ux.mul(-1), uz, uy, sz, sy, center.sub(ex)},
		{uy, ux, uz.mul(-1), sx, sz, center.add(ey)},
		{uy.mul(-1), ux, uz, sx, sz, center.sub(ey)},
	}

	for _, f := range faces {
		du := f.uAxis.mul(f.su * 0.5)
		dv := f.vAxis.mul(f.sv * 0.5)
		v0 := f.c.sub(du).sub(dv)
		v1 := f.c.add(du).sub(dv)
		v2 := f.c.add(du).add(dv)
		v3 := f.c.sub(du).add(dv)
		uMax := math.Max(0.25, f.su*0.5)
		vMax := math.Max(0.25, f.sv*0.5)
		i0 := m.addVertex(v0, f.n, 0, 0)
		i1 := m.addVertex(v1, f.n, uMax, 0)
		i2 := m.addVertex(v2, f.n, uMax, vMax)
		i3 := m.addVertex(v3, f.n, 0, vMax)
		m.addQuad(i0, i1, i2, i3)
	}
}

func (m *mhgdSubmesh) addBeam(p0, p1 mhgdVec3, width, depth float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length <= 1e-5 {
		return
	}
	ux := diff.mul(1.0 / length)
	uz := mhgdVec3{0, 0, 1}
	if math.Abs(ux.dot(uz)) > 0.92 {
		uz = mhgdVec3{0, 1, 0}
	}
	uy := uz.cross(ux).norm()
	uz = ux.cross(uy).norm()
	m.addOrientedBox(p0.add(p1).mul(0.5), ux, uy, uz, length, width, depth)
}

func (m *mhgdSubmesh) addCylinder(p0, p1 mhgdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length <= 1e-5 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := diff.mul(1.0 / length)
	u, v := mhgdBasisFromDir(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.mul(ca).add(v.mul(sa))
		n := radDir.add(dir.mul(slope)).norm()
		uf := float64(i) / float64(segs)
		ring0[i] = m.addVertex(p0.add(radDir.mul(r0)), n, uf, 0)
		ring1[i] = m.addVertex(p1.add(radDir.mul(r1)), n, uf, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.mul(-1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		start := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.mul(ca * r0)).add(v.mul(sa * r0))
			m.addVertex(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, start+uint32(i+1), start+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		start := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.mul(ca * r1)).add(v.mul(sa * r1))
			m.addVertex(pos, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, start+uint32(i), start+uint32(i+1))
		}
	}
}

// addRingZ creates an extruded annular ring centered at (cx, cy, cz) with its hole along the Z axis.
func (m *mhgdSubmesh) addRingZ(cx, cy, cz, innerR, outerR, thickness float64, segs int, angleOffset float64) {
	if outerR <= innerR+1e-5 || thickness <= 1e-5 || segs < 3 {
		return
	}
	z0 := cz - thickness*0.5
	z1 := cz + thickness*0.5

	for i := 0; i < segs; i++ {
		a0 := float64(i)*2.0*math.Pi/float64(segs) + angleOffset
		a1 := float64(i+1)*2.0*math.Pi/float64(segs) + angleOffset
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		in0F := mhgdVec3{cx + innerR*c0, cy + innerR*s0, z1}
		in1F := mhgdVec3{cx + innerR*c1, cy + innerR*s1, z1}
		out0F := mhgdVec3{cx + outerR*c0, cy + outerR*s0, z1}
		out1F := mhgdVec3{cx + outerR*c1, cy + outerR*s1, z1}

		in0B := mhgdVec3{cx + innerR*c0, cy + innerR*s0, z0}
		in1B := mhgdVec3{cx + innerR*c1, cy + innerR*s1, z0}
		out0B := mhgdVec3{cx + outerR*c0, cy + outerR*s0, z0}
		out1B := mhgdVec3{cx + outerR*c1, cy + outerR*s1, z0}

		// Front face (+Z).
		nf := mhgdVec3{0, 0, 1}
		m.addQuad(
			m.addVertex(in0F, nf, u0, 0),
			m.addVertex(out0F, nf, u0, 1),
			m.addVertex(out1F, nf, u1, 1),
			m.addVertex(in1F, nf, u1, 0),
		)
		// Back face (-Z).
		nb := mhgdVec3{0, 0, -1}
		m.addQuad(
			m.addVertex(in0B, nb, u0, 0),
			m.addVertex(in1B, nb, u1, 0),
			m.addVertex(out1B, nb, u1, 1),
			m.addVertex(out0B, nb, u0, 1),
		)
		// Outer rim wall.
		nOut := out1B.sub(out0B).cross(out0F.sub(out0B)).norm()
		midAng := (a0 + a1) * 0.5
		radMid := mhgdVec3{math.Cos(midAng), math.Sin(midAng), 0}
		if nOut.dot(radMid) < 0 {
			nOut = nOut.mul(-1)
			m.addQuad(
				m.addVertex(out0B, nOut, u0, 0),
				m.addVertex(out0F, nOut, u0, 1),
				m.addVertex(out1F, nOut, u1, 1),
				m.addVertex(out1B, nOut, u1, 0),
			)
		} else {
			m.addQuad(
				m.addVertex(out0B, nOut, u0, 0),
				m.addVertex(out1B, nOut, u1, 0),
				m.addVertex(out1F, nOut, u1, 1),
				m.addVertex(out0F, nOut, u0, 1),
			)
		}
		// Inner bore wall.
		nIn := radMid.mul(-1)
		m.addQuad(
			m.addVertex(in0B, nIn, u0, 0),
			m.addVertex(in0F, nIn, u0, 1),
			m.addVertex(in1F, nIn, u1, 1),
			m.addVertex(in1B, nIn, u1, 0),
		)
	}
}

// addConvexPrismZ extrudes a counter-clockwise convex 2D polygon in XY along [z0, z1].
func (m *mhgdSubmesh) addConvexPrismZ(pts [][2]float64, z0, z1 float64) {
	n := len(pts)
	if n < 3 || z1 <= z0+1e-6 {
		return
	}
	// Ensure counter-clockwise winding via signed area.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	if math.Abs(area) < 1e-8 {
		return
	}
	poly := make([][2]float64, n)
	if area < 0 {
		for i := 0; i < n; i++ {
			poly[i] = pts[n-1-i]
		}
	} else {
		copy(poly, pts)
	}

	// Front (+Z) cap fan.
	nf := mhgdVec3{0, 0, 1}
	fStart := uint32(len(m.positions))
	for i := 0; i < n; i++ {
		m.addVertex(mhgdVec3{poly[i][0], poly[i][1], z1}, nf, poly[i][0]*0.25, poly[i][1]*0.25)
	}
	for i := 1; i < n-1; i++ {
		m.addTri(fStart, fStart+uint32(i), fStart+uint32(i+1))
	}

	// Back (-Z) cap fan.
	nb := mhgdVec3{0, 0, -1}
	bStart := uint32(len(m.positions))
	for i := 0; i < n; i++ {
		m.addVertex(mhgdVec3{poly[i][0], poly[i][1], z0}, nb, poly[i][0]*0.25, poly[i][1]*0.25)
	}
	for i := 1; i < n-1; i++ {
		m.addTri(bStart, bStart+uint32(i+1), bStart+uint32(i))
	}

	// Side walls.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		dx := poly[j][0] - poly[i][0]
		dy := poly[j][1] - poly[i][1]
		segLen := math.Hypot(dx, dy)
		if segLen < 1e-7 {
			continue
		}
		sn := mhgdVec3{dy / segLen, -dx / segLen, 0}
		v0 := mhgdVec3{poly[i][0], poly[i][1], z0}
		v1 := mhgdVec3{poly[j][0], poly[j][1], z0}
		v2 := mhgdVec3{poly[j][0], poly[j][1], z1}
		v3 := mhgdVec3{poly[i][0], poly[i][1], z1}
		m.addQuad(
			m.addVertex(v0, sn, 0, 0),
			m.addVertex(v1, sn, segLen*0.5, 0),
			m.addVertex(v2, sn, segLen*0.5, (z1-z0)*0.5),
			m.addVertex(v3, sn, 0, (z1-z0)*0.5),
		)
	}
}

func mhgdGroundSubmeshes(subs []*mhgdSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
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

func mhgdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mhgdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-hangardoor-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
