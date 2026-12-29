package meshme

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

var MeshmechbayCommand = &clikit.Command{
	Name:    "meshmechbay",
	Summary: "Generate procedural giant mech hangar maintenance gantry bay, orbital drop-dock cradle, and industrial repair bay GLBs",
	Define:  mmcbDefine,
}

const (
	mmcbDefaultStyle  = "gantry"
	mmcbDefaultWidth  = 14.0
	mmcbDefaultDepth  = 12.0
	mmcbDefaultHeight = 16.0
	mmcbDefaultTiers  = 3
	mmcbDefaultSeed   = int64(1)
	mmcbMinSpan       = 6.0
	mmcbMaxSpan       = 40.0
	mmcbMinHeight     = 8.0
	mmcbMaxHeight     = 40.0
	mmcbMinTiers      = 1
	mmcbMaxTiers      = 5
)

type mmcbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Seed   int64
}

type mmcbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmcbResult struct {
	clikit.Result
	mmcbReport
}

func mmcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmcbDefaultStyle, "mech bay `style`: gantry, dropdock, or repair")
	fs.Float64Var(&width, "width", mmcbDefaultWidth, "bay `width` along X in meters (6..40)")
	fs.Float64Var(&depth, "depth", mmcbDefaultDepth, "bay `depth` along Z in meters (6..40)")
	fs.Float64Var(&height, "height", mmcbDefaultHeight, "bay gantry `height` along Y in meters (8..40)")
	fs.IntVar(&tiers, "tiers", mmcbDefaultTiers, "number of catwalk service `tiers` (1..5)")
	fs.Int64Var(&seed, "seed", mmcbDefaultSeed, "deterministic PRNG `seed` for crane, clamp, and arm pose variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mechbay takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mechbay needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gantry", "dropdock", "repair":
		default:
			return clikit.Usagef("-style must be gantry, dropdock, or repair, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mmcbMinSpan || width > mmcbMaxSpan {
			return clikit.Usagef("-width must be finite and in [%.0f, %.0f], got %v", mmcbMinSpan, mmcbMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mmcbMinSpan || depth > mmcbMaxSpan {
			return clikit.Usagef("-depth must be finite and in [%.0f, %.0f], got %v", mmcbMinSpan, mmcbMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mmcbMinHeight || height > mmcbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.0f, %.0f], got %v", mmcbMinHeight, mmcbMaxHeight, height)
		}
		if tiers < mmcbMinTiers || tiers > mmcbMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mmcbMinTiers, mmcbMaxTiers, tiers)
		}

		opts := mmcbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  tiers,
			Seed:   seed,
		}

		rep, err := mmcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmcbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmechbay"},
			mmcbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.1fx%.1fx%.1f, tiers=%d, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Tiers, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Material set and model builder
// ---------------------------------------------------------------------------

type mmcbMeshSet struct {
	steelDark    *mmcbSubmesh
	steelDeck    *mmcbSubmesh
	hazardYellow *mmcbSubmesh
	titanium     *mmcbSubmesh
	copper       *mmcbSubmesh
	accentRed    *mmcbSubmesh
	rubberDark   *mmcbSubmesh
	lightFlood   *mmcbSubmesh
	lightAmber   *mmcbSubmesh
	lightCyan    *mmcbSubmesh
}

func mmcbNewMeshSet() *mmcbMeshSet {
	return &mmcbMeshSet{
		steelDark:    &mmcbSubmesh{},
		steelDeck:    &mmcbSubmesh{},
		hazardYellow: &mmcbSubmesh{},
		titanium:     &mmcbSubmesh{},
		copper:       &mmcbSubmesh{},
		accentRed:    &mmcbSubmesh{},
		rubberDark:   &mmcbSubmesh{},
		lightFlood:   &mmcbSubmesh{},
		lightAmber:   &mmcbSubmesh{},
		lightCyan:    &mmcbSubmesh{},
	}
}

func mmcbBuildModel(opts mmcbOptions) (*scenemodel.Built, mmcbReport, error) {
	rng := mmcbNewRNG(opts.Seed)
	ms := mmcbNewMeshSet()

	switch opts.Style {
	case "gantry":
		mmcbBuildGantryBay(opts, rng, ms)
	case "dropdock":
		mmcbBuildDropDockBay(opts, rng, ms)
	case "repair":
		mmcbBuildRepairBay(opts, rng, ms)
	default:
		return nil, mmcbReport{}, fmt.Errorf("gen mesh mechbay: unknown style %q", opts.Style)
	}

	allSubs := []*mmcbSubmesh{
		ms.steelDark, ms.steelDeck, ms.hazardYellow, ms.titanium,
		ms.copper, ms.accentRed, ms.rubberDark,
		ms.lightFlood, ms.lightAmber, ms.lightCyan,
	}

	// Ground model cleanly onto y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-6 {
		for _, sub := range allSubs {
			sub.translateY(-minY)
		}
	}

	type mmcbMatEntry struct {
		sub *mmcbSubmesh
		mat scenemodel.Material
	}

	floodCol := mmcbMustHexLinear("#eef6ff")
	amberCol := mmcbMustHexLinear("#ff9418")
	cyanCol := mmcbMustHexLinear("#24d8ff")

	entries := []mmcbMatEntry{
		{
			sub: ms.steelDark,
			mat: scenemodel.Material{
				Name:      "mechbay_steel_dark",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#2b313a"), 1.0),
				Roughness: 0.44,
				Metallic:  0.85,
			},
		},
		{
			sub: ms.steelDeck,
			mat: scenemodel.Material{
				Name:      "mechbay_steel_deck",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#3d4550"), 1.0),
				Roughness: 0.52,
				Metallic:  0.78,
			},
		},
		{
			sub: ms.hazardYellow,
			mat: scenemodel.Material{
				Name:      "mechbay_hazard_yellow",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#e8b218"), 1.0),
				Roughness: 0.36,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.titanium,
			mat: scenemodel.Material{
				Name:      "mechbay_titanium",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#b8c2cc"), 1.0),
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.copper,
			mat: scenemodel.Material{
				Name:      "mechbay_copper",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#c8743c"), 1.0),
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.accentRed,
			mat: scenemodel.Material{
				Name:      "mechbay_accent_red",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#b82824"), 1.0),
				Roughness: 0.38,
				Metallic:  0.22,
			},
		},
		{
			sub: ms.rubberDark,
			mat: scenemodel.Material{
				Name:      "mechbay_rubber_dark",
				BaseColor: mmcbVec4(mmcbMustHexLinear("#1a1d22"), 1.0),
				Roughness: 0.82,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.lightFlood,
			mat: scenemodel.Material{
				Name:      "mechbay_light_flood",
				BaseColor: mmcbVec4(floodCol, 1.0),
				Emissive:  mmcbVec3Scaled(floodCol, 3.2),
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.lightAmber,
			mat: scenemodel.Material{
				Name:      "mechbay_light_amber",
				BaseColor: mmcbVec4(amberCol, 1.0),
				Emissive:  mmcbVec3Scaled(amberCol, 3.0),
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.lightCyan,
			mat: scenemodel.Material{
				Name:      "mechbay_light_cyan",
				BaseColor: mmcbVec4(cyanCol, 1.0),
				Emissive:  mmcbVec3Scaled(cyanCol, 2.6),
				Roughness: 0.15,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mech_bay")
	if err := root.AddChild(node); err != nil {
		return nil, mmcbReport{}, fmt.Errorf("gen mesh mechbay: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mech_bay": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mech_bay",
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

	rep := mmcbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tiers:     opts.Tiers,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mmcbCleanVec3(bMin),
		BoundsMax: mmcbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmcbWriteGLB(outPath string, opts mmcbOptions) (mmcbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmcbReport{}, errors.New("gen mesh mechbay: output path is required")
	}
	built, rep, err := mmcbBuildModel(opts)
	if err != nil {
		return mmcbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmcbReport{}, fmt.Errorf("gen mesh mechbay: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmcbReport{}, fmt.Errorf("gen mesh mechbay: mkdir: %w", err)
	}
	if err := mmcbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmcbReport{}, fmt.Errorf("gen mesh mechbay: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Gantry (Giant Bipedal Mech Maintenance Bay)
// ---------------------------------------------------------------------------

func mmcbBuildGantryBay(opts mmcbOptions, rng *mmcbRNG, ms *mmcbMeshSet) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckH := 0.45

	// 1. Heavy checkered steel floor pad with perimeter curbs, footplate alignment pads & front ramp.
	mmcbBuildFloorPad(W, D, deckH, ms)

	// 2. Dual vertical steel I-beam truss towers on left and right sides.
	towerW := math.Max(1.6, W*0.14)
	towerD := math.Max(3.2, D*0.56)
	towerX := W*0.5 - towerW*0.5 - 0.35
	towerZ := -D * 0.08
	towerTopY := H - 1.1
	for _, side := range []float64{-1, 1} {
		mmcbBuildTrussTower(side*towerX, deckH, towerTopY, towerZ, towerW, towerD, opts.Tiers, side, ms)
	}

	// 3. Rear structural bulkhead & power conduit risers.
	rearZ := -D*0.5 + 0.55
	mmcbBuildRearBulkhead(W, rearZ, deckH, towerTopY, opts.Tiers, ms)

	// 4. Multi-tier grated service catwalks with safety handrails and access ladders.
	mmcbBuildServiceCatwalks(W, D, deckH, towerTopY, towerX, towerW, towerD, towerZ, rearZ, opts.Tiers, ms)

	// 5. Articulated shoulder restraint clamps mounted to upper towers.
	clampY := deckH + (towerTopY-deckH)*0.68
	clampReach := 0.78 + rng.float64()*0.20
	for _, side := range []float64{-1, 1} {
		mmcbBuildShoulderClamp(side*(towerX-towerW*0.5), clampY, towerZ+0.3, side, W*0.22*clampReach, ms)
	}

	// 6. Overhead bridge crane hoist & floodlight banks.
	trolleyFrac := 0.25 + rng.float64()*0.50
	hookDrop := 1.8 + rng.float64()*1.6
	mmcbBuildOverheadCrane(W, D, towerTopY, H, towerX, towerD, towerZ, trolleyFrac, hookDrop, ms)

	// 7. Ground-level umbilical power reels & diagnostic pedestal.
	mmcbBuildPowerConduitBundle(-towerX+towerW*0.55, deckH, rearZ+0.5, -W*0.20, deckH+2.6, towerZ+0.5, ms)
	mmcbBuildPowerConduitBundle(towerX-towerW*0.55, deckH, rearZ+0.5, W*0.20, deckH+2.6, towerZ+0.5, ms)
}

func mmcbBuildFloorPad(W, D, deckH float64, ms *mmcbMeshSet) {
	// Main heavy steel foundation slab.
	ms.steelDark.addBox(0, deckH*0.5, 0, W, deckH, D)
	// Raised checkered deck plate inset.
	ms.steelDeck.addBox(0, deckH+0.03, 0, W-0.7, 0.06, D-0.7)

	// Checkered deck rib plates across the floor.
	cols := 6
	rows := 5
	tileW := (W - 1.4) / float64(cols)
	tileD := (D - 1.4) / float64(rows)
	for ix := 0; ix < cols; ix++ {
		for iz := 0; iz < rows; iz++ {
			tx := -W*0.5 + 0.7 + (float64(ix)+0.5)*tileW
			tz := -D*0.5 + 0.7 + (float64(iz)+0.5)*tileD
			ms.steelDeck.addBox(tx, deckH+0.065, tz, tileW-0.08, 0.02, tileD-0.08)
		}
	}

	// Perimeter hazard yellow safety curbs with alternating dark steel segments.
	segCount := 10
	segW := (W - 0.8) / float64(segCount)
	for i := 0; i < segCount; i++ {
		sx := -W*0.5 + 0.4 + (float64(i)+0.5)*segW
		sub := ms.hazardYellow
		if i%2 == 1 {
			sub = ms.steelDark
		}
		// Rear curb
		sub.addBox(sx, deckH+0.08, -D*0.5+0.22, segW-0.02, 0.12, 0.28)
		// Front edge warning strip (leave central ramp clear)
		if math.Abs(sx) > W*0.22 {
			sub.addBox(sx, deckH+0.07, D*0.5-0.22, segW-0.02, 0.10, 0.26)
		}
	}
	sideSegs := 8
	segD := (D - 0.8) / float64(sideSegs)
	for i := 0; i < sideSegs; i++ {
		sz := -D*0.5 + 0.4 + (float64(i)+0.5)*segD
		sub := ms.hazardYellow
		if i%2 == 1 {
			sub = ms.steelDark
		}
		sub.addBox(-W*0.5+0.22, deckH+0.08, sz, 0.28, 0.12, segD-0.02)
		sub.addBox(W*0.5-0.22, deckH+0.08, sz, 0.28, 0.12, segD-0.02)
	}

	// Front heavy vehicle / mech access ramp.
	rampW := W * 0.42
	rampLen := 1.4
	rampAngle := math.Atan2(deckH, rampLen)
	ms.steelDeck.addRotatedBox(0, deckH*0.5, D*0.5+rampLen*0.48, rampW, 0.12, math.Hypot(rampLen, deckH), rampAngle, 0, 0)
	for _, s := range []float64{-1, 1} {
		ms.hazardYellow.addRotatedBox(s*(rampW*0.5+0.08), deckH*0.5+0.04, D*0.5+rampLen*0.48, 0.16, 0.16, math.Hypot(rampLen, deckH), rampAngle, 0, 0)
	}

	// Dual bipedal mech footplate alignment cradles with titanium lock cleats.
	footSpacing := math.Min(W*0.24, 3.2)
	footW := math.Min(W*0.16, 2.1)
	footD := math.Min(D*0.28, 3.0)
	for _, side := range []float64{-1, 1} {
		fx := side * footSpacing * 0.5
		fz := 0.2
		ms.steelDark.addBox(fx, deckH+0.09, fz, footW, 0.08, footD)
		ms.hazardYellow.addBox(fx, deckH+0.135, fz+footD*0.46, footW*0.92, 0.03, 0.12)
		ms.hazardYellow.addBox(fx, deckH+0.135, fz-footD*0.46, footW*0.92, 0.03, 0.12)
		// Corner lock cleats and anchor bolts.
		for _, cx := range []float64{-1, 1} {
			for _, cz := range []float64{-1, 1} {
				ms.titanium.addBox(fx+cx*footW*0.44, deckH+0.18, fz+cz*footD*0.42, 0.24, 0.16, 0.28)
			}
		}
		// Subtle deck guidance LEDs flanking the footpad.
		ms.lightCyan.addBox(fx+side*(footW*0.58), deckH+0.09, fz, 0.08, 0.04, footD*0.85)
	}
}

func mmcbBuildTrussTower(cx, y0, y1, cz, tw, td float64, tiers int, side float64, ms *mmcbMeshSet) {
	colW := 0.34
	colT := 0.06
	hx := tw * 0.5
	hz := td * 0.5

	// 4 vertical I-beam corner columns with base anchor plates.
	corners := [4][2]float64{
		{cx - hx, cz - hz},
		{cx + hx, cz - hz},
		{cx + hx, cz + hz},
		{cx - hx, cz + hz},
	}
	for _, c := range corners {
		ms.steelDark.addBox(c[0], y0+0.12, c[1], colW*1.65, 0.24, colW*1.65)
		ms.steelDark.addIBeamVertical(c[0], y0+0.24, y1, c[1], colW, colW, colT)
	}

	// Horizontal tie beams and X-bracing per bay level.
	bays := tiers + 1
	bayH := (y1 - y0) / float64(bays)
	strutR := 0.065
	for b := 0; b < bays; b++ {
		by0 := y0 + float64(b)*bayH
		by1 := by0 + bayH

		// Perimeter horizontal beams at top of each bay.
		ms.steelDark.addIBeamHorizontalX(cx-hx, cx+hx, by1, cz-hz, 0.24, 0.20, 0.04)
		ms.steelDark.addIBeamHorizontalX(cx-hx, cx+hx, by1, cz+hz, 0.24, 0.20, 0.04)
		ms.steelDark.addIBeamHorizontalZ(cx-hx, by1, cz-hz, cz+hz, 0.24, 0.20, 0.04)
		ms.steelDark.addIBeamHorizontalZ(cx+hx, by1, cz-hz, cz+hz, 0.24, 0.20, 0.04)

		// Outer face diagonal X-bracing.
		outerX := cx + side*hx
		ms.steelDark.addCylinderAxis([3]float64{outerX, by0 + 0.2, cz - hz}, [3]float64{outerX, by1 - 0.1, cz + hz}, strutR, strutR, 8, true, true)
		ms.steelDark.addCylinderAxis([3]float64{outerX, by0 + 0.2, cz + hz}, [3]float64{outerX, by1 - 0.1, cz - hz}, strutR, strutR, 8, true, true)

		// Front and rear narrow-face diagonal struts.
		ms.steelDark.addCylinderAxis([3]float64{cx - hx, by0 + 0.2, cz - hz}, [3]float64{cx + hx, by1 - 0.1, cz - hz}, strutR*0.85, strutR*0.85, 8, true, true)
		ms.steelDark.addCylinderAxis([3]float64{cx + hx, by0 + 0.2, cz + hz}, [3]float64{cx - hx, by1 - 0.1, cz + hz}, strutR*0.85, strutR*0.85, 8, true, true)
	}

	// Vertical access ladder on the front face of each tower.
	ms.hazardYellow.addLadder(cx, y0+0.15, y1-0.2, cz+hz+0.14, 0.52, 1)

	// Tower-top beacon housing and amber strobe.
	ms.steelDark.addBox(cx, y1+0.25, cz+hz*0.7, 0.45, 0.35, 0.45)
	ms.lightAmber.addCylinder(cx, y1+0.42, cz+hz*0.7, 0.14, 0.12, 0.26, 12, true, true)
}

func mmcbBuildRearBulkhead(W, rearZ, y0, y1 float64, tiers int, ms *mmcbMeshSet) {
	// Two heavy rear spine columns flanking the center bay.
	colX := W * 0.22
	for _, s := range []float64{-1, 1} {
		ms.steelDark.addIBeamVertical(s*colX, y0, y1, rearZ, 0.36, 0.36, 0.06)
		// Copper power conduit riser alongside each spine column.
		ms.copper.addCylinder(s*(colX+0.32), y0+0.2, rearZ+0.22, 0.08, 0.08, y1-y0-0.4, 10, true, true)
		ms.copper.addCylinder(s*(colX+0.52), y0+0.2, rearZ+0.22, 0.055, 0.055, y1-y0-0.4, 10, true, true)
	}
	// Rear horizontal tie girders and armor service panels.
	spanW := colX * 2.0
	for t := 1; t <= tiers; t++ {
		ty := y0 + (y1-y0)*float64(t)/float64(tiers+1)
		ms.steelDark.addIBeamHorizontalX(-colX, colX, ty, rearZ, 0.32, 0.28, 0.05)
		ms.steelDeck.addBox(0, ty-0.55, rearZ-0.12, spanW*0.84, 0.85, 0.14)
		// Status light bar on each bulkhead panel.
		ms.lightCyan.addBox(0, ty-0.15, rearZ+0.02, spanW*0.42, 0.07, 0.05)
	}
	// Hydraulic manifold tank at lower rear center.
	ms.accentRed.addCylinder(-0.55, y0+0.2, rearZ+0.55, 0.32, 0.32, 1.9, 14, true, true)
	ms.accentRed.addCylinder(0.55, y0+0.2, rearZ+0.55, 0.32, 0.32, 1.9, 14, true, true)
	ms.titanium.addBox(0, y0+1.15, rearZ+0.55, 1.6, 0.22, 0.35)
}

func mmcbBuildServiceCatwalks(W, D, y0, y1, towerX, towerW, towerD, towerZ, rearZ float64, tiers int, ms *mmcbMeshSet) {
	catW := 1.25
	railH := 1.05
	for t := 1; t <= tiers; t++ {
		ty := y0 + (y1-y0)*float64(t)/float64(tiers+1)

		// Rear catwalk spanning between the two towers.
		rearSpanW := (towerX - towerW*0.5) * 2.0
		rearCatZ := rearZ + catW*0.5 + 0.25
		ms.steelDeck.addBox(0, ty, rearCatZ, rearSpanW, 0.10, catW)
		ms.steelDark.addBox(0, ty-0.10, rearCatZ, rearSpanW, 0.12, catW-0.16)
		// Front safety handrail on rear catwalk.
		mmcbAddHandrailRun(
			[3]float64{-rearSpanW*0.5 + 0.1, ty + 0.05, rearCatZ + catW*0.5 - 0.05},
			[3]float64{rearSpanW*0.5 - 0.1, ty + 0.05, rearCatZ + catW*0.5 - 0.05},
			railH, 6, ms.hazardYellow, ms.steelDark,
		)

		// Left and right cantilevered service catwalks projecting inward from the towers.
		for _, side := range []float64{-1, 1} {
			innerEdge := side * (towerX - towerW*0.5)
			platX := innerEdge - side*(catW*0.5)
			platLen := towerD * 0.92
			ms.steelDeck.addBox(platX, ty, towerZ, catW, 0.10, platLen)
			// Under-deck angled gusset brackets back to the tower.
			for _, gz := range []float64{-0.38, 0, 0.38} {
				bz := towerZ + gz*platLen
				ms.steelDark.addCylinderAxis(
					[3]float64{innerEdge, ty - 0.75, bz},
					[3]float64{platX - side*(catW*0.35), ty - 0.06, bz},
					0.06, 0.06, 8, true, true,
				)
			}
			// Inner edge safety handrail facing the mech.
			railX := platX - side*(catW*0.5-0.05)
			mmcbAddHandrailRun(
				[3]float64{railX, ty + 0.05, towerZ - platLen*0.48},
				[3]float64{railX, ty + 0.05, towerZ + platLen*0.48},
				railH, 5, ms.hazardYellow, ms.steelDark,
			)
			// Front end handrail closing the catwalk tip.
			mmcbAddHandrailRun(
				[3]float64{railX, ty + 0.05, towerZ + platLen*0.48},
				[3]float64{innerEdge, ty + 0.05, towerZ + platLen*0.48},
				railH, 2, ms.hazardYellow, ms.steelDark,
			)
		}
	}
}

func mmcbBuildShoulderClamp(anchorX, anchorY, anchorZ, side, reach float64, ms *mmcbMeshSet) {
	inward := -side
	// Heavy mounting turret plate on the tower inner face.
	ms.steelDark.addBox(anchorX+inward*0.18, anchorY, anchorZ, 0.38, 1.35, 1.45)
	// Upper and lower hydraulic actuator barrels (yellow) + brushed titanium piston rods.
	for _, dy := range []float64{-0.32, 0.32} {
		p0 := [3]float64{anchorX + inward*0.35, anchorY + dy, anchorZ}
		pMid := [3]float64{anchorX + inward*(0.35+reach*0.55), anchorY + dy*0.7, anchorZ}
		p1 := [3]float64{anchorX + inward*(0.35+reach), anchorY + dy*0.45, anchorZ}
		ms.hazardYellow.addCylinderAxis(p0, pMid, 0.14, 0.14, 12, true, true)
		ms.titanium.addCylinderAxis(pMid, p1, 0.085, 0.085, 12, true, true)
	}
	// Articulated C-shaped shoulder restraint yoke & rubber contact pads.
	yokeX := anchorX + inward*(0.35+reach)
	ms.titanium.addBox(yokeX, anchorY, anchorZ, 0.32, 1.05, 1.30)
	for _, dz := range []float64{-0.58, 0.58} {
		ms.titanium.addBox(yokeX+inward*0.42, anchorY, anchorZ+dz, 0.65, 0.85, 0.24)
		ms.rubberDark.addBox(yokeX+inward*0.48, anchorY, anchorZ+dz*0.78, 0.52, 0.72, 0.12)
	}
	ms.rubberDark.addBox(yokeX+inward*0.20, anchorY, anchorZ, 0.12, 0.88, 0.96)
	// Clamp lock status LED.
	ms.lightAmber.addBox(yokeX, anchorY+0.58, anchorZ, 0.18, 0.10, 0.45)
}

func mmcbBuildOverheadCrane(W, D, yTop, H, towerX, towerD, towerZ, trolleyFrac, hookDrop float64, ms *mmcbMeshSet) {
	// Longitudinal runway rails atop both towers.
	runwayLen := math.Min(D-0.8, towerD+2.6)
	for _, side := range []float64{-1, 1} {
		ms.steelDark.addIBeamHorizontalZ(side*towerX, yTop+0.25, towerZ-runwayLen*0.5, towerZ+runwayLen*0.5, 0.44, 0.38, 0.06)
		ms.titanium.addBox(side*towerX, yTop+0.50, towerZ, 0.16, 0.08, runwayLen)
	}

	// Twin yellow overhead bridge crane girders spanning across X.
	bridgeZ := towerZ + 0.35
	bridgeY := math.Min(H-0.45, yTop+0.92)
	spanW := towerX*2.0 + 1.2
	for _, dz := range []float64{-0.65, 0.65} {
		ms.hazardYellow.addIBeamHorizontalX(-spanW*0.5, spanW*0.5, bridgeY, bridgeZ+dz, 0.62, 0.36, 0.07)
	}
	// End-truck bogies riding on the runway rails.
	for _, side := range []float64{-1, 1} {
		ms.steelDark.addBox(side*towerX, yTop+0.68, bridgeZ, 0.68, 0.42, 2.2)
	}

	// Wheeled hoist trolley & winch drum positioned by seed.
	trolleyX := (-towerX + 2.0) + trolleyFrac*(towerX*2.0-4.0)
	ms.steelDark.addBox(trolleyX, bridgeY+0.35, bridgeZ, 1.55, 0.48, 1.55)
	ms.titanium.addCylinderAxis(
		[3]float64{trolleyX - 0.55, bridgeY + 0.55, bridgeZ},
		[3]float64{trolleyX + 0.55, bridgeY + 0.55, bridgeZ},
		0.28, 0.28, 14, true, true,
	)

	// Dual hoist steel cables descending to heavy pulley block and hook.
	hookY := math.Max(4.0, bridgeY-hookDrop)
	for _, dx := range []float64{-0.22, 0.22} {
		ms.titanium.addCylinderAxis(
			[3]float64{trolleyX + dx, bridgeY + 0.25, bridgeZ},
			[3]float64{trolleyX + dx, hookY + 0.35, bridgeZ},
			0.032, 0.032, 8, true, true,
		)
	}
	ms.hazardYellow.addBox(trolleyX, hookY+0.25, bridgeZ, 0.72, 0.52, 0.42)
	ms.steelDark.addBox(trolleyX, hookY-0.18, bridgeZ, 0.22, 0.36, 0.20)
	ms.steelDark.addBox(trolleyX+0.12, hookY-0.42, bridgeZ, 0.44, 0.16, 0.18)

	// Overhead floodlight banks mounted along the front & rear of the crane bridge.
	lightCount := 4
	for i := 0; i < lightCount; i++ {
		lx := -towerX*0.72 + (towerX*1.44)*float64(i)/float64(lightCount-1)
		for _, dz := range []float64{-0.92, 0.92} {
			tilt := -0.35
			if dz < 0 {
				tilt = 0.35
			}
			ms.steelDark.addRotatedBox(lx, bridgeY-0.38, bridgeZ+dz, 0.95, 0.22, 0.38, tilt, 0, 0)
			ms.lightFlood.addRotatedBox(lx, bridgeY-0.46, bridgeZ+dz*0.95, 0.82, 0.08, 0.28, tilt, 0, 0)
		}
	}
}

func mmcbBuildPowerConduitBundle(x0, y0, z0, x1, y1, z1 float64, ms *mmcbMeshSet) {
	// Sweeping heavy rubber & copper umbilical cables draping from rear manifold toward center bay.
	ptsA := [][3]float64{
		{x0, y0 + 0.4, z0},
		{x0, y0 + 1.8, z0 + 0.3},
		{(x0 + x1) * 0.5, (y0+y1)*0.5 - 0.6, (z0+z1)*0.5 + 0.4},
		{x1, y1 - 0.3, z1},
		{x1, y1, z1 + 0.35},
	}
	ms.rubberDark.addCurveTube(ptsA, 0.10, 10)

	ptsB := [][3]float64{
		{x0 + 0.22, y0 + 0.4, z0},
		{x0 + 0.22, y0 + 1.6, z0 + 0.45},
		{(x0+x1)*0.5 + 0.18, (y0+y1)*0.5 - 0.85, (z0+z1)*0.5 + 0.55},
		{x1 + 0.18, y1 - 0.45, z1},
		{x1 + 0.18, y1 - 0.1, z1 + 0.35},
	}
	ms.copper.addCurveTube(ptsB, 0.065, 10)
}

// ---------------------------------------------------------------------------
// Style 2: DropDock (Orbital Combat Launch Cradle)
// ---------------------------------------------------------------------------

func mmcbBuildDropDockBay(opts mmcbOptions, rng *mmcbRNG, ms *mmcbMeshSet) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckH := 0.65

	// 1. Reinforced beveled launch deck with warning chevron perimeter & central exhaust grate.
	mmcbBuildLaunchDeck(W, D, deckH, ms)

	// 2. Inclined steel restraining harness / launch gantry frame angled backward.
	tiltRad := 0.20 + rng.float64()*0.06 // ~11.5 to 15 degrees
	mmcbBuildInclinedHarness(W, D, deckH, H, tiltRad, ms)

	// 3. Hydraulic blast deflectors at the rear of the launch deck.
	deflectorAngle := 0.58 + rng.float64()*0.14
	mmcbBuildBlastDeflectors(W, D, deckH, deflectorAngle, ms)

	// 4. Umbilical power/coolant cable booms flanking the launch cradle.
	for _, side := range []float64{-1, 1} {
		mmcbBuildUmbilicalBoom(side*(W*0.36), deckH, -D*0.06, H*0.64, side, W*0.24, ms)
	}

	// 5. Four corner status beacon pylons with armored housings & emissive beacons.
	px := W*0.5 - 0.85
	pz := D*0.5 - 0.85
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmcbBuildBeaconPylon(sx*px, deckH, sz*pz, math.Min(H*0.32, 4.6), sx, sz, ms)
		}
	}
}

func mmcbBuildLaunchDeck(W, D, deckH float64, ms *mmcbMeshSet) {
	// Tapered armored pedestal base.
	ms.steelDark.addTrapezoid(0, 0, 0, W, D, W-0.7, D-0.7, deckH)
	// Upper launch deck surface.
	ms.steelDeck.addBox(0, deckH+0.04, 0, W-0.9, 0.08, D-0.9)

	// Central recessed thruster exhaust grate with transverse steel louvers.
	grateW := W * 0.44
	grateD := D * 0.46
	ms.rubberDark.addBox(0, deckH+0.06, 0.2, grateW, 0.06, grateD)
	louvers := 9
	for i := 0; i < louvers; i++ {
		lz := 0.2 - grateD*0.44 + grateD*0.88*float64(i)/float64(louvers-1)
		ms.steelDark.addBox(0, deckH+0.10, lz, grateW-0.16, 0.06, 0.16)
	}

	// Warning chevron perimeter blocks around the launch deck.
	chevCount := 12
	cw := (W - 1.4) / float64(chevCount)
	for i := 0; i < chevCount; i++ {
		cx := -W*0.5 + 0.7 + (float64(i)+0.5)*cw
		sub := ms.hazardYellow
		if i%2 == 1 {
			sub = ms.steelDark
		}
		sub.addBox(cx, deckH+0.10, D*0.5-0.55, cw*0.82, 0.08, 0.38)
		sub.addBox(cx, deckH+0.10, -D*0.5+0.55, cw*0.82, 0.08, 0.38)
	}

	// Magnetic foot lock-down clamps flanking the exhaust grate.
	clampX := grateW*0.5 + 0.45
	for _, side := range []float64{-1, 1} {
		ms.titanium.addBox(side*clampX, deckH+0.26, 0.2, 0.65, 0.42, 2.2)
		ms.hazardYellow.addBox(side*(clampX+0.25), deckH+0.48, 0.2, 0.24, 0.14, 1.9)
		ms.lightCyan.addBox(side*(clampX-0.34), deckH+0.26, 0.2, 0.06, 0.12, 1.8)
	}
}

func mmcbBuildInclinedHarness(W, D, deckH, H, tiltRad float64, ms *mmcbMeshSet) {
	// Twin inclined spine towers rising from behind center and leaning backward.
	spineLen := (H - deckH - 0.6) / math.Cos(tiltRad)
	spineSep := math.Min(W*0.30, 3.8)
	baseZ := -D * 0.12

	cosT, sinT := math.Cos(tiltRad), math.Sin(tiltRad)
	pointAlong := func(x, s, perpZ float64) [3]float64 {
		return [3]float64{
			x,
			deckH + s*cosT + perpZ*sinT,
			baseZ - s*sinT + perpZ*cosT,
		}
	}

	for _, side := range []float64{-1, 1} {
		sx := side * spineSep * 0.5
		// Heavy pivot trunnion base.
		ms.steelDark.addBox(sx, deckH+0.55, baseZ, 1.15, 1.10, 1.45)
		ms.titanium.addCylinderAxis(
			[3]float64{sx - 0.65, deckH + 0.65, baseZ},
			[3]float64{sx + 0.65, deckH + 0.65, baseZ},
			0.24, 0.24, 12, true, true,
		)

		// Dual parallel spine rails (front & rear chords) with lattice cross-struts.
		pFront0 := pointAlong(sx, 0.3, 0.35)
		pFront1 := pointAlong(sx, spineLen, 0.35)
		pBack0 := pointAlong(sx, 0.3, -0.45)
		pBack1 := pointAlong(sx, spineLen, -0.45)
		ms.steelDark.addCylinderAxis(pFront0, pFront1, 0.22, 0.18, 10, true, true)
		ms.steelDark.addCylinderAxis(pBack0, pBack1, 0.22, 0.18, 10, true, true)

		rungs := 8
		for i := 0; i < rungs; i++ {
			s0 := 0.5 + (spineLen-0.8)*float64(i)/float64(rungs)
			s1 := 0.5 + (spineLen-0.8)*float64(i+1)/float64(rungs)
			ms.steelDark.addCylinderAxis(pointAlong(sx, s0, 0.35), pointAlong(sx, s0, -0.45), 0.10, 0.10, 8, true, true)
			ms.steelDark.addCylinderAxis(pointAlong(sx, s0, 0.35), pointAlong(sx, s1, -0.45), 0.07, 0.07, 8, true, true)
		}
	}

	// Horizontal cross-bars linking the two inclined spines + dorsal retention yokes.
	for _, frac := range []float64{0.28, 0.54, 0.78, 0.96} {
		s := spineLen * frac
		pL := pointAlong(-spineSep*0.5, s, 0.0)
		pR := pointAlong(spineSep*0.5, s, 0.0)
		ms.steelDark.addCylinderAxis(pL, pR, 0.20, 0.20, 10, true, true)

		if frac > 0.4 && frac < 0.9 {
			// Yellow & titanium chest/shoulder restraining yoke arms projecting forward.
			mid := pointAlong(0, s, 0.55)
			ms.hazardYellow.addRotatedBox(mid[0], mid[1], mid[2], spineSep*0.92, 0.42, 0.48, -tiltRad, 0, 0)
			for _, side := range []float64{-1, 1} {
				armP := pointAlong(side*spineSep*0.44, s, 1.35)
				ms.titanium.addRotatedBox(armP[0], armP[1], armP[2], 0.34, 0.38, 1.65, -tiltRad, 0, 0)
				padP := pointAlong(side*spineSep*0.36, s, 1.85)
				ms.rubberDark.addRotatedBox(padP[0], padP[1], padP[2], 0.18, 0.46, 0.72, -tiltRad, 0, 0)
			}
		}
	}

	// Top launch gantry crown floodlight bar.
	topP := pointAlong(0, spineLen, 0.65)
	ms.steelDark.addRotatedBox(topP[0], topP[1], topP[2], spineSep+1.6, 0.45, 0.75, -tiltRad, 0, 0)
	ms.lightFlood.addRotatedBox(topP[0], topP[1]-0.24, topP[2]+0.15, spineSep+1.0, 0.12, 0.42, -tiltRad, 0, 0)
	for _, side := range []float64{-1, 1} {
		bP := pointAlong(side*(spineSep*0.5+0.65), spineLen+0.25, 0.0)
		ms.lightAmber.addCylinder(bP[0], bP[1], bP[2], 0.16, 0.14, 0.32, 12, true, true)
	}
}

func mmcbBuildBlastDeflectors(W, D, deckH, angle float64, ms *mmcbMeshSet) {
	// Angled heat-shield blast deflector plates at the rear of the launch deck.
	panelW := W * 0.24
	panelH := 2.6
	rearZ := -D*0.5 + 1.45
	for _, ox := range []float64{-panelW * 1.15, 0, panelW * 1.15} {
		cy := deckH + math.Sin(angle)*panelH*0.5 + 0.15
		cz := rearZ
		ms.steelDark.addRotatedBox(ox, cy, cz, panelW-0.18, panelH, 0.24, -angle, 0, 0)
		// Armored heat-dissipation ribs on deflector face.
		for _, rx := range []float64{-0.32, 0, 0.32} {
			ms.titanium.addRotatedBox(ox+rx*panelW, cy+0.06, cz+0.12, 0.12, panelH*0.86, 0.10, -angle, 0, 0)
		}
		// Rear hydraulic actuator cylinder & piston supporting the blast shield.
		pBase := [3]float64{ox, deckH + 0.15, cz - 0.95}
		pMid := [3]float64{ox, deckH + 0.85, cz - 0.55}
		pTop := [3]float64{ox, cy + 0.45, cz - 0.18}
		ms.hazardYellow.addCylinderAxis(pBase, pMid, 0.14, 0.14, 10, true, true)
		ms.titanium.addCylinderAxis(pMid, pTop, 0.085, 0.085, 10, true, true)
	}
}

func mmcbBuildUmbilicalBoom(baseX, deckH, baseZ, boomH, side, reach float64, ms *mmcbMeshSet) {
	inward := -side
	// Vertical supply mast with base cabinet.
	ms.steelDark.addBox(baseX, deckH+0.75, baseZ, 1.1, 1.5, 1.1)
	ms.steelDark.addIBeamVertical(baseX, deckH+1.5, deckH+boomH, baseZ, 0.36, 0.36, 0.06)

	// Articulated upper swing boom projecting inward toward the mech torso.
	pivotY := deckH + boomH - 0.4
	tipX := baseX + inward*reach
	tipY := pivotY - 0.35
	ms.hazardYellow.addCylinderAxis(
		[3]float64{baseX, pivotY, baseZ},
		[3]float64{tipX, tipY, baseZ + 0.45},
		0.14, 0.11, 10, true, true,
	)
	// Quick-disconnect coupler head.
	ms.titanium.addBox(tipX, tipY, baseZ+0.45, 0.42, 0.52, 0.52)
	ms.accentRed.addBox(tipX+inward*0.24, tipY, baseZ+0.45, 0.14, 0.38, 0.38)

	// Bundled copper power conduits & dark rubber coolant hoses looping along the boom.
	ptsCopper := [][3]float64{
		{baseX + inward*0.35, deckH + 1.2, baseZ + 0.35},
		{baseX + inward*0.45, pivotY - 1.2, baseZ + 0.42},
		{baseX + inward*(reach*0.45), pivotY - 0.95, baseZ + 0.48},
		{tipX, tipY - 0.22, baseZ + 0.48},
	}
	ms.copper.addCurveTube(ptsCopper, 0.075, 10)

	ptsRubber := [][3]float64{
		{baseX + inward*0.35, deckH + 1.2, baseZ - 0.25},
		{baseX + inward*0.50, pivotY - 1.5, baseZ - 0.10},
		{baseX + inward*(reach*0.52), pivotY - 1.15, baseZ + 0.22},
		{tipX, tipY - 0.10, baseZ + 0.35},
	}
	ms.rubberDark.addCurveTube(ptsRubber, 0.095, 10)
}

func mmcbBuildBeaconPylon(cx, deckH, cz, h, sx, sz float64, ms *mmcbMeshSet) {
	// Tapered armored beacon pylon.
	ms.steelDark.addTrapezoid(cx, deckH, cz, 0.95, 0.95, 0.55, 0.55, h*0.75)
	// Yellow warning collar.
	ms.hazardYellow.addBox(cx, deckH+h*0.78, cz, 0.64, 0.28, 0.64)
	// Emissive stacked status beacons (cyan lower ring + amber top strobe).
	ms.lightCyan.addCylinder(cx, deckH+h*0.84, cz, 0.22, 0.22, 0.22, 12, true, true)
	ms.steelDark.addBox(cx, deckH+h*0.92, cz, 0.56, 0.10, 0.56)
	ms.lightAmber.addCylinder(cx, deckH+h*0.95, cz, 0.18, 0.15, 0.32, 12, true, true)

	// Inward-facing tactical floodlight mounted mid-pylon.
	inX := -sx * 0.32
	inZ := -sz * 0.32
	ms.steelDark.addBox(cx+inX, deckH+h*0.58, cz+inZ, 0.38, 0.32, 0.38)
	ms.lightFlood.addBox(cx+inX*1.35, deckH+h*0.58, cz+inZ*1.35, 0.22, 0.22, 0.22)
}

// ---------------------------------------------------------------------------
// Style 3: Repair (Industrial Mech Overhaul Bay)
// ---------------------------------------------------------------------------

func mmcbBuildRepairBay(opts mmcbOptions, rng *mmcbRNG, ms *mmcbMeshSet) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckH := 0.35

	// 1. Heavy repair bay floor slab with service pit grate & perimeter striping.
	mmcbBuildFloorPad(W, D, deckH, ms)

	// 2. Overhead portal gantry truss arch spanning the bay with high-bay floodlights.
	mmcbBuildRepairPortalGantry(W, D, deckH, H, opts.Tiers, ms)

	// 3. Twin articulated robotic welding arms flanking the central work zone.
	armX := W * 0.30
	armZ := 0.2
	for _, side := range []float64{-1, 1} {
		yaw := (rng.float64() - 0.5) * 0.35
		reachScale := 0.85 + rng.float64()*0.25
		mmcbBuildRoboticWeldingArm(side*armX, deckH, armZ, side, yaw, math.Min(H*0.42, 5.2)*reachScale, ms)
	}

	// 4. Ammo/armor hoist rack on the left-rear side of the bay.
	mmcbBuildArmorAmmoRack(-W*0.33, deckH, -D*0.28, math.Min(H*0.44, 5.4), ms)

	// 5. Rolling industrial tool chest & workbench on the right-front side.
	chestShift := (rng.float64() - 0.5) * 0.8
	mmcbBuildRollingToolChest(W*0.33, deckH, D*0.24+chestShift, ms)

	// 6. Multi-screen diagnostic console station on the right-rear side.
	mmcbBuildDiagnosticConsole(W*0.30, deckH, -D*0.26, ms)
}

func mmcbBuildRepairPortalGantry(W, D, deckH, H float64, tiers int, ms *mmcbMeshSet) {
	// Two portal arch frames (front-mid and rear-mid) connected by longitudinal trusses.
	colX := W*0.5 - 0.65
	zPos := []float64{-D * 0.34, D * 0.26}
	beamY := H - 0.85

	for _, pz := range zPos {
		for _, side := range []float64{-1, 1} {
			ms.steelDark.addIBeamVertical(side*colX, deckH, beamY, pz, 0.42, 0.42, 0.07)
			// Diagonal knee brace from column to overhead beam.
			ms.hazardYellow.addCylinderAxis(
				[3]float64{side * colX, beamY - 2.0, pz},
				[3]float64{side * (colX - 2.0), beamY, pz},
				0.11, 0.11, 8, true, true,
			)
		}
		// Overhead truss beam spanning X.
		ms.steelDark.addIBeamHorizontalX(-colX-0.3, colX+0.3, beamY, pz, 0.56, 0.40, 0.07)
		ms.hazardYellow.addBox(0, beamY+0.36, pz, colX*2.0, 0.16, 0.32)

		// Industrial high-bay floodlight fixtures along the overhead beam.
		lights := 4
		for i := 0; i < lights; i++ {
			lx := -colX*0.68 + colX*1.36*float64(i)/float64(lights-1)
			ms.steelDark.addTrapezoid(lx, beamY-0.55, pz, 0.85, 0.55, 0.45, 0.35, 0.32)
			ms.lightFlood.addBox(lx, beamY-0.58, pz, 0.72, 0.08, 0.44)
		}
	}

	// Longitudinal roof tie beams and side maintenance catwalk gallery.
	for _, side := range []float64{-1, 1} {
		ms.steelDark.addIBeamHorizontalZ(side*colX, beamY, zPos[0], zPos[1], 0.46, 0.36, 0.06)
		// Amber overhead safety strobes at the portal corners.
		ms.lightAmber.addCylinder(side*colX, beamY+0.46, zPos[1], 0.16, 0.14, 0.28, 12, true, true)
	}

	// Elevated rear catwalk bridge spanning between the rear portal columns.
	catTiers := tiers
	if catTiers > 2 {
		catTiers = 2
	}
	for t := 1; t <= catTiers; t++ {
		ty := deckH + (beamY-deckH)*float64(t)/float64(catTiers+1)
		ms.steelDeck.addBox(0, ty, zPos[0], colX*2.0-0.6, 0.12, 1.35)
		mmcbAddHandrailRun(
			[3]float64{-colX + 0.4, ty + 0.06, zPos[0] + 0.62},
			[3]float64{colX - 0.4, ty + 0.06, zPos[0] + 0.62},
			1.05, 6, ms.hazardYellow, ms.steelDark,
		)
	}
	// Access ladder on left rear column.
	ms.hazardYellow.addLadder(-colX, deckH+0.15, beamY-0.6, zPos[0]+0.38, 0.50, 1)
}

func mmcbBuildRoboticWeldingArm(baseX, deckH, baseZ, side, yaw, scaleH float64, ms *mmcbMeshSet) {
	inward := -side
	// Heavy circular pedestal base & rotating turret housing.
	ms.steelDark.addCylinder(baseX, deckH, baseZ, 0.85, 0.72, 0.45, 16, true, true)
	ms.hazardYellow.addCylinder(baseX, deckH+0.45, baseZ, 0.64, 0.58, 0.55, 16, true, true)
	ms.titanium.addCylinder(baseX, deckH+1.00, baseZ, 0.42, 0.42, 0.28, 14, true, true)

	// Joint positions computed from arm scale and seed yaw.
	pShoulder := [3]float64{baseX, deckH + 1.25, baseZ}
	boomLen := scaleH * 0.52
	foreLen := scaleH * 0.44

	dirX := inward * math.Cos(yaw)
	dirZ := math.Sin(yaw)

	pElbow := [3]float64{
		pShoulder[0] + dirX*boomLen*0.38,
		pShoulder[1] + boomLen*0.92,
		pShoulder[2] + dirZ*boomLen*0.38,
	}
	pWrist := [3]float64{
		pElbow[0] + dirX*foreLen*0.88,
		pElbow[1] - foreLen*0.26,
		pElbow[2] + dirZ*foreLen*0.88,
	}
	pTip := [3]float64{
		pWrist[0] + dirX*0.65,
		pWrist[1] - 0.22,
		pWrist[2] + dirZ*0.65,
	}

	// Lower boom arm (twin parallel yellow struts + hydraulic piston).
	ms.hazardYellow.addCylinderAxis(pShoulder, pElbow, 0.18, 0.15, 12, true, true)
	pPist0 := [3]float64{pShoulder[0] - dirX*0.32, pShoulder[1] + 0.15, pShoulder[2]}
	pPist1 := [3]float64{(pShoulder[0]+pElbow[0])*0.5 - dirX*0.18, (pShoulder[1] + pElbow[1]) * 0.5, (pShoulder[2] + pElbow[2]) * 0.5}
	ms.titanium.addCylinderAxis(pPist0, pPist1, 0.075, 0.075, 10, true, true)

	// Elbow joint drum.
	ms.steelDark.addCylinder(pElbow[0], pElbow[1]-0.24, pElbow[2], 0.28, 0.28, 0.48, 14, true, true)
	ms.titanium.addCylinder(pElbow[0], pElbow[1]-0.30, pElbow[2], 0.16, 0.16, 0.60, 12, true, true)

	// Upper forearm segment + copper welding power cable.
	ms.steelDark.addCylinderAxis(pElbow, pWrist, 0.14, 0.11, 12, true, true)
	cablePts := [][3]float64{
		{pShoulder[0], pShoulder[1] + 0.2, pShoulder[2] + 0.26},
		{pElbow[0], pElbow[1] + 0.32, pElbow[2] + 0.22},
		{pWrist[0], pWrist[1] + 0.18, pWrist[2] + 0.14},
	}
	ms.copper.addCurveTube(cablePts, 0.045, 8)

	// Wrist gimbal & glowing plasma/welding torch nozzle.
	ms.titanium.addBox(pWrist[0], pWrist[1], pWrist[2], 0.34, 0.32, 0.34)
	ms.steelDark.addCylinderAxis(pWrist, pTip, 0.08, 0.04, 10, true, true)
	ms.lightAmber.addCylinderAxis(
		[3]float64{pTip[0] - dirX*0.08, pTip[1] + 0.03, pTip[2] - dirZ*0.08},
		[3]float64{pTip[0] + dirX*0.14, pTip[1] - 0.05, pTip[2] + dirZ*0.14},
		0.055, 0.025, 10, true, true,
	)
}

func mmcbBuildArmorAmmoRack(cx, deckH, cz, h float64, ms *mmcbMeshSet) {
	rw, rd := 3.0, 1.4
	// 4 vertical steel rack posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.steelDark.addBox(cx+sx*rw*0.48, deckH+h*0.5, cz+sz*rd*0.46, 0.16, h, 0.16)
		}
	}
	// Three shelf levels with spare titanium armor plates & red ordnance crates.
	levels := []float64{0.25, 0.55, 0.85}
	for idx, frac := range levels {
		sy := deckH + h*frac
		ms.hazardYellow.addBox(cx, sy, cz, rw, 0.12, rd)
		if idx == 0 {
			// Lower shelf: heavy red ordnance / ammo crates.
			for _, ox := range []float64{-0.85, 0.0, 0.85} {
				ms.accentRed.addBox(cx+ox, sy+0.42, cz, 0.72, 0.72, 0.92)
				ms.titanium.addBox(cx+ox, sy+0.42, cz+0.47, 0.42, 0.16, 0.06)
			}
		} else if idx == 1 {
			// Middle shelf: spare brushed titanium mech armor plates leaning upright.
			for _, ox := range []float64{-0.95, -0.32, 0.32, 0.95} {
				ms.titanium.addRotatedBox(cx+ox, sy+0.58, cz, 0.52, 1.05, 0.18, 0.14, 0, 0)
			}
		} else {
			// Upper shelf: cylindrical missile pods / coolant canisters.
			for _, ox := range []float64{-0.85, 0.0, 0.85} {
				ms.steelDeck.addCylinderAxis(
					[3]float64{cx + ox, sy + 0.34, cz - 0.48},
					[3]float64{cx + ox, sy + 0.34, cz + 0.48},
					0.24, 0.24, 12, true, true,
				)
				ms.accentRed.addCylinderAxis(
					[3]float64{cx + ox, sy + 0.34, cz + 0.48},
					[3]float64{cx + ox, sy + 0.34, cz + 0.64},
					0.24, 0.06, 12, true, true,
				)
			}
		}
	}
	// Mini jib hoist arm projecting from top of rack.
	ms.hazardYellow.addIBeamHorizontalZ(cx+rw*0.48, deckH+h-0.15, cz-0.2, cz+rd*1.2, 0.22, 0.18, 0.04)
	ms.titanium.addCylinderAxis(
		[3]float64{cx + rw*0.48, deckH + h - 0.25, cz + rd*1.05},
		[3]float64{cx + rw*0.48, deckH + h - 1.35, cz + rd*1.05},
		0.03, 0.03, 8, true, true,
	)
}

func mmcbBuildRollingToolChest(cx, deckH, cz float64, ms *mmcbMeshSet) {
	cw, ch, cd := 1.65, 1.15, 0.78
	wheelR := 0.10
	// 4 rubber caster wheels.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.rubberDark.addCylinderAxis(
				[3]float64{cx + sx*(cw*0.42) - 0.05, deckH + wheelR, cz + sz*(cd*0.38)},
				[3]float64{cx + sx*(cw*0.42) + 0.05, deckH + wheelR, cz + sz*(cd*0.38)},
				wheelR, wheelR, 10, true, true,
			)
		}
	}
	// Red industrial steel cabinet body.
	bodyY := deckH + wheelR*2.0 + ch*0.5
	ms.accentRed.addBox(cx, bodyY, cz, cw, ch, cd)
	// Dark rubber work mat on top.
	ms.rubberDark.addBox(cx, bodyY+ch*0.5+0.025, cz, cw-0.06, 0.05, cd-0.06)
	// 5 brushed titanium drawer pulls on the front face.
	for i := 0; i < 5; i++ {
		dy := (bodyY - ch*0.38) + float64(i)*(ch*0.76/4.0)
		ms.titanium.addBox(cx, dy, cz+cd*0.5+0.025, cw*0.82, 0.055, 0.04)
	}
	// Side push handle.
	ms.titanium.addCylinderAxis(
		[3]float64{cx + cw*0.5 + 0.12, bodyY + ch*0.34, cz - cd*0.34},
		[3]float64{cx + cw*0.5 + 0.12, bodyY + ch*0.34, cz + cd*0.34},
		0.03, 0.03, 8, true, true,
	)
}

func mmcbBuildDiagnosticConsole(cx, deckH, cz float64, ms *mmcbMeshSet) {
	// Heavy steel pedestal & sloped telemetry console desk.
	ms.steelDark.addBox(cx, deckH+0.55, cz, 1.85, 1.10, 0.92)
	ms.steelDeck.addRotatedBox(cx, deckH+1.16, cz+0.12, 1.80, 0.12, 0.72, 0.28, 0, 0)
	// Keyboard / tactile control deck.
	ms.rubberDark.addRotatedBox(cx, deckH+1.23, cz+0.18, 1.15, 0.04, 0.36, 0.28, 0, 0)

	// Upper triple-monitor telemetry hood with emissive cyan displays.
	ms.steelDark.addBox(cx, deckH+1.72, cz-0.22, 1.92, 0.92, 0.34)
	for _, ox := range []float64{-0.58, 0.0, 0.58} {
		ms.lightCyan.addBox(cx+ox, deckH+1.72, cz-0.03, 0.48, 0.62, 0.05)
	}
	// Status indicator LEDs & armored cable conduit to floor.
	ms.lightAmber.addBox(cx+0.72, deckH+1.26, cz+0.24, 0.14, 0.06, 0.08)
	ms.copper.addCurveTube([][3]float64{
		{cx - 0.85, deckH + 0.35, cz - 0.42},
		{cx - 1.15, deckH + 0.14, cz - 0.65},
		{cx - 1.55, deckH + 0.08, cz - 0.85},
	}, 0.055, 8)
}

// ---------------------------------------------------------------------------
// Structural & low-level geometry helpers (prefix: mmcb)
// ---------------------------------------------------------------------------

type mmcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmcbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmcbSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64) {
	nn := mmcbNormalize(n)
	uLen := mmcbDist(p0, p1)
	vLen := mmcbDist(p0, p3)
	i0 := m.addVertex(p0[0], p0[1], p0[2], nn[0], nn[1], nn[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nn[0], nn[1], nn[2], uLen, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nn[0], nn[1], nn[2], uLen, vLen)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nn[0], nn[1], nn[2], 0, vLen)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mmcbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func (m *mmcbSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(p [3]float64) [3]float64 {
		q := mmcbRotateXYZ(p, rx, ry, rz)
		return [3]float64{q[0] + cx, q[1] + cy, q[2] + cz}
	}
	xfN := func(n [3]float64) [3]float64 {
		return mmcbNormalize(mmcbRotateXYZ(n, rx, ry, rz))
	}

	faces := []struct {
		v [4][3]float64
		n [3]float64
	}{
		{[4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [3]float64{0, 0, 1}},
		{[4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [3]float64{0, 0, -1}},
		{[4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [3]float64{1, 0, 0}},
		{[4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [3]float64{-1, 0, 0}},
		{[4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [3]float64{0, 1, 0}},
		{[4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [3]float64{0, -1, 0}},
	}
	for _, f := range faces {
		m.addQuad(xf(f.v[0]), xf(f.v[1]), xf(f.v[2]), xf(f.v[3]), xfN(f.n))
	}
}

func (m *mmcbSubmesh) addTrapezoid(cx, y0, cz, w0, d0, w1, d1, h float64) {
	if h <= 0 || w0 <= 0 || d0 <= 0 || w1 <= 0 || d1 <= 0 {
		return
	}
	y1 := y0 + h
	b0 := [3]float64{cx - w0*0.5, y0, cz + d0*0.5}
	b1 := [3]float64{cx + w0*0.5, y0, cz + d0*0.5}
	b2 := [3]float64{cx + w0*0.5, y0, cz - d0*0.5}
	b3 := [3]float64{cx - w0*0.5, y0, cz - d0*0.5}

	t0 := [3]float64{cx - w1*0.5, y1, cz + d1*0.5}
	t1 := [3]float64{cx + w1*0.5, y1, cz + d1*0.5}
	t2 := [3]float64{cx + w1*0.5, y1, cz - d1*0.5}
	t3 := [3]float64{cx - w1*0.5, y1, cz - d1*0.5}

	m.addQuad(b0, b1, t1, t0, mmcbFaceNormal(b0, b1, t1))
	m.addQuad(b1, b2, t2, t1, mmcbFaceNormal(b1, b2, t2))
	m.addQuad(b2, b3, t3, t2, mmcbFaceNormal(b2, b3, t3))
	m.addQuad(b3, b0, t0, t3, mmcbFaceNormal(b3, b0, t0))
	m.addQuad(t0, t1, t2, t3, [3]float64{0, 1, 0})
	m.addQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
}

func (m *mmcbSubmesh) addCylinder(cx, y0, cz, r0, r1, h float64, segs int, capBot, capTop bool) {
	if h <= 0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	y1 := y0 + h
	slope := (r0 - r1) / h

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := mmcbNormalize([3]float64{c0, slope, s0})
		n1 := mmcbNormalize([3]float64{c1, slope, s1})

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(cx+c0*r0, y0, cz+s0*r0, n0[0], n0[1], n0[2], u0, 0)
		v1 := m.addVertex(cx+c1*r0, y0, cz+s1*r0, n1[0], n1[1], n1[2], u1, 0)
		v2 := m.addVertex(cx+c1*r1, y1, cz+s1*r1, n1[0], n1[1], n1[2], u1, h)
		v3 := m.addVertex(cx+c0*r1, y1, cz+s0*r1, n0[0], n0[1], n0[2], u0, h)
		m.indices = append(m.indices, v0, v2, v1, v0, v3, v2)
	}

	if capTop && r1 > 0 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+c*r1, y1, cz+s*r1, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[next], ring[i])
		}
	}

	if capBot && r0 > 0 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+c*r0, y0, cz+s*r0, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[i], ring[next])
		}
	}
}

func (m *mmcbSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mmcbSub(p1, p0)
	length := mmcbLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mmcbScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(mmcbDot(dir, up)) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := mmcbNormalize(mmcbCross(up, dir))
	vAxis := mmcbCross(dir, uAxis)
	slope := (r0 - r1) / length

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		radial := mmcbAdd(mmcbScale(uAxis, c), mmcbScale(vAxis, s))
		ring0[i] = mmcbAdd(p0, mmcbScale(radial, r0))
		ring1[i] = mmcbAdd(p1, mmcbScale(radial, r1))
		norms[i] = mmcbNormalize(mmcbAdd(radial, mmcbScale(dir, slope)))
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := m.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], norms[i][0], norms[i][1], norms[i][2], u0, 0)
		i1 := m.addVertex(ring0[next][0], ring0[next][1], ring0[next][2], norms[next][0], norms[next][1], norms[next][2], u1, 0)
		i2 := m.addVertex(ring1[next][0], ring1[next][1], ring1[next][2], norms[next][0], norms[next][1], norms[next][2], u1, length)
		i3 := m.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], norms[i][0], norms[i][1], norms[i][2], u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}
	if cap0 && r0 > 0 {
		n := mmcbScale(dir, -1)
		cIdx := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capRing[i] = m.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], n[0], n[1], n[2], 0, 0)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[next], capRing[i])
		}
	}
	if cap1 && r1 > 0 {
		n := dir
		cIdx := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capRing[i] = m.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], n[0], n[1], n[2], 0, 0)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[i], capRing[next])
		}
	}
}

func (m *mmcbSubmesh) addCurveTube(points [][3]float64, radius float64, segs int) {
	if len(points) < 2 || radius <= 0 || segs < 3 {
		return
	}
	for i := 0; i+1 < len(points); i++ {
		m.addCylinderAxis(points[i], points[i+1], radius, radius, segs, i == 0, i+1 == len(points)-1)
		if i > 0 {
			p := points[i]
			m.addBox(p[0], p[1], p[2], radius*1.85, radius*1.85, radius*1.85)
		}
	}
}

func (m *mmcbSubmesh) addIBeamVertical(cx, y0, y1, cz, w, d, t float64) {
	h := y1 - y0
	if h <= 0 {
		return
	}
	cy := 0.5 * (y0 + y1)
	m.addBox(cx, cy, cz-d*0.5+t*0.5, w, h, t)
	m.addBox(cx, cy, cz+d*0.5-t*0.5, w, h, t)
	m.addBox(cx, cy, cz, t, h, math.Max(0.01, d-2*t))
}

func (m *mmcbSubmesh) addIBeamHorizontalX(x0, x1, cy, cz, h, d, t float64) {
	l := x1 - x0
	if l <= 0 {
		return
	}
	cx := 0.5 * (x0 + x1)
	m.addBox(cx, cy+h*0.5-t*0.5, cz, l, t, d)
	m.addBox(cx, cy-h*0.5+t*0.5, cz, l, t, d)
	m.addBox(cx, cy, cz, l, math.Max(0.01, h-2*t), t)
}

func (m *mmcbSubmesh) addIBeamHorizontalZ(cx, cy, z0, z1, h, w, t float64) {
	l := z1 - z0
	if l <= 0 {
		return
	}
	cz := 0.5 * (z0 + z1)
	m.addBox(cx, cy+h*0.5-t*0.5, cz, w, t, l)
	m.addBox(cx, cy-h*0.5+t*0.5, cz, w, t, l)
	m.addBox(cx, cy, cz, t, math.Max(0.01, h-2*t), l)
}

func (m *mmcbSubmesh) addLadder(cx, y0, y1, cz, width, facingZ float64) {
	h := y1 - y0
	if h <= 0.4 {
		return
	}
	railR := 0.028
	m.addCylinder(cx-width*0.5, y0, cz, railR, railR, h, 8, true, true)
	m.addCylinder(cx+width*0.5, y0, cz, railR, railR, h, 8, true, true)
	rungs := int(h / 0.34)
	if rungs < 2 {
		rungs = 2
	}
	for i := 0; i < rungs; i++ {
		ry := y0 + 0.25 + float64(i)*(h-0.45)/float64(rungs-1)
		m.addCylinderAxis(
			[3]float64{cx - width*0.5, ry, cz + facingZ*0.01},
			[3]float64{cx + width*0.5, ry, cz + facingZ*0.01},
			0.02, 0.02, 6, true, true,
		)
	}
}

func mmcbAddHandrailRun(p0, p1 [3]float64, height float64, posts int, railSub, postSub *mmcbSubmesh) {
	if posts < 2 {
		posts = 2
	}
	// Top rail, mid rail, and toe kickboard.
	top0 := [3]float64{p0[0], p0[1] + height, p0[2]}
	top1 := [3]float64{p1[0], p1[1] + height, p1[2]}
	mid0 := [3]float64{p0[0], p0[1] + height*0.52, p0[2]}
	mid1 := [3]float64{p1[0], p1[1] + height*0.52, p1[2]}
	kick0 := [3]float64{p0[0], p0[1] + 0.08, p0[2]}
	kick1 := [3]float64{p1[0], p1[1] + 0.08, p1[2]}

	railSub.addCylinderAxis(top0, top1, 0.032, 0.032, 8, true, true)
	railSub.addCylinderAxis(mid0, mid1, 0.024, 0.024, 8, true, true)
	postSub.addCylinderAxis(kick0, kick1, 0.04, 0.04, 6, true, true)

	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := p0[0] + (p1[0]-p0[0])*t
		py := p0[1] + (p1[1]-p0[1])*t
		pz := p0[2] + (p1[2]-p0[2])*t
		postSub.addCylinder(px, py, pz, 0.028, 0.028, height, 8, true, true)
	}
}

func (m *mmcbSubmesh) translateY(dy float32) {
	for i := range m.positions {
		m.positions[i].Y += dy
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and I/O helpers (prefix: mmcb)
// ---------------------------------------------------------------------------

type mmcbRNG struct {
	state uint64
}

func mmcbNewRNG(seed int64) *mmcbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmcbRNG{state: s}
}

func (r *mmcbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmcbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mmcbAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mmcbSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmcbScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mmcbDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mmcbCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmcbLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mmcbDist(a, b [3]float64) float64 {
	return mmcbLen(mmcbSub(b, a))
}

func mmcbNormalize(a [3]float64) [3]float64 {
	l := mmcbLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mmcbFaceNormal(a, b, c [3]float64) [3]float64 {
	return mmcbNormalize(mmcbCross(mmcbSub(b, a), mmcbSub(c, a)))
}

func mmcbRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mmcbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmcbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmcbCleanZero(v[0]), mmcbCleanZero(v[1]), mmcbCleanZero(v[2])}
}

func mmcbVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: a}
}

func mmcbVec3Scaled(rgb [3]float64, gain float64) math3d.Vec3 {
	if gain <= 0 {
		return math3d.Vec3{}
	}
	return math3d.Vec3{X: float32(rgb[0] * gain), Y: float32(rgb[1] * gain), Z: float32(rgb[2] * gain)}
}

func mmcbMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mmcbSRGBToLinear(float64(r) / 255.0),
		mmcbSRGBToLinear(float64(g) / 255.0),
		mmcbSRGBToLinear(float64(b) / 255.0),
	}
}

func mmcbSRGBToLinear(c float64) float64 {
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

func mmcbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmechbay-*.tmp")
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
