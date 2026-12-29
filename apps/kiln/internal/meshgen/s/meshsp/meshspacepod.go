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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mspdDefaultStyle     = "escape"
	mspdDefaultWidth     = 2.4
	mspdDefaultDepth     = 2.4
	mspdDefaultHeight    = 3.4
	mspdDefaultHatchOpen = 0.0
	mspdDefaultThrusters = 4
	mspdDefaultSegments  = 24
	mspdDefaultSeed      = int64(1)

	mspdMinWidth     = 0.8
	mspdMaxWidth     = 12.0
	mspdMinDepth     = 0.8
	mspdMaxDepth     = 12.0
	mspdMinHeight    = 1.2
	mspdMaxHeight    = 16.0
	mspdMinThrusters = 0
	mspdMaxThrusters = 8
	mspdMinSegments  = 8
	mspdMaxSegments  = 64
)

var MeshspacepodCommand = &clikit.Command{
	Name:    "meshspacepod",
	Summary: "Generate procedural sci-fi escape pod, orbital drop pod, and re-entry capsule GLBs (escape, droppod, capsule)",
	Define:  mspdDefine,
}

type mspdOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	HatchOpen float64
	Thrusters int
	Segments  int
	Seed      int64
}

type mspdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	HatchOpen float64    `json:"hatchOpen"`
	Thrusters int        `json:"thrusters"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mspdResult struct {
	clikit.Result
	mspdReport
}

func mspdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		hatchOpen float64
		thrusters int
		segments  int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mspdDefaultStyle, "space pod `style`: escape, droppod, or capsule")
	fs.Float64Var(&width, "width", mspdDefaultWidth, "pod hull `width` in meters (0.8..12.0)")
	fs.Float64Var(&depth, "depth", mspdDefaultDepth, "pod hull `depth` in meters (0.8..12.0)")
	fs.Float64Var(&height, "height", mspdDefaultHeight, "pod overall `height` in meters (1.2..16.0)")
	fs.Float64Var(&hatchOpen, "hatch-open", mspdDefaultHatchOpen, "hatch or blast-door `opening` fraction (0..1)")
	fs.IntVar(&thrusters, "thrusters", mspdDefaultThrusters, "number of retro-thruster pods or RCS `clusters` (0..8)")
	fs.IntVar(&segments, "segments", mspdDefaultSegments, "radial hull `segments` (8..64)")
	fs.Int64Var(&seed, "seed", mspdDefaultSeed, "deterministic PRNG `seed` for hull panel and tile variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spacepod takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spacepod needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "escape", "droppod", "capsule":
		default:
			return clikit.Usagef("-style must be escape, droppod, or capsule, got %q", style)
		}

		if !mspdIsFinite(width) || width < mspdMinWidth || width > mspdMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mspdMinWidth, mspdMaxWidth, width)
		}
		if !mspdIsFinite(depth) || depth < mspdMinDepth || depth > mspdMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mspdMinDepth, mspdMaxDepth, depth)
		}
		if !mspdIsFinite(height) || height < mspdMinHeight || height > mspdMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mspdMinHeight, mspdMaxHeight, height)
		}
		if !mspdIsFinite(hatchOpen) || hatchOpen < 0 || hatchOpen > 1 {
			return clikit.Usagef("-hatch-open must be in [0, 1], got %v", hatchOpen)
		}
		if thrusters < mspdMinThrusters || thrusters > mspdMaxThrusters {
			return clikit.Usagef("-thrusters must be in [%d, %d], got %d", mspdMinThrusters, mspdMaxThrusters, thrusters)
		}
		if segments < mspdMinSegments || segments > mspdMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mspdMinSegments, mspdMaxSegments, segments)
		}

		opts := mspdOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			HatchOpen: hatchOpen,
			Thrusters: thrusters,
			Segments:  segments,
			Seed:      seed,
		}

		rep, err := mspdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspacepod"},
			mspdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, hatchOpen=%.2f, thrusters=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.HatchOpen, rep.Thrusters, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mspdMaterials struct {
	hull       *mspdSubmesh
	trim       *mspdSubmesh
	heatshield *mspdSubmesh
	armor      *mspdSubmesh
	glass      *mspdSubmesh
	beacon     *mspdSubmesh
}

func mspdBuild(opts mspdOptions) (*scenemodel.Built, mspdReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mspdDefaultStyle
	}
	switch style {
	case "escape", "droppod", "capsule":
	default:
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: unsupported style %q", opts.Style)
	}
	if !mspdIsFinite(opts.Width) || opts.Width < mspdMinWidth || opts.Width > mspdMaxWidth {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: width out of range: %v", opts.Width)
	}
	if !mspdIsFinite(opts.Depth) || opts.Depth < mspdMinDepth || opts.Depth > mspdMaxDepth {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: depth out of range: %v", opts.Depth)
	}
	if !mspdIsFinite(opts.Height) || opts.Height < mspdMinHeight || opts.Height > mspdMaxHeight {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: height out of range: %v", opts.Height)
	}
	if !mspdIsFinite(opts.HatchOpen) || opts.HatchOpen < 0 || opts.HatchOpen > 1 {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: hatch-open out of range: %v", opts.HatchOpen)
	}
	if opts.Thrusters < mspdMinThrusters || opts.Thrusters > mspdMaxThrusters {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: thrusters out of range: %d", opts.Thrusters)
	}
	if opts.Segments < mspdMinSegments || opts.Segments > mspdMaxSegments {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: segments out of range: %d", opts.Segments)
	}

	mats := &mspdMaterials{
		hull:       &mspdSubmesh{},
		trim:       &mspdSubmesh{},
		heatshield: &mspdSubmesh{},
		armor:      &mspdSubmesh{},
		glass:      &mspdSubmesh{},
		beacon:     &mspdSubmesh{},
	}
	rng := mspdNewRNG(opts.Seed)

	switch style {
	case "escape":
		mspdBuildEscapePod(opts, rng, mats)
	case "droppod":
		mspdBuildDropPod(opts, rng, mats)
	case "capsule":
		mspdBuildCapsule(opts, rng, mats)
	}

	mspdGroundAssembly(mats)

	matDefs := mspdMaterialDefs(style, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spacepod")
	if err := root.AddChild(node); err != nil {
		return nil, mspdReport{}, fmt.Errorf("gen mesh spacepod: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spacepod": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spacepod",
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

	rep := mspdReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		HatchOpen: opts.HatchOpen,
		Thrusters: opts.Thrusters,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mspdCleanVec3(bMin),
		BoundsMax: mspdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspdWriteGLB(outPath string, opts mspdOptions) (mspdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspdReport{}, errors.New("gen mesh spacepod: output path is required")
	}
	built, rep, err := mspdBuild(opts)
	if err != nil {
		return mspdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspdReport{}, fmt.Errorf("gen mesh spacepod: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspdReport{}, fmt.Errorf("gen mesh spacepod: mkdir: %w", err)
	}
	if err := mspdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspdReport{}, fmt.Errorf("gen mesh spacepod: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mspdMatDef struct {
	sub *mspdSubmesh
	mat scenemodel.Material
}

func mspdMaterialDefs(style string, mats *mspdMaterials) []mspdMatDef {
	hullColor := math3d.Vec4{X: 0.87, Y: 0.88, Z: 0.90, W: 1.0} // White ceramic thermal hull
	hullRough := float32(0.40)
	hullMetal := float32(0.10)
	trimColor := math3d.Vec4{X: 0.92, Y: 0.35, Z: 0.05, W: 1.0} // Emergency hazard orange
	armorColor := math3d.Vec4{X: 0.27, Y: 0.30, Z: 0.34, W: 1.0}
	beaconColor := math3d.Vec4{X: 1.0, Y: 0.45, Z: 0.08, W: 1.0}
	beaconEmissive := math3d.Vec3{X: 2.4, Y: 0.9, Z: 0.14}

	switch style {
	case "droppod":
		hullColor = math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.35, W: 1.0} // Tactical olive-slate composite
		hullRough = 0.52
		hullMetal = 0.34
		trimColor = math3d.Vec4{X: 0.94, Y: 0.56, Z: 0.06, W: 1.0}  // Military amber-orange chevron
		armorColor = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0} // Dark gunmetal armor
		beaconColor = math3d.Vec4{X: 0.98, Y: 0.16, Z: 0.12, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 2.4, Y: 0.24, Z: 0.16}
	case "capsule":
		hullColor = math3d.Vec4{X: 0.90, Y: 0.90, Z: 0.88, W: 1.0} // Bright orbital white ceramic
		hullRough = 0.36
		hullMetal = 0.14
		trimColor = math3d.Vec4{X: 0.88, Y: 0.32, Z: 0.06, W: 1.0}  // Recovery orange
		armorColor = math3d.Vec4{X: 0.31, Y: 0.34, Z: 0.38, W: 1.0} // Titanium-gunmetal
		beaconColor = math3d.Vec4{X: 0.22, Y: 0.88, Z: 1.0, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 0.28, Y: 1.65, Z: 2.20}
	}

	return []mspdMatDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:               "spacepod_hull",
				BaseColor:          hullColor,
				Roughness:          hullRough,
				Metallic:           hullMetal,
				Clearcoat:          0.24,
				ClearcoatRoughness: 0.28,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:               "spacepod_trim",
				BaseColor:          trimColor,
				Roughness:          0.38,
				Metallic:           0.14,
				Clearcoat:          0.20,
				ClearcoatRoughness: 0.30,
			},
		},
		{
			sub: mats.heatshield,
			mat: scenemodel.Material{
				Name:      "spacepod_heatshield",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "spacepod_armor",
				BaseColor: armorColor,
				Roughness: 0.34,
				Metallic:  0.84,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:               "spacepod_glass",
				BaseColor:          math3d.Vec4{X: 0.07, Y: 0.16, Z: 0.24, W: 1.0},
				Roughness:          0.08,
				Metallic:           0.22,
				Clearcoat:          0.92,
				ClearcoatRoughness: 0.05,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "spacepod_beacon",
				BaseColor: beaconColor,
				Emissive:  beaconEmissive,
				Roughness: 0.22,
				Metallic:  0.02,
			},
		},
	}
}

// ============================================================================
// Style 1: Escape Pod (sleek tapered lifeboat capsule)
// ============================================================================

func mspdBuildEscapePod(opts mspdOptions, rng *mspdRNG, mats *mspdMaterials) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	h := opts.Height
	segs := opts.Segments
	rAvg := 0.5 * (rx + rz)

	// 1. Ablative heat-shield dish base (y = 0.04*h .. 0.20*h) + landing skid pads at y = 0.
	shieldRings := []mspdLatheRing{
		{y: 0.03 * h, rx: 0.0, rz: 0.0},
		{y: 0.04 * h, rx: 0.38 * rx, rz: 0.38 * rz},
		{y: 0.07 * h, rx: 0.68 * rx, rz: 0.68 * rz},
		{y: 0.12 * h, rx: 0.90 * rx, rz: 0.90 * rz},
		{y: 0.17 * h, rx: 0.99 * rx, rz: 0.99 * rz},
		{y: 0.20 * h, rx: 0.97 * rx, rz: 0.97 * rz},
		{y: 0.20 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.heatshield, shieldRings, segs, false)

	// Radial ablative tile segments along the heat-shield skirt.
	tileCount := mspdClampInt(segs/2, 8, 24)
	for i := 0; i < tileCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(tileCount)
		jitter := 0.96 + 0.08*rng.Float64()
		tx := math.Cos(ang) * 0.94 * rx
		tz := math.Sin(ang) * 0.94 * rz
		tileW := (2.0 * math.Pi * rAvg / float64(tileCount)) * 0.72 * jitter
		mspdAddOrientedBox(mats.heatshield,
			mspdV3(tx, 0.145*h, tz),
			mspdV3(tileW, 0.055*h, 0.045*rAvg),
			0, -ang+math.Pi*0.5, 0.26)
	}

	// Four grounded shock-absorbing landing skids around the lower rim.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		footX, footZ := ca*0.74*rx, sa*0.74*rz
		topX, topZ := ca*0.86*rx, sa*0.86*rz
		mspdAddCylinderBetween(mats.armor,
			mspdV3(footX, 0.025*h, footZ),
			mspdV3(topX, 0.18*h, topZ),
			0.032*rAvg, 0.038*rAvg, 8)
		mspdAddOrientedBox(mats.armor,
			mspdV3(footX, 0.015*h, footZ),
			mspdV3(0.16*rAvg, 0.03*h, 0.22*rAvg),
			0, -ang, 0)
	}

	// 2. Sleek tapered ovoid main ceramic hull (y = 0.19*h .. 0.90*h).
	hullRings := []mspdLatheRing{
		{y: 0.19 * h, rx: 0.95 * rx, rz: 0.95 * rz},
		{y: 0.26 * h, rx: 1.00 * rx, rz: 1.00 * rz},
		{y: 0.38 * h, rx: 0.98 * rx, rz: 0.98 * rz},
		{y: 0.52 * h, rx: 0.91 * rx, rz: 0.91 * rz},
		{y: 0.66 * h, rx: 0.79 * rx, rz: 0.79 * rz},
		{y: 0.78 * h, rx: 0.63 * rx, rz: 0.63 * rz},
		{y: 0.86 * h, rx: 0.46 * rx, rz: 0.46 * rz},
		{y: 0.90 * h, rx: 0.34 * rx, rz: 0.34 * rz},
		{y: 0.90 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.hull, hullRings, segs, false)

	// 3. Emergency hazard-orange visibility stripes (equatorial collar + 4 longitudinal rescue stripes).
	stripeBand := []mspdLatheRing{
		{y: 0.23 * h, rx: 1.002 * rx, rz: 1.002 * rz},
		{y: 0.285 * h, rx: 1.012 * rx, rz: 1.012 * rz},
		{y: 0.305 * h, rx: 1.004 * rx, rz: 1.004 * rz},
	}
	mspdAddLathe(mats.trim, stripeBand, segs, false)

	upperBand := []mspdLatheRing{
		{y: 0.785 * h, rx: 0.625 * rx, rz: 0.625 * rz},
		{y: 0.825 * h, rx: 0.555 * rx, rz: 0.555 * rz},
	}
	mspdAddLathe(mats.trim, upperBand, segs, false)

	// Four vertical emergency stripes along cardinal/diagonal axes avoiding hatch/viewport centers.
	stripeAngles := []float64{0.0, math.Pi, math.Pi * 0.22, math.Pi * 0.78, -math.Pi * 0.22, -math.Pi * 0.78}
	for idx, ang := range stripeAngles {
		if idx >= 2 && idx%2 == 1 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mspdV3(ca*0.97*rx, 0.31*h, sa*0.97*rz)
		p1 := mspdV3(ca*0.64*rx, 0.77*h, sa*0.64*rz)
		mid := mspdV3Scale(mspdV3Add(p0, p1), 0.5)
		span := mspdV3Len(mspdV3Sub(p1, p0))
		tilt := math.Atan2(0.33*rAvg, 0.46*h)
		mspdAddOrientedBox(mats.trim, mid, mspdV3(0.06*rAvg, span, 0.025*rAvg), 0, -ang+math.Pi*0.5, -tilt)
	}

	// 4. Recessed side hatch door on the +Z face (angled slightly with hull taper).
	hatchY := 0.47 * h
	hatchZ := 0.91 * rz
	hatchW := 0.52 * rx
	hatchH := 0.36 * h
	hatchSlope := 0.17 // outward lean matching hull contour

	// Outer armored hatch frame bezel.
	frameT := 0.055 * rAvg
	frameD := 0.09 * rAvg
	mspdAddOrientedBox(mats.armor, mspdV3(-hatchW*0.5, hatchY, hatchZ), mspdV3(frameT, hatchH+frameT, frameD), hatchSlope, 0, 0)
	mspdAddOrientedBox(mats.armor, mspdV3(hatchW*0.5, hatchY, hatchZ), mspdV3(frameT, hatchH+frameT, frameD), hatchSlope, 0, 0)
	mspdAddOrientedBox(mats.armor, mspdV3(0, hatchY+hatchH*0.5, hatchZ-math.Sin(hatchSlope)*hatchH*0.5), mspdV3(hatchW+frameT, frameT, frameD), hatchSlope, 0, 0)
	mspdAddOrientedBox(mats.armor, mspdV3(0, hatchY-hatchH*0.5, hatchZ+math.Sin(hatchSlope)*hatchH*0.5), mspdV3(hatchW+frameT, frameT, frameD), hatchSlope, 0, 0)

	// Recessed dark bulkhead backing inside the hatch opening.
	mspdAddOrientedBox(mats.heatshield, mspdV3(0, hatchY, hatchZ-0.055*rAvg), mspdV3(hatchW-frameT*0.4, hatchH-frameT*0.4, 0.04*rAvg), hatchSlope, 0, 0)

	// Hinged hatch door slab (pivots open around left edge by opts.HatchOpen).
	openAngle := opts.HatchOpen * (math.Pi * 0.58)
	hingeX := -hatchW * 0.46
	hingeZ := hatchZ + 0.02*rAvg
	doorW := hatchW * 0.88
	doorH := hatchH * 0.88
	doorCenterX := hingeX + math.Cos(openAngle)*(doorW*0.5)
	doorCenterZ := hingeZ + math.Sin(openAngle)*(doorW*0.5)

	mspdAddOrientedBox(mats.hull,
		mspdV3(doorCenterX, hatchY, doorCenterZ),
		mspdV3(doorW, doorH, 0.05*rAvg),
		hatchSlope*math.Cos(openAngle), -openAngle, 0)
	// Hazard-orange stripe across hatch door.
	mspdAddOrientedBox(mats.trim,
		mspdV3(doorCenterX+math.Sin(openAngle)*0.022*rAvg, hatchY-doorH*0.26, doorCenterZ+math.Cos(openAngle)*0.022*rAvg),
		mspdV3(doorW*0.86, doorH*0.14, 0.022*rAvg),
		hatchSlope*math.Cos(openAngle), -openAngle, 0)
	// Grab handle bar on right side of hatch door.
	handleX := hingeX + math.Cos(openAngle)*(doorW*0.78) + math.Sin(openAngle)*(0.055*rAvg)
	handleZ := hingeZ + math.Sin(openAngle)*(doorW*0.78) + math.Cos(openAngle)*(0.055*rAvg)
	mspdAddOrientedBox(mats.armor,
		mspdV3(handleX, hatchY, handleZ),
		mspdV3(0.03*rAvg, doorH*0.32, 0.035*rAvg),
		hatchSlope*math.Cos(openAngle), -openAngle, 0)
	// Small beacon status bar above hatch.
	mspdAddOrientedBox(mats.beacon,
		mspdV3(0, hatchY+hatchH*0.5+frameT*0.8, hatchZ-math.Sin(hatchSlope)*hatchH*0.5+0.02*rAvg),
		mspdV3(hatchW*0.34, 0.026*h, 0.03*rAvg),
		hatchSlope, 0, 0)

	// 5. Armored viewport window on upper +Z / -Z faces.
	for _, side := range []float64{1.0, -1.0} {
		vpY := 0.72 * h
		if side < 0 {
			vpY = 0.56 * h
		}
		vpR := 0.71 * rz
		if side < 0 {
			vpR = 0.87 * rz
		}
		vpW := 0.34 * rx
		vpH := 0.13 * h
		vpSlope := 0.34 * side
		if side < 0 {
			vpSlope = -0.22
		}
		// Viewport bezel collar.
		mspdAddOrientedBox(mats.armor, mspdV3(0, vpY, side*vpR), mspdV3(vpW+0.06*rAvg, vpH+0.05*rAvg, 0.075*rAvg), vpSlope, 0, 0)
		// Tinted viewport glass pane.
		mspdAddOrientedBox(mats.glass, mspdV3(0, vpY, side*(vpR+0.024*rAvg)), mspdV3(vpW, vpH, 0.045*rAvg), vpSlope, 0, 0)
	}

	// 6. Retro-thruster pods radially mounted around the lower-mid hull.
	for i := 0; i < opts.Thrusters; i++ {
		ang := math.Pi*0.25 + 2.0*math.Pi*float64(i)/float64(opts.Thrusters)
		ca, sa := math.Cos(ang), math.Sin(ang)
		podX := ca * 0.99 * rx
		podZ := sa * 0.99 * rz
		podY := 0.36 * h
		podR := 0.115 * rAvg
		podH := 0.20 * h

		// Streamlined thruster fairing housing.
		mspdAddFrustum(mats.armor, mspdV3(podX, podY, podZ), podR*0.85, podR*0.55, podH, 10)
		// Top fairing cap.
		mspdAddSphere(mats.hull, mspdV3(podX, podY+podH, podZ), podR*0.55, 8, 6)
		// Flared rocket bell nozzle pointing downward-outward.
		nozzleTop := mspdV3(podX, podY+0.01*h, podZ)
		nozzleBot := mspdV3(podX+ca*0.045*rAvg, podY-0.11*h, podZ+sa*0.045*rAvg)
		mspdAddCylinderBetween(mats.heatshield, nozzleBot, nozzleTop, podR*0.92, podR*0.48, 12)
		// Hazard stripe collar on thruster fairing.
		mspdAddFrustum(mats.trim, mspdV3(podX, podY+podH*0.55, podZ), podR*0.74, podR*0.66, podH*0.18, 10)
	}

	// 7. Top recovery cap, comms whip antenna, and flashing locator beacon.
	mspdAddFrustum(mats.armor, mspdV3(0, 0.895*h, 0), 0.35*rAvg, 0.25*rAvg, 0.055*h, mspdClampInt(segs, 12, 32))
	// Flashing locator beacon dome at apex.
	beaconBaseY := 0.95 * h
	mspdAddFrustum(mats.armor, mspdV3(0, beaconBaseY, 0), 0.10*rAvg, 0.09*rAvg, 0.025*h, 12)
	mspdAddSphere(mats.beacon, mspdV3(0, beaconBaseY+0.032*h, 0), 0.072*rAvg, 12, 8)
	// Protective beacon guard struts.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		mspdAddCylinderBetween(mats.armor,
			mspdV3(ca*0.095*rAvg, beaconBaseY+0.01*h, sa*0.095*rAvg),
			mspdV3(ca*0.03*rAvg, beaconBaseY+0.068*h, sa*0.03*rAvg),
			0.011*rAvg, 0.011*rAvg, 6)
	}
	// Offset comms whip antenna.
	antX, antZ := -0.18*rx, -0.14*rz
	mspdAddCylinderBetween(mats.armor,
		mspdV3(antX, 0.92*h, antZ),
		mspdV3(antX-0.05*rx, 1.04*h, antZ-0.04*rz),
		0.016*rAvg, 0.007*rAvg, 6)

	// 8. Seed-driven micro-greeble sensor boxes & hull lugs.
	lugCount := 6 + rng.Intn(5)
	for i := 0; i < lugCount; i++ {
		ang := rng.Float64() * 2.0 * math.Pi
		// Keep clear of main hatch face (+Z).
		if math.Sin(ang) > 0.65 && math.Abs(math.Cos(ang)) < 0.55 {
			ang += math.Pi
		}
		t := 0.34 + 0.38*rng.Float64()
		radScale := 0.99 - 0.52*(t-0.28)
		lx := math.Cos(ang) * radScale * rx
		lz := math.Sin(ang) * radScale * rz
		mspdAddOrientedBox(mats.armor,
			mspdV3(lx, t*h, lz),
			mspdV3(0.065*rAvg, 0.04*h, 0.045*rAvg),
			0, -ang+math.Pi*0.5, 0)
	}
}

// ============================================================================
// Style 2: Orbital Drop Pod (pentagonal shock-trooper assault pod)
// ============================================================================

func mspdBuildDropPod(opts mspdOptions, rng *mspdRNG, mats *mspdMaterials) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	h := opts.Height
	rAvg := 0.5 * (rx + rz)
	const sides = 5

	// 1. Heavy pentagonal nosecone / ablative impact heat shield at base (y = 0 .. 0.24*h).
	noseRings := []mspdLatheRing{
		{y: 0.0, rx: 0.0, rz: 0.0},
		{y: 0.04 * h, rx: 0.34 * rx, rz: 0.34 * rz},
		{y: 0.11 * h, rx: 0.72 * rx, rz: 0.72 * rz},
		{y: 0.19 * h, rx: 0.98 * rx, rz: 0.98 * rz},
		{y: 0.24 * h, rx: 0.95 * rx, rz: 0.95 * rz},
		{y: 0.24 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.heatshield, noseRings, sides, true)

	// 2. Interior central shock-harness column & floor deck (visible when petal doors deploy).
	mspdAddFrustum(mats.armor, mspdV3(0, 0.23*h, 0), 0.74*rAvg, 0.70*rAvg, 0.04*h, sides)
	mspdAddFrustum(mats.armor, mspdV3(0, 0.26*h, 0), 0.18*rAvg, 0.16*rAvg, 0.52*h, 10)
	// Interior roll-cage bulkhead ring & harness seats.
	mspdAddFrustum(mats.heatshield, mspdV3(0, 0.76*h, 0), 0.62*rAvg, 0.58*rAvg, 0.05*h, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i)*2.0*math.Pi/float64(sides) + math.Pi/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		mspdAddOrientedBox(mats.armor,
			mspdV3(ca*0.26*rx, 0.46*h, sa*0.26*rz),
			mspdV3(0.20*rAvg, 0.24*h, 0.08*rAvg),
			0, -ang+math.Pi*0.5, 0)
	}

	// 3. Five heavy exterior armored structural ribs + landing crush-struts + upper braking fins.
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Lower impact crush-strut footpad at y = 0.
		footX, footZ := ca*0.86*rx, sa*0.86*rz
		mspdAddOrientedBox(mats.armor, mspdV3(footX, 0.025*h, footZ), mspdV3(0.20*rAvg, 0.05*h, 0.24*rAvg), 0, -ang, 0)
		mspdAddCylinderBetween(mats.armor,
			mspdV3(footX, 0.04*h, footZ),
			mspdV3(ca*0.98*rx, 0.24*h, sa*0.98*rz),
			0.055*rAvg, 0.065*rAvg, 8)

		// Main tapered armored vertical rib running from base (0.20*h) to thruster crown (0.86*h).
		pBot := mspdV3(ca*0.98*rx, 0.20*h, sa*0.98*rz)
		pMid := mspdV3(ca*0.94*rx, 0.54*h, sa*0.94*rz)
		pTop := mspdV3(ca*0.70*rx, 0.86*h, sa*0.70*rz)

		ribW := 0.16 * rAvg
		ribD := 0.14 * rAvg
		mspdAddStrutBox(mats.armor, pBot, pMid, ribW, ribD)
		mspdAddStrutBox(mats.armor, pMid, pTop, ribW*0.92, ribD*0.92)

		// Hazard-orange tactical chevron plate on each rib.
		mspdAddOrientedBox(mats.trim,
			mspdV3(ca*0.99*rx, 0.44*h, sa*0.99*rz),
			mspdV3(ribW*0.72, 0.12*h, 0.035*rAvg),
			0, -ang+math.Pi*0.5, 0)

		// Aerodynamic braking fin projecting outward from upper rib.
		finIn := mspdV3(ca*0.80*rx, 0.72*h, sa*0.80*rz)
		finOut := mspdV3(ca*1.16*rx, 0.80*h, sa*1.16*rz)
		finMid := mspdV3Scale(mspdV3Add(finIn, finOut), 0.5)
		finSpan := mspdV3Len(mspdV3Sub(finOut, finIn))
		mspdAddOrientedBox(mats.armor, finMid, mspdV3(0.055*rAvg, 0.15*h, finSpan), -0.22, -ang+math.Pi*0.5, 0)
		// Orange leading-edge tip on braking fin.
		mspdAddOrientedBox(mats.trim,
			mspdV3(ca*1.15*rx, 0.80*h, sa*1.15*rz),
			mspdV3(0.062*rAvg, 0.14*h, 0.04*rAvg),
			-0.22, -ang+math.Pi*0.5, 0)
	}

	// 4. Five hinged petal blast doors positioned between the 5 armored ribs.
	// At hatchOpen=0 the petals close tightly against the ribs; at hatchOpen=1 they swing outward ~82 degrees.
	petalH := 0.54 * h
	baseR := 0.82 * rAvg
	topR := 0.62 * rAvg
	baseLean := math.Atan2(baseR-topR, petalH) // inward lean when closed
	swingOut := opts.HatchOpen * (math.Pi * 0.45)

	for i := 0; i < sides; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Hinge pivot at bottom of petal.
		hingeX := ca * 0.84 * rx
		hingeZ := sa * 0.84 * rz
		hingeY := 0.24 * h

		// Hydraulic hinge knuckle cylinder along tangent.
		tx, tz := -sa, ca
		mspdAddCylinderBetween(mats.armor,
			mspdV3(hingeX-tx*0.20*rAvg, hingeY, hingeZ-tz*0.20*rAvg),
			mspdV3(hingeX+tx*0.20*rAvg, hingeY, hingeZ+tz*0.20*rAvg),
			0.036*rAvg, 0.036*rAvg, 8)

		// Petal orientation: tilted inward by baseLean when closed, swinging outward by swingOut.
		tiltOut := swingOut - baseLean
		halfH := petalH * 0.5
		radialShift := math.Sin(tiltOut) * halfH
		vertShift := math.Cos(tiltOut) * halfH

		cx := hingeX + ca*radialShift
		cz := hingeZ + sa*radialShift
		cy := hingeY + vertShift

		petalW := 2.0 * 0.72 * rAvg * math.Sin(math.Pi/float64(sides)) * 0.88
		// Main armored petal hull plate.
		mspdAddOrientedBox(mats.hull,
			mspdV3(cx, cy, cz),
			mspdV3(petalW, petalH, 0.075*rAvg),
			tiltOut, -ang+math.Pi*0.5, 0)
		// Outer beveled blast armor reinforcement slab.
		outOff := 0.042 * rAvg
		mspdAddOrientedBox(mats.armor,
			mspdV3(cx+ca*outOff*math.Cos(tiltOut), cy-outOff*math.Sin(tiltOut), cz+sa*outOff*math.Cos(tiltOut)),
			mspdV3(petalW*0.74, petalH*0.64, 0.04*rAvg),
			tiltOut, -ang+math.Pi*0.5, 0)
		// Hazard warning stripe along lower petal lip.
		lipShift := 0.16 * petalH
		lx := hingeX + ca*(math.Sin(tiltOut)*lipShift+outOff*1.05*math.Cos(tiltOut))
		lz := hingeZ + sa*(math.Sin(tiltOut)*lipShift+outOff*1.05*math.Cos(tiltOut))
		ly := hingeY + math.Cos(tiltOut)*lipShift - outOff*1.05*math.Sin(tiltOut)
		mspdAddOrientedBox(mats.trim,
			mspdV3(lx, ly, lz),
			mspdV3(petalW*0.84, 0.07*petalH, 0.028*rAvg),
			tiltOut, -ang+math.Pi*0.5, 0)

		// Small armored slit viewport on the front petal (i == 0).
		if i == 0 {
			vpShift := 0.72 * petalH
			vx := hingeX + ca*(math.Sin(tiltOut)*vpShift+outOff*1.15*math.Cos(tiltOut))
			vz := hingeZ + sa*(math.Sin(tiltOut)*vpShift+outOff*1.15*math.Cos(tiltOut))
			vy := hingeY + math.Cos(tiltOut)*vpShift - outOff*1.15*math.Sin(tiltOut)
			mspdAddOrientedBox(mats.glass,
				mspdV3(vx, vy, vz),
				mspdV3(petalW*0.44, 0.09*petalH, 0.03*rAvg),
				tiltOut, -ang+math.Pi*0.5, 0)
		}
	}

	// 5. Heavy top thruster crown & retro-braking engine bells.
	crownRings := []mspdLatheRing{
		{y: 0.78 * h, rx: 0.72 * rx, rz: 0.72 * rz},
		{y: 0.85 * h, rx: 0.76 * rx, rz: 0.76 * rz},
		{y: 0.92 * h, rx: 0.60 * rx, rz: 0.60 * rz},
		{y: 0.96 * h, rx: 0.42 * rx, rz: 0.42 * rz},
		{y: 0.96 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.armor, crownRings, 10, true)

	// Retro-braking thruster bells mounted around the crown perimeter.
	for i := 0; i < opts.Thrusters; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(opts.Thrusters)
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx := ca * 0.66 * rx
		tz := sa * 0.66 * rz
		mspdAddCylinderBetween(mats.heatshield,
			mspdV3(tx+ca*0.09*rAvg, 0.88*h, tz+sa*0.09*rAvg),
			mspdV3(tx, 0.82*h, tz),
			0.095*rAvg, 0.055*rAvg, 10)
	}

	// Central drogue-chute cap and tactical red beacon on top.
	mspdAddFrustum(mats.hull, mspdV3(0, 0.955*h, 0), 0.34*rAvg, 0.24*rAvg, 0.045*h, 10)
	mspdAddSphere(mats.beacon, mspdV3(0, 1.005*h, 0), 0.065*rAvg, 10, 8)

	// Seed-driven armor bolt canisters on crown.
	canisters := 3 + rng.Intn(4)
	for i := 0; i < canisters; i++ {
		ang := rng.Float64() * 2.0 * math.Pi
		cx, cz := math.Cos(ang)*0.48*rx, math.Sin(ang)*0.48*rz
		mspdAddFrustum(mats.armor, mspdV3(cx, 0.93*h, cz), 0.045*rAvg, 0.04*rAvg, 0.05*h, 8)
	}
}

// ============================================================================
// Style 3: Orbital Re-Entry Crew Capsule (conical Apollo/Dragon inspired)
// ============================================================================

func mspdBuildCapsule(opts mspdOptions, rng *mspdRNG, mats *mspdMaterials) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	h := opts.Height
	segs := opts.Segments
	rAvg := 0.5 * (rx + rz)

	// 1. Broad curved spherical-segment tiled thermal heat shield base (y = 0 .. 0.19*h).
	shieldRings := []mspdLatheRing{
		{y: 0.0, rx: 0.0, rz: 0.0},
		{y: 0.015 * h, rx: 0.35 * rx, rz: 0.35 * rz},
		{y: 0.045 * h, rx: 0.66 * rx, rz: 0.66 * rz},
		{y: 0.095 * h, rx: 0.90 * rx, rz: 0.90 * rz},
		{y: 0.145 * h, rx: 1.00 * rx, rz: 1.00 * rz},
		{y: 0.19 * h, rx: 0.98 * rx, rz: 0.98 * rz},
		{y: 0.19 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.heatshield, shieldRings, segs, false)

	// Individual raised ablative thermal tiles around the lower skirt perimeter.
	tileCount := mspdClampInt(segs, 12, 32)
	for i := 0; i < tileCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(tileCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		tw := (2.0 * math.Pi * rAvg / float64(tileCount)) * 0.78
		th := (0.048 + 0.008*rng.Float64()) * h
		mspdAddOrientedBox(mats.heatshield,
			mspdV3(ca*0.995*rx, 0.155*h, sa*0.995*rz),
			mspdV3(tw, th, 0.036*rAvg),
			0, -ang+math.Pi*0.5, 0.12)
	}

	// 2. Classic truncated-cone crew pressure hull (y = 0.185*h .. 0.76*h).
	coneRings := []mspdLatheRing{
		{y: 0.185 * h, rx: 0.97 * rx, rz: 0.97 * rz},
		{y: 0.24 * h, rx: 0.95 * rx, rz: 0.95 * rz},
		{y: 0.42 * h, rx: 0.82 * rx, rz: 0.82 * rz},
		{y: 0.60 * h, rx: 0.67 * rx, rz: 0.67 * rz},
		{y: 0.74 * h, rx: 0.54 * rx, rz: 0.54 * rz},
		{y: 0.78 * h, rx: 0.46 * rx, rz: 0.46 * rz},
		{y: 0.78 * h, rx: 0.0, rz: 0.0},
	}
	mspdAddLathe(mats.hull, coneRings, segs, false)

	// 3. Recovery orange collar band & service rim accent.
	orangeCollar := []mspdLatheRing{
		{y: 0.205 * h, rx: 0.972 * rx, rz: 0.972 * rz},
		{y: 0.248 * h, rx: 0.958 * rx, rz: 0.958 * rz},
	}
	mspdAddLathe(mats.trim, orangeCollar, segs, false)

	shoulderTrim := []mspdLatheRing{
		{y: 0.725 * h, rx: 0.562 * rx, rz: 0.562 * rz},
		{y: 0.755 * h, rx: 0.525 * rx, rz: 0.525 * rz},
	}
	mspdAddLathe(mats.trim, shoulderTrim, segs, false)

	// 4. Parachute bay shoulder housing & umbilical raceway fairing.
	mspdAddFrustum(mats.armor, mspdV3(0, 0.77*h, 0), 0.45*rAvg, 0.39*rAvg, 0.095*h, segs)
	// Four recessed parachute mortar canisters on the shoulder deck.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		mspdAddFrustum(mats.heatshield, mspdV3(ca*0.34*rx, 0.84*h, sa*0.34*rz), 0.055*rAvg, 0.05*rAvg, 0.045*h, 10)
	}
	// External umbilical raceway spine running down the -Z conical wall.
	pTop := mspdV3(0, 0.74*h, -0.55*rz)
	pBot := mspdV3(0, 0.22*h, -0.96*rz)
	mspdAddStrutBox(mats.armor, pBot, pTop, 0.14*rAvg, 0.08*rAvg)

	// 5. Top docking collar, capture latches, and hinged forward docking hatch.
	dockY := 0.865 * h
	dockR := 0.33 * rAvg
	dockH := 0.095 * h
	mspdAddFrustum(mats.armor, mspdV3(0, dockY, 0), dockR, dockR*0.96, dockH, segs)
	// Inner pressurized ring lip.
	mspdAddFrustum(mats.hull, mspdV3(0, dockY+dockH, 0), dockR*0.92, dockR*0.86, 0.025*h, segs)

	// 8 radial docking capture latches & alignment guide petals around the collar.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		mspdAddOrientedBox(mats.armor,
			mspdV3(ca*dockR*0.98, dockY+dockH*0.82, sa*dockR*0.98),
			mspdV3(0.05*rAvg, 0.06*h, 0.055*rAvg),
			0, -ang+math.Pi*0.5, 0)
		if i%2 == 0 {
			// Alignment guide petal tilted inward.
			mspdAddOrientedBox(mats.trim,
				mspdV3(ca*dockR*0.86, dockY+dockH+0.03*h, sa*dockR*0.86),
				mspdV3(0.09*rAvg, 0.05*h, 0.025*rAvg),
				0, -ang+math.Pi*0.5, -0.35)
		}
	}

	// Hinged top docking hatch cover (swings open up to 75 degrees with opts.HatchOpen).
	openAng := opts.HatchOpen * (math.Pi * 0.42)
	hatchY := dockY + dockH + 0.022*h
	hingeZ := -dockR * 0.78
	lidR := dockR * 0.78
	lidCenterZ := hingeZ + math.Cos(openAng)*lidR
	lidCenterY := hatchY + math.Sin(openAng)*lidR
	mspdAddOrientedBox(mats.hull,
		mspdV3(0, lidCenterY, lidCenterZ),
		mspdV3(lidR*1.55, 0.035*h, lidR*1.55),
		-openAng, 0, 0)

	// Cyan-teal docking alignment beacon lights around the upper collar.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		mspdAddSphere(mats.beacon, mspdV3(ca*dockR*1.04, dockY+dockH*0.5, sa*dockR*1.04), 0.032*rAvg, 8, 6)
	}

	// 6. Three beveled circular porthole windows recessed into the conical sidewall.
	coneSlope := math.Atan2(0.41*rAvg, 0.50*h)
	portholeAngles := []float64{math.Pi * 0.5, math.Pi * 0.14, math.Pi * 0.86}
	for _, ang := range portholeAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		py := 0.50 * h
		px, pz := ca*0.75*rx, sa*0.75*rz
		// Outward normal direction of cone wall at angle ang.
		nx := ca * math.Cos(coneSlope)
		ny := math.Sin(coneSlope)
		nz := sa * math.Cos(coneSlope)
		nDir := mspdV3Norm(mspdV3(nx, ny, nz))

		pInner := mspdV3Add(mspdV3(px, py, pz), mspdV3Scale(nDir, -0.02*rAvg))
		pOuter := mspdV3Add(mspdV3(px, py, pz), mspdV3Scale(nDir, 0.055*rAvg))
		pGlass := mspdV3Add(mspdV3(px, py, pz), mspdV3Scale(nDir, 0.062*rAvg))

		// Armored porthole bezel cylinder.
		mspdAddCylinderBetween(mats.armor, pInner, pOuter, 0.14*rAvg, 0.12*rAvg, 14)
		// Tinted porthole glass pane.
		mspdAddCylinderBetween(mats.glass, pOuter, pGlass, 0.10*rAvg, 0.095*rAvg, 14)
	}

	// 7. RCS vernier thruster clusters around the lower-mid hull.
	for i := 0; i < opts.Thrusters; i++ {
		ang := math.Pi*0.25 + 2.0*math.Pi*float64(i)/float64(opts.Thrusters)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cy := 0.34 * h
		cx := ca * 0.88 * rx
		cz := sa * 0.88 * rz
		// Armored RCS quad housing block.
		mspdAddOrientedBox(mats.armor,
			mspdV3(cx, cy, cz),
			mspdV3(0.14*rAvg, 0.11*h, 0.11*rAvg),
			0, -ang+math.Pi*0.5, -coneSlope)
		// Four mini attitude-control nozzle cones (up, down, left, right).
		tx, tz := -sa, ca
		nozzleOffsets := [][3]float64{
			{0, 0.06 * h, 0},
			{0, -0.06 * h, 0},
			{tx * 0.075 * rAvg, 0, tz * 0.075 * rAvg},
			{-tx * 0.075 * rAvg, 0, -tz * 0.075 * rAvg},
		}
		for _, off := range nozzleOffsets {
			base := mspdV3(cx+ca*0.04*rAvg, cy, cz+sa*0.04*rAvg)
			tip := mspdV3(float64(base.X)+off[0]+ca*0.03*rAvg, float64(base.Y)+off[1], float64(base.Z)+off[2]+sa*0.03*rAvg)
			mspdAddCylinderBetween(mats.heatshield, base, tip, 0.022*rAvg, 0.036*rAvg, 8)
		}
	}

	// 8. Seed-driven telemetry whip antennas & hull access panels.
	antCount := 2 + rng.Intn(2)
	for i := 0; i < antCount; i++ {
		ang := -math.Pi*0.35 - float64(i)*math.Pi*0.3
		ca, sa := math.Cos(ang), math.Sin(ang)
		base := mspdV3(ca*0.56*rx, 0.73*h, sa*0.56*rz)
		tip := mspdV3(ca*0.78*rx, 0.90*h, sa*0.78*rz)
		mspdAddCylinderBetween(mats.armor, base, tip, 0.015*rAvg, 0.007*rAvg, 6)
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mspdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mspdLatheRing struct {
	y  float64
	rx float64
	rz float64
}

func mspdV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mspdV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mspdV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mspdV3Scale(v math3d.Vec3, s float64) math3d.Vec3 {
	fs := float32(s)
	return math3d.Vec3{X: v.X * fs, Y: v.Y * fs, Z: v.Z * fs}
}

func mspdV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mspdV3Len(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
}

func mspdV3Norm(v math3d.Vec3) math3d.Vec3 {
	l := mspdV3Len(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (s *mspdSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mspdV3Norm(n))
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mspdSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3) {
	n = mspdV3Norm(n)
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mspdRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	return mspdV3(x, y, z)
}

func mspdAddOrientedBox(sub *mspdSubmesh, center, size math3d.Vec3, rx, ry, rz float64) {
	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}

	xform := func(x, y, z float64) math3d.Vec3 {
		return mspdV3Add(center, mspdRotateEuler(mspdV3(x, y, z), rx, ry, rz))
	}
	xnorm := func(x, y, z float64) math3d.Vec3 {
		return mspdV3Norm(mspdRotateEuler(mspdV3(x, y, z), rx, ry, rz))
	}

	// +Z front
	sub.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), xnorm(0, 0, 1))
	// -Z back
	sub.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), xnorm(0, 0, -1))
	// +X right
	sub.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), xnorm(1, 0, 0))
	// -X left
	sub.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), xnorm(-1, 0, 0))
	// +Y top
	sub.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), xnorm(0, 1, 0))
	// -Y bottom
	sub.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), xnorm(0, -1, 0))
}

// mspdAddStrutBox builds a rectangular beam connecting a to b with cross-section (width, depth).
func mspdAddStrutBox(sub *mspdSubmesh, a, b math3d.Vec3, width, depth float64) {
	dir := mspdV3Sub(b, a)
	length := mspdV3Len(dir)
	if length < 1e-6 || width <= 1e-6 || depth <= 1e-6 {
		return
	}
	yAxis := mspdV3Norm(dir)
	// Prefer outward radial vector for depth axis when possible.
	mid := mspdV3Scale(mspdV3Add(a, b), 0.5)
	ref := mspdV3(float64(mid.X), 0, float64(mid.Z))
	if mspdV3Len(ref) < 1e-5 {
		ref = mspdV3(0, 0, 1)
	}
	xAxis := mspdV3Cross(yAxis, ref)
	if mspdV3Len(xAxis) < 1e-5 {
		xAxis = mspdV3Cross(yAxis, mspdV3(1, 0, 0))
	}
	xAxis = mspdV3Norm(xAxis)
	zAxis := mspdV3Norm(mspdV3Cross(xAxis, yAxis))

	hw := width * 0.5
	hd := depth * 0.5
	hl := length * 0.5
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return mspdV3Add(mid, mspdV3Add(mspdV3Add(mspdV3Scale(xAxis, sx), mspdV3Scale(yAxis, sy)), mspdV3Scale(zAxis, sz)))
	}
	negX := mspdV3Scale(xAxis, -1)
	negY := mspdV3Scale(yAxis, -1)
	negZ := mspdV3Scale(zAxis, -1)

	sub.addQuad(pt(-hw, -hl, hd), pt(hw, -hl, hd), pt(hw, hl, hd), pt(-hw, hl, hd), zAxis)
	sub.addQuad(pt(hw, -hl, -hd), pt(-hw, -hl, -hd), pt(-hw, hl, -hd), pt(hw, hl, -hd), negZ)
	sub.addQuad(pt(hw, -hl, hd), pt(hw, -hl, -hd), pt(hw, hl, -hd), pt(hw, hl, hd), xAxis)
	sub.addQuad(pt(-hw, -hl, -hd), pt(-hw, -hl, hd), pt(-hw, hl, hd), pt(-hw, hl, -hd), negX)
	sub.addQuad(pt(-hw, hl, hd), pt(hw, hl, hd), pt(hw, hl, -hd), pt(-hw, hl, -hd), yAxis)
	sub.addQuad(pt(-hw, -hl, -hd), pt(hw, -hl, -hd), pt(hw, -hl, hd), pt(-hw, -hl, hd), negY)
}

func mspdAddFrustum(sub *mspdSubmesh, baseCenter math3d.Vec3, rBot, rTop, height float64, segs int) {
	if height <= 1e-6 || segs < 3 {
		return
	}
	topCenter := mspdV3(float64(baseCenter.X), float64(baseCenter.Y)+height, float64(baseCenter.Z))
	mspdAddCylinderBetween(sub, baseCenter, topCenter, rBot, rTop, segs)
}

func mspdAddCylinderBetween(sub *mspdSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	if segs < 3 {
		segs = 6
	}
	dir := mspdV3Sub(b, a)
	length := mspdV3Len(dir)
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	yAxis := mspdV3Norm(dir)
	ref := mspdV3(0, 1, 0)
	if math.Abs(float64(yAxis.Y)) > 0.95 {
		ref = mspdV3(1, 0, 0)
	}
	xAxis := mspdV3Norm(mspdV3Cross(ref, yAxis))
	zAxis := mspdV3Norm(mspdV3Cross(yAxis, xAxis))

	slope := (rA - rB) / length
	ringPos := func(c math3d.Vec3, r, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return mspdV3Add(c, mspdV3Add(mspdV3Scale(xAxis, ca*r), mspdV3Scale(zAxis, sa*r)))
	}
	ringNorm := func(ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mspdV3Add(mspdV3Scale(xAxis, ca), mspdV3Scale(zAxis, sa))
		return mspdV3Norm(mspdV3Add(rad, mspdV3Scale(yAxis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		p0 := ringPos(a, rA, ang0)
		p1 := ringPos(a, rA, ang1)
		p2 := ringPos(b, rB, ang1)
		p3 := ringPos(b, rB, ang0)
		n0 := ringNorm(ang0)
		n1 := ringNorm(ang1)

		i0 := sub.addVertex(p0, n0, u0, 0)
		i1 := sub.addVertex(p1, n1, u1, 0)
		i2 := sub.addVertex(p2, n1, u1, 1)
		i3 := sub.addVertex(p3, n0, u0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	// Bottom cap (at a, normal -yAxis).
	if rA > 1e-6 {
		negY := mspdV3Scale(yAxis, -1)
		cIdx := sub.addVertex(a, negY, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(a, rA, ang0), negY, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(a, rA, ang1), negY, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}

	// Top cap (at b, normal +yAxis).
	if rB > 1e-6 {
		cIdx := sub.addVertex(b, yAxis, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(b, rB, ang0), yAxis, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(b, rB, ang1), yAxis, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

func mspdAddSphere(sub *mspdSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi
		phi1 := v1 * math.Pi
		y0, sr0 := math.Cos(phi0), math.Sin(phi0)
		y1, sr1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			n00 := mspdV3(sr0*math.Cos(th0), y0, sr0*math.Sin(th0))
			n10 := mspdV3(sr0*math.Cos(th1), y0, sr0*math.Sin(th1))
			n11 := mspdV3(sr1*math.Cos(th1), y1, sr1*math.Sin(th1))
			n01 := mspdV3(sr1*math.Cos(th0), y1, sr1*math.Sin(th0))

			p00 := mspdV3Add(center, mspdV3Scale(n00, radius))
			p10 := mspdV3Add(center, mspdV3Scale(n10, radius))
			p11 := mspdV3Add(center, mspdV3Scale(n11, radius))
			p01 := mspdV3Add(center, mspdV3Scale(n01, radius))

			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u1, v0)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i11, i01)
			}
		}
	}
}

// mspdAddLathe sweeps an elliptical profile around the Y axis.
// When flatSides is true, each panel uses its face normal (sharp armored edges).
func mspdAddLathe(sub *mspdSubmesh, rings []mspdLatheRing, segs int, flatSides bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	for r := 0; r < len(rings)-1; r++ {
		a, b := rings[r], rings[r+1]
		if a.rx <= 1e-6 && a.rz <= 1e-6 && b.rx <= 1e-6 && b.rz <= 1e-6 {
			continue
		}
		v0 := float64(r) / float64(len(rings)-1)
		v1 := float64(r+1) / float64(len(rings)-1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			ang0 := u0 * 2.0 * math.Pi
			ang1 := u1 * 2.0 * math.Pi

			p00 := mspdV3(math.Cos(ang0)*a.rx, a.y, math.Sin(ang0)*a.rz)
			p10 := mspdV3(math.Cos(ang1)*a.rx, a.y, math.Sin(ang1)*a.rz)
			p11 := mspdV3(math.Cos(ang1)*b.rx, b.y, math.Sin(ang1)*b.rz)
			p01 := mspdV3(math.Cos(ang0)*b.rx, b.y, math.Sin(ang0)*b.rz)

			// Degenerate bottom pole (a.rx == 0).
			if a.rx <= 1e-6 && a.rz <= 1e-6 {
				cross := mspdV3Cross(mspdV3Sub(p01, p00), mspdV3Sub(p11, p00))
				faceN := mspdV3Norm(cross)
				if mspdV3Len(cross) < 1e-9 {
					faceN = mspdV3(0, -1, 0)
				}
				i0 := sub.addVertex(p00, faceN, 0.5*(u0+u1), v0)
				i1 := sub.addVertex(p01, faceN, u0, v1)
				i2 := sub.addVertex(p11, faceN, u1, v1)
				sub.indices = append(sub.indices, i0, i1, i2)
				continue
			}

			// Degenerate top pole (b.rx == 0).
			if b.rx <= 1e-6 && b.rz <= 1e-6 {
				cross := mspdV3Cross(mspdV3Sub(p01, p00), mspdV3Sub(p10, p00))
				faceN := mspdV3Norm(cross)
				if mspdV3Len(cross) < 1e-9 {
					faceN = mspdV3(0, 1, 0)
				}
				i0 := sub.addVertex(p00, faceN, u0, v0)
				i1 := sub.addVertex(p01, faceN, 0.5*(u0+u1), v1)
				i2 := sub.addVertex(p10, faceN, u1, v0)
				sub.indices = append(sub.indices, i0, i1, i2)
				continue
			}

			if flatSides {
				e1 := mspdV3Sub(p01, p00)
				e2 := mspdV3Sub(p10, p00)
				n := mspdV3Norm(mspdV3Cross(e1, e2))
				i00 := sub.addVertex(p00, n, u0, v0)
				i10 := sub.addVertex(p10, n, u1, v0)
				i11 := sub.addVertex(p11, n, u1, v1)
				i01 := sub.addVertex(p01, n, u0, v1)
				sub.indices = append(sub.indices, i00, i01, i11, i00, i11, i10)
			} else {
				dy := b.y - a.y
				drx := b.rx - a.rx
				drz := b.rz - a.rz
				nAt := func(ang float64) math3d.Vec3 {
					ca, sa := math.Cos(ang), math.Sin(ang)
					dr := 0.5 * (drx + drz)
					return mspdV3Norm(mspdV3(ca*dy, -dr, sa*dy))
				}
				n0 := nAt(ang0)
				n1 := nAt(ang1)
				i00 := sub.addVertex(p00, n0, u0, v0)
				i10 := sub.addVertex(p10, n1, u1, v0)
				i11 := sub.addVertex(p11, n1, u1, v1)
				i01 := sub.addVertex(p01, n0, u0, v1)
				sub.indices = append(sub.indices, i00, i01, i11, i00, i11, i10)
			}
		}
	}
}

func mspdGroundAssembly(mats *mspdMaterials) {
	subs := []*mspdSubmesh{mats.hull, mats.trim, mats.heatshield, mats.armor, mats.glass, mats.beacon}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// ============================================================================
// Deterministic PRNG & Utility Helpers
// ============================================================================

type mspdRNG struct {
	state uint64
}

func mspdNewRNG(seed int64) *mspdRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mspdRNG{state: s}
}

func (r *mspdRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspdRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func (r *mspdRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.next() % uint64(n))
}

func mspdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mspdClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mspdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mspdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshspacepod-*.tmp")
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
