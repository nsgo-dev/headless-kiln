package meshgu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgltDefaultPreset   = "classic"
	mgltDefaultScale    = 1.0
	mgltDefaultBladePos = 0.85
	mgltDefaultSeed     = int64(1)

	mgltMinScale = 0.1
	mgltMaxScale = 10.0
)

var MeshguillotineCommand = &clikit.Command{
	Name:    "meshguillotine",
	Summary: "Generate procedural historical town-square guillotine and gothic dungeon drop-blade trap GLBs (classic, scaffold, dungeon, compact, halifax, weathered)",
	Define:  mgltDefine,
}

type mgltResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	BladePos  float64    `json:"bladePos"`
	Scaffold  bool       `json:"scaffold"`
	Basket    bool       `json:"basket"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgltOptions struct {
	preset   string
	finish   string
	scale    float64
	bladePos float64
	scaffold bool
	basket   bool
	seed     int64
}

type mgltPresetDefaults struct {
	scaffold bool
	basket   bool
	finish   string
}

func mgltPresetSpec(preset string) (mgltPresetDefaults, bool) {
	switch preset {
	case "classic":
		return mgltPresetDefaults{scaffold: true, basket: true, finish: "oak"}, true
	case "scaffold":
		return mgltPresetDefaults{scaffold: true, basket: true, finish: "oak"}, true
	case "dungeon":
		return mgltPresetDefaults{scaffold: false, basket: false, finish: "iron"}, true
	case "compact":
		return mgltPresetDefaults{scaffold: false, basket: true, finish: "oak"}, true
	case "halifax":
		return mgltPresetDefaults{scaffold: true, basket: false, finish: "darkwood"}, true
	case "weathered":
		return mgltPresetDefaults{scaffold: true, basket: true, finish: "weathered"}, true
	default:
		return mgltPresetDefaults{}, false
	}
}

func mgltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		bladePos float64
		scaffold bool
		basket   bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgltDefaultPreset, "guillotine `style`: classic, scaffold, dungeon, compact, halifax, or weathered")
	fs.Float64Var(&scale, "scale", mgltDefaultScale, "uniform prop `scale` multiplier (0.1..10.0)")
	fs.Float64Var(&bladePos, "blade-pos", mgltDefaultBladePos, "blade drop `position` along guide rails (0.0=rested at lunette, 1.0=raised to crossbeam)")
	fs.BoolVar(&scaffold, "scaffold", true, "include raised wooden platform and stairs (default follows style when unset)")
	fs.BoolVar(&basket, "basket", true, "include woven wicker catch basket (default follows style when unset)")
	fs.StringVar(&finish, "finish", "", "material `finish`: oak, darkwood, iron, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgltDefaultSeed, "deterministic PRNG `seed` for plank jitter and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh guillotine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh guillotine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		spec, ok := mgltPresetSpec(preset)
		if !ok {
			return clikit.Usagef("-style must be classic, scaffold, dungeon, compact, halifax, or weathered, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mgltMinScale || scale > mgltMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mgltMinScale, mgltMaxScale, scale)
		}
		if math.IsNaN(bladePos) || math.IsInf(bladePos, 0) || bladePos < 0.0 || bladePos > 1.0 {
			return clikit.Usagef("-blade-pos must be finite and in [0.0, 1.0], got %v", bladePos)
		}

		scaffoldExplicit := false
		basketExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "scaffold":
				scaffoldExplicit = true
			case "basket":
				basketExplicit = true
			}
		})
		useScaffold := spec.scaffold
		if scaffoldExplicit {
			useScaffold = scaffold
		}
		useBasket := spec.basket
		if basketExplicit {
			useBasket = basket
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = spec.finish
		}
		switch finish {
		case "oak", "darkwood", "iron", "weathered":
		default:
			return clikit.Usagef("-finish must be oak, darkwood, iron, or weathered, got %q", finish)
		}

		opts := mgltOptions{
			preset:   preset,
			finish:   finish,
			scale:    scale,
			bladePos: bladePos,
			scaffold: useScaffold,
			basket:   useBasket,
			seed:     seed,
		}

		built, doc, err := mgltBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh guillotine: export glb: %w", err)
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh guillotine: mkdir: %w", err)
		}
		if err := mgltWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh guillotine: write %s: %w", outPath, err)
		}

		doc.Output = outPath
		doc.Bytes = len(glbBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, bladePos=%.2f, scaffold=%v, basket=%v, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.BladePos, doc.Scaffold, doc.Basket, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mgltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgltMeshSet struct {
	timber *mgltSubmesh
	trim   *mgltSubmesh
	iron   *mgltSubmesh
	blade  *mgltSubmesh
	rope   *mgltSubmesh
	wicker *mgltSubmesh
}

type mgltPalette struct {
	timber     [3]float32
	timberR    float32
	timberM    float32
	trim       [3]float32
	trimR      float32
	trimM      float32
	iron       [3]float32
	ironR      float32
	ironM      float32
	blade      [3]float32
	bladeR     float32
	bladeM     float32
	rope       [3]float32
	ropeR      float32
	ropeM      float32
	wicker     [3]float32
	wickerR    float32
	wickerM    float32
	timberName string
	trimName   string
	ironName   string
	bladeName  string
	ropeName   string
	wickerName string
}

func mgltPaletteFor(finish, preset string) mgltPalette {
	// Colors are specified in linear RGB for glTF PBR metallic-roughness.
	switch finish {
	case "darkwood":
		return mgltPalette{
			timber: [3]float32{0.095, 0.058, 0.036}, timberR: 0.82, timberM: 0.03,
			trim: [3]float32{0.055, 0.034, 0.022}, trimR: 0.86, trimM: 0.04,
			iron: [3]float32{0.085, 0.082, 0.088}, ironR: 0.46, ironM: 0.84,
			blade: [3]float32{0.56, 0.58, 0.62}, bladeR: 0.26, bladeM: 0.92,
			rope: [3]float32{0.26, 0.20, 0.12}, ropeR: 0.90, ropeM: 0.02,
			wicker: [3]float32{0.22, 0.14, 0.068}, wickerR: 0.86, wickerM: 0.02,
			timberName: "guillotine_darkwood",
			trimName:   "guillotine_darkwood_trim",
			ironName:   "guillotine_forged_iron",
			bladeName:  "guillotine_steel_blade",
			ropeName:   "guillotine_hemp_rope",
			wickerName: "guillotine_wicker_basket",
		}
	case "iron":
		p := mgltPalette{
			timber: [3]float32{0.11, 0.115, 0.125}, timberR: 0.78, timberM: 0.35,
			trim: [3]float32{0.15, 0.145, 0.14}, trimR: 0.88, trimM: 0.05,
			iron: [3]float32{0.12, 0.085, 0.070}, ironR: 0.54, ironM: 0.82,
			blade: [3]float32{0.46, 0.48, 0.52}, bladeR: 0.34, bladeM: 0.90,
			rope: [3]float32{0.10, 0.095, 0.105}, ropeR: 0.48, ropeM: 0.85,
			wicker: [3]float32{0.18, 0.13, 0.075}, wickerR: 0.88, wickerM: 0.02,
			timberName: "guillotine_iron_frame",
			trimName:   "guillotine_dungeon_stone",
			ironName:   "guillotine_rusted_iron",
			bladeName:  "guillotine_aged_steel_blade",
			ropeName:   "guillotine_hoist_chain",
			wickerName: "guillotine_wicker_basket",
		}
		if preset != "dungeon" {
			p.ropeName = "guillotine_iron_cable"
		}
		return p
	case "weathered":
		return mgltPalette{
			timber: [3]float32{0.115, 0.105, 0.082}, timberR: 0.90, timberM: 0.02,
			trim: [3]float32{0.072, 0.085, 0.054}, trimR: 0.92, trimM: 0.02,
			iron: [3]float32{0.145, 0.092, 0.064}, ironR: 0.64, ironM: 0.72,
			blade: [3]float32{0.38, 0.40, 0.42}, bladeR: 0.44, bladeM: 0.84,
			rope: [3]float32{0.21, 0.18, 0.12}, ropeR: 0.93, ropeM: 0.01,
			wicker: [3]float32{0.19, 0.155, 0.095}, wickerR: 0.90, wickerM: 0.02,
			timberName: "guillotine_weathered_timber",
			trimName:   "guillotine_mossy_timber",
			ironName:   "guillotine_oxidized_iron",
			bladeName:  "guillotine_weathered_blade",
			ropeName:   "guillotine_weathered_rope",
			wickerName: "guillotine_aged_wicker",
		}
	default: // "oak"
		return mgltPalette{
			timber: [3]float32{0.21, 0.135, 0.074}, timberR: 0.80, timberM: 0.03,
			trim: [3]float32{0.125, 0.078, 0.044}, trimR: 0.84, trimM: 0.03,
			iron: [3]float32{0.09, 0.092, 0.098}, ironR: 0.44, ironM: 0.86,
			blade: [3]float32{0.64, 0.67, 0.71}, bladeR: 0.22, bladeM: 0.94,
			rope: [3]float32{0.34, 0.26, 0.15}, ropeR: 0.90, ropeM: 0.02,
			wicker: [3]float32{0.30, 0.20, 0.095}, wickerR: 0.85, wickerM: 0.02,
			timberName: "guillotine_oak_timber",
			trimName:   "guillotine_oak_bracing",
			ironName:   "guillotine_forged_iron",
			bladeName:  "guillotine_steel_blade",
			ropeName:   "guillotine_hemp_rope",
			wickerName: "guillotine_wicker_basket",
		}
	}
}

func mgltBuild(opts mgltOptions) (*scenemodel.Built, mgltResult, error) {
	ms := &mgltMeshSet{
		timber: &mgltSubmesh{},
		trim:   &mgltSubmesh{},
		iron:   &mgltSubmesh{},
		blade:  &mgltSubmesh{},
		rope:   &mgltSubmesh{},
		wicker: &mgltSubmesh{},
	}
	rng := mgltNewRNG(opts.seed)

	isDungeon := opts.preset == "dungeon"
	isGrandScaffold := opts.preset == "scaffold"
	isHalifax := opts.preset == "halifax"
	isWeathered := opts.preset == "weathered"

	baseY := 0.0
	if opts.scaffold {
		if isDungeon {
			baseY = mgltBuildDungeonPlatform(ms, rng)
		} else if isGrandScaffold {
			baseY = mgltBuildScaffoldStage(ms, rng, true, isWeathered)
		} else {
			baseY = mgltBuildScaffoldStage(ms, rng, false, isWeathered)
		}
	} else if isDungeon {
		baseY = mgltBuildDungeonPlinth(ms, rng)
	}

	mgltBuildFrame(ms, rng, opts, baseY, isDungeon, isHalifax, isWeathered, isGrandScaffold)

	if opts.basket {
		mgltBuildWickerBasket(ms, rng, baseY, isWeathered)
	}

	allSubs := []*mgltSubmesh{ms.timber, ms.trim, ms.iron, ms.blade, ms.rope, ms.wicker}

	// Ground cleanly at Y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shift := float32(-minY)
		s := float32(opts.scale)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X *= s
				sm.positions[i].Y = (sm.positions[i].Y + shift) * s
				sm.positions[i].Z *= s
			}
		}
	}

	pal := mgltPaletteFor(opts.finish, opts.preset)
	entries := []struct {
		sm  *mgltSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.timber,
			mat: scenemodel.Material{
				Name:      pal.timberName,
				BaseColor: math3d.Vec4{X: pal.timber[0], Y: pal.timber[1], Z: pal.timber[2], W: 1},
				Roughness: pal.timberR,
				Metallic:  pal.timberM,
			},
		},
		{
			sm: ms.trim,
			mat: scenemodel.Material{
				Name:      pal.trimName,
				BaseColor: math3d.Vec4{X: pal.trim[0], Y: pal.trim[1], Z: pal.trim[2], W: 1},
				Roughness: pal.trimR,
				Metallic:  pal.trimM,
			},
		},
		{
			sm: ms.iron,
			mat: scenemodel.Material{
				Name:      pal.ironName,
				BaseColor: math3d.Vec4{X: pal.iron[0], Y: pal.iron[1], Z: pal.iron[2], W: 1},
				Roughness: pal.ironR,
				Metallic:  pal.ironM,
			},
		},
		{
			sm: ms.blade,
			mat: scenemodel.Material{
				Name:      pal.bladeName,
				BaseColor: math3d.Vec4{X: pal.blade[0], Y: pal.blade[1], Z: pal.blade[2], W: 1},
				Roughness: pal.bladeR,
				Metallic:  pal.bladeM,
			},
		},
		{
			sm: ms.rope,
			mat: scenemodel.Material{
				Name:      pal.ropeName,
				BaseColor: math3d.Vec4{X: pal.rope[0], Y: pal.rope[1], Z: pal.rope[2], W: 1},
				Roughness: pal.ropeR,
				Metallic:  pal.ropeM,
			},
		},
		{
			sm: ms.wicker,
			mat: scenemodel.Material{
				Name:      pal.wickerName,
				BaseColor: math3d.Vec4{X: pal.wicker[0], Y: pal.wicker[1], Z: pal.wicker[2], W: 1},
				Roughness: pal.wickerR,
				Metallic:  pal.wickerM,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 || len(e.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("guillotine")
	if err := root.AddChild(node); err != nil {
		return nil, mgltResult{}, fmt.Errorf("gen mesh guillotine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"guillotine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "guillotine",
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

	doc := mgltResult{
		Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshguillotine"},
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		BladePos:  opts.bladePos,
		Scaffold:  opts.scaffold,
		Basket:    opts.basket,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgltCleanVec3(bMin),
		BoundsMax: mgltCleanVec3(bMax),
	}
	return built, doc, nil
}

// --- Architectural builders ---

// mgltBuildScaffoldStage builds a raised planked timber platform with support posts,
// cross-bracing, access stairs, and (when grand is true) a full perimeter railing.
func mgltBuildScaffoldStage(ms *mgltMeshSet, rng *mgltRNG, grand, weathered bool) float64 {
	deckY := 1.15
	deckW := 3.20
	deckD := 3.40
	steps := 6
	if grand {
		deckY = 1.45
		deckW = 4.60
		deckD = 4.40
		steps = 7
	}
	plankH := 0.065
	frameH := 0.16
	frameTop := deckY - plankH
	postW := 0.17

	halfW := deckW * 0.5
	halfD := deckD * 0.5

	// Perimeter under-frame joists and beams.
	mgltAddBox(ms.trim, 0, frameTop-frameH*0.5, -halfD+0.09, deckW, frameH, 0.18)
	mgltAddBox(ms.trim, 0, frameTop-frameH*0.5, halfD-0.09, deckW, frameH, 0.18)
	mgltAddBox(ms.trim, -halfW+0.09, frameTop-frameH*0.5, 0, 0.18, frameH, deckD-0.36)
	mgltAddBox(ms.trim, halfW-0.09, frameTop-frameH*0.5, 0, 0.18, frameH, deckD-0.36)

	// Interior floor joists.
	joistCount := 3
	if grand {
		joistCount = 5
	}
	for i := 0; i < joistCount; i++ {
		t := float64(i+1) / float64(joistCount+1)
		z := -halfD + t*deckD
		mgltAddBox(ms.trim, 0, frameTop-frameH*0.5, z, deckW-0.36, frameH*0.85, 0.12)
	}

	// Support columns in a 3x3 grid (corner + mid supports) resting on Y = 0.
	xs := []float64{-halfW + 0.14, 0, halfW - 0.14}
	zs := []float64{-halfD + 0.14, 0, halfD - 0.14}
	colH := frameTop - frameH
	for _, x := range xs {
		for _, z := range zs {
			if x == 0 && z == 0 && !grand {
				continue
			}
			mgltAddBox(ms.trim, x, colH*0.5, z, postW, colH, postW)
			// Forged iron shoe bracket at the base of each corner post.
			if x != 0 && z != 0 {
				mgltAddBox(ms.iron, x, 0.05, z, postW+0.03, 0.10, postW+0.03)
				mgltAddBox(ms.iron, x, frameTop-frameH*0.5, z, postW+0.035, frameH+0.02, postW+0.035)
			}
		}
	}

	// Lower ground tie sills and diagonal X-braces around outer bays.
	mgltAddBox(ms.trim, 0, 0.06, -halfD+0.14, deckW-0.28, 0.12, 0.12)
	mgltAddBox(ms.trim, 0, 0.06, halfD-0.14, deckW-0.28, 0.12, 0.12)
	mgltAddBox(ms.trim, -halfW+0.14, 0.06, 0, 0.12, 0.12, deckD-0.28)
	mgltAddBox(ms.trim, halfW-0.14, 0.06, 0, 0.12, 0.12, deckD-0.28)

	// Diagonal cross-braces on front, rear, and sides.
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(-halfW + 0.14), Y: 0.12, Z: float32(halfD - 0.14)},
		math3d.Vec3{X: 0, Y: float32(colH - 0.06), Z: float32(halfD - 0.14)}, 0.08, 0.08)
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(halfW - 0.14), Y: 0.12, Z: float32(halfD - 0.14)},
		math3d.Vec3{X: 0, Y: float32(colH - 0.06), Z: float32(halfD - 0.14)}, 0.08, 0.08)
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(-halfW + 0.14), Y: 0.12, Z: float32(-halfD + 0.14)},
		math3d.Vec3{X: 0, Y: float32(colH - 0.06), Z: float32(-halfD + 0.14)}, 0.08, 0.08)
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(halfW - 0.14), Y: 0.12, Z: float32(-halfD + 0.14)},
		math3d.Vec3{X: 0, Y: float32(colH - 0.06), Z: float32(-halfD + 0.14)}, 0.08, 0.08)
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(halfW - 0.14), Y: 0.12, Z: float32(-halfD + 0.14)},
		math3d.Vec3{X: float32(halfW - 0.14), Y: float32(colH - 0.06), Z: 0}, 0.08, 0.08)
	mgltAddBeam(ms.trim, math3d.Vec3{X: float32(halfW - 0.14), Y: 0.12, Z: float32(halfD - 0.14)},
		math3d.Vec3{X: float32(halfW - 0.14), Y: float32(colH - 0.06), Z: 0}, 0.08, 0.08)

	// Deck planks laid across X with subtle deterministic height jitter.
	plankCount := int(math.Round(deckD / 0.22))
	plankPitch := deckD / float64(plankCount)
	plankGap := 0.012
	jitterAmp := 0.004
	if weathered {
		jitterAmp = 0.014
	}
	for i := 0; i < plankCount; i++ {
		z := -halfD + (float64(i)+0.5)*plankPitch
		dy := (rng.float64()*2 - 1) * jitterAmp
		wJitter := (rng.float64()*2 - 1) * jitterAmp * 2
		sub := ms.timber
		if weathered && rng.float64() < 0.25 {
			sub = ms.trim
		}
		mgltAddBox(sub, wJitter*0.5, frameTop+plankH*0.5+dy, z, deckW+0.04+wJitter, plankH, plankPitch-plankGap)
	}

	// Side access staircase on -X side.
	stairW := 1.05
	if grand {
		stairW = 1.35
	}
	stairRun := deckY * 1.15
	stairZ := -halfD * 0.25
	stairStartX := -halfW - stairRun
	stairEndX := -halfW

	// Twin angled stair stringers.
	for _, dz := range []float64{-stairW * 0.5, stairW * 0.5} {
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(stairStartX), Y: 0.06, Z: float32(stairZ + dz)},
			math3d.Vec3{X: float32(stairEndX + 0.06), Y: float32(deckY - 0.05), Z: float32(stairZ + dz)},
			0.09, 0.18)
	}

	// Individual stair treads.
	for s := 0; s < steps; s++ {
		t := (float64(s) + 0.5) / float64(steps)
		x := stairStartX + t*stairRun
		y := (float64(s) + 1.0) / float64(steps) * (deckY - 0.04)
		dy := (rng.float64()*2 - 1) * jitterAmp * 0.6
		mgltAddBox(ms.timber, x, y+dy, stairZ, stairRun/float64(steps)+0.06, 0.055, stairW+0.04)
	}

	// Stair handrails and newel posts.
	railH := 0.92
	for _, dz := range []float64{-stairW * 0.5, stairW * 0.5} {
		z := stairZ + dz
		mgltAddBox(ms.trim, stairStartX, railH*0.5, z, 0.10, railH, 0.10)
		mgltAddBox(ms.trim, stairEndX, deckY+railH*0.5, z, 0.11, railH, 0.11)
		mgltAddBeam(ms.timber,
			math3d.Vec3{X: float32(stairStartX), Y: float32(railH), Z: float32(z)},
			math3d.Vec3{X: float32(stairEndX), Y: float32(deckY + railH), Z: float32(z)},
			0.08, 0.07)
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(stairStartX), Y: float32(railH * 0.52), Z: float32(z)},
			math3d.Vec3{X: float32(stairEndX), Y: float32(deckY + railH*0.52), Z: float32(z)},
			0.05, 0.05)
	}

	// Perimeter balustrade railing for the grand town-square scaffold preset.
	if grand {
		mgltBuildScaffoldRailing(ms, deckY, deckW, deckD, stairZ-stairW*0.52, stairZ+stairW*0.52)
	}

	return deckY
}

func mgltBuildScaffoldRailing(ms *mgltMeshSet, deckY, deckW, deckD, gapZMin, gapZMax float64) {
	halfW := deckW*0.5 - 0.09
	halfD := deckD*0.5 - 0.09
	railH := 0.95
	topY := deckY + railH
	midY := deckY + railH*0.50

	addRailSegment := func(x0, z0, x1, z1 float64) {
		dx, dz := x1-x0, z1-z0
		segLen := math.Hypot(dx, dz)
		if segLen < 0.15 {
			return
		}
		mgltAddBeam(ms.timber,
			math3d.Vec3{X: float32(x0), Y: float32(topY), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(topY), Z: float32(z1)},
			0.085, 0.075)
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(x0), Y: float32(midY), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(midY), Z: float32(z1)},
			0.055, 0.055)
		posts := int(math.Max(2, math.Round(segLen/0.65)))
		for i := 0; i <= posts; i++ {
			t := float64(i) / float64(posts)
			px := x0 + dx*t
			pz := z0 + dz*t
			pw := 0.065
			if i == 0 || i == posts {
				pw = 0.11
			}
			mgltAddBox(ms.trim, px, deckY+railH*0.5, pz, pw, railH, pw)
		}
	}

	// Front (+Z), rear (-Z), right (+X), and split left (-X) leaving the stair entry open.
	addRailSegment(-halfW, halfD, halfW, halfD)
	addRailSegment(-halfW, -halfD, halfW, -halfD)
	addRailSegment(halfW, -halfD, halfW, halfD)
	addRailSegment(-halfW, -halfD, -halfW, gapZMin)
	addRailSegment(-halfW, gapZMax, -halfW, halfD)

	// Corner iron post caps on front corners.
	for _, sx := range []float64{-1, 1} {
		mgltAddBox(ms.iron, sx*halfW, topY+0.05, halfD, 0.13, 0.08, 0.13)
		mgltAddBox(ms.iron, sx*halfW, topY+0.05, -halfD, 0.13, 0.08, 0.13)
	}
}

// mgltBuildDungeonPlinth creates a stepped stone foundation slab for the ground-level dungeon trap.
func mgltBuildDungeonPlinth(ms *mgltMeshSet, rng *mgltRNG) float64 {
	// Lower stone slab.
	mgltAddBox(ms.trim, 0, 0.06, 0, 2.30, 0.12, 2.40)
	// Upper beveled stone plinth.
	mgltAddBox(ms.trim, 0, 0.17, 0, 2.02, 0.10, 2.12)
	// Corner iron anchor plates & bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			jx := (rng.float64()*2 - 1) * 0.004
			mgltAddBox(ms.iron, sx*0.92+jx, 0.23, sz*0.96, 0.16, 0.03, 0.16)
			mgltAddTorus(ms.iron, math3d.Vec3{X: float32(sx * 0.92), Y: 0.255, Z: float32(sz * 0.96)},
				0.055, 0.012, 10, 6, 1)
		}
	}
	// Recessed iron drain grate in front of the blade drop line.
	mgltAddBox(ms.iron, 0, 0.225, 0.48, 0.72, 0.018, 0.44)
	for i := -3; i <= 3; i++ {
		mgltAddBox(ms.timber, float64(i)*0.095, 0.235, 0.48, 0.024, 0.018, 0.38)
	}
	return 0.22
}

// mgltBuildDungeonPlatform creates a raised stone-and-iron dungeon trap dais with stone steps.
func mgltBuildDungeonPlatform(ms *mgltMeshSet, rng *mgltRNG) float64 {
	deckY := 0.88
	mgltAddBox(ms.trim, 0, deckY*0.5, 0, 2.90, deckY, 3.00)
	mgltAddBox(ms.trim, 0, 0.10, 0, 3.16, 0.20, 3.26)
	// Stone access steps on -X side.
	for s := 0; s < 4; s++ {
		h := deckY * float64(4-s) / 4.0
		w := 0.28
		x := -1.45 - float64(s)*w - w*0.5
		jy := (rng.float64()*2 - 1) * 0.003
		mgltAddBox(ms.trim, x, h*0.5+jy, 0, w+0.02, h, 1.10)
	}
	// Heavy iron corner bindings.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgltAddBox(ms.iron, sx*1.44, deckY*0.5, sz*1.49, 0.10, deckY+0.02, 0.10)
		}
	}
	return deckY
}

// mgltBuildFrame builds the twin guide posts, base sills, diagonal braces, top crossbeam,
// pulley & hoist mechanism, lunette yoke, bascule bench, and sliding blade assembly.
func mgltBuildFrame(ms *mgltMeshSet, rng *mgltRNG, opts mgltOptions, baseY float64, isDungeon, isHalifax, isWeathered, isGrand bool) {
	innerW := 0.62
	postW := 0.16
	postD := 0.18
	frameH := 3.65
	if isHalifax {
		innerW = 0.72
		frameH = 3.35
	} else if isDungeon {
		innerW = 0.68
		postW = 0.20
		postD = 0.22
		frameH = 3.55
	}

	postX := innerW*0.5 + postW*0.5
	sillH := 0.14
	sillY := baseY + sillH*0.5

	// Heavy base cross-sill and longitudinal runner beams.
	mgltAddBox(ms.trim, 0, sillY, 0, innerW+postW*2+0.68, sillH, 0.24)
	for _, sx := range []float64{-1, 1} {
		mgltAddBox(ms.trim, sx*postX, sillY, -0.25, 0.20, sillH, 2.05)
		// Forged iron corner straps securing sills.
		mgltAddBox(ms.iron, sx*postX, baseY+sillH+0.01, 0, postW+0.06, 0.025, 0.26)
	}

	// Twin vertical guide posts (montants) with inner recessed guide channels.
	postBaseY := baseY + sillH
	postTopY := baseY + frameH
	postH := postTopY - postBaseY

	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		// Main outer post body.
		outerShift := sx * 0.025
		mgltAddBox(ms.timber, px+outerShift, postBaseY+postH*0.5, 0, postW-0.05, postH, postD)

		// Front and rear guide cheek strips forming the recessed blade channel.
		cheekX := px - sx*(postW*0.5-0.025)
		mgltAddBox(ms.timber, cheekX, postBaseY+postH*0.5, 0.062, 0.05, postH, 0.056)
		mgltAddBox(ms.timber, cheekX, postBaseY+postH*0.5, -0.062, 0.05, postH, 0.056)

		// Iron wear-strip lining inside the guide groove.
		mgltAddBox(ms.iron, sx*(innerW*0.5+0.008), postBaseY+postH*0.5, 0, 0.016, postH-0.12, 0.052)

		// Forged iron reinforcement bands along each vertical post.
		for _, frac := range []float64{0.10, 0.48, 0.88} {
			by := postBaseY + postH*frac
			mgltAddBox(ms.iron, px, by, 0, postW+0.024, 0.055, postD+0.024)
		}

		// Side diagonal brace from outer sill up to mid-post.
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(sx * (postX + 0.56)), Y: float32(baseY + sillH*0.6), Z: 0},
			math3d.Vec3{X: float32(px + sx*0.02), Y: float32(postBaseY + postH*0.42), Z: 0},
			0.11, 0.12)

		// Rear diagonal brace along the longitudinal runner beam.
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(px), Y: float32(baseY + sillH*0.6), Z: -1.08},
			math3d.Vec3{X: float32(px), Y: float32(postBaseY + postH*0.44), Z: -0.04},
			0.11, 0.12)

		// Front short buttress brace.
		mgltAddBeam(ms.trim,
			math3d.Vec3{X: float32(px), Y: float32(baseY + sillH*0.6), Z: 0.68},
			math3d.Vec3{X: float32(px), Y: float32(postBaseY + postH*0.24), Z: 0.04},
			0.10, 0.11)
	}

	// Top crossbeam (chapeau).
	capH := 0.22
	capW := innerW + postW*2 + 0.44
	capY := postTopY + capH*0.5
	mgltAddBox(ms.timber, 0, capY, 0, capW, capH, postD+0.06)
	// Decorative stepped cornice cap on top.
	mgltAddBox(ms.trim, 0, postTopY+capH+0.045, 0, capW+0.12, 0.09, postD+0.14)

	// Forged iron corner brackets joining top crossbeam to vertical posts.
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		mgltAddBox(ms.iron, px, postTopY-0.02, 0, postW+0.05, 0.14, postD+0.08)
		if isDungeon {
			// Gothic spiked iron finials atop the dungeon trap frame.
			mgltAddCylinder(ms.iron, math3d.Vec3{X: float32(px), Y: float32(postTopY + capH + 0.09), Z: 0},
				math3d.Vec3{X: float32(px), Y: float32(postTopY + capH + 0.44), Z: 0}, 0.065, 0.008, 8)
		}
	}

	// Top pulley housing & sheave wheel centered under the crossbeam.
	pulleyY := postTopY - 0.10
	mgltAddBox(ms.iron, -0.055, pulleyY+0.04, 0, 0.024, 0.18, 0.14)
	mgltAddBox(ms.iron, 0.055, pulleyY+0.04, 0, 0.024, 0.18, 0.14)
	mgltAddCylinder(ms.iron,
		math3d.Vec3{X: 0, Y: float32(pulleyY), Z: -0.05},
		math3d.Vec3{X: 0, Y: float32(pulleyY), Z: 0.05},
		0.095, 0.095, 16)
	// Secondary side guide pulley mounted on outer +X post near the top.
	sidePulleyX := postX + postW*0.5 + 0.09
	sidePulleyY := postTopY - 0.10
	mgltAddBox(ms.iron, postX+postW*0.5+0.04, sidePulleyY, 0, 0.12, 0.07, 0.10)
	mgltAddCylinder(ms.iron,
		math3d.Vec3{X: float32(sidePulleyX), Y: float32(sidePulleyY), Z: -0.045},
		math3d.Vec3{X: float32(sidePulleyX), Y: float32(sidePulleyY), Z: 0.045},
		0.075, 0.075, 14)

	// Lunette wooden yoke between the guide posts.
	lunetteY := baseY + 0.96
	mgltBuildLunette(ms, innerW, lunetteY, isDungeon)

	// Bascule (tilting wooden bench) behind the lunette (-Z side).
	if !isDungeon {
		mgltBuildBascule(ms, rng, baseY, lunetteY, isWeathered)
	}

	// Sliding blade & heavy weighted mouton block.
	bladeMinY := lunetteY + 0.18
	bladeMaxY := postTopY - 0.62
	bladeCenterY := bladeMinY + opts.bladePos*(bladeMaxY-bladeMinY)
	bladeEyeY := mgltBuildBladeAssembly(ms, innerW, bladeCenterY, isHalifax, isDungeon)

	// Hoist rope or iron chain from blade eye-ring up over pulleys and down to cleat/winch.
	ropeEndY := baseY + 1.12
	if isDungeon {
		mgltBuildDungeonChainAndWinch(ms, bladeEyeY, pulleyY, sidePulleyX, sidePulleyY, postX, postW, ropeEndY)
	} else {
		mgltBuildRopeAndCleat(ms, bladeEyeY, pulleyY, sidePulleyX, sidePulleyY, postX, postW, ropeEndY, isGrand)
	}

	// Subtle weathered mossy patches on the base sills for the weathered preset.
	if isWeathered {
		for i := 0; i < 6; i++ {
			mx := (rng.float64()*2 - 1) * (postX + 0.35)
			mz := (rng.float64()*2 - 1) * 0.75
			mw := 0.12 + rng.float64()*0.16
			md := 0.10 + rng.float64()*0.14
			mgltAddBox(ms.trim, mx, baseY+sillH+0.015, mz, mw, 0.03, md)
		}
	}
}

// mgltBuildLunette builds the two-piece timber yoke with a genuine circular central cutout,
// iron hinge strap on the left, and latch clasp on the right.
func mgltBuildLunette(ms *mgltMeshSet, innerW, centerY float64, isDungeon bool) {
	halfW := innerW * 0.5
	yokeH := 0.42
	yokeD := 0.11
	holeR := 0.115

	// Left and right solid cheek blocks flanking the circular cutout.
	sideW := halfW - holeR
	if sideW > 0.04 {
		// Lower half cheeks.
		mgltAddBox(ms.timber, -(holeR + sideW*0.5), centerY-yokeH*0.25-0.004, 0, sideW, yokeH*0.5-0.008, yokeD)
		mgltAddBox(ms.timber, +(holeR + sideW*0.5), centerY-yokeH*0.25-0.004, 0, sideW, yokeH*0.5-0.008, yokeD)
		// Upper half cheeks.
		mgltAddBox(ms.timber, -(holeR + sideW*0.5), centerY+yokeH*0.25+0.004, 0, sideW, yokeH*0.5-0.008, yokeD)
		mgltAddBox(ms.timber, +(holeR + sideW*0.5), centerY+yokeH*0.25+0.004, 0, sideW, yokeH*0.5-0.008, yokeD)
	}

	// Segmented curved arch wedges forming the circular cutout in the upper and lower blocks.
	segs := 10
	outerY := yokeH * 0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		x0, y0 := math.Cos(a0)*holeR, math.Sin(a0)*holeR
		x1, y1 := math.Cos(a1)*holeR, math.Sin(a1)*holeR
		// Upper arch block.
		mgltAddPrismQuad(ms.timber,
			[2]float64{x0, centerY + y0 + 0.004},
			[2]float64{x1, centerY + y1 + 0.004},
			[2]float64{x1, centerY + outerY},
			[2]float64{x0, centerY + outerY},
			-yokeD*0.5, yokeD*0.5)
		// Lower arch block.
		mgltAddPrismQuad(ms.timber,
			[2]float64{x0, centerY - outerY},
			[2]float64{x1, centerY - outerY},
			[2]float64{x1, centerY - y1 - 0.004},
			[2]float64{x0, centerY - y0 - 0.004},
			-yokeD*0.5, yokeD*0.5)
	}

	// Support cross-rail beneath the lunette.
	mgltAddBox(ms.trim, 0, centerY-outerY-0.06, 0, innerW+0.04, 0.12, yokeD+0.04)

	// Forged iron hinge strap on -X and latch bar on +X.
	mgltAddBox(ms.iron, -halfW+0.05, centerY, 0, 0.08, 0.14, yokeD+0.03)
	mgltAddBox(ms.iron, halfW-0.05, centerY, 0, 0.08, 0.12, yokeD+0.03)
	if isDungeon {
		// Heavy iron collar ring lining the dungeon yoke opening.
		mgltAddTorus(ms.iron, math3d.Vec3{X: 0, Y: float32(centerY), Z: 0}, holeR+0.006, 0.018, 16, 6, 2)
	}
}

// mgltBuildBascule builds the timber bench and trestle behind the lunette.
func mgltBuildBascule(ms *mgltMeshSet, rng *mgltRNG, baseY, lunetteY float64, weathered bool) {
	benchY := lunetteY - 0.10
	benchLen := 1.48
	benchW := 0.44
	benchZCenter := -0.14 - benchLen*0.5

	// Main plank bench surface (two thick planks side by side).
	for _, sx := range []float64{-1, 1} {
		dy := 0.0
		if weathered {
			dy = (rng.float64()*2 - 1) * 0.008
		}
		mgltAddBox(ms.timber, sx*(benchW*0.25+0.006), benchY+dy, benchZCenter, benchW*0.48, 0.065, benchLen)
	}
	// Under-plank cross battens.
	for _, z := range []float64{-0.35, -0.88, -1.38} {
		mgltAddBox(ms.trim, 0, benchY-0.055, z, benchW+0.02, 0.05, 0.08)
	}
	// Sturdy trestle legs resting on baseY.
	legH := benchY - 0.05 - baseY
	for _, z := range []float64{-0.42, -1.32} {
		for _, sx := range []float64{-1, 1} {
			mgltAddBeam(ms.trim,
				math3d.Vec3{X: float32(sx * 0.24), Y: float32(baseY), Z: float32(z)},
				math3d.Vec3{X: float32(sx * 0.16), Y: float32(benchY - 0.04), Z: float32(z)},
				0.085, 0.085)
		}
		// Horizontal leg spreader.
		mgltAddBox(ms.trim, 0, baseY+legH*0.35, z, 0.44, 0.07, 0.07)
	}
	// Longitudinal stretcher between trestle legs.
	mgltAddBox(ms.trim, 0, baseY+legH*0.35, -0.87, 0.07, 0.07, 0.90)
	// Iron pivot strap near front of bascule.
	mgltAddBox(ms.iron, 0, benchY-0.06, -0.42, benchW+0.06, 0.05, 0.06)
}

// mgltBuildBladeAssembly constructs either the classic oblique angled steel blade + mouton
// counterweight or the early medieval Halifax weighted square axe head, returning the Y
// coordinate of the top lifting ring.
func mgltBuildBladeAssembly(ms *mgltMeshSet, innerW, centerY float64, isHalifax, isDungeon bool) float64 {
	bladeW := innerW - 0.025
	moutonH := 0.22
	moutonD := 0.12

	if isHalifax {
		// Halifax gibbet: tall weighted wooden sliding block bound in iron with a square axe head.
		blockH := 0.42
		blockY := centerY + 0.12
		mgltAddBox(ms.trim, 0, blockY, 0, bladeW, blockH, 0.14)
		// Heavy iron counterweight straps wrapping the block.
		mgltAddBox(ms.iron, 0, blockY+0.12, 0, bladeW+0.02, 0.06, 0.16)
		mgltAddBox(ms.iron, 0, blockY-0.12, 0, bladeW+0.02, 0.06, 0.16)
		// Side guide shoes riding in the post grooves.
		for _, sx := range []float64{-1, 1} {
			mgltAddBox(ms.iron, sx*(bladeW*0.5+0.015), blockY, 0, 0.03, blockH+0.04, 0.05)
		}
		// Weighted square axe head (tapered wedge profile across bottom).
		mgltAddSquareAxeHead(ms.blade, bladeW*0.72, blockY-blockH*0.5, 0.28, 0.048)
		// Lifting eye-ring on top of the block.
		eyeY := blockY + blockH*0.5 + 0.06
		mgltAddTorus(ms.iron, math3d.Vec3{X: 0, Y: float32(eyeY), Z: 0}, 0.055, 0.016, 14, 8, 2)
		return eyeY + 0.05
	}

	// Classic / scaffold / compact / weathered / dungeon oblique steel blade + cast-iron mouton.
	moutonY := centerY + 0.14
	if isDungeon {
		moutonH = 0.28
		moutonD = 0.15
	}
	// Weighted mouton counterweight block.
	mgltAddBox(ms.iron, 0, moutonY, 0, bladeW, moutonH, moutonD)
	// Side guide shoes riding inside the vertical rail grooves.
	for _, sx := range []float64{-1, 1} {
		mgltAddBox(ms.iron, sx*(bladeW*0.5+0.015), moutonY, 0, 0.032, moutonH+0.06, 0.048)
	}
	// Bolted steel blade clamp bar & rivets across the lower face of the mouton.
	mgltAddBox(ms.iron, 0, moutonY-moutonH*0.42, 0, bladeW-0.04, 0.065, moutonD+0.02)
	for i := -2; i <= 2; i++ {
		rx := float64(i) * (bladeW * 0.18)
		mgltAddCylinder(ms.iron,
			math3d.Vec3{X: float32(rx), Y: float32(moutonY - moutonH*0.42), Z: float32(-moutonD*0.5 - 0.02)},
			math3d.Vec3{X: float32(rx), Y: float32(moutonY - moutonH*0.42), Z: float32(moutonD*0.5 + 0.02)},
			0.015, 0.015, 8)
	}

	// Oblique angled steel blade (beveled to a sharp edge along the diagonal cutting line).
	bladeTopY := moutonY - moutonH*0.45
	bladeLeftDrop := 0.44
	bladeRightDrop := 0.16
	mgltAddObliqueBlade(ms.blade, bladeW-0.02, bladeTopY, bladeLeftDrop, bladeRightDrop, 0.026)

	// Lifting eye-ring atop the mouton.
	eyeY := moutonY + moutonH*0.5 + 0.055
	mgltAddTorus(ms.iron, math3d.Vec3{X: 0, Y: float32(eyeY), Z: 0}, 0.055, 0.016, 14, 8, 2)
	return eyeY + 0.05
}

// mgltAddObliqueBlade builds a beveled oblique steel blade with a thick spine at topY
// and a sharp diagonal cutting edge descending from rightDrop to leftDrop.
func mgltAddObliqueBlade(sm *mgltSubmesh, width, topY, leftDrop, rightDrop, thickness float64) {
	hw := width * 0.5
	ht := thickness * 0.5
	yL := topY - leftDrop
	yR := topY - rightDrop
	// Upper bevel transition line just above the cutting edge.
	bevel := 0.065
	yLB := yL + bevel
	yRB := yR + bevel
	edgeHalf := 0.002

	// Front and back main flat faces (topY down to bevel line).
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(ht)})
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(-ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(-ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(-ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(-ht)})

	// Front and back beveled cutting edge faces.
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(ht)})
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(-ht)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(-ht)})

	// Bottom cutting edge strip.
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(edgeHalf)},
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(edgeHalf)})

	// Top spine cap.
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(-ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(-ht)})

	// Left edge cap (main + bevel).
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(-ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(topY), Z: float32(-ht)})
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(-hw), Y: float32(yL), Z: float32(edgeHalf)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(yLB), Z: float32(-ht)})

	// Right edge cap (main + bevel).
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(-ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(-ht)},
		math3d.Vec3{X: float32(hw), Y: float32(topY), Z: float32(ht)})
	mgltAddQuad(sm,
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yR), Z: float32(-edgeHalf)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(-ht)},
		math3d.Vec3{X: float32(hw), Y: float32(yRB), Z: float32(ht)})
}

// mgltAddSquareAxeHead builds a heavy horizontal wedge-shaped Halifax gibbet axe blade.
func mgltAddSquareAxeHead(sm *mgltSubmesh, width, topY, drop, thickness float64) {
	mgltAddObliqueBlade(sm, width, topY, drop, drop, thickness)
}

// mgltBuildRopeAndCleat routes braided hemp rope from the blade eye-ring over the top and
// side pulleys down to a forged iron tie-off cleat (or winch drum on grand scaffold).
func mgltBuildRopeAndCleat(ms *mgltMeshSet, bladeEyeY, pulleyY, sidePulleyX, sidePulleyY, postX, postW, cleatY float64, withWinch bool) {
	ropeR := 0.017
	// Vertical hoist line from blade eye up to top pulley.
	if pulleyY > bladeEyeY+0.02 {
		mgltAddCylinder(ms.rope,
			math3d.Vec3{X: 0, Y: float32(bladeEyeY), Z: 0},
			math3d.Vec3{X: 0, Y: float32(pulleyY + 0.08), Z: 0},
			ropeR, ropeR, 10)
	}
	// Horizontal run across the top crossbeam to the side guide pulley.
	mgltAddCylinder(ms.rope,
		math3d.Vec3{X: 0, Y: float32(pulleyY + 0.08), Z: 0},
		math3d.Vec3{X: float32(sidePulleyX + 0.06), Y: float32(sidePulleyY + 0.06), Z: 0},
		ropeR, ropeR, 10)
	// Vertical descent down the outer +X post to the cleat or winch.
	ropeX := sidePulleyX + 0.06
	mgltAddCylinder(ms.rope,
		math3d.Vec3{X: float32(ropeX), Y: float32(sidePulleyY + 0.06), Z: 0},
		math3d.Vec3{X: float32(ropeX), Y: float32(cleatY), Z: 0},
		ropeR, ropeR, 10)

	if withWinch {
		mgltBuildWinchDrum(ms, postX+postW*0.5, cleatY, false)
	} else {
		// Forged iron tie-off cleat bolted to the outer +X post.
		cx := postX + postW*0.5 + 0.03
		mgltAddBox(ms.iron, cx, cleatY, 0, 0.06, 0.16, 0.05)
		mgltAddBeam(ms.iron,
			math3d.Vec3{X: float32(cx + 0.04), Y: float32(cleatY - 0.11), Z: 0},
			math3d.Vec3{X: float32(cx + 0.04), Y: float32(cleatY + 0.11), Z: 0},
			0.03, 0.035)
		// Coiled rope wrap around the cleat.
		for k := -1; k <= 1; k++ {
			mgltAddTorus(ms.rope, math3d.Vec3{X: float32(cx + 0.035), Y: float32(cleatY + float64(k)*0.032), Z: 0},
				0.045, 0.015, 12, 6, 0)
		}
	}
}

// mgltBuildDungeonChainAndWinch builds articulated iron chain links and a spoked gothic winch wheel.
func mgltBuildDungeonChainAndWinch(ms *mgltMeshSet, bladeEyeY, pulleyY, sidePulleyX, sidePulleyY, postX, postW, winchY float64) {
	// Vertical chain from blade eye up to top pulley.
	if pulleyY > bladeEyeY+0.02 {
		mgltAddChainSegment(ms.rope,
			math3d.Vec3{X: 0, Y: float32(bladeEyeY), Z: 0},
			math3d.Vec3{X: 0, Y: float32(pulleyY + 0.08), Z: 0})
	}
	// Horizontal chain across top beam to side pulley.
	mgltAddChainSegment(ms.rope,
		math3d.Vec3{X: 0, Y: float32(pulleyY + 0.08), Z: 0},
		math3d.Vec3{X: float32(sidePulleyX + 0.06), Y: float32(sidePulleyY + 0.06), Z: 0})
	// Vertical chain down to winch drum.
	mgltAddChainSegment(ms.rope,
		math3d.Vec3{X: float32(sidePulleyX + 0.06), Y: float32(sidePulleyY + 0.06), Z: 0},
		math3d.Vec3{X: float32(sidePulleyX + 0.06), Y: float32(winchY), Z: 0})

	mgltBuildWinchDrum(ms, postX+postW*0.5, winchY, true)
}

func mgltAddChainSegment(sm *mgltSubmesh, a, b math3d.Vec3) {
	dx, dy, dz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 0.04 {
		return
	}
	linkPitch := 0.075
	count := int(math.Max(1, math.Round(dist/linkPitch)))
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		cx := float64(a.X) + dx*t
		cy := float64(a.Y) + dy*t
		cz := float64(a.Z) + dz*t
		axis := 2
		if i%2 == 1 {
			axis = 0
		}
		mgltAddTorus(sm, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}, 0.036, 0.011, 10, 6, axis)
	}
}

// mgltBuildWinchDrum builds an iron winch drum, mounting brackets, ratchet gear, and spoked crank wheel.
func mgltBuildWinchDrum(ms *mgltMeshSet, postOuterX, winchY float64, gothicSpoked bool) {
	drumX := postOuterX + 0.14
	// Heavy iron bracket arms bolted to the side of the post.
	mgltAddBox(ms.iron, postOuterX+0.08, winchY, -0.14, 0.20, 0.07, 0.04)
	mgltAddBox(ms.iron, postOuterX+0.08, winchY, 0.14, 0.20, 0.07, 0.04)
	// Central winch axle and coiled drum.
	mgltAddCylinder(ms.iron,
		math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: -0.18},
		math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: 0.22},
		0.032, 0.032, 12)
	mgltAddCylinder(ms.rope,
		math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: -0.11},
		math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: 0.11},
		0.085, 0.085, 14)

	// Spoked handwheel on the front (+Z) side of the winch axle.
	wheelZ := 0.22
	wheelR := 0.22
	if gothicSpoked {
		wheelR = 0.28
	}
	mgltAddTorus(ms.iron, math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: float32(wheelZ)}, wheelR, 0.022, 18, 8, 2)
	spokes := 4
	if gothicSpoked {
		spokes = 6
	}
	for i := 0; i < spokes; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		sx := drumX + math.Cos(ang)*wheelR
		sy := winchY + math.Sin(ang)*wheelR
		mgltAddBeam(ms.iron,
			math3d.Vec3{X: float32(drumX), Y: float32(winchY), Z: float32(wheelZ)},
			math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(wheelZ)},
			0.028, 0.028)
	}
	// Crank handle peg extending forward from the wheel rim.
	mgltAddCylinder(ms.trim,
		math3d.Vec3{X: float32(drumX), Y: float32(winchY + wheelR), Z: float32(wheelZ)},
		math3d.Vec3{X: float32(drumX), Y: float32(winchY + wheelR), Z: float32(wheelZ + 0.14)},
		0.022, 0.020, 10)
}

// mgltBuildWickerBasket builds a tapered woven wicker catch basket with vertical ribs,
// horizontal weave bands, rolled rim hoop, and twin side carry handles.
func mgltBuildWickerBasket(ms *mgltMeshSet, rng *mgltRNG, baseY float64, weathered bool) {
	cx := 0.0
	cz := 0.44
	if weathered {
		cx += (rng.float64()*2 - 1) * 0.08
		cz += (rng.float64()*2 - 1) * 0.05
	}
	bH := 0.48
	botR := 0.22
	topR := 0.29
	segs := 18

	// Tapered cylindrical basket body (hollow rim feel with recessed inner floor).
	mgltAddHollowTaperedBasket(ms.wicker, cx, baseY, cz, botR, topR, bH, 0.032, segs)

	// Horizontal woven wicker bands around the exterior.
	bands := 6
	for i := 0; i < bands; i++ {
		t := (float64(i) + 0.5) / float64(bands)
		r := botR + (topR-botR)*t + 0.008
		y := baseY + t*bH
		mgltAddTorus(ms.wicker, math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}, r, 0.016, segs, 6, 1)
	}

	// Vertical wicker structural ribs.
	ribs := 10
	for i := 0; i < ribs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ribs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		mgltAddBeam(ms.wicker,
			math3d.Vec3{X: float32(cx + ca*(botR+0.006)), Y: float32(baseY + 0.02), Z: float32(cz + sa*(botR+0.006))},
			math3d.Vec3{X: float32(cx + ca*(topR+0.006)), Y: float32(baseY + bH - 0.01), Z: float32(cz + sa*(topR+0.006))},
			0.020, 0.018)
	}

	// Thick rolled top rim hoop.
	mgltAddTorus(ms.wicker, math3d.Vec3{X: float32(cx), Y: float32(baseY + bH), Z: float32(cz)}, topR, 0.028, segs, 8, 1)

	// Twin braided side carry handles.
	for _, sx := range []float64{-1, 1} {
		mgltAddTorus(ms.wicker, math3d.Vec3{X: float32(cx + sx*(topR+0.02)), Y: float32(baseY + bH - 0.08), Z: float32(cz)},
			0.065, 0.016, 12, 6, 0)
	}
}

func mgltAddHollowTaperedBasket(sm *mgltSubmesh, cx, baseY, cz, botR, topR, height, wallT float64, segs int) {
	innerBotR := math.Max(0.05, botR-wallT)
	innerTopR := math.Max(0.05, topR-wallT)
	floorY := baseY + 0.04

	// Outer wall.
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(cx + c0*botR), Y: float32(baseY), Z: float32(cz + s0*botR)}
		p10 := math3d.Vec3{X: float32(cx + c1*botR), Y: float32(baseY), Z: float32(cz + s1*botR)}
		p11 := math3d.Vec3{X: float32(cx + c1*topR), Y: float32(baseY + height), Z: float32(cz + s1*topR)}
		p01 := math3d.Vec3{X: float32(cx + c0*topR), Y: float32(baseY + height), Z: float32(cz + s0*topR)}
		mgltAddQuad(sm, p10, p00, p01, p11)

		// Inner wall (facing inward).
		i00 := math3d.Vec3{X: float32(cx + c0*innerBotR), Y: float32(floorY), Z: float32(cz + s0*innerBotR)}
		i10 := math3d.Vec3{X: float32(cx + c1*innerBotR), Y: float32(floorY), Z: float32(cz + s1*innerBotR)}
		i11 := math3d.Vec3{X: float32(cx + c1*innerTopR), Y: float32(baseY + height), Z: float32(cz + s1*innerTopR)}
		i01 := math3d.Vec3{X: float32(cx + c0*innerTopR), Y: float32(baseY + height), Z: float32(cz + s0*innerTopR)}
		mgltAddQuad(sm, i00, i10, i11, i01)

		// Top rim ring connecting outer and inner walls.
		mgltAddQuad(sm, p11, p01, i01, i11)
	}

	// Bottom outer cap and inner floor cap.
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)}
	floorCenter := math3d.Vec3{X: float32(cx), Y: float32(floorY), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		mgltAddTri(sm,
			botCenter,
			math3d.Vec3{X: float32(cx + c0*botR), Y: float32(baseY), Z: float32(cz + s0*botR)},
			math3d.Vec3{X: float32(cx + c1*botR), Y: float32(baseY), Z: float32(cz + s1*botR)})
		mgltAddTri(sm,
			floorCenter,
			math3d.Vec3{X: float32(cx + c1*innerBotR), Y: float32(floorY), Z: float32(cz + s1*innerBotR)},
			math3d.Vec3{X: float32(cx + c0*innerBotR), Y: float32(floorY), Z: float32(cz + s0*innerBotR)})
	}
}

// --- Geometry primitives ---

func mgltAddTri(sm *mgltSubmesh, a, b, c math3d.Vec3) {
	abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	acx, acy, acz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-10 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mgltAddQuad(sm *mgltSubmesh, a, b, c, d math3d.Vec3) {
	abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	adx, ady, adz := float64(d.X-a.X), float64(d.Y-a.Y), float64(d.Z-a.Z)
	nx := aby*adz - abz*ady
	ny := abz*adx - abx*adz
	nz := abx*ady - aby*adx
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-10 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c, d)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mgltAddBox(sm *mgltSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	// +Z front
	mgltAddQuad(sm, math3d.Vec3{X: x0, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z1})
	// -Z back
	mgltAddQuad(sm, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z0})
	// +X right
	mgltAddQuad(sm, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z1})
	// -X left
	mgltAddQuad(sm, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z0})
	// +Y top
	mgltAddQuad(sm, math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x0, Y: y1, Z: z0})
	// -Y bottom
	mgltAddQuad(sm, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x0, Y: y0, Z: z1})
}

// mgltAddPrismQuad extrudes a 2D XY quad along Z from z0 to z1.
func mgltAddPrismQuad(sm *mgltSubmesh, p0, p1, p2, p3 [2]float64, z0, z1 float64) {
	// Ensure CCW winding in XY for the front (+Z) face.
	area := (p1[0]-p0[0])*(p2[1]-p0[1]) - (p1[1]-p0[1])*(p2[0]-p0[0])
	if area < 0 {
		p1, p3 = p3, p1
	}
	f0 := math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(z1)}
	f1 := math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(z1)}
	f2 := math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(z1)}
	f3 := math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(z1)}

	b0 := math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(z0)}
	b1 := math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(z0)}
	b2 := math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(z0)}
	b3 := math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(z0)}

	mgltAddQuad(sm, f0, f1, f2, f3)
	mgltAddQuad(sm, b3, b2, b1, b0)
	mgltAddQuad(sm, b0, b1, f1, f0)
	mgltAddQuad(sm, b1, b2, f2, f1)
	mgltAddQuad(sm, b2, b3, f3, f2)
	mgltAddQuad(sm, b3, b0, f0, f3)
}

// mgltAddBeam adds a rectangular beam oriented from point a to point b.
func mgltAddBeam(sm *mgltSubmesh, a, b math3d.Vec3, w, h float64) {
	dx, dy, dz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 {
		return
	}
	tx, ty, tz := dx/l, dy/l, dz/l
	ux, uy, uz := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		ux, uy, uz = 1.0, 0.0, 0.0
	}
	// r = normalize(t x u)
	rx, ry, rz := mgltNorm3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)
	// v = r x t
	vx, vy, vz := mgltNorm3(ry*tz-rz*ty, rz*tx-rx*tz, rx*ty-ry*tx)

	hw, hh := w*0.5, h*0.5
	pt := func(base math3d.Vec3, sr, sv float64) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + float32(sr*rx+sv*vx),
			Y: base.Y + float32(sr*ry+sv*vy),
			Z: base.Z + float32(sr*rz+sv*vz),
		}
	}

	a0, a1, a2, a3 := pt(a, -hw, -hh), pt(a, hw, -hh), pt(a, hw, hh), pt(a, -hw, hh)
	b0, b1, b2, b3 := pt(b, -hw, -hh), pt(b, hw, -hh), pt(b, hw, hh), pt(b, -hw, hh)

	// 4 side faces + 2 end caps (outward normals).
	mgltAddQuad(sm, a0, a1, b1, b0)
	mgltAddQuad(sm, a1, a2, b2, b1)
	mgltAddQuad(sm, a2, a3, b3, b2)
	mgltAddQuad(sm, a3, a0, b0, b3)
	mgltAddQuad(sm, a3, a2, a1, a0)
	mgltAddQuad(sm, b0, b1, b2, b3)
}

// mgltAddCylinder adds a capped tapered cylinder oriented from a (radius rA) to b (radius rB).
func mgltAddCylinder(sm *mgltSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	dx, dy, dz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 || segs < 3 {
		return
	}
	tx, ty, tz := dx/l, dy/l, dz/l
	ux, uy, uz := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		ux, uy, uz = 1.0, 0.0, 0.0
	}
	rx, ry, rz := mgltNorm3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)
	vx, vy, vz := mgltNorm3(ry*tz-rz*ty, rz*tx-rx*tz, rx*ty-ry*tx)

	ringPt := func(base math3d.Vec3, rad, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return math3d.Vec3{
			X: base.X + float32(rad*(ca*rx+sa*vx)),
			Y: base.Y + float32(rad*(ca*ry+sa*vy)),
			Z: base.Z + float32(rad*(ca*rz+sa*vz)),
		}
	}

	for i := 0; i < segs; i++ {
		ang0 := 2 * math.Pi * float64(i) / float64(segs)
		ang1 := 2 * math.Pi * float64(i+1) / float64(segs)
		pA0 := ringPt(a, rA, ang0)
		pA1 := ringPt(a, rA, ang1)
		pB0 := ringPt(b, rB, ang0)
		pB1 := ringPt(b, rB, ang1)
		mgltAddQuad(sm, pA0, pA1, pB1, pB0)
		if rA > 1e-5 {
			mgltAddTri(sm, a, pA1, pA0)
		}
		if rB > 1e-5 {
			mgltAddTri(sm, b, pB0, pB1)
		}
	}
}

// mgltAddTorus adds a torus centered at c; axis 0=X, 1=Y, 2=Z.
func mgltAddTorus(sm *mgltSubmesh, c math3d.Vec3, majorR, minorR float64, majSegs, minSegs, axis int) {
	eval := func(u, v float64) math3d.Vec3 {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		x, y, z := r*cu, r*su, minorR*sv
		switch axis {
		case 0: // ring normal along X
			return math3d.Vec3{X: c.X + float32(z), Y: c.Y + float32(x), Z: c.Z + float32(y)}
		case 1: // ring normal along Y
			return math3d.Vec3{X: c.X + float32(x), Y: c.Y + float32(z), Z: c.Z + float32(y)}
		default: // ring normal along Z
			return math3d.Vec3{X: c.X + float32(x), Y: c.Y + float32(y), Z: c.Z + float32(z)}
		}
	}

	for i := 0; i < majSegs; i++ {
		u0 := 2 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2 * math.Pi * float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			v0 := 2 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2 * math.Pi * float64(j+1) / float64(minSegs)
			p00 := eval(u0, v0)
			p10 := eval(u1, v0)
			p11 := eval(u1, v1)
			p01 := eval(u0, v1)
			mgltAddQuad(sm, p00, p10, p11, p01)
		}
	}
}

// --- Math, RNG, and I/O helpers ---

func mgltNorm3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgltRNG struct {
	state uint64
}

func mgltNewRNG(seed int64) *mgltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgltRNG{state: s}
}

func (r *mgltRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgltRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgltCleanZero(v[0]), mgltCleanZero(v[1]), mgltCleanZero(v[2])}
}

func mgltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshguillotine-*.tmp")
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
