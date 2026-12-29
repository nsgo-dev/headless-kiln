package meshas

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mastDefaultPreset   = "planispheric"
	mastDefaultFinish   = "brass"
	mastDefaultScale    = 1.0
	mastDefaultRotation = 35.0
	mastDefaultRings    = 3
	mastDefaultSeed     = int64(42)
	mastMinRings        = 2
	mastMaxRings        = 5
)

var MeshastrolabeCommand = &clikit.Command{
	Name:    "meshastrolabe",
	Summary: "Generate procedural medieval brass planispheric, mariner, spherical, arcane, pedestal, and monumental astrolabe GLBs",
	Define:  mastDefine,
}

type mastOptions struct {
	Preset   string
	Scale    float64
	Rotation float64
	Rings    int
	Glow     bool
	GlowSet  bool
	Finish   string
	Seed     int64
}

type mastReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Rotation  float64    `json:"rotation"`
	Rings     int        `json:"rings"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mastResult struct {
	clikit.Result
	mastReport
}

type mastPalette struct {
	bodyColor      [3]float64
	bodyMetallic   float32
	bodyRoughness  float32
	inlayColor     [3]float64
	inlayMetallic  float32
	inlayRoughness float32
	giltColor      [3]float64
	giltMetallic   float32
	giltRoughness  float32
	standColor     [3]float64
	standMetallic  float32
	standRoughness float32
	glowColor      [3]float64
	glowEmissive   [3]float32
}

func mastDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		rotation float64
		rings    int
		glow     bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mastDefaultPreset, "astrolabe `style`: planispheric, mariner, spherical, arcane, pedestal, or monument")
	fs.Float64Var(&scale, "scale", mastDefaultScale, "uniform scale `factor` (> 0)")
	fs.Float64Var(&rotation, "rotation", mastDefaultRotation, "alidade and rete rotation `angle` in degrees (0..360)")
	fs.IntVar(&rings, "rings", mastDefaultRings, "concentric gimbal `rings` for spherical and arcane styles (2..5)")
	fs.BoolVar(&glow, "lit", false, "include emissive star and rune crystal accents (defaults true for arcane)")
	fs.StringVar(&finish, "finish", mastDefaultFinish, "metal `finish`: brass, bronze, gold, silver, or arcane")
	fs.Int64Var(&seed, "seed", mastDefaultSeed, "deterministic PRNG `seed` for star pointers and ring orientations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh astrolabe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh astrolabe needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "planispheric", "mariner", "spherical", "arcane", "pedestal", "monument":
		default:
			return clikit.Usagef("-style must be planispheric, mariner, spherical, arcane, pedestal, or monument, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "brass", "bronze", "gold", "silver", "arcane":
		default:
			return clikit.Usagef("-finish must be brass, bronze, gold, silver, or arcane, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(rotation) || math.IsInf(rotation, 0) || rotation < 0 || rotation > 360 {
			return clikit.Usagef("-rotation must be in [0, 360], got %v", rotation)
		}
		if rings < mastMinRings || rings > mastMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", mastMinRings, mastMaxRings, rings)
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				glowSet = true
			}
		})

		opts := mastOptions{
			Preset:   preset,
			Scale:    scale,
			Rotation: rotation,
			Rings:    rings,
			Glow:     glow,
			GlowSet:  glowSet,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mastWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mastResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshastrolabe"},
			mastReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, rotation=%.1fdeg, rings=%d, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Rotation, rep.Rings, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mastResolveGlow(opts mastOptions) bool {
	if opts.GlowSet {
		return opts.Glow
	}
	return opts.Preset == "arcane"
}

func mastPaletteFor(finish, preset string, glow bool) mastPalette {
	p := mastPalette{
		bodyColor:      [3]float64{0.78, 0.61, 0.28},
		bodyMetallic:   0.88,
		bodyRoughness:  0.28,
		inlayColor:     [3]float64{0.18, 0.14, 0.09},
		inlayMetallic:  0.65,
		inlayRoughness: 0.48,
		giltColor:      [3]float64{0.93, 0.77, 0.36},
		giltMetallic:   0.94,
		giltRoughness:  0.18,
		standColor:     [3]float64{0.26, 0.16, 0.09},
		standMetallic:  0.04,
		standRoughness: 0.52,
		glowColor:      [3]float64{0.42, 0.84, 1.00},
		glowEmissive:   [3]float32{0.35, 0.78, 1.15},
	}

	switch finish {
	case "bronze":
		p.bodyColor = [3]float64{0.58, 0.40, 0.23}
		p.bodyRoughness = 0.34
		p.inlayColor = [3]float64{0.16, 0.14, 0.11}
		p.giltColor = [3]float64{0.82, 0.64, 0.34}
		p.glowColor = [3]float64{1.00, 0.76, 0.34}
		p.glowEmissive = [3]float32{1.05, 0.70, 0.25}
	case "gold":
		p.bodyColor = [3]float64{0.92, 0.73, 0.26}
		p.bodyMetallic = 0.95
		p.bodyRoughness = 0.19
		p.inlayColor = [3]float64{0.22, 0.15, 0.08}
		p.giltColor = [3]float64{0.99, 0.88, 0.50}
		p.giltRoughness = 0.14
		p.glowColor = [3]float64{1.00, 0.90, 0.48}
		p.glowEmissive = [3]float32{1.15, 0.92, 0.35}
	case "silver":
		p.bodyColor = [3]float64{0.80, 0.83, 0.86}
		p.bodyMetallic = 0.93
		p.bodyRoughness = 0.20
		p.inlayColor = [3]float64{0.16, 0.19, 0.24}
		p.giltColor = [3]float64{0.94, 0.96, 0.99}
		p.giltRoughness = 0.14
		p.glowColor = [3]float64{0.62, 0.86, 1.00}
		p.glowEmissive = [3]float32{0.55, 0.82, 1.20}
	case "arcane":
		p.bodyColor = [3]float64{0.26, 0.22, 0.36}
		p.bodyMetallic = 0.84
		p.bodyRoughness = 0.25
		p.inlayColor = [3]float64{0.11, 0.09, 0.18}
		p.inlayMetallic = 0.72
		p.giltColor = [3]float64{0.94, 0.76, 0.32}
		p.giltMetallic = 0.95
		p.giltRoughness = 0.17
		p.glowColor = [3]float64{0.54, 0.36, 1.00}
		p.glowEmissive = [3]float32{0.72, 0.44, 1.45}
	}

	if preset == "monument" {
		p.standColor = [3]float64{0.48, 0.46, 0.43}
		p.standMetallic = 0.02
		p.standRoughness = 0.82
	} else if preset == "arcane" {
		p.standColor = [3]float64{0.22, 0.21, 0.27}
		p.standMetallic = 0.08
		p.standRoughness = 0.72
		if finish == "brass" {
			p.glowColor = [3]float64{0.46, 0.86, 1.00}
			p.glowEmissive = [3]float32{0.45, 0.92, 1.35}
		}
	}

	if !glow {
		p.glowEmissive = [3]float32{0, 0, 0}
	}

	return p
}

func mastBuildScene(opts mastOptions) (*scenemodel.Built, mastReport, error) {
	glow := mastResolveGlow(opts)
	rng := rand.New(rand.NewSource(opts.Seed))
	rotRad := opts.Rotation * math.Pi / 180.0

	body := &mastBuilder{}
	inlay := &mastBuilder{}
	gilt := &mastBuilder{}
	stand := &mastBuilder{}
	crystal := &mastBuilder{}

	switch opts.Preset {
	case "planispheric":
		mastBuildPlanispheric(body, inlay, gilt, crystal, [3]float64{0, 0, 0}, 0.12, rotRad, glow, rng)
	case "mariner":
		mastBuildMariner(body, inlay, gilt, crystal, rotRad, glow, rng)
	case "spherical":
		mastBuildSpherical(body, inlay, gilt, stand, crystal, rotRad, opts.Rings, glow, rng)
	case "arcane":
		mastBuildArcane(body, inlay, gilt, stand, crystal, rotRad, opts.Rings, glow, rng)
	case "pedestal":
		mastBuildPedestal(body, inlay, gilt, stand, crystal, rotRad, glow, rng)
	case "monument":
		mastBuildMonument(body, inlay, gilt, stand, crystal, rotRad, glow, rng)
	default:
		return nil, mastReport{}, fmt.Errorf("gen mesh astrolabe: unknown style %q", opts.Preset)
	}

	builders := []*mastBuilder{body, inlay, gilt, stand, crystal}
	for _, b := range builders {
		b.scale(opts.Scale)
	}

	// Ground the entire assembly cleanly on y = 0.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	for _, b := range builders {
		for _, v := range b.pos {
			if float64(v.Y) < bMin[1] {
				bMin[1] = float64(v.Y)
			}
		}
	}
	if math.IsInf(bMin[1], 1) {
		return nil, mastReport{}, errors.New("gen mesh astrolabe: generated empty mesh")
	}
	shiftY := -bMin[1]
	for _, b := range builders {
		b.translate(0, shiftY, 0)
	}

	// Recompute final bounds after grounding.
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		for _, v := range b.pos {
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

	pal := mastPaletteFor(opts.Finish, opts.Preset, glow)
	slotDefs := []struct {
		name    string
		builder *mastBuilder
		mat     scenemodel.Material
	}{
		{
			name:    "astrolabe_body",
			builder: body,
			mat: scenemodel.Material{
				Name:      "astrolabe_body",
				BaseColor: mastVec4(pal.bodyColor),
				Metallic:  pal.bodyMetallic,
				Roughness: pal.bodyRoughness,
			},
		},
		{
			name:    "astrolabe_inlay",
			builder: inlay,
			mat: scenemodel.Material{
				Name:      "astrolabe_inlay",
				BaseColor: mastVec4(pal.inlayColor),
				Metallic:  pal.inlayMetallic,
				Roughness: pal.inlayRoughness,
			},
		},
		{
			name:    "astrolabe_gilded",
			builder: gilt,
			mat: scenemodel.Material{
				Name:      "astrolabe_gilded",
				BaseColor: mastVec4(pal.giltColor),
				Metallic:  pal.giltMetallic,
				Roughness: pal.giltRoughness,
			},
		},
		{
			name:    "astrolabe_stand",
			builder: stand,
			mat: scenemodel.Material{
				Name:      "astrolabe_stand",
				BaseColor: mastVec4(pal.standColor),
				Metallic:  pal.standMetallic,
				Roughness: pal.standRoughness,
			},
		},
		{
			name:    "astrolabe_glow",
			builder: crystal,
			mat: scenemodel.Material{
				Name:      "astrolabe_glow",
				BaseColor: mastVec4(pal.glowColor),
				Metallic:  0.15,
				Roughness: 0.14,
				Emissive: math3d.Vec3{
					X: pal.glowEmissive[0],
					Y: pal.glowEmissive[1],
					Z: pal.glowEmissive[2],
				},
			},
		},
	}

	var parts []scenemodel.Part
	var matNames []string
	nextID := uint32(1)
	for _, slot := range slotDefs {
		if len(slot.builder.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       slot.builder.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   slot.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, slot.name)
		nextID++
	}

	nodeName := "astrolabe_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mastReport{}, fmt.Errorf("gen mesh astrolabe: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mastReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Rotation:  opts.Rotation,
		Rings:     opts.Rings,
		Glow:      glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mastCleanVec3(bMin),
		BoundsMax: mastCleanVec3(bMax),
	}
	return built, rep, nil
}

func mastWriteGLB(outPath string, opts mastOptions) (mastReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mastReport{}, errors.New("gen mesh astrolabe: output path is required")
	}

	built, rep, err := mastBuildScene(opts)
	if err != nil {
		return mastReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mastReport{}, fmt.Errorf("gen mesh astrolabe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mastReport{}, fmt.Errorf("gen mesh astrolabe: mkdir: %w", err)
	}
	if err := mastWriteFileAtomic(outPath, glbBytes); err != nil {
		return mastReport{}, fmt.Errorf("gen mesh astrolabe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mastBuildPlanispheric builds a classic medieval brass planispheric astrolabe
// centered at c with mater radius r, facing +Z.
func mastBuildPlanispheric(body, inlay, gilt, crystal *mastBuilder, c [3]float64, r, rotRad float64, glow bool, rng *rand.Rand) {
	axisZ := [3]float64{0, 0, 1}
	dirX := [3]float64{1, 0, 0}

	plateThick := r * 0.11
	rimThick := r * 0.22
	rimWidth := r * 0.14

	// Solid mater backplate.
	body.addDisc(c, axisZ, dirX, r, plateThick, 40)

	// Recessed dark-inlaid tympan engraving plate on the front face.
	tympanZ := c[2] + plateThick*0.5 + r*0.012
	inlay.addDisc([3]float64{c[0], c[1], tympanZ}, axisZ, dirX, r*0.85, r*0.024, 36)

	// Engraved concentric almucantar & equator circles on the tympan.
	for _, frac := range []float64{0.32, 0.56, 0.76} {
		gilt.addRing([3]float64{c[0], c[1], tympanZ + r*0.013}, axisZ, dirX, r*frac, r*0.014, r*0.008, 32)
	}
	// Meridian and horizon hairlines on tympan.
	gilt.addOrientedBox([3]float64{c[0], c[1], tympanZ + r*0.013}, dirX, [3]float64{0, 1, 0}, axisZ, [3]float64{r * 0.82, r * 0.008, r * 0.005})
	gilt.addOrientedBox([3]float64{c[0], c[1], tympanZ + r*0.013}, dirX, [3]float64{0, 1, 0}, axisZ, [3]float64{r * 0.008, r * 0.82, r * 0.005})

	// Raised degree limb rim around front perimeter.
	rimZ := c[2] + plateThick*0.25 + rimThick*0.25
	body.addRing([3]float64{c[0], c[1], rimZ}, axisZ, dirX, r-rimWidth*0.5, rimWidth, rimThick, 44)
	// Outer beveled brass molding ring.
	gilt.addTorus([3]float64{c[0], c[1], c[2] + plateThick*0.25}, axisZ, dirX, r, r*0.025, 44, 10)

	// 24 engraved degree ticks on the raised limb and 12 cardinal hour studs.
	tickZ := rimZ + rimThick*0.5 + r*0.004
	for i := 0; i < 24; i++ {
		ang := float64(i) * (2 * math.Pi / 24)
		radDir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		tanDir := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		pos := mastVecAdd([3]float64{c[0], c[1], tickZ}, mastVecScale(radDir, r-rimWidth*0.5))
		tickLen := rimWidth * 0.42
		if i%2 == 0 {
			tickLen = rimWidth * 0.65
			gilt.addSphere(mastVecAdd([3]float64{c[0], c[1], tickZ + r*0.008}, mastVecScale(radDir, r-rimWidth*0.18)), r*0.018, 8, 6)
		}
		inlay.addOrientedBox(pos, radDir, tanDir, axisZ, [3]float64{tickLen * 0.5, r * 0.012, r * 0.008})
	}

	// Ornate throne (kursi) at the top of the mater (+Y).
	throneBaseY := c[1] + r*0.95
	body.addOrientedBox([3]float64{c[0], throneBaseY + r*0.11, c[2]}, dirX, [3]float64{0, 1, 0}, axisZ, [3]float64{r * 0.24, r * 0.13, plateThick * 0.62})
	// Tri-lobed scroll bosses flanking the throne.
	for _, side := range []float64{-1, 1} {
		body.addDisc([3]float64{c[0] + side*r*0.23, throneBaseY + r*0.06, c[2]}, axisZ, dirX, r*0.11, plateThick*1.15, 16)
		gilt.addSphere([3]float64{c[0] + side*r*0.23, throneBaseY + r*0.06, c[2] + plateThick*0.62}, r*0.036, 10, 8)
		gilt.addSphere([3]float64{c[0] + side*r*0.23, throneBaseY + r*0.06, c[2] - plateThick*0.62}, r*0.036, 10, 8)
	}
	body.addDisc([3]float64{c[0], throneBaseY + r*0.24, c[2]}, axisZ, dirX, r*0.11, plateThick*1.2, 18)

	// Swivel shackle and suspension ring at top of throne.
	shackleY := throneBaseY + r*0.33
	gilt.addCylinder([3]float64{c[0], throneBaseY + r*0.24, c[2]}, [3]float64{c[0], shackleY + r*0.06, c[2]}, r*0.035, r*0.028, 12, true, true)
	gilt.addTorus([3]float64{c[0], shackleY + r*0.22, c[2]}, axisZ, dirX, r*0.18, r*0.028, 28, 10)

	// Openwork ecliptic rete (rotated by rotRad around Z on front face).
	reteZ := tympanZ + r*0.055
	reteCenter := [3]float64{c[0], c[1], reteZ}
	gilt.addRing(reteCenter, axisZ, dirX, r*0.79, r*0.055, r*0.028, 36)

	// Offset ecliptic zodiac ring inside the rete.
	ecOffsetDir := [3]float64{math.Cos(rotRad + 0.5), math.Sin(rotRad + 0.5), 0}
	ecCenter := mastVecAdd(reteCenter, mastVecScale(ecOffsetDir, r*0.16))
	gilt.addRing(ecCenter, axisZ, dirX, r*0.50, r*0.068, r*0.032, 32)
	// Zodiac division ticks on ecliptic ring.
	for i := 0; i < 12; i++ {
		ang := rotRad + float64(i)*(2*math.Pi/12)
		rd := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		td := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		p := mastVecAdd(ecCenter, mastVecScale(rd, r*0.50))
		inlay.addOrientedBox([3]float64{p[0], p[1], reteZ + r*0.018}, rd, td, axisZ, [3]float64{r * 0.034, r * 0.009, r * 0.008})
	}

	// Openwork equatorial bridge bar connecting outer rete to hub.
	barU := [3]float64{math.Cos(rotRad), math.Sin(rotRad), 0}
	barV := [3]float64{-math.Sin(rotRad), math.Cos(rotRad), 0}
	gilt.addOrientedBox(reteCenter, barU, barV, axisZ, [3]float64{r * 0.78, r * 0.028, r * 0.014})

	// 9 flame-shaped star pointers projecting from the rete/ecliptic.
	starCount := 9
	for i := 0; i < starCount; i++ {
		ang := rotRad + float64(i)*(2*math.Pi/float64(starCount)) + (rng.Float64()-0.5)*0.22
		dir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		base := mastVecAdd(reteCenter, mastVecScale(dir, r*0.76))
		tipLen := r * (0.20 + rng.Float64()*0.18)
		tip := mastVecSub(base, mastVecScale(dir, tipLen))
		gilt.addTaperedPointer(base, tip, axisZ, r*0.048, r*0.024)
		if glow {
			crystal.addOctahedron([3]float64{tip[0], tip[1], reteZ + r*0.014}, r*0.022, r*0.022, r*0.028)
		}
	}

	// Pivoting alidade sighting rule on the back face (and front rule arm).
	alidadeAngle := rotRad + 0.65
	alU := [3]float64{math.Cos(alidadeAngle), math.Sin(alidadeAngle), 0}
	alV := [3]float64{-math.Sin(alidadeAngle), math.Cos(alidadeAngle), 0}
	backRuleZ := c[2] - plateThick*0.5 - r*0.035
	backCenter := [3]float64{c[0], c[1], backRuleZ}
	gilt.addOrientedBox(backCenter, alU, alV, axisZ, [3]float64{r * 0.96, r * 0.055, r * 0.018})
	// Tapered pointer tips on both ends of the alidade.
	for _, side := range []float64{-1, 1} {
		tipBase := mastVecAdd(backCenter, mastVecScale(alU, side*r*0.92))
		tipEnd := mastVecAdd(backCenter, mastVecScale(alU, side*r*1.04))
		gilt.addTaperedPointer(tipBase, tipEnd, axisZ, r*0.052, r*0.018)

		// Twin slotted pinnule sighting vanes rising along -Z.
		vanePos := mastVecAdd([3]float64{c[0], c[1], backRuleZ - r*0.10}, mastVecScale(alU, side*r*0.58))
		gilt.addOrientedBox(vanePos, alU, alV, axisZ, [3]float64{r * 0.014, r * 0.065, r * 0.095})
		inlay.addOrientedBox(mastVecAdd(vanePos, [3]float64{0, 0, -r * 0.01}), alU, alV, axisZ, [3]float64{r * 0.018, r * 0.018, r * 0.022})
	}

	// Engraved degree ring on the back face of the mater.
	inlay.addRing([3]float64{c[0], c[1], c[2] - plateThick*0.5 - r*0.004}, axisZ, dirX, r*0.86, r*0.12, r*0.008, 36)

	// Central axle pin and horse-wedge (al-faras).
	body.addCylinder(
		[3]float64{c[0], c[1], backRuleZ - r*0.07},
		[3]float64{c[0], c[1], reteZ + r*0.09},
		r*0.048, r*0.042, 16, true, true,
	)
	gilt.addDisc([3]float64{c[0], c[1], reteZ + r*0.045}, axisZ, dirX, r*0.095, r*0.024, 18)
	// Horse-pin wedge passing transversely through the front pin.
	wedgePos := [3]float64{c[0], c[1], reteZ + r*0.075}
	gilt.addOrientedBox(wedgePos, [3]float64{0.94, 0.34, 0}, [3]float64{-0.34, 0.94, 0}, axisZ, [3]float64{r * 0.14, r * 0.032, r * 0.018})
}

// mastBuildMariner builds a heavy cast-bronze openwork 4-spoke nautical sea astrolabe.
func mastBuildMariner(body, inlay, gilt, crystal *mastBuilder, rotRad float64, glow bool, rng *rand.Rand) {
	c := [3]float64{0, 0, 0}
	axisZ := [3]float64{0, 0, 1}
	dirX := [3]float64{1, 0, 0}
	r := 0.135

	// Heavy cast outer bronze ring (rectangular beveled cross-section).
	ringWidth := r * 0.18
	ringThick := r * 0.16
	body.addRing(c, axisZ, dirX, r-ringWidth*0.5, ringWidth, ringThick, 48)
	// Chamfered bronze lip moldings on front and back.
	gilt.addTorus([3]float64{0, 0, ringThick * 0.48}, axisZ, dirX, r-ringWidth*0.08, r*0.016, 44, 8)
	gilt.addTorus([3]float64{0, 0, -ringThick * 0.48}, axisZ, dirX, r-ringWidth*0.08, r*0.016, 44, 8)

	// Weighted ballast bottom crescent counterweight (-Y) for stability in sea wind.
	inlay.addTorusArc(c, axisZ, dirX, r-ringWidth*0.52, r*0.105, -math.Pi*0.78, -math.Pi*0.22, 24, 12, true)
	for i := -2; i <= 2; i++ {
		ang := -math.Pi*0.5 + float64(i)*0.20
		pos := [3]float64{math.Cos(ang) * (r - ringWidth*0.5), math.Sin(ang) * (r - ringWidth*0.5), ringThick * 0.56}
		gilt.addSphere(pos, r*0.022, 8, 6)
		gilt.addSphere([3]float64{pos[0], pos[1], -pos[2]}, r*0.022, 8, 6)
	}

	// Openwork 4-spoke cruciform arms leaving 4 wind-passing quadrants.
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2)
		u := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		v := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		spokeMid := mastVecScale(u, r*0.44)
		body.addOrientedBox(spokeMid, u, v, axisZ, [3]float64{r * 0.44, r * 0.068, ringThick * 0.44})
		// Raised central rib on each spoke.
		inlay.addOrientedBox(spokeMid, u, v, axisZ, [3]float64{r * 0.40, r * 0.024, ringThick * 0.52})
	}

	// Engraved degree ticks along upper quadrants.
	for i := 0; i <= 18; i++ {
		ang := float64(i) * (math.Pi / 18)
		u := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		v := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		p := mastVecScale(u, r-ringWidth*0.5)
		inlay.addOrientedBox([3]float64{p[0], p[1], ringThick*0.5 + r*0.005}, u, v, axisZ, [3]float64{ringWidth * 0.38, r * 0.011, r * 0.008})
		if glow && i%3 == 0 {
			crystal.addOctahedron([3]float64{p[0], p[1], ringThick*0.5 + r*0.018}, r*0.016, r*0.016, r*0.022)
		}
	}

	// Heavy nautical suspension lug and thumb ring at +Y.
	body.addOrientedBox([3]float64{0, r + r*0.06, 0}, dirX, [3]float64{0, 1, 0}, axisZ, [3]float64{r * 0.14, r * 0.10, ringThick * 0.48})
	gilt.addCylinder([3]float64{0, r + r*0.14, 0}, [3]float64{0, r + r*0.24, 0}, r*0.036, r*0.030, 12, true, true)
	gilt.addTorus([3]float64{0, r + r*0.40, 0}, axisZ, dirX, r*0.17, r*0.032, 28, 10)

	// Central heavy hub boss.
	body.addDisc(c, axisZ, dirX, r*0.20, ringThick*1.15, 24)
	gilt.addCylinder([3]float64{0, 0, -ringThick * 0.88}, [3]float64{0, 0, ringThick * 0.88}, r*0.065, r*0.065, 16, true, true)

	// Pivoting alidade sighting bar with twin tall pinhole pinnules.
	alU := [3]float64{math.Cos(rotRad), math.Sin(rotRad), 0}
	alV := [3]float64{-math.Sin(rotRad), math.Cos(rotRad), 0}
	alZ := ringThick*0.5 + r*0.048
	alCenter := [3]float64{0, 0, alZ}
	gilt.addOrientedBox(alCenter, alU, alV, axisZ, [3]float64{r * 0.94, r * 0.062, r * 0.026})

	for _, side := range []float64{-1, 1} {
		// Tapered pointer tips.
		base := mastVecAdd(alCenter, mastVecScale(alU, side*r*0.92))
		tip := mastVecAdd(alCenter, mastVecScale(alU, side*r*1.04))
		gilt.addTaperedPointer(base, tip, axisZ, r*0.056, r*0.024)

		// Tall nautical pinhole pinnule vanes set close to center for stability.
		vaneOffset := r * (0.44 + rng.Float64()*0.04)
		vanePos := mastVecAdd([3]float64{0, 0, alZ + r*0.11}, mastVecScale(alU, side*vaneOffset))
		gilt.addOrientedBox(vanePos, alU, alV, axisZ, [3]float64{r * 0.018, r * 0.075, r * 0.11})
		inlay.addOrientedBox(mastVecAdd(vanePos, [3]float64{0, 0, r * 0.02}), alU, alV, axisZ, [3]float64{r * 0.022, r * 0.020, r * 0.020})
	}
}

// mastBuildSpherical builds a 3D nested concentric gimbaled brass astrolabe with
// a central celestial orb and tilted meridian arc on a turned pedestal.
func mastBuildSpherical(body, inlay, gilt, stand, crystal *mastBuilder, rotRad float64, rings int, glow bool, rng *rand.Rand) {
	// Turned walnut pedestal base.
	pedH := 0.17
	stand.addLathe(0, 0, [][2]float64{
		{0.115, 0.000},
		{0.115, 0.014},
		{0.098, 0.026},
		{0.088, 0.036},
		{0.046, 0.052},
		{0.032, 0.078},
		{0.042, 0.105},
		{0.028, 0.132},
		{0.038, 0.155},
		{0.030, pedH},
	}, 28, true, true)

	// Brass collar rings on pedestal.
	body.addTorus([3]float64{0, 0.036, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.088, 0.006, 28, 8)
	body.addTorus([3]float64{0, pedH, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.034, 0.007, 24, 8)

	outerR := 0.175
	centerY := pedH + outerR + 0.022
	center := [3]float64{0, centerY, 0}

	// Stationary horizontal brass horizon ring supported by 4 curved quadrant brackets.
	horizonR := outerR * 1.14
	body.addRing(center, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, horizonR, 0.024, 0.011, 48)
	inlay.addRing([3]float64{0, centerY + 0.006, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, horizonR, 0.015, 0.003, 48)
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2)
		dir := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		pBot := [3]float64{dir[0] * 0.028, pedH - 0.005, dir[2] * 0.028}
		pMid := [3]float64{dir[0] * (horizonR * 0.72), pedH + (centerY-pedH)*0.48, dir[2] * (horizonR * 0.72)}
		pTop := [3]float64{dir[0] * horizonR, centerY - 0.005, dir[2] * horizonR}
		body.addCylinder(pBot, pMid, 0.008, 0.007, 10, true, true)
		body.addCylinder(pMid, pTop, 0.007, 0.007, 10, true, true)
		gilt.addSphere(pMid, 0.010, 8, 6)
	}

	// Stationary vertical meridian ring anchored at bottom pedestal cup.
	body.addRing(center, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, outerR*1.03, 0.016, 0.012, 48)
	body.addCylinder([3]float64{0, pedH, 0}, [3]float64{0, centerY - outerR*1.02, 0}, 0.018, 0.014, 14, true, true)
	// Top celestial finial knob.
	gilt.addCylinder([3]float64{0, centerY + outerR*1.03, 0}, [3]float64{0, centerY + outerR*1.20, 0}, 0.010, 0.004, 12, true, true)
	gilt.addSphere([3]float64{0, centerY + outerR*1.22, 0}, 0.014, 12, 8)

	// Polar axis tilted 23.5 degrees.
	tilt := 23.5 * math.Pi / 180.0
	polarAxis := [3]float64{math.Sin(tilt), math.Cos(tilt), 0}
	gilt.addCylinder(
		mastVecAdd(center, mastVecScale(polarAxis, -outerR*1.03)),
		mastVecAdd(center, mastVecScale(polarAxis, outerR*1.03)),
		0.005, 0.005, 10, true, true,
	)

	// Nested concentric gimbaled rings (2..5).
	for i := 0; i < rings; i++ {
		frac := 1.0 - float64(i+1)*0.155
		if frac < 0.34 {
			frac = 0.34
		}
		rr := outerR * frac

		yaw := rotRad + float64(i)*0.72 + (rng.Float64()-0.5)*0.18
		pitch := tilt + float64(i)*0.52 + 0.30
		axis := mastVecNorm([3]float64{
			math.Sin(pitch) * math.Cos(yaw),
			math.Cos(pitch),
			math.Sin(pitch) * math.Sin(yaw),
		})
		ref := mastOrthoRef(axis)

		target := body
		if i%2 == 1 {
			target = gilt
		}
		target.addRing(center, axis, ref, rr, 0.013, 0.009, 40)

		// Gimbal pivot pins connecting to outer frame.
		perp := mastVecNorm(mastVecCross(axis, ref))
		for _, side := range []float64{-1, 1} {
			p0 := mastVecAdd(center, mastVecScale(perp, side*rr))
			p1 := mastVecAdd(center, mastVecScale(perp, side*(rr+0.022)))
			gilt.addCylinder(p0, p1, 0.0045, 0.0045, 8, true, true)
		}

		// Degree studs around ring.
		for t := 0; t < 8; t++ {
			a := float64(t) * (2 * math.Pi / 8)
			d := mastVecAdd(mastVecScale(ref, math.Cos(a)), mastVecScale(perp, math.Sin(a)))
			p := mastVecAdd(center, mastVecScale(d, rr+0.006))
			inlay.addSphere(p, 0.0045, 6, 4)
		}
	}

	// Central celestial orb with equatorial gilt band.
	orbR := outerR * 0.21
	if glow {
		crystal.addSphere(center, orbR, 24, 14)
	} else {
		gilt.addSphere(center, orbR, 24, 14)
	}
	gilt.addTorus(center, polarAxis, mastOrthoRef(polarAxis), orbR*1.04, 0.0045, 24, 8)
}

// mastBuildArcane builds a wizard/fantasy gilded celestial astrolabe with glowing
// star-crystal nodes and a rune-etched outer halo.
func mastBuildArcane(body, inlay, gilt, stand, crystal *mastBuilder, rotRad float64, rings int, glow bool, rng *rand.Rand) {
	// Octagonal stepped altar stone base.
	baseH := 0.14
	stand.addLathe(0, 0, [][2]float64{
		{0.185, 0.000},
		{0.185, 0.032},
		{0.162, 0.044},
		{0.152, 0.088},
		{0.120, 0.106},
		{0.105, baseH},
	}, 8, true, true)

	// Gilded base trim collar.
	gilt.addRing([3]float64{0, 0.036, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.168, 0.014, 0.010, 8)
	body.addRing([3]float64{0, baseH, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.102, 0.022, 0.018, 16)

	haloR := 0.24
	centerY := baseH + haloR + 0.075
	center := [3]float64{0, centerY, 0}

	// 3 sweeping arcane brass claw struts rising from the altar base to the outer halo.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3) + math.Pi/6
		dir := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		p0 := [3]float64{dir[0] * 0.11, baseH - 0.01, dir[2] * 0.11}
		p1 := [3]float64{dir[0] * 0.19, baseH + 0.10, dir[2] * 0.19}
		p2 := [3]float64{dir[0] * (haloR * 0.72), centerY - haloR*0.66, dir[2] * (haloR * 0.72)}
		body.addCylinder(p0, p1, 0.014, 0.011, 10, true, true)
		body.addCylinder(p1, p2, 0.011, 0.009, 10, true, true)
		gilt.addSphere(p1, 0.015, 10, 6)
		if glow {
			crystal.addOctahedron(mastVecAdd(p1, [3]float64{0, 0.024, 0}), 0.012, 0.022, 0.012)
		}
	}

	// Rune-etched outer halo ring (in XY plane).
	axisZ := [3]float64{0, 0, 1}
	dirX := [3]float64{1, 0, 0}
	inlay.addRing(center, axisZ, dirX, haloR, 0.036, 0.018, 48)
	gilt.addTorus(center, axisZ, dirX, haloR+0.019, 0.008, 48, 8)
	gilt.addTorus(center, axisZ, dirX, haloR-0.019, 0.008, 48, 8)

	// 12 raised rune tablets and cardinal star-crystal nodes around the outer halo.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2 * math.Pi / 12)
		u := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		v := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		pos := mastVecAdd(center, mastVecScale(u, haloR))
		runeTarget := gilt
		if glow {
			runeTarget = crystal
		}
		runeTarget.addOrientedBox(mastVecAdd(pos, [3]float64{0, 0, 0.011}), u, v, axisZ, [3]float64{0.012, 0.018, 0.005})
		runeTarget.addOrientedBox(mastVecAdd(pos, [3]float64{0, 0, -0.011}), u, v, axisZ, [3]float64{0.012, 0.018, 0.005})

		// Cardinal outer star-crystal spikes.
		if i%3 == 0 {
			spikePos := mastVecAdd(center, mastVecScale(u, haloR+0.044))
			gilt.addTaperedPointer(mastVecAdd(center, mastVecScale(u, haloR+0.018)), mastVecAdd(center, mastVecScale(u, haloR+0.075)), axisZ, 0.022, 0.014)
			if glow {
				crystal.addOctahedron(spikePos, 0.016, 0.016, 0.016)
			}
		}
	}

	// Concentric rotating arcane gimbal rings (2..5).
	for i := 0; i < rings; i++ {
		frac := 0.80 - float64(i)*0.135
		if frac < 0.30 {
			frac = 0.30
		}
		rr := haloR * frac
		yaw := rotRad + float64(i)*0.88 + (rng.Float64()-0.5)*0.20
		pitch := 0.48 + float64(i)*0.45
		axis := mastVecNorm([3]float64{
			math.Sin(pitch) * math.Cos(yaw),
			math.Cos(pitch),
			math.Sin(pitch) * math.Sin(yaw),
		})
		ref := mastOrthoRef(axis)
		perp := mastVecNorm(mastVecCross(axis, ref))

		ringBuilder := body
		if i%2 == 0 {
			ringBuilder = gilt
		}
		ringBuilder.addRing(center, axis, ref, rr, 0.016, 0.010, 40)

		// Star-pointer fins and orbiting crystal nodes along each arcane ring.
		for k := 0; k < 2; k++ {
			a := rotRad*1.3 + float64(i)*1.1 + float64(k)*math.Pi
			d := mastVecAdd(mastVecScale(ref, math.Cos(a)), mastVecScale(perp, math.Sin(a)))
			nodePos := mastVecAdd(center, mastVecScale(d, rr))
			tipPos := mastVecAdd(center, mastVecScale(d, rr-0.036))
			gilt.addTaperedPointer(nodePos, tipPos, axis, 0.016, 0.010)
			if glow {
				crystal.addOctahedron(nodePos, 0.013, 0.013, 0.013)
			}
		}
	}

	// Floating faceted arcane core crystal and thin gilded orbit collar.
	coreTarget := gilt
	if glow {
		coreTarget = crystal
	}
	coreTarget.addOctahedron(center, 0.042, 0.068, 0.042)
	gilt.addTorus(center, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.056, 0.0045, 24, 8)
}

// mastBuildPedestal builds a planispheric brass astrolabe mounted upright on a
// turned walnut-and-brass library display cradle.
func mastBuildPedestal(body, inlay, gilt, stand, crystal *mastBuilder, rotRad float64, glow bool, rng *rand.Rand) {
	// Turned walnut library base and pedestal column.
	pedH := 0.18
	stand.addLathe(0, 0, [][2]float64{
		{0.125, 0.000},
		{0.125, 0.018},
		{0.108, 0.030},
		{0.095, 0.042},
		{0.044, 0.058},
		{0.030, 0.092},
		{0.042, 0.124},
		{0.028, 0.155},
		{0.036, pedH},
	}, 32, true, true)

	// Brass collars on the walnut stand.
	body.addTorus([3]float64{0, 0.042, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.095, 0.006, 32, 8)
	body.addTorus([3]float64{0, pedH, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.036, 0.007, 24, 8)

	r := 0.13
	centerY := pedH + r + 0.032
	center := [3]float64{0, centerY, 0}

	// U-shaped brass yoke cradle gripping the left and right edges of the astrolabe.
	yokeR := r + 0.022
	body.addTorusArc(center, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, yokeR, 0.009, -math.Pi, 0, 28, 10, true)
	body.addCylinder([3]float64{0, pedH, 0}, [3]float64{0, centerY - yokeR, 0}, 0.016, 0.012, 14, true, true)

	// Side thumbscrew trunnions clamping the astrolabe rim.
	for _, side := range []float64{-1, 1} {
		pIn := [3]float64{side * (r - 0.004), centerY, 0}
		pOut := [3]float64{side * (yokeR + 0.024), centerY, 0}
		gilt.addCylinder(pIn, pOut, 0.008, 0.008, 10, true, true)
		gilt.addDisc(pOut, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, 0.016, 0.008, 14)
	}

	// Full planispheric astrolabe mounted upright inside the cradle.
	mastBuildPlanispheric(body, inlay, gilt, crystal, center, r, rotRad, glow, rng)
}

// mastBuildMonument builds a large architectural observatory floor astrolabe with
// a stepped stone plinth and tall bronze ring frame.
func mastBuildMonument(body, inlay, gilt, stand, crystal *mastBuilder, rotRad float64, glow bool, rng *rand.Rand) {
	// Broad 3-tier stepped octagonal stone plinth.
	plinthH := 0.56
	stand.addLathe(0, 0, [][2]float64{
		{1.05, 0.00},
		{1.05, 0.18},
		{0.96, 0.20},
		{0.84, 0.20},
		{0.84, 0.38},
		{0.76, 0.40},
		{0.64, 0.40},
		{0.64, plinthH},
	}, 8, true, true)

	// Bronze anchor ring and cardinal plates on the top plinth tier.
	inlay.addRing([3]float64{0, plinthH + 0.015, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, 0.56, 0.11, 0.03, 24)
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2)
		u := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		v := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
		pos := [3]float64{u[0] * 0.72, 0.405, u[2] * 0.72}
		inlay.addOrientedBox(pos, u, [3]float64{0, 1, 0}, v, [3]float64{0.08, 0.015, 0.09})
	}

	ringR := 0.92
	centerY := plinthH + ringR + 0.24
	center := [3]float64{0, centerY, 0}
	axisZ := [3]float64{0, 0, 1}
	dirX := [3]float64{1, 0, 0}

	// Twin monumental bronze support piers with buttress ribs rising from the plinth.
	for _, side := range []float64{-1, 1} {
		px := side * 0.50
		body.addCylinder([3]float64{px, plinthH, 0}, [3]float64{side * (ringR * 0.86), centerY - ringR*0.48, 0}, 0.085, 0.062, 14, true, true)
		body.addBox([3]float64{px, plinthH + 0.04, 0}, [3]float64{0.24, 0.08, 0.24})
		// Fore/aft stabilizing buttresses.
		for _, bz := range []float64{-1, 1} {
			body.addCylinder(
				[3]float64{px * 0.82, plinthH + 0.02, bz * 0.34},
				[3]float64{side * (ringR * 0.76), centerY - ringR*0.58, 0},
				0.048, 0.038, 10, true, true,
			)
		}
	}
	// Central bronze pedestal column supporting bottom of the meridian ring.
	body.addCylinder([3]float64{0, plinthH, 0}, [3]float64{0, centerY - ringR, 0}, 0.12, 0.085, 16, true, true)

	// Tall architectural outer bronze meridian ring & inlaid degree plates.
	body.addRing(center, axisZ, dirX, ringR, 0.12, 0.09, 56)
	inlay.addRing([3]float64{0, centerY, 0.048}, axisZ, dirX, ringR, 0.075, 0.012, 56)
	inlay.addRing([3]float64{0, centerY, -0.048}, axisZ, dirX, ringR, 0.075, 0.012, 56)

	// Horizontal bronze observatory horizon ring intersecting the meridian frame.
	body.addRing(center, [3]float64{0, 1, 0}, dirX, ringR*0.98, 0.09, 0.065, 56)
	for i := 0; i < 24; i++ {
		ang := float64(i) * (2 * math.Pi / 24)
		u := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		v := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		p := mastVecAdd(center, mastVecScale(u, ringR))
		gilt.addOrientedBox([3]float64{p[0], p[1], 0.056}, u, v, axisZ, [3]float64{0.042, 0.012, 0.010})
		gilt.addOrientedBox([3]float64{p[0], p[1], -0.056}, u, v, axisZ, [3]float64{0.042, 0.012, 0.010})
	}

	// Monumental nested ecliptic ring (rotated by rotRad).
	ecAxis := mastVecNorm([3]float64{math.Sin(rotRad) * 0.42, math.Cos(rotRad) * 0.35, 0.84})
	ecRef := mastOrthoRef(ecAxis)
	ecPerp := mastVecNorm(mastVecCross(ecAxis, ecRef))
	gilt.addRing(center, ecAxis, ecRef, ringR*0.76, 0.075, 0.045, 48)

	// Openwork star-pointer truss bars around the ecliptic ring.
	for i := 0; i < 8; i++ {
		ang := rotRad + float64(i)*(2*math.Pi/8) + (rng.Float64()-0.5)*0.12
		d := mastVecAdd(mastVecScale(ecRef, math.Cos(ang)), mastVecScale(ecPerp, math.Sin(ang)))
		base := mastVecAdd(center, mastVecScale(d, ringR*0.73))
		tip := mastVecAdd(center, mastVecScale(d, ringR*0.50))
		gilt.addTaperedPointer(base, tip, ecAxis, 0.065, 0.032)
		if glow {
			crystal.addOctahedron(tip, 0.028, 0.028, 0.028)
		}
	}

	// Giant pivoting sighting alidade bar across the monument.
	alU := [3]float64{math.Cos(rotRad), math.Sin(rotRad), 0}
	alV := [3]float64{-math.Sin(rotRad), math.Cos(rotRad), 0}
	gilt.addOrientedBox(center, alU, alV, axisZ, [3]float64{ringR * 0.90, 0.048, 0.034})
	for _, side := range []float64{-1, 1} {
		vanePos := mastVecAdd(center, mastVecScale(alU, side*ringR*0.62))
		gilt.addOrientedBox(mastVecAdd(vanePos, [3]float64{0, 0, 0.08}), alU, alV, axisZ, [3]float64{0.024, 0.085, 0.12})
	}

	// Polar axis shaft, central armillary core, and crowning observatory spire finial.
	tilt := 23.5 * math.Pi / 180.0
	polar := [3]float64{math.Sin(tilt), math.Cos(tilt), 0}
	body.addCylinder(
		mastVecAdd(center, mastVecScale(polar, -ringR*0.95)),
		mastVecAdd(center, mastVecScale(polar, ringR*0.95)),
		0.026, 0.026, 12, true, true,
	)
	if glow {
		crystal.addSphere(center, 0.13, 24, 14)
	} else {
		gilt.addSphere(center, 0.13, 24, 14)
	}
	gilt.addCylinder([3]float64{0, centerY + ringR + 0.04, 0}, [3]float64{0, centerY + ringR + 0.34, 0}, 0.042, 0.010, 14, true, true)
	gilt.addSphere([3]float64{0, centerY + ringR + 0.36, 0}, 0.048, 14, 10)
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers
// -----------------------------------------------------------------------------

type mastBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mastBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mastVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mastBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mastBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mastBuilder) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	n := mastVecNorm(mastVecCross(mastVecSub(p1, p0), mastVecSub(p2, p0)))
	v0 := b.addVert(p0, n, 0, 0)
	v1 := b.addVert(p1, n, 1, 0)
	v2 := b.addVert(p2, n, 1, 1)
	v3 := b.addVert(p3, n, 0, 1)
	b.addQuad(v0, v1, v2, v3)
}

func (b *mastBuilder) addFlatTri(p0, p1, p2 [3]float64) {
	n := mastVecNorm(mastVecCross(mastVecSub(p1, p0), mastVecSub(p2, p0)))
	v0 := b.addVert(p0, n, 0, 0)
	v1 := b.addVert(p1, n, 1, 0)
	v2 := b.addVert(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

func (b *mastBuilder) addBox(center, size [3]float64) {
	b.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{size[0] * 0.5, size[1] * 0.5, size[2] * 0.5})
}

func (b *mastBuilder) addOrientedBox(center, u, v, w, half [3]float64) {
	u = mastVecNorm(u)
	v = mastVecNorm(v)
	w = mastVecNorm(w)
	if mastVecDot(mastVecCross(u, v), w) < 0 {
		w = mastVecScale(w, -1)
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return mastVecAdd(center, mastVecAdd(
			mastVecScale(u, sx*half[0]),
			mastVecAdd(mastVecScale(v, sy*half[1]), mastVecScale(w, sz*half[2])),
		))
	}
	// +W, -W, +U, -U, +V, -V faces with outward CCW winding.
	b.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))
	b.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1))
	b.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))
	b.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1))
	b.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))
	b.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1))
}

func (b *mastBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	d := mastVecSub(p1, p0)
	length := mastVecLen(d)
	if length < 1e-9 {
		return
	}
	axis := mastVecScale(d, 1.0/length)
	u := mastOrthoRef(axis)
	v := mastVecNorm(mastVecCross(axis, u))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2 * math.Pi
		rad := mastVecAdd(mastVecScale(u, math.Cos(ang)), mastVecScale(v, math.Sin(ang)))
		n := mastVecNorm(mastVecAdd(rad, mastVecScale(axis, slope)))
		ring0[i] = b.addVert(mastVecAdd(p0, mastVecScale(rad, r0)), n, f, 0)
		ring1[i] = b.addVert(mastVecAdd(p1, mastVecScale(rad, r1)), n, f, 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		n0 := mastVecScale(axis, -1)
		c0 := b.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			rad := mastVecAdd(mastVecScale(u, math.Cos(ang)), mastVecScale(v, math.Sin(ang)))
			capVerts[i] = b.addVert(mastVecAdd(p0, mastVecScale(rad, r0)), n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			b.addTri(c0, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		c1 := b.addVert(p1, axis, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			rad := mastVecAdd(mastVecScale(u, math.Cos(ang)), mastVecScale(v, math.Sin(ang)))
			capVerts[i] = b.addVert(mastVecAdd(p1, mastVecScale(rad, r1)), axis, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			b.addTri(c1, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func (b *mastBuilder) addDisc(center, axis, refDir [3]float64, radius, thickness float64, segs int) {
	axis = mastVecNorm(axis)
	p0 := mastVecAdd(center, mastVecScale(axis, -thickness*0.5))
	p1 := mastVecAdd(center, mastVecScale(axis, thickness*0.5))
	_ = refDir
	b.addCylinder(p0, p1, radius, radius, segs, true, true)
}

// addStep adds the level ring between two radii of a lathe, facing up when the profile steps inwards.
func (b *mastBuilder) addStep(cx, y, cz, r0, r1 float64, segs int) {
	n := [3]float64{0, 1, 0}
	if r1 > r0 {
		n[1] = -1
	}
	u := mastOrthoRef([3]float64{0, 1, 0})
	v := mastVecNorm(mastVecCross([3]float64{0, 1, 0}, u))
	inner, outer := make([]uint32, segs+1), make([]uint32, segs+1)
	for i := range inner {
		f := float64(i) / float64(segs)
		rad := mastVecAdd(mastVecScale(u, math.Cos(f*2*math.Pi)), mastVecScale(v, math.Sin(f*2*math.Pi)))
		c := [3]float64{cx, y, cz}
		inner[i] = b.addVert(mastVecAdd(c, mastVecScale(rad, r0)), n, f, 0)
		outer[i] = b.addVert(mastVecAdd(c, mastVecScale(rad, r1)), n, f, 1)
	}
	for i := range segs {
		b.addQuad(inner[i], inner[i+1], outer[i+1], outer[i])
	}
}

func (b *mastBuilder) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for s := 0; s < len(profile)-1; s++ {
		r0, y0 := profile[s][0], profile[s][1]
		r1, y1 := profile[s+1][0], profile[s+1][1]
		if math.Abs(y1-y0) < 1e-9 {
			b.addStep(cx, y0, cz, r0, r1, segs)
			continue
		}
		b.addCylinder([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r0, r1, segs, s == 0 && capBottom, s == len(profile)-2 && capTop)
	}
}

func (b *mastBuilder) addRing(center, axis, refDir [3]float64, majorR, radialThick, axialThick float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis = mastVecNorm(axis)
	u := mastVecSub(refDir, mastVecScale(axis, mastVecDot(refDir, axis)))
	if mastVecLen(u) < 1e-6 {
		u = mastOrthoRef(axis)
	} else {
		u = mastVecNorm(u)
	}
	v := mastVecNorm(mastVecCross(axis, u))

	rIn := majorR - radialThick*0.5
	rOut := majorR + radialThick*0.5
	if rIn < 1e-5 {
		rIn = 1e-5
	}
	hz := axialThick * 0.5

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		d0 := mastVecAdd(mastVecScale(u, math.Cos(a0)), mastVecScale(v, math.Sin(a0)))
		d1 := mastVecAdd(mastVecScale(u, math.Cos(a1)), mastVecScale(v, math.Sin(a1)))

		p0OutTop := mastVecAdd(center, mastVecAdd(mastVecScale(d0, rOut), mastVecScale(axis, hz)))
		p1OutTop := mastVecAdd(center, mastVecAdd(mastVecScale(d1, rOut), mastVecScale(axis, hz)))
		p0OutBot := mastVecAdd(center, mastVecAdd(mastVecScale(d0, rOut), mastVecScale(axis, -hz)))
		p1OutBot := mastVecAdd(center, mastVecAdd(mastVecScale(d1, rOut), mastVecScale(axis, -hz)))

		p0InTop := mastVecAdd(center, mastVecAdd(mastVecScale(d0, rIn), mastVecScale(axis, hz)))
		p1InTop := mastVecAdd(center, mastVecAdd(mastVecScale(d1, rIn), mastVecScale(axis, hz)))
		p0InBot := mastVecAdd(center, mastVecAdd(mastVecScale(d0, rIn), mastVecScale(axis, -hz)))
		p1InBot := mastVecAdd(center, mastVecAdd(mastVecScale(d1, rIn), mastVecScale(axis, -hz)))

		// Outer, inner, top (+axis), bottom (-axis) quads.
		b.addFlatQuad(p0OutBot, p1OutBot, p1OutTop, p0OutTop)
		b.addFlatQuad(p1InBot, p0InBot, p0InTop, p1InTop)
		b.addFlatQuad(p0InTop, p0OutTop, p1OutTop, p1InTop)
		b.addFlatQuad(p0OutBot, p0InBot, p1InBot, p1OutBot)
	}
}

func (b *mastBuilder) addTorus(center, axis, refDir [3]float64, majorR, tubeR float64, majorSegs, minorSegs int) {
	b.addTorusArc(center, axis, refDir, majorR, tubeR, 0, 2*math.Pi, majorSegs, minorSegs, false)
}

func (b *mastBuilder) addTorusArc(center, axis, refDir [3]float64, majorR, tubeR, startAng, endAng float64, majorSegs, minorSegs int, capEnds bool) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 3 {
		minorSegs = 3
	}
	axis = mastVecNorm(axis)
	u := mastVecSub(refDir, mastVecScale(axis, mastVecDot(refDir, axis)))
	if mastVecLen(u) < 1e-6 {
		u = mastOrthoRef(axis)
	} else {
		u = mastVecNorm(u)
	}
	v := mastVecNorm(mastVecCross(axis, u))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		fu := float64(i) / float64(majorSegs)
		theta := startAng + fu*(endAng-startAng)
		radDir := mastVecAdd(mastVecScale(u, math.Cos(theta)), mastVecScale(v, math.Sin(theta)))
		ringCenter := mastVecAdd(center, mastVecScale(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			fv := float64(j) / float64(minorSegs)
			phi := fv * 2 * math.Pi
			n := mastVecAdd(mastVecScale(radDir, math.Cos(phi)), mastVecScale(axis, math.Sin(phi)))
			p := mastVecAdd(ringCenter, mastVecScale(n, tubeR))
			row[j] = b.addVert(p, n, fu, fv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			b.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}

	if capEnds {
		for _, endIdx := range []int{0, 1} {
			theta := startAng
			sign := -1.0
			if endIdx == 1 {
				theta = endAng
				sign = 1.0
			}
			radDir := mastVecAdd(mastVecScale(u, math.Cos(theta)), mastVecScale(v, math.Sin(theta)))
			tanDir := mastVecNorm(mastVecScale(mastVecCross(axis, radDir), sign))
			ringCenter := mastVecAdd(center, mastVecScale(radDir, majorR))
			cID := b.addVert(ringCenter, tanDir, 0.5, 0.5)
			capRing := make([]uint32, minorSegs)
			for j := 0; j < minorSegs; j++ {
				phi := float64(j) * 2 * math.Pi / float64(minorSegs)
				n := mastVecAdd(mastVecScale(radDir, math.Cos(phi)), mastVecScale(axis, math.Sin(phi)))
				p := mastVecAdd(ringCenter, mastVecScale(n, tubeR))
				capRing[j] = b.addVert(p, tanDir, 0.5+0.5*math.Cos(phi), 0.5+0.5*math.Sin(phi))
			}
			for j := 0; j < minorSegs; j++ {
				if endIdx == 0 {
					b.addTri(cID, capRing[j], capRing[(j+1)%minorSegs])
				} else {
					b.addTri(cID, capRing[(j+1)%minorSegs], capRing[j])
				}
			}
		}
	}
}

func (b *mastBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 4 {
		slices = 4
	}
	if stacks < 2 {
		stacks = 2
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		fv := float64(i) / float64(stacks)
		phi := fv * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			fu := float64(j) / float64(slices)
			theta := fu * 2 * math.Pi
			n := [3]float64{sp * math.Cos(theta), cp, sp * math.Sin(theta)}
			p := mastVecAdd(center, mastVecScale(n, radius))
			row[j] = b.addVert(p, n, fu, fv)
		}
		grid[i] = row
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			b.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (b *mastBuilder) addOctahedron(center [3]float64, rx, ry, rz float64) {
	top := [3]float64{center[0], center[1] + ry, center[2]}
	bot := [3]float64{center[0], center[1] - ry, center[2]}
	px := [3]float64{center[0] + rx, center[1], center[2]}
	nx := [3]float64{center[0] - rx, center[1], center[2]}
	pz := [3]float64{center[0], center[1], center[2] + rz}
	nz := [3]float64{center[0], center[1], center[2] - rz}

	b.addFlatTri(top, pz, px)
	b.addFlatTri(top, px, nz)
	b.addFlatTri(top, nz, nx)
	b.addFlatTri(top, nx, pz)

	b.addFlatTri(bot, px, pz)
	b.addFlatTri(bot, nz, px)
	b.addFlatTri(bot, nx, nz)
	b.addFlatTri(bot, pz, nx)
}

func (b *mastBuilder) addTaperedPointer(base, tip, up [3]float64, baseWidth, thickness float64) {
	dir := mastVecSub(tip, base)
	if mastVecLen(dir) < 1e-7 {
		return
	}
	u := mastVecNorm(dir)
	w := mastVecNorm(up)
	v := mastVecCross(w, u)
	if mastVecLen(v) < 1e-6 {
		v = mastOrthoRef(u)
	} else {
		v = mastVecNorm(v)
	}
	w = mastVecNorm(mastVecCross(u, v))

	hw := baseWidth * 0.5
	ht := thickness * 0.5

	b0 := mastVecAdd(base, mastVecAdd(mastVecScale(v, -hw), mastVecScale(w, -ht)))
	b1 := mastVecAdd(base, mastVecAdd(mastVecScale(v, hw), mastVecScale(w, -ht)))
	b2 := mastVecAdd(base, mastVecAdd(mastVecScale(v, hw), mastVecScale(w, ht)))
	b3 := mastVecAdd(base, mastVecAdd(mastVecScale(v, -hw), mastVecScale(w, ht)))

	b.addFlatQuad(b0, b3, b2, b1)
	b.addFlatTri(b0, b1, tip)
	b.addFlatTri(b1, b2, tip)
	b.addFlatTri(b2, b3, tip)
	b.addFlatTri(b3, b0, tip)
}

func (b *mastBuilder) scale(s float64) {
	if s == 1.0 {
		return
	}
	sf := float32(s)
	for i := range b.pos {
		b.pos[i].X *= sf
		b.pos[i].Y *= sf
		b.pos[i].Z *= sf
	}
}

func (b *mastBuilder) translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range b.pos {
		b.pos[i].X += fx
		b.pos[i].Y += fy
		b.pos[i].Z += fz
	}
}

func (b *mastBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func mastVec4(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
}

func mastCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mastVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mastVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mastVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mastVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mastVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mastVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mastVecNorm(a [3]float64) [3]float64 {
	l := mastVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mastOrthoRef(axis [3]float64) [3]float64 {
	cand := [3]float64{1, 0, 0}
	if math.Abs(mastVecDot(axis, cand)) > 0.9 {
		cand = [3]float64{0, 1, 0}
	}
	return mastVecNorm(mastVecCross(axis, cand))
}

func mastWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshastrolabe-*.tmp")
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
