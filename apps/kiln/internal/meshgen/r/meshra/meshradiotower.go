package meshra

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

var MeshradiotowerCommand = &clikit.Command{
	Name:    "meshradiotower",
	Summary: "Generate procedural open-world radio broadcast, cellular monopole, guyed mast, military comms, rooftop relay, and sci-fi uplink tower GLBs",
	Define:  mrtwDefine,
}

const (
	mrtwDefaultPreset = "lattice"
	mrtwDefaultScale  = 1.0
	mrtwDefaultDishes = 2
	mrtwDefaultSeed   = int64(1)

	mrtwMinScale  = 0.1
	mrtwMaxScale  = 10.0
	mrtwMinHeight = 3.0
	mrtwMaxHeight = 120.0
	mrtwMinDishes = 0
	mrtwMaxDishes = 6
)

type mrtwOptions struct {
	Preset      string
	Scale       float64
	TowerHeight float64
	Dishes      int
	Beacon      bool
	Shelter     bool
	Finish      string
	Seed        int64
}

type mrtwReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	TowerHeight float64    `json:"towerHeight"`
	Dishes      int        `json:"dishes"`
	Beacon      bool       `json:"beacon"`
	Shelter     bool       `json:"shelter"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrtwResult struct {
	clikit.Result
	mrtwReport
}

func mrtwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		scale       float64
		towerHeight float64
		dishes      int
		beacon      bool
		shelter     bool
		finish      string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mrtwDefaultPreset, "tower `style`: lattice, cell, guyed, military, rooftop, or scifi; kiln gen mesh commtower makes a planetary relay, a portable field mast and a subspace array")
	fs.Float64Var(&scale, "scale", mrtwDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.Float64Var(&towerHeight, "tower-height", 0, "tower `height` in meters (0 uses style default; 3.0..120.0)")
	fs.IntVar(&dishes, "dishes", mrtwDefaultDishes, "number of microwave dish drums or transceivers (0..6)")
	fs.BoolVar(&beacon, "beacon", true, "include emissive aviation obstruction or holographic warning beacon")
	fs.BoolVar(&shelter, "shelter", true, "include base equipment shelter, generator housing, or comms cabinet")
	fs.StringVar(&finish, "finish", "", "surface `finish`: aviation, galvanized, rusted, olive, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mrtwDefaultSeed, "deterministic PRNG `seed` for antenna azimuths and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh radiotower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radiotower needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "lattice", "cell", "guyed", "military", "rooftop", "scifi":
		default:
			return clikit.Usagef("-style must be lattice, cell, guyed, military, rooftop, or scifi, got %q", preset)
		}

		if !mrtwIsFinite(scale) || scale < mrtwMinScale || scale > mrtwMaxScale {
			return clikit.Usagef("-scale must be in [%.1f, %.1f], got %v", mrtwMinScale, mrtwMaxScale, scale)
		}
		if !mrtwIsFinite(towerHeight) || (towerHeight != 0 && (towerHeight < mrtwMinHeight || towerHeight > mrtwMaxHeight)) {
			return clikit.Usagef("-tower-height must be 0 or in [%.1f, %.1f], got %v", mrtwMinHeight, mrtwMaxHeight, towerHeight)
		}
		if dishes < mrtwMinDishes || dishes > mrtwMaxDishes {
			return clikit.Usagef("-dishes must be in [%d, %d], got %d", mrtwMinDishes, mrtwMaxDishes, dishes)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" {
			switch finishNorm {
			case "aviation", "galvanized", "rusted", "olive", "scifi":
			default:
				return clikit.Usagef("-finish must be aviation, galvanized, rusted, olive, or scifi, got %q", finish)
			}
		}

		opts := mrtwOptions{
			Preset:      presetNorm,
			Scale:       scale,
			TowerHeight: towerHeight,
			Dishes:      dishes,
			Beacon:      beacon,
			Shelter:     shelter,
			Finish:      finishNorm,
			Seed:        seed,
		}

		rep, err := mrtwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrtwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshradiotower"},
			mrtwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, height=%.2fm, scale=%.2f, dishes=%d, beacon=%t, shelter=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.TowerHeight, rep.Scale, rep.Dishes, rep.Beacon, rep.Shelter, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrtwPresetDefaults(preset string) (height float64, finish string) {
	switch preset {
	case "cell":
		return 22.0, "galvanized"
	case "guyed":
		return 28.0, "aviation"
	case "military":
		return 18.0, "olive"
	case "rooftop":
		return 8.5, "galvanized"
	case "scifi":
		return 26.0, "scifi"
	default: // lattice
		return 24.0, "aviation"
	}
}

type mrtwPalette struct {
	steelPrimary   math3d.Vec4
	steelSecondary math3d.Vec4
	steelRough     float32
	steelMetal     float32
	concrete       math3d.Vec4
	radome         math3d.Vec4
	grating        math3d.Vec4
	beaconBase     math3d.Vec4
	beaconEmissive math3d.Vec3
	shelter        math3d.Vec4
}

func mrtwFinishPalette(finish string) mrtwPalette {
	switch finish {
	case "galvanized":
		return mrtwPalette{
			steelPrimary:   math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1},
			steelSecondary: math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.50, W: 1},
			steelRough:     0.38,
			steelMetal:     0.86,
			concrete:       math3d.Vec4{X: 0.50, Y: 0.49, Z: 0.46, W: 1},
			radome:         math3d.Vec4{X: 0.88, Y: 0.89, Z: 0.90, W: 1},
			grating:        math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.29, W: 1},
			beaconBase:     math3d.Vec4{X: 0.92, Y: 0.12, Z: 0.08, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.2, Y: 0.22, Z: 0.12},
			shelter:        math3d.Vec4{X: 0.68, Y: 0.69, Z: 0.67, W: 1},
		}
	case "rusted":
		return mrtwPalette{
			steelPrimary:   math3d.Vec4{X: 0.44, Y: 0.21, Z: 0.13, W: 1},
			steelSecondary: math3d.Vec4{X: 0.34, Y: 0.26, Z: 0.22, W: 1},
			steelRough:     0.78,
			steelMetal:     0.42,
			concrete:       math3d.Vec4{X: 0.43, Y: 0.41, Z: 0.37, W: 1},
			radome:         math3d.Vec4{X: 0.72, Y: 0.69, Z: 0.64, W: 1},
			grating:        math3d.Vec4{X: 0.24, Y: 0.18, Z: 0.15, W: 1},
			beaconBase:     math3d.Vec4{X: 0.88, Y: 0.16, Z: 0.08, W: 1},
			beaconEmissive: math3d.Vec3{X: 1.9, Y: 0.28, Z: 0.10},
			shelter:        math3d.Vec4{X: 0.46, Y: 0.41, Z: 0.36, W: 1},
		}
	case "olive":
		return mrtwPalette{
			steelPrimary:   math3d.Vec4{X: 0.23, Y: 0.27, Z: 0.19, W: 1},
			steelSecondary: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.16, W: 1},
			steelRough:     0.62,
			steelMetal:     0.55,
			concrete:       math3d.Vec4{X: 0.46, Y: 0.44, Z: 0.38, W: 1},
			radome:         math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.47, W: 1},
			grating:        math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.18, W: 1},
			beaconBase:     math3d.Vec4{X: 0.90, Y: 0.14, Z: 0.08, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.0, Y: 0.20, Z: 0.10},
			shelter:        math3d.Vec4{X: 0.31, Y: 0.34, Z: 0.24, W: 1},
		}
	case "scifi":
		return mrtwPalette{
			steelPrimary:   math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.22, W: 1},
			steelSecondary: math3d.Vec4{X: 0.32, Y: 0.37, Z: 0.44, W: 1},
			steelRough:     0.28,
			steelMetal:     0.88,
			concrete:       math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.28, W: 1},
			radome:         math3d.Vec4{X: 0.78, Y: 0.84, Z: 0.90, W: 1},
			grating:        math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.18, W: 1},
			beaconBase:     math3d.Vec4{X: 0.15, Y: 0.86, Z: 0.98, W: 1},
			beaconEmissive: math3d.Vec3{X: 0.30, Y: 1.90, Z: 2.40},
			shelter:        math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.30, W: 1},
		}
	default: // aviation
		return mrtwPalette{
			steelPrimary:   math3d.Vec4{X: 0.78, Y: 0.12, Z: 0.09, W: 1},
			steelSecondary: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.92, W: 1},
			steelRough:     0.46,
			steelMetal:     0.62,
			concrete:       math3d.Vec4{X: 0.52, Y: 0.51, Z: 0.48, W: 1},
			radome:         math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.91, W: 1},
			grating:        math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.31, W: 1},
			beaconBase:     math3d.Vec4{X: 0.96, Y: 0.10, Z: 0.06, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.4, Y: 0.20, Z: 0.10},
			shelter:        math3d.Vec4{X: 0.64, Y: 0.66, Z: 0.64, W: 1},
		}
	}
}

type mrtwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrtwParts struct {
	steelPrimary   *mrtwSubmesh
	steelSecondary *mrtwSubmesh
	concrete       *mrtwSubmesh
	radome         *mrtwSubmesh
	grating        *mrtwSubmesh
	beacon         *mrtwSubmesh
	shelter        *mrtwSubmesh
}

func mrtwNewParts() *mrtwParts {
	return &mrtwParts{
		steelPrimary:   &mrtwSubmesh{},
		steelSecondary: &mrtwSubmesh{},
		concrete:       &mrtwSubmesh{},
		radome:         &mrtwSubmesh{},
		grating:        &mrtwSubmesh{},
		beacon:         &mrtwSubmesh{},
		shelter:        &mrtwSubmesh{},
	}
}

func (p *mrtwParts) all() []*mrtwSubmesh {
	return []*mrtwSubmesh{
		p.steelPrimary,
		p.steelSecondary,
		p.concrete,
		p.radome,
		p.grating,
		p.beacon,
		p.shelter,
	}
}

type mrtwRNG struct {
	state uint64
}

func mrtwNewRNG(seed int64) *mrtwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrtwRNG{state: s}
}

func (r *mrtwRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mrtwRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrtwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func mrtwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrtwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mrtwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrtwCleanZero(v[0]), mrtwCleanZero(v[1]), mrtwCleanZero(v[2])}
}

func mrtwBuild(opts mrtwOptions) (*scenemodel.Built, mrtwReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrtwDefaultPreset
	}
	switch preset {
	case "lattice", "cell", "guyed", "military", "rooftop", "scifi":
	default:
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: unsupported style %q", opts.Preset)
	}

	defHeight, defFinish := mrtwPresetDefaults(preset)
	height := opts.TowerHeight
	if height == 0 {
		height = defHeight
	}
	if !mrtwIsFinite(height) || height < mrtwMinHeight || height > mrtwMaxHeight {
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: tower-height must be in [%.1f, %.1f], got %v", mrtwMinHeight, mrtwMaxHeight, height)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mrtwDefaultScale
	}
	if !mrtwIsFinite(scale) || scale < mrtwMinScale || scale > mrtwMaxScale {
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: scale must be in [%.1f, %.1f], got %v", mrtwMinScale, mrtwMaxScale, scale)
	}

	if opts.Dishes < mrtwMinDishes || opts.Dishes > mrtwMaxDishes {
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: dishes must be in [%d, %d], got %d", mrtwMinDishes, mrtwMaxDishes, opts.Dishes)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = defFinish
	}
	switch finish {
	case "aviation", "galvanized", "rusted", "olive", "scifi":
	default:
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: unsupported finish %q", opts.Finish)
	}

	p := mrtwNewParts()
	rng := mrtwNewRNG(opts.Seed)

	switch preset {
	case "lattice":
		mrtwBuildLattice(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	case "cell":
		mrtwBuildCell(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	case "guyed":
		mrtwBuildGuyed(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	case "military":
		mrtwBuildMilitary(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	case "rooftop":
		mrtwBuildRooftop(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	case "scifi":
		mrtwBuildSciFi(p, rng, height, opts.Dishes, opts.Beacon, opts.Shelter)
	}

	// Apply uniform scale and ground the entire tower cleanly on Y = 0.
	mrtwScaleAndGround(p, scale)

	pal := mrtwFinishPalette(finish)
	type matEntry struct {
		sub *mrtwSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: p.steelPrimary,
			mat: scenemodel.Material{
				Name:      "tower_steel_primary",
				BaseColor: pal.steelPrimary,
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: p.steelSecondary,
			mat: scenemodel.Material{
				Name:      "tower_steel_secondary",
				BaseColor: pal.steelSecondary,
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: p.concrete,
			mat: scenemodel.Material{
				Name:      "tower_concrete",
				BaseColor: pal.concrete,
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: p.radome,
			mat: scenemodel.Material{
				Name:      "tower_radome",
				BaseColor: pal.radome,
				Roughness: 0.34,
				Metallic:  0.05,
			},
		},
		{
			sub: p.grating,
			mat: scenemodel.Material{
				Name:      "tower_grating",
				BaseColor: pal.grating,
				Roughness: 0.50,
				Metallic:  0.78,
			},
		},
		{
			sub: p.beacon,
			mat: scenemodel.Material{
				Name:      "tower_beacon",
				BaseColor: pal.beaconBase,
				Emissive:  pal.beaconEmissive,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: p.shelter,
			mat: scenemodel.Material{
				Name:      "tower_shelter",
				BaseColor: pal.shelter,
				Roughness: 0.64,
				Metallic:  0.28,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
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
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("radiotower")
	if err := root.AddChild(node); err != nil {
		return nil, mrtwReport{}, fmt.Errorf("gen mesh radiotower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radiotower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radiotower",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mrtwReport{
		Preset:      preset,
		Finish:      finish,
		Scale:       scale,
		TowerHeight: height,
		Dishes:      opts.Dishes,
		Beacon:      opts.Beacon,
		Shelter:     opts.Shelter,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mrtwCleanVec3(bMin),
		BoundsMax:   mrtwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrtwWriteGLB(outPath string, opts mrtwOptions) (mrtwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrtwReport{}, errors.New("gen mesh radiotower: output path is required")
	}

	built, rep, err := mrtwBuild(opts)
	if err != nil {
		return mrtwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrtwReport{}, fmt.Errorf("gen mesh radiotower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrtwReport{}, fmt.Errorf("gen mesh radiotower: mkdir: %w", err)
	}
	if err := mrtwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrtwReport{}, fmt.Errorf("gen mesh radiotower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrtwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mrtw-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mrtwScaleAndGround(p *mrtwParts, scale float64) {
	s := float32(scale)
	minY := float32(math.Inf(1))
	for _, sub := range p.all() {
		for i := range sub.positions {
			sub.positions[i].X *= s
			sub.positions[i].Y *= s
			sub.positions[i].Z *= s
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if math.IsInf(float64(minY), 1) {
		return
	}
	for _, sub := range p.all() {
		for i := range sub.positions {
			sub.positions[i].Y -= minY
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 1: 4-Leg Tapered Aviation-Painted Steel Lattice Broadcast Tower
// -----------------------------------------------------------------------------

func mrtwBuildLattice(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	spireH := math.Max(1.6, height*0.14)
	bodyH := height - spireH
	baseHalf := math.Max(1.1, bodyH*0.115)
	topHalf := math.Max(0.32, baseHalf*0.26)

	footingH := math.Min(0.65, height*0.035)
	footingW := math.Max(0.55, baseHalf*0.36)

	// Four concrete foundation piers with anchor plates.
	cornerSigns := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, cs := range cornerSigns {
		fx := cs[0] * baseHalf
		fz := cs[1] * baseHalf
		mrtwAddBox(p.concrete, fx, footingH*0.5, fz, footingW, footingH, footingW)
		mrtwAddBox(p.grating, fx, footingH+0.03, fz, footingW*0.62, 0.06, footingW*0.62)
	}

	bays := int(math.Round(bodyH / 2.6))
	if bays < 4 {
		bays = 4
	}
	if bays > 14 {
		bays = 14
	}

	legR := math.Max(0.055, bodyH*0.0038)
	braceR := legR * 0.62

	// Helper to interpolate half-width at normalized height t in [0, 1].
	halfAt := func(t float64) float64 {
		// Slight concave Eiffel-style taper near the base.
		k := math.Pow(t, 0.85)
		return baseHalf + (topHalf-baseHalf)*k
	}

	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		y0 := footingH + t0*(bodyH-footingH)
		y1 := footingH + t1*(bodyH-footingH)
		h0 := halfAt(t0)
		h1 := halfAt(t1)

		// Alternate red/white aviation paint bands by bay.
		baySub := p.steelPrimary
		if b%2 == 1 {
			baySub = p.steelSecondary
		}

		// Four corner legs and X-bracing on all four faces.
		for c := 0; c < 4; c++ {
			nc := (c + 1) % 4
			a0 := math3d.Vec3{X: float32(cornerSigns[c][0] * h0), Y: float32(y0), Z: float32(cornerSigns[c][1] * h0)}
			a1 := math3d.Vec3{X: float32(cornerSigns[c][0] * h1), Y: float32(y1), Z: float32(cornerSigns[c][1] * h1)}
			b0 := math3d.Vec3{X: float32(cornerSigns[nc][0] * h0), Y: float32(y0), Z: float32(cornerSigns[nc][1] * h0)}
			b1 := math3d.Vec3{X: float32(cornerSigns[nc][0] * h1), Y: float32(y1), Z: float32(cornerSigns[nc][1] * h1)}

			mrtwAddStrut(baySub, a0, a1, legR, 6)
			// Horizontal top girt.
			mrtwAddStrut(baySub, a1, b1, braceR*1.05, 6)
			// X-bracing diagonals.
			mrtwAddStrut(baySub, a0, b1, braceR, 6)
			mrtwAddStrut(baySub, b0, a1, braceR, 6)
		}
	}

	// Maintenance platform around 74% of body height.
	platT := 0.74
	platY := footingH + platT*(bodyH-footingH)
	platHalf := halfAt(platT) + 0.52
	mrtwAddSquarePlatform(p.grating, p.steelSecondary, platY, platHalf, 1.05)

	// Top crown deck.
	mrtwAddSquarePlatform(p.grating, p.steelPrimary, bodyH, topHalf+0.25, 0.90)

	// Vertical climbing ladder running up the +Z interior side to the maintenance platform.
	ladderZ := topHalf * 0.45
	mrtwAddLadder(p.grating, 0, ladderZ, footingH, bodyH, 0.42, 0)

	// Microwave dish drums mounted along the upper bays.
	baseAngle := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < dishes; i++ {
		frac := 0.56 + 0.36*float64(i+1)/float64(dishes+1)
		dy := footingH + frac*(bodyH-footingH)
		dh := halfAt(frac)
		yaw := baseAngle + float64(i)*(2.0*math.Pi/float64(math.Max(3, float64(dishes)))) + rng.rangeF(-0.22, 0.22)
		dist := dh + 0.35
		dx := math.Cos(yaw) * dist
		dz := math.Sin(yaw) * dist
		dishR := math.Max(0.32, math.Min(0.85, height*0.028)) * rng.rangeF(0.88, 1.12)
		mrtwAddDishDrum(p.radome, p.grating, math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)}, yaw, dishR, dishR*0.62)
	}

	// Top lightning spire with dipole cross-arms.
	mrtwAddCylinder(p.steelSecondary, 0, bodyH, 0, legR*1.4, legR*0.42, spireH, 10)
	for k := 0; k < 3; k++ {
		ay := bodyH + spireH*(0.28+0.22*float64(k))
		armLen := 0.55 - 0.10*float64(k)
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: float32(-armLen), Y: float32(ay), Z: 0},
			math3d.Vec3{X: float32(armLen), Y: float32(ay), Z: 0},
			0.022, 6)
	}

	// Aviation obstruction beacon at the tip (and mid-height corner markers on tall towers).
	if beacon {
		mrtwAddCylinder(p.grating, 0, bodyH+spireH-0.12, 0, 0.11, 0.09, 0.16, 10)
		mrtwAddSphere(p.beacon, 0, bodyH+spireH+0.12, 0, 0.14, 12, 8)
		if height >= 16.0 {
			midT := 0.50
			midY := footingH + midT*(bodyH-footingH)
			midH := halfAt(midT)
			mrtwAddSphere(p.beacon, midH+0.12, midY, midH+0.12, 0.09, 10, 6)
			mrtwAddSphere(p.beacon, -midH-0.12, midY, -midH-0.12, 0.09, 10, 6)
		}
	}

	// Ground equipment shelter beside the tower with elevated cable bridge.
	if shelter {
		sx := math.Max(2.4, baseHalf*1.15)
		sy := 2.45
		sz := math.Max(1.9, baseHalf*0.92)
		cx := baseHalf + sx*0.5 + 1.15
		mrtwAddShelter(p.shelter, p.concrete, p.steelSecondary, p.grating, cx, 0, 0, sx, sy, sz)
		// Overhead steel cable tray bridge from shelter into tower base.
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: float32(baseHalf * 0.5), Y: 2.05, Z: 0},
			math3d.Vec3{X: float32(cx - sx*0.5), Y: 2.05, Z: 0},
			0.08, 6)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Galvanized Monopole Cellular Tower
// -----------------------------------------------------------------------------

func mrtwBuildCell(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	spireH := math.Max(1.2, height*0.09)
	poleH := height - spireH
	baseR := math.Max(0.32, poleH*0.024)
	topR := math.Max(0.14, baseR*0.42)

	// Octagonal concrete foundation pad + bolted steel base flange.
	padH := 0.55
	padR := baseR * 2.6
	mrtwAddCylinder(p.concrete, 0, 0, 0, padR, padR*0.95, padH, 8)
	mrtwAddCylinder(p.grating, 0, padH, 0, baseR*1.42, baseR*1.42, 0.10, 12)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		bx := math.Cos(ang) * baseR * 1.24
		bz := math.Sin(ang) * baseR * 1.24
		mrtwAddCylinder(p.steelSecondary, bx, padH+0.10, bz, 0.04, 0.04, 0.12, 6)
	}

	// Tapered 12-sided galvanized monopole shaft.
	mrtwAddCylinder(p.steelPrimary, 0, padH+0.10, 0, baseR, topR, poleH-(padH+0.10), 12)

	// Splice flange collars along shaft.
	collarCount := int(poleH / 5.5)
	for i := 1; i <= collarCount; i++ {
		t := float64(i) / float64(collarCount+1)
		cy := padH + 0.10 + t*(poleH-(padH+0.10))
		cr := baseR + (topR-baseR)*t
		mrtwAddCylinder(p.steelSecondary, 0, cy-0.06, 0, cr*1.12, cr*1.12, 0.12, 12)
	}

	// Climbing pegs along -Z face.
	stepCount := int((poleH - 1.5) / 0.55)
	for i := 0; i < stepCount; i++ {
		sy := 1.2 + float64(i)*0.55
		t := (sy - padH) / (poleH - padH)
		if t < 0 || t > 0.94 {
			continue
		}
		sr := baseR + (topR-baseR)*t
		side := 0.14
		if i%2 == 1 {
			side = -0.14
		}
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: float32(side), Y: float32(sy), Z: float32(-sr * 0.95)},
			math3d.Vec3{X: float32(side), Y: float32(sy), Z: float32(-sr - 0.18)},
			0.018, 6)
	}

	// Triangular cellular sector antenna head(s).
	headLevels := []float64{0.89}
	if height >= 17.0 {
		headLevels = append(headLevels, 0.77)
	}
	headYaw := rng.rangeF(0, 2*math.Pi/3.0)
	for lvlIdx, frac := range headLevels {
		hy := padH + frac*(poleH-padH)
		hr := baseR + (topR-baseR)*frac
		ringR := math.Max(0.95, hr*3.6) - float64(lvlIdx)*0.12

		// Mounting collar + 3 radial boom arms + triangular face bars.
		mrtwAddCylinder(p.grating, 0, hy-0.14, 0, hr*1.25, hr*1.25, 0.28, 10)
		var triCorners [3]math3d.Vec3
		for s := 0; s < 3; s++ {
			ang := headYaw + float64(s)*(2.0*math.Pi/3.0)
			cx := math.Cos(ang) * ringR
			cz := math.Sin(ang) * ringR
			triCorners[s] = math3d.Vec3{X: float32(cx), Y: float32(hy), Z: float32(cz)}
			mrtwAddStrut(p.grating, math3d.Vec3{X: 0, Y: float32(hy), Z: 0}, triCorners[s], 0.045, 6)
		}
		for s := 0; s < 3; s++ {
			ns := (s + 1) % 3
			mrtwAddStrut(p.steelSecondary, triCorners[s], triCorners[ns], 0.04, 6)
			// Three cellular sector panels per face.
			faceYaw := math.Atan2(float64(triCorners[ns].Z-triCorners[s].Z), float64(triCorners[ns].X-triCorners[s].X)) + math.Pi*0.5
			for k := 0; k < 3; k++ {
				u := 0.22 + 0.28*float64(k)
				px := float64(triCorners[s].X)*(1-u) + float64(triCorners[ns].X)*u
				pz := float64(triCorners[s].Z)*(1-u) + float64(triCorners[ns].Z)*u
				px += math.Cos(faceYaw) * 0.16
				pz += math.Sin(faceYaw) * 0.16
				mrtwAddSectorPanel(p.radome, p.grating, math3d.Vec3{X: float32(px), Y: float32(hy + 0.10), Z: float32(pz)}, faceYaw, 0.26, 1.45, 0.14)
			}
		}
	}

	// Microwave backhaul dish drums mounted below the sector head.
	for i := 0; i < dishes; i++ {
		frac := 0.50 + 0.22*float64(i+1)/float64(dishes+1)
		dy := padH + frac*(poleH-padH)
		dr := baseR + (topR-baseR)*frac
		yaw := headYaw + float64(i)*(2.0*math.Pi/float64(math.Max(2, float64(dishes)))) + 0.5
		dist := dr + 0.36
		dishR := math.Max(0.30, math.Min(0.70, height*0.025))
		mrtwAddDishDrum(p.radome, p.grating, math3d.Vec3{X: float32(math.Cos(yaw) * dist), Y: float32(dy), Z: float32(math.Sin(yaw) * dist)}, yaw, dishR, dishR*0.60)
	}

	// Top lightning rod + optional red obstruction beacon.
	mrtwAddCylinder(p.steelSecondary, 0, poleH, 0, topR*0.45, 0.025, spireH, 8)
	if beacon {
		mrtwAddSphere(p.beacon, 0, poleH+spireH+0.10, 0, 0.12, 12, 8)
	}

	// Ground equipment shelter box + cable bridge.
	if shelter {
		sx, sy, sz := 2.8, 2.5, 2.2
		cx := padR + sx*0.5 + 1.0
		mrtwAddShelter(p.shelter, p.concrete, p.steelSecondary, p.grating, cx, 0, 0, sx, sy, sz)
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: float32(baseR), Y: 2.0, Z: 0},
			math3d.Vec3{X: float32(cx - sx*0.5), Y: 2.0, Z: 0},
			0.07, 6)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Slender Triangular Guyed-Wire Rural Radio Mast
// -----------------------------------------------------------------------------

func mrtwBuildGuyed(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	spireH := math.Max(1.8, height*0.10)
	mastH := height - spireH
	mastR := math.Max(0.30, math.Min(0.75, height*0.022))

	// Central concrete pedestal and tapered steel pivot base.
	pedH := 0.55
	mrtwAddCylinder(p.concrete, 0, 0, 0, mastR*1.65, mastR*1.45, pedH, 6)
	mrtwAddCylinder(p.grating, 0, pedH, 0, mastR*0.65, mastR*0.32, 0.35, 6)

	baseY := pedH + 0.35
	bays := int(math.Round((mastH - baseY) / 1.85))
	if bays < 6 {
		bays = 6
	}
	if bays > 22 {
		bays = 22
	}

	legR := math.Max(0.032, mastR*0.095)
	braceR := legR * 0.62

	// Equilateral triangle corner offsets.
	var tri [3][2]float64
	for c := 0; c < 3; c++ {
		ang := float64(c)*(2.0*math.Pi/3.0) - math.Pi/2.0
		tri[c] = [2]float64{math.Cos(ang) * mastR, math.Sin(ang) * mastR}
	}

	// Converging base taper struts from pivot to first bay.
	pivot := math3d.Vec3{X: 0, Y: float32(pedH + 0.12), Z: 0}
	for c := 0; c < 3; c++ {
		mrtwAddStrut(p.steelPrimary, pivot, math3d.Vec3{X: float32(tri[c][0]), Y: float32(baseY), Z: float32(tri[c][1])}, legR, 6)
	}

	// Slender triangular mast bays with alternating aviation paint bands.
	bandSize := 2
	for b := 0; b < bays; b++ {
		y0 := baseY + float64(b)*(mastH-baseY)/float64(bays)
		y1 := baseY + float64(b+1)*(mastH-baseY)/float64(bays)
		baySub := p.steelPrimary
		if (b/bandSize)%2 == 1 {
			baySub = p.steelSecondary
		}
		for c := 0; c < 3; c++ {
			nc := (c + 1) % 3
			a0 := math3d.Vec3{X: float32(tri[c][0]), Y: float32(y0), Z: float32(tri[c][1])}
			a1 := math3d.Vec3{X: float32(tri[c][0]), Y: float32(y1), Z: float32(tri[c][1])}
			b0 := math3d.Vec3{X: float32(tri[nc][0]), Y: float32(y0), Z: float32(tri[nc][1])}
			b1 := math3d.Vec3{X: float32(tri[nc][0]), Y: float32(y1), Z: float32(tri[nc][1])}

			mrtwAddStrut(baySub, a0, a1, legR, 6)
			mrtwAddStrut(baySub, a1, b1, braceR, 6)
			if b%2 == 0 {
				mrtwAddStrut(baySub, a0, b1, braceR, 6)
			} else {
				mrtwAddStrut(baySub, b0, a1, braceR, 6)
			}
		}
	}

	// Three concrete guy-wire anchor blocks and multi-tier tensioned steel guy cables.
	anchorDist := math.Max(3.2, mastH*0.36)
	guyLevels := []float64{0.42, 0.72, 0.94}
	if height < 14.0 {
		guyLevels = []float64{0.52, 0.92}
	}
	for c := 0; c < 3; c++ {
		ang := float64(c)*(2.0*math.Pi/3.0) - math.Pi/2.0
		ax := math.Cos(ang) * anchorDist
		az := math.Sin(ang) * anchorDist
		// Concrete anchor block + steel anchor lug.
		mrtwAddRotatedBox(p.concrete, ax, 0.28, az, 0.85, 0.56, 0.65, -ang)
		lug := math3d.Vec3{X: float32(ax), Y: 0.60, Z: float32(az)}
		mrtwAddCylinder(p.grating, ax, 0.52, az, 0.06, 0.06, 0.22, 6)

		for _, frac := range guyLevels {
			gy := baseY + frac*(mastH-baseY)
			attach := math3d.Vec3{X: float32(tri[c][0]), Y: float32(gy), Z: float32(tri[c][1])}
			mrtwAddStrut(p.grating, attach, lug, 0.018, 6)
			// Turnbuckle sleeve near the ground anchor.
			tbA := mrtwLerpVec3(lug, attach, 0.04)
			tbB := mrtwLerpVec3(lug, attach, 0.10)
			mrtwAddStrut(p.steelSecondary, tbA, tbB, 0.032, 6)
		}
	}

	// Microwave dish drums along the upper mast.
	baseAngle := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < dishes; i++ {
		frac := 0.58 + 0.34*float64(i+1)/float64(dishes+1)
		dy := baseY + frac*(mastH-baseY)
		yaw := baseAngle + float64(i)*(2.0*math.Pi/float64(math.Max(2, float64(dishes))))
		dist := mastR + 0.34
		dishR := math.Max(0.28, math.Min(0.68, height*0.022))
		mrtwAddDishDrum(p.radome, p.grating, math3d.Vec3{X: float32(math.Cos(yaw) * dist), Y: float32(dy), Z: float32(math.Sin(yaw) * dist)}, yaw, dishR, dishR*0.60)
	}

	// Top broadcast dipole whip spire + optional aviation warning beacon.
	mrtwAddCylinder(p.steelSecondary, 0, mastH, 0, legR*1.4, 0.02, spireH, 8)
	for k := 0; k < 4; k++ {
		ay := mastH + spireH*(0.18+0.19*float64(k))
		ang := float64(k) * math.Pi * 0.5
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: 0, Y: float32(ay), Z: 0},
			math3d.Vec3{X: float32(math.Cos(ang) * 0.55), Y: float32(ay), Z: float32(math.Sin(ang) * 0.55)},
			0.02, 6)
	}
	if beacon {
		mrtwAddSphere(p.beacon, 0, mastH+spireH+0.11, 0, 0.13, 12, 8)
	}

	// Compact rural transmitter cabinet / shelter placed between two guy lines.
	if shelter {
		shAng := math.Pi / 6.0
		shDist := mastR + 2.4
		mrtwAddShelter(p.shelter, p.concrete, p.steelSecondary, p.grating,
			math.Cos(shAng)*shDist, math.Sin(shAng)*shDist, -shAng, 2.2, 2.2, 1.8)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Military Outpost Tactical Comms Tower
// -----------------------------------------------------------------------------

func mrtwBuildMilitary(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	spireH := math.Max(1.6, height*0.13)
	deckY := height - spireH
	baseHalf := math.Max(1.3, deckY*0.13)
	topHalf := math.Max(0.68, baseHalf*0.48)
	footH := 0.45

	cornerSigns := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, cs := range cornerSigns {
		mrtwAddBox(p.concrete, cs[0]*baseHalf, footH*0.5, cs[1]*baseHalf, 0.72, footH, 0.72)
	}

	bays := int(math.Round((deckY - footH) / 2.2))
	if bays < 4 {
		bays = 4
	}
	if bays > 12 {
		bays = 12
	}

	legR := math.Max(0.065, deckY*0.0044)
	braceR := legR * 0.65

	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		y0 := footH + t0*(deckY-footH)
		y1 := footH + t1*(deckY-footH)
		h0 := baseHalf + (topHalf-baseHalf)*t0
		h1 := baseHalf + (topHalf-baseHalf)*t1

		for c := 0; c < 4; c++ {
			nc := (c + 1) % 4
			a0 := math3d.Vec3{X: float32(cornerSigns[c][0] * h0), Y: float32(y0), Z: float32(cornerSigns[c][1] * h0)}
			a1 := math3d.Vec3{X: float32(cornerSigns[c][0] * h1), Y: float32(y1), Z: float32(cornerSigns[c][1] * h1)}
			b0 := math3d.Vec3{X: float32(cornerSigns[nc][0] * h0), Y: float32(y0), Z: float32(cornerSigns[nc][1] * h0)}
			b1 := math3d.Vec3{X: float32(cornerSigns[nc][0] * h1), Y: float32(y1), Z: float32(cornerSigns[nc][1] * h1)}

			mrtwAddStrut(p.steelPrimary, a0, a1, legR, 6)
			mrtwAddStrut(p.steelSecondary, a1, b1, braceR*1.1, 6)
			mrtwAddStrut(p.steelPrimary, a0, b1, braceR, 6)
			mrtwAddStrut(p.steelPrimary, b0, a1, braceR, 6)
		}
	}

	// Reinforced upper comms platform with full perimeter guardrail.
	platHalf := topHalf + 0.62
	mrtwAddSquarePlatform(p.grating, p.steelSecondary, deckY, platHalf, 1.10)
	mrtwAddLadder(p.grating, 0, topHalf*0.55, footH, deckY, 0.44, 0)

	// Tactical parabolic microwave dishes around the upper deck and tower sides.
	baseAngle := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < dishes; i++ {
		yaw := baseAngle + float64(i)*(2.0*math.Pi/float64(math.Max(2, float64(dishes))))
		var dy, dist float64
		if i%2 == 0 {
			dy = deckY + 0.72
			dist = platHalf + 0.16
		} else {
			frac := 0.58 + 0.25*float64(i)/float64(math.Max(1, float64(dishes)))
			dy = footH + frac*(deckY-footH)
			dist = baseHalf + (topHalf-baseHalf)*frac + 0.36
		}
		dishR := math.Max(0.42, math.Min(0.90, height*0.036))
		mrtwAddParabolicDish(p.radome, p.grating, math3d.Vec3{X: float32(math.Cos(yaw) * dist), Y: float32(dy), Z: float32(math.Sin(yaw) * dist)}, yaw, 0.12, dishR)
	}

	// Directional Yagi-Uda tactical arrays on top mast outriggers.
	mrtwAddCylinder(p.steelSecondary, 0, deckY, 0, 0.08, 0.04, spireH, 8)
	for k := 0; k < 2; k++ {
		yy := deckY + spireH*(0.45+0.30*float64(k))
		yaw := baseAngle + float64(k)*math.Pi + 0.6
		mrtwAddYagi(p.grating, math3d.Vec3{X: 0, Y: float32(yy), Z: 0}, yaw, 1.6, 6)
	}

	// Corner HF whip antennas on platform corners.
	for _, cs := range cornerSigns {
		mrtwAddCylinder(p.grating, cs[0]*platHalf*0.92, deckY+1.05, cs[1]*platHalf*0.92, 0.022, 0.008, 1.8, 6)
	}

	if beacon {
		mrtwAddSphere(p.beacon, 0, deckY+spireH+0.11, 0, 0.12, 12, 8)
	}

	// Sandbagged & fenced perimeter compound around the tower base.
	fenceHalf := baseHalf + 1.55
	mrtwAddMilitaryPerimeter(p.concrete, p.grating, p.steelSecondary, fenceHalf, rng)

	// Olive-drab field generator / tactical comms shelter inside the base.
	if shelter {
		sx, sy, sz := 2.4, 1.85, 1.55
		cx := baseHalf + sx*0.5 + 0.65
		mrtwAddShelter(p.shelter, p.concrete, p.steelSecondary, p.grating, cx, 0, 0, sx, sy, sz)
		// Diesel exhaust stack on generator roof.
		mrtwAddCylinder(p.grating, cx+sx*0.32, sy+0.12, sz*0.28, 0.055, 0.055, 0.85, 8)
	}
}

func mrtwAddMilitaryPerimeter(sandbag, postSub, railSub *mrtwSubmesh, half float64, rng *mrtwRNG) {
	// Perimeter fence posts and top/mid rails with an entry opening on +X.
	postH := 1.85
	segs := 4
	for side := 0; side < 4; side++ {
		for i := 0; i <= segs; i++ {
			u := -half + 2.0*half*float64(i)/float64(segs)
			var x, z float64
			switch side {
			case 0: // -Z
				x, z = u, -half
			case 1: // +Z
				x, z = u, half
			case 2: // -X
				x, z = -half, u
			case 3: // +X (leave center gate gap)
				if math.Abs(u) < half*0.32 {
					continue
				}
				x, z = half, u
			}
			mrtwAddCylinder(postSub, x, 0, z, 0.04, 0.04, postH, 6)
		}
	}
	// Fence rails on the 3 solid sides.
	for _, ry := range []float64{0.85, 1.65} {
		mrtwAddStrut(railSub, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(-half)}, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(-half)}, 0.024, 6)
		mrtwAddStrut(railSub, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(half)}, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(half)}, 0.024, 6)
		mrtwAddStrut(railSub, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(-half)}, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(half)}, 0.024, 6)
	}
	// Low sandbag berm courses along -Z and -X faces.
	bagL, bagH, bagW := 0.56, 0.20, 0.32
	for course := 0; course < 3; course++ {
		cy := bagH*0.5 + float64(course)*bagH
		offset := 0.0
		if course%2 == 1 {
			offset = bagL * 0.45
		}
		for x := -half + 0.35 + offset; x < half-0.35; x += bagL * 1.04 {
			mrtwAddRotatedBox(sandbag, x, cy, -half+0.28, bagL, bagH, bagW, rng.rangeF(-0.06, 0.06))
		}
		for z := -half + 0.55 + offset; z < half-0.35; z += bagL * 1.04 {
			mrtwAddRotatedBox(sandbag, -half+0.28, cy, z, bagW, bagH, bagL, rng.rangeF(-0.06, 0.06))
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Compact Urban Building Rooftop Steel Relay Mast
// -----------------------------------------------------------------------------

func mrtwBuildRooftop(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	sledHalf := math.Max(1.15, math.Min(2.2, height*0.18))
	sledH := 0.12

	// Non-penetrating rooftop steel sled frame with concrete ballast blocks.
	mrtwAddBox(p.grating, 0, sledH*0.5, -sledHalf, sledHalf*2.0, sledH, 0.14)
	mrtwAddBox(p.grating, 0, sledH*0.5, sledHalf, sledHalf*2.0, sledH, 0.14)
	mrtwAddBox(p.grating, -sledHalf, sledH*0.5, 0, 0.14, sledH, sledHalf*2.0)
	mrtwAddBox(p.grating, sledHalf, sledH*0.5, 0, 0.14, sledH, sledHalf*2.0)
	mrtwAddBox(p.grating, 0, sledH*0.5, 0, sledHalf*2.0, sledH, 0.16)
	mrtwAddBox(p.grating, 0, sledH*0.5, 0, 0.16, sledH, sledHalf*2.0)

	// Concrete ballast trays at the 4 corners of the sled.
	cornerSigns := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, cs := range cornerSigns {
		bx := cs[0] * (sledHalf - 0.34)
		bz := cs[1] * (sledHalf - 0.34)
		mrtwAddBox(p.concrete, bx, sledH+0.14, bz, 0.58, 0.28, 0.58)
	}

	// Central mast + 4 angled tripod/quad stabilizer struts.
	mastR := math.Max(0.10, math.Min(0.20, height*0.018))
	mastH := height * 0.88
	mrtwAddCylinder(p.steelPrimary, 0, sledH, 0, mastR, mastR*0.72, mastH, 10)
	braceTopY := math.Min(mastH*0.42, 2.8)
	for _, cs := range cornerSigns {
		mrtwAddStrut(p.steelSecondary,
			math3d.Vec3{X: float32(cs[0] * (sledHalf - 0.12)), Y: float32(sledH + 0.05), Z: float32(cs[1] * (sledHalf - 0.12))},
			math3d.Vec3{X: 0, Y: float32(braceTopY), Z: 0},
			0.036, 6)
	}

	// Upper circular mounting collar + 3 cellular sector panels.
	headY := mastH * 0.80
	ringR := mastR + 0.42
	mrtwAddDiskRing(p.grating, 0, headY, 0, ringR-0.06, ringR, 0.08, 12)
	baseYaw := rng.rangeF(0, 2*math.Pi/3.0)
	for s := 0; s < 3; s++ {
		ang := baseYaw + float64(s)*(2.0*math.Pi/3.0)
		sx := math.Cos(ang) * (ringR + 0.12)
		sz := math.Sin(ang) * (ringR + 0.12)
		mrtwAddStrut(p.grating, math3d.Vec3{X: 0, Y: float32(headY), Z: 0}, math3d.Vec3{X: float32(sx), Y: float32(headY), Z: float32(sz)}, 0.028, 6)
		mrtwAddSectorPanel(p.radome, p.grating, math3d.Vec3{X: float32(sx), Y: float32(headY), Z: float32(sz)}, ang, 0.24, 1.25, 0.13)
	}

	// Compact microwave link dish drums.
	for i := 0; i < dishes; i++ {
		dy := mastH * (0.48 + 0.24*float64(i+1)/float64(dishes+1))
		yaw := baseYaw + float64(i)*(2.0*math.Pi/float64(math.Max(2, float64(dishes)))) + 0.9
		dist := mastR + 0.30
		dishR := math.Max(0.24, math.Min(0.48, height*0.042))
		mrtwAddDishDrum(p.radome, p.grating, math3d.Vec3{X: float32(math.Cos(yaw) * dist), Y: float32(dy), Z: float32(math.Sin(yaw) * dist)}, yaw, dishR, dishR*0.58)
	}

	// Top lightning whip + optional red obstruction beacon.
	spireH := height - mastH
	mrtwAddCylinder(p.steelSecondary, 0, mastH, 0, mastR*0.42, 0.018, spireH, 8)
	if beacon {
		mrtwAddSphere(p.beacon, 0, mastH+spireH+0.09, 0, 0.10, 10, 6)
	}

	// Rooftop cable tray + compact outdoor steel telecom cabinet.
	if shelter {
		cabX := sledHalf + 1.15
		// Elevated steel cable tray from mast to cabinet.
		mrtwAddBox(p.grating, (cabX-0.45)*0.5, 0.26, 0, cabX-0.45, 0.06, 0.28)
		mrtwAddBox(p.concrete, cabX, 0.06, 0, 1.15, 0.12, 0.95)
		mrtwAddBox(p.shelter, cabX, 0.12+0.78, 0, 0.96, 1.56, 0.76)
		mrtwAddBox(p.steelSecondary, cabX, 0.12+1.56+0.04, 0, 1.06, 0.08, 0.86)
		// Vent louvers on cabinet front.
		mrtwAddBox(p.grating, cabX-0.49, 0.12+1.15, 0, 0.04, 0.32, 0.46)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: Sci-Fi Orbital-Uplink Transmission Spire
// -----------------------------------------------------------------------------

func mrtwBuildSciFi(p *mrtwParts, rng *mrtwRNG, height float64, dishes int, beacon, shelter bool) {
	baseR := math.Max(1.8, height*0.10)
	plinthH := math.Max(0.75, height*0.04)

	// Armored hexagonal base plinth.
	mrtwAddCylinder(p.concrete, 0, 0, 0, baseR*1.25, baseR*1.05, plinthH, 6)
	mrtwAddCylinder(p.steelSecondary, 0, plinthH, 0, baseR*0.92, baseR*0.76, plinthH*0.55, 6)

	coreStartY := plinthH * 1.55
	spireH := height - coreStartY
	coreRBottom := math.Max(0.36, baseR*0.24)
	coreRTop := math.Max(0.10, coreRBottom*0.28)

	// Sleek central armored spire core.
	mrtwAddCylinder(p.steelPrimary, 0, coreStartY, 0, coreRBottom, coreRTop, spireH*0.86, 8)
	// Upper emitter needle.
	mrtwAddCylinder(p.steelSecondary, 0, coreStartY+spireH*0.86, 0, coreRTop*0.85, 0.03, spireH*0.14, 8)

	// Four swept armored buttress fins converging along the spire.
	for f := 0; f < 4; f++ {
		ang := float64(f) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(ca * baseR * 0.92), Y: float32(plinthH * 0.85), Z: float32(sa * baseR * 0.92)}
		p1 := math3d.Vec3{X: float32(ca * baseR * 0.56), Y: float32(coreStartY + spireH*0.34), Z: float32(sa * baseR * 0.56)}
		p2 := math3d.Vec3{X: float32(ca * coreRBottom * 1.15), Y: float32(coreStartY + spireH*0.72), Z: float32(sa * coreRBottom * 1.15)}
		mrtwAddStrut(p.steelPrimary, p0, p1, math.Max(0.11, baseR*0.075), 6)
		mrtwAddStrut(p.steelSecondary, p1, p2, math.Max(0.08, baseR*0.052), 6)
		// Cross-tie into core.
		mrtwAddStrut(p.grating, p1, math3d.Vec3{X: 0, Y: p1.Y, Z: 0}, 0.06, 6)
	}

	// Concentric glowing orbital-uplink energy rings around the upper spire.
	ringCount := 4
	for r := 0; r < ringCount; r++ {
		frac := 0.42 + 0.13*float64(r)
		ry := coreStartY + spireH*frac
		outerR := (baseR*0.68 - float64(r)*baseR*0.10)
		if outerR < coreRBottom*1.6 {
			outerR = coreRBottom * 1.6
		}
		innerR := outerR - 0.14
		// Structural outer collar + inner emissive energy ring.
		mrtwAddDiskRing(p.steelSecondary, 0, ry, 0, innerR-0.06, outerR+0.06, 0.10, 16)
		if beacon {
			mrtwAddDiskRing(p.beacon, 0, ry, 0, innerR-0.02, outerR-0.02, 0.14, 16)
		}
		// 4 radial struts holding the ring to the central core.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			mrtwAddStrut(p.grating,
				math3d.Vec3{X: 0, Y: float32(ry), Z: 0},
				math3d.Vec3{X: float32(math.Cos(ang) * innerR), Y: float32(ry), Z: float32(math.Sin(ang) * innerR)},
				0.035, 6)
		}
	}

	// Articulated orbital-uplink parabolic transceiver dishes.
	baseAngle := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < dishes; i++ {
		frac := 0.28 + 0.46*float64(i+1)/float64(dishes+1)
		dy := coreStartY + spireH*frac
		yaw := baseAngle + float64(i)*(2.0*math.Pi/float64(math.Max(2, float64(dishes))))
		dist := coreRBottom + 0.65
		dishR := math.Max(0.45, math.Min(1.05, height*0.036))
		mrtwAddParabolicDish(p.radome, p.steelSecondary, math3d.Vec3{X: float32(math.Cos(yaw) * dist), Y: float32(dy), Z: float32(math.Sin(yaw) * dist)}, yaw, 0.35, dishR)
	}

	// Holographic beacon core at the apex.
	if beacon {
		apexY := coreStartY + spireH
		mrtwAddSphere(p.beacon, 0, apexY+0.18, 0, 0.24, 14, 10)
		mrtwAddDiskRing(p.beacon, 0, apexY+0.18, 0, 0.38, 0.46, 0.05, 16)
	}

	// Sleek sci-fi uplink terminal pod at the base.
	if shelter {
		podDist := baseR*1.35 + 1.4
		mrtwAddBox(p.concrete, podDist, 0.16, 0, 2.6, 0.32, 2.0)
		mrtwAddBox(p.shelter, podDist, 0.32+1.05, 0, 2.3, 2.1, 1.7)
		mrtwAddBox(p.steelSecondary, podDist, 0.32+2.1+0.10, 0, 2.48, 0.20, 1.88)
		if beacon {
			// Glowing status strip on terminal pod.
			mrtwAddBox(p.beacon, podDist-1.17, 0.32+1.45, 0, 0.05, 0.16, 1.2)
		}
		mrtwAddStrut(p.grating,
			math3d.Vec3{X: float32(baseR * 0.85), Y: float32(plinthH + 0.35), Z: 0},
			math3d.Vec3{X: float32(podDist - 1.15), Y: 1.1, Z: 0},
			0.11, 6)
	}
}

// -----------------------------------------------------------------------------
// Reusable Architectural & Comms Assembly Builders
// -----------------------------------------------------------------------------

func mrtwAddSquarePlatform(grating, steel *mrtwSubmesh, y, half, railH float64) {
	// Grating deck slab.
	mrtwAddBox(grating, 0, y-0.04, 0, half*2.0, 0.08, half*2.0)
	// Perimeter steel fascia beams.
	mrtwAddBox(steel, 0, y-0.08, -half, half*2.04, 0.14, 0.08)
	mrtwAddBox(steel, 0, y-0.08, half, half*2.04, 0.14, 0.08)
	mrtwAddBox(steel, -half, y-0.08, 0, 0.08, 0.14, half*2.04)
	mrtwAddBox(steel, half, y-0.08, 0, 0.08, 0.14, half*2.04)

	// Corner and mid guardrail posts + top & mid rails.
	postCoords := [8][2]float64{
		{-half, -half}, {0, -half}, {half, -half},
		{half, 0}, {half, half}, {0, half},
		{-half, half}, {-half, 0},
	}
	for _, pc := range postCoords {
		mrtwAddCylinder(grating, pc[0], y, pc[1], 0.025, 0.025, railH, 6)
	}
	for _, ry := range []float64{y + railH*0.52, y + railH} {
		mrtwAddStrut(grating, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(-half)}, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(-half)}, 0.022, 6)
		mrtwAddStrut(grating, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(-half)}, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(half)}, 0.022, 6)
		mrtwAddStrut(grating, math3d.Vec3{X: float32(half), Y: float32(ry), Z: float32(half)}, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(half)}, 0.022, 6)
		mrtwAddStrut(grating, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(half)}, math3d.Vec3{X: float32(-half), Y: float32(ry), Z: float32(-half)}, 0.022, 6)
	}
}

func mrtwAddLadder(grating *mrtwSubmesh, cx, cz, y0, y1, width, yaw float64) {
	halfW := width * 0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	lx0, lz0 := cx-cy*halfW, cz-sy*halfW
	lx1, lz1 := cx+cy*halfW, cz+sy*halfW
	mrtwAddStrut(grating, math3d.Vec3{X: float32(lx0), Y: float32(y0), Z: float32(lz0)}, math3d.Vec3{X: float32(lx0), Y: float32(y1), Z: float32(lz0)}, 0.024, 6)
	mrtwAddStrut(grating, math3d.Vec3{X: float32(lx1), Y: float32(y0), Z: float32(lz1)}, math3d.Vec3{X: float32(lx1), Y: float32(y1), Z: float32(lz1)}, 0.024, 6)

	rungStep := 0.36
	for ry := y0 + 0.30; ry < y1-0.15; ry += rungStep {
		mrtwAddStrut(grating,
			math3d.Vec3{X: float32(lx0), Y: float32(ry), Z: float32(lz0)},
			math3d.Vec3{X: float32(lx1), Y: float32(ry), Z: float32(lz1)},
			0.014, 6)
	}
}

func mrtwAddDishDrum(radome, metal *mrtwSubmesh, pos math3d.Vec3, yaw, radius, depth float64) {
	// Horizontal mount arm back toward the tower centerline.
	dirX, dirZ := math.Cos(yaw), math.Sin(yaw)
	back := math3d.Vec3{
		X: pos.X - float32(dirX*0.55),
		Y: pos.Y,
		Z: pos.Z - float32(dirZ*0.55),
	}
	mrtwAddStrut(metal, back, pos, 0.045, 6)

	// Cylindrical steel drum shroud + slightly proud white fiberglass radome face.
	shroudA := math3d.Vec3{
		X: pos.X - float32(dirX*depth*0.35),
		Y: pos.Y,
		Z: pos.Z - float32(dirZ*depth*0.35),
	}
	shroudB := math3d.Vec3{
		X: pos.X + float32(dirX*depth*0.65),
		Y: pos.Y,
		Z: pos.Z + float32(dirZ*depth*0.65),
	}
	mrtwAddStrut(metal, shroudA, shroudB, radius, 14)

	radomeA := shroudB
	radomeB := math3d.Vec3{
		X: pos.X + float32(dirX*(depth*0.65+0.07)),
		Y: pos.Y,
		Z: pos.Z + float32(dirZ*(depth*0.65+0.07)),
	}
	mrtwAddStrut(radome, radomeA, radomeB, radius*0.95, 14)
}

func mrtwAddParabolicDish(radome, metal *mrtwSubmesh, pos math3d.Vec3, yaw, pitch, radius float64) {
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	fwd := math3d.Vec3{X: float32(cy * cp), Y: float32(sp), Z: float32(sy * cp)}

	// Mount arm from tower side to dish rear hub.
	hub := math3d.Vec3{
		X: pos.X - fwd.X*0.35,
		Y: pos.Y - fwd.Y*0.35,
		Z: pos.Z - fwd.Z*0.35,
	}
	mrtwAddStrut(metal, hub, pos, 0.05, 6)

	// Stepped parabolic dish reflector built from 3 nested frustum rings.
	ringR := [4]float64{radius * 0.22, radius * 0.52, radius * 0.80, radius}
	ringD := [4]float64{0.0, radius * 0.08, radius * 0.20, radius * 0.34}
	for i := 0; i < 3; i++ {
		pA := math3d.Vec3{
			X: pos.X + fwd.X*float32(ringD[i]),
			Y: pos.Y + fwd.Y*float32(ringD[i]),
			Z: pos.Z + fwd.Z*float32(ringD[i]),
		}
		pB := math3d.Vec3{
			X: pos.X + fwd.X*float32(ringD[i+1]),
			Y: pos.Y + fwd.Y*float32(ringD[i+1]),
			Z: pos.Z + fwd.Z*float32(ringD[i+1]),
		}
		mrtwAddTaperedStrut(radome, pA, pB, ringR[i], ringR[i+1], 14)
	}

	// Feed horn receiver at focal point + 3 tripod support struts.
	focus := math3d.Vec3{
		X: pos.X + fwd.X*float32(radius*0.72),
		Y: pos.Y + fwd.Y*float32(radius*0.72),
		Z: pos.Z + fwd.Z*float32(radius*0.72),
	}
	mrtwAddSphere(metal, float64(focus.X), float64(focus.Y), float64(focus.Z), radius*0.11, 8, 6)

	u, v := mrtwOrthonormalBasis(fwd)
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2.0 * math.Pi / 3.0)
		rim := math3d.Vec3{
			X: pos.X + fwd.X*float32(ringD[3]) + (u.X*float32(math.Cos(ang))+v.X*float32(math.Sin(ang)))*float32(radius*0.90),
			Y: pos.Y + fwd.Y*float32(ringD[3]) + (u.Y*float32(math.Cos(ang))+v.Y*float32(math.Sin(ang)))*float32(radius*0.90),
			Z: pos.Z + fwd.Z*float32(ringD[3]) + (u.Z*float32(math.Cos(ang))+v.Z*float32(math.Sin(ang)))*float32(radius*0.90),
		}
		mrtwAddStrut(metal, rim, focus, 0.016, 6)
	}
}

func mrtwAddYagi(metal *mrtwSubmesh, origin math3d.Vec3, yaw, boomLen float64, elements int) {
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	px, pz := -dz, dx
	start := math3d.Vec3{X: origin.X - float32(dx*boomLen*0.30), Y: origin.Y, Z: origin.Z - float32(dz*boomLen*0.30)}
	end := math3d.Vec3{X: origin.X + float32(dx*boomLen*0.70), Y: origin.Y, Z: origin.Z + float32(dz*boomLen*0.70)}
	mrtwAddStrut(metal, start, end, 0.024, 6)

	for i := 0; i < elements; i++ {
		t := float64(i) / float64(elements-1)
		bx := float64(start.X)*(1-t) + float64(end.X)*t
		bz := float64(start.Z)*(1-t) + float64(end.Z)*t
		halfElem := (0.48 - 0.18*t)
		mrtwAddStrut(metal,
			math3d.Vec3{X: float32(bx - px*halfElem), Y: origin.Y, Z: float32(bz - pz*halfElem)},
			math3d.Vec3{X: float32(bx + px*halfElem), Y: origin.Y, Z: float32(bz + pz*halfElem)},
			0.012, 6)
	}
}

func mrtwAddSectorPanel(radome, metal *mrtwSubmesh, pos math3d.Vec3, yaw, width, height, depth float64) {
	// White fiberglass sector panel oriented with its face along yaw.
	mrtwAddRotatedBox(radome, float64(pos.X), float64(pos.Y), float64(pos.Z), depth, height, width, -yaw)
	// Rear mounting bracket stubs.
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	for _, dy := range []float64{-height * 0.30, height * 0.30} {
		pA := math3d.Vec3{X: pos.X - float32(dx*depth*0.5), Y: pos.Y + float32(dy), Z: pos.Z - float32(dz*depth*0.5)}
		pB := math3d.Vec3{X: pos.X - float32(dx*(depth*0.5+0.20)), Y: pos.Y + float32(dy), Z: pos.Z - float32(dz*(depth*0.5+0.20))}
		mrtwAddStrut(metal, pA, pB, 0.022, 6)
	}
}

func mrtwAddShelter(shelter, concrete, trim, metal *mrtwSubmesh, cx, cz, yaw, sx, sy, sz float64) {
	slabH := 0.16
	mrtwAddRotatedBox(concrete, cx, slabH*0.5, cz, sx+0.26, slabH, sz+0.26, yaw)
	mrtwAddRotatedBox(shelter, cx, slabH+sy*0.5, cz, sx, sy, sz, yaw)
	// Roof cap overhang.
	mrtwAddRotatedBox(trim, cx, slabH+sy+0.07, cz, sx+0.18, 0.14, sz+0.18, yaw)

	// Steel door on the +Z local face and HVAC unit on the -Z local face.
	cy, sya := math.Cos(yaw), math.Sin(yaw)
	doorOffZ := sz*0.5 + 0.03
	doorX := cx - sya*doorOffZ
	doorZ := cz + cy*doorOffZ
	mrtwAddRotatedBox(metal, doorX, slabH+0.96, doorZ, 0.86, 1.92, 0.06, yaw)

	hvacOffZ := -(sz*0.5 + 0.24)
	hvacX := cx - sya*hvacOffZ
	hvacZ := cz + cy*hvacOffZ
	mrtwAddRotatedBox(trim, hvacX, slabH+1.10, hvacZ, 0.72, 0.86, 0.44, yaw)
}

// -----------------------------------------------------------------------------
// Low-Level Mesh Primitives
// -----------------------------------------------------------------------------

func mrtwLerpVec3(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func mrtwNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}

func mrtwCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrtwOrthonormalBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mrtwNormalizeVec3(mrtwCross(ref, axis))
	v := mrtwNormalizeVec3(mrtwCross(axis, u))
	return u, v
}

func mrtwAddQuad(sub *mrtwSubmesh, a, b, c, d, n math3d.Vec3) {
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, a, b, c, d)
	sub.normals = append(sub.normals, n, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func mrtwAddBox(sub *mrtwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mrtwAddRotatedBox(sub, cx, cy, cz, sx, sy, sz, 0)
}

func mrtwAddRotatedBox(sub *mrtwSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)

	rot := func(x, y, z float64) math3d.Vec3 {
		rx := x*c - z*s
		rz := x*s + z*c
		return math3d.Vec3{X: float32(cx + rx), Y: float32(cy + y), Z: float32(cz + rz)}
	}
	rotN := func(nx, ny, nz float64) math3d.Vec3 {
		rx := nx*c - nz*s
		rz := nx*s + nz*c
		return math3d.Vec3{X: float32(rx), Y: float32(ny), Z: float32(rz)}
	}

	p000 := rot(-hx, -hy, -hz)
	p100 := rot(hx, -hy, -hz)
	p110 := rot(hx, hy, -hz)
	p010 := rot(-hx, hy, -hz)
	p001 := rot(-hx, -hy, hz)
	p101 := rot(hx, -hy, hz)
	p111 := rot(hx, hy, hz)
	p011 := rot(-hx, hy, hz)

	mrtwAddQuad(sub, p001, p101, p111, p011, rotN(0, 0, 1))
	mrtwAddQuad(sub, p100, p000, p010, p110, rotN(0, 0, -1))
	mrtwAddQuad(sub, p101, p100, p110, p111, rotN(1, 0, 0))
	mrtwAddQuad(sub, p000, p001, p011, p010, rotN(-1, 0, 0))
	mrtwAddQuad(sub, p011, p111, p110, p010, rotN(0, 1, 0))
	mrtwAddQuad(sub, p000, p100, p101, p001, rotN(0, -1, 0))
}

func mrtwAddCylinder(sub *mrtwSubmesh, cx, y0, cz, rBottom, rTop, height float64, sides int) {
	a := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	b := math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(cz)}
	mrtwAddTaperedStrut(sub, a, b, rBottom, rTop, sides)
}

func mrtwAddStrut(sub *mrtwSubmesh, a, b math3d.Vec3, radius float64, sides int) {
	mrtwAddTaperedStrut(sub, a, b, radius, radius, sides)
}

func mrtwAddTaperedStrut(sub *mrtwSubmesh, a, b math3d.Vec3, rA, rB float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	diff := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	length := math.Sqrt(float64(diff.X*diff.X + diff.Y*diff.Y + diff.Z*diff.Z))
	if length < 1e-6 {
		return
	}
	axis := math3d.Vec3{X: diff.X / float32(length), Y: diff.Y / float32(length), Z: diff.Z / float32(length)}
	u, v := mrtwOrthonormalBasis(axis)

	ringA := make([]math3d.Vec3, sides)
	ringB := make([]math3d.Vec3, sides)
	dirs := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(sides))
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		d := math3d.Vec3{
			X: u.X*ca + v.X*sa,
			Y: u.Y*ca + v.Y*sa,
			Z: u.Z*ca + v.Z*sa,
		}
		dirs[i] = d
		ringA[i] = math3d.Vec3{X: a.X + d.X*float32(rA), Y: a.Y + d.Y*float32(rA), Z: a.Z + d.Z*float32(rA)}
		ringB[i] = math3d.Vec3{X: b.X + d.X*float32(rB), Y: b.Y + d.Y*float32(rB), Z: b.Z + d.Z*float32(rB)}
	}

	// Side faces.
	slope := float32((rA - rB) / length)
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		n0 := mrtwNormalizeVec3(math3d.Vec3{
			X: dirs[i].X + axis.X*slope,
			Y: dirs[i].Y + axis.Y*slope,
			Z: dirs[i].Z + axis.Z*slope,
		})
		n1 := mrtwNormalizeVec3(math3d.Vec3{
			X: dirs[ni].X + axis.X*slope,
			Y: dirs[ni].Y + axis.Y*slope,
			Z: dirs[ni].Z + axis.Z*slope,
		})
		base := uint32(len(sub.positions))
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		sub.positions = append(sub.positions, ringA[i], ringA[ni], ringB[ni], ringB[i])
		sub.normals = append(sub.normals, n0, n1, n1, n0)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1},
			math3d.Vec2{X: u0, Y: 1},
		)
		sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
	}

	// Bottom cap at a.
	if rA > 1e-6 {
		negAxis := math3d.Vec3{X: -axis.X, Y: -axis.Y, Z: -axis.Z}
		cIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, a)
		sub.normals = append(sub.normals, negAxis)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < sides; i++ {
			sub.positions = append(sub.positions, ringA[i])
			sub.normals = append(sub.normals, negAxis)
			ang := float64(i) * (2.0 * math.Pi / float64(sides))
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < sides; i++ {
			ni := (i + 1) % sides
			sub.indices = append(sub.indices, cIdx, cIdx+1+uint32(ni), cIdx+1+uint32(i))
		}
	}

	// Top cap at b.
	if rB > 1e-6 {
		cIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, b)
		sub.normals = append(sub.normals, axis)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < sides; i++ {
			sub.positions = append(sub.positions, ringB[i])
			sub.normals = append(sub.normals, axis)
			ang := float64(i) * (2.0 * math.Pi / float64(sides))
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < sides; i++ {
			ni := (i + 1) % sides
			sub.indices = append(sub.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(ni))
		}
	}
}

func mrtwAddDiskRing(sub *mrtwSubmesh, cx, cy, cz, innerR, outerR, thickness float64, sides int) {
	if sides < 6 || outerR <= innerR {
		return
	}
	y0 := cy - thickness*0.5
	y1 := cy + thickness*0.5

	for i := 0; i < sides; i++ {
		a0 := float64(i) * (2.0 * math.Pi / float64(sides))
		a1 := float64(i+1) * (2.0 * math.Pi / float64(sides))
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0B := math3d.Vec3{X: float32(cx + innerR*c0), Y: float32(y0), Z: float32(cz + innerR*s0)}
		in1B := math3d.Vec3{X: float32(cx + innerR*c1), Y: float32(y0), Z: float32(cz + innerR*s1)}
		in0T := math3d.Vec3{X: float32(cx + innerR*c0), Y: float32(y1), Z: float32(cz + innerR*s0)}
		in1T := math3d.Vec3{X: float32(cx + innerR*c1), Y: float32(y1), Z: float32(cz + innerR*s1)}

		out0B := math3d.Vec3{X: float32(cx + outerR*c0), Y: float32(y0), Z: float32(cz + outerR*s0)}
		out1B := math3d.Vec3{X: float32(cx + outerR*c1), Y: float32(y0), Z: float32(cz + outerR*s1)}
		out0T := math3d.Vec3{X: float32(cx + outerR*c0), Y: float32(y1), Z: float32(cz + outerR*s0)}
		out1T := math3d.Vec3{X: float32(cx + outerR*c1), Y: float32(y1), Z: float32(cz + outerR*s1)}

		nOut := mrtwNormalizeVec3(math3d.Vec3{X: float32(c0 + c1), Y: 0, Z: float32(s0 + s1)})
		nIn := math3d.Vec3{X: -nOut.X, Y: 0, Z: -nOut.Z}

		mrtwAddQuad(sub, out0B, out1B, out1T, out0T, nOut)
		mrtwAddQuad(sub, in1B, in0B, in0T, in1T, nIn)
		mrtwAddQuad(sub, in0T, out0T, out1T, in1T, math3d.Vec3{X: 0, Y: 1, Z: 0})
		mrtwAddQuad(sub, out0B, in0B, in1B, out1B, math3d.Vec3{X: 0, Y: -1, Z: 0})
	}
}

func mrtwAddSphere(sub *mrtwSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(sub.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(cy + r*ny),
				Z: float32(cz + r*nz),
			})
			sub.normals = append(sub.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.indices = append(sub.indices, a, b, c, b, d, c)
		}
	}
}
