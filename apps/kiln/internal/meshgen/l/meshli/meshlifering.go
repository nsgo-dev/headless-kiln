package meshli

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
	mlfrDefaultPreset = "ring"
	mlfrDefaultScale  = 1.0
	mlfrDefaultRope   = true
	mlfrDefaultSeed   = int64(1)
)

var MeshliferingCommand = &clikit.Command{
	Name:    "meshlifering",
	Summary: "Generate procedural maritime lifebuoy ring, pier rescue cabinet, dock post, vintage liner, poolside station, and ship-rail cradle GLBs",
	Define:  mlfrDefine,
}

type mlfrOptions struct {
	Preset  string
	Scale   float64
	Rope    bool
	Post    bool
	PostSet bool
	Color   string
	Seed    int64
}

type mlfrReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Rope      bool       `json:"rope"`
	Post      bool       `json:"post"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlfrResult struct {
	clikit.Result
	mlfrReport
}

func mlfrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		rope    bool
		post    bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mlfrDefaultPreset, "lifebuoy `style`: ring, cabinet, post, vintage, pool, or shiprail")
	fs.Float64Var(&scale, "scale", mlfrDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&rope, "rope", mlfrDefaultRope, "include looped grab rope and coiled throw line")
	fs.BoolVar(&post, "post", false, "include pier mounting post or stand (defaults true for cabinet, post, and pool)")
	fs.StringVar(&color, "color", "", "lifebuoy color `scheme`: orange, red, white, yellow, or vintage (empty uses style default)")
	fs.Int64Var(&seed, "seed", mlfrDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lifering takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lifering needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mlfrValidPreset(preset) {
			return clikit.Usagef("-style must be ring, cabinet, post, vintage, pool, or shiprail, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mlfrValidColor(color) {
			return clikit.Usagef("-color must be orange, red, white, yellow, or vintage, got %q", color)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		opts := mlfrOptions{
			Preset:  preset,
			Scale:   scale,
			Rope:    rope,
			Post:    post,
			PostSet: visited["post"],
			Color:   color,
			Seed:    seed,
		}

		rep, err := mlfrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlfrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlifering"},
			mlfrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, rope=%t, post=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Rope, rep.Post, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlfrValidPreset(p string) bool {
	switch p {
	case "ring", "cabinet", "post", "vintage", "pool", "shiprail":
		return true
	default:
		return false
	}
}

func mlfrValidColor(c string) bool {
	switch c {
	case "orange", "red", "white", "yellow", "vintage":
		return true
	default:
		return false
	}
}

type mlfrResolvedConfig struct {
	preset string
	color  string
	scale  float64
	rope   bool
	post   bool
	seed   int64
}

func mlfrResolveConfig(opts mlfrOptions) (mlfrResolvedConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mlfrDefaultPreset
	}
	if !mlfrValidPreset(preset) {
		return mlfrResolvedConfig{}, fmt.Errorf("gen mesh lifering: unsupported style %q", preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mlfrDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mlfrResolvedConfig{}, fmt.Errorf("gen mesh lifering: scale must be finite and > 0, got %v", scale)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		switch preset {
		case "vintage":
			color = "vintage"
		case "pool":
			color = "white"
		default:
			color = "orange"
		}
	}
	if !mlfrValidColor(color) {
		return mlfrResolvedConfig{}, fmt.Errorf("gen mesh lifering: unsupported color %q", color)
	}

	post := opts.Post
	if !opts.PostSet {
		switch preset {
		case "cabinet", "post", "pool":
			post = true
		default:
			post = false
		}
	}

	return mlfrResolvedConfig{
		preset: preset,
		color:  color,
		scale:  scale,
		rope:   opts.Rope,
		post:   post,
		seed:   opts.Seed,
	}, nil
}

type mlfrPalette struct {
	ringColor      [3]float64
	ringRough      float32
	ringMetal      float32
	bandColor      [3]float64
	bandRough      float32
	bandMetal      float32
	ropeColor      [3]float64
	ropeRough      float32
	structColor    [3]float64
	structRough    float32
	structMetal    float32
	signColor      [3]float64
	signRough      float32
	signMetal      float32
	beaconColor    [3]float64
	beaconEmissive [3]float64
	beaconRough    float32
}

func mlfrSelectPalette(cfg mlfrResolvedConfig) mlfrPalette {
	// Default international-orange marine lifebuoy palette.
	p := mlfrPalette{
		ringColor:      mlfrSRGB(0.95, 0.31, 0.06),
		ringRough:      0.38,
		ringMetal:      0.02,
		bandColor:      mlfrSRGB(0.96, 0.97, 0.98),
		bandRough:      0.22,
		bandMetal:      0.18,
		ropeColor:      mlfrSRGB(0.93, 0.93, 0.90),
		ropeRough:      0.86,
		structColor:    mlfrSRGB(0.62, 0.65, 0.68),
		structRough:    0.34,
		structMetal:    0.82,
		signColor:      mlfrSRGB(0.84, 0.14, 0.12),
		signRough:      0.32,
		signMetal:      0.10,
		beaconColor:    mlfrSRGB(1.00, 0.72, 0.18),
		beaconEmissive: [3]float64{1.25, 0.68, 0.12},
		beaconRough:    0.18,
	}

	switch cfg.color {
	case "orange":
		p.ringColor = mlfrSRGB(0.95, 0.31, 0.06)
		p.bandColor = mlfrSRGB(0.96, 0.97, 0.98)
	case "red":
		p.ringColor = mlfrSRGB(0.82, 0.11, 0.10)
		p.bandColor = mlfrSRGB(0.96, 0.96, 0.96)
	case "white":
		p.ringColor = mlfrSRGB(0.94, 0.95, 0.96)
		p.bandColor = mlfrSRGB(0.10, 0.38, 0.78)
		p.bandRough = 0.34
		p.bandMetal = 0.05
	case "yellow":
		p.ringColor = mlfrSRGB(0.95, 0.76, 0.08)
		p.bandColor = mlfrSRGB(0.97, 0.97, 0.98)
	case "vintage":
		p.ringColor = mlfrSRGB(0.88, 0.84, 0.76)
		p.ringRough = 0.78
		p.ringMetal = 0.0
		p.bandColor = mlfrSRGB(0.09, 0.16, 0.32)
		p.bandRough = 0.76
		p.bandMetal = 0.0
		p.ropeColor = mlfrSRGB(0.66, 0.54, 0.36)
		p.ropeRough = 0.92
	}

	switch cfg.preset {
	case "cabinet":
		// Weatherproof yellow fiberglass housing (or red when ring is yellow).
		if cfg.color == "yellow" {
			p.structColor = mlfrSRGB(0.82, 0.16, 0.12)
		} else {
			p.structColor = mlfrSRGB(0.92, 0.70, 0.08)
		}
		p.structRough = 0.28
		p.structMetal = 0.06
		p.signColor = mlfrSRGB(0.85, 0.13, 0.11)
		p.signRough = 0.30
		p.signMetal = 0.15
	case "post":
		// Weathered boardwalk timber piling.
		p.structColor = mlfrSRGB(0.38, 0.28, 0.19)
		p.structRough = 0.86
		p.structMetal = 0.02
		p.signColor = mlfrSRGB(0.82, 0.13, 0.11)
		p.signRough = 0.32
		p.signMetal = 0.08
	case "vintage":
		// Brushed marine brass hook/plaque.
		p.structColor = mlfrSRGB(0.72, 0.56, 0.24)
		p.structRough = 0.30
		p.structMetal = 0.88
		p.signColor = mlfrSRGB(0.14, 0.20, 0.34)
		p.signRough = 0.42
		p.signMetal = 0.25
	case "pool":
		// Powder-coated poolside aluminum stand and shepherd's hook pole.
		p.structColor = mlfrSRGB(0.86, 0.90, 0.93)
		p.structRough = 0.26
		p.structMetal = 0.72
		p.signColor = mlfrSRGB(0.76, 0.81, 0.86)
		p.signRough = 0.22
		p.signMetal = 0.86
		p.beaconColor = mlfrSRGB(0.12, 0.52, 0.88)
		p.beaconEmissive = [3]float64{0.08, 0.24, 0.45}
	case "shiprail":
		// White marine-enamel painted steel deck railing and stainless cradle.
		p.structColor = mlfrSRGB(0.92, 0.93, 0.94)
		p.structRough = 0.28
		p.structMetal = 0.35
		p.signColor = mlfrSRGB(0.75, 0.78, 0.82)
		p.signRough = 0.24
		p.signMetal = 0.88
		p.beaconColor = mlfrSRGB(1.00, 0.80, 0.22)
		p.beaconEmissive = [3]float64{1.60, 0.95, 0.18}
	}

	return p
}

type mlfrBuckets struct {
	body      *mlfrSubmesh
	solas     *mlfrSubmesh
	rope      *mlfrSubmesh
	structure *mlfrSubmesh
	sign      *mlfrSubmesh
	beacon    *mlfrSubmesh
}

func mlfrNewBuckets() *mlfrBuckets {
	return &mlfrBuckets{
		body:      &mlfrSubmesh{},
		solas:     &mlfrSubmesh{},
		rope:      &mlfrSubmesh{},
		structure: &mlfrSubmesh{},
		sign:      &mlfrSubmesh{},
		beacon:    &mlfrSubmesh{},
	}
}

func (b *mlfrBuckets) all() []*mlfrSubmesh {
	return []*mlfrSubmesh{b.body, b.solas, b.rope, b.structure, b.sign, b.beacon}
}

// mlfrBuild constructs the deterministic procedural lifebuoy rescue prop model.
func mlfrBuild(opts mlfrOptions) (*scenemodel.Built, mlfrReport, error) {
	cfg, err := mlfrResolveConfig(opts)
	if err != nil {
		return nil, mlfrReport{}, err
	}

	rng := mlfrNewRNG(cfg.seed)
	b := mlfrNewBuckets()

	switch cfg.preset {
	case "ring":
		mlfrBuildPresetRing(cfg, rng, b)
	case "cabinet":
		mlfrBuildPresetCabinet(cfg, rng, b)
	case "post":
		mlfrBuildPresetPost(cfg, rng, b)
	case "vintage":
		mlfrBuildPresetVintage(cfg, rng, b)
	case "pool":
		mlfrBuildPresetPool(cfg, rng, b)
	case "shiprail":
		mlfrBuildPresetShipRail(cfg, rng, b)
	}

	// Apply uniform scale and ground cleanly on y=0.
	mlfrScaleAndGround(b, cfg.scale)

	pal := mlfrSelectPalette(cfg)

	type mlfrMatSpec struct {
		name     string
		sub      *mlfrSubmesh
		color    [3]float64
		emissive [3]float64
		rough    float32
		metal    float32
	}
	specs := []mlfrMatSpec{
		{"lifering_body", b.body, pal.ringColor, [3]float64{}, pal.ringRough, pal.ringMetal},
		{"lifering_solas", b.solas, pal.bandColor, [3]float64{}, pal.bandRough, pal.bandMetal},
		{"lifering_rope", b.rope, pal.ropeColor, [3]float64{}, pal.ropeRough, 0.0},
		{"lifering_structure", b.structure, pal.structColor, [3]float64{}, pal.structRough, pal.structMetal},
		{"lifering_sign", b.sign, pal.signColor, [3]float64{}, pal.signRough, pal.signMetal},
		{"lifering_beacon", b.beacon, pal.beaconColor, pal.beaconEmissive, pal.beaconRough, 0.08},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.rough,
			Metallic:  sp.metal,
		}
		if sp.emissive[0] > 0 || sp.emissive[1] > 0 || sp.emissive[2] > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sp.emissive[0]),
				Y: float32(sp.emissive[1]),
				Z: float32(sp.emissive[2]),
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lifering")
	if err := root.AddChild(node); err != nil {
		return nil, mlfrReport{}, fmt.Errorf("gen mesh lifering: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lifering": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lifering",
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

	rep := mlfrReport{
		Preset:    cfg.preset,
		Color:     cfg.color,
		Scale:     cfg.scale,
		Rope:      cfg.rope,
		Post:      cfg.post,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlfrCleanVec3(bMin),
		BoundsMax: mlfrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlfrWriteGLB(outPath string, opts mlfrOptions) (mlfrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlfrReport{}, errors.New("gen mesh lifering: output path is required")
	}

	built, rep, err := mlfrBuild(opts)
	if err != nil {
		return mlfrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlfrReport{}, fmt.Errorf("gen mesh lifering: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlfrReport{}, fmt.Errorf("gen mesh lifering: mkdir: %w", err)
	}
	if err := mlfrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlfrReport{}, fmt.Errorf("gen mesh lifering: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Shared Lifebuoy Ring Builder
// ---------------------------------------------------------------------------

// mlfrAddLifeRing builds a lifebuoy torus in the plane spanned by (axisU, axisV) with normal axisN.
// It places 4 reflective SOLAS bands at 45/135/225/315 deg, 4 rope beckets at 0/90/180/270 deg,
// and optionally 4 draped grab-line loops around the perimeter.
func mlfrAddLifeRing(
	b *mlfrBuckets,
	rng *mlfrRNG,
	center, axisU, axisV, axisN [3]float64,
	majorR, minorR float64,
	includeRope bool,
	vintageBands bool,
) {
	// Main molded torus body.
	mlfrAddTorusSegment(b.body, center, axisU, axisV, axisN, majorR, minorR, 0, 2*math.Pi, 44, 18, false)

	// 4 SOLAS reflective tape bands (or wider navy canvas bands for vintage).
	bandHalfArc := 0.14
	if vintageBands {
		bandHalfArc = 0.22
	}
	bandR := minorR + 0.0028
	for i := 0; i < 4; i++ {
		mid := (float64(i) + 0.5) * (math.Pi / 2.0)
		mlfrAddTorusSegment(b.solas, center, axisU, axisV, axisN, majorR, bandR, mid-bandHalfArc, mid+bandHalfArc, 8, 16, true)
	}

	if !includeRope {
		return
	}

	// 4 rope beckets (tight collar straps around the ring cross section at cardinal points).
	becketHalfArc := 0.032
	becketR := minorR + 0.0052
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2.0)
		mlfrAddTorusSegment(b.rope, center, axisU, axisV, axisN, majorR, becketR, ang-becketHalfArc, ang+becketHalfArc, 4, 14, true)
	}

	// 4 draped catenary grab-line rope loops connecting adjacent beckets along the outer perimeter.
	ropeR := minorR * 0.145
	if vintageBands {
		ropeR = minorR * 0.175
	}
	attachR := majorR + minorR + ropeR*0.65
	for i := 0; i < 4; i++ {
		a0 := float64(i) * (math.Pi / 2.0)
		a1 := a0 + math.Pi/2.0
		sagBoost := 0.042 + rng.rangeFloat(-0.006, 0.008)
		zWobble := rng.rangeFloat(-0.006, 0.006)
		const steps = 14
		pts := make([][3]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			ang := a0 + (a1-a0)*t
			drape := math.Sin(math.Pi * t)
			rad := attachR + sagBoost*drape
			// Slight downward gravity sag in world -Y for realism.
			offN := (zWobble + 0.005*math.Sin(2*math.Pi*t)) * drape
			pt := mlfrAdd3(
				center,
				mlfrAdd3(
					mlfrScale3(axisU, math.Cos(ang)*rad),
					mlfrAdd3(
						mlfrScale3(axisV, math.Sin(ang)*rad),
						mlfrScale3(axisN, offN),
					),
				),
			)
			pt[1] -= 0.018 * drape
			pts[s] = pt
		}
		mlfrAddTube(b.rope, pts, ropeR, 8, false)
	}
}

// mlfrAddMountingHook builds a stainless/galvanized wall-mounting J-hook bracket behind the top of a ring.
func mlfrAddMountingHook(b *mlfrBuckets, anchor [3]float64, forwardZ float64) {
	// Vertical mounting backplate.
	mlfrAddBox(b.structure, [3]float64{anchor[0], anchor[1] + 0.02, anchor[2] - 0.012*forwardZ}, [3]float64{0.075, 0.18, 0.016})
	// Four corner bolt heads.
	for _, dx := range []float64{-0.024, 0.024} {
		for _, dy := range []float64{-0.06, 0.06} {
			mlfrAddCylinder(
				b.structure,
				[3]float64{anchor[0] + dx, anchor[1] + 0.02 + dy, anchor[2] - 0.004*forwardZ},
				[3]float64{anchor[0] + dx, anchor[1] + 0.02 + dy, anchor[2] + 0.008*forwardZ},
				0.006, 0.006, 8, true, true,
			)
		}
	}
	// Curved J-hook rod cradling the upper inner rim of the ring.
	pts := [][3]float64{
		{anchor[0], anchor[1] - 0.01, anchor[2]},
		{anchor[0], anchor[1] - 0.015, anchor[2] + 0.055*forwardZ},
		{anchor[0], anchor[1] - 0.005, anchor[2] + 0.105*forwardZ},
		{anchor[0], anchor[1] + 0.030, anchor[2] + 0.125*forwardZ},
		{anchor[0], anchor[1] + 0.075, anchor[2] + 0.122*forwardZ},
	}
	mlfrAddTube(b.structure, pts, 0.011, 10, false)
	mlfrAddSphere(b.structure, pts[len(pts)-1], 0.015, 0.015, 0.015, 10, 8)
}

// mlfrAddCoiledRope builds a coiled throw-line rope bundle hanging vertically or resting flat.
func mlfrAddCoiledRope(b *mlfrBuckets, rng *mlfrRNG, center [3]float64, coilR, ropeR float64, turns int, vertical bool) {
	totalSteps := turns * 20
	pts := make([][3]float64, totalSteps+1)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := t * float64(turns) * 2.0 * math.Pi
		layer := (t - 0.5) * float64(turns) * ropeR * 1.45
		rad := coilR + rng.rangeFloat(-0.002, 0.002)
		if vertical {
			// Hanging coil in XY plane, stacked along Z.
			pts[i] = [3]float64{
				center[0] + math.Cos(ang)*rad*0.78,
				center[1] + math.Sin(ang)*rad*1.18,
				center[2] + layer,
			}
		} else {
			// Flat coil in XZ plane, stacked along Y.
			pts[i] = [3]float64{
				center[0] + math.Cos(ang)*rad,
				center[1] + layer,
				center[2] + math.Sin(ang)*rad,
			}
		}
	}
	mlfrAddTube(b.rope, pts, ropeR, 7, false)
}

// mlfrAddGalvanizedPost builds a bolted galvanized steel pier mounting post standing from y=0 to postH.
func mlfrAddGalvanizedPost(b *mlfrBuckets, x, z, postH float64) {
	// Bolted steel base flange plate.
	mlfrAddBox(b.structure, [3]float64{x, 0.014, z}, [3]float64{0.26, 0.028, 0.26})
	for _, dx := range []float64{-0.095, 0.095} {
		for _, dz := range []float64{-0.095, 0.095} {
			mlfrAddCylinder(b.structure, [3]float64{x + dx, 0.028, z + dz}, [3]float64{x + dx, 0.050, z + dz}, 0.012, 0.012, 8, true, true)
		}
	}
	// Four triangular gusset ribs around base.
	mlfrAddBox(b.structure, [3]float64{x + 0.06, 0.065, z}, [3]float64{0.07, 0.08, 0.012})
	mlfrAddBox(b.structure, [3]float64{x - 0.06, 0.065, z}, [3]float64{0.07, 0.08, 0.012})
	mlfrAddBox(b.structure, [3]float64{x, 0.065, z + 0.06}, [3]float64{0.012, 0.08, 0.07})
	mlfrAddBox(b.structure, [3]float64{x, 0.065, z - 0.06}, [3]float64{0.012, 0.08, 0.07})

	// Main tubular steel post.
	mlfrAddCylinder(b.structure, [3]float64{x, 0.028, z}, [3]float64{x, postH, z}, 0.042, 0.042, 16, false, true)
	// Domed weather cap on top.
	mlfrAddSphere(b.structure, [3]float64{x, postH, z}, 0.045, 0.022, 0.045, 16, 8)
}

// ---------------------------------------------------------------------------
// Preset 1: ring
// ---------------------------------------------------------------------------

func mlfrBuildPresetRing(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	const (
		majorR = 0.30
		minorR = 0.062
	)
	ringY := 0.38
	ringZ := 0.065
	if cfg.post {
		ringY = 1.18
		ringZ = 0.115
		mlfrAddGalvanizedPost(b, 0, -0.02, 1.72)
		// Small red emergency plaque above the ring on the post.
		mlfrAddBox(b.sign, [3]float64{0, 1.58, 0.032}, [3]float64{0.22, 0.14, 0.014})
		mlfrAddBox(b.solas, [3]float64{0, 1.58, 0.041}, [3]float64{0.18, 0.032, 0.004})
	}

	center := [3]float64{0, ringY, ringZ}
	mlfrAddLifeRing(b, rng, center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, majorR, minorR, cfg.rope, false)

	// Wall/post mounting J-hook supporting the top inner rim.
	hookAnchor := [3]float64{0, ringY + majorR - minorR - 0.01, ringZ - 0.065}
	mlfrAddMountingHook(b, hookAnchor, 1.0)

	// Small emergency inspection tag on the hook plate.
	mlfrAddBox(b.sign, [3]float64{0, hookAnchor[1] + 0.085, hookAnchor[2] + 0.006}, [3]float64{0.055, 0.026, 0.006})
}

// ---------------------------------------------------------------------------
// Preset 2: cabinet
// ---------------------------------------------------------------------------

func mlfrBuildPresetCabinet(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	cabW := 0.86
	cabH := 0.90
	cabD := 0.28
	cabBaseY := 0.04
	if cfg.post {
		cabBaseY = 0.82
		mlfrAddGalvanizedPost(b, 0, -0.02, cabBaseY+0.08)
		// Horizontal steel mounting crossbar under cabinet.
		mlfrAddBox(b.structure, [3]float64{0, cabBaseY + 0.02, -0.02}, [3]float64{0.54, 0.045, 0.06})
	}

	cabCenterY := cabBaseY + cabH*0.5
	wallT := 0.032

	// Fiberglass cabinet body: back wall, left/right/top/bottom walls (open front recess so lifebuoy is visible).
	mlfrAddBox(b.structure, [3]float64{0, cabCenterY, -cabD*0.5 + wallT*0.5}, [3]float64{cabW, cabH, wallT})
	mlfrAddBox(b.structure, [3]float64{-cabW*0.5 + wallT*0.5, cabCenterY, 0}, [3]float64{wallT, cabH, cabD})
	mlfrAddBox(b.structure, [3]float64{cabW*0.5 - wallT*0.5, cabCenterY, 0}, [3]float64{wallT, cabH, cabD})
	mlfrAddBox(b.structure, [3]float64{0, cabBaseY + wallT*0.5, 0}, [3]float64{cabW, wallT, cabD})
	// Slightly sloped weatherproof roof cap overhanging front.
	mlfrAddBox(b.structure, [3]float64{0, cabBaseY + cabH - wallT*0.5, 0.015}, [3]float64{cabW + 0.04, wallT + 0.016, cabD + 0.05})

	// Hinged front door frame with large open viewing window so the lifebuoy inside is clearly visible.
	doorZ := cabD*0.5 + 0.012
	frameW := 0.075
	mlfrAddBox(b.structure, [3]float64{-cabW*0.5 + frameW*0.5, cabCenterY, doorZ}, [3]float64{frameW, cabH - 0.04, 0.024})
	mlfrAddBox(b.structure, [3]float64{cabW*0.5 - frameW*0.5, cabCenterY, doorZ}, [3]float64{frameW, cabH - 0.04, 0.024})
	mlfrAddBox(b.structure, [3]float64{0, cabBaseY + cabH - 0.075, doorZ}, [3]float64{cabW - 0.04, 0.11, 0.024})
	mlfrAddBox(b.structure, [3]float64{0, cabBaseY + 0.055, doorZ}, [3]float64{cabW - 0.04, 0.075, 0.024})

	// Left side stainless hinges (2) and right side T-handle latch + clasps.
	for _, hy := range []float64{cabBaseY + 0.20, cabBaseY + cabH - 0.20} {
		mlfrAddCylinder(b.sign, [3]float64{-cabW*0.5 - 0.008, hy - 0.035, doorZ}, [3]float64{-cabW*0.5 - 0.008, hy + 0.035, doorZ}, 0.011, 0.011, 10, true, true)
	}
	// Right-side rotary T-handle latch.
	latchX := cabW*0.5 - 0.038
	mlfrAddBox(b.sign, [3]float64{latchX, cabCenterY, doorZ + 0.018}, [3]float64{0.036, 0.11, 0.016})
	mlfrAddCylinder(b.sign, [3]float64{latchX, cabCenterY, doorZ + 0.020}, [3]float64{latchX, cabCenterY, doorZ + 0.050}, 0.010, 0.010, 10, true, true)
	mlfrAddBox(b.sign, [3]float64{latchX, cabCenterY, doorZ + 0.054}, [3]float64{0.022, 0.085, 0.014})

	// Red/white emergency header sign across the upper door rail.
	mlfrAddBox(b.sign, [3]float64{0, cabBaseY + cabH - 0.075, doorZ + 0.016}, [3]float64{cabW - 0.16, 0.072, 0.008})
	mlfrAddBox(b.solas, [3]float64{0, cabBaseY + cabH - 0.075, doorZ + 0.022}, [3]float64{cabW - 0.24, 0.024, 0.004})

	// Lifebuoy ring mounted cleanly inside the cabinet.
	ringCenter := [3]float64{0, cabCenterY - 0.02, -0.015}
	mlfrAddLifeRing(b, rng, ringCenter, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.27, 0.054, cfg.rope, false)
	mlfrAddMountingHook(b, [3]float64{0, ringCenter[1] + 0.20, -cabD*0.5 + wallT + 0.008}, 1.0)

	// Coiled throw-line rope resting inside the bottom corner of the cabinet.
	if cfg.rope {
		mlfrAddCoiledRope(b, rng, [3]float64{0.21, cabBaseY + wallT + 0.045, 0.02}, 0.085, 0.009, 4, false)
	}

	// Top-mounted marine warning strobe beacon.
	beaconBaseY := cabBaseY + cabH + 0.008
	mlfrAddCylinder(b.sign, [3]float64{0, beaconBaseY, 0.01}, [3]float64{0, beaconBaseY + 0.045, 0.01}, 0.052, 0.046, 16, true, true)
	mlfrAddCylinder(b.beacon, [3]float64{0, beaconBaseY + 0.045, 0.01}, [3]float64{0, beaconBaseY + 0.115, 0.01}, 0.042, 0.038, 16, false, false)
	mlfrAddSphere(b.beacon, [3]float64{0, beaconBaseY + 0.115, 0.01}, 0.038, 0.032, 0.038, 16, 10)
}

// ---------------------------------------------------------------------------
// Preset 3: post
// ---------------------------------------------------------------------------

func mlfrBuildPresetPost(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	pilingH := 1.85
	pilingR := 0.115

	if cfg.post {
		// Wooden boardwalk rescue piling with subtle natural taper and beveled top cap.
		mlfrAddCylinder(b.structure, [3]float64{0, 0, 0}, [3]float64{0, pilingH - 0.06, 0}, pilingR+0.010, pilingR-0.004, 14, true, false)
		mlfrAddCylinder(b.structure, [3]float64{0, pilingH - 0.06, 0}, [3]float64{0, pilingH, 0}, pilingR-0.004, pilingR-0.028, 14, false, true)

		// Weathered iron reinforcement collar bands near top and bottom.
		for _, bandY := range []float64{0.24, pilingH - 0.16} {
			mlfrAddCylinder(b.sign, [3]float64{0, bandY - 0.022, 0}, [3]float64{0, bandY + 0.022, 0}, pilingR+0.012, pilingR+0.012, 14, true, true)
		}

		// Timber deck base collar / boardwalk plank foot.
		mlfrAddBox(b.structure, [3]float64{0, 0.025, 0}, [3]float64{0.34, 0.05, 0.34})
	}

	// Horizontal timber cross-arm peg on the side for coiled throw rope.
	pegY := 1.24
	if !cfg.post {
		pegY = 0.72
	}
	if cfg.post {
		mlfrAddCylinder(b.structure, [3]float64{pilingR - 0.02, pegY, 0}, [3]float64{pilingR + 0.18, pegY + 0.02, 0}, 0.022, 0.018, 10, true, true)
	}

	// Hanging lifebuoy on the front face of the piling.
	ringY := 1.12
	ringZ := pilingR + 0.095
	if !cfg.post {
		ringY = 0.42
		ringZ = 0.08
	}
	mlfrAddLifeRing(b, rng, [3]float64{0, ringY, ringZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.30, 0.060, cfg.rope, false)
	mlfrAddMountingHook(b, [3]float64{0, ringY + 0.23, ringZ - 0.075}, 1.0)

	// Coiled throw-line rope hanging on the side peg.
	if cfg.rope {
		coilCenter := [3]float64{pilingR + 0.11, pegY - 0.14, 0.0}
		if !cfg.post {
			coilCenter = [3]float64{0.38, ringY - 0.06, ringZ}
		}
		mlfrAddCoiledRope(b, rng, coilCenter, 0.125, 0.010, 5, true)
	}

	// Red/white emergency rescue sign plaque mounted above the lifebuoy.
	signY := ringY + 0.48
	signZ := pilingR + 0.018
	if !cfg.post {
		signZ = 0.02
	}
	mlfrAddBox(b.sign, [3]float64{0, signY, signZ}, [3]float64{0.32, 0.20, 0.016})
	// White border & horizontal rescue bar on plaque.
	mlfrAddBox(b.solas, [3]float64{0, signY + 0.042, signZ + 0.010}, [3]float64{0.26, 0.036, 0.004})
	mlfrAddBox(b.solas, [3]float64{0, signY - 0.035, signZ + 0.010}, [3]float64{0.20, 0.022, 0.004})

	// Solar dock beacon cap light on top of the piling.
	if cfg.post {
		mlfrAddCylinder(b.sign, [3]float64{0, pilingH, 0}, [3]float64{0, pilingH + 0.038, 0}, 0.056, 0.050, 14, true, true)
		mlfrAddSphere(b.beacon, [3]float64{0, pilingH + 0.048, 0}, 0.044, 0.038, 0.044, 14, 10)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: vintage
// ---------------------------------------------------------------------------

func mlfrBuildPresetVintage(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	const (
		majorR = 0.31
		minorR = 0.066
	)
	ringY := 0.40
	ringZ := 0.07

	if cfg.post {
		ringY = 1.20
		ringZ = 0.11
		mlfrAddGalvanizedPost(b, 0, -0.02, 1.68)
	}

	// Classic 1920s white-and-navy-blue canvas-covered cork ocean-liner lifebuoy with hemp grab rope.
	mlfrAddLifeRing(b, rng, [3]float64{0, ringY, ringZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, majorR, minorR, cfg.rope, true)

	// Decorative marine brass bulkhead mounting hook and oval nameplate.
	hookAnchor := [3]float64{0, ringY + majorR - minorR - 0.012, ringZ - 0.07}
	mlfrAddMountingHook(b, hookAnchor, 1.0)
	mlfrAddBox(b.sign, [3]float64{0, ringY - majorR - minorR - 0.05, ringZ - 0.05}, [3]float64{0.26, 0.065, 0.014})
	mlfrAddBox(b.structure, [3]float64{0, ringY - majorR - minorR - 0.05, ringZ - 0.058}, [3]float64{0.28, 0.082, 0.008})
}

// ---------------------------------------------------------------------------
// Preset 5: pool
// ---------------------------------------------------------------------------

func mlfrBuildPresetPool(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	standH := 1.72
	ringY := 1.06
	ringZ := 0.095

	if cfg.post {
		// Weighted circular poolside rescue stand base.
		mlfrAddCylinder(b.structure, [3]float64{0, 0, 0}, [3]float64{0, 0.045, 0}, 0.27, 0.24, 24, true, true)
		mlfrAddCylinder(b.structure, [3]float64{0, 0.045, 0}, [3]float64{0, 0.085, 0}, 0.11, 0.06, 18, false, true)
		// Main powder-coated aluminum stanchion pole.
		mlfrAddCylinder(b.structure, [3]float64{0, 0.085, 0}, [3]float64{0, standH, 0}, 0.030, 0.030, 16, false, true)
		// Top finial cap.
		mlfrAddSphere(b.beacon, [3]float64{0, standH + 0.018, 0}, 0.036, 0.028, 0.036, 14, 10)
		// Side pole-holder clips (upper and lower).
		for _, cy := range []float64{0.55, 1.38} {
			mlfrAddBox(b.structure, [3]float64{0.095, cy, 0}, [3]float64{0.16, 0.028, 0.032})
			mlfrAddTorusSegment(b.structure, [3]float64{0.185, cy, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.026, 0.008, -0.6*math.Pi, 0.6*math.Pi, 10, 8, true)
		}
		// Poolside rescue instruction sign at top of stand.
		mlfrAddBox(b.solas, [3]float64{0, standH - 0.16, 0.038}, [3]float64{0.28, 0.18, 0.012})
		mlfrAddBox(b.beacon, [3]float64{0, standH - 0.11, 0.046}, [3]float64{0.24, 0.040, 0.004})
	} else {
		ringY = 0.42
		ringZ = 0.06
	}

	// White/blue poolside life ring mounted on the stand.
	mlfrAddLifeRing(b, rng, [3]float64{0, ringY, ringZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.28, 0.056, cfg.rope, false)
	mlfrAddMountingHook(b, [3]float64{0, ringY + 0.21, ringZ - 0.072}, 1.0)

	// Coiled poolside throw line on left cleat when rope is enabled.
	if cfg.rope {
		if cfg.post {
			mlfrAddCylinder(b.structure, [3]float64{-0.03, 0.68, 0}, [3]float64{-0.16, 0.70, 0}, 0.014, 0.012, 10, true, true)
			mlfrAddCoiledRope(b, rng, [3]float64{-0.11, 0.56, 0}, 0.10, 0.008, 4, true)
		}
	}

	// Long aluminum shepherd's hook rescue pole resting beside the stand.
	poleX := 0.185
	if !cfg.post {
		poleX = 0.44
	}
	poleH := 2.35
	// Rubber foot cap at bottom of rescue pole.
	mlfrAddCylinder(b.beacon, [3]float64{poleX, 0.0, 0}, [3]float64{poleX, 0.05, 0}, 0.022, 0.020, 12, true, true)
	// Long telescopic aluminum shaft.
	mlfrAddCylinder(b.sign, [3]float64{poleX, 0.05, 0}, [3]float64{poleX, poleH, 0}, 0.017, 0.015, 14, false, true)
	// Curved shepherd's hook rescue crook at the top of the pole.
	crookPts := make([][3]float64, 0, 18)
	crookPts = append(crookPts, [3]float64{poleX, poleH - 0.01, 0})
	crookPts = append(crookPts, [3]float64{poleX, poleH + 0.08, 0})
	const arcSteps = 14
	for i := 0; i <= arcSteps; i++ {
		t := float64(i) / float64(arcSteps)
		ang := math.Pi - t*1.35*math.Pi
		cx := poleX + 0.16 + math.Cos(ang)*0.16
		cy := poleH + 0.10 + math.Sin(ang)*0.19
		crookPts = append(crookPts, [3]float64{cx, cy, 0})
	}
	mlfrAddTube(b.sign, crookPts, 0.013, 10, false)
	mlfrAddSphere(b.beacon, crookPts[len(crookPts)-1], 0.022, 0.022, 0.022, 12, 8)
}

// ---------------------------------------------------------------------------
// Preset 6: shiprail
// ---------------------------------------------------------------------------

func mlfrBuildPresetShipRail(cfg mlfrResolvedConfig, rng *mlfrRNG, b *mlfrBuckets) {
	railSpan := 1.65
	railH := 1.12
	halfSpan := railSpan * 0.5

	// Deck coaming / steel toe-kick plate along the ship deck edge.
	mlfrAddBox(b.structure, [3]float64{0, 0.065, 0}, [3]float64{railSpan + 0.10, 0.13, 0.036})
	mlfrAddBox(b.structure, [3]float64{0, 0.012, 0}, [3]float64{railSpan + 0.14, 0.024, 0.14})

	// Three vertical white-painted steel stanchions with bolted deck flanges.
	stanchionXs := []float64{-halfSpan, 0.0, halfSpan}
	for _, sx := range stanchionXs {
		mlfrAddCylinder(b.structure, [3]float64{sx, 0.024, 0}, [3]float64{sx, 0.052, 0}, 0.056, 0.052, 14, true, true)
		mlfrAddCylinder(b.structure, [3]float64{sx, 0.024, 0}, [3]float64{sx, railH, 0}, 0.024, 0.022, 14, false, true)
		mlfrAddSphere(b.structure, [3]float64{sx, railH, 0}, 0.025, 0.018, 0.025, 12, 8)
	}

	// Horizontal ship deck rails (lower, mid, and teak/white top rail).
	for _, ry := range []float64{0.38, 0.74, railH} {
		rad := 0.018
		if ry == railH {
			rad = 0.026
		}
		mlfrAddCylinder(b.structure, [3]float64{-halfSpan - 0.04, ry, 0}, [3]float64{halfSpan + 0.04, ry, 0}, rad, rad, 14, true, true)
	}

	// Stainless-steel lifebuoy U-cradle mounted on the front face of the railing.
	ringX := -0.14
	ringY := 0.72
	ringZ := 0.125
	// Horizontal mounting clamps attaching cradle to mid and lower rails.
	for _, ry := range []float64{0.38, 0.74} {
		mlfrAddBox(b.sign, [3]float64{ringX - 0.24, ry, 0.035}, [3]float64{0.042, 0.052, 0.095})
		mlfrAddBox(b.sign, [3]float64{ringX + 0.24, ry, 0.035}, [3]float64{0.042, 0.052, 0.095})
	}
	// Curved stainless-steel U-cradle rails cradling the bottom half of the lifebuoy.
	for _, zOff := range []float64{-0.068, 0.068} {
		cradlePts := make([][3]float64, 0, 15)
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			ang := math.Pi + t*math.Pi
			cx := ringX + math.Cos(ang)*0.375
			cy := ringY + math.Sin(ang)*0.375
			cradlePts = append(cradlePts, [3]float64{cx, cy, ringZ + zOff})
		}
		mlfrAddTube(b.sign, cradlePts, 0.010, 8, false)
	}
	// Cross-tie bars connecting front and back of the U-cradle.
	for _, ang := range []float64{1.15 * math.Pi, 1.5 * math.Pi, 1.85 * math.Pi} {
		cx := ringX + math.Cos(ang)*0.375
		cy := ringY + math.Sin(ang)*0.375
		mlfrAddCylinder(b.sign, [3]float64{cx, cy, ringZ - 0.068}, [3]float64{cx, cy, ringZ + 0.068}, 0.009, 0.009, 8, true, true)
	}

	// International-orange marine lifebuoy seated in the stainless cradle.
	mlfrAddLifeRing(b, rng, [3]float64{ringX, ringY, ringZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.30, 0.060, cfg.rope, false)

	// Floating man-overboard strobe light mounted in its inverted stainless bracket beside the ring.
	strobeX := 0.44
	strobeZ := 0.105
	// Bracket clamp to mid rail.
	mlfrAddBox(b.sign, [3]float64{strobeX, 0.74, 0.045}, [3]float64{0.055, 0.065, 0.11})
	mlfrAddTorusSegment(b.sign, [3]float64{strobeX, 0.74, strobeZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.052, 0.008, 0, 2*math.Pi, 16, 8, false)
	// Strobe buoyant body cylinder (orange/body material) + dark weighted battery base + glowing strobe dome.
	mlfrAddCylinder(b.body, [3]float64{strobeX, 0.56, strobeZ}, [3]float64{strobeX, 0.86, strobeZ}, 0.044, 0.044, 16, true, true)
	mlfrAddCylinder(b.sign, [3]float64{strobeX, 0.50, strobeZ}, [3]float64{strobeX, 0.56, strobeZ}, 0.034, 0.044, 16, true, false)
	mlfrAddCylinder(b.beacon, [3]float64{strobeX, 0.86, strobeZ}, [3]float64{strobeX, 0.93, strobeZ}, 0.036, 0.034, 16, false, false)
	mlfrAddSphere(b.beacon, [3]float64{strobeX, 0.93, strobeZ}, 0.034, 0.030, 0.034, 16, 10)

	// Tether lanyard connecting the lifebuoy to the floating strobe light when rope is enabled.
	if cfg.rope {
		lanyardPts := [][3]float64{
			{ringX + 0.35, ringY, ringZ},
			{ringX + 0.42, ringY - 0.12, ringZ + 0.02},
			{strobeX - 0.08, 0.54, strobeZ + 0.03},
			{strobeX, 0.56, strobeZ + 0.042},
		}
		mlfrAddTube(b.rope, lanyardPts, 0.007, 8, false)
	}

	// Optional additional deck mounting post reinforcement when -post is explicitly requested on shiprail.
	if cfg.post {
		mlfrAddGalvanizedPost(b, halfSpan+0.12, -0.02, railH+0.18)
	}
}

// ---------------------------------------------------------------------------
// Scaling & Grounding
// ---------------------------------------------------------------------------

func mlfrScaleAndGround(b *mlfrBuckets, scale float64) {
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(scale)
			sub.positions[i].Y *= float32(scale)
			sub.positions[i].Z *= float32(scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return
	}
	shiftY := float32(-minY)
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shiftY
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural Mesh Primitives
// ---------------------------------------------------------------------------

type mlfrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlfrSubmesh) addVertex(pos, norm [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(s.positions))
	nx, ny, nz := mlfrNormalize3(norm[0], norm[1], norm[2])
	s.positions = append(s.positions, math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mlfrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mlfrSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mlfrAddBox(s *mlfrSubmesh, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]

	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []face{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{cx - hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz + hz}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{cx + hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz - hz}, {cx - hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz - hz}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{cx + hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz + hz}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz + hz}, {cx - hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz - hz}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{cx - hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz - hz}, {cx - hx, cy + hy, cz - hz}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz + hz}, {cx - hx, cy - hy, cz + hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVertex(f.v[i], f.n, uvs[i])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mlfrAddCylinder(s *mlfrSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mlfrSub3(p1, p0)
	length := mlfrLen3(axis)
	if length <= 1e-9 {
		return
	}
	dir := mlfrScale3(axis, 1.0/length)
	u, v := mlfrBasisFromNormal(dir)

	slope := (r0 - r1) / length

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlfrAdd3(mlfrScale3(u, ca), mlfrScale3(v, sa))
		norm := mlfrAdd3(radial, mlfrScale3(dir, slope))

		v0 := mlfrAdd3(p0, mlfrScale3(radial, r0))
		v1 := mlfrAdd3(p1, mlfrScale3(radial, r1))
		s.addVertex(v0, norm, [2]float64{tu, 0})
		s.addVertex(v1, norm, [2]float64{tu, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 3
		d := a + 2
		s.addQuad(a, d, c, b)
	}

	if cap0 && r0 > 1e-9 {
		n0 := mlfrScale3(dir, -1)
		cIdx := s.addVertex(p0, n0, [2]float64{0.5, 0.5})
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlfrAdd3(mlfrScale3(u, ca), mlfrScale3(v, sa))
			s.addVertex(mlfrAdd3(p0, mlfrScale3(radial, r0)), n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 1e-9 {
		n1 := dir
		cIdx := s.addVertex(p1, n1, [2]float64{0.5, 0.5})
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlfrAdd3(mlfrScale3(u, ca), mlfrScale3(v, sa))
			s.addVertex(mlfrAdd3(p1, mlfrScale3(radial, r1)), n1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func mlfrAddSphere(s *mlfrSubmesh, center [3]float64, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	base := uint32(len(s.positions))
	stride := uint32(uSegs + 1)
	for j := 0; j <= vSegs; j++ {
		tv := float64(j) / float64(vSegs)
		phi := tv * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			tu := float64(i) / float64(uSegs)
			theta := tu * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			dx, dy, dz := sp*ct, cp, sp*st
			pos := [3]float64{center[0] + rx*dx, center[1] + ry*dy, center[2] + rz*dz}
			nx, ny, nz := dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6)
			if sp < 1e-6 {
				nx, ny, nz = 0, cp, 0
			}
			s.addVertex(pos, [3]float64{nx, ny, nz}, [2]float64{tu, tv})
		}
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			if j > 0 {
				s.addTri(a, b, d)
			}
			if j < vSegs-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

func mlfrAddTorusSegment(
	s *mlfrSubmesh,
	center, axisU, axisV, axisN [3]float64,
	majorR, minorR float64,
	a0, a1 float64,
	uSegs, vSegs int,
	capEnds bool,
) {
	if uSegs < 2 {
		uSegs = 2
	}
	if vSegs < 4 {
		vSegs = 4
	}
	base := uint32(len(s.positions))
	stride := uint32(vSegs + 1)
	for i := 0; i <= uSegs; i++ {
		tu := float64(i) / float64(uSegs)
		ang := a0 + (a1-a0)*tu
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlfrAdd3(mlfrScale3(axisU, ca), mlfrScale3(axisV, sa))
		ringCenter := mlfrAdd3(center, mlfrScale3(radial, majorR))
		for j := 0; j <= vSegs; j++ {
			tv := float64(j) / float64(vSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			norm := mlfrAdd3(mlfrScale3(radial, cp), mlfrScale3(axisN, sp))
			pos := mlfrAdd3(ringCenter, mlfrScale3(norm, minorR))
			s.addVertex(pos, norm, [2]float64{tu, tv})
		}
	}
	for i := 0; i < uSegs; i++ {
		for j := 0; j < vSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.addQuad(a, b, c, d)
		}
	}

	if capEnds {
		// Cap start (a0) and end (a1) cross sections.
		for endIdx, ang := range []float64{a0, a1} {
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlfrAdd3(mlfrScale3(axisU, ca), mlfrScale3(axisV, sa))
			tangent := mlfrAdd3(mlfrScale3(axisU, -sa), mlfrScale3(axisV, ca))
			capN := tangent
			if endIdx == 0 {
				capN = mlfrScale3(tangent, -1)
			}
			ringCenter := mlfrAdd3(center, mlfrScale3(radial, majorR))
			cIdx := s.addVertex(ringCenter, capN, [2]float64{0.5, 0.5})
			rBase := uint32(len(s.positions))
			for j := 0; j <= vSegs; j++ {
				phi := float64(j) / float64(vSegs) * 2.0 * math.Pi
				cp, sp := math.Cos(phi), math.Sin(phi)
				off := mlfrAdd3(mlfrScale3(radial, cp*minorR), mlfrScale3(axisN, sp*minorR))
				s.addVertex(mlfrAdd3(ringCenter, off), capN, [2]float64{0.5 + 0.5*cp, 0.5 + 0.5*sp})
			}
			for j := 0; j < vSegs; j++ {
				if endIdx == 0 {
					s.addTri(cIdx, rBase+uint32(j+1), rBase+uint32(j))
				} else {
					s.addTri(cIdx, rBase+uint32(j), rBase+uint32(j+1))
				}
			}
		}
	}
}

func mlfrAddTube(s *mlfrSubmesh, pts [][3]float64, radius float64, radialSegs int, closed bool) {
	n := len(pts)
	if n < 2 || radius <= 1e-9 {
		return
	}
	if radialSegs < 4 {
		radialSegs = 4
	}

	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		if i == 0 {
			d = mlfrSub3(pts[1], pts[0])
		} else if i == n-1 {
			d = mlfrSub3(pts[n-1], pts[n-2])
		} else {
			d = mlfrSub3(pts[i+1], pts[i-1])
		}
		tx, ty, tz := mlfrNormalize3(d[0], d[1], d[2])
		tangents[i] = [3]float64{tx, ty, tz}
	}

	// Parallel-transport frame (Bishop frame) to avoid twist artifacts.
	normals := make([][3]float64, n)
	binormals := make([][3]float64, n)
	u0, v0 := mlfrBasisFromNormal(tangents[0])
	normals[0] = u0
	binormals[0] = v0

	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		nPrev := normals[i-1]
		dot := mlfrDot3(nPrev, tCur)
		proj := mlfrSub3(nPrev, mlfrScale3(tCur, dot))
		if mlfrLen3(proj) < 1e-6 {
			u, v := mlfrBasisFromNormal(tCur)
			normals[i] = u
			binormals[i] = v
		} else {
			nx, ny, nz := mlfrNormalize3(proj[0], proj[1], proj[2])
			normals[i] = [3]float64{nx, ny, nz}
			bVec := mlfrCross3(tCur, normals[i])
			bx, by, bz := mlfrNormalize3(bVec[0], bVec[1], bVec[2])
			binormals[i] = [3]float64{bx, by, bz}
		}
		_ = tPrev
	}

	base := uint32(len(s.positions))
	stride := uint32(radialSegs + 1)
	for i := 0; i < n; i++ {
		tu := float64(i) / float64(n-1)
		for j := 0; j <= radialSegs; j++ {
			tv := float64(j) / float64(radialSegs)
			ang := tv * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mlfrAdd3(mlfrScale3(normals[i], ca), mlfrScale3(binormals[i], sa))
			pos := mlfrAdd3(pts[i], mlfrScale3(dir, radius))
			s.addVertex(pos, dir, [2]float64{tu, tv})
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.addQuad(a, d, c, b)
		}
	}
	if !closed {
		// End caps for open tubes.
		for endIdx, pi := range []int{0, n - 1} {
			capN := tangents[pi]
			if endIdx == 0 {
				capN = mlfrScale3(capN, -1)
			}
			cIdx := s.addVertex(pts[pi], capN, [2]float64{0.5, 0.5})
			rBase := uint32(len(s.positions))
			for j := 0; j <= radialSegs; j++ {
				ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				dir := mlfrAdd3(mlfrScale3(normals[pi], ca), mlfrScale3(binormals[pi], sa))
				s.addVertex(mlfrAdd3(pts[pi], mlfrScale3(dir, radius)), capN, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
			}
			for j := 0; j < radialSegs; j++ {
				if endIdx == 0 {
					s.addTri(cIdx, rBase+uint32(j+1), rBase+uint32(j))
				} else {
					s.addTri(cIdx, rBase+uint32(j), rBase+uint32(j+1))
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, Color, RNG & Atomic File Helpers
// ---------------------------------------------------------------------------

func mlfrAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlfrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlfrScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlfrDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlfrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlfrLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlfrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mlfrBasisFromNormal(n [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mlfrCross3(ref, n)
	ux, uy, uz := mlfrNormalize3(u[0], u[1], u[2])
	u = [3]float64{ux, uy, uz}
	v := mlfrCross3(n, u)
	vx, vy, vz := mlfrNormalize3(v[0], v[1], v[2])
	return u, [3]float64{vx, vy, vz}
}

func mlfrSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mlfrSRGBToLinear(r), mlfrSRGBToLinear(g), mlfrSRGBToLinear(b)}
}

func mlfrSRGBToLinear(c float64) float64 {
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

func mlfrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlfrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlfrCleanZero(v[0]), mlfrCleanZero(v[1]), mlfrCleanZero(v[2])}
}

type mlfrRNG struct {
	state uint64
}

func mlfrNewRNG(seed int64) *mlfrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlfrRNG{state: s}
}

func (r *mlfrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlfrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mlfrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mlfrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlifering-*.tmp")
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
