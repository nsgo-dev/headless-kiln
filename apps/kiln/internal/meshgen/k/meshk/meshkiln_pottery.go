package meshk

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
	mpklnStyleBeehive  = "beehive"
	mpklnStyleAnagama  = "anagama"
	mpklnStyleElectric = "electric"

	mpklnMinDim = 0.2
	mpklnMaxDim = 30.0
)

type mpklnOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   bool
	lit    bool
	seed   int64
}

type mpklnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpklnResult struct {
	clikit.Result
	mpklnReport
}

func mpklnDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case mpklnStyleAnagama:
		return 2.4, 5.2, 2.4
	case mpklnStyleElectric:
		return 1.05, 1.15, 1.15
	default: // beehive
		return 2.6, 2.8, 4.2
	}
}

func mpklnValidStyle(s string) bool {
	switch s {
	case mpklnStyleBeehive, mpklnStyleAnagama, mpklnStyleElectric:
		return true
	default:
		return false
	}
}

// mpklnPresets maps the -style values of gen mesh kiln that build the beehive brick bottle kiln, anagama wood-fired tunnel kiln and electric studio kiln kiln gen mesh potterykiln made, before it was merged into kiln, to that builder's own style names.
var mpklnPresets = map[string]string{"brick-beehive": mpklnStyleBeehive, "tunnel-anagama": mpklnStyleAnagama, "electric": mpklnStyleElectric}

// mpklnOnly are the flags that only those presets read.
var mpklnOnly = []string{"width", "depth", "height", "open"}

// mpklnFlags are those presets' own flags.
type mpklnFlags struct {
	width  float64
	depth  float64
	height float64
	open   bool
}

func (f *mpklnFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style brick-beehive, tunnel-anagama or electric, overall kiln `width` in meters (0 uses style default; 0.2..30.0)")
	fs.Float64Var(&f.depth, "depth", 0, "with -style brick-beehive, tunnel-anagama or electric, overall kiln `depth` in meters (0 uses style default; 0.2..30.0)")
	fs.Float64Var(&f.height, "height", 0, "with -style brick-beehive, tunnel-anagama or electric, overall kiln `height` in meters (0 uses style default; 0.2..30.0)")
	clikit.OpenSwitchVar(fs, &f.open, "open", false, "with -style brick-beehive, tunnel-anagama or electric, open `fraction`, 0 or 1: open kiln door or lid to reveal interior shelves and ceramic vessels")
}

// mpklnArgs are the kiln flags those presets read besides their own.
type mpklnArgs struct {
	preset string
	lit    bool
	seed   int64
	out    string
	asJSON bool
	flags  mpklnFlags
}

// mpklnRun builds -style brick-beehive, tunnel-anagama or electric with that builder's own defaults for the flags left unset: the style's own size, a closed door, -lit false and -seed 1.
func mpklnRun(a *clikit.IO, set map[string]bool, v mpklnArgs) error {
	for _, name := range []string{"scale", "pots", "chimney", "finish"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	style := mpklnPresets[v.preset]
	width, depth, height := v.flags.width, v.flags.depth, v.flags.height
	lit := false
	if set["lit"] {
		lit = v.lit
	}
	seed := int64(1)
	if set["seed"] {
		seed = v.seed
	}

	checkDim := func(name string, v float64) error {
		if !set[name] && v == 0 {
			return nil
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v < mpklnMinDim || v > mpklnMaxDim {
			return clikit.Usagef("-%s must be finite in [%.1f, %.1f], got %v", name, mpklnMinDim, mpklnMaxDim, v)
		}
		return nil
	}
	if err := checkDim("width", width); err != nil {
		return err
	}
	if err := checkDim("depth", depth); err != nil {
		return err
	}
	if err := checkDim("height", height); err != nil {
		return err
	}

	opts := mpklnOptions{
		style:  style,
		width:  width,
		depth:  depth,
		height: height,
		open:   v.flags.open,
		lit:    lit,
		seed:   seed,
	}

	rep, err := mpklnWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mpklnResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshkiln"},
		mpklnReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

type mpklnBuckets struct {
	firebrick *mpklnSubmesh
	sootBrick *mpklnSubmesh
	iron      *mpklnSubmesh
	steel     *mpklnSubmesh
	clay      *mpklnSubmesh
	glaze     *mpklnSubmesh
	wood      *mpklnSubmesh
	ember     *mpklnSubmesh
	stone     *mpklnSubmesh
}

func mpklnBuild(opts mpklnOptions) (*scenemodel.Built, mpklnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.style))
	if style == "" {
		style = mpklnStyleBeehive
	}
	if !mpklnValidStyle(style) {
		return nil, mpklnReport{}, fmt.Errorf("gen mesh potterykiln: unsupported style %q", opts.style)
	}

	defW, defD, defH := mpklnDefaultDims(style)
	w := opts.width
	if w == 0 {
		w = defW
	}
	d := opts.depth
	if d == 0 {
		d = defD
	}
	h := opts.height
	if h == 0 {
		h = defH
	}
	for _, pair := range []struct {
		name string
		val  float64
	}{
		{"width", w},
		{"depth", d},
		{"height", h},
	} {
		if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) || pair.val < mpklnMinDim || pair.val > mpklnMaxDim {
			return nil, mpklnReport{}, fmt.Errorf("gen mesh potterykiln: %s must be in [%.1f, %.1f], got %v", pair.name, mpklnMinDim, mpklnMaxDim, pair.val)
		}
	}

	b := &mpklnBuckets{
		firebrick: &mpklnSubmesh{},
		sootBrick: &mpklnSubmesh{},
		iron:      &mpklnSubmesh{},
		steel:     &mpklnSubmesh{},
		clay:      &mpklnSubmesh{},
		glaze:     &mpklnSubmesh{},
		wood:      &mpklnSubmesh{},
		ember:     &mpklnSubmesh{},
		stone:     &mpklnSubmesh{},
	}
	rng := mpklnNewRNG(opts.seed)

	switch style {
	case mpklnStyleBeehive:
		mpklnBuildBeehive(b, opts, rng)
	case mpklnStyleAnagama:
		mpklnBuildAnagama(b, opts, rng)
	case mpklnStyleElectric:
		mpklnBuildElectric(b, opts, rng)
	}

	allSubs := []*mpklnSubmesh{
		b.firebrick, b.sootBrick, b.iron, b.steel,
		b.clay, b.glaze, b.wood, b.ember, b.stone,
	}

	// Ground cleanly at Y = 0 and scale proportionally to requested dimensions.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mpklnReport{}, errors.New("gen mesh potterykiln: generated empty mesh")
	}

	sx := w / defW
	sy := h / defH
	sz := d / defD
	shiftY := -minY

	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) + shiftY) * sy)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * sz)

			nx, ny, nz := mpklnNormalize3(
				float64(sm.normals[i].X)/sx,
				float64(sm.normals[i].Y)/sy,
				float64(sm.normals[i].Z)/sz,
			)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	// Configure PBR material palette per style.
	firebrickCol := mpklnHexToLinear(0x9c, 0x4c, 0x32)
	sootCol := mpklnHexToLinear(0x3a, 0x2d, 0x26)
	glazeCol := mpklnHexToLinear(0x3b, 0x76, 0x72) // celadon stoneware glaze
	if style == mpklnStyleAnagama {
		firebrickCol = mpklnHexToLinear(0x88, 0x5c, 0x40) // wood-ash & clay mortar
		sootCol = mpklnHexToLinear(0x2d, 0x24, 0x20)
		glazeCol = mpklnHexToLinear(0x5d, 0x6f, 0x4c) // natural ash-glazed olive stoneware
	} else if style == mpklnStyleElectric {
		firebrickCol = mpklnHexToLinear(0xd8, 0xc8, 0xae) // pale insulating firebrick
		glazeCol = mpklnHexToLinear(0x2d, 0x5c, 0x8a)     // cobalt studio glaze
	}

	emberCol := mpklnHexToLinear(0x2c, 0x24, 0x22)
	emberRough := float32(0.84)
	emberMetal := float32(0.15)
	var emberEmissive math3d.Vec3
	if opts.lit {
		emberCol = mpklnHexToLinear(0xff, 0x6a, 0x1a)
		emberRough = 0.25
		emberMetal = 0.05
		emberEmissive = math3d.Vec3{X: 3.4, Y: 1.15, Z: 0.22}
		if style == mpklnStyleElectric {
			emberCol = mpklnHexToLinear(0xff, 0x4e, 0x18)
			emberEmissive = math3d.Vec3{X: 3.0, Y: 0.72, Z: 0.14}
		}
	}

	type mpklnSlot struct {
		name      string
		sub       *mpklnSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mpklnSlot{
		{
			name:      "potterykiln_firebrick",
			sub:       b.firebrick,
			color:     firebrickCol,
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "potterykiln_soot_brick",
			sub:       b.sootBrick,
			color:     sootCol,
			roughness: 0.90,
			metallic:  0.02,
		},
		{
			name:      "potterykiln_iron",
			sub:       b.iron,
			color:     mpklnHexToLinear(0x2c, 0x30, 0x36),
			roughness: 0.48,
			metallic:  0.82,
		},
		{
			name:      "potterykiln_steel",
			sub:       b.steel,
			color:     mpklnHexToLinear(0xb8, 0xc0, 0xc8),
			roughness: 0.28,
			metallic:  0.88,
		},
		{
			name:      "potterykiln_clay",
			sub:       b.clay,
			color:     mpklnHexToLinear(0xc4, 0x6e, 0x46),
			roughness: 0.76,
			metallic:  0.0,
		},
		{
			name:      "potterykiln_glaze",
			sub:       b.glaze,
			color:     glazeCol,
			roughness: 0.16,
			metallic:  0.04,
		},
		{
			name:      "potterykiln_wood",
			sub:       b.wood,
			color:     mpklnHexToLinear(0x7c, 0x54, 0x34),
			roughness: 0.82,
			metallic:  0.0,
		},
		{
			name:      "potterykiln_ember",
			sub:       b.ember,
			color:     emberCol,
			roughness: emberRough,
			metallic:  emberMetal,
			emissive:  emberEmissive,
		},
		{
			name:      "potterykiln_stone",
			sub:       b.stone,
			color:     mpklnHexToLinear(0x72, 0x70, 0x6a),
			roughness: 0.88,
			metallic:  0.02,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "potterykiln_" + style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mpklnReport{}, fmt.Errorf("gen mesh potterykiln: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mpklnReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.open,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpklnCleanVec3(bMin),
		BoundsMax: mpklnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpklnWriteGLB(outPath string, opts mpklnOptions) (mpklnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpklnReport{}, errors.New("gen mesh potterykiln: output path is required")
	}

	built, rep, err := mpklnBuild(opts)
	if err != nil {
		return mpklnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpklnReport{}, fmt.Errorf("gen mesh potterykiln: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpklnReport{}, fmt.Errorf("gen mesh potterykiln: mkdir: %w", err)
	}
	if err := mpklnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpklnReport{}, fmt.Errorf("gen mesh potterykiln: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

// mpklnBuildBeehive constructs a classic domed brick beehive/bottle pottery kiln
// with wrought-iron tension bands, an arched loading doorway, tall chimney stack
// with damper cap, perimeter fireboxes, firewood pile, and stacked ceramic amphorae.
func mpklnBuildBeehive(b *mpklnBuckets, opts mpklnOptions, rng *mpklnRNG) {
	plinthH := 0.16
	rOut := 1.08
	rIn := 0.84
	drumH := 1.52

	// Circular stone hearth plinth.
	mpklnAddCylinder(b.stone, mpklnVec3{0, 0, 0}, mpklnVec3{0, plinthH, 0}, 1.32, 1.28, 28, true, true)
	// Front stone threshold step at +Z.
	mpklnAddBox(b.stone, mpklnVec3{0, plinthH * 0.5, 1.24}, 0.96, plinthH, 0.44)

	// Interior dark soot-brick chamber floor.
	mpklnAddCylinder(b.sootBrick, mpklnVec3{0, plinthH, 0}, mpklnVec3{0, plinthH + 0.06, 0}, rIn+0.02, rIn+0.02, 24, true, true)

	// Lower brick drum wall with a front doorway gap around +Z (angle pi/2).
	// Doorway spans half-angle ~0.34 rad (~0.70 m wide opening).
	doorHalfAng := 0.34
	doorStart := math.Pi*0.5 + doorHalfAng
	doorEnd := math.Pi*2.5 - doorHalfAng
	mpklnAddHollowArcCylinder(b.firebrick, mpklnVec3{0, plinthH, 0}, rIn, rOut, drumH, doorStart, doorEnd, 26)
	// Interior soot-darkened lining inside the lower drum.
	mpklnAddHollowArcCylinder(b.sootBrick, mpklnVec3{0, plinthH + 0.06, 0}, rIn-0.025, rIn, drumH-0.08, doorStart+0.02, doorEnd-0.02, 22)

	// Upper header band above doorway bridging into the dome.
	doorH := 1.18
	mpklnAddHollowArcCylinder(b.firebrick, mpklnVec3{0, plinthH + doorH, 0}, rIn, rOut, drumH-doorH, math.Pi*0.5-doorHalfAng-0.02, math.Pi*0.5+doorHalfAng+0.02, 8)

	// Domed brick crown transitioning into a tall tapered bottle chimney.
	domeBaseY := plinthH + drumH
	profile := []mpklnLathePt{
		{r: rOut, y: domeBaseY},
		{r: rOut * 0.97, y: domeBaseY + 0.24},
		{r: rOut * 0.87, y: domeBaseY + 0.52},
		{r: rOut * 0.70, y: domeBaseY + 0.80},
		{r: rOut * 0.48, y: domeBaseY + 1.06},
		{r: 0.36, y: domeBaseY + 1.32},
		{r: 0.31, y: domeBaseY + 1.75},
		{r: 0.27, y: domeBaseY + 2.25},
		{r: 0.33, y: domeBaseY + 2.34}, // corbeled chimney crown
		{r: 0.33, y: domeBaseY + 2.46},
		{r: 0.21, y: domeBaseY + 2.46}, // inner chimney lip
		{r: 0.21, y: domeBaseY + 2.05},
	}
	mpklnAddLathe(b.firebrick, mpklnVec3{0, 0, 0}, profile, 28)

	// Soot-darkened chimney rim & interior flue throat.
	mpklnAddCylinder(b.sootBrick, mpklnVec3{0, domeBaseY + 2.28, 0}, mpklnVec3{0, domeBaseY + 2.47, 0}, 0.23, 0.22, 18, false, true)

	// Wrought-iron damper hood & vertical flue rod atop the chimney.
	chimneyTop := domeBaseY + 2.46
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		sx := math.Cos(ang) * 0.25
		sz := math.Sin(ang) * 0.25
		mpklnAddCylinder(b.iron, mpklnVec3{sx, chimneyTop - 0.02, sz}, mpklnVec3{sx * 0.82, chimneyTop + 0.22, sz * 0.82}, 0.016, 0.014, 6, true, true)
	}
	mpklnAddCylinder(b.iron, mpklnVec3{0, chimneyTop + 0.20, 0}, mpklnVec3{0, chimneyTop + 0.34, 0}, 0.36, 0.04, 16, true, true)
	// Damper lever arm protruding from upper chimney neck.
	mpklnAddBox(b.iron, mpklnVec3{0.34, domeBaseY + 1.92, 0}, 0.42, 0.035, 0.035)
	mpklnAddCylinder(b.iron, mpklnVec3{0.52, domeBaseY + 1.92, 0}, mpklnVec3{0.52, domeBaseY + 1.92, 0.06}, 0.04, 0.04, 10, true, true)

	// Wrought-iron tension hoops wrapped around the kiln drum and lower dome.
	bandYs := []float64{plinthH + 0.38, plinthH + 0.96, plinthH + 1.44, domeBaseY + 0.36}
	bandRs := []float64{rOut + 0.022, rOut + 0.022, rOut + 0.022, rOut*0.93 + 0.02}
	for i, by := range bandYs {
		br := bandRs[i]
		if i < 2 {
			// Split hoop around the loading doorway with bolted tension lugs.
			mpklnAddHollowArcCylinder(b.iron, mpklnVec3{0, by - 0.035, 0}, br-0.018, br, 0.07, doorStart-0.02, doorEnd+0.02, 28)
		} else {
			mpklnAddHollowArcCylinder(b.iron, mpklnVec3{0, by - 0.035, 0}, br-0.018, br, 0.07, 0, math.Pi*2, 28)
		}
		// Side turnbuckle lugs.
		for _, sx := range []float64{-1, 1} {
			mpklnAddBox(b.iron, mpklnVec3{sx * (br + 0.03), by, 0}, 0.08, 0.10, 0.14)
		}
	}

	// Front arched loading doorway vestibule at +Z.
	archZ := rOut + 0.08
	jambX := 0.35
	mpklnAddBox(b.firebrick, mpklnVec3{-jambX - 0.08, plinthH + 0.48, archZ}, 0.16, 0.96, 0.30)
	mpklnAddBox(b.firebrick, mpklnVec3{jambX + 0.08, plinthH + 0.48, archZ}, 0.16, 0.96, 0.30)
	mpklnAddArch(b.firebrick, mpklnVec3{0, plinthH + 0.94, archZ}, 0.35, 0.32, 0.17, 14)

	// Arched iron-strapped loading door (closed or swung open).
	doorW := 0.68
	doorRectH := 0.90
	if !opts.open {
		// Closed brick-lined iron door seated inside the doorway.
		mpklnAddBox(b.sootBrick, mpklnVec3{0, plinthH + doorRectH*0.5, archZ + 0.02}, doorW, doorRectH, 0.09)
		mpklnAddArch(b.sootBrick, mpklnVec3{0, plinthH + doorRectH, archZ + 0.02}, 0.02, 0.09, 0.32, 12)
		// Horizontal iron straps, handle, and spyhole cap.
		for _, sy := range []float64{plinthH + 0.24, plinthH + 0.72} {
			mpklnAddBox(b.iron, mpklnVec3{0, sy, archZ + 0.08}, doorW+0.04, 0.055, 0.03)
		}
		mpklnAddBox(b.iron, mpklnVec3{0.24, plinthH + 0.50, archZ + 0.12}, 0.04, 0.18, 0.05)
		mpklnAddCylinder(b.iron, mpklnVec3{0, plinthH + 0.92, archZ + 0.05}, mpklnVec3{0, plinthH + 0.92, archZ + 0.12}, 0.06, 0.05, 10, true, true)
	} else {
		// Swung-open iron-strapped kiln door hinged on the left jamb (-X).
		hingeX := -jambX - 0.02
		hingeZ := archZ + 0.10
		openYaw := 1.78 // ~102 deg outward swing
		ca, sa := math.Cos(openYaw), math.Sin(openYaw)
		dcx := hingeX + ca*(doorW*0.5)
		dcz := hingeZ + sa*(doorW*0.5)
		mpklnAddBoxRotY(b.sootBrick, mpklnVec3{dcx, plinthH + doorRectH*0.55, dcz}, doorW, doorRectH+0.12, 0.08, -openYaw)
		for _, sy := range []float64{plinthH + 0.24, plinthH + 0.74} {
			mpklnAddBoxRotY(b.iron, mpklnVec3{dcx, sy, dcz}, doorW+0.02, 0.055, 0.11, -openYaw)
		}
		// Hinge knuckles.
		for _, sy := range []float64{plinthH + 0.24, plinthH + 0.74} {
			mpklnAddCylinder(b.iron, mpklnVec3{hingeX, sy - 0.04, hingeZ}, mpklnVec3{hingeX, sy + 0.04, hingeZ}, 0.03, 0.03, 8, true, true)
		}
	}

	// Interior kiln shelves and stacked pottery vessels (visible through open door).
	shelfY1 := plinthH + 0.42
	shelfY2 := plinthH + 0.88
	// Ceramic support stilts + refractory shelves.
	for _, sx := range []float64{-0.36, 0.36} {
		for _, sz := range []float64{-0.32, 0.26} {
			mpklnAddCylinder(b.clay, mpklnVec3{sx, plinthH + 0.06, sz}, mpklnVec3{sx, shelfY1, sz}, 0.04, 0.04, 8, true, true)
			mpklnAddCylinder(b.clay, mpklnVec3{sx, shelfY1 + 0.03, sz}, mpklnVec3{sx, shelfY2, sz}, 0.035, 0.035, 8, true, true)
		}
	}
	mpklnAddBox(b.clay, mpklnVec3{0, shelfY1 + 0.015, -0.02}, 0.96, 0.03, 0.80)
	mpklnAddBox(b.clay, mpklnVec3{0, shelfY2 + 0.015, -0.04}, 0.88, 0.03, 0.72)

	// Vessels stacked on interior shelves.
	mpklnAddAmphora(b.clay, mpklnVec3{-0.22, shelfY1 + 0.03, 0.12}, 0.12, 0.36, 14)
	mpklnAddAmphora(b.glaze, mpklnVec3{0.18, shelfY1 + 0.03, 0.08}, 0.13, 0.38, 14)
	mpklnAddBowl(b.glaze, mpklnVec3{0.0, shelfY2 + 0.03, 0.10}, 0.14, 0.16, 14)
	mpklnAddAmphora(b.clay, mpklnVec3{-0.20, shelfY2 + 0.03, -0.10}, 0.10, 0.28, 12)
	mpklnAddAmphora(b.glaze, mpklnVec3{0.22, shelfY2 + 0.03, -0.08}, 0.11, 0.30, 12)

	// Interior floor ember bed (glows when -lit).
	mpklnAddCylinder(b.ember, mpklnVec3{0, plinthH + 0.05, 0}, mpklnVec3{0, plinthH + 0.10, 0}, 0.56, 0.48, 14, false, true)

	// Three radial perimeter fireboxes around the kiln base (left, right, rear).
	fireboxAngles := []float64{0, math.Pi, -math.Pi * 0.5}
	for _, ang := range fireboxAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		dist := rOut + 0.16
		fx, fz := ca*dist, sa*dist
		yaw := -ang + math.Pi*0.5
		// Outer brick firebox housing.
		mpklnAddBoxRotY(b.firebrick, mpklnVec3{fx, plinthH + 0.28, fz}, 0.44, 0.56, 0.36, yaw)
		// Sooty stoking mouth recess + iron frame.
		mx, mz := ca*(dist+0.15), sa*(dist+0.15)
		mpklnAddBoxRotY(b.iron, mpklnVec3{mx, plinthH + 0.24, mz}, 0.30, 0.34, 0.06, yaw)
		// Glowing embers inside the firebox mouth.
		ex, ez := ca*(dist+0.16), sa*(dist+0.16)
		mpklnAddBoxRotY(b.ember, mpklnVec3{ex, plinthH + 0.16, ez}, 0.22, 0.16, 0.08, yaw)
	}

	// Exterior stacked split firewood pile on the right-front side (+X, +Z).
	mpklnAddFirewoodStack(b.wood, mpklnVec3{1.02, 0, 0.92}, 0.62, 0.48, 0.42, -0.45, rng)

	// Exterior unfired & glazed ceramic amphorae resting on the left-front side (-X, +Z).
	jitter := (rng.float64() - 0.5) * 0.08
	mpklnAddAmphora(b.clay, mpklnVec3{-0.98 + jitter, 0, 0.96}, 0.16, 0.48, 16)
	mpklnAddAmphora(b.glaze, mpklnVec3{-1.22, 0, 0.72 + jitter}, 0.13, 0.36, 14)
	mpklnAddBowl(b.clay, mpklnVec3{-0.84, 0, 1.18}, 0.14, 0.16, 14)
}

// mpklnBuildAnagama constructs a traditional East Asian sloping clay-and-brick
// tunnel wood-firing kiln with front stoking hearth, stacked firewood rack,
// side spy-holes, and rear chimney flue.
func mpklnBuildAnagama(b *mpklnBuckets, opts mpklnOptions, rng *mpklnRNG) {
	// Kiln runs along Z from front stoking hearth (+2.15) up-slope to rear chimney (-2.15).
	frontZ := 2.05
	rearZ := -1.85
	tunnelLen := frontZ - rearZ
	slopeRise := 0.88 // rises 0.88m from front to rear

	// Stepped stone/earthen hillside plinth supporting the sloping tunnel.
	steps := 6
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		zc := frontZ - (t0+t1)*0.5*tunnelLen
		stepH := 0.16 + t0*slopeRise
		stepLen := tunnelLen/float64(steps) + 0.08
		mpklnAddBox(b.stone, mpklnVec3{0, stepH * 0.5, zc}, 1.72, stepH, stepLen)
	}

	// Sloping arched barrel-vault tunnel chamber (outer firebrick & inner soot lining).
	mpklnAddSlopedVault(b.firebrick, frontZ, rearZ, 0.16, 0.16+slopeRise, 0.58, 0.78, 0.42, 16, 10)
	mpklnAddSlopedVault(b.sootBrick, frontZ-0.06, rearZ+0.06, 0.18, 0.18+slopeRise, 0.54, 0.58, 0.40, 14, 8)

	// Exterior masonry buttress ribs arching over the tunnel.
	for i := 1; i <= 4; i++ {
		t := float64(i) / 5.0
		rz := frontZ - t*tunnelLen
		ry := 0.16 + t*slopeRise
		mpklnAddArch(b.firebrick, mpklnVec3{0, ry + 0.42, rz}, 0.74, 0.16, 0.10, 14)
	}

	// Sloping interior chamber floor with stepped ceramic firing shelves.
	for i := 0; i < 4; i++ {
		t := (float64(i) + 0.65) / 4.5
		sz := frontZ - t*tunnelLen
		sy := 0.18 + t*slopeRise
		mpklnAddBox(b.sootBrick, mpklnVec3{0, sy, sz}, 1.06, 0.06, 0.78)
		// Ceramic vessels arrayed inside the sloping chamber.
		mpklnAddAmphora(b.clay, mpklnVec3{-0.22, sy + 0.03, sz + 0.10}, 0.11, 0.32, 12)
		mpklnAddAmphora(b.glaze, mpklnVec3{0.18, sy + 0.03, sz - 0.08}, 0.12, 0.34, 12)
	}

	// Front stoking hearth vestibule at +Z.
	hearthZ := frontZ + 0.26
	mpklnAddBox(b.stone, mpklnVec3{0, 0.08, hearthZ + 0.10}, 1.62, 0.16, 0.78)
	mpklnAddBox(b.firebrick, mpklnVec3{-0.62, 0.58, hearthZ - 0.06}, 0.28, 0.86, 0.50)
	mpklnAddBox(b.firebrick, mpklnVec3{0.62, 0.58, hearthZ - 0.06}, 0.28, 0.86, 0.50)
	mpklnAddArch(b.firebrick, mpklnVec3{0, 0.58, hearthZ - 0.04}, 0.48, 0.52, 0.24, 14)

	// Glowing firebox hearth bed right inside the stoking mouth.
	mpklnAddBox(b.ember, mpklnVec3{0, 0.24, frontZ - 0.12}, 0.82, 0.14, 0.64)

	// Front loading / stoking shutter door (closed or open).
	if !opts.open {
		// Brick-and-iron shutter seated in the arch with a lower stoking slot.
		mpklnAddBox(b.sootBrick, mpklnVec3{0, 0.66, hearthZ + 0.14}, 0.88, 0.62, 0.10)
		mpklnAddBox(b.iron, mpklnVec3{0, 0.44, hearthZ + 0.20}, 0.94, 0.06, 0.04)
		mpklnAddBox(b.iron, mpklnVec3{0, 0.82, hearthZ + 0.20}, 0.94, 0.06, 0.04)
		// Stoking iron damper plate leaning below.
		mpklnAddBox(b.iron, mpklnVec3{0, 0.27, hearthZ + 0.22}, 0.44, 0.20, 0.03)
	} else {
		// Shutter set aside to the left of the stoking mouth so the tunnel interior is visible.
		mpklnAddBoxRotY(b.sootBrick, mpklnVec3{-0.88, 0.48, hearthZ + 0.34}, 0.78, 0.64, 0.09, 0.68)
		mpklnAddBoxRotY(b.iron, mpklnVec3{-0.88, 0.48, hearthZ + 0.34}, 0.82, 0.06, 0.12, 0.68)
	}

	// Side spy-holes / side-stoking ports (3 per side along the tunnel flanks).
	for i := 0; i < 3; i++ {
		t := 0.22 + float64(i)*0.27
		pz := frontZ - t*tunnelLen
		py := 0.16 + t*slopeRise + 0.34
		for _, sx := range []float64{-1, 1} {
			px := sx * 0.80
			mpklnAddCylinder(b.firebrick, mpklnVec3{px - sx*0.08, py, pz}, mpklnVec3{px + sx*0.06, py, pz}, 0.10, 0.09, 10, true, true)
			if opts.lit {
				// Faint ember glow visible at the spy-hole aperture.
				mpklnAddCylinder(b.ember, mpklnVec3{px, py, pz}, mpklnVec3{px + sx*0.07, py, pz}, 0.055, 0.055, 8, false, true)
			} else {
				// Clay plug stopping the spy-hole.
				mpklnAddCylinder(b.clay, mpklnVec3{px + sx*0.04, py, pz}, mpklnVec3{px + sx*0.11, py, pz}, 0.055, 0.045, 8, false, true)
			}
		}
	}

	// Rear tapered brick chimney flue at -Z.
	chimZ := rearZ - 0.34
	chimBaseY := 0.16 + slopeRise
	mpklnAddBox(b.stone, mpklnVec3{0, chimBaseY * 0.5, chimZ}, 1.18, chimBaseY, 0.92)
	// Rear end-wall sealing the tunnel into the chimney.
	mpklnAddBox(b.firebrick, mpklnVec3{0, chimBaseY + 0.48, rearZ - 0.06}, 1.38, 0.96, 0.22)
	// Tapered square chimney shaft.
	mpklnAddTaperedBox(b.firebrick, mpklnVec3{0, chimBaseY, chimZ}, 0.84, 0.78, 0.56, 0.52, 1.32)
	// Corbeled chimney crown & dark soot flue interior.
	chimTopY := chimBaseY + 1.32
	mpklnAddBox(b.firebrick, mpklnVec3{0, chimTopY + 0.05, chimZ}, 0.68, 0.10, 0.64)
	mpklnAddBox(b.sootBrick, mpklnVec3{0, chimTopY + 0.06, chimZ}, 0.42, 0.10, 0.38)
	// Iron damper slide protruding from chimney side.
	mpklnAddBox(b.iron, mpklnVec3{0.34, chimBaseY + 0.54, chimZ}, 0.52, 0.03, 0.36)
	// Iron rain hood over chimney.
	for _, sx := range []float64{-0.22, 0.22} {
		for _, sz := range []float64{-0.20, 0.20} {
			mpklnAddCylinder(b.iron, mpklnVec3{sx, chimTopY + 0.08, chimZ + sz}, mpklnVec3{sx, chimTopY + 0.28, chimZ + sz}, 0.015, 0.015, 6, true, true)
		}
	}
	mpklnAddBox(b.iron, mpklnVec3{0, chimTopY + 0.29, chimZ}, 0.76, 0.04, 0.72)

	// Timber firewood rack with stacked split wood along the +X side.
	rackX := 1.06
	rackZ := 0.65
	// Four timber posts + top roof beam.
	for _, dz := range []float64{-0.58, 0.58} {
		mpklnAddBox(b.wood, mpklnVec3{rackX - 0.18, 0.58, rackZ + dz}, 0.06, 1.16, 0.06)
		mpklnAddBox(b.wood, mpklnVec3{rackX + 0.18, 0.52, rackZ + dz}, 0.06, 1.04, 0.06)
	}
	mpklnAddBox(b.wood, mpklnVec3{rackX, 0.10, rackZ}, 0.42, 0.05, 1.24)
	mpklnAddBox(b.wood, mpklnVec3{rackX, 1.14, rackZ}, 0.54, 0.05, 1.38)
	mpklnAddFirewoodStack(b.wood, mpklnVec3{rackX, 0.12, rackZ}, 0.36, 0.76, 1.08, math.Pi*0.5, rng)

	// Unfired & ash-glazed stoneware jars near the front-left unloading area (-X, +Z).
	jitter := (rng.float64() - 0.5) * 0.06
	mpklnAddAmphora(b.glaze, mpklnVec3{-0.96, 0, frontZ - 0.12 + jitter}, 0.15, 0.44, 14)
	mpklnAddAmphora(b.clay, mpklnVec3{-1.12, 0, frontZ - 0.48}, 0.13, 0.36, 14)
	mpklnAddBowl(b.glaze, mpklnVec3{-0.92, 0, frontZ + 0.32}, 0.15, 0.14, 14)
}

// mpklnBuildElectric constructs a modern studio top-loading octagonal stainless-steel
// ceramic kiln on a tubular steel stand with hinged lid, refractory firebrick lining,
// heating coils, digital pyrometer controller box, and glazed ceramic vessels.
func mpklnBuildElectric(b *mpklnBuckets, opts mpklnOptions, rng *mpklnRNG) {
	standH := 0.28
	drumH := 0.74
	rOut := 0.42
	rBrick := 0.39
	rIn := 0.32
	octSegs := 8

	// Tubular steel stand with 4 legs, rubber/iron feet, and lower storage shelf.
	legR := 0.36
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Cos(ang) * legR
		lz := math.Sin(ang) * legR
		// Leveling foot pad.
		mpklnAddCylinder(b.iron, mpklnVec3{lx, 0, lz}, mpklnVec3{lx, 0.025, lz}, 0.032, 0.028, 8, true, true)
		// Tubular leg.
		mpklnAddCylinder(b.iron, mpklnVec3{lx, 0.025, lz}, mpklnVec3{lx, standH, lz}, 0.022, 0.022, 8, true, true)
	}
	// Octagonal steel support ring & lower shelf.
	mpklnAddCylinder(b.iron, mpklnVec3{0, standH - 0.03, 0}, mpklnVec3{0, standH, 0}, rOut+0.01, rOut+0.01, octSegs, true, true)
	mpklnAddCylinder(b.iron, mpklnVec3{0, 0.09, 0}, mpklnVec3{0, 0.11, 0}, 0.36, 0.36, octSegs, true, true)

	// Extra refractory kiln shelf and glazed ceramic vessel stored on the lower stand shelf.
	mpklnAddCylinder(b.clay, mpklnVec3{-0.08, 0.11, 0.04}, mpklnVec3{-0.08, 0.135, 0.04}, 0.20, 0.20, 8, true, true)
	jitter := (rng.float64() - 0.5) * 0.03
	mpklnAddBowl(b.glaze, mpklnVec3{0.14 + jitter, 0.11, 0.12}, 0.09, 0.10, 14)

	// Refractory insulating firebrick floor slab.
	mpklnAddCylinder(b.firebrick, mpklnVec3{0, standH, 0}, mpklnVec3{0, standH + 0.07, 0}, rOut, rOut, octSegs, true, true)

	// Outer stainless-steel octagonal jacket wall.
	mpklnAddHollowArcCylinder(b.steel, mpklnVec3{0, standH + 0.01, 0}, rBrick, rOut, drumH, 0, math.Pi*2, octSegs)
	// Thick pale refractory firebrick inner wall.
	mpklnAddHollowArcCylinder(b.firebrick, mpklnVec3{0, standH + 0.07, 0}, rIn, rBrick, drumH-0.06, 0, math.Pi*2, octSegs)

	// Three stainless clamping bands with front toggle latches.
	for _, frac := range []float64{0.18, 0.52, 0.84} {
		by := standH + drumH*frac
		mpklnAddHollowArcCylinder(b.iron, mpklnVec3{0, by - 0.018, 0}, rOut-0.002, rOut+0.012, 0.036, 0, math.Pi*2, octSegs)
		mpklnAddBox(b.iron, mpklnVec3{0, by, rOut + 0.022}, 0.07, 0.045, 0.03)
	}

	// Interior recessed nichrome heating coils (4 horizontal rings lining the inner chamber).
	for i := 0; i < 4; i++ {
		cy := standH + 0.16 + float64(i)*0.15
		mpklnAddHollowArcCylinder(b.ember, mpklnVec3{0, cy - 0.012, 0}, rIn-0.014, rIn+0.004, 0.024, 0, math.Pi*2, octSegs)
	}

	// Interior ceramic kiln shelves on stilts with glazed bowls & vases (revealed when -open=true).
	shelf1Y := standH + 0.24
	shelf2Y := standH + 0.52
	for _, ang := range []float64{0, 2.094, 4.188} {
		px := math.Cos(ang) * 0.21
		pz := math.Sin(ang) * 0.21
		mpklnAddCylinder(b.clay, mpklnVec3{px, standH + 0.07, pz}, mpklnVec3{px, shelf1Y, pz}, 0.022, 0.022, 6, true, true)
		mpklnAddCylinder(b.clay, mpklnVec3{px, shelf1Y + 0.022, pz}, mpklnVec3{px, shelf2Y, pz}, 0.020, 0.020, 6, true, true)
	}
	mpklnAddCylinder(b.clay, mpklnVec3{0, shelf1Y, 0}, mpklnVec3{0, shelf1Y + 0.022, 0}, 0.27, 0.27, octSegs, true, true)
	mpklnAddCylinder(b.clay, mpklnVec3{0, shelf2Y, 0}, mpklnVec3{0, shelf2Y + 0.022, 0}, 0.27, 0.27, octSegs, true, true)

	// Glazed pottery on the top and middle interior shelves.
	mpklnAddAmphora(b.glaze, mpklnVec3{-0.09, shelf2Y + 0.022, 0.04}, 0.075, 0.20, 14)
	mpklnAddBowl(b.glaze, mpklnVec3{0.10, shelf2Y + 0.022, -0.04}, 0.085, 0.09, 14)
	mpklnAddBowl(b.clay, mpklnVec3{0.02, shelf2Y + 0.022, 0.13}, 0.065, 0.08, 12)
	mpklnAddAmphora(b.clay, mpklnVec3{0.0, shelf1Y + 0.022, 0.0}, 0.08, 0.21, 12)

	// Rear spring-assisted hinge assembly at -Z.
	hingeY := standH + drumH + 0.01
	hingeZ := -rOut - 0.02
	mpklnAddBox(b.iron, mpklnVec3{0, hingeY - 0.06, hingeZ - 0.02}, 0.22, 0.14, 0.06)
	mpklnAddCylinder(b.iron, mpklnVec3{-0.12, hingeY, hingeZ}, mpklnVec3{0.12, hingeY, hingeZ}, 0.018, 0.018, 8, true, true)

	// Hinged octagonal lid (closed flat or propped open ~78 deg toward -Z).
	lidThick := 0.075
	if !opts.open {
		// Stainless lid rim + refractory firebrick lid slab.
		mpklnAddHollowArcCylinder(b.steel, mpklnVec3{0, hingeY, 0}, rBrick, rOut+0.01, lidThick, 0, math.Pi*2, octSegs)
		mpklnAddCylinder(b.firebrick, mpklnVec3{0, hingeY + 0.005, 0}, mpklnVec3{0, hingeY + lidThick - 0.005, 0}, rBrick+0.005, rBrick+0.005, octSegs, true, true)
		// Top stainless cover sheet.
		mpklnAddCylinder(b.steel, mpklnVec3{0, hingeY + lidThick - 0.006, 0}, mpklnVec3{0, hingeY + lidThick + 0.004, 0}, rOut+0.01, rOut+0.01, octSegs, true, true)
		// Front lift handle & top vent peephole cap.
		mpklnAddBox(b.iron, mpklnVec3{-0.10, hingeY + lidThick*0.5, rOut + 0.04}, 0.025, 0.025, 0.07)
		mpklnAddBox(b.iron, mpklnVec3{0.10, hingeY + lidThick*0.5, rOut + 0.04}, 0.025, 0.025, 0.07)
		mpklnAddBox(b.iron, mpklnVec3{0, hingeY + lidThick*0.5, rOut + 0.075}, 0.23, 0.028, 0.028)
		mpklnAddCylinder(b.iron, mpklnVec3{0, hingeY + lidThick, 0}, mpklnVec3{0, hingeY + lidThick + 0.035, 0}, 0.045, 0.04, 10, true, true)
	} else {
		// Lid pivoted open around the rear hinge (0, hingeY, hingeZ) by -78 deg around X.
		openAng := -1.36 // ~-78 deg: tilts +Z edge up and back
		lidCenterLocal := mpklnVec3{0, lidThick * 0.5, rOut + 0.02}
		rotPt := func(local mpklnVec3) mpklnVec3 {
			ca, sa := math.Cos(openAng), math.Sin(openAng)
			ry := local.y*ca - local.z*sa
			rz := local.y*sa + local.z*ca
			return mpklnVec3{local.x, hingeY + ry, hingeZ + rz}
		}
		// Build octagonal lid prism rotated around X via mpklnAddBoxRotX layers (octagonal approximation via 2 crossed boxes + rim).
		c := rotPt(lidCenterLocal)
		mpklnAddBoxRotX(b.steel, c, rOut*1.86, lidThick, rOut*1.86, openAng)
		mpklnAddBoxRotX(b.firebrick, rotPt(mpklnVec3{0, lidThick * 0.35, rOut + 0.02}), rIn*1.92, lidThick*0.75, rIn*1.92, openAng)
		// Front handle now perched at the top of the open lid.
		mpklnAddBoxRotX(b.iron, rotPt(mpklnVec3{0, lidThick * 0.5, rOut*2.0 + 0.05}), 0.22, 0.03, 0.04, openAng)
		// Rear lid support strut.
		mpklnAddCylinder(b.iron, mpklnVec3{0.20, hingeY - 0.14, hingeZ + 0.02}, rotPt(mpklnVec3{0.20, 0, 0.36}), 0.012, 0.012, 6, true, true)
	}

	// Side-mounted digital pyrometer & controller box on +X flank.
	ctrlX := rOut + 0.09
	ctrlY := standH + drumH*0.56
	// Sloped stainless control housing.
	mpklnAddBox(b.steel, mpklnVec3{ctrlX, ctrlY, 0}, 0.15, 0.42, 0.24)
	// Dark control faceplate bezel on the outer +X face.
	mpklnAddBox(b.iron, mpklnVec3{ctrlX + 0.075, ctrlY + 0.02, 0}, 0.016, 0.34, 0.20)
	// Digital LED pyrometer temperature readout (glows when -lit).
	mpklnAddBox(b.ember, mpklnVec3{ctrlX + 0.085, ctrlY + 0.11, 0}, 0.012, 0.065, 0.13)
	// Keypad buttons (3x3 grid).
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			by := ctrlY - 0.01 - float64(r)*0.045
			bz := -0.05 + float64(c)*0.05
			mpklnAddBox(b.steel, mpklnVec3{ctrlX + 0.086, by, bz}, 0.012, 0.028, 0.032)
		}
	}
	// Armored power conduit running down from controller box.
	mpklnAddCylinder(b.iron, mpklnVec3{ctrlX, ctrlY - 0.21, -0.04}, mpklnVec3{ctrlX, 0.06, -0.04}, 0.018, 0.018, 8, true, true)
}

// --- Ceramic & prop helpers ---

func mpklnAddAmphora(s *mpklnSubmesh, base mpklnVec3, maxR, height float64, segs int) {
	prof := []mpklnLathePt{
		{r: 0, y: 0},
		{r: maxR * 0.56, y: 0},
		{r: maxR * 0.62, y: height * 0.08},
		{r: maxR * 0.96, y: height * 0.38},
		{r: maxR, y: height * 0.56},
		{r: maxR * 0.72, y: height * 0.74},
		{r: maxR * 0.38, y: height * 0.86},
		{r: maxR * 0.46, y: height * 0.98},
		{r: maxR * 0.36, y: height},
		{r: maxR * 0.30, y: height * 0.86},
	}
	mpklnAddLathe(s, base, prof, segs)
}

func mpklnAddBowl(s *mpklnSubmesh, base mpklnVec3, maxR, height float64, segs int) {
	prof := []mpklnLathePt{
		{r: 0, y: 0},
		{r: maxR * 0.55, y: 0},
		{r: maxR * 0.86, y: height * 0.35},
		{r: maxR, y: height * 0.85},
		{r: maxR * 0.96, y: height},
		{r: maxR * 0.84, y: height},
		{r: maxR * 0.70, y: height * 0.38},
		{r: 0, y: height * 0.16},
	}
	mpklnAddLathe(s, base, prof, segs)
}

func mpklnAddFirewoodStack(s *mpklnSubmesh, baseCenter mpklnVec3, stackW, stackH, logLen, yaw float64, rng *mpklnRNG) {
	logR := 0.055
	cols := int(math.Max(2, math.Floor(stackW/(logR*2.1))))
	rows := int(math.Max(2, math.Floor(stackH/(logR*1.85))))
	ca, sa := math.Cos(yaw), math.Sin(yaw)

	for row := 0; row < rows; row++ {
		nCols := cols
		if row%2 == 1 && cols > 2 {
			nCols = cols - 1
		}
		for col := 0; col < nCols; col++ {
			fx := (float64(col) - float64(nCols-1)*0.5) * (logR * 2.05)
			fy := logR + float64(row)*(logR*1.78)
			rJitter := logR * (0.88 + rng.float64()*0.22)
			zOff := (rng.float64() - 0.5) * 0.06

			p0Local := mpklnVec3{fx, fy, -logLen*0.5 + zOff}
			p1Local := mpklnVec3{fx, fy, logLen*0.5 + zOff}
			p0 := mpklnVec3{
				baseCenter.x + p0Local.x*ca - p0Local.z*sa,
				baseCenter.y + p0Local.y,
				baseCenter.z + p0Local.x*sa + p0Local.z*ca,
			}
			p1 := mpklnVec3{
				baseCenter.x + p1Local.x*ca - p1Local.z*sa,
				baseCenter.y + p1Local.y,
				baseCenter.z + p1Local.x*sa + p1Local.z*ca,
			}
			mpklnAddCylinder(s, p0, p1, rJitter, rJitter*0.95, 7, true, true)
		}
	}
}

// --- Geometry primitives ---

type mpklnVec3 struct {
	x, y, z float64
}

type mpklnLathePt struct {
	r, y float64
}

type mpklnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mpklnSubmesh) addVertex(p, n mpklnVec3, u, v float64) uint32 {
	nx, ny, nz := mpklnNormalize3(n.x, n.y, n.z)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mpklnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mpklnSubmesh) addQuad(a, b, c, d, n mpklnVec3, uScale, vScale float64) {
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, uScale, 0)
	i2 := s.addVertex(c, n, uScale, vScale)
	i3 := s.addVertex(d, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mpklnAddBox(s *mpklnSubmesh, c mpklnVec3, wx, hy, dz float64) {
	mpklnAddBoxRotY(s, c, wx, hy, dz, 0)
}

func mpklnAddBoxRotY(s *mpklnSubmesh, c mpklnVec3, wx, hy, dz, yaw float64) {
	hx, hh, hz := wx*0.5, hy*0.5, dz*0.5
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) mpklnVec3 {
		return mpklnVec3{
			x: c.x + lx*ca + lz*sa,
			y: c.y + ly,
			z: c.z - lx*sa + lz*ca,
		}
	}
	xn := func(nx, ny, nz float64) mpklnVec3 {
		return mpklnVec3{
			x: nx*ca + nz*sa,
			y: ny,
			z: -nx*sa + nz*ca,
		}
	}

	// +Z front
	s.addQuad(xf(-hx, -hh, hz), xf(hx, -hh, hz), xf(hx, hh, hz), xf(-hx, hh, hz), xn(0, 0, 1), wx, hy)
	// -Z back
	s.addQuad(xf(hx, -hh, -hz), xf(-hx, -hh, -hz), xf(-hx, hh, -hz), xf(hx, hh, -hz), xn(0, 0, -1), wx, hy)
	// +X right
	s.addQuad(xf(hx, -hh, hz), xf(hx, -hh, -hz), xf(hx, hh, -hz), xf(hx, hh, hz), xn(1, 0, 0), dz, hy)
	// -X left
	s.addQuad(xf(-hx, -hh, -hz), xf(-hx, -hh, hz), xf(-hx, hh, hz), xf(-hx, hh, -hz), xn(-1, 0, 0), dz, hy)
	// +Y top
	s.addQuad(xf(-hx, hh, hz), xf(hx, hh, hz), xf(hx, hh, -hz), xf(-hx, hh, -hz), xn(0, 1, 0), wx, dz)
	// -Y bottom
	s.addQuad(xf(-hx, -hh, -hz), xf(hx, -hh, -hz), xf(hx, -hh, hz), xf(-hx, -hh, hz), xn(0, -1, 0), wx, dz)
}

func mpklnAddBoxRotX(s *mpklnSubmesh, c mpklnVec3, wx, hy, dz, pitch float64) {
	hx, hh, hz := wx*0.5, hy*0.5, dz*0.5
	ca, sa := math.Cos(pitch), math.Sin(pitch)
	xf := func(lx, ly, lz float64) mpklnVec3 {
		return mpklnVec3{
			x: c.x + lx,
			y: c.y + ly*ca - lz*sa,
			z: c.z + ly*sa + lz*ca,
		}
	}
	xn := func(nx, ny, nz float64) mpklnVec3 {
		return mpklnVec3{
			x: nx,
			y: ny*ca - nz*sa,
			z: ny*sa + nz*ca,
		}
	}

	s.addQuad(xf(-hx, -hh, hz), xf(hx, -hh, hz), xf(hx, hh, hz), xf(-hx, hh, hz), xn(0, 0, 1), wx, hy)
	s.addQuad(xf(hx, -hh, -hz), xf(-hx, -hh, -hz), xf(-hx, hh, -hz), xf(hx, hh, -hz), xn(0, 0, -1), wx, hy)
	s.addQuad(xf(hx, -hh, hz), xf(hx, -hh, -hz), xf(hx, hh, -hz), xf(hx, hh, hz), xn(1, 0, 0), dz, hy)
	s.addQuad(xf(-hx, -hh, -hz), xf(-hx, -hh, hz), xf(-hx, hh, hz), xf(-hx, hh, -hz), xn(-1, 0, 0), dz, hy)
	s.addQuad(xf(-hx, hh, hz), xf(hx, hh, hz), xf(hx, hh, -hz), xf(-hx, hh, -hz), xn(0, 1, 0), wx, dz)
	s.addQuad(xf(-hx, -hh, -hz), xf(hx, -hh, -hz), xf(hx, -hh, hz), xf(-hx, -hh, hz), xn(0, -1, 0), wx, dz)
}

func mpklnAddTaperedBox(s *mpklnSubmesh, baseCenter mpklnVec3, bw, bd, tw, td, h float64) {
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5
	y0, y1 := baseCenter.y, baseCenter.y+h
	cx, cz := baseCenter.x, baseCenter.z

	bfl := mpklnVec3{cx - hbw, y0, cz + hbd}
	bfr := mpklnVec3{cx + hbw, y0, cz + hbd}
	bbr := mpklnVec3{cx + hbw, y0, cz - hbd}
	bbl := mpklnVec3{cx - hbw, y0, cz - hbd}

	tfl := mpklnVec3{cx - htw, y1, cz + htd}
	tfr := mpklnVec3{cx + htw, y1, cz + htd}
	tbr := mpklnVec3{cx + htw, y1, cz - htd}
	tbl := mpklnVec3{cx - htw, y1, cz - htd}

	s.addQuad(bfl, bfr, tfr, tfl, mpklnTriNormal(bfl, bfr, tfr), bw, h)
	s.addQuad(bfr, bbr, tbr, tfr, mpklnTriNormal(bfr, bbr, tbr), bd, h)
	s.addQuad(bbr, bbl, tbl, tbr, mpklnTriNormal(bbr, bbl, tbl), bw, h)
	s.addQuad(bbl, bfl, tfl, tbl, mpklnTriNormal(bbl, bfl, tfl), bd, h)
	s.addQuad(tfl, tfr, tbr, tbl, mpklnVec3{0, 1, 0}, tw, td)
	s.addQuad(bbl, bbr, bfr, bfl, mpklnVec3{0, -1, 0}, bw, bd)
}

func mpklnAddCylinder(s *mpklnSubmesh, p0, p1 mpklnVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	ref := mpklnVec3{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = mpklnVec3{1, 0, 0}
	}
	ux, uy, uz := mpklnNormalize3(
		ref.y*az-ref.z*ay,
		ref.z*ax-ref.x*az,
		ref.x*ay-ref.y*ax,
	)
	vx, vy, vz := mpklnNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := mpklnVec3{c0*ux + s0*vx, c0*uy + s0*vy, c0*uz + s0*vz}
		d1 := mpklnVec3{c1*ux + s1*vx, c1*uy + s1*vy, c1*uz + s1*vz}

		b0 := mpklnVec3{p0.x + d0.x*r0, p0.y + d0.y*r0, p0.z + d0.z*r0}
		b1 := mpklnVec3{p0.x + d1.x*r0, p0.y + d1.y*r0, p0.z + d1.z*r0}
		top0 := mpklnVec3{p1.x + d0.x*r1, p1.y + d0.y*r1, p1.z + d0.z*r1}
		top1 := mpklnVec3{p1.x + d1.x*r1, p1.y + d1.y*r1, p1.z + d1.z*r1}

		n0 := mpklnVec3{d0.x + ax*slope, d0.y + ay*slope, d0.z + az*slope}
		n1 := mpklnVec3{d1.x + ax*slope, d1.y + ay*slope, d1.z + az*slope}

		i0 := s.addVertex(b0, n0, t0, 0)
		i1 := s.addVertex(b1, n1, t1, 0)
		i2 := s.addVertex(top1, n1, t1, length)
		i3 := s.addVertex(top0, n0, t0, length)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)

		if cap0 && r0 > 1e-6 {
			cn := mpklnVec3{-ax, -ay, -az}
			ic := s.addVertex(p0, cn, 0.5, 0.5)
			ia := s.addVertex(b1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			ib := s.addVertex(b0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			s.addTri(ic, ia, ib)
		}
		if cap1 && r1 > 1e-6 {
			cn := mpklnVec3{ax, ay, az}
			ic := s.addVertex(p1, cn, 0.5, 0.5)
			ia := s.addVertex(top0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			ib := s.addVertex(top1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			s.addTri(ic, ia, ib)
		}
	}
}

// mpklnAddHollowArcCylinder builds a thick vertical cylindrical wall spanning
// angles [startAng, endAng] around the Y axis (angle 0 = +X, pi/2 = +Z).
func mpklnAddHollowArcCylinder(s *mpklnSubmesh, base mpklnVec3, rIn, rOut, height, startAng, endAng float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	span := endAng - startAng
	if span <= 1e-6 {
		return
	}
	full := span >= math.Pi*2-1e-4
	y0, y1 := base.y, base.y+height

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + t0*span
		a1 := startAng + t1*span
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		outB0 := mpklnVec3{base.x + c0*rOut, y0, base.z + s0*rOut}
		outB1 := mpklnVec3{base.x + c1*rOut, y0, base.z + s1*rOut}
		outT0 := mpklnVec3{base.x + c0*rOut, y1, base.z + s0*rOut}
		outT1 := mpklnVec3{base.x + c1*rOut, y1, base.z + s1*rOut}

		inB0 := mpklnVec3{base.x + c0*rIn, y0, base.z + s0*rIn}
		inB1 := mpklnVec3{base.x + c1*rIn, y0, base.z + s1*rIn}
		inT0 := mpklnVec3{base.x + c0*rIn, y1, base.z + s0*rIn}
		inT1 := mpklnVec3{base.x + c1*rIn, y1, base.z + s1*rIn}

		// Outer face (outward normal).
		nOut0 := mpklnVec3{c0, 0, s0}
		nOut1 := mpklnVec3{c1, 0, s1}
		o0 := s.addVertex(outB0, nOut0, t0, 0)
		o1 := s.addVertex(outB1, nOut1, t1, 0)
		o2 := s.addVertex(outT1, nOut1, t1, height)
		o3 := s.addVertex(outT0, nOut0, t0, height)
		s.addTri(o0, o2, o1)
		s.addTri(o0, o3, o2)

		// Inner face (inward normal).
		nIn0 := mpklnVec3{-c0, 0, -s0}
		nIn1 := mpklnVec3{-c1, 0, -s1}
		i0 := s.addVertex(inB0, nIn0, t0, 0)
		i1 := s.addVertex(inB1, nIn1, t1, 0)
		i2 := s.addVertex(inT1, nIn1, t1, height)
		i3 := s.addVertex(inT0, nIn0, t0, height)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)

		// Top rim (+Y) and bottom rim (-Y).
		s.addQuad(inT0, inT1, outT1, outT0, mpklnVec3{0, 1, 0}, 0.2, rOut-rIn)
		s.addQuad(outB0, outB1, inB1, inB0, mpklnVec3{0, -1, 0}, 0.2, rOut-rIn)
	}

	if !full {
		// End jamb caps at startAng and endAng.
		cs, ss := math.Cos(startAng), math.Sin(startAng)
		ce, se := math.Cos(endAng), math.Sin(endAng)
		sInB := mpklnVec3{base.x + cs*rIn, y0, base.z + ss*rIn}
		sOutB := mpklnVec3{base.x + cs*rOut, y0, base.z + ss*rOut}
		sOutT := mpklnVec3{base.x + cs*rOut, y1, base.z + ss*rOut}
		sInT := mpklnVec3{base.x + cs*rIn, y1, base.z + ss*rIn}
		s.addQuad(sInB, sInT, sOutT, sOutB, mpklnVec3{ss, 0, -cs}, height, rOut-rIn)

		eInB := mpklnVec3{base.x + ce*rIn, y0, base.z + se*rIn}
		eOutB := mpklnVec3{base.x + ce*rOut, y0, base.z + se*rOut}
		eOutT := mpklnVec3{base.x + ce*rOut, y1, base.z + se*rOut}
		eInT := mpklnVec3{base.x + ce*rIn, y1, base.z + se*rIn}
		s.addQuad(eOutB, eOutT, eInT, eInB, mpklnVec3{-se, 0, ce}, height, rOut-rIn)
	}
}

func mpklnAddLathe(s *mpklnSubmesh, base mpklnVec3, profile []mpklnLathePt, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for r := 0; r < len(profile)-1; r++ {
		p0 := profile[r]
		p1 := profile[r+1]
		dr := p1.r - p0.r
		dy := p1.y - p0.y
		segLen := math.Sqrt(dr*dr + dy*dy)
		if segLen < 1e-8 {
			continue
		}
		// Outward radial normal component = dy/segLen, vertical component = -dr/segLen.
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float64(r) / float64(len(profile)-1)
		v1 := float64(r+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			a0 := t0 * 2 * math.Pi
			a1 := t1 * 2 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			q00 := mpklnVec3{base.x + c0*p0.r, base.y + p0.y, base.z + s0*p0.r}
			q10 := mpklnVec3{base.x + c1*p0.r, base.y + p0.y, base.z + s1*p0.r}
			q11 := mpklnVec3{base.x + c1*p1.r, base.y + p1.y, base.z + s1*p1.r}
			q01 := mpklnVec3{base.x + c0*p1.r, base.y + p1.y, base.z + s0*p1.r}

			n0 := mpklnVec3{c0 * nr, ny, s0 * nr}
			n1 := mpklnVec3{c1 * nr, ny, s1 * nr}

			if p0.r < 1e-6 && p1.r >= 1e-6 {
				ia := s.addVertex(q00, n0, t0, v0)
				ib := s.addVertex(q11, n1, t1, v1)
				ic := s.addVertex(q01, n0, t0, v1)
				s.addTri(ia, ic, ib)
			} else if p1.r < 1e-6 && p0.r >= 1e-6 {
				ia := s.addVertex(q00, n0, t0, v0)
				ib := s.addVertex(q10, n1, t1, v0)
				ic := s.addVertex(q01, n0, t0, v1)
				s.addTri(ia, ic, ib)
			} else {
				i0 := s.addVertex(q00, n0, t0, v0)
				i1 := s.addVertex(q10, n1, t1, v0)
				i2 := s.addVertex(q11, n1, t1, v1)
				i3 := s.addVertex(q01, n0, t0, v1)
				s.addTri(i0, i2, i1)
				s.addTri(i0, i3, i2)
			}
		}
	}
}

func mpklnAddArch(s *mpklnSubmesh, center mpklnVec3, radius, depth, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rIn := radius
	rOut := radius + thickness
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := mpklnVec3{center.x + c0*rIn, center.y + s0*rIn, center.z + hz}
		in1F := mpklnVec3{center.x + c1*rIn, center.y + s1*rIn, center.z + hz}
		out0F := mpklnVec3{center.x + c0*rOut, center.y + s0*rOut, center.z + hz}
		out1F := mpklnVec3{center.x + c1*rOut, center.y + s1*rOut, center.z + hz}

		in0B := mpklnVec3{center.x + c0*rIn, center.y + s0*rIn, center.z - hz}
		in1B := mpklnVec3{center.x + c1*rIn, center.y + s1*rIn, center.z - hz}
		out0B := mpklnVec3{center.x + c0*rOut, center.y + s0*rOut, center.z - hz}
		out1B := mpklnVec3{center.x + c1*rOut, center.y + s1*rOut, center.z - hz}

		s.addQuad(in0F, out0F, out1F, in1F, mpklnVec3{0, 0, 1}, thickness, 0.2)
		s.addQuad(out0B, in0B, in1B, out1B, mpklnVec3{0, 0, -1}, thickness, 0.2)

		am := (a0 + a1) * 0.5
		nOut := mpklnVec3{math.Cos(am), math.Sin(am), 0}
		nIn := mpklnVec3{-math.Cos(am), -math.Sin(am), 0}
		s.addQuad(out0B, out1B, out1F, out0F, nOut, 0.2, depth)
		s.addQuad(in0F, in1F, in1B, in0B, nIn, 0.2, depth)
	}
}

// mpklnAddSlopedVault builds a thick arched tunnel vault rising from (frontZ, yFront)
// to (rearZ, yRear) with vertical side walls of height wallH below the semicircular arch.
func mpklnAddSlopedVault(s *mpklnSubmesh, frontZ, rearZ, yFront, yRear, rIn, rOut, wallH float64, archSegs, lenSegs int) {
	if archSegs < 6 {
		archSegs = 6
	}
	if lenSegs < 2 {
		lenSegs = 2
	}
	// Profile points along the cross-section from right base (-angle 0) over arch to left base (angle pi).
	type profPt struct {
		ox, oy float64
		ix, iy float64
	}
	pts := make([]profPt, 0, archSegs+3)
	pts = append(pts, profPt{ox: rOut, oy: 0, ix: rIn, iy: 0})
	for i := 0; i <= archSegs; i++ {
		a := float64(i) / float64(archSegs) * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		pts = append(pts, profPt{
			ox: ca * rOut,
			oy: wallH + sa*rOut,
			ix: ca * rIn,
			iy: wallH + sa*rIn,
		})
	}
	pts = append(pts, profPt{ox: -rOut, oy: 0, ix: -rIn, iy: 0})

	for j := 0; j < lenSegs; j++ {
		t0 := float64(j) / float64(lenSegs)
		t1 := float64(j+1) / float64(lenSegs)
		z0 := frontZ + (rearZ-frontZ)*t0
		z1 := frontZ + (rearZ-frontZ)*t1
		y0 := yFront + (yRear-yFront)*t0
		y1 := yFront + (yRear-yFront)*t1

		for i := 0; i < len(pts)-1; i++ {
			pA, pB := pts[i], pts[i+1]

			oA0 := mpklnVec3{pA.ox, y0 + pA.oy, z0}
			oB0 := mpklnVec3{pB.ox, y0 + pB.oy, z0}
			oB1 := mpklnVec3{pB.ox, y1 + pB.oy, z1}
			oA1 := mpklnVec3{pA.ox, y1 + pA.oy, z1}
			s.addQuad(oB0, oA0, oA1, oB1, mpklnTriNormal(oB0, oA0, oA1), 0.25, 0.35)

			iA0 := mpklnVec3{pA.ix, y0 + pA.iy, z0}
			iB0 := mpklnVec3{pB.ix, y0 + pB.iy, z0}
			iB1 := mpklnVec3{pB.ix, y1 + pB.iy, z1}
			iA1 := mpklnVec3{pA.ix, y1 + pA.iy, z1}
			s.addQuad(iA0, iB0, iB1, iA1, mpklnTriNormal(iA0, iB0, iB1), 0.25, 0.35)

			// Front (+Z) and rear (-Z) cross-section end caps.
			if j == 0 {
				s.addQuad(iA0, oA0, oB0, iB0, mpklnVec3{0, 0, 1}, rOut-rIn, 0.2)
			}
			if j == lenSegs-1 {
				s.addQuad(oA1, iA1, iB1, oB1, mpklnVec3{0, 0, -1}, rOut-rIn, 0.2)
			}
		}
	}
}

// --- Math, color, RNG, and file helpers ---

type mpklnRNG struct {
	state uint64
}

func mpklnNewRNG(seed int64) *mpklnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mpklnRNG{state: s}
}

func (r *mpklnRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpklnRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mpklnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpklnTriNormal(a, b, c mpklnVec3) mpklnVec3 {
	ux, uy, uz := b.x-a.x, b.y-a.y, b.z-a.z
	vx, vy, vz := c.x-a.x, c.y-a.y, c.z-a.z
	nx, ny, nz := mpklnNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
	return mpklnVec3{nx, ny, nz}
}

func mpklnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpklnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpklnHexToLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpklnSRGBToLinear(float64(r) / 255.0),
		mpklnSRGBToLinear(float64(g) / 255.0),
		mpklnSRGBToLinear(float64(b) / 255.0),
	}
}

func mpklnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-potterykiln-*.tmp")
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
