package meshsh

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
	mshpcDefaultMaterial = "chrome"
	mshpcDefaultLength   = 1.05
	mshpcDefaultWidth    = 0.60
	mshpcDefaultHeight   = 1.02
	mshpcDefaultSeat     = true
	mshpcDefaultSeed     = int64(1)
)

type mshpcOptions struct {
	style    string
	material string
	length   float64
	width    float64
	height   float64
	seat     bool
	seed     int64
}

type mshpcResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Seat      bool       `json:"seat"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials int        `json:"materials"`
	Submeshes int        `json:"submeshes"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// mshpcPresets maps the -style values of gen mesh shoppingcart that build the chrome wire-mesh grocery cart, heavy-duty warehouse platform push cart and double-basket rolling trolley kiln gen mesh shopcart made, before it was merged into shoppingcart, to that builder's own style names.
var mshpcPresets = map[string]string{"grocery": "grocery", "platform": "flatbed", "double": "double"}

// mshpcOnly are the flags that only those presets read.
var mshpcOnly = []string{"material", "length", "width", "height", "seat"}

// mshpcFlags are those styles' own flags.
type mshpcFlags struct {
	material string
	length   float64
	width    float64
	height   float64
	seat     bool
}

func (f *mshpcFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", mshpcDefaultMaterial, "with -style grocery, platform or double, material `preset`: chrome, galvanized, painted, or weathered")
	fs.Float64Var(&f.length, "length", mshpcDefaultLength, "with -style grocery, platform or double, overall cart length in `metres` (> 0)")
	fs.Float64Var(&f.width, "width", mshpcDefaultWidth, "with -style grocery, platform or double, overall cart width in `metres` (> 0)")
	fs.Float64Var(&f.height, "height", mshpcDefaultHeight, "with -style grocery, platform or double, overall cart height in `metres` (> 0)")
	fs.BoolVar(&f.seat, "seat", mshpcDefaultSeat, "with -style grocery, platform or double, include fold-down child seat flap (grocery) or rear utility/purse tray (platform, double)")
}

// mshpcRun builds -style grocery, platform or double with that builder's own defaults for the flags left unset, including -seed 1; the output must end in .glb with them.
func mshpcRun(a *clikit.IO, set map[string]bool, preset string, seed int64, outPath string, asJSON bool, f mshpcFlags) error {
	for _, name := range []string{"scale", "items", "count", "color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, preset)
		}
	}
	if !set["seed"] {
		seed = mshpcDefaultSeed
	}
	if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
		return clikit.Usagef("-o must end in .glb, got %q", outPath)
	}

	style := mshpcPresets[preset]
	material := strings.ToLower(strings.TrimSpace(f.material))
	switch material {
	case "chrome", "galvanized", "painted", "weathered":
	default:
		return clikit.Usagef("-material must be chrome, galvanized, painted, or weathered, got %q", material)
	}
	length, width, height := f.length, f.width, f.height

	if !mshpcIsFinite(length) || length <= 0 {
		return clikit.Usagef("-length must be finite and > 0, got %v", length)
	}
	if !mshpcIsFinite(width) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0, got %v", width)
	}
	if !mshpcIsFinite(height) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0, got %v", height)
	}

	opts := mshpcOptions{
		style:    style,
		material: material,
		length:   length,
		width:    width,
		height:   height,
		seat:     f.seat,
		seed:     seed,
	}

	built, stats, err := mshpcBuild(opts)
	if err != nil {
		return err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return fmt.Errorf("gen mesh shoppingcart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("gen mesh shoppingcart: mkdir: %w", err)
	}
	if err := mshpcWriteFileAtomic(outPath, glbBytes); err != nil {
		return fmt.Errorf("gen mesh shoppingcart: write glb: %w", err)
	}

	doc := mshpcResult{
		Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshshoppingcart"},
		Output:    outPath,
		Style:     opts.style,
		Material:  opts.material,
		Length:    opts.length,
		Width:     opts.width,
		Height:    opts.height,
		Seat:      opts.seat,
		Seed:      opts.seed,
		Vertices:  stats.vertices,
		Triangles: stats.triangles,
		Materials: stats.materials,
		Submeshes: stats.submeshes,
		Bytes:     len(glbBytes),
		BoundsMin: stats.boundsMin,
		BoundsMax: stats.boundsMax,
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, %.2fx%.2fx%.2fm, seat=%t, mats=%d, verts=%d, tris=%d)\n",
			doc.Output, doc.Style, doc.Material, doc.Width, doc.Height, doc.Length, doc.Seat, doc.Materials, doc.Vertices, doc.Triangles)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

// ---------------------------------------------------------------------------
// Materials & Presets
// ---------------------------------------------------------------------------

type mshpcMatSpec struct {
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
}

type mshpcPalette struct {
	frame   mshpcMatSpec
	wire    mshpcMatSpec
	plastic mshpcMatSpec
	deck    mshpcMatSpec
	rubber  mshpcMatSpec
}

func mshpcMaterialPalette(preset string) mshpcPalette {
	switch preset {
	case "galvanized":
		// Satin zinc-galvanized steel with bright supermarket blue plastic trim.
		return mshpcPalette{
			frame:   mshpcMatSpec{color: mshpcHexLinear(0xb8c0c8), roughness: 0.34, metallic: 0.88},
			wire:    mshpcMatSpec{color: mshpcHexLinear(0xc4ccd4), roughness: 0.30, metallic: 0.90},
			plastic: mshpcMatSpec{color: mshpcHexLinear(0x185ec2), roughness: 0.36, metallic: 0.04},
			deck:    mshpcMatSpec{color: mshpcHexLinear(0x2c333b), roughness: 0.68, metallic: 0.12},
			rubber:  mshpcMatSpec{color: mshpcHexLinear(0x1c1e21), roughness: 0.88, metallic: 0.02},
		}
	case "painted":
		// Powder-coated industrial dark slate steel with safety-orange plastic accents.
		return mshpcPalette{
			frame:   mshpcMatSpec{color: mshpcHexLinear(0x2e3b46), roughness: 0.42, metallic: 0.38},
			wire:    mshpcMatSpec{color: mshpcHexLinear(0x3a4854), roughness: 0.40, metallic: 0.42},
			plastic: mshpcMatSpec{color: mshpcHexLinear(0xe86c16), roughness: 0.34, metallic: 0.04},
			deck:    mshpcMatSpec{color: mshpcHexLinear(0x23272b), roughness: 0.72, metallic: 0.08},
			rubber:  mshpcMatSpec{color: mshpcHexLinear(0x18191b), roughness: 0.90, metallic: 0.02},
		}
	case "weathered":
		// Scuffed oxidized steel with sun-faded retail red plastic and dusty rubber treads.
		return mshpcPalette{
			frame:   mshpcMatSpec{color: mshpcHexLinear(0x9a968e), roughness: 0.56, metallic: 0.72},
			wire:    mshpcMatSpec{color: mshpcHexLinear(0x8c877e), roughness: 0.58, metallic: 0.68},
			plastic: mshpcMatSpec{color: mshpcHexLinear(0xb64a42), roughness: 0.54, metallic: 0.02},
			deck:    mshpcMatSpec{color: mshpcHexLinear(0x3a3733), roughness: 0.80, metallic: 0.10},
			rubber:  mshpcMatSpec{color: mshpcHexLinear(0x2b2a29), roughness: 0.92, metallic: 0.02},
		}
	default: // chrome
		// Polished chrome tubular steel & wire mesh with classic supermarket red plastic.
		return mshpcPalette{
			frame:   mshpcMatSpec{color: mshpcHexLinear(0xd8dfe6), roughness: 0.14, metallic: 0.96},
			wire:    mshpcMatSpec{color: mshpcHexLinear(0xe2e8ee), roughness: 0.16, metallic: 0.95},
			plastic: mshpcMatSpec{color: mshpcHexLinear(0xd62424), roughness: 0.32, metallic: 0.04},
			deck:    mshpcMatSpec{color: mshpcHexLinear(0x26292e), roughness: 0.64, metallic: 0.14},
			rubber:  mshpcMatSpec{color: mshpcHexLinear(0x1a1b1d), roughness: 0.88, metallic: 0.02},
		}
	}
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type mshpcStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type mshpcVec3 struct {
	x, y, z float64
}

type mshpcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mshpcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mshpcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mshpcMats struct {
	frame   *mshpcSubmesh
	wire    *mshpcSubmesh
	plastic *mshpcSubmesh
	deck    *mshpcSubmesh
	rubber  *mshpcSubmesh
}

// ---------------------------------------------------------------------------
// Top-Level Build & Normalization
// ---------------------------------------------------------------------------

func mshpcBuild(opts mshpcOptions) (*scenemodel.Built, mshpcStats, error) {
	mats := &mshpcMats{
		frame:   &mshpcSubmesh{},
		wire:    &mshpcSubmesh{},
		plastic: &mshpcSubmesh{},
		deck:    &mshpcSubmesh{},
		rubber:  &mshpcSubmesh{},
	}
	rng := mshpcNewRNG(opts.seed)

	// Coordinate frame: +Z front nose, -Z rear push handle, +Y up, ground at Y=0.
	switch opts.style {
	case "flatbed":
		mshpcBuildFlatbed(rng, mats, opts.seat)
	case "double":
		mshpcBuildDouble(rng, mats, opts.seat)
	default:
		mshpcBuildGrocery(rng, mats, opts.seat)
	}

	// Ground cleanly at y=0, center X/Z, and scale to requested width/height/length
	// while transforming normals by inverse-transpose so all normals remain unit length.
	allSubs := []*mshpcSubmesh{
		mats.frame, mats.wire, mats.plastic, mats.deck, mats.rubber,
	}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range allSubs {
		for _, p := range s.positions {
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
		minX, minY, minZ = 0, 0, 0
		maxX, maxY, maxZ = 1, 1, 1
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curL := math.Max(maxZ-minZ, 1e-6)
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	sx := opts.width / curW
	sy := opts.height / curH
	sz := opts.length / curL

	for _, s := range allSubs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-12 {
				nx /= l
				ny /= l
				nz /= l
			} else {
				nx, ny, nz = 0, 1, 0
			}
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := mshpcMaterialPalette(opts.material)
	defs := []struct {
		name string
		sub  *mshpcSubmesh
		spec mshpcMatSpec
	}{
		{"shopcart_frame", mats.frame, pal.frame},
		{"shopcart_wire", mats.wire, pal.wire},
		{"shopcart_plastic", mats.plastic, pal.plastic},
		{"shopcart_deck", mats.deck, pal.deck},
		{"shopcart_rubber", mats.rubber, pal.rubber},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      d.name,
				BaseColor: math3d.Vec4{X: float32(d.spec.color[0]), Y: float32(d.spec.color[1]), Z: float32(d.spec.color[2]), W: 1.0},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "shopcart_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mshpcStats{}, fmt.Errorf("gen mesh shopcart: scene graph: %w", err)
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

	var stats mshpcStats
	stats.materials = len(parts)
	stats.submeshes = len(parts)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		stats.vertices += len(p.Mesh.Positions)
		stats.triangles += len(p.Mesh.Indices) / 3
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
	stats.boundsMin = mshpcCleanVec3(bMin)
	stats.boundsMax = mshpcCleanVec3(bMax)

	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Shared Caster Wheel & Push Handle Builders
// ---------------------------------------------------------------------------

// mshpcAddCaster adds a swivel caster assembly grounded at y=0 beneath mount (cx, mountY, cz).
func mshpcAddCaster(mats *mshpcMats, cx, mountY, cz, wheelR, wheelW, swivelAng float64) {
	// Top mounting plate and swivel kingpin collar.
	plateH := 0.010
	mshpcAddBox(mats.frame, cx, mountY-plateH*0.5, cz, 0.068, plateH, 0.068)
	collarH := 0.016
	mshpcAddCylinder(mats.frame,
		mshpcVec3{cx, mountY - plateH - collarH, cz},
		mshpcVec3{cx, mountY - plateH, cz},
		0.022, 0.024, 12, true)
	// Swivel dust ring.
	mshpcAddCylinder(mats.rubber,
		mshpcVec3{cx, mountY - plateH - collarH*0.55, cz},
		mshpcVec3{cx, mountY - plateH - collarH*0.25, cz},
		0.025, 0.025, 12, true)

	// Wheel axle center trails behind kingpin by caster trail offset.
	trail := wheelR * 0.42
	axleY := wheelR
	pivot := mshpcVec3{cx, 0, cz}
	localToWorld := func(lx, ly, lz float64) mshpcVec3 {
		v := mshpcRotY(mshpcVec3{lx, ly, lz}, swivelAng)
		return mshpcVec3{pivot.x + v.x, v.y, pivot.z + v.z}
	}

	// Twin fork arms from kingpin base down to axle ends.
	forkTopY := mountY - plateH - collarH
	forkHalfX := wheelW*0.5 + 0.008
	for _, side := range []float64{-1, 1} {
		topPt := localToWorld(side*0.018, forkTopY, 0.004)
		midPt := localToWorld(side*forkHalfX, forkTopY-(forkTopY-axleY)*0.38, -trail*0.45)
		botPt := localToWorld(side*forkHalfX, axleY, -trail)
		mshpcAddBeam(mats.frame, topPt, midPt, 0.0045, 0.012)
		mshpcAddBeam(mats.frame, midPt, botPt, 0.0045, 0.011)
	}
	// Fork crown bridge.
	mshpcAddBeam(mats.frame,
		localToWorld(-0.020, forkTopY, 0.004),
		localToWorld(0.020, forkTopY, 0.004),
		0.005, 0.014)

	// Horizontal axle bolt.
	axleL := localToWorld(-forkHalfX-0.006, axleY, -trail)
	axleR := localToWorld(forkHalfX+0.006, axleY, -trail)
	mshpcAddCylinder(mats.frame, axleL, axleR, 0.007, 0.007, 10, true)

	// Rubber tire tread cylinder + inner hub core.
	tireL := localToWorld(-wheelW*0.5, axleY, -trail)
	tireR := localToWorld(wheelW*0.5, axleY, -trail)
	mshpcAddCylinder(mats.rubber, tireL, tireR, wheelR, wheelR, 18, true)

	// Recessed hub cap / bearing core on both sides of the wheel.
	hubL := localToWorld(-wheelW*0.5-0.002, axleY, -trail)
	hubR := localToWorld(wheelW*0.5+0.002, axleY, -trail)
	mshpcAddCylinder(mats.deck, hubL, hubR, wheelR*0.56, wheelR*0.56, 14, true)
	mshpcAddCylinder(mats.frame,
		localToWorld(-wheelW*0.5-0.004, axleY, -trail),
		localToWorld(wheelW*0.5+0.004, axleY, -trail),
		wheelR*0.24, wheelR*0.24, 10, true)
}

// mshpcAddPushHandle adds a horizontal steel push handle wrapped in a colored plastic sleeve with end caps.
func mshpcAddPushHandle(mats *mshpcMats, halfW, y, z float64, withCoinLock bool) {
	// Inner steel core extending slightly into side brackets.
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-halfW, y, z},
		mshpcVec3{halfW, y, z},
		0.012, 0.012, 12, true)
	// Molded ergonomic plastic grip sleeve.
	gripHalf := halfW - 0.026
	mshpcAddCylinder(mats.plastic,
		mshpcVec3{-gripHalf, y, z},
		mshpcVec3{gripHalf, y, z},
		0.018, 0.018, 14, true)
	// Flared plastic end-cap collars where handle joins uprights.
	for _, side := range []float64{-1, 1} {
		mshpcAddBox(mats.plastic, side*(halfW-0.010), y, z, 0.026, 0.042, 0.042)
	}
	// Optional coin-deposit lock box mounted near right side of handle.
	if withCoinLock {
		mshpcAddBox(mats.plastic, halfW*0.56, y+0.020, z+0.016, 0.064, 0.044, 0.036)
		mshpcAddBox(mats.deck, halfW*0.56, y+0.020, z+0.036, 0.046, 0.028, 0.006)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Classic Chrome Wire-Mesh Grocery Shopping Cart
// ---------------------------------------------------------------------------

func mshpcBuildGrocery(rng *mshpcRNG, mats *mshpcMats, withSeat bool) {
	wheelR := 0.062
	wheelW := 0.030
	mountY := wheelR*2.0 + 0.036 // ~0.160m

	// Tapered tubular steel chassis: narrower at +Z front, wider at -Z rear.
	zRear := -0.46
	zFront := 0.48
	rearHalfX := 0.255
	frontHalfX := 0.195

	// 4 swivel casters with deterministic slight steering variation.
	frontSwivelL := rng.rangeF(-0.28, 0.28)
	frontSwivelR := frontSwivelL + rng.rangeF(-0.10, 0.10)
	rearSwivelL := rng.rangeF(-0.08, 0.08)
	rearSwivelR := rng.rangeF(-0.08, 0.08)

	mshpcAddCaster(mats, -rearHalfX, mountY, zRear+0.06, wheelR, wheelW, rearSwivelL)
	mshpcAddCaster(mats, rearHalfX, mountY, zRear+0.06, wheelR, wheelW, rearSwivelR)
	mshpcAddCaster(mats, -frontHalfX, mountY, zFront-0.08, wheelR, wheelW, frontSwivelL)
	mshpcAddCaster(mats, frontHalfX, mountY, zFront-0.08, wheelR, wheelW, frontSwivelR)

	// Bottom tubular steel side rails (tapered inward toward front nose).
	tubeR := 0.014
	chassisY := mountY + tubeR*0.6
	for _, side := range []float64{-1, 1} {
		pRear := mshpcVec3{side * rearHalfX, chassisY, zRear + 0.02}
		pFront := mshpcVec3{side * frontHalfX, chassisY, zFront - 0.04}
		mshpcAddCylinder(mats.frame, pRear, pFront, tubeR, tubeR, 12, true)
		// Front corner rubber/plastic chassis bumper guard.
		mshpcAddBox(mats.plastic, side*(frontHalfX+0.008), chassisY+0.004, zFront-0.022, 0.032, 0.034, 0.048)
		mshpcAddBox(mats.rubber, side*(frontHalfX+0.012), chassisY+0.004, zFront-0.002, 0.024, 0.024, 0.014)
	}
	// Front curved nose crossbar and rear structural crossbars.
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-frontHalfX, chassisY, zFront - 0.04},
		mshpcVec3{frontHalfX, chassisY, zFront - 0.04},
		tubeR, tubeR, 12, true)
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-rearHalfX, chassisY, zRear + 0.06},
		mshpcVec3{rearHalfX, chassisY, zRear + 0.06},
		tubeR*0.92, tubeR*0.92, 10, true)
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-0.228, chassisY, 0.02},
		mshpcVec3{0.228, chassisY, 0.02},
		tubeR*0.85, tubeR*0.85, 10, true)

	// Lower bottle tray rack (elevated slightly above base rails with upturned front stop).
	rackY := chassisY + 0.024
	rackZR := zRear + 0.12
	rackZF := zFront - 0.08
	rackWAt := func(t float64) float64 {
		return (rearHalfX - 0.030) + ((frontHalfX-0.022)-(rearHalfX-0.030))*t
	}
	wireR := 0.0038
	// Perimeter rack rods.
	for _, side := range []float64{-1, 1} {
		mshpcAddCylinder(mats.wire,
			mshpcVec3{side * rackWAt(0), rackY, rackZR},
			mshpcVec3{side * rackWAt(1), rackY, rackZF},
			wireR*1.3, wireR*1.3, 8, true)
	}
	// Longitudinal bottle rack wire rungs.
	for i := 0; i <= 6; i++ {
		u := -1.0 + 2.0*float64(i)/6.0
		mshpcAddCylinder(mats.wire,
			mshpcVec3{u * rackWAt(0), rackY, rackZR},
			mshpcVec3{u * rackWAt(1), rackY, rackZF},
			wireR, wireR, 6, true)
	}
	// Transverse rack support wires + upturned front bottle lip.
	for i := 0; i <= 5; i++ {
		t := float64(i) / 5.0
		z := rackZR + (rackZF-rackZR)*t
		hw := rackWAt(t)
		mshpcAddCylinder(mats.wire,
			mshpcVec3{-hw, rackY, z},
			mshpcVec3{hw, rackY, z},
			wireR, wireR, 6, true)
	}
	// Upturned front retaining lip on lower tray.
	mshpcAddCylinder(mats.wire,
		mshpcVec3{-rackWAt(1), rackY + 0.036, rackZF},
		mshpcVec3{rackWAt(1), rackY + 0.036, rackZF},
		wireR*1.2, wireR*1.2, 8, true)
	for _, u := range []float64{-1.0, -0.5, 0.0, 0.5, 1.0} {
		mshpcAddCylinder(mats.wire,
			mshpcVec3{u * rackWAt(1), rackY, rackZF},
			mshpcVec3{u * rackWAt(1), rackY + 0.036, rackZF},
			wireR, wireR, 6, true)
	}
	// Support pads under bottle tray (deck material).
	for _, zOff := range []float64{rackZR + 0.06, rackZF - 0.06} {
		mshpcAddBox(mats.deck, 0, chassisY+0.012, zOff, 0.34, 0.010, 0.026)
	}

	// Rear angled tubular upright columns rising from chassis to push handle.
	handleY := 0.99
	handleZ := zRear - 0.05
	handleHalfX := 0.275

	// Basket geometry parameters (classic trapezoidal nesting basket).
	bBotY := 0.50
	bTopY := 0.93
	bBotZRear := zRear + 0.07
	bBotZFront := zFront - 0.04
	bTopZRear := zRear + 0.02
	bTopZFront := zFront + 0.05
	bBotHalfXR := 0.225
	bBotHalfXF := 0.175
	bTopHalfXR := 0.275
	bTopHalfXF := 0.218

	for _, side := range []float64{-1, 1} {
		// Main rear upright tube: bottom rear -> basket corner -> handle.
		p0 := mshpcVec3{side * rearHalfX, chassisY, zRear + 0.05}
		p1 := mshpcVec3{side * bBotHalfXR, bBotY, bBotZRear}
		p2 := mshpcVec3{side * handleHalfX, handleY, handleZ}
		mshpcAddCylinder(mats.frame, p0, p1, tubeR, tubeR, 12, true)
		mshpcAddCylinder(mats.frame, p1, p2, tubeR*0.95, tubeR*0.95, 12, true)

		// Diagonal cantilever support strut from mid-chassis up to mid-basket floor.
		s0 := mshpcVec3{side * (rearHalfX - 0.012), chassisY, zRear + 0.22}
		s1 := mshpcVec3{side * (bBotHalfXR - 0.015), bBotY, 0.04}
		mshpcAddCylinder(mats.frame, s0, s1, tubeR*0.85, tubeR*0.85, 10, true)

		// Short horizontal rear arm connecting top basket rim to upright handle.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * bTopHalfXR, bTopY, bTopZRear},
			mshpcVec3{side * handleHalfX, handleY - 0.02, handleZ + 0.01},
			tubeR*0.82, tubeR*0.82, 10, true)
	}

	// Push handle with ergonomic plastic sleeve and coin-lock box.
	mshpcAddPushHandle(mats, handleHalfX, handleY, handleZ, true)

	// Helper to interpolate a point on the tapered basket shell.
	// u in [-1, 1] across width, v in [0, 1] bottom-to-top, w in [0, 1] rear-to-front.
	basketPt := func(u, v, w float64) mshpcVec3 {
		y := bBotY + (bTopY-bBotY)*v
		zR := bBotZRear + (bTopZRear-bBotZRear)*v
		zF := bBotZFront + (bTopZFront-bBotZFront)*v
		z := zR + (zF-zR)*w
		hwR := bBotHalfXR + (bTopHalfXR-bBotHalfXR)*v
		hwF := bBotHalfXF + (bTopHalfXF-bBotHalfXF)*v
		hw := hwR + (hwF-hwR)*w
		return mshpcVec3{u * hw, y, z}
	}

	// Heavy rim wires at bottom and top of basket.
	rimR := 0.0068
	for _, v := range []float64{0.0, 1.0} {
		// Left & right side rims.
		mshpcAddCylinder(mats.frame, basketPt(-1, v, 0), basketPt(-1, v, 1), rimR, rimR, 10, true)
		mshpcAddCylinder(mats.frame, basketPt(1, v, 0), basketPt(1, v, 1), rimR, rimR, 10, true)
		// Front rim.
		mshpcAddCylinder(mats.frame, basketPt(-1, v, 1), basketPt(1, v, 1), rimR, rimR, 10, true)
		// Rear bottom rim (top rear is open/hinged for nesting gate).
		if v == 0.0 {
			mshpcAddCylinder(mats.frame, basketPt(-1, v, 0), basketPt(1, v, 0), rimR, rimR, 10, true)
		}
	}
	// 4 vertical corner frame rods.
	for _, u := range []float64{-1, 1} {
		for _, w := range []float64{0, 1} {
			mshpcAddCylinder(mats.frame, basketPt(u, 0, w), basketPt(u, 1, w), rimR*0.92, rimR*0.92, 10, true)
		}
	}

	// Wire-grid basket ribs: horizontal bands on sides & front.
	horizRows := 6
	for r := 1; r < horizRows; r++ {
		v := float64(r) / float64(horizRows)
		mshpcAddCylinder(mats.wire, basketPt(-1, v, 0), basketPt(-1, v, 1), wireR, wireR, 6, true)
		mshpcAddCylinder(mats.wire, basketPt(1, v, 0), basketPt(1, v, 1), wireR, wireR, 6, true)
		mshpcAddCylinder(mats.wire, basketPt(-1, v, 1), basketPt(1, v, 1), wireR, wireR, 6, true)
	}

	// Vertical wire-grid ribs along left & right walls.
	sideCols := 11
	for c := 1; c < sideCols; c++ {
		w := float64(c) / float64(sideCols)
		mshpcAddCylinder(mats.wire, basketPt(-1, 0, w), basketPt(-1, 1, w), wireR, wireR, 6, true)
		mshpcAddCylinder(mats.wire, basketPt(1, 0, w), basketPt(1, 1, w), wireR, wireR, 6, true)
		// Bottom transverse ribs aligned with side verticals.
		mshpcAddCylinder(mats.wire, basketPt(-1, 0, w), basketPt(1, 0, w), wireR, wireR, 6, true)
	}

	// Vertical wire-grid ribs across front nose wall + longitudinal floor wires.
	frontCols := 7
	for c := 1; c < frontCols; c++ {
		u := -1.0 + 2.0*float64(c)/float64(frontCols)
		mshpcAddCylinder(mats.wire, basketPt(u, 0, 1), basketPt(u, 1, 1), wireR, wireR, 6, true)
		mshpcAddCylinder(mats.wire, basketPt(u, 0, 0), basketPt(u, 0, 1), wireR, wireR, 6, true)
	}

	// Molded colored plastic corner bumpers on front top corners & front brand emblem plate.
	for _, side := range []float64{-1, 1} {
		topCorner := basketPt(side, 1.0, 1.0)
		mshpcAddBox(mats.plastic, topCorner.x+side*0.008, topCorner.y-0.012, topCorner.z+0.008, 0.036, 0.054, 0.044)
	}
	// Front logo / bumper bar across upper front nose.
	frontMid := basketPt(0, 0.78, 1.0)
	mshpcAddBox(mats.plastic, frontMid.x, frontMid.y, frontMid.z+0.010, 0.22, 0.068, 0.014)

	// Rear swing-up nesting gate (-Z).
	gateTopL := basketPt(-0.96, 0.96, 0.02)
	gateTopR := basketPt(0.96, 0.96, 0.02)
	mshpcAddCylinder(mats.frame, gateTopL, gateTopR, rimR*0.85, rimR*0.85, 8, true)

	if withSeat {
		// Fold-down child seat assembly inside the rear of the basket.
		seatY := bBotY + (bTopY-bBotY)*0.40
		seatFrontW := 0.30
		seatBackW := 0.03

		// Hinged horizontal wire seat deck.
		mshpcAddCylinder(mats.frame, basketPt(-0.94, 0.40, seatFrontW), basketPt(0.94, 0.40, seatFrontW), rimR*0.8, rimR*0.8, 8, true)
		for i := 0; i <= 7; i++ {
			u := -0.90 + 1.80*float64(i)/7.0
			mshpcAddCylinder(mats.wire,
				basketPt(u, 0.40, seatBackW),
				basketPt(u, 0.40, seatFrontW),
				wireR, wireR, 6, true)
		}
		for _, w := range []float64{0.10, 0.18, 0.25} {
			mshpcAddCylinder(mats.wire,
				basketPt(-0.92, 0.40, w),
				basketPt(0.92, 0.40, w),
				wireR, wireR, 6, true)
		}

		// Fold-down angled backrest panel (wire + colored plastic top cap).
		mshpcAddCylinder(mats.frame, basketPt(-0.92, 0.90, seatFrontW+0.04), basketPt(0.92, 0.90, seatFrontW+0.04), rimR*0.75, rimR*0.75, 8, true)
		for i := 0; i <= 7; i++ {
			u := -0.88 + 1.76*float64(i)/7.0
			mshpcAddCylinder(mats.wire,
				basketPt(u, 0.40, seatFrontW),
				basketPt(u, 0.90, seatFrontW+0.04),
				wireR, wireR, 6, true)
		}
		// Colored plastic child seat fold-down flap & safety warning panel.
		flapTop := basketPt(0, 0.86, seatFrontW+0.036)
		mshpcAddBox(mats.plastic, 0, flapTop.y-0.03, flapTop.z, 0.42, 0.075, 0.016)
		// Seat floor plastic comfort flap.
		seatMid := basketPt(0, 0.40, 0.17)
		mshpcAddBox(mats.plastic, 0, seatY+0.008, seatMid.z, 0.42, 0.014, 0.18)

		// Rear plastic leg-hole guard panel (with two real leg openings between 3 vertical pillars).
		rearZ := basketPt(0, 0.65, 0.02).z
		// Top rail and bottom rail of leg-hole panel.
		mshpcAddBox(mats.plastic, 0, bTopY-0.055, rearZ, 0.48, 0.068, 0.018)
		mshpcAddBox(mats.plastic, 0, seatY+0.018, rearZ+0.01, 0.46, 0.040, 0.016)
		// Left, center, and right leg-hole divider pillars.
		for _, px := range []float64{-0.21, 0.0, 0.21} {
			mshpcAddBox(mats.plastic, px, (seatY+bTopY)*0.5, rearZ+0.005, 0.056, (bTopY-seatY)*0.68, 0.016)
		}
		// Child safety belt strap & buckle trim (deck material).
		mshpcAddBox(mats.deck, 0, seatY+0.095, seatMid.z+0.04, 0.34, 0.020, 0.010)
		mshpcAddBox(mats.deck, 0, seatY+0.095, seatMid.z+0.048, 0.042, 0.032, 0.014)
	} else {
		// Clean rear wire nesting gate without child seat.
		for r := 1; r <= 4; r++ {
			v := float64(r) / 5.0
			mshpcAddCylinder(mats.wire, basketPt(-0.94, v, 0.02), basketPt(0.94, v, 0.02), wireR, wireR, 6, true)
		}
		for c := 1; c <= 6; c++ {
			u := -1.0 + 2.0*float64(c)/7.0
			mshpcAddCylinder(mats.wire, basketPt(u, 0.04, 0.02), basketPt(u, 0.96, 0.02), wireR, wireR, 6, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Heavy-Duty Warehouse Flatbed Platform Push Cart
// ---------------------------------------------------------------------------

func mshpcBuildFlatbed(rng *mshpcRNG, mats *mshpcMats, withTray bool) {
	wheelR := 0.075
	wheelW := 0.040
	mountY := wheelR*2.0 + 0.038 // ~0.188m

	halfW := 0.295
	zRear := -0.50
	zFront := 0.52

	// 4 heavy-duty casters: front 2 swivel, rear 2 fixed (with tiny seed jitter).
	frontSwivelL := rng.rangeF(-0.34, 0.34)
	frontSwivelR := frontSwivelL + rng.rangeF(-0.12, 0.12)
	rearJitterL := rng.rangeF(-0.02, 0.02)
	rearJitterR := rng.rangeF(-0.02, 0.02)

	casterX := halfW - 0.062
	mshpcAddCaster(mats, -casterX, mountY, zRear+0.11, wheelR, wheelW, rearJitterL)
	mshpcAddCaster(mats, casterX, mountY, zRear+0.11, wheelR, wheelW, rearJitterR)
	mshpcAddCaster(mats, -casterX, mountY, zFront-0.11, wheelR, wheelW, frontSwivelL)
	mshpcAddCaster(mats, casterX, mountY, zFront-0.11, wheelR, wheelW, frontSwivelR)

	// Under-deck tubular steel chassis perimeter & cross-channel joists.
	tubeR := 0.017
	frameY := mountY + tubeR*0.7
	for _, side := range []float64{-1, 1} {
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * (halfW - 0.025), frameY, zRear + 0.03},
			mshpcVec3{side * (halfW - 0.025), frameY, zFront - 0.03},
			tubeR, tubeR, 12, true)
	}
	for i := 0; i <= 4; i++ {
		z := (zRear + 0.05) + ((zFront-0.05)-(zRear+0.05))*float64(i)/4.0
		mshpcAddCylinder(mats.frame,
			mshpcVec3{-(halfW - 0.025), frameY, z},
			mshpcVec3{halfW - 0.025, frameY, z},
			tubeR*0.85, tubeR*0.85, 10, true)
	}

	// Main heavy-duty ribbed platform deck.
	deckY0 := frameY + tubeR*0.7
	deckH := 0.044
	deckCY := deckY0 + deckH*0.5
	deckLen := zFront - zRear
	deckCZ := 0.5 * (zFront + zRear)
	mshpcAddBox(mats.deck, 0, deckCY, deckCZ, halfW*2.0-0.02, deckH, deckLen-0.02)

	// Longitudinal raised anti-slip traction ribs on top of the flatbed deck.
	ribTopY := deckY0 + deckH + 0.005
	for i := -4; i <= 4; i++ {
		rx := float64(i) * (halfW * 0.19)
		mshpcAddBox(mats.deck, rx, ribTopY, deckCZ, 0.016, 0.010, deckLen-0.08)
	}

	// Wrap-around dark rubber bumper molding around deck edges.
	bumperH := 0.032
	bumperT := 0.018
	mshpcAddBox(mats.rubber, 0, deckCY, zFront+bumperT*0.35, halfW*2.0-0.08, bumperH, bumperT)
	mshpcAddBox(mats.rubber, 0, deckCY, zRear-bumperT*0.35, halfW*2.0-0.08, bumperH, bumperT)
	for _, side := range []float64{-1, 1} {
		mshpcAddBox(mats.rubber, side*(halfW+bumperT*0.25), deckCY, deckCZ, bumperT, bumperH, deckLen-0.10)
	}

	// 4 reinforced colored plastic corner bumper blocks.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{zRear + 0.025, zFront - 0.025} {
			mshpcAddBox(mats.plastic, sx*(halfW-0.005), deckCY+0.002, sz, 0.064, deckH+0.012, 0.068)
		}
	}

	// Tall rear tubular steel push-handle frame with gusset braces.
	handleY := 1.00
	handleZ := zRear + 0.02
	handleHalfX := halfW - 0.035
	for _, side := range []float64{-1, 1} {
		// Vertical upright post.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * handleHalfX, deckY0 + deckH*0.5, handleZ + 0.03},
			mshpcVec3{side * handleHalfX, handleY, handleZ},
			tubeR, tubeR, 12, true)
		// Forward angled gusset brace from deck to mid-upright.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * handleHalfX, deckY0 + deckH, handleZ + 0.22},
			mshpcVec3{side * handleHalfX, deckY0 + deckH + 0.34, handleZ + 0.015},
			tubeR*0.78, tubeR*0.78, 10, true)
	}

	// Rear cargo-guard wire mesh screen between the uprights so boxes don't fall off.
	wireR := 0.0046
	screenBotY := deckY0 + deckH + 0.08
	screenTopY := handleY - 0.14
	for r := 0; r <= 4; r++ {
		y := screenBotY + (screenTopY-screenBotY)*float64(r)/4.0
		z := handleZ + 0.03*(1.0-(y-deckY0)/(handleY-deckY0))
		mshpcAddCylinder(mats.wire,
			mshpcVec3{-handleHalfX, y, z},
			mshpcVec3{handleHalfX, y, z},
			wireR*1.15, wireR*1.15, 8, true)
	}
	for c := 1; c <= 5; c++ {
		u := -1.0 + 2.0*float64(c)/6.0
		x := u * handleHalfX
		mshpcAddCylinder(mats.wire,
			mshpcVec3{x, screenBotY, handleZ + 0.024},
			mshpcVec3{x, screenTopY, handleZ + 0.006},
			wireR, wireR, 6, true)
	}

	// Ergonomic colored plastic push handle bar across top of rear uprights.
	mshpcAddPushHandle(mats, handleHalfX+0.015, handleY, handleZ, false)

	// Optional fold-down small-parts / clipboard utility tray on push-handle frame.
	if withTray {
		trayY := handleY - 0.24
		trayZ0 := handleZ + 0.02
		trayZ1 := handleZ + 0.19
		trayHW := handleHalfX - 0.04
		trayH := 0.10
		// Wire tray rim and floor rungs.
		for _, y := range []float64{trayY, trayY + trayH} {
			mshpcAddCylinder(mats.wire, mshpcVec3{-trayHW, y, trayZ0}, mshpcVec3{-trayHW, y, trayZ1}, wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, mshpcVec3{trayHW, y, trayZ0}, mshpcVec3{trayHW, y, trayZ1}, wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, mshpcVec3{-trayHW, y, trayZ1}, mshpcVec3{trayHW, y, trayZ1}, wireR, wireR, 6, true)
		}
		for i := 0; i <= 5; i++ {
			u := -1.0 + 2.0*float64(i)/5.0
			x := u * trayHW
			mshpcAddCylinder(mats.wire, mshpcVec3{x, trayY, trayZ0}, mshpcVec3{x, trayY, trayZ1}, wireR*0.9, wireR*0.9, 6, true)
			mshpcAddCylinder(mats.wire, mshpcVec3{x, trayY, trayZ1}, mshpcVec3{x, trayY + trayH, trayZ1}, wireR*0.9, wireR*0.9, 6, true)
		}
		// Colored plastic front lip on the utility tray.
		mshpcAddBox(mats.plastic, 0, trayY+trayH, trayZ1+0.006, trayHW*1.92, 0.024, 0.016)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Compact Supermarket Double-Basket Rolling Trolley
// ---------------------------------------------------------------------------

func mshpcBuildDouble(rng *mshpcRNG, mats *mshpcMats, withTray bool) {
	wheelR := 0.056
	wheelW := 0.028
	mountY := wheelR*2.0 + 0.032 // ~0.144m

	zRear := -0.39
	zFront := 0.39
	rearHalfX := 0.245
	frontHalfX := 0.205

	// 4 swivel casters.
	sw0 := rng.rangeF(-0.30, 0.30)
	sw1 := sw0 + rng.rangeF(-0.12, 0.12)
	sw2 := rng.rangeF(-0.14, 0.14)
	sw3 := rng.rangeF(-0.14, 0.14)

	mshpcAddCaster(mats, -rearHalfX, mountY, zRear+0.06, wheelR, wheelW, sw2)
	mshpcAddCaster(mats, rearHalfX, mountY, zRear+0.06, wheelR, wheelW, sw3)
	mshpcAddCaster(mats, -frontHalfX, mountY, zFront-0.06, wheelR, wheelW, sw0)
	mshpcAddCaster(mats, frontHalfX, mountY, zFront-0.06, wheelR, wheelW, sw1)

	// Compact tapered tubular base chassis + lower bottle rail.
	tubeR := 0.013
	chassisY := mountY + tubeR*0.6
	for _, side := range []float64{-1, 1} {
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * rearHalfX, chassisY, zRear + 0.03},
			mshpcVec3{side * frontHalfX, chassisY, zFront - 0.03},
			tubeR, tubeR, 12, true)
		// Front chassis bumper guard.
		mshpcAddBox(mats.plastic, side*(frontHalfX+0.006), chassisY+0.004, zFront-0.015, 0.030, 0.032, 0.042)
	}
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-frontHalfX, chassisY, zFront - 0.03},
		mshpcVec3{frontHalfX, chassisY, zFront - 0.03},
		tubeR, tubeR, 12, true)
	mshpcAddCylinder(mats.frame,
		mshpcVec3{-rearHalfX, chassisY, zRear + 0.06},
		mshpcVec3{rearHalfX, chassisY, zRear + 0.06},
		tubeR*0.9, tubeR*0.9, 10, true)

	// Lower bottle tray wire rungs.
	wireR := 0.0036
	for i := 0; i <= 5; i++ {
		u := -1.0 + 2.0*float64(i)/5.0
		mshpcAddCylinder(mats.wire,
			mshpcVec3{u * (rearHalfX - 0.03), chassisY + 0.014, zRear + 0.08},
			mshpcVec3{u * (frontHalfX - 0.03), chassisY + 0.014, zFront - 0.06},
			wireR, wireR, 6, true)
	}

	// Twin upright frame arches supporting lower and upper baskets.
	handleY := 0.98
	handleZ := zRear - 0.04
	handleHalfX := 0.255
	for _, side := range []float64{-1, 1} {
		// Rear upright to push handle.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * rearHalfX, chassisY, zRear + 0.05},
			mshpcVec3{side * handleHalfX, handleY, handleZ},
			tubeR, tubeR, 12, true)
		// Forward diagonal arch cradle supporting both baskets.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * frontHalfX, chassisY, zFront - 0.10},
			mshpcVec3{side * 0.235, 0.66, zFront - 0.14},
			tubeR*0.9, tubeR*0.9, 10, true)
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * 0.235, 0.66, zFront - 0.14},
			mshpcVec3{side * handleHalfX, 0.72, handleZ + 0.05},
			tubeR*0.88, tubeR*0.88, 10, true)
		// Lower basket side rail cradle.
		mshpcAddCylinder(mats.frame,
			mshpcVec3{side * 0.238, 0.30, zRear + 0.04},
			mshpcVec3{side * 0.215, 0.30, zFront - 0.08},
			tubeR*0.85, tubeR*0.85, 10, true)
	}

	// Push handle bar.
	mshpcAddPushHandle(mats, handleHalfX, handleY, handleZ, true)

	// Helper to build a wire-mesh tier basket with bottom liner pad and corner bumpers.
	addTierBasket := func(botY, topY, zR, zF, botHW, topHW float64) {
		pt := func(u, v, w float64) mshpcVec3 {
			y := botY + (topY-botY)*v
			z := (zR + 0.02*(1-v)) + ((zF-0.02*(1-v))-(zR+0.02*(1-v)))*w
			hw := (botHW + (topHW-botHW)*v) * (1.0 - 0.08*w)
			return mshpcVec3{u * hw, y, z}
		}
		rimR := 0.006
		for _, v := range []float64{0.0, 1.0} {
			mshpcAddCylinder(mats.frame, pt(-1, v, 0), pt(-1, v, 1), rimR, rimR, 8, true)
			mshpcAddCylinder(mats.frame, pt(1, v, 0), pt(1, v, 1), rimR, rimR, 8, true)
			mshpcAddCylinder(mats.frame, pt(-1, v, 1), pt(1, v, 1), rimR, rimR, 8, true)
			mshpcAddCylinder(mats.frame, pt(-1, v, 0), pt(1, v, 0), rimR, rimR, 8, true)
		}
		for _, u := range []float64{-1, 1} {
			for _, w := range []float64{0, 1} {
				mshpcAddCylinder(mats.frame, pt(u, 0, w), pt(u, 1, w), rimR*0.9, rimR*0.9, 8, true)
			}
		}
		// Horizontal wire ribs on all 4 walls.
		for r := 1; r <= 3; r++ {
			v := float64(r) / 4.0
			mshpcAddCylinder(mats.wire, pt(-1, v, 0), pt(-1, v, 1), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(1, v, 0), pt(1, v, 1), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(-1, v, 1), pt(1, v, 1), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(-1, v, 0), pt(1, v, 0), wireR, wireR, 6, true)
		}
		// Vertical side ribs & bottom transverse wires.
		for c := 1; c <= 7; c++ {
			w := float64(c) / 8.0
			mshpcAddCylinder(mats.wire, pt(-1, 0, w), pt(-1, 1, w), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(1, 0, w), pt(1, 1, w), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(-1, 0, w), pt(1, 0, w), wireR, wireR, 6, true)
		}
		// Front & rear verticals + longitudinal floor wires.
		for c := 1; c <= 5; c++ {
			u := -1.0 + 2.0*float64(c)/6.0
			mshpcAddCylinder(mats.wire, pt(u, 0, 1), pt(u, 1, 1), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(u, 0, 0), pt(u, 1, 0), wireR, wireR, 6, true)
			mshpcAddCylinder(mats.wire, pt(u, 0, 0), pt(u, 0, 1), wireR, wireR, 6, true)
		}
		// Dark polymer bottom liner pad inside basket.
		mshpcAddBox(mats.deck, 0, botY+0.008, 0.5*(zR+zF), botHW*1.76, 0.010, (zF-zR)*0.84)
		// Colored plastic front corner bumpers on top rim.
		for _, side := range []float64{-1, 1} {
			cPt := pt(side, 1.0, 1.0)
			mshpcAddBox(mats.plastic, cPt.x+side*0.006, cPt.y-0.010, cPt.z+0.006, 0.032, 0.044, 0.038)
		}
	}

	// Lower basket (mid-height) and Upper basket (ergonomic waist height).
	addTierBasket(0.31, 0.56, zRear+0.06, zFront-0.05, 0.215, 0.245)
	addTierBasket(0.68, 0.93, zRear+0.01, zFront+0.02, 0.225, 0.260)

	// Optional fold-down rear purse / small-item tray inside upper basket.
	if withTray {
		trayY := 0.80
		trayZR := zRear + 0.04
		trayZF := zRear + 0.22
		trayHW := 0.215
		for i := 0; i <= 6; i++ {
			u := -1.0 + 2.0*float64(i)/6.0
			mshpcAddCylinder(mats.wire,
				mshpcVec3{u * trayHW, trayY, trayZR},
				mshpcVec3{u * trayHW, trayY, trayZF},
				wireR, wireR, 6, true)
		}
		mshpcAddBox(mats.plastic, 0, trayY+0.008, 0.5*(trayZR+trayZF), trayHW*1.85, 0.014, 0.14)
		mshpcAddBox(mats.plastic, 0, 0.88, trayZF, trayHW*1.85, 0.062, 0.014)
	}
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

func mshpcAddBox(m *mshpcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	p := [8]mshpcVec3{
		{cx - hx, cy - hy, cz + hz}, // 0
		{cx + hx, cy - hy, cz + hz}, // 1
		{cx + hx, cy + hy, cz + hz}, // 2
		{cx - hx, cy + hy, cz + hz}, // 3
		{cx - hx, cy - hy, cz - hz}, // 4
		{cx + hx, cy - hy, cz - hz}, // 5
		{cx + hx, cy + hy, cz - hz}, // 6
		{cx - hx, cy + hy, cz - hz}, // 7
	}
	mshpcAddQuad(m, p[0], p[1], p[2], p[3]) // +Z
	mshpcAddQuad(m, p[5], p[4], p[7], p[6]) // -Z
	mshpcAddQuad(m, p[1], p[5], p[6], p[2]) // +X
	mshpcAddQuad(m, p[4], p[0], p[3], p[7]) // -X
	mshpcAddQuad(m, p[3], p[2], p[6], p[7]) // +Y
	mshpcAddQuad(m, p[4], p[5], p[1], p[0]) // -Y
}

func mshpcAddBeam(m *mshpcSubmesh, p0, p1 mshpcVec3, halfW, halfH float64) {
	axis := mshpcSub3(p1, p0)
	length := mshpcLen3(axis)
	if length <= 1e-7 || halfW <= 1e-7 || halfH <= 1e-7 {
		return
	}
	dir := mshpcScale3(axis, 1.0/length)
	sideRef := mshpcVec3{1, 0, 0}
	if math.Abs(mshpcDot3(dir, sideRef)) > 0.92 {
		sideRef = mshpcVec3{0, 0, 1}
	}
	vAxis := mshpcNorm3(mshpcCross3(dir, sideRef))
	uAxis := mshpcNorm3(mshpcCross3(vAxis, dir))

	u := mshpcScale3(uAxis, halfW)
	v := mshpcScale3(vAxis, halfH)

	b := [4]mshpcVec3{
		mshpcSub3(mshpcSub3(p0, u), v),
		mshpcSub3(mshpcAdd3(p0, u), v),
		mshpcAdd3(mshpcAdd3(p0, u), v),
		mshpcAdd3(mshpcSub3(p0, u), v),
	}
	t := [4]mshpcVec3{
		mshpcSub3(mshpcSub3(p1, u), v),
		mshpcSub3(mshpcAdd3(p1, u), v),
		mshpcAdd3(mshpcAdd3(p1, u), v),
		mshpcAdd3(mshpcSub3(p1, u), v),
	}

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mshpcAddQuad(m, b[i], b[ni], t[ni], t[i])
	}
	mshpcAddQuad(m, t[0], t[1], t[2], t[3])
	mshpcAddQuad(m, b[3], b[2], b[1], b[0])
}

func mshpcAddQuad(m *mshpcSubmesh, p0, p1, p2, p3 mshpcVec3) {
	e1 := mshpcSub3(p1, p0)
	e2 := mshpcSub3(p3, p0)
	n := mshpcNorm3(mshpcCross3(e1, e2))
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mshpcAddCylinder(m *mshpcSubmesh, p0, p1 mshpcVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mshpcSub3(p1, p0)
	length := mshpcLen3(axis)
	if length <= 1e-7 {
		return
	}
	dir := mshpcScale3(axis, 1.0/length)
	up := mshpcVec3{0, 1, 0}
	if math.Abs(mshpcDot3(dir, up)) > 0.92 {
		up = mshpcVec3{1, 0, 0}
	}
	uAxis := mshpcNorm3(mshpcCross3(up, dir))
	vAxis := mshpcCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mshpcAdd3(mshpcScale3(uAxis, ca), mshpcScale3(vAxis, sa))
		n := mshpcNorm3(mshpcAdd3(rad, mshpcScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := mshpcAdd3(p0, mshpcScale3(rad, r0))
		q1 := mshpcAdd3(p1, mshpcScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capEnds {
		addCap := func(center, normal mshpcVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := mshpcAdd3(mshpcScale3(uAxis, ca), mshpcScale3(vAxis, sa))
				q := mshpcAdd3(center, mshpcScale3(rad, r))
				pts[j] = m.addVertex(q.x, q.y, q.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				if flip {
					m.addTri(ci, pts[jn], pts[j])
				} else {
					m.addTri(ci, pts[j], pts[jn])
				}
			}
		}
		addCap(p0, mshpcScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

// ---------------------------------------------------------------------------
// Vector Math, Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

func mshpcAdd3(a, b mshpcVec3) mshpcVec3 { return mshpcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mshpcSub3(a, b mshpcVec3) mshpcVec3 { return mshpcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mshpcScale3(a mshpcVec3, s float64) mshpcVec3 {
	return mshpcVec3{a.x * s, a.y * s, a.z * s}
}
func mshpcDot3(a, b mshpcVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mshpcCross3(a, b mshpcVec3) mshpcVec3 {
	return mshpcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mshpcLen3(a mshpcVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mshpcNorm3(a mshpcVec3) mshpcVec3 {
	l := mshpcLen3(a)
	if l <= 1e-12 {
		return mshpcVec3{0, 1, 0}
	}
	return mshpcScale3(a, 1.0/l)
}
func mshpcRotY(v mshpcVec3, ang float64) mshpcVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mshpcVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

type mshpcRNG struct{ state uint64 }

func mshpcNewRNG(seed int64) *mshpcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mshpcRNG{state: s}
}

func (r *mshpcRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mshpcRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mshpcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mshpcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshpcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mshpcHexLinear(hex uint32) [3]float64 {
	r := mshpcSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := mshpcSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := mshpcSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func mshpcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mshpcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshopcart-*.tmp")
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
