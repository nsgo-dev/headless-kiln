package meshcl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcltDefaultPreset = "victorian"
	mcltDefaultScale  = 1.0
	mcltDefaultHour   = 10
	mcltDefaultMinute = 10
	mcltDefaultLit    = true
	mcltDefaultBell   = true
	mcltDefaultSeed   = int64(1)
)

var MeshclocktowerCommand = &clikit.Command{
	Name:    "meshclocktower",
	Summary: "Generate procedural European town-square clock tower landmark GLBs (victorian, medieval, campanile, steampunk, modern, ruined)",
	Define:  mcltDefine,
}

type mcltReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Hour      float64    `json:"hour"`
	Minute    float64    `json:"minute"`
	Lit       bool       `json:"lit"`
	Bell      bool       `json:"bell"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcltResult struct {
	clikit.Result
	mcltReport
}

type mcltOptions struct {
	Preset string
	Finish string
	Scale  float64
	Hour   float64
	Minute float64
	Lit    bool
	Bell   bool
	Seed   int64
}

func mcltPresets() []string {
	return []string{"victorian", "medieval", "campanile", "steampunk", "modern", "ruined"}
}

func mcltFinishes() []string {
	return []string{"limestone", "brick", "medieval", "steampunk", "granite"}
}

func mcltDefaultFinishForPreset(preset string) string {
	switch preset {
	case "medieval":
		return "medieval"
	case "campanile":
		return "brick"
	case "steampunk":
		return "steampunk"
	case "modern":
		return "granite"
	default:
		return "limestone"
	}
}

func mcltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		hour    float64
		minute  float64
		lit     bool
		bell    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcltDefaultPreset,
		fmt.Sprintf("clock tower `style`: %s", strings.Join(mcltPresets(), ", ")))
	fs.Float64Var(&scale, "scale", mcltDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&hour, "hour", mcltDefaultHour, "clock hour hand `value` in 0..12")
	fs.Float64Var(&minute, "minute", mcltDefaultMinute, "clock minute hand `value` in 0..60")
	fs.BoolVar(&lit, "lit", mcltDefaultLit, "emit warm illumination on the clock faces")
	fs.BoolVar(&bell, "bell", mcltDefaultBell, "include visible bronze belfry bell")
	fs.StringVar(&finish, "finish", "",
		fmt.Sprintf("surface `finish`: %s (empty uses style default)", strings.Join(mcltFinishes(), ", ")))
	fs.Int64Var(&seed, "seed", mcltDefaultSeed, "deterministic PRNG `seed` for structural and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh clocktower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh clocktower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "victorian", "medieval", "campanile", "steampunk", "modern", "ruined":
		default:
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(mcltPresets(), ", "), preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(hour) || math.IsInf(hour, 0) || hour < 0 || hour > 12 {
			return clikit.Usagef("-hour must be finite and in [0, 12], got %v", hour)
		}
		if math.IsNaN(minute) || math.IsInf(minute, 0) || minute < 0 || minute > 60 {
			return clikit.Usagef("-minute must be finite and in [0, 60], got %v", minute)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mcltDefaultFinishForPreset(preset)
		} else {
			switch finish {
			case "limestone", "brick", "medieval", "steampunk", "granite":
			default:
				return clikit.Usagef("-finish must be one of %s, got %q", strings.Join(mcltFinishes(), ", "), finish)
			}
		}

		opts := mcltOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Hour:   hour,
			Minute: minute,
			Lit:    lit,
			Bell:   bell,
			Seed:   seed,
		}

		rep, err := mcltWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcltResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshclocktower"},
			mcltReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, time=%02.0f:%02.0f, lit=%t, bell=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Hour, rep.Minute, rep.Lit, rep.Bell, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Submesh accumulator & scene builder
// ---------------------------------------------------------------------------

type mcltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcltMeshGroups struct {
	masonry *mcltSubmesh
	dial    *mcltSubmesh
	metal   *mcltSubmesh
	roof    *mcltSubmesh
	bell    *mcltSubmesh
	trim    *mcltSubmesh
}

func mcltBuildClockTower(opts mcltOptions) (*scenemodel.Built, mcltReport, error) {
	g := &mcltMeshGroups{
		masonry: &mcltSubmesh{},
		dial:    &mcltSubmesh{},
		metal:   &mcltSubmesh{},
		roof:    &mcltSubmesh{},
		bell:    &mcltSubmesh{},
		trim:    &mcltSubmesh{},
	}
	rng := mcltNewRNG(opts.Seed)

	switch opts.Preset {
	case "victorian":
		mcltBuildVictorian(opts, rng, g)
	case "medieval":
		mcltBuildMedieval(opts, rng, g)
	case "campanile":
		mcltBuildCampanile(opts, rng, g)
	case "steampunk":
		mcltBuildSteampunk(opts, rng, g)
	case "modern":
		mcltBuildModern(opts, rng, g)
	case "ruined":
		mcltBuildRuined(opts, rng, g)
	default:
		return nil, mcltReport{}, fmt.Errorf("gen mesh clocktower: unknown style %q", opts.Preset)
	}

	allGroups := []*mcltSubmesh{g.masonry, g.dial, g.metal, g.roof, g.bell, g.trim}
	mcltScaleAndGround(allGroups, opts.Scale)

	masonryMat, dialMat, metalMat, roofMat, bellMat, trimMat := mcltBuildMaterials(opts)

	type partSpec struct {
		mesh *mcltSubmesh
		mat  scenemodel.Material
	}
	specs := []partSpec{
		{g.masonry, masonryMat},
		{g.dial, dialMat},
		{g.metal, metalMat},
		{g.roof, roofMat},
		{g.bell, bellMat},
		{g.trim, trimMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   sp.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("clocktower")
	if err := root.AddChild(node); err != nil {
		return nil, mcltReport{}, fmt.Errorf("gen mesh clocktower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"clocktower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "clocktower",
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

	rep := mcltReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Hour:      opts.Hour,
		Minute:    opts.Minute,
		Lit:       opts.Lit,
		Bell:      opts.Bell,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcltCleanVec3(bMin),
		BoundsMax: mcltCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcltWriteGLB(outPath string, opts mcltOptions) (mcltReport, error) {
	built, rep, err := mcltBuildClockTower(opts)
	if err != nil {
		return mcltReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcltReport{}, fmt.Errorf("gen mesh clocktower: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcltReport{}, fmt.Errorf("gen mesh clocktower: mkdir: %w", err)
	}
	if err := mcltWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcltReport{}, fmt.Errorf("gen mesh clocktower: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcltScaleAndGround(groups []*mcltSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, m := range groups {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	s := float32(scale)
	offY := float32(minY)
	for _, m := range groups {
		for i, v := range m.positions {
			x := v.X * s
			y := (v.Y - offY) * s
			z := v.Z * s
			if math.Abs(float64(y)) < 1e-6 {
				y = 0
			}
			m.positions[i] = math3d.Vec3{X: x, Y: y, Z: z}
		}
	}
}

// ---------------------------------------------------------------------------
// Material palette
// ---------------------------------------------------------------------------

type mcltPalette struct {
	masonry      [3]float64
	masonryRough float32
	masonryMetal float32

	dial      [3]float64
	dialGlow  [3]float64
	dialRough float32

	metal      [3]float64
	metalRough float32
	metalMetal float32

	roof      [3]float64
	roofRough float32
	roofMetal float32

	bell      [3]float64
	bellRough float32
	bellMetal float32

	trim      [3]float64
	trimRough float32
	trimMetal float32
}

func mcltPaletteFor(finish, preset string) mcltPalette {
	p := mcltPalette{
		masonry:      mcltRGB(0.76, 0.71, 0.61), // warm carved limestone
		masonryRough: 0.84,
		masonryMetal: 0.00,

		dial:      mcltRGB(0.95, 0.91, 0.80), // ivory dial
		dialGlow:  mcltRGB(1.00, 0.90, 0.68),
		dialRough: 0.35,

		metal:      mcltRGB(0.80, 0.63, 0.24), // gilded brass
		metalRough: 0.32,
		metalMetal: 0.88,

		roof:      mcltRGB(0.22, 0.25, 0.30), // dark slate
		roofRough: 0.72,
		roofMetal: 0.08,

		bell:      mcltRGB(0.56, 0.43, 0.24), // cast bronze
		bellRough: 0.38,
		bellMetal: 0.85,

		trim:      mcltRGB(0.56, 0.52, 0.46), // carved stone trim
		trimRough: 0.80,
		trimMetal: 0.02,
	}

	switch finish {
	case "brick":
		p.masonry = mcltRGB(0.64, 0.32, 0.22)
		p.masonryRough = 0.88
		p.roof = mcltRGB(0.26, 0.48, 0.42) // oxidized copper cupola
		p.roofRough = 0.46
		p.roofMetal = 0.62
		p.trim = mcltRGB(0.84, 0.79, 0.70) // travertine cornices
		p.trimRough = 0.76
	case "medieval":
		p.masonry = mcltRGB(0.55, 0.52, 0.47) // fieldstone
		p.masonryRough = 0.90
		p.roof = mcltRGB(0.58, 0.26, 0.17) // terracotta tiles
		p.roofRough = 0.82
		p.roofMetal = 0.02
		p.trim = mcltRGB(0.28, 0.19, 0.12) // dark oak timber framing
		p.trimRough = 0.84
		p.metal = mcltRGB(0.18, 0.18, 0.20) // wrought iron hands & bezel
		p.metalRough = 0.52
		p.metalMetal = 0.82
	case "steampunk":
		p.masonry = mcltRGB(0.24, 0.25, 0.28) // riveted dark iron
		p.masonryRough = 0.48
		p.masonryMetal = 0.78
		p.dial = mcltRGB(0.92, 0.66, 0.28) // amber clock dial
		p.dialGlow = mcltRGB(1.00, 0.62, 0.18)
		p.metal = mcltRGB(0.78, 0.57, 0.22) // burnished brass gears & pipes
		p.metalRough = 0.30
		p.metalMetal = 0.92
		p.roof = mcltRGB(0.46, 0.28, 0.18) // riveted copper dome
		p.roofRough = 0.42
		p.roofMetal = 0.78
		p.trim = mcltRGB(0.36, 0.33, 0.30) // cast steel ribs
		p.trimRough = 0.54
		p.trimMetal = 0.72
	case "granite":
		p.masonry = mcltRGB(0.58, 0.60, 0.62) // architectural concrete / granite
		p.masonryRough = 0.74
		p.masonryMetal = 0.04
		p.dial = mcltRGB(0.16, 0.18, 0.21) // dark slate dial
		p.dialGlow = mcltRGB(0.55, 0.86, 1.00)
		p.metal = mcltRGB(0.88, 0.92, 0.96) // brushed steel / LED hands
		p.metalRough = 0.24
		p.metalMetal = 0.86
		p.roof = mcltRGB(0.30, 0.33, 0.37)
		p.roofRough = 0.52
		p.roofMetal = 0.32
		p.trim = mcltRGB(0.22, 0.32, 0.40) // architectural tinted glass
		p.trimRough = 0.14
		p.trimMetal = 0.20
	}

	if preset == "ruined" {
		// Darken and roughen masonry and roof for weathered ruins.
		for i := 0; i < 3; i++ {
			p.masonry[i] *= 0.72
			p.roof[i] *= 0.78
			p.dial[i] *= 0.80
		}
		p.masonryRough = 0.94
		p.roofRough = 0.90
	}
	return p
}

func mcltBuildMaterials(opts mcltOptions) (masonry, dial, metal, roof, bell, trim scenemodel.Material) {
	p := mcltPaletteFor(opts.Finish, opts.Preset)

	masonry = scenemodel.Material{
		Name:      "clocktower_masonry",
		BaseColor: math3d.Vec4{X: float32(p.masonry[0]), Y: float32(p.masonry[1]), Z: float32(p.masonry[2]), W: 1},
		Roughness: p.masonryRough,
		Metallic:  p.masonryMetal,
	}

	dialEmissive := math3d.Vec3{}
	if opts.Lit {
		gain := 1.65
		if opts.Preset == "ruined" {
			gain = 0.75
		}
		dialEmissive = math3d.Vec3{
			X: float32(p.dialGlow[0] * gain),
			Y: float32(p.dialGlow[1] * gain),
			Z: float32(p.dialGlow[2] * gain),
		}
	}
	dial = scenemodel.Material{
		Name:      "clocktower_dial",
		BaseColor: math3d.Vec4{X: float32(p.dial[0]), Y: float32(p.dial[1]), Z: float32(p.dial[2]), W: 1},
		Roughness: p.dialRough,
		Metallic:  0.02,
		Emissive:  dialEmissive,
	}

	metal = scenemodel.Material{
		Name:      "clocktower_metal",
		BaseColor: math3d.Vec4{X: float32(p.metal[0]), Y: float32(p.metal[1]), Z: float32(p.metal[2]), W: 1},
		Roughness: p.metalRough,
		Metallic:  p.metalMetal,
	}
	if opts.Preset == "modern" && opts.Lit {
		metal.Emissive = math3d.Vec3{
			X: float32(p.dialGlow[0] * 1.1),
			Y: float32(p.dialGlow[1] * 1.1),
			Z: float32(p.dialGlow[2] * 1.1),
		}
	}

	roof = scenemodel.Material{
		Name:      "clocktower_roof",
		BaseColor: math3d.Vec4{X: float32(p.roof[0]), Y: float32(p.roof[1]), Z: float32(p.roof[2]), W: 1},
		Roughness: p.roofRough,
		Metallic:  p.roofMetal,
	}

	bell = scenemodel.Material{
		Name:      "clocktower_bell",
		BaseColor: math3d.Vec4{X: float32(p.bell[0]), Y: float32(p.bell[1]), Z: float32(p.bell[2]), W: 1},
		Roughness: p.bellRough,
		Metallic:  p.bellMetal,
	}

	trim = scenemodel.Material{
		Name:      "clocktower_trim",
		BaseColor: math3d.Vec4{X: float32(p.trim[0]), Y: float32(p.trim[1]), Z: float32(p.trim[2]), W: 1},
		Roughness: p.trimRough,
		Metallic:  p.trimMetal,
	}
	return masonry, dial, metal, roof, bell, trim
}

// ---------------------------------------------------------------------------
// Preset 1: victorian — Carved limestone Gothic Revival Big-Ben clock tower
// ---------------------------------------------------------------------------

func mcltBuildVictorian(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Stepped ashlar plinth base (0..2.2m)
	mcltAddBox(g.masonry, 0, 0.30, 0, 4.40, 0.60, 4.40)
	mcltAddBox(g.trim, 0, 0.68, 0, 4.15, 0.16, 4.15)
	mcltAddBox(g.masonry, 0, 1.48, 0, 3.85, 1.44, 3.85)
	mcltAddBox(g.trim, 0, 2.28, 0, 4.02, 0.16, 4.02)

	// Gothic arched entrance frame on +Z face
	mcltAddBox(g.trim, -0.72, 1.25, 1.98, 0.24, 1.85, 0.22)
	mcltAddBox(g.trim, 0.72, 1.25, 1.98, 0.24, 1.85, 0.22)
	mcltAddArch(g.trim, 0, 2.05, 1.98, 1.38, 0.24, 0.62, 0.20, 10, false)

	// Main tower shaft (2.36..11.20m)
	mcltAddBox(g.masonry, 0, 6.78, 0, 3.30, 8.84, 3.30)

	// Horizontal carved stringcourse bands
	for _, bandY := range []float64{5.20, 8.20, 11.10} {
		mcltAddBox(g.trim, 0, bandY, 0, 3.58, 0.20, 3.58)
	}

	// Four corner buttresses rising into tapered pinnacles
	corners := [][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	for _, c := range corners {
		bx, bz := c[0]*1.68, c[1]*1.68
		// Lower stepped buttress
		mcltAddBox(g.masonry, bx, 3.80, bz, 0.56, 7.60, 0.56)
		// Mid buttress
		mcltAddBox(g.masonry, c[0]*1.62, 9.40, c[1]*1.62, 0.44, 3.80, 0.44)
		// Upper corner turret pinnacle flanking clock stage
		px, pz := c[0]*1.88, c[1]*1.88
		mcltAddBox(g.masonry, px, 13.00, pz, 0.46, 3.60, 0.46)
		mcltAddFrustum(g.roof, px, 14.80, pz, 0.28, 16.05, 0.02, 4, true, false)
		mcltAddFrustum(g.metal, px, 16.02, pz, 0.04, 16.38, 0.01, 6, false, true)
	}

	// Recessed Gothic lancet window frames on all 4 sides
	for _, dir := range mcltCardinalDirs() {
		for _, wy := range []float64{3.80, 6.70, 9.65} {
			wx := dir[0] * 1.67
			wz := dir[2] * 1.67
			if dir[0] != 0 {
				mcltAddBox(g.trim, wx, wy, -0.45, 0.10, 1.85, 0.14)
				mcltAddBox(g.trim, wx, wy, 0.45, 0.10, 1.85, 0.14)
				mcltAddBox(g.trim, wx, wy+0.96, 0, 0.10, 0.14, 1.04)
				mcltAddBox(g.trim, wx, wy-0.96, 0, 0.10, 0.14, 1.04)
			} else {
				mcltAddBox(g.trim, -0.45, wy, wz, 0.14, 1.85, 0.10)
				mcltAddBox(g.trim, 0.45, wy, wz, 0.14, 1.85, 0.10)
				mcltAddBox(g.trim, 0, wy+0.96, wz, 1.04, 0.14, 0.10)
				mcltAddBox(g.trim, 0, wy-0.96, wz, 1.04, 0.14, 0.10)
			}
		}
	}

	// Corbeled clock stage (11.20..14.60m)
	mcltAddBox(g.trim, 0, 11.38, 0, 3.74, 0.36, 3.74)
	mcltAddBox(g.masonry, 0, 12.98, 0, 3.68, 2.90, 3.68)
	mcltAddBox(g.trim, 0, 14.54, 0, 3.96, 0.24, 3.96)

	// 4-sided illuminated circular clock faces
	clockY := 12.98
	clockOffset := 1.86
	for _, dir := range mcltCardinalDirs() {
		mcltAddClockFace(g.dial, g.metal,
			dir[0]*clockOffset, clockY, dir[2]*clockOffset,
			dir[0], 0, dir[2],
			1.14, opts.Hour, opts.Minute, false, rng)
	}

	// Open arched belfry lantern (14.66..17.06m)
	mcltAddBox(g.trim, 0, 14.84, 0, 3.20, 0.36, 3.20)
	for _, c := range corners {
		mcltAddBox(g.masonry, c[0]*1.18, 15.96, c[1]*1.18, 0.42, 2.16, 0.42)
	}
	// Belfry arches on all 4 sides
	mcltAddArch(g.trim, 0, 16.32, 1.18, 1.96, 0.32, 0.56, 0.18, 10, false)
	mcltAddArch(g.trim, 0, 16.32, -1.18, 1.96, 0.32, 0.56, 0.18, 10, false)
	mcltAddArch(g.trim, 1.18, 16.32, 0, 1.96, 0.32, 0.56, 0.18, 10, true)
	mcltAddArch(g.trim, -1.18, 16.32, 0, 1.96, 0.32, 0.56, 0.18, 10, true)

	// Belfry crown cornice
	mcltAddBox(g.trim, 0, 17.08, 0, 3.16, 0.22, 3.16)

	// Hanging bronze belfry bell
	if opts.Bell {
		mcltAddBox(g.trim, 0, 16.72, 0, 2.20, 0.16, 0.20)
		mcltAddBell(g.bell, g.metal, 0, 16.64, 0, 1.15, 0.58, 16)
	}

	// Steep 4-sided slate pyramid spire (17.19..21.25m)
	mcltAddFrustum(g.roof, 0, 17.19, 0, 2.02, 20.95, 0.08, 4, true, false)
	// Spire collar & gilded finial needle
	mcltAddFrustum(g.metal, 0, 20.85, 0, 0.22, 21.15, 0.12, 8, true, true)
	mcltAddFrustum(g.metal, 0, 21.15, 0, 0.06, 22.15, 0.012, 8, false, true)
	mcltAddBox(g.metal, 0, 21.65, 0, 0.46, 0.06, 0.06)
}

// ---------------------------------------------------------------------------
// Preset 2: medieval — Stone keep + arched gateway + half-timbered clock house
// ---------------------------------------------------------------------------

func mcltBuildMedieval(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Lower stone keep split by a vaulted gateway tunnel along Z (0..5.20m)
	// Left and right gateway piers
	mcltAddBox(g.masonry, -1.45, 2.60, 0, 1.30, 5.20, 3.80)
	mcltAddBox(g.masonry, 1.45, 2.60, 0, 1.30, 5.20, 3.80)
	// Overhead lintel/vault block above gateway opening (y=3.30..5.20m)
	mcltAddBox(g.masonry, 0, 4.25, 0, 1.64, 1.90, 3.80)

	// Gateway arch voussoirs front & back
	mcltAddArch(g.trim, 0, 2.65, 1.92, 1.64, 0.26, 0.72, 0.22, 10, false)
	mcltAddArch(g.trim, 0, 2.65, -1.92, 1.64, 0.26, 0.72, 0.22, 10, false)

	// Stone buttress footings at corners
	for _, cx := range []float64{-2.12, 2.12} {
		for _, cz := range []float64{-1.82, 1.82} {
			mcltAddBox(g.masonry, cx, 0.90, cz, 0.44, 1.80, 0.44)
		}
	}

	// Corbeled oak jetty beams supporting overhanging upper clock house
	for _, bx := range []float64{-1.70, -0.85, 0, 0.85, 1.70} {
		mcltAddBox(g.trim, bx, 5.32, 0, 0.22, 0.26, 4.55)
	}
	for _, bz := range []float64{-1.65, 0, 1.65} {
		mcltAddBox(g.trim, 0, 5.32, bz, 4.75, 0.26, 0.22)
	}

	// Overhanging half-timbered upper clock house (5.45..10.25m)
	mcltAddBox(g.masonry, 0, 7.85, 0, 4.46, 4.80, 4.26)

	// Exposed dark oak timber framing: corner posts, mid posts, horizontal rails, and X-braces
	for _, sx := range []float64{-2.24, 0, 2.24} {
		for _, sz := range []float64{-2.14, 2.14} {
			mcltAddBox(g.trim, sx, 7.85, sz, 0.22, 4.84, 0.22)
		}
	}
	for _, sx := range []float64{-2.24, 2.24} {
		mcltAddBox(g.trim, sx, 7.85, 0, 0.22, 4.84, 0.22)
	}
	for _, ry := range []float64{5.55, 7.65, 10.18} {
		mcltAddBox(g.trim, 0, ry, 2.14, 4.68, 0.20, 0.22)
		mcltAddBox(g.trim, 0, ry, -2.14, 4.68, 0.20, 0.22)
		mcltAddBox(g.trim, 2.24, ry, 0, 0.22, 0.20, 4.48)
		mcltAddBox(g.trim, -2.24, ry, 0, 0.22, 0.20, 4.48)
	}
	// Diagonal half-timber braces on lower register of upper house
	for _, sz := range []float64{-2.14, 2.14} {
		mcltAddRotBox(g.trim, -1.12, 6.60, sz, 0.14, 2.40, 0.16, 0, 0, 0.62)
		mcltAddRotBox(g.trim, 1.12, 6.60, sz, 0.14, 2.40, 0.16, 0, 0, -0.62)
	}
	for _, sx := range []float64{-2.24, 2.24} {
		mcltAddRotBox(g.trim, sx, 6.60, -1.07, 0.16, 2.40, 0.14, -0.62, 0, 0)
		mcltAddRotBox(g.trim, sx, 6.60, 1.07, 0.16, 2.40, 0.14, 0.62, 0, 0)
	}

	// 4-sided medieval clock faces mounted on upper timber house
	clockY := 8.85
	mcltAddClockFace(g.dial, g.metal, 0, clockY, 2.22, 0, 0, 1, 0.96, opts.Hour, opts.Minute, false, rng)
	mcltAddClockFace(g.dial, g.metal, 0, clockY, -2.22, 0, 0, -1, 0.96, opts.Hour, opts.Minute, false, rng)
	mcltAddClockFace(g.dial, g.metal, 2.32, clockY, 0, 1, 0, 0, 0.96, opts.Hour, opts.Minute, false, rng)
	mcltAddClockFace(g.dial, g.metal, -2.32, clockY, 0, -1, 0, 0, 0.96, opts.Hour, opts.Minute, false, rng)

	// Steep terracotta hipped/pyramid roof (10.25..13.55m)
	mcltAddFrustum(g.roof, 0, 10.20, 0, 3.65, 13.45, 0.92, 4, true, true)

	// Open timber belfry lantern turret on roof peak (13.35..15.15m)
	for _, cx := range []float64{-0.62, 0.62} {
		for _, cz := range []float64{-0.62, 0.62} {
			mcltAddBox(g.trim, cx, 14.25, cz, 0.16, 1.75, 0.16)
		}
	}
	mcltAddBox(g.trim, 0, 13.48, 0, 1.48, 0.16, 1.48)
	mcltAddBox(g.trim, 0, 15.10, 0, 1.56, 0.16, 1.56)

	if opts.Bell {
		mcltAddBox(g.trim, 0, 14.88, 0, 1.24, 0.12, 0.14)
		mcltAddBell(g.bell, g.metal, 0, 14.82, 0, 0.84, 0.42, 14)
	}

	// Turret cap spire & iron weathervane
	mcltAddFrustum(g.roof, 0, 15.18, 0, 1.18, 16.85, 0.04, 4, true, false)
	mcltAddFrustum(g.metal, 0, 16.82, 0, 0.04, 17.65, 0.015, 6, false, true)
	mcltAddBox(g.metal, 0.18, 17.35, 0, 0.42, 0.18, 0.03)
}

// ---------------------------------------------------------------------------
// Preset 3: campanile — Slender terracotta brick Italian piazza tower
// ---------------------------------------------------------------------------

func mcltBuildCampanile(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Broad travertine/stone plinth (0..2.10m)
	mcltAddBox(g.trim, 0, 0.35, 0, 4.10, 0.70, 4.10)
	mcltAddBox(g.masonry, 0, 1.35, 0, 3.60, 1.30, 3.60)
	mcltAddBox(g.trim, 0, 2.08, 0, 3.82, 0.18, 3.82)

	// Arched doorway on +Z
	mcltAddBox(g.trim, -0.62, 1.05, 1.84, 0.22, 1.50, 0.18)
	mcltAddBox(g.trim, 0.62, 1.05, 1.84, 0.22, 1.50, 0.18)
	mcltAddArch(g.trim, 0, 1.75, 1.84, 1.18, 0.20, 0.52, 0.18, 10, false)

	// Slender warm-terracotta brick shaft (2.17..14.00m)
	mcltAddBox(g.masonry, 0, 8.08, 0, 3.12, 11.83, 3.12)

	// Vertical corner pilasters & travertine stringcourses
	for _, cx := range []float64{-1.48, 1.48} {
		for _, cz := range []float64{-1.48, 1.48} {
			mcltAddBox(g.masonry, cx, 8.08, cz, 0.34, 11.83, 0.34)
		}
	}
	for _, cy := range []float64{5.20, 8.40, 10.90, 13.92} {
		mcltAddBox(g.trim, 0, cy, 0, 3.44, 0.20, 3.44)
	}

	// Narrow arched slit windows up the brick shaft
	for _, dir := range mcltCardinalDirs() {
		for _, wy := range []float64{3.80, 6.80, 9.65} {
			wx, wz := dir[0]*1.58, dir[2]*1.58
			if dir[0] != 0 {
				mcltAddBox(g.trim, wx, wy, 0, 0.10, 1.10, 0.36)
			} else {
				mcltAddBox(g.trim, 0, wy, wz, 0.36, 1.10, 0.10)
			}
		}
	}

	// 4 marble-framed clock faces in upper shaft (y=12.40m)
	clockY := 12.40
	clockOff := 1.60
	for _, dir := range mcltCardinalDirs() {
		mcltAddClockFace(g.dial, g.metal,
			dir[0]*clockOff, clockY, dir[2]*clockOff,
			dir[0], 0, dir[2],
			1.04, opts.Hour, opts.Minute, false, rng)
	}

	// Open arched belfry loggia (14.02..17.40m) with double colonnade arches
	mcltAddBox(g.trim, 0, 14.32, 0, 3.52, 0.60, 3.52) // parapet balustrade
	// 4 corner piers + 4 mid colonnade columns
	for _, cx := range []float64{-1.24, 1.24} {
		for _, cz := range []float64{-1.24, 1.24} {
			mcltAddBox(g.trim, cx, 15.90, cz, 0.38, 2.60, 0.38)
		}
	}
	for _, dir := range mcltCardinalDirs() {
		mcltAddFrustum(g.trim, dir[0]*1.24, 14.62, dir[2]*1.24, 0.13, 16.55, 0.11, 10, true, true)
	}
	// Twin arches per side
	for _, s := range []float64{-0.62, 0.62} {
		mcltAddArch(g.trim, s, 16.50, 1.24, 1.06, 0.28, 0.44, 0.15, 8, false)
		mcltAddArch(g.trim, s, 16.50, -1.24, 1.06, 0.28, 0.44, 0.15, 8, false)
		mcltAddArch(g.trim, 1.24, 16.50, s, 1.06, 0.28, 0.44, 0.15, 8, true)
		mcltAddArch(g.trim, -1.24, 16.50, s, 1.06, 0.28, 0.44, 0.15, 8, true)
	}
	// Bold Italian cornice
	mcltAddBox(g.trim, 0, 17.28, 0, 3.68, 0.28, 3.68)

	if opts.Bell {
		mcltAddBox(g.trim, 0, 16.92, 0, 2.30, 0.16, 0.20)
		mcltAddBell(g.bell, g.metal, 0, 16.84, 0, 1.18, 0.60, 16)
	}

	// Octagonal drum + ribbed copper cupola dome (17.42..21.20m)
	mcltAddFrustum(g.masonry, 0, 17.42, 0, 1.38, 18.22, 1.34, 8, true, true)
	// Multi-ring cupola dome profile
	domeRings := [][2]float64{
		{18.22, 1.38},
		{18.75, 1.30},
		{19.35, 1.08},
		{19.90, 0.72},
		{20.32, 0.34},
		{20.55, 0.14},
	}
	for i := 0; i < len(domeRings)-1; i++ {
		mcltAddFrustum(g.roof, 0, domeRings[i][0], 0, domeRings[i][1], domeRings[i+1][0], domeRings[i+1][1], 16, i == 0, i == len(domeRings)-2)
	}
	// Gilded orb & finial needle
	mcltAddFrustum(g.metal, 0, 20.55, 0, 0.22, 20.92, 0.22, 10, true, true)
	mcltAddFrustum(g.metal, 0, 20.92, 0, 0.05, 21.75, 0.012, 8, false, true)
}

// ---------------------------------------------------------------------------
// Preset 4: steampunk — Riveted dark-iron & brass clockwork tower
// ---------------------------------------------------------------------------

func mcltBuildSteampunk(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Heavy riveted cast-iron base (0..2.40m)
	mcltAddBox(g.masonry, 0, 0.40, 0, 4.30, 0.80, 4.30)
	mcltAddBox(g.trim, 0, 0.90, 0, 4.46, 0.20, 4.46)
	mcltAddBox(g.masonry, 0, 1.70, 0, 3.70, 1.40, 3.70)
	// Corner riveted gusset brackets
	for _, cx := range []float64{-1.90, 1.90} {
		for _, cz := range []float64{-1.90, 1.90} {
			mcltAddBox(g.metal, cx, 1.50, cz, 0.36, 1.60, 0.36)
		}
	}

	// Riveted iron shaft (2.40..11.00m)
	mcltAddBox(g.masonry, 0, 6.70, 0, 3.10, 8.60, 3.10)
	// Horizontal bolted steel frame bands
	for _, by := range []float64{2.50, 5.20, 8.00, 10.90} {
		mcltAddBox(g.trim, 0, by, 0, 3.42, 0.24, 3.42)
	}

	// External vertical brass steam pipes at all 4 corners with flanged collars
	for _, cx := range []float64{-1.68, 1.68} {
		for _, cz := range []float64{-1.68, 1.68} {
			mcltAddFrustum(g.metal, cx, 0.80, cz, 0.14, 14.40, 0.14, 10, true, true)
			for _, fy := range []float64{3.2, 6.4, 9.6, 12.6} {
				mcltAddFrustum(g.trim, cx, fy-0.08, cz, 0.20, fy+0.08, 0.20, 10, true, true)
			}
		}
	}

	// Giant interlocking exposed brass cogwheels on all 4 shaft faces
	for _, dir := range mcltCardinalDirs() {
		nx, nz := dir[0], dir[2]
		// Tangent axis along the face
		tx, tz := -nz, nx
		// Primary large gear
		mcltAddGear(g.metal, nx*1.66-tx*0.32, 6.80, nz*1.66-tz*0.32, nx, 0, nz, 1.05, 0.22, 16, 6)
		// Interlocking secondary upper gear
		mcltAddGear(g.metal, nx*1.72+tx*0.64, 8.15, nz*1.72+tz*0.64, nx, 0, nz, 0.68, 0.20, 12, 5)
		// Interlocking lower pinion gear
		mcltAddGear(g.metal, nx*1.70+tx*0.58, 5.45, nz*1.70+tz*0.58, nx, 0, nz, 0.56, 0.20, 10, 4)
	}

	// Industrial brass-trimmed clock housing (11.00..14.40m)
	mcltAddBox(g.masonry, 0, 12.70, 0, 3.50, 3.40, 3.50)
	mcltAddBox(g.trim, 0, 11.12, 0, 3.80, 0.26, 3.80)
	mcltAddBox(g.trim, 0, 14.38, 0, 3.80, 0.26, 3.80)

	// 4 glowing amber clock faces
	for _, dir := range mcltCardinalDirs() {
		mcltAddClockFace(g.dial, g.metal,
			dir[0]*1.78, 12.74, dir[2]*1.78,
			dir[0], 0, dir[2],
			1.12, opts.Hour, opts.Minute, false, rng)
	}

	// Open iron-truss belfry cage (14.50..16.85m)
	for _, cx := range []float64{-1.22, 1.22} {
		for _, cz := range []float64{-1.22, 1.22} {
			mcltAddBox(g.trim, cx, 15.65, cz, 0.26, 2.30, 0.26)
		}
	}
	// Twin exhaust steam stacks flanking the belfry
	mcltAddFrustum(g.metal, -1.55, 14.40, -1.55, 0.16, 17.40, 0.14, 10, true, true)
	mcltAddFrustum(g.metal, 1.55, 14.40, 1.55, 0.16, 17.40, 0.14, 10, true, true)
	mcltAddBox(g.trim, 0, 16.82, 0, 2.86, 0.22, 2.86)

	if opts.Bell {
		mcltAddBox(g.trim, 0, 16.52, 0, 2.30, 0.16, 0.18)
		mcltAddBell(g.bell, g.metal, 0, 16.44, 0, 1.12, 0.56, 16)
	}

	// Riveted copper dome + Tesla lightning coil spire (16.93..19.85m)
	mcltAddFrustum(g.roof, 0, 16.93, 0, 1.48, 17.75, 1.20, 12, true, false)
	mcltAddFrustum(g.roof, 0, 17.75, 0, 1.20, 18.45, 0.52, 12, false, true)
	mcltAddFrustum(g.metal, 0, 18.45, 0, 0.08, 19.95, 0.02, 8, false, true)
	for _, ry := range []float64{18.75, 19.05, 19.35} {
		mcltAddTorusRing(g.metal, 0, ry, 0, 0, 1, 0, 0.34-(ry-18.75)*0.25, 0.045, 12, 6)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: modern — Brutalist concrete-and-glass civic plaza clock monolith
// ---------------------------------------------------------------------------

func mcltBuildModern(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Wide terraced civic plaza podium (0..1.10m)
	mcltAddBox(g.masonry, 0, 0.22, 0, 5.40, 0.44, 5.40)
	mcltAddBox(g.masonry, 0, 0.66, 0, 4.40, 0.44, 4.40)
	mcltAddBox(g.trim, 0, 0.96, 0, 3.60, 0.16, 3.60)

	// Brutalist concrete twin-fin monolith shaft (1.04..12.20m)
	mcltAddBox(g.masonry, 0, 6.62, 0, 2.70, 11.16, 2.70)
	// Projecting vertical architectural concrete fins
	for _, sx := range []float64{-1.42, 1.42} {
		mcltAddBox(g.masonry, sx, 7.60, 0, 0.34, 13.10, 3.10)
	}
	// Recessed vertical glass curtain strips on +Z and -Z
	mcltAddBox(g.trim, 0, 6.40, 1.38, 0.90, 10.20, 0.12)
	mcltAddBox(g.trim, 0, 6.40, -1.38, 0.90, 10.20, 0.12)
	// Crisp horizontal shadow reveal bands
	for _, ry := range []float64{4.20, 7.80, 11.40} {
		mcltAddBox(g.roof, 0, ry, 0, 3.24, 0.12, 3.18)
	}

	// Cantilevered minimalist clock crown (12.20..15.30m)
	mcltAddBox(g.masonry, 0, 13.75, 0, 3.40, 3.10, 3.40)
	mcltAddBox(g.roof, 0, 12.24, 0, 3.56, 0.14, 3.56)
	mcltAddBox(g.roof, 0, 15.32, 0, 3.56, 0.14, 3.56)

	// 4 flush modern LED clock faces
	for _, dir := range mcltCardinalDirs() {
		mcltAddClockFace(g.dial, g.metal,
			dir[0]*1.72, 13.75, dir[2]*1.72,
			dir[0], 0, dir[2],
			1.16, opts.Hour, opts.Minute, false, rng)
	}

	// Open architectural concrete-and-steel belfry slot (15.39..17.30m)
	mcltAddBox(g.masonry, -1.25, 16.35, 0, 0.36, 1.92, 2.80)
	mcltAddBox(g.masonry, 1.25, 16.35, 0, 0.36, 1.92, 2.80)
	mcltAddBox(g.roof, 0, 17.36, 0, 3.10, 0.22, 2.90)

	if opts.Bell {
		mcltAddBox(g.metal, 0, 17.12, 0, 2.14, 0.10, 0.12)
		mcltAddBell(g.bell, g.metal, 0, 17.06, 0, 1.02, 0.48, 16)
	}

	// Sleek asymmetric spire fin (17.47..19.20m)
	mcltAddBox(g.roof, 0, 18.25, 0, 0.24, 1.65, 2.40)
	mcltAddFrustum(g.metal, 0, 18.90, 0, 0.05, 20.10, 0.015, 8, false, true)
}

// ---------------------------------------------------------------------------
// Preset 6: ruined — Crumbled gothic clock tower with broken clock & roof
// ---------------------------------------------------------------------------

func mcltBuildRuined(opts mcltOptions, rng *mcltRNG, g *mcltMeshGroups) {
	// Weathered ashlar plinth (0..2.00m)
	mcltAddBox(g.masonry, 0, 0.32, 0, 4.20, 0.64, 4.20)
	mcltAddBox(g.masonry, 0, 1.30, 0, 3.70, 1.36, 3.70)
	mcltAddBox(g.trim, 0, 2.04, 0, 3.86, 0.16, 3.86)

	// Deterministic fallen stone rubble blocks scattered around the base
	for i := 0; i < 10; i++ {
		ang := float64(i)*0.63 + rng.float64()*0.35
		dist := 2.35 + rng.float64()*0.95
		rx := math.Cos(ang) * dist
		rz := math.Sin(ang) * dist
		sx := 0.35 + rng.float64()*0.42
		sy := 0.22 + rng.float64()*0.28
		sz := 0.32 + rng.float64()*0.38
		mcltAddRotBox(g.masonry, rx, sy*0.5, rz, sx, sy, sz,
			(rng.float64()-0.5)*0.25, rng.float64()*math.Pi, (rng.float64()-0.5)*0.25)
	}

	// Main weathered gothic shaft (2.12..10.50m)
	mcltAddBox(g.masonry, 0, 6.31, 0, 3.24, 8.38, 3.24)
	mcltAddBox(g.trim, 0, 5.40, 0, 3.48, 0.18, 3.48)
	mcltAddBox(g.trim, 0, 8.60, 0, 3.48, 0.18, 3.48)

	// Corner buttresses — one partially crumbled shorter than the others
	corners := [][3]float64{
		{-1, -1, 9.6},
		{1, -1, 10.4},
		{-1, 1, 10.2},
		{1, 1, 6.8}, // crumbled corner buttress
	}
	for _, c := range corners {
		h := c[2]
		mcltAddBox(g.masonry, c[0]*1.64, h*0.5, c[1]*1.64, 0.50, h, 0.50)
	}

	// Damaged clock stage (10.50..13.50m)
	mcltAddBox(g.masonry, 0, 12.00, 0, 3.52, 3.00, 3.52)
	mcltAddBox(g.trim, 0, 10.58, 0, 3.72, 0.20, 3.72)

	// 4 broken clock faces with cracked dials and tilted/drooping hands
	for _, dir := range mcltCardinalDirs() {
		mcltAddClockFace(g.dial, g.metal,
			dir[0]*1.78, 12.02, dir[2]*1.78,
			dir[0], 0, dir[2],
			1.08, opts.Hour, opts.Minute, true, rng)
	}

	// Partially collapsed belfry (3 intact piers, 1 broken stub)
	mcltAddBox(g.masonry, -1.16, 14.55, -1.16, 0.42, 2.10, 0.42)
	mcltAddBox(g.masonry, 1.16, 14.45, -1.16, 0.42, 1.90, 0.42)
	mcltAddBox(g.masonry, -1.16, 14.35, 1.16, 0.42, 1.70, 0.42)
	mcltAddBox(g.masonry, 1.16, 13.85, 1.16, 0.42, 0.70, 0.42) // collapsed pier

	// Surviving arch on -Z side only
	mcltAddArch(g.trim, 0, 14.95, -1.16, 1.90, 0.30, 0.52, 0.18, 8, false)

	if opts.Bell {
		// Slightly tilted timber yoke & bronze bell
		mcltAddRotBox(g.trim, -0.05, 15.05, -0.15, 2.10, 0.15, 0.18, 0, 0, -0.10)
		mcltAddBell(g.bell, g.metal, -0.05, 14.96, -0.15, 1.05, 0.54, 14)
	}

	// Jagged/broken weathered stone roof cap tilted over the surviving side
	mcltAddRotBox(g.roof, -0.35, 15.85, -0.45, 2.35, 0.36, 2.25, 0.18, 0.08, -0.22)
	mcltAddFrustum(g.roof, -0.45, 15.70, -0.55, 1.15, 17.35, 0.24, 4, true, true)
}

// ---------------------------------------------------------------------------
// Clock face, bell, gear, and arch architectural builders
// ---------------------------------------------------------------------------

func mcltCardinalDirs() [][3]float64 {
	return [][3]float64{
		{0, 0, 1},
		{0, 0, -1},
		{1, 0, 0},
		{-1, 0, 0},
	}
}

// mcltFaceBasis returns right (u) and up (v) unit vectors for a clock face
// with outward normal n = (nx, ny, nz), such that u x v = n.
func mcltFaceBasis(nx, ny, nz float64) (ux, uy, uz, vx, vy, vz float64) {
	if math.Abs(ny) > 0.99 {
		ux, uy, uz = 1, 0, 0
	} else {
		// right = normalize(worldUp x n) -> actually for outward n looking AT the face,
		// viewer's right is (-nz, 0, nx) so 3 o'clock is to the viewer's right!
		// Wait: when looking from +Z toward origin (n=(0,0,1)), viewer's right is +X.
		// Cross(up=(0,1,0), n=(0,0,1)) = (1,0,0). Correct!
		// Check n=(1,0,0) (looking from +X toward origin): viewer's right is -Z.
		// Cross((0,1,0), (1,0,0)) = (0,0,-1). Correct!
		ux, uy, uz = mcltNormalize3(nz, 0, -nx)
		// Double-check: Cross((0,1,0), (nx,0,nz)) = (nz, 0, -nx).
		// For n=(0,0,1): (1,0,0). For n=(1,0,0): (0,0,-1). For n=(0,0,-1): (-1,0,0). For n=(-1,0,0): (0,0,1).
		// That puts 3 o'clock to the viewer's right on ALL 4 faces!
	}
	// v = n x u (or worldUp for vertical faces)
	vx, vy, vz = mcltNormalize3(
		ny*uz-nz*uy,
		nz*ux-nx*uz,
		nx*uy-ny*ux,
	)
	// Ensure v points upward when face is vertical: Cross(n=(0,0,1), u=(1,0,0)) = (0,1,0).
	return ux, uy, uz, vx, vy, vz
}

func mcltAddClockFace(dialM, metalM *mcltSubmesh, cx, cy, cz, nx, ny, nz, radius, hour, minute float64, broken bool, rng *mcltRNG) {
	ux, uy, uz, vx, vy, vz := mcltFaceBasis(nx, ny, nz)

	// Dial disc slightly proud of wall
	dx, dy, dz := cx+nx*0.02, cy+ny*0.02, cz+nz*0.02
	dialSegs := 24
	if broken {
		// Partial/cracked dial missing a wedge
		mcltAddArcDisc(dialM, dx, dy, dz, nx, ny, nz, radius*0.95, 0.25, math.Pi*1.72, 18)
	} else {
		mcltAddDisc(dialM, dx, dy, dz, nx, ny, nz, radius*0.95, dialSegs)
	}

	// Molded circular bezel ring
	mcltAddTorusRing(metalM, cx+nx*0.05, cy+ny*0.05, cz+nz*0.05, nx, ny, nz, radius, radius*0.075, 24, 8)

	// 12 Roman hour tick marks around the perimeter
	for i := 0; i < 12; i++ {
		if broken && (i == 1 || i == 2 || i == 8) {
			continue
		}
		ang := float64(i) * (math.Pi / 6.0) // 0 = 12 o'clock, clockwise
		sinA, cosA := math.Sin(ang), math.Cos(ang)
		tickR := radius * 0.78
		tickLen := radius * 0.14
		tickW := radius * 0.036
		if i%3 == 0 {
			tickLen = radius * 0.19
			tickW = radius * 0.054
		}
		// Radial direction on face: d = sinA * u + cosA * v
		rx := sinA*ux + cosA*vx
		ry := sinA*uy + cosA*vy
		rz := sinA*uz + cosA*vz
		px := cx + nx*0.055 + rx*tickR
		py := cy + ny*0.055 + ry*tickR
		pz := cz + nz*0.055 + rz*tickR
		mcltAddOrientedBar(metalM, px, py, pz, rx, ry, rz, nx, ny, nz, tickLen, tickW, 0.04)
	}

	// Center hub boss
	mcltAddCylinderBetween(metalM,
		cx+nx*0.02, cy+ny*0.02, cz+nz*0.02,
		cx+nx*0.13, cy+ny*0.13, cz+nz*0.13,
		radius*0.09, radius*0.06, 10, false, true)

	// Hour hand angle: clockwise from 12 o'clock
	hourAngle := (math.Mod(hour, 12) + math.Mod(minute, 60)/60.0) * (math.Pi / 6.0)
	minAngle := math.Mod(minute, 60) * (math.Pi / 30.0)
	if broken {
		// Drooped/askew hands on ruined clock face
		hourAngle += 0.45 + (rng.float64()-0.5)*0.25
		minAngle = math.Pi*0.92 + (rng.float64()-0.5)*0.20
	}

	// Hour hand
	hSin, hCos := math.Sin(hourAngle), math.Cos(hourAngle)
	hrx, hry, hrz := hSin*ux+hCos*vx, hSin*uy+hCos*vy, hSin*uz+hCos*vz
	hLen := radius * 0.52
	mcltAddOrientedBar(metalM,
		cx+nx*0.075+hrx*(hLen*0.42), cy+ny*0.075+hry*(hLen*0.42), cz+nz*0.075+hrz*(hLen*0.42),
		hrx, hry, hrz, nx, ny, nz, hLen, radius*0.072, 0.032)

	// Minute hand
	mSin, mCos := math.Sin(minAngle), math.Cos(minAngle)
	mrx, mry, mrz := mSin*ux+mCos*vx, mSin*uy+mCos*vy, mSin*uz+mCos*vz
	mLen := radius * 0.78
	mcltAddOrientedBar(metalM,
		cx+nx*0.105+mrx*(mLen*0.44), cy+ny*0.105+mry*(mLen*0.44), cz+nz*0.105+mrz*(mLen*0.44),
		mrx, mry, mrz, nx, ny, nz, mLen, radius*0.048, 0.028)
}

// mcltAddBell creates a lathe-profiled bronze church bell hanging down from yTop,
// with a metallic clapper inside.
func mcltAddBell(bellM, metalM *mcltSubmesh, cx, yTop, cz, height, rimR float64, segs int) {
	// Bell profile from crown (top) down to flared sound bow (bottom)
	profile := [][2]float64{
		{0.00, rimR * 0.24},
		{0.12, rimR * 0.44},
		{0.34, rimR * 0.50},
		{0.62, rimR * 0.62},
		{0.84, rimR * 0.86},
		{1.00, rimR},
	}
	for i := 0; i < len(profile)-1; i++ {
		y0 := yTop - profile[i+1][0]*height
		y1 := yTop - profile[i][0]*height
		r0 := profile[i+1][1]
		r1 := profile[i][1]
		mcltAddFrustum(bellM, cx, y0, cz, r0, y1, r1, segs, i == len(profile)-2, i == 0)
	}
	// Hanging clapper rod and ball
	mcltAddFrustum(metalM, cx, yTop-height*1.10, cz, rimR*0.07, yTop-height*0.15, rimR*0.05, 8, true, false)
	mcltAddFrustum(metalM, cx, yTop-height*1.16, cz, rimR*0.16, yTop-height*0.98, rimR*0.16, 10, true, true)
}

// mcltAddGear constructs a toothed steampunk cogwheel oriented along normal (nx,ny,nz).
func mcltAddGear(m *mcltSubmesh, cx, cy, cz, nx, ny, nz, radius, thickness float64, teeth, spokes int) {
	ux, uy, uz, vx, vy, vz := mcltFaceBasis(nx, ny, nz)
	// Outer rim ring
	mcltAddTorusRing(m, cx, cy, cz, nx, ny, nz, radius*0.86, thickness*0.52, teeth*2, 8)
	// Center hub
	mcltAddCylinderBetween(m,
		cx-nx*(thickness*0.6), cy-ny*(thickness*0.6), cz-nz*(thickness*0.6),
		cx+nx*(thickness*0.6), cy+ny*(thickness*0.6), cz+nz*(thickness*0.6),
		radius*0.24, radius*0.24, 12, true, true)
	// Spokes
	for i := 0; i < spokes; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(spokes))
		rx := math.Cos(ang)*ux + math.Sin(ang)*vx
		ry := math.Cos(ang)*uy + math.Sin(ang)*vy
		rz := math.Cos(ang)*uz + math.Sin(ang)*vz
		spokeLen := radius * 0.72
		mcltAddOrientedBar(m,
			cx+rx*(spokeLen*0.5), cy+ry*(spokeLen*0.5), cz+rz*(spokeLen*0.5),
			rx, ry, rz, nx, ny, nz, spokeLen, radius*0.09, thickness*0.65)
	}
	// Gear teeth around perimeter
	toothW := (2.0 * math.Pi * radius / float64(teeth)) * 0.44
	toothLen := radius * 0.22
	for i := 0; i < teeth; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(teeth))
		rx := math.Cos(ang)*ux + math.Sin(ang)*vx
		ry := math.Cos(ang)*uy + math.Sin(ang)*vy
		rz := math.Cos(ang)*uz + math.Sin(ang)*vz
		dist := radius * 0.94
		mcltAddOrientedBar(m,
			cx+rx*dist, cy+ry*dist, cz+rz*dist,
			rx, ry, rz, nx, ny, nz, toothLen, toothW, thickness*0.92)
	}
}

// mcltAddArch builds a semicircular masonry arch voussoir ring.
// If axisZ is false, the arch spans along X at fixed Z; if true, it spans along Z at fixed X.
func mcltAddArch(m *mcltSubmesh, cx, yBase, cz, span, depth, archRise, thickness float64, segs int, axisZ bool) {
	halfSpan := span * 0.5
	for i := 0; i < segs; i++ {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		tm := 0.5 * (t0 + t1)

		x0, y0 := -math.Cos(t0)*halfSpan, math.Sin(t0)*archRise
		x1, y1 := -math.Cos(t1)*halfSpan, math.Sin(t1)*archRise
		dx, dy := x1-x0, y1-y0
		segLen := math.Sqrt(dx*dx+dy*dy) * 1.12
		mx := -math.Cos(tm) * halfSpan
		my := yBase + math.Sin(tm)*archRise
		dirX, dirY := mcltNormalize2(dx, dy)

		if !axisZ {
			mcltAddOrientedBar(m, cx+mx, my, cz, dirX, dirY, 0, 0, 0, 1, segLen, thickness, depth)
		} else {
			mcltAddOrientedBar(m, cx, my, cz+mx, 0, dirY, dirX, 1, 0, 0, segLen, thickness, depth)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-level mesh primitives (pure Go, deterministic)
// ---------------------------------------------------------------------------

func (m *mcltSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64, u0, v0, u1, v1 float64) {
	base := uint32(len(m.positions))
	nx, ny, nz := mcltNormalize3(n[0], n[1], n[2])
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	m.positions = append(m.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	m.normals = append(m.normals, nv, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mcltAddBox(m *mcltSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, 0, 0, sx, sy)
	// -Z
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, 0, 0, sx, sy)
	// +X
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, 0, 0, sz, sy)
	// -X
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, 0, 0, sz, sy)
	// +Y
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, 0, 0, sx, sz)
	// -Y
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, 0, 0, sx, sz)
}

func mcltAddRotBox(m *mcltSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	cxr, sxr := math.Cos(rotX), math.Sin(rotX)
	cyr, syr := math.Cos(rotY), math.Sin(rotY)
	czr, szr := math.Cos(rotZ), math.Sin(rotZ)

	rot := func(x, y, z float64) [3]float64 {
		// X rotation
		y1 := y*cxr - z*sxr
		z1 := y*sxr + z*cxr
		// Y rotation
		x2 := x*cyr + z1*syr
		z2 := -x*syr + z1*cyr
		// Z rotation
		x3 := x2*czr - y1*szr
		y3 := x2*szr + y1*czr
		return [3]float64{x3, y3, z2}
	}
	pt := func(x, y, z float64) [3]float64 {
		r := rot(x, y, z)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), rot(0, 0, 1), 0, 0, sx, sy)
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), rot(0, 0, -1), 0, 0, sx, sy)
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), rot(1, 0, 0), 0, 0, sz, sy)
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), rot(-1, 0, 0), 0, 0, sz, sy)
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), rot(0, 1, 0), 0, 0, sx, sz)
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), rot(0, -1, 0), 0, 0, sx, sz)
}

// mcltAddOrientedBar adds a box centered at (cx,cy,cz) with length along axis a,
// depth along axis n (orthogonal to a), and width along w = n x a.
func mcltAddOrientedBar(m *mcltSubmesh, cx, cy, cz, ax, ay, az, nx, ny, nz, length, width, depth float64) {
	ax, ay, az = mcltNormalize3(ax, ay, az)
	nx, ny, nz = mcltNormalize3(nx, ny, nz)
	wx, wy, wz := mcltNormalize3(
		ny*az-nz*ay,
		nz*ax-nx*az,
		nx*ay-ny*ax,
	)
	// Re-orthogonalize n = a x w
	nx, ny, nz = mcltNormalize3(
		ay*wz-az*wy,
		az*wx-ax*wz,
		ax*wy-ay*wx,
	)

	hl, hw, hd := length*0.5, width*0.5, depth*0.5
	pt := func(la, lw, ld float64) [3]float64 {
		return [3]float64{
			cx + ax*la + wx*lw + nx*ld,
			cy + ay*la + wy*lw + ny*ld,
			cz + az*la + wz*lw + nz*ld,
		}
	}

	m.addQuad(pt(-hl, -hw, hd), pt(hl, -hw, hd), pt(hl, hw, hd), pt(-hl, hw, hd), [3]float64{nx, ny, nz}, 0, 0, 1, 1)
	m.addQuad(pt(hl, -hw, -hd), pt(-hl, -hw, -hd), pt(-hl, hw, -hd), pt(hl, hw, -hd), [3]float64{-nx, -ny, -nz}, 0, 0, 1, 1)
	m.addQuad(pt(hl, -hw, hd), pt(hl, -hw, -hd), pt(hl, hw, -hd), pt(hl, hw, hd), [3]float64{ax, ay, az}, 0, 0, 1, 1)
	m.addQuad(pt(-hl, -hw, -hd), pt(-hl, -hw, hd), pt(-hl, hw, hd), pt(-hl, hw, -hd), [3]float64{-ax, -ay, -az}, 0, 0, 1, 1)
	m.addQuad(pt(-hl, hw, hd), pt(hl, hw, hd), pt(hl, hw, -hd), pt(-hl, hw, -hd), [3]float64{wx, wy, wz}, 0, 0, 1, 1)
	m.addQuad(pt(-hl, -hw, -hd), pt(hl, -hw, -hd), pt(hl, -hw, hd), pt(-hl, -hw, hd), [3]float64{-wx, -wy, -wz}, 0, 0, 1, 1)
}

func mcltAddFrustum(m *mcltSubmesh, cx, y0, cz, r0, y1, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	angleOff := 0.0
	if segs == 4 {
		angleOff = math.Pi * 0.25 // align square pyramid faces with cardinal axes
	}
	h := y1 - y0
	slopeY := (r0 - r1) / math.Max(math.Abs(h), 1e-6)

	for i := 0; i < segs; i++ {
		a0 := angleOff + 2.0*math.Pi*float64(i)/float64(segs)
		a1 := angleOff + 2.0*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		p0 := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p1 := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p2 := [3]float64{cx + c1*r1, y1, cz + s1*r1}
		p3 := [3]float64{cx + c0*r1, y1, cz + s0*r1}
		// Outward normal: note angle increases clockwise around +Y (cos, sin in XZ),
		// so p0 -> p1 -> p2 -> p3 winds inward unless reversed. Reversing p1, p0, p3, p2 gives outward CCW!
		m.addQuad(p1, p0, p3, p2, [3]float64{cm, slopeY, sm}, float64(i)/float64(segs), 0, float64(i+1)/float64(segs), 1)
	}

	if capBot && r0 > 1e-6 {
		base := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := angleOff + 2.0*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + c*r0), Y: float32(y0), Z: float32(cz + s*r0)})
			m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			n := (i + 1) % segs
			m.indices = append(m.indices, base, base+1+uint32(i), base+1+uint32(n))
		}
	}

	if capTop && r1 > 1e-6 {
		base := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := angleOff + 2.0*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + c*r1), Y: float32(y1), Z: float32(cz + s*r1)})
			m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			n := (i + 1) % segs
			m.indices = append(m.indices, base, base+1+uint32(n), base+1+uint32(i))
		}
	}
}

func mcltAddCylinderBetween(m *mcltSubmesh, ax, ay, az, bx, by, bz, r0, r1 float64, segs int, capA, capB bool) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	nx, ny, nz := dx/length, dy/length, dz/length
	ux, uy, uz, vx, vy, vz := mcltFaceBasis(nx, ny, nz)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		r0x, r0y, r0z := c0*ux+s0*vx, c0*uy+s0*vy, c0*uz+s0*vz
		r1x, r1y, r1z := c1*ux+s1*vx, c1*uy+s1*vy, c1*uz+s1*vz
		rmx, rmy, rmz := cm*ux+sm*vx, cm*uy+sm*vy, cm*uz+sm*vz

		p0 := [3]float64{ax + r0x*r0, ay + r0y*r0, az + r0z*r0}
		p1 := [3]float64{ax + r1x*r0, ay + r1y*r0, az + r1z*r0}
		p2 := [3]float64{bx + r1x*r1, by + r1y*r1, bz + r1z*r1}
		p3 := [3]float64{bx + r0x*r1, by + r0y*r1, bz + r0z*r1}
		m.addQuad(p0, p1, p2, p3, [3]float64{rmx, rmy, rmz}, float64(i)/float64(segs), 0, float64(i+1)/float64(segs), 1)
	}

	if capA && r0 > 1e-6 {
		mcltAddDisc(m, ax, ay, az, -nx, -ny, -nz, r0, segs)
	}
	if capB && r1 > 1e-6 {
		mcltAddDisc(m, bx, by, bz, nx, ny, nz, r1, segs)
	}
}

func mcltAddDisc(m *mcltSubmesh, cx, cy, cz, nx, ny, nz, radius float64, segs int) {
	mcltAddArcDisc(m, cx, cy, cz, nx, ny, nz, radius, 0, 2.0*math.Pi, segs)
}

func mcltAddArcDisc(m *mcltSubmesh, cx, cy, cz, nx, ny, nz, radius, startAng, sweepAng float64, segs int) {
	nx, ny, nz = mcltNormalize3(nx, ny, nz)
	ux, uy, uz, vx, vy, vz := mcltFaceBasis(nx, ny, nz)

	base := uint32(len(m.positions))
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)})
	m.normals = append(m.normals, nv)
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	for i := 0; i <= segs; i++ {
		a := startAng + sweepAng*float64(i)/float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		px := cx + (c*ux+s*vx)*radius
		py := cy + (c*uy+s*vy)*radius
		pz := cz + (c*uz+s*vz)*radius
		m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
		m.normals = append(m.normals, nv)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, base, base+1+uint32(i), base+2+uint32(i))
	}
}

func mcltAddTorusRing(m *mcltSubmesh, cx, cy, cz, nx, ny, nz, majorR, minorR float64, majSegs, minSegs int) {
	nx, ny, nz = mcltNormalize3(nx, ny, nz)
	ux, uy, uz, vx, vy, vz := mcltFaceBasis(nx, ny, nz)

	ringPt := func(uAng, vAng float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(uAng), math.Sin(uAng)
		cv, sv := math.Cos(vAng), math.Sin(vAng)
		rx, ry, rz := cu*ux+su*vx, cu*uy+su*vy, cu*uz+su*vz
		dnx, dny, dnz := cv*rx+sv*nx, cv*ry+sv*ny, cv*rz+sv*nz
		px := cx + rx*(majorR+minorR*cv) + nx*(minorR*sv)
		py := cy + ry*(majorR+minorR*cv) + ny*(minorR*sv)
		pz := cz + rz*(majorR+minorR*cv) + nz*(minorR*sv)
		return [3]float64{px, py, pz}, [3]float64{dnx, dny, dnz}
	}

	for i := 0; i < majSegs; i++ {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			p0, n0 := ringPt(u0, v0)
			p1, _ := ringPt(u1, v0)
			p2, _ := ringPt(u1, v1)
			p3, _ := ringPt(u0, v1)
			m.addQuad(p0, p1, p2, p3, n0, float64(i)/float64(majSegs), float64(j)/float64(minSegs), float64(i+1)/float64(majSegs), float64(j+1)/float64(minSegs))
		}
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mcltNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcltNormalize2(x, y float64) (float64, float64) {
	l := math.Sqrt(x*x + y*y)
	if l <= 1e-12 {
		return 1, 0
	}
	return x / l, y / l
}

func mcltSRGBToLinear(c float64) float64 {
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

func mcltRGB(r, g, b float64) [3]float64 {
	return [3]float64{mcltSRGBToLinear(r), mcltSRGBToLinear(g), mcltSRGBToLinear(b)}
}

type mcltRNG struct {
	state uint64
}

func mcltNewRNG(seed int64) *mcltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcltRNG{state: s}
}

func (r *mcltRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcltRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcltCleanZero(v[0]), mcltCleanZero(v[1]), mcltCleanZero(v[2])}
}

func mcltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshclocktower-*.tmp")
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
