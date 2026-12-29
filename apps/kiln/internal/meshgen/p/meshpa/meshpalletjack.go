package meshpa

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
	mpljkDefaultStyle    = "manual"
	mpljkDefaultMaterial = "default"
	mpljkDefaultLift     = 0.15
	mpljkDefaultLit      = true
	mpljkDefaultSeed     = int64(1)
)

var MeshpalletjackCommand = &clikit.Command{
	Name:    "meshpalletjack",
	Summary: "Generate procedural warehouse hydraulic pallet jack, electric ride-on walkie pallet truck, and high-lift scissor pallet truck GLBs (manual, electric, scissor)",
	Define:  mpljkDefine,
}

type mpljkOptions struct {
	style    string
	material string
	length   float64
	width    float64
	height   float64
	lift     float64
	lit      bool
	seed     int64
}

type mpljkResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Lift        float64    `json:"lift"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	Submeshes   int        `json:"submeshes"`
	Bytes       int        `json:"bytes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

func mpljkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		length   float64
		width    float64
		height   float64
		lift     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", mpljkDefaultStyle, "pallet jack `style`: manual, electric, or scissor")
	fs.StringVar(&material, "material", mpljkDefaultMaterial, "paint material `preset`: default, yellow, orange, blue, red, or galvanized")
	fs.Float64Var(&length, "length", 0, "overall length in `metres` (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall width in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall height in `metres` (0 uses style default)")
	fs.Float64Var(&lift, "lift", mpljkDefaultLift, "fork lift height `factor` in [0, 1]")
	fs.BoolVar(&lit, "lit", mpljkDefaultLit, "enable emissive glow on battery charge gauge and status LED for electric style")
	fs.Int64Var(&seed, "seed", mpljkDefaultSeed, "deterministic PRNG `seed` for tiller tilt, steering angle, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh palletjack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh palletjack needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "manual", "electric", "scissor":
		default:
			return clikit.Usagef("-style must be manual, electric, or scissor, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "", "default", "yellow", "orange", "blue", "red", "galvanized":
			if material == "" {
				material = "default"
			}
		default:
			return clikit.Usagef("-material must be default, yellow, orange, blue, red, or galvanized, got %q", material)
		}

		if !mpljkIsFinite(length) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if !mpljkIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mpljkIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mpljkIsFinite(lift) || lift < 0 || lift > 1 {
			return clikit.Usagef("-lift must be finite and in [0, 1], got %v", lift)
		}

		defL, defW, defH := mpljkStyleDefaults(style)
		if length == 0 {
			length = defL
		}
		if width == 0 {
			width = defW
		}
		if height == 0 {
			height = defH
		}

		resolvedMat := mpljkResolveMaterial(style, material)
		opts := mpljkOptions{
			style:    style,
			material: resolvedMat,
			length:   length,
			width:    width,
			height:   height,
			lift:     lift,
			lit:      lit,
			seed:     seed,
		}

		built, stats, err := mpljkBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh palletjack: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh palletjack: mkdir: %w", err)
		}
		if err := mpljkWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh palletjack: write glb: %w", err)
		}

		hasEmissive := opts.style == "electric" && opts.lit
		doc := mpljkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpalletjack"},
			Output:      outPath,
			Style:       opts.style,
			Material:    opts.material,
			Length:      opts.length,
			Width:       opts.width,
			Height:      opts.height,
			Lift:        opts.lift,
			Lit:         opts.lit,
			HasEmissive: hasEmissive,
			Seed:        opts.seed,
			Vertices:    stats.vertices,
			Triangles:   stats.triangles,
			Materials:   stats.materials,
			Submeshes:   stats.submeshes,
			Bytes:       len(glbBytes),
			BoundsMin:   stats.boundsMin,
			BoundsMax:   stats.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, %.2fx%.2fx%.2fm, lift=%.2f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Material, doc.Width, doc.Length, doc.Height, doc.Lift, doc.Lit, doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpljkStyleDefaults(style string) (length, width, height float64) {
	switch style {
	case "electric":
		return 2.05, 0.78, 1.32
	case "scissor":
		return 1.62, 0.68, 1.26
	default: // manual
		return 1.55, 0.68, 1.22
	}
}

func mpljkResolveMaterial(style, material string) string {
	if material != "" && material != "default" {
		return material
	}
	switch style {
	case "electric":
		return "blue"
	case "scissor":
		return "orange"
	default: // manual
		return "yellow"
	}
}

// ---------------------------------------------------------------------------
// Materials & Palette Presets
// ---------------------------------------------------------------------------

type mpljkMatSpec struct {
	color     [3]float64 // linear RGB
	emissive  [3]float64 // linear RGB emissive
	roughness float32
	metallic  float32
}

type mpljkPalette struct {
	paint  mpljkMatSpec
	steel  mpljkMatSpec
	chrome mpljkMatSpec
	poly   mpljkMatSpec
	rubber mpljkMatSpec
	panel  mpljkMatSpec
	led    mpljkMatSpec
}

func mpljkBuildPalette(style, material string, lit bool) mpljkPalette {
	var paint mpljkMatSpec
	polyColor := mpljkHexLinear(0xd84315) // safety polyurethane red-orange

	switch material {
	case "orange":
		paint = mpljkMatSpec{color: mpljkHexLinear(0xe85d1a), roughness: 0.38, metallic: 0.20}
		polyColor = mpljkHexLinear(0xd49b24) // amber polyurethane contrast
	case "blue":
		paint = mpljkMatSpec{color: mpljkHexLinear(0x1e5aa8), roughness: 0.34, metallic: 0.24}
		polyColor = mpljkHexLinear(0xe05a1e)
	case "red":
		paint = mpljkMatSpec{color: mpljkHexLinear(0xc92a2a), roughness: 0.36, metallic: 0.20}
		polyColor = mpljkHexLinear(0xd99b26)
	case "galvanized":
		paint = mpljkMatSpec{color: mpljkHexLinear(0xb4bcc4), roughness: 0.42, metallic: 0.78}
		polyColor = mpljkHexLinear(0xd94b1e)
	default: // yellow
		paint = mpljkMatSpec{color: mpljkHexLinear(0xf2b705), roughness: 0.36, metallic: 0.18}
		polyColor = mpljkHexLinear(0xd63918)
	}

	pal := mpljkPalette{
		paint:  paint,
		steel:  mpljkMatSpec{color: mpljkHexLinear(0x2b2f36), roughness: 0.46, metallic: 0.84},
		chrome: mpljkMatSpec{color: mpljkHexLinear(0xdde3eb), roughness: 0.12, metallic: 0.96},
		poly:   mpljkMatSpec{color: polyColor, roughness: 0.44, metallic: 0.04},
		rubber: mpljkMatSpec{color: mpljkHexLinear(0x1a1b1e), roughness: 0.86, metallic: 0.02},
		panel:  mpljkMatSpec{color: mpljkHexLinear(0x1e242b), roughness: 0.28, metallic: 0.16},
	}

	if style == "electric" && lit {
		pal.led = mpljkMatSpec{
			color:     mpljkHexLinear(0x4ade80),
			emissive:  [3]float64{0.35, 2.85, 0.85},
			roughness: 0.18,
			metallic:  0.04,
		}
	} else {
		pal.led = mpljkMatSpec{
			color:     mpljkHexLinear(0x2d4a38),
			emissive:  [3]float64{0, 0, 0},
			roughness: 0.26,
			metallic:  0.10,
		}
	}

	return pal
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type mpljkStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type mpljkVec3 struct {
	x, y, z float64
}

type mpljkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpljkSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpljkSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mpljkMats struct {
	paint  *mpljkSubmesh
	steel  *mpljkSubmesh
	chrome *mpljkSubmesh
	poly   *mpljkSubmesh
	rubber *mpljkSubmesh
	panel  *mpljkSubmesh
	led    *mpljkSubmesh
}

// mpljkBuild constructs the complete pallet jack scene, grounds it at y=0,
// centers X/Z, and scales to requested (width, height, length).
func mpljkBuild(opts mpljkOptions) (*scenemodel.Built, mpljkStats, error) {
	mats := &mpljkMats{
		paint:  &mpljkSubmesh{},
		steel:  &mpljkSubmesh{},
		chrome: &mpljkSubmesh{},
		poly:   &mpljkSubmesh{},
		rubber: &mpljkSubmesh{},
		panel:  &mpljkSubmesh{},
		led:    &mpljkSubmesh{},
	}
	rng := mpljkNewRNG(opts.seed)

	switch opts.style {
	case "electric":
		mpljkBuildElectric(rng, mats, opts.lift)
	case "scissor":
		mpljkBuildScissor(rng, mats, opts.lift)
	default:
		mpljkBuildManual(rng, mats, opts.lift)
	}

	allSubs := []*mpljkSubmesh{
		mats.paint, mats.steel, mats.chrome, mats.poly, mats.rubber, mats.panel, mats.led,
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

	pal := mpljkBuildPalette(opts.style, opts.material, opts.lit)
	defs := []struct {
		name string
		sub  *mpljkSubmesh
		spec mpljkMatSpec
	}{
		{"palletjack_paint", mats.paint, pal.paint},
		{"palletjack_steel", mats.steel, pal.steel},
		{"palletjack_chrome", mats.chrome, pal.chrome},
		{"palletjack_poly", mats.poly, pal.poly},
		{"palletjack_rubber", mats.rubber, pal.rubber},
		{"palletjack_panel", mats.panel, pal.panel},
		{"palletjack_led", mats.led, pal.led},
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
				Emissive:  math3d.Vec3{X: float32(d.spec.emissive[0]), Y: float32(d.spec.emissive[1]), Z: float32(d.spec.emissive[2])},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "palletjack_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mpljkStats{}, fmt.Errorf("gen mesh palletjack: scene graph: %w", err)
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

	var stats mpljkStats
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
	if !math.IsInf(bMin[0], 1) {
		stats.boundsMin = mpljkCleanVec3(bMin)
		stats.boundsMax = mpljkCleanVec3(bMax)
	}

	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Style 1: Standard Yellow Manual Hydraulic Pump Pallet Jack
// ---------------------------------------------------------------------------

func mpljkBuildManual(rng *mpljkRNG, mats *mpljkMats, lift float64) {
	// Canonical coordinates: +Z forward (fork tips), -Z rear (pump & tiller), +Y up, ground Y=0.
	forkCenterX := 0.26
	forkW := 0.16
	forkBaseY := 0.085
	liftOffset := lift * 0.115 // 85mm lowered -> 200mm raised
	forkTopY := forkBaseY + liftOffset
	forkZRear := -0.02
	forkZFront := 1.13

	steerYaw := rng.rangeF(-0.14, 0.14)
	tillerTilt := rng.rangeF(0.20, 0.36) // radians tilted back toward -Z
	hubPhase := rng.rangeF(0, 2*math.Pi)

	// 1. Twin tapered steel forks + tandem polyurethane load rollers + push-rod linkages
	mpljkBuildForkPair(mats, forkCenterX, forkW, forkTopY, forkZRear, forkZFront, liftOffset, hubPhase, true)

	// 2. Rear fork apron / bulkhead bridge (moves vertically with forks)
	apronY0 := forkTopY - 0.055
	apronY1 := forkTopY + 0.34
	mpljkAddBox(mats.paint, 0, 0.5*(apronY0+apronY1), forkZRear-0.025, 0.68, apronY1-apronY0, 0.045)
	// Top shoulder cap & side reinforcement gussets
	mpljkAddBox(mats.paint, 0, apronY1+0.015, forkZRear-0.055, 0.54, 0.032, 0.095)
	for _, side := range []float64{-1, 1} {
		mpljkAddBox(mats.paint, side*0.26, forkTopY+0.08, forkZRear+0.03, 0.024, 0.16, 0.09)
		mpljkAddBox(mats.paint, side*0.32, 0.5*(apronY0+apronY1), forkZRear-0.048, 0.028, apronY1-apronY0-0.02, 0.055)
	}
	// Hydraulic lift cross-head yoke connecting ram top to fork apron
	ramTopY := 0.42 + liftOffset
	mpljkAddBox(mats.steel, 0, ramTopY, -0.135, 0.16, 0.042, 0.16)
	mpljkAddCylinder(mats.chrome, mpljkVec3{-0.09, ramTopY, -0.135}, mpljkVec3{0.09, ramTopY, -0.135}, 0.014, 0.014, 12, true)

	// 3. Steering swivel turret + twin polyurethane steering wheels + hydraulic pump cylinder
	turretZ := -0.18
	mpljkBuildSteeringTurret(mats, turretZ, steerYaw, hubPhase, 0.09, 0.052)
	mpljkBuildHydraulicPump(mats, turretZ, ramTopY, steerYaw, rng.rangeF(-0.08, 0.08))

	// 4. Loop-grip tiller handle with 3-position trigger lever
	tillerPivot := mpljkVec3{0, 0.25, turretZ - 0.025}
	mpljkBuildManualTiller(mats, tillerPivot, steerYaw, tillerTilt, 0.98)
}

// ---------------------------------------------------------------------------
// Style 2: Electric Powered Ride-On Walkie Pallet Truck with Battery Pack
// ---------------------------------------------------------------------------

func mpljkBuildElectric(rng *mpljkRNG, mats *mpljkMats, lift float64) {
	forkCenterX := 0.26
	forkW := 0.165
	forkBaseY := 0.085
	liftOffset := lift * 0.125
	forkTopY := forkBaseY + liftOffset
	forkZRear := 0.02
	forkZFront := 1.16

	steerYaw := rng.rangeF(-0.12, 0.12)
	tillerTilt := rng.rangeF(0.24, 0.40)
	hubPhase := rng.rangeF(0, 2*math.Pi)
	platTilt := rng.rangeF(0.0, 0.09)

	// 1. Twin tapered forks with tandem polyurethane load rollers
	mpljkBuildForkPair(mats, forkCenterX, forkW, forkTopY, forkZRear, forkZFront, liftOffset, hubPhase, true)

	// 2. Heavy fork apron & tubular steel load backrest guard
	apronY0 := forkTopY - 0.05
	apronY1 := forkTopY + 0.36
	mpljkAddBox(mats.paint, 0, 0.5*(apronY0+apronY1), forkZRear-0.025, 0.70, apronY1-apronY0, 0.05)
	// Load backrest vertical posts & horizontal guard rails
	brTopY := apronY1 + 0.46
	for _, side := range []float64{-1, 1} {
		mpljkAddBox(mats.steel, side*0.32, 0.5*(apronY1+brTopY), forkZRear-0.02, 0.032, brTopY-apronY1, 0.032)
	}
	for _, frac := range []float64{0.35, 0.68, 1.0} {
		ry := apronY1 + frac*(brTopY-apronY1)
		mpljkAddBox(mats.steel, 0, ry, forkZRear-0.02, 0.67, 0.028, 0.026)
	}
	for _, xOff := range []float64{-0.16, 0, 0.16} {
		mpljkAddBox(mats.steel, xOff, 0.5*(apronY1+brTopY), forkZRear-0.02, 0.018, brTopY-apronY1, 0.018)
	}

	// 3. Electric Powerhead Chassis & Motor Skirt
	chassisZ0 := -0.62
	chassisZ1 := -0.02
	chassisCZ := 0.5 * (chassisZ0 + chassisZ1)
	chassisL := chassisZ1 - chassisZ0
	// Lower steel bumper skirt
	mpljkAddBox(mats.steel, 0, 0.11, chassisCZ, 0.76, 0.14, chassisL+0.02)
	// Rubber wrap-around rear bumper strip
	mpljkAddBox(mats.rubber, 0, 0.09, chassisZ0-0.015, 0.74, 0.06, 0.03)
	// Main painted powerhead housing
	mpljkAddBox(mats.paint, 0, 0.42, chassisCZ, 0.74, 0.48, chassisL)
	// Sloped rear upper cowl toward operator
	mpljkAddBox(mats.paint, 0, 0.71, chassisCZ+0.06, 0.72, 0.14, chassisL-0.14)
	// Side ventilation louver ribs
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 4; k++ {
			ly := 0.28 + float64(k)*0.065
			mpljkAddBox(mats.steel, side*0.375, ly, chassisCZ-0.04, 0.014, 0.024, 0.28)
		}
	}

	// 4. Industrial Battery Pack Compartment + Top Lid + Charging Connector & Cable
	batZ := -0.22
	mpljkAddBox(mats.steel, 0, 0.68, batZ, 0.64, 0.08, 0.30)
	mpljkAddBox(mats.panel, 0, 0.735, batZ, 0.62, 0.035, 0.28)
	// Recessed battery lid lift handle
	mpljkAddBox(mats.chrome, 0, 0.76, batZ, 0.14, 0.014, 0.024)
	// Anderson power plug & coiled charging cable on left side of battery box
	mpljkAddBox(mats.poly, -0.24, 0.77, batZ-0.08, 0.055, 0.036, 0.065)
	cablePhase := rng.rangeF(0, 0.5)
	mpljkAddTubePath(mats.rubber, []mpljkVec3{
		{-0.24, 0.77, batZ - 0.11},
		{-0.29, 0.75 + 0.01*cablePhase, batZ - 0.16},
		{-0.33, 0.66, batZ - 0.15},
		{-0.33, 0.56, batZ - 0.08},
		{-0.30, 0.52, batZ - 0.02},
	}, 0.011, 8)

	// 5. Battery Charge Gauge & Status LED Console (angled display bezel)
	consoleZ := -0.46
	consoleY := 0.74
	mpljkAddBox(mats.panel, 0, consoleY, consoleZ, 0.36, 0.075, 0.16)
	// Recessed gauge screen bezel
	mpljkAddBox(mats.steel, -0.05, consoleY+0.04, consoleZ, 0.19, 0.016, 0.09)
	// 5 segmented battery charge LED bars
	for i := 0; i < 5; i++ {
		bx := -0.12 + float64(i)*0.034
		mpljkAddBox(mats.led, bx, consoleY+0.051, consoleZ, 0.022, 0.008, 0.048)
	}
	// Status LED dome indicator + key switch + emergency mushroom stop button
	mpljkAddCylinder(mats.led, mpljkVec3{0.085, consoleY + 0.038, consoleZ + 0.02}, mpljkVec3{0.085, consoleY + 0.062, consoleZ + 0.02}, 0.015, 0.012, 12, true)
	mpljkAddCylinder(mats.chrome, mpljkVec3{0.085, consoleY + 0.038, consoleZ - 0.035}, mpljkVec3{0.085, consoleY + 0.058, consoleZ - 0.035}, 0.012, 0.012, 10, true)
	// Red/poly emergency stop mushroom button
	mpljkAddCylinder(mats.steel, mpljkVec3{0.145, consoleY + 0.038, consoleZ}, mpljkVec3{0.145, consoleY + 0.056, consoleZ}, 0.016, 0.016, 12, true)
	mpljkAddCylinder(mats.poly, mpljkVec3{0.145, consoleY + 0.056, consoleZ}, mpljkVec3{0.145, consoleY + 0.080, consoleZ}, 0.026, 0.022, 14, true)

	// 6. Central Drive Wheel + Twin Outboard Stabilizer Casters + Internal Hydraulic Lift Ram
	mpljkBuildWheel(mats, mpljkVec3{0, 0.115, -0.44}, 0.115, 0.075, steerYaw, hubPhase)
	for _, side := range []float64{-1, 1} {
		mpljkBuildWheel(mats, mpljkVec3{side * 0.27, 0.065, -0.48}, 0.065, 0.044, 0, hubPhase+side)
		mpljkAddBox(mats.steel, side*0.27, 0.12, -0.48, 0.06, 0.06, 0.06)
	}
	// Visible hydraulic lift cylinder tucked behind apron
	mpljkAddCylinder(mats.steel, mpljkVec3{0, 0.16, -0.09}, mpljkVec3{0, 0.42, -0.09}, 0.042, 0.042, 14, true)
	mpljkAddCylinder(mats.chrome, mpljkVec3{0, 0.42, -0.09}, mpljkVec3{0, 0.48 + liftOffset, -0.09}, 0.024, 0.024, 12, true)

	// 7. Fold-Down Ride-On Operator Platform + Foldable Side Hip-Guard Rails
	platZ0 := -0.94
	platZ1 := -0.62
	platCZ := 0.5 * (platZ0 + platZ1)
	platY := 0.14 + 0.5*(platZ1-platZ0)*math.Sin(platTilt)
	mpljkAddBox(mats.steel, 0, platY-0.018, platCZ, 0.64, 0.036, platZ1-platZ0)
	mpljkAddBox(mats.rubber, 0, platY+0.008, platCZ, 0.58, 0.018, platZ1-platZ0-0.04)
	// Anti-slip rubber tread ribs
	for k := 0; k < 5; k++ {
		rz := platZ0 + 0.05 + float64(k)*0.055
		mpljkAddBox(mats.rubber, 0, platY+0.020, rz, 0.54, 0.008, 0.016)
	}
	// Side protective operator armrests
	for _, side := range []float64{-1, 1} {
		armX := side * 0.35
		mpljkAddTubePath(mats.steel, []mpljkVec3{
			{armX, 0.72, -0.56},
			{armX, 0.76, -0.78},
			{armX, 0.74, -0.88},
			{armX, 0.56, -0.88},
			{armX, 0.54, -0.58},
		}, 0.018, 10)
		// Padded rubber armrest top
		mpljkAddBox(mats.rubber, armX, 0.775, -0.72, 0.052, 0.036, 0.24)
	}

	// 8. Electric Walkie Tiller Arm with Ergonomic Control Pod & Butterfly Throttles
	tillerPivot := mpljkVec3{0, 0.68, -0.54}
	mpljkBuildElectricTiller(mats, tillerPivot, steerYaw, tillerTilt, 0.64)
}

// ---------------------------------------------------------------------------
// Style 3: Heavy-Duty High-Lift Scissor Pallet Truck
// ---------------------------------------------------------------------------

func mpljkBuildScissor(rng *mpljkRNG, mats *mpljkMats, lift float64) {
	forkCenterX := 0.26
	forkW := 0.165
	forkBaseY := 0.088
	// Scissor pallet trucks lift up to ~0.72m high!
	liftOffset := lift * 0.66
	forkTopY := forkBaseY + liftOffset
	forkZRear := 0.00
	forkZFront := 1.15

	steerYaw := rng.rangeF(-0.14, 0.14)
	tillerTilt := rng.rangeF(0.18, 0.32)
	hubPhase := rng.rangeF(0, 2*math.Pi)

	// 1. Twin tapered steel forks (high-lift scissor forks have open undersides for pantograph)
	mpljkBuildForkPair(mats, forkCenterX, forkW, forkTopY, forkZRear, forkZFront, liftOffset, hubPhase, false)

	// 2. Ground-level front support legs & tandem polyurethane load rollers (stay on ground!)
	for _, side := range []float64{-1, 1} {
		fx := side * forkCenterX
		// Ground roller carriage near front tip
		mpljkAddBox(mats.steel, fx, 0.052, 0.92, 0.10, 0.044, 0.24)
		mpljkBuildRoller(mats, mpljkVec3{fx, 0.040, 0.98}, 0.040, 0.072, hubPhase)
		mpljkBuildRoller(mats, mpljkVec3{fx, 0.040, 0.86}, 0.040, 0.072, hubPhase+1.2)
	}

	// 3. Twin Crossed Scissor Pantograph Arms (under each fork, unfolding with lift!)
	zBackBase := 0.08
	zFrontBase := 0.88
	span := zFrontBase - zBackBase
	lowY := 0.068
	highY := forkTopY - 0.032
	if highY < lowY+0.04 {
		highY = lowY + 0.04
	}
	dy := highY - lowY
	// Keep scissor arm length constant so horizontal sliding end retracts as lift increases
	armLen := math.Hypot(span, 0.08)
	horiz := math.Sqrt(math.Max(armLen*armLen-dy*dy, 0.09))
	zSlide := zBackBase + horiz
	midZ := 0.5 * (zBackBase + zSlide)
	midY := 0.5 * (lowY + highY)

	for _, side := range []float64{-1, 1} {
		fx := side * forkCenterX
		// Outer scissor leg: rear-bottom to front-top
		mpljkAddOrientedBeam(mats.paint,
			mpljkVec3{fx - 0.036, lowY, zBackBase},
			mpljkVec3{fx - 0.036, highY, zSlide},
			0.022, 0.052)
		mpljkAddOrientedBeam(mats.paint,
			mpljkVec3{fx + 0.036, lowY, zBackBase},
			mpljkVec3{fx + 0.036, highY, zSlide},
			0.022, 0.052)
		// Inner scissor leg: front-bottom (sliding on roller track) to rear-top (fixed to fork)
		mpljkAddOrientedBeam(mats.steel,
			mpljkVec3{fx, lowY, zSlide},
			mpljkVec3{fx, highY, zBackBase},
			0.038, 0.048)
		// Center chrome scissor pivot pin
		mpljkAddCylinder(mats.chrome,
			mpljkVec3{fx - 0.058, midY, midZ},
			mpljkVec3{fx + 0.058, midY, midZ},
			0.015, 0.015, 12, true)
		// Upper and lower sliding guide rollers
		mpljkAddCylinder(mats.chrome,
			mpljkVec3{fx - 0.054, lowY, zSlide},
			mpljkVec3{fx + 0.054, lowY, zSlide},
			0.014, 0.014, 10, true)
		mpljkAddCylinder(mats.chrome,
			mpljkVec3{fx - 0.054, highY, zSlide},
			mpljkVec3{fx + 0.054, highY, zSlide},
			0.014, 0.014, 10, true)
		// Ground-level steel track rails connecting rear frame to front load rollers
		mpljkAddBox(mats.steel, fx, 0.046, 0.48, 0.09, 0.036, 0.88)
	}
	// Transverse chrome stabilizer bar tying left and right scissor mid-pivots
	mpljkAddCylinder(mats.steel,
		mpljkVec3{-forkCenterX, midY, midZ},
		mpljkVec3{forkCenterX, midY, midZ},
		0.016, 0.016, 12, true)

	// 4. Heavy Rear Mast Frame, Telescopic Multi-Stage Hydraulic Cylinder & Side Stabilizer Legs
	// Fork carriage bulkhead (rides vertically along rear guide rails)
	apronY0 := forkTopY - 0.05
	apronY1 := forkTopY + 0.32
	mpljkAddBox(mats.paint, 0, 0.5*(apronY0+apronY1), forkZRear-0.028, 0.68, apronY1-apronY0, 0.05)

	// Fixed rear vertical twin mast rails (ground up to 0.92m)
	mastTopY := 0.92
	for _, side := range []float64{-1, 1} {
		mpljkAddBox(mats.paint, side*0.26, 0.5*(0.08+mastTopY), -0.09, 0.065, mastTopY-0.08, 0.075)
		// Side self-locking stabilizer pads (extend downward to ground when lift > 0.25)
		stabDrop := math.Min(lift/0.25, 1.0) * 0.045
		stabFootY := 0.055 - stabDrop
		if stabFootY < 0.012 {
			stabFootY = 0.012
		}
		mpljkAddBox(mats.steel, side*0.33, 0.16, -0.14, 0.042, 0.24, 0.055)
		mpljkAddBox(mats.rubber, side*0.33, stabFootY, -0.14, 0.064, 0.024, 0.085)
	}
	// Rear mast crossbars
	mpljkAddBox(mats.paint, 0, 0.20, -0.10, 0.64, 0.08, 0.08)
	mpljkAddBox(mats.paint, 0, mastTopY-0.02, -0.09, 0.58, 0.055, 0.07)

	// Multi-stage telescopic vertical hydraulic cylinder
	cylZ := -0.16
	baseTopY := 0.56
	mpljkAddCylinder(mats.steel, mpljkVec3{0, 0.16, cylZ}, mpljkVec3{0, baseTopY, cylZ}, 0.054, 0.054, 16, true)
	// Stage 1 chrome ram
	stage1TopY := baseTopY + 0.08 + liftOffset*0.55
	mpljkAddCylinder(mats.chrome, mpljkVec3{0, baseTopY, cylZ}, mpljkVec3{0, stage1TopY, cylZ}, 0.036, 0.036, 14, true)
	// Stage 2 upper chrome ram
	stage2TopY := stage1TopY + 0.05 + liftOffset*0.45
	mpljkAddCylinder(mats.chrome, mpljkVec3{0, stage1TopY, cylZ}, mpljkVec3{0, stage2TopY, cylZ}, 0.024, 0.024, 12, true)
	// Top lift crosshead linking cylinder top to fork carriage
	mpljkAddBox(mats.steel, 0, stage2TopY, -0.10, 0.20, 0.045, 0.16)

	// 5. Steering Swivel Turret, Hydraulic Pump & Tiller Handle
	turretZ := -0.22
	mpljkBuildSteeringTurret(mats, turretZ, steerYaw, hubPhase, 0.092, 0.052)
	mpljkBuildHydraulicPump(mats, turretZ, baseTopY-0.06, steerYaw, rng.rangeF(-0.08, 0.08))
	tillerPivot := mpljkVec3{0, 0.25, turretZ - 0.025}
	mpljkBuildManualTiller(mats, tillerPivot, steerYaw, tillerTilt, 1.02)
}

// ---------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// ---------------------------------------------------------------------------

// mpljkBuildForkPair builds twin tapered steel C-channel forks with beveled
// nose tips, entry guide rollers, and optional under-fork tandem load rollers
// and push-rod linkages.
func mpljkBuildForkPair(mats *mpljkMats, forkCenterX, forkW, forkTopY, zRear, zFront, liftOffset, hubPhase float64, withUnderRollers bool) {
	forkThick := 0.052
	tipLen := 0.13
	bodyEndZ := zFront - tipLen

	for _, side := range []float64{-1, 1} {
		fx := side * forkCenterX
		// Top deck plate
		mpljkAddBox(mats.paint, fx, forkTopY-0.009, 0.5*(zRear+bodyEndZ), forkW, 0.018, bodyEndZ-zRear)
		// Left and right C-channel side flanges
		flangeW := 0.022
		for _, fSide := range []float64{-1, 1} {
			mpljkAddBox(mats.paint, fx+fSide*(0.5*forkW-0.5*flangeW), forkTopY-0.5*forkThick, 0.5*(zRear+bodyEndZ), flangeW, forkThick, bodyEndZ-zRear)
		}
		// Tapered wedge fork tip (+Z nose)
		mpljkAddTaperedForkTip(mats.paint, fx, forkTopY, bodyEndZ, zFront, forkW, forkThick)

		// Small polyurethane entry guide roller tucked under the tapered nose
		mpljkBuildRoller(mats, mpljkVec3{fx, forkTopY - 0.042, zFront - 0.055}, 0.018, 0.048, hubPhase)

		if withUnderRollers {
			// Tandem polyurethane load rollers stay on ground (Y = radius = 0.040)
			// while articulated rocker bracket pivots as fork rises.
			rollerR := 0.040
			rollerZ1 := zFront - 0.19
			rollerZ2 := zFront - 0.30
			mpljkBuildRoller(mats, mpljkVec3{fx, rollerR, rollerZ1}, rollerR, 0.076, hubPhase)
			mpljkBuildRoller(mats, mpljkVec3{fx, rollerR, rollerZ2}, rollerR, 0.076, hubPhase+1.1)

			// Steel bogie rocker frame
			bogieZ := 0.5 * (rollerZ1 + rollerZ2)
			mpljkAddBox(mats.steel, fx, rollerR+0.022, bogieZ, 0.105, 0.032, 0.18)
			// Articulated drop-link connecting fork underside to roller bogie
			pivotFork := mpljkVec3{fx, forkTopY - 0.035, bogieZ - 0.04}
			pivotBogie := mpljkVec3{fx, rollerR + 0.028, bogieZ}
			mpljkAddOrientedBeam(mats.steel, pivotFork, pivotBogie, 0.048, 0.028)

			// Under-fork steel push rod running from rear bell-crank to bogie pivot
			rearCrank := mpljkVec3{fx, forkTopY - 0.038 - liftOffset*0.35, zRear + 0.05}
			mpljkAddOrientedBeam(mats.steel, rearCrank, pivotBogie, 0.026, 0.022)
		}
	}
}

// mpljkBuildSteeringTurret builds the rotating steering yoke, thrust bearing
// collar, and twin polyurethane steering wheels grounded at Y=0.
func mpljkBuildSteeringTurret(mats *mpljkMats, turretZ, steerYaw, hubPhase, wheelR, wheelW float64) {
	center := mpljkVec3{0, wheelR, turretZ}
	// Swivel thrust bearing collar
	mpljkAddCylinder(mats.steel, mpljkVec3{0, wheelR + 0.09, turretZ}, mpljkVec3{0, wheelR + 0.15, turretZ}, 0.068, 0.074, 16, true)
	mpljkAddCylinder(mats.chrome, mpljkVec3{0, wheelR + 0.145, turretZ}, mpljkVec3{0, wheelR + 0.165, turretZ}, 0.062, 0.062, 16, true)

	// Rotating axle & twin steering wheels
	trackHalf := 0.082
	leftPos := mpljkAdd3(center, mpljkRotY(mpljkVec3{-trackHalf, 0, 0}, steerYaw))
	rightPos := mpljkAdd3(center, mpljkRotY(mpljkVec3{trackHalf, 0, 0}, steerYaw))
	mpljkAddCylinder(mats.chrome, leftPos, rightPos, 0.016, 0.016, 12, true)

	// Yoke vertical cheeks connecting thrust collar to steering axle
	for _, side := range []float64{-1, 1} {
		topP := mpljkAdd3(mpljkVec3{0, wheelR + 0.11, turretZ}, mpljkRotY(mpljkVec3{side * 0.044, 0, 0}, steerYaw))
		botP := mpljkAdd3(center, mpljkRotY(mpljkVec3{side * 0.044, 0, 0}, steerYaw))
		mpljkAddOrientedBeam(mats.steel, topP, botP, 0.024, 0.062)
	}

	mpljkBuildWheel(mats, leftPos, wheelR, wheelW, steerYaw, hubPhase)
	mpljkBuildWheel(mats, rightPos, wheelR, wheelW, steerYaw, hubPhase+0.9)
}

// mpljkBuildHydraulicPump builds the vertical cast hydraulic pump cylinder,
// oil reservoir block, exposed chrome piston ram, and foot release pedal.
func mpljkBuildHydraulicPump(mats *mpljkMats, turretZ, ramTopY, steerYaw, pedalOffset float64) {
	// Cast hydraulic valve block sitting above steering thrust collar
	baseY := 0.24
	bodyTopY := 0.41
	mpljkAddCylinder(mats.steel, mpljkVec3{0, baseY, turretZ}, mpljkVec3{0, bodyTopY, turretZ}, 0.056, 0.052, 16, true)
	// Side oil reservoir & relief valve housing
	resPos := mpljkAdd3(mpljkVec3{0, 0.31, turretZ}, mpljkRotY(mpljkVec3{0.058, 0, 0.01}, steerYaw))
	mpljkAddCylinder(mats.steel, mpljkVec3{resPos.x, 0.25, resPos.z}, mpljkVec3{resPos.x, 0.38, resPos.z}, 0.028, 0.028, 12, true)
	// Chrome pump plunger (pumped by tiller handle)
	plungerBase := mpljkAdd3(mpljkVec3{0, 0.26, turretZ}, mpljkRotY(mpljkVec3{0, 0, -0.055}, steerYaw))
	plungerTop := mpljkAdd3(mpljkVec3{0, 0.34, turretZ}, mpljkRotY(mpljkVec3{0, 0, -0.055}, steerYaw))
	mpljkAddCylinder(mats.chrome, plungerBase, plungerTop, 0.015, 0.015, 10, true)
	// Main vertical chrome hydraulic lift ram
	if ramTopY > bodyTopY {
		mpljkAddCylinder(mats.chrome, mpljkVec3{0, bodyTopY, turretZ}, mpljkVec3{0, ramTopY, turretZ}, 0.024, 0.024, 14, true)
	}
	// Foot-operated hydraulic release pedal on right side
	pedalPivot := mpljkAdd3(mpljkVec3{0, 0.26, turretZ}, mpljkRotY(mpljkVec3{0.06, 0, -0.03}, steerYaw))
	pedalTip := mpljkAdd3(mpljkVec3{0, 0.23 + 0.03*pedalOffset, turretZ}, mpljkRotY(mpljkVec3{0.13, 0, -0.09}, steerYaw))
	mpljkAddOrientedBeam(mats.chrome, pedalPivot, pedalTip, 0.018, 0.012)
	mpljkAddOrientedBeam(mats.rubber, pedalTip, mpljkAdd3(pedalTip, mpljkRotY(mpljkVec3{0.035, 0, -0.02}, steerYaw)), 0.034, 0.016)
}

// mpljkBuildManualTiller builds the angled steel tiller stem, loop-grip rubber
// handle, and 3-position finger trigger lever.
func mpljkBuildManualTiller(mats *mpljkMats, pivot mpljkVec3, steerYaw, tilt, stemLen float64) {
	// Direction pointing up and slightly back (-Z), rotated by steerYaw around Y.
	localDir := mpljkVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	dir := mpljkRotY(localDir, steerYaw)
	right := mpljkRotY(mpljkVec3{1, 0, 0}, steerYaw)
	fwd := mpljkRotY(mpljkVec3{0, math.Sin(tilt), math.Cos(tilt)}, steerYaw)

	// Pivot clevis bracket & pump return spring
	mpljkAddCylinder(mats.chrome,
		mpljkAdd3(pivot, mpljkScale3(right, -0.055)),
		mpljkAdd3(pivot, mpljkScale3(right, 0.055)),
		0.013, 0.013, 10, true)

	// Lower twin-forked tiller yoke tapering into main tubular stem
	yokeJoin := mpljkAdd3(pivot, mpljkScale3(dir, 0.16))
	for _, side := range []float64{-1, 1} {
		p0 := mpljkAdd3(pivot, mpljkScale3(right, side*0.042))
		p1 := mpljkAdd3(yokeJoin, mpljkScale3(right, side*0.016))
		mpljkAddCylinder(mats.paint, p0, p1, 0.016, 0.015, 10, true)
	}
	stemTop := mpljkAdd3(pivot, mpljkScale3(dir, stemLen-0.16))
	mpljkAddCylinder(mats.paint, yokeJoin, stemTop, 0.022, 0.019, 14, true)

	// Ergonomic D-shaped loop-grip handle wrapped in black rubber
	loopW := 0.135
	loopH := 0.145
	botL := mpljkAdd3(stemTop, mpljkScale3(right, -loopW))
	botR := mpljkAdd3(stemTop, mpljkScale3(right, loopW))
	topL := mpljkAdd3(botL, mpljkScale3(dir, loopH))
	topR := mpljkAdd3(botR, mpljkScale3(dir, loopH))

	// Lower cross-bar (painted steel)
	mpljkAddCylinder(mats.paint, botL, botR, 0.016, 0.016, 12, true)
	// Side uprights & top grip bar (rubber-coated loop)
	mpljkAddTubePath(mats.rubber, []mpljkVec3{botL, topL, topR, botR}, 0.018, 12)

	// 3-position finger trigger lever suspended inside the loop grip
	trigMid := mpljkAdd3(stemTop, mpljkScale3(dir, loopH*0.58))
	trigL := mpljkAdd3(trigMid, mpljkScale3(right, -0.068))
	trigR := mpljkAdd3(trigMid, mpljkScale3(right, 0.068))
	mpljkAddCylinder(mats.poly, trigL, trigR, 0.010, 0.010, 10, true)
	// Vertical pull-rod from trigger lever down into tiller stem
	mpljkAddCylinder(mats.chrome, trigMid, stemTop, 0.006, 0.006, 8, true)
	// Trigger pivot boss
	boss := mpljkAdd3(trigMid, mpljkScale3(fwd, 0.012))
	mpljkAddCylinder(mats.steel, trigMid, boss, 0.012, 0.012, 8, true)
}

// mpljkBuildElectricTiller builds the electric walkie tiller arm with ergonomic
// control head, twin butterfly thumb throttles, horn/lift buttons, and red belly
// reverse safety switch.
func mpljkBuildElectricTiller(mats *mpljkMats, pivot mpljkVec3, steerYaw, tilt, stemLen float64) {
	localDir := mpljkVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	dir := mpljkRotY(localDir, steerYaw)
	right := mpljkRotY(mpljkVec3{1, 0, 0}, steerYaw)

	// Pivot collar & main boxed steel stem
	mpljkAddCylinder(mats.steel,
		mpljkAdd3(pivot, mpljkScale3(right, -0.05)),
		mpljkAdd3(pivot, mpljkScale3(right, 0.05)),
		0.024, 0.024, 12, true)
	stemTop := mpljkAdd3(pivot, mpljkScale3(dir, stemLen-0.14))
	mpljkAddCylinder(mats.steel, pivot, stemTop, 0.024, 0.022, 14, true)

	// Ergonomic walkie control pod + wrap-around guard loop
	podCenter := mpljkAdd3(stemTop, mpljkScale3(dir, 0.05))
	loopW := 0.165
	loopH := 0.125
	botL := mpljkAdd3(stemTop, mpljkScale3(right, -loopW))
	botR := mpljkAdd3(stemTop, mpljkScale3(right, loopW))
	topL := mpljkAdd3(botL, mpljkScale3(dir, loopH))
	topR := mpljkAdd3(botR, mpljkScale3(dir, loopH))
	mpljkAddTubePath(mats.rubber, []mpljkVec3{stemTop, botL, topL, topR, botR, stemTop}, 0.017, 12)

	// Central dark polycarbonate control pod
	mpljkAddOrientedBeam(mats.panel,
		mpljkAdd3(podCenter, mpljkScale3(right, -0.075)),
		mpljkAdd3(podCenter, mpljkScale3(right, 0.075)),
		0.068, 0.052)

	// Twin butterfly thumb-throttle paddles (left and right of pod)
	for _, side := range []float64{-1, 1} {
		p0 := mpljkAdd3(podCenter, mpljkScale3(right, side*0.075))
		p1 := mpljkAdd3(podCenter, mpljkScale3(right, side*0.125))
		mpljkAddCylinder(mats.rubber, p0, p1, 0.020, 0.016, 10, true)
	}

	// Red/poly emergency belly-reverse safety button at top center of pod
	bellyBase := mpljkAdd3(podCenter, mpljkScale3(dir, 0.045))
	bellyTop := mpljkAdd3(podCenter, mpljkScale3(dir, 0.088))
	mpljkAddCylinder(mats.poly, bellyBase, bellyTop, 0.026, 0.022, 12, true)
}

// mpljkBuildWheel builds a polyurethane steering/drive wheel with recessed steel
// hub and hub bolts, oriented around X axis rotated by yaw.
func mpljkBuildWheel(mats *mpljkMats, center mpljkVec3, radius, width, yaw, hubPhase float64) {
	axis := mpljkRotY(mpljkVec3{1, 0, 0}, yaw)
	p0 := mpljkAdd3(center, mpljkScale3(axis, -0.5*width))
	p1 := mpljkAdd3(center, mpljkScale3(axis, 0.5*width))
	// Polyurethane tire tread
	mpljkAddCylinder(mats.poly, p0, p1, radius, radius, 20, true)
	// Steel wheel rim / hub
	hp0 := mpljkAdd3(center, mpljkScale3(axis, -0.5*width-0.004))
	hp1 := mpljkAdd3(center, mpljkScale3(axis, 0.5*width+0.004))
	mpljkAddCylinder(mats.steel, hp0, hp1, radius*0.58, radius*0.58, 16, true)
	// Chrome axle cap
	cp0 := mpljkAdd3(center, mpljkScale3(axis, -0.5*width-0.009))
	cp1 := mpljkAdd3(center, mpljkScale3(axis, 0.5*width+0.009))
	mpljkAddCylinder(mats.chrome, cp0, cp1, radius*0.24, radius*0.24, 12, true)

	// 4 hub bolts positioned deterministically using hubPhase
	uAxis := mpljkVec3{0, 1, 0}
	vAxis := mpljkCross3(axis, uAxis)
	boltR := radius * 0.40
	for i := 0; i < 4; i++ {
		ang := hubPhase + float64(i)*0.5*math.Pi
		offset := mpljkAdd3(mpljkScale3(uAxis, math.Cos(ang)*boltR), mpljkScale3(vAxis, math.Sin(ang)*boltR))
		b0 := mpljkAdd3(mpljkAdd3(center, offset), mpljkScale3(axis, -0.5*width-0.008))
		b1 := mpljkAdd3(mpljkAdd3(center, offset), mpljkScale3(axis, 0.5*width+0.008))
		mpljkAddCylinder(mats.chrome, b0, b1, radius*0.07, radius*0.07, 6, true)
	}
}

// mpljkBuildRoller builds a cylindrical polyurethane fork load roller with chrome axle.
func mpljkBuildRoller(mats *mpljkMats, center mpljkVec3, radius, width, _ float64) {
	p0 := mpljkVec3{center.x - 0.5*width, center.y, center.z}
	p1 := mpljkVec3{center.x + 0.5*width, center.y, center.z}
	mpljkAddCylinder(mats.poly, p0, p1, radius, radius, 16, true)
	ap0 := mpljkVec3{center.x - 0.5*width - 0.012, center.y, center.z}
	ap1 := mpljkVec3{center.x + 0.5*width + 0.012, center.y, center.z}
	mpljkAddCylinder(mats.chrome, ap0, ap1, radius*0.32, radius*0.32, 10, true)
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

// mpljkAddTaperedForkTip adds a beveled wedge prism tapering from full fork
// cross-section at z0 to a low chamfered entry nose at z1.
func mpljkAddTaperedForkTip(m *mpljkSubmesh, cx, topY, z0, z1, width, thick float64) {
	hw0 := 0.5 * width
	hw1 := 0.36 * width
	botY0 := topY - thick
	topY1 := topY - 0.28*thick
	botY1 := topY - 0.62*thick

	// 8 corners: back (z0) and front (z1)
	bTL := mpljkVec3{cx - hw0, topY, z0}
	bTR := mpljkVec3{cx + hw0, topY, z0}
	bBL := mpljkVec3{cx - hw0, botY0, z0}
	bBR := mpljkVec3{cx + hw0, botY0, z0}

	fTL := mpljkVec3{cx - hw1, topY1, z1}
	fTR := mpljkVec3{cx + hw1, topY1, z1}
	fBL := mpljkVec3{cx - hw1, botY1, z1}
	fBR := mpljkVec3{cx + hw1, botY1, z1}

	// Outward CCW quads
	mpljkAddQuad(m, bTL, fTL, fTR, bTR) // top sloped face
	mpljkAddQuad(m, bBL, bBR, fBR, fBL) // bottom sloped face
	mpljkAddQuad(m, bBL, fBL, fTL, bTL) // left tapered side
	mpljkAddQuad(m, bTR, fTR, fBR, bBR) // right tapered side
	mpljkAddQuad(m, fTL, fBL, fBR, fTR) // front nose cap
	mpljkAddQuad(m, bTR, bBR, bBL, bTL) // back cap
}

func mpljkAddBox(m *mpljkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	mpljkAddQuad(m, mpljkVec3{x0, y1, z0}, mpljkVec3{x0, y1, z1}, mpljkVec3{x1, y1, z1}, mpljkVec3{x1, y1, z0})
	// -Y bottom
	mpljkAddQuad(m, mpljkVec3{x0, y0, z1}, mpljkVec3{x0, y0, z0}, mpljkVec3{x1, y0, z0}, mpljkVec3{x1, y0, z1})
	// +Z front
	mpljkAddQuad(m, mpljkVec3{x0, y1, z1}, mpljkVec3{x0, y0, z1}, mpljkVec3{x1, y0, z1}, mpljkVec3{x1, y1, z1})
	// -Z back
	mpljkAddQuad(m, mpljkVec3{x1, y1, z0}, mpljkVec3{x1, y0, z0}, mpljkVec3{x0, y0, z0}, mpljkVec3{x0, y1, z0})
	// +X right
	mpljkAddQuad(m, mpljkVec3{x1, y1, z1}, mpljkVec3{x1, y0, z1}, mpljkVec3{x1, y0, z0}, mpljkVec3{x1, y1, z0})
	// -X left
	mpljkAddQuad(m, mpljkVec3{x0, y1, z0}, mpljkVec3{x0, y0, z0}, mpljkVec3{x0, y0, z1}, mpljkVec3{x0, y1, z1})
}

// mpljkAddOrientedBeam builds a rectangular beam connecting p0 to p1 with
// cross-section (w, h).
func mpljkAddOrientedBeam(m *mpljkSubmesh, p0, p1 mpljkVec3, w, h float64) {
	axis := mpljkSub3(p1, p0)
	length := mpljkLen3(axis)
	if length <= 1e-7 {
		return
	}
	dir := mpljkScale3(axis, 1.0/length)
	up := mpljkVec3{0, 1, 0}
	if math.Abs(mpljkDot3(dir, up)) > 0.92 {
		up = mpljkVec3{0, 0, 1}
	}
	uAxis := mpljkNorm3(mpljkCross3(up, dir))
	vAxis := mpljkCross3(dir, uAxis)

	hw := mpljkScale3(uAxis, 0.5*w)
	hh := mpljkScale3(vAxis, 0.5*h)

	c00 := mpljkSub3(mpljkSub3(p0, hw), hh)
	c10 := mpljkSub3(mpljkAdd3(p0, hw), hh)
	c11 := mpljkAdd3(mpljkAdd3(p0, hw), hh)
	c01 := mpljkAdd3(mpljkSub3(p0, hw), hh)

	d00 := mpljkSub3(mpljkSub3(p1, hw), hh)
	d10 := mpljkSub3(mpljkAdd3(p1, hw), hh)
	d11 := mpljkAdd3(mpljkAdd3(p1, hw), hh)
	d01 := mpljkAdd3(mpljkSub3(p1, hw), hh)

	// Verify winding using right-handed basis (uAxis, vAxis, dir):
	// uAxis x vAxis = dir, so p1 cap is CCW when looking from +dir: d00, d10, d11, d01.
	mpljkAddQuad(m, d00, d10, d11, d01) // +dir end cap
	mpljkAddQuad(m, c01, c11, c10, c00) // -dir start cap
	mpljkAddQuad(m, c01, d01, d11, c11) // +v side
	mpljkAddQuad(m, c10, d10, d00, c00) // -v side
	mpljkAddQuad(m, c11, d11, d10, c10) // +u side
	mpljkAddQuad(m, c00, d00, d01, c01) // -u side
}

func mpljkAddTubePath(m *mpljkSubmesh, pts []mpljkVec3, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mpljkAddCylinder(m, pts[i], pts[i+1], radius, radius, segs, true)
	}
}

func mpljkAddQuad(m *mpljkSubmesh, a, b, c, d mpljkVec3) {
	e1 := mpljkSub3(b, a)
	e2 := mpljkSub3(c, a)
	n := mpljkNorm3(mpljkCross3(e1, e2))
	i0 := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mpljkAddCylinder(m *mpljkSubmesh, p0, p1 mpljkVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mpljkSub3(p1, p0)
	length := mpljkLen3(axis)
	if length <= 1e-7 {
		return
	}
	dir := mpljkScale3(axis, 1.0/length)
	up := mpljkVec3{0, 1, 0}
	if math.Abs(mpljkDot3(dir, up)) > 0.92 {
		up = mpljkVec3{1, 0, 0}
	}
	uAxis := mpljkNorm3(mpljkCross3(up, dir))
	vAxis := mpljkCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mpljkAdd3(mpljkScale3(uAxis, ca), mpljkScale3(vAxis, sa))
		n := mpljkNorm3(mpljkAdd3(rad, mpljkScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := mpljkAdd3(p0, mpljkScale3(rad, r0))
		q1 := mpljkAdd3(p1, mpljkScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capEnds {
		addCap := func(center, normal mpljkVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := mpljkAdd3(mpljkScale3(uAxis, ca), mpljkScale3(vAxis, sa))
				q := mpljkAdd3(center, mpljkScale3(rad, r))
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
		addCap(p0, mpljkScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

// ---------------------------------------------------------------------------
// Vector Math, Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

func mpljkAdd3(a, b mpljkVec3) mpljkVec3 { return mpljkVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mpljkSub3(a, b mpljkVec3) mpljkVec3 { return mpljkVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mpljkScale3(a mpljkVec3, s float64) mpljkVec3 {
	return mpljkVec3{a.x * s, a.y * s, a.z * s}
}
func mpljkDot3(a, b mpljkVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mpljkCross3(a, b mpljkVec3) mpljkVec3 {
	return mpljkVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mpljkLen3(a mpljkVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mpljkNorm3(a mpljkVec3) mpljkVec3 {
	l := mpljkLen3(a)
	if l <= 1e-12 {
		return mpljkVec3{0, 1, 0}
	}
	return mpljkScale3(a, 1.0/l)
}
func mpljkRotY(v mpljkVec3, ang float64) mpljkVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mpljkVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

type mpljkRNG struct{ state uint64 }

func mpljkNewRNG(seed int64) *mpljkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mpljkRNG{state: s}
}

func (r *mpljkRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mpljkRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpljkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mpljkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpljkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpljkHexLinear(hex uint32) [3]float64 {
	r := mpljkSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := mpljkSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := mpljkSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func mpljkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mpljkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpalletjack-*.tmp")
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
