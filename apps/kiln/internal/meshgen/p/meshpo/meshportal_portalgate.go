package meshpo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mpgtDefaultStyle    = "arcane"
	mpgtDefaultWidth    = 5.6
	mpgtDefaultDepth    = 3.2
	mpgtDefaultHeight   = 6.4
	mpgtDefaultActive   = true
	mpgtDefaultSteps    = true
	mpgtDefaultChevrons = 7
	mpgtDefaultSeed     = int64(1)

	mpgtMinChevrons = 3
	mpgtMaxChevrons = 12
)

// mpgtCommand builds the arcane-gate, demonic and waygate styles of kiln gen mesh portal, the models kiln gen mesh portalgate made before it was merged into portal.
var mpgtCommand = &clikit.Command{
	Name:   "meshportal",
	Define: mpgtDefine,
}

type mpgtOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Active   bool
	Steps    bool
	Chevrons int
	Seed     int64
}

type mpgtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Active    bool       `json:"active"`
	Steps     bool       `json:"steps"`
	Chevrons  int        `json:"chevrons"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpgtResult struct {
	clikit.Result
	mpgtReport
}

func mpgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		active   bool
		steps    bool
		chevrons int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpgtDefaultStyle, "portal gate `style`: arcane, demonic, or waygate")
	fs.Float64Var(&width, "width", mpgtDefaultWidth, "overall gate `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mpgtDefaultDepth, "overall dais `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mpgtDefaultHeight, "overall gate `height` in meters (> 0)")
	fs.BoolVar(&active, "active", mpgtDefaultActive, "include swirling translucent emissive portal vortex membrane")
	fs.BoolVar(&steps, "steps", mpgtDefaultSteps, "include stepped dais or plinth base")
	fs.IntVar(&chevrons, "chevrons", mpgtDefaultChevrons, "number of glowing rune keystones or crystals around the arch (3..12)")
	fs.Int64Var(&seed, "seed", mpgtDefaultSeed, "deterministic PRNG `seed` for organic stone, shards, and crystal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh portal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh portal needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "arcane", "demonic", "waygate":
		default:
			return clikit.Usagef("-style must be arcane, demonic, or waygate, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if chevrons < mpgtMinChevrons || chevrons > mpgtMaxChevrons {
			return clikit.Usagef("-chevrons must be in [%d, %d], got %d", mpgtMinChevrons, mpgtMaxChevrons, chevrons)
		}

		opts := mpgtOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Active:   active,
			Steps:    steps,
			Chevrons: chevrons,
			Seed:     seed,
		}

		rep, err := mpgtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpgtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshportal"},
			mpgtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, active=%t, steps=%t, chevrons=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Active, rep.Steps, rep.Chevrons, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Material palette and top-level builder
// -----------------------------------------------------------------------------

type mpgtMatSpec struct {
	name        string
	color       [3]float64 // linear RGB
	alpha       float32
	roughness   float32
	metallic    float32
	emissive    [3]float64 // linear RGB
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mpgtBuckets struct {
	stone  *mpgtSubmesh
	dais   *mpgtSubmesh
	trim   *mpgtSubmesh
	rune   *mpgtSubmesh
	vortex *mpgtSubmesh
	accent *mpgtSubmesh
}

func mpgtNewBuckets() *mpgtBuckets {
	return &mpgtBuckets{
		stone:  &mpgtSubmesh{},
		dais:   &mpgtSubmesh{},
		trim:   &mpgtSubmesh{},
		rune:   &mpgtSubmesh{},
		vortex: &mpgtSubmesh{},
		accent: &mpgtSubmesh{},
	}
}

func mpgtPalette(style string) [6]mpgtMatSpec {
	switch style {
	case "demonic":
		return [6]mpgtMatSpec{
			{
				name:      "portalgate_obsidian_stone",
				color:     mpgtSRGBHex(0x1b, 0x18, 0x1e),
				alpha:     1.0,
				roughness: 0.42,
				metallic:  0.18,
			},
			{
				name:      "portalgate_basalt_steps",
				color:     mpgtSRGBHex(0x28, 0x24, 0x2a),
				alpha:     1.0,
				roughness: 0.78,
				metallic:  0.08,
			},
			{
				name:      "portalgate_blackened_iron",
				color:     mpgtSRGBHex(0x3a, 0x2e, 0x2b),
				alpha:     1.0,
				roughness: 0.46,
				metallic:  0.84,
			},
			{
				name:      "portalgate_magma_runes",
				color:     mpgtSRGBHex(0xff, 0x58, 0x18),
				alpha:     1.0,
				roughness: 0.25,
				metallic:  0.05,
				emissive:  mpgtScaleRGB(mpgtSRGBHex(0xff, 0x45, 0x10), 2.4),
			},
			{
				name:        "portalgate_hellrift_vortex",
				color:       mpgtSRGBHex(0xf2, 0x38, 0x14),
				alpha:       0.66,
				roughness:   0.18,
				metallic:    0.0,
				emissive:    mpgtScaleRGB(mpgtSRGBHex(0xff, 0x62, 0x1a), 1.9),
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			{
				name:      "portalgate_ember_shards",
				color:     mpgtSRGBHex(0x52, 0x1d, 0x14),
				alpha:     1.0,
				roughness: 0.36,
				metallic:  0.15,
				emissive:  mpgtScaleRGB(mpgtSRGBHex(0xd9, 0x3b, 0x0e), 0.9),
			},
		}
	case "waygate":
		return [6]mpgtMatSpec{
			{
				name:      "portalgate_waystone_granite",
				color:     mpgtSRGBHex(0x6e, 0x72, 0x6b),
				alpha:     1.0,
				roughness: 0.86,
				metallic:  0.04,
			},
			{
				name:      "portalgate_flagstone_plinth",
				color:     mpgtSRGBHex(0x54, 0x58, 0x50),
				alpha:     1.0,
				roughness: 0.88,
				metallic:  0.03,
			},
			{
				name:      "portalgate_carved_bronze",
				color:     mpgtSRGBHex(0x8c, 0x6e, 0x3c),
				alpha:     1.0,
				roughness: 0.38,
				metallic:  0.86,
			},
			{
				name:      "portalgate_leyline_crystals",
				color:     mpgtSRGBHex(0x28, 0xe0, 0x88),
				alpha:     1.0,
				roughness: 0.16,
				metallic:  0.08,
				emissive:  mpgtScaleRGB(mpgtSRGBHex(0x1e, 0xd4, 0x78), 2.1),
			},
			{
				name:        "portalgate_waygate_vortex",
				color:       mpgtSRGBHex(0x22, 0xc8, 0x8c),
				alpha:       0.60,
				roughness:   0.14,
				metallic:    0.0,
				emissive:    mpgtScaleRGB(mpgtSRGBHex(0x26, 0xe8, 0x9c), 1.6),
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			{
				name:      "portalgate_druidic_moss",
				color:     mpgtSRGBHex(0x3b, 0x5e, 0x2f),
				alpha:     1.0,
				roughness: 0.92,
				metallic:  0.02,
			},
		}
	default: // arcane
		return [6]mpgtMatSpec{
			{
				name:      "portalgate_carved_granite",
				color:     mpgtSRGBHex(0x5a, 0x60, 0x6d),
				alpha:     1.0,
				roughness: 0.78,
				metallic:  0.06,
			},
			{
				name:      "portalgate_temple_slate",
				color:     mpgtSRGBHex(0x3e, 0x43, 0x50),
				alpha:     1.0,
				roughness: 0.82,
				metallic:  0.05,
			},
			{
				name:      "portalgate_aged_gold_bronze",
				color:     mpgtSRGBHex(0xb8, 0x93, 0x48),
				alpha:     1.0,
				roughness: 0.34,
				metallic:  0.88,
			},
			{
				name:      "portalgate_arcane_runes",
				color:     mpgtSRGBHex(0x4a, 0xd8, 0xff),
				alpha:     1.0,
				roughness: 0.15,
				metallic:  0.10,
				emissive:  mpgtScaleRGB(mpgtSRGBHex(0x5a, 0xc4, 0xff), 2.3),
			},
			{
				name:        "portalgate_arcane_vortex",
				color:       mpgtSRGBHex(0x6b, 0x48, 0xf2),
				alpha:       0.62,
				roughness:   0.12,
				metallic:    0.0,
				emissive:    mpgtScaleRGB(mpgtSRGBHex(0x5c, 0x76, 0xff), 1.8),
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			{
				name:      "portalgate_brazier_crystal",
				color:     mpgtSRGBHex(0x9a, 0x5e, 0xff),
				alpha:     1.0,
				roughness: 0.18,
				metallic:  0.08,
				emissive:  mpgtScaleRGB(mpgtSRGBHex(0x88, 0x4a, 0xff), 1.5),
			},
		}
	}
}

func mpgtBuild(opts mpgtOptions) (*scenemodel.Built, mpgtReport, error) {
	b := mpgtNewBuckets()
	rng := mpgtNewRNG(opts.Seed)

	switch opts.Style {
	case "arcane":
		mpgtBuildArcane(opts, rng, b)
	case "demonic":
		mpgtBuildDemonic(opts, rng, b)
	case "waygate":
		mpgtBuildWaygate(opts, rng, b)
	default:
		return nil, mpgtReport{}, fmt.Errorf("gen mesh portal: unsupported style %q", opts.Style)
	}

	allBuckets := []*mpgtSubmesh{b.stone, b.dais, b.trim, b.rune, b.vortex, b.accent}
	mpgtFitAndGround(allBuckets, opts.Width, opts.Height, opts.Depth)

	pal := mpgtPalette(opts.Style)
	entries := []struct {
		mesh *mpgtSubmesh
		spec mpgtMatSpec
	}{
		{mesh: b.stone, spec: pal[0]},
		{mesh: b.dais, spec: pal[1]},
		{mesh: b.trim, spec: pal[2]},
		{mesh: b.rune, spec: pal[3]},
		{mesh: b.vortex, spec: pal[4]},
		{mesh: b.accent, spec: pal[5]},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(e.spec.color[0]),
				Y: float32(e.spec.color[1]),
				Z: float32(e.spec.color[2]),
				W: e.spec.alpha,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(e.spec.emissive[0]),
				Y: float32(e.spec.emissive[1]),
				Z: float32(e.spec.emissive[2]),
			},
			AlphaMode:   e.spec.alphaMode,
			DoubleSided: e.spec.doubleSided || e.spec.name == "portalgate_obsidian_stone",
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("portalgate")
	if err := root.AddChild(node); err != nil {
		return nil, mpgtReport{}, fmt.Errorf("gen mesh portal: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"portalgate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "portalgate",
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

	rep := mpgtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Active:    opts.Active,
		Steps:     opts.Steps,
		Chevrons:  opts.Chevrons,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mpgtCleanVec3(bMin),
		BoundsMax: mpgtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpgtWriteGLB(outPath string, opts mpgtOptions) (mpgtReport, error) {
	built, rep, err := mpgtBuild(opts)
	if err != nil {
		return mpgtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpgtReport{}, fmt.Errorf("gen mesh portal: export glb: %w", err)
	}
	if err := mpgtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpgtReport{}, fmt.Errorf("gen mesh portal: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Arcane — Monumental Carved Stone Circular Stargate Arch
// -----------------------------------------------------------------------------

func mpgtBuildArcane(opts mpgtOptions, rng *mpgtRNG, b *mpgtBuckets) {
	daisTop := 0.0
	if opts.Steps {
		// Three-tier stepped temple dais with front/back approach stairs.
		daisTop = 0.66
		tiers := []struct {
			w, d, h, y float64
		}{
			{5.6, 3.2, 0.22, 0.00},
			{4.9, 2.55, 0.22, 0.22},
			{4.2, 1.95, 0.22, 0.44},
		}
		for _, t := range tiers {
			mpgtAddOctagonalSlab(b.dais, 0, t.y, 0, t.w*0.5, t.d*0.5, t.h, 0.22)
		}
		// Front and back central approach steps with flanking carved curbs.
		for _, dir := range []float64{-1.0, 1.0} {
			mpgtAddBox(b.dais, 0, 0.11, dir*1.48, 2.1, 0.22, 0.42)
			mpgtAddBox(b.dais, 0, 0.33, dir*1.20, 1.9, 0.22, 0.38)
			for _, side := range []float64{-1.0, 1.0} {
				mpgtAddBox(b.stone, side*1.12, 0.26, dir*1.32, 0.24, 0.52, 0.72)
				mpgtAddBox(b.trim, side*1.12, 0.54, dir*1.32, 0.28, 0.06, 0.76)
			}
		}
		// Inlaid bronze summoning circle on the top dais deck.
		mpgtAddTorusFlat(b.trim, 0, daisTop+0.015, 0, 0.85, 0.035, 32, 8)
		mpgtAddTorusFlat(b.rune, 0, daisTop+0.018, 0, 0.66, 0.018, 32, 6)
	}

	// Stargate circular ring geometry centered above the dais.
	ringR := 2.05
	ringCY := daisTop + 2.35

	// Main carved granite circular ring (outer heavy stone band + inner recessed bevel ring).
	mpgtAddRingArch(b.stone, 0, ringCY, 0, ringR, 0.36, 0.56, 48, 0, 2*math.Pi)
	mpgtAddRingArch(b.stone, 0, ringCY, 0, ringR-0.24, 0.14, 0.34, 48, 0, 2*math.Pi)

	// Concentric aged gold-bronze glyph bands on front and back ring faces.
	for _, zOff := range []float64{-0.27, 0.27} {
		mpgtAddTorusVertical(b.trim, 0, ringCY, zOff, ringR+0.02, 0.045, 48, 8)
		mpgtAddTorusVertical(b.trim, 0, ringCY, zOff, ringR-0.20, 0.032, 48, 8)
		mpgtAddTorusVertical(b.rune, 0, ringCY, zOff*1.04, ringR-0.09, 0.018, 48, 6)
	}

	// Twin carved stone anchor buttresses seating the stargate ring onto the dais.
	for _, side := range []float64{-1.0, 1.0} {
		mpgtAddTaperedBox(b.stone, side*1.58, daisTop, 0, 0.92, 0.88, 0.68, 0.66, 1.35)
		mpgtAddBox(b.trim, side*1.58, daisTop+1.35, 0, 0.74, 0.09, 0.72)
		mpgtAddBox(b.rune, side*1.58, daisTop+0.68, 0, 0.14, 0.75, 0.78)
	}

	// Glowing chevron / rune keystones arranged evenly along the upper/outer stargate rim.
	for i := 0; i < opts.Chevrons; i++ {
		// Distribute chevrons cleanly from lower-left through apex to lower-right.
		var ang float64
		if opts.Chevrons == 1 {
			ang = math.Pi * 0.5
		} else {
			t := float64(i) / float64(opts.Chevrons-1)
			ang = -0.18*math.Pi + t*1.36*math.Pi
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * (ringR + 0.18)
		cy := ringCY + sa*(ringR+0.18)

		// Stone chevron housing + bronze clasp + glowing crystal keystone.
		mpgtAddOrientedBox(b.stone, cx, cy, 0, ang, 0.42, 0.34, 0.68)
		mpgtAddOrientedBox(b.trim, cx+ca*0.04, cy+sa*0.04, 0, ang, 0.46, 0.12, 0.74)
		mpgtAddOrientedBox(b.rune, cx-ca*0.10, cy-sa*0.10, 0, ang, 0.24, 0.16, 0.72)
	}

	// Flanking runic plinths and glowing crystal braziers.
	for _, side := range []float64{-1.0, 1.0} {
		px := side * 2.45
		pz := 0.35
		plinthBase := 0.0
		if opts.Steps {
			plinthBase = 0.22
		}
		// Octagonal runic column plinth.
		mpgtAddCylinder(b.stone, px, plinthBase, pz, 0.36, 0.30, 0.18, 8, true, true)
		mpgtAddCylinder(b.stone, px, plinthBase+0.18, pz, 0.26, 0.22, 1.05, 8, true, true)
		mpgtAddCylinder(b.trim, px, plinthBase+1.23, pz, 0.24, 0.36, 0.22, 8, true, true)
		mpgtAddTorusFlat(b.trim, px, plinthBase+1.44, pz, 0.34, 0.04, 16, 8)
		// Glowing vertical rune inlay on plinth front.
		mpgtAddBox(b.rune, px, plinthBase+0.72, pz+0.23, 0.07, 0.62, 0.04)
		mpgtAddBox(b.rune, px, plinthBase+0.72, pz-0.23, 0.07, 0.62, 0.04)

		// Faceted arcane crystal cluster rising from the brazier bowl.
		brazierY := plinthBase + 1.40
		mpgtAddCrystalSpire(b.accent, px, brazierY, pz, 0.13, 0.68+rng.Range(-0.05, 0.06), 6, 0, 0)
		for k := 0; k < 3; k++ {
			ka := float64(k)*2.0*math.Pi/3.0 + rng.Range(-0.2, 0.2)
			tiltX := math.Cos(ka) * 0.28
			tiltZ := math.Sin(ka) * 0.28
			mpgtAddCrystalSpire(b.rune, px+math.Cos(ka)*0.11, brazierY-0.02, pz+math.Sin(ka)*0.11,
				0.075, 0.38+rng.Range(-0.04, 0.05), 5, tiltX, tiltZ)
		}
	}

	// Swirling translucent arcane violet/cyan vortex membrane.
	if opts.Active {
		mpgtAddVortexDisk(b.vortex, 0, ringCY, 0, ringR-0.24, ringR-0.24, 36, 10, 0.11, 3.0, opts.Seed)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Demonic — Jagged Obsidian Hell-Rift Portal Frame
// -----------------------------------------------------------------------------

func mpgtBuildDemonic(opts mpgtOptions, rng *mpgtRNG, b *mpgtBuckets) {
	daisTop := 0.0
	if opts.Steps {
		daisTop = 0.62
		// Rough angular stepped basalt terrace.
		mpgtAddOctagonalSlab(b.dais, 0, 0.00, 0, 2.75, 1.65, 0.22, 0.38)
		mpgtAddOctagonalSlab(b.dais, 0, 0.22, 0, 2.35, 1.35, 0.20, 0.34)
		mpgtAddOctagonalSlab(b.dais, 0, 0.42, 0, 1.95, 1.05, 0.20, 0.28)

		// Cracked glowing magma-vein fissure strips radiating across the steps.
		veins := [][4]float64{
			{-1.6, 0.42, 1.6, 0.42},
			{-0.9, 1.20, -0.35, 0.35},
			{0.9, 1.20, 0.35, 0.35},
			{-0.85, -1.15, -0.30, -0.35},
			{0.85, -1.15, 0.30, -0.35},
			{0.0, 1.48, 0.0, 0.65},
		}
		for _, v := range veins {
			p0 := [3]float64{v[0], daisTop + 0.012, v[1]}
			p1 := [3]float64{v[2], daisTop + 0.012, v[3]}
			mpgtAddCylinderAxis(b.rune, p0, p1, 0.045, 0.032, 5, true, true)
		}
		// Front jagged basalt stair blocks.
		for _, dir := range []float64{-1.0, 1.0} {
			mpgtAddBox(b.dais, 0, 0.11, dir*1.52, 2.0, 0.22, 0.42)
			mpgtAddBox(b.dais, 0, 0.32, dir*1.24, 1.72, 0.20, 0.36)
		}
	}

	// Twin curved horn-like obsidian spires framing a pointed hell-rift opening.
	spireSegs := 14
	archH := 4.75
	for _, side := range []float64{-1.0, 1.0} {
		// Heavy clawed obsidian base plinth.
		mpgtAddTaperedBox(b.stone, side*1.92, daisTop, 0, 1.18, 1.12, 0.86, 0.82, 0.95)
		// Jagged basalt buttress spikes around base.
		for k := 0; k < 3; k++ {
			ka := float64(k-1)*0.65 + rng.Range(-0.1, 0.1)
			mpgtAddCrystalSpire(b.stone, side*(2.25+rng.Range(-0.08, 0.08)), daisTop, math.Sin(ka)*0.55,
				0.22, 1.15+rng.Range(-0.15, 0.20), 5, side*0.32, math.Sin(ka)*0.22)
		}

		// Curved monolithic horn segments sweeping upward and inward toward the crown cleft.
		pts := make([][3]float64, spireSegs+1)
		rads := make([]float64, spireSegs+1)
		for i := 0; i <= spireSegs; i++ {
			t := float64(i) / float64(spireSegs)
			// Sweep outward slightly at lower-mid height, then curve sharply inward like devil horns.
			x := side * (1.85 + 0.42*math.Sin(t*math.Pi) - 1.52*math.Pow(t, 1.85))
			y := daisTop + 0.70 + t*archH
			z := rng.Range(-0.04, 0.04) * math.Sin(t*math.Pi)
			pts[i] = [3]float64{x, y, z}
			rads[i] = 0.48*(1.0-0.78*t) + 0.08
		}
		for i := 0; i < spireSegs; i++ {
			mpgtAddCylinderAxis(b.stone, pts[i], pts[i+1], rads[i], rads[i+1], 6, i == 0, i == spireSegs-1)
			// Hammered blackened-iron collar bands every 3 segments.
			if i > 0 && i%3 == 0 && i < spireSegs-1 {
				mpgtAddCylinderAxis(b.trim, pts[i], mpgtLerp3(pts[i], pts[i+1], 0.38), rads[i]*1.14, rads[i]*1.10, 6, true, true)
			}
			// Outer jagged obsidian dorsal spines along the horn curve.
			if i >= 2 && i <= spireSegs-2 && i%2 == 0 {
				p := pts[i]
				mpgtAddCrystalSpire(b.stone, p[0]+side*rads[i]*0.6, p[1], p[2],
					rads[i]*0.42, 0.55+rng.Range(-0.08, 0.12), 5, side*0.58, rng.Range(-0.12, 0.12))
			}
		}
	}

	// Glowing magma rune spikes / keystones embedded around the inner rift curve + floating apex shard.
	riftCY := daisTop + 2.55
	for i := 0; i < opts.Chevrons; i++ {
		var ang float64
		if opts.Chevrons == 1 {
			ang = math.Pi * 0.5
		} else {
			t := float64(i) / float64(opts.Chevrons-1)
			ang = -0.08*math.Pi + t*1.16*math.Pi
		}
		rx := math.Cos(ang) * 1.72
		ry := riftCY + math.Sin(ang)*2.32
		// Point inward toward rift center.
		mpgtAddOrientedBox(b.trim, rx, ry, 0, ang, 0.30, 0.22, 0.44)
		mpgtAddOrientedBox(b.rune, rx-math.Cos(ang)*0.10, ry-math.Sin(ang)*0.10, 0, ang, 0.26, 0.12, 0.32)
	}

	// Hovering obsidian & magma crown shard in the top horn cleft.
	crownY := daisTop + archH + 0.55
	mpgtAddCrystalSpire(b.stone, 0, crownY-0.32, 0, 0.22, 0.72, 6, 0, 0)
	mpgtAddCrystalSpire(b.rune, 0, crownY-0.46, 0, 0.14, 0.36, 6, math.Pi, 0)

	// Floating ember shards orbiting the spires and flanking molten braziers.
	for i := 0; i < 8; i++ {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		fx := side * (1.85 + rng.Range(0.25, 0.85))
		fy := daisTop + 1.2 + float64(i)*0.45 + rng.Range(-0.15, 0.15)
		fz := rng.Range(-0.55, 0.55)
		mpgtAddCrystalSpire(b.accent, fx, fy, fz, 0.08+rng.Range(0, 0.05), 0.26+rng.Range(0, 0.16), 5,
			rng.Range(-0.4, 0.4), rng.Range(-0.4, 0.4))
	}

	// Flanking jagged basalt fire-bowls.
	for _, side := range []float64{-1.0, 1.0} {
		bx := side * 2.48
		bz := 0.55
		mpgtAddCylinder(b.dais, bx, 0.0, bz, 0.38, 0.24, 0.92, 6, true, true)
		mpgtAddCylinder(b.trim, bx, 0.92, bz, 0.26, 0.40, 0.26, 6, true, true)
		mpgtAddCrystalSpire(b.rune, bx, 1.12, bz, 0.18, 0.52, 5, 0, 0)
	}

	// Fiery orange-crimson portal veil stretched inside the jagged horn rift.
	if opts.Active {
		mpgtAddVortexDisk(b.vortex, 0, riftCY, 0, 1.56, 2.22, 32, 10, 0.14, 4.0, opts.Seed+17)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Waygate — Ancient Elven/Druidic Moss-Draped Standing-Stone Trilithon
// -----------------------------------------------------------------------------

func mpgtBuildWaygate(opts mpgtOptions, rng *mpgtRNG, b *mpgtBuckets) {
	daisTop := 0.0
	if opts.Steps {
		daisTop = 0.54
		// Broad curved flagstone stair plinth.
		mpgtAddCylinder(b.dais, 0, 0.00, 0, 2.75, 2.68, 0.18, 12, true, true)
		mpgtAddCylinder(b.dais, 0, 0.18, 0, 2.35, 2.28, 0.18, 12, true, true)
		mpgtAddCylinder(b.dais, 0, 0.36, 0, 1.95, 1.90, 0.18, 12, true, true)

		// Organic moss cushions draped over step edges.
		for i := 0; i < 10; i++ {
			ang := float64(i)*2.0*math.Pi/10.0 + rng.Range(-0.18, 0.18)
			rad := 1.85 + rng.Range(0.05, 0.72)
			tierY := 0.18
			if rad < 2.30 {
				tierY = 0.36
			}
			if rad < 1.92 {
				tierY = 0.54
			}
			mpgtAddEllipsoid(b.accent, math.Cos(ang)*rad, tierY+0.02, math.Sin(ang)*rad,
				0.26+rng.Range(0, 0.12), 0.08+rng.Range(0, 0.04), 0.22+rng.Range(0, 0.10), 10, 6)
		}
	}

	// Twin weathered standing-stone monolith pillars with subtle hand-hewn facet taper.
	pillarH := 4.35
	pillarX := 1.72
	for _, side := range []float64{-1.0, 1.0} {
		px := side * pillarX
		// Stacked slightly irregular monolithic blocks for authentic standing-stone silhouette.
		mpgtAddTaperedBox(b.stone, px, daisTop, 0, 1.02, 0.92, 0.88, 0.80, 1.55)
		mpgtAddTaperedBox(b.stone, px-side*0.04, daisTop+1.52, rng.Range(-0.02, 0.02), 0.88, 0.80, 0.78, 0.72, 1.50)
		mpgtAddTaperedBox(b.stone, px-side*0.08, daisTop+2.98, 0, 0.80, 0.74, 0.86, 0.76, 1.38)

		// Inlaid carved bronze ley-line channel strips on pillar inner and front faces.
		mpgtAddBox(b.trim, px-side*0.42, daisTop+2.15, 0, 0.08, 3.65, 0.16)
		mpgtAddBox(b.rune, px-side*0.44, daisTop+2.15, 0, 0.04, 3.45, 0.07)

		// Moss drapes clinging to pillar shoulders and base.
		mpgtAddEllipsoid(b.accent, px+side*0.36, daisTop+0.16, 0.28, 0.34, 0.16, 0.28, 10, 6)
		mpgtAddEllipsoid(b.accent, px+side*0.24, daisTop+1.56, -0.26, 0.28, 0.14, 0.24, 10, 6)
	}

	// Massive carved stone lintel capstone crowning the trilithon.
	lintelY := daisTop + pillarH
	mpgtAddTaperedBox(b.stone, 0, lintelY-0.06, 0, 4.95, 1.08, 4.55, 0.96, 0.82)
	mpgtAddTaperedBox(b.stone, 0, lintelY+0.72, 0, 3.80, 0.86, 2.85, 0.68, 0.34)

	// Lush moss pads draped across the lintel top and shoulders.
	for i := 0; i < 7; i++ {
		mx := -1.9 + float64(i)*0.63 + rng.Range(-0.12, 0.12)
		mz := rng.Range(-0.34, 0.34)
		my := lintelY + 0.76
		if math.Abs(mx) < 1.35 {
			my = lintelY + 1.05
		}
		mpgtAddEllipsoid(b.accent, mx, my, mz, 0.38+rng.Range(0, 0.14), 0.12+rng.Range(0, 0.05), 0.32+rng.Range(0, 0.10), 10, 6)
	}

	// Intertwined carved bronze spiral/astrolabe rings suspended inside the trilithon arch.
	ringCY := daisTop + 2.28
	outerRingR := 1.48
	innerRingR := 1.24
	mpgtAddTorusVertical(b.trim, 0, ringCY, 0, outerRingR, 0.075, 44, 10)
	mpgtAddTorusVertical(b.trim, 0, ringCY, 0, innerRingR, 0.052, 40, 8)
	// Intertwined helical bronze ribbon weaving between the two rings.
	helixSegs := 48
	prev := [3]float64{}
	for i := 0; i <= helixSegs; i++ {
		t := float64(i) / float64(helixSegs)
		ang := t * 2.0 * math.Pi
		rMid := 0.5*(outerRingR+innerRingR) + 0.13*math.Cos(ang*6.0)
		zOff := 0.13 * math.Sin(ang*6.0)
		pt := [3]float64{math.Cos(ang) * rMid, ringCY + math.Sin(ang)*rMid, zOff}
		if i > 0 {
			mpgtAddCylinderAxis(b.trim, prev, pt, 0.036, 0.036, 6, false, false)
		}
		prev = pt
	}
	// Bronze mounting struts anchoring the rings into the standing stones and lintel.
	mpgtAddCylinderAxis(b.trim, [3]float64{-pillarX + 0.35, ringCY, 0}, [3]float64{-outerRingR, ringCY, 0}, 0.055, 0.045, 8, true, true)
	mpgtAddCylinderAxis(b.trim, [3]float64{pillarX - 0.35, ringCY, 0}, [3]float64{outerRingR, ringCY, 0}, 0.055, 0.045, 8, true, true)
	mpgtAddCylinderAxis(b.trim, [3]float64{0, lintelY, 0}, [3]float64{0, ringCY + outerRingR, 0}, 0.06, 0.05, 8, true, true)

	// Glowing emerald ley-line crystals mounted around the bronze rings & lintel crest.
	for i := 0; i < opts.Chevrons; i++ {
		ang := float64(i)*2.0*math.Pi/float64(opts.Chevrons) + math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * (outerRingR + 0.04)
		cy := ringCY + sa*(outerRingR+0.04)
		mpgtAddOrientedBox(b.trim, cx, cy, 0, ang, 0.18, 0.14, 0.22)
		mpgtAddOrientedBox(b.rune, cx-ca*0.09, cy-sa*0.09, 0, ang, 0.24, 0.10, 0.16)
	}

	// Flanking mossy waystone plinths with glowing emerald crystal clusters.
	for _, side := range []float64{-1.0, 1.0} {
		wx := side * 2.48
		wz := 0.42
		mpgtAddCylinder(b.stone, wx, 0.0, wz, 0.36, 0.28, 0.95, 7, true, true)
		mpgtAddEllipsoid(b.accent, wx, 0.94, wz, 0.30, 0.10, 0.28, 10, 6)
		mpgtAddCrystalSpire(b.rune, wx, 0.96, wz, 0.12, 0.64+rng.Range(-0.05, 0.06), 6, -side*0.10, 0.06)
		mpgtAddCrystalSpire(b.rune, wx+side*0.14, 0.92, wz+0.08, 0.075, 0.38, 5, side*0.24, 0.18)
	}

	// Translucent emerald ley-line vortex membrane inside the bronze ring.
	if opts.Active {
		mpgtAddVortexDisk(b.vortex, 0, ringCY, 0, innerRingR-0.04, innerRingR-0.04, 34, 10, 0.09, 2.5, opts.Seed+31)
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives and submesh helpers
// -----------------------------------------------------------------------------

type mpgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpgtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l > 1e-9 {
		nx /= l
		ny /= l
		nz /= l
	} else {
		nx, ny, nz = 0, 1, 0
	}
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpgtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpgtSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mpgtSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mpgtSub3(p1, p0)
	e2 := mpgtSub3(p2, p0)
	n := mpgtNorm3(mpgtCross3(e1, e2))
	uLen := mpgtLen3(e1) * uvScale
	vLen := mpgtLen3(mpgtSub3(p3, p0)) * uvScale
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], uLen, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], uLen, vLen)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, vLen)
	m.addQuad(i0, i1, i2, i3)
}

// mpgtAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mpgtAddBox(m *mpgtSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addFlatQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 1.0)
	// -Z back
	m.addFlatQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 1.0)
	// +X right
	m.addFlatQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1.0)
	// -X left
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 1.0)
	// +Y top
	m.addFlatQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 1.0)
	// -Y bottom
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 1.0)
}

// mpgtAddOrientedBox adds a box rotated by angZ around the Z axis, centered at (cx, cy, cz).
func mpgtAddOrientedBox(m *mpgtSubmesh, cx, cy, cz, angZ, sx, sy, sz float64) {
	ca, sa := math.Cos(angZ), math.Sin(angZ)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*ca - ly*sa,
			cy + lx*sa + ly*ca,
			cz + lz,
		}
	}
	v000 := pt(-hx, -hy, -hz)
	v100 := pt(hx, -hy, -hz)
	v110 := pt(hx, hy, -hz)
	v010 := pt(-hx, hy, -hz)
	v001 := pt(-hx, -hy, hz)
	v101 := pt(hx, -hy, hz)
	v111 := pt(hx, hy, hz)
	v011 := pt(-hx, hy, hz)

	m.addFlatQuad(v001, v101, v111, v011, 1.0) // +Z
	m.addFlatQuad(v100, v000, v010, v110, 1.0) // -Z
	m.addFlatQuad(v101, v100, v110, v111, 1.0) // +X
	m.addFlatQuad(v000, v001, v011, v010, 1.0) // -X
	m.addFlatQuad(v011, v111, v110, v010, 1.0) // +Y
	m.addFlatQuad(v000, v100, v101, v001, 1.0) // -Y
}

// mpgtAddTaperedBox adds a frustum box standing from y0 to y0+h.
func mpgtAddTaperedBox(m *mpgtSubmesh, cx, y0, cz, bw, bd, tw, td, h float64) {
	y1 := y0 + h
	bx, bz := bw*0.5, bd*0.5
	tx, tz := tw*0.5, td*0.5

	b0 := [3]float64{cx - bx, y0, cz + bz}
	b1 := [3]float64{cx + bx, y0, cz + bz}
	b2 := [3]float64{cx + bx, y0, cz - bz}
	b3 := [3]float64{cx - bx, y0, cz - bz}

	t0 := [3]float64{cx - tx, y1, cz + tz}
	t1 := [3]float64{cx + tx, y1, cz + tz}
	t2 := [3]float64{cx + tx, y1, cz - tz}
	t3 := [3]float64{cx - tx, y1, cz - tz}

	m.addFlatQuad(b0, b1, t1, t0, 1.0) // +Z
	m.addFlatQuad(b1, b2, t2, t1, 1.0) // +X
	m.addFlatQuad(b2, b3, t3, t2, 1.0) // -Z
	m.addFlatQuad(b3, b0, t0, t3, 1.0) // -X
	m.addFlatQuad(t0, t1, t2, t3, 1.0) // +Y
	m.addFlatQuad(b3, b2, b1, b0, 1.0) // -Y
}

// mpgtAddOctagonalSlab adds a chamfered rectangular slab from y0 to y0+h.
func mpgtAddOctagonalSlab(m *mpgtSubmesh, cx, y0, cz, hx, hz, h, chamfer float64) {
	if chamfer > hx*0.45 {
		chamfer = hx * 0.45
	}
	if chamfer > hz*0.45 {
		chamfer = hz * 0.45
	}
	ring := [][2]float64{
		{cx - hx + chamfer, cz + hz},
		{cx + hx - chamfer, cz + hz},
		{cx + hx, cz + hz - chamfer},
		{cx + hx, cz - hz + chamfer},
		{cx + hx - chamfer, cz - hz},
		{cx - hx + chamfer, cz - hz},
		{cx - hx, cz - hz + chamfer},
		{cx - hx, cz + hz - chamfer},
	}
	y1 := y0 + h
	n := len(ring)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := [3]float64{ring[i][0], y0, ring[i][1]}
		p1 := [3]float64{ring[j][0], y0, ring[j][1]}
		p2 := [3]float64{ring[j][0], y1, ring[j][1]}
		p3 := [3]float64{ring[i][0], y1, ring[i][1]}
		m.addFlatQuad(p0, p1, p2, p3, 0.5)
	}
	// Top and bottom fans.
	topC := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botC := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topV := make([]uint32, n)
	botV := make([]uint32, n)
	for i := 0; i < n; i++ {
		u := 0.5 + (ring[i][0]-cx)/(2*hx)
		v := 0.5 + (ring[i][1]-cz)/(2*hz)
		topV[i] = m.addVertex(ring[i][0], y1, ring[i][1], 0, 1, 0, u, v)
		botV[i] = m.addVertex(ring[i][0], y0, ring[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(topC, topV[i], topV[j])
		m.addTri(botC, botV[j], botV[i])
	}
}

// mpgtAddCylinder adds a vertical cylinder/frustum from y0 to y0+h.
func mpgtAddCylinder(m *mpgtSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	mpgtAddCylinderAxis(m, [3]float64{cx, y0, cz}, [3]float64{cx, y0 + h, cz}, rBot, rTop, segs, capBot, capTop)
}

// mpgtAddCylinderAxis adds a cylinder/frustum along axis p0 -> p1.
func mpgtAddCylinderAxis(m *mpgtSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mpgtSub3(p1, p0)
	length := mpgtLen3(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mpgtScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpgtDot3(dir, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mpgtNorm3(mpgtCross3(ref, dir))
	vAxis := mpgtCross3(dir, uAxis)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mpgtAdd3(mpgtScale3(uAxis, ca), mpgtScale3(vAxis, sa))
		n := mpgtNorm3(mpgtAdd3(radDir, mpgtScale3(dir, slope)))
		q0 := mpgtAdd3(p0, mpgtScale3(radDir, r0))
		q1 := mpgtAdd3(p1, mpgtScale3(radDir, r1))
		ring0[i] = m.addVertex(q0[0], q0[1], q0[2], n[0], n[1], n[2], u, 0)
		ring1[i] = m.addVertex(q1[0], q1[1], q1[2], n[0], n[1], n[2], u, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}
	if cap0 && r0 > 1e-6 {
		n := mpgtScale3(dir, -1)
		c := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0.5, 0.5)
		capV := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mpgtAdd3(mpgtScale3(uAxis, ca), mpgtScale3(vAxis, sa))
			q := mpgtAdd3(p0, mpgtScale3(radDir, r0))
			capV[i] = m.addVertex(q[0], q[1], q[2], n[0], n[1], n[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, capV[(i+1)%segs], capV[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n := dir
		c := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 0.5, 0.5)
		capV := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mpgtAdd3(mpgtScale3(uAxis, ca), mpgtScale3(vAxis, sa))
			q := mpgtAdd3(p1, mpgtScale3(radDir, r1))
			capV[i] = m.addVertex(q[0], q[1], q[2], n[0], n[1], n[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, capV[i], capV[(i+1)%segs])
		}
	}
}

// mpgtAddRingArch builds a rectangular-cross-section carved stone ring in the XY plane.
func mpgtAddRingArch(m *mpgtSubmesh, cx, cy, cz, radius, radialW, depthZ float64, segs int, startAng, endAng float64) {
	rIn := radius - radialW*0.5
	rOut := radius + radialW*0.5
	hz := depthZ * 0.5

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + t0*(endAng-startAng)
		a1 := startAng + t1*(endAng-startAng)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := [3]float64{cx + c0*rIn, cy + s0*rIn, cz + hz}
		in1F := [3]float64{cx + c1*rIn, cy + s1*rIn, cz + hz}
		out0F := [3]float64{cx + c0*rOut, cy + s0*rOut, cz + hz}
		out1F := [3]float64{cx + c1*rOut, cy + s1*rOut, cz + hz}

		in0B := [3]float64{cx + c0*rIn, cy + s0*rIn, cz - hz}
		in1B := [3]float64{cx + c1*rIn, cy + s1*rIn, cz - hz}
		out0B := [3]float64{cx + c0*rOut, cy + s0*rOut, cz - hz}
		out1B := [3]float64{cx + c1*rOut, cy + s1*rOut, cz - hz}

		// Front (+Z), back (-Z), outer rim, inner rim.
		m.addFlatQuad(in0F, out0F, out1F, in1F, 1.0)
		m.addFlatQuad(out0B, in0B, in1B, out1B, 1.0)
		m.addFlatQuad(out0F, out0B, out1B, out1F, 1.0)
		m.addFlatQuad(in0B, in0F, in1F, in1B, 1.0)
	}
}

// mpgtAddTorusVertical adds a torus lying in the XY plane (axis along Z).
func mpgtAddTorusVertical(m *mpgtSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u*4.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mpgtAddTorusFlat adds a torus lying in the XZ plane (axis along Y).
func mpgtAddTorusFlat(m *mpgtSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u*4.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// mpgtAddCrystalSpire adds a faceted polygonal crystal spire with a tapered point.
func mpgtAddCrystalSpire(m *mpgtSubmesh, bx, by, bz, radius, height float64, sides int, tiltX, tiltZ float64) {
	if sides < 3 {
		sides = 5
	}
	dir := mpgtNorm3([3]float64{math.Sin(tiltX), math.Cos(tiltX) * math.Cos(tiltZ), math.Sin(tiltZ)})
	p0 := [3]float64{bx, by, bz}
	pMid := mpgtAdd3(p0, mpgtScale3(dir, height*0.68))
	pTip := mpgtAdd3(p0, mpgtScale3(dir, height))

	mpgtAddCylinderAxis(m, p0, pMid, radius*0.86, radius, sides, true, false)

	// Pointed pyramid cap from pMid to pTip.
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpgtDot3(dir, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mpgtNorm3(mpgtCross3(ref, dir))
	vAxis := mpgtCross3(dir, uAxis)

	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2.0 * math.Pi
		radDir := mpgtAdd3(mpgtScale3(uAxis, math.Cos(ang)), mpgtScale3(vAxis, math.Sin(ang)))
		ring[i] = mpgtAdd3(pMid, mpgtScale3(radDir, radius))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		e1 := mpgtSub3(ring[j], ring[i])
		e2 := mpgtSub3(pTip, ring[i])
		n := mpgtNorm3(mpgtCross3(e1, e2))
		ia := m.addVertex(ring[i][0], ring[i][1], ring[i][2], n[0], n[1], n[2], 0, 0)
		ib := m.addVertex(ring[j][0], ring[j][1], ring[j][2], n[0], n[1], n[2], 1, 0)
		ic := m.addVertex(pTip[0], pTip[1], pTip[2], n[0], n[1], n[2], 0.5, 1)
		m.addTri(ia, ib, ic)
	}
}

// mpgtAddEllipsoid adds a UV-mapped ellipsoid (used for organic moss cushions).
func mpgtAddEllipsoid(m *mpgtSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := (cp * ct) / math.Max(rx, 1e-4)
			ny := sp / math.Max(ry, 1e-4)
			nz := (cp * st) / math.Max(rz, 1e-4)
			grid[r][s] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			m.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
}

// mpgtAddVortexDisk adds a swirling rippled elliptical portal vortex membrane in the XY plane.
func mpgtAddVortexDisk(m *mpgtSubmesh, cx, cy, cz, rx, ry float64, segs, rings int, rippleAmp, swirlFreq float64, seed int64) {
	phase := float64(seed%360) * math.Pi / 180.0
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Spiral ripple along Z, tapering cleanly to 0 at center and rim.
			envelope := math.Sin(frac * math.Pi)
			wave := math.Sin(ang*swirlFreq-frac*8.0+phase) * rippleAmp * envelope
			px := cx + rx*frac*ca
			py := cy + ry*frac*sa
			pz := cz + wave
			// Approximate tilted normal for shimmering specular catch.
			nx := -ca * math.Cos(ang*swirlFreq-frac*8.0+phase) * rippleAmp * 1.5 * envelope
			ny := -sa * math.Cos(ang*swirlFreq-frac*8.0+phase) * rippleAmp * 1.5 * envelope
			nz := 1.0
			uvX := 0.5 + 0.5*frac*ca
			uvY := 0.5 + 0.5*frac*sa
			grid[r][s] = m.addVertex(px, py, pz, nx, ny, nz, uvX, uvY)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			m.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Scaling, grounding, RNG, color, math, and atomic write helpers
// -----------------------------------------------------------------------------

func mpgtFitAndGround(buckets []*mpgtSubmesh, targetW, targetH, targetD float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, m := range buckets {
		for _, v := range m.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	midX := 0.5 * (minX + maxX)
	midZ := 0.5 * (minZ + maxZ)

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, m := range buckets {
		for i := range m.positions {
			v := m.positions[i]
			m.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - midX) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - midZ) * sz),
			}
			n := m.normals[i]
			nx := float64(n.X) * invSX
			ny := float64(n.Y) * invSY
			nz := float64(n.Z) * invSZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-9 {
				m.normals[i] = math3d.Vec3{
					X: float32(nx / l),
					Y: float32(ny / l),
					Z: float32(nz / l),
				}
			}
		}
	}
}

type mpgtRNG struct {
	state uint64
}

func mpgtNewRNG(seed int64) *mpgtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpgtRNG{state: s}
}

func (r *mpgtRNG) Next() float64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return float64((x*2685821657736338717)>>11) / float64(uint64(1)<<53)
}

func (r *mpgtRNG) Range(lo, hi float64) float64 {
	return lo + r.Next()*(hi-lo)
}

func mpgtSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpgtSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpgtSRGBToLinear(float64(r) / 255.0),
		mpgtSRGBToLinear(float64(g) / 255.0),
		mpgtSRGBToLinear(float64(b) / 255.0),
	}
}

func mpgtScaleRGB(c [3]float64, k float64) [3]float64 {
	return [3]float64{c[0] * k, c[1] * k, c[2] * k}
}

func mpgtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mpgtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpgtScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mpgtLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func mpgtDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mpgtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpgtLen3(a [3]float64) float64 {
	return math.Sqrt(mpgtDot3(a, a))
}

func mpgtNorm3(a [3]float64) [3]float64 {
	l := mpgtLen3(a)
	if l < 1e-9 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mpgtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mpgtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshportal-*.tmp")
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
