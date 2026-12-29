package meshbe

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
	mbltDefaultPreset = "gothic"
	mbltDefaultScale  = 1.0
	mbltDefaultBells  = 1
	mbltDefaultSpire  = true
	mbltDefaultSeed   = int64(1)

	mbltMinBells = 1
	mbltMaxBells = 4
)

var MeshbelltowerCommand = &clikit.Command{
	Name:    "meshbelltower",
	Summary: "Generate procedural church belfry, mission bell-wall, temple shoro, campanile, Orthodox, and ruined bell tower GLBs",
	Define:  mbltDefine,
}

type mbltOptions struct {
	Preset string
	Scale  float64
	Bells  int
	Spire  bool
	Finish string
	Seed   int64
}

type mbltReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Bells     int        `json:"bells"`
	Spire     bool       `json:"spire"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbltResult struct {
	clikit.Result
	mbltReport
}

func mbltPresets() []string {
	return []string{"gothic", "mission", "japanese", "campanile", "orthodox", "ruined"}
}

func mbltFinishes() []string {
	return []string{"limestone", "brick", "stucco", "cedar", "mossy"}
}

func mbltDefaultFinishForPreset(preset string) string {
	switch preset {
	case "mission", "orthodox":
		return "stucco"
	case "japanese":
		return "cedar"
	case "campanile":
		return "brick"
	case "ruined":
		return "mossy"
	default:
		return "limestone"
	}
}

func mbltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bells   int
		spire   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbltDefaultPreset,
		fmt.Sprintf("bell tower `style`: %s", strings.Join(mbltPresets(), ", ")))
	fs.Float64Var(&scale, "scale", mbltDefaultScale, "uniform model `scale` multiplier (> 0)")
	fs.IntVar(&bells, "bells", mbltDefaultBells, "number of cast-bronze `bells` (1..4)")
	fs.BoolVar(&spire, "spire", mbltDefaultSpire, "include tall spire, cupola, or cross finial")
	fs.StringVar(&finish, "finish", "",
		fmt.Sprintf("tower structure `finish`: %s (empty uses style default)", strings.Join(mbltFinishes(), ", ")))
	fs.Int64Var(&seed, "seed", mbltDefaultSeed, "deterministic PRNG `seed` for masonry and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh belltower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh belltower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "gothic", "mission", "japanese", "campanile", "orthodox", "ruined":
		default:
			return clikit.Usagef("-style must be gothic, mission, japanese, campanile, orthodox, or ruined, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if bells < mbltMinBells || bells > mbltMaxBells {
			return clikit.Usagef("-bells must be in [%d, %d], got %d", mbltMinBells, mbltMaxBells, bells)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "limestone", "brick", "stucco", "cedar", "mossy":
			default:
				return clikit.Usagef("-finish must be limestone, brick, stucco, cedar, or mossy, got %q", finish)
			}
		}

		opts := mbltOptions{
			Preset: preset,
			Scale:  scale,
			Bells:  bells,
			Spire:  spire,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mbltWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbltResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbelltower"},
			mbltReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.3g, bells=%d, spire=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Bells, rep.Spire, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mbltRNG struct {
	state uint64
}

func mbltNewRNG(seed int64) *mbltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbltRNG{state: s}
}

func (r *mbltRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbltRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mbltRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Material palette and submesh accumulator ---

type mbltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbltMaterialSlot struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	sub       *mbltSubmesh
}

type mbltMats struct {
	structure *mbltSubmesh
	bronze    *mbltSubmesh
	roof      *mbltSubmesh
	trim      *mbltSubmesh
	iron      *mbltSubmesh
	slots     []mbltMaterialSlot
}

func mbltFinishPalette(finish string) ([3]float64, float32) {
	switch finish {
	case "brick":
		return [3]float64{0.62, 0.29, 0.21}, 0.86
	case "stucco":
		return [3]float64{0.89, 0.84, 0.75}, 0.88
	case "cedar":
		return [3]float64{0.34, 0.22, 0.14}, 0.78
	case "mossy":
		return [3]float64{0.44, 0.47, 0.39}, 0.90
	default: // limestone
		return [3]float64{0.76, 0.72, 0.65}, 0.85
	}
}

func mbltNewMats(preset, finish string) *mbltMats {
	structCol, structRough := mbltFinishPalette(finish)

	bronzeCol := [3]float64{0.56, 0.43, 0.24}
	bronzeRough := float32(0.34)
	bronzeMetal := float32(0.84)
	if preset == "japanese" || preset == "ruined" {
		// Aged verdigris bronze patina for temple bonsho and ruined bell.
		bronzeCol = [3]float64{0.36, 0.48, 0.40}
		bronzeRough = 0.44
		bronzeMetal = 0.76
	}

	roofCol := [3]float64{0.23, 0.26, 0.31} // slate
	roofRough := float32(0.72)
	roofMetal := float32(0.08)
	switch preset {
	case "mission", "campanile":
		roofCol = [3]float64{0.69, 0.33, 0.21} // terracotta tile
		roofRough = 0.78
		roofMetal = 0.04
	case "japanese":
		roofCol = [3]float64{0.19, 0.21, 0.25} // dark glazed ceramic tile
		roofRough = 0.62
		roofMetal = 0.12
	case "orthodox":
		roofCol = [3]float64{0.86, 0.67, 0.20} // gilded gold onion dome
		roofRough = 0.24
		roofMetal = 0.92
	}

	trimCol := [3]float64{0.62, 0.58, 0.52} // carved stone lintels & oak yoke
	trimRough := float32(0.80)
	if preset == "japanese" {
		trimCol = [3]float64{0.54, 0.52, 0.48} // dressed ishigaki granite base
		trimRough = 0.84
	} else if preset == "mission" {
		trimCol = [3]float64{0.44, 0.30, 0.19} // dark weathered timber beams
		trimRough = 0.76
	} else if preset == "orthodox" {
		trimCol = [3]float64{0.76, 0.72, 0.66} // carved limestone trim
		trimRough = 0.78
	}

	ironCol := [3]float64{0.17, 0.18, 0.20} // wrought iron & dark rope hardware
	ironRough := float32(0.46)
	ironMetal := float32(0.80)

	m := &mbltMats{
		structure: &mbltSubmesh{},
		bronze:    &mbltSubmesh{},
		roof:      &mbltSubmesh{},
		trim:      &mbltSubmesh{},
		iron:      &mbltSubmesh{},
	}
	m.slots = []mbltMaterialSlot{
		{name: "tower_structure", color: structCol, roughness: structRough, metallic: 0.02, sub: m.structure},
		{name: "bell_bronze", color: bronzeCol, roughness: bronzeRough, metallic: bronzeMetal, sub: m.bronze},
		{name: "roof_cupola", color: roofCol, roughness: roofRough, metallic: roofMetal, sub: m.roof},
		{name: "stone_trim_yoke", color: trimCol, roughness: trimRough, metallic: 0.04, sub: m.trim},
		{name: "wrought_iron", color: ironCol, roughness: ironRough, metallic: ironMetal, sub: m.iron},
	}
	return m
}

// --- Core build and export pipeline ---

func mbltBuild(opts mbltOptions) (*scenemodel.Built, mbltReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbltDefaultPreset
	}
	switch preset {
	case "gothic", "mission", "japanese", "campanile", "orthodox", "ruined":
	default:
		return nil, mbltReport{}, fmt.Errorf("gen mesh belltower: unsupported style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mbltDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mbltReport{}, fmt.Errorf("gen mesh belltower: invalid scale %v", scale)
	}

	bells := opts.Bells
	if bells < mbltMinBells || bells > mbltMaxBells {
		return nil, mbltReport{}, fmt.Errorf("gen mesh belltower: bells must be in [%d, %d], got %d", mbltMinBells, mbltMaxBells, bells)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mbltDefaultFinishForPreset(preset)
	} else {
		switch finish {
		case "limestone", "brick", "stucco", "cedar", "mossy":
		default:
			return nil, mbltReport{}, fmt.Errorf("gen mesh belltower: unsupported finish %q", finish)
		}
	}

	rng := mbltNewRNG(opts.Seed)
	mats := mbltNewMats(preset, finish)

	switch preset {
	case "gothic":
		mbltBuildGothic(mats, rng, bells, opts.Spire)
	case "mission":
		mbltBuildMission(mats, rng, bells, opts.Spire)
	case "japanese":
		mbltBuildJapanese(mats, rng, bells, opts.Spire)
	case "campanile":
		mbltBuildCampanile(mats, rng, bells, opts.Spire)
	case "orthodox":
		mbltBuildOrthodox(mats, rng, bells, opts.Spire)
	case "ruined":
		mbltBuildRuined(mats, rng, bells, opts.Spire)
	}

	// Scale uniformly and ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sl := range mats.slots {
		for i, v := range sl.sub.positions {
			sx := float32(float64(v.X) * scale)
			sy := float32(float64(v.Y) * scale)
			sz := float32(float64(v.Z) * scale)
			sl.sub.positions[i] = math3d.Vec3{X: sx, Y: sy, Z: sz}
			if float64(sy) < minY {
				minY = float64(sy)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range mats.slots {
			for i, v := range sl.sub.positions {
				sl.sub.positions[i].Y = v.Y + shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(mats.slots))
	for _, sl := range mats.slots {
		if len(sl.sub.indices) == 0 || len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
	}
	if len(parts) == 0 {
		return nil, mbltReport{}, errors.New("gen mesh belltower: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("belltower")
	if err := root.AddChild(node); err != nil {
		return nil, mbltReport{}, fmt.Errorf("gen mesh belltower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"belltower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "belltower",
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

	rep := mbltReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Bells:     bells,
		Spire:     opts.Spire,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mbltCleanVec3(bMin),
		BoundsMax: mbltCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbltWriteGLB(outPath string, opts mbltOptions) (mbltReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbltReport{}, errors.New("gen mesh belltower: output path is required")
	}

	built, rep, err := mbltBuild(opts)
	if err != nil {
		return mbltReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbltReport{}, fmt.Errorf("gen mesh belltower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbltReport{}, fmt.Errorf("gen mesh belltower: mkdir: %w", err)
	}
	if err := mbltWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbltReport{}, fmt.Errorf("gen mesh belltower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mbltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbelltower-*.tmp")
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

func mbltCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*10000) / 10000
		}
	}
	return v
}

// --- Preset builders ---

// mbltBuildGothic builds a tall stepped stone cathedral belfry with corner buttresses,
// pointed arched belfry openings on all four faces, timber-yoked giant cast-bronze church bell(s),
// steep octagonal slate spire with corner pinnacles, and wrought-iron cross finial.
func mbltBuildGothic(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Stepped plinth base.
	mbltAddTaperedBox(m.trim, 0, 0.0, 0, 5.4, 5.4, 0.55, 5.0, 5.0)
	mbltAddBox(m.structure, 0, 0.55+3.8/2, 0, 4.4, 3.8, 4.4)
	// Stringcourse molding.
	mbltAddBox(m.trim, 0, 4.35+0.15, 0, 4.75, 0.30, 4.75)

	// Mid shaft tier.
	mbltAddBox(m.structure, 0, 4.65+3.2/2, 0, 4.0, 3.2, 4.0)
	// Narrow lancet slit accents on mid tier.
	for side := 0; side < 4; side++ {
		ang := float64(side) * math.Pi * 0.5
		px := math.Sin(ang) * 2.02
		pz := math.Cos(ang) * 2.02
		mbltAddRotBox(m.trim, px, 6.25, pz, 0.55, 1.75, 0.14, 0, ang, 0)
		mbltAddRotBox(m.iron, math.Sin(ang)*2.06, 6.25, math.Cos(ang)*2.06, 0.34, 1.45, 0.08, 0, ang, 0)
	}
	// Upper belfry cornice ledge.
	mbltAddBox(m.trim, 0, 7.85+0.16, 0, 4.45, 0.32, 4.45)

	// Stepped corner buttresses on all four corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			jitter := rng.rangeFloat(-0.02, 0.02)
			// Lower buttress pier.
			mbltAddTaperedBox(m.trim, sx*(2.35+jitter), 0.0, sz*(2.35+jitter), 1.05, 1.05, 4.4, 0.85, 0.85)
			// Mid buttress pier.
			mbltAddTaperedBox(m.trim, sx*(2.15+jitter), 4.4, sz*(2.15+jitter), 0.78, 0.78, 7.9, 0.62, 0.62)
			// Upper belfry corner pilaster.
			mbltAddBox(m.trim, sx*1.95, 7.9+3.8/2, sz*1.95, 0.58, 3.8, 0.58)
		}
	}

	// Open belfry chamber (y = 8.17 .. 11.77) with pointed arched walls on all 4 faces.
	belfryY0 := 8.17
	belfryH := 3.60
	wallSpan := 3.80
	wallThick := 0.44
	for side := 0; side < 4; side++ {
		ang := float64(side) * math.Pi * 0.5
		dist := wallSpan*0.5 - wallThick*0.5
		cx := math.Sin(ang) * dist
		cz := math.Cos(ang) * dist
		mbltAddArchWall(m.structure, cx, belfryY0, cz, wallSpan, belfryH, wallThick, 2.05, 2.85, true, ang)
		// Stone arch sill.
		mbltAddRotBox(m.trim, math.Sin(ang)*(dist+0.08), belfryY0+0.10, math.Cos(ang)*(dist+0.08), 2.35, 0.20, 0.56, 0, ang, 0)
	}
	// Belfry floor slab and ceiling slab.
	mbltAddBox(m.trim, 0, belfryY0+0.08, 0, 3.5, 0.16, 3.5)

	// Heavy oak bell-frame timbers and hanging bronze bell(s) visible inside the belfry.
	beamY := belfryY0 + belfryH - 0.52
	mbltAddBox(m.trim, 0, beamY, -0.55, 3.3, 0.24, 0.24)
	mbltAddBox(m.trim, 0, beamY, 0.55, 3.3, 0.24, 0.24)
	mbltHangBellsInChamber(m, rng, bells, 0, beamY-0.12, 0, 2.3, 0.68, 1.05, false)

	// Top cornice and crenellated parapet.
	topY := belfryY0 + belfryH
	mbltAddBox(m.trim, 0, topY+0.18, 0, 4.35, 0.36, 4.35)
	parapetY := topY + 0.36
	for side := 0; side < 4; side++ {
		ang := float64(side) * math.Pi * 0.5
		for k := -1; k <= 1; k++ {
			off := float64(k) * 1.15
			px := math.Sin(ang)*1.95 + math.Cos(ang)*off
			pz := math.Cos(ang)*1.95 - math.Sin(ang)*off
			mbltAddRotBox(m.structure, px, parapetY+0.32, pz, 0.62, 0.64, 0.32, 0, ang, 0)
		}
	}

	// Corner Gothic pinnacles.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbltAddBox(m.trim, sx*1.92, parapetY+0.45, sz*1.92, 0.52, 0.90, 0.52)
			mbltAddOctagonalSpire(m.trim, sx*1.92, parapetY+0.90, sz*1.92, 0.30, 1.35, 4)
		}
	}

	if spire {
		// Steep octagonal slate cathedral spire + wrought-iron cross finial.
		mbltAddOctagonalSpire(m.roof, 0, parapetY, 0, 1.82, 7.6, 8)
		mbltAddCrossFinial(m.iron, 0, parapetY+7.5, 0, 1.85, false)
	} else {
		// Low pyramidal slate cap when -spire=false.
		mbltAddTaperedBox(m.roof, 0, parapetY, 0, 3.6, 3.6, parapetY+1.2, 0.35, 0.35)
	}
}

// mbltBuildMission builds a sun-baked Spanish colonial stucco/adobe stepped espadaña
// bell-gable wall with 3 arched cutouts housing bronze bells and terracotta tile trim.
func mbltBuildMission(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Stone foundation plinth.
	mbltAddBox(m.trim, 0, 0.22, 0, 7.6, 0.44, 1.75)

	// Lower solid stucco wall base with arched entrance niche.
	mbltAddArchWall(m.structure, 0, 0.44, 0, 7.2, 2.75, 1.15, 1.65, 2.15, false, 0)
	// Flanking adobe pilasters.
	for _, sx := range []float64{-3.35, -1.75, 1.75, 3.35} {
		mbltAddBox(m.structure, sx, 0.44+2.85/2, 0, 0.48, 2.85, 1.35)
	}
	// Mid terracotta tile coping ledge.
	mbltAddBox(m.roof, 0, 3.19+0.12, 0, 7.55, 0.24, 1.48)

	// Main bell-wall tier: 3 side-by-side arched cutouts (left, center, right).
	tier1Y := 3.43
	bayW := 2.25
	bayH := 2.65
	wallD := 0.92
	for i := -1; i <= 1; i++ {
		cx := float64(i) * bayW
		mbltAddArchWall(m.structure, cx, tier1Y, 0, bayW, bayH, wallD, 1.35, 2.05, false, 0)
	}
	// Stepped shoulder buttresses at ends of bell tier.
	for _, sx := range []float64{-1, 1} {
		mbltAddTaperedBox(m.structure, sx*3.55, 0.44, 0, 0.72, 1.45, tier1Y+0.9, 0.44, 1.05)
		// Sloped terracotta coping cap on shoulder.
		mbltAddRotBox(m.roof, sx*3.58, tier1Y+0.96, 0, 0.62, 0.16, 1.15, 0, 0, -sx*0.32)
	}

	// Terracotta stringcourse above the lower 3 arches.
	tier2Y := tier1Y + bayH
	mbltAddBox(m.roof, 0, tier2Y+0.11, 0, 6.95, 0.22, 1.24)

	// Upper stepped espadaña gable crown with central top arch.
	crownH := 2.35
	mbltAddArchWall(m.structure, 0, tier2Y+0.22, 0, 3.10, crownH, 0.82, 1.25, 1.75, false, 0)
	// Curved/stepped terracotta tile parapet shoulders.
	for _, sx := range []float64{-1, 1} {
		mbltAddTaperedBox(m.structure, sx*2.15, tier2Y+0.22, 0, 1.25, 0.86, tier2Y+1.35, 0.35, 0.80)
		mbltAddRotBox(m.roof, sx*2.18, tier2Y+0.88, 0, 1.42, 0.16, 1.04, 0, 0, -sx*0.62)
	}

	// Crown terracotta coping cap.
	apexY := tier2Y + 0.22 + crownH
	mbltAddTaperedBox(m.roof, 0, apexY, 0, 3.35, 1.10, apexY+0.55, 1.15, 0.90)

	// Hang bronze bells inside the arched cutouts according to -bells (1..4).
	type mbltArchPos struct {
		x, y, r, h float64
	}
	slots := []mbltArchPos{
		{0.0, tier1Y + 1.88, 0.40, 0.62},        // center main arch
		{-bayW, tier1Y + 1.82, 0.36, 0.56},      // left arch
		{bayW, tier1Y + 1.82, 0.36, 0.56},       // right arch
		{0.0, tier2Y + 0.22 + 1.58, 0.33, 0.52}, // upper crown arch
	}
	for i := 0; i < bells && i < len(slots); i++ {
		s := slots[i]
		// Timber yoke bar spanning the arch.
		mbltAddBox(m.trim, s.x, s.y+0.06, 0, 1.42, 0.14, 0.16)
		tilt := rng.rangeFloat(-0.08, 0.08)
		mbltAddChurchBell(m.bronze, m.iron, m.trim, s.x, s.y, 0, s.r, s.h, tilt, false)
	}

	if spire {
		// Wrought-iron Spanish mission cross finial on the crown.
		mbltAddCrossFinial(m.iron, 0, apexY+0.52, 0, 1.55, false)
	}
}

// mbltBuildJapanese builds a traditional temple shoro open-sided dark-timber bell pavilion
// on a battered stone base with curved upturned tile roof, massive cylindrical hanging bronze
// bonsho bell, and suspended wooden striking log (shumoku).
func mbltBuildJapanese(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Battered stone ishigaki foundation platform + front stone steps.
	baseH := 1.45
	mbltAddTaperedBox(m.trim, 0, 0.0, 0, 5.2, 5.2, baseH, 4.4, 4.4)
	mbltAddBox(m.trim, 0, baseH+0.08, 0, 4.6, 0.16, 4.6)
	// Stone steps on +Z face.
	for step := 0; step < 4; step++ {
		sy := float64(step)*0.34 + 0.17
		sz := 2.65 - float64(step)*0.22
		mbltAddBox(m.trim, 0, sy, sz, 1.65, 0.34, 0.32)
	}

	// Four inward-sloping cedar corner pillars with base stone pads (soseki).
	pillarH := 3.65
	eaveY := baseH + 0.16 + pillarH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Corner foundation stone.
			mbltAddCylinder(m.trim, math3d.Vec3{X: float32(sx * 1.65), Y: float32(baseH + 0.16), Z: float32(sz * 1.65)},
				math3d.Vec3{X: float32(sx * 1.65), Y: float32(baseH + 0.32), Z: float32(sz * 1.65)}, 0.28, 0.24, 10)
			// Slightly battered cedar column.
			p0 := math3d.Vec3{X: float32(sx * 1.65), Y: float32(baseH + 0.30), Z: float32(sz * 1.65)}
			p1 := math3d.Vec3{X: float32(sx * 1.50), Y: float32(eaveY), Z: float32(sz * 1.50)}
			mbltAddCylinder(m.structure, p0, p1, 0.19, 0.17, 12)
			// Bracket complex (tokyō) at top of pillar.
			mbltAddBox(m.structure, sx*1.50, eaveY-0.12, sz*1.50, 0.56, 0.22, 0.56)
			mbltAddBox(m.structure, sx*1.50, eaveY+0.08, sz*1.50, 0.82, 0.18, 0.82)
		}
	}

	// Perimeter tie beams (nuki) at lower and upper heights.
	for _, by := range []float64{baseH + 0.85, eaveY - 0.38, eaveY - 0.05} {
		span := 3.75
		off := 1.54
		mbltAddBox(m.structure, 0, by, -off, span, 0.18, 0.18)
		mbltAddBox(m.structure, 0, by, off, span, 0.18, 0.18)
		mbltAddBox(m.structure, -off, by, 0, 0.18, 0.18, span)
		mbltAddBox(m.structure, off, by, 0, 0.18, 0.18, span)
	}

	// Central overhead bell suspension crossbeam.
	beamY := eaveY - 0.18
	mbltAddBox(m.structure, 0, beamY, 0, 3.2, 0.28, 0.30)
	mbltAddBox(m.structure, 0, beamY+0.05, 0, 0.26, 0.24, 3.2)

	// Massive cylindrical hanging bronze bonsho bell at center.
	mbltAddChurchBell(m.bronze, m.iron, m.structure, 0, beamY-0.12, 0, 0.72, 1.55, 0, true)
	// Additional smaller companion temple chime bells if bells > 1.
	for i := 1; i < bells; i++ {
		ang := float64(i-1) * (2.0 * math.Pi / float64(max(1, bells-1)))
		bx := math.Cos(ang) * 1.18
		bz := math.Sin(ang) * 1.18
		mbltAddChurchBell(m.bronze, m.iron, m.structure, bx, beamY-0.14, bz, 0.26, 0.52, rng.rangeFloat(-0.04, 0.04), true)
	}

	// Suspended wooden striking log (shumoku) hung by twin ropes on +X side of the bonsho.
	logY := baseH + 1.82
	mbltAddCylinder(m.structure,
		math3d.Vec3{X: 0.92, Y: float32(logY), Z: 0},
		math3d.Vec3{X: 2.35, Y: float32(logY), Z: 0},
		0.11, 0.13, 12)
	// Bronze end cap on striking log.
	mbltAddCylinder(m.bronze,
		math3d.Vec3{X: 0.88, Y: float32(logY), Z: 0},
		math3d.Vec3{X: 0.96, Y: float32(logY), Z: 0},
		0.12, 0.12, 12)
	// Twin suspension ropes from overhead beam to striking log.
	for _, rx := range []float64{1.25, 2.02} {
		mbltAddCylinder(m.iron,
			math3d.Vec3{X: float32(rx), Y: float32(logY + 0.11), Z: 0},
			math3d.Vec3{X: float32(rx), Y: float32(beamY - 0.10), Z: 0},
			0.028, 0.028, 8)
	}

	// Curved upturned hip-and-gable tile roof (irimoya-inspired multi-tier swept eaves).
	roofBaseY := eaveY + 0.14
	tiers := []struct {
		y0, w0, d0 float64
		y1, w1, d1 float64
	}{
		{roofBaseY - 0.12, 6.4, 6.0, roofBaseY + 0.32, 5.5, 5.1},
		{roofBaseY + 0.32, 5.5, 5.1, roofBaseY + 0.98, 4.1, 3.7},
		{roofBaseY + 0.98, 4.1, 3.7, roofBaseY + 1.75, 2.5, 2.1},
		{roofBaseY + 1.75, 2.5, 2.1, roofBaseY + 2.45, 2.1, 0.32},
	}
	for _, t := range tiers {
		mbltAddTaperedBox(m.roof, 0, t.y0, 0, t.w0, t.d0, t.y1, t.w1, t.d1)
	}
	// Upturned corner eave tips (sori).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbltAddRotBox(m.roof, sx*3.05, roofBaseY+0.12, sz*2.85, 0.65, 0.18, 0.65, -sz*0.24, 0, sx*0.24)
		}
	}
	// Main ridge beam (mune) with upturned shachihoko/oni-gawara end ornaments.
	ridgeY := roofBaseY + 2.48
	mbltAddBox(m.roof, 0, ridgeY, 0, 2.35, 0.28, 0.36)
	if spire {
		for _, sx := range []float64{-1, 1} {
			mbltAddRotBox(m.bronze, sx*1.18, ridgeY+0.26, 0, 0.24, 0.48, 0.28, 0, 0, -sx*0.22)
		}
		// Central roof finial jewel (hōju).
		mbltAddLathe(m.bronze, 0, 0, [][2]float64{
			{ridgeY + 0.14, 0.18},
			{ridgeY + 0.32, 0.24},
			{ridgeY + 0.56, 0.18},
			{ridgeY + 0.82, 0.04},
			{ridgeY + 0.92, 0.0},
		}, 12, true)
	}
}

// mbltBuildCampanile builds a tall Italian Romanesque brick bell tower with pilaster strips,
// stringcourse corbel bands, triple-arched top belfry gallery with stone colonnettes,
// hanging bronze bell(s), and low-pitched pyramid terracotta tile roof.
func mbltBuildCampanile(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Dressed stone plinth base.
	mbltAddTaperedBox(m.trim, 0, 0.0, 0, 4.8, 4.8, 0.75, 4.4, 4.4)

	// Tall slender brick shaft in 3 recessed tiers separated by stone stringcourses.
	shaftY := 0.75
	tierHeights := []float64{3.6, 3.6, 3.4}
	shaftW := 4.0
	for idx, h := range tierHeights {
		mbltAddBox(m.structure, 0, shaftY+h*0.5, 0, shaftW, h, shaftW)
		// Corner & mid-face pilaster strips (lesene).
		for side := 0; side < 4; side++ {
			ang := float64(side) * math.Pi * 0.5
			for _, off := range []float64{-1.82, 0.0, 1.82} {
				px := math.Sin(ang)*(shaftW*0.5+0.06) + math.Cos(ang)*off
				pz := math.Cos(ang)*(shaftW*0.5+0.06) - math.Sin(ang)*off
				mbltAddRotBox(m.structure, px, shaftY+h*0.5, pz, 0.34, h, 0.14, 0, ang, 0)
			}
			// Small arched blind window recessed on upper shaft tiers.
			if idx > 0 {
				wx := math.Sin(ang) * (shaftW*0.5 + 0.04)
				wz := math.Cos(ang) * (shaftW*0.5 + 0.04)
				mbltAddRotBox(m.trim, wx, shaftY+h*0.52, wz, 0.62, 1.15, 0.12, 0, ang, 0)
			}
		}
		// Stone corbel stringcourse band.
		mbltAddBox(m.trim, 0, shaftY+h+0.12, 0, shaftW+0.36, 0.24, shaftW+0.36)
		shaftY += h + 0.24
	}

	// Open triple-arched (trifora) belfry gallery on all 4 faces.
	belfryY0 := shaftY
	belfryH := 3.15
	galleryW := 3.90
	wallThick := 0.36
	for side := 0; side < 4; side++ {
		ang := float64(side) * math.Pi * 0.5
		dist := galleryW*0.5 - wallThick*0.5
		// Three side-by-side semicircular arch bays per face.
		bayW := galleryW / 3.0
		for k := -1; k <= 1; k++ {
			off := float64(k) * bayW
			cx := math.Sin(ang)*dist + math.Cos(ang)*off
			cz := math.Cos(ang)*dist - math.Sin(ang)*off
			mbltAddArchWall(m.structure, cx, belfryY0, cz, bayW, belfryH, wallThick, bayW*0.64, belfryH*0.76, false, ang)
		}
		// Stone colonnettes between the triple arches.
		for _, off := range []float64{-bayW * 0.5, bayW * 0.5} {
			cx := math.Sin(ang)*dist + math.Cos(ang)*off
			cz := math.Cos(ang)*dist - math.Sin(ang)*off
			mbltAddCylinder(m.trim,
				math3d.Vec3{X: float32(cx), Y: float32(belfryY0 + 0.12), Z: float32(cz)},
				math3d.Vec3{X: float32(cx), Y: float32(belfryY0 + belfryH*0.58), Z: float32(cz)},
				0.11, 0.10, 10)
		}
	}

	// Belfry floor and bell-frame beams + hanging bronze bells.
	mbltAddBox(m.trim, 0, belfryY0+0.08, 0, 3.5, 0.16, 3.5)
	beamY := belfryY0 + belfryH - 0.45
	mbltAddBox(m.trim, 0, beamY, 0, 3.3, 0.22, 0.24)
	mbltHangBellsInChamber(m, rng, bells, 0, beamY-0.11, 0, 2.2, 0.58, 0.92, false)

	// Projecting stone cornice.
	topY := belfryY0 + belfryH
	mbltAddBox(m.trim, 0, topY+0.18, 0, 4.45, 0.36, 4.45)

	// Pyramid terracotta tile roof.
	roofY := topY + 0.36
	roofH := 2.45
	if !spire {
		roofH = 1.35
	}
	mbltAddTaperedBox(m.roof, 0, roofY, 0, 4.55, 4.55, roofY+roofH, 0.18, 0.18)

	if spire {
		// Tall Venetian/Romanesque iron finial orb and cross.
		mbltAddLathe(m.bronze, 0, 0, [][2]float64{
			{roofY + roofH, 0.14},
			{roofY + roofH + 0.16, 0.22},
			{roofY + roofH + 0.32, 0.14},
			{roofY + roofH + 0.40, 0.04},
		}, 12, true)
		mbltAddCrossFinial(m.iron, 0, roofY+roofH+0.36, 0, 1.65, false)
	}
}

// mbltBuildOrthodox builds a whitewashed tiered Russian Orthodox bell tower (kolokolnya)
// with octagonal arched belfry tier, decorative kokoshnik gables, gilded onion dome cupola,
// Orthodox three-bar cross, and hanging bell chime.
func mbltBuildOrthodox(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Square whitewashed stone base tier with arched doorway.
	mbltAddTaperedBox(m.trim, 0, 0.0, 0, 5.2, 5.2, 0.60, 4.8, 4.8)
	mbltAddBox(m.structure, 0, 0.60+3.6/2, 0, 4.4, 3.6, 4.4)
	// Decorative arched porch surround on +Z.
	mbltAddBox(m.trim, 0, 0.60+1.25, 2.26, 1.85, 2.50, 0.26)
	mbltAddBox(m.iron, 0, 0.60+1.10, 2.38, 1.15, 2.15, 0.08)
	// Cornice ledge.
	mbltAddBox(m.trim, 0, 4.20+0.16, 0, 4.75, 0.32, 4.75)

	// Transition octagon base + kokoshnik ornamental gables at corners.
	octY := 4.52
	mbltAddOctagonalPrism(m.structure, 0, octY, 0, 2.15, 1.45)
	for side := 0; side < 4; side++ {
		ang := float64(side)*math.Pi*0.5 + math.Pi*0.25
		px := math.Sin(ang) * 2.15
		pz := math.Cos(ang) * 2.15
		mbltAddRotBox(m.trim, px, octY+0.42, pz, 0.95, 0.85, 0.28, 0, ang, 0)
	}
	mbltAddOctagonalPrism(m.trim, 0, octY+1.45, 0, 2.30, 0.24)

	// Open octagonal arched belfry chamber (y = 6.21 .. 9.61).
	belfryY0 := octY + 1.69
	belfryH := 3.40
	ringR := 1.92
	for side := 0; side < 8; side++ {
		ang := float64(side) * math.Pi * 0.25
		faceW := 2.0 * ringR * math.Tan(math.Pi/8.0)
		cx := math.Sin(ang) * ringR
		cz := math.Cos(ang) * ringR
		mbltAddArchWall(m.structure, cx, belfryY0, cz, faceW+0.12, belfryH, 0.34, faceW*0.66, belfryH*0.76, false, ang)
	}

	// Belfry floor and bell chime suspension beams.
	mbltAddOctagonalPrism(m.trim, 0, belfryY0, 0, 1.85, 0.16)
	beamY := belfryY0 + belfryH - 0.45
	mbltAddBox(m.trim, 0, beamY, 0, 3.2, 0.20, 0.22)
	mbltAddBox(m.trim, 0, beamY, 0, 0.22, 0.20, 3.2)
	mbltHangBellsInChamber(m, rng, bells, 0, beamY-0.10, 0, 1.85, 0.56, 0.90, false)

	// Upper cornice and ring of kokoshnik gables.
	topY := belfryY0 + belfryH
	mbltAddOctagonalPrism(m.trim, 0, topY, 0, 2.22, 0.28)
	drumBaseY := topY + 0.28
	for side := 0; side < 8; side++ {
		ang := float64(side) * math.Pi * 0.25
		px := math.Sin(ang) * 1.72
		pz := math.Cos(ang) * 1.72
		mbltAddRotBox(m.structure, px, drumBaseY+0.48, pz, 0.96, 0.96, 0.26, 0, ang, 0)
		mbltAddRotBox(m.roof, px, drumBaseY+0.98, pz, 0.62, 0.36, 0.30, 0, ang, 0)
	}

	// Slender cylindrical drum supporting the cupola.
	drumH := 1.85
	mbltAddCylinder(m.structure,
		math3d.Vec3{X: 0, Y: float32(drumBaseY), Z: 0},
		math3d.Vec3{X: 0, Y: float32(drumBaseY + drumH), Z: 0},
		1.15, 1.08, 16)
	mbltAddCylinder(m.trim,
		math3d.Vec3{X: 0, Y: float32(drumBaseY + drumH - 0.18), Z: 0},
		math3d.Vec3{X: 0, Y: float32(drumBaseY + drumH + 0.04), Z: 0},
		1.22, 1.18, 16)

	cupolaY := drumBaseY + drumH
	if spire {
		// Sculpted gilded Russian Orthodox onion dome (lukovitsa).
		mbltAddLathe(m.roof, 0, 0, [][2]float64{
			{cupolaY, 1.02},
			{cupolaY + 0.35, 1.48},
			{cupolaY + 0.85, 1.66},
			{cupolaY + 1.40, 1.54},
			{cupolaY + 1.95, 1.16},
			{cupolaY + 2.45, 0.66},
			{cupolaY + 2.95, 0.28},
			{cupolaY + 3.45, 0.10},
			{cupolaY + 3.75, 0.02},
		}, 20, true)
		// Orthodox three-bar wrought-iron/gilded cross finial.
		mbltAddCrossFinial(m.iron, 0, cupolaY+3.72, 0, 2.05, true)
	} else {
		// Low domed cap when -spire=false.
		mbltAddLathe(m.roof, 0, 0, [][2]float64{
			{cupolaY, 1.12},
			{cupolaY + 0.40, 0.92},
			{cupolaY + 0.72, 0.48},
			{cupolaY + 0.90, 0.0},
		}, 16, true)
	}
}

// mbltBuildRuined builds a crumbled mossy medieval stone belfry with jagged broken upper
// masonry, weathered buttresses, fallen cracked bronze bell resting on rubble at the base,
// and a broken spire stub.
func mbltBuildRuined(m *mbltMats, rng *mbltRNG, bells int, spire bool) {
	// Mossy stepped plinth base.
	mbltAddTaperedBox(m.trim, 0, 0.0, 0, 5.2, 5.2, 0.55, 4.7, 4.7)

	// Lower intact stone tower body.
	mbltAddBox(m.structure, 0, 0.55+3.4/2, 0, 4.2, 3.4, 4.2)
	mbltAddBox(m.trim, 0, 3.95+0.14, 0, 4.55, 0.28, 4.55)

	// Weathered corner buttresses of varying surviving heights.
	heights := []float64{6.8, 5.4, 7.6, 4.9}
	idx := 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bh := heights[idx] + rng.rangeFloat(-0.25, 0.25)
			idx++
			mbltAddTaperedBox(m.trim, sx*2.22, 0.0, sz*2.22, 0.95, 0.95, bh, 0.68, 0.68)
		}
	}

	// Partially collapsed upper belfry walls: two surviving arched walls, two jagged broken walls.
	belfryY0 := 4.23
	// North (-Z) and West (-X) walls mostly standing with pointed arches.
	mbltAddArchWall(m.structure, 0, belfryY0, -1.78, 3.95, 3.65, 0.44, 1.95, 2.75, true, math.Pi)
	mbltAddArchWall(m.structure, -1.78, belfryY0, 0, 3.95, 3.35, 0.44, 1.90, 2.55, true, -math.Pi*0.5)

	// East (+X) and South (+Z) walls broken into uneven jagged masonry courses.
	for i := 0; i < 4; i++ {
		zOff := -1.35 + float64(i)*0.90
		h := 1.15 + rng.rangeFloat(0.25, 1.85)
		mbltAddBox(m.structure, 1.78, belfryY0+h*0.5, zOff, 0.44, h, 0.86)
	}
	for i := 0; i < 4; i++ {
		xOff := -1.35 + float64(i)*0.90
		h := 0.85 + rng.rangeFloat(0.15, 1.45)
		mbltAddBox(m.structure, xOff, belfryY0+h*0.5, 1.78, 0.86, h, 0.44)
	}

	// Tilted broken oak timber beam resting diagonally across the ruined belfry.
	mbltAddRotBox(m.trim, -0.25, belfryY0+2.55, -0.35, 3.6, 0.24, 0.24, 0.14, 0.22, -0.38)

	// Fallen cracked bronze bell resting tilted on rubble at the base (+Z/+X front).
	mbltAddChurchBell(m.bronze, m.iron, m.trim, 1.35, 1.02, 2.95, 0.62, 0.98, 1.18, false)

	// Additional bells (if bells > 1): one still precariously hanging inside, others fallen at base.
	if bells >= 2 {
		mbltAddChurchBell(m.bronze, m.iron, m.trim, -0.55, belfryY0+2.70, -0.55, 0.44, 0.72, 0.26, false)
	}
	if bells >= 3 {
		mbltAddChurchBell(m.bronze, m.iron, m.trim, -1.75, 0.78, 2.85, 0.42, 0.68, -1.25, false)
	}
	if bells >= 4 {
		mbltAddChurchBell(m.bronze, m.iron, m.trim, 2.95, 0.76, -1.15, 0.40, 0.64, 1.32, false)
	}

	// Scattered masonry rubble blocks around the base.
	for i := 0; i < 14; i++ {
		ang := float64(i)*(2.0*math.Pi/14.0) + rng.rangeFloat(-0.18, 0.18)
		dist := rng.rangeFloat(2.55, 4.15)
		rx := math.Cos(ang) * dist
		rz := math.Sin(ang) * dist
		sx := rng.rangeFloat(0.32, 0.82)
		sy := rng.rangeFloat(0.22, 0.56)
		sz := rng.rangeFloat(0.32, 0.76)
		sub := m.structure
		if i%3 == 0 {
			sub = m.trim
		}
		mbltAddRotBox(sub, rx, sy*0.48, rz, sx, sy, sz,
			rng.rangeFloat(-0.22, 0.22), rng.rangeFloat(0, math.Pi), rng.rangeFloat(-0.22, 0.22))
	}

	if spire {
		// Sheared/broken slate spire stub tilted slightly on the surviving northwest corner.
		mbltAddRotBox(m.roof, -0.75, belfryY0+4.35, -0.75, 1.85, 2.45, 1.85, 0.08, 0.12, -0.14)
		mbltAddTaperedBox(m.roof, -0.92, belfryY0+5.30, -0.92, 1.55, 1.55, belfryY0+7.25, 0.42, 0.42)
		// Bent wrought-iron cross finial.
		mbltAddRotBox(m.iron, -0.90, belfryY0+7.75, -0.90, 0.09, 1.25, 0.09, 0.18, 0.10, -0.26)
		mbltAddRotBox(m.iron, -0.78, belfryY0+8.02, -0.84, 0.72, 0.08, 0.08, 0.18, 0.10, -0.26)
	}
}

// --- Shared architectural components ---

// mbltHangBellsInChamber hangs 1..4 bronze bells inside an open belfry chamber.
func mbltHangBellsInChamber(m *mbltMats, rng *mbltRNG, bells int, cx, beamY, cz, span, baseRadius, baseHeight float64, bonsho bool) {
	if bells == 1 {
		tilt := rng.rangeFloat(-0.06, 0.06)
		mbltAddChurchBell(m.bronze, m.iron, m.trim, cx, beamY, cz, baseRadius, baseHeight, tilt, bonsho)
		return
	}
	scale := 0.76
	if bells >= 3 {
		scale = 0.62
	}
	r := baseRadius * scale
	h := baseHeight * scale
	for i := 0; i < bells; i++ {
		var bx, bz float64
		if bells == 2 {
			bx = cx + (float64(i)-0.5)*span*0.58
			bz = cz
		} else {
			ang := float64(i)*(2.0*math.Pi/float64(bells)) + math.Pi*0.25
			rad := span * 0.34
			bx = cx + math.Cos(ang)*rad
			bz = cz + math.Sin(ang)*rad
		}
		tilt := rng.rangeFloat(-0.10, 0.10)
		mbltAddChurchBell(m.bronze, m.iron, m.trim, bx, beamY, bz, r, h, tilt, bonsho)
	}
}

// mbltAddChurchBell builds a cast-bronze church bell (or cylindrical Japanese bonsho)
// suspended from an oak headstock yoke with internal clapper and hanging bell rope.
func mbltAddChurchBell(bellSub, ironSub, yokeSub *mbltSubmesh, cx, topY, cz, radius, height, tiltRad float64, bonsho bool) {
	// Oak headstock yoke at topY (unless resting on ground with large tilt).
	if math.Abs(tiltRad) < 0.6 {
		mbltAddBox(yokeSub, cx, topY+0.04, cz, radius*2.15, 0.16, radius*0.55)
		// Iron suspension strap.
		mbltAddBox(ironSub, cx, topY-0.02, cz, radius*0.32, 0.24, radius*0.62)
	}

	// Build lathe profile in local Y where 0 is bell crown and -height is bell lip.
	var profile [][2]float64
	if bonsho {
		// Cylindrical Japanese temple bonsho bell with rounded dome crown and boss bands.
		profile = [][2]float64{
			{0.0, 0.0},
			{-height * 0.06, radius * 0.45},
			{-height * 0.14, radius * 0.78},
			{-height * 0.22, radius * 0.88},
			{-height * 0.45, radius * 0.90},
			{-height * 0.48, radius * 0.95}, // horizontal relief band
			{-height * 0.52, radius * 0.90},
			{-height * 0.82, radius * 0.94},
			{-height * 0.86, radius * 0.99}, // lower relief band
			{-height * 0.90, radius * 0.95},
			{-height, radius * 1.00},
			{-height, radius * 0.84},
			{-height * 0.88, radius * 0.80},
		}
	} else {
		// Classic European cast-bronze church bell profile (crown, shoulder, waist, sound bow, lip).
		profile = [][2]float64{
			{0.0, 0.0},
			{-height * 0.08, radius * 0.36},
			{-height * 0.18, radius * 0.52},
			{-height * 0.45, radius * 0.60},
			{-height * 0.72, radius * 0.76},
			{-height * 0.88, radius * 0.96},
			{-height * 0.96, radius * 1.00},
			{-height, radius * 0.98},
			{-height, radius * 0.84},
			{-height * 0.84, radius * 0.72},
		}
	}

	segs := 16
	cosT := math.Cos(tiltRad)
	sinT := math.Sin(tiltRad)
	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Rotate around Z axis by tiltRad, then translate to (cx, topY, cz).
		rx := lx*cosT - ly*sinT
		ry := lx*sinT + ly*cosT
		return math3d.Vec3{
			X: float32(cx + rx),
			Y: float32(topY + ry),
			Z: float32(cz + lz),
		}
	}

	for ring := 0; ring < len(profile)-1; ring++ {
		y0, r0 := profile[ring][0], profile[ring][1]
		y1, r1 := profile[ring+1][0], profile[ring+1][1]
		v0 := float32(ring) / float32(len(profile)-1)
		v1 := float32(ring+1) / float32(len(profile)-1)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * 2.0 * math.Pi / float64(segs)
			a1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)

			p00 := xform(math.Cos(a0)*r0, y0, math.Sin(a0)*r0)
			p10 := xform(math.Cos(a1)*r0, y0, math.Sin(a1)*r0)
			p11 := xform(math.Cos(a1)*r1, y1, math.Sin(a1)*r1)
			p01 := xform(math.Cos(a0)*r1, y1, math.Sin(a0)*r1)

			if r0 > 1e-5 {
				mbltAddTri(bellSub, p00, p10, p11, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: u1, Y: v1})
			}
			if r1 > 1e-5 {
				mbltAddTri(bellSub, p00, p11, p01, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
			}
		}
	}

	// Internal iron clapper (for European bells).
	if !bonsho {
		cTop := xform(0, -height*0.18, 0)
		cBot := xform(0, -height*1.04, 0)
		mbltAddCylinder(ironSub, cTop, cBot, radius*0.05, radius*0.12, 8)
	}

	// Hanging bell rope when suspended upright.
	if math.Abs(tiltRad) < 0.6 && !bonsho {
		ropeTop := math3d.Vec3{X: float32(cx + radius*0.75), Y: float32(topY), Z: float32(cz)}
		ropeBot := math3d.Vec3{X: float32(cx + radius*0.75), Y: float32(topY - height*2.15), Z: float32(cz)}
		mbltAddCylinder(ironSub, ropeTop, ropeBot, 0.025, 0.025, 6)
	}
}

// mbltAddCrossFinial builds a wrought-iron Latin cross or Russian Orthodox three-bar cross.
func mbltAddCrossFinial(sub *mbltSubmesh, cx, y0, cz, height float64, orthodox bool) {
	shaftR := height * 0.028
	mbltAddCylinder(sub,
		math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(cz)},
		shaftR*1.2, shaftR, 8)

	// Main horizontal crossbar.
	barW := height * 0.56
	barT := height * 0.052
	mbltAddBox(sub, cx, y0+height*0.72, cz, barW, barT, barT)

	if orthodox {
		// Upper short bar.
		mbltAddBox(sub, cx, y0+height*0.88, cz, barW*0.48, barT*0.85, barT*0.85)
		// Lower slanted footrest bar (suppedaneum).
		mbltAddRotBox(sub, cx, y0+height*0.38, cz, barW*0.58, barT*0.85, barT*0.85, 0, 0, 0.34)
	}
}

// mbltAddOctagonalSpire builds an N-sided pyramidal spire from y0 to y0+height.
func mbltAddOctagonalSpire(sub *mbltSubmesh, cx, y0, cz, radius, height float64, sides int) {
	apex := math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(cz)}
	centerBot := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	for i := 0; i < sides; i++ {
		a0 := float64(i)*2.0*math.Pi/float64(sides) + math.Pi/float64(sides)
		a1 := float64(i+1)*2.0*math.Pi/float64(sides) + math.Pi/float64(sides)
		p0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*radius), Y: float32(y0), Z: float32(cz + math.Sin(a0)*radius)}
		p1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*radius), Y: float32(y0), Z: float32(cz + math.Sin(a1)*radius)}
		mbltAddTri(sub, p1, p0, apex, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
		mbltAddTri(sub, p0, p1, centerBot, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
	}
}

// mbltAddOctagonalPrism builds a closed 8-sided vertical prism from y0 to y0+height.
func mbltAddOctagonalPrism(sub *mbltSubmesh, cx, y0, cz, radius, height float64) {
	const sides = 8
	cBot := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	cTop := math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(cz)}
	for i := 0; i < sides; i++ {
		a0 := float64(i)*2.0*math.Pi/sides + math.Pi/sides
		a1 := float64(i+1)*2.0*math.Pi/sides + math.Pi/sides
		b0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*radius), Y: float32(y0), Z: float32(cz + math.Sin(a0)*radius)}
		b1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*radius), Y: float32(y0), Z: float32(cz + math.Sin(a1)*radius)}
		t0 := math3d.Vec3{X: b0.X, Y: float32(y0 + height), Z: b0.Z}
		t1 := math3d.Vec3{X: b1.X, Y: float32(y0 + height), Z: b1.Z}
		mbltAddQuad(sub, b1, b0, t0, t1, 1, 1)
		mbltAddTri(sub, b0, b1, cBot, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		mbltAddTri(sub, t1, t0, cTop, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
	}
}

// mbltAddArchWall builds a wall segment centered at (cx, y0..y0+height, cz) rotated by rotY
// with a real through-cutout arch (pointed Gothic or semicircular Romanesque/Mission arch).
func mbltAddArchWall(sub *mbltSubmesh, cx, y0, cz, width, height, depth, archW, archH float64, pointed bool, rotY float64) {
	halfW := width * 0.5
	halfArchW := math.Min(archW*0.5, halfW*0.86)
	pillarW := halfW - halfArchW
	springY := math.Min(archH*0.58, height*0.58)
	if !pointed {
		springY = math.Max(0.15, archH-halfArchW)
	}
	archTopY := math.Min(archH, height-0.22)

	cosR := math.Cos(rotY)
	sinR := math.Sin(rotY)
	toWorld := func(lx, ly, lz float64) math3d.Vec3 {
		wx := cx + lx*cosR + lz*sinR
		wz := cz - lx*sinR + lz*cosR
		return math3d.Vec3{X: float32(wx), Y: float32(y0 + ly), Z: float32(wz)}
	}

	// Left and right piers up to full wall height.
	mbltAddRotBox(sub,
		cx+(-halfW+pillarW*0.5)*cosR, y0+height*0.5, cz-(-halfW+pillarW*0.5)*sinR,
		pillarW, height, depth, 0, rotY, 0)
	mbltAddRotBox(sub,
		cx+(halfW-pillarW*0.5)*cosR, y0+height*0.5, cz-(halfW-pillarW*0.5)*sinR,
		pillarW, height, depth, 0, rotY, 0)

	// Spandrel arch segments from springY to height above the arched opening.
	const steps = 8
	halfD := depth * 0.5
	curveY := func(t float64) float64 {
		// t in [-1, 1] across the opening.
		u := math.Abs(t)
		if pointed {
			// Pointed Gothic arch curve.
			return springY + (archTopY-springY)*math.Sqrt(math.Max(0, 1.0-u*u*0.85-(1.0-0.85)*u))
		}
		// Semicircular arch curve.
		return springY + (archTopY-springY)*math.Sqrt(math.Max(0, 1.0-u*u))
	}

	for i := 0; i < steps; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(steps)
		t1 := -1.0 + 2.0*float64(i+1)/float64(steps)
		x0 := t0 * halfArchW
		x1 := t1 * halfArchW
		ay0 := curveY(t0)
		ay1 := curveY(t1)

		// Front face (+halfD).
		mbltAddQuad(sub,
			toWorld(x0, ay0, halfD),
			toWorld(x1, ay1, halfD),
			toWorld(x1, height, halfD),
			toWorld(x0, height, halfD), 1, 1)
		// Back face (-halfD).
		mbltAddQuad(sub,
			toWorld(x1, ay1, -halfD),
			toWorld(x0, ay0, -halfD),
			toWorld(x0, height, -halfD),
			toWorld(x1, height, -halfD), 1, 1)
		// Top cap face.
		mbltAddQuad(sub,
			toWorld(x0, height, halfD),
			toWorld(x1, height, halfD),
			toWorld(x1, height, -halfD),
			toWorld(x0, height, -halfD), 1, 1)
		// Underside arch soffit face.
		mbltAddQuad(sub,
			toWorld(x0, ay0, -halfD),
			toWorld(x1, ay1, -halfD),
			toWorld(x1, ay1, halfD),
			toWorld(x0, ay0, halfD), 1, 1)
	}
}

// --- Low-level geometry primitives ---

func mbltAddTri(sub *mbltSubmesh, a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	nx := ab.Y*ac.Z - ab.Z*ac.Y
	ny := ab.Z*ac.X - ab.X*ac.Z
	nz := ab.X*ac.Y - ab.Y*ac.X
	l := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
	if l < 1e-8 {
		return
	}
	n := math3d.Vec3{X: nx / l, Y: ny / l, Z: nz / l}
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, a, b, c)
	sub.normals = append(sub.normals, n, n, n)
	sub.uvs = append(sub.uvs, uvA, uvB, uvC)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

func mbltAddQuad(sub *mbltSubmesh, a, b, c, d math3d.Vec3, uScale, vScale float32) {
	uvA := math3d.Vec2{X: 0, Y: 0}
	uvB := math3d.Vec2{X: uScale, Y: 0}
	uvC := math3d.Vec2{X: uScale, Y: vScale}
	uvD := math3d.Vec2{X: 0, Y: vScale}
	mbltAddTri(sub, a, b, c, uvA, uvB, uvC)
	mbltAddTri(sub, a, c, d, uvA, uvC, uvD)
}

func mbltAddBox(sub *mbltSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mbltAddRotBox(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mbltAddRotBox(sub *mbltSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cxr, sxr := math.Cos(rx), math.Sin(rx)
	cyr, syr := math.Cos(ry), math.Sin(ry)
	czr, szr := math.Cos(rz), math.Sin(rz)

	pt := func(x, y, z float64) math3d.Vec3 {
		// Z -> X -> Y Euler rotation.
		x1 := x*czr - y*szr
		y1 := x*szr + y*czr
		z1 := z

		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		x2 := x1

		x3 := x2*cyr + z2*syr
		z3 := -x2*syr + z2*cyr
		y3 := y2

		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	mbltAddQuad(sub, p001, p101, p111, p011, 1, 1) // +Z
	mbltAddQuad(sub, p100, p000, p010, p110, 1, 1) // -Z
	mbltAddQuad(sub, p101, p100, p110, p111, 1, 1) // +X
	mbltAddQuad(sub, p000, p001, p011, p010, 1, 1) // -X
	mbltAddQuad(sub, p011, p111, p110, p010, 1, 1) // +Y
	mbltAddQuad(sub, p000, p100, p101, p001, 1, 1) // -Y
}

func mbltAddTaperedBox(sub *mbltSubmesh, cx, y0, cz, sx0, sz0, y1, sx1, sz1 float64) {
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz - hz0)}
	b10 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz - hz0)}
	b11 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz + hz0)}
	b01 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz + hz0)}

	t00 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz - hz1)}
	t10 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz - hz1)}
	t11 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz + hz1)}
	t01 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz + hz1)}

	mbltAddQuad(sub, b01, b11, t11, t01, 1, 1) // +Z
	mbltAddQuad(sub, b10, b00, t00, t10, 1, 1) // -Z
	mbltAddQuad(sub, b11, b10, t10, t11, 1, 1) // +X
	mbltAddQuad(sub, b00, b01, t01, t00, 1, 1) // -X
	mbltAddQuad(sub, t01, t11, t10, t00, 1, 1) // +Y
	mbltAddQuad(sub, b00, b10, b11, b01, 1, 1) // -Y
}

func mbltAddLathe(sub *mbltSubmesh, cx, cz float64, profile [][2]float64, segs int, _ bool) {
	for ring := 0; ring < len(profile)-1; ring++ {
		y0, r0 := profile[ring][0], profile[ring][1]
		y1, r1 := profile[ring+1][0], profile[ring+1][1]
		v0 := float32(ring) / float32(len(profile)-1)
		v1 := float32(ring+1) / float32(len(profile)-1)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * 2.0 * math.Pi / float64(segs)
			a1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)

			p00 := math3d.Vec3{X: float32(cx + math.Cos(a0)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a0)*r0)}
			p10 := math3d.Vec3{X: float32(cx + math.Cos(a1)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a1)*r0)}
			p11 := math3d.Vec3{X: float32(cx + math.Cos(a1)*r1), Y: float32(y1), Z: float32(cz + math.Sin(a1)*r1)}
			p01 := math3d.Vec3{X: float32(cx + math.Cos(a0)*r1), Y: float32(y1), Z: float32(cz + math.Sin(a0)*r1)}

			if r0 > 1e-5 {
				mbltAddTri(sub, p10, p00, p11, math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v1})
			}
			if r1 > 1e-5 {
				mbltAddTri(sub, p00, p01, p11, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v1})
			}
		}
	}
}

func mbltAddCylinder(sub *mbltSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v) perpendicular to axis a.
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(base math3d.Vec3, r, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return math3d.Vec3{
			X: base.X + float32(r*(c*ux+s*vx)),
			Y: base.Y + float32(r*(c*uy+s*vy)),
			Z: base.Z + float32(r*(c*uz+s*vz)),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		mbltAddQuad(sub, b1, b0, t0, t1, 1, 1)
		if r0 > 1e-5 {
			mbltAddTri(sub, b0, b1, p0, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		if r1 > 1e-5 {
			mbltAddTri(sub, t1, t0, p1, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
	}
}
