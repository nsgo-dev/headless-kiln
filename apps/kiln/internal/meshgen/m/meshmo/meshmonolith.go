package meshmo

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

const (
	mmnlDefaultPreset = "alien"
	mmnlDefaultScale  = 1.0
	mmnlDefaultHeight = 6.0
	mmnlDefaultSeed   = int64(1)
)

var MeshmonolithCommand = &clikit.Command{
	Name:    "meshmonolith",
	Summary: "Generate procedural alien monolith, precursor pylon, Stonehenge ring, brutalist spire, eldritch shrine, and portal landmark GLBs",
	Define:  mmnlDefine,
}

type mmnlOptions struct {
	Preset   string
	Scale    float64
	Height   float64
	Floating bool
	Glow     bool
	Color    string
	Seed     int64
}

type mmnlReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Height    float64    `json:"height"`
	Scale     float64    `json:"scale"`
	Floating  bool       `json:"floating"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmnlResult struct {
	clikit.Result
	mmnlReport
}

func mmnlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		height   float64
		floating bool
		glow     bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmnlDefaultPreset, "monolith `style`: alien, precursor, stonehenge, brutalist, eldritch, or portal; kiln gen mesh stonehenge is the full version of stonehenge")
	fs.Float64Var(&scale, "scale", mmnlDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.Float64Var(&height, "height", mmnlDefaultHeight, "monolith `height` in meters (> 0)")
	fs.BoolVar(&floating, "floating", false, "levitate upper segments and orbiting rock shards")
	fs.BoolVar(&glow, "lit", true, "include glowing alien or arcane energy fissures and conduits")
	fs.StringVar(&color, "color", "", "primary material `color`: obsidian, granite, sandstone, basalt, or titanium (default: style)")
	fs.Int64Var(&seed, "seed", mmnlDefaultSeed, "deterministic PRNG `seed` for crater, shard, and fracture variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh monolith takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh monolith needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mmnlValidPreset(presetNorm) {
			return clikit.Usagef("-style must be alien, precursor, stonehenge, brutalist, eldritch, or portal, got %q", preset)
		}
		if !mmnlIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !mmnlIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" && !mmnlValidColor(colorNorm) {
			return clikit.Usagef("-color must be obsidian, granite, sandstone, basalt, or titanium, got %q", color)
		}

		opts := mmnlOptions{
			Preset:   presetNorm,
			Scale:    scale,
			Height:   height,
			Floating: floating,
			Glow:     glow,
			Color:    colorNorm,
			Seed:     seed,
		}

		rep, err := mmnlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmonolith"},
			mmnlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, height=%.2f, scale=%.2f, floating=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Height, rep.Scale, rep.Floating, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmnlValidPreset(p string) bool {
	switch p {
	case "alien", "precursor", "stonehenge", "brutalist", "eldritch", "portal":
		return true
	default:
		return false
	}
}

func mmnlValidColor(c string) bool {
	switch c {
	case "obsidian", "granite", "sandstone", "basalt", "titanium":
		return true
	default:
		return false
	}
}

func mmnlDefaultColorForPreset(preset string) string {
	switch preset {
	case "alien":
		return "obsidian"
	case "precursor":
		return "titanium"
	case "stonehenge":
		return "granite"
	case "brutalist":
		return "basalt"
	case "eldritch":
		return "obsidian"
	case "portal":
		return "sandstone"
	default:
		return "obsidian"
	}
}

type mmnlMaterialSpec struct {
	hex       string
	roughness float32
	metallic  float32
}

func mmnlBodyMaterialSpec(color string) mmnlMaterialSpec {
	switch color {
	case "granite":
		return mmnlMaterialSpec{hex: "#7c8084", roughness: 0.86, metallic: 0.04}
	case "sandstone":
		return mmnlMaterialSpec{hex: "#b8966b", roughness: 0.88, metallic: 0.03}
	case "basalt":
		return mmnlMaterialSpec{hex: "#2f343c", roughness: 0.78, metallic: 0.12}
	case "titanium":
		return mmnlMaterialSpec{hex: "#8e9aa8", roughness: 0.30, metallic: 0.84}
	default: // obsidian
		return mmnlMaterialSpec{hex: "#151922", roughness: 0.18, metallic: 0.38}
	}
}

func mmnlBaseMaterialSpec(preset, color string) mmnlMaterialSpec {
	switch preset {
	case "stonehenge":
		return mmnlMaterialSpec{hex: "#585b52", roughness: 0.92, metallic: 0.02}
	case "portal":
		if color == "sandstone" {
			return mmnlMaterialSpec{hex: "#8b6f4e", roughness: 0.88, metallic: 0.04}
		}
		return mmnlMaterialSpec{hex: "#383d44", roughness: 0.84, metallic: 0.08}
	case "precursor":
		return mmnlMaterialSpec{hex: "#2c333d", roughness: 0.52, metallic: 0.45}
	default:
		return mmnlMaterialSpec{hex: "#252930", roughness: 0.86, metallic: 0.08}
	}
}

func mmnlShardMaterialSpec(color string) mmnlMaterialSpec {
	switch color {
	case "sandstone":
		return mmnlMaterialSpec{hex: "#7e6447", roughness: 0.88, metallic: 0.04}
	case "granite":
		return mmnlMaterialSpec{hex: "#5c6064", roughness: 0.86, metallic: 0.05}
	case "titanium":
		return mmnlMaterialSpec{hex: "#4a5462", roughness: 0.42, metallic: 0.68}
	default:
		return mmnlMaterialSpec{hex: "#1e222b", roughness: 0.76, metallic: 0.18}
	}
}

func mmnlGlowMaterialSpec(preset string) (hex string, gain float32) {
	switch preset {
	case "alien":
		return "#22e6ff", 2.8
	case "precursor":
		return "#54f4ff", 3.2
	case "stonehenge":
		return "#ffbe42", 2.2
	case "brutalist":
		return "#ff8d30", 2.6
	case "eldritch":
		return "#a83cff", 3.0
	case "portal":
		return "#38ccff", 2.9
	default:
		return "#22e6ff", 2.6
	}
}

type mmnlNormalizedOpts struct {
	preset   string
	color    string
	scale    float64
	height   float64
	floating bool
	glow     bool
	seed     int64
}

func mmnlNormalizeOptions(opts mmnlOptions) (mmnlNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmnlDefaultPreset
	}
	if !mmnlValidPreset(preset) {
		return mmnlNormalizedOpts{}, fmt.Errorf("gen mesh monolith: unsupported style %q", opts.Preset)
	}
	if !mmnlIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mmnlNormalizedOpts{}, fmt.Errorf("gen mesh monolith: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mmnlIsFinite(opts.Height) || opts.Height <= 0 {
		return mmnlNormalizedOpts{}, fmt.Errorf("gen mesh monolith: height must be finite and > 0, got %v", opts.Height)
	}
	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		color = mmnlDefaultColorForPreset(preset)
	} else if !mmnlValidColor(color) {
		return mmnlNormalizedOpts{}, fmt.Errorf("gen mesh monolith: unsupported color %q", opts.Color)
	}
	return mmnlNormalizedOpts{
		preset:   preset,
		color:    color,
		scale:    opts.Scale,
		height:   opts.Height,
		floating: opts.Floating,
		glow:     opts.Glow,
		seed:     opts.Seed,
	}, nil
}

func mmnlBuildMonolith(opts mmnlOptions) (*scenemodel.Built, mmnlReport, error) {
	cfg, err := mmnlNormalizeOptions(opts)
	if err != nil {
		return nil, mmnlReport{}, err
	}

	body := &mmnlSubmesh{}
	base := &mmnlSubmesh{}
	glow := &mmnlSubmesh{}
	shards := &mmnlSubmesh{}
	rng := mmnlNewRNG(cfg.seed)

	switch cfg.preset {
	case "alien":
		mmnlBuildAlien(cfg, rng, body, base, glow, shards)
	case "precursor":
		mmnlBuildPrecursor(cfg, rng, body, base, glow, shards)
	case "stonehenge":
		mmnlBuildStonehenge(cfg, rng, body, base, glow, shards)
	case "brutalist":
		mmnlBuildBrutalist(cfg, rng, body, base, glow, shards)
	case "eldritch":
		mmnlBuildEldritch(cfg, rng, body, base, glow, shards)
	case "portal":
		mmnlBuildPortal(cfg, rng, body, base, glow, shards)
	}

	if !cfg.glow {
		glow = &mmnlSubmesh{}
	}

	// Ground cleanly on y=0 and apply uniform scale.
	allSubs := []*mmnlSubmesh{body, base, glow, shards}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		for _, s := range allSubs {
			for i, v := range s.positions {
				s.positions[i] = math3d.Vec3{
					X: float32(float64(v.X) * cfg.scale),
					Y: float32((float64(v.Y) - minY) * cfg.scale),
					Z: float32(float64(v.Z) * cfg.scale),
				}
			}
		}
	}

	bodySpec := mmnlBodyMaterialSpec(cfg.color)
	baseSpec := mmnlBaseMaterialSpec(cfg.preset, cfg.color)
	shardSpec := mmnlShardMaterialSpec(cfg.color)
	glowHex, glowGain := mmnlGlowMaterialSpec(cfg.preset)

	bodyRGB := mmnlMustParseHexLinear(bodySpec.hex)
	baseRGB := mmnlMustParseHexLinear(baseSpec.hex)
	shardRGB := mmnlMustParseHexLinear(shardSpec.hex)
	glowRGB := mmnlMustParseHexLinear(glowHex)

	bodyMat := scenemodel.Material{
		Name:      "monolith_body",
		BaseColor: math3d.Vec4{X: float32(bodyRGB[0]), Y: float32(bodyRGB[1]), Z: float32(bodyRGB[2]), W: 1},
		Roughness: bodySpec.roughness,
		Metallic:  bodySpec.metallic,
	}
	baseMat := scenemodel.Material{
		Name:      "monolith_base",
		BaseColor: math3d.Vec4{X: float32(baseRGB[0]), Y: float32(baseRGB[1]), Z: float32(baseRGB[2]), W: 1},
		Roughness: baseSpec.roughness,
		Metallic:  baseSpec.metallic,
	}
	glowMat := scenemodel.Material{
		Name:      "monolith_glow",
		BaseColor: math3d.Vec4{X: float32(glowRGB[0]), Y: float32(glowRGB[1]), Z: float32(glowRGB[2]), W: 1},
		Emissive: math3d.Vec3{
			X: float32(glowRGB[0]) * glowGain,
			Y: float32(glowRGB[1]) * glowGain,
			Z: float32(glowRGB[2]) * glowGain,
		},
		Roughness: 0.16,
		Metallic:  0.10,
	}
	shardMat := scenemodel.Material{
		Name:      "monolith_shards",
		BaseColor: math3d.Vec4{X: float32(shardRGB[0]), Y: float32(shardRGB[1]), Z: float32(shardRGB[2]), W: 1},
		Roughness: shardSpec.roughness,
		Metallic:  shardSpec.metallic,
	}

	type mmnlSlot struct {
		sub *mmnlSubmesh
		mat scenemodel.Material
	}
	slots := []mmnlSlot{
		{body, bodyMat},
		{base, baseMat},
		{glow, glowMat},
		{shards, shardMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("monolith")
	if err := root.AddChild(node); err != nil {
		return nil, mmnlReport{}, fmt.Errorf("gen mesh monolith: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"monolith": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "monolith",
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

	rep := mmnlReport{
		Preset:    cfg.preset,
		Color:     cfg.color,
		Height:    cfg.height,
		Scale:     cfg.scale,
		Floating:  cfg.floating,
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmnlCleanVec3(bMin),
		BoundsMax: mmnlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmnlWriteGLB(outPath string, opts mmnlOptions) (mmnlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmnlReport{}, errors.New("gen mesh monolith: output path is required")
	}
	built, rep, err := mmnlBuildMonolith(opts)
	if err != nil {
		return mmnlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmnlReport{}, fmt.Errorf("gen mesh monolith: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmnlReport{}, fmt.Errorf("gen mesh monolith: mkdir: %w", err)
	}
	if err := mmnlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmnlReport{}, fmt.Errorf("gen mesh monolith: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mmnlBuildAlien builds a razor-sharp 1:4:9 obsidian metallic monolith slab
// with recessed glowing geometric circuit veins rising from a cratered basalt ring.
func mmnlBuildAlien(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	slabW := H * (4.0 / 9.0)
	slabD := H * (1.0 / 9.0)

	// Cratered basalt ring and recessed inner floor.
	craterR := math.Max(slabW*1.15, H*0.42)
	baseH := H * 0.08
	mmnlAddCraterRing(base, 0, 0, 0, baseH, craterR*0.68, craterR, 24, rng, baseH*0.28)
	mmnlAddTaperedPrism(base, 0, 0, 0, baseH*0.42, craterR*0.72, craterR*0.72, craterR*0.66, craterR*0.66, 20, 0, 0, nil, 0)

	// Ejecta basalt shards around crater rim.
	ejectaCount := 10
	for i := 0; i < ejectaCount; i++ {
		ang := (float64(i)/float64(ejectaCount))*2*math.Pi + rng.rangeF(-0.18, 0.18)
		dist := craterR * rng.rangeF(0.88, 1.16)
		rx := H * rng.rangeF(0.035, 0.075)
		ry := H * rng.rangeF(0.025, 0.065)
		rz := H * rng.rangeF(0.035, 0.070)
		mmnlAddRockShard(shards,
			mmnlV3(math.Cos(ang)*dist, ry*0.65, math.Sin(ang)*dist),
			rx, ry, rz,
			rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.3, 0.3), rng.rangeF(-0.3, 0.3), rng)
	}

	slabBaseY := baseH * 0.38
	if cfg.floating {
		// Split monolith: grounded lower socket + levitating main 1:4:9 slab + orbiting fragments.
		lowerH := (H - slabBaseY) * 0.24
		gap := H * 0.07
		upperH := (H - slabBaseY) - lowerH - gap
		mmnlAddBox(body, mmnlV3(0, slabBaseY+lowerH*0.5, 0), mmnlV3(slabW, lowerH, slabD), 0, 0, 0)
		upperCenterY := slabBaseY + lowerH + gap + upperH*0.5
		mmnlAddBox(body, mmnlV3(0, upperCenterY, 0), mmnlV3(slabW, upperH, slabD), 0, 0, 0)

		// Glowing levitation seam core.
		mmnlAddBox(glow, mmnlV3(0, slabBaseY+lowerH+gap*0.5, 0), mmnlV3(slabW*0.72, gap*0.32, slabD*0.72), 0, 0, 0)

		// Orbiting metallic/obsidian shards around upper monolith.
		for i := 0; i < 6; i++ {
			ang := (float64(i)/6.0)*2*math.Pi + 0.3
			dist := slabW*0.78 + H*0.14
			sy := slabBaseY + lowerH + gap + upperH*rng.rangeF(0.18, 0.85)
			mmnlAddRockShard(shards,
				mmnlV3(math.Cos(ang)*dist, sy, math.Sin(ang)*dist),
				H*0.028, H*0.075, H*0.024,
				ang, rng.rangeF(-0.25, 0.25), rng.rangeF(-0.25, 0.25), rng)
		}
	} else {
		slabH := H - slabBaseY
		mmnlAddBox(body, mmnlV3(0, slabBaseY+slabH*0.5, 0), mmnlV3(slabW, slabH, slabD), 0, 0, 0)
	}

	// Geometric circuit veins on front (+Z) and back (-Z) faces.
	veinDepth := slabD * 0.10
	veinThick := math.Max(slabW*0.028, H*0.012)
	for _, side := range []float64{-1, 1} {
		zFace := side * (slabD*0.5 + veinDepth*0.35)
		// Central vertical spine vein.
		spineY0 := slabBaseY + H*0.12
		spineY1 := H * 0.90
		mmnlAddBox(glow, mmnlV3(0, (spineY0+spineY1)*0.5, zFace), mmnlV3(veinThick, spineY1-spineY0, veinDepth), 0, 0, 0)

		// Stepped horizontal circuit traces and vertical branch nodes.
		bands := []float64{0.24, 0.44, 0.64, 0.80}
		for bi, frac := range bands {
			by := slabBaseY + (H-slabBaseY)*frac
			span := slabW * (0.72 - 0.08*float64(bi%2))
			mmnlAddBox(glow, mmnlV3(0, by, zFace), mmnlV3(span, veinThick*0.85, veinDepth), 0, 0, 0)
			// Symmetric vertical side branches.
			branchH := H * 0.09
			for _, sx := range []float64{-1, 1} {
				bx := sx * span * 0.5
				mmnlAddBox(glow, mmnlV3(bx, by+branchH*0.45, zFace), mmnlV3(veinThick*0.8, branchH, veinDepth), 0, 0, 0)
			}
		}
	}

	// Subtle glowing ring inside the crater floor.
	mmnlAddCraterRing(glow, 0, 0, baseH*0.41, baseH*0.46, craterR*0.52, craterR*0.58, 24, nil, 0)
}

// mmnlBuildPrecursor builds a split levitating triangular-prism sci-fi alien pylon
// with floating segmented crown blocks and a bright plasma core beam.
func mmnlBuildPrecursor(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	baseR := H * 0.34
	daisH := H * 0.09

	// Stepped triangular foundation dais.
	mmnlAddTaperedPrism(base, 0, 0, 0, daisH*0.55, baseR*1.25, baseR*1.25, baseR*1.12, baseR*1.12, 3, 0, 0, nil, 0)
	mmnlAddTaperedPrism(base, 0, 0, daisH*0.55, daisH, baseR*1.04, baseR*1.04, baseR*0.92, baseR*0.92, 3, math.Pi/3, math.Pi/3, nil, 0)

	// Three radial anchor buttresses on the dais.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		dist := baseR * 0.88
		mmnlAddBox(shards, mmnlV3(math.Cos(ang)*dist, daisH*0.75, math.Sin(ang)*dist),
			mmnlV3(baseR*0.24, daisH*1.15, baseR*0.42), -ang+math.Pi/2, 0, 0)
	}

	extraLift := 0.0
	if cfg.floating {
		extraLift = H * 0.08
	}

	// Lower triangular pylon body.
	y0 := daisH + extraLift*0.45
	y1 := daisH + H*0.40 + extraLift*0.45
	rBot := H * 0.21
	rMid := H * 0.16
	mmnlAddTaperedPrism(body, 0, 0, y0, y1, rBot, rBot, rMid, rMid, 3, 0, 0, nil, 0)

	// Floating segmented crown blocks (3 stacked triangular frustums with energy gaps).
	gap := H * 0.055
	if cfg.floating {
		gap = H * 0.08
	}
	segHeights := []float64{H * 0.15, H * 0.13, H * 0.14}
	segRadii := [][2]float64{
		{rMid * 0.96, rMid * 0.72},
		{rMid * 0.68, rMid * 0.44},
		{rMid * 0.40, rMid * 0.05},
	}
	curY := y1 + gap
	for i, sh := range segHeights {
		r0, r1 := segRadii[i][0], segRadii[i][1]
		twist := 0.0
		if i == 1 {
			twist = math.Pi / 3.0
		}
		mmnlAddTaperedPrism(body, 0, 0, curY, curY+sh, r0, r0, r1, r1, 3, twist, twist, nil, 0)
		// Glowing containment ring in the gap below each floating crown block.
		mmnlAddCraterRing(glow, 0, 0, curY-gap*0.62, curY-gap*0.38, r0*0.62, r0*0.86, 12, nil, 0)
		curY += sh + gap*0.85
	}

	// Bright central plasma core beam running from dais through the split crown.
	beamTop := curY - gap*0.65
	beamR := H * 0.036
	mmnlAddTaperedPrism(glow, 0, 0, daisH*0.9, beamTop, beamR*1.2, beamR*1.2, beamR*0.65, beamR*0.65, 6, 0, 0, nil, 0)

	// Orbiting triangular stabilizer shards.
	shardCount := 3
	if cfg.floating {
		shardCount = 6
	}
	for i := 0; i < shardCount; i++ {
		ang := (float64(i)/float64(shardCount))*2*math.Pi + rng.rangeF(-0.08, 0.08)
		dist := baseR * rng.rangeF(0.95, 1.22)
		sy := daisH + H*rng.rangeF(0.32, 0.78) + extraLift*0.5
		mmnlAddTaperedPrism(shards,
			math.Cos(ang)*dist, math.Sin(ang)*dist,
			sy-H*0.07, sy+H*0.07,
			H*0.035, H*0.035, H*0.012, H*0.012, 3, ang, ang+0.4, nil, 0)
	}
}

// mmnlBuildStonehenge builds an ancient weathered megalithic ring of upright
// standing stones topped with horizontal stone lintels.
func mmnlBuildStonehenge(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	ringR := H * 0.68
	bermH := H * 0.06

	// Grounded circular henge berm ring.
	mmnlAddCraterRing(base, 0, 0, 0, bermH, ringR*0.72, ringR*1.24, 32, rng, bermH*0.22)

	// Central weathered altar stone.
	mmnlAddBox(base, mmnlV3(0, bermH*0.55, 0), mmnlV3(H*0.36, H*0.12, H*0.20), 0.15, 0, 0)

	// Five trilithon bays arranged in a ring with an entrance opening on +Z.
	bays := 5
	pillarH := H * 0.78
	lintelH := H * 0.16
	pillarW := H * 0.19
	pillarD := H * 0.15
	lintelLift := 0.0
	if cfg.floating {
		lintelLift = H * 0.14
	}

	startAng := math.Pi * 0.68
	arcSpan := 2*math.Pi - math.Pi*0.36
	for i := 0; i < bays; i++ {
		bayAng := startAng + (float64(i)+0.5)*(arcSpan/float64(bays))
		bayHalfSpan := 0.24 // radians between the two uprights of a trilithon

		// Two upright standing stones per trilithon.
		for _, s := range []float64{-1, 1} {
			a := bayAng + s*bayHalfSpan
			px := math.Cos(a) * ringR
			pz := math.Sin(a) * ringR
			ph := pillarH * rng.rangeF(0.96, 1.03)
			pw := pillarW * rng.rangeF(0.92, 1.06)
			pd := pillarD * rng.rangeF(0.92, 1.06)
			mmnlAddTaperedPrism(body, px, pz, bermH*0.3, bermH*0.3+ph,
				pw*0.54, pd*0.54, pw*0.44, pd*0.44, 4,
				-a+math.Pi/4, -a+math.Pi/4+rng.rangeF(-0.04, 0.04), rng, H*0.012)

			// Carved solstice rune glow bar on the inner face of each upright.
			inX := math.Cos(a) * (ringR - pd*0.42)
			inZ := math.Sin(a) * (ringR - pd*0.42)
			mmnlAddBox(glow, mmnlV3(inX, bermH*0.3+ph*0.52, inZ),
				mmnlV3(H*0.025, ph*0.48, H*0.025), -a, 0, 0)
		}

		// Horizontal lintel stone spanning across the pair of uprights.
		lx := math.Cos(bayAng) * ringR
		lz := math.Sin(bayAng) * ringR
		lintelLen := 2.0*ringR*math.Sin(bayHalfSpan) + pillarW*1.15
		lintelY := bermH*0.3 + pillarH + lintelH*0.48 + lintelLift
		mmnlAddBox(body, mmnlV3(lx, lintelY, lz),
			mmnlV3(pillarD*1.18, lintelH, lintelLen),
			-bayAng, rng.rangeF(-0.02, 0.02), rng.rangeF(-0.02, 0.02))
	}

	// Weathered ground boulders (and floating rune stones when -floating is set).
	for i := 0; i < 8; i++ {
		ang := (float64(i)/8.0)*2*math.Pi + rng.rangeF(-0.2, 0.2)
		dist := ringR * rng.rangeF(0.32, 0.56)
		sy := H * 0.05
		if cfg.floating && i%2 == 0 {
			sy = H * rng.rangeF(0.35, 0.72)
		}
		mmnlAddRockShard(shards,
			mmnlV3(math.Cos(ang)*dist, sy, math.Sin(ang)*dist),
			H*rng.rangeF(0.04, 0.08), H*rng.rangeF(0.03, 0.07), H*rng.rangeF(0.04, 0.08),
			rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.3, 0.3), rng.rangeF(-0.3, 0.3), rng)
	}

	// Glowing ring etched around the central altar.
	mmnlAddCraterRing(glow, 0, 0, bermH*0.18, bermH*0.24, H*0.24, H*0.28, 20, nil, 0)
}

// mmnlBuildBrutalist builds a towering stepped concrete/basalt sci-fi
// megastructure sentinel spire with recessed light slits.
func mmnlBuildBrutalist(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	baseW := H * 0.44

	// Three-tiered brutalist concrete plinth.
	tiers := []struct {
		y0, y1, rBot, rTop float64
	}{
		{0, H * 0.06, baseW * 1.15, baseW * 1.05},
		{H * 0.06, H * 0.13, baseW * 0.94, baseW * 0.84},
		{H * 0.13, H * 0.19, baseW * 0.76, baseW * 0.70},
	}
	for _, t := range tiers {
		mmnlAddTaperedPrism(base, 0, 0, t.y0, t.y1, t.rBot, t.rBot, t.rTop, t.rTop, 4, math.Pi/4, math.Pi/4, nil, 0)
	}

	// Main stepped megastructure shaft (3 lower tiers + overhanging sentinel crown).
	shaftTiers := []struct {
		y0, y1, w, d float64
	}{
		{H * 0.19, H * 0.46, H * 0.36, H * 0.30},
		{H * 0.46, H * 0.70, H * 0.28, H * 0.24},
		{H * 0.70, H * 0.84, H * 0.22, H * 0.19},
	}
	for _, st := range shaftTiers {
		mmnlAddBox(body, mmnlV3(0, (st.y0+st.y1)*0.5, 0), mmnlV3(st.w, st.y1-st.y0, st.d), 0, 0, 0)
	}

	// Brutalist vertical buttress fins on 4 faces.
	finH := H * 0.56
	finY := H*0.19 + finH*0.5
	for _, s := range []float64{-1, 1} {
		mmnlAddBox(body, mmnlV3(s*H*0.19, finY, 0), mmnlV3(H*0.055, finH, H*0.10), 0, 0, 0)
		mmnlAddBox(body, mmnlV3(0, finY, s*H*0.16), mmnlV3(H*0.10, finH, H*0.055), 0, 0, 0)
	}

	// Overhanging brutalist sentinel crown (levitates if -floating is set).
	crownGap := 0.0
	if cfg.floating {
		crownGap = H * 0.08
	}
	crownY0 := H*0.84 + crownGap
	crownH := H * 0.16
	mmnlAddBox(body, mmnlV3(0, crownY0+crownH*0.5, 0), mmnlV3(H*0.30, crownH, H*0.26), 0, 0, 0)
	// Crown antenna fin.
	mmnlAddBox(body, mmnlV3(0, crownY0+crownH+H*0.04, 0), mmnlV3(H*0.08, H*0.08, H*0.16), 0, 0, 0)

	// Recessed vertical light slits on front/back and crown beacon band.
	slitW := H * 0.022
	for _, s := range []float64{-1, 1} {
		mmnlAddBox(glow, mmnlV3(s*H*0.085, H*0.48, H*0.155), mmnlV3(slitW, H*0.48, H*0.02), 0, 0, 0)
		mmnlAddBox(glow, mmnlV3(s*H*0.085, H*0.48, -H*0.155), mmnlV3(slitW, H*0.48, H*0.02), 0, 0, 0)
	}
	// Glowing horizontal beacon band around the sentinel crown.
	mmnlAddBox(glow, mmnlV3(0, crownY0+crownH*0.5, 0), mmnlV3(H*0.312, crownH*0.22, H*0.272), 0, 0, 0)

	// Corner sentinel bollards (hover when -floating is enabled).
	for ix := -1; ix <= 1; ix += 2 {
		for iz := -1; iz <= 1; iz += 2 {
			bx := float64(ix) * baseW * 0.82
			bz := float64(iz) * baseW * 0.82
			by := H * 0.10
			if cfg.floating {
				by = H * rng.rangeF(0.45, 0.78)
			}
			mmnlAddBox(shards, mmnlV3(bx, by, bz), mmnlV3(H*0.065, H*0.14, H*0.065), math.Pi/4, 0, 0)
		}
	}
}

// mmnlBuildEldritch builds a twisted fractured dark-stone cosmic monolith
// surrounded by orbiting shard rocks and violet arcane fissures.
func mmnlBuildEldritch(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	daisR := H * 0.42
	daisH := H * 0.07

	// Cracked circular ritual dais.
	mmnlAddTaperedPrism(base, 0, 0, 0, daisH, daisR, daisR, daisR*0.90, daisR*0.90, 12, 0, 0, rng, H*0.012)
	mmnlAddCraterRing(glow, 0, 0, daisH*0.92, daisH*1.04, daisR*0.58, daisR*0.66, 18, nil, 0)

	// Twisted fractured monolith stack (5 segments).
	segments := 5
	gap := H * 0.012
	if cfg.floating {
		gap = H * 0.048
	}
	segH := (H - daisH - gap*float64(segments-1)) / float64(segments)
	totalTwist := 0.95 // radians (~54 deg)

	curY := daisH
	for i := 0; i < segments; i++ {
		t0 := float64(i) / float64(segments)
		t1 := float64(i+1) / float64(segments)
		r0 := H * (0.19*(1-t0) + 0.03*t0)
		r1 := H * (0.19*(1-t1) + 0.03*t1)
		tw0 := totalTwist * t0
		tw1 := totalTwist * t1
		offX := rng.rangeF(-0.018, 0.018) * H
		offZ := rng.rangeF(-0.018, 0.018) * H

		mmnlAddTaperedPrism(body, offX, offZ, curY, curY+segH,
			r0*1.12, r0*0.85, r1*1.12, r1*0.85, 5, tw0, tw1, rng, H*0.016)

		// Glowing violet arcane fissure seam between segments and diagonal crack ribs.
		if i > 0 {
			mmnlAddTaperedPrism(glow, offX*0.5, offZ*0.5, curY-gap*0.8, curY+gap*0.2,
				r0*0.72, r0*0.72, r0*0.72, r0*0.72, 5, tw0, tw0, nil, 0)
		}
		// Diagonal arcane fissure vein along outer edge.
		fissAng := tw0 + float64(i)*1.25
		fx := offX + math.Cos(fissAng)*r0*0.92
		fz := offZ + math.Sin(fissAng)*r0*0.78
		mmnlAddBox(glow, mmnlV3(fx, curY+segH*0.5, fz),
			mmnlV3(H*0.022, segH*0.86, H*0.022), -fissAng, 0.14, 0.08)

		curY += segH + gap
	}

	// Orbiting shard rocks arranged in an ascending spiral.
	shardCount := 9
	if cfg.floating {
		shardCount = 13
	}
	for i := 0; i < shardCount; i++ {
		t := float64(i) / float64(shardCount)
		ang := t*3.5*math.Pi + rng.rangeF(-0.2, 0.2)
		dist := H * (0.34 - 0.10*t + rng.rangeF(-0.04, 0.06))
		sy := daisH + H*(0.16+0.74*t)
		if cfg.floating {
			sy += H * 0.06
		}
		rx := H * rng.rangeF(0.028, 0.062)
		ry := H * rng.rangeF(0.045, 0.105)
		rz := H * rng.rangeF(0.028, 0.058)
		mmnlAddRockShard(shards, mmnlV3(math.Cos(ang)*dist, sy, math.Sin(ang)*dist),
			rx, ry, rz,
			rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.5, 0.5), rng.rangeF(-0.5, 0.5), rng)
	}
}

// mmnlBuildPortal builds twin towering carved monolith slabs framing an
// ancient/sci-fi energy doorway dais.
func mmnlBuildPortal(cfg mmnlNormalizedOpts, rng *mmnlRNG, body, base, glow, shards *mmnlSubmesh) {
	H := cfg.height
	daisW := H * 0.88
	daisD := H * 0.52
	daisH := H * 0.10

	// Stepped ceremonial portal dais with front approach steps on +Z.
	mmnlAddBox(base, mmnlV3(0, daisH*0.25, 0), mmnlV3(daisW, daisH*0.5, daisD), 0, 0, 0)
	mmnlAddBox(base, mmnlV3(0, daisH*0.75, 0), mmnlV3(daisW*0.84, daisH*0.5, daisD*0.80), 0, 0, 0)
	// Front stairs on +Z.
	mmnlAddBox(base, mmnlV3(0, daisH*0.20, daisD*0.58), mmnlV3(daisW*0.44, daisH*0.40, daisD*0.22), 0, 0, 0)
	mmnlAddBox(base, mmnlV3(0, daisH*0.55, daisD*0.46), mmnlV3(daisW*0.40, daisH*0.30, daisD*0.18), 0, 0, 0)

	// Twin towering monolith slabs on -X and +X.
	slabH := H * 0.78
	slabW := H * 0.17
	slabD := H * 0.22
	halfOpening := H * 0.21
	for _, s := range []float64{-1, 1} {
		px := s * (halfOpening + slabW*0.5)
		// Main vertical jamb slab.
		mmnlAddBox(body, mmnlV3(px, daisH+slabH*0.5, 0), mmnlV3(slabW, slabH, slabD), 0, 0, -s*0.03)
		// Stepped outer architectural shoulder.
		mmnlAddBox(body, mmnlV3(px+s*slabW*0.58, daisH+slabH*0.32, 0), mmnlV3(slabW*0.42, slabH*0.64, slabD*0.82), 0, 0, 0)
		// Glowing carved glyph strips along inner doorway jamb.
		for k := 0; k < 4; k++ {
			gy := daisH + slabH*(0.18+0.20*float64(k))
			mmnlAddBox(glow, mmnlV3(s*(halfOpening+0.01*H), gy, 0),
				mmnlV3(H*0.025, H*0.065, slabD*0.46), 0, 0, 0)
		}
	}

	// Crown lintel / keystone bridging the twin slabs (levitates when -floating is set).
	crownLift := 0.0
	if cfg.floating {
		crownLift = H * 0.10
	}
	lintelH := H * 0.12
	lintelY := daisH + slabH + lintelH*0.5 + crownLift
	mmnlAddBox(body, mmnlV3(0, lintelY, 0), mmnlV3((halfOpening+slabW)*2.12, lintelH, slabD*1.08), 0, 0, 0)
	// Central keystone crest.
	mmnlAddTaperedPrism(body, 0, 0, lintelY+lintelH*0.4, lintelY+lintelH*1.15,
		H*0.11, slabD*0.52, H*0.04, slabD*0.24, 4, math.Pi/4, math.Pi/4, nil, 0)

	// Glowing energy doorway veil and threshold strip.
	mmnlAddBox(glow, mmnlV3(0, daisH+slabH*0.5, 0),
		mmnlV3(halfOpening*1.92, slabH*0.94, H*0.028), 0, 0, 0)
	mmnlAddBox(glow, mmnlV3(0, daisH+H*0.012, 0),
		mmnlV3(halfOpening*2.05, H*0.024, slabD*0.42), 0, 0, 0)

	// Guarding corner monolith shards on the dais corners (orbit if -floating).
	for ix := -1; ix <= 1; ix += 2 {
		for iz := -1; iz <= 1; iz += 2 {
			sx := float64(ix) * daisW * 0.44
			sz := float64(iz) * daisD * 0.40
			sy := daisH + H*0.09
			if cfg.floating {
				sy = daisH + H*rng.rangeF(0.32, 0.75)
			}
			mmnlAddRockShard(shards, mmnlV3(sx, sy, sz),
				H*0.042, H*0.095, H*0.042,
				rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.15, 0.15), rng.rangeF(-0.15, 0.15), rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural Mesh Primitives & Helpers
// ---------------------------------------------------------------------------

type mmnlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mmnlV3(x, y, z float64) [3]float64 {
	return [3]float64{x, y, z}
}

func mmnlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmnlCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmnlNorm3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-10 {
		return [3]float64{0, 1, 0}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func mmnlRotateEuler(v [3]float64, rotY, rotX, rotZ float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rotZ != 0 {
		c, s := math.Cos(rotZ), math.Sin(rotZ)
		x, y = x*c-y*s, x*s+y*c
	}
	if rotX != 0 {
		c, s := math.Cos(rotX), math.Sin(rotX)
		y, z = y*c-z*s, y*s+z*c
	}
	if rotY != 0 {
		c, s := math.Cos(rotY), math.Sin(rotY)
		x, z = x*c+z*s, -x*s+z*c
	}
	return [3]float64{x, y, z}
}

func (m *mmnlSubmesh) addTri(a, b, c [3]float64, ua, ub, uc [2]float32) {
	n, ok := mmnlNorm3(mmnlCross3(mmnlSub3(b, a), mmnlSub3(c, a)))
	if !ok {
		return
	}
	base := uint32(len(m.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	m.normals = append(m.normals, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: ua[0], Y: ua[1]},
		math3d.Vec2{X: ub[0], Y: ub[1]},
		math3d.Vec2{X: uc[0], Y: uc[1]},
	)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mmnlSubmesh) addQuad(a, b, c, d [3]float64) {
	n, ok := mmnlNorm3(mmnlCross3(mmnlSub3(b, a), mmnlSub3(c, a)))
	if !ok {
		n, ok = mmnlNorm3(mmnlCross3(mmnlSub3(c, a), mmnlSub3(d, a)))
		if !ok {
			return
		}
	}
	base := uint32(len(m.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	m.normals = append(m.normals, nv, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mmnlAddBox(m *mmnlSubmesh, center, size [3]float64, rotY, rotX, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	local := [8][3]float64{
		{-hx, -hy, -hz}, // 0
		{+hx, -hy, -hz}, // 1
		{+hx, +hy, -hz}, // 2
		{-hx, +hy, -hz}, // 3
		{-hx, -hy, +hz}, // 4
		{+hx, -hy, +hz}, // 5
		{+hx, +hy, +hz}, // 6
		{-hx, +hy, +hz}, // 7
	}
	var p [8][3]float64
	for i, v := range local {
		r := mmnlRotateEuler(v, rotY, rotX, rotZ)
		p[i] = [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	// Outward-facing CCW quads.
	m.addQuad(p[4], p[5], p[6], p[7]) // +Z
	m.addQuad(p[1], p[0], p[3], p[2]) // -Z
	m.addQuad(p[5], p[1], p[2], p[6]) // +X
	m.addQuad(p[0], p[4], p[7], p[3]) // -X
	m.addQuad(p[7], p[6], p[2], p[3]) // +Y
	m.addQuad(p[0], p[1], p[5], p[4]) // -Y
}

func mmnlAddTaperedPrism(m *mmnlSubmesh, cx, cz, y0, y1, rBotX, rBotZ, rTopX, rTopZ float64, sides int, twist0, twist1 float64, rng *mmnlRNG, jitter float64) {
	if sides < 3 || y1 <= y0+1e-6 {
		return
	}
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		f := float64(i) / float64(sides)
		a0 := f*2*math.Pi + twist0
		a1 := f*2*math.Pi + twist1
		jb, jt := 0.0, 0.0
		if rng != nil && jitter > 0 {
			jb = rng.rangeF(-jitter, jitter)
			jt = rng.rangeF(-jitter, jitter)
		}
		bot[i] = mmnlV3(cx+math.Cos(a0)*(rBotX+jb), y0, cz+math.Sin(a0)*(rBotZ+jb))
		top[i] = mmnlV3(cx+math.Cos(a1)*(rTopX+jt), y1, cz+math.Sin(a1)*(rTopZ+jt))
	}

	// Side faces (outward CCW when viewed from outside: +Y up, angles increasing from +X toward +Z).
	// Note: in right-handed Y-up, (cos a, 0, sin a) goes clockwise from +Y, so i+1 -> i is outward CCW.
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		m.addQuad(bot[ni], bot[i], top[i], top[ni])
	}

	// Top cap (+Y normal).
	topCenter := mmnlV3(cx, y1, cz)
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		m.addTri(topCenter, top[ni], top[i], [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 1})
	}
	// Bottom cap (-Y normal).
	botCenter := mmnlV3(cx, y0, cz)
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		m.addTri(botCenter, bot[i], bot[ni], [2]float32{0.5, 0.5}, [2]float32{0, 1}, [2]float32{1, 0})
	}
}

func mmnlAddCraterRing(m *mmnlSubmesh, cx, cz, y0, y1, rInner, rOuter float64, segs int, rng *mmnlRNG, rimJitter float64) {
	if segs < 6 || rOuter <= rInner+1e-6 || y1 <= y0+1e-6 {
		return
	}
	inBot := make([][3]float64, segs)
	inTop := make([][3]float64, segs)
	outBot := make([][3]float64, segs)
	outTop := make([][3]float64, segs)

	for i := 0; i < segs; i++ {
		a := (float64(i) / float64(segs)) * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		dy := 0.0
		dr := 0.0
		if rng != nil && rimJitter > 0 {
			dy = rng.rangeF(-rimJitter, rimJitter)
			dr = rng.rangeF(-rimJitter*0.5, rimJitter*0.5)
		}
		topY := math.Max(y0+1e-3, y1+dy)
		ri := math.Max(1e-3, rInner+dr*0.5)
		ro := math.Max(ri+1e-3, rOuter+dr)
		inBot[i] = mmnlV3(cx+ca*ri, y0, cz+sa*ri)
		inTop[i] = mmnlV3(cx+ca*ri, topY, cz+sa*ri)
		outBot[i] = mmnlV3(cx+ca*ro, y0, cz+sa*ro)
		outTop[i] = mmnlV3(cx+ca*ro, topY, cz+sa*ro)
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addQuad(outBot[ni], outBot[i], outTop[i], outTop[ni]) // outer wall
		m.addQuad(inBot[i], inBot[ni], inTop[ni], inTop[i])     // inner wall
		m.addQuad(inTop[ni], outTop[ni], outTop[i], inTop[i])   // top rim
		m.addQuad(outBot[ni], inBot[ni], inBot[i], outBot[i])   // bottom face
	}
}

func mmnlAddRockShard(m *mmnlSubmesh, center [3]float64, rx, ry, rz, rotY, rotX, rotZ float64, rng *mmnlRNG) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	sides := 6
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		a := (float64(i) / float64(sides)) * 2 * math.Pi
		scale := 1.0
		dy := 0.0
		if rng != nil {
			scale = rng.rangeF(0.72, 1.18)
			dy = rng.rangeF(-0.22, 0.22) * ry
		}
		v := mmnlRotateEuler(mmnlV3(math.Cos(a)*rx*scale, dy, math.Sin(a)*rz*scale), rotY, rotX, rotZ)
		ring[i] = mmnlV3(center[0]+v[0], center[1]+v[1], center[2]+v[2])
	}
	topLocal := mmnlRotateEuler(mmnlV3(0, ry, 0), rotY, rotX, rotZ)
	botLocal := mmnlRotateEuler(mmnlV3(0, -ry, 0), rotY, rotX, rotZ)
	top := mmnlV3(center[0]+topLocal[0], center[1]+topLocal[1], center[2]+topLocal[2])
	bot := mmnlV3(center[0]+botLocal[0], center[1]+botLocal[1], center[2]+botLocal[2])

	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		m.addTri(ring[ni], ring[i], top, [2]float32{0, 0}, [2]float32{1, 0}, [2]float32{0.5, 1})
		m.addTri(ring[i], ring[ni], bot, [2]float32{0, 0}, [2]float32{1, 0}, [2]float32{0.5, 1})
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Utilities
// ---------------------------------------------------------------------------

type mmnlRNG struct {
	state uint64
}

func mmnlNewRNG(seed int64) *mmnlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mmnlRNG{state: s}
}

func (r *mmnlRNG) nextUint64() uint64 {
	// SplitMix64 for deterministic cross-platform sequence.
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmnlRNG) nextFloat64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mmnlRNG) rangeF(lo, hi float64) float64 {
	return lo + r.nextFloat64()*(hi-lo)
}

func mmnlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmnlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mmnlMustParseHexLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	toLin := func(c uint64) float64 {
		v := float64(c) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return [3]float64{toLin(r), toLin(g), toLin(b)}
}

func mmnlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmonolith-*.tmp")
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
