package meshfo

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfplDefaultPreset  = "european"
	mfplDefaultScale   = 1.0
	mfplDefaultBenches = 4
	mfplDefaultLamps   = 4
	mfplDefaultWater   = true
	mfplDefaultFinish  = ""
	mfplDefaultSeed    = int64(1)

	mfplMinBenches = 0
	mfplMaxBenches = 6
	mfplMinLamps   = 0
	mfplMaxLamps   = 6
)

var MeshfountainplazaCommand = &clikit.Command{
	Name:    "meshfountainplaza",
	Summary: "Generate procedural civic town-square fountain plaza GLBs with tiered fountains, radial paving, curved benches, lamps, and planters",
	Define:  mfplPlazaDefine,
}

type mfplOptions struct {
	Preset  string
	Scale   float64
	Benches int
	Lamps   int
	Water   bool
	Finish  string
	Seed    int64
}

type mfplReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Benches   int        `json:"benches"`
	Lamps     int        `json:"lamps"`
	Water     bool       `json:"water"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfplPlazaResult struct {
	clikit.Result
	mfplReport
}

func mfplPlazaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		benches int
		lamps   int
		water   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfplDefaultPreset, "plaza `style`: european, courtyard, modern, fantasy, garden, or ruined")
	fs.Float64Var(&scale, "scale", mfplDefaultScale, "uniform plaza `scale` multiplier (> 0)")
	fs.IntVar(&benches, "benches", mfplDefaultBenches, "number of curved perimeter `benches` (0..6)")
	fs.IntVar(&lamps, "lamps", mfplDefaultLamps, "number of perimeter `lamps` (0..6)")
	fs.BoolVar(&water, "water", mfplDefaultWater, "include reflective water pool and arcing splash jets")
	fs.StringVar(&finish, "finish", mfplDefaultFinish, "stone `finish` override: limestone, marble, terracotta, granite, or mossy (empty uses style default)")
	fs.Int64Var(&seed, "seed", mfplDefaultSeed, "deterministic PRNG `seed` for paving, foliage, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fountainplaza takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fountainplaza needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mfplValidPreset(preset) {
			return clikit.Usagef("-style must be european, courtyard, modern, fantasy, garden, or ruined, got %q", preset)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if benches < mfplMinBenches || benches > mfplMaxBenches {
			return clikit.Usagef("-benches must be in [%d, %d], got %d", mfplMinBenches, mfplMaxBenches, benches)
		}
		if lamps < mfplMinLamps || lamps > mfplMaxLamps {
			return clikit.Usagef("-lamps must be in [%d, %d], got %d", mfplMinLamps, mfplMaxLamps, lamps)
		}
		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mfplValidFinish(finish) {
			return clikit.Usagef("-finish must be limestone, marble, terracotta, granite, or mossy, got %q", finish)
		}

		opts := mfplOptions{
			Preset:  preset,
			Scale:   scale,
			Benches: benches,
			Lamps:   lamps,
			Water:   water,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mfplWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfplPlazaResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfountainplaza"},
			mfplReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, benches=%d, lamps=%d, water=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Benches, rep.Lamps, rep.Water, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfplValidPreset(p string) bool {
	switch p {
	case "european", "courtyard", "modern", "fantasy", "garden", "ruined":
		return true
	default:
		return false
	}
}

func mfplValidFinish(f string) bool {
	switch f {
	case "limestone", "marble", "terracotta", "granite", "mossy":
		return true
	default:
		return false
	}
}

type mfplPalette struct {
	finish         string
	pavingHex      string
	pavingRough    float32
	stoneHex       string
	stoneRough     float32
	accentHex      string
	accentRough    float32
	accentMetal    float32
	accentEmissive float32
	waterHex       string
	waterAlpha     float32
	waterRough     float32
	waterEmissive  float32
	benchHex       string
	benchRough     float32
	metalHex       string
	metalRough     float32
	metalMetallic  float32
	glowHex        string
	glowEmissive   float32
	foliageHex     string
	foliageRough   float32
}

func mfplPresetPalette(preset, finishOverride string) mfplPalette {
	var pal mfplPalette
	switch preset {
	case "courtyard":
		pal = mfplPalette{
			finish:        "terracotta",
			pavingHex:     "#d8be9e",
			pavingRough:   0.78,
			stoneHex:      "#ebe4d8",
			stoneRough:    0.46,
			accentHex:     "#c46a47",
			accentRough:   0.64,
			accentMetal:   0.08,
			waterHex:      "#2e9fb5",
			waterAlpha:    0.84,
			waterRough:    0.08,
			benchHex:      "#e2d9cb",
			benchRough:    0.58,
			metalHex:      "#4d3b2d",
			metalRough:    0.42,
			metalMetallic: 0.78,
			glowHex:       "#ffcf7a",
			glowEmissive:  1.7,
			foliageHex:    "#2f5c34",
			foliageRough:  0.84,
		}
	case "modern":
		pal = mfplPalette{
			finish:        "granite",
			pavingHex:     "#595f66",
			pavingRough:   0.56,
			stoneHex:      "#6e747c",
			stoneRough:    0.48,
			accentHex:     "#a6aeb8",
			accentRough:   0.30,
			accentMetal:   0.85,
			waterHex:      "#3d8fb8",
			waterAlpha:    0.80,
			waterRough:    0.06,
			benchHex:      "#9c673e",
			benchRough:    0.66,
			metalHex:      "#353a40",
			metalRough:    0.34,
			metalMetallic: 0.88,
			glowHex:       "#d8eeff",
			glowEmissive:  1.9,
			foliageHex:    "#4a6b3e",
			foliageRough:  0.82,
		}
	case "fantasy":
		pal = mfplPalette{
			finish:         "marble",
			pavingHex:      "#c8ccd6",
			pavingRough:    0.52,
			stoneHex:       "#dde2ec",
			stoneRough:     0.42,
			accentHex:      "#5ce6e6",
			accentRough:    0.18,
			accentMetal:    0.15,
			accentEmissive: 1.5,
			waterHex:       "#2ce0d2",
			waterAlpha:     0.86,
			waterRough:     0.07,
			waterEmissive:  0.95,
			benchHex:       "#cfd6e3",
			benchRough:     0.48,
			metalHex:       "#6c7a91",
			metalRough:     0.32,
			metalMetallic:  0.84,
			glowHex:        "#78fff2",
			glowEmissive:   2.1,
			foliageHex:     "#2e7a66",
			foliageRough:   0.78,
		}
	case "garden":
		pal = mfplPalette{
			finish:        "terracotta",
			pavingHex:     "#a8624d",
			pavingRough:   0.82,
			stoneHex:      "#c8bfb0",
			stoneRough:    0.78,
			accentHex:     "#5a7360",
			accentRough:   0.38,
			accentMetal:   0.76,
			waterHex:      "#3a8ca3",
			waterAlpha:    0.84,
			waterRough:    0.08,
			benchHex:      "#7d5438",
			benchRough:    0.70,
			metalHex:      "#2b3430",
			metalRough:    0.42,
			metalMetallic: 0.82,
			glowHex:       "#ffd588",
			glowEmissive:  1.6,
			foliageHex:    "#396e35",
			foliageRough:  0.84,
		}
	case "ruined":
		pal = mfplPalette{
			finish:        "mossy",
			pavingHex:     "#63685d",
			pavingRough:   0.92,
			stoneHex:      "#72786a",
			stoneRough:    0.90,
			accentHex:     "#575b50",
			accentRough:   0.92,
			accentMetal:   0.04,
			waterHex:      "#3c524a",
			waterAlpha:    0.88,
			waterRough:    0.18,
			benchHex:      "#6e7366",
			benchRough:    0.90,
			metalHex:      "#453b34",
			metalRough:    0.72,
			metalMetallic: 0.65,
			glowHex:       "#7a6a4e",
			glowEmissive:  0.25,
			foliageHex:    "#3f5e32",
			foliageRough:  0.90,
		}
	default: // european
		pal = mfplPalette{
			finish:        "limestone",
			pavingHex:     "#9a958b",
			pavingRough:   0.84,
			stoneHex:      "#cfc5b3",
			stoneRough:    0.76,
			accentHex:     "#b8ae9c",
			accentRough:   0.68,
			accentMetal:   0.08,
			waterHex:      "#3b8fb8",
			waterAlpha:    0.82,
			waterRough:    0.07,
			benchHex:      "#c6bcab",
			benchRough:    0.76,
			metalHex:      "#2b2e33",
			metalRough:    0.40,
			metalMetallic: 0.86,
			glowHex:       "#ffda8c",
			glowEmissive:  1.75,
			foliageHex:    "#3b6334",
			foliageRough:  0.84,
		}
	}

	if finishOverride != "" {
		pal.finish = finishOverride
		switch finishOverride {
		case "limestone":
			pal.pavingHex, pal.pavingRough = "#b4a996", 0.84
			pal.stoneHex, pal.stoneRough = "#d2c7b2", 0.78
		case "marble":
			pal.pavingHex, pal.pavingRough = "#d7d3c9", 0.42
			pal.stoneHex, pal.stoneRough = "#ebe8e0", 0.34
		case "terracotta":
			pal.pavingHex, pal.pavingRough = "#c99776", 0.80
			pal.stoneHex, pal.stoneRough = "#c46c4b", 0.76
		case "granite":
			pal.pavingHex, pal.pavingRough = "#555a60", 0.56
			pal.stoneHex, pal.stoneRough = "#70767d", 0.48
		case "mossy":
			pal.pavingHex, pal.pavingRough = "#5c6356", 0.92
			pal.stoneHex, pal.stoneRough = "#6c7364", 0.90
		}
	}
	return pal
}

type mfplVec3 struct {
	x, y, z float64
}

func mfplAdd(a, b mfplVec3) mfplVec3 { return mfplVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mfplSub(a, b mfplVec3) mfplVec3 { return mfplVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mfplMul(a mfplVec3, s float64) mfplVec3 {
	return mfplVec3{a.x * s, a.y * s, a.z * s}
}
func mfplDot(a, b mfplVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mfplCross(a, b mfplVec3) mfplVec3 {
	return mfplVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mfplNormalize(v mfplVec3) mfplVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l <= 1e-12 {
		return mfplVec3{0, 1, 0}
	}
	return mfplVec3{v.x / l, v.y / l, v.z / l}
}

type mfplSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mfplSubmesh) addVertex(pos, nrm mfplVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	n := mfplNormalize(nrm)
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mfplSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mfplSubmesh) addQuadFlat(p0, p1, p2, p3 mfplVec3, uScale, vScale float64) {
	n := mfplNormalize(mfplCross(mfplSub(p1, p0), mfplSub(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

type mfplMats struct {
	paving  *mfplSubmesh
	stone   *mfplSubmesh
	accent  *mfplSubmesh
	water   *mfplSubmesh
	bench   *mfplSubmesh
	metal   *mfplSubmesh
	glow    *mfplSubmesh
	foliage *mfplSubmesh
}

func mfplBuild(opts mfplOptions) (*scenemodel.Built, mfplReport, error) {
	pal := mfplPresetPalette(opts.Preset, opts.Finish)
	mats := &mfplMats{
		paving:  &mfplSubmesh{},
		stone:   &mfplSubmesh{},
		accent:  &mfplSubmesh{},
		water:   &mfplSubmesh{},
		bench:   &mfplSubmesh{},
		metal:   &mfplSubmesh{},
		glow:    &mfplSubmesh{},
		foliage: &mfplSubmesh{},
	}
	rng := mfplNewRNG(opts.Seed)

	mfplBuildPlazaBase(opts, rng, mats)
	switch opts.Preset {
	case "courtyard":
		mfplBuildFountainCourtyard(opts, rng, mats)
	case "modern":
		mfplBuildFountainModern(opts, rng, mats)
	case "fantasy":
		mfplBuildFountainFantasy(opts, rng, mats)
	case "garden":
		mfplBuildFountainGarden(opts, rng, mats)
	case "ruined":
		mfplBuildFountainRuined(opts, rng, mats)
	default:
		mfplBuildFountainEuropean(opts, rng, mats)
	}
	mfplBuildBenches(opts, rng, mats)
	mfplBuildLamps(opts, rng, mats)
	mfplBuildPlanters(opts, rng, mats)

	// Ground cleanly on y = 0 and apply uniform scale.
	allSubs := []*mfplSubmesh{
		mats.paving, mats.stone, mats.accent, mats.water,
		mats.bench, mats.metal, mats.glow, mats.foliage,
	}
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := -minY
		sc := float32(opts.Scale)
		sy := float32(shiftY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].X *= sc
				sub.positions[i].Y = (sub.positions[i].Y + sy) * sc
				sub.positions[i].Z *= sc
			}
		}
	}

	mkMat := func(name, hex string, alpha, rough, metal, emissive float32) scenemodel.Material {
		c := mfplMustHexLinear(hex)
		m := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(c[0]),
				Y: float32(c[1]),
				Z: float32(c[2]),
				W: alpha,
			},
			Roughness: rough,
			Metallic:  metal,
		}
		if emissive > 0 {
			m.Emissive = math3d.Vec3{
				X: float32(c[0]) * emissive,
				Y: float32(c[1]) * emissive,
				Z: float32(c[2]) * emissive,
			}
		}
		return m
	}

	matDefs := []struct {
		sub *mfplSubmesh
		mat scenemodel.Material
	}{
		{mats.paving, mkMat("plaza_paving", pal.pavingHex, 1.0, pal.pavingRough, 0.02, 0)},
		{mats.stone, mkMat("fountain_stone", pal.stoneHex, 1.0, pal.stoneRough, 0.03, 0)},
		{mats.accent, mkMat("fountain_accent", pal.accentHex, 1.0, pal.accentRough, pal.accentMetal, pal.accentEmissive)},
		{mats.water, mkMat("water_surface", pal.waterHex, pal.waterAlpha, pal.waterRough, 0.05, pal.waterEmissive)},
		{mats.bench, mkMat("plaza_bench", pal.benchHex, 1.0, pal.benchRough, 0.05, 0)},
		{mats.metal, mkMat("lamp_metal", pal.metalHex, 1.0, pal.metalRough, pal.metalMetallic, 0)},
		{mats.glow, mkMat("lamp_glow", pal.glowHex, 1.0, 0.16, 0.02, pal.glowEmissive)},
		{mats.foliage, mkMat("planter_foliage", pal.foliageHex, 1.0, pal.foliageRough, 0.02, 0)},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fountain_plaza")
	if err := root.AddChild(node); err != nil {
		return nil, mfplReport{}, fmt.Errorf("gen mesh fountainplaza: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fountain_plaza": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fountain_plaza",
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

	rep := mfplReport{
		Preset:    opts.Preset,
		Finish:    pal.finish,
		Scale:     opts.Scale,
		Benches:   opts.Benches,
		Lamps:     opts.Lamps,
		Water:     opts.Water,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfplCleanVec3(bMin),
		BoundsMax: mfplCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfplWriteGLB(outPath string, opts mfplOptions) (mfplReport, error) {
	built, rep, err := mfplBuild(opts)
	if err != nil {
		return mfplReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfplReport{}, fmt.Errorf("gen mesh fountainplaza: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfplReport{}, fmt.Errorf("gen mesh fountainplaza: mkdir: %w", err)
	}
	if err := mfplWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfplReport{}, fmt.Errorf("gen mesh fountainplaza: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Plaza Base & Paving ---

func mfplBuildPlazaBase(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const (
		plazaR = 5.80
		plazaH = 0.14
	)
	segs := 32
	if opts.Preset == "courtyard" {
		segs = 24
	}

	// Main circular plaza disc grounded at y = 0.
	mfplAddCylinder(mats.paving, mfplVec3{0, 0, 0}, mfplVec3{0, plazaH, 0}, plazaR, plazaR-0.06, segs, true, true)

	// Outer curb ring blocks around the perimeter.
	curbCount := 24
	for i := 0; i < curbCount; i++ {
		if opts.Preset == "ruined" && rng.float64() < 0.22 {
			continue
		}
		a0 := 2.0 * math.Pi * float64(i) / float64(curbCount)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(curbCount)
		am := 0.5 * (a0 + a1)
		arcLen := (a1 - a0) * (plazaR - 0.14) * 0.92
		h := 0.055 + (rng.float64()-0.5)*0.012
		tilt := 0.0
		if opts.Preset == "ruined" {
			tilt = (rng.float64() - 0.5) * 0.14
		}
		cx := math.Cos(am) * (plazaR - 0.16)
		cz := math.Sin(am) * (plazaR - 0.16)
		target := mats.stone
		if opts.Preset == "garden" {
			target = mats.paving
		}
		mfplAddOrientedBox(target, mfplVec3{cx, plazaH + h*0.5, cz}, mfplVec3{0.26, h, arcLen}, am, tilt, 0)
	}

	// Concentric radial cobblestone / mosaic paving bands.
	ringRadii := []float64{2.85, 3.65, 4.45, 5.15}
	for rIdx, rad := range ringRadii {
		count := 16 + rIdx*8
		for i := 0; i < count; i++ {
			a := 2.0*math.Pi*float64(i)/float64(count) + float64(rIdx)*0.12
			stoneW := (2.0 * math.Pi * rad / float64(count)) * 0.80
			stoneD := 0.28 + (rng.float64()-0.5)*0.04
			stoneH := 0.022 + rng.float64()*0.012
			if opts.Preset == "modern" {
				stoneH = 0.012
				stoneD = 0.34
			}
			cx := math.Cos(a) * rad
			cz := math.Sin(a) * rad
			tilt := 0.0
			if opts.Preset == "ruined" {
				if rng.float64() < 0.25 {
					continue
				}
				tilt = (rng.float64() - 0.5) * 0.16
			}
			sub := mats.paving
			if (opts.Preset == "courtyard" || opts.Preset == "fantasy") && (rIdx%2 == 0) {
				sub = mats.accent
				if opts.Preset == "fantasy" && i%2 != 0 {
					sub = mats.stone
				}
			} else if opts.Preset == "european" && i%4 == 0 {
				sub = mats.accent
			}
			mfplAddOrientedBox(sub, mfplVec3{cx, plazaH + stoneH*0.5, cz}, mfplVec3{stoneD, stoneH, stoneW}, a, tilt, 0)
		}
	}

	// Radial divider ribs (8 spokes from inner apron to curb).
	spokes := 8
	for i := 0; i < spokes; i++ {
		if opts.Preset == "ruined" && rng.float64() < 0.3 {
			continue
		}
		a := 2.0 * math.Pi * float64(i) / float64(spokes)
		midR := 4.05
		cx := math.Cos(a) * midR
		cz := math.Sin(a) * midR
		sub := mats.accent
		if opts.Preset == "fantasy" {
			sub = mats.stone
		}
		mfplAddOrientedBox(sub, mfplVec3{cx, plazaH + 0.014, cz}, mfplVec3{2.55, 0.028, 0.14}, a, 0, 0)
	}

	// Four cardinal entrance threshold steps at N/S/E/W.
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		cx := math.Cos(a) * (plazaR + 0.16)
		cz := math.Sin(a) * (plazaR + 0.16)
		mfplAddOrientedBox(mats.stone, mfplVec3{cx, 0.045, cz}, mfplVec3{0.42, 0.09, 1.55}, a, 0, 0)
	}
}

// --- Preset Central Fountains ---

func mfplBuildFountainEuropean(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// 2-step octagonal limestone plinth.
	mfplAddCylinder(mats.stone, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.16, 0}, 2.68, 2.64, 8, false, true)
	mfplAddCylinder(mats.stone, mfplVec3{0, baseY + 0.16, 0}, mfplVec3{0, baseY + 0.30, 0}, 2.38, 2.35, 8, false, true)

	// Octagonal fountain basin floor and hollow molded wall.
	basinFloorY := baseY + 0.30
	basinWallTop := basinFloorY + 0.72
	mfplAddCylinder(mats.stone, mfplVec3{0, basinFloorY, 0}, mfplVec3{0, basinFloorY + 0.08, 0}, 2.15, 2.15, 8, false, true)
	mfplAddHollowPolygonWall(mats.stone, 8, basinFloorY+0.06, basinWallTop, 1.88, 2.14, 0)
	// Molded coping lip on top of basin wall.
	mfplAddHollowPolygonWall(mats.accent, 8, basinWallTop, basinWallTop+0.11, 1.82, 2.24, 0)

	// 3-tier sculpted central water column.
	colBaseY := basinFloorY + 0.08
	profile := [][2]float64{
		{0.58, colBaseY},
		{0.52, colBaseY + 0.28},
		{0.34, colBaseY + 0.55},
		{0.38, colBaseY + 0.95},
		{0.28, colBaseY + 1.15},
		// Tier 1 wide bowl
		{0.62, colBaseY + 1.24},
		{1.14, colBaseY + 1.38},
		{1.18, colBaseY + 1.48},
		{1.06, colBaseY + 1.48},
		{0.32, colBaseY + 1.34},
		// Middle shaft
		{0.26, colBaseY + 1.65},
		{0.22, colBaseY + 1.98},
		// Tier 2 bowl
		{0.72, colBaseY + 2.14},
		{0.75, colBaseY + 2.22},
		{0.65, colBaseY + 2.22},
		{0.22, colBaseY + 2.10},
		// Upper shaft
		{0.18, colBaseY + 2.52},
		// Tier 3 chalice bowl
		{0.40, colBaseY + 2.66},
		{0.42, colBaseY + 2.72},
		{0.34, colBaseY + 2.72},
		{0.14, colBaseY + 2.64},
		// Sculpted pinecone finial
		{0.16, colBaseY + 2.86},
		{0.12, colBaseY + 3.06},
		{0.03, colBaseY + 3.22},
	}
	mfplAddLathe(mats.stone, profile, 18)

	// Decorative carved medallions around the octagonal basin exterior.
	for i := 0; i < 8; i++ {
		a := (float64(i) + 0.5) * math.Pi * 0.25
		r := 2.02
		mfplAddOrientedBox(mats.accent, mfplVec3{math.Cos(a) * r, basinFloorY + 0.42, math.Sin(a) * r}, mfplVec3{0.09, 0.34, 0.52}, a, 0, 0)
	}

	if opts.Water {
		waterY := basinWallTop - 0.10
		mfplAddCylinder(mats.water, mfplVec3{0, waterY - 0.04, 0}, mfplVec3{0, waterY, 0}, 1.87, 1.87, 16, false, true)
		// Pools inside tier bowls.
		mfplAddCylinder(mats.water, mfplVec3{0, colBaseY + 1.41, 0}, mfplVec3{0, colBaseY + 1.45, 0}, 1.05, 1.05, 16, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colBaseY + 2.16, 0}, mfplVec3{0, colBaseY + 2.20, 0}, 0.64, 0.64, 14, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colBaseY + 2.66, 0}, mfplVec3{0, colBaseY + 2.70, 0}, 0.33, 0.33, 12, false, true)

		// 8 arcing perimeter jets spraying inward toward the central column.
		for i := 0; i < 8; i++ {
			a := float64(i)*math.Pi*0.25 + (rng.float64()-0.5)*0.04
			p0 := mfplVec3{math.Cos(a) * 1.76, basinWallTop - 0.02, math.Sin(a) * 1.76}
			p1 := mfplVec3{math.Cos(a) * 0.88, waterY + 0.02, math.Sin(a) * 0.88}
			mfplAddArcTube(mats.water, p0, p1, 0.82+rng.float64()*0.10, 0.028, 10, 6)
		}
		// 6 cascading arcs from Tier 1 bowl down into the basin.
		for i := 0; i < 6; i++ {
			a := float64(i) * math.Pi / 3.0
			p0 := mfplVec3{math.Cos(a) * 1.04, colBaseY + 1.46, math.Sin(a) * 1.04}
			p1 := mfplVec3{math.Cos(a) * 1.48, waterY, math.Sin(a) * 1.48}
			mfplAddArcTube(mats.water, p0, p1, 0.20, 0.024, 8, 6)
		}
		// Central crown plume.
		mfplAddCylinder(mats.water, mfplVec3{0, colBaseY + 3.18, 0}, mfplVec3{0, colBaseY + 3.75, 0}, 0.045, 0.015, 8, false, true)
	}
}

func mfplBuildFountainCourtyard(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// Stepped octagonal travertine base.
	mfplAddCylinder(mats.stone, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.14, 0}, 2.50, 2.46, 8, false, true)

	// 8-pointed Mediterranean tiled star basin.
	basinFloorY := baseY + 0.14
	basinTopY := basinFloorY + 0.66
	mfplAddStarBasinWall(mats.stone, mats.accent, 8, basinFloorY, basinTopY, 1.65, 2.22, 0.22)
	mfplAddCylinder(mats.accent, mfplVec3{0, basinFloorY, 0}, mfplVec3{0, basinFloorY + 0.08, 0}, 1.80, 1.80, 16, false, true)

	// Sculpted marble lotus pedestal & 2 scalloped bowls.
	colY := basinFloorY + 0.08
	profile := [][2]float64{
		{0.46, colY},
		{0.40, colY + 0.32},
		{0.26, colY + 0.72},
		{0.88, colY + 0.96},
		{0.92, colY + 1.06},
		{0.80, colY + 1.06},
		{0.24, colY + 0.92},
		{0.18, colY + 1.48},
		{0.50, colY + 1.68},
		{0.52, colY + 1.75},
		{0.44, colY + 1.75},
		{0.14, colY + 1.65},
		{0.10, colY + 2.02},
		{0.03, colY + 2.18},
	}
	mfplAddLathe(mats.stone, profile, 16)
	// Brass finial spout.
	mfplAddCylinder(mats.metal, mfplVec3{0, colY + 2.05, 0}, mfplVec3{0, colY + 2.34, 0}, 0.055, 0.025, 10, false, true)

	if opts.Water {
		waterY := basinTopY - 0.09
		mfplAddCylinder(mats.water, mfplVec3{0, waterY - 0.04, 0}, mfplVec3{0, waterY, 0}, 1.72, 1.72, 16, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 0.99, 0}, mfplVec3{0, colY + 1.04, 0}, 0.79, 0.79, 14, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 1.69, 0}, mfplVec3{0, colY + 1.73, 0}, 0.43, 0.43, 12, false, true)

		for i := 0; i < 8; i++ {
			a := float64(i)*math.Pi*0.25 + (rng.float64()-0.5)*0.03
			p0 := mfplVec3{math.Cos(a) * 1.88, basinTopY - 0.02, math.Sin(a) * 1.88}
			p1 := mfplVec3{math.Cos(a) * 0.75, waterY + 0.02, math.Sin(a) * 0.75}
			mfplAddArcTube(mats.water, p0, p1, 0.72+rng.float64()*0.08, 0.022, 10, 6)
		}
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 2.32, 0}, mfplVec3{0, colY + 2.75, 0}, 0.035, 0.012, 8, false, true)
	}
}

func mfplBuildFountainModern(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// Sleek flush granite reflecting basin rim.
	mfplAddHollowPolygonWall(mats.stone, 32, baseY, baseY+0.26, 2.02, 2.34, 0)
	mfplAddCylinder(mats.paving, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.08, 0}, 2.04, 2.04, 24, false, true)
	// Brushed steel inner drain grate ring & central hub.
	mfplAddHollowPolygonWall(mats.accent, 24, baseY+0.08, baseY+0.12, 1.86, 2.02, 0)
	mfplAddCylinder(mats.accent, mfplVec3{0, baseY + 0.08, 0}, mfplVec3{0, baseY + 0.18, 0}, 0.44, 0.40, 18, false, true)
	// Recessed LED underwater light ring.
	mfplAddTorus(mats.glow, mfplVec3{0, baseY + 0.15, 0}, 1.32, 0.035, 24, 6)

	// 12 flush stainless-steel dancing water-jet nozzles (4 inner + 8 outer).
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		x, z := math.Cos(a)*0.68, math.Sin(a)*0.68
		mfplAddCylinder(mats.metal, mfplVec3{x, baseY + 0.08, z}, mfplVec3{x, baseY + 0.26, z}, 0.055, 0.038, 8, false, true)
		if opts.Water {
			h := 1.85 + rng.float64()*0.55
			mfplAddCylinder(mats.water, mfplVec3{x, baseY + 0.25, z}, mfplVec3{x, baseY + 0.25 + h, z}, 0.034, 0.018, 8, false, true)
		}
	}
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi * 0.25
		x, z := math.Cos(a)*1.48, math.Sin(a)*1.48
		mfplAddCylinder(mats.metal, mfplVec3{x, baseY + 0.08, z}, mfplVec3{x, baseY + 0.24, z}, 0.050, 0.035, 8, false, true)
		if opts.Water {
			p0 := mfplVec3{x, baseY + 0.24, z}
			p1 := mfplVec3{math.Cos(a) * 0.35, baseY + 0.19, math.Sin(a) * 0.35}
			mfplAddArcTube(mats.water, p0, p1, 1.10+rng.float64()*0.35, 0.025, 10, 6)
		}
	}

	if opts.Water {
		mfplAddCylinder(mats.water, mfplVec3{0, baseY + 0.14, 0}, mfplVec3{0, baseY + 0.19, 0}, 2.01, 2.01, 24, false, true)
		// Central tall vertical jet.
		mfplAddCylinder(mats.water, mfplVec3{0, baseY + 0.18, 0}, mfplVec3{0, baseY + 2.85, 0}, 0.052, 0.022, 10, false, true)
	}
}

func mfplBuildFountainFantasy(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// Stepped circular moonwell dais & runic rim.
	mfplAddCylinder(mats.stone, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.16, 0}, 2.62, 2.54, 24, false, true)
	basinFloorY := baseY + 0.16
	basinTopY := basinFloorY + 0.58
	mfplAddHollowPolygonWall(mats.stone, 24, basinFloorY, basinTopY, 1.92, 2.26, 0)
	mfplAddTorus(mats.accent, mfplVec3{0, basinTopY + 0.03, 0}, 2.09, 0.045, 24, 6)

	// 4 carved elven runic stone arch pillars rising around the moonwell.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rBase := 2.14
		px, pz := math.Cos(a)*rBase, math.Sin(a)*rBase
		// Pillar plinth & tapered shaft curving slightly inward.
		mfplAddCylinder(mats.stone, mfplVec3{px, basinTopY, pz}, mfplVec3{px, basinTopY + 0.32, pz}, 0.30, 0.26, 8, false, true)
		p0 := mfplVec3{px, basinTopY + 0.30, pz}
		p1 := mfplVec3{math.Cos(a) * 1.25, basinTopY + 3.15, math.Sin(a) * 1.25}
		mfplAddArcTube(mats.stone, p0, p1, 0.65, 0.16, 10, 8)
		// Glowing rune band near mid-pillar.
		midX, midZ := math.Cos(a)*1.92, math.Sin(a)*1.92
		mfplAddCylinder(mats.accent, mfplVec3{midX, basinTopY + 1.35, midZ}, mfplVec3{midX, basinTopY + 1.55, midZ}, 0.19, 0.19, 8, false, true)
	}

	// Floating faceted arcane crystal finial hovering above the center.
	crystalY := basinTopY + 2.15
	mfplAddCylinder(mats.accent, mfplVec3{0, crystalY - 0.58, 0}, mfplVec3{0, crystalY, 0}, 0.02, 0.34, 6, false, true)
	mfplAddCylinder(mats.accent, mfplVec3{0, crystalY, 0}, mfplVec3{0, crystalY + 0.72, 0}, 0.34, 0.02, 6, false, true)
	// Glowing halo ring around crystal.
	mfplAddTorus(mats.glow, mfplVec3{0, crystalY + 0.05, 0}, 0.64, 0.032, 20, 6)

	if opts.Water {
		waterY := basinTopY - 0.06
		mfplAddCylinder(mats.water, mfplVec3{0, waterY - 0.04, 0}, mfplVec3{0, waterY, 0}, 1.91, 1.91, 24, false, true)
		// 4 luminous magic water arcs rising toward the floating crystal.
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + (rng.float64()-0.5)*0.05
			p0 := mfplVec3{math.Cos(a) * 1.48, waterY, math.Sin(a) * 1.48}
			p1 := mfplVec3{math.Cos(a+0.4) * 0.22, crystalY - 0.45, math.Sin(a+0.4) * 0.22}
			mfplAddArcTube(mats.water, p0, p1, 0.45, 0.032, 10, 6)
		}
	}
}

func mfplBuildFountainGarden(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// Circular brick-and-stone stepped botanical basin.
	mfplAddCylinder(mats.paving, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.14, 0}, 2.42, 2.38, 24, false, true)
	basinFloorY := baseY + 0.14
	basinTopY := basinFloorY + 0.62
	mfplAddHollowPolygonWall(mats.stone, 24, basinFloorY, basinTopY, 1.78, 2.08, 0)
	mfplAddTorus(mats.stone, mfplVec3{0, basinTopY + 0.04, 0}, 1.93, 0.08, 24, 8)

	// Cast-bronze tiered lily-pad fountain column (accent material = verdigris bronze).
	colY := basinFloorY + 0.06
	profile := [][2]float64{
		{0.44, colY},
		{0.34, colY + 0.45},
		{0.24, colY + 0.90},
		// Lower bronze bowl
		{0.96, colY + 1.12},
		{1.00, colY + 1.18},
		{0.90, colY + 1.18},
		{0.22, colY + 1.04},
		// Middle bronze bowl
		{0.18, colY + 1.56},
		{0.62, colY + 1.72},
		{0.64, colY + 1.78},
		{0.56, colY + 1.78},
		{0.16, colY + 1.66},
		// Upper floral bud finial
		{0.14, colY + 2.05},
		{0.22, colY + 2.24},
		{0.04, colY + 2.52},
	}
	mfplAddLathe(mats.accent, profile, 16)

	if opts.Water {
		waterY := basinTopY - 0.08
		mfplAddCylinder(mats.water, mfplVec3{0, waterY - 0.04, 0}, mfplVec3{0, waterY, 0}, 1.77, 1.77, 20, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 1.12, 0}, mfplVec3{0, colY + 1.16, 0}, 0.89, 0.89, 14, false, true)
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 1.72, 0}, mfplVec3{0, colY + 1.76, 0}, 0.55, 0.55, 12, false, true)

		for i := 0; i < 6; i++ {
			a := float64(i)*math.Pi/3.0 + (rng.float64()-0.5)*0.05
			p0 := mfplVec3{math.Cos(a) * 0.92, colY + 1.16, math.Sin(a) * 0.92}
			p1 := mfplVec3{math.Cos(a) * 1.42, waterY, math.Sin(a) * 1.42}
			mfplAddArcTube(mats.water, p0, p1, 0.24, 0.024, 8, 6)
		}
		mfplAddCylinder(mats.water, mfplVec3{0, colY + 2.48, 0}, mfplVec3{0, colY + 2.95, 0}, 0.036, 0.014, 8, false, true)
	}
}

func mfplBuildFountainRuined(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const baseY = 0.14
	// Cracked stepped octagonal base.
	mfplAddCylinder(mats.stone, mfplVec3{0, baseY, 0}, mfplVec3{0, baseY + 0.14, 0}, 2.46, 2.40, 8, false, true)
	basinFloorY := baseY + 0.14
	basinTopY := basinFloorY + 0.68

	// Broken octagonal basin wall: skip 2 breached segments and add fallen rubble blocks.
	for i := 0; i < 8; i++ {
		if i == 2 || i == 6 {
			continue
		}
		a0 := 2.0 * math.Pi * float64(i) / 8.0
		a1 := 2.0 * math.Pi * float64(i+1) / 8.0
		am := 0.5 * (a0 + a1)
		segH := 0.68
		if i == 1 || i == 5 {
			segH = 0.42
		}
		cx := math.Cos(am) * 1.98
		cz := math.Sin(am) * 1.98
		segLen := 2.0 * 2.04 * math.Sin(math.Pi/8.0)
		mfplAddOrientedBox(mats.stone, mfplVec3{cx, basinFloorY + segH*0.5, cz}, mfplVec3{0.28, segH, segLen}, am, (rng.float64()-0.5)*0.08, 0)
	}

	// Truncated broken central pedestal.
	mfplAddCylinder(mats.stone, mfplVec3{0, basinFloorY, 0}, mfplVec3{0, basinFloorY + 1.15, 0}, 0.52, 0.34, 10, false, true)
	// Toppled upper bowl resting tilted inside the basin.
	mfplAddOrientedBox(mats.accent, mfplVec3{0.78, basinFloorY + 0.24, 0.42}, mfplVec3{0.85, 0.22, 0.85}, 0.5, 0.32, 0.18)

	// Scattered masonry rubble blocks & overgrown moss tufts.
	for i := 0; i < 10; i++ {
		a := rng.float64() * 2.0 * math.Pi
		r := 1.1 + rng.float64()*1.8
		sx := 0.22 + rng.float64()*0.28
		sy := 0.14 + rng.float64()*0.18
		sz := 0.20 + rng.float64()*0.26
		y := baseY + sy*0.5
		if r < 1.85 {
			y = basinFloorY + sy*0.5
		}
		mfplAddOrientedBox(mats.stone, mfplVec3{math.Cos(a) * r, y, math.Sin(a) * r}, mfplVec3{sx, sy, sz}, rng.float64()*math.Pi, (rng.float64()-0.5)*0.25, 0)
	}
	for i := 0; i < 8; i++ {
		a := float64(i)*math.Pi*0.25 + rng.float64()*0.25
		r := 1.82 + rng.float64()*0.45
		mfplAddSphere(mats.foliage, math.Cos(a)*r, basinFloorY+0.26, math.Sin(a)*r, 0.28+rng.float64()*0.14, 0.16+rng.float64()*0.08, 0.26+rng.float64()*0.14, 8, 5)
	}

	if opts.Water {
		// Shallow stagnant rainwater puddle in the dry cracked basin (no arcing jets).
		mfplAddCylinder(mats.water, mfplVec3{0, basinFloorY + 0.01, 0}, mfplVec3{0, basinFloorY + 0.05, 0}, 1.48, 1.48, 14, false, true)
	}
	_ = basinTopY
}

// --- Perimeter Curved Benches ---

func mfplBuildBenches(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	if opts.Benches <= 0 {
		return
	}
	const (
		baseY     = 0.14
		benchR    = 4.25
		arcSpan   = 0.44 // radians (~25 deg)
		seatH     = 0.46
		seatDepth = 0.52
	)
	for i := 0; i < opts.Benches; i++ {
		centerAngle := 2.0*math.Pi*float64(i)/float64(opts.Benches) + math.Pi/float64(max(opts.Benches, 1))
		tilt := 0.0
		if opts.Preset == "ruined" {
			tilt = (rng.float64() - 0.5) * 0.10
		}
		segs := 5
		for s := 0; s < segs; s++ {
			t0 := -0.5 + float64(s)/float64(segs)
			t1 := -0.5 + float64(s+1)/float64(segs)
			am := centerAngle + 0.5*(t0+t1)*arcSpan
			segLen := (arcSpan / float64(segs)) * benchR * 1.04
			cx := math.Cos(am) * benchR
			cz := math.Sin(am) * benchR

			// Seat slab or slats.
			if opts.Preset == "modern" || opts.Preset == "garden" {
				for slat := -1; slat <= 1; slat++ {
					sr := benchR + float64(slat)*0.15
					mfplAddOrientedBox(mats.bench, mfplVec3{math.Cos(am) * sr, baseY + seatH, math.Sin(am) * sr}, mfplVec3{0.11, 0.05, segLen}, am, tilt, 0)
				}
			} else {
				mfplAddOrientedBox(mats.bench, mfplVec3{cx, baseY + seatH, cz}, mfplVec3{seatDepth, 0.09, segLen}, am, tilt, 0)
			}

			// Curved backrest for european, garden, and fantasy benches.
			if opts.Preset == "european" || opts.Preset == "garden" || opts.Preset == "fantasy" {
				br := benchR + seatDepth*0.42
				backMat := mats.bench
				if opts.Preset == "garden" {
					backMat = mats.metal
				}
				mfplAddOrientedBox(backMat, mfplVec3{math.Cos(am) * br, baseY + seatH + 0.28, math.Sin(am) * br}, mfplVec3{0.07, 0.44, segLen * 0.96}, am, tilt, 0)
			}
		}

		// Two supporting bench legs/pedestals at the arc ends.
		for _, side := range []float64{-0.40, 0.40} {
			la := centerAngle + side*arcSpan
			lx := math.Cos(la) * benchR
			lz := math.Sin(la) * benchR
			legMat := mats.stone
			if opts.Preset == "modern" || opts.Preset == "garden" {
				legMat = mats.metal
			}
			mfplAddOrientedBox(legMat, mfplVec3{lx, baseY + seatH*0.5, lz}, mfplVec3{seatDepth * 0.85, seatH, 0.14}, la, tilt, 0)
		}
	}
}

// --- Perimeter Lamp Posts ---

func mfplBuildLamps(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	if opts.Lamps <= 0 {
		return
	}
	const (
		baseY = 0.14
		lampR = 4.92
	)
	for i := 0; i < opts.Lamps; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(opts.Lamps)
		lx := math.Cos(a) * lampR
		lz := math.Sin(a) * lampR

		switch opts.Preset {
		case "modern":
			// Minimalist LED bollard.
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY, lz}, mfplVec3{lx, baseY + 0.88, lz}, 0.11, 0.10, 12, false, true)
			mfplAddCylinder(mats.glow, mfplVec3{lx, baseY + 0.88, lz}, mfplVec3{lx, baseY + 1.04, lz}, 0.095, 0.095, 12, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 1.04, lz}, mfplVec3{lx, baseY + 1.12, lz}, 0.105, 0.095, 12, false, true)
		case "fantasy":
			// Elven stone-and-iron lantern pylon with floating crystal orb.
			mfplAddCylinder(mats.stone, mfplVec3{lx, baseY, lz}, mfplVec3{lx, baseY + 0.55, lz}, 0.22, 0.16, 6, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 0.55, lz}, mfplVec3{lx, baseY + 2.75, lz}, 0.09, 0.06, 6, false, true)
			mfplAddTorus(mats.metal, mfplVec3{lx, baseY + 2.85, lz}, 0.20, 0.025, 12, 6)
			mfplAddSphere(mats.glow, lx, baseY+3.02, lz, 0.15, 0.22, 0.15, 10, 6)
		case "ruined":
			// Tilted weathered iron lamp post.
			tiltX := (rng.float64() - 0.5) * 0.65
			tiltZ := (rng.float64() - 0.5) * 0.65
			top := mfplVec3{lx + tiltX, baseY + 2.85, lz + tiltZ}
			mfplAddCylinder(mats.stone, mfplVec3{lx, baseY, lz}, mfplVec3{lx, baseY + 0.28, lz}, 0.20, 0.16, 8, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 0.26, lz}, top, 0.085, 0.055, 8, false, true)
			// Dim or broken lantern cap.
			mfplAddCylinder(mats.metal, top, mfplAdd(top, mfplVec3{0, 0.24, 0}), 0.16, 0.04, 6, false, true)
			if i%2 == 0 {
				mfplAddCylinder(mats.glow, mfplAdd(top, mfplVec3{0, -0.22, 0}), top, 0.10, 0.13, 6, false, true)
			}
		default:
			// Victorian / heritage wrought-iron plaza lamp post (european, courtyard, garden).
			mfplAddCylinder(mats.stone, mfplVec3{lx, baseY, lz}, mfplVec3{lx, baseY + 0.32, lz}, 0.24, 0.19, 8, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 0.32, lz}, mfplVec3{lx, baseY + 0.95, lz}, 0.13, 0.09, 10, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 0.95, lz}, mfplVec3{lx, baseY + 2.85, lz}, 0.075, 0.055, 10, false, true)
			// Decorative collar and cross-bar.
			mfplAddTorus(mats.metal, mfplVec3{lx, baseY + 2.65, lz}, 0.11, 0.025, 10, 6)
			mfplAddOrientedBox(mats.metal, mfplVec3{lx, baseY + 2.62, lz}, mfplVec3{0.04, 0.04, 0.44}, a, 0, 0)
			// Hexagonal glowing lantern glass & peaked finial cap.
			mfplAddCylinder(mats.glow, mfplVec3{lx, baseY + 2.85, lz}, mfplVec3{lx, baseY + 3.24, lz}, 0.12, 0.18, 6, false, true)
			mfplAddCylinder(mats.metal, mfplVec3{lx, baseY + 3.24, lz}, mfplVec3{lx, baseY + 3.48, lz}, 0.22, 0.03, 6, false, true)
		}
	}
}

// --- Corner Planter Urns & Foliage ---

func mfplBuildPlanters(opts mfplOptions, rng *mfplRNG, mats *mfplMats) {
	const (
		baseY    = 0.14
		planterR = 3.40
	)
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(a) * planterR
		pz := math.Sin(a) * planterR

		switch opts.Preset {
		case "courtyard":
			// Tall terracotta urn with trimmed Mediterranean cypress cone.
			mfplAddCylinder(mats.accent, mfplVec3{px, baseY, pz}, mfplVec3{px, baseY + 0.58, pz}, 0.24, 0.34, 12, false, true)
			mfplAddTorus(mats.accent, mfplVec3{px, baseY + 0.58, pz}, 0.34, 0.045, 12, 6)
			mfplAddCylinder(mats.foliage, mfplVec3{px, baseY + 0.58, pz}, mfplVec3{px, baseY + 2.15 + rng.float64()*0.25, pz}, 0.34, 0.04, 10, false, true)
		case "modern":
			// Low square granite planter with ornamental grass tufts.
			mfplAddOrientedBox(mats.stone, mfplVec3{px, baseY + 0.24, pz}, mfplVec3{0.68, 0.48, 0.68}, a, 0, 0)
			for g := 0; g < 5; g++ {
				ga := float64(g)*2.0*math.Pi/5.0 + rng.float64()*0.3
				gx := px + math.Cos(ga)*0.16
				gz := pz + math.Sin(ga)*0.16
				mfplAddCylinder(mats.foliage, mfplVec3{gx, baseY + 0.46, gz}, mfplVec3{gx + math.Cos(ga)*0.10, baseY + 1.05 + rng.float64()*0.18, gz + math.Sin(ga)*0.10}, 0.05, 0.01, 6, false, true)
			}
		case "garden":
			// Wide botanical planter with sculpted rose-bush cluster.
			mfplAddCylinder(mats.stone, mfplVec3{px, baseY, pz}, mfplVec3{px, baseY + 0.42, pz}, 0.42, 0.48, 12, false, true)
			mfplAddSphere(mats.foliage, px, baseY+0.68, pz, 0.48, 0.36, 0.48, 10, 6)
			for b := 0; b < 4; b++ {
				ba := float64(b)*math.Pi*0.5 + rng.float64()*0.4
				mfplAddSphere(mats.paving, px+math.Cos(ba)*0.26, baseY+0.84+rng.float64()*0.10, pz+math.Sin(ba)*0.26, 0.09, 0.09, 0.09, 6, 4)
			}
		case "fantasy":
			// Carved moonstone urn with glowing crystal fern cluster.
			mfplAddCylinder(mats.stone, mfplVec3{px, baseY, pz}, mfplVec3{px, baseY + 0.50, pz}, 0.26, 0.36, 8, false, true)
			mfplAddSphere(mats.foliage, px, baseY+0.72, pz, 0.36, 0.30, 0.36, 8, 5)
			mfplAddCylinder(mats.accent, mfplVec3{px, baseY + 0.78, pz}, mfplVec3{px, baseY + 1.25, pz}, 0.07, 0.01, 6, false, true)
		case "ruined":
			// Cracked mossy stone urn (one toppled).
			if i == 1 {
				mfplAddOrientedBox(mats.stone, mfplVec3{px, baseY + 0.22, pz}, mfplVec3{0.54, 0.42, 0.42}, a+0.4, 0.35, 0.1)
			} else {
				mfplAddCylinder(mats.stone, mfplVec3{px, baseY, pz}, mfplVec3{px, baseY + 0.46, pz}, 0.26, 0.32, 8, false, true)
				mfplAddSphere(mats.foliage, px, baseY+0.56, pz, 0.32, 0.20, 0.32, 8, 5)
			}
		default: // european
			// Classical stone urn on plinth with rounded boxwood topiary.
			mfplAddOrientedBox(mats.stone, mfplVec3{px, baseY + 0.12, pz}, mfplVec3{0.58, 0.24, 0.58}, a, 0, 0)
			mfplAddCylinder(mats.stone, mfplVec3{px, baseY + 0.24, pz}, mfplVec3{px, baseY + 0.64, pz}, 0.22, 0.34, 12, false, true)
			mfplAddSphere(mats.foliage, px, baseY+0.92, pz, 0.38, 0.42, 0.38, 10, 6)
		}
	}
}

// --- Geometry Primitives ---

func mfplAddOrientedBox(sub *mfplSubmesh, center, size mfplVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(v mfplVec3) mfplVec3 {
		// Roll (Z), then Pitch (X), then Yaw (Y).
		x1 := v.x*cr - v.y*sr
		y1 := v.x*sr + v.y*cr
		z1 := v.z

		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1

		x3 := x2*cy - z2*sy
		z3 := x2*sy + z2*cy
		return mfplAdd(center, mfplVec3{x3, y2, z3})
	}

	c := [8]mfplVec3{
		rot(mfplVec3{-hx, -hy, -hz}),
		rot(mfplVec3{hx, -hy, -hz}),
		rot(mfplVec3{hx, hy, -hz}),
		rot(mfplVec3{-hx, hy, -hz}),
		rot(mfplVec3{-hx, -hy, hz}),
		rot(mfplVec3{hx, -hy, hz}),
		rot(mfplVec3{hx, hy, hz}),
		rot(mfplVec3{-hx, hy, hz}),
	}
	sub.addQuadFlat(c[0], c[3], c[2], c[1], size.x, size.y) // -Z
	sub.addQuadFlat(c[4], c[5], c[6], c[7], size.x, size.y) // +Z
	sub.addQuadFlat(c[0], c[4], c[7], c[3], size.z, size.y) // -X
	sub.addQuadFlat(c[1], c[2], c[6], c[5], size.z, size.y) // +X
	sub.addQuadFlat(c[3], c[7], c[6], c[2], size.x, size.z) // +Y
	sub.addQuadFlat(c[0], c[1], c[5], c[4], size.x, size.z) // -Y
}

func mfplAddCylinder(sub *mfplSubmesh, p0, p1 mfplVec3, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mfplSub(p1, p0)
	length := math.Sqrt(mfplDot(axis, axis))
	if length <= 1e-9 {
		return
	}
	up := mfplMul(axis, 1.0/length)
	ref := mfplVec3{1, 0, 0}
	if math.Abs(mfplDot(up, ref)) > 0.9 {
		ref = mfplVec3{0, 0, 1}
	}
	right := mfplNormalize(mfplCross(up, ref))
	fwd := mfplCross(right, up)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		a := 2.0 * math.Pi * t
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mfplAdd(mfplMul(right, ca), mfplMul(fwd, sa))
		nrm := mfplNormalize(mfplAdd(radDir, mfplMul(up, slope)))
		v0 := mfplAdd(p0, mfplMul(radDir, r0))
		v1 := mfplAdd(p1, mfplMul(radDir, r1))
		ring0[i] = sub.addVertex(v0, nrm, t, 0)
		ring1[i] = sub.addVertex(v1, nrm, t, length)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring1[i+1], ring0[i+1])
		sub.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	if capBot && r0 > 1e-6 {
		nBot := mfplMul(up, -1)
		cIdx := sub.addVertex(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			radDir := mfplAdd(mfplMul(right, ca), mfplMul(fwd, sa))
			capRing[i] = sub.addVertex(mfplAdd(p0, mfplMul(radDir, r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := sub.addVertex(p1, up, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			radDir := mfplAdd(mfplMul(right, ca), mfplMul(fwd, sa))
			capRing[i] = sub.addVertex(mfplAdd(p1, mfplMul(radDir, r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
}

func mfplAddHollowPolygonWall(sub *mfplSubmesh, sides int, y0, y1, rIn, rOut, angleOffset float64) {
	if sides < 3 {
		sides = 3
	}
	for i := 0; i < sides; i++ {
		a0 := angleOffset + 2.0*math.Pi*float64(i)/float64(sides)
		a1 := angleOffset + 2.0*math.Pi*float64(i+1)/float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := mfplVec3{c0 * rOut, y0, s0 * rOut}
		o10 := mfplVec3{c1 * rOut, y0, s1 * rOut}
		o11 := mfplVec3{c1 * rOut, y1, s1 * rOut}
		o01 := mfplVec3{c0 * rOut, y1, s0 * rOut}

		i00 := mfplVec3{c0 * rIn, y0, s0 * rIn}
		i10 := mfplVec3{c1 * rIn, y0, s1 * rIn}
		i11 := mfplVec3{c1 * rIn, y1, s1 * rIn}
		i01 := mfplVec3{c0 * rIn, y1, s0 * rIn}

		// Outer face, inner face, top coping face.
		sub.addQuadFlat(o00, o01, o11, o10, 1, y1-y0)
		sub.addQuadFlat(i00, i10, i11, i01, 1, y1-y0)
		sub.addQuadFlat(i01, i11, o11, o01, 1, rOut-rIn)
	}
}

func mfplAddStarBasinWall(stone, accent *mfplSubmesh, points int, y0, y1, rInner, rOuter, thickness float64) {
	n := points * 2
	for i := 0; i < n; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(n)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(n)
		r0 := rOuter
		r1 := rInner
		if i%2 == 1 {
			r0, r1 = rInner, rOuter
		}
		o00 := mfplVec3{math.Cos(a0) * r0, y0, math.Sin(a0) * r0}
		o10 := mfplVec3{math.Cos(a1) * r1, y0, math.Sin(a1) * r1}
		o11 := mfplVec3{math.Cos(a1) * r1, y1, math.Sin(a1) * r1}
		o01 := mfplVec3{math.Cos(a0) * r0, y1, math.Sin(a0) * r0}

		ri0 := r0 - thickness
		ri1 := r1 - thickness
		i00 := mfplVec3{math.Cos(a0) * ri0, y0, math.Sin(a0) * ri0}
		i10 := mfplVec3{math.Cos(a1) * ri1, y0, math.Sin(a1) * ri1}
		i11 := mfplVec3{math.Cos(a1) * ri1, y1, math.Sin(a1) * ri1}
		i01 := mfplVec3{math.Cos(a0) * ri0, y1, math.Sin(a0) * ri0}

		stone.addQuadFlat(o00, o01, o11, o10, 1, y1-y0)
		accent.addQuadFlat(i00, i10, i11, i01, 1, y1-y0)
		accent.addQuadFlat(i01, i11, o11, o01, 1, thickness)
	}
}

func mfplAddLathe(sub *mfplSubmesh, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		} else if j == len(profile)-1 {
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal in (r, y) plane: (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Sqrt(nr*nr + ny*ny)
		if nl > 1e-9 {
			nr /= nl
			ny /= nl
		} else {
			nr, ny = 1, 0
		}

		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			a := 2.0 * math.Pi * t
			ca, sa := math.Cos(a), math.Sin(a)
			pos := mfplVec3{ca * r, y, sa * r}
			nrm := mfplVec3{ca * nr, ny, sa * nr}
			ring[i] = sub.addVertex(pos, nrm, t, y)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			sub.addTri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
			sub.addTri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
		}
	}
}

func mfplAddTorus(sub *mfplSubmesh, center mfplVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			pos := mfplVec3{center.x + r*ct, center.y + minorR*sp, center.z + r*st}
			nrm := mfplVec3{cp * ct, sp, cp * st}
			ring[j] = sub.addVertex(pos, nrm, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			sub.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
		}
	}
}

func mfplAddSphere(sub *mfplSubmesh, cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	rings := make([][]uint32, stacks+1)
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := math.Pi * (v - 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ring := make([]uint32, slices+1)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			pos := mfplVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			ring[i] = sub.addVertex(pos, mfplVec3{nx / math.Max(rx, 1e-4), ny / math.Max(ry, 1e-4), nz / math.Max(rz, 1e-4)}, u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			sub.addTri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
			sub.addTri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
		}
	}
}

func mfplAddArcTube(sub *mfplSubmesh, p0, p1 mfplVec3, arcHeight, radius float64, steps, radialSegs int) {
	if steps < 2 {
		steps = 2
	}
	pts := make([]mfplVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := p0.x + (p1.x-p0.x)*t
		y := p0.y + (p1.y-p0.y)*t + 4.0*arcHeight*t*(1.0-t)
		z := p0.z + (p1.z-p0.z)*t
		pts[i] = mfplVec3{x, y, z}
	}
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		r0 := radius * (1.0 - 0.25*t0)
		r1 := radius * (1.0 - 0.25*t1)
		mfplAddCylinder(sub, pts[i], pts[i+1], r0, r1, radialSegs, i == 0, i == steps-1)
	}
}

// --- Deterministic PRNG & Utilities ---

type mfplRNG struct {
	state uint64
}

func mfplNewRNG(seed int64) *mfplRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfplRNG{state: s}
}

func (r *mfplRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfplRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mfplCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfplCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfplCleanZero(v[0]), mfplCleanZero(v[1]), mfplCleanZero(v[2])}
}

func mfplMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mfplSRGBToLinear(float64(r) / 255.0),
		mfplSRGBToLinear(float64(g) / 255.0),
		mfplSRGBToLinear(float64(b) / 255.0),
	}
}

func mfplSRGBToLinear(c float64) float64 {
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

func mfplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfountainplaza-*.tmp")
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
