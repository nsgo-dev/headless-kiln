package meshsp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// meshspellcircleCommand generates procedural fantasy arcane ritual summoning circles,
// celestial runic floor seals, and necromantic candle sigil GLBs.
var MeshspellcircleCommand = &clikit.Command{
	Name:    "meshspellcircle",
	Summary: "Generate procedural fantasy arcane ritual summoning circle, celestial runic floor seal, and candle sigil GLBs (arcane, summoning, celestial)",
	Define:  mspclDefine,
}

const (
	mspclDefaultStyle  = "arcane"
	mspclDefaultWidth  = 3.0
	mspclDefaultDepth  = 3.0
	mspclDefaultHeight = 0.85
	mspclDefaultGlow   = true
	mspclDefaultProps  = true
	mspclDefaultSeed   = int64(1)
	mspclMaxDim        = 100.0
	mspclSegsRing      = 48
	mspclSegsProp      = 12
)

type mspclOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Glow   bool
	Props  bool
	Seed   int64
}

type mspclReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Glow        bool       `json:"glow"`
	Props       bool       `json:"props"`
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

type mspclResult struct {
	clikit.Result
	mspclReport
}

func mspclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		glow    bool
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", mspclDefaultStyle, "spell circle `style`: arcane, summoning, or celestial")
	fs.Float64Var(&width, "width", mspclDefaultWidth, "overall circle width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mspclDefaultDepth, "overall circle depth in `metres` (> 0)")
	fs.Float64Var(&height, "height", mspclDefaultHeight, "overall height of raised ritual props in `metres` (> 0)")
	fs.BoolVar(&glow, "lit", mspclDefaultGlow, "enable emissive glow on runes, crystals, flames, and core sigils")
	fs.BoolVar(&props, "props", mspclDefaultProps, "include perimeter ritual props (crystal pedestals, candle clusters, or obelisk markers)")
	fs.Int64Var(&seed, "seed", mspclDefaultSeed, "deterministic PRNG `seed` for stone, crystal, and candle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spellcircle takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spellcircle needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "arcane", "summoning", "celestial":
		default:
			return clikit.Usagef("-style must be arcane, summoning, or celestial, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mspclMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mspclMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mspclMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mspclMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mspclMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mspclMaxDim, height)
		}

		opts := mspclOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Glow:   glow,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mspclWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspclResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshspellcircle"},
			mspclReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, glow=%t, props=%t, verts=%d, tris=%d, submeshes=%d, %d bytes)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Glow, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mspclPalette struct {
	stoneColor    [3]float64
	stoneRough    float32
	stoneMetal    float32
	metalColor    [3]float64
	metalRough    float32
	metalMetal    float32
	ironColor     [3]float64
	ironRough     float32
	ironMetal     float32
	waxColor      [3]float64
	waxRough      float32
	waxMetal      float32
	runeColor     [3]float64
	runeEmissive  float64
	flameColor    [3]float64
	flameEmissive float64
}

func mspclPaletteForStyle(style string) mspclPalette {
	base := mspclPalette{
		ironColor: mspclHex(0x28, 0x2b, 0x30),
		ironRough: 0.48,
		ironMetal: 0.84,
		waxColor:  mspclHex(0xe8, 0xdc, 0xc2),
		waxRough:  0.66,
		waxMetal:  0.02,
	}
	switch style {
	case "summoning":
		base.stoneColor = mspclHex(0x1a, 0x18, 0x1e) // dark obsidian slab
		base.stoneRough = 0.58
		base.stoneMetal = 0.12
		base.metalColor = mspclHex(0x9a, 0x73, 0x38) // tarnished ritual brass
		base.metalRough = 0.34
		base.metalMetal = 0.88
		base.runeColor = mspclHex(0xe8, 0x1c, 0x28) // glowing crimson sigil
		base.runeEmissive = 3.2
		base.flameColor = mspclHex(0xff, 0x8e, 0x24) // warm candle flame & ember
		base.flameEmissive = 3.6
	case "celestial":
		base.stoneColor = mspclHex(0x1e, 0x2c, 0x48) // deep astral lapis-slate
		base.stoneRough = 0.62
		base.stoneMetal = 0.10
		base.metalColor = mspclHex(0xd8, 0xae, 0x46) // burnished celestial gold
		base.metalRough = 0.22
		base.metalMetal = 0.94
		base.runeColor = mspclHex(0x46, 0xc8, 0xff) // astral azure glow
		base.runeEmissive = 2.8
		base.flameColor = mspclHex(0xff, 0xd8, 0x64) // golden stardust core
		base.flameEmissive = 3.0
	default: // arcane
		base.stoneColor = mspclHex(0x2d, 0x32, 0x3c) // carved arcane slate
		base.stoneRough = 0.78
		base.stoneMetal = 0.06
		base.metalColor = mspclHex(0xc4, 0x9b, 0x44) // inlaid burnished brass
		base.metalRough = 0.28
		base.metalMetal = 0.90
		base.runeColor = mspclHex(0x28, 0xe0, 0xff) // glowing cyan arcane runes
		base.runeEmissive = 3.0
		base.flameColor = mspclHex(0x88, 0xf2, 0xff) // crystalline arcane prism core
		base.flameEmissive = 3.4
	}
	return base
}

type mspclMeshSet struct {
	stone     *mspclSubmesh
	metal     *mspclSubmesh
	iron      *mspclSubmesh
	wax       *mspclSubmesh
	runeGlow  *mspclSubmesh
	flameGlow *mspclSubmesh
}

func mspclNewMeshSet() *mspclMeshSet {
	return &mspclMeshSet{
		stone:     &mspclSubmesh{},
		metal:     &mspclSubmesh{},
		iron:      &mspclSubmesh{},
		wax:       &mspclSubmesh{},
		runeGlow:  &mspclSubmesh{},
		flameGlow: &mspclSubmesh{},
	}
}

func (ms *mspclMeshSet) all() []*mspclSubmesh {
	return []*mspclSubmesh{ms.stone, ms.metal, ms.iron, ms.wax, ms.runeGlow, ms.flameGlow}
}

func mspclBuild(opts mspclOptions) (*scenemodel.Built, mspclReport, error) {
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return nil, mspclReport{}, fmt.Errorf("gen mesh spellcircle: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return nil, mspclReport{}, fmt.Errorf("gen mesh spellcircle: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mspclReport{}, fmt.Errorf("gen mesh spellcircle: height must be finite and > 0, got %v", opts.Height)
	}

	ms := mspclNewMeshSet()
	rng := mspclNewRNG(opts.Seed)

	// Build in canonical radius=1.5m space (diameter=3.0m), then scale X/Z to match width/depth
	// and scale Y cleanly to match requested height (when props are enabled) or low-profile slab height.
	const baseRadius = 1.5
	switch opts.Style {
	case "arcane":
		mspclBuildArcane(ms, rng, baseRadius, opts.Height, opts.Props)
	case "summoning":
		mspclBuildSummoning(ms, rng, baseRadius, opts.Height, opts.Props)
	case "celestial":
		mspclBuildCelestial(ms, rng, baseRadius, opts.Height, opts.Props)
	default:
		return nil, mspclReport{}, fmt.Errorf("gen mesh spellcircle: unsupported style %q", opts.Style)
	}

	// Ground cleanly on Y = 0 and scale X/Z to match requested width/depth.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	minX, maxX := math.Inf(1), math.Inf(-1)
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
		return nil, mspclReport{}, errors.New("gen mesh spellcircle: generated empty mesh")
	}

	spanX := maxX - minX
	spanZ := maxZ - minZ
	scaleX := 1.0
	if spanX > 1e-6 {
		scaleX = opts.Width / spanX
	}
	scaleZ := 1.0
	if spanZ > 1e-6 {
		scaleZ = opts.Depth / spanZ
	}
	scaleY := 1.0
	spanY := maxY - minY
	if opts.Props && spanY > 1e-6 {
		scaleY = opts.Height / spanY
	}

	// Re-transform positions and normals cleanly (accounting for non-uniform scale on normals).
	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * scaleX)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * scaleY)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * scaleZ)
		}
		if math.Abs(scaleX-scaleY) > 1e-6 || math.Abs(scaleX-scaleZ) > 1e-6 {
			invX, invY, invZ := 1.0/scaleX, 1.0/scaleY, 1.0/scaleZ
			for i := range sm.normals {
				nx, ny, nz := mspclNormalize3(
					float64(sm.normals[i].X)*invX,
					float64(sm.normals[i].Y)*invY,
					float64(sm.normals[i].Z)*invZ,
				)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	pal := mspclPaletteForStyle(opts.Style)
	runeEmissive := math3d.Vec3{}
	flameEmissive := math3d.Vec3{}
	if opts.Glow {
		runeEmissive = math3d.Vec3{
			X: float32(pal.runeColor[0] * pal.runeEmissive),
			Y: float32(pal.runeColor[1] * pal.runeEmissive),
			Z: float32(pal.runeColor[2] * pal.runeEmissive),
		}
		flameEmissive = math3d.Vec3{
			X: float32(pal.flameColor[0] * pal.flameEmissive),
			Y: float32(pal.flameColor[1] * pal.flameEmissive),
			Z: float32(pal.flameColor[2] * pal.flameEmissive),
		}
	}

	type mspclGroup struct {
		mesh *mspclSubmesh
		mat  scenemodel.Material
	}
	groups := []mspclGroup{
		{
			mesh: ms.stone,
			mat: scenemodel.Material{
				Name:      "spellcircle_stone",
				BaseColor: mspclVec4(pal.stoneColor, 1),
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
		{
			mesh: ms.metal,
			mat: scenemodel.Material{
				Name:      "spellcircle_metal",
				BaseColor: mspclVec4(pal.metalColor, 1),
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: ms.iron,
			mat: scenemodel.Material{
				Name:      "spellcircle_iron",
				BaseColor: mspclVec4(pal.ironColor, 1),
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			mesh: ms.wax,
			mat: scenemodel.Material{
				Name:      "spellcircle_wax",
				BaseColor: mspclVec4(pal.waxColor, 1),
				Roughness: pal.waxRough,
				Metallic:  pal.waxMetal,
			},
		},
		{
			mesh: ms.runeGlow,
			mat: scenemodel.Material{
				Name:      "spellcircle_rune_glow",
				BaseColor: mspclVec4(pal.runeColor, 1),
				Roughness: 0.18,
				Metallic:  0.12,
				Emissive:  runeEmissive,
			},
		},
		{
			mesh: ms.flameGlow,
			mat: scenemodel.Material{
				Name:      "spellcircle_flame_glow",
				BaseColor: mspclVec4(pal.flameColor, 1),
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  flameEmissive,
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
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spellcircle")
	if err := root.AddChild(node); err != nil {
		return nil, mspclReport{}, fmt.Errorf("gen mesh spellcircle: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spellcircle": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spellcircle",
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

	rep := mspclReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Glow:        opts.Glow,
		Props:       opts.Props,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mspclCleanVec3(bMin),
		BoundsMax:   mspclCleanVec3(bMax),
		HasEmissive: hasEmissive,
	}
	return built, rep, nil
}

func mspclWriteGLB(outPath string, opts mspclOptions) (mspclReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspclReport{}, errors.New("gen mesh spellcircle: output path is required")
	}
	built, rep, err := mspclBuild(opts)
	if err != nil {
		return mspclReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspclReport{}, fmt.Errorf("gen mesh spellcircle: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspclReport{}, fmt.Errorf("gen mesh spellcircle: mkdir: %w", err)
	}
	if err := mspclWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspclReport{}, fmt.Errorf("gen mesh spellcircle: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Style Builders ---

// mspclBuildArcane builds a raised concentric carved slate & inlaid brass/cyan rune floor seal
// with an inscribed hexagram star, 6 peripheral glowing crystal node pedestals, and a hovering
// faceted arcane focus prism encircled by a tilted brass halo in the center.
func mspclBuildArcane(ms *mspclMeshSet, rng *mspclRNG, radius, targetHeight float64, includeProps bool) {
	// Stepped circular carved stone dais base.
	mspclAddCylinder(ms.stone, 0, 0.0, 0, radius, radius*0.98, 0.045, mspclSegsRing)
	mspclAddRingBand(ms.stone, 0, 0.045, 0, radius*0.80, radius*0.95, 0.025, mspclSegsRing)
	mspclAddRingBand(ms.stone, 0, 0.045, 0, radius*0.56, radius*0.64, 0.020, mspclSegsRing)
	mspclAddCylinder(ms.stone, 0, 0.045, 0, radius*0.26, radius*0.23, 0.032, 24)

	// Inlaid burnished brass trim rings bordering the rune channels.
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.945, radius*0.968, 0.012, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.785, radius*0.805, 0.012, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.063, 0, radius*0.545, radius*0.565, 0.010, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.075, 0, radius*0.220, radius*0.242, 0.010, 24)

	// Glowing cyan concentric rune rings.
	mspclAddRingBand(ms.runeGlow, 0, 0.056, 0, radius*0.695, radius*0.735, 0.014, mspclSegsRing)
	mspclAddRingBand(ms.runeGlow, 0, 0.052, 0, radius*0.440, radius*0.470, 0.012, mspclSegsRing)
	mspclAddCylinder(ms.runeGlow, 0, 0.076, 0, radius*0.14, radius*0.14, 0.008, 24)

	// Inscribed hexagram (two interlocked equilateral triangles) in glowing cyan + brass backing.
	hexR := radius * 0.715
	for tri := 0; tri < 2; tri++ {
		rot := float64(tri) * math.Pi / 3.0
		var pts [3][3]float64
		for i := 0; i < 3; i++ {
			ang := rot + float64(i)*2.0*math.Pi/3.0
			pts[i] = [3]float64{hexR * math.Cos(ang), 0.060, hexR * math.Sin(ang)}
		}
		for i := 0; i < 3; i++ {
			a := pts[i]
			b := pts[(i+1)%3]
			mspclAddBeam(ms.metal, [3]float64{a[0], 0.054, a[2]}, [3]float64{b[0], 0.054, b[2]}, 0.044, 0.012)
			mspclAddBeam(ms.runeGlow, a, b, 0.022, 0.014)
		}
	}

	// 18 radial geometric rune glyph blocks arranged along the outer rune track.
	glyphCount := 18
	glyphR := radius * 0.875
	for i := 0; i < glyphCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(glyphCount)
		cx := glyphR * math.Cos(ang)
		cz := glyphR * math.Sin(ang)
		mspclAddOrientedBox(ms.runeGlow, cx, 0.073, cz, 0.022, 0.008, 0.095, ang)
		// Secondary cross-bar glyph stroke for arcane character look.
		side := 0.028
		if i%2 == 1 {
			side = -0.028
		}
		gx := (glyphR + side) * math.Cos(ang+0.03)
		gz := (glyphR + side) * math.Sin(ang+0.03)
		mspclAddOrientedBox(ms.runeGlow, gx, 0.073, gz, 0.055, 0.008, 0.018, ang)
	}

	if !includeProps {
		return
	}

	// 6 peripheral glowing crystal node pedestals at the hexagram vertices.
	pedR := radius * 0.86
	pedBaseH := math.Max(0.22, targetHeight*0.34)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		px := pedR * math.Cos(ang)
		pz := pedR * math.Sin(ang)

		// Hexagonal stepped carved stone pedestal.
		mspclAddCylinder(ms.stone, px, 0.068, pz, 0.135, 0.120, 0.045, 6)
		mspclAddCylinder(ms.stone, px, 0.113, pz, 0.092, 0.082, pedBaseH, 6)
		mspclAddCylinder(ms.stone, px, 0.113+pedBaseH, pz, 0.118, 0.128, 0.038, 6)

		// Brass collar & 3 holding claws cradling the crystal.
		topY := 0.151 + pedBaseH
		mspclAddRingBand(ms.metal, px, topY-0.012, pz, 0.078, 0.108, 0.018, 12)
		for c := 0; c < 3; c++ {
			cAng := ang + float64(c)*2.0*math.Pi/3.0
			p0 := [3]float64{px + 0.088*math.Cos(cAng), topY, pz + 0.088*math.Sin(cAng)}
			p1 := [3]float64{px + 0.060*math.Cos(cAng), topY + 0.095, pz + 0.060*math.Sin(cAng)}
			mspclAddTube(ms.metal, [][3]float64{p0, p1}, 0.011, 6, true)
		}

		// Primary faceted arcane crystal spire + secondary crystal shard.
		crystH := 0.22 + 0.06*rng.float64()
		mspclAddCrystalSpire(ms.runeGlow, px, topY-0.01, pz, 0.048, crystH, 6, ang+rng.float64()*0.4, 0.06*(rng.float64()-0.5))
		shAng := ang + 0.8 + rng.float64()*0.5
		sx := px + 0.042*math.Cos(shAng)
		sz := pz + 0.042*math.Sin(shAng)
		mspclAddCrystalSpire(ms.flameGlow, sx, topY-0.01, sz, 0.026, crystH*0.58, 5, shAng, 0.18)
	}

	// Hovering central arcane focus prism (bipyramid crystal) + tilted brass halo ring.
	focusY := math.Max(0.48, targetHeight*0.68)
	prismH := math.Max(0.24, targetHeight*0.32)
	mspclAddBipyramid(ms.flameGlow, 0, focusY, 0, 0.115, prismH*0.55, prismH*0.45, 6)
	mspclAddTorus(ms.metal, [3]float64{0, focusY, 0}, [3]float64{0.35, 0.90, 0.22}, 0.21, 0.012, 32, 10)
	mspclAddTorus(ms.runeGlow, [3]float64{0, focusY, 0}, [3]float64{-0.28, 0.92, -0.25}, 0.26, 0.008, 32, 8)
}

// mspclBuildSummoning builds a dark ritual summoning floor seal with an octagonal cracked obsidian
// slab, glowing crimson pentagram geometry, iron binding chains & stakes, 5 perimeter melting wax
// candle clusters with glowing flames, and 5 brass incense censers.
func mspclBuildSummoning(ms *mspclMeshSet, rng *mspclRNG, radius, targetHeight float64, includeProps bool) {
	// Octagonal stepped dark obsidian slab.
	mspclAddCylinder(ms.stone, 0, 0.0, 0, radius, radius*0.97, 0.052, 8)
	mspclAddCylinder(ms.stone, 0, 0.052, 0, radius*0.92, radius*0.90, 0.026, 8)

	// 8 subtle radial crack/joint relief plates around the octagonal rim.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		p0 := [3]float64{radius * 0.62 * math.Cos(ang), 0.079, radius * 0.62 * math.Sin(ang)}
		p1 := [3]float64{radius * 0.88 * math.Cos(ang), 0.079, radius * 0.88 * math.Sin(ang)}
		mspclAddBeam(ms.iron, p0, p1, 0.016, 0.008)
	}

	// Dual glowing crimson summoning circles + forged iron rim border.
	mspclAddRingBand(ms.iron, 0, 0.078, 0, radius*0.79, radius*0.825, 0.016, mspclSegsRing)
	mspclAddRingBand(ms.runeGlow, 0, 0.078, 0, radius*0.74, radius*0.778, 0.014, mspclSegsRing)
	mspclAddRingBand(ms.runeGlow, 0, 0.078, 0, radius*0.64, radius*0.665, 0.012, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.078, 0, radius*0.24, radius*0.265, 0.012, 24)
	mspclAddCylinder(ms.runeGlow, 0, 0.078, 0, radius*0.16, radius*0.16, 0.010, 16)

	// Glowing crimson pentagram (5-pointed star connecting vertex i to i+2 mod 5).
	pentR := radius * 0.748
	var pVerts [5][3]float64
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/5.0
		pVerts[i] = [3]float64{pentR * math.Cos(ang), 0.083, pentR * math.Sin(ang)}
	}
	for i := 0; i < 5; i++ {
		a := pVerts[i]
		b := pVerts[(i+2)%5]
		mspclAddBeam(ms.iron, [3]float64{a[0], 0.079, a[2]}, [3]float64{b[0], 0.079, b[2]}, 0.044, 0.010)
		mspclAddBeam(ms.runeGlow, a, b, 0.024, 0.014)
	}

	// 15 ritual rune bars between the two crimson rings.
	for i := 0; i < 15; i++ {
		ang := float64(i)*2.0*math.Pi/15.0 + 0.1
		rx := radius * 0.702 * math.Cos(ang)
		rz := radius * 0.702 * math.Sin(ang)
		mspclAddOrientedBox(ms.runeGlow, rx, 0.084, rz, 0.018, 0.008, 0.068, ang)
	}

	if !includeProps {
		return
	}

	// 5 forged iron anchor stakes & draped iron binding chains around the perimeter.
	stakeR := radius * 0.87
	stakeH := math.Max(0.24, targetHeight*0.42)
	var anchorPts [5][3]float64
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/5.0 + math.Pi/5.0
		sx := stakeR * math.Cos(ang)
		sz := stakeR * math.Sin(ang)
		mspclAddCylinder(ms.iron, sx, 0.076, sz, 0.032, 0.022, stakeH, 8)
		mspclAddTorus(ms.iron, [3]float64{sx, 0.076 + stakeH - 0.03, sz}, [3]float64{math.Cos(ang), 0, math.Sin(ang)}, 0.042, 0.011, 16, 8)
		anchorPts[i] = [3]float64{sx, 0.076 + stakeH - 0.03, sz}
	}
	for i := 0; i < 5; i++ {
		mspclAddChainArc(ms.iron, anchorPts[i], anchorPts[(i+1)%5], 0.11, 10)
	}

	// 5 perimeter melting wax candle clusters at the pentagram points.
	candleR := radius * 0.80
	maxCandleH := math.Max(0.28, targetHeight*0.72)
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/5.0
		bx := candleR * math.Cos(ang)
		bz := candleR * math.Sin(ang)

		// Melted wax puddle base on the stone slab.
		mspclAddCylinder(ms.wax, bx, 0.078, bz, 0.145, 0.130, 0.016, 14)

		// 3 candles per cluster with varied heights & offsets.
		offsets := [3][2]float64{
			{0.0, 0.0},
			{0.068 * math.Cos(ang+1.3), 0.068 * math.Sin(ang+1.3)},
			{0.068 * math.Cos(ang-1.3), 0.068 * math.Sin(ang-1.3)},
		}
		heights := [3]float64{
			maxCandleH * (0.82 + 0.16*rng.float64()),
			maxCandleH * (0.54 + 0.18*rng.float64()),
			maxCandleH * (0.38 + 0.16*rng.float64()),
		}
		radii := [3]float64{0.042, 0.034, 0.030}
		for c := 0; c < 3; c++ {
			cx := bx + offsets[c][0]
			cz := bz + offsets[c][1]
			ch := heights[c]
			cr := radii[c]
			mspclAddCylinder(ms.wax, cx, 0.090, cz, cr*1.08, cr*0.96, ch, mspclSegsProp)
			// Wax drip collar near top.
			mspclAddTorus(ms.wax, [3]float64{cx, 0.090 + ch - 0.014, cz}, [3]float64{0, 1, 0}, cr*0.98, 0.010, 14, 6)
			// Dark wick + sculpted glowing teardrop flame.
			mspclAddCylinder(ms.iron, cx, 0.090+ch, cz, 0.004, 0.003, 0.018, 6)
			mspclAddFlame(ms.flameGlow, cx, 0.090+ch+0.014, cz, cr*0.58, 0.075+0.025*rng.float64(), 10)
		}
	}

	// 5 footed brass incense censers placed between candle clusters.
	censerR := radius * 0.50
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/5.0 + math.Pi/5.0
		cx := censerR * math.Cos(ang)
		cz := censerR * math.Sin(ang)
		// Footed brass pedestal & bowl.
		mspclAddCylinder(ms.metal, cx, 0.078, cz, 0.068, 0.042, 0.040, 12)
		mspclAddCylinder(ms.metal, cx, 0.118, cz, 0.048, 0.098, 0.072, 12)
		mspclAddTorus(ms.metal, [3]float64{cx, 0.190, cz}, [3]float64{0, 1, 0}, 0.098, 0.012, 16, 8)
		// Glowing incense ember bed inside the censer.
		mspclAddCylinder(ms.flameGlow, cx, 0.172, cz, 0.072, 0.056, 0.026, 12)
	}
}

// mspclBuildCelestial builds a golden/azure astral temple floor astrolabe seal with interlocking
// zodiac rings, sun-and-crescent relief inlays, 4 cardinal miniature obelisk markers, and a
// glowing stardust core disc crowned by interlocking armillary arcs.
func mspclBuildCelestial(ms *mspclMeshSet, rng *mspclRNG, radius, targetHeight float64, includeProps bool) {
	// Circular stepped lapis-slate temple dais.
	mspclAddCylinder(ms.stone, 0, 0.0, 0, radius, radius*0.985, 0.042, mspclSegsRing)
	mspclAddCylinder(ms.stone, 0, 0.042, 0, radius*0.92, radius*0.91, 0.026, mspclSegsRing)

	// Concentric burnished gold zodiac rings.
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.88, radius*0.915, 0.016, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.68, radius*0.715, 0.016, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.42, radius*0.448, 0.014, mspclSegsRing)
	mspclAddRingBand(ms.metal, 0, 0.068, 0, radius*0.21, radius*0.235, 0.014, 32)

	// 12 zodiac sector divider spokes in burnished gold.
	for i := 0; i < 12; i++ {
		ang := float64(i) * math.Pi / 6.0
		p0 := [3]float64{radius * 0.44 * math.Cos(ang), 0.074, radius * 0.44 * math.Sin(ang)}
		p1 := [3]float64{radius * 0.89 * math.Cos(ang), 0.074, radius * 0.89 * math.Sin(ang)}
		mspclAddBeam(ms.metal, p0, p1, 0.018, 0.012)
	}

	// Glowing azure astral rune rings and constellation nodes.
	mspclAddRingBand(ms.runeGlow, 0, 0.070, 0, radius*0.77, radius*0.798, 0.010, mspclSegsRing)
	mspclAddRingBand(ms.runeGlow, 0, 0.070, 0, radius*0.54, radius*0.562, 0.010, mspclSegsRing)

	// Glowing golden stardust core disc with 8 inlaid sunbeam rays.
	mspclAddCylinder(ms.flameGlow, 0, 0.068, 0, radius*0.20, radius*0.19, 0.014, 32)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		p0 := [3]float64{radius * 0.22 * math.Cos(ang), 0.075, radius * 0.22 * math.Sin(ang)}
		p1 := [3]float64{radius * 0.42 * math.Cos(ang), 0.075, radius * 0.42 * math.Sin(ang)}
		mspclAddBeam(ms.metal, p0, p1, 0.024, 0.012)
	}

	// Crescent-and-sun relief inlays alternating in the outer zodiac band.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		cx := radius * 0.79 * math.Cos(ang)
		cz := radius * 0.79 * math.Sin(ang)
		if i%2 == 0 {
			// Sun medallion relief.
			mspclAddCylinder(ms.metal, cx, 0.074, cz, 0.062, 0.058, 0.014, 16)
			mspclAddCylinder(ms.flameGlow, cx, 0.088, cz, 0.032, 0.030, 0.006, 12)
		} else {
			// Crescent moon arc relief.
			mspclAddArcBand(ms.metal, cx, 0.074, cz, 0.038, 0.068, 0.014, ang-1.2, ang+1.2, 12)
		}
	}

	// Small glowing astral star nodes scattered deterministically along the mid track.
	for i := 0; i < 12; i++ {
		ang := float64(i)*math.Pi/6.0 + math.Pi/12.0 + (rng.float64()-0.5)*0.08
		sr := radius * (0.49 + 0.14*rng.float64())
		sx := sr * math.Cos(ang)
		sz := sr * math.Sin(ang)
		mspclAddCylinder(ms.runeGlow, sx, 0.070, sz, 0.024, 0.020, 0.010, 8)
	}

	if !includeProps {
		return
	}

	// 4 cardinal miniature carved obelisk markers at N/E/S/W.
	obR := radius * 0.85
	obShaftH := math.Max(0.32, targetHeight*0.62)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		ox := obR * math.Cos(ang)
		oz := obR * math.Sin(ang)

		// Stepped stone plinth.
		mspclAddOrientedBox(ms.stone, ox, 0.068+0.025, oz, 0.21, 0.050, 0.21, ang)
		mspclAddOrientedBox(ms.stone, ox, 0.118+0.020, oz, 0.16, 0.040, 0.16, ang)
		// Tapered square stone obelisk shaft.
		mspclAddTaperedSquarePillar(ms.stone, ox, 0.158, oz, 0.125, 0.082, obShaftH, ang)
		// Burnished gold pyramidion cap.
		mspclAddPyramidCap(ms.metal, ox, 0.158+obShaftH, oz, 0.084, 0.11, ang)
		// Inlaid glowing azure rune strip facing the center of the circle.
		inX := ox - 0.056*math.Cos(ang)
		inZ := oz - 0.056*math.Sin(ang)
		mspclAddOrientedBox(ms.runeGlow, inX, 0.158+obShaftH*0.50, inZ, 0.012, obShaftH*0.68, 0.026, ang)
	}

	// Interlocking raised golden armillary astrolabe rings hovering above the stardust core.
	astroY := math.Max(0.42, targetHeight*0.58)
	astroR := math.Min(radius*0.30, targetHeight*0.42)
	mspclAddTorus(ms.metal, [3]float64{0, astroY, 0}, [3]float64{0, 1, 0}, astroR, 0.014, 36, 10)
	mspclAddTorus(ms.metal, [3]float64{0, astroY, 0}, [3]float64{0.72, 0.55, 0.42}, astroR*0.86, 0.012, 32, 10)
	mspclAddTorus(ms.runeGlow, [3]float64{0, astroY, 0}, [3]float64{-0.65, 0.62, 0.44}, astroR*0.72, 0.009, 32, 8)
	// Central glowing astral sphere/orb.
	mspclAddBipyramid(ms.flameGlow, 0, astroY, 0, astroR*0.24, astroR*0.24, astroR*0.24, 10)
}

// --- Geometry Primitives ---

type mspclSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspclSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mspclNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspclSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspclSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mspclAddFlatQuad(m *mspclSubmesh, p0, p1, p2, p3 [3]float64) {
	e1 := mspclSub3(p1, p0)
	e2 := mspclSub3(p2, p0)
	n := mspclCross3(e1, e2)
	nx, ny, nz := mspclNormalize3(n[0], n[1], n[2])
	v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	v3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	m.addQuad(v0, v1, v2, v3)
}

func mspclAddFlatTri(m *mspclSubmesh, p0, p1, p2 [3]float64) {
	e1 := mspclSub3(p1, p0)
	e2 := mspclSub3(p2, p0)
	n := mspclCross3(e1, e2)
	nx, ny, nz := mspclNormalize3(n[0], n[1], n[2])
	v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 0.5, 1)
	m.addTri(v0, v1, v2)
}

func mspclAddOrientedBox(m *mspclSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*cosY - lz*sinY,
			cy + ly,
			cz + lx*sinY + lz*cosY,
		}
	}
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(hx, -hy, -hz)
	c110 := pt(hx, hy, -hz)
	c010 := pt(-hx, hy, -hz)
	c001 := pt(-hx, -hy, hz)
	c101 := pt(hx, -hy, hz)
	c111 := pt(hx, hy, hz)
	c011 := pt(-hx, hy, hz)

	mspclAddFlatQuad(m, c001, c101, c111, c011) // +Z
	mspclAddFlatQuad(m, c100, c000, c010, c110) // -Z
	mspclAddFlatQuad(m, c101, c100, c110, c111) // +X
	mspclAddFlatQuad(m, c000, c001, c011, c010) // -X
	mspclAddFlatQuad(m, c011, c111, c110, c010) // +Y
	mspclAddFlatQuad(m, c000, c100, c101, c001) // -Y
}

// mspclAddBeam adds a horizontal rectangular bar from p0 to p1 with given width and height.
func mspclAddBeam(m *mspclSubmesh, p0, p1 [3]float64, width, height float64) {
	dx := p1[0] - p0[0]
	dz := p1[2] - p0[2]
	length := math.Sqrt(dx*dx + dz*dz)
	if length < 1e-6 {
		return
	}
	cx := (p0[0] + p1[0]) * 0.5
	cy := (p0[1] + p1[1]) * 0.5
	cz := (p0[2] + p1[2]) * 0.5
	yaw := math.Atan2(dz, dx)
	mspclAddOrientedBox(m, cx, cy, cz, length, height, width, yaw)
}

// mspclAddCylinder adds a closed tapered vertical cylinder from y0 to y0+h.
func mspclAddCylinder(m *mspclSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mspclNormalize3(ca, slope, sa)
		botIdx[i] = m.addVertex(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		topIdx[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(botIdx[i], topIdx[i], topIdx[i+1], botIdx[i+1])
	}

	// Top cap (+Y).
	cTop := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	ringTop := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringTop[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		m.addTri(cTop, ringTop[(i+1)%segs], ringTop[i])
	}

	// Bottom cap (-Y).
	cBot := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	ringBot := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringBot[i] = m.addVertex(cx+rBot*ca, y0, cz+rBot*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		m.addTri(cBot, ringBot[i], ringBot[(i+1)%segs])
	}
}

// mspclAddRingBand adds a closed annular flat-topped ring from rIn to rOut and y0 to y0+h.
func mspclAddRingBand(m *mspclSubmesh, cx, y0, cz, rIn, rOut, h float64, segs int) {
	mspclAddArcBand(m, cx, y0, cz, rIn, rOut, h, 0, 2.0*math.Pi, segs)
}

// mspclAddArcBand adds a closed annular arc segment from angStart to angEnd.
func mspclAddArcBand(m *mspclSubmesh, cx, y0, cz, rIn, rOut, h, angStart, angEnd float64, segs int) {
	if segs < 2 || h <= 0 || rOut <= rIn {
		return
	}
	y1 := y0 + h
	full := math.Abs((angEnd-angStart)-2.0*math.Pi) < 1e-6

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := angStart + (angEnd-angStart)*t0
		a1 := angStart + (angEnd-angStart)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		inB0 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		inB1 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		outB0 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		outB1 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}

		inT0 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}
		inT1 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}
		outT0 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}
		outT1 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}

		// Top face (+Y).
		mspclAddFlatQuad(m, inT0, inT1, outT1, outT0)
		// Bottom face (-Y).
		mspclAddFlatQuad(m, outB0, outB1, inB1, inB0)
		// Outer wall.
		mspclAddFlatQuad(m, outB0, outT0, outT1, outB1)
		// Inner wall.
		mspclAddFlatQuad(m, inB1, inT1, inT0, inB0)

		if !full && i == 0 {
			mspclAddFlatQuad(m, outB0, inB0, inT0, outT0)
		}
		if !full && i == segs-1 {
			mspclAddFlatQuad(m, inB1, outB1, outT1, inT1)
		}
	}
}

// mspclAddCrystalSpire adds a faceted polygonal crystal prism terminating in a sharp apex.
func mspclAddCrystalSpire(m *mspclSubmesh, cx, y0, cz, r, h float64, sides int, yaw, tilt float64) {
	if sides < 3 || h <= 0 || r <= 0 {
		return
	}
	shaftH := h * 0.70
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)
	xform := func(lx, ly, lz float64) [3]float64 {
		// Tilt in local X-Y plane, then rotate around Y by yaw.
		tx := lx*cosT - ly*sinT
		ty := lx*sinT + ly*cosT
		tz := lz
		return [3]float64{
			cx + tx*cosY - tz*sinY,
			y0 + ty,
			cz + tx*sinY + tz*cosY,
		}
	}

	bot := make([][3]float64, sides)
	mid := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = xform(r*ca, 0, r*sa)
		mid[i] = xform(r*0.86*ca, shaftH, r*0.86*sa)
	}
	apex := xform(0, h, 0)
	baseCenter := xform(0, 0, 0)
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		mspclAddFlatQuad(m, bot[i], mid[i], mid[ni], bot[ni])
		mspclAddFlatTri(m, mid[i], apex, mid[ni])
		mspclAddFlatTri(m, baseCenter, bot[i], bot[ni])
	}
}

// mspclAddBipyramid adds a floating double-ended faceted crystal prism centered at (cx, cy, cz).
func mspclAddBipyramid(m *mspclSubmesh, cx, cy, cz, r, hUp, hDown float64, sides int) {
	if sides < 3 || r <= 0 {
		return
	}
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		ring[i] = [3]float64{cx + r*math.Cos(ang), cy, cz + r*math.Sin(ang)}
	}
	top := [3]float64{cx, cy + hUp, cz}
	bot := [3]float64{cx, cy - hDown, cz}
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		mspclAddFlatTri(m, ring[i], top, ring[ni])
		mspclAddFlatTri(m, ring[ni], bot, ring[i])
	}
}

// mspclAddFlame adds a sculpted teardrop candle flame centered at (cx, y0, cz).
func mspclAddFlame(m *mspclSubmesh, cx, y0, cz, r, h float64, segs int) {
	if segs < 4 || h <= 0 || r <= 0 {
		return
	}
	levels := [5][2]float64{
		{0.0, 0.25},
		{0.25, 1.0},
		{0.55, 0.78},
		{0.82, 0.36},
		{1.0, 0.0},
	}
	rings := make([][][3]float64, len(levels)-1)
	for l := 0; l < len(levels)-1; l++ {
		rings[l] = make([][3]float64, segs)
		y := y0 + h*levels[l][0]
		rad := r * levels[l][1]
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rings[l][i] = [3]float64{cx + rad*math.Cos(ang), y, cz + rad*math.Sin(ang)}
		}
	}
	tip := [3]float64{cx, y0 + h, cz}
	botC := [3]float64{cx, y0, cz}
	for l := 0; l < len(rings)-1; l++ {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			mspclAddFlatQuad(m, rings[l][i], rings[l+1][i], rings[l+1][ni], rings[l][ni])
		}
	}
	topRing := rings[len(rings)-1]
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mspclAddFlatTri(m, topRing[i], tip, topRing[ni])
		mspclAddFlatTri(m, botC, rings[0][i], rings[0][ni])
	}
}

// mspclAddTaperedSquarePillar adds a tapered 4-sided obelisk shaft from y0 to y0+h.
func mspclAddTaperedSquarePillar(m *mspclSubmesh, cx, y0, cz, wBot, wTop, h, yaw float64) {
	hb, ht := wBot*0.5, wTop*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, y, lz float64) [3]float64 {
		return [3]float64{cx + lx*cosY - lz*sinY, y, cz + lx*sinY + lz*cosY}
	}
	b := [4][3]float64{pt(-hb, y0, -hb), pt(hb, y0, -hb), pt(hb, y0, hb), pt(-hb, y0, hb)}
	t := [4][3]float64{pt(-ht, y0+h, -ht), pt(ht, y0+h, -ht), pt(ht, y0+h, ht), pt(-ht, y0+h, ht)}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mspclAddFlatQuad(m, b[ni], b[i], t[i], t[ni])
	}
	mspclAddFlatQuad(m, b[0], b[1], b[2], b[3])
	mspclAddFlatQuad(m, t[3], t[2], t[1], t[0])
}

// mspclAddPyramidCap adds a 4-sided pyramidion cap for an obelisk.
func mspclAddPyramidCap(m *mspclSubmesh, cx, y0, cz, wBase, h, yaw float64) {
	hb := wBase * 0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, y, lz float64) [3]float64 {
		return [3]float64{cx + lx*cosY - lz*sinY, y, cz + lx*sinY + lz*cosY}
	}
	b := [4][3]float64{pt(-hb, y0, -hb), pt(hb, y0, -hb), pt(hb, y0, hb), pt(-hb, y0, hb)}
	apex := [3]float64{cx, y0 + h, cz}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mspclAddFlatTri(m, b[ni], b[i], apex)
	}
	mspclAddFlatQuad(m, b[0], b[1], b[2], b[3])
}

// mspclAddChainArc adds alternating oriented torus chain links draped along a sagging catenary.
func mspclAddChainArc(m *mspclSubmesh, p0, p1 [3]float64, sag float64, links int) {
	if links < 2 {
		return
	}
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		pos := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t - 4.0*sag*t*(1.0-t),
			p0[2] + (p1[2]-p0[2])*t,
		}
		dir := mspclSub3(p1, p0)
		dx, dy, dz := mspclNormalize3(dir[0], dir[1], dir[2])
		axis := [3]float64{0, 1, 0}
		if i%2 == 1 {
			axis = mspclCross3([3]float64{dx, dy, dz}, [3]float64{0, 1, 0})
		}
		mspclAddTorus(m, pos, axis, 0.032, 0.009, 10, 6)
	}
}

func mspclAddTube(m *mspclSubmesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || segs < 3 || radius <= 0 {
		return
	}
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		switch i {
		case 0:
			d = mspclSub3(pts[1], pts[0])
		case n - 1:
			d = mspclSub3(pts[n-1], pts[n-2])
		default:
			d = mspclSub3(pts[i+1], pts[i-1])
		}
		tx, ty, tz := mspclNormalize3(d[0], d[1], d[2])
		tangents[i] = [3]float64{tx, ty, tz}
	}

	us := make([][3]float64, n)
	vs := make([][3]float64, n)
	us[0], vs[0] = mspclBasis(tangents[0])
	for i := 1; i < n; i++ {
		t := tangents[i]
		proj := mspclSub3(us[i-1], mspclScale3(t, mspclDot3(us[i-1], t)))
		if mspclLen3(proj) < 1e-6 {
			us[i], vs[i] = mspclBasis(t)
		} else {
			ux, uy, uz := mspclNormalize3(proj[0], proj[1], proj[2])
			us[i] = [3]float64{ux, uy, uz}
			c := mspclCross3(t, us[i])
			vx, vy, vz := mspclNormalize3(c[0], c[1], c[2])
			vs[i] = [3]float64{vx, vy, vz}
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		vf := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			d := mspclAdd3(mspclScale3(us[i], math.Cos(ang)), mspclScale3(vs[i], math.Sin(ang)))
			pt := mspclAdd3(pts[i], mspclScale3(d, radius))
			rings[i][j] = m.addVertex(pt[0], pt[1], pt[2], d[0], d[1], d[2], float64(j)/float64(segs), vf)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(rings[i][j], rings[i][nj], rings[i+1][nj])
			m.addTri(rings[i][j], rings[i+1][nj], rings[i+1][j])
		}
	}
	if capEnds {
		neg := mspclScale3(tangents[0], -1)
		c0 := m.addVertex(pts[0][0], pts[0][1], pts[0][2], neg[0], neg[1], neg[2], 0.5, 0.5)
		r0 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			d := mspclAdd3(mspclScale3(us[0], math.Cos(ang)), mspclScale3(vs[0], math.Sin(ang)))
			pt := mspclAdd3(pts[0], mspclScale3(d, radius))
			r0[j] = m.addVertex(pt[0], pt[1], pt[2], neg[0], neg[1], neg[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, r0[(j+1)%segs], r0[j])
		}

		tEnd := tangents[n-1]
		c1 := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], tEnd[0], tEnd[1], tEnd[2], 0.5, 0.5)
		r1 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			d := mspclAdd3(mspclScale3(us[n-1], math.Cos(ang)), mspclScale3(vs[n-1], math.Sin(ang)))
			pt := mspclAdd3(pts[n-1], mspclScale3(d, radius))
			r1[j] = m.addVertex(pt[0], pt[1], pt[2], tEnd[0], tEnd[1], tEnd[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, r1[j], r1[(j+1)%segs])
		}
	}
}

func mspclAddTorus(m *mspclSubmesh, center, axisDir [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax, ay, az := mspclNormalize3(axisDir[0], axisDir[1], axisDir[2])
	axis := [3]float64{ax, ay, az}
	u, v := mspclBasis(axis)

	rings := make([][]uint32, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		radDir := mspclAdd3(mspclScale3(u, math.Cos(theta)), mspclScale3(v, math.Sin(theta)))
		ringCenter := mspclAdd3(center, mspclScale3(radDir, majorR))
		rings[i] = make([]uint32, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			nDir := mspclAdd3(mspclScale3(radDir, math.Cos(phi)), mspclScale3(axis, math.Sin(phi)))
			pt := mspclAdd3(ringCenter, mspclScale3(nDir, minorR))
			rings[i][j] = m.addVertex(pt[0], pt[1], pt[2], nDir[0], nDir[1], nDir[2], float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			m.addTri(rings[i][j], rings[ni][j], rings[ni][nj])
			m.addTri(rings[i][j], rings[ni][nj], rings[i][nj])
		}
	}
}

// --- Math, Color, RNG, and File Helpers ---

func mspclBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mspclDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mspclCross3(ref, axis)
	ux, uy, uz := mspclNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mspclCross3(axis, u)
	vx, vy, vz := mspclNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mspclAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mspclSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mspclScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mspclDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mspclCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mspclLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mspclNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mspclHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mspclSRGBToLinear(float64(r) / 255.0),
		mspclSRGBToLinear(float64(g) / 255.0),
		mspclSRGBToLinear(float64(b) / 255.0),
	}
}

func mspclSRGBToLinear(c float64) float64 {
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

func mspclVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mspclCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mspclCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mspclCleanZero(v[0]), mspclCleanZero(v[1]), mspclCleanZero(v[2])}
}

type mspclRNG struct {
	state uint64
}

func mspclNewRNG(seed int64) *mspclRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspclRNG{state: s}
}

func (r *mspclRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspclRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mspclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspellcircle-*.tmp")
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
