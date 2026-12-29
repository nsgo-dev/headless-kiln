package meshcoa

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

var MeshcoaltowerCommand = &clikit.Command{
	Name:    "meshcoaltower",
	Summary: "Generate procedural railroad concrete coaling tower, timber trestle coal stage, and mine coal tipple GLBs",
	Define:  mcltCoalDefine,
}

const (
	mcltCoalDefaultStyle = "concrete"
	mcltCoalDefaultSeed  = int64(1)
	mcltCoalMinDim       = 2.0
	mcltCoalMaxDim       = 80.0
	mcltCoalCylSegs      = 16
)

type mcltCoalOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Chutes bool
	Ladder bool
	Coal   bool
	Seed   int64
}

type mcltCoalReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Chutes    bool       `json:"chutes"`
	Ladder    bool       `json:"ladder"`
	Coal      bool       `json:"coal"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcltCoalResult struct {
	clikit.Result
	mcltCoalReport
}

func mcltCoalDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		chutes  bool
		ladder  bool
		coal    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcltCoalDefaultStyle, "coaling tower `style`: concrete, timber, or tipple")
	fs.Float64Var(&width, "width", 0, "overall target `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall target `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall target `height` along Y in meters (0 uses style default)")
	fs.BoolVar(&chutes, "chutes", true, "include counterweighted coal-delivery chutes or discharge hoppers")
	fs.BoolVar(&ladder, "ladder", true, "include caged steel access ladder, catwalk, or timber stairs")
	fs.BoolVar(&coal, "coal", true, "include heaped coal bunker fill and spilled ground coal piles")
	fs.Int64Var(&seed, "seed", mcltCoalDefaultSeed, "deterministic PRNG `seed` for coal heap and structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh coaltower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh coaltower needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcltCoalValidStyle(style) {
			return clikit.Usagef("-style must be concrete, timber, or tipple, got %q", style)
		}

		if err := mcltCoalValidateDim("-width", width); err != nil {
			return err
		}
		if err := mcltCoalValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mcltCoalValidateDim("-height", height); err != nil {
			return err
		}

		opts := mcltCoalOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Chutes: chutes,
			Ladder: ladder,
			Coal:   coal,
			Seed:   seed,
		}

		rep, err := mcltCoalWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcltCoalResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshcoaltower"},
			mcltCoalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, chutes=%t, ladder=%t, coal=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Chutes, rep.Ladder, rep.Coal, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcltCoalValidStyle(style string) bool {
	switch style {
	case "concrete", "timber", "tipple":
		return true
	default:
		return false
	}
}

func mcltCoalValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mcltCoalMinDim || v > mcltCoalMaxDim) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, mcltCoalMinDim, mcltCoalMaxDim, v)
	}
	return nil
}

func mcltCoalDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "timber":
		return 9.5, 8.0, 13.5
	case "tipple":
		return 13.5, 9.5, 16.5
	default: // concrete
		return 10.0, 9.0, 18.0
	}
}

// ============================================================================
// Material Submesh Group
// ============================================================================

type mcltCoalMaterials struct {
	concrete   *mcltCoalSubmesh
	steel      *mcltCoalSubmesh
	timber     *mcltCoalSubmesh
	corrugated *mcltCoalSubmesh
	coal       *mcltCoalSubmesh
	hazard     *mcltCoalSubmesh
}

func mcltCoalNewMaterials() *mcltCoalMaterials {
	return &mcltCoalMaterials{
		concrete:   &mcltCoalSubmesh{},
		steel:      &mcltCoalSubmesh{},
		timber:     &mcltCoalSubmesh{},
		corrugated: &mcltCoalSubmesh{},
		coal:       &mcltCoalSubmesh{},
		hazard:     &mcltCoalSubmesh{},
	}
}

func (ms *mcltCoalMaterials) all() []*mcltCoalSubmesh {
	return []*mcltCoalSubmesh{ms.concrete, ms.steel, ms.timber, ms.corrugated, ms.coal, ms.hazard}
}

// ============================================================================
// Scene Builder & GLB Writer
// ============================================================================

func mcltCoalBuild(opts mcltCoalOptions) (*scenemodel.Built, mcltCoalReport, error) {
	if !mcltCoalValidStyle(opts.Style) {
		return nil, mcltCoalReport{}, fmt.Errorf("gen mesh coaltower: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mcltCoalDefaultDims(opts.Style)
	rng := mcltCoalNewRNG(opts.Seed)
	mats := mcltCoalNewMaterials()

	switch opts.Style {
	case "concrete":
		mcltCoalBuildConcrete(mats, opts, defW, defD, defH, rng)
	case "timber":
		mcltCoalBuildTimber(mats, opts, defW, defD, defH, rng)
	case "tipple":
		mcltCoalBuildTipple(mats, opts, defW, defD, defH, rng)
	}

	// Ground to y = 0 and optionally scale to match explicit -width / -depth / -height overrides.
	bMin, bMax := mcltCoalComputeBounds(mats.all())
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && curW > 1e-6 {
		sx = opts.Width / curW
	}
	if opts.Height > 0 && curH > 1e-6 {
		sy = opts.Height / curH
	}
	if opts.Depth > 0 && curD > 1e-6 {
		sz = opts.Depth / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	for _, sm := range mats.all() {
		for i, v := range sm.positions {
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
		}
		if sx != 1.0 || sy != 1.0 || sz != 1.0 {
			for i, n := range sm.normals {
				nx, ny, nz := mcltCoalNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	type matDef struct {
		sub *mcltCoalSubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: mats.concrete,
			mat: scenemodel.Material{
				Name:      "coaltower_concrete",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.50, Z: 0.47, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "coaltower_steel",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.22, W: 1.0},
				Metallic:  0.82,
				Roughness: 0.42,
			},
		},
		{
			sub: mats.timber,
			mat: scenemodel.Material{
				Name:      "coaltower_timber",
				BaseColor: math3d.Vec4{X: 0.29, Y: 0.20, Z: 0.13, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.85,
			},
		},
		{
			sub: mats.corrugated,
			mat: scenemodel.Material{
				Name:      "coaltower_corrugated",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.48, W: 1.0},
				Metallic:  0.68,
				Roughness: 0.50,
			},
		},
		{
			sub: mats.coal,
			mat: scenemodel.Material{
				Name:      "coaltower_coal",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.07, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.78,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name:      "coaltower_hazard",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.67, Z: 0.10, W: 1.0},
				Metallic:  0.14,
				Roughness: 0.40,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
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
				Indices:   authorwinding.FaceOutward(d.sub.positions, d.sub.normals, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("coaltower")
	if err := root.AddChild(node); err != nil {
		return nil, mcltCoalReport{}, fmt.Errorf("gen mesh coaltower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"coaltower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "coaltower",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	fMin, fMax := mcltCoalComputeBounds(mats.all())
	fMin = mcltCoalCleanVec3(fMin)
	fMax = mcltCoalCleanVec3(fMax)

	rep := mcltCoalReport{
		Style:     opts.Style,
		Width:     math.Round((fMax[0]-fMin[0])*1000) / 1000,
		Depth:     math.Round((fMax[2]-fMin[2])*1000) / 1000,
		Height:    math.Round((fMax[1]-fMin[1])*1000) / 1000,
		Chutes:    opts.Chutes,
		Ladder:    opts.Ladder,
		Coal:      opts.Coal,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: fMin,
		BoundsMax: fMax,
	}
	return built, rep, nil
}

func mcltCoalWriteGLB(outPath string, opts mcltCoalOptions) (mcltCoalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcltCoalReport{}, errors.New("gen mesh coaltower: output path is required")
	}

	built, rep, err := mcltCoalBuild(opts)
	if err != nil {
		return mcltCoalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcltCoalReport{}, fmt.Errorf("gen mesh coaltower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcltCoalReport{}, fmt.Errorf("gen mesh coaltower: mkdir: %w", err)
	}
	if err := mcltCoalWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcltCoalReport{}, fmt.Errorf("gen mesh coaltower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Concrete Monolithic Straddle-Track Railroad Coaling Tower
// ============================================================================

// mcltCoalBuildConcrete builds an iconic mid-century reinforced-concrete
// straddle-track railroad coaling tower with massive portal legs spanning a
// locomotive track clearance bay, elevated cylindrical/octagonal coal bunker,
// corrugated machinery penthouse, bucket-elevator hoist shaft, twin hinged
// counterweighted steel coal-delivery chutes, overhead sand pipe, caged steel
// ladder, and trackside receiving coal pit.
func mcltCoalBuildConcrete(m *mcltCoalMaterials, opts mcltCoalOptions, w, d, h float64, rng *mcltCoalRNG) {
	portalClearH := h * 0.36 // ~6.5m locomotive clearance bay along Z
	deckY := portalClearH + 0.85
	bunkerBaseY := deckY + 1.4
	bunkerH := h * 0.34
	bunkerTopY := bunkerBaseY + bunkerH
	penthouseH := h - bunkerTopY - 0.55

	pierSpanX := w * 0.33 // X offset of portal legs (clear span ~5.2m between inner faces)
	pierSpanZ := d * 0.30 // Z offset of portal legs
	pierW := 1.15
	pierD := 1.25

	// 1. Massive portal leg footings, tapered concrete piers, and clearance hazard stripes.
	for _, sx := range []float64{-1, 1} {
		px := sx * pierSpanX
		// Continuous longitudinal concrete footing strip per side
		m.concrete.addBox(px, 0.28, 0, pierW+0.75, 0.56, pierSpanZ*2+pierD+1.1)
		m.concrete.addBox(px, 0.68, 0, pierW+0.35, 0.26, pierSpanZ*2+pierD+0.6)

		for _, sz := range []float64{-1, 1} {
			pz := sz * pierSpanZ
			// Main heavy rectangular concrete pier
			m.concrete.addBox(px, 0.80+portalClearH*0.5, pz, pierW, portalClearH, pierD)
			// Pier capital corbel widening under the portal beam
			m.concrete.addBox(px, portalClearH-0.18, pz, pierW+0.38, 0.52, pierD+0.34)
			// Vertical concrete formwork ribs on outer faces
			m.concrete.addBox(px+sx*(pierW*0.5+0.06), 0.80+portalClearH*0.48, pz, 0.12, portalClearH*0.88, 0.24)
			// Hazard-yellow locomotive clearance warning bands on inner pier faces
			innerX := px - sx*(pierW*0.5+0.025)
			m.hazard.addBox(innerX, 1.85, pz, 0.05, 0.26, pierD*0.82)
			m.hazard.addBox(innerX, 2.35, pz, 0.05, 0.26, pierD*0.82)
		}

		// Longitudinal concrete tie beam connecting front & rear piers on each side
		m.concrete.addBox(px, portalClearH+0.42, 0, pierW+0.20, 0.90, pierSpanZ*2+pierD+0.4)
		// Mid-height lateral concrete strut between front & rear piers
		m.concrete.addBox(px, portalClearH*0.52, 0, pierW*0.62, 0.52, pierSpanZ*2-pierD*0.6)
	}

	// 2. Heavy portal cross-beams spanning the locomotive track bay (front & rear) + haunched knees.
	for _, sz := range []float64{-1, 1} {
		pz := sz * pierSpanZ
		m.concrete.addBox(0, portalClearH+0.42, pz, pierSpanX*2+pierW+0.5, 0.96, pierD+0.15)
		// Diagonal haunch brackets at the four upper corners of the track bay
		for _, sx := range []float64{-1, 1} {
			p0 := mcltCoalVec3{sx * (pierSpanX - pierW*0.5), portalClearH - 1.35, pz}
			p1 := mcltCoalVec3{sx * (pierSpanX - pierW*0.5 - 1.25), portalClearH + 0.05, pz}
			mcltCoalAddBeam(m.concrete, p0, p1, 0.48, pierD*0.76)
		}
		// Overhead clearance warning stripe centered over the track bay
		m.hazard.addBox(0, portalClearH+0.02, pz+sz*(pierD*0.5+0.09), pierSpanX*1.35, 0.22, 0.05)
	}

	// 3. Elevated main portal deck slab & conical hopper transition apron.
	deckW := pierSpanX*2 + pierW + 1.4
	deckD := pierSpanZ*2 + pierD + 1.4
	m.concrete.addBox(0, deckY, 0, deckW, 0.42, deckD)

	bunkerR := math.Min(w, d) * 0.36
	// Conical hopper belly protruding slightly beneath deck into the portal bay
	m.concrete.addCylinder(
		mcltCoalVec3{0, portalClearH - 0.55, 0},
		mcltCoalVec3{0, deckY - 0.15, 0},
		bunkerR*0.42, bunkerR*0.92, mcltCoalCylSegs, true, true,
	)
	// Upper hopper collar transitioning into the main cylindrical bunker
	m.concrete.addCylinder(
		mcltCoalVec3{0, deckY + 0.18, 0},
		mcltCoalVec3{0, bunkerBaseY + 0.15, 0},
		bunkerR*1.04, bunkerR, mcltCoalCylSegs, true, true,
	)

	// 4. Monolithic cylindrical/16-sided reinforced-concrete coal bunker with pilasters & ring ribs.
	m.concrete.addCylinder(
		mcltCoalVec3{0, bunkerBaseY, 0},
		mcltCoalVec3{0, bunkerTopY, 0},
		bunkerR, bunkerR, mcltCoalCylSegs, true, true,
	)
	// Horizontal reinforcing ring bands
	for i := 0; i < 4; i++ {
		ry := bunkerBaseY + bunkerH*float64(i+1)/5.0
		m.concrete.addCylinder(
			mcltCoalVec3{0, ry - 0.12, 0},
			mcltCoalVec3{0, ry + 0.12, 0},
			bunkerR+0.13, bunkerR+0.13, mcltCoalCylSegs, true, true,
		)
	}
	// 8 vertical concrete buttress pilasters around the bunker drum
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		ux := mcltCoalVec3{math.Cos(ang), 0, math.Sin(ang)}
		uz := mcltCoalVec3{-math.Sin(ang), 0, math.Cos(ang)}
		pos := mcltCoalVec3{math.Cos(ang) * (bunkerR + 0.08), bunkerBaseY + bunkerH*0.5, math.Sin(ang) * (bunkerR + 0.08)}
		m.concrete.addOrientedBox(pos, ux, mcltCoalVec3{0, 1, 0}, uz, 0.24, bunkerH*0.96, 0.32)
	}

	// Cantilevered upper service gallery cornice slab
	m.concrete.addCylinder(
		mcltCoalVec3{0, bunkerTopY - 0.10, 0},
		mcltCoalVec3{0, bunkerTopY + 0.26, 0},
		bunkerR+0.78, bunkerR+0.82, mcltCoalCylSegs, true, true,
	)
	// Upper gallery safety-yellow handrail ring
	mcltCoalAddCircularRailing(m.hazard, m.steel, 0, bunkerTopY+0.26, 0, bunkerR+0.70, 1.05, 16)

	// 5. Corrugated-iron machinery penthouse / headhouse atop the bunker.
	pentW := bunkerR * 1.25
	pentD := bunkerR * 1.15
	pentBaseY := bunkerTopY + 0.26
	mcltCoalAddCorrugatedBox(m.corrugated, m.steel, 0, pentBaseY+penthouseH*0.5, 0, pentW, penthouseH, pentD)
	// Pitched corrugated gable roof over penthouse
	mcltCoalAddGableRoof(m.corrugated, m.steel, 0, pentBaseY+penthouseH, 0, pentW+0.55, pentD+0.55, 0.85, 0.12)
	// Roof ridge ventilator monitor
	m.steel.addBox(0, pentBaseY+penthouseH+0.98, 0, pentW*0.42, 0.45, 0.65)
	m.corrugated.addBox(0, pentBaseY+penthouseH+1.26, 0, pentW*0.50, 0.10, 0.86)
	// Industrial louvered vents on penthouse walls
	for _, sx := range []float64{-1, 1} {
		m.steel.addBox(sx*(pentW*0.5+0.05), pentBaseY+penthouseH*0.55, 0, 0.08, penthouseH*0.36, pentD*0.44)
	}

	// 6. External vertical bucket-elevator / skip-hoist shaft on +X side & receiving coal pit.
	hoistX := pierSpanX + pierW*0.5 + 0.95
	hoistW := 1.25
	hoistD := 1.40
	hoistTopY := pentBaseY + penthouseH*0.72
	// Concrete receiving pit enclosure at ground level
	m.concrete.addBox(hoistX+0.55, 0.55, 0, 2.2, 1.10, 2.6)
	m.steel.addBox(hoistX+0.55, 1.12, 0, 2.0, 0.10, 2.4)
	// Vertical steel-clad skip-hoist casing ascending to penthouse
	m.corrugated.addBox(hoistX, hoistTopY*0.5+0.5, 0, hoistW, hoistTopY-0.8, hoistD)
	for _, sy := range []float64{0.25, 0.50, 0.75, 0.95} {
		by := 1.0 + (hoistTopY-1.0)*sy
		m.steel.addBox(hoistX, by, 0, hoistW+0.12, 0.12, hoistD+0.12)
	}
	// Angled enclosed head-chute connecting skip-hoist top into penthouse
	mcltCoalAddBeam(m.corrugated,
		mcltCoalVec3{hoistX, hoistTopY - 0.3, 0},
		mcltCoalVec3{pentW * 0.45, pentBaseY + penthouseH*0.62, 0},
		0.95, 1.05,
	)

	// 7. Overhead locomotive sand drying tank & pivoted sand delivery pipe on -X side.
	sandX := -(bunkerR + 0.65)
	sandY := bunkerBaseY + bunkerH*0.42
	m.steel.addCylinder(
		mcltCoalVec3{sandX, sandY - 1.1, 0.9},
		mcltCoalVec3{sandX, sandY + 1.1, 0.9},
		0.52, 0.52, 12, true, true,
	)
	// Steel support brackets anchoring sand tank to bunker
	m.steel.addBox(sandX+0.48, sandY-0.85, 0.9, 0.95, 0.14, 0.22)
	m.steel.addBox(sandX+0.48, sandY+0.85, 0.9, 0.95, 0.14, 0.22)
	// Overhead angled sand pipe reaching toward track centerline
	m.steel.addCylinder(
		mcltCoalVec3{sandX, sandY - 1.1, 0.9},
		mcltCoalVec3{-pierSpanX + 0.65, portalClearH - 0.35, 1.35},
		0.11, 0.09, 10, true, true,
	)
	// Flexible lower sand spout hose & valve nozzle
	m.steel.addCylinder(
		mcltCoalVec3{-pierSpanX + 0.65, portalClearH - 0.35, 1.35},
		mcltCoalVec3{-pierSpanX + 1.05, portalClearH - 2.15, 1.35},
		0.08, 0.07, 10, true, true,
	)

	// 8. Twin hinged counterweighted steel coal-delivery chutes (facing +Z and -Z track bay approaches).
	if opts.Chutes {
		for _, sz := range []float64{-1, 1} {
			mcltCoalAddCounterweightedChute(
				m.steel, m.hazard,
				0, portalClearH-0.45, sz*(pierSpanZ*0.58),
				sz, 1.45, 2.75, 0.58,
			)
		}
	}

	// 9. Caged steel access ladder ascending from ground to deck and upper service gallery.
	if opts.Ladder {
		ladX := -(pierSpanX + pierW*0.5 + 0.14)
		ladZ := -pierSpanZ * 0.45
		mcltCoalAddCagedLadder(m.steel, ladX, 0.55, ladZ, -1, 0, deckY+0.25)
		// Upper ladder flight from portal deck up to bunker top gallery
		mcltCoalAddCagedLadder(m.steel, -(bunkerR + 0.22), deckY+0.25, -0.85, -1, 0, bunkerTopY+0.26)
		// Deck perimeter safety railings on +X and -X catwalk ledges
		for _, sx := range []float64{-1, 1} {
			rx := sx * (deckW*0.5 - 0.12)
			mcltCoalAddLinearRailing(m.hazard, m.steel, mcltCoalVec3{rx, deckY + 0.21, -deckD * 0.46}, mcltCoalVec3{rx, deckY + 0.21, deckD * 0.46}, 1.05)
		}
	}

	// 10. Heaped black coal inside receiving pit and spilled ground coal piles.
	if opts.Coal {
		mcltCoalAddCoalHeap(m.coal, hoistX+0.55, 1.10, 0, 1.05, 0.62, 18, rng)
		mcltCoalAddCoalHeap(m.coal, hoistX+1.45, 0.0, 1.15, 1.25, 0.58, 22, rng)
		mcltCoalAddCoalHeap(m.coal, -pierSpanX*0.35, 0.0, pierSpanZ+0.95, 0.95, 0.36, 14, rng)
	}
}

// ============================================================================
// Style 2: Old West Heavy Timber-Trestle Wooden Coaling Stage
// ============================================================================

// mcltCoalBuildTimber builds a heavy X-braced timber-trestle wooden coaling
// stage with concrete pier footings, creosoted timber bents, elevated planked
// wooden coal bin, pitched corrugated/timber roof, angled steel-lined coal
// chute aprons with counterweight pulleys, operator catwalk, and spilled coal.
func mcltCoalBuildTimber(m *mcltCoalMaterials, opts mcltCoalOptions, w, d, h float64, rng *mcltCoalRNG) {
	trestleH := h * 0.44 // ~5.9m elevated trestle deck
	binH := h * 0.34     // ~4.6m wooden coal bin
	binTopY := trestleH + binH
	roofRise := h - binTopY - 0.45

	bayW := w * 0.72
	bayD := d * 0.72
	postSize := 0.34

	xCoords := []float64{-bayW * 0.5, -bayW * 0.17, bayW * 0.17, bayW * 0.5}
	zCoords := []float64{-bayD * 0.5, 0.0, bayD * 0.5}

	// 1. Stone/concrete pier footings & vertical heavy creosoted timber posts.
	for _, x := range xCoords {
		for _, z := range zCoords {
			m.concrete.addBox(x, 0.26, z, postSize+0.34, 0.52, postSize+0.34)
			m.timber.addBox(x, 0.52+(trestleH-0.52)*0.5, z, postSize, trestleH-0.52, postSize)
			// Iron base shoe bracket
			m.steel.addBox(x, 0.58, z, postSize+0.08, 0.18, postSize+0.08)
		}
	}

	// 2. Horizontal timber girts, heavy cap beams, and full X-bracing across trestle bents.
	midY := trestleH * 0.52
	for _, z := range zCoords {
		// Top cap beam along X
		m.timber.addBox(0, trestleH-0.20, z, bayW+0.95, 0.40, postSize+0.08)
		// Mid-level horizontal ledger along X
		m.timber.addBox(0, midY, z, bayW+0.30, 0.24, postSize*0.80)
		// Diagonal X-bracing between adjacent X columns in lower and upper tiers
		for i := 0; i < len(xCoords)-1; i++ {
			x0, x1 := xCoords[i], xCoords[i+1]
			mcltCoalAddXBrace(m.timber, m.steel,
				mcltCoalVec3{x0, 0.72, z}, mcltCoalVec3{x1, midY - 0.12, z},
				mcltCoalVec3{x1, 0.72, z}, mcltCoalVec3{x0, midY - 0.12, z}, 0.18, 0.14)
			mcltCoalAddXBrace(m.timber, m.steel,
				mcltCoalVec3{x0, midY + 0.12, z}, mcltCoalVec3{x1, trestleH - 0.42, z},
				mcltCoalVec3{x1, midY + 0.12, z}, mcltCoalVec3{x0, trestleH - 0.42, z}, 0.18, 0.14)
		}
	}
	for _, x := range xCoords {
		// Longitudinal stringers along Z
		m.timber.addBox(x, trestleH+0.12, 0, postSize+0.06, 0.34, bayD+1.15)
		m.timber.addBox(x, midY, 0, postSize*0.80, 0.22, bayD+0.20)
		// Diagonal X-bracing along Z bays
		for j := 0; j < len(zCoords)-1; j++ {
			z0, z1 := zCoords[j], zCoords[j+1]
			mcltCoalAddXBrace(m.timber, m.steel,
				mcltCoalVec3{x, 0.72, z0}, mcltCoalVec3{x, midY - 0.12, z1},
				mcltCoalVec3{x, 0.72, z1}, mcltCoalVec3{x, midY - 0.12, z0}, 0.16, 0.14)
			mcltCoalAddXBrace(m.timber, m.steel,
				mcltCoalVec3{x, midY + 0.12, z0}, mcltCoalVec3{x, trestleH - 0.42, z1},
				mcltCoalVec3{x, midY + 0.12, z1}, mcltCoalVec3{x, trestleH - 0.42, z0}, 0.16, 0.14)
		}
	}

	// 3. Elevated wooden coal bin with heavy plank siding, exterior buckstay ribs, and iron tie-rods.
	binW := bayW + 0.35
	binD := bayD + 0.20
	deckY := trestleH + 0.32
	m.timber.addBox(0, deckY, 0, binW+0.50, 0.22, binD+1.45)

	// Main wooden coal bin walls (built slightly recessed below roof so heaped coal peeks out)
	m.timber.addBox(0, deckY+binH*0.48, 0, binW, binH*0.92, binD)
	// Horizontal timber belt walers & steel tie-rod end plates around the bin
	for _, frac := range []float64{0.20, 0.50, 0.80} {
		wy := deckY + binH*frac
		m.timber.addBox(0, wy, 0, binW+0.26, 0.22, binD+0.26)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-0.35, 0, 0.35} {
				m.steel.addBox(sx*(binW*0.5+0.16), wy, sz*binD, 0.08, 0.28, 0.28)
			}
		}
		for _, sz := range []float64{-1, 1} {
			for _, sx := range []float64{-0.35, 0, 0.35} {
				m.steel.addBox(sx*binW, wy, sz*(binD*0.5+0.16), 0.28, 0.28, 0.08)
			}
		}
	}
	// Exterior vertical buckstay posts around the wooden bin
	for _, sx := range []float64{-0.45, -0.15, 0.15, 0.45} {
		for _, sz := range []float64{-1, 1} {
			m.timber.addBox(sx*binW, deckY+binH*0.48, sz*(binD*0.5+0.10), 0.22, binH*0.94, 0.20)
		}
	}

	// 4. Pitched corrugated-iron gable roof with exposed timber rafters and hoist beam.
	mcltCoalAddGableRoof(m.corrugated, m.timber, 0, binTopY, 0, binW+1.25, binD+1.35, roofRise, 0.14)
	// Projecting timber hoist ridge beam + iron pulley block on -X gable end
	hoistZ := 0.0
	m.timber.addBox(-binW*0.5-0.85, binTopY+roofRise-0.38, hoistZ, 1.9, 0.24, 0.24)
	m.steel.addCylinder(
		mcltCoalVec3{-binW*0.5 - 1.45, binTopY + roofRise - 0.68, hoistZ - 0.08},
		mcltCoalVec3{-binW*0.5 - 1.45, binTopY + roofRise - 0.68, hoistZ + 0.08},
		0.24, 0.24, 12, true, true,
	)
	// Hoist rope hanging down
	m.steel.addCylinder(
		mcltCoalVec3{-binW*0.5 - 1.45, binTopY + roofRise - 0.72, hoistZ},
		mcltCoalVec3{-binW*0.5 - 1.45, deckY + 1.2, hoistZ},
		0.035, 0.035, 8, true, true,
	)

	// 5. Twin angled steel-lined coal chute aprons & counterweight pulley gallows on +Z trackside.
	if opts.Chutes {
		for _, sx := range []float64{-binW * 0.26, binW * 0.26} {
			mcltCoalAddCounterweightedChute(
				m.steel, m.hazard,
				sx, deckY+0.55, binD*0.5,
				1.0, 1.30, 2.55, 0.52,
			)
			// Timber gallows frame posts flanking each chute
			for _, side := range []float64{-0.82, 0.82} {
				m.timber.addBox(sx+side, deckY+1.65, binD*0.5+0.68, 0.18, 3.1, 0.18)
			}
			m.timber.addBox(sx, deckY+3.15, binD*0.5+0.68, 1.90, 0.20, 0.20)
		}
	}

	// 6. Operator timber catwalk along +Z and -Z with guardrails and inclined timber stair/ladder.
	if opts.Ladder {
		catZ := binD*0.5 + 0.72
		mcltCoalAddLinearRailing(m.timber, m.steel,
			mcltCoalVec3{-binW * 0.50, deckY + 0.11, catZ},
			mcltCoalVec3{binW * 0.50, deckY + 0.11, catZ}, 1.05)
		// Inclined timber access ladder/stairs on +X end
		mcltCoalAddInclinedStairs(m.timber, m.steel,
			mcltCoalVec3{binW*0.5 + 2.35, 0.0, -binD * 0.30},
			mcltCoalVec3{binW*0.5 + 0.22, deckY + 0.10, -binD * 0.30},
			0.95, 14)
	}

	// 7. Spilled matte-black coal heap beneath chutes and scattered chunks.
	if opts.Coal {
		mcltCoalAddCoalHeap(m.coal, -binW*0.24, 0.0, binD*0.5+1.35, 1.35, 0.68, 24, rng)
		mcltCoalAddCoalHeap(m.coal, binW*0.28, 0.0, binD*0.5+1.25, 1.15, 0.52, 18, rng)
		// Coal peeking out along the open top eaves of the wooden bin
		mcltCoalAddCoalHeap(m.coal, 0, binTopY-0.35, 0, binW*0.42, 0.55, 20, rng)
	}
}

// ============================================================================
// Style 3: Industrial Coal-Mine Corrugated-Iron & Steel Truss Loading Tipple
// ============================================================================

// mcltCoalBuildTipple builds an industrial coal-mine loading tipple with steel
// truss support towers spanning railcar loading tracks, elevated corrugated-iron
// screening house with roof monitor, long inclined steel-truss conveyor bridge,
// twin inverted-pyramid discharge hoppers, catwalk, caged ladder, and coal heaps.
func mcltCoalBuildTipple(m *mcltCoalMaterials, opts mcltCoalOptions, w, d, h float64, rng *mcltCoalRNG) {
	clearH := h * 0.38 // ~6.25m clearance for hopper cars underneath
	houseH := h * 0.34 // ~5.6m screening house walls
	houseTopY := clearH + houseH
	roofRise := h - houseTopY - 0.85

	// Tipple main headhouse sits slightly offset toward +X so inclined conveyor rises from -X.
	headCX := w * 0.16
	headW := w * 0.52
	headD := d * 0.72

	colXs := []float64{headCX - headW*0.48, headCX, headCX + headW*0.48}
	colZs := []float64{-headD * 0.46, headD * 0.46}

	// 1. Concrete pier footings & structural steel truss bents supporting the screening house.
	for _, x := range colXs {
		for _, z := range colZs {
			m.concrete.addBox(x, 0.32, z, 0.92, 0.64, 0.92)
			m.steel.addBox(x, 0.64+(clearH-0.64)*0.5, z, 0.36, clearH-0.64, 0.36)
			// Hazard-yellow column bumper band near railcar height
			m.hazard.addBox(x, 1.80, z, 0.42, 0.32, 0.42)
		}
		// Transverse overhead steel girder along Z
		m.steel.addBox(x, clearH-0.25, 0, 0.42, 0.55, headD+0.60)
	}
	// Longitudinal steel box girders along X at deck level
	for _, z := range colZs {
		m.steel.addBox(headCX, clearH-0.25, z, headW+0.50, 0.55, 0.42)
		// Knee braces at each column top
		for _, x := range colXs {
			if x > headCX-headW*0.40 {
				mcltCoalAddBeam(m.steel, mcltCoalVec3{x, clearH - 1.55, z}, mcltCoalVec3{x - 1.15, clearH - 0.35, z}, 0.18, 0.18)
			}
			if x < headCX+headW*0.40 {
				mcltCoalAddBeam(m.steel, mcltCoalVec3{x, clearH - 1.55, z}, mcltCoalVec3{x + 1.15, clearH - 0.35, z}, 0.18, 0.18)
			}
		}
	}
	// Side X-bracing on the outer +X bent (keeps railcar bays clear along Z)
	outerX := colXs[len(colXs)-1]
	mcltCoalAddXBrace(m.steel, m.steel,
		mcltCoalVec3{outerX, 0.85, colZs[0]}, mcltCoalVec3{outerX, clearH - 0.55, colZs[1]},
		mcltCoalVec3{outerX, 0.85, colZs[1]}, mcltCoalVec3{outerX, clearH - 0.55, colZs[0]}, 0.14, 0.14)

	// 2. Main corrugated-iron tipple screening house with pitched roof & clerestory monitor.
	m.steel.addBox(headCX, clearH+0.12, 0, headW+1.10, 0.24, headD+1.10)
	mcltCoalAddCorrugatedBox(m.corrugated, m.steel, headCX, clearH+0.24+houseH*0.5, 0, headW, houseH, headD)
	mcltCoalAddGableRoof(m.corrugated, m.steel, headCX, houseTopY+0.24, 0, headW+0.70, headD+0.80, roofRise, 0.14)

	// Elevated roof clerestory monitor + dual industrial exhaust stacks
	monY := houseTopY + 0.24 + roofRise - 0.10
	m.corrugated.addBox(headCX, monY+0.48, 0, headW*0.64, 0.96, headD*0.28)
	m.steel.addBox(headCX, monY+1.00, 0, headW*0.70, 0.12, headD*0.36)
	for _, sx := range []float64{-headW * 0.22, headW * 0.22} {
		m.steel.addCylinder(
			mcltCoalVec3{headCX + sx, monY + 1.0, 0},
			mcltCoalVec3{headCX + sx, monY + 2.15, 0},
			0.24, 0.20, 12, true, true,
		)
	}

	// 3. Inclined steel-truss & corrugated-iron conveyor bridge rising from -X ground pit.
	convStart := mcltCoalVec3{headCX - headW*0.5 - w*0.42, 1.35, 0}
	convEnd := mcltCoalVec3{headCX - headW*0.42, clearH + houseH*0.66, 0}
	mcltCoalAddConveyorBridge(m.corrugated, m.steel, m.concrete, convStart, convEnd, 1.95, 2.05)
	// Ground-level concrete intake hopper at conveyor base
	m.concrete.addBox(convStart.x-0.55, 0.65, 0, 2.2, 1.30, 2.5)
	m.steel.addBox(convStart.x-0.55, 1.34, 0, 2.0, 0.10, 2.3)

	// 4. Twin tapered inverted-pyramid riveted-steel discharge hoppers over the two loading tracks.
	if opts.Chutes {
		bayCenters := []float64{
			0.5 * (colXs[0] + colXs[1]),
			0.5 * (colXs[1] + colXs[2]),
		}
		for _, hx := range bayCenters {
			mcltCoalAddDischargeHopper(m.steel, m.hazard, hx, clearH-0.10, 0, headW*0.38, headD*0.52, 2.45)
		}
	}

	// 5. Perimeter steel catwalk with hazard-yellow railings & caged vertical access ladder.
	if opts.Ladder {
		catY := clearH + 0.24
		mcltCoalAddLinearRailing(m.hazard, m.steel,
			mcltCoalVec3{headCX - headW*0.5 - 0.45, catY, headD*0.5 + 0.45},
			mcltCoalVec3{headCX + headW*0.5 + 0.45, catY, headD*0.5 + 0.45}, 1.05)
		mcltCoalAddLinearRailing(m.hazard, m.steel,
			mcltCoalVec3{headCX + headW*0.5 + 0.45, catY, -headD*0.5 - 0.45},
			mcltCoalVec3{headCX + headW*0.5 + 0.45, catY, headD*0.5 + 0.45}, 1.05)
		// Caged steel ladder on +X side climbing from ground to screening house deck
		mcltCoalAddCagedLadder(m.steel, headCX+headW*0.5+0.48, 0.35, headD*0.24, 1, 0, catY)
	}

	// 6. Coal heaps at conveyor intake and spilled coal under the twin discharge hoppers.
	if opts.Coal {
		mcltCoalAddCoalHeap(m.coal, convStart.x-0.65, 1.32, 0, 1.05, 0.65, 18, rng)
		mcltCoalAddCoalHeap(m.coal, convStart.x-1.35, 0.0, 1.15, 1.35, 0.62, 22, rng)
		mcltCoalAddCoalHeap(m.coal, 0.5*(colXs[0]+colXs[1]), 0.0, 0.35, 1.15, 0.44, 16, rng)
		mcltCoalAddCoalHeap(m.coal, 0.5*(colXs[1]+colXs[2]), 0.0, -0.40, 1.05, 0.40, 16, rng)
	}
}

// ============================================================================
// Architectural Sub-Assembly Helpers
// ============================================================================

// mcltCoalAddCounterweightedChute builds a hinged steel coal-delivery apron chute
// facing dirZ (+1 or -1) with side cheek plates, pivot trunnions, overhead pulley
// sheaves, tension cables, and hanging cylindrical counterweights.
func mcltCoalAddCounterweightedChute(steel, hazard *mcltCoalSubmesh, cx, hingeY, hingeZ, dirZ, width, length, sideH float64) {
	// Angled chute trough floor tilted downward at ~34 degrees
	tilt := 0.59
	fwd := mcltCoalVec3{0, -math.Sin(tilt), dirZ * math.Cos(tilt)}
	up := mcltCoalVec3{0, math.Cos(tilt), dirZ * math.Sin(tilt)}
	right := mcltCoalVec3{1, 0, 0}

	mid := mcltCoalAdd(mcltCoalVec3{cx, hingeY, hingeZ}, mcltCoalScale(fwd, length*0.5))
	tip := mcltCoalAdd(mcltCoalVec3{cx, hingeY, hingeZ}, mcltCoalScale(fwd, length))

	// Chute floor plate
	steel.addOrientedBox(mid, right, up, fwd, width, 0.09, length)
	// Left & right riveted cheek walls
	for _, sx := range []float64{-1, 1} {
		wallPos := mcltCoalAdd(mid, mcltCoalAdd(mcltCoalScale(right, sx*(width*0.5-0.04)), mcltCoalScale(up, sideH*0.5)))
		steel.addOrientedBox(wallPos, right, up, fwd, 0.08, sideH, length)
	}
	// Hazard-yellow warning lip at chute discharge mouth
	lipPos := mcltCoalAdd(tip, mcltCoalScale(up, sideH*0.18))
	hazard.addOrientedBox(lipPos, right, up, fwd, width+0.06, 0.14, 0.16)

	// Pivot trunnion shaft & gate housing at hinge
	steel.addCylinder(
		mcltCoalVec3{cx - width*0.62, hingeY, hingeZ},
		mcltCoalVec3{cx + width*0.62, hingeY, hingeZ},
		0.09, 0.09, 10, true, true,
	)
	steel.addBox(cx, hingeY+0.42, hingeZ-dirZ*0.12, width+0.24, 0.85, 0.34)

	// Twin overhead pulley sheaves, steel cables, and hanging counterweights
	sheaveY := hingeY + 2.35
	sheaveZ := hingeZ + dirZ*0.95
	cwZ := hingeZ - dirZ*0.22
	for _, sx := range []float64{-1, 1} {
		px := cx + sx*(width*0.5+0.12)
		// Cantilevered pulley bracket beam
		steel.addBox(px, sheaveY, hingeZ+dirZ*0.42, 0.12, 0.14, 1.35)
		// Pulley sheave wheel
		steel.addCylinder(
			mcltCoalVec3{px - 0.06, sheaveY, sheaveZ},
			mcltCoalVec3{px + 0.06, sheaveY, sheaveZ},
			0.22, 0.22, 12, true, true,
		)
		// Cable from chute tip up to pulley sheave
		tipAttach := mcltCoalAdd(tip, mcltCoalAdd(mcltCoalScale(right, sx*(width*0.48)), mcltCoalScale(up, sideH*0.85)))
		steel.addCylinder(tipAttach, mcltCoalVec3{px, sheaveY, sheaveZ}, 0.025, 0.025, 6, true, true)
		// Cable from pulley back to counterweight guide
		steel.addCylinder(mcltCoalVec3{px, sheaveY + 0.18, sheaveZ}, mcltCoalVec3{px, sheaveY + 0.18, cwZ}, 0.025, 0.025, 6, true, true)
		steel.addCylinder(mcltCoalVec3{px, sheaveY + 0.18, cwZ}, mcltCoalVec3{px, hingeY + 0.85, cwZ}, 0.025, 0.025, 6, true, true)
		// Stacked cast-iron cylindrical counterweight
		steel.addCylinder(
			mcltCoalVec3{px, hingeY - 0.25, cwZ},
			mcltCoalVec3{px, hingeY + 0.85, cwZ},
			0.18, 0.18, 10, true, true,
		)
	}
}

// mcltCoalAddDischargeHopper builds an inverted-pyramid riveted-steel mine tipple
// discharge hopper with a lower sector-gate chute and counterweight lever.
func mcltCoalAddDischargeHopper(steel, hazard *mcltCoalSubmesh, cx, topY, cz, topW, topD, height float64) {
	botY := topY - height
	botW := topW * 0.34
	botD := topD * 0.34

	// Four sloped trapezoid faces of the inverted pyramid hopper
	tFL := mcltCoalVec3{cx - topW*0.5, topY, cz + topD*0.5}
	tFR := mcltCoalVec3{cx + topW*0.5, topY, cz + topD*0.5}
	tBR := mcltCoalVec3{cx + topW*0.5, topY, cz - topD*0.5}
	tBL := mcltCoalVec3{cx - topW*0.5, topY, cz - topD*0.5}

	bFL := mcltCoalVec3{cx - botW*0.5, botY, cz + botD*0.5}
	bFR := mcltCoalVec3{cx + botW*0.5, botY, cz + botD*0.5}
	bBR := mcltCoalVec3{cx + botW*0.5, botY, cz - botD*0.5}
	bBL := mcltCoalVec3{cx - botW*0.5, botY, cz - botD*0.5}

	mcltCoalAddQuadAuto(steel, bFL, bFR, tFR, tFL) // +Z
	mcltCoalAddQuadAuto(steel, bFR, bBR, tBR, tFR) // +X
	mcltCoalAddQuadAuto(steel, bBR, bBL, tBL, tBR) // -Z
	mcltCoalAddQuadAuto(steel, bBL, bFL, tFL, tBL) // -X
	// Bottom discharge throat collar & sector gate
	steel.addBox(cx, botY-0.24, cz, botW+0.12, 0.48, botD+0.12)
	hazard.addBox(cx, botY-0.46, cz, botW+0.18, 0.10, botD+0.18)
	// Gate lever arm & counterweight ball
	mcltCoalAddBeam(steel,
		mcltCoalVec3{cx + botW*0.5, botY - 0.18, cz},
		mcltCoalVec3{cx + botW*0.5 + 0.95, botY + 0.32, cz},
		0.07, 0.07,
	)
	steel.addCylinder(
		mcltCoalVec3{cx + botW*0.5 + 0.95, botY + 0.18, cz - 0.14},
		mcltCoalVec3{cx + botW*0.5 + 0.95, botY + 0.18, cz + 0.14},
		0.18, 0.18, 10, true, true,
	)
}

// mcltCoalAddConveyorBridge builds an inclined enclosed corrugated-iron & steel-truss
// conveyor gallery with an intermediate steel trestle bent.
func mcltCoalAddConveyorBridge(corrugated, steel, concrete *mcltCoalSubmesh, p0, p1 mcltCoalVec3, width, height float64) {
	axis := mcltCoalSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-4 {
		return
	}
	fwd := mcltCoalScale(axis, 1.0/length)
	side := mcltCoalVec3{0, 0, 1}
	up := mcltCoalUnit(mcltCoalCross(side, fwd))
	mid := mcltCoalScale(mcltCoalAdd(p0, p1), 0.5)

	// Enclosed corrugated-iron conveyor housing
	corrugated.addOrientedBox(mid, fwd, up, side, length, height*0.82, width*0.88)
	// Pitched cap plate along top of gallery
	steel.addOrientedBox(mcltCoalAdd(mid, mcltCoalScale(up, height*0.44)), fwd, up, side, length+0.15, 0.10, width+0.18)

	// Exposed steel Warren-truss chords & diagonals along both sides
	bays := 6
	for _, sz := range []float64{-1, 1} {
		zOff := mcltCoalScale(side, sz*(width*0.5))
		botOff := mcltCoalScale(up, -height*0.46)
		topOff := mcltCoalScale(up, height*0.42)
		mcltCoalAddBeam(steel, mcltCoalAdd(p0, mcltCoalAdd(zOff, botOff)), mcltCoalAdd(p1, mcltCoalAdd(zOff, botOff)), 0.14, 0.14)
		mcltCoalAddBeam(steel, mcltCoalAdd(p0, mcltCoalAdd(zOff, topOff)), mcltCoalAdd(p1, mcltCoalAdd(zOff, topOff)), 0.14, 0.14)

		for i := 0; i <= bays; i++ {
			t := float64(i) / float64(bays)
			base := mcltCoalAdd(p0, mcltCoalScale(axis, t))
			bPt := mcltCoalAdd(base, mcltCoalAdd(zOff, botOff))
			tPt := mcltCoalAdd(base, mcltCoalAdd(zOff, topOff))
			mcltCoalAddBeam(steel, bPt, tPt, 0.10, 0.10)
			if i < bays {
				tNext := float64(i+1) / float64(bays)
				nextBase := mcltCoalAdd(p0, mcltCoalScale(axis, tNext))
				nextTop := mcltCoalAdd(nextBase, mcltCoalAdd(zOff, topOff))
				mcltCoalAddBeam(steel, bPt, nextTop, 0.09, 0.09)
			}
		}
	}

	// Intermediate steel trestle support bent at 45% along conveyor span
	midPt := mcltCoalAdd(p0, mcltCoalScale(axis, 0.45))
	bentTopY := midPt.y - height*0.45
	if bentTopY > 1.2 {
		halfZ := width * 0.62
		for _, sz := range []float64{-1, 1} {
			concrete.addBox(midPt.x, 0.28, midPt.z+sz*(halfZ+0.35), 0.72, 0.56, 0.72)
			mcltCoalAddBeam(steel,
				mcltCoalVec3{midPt.x, 0.50, midPt.z + sz*(halfZ+0.35)},
				mcltCoalVec3{midPt.x, bentTopY, midPt.z + sz*halfZ},
				0.22, 0.22,
			)
		}
		steel.addBox(midPt.x, bentTopY, midPt.z, 0.28, 0.24, halfZ*2+0.4)
		mcltCoalAddXBrace(steel, steel,
			mcltCoalVec3{midPt.x, 0.80, midPt.z - halfZ - 0.20}, mcltCoalVec3{midPt.x, bentTopY - 0.2, midPt.z + halfZ},
			mcltCoalVec3{midPt.x, 0.80, midPt.z + halfZ + 0.20}, mcltCoalVec3{midPt.x, bentTopY - 0.2, midPt.z - halfZ},
			0.11, 0.11,
		)
	}
}

// mcltCoalAddCorrugatedBox builds a corrugated-iron enclosure with vertical
// architectural ribbing and steel corner angles.
func mcltCoalAddCorrugatedBox(corrugated, steel *mcltCoalSubmesh, cx, cy, cz, sx, sy, sz float64) {
	corrugated.addBox(cx, cy, cz, sx, sy, sz)
	// Vertical corrugation ribs on X and Z faces
	ribSpacing := 0.55
	nx := int(sx / ribSpacing)
	for i := 1; i < nx; i++ {
		rx := cx - sx*0.5 + sx*float64(i)/float64(nx)
		corrugated.addBox(rx, cy, cz+sz*0.5+0.025, 0.10, sy-0.08, 0.05)
		corrugated.addBox(rx, cy, cz-sz*0.5-0.025, 0.10, sy-0.08, 0.05)
	}
	nz := int(sz / ribSpacing)
	for i := 1; i < nz; i++ {
		rz := cz - sz*0.5 + sz*float64(i)/float64(nz)
		corrugated.addBox(cx+sx*0.5+0.025, cy, rz, 0.05, sy-0.08, 0.10)
		corrugated.addBox(cx-sx*0.5-0.025, cy, rz, 0.05, sy-0.08, 0.10)
	}
	// Steel corner trim angles & base sill
	for _, ax := range []float64{-1, 1} {
		for _, az := range []float64{-1, 1} {
			steel.addBox(cx+ax*sx*0.5, cy, cz+az*sz*0.5, 0.14, sy+0.06, 0.14)
		}
	}
}

// mcltCoalAddGableRoof builds a pitched two-slope gable roof with ridge beam and gable end triangles.
func mcltCoalAddGableRoof(roof, trim *mcltCoalSubmesh, cx, baseY, cz, sx, sz, rise, thick float64) {
	halfZ := sz * 0.5
	slopeLen := math.Sqrt(halfZ*halfZ + rise*rise)
	if slopeLen < 1e-4 {
		return
	}
	ang := math.Atan2(rise, halfZ)
	for _, side := range []float64{-1, 1} {
		uz := mcltCoalVec3{0, -math.Sin(ang), side * math.Cos(ang)}
		uy := mcltCoalVec3{0, math.Cos(ang), side * math.Sin(ang)}
		ux := mcltCoalVec3{1, 0, 0}
		midY := baseY + rise*0.5 + thick*0.5
		midZ := cz + side*halfZ*0.5
		roof.addOrientedBox(mcltCoalVec3{cx, midY, midZ}, ux, uy, uz, sx, thick, slopeLen+0.12)
	}
	// Ridge cap beam
	trim.addBox(cx, baseY+rise+thick*0.65, cz, sx+0.08, 0.16, 0.24)
	// Solid gable triangular infill walls on +X and -X ends
	for _, ex := range []float64{-1, 1} {
		x := cx + ex*(sx*0.5-0.22)
		pL := mcltCoalVec3{x, baseY, cz - halfZ + 0.18}
		pR := mcltCoalVec3{x, baseY, cz + halfZ - 0.18}
		pT := mcltCoalVec3{x, baseY + rise, cz}
		if ex > 0 {
			mcltCoalAddTriAuto(trim, pL, pT, pR)
		} else {
			mcltCoalAddTriAuto(trim, pL, pR, pT)
		}
	}
}

// mcltCoalAddCagedLadder builds a vertical steel rung ladder with safety-cage hoops
// facing outward along (nx, nz) from y0 to y1.
func mcltCoalAddCagedLadder(steel *mcltCoalSubmesh, x, y0, z, nx, nz, y1 float64) {
	h := y1 - y0
	if h < 0.5 {
		return
	}
	// Tangent perpendicular to outward normal
	tx, tz := -nz, nx
	halfW := 0.24
	for _, s := range []float64{-1, 1} {
		rx := x + tx*s*halfW
		rz := z + tz*s*halfW
		steel.addCylinder(mcltCoalVec3{rx, y0, rz}, mcltCoalVec3{rx, y1 + 0.95, rz}, 0.028, 0.028, 6, true, true)
	}
	// Horizontal rungs every 0.34m
	nRungs := int(h / 0.34)
	for i := 1; i <= nRungs; i++ {
		ry := y0 + float64(i)*0.34
		if ry > y1 {
			break
		}
		p0 := mcltCoalVec3{x - tx*halfW, ry, z - tz*halfW}
		p1 := mcltCoalVec3{x + tx*halfW, ry, z + tz*halfW}
		steel.addCylinder(p0, p1, 0.018, 0.018, 6, true, true)
	}
	// Safety-cage hoops starting 2.2m above ladder base
	cageR := 0.42
	cageCX := x + nx*cageR
	cageCZ := z + nz*cageR
	for hy := y0 + 2.2; hy <= y1+0.6; hy += 1.15 {
		segs := 8
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := mcltCoalVec3{cageCX + math.Cos(a0)*cageR, hy, cageCZ + math.Sin(a0)*cageR}
			p1 := mcltCoalVec3{cageCX + math.Cos(a1)*cageR, hy, cageCZ + math.Sin(a1)*cageR}
			steel.addCylinder(p0, p1, 0.018, 0.018, 5, false, false)
		}
	}
	// 3 vertical cage spine bars
	if y1 > y0+2.4 {
		for _, ang := range []float64{-0.7, 0.0, 0.7} {
			ca, sa := math.Cos(ang), math.Sin(ang)
			bx := cageCX + (nx*ca-nz*sa)*cageR
			bz := cageCZ + (nz*ca+nx*sa)*cageR
			steel.addCylinder(mcltCoalVec3{bx, y0 + 2.2, bz}, mcltCoalVec3{bx, y1 + 0.6, bz}, 0.016, 0.016, 5, true, true)
		}
	}
}

// mcltCoalAddInclinedStairs builds an inclined timber/steel staircase with stringers,
// treads, and handrails from p0 (ground) to p1 (deck).
func mcltCoalAddInclinedStairs(treads, rails *mcltCoalSubmesh, p0, p1 mcltCoalVec3, width float64, steps int) {
	if steps < 2 {
		steps = 2
	}
	for _, s := range []float64{-1, 1} {
		zOff := s * width * 0.5
		s0 := mcltCoalVec3{p0.x, p0.y, p0.z + zOff}
		s1 := mcltCoalVec3{p1.x, p1.y, p1.z + zOff}
		mcltCoalAddBeam(treads, s0, s1, 0.10, 0.22)
		// Handrail bar 0.95m above stringer
		mcltCoalAddBeam(rails,
			mcltCoalVec3{s0.x, s0.y + 0.95, s0.z},
			mcltCoalVec3{s1.x, s1.y + 0.95, s1.z},
			0.05, 0.05,
		)
		// Handrail stanchions
		for _, t := range []float64{0.0, 0.35, 0.70, 1.0} {
			bx := s0.x + (s1.x-s0.x)*t
			by := s0.y + (s1.y-s0.y)*t
			rails.addBox(bx, by+0.48, s0.z, 0.06, 0.96, 0.06)
		}
	}
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps+1)
		tx := p0.x + (p1.x-p0.x)*t
		ty := p0.y + (p1.y-p0.y)*t
		treads.addBox(tx, ty+0.04, p0.z, 0.28, 0.07, width-0.06)
	}
}

// mcltCoalAddLinearRailing builds a safety handrail with stanchions, top rail, and mid rail.
func mcltCoalAddLinearRailing(rail, post *mcltCoalSubmesh, p0, p1 mcltCoalVec3, height float64) {
	axis := mcltCoalSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 0.2 {
		return
	}
	nPosts := int(math.Ceil(length/1.5)) + 1
	for i := 0; i < nPosts; i++ {
		t := float64(i) / float64(nPosts-1)
		px := p0.x + axis.x*t
		py := p0.y + axis.y*t
		pz := p0.z + axis.z*t
		post.addCylinder(mcltCoalVec3{px, py, pz}, mcltCoalVec3{px, py + height, pz}, 0.032, 0.032, 6, true, true)
	}
	rail.addCylinder(
		mcltCoalVec3{p0.x, p0.y + height, p0.z},
		mcltCoalVec3{p1.x, p1.y + height, p1.z},
		0.035, 0.035, 6, true, true,
	)
	rail.addCylinder(
		mcltCoalVec3{p0.x, p0.y + height*0.52, p0.z},
		mcltCoalVec3{p1.x, p1.y + height*0.52, p1.z},
		0.025, 0.025, 6, true, true,
	)
}

// mcltCoalAddCircularRailing builds a ring of safety stanchions and top/mid rails.
func mcltCoalAddCircularRailing(rail, post *mcltCoalSubmesh, cx, baseY, cz, radius, height float64, segs int) {
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		x0, z0 := cx+math.Cos(a0)*radius, cz+math.Sin(a0)*radius
		x1, z1 := cx+math.Cos(a1)*radius, cz+math.Sin(a1)*radius
		post.addCylinder(mcltCoalVec3{x0, baseY, z0}, mcltCoalVec3{x0, baseY + height, z0}, 0.032, 0.032, 6, true, true)
		rail.addCylinder(mcltCoalVec3{x0, baseY + height, z0}, mcltCoalVec3{x1, baseY + height, z1}, 0.035, 0.035, 6, false, false)
		rail.addCylinder(mcltCoalVec3{x0, baseY + height*0.52, z0}, mcltCoalVec3{x1, baseY + height*0.52, z1}, 0.024, 0.024, 6, false, false)
	}
}

// mcltCoalAddXBrace builds a pair of crossed diagonal structural braces with a center bolt plate.
func mcltCoalAddXBrace(beam, plate *mcltCoalSubmesh, a0, a1, b0, b1 mcltCoalVec3, w, d float64) {
	mcltCoalAddBeam(beam, a0, a1, w, d)
	mcltCoalAddBeam(beam, b0, b1, w, d)
	center := mcltCoalScale(mcltCoalAdd(mcltCoalAdd(a0, a1), mcltCoalAdd(b0, b1)), 0.25)
	plate.addBox(center.x, center.y, center.z, w*1.45, w*1.45, d*1.45)
}

// mcltCoalAddCoalHeap builds a faceted matte-black coal mound plus scattered coal chunks.
func mcltCoalAddCoalHeap(coal *mcltCoalSubmesh, cx, baseY, cz, radius, height float64, chunks int, rng *mcltCoalRNG) {
	// Main faceted conical coal mound
	coal.addCylinder(
		mcltCoalVec3{cx, baseY, cz},
		mcltCoalVec3{cx, baseY + height, cz},
		radius, radius*0.18, 10, true, true,
	)
	// Irregular angular coal chunks piled across and around the heap
	for i := 0; i < chunks; i++ {
		ang := rng.float64() * 2 * math.Pi
		dist := math.Sqrt(rng.float64()) * radius * 1.12
		qx := cx + math.Cos(ang)*dist
		qz := cz + math.Sin(ang)*dist
		slopeH := math.Max(0.0, 1.0-dist/(radius*1.08)) * height * 0.88
		size := (0.14 + rng.float64()*0.24) * math.Min(1.2, radius)
		qy := baseY + slopeH + size*0.28

		yaw := rng.float64() * math.Pi
		pitch := (rng.float64() - 0.5) * 0.8
		ux := mcltCoalVec3{math.Cos(yaw), math.Sin(pitch) * 0.4, math.Sin(yaw)}
		uy := mcltCoalUnit(mcltCoalVec3{-math.Sin(pitch) * 0.4, 1.0, math.Cos(pitch) * 0.2})
		uz := mcltCoalUnit(mcltCoalCross(ux, uy))
		uy = mcltCoalUnit(mcltCoalCross(uz, ux))
		coal.addOrientedBox(mcltCoalVec3{qx, qy, qz}, ux, uy, uz, size*1.15, size*0.72, size*0.92)
	}
}

// mcltCoalAddBeam builds a rectangular beam connecting p0 to p1.
func mcltCoalAddBeam(m *mcltCoalSubmesh, p0, p1 mcltCoalVec3, w, d float64) {
	axis := mcltCoalSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 {
		return
	}
	u, v, dir := mcltCoalOrthoBasis(axis)
	center := mcltCoalScale(mcltCoalAdd(p0, p1), 0.5)
	m.addOrientedBox(center, u, v, dir, w, d, length)
}

// ============================================================================
// Geometry Primitives & Math Helpers
// ============================================================================

type mcltCoalVec3 struct {
	x, y, z float64
}

func mcltCoalAdd(a, b mcltCoalVec3) mcltCoalVec3 {
	return mcltCoalVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mcltCoalSub(a, b mcltCoalVec3) mcltCoalVec3 {
	return mcltCoalVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mcltCoalScale(v mcltCoalVec3, s float64) mcltCoalVec3 {
	return mcltCoalVec3{v.x * s, v.y * s, v.z * s}
}

func mcltCoalCross(a, b mcltCoalVec3) mcltCoalVec3 {
	return mcltCoalVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcltCoalNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcltCoalUnit(v mcltCoalVec3) mcltCoalVec3 {
	x, y, z := mcltCoalNormalize3(v.x, v.y, v.z)
	return mcltCoalVec3{x, y, z}
}

func mcltCoalOrthoBasis(axis mcltCoalVec3) (mcltCoalVec3, mcltCoalVec3, mcltCoalVec3) {
	w := mcltCoalUnit(axis)
	ref := mcltCoalVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcltCoalVec3{1, 0, 0}
	}
	u := mcltCoalUnit(mcltCoalCross(ref, w))
	v := mcltCoalUnit(mcltCoalCross(w, u))
	return u, v, w
}

type mcltCoalSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcltCoalSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcltCoalNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcltCoalSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcltCoalSubmesh) addQuad(a, b, c, d, n mcltCoalVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func mcltCoalAddQuadAuto(m *mcltCoalSubmesh, a, b, c, d mcltCoalVec3) {
	n := mcltCoalUnit(mcltCoalCross(mcltCoalSub(b, a), mcltCoalSub(c, a)))
	m.addQuad(a, b, c, d, n, 0, 0, 1, 1)
}

func mcltCoalAddTriAuto(m *mcltCoalSubmesh, a, b, c mcltCoalVec3) {
	n := mcltCoalUnit(mcltCoalCross(mcltCoalSub(b, a), mcltCoalSub(c, a)))
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, 0.5, 1)
	m.addTri(ia, ib, ic)
}

func (m *mcltCoalSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mcltCoalVec3{cx, cy, cz}, mcltCoalVec3{1, 0, 0}, mcltCoalVec3{0, 1, 0}, mcltCoalVec3{0, 0, 1}, sx, sy, sz)
}

func (m *mcltCoalSubmesh) addOrientedBox(center, ux, uy, uz mcltCoalVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	ux = mcltCoalUnit(ux)
	uy = mcltCoalUnit(uy)
	uz = mcltCoalUnit(uz)
	hx := mcltCoalScale(ux, sx*0.5)
	hy := mcltCoalScale(uy, sy*0.5)
	hz := mcltCoalScale(uz, sz*0.5)

	pt := func(ax, ay, az float64) mcltCoalVec3 {
		return mcltCoalAdd(center, mcltCoalAdd(mcltCoalScale(hx, ax), mcltCoalAdd(mcltCoalScale(hy, ay), mcltCoalScale(hz, az))))
	}

	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, 0, 0, 1, 1)
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcltCoalScale(uz, -1), 0, 0, 1, 1)
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcltCoalScale(ux, -1), 0, 0, 1, 1)
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcltCoalScale(uy, -1), 0, 0, 1, 1)
}

func (m *mcltCoalSubmesh) addCylinder(p0, p1 mcltCoalVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mcltCoalSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mcltCoalOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcltCoalAdd(mcltCoalScale(u, ca), mcltCoalScale(v, sa))
		n := mcltCoalUnit(mcltCoalAdd(radial, mcltCoalScale(w, slope)))

		v0 := mcltCoalAdd(p0, mcltCoalScale(radial, r0))
		v1 := mcltCoalAdd(p1, mcltCoalScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mcltCoalScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mcltCoalAdd(p0, mcltCoalAdd(mcltCoalScale(u, ca*r0), mcltCoalScale(v, sa*r0)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mcltCoalAdd(p1, mcltCoalAdd(mcltCoalScale(u, ca*r1), mcltCoalScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func mcltCoalComputeBounds(subs []*mcltCoalSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sm := range subs {
		for _, v := range sm.positions {
			hasVerts = true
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
	if !hasVerts {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

type mcltCoalRNG struct {
	state uint64
}

func mcltCoalNewRNG(seed int64) *mcltCoalRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcltCoalRNG{state: s}
}

func (r *mcltCoalRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcltCoalRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mcltCoalCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mcltCoalWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcoaltower-*.tmp")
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
