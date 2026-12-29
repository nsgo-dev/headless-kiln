package meshdi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdpcDefaultPreset = "museum"
	mdpcDefaultScale  = 1.0
	mdpcDefaultLit    = true
	mdpcDefaultSeed   = int64(1)
	mdpcMinScale      = 0.05
	mdpcMaxScale      = 25.0
)

var MeshdisplaycaseCommand = &clikit.Command{
	Name:    "meshdisplaycase",
	Summary: "Generate procedural museum, jewelry, trophy, bakery, broken heist, and sci-fi display case GLBs",
	Define:  mdpcDefine,
}

type mdpcOptions struct {
	Preset   string
	Scale    float64
	Lit      bool
	Artifact string
	Finish   string
	Seed     int64
}

type mdpcReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Artifact  string     `json:"artifact"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdpcResult struct {
	clikit.Result
	mdpcReport
}

func mdpcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		lit      bool
		artifact string
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdpcDefaultPreset, "display case `style`: museum, jewelry, trophy, bakery, broken, or scifi")
	fs.Float64Var(&scale, "scale", mdpcDefaultScale, "uniform scale `factor` (0.05..25)")
	fs.BoolVar(&lit, "lit", mdpcDefaultLit, "include interior spotlight, LED strip, alarm laser, or holographic emitter")
	fs.StringVar(&artifact, "artifact", "", "optional exhibit `artifact` override: diamond, crown, vase, trophies, or pastries")
	fs.StringVar(&finish, "finish", "", "optional pedestal/frame `finish` override: marble, walnut, brass, steel, or scifi")
	fs.Int64Var(&seed, "seed", mdpcDefaultSeed, "deterministic PRNG `seed` for shard, trophy, and pastry placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh displaycase takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh displaycase needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "museum", "jewelry", "trophy", "bakery", "broken", "scifi":
		default:
			return clikit.Usagef("-style must be museum, jewelry, trophy, bakery, broken, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mdpcMinScale || scale > mdpcMaxScale {
			return clikit.Usagef("-scale must be in [%.2f, %.2f], got %v", mdpcMinScale, mdpcMaxScale, scale)
		}

		artifact = strings.ToLower(strings.TrimSpace(artifact))
		if artifact != "" {
			switch artifact {
			case "diamond", "crown", "vase", "trophies", "pastries":
			default:
				return clikit.Usagef("-artifact must be diamond, crown, vase, trophies, or pastries, got %q", artifact)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "marble", "walnut", "brass", "steel", "scifi":
			default:
				return clikit.Usagef("-finish must be marble, walnut, brass, steel, or scifi, got %q", finish)
			}
		}

		opts := mdpcOptions{
			Preset:   preset,
			Scale:    scale,
			Lit:      lit,
			Artifact: artifact,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mdpcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdpcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdisplaycase"},
			mdpcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, artifact=%s, lit=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Artifact, rep.Lit, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Config resolution and scene export
// -----------------------------------------------------------------------------

type mdpcResolvedConfig struct {
	preset   string
	artifact string
	finish   string
	scale    float64
	lit      bool
	seed     int64
}

func mdpcResolveConfig(opts mdpcOptions) (mdpcResolvedConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdpcDefaultPreset
	}
	switch preset {
	case "museum", "jewelry", "trophy", "bakery", "broken", "scifi":
	default:
		return mdpcResolvedConfig{}, fmt.Errorf("gen mesh displaycase: unknown style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mdpcDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mdpcMinScale || scale > mdpcMaxScale {
		return mdpcResolvedConfig{}, fmt.Errorf("gen mesh displaycase: invalid scale %v", scale)
	}

	artifact := strings.ToLower(strings.TrimSpace(opts.Artifact))
	if artifact == "" {
		switch preset {
		case "museum":
			artifact = "crown"
		case "jewelry":
			artifact = "diamond"
		case "trophy":
			artifact = "trophies"
		case "bakery":
			artifact = "pastries"
		case "broken":
			artifact = "none"
		case "scifi":
			artifact = "diamond"
		}
	} else {
		switch artifact {
		case "diamond", "crown", "vase", "trophies", "pastries":
		default:
			return mdpcResolvedConfig{}, fmt.Errorf("gen mesh displaycase: unknown artifact %q", artifact)
		}
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		switch preset {
		case "museum", "broken":
			finish = "marble"
		case "jewelry":
			finish = "brass"
		case "trophy":
			finish = "walnut"
		case "bakery":
			finish = "steel"
		case "scifi":
			finish = "scifi"
		}
	} else {
		switch finish {
		case "marble", "walnut", "brass", "steel", "scifi":
		default:
			return mdpcResolvedConfig{}, fmt.Errorf("gen mesh displaycase: unknown finish %q", finish)
		}
	}

	return mdpcResolvedConfig{
		preset:   preset,
		artifact: artifact,
		finish:   finish,
		scale:    scale,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

func mdpcWriteGLB(outPath string, opts mdpcOptions) (mdpcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdpcReport{}, errors.New("gen mesh displaycase: output path is required")
	}
	built, rep, err := mdpcBuild(opts)
	if err != nil {
		return mdpcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdpcReport{}, fmt.Errorf("gen mesh displaycase: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdpcReport{}, fmt.Errorf("gen mesh displaycase: mkdir: %w", err)
	}
	if err := mdpcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdpcReport{}, fmt.Errorf("gen mesh displaycase: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdpcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdisplaycase-*.tmp")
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

// -----------------------------------------------------------------------------
// Mesh builder and material assembly
// -----------------------------------------------------------------------------

type mdpcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdpcBuilder struct {
	pedestal *mdpcSubmesh
	glass    *mdpcSubmesh
	velvet   *mdpcSubmesh
	artifact *mdpcSubmesh
	trim     *mdpcSubmesh
	light    *mdpcSubmesh
	rng      *rand.Rand
}

func mdpcNewBuilder(seed int64) *mdpcBuilder {
	return &mdpcBuilder{
		pedestal: &mdpcSubmesh{},
		glass:    &mdpcSubmesh{},
		velvet:   &mdpcSubmesh{},
		artifact: &mdpcSubmesh{},
		trim:     &mdpcSubmesh{},
		light:    &mdpcSubmesh{},
		rng:      rand.New(rand.NewSource(seed ^ 0x5d15c45e)),
	}
}

func (b *mdpcBuilder) allSubmeshes() []*mdpcSubmesh {
	return []*mdpcSubmesh{b.pedestal, b.glass, b.velvet, b.artifact, b.trim, b.light}
}

func mdpcBuild(opts mdpcOptions) (*scenemodel.Built, mdpcReport, error) {
	cfg, err := mdpcResolveConfig(opts)
	if err != nil {
		return nil, mdpcReport{}, err
	}

	b := mdpcNewBuilder(cfg.seed)
	switch cfg.preset {
	case "museum":
		b.buildMuseum(cfg)
	case "jewelry":
		b.buildJewelry(cfg)
	case "trophy":
		b.buildTrophy(cfg)
	case "bakery":
		b.buildBakery(cfg)
	case "broken":
		b.buildBroken(cfg)
	case "scifi":
		b.buildSciFi(cfg)
	}

	// Ground strictly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		for _, sub := range b.allSubmeshes() {
			sub.translateY(-minY)
			if cfg.scale != 1.0 {
				sub.scaleUniform(cfg.scale)
			}
		}
	}

	type mdpcSlot struct {
		sub *mdpcSubmesh
		mat scenemodel.Material
	}
	slots := []mdpcSlot{
		{sub: b.pedestal, mat: mdpcPedestalMaterial(cfg.finish)},
		{sub: b.glass, mat: mdpcGlassMaterial(cfg.preset)},
		{sub: b.velvet, mat: mdpcVelvetMaterial(cfg.preset)},
		{sub: b.artifact, mat: mdpcArtifactMaterial(cfg.artifact)},
		{sub: b.trim, mat: mdpcTrimMaterial(cfg.preset, cfg.finish)},
		{sub: b.light, mat: mdpcLightMaterial(cfg.preset)},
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
	node := scene3d.NewNode("displaycase")
	if err := root.AddChild(node); err != nil {
		return nil, mdpcReport{}, fmt.Errorf("gen mesh displaycase: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"displaycase": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "displaycase",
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

	rep := mdpcReport{
		Preset:    cfg.preset,
		Artifact:  cfg.artifact,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdpcCleanVec3(bMin),
		BoundsMax: mdpcCleanVec3(bMax),
	}
	return built, rep, nil
}

// -----------------------------------------------------------------------------
// PBR material definitions
// -----------------------------------------------------------------------------

func mdpcPedestalMaterial(finish string) scenemodel.Material {
	switch finish {
	case "walnut":
		return scenemodel.Material{
			Name:      "displaycase_pedestal_walnut",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.065, Z: 0.036, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "brass":
		return scenemodel.Material{
			Name:      "displaycase_pedestal_brass",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.16, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "steel":
		return scenemodel.Material{
			Name:      "displaycase_pedestal_steel",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.86,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "scifi":
		return scenemodel.Material{
			Name:      "displaycase_pedestal_titanium",
			BaseColor: math3d.Vec4{X: 0.065, Y: 0.078, Z: 0.105, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.78,
			AlphaMode: render3d.AlphaOpaque,
		}
	default: // marble
		return scenemodel.Material{
			Name:      "displaycase_pedestal_marble",
			BaseColor: math3d.Vec4{X: 0.042, Y: 0.046, Z: 0.055, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
}

func mdpcGlassMaterial(preset string) scenemodel.Material {
	if preset == "scifi" {
		return scenemodel.Material{
			Name:        "displaycase_holo_field",
			BaseColor:   math3d.Vec4{X: 0.18, Y: 0.82, Z: 0.98, W: 0.24},
			Roughness:   0.08,
			Metallic:    0.05,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
			Emissive:    math3d.Vec3{X: 0.08, Y: 0.42, Z: 0.56},
		}
	}
	return scenemodel.Material{
		Name:        "displaycase_glass",
		BaseColor:   math3d.Vec4{X: 0.76, Y: 0.89, Z: 0.94, W: 0.26},
		Roughness:   0.06,
		Metallic:    0.08,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
}

func mdpcVelvetMaterial(preset string) scenemodel.Material {
	switch preset {
	case "jewelry":
		return scenemodel.Material{
			Name:      "displaycase_velvet_navy",
			BaseColor: math3d.Vec4{X: 0.032, Y: 0.062, Z: 0.16, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "trophy":
		return scenemodel.Material{
			Name:      "displaycase_velvet_emerald",
			BaseColor: math3d.Vec4{X: 0.038, Y: 0.12, Z: 0.068, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "bakery":
		return scenemodel.Material{
			Name:      "displaycase_liner_parchment",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.72, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "scifi":
		return scenemodel.Material{
			Name:      "displaycase_pad_carbon",
			BaseColor: math3d.Vec4{X: 0.03, Y: 0.04, Z: 0.06, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.22,
			AlphaMode: render3d.AlphaOpaque,
		}
	default: // museum, broken
		return scenemodel.Material{
			Name:      "displaycase_velvet_crimson",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.025, Z: 0.045, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
}

func mdpcArtifactMaterial(artifact string) scenemodel.Material {
	switch artifact {
	case "diamond":
		return scenemodel.Material{
			Name:      "displaycase_artifact_diamond",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.92, Z: 1.0, W: 1.0},
			Roughness: 0.06,
			Metallic:  0.18,
			AlphaMode: render3d.AlphaOpaque,
			Emissive:  math3d.Vec3{X: 0.06, Y: 0.10, Z: 0.14},
		}
	case "vase":
		return scenemodel.Material{
			Name:      "displaycase_artifact_porcelain",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.84, Z: 0.94, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		}
	case "pastries":
		return scenemodel.Material{
			Name:      "displaycase_artifact_pastry",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.36, Z: 0.12, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		}
	default: // crown, trophies
		return scenemodel.Material{
			Name:      "displaycase_artifact_gold",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.18, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.94,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
}

func mdpcTrimMaterial(preset, finish string) scenemodel.Material {
	if preset == "bakery" || preset == "scifi" || finish == "steel" {
		return scenemodel.Material{
			Name:      "displaycase_trim_chrome",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.78, Z: 0.82, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.92,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
	return scenemodel.Material{
		Name:      "displaycase_trim_brass",
		BaseColor: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.22, W: 1.0},
		Roughness: 0.24,
		Metallic:  0.90,
		AlphaMode: render3d.AlphaOpaque,
	}
}

func mdpcLightMaterial(preset string) scenemodel.Material {
	switch preset {
	case "broken":
		return scenemodel.Material{
			Name:      "displaycase_light_alarm",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.10, Z: 0.08, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
			Emissive:  math3d.Vec3{X: 2.8, Y: 0.22, Z: 0.16},
		}
	case "scifi":
		return scenemodel.Material{
			Name:      "displaycase_light_holo",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.88, Z: 1.0, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
			Emissive:  math3d.Vec3{X: 0.36, Y: 2.1, Z: 2.7},
		}
	default:
		return scenemodel.Material{
			Name:      "displaycase_light_warm",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.80, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
			Emissive:  math3d.Vec3{X: 2.4, Y: 2.05, Z: 1.45},
		}
	}
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func (b *mdpcBuilder) buildMuseum(cfg mdpcResolvedConfig) {
	// Classic stepped pedestal: plinth -> recessed toe -> main shaft -> reveal -> top collar.
	b.pedestal.addBox(0, 0.03, 0, 0.78, 0.06, 0.78)
	b.pedestal.addBox(0, 0.09, 0, 0.70, 0.06, 0.70)
	b.pedestal.addBox(0, 0.52, 0, 0.64, 0.80, 0.64)
	b.pedestal.addBox(0, 0.935, 0, 0.60, 0.03, 0.60)
	b.pedestal.addBox(0, 0.975, 0, 0.72, 0.05, 0.72)

	// Brass collar inlay and angled museum info plaque on front face (+Z).
	b.trim.addBox(0, 0.935, 0, 0.615, 0.016, 0.615)
	b.addMuseumPlaque(0, 0.76, 0.322)

	// Velvet cushion on deck (y = 1.00 .. 1.06).
	b.addVelvetCushion(0, 1.00, 0, 0.34, 0.055, 0.34, 0, 0)

	// Exhibit centerpiece.
	b.placeExhibit(cfg.artifact, 0, 1.055, 0, 1.0)

	// 5-sided crystal-clear glass cube vitrine hood (y = 1.00 .. 1.68).
	const (
		hoodW = 0.66
		hoodD = 0.66
		hoodB = 1.00
		hoodH = 0.68
		paneT = 0.010
	)
	hoodMidY := hoodB + hoodH*0.5
	b.glass.addBox(0, hoodMidY, hoodD*0.5-paneT*0.5, hoodW, hoodH, paneT)
	b.glass.addBox(0, hoodMidY, -hoodD*0.5+paneT*0.5, hoodW, hoodH, paneT)
	b.glass.addBox(-hoodW*0.5+paneT*0.5, hoodMidY, 0, paneT, hoodH, hoodD-paneT*2)
	b.glass.addBox(hoodW*0.5-paneT*0.5, hoodMidY, 0, paneT, hoodH, hoodD-paneT*2)
	b.glass.addBox(0, hoodB+hoodH-paneT*0.5, 0, hoodW, paneT, hoodD)

	// Slim brass/chrome corner trim stiles and base channel around glass hood.
	stile := 0.014
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBox(sx*(hoodW*0.5), hoodMidY, sz*(hoodD*0.5), stile, hoodH, stile)
		}
	}
	b.trim.addBox(0, hoodB+0.008, hoodD*0.5, hoodW+stile, 0.016, stile)
	b.trim.addBox(0, hoodB+0.008, -hoodD*0.5, hoodW+stile, 0.016, stile)
	b.trim.addBox(-hoodW*0.5, hoodB+0.008, 0, stile, 0.016, hoodD+stile)
	b.trim.addBox(hoodW*0.5, hoodB+0.008, 0, stile, 0.016, hoodD+stile)

	// Top lighting canopy cap and recessed downlights.
	if cfg.lit {
		capY := hoodB + hoodH
		b.pedestal.addBox(0, capY+0.025, 0, hoodW+0.03, 0.05, hoodD+0.03)
		b.trim.addBox(0, capY+0.004, 0, hoodW+0.036, 0.008, hoodD+0.036)
		for _, sx := range []float64{-0.18, 0.18} {
			for _, sz := range []float64{-0.18, 0.18} {
				b.trim.addCylinder(sx, capY-0.003, sz, 0.042, 0.042, 0.010, 12)
				b.light.addCylinder(sx, capY-0.006, sz, 0.032, 0.032, 0.006, 12)
			}
		}
	}
}

func (b *mdpcBuilder) buildJewelry(cfg mdpcResolvedConfig) {
	const (
		w = 1.50
		d = 0.64
	)
	// Four tapered legs with brass foot caps (y = 0 .. 0.16).
	for _, sx := range []float64{-w*0.5 + 0.07, w*0.5 - 0.07} {
		for _, sz := range []float64{-d*0.5 + 0.07, d*0.5 - 0.07} {
			b.trim.addBox(sx, 0.025, sz, 0.052, 0.05, 0.052)
			b.pedestal.addBox(sx, 0.105, sz, 0.046, 0.11, 0.046)
		}
	}

	// Lower retail counter body with recessed drawer panels (y = 0.16 .. 0.64).
	b.pedestal.addBox(0, 0.40, 0, w, 0.48, d)
	// Decorative brass horizontal molding bands & front/back pulls.
	b.trim.addBox(0, 0.175, 0, w+0.012, 0.018, d+0.012)
	b.trim.addBox(0, 0.632, 0, w+0.016, 0.020, d+0.016)
	for _, sx := range []float64{-0.36, 0.36} {
		b.trim.addBox(sx, 0.40, -d*0.5-0.014, 0.16, 0.014, 0.016)
		b.trim.addBox(sx, 0.40, d*0.5+0.006, 0.56, 0.30, 0.008)
	}

	// Velvet interior display deck (y = 0.64 .. 0.665).
	b.velvet.addBox(0, 0.652, 0, w-0.05, 0.025, d-0.05)

	// Stepped velvet risers, 2 sculpted necklace busts, and 3 angled ring stands.
	b.velvet.addBox(0, 0.685, -0.06, 0.42, 0.04, 0.24)
	for _, sx := range []float64{-0.44, 0.44} {
		b.addJewelryBust(sx, 0.665, -0.05)
	}
	for _, sx := range []float64{-0.22, 0.0, 0.22} {
		b.velvet.addBox(sx, 0.682, 0.15, 0.075, 0.035, 0.075)
		b.velvet.addCylinder(sx, 0.715, 0.15, 0.022, 0.008, 0.038, 10)
	}

	// Artifacts on central riser and stands.
	if cfg.artifact == "diamond" {
		b.addDiamond(0, 0.705, -0.06, 0.095)
		for _, sx := range []float64{-0.22, 0.0, 0.22} {
			b.addDiamond(sx, 0.734, 0.15, 0.036)
		}
		for _, sx := range []float64{-0.44, 0.44} {
			// Necklace pendant chain + gem on each bust.
			b.addDiamond(sx, 0.76, 0.005, 0.032)
		}
	} else {
		b.placeExhibit(cfg.artifact, 0, 0.705, -0.06, 0.72)
		for _, sx := range []float64{-0.44, 0.44} {
			b.placeExhibit(cfg.artifact, sx, 0.84, -0.05, 0.36)
		}
	}

	// Upper glass showcase hood (y = 0.64 .. 1.05).
	const (
		glassB = 0.64
		glassH = 0.41
		paneT  = 0.009
	)
	gMidY := glassB + glassH*0.5
	b.glass.addBox(0, gMidY, d*0.5-paneT*0.5, w-0.02, glassH, paneT)
	b.glass.addBox(0, gMidY, -d*0.5+paneT*0.5, w-0.02, glassH, paneT)
	b.glass.addBox(-w*0.5+paneT*0.5+0.01, gMidY, 0, paneT, glassH, d-paneT*2)
	b.glass.addBox(w*0.5-paneT*0.5-0.01, gMidY, 0, paneT, glassH, d-paneT*2)
	b.glass.addBox(0, glassB+glassH-paneT*0.5, 0, w-0.02, paneT, d)

	// Brushed brass corner posts and top perimeter frame rails.
	post := 0.016
	for _, sx := range []float64{-w*0.5 + 0.01, w*0.5 - 0.01} {
		for _, sz := range []float64{-d*0.5 + 0.005, d*0.5 - 0.005} {
			b.trim.addBox(sx, gMidY, sz, post, glassH, post)
		}
	}
	b.trim.addBox(0, glassB+glassH, d*0.5-0.005, w, post, post)
	b.trim.addBox(0, glassB+glassH, -d*0.5+0.005, w, post, post)
	b.trim.addBox(-w*0.5+0.01, glassB+glassH, 0, post, post, d)
	b.trim.addBox(w*0.5-0.01, glassB+glassH, 0, post, post, d)

	// Interior spotlight rail along upper front edge.
	if cfg.lit {
		railY := glassB + glassH - 0.026
		railZ := d*0.5 - 0.042
		b.trim.addBox(0, railY, railZ, w-0.08, 0.014, 0.014)
		for _, sx := range []float64{-0.52, -0.18, 0.18, 0.52} {
			b.trim.addCylinder(sx, railY-0.016, railZ, 0.018, 0.014, 0.024, 10)
			b.light.addCylinder(sx, railY-0.029, railZ, 0.014, 0.014, 0.006, 10)
		}
	}
}

func (b *mdpcBuilder) buildTrophy(cfg mdpcResolvedConfig) {
	const (
		w = 1.12
		d = 0.44
	)
	// Molded plinth base (y = 0 .. 0.14).
	b.pedestal.addBox(0, 0.035, 0, w+0.06, 0.07, d+0.05)
	b.pedestal.addBox(0, 0.105, 0, w+0.02, 0.07, d+0.02)

	// Lower closed storage cabinet (y = 0.14 .. 0.52) with twin door panels and brass handles.
	b.pedestal.addBox(0, 0.33, 0, w, 0.38, d)
	for _, sx := range []float64{-0.26, 0.26} {
		b.pedestal.addBox(sx, 0.33, d*0.5+0.008, 0.46, 0.28, 0.016)
		b.trim.addCylinder(sx*0.22, 0.36, d*0.5+0.026, 0.012, 0.012, 0.020, 10)
	}
	b.pedestal.addBox(0, 0.535, 0, w+0.03, 0.03, d+0.03)

	// Upper showcase cabinet frame (y = 0.55 .. 1.94): solid back, 4 corner stiles, crown cornice.
	const (
		cabB = 0.55
		cabH = 1.39
	)
	cabMidY := cabB + cabH*0.5
	b.pedestal.addBox(0, cabMidY, -d*0.5+0.018, w, cabH, 0.036)
	// Velvet showcase backing panel inside the cabinet.
	b.velvet.addBox(0, cabMidY, -d*0.5+0.042, w-0.09, cabH-0.04, 0.012)
	b.velvet.addBox(0, cabB+0.008, 0.01, w-0.09, 0.016, d-0.08)

	// 4 vertical mullions + central front glass door divider.
	stileW := 0.045
	for _, sx := range []float64{-w*0.5 + stileW*0.5, w*0.5 - stileW*0.5} {
		for _, sz := range []float64{-d*0.5 + stileW*0.5, d*0.5 - stileW*0.5} {
			b.pedestal.addBox(sx, cabMidY, sz, stileW, cabH, stileW)
		}
	}
	// Stepped crown cornice (y = 1.94 .. 2.06).
	b.pedestal.addBox(0, 1.965, 0, w+0.04, 0.05, d+0.04)
	b.pedestal.addBox(0, 2.025, 0, w+0.10, 0.07, d+0.08)
	b.trim.addBox(0, 1.94, d*0.5+0.005, w+0.02, 0.012, 0.010)

	// Glass side panels and twin front glass doors with brass lock & pulls.
	paneT := 0.008
	b.glass.addBox(-w*0.5+0.022, cabMidY, 0, paneT, cabH-0.04, d-0.09)
	b.glass.addBox(w*0.5-0.022, cabMidY, 0, paneT, cabH-0.04, d-0.09)
	b.glass.addBox(-w*0.24, cabMidY, d*0.5-0.018, w*0.44, cabH-0.04, paneT)
	b.glass.addBox(w*0.24, cabMidY, d*0.5-0.018, w*0.44, cabH-0.04, paneT)
	b.trim.addBox(0, cabMidY, d*0.5-0.012, 0.012, cabH-0.04, 0.016)
	b.trim.addBox(-0.024, 1.20, d*0.5+0.004, 0.012, 0.09, 0.014)
	b.trim.addBox(0.024, 1.20, d*0.5+0.004, 0.012, 0.09, 0.014)

	// 3 glass shelves + brass shelf brackets.
	shelfYs := []float64{0.90, 1.25, 1.60}
	for _, sy := range shelfYs {
		b.glass.addBox(0, sy, 0.005, w-0.095, 0.012, d-0.095)
		for _, sx := range []float64{-w*0.5 + 0.052, w*0.5 - 0.052} {
			for _, sz := range []float64{-0.11, 0.11} {
				b.trim.addBox(sx, sy-0.012, sz, 0.014, 0.012, 0.018)
			}
		}
	}

	// Populate base deck and 3 glass shelves with trophies/plaques/medals or custom artifact.
	deckYs := []float64{cabB + 0.016, 0.906, 1.256, 1.606}
	for lvl, sy := range deckYs {
		if cfg.artifact == "trophies" {
			xs := []float64{-0.33, 0.0, 0.33}
			for i, sx := range xs {
				jitterX := (b.rng.Float64() - 0.5) * 0.02
				switch (lvl + i) % 3 {
				case 0:
					b.addTrophyCup(sx+jitterX, sy, 0.01, 0.85+0.12*float64(lvl%2))
				case 1:
					b.addAwardPlaque(sx+jitterX, sy, -0.02)
				default:
					b.addMedalStand(sx+jitterX, sy, 0.02)
				}
			}
		} else {
			for _, sx := range []float64{-0.30, 0.0, 0.30} {
				b.placeExhibit(cfg.artifact, sx, sy, 0.01, 0.52)
			}
		}
	}

	// Recessed crown LED strip & 2 top spotlights.
	if cfg.lit {
		b.trim.addBox(0, 1.932, 0.02, w-0.16, 0.012, 0.035)
		b.light.addBox(0, 1.924, 0.02, w-0.20, 0.008, 0.022)
		for _, sx := range []float64{-0.28, 0.28} {
			b.light.addCylinder(sx, 1.926, -0.05, 0.032, 0.032, 0.006, 12)
		}
	}
}

func (b *mdpcBuilder) buildBakery(cfg mdpcResolvedConfig) {
	const (
		w = 1.36
		d = 0.78
	)
	// Four stainless leveling feet (y = 0 .. 0.05).
	for _, sx := range []float64{-w*0.5 + 0.08, w*0.5 - 0.08} {
		for _, sz := range []float64{-d*0.5 + 0.08, d*0.5 - 0.08} {
			b.trim.addCylinder(sx, 0.025, sz, 0.028, 0.022, 0.05, 10)
		}
	}

	// Refrigerated stainless lower compressor housing (y = 0.05 .. 0.56).
	b.pedestal.addBox(0, 0.305, 0, w, 0.51, d)
	// Front louvered ventilation slats + chrome bumper rail.
	for i := 0; i < 6; i++ {
		sy := 0.13 + float64(i)*0.042
		b.trim.addBox(0, sy, d*0.5+0.008, w-0.18, 0.014, 0.014)
	}
	b.trim.addBox(0, 0.50, d*0.5+0.024, w+0.02, 0.022, 0.024)

	// Chilled bottom deck liner (y = 0.56 .. 0.585).
	b.velvet.addBox(0, 0.572, -0.02, w-0.08, 0.024, d-0.12)

	// Two tiered glass-and-steel display shelves (y = 0.78, y = 1.00).
	shelfSpecs := []struct {
		y, z, depth float64
	}{
		{y: 0.78, z: -0.06, depth: 0.48},
		{y: 1.00, z: -0.12, depth: 0.36},
	}
	for _, sh := range shelfSpecs {
		b.glass.addBox(0, sh.y, sh.z, w-0.08, 0.010, sh.depth)
		b.trim.addBox(0, sh.y-0.008, sh.z+sh.depth*0.5-0.01, w-0.08, 0.014, 0.014)
		for _, sx := range []float64{-w*0.5 + 0.06, w*0.5 - 0.06} {
			b.trim.addBox(sx, sh.y-0.015, sh.z, 0.018, 0.022, sh.depth)
		}
		if cfg.lit {
			b.light.addBox(0, sh.y-0.014, sh.z+sh.depth*0.35, w-0.16, 0.007, 0.012)
		}
	}

	// Curved front glass canopy (y = 0.56 .. 1.26) built as a smooth segmented arc.
	const (
		arcSegs  = 12
		arcR     = 0.44
		arcCY    = 0.82
		arcCZ    = d*0.5 - arcR
		glassT   = 0.010
		topFlatZ = -0.06
	)
	// Lower vertical glass skirt from y=0.56 to y=0.82 at front z=d/2.
	b.glass.addBox(0, 0.69, d*0.5-glassT*0.5, w-0.02, 0.26, glassT)
	// Curved quarter-arc from angle 0 (front, z=d/2, y=0.82) to pi/2 (top, z=arcCZ, y=1.26).
	for i := 0; i < arcSegs; i++ {
		a0 := float64(i) * (math.Pi * 0.5) / float64(arcSegs)
		a1 := float64(i+1) * (math.Pi * 0.5) / float64(arcSegs)
		b.glass.addCurvedGlassSegment(w-0.02, arcCY, arcCZ, arcR, glassT, a0, a1)
	}
	// Flat top glass service deck from z=arcCZ back to z=-d/2.
	topDepth := arcCZ - (-d * 0.5)
	if topDepth > 0.02 {
		b.glass.addBox(0, arcCY+arcR-glassT*0.5, -d*0.5+topDepth*0.5, w-0.02, glassT, topDepth)
	}
	// Side glass cheeks & rear service stiles.
	for _, sx := range []float64{-w*0.5 + 0.014, w*0.5 - 0.014} {
		b.glass.addBox(sx, 0.90, -0.04, glassT, 0.68, d-0.12)
		b.trim.addBox(sx, 0.91, -d*0.5+0.02, 0.028, 0.70, 0.036)
	}
	// Top stainless header bar.
	b.trim.addBox(0, arcCY+arcR+0.008, topFlatZ-0.16, w, 0.024, 0.04)
	if cfg.lit {
		b.light.addBox(0, arcCY+arcR-0.014, topFlatZ-0.12, w-0.14, 0.010, 0.020)
	}

	// Stock shelves with pastries (croissants, cakes, tarts) or custom artifact.
	trayYs := []struct {
		y, z float64
	}{
		{y: 0.585, z: 0.05},
		{y: 0.786, z: -0.05},
		{y: 1.006, z: -0.12},
	}
	for row, tr := range trayYs {
		xs := []float64{-0.44, -0.15, 0.15, 0.44}
		for col, sx := range xs {
			jx := (b.rng.Float64() - 0.5) * 0.02
			jz := (b.rng.Float64() - 0.5) * 0.02
			if cfg.artifact == "pastries" {
				switch (row + col) % 3 {
				case 0:
					b.addCroissant(sx+jx, tr.y, tr.z+jz)
				case 1:
					b.addLayeredCake(sx+jx, tr.y, tr.z+jz)
				default:
					b.addFruitTart(sx+jx, tr.y, tr.z+jz)
				}
			} else {
				b.placeExhibit(cfg.artifact, sx+jx, tr.y, tr.z+jz, 0.42)
			}
		}
	}
}

func (b *mdpcBuilder) buildBroken(cfg mdpcResolvedConfig) {
	// Classic museum pedestal (same silhouette as museum preset).
	b.pedestal.addBox(0, 0.03, 0, 0.78, 0.06, 0.78)
	b.pedestal.addBox(0, 0.09, 0, 0.70, 0.06, 0.70)
	b.pedestal.addBox(0, 0.52, 0, 0.64, 0.80, 0.64)
	b.pedestal.addBox(0, 0.935, 0, 0.60, 0.03, 0.60)
	b.pedestal.addBox(0, 0.975, 0, 0.72, 0.05, 0.72)

	b.trim.addBox(0, 0.935, 0, 0.615, 0.016, 0.615)
	b.addMuseumPlaque(0, 0.76, 0.322)

	// Tilted / knocked-askew velvet cushion (stolen relic scene).
	tiltYaw := 0.32 + (b.rng.Float64()-0.5)*0.18
	tiltPitch := 0.14
	b.addVelvetCushion(0.06, 1.005, 0.04, 0.32, 0.055, 0.32, tiltYaw, tiltPitch)

	// Optional explicit artifact if user overrode -artifact on broken preset.
	if cfg.artifact != "none" {
		b.placeExhibit(cfg.artifact, -0.09, 1.01, -0.06, 0.85)
	}

	// Damaged base frame rails & bent corner posts.
	const (
		hoodW = 0.66
		hoodD = 0.66
		hoodB = 1.00
	)
	stile := 0.014
	b.trim.addBox(0, hoodB+0.008, hoodD*0.5, hoodW+stile, 0.016, stile)
	b.trim.addBox(0, hoodB+0.008, -hoodD*0.5, hoodW+stile, 0.016, stile)
	b.trim.addBox(-hoodW*0.5, hoodB+0.008, 0, stile, 0.016, hoodD+stile)
	b.trim.addBox(hoodW*0.5, hoodB+0.008, 0, stile, 0.016, hoodD+stile)
	postHeights := []float64{0.46, 0.34, 0.52, 0.28}
	idx := 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ph := postHeights[idx]
			idx++
			b.trim.addBox(sx*(hoodW*0.5), hoodB+ph*0.5, sz*(hoodD*0.5), stile, ph, stile)
		}
	}

	// Jagged broken glass wall stubs remaining along the 4 edges.
	b.addBrokenGlassWall(0, hoodB, hoodD*0.5-0.005, hoodW-0.02, 0.009, 0.26, true)
	b.addBrokenGlassWall(0, hoodB, -hoodD*0.5+0.005, hoodW-0.02, 0.009, 0.42, true)
	b.addBrokenGlassWall(-hoodW*0.5+0.005, hoodB, 0, hoodD-0.02, 0.009, 0.36, false)
	b.addBrokenGlassWall(hoodW*0.5-0.005, hoodB, 0, hoodD-0.02, 0.009, 0.22, false)

	// Scattered triangular glass shards on pedestal top and around floor (y = 0).
	for i := 0; i < 8; i++ {
		sx := (b.rng.Float64() - 0.5) * 0.54
		sz := (b.rng.Float64() - 0.5) * 0.54
		ang := b.rng.Float64() * 2 * math.Pi
		szShard := 0.04 + b.rng.Float64()*0.06
		b.addGlassShard(sx, hoodB+0.004, sz, szShard, ang)
	}
	for i := 0; i < 12; i++ {
		angPos := float64(i)*(2*math.Pi/12.0) + (b.rng.Float64()-0.5)*0.35
		rad := 0.48 + b.rng.Float64()*0.34
		sx := math.Cos(angPos) * rad
		sz := math.Sin(angPos) * rad
		ang := b.rng.Float64() * 2 * math.Pi
		szShard := 0.05 + b.rng.Float64()*0.08
		b.addGlassShard(sx, 0.004, sz, szShard, ang)
	}

	// Heist alarm red laser beams & pulsing corner LED beacon.
	if cfg.lit {
		// Corner alarm sensor housing + red LED dome.
		b.pedestal.addBox(hoodW*0.5-0.02, hoodB+0.03, hoodD*0.5-0.02, 0.05, 0.04, 0.05)
		b.light.addCylinder(hoodW*0.5-0.02, hoodB+0.058, hoodD*0.5-0.02, 0.016, 0.012, 0.022, 10)
		// Crisscrossed thin red laser beams across the broken vitrine space.
		b.light.addBeam(
			-hoodW*0.48, hoodB+0.26, -hoodD*0.48,
			hoodW*0.48, hoodB+0.42, hoodD*0.48,
			0.004,
		)
		b.light.addBeam(
			hoodW*0.48, hoodB+0.24, -hoodD*0.48,
			-hoodW*0.48, hoodB+0.44, hoodD*0.48,
			0.004,
		)
		b.light.addBeam(
			-hoodW*0.48, hoodB+0.18, hoodD*0.48,
			hoodW*0.48, hoodB+0.18, -hoodD*0.48,
			0.004,
		)
	}
}

func (b *mdpcBuilder) buildSciFi(cfg mdpcResolvedConfig) {
	// Octagonal tiered dark-titanium stasis base (y = 0 .. 0.18).
	b.pedestal.addCylinder(0, 0.04, 0, 0.46, 0.44, 0.08, 8)
	b.pedestal.addCylinder(0, 0.13, 0, 0.40, 0.34, 0.10, 8)

	// 4 angled stabilizing buttress fins around lower column.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx := math.Cos(ang) * 0.31
		cz := math.Sin(ang) * 0.31
		b.pedestal.addOrientedBox(cx, 0.30, cz, 0.06, 0.34, 0.16, ang)
		b.trim.addOrientedBox(cx*1.08, 0.24, cz*1.08, 0.02, 0.20, 0.04, ang)
	}

	// Fluted octagonal pedestal shaft (y = 0.18 .. 0.86) and emitter collar (y = 0.86 .. 0.98).
	b.pedestal.addCylinder(0, 0.52, 0, 0.25, 0.22, 0.68, 8)
	b.trim.addCylinder(0, 0.52, 0, 0.255, 0.255, 0.03, 8)
	b.pedestal.addCylinder(0, 0.92, 0, 0.34, 0.38, 0.12, 8)

	// Matte dark containment deck pad (y = 0.98 .. 1.02).
	b.velvet.addCylinder(0, 1.00, 0, 0.29, 0.27, 0.04, 8)

	// 4 sleek vertical projector pylons rising to the upper containment ring (y = 0.96 .. 1.82).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(ang) * 0.35
		pz := math.Sin(ang) * 0.35
		b.pedestal.addOrientedBox(px, 1.39, pz, 0.042, 0.86, 0.056, ang)
		if cfg.lit {
			ix := math.Cos(ang) * 0.32
			iz := math.Sin(ang) * 0.32
			b.light.addOrientedBox(ix, 1.39, iz, 0.012, 0.72, 0.012, ang)
		}
	}

	// Upper stasis containment ring (y = 1.80 .. 1.90).
	b.pedestal.addRing(0, 1.85, 0, 0.38, 0.27, 0.09, 8)
	b.trim.addRing(0, 1.80, 0, 0.36, 0.30, 0.016, 8)

	// Translucent hexagonal holographic containment field (y = 1.02 .. 1.80).
	b.glass.addHollowCylinder(0, 1.41, 0, 0.28, 0.272, 0.78, 8)

	// Hovering relic suspended inside the stasis field (y = 1.24).
	b.placeExhibit(cfg.artifact, 0, 1.24, 0, 1.08)

	// Glowing cyan holographic emitter rings & under-relic projection disc.
	if cfg.lit {
		b.light.addRing(0, 0.99, 0, 0.34, 0.29, 0.016, 8)
		b.light.addRing(0, 1.795, 0, 0.32, 0.27, 0.014, 8)
		b.light.addCylinder(0, 1.024, 0, 0.14, 0.14, 0.008, 12)
	}
}

// -----------------------------------------------------------------------------
// Exhibit and prop detail builders
// -----------------------------------------------------------------------------

func (b *mdpcBuilder) addMuseumPlaque(cx, cy, cz float64) {
	// Small angled brass plaque mounted on the front face of a museum pedestal.
	b.trim.addBox(cx, cy, cz+0.006, 0.20, 0.10, 0.012)
	b.pedestal.addBox(cx, cy, cz+0.012, 0.17, 0.075, 0.006)
	for _, sx := range []float64{-0.085, 0.085} {
		for _, sy := range []float64{-0.038, 0.038} {
			b.trim.addCylinder(cx+sx, cy+sy, cz+0.014, 0.004, 0.004, 0.008, 6)
		}
	}
}

func (b *mdpcBuilder) addVelvetCushion(cx, baseY, cz, w, h, d, yaw, pitch float64) {
	// Two-tier beveled pillow cushion in velvet slot.
	b.velvet.addTiltedBox(cx, baseY+h*0.35, cz, w, h*0.65, d, yaw, pitch)
	b.velvet.addTiltedBox(cx, baseY+h*0.80, cz, w*0.86, h*0.38, d*0.86, yaw, pitch)
}

func (b *mdpcBuilder) addJewelryBust(cx, baseY, cz float64) {
	// Classic boutique velvet necklace bust: base foot -> slim neck -> shoulder torso.
	b.velvet.addCylinder(cx, baseY+0.012, cz, 0.068, 0.058, 0.024, 12)
	b.velvet.addCylinder(cx, baseY+0.085, cz, 0.088, 0.042, 0.125, 12)
	b.velvet.addCylinder(cx, baseY+0.175, cz, 0.036, 0.030, 0.055, 10)
}

func (b *mdpcBuilder) placeExhibit(artifact string, cx, baseY, cz, s float64) {
	switch artifact {
	case "diamond":
		b.addDiamond(cx, baseY, cz, 0.14*s)
	case "crown":
		b.addCrown(cx, baseY, cz, 0.12*s)
	case "vase":
		b.addVase(cx, baseY, cz, 0.34*s)
	case "trophies":
		b.addTrophyCup(cx, baseY, cz, 1.0*s)
	case "pastries":
		b.addLayeredCake(cx, baseY, cz)
	}
}

func (b *mdpcBuilder) addDiamond(cx, baseY, cz, radius float64) {
	// Brilliant-cut diamond: pointed pavilion -> girdle -> beveled crown -> flat table.
	hTotal := radius * 1.45
	pavH := hTotal * 0.62
	crownH := hTotal * 0.38
	// Pavilion (point down at baseY + 0.005).
	b.artifact.addCylinder(cx, baseY+pavH*0.5, cz, 0.002, radius, pavH, 8)
	// Crown (beveled up to flat table).
	b.artifact.addCylinder(cx, baseY+pavH+crownH*0.5, cz, radius, radius*0.58, crownH, 8)
}

func (b *mdpcBuilder) addCrown(cx, baseY, cz, radius float64) {
	// Royal crown: gold band, upper/lower rims, 8 fleur spikes, crossed arches, and top orb.
	bandH := radius * 0.65
	b.artifact.addRing(cx, baseY+bandH*0.5, cz, radius, radius*0.86, bandH, 16)
	b.artifact.addRing(cx, baseY+0.008, cz, radius*1.04, radius*0.86, 0.016, 16)
	b.artifact.addRing(cx, baseY+bandH, cz, radius*1.05, radius*0.88, 0.016, 16)
	// Inner velvet dome cap.
	b.velvet.addCylinder(cx, baseY+bandH*0.85, cz, radius*0.82, radius*0.55, bandH*0.75, 12)
	// 8 pointed tines around rim.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2 * math.Pi / 8.0)
		tx := cx + math.Cos(ang)*(radius*0.95)
		tz := cz + math.Sin(ang)*(radius*0.95)
		b.artifact.addCylinder(tx, baseY+bandH+radius*0.26, tz, radius*0.14, 0.004, radius*0.50, 6)
	}
	// Crossed arches and top orb finial.
	archH := baseY + bandH + radius*0.62
	b.artifact.addBox(cx, archH, cz, radius*1.75, radius*0.10, radius*0.10)
	b.artifact.addBox(cx, archH, cz, radius*0.10, radius*0.10, radius*1.75)
	b.artifact.addCylinder(cx, archH+radius*0.18, cz, radius*0.16, radius*0.16, radius*0.22, 10)
}

func (b *mdpcBuilder) addVase(cx, baseY, cz, height float64) {
	// Turned Ming/amphora porcelain vase with twin side handles.
	profile := [][2]float64{
		{0.00, 0.18},
		{0.08, 0.15},
		{0.25, 0.28},
		{0.50, 0.34},
		{0.72, 0.24},
		{0.86, 0.14},
		{0.94, 0.16},
		{1.00, 0.21},
	}
	for i := 0; i < len(profile)-1; i++ {
		y0 := baseY + profile[i][0]*height
		y1 := baseY + profile[i+1][0]*height
		r0 := profile[i][1] * height
		r1 := profile[i+1][1] * height
		b.artifact.addCylinder(cx, (y0+y1)*0.5, cz, r0, r1, y1-y0, 14)
	}
	// Twin curved handles.
	for _, sx := range []float64{-1, 1} {
		hx := cx + sx*height*0.27
		b.artifact.addBox(hx, baseY+height*0.66, cz, height*0.07, height*0.22, height*0.03)
		b.artifact.addBox(cx+sx*height*0.21, baseY+height*0.76, cz, height*0.12, height*0.03, height*0.03)
		b.artifact.addBox(cx+sx*height*0.23, baseY+height*0.56, cz, height*0.10, height*0.03, height*0.03)
	}
}

func (b *mdpcBuilder) addTrophyCup(cx, baseY, cz, s float64) {
	// Stepped plinth -> turned stem -> flared chalice bowl -> twin side handles.
	b.pedestal.addBox(cx, baseY+0.025*s, cz, 0.095*s, 0.05*s, 0.095*s)
	b.artifact.addCylinder(cx, baseY+0.065*s, cz, 0.040*s, 0.022*s, 0.03*s, 10)
	b.artifact.addCylinder(cx, baseY+0.115*s, cz, 0.016*s, 0.020*s, 0.07*s, 10)
	b.artifact.addCylinder(cx, baseY+0.195*s, cz, 0.026*s, 0.068*s, 0.10*s, 12)
	b.artifact.addRing(cx, baseY+0.245*s, cz, 0.072*s, 0.058*s, 0.014*s, 12)
	for _, sx := range []float64{-1, 1} {
		b.artifact.addBox(cx+sx*0.082*s, baseY+0.20*s, cz, 0.012*s, 0.068*s, 0.012*s)
		b.artifact.addBox(cx+sx*0.068*s, baseY+0.23*s, cz, 0.030*s, 0.012*s, 0.012*s)
		b.artifact.addBox(cx+sx*0.062*s, baseY+0.17*s, cz, 0.032*s, 0.012*s, 0.012*s)
	}
}

func (b *mdpcBuilder) addAwardPlaque(cx, baseY, cz float64) {
	// Angled wood-and-gold award plaque on a small easel stand.
	b.pedestal.addTiltedBox(cx, baseY+0.085, cz, 0.13, 0.16, 0.018, 0, -0.22)
	b.artifact.addTiltedBox(cx, baseY+0.088, cz+0.010, 0.095, 0.115, 0.008, 0, -0.22)
	b.trim.addBox(cx, baseY+0.04, cz-0.035, 0.024, 0.08, 0.016)
}

func (b *mdpcBuilder) addMedalStand(cx, baseY, cz float64) {
	// Upright medal stand with gold medallion disc.
	b.pedestal.addBox(cx, baseY+0.012, cz, 0.08, 0.024, 0.06)
	b.velvet.addBox(cx, baseY+0.075, cz-0.01, 0.045, 0.10, 0.012)
	b.artifact.addCylinder(cx, baseY+0.055, cz+0.010, 0.034, 0.034, 0.010, 12)
}

func (b *mdpcBuilder) addCroissant(cx, baseY, cz float64) {
	// Curved segmented crescent croissant built from 5 tapered cylinders along an arc.
	const segs = 5
	for i := 0; i < segs; i++ {
		t := float64(i)/float64(segs-1)*2 - 1 // -1..1
		ang := t * 0.85
		px := cx + math.Sin(ang)*0.058
		pz := cz + (1-math.Cos(ang))*0.045
		r := 0.028 * (1.0 - 0.55*t*t)
		b.artifact.addCylinder(px, baseY+r*0.78, pz, r, r*0.92, r*1.45, 8)
	}
}

func (b *mdpcBuilder) addLayeredCake(cx, baseY, cz float64) {
	// Round frosted tiered bakery cake with decorative top rosettes.
	b.velvet.addCylinder(cx, baseY+0.006, cz, 0.095, 0.095, 0.012, 14)
	b.artifact.addCylinder(cx, baseY+0.046, cz, 0.082, 0.080, 0.070, 14)
	b.velvet.addCylinder(cx, baseY+0.084, cz, 0.083, 0.083, 0.010, 14)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2 * math.Pi / 6.0)
		b.artifact.addCylinder(cx+math.Cos(ang)*0.055, baseY+0.096, cz+math.Sin(ang)*0.055, 0.011, 0.006, 0.016, 6)
	}
}

func (b *mdpcBuilder) addFruitTart(cx, baseY, cz float64) {
	// Fluted pastry shell with domed custard/fruit filling.
	b.artifact.addCylinder(cx, baseY+0.016, cz, 0.056, 0.064, 0.032, 12)
	b.velvet.addCylinder(cx, baseY+0.034, cz, 0.054, 0.044, 0.014, 12)
}

func (b *mdpcBuilder) addBrokenGlassWall(cx, baseY, cz, span, thick, avgH float64, alongX bool) {
	// Jagged fractured glass wall stub made of 5 uneven vertical trapezoidal segments.
	const segs = 5
	segW := span / float64(segs)
	for i := 0; i < segs; i++ {
		h := avgH * (0.42 + b.rng.Float64()*0.95)
		offset := -span*0.5 + (float64(i)+0.5)*segW
		if alongX {
			b.glass.addBox(cx+offset, baseY+h*0.5, cz, segW*0.98, h, thick)
		} else {
			b.glass.addBox(cx, baseY+h*0.5, cz+offset, thick, h, segW*0.98)
		}
	}
}

func (b *mdpcBuilder) addGlassShard(cx, baseY, cz, size, yaw float64) {
	// Thin flat triangular glass shard resting horizontally.
	t := 0.006
	c, s := math.Cos(yaw), math.Sin(yaw)
	pts := [3][2]float64{
		{0, -size * 0.5},
		{size * 0.65, size * 0.45},
		{-size * 0.55, size * 0.35},
	}
	var wp [3][2]float64
	for i, p := range pts {
		wp[i] = [2]float64{cx + p[0]*c - p[1]*s, cz + p[0]*s + p[1]*c}
	}
	yTop := baseY + t
	// Top face (+Y).
	i0 := b.glass.addVertex(wp[0][0], yTop, wp[0][1], 0, 1, 0, 0, 0)
	i1 := b.glass.addVertex(wp[1][0], yTop, wp[1][1], 0, 1, 0, 1, 0)
	i2 := b.glass.addVertex(wp[2][0], yTop, wp[2][1], 0, 1, 0, 0.5, 1)
	b.glass.addTri(i0, i2, i1)
	// Bottom face (-Y).
	j0 := b.glass.addVertex(wp[0][0], baseY, wp[0][1], 0, -1, 0, 0, 0)
	j1 := b.glass.addVertex(wp[1][0], baseY, wp[1][1], 0, -1, 0, 1, 0)
	j2 := b.glass.addVertex(wp[2][0], baseY, wp[2][1], 0, -1, 0, 0.5, 1)
	b.glass.addTri(j0, j1, j2)
}

// -----------------------------------------------------------------------------
// Low-level geometry primitives
// -----------------------------------------------------------------------------

func (m *mdpcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdpcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdpcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdpcSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mdpcSubmesh) translateY(dy float64) {
	if dy == 0 {
		return
	}
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mdpcSubmesh) scaleUniform(s float64) {
	fs := float32(s)
	for i := range m.positions {
		m.positions[i].X *= fs
		m.positions[i].Y *= fs
		m.positions[i].Z *= fs
	}
}

func (m *mdpcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addTiltedBox(cx, cy, cz, sx, sy, sz, 0, 0)
}

func (m *mdpcSubmesh) addOrientedBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	m.addTiltedBox(cx, cy, cz, sx, sy, sz, yaw, 0)
}

func (m *mdpcSubmesh) addTiltedBox(cx, cy, cz, sx, sy, sz, yaw, pitch float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cpit, spit := math.Cos(pitch), math.Sin(pitch)

	xform := func(x, y, z float64) (float64, float64, float64) {
		// Pitch around X, then yaw around Y.
		y1 := y*cpit - z*spit
		z1 := y*spit + z*cpit
		x2 := x*cyaw + z1*syaw
		z2 := -x*syaw + z1*cyaw
		return cx + x2, cy + y1, cz + z2
	}
	xformN := func(x, y, z float64) (float64, float64, float64) {
		y1 := y*cpit - z*spit
		z1 := y*spit + z*cpit
		x2 := x*cyaw + z1*syaw
		z2 := -x*syaw + z1*cyaw
		return x2, y1, z2
	}

	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []faceSpec{
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := xformN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for k := 0; k < 4; k++ {
			px, py, pz := xform(f.v[k][0], f.v[k][1], f.v[k][2])
			idx[k] = m.addVertex(px, py, pz, nx, ny, nz, uvs[k][0], uvs[k][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mdpcSubmesh) addCylinder(cx, cy, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	yBot := cy - height*0.5
	yTop := cy + height*0.5
	slope := (rBot - rTop) / math.Max(height, 1e-6)

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(cx+c0*rBot, yBot, cz+s0*rBot, c0, slope, s0, u0, 0)
		v1 := m.addVertex(cx+c1*rBot, yBot, cz+s1*rBot, c1, slope, s1, u1, 0)
		v2 := m.addVertex(cx+c1*rTop, yTop, cz+s1*rTop, c1, slope, s1, u1, 1)
		v3 := m.addVertex(cx+c0*rTop, yTop, cz+s0*rTop, c0, slope, s0, u0, 1)
		m.addQuad(v0, v3, v2, v1)
	}

	// Top cap (+Y).
	if rTop > 1e-5 {
		center := m.addVertex(cx, yTop, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+c0*rTop, yTop, cz+s0*rTop, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+c1*rTop, yTop, cz+s1*rTop, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p1, p0)
		}
	}

	// Bottom cap (-Y).
	if rBot > 1e-5 {
		center := m.addVertex(cx, yBot, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+c0*rBot, yBot, cz+s0*rBot, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+c1*rBot, yBot, cz+s1*rBot, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p0, p1)
		}
	}
}

func (m *mdpcSubmesh) addHollowCylinder(cx, cy, cz, rOuter, rInner, height float64, segs int) {
	m.addRing(cx, cy, cz, rOuter, rInner, height, segs)
}

func (m *mdpcSubmesh) addRing(cx, cy, cz, rOuter, rInner, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	yBot := cy - height*0.5
	yTop := cy + height*0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer wall.
		o0 := m.addVertex(cx+c0*rOuter, yBot, cz+s0*rOuter, c0, 0, s0, u0, 0)
		o1 := m.addVertex(cx+c1*rOuter, yBot, cz+s1*rOuter, c1, 0, s1, u1, 0)
		o2 := m.addVertex(cx+c1*rOuter, yTop, cz+s1*rOuter, c1, 0, s1, u1, 1)
		o3 := m.addVertex(cx+c0*rOuter, yTop, cz+s0*rOuter, c0, 0, s0, u0, 1)
		m.addQuad(o0, o3, o2, o1)

		// Inner wall.
		n0 := m.addVertex(cx+c0*rInner, yBot, cz+s0*rInner, -c0, 0, -s0, u0, 0)
		n1 := m.addVertex(cx+c1*rInner, yBot, cz+s1*rInner, -c1, 0, -s1, u1, 0)
		n2 := m.addVertex(cx+c1*rInner, yTop, cz+s1*rInner, -c1, 0, -s1, u1, 1)
		n3 := m.addVertex(cx+c0*rInner, yTop, cz+s0*rInner, -c0, 0, -s0, u0, 1)
		m.addQuad(n0, n1, n2, n3)

		// Top rim.
		t0 := m.addVertex(cx+c0*rOuter, yTop, cz+s0*rOuter, 0, 1, 0, u0, 1)
		t1 := m.addVertex(cx+c1*rOuter, yTop, cz+s1*rOuter, 0, 1, 0, u1, 1)
		t2 := m.addVertex(cx+c1*rInner, yTop, cz+s1*rInner, 0, 1, 0, u1, 0)
		t3 := m.addVertex(cx+c0*rInner, yTop, cz+s0*rInner, 0, 1, 0, u0, 0)
		m.addQuad(t0, t3, t2, t1)

		// Bottom rim.
		b0 := m.addVertex(cx+c0*rOuter, yBot, cz+s0*rOuter, 0, -1, 0, u0, 1)
		b1 := m.addVertex(cx+c1*rOuter, yBot, cz+s1*rOuter, 0, -1, 0, u1, 1)
		b2 := m.addVertex(cx+c1*rInner, yBot, cz+s1*rInner, 0, -1, 0, u1, 0)
		b3 := m.addVertex(cx+c0*rInner, yBot, cz+s0*rInner, 0, -1, 0, u0, 0)
		m.addQuad(b0, b1, b2, b3)
	}
}

func (m *mdpcSubmesh) addCurvedGlassSegment(width, arcCY, arcCZ, rOuter, thick, a0, a1 float64) {
	rIn := rOuter - thick
	hx := width * 0.5
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)

	// Outer arc quad (normal points outward: (0, sin(a), cos(a))).
	o0 := m.addVertex(-hx, arcCY+s0*rOuter, arcCZ+c0*rOuter, 0, s0, c0, 0, 0)
	o1 := m.addVertex(hx, arcCY+s0*rOuter, arcCZ+c0*rOuter, 0, s0, c0, 1, 0)
	o2 := m.addVertex(hx, arcCY+s1*rOuter, arcCZ+c1*rOuter, 0, s1, c1, 1, 1)
	o3 := m.addVertex(-hx, arcCY+s1*rOuter, arcCZ+c1*rOuter, 0, s1, c1, 0, 1)
	m.addQuad(o0, o1, o2, o3)

	// Inner arc quad (normal points inward).
	i0 := m.addVertex(-hx, arcCY+s0*rIn, arcCZ+c0*rIn, 0, -s0, -c0, 0, 0)
	i1 := m.addVertex(hx, arcCY+s0*rIn, arcCZ+c0*rIn, 0, -s0, -c0, 1, 0)
	i2 := m.addVertex(hx, arcCY+s1*rIn, arcCZ+c1*rIn, 0, -s1, -c1, 1, 1)
	i3 := m.addVertex(-hx, arcCY+s1*rIn, arcCZ+c1*rIn, 0, -s1, -c1, 0, 1)
	m.addQuad(i0, i3, i2, i1)
}

func (m *mdpcSubmesh) addBeam(x0, y0, z0, x1, y1, z1, radius float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length
	// Build an orthonormal basis (u, v) perpendicular to t.
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.9 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mdpcNormalize3(ty*upZ-tz*upY, tz*upX-tx*upZ, tx*upY-ty*upX)
	vx, vy, vz := mdpcNormalize3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)

	const segs = 6
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		n0x, n0y, n0z := ux*c0+vx*s0, uy*c0+vy*s0, uz*c0+vz*s0
		n1x, n1y, n1z := ux*c1+vx*s1, uy*c1+vy*s1, uz*c1+vz*s1

		p0 := m.addVertex(x0+n0x*radius, y0+n0y*radius, z0+n0z*radius, n0x, n0y, n0z, 0, 0)
		p1 := m.addVertex(x0+n1x*radius, y0+n1y*radius, z0+n1z*radius, n1x, n1y, n1z, 1, 0)
		p2 := m.addVertex(x1+n1x*radius, y1+n1y*radius, z1+n1z*radius, n1x, n1y, n1z, 1, 1)
		p3 := m.addVertex(x1+n0x*radius, y1+n0y*radius, z1+n0z*radius, n0x, n0y, n0z, 0, 1)
		m.addQuad(p0, p1, p2, p3)
	}
}

func mdpcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdpcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}
