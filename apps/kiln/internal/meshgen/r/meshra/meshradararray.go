package meshra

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrdraDefaultStyle = "phased"
	mrdraDefaultYaw   = 25.0
	mrdraDefaultSeed  = int64(1)
	mrdraMinDim       = 0.5
	mrdraMaxDim       = 100.0
	mrdraMinYaw       = -180.0
	mrdraMaxYaw       = 180.0
)

var MeshradararrayCommand = &clikit.Command{
	Name:    "meshradararray",
	Summary: "Generate procedural military phased-array, deep-space telemetry, and air-search radar tower GLBs (phased, telemetry, airsearch)",
	Define:  mrdraDefine,
}

type mrdraOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Yaw    float64
	Lit    bool
	Seed   int64
}

type mrdraReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrdraResult struct {
	clikit.Result
	mrdraReport
}

func mrdraDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		yaw     float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrdraDefaultStyle, "radar installation `style`: phased, telemetry, or airsearch; kiln gen mesh radar makes smaller surveillance and naval scanners and kiln gen mesh satellitedish other dishes")
	fs.Float64Var(&width, "width", 0, "overall width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall height in `metres` (0 uses style default)")
	fs.Float64Var(&yaw, "yaw", mrdraDefaultYaw, "antenna azimuth rotation in `degrees` (-180..180)")
	fs.BoolVar(&lit, "lit", true, "illuminate aviation warning beacons and control-room telemetry strips")
	fs.Int64Var(&seed, "seed", mrdraDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh radararray takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radararray needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrdraValidStyle(style) {
			return clikit.Usagef("-style must be phased, telemetry, or airsearch, got %q", style)
		}

		if err := mrdraValidateDim("-width", width); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mrdraValidateDim("-depth", depth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mrdraValidateDim("-height", height); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mrdraValidateYaw(yaw); err != nil {
			return clikit.Usagef("%v", err)
		}

		opts := mrdraOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Yaw:    yaw,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mrdraWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdraResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshradararray"},
			mrdraReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, yaw=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Yaw, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrdraValidStyle(style string) bool {
	switch style {
	case "phased", "telemetry", "airsearch":
		return true
	default:
		return false
	}
}

func mrdraValidateDim(name string, v float64) error {
	if !mrdraIsFinite(v) || v < 0 {
		return fmt.Errorf("%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mrdraMinDim || v > mrdraMaxDim) {
		return fmt.Errorf("%s must be 0 or in [%v, %v], got %v", name, mrdraMinDim, mrdraMaxDim, v)
	}
	return nil
}

func mrdraValidateYaw(yaw float64) error {
	if !mrdraIsFinite(yaw) || yaw < mrdraMinYaw || yaw > mrdraMaxYaw {
		return fmt.Errorf("-yaw must be finite and in [%v, %v], got %v", mrdraMinYaw, mrdraMaxYaw, yaw)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Scene Buffers and Model Assembly
// -----------------------------------------------------------------------------

type mrdraSceneBuffers struct {
	concrete      *mrdraSubmesh
	armor         *mrdraSubmesh
	whitePaint    *mrdraSubmesh
	redPaint      *mrdraSubmesh
	steel         *mrdraSubmesh
	emitter       *mrdraSubmesh
	glass         *mrdraSubmesh
	beaconRed     *mrdraSubmesh
	telemetryGlow *mrdraSubmesh
}

func mrdraNewBuffers() *mrdraSceneBuffers {
	return &mrdraSceneBuffers{
		concrete:      &mrdraSubmesh{},
		armor:         &mrdraSubmesh{},
		whitePaint:    &mrdraSubmesh{},
		redPaint:      &mrdraSubmesh{},
		steel:         &mrdraSubmesh{},
		emitter:       &mrdraSubmesh{},
		glass:         &mrdraSubmesh{},
		beaconRed:     &mrdraSubmesh{},
		telemetryGlow: &mrdraSubmesh{},
	}
}

func (b *mrdraSceneBuffers) all() []*mrdraSubmesh {
	return []*mrdraSubmesh{
		b.concrete,
		b.armor,
		b.whitePaint,
		b.redPaint,
		b.steel,
		b.emitter,
		b.glass,
		b.beaconRed,
		b.telemetryGlow,
	}
}

func (b *mrdraSceneBuffers) mergeRotatedY(src *mrdraSceneBuffers, yawRad float64) {
	dstList := b.all()
	srcList := src.all()
	for i := range dstList {
		dstList[i].mergeRotatedY(srcList[i], yawRad)
	}
}

func mrdraBuildModel(opts mrdraOptions) (*scenemodel.Built, mrdraReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrdraDefaultStyle
	}
	if !mrdraValidStyle(style) {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: unsupported style %q", opts.Style)
	}
	if err := mrdraValidateDim("width", opts.Width); err != nil {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: %w", err)
	}
	if err := mrdraValidateDim("depth", opts.Depth); err != nil {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: %w", err)
	}
	if err := mrdraValidateDim("height", opts.Height); err != nil {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: %w", err)
	}
	if err := mrdraValidateYaw(opts.Yaw); err != nil {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: %w", err)
	}

	bufs := mrdraNewBuffers()
	turret := mrdraNewBuffers()
	rng := mrdraNewRNG(opts.Seed)

	switch style {
	case "phased":
		mrdraBuildPhased(bufs, turret, rng)
	case "telemetry":
		mrdraBuildTelemetry(bufs, turret, rng)
	case "airsearch":
		mrdraBuildAirSearch(bufs, turret, rng)
	}

	yawRad := opts.Yaw * math.Pi / 180.0
	bufs.mergeRotatedY(turret, yawRad)

	mrdraGroundAndFit(bufs.all(), opts.Width, opts.Depth, opts.Height)

	type mrdraSlot struct {
		sub *mrdraSubmesh
		mat scenemodel.Material
	}

	concreteCol := mrdraSRGB(0x7c, 0x7f, 0x7a)
	armorCol := mrdraSRGB(0x4a, 0x54, 0x47)
	whiteCol := mrdraSRGB(0xe4, 0xe8, 0xec)
	redCol := mrdraSRGB(0xc8, 0x2d, 0x22)
	steelCol := mrdraSRGB(0x36, 0x3b, 0x42)
	emitterCol := mrdraSRGB(0x1d, 0x26, 0x34)
	glassCol := mrdraSRGB(0x16, 0x2c, 0x3a)

	beaconCol := mrdraSRGB(0x7a, 0x1b, 0x18)
	beaconEmit := math3d.Vec3{}
	beaconRough := float32(0.28)
	if opts.Lit {
		beaconCol = mrdraSRGB(0xe8, 0x2a, 0x1e)
		beaconEmit = math3d.Vec3{X: 2.35, Y: 0.26, Z: 0.14}
		beaconRough = 0.16
	}

	telemetryCol := mrdraSRGB(0x1b, 0x30, 0x3a)
	telemetryEmit := math3d.Vec3{}
	telemetryRough := float32(0.42)
	if opts.Lit {
		telemetryCol = mrdraSRGB(0x28, 0xd0, 0xf0)
		telemetryEmit = math3d.Vec3{X: 0.24, Y: 1.50, Z: 2.10}
		telemetryRough = 0.18
	}

	slots := []mrdraSlot{
		{
			sub: bufs.concrete,
			mat: scenemodel.Material{
				Name:      "radararray_concrete",
				BaseColor: math3d.Vec4{X: concreteCol[0], Y: concreteCol[1], Z: concreteCol[2], W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.armor,
			mat: scenemodel.Material{
				Name:      "radararray_armor",
				BaseColor: math3d.Vec4{X: armorCol[0], Y: armorCol[1], Z: armorCol[2], W: 1},
				Roughness: 0.54,
				Metallic:  0.42,
			},
		},
		{
			sub: bufs.whitePaint,
			mat: scenemodel.Material{
				Name:      "radararray_white_paint",
				BaseColor: math3d.Vec4{X: whiteCol[0], Y: whiteCol[1], Z: whiteCol[2], W: 1},
				Roughness: 0.36,
				Metallic:  0.12,
			},
		},
		{
			sub: bufs.redPaint,
			mat: scenemodel.Material{
				Name:      "radararray_red_paint",
				BaseColor: math3d.Vec4{X: redCol[0], Y: redCol[1], Z: redCol[2], W: 1},
				Roughness: 0.40,
				Metallic:  0.10,
			},
		},
		{
			sub: bufs.steel,
			mat: scenemodel.Material{
				Name:      "radararray_steel",
				BaseColor: math3d.Vec4{X: steelCol[0], Y: steelCol[1], Z: steelCol[2], W: 1},
				Roughness: 0.42,
				Metallic:  0.86,
			},
		},
		{
			sub: bufs.emitter,
			mat: scenemodel.Material{
				Name:      "radararray_emitter",
				BaseColor: math3d.Vec4{X: emitterCol[0], Y: emitterCol[1], Z: emitterCol[2], W: 1},
				Roughness: 0.28,
				Metallic:  0.65,
			},
		},
		{
			sub: bufs.glass,
			mat: scenemodel.Material{
				Name:      "radararray_glass",
				BaseColor: math3d.Vec4{X: glassCol[0], Y: glassCol[1], Z: glassCol[2], W: 1},
				Roughness: 0.12,
				Metallic:  0.10,
			},
		},
		{
			sub: bufs.beaconRed,
			mat: scenemodel.Material{
				Name:      "radararray_beacon_red",
				BaseColor: math3d.Vec4{X: beaconCol[0], Y: beaconCol[1], Z: beaconCol[2], W: 1},
				Roughness: beaconRough,
				Metallic:  0.05,
				Emissive:  beaconEmit,
			},
		},
		{
			sub: bufs.telemetryGlow,
			mat: scenemodel.Material{
				Name:      "radararray_telemetry_glow",
				BaseColor: math3d.Vec4{X: telemetryCol[0], Y: telemetryCol[1], Z: telemetryCol[2], W: 1},
				Roughness: telemetryRough,
				Metallic:  0.05,
				Emissive:  telemetryEmit,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("radararray")
	if err := root.AddChild(node); err != nil {
		return nil, mrdraReport{}, fmt.Errorf("gen mesh radararray: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radararray": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radararray",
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

	rep := mrdraReport{
		Style:       style,
		Width:       mrdraCleanZero(bMax[0] - bMin[0]),
		Depth:       mrdraCleanZero(bMax[2] - bMin[2]),
		Height:      mrdraCleanZero(bMax[1] - bMin[1]),
		Yaw:         mrdraCleanZero(opts.Yaw),
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mrdraCleanVec3(bMin),
		BoundsMax:   mrdraCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrdraWriteGLB(outPath string, opts mrdraOptions) (mrdraReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrdraReport{}, errors.New("gen mesh radararray: output path is required")
	}

	built, rep, err := mrdraBuildModel(opts)
	if err != nil {
		return mrdraReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrdraReport{}, fmt.Errorf("gen mesh radararray: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrdraReport{}, fmt.Errorf("gen mesh radararray: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mrdraWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrdraReport{}, fmt.Errorf("gen mesh radararray: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Shared Architectural Sub-Assemblies
// -----------------------------------------------------------------------------

func mrdraAddSlewingRing(base *mrdraSceneBuffers, yBottom, radius, height float64) {
	// Lower bolted flange collar.
	base.steel.addCylinder(mrdraV3(0, yBottom+height*0.18, 0), mrdraV3(0, 1, 0), radius*1.08, height*0.36, 24, true)
	// Main geared race drum.
	base.steel.addCylinder(mrdraV3(0, yBottom+height*0.56, 0), mrdraV3(0, 1, 0), radius, height*0.44, 24, true)
	// Upper turret bearing flange.
	base.armor.addCylinder(mrdraV3(0, yBottom+height*0.88, 0), mrdraV3(0, 1, 0), radius*1.04, height*0.24, 24, true)

	// Radial gear teeth / bolt lugs around the slewing ring.
	const lugs = 16
	for i := 0; i < lugs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(lugs)
		r := radius * 1.03
		cx, cz := math.Cos(ang)*r, math.Sin(ang)*r
		base.steel.addBoxRotY(mrdraV3(cx, yBottom+height*0.56, cz), 0.14, height*0.36, 0.14, -ang)
	}

	// Twin hydraulic azimuth drive motor housings on opposite sides.
	for _, sign := range []float64{-1, 1} {
		base.steel.addCylinder(
			mrdraV3(sign*(radius*0.92), yBottom+height*0.5, 0),
			mrdraV3(0, 1, 0), 0.24, height*0.72, 12, true,
		)
	}
}

func mrdraAddAccessLadder(steel *mrdraSubmesh, x, z, yBot, yTop, facingZ float64, withCage bool) {
	const halfW = 0.26
	// Side stiles.
	for _, sx := range []float64{-halfW, halfW} {
		steel.addCylinder(mrdraV3(x+sx, (yBot+yTop)*0.5, z), mrdraV3(0, 1, 0), 0.028, yTop-yBot, 8, true)
	}
	// Standoff wall brackets.
	for y := yBot + 0.6; y < yTop-0.2; y += 1.4 {
		for _, sx := range []float64{-halfW, halfW} {
			steel.addBox(mrdraV3(x+sx, y, z-facingZ*0.14), 0.05, 0.06, 0.28)
		}
	}
	// Rungs every 0.34m.
	for y := yBot + 0.30; y < yTop-0.12; y += 0.34 {
		steel.addCylinder(mrdraV3(x, y, z), mrdraV3(1, 0, 0), 0.018, halfW*2, 8, true)
	}
	if !withCage || yTop-yBot < 2.2 {
		return
	}
	// Safety cage hoops starting 2.0m above ground.
	cageStart := yBot + 1.8
	const cageR = 0.38
	const hoopSegs = 8
	for y := cageStart; y <= yTop-0.15; y += 0.95 {
		for s := 0; s < hoopSegs; s++ {
			a0 := math.Pi * float64(s) / float64(hoopSegs)
			a1 := math.Pi * float64(s+1) / float64(hoopSegs)
			p0 := mrdraV3(x+math.Cos(a0)*cageR, y, z+facingZ*math.Sin(a0)*cageR)
			p1 := mrdraV3(x+math.Cos(a1)*cageR, y, z+facingZ*math.Sin(a1)*cageR)
			steel.addBeam(p0, p1, 0.03, 0.03)
		}
	}
	// Vertical cage straps.
	for _, a := range []float64{math.Pi * 0.2, math.Pi * 0.5, math.Pi * 0.8} {
		px := x + math.Cos(a)*cageR
		pz := z + facingZ*math.Sin(a)*cageR
		steel.addBeam(mrdraV3(px, cageStart, pz), mrdraV3(px, yTop-0.15, pz), 0.028, 0.028)
	}
}

func mrdraAddRectCatwalkRailings(steel *mrdraSubmesh, yDeck, halfX, halfZ, railH float64, skipBackGap bool) {
	// Perimeter deck rim & toe-board.
	const rimT = 0.08
	const postR = 0.028
	addEdge := func(p0, p1 mrdraVec3, posts int) {
		// Toe-board.
		mid := p0.add(p1).mul(0.5)
		steel.addBeam(mrdraV3(p0.x, yDeck+0.07, p0.z), mrdraV3(p1.x, yDeck+0.07, p1.z), 0.03, 0.14)
		// Mid & top rails.
		steel.addBeam(mrdraV3(p0.x, yDeck+railH*0.52, p0.z), mrdraV3(p1.x, yDeck+railH*0.52, p1.z), 0.032, 0.032)
		steel.addBeam(mrdraV3(p0.x, yDeck+railH, p0.z), mrdraV3(p1.x, yDeck+railH, p1.z), 0.04, 0.04)
		_ = mid
		for i := 0; i <= posts; i++ {
			t := float64(i) / float64(posts)
			px := p0.x + (p1.x-p0.x)*t
			pz := p0.z + (p1.z-p0.z)*t
			steel.addCylinder(mrdraV3(px, yDeck+railH*0.5, pz), mrdraV3(0, 1, 0), postR, railH, 8, true)
		}
	}

	cFL := mrdraV3(-halfX, yDeck, halfZ)
	cFR := mrdraV3(halfX, yDeck, halfZ)
	cBR := mrdraV3(halfX, yDeck, -halfZ)
	cBL := mrdraV3(-halfX, yDeck, -halfZ)

	addEdge(cFL, cFR, 4)
	addEdge(cFR, cBR, 4)
	addEdge(cBL, cFL, 4)
	if skipBackGap {
		// Leave a 0.9m ladder access gap centered at X=0 on the -Z edge.
		addEdge(cBR, mrdraV3(0.45, yDeck, -halfZ), 2)
		addEdge(mrdraV3(-0.45, yDeck, -halfZ), cBL, 2)
	} else {
		addEdge(cBR, cBL, 4)
	}
	_ = rimT
}

func mrdraAddCircularCatwalk(steel *mrdraSubmesh, yDeck, innerR, outerR, railH float64, segs int) {
	// Deck ring plate.
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		midA := (a0 + a1) * 0.5
		rMid := (innerR + outerR) * 0.5
		chord := 2 * outerR * math.Sin(math.Pi/float64(segs))
		radialW := outerR - innerR
		cx, cz := math.Cos(midA)*rMid, math.Sin(midA)*rMid
		steel.addBoxRotY(mrdraV3(cx, yDeck-0.06, cz), radialW, 0.12, chord*0.98, -midA)

		// Support brackets under deck every 2nd segment.
		if i%2 == 0 {
			pInner := mrdraV3(math.Cos(a0)*innerR*0.95, yDeck-0.75, math.Sin(a0)*innerR*0.95)
			pOuter := mrdraV3(math.Cos(a0)*outerR*0.96, yDeck-0.10, math.Sin(a0)*outerR*0.96)
			steel.addBeam(pInner, pOuter, 0.08, 0.08)
		}

		// Skip one segment on -Z for ladder access.
		if math.Sin(midA) < -0.92 {
			continue
		}
		p0 := mrdraV3(math.Cos(a0)*outerR, yDeck, math.Sin(a0)*outerR)
		p1 := mrdraV3(math.Cos(a1)*outerR, yDeck, math.Sin(a1)*outerR)
		steel.addBeam(mrdraV3(p0.x, yDeck+0.07, p0.z), mrdraV3(p1.x, yDeck+0.07, p1.z), 0.03, 0.12)
		steel.addBeam(mrdraV3(p0.x, yDeck+railH*0.52, p0.z), mrdraV3(p1.x, yDeck+railH*0.52, p1.z), 0.03, 0.03)
		steel.addBeam(mrdraV3(p0.x, yDeck+railH, p0.z), mrdraV3(p1.x, yDeck+railH, p1.z), 0.038, 0.038)
		steel.addCylinder(mrdraV3(p0.x, yDeck+railH*0.5, p0.z), mrdraV3(0, 1, 0), 0.026, railH, 8, true)
	}
}

func mrdraAddBeacon(bufs *mrdraSceneBuffers, basePos mrdraVec3, mastH float64) {
	if mastH > 0.05 {
		bufs.steel.addCylinder(
			mrdraV3(basePos.x, basePos.y+mastH*0.5, basePos.z),
			mrdraV3(0, 1, 0), 0.045, mastH, 8, true,
		)
	}
	lampY := basePos.y + mastH
	bufs.steel.addCylinder(mrdraV3(basePos.x, lampY+0.06, basePos.z), mrdraV3(0, 1, 0), 0.11, 0.12, 10, true)
	bufs.beaconRed.addSphere(mrdraV3(basePos.x, lampY+0.21, basePos.z), 0.12, 0.15, 0.12, 12, 8)
}

func mrdraAddShelterDetails(bufs *mrdraSceneBuffers, center mrdraVec3, w, h, d float64) {
	// Main armored equipment shelter box.
	bufs.armor.addBox(center, w, h, d)
	// Roof cap lip.
	bufs.steel.addBox(mrdraV3(center.x, center.y+h*0.5+0.06, center.z), w+0.16, 0.12, d+0.16)

	// Recessed blast door on -Z face.
	doorZ := center.z - d*0.5
	bufs.steel.addBox(mrdraV3(center.x-w*0.18, center.y-h*0.08, doorZ-0.04), 1.05, h*0.76, 0.10)
	bufs.armor.addBox(mrdraV3(center.x-w*0.18, center.y-h*0.08, doorZ-0.07), 0.88, h*0.68, 0.06)
	// Door wheel/handle bar.
	bufs.steel.addBox(mrdraV3(center.x-w*0.18+0.26, center.y-h*0.06, doorZ-0.12), 0.12, 0.24, 0.06)

	// Control-room observation slit & glowing telemetry strip on +Z face.
	frontZ := center.z + d*0.5
	bufs.steel.addBox(mrdraV3(center.x, center.y+h*0.14, frontZ+0.04), w*0.56, 0.54, 0.10)
	bufs.glass.addBox(mrdraV3(center.x, center.y+h*0.14, frontZ+0.07), w*0.50, 0.40, 0.06)
	bufs.telemetryGlow.addBox(mrdraV3(center.x, center.y+h*0.36, frontZ+0.06), w*0.54, 0.09, 0.06)

	// Side HVAC louver unit on +X wall.
	sideX := center.x + w*0.5
	bufs.steel.addBox(mrdraV3(sideX+0.18, center.y-h*0.05, center.z), 0.36, h*0.48, d*0.42)
	for i := -2; i <= 2; i++ {
		ly := center.y - h*0.05 + float64(i)*0.16
		bufs.emitter.addBox(mrdraV3(sideX+0.36, ly, center.z), 0.06, 0.06, d*0.34)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Military Phased-Array Early-Warning Radar Installation ("phased")
// -----------------------------------------------------------------------------

func mrdraBuildPhased(base, turret *mrdraSceneBuffers, rng *mrdraRNG) {
	// 1. Reinforced concrete foundation pad & perimeter anchor piers.
	base.concrete.addOctagonPrism(mrdraV3(0, 0.35, 0), 4.85, 4.65, 0.70, math.Pi/8)
	base.concrete.addBox(mrdraV3(0, 0.85, 0), 6.8, 0.34, 6.8)
	for _, sx := range []float64{-3.6, 3.6} {
		for _, sz := range []float64{-3.6, 3.6} {
			base.concrete.addBox(mrdraV3(sx, 0.42, sz), 0.72, 0.84, 0.72)
			base.steel.addCylinder(mrdraV3(sx, 0.92, sz), mrdraV3(0, 1, 0), 0.14, 0.22, 8, true)
		}
	}

	// 2. Concrete & armored equipment shelter bunker (y = 1.02 .. 3.62).
	base.concrete.addBox(mrdraV3(0, 2.32, 0), 5.6, 2.60, 5.6)
	mrdraAddShelterDetails(base, mrdraV3(0, 2.28, 0), 5.76, 2.40, 5.76)

	// Corner armored buttress ribs on the bunker.
	for _, sx := range []float64{-2.95, 2.95} {
		for _, sz := range []float64{-2.95, 2.95} {
			base.armor.addBox(mrdraV3(sx, 2.32, sz), 0.42, 2.62, 0.42)
		}
	}

	// 3. Upper catwalk deck at y = 3.65m with safety railings & caged ladder on -Z.
	const deckY = 3.65
	base.steel.addBox(mrdraV3(0, deckY-0.08, 0), 7.2, 0.16, 7.2)
	mrdraAddRectCatwalkRailings(base.steel, deckY, 3.52, 3.52, 1.05, true)
	mrdraAddAccessLadder(base.steel, 0, -3.66, 0.70, deckY+0.05, -1, true)

	// 4. Heavy slewing turret ring (y = 3.65 .. 4.35).
	mrdraAddSlewingRing(base, deckY, 2.35, 0.72)

	// 5. Rotating sloped armored bunker tower (mounted in turret buffers).
	// Slanted front face tilted back ~20 degrees from vertical.
	const turretBaseY = 4.35
	const towerH = 7.10
	const tiltDeg = 20.0
	tiltRad := tiltDeg * math.Pi / 180.0

	// Main armored turret chassis built as stepped sloped block.
	// Lower armored collar & rear equipment bustle.
	turret.armor.addBox(mrdraV3(0, turretBaseY+0.45, -0.25), 5.10, 0.90, 4.90)
	// Sloped main radar housing constructed as 6 stacked beveled tiers tapering backward.
	const tiers = 6
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		tMid := (t0 + t1) * 0.5
		hSlice := (towerH - 0.90) / float64(tiers)
		yMid := turretBaseY + 0.90 + tMid*(towerH-0.90)
		// Front face shifts backward as Y increases.
		frontZ := 2.15 - tMid*(towerH-0.90)*math.Tan(tiltRad)
		backZ := -2.65 + tMid*0.45
		depth := frontZ - backZ
		zMid := (frontZ + backZ) * 0.5
		width := 5.15 - tMid*0.55
		turret.armor.addBox(mrdraV3(0, yMid, zMid), width, hSlice+0.02, depth)
	}

	// Heavy rear counterweight & cooling housing bustle.
	turret.steel.addBox(mrdraV3(0, turretBaseY+2.50, -2.85), 3.60, 2.80, 1.15)
	turret.telemetryGlow.addBox(mrdraV3(0, turretBaseY+3.55, -3.45), 2.40, 0.14, 0.08)

	// Side cooling louver banks on +X and -X cheeks.
	for _, sign := range []float64{-1, 1} {
		cx := sign * 2.52
		turret.steel.addBox(mrdraV3(cx, turretBaseY+3.40, -0.70), 0.24, 3.60, 2.30)
		for l := 0; l < 9; l++ {
			ly := turretBaseY + 1.90 + float64(l)*0.36
			turret.emitter.addBox(mrdraV3(cx+sign*0.12, ly, -0.70), 0.10, 0.11, 2.05)
		}
	}

	// 6. Huge octagonal phased-array emitter face mounted flush on the sloped front!
	// Face normal points forward (+Z) and upward (+Y) by tiltRad.
	faceNormal := mrdraV3(0, math.Sin(tiltRad), math.Cos(tiltRad)).norm()
	faceRight := mrdraV3(1, 0, 0)
	faceUp := faceNormal.cross(faceRight).norm()
	// Center of the sloped front face.
	midH := (towerH - 0.90) * 0.5
	faceCenterY := turretBaseY + 0.90 + midH
	faceCenterZ := 2.15 - midH*math.Tan(tiltRad) + 0.18
	faceCenter := mrdraV3(0, faceCenterY, faceCenterZ)

	// Outer octagonal armored bezel frame.
	mrdraAddOrientedOctagon(turret.steel, faceCenter, faceRight, faceUp, faceNormal, 2.68, 2.52, 0.36)
	// Main dark composite octagonal phased-array aperture plate.
	plateCenter := faceCenter.add(faceNormal.mul(0.14))
	mrdraAddOrientedOctagon(turret.emitter, plateCenter, faceRight, faceUp, faceNormal, 2.36, 2.32, 0.12)

	// Sub-array T/R emitter tile grid across the octagonal face.
	const tileStep = 0.62
	for gx := -3; gx <= 3; gx++ {
		for gy := -3; gy <= 3; gy++ {
			ox := float64(gx) * tileStep
			oy := float64(gy) * tileStep
			if math.Abs(ox)+math.Abs(oy) > 2.65 || math.Abs(ox) > 1.95 || math.Abs(oy) > 1.95 {
				continue
			}
			p := plateCenter.add(faceRight.mul(ox)).add(faceUp.mul(oy)).add(faceNormal.mul(0.08))
			turret.armor.addBoxBasis(p, faceRight, faceUp, faceNormal, 0.50, 0.50, 0.06)
			// Active calibration emitter dot on select rows.
			if (gx+gy)%2 == 0 {
				pDot := p.add(faceNormal.mul(0.04))
				turret.emitter.addBoxBasis(pDot, faceRight, faceUp, faceNormal, 0.34, 0.34, 0.04)
			}
		}
	}

	// Upper & lower status telemetry strips framing the array aperture.
	for _, sgn := range []float64{-1, 1} {
		stripPos := plateCenter.add(faceUp.mul(sgn * 2.18)).add(faceNormal.mul(0.10))
		turret.telemetryGlow.addBoxBasis(stripPos, faceRight, faceUp, faceNormal, 1.50, 0.09, 0.06)
	}

	// 7. Roof deck equipment: comms whip antennas, satcom dome, aviation warning beacons.
	roofY := turretBaseY + towerH
	turret.steel.addBox(mrdraV3(0, roofY+0.08, -1.15), 4.20, 0.16, 2.50)

	// Four comms whip antennas with seed-varied heights.
	whipOffsets := [][2]float64{
		{-1.75, -2.05},
		{1.75, -2.05},
		{-1.75, -0.35},
		{1.75, -0.35},
	}
	for i, off := range whipOffsets {
		whipH := 2.40 + rng.float64()*0.95
		if i < 2 {
			whipH += 0.65
		}
		turret.steel.addCylinder(mrdraV3(off[0], roofY+0.25, off[1]), mrdraV3(0, 1, 0), 0.09, 0.34, 8, true)
		turret.steel.addFrustum(
			mrdraV3(off[0], roofY+0.42, off[1]),
			mrdraV3(off[0], roofY+0.42+whipH, off[1]),
			0.045, 0.012, 8, true,
		)
	}

	// Small roof satcom radome.
	turret.whitePaint.addSphere(mrdraV3(0, roofY+0.55, -1.55), 0.58, 0.52, 0.58, 16, 10)
	turret.steel.addCylinder(mrdraV3(0, roofY+0.20, -1.55), mrdraV3(0, 1, 0), 0.60, 0.24, 16, true)

	// Dual corner aviation warning beacons on roof.
	mrdraAddBeacon(turret, mrdraV3(-1.85, roofY+0.16, -1.15), 0.55)
	mrdraAddBeacon(turret, mrdraV3(1.85, roofY+0.16, -1.15), 0.55)
}

// -----------------------------------------------------------------------------
// Style 2: Deep-Space Parabolic Telemetry Dish Tower ("telemetry")
// -----------------------------------------------------------------------------

func mrdraBuildTelemetry(base, turret *mrdraSceneBuffers, rng *mrdraRNG) {
	// 1. Wide octagonal reinforced concrete foundation pad with radial anchor piers.
	base.concrete.addOctagonPrism(mrdraV3(0, 0.36, 0), 5.10, 4.85, 0.72, math.Pi/8)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4 + math.Pi/8
		px, pz := math.Cos(ang)*4.55, math.Sin(ang)*4.55
		base.concrete.addBoxRotY(mrdraV3(px, 0.45, pz), 0.85, 0.90, 0.65, -ang)
	}

	// 2. Tapered octagonal concrete pedestal tower (y = 0.72 .. 5.20).
	base.concrete.addOctagonPrism(mrdraV3(0, 2.96, 0), 3.35, 2.45, 4.48, math.Pi/8)

	// Base equipment shelter integrated on the front-side of the pedestal.
	mrdraAddShelterDetails(base, mrdraV3(0, 1.85, 2.55), 3.40, 2.25, 2.20)

	// 3. Circular maintenance catwalk at y = 4.75m with ladder on -Z.
	const deckY = 4.75
	mrdraAddCircularCatwalk(base.steel, deckY, 2.38, 3.45, 1.05, 16)
	mrdraAddAccessLadder(base.steel, 0, -3.28, 0.72, deckY+0.05, -1, true)

	// 4. Heavy slewing azimuth ring (y = 5.20 .. 5.85).
	mrdraAddSlewingRing(base, 5.20, 2.25, 0.65)

	// 5. Rotating white-painted azimuth turntable deck & twin equipment cabinets.
	const deckTop = 5.85
	turret.whitePaint.addCylinder(mrdraV3(0, deckTop+0.28, 0), mrdraV3(0, 1, 0), 2.55, 0.56, 20, true)
	turret.whitePaint.addBox(mrdraV3(0, deckTop+0.92, -1.45), 2.90, 0.95, 1.30)
	turret.telemetryGlow.addBox(mrdraV3(0, deckTop+1.15, -2.12), 1.85, 0.12, 0.06)

	// 6. Dual-truss white-painted elevation yoke rising to pivotY = 10.6m.
	const pivotY = 10.60
	const yokeHalfX = 2.15
	for _, sign := range []float64{-1, 1} {
		xOut := sign * (yokeHalfX + 0.35)
		xIn := sign * (yokeHalfX - 0.15)
		// Front & rear inclined A-frame legs.
		pFL := mrdraV3(xOut, deckTop+0.50, 1.35)
		pBL := mrdraV3(xOut, deckTop+0.50, -1.35)
		pTopOut := mrdraV3(xIn, pivotY, 0)
		turret.whitePaint.addBeam(pFL, pTopOut, 0.34, 0.34)
		turret.whitePaint.addBeam(pBL, pTopOut, 0.34, 0.34)
		// Inner parallel truss chords.
		pFLi := mrdraV3(xIn, deckTop+0.50, 0.95)
		pBLi := mrdraV3(xIn, deckTop+0.50, -0.95)
		turret.whitePaint.addBeam(pFLi, pTopOut, 0.24, 0.24)
		turret.whitePaint.addBeam(pBLi, pTopOut, 0.24, 0.24)
		// Horizontal & diagonal steel cross-bracing between legs.
		for _, frac := range []float64{0.32, 0.64} {
			yBrace := deckTop + 0.50 + (pivotY-(deckTop+0.50))*frac
			zSpan := 1.35 * (1.0 - frac)
			xMid := xOut + (xIn-xOut)*frac
			turret.steel.addBeam(mrdraV3(xMid, yBrace, -zSpan), mrdraV3(xMid, yBrace, zSpan), 0.14, 0.14)
		}
		// Trunnion bearing housing drum at pivotY.
		turret.steel.addCylinder(mrdraV3(sign*yokeHalfX, pivotY, 0), mrdraV3(1, 0, 0), 0.52, 0.68, 16, true)
	}
	// Cross axle tube connecting left and right trunnion bearings.
	turret.steel.addCylinder(mrdraV3(0, pivotY, 0), mrdraV3(1, 0, 0), 0.34, yokeHalfX*2.05, 16, true)

	// 7. Deep parabolic dish pitched upward at ~36 degrees (+ small seed variation).
	elevDeg := 36.0 + (rng.float64()-0.5)*5.0
	elevRad := elevDeg * math.Pi / 180.0
	dishAxis := mrdraV3(0, math.Sin(elevRad), math.Cos(elevRad)).norm()
	dishRight := mrdraV3(1, 0, 0)
	dishUp := dishAxis.cross(dishRight).norm()

	const dishRadius = 4.35
	const dishDepth = 1.48
	const dishThick = 0.14
	dishApex := mrdraV3(0, pivotY, 0).add(dishAxis.mul(0.55))

	// Parabolic dish shell (white painted front reflector, steel backing shell).
	mrdraAddParabolicDish(
		turret.whitePaint, turret.steel,
		dishApex, dishAxis, dishRight, dishUp,
		dishRadius, dishDepth, dishThick, 32, 10,
	)

	// Structural backing ring & 8 radial backing ribs behind the dish.
	ringCenter := dishApex.add(dishAxis.mul(0.20))
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4
		dir := dishRight.mul(math.Cos(ang)).add(dishUp.mul(math.Sin(ang)))
		pInner := ringCenter.add(dir.mul(0.95)).sub(dishAxis.mul(0.35))
		pOuter := dishApex.add(dir.mul(dishRadius * 0.88)).add(dishAxis.mul(dishDepth*0.76 - 0.25))
		turret.steel.addBeam(pInner, pOuter, 0.14, 0.18)
	}
	// Central dish hub drum.
	turret.steel.addCylinder(dishApex.sub(dishAxis.mul(0.18)), dishAxis, 1.05, 0.72, 18, true)

	// 8. 4-strut feedhorn quadripod converging to the focal point.
	focalDist := (dishRadius * dishRadius) / (4.0 * dishDepth)
	// Place sub-reflector slightly inside geometric focus for realistic Cassegrain look.
	feedPos := dishApex.add(dishAxis.mul(focalDist * 0.92))
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		dir := dishRight.mul(math.Cos(ang)).add(dishUp.mul(math.Sin(ang)))
		rAnchor := dishRadius * 0.76
		zAnchor := dishDepth * (rAnchor * rAnchor) / (dishRadius * dishRadius)
		pBase := dishApex.add(dir.mul(rAnchor)).add(dishAxis.mul(zAnchor))
		pTip := feedPos.add(dir.mul(0.32))
		turret.whitePaint.addBeam(pBase, pTip, 0.11, 0.11)
	}
	// Sub-reflector & Cassegrain feedhorn housing at the focal point.
	turret.steel.addCylinder(feedPos, dishAxis, 0.48, 0.42, 16, true)
	turret.emitter.addCylinder(feedPos.sub(dishAxis.mul(0.24)), dishAxis, 0.38, 0.16, 16, true)
	turret.whitePaint.addSphere(feedPos.add(dishAxis.mul(0.22)), 0.44, 0.30, 0.44, 14, 8)
	// Central waveguide feed cone at dish apex.
	turret.emitter.addFrustum(
		dishApex.add(dishAxis.mul(0.05)),
		dishApex.add(dishAxis.mul(0.85)),
		0.42, 0.24, 14, true,
	)

	// 9. Rear counterweight boom & armored ballast blocks behind pivot.
	cwCenter := mrdraV3(0, pivotY, 0).sub(dishAxis.mul(2.15))
	for _, sign := range []float64{-1, 1} {
		p0 := mrdraV3(sign*0.85, pivotY, 0)
		p1 := cwCenter.add(dishRight.mul(sign * 1.15))
		turret.steel.addBeam(p0, p1, 0.24, 0.24)
	}
	turret.armor.addBoxBasis(cwCenter, dishRight, dishUp, dishAxis, 3.10, 0.95, 1.05)
	turret.redPaint.addBoxBasis(cwCenter.sub(dishAxis.mul(0.55)), dishRight, dishUp, dishAxis, 2.85, 0.22, 0.08)

	// 10. Aviation obstruction beacons on yoke peaks & sub-reflector tip.
	mrdraAddBeacon(turret, mrdraV3(-yokeHalfX, pivotY+0.52, 0), 0.45)
	mrdraAddBeacon(turret, mrdraV3(yokeHalfX, pivotY+0.52, 0), 0.45)
}

// -----------------------------------------------------------------------------
// Style 3: Rotating Naval / Airfield Lattice Search Radar Tower ("airsearch")
// -----------------------------------------------------------------------------

func mrdraBuildAirSearch(base, turret *mrdraSceneBuffers, rng *mrdraRNG) {
	// 1. Reinforced concrete pad & 4 corner anchor footings.
	base.concrete.addBox(mrdraV3(0, 0.30, 0), 6.20, 0.60, 6.20)
	const baseHalf = 2.25
	const topHalf = 1.05
	const towerBotY = 0.60
	const towerTopY = 13.60

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			base.concrete.addBox(mrdraV3(sx*baseHalf, 0.48, sz*baseHalf), 0.85, 0.96, 0.85)
			base.steel.addBox(mrdraV3(sx*baseHalf, 0.99, sz*baseHalf), 0.56, 0.08, 0.56)
		}
	}

	// Ground-level radar equipment shelter tucked at the base of the lattice tower.
	mrdraAddShelterDetails(base, mrdraV3(0, 1.75, 0), 3.10, 2.30, 3.10)

	// 2. Tall red-and-white painted lattice steel tower (6 alternating bays).
	const bays = 6
	bayH := (towerTopY - towerBotY) / float64(bays)
	for b := 0; b < bays; b++ {
		y0 := towerBotY + float64(b)*bayH
		y1 := y0 + bayH
		f0 := float64(b) / float64(bays)
		f1 := float64(b+1) / float64(bays)
		h0 := baseHalf + (topHalf-baseHalf)*f0
		h1 := baseHalf + (topHalf-baseHalf)*f1

		// Alternate international-orange-red and white bands.
		paintSub := base.redPaint
		if b%2 == 1 {
			paintSub = base.whitePaint
		}

		c0 := [4]mrdraVec3{
			mrdraV3(-h0, y0, -h0),
			mrdraV3(h0, y0, -h0),
			mrdraV3(h0, y0, h0),
			mrdraV3(-h0, y0, h0),
		}
		c1 := [4]mrdraVec3{
			mrdraV3(-h1, y1, -h1),
			mrdraV3(h1, y1, -h1),
			mrdraV3(h1, y1, h1),
			mrdraV3(-h1, y1, h1),
		}

		// 4 corner main legs + horizontal girts + X-bracing on all 4 faces.
		for k := 0; k < 4; k++ {
			next := (k + 1) % 4
			paintSub.addCylinder(c0[k].add(c1[k]).mul(0.5), c1[k].sub(c0[k]), 0.11, c1[k].sub(c0[k]).len(), 8, true)
			paintSub.addBeam(c1[k], c1[next], 0.10, 0.10)
			// X-braces (skip bottom bay front/back lower clutter where shelter sits, still brace upper half).
			if b > 0 {
				paintSub.addBeam(c0[k], c1[next], 0.068, 0.068)
				paintSub.addBeam(c0[next], c1[k], 0.068, 0.068)
			} else {
				// High portal brace above shelter roof.
				m0 := c0[k].add(c1[k]).mul(0.55)
				m1 := c0[next].add(c1[next]).mul(0.55)
				paintSub.addBeam(m0, c1[next], 0.068, 0.068)
				paintSub.addBeam(m1, c1[k], 0.068, 0.068)
			}
		}
	}

	// 3. Access ladder climbing up the -Z side & upper maintenance catwalk platform.
	// Vertical ladder aligned just outside the top crown edge, braced to the tower.
	ladderZ := -topHalf - 0.92
	mrdraAddAccessLadder(base.steel, 0, ladderZ, 0.60, towerTopY+0.05, -1, true)
	for y := 2.8; y < towerTopY-0.5; y += 2.6 {
		frac := (y - towerBotY) / (towerTopY - towerBotY)
		curHalf := baseHalf + (topHalf-baseHalf)*frac
		base.steel.addBeam(mrdraV3(-0.26, y, -curHalf), mrdraV3(-0.26, y, ladderZ), 0.06, 0.06)
		base.steel.addBeam(mrdraV3(0.26, y, -curHalf), mrdraV3(0.26, y, ladderZ), 0.06, 0.06)
	}

	// Upper catwalk platform at y = 13.60m with safety railings.
	const catHalf = 1.95
	base.steel.addBox(mrdraV3(0, towerTopY-0.08, 0), catHalf*2, 0.16, catHalf*2)
	mrdraAddRectCatwalkRailings(base.steel, towerTopY, catHalf-0.05, catHalf-0.05, 1.05, true)

	// 4. Slewing turret ring & drive pedestal (y = 13.60 .. 14.55).
	mrdraAddSlewingRing(base, towerTopY, 0.96, 0.56)
	const driveY = towerTopY + 0.56
	turret.whitePaint.addCylinder(mrdraV3(0, driveY+0.42, 0), mrdraV3(0, 1, 0), 0.82, 0.84, 16, true)
	turret.steel.addBox(mrdraV3(0, driveY+0.96, 0), 1.35, 0.36, 1.15)
	turret.telemetryGlow.addBox(mrdraV3(0, driveY+0.68, -0.84), 0.78, 0.10, 0.06)

	// 5. Wide curved slotted-mesh air-traffic radar bar (y = 15.10 .. 17.40).
	barCenterY := driveY + 1.95
	barWidth := 7.60 + (rng.float64()-0.5)*0.40
	const barHeight = 2.05
	const curveDepth = 1.05
	const curveSegs = 16

	// Helper: point on the parabolic-curved radar bar at horizontal parameter u in [-1, 1] and vertical offset dy.
	barPoint := func(u, dy, zOff float64) mrdraVec3 {
		x := u * barWidth * 0.5
		// Concave forward (+Z): edges curve toward +Z, center sits back at -Z.
		z := -0.35 + (u*u)*curveDepth + zOff
		return mrdraV3(x, barCenterY+dy, z)
	}

	// Top, middle, and bottom curved tubular white frame rails.
	for _, dy := range []float64{-barHeight * 0.5, 0, barHeight * 0.5} {
		for s := 0; s < curveSegs; s++ {
			u0 := -1.0 + 2.0*float64(s)/float64(curveSegs)
			u1 := -1.0 + 2.0*float64(s+1)/float64(curveSegs)
			turret.whitePaint.addBeam(barPoint(u0, dy, 0), barPoint(u1, dy, 0), 0.11, 0.11)
		}
	}

	// Horizontal slotted-mesh reflector slats across the height of the bar.
	const slatRows = 9
	for r := 0; r < slatRows; r++ {
		dy := -barHeight*0.44 + float64(r)*(barHeight*0.88)/float64(slatRows-1)
		for s := 0; s < curveSegs; s++ {
			u0 := -0.96 + 1.92*float64(s)/float64(curveSegs)
			u1 := -0.96 + 1.92*float64(s+1)/float64(curveSegs)
			turret.emitter.addBeam(barPoint(u0, dy, 0.04), barPoint(u1, dy, 0.04), 0.055, 0.07)
		}
	}

	// Vertical curved-profile structural ribs & rear truss spine.
	for s := 0; s <= curveSegs; s += 2 {
		u := -1.0 + 2.0*float64(s)/float64(curveSegs)
		pBot := barPoint(u, -barHeight*0.5, -0.02)
		pTop := barPoint(u, barHeight*0.5, -0.02)
		sub := turret.whitePaint
		if s == 0 || s == curveSegs {
			sub = turret.redPaint
		}
		sub.addBeam(pBot, pTop, 0.10, 0.14)
	}
	// Rear diagonal support arms from central gearbox out to the curved bar.
	for _, sign := range []float64{-1, 1} {
		pHub := mrdraV3(sign*0.45, driveY+0.96, 0)
		pBarBot := barPoint(sign*0.52, -barHeight*0.45, -0.10)
		pBarTop := barPoint(sign*0.35, barHeight*0.20, -0.10)
		turret.steel.addBeam(pHub, pBarBot, 0.12, 0.12)
		turret.steel.addBeam(pHub, pBarTop, 0.10, 0.10)
	}

	// Forward-projecting feedhorn boom & emitter horn aimed into the curved reflector.
	hornPos := mrdraV3(0, barCenterY-0.10, 2.05)
	turret.steel.addBeam(mrdraV3(0, driveY+0.96, 0.35), hornPos, 0.12, 0.12)
	turret.steel.addBeam(barPoint(0, -barHeight*0.48, 0.05), hornPos, 0.09, 0.09)
	turret.emitter.addBox(hornPos, 0.42, 0.34, 0.48)
	turret.whitePaint.addBox(mrdraV3(0, barCenterY-0.10, 2.28), 0.36, 0.28, 0.10)

	// Secondary IFF (Identification Friend or Foe) bar mounted above the main reflector.
	iffY := barCenterY + barHeight*0.5 + 0.52
	turret.whitePaint.addBox(mrdraV3(0, iffY, -0.25), barWidth*0.62, 0.24, 0.22)
	for _, sign := range []float64{-1, 1} {
		turret.steel.addBeam(barPoint(sign*0.24, barHeight*0.5, -0.05), mrdraV3(sign*barWidth*0.22, iffY-0.10, -0.25), 0.08, 0.08)
	}
	for i := -4; i <= 4; i++ {
		turret.emitter.addBox(mrdraV3(float64(i)*0.45, iffY, -0.10), 0.12, 0.16, 0.10)
	}

	// 6. Dual red aviation obstruction beacons at left and right tips of the radar bar.
	tipL := barPoint(-1.0, barHeight*0.5, 0)
	tipR := barPoint(1.0, barHeight*0.5, 0)
	mrdraAddBeacon(turret, tipL, 0.55)
	mrdraAddBeacon(turret, tipR, 0.55)
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

type mrdraVec3 struct {
	x, y, z float64
}

func mrdraV3(x, y, z float64) mrdraVec3 { return mrdraVec3{x: x, y: y, z: z} }

func (v mrdraVec3) add(o mrdraVec3) mrdraVec3 { return mrdraVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrdraVec3) sub(o mrdraVec3) mrdraVec3 { return mrdraVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrdraVec3) mul(s float64) mrdraVec3   { return mrdraVec3{v.x * s, v.y * s, v.z * s} }
func (v mrdraVec3) dot(o mrdraVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrdraVec3) cross(o mrdraVec3) mrdraVec3 {
	return mrdraVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrdraVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrdraVec3) norm() mrdraVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrdraVec3{0, 1, 0}
	}
	return mrdraVec3{v.x / l, v.y / l, v.z / l}
}

func mrdraOrthoBasis(n mrdraVec3) (mrdraVec3, mrdraVec3) {
	ref := mrdraV3(0, 1, 0)
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = mrdraV3(1, 0, 0)
	}
	u := ref.cross(n).norm()
	v := n.cross(u).norm()
	return u, v
}

type mrdraSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrdraSubmesh) addVert(p, n mrdraVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrdraSubmesh) addTri(i0, i1, i2 uint32) {
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mrdraSubmesh) addQuad(p0, p1, p2, p3 mrdraVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 1, 1)
	i3 := s.addVert(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mrdraSubmesh) mergeRotatedY(src *mrdraSubmesh, yawRad float64) {
	if len(src.positions) == 0 || len(src.indices) == 0 {
		return
	}
	c, sn := math.Cos(yawRad), math.Sin(yawRad)
	base := uint32(len(s.positions))
	for i := range src.positions {
		p := src.positions[i]
		n := src.normals[i]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		rp := mrdraV3(px*c+pz*sn, py, -px*sn+pz*c)
		rn := mrdraV3(nx*c+nz*sn, ny, -nx*sn+nz*c).norm()
		s.positions = append(s.positions, math3d.Vec3{X: float32(rp.x), Y: float32(rp.y), Z: float32(rp.z)})
		s.normals = append(s.normals, math3d.Vec3{X: float32(rn.x), Y: float32(rn.y), Z: float32(rn.z)})
		s.uvs = append(s.uvs, src.uvs[i])
	}
	for _, idx := range src.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func (s *mrdraSubmesh) addBox(center mrdraVec3, sx, sy, sz float64) {
	s.addBoxBasis(center, mrdraV3(1, 0, 0), mrdraV3(0, 1, 0), mrdraV3(0, 0, 1), sx, sy, sz)
}

func (s *mrdraSubmesh) addBoxRotY(center mrdraVec3, sx, sy, sz, angle float64) {
	c, sn := math.Cos(angle), math.Sin(angle)
	ax := mrdraV3(c, 0, -sn)
	ay := mrdraV3(0, 1, 0)
	az := mrdraV3(sn, 0, c)
	s.addBoxBasis(center, ax, ay, az, sx, sy, sz)
}

func (s *mrdraSubmesh) addBeam(p0, p1 mrdraVec3, w, h float64) {
	d := p1.sub(p0)
	length := d.len()
	if length < 1e-6 {
		return
	}
	dir := d.mul(1.0 / length)
	u, v := mrdraOrthoBasis(dir)
	mid := p0.add(p1).mul(0.5)
	s.addBoxBasis(mid, u, v, dir, w, h, length)
}

func (s *mrdraSubmesh) addBoxBasis(center, ax, ay, az mrdraVec3, sx, sy, sz float64) {
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	c000 := center.sub(hx).sub(hy).sub(hz)
	c100 := center.add(hx).sub(hy).sub(hz)
	c110 := center.add(hx).add(hy).sub(hz)
	c010 := center.sub(hx).add(hy).sub(hz)
	c001 := center.sub(hx).sub(hy).add(hz)
	c101 := center.add(hx).sub(hy).add(hz)
	c111 := center.add(hx).add(hy).add(hz)
	c011 := center.sub(hx).add(hy).add(hz)

	// +Z, -Z, +X, -X, +Y, -Y faces (outward CCW).
	s.addQuad(c001, c101, c111, c011)
	s.addQuad(c100, c000, c010, c110)
	s.addQuad(c101, c100, c110, c111)
	s.addQuad(c000, c001, c011, c010)
	s.addQuad(c011, c111, c110, c010)
	s.addQuad(c000, c100, c101, c001)
}

func (s *mrdraSubmesh) addCylinder(center, axis mrdraVec3, radius, length float64, segs int, capEnds bool) {
	half := axis.norm().mul(length * 0.5)
	s.addFrustum(center.sub(half), center.add(half), radius, radius, segs, capEnds)
}

func (s *mrdraSubmesh) addFrustum(p0, p1 mrdraVec3, r0, r1 float64, segs int, capEnds bool) {
	d := p1.sub(p0)
	length := d.len()
	if segs < 3 || length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	a := d.mul(1.0 / length)
	u, v := mrdraOrthoBasis(a)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		n := radial.add(a.mul(slope)).norm()
		s.addVert(p0.add(radial.mul(r0)), n, uf, 0)
		s.addVert(p1.add(radial.mul(r1)), n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i2 + 1
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}

	if !capEnds {
		return
	}
	if r1 > 1e-6 {
		topC := s.addVert(p1, a, 0.5, 0.5)
		topRing := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.mul(c * r1)).add(v.mul(sn * r1))
			s.addVert(pos, a, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			s.addTri(topC, topRing+uint32(i), topRing+uint32(i+1))
		}
	}
	if r0 > 1e-6 {
		negA := a.mul(-1)
		botC := s.addVert(p0, negA, 0.5, 0.5)
		botRing := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.mul(c * r0)).add(v.mul(sn * r0))
			s.addVert(pos, negA, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			s.addTri(botC, botRing+uint32(i+1), botRing+uint32(i))
		}
	}
}

func (s *mrdraSubmesh) addOctagonPrism(center mrdraVec3, rBot, rTop, height, yawOff float64) {
	halfH := height * 0.5
	botY := center.y - halfH
	topY := center.y + halfH
	const sides = 8
	botPts := make([]mrdraVec3, sides)
	topPts := make([]mrdraVec3, sides)
	for i := 0; i < sides; i++ {
		ang := yawOff + 2*math.Pi*float64(i)/float64(sides)
		c, sn := math.Cos(ang), math.Sin(ang)
		botPts[i] = mrdraV3(center.x+c*rBot, botY, center.z+sn*rBot)
		topPts[i] = mrdraV3(center.x+c*rTop, topY, center.z+sn*rTop)
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		// Outward CCW around Y-up: from +Y looking down, angle increases CW (x=cos, z=sin), so next->i is CCW outward.
		s.addQuad(botPts[next], botPts[i], topPts[i], topPts[next])
	}
	// Top cap (+Y).
	topC := s.addVert(mrdraV3(center.x, topY, center.z), mrdraV3(0, 1, 0), 0.5, 0.5)
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		a := s.addVert(topPts[i], mrdraV3(0, 1, 0), 0.5, 0.5)
		b := s.addVert(topPts[next], mrdraV3(0, 1, 0), 0.5, 0.5)
		s.addTri(topC, b, a)
	}
	// Bottom cap (-Y).
	botC := s.addVert(mrdraV3(center.x, botY, center.z), mrdraV3(0, -1, 0), 0.5, 0.5)
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		a := s.addVert(botPts[i], mrdraV3(0, -1, 0), 0.5, 0.5)
		b := s.addVert(botPts[next], mrdraV3(0, -1, 0), 0.5, 0.5)
		s.addTri(botC, a, b)
	}
}

func mrdraAddOrientedOctagon(s *mrdraSubmesh, center, right, up, normal mrdraVec3, rBack, rFront, thickness float64) {
	halfT := thickness * 0.5
	const sides = 8
	backPts := make([]mrdraVec3, sides)
	frontPts := make([]mrdraVec3, sides)
	for i := 0; i < sides; i++ {
		ang := math.Pi/8 + 2*math.Pi*float64(i)/float64(sides)
		c, sn := math.Cos(ang), math.Sin(ang)
		radial := right.mul(c).add(up.mul(sn))
		backPts[i] = center.sub(normal.mul(halfT)).add(radial.mul(rBack))
		frontPts[i] = center.add(normal.mul(halfT)).add(radial.mul(rFront))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		s.addQuad(backPts[i], backPts[next], frontPts[next], frontPts[i])
	}
	// Front face (+normal).
	fc := s.addVert(center.add(normal.mul(halfT)), normal, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		a := s.addVert(frontPts[i], normal, 0.5, 0.5)
		b := s.addVert(frontPts[next], normal, 0.5, 0.5)
		s.addTri(fc, a, b)
	}
	// Back face (-normal).
	negN := normal.mul(-1)
	bc := s.addVert(center.sub(normal.mul(halfT)), negN, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		a := s.addVert(backPts[i], negN, 0.5, 0.5)
		b := s.addVert(backPts[next], negN, 0.5, 0.5)
		s.addTri(bc, b, a)
	}
}

func mrdraAddParabolicDish(
	frontSub, backSub *mrdraSubmesh,
	apex, axis, right, up mrdraVec3,
	radius, depth, thickness float64,
	radSegs, ringSegs int,
) {
	if radSegs < 6 || ringSegs < 2 || radius <= 0 || depth <= 0 {
		return
	}
	stride := uint32(radSegs + 1)

	// Front concave parabolic reflector surface.
	frontBase := uint32(len(frontSub.positions))
	for r := 0; r <= ringSegs; r++ {
		vf := float64(r) / float64(ringSegs)
		rad := radius * vf
		zOff := depth * vf * vf
		// Paraboloid z = (depth/R^2)*r^2 => dz/dr = 2*depth*r/R^2.
		dzdr := 2.0 * depth * rad / (radius * radius)
		for s := 0; s <= radSegs; s++ {
			uf := float64(s) / float64(radSegs)
			ang := 2 * math.Pi * uf
			radial := right.mul(math.Cos(ang)).add(up.mul(math.Sin(ang)))
			pos := apex.add(radial.mul(rad)).add(axis.mul(zOff))
			// Inward (concave) normal points toward +axis and -radial.
			n := axis.sub(radial.mul(dzdr)).norm()
			frontSub.addVert(pos, n, uf, vf)
		}
	}
	for r := 0; r < ringSegs; r++ {
		row0 := frontBase + uint32(r)*stride
		row1 := row0 + stride
		for s := 0; s < radSegs; s++ {
			i0 := row0 + uint32(s)
			i1 := i0 + 1
			i2 := row1 + uint32(s)
			i3 := i2 + 1
			if r > 0 {
				frontSub.addTri(i0, i2, i1)
			}
			frontSub.addTri(i1, i2, i3)
		}
	}

	// Back convex structural shell offset by -thickness along axis.
	backBase := uint32(len(backSub.positions))
	for r := 0; r <= ringSegs; r++ {
		vf := float64(r) / float64(ringSegs)
		rad := radius * vf
		zOff := depth*vf*vf - thickness
		dzdr := 2.0 * depth * rad / (radius * radius)
		for s := 0; s <= radSegs; s++ {
			uf := float64(s) / float64(radSegs)
			ang := 2 * math.Pi * uf
			radial := right.mul(math.Cos(ang)).add(up.mul(math.Sin(ang)))
			pos := apex.add(radial.mul(rad)).add(axis.mul(zOff))
			n := radial.mul(dzdr).sub(axis).norm()
			backSub.addVert(pos, n, uf, vf)
		}
	}
	for r := 0; r < ringSegs; r++ {
		row0 := backBase + uint32(r)*stride
		row1 := row0 + stride
		for s := 0; s < radSegs; s++ {
			i0 := row0 + uint32(s)
			i1 := i0 + 1
			i2 := row1 + uint32(s)
			i3 := i2 + 1
			if r > 0 {
				backSub.addTri(i0, i1, i2)
			}
			backSub.addTri(i1, i3, i2)
		}
	}

	// Rim flange sealing front and back edges.
	for s := 0; s < radSegs; s++ {
		a0 := 2 * math.Pi * float64(s) / float64(radSegs)
		a1 := 2 * math.Pi * float64(s+1) / float64(radSegs)
		r0 := right.mul(math.Cos(a0)).add(up.mul(math.Sin(a0)))
		r1 := right.mul(math.Cos(a1)).add(up.mul(math.Sin(a1)))
		pf0 := apex.add(r0.mul(radius)).add(axis.mul(depth))
		pf1 := apex.add(r1.mul(radius)).add(axis.mul(depth))
		pb0 := pf0.sub(axis.mul(thickness))
		pb1 := pf1.sub(axis.mul(thickness))
		backSub.addQuad(pb0, pb1, pf1, pf0)
	}
}

func (s *mrdraSubmesh) addSphere(center mrdraVec3, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 || stacks < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(slices + 1)
	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := math.Pi * vf
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := 2 * math.Pi * uf
			ct, stn := math.Cos(theta), math.Sin(theta)
			pos := mrdraV3(
				center.x+rx*sp*ct,
				center.y+ry*cp,
				center.z+rz*sp*stn,
			)
			n := mrdraV3(sp*ct/rx, cp/ry, sp*stn/rz).norm()
			s.addVert(pos, n, uf, vf)
		}
	}
	for st := 0; st < stacks; st++ {
		row0 := baseIdx + uint32(st)*stride
		row1 := row0 + stride
		for sl := 0; sl < slices; sl++ {
			i0 := row0 + uint32(sl)
			i1 := i0 + 1
			i2 := row1 + uint32(sl)
			i3 := i2 + 1
			if st > 0 {
				s.addTri(i0, i1, i2)
			}
			if st < stacks-1 {
				s.addTri(i1, i3, i2)
			}
		}
	}
}

func mrdraGroundAndFit(subs []*mrdraSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-9 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-9 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-9 {
		sz = targetD / curD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sub.normals[i]
				nn := mrdraV3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz).norm()
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and Utilities
// -----------------------------------------------------------------------------

type mrdraRNG struct {
	state uint64
}

func mrdraNewRNG(seed int64) *mrdraRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrdraRNG{state: s}
}

func (r *mrdraRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrdraRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mrdraSRGB(r, g, b uint8) [3]float32 {
	return [3]float32{
		float32(mrdraSRGBToLinear(float64(r) / 255.0)),
		float32(mrdraSRGBToLinear(float64(g) / 255.0)),
		float32(mrdraSRGBToLinear(float64(b) / 255.0)),
	}
}

func mrdraSRGBToLinear(c float64) float64 {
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

func mrdraCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrdraCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrdraCleanZero(v[0]), mrdraCleanZero(v[1]), mrdraCleanZero(v[2])}
}

func mrdraIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrdraWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshradararray-*.tmp")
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
