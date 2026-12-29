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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrpbDefaultStyle  = "jungle"
	mrpbDefaultWidth  = 12.0
	mrpbDefaultDepth  = 1.8
	mrpbDefaultHeight = 3.2
	mrpbDefaultSag    = 0.35
	mrpbDefaultSeed   = int64(1)

	mrpbMinWidth  = 2.0
	mrpbMaxWidth  = 60.0
	mrpbMinDepth  = 0.6
	mrpbMaxDepth  = 8.0
	mrpbMinHeight = 1.2
	mrpbMaxHeight = 12.0
)

var MeshropebridgeCommand = &clikit.Command{
	Name:    "meshropebridge",
	Summary: "Generate procedural suspension rope bridge GLBs (jungle, himalayan, dungeon)",
	Define:  mrpbDefine,
}

type mrpbOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Sag     float64
	Damaged bool
	Seed    int64
}

type mrpbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sag       float64    `json:"sag"`
	Damaged   bool       `json:"damaged"`
	Seed      int64      `json:"seed"`
	Planks    int        `json:"planks"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrpbResult struct {
	clikit.Result
	mrpbReport
}

func mrpbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sag     float64
		damaged bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrpbDefaultStyle, "bridge `style`: jungle, himalayan, or dungeon")
	fs.Float64Var(&width, "width", mrpbDefaultWidth, "bridge span `width` along X in meters (2..60)")
	fs.Float64Var(&depth, "depth", mrpbDefaultDepth, "walkable deck `depth` along Z in meters (0.6..8)")
	fs.Float64Var(&height, "height", mrpbDefaultHeight, "anchor tower or pylon `height` in meters (1.2..12)")
	fs.Float64Var(&sag, "sag", mrpbDefaultSag, "catenary droop `factor` (0..1)")
	fs.BoolVar(&damaged, "damaged", false, "include broken, missing, or tilted planks and snapped suspenders")
	fs.Int64Var(&seed, "seed", mrpbDefaultSeed, "deterministic PRNG `seed` for plank jitter, damage, and flag wave")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ropebridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ropebridge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrpbValidStyle(style) {
			return clikit.Usagef("-style must be jungle, himalayan, or dungeon, got %q", style)
		}
		if !mrpbIsFinite(width) || width < mrpbMinWidth || width > mrpbMaxWidth {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mrpbMinWidth, mrpbMaxWidth, width)
		}
		if !mrpbIsFinite(depth) || depth < mrpbMinDepth || depth > mrpbMaxDepth {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mrpbMinDepth, mrpbMaxDepth, depth)
		}
		if !mrpbIsFinite(height) || height < mrpbMinHeight || height > mrpbMaxHeight {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mrpbMinHeight, mrpbMaxHeight, height)
		}
		if !mrpbIsFinite(sag) || sag < 0 || sag > 1 {
			return clikit.Usagef("-sag must be in [0, 1], got %v", sag)
		}

		opts := mrpbOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Sag:     sag,
			Damaged: damaged,
			Seed:    seed,
		}

		rep, err := mrpbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrpbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshropebridge"},
			mrpbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, sag=%.2f, damaged=%t, planks=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sag, rep.Damaged, rep.Planks, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrpbValidStyle(style string) bool {
	switch style {
	case "jungle", "himalayan", "dungeon":
		return true
	default:
		return false
	}
}

func mrpbNormalizeOptions(opts mrpbOptions) (mrpbOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mrpbDefaultStyle
	}
	if !mrpbValidStyle(opts.Style) {
		return mrpbOptions{}, fmt.Errorf("gen mesh ropebridge: unsupported style %q", opts.Style)
	}
	if !mrpbIsFinite(opts.Width) || opts.Width < mrpbMinWidth || opts.Width > mrpbMaxWidth {
		return mrpbOptions{}, fmt.Errorf("gen mesh ropebridge: width must be in [%v, %v], got %v", mrpbMinWidth, mrpbMaxWidth, opts.Width)
	}
	if !mrpbIsFinite(opts.Depth) || opts.Depth < mrpbMinDepth || opts.Depth > mrpbMaxDepth {
		return mrpbOptions{}, fmt.Errorf("gen mesh ropebridge: depth must be in [%v, %v], got %v", mrpbMinDepth, mrpbMaxDepth, opts.Depth)
	}
	if !mrpbIsFinite(opts.Height) || opts.Height < mrpbMinHeight || opts.Height > mrpbMaxHeight {
		return mrpbOptions{}, fmt.Errorf("gen mesh ropebridge: height must be in [%v, %v], got %v", mrpbMinHeight, mrpbMaxHeight, opts.Height)
	}
	if !mrpbIsFinite(opts.Sag) || opts.Sag < 0 || opts.Sag > 1 {
		return mrpbOptions{}, fmt.Errorf("gen mesh ropebridge: sag must be in [0, 1], got %v", opts.Sag)
	}
	return opts, nil
}

// ---------------------------------------------------------------------------
// Submesh & Material Palette
// ---------------------------------------------------------------------------

type mrpbVec3 struct {
	x, y, z float64
}

type mrpbSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mrpbNewSubmesh(mat scenemodel.Material) *mrpbSubmesh {
	return &mrpbSubmesh{material: mat}
}

type mrpbPalette struct {
	order []*mrpbSubmesh

	woodPlank   *mrpbSubmesh
	woodLog     *mrpbSubmesh
	rope        *mrpbSubmesh
	stone       *mrpbSubmesh
	iron        *mrpbSubmesh
	foliage     *mrpbSubmesh
	emissive    *mrpbSubmesh
	prayerFlags [5]*mrpbSubmesh
}

func (p *mrpbPalette) add(mat scenemodel.Material) *mrpbSubmesh {
	sm := mrpbNewSubmesh(mat)
	p.order = append(p.order, sm)
	return sm
}

func mrpbNewPalette(style string) *mrpbPalette {
	p := &mrpbPalette{}
	switch style {
	case "himalayan":
		p.stone = p.add(scenemodel.Material{
			Name:      "bridge_stone_cairn",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x74, 0x79, 0x7E)),
			Roughness: 0.88,
			Metallic:  0.02,
		})
		p.woodPlank = p.add(scenemodel.Material{
			Name:      "bridge_wood_slat",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x98, 0x7A, 0x58)),
			Roughness: 0.84,
			Metallic:  0.0,
		})
		p.iron = p.add(scenemodel.Material{
			Name:      "bridge_steel_cable",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x8A, 0x91, 0x99)),
			Roughness: 0.42,
			Metallic:  0.78,
		})
		p.rope = p.add(scenemodel.Material{
			Name:      "bridge_rope_tie",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0xB8, 0x9D, 0x72)),
			Roughness: 0.90,
			Metallic:  0.0,
		})
		flagSpecs := [5]struct {
			name    string
			r, g, b uint8
		}{
			{"bridge_flag_blue", 0x24, 0x5D, 0xB8},
			{"bridge_flag_white", 0xEC, 0xE7, 0xDC},
			{"bridge_flag_red", 0xC8, 0x2E, 0x29},
			{"bridge_flag_green", 0x2A, 0x8C, 0x4A},
			{"bridge_flag_yellow", 0xE5, 0xB2, 0x24},
		}
		for i, fs := range flagSpecs {
			p.prayerFlags[i] = p.add(scenemodel.Material{
				Name:      fs.name,
				BaseColor: mrpbVec4Color(mrpbHexLinear(fs.r, fs.g, fs.b)),
				Roughness: 0.86,
				Metallic:  0.0,
			})
		}
	case "dungeon":
		p.stone = p.add(scenemodel.Material{
			Name:      "bridge_obsidian_stone",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x36, 0x38, 0x3E)),
			Roughness: 0.84,
			Metallic:  0.05,
		})
		p.iron = p.add(scenemodel.Material{
			Name:      "bridge_forged_iron",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x2A, 0x2C, 0x30)),
			Roughness: 0.44,
			Metallic:  0.86,
		})
		p.woodPlank = p.add(scenemodel.Material{
			Name:      "bridge_charred_wood",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x3C, 0x2B, 0x22)),
			Roughness: 0.88,
			Metallic:  0.0,
		})
		glowRGB := mrpbHexLinear(0xFF, 0x78, 0x1E)
		p.emissive = p.add(scenemodel.Material{
			Name:      "bridge_brazier_glow",
			BaseColor: mrpbVec4Color(glowRGB),
			Roughness: 0.22,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(glowRGB[0]) * 3.2,
				Y: float32(glowRGB[1]) * 2.4,
				Z: float32(glowRGB[2]) * 1.4,
			},
		})
	default: // jungle
		p.woodPlank = p.add(scenemodel.Material{
			Name:      "bridge_wood_plank",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x7A, 0x54, 0x34)),
			Roughness: 0.84,
			Metallic:  0.0,
		})
		p.woodLog = p.add(scenemodel.Material{
			Name:      "bridge_wood_log",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x52, 0x37, 0x22)),
			Roughness: 0.88,
			Metallic:  0.0,
		})
		p.rope = p.add(scenemodel.Material{
			Name:      "bridge_rope",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0xB6, 0x94, 0x5E)),
			Roughness: 0.92,
			Metallic:  0.0,
		})
		p.stone = p.add(scenemodel.Material{
			Name:      "bridge_canyon_stone",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x66, 0x67, 0x60)),
			Roughness: 0.90,
			Metallic:  0.0,
		})
		p.foliage = p.add(scenemodel.Material{
			Name:      "bridge_jungle_vine",
			BaseColor: mrpbVec4Color(mrpbHexLinear(0x36, 0x5F, 0x2B)),
			Roughness: 0.78,
			Metallic:  0.0,
		})
	}
	return p
}

// ---------------------------------------------------------------------------
// Catenary Curve Math
// ---------------------------------------------------------------------------

// mrpbCatenary models a hanging curve anchored at x = +/-halfSpan with y = anchorY
// and maximum droop sagDrop at x = 0.
type mrpbCatenary struct {
	halfSpan float64
	anchorY  float64
	sagDrop  float64
	k        float64
	denom    float64
}

func mrpbNewCatenary(span, anchorY, sagDrop, k float64) mrpbCatenary {
	if k < 0.2 {
		k = 0.2
	}
	return mrpbCatenary{
		halfSpan: span * 0.5,
		anchorY:  anchorY,
		sagDrop:  sagDrop,
		k:        k,
		denom:    math.Cosh(k) - 1.0,
	}
}

func (c mrpbCatenary) y(x float64) float64 {
	if c.halfSpan <= 1e-9 || c.sagDrop == 0 {
		return c.anchorY
	}
	u := x / c.halfSpan
	if u < -1 {
		u = -1
	} else if u > 1 {
		u = 1
	}
	// f(u) = (cosh(k) - cosh(k*u)) / (cosh(k) - 1) is 0 at u=+/-1 and 1 at u=0.
	f := (math.Cosh(c.k) - math.Cosh(c.k*u)) / c.denom
	return c.anchorY - c.sagDrop*f
}

func (c mrpbCatenary) slope(x float64) float64 {
	if c.halfSpan <= 1e-9 || c.sagDrop == 0 {
		return 0
	}
	u := x / c.halfSpan
	if u < -1 {
		u = -1
	} else if u > 1 {
		u = 1
	}
	// dy/dx = sagDrop * k * sinh(k*u) / (denom * halfSpan)
	return c.sagDrop * c.k * math.Sinh(c.k*u) / (c.denom * c.halfSpan)
}

func (c mrpbCatenary) samplePoints(z float64, steps int) []mrpbVec3 {
	if steps < 2 {
		steps = 2
	}
	pts := make([]mrpbVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := -c.halfSpan + t*(2*c.halfSpan)
		pts[i] = mrpbVec3{x, c.y(x), z}
	}
	return pts
}

// ---------------------------------------------------------------------------
// Top-level Build & GLB Export
// ---------------------------------------------------------------------------

func mrpbBuild(opts mrpbOptions) (*scenemodel.Built, mrpbReport, error) {
	cfg, err := mrpbNormalizeOptions(opts)
	if err != nil {
		return nil, mrpbReport{}, err
	}

	rng := mrpbNewRNG(cfg.Seed)
	pal := mrpbNewPalette(cfg.Style)

	var plankCount int
	switch cfg.Style {
	case "himalayan":
		plankCount = mrpbBuildHimalayan(cfg, rng, pal)
	case "dungeon":
		plankCount = mrpbBuildDungeon(cfg, rng, pal)
	default:
		plankCount = mrpbBuildJungle(cfg, rng, pal)
	}

	// Ground cleanly so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, sm := range pal.order {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range pal.order {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(pal.order))
	matNames := make([]string, 0, len(pal.order))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range pal.order {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mrpbReport{}, fmt.Errorf("gen mesh ropebridge: style %q produced no geometry", cfg.Style)
	}

	nodeName := "ropebridge_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrpbReport{}, fmt.Errorf("gen mesh ropebridge: build scene graph: %w", err)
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

	rep := mrpbReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Sag:       cfg.Sag,
		Damaged:   cfg.Damaged,
		Seed:      cfg.Seed,
		Planks:    plankCount,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrpbCleanVec3(bMin),
		BoundsMax: mrpbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrpbWriteGLB(outPath string, opts mrpbOptions) (mrpbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrpbReport{}, errors.New("gen mesh ropebridge: output path is required")
	}

	built, rep, err := mrpbBuild(opts)
	if err != nil {
		return mrpbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrpbReport{}, fmt.Errorf("gen mesh ropebridge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrpbReport{}, fmt.Errorf("gen mesh ropebridge: mkdir: %w", err)
	}
	if err := mrpbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrpbReport{}, fmt.Errorf("gen mesh ropebridge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Jungle Canyon Wooden-Plank Rope Suspension Bridge
// ---------------------------------------------------------------------------

func mrpbBuildJungle(cfg mrpbOptions, rng *mrpbRNG, pal *mrpbPalette) int {
	span := cfg.Width
	halfSpan := span * 0.5
	deckW := cfg.Depth
	halfDeck := deckW * 0.5
	towerH := cfg.Height

	// Compute realistic catenary droop scaled by span & tower height.
	maxDeckSag := math.Min(span*0.20, towerH*0.72)
	deckSag := cfg.Sag * maxDeckSag
	deckY := deckSag + 0.35 // keeps cliff-lip anchor footings cleanly grounded at Y=0
	towerTopY := deckY + towerH

	deckCat := mrpbNewCatenary(span, deckY, deckSag, 1.5)
	// Upper main cables droop from near tower top down to ~1.05m above mid-span deck.
	midHandrailClearance := math.Min(1.10, towerH*0.48)
	cableAnchorY := towerTopY - 0.18
	cableMidY := (deckY - deckSag) + midHandrailClearance
	cableDrop := math.Max(0.15, cableAnchorY-cableMidY)
	mainCableCat := mrpbNewCatenary(span, cableAnchorY, cableDrop, 1.8)

	// Mid handrail rope runs roughly 0.55m above the deck catenary.
	railCat := mrpbNewCatenary(span, deckY+math.Min(0.85, towerH*0.36), deckSag+0.12*cfg.Sag, 1.6)

	postZ := halfDeck + 0.22
	postR := math.Min(0.18, math.Max(0.10, deckW*0.08))
	cableR := 0.042

	// 1. Twin rough-hewn log anchor towers at both ends.
	for _, sideX := range []float64{-1, 1} {
		xTower := sideX * halfSpan
		// Approach timber threshold sill beam.
		mrpbAddBox(pal.woodLog,
			mrpbVec3{xTower + sideX*0.18, deckY - 0.10, 0},
			mrpbVec3{0.42, 0.20, deckW + 0.55},
		)

		for _, sideZ := range []float64{-1, 1} {
			zPost := sideZ * postZ
			leanX := sideX * 0.08
			pBot := mrpbVec3{xTower, 0, zPost}
			pTop := mrpbVec3{xTower + leanX, towerTopY, zPost * 0.96}
			mrpbAddCylinder(pal.woodLog, pBot, pTop, postR*1.12, postR*0.86, 8, true)

			// Mossy canyon boulder cluster anchoring the log base.
			mrpbAddRock(pal.stone, mrpbVec3{xTower + sideX*0.18, 0.22, zPost + sideZ*0.18}, 0.34, 0.24, 0.32, rng)
			mrpbAddRock(pal.stone, mrpbVec3{xTower - sideX*0.12, 0.16, zPost + sideZ*0.28}, 0.24, 0.18, 0.25, rng)

			// Rope lashing wraps near tower top and deck height.
			mrpbAddTorus(pal.rope, mrpbVec3{xTower + leanX*0.88, cableAnchorY, zPost * 0.97}, mrpbVec3{0, 1, 0}, postR*1.05, 0.036, 10, 6)
			mrpbAddTorus(pal.rope, mrpbVec3{xTower + leanX*0.88, cableAnchorY - 0.07, zPost * 0.97}, mrpbVec3{0, 1, 0}, postR*1.05, 0.034, 10, 6)
			mrpbAddTorus(pal.rope, mrpbVec3{xTower + leanX*0.25, deckY, zPost * 0.99}, mrpbVec3{0, 1, 0}, postR*1.12, 0.035, 10, 6)

			// Angled back-stay anchor guy rope down to driven wooden ground stake.
			stakeX := xTower + sideX*math.Min(1.8, span*0.16)
			stakeZ := zPost * 1.06
			stakeTop := mrpbVec3{stakeX, 0.42, stakeZ}
			stakeBot := mrpbVec3{stakeX + sideX*0.12, 0.0, stakeZ}
			mrpbAddCylinder(pal.woodLog, stakeBot, stakeTop, 0.08, 0.065, 7, true)
			mrpbAddTorus(pal.rope, mrpbVec3{stakeX + sideX*0.04, 0.28, stakeZ}, mrpbVec3{0, 1, 0}, 0.09, 0.026, 8, 5)
			mrpbAddCylinder(pal.rope,
				mrpbVec3{xTower + leanX*0.88, cableAnchorY, zPost * 0.97},
				mrpbVec3{stakeX + sideX*0.04, 0.28, stakeZ},
				cableR*0.82, cableR*0.82, 6, false,
			)

			// Diagonal knee brace from base to mid-post.
			mrpbAddCylinder(pal.woodLog,
				mrpbVec3{xTower + sideX*0.72, 0.05, zPost},
				mrpbVec3{xTower + leanX*0.55, deckY + towerH*0.48, zPost * 0.98},
				postR*0.58, postR*0.52, 7, true,
			)

			// Spiraling jungle vine wrapping up the anchor post.
			vinePts := make([]mrpbVec3, 14)
			for k := 0; k < 14; k++ {
				t := float64(k) / 13.0
				ang := t*math.Pi*3.2 + sideX*0.9 + sideZ*0.5
				r := postR*(1.12-0.22*t) + 0.025
				vx := xTower + leanX*t + math.Cos(ang)*r
				vy := 0.15 + t*(towerTopY-0.45)
				vz := zPost*(1.0-0.04*t) + math.Sin(ang)*r
				vinePts[k] = mrpbVec3{vx, vy, vz}
			}
			mrpbAddTubePath(pal.foliage, vinePts, 0.022, 5, 0, 0)
		}

		// Overhead lintel crossbeam tying the twin posts together.
		beamY := towerTopY - 0.26
		beamX := xTower + sideX*0.07
		mrpbAddCylinder(pal.woodLog,
			mrpbVec3{beamX, beamY, -(postZ + 0.35)},
			mrpbVec3{beamX, beamY, postZ + 0.35},
			postR*0.82, postR*0.82, 8, true,
		)
		// Diagonal top corner braces under the lintel.
		for _, sideZ := range []float64{-1, 1} {
			mrpbAddCylinder(pal.woodLog,
				mrpbVec3{beamX, beamY - 0.62, sideZ * postZ * 0.97},
				mrpbVec3{beamX, beamY, sideZ * (postZ - 0.58)},
				postR*0.46, postR*0.46, 6, true,
			)
		}
	}

	// 2. Main upper suspension cables, mid handrail ropes, and under-deck bearer ropes.
	curveSteps := int(math.Max(18, math.Min(48, span*2.5)))
	for _, sideZ := range []float64{-1, 1} {
		zMain := sideZ * (postZ * 0.97)
		mainPts := mainCableCat.samplePoints(zMain, curveSteps)
		mrpbAddTubePath(pal.rope, mainPts, cableR, 7, 0.006, 18.0)

		zRail := sideZ * (halfDeck + 0.14)
		railPts := railCat.samplePoints(zRail, curveSteps)
		mrpbAddTubePath(pal.rope, railPts, cableR*0.62, 6, 0.004, 16.0)

		// Twin under-deck bearer cables directly beneath the planks.
		zBear := sideZ * (halfDeck * 0.72)
		bearPts := deckCat.samplePoints(zBear, curveSteps)
		for i := range bearPts {
			bearPts[i].y -= 0.065
		}
		mrpbAddTubePath(pal.rope, bearPts, cableR*0.78, 6, 0.005, 16.0)
	}

	// 3. Vertical suspender lanyards & diagonal side rope netting.
	suspCount := int(math.Max(6, math.Round(span/0.85)))
	for i := 1; i < suspCount; i++ {
		t := float64(i) / float64(suspCount)
		x := -halfSpan + t*span
		yDeck := deckCat.y(x)
		yMain := mainCableCat.y(x)
		yRail := railCat.y(x)

		for _, sideZ := range []float64{-1, 1} {
			zTop := sideZ * (postZ * 0.97)
			zBot := sideZ * (halfDeck + 0.06)
			zMid := sideZ * (halfDeck + 0.14)

			snapped := cfg.Damaged && i > 2 && i < suspCount-2 && rng.Float64() < 0.14
			if snapped {
				// Dangling snapped rope stub from upper cable.
				stubLen := 0.25 + rng.Float64()*0.35
				mrpbAddCylinder(pal.rope,
					mrpbVec3{x, yMain, zTop},
					mrpbVec3{x + (rng.Float64()-0.5)*0.12, yMain - stubLen, zTop + (rng.Float64()-0.5)*0.08},
					0.018, 0.014, 5, true,
				)
				continue
			}

			mrpbAddCylinder(pal.rope,
				mrpbVec3{x, yMain, zTop},
				mrpbVec3{x, yRail, zMid},
				0.020, 0.020, 5, false,
			)
			mrpbAddCylinder(pal.rope,
				mrpbVec3{x, yRail, zMid},
				mrpbVec3{x, yDeck - 0.04, zBot},
				0.020, 0.020, 5, false,
			)
			// Knot collar at upper cable and handrail intersections.
			mrpbAddTorus(pal.rope, mrpbVec3{x, yMain, zTop}, mrpbVec3{1, 0, 0}, cableR*1.15, 0.020, 7, 5)
			mrpbAddTorus(pal.rope, mrpbVec3{x, yRail, zMid}, mrpbVec3{1, 0, 0}, cableR*0.85, 0.018, 7, 5)
		}
	}

	// 4. Weathered uneven wooden deck slats along the catenary.
	plankPitch := 0.34
	numPlanks := int(math.Max(6, math.Floor((span-0.36)/plankPitch)))
	placed := 0
	for i := 0; i < numPlanks; i++ {
		t := (float64(i) + 0.5) / float64(numPlanks)
		x := -halfSpan + 0.18 + t*(span-0.36)
		y := deckCat.y(x)
		slope := deckCat.slope(x)

		isEndSafe := i < 2 || i >= numPlanks-2
		if cfg.Damaged && !isEndSafe {
			r := rng.Float64()
			if r < 0.16 {
				// Missing plank gap.
				continue
			}
			if r < 0.28 {
				// Splintered broken half-plank sticking out from one side.
				side := 1.0
				if rng.Float64() < 0.5 {
					side = -1.0
				}
				stubW := deckW * (0.30 + rng.Float64()*0.22)
				stubZ := side * (halfDeck - stubW*0.5 + 0.04)
				ax, ay, az := mrpbPlankFrame(slope, (rng.Float64()-0.5)*0.16, side*(0.06+rng.Float64()*0.12))
				mrpbAddOrientedBox(pal.woodPlank,
					mrpbVec3{x, y - 0.02, stubZ},
					ax, ay, az,
					0.11, 0.026, stubW*0.5,
				)
				placed++
				continue
			}
		}

		pLenX := 0.22 + (rng.Float64()-0.5)*0.04
		pThick := 0.052 + (rng.Float64()-0.5)*0.012
		pWidthZ := deckW + 0.16 + (rng.Float64()-0.5)*0.12
		yawJitter := (rng.Float64() - 0.5) * 0.07
		rollJitter := (rng.Float64() - 0.5) * 0.05
		if cfg.Damaged && !isEndSafe && rng.Float64() < 0.15 {
			rollJitter += (rng.Float64() - 0.5) * 0.24
			yawJitter += (rng.Float64() - 0.5) * 0.14
		}

		ax, ay, az := mrpbPlankFrame(slope, yawJitter, rollJitter)
		zShift := (rng.Float64() - 0.5) * 0.05
		mrpbAddOrientedBox(pal.woodPlank,
			mrpbVec3{x, y, zShift},
			ax, ay, az,
			pLenX*0.5, pThick*0.5, pWidthZ*0.5,
		)

		// Small rope lashing loops binding every 3rd plank to the bearer cables.
		if i%3 == 0 {
			for _, sideZ := range []float64{-1, 1} {
				mrpbAddTorus(pal.rope,
					mrpbVec3{x, y - 0.02, sideZ * (halfDeck * 0.72)},
					mrpbVec3{0, 0, 1},
					0.065, 0.015, 7, 4,
				)
			}
		}
		placed++
	}

	return placed
}

// ---------------------------------------------------------------------------
// Style 2: Himalayan Prayer-Flag Chasm Bridge
// ---------------------------------------------------------------------------

func mrpbBuildHimalayan(cfg mrpbOptions, rng *mrpbRNG, pal *mrpbPalette) int {
	span := cfg.Width
	halfSpan := span * 0.5
	deckW := cfg.Depth
	halfDeck := deckW * 0.5
	pierH := cfg.Height

	maxDeckSag := math.Min(span*0.18, pierH*0.68)
	deckSag := cfg.Sag * maxDeckSag
	deckY := deckSag + 0.40
	pierTopY := deckY + pierH

	deckCat := mrpbNewCatenary(span, deckY, deckSag, 1.45)
	cableAnchorY := pierTopY - 0.22
	cableMidY := (deckY - deckSag) + math.Min(1.15, pierH*0.48)
	cableDrop := math.Max(0.18, cableAnchorY-cableMidY)
	mainCableCat := mrpbNewCatenary(span, cableAnchorY, cableDrop, 1.75)

	railCat := mrpbNewCatenary(span, deckY+math.Min(0.88, pierH*0.36), deckSag+0.10*cfg.Sag, 1.55)
	festoonCat := mrpbNewCatenary(span, pierTopY-0.08, math.Max(0.35, cableDrop*0.52), 1.6)

	pierZ := halfDeck + 0.42
	cableR := 0.028

	// 1. Stone cairn anchor piers at both ends.
	for _, sideX := range []float64{-1, 1} {
		xPier := sideX * halfSpan
		// Stone approach threshold slab.
		mrpbAddBox(pal.stone,
			mrpbVec3{xPier + sideX*0.32, deckY * 0.5, 0},
			mrpbVec3{0.85, deckY, deckW + 0.75},
		)

		for _, sideZ := range []float64{-1, 1} {
			zPier := sideZ * pierZ
			// Stepped dry-stone chorten cairn pier (3 tiers tapering upward).
			t1H := deckY + pierH*0.30
			t2H := pierH * 0.42
			t3H := pierH * 0.28
			mrpbAddBox(pal.stone, mrpbVec3{xPier, t1H * 0.5, zPier}, mrpbVec3{0.92, t1H, 0.88})
			mrpbAddBox(pal.stone, mrpbVec3{xPier, t1H + t2H*0.5, zPier}, mrpbVec3{0.72, t2H, 0.70})
			mrpbAddBox(pal.stone, mrpbVec3{xPier, t1H + t2H + t3H*0.5, zPier}, mrpbVec3{0.56, t3H, 0.56})
			// Capstone slab & stacked mani stones on top.
			mrpbAddBox(pal.stone, mrpbVec3{xPier, pierTopY + 0.05, zPier}, mrpbVec3{0.64, 0.10, 0.64})
			mrpbAddRock(pal.stone, mrpbVec3{xPier, pierTopY + 0.18, zPier}, 0.20, 0.11, 0.19, rng)
			mrpbAddRock(pal.stone, mrpbVec3{xPier, pierTopY + 0.30, zPier}, 0.12, 0.08, 0.12, rng)

			// Steel cable saddle clamp bolted to cairn upper face.
			mrpbAddBox(pal.iron, mrpbVec3{xPier, cableAnchorY, zPier - sideZ*0.24}, mrpbVec3{0.22, 0.14, 0.22})

			// Back-stay steel anchor cable into heavy rock deadman behind pier.
			deadX := xPier + sideX*math.Min(2.1, span*0.18)
			mrpbAddRock(pal.stone, mrpbVec3{deadX, 0.26, zPier}, 0.44, 0.28, 0.40, rng)
			mrpbAddCylinder(pal.iron,
				mrpbVec3{xPier, cableAnchorY, zPier - sideZ*0.24},
				mrpbVec3{deadX, 0.24, zPier},
				cableR*0.92, cableR*0.92, 6, false,
			)
		}

		// Wooden prayer-arch lintel spanning the twin stone cairns.
		mrpbAddBox(pal.woodPlank,
			mrpbVec3{xPier, pierTopY - 0.10, 0},
			mrpbVec3{0.24, 0.18, (pierZ + 0.32) * 2},
		)
	}

	// 2. Four-cable mountain steel suspension system + overhead prayer-flag cord.
	curveSteps := int(math.Max(20, math.Min(48, span*2.5)))
	for _, sideZ := range []float64{-1, 1} {
		zMain := sideZ * (pierZ - 0.24)
		mainPts := mainCableCat.samplePoints(zMain, curveSteps)
		mrpbAddTubePath(pal.iron, mainPts, cableR, 6, 0, 0)

		zRail := sideZ * (halfDeck + 0.16)
		railPts := railCat.samplePoints(zRail, curveSteps)
		mrpbAddTubePath(pal.iron, railPts, cableR*0.65, 6, 0, 0)

		// Lower deck-bearing steel cables.
		zBear := sideZ * (halfDeck * 0.78)
		bearPts := deckCat.samplePoints(zBear, curveSteps)
		for i := range bearPts {
			bearPts[i].y -= 0.055
		}
		mrpbAddTubePath(pal.iron, bearPts, cableR*0.85, 6, 0, 0)
	}

	// Overhead center prayer-flag cord arching between the two cairn lintels.
	festoonPts := festoonCat.samplePoints(0, curveSteps)
	mrpbAddTubePath(pal.rope, festoonPts, 0.014, 5, 0, 0)

	// 3. Vertical steel wire suspenders + wind-bracing ties.
	suspCount := int(math.Max(8, math.Round(span/0.90)))
	for i := 1; i < suspCount; i++ {
		t := float64(i) / float64(suspCount)
		x := -halfSpan + t*span
		yDeck := deckCat.y(x)
		yMain := mainCableCat.y(x)
		yRail := railCat.y(x)

		for _, sideZ := range []float64{-1, 1} {
			zMain := sideZ * (pierZ - 0.24)
			zRail := sideZ * (halfDeck + 0.16)
			zDeck := sideZ * (halfDeck + 0.05)

			if cfg.Damaged && i > 2 && i < suspCount-2 && rng.Float64() < 0.10 {
				mrpbAddCylinder(pal.iron,
					mrpbVec3{x, yMain, zMain},
					mrpbVec3{x, yMain - 0.35, zMain},
					0.012, 0.010, 5, true,
				)
				continue
			}

			mrpbAddCylinder(pal.iron, mrpbVec3{x, yMain, zMain}, mrpbVec3{x, yRail, zRail}, 0.012, 0.012, 5, false)
			mrpbAddCylinder(pal.iron, mrpbVec3{x, yRail, zRail}, mrpbVec3{x, yDeck - 0.04, zDeck}, 0.012, 0.012, 5, false)
		}
	}

	// 4. Colorful fluttering triangular prayer-flag pennants along both upper cables and overhead cord.
	flagPitch := 0.36
	numFlags := int(math.Max(8, math.Floor((span-0.6)/flagPitch)))
	windDir := mrpbNormalizeVec(mrpbVec3{0.18, 0.04, 1.0})
	for i := 0; i < numFlags; i++ {
		t0 := (float64(i) + 0.15) / float64(numFlags)
		t1 := (float64(i) + 0.88) / float64(numFlags)
		x0 := -halfSpan + 0.30 + t0*(span-0.60)
		x1 := -halfSpan + 0.30 + t1*(span-0.60)

		colorIdx := i % 5
		flagMesh := pal.prayerFlags[colorIdx]
		drop := 0.28 + (rng.Float64()-0.5)*0.06

		for _, sideZ := range []float64{-1, 1} {
			zMain := sideZ * (pierZ - 0.24)
			p0 := mrpbVec3{x0, mainCableCat.y(x0) - cableR, zMain}
			p1 := mrpbVec3{x1, mainCableCat.y(x1) - cableR, zMain}
			mrpbAddPennant(flagMesh, p0, p1, drop, 0.008, windDir, rng)
		}

		// Overhead festoon pennants (slightly larger, offset color sequence).
		ovMesh := pal.prayerFlags[(i+2)%5]
		op0 := mrpbVec3{x0, festoonCat.y(x0) - 0.012, 0}
		op1 := mrpbVec3{x1, festoonCat.y(x1) - 0.012, 0}
		mrpbAddPennant(ovMesh, op0, op1, drop*1.12, 0.008, windDir, rng)
	}

	// 5. Weathered pine deck slats along the catenary.
	plankPitch := 0.30
	numPlanks := int(math.Max(8, math.Floor((span-0.44)/plankPitch)))
	placed := 0
	for i := 0; i < numPlanks; i++ {
		t := (float64(i) + 0.5) / float64(numPlanks)
		x := -halfSpan + 0.22 + t*(span-0.44)
		y := deckCat.y(x)
		slope := deckCat.slope(x)

		isEndSafe := i < 2 || i >= numPlanks-2
		if cfg.Damaged && !isEndSafe {
			r := rng.Float64()
			if r < 0.14 {
				continue
			}
			if r < 0.24 {
				side := 1.0
				if rng.Float64() < 0.5 {
					side = -1.0
				}
				stubW := deckW * (0.34 + rng.Float64()*0.18)
				ax, ay, az := mrpbPlankFrame(slope, (rng.Float64()-0.5)*0.12, side*0.09)
				mrpbAddOrientedBox(pal.woodPlank,
					mrpbVec3{x, y - 0.015, side * (halfDeck - stubW*0.5)},
					ax, ay, az,
					0.10, 0.022, stubW*0.5,
				)
				placed++
				continue
			}
		}

		pLenX := 0.21 + (rng.Float64()-0.5)*0.025
		pThick := 0.044 + (rng.Float64()-0.5)*0.008
		pWidthZ := deckW + 0.08 + (rng.Float64()-0.5)*0.05
		yawJitter := (rng.Float64() - 0.5) * 0.04
		rollJitter := (rng.Float64() - 0.5) * 0.03
		if cfg.Damaged && !isEndSafe && rng.Float64() < 0.12 {
			rollJitter += (rng.Float64() - 0.5) * 0.18
		}
		ax, ay, az := mrpbPlankFrame(slope, yawJitter, rollJitter)
		mrpbAddOrientedBox(pal.woodPlank,
			mrpbVec3{x, y, 0},
			ax, ay, az,
			pLenX*0.5, pThick*0.5, pWidthZ*0.5,
		)
		placed++
	}

	return placed
}

// ---------------------------------------------------------------------------
// Style 3: Dungeon Iron-Chain Catwalk Bridge with Glowing Braziers
// ---------------------------------------------------------------------------

func mrpbBuildDungeon(cfg mrpbOptions, rng *mrpbRNG, pal *mrpbPalette) int {
	span := cfg.Width
	halfSpan := span * 0.5
	deckW := cfg.Depth
	halfDeck := deckW * 0.5
	pylonH := cfg.Height

	maxDeckSag := math.Min(span*0.16, pylonH*0.62)
	deckSag := cfg.Sag * maxDeckSag
	deckY := deckSag + 0.45
	pylonTopY := deckY + pylonH

	deckCat := mrpbNewCatenary(span, deckY, deckSag, 1.45)
	chainAnchorY := pylonTopY - 0.36
	chainMidY := (deckY - deckSag) + math.Min(1.05, pylonH*0.45)
	chainDrop := math.Max(0.18, chainAnchorY-chainMidY)
	mainChainCat := mrpbNewCatenary(span, chainAnchorY, chainDrop, 1.75)
	railChainCat := mrpbNewCatenary(span, deckY+math.Min(0.84, pylonH*0.34), deckSag+0.08*cfg.Sag, 1.55)

	pylonZ := halfDeck + 0.48

	// 1. Heavy gothic stone anchor pylons & 4 glowing forged-iron corner braziers.
	for _, sideX := range []float64{-1, 1} {
		xPylon := sideX * halfSpan
		// Stone entry causeway threshold slab.
		mrpbAddBox(pal.stone,
			mrpbVec3{xPylon + sideX*0.36, deckY * 0.5, 0},
			mrpbVec3{0.96, deckY, deckW + 0.85},
		)
		// Forged iron threshold grate lip.
		mrpbAddBox(pal.iron,
			mrpbVec3{xPylon - sideX*0.08, deckY - 0.03, 0},
			mrpbVec3{0.18, 0.08, deckW + 0.20},
		)

		for _, sideZ := range []float64{-1, 1} {
			zPylon := sideZ * pylonZ
			// Stepped ashlar plinth, monolithic shaft, corbeled cap.
			plinthH := deckY + 0.32
			shaftH := math.Max(0.4, pylonH-0.68)
			capH := 0.36
			mrpbAddBox(pal.stone, mrpbVec3{xPylon, plinthH * 0.5, zPylon}, mrpbVec3{1.04, plinthH, 1.00})
			mrpbAddBox(pal.stone, mrpbVec3{xPylon, plinthH + shaftH*0.5, zPylon}, mrpbVec3{0.78, shaftH, 0.78})
			mrpbAddBox(pal.stone, mrpbVec3{xPylon, plinthH + shaftH + capH*0.5, zPylon}, mrpbVec3{0.96, capH, 0.96})

			// Forged iron reinforcement bands wrapping the stone pylon.
			mrpbAddBox(pal.iron, mrpbVec3{xPylon, deckY + 0.25, zPylon}, mrpbVec3{0.84, 0.09, 0.84})
			mrpbAddBox(pal.iron, mrpbVec3{xPylon, chainAnchorY, zPylon}, mrpbVec3{0.84, 0.11, 0.84})

			// Heavy iron hawse-ring shackle anchoring the main suspension chain.
			mrpbAddTorus(pal.iron,
				mrpbVec3{xPylon - sideX*0.44, chainAnchorY, zPylon - sideZ*0.16},
				mrpbVec3{0, 0, 1},
				0.13, 0.036, 10, 6,
			)

			// Back-stay anchor chain running down to iron floor ring behind the pylon.
			backX := xPylon + sideX*math.Min(1.75, span*0.16)
			mrpbAddBox(pal.stone, mrpbVec3{backX, 0.16, zPylon}, mrpbVec3{0.54, 0.32, 0.54})
			mrpbAddTorus(pal.iron, mrpbVec3{backX, 0.34, zPylon}, mrpbVec3{0, 0, 1}, 0.10, 0.03, 8, 5)
			backPts := []mrpbVec3{
				{xPylon + sideX*0.42, chainAnchorY, zPylon},
				{backX, 0.34, zPylon},
			}
			mrpbAddChainPath(pal.iron, backPts, 0.22, 0.11, 0.024)

			// Glowing corner iron brazier mounted atop the stone pylon.
			brazierBaseY := pylonTopY
			mrpbAddCylinder(pal.iron,
				mrpbVec3{xPylon, brazierBaseY, zPylon},
				mrpbVec3{xPylon, brazierBaseY + 0.20, zPylon},
				0.20, 0.12, 8, true,
			)
			// Flared iron fire bowl.
			mrpbAddCylinder(pal.iron,
				mrpbVec3{xPylon, brazierBaseY + 0.18, zPylon},
				mrpbVec3{xPylon, brazierBaseY + 0.44, zPylon},
				0.14, 0.34, 8, true,
			)
			mrpbAddTorus(pal.iron,
				mrpbVec3{xPylon, brazierBaseY + 0.44, zPylon},
				mrpbVec3{0, 1, 0},
				0.34, 0.032, 10, 5,
			)
			// Glowing ember bed + faceted stylized flames.
			mrpbAddFlameCluster(pal.emissive, mrpbVec3{xPylon, brazierBaseY + 0.42, zPylon}, 0.27, 0.36, rng)
		}
	}

	// 2. Interlocking iron-link main suspension chains, handrail chains, and under-deck stringer chains.
	chainSamples := int(math.Max(18, math.Min(44, span*2.2)))
	for _, sideZ := range []float64{-1, 1} {
		zMain := sideZ * (pylonZ - 0.16)
		mainPts := mainChainCat.samplePoints(zMain, chainSamples)
		mrpbAddChainPath(pal.iron, mainPts, 0.24, 0.12, 0.026)

		zRail := sideZ * (halfDeck + 0.18)
		railPts := railChainCat.samplePoints(zRail, chainSamples)
		mrpbAddChainPath(pal.iron, railPts, 0.20, 0.095, 0.020)

		// Under-deck wrought-iron girder rails supporting the charred planks.
		zBear := sideZ * (halfDeck * 0.78)
		bearPts := deckCat.samplePoints(zBear, chainSamples)
		for i := range bearPts {
			bearPts[i].y -= 0.075
		}
		mrpbAddTubePath(pal.iron, bearPts, 0.042, 6, 0, 0)
	}

	// 3. Vertical iron suspender chains & iron deck stanchions.
	suspCount := int(math.Max(6, math.Round(span/1.05)))
	for i := 1; i < suspCount; i++ {
		t := float64(i) / float64(suspCount)
		x := -halfSpan + t*span
		yDeck := deckCat.y(x)
		yMain := mainChainCat.y(x)
		yRail := railChainCat.y(x)

		for _, sideZ := range []float64{-1, 1} {
			zMain := sideZ * (pylonZ - 0.16)
			zRail := sideZ * (halfDeck + 0.18)
			zDeck := sideZ * (halfDeck + 0.08)

			if cfg.Damaged && i > 1 && i < suspCount-1 && rng.Float64() < 0.15 {
				// Snapped short vertical chain stub.
				mrpbAddChainPath(pal.iron, []mrpbVec3{
					{x, yMain, zMain},
					{x, yMain - 0.36, zMain},
				}, 0.16, 0.08, 0.018)
				continue
			}

			mrpbAddChainPath(pal.iron, []mrpbVec3{
				{x, yMain, zMain},
				{x, yRail, zRail},
				{x, yDeck - 0.05, zDeck},
			}, 0.17, 0.082, 0.018)
		}
	}

	// 4. Charred iron-banded heavy oak deck planks along the catenary.
	plankPitch := 0.38
	numPlanks := int(math.Max(6, math.Floor((span-0.44)/plankPitch)))
	placed := 0
	for i := 0; i < numPlanks; i++ {
		t := (float64(i) + 0.5) / float64(numPlanks)
		x := -halfSpan + 0.22 + t*(span-0.44)
		y := deckCat.y(x)
		slope := deckCat.slope(x)

		isEndSafe := i < 2 || i >= numPlanks-2
		if cfg.Damaged && !isEndSafe {
			r := rng.Float64()
			if r < 0.15 {
				continue
			}
			if r < 0.26 {
				side := 1.0
				if rng.Float64() < 0.5 {
					side = -1.0
				}
				stubW := deckW * (0.32 + rng.Float64()*0.20)
				ax, ay, az := mrpbPlankFrame(slope, (rng.Float64()-0.5)*0.12, side*0.10)
				mrpbAddOrientedBox(pal.woodPlank,
					mrpbVec3{x, y - 0.02, side * (halfDeck - stubW*0.5)},
					ax, ay, az,
					0.13, 0.032, stubW*0.5,
				)
				placed++
				continue
			}
		}

		pLenX := 0.28 + (rng.Float64()-0.5)*0.02
		pThick := 0.068
		pWidthZ := deckW + 0.10
		yawJitter := (rng.Float64() - 0.5) * 0.03
		rollJitter := (rng.Float64() - 0.5) * 0.025
		if cfg.Damaged && !isEndSafe && rng.Float64() < 0.14 {
			rollJitter += (rng.Float64() - 0.5) * 0.20
		}
		ax, ay, az := mrpbPlankFrame(slope, yawJitter, rollJitter)

		center := mrpbVec3{x, y, 0}
		mrpbAddOrientedBox(pal.woodPlank, center, ax, ay, az, pLenX*0.5, pThick*0.5, pWidthZ*0.5)

		// Forged iron edge bands clamping both ends of each plank.
		for _, sideZ := range []float64{-1, 1} {
			bandCenter := mrpbAdd(center, mrpbScale(az, sideZ*(pWidthZ*0.5-0.11)))
			mrpbAddOrientedBox(pal.iron, bandCenter, ax, ay, az, pLenX*0.5+0.008, pThick*0.5+0.008, 0.055)
		}
		placed++
	}

	return placed
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

// mrpbPlankFrame builds a right-handed orthonormal frame (ax, ay, az) aligned with
// the catenary slope dy/dx, plus optional yaw and roll jitter in radians.
func mrpbPlankFrame(slope, yaw, roll float64) (mrpbVec3, mrpbVec3, mrpbVec3) {
	// Tangent along X-Y plane.
	ax := mrpbNormalizeVec(mrpbVec3{1, slope, 0})
	az := mrpbVec3{0, 0, 1}
	ay := mrpbNormalizeVec(mrpbCross(az, ax))

	if math.Abs(yaw) > 1e-6 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		axNew := mrpbAdd(mrpbScale(ax, cy), mrpbScale(az, sy))
		azNew := mrpbAdd(mrpbScale(ax, -sy), mrpbScale(az, cy))
		ax, az = mrpbNormalizeVec(axNew), mrpbNormalizeVec(azNew)
	}
	if math.Abs(roll) > 1e-6 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		ayNew := mrpbAdd(mrpbScale(ay, cr), mrpbScale(az, sr))
		azNew := mrpbAdd(mrpbScale(ay, -sr), mrpbScale(az, cr))
		ay, az = mrpbNormalizeVec(ayNew), mrpbNormalizeVec(azNew)
	}
	return ax, ay, az
}

func mrpbAddBox(sm *mrpbSubmesh, center, size mrpbVec3) {
	mrpbAddOrientedBox(sm, center,
		mrpbVec3{1, 0, 0},
		mrpbVec3{0, 1, 0},
		mrpbVec3{0, 0, 1},
		size.x*0.5, size.y*0.5, size.z*0.5,
	)
}

func mrpbAddOrientedBox(sm *mrpbSubmesh, center, ax, ay, az mrpbVec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) mrpbVec3 {
		return mrpbVec3{
			x: center.x + ax.x*(sx*hx) + ay.x*(sy*hy) + az.x*(sz*hz),
			y: center.y + ax.y*(sx*hx) + ay.y*(sy*hy) + az.y*(sz*hz),
			z: center.z + ax.z*(sx*hx) + ay.z*(sy*hy) + az.z*(sz*hz),
		}
	}
	// 6 outward-facing quads (CCW when viewed from outside).
	mrpbAddQuadUV(sm, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), hx*2, hz*2)     // +Y
	mrpbAddQuadUV(sm, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), hx*2, hz*2) // -Y
	mrpbAddQuadUV(sm, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), hz*2, hy*2)     // +X
	mrpbAddQuadUV(sm, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), hz*2, hy*2) // -X
	mrpbAddQuadUV(sm, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), hx*2, hy*2)     // +Z
	mrpbAddQuadUV(sm, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), hx*2, hy*2) // -Z
}

func mrpbAddCylinder(sm *mrpbSubmesh, p0, p1 mrpbVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	dir := mrpbSub(p1, p0)
	length := mrpbLen(dir)
	if length < 1e-6 {
		return
	}
	t := mrpbScale(dir, 1.0/length)
	u, v := mrpbOrthonormalBasis(t)

	ring0 := make([]mrpbVec3, segs)
	ring1 := make([]mrpbVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mrpbAdd(mrpbScale(u, ca), mrpbScale(v, sa))
		ring0[i] = mrpbAdd(p0, mrpbScale(radial, r0))
		ring1[i] = mrpbAdd(p1, mrpbScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mrpbAddQuadWithUVs(sm,
			ring0[i], ring0[j], ring1[j], ring1[i],
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
	}

	if capEnds {
		// Bottom cap (facing -t).
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mrpbAddTri(sm, p0, ring0[j], ring0[i])
		}
		// Top cap (facing +t).
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mrpbAddTri(sm, p1, ring1[i], ring1[j])
		}
	}
}

// mrpbAddTubePath sweeps a circular cross-section along pts with parallel transport
// frames and optional helical twist relief for braided rope silhouettes.
func mrpbAddTubePath(sm *mrpbSubmesh, pts []mrpbVec3, radius float64, segs int, twistAmp, twistFreq float64) {
	if len(pts) < 2 || segs < 3 {
		return
	}

	tangents := make([]mrpbVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = mrpbNormalizeVec(mrpbSub(pts[1], pts[0]))
		case i == len(pts)-1:
			tangents[i] = mrpbNormalizeVec(mrpbSub(pts[i], pts[i-1]))
		default:
			tangents[i] = mrpbNormalizeVec(mrpbSub(pts[i+1], pts[i-1]))
		}
	}

	u, v := mrpbOrthonormalBasis(tangents[0])
	rings := make([][]mrpbVec3, len(pts))
	arcLen := make([]float64, len(pts))

	for i, p := range pts {
		if i > 0 {
			arcLen[i] = arcLen[i-1] + mrpbLen(mrpbSub(p, pts[i-1]))
			// Parallel transport u onto plane orthogonal to tangents[i].
			dot := mrpbDot(u, tangents[i])
			uProj := mrpbSub(u, mrpbScale(tangents[i], dot))
			if mrpbLen(uProj) < 1e-6 {
				u, v = mrpbOrthonormalBasis(tangents[i])
			} else {
				u = mrpbNormalizeVec(uProj)
				v = mrpbNormalizeVec(mrpbCross(tangents[i], u))
			}
		}

		ring := make([]mrpbVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			r := radius
			if twistAmp > 0 {
				r += twistAmp * math.Sin(3*ang+arcLen[i]*twistFreq)
			}
			radial := mrpbAdd(mrpbScale(u, math.Cos(ang)), mrpbScale(v, math.Sin(ang)))
			ring[s] = mrpbAdd(p, mrpbScale(radial, r))
		}
		rings[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		v0 := float32(arcLen[i])
		v1 := float32(arcLen[i+1])
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			mrpbAddQuadWithUVs(sm,
				rings[i][s], rings[i][ns], rings[i+1][ns], rings[i+1][s],
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
		}
	}
}

func mrpbAddTorus(sm *mrpbSubmesh, center, axis mrpbVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 {
		majorSegs = 4
	}
	if minorSegs < 3 {
		minorSegs = 3
	}
	nAxis := mrpbNormalizeVec(axis)
	u, v := mrpbOrthonormalBasis(nAxis)

	rings := make([][]mrpbVec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majorSegs)
		radial := mrpbAdd(mrpbScale(u, math.Cos(theta)), mrpbScale(v, math.Sin(theta)))
		ringCenter := mrpbAdd(center, mrpbScale(radial, majorR))

		ring := make([]mrpbVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			off := mrpbAdd(mrpbScale(radial, math.Cos(phi)*minorR), mrpbScale(nAxis, math.Sin(phi)*minorR))
			ring[j] = mrpbAdd(ringCenter, off)
		}
		rings[i] = ring
	}

	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			mrpbAddQuadWithUVs(sm,
				rings[i][j], rings[ni][j], rings[ni][nj], rings[i][nj],
				math3d.Vec2{X: float32(i) / float32(majorSegs), Y: float32(j) / float32(minorSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majorSegs), Y: float32(j) / float32(minorSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majorSegs), Y: float32(j+1) / float32(minorSegs)},
				math3d.Vec2{X: float32(i) / float32(majorSegs), Y: float32(j+1) / float32(minorSegs)},
			)
		}
	}
}

// mrpbAddChainLink builds one elongated oval forged-iron link centered at center,
// stretched along tangent, lying in the (tangent, side) plane.
func mrpbAddChainLink(sm *mrpbSubmesh, center, tangent, side mrpbVec3, linkLen, linkW, wireR float64) {
	t := mrpbNormalizeVec(tangent)
	s := mrpbNormalizeVec(mrpbSub(side, mrpbScale(t, mrpbDot(side, t))))
	b := mrpbNormalizeVec(mrpbCross(t, s))

	rx := math.Max(wireR*1.5, linkLen*0.5-wireR)
	ry := math.Max(wireR*1.2, linkW*0.5-wireR)

	const loopSegs = 8
	const tubeSegs = 5
	loopPts := make([]mrpbVec3, loopSegs)
	for i := 0; i < loopSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(loopSegs)
		loopPts[i] = mrpbAdd(center, mrpbAdd(mrpbScale(t, math.Cos(ang)*rx), mrpbScale(s, math.Sin(ang)*ry)))
	}

	rings := make([][]mrpbVec3, loopSegs)
	for i := 0; i < loopSegs; i++ {
		prev := loopPts[(i+loopSegs-1)%loopSegs]
		next := loopPts[(i+1)%loopSegs]
		lt := mrpbNormalizeVec(mrpbSub(next, prev))
		out := mrpbNormalizeVec(mrpbCross(b, lt))
		ring := make([]mrpbVec3, tubeSegs)
		for j := 0; j < tubeSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(tubeSegs)
			off := mrpbAdd(mrpbScale(out, math.Cos(phi)*wireR), mrpbScale(b, math.Sin(phi)*wireR))
			ring[j] = mrpbAdd(loopPts[i], off)
		}
		rings[i] = ring
	}

	for i := 0; i < loopSegs; i++ {
		ni := (i + 1) % loopSegs
		for j := 0; j < tubeSegs; j++ {
			nj := (j + 1) % tubeSegs
			mrpbAddQuadWithUVs(sm,
				rings[i][j], rings[ni][j], rings[ni][nj], rings[i][nj],
				math3d.Vec2{X: float32(i) / float32(loopSegs), Y: float32(j) / float32(tubeSegs)},
				math3d.Vec2{X: float32(i+1) / float32(loopSegs), Y: float32(j) / float32(tubeSegs)},
				math3d.Vec2{X: float32(i+1) / float32(loopSegs), Y: float32(j+1) / float32(tubeSegs)},
				math3d.Vec2{X: float32(i) / float32(loopSegs), Y: float32(j+1) / float32(tubeSegs)},
			)
		}
	}
}

// mrpbAddChainPath walks along pts placing alternating 90-degree interlocking iron links.
func mrpbAddChainPath(sm *mrpbSubmesh, pts []mrpbVec3, linkLen, linkW, wireR float64) {
	if len(pts) < 2 {
		return
	}
	step := math.Max(0.06, linkLen*0.66)
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + mrpbLen(mrpbSub(pts[i], pts[i-1]))
	}
	totalLen := cum[len(cum)-1]
	if totalLen < 1e-4 {
		return
	}

	count := int(math.Max(1, math.Floor(totalLen/step)))
	actualStep := totalLen / float64(count)
	segIdx := 0
	for k := 0; k < count; k++ {
		d := (float64(k) + 0.5) * actualStep
		for segIdx < len(pts)-2 && cum[segIdx+1] < d {
			segIdx++
		}
		segLen := cum[segIdx+1] - cum[segIdx]
		t := 0.0
		if segLen > 1e-9 {
			t = (d - cum[segIdx]) / segLen
		}
		pos := mrpbAdd(mrpbScale(pts[segIdx], 1-t), mrpbScale(pts[segIdx+1], t))
		tan := mrpbNormalizeVec(mrpbSub(pts[segIdx+1], pts[segIdx]))
		u, v := mrpbOrthonormalBasis(tan)
		side := u
		if k%2 == 1 {
			side = v
		}
		mrpbAddChainLink(sm, pos, tan, side, linkLen, linkW, wireR)
	}
}

// mrpbAddRock builds a faceted low-poly boulder or cairn stone with deterministic perturbation.
func mrpbAddRock(sm *mrpbSubmesh, center mrpbVec3, rx, ry, rz float64, rng *mrpbRNG) {
	const latSegs = 4
	const lonSegs = 6
	grid := make([][]mrpbVec3, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := math.Pi * float64(i) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]mrpbVec3, lonSegs)
		for j := 0; j < lonSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(lonSegs)
			jitter := 0.84 + rng.Float64()*0.30
			if i == 0 || i == latSegs {
				jitter = 0.92
			}
			row[j] = mrpbVec3{
				x: center.x + math.Cos(theta)*sp*rx*jitter,
				y: center.y + cp*ry*jitter,
				z: center.z + math.Sin(theta)*sp*rz*jitter,
			}
		}
		grid[i] = row
	}

	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			nj := (j + 1) % lonSegs
			p00 := grid[i][j]
			p01 := grid[i][nj]
			p10 := grid[i+1][j]
			p11 := grid[i+1][nj]
			switch i {
			case 0:
				mrpbAddTri(sm, p00, p11, p10)
			case latSegs - 1:
				mrpbAddTri(sm, p00, p01, p10)
			default:
				mrpbAddQuadUV(sm, p00, p01, p11, p10, 1, 1)
			}
		}
	}
}

// mrpbAddPennant builds a thin 3D fluttering triangular prayer-flag pennant hanging from p0..p1.
func mrpbAddPennant(sm *mrpbSubmesh, p0, p1 mrpbVec3, drop, thickness float64, windDir mrpbVec3, rng *mrpbRNG) {
	midTop := mrpbScale(mrpbAdd(p0, p1), 0.5)
	flutter := 0.08 + rng.Float64()*0.10
	tip := mrpbAdd(midTop, mrpbVec3{
		x: windDir.x * flutter,
		y: -drop + windDir.y*flutter,
		z: windDir.z * flutter,
	})

	// Offset front and back faces slightly along face normal so the pennant has clean double-sided normals.
	nx, ny, nz := mrpbTriNormal(p0.x, p0.y, p0.z, tip.x, tip.y, tip.z, p1.x, p1.y, p1.z)
	off := mrpbScale(mrpbVec3{nx, ny, nz}, thickness*0.5)

	f0, f1, ft := mrpbAdd(p0, off), mrpbAdd(p1, off), mrpbAdd(tip, off)
	b0, b1, bt := mrpbSub(p0, off), mrpbSub(p1, off), mrpbSub(tip, off)

	// Front and back triangular faces + thin perimeter edges.
	mrpbAddTri(sm, f0, ft, f1)
	mrpbAddTri(sm, b0, b1, bt)
	mrpbAddQuadUV(sm, f0, f1, b1, b0, 1, 0.1)
	mrpbAddQuadUV(sm, f1, ft, bt, b1, 1, 0.1)
	mrpbAddQuadUV(sm, ft, f0, b0, bt, 1, 0.1)
}

// mrpbAddFlameCluster creates a glowing coal mound and stylized faceted flame tongues.
func mrpbAddFlameCluster(sm *mrpbSubmesh, center mrpbVec3, radius, height float64, rng *mrpbRNG) {
	// Glowing ember mound.
	mrpbAddRock(sm, center, radius, radius*0.42, radius, rng)

	// Central main flame spire + 3 surrounding smaller tongues.
	spires := []struct {
		ox, oz, r, h float64
	}{
		{0, 0, radius * 0.42, height},
		{radius * 0.34, radius * 0.12, radius * 0.25, height * 0.72},
		{-radius * 0.30, radius * 0.22, radius * 0.24, height * 0.66},
		{-radius * 0.08, -radius * 0.34, radius * 0.26, height * 0.68},
	}
	for _, sp := range spires {
		base := mrpbVec3{center.x + sp.ox, center.y + 0.02, center.z + sp.oz}
		tip := mrpbVec3{
			center.x + sp.ox*0.5 + (rng.Float64()-0.5)*0.05,
			center.y + sp.h,
			center.z + sp.oz*0.5 + (rng.Float64()-0.5)*0.05,
		}
		mrpbAddCylinder(sm, base, tip, sp.r, 0.015, 5, true)
	}
}

func mrpbAddQuadUV(sm *mrpbSubmesh, a, b, c, d mrpbVec3, uScale, vScale float64) {
	mrpbAddQuadWithUVs(sm, a, b, c, d,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
}

func mrpbAddQuadWithUVs(sm *mrpbSubmesh, a, b, c, d mrpbVec3, uva, uvb, uvc, uvd math3d.Vec2) {
	nx, ny, nz := mrpbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs, uva, uvb, uvc, uvd)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mrpbAddTri(sm *mrpbSubmesh, a, b, c mrpbVec3) {
	nx, ny, nz := mrpbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and IO Helpers
// ---------------------------------------------------------------------------

func mrpbAdd(a, b mrpbVec3) mrpbVec3           { return mrpbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mrpbSub(a, b mrpbVec3) mrpbVec3           { return mrpbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mrpbScale(a mrpbVec3, s float64) mrpbVec3 { return mrpbVec3{a.x * s, a.y * s, a.z * s} }
func mrpbDot(a, b mrpbVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mrpbLen(a mrpbVec3) float64               { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mrpbCross(a, b mrpbVec3) mrpbVec3 {
	return mrpbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrpbNormalizeVec(v mrpbVec3) mrpbVec3 {
	nx, ny, nz := mrpbNormalize3(v.x, v.y, v.z)
	return mrpbVec3{nx, ny, nz}
}

func mrpbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrpbOrthonormalBasis(n mrpbVec3) (mrpbVec3, mrpbVec3) {
	ref := mrpbVec3{0, 1, 0}
	if math.Abs(mrpbDot(n, ref)) > 0.92 {
		ref = mrpbVec3{1, 0, 0}
	}
	u := mrpbNormalizeVec(mrpbCross(ref, n))
	v := mrpbNormalizeVec(mrpbCross(n, u))
	return u, v
}

func mrpbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mrpbNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mrpbHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mrpbSRGBToLinear(float64(r) / 255.0),
		mrpbSRGBToLinear(float64(g) / 255.0),
		mrpbSRGBToLinear(float64(b) / 255.0),
	}
}

func mrpbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrpbVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mrpbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrpbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mrpbRNG is a deterministic xorshift64* PRNG.
type mrpbRNG struct {
	state uint64
}

func mrpbNewRNG(seed int64) *mrpbRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mrpbRNG{state: s}
}

func (r *mrpbRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mrpbRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mrpbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshropebridge-*.tmp")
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
