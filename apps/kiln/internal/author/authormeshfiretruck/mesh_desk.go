package authormeshfiretruck

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mdskDefaultStyle  = "executive"
	mdskDefaultWidth  = 1.50
	mdskDefaultDepth  = 0.78
	mdskDefaultHeight = 0.76
	mdskDefaultSeed   = int64(1)

	mdskMinWidth  = 0.60
	mdskMaxWidth  = 4.00
	mdskMinDepth  = 0.40
	mdskMaxDepth  = 2.00
	mdskMinHeight = 0.45
	mdskMaxHeight = 1.30
)

// MeshDeskOptions configures BuildMeshDesk and WriteMeshDeskGLB.
type MeshDeskOptions struct {
	Style       string
	Width       float64
	Depth       float64
	Height      float64
	Drawers     *bool
	Monitors    *bool
	BodyColor   string
	TrimColor   string
	AccentColor string
	Seed        int64
}

// DefaultMeshDeskOptions returns the default procedural desk generator options.
func DefaultMeshDeskOptions() MeshDeskOptions {
	return MeshDeskOptions{
		Style:  mdskDefaultStyle,
		Width:  mdskDefaultWidth,
		Depth:  mdskDefaultDepth,
		Height: mdskDefaultHeight,
		Seed:   mdskDefaultSeed,
	}
}

// MeshDeskReport summarizes a BuildMeshDesk or WriteMeshDeskGLB run.
type MeshDeskReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Drawers   bool       `json:"drawers"`
	Monitors  bool       `json:"monitors"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdskNormalizedOpts struct {
	style       string
	width       float64
	depth       float64
	height      float64
	drawers     bool
	monitors    bool
	bodyColor   [3]float64
	trimColor   [3]float64
	accentColor [3]float64
	seed        int64
}

type mdskStyleSpec struct {
	defaultDrawers  bool
	defaultMonitors bool
	defaultBodyHex  string
	defaultTrimHex  string
	defaultAccHex   string
	bodyMatName     string
	trimMatName     string
	accentMatName   string
	bodyRoughness   float32
	bodyMetallic    float32
	trimRoughness   float32
	trimMetallic    float32
	accentRoughness float32
	accentMetallic  float32
	accentEmissive  float64
}

func mdskStyleDefaults(style string) (mdskStyleSpec, bool) {
	switch style {
	case "executive":
		return mdskStyleSpec{
			defaultDrawers:  true,
			defaultMonitors: false,
			defaultBodyHex:  "#5a2d1a",
			defaultTrimHex:  "#c5a049",
			defaultAccHex:   "#1e4632",
			bodyMatName:     "desk_mahogany",
			trimMatName:     "desk_brass",
			accentMatName:   "desk_leather",
			bodyRoughness:   0.46,
			bodyMetallic:    0.0,
			trimRoughness:   0.28,
			trimMetallic:    0.88,
			accentRoughness: 0.62,
			accentMetallic:  0.0,
			accentEmissive:  0.0,
		}, true
	case "scholar":
		return mdskStyleSpec{
			defaultDrawers:  true,
			defaultMonitors: false,
			defaultBodyHex:  "#6e4526",
			defaultTrimHex:  "#3b3d42",
			defaultAccHex:   "#c9b68c",
			bodyMatName:     "desk_oak",
			trimMatName:     "desk_iron",
			accentMatName:   "desk_inlay",
			bodyRoughness:   0.68,
			bodyMetallic:    0.0,
			trimRoughness:   0.52,
			trimMetallic:    0.80,
			accentRoughness: 0.80,
			accentMetallic:  0.0,
			accentEmissive:  0.0,
		}, true
	case "school":
		return mdskStyleSpec{
			defaultDrawers:  true,
			defaultMonitors: false,
			defaultBodyHex:  "#b88952",
			defaultTrimHex:  "#4d555e",
			defaultAccHex:   "#2b323a",
			bodyMatName:     "desk_birch",
			trimMatName:     "desk_steel",
			accentMatName:   "desk_tray",
			bodyRoughness:   0.56,
			bodyMetallic:    0.0,
			trimRoughness:   0.36,
			trimMetallic:    0.82,
			accentRoughness: 0.54,
			accentMetallic:  0.42,
			accentEmissive:  0.0,
		}, true
	case "computer":
		return mdskStyleSpec{
			defaultDrawers:  true,
			defaultMonitors: true,
			defaultBodyHex:  "#24282e",
			defaultTrimHex:  "#181b20",
			defaultAccHex:   "#38bdf8",
			bodyMatName:     "desk_laminate",
			trimMatName:     "desk_frame",
			accentMatName:   "desk_screen",
			bodyRoughness:   0.44,
			bodyMetallic:    0.08,
			trimRoughness:   0.32,
			trimMetallic:    0.85,
			accentRoughness: 0.14,
			accentMetallic:  0.0,
			accentEmissive:  1.6,
		}, true
	case "console":
		return mdskStyleSpec{
			defaultDrawers:  true,
			defaultMonitors: true,
			defaultBodyHex:  "#374151",
			defaultTrimHex:  "#1f2937",
			defaultAccHex:   "#22d3ee",
			bodyMatName:     "desk_hull",
			trimMatName:     "desk_alloy",
			accentMatName:   "desk_display",
			bodyRoughness:   0.38,
			bodyMetallic:    0.58,
			trimRoughness:   0.28,
			trimMetallic:    0.88,
			accentRoughness: 0.12,
			accentMetallic:  0.0,
			accentEmissive:  1.8,
		}, true
	default:
		return mdskStyleSpec{}, false
	}
}

func mdskNormalizeOptions(opts MeshDeskOptions) (mdskNormalizedOpts, mdskStyleSpec, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdskDefaultStyle
	}
	spec, ok := mdskStyleDefaults(style)
	if !ok {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, fmt.Errorf("gen mesh desk: unsupported style %q (want executive, scholar, school, computer, or console)", opts.Style)
	}

	if !mdskIsFinite(opts.Width) || opts.Width < mdskMinWidth || opts.Width > mdskMaxWidth {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, fmt.Errorf("gen mesh desk: width must be in [%.2f, %.2f], got %v", mdskMinWidth, mdskMaxWidth, opts.Width)
	}
	if !mdskIsFinite(opts.Depth) || opts.Depth < mdskMinDepth || opts.Depth > mdskMaxDepth {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, fmt.Errorf("gen mesh desk: depth must be in [%.2f, %.2f], got %v", mdskMinDepth, mdskMaxDepth, opts.Depth)
	}
	if !mdskIsFinite(opts.Height) || opts.Height < mdskMinHeight || opts.Height > mdskMaxHeight {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, fmt.Errorf("gen mesh desk: height must be in [%.2f, %.2f], got %v", mdskMinHeight, mdskMaxHeight, opts.Height)
	}

	drawers := spec.defaultDrawers
	if opts.Drawers != nil {
		drawers = *opts.Drawers
	}
	monitors := spec.defaultMonitors
	if opts.Monitors != nil {
		monitors = *opts.Monitors
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = spec.defaultBodyHex
	}
	bodyColor, err := mdskParseHexRGBLinear(bodyHex)
	if err != nil {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, diag.Usagef("-body-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = spec.defaultTrimHex
	}
	trimColor, err := mdskParseHexRGBLinear(trimHex)
	if err != nil {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, diag.Usagef("-trim-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = spec.defaultAccHex
	}
	accentColor, err := mdskParseHexRGBLinear(accentHex)
	if err != nil {
		return mdskNormalizedOpts{}, mdskStyleSpec{}, diag.Usagef("-accent-color: %v", err)
	}

	return mdskNormalizedOpts{
		style:       style,
		width:       opts.Width,
		depth:       opts.Depth,
		height:      opts.Height,
		drawers:     drawers,
		monitors:    monitors,
		bodyColor:   bodyColor,
		trimColor:   trimColor,
		accentColor: accentColor,
		seed:        opts.Seed,
	}, spec, nil
}

// BuildMeshDesk constructs a deterministic procedural desk scene model grounded at Y = 0
// with outward unit normals, clean UVs, and multi-material PBR assignment.
func BuildMeshDesk(opts MeshDeskOptions) (*scenemodel.Built, MeshDeskReport, error) {
	cfg, spec, err := mdskNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDeskReport{}, err
	}

	rng := mdskNewRNG(cfg.seed)
	body := &mdskBuilder{}
	trim := &mdskBuilder{}
	accent := &mdskBuilder{}
	extraScreen := &mdskBuilder{}

	switch cfg.style {
	case "executive":
		mdskBuildExecutive(body, trim, accent, extraScreen, cfg, rng)
	case "scholar":
		mdskBuildScholar(body, trim, accent, extraScreen, cfg, rng)
	case "school":
		mdskBuildSchool(body, trim, accent, extraScreen, cfg, rng)
	case "computer":
		mdskBuildComputer(body, trim, accent, cfg, rng)
	case "console":
		mdskBuildConsole(body, trim, accent, cfg, rng)
	}

	// Ground all geometry strictly at Y = 0.
	allBuilders := []*mdskBuilder{body, trim, accent, extraScreen}
	minY := math.Inf(1)
	for _, b := range allBuilders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, b := range allBuilders {
			for i := range b.positions {
				y := b.positions[i].Y + shift
				if math.Abs(float64(y)) < 1e-6 {
					y = 0
				}
				b.positions[i].Y = y
			}
		}
	}

	type mdskSlot struct {
		name      string
		builder   *mdskBuilder
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  float64
	}
	screenColor, _ := mdskParseHexRGBLinear("#38bdf8")
	slots := []mdskSlot{
		{
			name:      spec.bodyMatName,
			builder:   body,
			color:     cfg.bodyColor,
			roughness: spec.bodyRoughness,
			metallic:  spec.bodyMetallic,
		},
		{
			name:      spec.trimMatName,
			builder:   trim,
			color:     cfg.trimColor,
			roughness: spec.trimRoughness,
			metallic:  spec.trimMetallic,
		},
		{
			name:      spec.accentMatName,
			builder:   accent,
			color:     cfg.accentColor,
			roughness: spec.accentRoughness,
			metallic:  spec.accentMetallic,
			emissive:  spec.accentEmissive,
		},
		{
			name:      "desk_screen",
			builder:   extraScreen,
			color:     screenColor,
			roughness: 0.14,
			metallic:  0.0,
			emissive:  1.6,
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
		if len(sl.builder.positions) == 0 || len(sl.builder.indices) == 0 {
			continue
		}
		for _, p := range sl.builder.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		if sl.emissive > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sl.color[0] * sl.emissive),
				Y: float32(sl.color[1] * sl.emissive),
				Z: float32(sl.color[2] * sl.emissive),
			}
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.positions,
			Normals:   sl.builder.normals,
			UVs:       sl.builder.uvs,
			Indices:   sl.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshDeskReport{}, errors.New("gen mesh desk: generated empty mesh")
	}

	nodeName := "desk_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshDeskReport{}, fmt.Errorf("gen mesh desk: build scene graph: %w", err)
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

	rep := MeshDeskReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Drawers:   cfg.drawers,
		Monitors:  cfg.monitors,
		Seed:      cfg.seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mdskCleanVec3(bMin),
		BoundsMax: mdskCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshDeskGLB generates a procedural desk GLB and writes it atomically to outPath.
func WriteMeshDeskGLB(outPath string, opts MeshDeskOptions) (MeshDeskReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDeskReport{}, errors.New("gen mesh desk: output path is required")
	}

	built, rep, err := BuildMeshDesk(opts)
	if err != nil {
		return MeshDeskReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDeskReport{}, fmt.Errorf("gen mesh desk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDeskReport{}, fmt.Errorf("gen mesh desk: mkdir: %w", err)
	}
	if err := mdskWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDeskReport{}, fmt.Errorf("gen mesh desk: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// mdskBuildExecutive builds a heavy mahogany double-pedestal detective/office desk
// with twin 3-drawer side cabinets, brass drawer pulls, recessed modesty panel,
// and an inlaid leather writing blotter pad.
func mdskBuildExecutive(body, trim, accent, extraScreen *mdskBuilder, cfg mdskNormalizedOpts, rng *mdskRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	topThick := 0.052 + rng.Jitter(0.002)
	topBot := H - topThick

	// Heavy molded mahogany desktop with stepped under-cornice.
	body.AddBeveledBox(mdskVec3{0, H - topThick*0.5, 0}, W, topThick, D, 0.009)
	body.AddBox(mdskVec3{0, topBot - 0.014, 0}, W-0.036, 0.028, D-0.036)

	// Inlaid leather writing blotter pad centered on the desktop with brass border strips.
	blotterW := math.Min(W*0.56, W-0.22)
	blotterD := math.Min(D*0.64, D-0.16)
	blotterZ := D*0.06 + rng.Jitter(0.004)
	blotterH := 0.005
	accent.AddBeveledBox(mdskVec3{0, H + blotterH*0.5, blotterZ}, blotterW, blotterH, blotterD, 0.0015)

	borderW := 0.007
	borderH := 0.004
	borderY := H + borderH*0.5
	trim.AddBox(mdskVec3{0, borderY, blotterZ + blotterD*0.5 + borderW*0.5}, blotterW+borderW*2, borderH, borderW)
	trim.AddBox(mdskVec3{0, borderY, blotterZ - blotterD*0.5 - borderW*0.5}, blotterW+borderW*2, borderH, borderW)
	trim.AddBox(mdskVec3{-blotterW*0.5 - borderW*0.5, borderY, blotterZ}, borderW, borderH, blotterD)
	trim.AddBox(mdskVec3{blotterW*0.5 + borderW*0.5, borderY, blotterZ}, borderW, borderH, blotterD)

	bodyUnderY := topBot - 0.028
	pedInsetX := 0.045
	pedDepth := D - 0.095
	pedW := math.Min(math.Max(W*0.26, 0.24), W*0.33)
	if W < 0.95 {
		pedW = W * 0.28
	}
	leftPedX := -W*0.5 + pedInsetX + pedW*0.5
	rightPedX := W*0.5 - pedInsetX - pedW*0.5
	kneeW := math.Max(0.16, (rightPedX-pedW*0.5)-(leftPedX+pedW*0.5))

	// Center pencil drawer under the knee-well with brass handle.
	centerDrawerH := math.Min(0.078, bodyUnderY*0.16)
	centerDrawerY := bodyUnderY - centerDrawerH*0.5
	body.AddBox(mdskVec3{0, centerDrawerY, 0}, kneeW+0.01, centerDrawerH, pedDepth-0.04)
	body.AddBeveledBox(mdskVec3{0, centerDrawerY, pedDepth*0.5 - 0.01}, kneeW-0.016, centerDrawerH-0.01, 0.018, 0.003)
	mdskAddDrawerPull(trim, mdskVec3{0, centerDrawerY, pedDepth*0.5 + 0.001}, math.Min(0.11, kneeW*0.35), 0.012)

	// Recessed modesty panel across the back (-Z) with decorative raised wainscoting frame.
	modestyH := math.Max(0.24, bodyUnderY-centerDrawerH-0.08)
	modestyY := bodyUnderY - centerDrawerH - modestyH*0.5
	modestyZ := -pedDepth*0.5 + 0.035
	body.AddBox(mdskVec3{0, modestyY, modestyZ}, kneeW+0.02, modestyH, 0.024)
	// Wainscoting frame rails on back side.
	railT := 0.024
	body.AddBox(mdskVec3{0, modestyY + modestyH*0.5 - railT*0.5, modestyZ - 0.014}, kneeW-0.03, railT, 0.014)
	body.AddBox(mdskVec3{0, modestyY - modestyH*0.5 + railT*0.5, modestyZ - 0.014}, kneeW-0.03, railT, 0.014)
	body.AddBox(mdskVec3{-kneeW*0.5 + 0.035, modestyY, modestyZ - 0.014}, railT, modestyH-railT*2, 0.014)
	body.AddBox(mdskVec3{kneeW*0.5 - 0.035, modestyY, modestyZ - 0.014}, railT, modestyH-railT*2, 0.014)

	if cfg.drawers {
		plinthH := 0.065
		cabH := bodyUnderY - plinthH
		for _, px := range []float64{leftPedX, rightPedX} {
			// Stepped plinth base grounded at Y = 0.
			body.AddBeveledBox(mdskVec3{px, plinthH * 0.5, 0}, pedW+0.018, plinthH, pedDepth+0.018, 0.005)
			// Main pedestal cabinet carcass.
			body.AddBox(mdskVec3{px, plinthH + cabH*0.5, -0.006}, pedW, cabH, pedDepth-0.012)

			// 3 stacked drawers on the front (+Z) with subtle seed-driven micro-offsets and brass pulls.
			const numDrawers = 3
			gap := 0.012
			usableH := cabH - gap*float64(numDrawers+1)
			dH := usableH / float64(numDrawers)
			for i := 0; i < numDrawers; i++ {
				dy := plinthH + gap + (float64(i)+0.5)*dH + float64(i)*gap
				pullOut := rng.Jitter(0.003)
				frontZ := pedDepth*0.5 + 0.006 + pullOut
				body.AddBeveledBox(mdskVec3{px, dy, frontZ}, pedW-0.022, dH, 0.020, 0.004)
				// Brass bar pull + keyhole escutcheon.
				mdskAddDrawerPull(trim, mdskVec3{px, dy, frontZ + 0.010}, math.Min(0.11, pedW*0.42), 0.013)
				if i == numDrawers-1 {
					trim.AddBox(mdskVec3{px, dy + dH*0.26, frontZ + 0.011}, 0.014, 0.020, 0.004)
				}
			}
		}
	} else {
		// Four heavy tapered mahogany legs with brass foot ferrules.
		legW := 0.068
		ferruleH := 0.055
		lx := W*0.5 - pedInsetX - legW*0.5
		lz := pedDepth*0.5 - legW*0.5
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				x := sx * lx
				z := sz * lz
				trim.AddTaperedBox(mdskVec3{x, 0, z}, mdskVec3{x, ferruleH, z}, legW*0.72, legW*0.72, legW*0.80, legW*0.80)
				body.AddTaperedBox(mdskVec3{x, ferruleH, z}, mdskVec3{x, bodyUnderY, z}, legW*0.80, legW*0.80, legW, legW)
			}
		}
		// Side aprons.
		apronH := centerDrawerH
		apronY := bodyUnderY - apronH*0.5
		body.AddBox(mdskVec3{-lx, apronY, 0}, 0.028, apronH, pedDepth-legW)
		body.AddBox(mdskVec3{lx, apronY, 0}, 0.028, apronH, pedDepth-legW)
	}

	if cfg.monitors {
		mdskAddOptionalMonitorSetup(trim, extraScreen, W, D, H, rng)
	}
}

// mdskBuildScholar builds an RPG/medieval slanted wooden scribe/wizard writing desk
// with a pigeonhole cubby hutch at the back and turned legs.
func mdskBuildScholar(body, trim, accent, extraScreen *mdskBuilder, cfg mdskNormalizedOpts, rng *mdskRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := math.Min(0.11, H*0.16)
	apronBot := H - 0.04 - apronH

	// Four turned wooden legs grounded at Y = 0.
	legInsetX := 0.075
	legInsetZ := 0.075
	lx := W*0.5 - legInsetX
	lz := D*0.5 - legInsetZ
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdskAddTurnedLeg(body, sx*lx, sz*lz, 0, apronBot+apronH, 0.032+rng.Jitter(0.001))
			// Forged iron corner bracket under apron.
			trim.AddBox(mdskVec3{sx * (lx - 0.012), apronBot + 0.016, sz * (lz - 0.012)}, 0.038, 0.026, 0.038)
		}
	}

	// Lower H-stretcher rails tying the turned legs together.
	stretcherY := H * 0.22
	body.AddBox(mdskVec3{-lx, stretcherY, 0}, 0.032, 0.036, D-legInsetZ*2)
	body.AddBox(mdskVec3{lx, stretcherY, 0}, 0.032, 0.036, D-legInsetZ*2)
	body.AddBox(mdskVec3{0, stretcherY, -lz * 0.45}, W-legInsetX*2, 0.036, 0.034)

	// Under-desk apron frame.
	apronY := apronBot + apronH*0.5
	body.AddBox(mdskVec3{0, apronY, -lz}, W-legInsetX*2, apronH, 0.026)
	body.AddBox(mdskVec3{-lx, apronY, 0}, 0.026, apronH, D-legInsetZ*2)
	body.AddBox(mdskVec3{lx, apronY, 0}, 0.026, apronH, D-legInsetZ*2)
	body.AddBox(mdskVec3{0, apronBot + 0.010, 0}, W-legInsetX*2, 0.020, D-legInsetZ*2)

	if cfg.drawers {
		numDrawers := 2
		if W >= 1.35 {
			numDrawers = 3
		}
		usableW := W - legInsetX*2 - 0.04
		gap := 0.014
		dW := (usableW - gap*float64(numDrawers+1)) / float64(numDrawers)
		for i := 0; i < numDrawers; i++ {
			dx := -usableW*0.5 + gap + (float64(i)+0.5)*dW + float64(i)*gap
			pullOut := rng.Jitter(0.003)
			frontZ := lz + 0.010 + pullOut
			body.AddBeveledBox(mdskVec3{dx, apronY, frontZ}, dW, apronH-0.018, 0.020, 0.004)
			mdskAddDrawerPull(trim, mdskVec3{dx, apronY, frontZ + 0.010}, math.Min(0.085, dW*0.34), 0.012)
		}
	} else {
		// Solid front apron plank.
		body.AddBox(mdskVec3{0, apronY, lz}, W-legInsetX*2, apronH, 0.026)
	}

	// Slanted scribe writing surface (front ~68% of depth) + flat rear hutch ledge (back ~32%).
	hutchD := math.Min(math.Max(D*0.32, 0.18), 0.30)
	slantD := D - hutchD
	rearEdgeZ := -D*0.5 + hutchD
	frontEdgeZ := D * 0.5

	topBackY := H + 0.055
	topFrontY := H - 0.015
	plankThick := 0.032

	// Flat rear ledge supporting the pigeonhole hutch.
	body.AddBeveledBox(mdskVec3{0, topBackY - plankThick*0.5, -D*0.5 + hutchD*0.5}, W, plankThick, hutchD, 0.005)

	// Slanted writing slab from (rearEdgeZ, topBackY) down to (frontEdgeZ, topFrontY).
	slantLen := math.Hypot(slantD, topBackY-topFrontY)
	slantAngle := math.Atan2(topBackY-topFrontY, slantD) // positive tilt down toward +Z
	midZ := (rearEdgeZ + frontEdgeZ) * 0.5
	midY := (topBackY+topFrontY)*0.5 - plankThick*0.5
	body.addRotatedBoxX(mdskVec3{0, midY, midZ}, W, plankThick, slantLen, slantAngle)

	// Side wedge cheeks under the slanted desktop so there is no gap above the apron.
	wedgeH := math.Max(0.02, topBackY-topFrontY)
	body.AddBox(mdskVec3{-lx, H - 0.005, rearEdgeZ + 0.02}, 0.028, wedgeH, 0.06)
	body.AddBox(mdskVec3{lx, H - 0.005, rearEdgeZ + 0.02}, 0.028, wedgeH, 0.06)

	// Raised wooden/iron quill-stop lip along the front lower edge of the slant.
	lipY := topFrontY + 0.006
	trim.AddBox(mdskVec3{0, lipY, frontEdgeZ - 0.014}, W-0.06, 0.014, 0.014)

	// Recessed parchment/leather writing inlay aligned with the slanted surface.
	inlayW := W * 0.64
	inlayLen := slantLen * 0.72
	normalY := math.Cos(slantAngle)
	normalZ := math.Sin(slantAngle)
	inlayOff := plankThick*0.5 + 0.0025
	accent.addRotatedBoxX(
		mdskVec3{0, midY + normalY*inlayOff, midZ + normalZ*inlayOff},
		inlayW, 0.004, inlayLen, slantAngle,
	)

	// Pigeonhole cubby hutch along the back ledge (-Z).
	hutchW := W - 0.04
	hutchH := math.Min(math.Max(H*0.36, 0.22), 0.34)
	hutchBaseY := topBackY
	hutchCenterZ := -D*0.5 + hutchD*0.5
	wallT := 0.020

	// Hutch back wall, side walls, and beveled crown top shelf.
	body.AddBox(mdskVec3{0, hutchBaseY + hutchH*0.5, -D*0.5 + wallT*0.5}, hutchW, hutchH, wallT)
	body.AddBox(mdskVec3{-hutchW*0.5 + wallT*0.5, hutchBaseY + hutchH*0.5, hutchCenterZ}, wallT, hutchH, hutchD)
	body.AddBox(mdskVec3{hutchW*0.5 - wallT*0.5, hutchBaseY + hutchH*0.5, hutchCenterZ}, wallT, hutchH, hutchD)
	body.AddBeveledBox(mdskVec3{0, hutchBaseY + hutchH + 0.012, hutchCenterZ}, hutchW+0.024, 0.024, hutchD+0.020, 0.005)

	// Horizontal mid-shelf and vertical pigeonhole dividers.
	midShelfY := hutchBaseY + hutchH*0.48
	body.AddBox(mdskVec3{0, midShelfY, hutchCenterZ + 0.006}, hutchW-wallT*2, 0.014, hutchD-wallT)

	cubbies := 4
	if W >= 1.35 {
		cubbies = 6
	}
	innerW := hutchW - wallT*2
	for i := 1; i < cubbies; i++ {
		divX := -innerW*0.5 + innerW*float64(i)/float64(cubbies)
		body.AddBox(mdskVec3{divX, hutchBaseY + hutchH*0.5, hutchCenterZ + 0.006}, 0.012, hutchH-0.01, hutchD-wallT-0.006)
	}
	// Decorative iron accent strip across the hutch crown front.
	trim.AddBox(mdskVec3{0, hutchBaseY + hutchH + 0.012, -D*0.5 + hutchD + 0.010}, hutchW*0.72, 0.008, 0.006)

	if cfg.monitors {
		mdskAddOptionalMonitorSetup(trim, extraScreen, W, D, topBackY+hutchH+0.024, rng)
	}
}

// mdskBuildSchool builds a classic classroom student desk with tubular steel legs,
// wooden desktop, recessed under-desk book tray, and optional under-desk drawer.
func mdskBuildSchool(body, trim, accent, extraScreen *mdskBuilder, cfg mdskNormalizedOpts, rng *mdskRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	topThick := 0.030
	topBot := H - topThick

	// Beveled warm wooden desktop.
	body.AddBeveledBox(mdskVec3{0, H - topThick*0.5, 0}, W, topThick, D, 0.006)

	// Tubular steel frame legs on left and right with floor runners and dark foot caps.
	legR := 0.016
	frameInsetX := 0.075
	frameInsetZ := 0.080
	lx := W*0.5 - frameInsetX
	lz := D*0.5 - frameInsetZ
	footH := 0.018

	for _, sx := range []float64{-1, 1} {
		x := sx * lx
		// Bottom floor runner tube + front/rear rubber foot caps grounded at Y = 0.
		trim.AddCylinder(mdskVec3{x, footH + legR, -lz}, mdskVec3{x, footH + legR, lz}, legR, legR, 10)
		accent.AddCylinder(mdskVec3{x, 0, -lz}, mdskVec3{x, footH + legR*0.6, -lz}, legR*1.22, legR*1.12, 10)
		accent.AddCylinder(mdskVec3{x, 0, lz}, mdskVec3{x, footH + legR*0.6, lz}, legR*1.22, legR*1.12, 10)

		// Front and rear vertical tubular posts up to desktop underside.
		trim.AddCylinder(mdskVec3{x, footH + legR, -lz}, mdskVec3{x, topBot, -lz}, legR, legR, 10)
		trim.AddCylinder(mdskVec3{x, footH + legR, lz}, mdskVec3{x, topBot, lz}, legR, legR, 10)

		// Upper side rail under desktop.
		trim.AddCylinder(mdskVec3{x, topBot - legR, -lz}, mdskVec3{x, topBot - legR, lz}, legR*0.92, legR*0.92, 10)
	}

	// Rear horizontal crossbar + mid-height stiffness brace.
	trim.AddCylinder(mdskVec3{-lx, H * 0.28, -lz}, mdskVec3{lx, H * 0.28, -lz}, legR*0.85, legR*0.85, 10)
	trim.AddCylinder(mdskVec3{-lx, topBot - legR, -lz}, mdskVec3{lx, topBot - legR, -lz}, legR*0.85, legR*0.85, 10)

	// Classic side bag hook mounted on the right leg (+X).
	hookY := H*0.68 + rng.Jitter(0.01)
	trim.AddCylinder(mdskVec3{lx + legR*0.5, hookY, 0.02}, mdskVec3{lx + 0.048, hookY - 0.012, 0.02}, 0.005, 0.005, 8)
	trim.AddCylinder(mdskVec3{lx + 0.048, hookY - 0.012, 0.02}, mdskVec3{lx + 0.052, hookY + 0.018, 0.02}, 0.005, 0.004, 8)

	// Recessed under-desk book tray (open front +Z).
	trayW := math.Max(0.32, W-frameInsetX*2-0.06)
	trayD := math.Max(0.24, D-frameInsetZ*2-0.02)
	trayH := math.Min(0.115, H*0.18)
	trayBot := topBot - trayH
	wallT := 0.012

	// Bottom plate, back wall, left and right walls of the recessed book tray.
	accent.AddBox(mdskVec3{0, trayBot + wallT*0.5, 0}, trayW, wallT, trayD)
	accent.AddBox(mdskVec3{0, trayBot + trayH*0.5, -trayD*0.5 + wallT*0.5}, trayW, trayH, wallT)
	accent.AddBox(mdskVec3{-trayW*0.5 + wallT*0.5, trayBot + trayH*0.5, 0}, wallT, trayH, trayD)
	accent.AddBox(mdskVec3{trayW*0.5 - wallT*0.5, trayBot + trayH*0.5, 0}, wallT, trayH, trayD)

	// Optional pull-out drawer inside the under-desk bay with metallic handle.
	if cfg.drawers {
		drW := trayW * 0.42
		drH := trayH - wallT*2.2
		drX := trayW*0.5 - wallT - drW*0.5 - 0.012
		drY := trayBot + wallT + drH*0.5
		pullOut := rng.Jitter(0.004)
		drFrontZ := trayD*0.5 + pullOut
		body.AddBeveledBox(mdskVec3{drX, drY, drFrontZ}, drW, drH, 0.018, 0.003)
		body.AddBox(mdskVec3{drX, drY, -0.01}, drW-0.01, drH-0.01, trayD-0.03)
		mdskAddDrawerPull(trim, mdskVec3{drX, drY, drFrontZ + 0.009}, math.Min(0.09, drW*0.42), 0.011)
	}

	if cfg.monitors {
		mdskAddOptionalMonitorSetup(trim, extraScreen, W, D, H, rng)
	}
}

// mdskBuildComputer builds a modern gaming/office desk with steel frame, monitor riser shelf,
// side PC tower shelf, optional drawer pedestal, and optional dual glowing monitors + keyboard.
func mdskBuildComputer(body, trim, accent *mdskBuilder, cfg mdskNormalizedOpts, rng *mdskRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	topThick := 0.034
	topBot := H - topThick

	// Chamfered modern laminate desktop.
	body.AddBeveledBox(mdskVec3{0, H - topThick*0.5, 0}, W, topThick, D, 0.006)

	// Rear cable grommets on left and right.
	grommetZ := -D*0.5 + 0.08
	for _, sx := range []float64{-1, 1} {
		trim.AddCylinder(mdskVec3{sx * (W*0.5 - 0.14), H - 0.002, grommetZ}, mdskVec3{sx * (W*0.5 - 0.14), H + 0.004, grommetZ}, 0.028, 0.028, 12)
	}

	// Steel rectangular-tube leg frames on left & right + leveling feet at Y = 0.
	tube := 0.042
	legInsetX := 0.065
	legInsetZ := 0.055
	lx := W*0.5 - legInsetX
	lz := D*0.5 - legInsetZ
	footH := 0.018

	for _, sx := range []float64{-1, 1} {
		x := sx * lx
		// Leveling foot pads grounded at Y = 0.
		trim.AddCylinder(mdskVec3{x, 0, -lz}, mdskVec3{x, footH, -lz}, 0.026, 0.022, 10)
		trim.AddCylinder(mdskVec3{x, 0, lz}, mdskVec3{x, footH, lz}, 0.026, 0.022, 10)
		// Bottom runner bar.
		trim.AddBox(mdskVec3{x, footH + tube*0.5, 0}, tube, tube, D-legInsetZ*2+tube)
		// Front & rear vertical columns.
		colH := topBot - (footH + tube)
		colY := footH + tube + colH*0.5
		trim.AddBox(mdskVec3{x, colY, -lz}, tube, colH, tube)
		trim.AddBox(mdskVec3{x, colY, lz}, tube, colH, tube)
		// Top support rail.
		trim.AddBox(mdskVec3{x, topBot - tube*0.45, 0}, tube, tube*0.9, D-legInsetZ*2+tube)
	}

	// Rear crossbar and under-desk cable management tray.
	trim.AddBox(mdskVec3{0, H * 0.34, -lz}, W-legInsetX*2, 0.036, 0.032)
	trim.AddBox(mdskVec3{0, topBot - 0.065, -lz + 0.045}, W*0.58, 0.016, 0.11)
	trim.AddBox(mdskVec3{0, topBot - 0.035, -lz + 0.095}, W*0.58, 0.055, 0.012)

	// Side PC tower shelf mounted inside the right leg frame (+X) with a stylized PC tower.
	pcShelfW := math.Min(0.28, W*0.24)
	pcShelfD := D - legInsetZ*2 - 0.06
	pcShelfX := lx - tube*0.5 - pcShelfW*0.5 - 0.012
	pcShelfY := footH + tube + 0.08
	body.AddBox(mdskVec3{pcShelfX, pcShelfY, 0}, pcShelfW, 0.022, pcShelfD)
	trim.AddBox(mdskVec3{pcShelfX, pcShelfY - 0.016, -pcShelfD * 0.35}, pcShelfW+0.02, 0.016, 0.024)
	trim.AddBox(mdskVec3{pcShelfX, pcShelfY - 0.016, pcShelfD * 0.35}, pcShelfW+0.02, 0.016, 0.024)
	// Compact PC tower resting on the shelf.
	towerW := pcShelfW * 0.78
	towerH := math.Min(0.44, topBot-pcShelfY-0.06)
	towerD := pcShelfD * 0.78
	if towerH > 0.18 {
		trim.AddBeveledBox(mdskVec3{pcShelfX, pcShelfY + 0.011 + towerH*0.5, 0}, towerW, towerH, towerD, 0.006)
		// Subtle vertical LED power strip on PC front face.
		accent.AddBox(mdskVec3{pcShelfX, pcShelfY + 0.011 + towerH*0.5, towerD*0.5 + 0.002}, 0.008, towerH*0.72, 0.004)
	}

	// Optional left-side 3-drawer pedestal cabinet.
	if cfg.drawers {
		pedW := math.Min(0.36, W*0.26)
		pedD := D - legInsetZ*2 - 0.08
		pedX := -lx + tube*0.5 + pedW*0.5 + 0.018
		pedBaseY := 0.024
		pedH := topBot - pedBaseY - 0.015
		// Pedestal feet grounded at Y = 0.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				trim.AddCylinder(mdskVec3{pedX + sx*(pedW*0.38), 0, sz * (pedD * 0.38)}, mdskVec3{pedX + sx*(pedW*0.38), pedBaseY, sz * (pedD * 0.38)}, 0.016, 0.016, 8)
			}
		}
		body.AddBox(mdskVec3{pedX, pedBaseY + pedH*0.5, -0.006}, pedW, pedH, pedD-0.012)
		const numDrawers = 3
		gap := 0.010
		dH := (pedH - gap*float64(numDrawers+1)) / float64(numDrawers)
		for i := 0; i < numDrawers; i++ {
			dy := pedBaseY + gap + (float64(i)+0.5)*dH + float64(i)*gap
			frontZ := pedD*0.5 + 0.004 + rng.Jitter(0.002)
			body.AddBeveledBox(mdskVec3{pedX, dy, frontZ}, pedW-0.018, dH, 0.016, 0.003)
			mdskAddDrawerPull(trim, mdskVec3{pedX, dy, frontZ + 0.008}, math.Min(0.11, pedW*0.42), 0.010)
		}
	}

	// Elevated monitor riser shelf along the back of the desktop.
	riserW := math.Min(W*0.76, W-0.14)
	riserD := math.Min(0.24, D*0.32)
	riserH := 0.095
	riserZ := -D*0.5 + riserD*0.5 + 0.03
	riserTopY := H + riserH
	body.AddBeveledBox(mdskVec3{0, riserTopY - 0.011, riserZ}, riserW, 0.022, riserD, 0.004)
	for _, sx := range []float64{-1, 1} {
		trim.AddBox(mdskVec3{sx * (riserW*0.5 - 0.035), H + (riserH-0.022)*0.5, riserZ}, 0.024, riserH-0.022, riserD-0.04)
	}

	// Subtle rear edge RGB accent bar along back of desktop.
	accent.AddBox(mdskVec3{0, H - topThick*0.5, -D*0.5 - 0.003}, W*0.86, 0.010, 0.006)

	// Dual glowing monitors + backlit keyboard & mouse when monitors == true.
	if cfg.monitors {
		monW := math.Min(0.54, (riserW-0.06)*0.48)
		monH := monW * 0.58
		monCenterY := riserTopY + 0.09 + monH*0.5
		monZ := riserZ + 0.015
		yawBase := 0.14 + rng.Jitter(0.02)

		for _, side := range []float64{-1, 1} {
			cx := side * (monW*0.5 + 0.018)
			yaw := -side * yawBase // angled inward toward the user (+Z)
			mdskAddMonitorUnit(trim, accent, mdskVec3{cx, monCenterY, monZ}, riserTopY, monW, monH, yaw, -0.05)
		}

		// Mechanical keyboard with glowing backlight strip + mouse on desktop.
		kbW := math.Min(0.42, W*0.34)
		kbD := 0.14
		kbZ := D*0.20 + rng.Jitter(0.006)
		kbX := -0.06 + rng.Jitter(0.008)
		trim.AddBeveledBox(mdskVec3{kbX, H + 0.010, kbZ}, kbW, 0.020, kbD, 0.003)
		accent.AddBox(mdskVec3{kbX, H + 0.021, kbZ}, kbW-0.024, 0.003, kbD-0.026)

		// Mouse to the right of keyboard.
		mouseX := kbX + kbW*0.5 + 0.085
		trim.AddBeveledBox(mdskVec3{mouseX, H + 0.014, kbZ + 0.01}, 0.064, 0.028, 0.105, 0.007)
		accent.AddBox(mdskVec3{mouseX, H + 0.029, kbZ - 0.018}, 0.008, 0.004, 0.022)
	}
}

// mdskBuildConsole builds a futuristic sci-fi bridge/lab control console desk with
// angled backlit button deck, sloped triple glowing display screens ([0, 1]^2 UV),
// and armored base pedestals.
func mdskBuildConsole(body, trim, accent *mdskBuilder, cfg mdskNormalizedOpts, rng *mdskRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height

	// Armored base pedestals on left and right, splayed slightly for sci-fi stance.
	pedW := math.Min(math.Max(W*0.24, 0.22), 0.42)
	pedD := D * 0.86
	pedH := H - 0.08
	leftX := -W*0.5 + pedW*0.5 + 0.03
	rightX := W*0.5 - pedW*0.5 - 0.03

	for _, px := range []float64{leftX, rightX} {
		// Heavy armored foot baseplate grounded at Y = 0.
		trim.AddBeveledBox(mdskVec3{px, 0.035, 0}, pedW+0.04, 0.070, pedD+0.04, 0.012)
		// Tapered armored pedestal body.
		body.AddTaperedBox(mdskVec3{px, 0.070, 0}, mdskVec3{px, pedH, 0}, pedW, pedD, pedW*0.90, pedD*0.92)
		// Vertical armor ribs on outer and inner faces.
		trim.AddBox(mdskVec3{px - pedW*0.48, pedH * 0.52, 0}, 0.018, pedH*0.72, pedD*0.42)
		trim.AddBox(mdskVec3{px + pedW*0.48, pedH * 0.52, 0}, 0.018, pedH*0.72, pedD*0.42)

		if cfg.drawers {
			// Armored data-core storage drawers with recessed industrial grab handles.
			const numDrawers = 2
			bayH := pedH - 0.14
			gap := 0.018
			dH := (bayH - gap*float64(numDrawers+1)) / float64(numDrawers)
			for i := 0; i < numDrawers; i++ {
				dy := 0.09 + gap + (float64(i)+0.5)*dH + float64(i)*gap
				fz := pedD*0.47 + rng.Jitter(0.002)
				trim.AddBeveledBox(mdskVec3{px, dy, fz}, pedW*0.76, dH, 0.022, 0.005)
				mdskAddDrawerPull(trim, mdskVec3{px, dy, fz + 0.012}, pedW*0.42, 0.014)
				// Tiny status LED next to each data drawer.
				accent.AddBox(mdskVec3{px + pedW*0.28, dy + dH*0.26, fz + 0.012}, 0.016, 0.008, 0.004)
			}
		}
	}

	// Recessed rear knee-well bulkhead with cooling louvers.
	kneeW := math.Max(0.20, (rightX-pedW*0.45)-(leftX+pedW*0.45))
	bulkZ := -pedD * 0.42
	body.AddBox(mdskVec3{0, pedH * 0.55, bulkZ}, kneeW+0.04, pedH*0.84, 0.045)
	for i := 0; i < 4; i++ {
		ly := pedH*0.28 + float64(i)*0.07
		trim.AddBox(mdskVec3{0, ly, bulkZ + 0.026}, kneeW*0.72, 0.020, 0.014)
	}

	// Main wrap-around chamfered console deck slab at Y = H.
	deckThick := 0.080
	body.AddBeveledBox(mdskVec3{0, H - deckThick*0.5, 0}, W, deckThick, D, 0.014)
	// Armored side cheek guards flanking the console deck.
	for _, sx := range []float64{-1, 1} {
		trim.AddBeveledBox(mdskVec3{sx * (W*0.5 + 0.012), H + 0.025, -D * 0.06}, 0.036, 0.13, D*0.82, 0.008)
	}

	// Angled backlit button/control deck on the front half (+Z).
	ctrlW := W * 0.84
	ctrlD := D * 0.44
	ctrlZ := D * 0.22
	ctrlAngle := 0.24 // ~14 deg tilted toward user (+Z)
	ctrlY := H + 0.032
	trim.addRotatedBoxX(mdskVec3{0, ctrlY, ctrlZ}, ctrlW, 0.034, ctrlD, ctrlAngle)

	// Glowing backlit button rows and tactile control clusters on the angled deck.
	ny := math.Cos(ctrlAngle)
	nz := math.Sin(ctrlAngle)
	ty := -math.Sin(ctrlAngle)
	tz := math.Cos(ctrlAngle)
	surfaceOff := 0.019

	cols := 6
	if W < 1.1 {
		cols = 4
	}
	btnW := (ctrlW - 0.12) / float64(cols) * 0.72
	for r := 0; r < 2; r++ {
		rowAlong := (float64(r) - 0.5) * (ctrlD * 0.42)
		for c := 0; c < cols; c++ {
			bx := -ctrlW*0.42 + (float64(c)+0.5)*(ctrlW*0.84/float64(cols))
			jitter := rng.Jitter(0.002)
			pos := mdskVec3{
				bx + jitter,
				ctrlY + ny*surfaceOff + ty*rowAlong,
				ctrlZ + nz*surfaceOff + tz*rowAlong,
			}
			if (r+c)%2 == 0 {
				accent.addRotatedBoxX(pos, btnW, 0.008, 0.032, ctrlAngle)
			} else {
				trim.addRotatedBoxX(pos, btnW, 0.012, 0.036, ctrlAngle)
			}
		}
	}

	// Sloped triple glowing display screens housed inside an armored hood when monitors == true.
	if cfg.monitors {
		hoodD := D * 0.42
		hoodH := math.Min(math.Max(H*0.42, 0.26), 0.42)
		hoodZ := -D*0.5 + hoodD*0.5 + 0.02
		hoodY := H + hoodH*0.5

		// Armored rear console hood/cowling.
		body.AddBeveledBox(mdskVec3{0, hoodY, hoodZ - 0.035}, W*0.92, hoodH, hoodD*0.72, 0.014)
		// Top overhanging visor brow.
		trim.AddBeveledBox(mdskVec3{0, H + hoodH + 0.014, hoodZ + 0.03}, W*0.95, 0.028, hoodD*0.96, 0.008)

		// Center main screen + angled left and right wing screens with exact [0, 1]^2 UVs.
		screenPitch := -0.22 // tilted back for seated ergonomic viewing
		screenY := H + hoodH*0.50
		screenZ := hoodZ + hoodD*0.36
		mainW := W * 0.36
		wingW := W * 0.22
		scrH := hoodH * 0.72

		// Center display bezel + glowing screen quad.
		mdskAddConsoleScreen(trim, accent, mdskVec3{0, screenY, screenZ}, mainW, scrH, 0, screenPitch)

		// Left and right wing screens angled inward.
		wingYaw := 0.24 + rng.Jitter(0.015)
		wingOffsetX := mainW*0.5 + wingW*0.5 + 0.026
		wingOffsetZ := 0.032
		mdskAddConsoleScreen(trim, accent, mdskVec3{-wingOffsetX, screenY, screenZ + wingOffsetZ}, wingW, scrH*0.92, wingYaw, screenPitch)
		mdskAddConsoleScreen(trim, accent, mdskVec3{wingOffsetX, screenY, screenZ + wingOffsetZ}, wingW, scrH*0.92, -wingYaw, screenPitch)
	}
}

// -----------------------------------------------------------------------------
// Reusable sub-component builders
// -----------------------------------------------------------------------------

// mdskAddDrawerPull adds a horizontal metallic bar pull with two standoff posts on the +Z face.
func mdskAddDrawerPull(trim *mdskBuilder, faceCenter mdskVec3, width, standoff float64) {
	if width < 0.03 {
		width = 0.03
	}
	rBar := 0.0055
	postX := width * 0.36
	trim.AddCylinder(
		mdskVec3{faceCenter.x - postX, faceCenter.y, faceCenter.z},
		mdskVec3{faceCenter.x - postX, faceCenter.y, faceCenter.z + standoff},
		rBar*0.85, rBar*0.85, 8,
	)
	trim.AddCylinder(
		mdskVec3{faceCenter.x + postX, faceCenter.y, faceCenter.z},
		mdskVec3{faceCenter.x + postX, faceCenter.y, faceCenter.z + standoff},
		rBar*0.85, rBar*0.85, 8,
	)
	trim.AddCylinder(
		mdskVec3{faceCenter.x - width*0.5, faceCenter.y, faceCenter.z + standoff},
		mdskVec3{faceCenter.x + width*0.5, faceCenter.y, faceCenter.z + standoff},
		rBar, rBar, 8,
	)
}

// mdskAddTurnedLeg builds a classical turned wooden leg from y0 to y1 using stacked tapered cylinders.
func mdskAddTurnedLeg(b *mdskBuilder, x, z, y0, y1, baseR float64) {
	h := y1 - y0
	if h <= 1e-4 {
		return
	}
	// Profile pairs: (normalized height t, radius multiplier).
	profile := [][2]float64{
		{0.00, 0.72},
		{0.05, 0.92},
		{0.10, 0.68},
		{0.20, 0.76},
		{0.34, 1.05},
		{0.44, 0.74},
		{0.52, 0.95},
		{0.60, 0.76},
		{0.76, 1.00},
		{0.84, 1.12},
		{1.00, 1.12},
	}
	const segs = 12
	for i := 0; i < len(profile)-1; i++ {
		ya := y0 + profile[i][0]*h
		yb := y0 + profile[i+1][0]*h
		ra := baseR * profile[i][1]
		rb := baseR * profile[i+1][1]
		b.AddCylinder(mdskVec3{x, ya, z}, mdskVec3{x, yb, z}, ra, rb, segs)
	}
}

// mdskAddMonitorUnit builds a slim flat-panel monitor with stand, bezel, and an emissive
// screen quad whose UVs span [0, 1]^2 cleanly.
func mdskAddMonitorUnit(trim, screen *mdskBuilder, center mdskVec3, standBaseY, w, h, yaw, pitch float64) {
	// Stand base and vertical neck resting on standBaseY.
	trim.AddBeveledBox(mdskVec3{center.x, standBaseY + 0.007, center.z - 0.015}, math.Min(0.18, w*0.42), 0.014, 0.13, 0.003)
	neckTopY := center.y - h*0.10
	trim.AddBox(mdskVec3{center.x, (standBaseY + 0.014 + neckTopY) * 0.5, center.z - 0.035}, 0.036, math.Max(0.06, neckTopY-standBaseY-0.014), 0.022)

	// Monitor housing frame and glowing display quad oriented by yaw/pitch.
	depth := 0.024
	trim.AddOrientedBox(center, w, h, depth, yaw, pitch)
	mdskAddScreenQuad(screen, center, w-0.022, h-0.024, depth*0.5+0.0015, yaw, pitch)
}

// mdskAddConsoleScreen builds a beveled sci-fi display bezel and an emissive screen quad
// with exact [0, 1]^2 UVs.
func mdskAddConsoleScreen(trim, screen *mdskBuilder, center mdskVec3, w, h, yaw, pitch float64) {
	depth := 0.028
	trim.AddOrientedBox(center, w+0.026, h+0.026, depth, yaw, pitch)
	mdskAddScreenQuad(screen, center, w, h, depth*0.5+0.002, yaw, pitch)
}

// mdskAddScreenQuad emits a single outward-facing display quad with exact [0, 1]^2 UVs.
func mdskAddScreenQuad(b *mdskBuilder, center mdskVec3, w, h, frontOffset, yaw, pitch float64) {
	right, up, fwd := mdskBasisYawPitch(yaw, pitch)
	hw := w * 0.5
	hh := h * 0.5
	faceCenter := center.Add(fwd.Scale(frontOffset))
	p0 := faceCenter.Add(right.Scale(-hw)).Add(up.Scale(-hh))
	p1 := faceCenter.Add(right.Scale(hw)).Add(up.Scale(-hh))
	p2 := faceCenter.Add(right.Scale(hw)).Add(up.Scale(hh))
	p3 := faceCenter.Add(right.Scale(-hw)).Add(up.Scale(hh))
	b.AddQuad(p0, p1, p2, p3, fwd,
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

// mdskAddOptionalMonitorSetup places a single widescreen monitor and keyboard on non-computer desks
// when the user explicitly passes -monitors=true.
func mdskAddOptionalMonitorSetup(trim, screen *mdskBuilder, W, D, surfaceY float64, rng *mdskRNG) {
	monW := math.Min(0.56, W*0.42)
	monH := monW * 0.58
	monZ := -D*0.24 + rng.Jitter(0.004)
	mdskAddMonitorUnit(trim, screen, mdskVec3{0, surfaceY + 0.095 + monH*0.5, monZ}, surfaceY, monW, monH, 0, -0.04)

	kbW := math.Min(0.38, W*0.32)
	trim.AddBeveledBox(mdskVec3{0, surfaceY + 0.009, D * 0.16}, kbW, 0.018, 0.13, 0.003)
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers (mdsk-prefixed)
// -----------------------------------------------------------------------------

type mdskVec3 struct {
	x, y, z float64
}

func (v mdskVec3) Add(o mdskVec3) mdskVec3 { return mdskVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mdskVec3) Sub(o mdskVec3) mdskVec3 { return mdskVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mdskVec3) Scale(s float64) mdskVec3 { return mdskVec3{v.x * s, v.y * s, v.z * s} }

func (v mdskVec3) Dot(o mdskVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mdskVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mdskVec3) Cross(o mdskVec3) mdskVec3 {
	return mdskVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mdskVec3) Norm() mdskVec3 {
	l := v.Len()
	if l <= 1e-12 {
		return mdskVec3{0, 1, 0}
	}
	return mdskVec3{v.x / l, v.y / l, v.z / l}
}

// mdskBasisYawPitch returns an orthonormal right-handed basis (right, up, fwd)
// rotated by yaw around Y and pitch around the local X axis.
func mdskBasisYawPitch(yaw, pitch float64) (right, up, fwd mdskVec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	// Start from +X right, +Y up, +Z forward.
	// Apply pitch around local X: up' = (0, cp, sp), fwd' = (0, -sp, cp).
	// Then apply yaw around world Y: (x, y, z) -> (x*cy + z*sy, y, -x*sy + z*cy).
	right = mdskVec3{cy, 0, -sy}.Norm()
	up = mdskVec3{sp * sy, cp, sp * cy}.Norm()
	fwd = mdskVec3{cp * sy, -sp, cp * cy}.Norm()
	return right, up, fwd
}

type mdskBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mdskBuilder) AddVert(p, n mdskVec3, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	nn := n.Norm()
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *mdskBuilder) AddTri(p0, p1, p2, n mdskVec3, uv0, uv1, uv2 [2]float64) {
	nn := n.Norm()
	geo := p1.Sub(p0).Cross(p2.Sub(p0))
	if geo.Len() <= 1e-12 {
		return
	}
	if geo.Dot(nn) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	i0 := b.AddVert(p0, nn, uv0)
	i1 := b.AddVert(p1, nn, uv1)
	i2 := b.AddVert(p2, nn, uv2)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mdskBuilder) AddQuad(p0, p1, p2, p3, n mdskVec3, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, n, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, n, uv0, uv2, uv3)
}

func (b *mdskBuilder) AddBox(center mdskVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz

	// +Z front
	b.AddQuad(mdskVec3{x0, y0, z1}, mdskVec3{x1, y0, z1}, mdskVec3{x1, y1, z1}, mdskVec3{x0, y1, z1},
		mdskVec3{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	b.AddQuad(mdskVec3{x1, y0, z0}, mdskVec3{x0, y0, z0}, mdskVec3{x0, y1, z0}, mdskVec3{x1, y1, z0},
		mdskVec3{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	b.AddQuad(mdskVec3{x1, y0, z1}, mdskVec3{x1, y0, z0}, mdskVec3{x1, y1, z0}, mdskVec3{x1, y1, z1},
		mdskVec3{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	b.AddQuad(mdskVec3{x0, y0, z0}, mdskVec3{x0, y0, z1}, mdskVec3{x0, y1, z1}, mdskVec3{x0, y1, z0},
		mdskVec3{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	b.AddQuad(mdskVec3{x0, y1, z1}, mdskVec3{x1, y1, z1}, mdskVec3{x1, y1, z0}, mdskVec3{x0, y1, z0},
		mdskVec3{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	b.AddQuad(mdskVec3{x0, y0, z0}, mdskVec3{x1, y0, z0}, mdskVec3{x1, y0, z1}, mdskVec3{x0, y0, z1},
		mdskVec3{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (b *mdskBuilder) AddBeveledBox(center mdskVec3, sx, sy, sz, bevel float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	maxBevel := math.Min(math.Min(sx, sy), sz) * 0.35
	if bevel <= 1e-5 || maxBevel <= 1e-5 {
		b.AddBox(center, sx, sy, sz)
		return
	}
	if bevel > maxBevel {
		bevel = maxBevel
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	ring := func(rx, y, rz float64) [4]mdskVec3 {
		return [4]mdskVec3{
			center.Add(mdskVec3{-rx, y, rz}),
			center.Add(mdskVec3{rx, y, rz}),
			center.Add(mdskVec3{rx, y, -rz}),
			center.Add(mdskVec3{-rx, y, -rz}),
		}
	}
	r0 := ring(ix, -hy, iz)
	r1 := ring(hx, -iy, hz)
	r2 := ring(hx, iy, hz)
	r3 := ring(ix, hy, iz)

	// Bottom (-Y) and Top (+Y) caps.
	b.AddQuad(r0[0], r0[3], r0[2], r0[1], mdskVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, iz * 2}, [2]float64{ix * 2, iz * 2}, [2]float64{ix * 2, 0})
	b.AddQuad(r3[0], r3[1], r3[2], r3[3], mdskVec3{0, 1, 0},
		[2]float64{0, 0}, [2]float64{ix * 2, 0}, [2]float64{ix * 2, iz * 2}, [2]float64{0, iz * 2})

	sideNormals := [4]mdskVec3{{0, 0, 1}, {1, 0, 0}, {0, 0, -1}, {-1, 0, 0}}
	diag := 0.7071067811865475
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		sn := sideNormals[i]
		nBot := mdskVec3{sn.x * diag, -diag, sn.z * diag}
		nTop := mdskVec3{sn.x * diag, diag, sn.z * diag}
		edgeLen := r1[j].Sub(r1[i]).Len()

		b.AddQuad(r0[i], r0[j], r1[j], r1[i], nBot,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
		b.AddQuad(r1[i], r1[j], r2[j], r2[i], sn,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, iy * 2}, [2]float64{0, iy * 2})
		b.AddQuad(r2[i], r2[j], r3[j], r3[i], nTop,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
	}
}

func (b *mdskBuilder) AddTaperedBox(p0, p1 mdskVec3, w0, d0, w1, d1 float64) {
	if p1.y-p0.y <= 1e-6 {
		return
	}
	hx0, hz0 := w0*0.5, d0*0.5
	hx1, hz1 := w1*0.5, d1*0.5

	bot := [4]mdskVec3{
		{p0.x - hx0, p0.y, p0.z + hz0},
		{p0.x + hx0, p0.y, p0.z + hz0},
		{p0.x + hx0, p0.y, p0.z - hz0},
		{p0.x - hx0, p0.y, p0.z - hz0},
	}
	top := [4]mdskVec3{
		{p1.x - hx1, p1.y, p1.z + hz1},
		{p1.x + hx1, p1.y, p1.z + hz1},
		{p1.x + hx1, p1.y, p1.z - hz1},
		{p1.x - hx1, p1.y, p1.z - hz1},
	}

	b.AddQuad(bot[0], bot[3], bot[2], bot[1], mdskVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, d0}, [2]float64{w0, d0}, [2]float64{w0, 0})
	b.AddQuad(top[0], top[1], top[2], top[3], mdskVec3{0, 1, 0},
		[2]float64{0, 0}, [2]float64{w1, 0}, [2]float64{w1, d1}, [2]float64{0, d1})

	h := p1.y - p0.y
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		n := bot[j].Sub(bot[i]).Cross(top[i].Sub(bot[i])).Norm()
		edgeLen := bot[j].Sub(bot[i]).Len()
		b.AddQuad(bot[i], bot[j], top[j], top[i], n,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, h}, [2]float64{0, h})
	}
}

func (b *mdskBuilder) addRotatedBoxX(center mdskVec3, sx, sy, sz, pitch float64) {
	b.AddOrientedBox(center, sx, sy, sz, 0, pitch)
}

func (b *mdskBuilder) AddOrientedBox(center mdskVec3, sx, sy, sz, yaw, pitch float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	right, up, fwd := mdskBasisYawPitch(yaw, pitch)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) mdskVec3 {
		return center.Add(right.Scale(x)).Add(up.Scale(y)).Add(fwd.Scale(z))
	}

	// +Z front
	b.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz),
		fwd, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	b.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz),
		fwd.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	b.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz),
		right, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	b.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz),
		right.Scale(-1), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	b.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz),
		up, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	b.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz),
		up.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (b *mdskBuilder) AddCylinder(p0, p1 mdskVec3, r0, r1 float64, segs int) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 || segs < 3 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mdskVec3{0, 1, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mdskVec3{1, 0, 0}
	}
	vAxis := ref.Cross(uAxis).Norm()
	wAxis := uAxis.Cross(vAxis).Norm()

	ring0 := make([]mdskVec3, segs)
	ring1 := make([]mdskVec3, segs)
	radials := make([]mdskVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := vAxis.Scale(ca).Add(wAxis.Scale(sa)).Norm()
		radials[i] = rad
		ring0[i] = p0.Add(rad.Scale(r0))
		ring1[i] = p1.Add(rad.Scale(r1))
	}

	circum := math.Pi * (r0 + r1)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circum
		u1 := float64(i+1) / float64(segs) * circum
		nMid := radials[i].Add(radials[j]).Norm()
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], nMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddTri(p0, ring0[j], ring0[i], uAxis.Scale(-1), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		b.AddTri(p1, ring1[i], ring1[j], uAxis, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & utility helpers (mdsk-prefixed)
// -----------------------------------------------------------------------------

type mdskRNG struct {
	state uint64
}

func mdskNewRNG(seed int64) *mdskRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdskRNG{state: s}
}

func (r *mdskRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdskRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mdskRNG) Jitter(amplitude float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amplitude
}

func mdskIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdskCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mdskCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdskCleanZero(v[0]), mdskCleanZero(v[1]), mdskCleanZero(v[2])}
}

func mdskParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mdskSRGBToLinear(float64(r) / 255.0),
		mdskSRGBToLinear(float64(g) / 255.0),
		mdskSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdskSRGBToLinear(c float64) float64 {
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

func mdskWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdesk-*.tmp")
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
