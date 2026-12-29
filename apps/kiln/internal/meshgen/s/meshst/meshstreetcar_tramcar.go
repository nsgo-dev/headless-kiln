package meshst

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

// mtrmcCommand builds the modern-lowfloor, lisbon and doubledeck-pantograph styles of kiln gen mesh streetcar, the models kiln gen mesh tramcar made before it was merged into streetcar.
var mtrmcCommand = &clikit.Command{
	Name:   "meshstreetcar",
	Define: mtrmcDefine,
}

const (
	mtrmcDefaultStyle  = "modern"
	mtrmcDefaultWidth  = 2.45
	mtrmcDefaultDepth  = 13.5
	mtrmcDefaultHeight = 3.85
	mtrmcDefaultOpen   = false
	mtrmcDefaultLit    = true
	mtrmcDefaultSeed   = int64(1)
	mtrmcMaxDim        = 120.0
	mtrmcWheelSegs     = 20
	mtrmcTubeSegs      = 10
)

type mtrmcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mtrmcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
	HasEmissive bool       `json:"hasEmissive"`
}

type mtrmcResult struct {
	clikit.Result
	mtrmcReport
}

func mtrmcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", mtrmcDefaultStyle, "tramcar `style`: modern, lisbon, or doubledeck")
	fs.Float64Var(&width, "width", mtrmcDefaultWidth, "overall tramcar width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mtrmcDefaultDepth, "overall tramcar length along the track in `metres` (> 0)")
	fs.Float64Var(&height, "height", mtrmcDefaultHeight, "overall tramcar height including roof pantograph in `metres` (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", mtrmcDefaultOpen, "open `fraction`, 0 or 1: slide or fold passenger doors open to expose boarding steps and cabin interior")
	fs.BoolVar(&lit, "lit", mtrmcDefaultLit, "enable emissive headlights, taillights, LED destination headsign, and cabin interior glow")
	fs.Int64Var(&seed, "seed", mtrmcDefaultSeed, "deterministic PRNG `seed` for livery and equipment variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh streetcar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh streetcar needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "modern", "lisbon", "doubledeck":
		default:
			return clikit.Usagef("-style must be modern, lisbon, or doubledeck, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mtrmcMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mtrmcMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mtrmcMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mtrmcMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mtrmcMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mtrmcMaxDim, height)
		}

		opts := mtrmcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtrmcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrmcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstreetcar"},
			mtrmcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d, %d bytes)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtrmcPalette struct {
	primaryColor   [3]float64
	primaryRough   float32
	primaryMetal   float32
	secondaryColor [3]float64
	secondaryRough float32
	secondaryMetal float32
	darkMetalColor [3]float64
	darkMetalRough float32
	darkMetalMetal float32
	accentColor    [3]float64
	accentRough    float32
	accentMetal    float32
	glassColor     [3]float64
	glassRough     float32
	glassMetal     float32
	interiorColor  [3]float64
	interiorRough  float32
	interiorMetal  float32
	headlightColor [3]float64
	headlightEmit  float64
	taillightColor [3]float64
	taillightEmit  float64
	signColor      [3]float64
	signEmit       float64
}

func mtrmcPaletteForStyle(style string) mtrmcPalette {
	base := mtrmcPalette{
		darkMetalColor: mtrmcHex(0x26, 0x2b, 0x31), // dark gunmetal bogies, bellows, pantograph
		darkMetalRough: 0.42,
		darkMetalMetal: 0.78,
		glassColor:     mtrmcHex(0x18, 0x2a, 0x38), // tinted panoramic cab & side windows
		glassRough:     0.08,
		glassMetal:     0.18,
		headlightColor: mtrmcHex(0xff, 0xf2, 0xd0),
		headlightEmit:  3.4,
		taillightColor: mtrmcHex(0xe8, 0x20, 0x26),
		taillightEmit:  2.8,
	}
	switch style {
	case "lisbon":
		base.primaryColor = mtrmcHex(0xeb, 0xb4, 0x1e) // glossy heritage Lisbon yellow
		base.primaryRough = 0.24
		base.primaryMetal = 0.14
		base.secondaryColor = mtrmcHex(0xf2, 0xea, 0xd6) // warm heritage ivory-white
		base.secondaryRough = 0.30
		base.secondaryMetal = 0.06
		base.accentColor = mtrmcHex(0xd4, 0xa2, 0x3e) // polished vintage brass
		base.accentRough = 0.22
		base.accentMetal = 0.92
		base.interiorColor = mtrmcHex(0x5c, 0x3c, 0x24) // varnished oak wood benches
		base.interiorRough = 0.56
		base.interiorMetal = 0.04
		base.signColor = mtrmcHex(0xff, 0xd0, 0x64) // warm backlit route destination box
		base.signEmit = 2.4
	case "doubledeck":
		base.primaryColor = mtrmcHex(0x1b, 0x69, 0x42) // classic heritage Hong Kong tram green
		base.primaryRough = 0.26
		base.primaryMetal = 0.16
		base.secondaryColor = mtrmcHex(0xef, 0xe6, 0xcf) // cream upper-deck fascia
		base.secondaryRough = 0.30
		base.secondaryMetal = 0.08
		base.accentColor = mtrmcHex(0xc8, 0xa6, 0x4a) // vintage brass handrails & headlamp bezels
		base.accentRough = 0.24
		base.accentMetal = 0.88
		base.interiorColor = mtrmcHex(0x64, 0x44, 0x2a) // teak wood deck & seating
		base.interiorRough = 0.58
		base.interiorMetal = 0.04
		base.signColor = mtrmcHex(0xff, 0xb8, 0x38) // amber destination board & deck lights
		base.signEmit = 2.6
	default: // modern
		base.primaryColor = mtrmcHex(0x16, 0x7b, 0x8e) // sleek European transit teal
		base.primaryRough = 0.22
		base.primaryMetal = 0.34
		base.secondaryColor = mtrmcHex(0xdc, 0xe3, 0xea) // metallic silver-white roof & livery
		base.secondaryRough = 0.24
		base.secondaryMetal = 0.42
		base.accentColor = mtrmcHex(0xc8, 0xd2, 0xdc) // brushed stainless chrome rails & trim
		base.accentRough = 0.20
		base.accentMetal = 0.90
		base.interiorColor = mtrmcHex(0x3a, 0x44, 0x52) // modern transit floor & blue-grey seating
		base.interiorRough = 0.66
		base.interiorMetal = 0.06
		base.signColor = mtrmcHex(0xff, 0x9e, 0x1c) // amber LED matrix destination display
		base.signEmit = 3.0
	}
	return base
}

type mtrmcMeshSet struct {
	primary   *mtrmcSubmesh
	secondary *mtrmcSubmesh
	darkMetal *mtrmcSubmesh
	accent    *mtrmcSubmesh
	glass     *mtrmcSubmesh
	interior  *mtrmcSubmesh
	headlight *mtrmcSubmesh
	taillight *mtrmcSubmesh
	signGlow  *mtrmcSubmesh
}

func mtrmcNewMeshSet() *mtrmcMeshSet {
	return &mtrmcMeshSet{
		primary:   &mtrmcSubmesh{},
		secondary: &mtrmcSubmesh{},
		darkMetal: &mtrmcSubmesh{},
		accent:    &mtrmcSubmesh{},
		glass:     &mtrmcSubmesh{},
		interior:  &mtrmcSubmesh{},
		headlight: &mtrmcSubmesh{},
		taillight: &mtrmcSubmesh{},
		signGlow:  &mtrmcSubmesh{},
	}
}

func (ms *mtrmcMeshSet) all() []*mtrmcSubmesh {
	return []*mtrmcSubmesh{
		ms.primary,
		ms.secondary,
		ms.darkMetal,
		ms.accent,
		ms.glass,
		ms.interior,
		ms.headlight,
		ms.taillight,
		ms.signGlow,
	}
}

func mtrmcBuild(opts mtrmcOptions) (*scenemodel.Built, mtrmcReport, error) {
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, mtrmcReport{}, fmt.Errorf("gen mesh streetcar: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, mtrmcReport{}, fmt.Errorf("gen mesh streetcar: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mtrmcReport{}, fmt.Errorf("gen mesh streetcar: height must be finite and > 0, got %v", opts.Height)
	}

	ms := mtrmcNewMeshSet()
	rng := mtrmcNewRNG(opts.Seed)

	switch opts.Style {
	case "modern":
		mtrmcBuildModern(ms, rng, opts.Open)
	case "lisbon":
		mtrmcBuildLisbon(ms, rng, opts.Open)
	case "doubledeck":
		mtrmcBuildDoubleDeck(ms, rng, opts.Open)
	default:
		return nil, mtrmcReport{}, fmt.Errorf("gen mesh streetcar: unsupported style %q", opts.Style)
	}

	// Ground cleanly on Y = 0 and scale X/Y/Z to match requested width, height, and depth.
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mtrmcReport{}, errors.New("gen mesh streetcar: generated empty mesh")
	}

	spanX := maxX - minX
	spanY := maxY - minY
	spanZ := maxZ - minZ
	centerX := 0.5 * (minX + maxX)
	centerZ := 0.5 * (minZ + maxZ)

	scaleX := 1.0
	if spanX > 1e-6 {
		scaleX = opts.Width / spanX
	}
	scaleY := 1.0
	if spanY > 1e-6 {
		scaleY = opts.Height / spanY
	}
	scaleZ := 1.0
	if spanZ > 1e-6 {
		scaleZ = opts.Depth / spanZ
	}

	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X = float32((float64(sm.positions[i].X) - centerX) * scaleX)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * scaleY)
			sm.positions[i].Z = float32((float64(sm.positions[i].Z) - centerZ) * scaleZ)
		}
		if math.Abs(scaleX-scaleY) > 1e-6 || math.Abs(scaleX-scaleZ) > 1e-6 {
			invX, invY, invZ := 1.0/scaleX, 1.0/scaleY, 1.0/scaleZ
			for i := range sm.normals {
				nx, ny, nz := mtrmcNormalize3(
					float64(sm.normals[i].X)*invX,
					float64(sm.normals[i].Y)*invY,
					float64(sm.normals[i].Z)*invZ,
				)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	pal := mtrmcPaletteForStyle(opts.Style)
	var headEmit, tailEmit, signEmit math3d.Vec3
	if opts.Lit {
		headEmit = math3d.Vec3{
			X: float32(pal.headlightColor[0] * pal.headlightEmit),
			Y: float32(pal.headlightColor[1] * pal.headlightEmit),
			Z: float32(pal.headlightColor[2] * pal.headlightEmit),
		}
		tailEmit = math3d.Vec3{
			X: float32(pal.taillightColor[0] * pal.taillightEmit),
			Y: float32(pal.taillightColor[1] * pal.taillightEmit),
			Z: float32(pal.taillightColor[2] * pal.taillightEmit),
		}
		signEmit = math3d.Vec3{
			X: float32(pal.signColor[0] * pal.signEmit),
			Y: float32(pal.signColor[1] * pal.signEmit),
			Z: float32(pal.signColor[2] * pal.signEmit),
		}
	}

	type mtrmcGroup struct {
		mesh *mtrmcSubmesh
		mat  scenemodel.Material
	}
	groups := []mtrmcGroup{
		{
			mesh: ms.primary,
			mat: scenemodel.Material{
				Name:      "tramcar_body_primary",
				BaseColor: mtrmcVec4(pal.primaryColor, 1),
				Roughness: pal.primaryRough,
				Metallic:  pal.primaryMetal,
			},
		},
		{
			mesh: ms.secondary,
			mat: scenemodel.Material{
				Name:      "tramcar_body_secondary",
				BaseColor: mtrmcVec4(pal.secondaryColor, 1),
				Roughness: pal.secondaryRough,
				Metallic:  pal.secondaryMetal,
			},
		},
		{
			mesh: ms.darkMetal,
			mat: scenemodel.Material{
				Name:      "tramcar_dark_metal",
				BaseColor: mtrmcVec4(pal.darkMetalColor, 1),
				Roughness: pal.darkMetalRough,
				Metallic:  pal.darkMetalMetal,
			},
		},
		{
			mesh: ms.accent,
			mat: scenemodel.Material{
				Name:      "tramcar_trim_metal",
				BaseColor: mtrmcVec4(pal.accentColor, 1),
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			mesh: ms.glass,
			mat: scenemodel.Material{
				Name:      "tramcar_tinted_glass",
				BaseColor: mtrmcVec4(pal.glassColor, 1),
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			mesh: ms.interior,
			mat: scenemodel.Material{
				Name:      "tramcar_interior",
				BaseColor: mtrmcVec4(pal.interiorColor, 1),
				Roughness: pal.interiorRough,
				Metallic:  pal.interiorMetal,
			},
		},
		{
			mesh: ms.headlight,
			mat: scenemodel.Material{
				Name:      "tramcar_headlight",
				BaseColor: mtrmcVec4(pal.headlightColor, 1),
				Roughness: 0.12,
				Metallic:  0.08,
				Emissive:  headEmit,
			},
		},
		{
			mesh: ms.taillight,
			mat: scenemodel.Material{
				Name:      "tramcar_taillight",
				BaseColor: mtrmcVec4(pal.taillightColor, 1),
				Roughness: 0.16,
				Metallic:  0.08,
				Emissive:  tailEmit,
			},
		},
		{
			mesh: ms.signGlow,
			mat: scenemodel.Material{
				Name:      "tramcar_destination_glow",
				BaseColor: mtrmcVec4(pal.signColor, 1),
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  signEmit,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	hasEmissive := false
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		if g.mat.Emissive.X > 0 || g.mat.Emissive.Y > 0 || g.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		matNames = append(matNames, g.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.WithArea(g.mesh.positions, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tramcar")
	if err := root.AddChild(node); err != nil {
		return nil, mtrmcReport{}, fmt.Errorf("gen mesh streetcar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tramcar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tramcar",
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

	rep := mtrmcReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mtrmcCleanVec3(bMin),
		BoundsMax:   mtrmcCleanVec3(bMax),
		HasEmissive: hasEmissive,
	}
	return built, rep, nil
}

func mtrmcWriteGLB(outPath string, opts mtrmcOptions) (mtrmcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrmcReport{}, errors.New("gen mesh streetcar: output path is required")
	}
	built, rep, err := mtrmcBuild(opts)
	if err != nil {
		return mtrmcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrmcReport{}, fmt.Errorf("gen mesh streetcar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrmcReport{}, fmt.Errorf("gen mesh streetcar: mkdir: %w", err)
	}
	if err := mtrmcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrmcReport{}, fmt.Errorf("gen mesh streetcar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Style Builders ---

// mtrmcBuildModern builds a sleek European low-floor 2-section articulated city tram
// joined by corrugated accordion bellows with sloped panoramic cabs, concealed bogie
// skirts, sliding plug doors, LED destination headsigns, and a single-arm Z-pantograph.
func mtrmcBuildModern(ms *mtrmcMeshSet, rng *mtrmcRNG, doorsOpen bool) {
	const (
		bodyW      = 2.42
		halfW      = bodyW * 0.5
		wheelR     = 0.30
		floorY     = 0.36
		sillY      = 1.12
		winTopY    = 2.38
		roofY      = 2.92
		bellowsLen = 0.88
		secLen     = 5.40
		noseLen    = 0.92
		gaugeHalf  = 0.72
	)
	pantoJitter := (rng.float64() - 0.5) * 0.08
	ledBars := 4 + int(rng.nextUint64()%4)

	// Center corrugated accordion bellows connecting front (+Z) and rear (-Z) sections.
	mtrmcAddBox(ms.darkMetal, 0, (floorY+roofY-0.08)*0.5, 0, bodyW-0.18, roofY-floorY-0.16, bellowsLen)
	mtrmcAddBox(ms.interior, 0, floorY+0.04, 0, bodyW-0.28, 0.08, bellowsLen+0.12)
	const pleatCount = 7
	for i := 0; i < pleatCount; i++ {
		t := -0.5 + (float64(i)+0.5)/float64(pleatCount)
		pz := t * (bellowsLen - 0.06)
		// Outer accordion ridge frame.
		mtrmcAddBox(ms.darkMetal, 0, (floorY+roofY-0.02)*0.5, pz, bodyW-0.04, roofY-floorY-0.04, 0.055)
	}
	// Roof bellows bridge plate.
	mtrmcAddBox(ms.secondary, 0, roofY-0.02, 0, bodyW-0.24, 0.06, bellowsLen+0.08)

	// Build front (+1) and rear (-1) articulated carbody sections.
	for _, dir := range []float64{1.0, -1.0} {
		zInner := dir * (bellowsLen * 0.5)
		zOuter := dir * (bellowsLen*0.5 + secLen)
		zMid := 0.5 * (zInner + zOuter)

		// Low-floor chassis deck & interior ceiling light strip.
		mtrmcAddBox(ms.darkMetal, 0, floorY-0.04, zMid, bodyW-0.14, 0.08, secLen)
		mtrmcAddBox(ms.interior, 0, floorY+0.03, zMid, bodyW-0.20, 0.06, secLen-0.04)
		mtrmcAddBox(ms.signGlow, 0, roofY-0.14, zMid, 0.24, 0.04, secLen-0.40)

		// Roof slab and sleek side roof fascia fairings.
		mtrmcAddBox(ms.secondary, 0, roofY-0.06, zMid, bodyW-0.10, 0.12, secLen)
		for _, sx := range []float64{-1.0, 1.0} {
			// Upper cantrail livery band above windows.
			mtrmcAddBox(ms.secondary, sx*(halfW-0.05), (winTopY+roofY-0.06)*0.5, zMid, 0.10, roofY-winTopY-0.06, secLen)
			// Sloped roof shroud skirt concealing rooftop HVAC & resistors.
			mtrmcAddOrientedBox(ms.secondary,
				[3]float64{sx * (halfW - 0.14), roofY + 0.14, zMid},
				[3]float64{0.07, 0.30, secLen - 0.18},
				[3]float64{0, 0, sx * 0.26},
			)
		}

		// Concealed bogie underframe + 2 flanged rail wheelsets per section.
		bogieZ := dir * (bellowsLen*0.5 + secLen*0.48)
		mtrmcAddBogie(ms, bogieZ, wheelR, gaugeHalf, 1.45, false)

		// Concealed lower bogie skirts along both sides, split around the door bay.
		doorZ := dir * (bellowsLen*0.5 + secLen*0.42)
		doorW := 1.24
		segStarts := []float64{
			math.Min(zInner, zOuter),
			doorZ + doorW*0.5,
		}
		segEnds := []float64{
			doorZ - doorW*0.5,
			math.Max(zInner, zOuter),
		}
		for sIdx := 0; sIdx < 2; sIdx++ {
			segMin := segStarts[sIdx]
			segMax := segEnds[sIdx]
			segL := segMax - segMin
			if segL <= 0.08 {
				continue
			}
			segMid := 0.5 * (segMin + segMax)
			for _, sx := range []float64{-1.0, 1.0} {
				// Lower teal carbody apron & bogie skirt.
				mtrmcAddBox(ms.primary, sx*(halfW-0.05), (floorY-0.12+sillY)*0.5, segMid, 0.10, sillY-(floorY-0.12), segL)
				// Accent stripe along beltline.
				mtrmcAddBox(ms.secondary, sx*(halfW-0.015), sillY-0.08, segMid, 0.03, 0.09, segL)
				// Dark recessed window backing & flush panoramic glass.
				mtrmcAddBox(ms.darkMetal, sx*(halfW-0.07), (sillY+winTopY)*0.5, segMid, 0.04, winTopY-sillY, segL)
				mtrmcAddBox(ms.glass, sx*(halfW-0.03), (sillY+winTopY)*0.5, segMid, 0.03, winTopY-sillY-0.06, segL-0.06)
				// Vertical window mullions.
				mullions := int(math.Max(1, math.Round(segL/1.15)))
				for m := 1; m < mullions; m++ {
					mz := segMin + segL*float64(m)/float64(mullions)
					mtrmcAddBox(ms.darkMetal, sx*(halfW-0.012), (sillY+winTopY)*0.5, mz, 0.045, winTopY-sillY, 0.055)
				}
			}
		}

		// Passenger sliding plug doors (both sides of each section).
		for _, sx := range []float64{-1.0, 1.0} {
			// Doorway frame posts & threshold plate.
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.04), (floorY+winTopY)*0.5, doorZ-doorW*0.5, 0.09, winTopY-floorY, 0.06)
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.04), (floorY+winTopY)*0.5, doorZ+doorW*0.5, 0.09, winTopY-floorY, 0.06)
			mtrmcAddBox(ms.accent, sx*(halfW-0.08), floorY+0.02, doorZ, 0.14, 0.04, doorW-0.06)

			leafW := doorW*0.5 - 0.03
			slideDist := 0.0
			plugOut := 0.0
			if doorsOpen {
				slideDist = leafW * 0.88
				plugOut = 0.075
			}
			for _, sideDir := range []float64{-1.0, 1.0} {
				lz := doorZ + sideDir*(leafW*0.5+0.015+slideDist)
				lx := sx * (halfW - 0.035 + plugOut)
				// Lower door leaf body.
				mtrmcAddBox(ms.primary, lx, (floorY+sillY)*0.5, lz, 0.055, sillY-floorY-0.02, leafW)
				// Upper door glazing & dark surround.
				mtrmcAddBox(ms.darkMetal, lx, (sillY+winTopY)*0.5, lz, 0.052, winTopY-sillY, leafW)
				mtrmcAddBox(ms.glass, sx*(halfW-0.015+plugOut), (sillY+winTopY)*0.5, lz, 0.024, winTopY-sillY-0.10, leafW-0.10)
				// Chrome vertical grab handle.
				mtrmcAddBox(ms.accent, sx*(halfW+0.005+plugOut), sillY+0.25, lz-sideDir*(leafW*0.35), 0.02, 0.42, 0.022)
			}
		}

		// Interior passenger seating & vertical chrome stanchion poles.
		for _, szOff := range []float64{-1.75, -0.75, 1.05, 1.95} {
			sz := zMid + dir*szOff
			if math.Abs(sz-doorZ) < doorW*0.65 {
				continue
			}
			for _, sx := range []float64{-1.0, 1.0} {
				// Seat base & backrest.
				mtrmcAddBox(ms.interior, sx*(halfW-0.36), floorY+0.44, sz, 0.46, 0.08, 0.42)
				mtrmcAddBox(ms.interior, sx*(halfW-0.36), floorY+0.74, sz-dir*0.18, 0.46, 0.52, 0.07)
				mtrmcAddBox(ms.darkMetal, sx*(halfW-0.36), floorY+0.22, sz, 0.14, 0.36, 0.16)
			}
		}
		for _, pzOff := range []float64{-1.1, 0.0, 1.2} {
			for _, sx := range []float64{-0.42, 0.42} {
				mtrmcAddCylinder(ms.accent, [3]float64{sx, (floorY + roofY - 0.14) * 0.5, zMid + pzOff}, [3]float64{0, 1, 0}, 0.022, roofY-floorY-0.16, 8, false)
			}
		}

		// Sloped aerodynamic panoramic cab nose at zOuter.
		mtrmcAddModernCab(ms, zOuter, dir, bodyW, floorY, sillY, winTopY, roofY, noseLen, ledBars)

		// Rooftop HVAC & electrical inverter pods.
		mtrmcAddBox(ms.darkMetal, 0, roofY+0.13, zMid-dir*1.15, 1.48, 0.24, 1.85)
		mtrmcAddBox(ms.secondary, 0, roofY+0.26, zMid-dir*1.15, 1.38, 0.04, 1.72)
	}

	// Single-arm Z-pantograph mounted on the front section roof.
	pantoBaseZ := bellowsLen*0.5 + secLen*0.55
	mtrmcAddSingleArmPantograph(ms, pantoBaseZ, roofY+0.02, 0.86+pantoJitter)
}

func mtrmcAddModernCab(ms *mtrmcMeshSet, zStart, dir, bodyW, floorY, sillY, winTopY, roofY, noseLen float64, ledBars int) {
	halfW := bodyW * 0.5
	zTip := zStart + dir*noseLen
	zMid := 0.5 * (zStart + zTip)

	// Lower sculpted nose apron (tapers in X and Z toward bumper).
	mtrmcAddTaperedNose(ms.primary, zStart, zTip, floorY-0.06, sillY+0.06, halfW, halfW*0.82)

	// Recessed dark front bumper & hidden coupler valance.
	mtrmcAddBox(ms.darkMetal, 0, floorY+0.08, zTip-dir*0.05, bodyW*0.78, 0.24, 0.14)
	mtrmcAddBox(ms.accent, 0, floorY+0.06, zTip+dir*0.02, 0.36, 0.09, 0.06)

	// Sloped panoramic cab windshield.
	zGlassBot := zStart + dir*(noseLen*0.86)
	zGlassTop := zStart + dir*(noseLen*0.24)
	mtrmcAddSlopedFace(ms.darkMetal, zStart, zGlassBot, zGlassTop, sillY+0.04, winTopY+0.10, halfW*0.96, halfW*0.80)
	mtrmcAddSlopedFace(ms.glass, zStart+dir*0.04, zGlassBot+dir*0.02, zGlassTop+dir*0.02, sillY+0.10, winTopY+0.04, halfW*0.88, halfW*0.74)

	// Side cab wrap-around corner windows & A-pillars.
	for _, sx := range []float64{-1.0, 1.0} {
		mtrmcAddBox(ms.darkMetal, sx*(halfW-0.06), (sillY+winTopY)*0.5, zStart+dir*0.18, 0.09, winTopY-sillY, 0.36)
		// Rear-view camera mirror arm.
		mtrmcAddBox(ms.darkMetal, sx*(halfW+0.09), winTopY-0.18, zStart+dir*0.16, 0.20, 0.04, 0.05)
		mtrmcAddBox(ms.darkMetal, sx*(halfW+0.18), winTopY-0.25, zStart+dir*0.18, 0.06, 0.18, 0.08)
	}

	// Cab roof brow & recessed LED destination headsign.
	mtrmcAddBox(ms.secondary, 0, (winTopY+roofY)*0.5, zStart+dir*(noseLen*0.20), bodyW*0.88, roofY-winTopY, noseLen*0.42)
	browZ := zStart + dir*(noseLen*0.42)
	mtrmcAddBox(ms.darkMetal, 0, winTopY+0.20, browZ, bodyW*0.64, 0.24, 0.07)
	// Segmented LED matrix destination bars.
	barSpan := bodyW * 0.50
	for i := 0; i < ledBars; i++ {
		t := -0.5 + (float64(i)+0.5)/float64(ledBars)
		bx := t * barSpan
		mtrmcAddBox(ms.signGlow, bx, winTopY+0.20, browZ+dir*0.038, barSpan/float64(ledBars)*0.68, 0.11, 0.02)
	}

	// Windshield wiper blade.
	mtrmcAddOrientedBox(ms.darkMetal,
		[3]float64{0.08, sillY + 0.38, 0.5*(zGlassBot+zGlassTop) + dir*0.18},
		[3]float64{0.025, 0.62, 0.025},
		[3]float64{-dir * 0.42, 0, 0.28},
	)

	// Headlights on front (+Z), taillights on rear (-Z), plus opposite marker lamps.
	lampY := floorY + 0.44
	lampZ := zTip - dir*0.08
	for _, sx := range []float64{-1.0, 1.0} {
		lx := sx * (halfW * 0.62)
		mtrmcAddBox(ms.darkMetal, lx, lampY, lampZ, 0.34, 0.14, 0.08)
		if dir > 0 {
			mtrmcAddBox(ms.headlight, lx, lampY, lampZ+dir*0.042, 0.28, 0.09, 0.025)
			mtrmcAddBox(ms.taillight, sx*(halfW*0.72), sillY-0.12, zMid+dir*0.18, 0.14, 0.05, 0.03)
		} else {
			mtrmcAddBox(ms.taillight, lx, lampY, lampZ+dir*0.042, 0.28, 0.09, 0.025)
			mtrmcAddBox(ms.headlight, sx*(halfW*0.64), lampY-0.14, lampZ+dir*0.035, 0.16, 0.05, 0.02)
		}
	}

	// Driver console inside cab.
	mtrmcAddBox(ms.interior, 0, floorY+0.55, zStart+dir*0.28, bodyW*0.58, 0.42, 0.38)
}

// mtrmcBuildLisbon builds an iconic vintage Lisbon yellow-and-white heritage 4-wheel
// streetcar tram with curved end dashes, central round brass headlamp, cowcatcher fender,
// clerestory arched roof, resistor boxes, and a classic diamond pantograph.
func mtrmcBuildLisbon(ms *mtrmcMeshSet, rng *mtrmcRNG, doorsOpen bool) {
	const (
		bodyW     = 2.34
		halfW     = bodyW * 0.5
		wheelR    = 0.36
		floorY    = 0.68
		sillY     = 1.48
		winTopY   = 2.52
		eaveY     = 2.74
		roofPeakY = 3.06
		saloonL   = 5.60
		vestL     = 1.25
		gaugeHalf = 0.64
	)
	pantoSpread := 0.84 + (rng.float64()-0.5)*0.08

	// Single rigid 4-wheel Brill-style truck centered under the saloon.
	mtrmcAddBogie(ms, 0, wheelR, gaugeHalf, 2.35, true)

	// Heavy underframe chassis beam & wooden saloon floor.
	totalDeckL := saloonL + vestL*2.0
	mtrmcAddBox(ms.darkMetal, 0, floorY-0.10, 0, bodyW-0.28, 0.18, totalDeckL-0.24)
	mtrmcAddBox(ms.interior, 0, floorY+0.03, 0, bodyW-0.18, 0.06, totalDeckL-0.18)
	// Warm cabin ceiling light strip.
	mtrmcAddBox(ms.signGlow, 0, eaveY+0.08, 0, 0.20, 0.04, saloonL-0.50)

	// Main saloon side walls: yellow lower waist panels, ivory upper window frames, 6 tall windows per side.
	const winCount = 6
	bayL := saloonL / float64(winCount)
	for _, sx := range []float64{-1.0, 1.0} {
		// Glossy Lisbon yellow lower waist panel with recessed molding.
		mtrmcAddBox(ms.primary, sx*(halfW-0.055), (floorY+sillY)*0.5, 0, 0.11, sillY-floorY, saloonL)
		// Ivory beltline & lower skirt trim strip.
		mtrmcAddBox(ms.secondary, sx*(halfW-0.015), sillY-0.05, 0, 0.035, 0.08, saloonL+0.04)
		mtrmcAddBox(ms.darkMetal, sx*(halfW-0.02), floorY+0.05, 0, 0.04, 0.07, saloonL+0.04)
		// Upper ivory fascia above windows.
		mtrmcAddBox(ms.secondary, sx*(halfW-0.05), (winTopY+eaveY)*0.5, 0, 0.10, eaveY-winTopY, saloonL)

		// 6 tall framed windows with brass lower guard bars.
		for i := 0; i < winCount; i++ {
			wz := -saloonL*0.5 + (float64(i)+0.5)*bayL
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.07), (sillY+winTopY)*0.5, wz, 0.04, winTopY-sillY, bayL-0.06)
			mtrmcAddBox(ms.glass, sx*(halfW-0.035), (sillY+winTopY)*0.5, wz, 0.03, winTopY-sillY-0.08, bayL-0.12)
			// Transom horizontal bar near top of window.
			mtrmcAddBox(ms.secondary, sx*(halfW-0.02), winTopY-0.22, wz, 0.04, 0.045, bayL-0.08)
			// Brass window safety rail.
			mtrmcAddCylinder(ms.accent, [3]float64{sx * (halfW - 0.005), sillY + 0.14, wz}, [3]float64{0, 0, 1}, 0.012, bayL-0.10, 6, true)
		}
		// Vertical ivory mullions between windows.
		for i := 0; i <= winCount; i++ {
			mz := -saloonL*0.5 + float64(i)*bayL
			mtrmcAddBox(ms.secondary, sx*(halfW-0.04), (sillY+winTopY)*0.5, mz, 0.09, winTopY-sillY, 0.085)
		}
	}

	// Longitudinal wooden interior benches & brass grab poles.
	for _, sx := range []float64{-1.0, 1.0} {
		mtrmcAddBox(ms.interior, sx*(halfW-0.34), floorY+0.45, 0, 0.42, 0.06, saloonL-0.45)
		mtrmcAddBox(ms.interior, sx*(halfW-0.16), floorY+0.74, 0, 0.06, 0.54, saloonL-0.45)
		for _, pz := range []float64{-2.0, -0.7, 0.7, 2.0} {
			mtrmcAddCylinder(ms.accent, [3]float64{sx * 0.48, (floorY + eaveY) * 0.5, pz}, [3]float64{0, 1, 0}, 0.018, eaveY-floorY-0.06, 8, false)
		}
	}

	// Curved front (+1) and rear (-1) heritage vestibules, folding doors, central round brass headlamp & cowcatcher fenders.
	for _, dir := range []float64{1.0, -1.0} {
		zSaloonEnd := dir * (saloonL * 0.5)
		zDashTip := dir * (saloonL*0.5 + vestL)
		zVestMid := 0.5 * (zSaloonEnd + zDashTip)

		// Curved/faceted yellow end dash apron (3-segment curved bow).
		mtrmcAddCurvedDash(ms.primary, zSaloonEnd+dir*(vestL*0.48), zDashTip, floorY, sillY, halfW*0.98)
		// Ivory dash cap rail & dark lower bumper bar.
		mtrmcAddBox(ms.secondary, 0, sillY+0.02, zDashTip-dir*0.10, bodyW*0.82, 0.06, 0.14)
		mtrmcAddBox(ms.darkMetal, 0, floorY-0.02, zDashTip+dir*0.04, bodyW*0.76, 0.12, 0.10)

		// 3-pane curved cab windshield above the dash.
		mtrmcAddBox(ms.secondary, 0, (sillY+winTopY)*0.5, zDashTip-dir*0.14, bodyW*0.80, winTopY-sillY, 0.06)
		for _, wx := range []float64{-0.56, 0.0, 0.56} {
			mtrmcAddBox(ms.glass, wx, (sillY+winTopY)*0.5, zDashTip-dir*0.12, 0.46, winTopY-sillY-0.14, 0.04)
		}
		// Corner wooden vestibule pillars.
		for _, sx := range []float64{-1.0, 1.0} {
			mtrmcAddBox(ms.secondary, sx*(halfW*0.84), (sillY+eaveY)*0.5, zDashTip-dir*0.18, 0.09, eaveY-sillY, 0.09)
			// Exterior brass boarding grab handle.
			mtrmcAddCylinder(ms.accent, [3]float64{sx * (halfW - 0.02), sillY - 0.05, zSaloonEnd + dir*0.12}, [3]float64{0, 1, 0}, 0.016, 0.72, 8, true)
		}

		// Vestibule boarding step wells & bi-fold passenger doors on both sides.
		doorW := vestL * 0.66
		doorZ := zSaloonEnd + dir*(doorW*0.5+0.04)
		for _, sx := range []float64{-1.0, 1.0} {
			// Boarding step plate below floor.
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.06), floorY-0.24, doorZ, 0.24, 0.045, doorW-0.06)
			mtrmcAddBox(ms.accent, sx*(halfW+0.05), floorY-0.23, doorZ, 0.03, 0.035, doorW-0.08)

			if !doorsOpen {
				// Closed yellow/ivory glazed bi-fold doors.
				mtrmcAddBox(ms.primary, sx*(halfW-0.045), (floorY+sillY)*0.5, doorZ, 0.06, sillY-floorY-0.04, doorW)
				mtrmcAddBox(ms.secondary, sx*(halfW-0.045), (sillY+winTopY)*0.5, doorZ, 0.06, winTopY-sillY, doorW)
				mtrmcAddBox(ms.glass, sx*(halfW-0.025), (sillY+winTopY)*0.5, doorZ, 0.03, winTopY-sillY-0.14, doorW-0.16)
			} else {
				// Swung-open bi-fold door leaves flanking the open vestibule entrance.
				leafL := doorW * 0.44
				mtrmcAddOrientedBox(ms.primary,
					[3]float64{sx * (halfW + leafL*0.36), (floorY + sillY) * 0.5, doorZ - dir*(doorW*0.42)},
					[3]float64{0.055, sillY - floorY - 0.04, leafL},
					[3]float64{0, sx * dir * 1.15, 0},
				)
				mtrmcAddOrientedBox(ms.secondary,
					[3]float64{sx * (halfW + leafL*0.36), (sillY + winTopY) * 0.5, doorZ - dir*(doorW*0.42)},
					[3]float64{0.055, winTopY - sillY, leafL},
					[3]float64{0, sx * dir * 1.15, 0},
				)
				mtrmcAddOrientedBox(ms.glass,
					[3]float64{sx * (halfW + leafL*0.38), (sillY + winTopY) * 0.5, doorZ - dir*(doorW*0.42)},
					[3]float64{0.03, winTopY - sillY - 0.14, leafL - 0.10},
					[3]float64{0, sx * dir * 1.15, 0},
				)
			}
		}

		// Central iconic round brass headlamp on the curved end dash.
		lampY := floorY + 0.42
		lampZ := zDashTip + dir*0.03
		mtrmcAddCylinder(ms.accent, [3]float64{0, lampY, lampZ}, [3]float64{0, 0, dir}, 0.15, 0.12, 16, true)
		if dir > 0 {
			mtrmcAddCylinder(ms.headlight, [3]float64{0, lampY, lampZ + dir*0.058}, [3]float64{0, 0, dir}, 0.12, 0.025, 16, true)
		} else {
			mtrmcAddCylinder(ms.taillight, [3]float64{0, lampY, lampZ + dir*0.058}, [3]float64{0, 0, dir}, 0.12, 0.025, 16, true)
		}
		// Flanking vintage marker lamps.
		for _, sx := range []float64{-0.62, 0.62} {
			mtrmcAddCylinder(ms.accent, [3]float64{sx, lampY + 0.14, zDashTip - dir*0.02}, [3]float64{0, 0, dir}, 0.055, 0.07, 10, true)
			if dir > 0 {
				mtrmcAddCylinder(ms.headlight, [3]float64{sx, lampY + 0.14, zDashTip + dir*0.015}, [3]float64{0, 0, dir}, 0.04, 0.02, 10, true)
			} else {
				mtrmcAddCylinder(ms.taillight, [3]float64{sx, lampY + 0.14, zDashTip + dir*0.015}, [3]float64{0, 0, dir}, 0.04, 0.02, 10, true)
			}
		}

		// Slatted heritage cowcatcher fender beneath each vestibule.
		mtrmcAddCowcatcher(ms, zDashTip-dir*0.18, dir, bodyW*0.74, floorY-0.14)

		// Vintage backlit destination headsign box above the windshield brow.
		signZ := zDashTip - dir*0.12
		mtrmcAddBox(ms.darkMetal, 0, eaveY+0.12, signZ, 0.92, 0.24, 0.16)
		mtrmcAddBox(ms.signGlow, 0, eaveY+0.12, signZ+dir*0.082, 0.80, 0.15, 0.02)

		// Driver brass controller stand inside vestibule.
		mtrmcAddCylinder(ms.accent, [3]float64{0, floorY + 0.45, zVestMid + dir*0.18}, [3]float64{0, 1, 0}, 0.11, 0.84, 10, true)
	}

	// Arched barrel roof + raised clerestory ventilation monitor.
	mtrmcAddArchedRoof(ms.secondary, 0, eaveY, roofPeakY, bodyW+0.08, totalDeckL+0.14, 10)
	mtrmcAddBox(ms.secondary, 0, roofPeakY+0.06, 0, 1.18, 0.20, saloonL-0.20)
	mtrmcAddBox(ms.darkMetal, 0, roofPeakY+0.18, 0, 1.24, 0.05, saloonL-0.12)

	// Roof resistor boxes & wooden catwalk boards.
	for _, rz := range []float64{-1.85, 1.85} {
		mtrmcAddBox(ms.darkMetal, 0, roofPeakY+0.28, rz, 0.86, 0.18, 1.05)
		for slat := -2; slat <= 2; slat++ {
			mtrmcAddBox(ms.accent, float64(slat)*0.15, roofPeakY+0.38, rz, 0.04, 0.03, 0.96)
		}
	}

	// Classic symmetrical diamond pantograph centered on roof.
	mtrmcAddDiamondPantograph(ms, 0, roofPeakY+0.20, pantoSpread)
}

// mtrmcBuildDoubleDeck builds a classic Hong Kong / Blackpool tall twin-deck electric
// street tramcar with upper & lower window tiers, advertisement fascia panels, folding
// vestibule doors, destination headsign boards, and a roof trolley pole / bow collector.
func mtrmcBuildDoubleDeck(ms *mtrmcMeshSet, rng *mtrmcRNG, doorsOpen bool) {
	const (
		bodyW      = 2.22
		halfW      = bodyW * 0.5
		wheelR     = 0.34
		lowerFlrY  = 0.62
		lowerSillY = 1.38
		lowerTopY  = 2.24
		midDeckY   = 2.48
		upperSillY = 3.10
		upperTopY  = 3.92
		eaveY      = 4.14
		roofPeakY  = 4.38
		bodyL      = 8.60
		saloonL    = 6.30
		gaugeHalf  = 0.58
	)
	poleAngle := 0.24 + (rng.float64()-0.5)*0.06

	// 4-wheel narrow-gauge heritage tram truck grounded at y = 0.
	mtrmcAddBogie(ms, 0, wheelR, gaugeHalf, 2.55, true)

	// Underframe beam, lower-deck floor, upper-deck floor, and cabin light strips on both decks.
	mtrmcAddBox(ms.darkMetal, 0, lowerFlrY-0.10, 0, bodyW-0.26, 0.18, bodyL-0.16)
	mtrmcAddBox(ms.interior, 0, lowerFlrY+0.03, 0, bodyW-0.16, 0.06, bodyL-0.14)
	mtrmcAddBox(ms.interior, 0, midDeckY+0.03, 0, bodyW-0.16, 0.07, bodyL-0.10)
	mtrmcAddBox(ms.signGlow, 0, midDeckY-0.07, 0, 0.22, 0.04, saloonL-0.40)
	mtrmcAddBox(ms.signGlow, 0, eaveY-0.06, 0, 0.22, 0.04, bodyL-0.90)

	// Lower-deck saloon sides (6 window bays) + Upper-deck full-length sides (7 window bays).
	const lowerBays = 6
	lowerBayL := saloonL / float64(lowerBays)
	const upperBays = 7
	upperBayL := (bodyL - 0.40) / float64(upperBays)

	for _, sx := range []float64{-1.0, 1.0} {
		// Lower-deck heritage green skirt & waist panel.
		mtrmcAddBox(ms.primary, sx*(halfW-0.055), (lowerFlrY+lowerSillY)*0.5, 0, 0.11, lowerSillY-lowerFlrY, saloonL)
		mtrmcAddBox(ms.secondary, sx*(halfW-0.015), lowerSillY-0.05, 0, 0.035, 0.07, saloonL+0.04)

		// Lower-deck windows & mullions.
		for i := 0; i < lowerBays; i++ {
			wz := -saloonL*0.5 + (float64(i)+0.5)*lowerBayL
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.07), (lowerSillY+lowerTopY)*0.5, wz, 0.04, lowerTopY-lowerSillY, lowerBayL-0.06)
			mtrmcAddBox(ms.glass, sx*(halfW-0.035), (lowerSillY+lowerTopY)*0.5, wz, 0.03, lowerTopY-lowerSillY-0.08, lowerBayL-0.12)
		}
		for i := 0; i <= lowerBays; i++ {
			mz := -saloonL*0.5 + float64(i)*lowerBayL
			mtrmcAddBox(ms.secondary, sx*(halfW-0.04), (lowerSillY+lowerTopY)*0.5, mz, 0.09, lowerTopY-lowerSillY, 0.08)
		}

		// Mid-deck overhanging belt cornice & side advertisement fascia panel.
		mtrmcAddBox(ms.primary, sx*(halfW-0.03), (lowerTopY+upperSillY)*0.5, 0, 0.12, upperSillY-lowerTopY, bodyL)
		mtrmcAddBox(ms.secondary, sx*(halfW+0.02), (midDeckY+upperSillY)*0.5, 0, 0.03, upperSillY-midDeckY-0.10, bodyL-0.60)

		// Upper-deck windows & cream mullions.
		for i := 0; i < upperBays; i++ {
			wz := -(bodyL-0.40)*0.5 + (float64(i)+0.5)*upperBayL
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.07), (upperSillY+upperTopY)*0.5, wz, 0.04, upperTopY-upperSillY, upperBayL-0.06)
			mtrmcAddBox(ms.glass, sx*(halfW-0.035), (upperSillY+upperTopY)*0.5, wz, 0.03, upperTopY-upperSillY-0.08, upperBayL-0.12)
		}
		for i := 0; i <= upperBays; i++ {
			mz := -(bodyL-0.40)*0.5 + float64(i)*upperBayL
			mtrmcAddBox(ms.secondary, sx*(halfW-0.04), (upperSillY+upperTopY)*0.5, mz, 0.09, upperTopY-upperSillY, 0.08)
		}
		// Upper-deck eave header strip.
		mtrmcAddBox(ms.primary, sx*(halfW-0.045), (upperTopY+eaveY)*0.5, 0, 0.10, eaveY-upperTopY, bodyL)
	}

	// Interior wooden benches on both lower and upper decks.
	for _, deckY := range []float64{lowerFlrY, midDeckY} {
		for _, sx := range []float64{-1.0, 1.0} {
			mtrmcAddBox(ms.interior, sx*(halfW-0.32), deckY+0.42, 0, 0.38, 0.06, saloonL-0.60)
			mtrmcAddBox(ms.interior, sx*(halfW-0.16), deckY+0.70, 0, 0.06, 0.48, saloonL-0.60)
		}
	}

	// Front (+1) and rear (-1) twin-deck ends, vestibule doors, destination boards, and twin headlamps.
	for _, dir := range []float64{1.0, -1.0} {
		zSaloonEnd := dir * (saloonL * 0.5)
		zEnd := dir * (bodyL * 0.5)
		doorW := (bodyL-saloonL)*0.5 - 0.14
		doorZ := zSaloonEnd + dir*(doorW*0.5+0.04)

		// Lower-deck front/rear bulkhead, windshield & bumper.
		mtrmcAddBox(ms.primary, 0, (lowerFlrY+lowerSillY)*0.5, zEnd-dir*0.06, bodyW-0.08, lowerSillY-lowerFlrY, 0.12)
		mtrmcAddBox(ms.darkMetal, 0, lowerFlrY-0.02, zEnd+dir*0.04, bodyW*0.86, 0.12, 0.10)
		mtrmcAddBox(ms.secondary, 0, (lowerSillY+lowerTopY)*0.5, zEnd-dir*0.06, bodyW-0.10, lowerTopY-lowerSillY, 0.08)
		for _, wx := range []float64{-0.52, 0.0, 0.52} {
			mtrmcAddBox(ms.glass, wx, (lowerSillY+lowerTopY)*0.5, zEnd-dir*0.03, 0.42, lowerTopY-lowerSillY-0.14, 0.04)
		}

		// Mid-deck illuminated destination headsign board between decks.
		mtrmcAddBox(ms.primary, 0, (lowerTopY+upperSillY)*0.5, zEnd-dir*0.05, bodyW-0.04, upperSillY-lowerTopY, 0.12)
		mtrmcAddBox(ms.darkMetal, 0, (midDeckY+upperSillY)*0.5, zEnd+dir*0.02, 1.24, 0.30, 0.08)
		mtrmcAddBox(ms.signGlow, 0, (midDeckY+upperSillY)*0.5, zEnd+dir*0.062, 1.12, 0.20, 0.02)

		// Upper-deck panoramic observation end windows.
		mtrmcAddBox(ms.secondary, 0, (upperSillY+upperTopY)*0.5, zEnd-dir*0.06, bodyW-0.08, upperTopY-upperSillY, 0.08)
		for _, wx := range []float64{-0.54, 0.0, 0.54} {
			mtrmcAddBox(ms.glass, wx, (upperSillY+upperTopY)*0.5, zEnd-dir*0.03, 0.46, upperTopY-upperSillY-0.14, 0.04)
		}
		mtrmcAddBox(ms.primary, 0, (upperTopY+eaveY)*0.5, zEnd-dir*0.05, bodyW-0.04, eaveY-upperTopY, 0.10)

		// Vestibule boarding doors & step wells.
		for _, sx := range []float64{-1.0, 1.0} {
			mtrmcAddBox(ms.darkMetal, sx*(halfW-0.06), lowerFlrY-0.22, doorZ, 0.22, 0.045, doorW-0.04)
			mtrmcAddCylinder(ms.accent, [3]float64{sx * (halfW - 0.02), lowerSillY - 0.02, zSaloonEnd + dir*0.10}, [3]float64{0, 1, 0}, 0.016, 0.70, 8, true)

			if !doorsOpen {
				mtrmcAddBox(ms.primary, sx*(halfW-0.045), (lowerFlrY+lowerSillY)*0.5, doorZ, 0.06, lowerSillY-lowerFlrY-0.02, doorW)
				mtrmcAddBox(ms.secondary, sx*(halfW-0.045), (lowerSillY+lowerTopY)*0.5, doorZ, 0.06, lowerTopY-lowerSillY, doorW)
				mtrmcAddBox(ms.glass, sx*(halfW-0.025), (lowerSillY+lowerTopY)*0.5, doorZ, 0.03, lowerTopY-lowerSillY-0.14, doorW-0.16)
			} else {
				leafL := doorW * 0.45
				mtrmcAddOrientedBox(ms.primary,
					[3]float64{sx * (halfW + leafL*0.36), (lowerFlrY + lowerSillY) * 0.5, doorZ - dir*(doorW*0.40)},
					[3]float64{0.055, lowerSillY - lowerFlrY - 0.02, leafL},
					[3]float64{0, sx * dir * 1.10, 0},
				)
				mtrmcAddOrientedBox(ms.secondary,
					[3]float64{sx * (halfW + leafL*0.36), (lowerSillY + lowerTopY) * 0.5, doorZ - dir*(doorW*0.40)},
					[3]float64{0.055, lowerTopY - lowerSillY, leafL},
					[3]float64{0, sx * dir * 1.10, 0},
				)
			}
		}

		// Twin round brass-bezel headlamps (front) and red taillights (rear).
		lampY := lowerFlrY + 0.38
		for _, sx := range []float64{-0.64, 0.64} {
			mtrmcAddCylinder(ms.accent, [3]float64{sx, lampY, zEnd + dir*0.02}, [3]float64{0, 0, dir}, 0.11, 0.09, 14, true)
			if dir > 0 {
				mtrmcAddCylinder(ms.headlight, [3]float64{sx, lampY, zEnd + dir*0.068}, [3]float64{0, 0, dir}, 0.085, 0.02, 14, true)
			} else {
				mtrmcAddCylinder(ms.taillight, [3]float64{sx, lampY, zEnd + dir*0.068}, [3]float64{0, 0, dir}, 0.085, 0.02, 14, true)
			}
		}

		// Under-vestibule safety fender guard.
		mtrmcAddCowcatcher(ms, zEnd-dir*0.14, dir, bodyW*0.72, lowerFlrY-0.14)
	}

	// Curved upper-deck roof, wooden catwalks, resistor grid & classic trolley pole / bow collector.
	mtrmcAddArchedRoof(ms.secondary, 0, eaveY, roofPeakY, bodyW+0.06, bodyL+0.12, 10)
	mtrmcAddBox(ms.interior, 0, roofPeakY+0.03, 0, 0.62, 0.04, bodyL-0.80)
	mtrmcAddBox(ms.darkMetal, 0, roofPeakY+0.12, 1.95, 0.78, 0.16, 1.10)

	// Swivel trolley pole mast + bow collector head on roof.
	mtrmcAddTrolleyPoleCollector(ms, -0.35, roofPeakY+0.04, poleAngle)
}

// --- Shared Mechanical Sub-Assemblies ---

// mtrmcAddBogie builds a 4-wheel tramcar bogie/truck with flanged steel rail wheels resting
// exactly at y = 0, axles, sideframes, and coil suspension springs.
func mtrmcAddBogie(ms *mtrmcMeshSet, centerZ, wheelR, gaugeHalf, wheelbase float64, exposed bool) {
	axleY := wheelR
	for _, dz := range []float64{-wheelbase * 0.5, wheelbase * 0.5} {
		az := centerZ + dz
		// Steel axle shaft.
		mtrmcAddCylinder(ms.darkMetal, [3]float64{0, axleY, az}, [3]float64{1, 0, 0}, 0.065, gaugeHalf*2.0+0.18, 10, true)
		// Left & right flanged rail wheels (bottom of flange touches y = 0).
		for _, sx := range []float64{-1.0, 1.0} {
			mtrmcAddFlangedWheel(ms, sx*gaugeHalf, axleY, az, wheelR, sx)
		}
	}
	// Longitudinal truck sideframes & bolster beam.
	frameH := 0.14
	if exposed {
		frameH = 0.18
	}
	for _, sx := range []float64{-1.0, 1.0} {
		fx := sx * (gaugeHalf + 0.14)
		mtrmcAddBox(ms.darkMetal, fx, axleY+0.04, centerZ, 0.09, frameH, wheelbase+0.55)
		// Suspension coil springs & axlebox journals.
		for _, dz := range []float64{-wheelbase * 0.5, 0, wheelbase * 0.5} {
			mtrmcAddCylinder(ms.darkMetal, [3]float64{fx, axleY + 0.12, centerZ + dz}, [3]float64{0, 1, 0}, 0.07, 0.18, 8, true)
		}
	}
	mtrmcAddBox(ms.darkMetal, 0, axleY+0.10, centerZ, gaugeHalf*2.0+0.26, 0.14, 0.36)
}

func mtrmcAddFlangedWheel(ms *mtrmcMeshSet, x, y, z, radius, sideSign float64) {
	// Main steel wheel tread (radius slightly less than flange, flange radius = radius so minY = y - radius = 0).
	treadR := radius * 0.94
	mtrmcAddCylinder(ms.darkMetal, [3]float64{x, y, z}, [3]float64{1, 0, 0}, treadR, 0.11, mtrmcWheelSegs, true)
	// Inner rail flange disc touching y = 0.
	mtrmcAddCylinder(ms.darkMetal, [3]float64{x - sideSign*0.055, y, z}, [3]float64{1, 0, 0}, radius, 0.028, mtrmcWheelSegs, true)
	// Outer polished steel rim & hub cap.
	mtrmcAddCylinder(ms.accent, [3]float64{x + sideSign*0.058, y, z}, [3]float64{1, 0, 0}, treadR*0.62, 0.018, mtrmcWheelSegs, true)
}

// mtrmcAddSingleArmPantograph builds a modern European Z-shaped single-arm roof pantograph.
func mtrmcAddSingleArmPantograph(ms *mtrmcMeshSet, baseZ, baseY, liftH float64) {
	// Insulated mounting base frame.
	mtrmcAddBox(ms.darkMetal, 0, baseY+0.05, baseZ, 0.92, 0.07, 0.78)
	for _, sx := range []float64{-0.38, 0.38} {
		for _, sz := range []float64{-0.30, 0.30} {
			mtrmcAddCylinder(ms.accent, [3]float64{sx, baseY + 0.03, baseZ + sz}, [3]float64{0, 1, 0}, 0.04, 0.08, 8, true)
		}
	}

	p0 := [3]float64{0, baseY + 0.10, baseZ - 0.24}
	pKnee := [3]float64{0, baseY + liftH*0.54, baseZ + 0.62}
	pHead := [3]float64{0, baseY + liftH, baseZ - 0.10}

	// Lower main arm & parallel stabilizer linkage.
	mtrmcAddTube(ms.darkMetal, [][3]float64{p0, pKnee}, 0.034, mtrmcTubeSegs, true)
	mtrmcAddTube(ms.accent, [][3]float64{
		{0.12, p0[1], p0[2] + 0.08},
		{0.12, pKnee[1] - 0.04, pKnee[2] - 0.04},
	}, 0.018, 8, true)

	// Upper twin V-arms from knee to collector head.
	for _, sx := range []float64{-0.18, 0.18} {
		mtrmcAddTube(ms.darkMetal, [][3]float64{
			{sx * 0.45, pKnee[1], pKnee[2]},
			{sx, pHead[1], pHead[2]},
		}, 0.022, 8, true)
	}
	// Knee pivot cylinder.
	mtrmcAddCylinder(ms.accent, pKnee, [3]float64{1, 0, 0}, 0.042, 0.24, 10, true)

	// Dual carbon collector strips & curved end horns.
	for _, dz := range []float64{-0.09, 0.09} {
		mtrmcAddBox(ms.darkMetal, 0, pHead[1]+0.03, pHead[2]+dz, 1.18, 0.035, 0.045)
		mtrmcAddBox(ms.accent, 0, pHead[1]+0.052, pHead[2]+dz, 1.06, 0.016, 0.032)
		for _, sx := range []float64{-1.0, 1.0} {
			mtrmcAddTube(ms.darkMetal, [][3]float64{
				{sx * 0.58, pHead[1] + 0.03, pHead[2] + dz},
				{sx * 0.72, pHead[1] - 0.04, pHead[2] + dz},
			}, 0.016, 6, true)
		}
	}
}

// mtrmcAddDiamondPantograph builds a classic symmetrical 4-bar diamond roof pantograph.
func mtrmcAddDiamondPantograph(ms *mtrmcMeshSet, baseZ, baseY, liftH float64) {
	// Trestle frame & 4 ceramic/brass insulators.
	mtrmcAddBox(ms.darkMetal, 0, baseY+0.05, baseZ, 0.98, 0.07, 1.04)
	for _, sx := range []float64{-0.42, 0.42} {
		for _, sz := range []float64{-0.42, 0.42} {
			mtrmcAddCylinder(ms.accent, [3]float64{sx, baseY + 0.03, baseZ + sz}, [3]float64{0, 1, 0}, 0.042, 0.09, 8, true)
		}
	}
	// Central spring tension cylinder.
	mtrmcAddCylinder(ms.accent, [3]float64{0, baseY + 0.12, baseZ}, [3]float64{0, 0, 1}, 0.045, 0.56, 10, true)

	yBot := baseY + 0.11
	yMid := baseY + liftH*0.54
	yTop := baseY + liftH
	for _, sx := range []float64{-0.34, 0.34} {
		for _, dir := range []float64{-1.0, 1.0} {
			pBot := [3]float64{sx, yBot, baseZ + dir*0.30}
			pMid := [3]float64{sx * 0.88, yMid, baseZ + dir*0.76}
			pTop := [3]float64{sx * 0.72, yTop, baseZ + dir*0.06}
			mtrmcAddTube(ms.darkMetal, [][3]float64{pBot, pMid}, 0.022, 8, true)
			mtrmcAddTube(ms.darkMetal, [][3]float64{pMid, pTop}, 0.020, 8, true)
		}
	}
	// Crossbars at mid-knees.
	for _, dir := range []float64{-1.0, 1.0} {
		mtrmcAddCylinder(ms.accent, [3]float64{0, yMid, baseZ + dir*0.76}, [3]float64{1, 0, 0}, 0.024, 0.68, 8, true)
	}
	// Contact bow shoe.
	mtrmcAddBox(ms.darkMetal, 0, yTop+0.025, baseZ, 1.26, 0.035, 0.14)
	mtrmcAddBox(ms.accent, 0, yTop+0.048, baseZ, 1.14, 0.018, 0.10)
	for _, sx := range []float64{-1.0, 1.0} {
		mtrmcAddTube(ms.darkMetal, [][3]float64{
			{sx * 0.62, yTop + 0.025, baseZ},
			{sx * 0.78, yTop - 0.05, baseZ},
		}, 0.016, 6, true)
	}
}

// mtrmcAddTrolleyPoleCollector builds a classic spring-base trolley pole & bow collector
// for double-deck heritage tramcars.
func mtrmcAddTrolleyPoleCollector(ms *mtrmcMeshSet, baseZ, baseY, pitchRad float64) {
	// Swivel turret pedestal & tension springs.
	mtrmcAddCylinder(ms.darkMetal, [3]float64{0, baseY + 0.08, baseZ}, [3]float64{0, 1, 0}, 0.22, 0.14, 12, true)
	mtrmcAddBox(ms.darkMetal, 0, baseY+0.18, baseZ, 0.30, 0.12, 0.42)
	for _, sx := range []float64{-0.12, 0.12} {
		mtrmcAddCylinder(ms.accent, [3]float64{sx, baseY + 0.20, baseZ - 0.06}, [3]float64{0, 0, 1}, 0.032, 0.34, 8, true)
	}

	// Inclined steel trolley pole reaching backward/upward to overhead wire height.
	poleLen := 1.95
	p0 := [3]float64{0, baseY + 0.22, baseZ}
	p1 := [3]float64{0, baseY + 0.22 + poleLen*math.Sin(pitchRad), baseZ - poleLen*math.Cos(pitchRad)}
	mtrmcAddTube(ms.darkMetal, [][3]float64{p0, p1}, 0.022, 8, true)

	// Harp shoe & brass collector wheel/bow at pole tip.
	mtrmcAddBox(ms.accent, p1[0], p1[1]+0.02, p1[2], 0.46, 0.035, 0.06)
	mtrmcAddCylinder(ms.accent, [3]float64{p1[0], p1[1] + 0.05, p1[2]}, [3]float64{1, 0, 0}, 0.045, 0.05, 10, true)
}

// mtrmcAddCowcatcher builds a vintage slatted front/rear safety fender beneath the vestibule.
func mtrmcAddCowcatcher(ms *mtrmcMeshSet, zBase, dir, width, topY float64) {
	botY := 0.10
	zTip := zBase + dir*0.44
	// Outer frame side rails.
	for _, sx := range []float64{-1.0, 1.0} {
		mtrmcAddTube(ms.darkMetal, [][3]float64{
			{sx * width * 0.48, topY, zBase},
			{sx * width * 0.40, botY, zTip},
		}, 0.022, 6, true)
	}
	// Front bottom bar & upper mount bar.
	mtrmcAddCylinder(ms.accent, [3]float64{0, botY, zTip}, [3]float64{1, 0, 0}, 0.024, width*0.82, 8, true)
	mtrmcAddCylinder(ms.darkMetal, [3]float64{0, topY, zBase}, [3]float64{1, 0, 0}, 0.022, width*0.96, 8, true)
	// Vertical protective slats.
	const slats = 7
	for i := 0; i < slats; i++ {
		t := -0.5 + (float64(i)+0.5)/float64(slats)
		xTop := t * width * 0.86
		xBot := t * width * 0.72
		mtrmcAddTube(ms.accent, [][3]float64{
			{xTop, topY - 0.02, zBase + dir*0.02},
			{xBot, botY + 0.01, zTip - dir*0.01},
		}, 0.014, 6, true)
	}
}

// --- Geometry Primitives ---

type mtrmcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrmcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	ux, uy, uz := mtrmcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrmcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuadOriented emits a flat quad with consistent outward CCW winding aligned with hintNormal.
func (m *mtrmcSubmesh) addQuadOriented(p0, p1, p2, p3, hintNormal [3]float64) {
	e1 := mtrmcSub3(p1, p0)
	e2 := mtrmcSub3(p2, p0)
	n := mtrmcCross3(e1, e2)
	if mtrmcLen3(n) < 1e-12 {
		return
	}
	if mtrmcDot3(n, hintNormal) < 0 {
		p1, p3 = p3, p1
		n = mtrmcScale3(n, -1)
	}
	nx, ny, nz := mtrmcNormalize3(n[0], n[1], n[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mtrmcAddBox(m *mtrmcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X, -X, +Y, -Y, +Z, -Z
	m.addQuadOriented([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	m.addQuadOriented([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	m.addQuadOriented([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	m.addQuadOriented([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	m.addQuadOriented([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	m.addQuadOriented([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
}

func mtrmcAddOrientedBox(m *mtrmcSubmesh, center, size, euler [3]float64) {
	if size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		return
	}
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	xf := func(p [3]float64) [3]float64 {
		return mtrmcAdd3(center, mtrmcRotateEuler(p, euler))
	}
	nf := func(n [3]float64) [3]float64 {
		return mtrmcRotateEuler(n, euler)
	}

	c000 := xf([3]float64{-hx, -hy, -hz})
	c100 := xf([3]float64{hx, -hy, -hz})
	c010 := xf([3]float64{-hx, hy, -hz})
	c110 := xf([3]float64{hx, hy, -hz})
	c001 := xf([3]float64{-hx, -hy, hz})
	c101 := xf([3]float64{hx, -hy, hz})
	c011 := xf([3]float64{-hx, hy, hz})
	c111 := xf([3]float64{hx, hy, hz})

	m.addQuadOriented(c101, c100, c110, c111, nf([3]float64{1, 0, 0}))
	m.addQuadOriented(c000, c001, c011, c010, nf([3]float64{-1, 0, 0}))
	m.addQuadOriented(c011, c111, c110, c010, nf([3]float64{0, 1, 0}))
	m.addQuadOriented(c000, c100, c101, c001, nf([3]float64{0, -1, 0}))
	m.addQuadOriented(c001, c101, c111, c011, nf([3]float64{0, 0, 1}))
	m.addQuadOriented(c100, c000, c010, c110, nf([3]float64{0, 0, -1}))
}

func mtrmcAddTaperedNose(m *mtrmcSubmesh, zBase, zTip, yBot, yTop, halfWBase, halfWTip float64) {
	dir := 1.0
	if zTip < zBase {
		dir = -1.0
	}
	// Base corners at zBase, tip corners at zTip.
	bL0 := [3]float64{-halfWBase, yBot, zBase}
	bR0 := [3]float64{halfWBase, yBot, zBase}
	bL1 := [3]float64{-halfWBase, yTop, zBase}
	bR1 := [3]float64{halfWBase, yTop, zBase}

	tL0 := [3]float64{-halfWTip, yBot + 0.04, zTip}
	tR0 := [3]float64{halfWTip, yBot + 0.04, zTip}
	tL1 := [3]float64{-halfWTip * 0.96, yTop, zTip - dir*0.06}
	tR1 := [3]float64{halfWTip * 0.96, yTop, zTip - dir*0.06}

	m.addQuadOriented(tL0, tR0, tR1, tL1, [3]float64{0, 0, dir})
	m.addQuadOriented(bL0, bR0, bR1, bL1, [3]float64{0, 0, -dir})
	m.addQuadOriented(bL1, bR1, tR1, tL1, [3]float64{0, 1, 0})
	m.addQuadOriented(bL0, bR0, tR0, tL0, [3]float64{0, -1, 0})
	m.addQuadOriented(bL0, tL0, tL1, bL1, [3]float64{-1, 0, 0})
	m.addQuadOriented(bR0, tR0, tR1, bR1, [3]float64{1, 0, 0})
}

func mtrmcAddSlopedFace(m *mtrmcSubmesh, zBack, zBot, zTop, yBot, yTop, halfWBot, halfWTop float64) {
	dir := 1.0
	if zBot < zBack {
		dir = -1.0
	}
	fL0 := [3]float64{-halfWBot, yBot, zBot}
	fR0 := [3]float64{halfWBot, yBot, zBot}
	fL1 := [3]float64{-halfWTop, yTop, zTop}
	fR1 := [3]float64{halfWTop, yTop, zTop}

	bL0 := [3]float64{-halfWBot, yBot, zBack}
	bR0 := [3]float64{halfWBot, yBot, zBack}
	bL1 := [3]float64{-halfWTop, yTop, zBack}
	bR1 := [3]float64{halfWTop, yTop, zBack}

	m.addQuadOriented(fL0, fR0, fR1, fL1, [3]float64{0, 0.35, dir})
	m.addQuadOriented(bL0, bR0, bR1, bL1, [3]float64{0, 0, -dir})
	m.addQuadOriented(bL0, fL0, fL1, bL1, [3]float64{-1, 0, 0})
	m.addQuadOriented(bR0, fR0, fR1, bR1, [3]float64{1, 0, 0})
	m.addQuadOriented(bL1, bR1, fR1, fL1, [3]float64{0, 1, 0})
}

func mtrmcAddCurvedDash(m *mtrmcSubmesh, zBack, zTip, yBot, yTop, halfW float64) {
	dir := 1.0
	if zTip < zBack {
		dir = -1.0
	}
	const segs = 6
	prevOutX := -halfW
	prevOutZ := zBack
	for i := 1; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		curX := -halfW * math.Cos(ang)
		curZ := zBack + (zTip-zBack)*math.Sin(ang)

		p0 := [3]float64{prevOutX, yBot, prevOutZ}
		p1 := [3]float64{curX, yBot, curZ}
		p2 := [3]float64{curX, yTop, curZ}
		p3 := [3]float64{prevOutX, yTop, prevOutZ}
		midX := 0.5 * (prevOutX + curX)
		hint := [3]float64{midX, 0, dir * 0.85}
		m.addQuadOriented(p0, p1, p2, p3, hint)

		// Top cap pie strip & bottom cap pie strip.
		b0 := [3]float64{prevOutX, yTop, zBack}
		b1 := [3]float64{curX, yTop, zBack}
		m.addQuadOriented(b0, b1, p2, p3, [3]float64{0, 1, 0})

		d0 := [3]float64{prevOutX, yBot, zBack}
		d1 := [3]float64{curX, yBot, zBack}
		m.addQuadOriented(d0, d1, p1, p0, [3]float64{0, -1, 0})

		prevOutX = curX
		prevOutZ = curZ
	}
	// Inner back wall closing the curved dash.
	m.addQuadOriented(
		[3]float64{-halfW, yBot, zBack},
		[3]float64{halfW, yBot, zBack},
		[3]float64{halfW, yTop, zBack},
		[3]float64{-halfW, yTop, zBack},
		[3]float64{0, 0, -dir},
	)
}

func mtrmcAddArchedRoof(m *mtrmcSubmesh, centerZ, eaveY, peakY, width, length float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	halfW := width * 0.5
	z0 := centerZ - length*0.5
	z1 := centerZ + length*0.5

	xs := make([]float64, segs+1)
	ys := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := -1.0 + 2.0*float64(i)/float64(segs)
		xs[i] = t * halfW
		ys[i] = eaveY + (peakY-eaveY)*(1.0-t*t)
	}

	for i := 0; i < segs; i++ {
		p0 := [3]float64{xs[i], ys[i], z0}
		p1 := [3]float64{xs[i+1], ys[i+1], z0}
		p2 := [3]float64{xs[i+1], ys[i+1], z1}
		p3 := [3]float64{xs[i], ys[i], z1}
		m.addQuadOriented(p0, p1, p2, p3, [3]float64{0.5 * (xs[i] + xs[i+1]), 1.0, 0})

		// Flat soffit bottom strip.
		b0 := [3]float64{xs[i], eaveY, z0}
		b1 := [3]float64{xs[i+1], eaveY, z0}
		b2 := [3]float64{xs[i+1], eaveY, z1}
		b3 := [3]float64{xs[i], eaveY, z1}
		m.addQuadOriented(b0, b1, b2, b3, [3]float64{0, -1, 0})

		// Front (+Z) and rear (-Z) end gable strips.
		m.addQuadOriented(
			[3]float64{xs[i], eaveY, z1},
			[3]float64{xs[i+1], eaveY, z1},
			[3]float64{xs[i+1], ys[i+1], z1},
			[3]float64{xs[i], ys[i], z1},
			[3]float64{0, 0, 1},
		)
		m.addQuadOriented(
			[3]float64{xs[i], eaveY, z0},
			[3]float64{xs[i+1], eaveY, z0},
			[3]float64{xs[i+1], ys[i+1], z0},
			[3]float64{xs[i], ys[i], z0},
			[3]float64{0, 0, -1},
		)
	}
}

func mtrmcAddCylinder(m *mtrmcSubmesh, center, axisDir [3]float64, radius, length float64, segs int, capEnds bool) {
	if segs < 3 || radius <= 0 || length <= 0 {
		return
	}
	ax, ay, az := mtrmcNormalize3(axisDir[0], axisDir[1], axisDir[2])
	axis := [3]float64{ax, ay, az}
	u, v := mtrmcBasis(axis)

	halfL := length * 0.5
	c0 := mtrmcAdd3(center, mtrmcScale3(axis, -halfL))
	c1 := mtrmcAdd3(center, mtrmcScale3(axis, halfL))

	ring0 := make([]uint32, segs)
	ring1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		rad := mtrmcAdd3(mtrmcScale3(u, math.Cos(ang)), mtrmcScale3(v, math.Sin(ang)))
		p0 := mtrmcAdd3(c0, mtrmcScale3(rad, radius))
		p1 := mtrmcAdd3(c1, mtrmcScale3(rad, radius))
		tu := float64(i) / float64(segs)
		ring0[i] = m.addVertex(p0[0], p0[1], p0[2], rad[0], rad[1], rad[2], tu, 0)
		ring1[i] = m.addVertex(p1[0], p1[1], p1[2], rad[0], rad[1], rad[2], tu, 1)
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addTri(ring0[i], ring0[ni], ring1[ni])
		m.addTri(ring0[i], ring1[ni], ring1[i])
	}

	if capEnds {
		neg := mtrmcScale3(axis, -1)
		ctr0 := m.addVertex(c0[0], c0[1], c0[2], neg[0], neg[1], neg[2], 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rad := mtrmcAdd3(mtrmcScale3(u, math.Cos(ang)), mtrmcScale3(v, math.Sin(ang)))
			pt := mtrmcAdd3(c0, mtrmcScale3(rad, radius))
			cap0[i] = m.addVertex(pt[0], pt[1], pt[2], neg[0], neg[1], neg[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr0, cap0[(i+1)%segs], cap0[i])
		}

		ctr1 := m.addVertex(c1[0], c1[1], c1[2], axis[0], axis[1], axis[2], 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rad := mtrmcAdd3(mtrmcScale3(u, math.Cos(ang)), mtrmcScale3(v, math.Sin(ang)))
			pt := mtrmcAdd3(c1, mtrmcScale3(rad, radius))
			cap1[i] = m.addVertex(pt[0], pt[1], pt[2], axis[0], axis[1], axis[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr1, cap1[i], cap1[(i+1)%segs])
		}
	}
}

func mtrmcAddTube(m *mtrmcSubmesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		d := mtrmcSub3(pts[i+1], pts[i])
		l := mtrmcLen3(d)
		if l < 1e-6 {
			continue
		}
		mid := mtrmcScale3(mtrmcAdd3(pts[i], pts[i+1]), 0.5)
		mtrmcAddCylinder(m, mid, d, radius, l, segs, capEnds)
	}
}

// --- Math, Color, RNG, and File Helpers ---

func mtrmcRotateEuler(p, euler [3]float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if euler[0] != 0 {
		c, s := math.Cos(euler[0]), math.Sin(euler[0])
		y, z = y*c-z*s, y*s+z*c
	}
	if euler[1] != 0 {
		c, s := math.Cos(euler[1]), math.Sin(euler[1])
		x, z = x*c+z*s, -x*s+z*c
	}
	if euler[2] != 0 {
		c, s := math.Cos(euler[2]), math.Sin(euler[2])
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mtrmcBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mtrmcDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mtrmcCross3(ref, axis)
	ux, uy, uz := mtrmcNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mtrmcCross3(axis, u)
	vx, vy, vz := mtrmcNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mtrmcAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mtrmcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtrmcScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtrmcDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mtrmcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtrmcLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtrmcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrmcHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mtrmcSRGBToLinear(float64(r) / 255.0),
		mtrmcSRGBToLinear(float64(g) / 255.0),
		mtrmcSRGBToLinear(float64(b) / 255.0),
	}
}

func mtrmcSRGBToLinear(c float64) float64 {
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

func mtrmcVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mtrmcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrmcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrmcCleanZero(v[0]), mtrmcCleanZero(v[1]), mtrmcCleanZero(v[2])}
}

type mtrmcRNG struct {
	state uint64
}

func mtrmcNewRNG(seed int64) *mtrmcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrmcRNG{state: s}
}

func (r *mtrmcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrmcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtrmcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstreetcar-*.tmp")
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
