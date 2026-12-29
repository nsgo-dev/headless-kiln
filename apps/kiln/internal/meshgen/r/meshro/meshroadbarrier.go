package meshro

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
	mrdbbDefaultStyle    = "plastic"
	mrdbbDefaultMaterial = "standard"
	mrdbbDefaultLength   = 2.00
	mrdbbDefaultDepth    = 0.55
	mrdbbDefaultHeight   = 1.05
	mrdbbDefaultOpen     = 0.0
	mrdbbDefaultSeed     = int64(1)
)

var MeshroadbarrierCommand = &clikit.Command{
	Name:    "meshroadbarrier",
	Summary: "Generate procedural water-filled plastic traffic barrier, striped A-frame sawhorse roadblock, and automatic boom-arm checkpoint gate GLBs",
	Define:  mrdbbDefine,
}

type mrdbbOptions struct {
	Style    string
	Material string
	Length   float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mrdbbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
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

type mrdbbResult struct {
	clikit.Result
	mrdbbReport
}

func mrdbbDefaultOptions() mrdbbOptions {
	return mrdbbOptions{
		Style:    mrdbbDefaultStyle,
		Material: mrdbbDefaultMaterial,
		Length:   mrdbbDefaultLength,
		Depth:    mrdbbDefaultDepth,
		Height:   mrdbbDefaultHeight,
		Open:     mrdbbDefaultOpen,
		Lit:      false,
		Seed:     mrdbbDefaultSeed,
	}
}

func mrdbbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mrdbbDefaultOptions()
	var (
		outPath  string
		style    string
		material string
		length   float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "barrier `style`: plastic, sawhorse, or boomgate; kiln gen mesh barricade makes cover to fight behind")
	fs.StringVar(&material, "material", defaults.Material, "material `preset`: standard, weathered, highvis, or tactical")
	fs.Float64Var(&length, "length", defaults.Length, "overall barrier `length` along X in meters (0.8..6.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "base footprint `depth` along Z in meters (0.25..1.5)")
	fs.Float64Var(&height, "height", defaults.Height, "barrier `height` along Y in meters (0.6..2.2)")
	fs.Float64Var(&openFrac, "open", defaults.Open, "boom-arm lift `fraction` for boomgate (0..1; 0=closed, 1=raised)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable emissive top amber warning beacon lights and checkpoint status LEDs")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for cap orientation, beacon phase, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh roadbarrier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh roadbarrier needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mrdbbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be plastic, sawhorse, or boomgate, got %q", style)
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mrdbbValidMaterial(matNorm) {
			return clikit.Usagef("-material must be standard, weathered, highvis, or tactical, got %q", material)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.8 || length > 6.0 {
			return clikit.Usagef("-length must be in [0.8, 6.0], got %v", length)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.25 || depth > 1.5 {
			return clikit.Usagef("-depth must be in [0.25, 1.5], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.6 || height > 2.2 {
			return clikit.Usagef("-height must be in [0.6, 2.2], got %v", height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0.0 || openFrac > 1.0 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openFrac)
		}

		opts := mrdbbOptions{
			Style:    styleNorm,
			Material: matNorm,
			Length:   length,
			Depth:    depth,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mrdbbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdbbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshroadbarrier"},
			mrdbbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2fm, depth=%.2fm, height=%.2fm, open=%.2f, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrdbbValidStyle(s string) bool {
	switch s {
	case "plastic", "sawhorse", "boomgate":
		return true
	default:
		return false
	}
}

func mrdbbValidMaterial(s string) bool {
	switch s {
	case "standard", "weathered", "highvis", "tactical":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type mrdbbSlot int

const (
	mrdbbSlotPrimary mrdbbSlot = iota
	mrdbbSlotSecondary
	mrdbbSlotChevronAccent
	mrdbbSlotGalvanized
	mrdbbSlotDarkMetal
	mrdbbSlotTimber
	mrdbbSlotCapPolymer
	mrdbbSlotAmberBeacon
	mrdbbSlotRedLED
	mrdbbSlotGreenLED
	mrdbbSlotCount
)

type mrdbbMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float64
}

func mrdbbPalette(style, preset string, openFrac float64, lit bool) [mrdbbSlotCount]mrdbbMatSpec {
	var amberEm, redEm, greenEm [3]float64
	if lit {
		amberEm = [3]float64{3.0, 1.55, 0.10}
		if style == "boomgate" && openFrac >= 0.5 {
			greenEm = [3]float64{0.18, 2.85, 0.42}
			redEm = [3]float64{0.35, 0.04, 0.04}
		} else {
			redEm = [3]float64{3.1, 0.16, 0.12}
		}
	}

	// Base standard palette tailored to roadwork/highway traffic safety assets.
	pal := [mrdbbSlotCount]mrdbbMatSpec{
		mrdbbSlotPrimary:       {name: "roadbarrier_safety_orange", color: mrdbbHexLinear(0xe8, 0x52, 0x10), roughness: 0.36, metallic: 0.04},
		mrdbbSlotSecondary:     {name: "roadbarrier_reflective_white", color: mrdbbHexLinear(0xf2, 0xf4, 0xf6), roughness: 0.24, metallic: 0.08},
		mrdbbSlotChevronAccent: {name: "roadbarrier_hazard_crimson", color: mrdbbHexLinear(0xd0, 0x1e, 0x1c), roughness: 0.28, metallic: 0.06},
		mrdbbSlotGalvanized:    {name: "roadbarrier_galvanized_steel", color: mrdbbHexLinear(0xb4, 0xbc, 0xc4), roughness: 0.34, metallic: 0.86},
		mrdbbSlotDarkMetal:     {name: "roadbarrier_charcoal_steel", color: mrdbbHexLinear(0x22, 0x25, 0x2a), roughness: 0.68, metallic: 0.26},
		mrdbbSlotTimber:        {name: "roadbarrier_treated_timber", color: mrdbbHexLinear(0x9a, 0x74, 0x48), roughness: 0.82, metallic: 0.02},
		mrdbbSlotCapPolymer:    {name: "roadbarrier_hdpe_black", color: mrdbbHexLinear(0x1a, 0x1c, 0x20), roughness: 0.62, metallic: 0.04},
		mrdbbSlotAmberBeacon:   {name: "roadbarrier_amber_beacon", color: mrdbbHexLinear(0xf4, 0x9c, 0x12), roughness: 0.16, metallic: 0.04, emissive: amberEm},
		mrdbbSlotRedLED:        {name: "roadbarrier_red_led", color: mrdbbHexLinear(0xd8, 0x1a, 0x22), roughness: 0.14, metallic: 0.06, emissive: redEm},
		mrdbbSlotGreenLED:      {name: "roadbarrier_green_led", color: mrdbbHexLinear(0x1c, 0xb8, 0x44), roughness: 0.14, metallic: 0.06, emissive: greenEm},
	}

	if style == "boomgate" {
		pal[mrdbbSlotPrimary] = mrdbbMatSpec{
			name:      "roadbarrier_cabinet_yellow",
			color:     mrdbbHexLinear(0xea, 0xb2, 0x14),
			roughness: 0.30,
			metallic:  0.18,
		}
	}

	switch preset {
	case "weathered":
		pal[mrdbbSlotPrimary].name += "_weathered"
		pal[mrdbbSlotPrimary].color = mrdbbScaleRGB(pal[mrdbbSlotPrimary].color, 0.72)
		pal[mrdbbSlotPrimary].roughness = mrdbbClampF32(pal[mrdbbSlotPrimary].roughness+0.26, 0.05, 0.98)
		pal[mrdbbSlotSecondary].color = mrdbbHexLinear(0xc8, 0xc4, 0xb8)
		pal[mrdbbSlotSecondary].roughness = 0.56
		pal[mrdbbSlotChevronAccent].color = mrdbbHexLinear(0x9c, 0x28, 0x22)
		pal[mrdbbSlotChevronAccent].roughness = 0.58
		pal[mrdbbSlotGalvanized].color = mrdbbHexLinear(0x88, 0x8a, 0x86)
		pal[mrdbbSlotGalvanized].roughness = 0.58
		pal[mrdbbSlotGalvanized].metallic = 0.68
		pal[mrdbbSlotTimber].color = mrdbbHexLinear(0x6e, 0x56, 0x3c)
		pal[mrdbbSlotTimber].roughness = 0.92
	case "highvis":
		pal[mrdbbSlotPrimary].name += "_highvis"
		pal[mrdbbSlotPrimary].color = mrdbbHexLinear(0xfa, 0x62, 0x06)
		pal[mrdbbSlotPrimary].roughness = 0.22
		pal[mrdbbSlotSecondary].color = mrdbbHexLinear(0xf8, 0xfa, 0xfc)
		pal[mrdbbSlotSecondary].roughness = 0.16
		pal[mrdbbSlotChevronAccent].color = mrdbbHexLinear(0xd8, 0xf2, 0x18) // fluorescent lime-yellow chevron
		pal[mrdbbSlotChevronAccent].roughness = 0.20
	case "tactical":
		pal[mrdbbSlotPrimary].name += "_tactical"
		pal[mrdbbSlotPrimary].color = mrdbbHexLinear(0x4b, 0x52, 0x3c) // olive drab
		pal[mrdbbSlotPrimary].roughness = 0.74
		pal[mrdbbSlotSecondary].color = mrdbbHexLinear(0xc6, 0xb8, 0x90) // desert tan stripe
		pal[mrdbbSlotSecondary].roughness = 0.66
		pal[mrdbbSlotChevronAccent].color = mrdbbHexLinear(0x28, 0x2a, 0x26) // matte black chevron
		pal[mrdbbSlotChevronAccent].roughness = 0.78
		pal[mrdbbSlotGalvanized].color = mrdbbHexLinear(0x52, 0x56, 0x58)
		pal[mrdbbSlotGalvanized].roughness = 0.50
		pal[mrdbbSlotGalvanized].metallic = 0.78
		pal[mrdbbSlotTimber].color = mrdbbHexLinear(0x58, 0x4c, 0x3a)
	}

	return pal
}

type mrdbbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrdbbBuilder struct {
	subs [mrdbbSlotCount]mrdbbSubmesh
	rng  *mrdbbRNG
}

func mrdbbNewBuilder(seed int64) *mrdbbBuilder {
	return &mrdbbBuilder{
		rng: mrdbbNewRNG(seed),
	}
}

func (b *mrdbbBuilder) sub(slot mrdbbSlot) *mrdbbSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func mrdbbBuild(opts mrdbbOptions) (*scenemodel.Built, mrdbbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mrdbbValidStyle(style) {
		return nil, mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: unsupported style %q", opts.Style)
	}
	preset := strings.ToLower(strings.TrimSpace(opts.Material))
	if preset == "" {
		preset = mrdbbDefaultMaterial
	}
	if !mrdbbValidMaterial(preset) {
		return nil, mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: unsupported material preset %q", opts.Material)
	}
	if opts.Length <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: dimensions must be > 0")
	}
	if opts.Open < 0 || opts.Open > 1 {
		return nil, mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: open fraction must be in [0, 1]")
	}

	b := mrdbbNewBuilder(opts.Seed)
	switch style {
	case "plastic":
		mrdbbBuildPlastic(b, opts)
	case "sawhorse":
		mrdbbBuildSawhorse(b, opts)
	case "boomgate":
		mrdbbBuildBoomgate(b, opts)
	}

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for i := range b.subs {
		for _, p := range b.subs[i].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for i := range b.subs {
			for j := range b.subs[i].positions {
				b.subs[i].positions[j].Y += shift
			}
		}
	}

	palette := mrdbbPalette(style, preset, opts.Open, opts.Lit)
	var parts []scenemodel.Part
	var matNames []string
	for i := mrdbbSlot(0); i < mrdbbSlotCount; i++ {
		sub := &b.subs[i]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := palette[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:      spec.name,
			BaseColor: math3d.Vec4{X: float32(spec.color[0]), Y: float32(spec.color[1]), Z: float32(spec.color[2]), W: 1},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(spec.emissive[0]),
				Y: float32(spec.emissive[1]),
				Z: float32(spec.emissive[2]),
			},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("road_barrier")
	if err := root.AddChild(node); err != nil {
		return nil, mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"road_barrier": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "road_barrier",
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

	rep := mrdbbReport{
		Style:     style,
		Material:  preset,
		Length:    opts.Length,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrdbbCleanVec3(bMin),
		BoundsMax: mrdbbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrdbbWriteGLB(outPath string, opts mrdbbOptions) (mrdbbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrdbbReport{}, errors.New("gen mesh roadbarrier: output path is required")
	}
	built, rep, err := mrdbbBuild(opts)
	if err != nil {
		return mrdbbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: mkdir: %w", err)
	}
	if err := mrdbbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrdbbReport{}, fmt.Errorf("gen mesh roadbarrier: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Plastic — Water-Filled Interlocking Jersey Traffic Barrier
// =============================================================================

func mrdbbBuildPlastic(b *mrdbbBuilder, opts mrdbbOptions) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	primary := b.sub(mrdbbSlotPrimary)
	secondary := b.sub(mrdbbSlotSecondary)
	galv := b.sub(mrdbbSlotGalvanized)
	dark := b.sub(mrdbbSlotDarkMetal)
	capPoly := b.sub(mrdbbSlotCapPolymer)

	// Reserve small end margins for interlocking hinge knuckles and locking pin.
	bodyLen := L * 0.90
	halfBody := bodyLen * 0.5
	halfD := D * 0.5

	// Jersey-barrier symmetrical cross-section in (Z, Y) plane, CCW when viewed from +X.
	// Wide weighted ballast base -> sloped curb -> recessed waist -> tapered top wall -> crown.
	baseH := H * 0.11
	slopeH := H * 0.34
	crownH := H * 0.94
	waistHalfZ := halfD * 0.44
	topHalfZ := halfD * 0.30
	crownHalfZ := halfD * 0.24

	profile := [][2]float64{
		{-halfD, 0.0},
		{halfD, 0.0},
		{halfD, baseH},
		{waistHalfZ, slopeH},
		{topHalfZ, crownH},
		{crownHalfZ, H},
		{-crownHalfZ, H},
		{-topHalfZ, crownH},
		{-waistHalfZ, slopeH},
		{-halfD, baseH},
	}

	// Main molded HDPE hollow-body shell extruded along X.
	// Alternate orange/white two-tone panels using a clean central white band on some seeds or dual-panel molding.
	primary.addExtrudedProfileX(-halfBody, halfBody, profile)

	// Molded vertical stiffening ribs along the sloped lower curb and upper wall.
	ribCount := int(math.Max(3, math.Round(bodyLen/0.48)))
	ribThickX := math.Min(0.032, bodyLen*0.022)
	for i := 0; i < ribCount; i++ {
		t := -0.40 + 0.80*float64(i)/float64(ribCount-1)
		rx := t * bodyLen
		for _, side := range []float64{-1, 1} {
			// Lower sloped buttress rib.
			zMid := side * (halfD * 0.72)
			yMid := (baseH + slopeH) * 0.52
			ribD := (halfD - waistHalfZ) * 0.55
			primary.addBox(rx, yMid, zMid, ribThickX, (slopeH-baseH)*0.86, ribD)
		}
	}

	// Dual forklift pockets near the base (left & right of center).
	forkSpan := bodyLen * 0.27
	forkW := math.Min(0.24, bodyLen*0.14)
	forkH := math.Min(0.11, H*0.13)
	forkY := forkH*0.5 + 0.012
	for _, signX := range []float64{-1, 1} {
		fx := signX * forkSpan
		// Dark recessed pass-through tunnel & rim collars on both faces.
		dark.addBox(fx, forkY, 0, forkW, forkH, D+0.008)
		for _, sideZ := range []float64{-1, 1} {
			zRim := sideZ * (halfD + 0.005)
			capPoly.addBox(fx, forkY+forkH*0.5+0.008, zRim, forkW+0.024, 0.016, 0.014)
			capPoly.addBox(fx-forkW*0.5-0.008, forkY, zRim, 0.016, forkH+0.016, 0.014)
			capPoly.addBox(fx+forkW*0.5+0.008, forkY, zRim, 0.016, forkH+0.016, 0.014)
		}
	}

	// Reflective hazard chevron stripe panels on both +Z and -Z upper faces.
	panelLen := bodyLen * 0.80
	panelH := (crownH - slopeH) * 0.34
	panelY := slopeH + (crownH-slopeH)*0.56
	// Compute wall Z at panelY by linear interpolation between (waistHalfZ, slopeH) and (topHalfZ, crownH).
	wallFrac := (panelY - slopeH) / (crownH - slopeH)
	wallZAtPanel := waistHalfZ + (topHalfZ-waistHalfZ)*wallFrac
	wallTilt := math.Atan2(waistHalfZ-topHalfZ, crownH-slopeH)

	for _, sideZ := range []float64{-1, 1} {
		// Thin backing plate slightly proud of the tapered wall.
		zSurf := sideZ * (wallZAtPanel + 0.007)
		pitchX := sideZ * wallTilt
		secondary.addRotatedBoxX(0, panelY, zSurf, panelLen, panelH, 0.010, pitchX)
		mrdbbAddChevronStripes(b, 0, panelY, sideZ*(wallZAtPanel+0.013), panelLen*0.96, panelH*0.86, 0.006, pitchX, sideZ, 7)
	}

	// Top water fill cap (with threaded collar and hex grip) + vent cap.
	capJitter := (b.rng.float64() - 0.5) * 0.04
	fillX := -bodyLen*0.18 + capJitter
	capR := math.Min(0.055, crownHalfZ*0.62)
	capPoly.addCylinderY(fillX, H+0.012, 0, capR*1.16, 0.024, 14)
	capPoly.addCylinderY(fillX, H+0.028, 0, capR, 0.020, 6) // hex grip cap
	// Secondary breather / vent plug.
	capPoly.addCylinderY(bodyLen*0.24, H+0.010, 0, capR*0.65, 0.020, 12)

	// Lower drain bung near -X end on +Z face.
	drainX := -halfBody + 0.12
	drainY := baseH * 0.65
	capPoly.addCylinderZ(drainX, drainY, halfD+0.008, 0.024, 0.022, 10)

	// Interlocking end hinge knuckles & vertical galvanized locking pin.
	// +X end: two male knuckles + drop-in galvanized steel locking pin.
	knuckleLen := L * 0.052
	knuckleR := math.Min(0.036, topHalfZ*0.42)
	pinX := halfBody + knuckleLen*0.58
	for _, yFrac := range []float64{0.36, 0.72} {
		ky := H * yFrac
		primary.addBox(halfBody+knuckleLen*0.25, ky, 0, knuckleLen*0.65, H*0.11, knuckleR*1.8)
		primary.addCylinderY(pinX, ky, 0, knuckleR, H*0.11, 12)
	}
	// Vertical steel locking pin passing through +X knuckles with top ring handle.
	pinR := knuckleR * 0.44
	galv.addCylinderY(pinX, H*0.54, 0, pinR, H*0.56, 12)
	galv.addCylinderY(pinX, H*0.84, 0, pinR*1.75, 0.022, 12)
	capPoly.addBox(pinX, H*0.86, 0, pinR*3.4, 0.018, pinR*1.2)

	// -X end: three staggered female clevis knuckles ready to mate with an adjacent barrier.
	femaleX := -halfBody - knuckleLen*0.58
	for _, yFrac := range []float64{0.22, 0.54, 0.84} {
		ky := H * yFrac
		primary.addBox(-halfBody-knuckleLen*0.25, ky, 0, knuckleLen*0.65, H*0.095, knuckleR*1.8)
		primary.addCylinderY(femaleX, ky, 0, knuckleR, H*0.095, 12)
		dark.addCylinderY(femaleX, ky, 0, pinR*0.95, H*0.098, 10) // pin bore visual
	}

	// Top amber flashing warning beacon lights (twin barricade lamps near ends).
	beaconOffset := bodyLen * 0.34
	mrdbbAddWarningBeacon(b, -beaconOffset, H, 0, 1.0, opts.Lit)
	mrdbbAddWarningBeacon(b, beaconOffset, H, 0, 1.0, opts.Lit)
}

// =============================================================================
// Style 2: Sawhorse — Striped Timber & Galvanized A-Frame Roadblock
// =============================================================================

func mrdbbBuildSawhorse(b *mrdbbBuilder, opts mrdbbOptions) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	galv := b.sub(mrdbbSlotGalvanized)
	dark := b.sub(mrdbbSlotDarkMetal)
	timber := b.sub(mrdbbSlotTimber)
	secondary := b.sub(mrdbbSlotSecondary)
	capPoly := b.sub(mrdbbSlotCapPolymer)

	// Two galvanized A-frame trestle legs inset from the board ends.
	legX := L * 0.34
	footHalfZ := D * 0.46
	apexY := H * 0.94
	legThickX := math.Min(0.042, L*0.025)
	legThickZ := math.Min(0.038, D*0.075)
	legLen := math.Hypot(footHalfZ, apexY)
	legAngle := math.Atan2(footHalfZ, apexY) // tilt from vertical

	for _, sideX := range []float64{-1, 1} {
		lx := sideX * legX
		for _, sideZ := range []float64{-1, 1} {
			// Angled galvanized steel channel leg.
			midY := apexY * 0.5
			midZ := sideZ * footHalfZ * 0.5
			galv.addRotatedBoxX(lx, midY, midZ, legThickX, legLen, legThickZ, -sideZ*legAngle)

			// Non-slip black rubber foot pad grounded at y = 0.
			dark.addBox(lx, 0.018, sideZ*footHalfZ, legThickX*1.45, 0.036, legThickZ*1.85)
		}

		// Top A-frame apex hinge clevis bracket and pivot bolt.
		galv.addBox(lx, apexY+0.014, 0, legThickX*1.65, 0.065, legThickZ*2.2)
		dark.addCylinderX(lx, apexY+0.016, 0, 0.014, legThickX*2.0, 10)

		// Mid-height folding spreader cross-brace connecting front and rear legs.
		braceY := H * 0.34
		braceSpanZ := footHalfZ * 2.0 * (1.0 - braceY/apexY)
		galv.addBox(lx, braceY, 0, legThickX*0.75, 0.026, braceSpanZ+0.02)
		// Hinge pin at center of folding spreader.
		dark.addCylinderX(lx, braceY, 0, 0.010, legThickX*1.2, 8)

		// Outer interlocking chain-link / barrier-tape eye loop on each A-frame.
		eyeX := lx + sideX*(legThickX*0.85)
		galv.addCylinderZ(eyeX, H*0.64, 0, 0.022, 0.016, 10)
		dark.addCylinderZ(eyeX, H*0.64, 0, 0.012, 0.019, 8)
	}

	// Lower horizontal galvanized ballast / sandbag stabilizer crossbar connecting the two A-frames.
	stabY := H * 0.24
	stabZ := footHalfZ * (1.0 - stabY/apexY)
	for _, sideZ := range []float64{-1, 1} {
		galv.addCylinderX(0, stabY, sideZ*stabZ, 0.016, legX*2.0+0.04, 10)
	}

	// Upper main striped timber barricade plank (mounted on +Z and -Z faces, or double-sided plank).
	upperY := H * 0.78
	upperH := H * 0.23
	boardThick := 0.042
	timber.addBox(0, upperY, 0, L, upperH, boardThick)

	// Reflective white sheeting + hazard chevron stripes on both +Z and -Z faces of the upper plank.
	for _, sideZ := range []float64{-1, 1} {
		zFace := sideZ * (boardThick*0.5 + 0.004)
		secondary.addBox(0, upperY, zFace, L*0.97, upperH*0.90, 0.006)
		mrdbbAddChevronStripes(b, 0, upperY, sideZ*(boardThick*0.5+0.009), L*0.94, upperH*0.86, 0.005, 0, sideZ, 9)
	}

	// Lower secondary striped timber rail board.
	lowerY := H * 0.47
	lowerH := H * 0.14
	timber.addBox(0, lowerY, 0, L*0.94, lowerH, boardThick*0.88)
	for _, sideZ := range []float64{-1, 1} {
		zFace := sideZ * (boardThick*0.44 + 0.004)
		secondary.addBox(0, lowerY, zFace, L*0.91, lowerH*0.86, 0.006)
		mrdbbAddChevronStripes(b, 0, lowerY, sideZ*(boardThick*0.44+0.009), L*0.88, lowerH*0.82, 0.005, 0, sideZ, 7)
	}

	// Galvanized U-brackets and carriage bolt heads clamping both boards to the A-frame legs.
	for _, sideX := range []float64{-1, 1} {
		lx := sideX * legX
		for _, by := range []float64{upperY, lowerY} {
			galv.addBox(lx, by, 0, legThickX*1.35, 0.048, boardThick+0.024)
			for _, sideZ := range []float64{-1, 1} {
				capPoly.addCylinderZ(lx, by, sideZ*(boardThick*0.5+0.016), 0.011, 0.012, 6)
			}
		}
	}

	// Protective black polymer end-cap bumpers on the upper timber board.
	for _, sideX := range []float64{-1, 1} {
		capPoly.addBox(sideX*(L*0.5+0.008), upperY, 0, 0.018, upperH+0.008, boardThick+0.008)
	}

	// Top amber flashing warning beacon lights mounted on the upper barricade plank.
	beaconBaseY := upperY + upperH*0.5
	mrdbbAddWarningBeacon(b, -L*0.36, beaconBaseY, 0, 0.92, opts.Lit)
	mrdbbAddWarningBeacon(b, L*0.36, beaconBaseY, 0, 0.92, opts.Lit)
}

// =============================================================================
// Style 3: Boomgate — Automatic Boom-Arm Security Checkpoint Gate Barrier
// =============================================================================

func mrdbbBuildBoomgate(b *mrdbbBuilder, opts mrdbbOptions) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	primary := b.sub(mrdbbSlotPrimary)
	secondary := b.sub(mrdbbSlotSecondary)
	chevron := b.sub(mrdbbSlotChevronAccent)
	galv := b.sub(mrdbbSlotGalvanized)
	dark := b.sub(mrdbbSlotDarkMetal)
	capPoly := b.sub(mrdbbSlotCapPolymer)
	redLED := b.sub(mrdbbSlotRedLED)
	greenLED := b.sub(mrdbbSlotGreenLED)

	// Motor housing pedestal cabinet on the -X end.
	cabW := math.Min(0.42, math.Max(0.28, L*0.14))
	cabD := math.Min(0.44, math.Max(0.28, D*0.80))
	cabH := H
	cabX := -L*0.5 + cabW*0.5

	// Heavy bolted dark steel anchor baseplate grounded at y = 0.
	baseH := 0.035
	dark.addBox(cabX, baseH*0.5, 0, cabW+0.08, baseH, cabD+0.08)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			galv.addCylinderY(cabX+sx*(cabW*0.5+0.02), baseH+0.014, sz*(cabD*0.5+0.02), 0.014, 0.028, 6)
		}
	}

	// Main powder-coated steel cabinet column.
	bodyH := cabH - baseH - 0.06
	bodyMidY := baseH + bodyH*0.5
	primary.addBox(cabX, bodyMidY, 0, cabW, bodyH, cabD)

	// Beveled overhanging dark metal roof cap.
	capY := cabH - 0.03
	dark.addBox(cabX, capY, 0, cabW+0.03, 0.06, cabD+0.03)
	primary.addBox(cabX, cabH+0.008, 0, cabW-0.02, 0.018, cabD-0.02)

	// Front (+Z) service door seam, lock cylinder, handle, and cooling louver vents.
	doorZ := cabD*0.5 + 0.006
	dark.addBox(cabX, bodyMidY-0.02, doorZ, cabW*0.82, bodyH*0.76, 0.008)
	primary.addBox(cabX, bodyMidY-0.02, doorZ+0.004, cabW*0.76, bodyH*0.72, 0.008)
	// Lock handle on right side of service door.
	galv.addBox(cabX+cabW*0.28, bodyMidY+0.04, doorZ+0.016, 0.024, 0.075, 0.018)
	// Louvered cooling vents near bottom of door.
	for i := 0; i < 4; i++ {
		vy := baseH + 0.12 + float64(i)*0.032
		dark.addBox(cabX, vy, doorZ+0.011, cabW*0.58, 0.012, 0.008)
	}

	// Traffic status LED indicator housing (red stop + green pass LEDs) on +Z cabinet face.
	ledPanelY := cabH - 0.16
	dark.addBox(cabX, ledPanelY, doorZ+0.008, cabW*0.64, 0.09, 0.018)
	redLED.addCylinderZ(cabX-cabW*0.14, ledPanelY, doorZ+0.019, 0.022, 0.012, 12)
	greenLED.addCylinderZ(cabX+cabW*0.14, ledPanelY, doorZ+0.019, 0.022, 0.012, 12)

	// Reflective hazard band on the -X side of the pedestal cabinet.
	secondary.addBox(cabX-cabW*0.5-0.005, bodyMidY+0.12, 0, 0.008, 0.12, cabD*0.86)
	chevron.addBox(cabX-cabW*0.5-0.008, bodyMidY+0.12, 0, 0.006, 0.055, cabD*0.84)

	// Top amber warning beacon mounted on the cabinet roof.
	mrdbbAddWarningBeacon(b, cabX, cabH+0.017, 0, 0.95, opts.Lit)

	// ---- Rotating Pivot Hub & Articulated Boom Arm ----
	pivotX := cabX
	pivotY := cabH * 0.78
	pivotZ := cabD*0.5 + 0.055
	// Lift angle: 0.0 -> 0 deg (horizontal), 1.0 -> 82 deg (vertical raised).
	liftAngle := opts.Open * (82.0 * math.Pi / 180.0)

	// Drive shaft emerging from +Z face of cabinet.
	galv.addCylinderZ(pivotX, pivotY, cabD*0.5+0.028, 0.044, 0.064, 14)

	// Helper to place a box in boom-local coordinates (lx along arm from pivot, ly perpendicular up, lz along Z)
	// rotated around Z by liftAngle at (pivotX, pivotY, pivotZ).
	addBoomBox := func(sub *mrdbbSubmesh, lx, ly, lz, sx, sy, sz float64) {
		cosA := math.Cos(liftAngle)
		sinA := math.Sin(liftAngle)
		wx := pivotX + lx*cosA - ly*sinA
		wy := pivotY + lx*sinA + ly*cosA
		wz := pivotZ + lz
		sub.addRotatedBoxZ(wx, wy, wz, sx, sy, sz, liftAngle)
	}

	// Galvanized clamping hub plates and hex flange bolts around the pivot.
	addBoomBox(galv, 0.06, 0, 0, 0.24, 0.12, 0.065)
	for _, bx := range []float64{-0.02, 0.12} {
		for _, by := range []float64{-0.032, 0.032} {
			addBoomBox(dark, bx, by, 0.036, 0.018, 0.018, 0.016)
		}
	}

	// Counterweight rod & stacked cast-iron weight disks extending behind the pivot (-lx).
	cwLen := math.Min(0.32, cabW*0.85)
	addBoomBox(galv, -cwLen*0.5, 0, 0, cwLen, 0.036, 0.036)
	addBoomBox(dark, -cwLen*0.82, 0, 0, 0.11, 0.12, 0.11)

	// Main striped aluminum boom pole spanning from pivot to +X end.
	armLen := math.Max(0.45, L-cabW*0.55)
	armH := 0.082
	armD := 0.044
	segCount := int(math.Max(6, math.Round(armLen/0.24)))
	segLen := armLen / float64(segCount)
	for i := 0; i < segCount; i++ {
		lx := (float64(i) + 0.5) * segLen
		if i%2 == 0 {
			addBoomBox(secondary, lx, 0, 0, segLen+0.001, armH, armD)
		} else {
			addBoomBox(chevron, lx, 0, 0, segLen+0.001, armH, armD)
		}
	}

	// Underside protective black rubber bumper strip along the boom pole.
	addBoomBox(capPoly, armLen*0.5, -armH*0.5-0.010, 0, armLen*0.96, 0.020, armD*0.78)

	// Hanging reflective STOP/caution sign plate suspended midway along the boom arm.
	signX := armLen * 0.46
	addBoomBox(galv, signX-0.09, -armH*0.5-0.028, 0, 0.014, 0.045, 0.014)
	addBoomBox(galv, signX+0.09, -armH*0.5-0.028, 0, 0.014, 0.045, 0.014)
	addBoomBox(chevron, signX, -armH*0.5-0.11, 0, 0.28, 0.13, 0.012)
	addBoomBox(secondary, signX, -armH*0.5-0.11, 0.008, 0.23, 0.085, 0.006)
	addBoomBox(secondary, signX, -armH*0.5-0.11, -0.008, 0.23, 0.085, 0.006)

	// Boom tip end-cap + tip red warning LED beacon.
	addBoomBox(capPoly, armLen+0.018, 0, 0, 0.036, armH+0.006, armD+0.006)
	addBoomBox(redLED, armLen+0.042, 0, 0, 0.026, 0.048, 0.038)

	// Far-end grounded boom rest fork catch post on +X side.
	restX := pivotX + armLen*0.86
	restH := pivotY - armH*0.5 - 0.018
	if restH > 0.15 {
		// Base flange grounded at y = 0.
		dark.addBox(restX, 0.014, pivotZ, 0.16, 0.028, 0.16)
		// Vertical galvanized catch post.
		galv.addBox(restX, restH*0.5, pivotZ, 0.068, restH, 0.068)
		// Reflective hazard collar near top of catch post.
		secondary.addBox(restX, restH*0.76, pivotZ, 0.074, 0.09, 0.074)
		chevron.addBox(restX, restH*0.76, pivotZ, 0.076, 0.036, 0.076)
		// Rubber-lined Y-fork cradle at top of catch post.
		capPoly.addBox(restX, restH+0.012, pivotZ, 0.085, 0.024, 0.11)
		capPoly.addBox(restX, restH+0.062, pivotZ-0.044, 0.085, 0.095, 0.022)
		capPoly.addBox(restX, restH+0.062, pivotZ+0.044, 0.085, 0.095, 0.022)
	}
}

// =============================================================================
// Shared Sub-Assemblies: Chevrons & Top Amber Warning Beacons
// =============================================================================

func mrdbbAddChevronStripes(b *mrdbbBuilder, cx, cy, cz, spanX, heightY, thickZ, pitchX, sideZ float64, count int) {
	if count < 2 || spanX <= 0 || heightY <= 0 {
		return
	}
	chevron := b.sub(mrdbbSlotChevronAccent)
	step := spanX / float64(count)
	stripeW := step * 0.48
	// Diagonal chevron bars tilted 28 degrees in the panel plane.
	skew := heightY * 0.36
	halfH := heightY * 0.5
	cosP := math.Cos(pitchX)
	sinP := math.Sin(pitchX)

	// Build each angled parallelogram strip directly as a thin extruded quad slab.
	for i := 0; i < count; i++ {
		if i%2 != 0 {
			continue
		}
		x0 := cx - spanX*0.5 + float64(i)*step + (step-stripeW)*0.5
		x1 := x0 + stripeW
		dir := 1.0
		if sideZ < 0 {
			dir = -1.0
		}
		// Local corners in (x, dy) before pitchX rotation around panel center (cy, cz).
		bx0 := math.Max(cx-spanX*0.5, x0-skew*0.5*dir)
		bx1 := math.Min(cx+spanX*0.5, x1-skew*0.5*dir)
		tx0 := math.Max(cx-spanX*0.5, x0+skew*0.5*dir)
		tx1 := math.Min(cx+spanX*0.5, x1+skew*0.5*dir)
		if bx1 <= bx0+1e-4 || tx1 <= tx0+1e-4 {
			continue
		}

		pt := func(x, dy, dz float64) [3]float64 {
			wy := cy + dy*cosP - dz*sinP
			wz := cz + dy*sinP + dz*cosP
			return [3]float64{x, wy, wz}
		}

		hz := thickZ * 0.5
		// Front face (+Z local) and back face (-Z local) + 4 thin edges.
		f0 := pt(bx0, -halfH, hz)
		f1 := pt(bx1, -halfH, hz)
		f2 := pt(tx1, halfH, hz)
		f3 := pt(tx0, halfH, hz)

		b0 := pt(bx0, -halfH, -hz)
		b1 := pt(bx1, -halfH, -hz)
		b2 := pt(tx1, halfH, -hz)
		b3 := pt(tx0, halfH, -hz)

		chevron.addQuad(f0, f1, f2, f3)
		chevron.addQuad(b1, b0, b3, b2)
		chevron.addQuad(b0, f0, f3, b3)
		chevron.addQuad(f1, b1, b2, f2)
		chevron.addQuad(f3, f2, b2, b3)
		chevron.addQuad(b0, b1, f1, f0)
	}
}

// mrdbbAddWarningBeacon places a barricade-mounted amber flashing warning lamp
// with galvanized L-bracket, dark battery box, ribbed amber dome lens, and glare hood.
func mrdbbAddWarningBeacon(b *mrdbbBuilder, x, baseY, z, scale float64, _ bool) {
	galv := b.sub(mrdbbSlotGalvanized)
	dark := b.sub(mrdbbSlotDarkMetal)
	amber := b.sub(mrdbbSlotAmberBeacon)

	// Galvanized mounting bracket foot.
	galv.addBox(x, baseY+0.010*scale, z, 0.095*scale, 0.020*scale, 0.070*scale)
	// Black weatherproof battery case.
	boxH := 0.072 * scale
	boxY := baseY + 0.020*scale + boxH*0.5
	dark.addBox(x, boxY, z, 0.115*scale, boxH, 0.068*scale)
	// Hex mounting bolt on side.
	galv.addCylinderZ(x, boxY, z, 0.011*scale, 0.082*scale, 6)

	// Amber Fresnel beacon lens dome + top cap ring.
	lensBaseY := baseY + 0.020*scale + boxH
	lensH := 0.082 * scale
	lensR := 0.044 * scale
	amber.addCylinderY(x, lensBaseY+lensH*0.5, z, lensR, lensH, 14)
	// Slightly tapered domed crown on top of the lens.
	amber.addTruncatedConeY(x, lensBaseY+lensH+0.012*scale, z, lensR, lensR*0.58, 0.024*scale, 14)

	// Protective dark collar ring & small top glare visor.
	dark.addCylinderY(x, lensBaseY+0.008*scale, z, lensR*1.12, 0.016*scale, 14)
	// Subtle random rib orientation from PRNG so seed influences beacon detail deterministically.
	ribAng := b.rng.float64() * math.Pi * 0.5
	for i := 0; i < 4; i++ {
		ang := ribAng + float64(i)*math.Pi*0.5
		rx := x + math.Cos(ang)*(lensR*1.03)
		rz := z + math.Sin(ang)*(lensR*1.03)
		dark.addBox(rx, lensBaseY+lensH*0.5, rz, 0.008*scale, lensH*0.92, 0.008*scale)
	}
}

// =============================================================================
// Procedural Mesh Primitives
// =============================================================================

func (s *mrdbbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrdbbNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrdbbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrdbbSubmesh) addQuad(p0, p1, p2, p3 [3]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
	nx, ny, nz := mrdbbCross3(ux, uy, uz, vx, vy, vz)
	nx, ny, nz = mrdbbNormalize3(nx, ny, nz)
	i0 := s.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := s.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := s.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mrdbbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}) // +Z
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}) // -Z
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}) // +X
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}) // -X
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}) // +Y
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}) // -Y
}

func (s *mrdbbSubmesh) addRotatedBoxX(cx, cy, cz, sx, sy, sz, angleX float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosA, sinA := math.Cos(angleX), math.Sin(angleX)
	pt := func(lx, ly, lz float64) [3]float64 {
		ry := ly*cosA - lz*sinA
		rz := ly*sinA + lz*cosA
		return [3]float64{cx + lx, cy + ry, cz + rz}
	}
	s.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	s.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
	s.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	s.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	s.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	s.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
}

func (s *mrdbbSubmesh) addRotatedBoxZ(cx, cy, cz, sx, sy, sz, angleZ float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosA, sinA := math.Cos(angleZ), math.Sin(angleZ)
	pt := func(lx, ly, lz float64) [3]float64 {
		rx := lx*cosA - ly*sinA
		ry := lx*sinA + ly*cosA
		return [3]float64{cx + rx, cy + ry, cz + lz}
	}
	s.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	s.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
	s.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	s.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	s.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	s.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
}

// addExtrudedProfileX extrudes a convex/star-convex 2D (z, y) polygon along X from x0 to x1.
func (s *mrdbbSubmesh) addExtrudedProfileX(x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}
	// Centroid for fan triangulation of the two end caps.
	var cz, cy float64
	for _, p := range profile {
		cz += p[0]
		cy += p[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	// Side walls along X.
	for i := 0; i < n; i++ {
		p0 := profile[i]
		p1 := profile[(i+1)%n]
		s.addQuad(
			[3]float64{x0, p0[1], p0[0]},
			[3]float64{x1, p0[1], p0[0]},
			[3]float64{x1, p1[1], p1[0]},
			[3]float64{x0, p1[1], p1[0]},
		)
	}

	// +X end cap (normal +X).
	c1 := s.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	ring1 := make([]uint32, n)
	for i, p := range profile {
		ring1[i] = s.addVertex(x1, p[1], p[0], 1, 0, 0, 0.5+p[0], 0.5+p[1])
	}
	for i := 0; i < n; i++ {
		s.addTri(c1, ring1[(i+1)%n], ring1[i])
	}

	// -X end cap (normal -X).
	c0 := s.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	ring0 := make([]uint32, n)
	for i, p := range profile {
		ring0[i] = s.addVertex(x0, p[1], p[0], -1, 0, 0, 0.5+p[0], 0.5+p[1])
	}
	for i := 0; i < n; i++ {
		s.addTri(c0, ring0[i], ring0[(i+1)%n])
	}
}

func (s *mrdbbSubmesh) addCylinderX(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	hx := length * 0.5
	x0, x1 := cx-hx, cx+hx

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ny, nz := math.Cos(ang), math.Sin(ang)
		py, pz := cy+ny*radius, cz+nz*radius
		ring0[i] = s.addVertex(x0, py, pz, 0, ny, nz, u, 0)
		ring1[i] = s.addVertex(x1, py, pz, 0, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	c1 := s.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cyOff, czOff := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(x1, cy+cyOff*radius, cz+czOff*radius, 1, 0, 0, 0.5+0.5*cyOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i], cap1[i+1])
	}

	c0 := s.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cyOff, czOff := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(x0, cy+cyOff*radius, cz+czOff*radius, -1, 0, 0, 0.5+0.5*cyOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i+1], cap0[i])
	}
}

func (s *mrdbbSubmesh) addCylinderY(cx, cy, cz, radius, height float64, segs int) {
	s.addTruncatedConeY(cx, cy, cz, radius, radius, height, segs)
}

func (s *mrdbbSubmesh) addTruncatedConeY(cx, cy, cz, bottomR, topR, height float64, segs int) {
	if bottomR <= 0 || topR <= 0 || height <= 0 || segs < 3 {
		return
	}
	hy := height * 0.5
	y0, y1 := cy-hy, cy+hy
	slopeY := (bottomR - topR) / height

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mrdbbNormalize3(ca, slopeY, sa)
		ring0[i] = s.addVertex(cx+ca*bottomR, y0, cz+sa*bottomR, nx, ny, nz, u, 0)
		ring1[i] = s.addVertex(cx+ca*topR, y1, cz+sa*topR, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
		s.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	c1 := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(cx+ca*topR, y1, cz+sa*topR, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i+1], cap1[i])
	}

	c0 := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(cx+ca*bottomR, y0, cz+sa*bottomR, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i], cap0[i+1])
	}
}

func (s *mrdbbSubmesh) addCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	hz := length * 0.5
	z0, z1 := cz-hz, cz+hz

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		nx, ny := math.Cos(ang), math.Sin(ang)
		px, py := cx+nx*radius, cy+ny*radius
		ring0[i] = s.addVertex(px, py, z0, nx, ny, 0, u, 0)
		ring1[i] = s.addVertex(px, py, z1, nx, ny, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	c1 := s.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, cyOff := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(cx+cxOff*radius, cy+cyOff*radius, z1, 0, 0, 1, 0.5+0.5*cxOff, 0.5+0.5*cyOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i], cap1[i+1])
	}

	c0 := s.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, cyOff := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(cx+cxOff*radius, cy+cyOff*radius, z0, 0, 0, -1, 0.5+0.5*cxOff, 0.5+0.5*cyOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i+1], cap0[i])
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Utilities
// =============================================================================

func mrdbbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mrdbbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrdbbSRGBToLinear(c float64) float64 {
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

func mrdbbHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mrdbbSRGBToLinear(float64(r) / 255.0),
		mrdbbSRGBToLinear(float64(g) / 255.0),
		mrdbbSRGBToLinear(float64(b) / 255.0),
	}
}

func mrdbbScaleRGB(c [3]float64, factor float64) [3]float64 {
	return [3]float64{c[0] * factor, c[1] * factor, c[2] * factor}
}

func mrdbbClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrdbbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrdbbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrdbbCleanZero(v[0]), mrdbbCleanZero(v[1]), mrdbbCleanZero(v[2])}
}

type mrdbbRNG struct {
	state uint64
}

func mrdbbNewRNG(seed int64) *mrdbbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrdbbRNG{state: s}
}

func (r *mrdbbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrdbbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mrdbbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshroadbarrier-*.tmp")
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
