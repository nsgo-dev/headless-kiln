package meshpy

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

var MeshpylonscifiCommand = &clikit.Command{
	Name:    "meshpylonscifi",
	Summary: "Generate procedural sci-fi energy pylon GLBs (alien floating crystal power pylon, industrial shield relay tower, and cyberpunk high-voltage conduit pillar)",
	Define:  mpylsDefine,
}

const (
	mpylsDefaultStyle = "alien"
	mpylsDefaultSeed  = int64(1)
	mpylsDefaultLit   = true
	mpylsMinWidth     = 0.60
	mpylsMaxWidth     = 8.00
	mpylsMinDepth     = 0.60
	mpylsMaxDepth     = 8.00
	mpylsMinHeight    = 1.20
	mpylsMaxHeight    = 14.00
)

type mpylsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mpylsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpylsResult struct {
	clikit.Result
	mpylsReport
}

func mpylsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mpylsDefaultStyle, "pylon `style`: alien, relay, or cyber")
	fs.Float64Var(&width, "width", 0, "overall X `width` in meters (0 uses style default; 0.60..8.00)")
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in meters (0 uses style default; 0.60..8.00)")
	fs.Float64Var(&height, "height", 0, "overall Y `height` in meters (0 uses style default; 1.20..14.00)")
	fs.BoolVar(&lit, "lit", mpylsDefaultLit, "energize glowing energy core crystal, plasma coils, and neon status strips")
	fs.Int64Var(&seed, "seed", mpylsDefaultSeed, "deterministic PRNG `seed` for structural and orbital variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pylonscifi takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pylonscifi needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mpylsValidStyle(style) {
			return clikit.Usagef("-style must be alien, relay, or cyber, got %q", style)
		}

		if width != 0 && (!mpylsIsFinite(width) || width < mpylsMinWidth || width > mpylsMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mpylsMinWidth, mpylsMaxWidth, width)
		}
		if depth != 0 && (!mpylsIsFinite(depth) || depth < mpylsMinDepth || depth > mpylsMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mpylsMinDepth, mpylsMaxDepth, depth)
		}
		if height != 0 && (!mpylsIsFinite(height) || height < mpylsMinHeight || height > mpylsMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mpylsMinHeight, mpylsMaxHeight, height)
		}

		opts := mpylsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mpylsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpylsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpylonscifi"},
			mpylsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpylsValidStyle(style string) bool {
	switch style {
	case "alien", "relay", "cyber":
		return true
	default:
		return false
	}
}

func mpylsStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "relay":
		return 2.60, 2.60, 6.40
	case "cyber":
		return 2.20, 2.20, 5.40
	default: // alien
		return 2.40, 2.40, 5.80
	}
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mpylsPalette struct {
	hullColor    [3]float64
	hullRough    float32
	hullMetal    float32
	trimColor    [3]float64
	trimRough    float32
	trimMetal    float32
	frameColor   [3]float64
	frameRough   float32
	frameMetal   float32
	conduitColor [3]float64
	conduitRough float32
	conduitMetal float32
	hazardColor  [3]float64
	hazardRough  float32
	hazardMetal  float32
	coreColor    [3]float64
	coreDimColor [3]float64
	coreEmit     [3]float32
	coreRough    float32
	accentColor  [3]float64
	accentDim    [3]float64
	accentEmit   [3]float32
	accentRough  float32
}

func mpylsPaletteForStyle(style string) mpylsPalette {
	switch style {
	case "relay":
		return mpylsPalette{
			hullColor:    mpylsHexRGB("#434b54"),
			hullRough:    0.52,
			hullMetal:    0.72,
			trimColor:    mpylsHexRGB("#7b8590"),
			trimRough:    0.36,
			trimMetal:    0.85,
			frameColor:   mpylsHexRGB("#22262b"),
			frameRough:   0.62,
			frameMetal:   0.78,
			conduitColor: mpylsHexRGB("#1c1e22"),
			conduitRough: 0.72,
			conduitMetal: 0.18,
			hazardColor:  mpylsHexRGB("#d89a1c"),
			hazardRough:  0.48,
			hazardMetal:  0.12,
			coreColor:    mpylsHexRGB("#2ad4ff"),
			coreDimColor: mpylsHexRGB("#16313d"),
			coreEmit:     [3]float32{0.55, 2.55, 3.60},
			coreRough:    0.16,
			accentColor:  mpylsHexRGB("#ff6a2b"),
			accentDim:    mpylsHexRGB("#3a2219"),
			accentEmit:   [3]float32{2.80, 0.95, 0.25},
			accentRough:  0.20,
		}
	case "cyber":
		return mpylsPalette{
			hullColor:    mpylsHexRGB("#282c32"),
			hullRough:    0.58,
			hullMetal:    0.74,
			trimColor:    mpylsHexRGB("#5b636e"),
			trimRough:    0.40,
			trimMetal:    0.84,
			frameColor:   mpylsHexRGB("#16181c"),
			frameRough:   0.68,
			frameMetal:   0.70,
			conduitColor: mpylsHexRGB("#c46d3b"),
			conduitRough: 0.28,
			conduitMetal: 0.92,
			hazardColor:  mpylsHexRGB("#d4a024"),
			hazardRough:  0.54,
			hazardMetal:  0.10,
			coreColor:    mpylsHexRGB("#ff2aa8"),
			coreDimColor: mpylsHexRGB("#3d162c"),
			coreEmit:     [3]float32{3.40, 0.45, 2.20},
			coreRough:    0.18,
			accentColor:  mpylsHexRGB("#ffaa22"),
			accentDim:    mpylsHexRGB("#3b2a14"),
			accentEmit:   [3]float32{3.10, 1.85, 0.30},
			accentRough:  0.22,
		}
	default: // alien
		return mpylsPalette{
			hullColor:    mpylsHexRGB("#e6e3da"),
			hullRough:    0.26,
			hullMetal:    0.18,
			trimColor:    mpylsHexRGB("#d4a748"),
			trimRough:    0.22,
			trimMetal:    0.94,
			frameColor:   mpylsHexRGB("#242a34"),
			frameRough:   0.42,
			frameMetal:   0.78,
			conduitColor: mpylsHexRGB("#3c4a58"),
			conduitRough: 0.34,
			conduitMetal: 0.84,
			hazardColor:  mpylsHexRGB("#18202a"),
			hazardRough:  0.30,
			hazardMetal:  0.60,
			coreColor:    mpylsHexRGB("#34f0ff"),
			coreDimColor: mpylsHexRGB("#193b42"),
			coreEmit:     [3]float32{0.50, 3.10, 3.80},
			coreRough:    0.10,
			accentColor:  mpylsHexRGB("#7ef6ff"),
			accentDim:    mpylsHexRGB("#223a40"),
			accentEmit:   [3]float32{1.20, 2.75, 3.20},
			accentRough:  0.14,
		}
	}
}

// -----------------------------------------------------------------------------
// Model Assembly & GLB Export
// -----------------------------------------------------------------------------

type mpylsBuckets struct {
	hull    *mpylsSubmesh
	trim    *mpylsSubmesh
	frame   *mpylsSubmesh
	conduit *mpylsSubmesh
	hazard  *mpylsSubmesh
	core    *mpylsSubmesh
	accent  *mpylsSubmesh
}

func mpylsNewBuckets() *mpylsBuckets {
	return &mpylsBuckets{
		hull:    &mpylsSubmesh{},
		trim:    &mpylsSubmesh{},
		frame:   &mpylsSubmesh{},
		conduit: &mpylsSubmesh{},
		hazard:  &mpylsSubmesh{},
		core:    &mpylsSubmesh{},
		accent:  &mpylsSubmesh{},
	}
}

func (b *mpylsBuckets) all() []*mpylsSubmesh {
	return []*mpylsSubmesh{b.hull, b.trim, b.frame, b.conduit, b.hazard, b.core, b.accent}
}

func mpylsBuildModel(opts mpylsOptions) (*scenemodel.Built, mpylsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mpylsDefaultStyle
	}
	if !mpylsValidStyle(style) {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mpylsStyleDefaults(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if !mpylsIsFinite(width) || width < mpylsMinWidth || width > mpylsMaxWidth {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: width out of range [%v, %v]: %v", mpylsMinWidth, mpylsMaxWidth, width)
	}
	if !mpylsIsFinite(depth) || depth < mpylsMinDepth || depth > mpylsMaxDepth {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: depth out of range [%v, %v]: %v", mpylsMinDepth, mpylsMaxDepth, depth)
	}
	if !mpylsIsFinite(height) || height < mpylsMinHeight || height > mpylsMaxHeight {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: height out of range [%v, %v]: %v", mpylsMinHeight, mpylsMaxHeight, height)
	}

	b := mpylsNewBuckets()
	rng := mpylsNewRNG(opts.Seed)

	switch style {
	case "alien":
		mpylsBuildAlien(b, rng, width, depth, height, opts.Lit)
	case "relay":
		mpylsBuildRelay(b, rng, width, depth, height, opts.Lit)
	case "cyber":
		mpylsBuildCyber(b, rng, width, depth, height, opts.Lit)
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, m := range b.all() {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: style %q produced no geometry", style)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range b.all() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mpylsPaletteForStyle(style)
	coreCol := pal.coreDimColor
	coreEmit := math3d.Vec3{}
	accentCol := pal.accentDim
	accentEmit := math3d.Vec3{}
	if opts.Lit {
		coreCol = pal.coreColor
		coreEmit = math3d.Vec3{X: pal.coreEmit[0], Y: pal.coreEmit[1], Z: pal.coreEmit[2]}
		accentCol = pal.accentColor
		accentEmit = math3d.Vec3{X: pal.accentEmit[0], Y: pal.accentEmit[1], Z: pal.accentEmit[2]}
	}

	type mpylsSlot struct {
		name string
		mesh *mpylsSubmesh
		mat  scenemodel.Material
	}

	slots := []mpylsSlot{
		{
			name: "pylon_hull",
			mesh: b.hull,
			mat: scenemodel.Material{
				Name:      "pylon_hull",
				BaseColor: math3d.Vec4{X: float32(pal.hullColor[0]), Y: float32(pal.hullColor[1]), Z: float32(pal.hullColor[2]), W: 1.0},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_trim",
			mesh: b.trim,
			mat: scenemodel.Material{
				Name:      "pylon_trim",
				BaseColor: math3d.Vec4{X: float32(pal.trimColor[0]), Y: float32(pal.trimColor[1]), Z: float32(pal.trimColor[2]), W: 1.0},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_frame",
			mesh: b.frame,
			mat: scenemodel.Material{
				Name:      "pylon_frame",
				BaseColor: math3d.Vec4{X: float32(pal.frameColor[0]), Y: float32(pal.frameColor[1]), Z: float32(pal.frameColor[2]), W: 1.0},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_conduit",
			mesh: b.conduit,
			mat: scenemodel.Material{
				Name:      "pylon_conduit",
				BaseColor: math3d.Vec4{X: float32(pal.conduitColor[0]), Y: float32(pal.conduitColor[1]), Z: float32(pal.conduitColor[2]), W: 1.0},
				Roughness: pal.conduitRough,
				Metallic:  pal.conduitMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_hazard",
			mesh: b.hazard,
			mat: scenemodel.Material{
				Name:      "pylon_hazard",
				BaseColor: math3d.Vec4{X: float32(pal.hazardColor[0]), Y: float32(pal.hazardColor[1]), Z: float32(pal.hazardColor[2]), W: 1.0},
				Roughness: pal.hazardRough,
				Metallic:  pal.hazardMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_energy_core",
			mesh: b.core,
			mat: scenemodel.Material{
				Name:      "pylon_energy_core",
				BaseColor: math3d.Vec4{X: float32(coreCol[0]), Y: float32(coreCol[1]), Z: float32(coreCol[2]), W: 1.0},
				Roughness: pal.coreRough,
				Metallic:  0.05,
				Emissive:  coreEmit,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "pylon_status_accent",
			mesh: b.accent,
			mat: scenemodel.Material{
				Name:      "pylon_status_accent",
				BaseColor: math3d.Vec4{X: float32(accentCol[0]), Y: float32(accentCol[1]), Z: float32(accentCol[2]), W: 1.0},
				Roughness: pal.accentRough,
				Metallic:  0.05,
				Emissive:  accentEmit,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		for _, v := range sl.mesh.positions {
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
		matNames = append(matNames, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pylonscifi")
	if err := root.AddChild(node); err != nil {
		return nil, mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pylonscifi": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pylonscifi",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mpylsReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mpylsCleanVec3(bMin),
		BoundsMax: mpylsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpylsWriteGLB(outPath string, opts mpylsOptions) (mpylsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpylsReport{}, errors.New("gen mesh pylonscifi: output path is required")
	}

	built, rep, err := mpylsBuildModel(opts)
	if err != nil {
		return mpylsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: mkdir: %w", err)
	}
	if err := mpylsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpylsReport{}, fmt.Errorf("gen mesh pylonscifi: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Alien — Gilded Gold-and-White Tri-Petal Cradle & Psionic Crystal
// -----------------------------------------------------------------------------

func mpylsBuildAlien(b *mpylsBuckets, rng *mpylsRNG, width, depth, height float64, lit bool) {
	rx := width * 0.50
	rz := depth * 0.50
	rBase := math.Min(rx, rz)

	// 1. Anchored hexagonal armored base pedestal.
	baseH := height * 0.14
	mpylsAddEllipticPrism(b.frame, 0, 0, 0, baseH*0.28, rx*0.92, rz*0.92, rx*0.86, rz*0.86, 6, 0, false)
	mpylsAddEllipticPrism(b.hull, 0, 0, baseH*0.28, baseH*0.78, rx*0.82, rz*0.82, rx*0.64, rz*0.64, 6, math.Pi/6, false)
	mpylsAddEllipticPrism(b.trim, 0, 0, baseH*0.76, baseH*0.96, rx*0.66, rz*0.66, rx*0.56, rz*0.56, 6, math.Pi/6, false)
	// Central recessed psionic emitter well.
	mpylsAddEllipticPrism(b.hazard, 0, 0, baseH*0.94, baseH*1.04, rx*0.44, rz*0.44, rx*0.38, rz*0.38, 6, 0, false)
	mpylsAddEllipticPrism(b.core, 0, 0, baseH*1.02, baseH*1.12, rx*0.30, rz*0.30, rx*0.20, rz*0.20, 6, 0, false)

	// 2. Three heavy ground stabilizer buttresses & curved tri-petal cradle arms (120 deg apart).
	crystalCenterY := height * 0.53
	crystalHalfH := height * 0.24
	crystalRad := rBase * 0.24
	crystalYaw := rng.Range(0, math.Pi/3)

	petalSegs := 7
	for arm := 0; arm < 3; arm++ {
		ang := float64(arm)*(2*math.Pi/3) + math.Pi/6
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Ground stabilizer buttress foot.
		footOuter := mpylsPt(ca*rx*1.00, 0, sa*rz*1.00)
		footMid := mpylsPt(ca*rx*0.84, baseH*0.55, sa*rz*0.84)
		footInner := mpylsPt(ca*rx*0.54, baseH*0.96, sa*rz*0.54)
		mpylsAddOrientedBox(b.frame, footOuter, footMid, rBase*0.22, baseH*0.24)
		mpylsAddOrientedBox(b.hull, footMid, footInner, rBase*0.20, baseH*0.22)
		mpylsAddOrientedBox(b.trim,
			mpylsPt(ca*rx*0.98, baseH*0.14, sa*rz*0.98),
			mpylsPt(ca*rx*0.58, baseH*1.02, sa*rz*0.58),
			rBase*0.07, baseH*0.08,
		)
		// Anchor shoe pad grounded at y = 0.
		mpylsAddOrientedBox(b.trim,
			mpylsPt(ca*rx*1.02, 0.04, sa*rz*1.02),
			mpylsPt(ca*rx*0.82, 0.04, sa*rz*0.82),
			rBase*0.26, 0.08,
		)
		// Glowing conduit channel along buttress spine.
		mpylsAddOrientedBox(b.accent,
			mpylsPt(ca*rx*0.88, baseH*0.42, sa*rz*0.88),
			mpylsPt(ca*rx*0.54, baseH*0.98, sa*rz*0.54),
			rBase*0.04, baseH*0.04,
		)

		// Sweeping curved tri-petal cradle arm rising from base to upper crown.
		pts := make([]math3d.Vec3, petalSegs+1)
		for s := 0; s <= petalSegs; s++ {
			t := float64(s) / float64(petalSegs)
			// Bulge outward near t=0.45, curve inward toward crown at t=1.0.
			radFactor := 0.56 + 0.34*math.Sin(t*math.Pi*0.92) - 0.16*t*t
			py := baseH*0.86 + t*(height*0.76)
			pts[s] = mpylsPt(ca*rx*radFactor, py, sa*rz*radFactor)
		}

		for s := 0; s < petalSegs; s++ {
			tMid := (float64(s) + 0.5) / float64(petalSegs)
			taper := 1.0 - 0.48*tMid
			segW := rBase * 0.22 * taper
			segD := rBase * 0.13 * taper
			p0, p1 := pts[s], pts[s+1]

			// Outer ceramic-white hull petal.
			mpylsAddOrientedBox(b.hull, p0, p1, segW, segD)
			// Gilded gold side trim moldings.
			mpylsAddOrientedBox(b.trim, p0, p1, segW*1.12, segD*0.44)
			// Inner dark structural spine facing crystal.
			inOff := -rBase * 0.06 * taper
			mpylsAddOrientedBox(b.frame,
				mpylsShiftRadial(p0, ca, sa, inOff),
				mpylsShiftRadial(p1, ca, sa, inOff),
				segW*0.58, segD*0.55,
			)
			// Vertical accent light strip embedded on outer spine.
			outOff := rBase * 0.06 * taper
			mpylsAddOrientedBox(b.accent,
				mpylsShiftRadial(p0, ca, sa, outOff),
				mpylsShiftRadial(p1, ca, sa, outOff),
				segW*0.18, segD*0.26,
			)
		}

		// Inner resonator chevron prongs pointing toward crystal waist.
		midPt := pts[petalSegs/2]
		prongTip := mpylsPt(ca*rx*0.42, crystalCenterY, sa*rz*0.42)
		mpylsAddOrientedBox(b.trim, midPt, prongTip, rBase*0.07, rBase*0.06)
		mpylsAddOrientedBox(b.conduit,
			mpylsPt(ca*rx*0.64, baseH*0.95, sa*rz*0.64),
			midPt,
			rBase*0.045, rBase*0.045,
		)

		// Upper gilded crown spire curving inward above the crystal.
		tipPt := pts[petalSegs]
		crownPeak := mpylsPt(ca*rx*0.24, height*0.96, sa*rz*0.24)
		mpylsAddOrientedBox(b.trim, tipPt, crownPeak, rBase*0.09, rBase*0.07)
		mpylsAddOrientedBox(b.hull, tipPt, mpylsLerp3(tipPt, crownPeak, 0.55), rBase*0.12, rBase*0.05)

		// Active psionic energy filaments when lit.
		if lit {
			upperApex := mpylsPt(0, crystalCenterY+crystalHalfH*0.88, 0)
			lowerApex := mpylsPt(0, crystalCenterY-crystalHalfH*0.88, 0)
			mpylsAddOrientedBox(b.core, crownPeak, upperApex, rBase*0.022, rBase*0.022)
			mpylsAddOrientedBox(b.core, footInner, lowerApex, rBase*0.022, rBase*0.022)
		}
	}

	// 3. Hovering faceted cyan psionic crystal (double-terminated octagonal bipyramid).
	mpylsAddCrystal(b.core, 0, crystalCenterY, 0, crystalRad, crystalRad, crystalHalfH, 8, crystalYaw)
	// Gilded floating waist collar bands around crystal center.
	mpylsAddTorus(b.trim, 0, crystalCenterY, 0, crystalRad*1.65, rBase*0.032, 24, 8, 0.32+rng.Range(-0.08, 0.08), -0.22, crystalYaw)
	mpylsAddTorus(b.accent, 0, crystalCenterY, 0, crystalRad*1.92, rBase*0.018, 24, 6, -0.38, 0.28+rng.Range(-0.08, 0.08), crystalYaw+0.7)

	// 4. Floating capstone prism at apex.
	mpylsAddCrystal(b.core, 0, height*0.965, 0, rBase*0.075, rBase*0.075, height*0.035, 6, crystalYaw+math.Pi/6)
}

// -----------------------------------------------------------------------------
// Style 2: Relay — Rugged Gunmetal Military Shield-Relay Tower
// -----------------------------------------------------------------------------

func mpylsBuildRelay(b *mpylsBuckets, rng *mpylsRNG, width, depth, height float64, lit bool) {
	rx := width * 0.50
	rz := depth * 0.50
	rBase := math.Min(rx, rz)

	// 1. Anchored octagonal armored base pedestal with hazard striping.
	baseH := height * 0.13
	mpylsAddEllipticPrism(b.frame, 0, 0, 0, baseH*0.35, rx*0.94, rz*0.94, rx*0.90, rz*0.90, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.hazard, 0, 0, baseH*0.35, baseH*0.50, rx*0.91, rz*0.91, rx*0.88, rz*0.88, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.hull, 0, 0, baseH*0.50, baseH*1.00, rx*0.84, rz*0.84, rx*0.66, rz*0.66, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.trim, 0, 0, baseH*0.96, baseH*1.12, rx*0.68, rz*0.68, rx*0.62, rz*0.62, 8, math.Pi/8, false)

	// 2. Four diagonal ground stabilizer buttresses & heavy catenary power cables.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Ground anchor pad & angled buttress strut.
		mpylsAddOrientedBox(b.frame,
			mpylsPt(ca*rx*1.00, 0.05, sa*rz*1.00),
			mpylsPt(ca*rx*0.76, 0.05, sa*rz*0.76),
			rBase*0.24, 0.10,
		)
		mpylsAddOrientedBox(b.hull,
			mpylsPt(ca*rx*0.94, 0.08, sa*rz*0.94),
			mpylsPt(ca*rx*0.44, baseH*1.75, sa*rz*0.44),
			rBase*0.18, rBase*0.16,
		)
		mpylsAddOrientedBox(b.hazard,
			mpylsPt(ca*rx*0.88, baseH*0.35, sa*rz*0.88),
			mpylsPt(ca*rx*0.72, baseH*0.75, sa*rz*0.72),
			rBase*0.20, rBase*0.06,
		)

		// Heavy curved power cable running from base junction box up into lower tower collar.
		cPts := []math3d.Vec3{
			mpylsPt(ca*rx*0.78, baseH*0.38, sa*rz*0.78),
			mpylsPt(ca*rx*0.70, baseH*1.15, sa*rz*0.70),
			mpylsPt(ca*rx*0.54, height*0.28, sa*rz*0.54),
			mpylsPt(ca*rx*0.38, height*0.36, sa*rz*0.38),
		}
		mpylsAddTube(b.conduit, cPts, rBase*0.036, 8)
	}

	// 3. Central gunmetal reactor mast & pulsing blue capacitor rings.
	shaftY0 := baseH * 1.10
	shaftY1 := height * 0.74
	mpylsAddEllipticPrism(b.hull, 0, 0, shaftY0, shaftY1, rx*0.34, rz*0.34, rx*0.26, rz*0.26, 8, math.Pi/8, false)
	// Inner glowing plasma column core.
	mpylsAddEllipticPrism(b.core, 0, 0, shaftY0+height*0.03, shaftY1-height*0.02, rx*0.36, rz*0.36, rx*0.28, rz*0.28, 8, math.Pi/8, true)

	ringCount := 5
	for r := 0; r < ringCount; r++ {
		t := (float64(r) + 0.5) / float64(ringCount)
		ry := shaftY0 + t*(shaftY1-shaftY0)
		rad := rBase * (0.44 - 0.08*t)
		// Pulsing blue capacitor torus ring.
		mpylsAddTorus(b.core, 0, ry, 0, rad, rBase*0.042, 20, 8, 0, 0, 0)
		// Insulator collar above & below each ring.
		mpylsAddEllipticPrism(b.frame, 0, 0, ry-height*0.024, ry-height*0.012, rad*1.04, rad*1.04, rad*1.04, rad*1.04, 8, math.Pi/8, false)
		mpylsAddEllipticPrism(b.trim, 0, 0, ry+height*0.012, ry+height*0.024, rad*1.02, rad*1.02, rad*1.02, rad*1.02, 8, math.Pi/8, false)
	}

	// 4. Four vertical structural rib fins with stacked horizontal cooling radiator fins.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Vertical armor rib spine.
		mpylsAddOrientedBox(b.hull,
			mpylsPt(ca*rx*0.56, shaftY0, sa*rz*0.56),
			mpylsPt(ca*rx*0.44, shaftY1, sa*rz*0.44),
			rBase*0.11, rBase*0.16,
		)
		mpylsAddOrientedBox(b.trim,
			mpylsPt(ca*rx*0.62, shaftY0+height*0.02, sa*rz*0.62),
			mpylsPt(ca*rx*0.50, shaftY1-height*0.02, sa*rz*0.50),
			rBase*0.04, rBase*0.05,
		)

		// Stacked cooling radiator fins along each vertical rib.
		finCount := 8
		for f := 0; f < finCount; f++ {
			ft := (float64(f) + 0.5) / float64(finCount)
			fy := shaftY0 + height*0.05 + ft*(shaftY1-shaftY0-height*0.10)
			rIn := rBase * (0.48 - 0.08*ft)
			rOut := rBase * (0.68 - 0.12*ft)
			mpylsAddOrientedBox(b.frame,
				mpylsPt(ca*rIn, fy, sa*rIn),
				mpylsPt(ca*rOut, fy, sa*rOut),
				rBase*0.18, height*0.012,
			)
		}

		// Active vertical plasma containment rail when lit.
		if lit {
			mpylsAddOrientedBox(b.core,
				mpylsPt(ca*rx*0.42, shaftY0+height*0.04, sa*rz*0.42),
				mpylsPt(ca*rx*0.34, shaftY1-height*0.04, sa*rz*0.34),
				rBase*0.024, rBase*0.024,
			)
		}
	}

	// Side diagnostic terminal box on base with amber status strip.
	mpylsAddBox(b.frame, mpylsPt(rx*0.68, baseH*0.80, 0), mpylsPt(rBase*0.22, baseH*0.58, rBase*0.34))
	mpylsAddBox(b.accent, mpylsPt(rx*0.79, baseH*0.86, 0), mpylsPt(rBase*0.03, baseH*0.18, rBase*0.22))

	// 5. Upper emitter crown & directional shield relay dish.
	crownY0 := shaftY1
	crownY1 := height * 0.82
	mpylsAddEllipticPrism(b.hull, 0, 0, crownY0, crownY1, rx*0.46, rz*0.46, rx*0.56, rz*0.56, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.hazard, 0, 0, crownY0+height*0.015, crownY0+height*0.035, rx*0.50, rz*0.50, rx*0.52, rz*0.52, 8, math.Pi/8, false)

	// Four upward-angled projector pylons around upper dish.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		ca, sa := math.Cos(ang), math.Sin(ang)
		mpylsAddOrientedBox(b.trim,
			mpylsPt(ca*rx*0.46, crownY1, sa*rz*0.46),
			mpylsPt(ca*rx*0.60, height*0.94, sa*rz*0.60),
			rBase*0.08, rBase*0.08,
		)
		mpylsAddBox(b.accent, mpylsPt(ca*rx*0.60, height*0.95, sa*rz*0.60), mpylsPt(rBase*0.06, height*0.025, rBase*0.06))
	}

	// Upper parabolic shield dish + central dipole spire.
	dishTilt := rng.Range(-0.12, 0.12)
	dishYaw := rng.Range(0, math.Pi*2)
	mpylsAddDish(b.trim, 0, crownY1+height*0.03, 0, rBase*0.52, height*0.06, 16, 4, dishTilt, dishYaw)
	mpylsAddEllipticPrism(b.frame, 0, 0, crownY1, height*0.96, rBase*0.06, rBase*0.06, rBase*0.03, rBase*0.03, 8, 0, true)
	mpylsAddEllipticPrism(b.core, 0, 0, height*0.94, height*1.00, rBase*0.075, rBase*0.075, rBase*0.02, rBase*0.02, 8, 0, true)
}

// -----------------------------------------------------------------------------
// Style 3: Cyber — Brutalist Dark-Steel High-Voltage Street Conduit Pillar
// -----------------------------------------------------------------------------

func mpylsBuildCyber(b *mpylsBuckets, rng *mpylsRNG, width, depth, height float64, lit bool) {
	rx := width * 0.50
	rz := depth * 0.50
	rBase := math.Min(rx, rz)

	// 1. Anchored brutalist chamfered dark-steel street pedestal with curb hazard stripes.
	baseH := height * 0.14
	mpylsAddEllipticPrism(b.frame, 0, 0, 0, baseH*0.26, rx*0.96, rz*0.96, rx*0.94, rz*0.94, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.hazard, 0, 0, baseH*0.26, baseH*0.40, rx*0.92, rz*0.92, rx*0.90, rz*0.90, 8, math.Pi/8, false)
	mpylsAddEllipticPrism(b.hull, 0, 0, baseH*0.40, baseH*1.00, rx*0.86, rz*0.86, rx*0.72, rz*0.72, 8, math.Pi/8, false)

	// 2. Four squat industrial stabilizer buttresses + street-level transformer canisters.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		ca, sa := math.Cos(ang), math.Sin(ang)
		mpylsAddOrientedBox(b.frame,
			mpylsPt(ca*rx*0.98, 0.05, sa*rz*0.98),
			mpylsPt(ca*rx*0.64, baseH*0.95, sa*rz*0.64),
			rBase*0.20, rBase*0.18,
		)
		mpylsAddBox(b.trim, mpylsPt(ca*rx*0.96, 0.05, sa*rz*0.96), mpylsPt(rBase*0.18, 0.10, rBase*0.18))
	}

	// Cylindrical ribbed transformer canisters mounted on two opposite flanks.
	for side := -1.0; side <= 1.0; side += 2.0 {
		cx := side * rx * 0.68
		canY0 := baseH * 0.42
		canY1 := height * 0.34
		canR := rBase * 0.20
		mpylsAddEllipticPrism(b.frame, cx, 0, canY0, canY1, canR, canR, canR, canR, 12, 0, true)
		mpylsAddEllipticPrism(b.trim, cx, 0, canY1, canY1+height*0.025, canR*1.06, canR*1.06, canR*0.88, canR*0.88, 12, 0, true)
		// Cooling ribs on transformer canister.
		for k := 0; k < 4; k++ {
			ry := canY0 + (float64(k)+0.5)/4.0*(canY1-canY0)
			mpylsAddTorus(b.hull, cx, ry, 0, canR*1.04, rBase*0.022, 16, 6, 0, 0, 0)
		}
		// Curved copper feed pipe from canister into main shaft.
		feedPts := []math3d.Vec3{
			mpylsPt(cx, canY1+height*0.02, 0),
			mpylsPt(cx, canY1+height*0.08, 0),
			mpylsPt(side*rx*0.42, canY1+height*0.10, 0),
		}
		mpylsAddTube(b.conduit, feedPts, rBase*0.032, 8)
	}

	// 3. Brutalist dark-steel monolithic conduit shaft with recessed channels & exposed copper busbars.
	shaftY0 := baseH * 0.96
	shaftY1 := height * 0.80
	// Inner glowing neon magenta plasma conduit tube.
	mpylsAddEllipticPrism(b.core, 0, 0, shaftY0+height*0.02, shaftY1-height*0.02, rx*0.30, rz*0.30, rx*0.26, rz*0.26, 8, math.Pi/8, true)

	// Segmented armored hull blocks framing the plasma conduit.
	segCount := 4
	for s := 0; s < segCount; s++ {
		t0 := float64(s) / float64(segCount)
		t1 := (float64(s) + 0.78) / float64(segCount)
		y0 := shaftY0 + t0*(shaftY1-shaftY0)
		y1 := shaftY0 + t1*(shaftY1-shaftY0)
		radScale := 1.0 - 0.14*t0
		mpylsAddEllipticPrism(b.hull, 0, 0, y0, y1, rx*0.46*radScale, rz*0.46*radScale, rx*0.44*radScale, rz*0.44*radScale, 4, math.Pi/4, false)
		// Recessed dark collar between blocks.
		mpylsAddEllipticPrism(b.frame, 0, 0, y1, y1+height*0.028, rx*0.38*radScale, rz*0.38*radScale, rx*0.38*radScale, rz*0.38*radScale, 8, math.Pi/8, false)
	}

	// Four pairs of exposed vertical copper high-voltage busbars with standoff insulators.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca // tangent vector for twin busbars

		for pair := -1.0; pair <= 1.0; pair += 2.0 {
			bx := ca*rx*0.50 + tx*pair*rBase*0.09
			bz := sa*rz*0.50 + tz*pair*rBase*0.09
			mpylsAddOrientedBox(b.conduit,
				mpylsPt(bx, shaftY0+height*0.02, bz),
				mpylsPt(bx*0.90, shaftY1-height*0.02, bz*0.90),
				rBase*0.036, rBase*0.036,
			)
		}
		// Ceramic/dark standoff brackets holding busbars.
		for st := 0; st < 4; st++ {
			ft := (float64(st) + 0.5) / 4.0
			sy := shaftY0 + ft*(shaftY1-shaftY0)
			rMid := rBase * (0.48 - 0.04*ft)
			mpylsAddOrientedBox(b.trim,
				mpylsPt(ca*rMid*0.76, sy, sa*rMid*0.76),
				mpylsPt(ca*rMid*1.12, sy, sa*rMid*1.12),
				rBase*0.24, height*0.018,
			)
		}
	}

	// 4. Projecting holographic status panels (magenta & amber) around mid-upper shaft.
	holoY := height * 0.58
	holoH := height * 0.22
	holoW := rBase * 0.44
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca

		// Support arm from shaft to panel frame.
		mpylsAddOrientedBox(b.frame,
			mpylsPt(ca*rx*0.36, holoY, sa*rz*0.36),
			mpylsPt(ca*rx*0.68, holoY, sa*rz*0.68),
			rBase*0.07, rBase*0.07,
		)
		// Panel backing frame.
		p0 := mpylsPt(ca*rx*0.70-tx*holoW*0.5, holoY, sa*rz*0.70-tz*holoW*0.5)
		p1 := mpylsPt(ca*rx*0.70+tx*holoW*0.5, holoY, sa*rz*0.70+tz*holoW*0.5)
		mpylsAddOrientedBox(b.frame, p0, p1, holoH*1.08, rBase*0.045)

		// Alternating glowing magenta (core) and amber (accent) status display face.
		target := b.accent
		if i%2 == 0 {
			target = b.core
		}
		f0 := mpylsPt(ca*rx*0.73-tx*holoW*0.44, holoY, sa*rz*0.73-tz*holoW*0.44)
		f1 := mpylsPt(ca*rx*0.73+tx*holoW*0.44, holoY, sa*rz*0.73+tz*holoW*0.44)
		mpylsAddOrientedBox(target, f0, f1, holoH*0.88, rBase*0.022)

		// Floating holographic telemetry projection bars when lit.
		if lit {
			for bar := 0; bar < 3; bar++ {
				by := holoY - holoH*0.28 + float64(bar)*holoH*0.28
				barScale := 0.26 + 0.14*rng.Float64()
				h0 := mpylsPt(ca*rx*0.80-tx*holoW*barScale, by, sa*rz*0.80-tz*holoW*barScale)
				h1 := mpylsPt(ca*rx*0.80+tx*holoW*barScale, by, sa*rz*0.80+tz*holoW*barScale)
				mpylsAddOrientedBox(b.accent, h0, h1, height*0.016, rBase*0.014)
			}
		}
	}

	// 5. Brutalist upper transformer crown, insulator stack & dual asymmetric whip antennas.
	crownY0 := shaftY1
	crownY1 := height * 0.90
	mpylsAddEllipticPrism(b.hull, 0, 0, crownY0, crownY1, rx*0.52, rz*0.52, rx*0.44, rz*0.44, 4, math.Pi/4, false)
	mpylsAddEllipticPrism(b.hazard, 0, 0, crownY0+height*0.01, crownY0+height*0.028, rx*0.54, rz*0.54, rx*0.52, rz*0.52, 4, math.Pi/4, false)

	// Stacked high-voltage insulator discs on top.
	for d := 0; d < 3; d++ {
		dy := crownY1 + float64(d)*height*0.026
		mpylsAddEllipticPrism(b.trim, 0, 0, dy, dy+height*0.014, rBase*0.22, rBase*0.22, rBase*0.24, rBase*0.24, 12, 0, true)
	}
	// Glowing roof warning strobe.
	mpylsAddEllipticPrism(b.accent, 0, 0, crownY1+height*0.078, crownY1+height*0.10, rBase*0.09, rBase*0.09, rBase*0.06, rBase*0.06, 8, 0, true)

	// Dual asymmetric comms / lightning whip antennas.
	antJitter := rng.Range(-0.04, 0.04) * rBase
	mpylsAddOrientedBox(b.trim,
		mpylsPt(rx*0.26, crownY1, rz*0.18),
		mpylsPt(rx*0.26+antJitter, height*1.00, rz*0.18),
		rBase*0.028, rBase*0.028,
	)
	mpylsAddOrientedBox(b.conduit,
		mpylsPt(-rx*0.24, crownY1, -rz*0.20),
		mpylsPt(-rx*0.24-antJitter, height*0.97, -rz*0.20),
		rBase*0.024, rBase*0.024,
	)
}

// -----------------------------------------------------------------------------
// Low-Level Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mpylsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mpylsPt(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mpylsShiftRadial(p math3d.Vec3, ca, sa, dist float64) math3d.Vec3 {
	return math3d.Vec3{
		X: p.X + float32(ca*dist),
		Y: p.Y,
		Z: p.Z + float32(sa*dist),
	}
}

func mpylsLerp3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mpylsNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-9 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mpylsCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mpylsSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mpylsAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mpylsScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func mpylsAddQuadFlat(m *mpylsSubmesh, p0, p1, p2, p3 math3d.Vec3) {
	n := mpylsNormalize(mpylsCross(mpylsSub(p1, p0), mpylsSub(p2, p0)))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mpylsAddTriFlat(m *mpylsSubmesh, p0, p1, p2 math3d.Vec3) {
	n := mpylsNormalize(mpylsCross(mpylsSub(p1, p0), mpylsSub(p2, p0)))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2)
}

func mpylsAddBox(m *mpylsSubmesh, center, size math3d.Vec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	cx, cy, cz := center.X, center.Y, center.Z

	v000 := math3d.Vec3{X: cx - hx, Y: cy - hy, Z: cz - hz}
	v100 := math3d.Vec3{X: cx + hx, Y: cy - hy, Z: cz - hz}
	v110 := math3d.Vec3{X: cx + hx, Y: cy + hy, Z: cz - hz}
	v010 := math3d.Vec3{X: cx - hx, Y: cy + hy, Z: cz - hz}
	v001 := math3d.Vec3{X: cx - hx, Y: cy - hy, Z: cz + hz}
	v101 := math3d.Vec3{X: cx + hx, Y: cy - hy, Z: cz + hz}
	v111 := math3d.Vec3{X: cx + hx, Y: cy + hy, Z: cz + hz}
	v011 := math3d.Vec3{X: cx - hx, Y: cy + hy, Z: cz + hz}

	mpylsAddQuadFlat(m, v001, v101, v111, v011) // +Z
	mpylsAddQuadFlat(m, v100, v000, v010, v110) // -Z
	mpylsAddQuadFlat(m, v101, v100, v110, v111) // +X
	mpylsAddQuadFlat(m, v000, v001, v011, v010) // -X
	mpylsAddQuadFlat(m, v011, v111, v110, v010) // +Y
	mpylsAddQuadFlat(m, v000, v100, v101, v001) // -Y
}

// mpylsAddOrientedBox builds a rectangular beam from p0 to p1 with cross-section w x h.
func mpylsAddOrientedBox(m *mpylsSubmesh, p0, p1 math3d.Vec3, w, h float64) {
	axis := mpylsSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-6 {
		return
	}
	fwd := mpylsScale(axis, float32(1.0/length))
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mpylsNormalize(mpylsCross(up, fwd))
	trueUp := mpylsNormalize(mpylsCross(fwd, right))

	hw := float32(w * 0.5)
	hh := float32(h * 0.5)
	rVec := mpylsScale(right, hw)
	uVec := mpylsScale(trueUp, hh)

	c := func(base math3d.Vec3, sr, su float32) math3d.Vec3 {
		return mpylsAdd(base, mpylsAdd(mpylsScale(rVec, sr), mpylsScale(uVec, su)))
	}

	b0 := c(p0, -1, -1)
	b1 := c(p0, 1, -1)
	b2 := c(p0, 1, 1)
	b3 := c(p0, -1, 1)
	t0 := c(p1, -1, -1)
	t1 := c(p1, 1, -1)
	t2 := c(p1, 1, 1)
	t3 := c(p1, -1, 1)

	mpylsAddQuadFlat(m, b3, b2, b1, b0) // start cap
	mpylsAddQuadFlat(m, t0, t1, t2, t3) // end cap
	mpylsAddQuadFlat(m, b0, b1, t1, t0) // bottom
	mpylsAddQuadFlat(m, b1, b2, t2, t1) // right
	mpylsAddQuadFlat(m, b2, b3, t3, t2) // top
	mpylsAddQuadFlat(m, b3, b0, t0, t3) // left
}

func mpylsAddEllipticPrism(m *mpylsSubmesh, cx, cz, y0, y1, rxBot, rzBot, rxTop, rzTop float64, sides int, yaw float64, smooth bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	step := 2 * math.Pi / float64(sides)
	botPts := make([]math3d.Vec3, sides)
	topPts := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		a := yaw + float64(i)*step
		ca, sa := math.Cos(a), math.Sin(a)
		botPts[i] = mpylsPt(cx+ca*rxBot, y0, cz+sa*rzBot)
		topPts[i] = mpylsPt(cx+ca*rxTop, y1, cz+sa*rzTop)
	}

	if smooth {
		base := uint32(len(m.positions))
		for i := 0; i <= sides; i++ {
			idx := i % sides
			a := yaw + float64(idx)*step
			ca, sa := math.Cos(a), math.Sin(a)
			n := mpylsNormalize(math3d.Vec3{X: float32(ca), Y: 0, Z: float32(sa)})
			u := float32(i) / float32(sides)
			m.positions = append(m.positions, botPts[idx], topPts[idx])
			m.normals = append(m.normals, n, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
		}
		for i := 0; i < sides; i++ {
			i0 := base + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			m.indices = append(m.indices, i0, i3, i2, i0, i1, i3)
		}
	} else {
		for i := 0; i < sides; i++ {
			ni := (i + 1) % sides
			mpylsAddQuadFlat(m, botPts[i], botPts[ni], topPts[ni], topPts[i])
		}
	}

	// Bottom cap (-Y) and Top cap (+Y).
	cBot := mpylsPt(cx, y0, cz)
	cTop := mpylsPt(cx, y1, cz)
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		mpylsAddTriFlat(m, cBot, botPts[ni], botPts[i])
		mpylsAddTriFlat(m, cTop, topPts[i], topPts[ni])
	}
}

func mpylsAddCrystal(m *mpylsSubmesh, cx, cy, cz, rx, rz, halfH float64, sides int, yaw float64) {
	if sides < 3 || halfH <= 0 {
		return
	}
	step := 2 * math.Pi / float64(sides)
	waistUpper := cy + halfH*0.20
	waistLower := cy - halfH*0.20
	apexTop := mpylsPt(cx, cy+halfH, cz)
	apexBot := mpylsPt(cx, cy-halfH, cz)

	upRing := make([]math3d.Vec3, sides)
	loRing := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		a := yaw + float64(i)*step
		ca, sa := math.Cos(a), math.Sin(a)
		upRing[i] = mpylsPt(cx+ca*rx, waistUpper, cz+sa*rz)
		loRing[i] = mpylsPt(cx+ca*rx*0.92, waistLower, cz+sa*rz*0.92)
	}

	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		mpylsAddQuadFlat(m, loRing[i], loRing[ni], upRing[ni], upRing[i])
		mpylsAddTriFlat(m, upRing[i], upRing[ni], apexTop)
		mpylsAddTriFlat(m, loRing[ni], loRing[i], apexBot)
	}
}

func mpylsAddTorus(m *mpylsSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, tiltX, tiltZ, yaw float64) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	ctX, stX := math.Cos(tiltX), math.Sin(tiltX)
	ctZ, stZ := math.Cos(tiltZ), math.Sin(tiltZ)
	cY, sY := math.Cos(yaw), math.Sin(yaw)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Rotate around X, then Z, then Y.
		y1 := y*ctX - z*stX
		z1 := y*stX + z*ctX
		x2 := x*ctZ - y1*stZ
		y2 := x*stZ + y1*ctZ
		x3 := x2*cY + z1*sY
		z3 := -x2*sY + z1*cY
		return math3d.Vec3{X: float32(x3), Y: float32(y2), Z: float32(z3)}
	}

	base := uint32(len(m.positions))
	stride := minSegs + 1
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx := r * ct
			ly := minorR * sp
			lz := r * st
			pRot := rot(lx, ly, lz)
			nRot := mpylsNormalize(rot(cp*ct, sp, cp*st))
			m.positions = append(m.positions, math3d.Vec3{
				X: pRot.X + float32(cx),
				Y: pRot.Y + float32(cy),
				Z: pRot.Z + float32(cz),
			})
			m.normals = append(m.normals, nRot)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			i0 := base + uint32(i*stride+j)
			i1 := base + uint32((i+1)*stride+j)
			i2 := base + uint32((i+1)*stride+j+1)
			i3 := base + uint32(i*stride+j+1)
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}
}

func mpylsAddDish(m *mpylsSubmesh, cx, cy, cz, radius, depth float64, segs, rings int, tiltX, yaw float64) {
	if segs < 6 || rings < 2 {
		return
	}
	ctX, stX := math.Cos(tiltX), math.Sin(tiltX)
	cY, sY := math.Cos(yaw), math.Sin(yaw)

	xform := func(x, y, z float64) math3d.Vec3 {
		y1 := y*ctX - z*stX
		z1 := y*stX + z*ctX
		x2 := x*cY + z1*sY
		z2 := -x*sY + z1*cY
		return math3d.Vec3{
			X: float32(cx + x2),
			Y: float32(cy + y1),
			Z: float32(cz + z2),
		}
	}

	thick := depth * 0.25
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		rad0, rad1 := radius*t0, radius*t1
		y0, y1 := depth*t0*t0, depth*t1*t1

		for s := 0; s < segs; s++ {
			a0 := float64(s) * 2 * math.Pi / float64(segs)
			a1 := float64(s+1) * 2 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Inner concave face.
			p00 := xform(rad0*c0, y0, rad0*s0)
			p01 := xform(rad0*c1, y0, rad0*s1)
			p10 := xform(rad1*c0, y1, rad1*s0)
			p11 := xform(rad1*c1, y1, rad1*s1)
			if r == 0 {
				mpylsAddTriFlat(m, p00, p11, p10)
			} else {
				mpylsAddQuadFlat(m, p00, p01, p11, p10)
			}

			// Outer convex shell.
			q00 := xform(rad0*c0, y0-thick, rad0*s0)
			q01 := xform(rad0*c1, y0-thick, rad0*s1)
			q10 := xform(rad1*c0, y1-thick, rad1*s0)
			q11 := xform(rad1*c1, y1-thick, rad1*s1)
			if r == 0 {
				mpylsAddTriFlat(m, q00, q10, q11)
			} else {
				mpylsAddQuadFlat(m, q00, q10, q11, q01)
			}

			// Outer rim cap on last ring.
			if r == rings-1 {
				mpylsAddQuadFlat(m, p10, p11, q11, q10)
			}
		}
	}
}

func mpylsAddTube(m *mpylsSubmesh, pts []math3d.Vec3, radius float64, segs int) {
	if len(pts) < 2 || segs < 4 || radius <= 0 {
		return
	}
	rings := make([][]math3d.Vec3, len(pts))
	for i, p := range pts {
		var tan math3d.Vec3
		switch {
		case i == 0:
			tan = mpylsSub(pts[1], pts[0])
		case i == len(pts)-1:
			tan = mpylsSub(pts[i], pts[i-1])
		default:
			tan = mpylsSub(pts[i+1], pts[i-1])
		}
		tan = mpylsNormalize(tan)
		ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
		if math.Abs(float64(tan.Y)) > 0.92 {
			ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
		}
		u := mpylsNormalize(mpylsCross(ref, tan))
		v := mpylsNormalize(mpylsCross(tan, u))

		ring := make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			a := float64(s) * 2 * math.Pi / float64(segs)
			ca, sa := float32(math.Cos(a)*radius), float32(math.Sin(a)*radius)
			ring[s] = mpylsAdd(p, mpylsAdd(mpylsScale(u, ca), mpylsScale(v, sa)))
		}
		rings[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			mpylsAddQuadFlat(m, rings[i][s], rings[i][ns], rings[i+1][ns], rings[i+1][s])
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Utility Helpers
// -----------------------------------------------------------------------------

type mpylsRNG struct {
	state uint64
}

func mpylsNewRNG(seed int64) *mpylsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpylsRNG{state: s}
}

func (r *mpylsRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mpylsRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func (r *mpylsRNG) Range(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mpylsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpylsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpylsHexRGB(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	parseByte := func(b string) float64 {
		var val uint64
		for i := 0; i < 2; i++ {
			val <<= 4
			c := b[i]
			switch {
			case c >= '0' && c <= '9':
				val |= uint64(c - '0')
			case c >= 'a' && c <= 'f':
				val |= uint64(c-'a') + 10
			case c >= 'A' && c <= 'F':
				val |= uint64(c-'A') + 10
			}
		}
		return float64(val) / 255.0
	}
	return [3]float64{parseByte(s[0:2]), parseByte(s[2:4]), parseByte(s[4:6])}
}

func mpylsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpylonscifi-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
