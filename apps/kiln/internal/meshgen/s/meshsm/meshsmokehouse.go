package meshsm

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
	msmkDefaultStyle = "timber"
	msmkDefaultOpen  = 0.25
	msmkDefaultLit   = true
	msmkDefaultSeed  = int64(1)
)

const (
	msmkMatCedar = iota
	msmkMatStone
	msmkMatBrick
	msmkMatShingle
	msmkMatIron
	msmkMatFirewood
	msmkMatMeat
	msmkMatBrass
	msmkMatEmber
	msmkMatCount
)

var MeshsmokehouseCommand = &clikit.Command{
	Name:    "meshsmokehouse",
	Summary: "Generate procedural 3D smokehouse GLBs (timber, stone)",
	Define: func(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
		run := msmkDefine(a, fs)
		style := fs.Lookup("style")
		style.Usage = "smokehouse `style`: timber or stone; kiln gen mesh grill -style offset-smoker makes a barrel smoker"
		return func(args []string) error {
			if s := strings.ToLower(strings.TrimSpace(style.Value.String())); s != "timber" && s != "stone" {
				return clikit.Usagef("-style must be timber or stone, got %q; kiln gen mesh grill -style offset-smoker makes the barrel style it had", s)
			}
			return run(args)
		}
	},
}

// BarrelSmokerCommand builds the offset-smoker style of kiln gen mesh grill, the model kiln gen mesh smokehouse -style barrel made before it moved there.
var BarrelSmokerCommand = &clikit.Command{
	Name:   "meshgrill",
	Define: msmkDefine,
}

type msmkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type msmkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msmkResult struct {
	clikit.Result
	msmkReport
}

func msmkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msmkDefaultStyle, "smokehouse `style`: timber, stone, or barrel")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall structure `height` in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", msmkDefaultOpen, "door or lid `open` fraction (0.0 closed to 1.0 wide open)")
	fs.BoolVar(&lit, "lit", msmkDefaultLit, "include glowing firebox embers")
	fs.Int64Var(&seed, "seed", msmkDefaultSeed, "deterministic PRNG `seed` for wood, stone, and meat placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	kind := strings.TrimPrefix(fs.Name(), "kiln ") // the generator that has these styles
	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("%s takes no positional arguments, got %d", kind, len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("%s needs -o <output.glb>", kind)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msmkValidStyle(style) {
			return clikit.Usagef("-style must be timber, stone, or barrel, got %q", style)
		}

		if !msmkIsFinite(width) || width < 0 || width > 12.0 {
			return clikit.Usagef("-width must be finite and in [0, 12], got %v", width)
		}
		if !msmkIsFinite(depth) || depth < 0 || depth > 12.0 {
			return clikit.Usagef("-depth must be finite and in [0, 12], got %v", depth)
		}
		if !msmkIsFinite(height) || height < 0 || height > 12.0 {
			return clikit.Usagef("-height must be finite and in [0, 12], got %v", height)
		}
		if !msmkIsFinite(openAmt) || openAmt < 0 || openAmt > 1.0 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openAmt)
		}

		defW, defD, defH := msmkStyleDefaults(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := msmkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msmkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msmkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsmokehouse"},
			msmkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msmkValidStyle(style string) bool {
	switch style {
	case "timber", "stone", "barrel":
		return true
	default:
		return false
	}
}

func msmkStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "stone":
		return 2.0, 2.0, 3.2
	case "barrel":
		return 1.75, 0.95, 1.65
	default:
		return 2.2, 2.0, 2.85
	}
}

func msmkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msmkWriteGLB(outPath string, opts msmkOptions) (msmkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msmkReport{}, errors.New("gen mesh smokehouse: output path is required")
	}

	built, rep, err := msmkBuild(opts)
	if err != nil {
		return msmkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msmkReport{}, fmt.Errorf("gen mesh smokehouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msmkReport{}, fmt.Errorf("gen mesh smokehouse: mkdir: %w", err)
	}
	if err := msmkWriteFileAtomic(outPath, glbBytes); err != nil {
		return msmkReport{}, fmt.Errorf("gen mesh smokehouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msmkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsmokehouse-*.tmp")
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

func msmkBuild(opts msmkOptions) (*scenemodel.Built, msmkReport, error) {
	var subs [msmkMatCount]*msmkSubmesh
	for i := range subs {
		subs[i] = &msmkSubmesh{}
	}

	defW, defD, defH := msmkStyleDefaults(opts.Style)
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}
	opts.Width = w
	opts.Depth = d
	opts.Height = h

	rng := msmkNewRNG(opts.Seed ^ msmkHashString(opts.Style))

	switch opts.Style {
	case "timber":
		msmkBuildTimber(subs, opts, rng)
	case "stone":
		msmkBuildStone(subs, opts, rng)
	case "barrel":
		msmkBuildBarrel(subs, opts, rng)
	default:
		return nil, msmkReport{}, fmt.Errorf("gen mesh smokehouse: unsupported style %q", opts.Style)
	}

	// Ground cleanly on Y=0.
	bMin, _ := msmkCombinedBounds(subs[:]...)
	shiftY := -bMin[1]
	for _, sm := range subs {
		sm.translateY(shiftY)
	}

	mats := msmkBuildMaterials(opts)
	parts := make([]scenemodel.Part, 0, msmkMatCount)
	matNames := make([]string, 0, msmkMatCount)
	for i, sm := range subs {
		if len(sm.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("smokehouse")
	if err := root.AddChild(node); err != nil {
		return nil, msmkReport{}, fmt.Errorf("gen mesh smokehouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"smokehouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "smokehouse",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := msmkCombinedBounds(subs[:]...)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := msmkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msmkCleanVec3(bMin),
		BoundsMax: msmkCleanVec3(bMax),
	}
	return built, rep, nil
}

func msmkBuildMaterials(opts msmkOptions) [msmkMatCount]scenemodel.Material {
	cedarColor := math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.14, W: 1.0}
	if opts.Style == "stone" {
		cedarColor = math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.13, W: 1.0}
	}
	ironColor := math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0}
	ironRough := float32(0.44)
	if opts.Style == "barrel" {
		ironColor = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0}
		ironRough = 0.38
	}

	return [msmkMatCount]scenemodel.Material{
		msmkMatCedar: {
			Name:      "smokehouse_cedar",
			BaseColor: cedarColor,
			Roughness: 0.87,
			Metallic:  0.02,
		},
		msmkMatStone: {
			Name:      "smokehouse_stone",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.44, Z: 0.41, W: 1.0},
			Roughness: 0.90,
			Metallic:  0.03,
		},
		msmkMatBrick: {
			Name:      "smokehouse_brick",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.27, Z: 0.19, W: 1.0},
			Roughness: 0.85,
			Metallic:  0.03,
		},
		msmkMatShingle: {
			Name:      "smokehouse_shingle",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.16, W: 1.0},
			Roughness: 0.89,
			Metallic:  0.04,
		},
		msmkMatIron: {
			Name:      "smokehouse_iron",
			BaseColor: ironColor,
			Roughness: ironRough,
			Metallic:  0.86,
		},
		msmkMatFirewood: {
			Name:      "smokehouse_firewood",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.38, Z: 0.22, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.02,
		},
		msmkMatMeat: {
			Name:      "smokehouse_cured_meat",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.22, Z: 0.14, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.03,
		},
		msmkMatBrass: {
			Name:      "smokehouse_brass",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.63, Z: 0.32, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.88,
		},
		msmkMatEmber: {
			Name:      "smokehouse_ember",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.36, Z: 0.07, W: 1.0},
			Roughness: 0.35,
			Metallic:  0.02,
			Emissive:  math3d.Vec3{X: 2.8, Y: 0.85, Z: 0.12},
		},
	}
}

// ---------------------------------------------------------------------------
// Style 1: timber — Rustic board-and-batten cedar homestead smokehouse shed
// ---------------------------------------------------------------------------

func msmkBuildTimber(subs [msmkMatCount]*msmkSubmesh, opts msmkOptions, rng *msmkRNG) {
	cedar := subs[msmkMatCedar]
	stone := subs[msmkMatStone]
	brick := subs[msmkMatBrick]
	shingle := subs[msmkMatShingle]
	iron := subs[msmkMatIron]
	wood := subs[msmkMatFirewood]
	meat := subs[msmkMatMeat]
	ember := subs[msmkMatEmber]

	// Reserve footprint portions: shed body centered slightly left to balance exterior firebox & woodpile.
	shedW := opts.Width * 0.68
	shedD := opts.Depth * 0.86
	pierH := opts.Height * 0.08
	if pierH < 0.14 {
		pierH = 0.14
	}
	wallH := opts.Height * 0.54
	gableH := opts.Height * 0.26
	cupolaH := opts.Height * 0.12

	floorY := pierH
	eaveY := floorY + wallH
	ridgeY := eaveY + gableH
	wallT := 0.075
	halfW := shedW * 0.5
	halfD := shedD * 0.5

	// 1. Stone corner piers + mid-span piers + front entry flagstone step.
	pierW := math.Max(0.24, shedW*0.16)
	pierXs := []float64{-halfW + pierW*0.42, halfW - pierW*0.42}
	if shedW > 2.2 {
		pierXs = []float64{-halfW + pierW*0.42, 0, halfW - pierW*0.42}
	}
	pierZs := []float64{-halfD + pierW*0.42, halfD - pierW*0.42}
	for _, px := range pierXs {
		for _, pz := range pierZs {
			jw := 1.0 + rng.signed()*0.06
			jd := 1.0 + rng.signed()*0.06
			stone.addBox(msmkV(px, pierH*0.5, pz), msmkV(pierW*jw, pierH, pierW*jd))
			stone.addBox(msmkV(px, pierH*0.18, pz), msmkV(pierW*1.12, pierH*0.36, pierW*1.12))
		}
	}
	// Front flagstone doorstep.
	doorW := math.Min(shedW*0.48, 0.92)
	doorH := math.Min(wallH*0.84, 1.85)
	stone.addBox(msmkV(0, pierH*0.42, halfD+0.20), msmkV(doorW+0.28, pierH*0.84, 0.36))

	// 2. Heavy timber sill beams and plank floor deck.
	sillH := 0.09
	cedar.addBox(msmkV(0, floorY+sillH*0.5, -halfD+0.05), msmkV(shedW, sillH, 0.10))
	cedar.addBox(msmkV(0, floorY+sillH*0.5, halfD-0.05), msmkV(shedW, sillH, 0.10))
	cedar.addBox(msmkV(-halfW+0.05, floorY+sillH*0.5, 0), msmkV(0.10, sillH, shedD))
	cedar.addBox(msmkV(halfW-0.05, floorY+sillH*0.5, 0), msmkV(0.10, sillH, shedD))
	deckY := floorY + sillH
	cedar.addBox(msmkV(0, deckY+0.025, 0), msmkV(shedW-0.04, 0.05, shedD-0.04))

	// 3. Board-and-batten walls (back, left, right, front with door cutout).
	baseWallY := deckY + 0.05
	netWallH := eaveY - baseWallY

	// Back wall (-Z)
	msmkAddBoardAndBattenWallZ(cedar, 0, baseWallY, -halfD+wallT*0.5, shedW, netWallH, wallT, -1, rng)
	// Left wall (-X)
	msmkAddBoardAndBattenWallX(cedar, -halfW+wallT*0.5, baseWallY, 0, shedD-wallT*2, netWallH, wallT, -1, rng)
	// Right wall (+X)
	msmkAddBoardAndBattenWallX(cedar, halfW-wallT*0.5, baseWallY, 0, shedD-wallT*2, netWallH, wallT, 1, rng)

	// Front wall (+Z) split around doorway.
	sideW := (shedW - doorW) * 0.5
	if sideW > 0.04 {
		msmkAddBoardAndBattenWallZ(cedar, -halfW+sideW*0.5, baseWallY, halfD-wallT*0.5, sideW, netWallH, wallT, 1, rng)
		msmkAddBoardAndBattenWallZ(cedar, halfW-sideW*0.5, baseWallY, halfD-wallT*0.5, sideW, netWallH, wallT, 1, rng)
	}
	lintelH := netWallH - doorH
	if lintelH > 0.04 {
		msmkAddBoardAndBattenWallZ(cedar, 0, baseWallY+doorH, halfD-wallT*0.5, doorW, lintelH, wallT, 1, rng)
	}

	// Door frame jambs & lintel trim.
	frameT := 0.06
	cedar.addBox(msmkV(-doorW*0.5-frameT*0.35, baseWallY+doorH*0.5, halfD+0.01), msmkV(frameT, doorH, wallT+0.04))
	cedar.addBox(msmkV(doorW*0.5+frameT*0.35, baseWallY+doorH*0.5, halfD+0.01), msmkV(frameT, doorH, wallT+0.04))
	cedar.addBox(msmkV(0, baseWallY+doorH+frameT*0.45, halfD+0.015), msmkV(doorW+frameT*2.2, frameT*1.1, wallT+0.05))

	// Corner trim posts.
	postW := 0.085
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cedar.addBox(msmkV(sx*(halfW-postW*0.35), baseWallY+netWallH*0.5, sz*(halfD-postW*0.35)),
				msmkV(postW, netWallH+0.04, postW))
		}
	}

	// Gable triangular walls (front & back).
	msmkAddGablePlanks(cedar, halfD-wallT*0.5, eaveY, shedW, gableH, wallT, rng)
	msmkAddGablePlanks(cedar, -halfD+wallT*0.5, eaveY, shedW, gableH, wallT, rng)

	// 4. Steep wood-shingle gable roof with overhanging eaves and layered shingle courses.
	overhangX := 0.24
	overhangZ := 0.22
	roofSpanX := halfW + overhangX
	roofLenZ := shedD + overhangZ*2
	slopeLen := math.Hypot(roofSpanX, gableH+0.06)
	slopeAngle := math.Atan2(gableH+0.06, roofSpanX)

	// Roof sheathing boards + ridge beam + exposed rafters.
	cedar.addBox(msmkV(0, ridgeY-0.02, 0), msmkV(0.09, 0.12, roofLenZ))
	rafterCount := 5
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rz := -roofLenZ*0.47 + t*roofLenZ*0.94
		for _, side := range []float64{-1, 1} {
			midX := side * roofSpanX * 0.5
			midY := eaveY + (gableH+0.06)*0.5 - 0.06
			cedar.addBoxRotZ(msmkV(midX, midY, rz), msmkV(slopeLen, 0.07, 0.05), msmkV(midX, midY, rz), -side*slopeAngle)
		}
	}

	// Layered shingle courses on left and right slopes.
	courses := 7
	courseLen := slopeLen / float64(courses)
	for _, side := range []float64{-1, 1} {
		// Under-sheathing panel.
		midX := side * roofSpanX * 0.5
		midY := eaveY + (gableH+0.06)*0.5
		cedar.addBoxRotZ(msmkV(midX, midY, 0), msmkV(slopeLen, 0.04, roofLenZ), msmkV(midX, midY, 0), -side*slopeAngle)

		for c := 0; c < courses; c++ {
			frac := (float64(c) + 0.5) / float64(courses)
			cx := side * roofSpanX * (1.0 - frac)
			cy := eaveY + (gableH+0.06)*frac + 0.035 + float64(c%2)*0.004
			shingle.addBoxRotZ(msmkV(cx, cy, 0), msmkV(courseLen*1.12, 0.032, roofLenZ+0.02),
				msmkV(cx, cy, 0), -side*(slopeAngle-0.04))
		}
	}
	// Ridge cap shingles.
	shingle.addBox(msmkV(0, ridgeY+0.08, 0), msmkV(0.18, 0.06, roofLenZ+0.04))

	// 5. Louvered smoke vent cupola centered on the roof ridge.
	cupW := math.Max(0.40, shedW*0.30)
	cupD := math.Max(0.40, shedD*0.26)
	cupBaseY := ridgeY - 0.04
	cupTopY := cupBaseY + cupolaH*0.72
	// Base skirt straddling ridge.
	cedar.addBox(msmkV(0, cupBaseY+0.08, 0), msmkV(cupW, 0.22, cupD))
	// 4 cupola corner posts.
	cp := 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cedar.addBox(msmkV(sx*(cupW*0.5-cp*0.5), (cupBaseY+cupTopY)*0.5, sz*(cupD*0.5-cp*0.5)),
				msmkV(cp, cupTopY-cupBaseY, cp))
		}
	}
	// Angled smoke-vent louver slats on all 4 sides.
	louverCount := 4
	louverSpan := (cupTopY - cupBaseY - 0.18)
	for i := 0; i < louverCount; i++ {
		ly := cupBaseY + 0.16 + (float64(i)+0.5)*louverSpan/float64(louverCount)
		// Front & back louvers.
		cedar.addBoxRotX(msmkV(0, ly, cupD*0.5-0.02), msmkV(cupW-cp*1.5, 0.018, 0.055), msmkV(0, ly, cupD*0.5-0.02), 0.45)
		cedar.addBoxRotX(msmkV(0, ly, -cupD*0.5+0.02), msmkV(cupW-cp*1.5, 0.018, 0.055), msmkV(0, ly, -cupD*0.5+0.02), -0.45)
		// Left & right louvers.
		cedar.addBoxRotZ(msmkV(-cupW*0.5+0.02, ly, 0), msmkV(0.055, 0.018, cupD-cp*1.5), msmkV(-cupW*0.5+0.02, ly, 0), 0.45)
		cedar.addBoxRotZ(msmkV(cupW*0.5-0.02, ly, 0), msmkV(0.055, 0.018, cupD-cp*1.5), msmkV(cupW*0.5-0.02, ly, 0), -0.45)
	}
	// Cupola pyramid roof + iron finial.
	shingle.addPyramid(0, cupTopY, 0, cupW+0.16, cupD+0.16, 0.04, 0.04, cupolaH*0.42)
	iron.addCylinder(msmkV(0, cupTopY+cupolaH*0.38, 0), msmkV(0, cupTopY+cupolaH*0.58, 0), 0.018, 0.008, 8, true, true)
	iron.addEllipsoid(msmkV(0, cupTopY+cupolaH*0.58, 0), 0.028, 0.028, 0.028, 8, 6)

	// 6. Iron-hinged plank door (pivots outward around left hinge via -open).
	hingePivot := msmkV(-doorW*0.5, baseWallY, halfD)
	doorAngle := -opts.Open * 1.45 // swings outward toward -X/+Z
	doorPlanks := 4
	pw := (doorW - 0.02) / float64(doorPlanks)
	for i := 0; i < doorPlanks; i++ {
		px := -doorW*0.5 + 0.01 + (float64(i)+0.5)*pw
		cedar.addBoxRotY(msmkV(px, baseWallY+doorH*0.5, halfD-0.015),
			msmkV(pw-0.008, doorH-0.02, 0.042), hingePivot, doorAngle)
	}
	// Horizontal Z-brace battens on door.
	for _, fy := range []float64{0.20, 0.80} {
		cedar.addBoxRotY(msmkV(0, baseWallY+doorH*fy, halfD+0.015),
			msmkV(doorW-0.06, 0.09, 0.028), hingePivot, doorAngle)
	}
	// Forged iron strap hinges + ring pull handle.
	for _, fy := range []float64{0.22, 0.78} {
		hy := baseWallY + doorH*fy
		iron.addBoxRotY(msmkV(-doorW*0.5+doorW*0.32, hy, halfD+0.032),
			msmkV(doorW*0.60, 0.048, 0.016), hingePivot, doorAngle)
		iron.addCylinder(msmkV(-doorW*0.5, hy-0.04, halfD+0.025),
			msmkV(-doorW*0.5, hy+0.04, halfD+0.025), 0.016, 0.016, 8, true, true)
	}
	// Door iron latch handle.
	iron.addBoxRotY(msmkV(doorW*0.36, baseWallY+doorH*0.48, halfD+0.035),
		msmkV(0.05, 0.14, 0.022), hingePivot, doorAngle)
	iron.addBoxRotY(msmkV(doorW*0.36, baseWallY+doorH*0.48, halfD+0.065),
		msmkV(0.025, 0.09, 0.045), hingePivot, doorAngle)

	// 7. Interior meat-curing racks with hanging cured hams & sausage links.
	msmkAddInteriorMeatRacks(cedar, iron, meat, 0, baseWallY+netWallH*0.55, 0, shedW-0.28, shedD-0.36, rng)
	// Interior smoke baffle plate above flue entry.
	iron.addBox(msmkV(halfW*0.35, baseWallY+0.34, 0), msmkV(0.40, 0.02, 0.44))

	// 8. Exterior stone firebox stove on +X side with brick arch, iron door, flue pipe & embers.
	fbW := math.Max(0.46, opts.Width*0.24)
	fbD := math.Max(0.56, shedD*0.38)
	fbH := math.Max(0.54, wallH*0.38)
	fbX := halfW + fbW*0.5 + 0.14
	fbZ := 0.0

	// Stone firebox enclosure walls (left, right, back, top).
	fbWall := 0.09
	stone.addBox(msmkV(fbX, fbH*0.10, fbZ), msmkV(fbW+0.08, fbH*0.20, fbD+0.08))
	stone.addBox(msmkV(fbX-fbW*0.5+fbWall*0.5, fbH*0.55, fbZ), msmkV(fbWall, fbH*0.90, fbD))
	stone.addBox(msmkV(fbX+fbW*0.5-fbWall*0.5, fbH*0.55, fbZ), msmkV(fbWall, fbH*0.90, fbD))
	stone.addBox(msmkV(fbX, fbH*0.55, fbZ-fbD*0.5+fbWall*0.5), msmkV(fbW, fbH*0.90, fbWall))
	stone.addBox(msmkV(fbX, fbH-0.05, fbZ), msmkV(fbW+0.06, 0.10, fbD+0.06))
	// Brick lintel & front surround around firemouth (+Z face).
	brick.addBox(msmkV(fbX, fbH*0.76, fbZ+fbD*0.5-0.04), msmkV(fbW*0.72, 0.10, 0.09))
	brick.addBox(msmkV(fbX-fbW*0.30, fbH*0.44, fbZ+fbD*0.5-0.04), msmkV(0.09, fbH*0.56, 0.09))
	brick.addBox(msmkV(fbX+fbW*0.30, fbH*0.44, fbZ+fbD*0.5-0.04), msmkV(0.09, fbH*0.56, 0.09))
	// Cast-iron firebox door slightly ajar with draft vent.
	fbPivot := msmkV(fbX-fbW*0.24, fbH*0.42, fbZ+fbD*0.5)
	fbOpen := -0.35 - opts.Open*0.55
	iron.addBoxRotY(msmkV(fbX, fbH*0.42, fbZ+fbD*0.5+0.015), msmkV(fbW*0.48, fbH*0.44, 0.025), fbPivot, fbOpen)
	iron.addBoxRotY(msmkV(fbX+fbW*0.16, fbH*0.42, fbZ+fbD*0.5+0.04), msmkV(0.025, 0.08, 0.03), fbPivot, fbOpen)

	// Firebox grate & glowing embers (when -lit=true).
	for g := -2; g <= 2; g++ {
		gx := fbX + float64(g)*fbW*0.11
		iron.addBox(msmkV(gx, fbH*0.24, fbZ+0.04), msmkV(0.02, 0.02, fbD*0.65))
	}
	msmkAddEmberBed(ember, iron, wood, fbX, fbH*0.28, fbZ+0.04, fbW*0.44, fbD*0.45, opts.Lit, rng)

	// Sheet-iron flue pipe rising from firebox top and elbowing into shed wall.
	flueR := 0.075
	flueTopY := math.Max(fbH+0.32, baseWallY+0.26)
	iron.addCylinder(msmkV(fbX, fbH-0.02, fbZ), msmkV(fbX, flueTopY, fbZ), flueR, flueR, 12, false, true)
	iron.addCylinder(msmkV(fbX, flueTopY, fbZ), msmkV(halfW-0.05, flueTopY, fbZ), flueR, flueR, 12, true, true)
	// Flue elbow joint & wall collar.
	iron.addEllipsoid(msmkV(fbX, flueTopY, fbZ), flueR*1.08, flueR*1.08, flueR*1.08, 10, 8)
	iron.addCylinder(msmkV(halfW-0.01, flueTopY, fbZ), msmkV(halfW+0.05, flueTopY, fbZ), flueR*1.32, flueR*1.32, 12, true, true)

	// 9. Stacked split hickory firewood rack along the left exterior wall (-X).
	rackX := -halfW - 0.24
	msmkAddFirewoodStack(cedar, wood, rackX, 0, 0, 0.34, shedD*0.66, 0.68, true, rng)
}

// ---------------------------------------------------------------------------
// Style 2: stone — Medieval European mortared fieldstone & brick smokehouse tower
// ---------------------------------------------------------------------------

func msmkBuildStone(subs [msmkMatCount]*msmkSubmesh, opts msmkOptions, rng *msmkRNG) {
	cedar := subs[msmkMatCedar]
	stone := subs[msmkMatStone]
	brick := subs[msmkMatBrick]
	iron := subs[msmkMatIron]
	wood := subs[msmkMatFirewood]
	meat := subs[msmkMatMeat]
	ember := subs[msmkMatEmber]

	towerW := opts.Width * 0.78
	towerD := opts.Depth * 0.80
	plinthH := opts.Height * 0.08
	bodyH := opts.Height * 0.60
	roofH := opts.Height * 0.19
	chimneyH := opts.Height * 0.13

	wallT := 0.22
	halfW := towerW * 0.5
	halfD := towerD * 0.5
	eaveY := plinthH + bodyH

	// 1. Stepped mortared fieldstone foundation plinth.
	stone.addBox(msmkV(0, plinthH*0.5, 0), msmkV(towerW+0.20, plinthH, towerD+0.20))
	stone.addBox(msmkV(0, plinthH*0.25, 0), msmkV(towerW+0.30, plinthH*0.5, towerD+0.30))

	// 2. Tower masonry walls (back, left, right, and front with lower firebox + upper curing door openings).
	// Back wall (-Z)
	stone.addBox(msmkV(0, plinthH+bodyH*0.5, -halfD+wallT*0.5), msmkV(towerW, bodyH, wallT))
	// Left & right walls (-X, +X)
	stone.addBox(msmkV(-halfW+wallT*0.5, plinthH+bodyH*0.5, 0), msmkV(wallT, bodyH, towerD-wallT*2))
	stone.addBox(msmkV(halfW-wallT*0.5, plinthH+bodyH*0.5, 0), msmkV(wallT, bodyH, towerD-wallT*2))

	// Interior floor slab separating lower firebox from upper curing chamber (with smoke flue hole).
	midDeckY := plinthH + bodyH*0.36
	stone.addBox(msmkV(-towerW*0.24, midDeckY, 0), msmkV(towerW*0.32, 0.10, towerD-wallT*2))
	stone.addBox(msmkV(towerW*0.24, midDeckY, 0), msmkV(towerW*0.32, 0.10, towerD-wallT*2))
	stone.addBox(msmkV(0, midDeckY, -towerD*0.26), msmkV(towerW*0.24, 0.10, towerD*0.28))
	stone.addBox(msmkV(0, midDeckY, towerD*0.26), msmkV(towerW*0.24, 0.10, towerD*0.28))

	// Front wall (+Z) openings:
	fbOpenW := math.Min(towerW*0.38, 0.62)
	fbOpenH := bodyH * 0.28
	upOpenW := math.Min(towerW*0.44, 0.76)
	upOpenH := bodyH * 0.44
	upBaseY := midDeckY + 0.08

	// Lower front wall piers beside firebox opening.
	lowSideW := (towerW - fbOpenW) * 0.5
	stone.addBox(msmkV(-halfW+lowSideW*0.5, plinthH+fbOpenH*0.5, halfD-wallT*0.5), msmkV(lowSideW, fbOpenH, wallT))
	stone.addBox(msmkV(halfW-lowSideW*0.5, plinthH+fbOpenH*0.5, halfD-wallT*0.5), msmkV(lowSideW, fbOpenH, wallT))
	// Band between firebox and upper curing door.
	bandH := upBaseY - (plinthH + fbOpenH)
	if bandH > 0.02 {
		stone.addBox(msmkV(0, plinthH+fbOpenH+bandH*0.5, halfD-wallT*0.5), msmkV(towerW, bandH, wallT))
	}
	// Upper front wall piers beside curing door.
	upSideW := (towerW - upOpenW) * 0.5
	stone.addBox(msmkV(-halfW+upSideW*0.5, upBaseY+upOpenH*0.5, halfD-wallT*0.5), msmkV(upSideW, upOpenH, wallT))
	stone.addBox(msmkV(halfW-upSideW*0.5, upBaseY+upOpenH*0.5, halfD-wallT*0.5), msmkV(upSideW, upOpenH, wallT))
	// Top front lintel above upper door.
	topBandH := eaveY - (upBaseY + upOpenH)
	if topBandH > 0.02 {
		stone.addBox(msmkV(0, upBaseY+upOpenH+topBandH*0.5, halfD-wallT*0.5), msmkV(towerW, topBandH, wallT))
	}

	// 3. Staggered corner stone quoins & masonry relief courses.
	quoinRows := 8
	qh := bodyH / float64(quoinRows)
	for r := 0; r < quoinRows; r++ {
		qy := plinthH + (float64(r)+0.5)*qh
		longX := 0.24
		longZ := 0.14
		if r%2 == 1 {
			longX, longZ = longZ, longX
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				stone.addBox(msmkV(sx*(halfW-longX*0.42), qy, sz*(halfD-longZ*0.42)),
					msmkV(longX+0.03, qh*0.88, longZ+0.03))
			}
		}
	}

	// Brick belt course and corbeled cornice eaves.
	brick.addBox(msmkV(0, midDeckY, 0), msmkV(towerW+0.07, 0.09, towerD+0.07))
	brick.addBox(msmkV(0, eaveY-0.06, 0), msmkV(towerW+0.12, 0.10, towerD+0.12))
	stone.addBox(msmkV(0, eaveY+0.02, 0), msmkV(towerW+0.20, 0.08, towerD+0.20))

	// Iron tie-rod anchor plates on left and right masonry faces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.26, 0.26} {
			iron.addBox(msmkV(sx*(halfW+0.015), midDeckY+bodyH*0.25, sz*towerD), msmkV(0.03, 0.22, 0.04))
			iron.addBox(msmkV(sx*(halfW+0.015), midDeckY+bodyH*0.25, sz*towerD), msmkV(0.03, 0.04, 0.18))
		}
	}

	// 4. Lower arched brick firebox surround, ember grate & hinged iron firebox door.
	archR := fbOpenW * 0.5
	archCenterY := plinthH + fbOpenH - archR*0.45
	voussoirs := 7
	for i := 0; i < voussoirs; i++ {
		ang := math.Pi * (float64(i) + 0.5) / float64(voussoirs)
		vx := math.Cos(ang) * (archR + 0.055)
		vy := archCenterY + math.Sin(ang)*(archR+0.055)*0.65
		brick.addBoxRotZ(msmkV(vx, vy, halfD+0.01), msmkV(0.10, 0.13, 0.12), msmkV(vx, vy, halfD+0.01), ang-math.Pi*0.5)
	}
	// Brick jambs for firebox.
	brick.addBox(msmkV(-fbOpenW*0.5-0.05, plinthH+fbOpenH*0.42, halfD+0.01), msmkV(0.10, fbOpenH*0.84, 0.10))
	brick.addBox(msmkV(fbOpenW*0.5+0.05, plinthH+fbOpenH*0.42, halfD+0.01), msmkV(0.10, fbOpenH*0.84, 0.10))

	// Iron ember grate & glowing coals inside lower firebox.
	for g := -3; g <= 3; g++ {
		gx := float64(g) * (fbOpenW * 0.13)
		iron.addBox(msmkV(gx, plinthH+0.07, 0.12), msmkV(0.022, 0.022, towerD*0.55))
	}
	msmkAddEmberBed(ember, iron, wood, 0, plinthH+0.11, 0.16, fbOpenW*0.72, towerD*0.42, opts.Lit, rng)

	// Arched cast-iron firebox door (ajar).
	fbPivot := msmkV(-fbOpenW*0.5, plinthH, halfD+0.02)
	fbDoorAngle := -(0.22 + opts.Open*0.95)
	iron.addBoxRotY(msmkV(0, plinthH+fbOpenH*0.46, halfD+0.02), msmkV(fbOpenW-0.02, fbOpenH*0.88, 0.03), fbPivot, fbDoorAngle)
	iron.addBoxRotY(msmkV(fbOpenW*0.32, plinthH+fbOpenH*0.46, halfD+0.05), msmkV(0.03, 0.10, 0.04), fbPivot, fbDoorAngle)

	// 5. Upper curing chamber door (brick frame + iron-strapped timber door + interior meat racks).
	brick.addBox(msmkV(-upOpenW*0.5-0.05, upBaseY+upOpenH*0.5, halfD+0.01), msmkV(0.10, upOpenH, 0.10))
	brick.addBox(msmkV(upOpenW*0.5+0.05, upBaseY+upOpenH*0.5, halfD+0.01), msmkV(0.10, upOpenH, 0.10))
	brick.addBox(msmkV(0, upBaseY+upOpenH+0.06, halfD+0.015), msmkV(upOpenW+0.24, 0.12, 0.12))

	upPivot := msmkV(-upOpenW*0.5, upBaseY, halfD+0.015)
	upAngle := -opts.Open * 1.40
	cedar.addBoxRotY(msmkV(0, upBaseY+upOpenH*0.5, halfD+0.005), msmkV(upOpenW-0.02, upOpenH-0.02, 0.05), upPivot, upAngle)
	for _, fy := range []float64{0.22, 0.78} {
		iron.addBoxRotY(msmkV(-upOpenW*0.14, upBaseY+upOpenH*fy, halfD+0.038),
			msmkV(upOpenW*0.68, 0.05, 0.018), upPivot, upAngle)
	}
	iron.addBoxRotY(msmkV(upOpenW*0.34, upBaseY+upOpenH*0.5, halfD+0.055),
		msmkV(0.03, 0.11, 0.045), upPivot, upAngle)

	// Interior hanging cured meats in upper chamber.
	msmkAddInteriorMeatRacks(cedar, iron, meat, 0, upBaseY+upOpenH*0.62, 0, towerW-wallT*2.4, towerD-wallT*2.4, rng)

	// 6. Tiled hip roof (stepped terracotta tile courses) + square brick chimney vent.
	roofBaseY := eaveY + 0.06
	roofTiers := 5
	baseRW := towerW + 0.34
	baseRD := towerD + 0.34
	topRW := towerW * 0.28
	topRD := towerD * 0.28
	for t := 0; t < roofTiers; t++ {
		f0 := float64(t) / float64(roofTiers)
		f1 := float64(t+1) / float64(roofTiers)
		w0 := baseRW*(1-f0) + topRW*f0 + 0.04
		d0 := baseRD*(1-f0) + topRD*f0 + 0.04
		w1 := baseRW*(1-f1) + topRW*f1
		d1 := baseRD*(1-f1) + topRD*f1
		y0 := roofBaseY + f0*roofH
		th := roofH/float64(roofTiers) + 0.015
		brick.addPyramid(0, y0, 0, w0, d0, w1, d1, th)
	}

	// Square brick chimney vent stack with 4 corner piers and stone rain cap.
	chimW := math.Max(0.42, topRW*0.92)
	chimD := math.Max(0.42, topRD*0.92)
	chimY0 := roofBaseY + roofH - 0.06
	brick.addBox(msmkV(0, chimY0+chimneyH*0.35, 0), msmkV(chimW, chimneyH*0.70, chimD))
	// Corbeled brick necking.
	brick.addBox(msmkV(0, chimY0+chimneyH*0.68, 0), msmkV(chimW+0.08, 0.07, chimD+0.08))
	// 4 corner vent piers supporting rain cap.
	ventH := chimneyH * 0.26
	cp := 0.085
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			brick.addBox(msmkV(sx*(chimW*0.5-cp*0.5), chimY0+chimneyH*0.70+ventH*0.5, sz*(chimD*0.5-cp*0.5)),
				msmkV(cp, ventH, cp))
		}
	}
	stone.addPyramid(0, chimY0+chimneyH*0.70+ventH, 0, chimW+0.16, chimD+0.16, 0.10, 0.10, 0.12)

	// 7. Exterior stacked firewood on left (-X) and forged iron fire poker leaning at front-right.
	msmkAddFirewoodStack(cedar, wood, -halfW-0.26, 0, 0, 0.30, towerD*0.60, 0.58, false, rng)
	iron.addCylinder(msmkV(halfW+0.16, 0.02, halfD-0.14), msmkV(halfW+0.04, 0.88, halfD-0.14), 0.012, 0.012, 8, true, true)
	iron.addBox(msmkV(halfW+0.19, 0.06, halfD-0.14), msmkV(0.08, 0.02, 0.02))
}

// ---------------------------------------------------------------------------
// Style 3: barrel — Offset heavy black-steel backyard BBQ barrel smoker
// ---------------------------------------------------------------------------

func msmkBuildBarrel(subs [msmkMatCount]*msmkSubmesh, opts msmkOptions, rng *msmkRNG) {
	iron := subs[msmkMatIron]
	wood := subs[msmkMatFirewood]
	meat := subs[msmkMatMeat]
	brass := subs[msmkMatBrass]
	ember := subs[msmkMatEmber]

	totalW := opts.Width
	totalD := opts.Depth
	totalH := opts.Height

	// Proportions along X: main barrel on left-center, offset firebox on right (+X).
	barrelLen := totalW * 0.58
	barrelR := math.Min(totalD*0.34, totalH*0.20)
	barrelCenterX := -totalW * 0.12
	barrelCenterY := totalH * 0.56

	fbLen := totalW * 0.30
	fbR := barrelR * 0.72
	fbCenterX := barrelCenterX + barrelLen*0.5 + fbLen*0.44
	fbCenterY := barrelCenterY - barrelR*0.42

	// 1. Main horizontal steel barrel body (lower fixed trough + end caps + welded seam bands).
	// Lower trough: from rear-upper hinge (-0.18*pi) down around bottom (+0.5*pi) to front-upper lip (+1.12*pi).
	iron.addArcShellX(msmkV(barrelCenterX, barrelCenterY, 0), barrelR-0.018, barrelR, barrelLen,
		-math.Pi*0.18, math.Pi*1.12, 16)
	// End discs (left & right).
	iron.addCylinder(msmkV(barrelCenterX-barrelLen*0.5, barrelCenterY, 0),
		msmkV(barrelCenterX-barrelLen*0.5-0.022, barrelCenterY, 0), barrelR, barrelR*0.97, 20, true, true)
	iron.addCylinder(msmkV(barrelCenterX+barrelLen*0.5, barrelCenterY, 0),
		msmkV(barrelCenterX+barrelLen*0.5+0.022, barrelCenterY, 0), barrelR, barrelR*0.97, 20, true, true)
	// Decorative/structural rolled barrel ribs.
	for _, fx := range []float64{-0.46, 0.0, 0.46} {
		rx := barrelCenterX + fx*barrelLen
		iron.addArcShellX(msmkV(rx, barrelCenterY, 0), barrelR-0.004, barrelR+0.012, 0.028,
			-math.Pi*0.18, math.Pi*1.12, 16)
	}

	// 2. Hinged upper barrel lid (rotates open around rear-top hinge via -open).
	lidPivotY := barrelCenterY + barrelR*math.Sin(math.Pi*0.18)
	lidPivotZ := -barrelR * math.Cos(math.Pi*0.18)
	lidPivot := msmkV(barrelCenterX, lidPivotY, lidPivotZ)
	lidAngle := -opts.Open * 1.32 // negative X rotation lifts the front (+Z) of the lid upward
	iron.addArcShellXRotX(msmkV(barrelCenterX, barrelCenterY, 0), barrelR-0.016, barrelR+0.004, barrelLen-0.03,
		-math.Pi*0.88, -math.Pi*0.18, 16, lidPivot, lidAngle)
	// Lid end flange rims.
	for _, sx := range []float64{-1, 1} {
		ex := barrelCenterX + sx*(barrelLen*0.5-0.025)
		iron.addArcShellXRotX(msmkV(ex, barrelCenterY, 0), barrelR*0.25, barrelR+0.005, 0.018,
			-math.Pi*0.88, -math.Pi*0.18, 12, lidPivot, lidAngle)
	}
	// Rear iron barrel hinges.
	for _, fx := range []float64{-0.32, 0.32} {
		hx := barrelCenterX + fx*barrelLen
		iron.addBox(msmkV(hx, lidPivotY, lidPivotZ-0.015), msmkV(0.055, 0.07, 0.03))
	}
	// Front cool-touch wood & iron lid handle (rotates with lid).
	hY := barrelCenterY + (barrelR+0.065)*math.Sin(0.24*math.Pi)
	hZ := (barrelR + 0.065) * math.Cos(0.24*math.Pi)
	wood.addBoxRotX(msmkV(barrelCenterX, hY, hZ), msmkV(barrelLen*0.36, 0.032, 0.032), lidPivot, lidAngle)
	for _, sx := range []float64{-1, 1} {
		bx := barrelCenterX + sx*barrelLen*0.15
		iron.addBoxRotX(msmkV(bx, hY-0.025, hZ-0.035), msmkV(0.02, 0.03, 0.08), lidPivot, lidAngle)
	}

	// Brass thermometer dial on front-upper lid.
	tY := barrelCenterY + (barrelR+0.012)*math.Sin(0.38*math.Pi)
	tZ := (barrelR + 0.012) * math.Cos(0.38*math.Pi)
	brass.addBoxRotX(msmkV(barrelCenterX, tY, tZ), msmkV(0.095, 0.095, 0.024), lidPivot, lidAngle)
	iron.addBoxRotX(msmkV(barrelCenterX, tY, tZ+0.012), msmkV(0.065, 0.012, 0.01), lidPivot, lidAngle)

	// 3. Interior iron grill grates & smoking meat (brisket/ham & sausages).
	grateY := barrelCenterY - 0.015
	grateBars := 9
	for i := 0; i < grateBars; i++ {
		fz := -0.78 + 1.56*float64(i)/float64(grateBars-1)
		iron.addBox(msmkV(barrelCenterX, grateY, fz*barrelR), msmkV(barrelLen-0.08, 0.012, 0.012))
	}
	for _, fx := range []float64{-0.35, 0.0, 0.35} {
		iron.addBox(msmkV(barrelCenterX+fx*barrelLen, grateY-0.01, 0), msmkV(0.016, 0.016, barrelR*1.65))
	}
	// Smoked brisket/ham slab + sausages on the grate.
	meat.addEllipsoid(msmkV(barrelCenterX-barrelLen*0.16, grateY+0.065, -0.02), 0.16, 0.062, 0.11, 10, 8)
	for s := 0; s < 3; s++ {
		sz := -0.08 + float64(s)*0.08
		sx := barrelCenterX + barrelLen*0.18 + rng.signed()*0.02
		meat.addEllipsoid(msmkV(sx, grateY+0.032, sz), 0.09, 0.026, 0.026, 8, 6)
	}

	// 4. Offset side firebox cylinder on +X side with damper wheel, warming plate & glowing embers.
	iron.addCylinder(msmkV(fbCenterX-fbLen*0.5, fbCenterY, 0),
		msmkV(fbCenterX+fbLen*0.5, fbCenterY, 0), fbR, fbR, 18, true, true)
	// Welded throat duct connecting firebox to main barrel.
	iron.addBox(msmkV(barrelCenterX+barrelLen*0.5+0.02, fbCenterY+fbR*0.28, 0), msmkV(0.14, fbR*0.85, fbR*0.95))
	// Flat top warming plate on firebox.
	iron.addBox(msmkV(fbCenterX, fbCenterY+fbR+0.015, 0), msmkV(fbLen*0.82, 0.022, fbR*1.25))
	// Side loading door + rotating butterfly damper wheel on +X face of firebox.
	fbEndX := fbCenterX + fbLen*0.5 + 0.012
	iron.addBox(msmkV(fbEndX, fbCenterY, 0), msmkV(0.024, fbR*1.22, fbR*1.12))
	brass.addCylinder(msmkV(fbEndX+0.012, fbCenterY-0.02, 0),
		msmkV(fbEndX+0.032, fbCenterY-0.02, 0), fbR*0.36, fbR*0.36, 12, true, true)
	iron.addBox(msmkV(fbEndX+0.034, fbCenterY-0.02, 0), msmkV(0.016, fbR*0.62, 0.022))

	// Glowing ember glow visible at firebox air-intake / damper & underside firebox ash slot.
	if opts.Lit {
		ember.addBox(msmkV(fbEndX+0.008, fbCenterY-fbR*0.18, fbR*0.24), msmkV(0.02, fbR*0.24, fbR*0.22))
		ember.addBox(msmkV(fbEndX+0.008, fbCenterY-fbR*0.18, -fbR*0.24), msmkV(0.02, fbR*0.24, fbR*0.22))
		msmkAddEmberBed(ember, iron, wood, fbCenterX, fbCenterY-fbR*0.10, 0, fbLen*0.45, fbR*0.65, true, rng)
	}

	// 5. Tall vertical smokestack chimney on left (-X) end with top damper cap.
	stackX := barrelCenterX - barrelLen*0.5 - 0.06
	stackR := math.Max(0.045, barrelR*0.20)
	stackBaseY := barrelCenterY + barrelR*0.22
	stackTopY := totalH - 0.04
	// Elbow from barrel end into vertical stack.
	iron.addCylinder(msmkV(barrelCenterX-barrelLen*0.5+0.02, stackBaseY, 0),
		msmkV(stackX, stackBaseY, 0), stackR, stackR, 12, true, true)
	iron.addCylinder(msmkV(stackX, stackBaseY, 0),
		msmkV(stackX, stackTopY, 0), stackR, stackR, 14, true, true)
	// Tilted damper rain cap & lever.
	iron.addBoxRotZ(msmkV(stackX, stackTopY+0.025, 0), msmkV(stackR*2.8, 0.018, stackR*2.8),
		msmkV(stackX, stackTopY+0.025, 0), 0.18)
	brass.addBox(msmkV(stackX+stackR*1.3, stackTopY-0.04, 0), msmkV(0.08, 0.018, 0.018))

	// 6. Tubular iron frame legs, lower firewood rack, spoked wheels & front wooden prep shelf.
	legTopY := barrelCenterY - barrelR*0.72
	legLeftX := barrelCenterX - barrelLen*0.38
	legRightX := barrelCenterX + barrelLen*0.38
	legZ := barrelR * 0.78
	wheelR := math.Min(0.18, legTopY*0.32)

	// Left legs down to wheel axle.
	for _, sz := range []float64{-1, 1} {
		iron.addCylinder(msmkV(legLeftX, legTopY, sz*legZ),
			msmkV(legLeftX-0.05, wheelR, sz*(legZ+0.04)), 0.022, 0.022, 10, true, true)
		// Right legs down to ground pads.
		iron.addCylinder(msmkV(legRightX, legTopY, sz*legZ),
			msmkV(legRightX+0.05, 0.02, sz*(legZ+0.04)), 0.022, 0.022, 10, true, true)
		iron.addCylinder(msmkV(legRightX+0.05, 0.0, sz*(legZ+0.04)),
			msmkV(legRightX+0.05, 0.025, sz*(legZ+0.04)), 0.04, 0.04, 10, true, true)
	}
	// Axle & two spoked iron wheels on left (-X) side.
	axleX := legLeftX - 0.05
	axleZ := legZ + 0.09
	iron.addCylinder(msmkV(axleX, wheelR, -axleZ-0.03), msmkV(axleX, wheelR, axleZ+0.03), 0.016, 0.016, 10, true, true)
	for _, sz := range []float64{-1, 1} {
		msmkAddSpokedWheel(iron, axleX, wheelR, sz*axleZ, wheelR, 0.032, 6)
	}

	// Lower firewood shelf between legs + stacked hickory splits.
	shelfY := wheelR + 0.06
	rackW := (legRightX - legLeftX) + 0.08
	rackD := legZ * 1.9
	iron.addBox(msmkV(barrelCenterX, shelfY, 0), msmkV(rackW, 0.024, rackD))
	for i := 0; i < 6; i++ {
		lz := -rackD*0.34 + float64(i%3)*rackD*0.34
		ly := shelfY + 0.045 + float64(i/3)*0.075
		lx := barrelCenterX + rng.signed()*0.04
		wood.addCylinder(msmkV(lx-rackW*0.34, ly, lz), msmkV(lx+rackW*0.34, ly, lz), 0.036, 0.034, 7, true, true)
	}

	// Slatted wooden front prep shelf (+Z) supported by iron brackets.
	prepY := barrelCenterY - barrelR*0.26
	prepZ := barrelR + 0.14
	prepW := barrelLen * 0.88
	prepD := 0.24
	slats := 3
	slatD := (prepD - 0.02) / float64(slats)
	for i := 0; i < slats; i++ {
		sz := prepZ - prepD*0.5 + (float64(i)+0.5)*slatD
		wood.addBox(msmkV(barrelCenterX, prepY, sz), msmkV(prepW, 0.024, slatD-0.012))
	}
	for _, fx := range []float64{-0.36, 0.36} {
		bx := barrelCenterX + fx*prepW
		iron.addBox(msmkV(bx, prepY-0.022, prepZ-0.02), msmkV(0.024, 0.022, prepD))
		iron.addCylinder(msmkV(bx, prepY-0.02, prepZ+prepD*0.32),
			msmkV(bx, prepY-0.16, barrelR*0.86), 0.012, 0.012, 6, true, true)
	}
	// Side push handle on left (-X) end of barrel.
	iron.addCylinder(msmkV(barrelCenterX-barrelLen*0.5-0.14, barrelCenterY-0.04, -barrelR*0.45),
		msmkV(barrelCenterX-barrelLen*0.5-0.14, barrelCenterY-0.04, barrelR*0.45), 0.015, 0.015, 8, true, true)
	for _, sz := range []float64{-1, 1} {
		iron.addCylinder(msmkV(barrelCenterX-barrelLen*0.5, barrelCenterY-0.04, sz*barrelR*0.45),
			msmkV(barrelCenterX-barrelLen*0.5-0.14, barrelCenterY-0.04, sz*barrelR*0.45), 0.014, 0.014, 8, true, true)
	}
}

// ---------------------------------------------------------------------------
// Shared architectural & prop helpers
// ---------------------------------------------------------------------------

func msmkAddBoardAndBattenWallZ(sm *msmkSubmesh, cx, y0, cz, width, height, thick, outDirZ float64, rng *msmkRNG) {
	if width <= 0.01 || height <= 0.01 {
		return
	}
	plankCount := int(math.Max(2, math.Round(width/0.19)))
	pw := width / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := cx - width*0.5 + (float64(i)+0.5)*pw
		jitter := rng.signed() * 0.004
		sm.addBox(msmkV(px, y0+height*0.5, cz+jitter), msmkV(pw-0.005, height, thick))
		if i < plankCount-1 {
			bx := cx - width*0.5 + float64(i+1)*pw
			sm.addBox(msmkV(bx, y0+height*0.5, cz+outDirZ*(thick*0.5+0.012)), msmkV(0.036, height, 0.024))
		}
	}
}

func msmkAddBoardAndBattenWallX(sm *msmkSubmesh, cx, y0, cz, depth, height, thick, outDirX float64, rng *msmkRNG) {
	if depth <= 0.01 || height <= 0.01 {
		return
	}
	plankCount := int(math.Max(2, math.Round(depth/0.19)))
	pd := depth / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := cz - depth*0.5 + (float64(i)+0.5)*pd
		jitter := rng.signed() * 0.004
		sm.addBox(msmkV(cx+jitter, y0+height*0.5, pz), msmkV(thick, height, pd-0.005))
		if i < plankCount-1 {
			bz := cz - depth*0.5 + float64(i+1)*pd
			sm.addBox(msmkV(cx+outDirX*(thick*0.5+0.012), y0+height*0.5, bz), msmkV(0.024, height, 0.036))
		}
	}
}

func msmkAddGablePlanks(sm *msmkSubmesh, cz, y0, width, height, thick float64, rng *msmkRNG) {
	strips := int(math.Max(5, math.Round(width/0.18)))
	sw := width / float64(strips)
	for i := 0; i < strips; i++ {
		x := -width*0.5 + (float64(i)+0.5)*sw
		distFrac := math.Abs(x) / (width * 0.5)
		sh := height * (1.0 - distFrac)
		if sh < 0.03 {
			continue
		}
		jitter := rng.signed() * 0.003
		sm.addBox(msmkV(x, y0+sh*0.5, cz+jitter), msmkV(sw-0.005, sh, thick))
	}
}

func msmkAddInteriorMeatRacks(cedar, iron, meat *msmkSubmesh, cx, y0, cz, spanW, spanD float64, rng *msmkRNG) {
	if spanW < 0.3 || spanD < 0.3 {
		return
	}
	railZs := []float64{-spanD * 0.24, spanD * 0.24}
	for rIdx, rz := range railZs {
		ry := y0 + float64(rIdx%2)*0.12
		cedar.addBox(msmkV(cx, ry, cz+rz), msmkV(spanW, 0.042, 0.042))
		items := 3
		for i := 0; i < items; i++ {
			t := (float64(i) + 0.5) / float64(items)
			ix := cx - spanW*0.38 + t*spanW*0.76 + rng.signed()*0.03
			// Iron S-hook.
			iron.addCylinder(msmkV(ix, ry+0.02, cz+rz), msmkV(ix, ry-0.12, cz+rz), 0.007, 0.007, 6, true, true)
			if (i+rIdx)%2 == 0 {
				// Hanging cured ham leg (teardrop ellipsoid + shank).
				meat.addEllipsoid(msmkV(ix, ry-0.25, cz+rz), 0.075, 0.125, 0.068, 8, 6)
				meat.addCylinder(msmkV(ix, ry-0.12, cz+rz), msmkV(ix, ry-0.20, cz+rz), 0.022, 0.045, 7, true, true)
			} else {
				// String of 3 smoked sausage links.
				for k := 0; k < 3; k++ {
					sy := ry - 0.17 - float64(k)*0.095
					meat.addEllipsoid(msmkV(ix+rng.signed()*0.01, sy, cz+rz), 0.028, 0.044, 0.028, 7, 5)
				}
			}
		}
	}
}

func msmkAddEmberBed(ember, iron, wood *msmkSubmesh, cx, y0, cz, spanW, spanD float64, lit bool, rng *msmkRNG) {
	// Charred split logs crossing over the grate.
	targetLog := iron
	if !lit {
		targetLog = wood
	}
	targetLog.addCylinder(msmkV(cx-spanW*0.42, y0+0.03, cz-spanD*0.18),
		msmkV(cx+spanW*0.42, y0+0.05, cz+spanD*0.16), 0.034, 0.030, 7, true, true)
	targetLog.addCylinder(msmkV(cx-spanW*0.38, y0+0.05, cz+spanD*0.20),
		msmkV(cx+spanW*0.36, y0+0.03, cz-spanD*0.18), 0.032, 0.028, 7, true, true)

	coalTarget := iron
	if lit {
		coalTarget = ember
	}
	coals := 9
	for i := 0; i < coals; i++ {
		ox := rng.signed() * spanW * 0.36
		oz := rng.signed() * spanD * 0.36
		r := 0.028 + rng.unit()*0.022
		coalTarget.addEllipsoid(msmkV(cx+ox, y0+r*0.65, cz+oz), r*1.15, r*0.75, r, 7, 5)
	}
}

func msmkAddFirewoodStack(frame, wood *msmkSubmesh, cx, y0, cz, depthX, widthZ, height float64, withRack bool, rng *msmkRNG) {
	if withRack {
		frame.addBox(msmkV(cx, y0+0.04, cz), msmkV(depthX+0.04, 0.05, widthZ+0.08))
		for _, sz := range []float64{-1, 1} {
			frame.addBox(msmkV(cx, y0+height*0.5, cz+sz*(widthZ*0.5+0.02)), msmkV(depthX+0.04, height, 0.045))
		}
	}
	rows := int(math.Max(3, math.Round(height/0.095)))
	cols := int(math.Max(4, math.Round(widthZ/0.11)))
	logR := 0.044
	baseY := y0 + 0.07
	if !withRack {
		baseY = y0 + logR
	}
	for r := 0; r < rows; r++ {
		rowCols := cols - (r % 2)
		rowY := baseY + float64(r)*(logR*1.75)
		for c := 0; c < rowCols; c++ {
			t := (float64(c) + 0.5) / float64(rowCols)
			lz := cz - widthZ*0.46 + t*widthZ*0.92 + rng.signed()*0.012
			lxOff := rng.signed() * 0.02
			rVar := logR * (0.86 + rng.unit()*0.26)
			wood.addCylinder(
				msmkV(cx-depthX*0.52+lxOff, rowY, lz),
				msmkV(cx+depthX*0.52+lxOff, rowY, lz),
				rVar, rVar*0.95, 7, true, true,
			)
		}
	}
}

func msmkAddSpokedWheel(sm *msmkSubmesh, cx, cy, cz, radius, width float64, spokes int) {
	// Outer rim constructed from segmented boxes around Z axis.
	rimSegs := 16
	rimThick := 0.022
	segLen := 2.0 * math.Pi * radius / float64(rimSegs)
	for i := 0; i < rimSegs; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(rimSegs)
		rx := cx + math.Cos(ang)*radius
		ry := cy + math.Sin(ang)*radius
		sm.addBoxRotZ(msmkV(rx, ry, cz), msmkV(rimThick, segLen*1.08, width), msmkV(rx, ry, cz), ang)
	}
	// Hub.
	sm.addCylinder(msmkV(cx, cy, cz-width*0.75), msmkV(cx, cy, cz+width*0.75), radius*0.20, radius*0.20, 10, true, true)
	// Spokes.
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		p0 := msmkV(cx, cy, cz)
		p1 := msmkV(cx+math.Cos(ang)*(radius-rimThick*0.5), cy+math.Sin(ang)*(radius-rimThick*0.5), cz)
		sm.addCylinder(p0, p1, 0.011, 0.011, 6, true, true)
	}
}

// ---------------------------------------------------------------------------
// Low-level mesh builder (valid unit normals, clean UVs, watertight primitives)
// ---------------------------------------------------------------------------

type msmkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func msmkV(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msmkSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msmkCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msmkNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func msmkRotPointX(p, pivot math3d.Vec3, angle float64) math3d.Vec3 {
	c := float32(math.Cos(angle))
	s := float32(math.Sin(angle))
	dy := p.Y - pivot.Y
	dz := p.Z - pivot.Z
	return math3d.Vec3{
		X: p.X,
		Y: pivot.Y + dy*c - dz*s,
		Z: pivot.Z + dy*s + dz*c,
	}
}

func msmkRotPointY(p, pivot math3d.Vec3, angle float64) math3d.Vec3 {
	c := float32(math.Cos(angle))
	s := float32(math.Sin(angle))
	dx := p.X - pivot.X
	dz := p.Z - pivot.Z
	return math3d.Vec3{
		X: pivot.X + dx*c + dz*s,
		Y: p.Y,
		Z: pivot.Z - dx*s + dz*c,
	}
}

func msmkRotPointZ(p, pivot math3d.Vec3, angle float64) math3d.Vec3 {
	c := float32(math.Cos(angle))
	s := float32(math.Sin(angle))
	dx := p.X - pivot.X
	dy := p.Y - pivot.Y
	return math3d.Vec3{
		X: pivot.X + dx*c - dy*s,
		Y: pivot.Y + dx*s + dy*c,
		Z: p.Z,
	}
}

func (sm *msmkSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := msmkCross(msmkSub(p1, p0), msmkSub(p2, p0))
	l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
	if l < 1e-10 {
		n = msmkCross(msmkSub(p2, p0), msmkSub(p3, p0))
		l = math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if l < 1e-10 {
			return
		}
	}
	inv := float32(1.0 / l)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2, p3)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func (sm *msmkSubmesh) addBoxXform(center, size math3d.Vec3, xform func(math3d.Vec3) math3d.Vec3) {
	hx := size.X * 0.5
	hy := size.Y * 0.5
	hz := size.Z * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}

	c := [8]math3d.Vec3{
		{X: center.X - hx, Y: center.Y - hy, Z: center.Z - hz},
		{X: center.X + hx, Y: center.Y - hy, Z: center.Z - hz},
		{X: center.X + hx, Y: center.Y + hy, Z: center.Z - hz},
		{X: center.X - hx, Y: center.Y + hy, Z: center.Z - hz},
		{X: center.X - hx, Y: center.Y - hy, Z: center.Z + hz},
		{X: center.X + hx, Y: center.Y - hy, Z: center.Z + hz},
		{X: center.X + hx, Y: center.Y + hy, Z: center.Z + hz},
		{X: center.X - hx, Y: center.Y + hy, Z: center.Z + hz},
	}
	if xform != nil {
		for i := range c {
			c[i] = xform(c[i])
		}
	}

	uX, uY, uZ := size.X, size.Y, size.Z
	// +Z front
	sm.addQuad(c[4], c[5], c[6], c[7], 0, 0, uX, uY)
	// -Z back
	sm.addQuad(c[1], c[0], c[3], c[2], 0, 0, uX, uY)
	// +X right
	sm.addQuad(c[5], c[1], c[2], c[6], 0, 0, uZ, uY)
	// -X left
	sm.addQuad(c[0], c[4], c[7], c[3], 0, 0, uZ, uY)
	// +Y top
	sm.addQuad(c[7], c[6], c[2], c[3], 0, 0, uX, uZ)
	// -Y bottom
	sm.addQuad(c[0], c[1], c[5], c[4], 0, 0, uX, uZ)
}

func (sm *msmkSubmesh) addBox(center, size math3d.Vec3) {
	sm.addBoxXform(center, size, nil)
}

func (sm *msmkSubmesh) addBoxRotX(center, size, pivot math3d.Vec3, angle float64) {
	sm.addBoxXform(center, size, func(p math3d.Vec3) math3d.Vec3 {
		return msmkRotPointX(p, pivot, angle)
	})
}

func (sm *msmkSubmesh) addBoxRotY(center, size, pivot math3d.Vec3, angle float64) {
	sm.addBoxXform(center, size, func(p math3d.Vec3) math3d.Vec3 {
		return msmkRotPointY(p, pivot, angle)
	})
}

func (sm *msmkSubmesh) addBoxRotZ(center, size, pivot math3d.Vec3, angle float64) {
	sm.addBoxXform(center, size, func(p math3d.Vec3) math3d.Vec3 {
		return msmkRotPointZ(p, pivot, angle)
	})
}

func (sm *msmkSubmesh) addPyramid(cx, y0, cz, w0, d0, w1, d1, h float64) {
	if h <= 1e-6 {
		return
	}
	hw0, hd0 := float32(w0*0.5), float32(d0*0.5)
	hw1, hd1 := float32(w1*0.5), float32(d1*0.5)
	fx, fy0, fy1, fz := float32(cx), float32(y0), float32(y0+h), float32(cz)

	b0 := math3d.Vec3{X: fx - hw0, Y: fy0, Z: fz - hd0}
	b1 := math3d.Vec3{X: fx + hw0, Y: fy0, Z: fz - hd0}
	b2 := math3d.Vec3{X: fx + hw0, Y: fy0, Z: fz + hd0}
	b3 := math3d.Vec3{X: fx - hw0, Y: fy0, Z: fz + hd0}

	t0 := math3d.Vec3{X: fx - hw1, Y: fy1, Z: fz - hd1}
	t1 := math3d.Vec3{X: fx + hw1, Y: fy1, Z: fz - hd1}
	t2 := math3d.Vec3{X: fx + hw1, Y: fy1, Z: fz + hd1}
	t3 := math3d.Vec3{X: fx - hw1, Y: fy1, Z: fz + hd1}

	uw, ud, uh := float32(w0), float32(d0), float32(h)
	sm.addQuad(b3, b2, t2, t3, 0, 0, uw, uh)
	sm.addQuad(b1, b0, t0, t1, 0, 0, uw, uh)
	sm.addQuad(b2, b1, t1, t2, 0, 0, ud, uh)
	sm.addQuad(b0, b3, t3, t0, 0, 0, ud, uh)
	sm.addQuad(t3, t2, t1, t0, 0, 0, float32(w1), float32(d1))
	sm.addQuad(b0, b1, b2, b3, 0, 0, uw, ud)
}

func (sm *msmkSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msmkSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-7 {
		return
	}
	up := msmkNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(up.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := msmkNormalize(msmkCross(ref, up))
	vAxis := msmkNormalize(msmkCross(up, uAxis))

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radDirs := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca := float32(math.Cos(ang))
		sa := float32(math.Sin(ang))
		dir := math3d.Vec3{
			X: uAxis.X*ca + vAxis.X*sa,
			Y: uAxis.Y*ca + vAxis.Y*sa,
			Z: uAxis.Z*ca + vAxis.Z*sa,
		}
		radDirs[i] = dir
		ring0[i] = math3d.Vec3{
			X: p0.X + dir.X*float32(r0),
			Y: p0.Y + dir.Y*float32(r0),
			Z: p0.Z + dir.Z*float32(r0),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + dir.X*float32(r1),
			Y: p1.Y + dir.Y*float32(r1),
			Z: p1.Z + dir.Z*float32(r1),
		}
	}

	// Side quads (smooth radial normals).
	slope := float32((r0 - r1) / length)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vLen := float32(length)
		n0 := msmkNormalize(math3d.Vec3{
			X: radDirs[i].X + up.X*slope,
			Y: radDirs[i].Y + up.Y*slope,
			Z: radDirs[i].Z + up.Z*slope,
		})
		n1 := msmkNormalize(math3d.Vec3{
			X: radDirs[j].X + up.X*slope,
			Y: radDirs[j].Y + up.Y*slope,
			Z: radDirs[j].Z + up.Z*slope,
		})
		base := uint32(len(sm.positions))
		sm.positions = append(sm.positions, ring0[i], ring0[j], ring1[j], ring1[i])
		sm.normals = append(sm.normals, n0, n1, n1, n0)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vLen},
			math3d.Vec2{X: u0, Y: vLen},
		)
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}

	if cap0 && r0 > 1e-6 {
		nDown := math3d.Vec3{X: -up.X, Y: -up.Y, Z: -up.Z}
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p0)
		sm.normals = append(sm.normals, nDown)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			sm.positions = append(sm.positions, ring0[i])
			sm.normals = append(sm.normals, nDown)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(j), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p1)
		sm.normals = append(sm.normals, up)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			sm.positions = append(sm.positions, ring1[i])
			sm.normals = append(sm.normals, up)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(j))
		}
	}
}

func (sm *msmkSubmesh) addArcShellX(center math3d.Vec3, rIn, rOut, lenX, startAng, endAng float64, segs int) {
	sm.addArcShellXRotX(center, rIn, rOut, lenX, startAng, endAng, segs, center, 0)
}

func (sm *msmkSubmesh) addArcShellXRotX(center math3d.Vec3, rIn, rOut, lenX, startAng, endAng float64, segs int, pivot math3d.Vec3, rotX float64) {
	if segs < 2 || lenX <= 1e-6 || rOut <= rIn {
		return
	}
	hx := float32(lenX * 0.5)
	pt := func(xOff float32, r, ang float64) math3d.Vec3 {
		// ang=0 -> -Z, ang=pi/2 -> -Y, ang=pi -> +Z, ang=-pi/2 -> +Y
		p := math3d.Vec3{
			X: center.X + xOff,
			Y: center.Y - float32(r*math.Sin(ang)),
			Z: center.Z - float32(r*math.Cos(ang)),
		}
		if rotX != 0 {
			p = msmkRotPointX(p, pivot, rotX)
		}
		return p
	}

	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		oL0, oR0 := pt(-hx, rOut, a0), pt(hx, rOut, a0)
		oL1, oR1 := pt(-hx, rOut, a1), pt(hx, rOut, a1)
		iL0, iR0 := pt(-hx, rIn, a0), pt(hx, rIn, a0)
		iL1, iR1 := pt(-hx, rIn, a1), pt(hx, rIn, a1)

		// Outer surface
		sm.addQuad(oL0, oR0, oR1, oL1, 0, u0, float32(lenX), u1)
		// Inner surface
		sm.addQuad(iL1, iR1, iR0, iL0, 0, u0, float32(lenX), u1)
		// Left end rim
		sm.addQuad(oL1, iL1, iL0, oL0, 0, u0, float32(rOut-rIn), u1)
		// Right end rim
		sm.addQuad(oR0, iR0, iR1, oR1, 0, u0, float32(rOut-rIn), u1)
	}

	// Start & end longitudinal lip caps.
	sOL, sOR := pt(-hx, rOut, startAng), pt(hx, rOut, startAng)
	sIL, sIR := pt(-hx, rIn, startAng), pt(hx, rIn, startAng)
	sm.addQuad(sIL, sIR, sOR, sOL, 0, 0, float32(lenX), float32(rOut-rIn))

	eOL, eOR := pt(-hx, rOut, endAng), pt(hx, rOut, endAng)
	eIL, eIR := pt(-hx, rIn, endAng), pt(hx, rIn, endAng)
	sm.addQuad(eOL, eOR, eIR, eIL, 0, 0, float32(lenX), float32(rOut-rIn))
}

func (sm *msmkSubmesh) addEllipsoid(center math3d.Vec3, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 4 {
		segsU = 4
	}
	if segsV < 3 {
		segsV = 3
	}
	base := uint32(len(sm.positions))
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := v * math.Pi
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2.0 * math.Pi
			ct := math.Cos(theta)
			st := math.Sin(theta)

			nx := sp * ct
			ny := cp
			nz := sp * st
			p := math3d.Vec3{
				X: center.X + float32(rx*nx),
				Y: center.Y + float32(ry*ny),
				Z: center.Z + float32(rz*nz),
			}
			n := msmkNormalize(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-5)),
				Y: float32(ny / math.Max(ry, 1e-5)),
				Z: float32(nz / math.Max(rz, 1e-5)),
			})
			sm.positions = append(sm.positions, p)
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segsU + 1)
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			a := base + uint32(iv)*stride + uint32(iu)
			b := a + 1
			c := a + stride
			d := c + 1
			if iv > 0 {
				sm.indices = append(sm.indices, a, b, c)
			}
			if iv < segsV-1 {
				sm.indices = append(sm.indices, b, d, c)
			}
		}
	}
}

func (sm *msmkSubmesh) translateY(dy float64) {
	if math.Abs(dy) < 1e-9 {
		return
	}
	fdy := float32(dy)
	for i := range sm.positions {
		sm.positions[i].Y += fdy
	}
}

func msmkCombinedBounds(subs ...*msmkSubmesh) (bMin, bMax [3]float64) {
	first := true
	for _, sm := range subs {
		for _, p := range sm.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if first {
				bMin = [3]float64{x, y, z}
				bMax = [3]float64{x, y, z}
				first = false
				continue
			}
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
	return bMin, bMax
}

func msmkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
		v[i] = math.Round(v[i]*1e6) / 1e6
	}
	return v
}

// ---------------------------------------------------------------------------
// Deterministic PRNG
// ---------------------------------------------------------------------------

type msmkRNG struct {
	state uint64
}

func msmkNewRNG(seed int64) *msmkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msmkRNG{state: s}
}

func msmkHashString(s string) int64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return int64(h)
}

func (r *msmkRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *msmkRNG) unit() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func (r *msmkRNG) signed() float64 {
	return r.unit()*2.0 - 1.0
}
