package meshso

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"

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
	mslpDefaultStyle  = "outpost"
	mslpDefaultWidth  = 3.6
	mslpDefaultDepth  = 2.2
	mslpDefaultHeight = 2.8
	mslpDefaultPanels = 4
	mslpDefaultTilt   = 28.0
	mslpDefaultDeploy = 1.0
	mslpDefaultSeed   = int64(1)

	mslpMinPanels = 2
	mslpMaxPanels = 8
	mslpMinTilt   = -60.0
	mslpMaxTilt   = 60.0
)

type mslpOptions struct {
	Style          string
	Width          float64
	Depth          float64
	Height         float64
	Panels         int
	PanelsExplicit bool
	Tilt           float64
	Deploy         float64
	Seed           int64
}

type mslpReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Panels      int        `json:"panels"`
	Tilt        float64    `json:"tilt"`
	Deploy      float64    `json:"deploy"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mslpResult struct {
	clikit.Result
	mslpReport
}

// mslpStyles maps the -style values of gen mesh solararray that build the deployable outpost power pod, orbital space-station dual wing and hex-petal sun-tracking heliostat kiln gen mesh solarpod made, before it was merged into solararray, to that builder's own style names.
var mslpStyles = map[string]string{"outpost": "outpost", "dual-wing": "orbital", "hex-petal": "tracker"}

// mslpOnly are the flags that only those styles read.
var mslpOnly = []string{"deploy"}

// mslpFlags are those styles' own flags.
type mslpFlags struct {
	deploy float64
}

func (f *mslpFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.deploy, "deploy", mslpDefaultDeploy, "with -style outpost, dual-wing or hex-petal, wing deployment `ratio` in [0, 1] (0=stowed, 1=deployed)")
}

// mslpArgs are the solar array flags those styles read besides their own.
type mslpArgs struct {
	style                string
	width, depth, height float64
	panels               int
	tilt                 float64
	seed                 int64
	out                  string
	asJSON               bool
	flags                mslpFlags
}

// mslpRun builds -style outpost, dual-wing or hex-petal with those builds' own defaults for every flag left unset: 3.6 m wide, 2.2 m deep, 2.8 m high, tilted 28 degrees, fully deployed, seed 1 and each style's own panel count.
func mslpRun(a *clikit.IO, set map[string]bool, v mslpArgs) error {
	for _, name := range []string{"material", "lit", "yaw", "cell-color", "frame-color", "base-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	width := mslraPick(set, "width", v.width, mslpDefaultWidth)
	depth := mslraPick(set, "depth", v.depth, mslpDefaultDepth)
	height := mslraPick(set, "height", v.height, mslpDefaultHeight)
	panels := mslraPick(set, "panels", v.panels, mslpDefaultPanels)
	tilt := mslraPick(set, "tilt", v.tilt, mslpDefaultTilt)
	seed := mslraPick(set, "seed", v.seed, mslpDefaultSeed)
	deploy := v.flags.deploy

	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0 with -style %s, got %v", v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return clikit.Usagef("-depth must be finite and > 0 with -style %s, got %v", v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.style, height)
	}
	if panels < mslpMinPanels || panels > mslpMaxPanels {
		return clikit.Usagef("-panels must be in [%d, %d] with -style %s, got %d", mslpMinPanels, mslpMaxPanels, v.style, panels)
	}
	if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mslpMinTilt || tilt > mslpMaxTilt {
		return clikit.Usagef("-tilt must be finite and in [%g, %g] with -style %s, got %v", mslpMinTilt, mslpMaxTilt, v.style, tilt)
	}
	if math.IsNaN(deploy) || math.IsInf(deploy, 0) || deploy < 0 || deploy > 1 {
		return clikit.Usagef("-deploy must be finite and in [0, 1], got %v", deploy)
	}

	opts := mslpOptions{
		Style:          mslpStyles[v.style],
		Width:          width,
		Depth:          depth,
		Height:         height,
		Panels:         panels,
		PanelsExplicit: set["panels"],
		Tilt:           tilt,
		Deploy:         deploy,
		Seed:           seed,
	}

	rep, err := mslpWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mslpResult{
		Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsolararray"},
		mslpReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, panels=%d, tilt=%.1f, deploy=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Panels, rep.Tilt, rep.Deploy, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// --- Material & Submesh Accumulators ---

type mslpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mslpSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	n := mslpNorm3([3]float64{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mslpSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || c == a {
		return
	}
	s.indices = append(s.indices, a, b, c)
}

type mslpMatSet struct {
	cell     *mslpSubmesh
	grid     *mslpSubmesh
	kapton   *mslpSubmesh
	truss    *mslpSubmesh
	housing  *mslpSubmesh
	dark     *mslpSubmesh
	ledGreen *mslpSubmesh
	ledAmber *mslpSubmesh
}

func mslpNewMatSet() *mslpMatSet {
	return &mslpMatSet{
		cell:     &mslpSubmesh{},
		grid:     &mslpSubmesh{},
		kapton:   &mslpSubmesh{},
		truss:    &mslpSubmesh{},
		housing:  &mslpSubmesh{},
		dark:     &mslpSubmesh{},
		ledGreen: &mslpSubmesh{},
		ledAmber: &mslpSubmesh{},
	}
}

func (m *mslpMatSet) all() []*mslpSubmesh {
	return []*mslpSubmesh{
		m.cell,
		m.grid,
		m.kapton,
		m.truss,
		m.housing,
		m.dark,
		m.ledGreen,
		m.ledAmber,
	}
}

// mslpFrame supports exact nested rotation composition for articulated solar wings and petals.
type mslpFrame struct {
	origin [3]float64
	basisX [3]float64
	basisY [3]float64
	basisZ [3]float64
}

func mslpIdentityFrame() mslpFrame {
	return mslpFrame{
		origin: [3]float64{0, 0, 0},
		basisX: [3]float64{1, 0, 0},
		basisY: [3]float64{0, 1, 0},
		basisZ: [3]float64{0, 0, 1},
	}
}

func (f mslpFrame) applyPoint(p [3]float64) [3]float64 {
	return [3]float64{
		f.origin[0] + f.basisX[0]*p[0] + f.basisY[0]*p[1] + f.basisZ[0]*p[2],
		f.origin[1] + f.basisX[1]*p[0] + f.basisY[1]*p[1] + f.basisZ[1]*p[2],
		f.origin[2] + f.basisX[2]*p[0] + f.basisY[2]*p[1] + f.basisZ[2]*p[2],
	}
}

func (f mslpFrame) applyDir(v [3]float64) [3]float64 {
	return [3]float64{
		f.basisX[0]*v[0] + f.basisY[0]*v[1] + f.basisZ[0]*v[2],
		f.basisX[1]*v[0] + f.basisY[1]*v[1] + f.basisZ[1]*v[2],
		f.basisX[2]*v[0] + f.basisY[2]*v[1] + f.basisZ[2]*v[2],
	}
}

func (f mslpFrame) translate(dx, dy, dz float64) mslpFrame {
	out := f
	out.origin = f.applyPoint([3]float64{dx, dy, dz})
	return out
}

func (f mslpFrame) rotateX(rad float64) mslpFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	by := mslpAdd3(mslpScale3(f.basisY, c), mslpScale3(f.basisZ, s))
	bz := mslpAdd3(mslpScale3(f.basisY, -s), mslpScale3(f.basisZ, c))
	return mslpFrame{origin: f.origin, basisX: f.basisX, basisY: by, basisZ: bz}
}

func (f mslpFrame) rotateY(rad float64) mslpFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	bx := mslpAdd3(mslpScale3(f.basisX, c), mslpScale3(f.basisZ, -s))
	bz := mslpAdd3(mslpScale3(f.basisX, s), mslpScale3(f.basisZ, c))
	return mslpFrame{origin: f.origin, basisX: bx, basisY: f.basisY, basisZ: bz}
}

func (f mslpFrame) rotateZ(rad float64) mslpFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	bx := mslpAdd3(mslpScale3(f.basisX, c), mslpScale3(f.basisY, s))
	by := mslpAdd3(mslpScale3(f.basisX, -s), mslpScale3(f.basisY, c))
	return mslpFrame{origin: f.origin, basisX: bx, basisY: by, basisZ: f.basisZ}
}

func mslpDefaultPanelsForStyle(style string) int {
	switch style {
	case "tracker":
		return 6
	default:
		return mslpDefaultPanels
	}
}

// --- Build Entry Point ---

func mslpBuild(opts mslpOptions) (*scenemodel.Built, mslpReport, error) {
	panels := opts.Panels
	if !opts.PanelsExplicit {
		panels = mslpDefaultPanelsForStyle(opts.Style)
	}
	rng := mslpNewRNG(opts.Seed)
	mats := mslpNewMatSet()

	switch opts.Style {
	case "orbital":
		mslpBuildOrbital(mats, opts, panels, rng)
	case "tracker":
		mslpBuildTracker(mats, opts, panels, rng)
	default:
		mslpBuildOutpost(mats, opts, panels, rng)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	cellCol := mslpHexRGB(0x0b, 0x1f, 0x4a)
	gridCol := mslpHexRGB(0xb8, 0xc2, 0xcc)
	kaptonCol := mslpHexRGB(0xd9, 0x9b, 0x26)
	trussCol := mslpHexRGB(0x8d, 0x96, 0x9e)
	housingCol := mslpHexRGB(0xdc, 0xe1, 0xe6)
	darkCol := mslpHexRGB(0x26, 0x2b, 0x32)
	ledGreenCol := mslpHexRGB(0x28, 0xf0, 0x78)
	ledAmberCol := mslpHexRGB(0xff, 0x9c, 0x1a)

	type matDef struct {
		sub *mslpSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.cell,
			mat: scenemodel.Material{
				Name:               "solarpod_cell",
				BaseColor:          math3d.Vec4{X: float32(cellCol[0]), Y: float32(cellCol[1]), Z: float32(cellCol[2]), W: 1.0},
				Roughness:          0.16,
				Metallic:           0.35,
				Clearcoat:          0.85,
				ClearcoatRoughness: 0.08,
			},
		},
		{
			sub: mats.grid,
			mat: scenemodel.Material{
				Name:      "solarpod_grid",
				BaseColor: math3d.Vec4{X: float32(gridCol[0]), Y: float32(gridCol[1]), Z: float32(gridCol[2]), W: 1.0},
				Roughness: 0.24,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.kapton,
			mat: scenemodel.Material{
				Name:      "solarpod_kapton",
				BaseColor: math3d.Vec4{X: float32(kaptonCol[0]), Y: float32(kaptonCol[1]), Z: float32(kaptonCol[2]), W: 1.0},
				Roughness: 0.28,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.truss,
			mat: scenemodel.Material{
				Name:      "solarpod_truss",
				BaseColor: math3d.Vec4{X: float32(trussCol[0]), Y: float32(trussCol[1]), Z: float32(trussCol[2]), W: 1.0},
				Roughness: 0.38,
				Metallic:  0.72,
			},
		},
		{
			sub: mats.housing,
			mat: scenemodel.Material{
				Name:      "solarpod_housing",
				BaseColor: math3d.Vec4{X: float32(housingCol[0]), Y: float32(housingCol[1]), Z: float32(housingCol[2]), W: 1.0},
				Roughness: 0.58,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "solarpod_dark",
				BaseColor: math3d.Vec4{X: float32(darkCol[0]), Y: float32(darkCol[1]), Z: float32(darkCol[2]), W: 1.0},
				Roughness: 0.65,
				Metallic:  0.30,
			},
		},
		{
			sub: mats.ledGreen,
			mat: scenemodel.Material{
				Name:      "solarpod_led_green",
				BaseColor: math3d.Vec4{X: float32(ledGreenCol[0]), Y: float32(ledGreenCol[1]), Z: float32(ledGreenCol[2]), W: 1.0},
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: 0.20, Y: 2.40, Z: 0.70},
			},
		},
		{
			sub: mats.ledAmber,
			mat: scenemodel.Material{
				Name:      "solarpod_led_amber",
				BaseColor: math3d.Vec4{X: float32(ledAmberCol[0]), Y: float32(ledAmberCol[1]), Z: float32(ledAmberCol[2]), W: 1.0},
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: 2.40, Y: 1.10, Z: 0.12},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("solarpod")
	if err := root.AddChild(node); err != nil {
		return nil, mslpReport{}, fmt.Errorf("gen mesh solarpod: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"solarpod": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "solarpod",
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

	rep := mslpReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Panels:      panels,
		Tilt:        opts.Tilt,
		Deploy:      opts.Deploy,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mslpCleanVec3(bMin),
		BoundsMax:   mslpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mslpWriteGLB(outPath string, opts mslpOptions) (mslpReport, error) {
	built, rep, err := mslpBuild(opts)
	if err != nil {
		return mslpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslpReport{}, fmt.Errorf("gen mesh solarpod: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslpReport{}, fmt.Errorf("gen mesh solarpod: mkdir: %w", err)
	}
	if err := mslpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslpReport{}, fmt.Errorf("gen mesh solarpod: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Outpost Deployable Solar Power Pod ---

func mslpBuildOutpost(mats *mslpMatSet, opts mslpOptions, panels int, rng *mslpRNG) {
	base := mslpIdentityFrame()
	coreR := math.Min(opts.Width, opts.Depth) * 0.24
	coreH := opts.Height * 0.34
	skirtH := coreH * 0.22
	capH := coreH * 0.14
	legClearance := coreH * 0.18

	// Armored hexagonal power core base elevated slightly on its 4 outrigger feet.
	bodyY := legClearance
	mslpAddPrism(mats.dark, base.translate(0, bodyY, 0), coreR*1.04, coreR*1.00, skirtH, 6)
	mslpAddPrism(mats.housing, base.translate(0, bodyY+skirtH, 0), coreR*0.98, coreR*0.94, coreH-skirtH-capH, 6)
	mslpAddPrism(mats.truss, base.translate(0, bodyY+coreH-capH, 0), coreR*0.94, coreR*0.76, capH, 6)

	// Corner armor ribs and gold Kapton thermal foil panels on hex sides.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ribFrame := base.translate(0, bodyY+skirtH, 0).rotateY(ang).translate(coreR*0.96, 0, 0)
		mslpAddBox(mats.truss, ribFrame.translate(0, (coreH-skirtH-capH)*0.5, 0), coreR*0.10, coreH-skirtH-capH*0.6, coreR*0.12)

		faceAng := ang + math.Pi/6.0
		faceFrame := base.translate(0, bodyY+skirtH+(coreH-skirtH-capH)*0.5, 0).rotateY(faceAng).translate(coreR*0.84, 0, 0)
		if i%2 == 1 {
			mslpAddBox(mats.kapton, faceFrame, coreR*0.04, (coreH-skirtH-capH)*0.58, coreR*0.56)
			mslpAddBox(mats.dark, faceFrame.translate(coreR*0.02, 0, 0), coreR*0.02, (coreH-skirtH-capH)*0.08, coreR*0.58)
		}
	}

	// Front (+Z) charge-level LED bar with recessed dark bezel.
	ledFace := base.translate(0, bodyY+skirtH+(coreH-skirtH-capH)*0.52, coreR*0.85)
	barW := coreR * 0.72
	barH := coreH * 0.20
	mslpAddBox(mats.dark, ledFace, barW, barH, coreR*0.06)
	ledCount := 5
	litGreen := 3 + int(rng.nextUint64()%3) // 3..5 green bars
	if litGreen > ledCount {
		litGreen = ledCount
	}
	segW := (barW * 0.84) / float64(ledCount)
	for i := 0; i < ledCount; i++ {
		sx := -barW*0.42 + segW*(float64(i)+0.5)
		target := mats.ledGreen
		if i >= litGreen {
			target = mats.ledAmber
		}
		mslpAddBox(target, ledFace.translate(sx, 0, coreR*0.032), segW*0.72, barH*0.55, coreR*0.02)
	}

	// Side power cable junction box (+X/+Z face) with connector ports and conduit loops.
	juncFrame := base.translate(0, bodyY+skirtH+(coreH-skirtH-capH)*0.45, 0).rotateY(-math.Pi/3.0).translate(coreR*0.92, 0, 0)
	jW, jH, jD := coreR*0.24, coreH*0.34, coreR*0.46
	mslpAddBox(mats.housing, juncFrame, jW, jH, jD)
	mslpAddBox(mats.dark, juncFrame.translate(jW*0.48, 0, 0), jW*0.12, jH*0.82, jD*0.84)
	for p := -1; p <= 1; p++ {
		portFrame := juncFrame.translate(jW*0.56, float64(p)*jH*0.24, -jD*0.16).rotateZ(-math.Pi / 2.0)
		mslpAddCylinder(mats.grid, portFrame, jH*0.08, jH*0.08, jW*0.20, 10)
	}
	mslpAddBox(mats.ledAmber, juncFrame.translate(jW*0.54, jH*0.28, jD*0.24), jW*0.06, jH*0.12, jD*0.14)
	// Power conduit cables routing from junction box down into skirt.
	for c := 0; c < 2; c++ {
		cz := (float64(c) - 0.5) * jD * 0.34
		p0 := juncFrame.applyPoint([3]float64{jW * 0.25, -jH * 0.48, cz})
		p1 := juncFrame.applyPoint([3]float64{jW * 0.45, -jH * 0.85, cz})
		p2 := juncFrame.applyPoint([3]float64{-jW * 0.10, -jH * 1.02, cz})
		mslpAddTubeSegment(mats.dark, p0, p1, coreR*0.032, 8)
		mslpAddTubeSegment(mats.dark, p1, p2, coreR*0.032, 8)
	}

	// 4 ground-anchor outrigger feet at 45, 135, 225, 315 degrees.
	footReach := math.Min(opts.Width, opts.Depth) * 0.44
	for i := 0; i < 4; i++ {
		ang := (float64(i)*0.5 + 0.25) * math.Pi
		legFrame := base.rotateY(ang)
		hip := legFrame.applyPoint([3]float64{coreR * 0.88, bodyY + skirtH*0.7, 0})
		knee := legFrame.applyPoint([3]float64{footReach * 0.72, bodyY + skirtH*0.55, 0})
		ankle := legFrame.applyPoint([3]float64{footReach, legClearance * 0.28, 0})
		topBrace := legFrame.applyPoint([3]float64{coreR * 0.82, bodyY + coreH*0.72, 0})

		mslpAddTubeSegment(mats.truss, hip, knee, coreR*0.065, 8)
		mslpAddTubeSegment(mats.truss, knee, ankle, coreR*0.055, 8)
		mslpAddTubeSegment(mats.grid, topBrace, knee, coreR*0.035, 8)

		// Ground anchor pad + soil anchor spike.
		padFrame := legFrame.translate(footReach, 0, 0)
		mslpAddPrism(mats.dark, padFrame, coreR*0.20, coreR*0.16, legClearance*0.30, 6)
		mslpAddPrism(mats.grid, padFrame.translate(0, legClearance*0.30, 0), coreR*0.10, coreR*0.08, legClearance*0.14, 6)
	}

	// Telescoping central mast (height scales with deployment ratio).
	mastBaseY := bodyY + coreH
	mastTotalH := (opts.Height - mastBaseY) * (0.45 + 0.55*opts.Deploy)
	if mastTotalH < coreH*0.5 {
		mastTotalH = coreH * 0.5
	}
	stageH := mastTotalH / 3.0
	for s := 0; s < 3; s++ {
		r := coreR * (0.20 - float64(s)*0.038)
		y0 := mastBaseY + float64(s)*stageH
		mslpAddCylinder(mats.truss, base.translate(0, y0, 0), r, r*0.97, stageH*1.02, 12)
		mslpAddCylinder(mats.grid, base.translate(0, y0+stageH*0.92, 0), r*1.16, r*1.16, stageH*0.10, 12)
	}

	// Gimbal yoke head and status beacon at mast top.
	topY := mastBaseY + mastTotalH
	headFrame := base.translate(0, topY, 0)
	mslpAddBox(mats.truss, headFrame, coreR*0.52, coreR*0.24, coreR*0.36)
	mslpAddCylinder(mats.grid, headFrame.translate(0, coreR*0.12, 0), coreR*0.12, coreR*0.10, coreR*0.16, 10)
	mslpAddCylinder(mats.ledAmber, headFrame.translate(0, coreR*0.28, 0), coreR*0.075, coreR*0.055, coreR*0.10, 10)

	// Small telemetry whip antenna on core top deck (seed-varied azimuth).
	antYaw := rng.float64() * 2.0 * math.Pi
	antFrame := base.translate(0, mastBaseY, 0).rotateY(antYaw).translate(coreR*0.58, 0, 0)
	mslpAddCylinder(mats.dark, antFrame, coreR*0.04, coreR*0.03, coreH*0.12, 8)
	mslpAddCylinder(mats.grid, antFrame.translate(0, coreH*0.12, 0), coreR*0.014, coreR*0.008, coreH*0.52, 6)

	// Twin unfolding tilted photovoltaic wing panels (-X and +X).
	tiltRad := opts.Tilt * math.Pi / 180.0
	wingSpan := math.Max(opts.Width*0.46-coreR*0.24, 0.55)
	panelDepth := math.Max(opts.Depth*0.58, 0.55)
	panelThick := math.Max(math.Min(wingSpan, panelDepth)*0.032, 0.022)
	segLen := wingSpan / float64(panels)

	for _, dir := range []float64{-1.0, 1.0} {
		// Wing root attaches at side of gimbal head and tilts around X.
		wingFrame := headFrame.translate(dir*coreR*0.28, 0, 0).rotateX(tiltRad)
		// Stowed fold angle lifts/folds panels inward when deploy < 1.
		foldBase := (1.0 - opts.Deploy) * 68.0 * math.Pi / 180.0
		// Root pivot cylinder along Z.
		mslpAddCylinder(mats.grid, wingFrame.rotateX(math.Pi/2.0).translate(0, -panelDepth*0.24, 0), panelThick*0.95, panelThick*0.95, panelDepth*0.48, 10)

		cur := wingFrame
		for p := 0; p < panels; p++ {
			segAngle := foldBase
			if p > 0 {
				if p%2 == 1 {
					segAngle = -2.0 * foldBase
				} else {
					segAngle = 2.0 * foldBase
				}
			}
			cur = cur.rotateZ(dir * segAngle)
			panelCenter := cur.translate(dir*segLen*0.5, 0, 0)
			mslpAddSolarPanelSegment(mats, panelCenter, segLen*0.96, panelDepth, panelThick, 2, 3)

			// Advance frame to outer hinge of this segment.
			cur = cur.translate(dir*segLen, 0, 0)
			if p < panels-1 {
				mslpAddCylinder(mats.grid, cur.rotateX(math.Pi/2.0).translate(0, -panelDepth*0.44, 0), panelThick*0.55, panelThick*0.55, panelDepth*0.88, 8)
			}
		}
	}
}

// --- Style 2: Orbital Space-Station Dual Solar Wing Assembly ---

func mslpBuildOrbital(mats *mslpMatSet, opts mslpOptions, panels int, rng *mslpRNG) {
	base := mslpIdentityFrame()
	hubR := math.Min(opts.Width, opts.Depth) * 0.16
	spineH := opts.Height

	// Docking collar & base mounting ring.
	collarH := spineH * 0.09
	mslpAddCylinder(mats.truss, base, hubR*1.32, hubR*1.26, collarH*0.55, 16)
	mslpAddCylinder(mats.dark, base.translate(0, collarH*0.55, 0), hubR*1.12, hubR*1.12, collarH*0.45, 16)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		lug := base.rotateY(ang).translate(hubR*1.26, collarH*0.35, 0)
		mslpAddBox(mats.grid, lug, hubR*0.16, collarH*0.50, hubR*0.14)
	}
	// Alignment beacons on docking ring.
	mslpAddBox(mats.ledGreen, base.translate(hubR*1.32, collarH*0.35, 0), hubR*0.06, collarH*0.26, hubR*0.18)
	mslpAddBox(mats.ledAmber, base.translate(-hubR*1.32, collarH*0.35, 0), hubR*0.06, collarH*0.26, hubR*0.18)

	// Lower lattice truss tower from docking collar to central rotary gimbal hub.
	hubY := spineH * 0.56
	hubH := spineH * 0.22
	trussBotY := collarH
	trussTopY := hubY - hubH*0.5
	mslpAddSpaceTruss(mats.truss, base.translate(0, trussBotY, 0), hubR*0.62, trussTopY-trussBotY, 4)

	// Central rotary alpha-gimbal hub wrapped with gold Kapton MLI panels.
	hubFrame := base.translate(0, hubY, 0)
	mslpAddCylinder(mats.housing, hubFrame.translate(0, -hubH*0.5, 0), hubR*1.04, hubR*1.04, hubH, 12)
	mslpAddCylinder(mats.kapton, hubFrame.translate(0, -hubH*0.34, 0), hubR*1.07, hubR*1.07, hubH*0.68, 12)
	mslpAddCylinder(mats.dark, hubFrame.translate(0, -hubH*0.52, 0), hubR*1.10, hubR*1.10, hubH*0.10, 16)
	mslpAddCylinder(mats.dark, hubFrame.translate(0, hubH*0.42, 0), hubR*1.10, hubR*1.10, hubH*0.10, 16)

	// Upper truss spine & thermal radiator fin spine extending along +Z and -Z.
	upperBotY := hubY + hubH*0.5
	upperH := spineH - upperBotY
	if upperH > hubR*0.4 {
		mslpAddSpaceTruss(mats.truss, base.translate(0, upperBotY, 0), hubR*0.46, upperH*0.85, 3)
		mslpAddCylinder(mats.grid, base.translate(0, upperBotY+upperH*0.85, 0), hubR*0.26, hubR*0.18, upperH*0.12, 10)
		mslpAddCylinder(mats.ledAmber, base.translate(0, upperBotY+upperH*0.95, 0), hubR*0.10, hubR*0.08, upperH*0.06, 8)
	}

	// Radiator fin spine perpendicular to solar wings (+Z and -Z).
	radSpan := math.Max(opts.Depth*0.46, hubR*1.6)
	radH := hubH * 1.35
	for _, zDir := range []float64{-1.0, 1.0} {
		boomStart := [3]float64{0, hubY, zDir * hubR * 0.95}
		boomEnd := [3]float64{0, hubY, zDir * radSpan}
		mslpAddTubeSegment(mats.dark, boomStart, boomEnd, hubR*0.10, 8)
		for f := 0; f < 3; f++ {
			t := 0.35 + float64(f)*0.28
			fz := zDir * (hubR*0.95 + (radSpan-hubR*0.95)*t)
			finFrame := base.translate(0, hubY, fz)
			mslpAddBox(mats.housing, finFrame, hubR*0.07, radH, (radSpan-hubR)*0.22)
			mslpAddBox(mats.truss, finFrame.translate(0, radH*0.5, 0), hubR*0.10, hubR*0.06, (radSpan-hubR)*0.24)
			mslpAddBox(mats.truss, finFrame.translate(0, -radH*0.5, 0), hubR*0.10, hubR*0.06, (radSpan-hubR)*0.24)
		}
	}

	// Twin accordion-folded orbital solar wing assemblies (-X and +X).
	tiltRad := opts.Tilt * math.Pi / 180.0
	wingLen := math.Max(opts.Width*0.48-hubR*1.1, 0.70)
	wingDepth := math.Max(opts.Depth*0.44, 0.55)
	panelThick := math.Max(math.Min(wingLen, wingDepth)*0.022, 0.018)
	segLen := wingLen / float64(panels)
	// Slight seed-based micro-jitter on accordion fold when partially deployed.
	foldBase := (1.0-opts.Deploy)*62.0*math.Pi/180.0 + (rng.float64()-0.5)*0.015

	for _, dir := range []float64{-1.0, 1.0} {
		// Beta-gimbal rotary drive cylinder extending from hub along +/-X.
		driveFrame := hubFrame.translate(dir*hubR*1.04, 0, 0).rotateZ(-dir * math.Pi / 2.0)
		mslpAddCylinder(mats.grid, driveFrame, hubR*0.30, hubR*0.26, hubR*0.34, 12)

		// Spreader yoke bar.
		rootFrame := hubFrame.translate(dir*hubR*1.38, 0, 0).rotateX(tiltRad)
		mslpAddBox(mats.truss, rootFrame, hubR*0.10, panelThick*1.6, wingDepth*1.04)

		cur := rootFrame
		for p := 0; p < panels; p++ {
			angle := foldBase
			if p > 0 {
				if p%2 == 1 {
					angle = -2.0 * foldBase
				} else {
					angle = 2.0 * foldBase
				}
			}
			cur = cur.rotateZ(dir * angle)
			segCenter := cur.translate(dir*segLen*0.5, 0, 0)
			// Split each orbital bay into twin parallel blanket strips with central tension mast.
			stripDepth := wingDepth * 0.44
			mslpAddSolarPanelSegment(mats, segCenter.translate(0, 0, wingDepth*0.27), segLen*0.95, stripDepth, panelThick, 2, 2)
			mslpAddSolarPanelSegment(mats, segCenter.translate(0, 0, -wingDepth*0.27), segLen*0.95, stripDepth, panelThick, 2, 2)
			mslpAddBox(mats.truss, segCenter, segLen, panelThick*1.15, wingDepth*0.07)

			cur = cur.translate(dir*segLen, 0, 0)
			mslpAddBox(mats.grid, cur, panelThick*0.9, panelThick*1.2, wingDepth*1.02)
		}

		// Wingtip telemetry beacon (green starboard +X, amber port -X).
		tipMat := mats.ledGreen
		if dir < 0 {
			tipMat = mats.ledAmber
		}
		mslpAddBox(tipMat, cur.translate(dir*panelThick*1.2, 0, 0), panelThick*1.4, panelThick*1.4, wingDepth*0.12)
	}
}

// --- Style 3: Planetary Heliostat Sun-Tracking Hex-Petal Solar Array ---

func mslpBuildTracker(mats *mslpMatSet, opts mslpOptions, panels int, rng *mslpRNG) {
	base := mslpIdentityFrame()
	pedR := math.Min(opts.Width, opts.Depth) * 0.19
	pedH := opts.Height * 0.46

	// Grounded circular foundation pad with 6 anchor bolts.
	padH := pedH * 0.14
	mslpAddCylinder(mats.dark, base, pedR*1.55, pedR*1.46, padH, 16)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		bolt := base.rotateY(ang).translate(pedR*1.32, padH, 0)
		mslpAddPrism(mats.grid, bolt, pedR*0.09, pedR*0.09, padH*0.35, 6)
	}

	// Azimuth turret pedestal + slew-ring gear collar.
	mslpAddCylinder(mats.housing, base.translate(0, padH, 0), pedR*0.92, pedR*0.74, pedH*0.64, 14)
	slewY := padH + pedH*0.64
	mslpAddCylinder(mats.truss, base.translate(0, slewY, 0), pedR*0.88, pedR*0.88, pedH*0.14, 16)
	mslpAddCylinder(mats.dark, base.translate(0, slewY+pedH*0.14, 0), pedR*0.72, pedR*0.68, pedH*0.12, 14)

	// Side-mounted inverter & MPPT controller cabinet + conduit + status beacon.
	cabFrame := base.translate(pedR*1.12, padH+pedH*0.32, 0)
	cW, cH, cD := pedR*0.64, pedH*0.56, pedR*0.86
	mslpAddBox(mats.housing, cabFrame, cW, cH, cD)
	// Cooling louvers on cabinet side.
	for l := 0; l < 4; l++ {
		ly := -cH*0.26 + float64(l)*cH*0.16
		mslpAddBox(mats.dark, cabFrame.translate(cW*0.50, ly, 0), cW*0.06, cH*0.06, cD*0.74)
	}
	// Green status LED strip on cabinet front (+Z).
	mslpAddBox(mats.dark, cabFrame.translate(0, cH*0.22, cD*0.50), cW*0.68, cH*0.14, cD*0.05)
	mslpAddBox(mats.ledGreen, cabFrame.translate(0, cH*0.22, cD*0.525), cW*0.54, cH*0.07, cD*0.03)
	// Conduit connecting cabinet to pedestal.
	mslpAddTubeSegment(mats.dark, cabFrame.applyPoint([3]float64{-cW * 0.45, -cH * 0.25, 0}), [3]float64{pedR * 0.72, padH + pedH*0.18, 0}, pedR*0.07, 8)
	// Tall beacon mast beside cabinet.
	beaconBase := cabFrame.translate(cW*0.26, cH*0.5, -cD*0.32)
	mslpAddCylinder(mats.truss, beaconBase, pedR*0.05, pedR*0.04, pedH*0.48, 8)
	mslpAddCylinder(mats.ledAmber, beaconBase.translate(0, pedH*0.48, 0), pedR*0.085, pedR*0.065, pedH*0.12, 10)

	// Elevation pivot cradle + twin hydraulic elevation actuators.
	pivotY := slewY + pedH*0.26
	yawJitter := (rng.float64() - 0.5) * 18.0 * math.Pi / 180.0
	tiltRad := opts.Tilt * math.Pi / 180.0
	cradleFrame := base.translate(0, pivotY, 0).rotateY(yawJitter)
	mslpAddBox(mats.truss, cradleFrame, pedR*0.90, pedH*0.16, pedR*0.62)

	dishFrame := cradleFrame.translate(0, pedH*0.10, 0).rotateX(tiltRad)

	// Hydraulic pistons linking pedestal collar to underside of tilted collector hub.
	for _, sx := range []float64{-1.0, 1.0} {
		pBot := cradleFrame.applyPoint([3]float64{sx * pedR * 0.58, -pedH * 0.24, pedR * 0.42})
		pTop := dishFrame.applyPoint([3]float64{sx * pedR * 0.52, -pedH * 0.04, pedR * 0.72})
		pMid := mslpLerp3(pBot, pTop, 0.55)
		mslpAddTubeSegment(mats.dark, pBot, pMid, pedR*0.09, 8)
		mslpAddTubeSegment(mats.grid, pMid, pTop, pedR*0.055, 8)
	}

	// Central hexagonal collector dish hub.
	arrayR := math.Min(opts.Width, opts.Depth) * 0.48
	hubDishR := arrayR * 0.34
	panelThick := math.Max(arrayR*0.032, 0.024)

	mslpAddPrism(mats.kapton, dishFrame.translate(0, -panelThick*0.6, 0), hubDishR*1.02, hubDishR*0.96, panelThick*0.45, 6)
	mslpAddPrism(mats.truss, dishFrame.translate(0, -panelThick*0.15, 0), hubDishR*1.05, hubDishR*1.05, panelThick*0.55, 6)
	mslpAddPrism(mats.cell, dishFrame.translate(0, panelThick*0.40, 0), hubDishR*0.92, hubDishR*0.92, panelThick*0.25, 6)
	// Silver collector ring & center sensor dome.
	mslpAddCylinder(mats.grid, dishFrame.translate(0, panelThick*0.65, 0), hubDishR*0.24, hubDishR*0.18, panelThick*0.85, 10)
	mslpAddCylinder(mats.ledGreen, dishFrame.translate(0, panelThick*1.50, 0), hubDishR*0.10, hubDishR*0.06, panelThick*0.35, 8)

	// Surrounding ring of radial parabolic-tilted photovoltaic petals.
	petalLen := arrayR * 0.64
	// Parabolic dish cupping (10 deg when fully deployed, folding up to 74 deg when stowed).
	petalCup := (10.0 + (1.0-opts.Deploy)*64.0) * math.Pi / 180.0
	chordWidth := 2.0 * hubDishR * math.Sin(math.Pi/float64(panels)) * 0.90
	outerWidth := chordWidth * 1.48

	for i := 0; i < panels; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(panels)
		hingeFrame := dishFrame.rotateY(ang).translate(hubDishR*0.98, 0, 0)
		// Hinge pin along local Z.
		mslpAddCylinder(mats.grid, hingeFrame.rotateX(math.Pi/2.0).translate(0, -chordWidth*0.28, 0), panelThick*0.55, panelThick*0.55, chordWidth*0.56, 8)

		petalFrame := hingeFrame.rotateZ(petalCup)
		mslpAddTrapezoidSolarPetal(mats, petalFrame, petalLen, chordWidth, outerWidth, panelThick)
	}
}

// --- Reusable Solar Panel & Structural Geometry Builders ---

// mslpAddSolarPanelSegment adds a framed rectangular photovoltaic panel centered at f.origin,
// spanning [-length/2, +length/2] along local X and [-depth/2, +depth/2] along local Z,
// with PV cells facing +Y and gold Kapton thermal backing facing -Y.
func mslpAddSolarPanelSegment(mats *mslpMatSet, f mslpFrame, length, depth, thick float64, gridCols, gridRows int) {
	frameRim := math.Max(math.Min(length, depth)*0.05, thick*0.9)
	innerL := math.Max(length-frameRim*2.0, length*0.6)
	innerD := math.Max(depth-frameRim*2.0, depth*0.6)

	// Perimeter structural frame (4 bars).
	mslpAddBox(mats.truss, f.translate(0, 0, depth*0.5-frameRim*0.5), length, thick, frameRim)
	mslpAddBox(mats.truss, f.translate(0, 0, -depth*0.5+frameRim*0.5), length, thick, frameRim)
	mslpAddBox(mats.truss, f.translate(length*0.5-frameRim*0.5, 0, 0), frameRim, thick, innerD)
	mslpAddBox(mats.truss, f.translate(-length*0.5+frameRim*0.5, 0, 0), frameRim, thick, innerD)

	// Top photovoltaic silicon cell sheet (+Y).
	mslpAddBox(mats.cell, f.translate(0, thick*0.18, 0), innerL, thick*0.42, innerD)
	// Underside gold Kapton thermal backing (-Y).
	mslpAddBox(mats.kapton, f.translate(0, -thick*0.22, 0), innerL, thick*0.36, innerD)

	// Metallic silver busbar grid lines across top PV face.
	barW := math.Max(frameRim*0.28, 0.008)
	barH := thick * 0.14
	barY := thick * 0.42
	for c := 1; c < gridCols; c++ {
		x := -innerL*0.5 + innerL*float64(c)/float64(gridCols)
		mslpAddBox(mats.grid, f.translate(x, barY, 0), barW, barH, innerD)
	}
	for r := 1; r < gridRows; r++ {
		z := -innerD*0.5 + innerD*float64(r)/float64(gridRows)
		mslpAddBox(mats.grid, f.translate(0, barY, z), innerL, barH, barW)
	}
}

// mslpAddTrapezoidSolarPetal builds a tapered photovoltaic petal extending from x=0 to x=length
// along local +X, widening from innerW to outerW along local Z.
func mslpAddTrapezoidSolarPetal(mats *mslpMatSet, f mslpFrame, length, innerW, outerW, thick float64) {
	// Outer perimeter truss frame.
	mslpAddTrapezoidSlab(mats.truss, f, 0, length, innerW, outerW, -thick*0.5, thick*0.5)
	// Recessed top PV cell slab.
	pad := math.Max(math.Min(length, innerW)*0.07, 0.015)
	mslpAddTrapezoidSlab(mats.cell, f, pad, length-pad, math.Max(innerW-pad*1.6, innerW*0.5), math.Max(outerW-pad*1.8, outerW*0.5), thick*0.22, thick*0.58)
	// Underside gold Kapton thermal foil backing.
	mslpAddTrapezoidSlab(mats.kapton, f, pad, length-pad, math.Max(innerW-pad*1.6, innerW*0.5), math.Max(outerW-pad*1.8, outerW*0.5), -thick*0.58, -thick*0.22)
	// Silver busbar ribs along center spine and cross-bar.
	barW := math.Max(pad*0.35, 0.009)
	mslpAddBox(mats.grid, f.translate(length*0.5, thick*0.60, 0), length-pad*2.0, thick*0.12, barW)
	midW := 0.5*(innerW+outerW) - pad*1.7
	if midW > 0.02 {
		mslpAddBox(mats.grid, f.translate(length*0.5, thick*0.60, 0), barW, thick*0.12, midW)
	}
}

// mslpAddSpaceTruss builds a vertical 4-longeron space-frame truss with diagonal bracing along +Y.
func mslpAddSpaceTruss(sub *mslpSubmesh, f mslpFrame, radius, height float64, bays int) {
	if bays < 1 {
		bays = 1
	}
	if height <= 1e-4 {
		return
	}
	strutR := math.Max(radius*0.09, 0.012)
	corners := [4][2]float64{
		{radius, radius},
		{-radius, radius},
		{-radius, -radius},
		{radius, -radius},
	}
	// 4 vertical longerons.
	for _, c := range corners {
		p0 := f.applyPoint([3]float64{c[0], 0, c[1]})
		p1 := f.applyPoint([3]float64{c[0], height, c[1]})
		mslpAddTubeSegment(sub, p0, p1, strutR, 6)
	}
	// Horizontal rings and alternating diagonal cross-braces.
	bayH := height / float64(bays)
	for b := 0; b < bays; b++ {
		y0 := float64(b) * bayH
		y1 := float64(b+1) * bayH
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			a0 := f.applyPoint([3]float64{corners[i][0], y0, corners[i][1]})
			b0 := f.applyPoint([3]float64{corners[j][0], y0, corners[j][1]})
			a1 := f.applyPoint([3]float64{corners[i][0], y1, corners[i][1]})
			b1 := f.applyPoint([3]float64{corners[j][0], y1, corners[j][1]})
			if b > 0 {
				mslpAddTubeSegment(sub, a0, b0, strutR*0.72, 6)
			}
			if (b+i)%2 == 0 {
				mslpAddTubeSegment(sub, a0, b1, strutR*0.65, 6)
			} else {
				mslpAddTubeSegment(sub, b0, a1, strutR*0.65, 6)
			}
		}
	}
}

// --- Low-Level Primitive Mesh Builders ---

func mslpAddQuad(sub *mslpSubmesh, p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mslpSub3(p1, p0)
	e2 := mslpSub3(p3, p0)
	n := mslpNorm3(mslpCross3(e1, e2))
	if uvScale <= 0 {
		uvScale = 1
	}
	uLen := mslpLen3(e1) * uvScale
	vLen := mslpLen3(e2) * uvScale
	if !mslpDegenerateTri(p0, p1, p2) {
		i0 := sub.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
		i1 := sub.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], uLen, 0)
		i2 := sub.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], uLen, vLen)
		sub.addTri(i0, i1, i2)
	}
	if !mslpDegenerateTri(p0, p2, p3) {
		i0 := sub.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
		i2 := sub.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], uLen, vLen)
		i3 := sub.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, vLen)
		sub.addTri(i0, i2, i3)
	}
}

func mslpAddTriWorld(sub *mslpSubmesh, p0, p1, p2 [3]float64) {
	if mslpDegenerateTri(p0, p1, p2) {
		return
	}
	n := mslpNorm3(mslpCross3(mslpSub3(p1, p0), mslpSub3(p2, p0)))
	i0 := sub.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := sub.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := sub.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 0.5, 1)
	sub.addTri(i0, i1, i2)
}

func mslpAddBox(sub *mslpSubmesh, f mslpFrame, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	v := [8][3]float64{
		f.applyPoint([3]float64{-hx, -hy, -hz}),
		f.applyPoint([3]float64{+hx, -hy, -hz}),
		f.applyPoint([3]float64{+hx, +hy, -hz}),
		f.applyPoint([3]float64{-hx, +hy, -hz}),
		f.applyPoint([3]float64{-hx, -hy, +hz}),
		f.applyPoint([3]float64{+hx, -hy, +hz}),
		f.applyPoint([3]float64{+hx, +hy, +hz}),
		f.applyPoint([3]float64{-hx, +hy, +hz}),
	}
	// Outward CCW faces.
	mslpAddQuad(sub, v[4], v[5], v[6], v[7], 1) // +Z
	mslpAddQuad(sub, v[1], v[0], v[3], v[2], 1) // -Z
	mslpAddQuad(sub, v[5], v[1], v[2], v[6], 1) // +X
	mslpAddQuad(sub, v[0], v[4], v[7], v[3], 1) // -X
	mslpAddQuad(sub, v[7], v[6], v[2], v[3], 1) // +Y
	mslpAddQuad(sub, v[0], v[1], v[5], v[4], 1) // -Y
}

func mslpAddTrapezoidSlab(sub *mslpSubmesh, f mslpFrame, x0, x1, w0, w1, y0, y1 float64) {
	if x1-x0 <= 1e-6 || y1-y0 <= 1e-6 || w0 <= 1e-6 || w1 <= 1e-6 {
		return
	}
	h0, h1 := w0*0.5, w1*0.5
	v := [8][3]float64{
		f.applyPoint([3]float64{x0, y0, -h0}),
		f.applyPoint([3]float64{x1, y0, -h1}),
		f.applyPoint([3]float64{x1, y1, -h1}),
		f.applyPoint([3]float64{x0, y1, -h0}),
		f.applyPoint([3]float64{x0, y0, +h0}),
		f.applyPoint([3]float64{x1, y0, +h1}),
		f.applyPoint([3]float64{x1, y1, +h1}),
		f.applyPoint([3]float64{x0, y1, +h0}),
	}
	mslpAddQuad(sub, v[4], v[5], v[6], v[7], 1) // +Z
	mslpAddQuad(sub, v[1], v[0], v[3], v[2], 1) // -Z
	mslpAddQuad(sub, v[5], v[1], v[2], v[6], 1) // +X
	mslpAddQuad(sub, v[0], v[4], v[7], v[3], 1) // -X
	mslpAddQuad(sub, v[7], v[6], v[2], v[3], 1) // +Y
	mslpAddQuad(sub, v[0], v[1], v[5], v[4], 1) // -Y
}

// mslpAddPrism adds a flat-shaded N-sided tapered prism along local +Y from y=0 to y=height.
func mslpAddPrism(sub *mslpSubmesh, f mslpFrame, rBot, rTop, height float64, sides int) {
	if sides < 3 || height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	botRing := make([][3]float64, sides)
	topRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		botRing[i] = f.applyPoint([3]float64{rBot * c, 0, rBot * s})
		topRing[i] = f.applyPoint([3]float64{rTop * c, height, rTop * s})
	}
	cBot := f.applyPoint([3]float64{0, 0, 0})
	cTop := f.applyPoint([3]float64{0, height, 0})
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Side quad (outward normal).
		mslpAddQuad(sub, botRing[j], botRing[i], topRing[i], topRing[j], 1)
		// Bottom cap (-Y).
		mslpAddTriWorld(sub, cBot, botRing[i], botRing[j])
		// Top cap (+Y).
		mslpAddTriWorld(sub, cTop, topRing[j], topRing[i])
	}
}

// mslpAddCylinder adds a smooth-sided tapered cylinder along local +Y from y=0 to y=height.
func mslpAddCylinder(sub *mslpSubmesh, f mslpFrame, rBot, rTop, height float64, segs int) {
	if segs < 6 || height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	slope := (rBot - rTop) / height
	botRing := make([][3]float64, segs)
	topRing := make([][3]float64, segs)
	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ii := i % segs
		ang := float64(ii) * 2.0 * math.Pi / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		pBot := f.applyPoint([3]float64{rBot * c, 0, rBot * s})
		pTop := f.applyPoint([3]float64{rTop * c, height, rTop * s})
		if i < segs {
			botRing[i] = pBot
			topRing[i] = pTop
		}
		nLocal := mslpNorm3([3]float64{c, slope, s})
		nWorld := f.applyDir(nLocal)
		u := float64(i) / float64(segs)
		sub.addVertex(pBot[0], pBot[1], pBot[2], nWorld[0], nWorld[1], nWorld[2], u, 0)
		sub.addVertex(pTop[0], pTop[1], pTop[2], nWorld[0], nWorld[1], nWorld[2], u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := baseIdx + uint32((i+1)*2)
		d := c + 1
		sub.addTri(a, b, d)
		sub.addTri(a, d, c)
	}
	cBot := f.applyPoint([3]float64{0, 0, 0})
	cTop := f.applyPoint([3]float64{0, height, 0})
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mslpAddTriWorld(sub, cBot, botRing[i], botRing[j])
		mslpAddTriWorld(sub, cTop, topRing[j], topRing[i])
	}
}

// mslpAddTubeSegment adds a cylindrical strut connecting world-space points p0 and p1.
func mslpAddTubeSegment(sub *mslpSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	axis := mslpSub3(p1, p0)
	length := mslpLen3(axis)
	if length <= 1e-6 || radius <= 1e-6 {
		return
	}
	by := mslpScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(by[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	bx := mslpNorm3(mslpCross3(ref, by))
	bz := mslpNorm3(mslpCross3(bx, by))
	frame := mslpFrame{
		origin: p0,
		basisX: bx,
		basisY: by,
		basisZ: bz,
	}
	mslpAddCylinder(sub, frame, radius, radius, length, segs)
}

// --- Math, Color, PRNG & Atomic IO Utilities ---

func mslpHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mslpSRGBToLinear(float64(r) / 255.0),
		mslpSRGBToLinear(float64(g) / 255.0),
		mslpSRGBToLinear(float64(b) / 255.0),
	}
}

func mslpSRGBToLinear(c float64) float64 {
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

func mslpAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mslpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mslpScale3(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func mslpLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mslpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mslpLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mslpNorm3(v [3]float64) [3]float64 {
	l := mslpLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mslpDegenerateTri(a, b, c [3]float64) bool {
	return mslpLen3(mslpCross3(mslpSub3(b, a), mslpSub3(c, a))) < 1e-11
}

func mslpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mslpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mslpCleanZero(v[0]), mslpCleanZero(v[1]), mslpCleanZero(v[2])}
}

type mslpRNG struct {
	state uint64
}

func mslpNewRNG(seed int64) *mslpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mslpRNG{state: s}
}

func (r *mslpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mslpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mslpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsolarpod-*.tmp")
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
