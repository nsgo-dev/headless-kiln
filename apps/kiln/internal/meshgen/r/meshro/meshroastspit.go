package meshro

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mrspDefaultStyle = "tavern"
	mrspDefaultSeed  = int64(1)

	mrspMinWidth  = 0.6
	mrspMaxWidth  = 6.0
	mrspMinDepth  = 0.5
	mrspMaxDepth  = 5.0
	mrspMinHeight = 0.5
	mrspMaxHeight = 4.0
)

var MeshroastspitCommand = &clikit.Command{
	Name:    "meshroastspit",
	Summary: "Generate procedural medieval tavern roasting spit, wilderness campfire spit, and Viking cauldron-and-spit GLBs",
	Define:  mrspDefine,
}

type mrspOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mrspReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrspResult struct {
	clikit.Result
	mrspReport
}

func mrspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrspDefaultStyle, "roasting spit `style`: tavern, camp, or viking")
	fs.Float64Var(&width, "width", 0, "overall spit frame `width` in meters (0 uses style default, range [0.6, 6.0])")
	fs.Float64Var(&depth, "depth", 0, "firepit `depth` in meters (0 uses style default, range [0.5, 5.0])")
	fs.Float64Var(&height, "height", 0, "frame `height` in meters (0 uses style default, range [0.5, 4.0])")
	fs.BoolVar(&lit, "lit", true, "include glowing emissive embers and sculpted flames")
	fs.Int64Var(&seed, "seed", mrspDefaultSeed, "deterministic PRNG `seed` for stone, log, coal, and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh roastspit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh roastspit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "tavern", "camp", "viking":
		default:
			return clikit.Usagef("-style must be tavern, camp, or viking, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mrspMinWidth || width > mrspMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%g, %g], got %v", mrspMinWidth, mrspMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mrspMinDepth || depth > mrspMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%g, %g], got %v", mrspMinDepth, mrspMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mrspMinHeight || height > mrspMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%g, %g], got %v", mrspMinHeight, mrspMaxHeight, height)
		}

		opts := mrspOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mrspWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrspResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshroastspit"},
			mrspReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrspDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "camp":
		return 1.60, 1.15, 1.05
	case "viking":
		return 2.40, 1.55, 1.75
	default: // tavern
		return 2.20, 1.40, 1.35
	}
}

type mrspNormOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	lit    bool
	seed   int64
}

func mrspNormalizeOptions(opts mrspOptions) (mrspNormOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrspDefaultStyle
	}
	switch style {
	case "tavern", "camp", "viking":
	default:
		return mrspNormOptions{}, fmt.Errorf("gen mesh roastspit: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mrspDefaultDims(style)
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
	if math.IsNaN(w) || math.IsInf(w, 0) || w < mrspMinWidth || w > mrspMaxWidth {
		return mrspNormOptions{}, fmt.Errorf("gen mesh roastspit: width must be in [%g, %g], got %v", mrspMinWidth, mrspMaxWidth, w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < mrspMinDepth || d > mrspMaxDepth {
		return mrspNormOptions{}, fmt.Errorf("gen mesh roastspit: depth must be in [%g, %g], got %v", mrspMinDepth, mrspMaxDepth, d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < mrspMinHeight || h > mrspMaxHeight {
		return mrspNormOptions{}, fmt.Errorf("gen mesh roastspit: height must be in [%g, %g], got %v", mrspMinHeight, mrspMaxHeight, h)
	}
	return mrspNormOptions{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

type mrspMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

type mrspSlot struct {
	spec    mrspMatSpec
	builder *mrspBuilder
}

type mrspRig struct {
	stone   *mrspBuilder
	charred *mrspBuilder
	timber  *mrspBuilder
	iron    *mrspBuilder
	roast   *mrspBuilder
	bone    *mrspBuilder
	embers  *mrspBuilder
	flames  *mrspBuilder
	ash     *mrspBuilder
	stew    *mrspBuilder
	slots   []mrspSlot
}

func mrspNewRig() *mrspRig {
	r := &mrspRig{
		stone:   &mrspBuilder{},
		charred: &mrspBuilder{},
		timber:  &mrspBuilder{},
		iron:    &mrspBuilder{},
		roast:   &mrspBuilder{},
		bone:    &mrspBuilder{},
		embers:  &mrspBuilder{},
		flames:  &mrspBuilder{},
		ash:     &mrspBuilder{},
		stew:    &mrspBuilder{},
	}
	r.slots = []mrspSlot{
		{
			spec: mrspMatSpec{
				name:      "river_stone",
				color:     math3d.Vec4{X: 0.39, Y: 0.37, Z: 0.34, W: 1},
				roughness: 0.88,
				metallic:  0.02,
			},
			builder: r.stone,
		},
		{
			spec: mrspMatSpec{
				name:      "charred_wood",
				color:     math3d.Vec4{X: 0.14, Y: 0.10, Z: 0.08, W: 1},
				roughness: 0.90,
				metallic:  0.02,
			},
			builder: r.charred,
		},
		{
			spec: mrspMatSpec{
				name:      "aged_timber",
				color:     math3d.Vec4{X: 0.43, Y: 0.29, Z: 0.18, W: 1},
				roughness: 0.78,
				metallic:  0.02,
			},
			builder: r.timber,
		},
		{
			spec: mrspMatSpec{
				name:      "forged_iron",
				color:     math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1},
				roughness: 0.44,
				metallic:  0.88,
			},
			builder: r.iron,
		},
		{
			spec: mrspMatSpec{
				name:      "glazed_roast",
				color:     math3d.Vec4{X: 0.66, Y: 0.33, Z: 0.13, W: 1},
				roughness: 0.34,
				metallic:  0.04,
			},
			builder: r.roast,
		},
		{
			spec: mrspMatSpec{
				name:      "roast_bone",
				color:     math3d.Vec4{X: 0.85, Y: 0.79, Z: 0.67, W: 1},
				roughness: 0.64,
				metallic:  0.02,
			},
			builder: r.bone,
		},
		{
			spec: mrspMatSpec{
				name:      "glowing_embers",
				color:     math3d.Vec4{X: 0.82, Y: 0.24, Z: 0.04, W: 1},
				roughness: 0.58,
				metallic:  0.02,
				emissive:  math3d.Vec3{X: 2.4, Y: 0.72, Z: 0.12},
			},
			builder: r.embers,
		},
		{
			spec: mrspMatSpec{
				name:      "fire_flames",
				color:     math3d.Vec4{X: 1.0, Y: 0.56, Z: 0.10, W: 1},
				roughness: 0.40,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 3.2, Y: 1.55, Z: 0.25},
			},
			builder: r.flames,
		},
		{
			spec: mrspMatSpec{
				name:      "dark_ash",
				color:     math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.15, W: 1},
				roughness: 0.95,
				metallic:  0.02,
			},
			builder: r.ash,
		},
		{
			spec: mrspMatSpec{
				name:      "stew_broth",
				color:     math3d.Vec4{X: 0.56, Y: 0.29, Z: 0.12, W: 1},
				roughness: 0.24,
				metallic:  0.04,
			},
			builder: r.stew,
		},
	}
	return r
}

func mrspBuild(opts mrspOptions) (*scenemodel.Built, mrspReport, error) {
	norm, err := mrspNormalizeOptions(opts)
	if err != nil {
		return nil, mrspReport{}, err
	}

	rng := rand.New(rand.NewSource(norm.seed))
	rig := mrspNewRig()

	switch norm.style {
	case "tavern":
		mrspBuildTavern(rig, norm, rng)
	case "camp":
		mrspBuildCamp(rig, norm, rng)
	case "viking":
		mrspBuildViking(rig, norm, rng)
	}

	// Ground the entire assembly cleanly at y = 0.
	minY := math.Inf(1)
	for _, sl := range rig.slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sl := range rig.slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += dy
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range rig.slots {
		if sl.builder.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		if sl.spec.emissive.X > 0 || sl.spec.emissive.Y > 0 || sl.spec.emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.spec.name,
				DoubleSided: sl.spec.name == "forged_iron", // seen from both sides
				BaseColor:   sl.spec.color,
				Roughness:   float32(sl.spec.roughness),
				Metallic:    float32(sl.spec.metallic),
				Emissive:    sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mrspCleanZero(bMin[axis])
		bMax[axis] = mrspCleanZero(bMax[axis])
	}

	nodeName := "roastspit_" + norm.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mrspReport{}, err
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

	rep := mrspReport{
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Lit:         norm.lit,
		Seed:        norm.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Medieval Tavern Open-Fire Roasting Spit
// ---------------------------------------------------------------------------

func mrspBuildTavern(rig *mrspRig, opt mrspNormOptions, rng *rand.Rand) {
	w, d, h := opt.width, opt.depth, opt.height

	// Oval river-stone hearth ring and low ash base.
	ringRX := w * 0.36
	ringRZ := d * 0.42
	mrspAddStoneRing(rig.stone, ringRX, ringRZ, 18, math.Min(w, d)*0.095, rng)

	// Stacked charred oak firewood, coal bed, and optional embers + flames.
	mrspAddFirebed(rig, ringRX*0.78, ringRZ*0.74, h*0.30, 7, 11, opt.lit, rng)

	// Twin notched forged-iron A-frame spit stanchions at x = +-w*0.41.
	stanchionX := w * 0.41
	legSpreadZ := d * 0.34
	apexY := h * 0.92
	spitY := h * 0.60
	barR := math.Max(0.016, math.Min(w, h)*0.014)

	for _, side := range []float64{-1, 1} {
		x := side * stanchionX
		// Front and rear splayed iron legs with hammered foot plates.
		for _, zs := range []float64{-1, 1} {
			foot := mrspV3(x, 0.015, zs*legSpreadZ)
			apex := mrspV3(x, apexY, 0)
			rig.iron.addCylinder(foot, apex, barR*1.15, barR*0.95, 8, true, true)
			rig.iron.addBox(mrspV3(x, 0.012, zs*legSpreadZ), mrspV3(barR*4.4, 0.024, barR*4.4), 0)
		}
		// Horizontal tie brace across A-frame.
		braceY := h * 0.28
		braceZ := legSpreadZ * (1.0 - braceY/apexY)
		rig.iron.addCylinder(mrspV3(x, braceY, -braceZ), mrspV3(x, braceY, braceZ), barR*0.85, barR*0.85, 8, true, true)

		// Apex ring finial.
		rig.iron.addTorus(mrspV3(x, apexY+barR*2.2, 0), barR*2.1, barR*0.65, 14, 8, "x")

		// Vertical notched rack bar with 3 height-adjustment cradle hooks facing inward.
		rackZ := -barR * 1.4
		rig.iron.addCylinder(mrspV3(x, h*0.36, rackZ), mrspV3(x, h*0.84, rackZ), barR*0.9, barR*0.9, 8, true, true)
		for _, ny := range []float64{h * 0.48, spitY, h * 0.72} {
			hookStart := mrspV3(x, ny, rackZ)
			hookMid := mrspV3(x, ny-barR*0.5, rackZ+barR*3.4)
			hookTip := mrspV3(x, ny+barR*1.8, rackZ+barR*4.2)
			rig.iron.addCylinder(hookStart, hookMid, barR*0.72, barR*0.68, 6, true, true)
			rig.iron.addCylinder(hookMid, hookTip, barR*0.68, barR*0.55, 6, true, true)
		}
	}

	// Forged-iron spit skewer rod with meat forks and right-hand crank.
	rodZ := barR * 1.5
	rodL := -w * 0.47
	rodR := w * 0.49
	rig.iron.addCylinder(mrspV3(rodL, spitY, rodZ), mrspV3(rodR, spitY, rodZ), barR*0.78, barR*0.78, 10, true, true)
	// Decorative spear/cap on left end.
	rig.iron.addCylinder(mrspV3(rodL, spitY, rodZ), mrspV3(rodL-barR*3.2, spitY, rodZ), barR*1.1, barR*0.2, 8, true, true)

	// Hand crank on +X end: radial iron arm + horizontal wooden grip handle.
	crankR := math.Min(h*0.18, 0.22)
	crankArmEnd := mrspV3(rodR, spitY+crankR, rodZ)
	rig.iron.addCylinder(mrspV3(rodR, spitY, rodZ), crankArmEnd, barR*0.85, barR*0.75, 8, true, true)
	rig.iron.addTorus(mrspV3(rodR, spitY, rodZ), barR*1.4, barR*0.45, 10, 6, "x")
	handleEnd := mrspV3(rodR+w*0.09, spitY+crankR, rodZ)
	rig.iron.addCylinder(crankArmEnd, handleEnd, barR*0.6, barR*0.6, 8, true, true)
	rig.timber.addCylinder(
		mrspV3(rodR+w*0.012, spitY+crankR, rodZ),
		mrspV3(rodR+w*0.085, spitY+crankR, rodZ),
		barR*1.55, barR*1.35, 10, true, true,
	)

	// Clamping iron spit forks on both sides of the roast.
	roastHalfLen := w * 0.23
	for _, side := range []float64{-1, 1} {
		fx := side * (roastHalfLen + 0.04)
		rig.iron.addTorus(mrspV3(fx, spitY, rodZ), barR*1.25, barR*0.45, 10, 6, "x")
		for _, pz := range []float64{-1, 1} {
			p0 := mrspV3(fx, spitY, rodZ)
			p1 := mrspV3(fx-side*0.04, spitY, rodZ+pz*0.065)
			p2 := mrspV3(fx-side*0.12, spitY, rodZ+pz*0.065)
			rig.iron.addCylinder(p0, p1, barR*0.5, barR*0.45, 6, true, true)
			rig.iron.addCylinder(p1, p2, barR*0.45, barR*0.25, 6, true, true)
		}
	}

	// Glazed golden-brown feast roast / boar silhouette on the spit.
	mrspAddRoastHaunch(rig.roast, rig.bone, mrspV3(0, spitY, rodZ), roastHalfLen, math.Min(d, h)*0.16, true, rng)

	// Forged-iron dripping pan resting near the front edge of the firebed.
	panW := w * 0.44
	panD := d * 0.24
	panH := math.Max(0.055, h*0.05)
	panZ := ringRZ * 0.56
	panY := 0.04
	mrspAddDrippingPan(rig.iron, mrspV3(0, panY, panZ), panW, panD, panH)
}

// ---------------------------------------------------------------------------
// Style 2: Wilderness Campfire Forked-Stick Spit
// ---------------------------------------------------------------------------

func mrspBuildCamp(rig *mrspRig, opt mrspNormOptions, rng *rand.Rand) {
	w, d, h := opt.width, opt.depth, opt.height

	// Rustic circular river-stone fire ring.
	ringR := math.Min(w, d) * 0.36
	mrspAddStoneRing(rig.stone, ringR*1.08, ringR*0.96, 13, ringR*0.24, rng)

	// Campfire logs, coals, and optional embers + dancing flames.
	mrspAddFirebed(rig, ringR*0.76, ringR*0.72, h*0.34, 6, 8, opt.lit, rng)

	// Twin forked green-wood stick uprights planted outside the ring.
	postX := w * 0.40
	forkY := h * 0.66
	spitY := h * 0.72
	postR := math.Max(0.024, math.Min(w, h)*0.028)

	for _, side := range []float64{-1, 1} {
		leanX := side * (0.03 + rng.Float64()*0.02)
		leanZ := (rng.Float64() - 0.5) * 0.04
		base := mrspV3(side*postX+leanX, 0, leanZ)
		crotch := mrspV3(side*postX, forkY, 0)
		rig.timber.addCylinder(base, crotch, postR*1.15, postR*0.88, 9, true, true)

		// Y-fork branches rising around the spit pole.
		forkTopY := h * 0.96
		branchSpreadZ := postR * 3.4
		rig.timber.addCylinder(crotch, mrspV3(side*postX-side*0.02, forkTopY, -branchSpreadZ), postR*0.72, postR*0.42, 8, true, true)
		rig.timber.addCylinder(crotch, mrspV3(side*postX+side*0.02, forkTopY*0.95, branchSpreadZ), postR*0.68, postR*0.38, 8, true, true)

		// Twine lashing just below the Y-crotch.
		rig.bone.addTorus(mrspV3(side*postX, forkY-postR*1.1, 0), postR*1.02, postR*0.26, 12, 6, "y")
	}

	// Whittled green-wood horizontal spit pole resting in the Y-forks.
	poleR := postR * 0.58
	rig.timber.addCylinder(mrspV3(-w*0.48, spitY, 0), mrspV3(w*0.48, spitY, 0), poleR*0.85, poleR*1.05, 9, true, true)
	// Pointed whittled ends.
	rig.bone.addCylinder(mrspV3(-w*0.48, spitY, 0), mrspV3(-w*0.52, spitY, 0), poleR*0.85, poleR*0.18, 8, true, true)
	rig.bone.addCylinder(mrspV3(w*0.48, spitY, 0), mrspV3(w*0.52, spitY, 0), poleR*1.05, poleR*0.22, 8, true, true)

	// Central camp roast haunch flanked by two skewered camp fish/cutlets.
	mrspAddRoastHaunch(rig.roast, rig.bone, mrspV3(0, spitY, 0), w*0.14, math.Min(d, h)*0.13, false, rng)
	for _, side := range []float64{-1, 1} {
		fx := side * w * 0.25
		fishLen := w * 0.085
		fishR := math.Min(d, h) * 0.06
		rig.roast.addEllipsoid(mrspV3(fx, spitY, 0), fishLen, fishR*0.78, fishR*1.05, 8, 12, 0, 0, 0, 0.06, rng)
		// Tail fin lobe.
		rig.roast.addBox(mrspV3(fx+side*fishLen*1.05, spitY, 0), mrspV3(fishLen*0.45, fishR*1.2, fishR*0.28), 0)
	}

	// Wooden basting spoon leaning against a front hearth stone.
	spoonBase := mrspV3(-w*0.18, 0.03, ringR*1.08)
	spoonTop := mrspV3(-w*0.10, h*0.36, ringR*0.84)
	rig.timber.addCylinder(spoonBase, spoonTop, 0.011, 0.009, 7, true, true)
	rig.timber.addEllipsoid(spoonBase, 0.042, 0.018, 0.058, 7, 10, 0.2, 0.4, 0, 0, rng)

	// Spare split firewood log resting beside the camp fire ring.
	logZ := ringR * 1.24
	rig.charred.addCylinder(mrspV3(w*0.08, 0.055, logZ), mrspV3(w*0.38, 0.055, logZ-0.06), 0.055, 0.048, 8, true, true)
}

// ---------------------------------------------------------------------------
// Style 3: Viking Longhouse Cauldron-and-Spit Gantry
// ---------------------------------------------------------------------------

func mrspBuildViking(rig *mrspRig, opt mrspNormOptions, rng *rand.Rand) {
	w, d, h := opt.width, opt.depth, opt.height

	// Heavy Norse oval stone hearth kerb.
	ringRX := w * 0.39
	ringRZ := d * 0.39
	mrspAddStoneRing(rig.stone, ringRX, ringRZ, 20, math.Min(w, d)*0.095, rng)

	// Longhouse firebed with heavy oak logs, embers, and sculpted flames.
	mrspAddFirebed(rig, ringRX*0.82, ringRZ*0.74, h*0.26, 8, 13, opt.lit, rng)

	// Twin-crossed heavy timber A-frame tripod gantry with forged iron collar bands.
	gantryX := w * 0.41
	legSpreadZ := d * 0.42
	crossY := h * 0.84
	topY := h * 0.98
	poleR := math.Max(0.032, math.Min(w, h)*0.025)

	for _, side := range []float64{-1, 1} {
		x := side * gantryX
		// Two crossed front/back main timber poles that extend above the lashing point.
		for _, zs := range []float64{-1, 1} {
			foot := mrspV3(x, 0, zs*legSpreadZ)
			tip := mrspV3(x, topY, -zs*legSpreadZ*0.18)
			rig.timber.addCylinder(foot, tip, poleR*1.12, poleR*0.82, 10, true, true)
			// Iron shoe band near base.
			rig.iron.addTorus(mrspV3(x, 0.12, zs*legSpreadZ*0.86), poleR*1.16, poleR*0.22, 12, 6, "y")
		}
		// Third stabilizing outward tripod brace pole on each end.
		braceFoot := mrspV3(x+side*w*0.09, 0, 0)
		braceTop := mrspV3(x, crossY, 0)
		rig.timber.addCylinder(braceFoot, braceTop, poleR*0.95, poleR*0.78, 9, true, true)

		// Forged iron collar ring and rope lashing at the upper crossing.
		rig.iron.addTorus(mrspV3(x, crossY, 0), poleR*1.8, poleR*0.36, 14, 8, "x")
		rig.bone.addTorus(mrspV3(x, crossY-poleR*1.2, 0), poleR*1.65, poleR*0.28, 12, 6, "y")
	}

	// Heavy horizontal ridge beam resting in the crossed timber crotches.
	beamY := crossY + poleR*0.6
	rig.timber.addCylinder(mrspV3(-w*0.49, beamY, 0), mrspV3(w*0.49, beamY, 0), poleR*0.95, poleR*0.95, 10, true, true)
	for _, side := range []float64{-1, 1} {
		rig.iron.addTorus(mrspV3(side*w*0.46, beamY, 0), poleR*1.04, poleR*0.24, 12, 6, "x")
	}

	// Left-center suspended cast-iron stew cauldron hanging on an interlocking iron chain.
	caulX := -w * 0.17
	caulRadius := math.Min(w*0.15, d*0.22)
	caulBottomY := h * 0.28
	caulTopY := caulBottomY + caulRadius*1.48
	bailTopY := caulTopY + caulRadius*0.72

	// Forged iron beam ring & chain from ridge beam down to cauldron bail.
	rig.iron.addTorus(mrspV3(caulX, beamY, 0), poleR*1.25, poleR*0.30, 12, 6, "x")
	mrspAddChain(rig.iron, mrspV3(caulX, beamY-poleR*1.1, 0), mrspV3(caulX, bailTopY, 0), 0.055, 0.022, 0.0085)

	// Cast-iron cauldron belly (lathe), flared rim, bail handle, stubby feet, and stew broth.
	mrspAddCauldron(rig.iron, rig.stew, mrspV3(caulX, caulBottomY, 0), caulRadius, caulTopY-caulBottomY)

	// Right-center lower rotating forged-iron meat spit suspended from the ridge beam via twin iron hanger rods.
	spitY := h * 0.44
	spitMinX := w * 0.02
	spitMaxX := w * 0.44
	rodR := math.Max(0.013, math.Min(w, h)*0.011)

	for _, hx := range []float64{spitMinX + 0.05, spitMaxX - 0.06} {
		rig.iron.addTorus(mrspV3(hx, beamY, 0), poleR*1.18, poleR*0.26, 12, 6, "x")
		rig.iron.addCylinder(mrspV3(hx, beamY-poleR, 0), mrspV3(hx, spitY, 0), rodR*0.75, rodR*0.75, 8, true, true)
		rig.iron.addTorus(mrspV3(hx, spitY, 0), rodR*1.8, rodR*0.55, 12, 6, "x")
	}

	// Spit rod & crank handle on the +X side.
	rig.iron.addCylinder(mrspV3(spitMinX, spitY, 0), mrspV3(spitMaxX+0.06, spitY, 0), rodR*0.82, rodR*0.82, 9, true, true)
	crankR := math.Min(h*0.13, 0.18)
	crankEnd := mrspV3(spitMaxX+0.06, spitY+crankR, 0)
	rig.iron.addCylinder(mrspV3(spitMaxX+0.06, spitY, 0), crankEnd, rodR*0.8, rodR*0.7, 8, true, true)
	rig.timber.addCylinder(crankEnd, mrspV3(spitMaxX+0.14, spitY+crankR, 0), rodR*1.5, rodR*1.3, 9, true, true)

	// Glazed Norse roast haunch centered on the right-hand spit span.
	roastCenterX := (spitMinX + spitMaxX) * 0.5
	roastHalfLen := (spitMaxX - spitMinX) * 0.34
	mrspAddRoastHaunch(rig.roast, rig.bone, mrspV3(roastCenterX, spitY, 0), roastHalfLen, math.Min(d, h)*0.125, true, rng)
}

// ---------------------------------------------------------------------------
// Shared Storytelling Sub-Assemblies
// ---------------------------------------------------------------------------

func mrspAddStoneRing(b *mrspBuilder, rx, rz float64, count int, baseR float64, rng *rand.Rand) {
	if count < 6 {
		count = 6
	}
	for i := 0; i < count; i++ {
		ang := (float64(i)/float64(count))*2*math.Pi + (rng.Float64()-0.5)*0.12
		jitterR := 0.94 + rng.Float64()*0.12
		cx := math.Cos(ang) * rx * jitterR
		cz := math.Sin(ang) * rz * jitterR

		sx := baseR * (0.85 + rng.Float64()*0.38)
		sy := baseR * (0.58 + rng.Float64()*0.26)
		sz := baseR * (0.78 + rng.Float64()*0.34)
		b.addEllipsoid(
			mrspV3(cx, sy*0.74, cz),
			sx, sy, sz,
			7, 10,
			(rng.Float64()-0.5)*0.22,
			ang+rng.Float64()*0.5,
			(rng.Float64()-0.5)*0.22,
			0.14, rng,
		)
	}
}

func mrspAddFirebed(rig *mrspRig, rx, rz, flameH float64, logCount, flameCount int, lit bool, rng *rand.Rand) {
	// Ash / coal bed mound at the center.
	if lit {
		rig.embers.addEllipsoid(mrspV3(0, 0.045, 0), rx*0.86, 0.085, rz*0.82, 8, 14, 0, 0, 0, 0.12, rng)
	} else {
		rig.ash.addEllipsoid(mrspV3(0, 0.045, 0), rx*0.86, 0.085, rz*0.82, 8, 14, 0, 0, 0, 0.12, rng)
	}

	// Criss-crossed charred oak firewood logs.
	logLen := math.Min(rx, rz) * 1.45
	logR := math.Max(0.032, math.Min(rx, rz)*0.12)
	for i := 0; i < logCount; i++ {
		ang := (float64(i)/float64(logCount))*math.Pi + (rng.Float64()-0.5)*0.35
		dx := math.Cos(ang) * logLen * 0.5
		dz := math.Sin(ang) * logLen * 0.5
		ox := (rng.Float64() - 0.5) * rx * 0.35
		oz := (rng.Float64() - 0.5) * rz * 0.35
		y0 := 0.04 + float64(i%2)*logR*0.65
		y1 := y0 + logR*(0.6+rng.Float64()*1.3)
		rig.charred.addCylinder(
			mrspV3(ox-dx, y0, oz-dz),
			mrspV3(ox+dx, y1, oz+dz),
			logR*(0.9+rng.Float64()*0.25),
			logR*(0.75+rng.Float64()*0.25),
			8, true, true,
		)
	}

	// Individual coal nuggets scattered over the bed.
	coalTarget := rig.ash
	if lit {
		coalTarget = rig.embers
	}
	for i := 0; i < 14; i++ {
		a := rng.Float64() * 2 * math.Pi
		rad := math.Sqrt(rng.Float64()) * 0.72
		cx := math.Cos(a) * rx * rad
		cz := math.Sin(a) * rz * rad
		cr := 0.028 + rng.Float64()*0.026
		coalTarget.addEllipsoid(
			mrspV3(cx, 0.07+rng.Float64()*0.05, cz),
			cr*1.2, cr*0.75, cr,
			5, 7,
			rng.Float64()*math.Pi, rng.Float64()*math.Pi, 0,
			0.18, rng,
		)
	}

	// Sculpted emissive flame tongues when lit.
	if lit {
		for i := 0; i < flameCount; i++ {
			a := (float64(i)/float64(flameCount))*2*math.Pi + (rng.Float64()-0.5)*0.35
			rad := 0.12 + rng.Float64()*0.52
			fx := math.Cos(a) * rx * rad
			fz := math.Sin(a) * rz * rad
			fh := flameH * (0.58 + rng.Float64()*0.55)
			fw := math.Max(0.045, math.Min(rx, rz)*0.18) * (0.7 + rng.Float64()*0.5)
			leanX := (rng.Float64() - 0.5) * fw * 0.9
			leanZ := (rng.Float64() - 0.5) * fw * 0.9
			rig.flames.addFlameTongue(mrspV3(fx, 0.08, fz), fh, fw, leanX, leanZ, (rng.Float64()-0.5)*1.4, 7)
		}
	}
}

func mrspAddRoastHaunch(roast, bone *mrspBuilder, center math3d.Vec3, halfLen, radius float64, withLegs bool, rng *rand.Rand) {
	// Main plump roasted haunch / boar torso.
	roast.addEllipsoid(center, halfLen, radius, radius*0.92, 10, 14, 0, 0, 0, 0.05, rng)

	// Sculpted shoulder & rear haunch lobes for an authentic feast silhouette.
	roast.addEllipsoid(
		mrspV3(float64(center.X)-halfLen*0.48, float64(center.Y)+radius*0.14, float64(center.Z)),
		halfLen*0.42, radius*0.82, radius*0.84,
		8, 12, 0, 0, 0.12, 0.04, rng,
	)
	roast.addEllipsoid(
		mrspV3(float64(center.X)+halfLen*0.46, float64(center.Y)+radius*0.10, float64(center.Z)),
		halfLen*0.38, radius*0.76, radius*0.78,
		8, 12, 0, 0, -0.10, 0.04, rng,
	)

	// Circumferential butcher-twine trussing rings.
	for _, tx := range []float64{-0.45, 0, 0.45} {
		x := float64(center.X) + halfLen*tx
		tr := radius * math.Sqrt(math.Max(0.25, 1.0-tx*tx*0.85))
		bone.addTorus(mrspV3(x, float64(center.Y), float64(center.Z)), tr*0.98, radius*0.055, 14, 6, "x")
	}

	if withLegs {
		// Protruding trussed shank bones at fore and hind quarters.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p0 := mrspV3(float64(center.X)+sx*halfLen*0.58, float64(center.Y)-radius*0.45, float64(center.Z)+sz*radius*0.45)
				p1 := mrspV3(float64(center.X)+sx*halfLen*0.80, float64(center.Y)-radius*0.92, float64(center.Z)+sz*radius*0.62)
				bone.addCylinder(p0, p1, radius*0.14, radius*0.11, 7, true, true)
				bone.addEllipsoid(p1, radius*0.17, radius*0.15, radius*0.15, 5, 7, 0, 0, 0, 0, rng)
			}
		}
	} else {
		// Single protruding shank bone at +X end for wilderness haunch.
		p0 := mrspV3(float64(center.X)+halfLen*0.82, float64(center.Y), float64(center.Z))
		p1 := mrspV3(float64(center.X)+halfLen*1.22, float64(center.Y)+radius*0.08, float64(center.Z))
		bone.addCylinder(p0, p1, radius*0.20, radius*0.15, 7, true, true)
		bone.addEllipsoid(p1, radius*0.22, radius*0.20, radius*0.20, 5, 7, 0, 0, 0, 0, rng)
	}
}

func mrspAddDrippingPan(iron *mrspBuilder, baseCenter math3d.Vec3, panW, panD, panH float64) {
	cx, cy, cz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	wall := 0.014

	// Bottom plate and four raised rim walls.
	iron.addBox(mrspV3(cx, cy+wall*0.5, cz), mrspV3(panW, wall, panD), 0)
	iron.addBox(mrspV3(cx, cy+panH*0.5, cz-panD*0.5+wall*0.5), mrspV3(panW, panH, wall), 0)
	iron.addBox(mrspV3(cx, cy+panH*0.5, cz+panD*0.5-wall*0.5), mrspV3(panW, panH, wall), 0)
	iron.addBox(mrspV3(cx-panW*0.5+wall*0.5, cy+panH*0.5, cz), mrspV3(wall, panH, panD), 0)
	iron.addBox(mrspV3(cx+panW*0.5-wall*0.5, cy+panH*0.5, cz), mrspV3(wall, panH, panD), 0)

	// Four low forged-iron pan feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := cx + sx*(panW*0.42)
			fz := cz + sz*(panD*0.38)
			iron.addCylinder(mrspV3(fx, 0, fz), mrspV3(fx, cy, fz), 0.014, 0.012, 6, true, true)
		}
	}

	// Twin forged loop handles on +-X sides.
	for _, sx := range []float64{-1, 1} {
		iron.addTorus(mrspV3(cx+sx*(panW*0.5+0.025), cy+panH*0.72, cz), 0.032, 0.008, 10, 6, "z")
	}
}

func mrspAddCauldron(iron, stew *mrspBuilder, bottomCenter math3d.Vec3, radius, height float64) {
	cx, by, cz := float64(bottomCenter.X), float64(bottomCenter.Y), float64(bottomCenter.Z)

	// Lathe profile: [radius, y-offset from bottomCenter].
	profile := [][2]float64{
		{0.001, 0.0},
		{radius * 0.56, height * 0.06},
		{radius * 0.92, height * 0.28},
		{radius * 1.00, height * 0.52},
		{radius * 0.94, height * 0.76},
		{radius * 0.80, height * 0.90},
		{radius * 0.92, height * 0.98},
		{radius * 0.86, height * 1.00},
		{radius * 0.74, height * 0.88},
	}
	iron.addLathe(mrspV3(cx, by, cz), profile, 18)

	// Equatorial cast-iron reinforcement band.
	iron.addTorus(mrspV3(cx, by+height*0.52, cz), radius*1.01, radius*0.045, 18, 6, "y")

	// Three stubby cast-iron cauldron feet on the underside.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3)
		fx := cx + math.Cos(ang)*radius*0.52
		fz := cz + math.Sin(ang)*radius*0.52
		iron.addCylinder(mrspV3(fx, by+height*0.08, fz), mrspV3(fx*1.02-cx*0.02, by-height*0.12, fz*1.02-cz*0.02), radius*0.09, radius*0.055, 7, true, true)
	}

	// Arched iron bail handle rising over the cauldron rim.
	bailR := radius * 0.86
	bailCenterY := by + height*0.95
	bailSegs := 14
	for i := 0; i < bailSegs; i++ {
		a0 := (float64(i) / float64(bailSegs)) * math.Pi
		a1 := (float64(i+1) / float64(bailSegs)) * math.Pi
		p0 := mrspV3(cx+math.Cos(a0)*bailR, bailCenterY+math.Sin(a0)*bailR*0.84, cz)
		p1 := mrspV3(cx+math.Cos(a1)*bailR, bailCenterY+math.Sin(a1)*bailR*0.84, cz)
		iron.addCylinder(p0, p1, radius*0.045, radius*0.045, 7, true, true)
	}
	// Side ear lugs where the bail attaches.
	for _, sx := range []float64{-1, 1} {
		iron.addTorus(mrspV3(cx+sx*bailR, bailCenterY, cz), radius*0.10, radius*0.032, 10, 6, "z")
	}

	// Simmering stew surface inside the cauldron.
	stew.addCylinder(mrspV3(cx, by+height*0.80, cz), mrspV3(cx, by+height*0.84, cz), radius*0.74, radius*0.74, 16, false, true)
}

func mrspAddChain(iron *mrspBuilder, p0, p1 math3d.Vec3, linkLen, linkW, wireR float64) {
	diff := mrspSub(p1, p0)
	dist := mrspLen(diff)
	if dist < 1e-4 {
		return
	}
	step := linkLen * 0.72
	count := int(math.Ceil(dist / step))
	if count < 1 {
		count = 1
	}
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		c := mrspV3(
			float64(p0.X)+float64(diff.X)*t,
			float64(p0.Y)+float64(diff.Y)*t,
			float64(p0.Z)+float64(diff.Z)*t,
		)
		axis := "z"
		if i%2 == 1 {
			axis = "x"
		}
		iron.addTorus(c, linkW, wireR, 10, 6, axis)
	}
}

// ---------------------------------------------------------------------------
// Procedural Mesh Builder Primitives (mrsp*)
// ---------------------------------------------------------------------------

type mrspBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mrspBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mrspBuilder) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mrspNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mrspBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mrspBuilder) addQuad(i0, i1, i2, i3 uint32) {
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mrspBuilder) addBox(center, size math3d.Vec3, rotY float64) {
	hx, hy, hz := float64(size.X)*0.5, float64(size.Y)*0.5, float64(size.Z)*0.5
	cy, sy := math.Cos(rotY), math.Sin(rotY)

	xform := func(x, y, z float64) math3d.Vec3 {
		rx := x*cy + z*sy
		rz := -x*sy + z*cy
		return mrspV3(float64(center.X)+rx, float64(center.Y)+y, float64(center.Z)+rz)
	}
	xformN := func(nx, ny, nz float64) math3d.Vec3 {
		rx := nx*cy + nz*sy
		rz := -nx*sy + nz*cy
		return mrspNormalize(mrspV3(rx, ny, rz))
	}

	type face struct {
		n math3d.Vec3
		c [4][3]float64
	}
	faces := []face{
		{xformN(0, 0, 1), [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{xformN(0, 0, -1), [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{xformN(1, 0, 0), [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{xformN(-1, 0, 0), [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{xformN(0, 1, 0), [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{xformN(0, -1, 0), [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for k := 0; k < 4; k++ {
			ids[k] = b.addVert(xform(f.c[k][0], f.c[k][1], f.c[k][2]), f.n, uvs[k][0], uvs[k][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mrspBuilder) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mrspSub(p1, p0)
	length := mrspLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mrspNormalize(axis)
	u, v := mrspBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mrspAdd(mrspScale(u, float32(ca)), mrspScale(v, float32(sa)))
		n := mrspNormalize(mrspAdd(radial, mrspScale(dir, float32(slope))))

		pos0 := mrspAdd(p0, mrspScale(radial, float32(r0)))
		pos1 := mrspAdd(p1, mrspScale(radial, float32(r1)))
		ring0[i] = b.addVert(pos0, n, float32(t), 0)
		ring1[i] = b.addVert(pos1, n, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mrspScale(dir, -1)
		c0 := b.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrspAdd(mrspScale(u, float32(ca)), mrspScale(v, float32(sa)))
			capVerts[i] = b.addVert(mrspAdd(p0, mrspScale(radial, float32(r0))), n0, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			b.addTri(c0, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		c1 := b.addVert(p1, dir, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrspAdd(mrspScale(u, float32(ca)), mrspScale(v, float32(sa)))
			capVerts[i] = b.addVert(mrspAdd(p1, mrspScale(radial, float32(r1))), dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			b.addTri(c1, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func (b *mrspBuilder) addEllipsoid(center math3d.Vec3, rx, ry, rz float64, latSegs, lonSegs int, rotX, rotY, rotZ, noiseAmp float64, rng *rand.Rand) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	phaseA := 0.0
	phaseB := 0.0
	if rng != nil && noiseAmp > 0 {
		phaseA = rng.Float64() * 2 * math.Pi
		phaseB = rng.Float64() * 2 * math.Pi
	}

	cx, sx := math.Cos(rotX), math.Sin(rotX)
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	cz, sz := math.Cos(rotZ), math.Sin(rotZ)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Z -> X -> Y rotation.
		x1 := x*cz - y*sz
		y1 := x*sz + y*cz
		z1 := z

		y2 := y1*cx - z1*sx
		z2 := y1*sx + z1*cx
		x2 := x1

		x3 := x2*cy + z2*sy
		z3 := -x2*sy + z2*cy
		return mrspV3(x3, y2, z3)
	}

	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			scale := 1.0
			if noiseAmp > 0 {
				scale += noiseAmp * (0.6*math.Sin(3*theta+phaseA)*cp + 0.4*math.Cos(2*phi+phaseB))
			}
			lx := cp * ct * rx * scale
			ly := sp * ry * scale
			lz := cp * st * rz * scale

			p := mrspAdd(center, rot(lx, ly, lz))
			n := mrspNormalize(rot(cp*ct/math.Max(1e-4, rx), sp/math.Max(1e-4, ry), cp*st/math.Max(1e-4, rz)))
			grid[i][j] = b.addVert(p, n, float32(u), float32(v))
		}
	}

	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			b.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (b *mrspBuilder) addTorus(center math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			r := majorR + minorR*cp
			// Local torus lies in XZ plane with Y as symmetry axis.
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st

			var pOff, n math3d.Vec3
			switch axis {
			case "x":
				pOff = mrspV3(ly, lx, lz)
				n = mrspV3(ny, nx, nz)
			case "z":
				pOff = mrspV3(lx, lz, ly)
				n = mrspV3(nx, nz, ny)
			default: // "y"
				pOff = mrspV3(lx, ly, lz)
				n = mrspV3(nx, ny, nz)
			}
			grid[i][j] = b.addVert(mrspAdd(center, pOff), n, float32(u), float32(v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			b.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (b *mrspBuilder) addLathe(center math3d.Vec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	rows := len(profile)
	grid := make([][]uint32, rows)
	for r := 0; r < rows; r++ {
		rad, y := profile[r][0], profile[r][1]
		// Estimate radial/vertical tangent along profile for smooth outward normal.
		var dr, dy float64
		switch {
		case r == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case r == rows-1:
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		default:
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-6 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}

		v := float32(r) / float32(rows-1)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mrspV3(float64(center.X)+rad*ca, float64(center.Y)+y, float64(center.Z)+rad*sa)
			n := mrspV3(nr*ca, ny, nr*sa)
			grid[r][s] = b.addVert(p, n, float32(u), v)
		}
	}
	for r := 0; r < rows-1; r++ {
		for s := 0; s < segs; s++ {
			b.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
}

func (b *mrspBuilder) addFlameTongue(base math3d.Vec3, height, width, leanX, leanZ, twist float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	levels := 6
	grid := make([][]uint32, levels+1)
	for l := 0; l <= levels; l++ {
		t := float64(l) / float64(levels)
		// Teardrop flame envelope: swells near bottom, tapers to sharp tip.
		r := width * 0.5 * math.Sin(math.Pow(1.0-t, 0.72)*math.Pi)
		if l == 0 {
			r = width * 0.24
		}
		if l == levels {
			r = 0.002
		}
		sway := math.Sin(t*math.Pi*1.5) * 0.35
		cx := float64(base.X) + leanX*t*t + sway*width*0.35
		cy := float64(base.Y) + height*t
		cz := float64(base.Z) + leanZ*t*t - sway*width*0.25

		grid[l] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u*2*math.Pi + twist*t
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mrspV3(cx+r*ca, cy, cz+r*sa)
			n := mrspNormalize(mrspV3(ca, 0.35*t, sa))
			grid[l][s] = b.addVert(p, n, float32(u), float32(t))
		}
	}
	for l := 0; l < levels; l++ {
		for s := 0; s < segs; s++ {
			b.addQuad(grid[l][s], grid[l+1][s], grid[l+1][s+1], grid[l][s+1])
		}
	}
}

// ---------------------------------------------------------------------------
// GLB Writing & Math Helpers (mrsp*)
// ---------------------------------------------------------------------------

func mrspWriteGLB(outPath string, opts mrspOptions) (mrspReport, error) {
	built, rep, err := mrspBuild(opts)
	if err != nil {
		return mrspReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrspReport{}, fmt.Errorf("gen mesh roastspit: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrspReport{}, err
	}
	if err := mrspWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrspReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mrspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshroastspit-*.tmp")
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

func mrspV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mrspCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mrspAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mrspSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mrspScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mrspCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrspLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mrspNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mrspLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mrspBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u = mrspNormalize(mrspCross(ref, dir))
	v = mrspNormalize(mrspCross(dir, u))
	return u, v
}
