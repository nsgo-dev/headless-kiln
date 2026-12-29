package meshsa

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
	mswmDefaultPreset = "frontier"
	mswmDefaultFinish = "frontier"
	mswmDefaultScale  = 1.0
	mswmDefaultLogs   = 3
	mswmDefaultPlanks = true
	mswmDefaultRoof   = false
	mswmDefaultSeed   = int64(1)

	mswmMinLogs = 1
	mswmMaxLogs = 6
)

var MeshsawmillCommand = &clikit.Command{
	Name:    "meshsawmill",
	Summary: "Generate procedural sawmill, bandsaw, table saw, log deck, and vintage headrig GLB props (frontier, bandsaw, tablesaw, shed, logdeck, vintage)",
	Define:  mswmDefine,
}

type mswmOptions struct {
	preset string
	finish string
	scale  float64
	logs   int
	planks bool
	roof   bool
	seed   int64
}

type mswmResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Logs      int        `json:"logs"`
	Planks    bool       `json:"planks"`
	Roof      bool       `json:"roof"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials int        `json:"materials"`
	Submeshes int        `json:"submeshes"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mswmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		logs    int
		planks  bool
		roof    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mswmDefaultPreset, "sawmill `style`: frontier, bandsaw, tablesaw, shed, logdeck, or vintage; bandsaw is a horizontal log mill, and kiln gen mesh bandsaw makes workshop band saws")
	fs.Float64Var(&scale, "scale", mswmDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&logs, "logs", mswmDefaultLogs, "number of bark-covered timber `logs` (1..6)")
	fs.BoolVar(&planks, "planks", mswmDefaultPlanks, "include neatly stacked sawn lumber planks")
	fs.BoolVar(&roof, "roof", mswmDefaultRoof, "include open-sided timber shed canopy roof")
	fs.StringVar(&finish, "finish", mswmDefaultFinish, "material `finish`: frontier, industrial, weathered, or modern")
	fs.Int64Var(&seed, "seed", mswmDefaultSeed, "deterministic PRNG `seed` for log and lumber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sawmill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sawmill needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "frontier", "bandsaw", "tablesaw", "shed", "logdeck", "vintage":
		default:
			return clikit.Usagef("-style must be frontier, bandsaw, tablesaw, shed, logdeck, or vintage, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "frontier", "industrial", "weathered", "modern":
		default:
			return clikit.Usagef("-finish must be frontier, industrial, weathered, or modern, got %q", finish)
		}

		if !mswmIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if logs < mswmMinLogs || logs > mswmMaxLogs {
			return clikit.Usagef("-logs must be in [%d, %d], got %d", mswmMinLogs, mswmMaxLogs, logs)
		}

		opts := mswmOptions{
			preset: preset,
			finish: finish,
			scale:  scale,
			logs:   logs,
			planks: planks,
			roof:   roof,
			seed:   seed,
		}

		built, stats, err := mswmBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh sawmill: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh sawmill: mkdir: %w", err)
		}
		if err := mswmWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh sawmill: write glb: %w", err)
		}

		doc := mswmResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshsawmill"},
			Output:    outPath,
			Preset:    opts.preset,
			Finish:    opts.finish,
			Scale:     opts.scale,
			Logs:      opts.logs,
			Planks:    opts.planks,
			Roof:      opts.roof || opts.preset == "shed",
			Seed:      opts.seed,
			Vertices:  stats.vertices,
			Triangles: stats.triangles,
			Materials: stats.materials,
			Submeshes: stats.submeshes,
			Bytes:     len(glbBytes),
			BoundsMin: stats.boundsMin,
			BoundsMax: stats.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, logs=%d, planks=%t, roof=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Scale, doc.Logs, doc.Planks, doc.Roof, doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Materials & Finishes
// ---------------------------------------------------------------------------

type mswmMatSpec struct {
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
}

type mswmPalette struct {
	timber mswmMatSpec
	bark   mswmMatSpec
	wood   mswmMatSpec
	frame  mswmMatSpec
	blade  mswmMatSpec
	rails  mswmMatSpec
}

func mswmFinishPalette(finish, preset string) mswmPalette {
	var pal mswmPalette
	switch finish {
	case "industrial":
		pal = mswmPalette{
			timber: mswmMatSpec{color: mswmHexLinear(0x6b533b), roughness: 0.80, metallic: 0.0},
			bark:   mswmMatSpec{color: mswmHexLinear(0x473528), roughness: 0.90, metallic: 0.0},
			wood:   mswmMatSpec{color: mswmHexLinear(0xd8b98a), roughness: 0.68, metallic: 0.0},
			frame:  mswmMatSpec{color: mswmHexLinear(0xc43b24), roughness: 0.42, metallic: 0.58},
			blade:  mswmMatSpec{color: mswmHexLinear(0xd4dae0), roughness: 0.20, metallic: 0.94},
			rails:  mswmMatSpec{color: mswmHexLinear(0x8c96a0), roughness: 0.32, metallic: 0.86},
		}
	case "weathered":
		pal = mswmPalette{
			timber: mswmMatSpec{color: mswmHexLinear(0x5d5349), roughness: 0.90, metallic: 0.0},
			bark:   mswmMatSpec{color: mswmHexLinear(0x3a3027), roughness: 0.94, metallic: 0.0},
			wood:   mswmMatSpec{color: mswmHexLinear(0xc2a87c), roughness: 0.78, metallic: 0.0},
			frame:  mswmMatSpec{color: mswmHexLinear(0x4a3932), roughness: 0.66, metallic: 0.62},
			blade:  mswmMatSpec{color: mswmHexLinear(0xa8b0b8), roughness: 0.30, metallic: 0.88},
			rails:  mswmMatSpec{color: mswmHexLinear(0x6d7072), roughness: 0.48, metallic: 0.78},
		}
	case "modern":
		pal = mswmPalette{
			timber: mswmMatSpec{color: mswmHexLinear(0x8c6844), roughness: 0.74, metallic: 0.0},
			bark:   mswmMatSpec{color: mswmHexLinear(0x523b2a), roughness: 0.88, metallic: 0.0},
			wood:   mswmMatSpec{color: mswmHexLinear(0xe6cb9c), roughness: 0.62, metallic: 0.0},
			frame:  mswmMatSpec{color: mswmHexLinear(0x28567a), roughness: 0.36, metallic: 0.64},
			blade:  mswmMatSpec{color: mswmHexLinear(0xdce2e8), roughness: 0.16, metallic: 0.96},
			rails:  mswmMatSpec{color: mswmHexLinear(0xa6b0ba), roughness: 0.26, metallic: 0.90},
		}
	default: // frontier
		pal = mswmPalette{
			timber: mswmMatSpec{color: mswmHexLinear(0x735234), roughness: 0.84, metallic: 0.0},
			bark:   mswmMatSpec{color: mswmHexLinear(0x4b3423), roughness: 0.92, metallic: 0.0},
			wood:   mswmMatSpec{color: mswmHexLinear(0xdec090), roughness: 0.72, metallic: 0.0},
			frame:  mswmMatSpec{color: mswmHexLinear(0x363a3e), roughness: 0.50, metallic: 0.74},
			blade:  mswmMatSpec{color: mswmHexLinear(0xcfd6dc), roughness: 0.22, metallic: 0.93},
			rails:  mswmMatSpec{color: mswmHexLinear(0x889199), roughness: 0.34, metallic: 0.86},
		}
	}

	// Highlight bright orange-red sawhead gantry for bandsaw when using default frontier finish.
	if preset == "bandsaw" && finish == "frontier" {
		pal.frame = mswmMatSpec{color: mswmHexLinear(0xd94e1f), roughness: 0.40, metallic: 0.52}
	}
	return pal
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type mswmStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type mswmMats struct {
	timber *mswmSubmesh
	bark   *mswmSubmesh
	wood   *mswmSubmesh
	frame  *mswmSubmesh
	blade  *mswmSubmesh
	rails  *mswmSubmesh
}

func mswmBuild(opts mswmOptions) (*scenemodel.Built, mswmStats, error) {
	mats := &mswmMats{
		timber: &mswmSubmesh{},
		bark:   &mswmSubmesh{},
		wood:   &mswmSubmesh{},
		frame:  &mswmSubmesh{},
		blade:  &mswmSubmesh{},
		rails:  &mswmSubmesh{},
	}
	rng := mswmNewRNG(opts.seed)

	switch opts.preset {
	case "frontier":
		mswmBuildFrontier(opts, rng, mats)
	case "bandsaw":
		mswmBuildBandsaw(opts, rng, mats)
	case "tablesaw":
		mswmBuildTablesaw(opts, rng, mats)
	case "shed":
		mswmBuildShed(opts, rng, mats)
	case "logdeck":
		mswmBuildLogdeck(opts, rng, mats)
	case "vintage":
		mswmBuildVintage(opts, rng, mats)
	default:
		return nil, mswmStats{}, fmt.Errorf("gen mesh sawmill: unsupported style %q", opts.preset)
	}

	// Ground cleanly at y=0 and apply uniform scale.
	allSubs := []*mswmSubmesh{mats.timber, mats.bark, mats.wood, mats.frame, mats.blade, mats.rails}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.scale)
	shiftY := float32(minY)
	for _, s := range allSubs {
		for i := range s.positions {
			s.positions[i].X *= sc
			s.positions[i].Y = (s.positions[i].Y - shiftY) * sc
			s.positions[i].Z *= sc
		}
	}

	pal := mswmFinishPalette(opts.finish, opts.preset)
	defs := []struct {
		name string
		sub  *mswmSubmesh
		spec mswmMatSpec
	}{
		{"sawmill_timber", mats.timber, pal.timber},
		{"sawmill_bark", mats.bark, pal.bark},
		{"sawmill_wood", mats.wood, pal.wood},
		{"sawmill_frame", mats.frame, pal.frame},
		{"sawmill_blade", mats.blade, pal.blade},
		{"sawmill_rails", mats.rails, pal.rails},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      d.name,
				BaseColor: math3d.Vec4{X: float32(d.spec.color[0]), Y: float32(d.spec.color[1]), Z: float32(d.spec.color[2]), W: 1.0},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sawmill_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mswmStats{}, fmt.Errorf("gen mesh sawmill: scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sawmill_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sawmill_" + opts.preset,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var stats mswmStats
	stats.materials = len(parts)
	stats.submeshes = len(parts)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		stats.vertices += len(p.Mesh.Positions)
		stats.triangles += len(p.Mesh.Indices) / 3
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
	if stats.vertices == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	stats.boundsMin = mswmCleanVec3(bMin)
	stats.boundsMax = mswmCleanVec3(bMax)
	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mswmBuildFrontier builds an open-air timber-framed frontier circular-blade sawmill carriage.
func mswmBuildFrontier(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	mswmAddFrontierCore(opts, rng, m, 0)
	if opts.roof {
		mswmAddCanopyRoof(0, -0.1, 6.8, 4.4, 2.75, 3.85, m.timber, m.rails)
	}
}

// mswmAddFrontierCore builds the shared frontier carriage, rails, circular sawblade, rollers, logs, and planks.
func mswmAddFrontierCore(opts mswmOptions, rng *mswmRNG, m *mswmMats, zOffset float64) {
	// Foundation sleepers along X (-3.2 .. +3.2).
	const trackLen = 6.2
	const sleeperCount = 11
	for i := 0; i < sleeperCount; i++ {
		t := float64(i) / float64(sleeperCount-1)
		x := -trackLen/2 + t*trackLen
		m.timber.addBox(x, 0.06, zOffset, 0.16, 0.12, 1.35)
	}
	// Longitudinal timber stringers under rails.
	for _, rz := range []float64{-0.46, 0.46} {
		m.timber.addBox(0, 0.19, zOffset+rz, trackLen, 0.14, 0.14)
		// Galvanized steel rail track.
		m.rails.addBox(0, 0.285, zOffset+rz, trackLen+0.06, 0.05, 0.06)
		m.rails.addBox(0, 0.32, zOffset+rz, trackLen+0.06, 0.025, 0.032)
	}

	// Rolling log carriage centered slightly to -X side of sawblade.
	carX := -0.75 + rng.rangeF(-0.12, 0.12)
	const carLen = 2.6
	for _, rz := range []float64{-0.46, 0.46} {
		m.timber.addBox(carX, 0.48, zOffset+rz, carLen, 0.14, 0.14)
		// Flanged carriage wheels.
		for _, wx := range []float64{-0.95, 0.0, 0.95} {
			m.rails.addCylinderAxis(
				mswmVec3{carX + wx, 0.39, zOffset + rz - 0.05},
				mswmVec3{carX + wx, 0.39, zOffset + rz + 0.05},
				0.09, 0.09, 14, true,
			)
		}
	}
	// Carriage cross-bunks and cast-iron headblocks + log dogs.
	for _, bx := range []float64{-1.0, 0.0, 1.0} {
		m.timber.addBox(carX+bx, 0.56, zOffset, 0.16, 0.12, 1.12)
		m.frame.addBox(carX+bx, 0.72, zOffset-0.44, 0.14, 0.28, 0.14)
		// Log dog clamp arm.
		m.rails.addBox(carX+bx, 0.88, zOffset-0.28, 0.05, 0.05, 0.34)
		m.rails.addBox(carX+bx, 0.81, zOffset-0.13, 0.05, 0.14, 0.05)
	}

	// Primary clamped pine log on carriage.
	logR := 0.22 + rng.rangeF(-0.015, 0.015)
	mswmAddLog(
		mswmVec3{carX - 1.35, 0.62 + logR, zOffset + 0.04},
		mswmVec3{carX + 1.35, 0.62 + logR, zOffset + 0.04},
		logR, 14, m.bark, m.wood, rng,
	)

	// Heavy timber husk frame on +Z side of track housing the circular sawblade.
	huskX := 0.45
	huskZ := zOffset + 1.08
	for _, dx := range []float64{-0.55, 0.55} {
		for _, dz := range []float64{-0.38, 0.38} {
			m.timber.addBox(huskX+dx, 0.52, huskZ+dz, 0.14, 1.04, 0.14)
		}
	}
	m.timber.addBox(huskX, 0.98, huskZ, 1.28, 0.14, 0.92)
	m.timber.addBox(huskX, 0.34, huskZ, 1.24, 0.12, 0.86)
	// Cast-iron arbor bearings and drive pulley.
	m.frame.addBox(huskX, 1.08, huskZ-0.30, 0.24, 0.18, 0.16)
	m.frame.addBox(huskX, 1.08, huskZ+0.30, 0.24, 0.18, 0.16)
	// Horizontal arbor shaft extending toward the log carriage.
	m.rails.addCylinderAxis(
		mswmVec3{huskX, 1.08, zOffset + 0.32},
		mswmVec3{huskX, 1.08, huskZ + 0.52},
		0.045, 0.045, 14, true,
	)
	// Drive pulley on outer end of arbor.
	m.frame.addCylinderAxis(
		mswmVec3{huskX, 1.08, huskZ + 0.38},
		mswmVec3{huskX, 1.08, huskZ + 0.50},
		0.26, 0.26, 18, true,
	)

	// Massive toothed circular steel sawblade cutting beside the log.
	mswmAddCircularSawBlade(mswmVec3{huskX, 1.08, zOffset + 0.34}, 0.56, 0.018, 28, 'z', m.blade, m.frame)

	// Protective curved timber/iron splitter guard behind blade.
	m.frame.addBox(huskX+0.64, 1.08, zOffset+0.34, 0.06, 0.72, 0.04)

	// Outfeed roller deck on +X side.
	for _, rx := range []float64{1.25, 2.85} {
		for _, rz := range []float64{-0.35, 0.35} {
			m.timber.addBox(rx, 0.32, zOffset+rz, 0.10, 0.64, 0.10)
		}
	}
	for _, rz := range []float64{-0.35, 0.35} {
		m.timber.addBox(2.05, 0.62, zOffset+rz, 1.72, 0.10, 0.08)
	}
	for i := 0; i < 6; i++ {
		rx := 1.32 + float64(i)*0.29
		m.rails.addCylinderAxis(
			mswmVec3{rx, 0.68, zOffset - 0.32},
			mswmVec3{rx, 0.68, zOffset + 0.32},
			0.042, 0.042, 12, true,
		)
	}

	// Extra staged pine logs on infeed skids (-Z side) based on opts.logs (1..6).
	extraLogs := opts.logs - 1
	if extraLogs > 0 {
		// Infeed skid beams.
		for _, sx := range []float64{-2.1, -0.6} {
			m.timber.addBox(sx, 0.10, zOffset-1.25, 0.14, 0.20, 1.35)
		}
		for i := 0; i < extraLogs; i++ {
			layer := i / 3
			slot := i % 3
			r := 0.17 + rng.rangeF(-0.015, 0.015)
			lz := zOffset - 0.92 - float64(slot)*0.36 + float64(layer)*0.18
			ly := 0.20 + r + float64(layer)*(r*1.72)
			lx := -1.35 + rng.rangeF(-0.14, 0.14)
			mswmAddLog(
				mswmVec3{lx - 1.15, ly, lz},
				mswmVec3{lx + 1.15, ly, lz},
				r, 12, m.bark, m.wood, rng,
			)
		}
	}

	// Stacked freshly-cut sawn planks on outfeed side.
	if opts.planks {
		mswmAddLumberStack(1.85, 0.0, zOffset-1.25, 2.1, 0.85, 4, 4, m.wood, m.timber, rng)
	}
}

// mswmBuildBandsaw builds a modern portable horizontal steel bandsaw timber mill.
func mswmBuildBandsaw(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	const bedLen = 5.4
	const bedW = 1.08

	// Steel ladder-frame rail bed with leveling feet.
	for i := 0; i < 6; i++ {
		x := -bedLen/2 + float64(i)*(bedLen/5.0)
		for _, z := range []float64{-bedW / 2, bedW / 2} {
			m.frame.addBox(x, 0.14, z, 0.08, 0.28, 0.08)
			m.rails.addBox(x, 0.015, z, 0.16, 0.03, 0.16)
		}
		// Steel cross-bunks.
		m.frame.addBox(x, 0.30, 0, 0.09, 0.08, bedW)
		m.rails.addBox(x, 0.345, 0, 0.06, 0.02, bedW-0.12)
	}
	// Twin steel side beams and precision galvanized guide rails.
	for _, z := range []float64{-bedW / 2, bedW / 2} {
		m.frame.addBox(0, 0.28, z, bedLen, 0.12, 0.08)
		m.rails.addCylinderAxis(
			mswmVec3{-bedLen / 2, 0.365, z},
			mswmVec3{bedLen / 2, 0.365, z},
			0.026, 0.026, 12, true,
		)
	}

	// Log clamp posts along -Z rail.
	for _, cx := range []float64{-1.4, 0.0, 1.4} {
		m.rails.addBox(cx, 0.56, -bedW/2+0.12, 0.06, 0.44, 0.06)
		m.frame.addBox(cx, 0.62, -bedW/2+0.24, 0.08, 0.08, 0.22)
	}

	// Primary clamped log on the bandsaw bed.
	logR := 0.24 + rng.rangeF(-0.015, 0.015)
	mswmAddLog(
		mswmVec3{-2.1, 0.36 + logR, 0.04},
		mswmVec3{2.1, 0.36 + logR, 0.04},
		logR, 14, m.bark, m.wood, rng,
	)

	// Travelling bright painted sawhead gantry.
	gx := 0.35 + rng.rangeF(-0.25, 0.25)
	// Four vertical gantry posts straddling the rail bed.
	for _, dx := range []float64{-0.26, 0.26} {
		for _, z := range []float64{-bedW/2 - 0.04, bedW/2 + 0.04} {
			m.frame.addBox(gx+dx, 1.05, z, 0.08, 1.38, 0.08)
		}
		// Top crossbeam.
		m.frame.addBox(gx+dx, 1.72, 0, 0.08, 0.09, bedW+0.22)
	}
	// Roller carriage trucks on the rails.
	for _, z := range []float64{-bedW / 2, bedW / 2} {
		m.rails.addBox(gx, 0.42, z, 0.68, 0.10, 0.14)
	}
	// Vertical lead screws for height adjustment.
	for _, z := range []float64{-bedW/2 + 0.04, bedW/2 - 0.04} {
		m.rails.addCylinderY(gx, 0.46, 1.70, z, 0.022, 0.022, 10, true, true)
	}

	// Horizontal sawhead carriage (twin bandwheel housings + motor + coolant tank).
	headY := 0.72
	m.frame.addBox(gx, headY+0.12, 0, 0.32, 0.24, bedW+0.42)
	// Rounded bandwheel housing covers on left (-Z) and right (+Z).
	for _, z := range []float64{-bedW/2 - 0.14, bedW/2 + 0.14} {
		m.frame.addCylinderAxis(
			mswmVec3{gx - 0.18, headY + 0.10, z},
			mswmVec3{gx + 0.18, headY + 0.10, z},
			0.24, 0.24, 16, true,
		)
	}
	// Engine/motor block mounted on top of sawhead.
	m.frame.addBox(gx-0.06, headY+0.42, 0.24, 0.36, 0.32, 0.34)
	m.rails.addCylinderY(gx-0.06, headY+0.58, headY+0.78, 0.24, 0.032, 0.032, 10, true, true)
	// Coolant tank on opposite side.
	m.rails.addCylinderY(gx+0.08, headY+0.24, headY+0.56, -0.34, 0.09, 0.09, 12, true, true)
	// Operator push bar handle on +X side.
	m.rails.addCylinderAxis(
		mswmVec3{gx + 0.48, 1.05, -0.42},
		mswmVec3{gx + 0.48, 1.05, 0.42},
		0.022, 0.022, 10, true,
	)
	for _, z := range []float64{-0.42, 0.42} {
		m.rails.addCylinderAxis(
			mswmVec3{gx + 0.26, 1.05, z},
			mswmVec3{gx + 0.48, 1.05, z},
			0.02, 0.02, 8, true,
		)
	}

	// Stretched horizontal steel band blade spanning across the cut kerf.
	m.blade.addBox(gx+0.02, headY-0.01, 0, 0.036, 0.008, bedW+0.26)
	// Serrated blade teeth along +X leading edge.
	for i := 0; i < 24; i++ {
		tz := -(bedW+0.12)/2 + float64(i)*((bedW+0.12)/23.0)
		m.blade.addBox(gx+0.044, headY-0.01, tz, 0.018, 0.008, 0.016)
	}

	// Extra staged logs on timber skids (-Z side).
	extraLogs := opts.logs - 1
	if extraLogs > 0 {
		for _, sx := range []float64{-1.4, 1.4} {
			m.timber.addBox(sx, 0.08, -1.35, 0.14, 0.16, 1.25)
		}
		for i := 0; i < extraLogs; i++ {
			layer := i / 3
			slot := i % 3
			r := 0.16 + rng.rangeF(-0.015, 0.015)
			lz := -1.02 - float64(slot)*0.34 + float64(layer)*0.17
			ly := 0.16 + r + float64(layer)*(r*1.72)
			mswmAddLog(
				mswmVec3{-1.95, ly, lz},
				mswmVec3{1.95, ly, lz},
				r, 12, m.bark, m.wood, rng,
			)
		}
	}

	if opts.planks {
		mswmAddLumberStack(0.0, 0.0, 1.35, 2.4, 0.78, 4, 4, m.wood, m.timber, rng)
	}
	if opts.roof {
		mswmAddCanopyRoof(0, 0, 6.2, 4.2, 2.55, 3.55, m.timber, m.rails)
	}
}

// mswmBuildTablesaw builds a carpentry cabinet table saw with slotted deck, rip fence, riving knife, circular blade, and miter gauge.
func mswmBuildTablesaw(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	// Heavy enclosed steel cabinet base.
	m.frame.addBox(0, 0.42, 0, 0.72, 0.84, 0.68)
	// Base plinth skirt.
	m.frame.addBox(0, 0.04, 0, 0.78, 0.08, 0.74)
	// Dust-collection port on -X side.
	m.rails.addCylinderAxis(
		mswmVec3{-0.36, 0.22, 0.0},
		mswmVec3{-0.52, 0.22, 0.0},
		0.065, 0.065, 14, true,
	)
	// Elevation & bevel handwheels on front (+Z) and side (+X).
	m.rails.addCylinderAxis(mswmVec3{0.0, 0.46, 0.34}, mswmVec3{0.0, 0.46, 0.44}, 0.09, 0.09, 16, true)
	m.rails.addCylinderAxis(mswmVec3{0.36, 0.46, 0.0}, mswmVec3{0.46, 0.46, 0.0}, 0.085, 0.085, 16, true)
	// Power switch box on front-left.
	m.frame.addBox(-0.28, 0.68, 0.38, 0.14, 0.18, 0.10)

	// Cast-iron slotted table deck (main table + extension wings).
	const deckY = 0.87
	m.frame.addBox(0, deckY, 0, 1.42, 0.06, 0.86)
	// Dual miter T-slots inlaid on top surface.
	for _, sx := range []float64{-0.22, 0.22} {
		m.rails.addBox(sx, deckY+0.032, 0, 0.024, 0.008, 0.86)
	}
	// Throat insert plate around blade.
	m.rails.addBox(0, deckY+0.031, 0, 0.11, 0.006, 0.36)

	// Front and rear guide rails for rip fence.
	m.rails.addBox(0.10, deckY-0.01, 0.465, 1.64, 0.055, 0.05)
	m.rails.addBox(0.10, deckY-0.01, -0.455, 1.64, 0.04, 0.04)

	// Rip fence clamped at +X=0.34.
	fenceX := 0.34 + rng.rangeF(-0.04, 0.04)
	m.rails.addBox(fenceX, deckY+0.075, 0.0, 0.08, 0.09, 0.90)
	m.frame.addBox(fenceX, deckY+0.05, 0.48, 0.16, 0.11, 0.09)

	// Miter gauge seated in left T-slot.
	m.rails.addBox(-0.22, deckY+0.042, 0.12, 0.022, 0.016, 0.46)
	m.frame.addBox(-0.22, deckY+0.075, 0.26, 0.26, 0.06, 0.035)
	m.rails.addCylinderY(-0.22, deckY+0.05, deckY+0.13, 0.32, 0.022, 0.022, 10, true, true)

	// Gleaming toothed circular steel sawblade emerging through table throat.
	mswmAddCircularSawBlade(mswmVec3{0, deckY - 0.02, 0.02}, 0.16, 0.006, 24, 'x', m.blade, m.frame)

	// Curved riving knife behind the blade.
	m.rails.addRotatedBox(mswmVec3{0, deckY + 0.09, -0.15}, mswmVec3{0.008, 0.13, 0.045}, 0, -0.22, 0)

	// Workpiece sawn board currently resting on the deck against the rip fence.
	m.wood.addBox(fenceX-0.14, deckY+0.045, 0.04, 0.20, 0.03, 0.84)

	// Adjacent timber rack holding rough logs (-logs count 1..6) for woodshop stock.
	rackX := -1.35
	for _, dz := range []float64{-0.36, 0.36} {
		m.timber.addBox(rackX, 0.36, dz, 0.09, 0.72, 0.09)
		m.timber.addBox(rackX+0.48, 0.36, dz, 0.09, 0.72, 0.09)
	}
	m.timber.addBox(rackX+0.24, 0.22, 0, 0.56, 0.07, 0.82)
	m.timber.addBox(rackX+0.24, 0.66, 0, 0.56, 0.07, 0.82)

	for i := 0; i < opts.logs; i++ {
		tier := i / 3
		slot := i % 3
		r := 0.075 + rng.rangeF(-0.008, 0.008)
		lx := rackX + 0.06 + float64(slot)*0.18
		ly := 0.26 + r + float64(tier)*0.44
		mswmAddLog(
			mswmVec3{lx, ly, -0.58},
			mswmVec3{lx, ly, 0.58},
			r, 10, m.bark, m.wood, rng,
		)
	}

	if opts.planks {
		mswmAddLumberStack(1.38, 0.0, 0.0, 1.15, 0.62, 5, 3, m.wood, m.timber, rng)
	}
	if opts.roof {
		mswmAddCanopyRoof(0, 0, 4.4, 3.0, 2.35, 3.15, m.timber, m.rails)
	}
}

// mswmBuildShed builds a full open-sided timber sawmill pavilion over log carriage, lumber piles, and sawdust chute.
func mswmBuildShed(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	// Core frontier circular-blade sawmill carriage inside the shed.
	mswmAddFrontierCore(opts, rng, m, 0.0)

	// Open-sided timber sawmill pavilion roof.
	mswmAddCanopyRoof(0.0, -0.1, 7.2, 4.8, 2.85, 4.05, m.timber, m.rails)

	// Angled sawdust chute exiting from the saw husk toward +Z side.
	m.timber.addRotatedBox(mswmVec3{0.45, 0.54, 2.05}, mswmVec3{0.34, 0.16, 1.45}, 0, 0.36, 0)
	// Support trestle under chute.
	m.timber.addBox(0.45, 0.24, 2.35, 0.38, 0.48, 0.10)

	// Conical sawdust mound beneath chute discharge.
	m.wood.addCylinderY(0.45, 0.0, 0.44, 2.75, 0.62, 0.06, 16, true, true)
}

// mswmBuildLogdeck builds an elevated timber log-staging rack with stacked bark-covered felled logs and steel chains.
func mswmBuildLogdeck(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	const deckW = 3.2
	const deckD = 2.4

	// Heavy timber support bents (3 frames across X).
	for _, x := range []float64{-1.35, 0.0, 1.35} {
		// Vertical stanchion posts.
		m.timber.addBox(x, 0.56, -1.05, 0.18, 1.12, 0.18)
		m.timber.addBox(x, 0.42, 1.05, 0.18, 0.84, 0.18)
		// Slightly sloped skid beam feeding logs toward +Z.
		m.timber.addRotatedBox(mswmVec3{x, 0.96, 0.0}, mswmVec3{0.18, 0.18, deckD + 0.25}, 0, 0.12, 0)
		// Diagonal knee brace.
		m.timber.addRotatedBox(mswmVec3{x, 0.45, 0.0}, mswmVec3{0.12, 0.12, 1.85}, 0, -0.35, 0)
		// Steel drag-chain channel on top of skid.
		m.rails.addRotatedBox(mswmVec3{x, 1.07, 0.0}, mswmVec3{0.06, 0.04, deckD + 0.15}, 0, 0.12, 0)
		// Heavy iron end-stop stanchion at +Z discharge edge.
		m.frame.addBox(x, 1.02, 1.16, 0.10, 0.56, 0.10)
	}
	// Longitudinal tie beams.
	m.timber.addBox(0, 0.22, -1.05, deckW, 0.14, 0.14)
	m.timber.addBox(0, 0.22, 1.05, deckW, 0.14, 0.14)

	// Tiered stack of bark-covered felled logs (opts.logs: 1..6).
	baseRow := 3
	if opts.logs < baseRow {
		baseRow = opts.logs
	}
	for i := 0; i < opts.logs; i++ {
		var row, col int
		if i < 3 {
			row = 0
			col = i
		} else if i < 5 {
			row = 1
			col = i - 3
		} else {
			row = 2
			col = 0
		}
		r := 0.22 + rng.rangeF(-0.015, 0.015)
		z := -0.62 + float64(col)*0.56 + float64(row)*0.28
		// Follow slight skid slope along Z.
		skidY := 1.06 - z*0.12
		y := skidY + r + float64(row)*(r*1.68)
		xJitter := rng.rangeF(-0.12, 0.12)
		mswmAddLog(
			mswmVec3{-1.85 + xJitter, y, z},
			mswmVec3{1.85 + xJitter, y, z},
			r, 14, m.bark, m.wood, rng,
		)
	}

	// Galvanized steel binder chains arched over the log stack with tension winches.
	for _, cx := range []float64{-0.85, 0.85} {
		// Winch drum attached to +Z beam.
		m.frame.addCylinderAxis(
			mswmVec3{cx - 0.10, 0.42, 1.24},
			mswmVec3{cx + 0.10, 0.42, 1.24},
			0.09, 0.09, 12, true,
		)
		// Chain links arcing from -Z anchor over the logs to +Z winch.
		const chainSteps = 14
		var prev mswmVec3
		for s := 0; s <= chainSteps; s++ {
			t := float64(s) / float64(chainSteps)
			z := -1.08 + t*2.32
			arch := math.Sin(t * math.Pi)
			y := 0.48 + arch*1.48
			cur := mswmVec3{cx, y, z}
			if s > 0 {
				m.rails.addCylinderAxis(prev, cur, 0.022, 0.022, 8, false)
			}
			prev = cur
		}
	}

	// Compact trim-saw cutoff station at +X end of the log deck.
	m.frame.addBox(2.25, 0.56, 0.25, 0.48, 1.12, 0.52)
	mswmAddCircularSawBlade(mswmVec3{2.05, 1.18, 0.25}, 0.34, 0.014, 22, 'x', m.blade, m.frame)

	if opts.planks {
		mswmAddLumberStack(0.0, 0.0, -2.05, 2.4, 0.85, 4, 4, m.wood, m.timber, rng)
	}
	if opts.roof {
		mswmAddCanopyRoof(0.2, -0.2, 5.6, 4.6, 2.75, 3.80, m.timber, m.rails)
	}
}

// mswmBuildVintage builds a belt-driven cast-iron headrig sawmill with twin large flywheels and vertical band blade.
func mswmBuildVintage(opts mswmOptions, rng *mswmRNG, m *mswmMats) {
	// Heavy timber floor sleepers beneath the cast-iron machine.
	for _, sx := range []float64{-1.0, 0.0, 1.0} {
		m.timber.addBox(sx, 0.07, 0, 0.22, 0.14, 2.2)
	}

	// Cast-iron pedestal base & arched C-frame column.
	m.frame.addBox(-0.45, 0.26, 0, 1.15, 0.24, 1.25)
	// Main vertical C-column spine at -X.
	m.frame.addBox(-0.88, 1.52, 0, 0.34, 2.38, 0.46)
	// Lower & upper horizontal cantilever arms supporting the flywheel axles.
	m.frame.addBox(-0.38, 0.68, 0, 1.10, 0.24, 0.34)
	m.frame.addBox(-0.38, 2.54, 0, 1.10, 0.22, 0.32)
	// Tension screw handwheel above upper arm.
	m.rails.addCylinderY(-0.22, 2.65, 2.98, 0, 0.032, 0.032, 10, true, true)
	m.rails.addCylinderY(-0.22, 2.94, 3.00, 0, 0.16, 0.16, 16, true, true)

	// Twin large spoked cast-iron flywheels (lower drive wheel & upper tension wheel).
	wheelX := -0.12
	wheelR := 0.56
	mswmAddBandWheel(mswmVec3{wheelX, 0.72, 0.24}, wheelR, 0.12, 6, 'z', m.frame, m.rails)
	mswmAddBandWheel(mswmVec3{wheelX, 2.48, 0.24}, wheelR, 0.12, 6, 'z', m.frame, m.rails)

	// Continuous vertical steel band blade tensioned around both flywheels.
	// Cutting run (+X side) and return run (-X side).
	m.blade.addBox(wheelX+wheelR, 1.60, 0.24, 0.012, 1.76, 0.075)
	m.blade.addBox(wheelX-wheelR, 1.60, 0.24, 0.012, 1.76, 0.075)
	// Serrated front teeth along cutting edge (+Z face of cutting run).
	for i := 0; i < 28; i++ {
		ty := 0.78 + float64(i)*0.06
		m.blade.addBox(wheelX+wheelR, ty, 0.29, 0.012, 0.022, 0.025)
	}
	// Upper and lower blade guide blocks.
	m.rails.addBox(wheelX+wheelR, 1.92, 0.24, 0.10, 0.10, 0.14)
	m.rails.addBox(wheelX+wheelR, 1.14, 0.24, 0.10, 0.10, 0.14)

	// Belt-drive countershaft pulley on -Z side of lower flywheel axle.
	m.rails.addCylinderAxis(
		mswmVec3{wheelX, 0.72, -0.56},
		mswmVec3{wheelX, 0.72, 0.34},
		0.055, 0.055, 14, true,
	)
	m.frame.addCylinderAxis(
		mswmVec3{wheelX, 0.72, -0.52},
		mswmVec3{wheelX, 0.72, -0.34},
		0.28, 0.28, 18, true,
	)
	// Overhead drive belt rising from pulley to countershaft bracket.
	m.frame.addRotatedBox(mswmVec3{wheelX - 0.18, 1.65, -0.43}, mswmVec3{0.02, 1.85, 0.14}, 0, 0, 0.12)
	m.frame.addRotatedBox(mswmVec3{wheelX + 0.18, 1.65, -0.43}, mswmVec3{0.02, 1.85, 0.14}, 0, 0, -0.06)

	// Slotted cast-iron worktable & carriage rails on +X side of cutting blade.
	m.frame.addBox(0.72, 1.18, 0.24, 0.96, 0.08, 1.35)
	m.frame.addBox(0.72, 0.66, 0.24, 0.36, 0.98, 0.54)
	for _, rz := range []float64{-0.22, 0.70} {
		m.rails.addBox(0.72, 1.23, rz, 0.98, 0.025, 0.04)
	}

	// Primary clamped log feeding into the vertical band blade.
	logR := 0.20 + rng.rangeF(-0.015, 0.015)
	mswmAddLog(
		mswmVec3{0.68, 1.24 + logR, -0.82},
		mswmVec3{0.68, 1.24 + logR, 1.26},
		logR, 14, m.bark, m.wood, rng,
	)

	// Extra logs staged on timber skids beside the headrig (+X side).
	extraLogs := opts.logs - 1
	if extraLogs > 0 {
		for _, sz := range []float64{-0.75, 0.75} {
			m.timber.addBox(1.85, 0.08, sz, 1.15, 0.16, 0.14)
		}
		for i := 0; i < extraLogs; i++ {
			layer := i / 3
			slot := i % 3
			r := 0.16 + rng.rangeF(-0.015, 0.015)
			lx := 1.52 + float64(slot)*0.34 - float64(layer)*0.17
			ly := 0.16 + r + float64(layer)*(r*1.72)
			mswmAddLog(
				mswmVec3{lx, ly, -1.05},
				mswmVec3{lx, ly, 1.05},
				r, 12, m.bark, m.wood, rng,
			)
		}
	}

	if opts.planks {
		mswmAddLumberStack(-1.85, 0.0, 0.15, 1.85, 0.82, 4, 4, m.wood, m.timber, rng)
	}
	if opts.roof {
		mswmAddCanopyRoof(0.0, 0.0, 5.8, 3.8, 3.25, 4.25, m.timber, m.rails)
	}
}

// ---------------------------------------------------------------------------
// Shared Architectural & Prop Assembly Helpers
// ---------------------------------------------------------------------------

// mswmAddLog builds a bark-covered cylindrical log with subtle radial variation and pale sawn end caps.
func mswmAddLog(p0, p1 mswmVec3, radius float64, segs int, barkSub, endSub *mswmSubmesh, rng *mswmRNG) {
	if segs < 8 {
		segs = 8
	}
	axis := mswmSub3(p1, p0)
	length := mswmLen3(axis)
	if length < 1e-6 {
		return
	}
	dir := mswmScale3(axis, 1.0/length)
	up := mswmVec3{0, 1, 0}
	if math.Abs(mswmDot3(dir, up)) > 0.92 {
		up = mswmVec3{1, 0, 0}
	}
	uAxis := mswmNorm3(mswmCross3(up, dir))
	vAxis := mswmCross3(dir, uAxis)

	const rings = 4
	radOffsets := make([]float64, segs)
	for j := 0; j < segs; j++ {
		radOffsets[j] = 1.0 + rng.rangeF(-0.055, 0.055)
	}

	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		center := mswmAdd3(p0, mswmScale3(axis, t))
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			jj := j % segs
			ang := 2.0 * math.Pi * float64(jj) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			taper := 1.0 - 0.04*t
			r := radius * taper * radOffsets[jj]
			n := mswmAdd3(mswmScale3(uAxis, ca), mswmScale3(vAxis, sa))
			pos := mswmAdd3(center, mswmScale3(n, r))
			row[j] = barkSub.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, float64(j)/float64(segs), t*2.0)
		}
		grid[i] = row
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			barkSub.addTri(a, c, b)
			barkSub.addTri(a, d, c)
		}
	}

	// Fresh pale sawn end-grain caps.
	capEnd := func(center mswmVec3, normal mswmVec3, taper float64, flip bool) {
		ci := endSub.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			r := radius * taper * radOffsets[j]
			radial := mswmAdd3(mswmScale3(uAxis, ca), mswmScale3(vAxis, sa))
			pos := mswmAdd3(center, mswmScale3(radial, r))
			ringIdx[j] = endSub.addVertex(pos.x, pos.y, pos.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			if flip {
				endSub.addTri(ci, ringIdx[jn], ringIdx[j])
			} else {
				endSub.addTri(ci, ringIdx[j], ringIdx[jn])
			}
		}
	}
	capEnd(p0, mswmScale3(dir, -1), 1.0, true)
	capEnd(p1, dir, 0.96, false)
}

// mswmAddCircularSawBlade creates a toothed circular steel sawblade disc with arbor flange.
func mswmAddCircularSawBlade(center mswmVec3, radius, thickness float64, teeth int, axis byte, bladeSub, flangeSub *mswmSubmesh) {
	if teeth < 12 {
		teeth = 12
	}
	halfT := thickness * 0.5
	var axVec, uVec, vVec mswmVec3
	switch axis {
	case 'x':
		axVec = mswmVec3{1, 0, 0}
		uVec = mswmVec3{0, 1, 0}
		vVec = mswmVec3{0, 0, 1}
	default: // 'z'
		axVec = mswmVec3{0, 0, 1}
		uVec = mswmVec3{1, 0, 0}
		vVec = mswmVec3{0, 1, 0}
	}

	p0 := mswmSub3(center, mswmScale3(axVec, halfT))
	p1 := mswmAdd3(center, mswmScale3(axVec, halfT))
	bladeSub.addCylinderAxis(p0, p1, radius*0.92, radius*0.92, teeth, true)

	// Center arbor collar flange.
	fp0 := mswmSub3(center, mswmScale3(axVec, halfT*2.6))
	fp1 := mswmAdd3(center, mswmScale3(axVec, halfT*2.6))
	flangeSub.addCylinderAxis(fp0, fp1, radius*0.24, radius*0.24, 14, true)

	// Distinct radial saw teeth around circumference.
	toothH := radius * 0.11
	toothW := (2.0 * math.Pi * radius * 0.92 / float64(teeth)) * 0.42
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mswmAdd3(mswmScale3(uVec, ca), mswmScale3(vVec, sa))
		tang := mswmAdd3(mswmScale3(uVec, -sa), mswmScale3(vVec, ca))
		base := mswmAdd3(center, mswmScale3(radial, radius*0.90))
		tip := mswmAdd3(center, mswmAdd3(mswmScale3(radial, radius*0.90+toothH), mswmScale3(tang, toothW*0.35)))
		bladeSub.addOrientedPrism(base, tip, tang, axVec, toothW, thickness)
	}
}

// mswmAddBandWheel builds a spoked cast-iron flywheel with rim, hub, and spokes.
func mswmAddBandWheel(center mswmVec3, radius, width float64, spokes int, axis byte, frameSub, rimSub *mswmSubmesh) {
	halfW := width * 0.5
	var axVec, uVec, vVec mswmVec3
	switch axis {
	case 'x':
		axVec = mswmVec3{1, 0, 0}
		uVec = mswmVec3{0, 1, 0}
		vVec = mswmVec3{0, 0, 1}
	default: // 'z'
		axVec = mswmVec3{0, 0, 1}
		uVec = mswmVec3{1, 0, 0}
		vVec = mswmVec3{0, 1, 0}
	}

	// Outer rim ring composed of 24 segments.
	const segs = 24
	rimThick := radius * 0.14
	innerR := radius - rimThick
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		cm, sm := math.Cos(am), math.Sin(am)
		radial := mswmAdd3(mswmScale3(uVec, cm), mswmScale3(vVec, sm))
		tang := mswmAdd3(mswmScale3(uVec, -sm), mswmScale3(vVec, cm))
		segLen := 2.0 * radius * math.Sin(math.Pi/float64(segs)) * 1.04
		p0 := mswmAdd3(center, mswmScale3(radial, innerR))
		p1 := mswmAdd3(center, mswmScale3(radial, radius))
		rimSub.addOrientedPrism(p0, p1, tang, axVec, segLen, width)
	}

	// Central cast-iron hub.
	frameSub.addCylinderAxis(
		mswmSub3(center, mswmScale3(axVec, halfW*1.35)),
		mswmAdd3(center, mswmScale3(axVec, halfW*1.35)),
		radius*0.22, radius*0.22, 14, true,
	)

	// Radial spokes.
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mswmAdd3(mswmScale3(uVec, ca), mswmScale3(vVec, sa))
		p0 := mswmAdd3(center, mswmScale3(radial, radius*0.18))
		p1 := mswmAdd3(center, mswmScale3(radial, innerR+0.02))
		frameSub.addCylinderAxis(p0, p1, radius*0.05, radius*0.04, 8, false)
	}
}

// mswmAddLumberStack builds a neatly stacked pile of sawn lumber planks on timber dunnage bearers.
func mswmAddLumberStack(cx, y0, cz, length, width float64, layers, planksPerLayer int, woodSub, timberSub *mswmSubmesh, rng *mswmRNG) {
	// Ground dunnage sleepers.
	for _, dx := range []float64{-length * 0.36, 0, length * 0.36} {
		timberSub.addBox(cx+dx, y0+0.05, cz, 0.10, 0.10, width+0.06)
	}
	plankH := 0.045
	stickerH := 0.022
	plankW := (width - 0.03*float64(planksPerLayer-1)) / float64(planksPerLayer)
	curY := y0 + 0.10
	for l := 0; l < layers; l++ {
		for p := 0; p < planksPerLayer; p++ {
			pz := cz - width/2 + plankW/2 + float64(p)*(plankW+0.03)
			lenJitter := rng.rangeF(-0.08, 0.08)
			xJitter := rng.rangeF(-0.04, 0.04)
			woodSub.addBox(cx+xJitter, curY+plankH/2, pz, length+lenJitter, plankH, plankW)
		}
		curY += plankH
		if l < layers-1 {
			for _, dx := range []float64{-length * 0.34, length * 0.34} {
				timberSub.addBox(cx+dx, curY+stickerH/2, cz, 0.05, stickerH, width)
			}
			curY += stickerH
		}
	}
}

// mswmAddCanopyRoof builds an open-sided timber sawmill pavilion roof with knee braces, trusses, and ridge cap.
func mswmAddCanopyRoof(cx, cz, spanX, spanZ, eaveH, ridgeH float64, timberSub, railSub *mswmSubmesh) {
	halfX := spanX * 0.5
	halfZ := spanZ * 0.5
	postXs := []float64{cx - halfX + 0.25, cx, cx + halfX - 0.25}
	postZs := []float64{cz - halfZ + 0.25, cz + halfZ - 0.25}

	// Vertical timber pavilion posts + diagonal knee braces.
	for _, px := range postXs {
		for _, pz := range postZs {
			timberSub.addBox(px, eaveH/2, pz, 0.18, eaveH, 0.18)
			// Base stone/timber plinth pad.
			railSub.addBox(px, 0.06, pz, 0.26, 0.12, 0.26)
			// Knee braces along Z.
			dirZ := 1.0
			if pz > cz {
				dirZ = -1.0
			}
			timberSub.addRotatedBox(mswmVec3{px, eaveH - 0.36, pz + dirZ*0.32}, mswmVec3{0.11, 0.11, 0.72}, 0, dirZ*0.78, 0)
		}
		// Tie beam spanning Z at eave height.
		timberSub.addBox(px, eaveH-0.08, cz, 0.14, 0.16, spanZ-0.32)
		// King post rising to ridge.
		kingH := ridgeH - eaveH
		timberSub.addBox(px, eaveH+kingH/2, cz, 0.14, kingH, 0.14)
	}

	// Longitudinal top plates along X.
	for _, pz := range postZs {
		timberSub.addBox(cx, eaveH-0.06, pz, spanX+0.2, 0.16, 0.18)
	}
	// Ridge beam.
	timberSub.addBox(cx, ridgeH-0.08, cz, spanX+0.3, 0.18, 0.16)

	// Pitched roof slopes on -Z and +Z sides.
	rise := ridgeH - eaveH
	run := halfZ + 0.35
	slopeLen := math.Hypot(rise, run)
	pitch := math.Atan2(rise, run)

	// Left (-Z) and right (+Z) roof panels.
	midY := eaveH + rise*0.5 + 0.04
	midZ := run * 0.5
	timberSub.addRotatedBox(mswmVec3{cx, midY, cz - midZ}, mswmVec3{spanX + 0.45, 0.09, slopeLen}, 0, -pitch, 0)
	timberSub.addRotatedBox(mswmVec3{cx, midY, cz + midZ}, mswmVec3{spanX + 0.45, 0.09, slopeLen}, 0, pitch, 0)

	// Galvanized steel ridge flashing cap.
	railSub.addBox(cx, ridgeH+0.09, cz, spanX+0.48, 0.06, 0.24)
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

type mswmVec3 struct{ x, y, z float64 }

func mswmAdd3(a, b mswmVec3) mswmVec3 { return mswmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mswmSub3(a, b mswmVec3) mswmVec3 { return mswmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mswmScale3(a mswmVec3, s float64) mswmVec3 {
	return mswmVec3{a.x * s, a.y * s, a.z * s}
}
func mswmDot3(a, b mswmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mswmCross3(a, b mswmVec3) mswmVec3 {
	return mswmVec3{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x}
}
func mswmLen3(a mswmVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mswmNorm3(a mswmVec3) mswmVec3 {
	l := mswmLen3(a)
	if l < 1e-12 {
		return mswmVec3{0, 1, 0}
	}
	return mswmScale3(a, 1.0/l)
}

type mswmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mswmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mswmNorm3(mswmVec3{nx, ny, nz})
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mswmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mswmSubmesh) addQuad(p0, p1, p2, p3, n mswmVec3) {
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mswmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(mswmVec3{cx, cy, cz}, mswmVec3{sx, sy, sz}, 0, 0, 0)
}

func (m *mswmSubmesh) addRotatedBox(center, size mswmVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(v mswmVec3) mswmVec3 {
		// Roll (Z), then Pitch (X), then Yaw (Y).
		x1 := v.x*cr - v.y*sr
		y1 := v.x*sr + v.y*cr
		z1 := v.z

		x2 := x1
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp

		x3 := x2*cy + z2*sy
		y3 := y2
		z3 := -x2*sy + z2*cy
		return mswmVec3{x3, y3, z3}
	}

	xf := func(lx, ly, lz float64) mswmVec3 {
		return mswmAdd3(center, rot(mswmVec3{lx, ly, lz}))
	}

	// +X, -X, +Y, -Y, +Z, -Z faces.
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), rot(mswmVec3{1, 0, 0}))
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), rot(mswmVec3{-1, 0, 0}))
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), rot(mswmVec3{0, 1, 0}))
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), rot(mswmVec3{0, -1, 0}))
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), rot(mswmVec3{0, 0, 1}))
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), rot(mswmVec3{0, 0, -1}))
}

func (m *mswmSubmesh) addOrientedPrism(p0, p1, uAxis, vAxis mswmVec3, uWidth, vWidth float64) {
	u := mswmScale3(mswmNorm3(uAxis), uWidth*0.5)
	v := mswmScale3(mswmNorm3(vAxis), vWidth*0.5)
	dir := mswmNorm3(mswmSub3(p1, p0))
	uN := mswmNorm3(uAxis)
	vN := mswmNorm3(vAxis)

	b0 := mswmSub3(mswmSub3(p0, u), v)
	b1 := mswmSub3(mswmAdd3(p0, u), v)
	b2 := mswmAdd3(mswmAdd3(p0, u), v)
	b3 := mswmAdd3(mswmSub3(p0, u), v)

	t0 := mswmSub3(mswmSub3(p1, u), v)
	t1 := mswmSub3(mswmAdd3(p1, u), v)
	t2 := mswmAdd3(mswmAdd3(p1, u), v)
	t3 := mswmAdd3(mswmSub3(p1, u), v)

	m.addQuad(b0, b1, t1, t0, mswmScale3(vN, -1))
	m.addQuad(b1, b2, t2, t1, uN)
	m.addQuad(b2, b3, t3, t2, vN)
	m.addQuad(b3, b0, t0, t3, mswmScale3(uN, -1))
	m.addQuad(t0, t1, t2, t3, dir)
	m.addQuad(b3, b2, b1, b0, mswmScale3(dir, -1))
}

func (m *mswmSubmesh) addCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	m.addCylinderAxis(mswmVec3{cx, y0, cz}, mswmVec3{cx, y1, cz}, rBot, rTop, segs, capBot || capTop)
}

func (m *mswmSubmesh) addCylinderAxis(p0, p1 mswmVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mswmSub3(p1, p0)
	length := mswmLen3(axis)
	if length < 1e-6 {
		return
	}
	dir := mswmScale3(axis, 1.0/length)
	up := mswmVec3{0, 1, 0}
	if math.Abs(mswmDot3(dir, up)) > 0.92 {
		up = mswmVec3{1, 0, 0}
	}
	uAxis := mswmNorm3(mswmCross3(up, dir))
	vAxis := mswmCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mswmAdd3(mswmScale3(uAxis, ca), mswmScale3(vAxis, sa))
		n := mswmNorm3(mswmAdd3(rad, mswmScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := mswmAdd3(p0, mswmScale3(rad, r0))
		q1 := mswmAdd3(p1, mswmScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring1[j+1], ring1[j])
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
	}

	if capEnds {
		addCap := func(center, normal mswmVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := mswmAdd3(mswmScale3(uAxis, ca), mswmScale3(vAxis, sa))
				q := mswmAdd3(center, mswmScale3(rad, r))
				pts[j] = m.addVertex(q.x, q.y, q.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				if flip {
					m.addTri(ci, pts[jn], pts[j])
				} else {
					m.addTri(ci, pts[j], pts[jn])
				}
			}
		}
		addCap(p0, mswmScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

type mswmRNG struct{ state uint64 }

func mswmNewRNG(seed int64) *mswmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mswmRNG{state: s}
}

func (r *mswmRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mswmRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mswmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mswmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mswmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mswmHexLinear(hex uint32) [3]float64 {
	r := mswmSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := mswmSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := mswmSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func mswmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mswmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsawmill-*.tmp")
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
