package meshtu

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mtgnStyleSentry     = "sentry"
	mtgnStyleAutocannon = "autocannon"
	mtgnStylePlasma     = "plasma"

	mtgnDefaultStyle  = mtgnStyleSentry
	mtgnDefaultWidth  = 1.10
	mtgnDefaultDepth  = 1.35
	mtgnDefaultHeight = 1.45
	mtgnDefaultYaw    = 0.0
	mtgnDefaultPitch  = 5.0
	mtgnDefaultSeed   = int64(1)

	mtgnMinDim   = 0.25
	mtgnMaxDim   = 20.0
	mtgnMinYaw   = -180.0
	mtgnMaxYaw   = 180.0
	mtgnMinPitch = -25.0
	mtgnMaxPitch = 55.0
)

// mtgnCommand builds the tripod-gatling, autocannon and plasma types of kiln gen mesh turret, the models kiln gen mesh turretgun made before it was merged into turret.
var mtgnCommand = &clikit.Command{
	Name:   "meshturret",
	Define: mtgnDefine,
}

type mtgnOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	yaw    float64
	pitch  float64
	seed   int64
}

type mtgnResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"type"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Yaw       float64    `json:"yaw"`
	Pitch     float64    `json:"pitch"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mtgnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		yaw     float64
		pitch   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "type", mtgnDefaultStyle, "turret `type`: sentry, autocannon, or plasma")
	fs.Float64Var(&width, "width", mtgnDefaultWidth, "overall footprint `width` in meters (0.25..20)")
	fs.Float64Var(&depth, "depth", mtgnDefaultDepth, "overall footprint `depth` in meters (0.25..20)")
	fs.Float64Var(&height, "height", mtgnDefaultHeight, "overall turret `height` in meters (0.25..20)")
	fs.Float64Var(&yaw, "yaw", mtgnDefaultYaw, "turret head horizontal aim `angle` in degrees (-180..180)")
	fs.Float64Var(&pitch, "elev", mtgnDefaultPitch, "weapon elevation `angle` in degrees (-25..55)")
	fs.Int64Var(&seed, "seed", mtgnDefaultSeed, "deterministic PRNG `seed` for mechanical variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turret takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turret needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mtgnStyleSentry, mtgnStyleAutocannon, mtgnStylePlasma:
		default:
			return clikit.Usagef("-type must be sentry, autocannon, or plasma, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mtgnMinDim || width > mtgnMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mtgnMinDim, mtgnMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtgnMinDim || depth > mtgnMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mtgnMinDim, mtgnMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mtgnMinDim || height > mtgnMaxDim {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mtgnMinDim, mtgnMaxDim, height)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < mtgnMinYaw || yaw > mtgnMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mtgnMinYaw, mtgnMaxYaw, yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < mtgnMinPitch || pitch > mtgnMaxPitch {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mtgnMinPitch, mtgnMaxPitch, pitch)
		}

		opts := mtgnOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			yaw:    yaw,
			pitch:  pitch,
			seed:   seed,
		}

		rep, err := mtgnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtgnResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshturret"},
			Output:    rep.Output,
			Style:     rep.Style,
			Width:     rep.Width,
			Depth:     rep.Depth,
			Height:    rep.Height,
			Yaw:       rep.Yaw,
			Pitch:     rep.Pitch,
			Seed:      rep.Seed,
			Materials: rep.Materials,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, size=%.2fx%.2fx%.2fm, yaw=%.1f, pitch=%.1f, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Yaw, doc.Pitch,
				doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtgnWriteGLB(outPath string, opts mtgnOptions) (mtgnResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtgnResult{}, errors.New("gen mesh turret: output path is required")
	}

	built, rep, err := mtgnBuildScene(opts)
	if err != nil {
		return mtgnResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtgnResult{}, fmt.Errorf("gen mesh turret: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtgnResult{}, fmt.Errorf("gen mesh turret: mkdir: %w", err)
	}
	if err := mtgnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtgnResult{}, fmt.Errorf("gen mesh turret: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtgnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshturret-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

// ---------------------------------------------------------------------------
// Material set and style palettes
// ---------------------------------------------------------------------------

type mtgnMaterialSet struct {
	armor    *mtgnSubmesh
	gunmetal *mtgnSubmesh
	barrel   *mtgnSubmesh
	brass    *mtgnSubmesh
	rubber   *mtgnSubmesh
	emissive *mtgnSubmesh
}

func mtgnNewMaterialSet() *mtgnMaterialSet {
	return &mtgnMaterialSet{
		armor:    &mtgnSubmesh{},
		gunmetal: &mtgnSubmesh{},
		barrel:   &mtgnSubmesh{},
		brass:    &mtgnSubmesh{},
		rubber:   &mtgnSubmesh{},
		emissive: &mtgnSubmesh{},
	}
}

func (ms *mtgnMaterialSet) all() []*mtgnSubmesh {
	return []*mtgnSubmesh{ms.armor, ms.gunmetal, ms.barrel, ms.brass, ms.rubber, ms.emissive}
}

type mtgnPalette struct {
	armorColor    [3]float32
	armorRough    float32
	armorMetal    float32
	gunmetalColor [3]float32
	barrelColor   [3]float32
	brassColor    [3]float32
	rubberColor   [3]float32
	emissiveColor [3]float32
	emissiveGlow  [3]float32
}

func mtgnStylePalette(style string) mtgnPalette {
	switch style {
	case mtgnStyleAutocannon:
		return mtgnPalette{
			armorColor:    [3]float32{0.28, 0.31, 0.34}, // heavy bunker slate-grey armor
			armorRough:    0.58,
			armorMetal:    0.42,
			gunmetalColor: [3]float32{0.18, 0.20, 0.22},
			barrelColor:   [3]float32{0.11, 0.12, 0.14},
			brassColor:    [3]float32{0.76, 0.58, 0.24},
			rubberColor:   [3]float32{0.10, 0.10, 0.11},
			emissiveColor: [3]float32{0.96, 0.26, 0.08},
			emissiveGlow:  [3]float32{1.35, 0.32, 0.06},
		}
	case mtgnStylePlasma:
		return mtgnPalette{
			armorColor:    [3]float32{0.70, 0.74, 0.79}, // sleek sci-fi composite titanium-slate
			armorRough:    0.34,
			armorMetal:    0.62,
			gunmetalColor: [3]float32{0.16, 0.19, 0.24},
			barrelColor:   [3]float32{0.10, 0.13, 0.18},
			brassColor:    [3]float32{0.82, 0.52, 0.28}, // copper-brass induction coils
			rubberColor:   [3]float32{0.08, 0.10, 0.13},
			emissiveColor: [3]float32{0.08, 0.90, 1.00},
			emissiveGlow:  [3]float32{0.12, 1.45, 1.85},
		}
	default: // sentry
		return mtgnPalette{
			armorColor:    [3]float32{0.27, 0.31, 0.22}, // tactical olive drab armor
			armorRough:    0.62,
			armorMetal:    0.26,
			gunmetalColor: [3]float32{0.20, 0.22, 0.24},
			barrelColor:   [3]float32{0.12, 0.13, 0.15},
			brassColor:    [3]float32{0.80, 0.63, 0.26},
			rubberColor:   [3]float32{0.09, 0.095, 0.10},
			emissiveColor: [3]float32{0.98, 0.12, 0.10},
			emissiveGlow:  [3]float32{1.55, 0.14, 0.10},
		}
	}
}

func mtgnBuildScene(opts mtgnOptions) (*scenemodel.Built, mtgnResult, error) {
	ms := mtgnNewMaterialSet()
	rng := rand.New(rand.NewSource(opts.seed*7919 + 131))

	switch opts.style {
	case mtgnStyleSentry:
		mtgnBuildSentry(ms, opts, rng)
	case mtgnStyleAutocannon:
		mtgnBuildAutocannon(ms, opts, rng)
	case mtgnStylePlasma:
		mtgnBuildPlasma(ms, opts, rng)
	default:
		return nil, mtgnResult{}, fmt.Errorf("gen mesh turret: unsupported style %q", opts.style)
	}

	// Ground the entire turret cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mtgnStylePalette(opts.style)
	type mtgnMatEntry struct {
		sub *mtgnSubmesh
		mat scenemodel.Material
	}
	entries := []mtgnMatEntry{
		{
			sub: ms.armor,
			mat: scenemodel.Material{
				Name:      "turret_armor",
				BaseColor: math3d.Vec4{X: pal.armorColor[0], Y: pal.armorColor[1], Z: pal.armorColor[2], W: 1},
				Roughness: pal.armorRough,
				Metallic:  pal.armorMetal,
			},
		},
		{
			sub: ms.gunmetal,
			mat: scenemodel.Material{
				Name:      "turret_gunmetal",
				BaseColor: math3d.Vec4{X: pal.gunmetalColor[0], Y: pal.gunmetalColor[1], Z: pal.gunmetalColor[2], W: 1},
				Roughness: 0.46,
				Metallic:  0.74,
			},
		},
		{
			sub: ms.barrel,
			mat: scenemodel.Material{
				Name:      "turret_barrel_steel",
				BaseColor: math3d.Vec4{X: pal.barrelColor[0], Y: pal.barrelColor[1], Z: pal.barrelColor[2], W: 1},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "turret_brass_trim",
				BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1},
				Roughness: 0.30,
				Metallic:  0.86,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "turret_rubber_polymer",
				BaseColor: math3d.Vec4{X: pal.rubberColor[0], Y: pal.rubberColor[1], Z: pal.rubberColor[2], W: 1},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name:      "turret_emissive_optics",
				BaseColor: math3d.Vec4{X: pal.emissiveColor[0], Y: pal.emissiveColor[1], Z: pal.emissiveColor[2], W: 1},
				Roughness: 0.16,
				Metallic:  0.12,
				Emissive:  math3d.Vec3{X: pal.emissiveGlow[0], Y: pal.emissiveGlow[1], Z: pal.emissiveGlow[2]},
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
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("turretgun")
	if err := root.AddChild(node); err != nil {
		return nil, mtgnResult{}, fmt.Errorf("gen mesh turret: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"turretgun": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "turretgun",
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

	rep := mtgnResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Yaw:       opts.yaw,
		Pitch:     opts.pitch,
		Seed:      opts.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mtgnCleanVec3(bMin),
		BoundsMax: mtgnCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Deployable Tripod Tactical Sentry Gun
// ---------------------------------------------------------------------------

func mtgnBuildSentry(ms *mtgnMaterialSet, opts mtgnOptions, rng *rand.Rand) {
	w := opts.width
	d := opts.depth
	h := opts.height
	s := math.Cbrt((w / mtgnDefaultWidth) * (d / mtgnDefaultDepth) * (h / mtgnDefaultHeight))

	yawRad := opts.yaw * math.Pi / 180.0
	pitchRad := opts.pitch * math.Pi / 180.0
	barrelPhase := rng.Float64() * (math.Pi / 3.0)

	hubY := h * 0.48
	trunnionY := h * 0.67
	footRadiusX := w * 0.46
	footRadiusZ := d * 0.38

	// 1. Tripod central hub collar & lower stabilizer column.
	mtgnAddCylinder(ms.gunmetal, mtgnVec3{0, hubY - 0.10*s, 0}, mtgnVec3{0, hubY + 0.08*s, 0}, 0.115*s, 0.105*s, 12)
	mtgnAddCylinder(ms.armor, mtgnVec3{0, hubY + 0.06*s, 0}, mtgnVec3{0, hubY + 0.11*s, 0}, 0.125*s, 0.12*s, 12)
	mtgnAddCylinder(ms.barrel, mtgnVec3{0, hubY - 0.26*s, 0}, mtgnVec3{0, hubY - 0.09*s, 0}, 0.042*s, 0.052*s, 10)
	mtgnAddCylinder(ms.brass, mtgnVec3{0, hubY - 0.28*s, 0}, mtgnVec3{0, hubY - 0.24*s, 0}, 0.055*s, 0.055*s, 10)

	// 3 spiked folding tripod legs spaced 120 degrees apart (rear leg at -Z, front-left/right splayed).
	legAngles := []float64{math.Pi / 6.0, 5.0 * math.Pi / 6.0, -math.Pi / 2.0}
	for _, ang := range legAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mtgnVec3{ca, 0, sa}

		hip := mtgnVec3{ca * 0.10 * s, hubY, sa * 0.10 * s}
		knee := mtgnVec3{ca * footRadiusX * 0.56, hubY * 0.62, sa * footRadiusZ * 0.56}
		ankle := mtgnVec3{ca * footRadiusX * 0.94, 0.055 * s, sa * footRadiusZ * 0.94}
		spikeTip := mtgnVec3{ca * footRadiusX * 1.02, 0.0, sa * footRadiusZ * 1.02}

		// Upper folding strut & armor sheath.
		mtgnAddCylinder(ms.gunmetal, hip, knee, 0.032*s, 0.028*s, 10)
		mtgnAddBoxAlong(ms.armor, mtgnLerp3(hip, knee, 0.15), mtgnLerp3(hip, knee, 0.85), 0.056*s, 0.044*s)

		// Knee folding hinge clevis & brass lock pin.
		mtgnAddBox(ms.gunmetal, knee, 0.068*s, 0.068*s, 0.068*s)
		perp := mtgnVec3{-sa, 0, ca}
		mtgnAddCylinder(ms.brass, knee.add(perp.mul(-0.044*s)), knee.add(perp.mul(0.044*s)), 0.015*s, 0.015*s, 8)

		// Lower telescopic leg tube.
		mtgnAddCylinder(ms.barrel, knee, ankle, 0.025*s, 0.018*s, 10)

		// Diagonal hydraulic stabilizer strut from lower hub to knee.
		stabAnchor := mtgnVec3{ca * 0.045 * s, hubY - 0.24*s, sa * 0.045 * s}
		stabMid := mtgnLerp3(stabAnchor, knee, 0.55)
		mtgnAddCylinder(ms.gunmetal, stabAnchor, stabMid, 0.018*s, 0.018*s, 8)
		mtgnAddCylinder(ms.brass, stabMid, knee, 0.011*s, 0.011*s, 8)

		// Ground anchor footpad & forward ground spike.
		footPadCenter := mtgnVec3{ankle.x, 0.022 * s, ankle.z}
		mtgnAddOrientedBox(ms.rubber, footPadCenter, mtgnVec3{0.11 * s, 0.044 * s, 0.14 * s}, 0, math.Atan2(dir.x, dir.z), 0)
		mtgnAddCylinder(ms.gunmetal, ankle, spikeTip, 0.024*s, 0.004*s, 8)
		// Rear heel spur on footpad.
		heelTip := ankle.add(dir.mul(-0.07 * s))
		heelTip.y = 0.0
		mtgnAddCylinder(ms.gunmetal, ankle, heelTip, 0.016*s, 0.004*s, 6)
	}

	// Helpers for yawed turret neck and yawed+pitched weapon cradle.
	trunnionPivot := mtgnVec3{0, trunnionY, 0}
	yawXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(p, yawRad)
	}
	gunXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(mtgnRotatePitchAround(p, trunnionPivot, pitchRad), yawRad)
	}

	// 2. Rotary servo neck & U-yoke trunnion brackets (yawed only).
	mtgnAddCylinderX(ms.gunmetal, mtgnVec3{0, hubY + 0.11*s, 0}, mtgnVec3{0, trunnionY - 0.06*s, 0}, 0.095*s, 0.088*s, 14, yawXform)
	mtgnAddCylinderX(ms.brass, mtgnVec3{0, hubY + 0.12*s, 0}, mtgnVec3{0, hubY + 0.145*s, 0}, 0.105*s, 0.105*s, 16, yawXform)
	// Twin azimuth servo canisters on sides of neck.
	for _, sx := range []float64{-1, 1} {
		mtgnAddCylinderX(ms.armor,
			mtgnVec3{sx * 0.105 * s, hubY + 0.15*s, -0.02 * s},
			mtgnVec3{sx * 0.105 * s, trunnionY - 0.09*s, -0.02 * s},
			0.036*s, 0.036*s, 10, yawXform)
	}
	// U-yoke base & twin vertical trunnion arms.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{0, trunnionY - 0.07*s, 0}, 0.28*s, 0.045*s, 0.16*s, yawXform)
	for _, sx := range []float64{-1, 1} {
		mtgnAddBoxX(ms.armor, mtgnVec3{sx * 0.125 * s, trunnionY - 0.005*s, 0}, 0.038*s, 0.14*s, 0.13*s, yawXform)
		mtgnAddCylinderX(ms.brass,
			mtgnVec3{sx * 0.10 * s, trunnionY, 0},
			mtgnVec3{sx * 0.155 * s, trunnionY, 0},
			0.028*s, 0.028*s, 10, yawXform)
	}

	// 3. Armored receiver housing (yawed + pitched).
	recvY := trunnionY + 0.055*s
	mtgnAddBoxX(ms.armor, mtgnVec3{0, recvY, -0.03 * s}, 0.21*s, 0.18*s, 0.44*s, gunXform)
	// Upper chamfered receiver cover & Picatinny rail.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{0, recvY + 0.105*s, -0.02 * s}, 0.15*s, 0.04*s, 0.40*s, gunXform)
	for i := 0; i < 9; i++ {
		rz := (-0.17 + float64(i)*0.042) * s
		mtgnAddBoxX(ms.barrel, mtgnVec3{0, recvY + 0.132*s, rz}, 0.045*s, 0.016*s, 0.022*s, gunXform)
	}
	// Armored cheek plates on receiver sides.
	for _, sx := range []float64{-1, 1} {
		mtgnAddBoxX(ms.armor, mtgnVec3{sx * 0.118 * s, recvY + 0.01*s, -0.04 * s}, 0.028*s, 0.13*s, 0.34*s, gunXform)
	}
	// Rear battery pack & cooling louvers.
	mtgnAddBoxX(ms.rubber, mtgnVec3{0, recvY - 0.01*s, -0.29 * s}, 0.16*s, 0.15*s, 0.11*s, gunXform)
	for i := 0; i < 4; i++ {
		ly := recvY - 0.045*s + float64(i)*0.03*s
		mtgnAddBoxX(ms.gunmetal, mtgnVec3{0, ly, -0.35 * s}, 0.12*s, 0.012*s, 0.02*s, gunXform)
	}
	// Rear status LED strip.
	mtgnAddBoxX(ms.emissive, mtgnVec3{0, recvY + 0.055*s, -0.348 * s}, 0.09*s, 0.014*s, 0.012*s, gunXform)

	// 4. Rotary 6-barrel gatling/autocannon cluster.
	barrelY := recvY + 0.01*s
	breechZ := 0.19 * s
	muzzleZ := breechZ + math.Max(0.46*s, d*0.42)
	// Rotary drive motor collar at breech.
	mtgnAddCylinderX(ms.gunmetal, mtgnVec3{0, barrelY, breechZ - 0.03*s}, mtgnVec3{0, barrelY, breechZ + 0.08*s}, 0.082*s, 0.074*s, 14, gunXform)
	// Central drive spindle.
	mtgnAddCylinderX(ms.gunmetal, mtgnVec3{0, barrelY, breechZ}, mtgnVec3{0, barrelY, muzzleZ - 0.04*s}, 0.018*s, 0.016*s, 8, gunXform)
	// 6 rotating barrels.
	clusterR := 0.048 * s
	for i := 0; i < 6; i++ {
		ang := barrelPhase + float64(i)*math.Pi/3.0
		bx := math.Cos(ang) * clusterR
		by := barrelY + math.Sin(ang)*clusterR
		mtgnAddCylinderX(ms.barrel, mtgnVec3{bx, by, breechZ}, mtgnVec3{bx, by, muzzleZ}, 0.0145*s, 0.0135*s, 10, gunXform)
		// Muzzle lip ring.
		mtgnAddCylinderX(ms.gunmetal, mtgnVec3{bx, by, muzzleZ - 0.022*s}, mtgnVec3{bx, by, muzzleZ + 0.008*s}, 0.018*s, 0.016*s, 10, gunXform)
	}
	// 3 perforated barrel-clamp rings.
	for _, frac := range []float64{0.24, 0.58, 0.90} {
		cz := breechZ + (muzzleZ-breechZ)*frac
		mtgnAddCylinderX(ms.gunmetal, mtgnVec3{0, barrelY, cz - 0.018*s}, mtgnVec3{0, barrelY, cz + 0.018*s}, 0.070*s, 0.070*s, 14, gunXform)
		mtgnAddCylinderX(ms.brass, mtgnVec3{0, barrelY, cz - 0.005*s}, mtgnVec3{0, barrelY, cz + 0.005*s}, 0.073*s, 0.073*s, 14, gunXform)
	}

	// 5. Left-mounted drum ammo box & brass belt feed chute.
	drumCenter := mtgnVec3{-0.21 * s, recvY - 0.05*s, 0.01 * s}
	mtgnAddCylinderX(ms.rubber,
		drumCenter.add(mtgnVec3{0, 0, -0.095 * s}),
		drumCenter.add(mtgnVec3{0, 0, 0.095 * s}),
		0.105*s, 0.105*s, 16, gunXform)
	mtgnAddCylinderX(ms.armor,
		drumCenter.add(mtgnVec3{0, 0, -0.105 * s}),
		drumCenter.add(mtgnVec3{0, 0, -0.085 * s}),
		0.082*s, 0.082*s, 14, gunXform)
	mtgnAddCylinderX(ms.armor,
		drumCenter.add(mtgnVec3{0, 0, 0.085 * s}),
		drumCenter.add(mtgnVec3{0, 0, 0.105 * s}),
		0.082*s, 0.082*s, 14, gunXform)
	// Ammo feed bridge + visible brass cartridge links.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{-0.145 * s, recvY - 0.02*s, 0.02 * s}, 0.085*s, 0.055*s, 0.11*s, gunXform)
	for i := 0; i < 5; i++ {
		cz := (-0.02 + float64(i)*0.02) * s
		mtgnAddCylinderX(ms.brass,
			mtgnVec3{-0.185 * s, recvY + 0.012*s, cz},
			mtgnVec3{-0.108 * s, recvY + 0.012*s, cz},
			0.0075*s, 0.0075*s, 6, gunXform)
	}
	// Right-side brass shell ejection chute.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{0.145 * s, recvY - 0.03*s, 0.03 * s}, 0.055*s, 0.05*s, 0.095*s, gunXform)
	mtgnAddBoxX(ms.brass, mtgnVec3{0.165 * s, recvY - 0.045*s, 0.03 * s}, 0.025*s, 0.038*s, 0.075*s, gunXform)

	// 6. Red laser targeting optics pod (top-right).
	optCenter := mtgnVec3{0.085 * s, recvY + 0.165*s, 0.06 * s}
	mtgnAddBoxX(ms.armor, optCenter, 0.095*s, 0.082*s, 0.17*s, gunXform)
	// Recessed optics hood & primary glowing red sensor lens.
	mtgnAddCylinderX(ms.gunmetal,
		optCenter.add(mtgnVec3{0, 0.005 * s, 0.07 * s}),
		optCenter.add(mtgnVec3{0, 0.005 * s, 0.115 * s}),
		0.034*s, 0.030*s, 12, gunXform)
	mtgnAddCylinderX(ms.emissive,
		optCenter.add(mtgnVec3{0, 0.005 * s, 0.095 * s}),
		optCenter.add(mtgnVec3{0, 0.005 * s, 0.118 * s}),
		0.023*s, 0.023*s, 12, gunXform)
	// Secondary laser rangefinder tube.
	mtgnAddCylinderX(ms.barrel,
		optCenter.add(mtgnVec3{-0.052 * s, -0.01 * s, 0.02 * s}),
		optCenter.add(mtgnVec3{-0.052 * s, -0.01 * s, 0.125 * s}),
		0.014*s, 0.014*s, 10, gunXform)
	mtgnAddCylinderX(ms.emissive,
		optCenter.add(mtgnVec3{-0.052 * s, -0.01 * s, 0.120 * s}),
		optCenter.add(mtgnVec3{-0.052 * s, -0.01 * s, 0.132 * s}),
		0.009*s, 0.009*s, 8, gunXform)
}

// ---------------------------------------------------------------------------
// Style 2: Heavy Bunker-Mounted Twin Autocannon Emplacement
// ---------------------------------------------------------------------------

func mtgnBuildAutocannon(ms *mtgnMaterialSet, opts mtgnOptions, rng *rand.Rand) {
	w := opts.width
	d := opts.depth
	h := opts.height
	s := math.Cbrt((w / mtgnDefaultWidth) * (d / mtgnDefaultDepth) * (h / mtgnDefaultHeight))

	yawRad := opts.yaw * math.Pi / 180.0
	pitchRad := opts.pitch * math.Pi / 180.0
	radarAzOffset := (rng.Float64() - 0.5) * 0.45

	ringR := math.Min(w, d) * 0.46
	ringH := h * 0.24
	trunnionY := h * 0.56

	// 1. Heavy circular armored bunker bearing ring & anchor bolts.
	mtgnAddCylinder(ms.gunmetal, mtgnVec3{0, 0, 0}, mtgnVec3{0, ringH * 0.45, 0}, ringR*1.06, ringR*0.98, 16)
	mtgnAddCylinder(ms.armor, mtgnVec3{0, ringH * 0.45, 0}, mtgnVec3{0, ringH, 0}, ringR*0.92, ringR*0.84, 16)
	// Exposed geared azimuth bearing collar.
	mtgnAddCylinder(ms.barrel, mtgnVec3{0, ringH, 0}, mtgnVec3{0, ringH + 0.065*s, 0}, ringR*0.76, ringR*0.76, 20)
	// 8 heavy base anchor bolts + armored glacis lugs around the perimeter.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		bx := math.Cos(ang) * ringR * 0.96
		bz := math.Sin(ang) * ringR * 0.96
		mtgnAddCylinder(ms.brass, mtgnVec3{bx, ringH * 0.40, bz}, mtgnVec3{bx, ringH*0.40 + 0.045*s, bz}, 0.026*s, 0.022*s, 6)
		lx := math.Cos(ang+math.Pi/8.0) * ringR * 0.88
		lz := math.Sin(ang+math.Pi/8.0) * ringR * 0.88
		mtgnAddOrientedBox(ms.armor, mtgnVec3{lx, ringH * 0.55, lz}, mtgnVec3{0.10 * s, ringH * 0.65, 0.14 * s}, 0, math.Atan2(lx, lz), 0)
	}

	// Helpers for yawed cupola and yawed+pitched twin autocannons.
	trunnionPivot := mtgnVec3{0, trunnionY, 0.10 * s}
	yawXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(p, yawRad)
	}
	gunXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(mtgnRotatePitchAround(p, trunnionPivot, pitchRad), yawRad)
	}

	// 2. Heavy armored turret cupola & rear bustle counterweight.
	cupolaBot := ringH + 0.06*s
	cupolaH := h * 0.36
	cupolaMidY := cupolaBot + cupolaH*0.5
	mtgnAddBoxX(ms.armor, mtgnVec3{0, cupolaMidY, -0.06 * s}, 0.56*s, cupolaH, 0.58*s, yawXform)
	// Sloped armored top deck & side reactive armor skirts.
	mtgnAddBoxX(ms.armor, mtgnVec3{0, cupolaBot + cupolaH + 0.03*s, -0.08 * s}, 0.46*s, 0.06*s, 0.48*s, yawXform)
	for _, sx := range []float64{-1, 1} {
		// Side armored ammo hoppers.
		mtgnAddBoxX(ms.armor, mtgnVec3{sx * 0.34 * s, cupolaMidY - 0.01*s, -0.04 * s}, 0.12*s, cupolaH*0.76, 0.42*s, yawXform)
		mtgnAddBoxX(ms.gunmetal, mtgnVec3{sx * 0.35 * s, cupolaMidY + 0.05*s, -0.04 * s}, 0.125*s, 0.035*s, 0.36*s, yawXform)
		// Angled brass shell-ejection chutes on sides.
		mtgnAddBoxX(ms.gunmetal, mtgnVec3{sx * 0.37 * s, cupolaMidY - 0.10*s, 0.10 * s}, 0.09*s, 0.075*s, 0.12*s, yawXform)
		mtgnAddBoxX(ms.brass, mtgnVec3{sx * 0.415 * s, cupolaMidY - 0.13*s, 0.10 * s}, 0.04*s, 0.065*s, 0.095*s, yawXform)
	}
	// Rear bustle ammo/generator box + twin exhaust stacks.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{0, cupolaMidY + 0.02*s, -0.42 * s}, 0.42*s, cupolaH*0.78, 0.18*s, yawXform)
	for _, sx := range []float64{-0.13, 0.13} {
		mtgnAddCylinderX(ms.barrel,
			mtgnVec3{sx * s, cupolaBot + cupolaH*0.55, -0.48 * s},
			mtgnVec3{sx * s, cupolaBot + cupolaH + 0.14*s, -0.51 * s},
			0.034*s, 0.028*s, 10, yawXform)
	}
	// Front armored gun mantlet shield (moves with pitch).
	mtgnAddBoxX(ms.armor, mtgnVec3{0, trunnionY, 0.25 * s}, 0.46*s, 0.24*s, 0.11*s, gunXform)

	// 3. Twin recoil cradles, dual heavy barrels & baffled muzzle brakes.
	barrelLen := math.Max(0.72*s, d*0.56)
	breechZ := 0.28 * s
	muzzleZ := breechZ + barrelLen
	for _, sx := range []float64{-0.145, 0.145} {
		bx := sx * s
		// Armored barrel root sleeve.
		mtgnAddCylinderX(ms.gunmetal, mtgnVec3{bx, trunnionY, breechZ - 0.04*s}, mtgnVec3{bx, trunnionY, breechZ + 0.16*s}, 0.062*s, 0.052*s, 12, gunXform)
		// Perforated cooling jacket.
		mtgnAddCylinderX(ms.armor, mtgnVec3{bx, trunnionY, breechZ + 0.16*s}, mtgnVec3{bx, trunnionY, breechZ + barrelLen*0.52}, 0.046*s, 0.042*s, 12, gunXform)
		// Heavy tapered autocannon barrel.
		mtgnAddCylinderX(ms.barrel, mtgnVec3{bx, trunnionY, breechZ + barrelLen*0.50}, mtgnVec3{bx, trunnionY, muzzleZ}, 0.032*s, 0.026*s, 12, gunXform)
		// Upper & lower hydraulic recoil cylinders + brass piston rods.
		for _, ry := range []float64{-0.068, 0.068} {
			mtgnAddCylinderX(ms.gunmetal, mtgnVec3{bx, trunnionY + ry*s, breechZ}, mtgnVec3{bx, trunnionY + ry*s, breechZ + 0.26*s}, 0.022*s, 0.022*s, 10, gunXform)
			mtgnAddCylinderX(ms.brass, mtgnVec3{bx, trunnionY + ry*s, breechZ + 0.26*s}, mtgnVec3{bx, trunnionY + ry*s, breechZ + 0.38*s}, 0.013*s, 0.013*s, 8, gunXform)
		}
		// Slotted baffled muzzle brake.
		mtgnAddBoxX(ms.barrel, mtgnVec3{bx, trunnionY, muzzleZ + 0.045*s}, 0.072*s, 0.062*s, 0.11*s, gunXform)
		for k := 0; k < 3; k++ {
			bz := muzzleZ + (0.012+float64(k)*0.032)*s
			mtgnAddBoxX(ms.gunmetal, mtgnVec3{bx, trunnionY, bz}, 0.078*s, 0.068*s, 0.012*s, gunXform)
		}
	}
	// Cross-brace tie bar between twin barrels.
	mtgnAddBoxX(ms.gunmetal, mtgnVec3{0, trunnionY, breechZ + barrelLen*0.46}, 0.34*s, 0.038*s, 0.045*s, gunXform)

	// 4. Top-rear radar dish pedestal + fire-control optical hood.
	roofY := cupolaBot + cupolaH + 0.06*s
	radarBase := mtgnVec3{-0.11 * s, roofY, -0.22 * s}
	mtgnAddCylinderX(ms.gunmetal, radarBase, radarBase.add(mtgnVec3{0, 0.13 * s, 0}), 0.055*s, 0.042*s, 10, yawXform)
	radarPivot := radarBase.add(mtgnVec3{0, 0.22 * s, 0})
	radarXform := func(p mtgnVec3) mtgnVec3 {
		local := p.sub(radarPivot)
		local = mtgnRotateY(local, radarAzOffset)
		return yawXform(local.add(radarPivot))
	}
	mtgnAddDishX(ms.armor, radarPivot, 0.22*s, 0.075*s, 14, radarXform)
	mtgnAddCylinderX(ms.brass, radarPivot, radarPivot.add(mtgnVec3{0, 0, 0.13 * s}), 0.012*s, 0.008*s, 8, radarXform)
	mtgnAddSphereX(ms.emissive, radarPivot.add(mtgnVec3{0, 0, 0.14 * s}), 0.022*s, 8, 6, radarXform)

	// Front-right armored optical fire-control hood.
	hoodCenter := mtgnVec3{0.13 * s, roofY + 0.055*s, 0.08 * s}
	mtgnAddBoxX(ms.armor, hoodCenter, 0.14*s, 0.11*s, 0.17*s, yawXform)
	mtgnAddBoxX(ms.rubber, hoodCenter.add(mtgnVec3{0, 0, 0.082 * s}), 0.105*s, 0.068*s, 0.025*s, yawXform)
	mtgnAddBoxX(ms.emissive, hoodCenter.add(mtgnVec3{0, 0, 0.095 * s}), 0.085*s, 0.042*s, 0.012*s, yawXform)
}

// ---------------------------------------------------------------------------
// Style 3: Sleek Sci-Fi Plasma / Railgun Defense Turret
// ---------------------------------------------------------------------------

func mtgnBuildPlasma(ms *mtgnMaterialSet, opts mtgnOptions, rng *rand.Rand) {
	w := opts.width
	d := opts.depth
	h := opts.height
	s := math.Cbrt((w / mtgnDefaultWidth) * (d / mtgnDefaultDepth) * (h / mtgnDefaultHeight))

	yawRad := opts.yaw * math.Pi / 180.0
	pitchRad := opts.pitch * math.Pi / 180.0
	boltPhase := rng.Float64() * (math.Pi / 4.0)

	pedR := math.Min(w, d) * 0.44
	pedH := h * 0.34
	trunnionY := h * 0.60

	// 1. Stepped octagonal armored pedestal with 4 diagonal buttress fins.
	mtgnAddCylinder(ms.gunmetal, mtgnVec3{0, 0, 0}, mtgnVec3{0, pedH * 0.30, 0}, pedR*1.04, pedR*0.95, 8)
	mtgnAddCylinder(ms.armor, mtgnVec3{0, pedH * 0.30, 0}, mtgnVec3{0, pedH * 0.85, 0}, pedR*0.86, pedR*0.66, 8)
	mtgnAddCylinder(ms.gunmetal, mtgnVec3{0, pedH * 0.85, 0}, mtgnVec3{0, pedH, 0}, pedR*0.60, pedR*0.56, 12)
	// Glowing energy ring under the gimbal neck.
	mtgnAddCylinder(ms.emissive, mtgnVec3{0, pedH - 0.035*s, 0}, mtgnVec3{0, pedH - 0.01*s, 0}, pedR*0.61, pedR*0.61, 16)

	for i := 0; i < 4; i++ {
		ang := boltPhase + float64(i)*(math.Pi/2.0) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mtgnVec3{ca * pedR * 0.96, pedH * 0.16, sa * pedR * 0.96}
		p1 := mtgnVec3{ca * pedR * 0.56, pedH * 0.84, sa * pedR * 0.56}
		mtgnAddBoxAlong(ms.armor, p0, p1, 0.09*s, 0.075*s)
		// Glowing cyan power conduit along each buttress.
		c0 := mtgnVec3{ca * pedR * 0.99, pedH * 0.22, sa * pedR * 0.99}
		c1 := mtgnVec3{ca * pedR * 0.62, pedH * 0.80, sa * pedR * 0.62}
		mtgnAddBoxAlong(ms.emissive, c0, c1, 0.022*s, 0.022*s)
	}

	// Helpers for yawed gimbal collar and yawed+pitched plasma emitter head.
	trunnionPivot := mtgnVec3{0, trunnionY, 0.0}
	yawXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(p, yawRad)
	}
	gunXform := func(p mtgnVec3) mtgnVec3 {
		return mtgnRotateY(mtgnRotatePitchAround(p, trunnionPivot, pitchRad), yawRad)
	}

	// 2. Gimbal collar & swept yoke arms (yawed).
	mtgnAddCylinderX(ms.gunmetal, mtgnVec3{0, pedH, 0}, mtgnVec3{0, trunnionY - 0.09*s, 0}, 0.20*s, 0.17*s, 12, yawXform)
	for _, sx := range []float64{-1, 1} {
		mtgnAddBoxX(ms.armor, mtgnVec3{sx * 0.19 * s, trunnionY - 0.04*s, -0.02 * s}, 0.065*s, 0.18*s, 0.20*s, yawXform)
		mtgnAddCylinderX(ms.brass,
			mtgnVec3{sx * 0.15 * s, trunnionY, -0.02 * s},
			mtgnVec3{sx * 0.235 * s, trunnionY, -0.02 * s},
			0.042*s, 0.042*s, 12, yawXform)
	}

	// 3. Sleek armored carapace & side heat-sink cooling fin shrouds (yawed + pitched).
	headY := trunnionY + 0.04*s
	mtgnAddBoxX(ms.armor, mtgnVec3{0, headY, -0.10 * s}, 0.34*s, 0.24*s, 0.52*s, gunXform)
	// Dorsal swept stabilizer crest.
	mtgnAddBoxX(ms.armor, mtgnVec3{0, headY + 0.155*s, -0.14 * s}, 0.12*s, 0.08*s, 0.36*s, gunXform)
	// Side radiator cooling fin arrays (6 fins per side).
	for _, sx := range []float64{-1, 1} {
		mtgnAddBoxX(ms.gunmetal, mtgnVec3{sx * 0.205 * s, headY, -0.12 * s}, 0.07*s, 0.18*s, 0.42*s, gunXform)
		for k := 0; k < 6; k++ {
			fz := (-0.28 + float64(k)*0.064) * s
			mtgnAddBoxX(ms.barrel, mtgnVec3{sx * 0.255 * s, headY, fz}, 0.045*s, 0.16*s, 0.022*s, gunXform)
		}
	}
	// Rear high-voltage capacitor battery manifold.
	mtgnAddCylinderX(ms.rubber, mtgnVec3{0, headY, -0.36 * s}, mtgnVec3{0, headY, -0.45 * s}, 0.11*s, 0.095*s, 10, gunXform)
	mtgnAddCylinderX(ms.emissive, mtgnVec3{0, headY, -0.44 * s}, mtgnVec3{0, headY, -0.47 * s}, 0.075*s, 0.075*s, 12, gunXform)

	// 4. Glowing central capacitor core with ribbed containment cage.
	coreStartZ := 0.14 * s
	coreEndZ := 0.42 * s
	mtgnAddCylinderX(ms.emissive, mtgnVec3{0, headY, coreStartZ}, mtgnVec3{0, headY, coreEndZ}, 0.068*s, 0.062*s, 16, gunXform)
	for k := 0; k < 4; k++ {
		rz := coreStartZ + (coreEndZ-coreStartZ)*(float64(k)+0.5)/4.0
		mtgnAddCylinderX(ms.brass, mtgnVec3{0, headY, rz - 0.014*s}, mtgnVec3{0, headY, rz + 0.014*s}, 0.086*s, 0.086*s, 14, gunXform)
	}

	// 5. Split twin railgun / plasma emitter prongs (upper & lower + side magnetic rails).
	prongLen := math.Max(0.68*s, d*0.52)
	prongStartZ := 0.14 * s
	prongEndZ := prongStartZ + prongLen
	for _, sy := range []float64{-1, 1} {
		py := headY + sy*0.105*s
		// Outer armored rail shroud.
		mtgnAddBoxX(ms.armor, mtgnVec3{0, py + sy*0.022*s, (prongStartZ + prongEndZ) * 0.5}, 0.16*s, 0.052*s, prongLen, gunXform)
		// Inner dark-steel accelerator rail.
		mtgnAddBoxX(ms.barrel, mtgnVec3{0, py - sy*0.018*s, (prongStartZ + prongEndZ) * 0.52}, 0.10*s, 0.036*s, prongLen*0.96, gunXform)
		// Glowing plasma channel strip facing the central bore.
		mtgnAddBoxX(ms.emissive, mtgnVec3{0, py - sy*0.038*s, (prongStartZ + prongEndZ) * 0.52}, 0.044*s, 0.014*s, prongLen*0.88, gunXform)
	}
	// Twin lateral copper induction rails & focus collars.
	for _, sx := range []float64{-1, 1} {
		px := sx * 0.105 * s
		mtgnAddCylinderX(ms.gunmetal, mtgnVec3{px, headY, prongStartZ}, mtgnVec3{px, headY, prongEndZ - 0.05*s}, 0.022*s, 0.016*s, 10, gunXform)
		for k := 0; k < 5; k++ {
			cz := prongStartZ + 0.08*s + float64(k)*(prongLen-0.16*s)/4.0
			mtgnAddCylinderX(ms.brass, mtgnVec3{px, headY, cz - 0.012*s}, mtgnVec3{px, headY, cz + 0.012*s}, 0.030*s, 0.030*s, 10, gunXform)
		}
	}
	// Forward magnetic focus ring at emitter tips.
	mtgnAddBoxX(ms.barrel, mtgnVec3{0, headY + 0.09*s, prongEndZ - 0.03*s}, 0.19*s, 0.036*s, 0.055*s, gunXform)
	mtgnAddBoxX(ms.barrel, mtgnVec3{0, headY - 0.09*s, prongEndZ - 0.03*s}, 0.19*s, 0.036*s, 0.055*s, gunXform)

	// 6. Dorsal targeting sensor eye pod.
	eyeCenter := mtgnVec3{0, headY + 0.185*s, 0.10 * s}
	mtgnAddBoxX(ms.gunmetal, eyeCenter.add(mtgnVec3{0, -0.01 * s, -0.04 * s}), 0.11*s, 0.085*s, 0.14*s, gunXform)
	mtgnAddSphereX(ms.barrel, eyeCenter.add(mtgnVec3{0, 0, 0.03 * s}), 0.044*s, 12, 8, gunXform)
	mtgnAddSphereX(ms.emissive, eyeCenter.add(mtgnVec3{0, 0, 0.058 * s}), 0.025*s, 10, 6, gunXform)
}

// ---------------------------------------------------------------------------
// Geometry builder & math helpers (all prefixed with mtgn)
// ---------------------------------------------------------------------------

type mtgnVec3 struct {
	x, y, z float64
}

func (v mtgnVec3) add(o mtgnVec3) mtgnVec3 { return mtgnVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtgnVec3) sub(o mtgnVec3) mtgnVec3 { return mtgnVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtgnVec3) mul(s float64) mtgnVec3  { return mtgnVec3{v.x * s, v.y * s, v.z * s} }
func (v mtgnVec3) dot(o mtgnVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mtgnVec3) cross(o mtgnVec3) mtgnVec3 {
	return mtgnVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mtgnVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mtgnVec3) norm() mtgnVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtgnVec3{0, 1, 0}
	}
	return mtgnVec3{v.x / l, v.y / l, v.z / l}
}

func mtgnLerp3(a, b mtgnVec3, t float64) mtgnVec3 {
	return mtgnVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mtgnRotateY(p mtgnVec3, rad float64) mtgnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtgnVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

func mtgnRotatePitchAround(p, pivot mtgnVec3, rad float64) mtgnVec3 {
	// Positive pitch elevates +Z barrels upward (+Y).
	d := p.sub(pivot)
	c, s := math.Cos(rad), math.Sin(rad)
	return mtgnVec3{
		x: pivot.x + d.x,
		y: pivot.y + d.y*c + d.z*s,
		z: pivot.z - d.y*s + d.z*c,
	}
}

func mtgnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

type mtgnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtgnSubmesh) addVertex(p, n mtgnVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtgnSubmesh) addQuad(p0, p1, p2, p3 mtgnVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v0)
	i2 := s.addVertex(p2, n, u1, v1)
	i3 := s.addVertex(p3, n, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mtgnSubmesh) addTri(p0, p1, p2 mtgnVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v1)
	i2 := s.addVertex(p2, n, u2, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

func mtgnIdentity(p mtgnVec3) mtgnVec3 { return p }

func mtgnAddBox(sub *mtgnSubmesh, center mtgnVec3, sx, sy, sz float64) {
	mtgnAddBoxX(sub, center, sx, sy, sz, mtgnIdentity)
}

func mtgnAddBoxX(sub *mtgnSubmesh, center mtgnVec3, sx, sy, sz float64, xform func(mtgnVec3) mtgnVec3) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8]mtgnVec3{
		xform(mtgnVec3{center.x - hx, center.y - hy, center.z - hz}), // 0
		xform(mtgnVec3{center.x + hx, center.y - hy, center.z - hz}), // 1
		xform(mtgnVec3{center.x + hx, center.y + hy, center.z - hz}), // 2
		xform(mtgnVec3{center.x - hx, center.y + hy, center.z - hz}), // 3
		xform(mtgnVec3{center.x - hx, center.y - hy, center.z + hz}), // 4
		xform(mtgnVec3{center.x + hx, center.y - hy, center.z + hz}), // 5
		xform(mtgnVec3{center.x + hx, center.y + hy, center.z + hz}), // 6
		xform(mtgnVec3{center.x - hx, center.y + hy, center.z + hz}), // 7
	}
	// Outward CCW faces.
	sub.addQuad(c[4], c[5], c[6], c[7], 0, 0, sx, sy) // +Z
	sub.addQuad(c[1], c[0], c[3], c[2], 0, 0, sx, sy) // -Z
	sub.addQuad(c[5], c[1], c[2], c[6], 0, 0, sz, sy) // +X
	sub.addQuad(c[0], c[4], c[7], c[3], 0, 0, sz, sy) // -X
	sub.addQuad(c[7], c[6], c[2], c[3], 0, 0, sx, sz) // +Y
	sub.addQuad(c[0], c[1], c[5], c[4], 0, 0, sx, sz) // -Y
}

func mtgnAddOrientedBox(sub *mtgnSubmesh, center, size mtgnVec3, pitchRad, yawRad, rollRad float64) {
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	cr, sr := math.Cos(rollRad), math.Sin(rollRad)

	xform := func(local mtgnVec3) mtgnVec3 {
		// Roll (Z) -> Pitch (X) -> Yaw (Y)
		x1 := local.x*cr - local.y*sr
		y1 := local.x*sr + local.y*cr
		z1 := local.z

		x2 := x1
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp

		x3 := x2*cy + z2*sy
		y3 := y2
		z3 := -x2*sy + z2*cy
		return mtgnVec3{center.x + x3, center.y + y3, center.z + z3}
	}
	mtgnAddBoxX(sub, mtgnVec3{}, size.x, size.y, size.z, xform)
}

func mtgnAddBoxAlong(sub *mtgnSubmesh, a, b mtgnVec3, width, height float64) {
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	fwd := axis.mul(1.0 / length)
	ref := mtgnVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.95 {
		ref = mtgnVec3{1, 0, 0}
	}
	right := ref.cross(fwd).norm()
	up := fwd.cross(right).norm()
	mid := mtgnLerp3(a, b, 0.5)

	xform := func(local mtgnVec3) mtgnVec3 {
		return mid.add(right.mul(local.x)).add(up.mul(local.y)).add(fwd.mul(local.z))
	}
	mtgnAddBoxX(sub, mtgnVec3{}, width, height, length, xform)
}

func mtgnAddCylinder(sub *mtgnSubmesh, a, b mtgnVec3, rA, rB float64, segs int) {
	mtgnAddCylinderX(sub, a, b, rA, rB, segs, mtgnIdentity)
}

func mtgnAddCylinderX(sub *mtgnSubmesh, a, b mtgnVec3, rA, rB float64, segs int, xform func(mtgnVec3) mtgnVec3) {
	if segs < 3 {
		segs = 3
	}
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	fwd := axis.mul(1.0 / length)
	ref := mtgnVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.95 {
		ref = mtgnVec3{1, 0, 0}
	}
	uAxis := ref.cross(fwd).norm()
	vAxis := fwd.cross(uAxis).norm()

	ringA := make([]mtgnVec3, segs)
	ringB := make([]mtgnVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(segs))
		radDir := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		ringA[i] = xform(a.add(radDir.mul(rA)))
		ringB[i] = xform(b.add(radDir.mul(rB)))
	}
	ca := xform(a)
	cb := xform(b)

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Side quad (outward CCW).
		sub.addQuad(ringA[i], ringA[next], ringB[next], ringB[i], u0, 0, u1, length)
		// Bottom cap at A.
		if rA > 1e-6 {
			sub.addTri(ca, ringA[next], ringA[i], 0.5, 0.5, u1, 0, u0, 0)
		}
		// Top cap at B.
		if rB > 1e-6 {
			sub.addTri(cb, ringB[i], ringB[next], 0.5, 0.5, u0, 1, u1, 1)
		}
	}
}

func mtgnAddSphereX(sub *mtgnSubmesh, center mtgnVec3, radius float64, segs, rings int, xform func(mtgnVec3) mtgnVec3) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	baseIdx := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			localDir := mtgnVec3{sinP * cosT, cosP, sinP * sinT}
			p := xform(center.add(localDir.mul(radius)))
			c := xform(center)
			n := p.sub(c).norm()
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sub.indices = append(sub.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

func mtgnAddDishX(sub *mtgnSubmesh, center mtgnVec3, radius, depth float64, segs int, xform func(mtgnVec3) mtgnVec3) {
	if segs < 8 {
		segs = 8
	}
	rings := 4
	thickness := radius * 0.08
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		rad0, rad1 := radius*t0, radius*t1
		z0, z1 := depth*t0*t0, depth*t1*t1

		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(next) * 2.0 * math.Pi / float64(segs)

			f00 := xform(center.add(mtgnVec3{math.Cos(a0) * rad0, math.Sin(a0) * rad0, z0}))
			f10 := xform(center.add(mtgnVec3{math.Cos(a1) * rad0, math.Sin(a1) * rad0, z0}))
			f11 := xform(center.add(mtgnVec3{math.Cos(a1) * rad1, math.Sin(a1) * rad1, z1}))
			f01 := xform(center.add(mtgnVec3{math.Cos(a0) * rad1, math.Sin(a0) * rad1, z1}))

			b00 := xform(center.add(mtgnVec3{math.Cos(a0) * rad0, math.Sin(a0) * rad0, z0 - thickness}))
			b10 := xform(center.add(mtgnVec3{math.Cos(a1) * rad0, math.Sin(a1) * rad0, z0 - thickness}))
			b11 := xform(center.add(mtgnVec3{math.Cos(a1) * rad1, math.Sin(a1) * rad1, z1 - thickness}))
			b01 := xform(center.add(mtgnVec3{math.Cos(a0) * rad1, math.Sin(a0) * rad1, z1 - thickness}))

			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			if r == 0 {
				sub.addTri(f00, f01, f11, 0.5, 0.5, u0, t1, u1, t1)
				sub.addTri(b00, b11, b01, 0.5, 0.5, u1, t1, u0, t1)
			} else {
				sub.addQuad(f00, f01, f11, f10, u0, t0, u1, t1)
				sub.addQuad(b00, b10, b11, b01, u0, t0, u1, t1)
			}
			if r == rings-1 {
				sub.addQuad(f01, b01, b11, f11, u0, 0, u1, 1)
			}
		}
	}
}
