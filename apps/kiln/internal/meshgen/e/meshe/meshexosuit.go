package meshe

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

const (
	mexsDefaultStyle    = "loader"
	mexsDefaultSegments = 16
	mexsMinSegments     = 8
	mexsMaxSegments     = 32
	mexsDefaultSeed     = int64(1)
)

var MeshexosuitCommand = &clikit.Command{
	Name:    "meshexosuit",
	Summary: "Generate procedural sci-fi exosuit and power-armor rig GLBs (loader, combat, frame)",
	Define:  mexsDefine,
}

type mexsOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Segments int
	Seed     int64
}

type mexsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mexsResult struct {
	clikit.Result
	mexsReport
}

func mexsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mexsDefaultStyle, "exosuit `style`: loader, combat, or frame")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default)")
	fs.IntVar(&segments, "segments", mexsDefaultSegments, "radial `segments` for tubes, pistons, and actuators (8..32)")
	fs.Int64Var(&seed, "seed", mexsDefaultSeed, "deterministic PRNG `seed` for subtle mechanical pose variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh exosuit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh exosuit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mexsValidStyle(style) {
			return clikit.Usagef("-style must be loader, combat, or frame, got %q", style)
		}
		if !mexsIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mexsIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mexsIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if segments < mexsMinSegments || segments > mexsMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mexsMinSegments, mexsMaxSegments, segments)
		}

		opts := mexsOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Segments: segments,
			Seed:     seed,
		}

		rep, err := mexsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mexsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshexosuit"},
			mexsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mexsValidStyle(s string) bool {
	switch s {
	case "loader", "combat", "frame":
		return true
	default:
		return false
	}
}

type mexsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mexsSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mexsNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mexsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mexsSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

type mexsBuckets struct {
	armor    *mexsSubmesh
	trim     *mexsSubmesh
	steel    *mexsSubmesh
	chrome   *mexsSubmesh
	rubber   *mexsSubmesh
	emissive *mexsSubmesh
	rack     *mexsSubmesh
}

func mexsNewBuckets() *mexsBuckets {
	return &mexsBuckets{
		armor:    &mexsSubmesh{},
		trim:     &mexsSubmesh{},
		steel:    &mexsSubmesh{},
		chrome:   &mexsSubmesh{},
		rubber:   &mexsSubmesh{},
		emissive: &mexsSubmesh{},
		rack:     &mexsSubmesh{},
	}
}

func (b *mexsBuckets) all() []*mexsSubmesh {
	return []*mexsSubmesh{b.armor, b.trim, b.steel, b.chrome, b.rubber, b.emissive, b.rack}
}

type mexsPalette struct {
	armorColor    [3]float64
	armorRough    float32
	armorMetal    float32
	trimColor     [3]float64
	trimRough     float32
	trimMetal     float32
	steelColor    [3]float64
	chromeColor   [3]float64
	rubberColor   [3]float64
	emissiveColor [3]float64
	emissiveGain  float64
	rackColor     [3]float64
}

func mexsResolvePalette(style string) mexsPalette {
	p := mexsPalette{
		armorColor:    mexsSRGB(0.92, 0.70, 0.08),
		armorRough:    0.42,
		armorMetal:    0.24,
		trimColor:     mexsSRGB(0.14, 0.15, 0.16),
		trimRough:     0.50,
		trimMetal:     0.35,
		steelColor:    mexsSRGB(0.22, 0.24, 0.27),
		chromeColor:   mexsSRGB(0.84, 0.86, 0.90),
		rubberColor:   mexsSRGB(0.10, 0.10, 0.11),
		emissiveColor: mexsSRGB(0.98, 0.62, 0.06),
		emissiveGain:  2.4,
		rackColor:     mexsSRGB(0.28, 0.30, 0.33),
	}

	switch style {
	case "combat":
		p.armorColor = mexsSRGB(0.28, 0.34, 0.25) // olive ceramic armor
		p.armorRough = 0.38
		p.armorMetal = 0.30
		p.trimColor = mexsSRGB(0.18, 0.20, 0.22) // gunmetal ceramic trim
		p.trimRough = 0.40
		p.trimMetal = 0.54
		p.emissiveColor = mexsSRGB(0.14, 0.86, 0.98) // tactical cyan visor & jets
		p.emissiveGain = 2.2
	case "frame":
		p.armorColor = mexsSRGB(0.18, 0.20, 0.23) // carbon composite
		p.armorRough = 0.36
		p.armorMetal = 0.56
		p.trimColor = mexsSRGB(0.58, 0.62, 0.67) // brushed titanium
		p.trimRough = 0.28
		p.trimMetal = 0.86
		p.emissiveColor = mexsSRGB(0.18, 0.82, 1.00) // core cyan telemetry
		p.emissiveGain = 2.3
		p.rackColor = mexsSRGB(0.22, 0.24, 0.28)
	}
	return p
}

func mexsBuild(opts mexsOptions) (*scenemodel.Built, mexsReport, error) {
	if !mexsValidStyle(opts.Style) {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: invalid style %q", opts.Style)
	}
	if !mexsIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: invalid width %v", opts.Width)
	}
	if !mexsIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: invalid depth %v", opts.Depth)
	}
	if !mexsIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: invalid height %v", opts.Height)
	}
	if opts.Segments < mexsMinSegments || opts.Segments > mexsMaxSegments {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: segments must be in [%d, %d], got %d", mexsMinSegments, mexsMaxSegments, opts.Segments)
	}

	rng := mexsNewRNG(opts.Seed)
	mats := mexsNewBuckets()

	switch opts.Style {
	case "loader":
		mexsBuildLoader(mats, opts.Segments, rng)
	case "combat":
		mexsBuildCombat(mats, opts.Segments, rng)
	case "frame":
		mexsBuildFrame(mats, opts.Segments, rng)
	}

	mexsNormalizeAndFit(mats, opts.Width, opts.Depth, opts.Height)

	pal := mexsResolvePalette(opts.Style)
	matDefs := []struct {
		sub *mexsSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "exosuit_armor",
				BaseColor: math3d.Vec4{X: float32(pal.armorColor[0]), Y: float32(pal.armorColor[1]), Z: float32(pal.armorColor[2]), W: 1},
				Roughness: pal.armorRough,
				Metallic:  pal.armorMetal,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "exosuit_trim",
				BaseColor: math3d.Vec4{X: float32(pal.trimColor[0]), Y: float32(pal.trimColor[1]), Z: float32(pal.trimColor[2]), W: 1},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "exosuit_hydraulic_steel",
				BaseColor: math3d.Vec4{X: float32(pal.steelColor[0]), Y: float32(pal.steelColor[1]), Z: float32(pal.steelColor[2]), W: 1},
				Roughness: 0.36,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "exosuit_chrome_piston",
				BaseColor: math3d.Vec4{X: float32(pal.chromeColor[0]), Y: float32(pal.chromeColor[1]), Z: float32(pal.chromeColor[2]), W: 1},
				Roughness: 0.14,
				Metallic:  0.96,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "exosuit_rubber_grip",
				BaseColor: math3d.Vec4{X: float32(pal.rubberColor[0]), Y: float32(pal.rubberColor[1]), Z: float32(pal.rubberColor[2]), W: 1},
				Roughness: 0.82,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "exosuit_emissive",
				BaseColor: math3d.Vec4{X: float32(pal.emissiveColor[0]), Y: float32(pal.emissiveColor[1]), Z: float32(pal.emissiveColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.emissiveColor[0] * pal.emissiveGain),
					Y: float32(pal.emissiveColor[1] * pal.emissiveGain),
					Z: float32(pal.emissiveColor[2] * pal.emissiveGain),
				},
				Roughness: 0.15,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.rack,
			mat: scenemodel.Material{
				Name:      "exosuit_bay_rack",
				BaseColor: math3d.Vec4{X: float32(pal.rackColor[0]), Y: float32(pal.rackColor[1]), Z: float32(pal.rackColor[2]), W: 1},
				Roughness: 0.50,
				Metallic:  0.68,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("exosuit")
	if err := root.AddChild(node); err != nil {
		return nil, mexsReport{}, fmt.Errorf("gen mesh exosuit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"exosuit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "exosuit",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin, bMax := mexsComputeBounds(mats)
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := mexsReport{
		Style:     opts.Style,
		Width:     mexsCleanZero(bMax[0] - bMin[0]),
		Depth:     mexsCleanZero(bMax[2] - bMin[2]),
		Height:    mexsCleanZero(bMax[1] - bMin[1]),
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mexsCleanVec3(bMin),
		BoundsMax: mexsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mexsWriteGLB(outPath string, opts mexsOptions) (mexsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mexsReport{}, errors.New("gen mesh exosuit: output path is required")
	}
	built, rep, err := mexsBuild(opts)
	if err != nil {
		return mexsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mexsReport{}, fmt.Errorf("gen mesh exosuit: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mexsReport{}, fmt.Errorf("gen mesh exosuit: mkdir: %w", err)
	}
	if err := mexsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mexsReport{}, fmt.Errorf("gen mesh exosuit: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Industrial Cargo Power-Loader Exosuit ("loader")
// ---------------------------------------------------------------------------

func mexsBuildLoader(m *mexsBuckets, segs int, rng *mexsRNG) {
	// Subtle deterministic pose variation from seed.
	clawSpread := 0.03 + rng.float64()*0.05
	armPitch := (rng.float64() - 0.5) * 0.10
	beaconYaw := rng.float64() * 2 * math.Pi

	// --- Legs, Stomping Foot Pads & Hydraulic Pistons ---
	for _, side := range []float64{-1, 1} {
		lx := side * 0.40

		// Heavy armored foot base with rubber tread cleats.
		mexsAddTaperedBox(m.armor, lx, 0.06, 0.06, 0.34, 0.12, 0.56, 0.28, 0.44)
		mexsAddBox(m.trim, lx, 0.08, 0.33, 0.30, 0.09, 0.06)   // toe bumper
		mexsAddBox(m.steel, lx, 0.06, -0.22, 0.24, 0.08, 0.14) // heel spur
		for i := -2; i <= 2; i++ {
			mexsAddBox(m.rubber, lx, 0.015, 0.04+float64(i)*0.10, 0.31, 0.03, 0.055)
		}

		// Ankle yoke & rotary drum.
		mexsAddCylinder(m.steel, [3]float64{lx - 0.13, 0.17, 0.0}, [3]float64{lx + 0.13, 0.17, 0.0}, 0.075, 0.075, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx - 0.145, 0.17, 0.0}, [3]float64{lx + 0.145, 0.17, 0.0}, 0.035, 0.035, segs, true)

		// Lower shin frame & yellow front shin guard.
		mexsAddCylinder(m.steel, [3]float64{lx, 0.18, -0.02}, [3]float64{lx, 0.80, 0.06}, 0.065, 0.060, segs, true)
		mexsAddRotBox(m.armor, lx, 0.49, 0.11, 0.21, 0.56, 0.11, -0.12, 0, 0)
		mexsAddRotBox(m.trim, lx, 0.30, 0.15, 0.18, 0.05, 0.04, -0.12, 0, 0)
		mexsAddRotBox(m.trim, lx, 0.62, 0.17, 0.18, 0.05, 0.04, -0.12, 0, 0)

		// Rear ankle-to-knee hydraulic cylinder + chrome piston rod.
		mexsAddCylinder(m.steel, [3]float64{lx, 0.22, -0.16}, [3]float64{lx, 0.54, -0.10}, 0.042, 0.042, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx, 0.52, -0.10}, [3]float64{lx, 0.78, -0.05}, 0.024, 0.024, segs, true)

		// Knee joint drum & armored knee cap.
		mexsAddCylinder(m.steel, [3]float64{lx - 0.14, 0.82, 0.06}, [3]float64{lx + 0.14, 0.82, 0.06}, 0.095, 0.095, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx - 0.155, 0.82, 0.06}, [3]float64{lx + 0.155, 0.82, 0.06}, 0.045, 0.045, segs, true)
		mexsAddTaperedBox(m.armor, lx, 0.84, 0.17, 0.20, 0.18, 0.10, 0.15, 0.06)

		// Upper thigh beam & parallel dual hydraulic rams.
		mexsAddRotBox(m.armor, lx, 1.12, -0.01, 0.22, 0.56, 0.20, 0.20, 0, 0)
		mexsAddCylinder(m.steel, [3]float64{lx + side*0.12, 0.86, 0.02}, [3]float64{lx + side*0.12, 1.14, -0.04}, 0.036, 0.036, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx + side*0.12, 1.12, -0.04}, [3]float64{lx + side*0.12, 1.36, -0.09}, 0.020, 0.020, segs, true)

		// Flexible hydraulic hose loop along outer thigh.
		mexsAddCylinder(m.rubber, [3]float64{lx + side*0.14, 0.76, -0.04}, [3]float64{lx + side*0.17, 1.04, -0.12}, 0.016, 0.016, segs/2+4, true)
		mexsAddCylinder(m.rubber, [3]float64{lx + side*0.17, 1.04, -0.12}, [3]float64{lx + side*0.13, 1.34, -0.15}, 0.016, 0.016, segs/2+4, true)

		// Hip pivot drum & operator foot stirrup pedal.
		mexsAddCylinder(m.steel, [3]float64{lx - 0.12, 1.38, -0.06}, [3]float64{lx + 0.12, 1.38, -0.06}, 0.10, 0.10, segs, true)
		mexsAddBox(m.steel, side*0.20, 1.05, 0.14, 0.16, 0.03, 0.22)
		mexsAddBox(m.rubber, side*0.20, 1.07, 0.14, 0.13, 0.015, 0.18)
	}

	// --- Pelvis Chassis & Operator Cockpit Platform ---
	mexsAddTaperedBox(m.armor, 0, 1.40, -0.06, 0.68, 0.24, 0.44, 0.58, 0.36)
	mexsAddBox(m.steel, 0, 1.28, -0.08, 0.52, 0.12, 0.34)
	mexsAddBox(m.trim, 0, 1.40, 0.16, 0.44, 0.12, 0.05) // front hazard bumper
	// Operator harness backplate & waist safety restraint bar.
	mexsAddBox(m.steel, 0, 1.82, -0.18, 0.54, 0.72, 0.10)
	mexsAddBox(m.rubber, 0, 1.82, -0.12, 0.40, 0.56, 0.04)
	mexsAddCylinder(m.trim, [3]float64{-0.28, 1.56, 0.18}, [3]float64{0.28, 1.56, 0.18}, 0.024, 0.024, segs, true)
	for _, side := range []float64{-1, 1} {
		mexsAddCylinder(m.steel, [3]float64{side * 0.28, 1.56, -0.14}, [3]float64{side * 0.28, 1.56, 0.18}, 0.022, 0.022, segs, true)
	}

	// --- Open Tubular Safety Roll-Cage Cockpit ---
	tubeR := 0.030
	for _, side := range []float64{-1, 1} {
		cx := side * 0.34
		// Rear vertical cage pillar.
		mexsAddCylinder(m.armor, [3]float64{cx, 1.44, -0.22}, [3]float64{cx, 2.52, -0.22}, tubeR, tubeR, segs, true)
		// Top roof longitudinal rail.
		mexsAddCylinder(m.armor, [3]float64{cx, 2.52, -0.22}, [3]float64{cx, 2.54, 0.26}, tubeR, tubeR, segs, true)
		// Forward angled brow pillar descending to waist frame.
		mexsAddCylinder(m.armor, [3]float64{cx, 2.54, 0.26}, [3]float64{cx, 2.26, 0.40}, tubeR, tubeR, segs, true)
		mexsAddCylinder(m.armor, [3]float64{cx, 2.26, 0.40}, [3]float64{cx, 1.52, 0.24}, tubeR, tubeR, segs, true)
		// Side protective rib & diagonal brace.
		mexsAddCylinder(m.armor, [3]float64{cx, 1.96, -0.22}, [3]float64{cx, 1.96, 0.30}, tubeR*0.78, tubeR*0.78, segs, true)
		mexsAddCylinder(m.trim, [3]float64{cx, 1.54, -0.22}, [3]float64{cx, 2.38, 0.26}, tubeR*0.65, tubeR*0.65, segs, true)
		// Corner gusset spheres for clean welded tubular joints.
		mexsAddSphere(m.armor, cx, 2.52, -0.22, tubeR*1.12, segs/2+4, segs)
		mexsAddSphere(m.armor, cx, 2.54, 0.26, tubeR*1.12, segs/2+4, segs)
		mexsAddSphere(m.armor, cx, 2.26, 0.40, tubeR*1.12, segs/2+4, segs)
	}
	// Roll-cage crossbars (roof front, roof rear, brow, top mesh ribs).
	mexsAddCylinder(m.armor, [3]float64{-0.34, 2.52, -0.22}, [3]float64{0.34, 2.52, -0.22}, tubeR, tubeR, segs, true)
	mexsAddCylinder(m.armor, [3]float64{-0.34, 2.54, 0.26}, [3]float64{0.34, 2.54, 0.26}, tubeR, tubeR, segs, true)
	mexsAddCylinder(m.armor, [3]float64{-0.34, 2.26, 0.40}, [3]float64{0.34, 2.26, 0.40}, tubeR*0.85, tubeR*0.85, segs, true)
	for i := -1; i <= 1; i++ {
		rx := float64(i) * 0.16
		mexsAddCylinder(m.steel, [3]float64{rx, 2.53, -0.20}, [3]float64{rx, 2.55, 0.24}, 0.014, 0.014, segs/2+4, true)
	}
	// Roof mounting plate & Amber Rotating Roof Beacon.
	mexsAddBox(m.trim, 0, 2.56, 0.02, 0.42, 0.035, 0.26)
	mexsAddCylinder(m.steel, [3]float64{0, 2.58, 0.02}, [3]float64{0, 2.63, 0.02}, 0.082, 0.072, segs, true)
	mexsAddCylinder(m.emissive, [3]float64{0, 2.63, 0.02}, [3]float64{0, 2.75, 0.02}, 0.068, 0.062, segs, true)
	mexsAddSphere(m.emissive, 0, 2.75, 0.02, 0.062, segs/2+4, segs)
	// Beacon inner reflector vane (rotated by seed) & protective cage ring.
	mexsAddRotBox(m.chrome, 0, 2.69, 0.02, 0.09, 0.08, 0.015, 0, beaconYaw, 0)
	mexsAddTorusArc(m.steel, [3]float64{0, 2.70, 0.02}, 0.095, 0.010, 0, 2*math.Pi, segs, segs/2+4)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		px := math.Cos(ang) * 0.092
		pz := 0.02 + math.Sin(ang)*0.092
		mexsAddCylinder(m.steel, [3]float64{px, 2.59, pz}, [3]float64{px, 2.82, pz}, 0.009, 0.009, segs/2+4, true)
	}
	mexsAddTorusArc(m.steel, [3]float64{0, 2.82, 0.02}, 0.092, 0.010, 0, 2*math.Pi, segs, segs/2+4)

	// --- Rear Fusion Battery Pack & Counterweight ---
	mexsAddTaperedBox(m.armor, 0, 1.88, -0.44, 0.64, 0.78, 0.38, 0.56, 0.30)
	mexsAddBox(m.trim, 0, 2.28, -0.44, 0.50, 0.06, 0.28)
	// Rear radiator louvers.
	for i := 0; i < 5; i++ {
		ly := 1.62 + float64(i)*0.11
		mexsAddRotBox(m.steel, 0, ly, -0.63, 0.44, 0.045, 0.05, 0.35, 0, 0)
	}
	// Dual vertical fusion power cells & emissive charge bars.
	for _, side := range []float64{-1, 1} {
		mexsAddCylinder(m.steel, [3]float64{side * 0.22, 1.54, -0.58}, [3]float64{side * 0.22, 2.20, -0.58}, 0.085, 0.085, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{side * 0.22, 2.20, -0.58}, [3]float64{side * 0.22, 2.28, -0.58}, 0.055, 0.045, segs, true)
		mexsAddBox(m.emissive, side*0.33, 1.98, -0.44, 0.025, 0.22, 0.06)
	}

	// --- Heavy Hydraulic Dual-Pincer Claw Arms ---
	for _, side := range []float64{-1, 1} {
		sx := side * 0.56
		sy := 2.18
		sz := -0.10

		// Shoulder turret drum & upper arm mount.
		mexsAddCylinder(m.steel, [3]float64{side * 0.34, sy, sz}, [3]float64{sx + side*0.08, sy, sz}, 0.13, 0.13, segs, true)
		mexsAddTaperedBox(m.armor, sx, sy+0.04, sz, 0.22, 0.26, 0.26, 0.18, 0.22)

		// Upper arm boom descending forward.
		elbowX := side * 0.62
		elbowY := 1.66 + armPitch*0.25
		elbowZ := 0.08
		mexsAddCylinder(m.steel, [3]float64{sx, sy - 0.04, sz}, [3]float64{elbowX, elbowY, elbowZ}, 0.065, 0.058, segs, true)
		mexsAddRotBox(m.armor, 0.5*(sx+elbowX), 0.5*(sy+elbowY), 0.5*(sz+elbowZ)+0.05, 0.18, 0.46, 0.14, -0.32, 0, side*0.10)

		// Shoulder-to-elbow chrome lift piston.
		mexsAddCylinder(m.steel, [3]float64{sx + side*0.09, sy - 0.08, sz - 0.08}, [3]float64{elbowX + side*0.08, 1.92, -0.02}, 0.034, 0.034, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{elbowX + side*0.08, 1.90, -0.02}, [3]float64{elbowX + side*0.08, elbowY + 0.04, elbowZ - 0.06}, 0.020, 0.020, segs, true)

		// Elbow drum.
		mexsAddCylinder(m.steel, [3]float64{elbowX - 0.11, elbowY, elbowZ}, [3]float64{elbowX + 0.11, elbowY, elbowZ}, 0.09, 0.09, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{elbowX - 0.125, elbowY, elbowZ}, [3]float64{elbowX + 0.125, elbowY, elbowZ}, 0.042, 0.042, segs, true)

		// Forearm hydraulic boom reaching forward (+Z).
		wristX := side * 0.54
		wristY := 1.56 + armPitch*0.55
		wristZ := 0.58
		mexsAddRotBox(m.armor, 0.5*(elbowX+wristX), 0.5*(elbowY+wristY)+0.03, 0.5*(elbowZ+wristZ), 0.18, 0.18, 0.46, 0.16-armPitch, -side*0.14, 0)
		// Twin forearm hydraulic pistons.
		mexsAddCylinder(m.steel, [3]float64{elbowX, elbowY - 0.08, elbowZ + 0.04}, [3]float64{0.5 * (elbowX + wristX), 0.5*(elbowY+wristY) - 0.08, 0.34}, 0.032, 0.032, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{0.5 * (elbowX + wristX), 0.5*(elbowY+wristY) - 0.08, 0.32}, [3]float64{wristX, wristY - 0.06, wristZ - 0.04}, 0.019, 0.019, segs, true)

		// Operator hand-grip joystick mounted on inner forearm.
		mexsAddCylinder(m.rubber, [3]float64{wristX - side*0.12, wristY + 0.02, wristZ - 0.18}, [3]float64{wristX - side*0.12, wristY + 0.15, wristZ - 0.16}, 0.020, 0.018, segs/2+4, true)
		mexsAddBox(m.trim, wristX-side*0.12, wristY+0.02, wristZ-0.18, 0.07, 0.04, 0.07)

		// Wrist rotator cuff.
		mexsAddCylinder(m.steel, [3]float64{wristX, wristY, wristZ - 0.04}, [3]float64{wristX, wristY, wristZ + 0.08}, 0.085, 0.078, segs, true)

		// Dual-Pincer Hydraulic Claws (upper & lower opposing serrated jaws).
		for _, jaw := range []float64{-1, 1} {
			jy := wristY + jaw*(0.075+clawSpread)
			// Base jaw arm angled outward, then claw tip curving inward.
			mexsAddRotBox(m.steel, wristX, jy+jaw*0.03, wristZ+0.18, 0.10, 0.048, 0.22, -jaw*0.32, 0, 0)
			mexsAddRotBox(m.armor, wristX, jy+jaw*0.03, wristZ+0.34, 0.09, 0.042, 0.18, jaw*0.38, 0, 0)
			// Rubber inner grip pad.
			mexsAddRotBox(m.rubber, wristX, jy-jaw*0.005, wristZ+0.33, 0.075, 0.018, 0.14, jaw*0.38, 0, 0)
			// Mini hydraulic jaw actuator.
			mexsAddCylinder(m.chrome, [3]float64{wristX, wristY + jaw*0.04, wristZ + 0.05}, [3]float64{wristX, jy + jaw*0.04, wristZ + 0.18}, 0.015, 0.015, segs/2+4, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Military Combat Power-Armor Rig on Upright Armor Bay Rack ("combat")
// ---------------------------------------------------------------------------

func mexsBuildCombat(m *mexsBuckets, segs int, rng *mexsRNG) {
	headYaw := (rng.float64() - 0.5) * 0.14
	armFlare := 0.04 + rng.float64()*0.04

	// --- Upright Armor Bay Rack ---
	// Heavy chamfered base plinth with recessed floor grating & hazard strips.
	mexsAddTaperedBox(m.rack, 0, 0.055, -0.04, 1.44, 0.11, 1.18, 1.32, 1.06)
	mexsAddBox(m.steel, 0, 0.115, 0.02, 1.08, 0.02, 0.84)
	mexsAddBox(m.trim, 0, 0.118, 0.48, 1.18, 0.015, 0.05)
	mexsAddBox(m.emissive, 0, 0.122, 0.45, 0.56, 0.012, 0.02)

	// Twin rear gantry uprights & top crossbar.
	for _, side := range []float64{-1, 1} {
		gx := side * 0.56
		mexsAddBox(m.rack, gx, 1.24, -0.44, 0.12, 2.26, 0.14)
		mexsAddBox(m.steel, gx, 1.24, -0.36, 0.06, 2.18, 0.04)
		// Base gusset triangles (angled braces).
		mexsAddRotBox(m.rack, gx, 0.28, -0.30, 0.10, 0.34, 0.08, 0.68, 0, 0)
		// Articulated waist & shoulder bay clamp arms.
		mexsAddCylinder(m.steel, [3]float64{gx, 1.18, -0.38}, [3]float64{side * 0.30, 1.18, -0.14}, 0.028, 0.024, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{side * 0.30, 1.18, -0.14}, [3]float64{side * 0.24, 1.18, -0.08}, 0.018, 0.018, segs, true)
		mexsAddCylinder(m.steel, [3]float64{gx, 1.88, -0.38}, [3]float64{side * 0.34, 1.86, -0.22}, 0.026, 0.022, segs, true)
	}
	mexsAddBox(m.rack, 0, 2.38, -0.42, 1.32, 0.12, 0.18)
	mexsAddBox(m.trim, 0, 2.36, -0.32, 0.64, 0.06, 0.04)
	mexsAddBox(m.emissive, 0, 2.32, -0.30, 0.44, 0.025, 0.02) // bay overhead status bar

	// --- Power-Armor Legs, Reinforced Greaves & Combat Boots ---
	baseY := 0.125
	for _, side := range []float64{-1, 1} {
		lx := side * 0.22

		// Armored combat boot with rubber tread sole & toe cap.
		mexsAddBox(m.rubber, lx, baseY+0.02, 0.04, 0.20, 0.04, 0.36)
		mexsAddTaperedBox(m.armor, lx, baseY+0.085, 0.05, 0.21, 0.10, 0.34, 0.17, 0.26)
		mexsAddBox(m.trim, lx, baseY+0.07, 0.22, 0.17, 0.07, 0.06)   // reinforced toe guard
		mexsAddBox(m.steel, lx, baseY+0.07, -0.12, 0.16, 0.08, 0.08) // heel spur

		// Reinforced greaves (layered angled shin armor + hydraulic calf piston).
		mexsAddCylinder(m.steel, [3]float64{lx, baseY + 0.12, 0.0}, [3]float64{lx, baseY + 0.56, 0.01}, 0.075, 0.088, segs, true)
		mexsAddTaperedBox(m.armor, lx, baseY+0.35, 0.04, 0.22, 0.40, 0.20, 0.25, 0.22)
		mexsAddRotBox(m.trim, lx, baseY+0.36, 0.14, 0.14, 0.34, 0.05, -0.06, 0, 0)
		// Rear calf chrome shock absorber.
		mexsAddCylinder(m.chrome, [3]float64{lx, baseY + 0.14, -0.10}, [3]float64{lx, baseY + 0.52, -0.09}, 0.018, 0.018, segs, true)

		// Bolted knee cop guard.
		mexsAddTaperedBox(m.armor, lx, baseY+0.59, 0.12, 0.18, 0.16, 0.10, 0.13, 0.06)
		mexsAddCylinder(m.steel, [3]float64{lx - 0.11, baseY + 0.58, 0.02}, [3]float64{lx + 0.11, baseY + 0.58, 0.02}, 0.055, 0.055, segs, true)

		// Heavy thigh cuisses & side armor plate.
		mexsAddTaperedBox(m.armor, lx, baseY+0.84, 0.01, 0.25, 0.40, 0.25, 0.27, 0.27)
		mexsAddBox(m.trim, lx+side*0.13, baseY+0.84, 0.01, 0.04, 0.28, 0.18)
	}

	// --- Pelvis, Belt & Broad Sloped Ceramic Chest Cuirass ---
	mexsAddTaperedBox(m.trim, 0, baseY+1.06, 0.0, 0.52, 0.18, 0.32, 0.44, 0.28)
	mexsAddTaperedBox(m.armor, 0, baseY+1.03, 0.14, 0.20, 0.18, 0.08, 0.14, 0.05) // codpiece
	// Segmented abdominal armor ribs.
	for i := 0; i < 3; i++ {
		ay := baseY + 1.18 + float64(i)*0.075
		mexsAddBox(m.steel, 0, ay, 0.0, 0.40, 0.06, 0.28)
		mexsAddBox(m.trim, 0, ay, 0.14, 0.28, 0.05, 0.04)
	}
	// Broad sloped ballistic chest plate.
	mexsAddTaperedBox(m.armor, 0, baseY+1.52, 0.02, 0.66, 0.38, 0.40, 0.56, 0.32)
	mexsAddRotBox(m.armor, 0, baseY+1.56, 0.20, 0.52, 0.26, 0.09, -0.22, 0, 0) // sloped front glacis
	mexsAddBox(m.trim, 0, baseY+1.48, 0.24, 0.18, 0.14, 0.04)                  // sternum plate
	mexsAddBox(m.emissive, 0, baseY+1.58, 0.245, 0.12, 0.025, 0.02)            // chest telemetry strip
	// Armored collar gorget.
	mexsAddCylinder(m.trim, [3]float64{0, baseY + 1.70, 0.01}, [3]float64{0, baseY + 1.78, 0.01}, 0.18, 0.15, segs, true)

	// --- Tactical Visor Helmet ---
	hy := baseY + 1.91
	mexsAddSphere(m.armor, 0, hy+0.02, 0.01, 0.155, segs/2+4, segs)
	mexsAddRotBox(m.armor, 0, hy-0.05, 0.08, 0.22, 0.12, 0.16, 0.08, headYaw, 0) // jawline & chin guard
	mexsAddRotBox(m.trim, 0, hy+0.08, 0.11, 0.24, 0.045, 0.10, 0.18, headYaw, 0) // brow ridge
	// Glowing panoramic cyan visor.
	mexsAddRotBox(m.emissive, 0, hy+0.02, 0.145, 0.21, 0.068, 0.05, -0.08, headYaw, 0)
	// Twin chin respirator canisters & comms antenna.
	for _, side := range []float64{-1, 1} {
		mexsAddCylinder(m.steel, [3]float64{side * 0.08, hy - 0.07, 0.13}, [3]float64{side * 0.10, hy - 0.08, 0.18}, 0.028, 0.025, segs/2+4, true)
	}
	mexsAddCylinder(m.chrome, [3]float64{0.15, hy + 0.02, -0.02}, [3]float64{0.16, hy + 0.26, -0.04}, 0.008, 0.005, segs/2+4, true)

	// --- Broad Shoulder Pauldrons, Arms & Forearm Gauntlets ---
	for _, side := range []float64{-1, 1} {
		sx := side * 0.44
		sy := baseY + 1.62

		// Multi-tier broad sloped shoulder pauldron.
		mexsAddSphere(m.steel, sx, sy, 0.0, 0.13, segs/2+4, segs)
		mexsAddRotBox(m.armor, sx+side*0.04, sy+0.06, 0.0, 0.26, 0.24, 0.32, 0, 0, -side*0.36)
		mexsAddRotBox(m.trim, sx+side*0.09, sy+0.12, 0.0, 0.20, 0.06, 0.28, 0, 0, -side*0.36)

		// Upper arm bicep armor & elbow joint.
		ex := side * (0.48 + armFlare)
		ey := baseY + 1.24
		mexsAddCylinder(m.steel, [3]float64{sx, sy - 0.06, 0.0}, [3]float64{ex, ey, 0.02}, 0.078, 0.072, segs, true)
		mexsAddRotBox(m.armor, 0.5*(sx+ex)+side*0.02, 0.5*(sy+ey), 0.01, 0.18, 0.28, 0.19, 0, 0, -side*0.08)
		mexsAddSphere(m.steel, ex, ey, 0.02, 0.082, segs/2+4, segs)

		// Heavy forearm gauntlet & armored fist.
		wx := side * (0.50 + armFlare*1.4)
		wy := baseY + 0.92
		wz := 0.10
		mexsAddRotBox(m.armor, 0.5*(ex+wx), 0.5*(ey+wy), 0.5*(0.02+wz), 0.20, 0.34, 0.21, -0.24, 0, -side*0.06)
		mexsAddRotBox(m.trim, 0.5*(ex+wx)+side*0.09, 0.5*(ey+wy), 0.5*(0.02+wz), 0.04, 0.26, 0.14, -0.24, 0, -side*0.06)
		mexsAddBox(m.emissive, 0.5*(ex+wx)+side*0.11, 0.5*(ey+wy)+0.02, 0.5*(0.02+wz)+0.02, 0.016, 0.08, 0.03)
		// Armored fist.
		mexsAddBox(m.steel, wx, wy-0.06, wz+0.02, 0.12, 0.13, 0.13)
		mexsAddBox(m.rubber, wx-side*0.03, wy-0.08, wz+0.06, 0.06, 0.09, 0.08)
	}

	// --- Jump-Jet Backpack ---
	mexsAddTaperedBox(m.armor, 0, baseY+1.54, -0.24, 0.48, 0.44, 0.22, 0.42, 0.18)
	mexsAddBox(m.trim, 0, baseY+1.56, -0.35, 0.22, 0.30, 0.04)
	for _, side := range []float64{-1, 1} {
		jx := side * 0.18
		// Twin angled thruster pods.
		mexsAddCylinder(m.armor, [3]float64{jx, baseY + 1.72, -0.28}, [3]float64{jx + side*0.04, baseY + 1.32, -0.33}, 0.095, 0.080, segs, true)
		// Chrome thruster nozzle & glowing cyan exhaust core.
		mexsAddCylinder(m.chrome, [3]float64{jx + side*0.04, baseY + 1.32, -0.33}, [3]float64{jx + side*0.05, baseY + 1.24, -0.34}, 0.075, 0.090, segs, true)
		mexsAddCylinder(m.emissive, [3]float64{jx + side*0.05, baseY + 1.27, -0.34}, [3]float64{jx + side*0.05, baseY + 1.23, -0.34}, 0.058, 0.064, segs, true)
		// Dorsal stabilizer fin.
		mexsAddRotBox(m.trim, jx+side*0.03, baseY+1.84, -0.30, 0.03, 0.22, 0.14, -0.35, 0, side*0.18)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Sleek Minimalist Tactical Exoskeleton Harness Stand ("frame")
// ---------------------------------------------------------------------------

func mexsBuildFrame(m *mexsBuckets, segs int, rng *mexsRNG) {
	armSweep := 0.03 + rng.float64()*0.04

	// --- Minimalist Charging & Harness Display Stand ---
	mexsAddCylinder(m.rack, [3]float64{0, 0.0, 0.0}, [3]float64{0, 0.06, 0.0}, 0.52, 0.48, 8, true)
	mexsAddCylinder(m.steel, [3]float64{0, 0.06, 0.0}, [3]float64{0, 0.08, 0.0}, 0.40, 0.38, 8, true)
	mexsAddTorusArc(m.emissive, [3]float64{0, 0.082, 0.0}, 0.36, 0.010, 0, 2*math.Pi, segs, segs/2+4)
	// Rear central support mast & docking cradle.
	mexsAddCylinder(m.rack, [3]float64{0, 0.06, -0.34}, [3]float64{0, 1.12, -0.34}, 0.036, 0.030, segs, true)
	mexsAddCylinder(m.trim, [3]float64{0, 1.06, -0.34}, [3]float64{0, 1.06, -0.14}, 0.024, 0.022, segs, true)

	// --- Open-Heel Foot Stirrups, Servo Knee & Hip Actuators ---
	baseY := 0.08
	for _, side := range []float64{-1, 1} {
		lx := side * 0.20

		// Tactical foot stirrup frame & rubber sole pad.
		mexsAddBox(m.armor, lx, baseY+0.02, 0.04, 0.13, 0.03, 0.28)
		mexsAddBox(m.rubber, lx, baseY+0.04, 0.04, 0.10, 0.015, 0.22)
		mexsAddBox(m.trim, lx, baseY+0.055, 0.16, 0.13, 0.04, 0.03) // toe clamp
		mexsAddBox(m.trim, lx, baseY+0.08, -0.09, 0.13, 0.09, 0.03) // heel cup

		// Ankle servo puck.
		mexsAddCylinder(m.trim, [3]float64{lx + side*0.05, baseY + 0.11, -0.03}, [3]float64{lx + side*0.10, baseY + 0.11, -0.03}, 0.042, 0.042, segs, true)
		mexsAddCylinder(m.emissive, [3]float64{lx + side*0.10, baseY + 0.11, -0.03}, [3]float64{lx + side*0.108, baseY + 0.11, -0.03}, 0.022, 0.022, segs, true)

		// Dual-spar carbon lower leg strut + chrome micro-piston.
		mexsAddCylinder(m.armor, [3]float64{lx + side*0.08, baseY + 0.12, -0.03}, [3]float64{lx + side*0.09, baseY + 0.56, 0.01}, 0.022, 0.022, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx + side*0.06, baseY + 0.15, -0.06}, [3]float64{lx + side*0.07, baseY + 0.53, -0.03}, 0.011, 0.011, segs, true)
		// Calf rubber strap cuff.
		mexsAddTorusArc(m.rubber, [3]float64{lx, baseY + 0.36, 0.0}, 0.078, 0.014, -math.Pi*0.75, math.Pi*0.75, segs, segs/2+4)

		// Rotary knee servo actuator puck.
		mexsAddCylinder(m.trim, [3]float64{lx + side*0.06, baseY + 0.58, 0.01}, [3]float64{lx + side*0.13, baseY + 0.58, 0.01}, 0.062, 0.062, segs, true)
		mexsAddCylinder(m.steel, [3]float64{lx + side*0.04, baseY + 0.58, 0.01}, [3]float64{lx + side*0.06, baseY + 0.58, 0.01}, 0.050, 0.050, segs, true)
		mexsAddCylinder(m.emissive, [3]float64{lx + side*0.13, baseY + 0.58, 0.01}, [3]float64{lx + side*0.138, baseY + 0.58, 0.01}, 0.032, 0.032, segs, true)

		// Sleek upper thigh carbon spar & chrome linkage.
		mexsAddCylinder(m.armor, [3]float64{lx + side*0.09, baseY + 0.60, 0.01}, [3]float64{lx + side*0.11, baseY + 1.04, -0.02}, 0.025, 0.025, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{lx + side*0.07, baseY + 0.63, -0.04}, [3]float64{lx + side*0.09, baseY + 1.00, -0.06}, 0.012, 0.012, segs, true)
		mexsAddTorusArc(m.rubber, [3]float64{lx, baseY + 0.84, 0.0}, 0.092, 0.015, -math.Pi*0.75, math.Pi*0.75, segs, segs/2+4)

		// Hip servo actuator drum.
		mexsAddCylinder(m.trim, [3]float64{lx + side*0.07, baseY + 1.06, -0.02}, [3]float64{lx + side*0.15, baseY + 1.06, -0.02}, 0.072, 0.072, segs, true)
		mexsAddCylinder(m.emissive, [3]float64{lx + side*0.15, baseY + 1.06, -0.02}, [3]float64{lx + side*0.158, baseY + 1.06, -0.02}, 0.038, 0.038, segs, true)
	}

	// --- Pelvic Harness Belt ---
	mexsAddTorusArc(m.armor, [3]float64{0, baseY + 1.06, -0.02}, 0.24, 0.032, -math.Pi*0.85, math.Pi*0.85, segs, segs/2+4)
	mexsAddBox(m.trim, 0, baseY+1.06, -0.14, 0.30, 0.11, 0.08)

	// --- Articulated Carbon/Titanium Spine & Glowing Core Battery ---
	// 7 interlocking dorsal vertebra segments.
	for i := 0; i < 7; i++ {
		vy := baseY + 1.14 + float64(i)*0.088
		vz := -0.14 - math.Sin(float64(i)/6.0*math.Pi)*0.035
		w := 0.16 + math.Sin(float64(i)/6.0*math.Pi)*0.05
		mexsAddTaperedBox(m.armor, 0, vy, vz, w, 0.065, 0.09, w*0.82, 0.07)
		mexsAddBox(m.trim, 0, vy, vz-0.045, w*0.55, 0.035, 0.03)
		if i > 0 {
			prevY := baseY + 1.14 + float64(i-1)*0.088
			prevZ := -0.14 - math.Sin(float64(i-1)/6.0*math.Pi)*0.035
			for _, side := range []float64{-1, 1} {
				mexsAddCylinder(m.chrome, [3]float64{side * 0.055, prevY + 0.02, prevZ}, [3]float64{side * 0.055, vy - 0.02, vz}, 0.009, 0.009, segs/2+4, true)
			}
		}
	}

	// Glowing Core Battery mounted on upper dorsal spine.
	coreY := baseY + 1.48
	coreZ := -0.23
	mexsAddCylinder(m.emissive, [3]float64{0, coreY - 0.14, coreZ}, [3]float64{0, coreY + 0.14, coreZ}, 0.068, 0.068, segs, true)
	mexsAddCylinder(m.trim, [3]float64{0, coreY - 0.18, coreZ}, [3]float64{0, coreY - 0.14, coreZ}, 0.082, 0.078, segs, true)
	mexsAddCylinder(m.trim, [3]float64{0, coreY + 0.14, coreZ}, [3]float64{0, coreY + 0.18, coreZ}, 0.078, 0.082, segs, true)
	// Protective carbon cage ribs around core battery.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := math.Cos(ang) * 0.078
		rz := coreZ + math.Sin(ang)*0.078
		mexsAddCylinder(m.armor, [3]float64{rx, coreY - 0.15, rz}, [3]float64{rx, coreY + 0.15, rz}, 0.011, 0.011, segs/2+4, true)
	}

	// --- Shoulder Yoke, Hardpoints & Exo-Assist Arm Struts ---
	mexsAddTaperedBox(m.trim, 0, baseY+1.72, -0.10, 0.54, 0.08, 0.14, 0.46, 0.10)
	// Neck / head halo sensor collar.
	mexsAddTorusArc(m.armor, [3]float64{0, baseY + 1.80, -0.02}, 0.12, 0.018, math.Pi*0.15, math.Pi*1.85, segs, segs/2+4)
	mexsAddBox(m.emissive, 0, baseY+1.84, -0.13, 0.08, 0.022, 0.02)

	for _, side := range []float64{-1, 1} {
		// Contoured collarbone harness strap curving forward.
		mexsAddCylinder(m.armor, [3]float64{side * 0.16, baseY + 1.72, -0.10}, [3]float64{side * 0.18, baseY + 1.66, 0.09}, 0.024, 0.022, segs, true)
		mexsAddCylinder(m.rubber, [3]float64{side * 0.18, baseY + 1.66, 0.09}, [3]float64{side * 0.14, baseY + 1.18, 0.10}, 0.018, 0.016, segs/2+4, true)

		// Shoulder hardpoint rail (modular mount with notched blocks).
		hx := side * 0.28
		hy := baseY + 1.78
		mexsAddBox(m.trim, hx, hy, -0.08, 0.10, 0.045, 0.18)
		for k := -1; k <= 1; k++ {
			mexsAddBox(m.steel, hx, hy+0.03, -0.08+float64(k)*0.05, 0.06, 0.02, 0.025)
		}

		// Shoulder servo actuator & articulated arm-assist struts.
		sx := side * 0.34
		sy := baseY + 1.68
		mexsAddCylinder(m.trim, [3]float64{sx - side*0.04, sy, -0.06}, [3]float64{sx + side*0.04, sy, -0.06}, 0.056, 0.056, segs, true)
		mexsAddCylinder(m.emissive, [3]float64{sx + side*0.04, sy, -0.06}, [3]float64{sx + side*0.048, sy, -0.06}, 0.026, 0.026, segs, true)

		ex := side * (0.40 + armSweep)
		ey := baseY + 1.32
		ez := -0.02
		mexsAddCylinder(m.armor, [3]float64{sx + side*0.02, sy - 0.03, -0.06}, [3]float64{ex, ey, ez}, 0.020, 0.018, segs, true)
		mexsAddCylinder(m.chrome, [3]float64{sx, sy - 0.05, -0.09}, [3]float64{ex - side*0.02, ey + 0.03, ez - 0.03}, 0.010, 0.010, segs/2+4, true)
		// Elbow servo drum.
		mexsAddCylinder(m.trim, [3]float64{ex - side*0.03, ey, ez}, [3]float64{ex + side*0.03, ey, ez}, 0.044, 0.044, segs, true)

		// Forearm assist strut & open wrist cuff.
		wx := side * (0.41 + armSweep*1.3)
		wy := baseY + 1.00
		wz := 0.14
		mexsAddCylinder(m.armor, [3]float64{ex, ey - 0.02, ez}, [3]float64{wx, wy, wz}, 0.018, 0.016, segs, true)
		mexsAddTorusArc(m.trim, [3]float64{wx - side*0.04, wy, wz}, 0.048, 0.012, -math.Pi*0.75, math.Pi*0.75, segs, segs/2+4)
	}
}

// ---------------------------------------------------------------------------
// Grounding, Scaling & Bounds
// ---------------------------------------------------------------------------

func mexsComputeBounds(mats *mexsBuckets) (bMin, bMax [3]float64) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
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

func mexsNormalizeAndFit(mats *mexsBuckets, targetW, targetD, targetH float64) {
	bMin, bMax := mexsComputeBounds(mats)
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW <= 1e-9 || curH <= 1e-9 || curD <= 1e-9 {
		return
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 {
		sx = targetW / curW
	}
	if targetH > 0 {
		sy = targetH / curH
	}
	if targetD > 0 {
		sz = targetD / curD
	}

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNormalRescale := math.Abs(sx-sy) > 1e-9 || math.Abs(sy-sz) > 1e-9

	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if needNormalRescale {
				n := sub.normals[i]
				nx, ny, nz := mexsNormalize3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
				sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural Geometry Primitives
// ---------------------------------------------------------------------------

func mexsAddBox(sub *mexsSubmesh, cx, cy, cz, w, h, d float64) {
	mexsAddRotBox(sub, cx, cy, cz, w, h, d, 0, 0, 0)
}

func mexsAddRotBox(sub *mexsSubmesh, cx, cy, cz, w, h, d, rx, ry, rz float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	faces := []struct {
		n    [3]float64
		quad [4][3]float64
		uLen float64
		vLen float64
	}{
		{ // +Z
			n:    [3]float64{0, 0, 1},
			quad: [4][3]float64{{-hw, -hh, hd}, {hw, -hh, hd}, {hw, hh, hd}, {-hw, hh, hd}},
			uLen: w, vLen: h,
		},
		{ // -Z
			n:    [3]float64{0, 0, -1},
			quad: [4][3]float64{{hw, -hh, -hd}, {-hw, -hh, -hd}, {-hw, hh, -hd}, {hw, hh, -hd}},
			uLen: w, vLen: h,
		},
		{ // +X
			n:    [3]float64{1, 0, 0},
			quad: [4][3]float64{{hw, -hh, hd}, {hw, -hh, -hd}, {hw, hh, -hd}, {hw, hh, hd}},
			uLen: d, vLen: h,
		},
		{ // -X
			n:    [3]float64{-1, 0, 0},
			quad: [4][3]float64{{-hw, -hh, -hd}, {-hw, -hh, hd}, {-hw, hh, hd}, {-hw, hh, -hd}},
			uLen: d, vLen: h,
		},
		{ // +Y
			n:    [3]float64{0, 1, 0},
			quad: [4][3]float64{{-hw, hh, hd}, {hw, hh, hd}, {hw, hh, -hd}, {-hw, hh, -hd}},
			uLen: w, vLen: d,
		},
		{ // -Y
			n:    [3]float64{0, -1, 0},
			quad: [4][3]float64{{-hw, -hh, -hd}, {hw, -hh, -hd}, {hw, -hh, hd}, {-hw, -hh, hd}},
			uLen: w, vLen: d,
		},
	}

	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mexsRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mexsRotateXYZ(f.quad[i][0], f.quad[i][1], f.quad[i][2], rx, ry, rz)
			idx[i] = sub.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0]*f.uLen, uvs[i][1]*f.vLen)
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mexsAddTaperedBox creates a frustum box centered at (cx, cy, cz) with bottom (bw, bd) and top (tw, td).
func mexsAddTaperedBox(sub *mexsSubmesh, cx, cy, cz, bw, h, bd, tw, td float64) {
	hh := h * 0.5
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5

	v := [8][3]float64{
		{cx - hbw, cy - hh, cz + hbd}, // 0: bot front-left
		{cx + hbw, cy - hh, cz + hbd}, // 1: bot front-right
		{cx + hbw, cy - hh, cz - hbd}, // 2: bot back-right
		{cx - hbw, cy - hh, cz - hbd}, // 3: bot back-left
		{cx - htw, cy + hh, cz + htd}, // 4: top front-left
		{cx + htw, cy + hh, cz + htd}, // 5: top front-right
		{cx + htw, cy + hh, cz - htd}, // 6: top back-right
		{cx - htw, cy + hh, cz - htd}, // 7: top back-left
	}

	addFace := func(a, b, c, d [3]float64, uScale, vScale float64) {
		e1 := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		e2 := [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
		nx, ny, nz := mexsNormalize3(
			e1[1]*e2[2]-e1[2]*e2[1],
			e1[2]*e2[0]-e1[0]*e2[2],
			e1[0]*e2[1]-e1[1]*e2[0],
		)
		i0 := sub.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
		i1 := sub.addVertex(b[0], b[1], b[2], nx, ny, nz, uScale, 0)
		i2 := sub.addVertex(c[0], c[1], c[2], nx, ny, nz, uScale, vScale)
		i3 := sub.addVertex(d[0], d[1], d[2], nx, ny, nz, 0, vScale)
		sub.addQuad(i0, i1, i2, i3)
	}

	addFace(v[0], v[1], v[5], v[4], 0.5*(bw+tw), h) // +Z
	addFace(v[2], v[3], v[7], v[6], 0.5*(bw+tw), h) // -Z
	addFace(v[1], v[2], v[6], v[5], 0.5*(bd+td), h) // +X
	addFace(v[3], v[0], v[4], v[7], 0.5*(bd+td), h) // -X
	addFace(v[4], v[5], v[6], v[7], tw, td)         // +Y
	addFace(v[3], v[2], v[1], v[0], bw, bd)         // -Y
}

// mexsAddCylinder creates a tapered cylinder between p0 and p1 with radii r0 and r1.
func mexsAddCylinder(sub *mexsSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, capped bool) {
	if segs < 3 {
		segs = 8
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mexsOrthoBasis(ax, ay, az)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		nx, ny, nz := mexsNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = sub.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, t, 0)
		ring1[i] = sub.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, t, length)
	}
	for i := 0; i < segs; i++ {
		// Outward winding: (u x v) = axis, so (ring0[i], ring0[i+1], ring1[i+1], ring1[i]) faces outward.
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capped {
		if r0 > 1e-9 {
			c0 := sub.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
			cap0 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := u[0]*ca + v[0]*sa
				ry := u[1]*ca + v[1]*sa
				rz := u[2]*ca + v[2]*sa
				cap0[i] = sub.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sub.addTri(c0, cap0[i+1], cap0[i])
			}
		}
		if r1 > 1e-9 {
			c1 := sub.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
			cap1 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := u[0]*ca + v[0]*sa
				ry := u[1]*ca + v[1]*sa
				rz := u[2]*ca + v[2]*sa
				cap1[i] = sub.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sub.addTri(c1, cap1[i], cap1[i+1])
			}
		}
	}
}

func mexsAddSphere(sub *mexsSubmesh, cx, cy, cz, r float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	cols := slices + 1
	grid := make([]uint32, (stacks+1)*cols)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			grid[i*cols+j] = sub.addVertex(cx+nx*r, cy+ny*r, cz+nz*r, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			v00 := grid[i*cols+j]
			v10 := grid[(i+1)*cols+j]
			v01 := grid[i*cols+j+1]
			v11 := grid[(i+1)*cols+j+1]
			if i > 0 {
				sub.addTri(v00, v01, v11)
			}
			if i < stacks-1 {
				sub.addTri(v00, v11, v10)
			}
		}
	}
}

// mexsAddTorusArc adds a horizontal XZ torus or partial arc around center.
func mexsAddTorusArc(sub *mexsSubmesh, center [3]float64, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 4 {
		majorSegs = 8
	}
	if minorSegs < 4 {
		minorSegs = 6
	}
	vCols := minorSegs + 1
	grid := make([]uint32, (majorSegs+1)*vCols)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := startAng + u*(endAng-startAng)
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := ct * cp
			ny := sp
			nz := st * cp
			px := center[0] + ct*(majorR+minorR*cp)
			py := center[1] + minorR*sp
			pz := center[2] + st*(majorR+minorR*cp)
			grid[i*vCols+j] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i*vCols+j]
			v10 := grid[(i+1)*vCols+j]
			v01 := grid[i*vCols+j+1]
			v11 := grid[(i+1)*vCols+j+1]
			sub.addTri(v00, v01, v11)
			sub.addTri(v00, v11, v10)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, Color, RNG & Atomic File Helpers
// ---------------------------------------------------------------------------

func mexsSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mexsSRGBToLinear(r), mexsSRGBToLinear(g), mexsSRGBToLinear(b)}
}

func mexsSRGBToLinear(c float64) float64 {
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

func mexsOrthoBasis(ax, ay, az float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mexsNormalize3(
		ref[1]*az-ref[2]*ay,
		ref[2]*ax-ref[0]*az,
		ref[0]*ay-ref[1]*ax,
	)
	vx, vy, vz := mexsNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mexsRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mexsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mexsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mexsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mexsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mexsCleanZero(v[0]), mexsCleanZero(v[1]), mexsCleanZero(v[2])}
}

type mexsRNG struct {
	state uint64
}

func mexsNewRNG(seed int64) *mexsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mexsRNG{state: s}
}

func (r *mexsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mexsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mexsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshexosuit-*.tmp")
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
