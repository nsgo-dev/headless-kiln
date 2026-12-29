package meshma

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
	mmgmDefaultStyle  = "gilded"
	mmgmDefaultWidth  = 1.10
	mmgmDefaultDepth  = 0.48
	mmgmDefaultHeight = 2.35
	mmgmDefaultGlow   = true
	mmgmDefaultSeed   = int64(1)
)

var MeshmagicmirrorCommand = &clikit.Command{
	Name:    "meshmagicmirror",
	Summary: "Generate procedural fantasy magic mirror GLBs (gilded, gothic, tabletop)",
	Define:  mmgmDefine,
}

type mmgmOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Glow   bool
	Seed   int64
}

type mmgmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmgmResult struct {
	clikit.Result
	mmgmReport
}

func mmgmStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "gothic":
		return 1.35, 0.62, 2.80
	case "tabletop":
		return 0.56, 0.30, 0.74
	default: // gilded
		return mmgmDefaultWidth, mmgmDefaultDepth, mmgmDefaultHeight
	}
}

func mmgmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmgmDefaultStyle, "magic mirror `style`: gilded, gothic, or tabletop")
	fs.Float64Var(&width, "width", mmgmDefaultWidth, "overall mirror `width` in meters (> 0; auto-adjusted per style when unset)")
	fs.Float64Var(&depth, "depth", mmgmDefaultDepth, "overall mirror `depth` in meters (> 0; auto-adjusted per style when unset)")
	fs.Float64Var(&height, "height", mmgmDefaultHeight, "overall mirror `height` in meters (> 0; auto-adjusted per style when unset)")
	fs.BoolVar(&glow, "lit", mmgmDefaultGlow, "include emissive arcane scrying shimmer, cabochon gems, runes, or candle flames")
	fs.Int64Var(&seed, "seed", mmgmDefaultSeed, "deterministic PRNG `seed` for arcane ripple, filigree, and tilt variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh magicmirror takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh magicmirror needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gilded", "gothic", "tabletop":
		default:
			return clikit.Usagef("-style must be gilded, gothic, or tabletop, got %q", style)
		}

		widthSet := false
		depthSet := false
		heightSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		defW, defD, defH := mmgmStyleDefaults(style)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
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

		opts := mmgmOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mmgmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmgmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmagicmirror"},
			mmgmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, glow=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Glow, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Palette, materials, and top-level builder
// -----------------------------------------------------------------------------

type mmgmMatSpec struct {
	name      string
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
	emissive  [3]float64 // linear RGB
}

type mmgmBuckets struct {
	frame      *mmgmSubmesh
	trim       *mmgmSubmesh
	base       *mmgmSubmesh
	detail     *mmgmSubmesh
	glass      *mmgmSubmesh
	glow       *mmgmSubmesh
	accentGlow *mmgmSubmesh
}

func mmgmNewBuckets() *mmgmBuckets {
	return &mmgmBuckets{
		frame:      &mmgmSubmesh{},
		trim:       &mmgmSubmesh{},
		base:       &mmgmSubmesh{},
		detail:     &mmgmSubmesh{},
		glass:      &mmgmSubmesh{},
		glow:       &mmgmSubmesh{},
		accentGlow: &mmgmSubmesh{},
	}
}

func mmgmMaterialsForStyle(style string) (frame, trim, base, detail, glass, glow, accentGlow mmgmMatSpec) {
	switch style {
	case "gothic":
		gCol := mmgmSRGBHex(0x9e, 0x42, 0xff)
		fCol := mmgmSRGBHex(0xff, 0x9c, 0x28)
		return mmgmMatSpec{
			name:      "mirror_wrought_iron",
			color:     mmgmSRGBHex(0x28, 0x2a, 0x30),
			roughness: 0.46,
			metallic:  0.82,
		}, mmgmMatSpec{
			name:      "mirror_pewter_trim",
			color:     mmgmSRGBHex(0x72, 0x78, 0x84),
			roughness: 0.36,
			metallic:  0.86,
		}, mmgmMatSpec{
			name:      "mirror_carved_obsidian",
			color:     mmgmSRGBHex(0x17, 0x18, 0x20),
			roughness: 0.24,
			metallic:  0.18,
		}, mmgmMatSpec{
			name:      "mirror_candle_wax",
			color:     mmgmSRGBHex(0xe8, 0xde, 0xc8),
			roughness: 0.74,
			metallic:  0.02,
		}, mmgmMatSpec{
			name:      "mirror_obsidian_glass",
			color:     mmgmSRGBHex(0x28, 0x22, 0x3d),
			roughness: 0.08,
			metallic:  0.86,
		}, mmgmMatSpec{
			name:      "mirror_violet_portal_glow",
			color:     gCol,
			roughness: 0.14,
			metallic:  0.10,
			emissive:  [3]float64{gCol[0] * 2.4, gCol[1] * 2.4, gCol[2] * 2.4},
		}, mmgmMatSpec{
			name:      "mirror_candle_flame",
			color:     fCol,
			roughness: 0.18,
			metallic:  0.02,
			emissive:  [3]float64{fCol[0] * 2.8, fCol[1] * 2.8, fCol[2] * 2.8},
		}
	case "tabletop":
		gCol := mmgmSRGBHex(0x38, 0xd8, 0xc8)
		aCol := mmgmSRGBHex(0xff, 0xb8, 0x38)
		return mmgmMatSpec{
			name:      "mirror_astrolabe_bronze",
			color:     mmgmSRGBHex(0x9c, 0x71, 0x40),
			roughness: 0.34,
			metallic:  0.86,
		}, mmgmMatSpec{
			name:      "mirror_polished_brass",
			color:     mmgmSRGBHex(0xd8, 0xb4, 0x58),
			roughness: 0.24,
			metallic:  0.92,
		}, mmgmMatSpec{
			name:      "mirror_mahogany_base",
			color:     mmgmSRGBHex(0x42, 0x24, 0x1a),
			roughness: 0.54,
			metallic:  0.05,
		}, mmgmMatSpec{
			name:      "mirror_engraved_slate",
			color:     mmgmSRGBHex(0x2a, 0x2f, 0x38),
			roughness: 0.68,
			metallic:  0.08,
		}, mmgmMatSpec{
			name:      "mirror_oracle_glass",
			color:     mmgmSRGBHex(0x9e, 0xb8, 0xcc),
			roughness: 0.10,
			metallic:  0.88,
		}, mmgmMatSpec{
			name:      "mirror_oracle_mist_glow",
			color:     gCol,
			roughness: 0.16,
			metallic:  0.06,
			emissive:  [3]float64{gCol[0] * 2.1, gCol[1] * 2.1, gCol[2] * 2.1},
		}, mmgmMatSpec{
			name:      "mirror_starlight_gem",
			color:     aCol,
			roughness: 0.16,
			metallic:  0.08,
			emissive:  [3]float64{aCol[0] * 2.2, aCol[1] * 2.2, aCol[2] * 2.2},
		}
	default: // gilded
		gCol := mmgmSRGBHex(0x5e, 0xe8, 0xff)
		aCol := mmgmSRGBHex(0xd8, 0x38, 0xa8)
		return mmgmMatSpec{
			name:      "mirror_burnished_gold",
			color:     mmgmSRGBHex(0xcf, 0xa2, 0x42),
			roughness: 0.28,
			metallic:  0.90,
		}, mmgmMatSpec{
			name:      "mirror_filigree_gold",
			color:     mmgmSRGBHex(0xe5, 0xc0, 0x60),
			roughness: 0.22,
			metallic:  0.94,
		}, mmgmMatSpec{
			name:      "mirror_carved_walnut",
			color:     mmgmSRGBHex(0x3b, 0x22, 0x18),
			roughness: 0.62,
			metallic:  0.04,
		}, mmgmMatSpec{
			name:      "mirror_royal_velvet",
			color:     mmgmSRGBHex(0x5e, 0x16, 0x22),
			roughness: 0.86,
			metallic:  0.02,
		}, mmgmMatSpec{
			name:      "mirror_silvered_glass",
			color:     mmgmSRGBHex(0xb8, 0xcf, 0xe0),
			roughness: 0.06,
			metallic:  0.92,
		}, mmgmMatSpec{
			name:      "mirror_arcane_shimmer",
			color:     gCol,
			roughness: 0.14,
			metallic:  0.08,
			emissive:  [3]float64{gCol[0] * 2.2, gCol[1] * 2.2, gCol[2] * 2.2},
		}, mmgmMatSpec{
			name:      "mirror_cabochon_gem",
			color:     aCol,
			roughness: 0.12,
			metallic:  0.12,
			emissive:  [3]float64{aCol[0] * 2.0, aCol[1] * 2.0, aCol[2] * 2.0},
		}
	}
}

func mmgmBuild(opts mmgmOptions) (*scenemodel.Built, mmgmReport, error) {
	b := mmgmNewBuckets()
	rng := mmgmNewRNG(opts.Seed)

	switch opts.Style {
	case "gilded":
		mmgmBuildGilded(opts, rng, b)
	case "gothic":
		mmgmBuildGothic(opts, rng, b)
	case "tabletop":
		mmgmBuildTabletop(opts, rng, b)
	default:
		return nil, mmgmReport{}, fmt.Errorf("gen mesh magicmirror: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mmgmStyleDefaults(opts.Style)
	sx := opts.Width / defW
	sy := opts.Height / defH
	sz := opts.Depth / defD

	allBuckets := []*mmgmSubmesh{b.frame, b.trim, b.base, b.detail, b.glass, b.glow, b.accentGlow}
	mmgmScaleAndGround(allBuckets, sx, sy, sz)

	mFrame, mTrim, mBase, mDetail, mGlass, mGlow, mAccentGlow := mmgmMaterialsForStyle(opts.Style)
	specs := []struct {
		mesh *mmgmSubmesh
		spec mmgmMatSpec
	}{
		{mesh: b.frame, spec: mFrame},
		{mesh: b.trim, spec: mTrim},
		{mesh: b.base, spec: mBase},
		{mesh: b.detail, spec: mDetail},
		{mesh: b.glass, spec: mGlass},
		{mesh: b.glow, spec: mGlow},
		{mesh: b.accentGlow, spec: mAccentGlow},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        s.spec.name,
			DoubleSided: s.spec.name == "mirror_obsidian_glass", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(s.spec.color[0]),
				Y: float32(s.spec.color[1]),
				Z: float32(s.spec.color[2]),
				W: 1.0,
			},
			Roughness: s.spec.roughness,
			Metallic:  s.spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("magic_mirror")
	if err := root.AddChild(node); err != nil {
		return nil, mmgmReport{}, fmt.Errorf("gen mesh magicmirror: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"magic_mirror": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "magic_mirror",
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

	rep := mmgmReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mmgmCleanVec3(bMin),
		BoundsMax: mmgmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmgmWriteGLB(outPath string, opts mmgmOptions) (mmgmReport, error) {
	built, rep, err := mmgmBuild(opts)
	if err != nil {
		return mmgmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmgmReport{}, fmt.Errorf("gen mesh magicmirror: export glb: %w", err)
	}
	if err := mmgmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmgmReport{}, fmt.Errorf("gen mesh magicmirror: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Gilded fairytale tall oval standing magic mirror
// Canonical bounds: ~1.10m W x 2.35m H x 0.48m D
// -----------------------------------------------------------------------------

func mmgmBuildGilded(opts mmgmOptions, rng *mmgmRNG, b *mmgmBuckets) {
	phase := rng.float64() * math.Pi * 2.0
	swirlDir := 1.0
	if rng.float64() < 0.5 {
		swirlDir = -1.0
	}

	// 1. Claw-and-ball cabriole feet (4 splayed legs) + stepped sculpted plinth.
	footSigns := [][2]float64{{-1, 1}, {1, 1}, {-1, -1}, {1, -1}}
	for _, s := range footSigns {
		sx, sz := s[0], s[1]
		// Clutched gilded orb on the floor.
		orbX, orbY, orbZ := sx*0.36, 0.036, sz*0.18
		mmgmAddSphere(b.trim, orbX, orbY, orbZ, 0.036, 0.034, 0.036, 12, 8)
		// Three sculpted claw toes gripping the orb.
		for t := -1; t <= 1; t++ {
			ang := math.Atan2(sz, sx) + float64(t)*0.48
			p0 := [3]float64{orbX - math.Cos(ang)*0.012, 0.068, orbZ - math.Sin(ang)*0.012}
			p1 := [3]float64{orbX + math.Cos(ang)*0.026, 0.048, orbZ + math.Sin(ang)*0.026}
			p2 := [3]float64{orbX + math.Cos(ang)*0.038, 0.010, orbZ + math.Sin(ang)*0.038}
			mmgmAddTube(b.frame, [][3]float64{p0, p1, p2}, []float64{0.014, 0.011, 0.006}, 6, true, true)
		}
		// Swept S-curve cabriole leg rising from ankle to plinth corner.
		legPts := [][3]float64{
			{orbX, 0.056, orbZ},
			{sx * 0.38, 0.135, sz * 0.185},
			{sx * 0.31, 0.215, sz * 0.145},
			{sx * 0.25, 0.275, sz * 0.110},
		}
		mmgmAddTube(b.frame, legPts, []float64{0.024, 0.032, 0.036, 0.028}, 10, true, true)
		// Acanthus knee rosette.
		mmgmAddSphere(b.trim, sx*0.38, 0.155, sz*0.185, 0.020, 0.028, 0.020, 10, 8)
	}

	// Stepped oval-beveled pedestal plinth (walnut core + gilded moldings).
	mmgmAddEllipticalCylinder(b.frame, 0, 0.16, 0, 0.35, 0.165, 0.32, 0.150, 0.055, 28, true, true)
	mmgmAddEllipticalCylinder(b.base, 0, 0.215, 0, 0.30, 0.140, 0.28, 0.132, 0.085, 28, true, true)
	mmgmAddEllipticalCylinder(b.trim, 0, 0.300, 0, 0.32, 0.150, 0.27, 0.128, 0.042, 28, true, true)
	mmgmAddEllipticalCylinder(b.frame, 0, 0.342, 0, 0.22, 0.112, 0.18, 0.095, 0.055, 24, true, true)

	// Front and rear apron medallion shields.
	for _, zSign := range []float64{1, -1} {
		mmgmAddSphere(b.trim, 0, 0.255, zSign*0.142, 0.075, 0.052, 0.018, 14, 10)
		mmgmAddSphere(b.frame, 0, 0.255, zSign*0.152, 0.046, 0.034, 0.012, 12, 8)
	}

	// Twin scrolled lower cradle brackets supporting the oval mirror.
	for _, sx := range []float64{-1, 1} {
		brPts := [][3]float64{
			{sx * 0.14, 0.36, 0.0},
			{sx * 0.26, 0.39, 0.0},
			{sx * 0.36, 0.48, 0.0},
			{sx * 0.32, 0.56, 0.0},
		}
		mmgmAddTube(b.trim, brPts, []float64{0.024, 0.022, 0.018, 0.013}, 10, true, true)
		mmgmAddSphere(b.frame, sx*0.32, 0.56, 0.0, 0.020, 0.020, 0.020, 10, 8)
	}

	// 2. Tall sculpted oval mirror frame.
	cy := 1.24
	innerRX, innerRY := 0.35, 0.71
	midRX, midRY := 0.415, 0.775
	outerRX, outerRY := 0.465, 0.825

	// Outer beaded filigree ring, wide molded frame torus, inner cove trim.
	mmgmAddEllipticalTorusXY(b.frame, 0, cy, 0.004, midRX, midRY, 0.056, 48, 14)
	mmgmAddEllipticalTorusXY(b.trim, 0, cy, 0.028, outerRX, outerRY, 0.022, 48, 10)
	mmgmAddEllipticalTorusXY(b.trim, 0, cy, 0.036, innerRX+0.012, innerRY+0.012, 0.018, 48, 10)

	// Solid walnut backing plate + crimson velvet rear panel (no open backfaces).
	mmgmAddOvalDisk(b.base, 0, cy, -0.042, midRX+0.01, midRY+0.01, -0.022, 36, 4, true)
	mmgmAddOvalDisk(b.detail, 0, cy, -0.054, innerRX-0.02, innerRY-0.02, -0.010, 32, 3, true)
	// Rear decorative gold cross-straps on velvet back.
	mmgmAddBox(b.trim, 0, cy, -0.062, 0.035, innerRY*1.65, 0.012)
	mmgmAddBox(b.trim, 0, cy, -0.062, innerRX*1.65, 0.035, 0.012)

	// 3. Flanking baroque scroll filigree volutes along left and right sides.
	for _, sx := range []float64{-1, 1} {
		// Mid-side sweeping S-volute.
		scrollMid := make([][3]float64, 0, 14)
		radMid := make([]float64, 0, 14)
		for i := 0; i < 14; i++ {
			t := float64(i) / 13.0
			ang := -0.65 + t*1.30
			wave := math.Sin(t*math.Pi*2.0) * 0.042
			px := sx * (outerRX + 0.028 + wave*0.75 + math.Sin(t*math.Pi)*0.048)
			py := cy + math.Sin(ang)*outerRY*0.62
			pz := 0.016 + math.Sin(t*math.Pi)*0.020
			scrollMid = append(scrollMid, [3]float64{px, py, pz})
			radMid = append(radMid, 0.018*(1.0-0.35*math.Abs(t-0.5)*2.0))
		}
		mmgmAddTube(b.trim, scrollMid, radMid, 8, true, true)

		// Upper shoulder spiral curl.
		curlUp := make([][3]float64, 0, 12)
		radUp := make([]float64, 0, 12)
		for i := 0; i < 12; i++ {
			t := float64(i) / 11.0
			theta := t * math.Pi * 1.65
			r := 0.075 * (1.0 - 0.62*t)
			px := sx * (0.37 + math.Cos(theta)*r)
			py := cy + 0.66 + math.Sin(theta)*r
			pz := 0.022 + t*0.014
			curlUp = append(curlUp, [3]float64{px, py, pz})
			radUp = append(radUp, 0.016*(1.0-0.55*t))
		}
		mmgmAddTube(b.frame, curlUp, radUp, 8, true, true)

		// Lower hip spiral curl.
		curlLow := make([][3]float64, 0, 10)
		radLow := make([]float64, 0, 10)
		for i := 0; i < 10; i++ {
			t := float64(i) / 9.0
			theta := -t * math.Pi * 1.45
			r := 0.068 * (1.0 - 0.58*t)
			px := sx * (0.38 + math.Cos(theta)*r)
			py := cy - 0.62 + math.Sin(theta)*r
			pz := 0.020 + t*0.012
			curlLow = append(curlLow, [3]float64{px, py, pz})
			radLow = append(radLow, 0.015*(1.0-0.50*t))
		}
		mmgmAddTube(b.trim, curlLow, radLow, 8, true, true)
	}

	// 4. Ornate sculpted baroque crown crest (y = 2.02..2.35).
	crownY := cy + outerRY - 0.02
	// Central cartouche medallion.
	mmgmAddSphere(b.frame, 0, crownY+0.09, 0.018, 0.115, 0.135, 0.042, 16, 12)
	mmgmAddEllipticalTorusXY(b.trim, 0, crownY+0.09, 0.042, 0.095, 0.112, 0.014, 24, 8)
	// Crown finial spire & orb at apex (y = 2.35).
	mmgmAddCylinder(b.trim, 0, crownY+0.20, 0.018, 0.032, 0.008, 0.085, 12, true, true)
	mmgmAddSphere(b.trim, 0, crownY+0.292, 0.018, 0.024, 0.024, 0.024, 12, 8)
	// Flanking arched diadem ribs & tiara plumes.
	for _, sx := range []float64{-1, 1} {
		archPts := [][3]float64{
			{sx * 0.24, crownY - 0.05, 0.020},
			{sx * 0.20, crownY + 0.09, 0.030},
			{sx * 0.11, crownY + 0.19, 0.028},
			{sx * 0.03, crownY + 0.23, 0.022},
		}
		mmgmAddTube(b.frame, archPts, []float64{0.024, 0.022, 0.018, 0.013}, 8, true, true)

		plumePts := [][3]float64{
			{sx * 0.15, crownY + 0.04, 0.026},
			{sx * 0.26, crownY + 0.12, 0.032},
			{sx * 0.30, crownY + 0.04, 0.026},
		}
		mmgmAddTube(b.trim, plumePts, []float64{0.016, 0.014, 0.009}, 8, true, true)
	}

	// 5. Reflective mirror glass + embedded cabochon gems + arcane shimmer.
	mmgmAddOvalDisk(b.glass, 0, cy, 0.012, innerRX+0.008, innerRY+0.008, 0.008, 40, 6, false)

	// Cabochon gem bezels around the oval frame and crown.
	gemTarget := b.trim
	if opts.Glow {
		gemTarget = b.accentGlow
	}
	// Central crown gem.
	mmgmAddEllipticalTorusXY(b.trim, 0, crownY+0.09, 0.054, 0.042, 0.056, 0.009, 18, 8)
	mmgmAddSphere(gemTarget, 0, crownY+0.09, 0.052, 0.038, 0.052, 0.020, 14, 10)
	// Bottom apron gem.
	mmgmAddEllipticalTorusXY(b.trim, 0, cy-midRY, 0.056, 0.030, 0.036, 0.008, 16, 8)
	mmgmAddSphere(gemTarget, 0, cy-midRY, 0.054, 0.026, 0.032, 0.016, 12, 8)
	// 8 perimeter cabochon studs along the oval frame.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi*0.25 + math.Pi*0.125
		gx := math.Cos(ang) * midRX
		gy := cy + math.Sin(ang)*midRY
		mmgmAddSphere(b.trim, gx, gy, 0.054, 0.022, 0.022, 0.012, 10, 6)
		mmgmAddSphere(gemTarget, gx, gy, 0.060, 0.015, 0.015, 0.011, 10, 8)
	}

	if opts.Glow {
		// Concentric shimmering arcane ripple rings just in front of the mirror glass.
		for ring := 0; ring < 3; ring++ {
			frac := 0.28 + float64(ring)*0.24
			rx := innerRX * frac
			ry := innerRY * frac
			pts := make([][3]float64, 0, 37)
			rads := make([]float64, 0, 37)
			for i := 0; i <= 36; i++ {
				a := float64(i) / 36.0 * math.Pi * 2.0
				wobble := 1.0 + 0.045*math.Sin(a*3.0+phase+float64(ring)*1.1)
				px := math.Cos(a) * rx * wobble
				py := cy + math.Sin(a)*ry*wobble
				pz := 0.024 + 0.005*math.Cos(a*2.0*swirlDir+phase)
				pts = append(pts, [3]float64{px, py, pz})
				rads = append(rads, 0.0055-float64(ring)*0.0008)
			}
			mmgmAddTube(b.glow, pts, rads, 6, false, false)
		}
		// Swirling ethereal mist arcs rising across the glass.
		for w := 0; w < 2; w++ {
			pts := make([][3]float64, 0, 16)
			rads := make([]float64, 0, 16)
			offset := float64(w)*math.Pi + phase*0.5
			for i := 0; i < 16; i++ {
				t := float64(i) / 15.0
				ang := offset + swirlDir*t*math.Pi*1.7
				rFrac := 0.14 + t*0.64
				px := math.Cos(ang) * innerRX * rFrac
				py := cy + math.Sin(ang)*innerRY*rFrac
				pz := 0.025 + math.Sin(t*math.Pi)*0.008
				pts = append(pts, [3]float64{px, py, pz})
				rads = append(rads, 0.007*math.Sin(t*math.Pi)+0.002)
			}
			mmgmAddTube(b.glow, pts, rads, 6, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Gothic dark wrought-iron & obsidian cathedral-arch portal mirror
// Canonical bounds: ~1.35m W x 2.80m H x 0.62m D
// -----------------------------------------------------------------------------

func mmgmBuildGothic(opts mmgmOptions, rng *mmgmRNG, b *mmgmBuckets) {
	phase := rng.float64() * math.Pi * 2.0

	// 1. Carved obsidian two-tier stepped dais with wrought-iron corner clamps.
	mmgmAddBox(b.base, 0, 0.065, 0, 1.24, 0.13, 0.56)
	mmgmAddBox(b.base, 0, 0.185, -0.02, 1.06, 0.11, 0.44)
	// Iron step-edge trim rails and corner brackets.
	mmgmAddBox(b.frame, 0, 0.132, 0.275, 1.25, 0.024, 0.022)
	mmgmAddBox(b.frame, 0, 0.242, 0.195, 1.07, 0.022, 0.020)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmgmAddBox(b.frame, sx*0.615, 0.070, sz*0.275, 0.055, 0.14, 0.055)
			mmgmAddSphere(b.trim, sx*0.615, 0.145, sz*0.275, 0.018, 0.018, 0.018, 8, 6)
		}
	}
	// Carved pewter rune threshold plate on upper step.
	mmgmAddBox(b.trim, 0, 0.244, 0.11, 0.72, 0.010, 0.11)

	// 2. Twin clustered gothic jamb piers (y = 0.24..1.72).
	pierX := 0.46
	archSpringY := 1.72
	archApexY := 2.48
	for _, sx := range []float64{-1, 1} {
		// Main obsidian rectangular pier + clustered front/side colonnettes.
		mmgmAddBox(b.base, sx*pierX, 0.98, 0, 0.15, 1.48, 0.22)
		mmgmAddCylinder(b.base, sx*(pierX-0.06), 0.24, 0.095, 0.036, 0.034, 1.48, 12, true, true)
		mmgmAddCylinder(b.frame, sx*(pierX+0.065), 0.24, 0.085, 0.026, 0.024, 1.48, 10, true, true)
		// Wrought-iron binding straps along pier height.
		for _, bandY := range []float64{0.42, 0.88, 1.34, 1.68} {
			mmgmAddBox(b.frame, sx*pierX, bandY, 0, 0.175, 0.042, 0.245)
			mmgmAddSphere(b.trim, sx*pierX, bandY, 0.128, 0.014, 0.014, 0.014, 8, 6)
		}
		// Molded gothic capital at arch spring line.
		mmgmAddBox(b.trim, sx*pierX, archSpringY+0.02, 0, 0.20, 0.065, 0.27)
		mmgmAddBox(b.frame, sx*pierX, archSpringY-0.03, 0, 0.18, 0.045, 0.25)
	}

	// 3. Pointed lancet cathedral arch frame (left & right ogive ribs meeting at apex).
	innerHalfW := 0.38
	outerHalfW := 0.51
	for _, sx := range []float64{-1, 1} {
		outerPts := mmgmLancetArchCurve(sx, outerHalfW, archSpringY, archApexY+0.08, 0.0, 18)
		innerPts := mmgmLancetArchCurve(sx, innerHalfW, archSpringY, archApexY-0.04, 0.025, 18)
		midPts := mmgmLancetArchCurve(sx, (innerHalfW+outerHalfW)*0.5, archSpringY, archApexY+0.02, 0.012, 18)

		outerR := mmgmConstantRadii(len(outerPts), 0.052)
		midR := mmgmConstantRadii(len(midPts), 0.044)
		innerR := mmgmConstantRadii(len(innerPts), 0.022)

		mmgmAddTube(b.frame, outerPts, outerR, 10, true, true)
		mmgmAddTube(b.base, midPts, midR, 10, true, true)
		mmgmAddTube(b.trim, innerPts, innerR, 8, true, true)

		// Gothic pointed cusps / trefoil teeth along the inner lancet arch.
		for k := 1; k <= 4; k++ {
			idx := k * 3
			if idx < len(innerPts) {
				pt := innerPts[idx]
				tip := [3]float64{pt[0] - sx*0.048, pt[1] - 0.022, pt[2] + 0.008}
				mmgmAddCylinderAxis(b.trim, pt, tip, 0.016, 0.004, 6, true, true)
			}
		}
	}

	// Solid carved obsidian rear slab + wrought-iron cross-bracing behind portal.
	mmgmAddLancetPane(b.base, innerHalfW+0.06, 0.26, archSpringY, archApexY-0.01, -0.085, 0.0, 0.0, 14, true)
	mmgmAddBox(b.frame, 0, 1.15, -0.105, 0.055, 1.72, 0.032)
	mmgmAddBox(b.frame, 0, 0.96, -0.105, 0.86, 0.048, 0.032)
	mmgmAddBox(b.frame, 0, 1.54, -0.105, 0.82, 0.048, 0.032)

	// 4. Towering central gothic spire finial (y = 2.46..2.80) & flanking gargoyle-wing buttress perches.
	mmgmAddCylinder(b.frame, 0, archApexY+0.02, 0.0, 0.068, 0.012, 0.30, 8, true, true)
	mmgmAddSphere(b.trim, 0, archApexY+0.31, 0.0, 0.024, 0.028, 0.024, 10, 8)
	// Cross-bar & crocket spurs on the central spire.
	mmgmAddBox(b.trim, 0, archApexY+0.21, 0.0, 0.14, 0.018, 0.022)
	for _, cy := range []float64{archApexY + 0.09, archApexY + 0.17} {
		for _, sx := range []float64{-1, 1} {
			p0 := [3]float64{sx * 0.025, cy, 0}
			p1 := [3]float64{sx * 0.075, cy + 0.035, 0.015}
			mmgmAddCylinderAxis(b.frame, p0, p1, 0.014, 0.005, 6, true, true)
		}
	}

	// Twin flanking corner buttress pinnacles with stylized winged gargoyle-crest silhouettes.
	for _, sx := range []float64{-1, 1} {
		px := sx * (pierX + 0.04)
		// Buttress turret shaft & pointed cap.
		mmgmAddCylinder(b.base, px, archSpringY+0.05, 0.0, 0.062, 0.046, 0.34, 8, true, true)
		mmgmAddCylinder(b.frame, px, archSpringY+0.39, 0.0, 0.050, 0.008, 0.24, 8, true, true)
		// Stylized crouched gargoyle crest & swept bat-wing ridges.
		mmgmAddSphere(b.frame, px, archSpringY+0.34, 0.045, 0.042, 0.050, 0.048, 10, 8)
		wingPts := [][3]float64{
			{px, archSpringY + 0.35, 0.02},
			{px + sx*0.10, archSpringY + 0.45, -0.02},
			{px + sx*0.16, archSpringY + 0.34, -0.05},
			{px + sx*0.09, archSpringY + 0.27, -0.01},
		}
		mmgmAddTube(b.frame, wingPts, []float64{0.018, 0.022, 0.014, 0.010}, 6, true, true)
		// Horned finials on the crest.
		for _, hx := range []float64{-0.018, 0.018} {
			p0 := [3]float64{px + hx, archSpringY + 0.38, 0.055}
			p1 := [3]float64{px + hx*2.1, archSpringY + 0.44, 0.075}
			mmgmAddCylinderAxis(b.trim, p0, p1, 0.009, 0.003, 6, true, true)
		}
	}

	// 5. Twin flanking wrought-iron candle sconces with melted tallow candles & flames.
	sconceY := 1.26
	for _, sx := range []float64{-1, 1} {
		armPts := [][3]float64{
			{sx * (pierX + 0.07), sconceY - 0.14, 0.04},
			{sx * (pierX + 0.15), sconceY - 0.07, 0.10},
			{sx * (pierX + 0.17), sconceY + 0.02, 0.16},
		}
		mmgmAddTube(b.frame, armPts, []float64{0.016, 0.015, 0.014}, 8, true, true)
		// Decorative iron scroll brace beneath sconce arm.
		bracePts := [][3]float64{
			{sx * (pierX + 0.07), sconceY - 0.22, 0.04},
			{sx * (pierX + 0.14), sconceY - 0.16, 0.11},
			{sx * (pierX + 0.17), sconceY - 0.02, 0.15},
		}
		mmgmAddTube(b.trim, bracePts, []float64{0.010, 0.009, 0.008}, 6, true, true)

		// Scalloped drip-pan dish.
		panX, panZ := sx*(pierX+0.17), 0.16
		mmgmAddCylinder(b.trim, panX, sconceY+0.01, panZ, 0.045, 0.082, 0.026, 14, true, true)
		mmgmAddTorus(b.frame, panX, sconceY+0.036, panZ, 0.080, 0.009, 14, 6, 1)

		// Cluster of 3 staggered melted tallow candles.
		candleSpecs := [][4]float64{
			{0.0, 0.0, 0.15, 0.019},
			{-0.032, 0.020, 0.11, 0.016},
			{0.030, -0.018, 0.09, 0.015},
		}
		for ci, cs := range candleSpecs {
			cx := panX + cs[0]
			cz := panZ + cs[1]
			ch := cs[2] + (rng.float64()-0.5)*0.015
			cr := cs[3]
			mmgmAddCylinder(b.detail, cx, sconceY+0.034, cz, cr, cr*0.92, ch, 10, true, true)
			// Wax drip bead along side.
			mmgmAddSphere(b.detail, cx+cr*0.82, sconceY+0.034+ch*0.76, cz, 0.006, 0.014, 0.006, 6, 6)
			// Dark wick stub.
			mmgmAddCylinder(b.frame, cx, sconceY+0.034+ch, cz, 0.0025, 0.002, 0.014, 6, false, true)
			if opts.Glow {
				// Teardrop flickering candle flame.
				flameY := sconceY + 0.034 + ch + 0.028
				tiltX := math.Sin(phase+float64(ci)*1.7) * 0.004
				mmgmAddSphere(b.accentGlow, cx+tiltX, flameY, cz, 0.011, 0.026, 0.011, 8, 8)
				mmgmAddCylinder(b.accentGlow, cx+tiltX, flameY+0.014, cz, 0.008, 0.001, 0.024, 8, false, true)
			}
		}
	}

	// 6. Rippling violet scrying portal glass & emissive portal energy.
	rippleAmp := 0.0
	if opts.Glow {
		rippleAmp = 0.012
	}
	mmgmAddLancetPane(b.glass, innerHalfW+0.01, 0.25, archSpringY, archApexY-0.03, 0.006, rippleAmp, phase, 18, false)

	if opts.Glow {
		// Concentric rippling violet portal rings centered inside the gothic arch.
		portalCY := 1.24
		for rIdx := 0; rIdx < 4; rIdx++ {
			frac := 0.22 + float64(rIdx)*0.20
			rx := innerHalfW * 0.86 * frac
			ry := 0.82 * frac
			pts := make([][3]float64, 0, 33)
			rads := make([]float64, 0, 33)
			for i := 0; i <= 32; i++ {
				a := float64(i) / 32.0 * math.Pi * 2.0
				px := math.Cos(a) * rx
				py := portalCY + math.Sin(a)*ry
				// Taper upper portion gently to follow lancet arch contour.
				if py > archSpringY {
					t := (py - archSpringY) / (archApexY - archSpringY)
					if t > 0 {
						px *= math.Max(0.15, 1.0-t*0.65)
					}
				}
				pz := 0.024 + 0.008*math.Sin(a*4.0+phase+float64(rIdx)*1.3)
				pts = append(pts, [3]float64{px, py, pz})
				rads = append(rads, 0.0065-float64(rIdx)*0.0008)
			}
			mmgmAddTube(b.glow, pts, rads, 6, false, false)
		}
		// Glowing arcane rune nodes along both jamb inner edges.
		for _, sx := range []float64{-1, 1} {
			for k := 0; k < 5; k++ {
				ry := 0.44 + float64(k)*0.28
				mmgmAddSphere(b.glow, sx*(innerHalfW-0.015), ry, 0.032, 0.014, 0.020, 0.010, 8, 6)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Wizard's bronze astrolabe-framed swiveling tabletop oracle mirror
// Canonical bounds: ~0.56m W x 0.74m H x 0.30m D
// -----------------------------------------------------------------------------

func mmgmBuildTabletop(opts mmgmOptions, rng *mmgmRNG, b *mmgmBuckets) {
	phase := rng.float64() * math.Pi * 2.0
	tiltRad := (5.0 + rng.float64()*4.0) * math.Pi / 180.0

	// 1. Stepped mahogany & engraved slate base with 4 brass bun feet (y = 0.0..0.13).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx := math.Cos(ang) * 0.145
		fz := math.Sin(ang) * 0.105
		mmgmAddSphere(b.trim, fx, 0.016, fz, 0.022, 0.016, 0.022, 10, 8)
	}
	mmgmAddEllipticalCylinder(b.base, 0, 0.022, 0, 0.195, 0.145, 0.185, 0.138, 0.042, 24, true, true)
	mmgmAddEllipticalCylinder(b.trim, 0, 0.064, 0, 0.188, 0.140, 0.172, 0.128, 0.014, 24, true, true)
	mmgmAddEllipticalCylinder(b.base, 0, 0.078, 0, 0.165, 0.122, 0.145, 0.108, 0.042, 24, true, true)
	// Recessed engraved dark slate compass inlay + brass bezel ring.
	mmgmAddEllipticalCylinder(b.detail, 0, 0.120, 0, 0.132, 0.098, 0.130, 0.096, 0.010, 24, false, true)
	mmgmAddEllipticalTorusXZ(b.trim, 0, 0.126, 0, 0.132, 0.098, 0.008, 28, 8)

	// 2. Turned bronze stem & swiveling U-yoke lyre cradle (y = 0.13..0.41).
	mmgmAddCylinder(b.frame, 0, 0.128, 0, 0.042, 0.028, 0.042, 16, true, true)
	mmgmAddSphere(b.trim, 0, 0.174, 0, 0.032, 0.020, 0.032, 14, 10)
	mmgmAddCylinder(b.frame, 0, 0.186, 0, 0.022, 0.028, 0.036, 14, true, true)

	mirrorCY := 0.415
	yokeHalfW := 0.242
	for _, sx := range []float64{-1, 1} {
		yokePts := [][3]float64{
			{0, 0.214, 0},
			{sx * 0.12, 0.218, 0},
			{sx * 0.215, 0.265, 0},
			{sx * yokeHalfW, 0.340, 0},
			{sx * yokeHalfW, mirrorCY, 0},
		}
		mmgmAddTube(b.frame, yokePts, []float64{0.016, 0.015, 0.014, 0.013, 0.014}, 10, true, true)

		// Turned brass trunnion pivot axle & knurled thumb-screw knob.
		mmgmAddCylinderAxis(b.trim,
			[3]float64{sx * (yokeHalfW - 0.036), mirrorCY, 0},
			[3]float64{sx * (yokeHalfW + 0.036), mirrorCY, 0},
			0.012, 0.012, 10, true, true)
		mmgmAddSphere(b.trim, sx*(yokeHalfW+0.036), mirrorCY, 0, 0.020, 0.024, 0.024, 12, 8)
		mmgmAddSphere(b.frame, sx*(yokeHalfW+0.052), mirrorCY, 0, 0.010, 0.010, 0.010, 8, 6)
	}

	// 3. Swiveling astrolabe-framed mirror assembly (built into local buckets then tilted around mirrorCY).
	swivel := mmgmNewBuckets()
	outerR := 0.205
	innerR := 0.162

	// Outer calibrated bronze meridian ring & inner brass rune ring.
	mmgmAddEllipticalTorusXY(swivel.frame, 0, 0, 0.0, outerR, outerR, 0.019, 44, 12)
	mmgmAddEllipticalTorusXY(swivel.trim, 0, 0, 0.008, (outerR+innerR)*0.5, (outerR+innerR)*0.5, 0.011, 44, 10)
	mmgmAddEllipticalTorusXY(swivel.frame, 0, 0, 0.010, innerR+0.006, innerR+0.006, 0.010, 44, 10)

	// Tilted inner astrolabe ecliptic ring with planetary pointer beads.
	eclipPts := make([][3]float64, 0, 37)
	eclipRads := make([]float64, 0, 37)
	for i := 0; i <= 36; i++ {
		a := float64(i) / 36.0 * math.Pi * 2.0
		ex := math.Cos(a) * (outerR + 0.014)
		ey := math.Sin(a) * (outerR + 0.014)
		ez := math.Sin(a+0.55) * 0.028
		eclipPts = append(eclipPts, [3]float64{ex, ey, ez})
		eclipRads = append(eclipRads, 0.0065)
	}
	mmgmAddTube(swivel.trim, eclipPts, eclipRads, 8, false, false)

	// 12 zodiacal degree ticks & rune studs around the bronze ring.
	for i := 0; i < 12; i++ {
		a := float64(i) * math.Pi / 6.0
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{ca * (innerR + 0.012), sa * (innerR + 0.012), 0.018}
		p1 := [3]float64{ca * (outerR - 0.006), sa * (outerR - 0.006), 0.018}
		mmgmAddCylinderAxis(swivel.trim, p0, p1, 0.0045, 0.0045, 6, true, true)
		if i%3 == 0 {
			gemBucket := swivel.trim
			if opts.Glow {
				gemBucket = swivel.accentGlow
			}
			mmgmAddSphere(gemBucket, ca*outerR, sa*outerR, 0.022, 0.011, 0.011, 0.009, 8, 6)
		}
	}

	// Domed mahogany/bronze rear mirror housing with concentric star backplate.
	mmgmAddOvalDisk(swivel.base, 0, 0, -0.016, outerR-0.012, outerR-0.012, -0.026, 36, 5, true)
	mmgmAddEllipticalTorusXY(swivel.trim, 0, 0, -0.032, innerR*0.62, innerR*0.62, 0.006, 28, 8)
	mmgmAddSphere(swivel.trim, 0, 0, -0.044, 0.022, 0.022, 0.012, 10, 8)

	// 4. Crescent moon finial atop the astrolabe ring (y = +0.205..+0.325 in local coords).
	mmgmAddCylinder(swivel.frame, 0, outerR+0.006, 0, 0.016, 0.010, 0.036, 12, true, true)
	mmgmAddSphere(swivel.trim, 0, outerR+0.044, 0, 0.015, 0.015, 0.015, 10, 8)
	moonCY := outerR + 0.088
	moonPts := make([][3]float64, 0, 17)
	moonRads := make([]float64, 0, 17)
	for i := 0; i < 17; i++ {
		t := float64(i) / 16.0
		ang := -math.Pi*0.78 + t*math.Pi*1.56
		px := math.Sin(ang) * 0.056
		py := moonCY - math.Cos(ang)*0.044
		moonPts = append(moonPts, [3]float64{px, py, 0.0})
		// Thick at bottom belly, tapering sharply to crescent horn tips.
		moonRads = append(moonRads, 0.003+0.015*math.Sin(t*math.Pi))
	}
	mmgmAddTube(swivel.trim, moonPts, moonRads, 8, true, true)
	// Suspended starlight orb nestled inside the crescent moon.
	starTarget := swivel.trim
	if opts.Glow {
		starTarget = swivel.accentGlow
	}
	mmgmAddSphere(starTarget, 0, moonCY+0.010, 0, 0.016, 0.016, 0.016, 10, 8)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		p0 := [3]float64{0, moonCY + 0.010, 0}
		p1 := [3]float64{math.Cos(a) * 0.030, moonCY + 0.010 + math.Sin(a)*0.030, 0}
		mmgmAddCylinderAxis(starTarget, p0, p1, 0.005, 0.001, 6, false, true)
	}

	// 5. Glowing misty oracle glass & swirling mist ribbons.
	mmgmAddOvalDisk(swivel.glass, 0, 0, 0.008, innerR+0.004, innerR+0.004, 0.007, 36, 5, false)

	if opts.Glow {
		// Glowing rune ring just inside the brass bezel.
		mmgmAddEllipticalTorusXY(swivel.glow, 0, 0, 0.019, (outerR+innerR)*0.5, (outerR+innerR)*0.5, 0.0045, 40, 6)
		// Swirling ethereal oracle mist ribbons floating over the glass.
		for w := 0; w < 3; w++ {
			pts := make([][3]float64, 0, 14)
			rads := make([]float64, 0, 14)
			baseAng := phase + float64(w)*math.Pi*2.0/3.0
			for i := 0; i < 14; i++ {
				t := float64(i) / 13.0
				a := baseAng + t*math.Pi*1.45
				r := innerR * (0.14 + t*0.68)
				px := math.Cos(a) * r
				py := math.Sin(a) * r
				pz := 0.018 + math.Sin(t*math.Pi)*0.006
				pts = append(pts, [3]float64{px, py, pz})
				rads = append(rads, 0.0055*math.Sin(t*math.Pi)+0.0015)
			}
			mmgmAddTube(swivel.glow, pts, rads, 6, true, true)
		}
	}

	// Tilt the swiveling mirror assembly around X and place at mirrorCY.
	mmgmMergeTiltedX(b.frame, swivel.frame, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.trim, swivel.trim, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.base, swivel.base, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.detail, swivel.detail, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.glass, swivel.glass, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.glow, swivel.glow, tiltRad, 0, mirrorCY, 0)
	mmgmMergeTiltedX(b.accentGlow, swivel.accentGlow, tiltRad, 0, mirrorCY, 0)
}

// -----------------------------------------------------------------------------
// Geometry container & procedural primitives
// -----------------------------------------------------------------------------

type mmgmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmgmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmgmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmgmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mmgmMergeTiltedX(dst, src *mmgmSubmesh, angleRad, ox, oy, oz float64) {
	if len(src.positions) == 0 {
		return
	}
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	baseIdx := uint32(len(dst.positions))
	for i := range src.positions {
		p := src.positions[i]
		n := src.normals[i]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		ry := py*ca - pz*sa
		rz := py*sa + pz*ca

		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		rny := ny*ca - nz*sa
		rnz := ny*sa + nz*ca
		nx, rny, rnz = mmgmNormalize3(nx, rny, rnz)

		dst.positions = append(dst.positions, math3d.Vec3{
			X: float32(px + ox),
			Y: float32(ry + oy),
			Z: float32(rz + oz),
		})
		dst.normals = append(dst.normals, math3d.Vec3{
			X: float32(nx),
			Y: float32(rny),
			Z: float32(rnz),
		})
		dst.uvs = append(dst.uvs, src.uvs[i])
	}
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, baseIdx+idx)
	}
}

func mmgmScaleAndGround(buckets []*mmgmSubmesh, sx, sy, sz float64) {
	minY := math.Inf(1)
	for _, m := range buckets {
		for i := range m.positions {
			p := m.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			m.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			// Transform normal by inverse-transpose of non-uniform scale.
			n := m.normals[i]
			nx, ny, nz := mmgmNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	for _, m := range buckets {
		for i := range m.positions {
			m.positions[i].Y = float32(float64(m.positions[i].Y) - minY)
		}
	}
}

func mmgmAddBox(m *mmgmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{ // +Z
			n: [3]float64{0, 0, 1},
			v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
		},
		{ // -Z
			n: [3]float64{0, 0, -1},
			v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
		},
		{ // +X
			n: [3]float64{1, 0, 0},
			v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
		},
		{ // -X
			n: [3]float64{-1, 0, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
		},
		{ // +Y
			n: [3]float64{0, 1, 0},
			v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
		},
		{ // -Y
			n: [3]float64{0, -1, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
		},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = m.addVertex(cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2], f.n[0], f.n[1], f.n[2], uvs[i][0], uvs[i][1])
		}
		m.addTri(idx[0], idx[1], idx[2])
		m.addTri(idx[0], idx[2], idx[3])
	}
}

func mmgmAddCylinder(m *mmgmSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	mmgmAddEllipticalCylinder(m, cx, y0, cz, rBot, rBot, rTop, rTop, h, segs, capBot, capTop)
}

func mmgmAddEllipticalCylinder(m *mmgmSubmesh, cx, y0, cz, rxBot, rzBot, rxTop, rzTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	botRing := make([]uint32, segs+1)
	topRing := make([]uint32, segs+1)
	slopeX := (rxBot - rxTop) / h
	slopeZ := (rzBot - rzTop) / h
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * math.Pi * 2.0
		ca, sa := math.Cos(a), math.Sin(a)
		// Outward elliptical normal.
		nx := ca * rzBot
		nz := sa * rxBot
		ny := (slopeX*ca*ca + slopeZ*sa*sa) * math.Sqrt(rxBot*rzBot+1e-9)
		botRing[i] = m.addVertex(cx+ca*rxBot, y0, cz+sa*rzBot, nx, ny, nz, u, 0)
		topRing[i] = m.addVertex(cx+ca*rxTop, y1, cz+sa*rzTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(botRing[i], topRing[i], topRing[i+1])
		m.addTri(botRing[i], topRing[i+1], botRing[i+1])
	}
	if capBot && rxBot > 1e-6 && rzBot > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+ca*rxBot, y0, cz+sa*rzBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[i+1])
		}
	}
	if capTop && rxTop > 1e-6 && rzTop > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+ca*rxTop, y1, cz+sa*rzTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i+1], ring[i])
		}
	}
}

func mmgmAddCylinderAxis(m *mmgmSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, capStart, capEnd bool) {
	mmgmAddTube(m, [][3]float64{p0, p1}, []float64{r0, r1}, segs, capStart, capEnd)
}

func mmgmAddSphere(m *mmgmSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 3 || rings < 2 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * math.Pi * 2.0
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			grid[j][i] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a, b := grid[j][i], grid[j][i+1]
			c, d := grid[j+1][i+1], grid[j+1][i]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func mmgmAddTorus(m *mmgmSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if axis == 1 {
		mmgmAddEllipticalTorusXZ(m, cx, cy, cz, majorR, majorR, minorR, majorSegs, minorSegs)
		return
	}
	mmgmAddEllipticalTorusXY(m, cx, cy, cz, majorR, majorR, minorR, majorSegs, minorSegs)
}

func mmgmAddEllipticalTorusXY(m *mmgmSubmesh, cx, cy, cz, rx, ry, tubeR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * math.Pi * 2.0
		ct, st := math.Cos(theta), math.Sin(theta)
		// Outward radial unit vector in XY plane for ellipse.
		radX, radY, _ := mmgmNormalize3(ct*ry, st*rx, 0)
		baseX := cx + ct*rx
		baseY := cy + st*ry
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * math.Pi * 2.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := radX * cp
			ny := radY * cp
			nz := sp
			px := baseX + nx*tubeR
			py := baseY + ny*tubeR
			pz := cz + nz*tubeR
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func mmgmAddEllipticalTorusXZ(m *mmgmSubmesh, cx, cy, cz, rx, rz, tubeR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * math.Pi * 2.0
		ct, st := math.Cos(theta), math.Sin(theta)
		radX, _, radZ := mmgmNormalize3(ct*rz, 0, st*rx)
		baseX := cx + ct*rx
		baseZ := cz + st*rz
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * math.Pi * 2.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := radX * cp
			ny := sp
			nz := radZ * cp
			px := baseX + nx*tubeR
			py := cy + ny*tubeR
			pz := baseZ + nz*tubeR
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func mmgmAddTube(m *mmgmSubmesh, pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	rings := make([][]uint32, n)
	var uAxis, vAxis [3]float64
	var t0x, t0y, t0z float64
	var tangent [3]float64

	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		switch {
		case i == 0:
			d := mmgmSub3(pts[1], pts[0])
			tx, ty, tz = mmgmNormalize3(d[0], d[1], d[2])
			t0x, t0y, t0z = tx, ty, tz
		case i == n-1:
			d := mmgmSub3(pts[n-1], pts[n-2])
			tx, ty, tz = mmgmNormalize3(d[0], d[1], d[2])
		default:
			d := mmgmSub3(pts[i+1], pts[i-1])
			tx, ty, tz = mmgmNormalize3(d[0], d[1], d[2])
		}
		tangent = [3]float64{tx, ty, tz}
		if i == 0 {
			uAxis, vAxis = mmgmOrthoBasis(tangent)
		} else {
			// Parallel transport previous uAxis onto plane orthogonal to new tangent.
			dot := uAxis[0]*tx + uAxis[1]*ty + uAxis[2]*tz
			ux, uy, uz := mmgmNormalize3(uAxis[0]-dot*tx, uAxis[1]-dot*ty, uAxis[2]-dot*tz)
			vx, vy, vz := mmgmCross3(tx, ty, tz, ux, uy, uz)
			vx, vy, vz = mmgmNormalize3(vx, vy, vz)
			uAxis = [3]float64{ux, uy, uz}
			vAxis = [3]float64{vx, vy, vz}
		}

		p := pts[i]
		r := radii[i]
		vCoord := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			a := uCoord * math.Pi * 2.0
			ca, sa := math.Cos(a), math.Sin(a)
			nx := uAxis[0]*ca + vAxis[0]*sa
			ny := uAxis[1]*ca + vAxis[1]*sa
			nz := uAxis[2]*ca + vAxis[2]*sa
			rings[i][s] = m.addVertex(p[0]+nx*r, p[1]+ny*r, p[2]+nz*r, nx, ny, nz, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a, b := rings[i][s], rings[i][s+1]
			c, d := rings[i+1][s+1], rings[i+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
	if capStart && radii[0] > 1e-6 {
		p := pts[0]
		cIdx := m.addVertex(p[0], p[1], p[2], -t0x, -t0y, -t0z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[0][s+1], rings[0][s])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		p := pts[n-1]
		cIdx := m.addVertex(p[0], p[1], p[2], tangent[0], tangent[1], tangent[2], 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[n-1][s], rings[n-1][s+1])
		}
	}
}

// mmgmAddOvalDisk builds a multi-ring elliptical disk in the XY plane centered at (cx, cy, cz),
// optionally domed by domeZ. If faceNegZ is true, normals and winding face -Z (for mirror backs).
func mmgmAddOvalDisk(m *mmgmSubmesh, cx, cy, cz, rx, ry, domeZ float64, segs, rings int, faceNegZ bool) {
	if segs < 3 || rings < 1 {
		return
	}
	nSign := 1.0
	if faceNegZ {
		nSign = -1.0
	}
	centerIdx := m.addVertex(cx, cy, cz+domeZ, 0, 0, nSign, 0.5, 0.5)
	ringGrid := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		rf := float64(r) / float64(rings)
		zOff := domeZ * (1.0 - rf*rf)
		ringGrid[r-1] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(a), math.Sin(a)
			px := cx + ca*rx*rf
			py := cy + sa*ry*rf
			pz := cz + zOff
			// Approximate smooth dome normal.
			dzdr := -2.0 * domeZ * rf
			nx := -dzdr * ca / math.Max(rx, 1e-6) * nSign
			ny := -dzdr * sa / math.Max(ry, 1e-6) * nSign
			nz := nSign
			ringGrid[r-1][i] = m.addVertex(px, py, pz, nx, ny, nz, 0.5+0.5*ca*rf, 0.5+0.5*sa*rf)
		}
	}
	for i := 0; i < segs; i++ {
		if faceNegZ {
			m.addTri(centerIdx, ringGrid[0][i+1], ringGrid[0][i])
		} else {
			m.addTri(centerIdx, ringGrid[0][i], ringGrid[0][i+1])
		}
	}
	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			a, b := ringGrid[r][i], ringGrid[r][i+1]
			c, d := ringGrid[r+1][i+1], ringGrid[r+1][i]
			if faceNegZ {
				m.addTri(a, b, c)
				m.addTri(a, c, d)
			} else {
				m.addTri(a, c, b)
				m.addTri(a, d, c)
			}
		}
	}
}

func mmgmLancetArchCurve(sx, halfW, springY, apexY, z float64, steps int) [][3]float64 {
	pts := make([][3]float64, 0, steps+1)
	archH := apexY - springY
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Smooth pointed gothic ogive arch from (sx*halfW, springY) to (0, apexY).
		px := sx * halfW * math.Pow(1.0-t, 0.85) * math.Cos(t*math.Pi*0.5)
		py := springY + archH*math.Sin(t*math.Pi*0.5)
		pts = append(pts, [3]float64{px, py, z})
	}
	return pts
}

// mmgmAddLancetPane builds a pointed gothic lancet arch pane spanning y0..apexY in the XY plane.
func mmgmAddLancetPane(m *mmgmSubmesh, halfW, y0, springY, apexY, z, rippleAmp, phase float64, rows int, faceNegZ bool) {
	if rows < 2 {
		rows = 2
	}
	cols := 10
	nSign := 1.0
	if faceNegZ {
		nSign = -1.0
	}
	cy := (y0 + apexY) * 0.5
	grid := make([][]uint32, rows+1)
	for j := 0; j <= rows; j++ {
		v := float64(j) / float64(rows)
		py := y0 + v*(apexY-y0)
		// Compute local half-width at py.
		hw := halfW
		if py > springY {
			t := (py - springY) / math.Max(apexY-springY, 1e-6)
			if t > 1 {
				t = 1
			}
			hw = halfW * math.Pow(1.0-t, 0.85) * math.Cos(t*math.Pi*0.5)
		}
		grid[j] = make([]uint32, cols+1)
		for i := 0; i <= cols; i++ {
			u := float64(i) / float64(cols)
			px := (u*2.0 - 1.0) * hw
			pz := z
			nx, ny, nz := 0.0, 0.0, nSign
			if rippleAmp > 0 {
				dist := math.Sqrt(px*px + (py-cy)*(py-cy))
				wave := math.Sin(dist*18.0 - phase)
				pz += rippleAmp * wave * (1.0 - math.Min(1.0, dist*0.8))
				dWave := rippleAmp * 18.0 * math.Cos(dist*18.0-phase) * 0.25
				if dist > 1e-4 {
					nx = -dWave * (px / dist) * nSign
					ny = -dWave * ((py - cy) / dist) * nSign
				}
			}
			grid[j][i] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rows; j++ {
		for i := 0; i < cols; i++ {
			a, b := grid[j][i], grid[j][i+1]
			c, d := grid[j+1][i+1], grid[j+1][i]
			if faceNegZ {
				m.addTri(a, c, b)
				m.addTri(a, d, c)
			} else {
				m.addTri(a, b, c)
				m.addTri(a, c, d)
			}
		}
	}
}

func mmgmConstantRadii(n int, r float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = r
	}
	return out
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mmgmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmgmCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mmgmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mmgmOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mmgmCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mmgmNormalize3(ux, uy, uz)
	vx, vy, vz := mmgmCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mmgmNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

type mmgmRNG struct {
	state uint64
}

func mmgmNewRNG(seed int64) *mmgmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmgmRNG{state: s}
}

func (r *mmgmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmgmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mmgmSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mmgmSRGBToLinear(float64(r) / 255.0),
		mmgmSRGBToLinear(float64(g) / 255.0),
		mmgmSRGBToLinear(float64(b) / 255.0),
	}
}

func mmgmSRGBToLinear(c float64) float64 {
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

func mmgmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmgmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmgmCleanZero(v[0]), mmgmCleanZero(v[1]), mmgmCleanZero(v[2])}
}

func mmgmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmagicmirror-*.tmp")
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
