package meshru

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshrunestoneCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshrunestone",
	Summary: "Generate procedural RPG waystone, Nordic runestone, shattered arcane pillar, Celtic druid stone, obsidian stele, and shrine GLBs, fast-travel waystones and ley-line monoliths, and Celtic, runic and forest menhirs (standing stones)",
	Define:  mrnsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"waystone-beacon", "waystone"}, {"leyline", "leyline"}, {"celtic-marker", "celtic"}},
	Command: mwysCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"celtic-menhir", "celtic"}, {"runic-menhir", "runic"}, {"forest", "forest"}},
	Command: mmnhCommand,
})

type mrnsOptions struct {
	Preset    string
	Scale     float64
	Glow      bool
	RuneColor string
	Moss      bool
	Finish    string
	Seed      int64
}

type mrnsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	RuneColor string     `json:"runeColor"`
	Moss      bool       `json:"moss"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrnsResult struct {
	clikit.Result
	mrnsReport
}

func mrnsDefaultOptions() mrnsOptions {
	return mrnsOptions{
		Preset:    "nordic",
		Scale:     1.0,
		Glow:      true,
		RuneColor: "cyan",
		Moss:      true,
		Finish:    "granite",
		Seed:      1,
	}
}

func mrnsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mrnsDefaultOptions()
	var (
		outPath   string
		preset    string
		scale     float64
		glow      bool
		runeColor string
		moss      bool
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "runestone `style`: nordic, waystone, shattered, celtic, obsidian, or shrine; kiln gen mesh monolith and kiln gen mesh obelisk make other standing stones")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "include emissive carved rune channels, arcane core, and shrine flames")
	fs.StringVar(&runeColor, "rune-color", defaults.RuneColor, "emissive rune `color`: cyan, gold, crimson, emerald, or violet")
	fs.BoolVar(&moss, "moss", defaults.Moss, "include mossy caps and base accents")
	fs.StringVar(&finish, "finish", defaults.Finish, "stone surface `finish`: granite, mossy, obsidian, sandstone, or marble")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering, boulders, and glyph variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh runestone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh runestone needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mrnsValidPreset(preset) {
			return clikit.Usagef("-style must be nordic, waystone, shattered, celtic, obsidian, or shrine, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		runeColor = strings.ToLower(strings.TrimSpace(runeColor))
		if !mrnsValidRuneColor(runeColor) {
			return clikit.Usagef("-rune-color must be cyan, gold, crimson, emerald, or violet, got %q", runeColor)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mrnsValidFinish(finish) {
			return clikit.Usagef("-finish must be granite, mossy, obsidian, sandstone, or marble, got %q", finish)
		}

		opts := mrnsOptions{
			Preset:    preset,
			Scale:     scale,
			Glow:      glow,
			RuneColor: runeColor,
			Moss:      moss,
			Finish:    finish,
			Seed:      seed,
		}

		rep, err := mrnsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrnsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrunestone"},
			mrnsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, rune=%s, glow=%t, moss=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.RuneColor, rep.Glow, rep.Moss, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrnsValidPreset(p string) bool {
	switch p {
	case "nordic", "waystone", "shattered", "celtic", "obsidian", "shrine":
		return true
	default:
		return false
	}
}

func mrnsValidRuneColor(c string) bool {
	switch c {
	case "cyan", "gold", "crimson", "emerald", "violet":
		return true
	default:
		return false
	}
}

func mrnsValidFinish(f string) bool {
	switch f {
	case "granite", "mossy", "obsidian", "sandstone", "marble":
		return true
	default:
		return false
	}
}

type mrnsFinishSpec struct {
	stoneRGB  [3]float64
	stoneRgh  float32
	stoneMet  float32
	grooveRGB [3]float64
	grooveRgh float32
	baseRGB   [3]float64
	baseRgh   float32
	baseMet   float32
}

func mrnsFinishPalette(finish string) mrnsFinishSpec {
	switch finish {
	case "mossy":
		return mrnsFinishSpec{
			stoneRGB:  mrnsSRGB3(0.42, 0.45, 0.41),
			stoneRgh:  0.88,
			stoneMet:  0.02,
			grooveRGB: mrnsSRGB3(0.14, 0.17, 0.14),
			grooveRgh: 0.94,
			baseRGB:   mrnsSRGB3(0.32, 0.35, 0.31),
			baseRgh:   0.92,
			baseMet:   0.02,
		}
	case "obsidian":
		return mrnsFinishSpec{
			stoneRGB:  mrnsSRGB3(0.11, 0.11, 0.14),
			stoneRgh:  0.22,
			stoneMet:  0.18,
			grooveRGB: mrnsSRGB3(0.05, 0.04, 0.07),
			grooveRgh: 0.48,
			baseRGB:   mrnsSRGB3(0.16, 0.16, 0.19),
			baseRgh:   0.52,
			baseMet:   0.10,
		}
	case "sandstone":
		return mrnsFinishSpec{
			stoneRGB:  mrnsSRGB3(0.73, 0.61, 0.45),
			stoneRgh:  0.86,
			stoneMet:  0.02,
			grooveRGB: mrnsSRGB3(0.36, 0.28, 0.19),
			grooveRgh: 0.94,
			baseRGB:   mrnsSRGB3(0.58, 0.48, 0.35),
			baseRgh:   0.90,
			baseMet:   0.02,
		}
	case "marble":
		return mrnsFinishSpec{
			stoneRGB:  mrnsSRGB3(0.84, 0.83, 0.80),
			stoneRgh:  0.34,
			stoneMet:  0.04,
			grooveRGB: mrnsSRGB3(0.42, 0.43, 0.44),
			grooveRgh: 0.68,
			baseRGB:   mrnsSRGB3(0.68, 0.67, 0.65),
			baseRgh:   0.46,
			baseMet:   0.04,
		}
	default: // granite
		return mrnsFinishSpec{
			stoneRGB:  mrnsSRGB3(0.50, 0.51, 0.53),
			stoneRgh:  0.80,
			stoneMet:  0.04,
			grooveRGB: mrnsSRGB3(0.18, 0.19, 0.21),
			grooveRgh: 0.92,
			baseRGB:   mrnsSRGB3(0.38, 0.39, 0.40),
			baseRgh:   0.88,
			baseMet:   0.03,
		}
	}
}

func mrnsRunePalette(color string) [3]float64 {
	switch color {
	case "gold":
		return mrnsSRGB3(1.00, 0.78, 0.24)
	case "crimson":
		return mrnsSRGB3(0.98, 0.18, 0.22)
	case "emerald":
		return mrnsSRGB3(0.18, 0.94, 0.50)
	case "violet":
		return mrnsSRGB3(0.70, 0.32, 1.00)
	default: // cyan
		return mrnsSRGB3(0.20, 0.86, 1.00)
	}
}

type mrnsBuilders struct {
	stone  *mrnsSubmesh
	groove *mrnsSubmesh
	rune   *mrnsSubmesh
	moss   *mrnsSubmesh
	base   *mrnsSubmesh
}

func mrnsBuild(opts mrnsOptions) (*scenemodel.Built, mrnsReport, error) {
	if !mrnsValidPreset(opts.Preset) {
		return nil, mrnsReport{}, fmt.Errorf("gen mesh runestone: invalid style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mrnsReport{}, fmt.Errorf("gen mesh runestone: invalid scale %v", opts.Scale)
	}
	if !mrnsValidRuneColor(opts.RuneColor) {
		return nil, mrnsReport{}, fmt.Errorf("gen mesh runestone: invalid rune color %q", opts.RuneColor)
	}
	if !mrnsValidFinish(opts.Finish) {
		return nil, mrnsReport{}, fmt.Errorf("gen mesh runestone: invalid finish %q", opts.Finish)
	}

	b := &mrnsBuilders{
		stone:  &mrnsSubmesh{},
		groove: &mrnsSubmesh{},
		rune:   &mrnsSubmesh{},
		moss:   &mrnsSubmesh{},
		base:   &mrnsSubmesh{},
	}
	rng := mrnsNewRNG(opts.Seed)

	switch opts.Preset {
	case "nordic":
		mrnsBuildNordic(b, opts, rng)
	case "waystone":
		mrnsBuildWaystone(b, opts, rng)
	case "shattered":
		mrnsBuildShattered(b, opts, rng)
	case "celtic":
		mrnsBuildCeltic(b, opts, rng)
	case "obsidian":
		mrnsBuildObsidian(b, opts, rng)
	case "shrine":
		mrnsBuildShrine(b, opts, rng)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	allSubs := []*mrnsSubmesh{b.stone, b.groove, b.rune, b.moss, b.base}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		shiftY := -minY
		sc := float32(opts.Scale)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].X *= sc
				s.positions[i].Y = (s.positions[i].Y + float32(shiftY)) * sc
				s.positions[i].Z *= sc
			}
		}
	}

	fin := mrnsFinishPalette(opts.Finish)
	runeRGB := mrnsRunePalette(opts.RuneColor)
	mossRGB := mrnsSRGB3(0.24, 0.44, 0.18)

	stoneMat := scenemodel.Material{
		Name:      "runestone_stone",
		BaseColor: math3d.Vec4{X: float32(fin.stoneRGB[0]), Y: float32(fin.stoneRGB[1]), Z: float32(fin.stoneRGB[2]), W: 1},
		Roughness: fin.stoneRgh,
		Metallic:  fin.stoneMet,
	}
	grooveMat := scenemodel.Material{
		Name:      "runestone_groove",
		BaseColor: math3d.Vec4{X: float32(fin.grooveRGB[0]), Y: float32(fin.grooveRGB[1]), Z: float32(fin.grooveRGB[2]), W: 1},
		Roughness: fin.grooveRgh,
		Metallic:  0.02,
	}
	runeMat := scenemodel.Material{
		Name:      "runestone_rune",
		BaseColor: math3d.Vec4{X: float32(runeRGB[0]), Y: float32(runeRGB[1]), Z: float32(runeRGB[2]), W: 1},
		Emissive: math3d.Vec3{
			X: float32(runeRGB[0]) * 2.4,
			Y: float32(runeRGB[1]) * 2.4,
			Z: float32(runeRGB[2]) * 2.4,
		},
		Roughness: 0.20,
		Metallic:  0.10,
	}
	mossMat := scenemodel.Material{
		Name:      "runestone_moss",
		BaseColor: math3d.Vec4{X: float32(mossRGB[0]), Y: float32(mossRGB[1]), Z: float32(mossRGB[2]), W: 1},
		Roughness: 0.94,
		Metallic:  0.0,
	}
	baseMat := scenemodel.Material{
		Name:      "runestone_base",
		BaseColor: math3d.Vec4{X: float32(fin.baseRGB[0]), Y: float32(fin.baseRGB[1]), Z: float32(fin.baseRGB[2]), W: 1},
		Roughness: fin.baseRgh,
		Metallic:  fin.baseMet,
	}

	type mrnsSlot struct {
		sub *mrnsSubmesh
		mat scenemodel.Material
	}
	slots := []mrnsSlot{
		{b.stone, stoneMat},
		{b.groove, grooveMat},
		{b.rune, runeMat},
		{b.moss, mossMat},
		{b.base, baseMat},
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
	node := scene3d.NewNode("runestone")
	if err := root.AddChild(node); err != nil {
		return nil, mrnsReport{}, fmt.Errorf("gen mesh runestone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"runestone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "runestone",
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

	rep := mrnsReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Glow:      opts.Glow,
		RuneColor: opts.RuneColor,
		Moss:      opts.Moss,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrnsCleanVec3(bMin),
		BoundsMax: mrnsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrnsWriteGLB(outPath string, opts mrnsOptions) (mrnsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrnsReport{}, errors.New("gen mesh runestone: output path is required")
	}

	built, rep, err := mrnsBuild(opts)
	if err != nil {
		return mrnsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrnsReport{}, fmt.Errorf("gen mesh runestone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrnsReport{}, fmt.Errorf("gen mesh runestone: mkdir: %w", err)
	}
	if err := mrnsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrnsReport{}, fmt.Errorf("gen mesh runestone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mrnsBuildNordic constructs a tall tapered weathered standing runestone with a
// chiseled knotwork border, carved Elder Futhark glyphs, moss patches, and a
// boulder ring base.
func mrnsBuildNordic(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Grounded earthen/stone base plinth.
	mrnsAddTaperedPrism(b.base, 0, 0, 0.0, 0.16, 0.82, 0.68, 0.72, 0.58, 8, math.Pi/8, 0.03, rng)

	// Ring of 8 faceted boulders anchored around the base.
	boulderCount := 8
	for i := 0; i < boulderCount; i++ {
		ang := (float64(i)/float64(boulderCount))*2*math.Pi + (rng.float64()-0.5)*0.22
		dist := 0.74 + rng.float64()*0.18
		bx := math.Cos(ang) * dist
		bz := math.Sin(ang) * dist * 0.85
		rx := 0.18 + rng.float64()*0.12
		ry := 0.12 + rng.float64()*0.09
		rz := 0.16 + rng.float64()*0.11
		mrnsAddRock(b.base, bx, ry*0.65, bz, rx, ry, rz, rng)
		if opts.Moss && i%2 == 0 {
			mrnsAddMossCap(b.moss, bx, ry*1.22, bz, rx*0.82, rz*0.82, 0.055, rng)
		}
	}

	// Tall tapered standing slab with chamfered 8-point cross-section.
	levels := []struct {
		y, w, d, shiftX float64
	}{
		{0.12, 0.52, 0.24, 0.00},
		{0.65, 0.50, 0.23, 0.01},
		{1.35, 0.46, 0.21, -0.01},
		{2.05, 0.40, 0.19, 0.01},
		{2.55, 0.30, 0.16, 0.02},
		{2.82, 0.14, 0.10, 0.03},
	}
	rings := make([][][3]float64, len(levels))
	for li, lv := range levels {
		chamferX := lv.w * 0.76
		chamferZ := lv.d * 0.72
		pts := [][2]float64{
			{chamferX, lv.d},
			{-chamferX, lv.d},
			{-lv.w, chamferZ},
			{-lv.w, -chamferZ},
			{-chamferX, -lv.d},
			{chamferX, -lv.d},
			{lv.w, -chamferZ},
			{lv.w, chamferZ},
		}
		ring := make([][3]float64, len(pts))
		for pi, pt := range pts {
			jx := (rng.float64() - 0.5) * 0.022
			jz := (rng.float64() - 0.5) * 0.014
			jy := (rng.float64() - 0.5) * 0.018
			if li == 0 {
				jy = 0
			}
			ring[pi] = [3]float64{pt[0] + lv.shiftX + jx, lv.y + jy, pt[1] + jz}
		}
		rings[li] = ring
	}
	mrnsAddLofted(b.stone, rings, true, true)

	// Chiseled knotwork border and Elder Futhark runes on front (+Z) and back (-Z).
	for _, side := range []float64{1, -1} {
		faceZ := side * 0.215
		norm := [3]float64{0, 0, side}
		right := [3]float64{side, 0, 0}
		up := [3]float64{0, 1, 0}

		// Left and right border rails + geometric knotwork chevrons.
		for _, sx := range []float64{-0.27, 0.27} {
			mrnsAddRuneStroke(b.groove, b.rune, false, [3]float64{sx, 1.38, faceZ}, right, up, norm, 0, -0.88, 0, 0.84, 0.032, 0.018)
		}
		// Bottom and top arch border bars.
		mrnsAddRuneStroke(b.groove, b.rune, false, [3]float64{0, 0.50, faceZ}, right, up, norm, -0.27, 0, 0.27, 0, 0.032, 0.018)
		mrnsAddRuneStroke(b.groove, b.rune, false, [3]float64{0, 2.22, faceZ}, right, up, norm, -0.27, 0, 0.0, 0.22, 0.032, 0.018)
		mrnsAddRuneStroke(b.groove, b.rune, false, [3]float64{0, 2.22, faceZ}, right, up, norm, 0.27, 0, 0.0, 0.22, 0.032, 0.018)

		// Column of 5 carved Elder Futhark glyphs.
		for gi := 0; gi < 5; gi++ {
			gy := 0.74 + float64(gi)*0.33
			// Taper face Z slightly with height.
			zLocal := side * (0.23 - 0.025*(gy/2.8))
			glyphID := int(rng.nextUint64() % uint64(len(mrnsFutharkGlyphs)))
			mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, gy, zLocal}, right, up, norm, glyphID, 0.22)
		}
	}

	// Moss patches on upper shoulder and base seam.
	if opts.Moss {
		mrnsAddMossCap(b.moss, -0.22, 2.52, 0.02, 0.16, 0.14, 0.05, rng)
		mrnsAddMossCap(b.moss, 0.18, 2.66, -0.02, 0.14, 0.12, 0.045, rng)
		mrnsAddMossCap(b.moss, 0.34, 0.18, 0.24, 0.24, 0.18, 0.05, rng)
	}
}

// mrnsBuildWaystone constructs an RPG fast-travel checkpoint monolith with a
// stepped stone dais, vertical glowing energy veins, and a floating crown cap.
func mrnsBuildWaystone(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Three-tier stepped octagonal stone dais grounded on y = 0.
	mrnsAddTaperedPrism(b.base, 0, 0, 0.00, 0.14, 1.38, 1.38, 1.32, 1.32, 8, math.Pi/8, 0.012, rng)
	mrnsAddTaperedPrism(b.base, 0, 0, 0.14, 0.28, 1.08, 1.08, 1.03, 1.03, 8, math.Pi/8, 0.010, rng)
	mrnsAddTaperedPrism(b.base, 0, 0, 0.28, 0.42, 0.80, 0.80, 0.74, 0.74, 8, math.Pi/8, 0.008, rng)

	// Four corner waypoint bollard stones.
	for i := 0; i < 4; i++ {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		cx := math.Cos(ang) * 1.08
		cz := math.Sin(ang) * 1.08
		mrnsAddTaperedPrism(b.base, cx, cz, 0.14, 0.56, 0.12, 0.12, 0.09, 0.09, 6, ang, 0.008, rng)
		mrnsAddTaperedPrism(b.stone, cx, cz, 0.56, 0.68, 0.09, 0.09, 0.02, 0.02, 6, ang, 0.004, rng)
		if opts.Moss && i%2 == 1 {
			mrnsAddMossCap(b.moss, cx, 0.16, cz, 0.18, 0.18, 0.04, rng)
		}
	}

	// Main lower monolith shaft rising from the dais.
	mrnsAddTaperedPrism(b.stone, 0, 0, 0.42, 1.98, 0.46, 0.46, 0.32, 0.32, 8, math.Pi/8, 0.010, rng)
	// Carved collar ring near the hover break.
	mrnsAddTaperedPrism(b.groove, 0, 0, 1.88, 1.96, 0.35, 0.35, 0.33, 0.33, 8, math.Pi/8, 0.004, rng)

	// Floating crown cap levitating cleanly above the shaft.
	mrnsAddTaperedPrism(b.stone, 0, 0, 2.26, 2.46, 0.16, 0.16, 0.32, 0.32, 8, math.Pi/8, 0.006, rng)
	mrnsAddTaperedPrism(b.stone, 0, 0, 2.46, 2.95, 0.32, 0.32, 0.03, 0.03, 8, math.Pi/8, 0.006, rng)

	// Glowing arcane crystal core suspended in the hover gap.
	if opts.Glow {
		mrnsAddCrystal(b.rune, 0, 2.11, 0, 0.13, 0.26, 6, 0, 0, 0)
	} else {
		mrnsAddCrystal(b.groove, 0, 2.11, 0, 0.11, 0.22, 6, 0, 0, 0)
	}

	// Vertical energy veins & waypoint glyphs on all 4 cardinal faces.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2
		nx, nz := math.Sin(ang), math.Cos(ang)
		rx, rz := math.Cos(ang), -math.Sin(ang)
		norm := [3]float64{nx, 0, nz}
		right := [3]float64{rx, 0, rz}
		up := [3]float64{0, 1, 0}

		// Recessed vertical vein channel + glowing energy vein.
		for seg := 0; seg < 4; seg++ {
			y0 := 0.56 + float64(seg)*0.32
			y1 := y0 + 0.26
			tMid := ((y0+y1)*0.5 - 0.42) / (1.98 - 0.42)
			rFace := (0.46*(1-tMid) + 0.32*tMid) * 0.93
			pos := [3]float64{nx * rFace, (y0 + y1) * 0.5, nz * rFace}
			mrnsAddRuneStroke(b.groove, b.rune, opts.Glow, pos, right, up, norm, 0, -0.13, 0, 0.13, 0.044, 0.022)
		}
		// Diamond waypoint sigil near mid-shaft.
		sigilPos := [3]float64{nx * 0.37, 1.24, nz * 0.37}
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, sigilPos, right, up, norm, 5, 0.24)
	}

	// Moss accents tucked into dais step seams.
	if opts.Moss {
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi/2 + 0.35
			mrnsAddMossCap(b.moss, math.Cos(ang)*0.96, 0.29, math.Sin(ang)*0.96, 0.22, 0.16, 0.045, rng)
		}
	}
}

// mrnsBuildShattered constructs a fractured arcane monolith whose upper stone
// segments levitate around a glowing central crystal core.
func mrnsBuildShattered(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Cracked circular base dais.
	mrnsAddTaperedPrism(b.base, 0, 0, 0.0, 0.24, 1.05, 1.05, 0.92, 0.92, 10, 0.15, 0.03, rng)

	// Scattered broken stone rubble chunks grounded on y = 0.
	for i := 0; i < 7; i++ {
		ang := float64(i)*2*math.Pi/7 + (rng.float64()-0.5)*0.3
		dist := 0.85 + rng.float64()*0.38
		rx := 0.12 + rng.float64()*0.10
		ry := 0.08 + rng.float64()*0.08
		rz := 0.11 + rng.float64()*0.09
		mrnsAddRock(b.base, math.Cos(ang)*dist, ry*0.6, math.Sin(ang)*dist, rx, ry, rz, rng)
	}

	// Fractured lower monolith stump with slanted top break.
	mrnsAddTaperedPrism(b.stone, 0, 0, 0.20, 0.92, 0.48, 0.44, 0.38, 0.34, 6, 0.2, 0.04, rng)

	// Central glowing arcane crystal core hovering cleanly above the stump.
	if opts.Glow {
		mrnsAddCrystal(b.rune, 0, 1.48, 0, 0.20, 0.62, 6, 0.05, 0.3, -0.04)
		// Three small orbiting crystal shards.
		for i := 0; i < 3; i++ {
			ang := float64(i)*2*math.Pi/3 + 0.4
			cx := math.Cos(ang) * 0.44
			cz := math.Sin(ang) * 0.44
			cy := 1.44 + float64(i%2)*0.16
			mrnsAddCrystal(b.rune, cx, cy, cz, 0.065, 0.22, 5, 0.18, ang, -0.15)
		}
	} else {
		mrnsAddCrystal(b.groove, 0, 1.48, 0, 0.18, 0.56, 6, 0.05, 0.3, -0.04)
	}

	// Four levitating fractured monolith segments arranged around and above the core.
	shards := []struct {
		cx, cy, cz float64
		sx, sy, sz float64
		rx, ry, rz float64
	}{
		{-0.36, 1.38, 0.22, 0.30, 0.52, 0.26, 0.12, 0.42, 0.18},
		{0.38, 1.56, -0.18, 0.28, 0.48, 0.24, -0.14, -0.55, -0.16},
		{-0.06, 2.18, -0.04, 0.38, 0.54, 0.32, 0.08, 0.25, -0.10},
		{0.05, 2.84, 0.03, 0.24, 0.42, 0.22, -0.06, -0.18, 0.07},
	}
	for i, sh := range shards {
		mrnsAddBoxRot(b.stone, sh.cx, sh.cy, sh.cz, sh.sx, sh.sy, sh.sz, sh.rx, sh.ry, sh.rz)
		// Carve a rune glyph on the outer front face of each floating shard.
		norm := [3]float64{0, 0, 1}
		right := [3]float64{1, 0, 0}
		up := [3]float64{0, 1, 0}
		facePos := [3]float64{sh.cx, sh.cy, sh.cz + sh.sz*0.52}
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, facePos, right, up, norm, (i*2+1)%len(mrnsFutharkGlyphs), 0.18)
	}

	// Lower stump rune glyphs.
	mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, 0.58, 0.39}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0, 0.22)
	mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, 0.58, -0.39}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, -1}, 3, 0.22)

	if opts.Moss {
		mrnsAddMossCap(b.moss, -0.26, 0.90, 0.12, 0.22, 0.18, 0.05, rng)
		mrnsAddMossCap(b.moss, 0.58, 0.24, 0.44, 0.26, 0.22, 0.05, rng)
		mrnsAddMossCap(b.moss, -0.62, 0.22, -0.36, 0.24, 0.20, 0.045, rng)
	}
}

// mrnsBuildCeltic constructs a weathered mossy Celtic ring-cross / Ogham druid
// standing stone flanked by two smaller leaning guard stones.
func mrnsBuildCeltic(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Low mossy stone-circle mound base.
	mrnsAddTaperedPrism(b.base, 0, 0, 0.0, 0.18, 1.32, 0.88, 1.18, 0.76, 12, 0, 0.025, rng)

	// Central tapered standing cross shaft.
	mrnsAddTaperedPrism(b.stone, 0, 0, 0.14, 2.52, 0.34, 0.20, 0.24, 0.15, 6, 0, 0.016, rng)

	// Horizontal crossbeam arms at y = 1.92.
	mrnsAddBoxRot(b.stone, 0, 1.92, 0, 1.16, 0.28, 0.24, 0, 0, 0)

	// Segmented carved Celtic halo ring intersecting the cross arms.
	ringSegs := 16
	ringR := 0.46
	ringCenterY := 1.92
	for i := 0; i < ringSegs; i++ {
		a0 := (float64(i) + 0.5) / float64(ringSegs) * 2 * math.Pi
		cx := math.Cos(a0) * ringR
		cy := ringCenterY + math.Sin(a0)*ringR
		segLen := (2 * math.Pi * ringR / float64(ringSegs)) * 1.12
		mrnsAddBoxRot(b.stone, cx, cy, 0, segLen, 0.11, 0.17, 0, 0, a0+math.Pi/2)
	}

	// Central carved boss and Ogham notch runes along the shaft.
	for _, side := range []float64{1, -1} {
		norm := [3]float64{0, 0, side}
		right := [3]float64{side, 0, 0}
		up := [3]float64{0, 1, 0}
		// Central cross sigil.
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, 1.92, side * 0.13}, right, up, norm, 7, 0.22)
		// Vertical Ogham stem line + horizontal notches.
		mrnsAddRuneStroke(b.groove, b.rune, opts.Glow, [3]float64{0, 1.02, side * 0.18}, right, up, norm, 0, -0.62, 0, 0.54, 0.028, 0.018)
		for ni := 0; ni < 7; ni++ {
			ny := 0.52 + float64(ni)*0.16
			dir := 1.0
			if ni%2 == 1 {
				dir = -1.0
			}
			mrnsAddRuneStroke(b.groove, b.rune, opts.Glow, [3]float64{0, ny, side * 0.18}, right, up, norm, 0, 0, dir*0.14, 0.02, 0.024, 0.018)
		}
	}

	// Two smaller flanking leaning guard stones.
	guards := []struct {
		x, z, h, tiltZ float64
		glyph          int
	}{
		{-0.88, 0.12, 1.28, 0.11, 2},
		{0.92, -0.08, 1.14, -0.13, 4},
	}
	for _, g := range guards {
		mrnsAddBoxRot(b.stone, g.x, g.h*0.5+0.12, g.z, 0.34, g.h, 0.22, 0.04, 0.15, g.tiltZ)
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{g.x, g.h*0.58 + 0.10, g.z + 0.12}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, g.glyph, 0.18)
		if opts.Moss {
			mrnsAddMossCap(b.moss, g.x, g.h+0.12, g.z, 0.18, 0.13, 0.05, rng)
		}
	}

	// Lush moss caps on cross arms, halo crown, and base mound.
	if opts.Moss {
		mrnsAddMossCap(b.moss, 0, 2.48, 0, 0.24, 0.16, 0.055, rng)
		mrnsAddMossCap(b.moss, -0.44, 2.06, 0, 0.18, 0.13, 0.045, rng)
		mrnsAddMossCap(b.moss, 0.44, 2.06, 0, 0.18, 0.13, 0.045, rng)
		mrnsAddMossCap(b.moss, 0.36, 0.20, 0.42, 0.34, 0.22, 0.055, rng)
		mrnsAddMossCap(b.moss, -0.42, 0.19, -0.34, 0.30, 0.20, 0.05, rng)
	}
}

// mrnsBuildObsidian constructs a razor-sharp faceted volcanic obsidian ritual
// stele flanked by angled shards and glowing arcane chevrons.
func mrnsBuildObsidian(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Sharp hexagonal volcanic basalt ritual plinth.
	mrnsAddTaperedPrism(b.base, 0, 0, 0.00, 0.20, 1.12, 1.12, 0.94, 0.94, 6, 0, 0.015, rng)
	mrnsAddTaperedPrism(b.base, 0, 0, 0.20, 0.36, 0.78, 0.78, 0.64, 0.64, 6, math.Pi/6, 0.012, rng)

	// Tall needle-sharp faceted central obsidian stele.
	mrnsAddTaperedPrism(b.stone, 0, 0, 0.32, 2.25, 0.44, 0.34, 0.24, 0.20, 6, 0, 0.012, rng)
	mrnsAddTaperedPrism(b.stone, 0, 0, 2.25, 3.08, 0.24, 0.20, 0.015, 0.015, 6, 0, 0.006, rng)

	// Four angled volcanic shard fins erupting from the ritual plinth.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		dist := 0.54
		sx := math.Cos(ang) * dist
		sz := math.Sin(ang) * dist
		h := 0.95 + float64(i%2)*0.32
		mrnsAddBoxRot(b.stone, sx, 0.28+h*0.42, sz, 0.16, h, 0.14, math.Sin(ang)*0.22, ang, -math.Cos(ang)*0.22)
	}

	// Incised vertical arcane rune columns and angular sigil chevrons.
	for _, side := range []float64{1, -1} {
		norm := [3]float64{0, 0, side}
		right := [3]float64{side, 0, 0}
		up := [3]float64{0, 1, 0}

		// Stacked glowing chevrons framing the central spine.
		for ci := 0; ci < 3; ci++ {
			cy := 0.74 + float64(ci)*0.48
			zFace := side * (0.31 - 0.055*float64(ci))
			mrnsAddRuneStroke(b.groove, b.rune, opts.Glow, [3]float64{0, cy, zFace}, right, up, norm, -0.16, -0.10, 0, 0.12, 0.032, 0.020)
			mrnsAddRuneStroke(b.groove, b.rune, opts.Glow, [3]float64{0, cy, zFace}, right, up, norm, 0.16, -0.10, 0, 0.12, 0.032, 0.020)
		}
		// Central arcane runes between chevrons.
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, 1.00, side * 0.29}, right, up, norm, 6, 0.22)
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, 1.48, side * 0.26}, right, up, norm, 8, 0.20)
	}

	// Sparse moss clinging to lower base joints when enabled.
	if opts.Moss {
		mrnsAddMossCap(b.moss, 0.48, 0.21, 0.36, 0.22, 0.18, 0.04, rng)
		mrnsAddMossCap(b.moss, -0.52, 0.21, -0.28, 0.20, 0.16, 0.04, rng)
	}
}

// mrnsBuildShrine constructs a runestone alcove with carved arch stones,
// central runestone tablet, stone offering bowl, and wax candles.
func mrnsBuildShrine(b *mrnsBuilders, opts mrnsOptions, rng *mrnsRNG) {
	// Stone alcove platform + front step grounded on y = 0.
	mrnsAddBoxRot(b.base, 0, 0.11, 0.0, 2.20, 0.22, 1.60, 0, 0, 0)
	mrnsAddBoxRot(b.base, 0, 0.055, 0.94, 1.32, 0.11, 0.32, 0, 0, 0)

	// Carved arch pillars flanking the alcove.
	for _, sx := range []float64{-0.78, 0.78} {
		mrnsAddBoxRot(b.base, sx, 0.30, -0.18, 0.42, 0.16, 0.44, 0, 0, 0)
		mrnsAddTaperedPrism(b.stone, sx, -0.18, 0.38, 1.72, 0.18, 0.18, 0.16, 0.16, 8, math.Pi/8, 0.008, rng)
		mrnsAddBoxRot(b.base, sx, 1.78, -0.18, 0.40, 0.12, 0.42, 0, 0, 0)
	}

	// Segmented voussoir stone arch spanning the pillars.
	archSegs := 9
	archR := 0.78
	archCenterY := 1.84
	for i := 0; i < archSegs; i++ {
		t := (float64(i) + 0.5) / float64(archSegs)
		ang := math.Pi * (1.0 - t)
		cx := math.Cos(ang) * archR
		cy := archCenterY + math.Sin(ang)*archR
		segW := 0.30
		segH := 0.26
		if i == archSegs/2 {
			// Prominent keystone at the crown.
			segH = 0.34
			segW = 0.32
		}
		mrnsAddBoxRot(b.stone, cx, cy, -0.18, segW, segH, 0.36, 0, 0, ang-math.Pi/2)
	}

	// Central carved runestone tablet standing inside the alcove.
	mrnsAddTaperedPrism(b.stone, 0, -0.18, 0.22, 1.96, 0.44, 0.18, 0.32, 0.14, 6, 0, 0.012, rng)
	// Carved runes on front face of the shrine tablet.
	for gi := 0; gi < 4; gi++ {
		gy := 0.62 + float64(gi)*0.32
		mrnsAddRuneGlyph(b.groove, b.rune, opts.Glow, [3]float64{0, gy, -0.01}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, (gi*2)%len(mrnsFutharkGlyphs), 0.21)
	}

	// Stone offering bowl on a low pedestal in front of the runestone.
	bowlZ := 0.46
	mrnsAddTaperedPrism(b.base, 0, bowlZ, 0.22, 0.56, 0.20, 0.20, 0.14, 0.14, 8, math.Pi/8, 0.006, rng)
	mrnsAddTaperedPrism(b.stone, 0, bowlZ, 0.56, 0.72, 0.14, 0.14, 0.32, 0.32, 10, 0, 0.005, rng)
	// Recessed offering basin interior.
	mrnsAddTaperedPrism(b.groove, 0, bowlZ, 0.68, 0.73, 0.24, 0.24, 0.26, 0.26, 10, 0, 0.003, rng)
	if opts.Glow {
		// Small glowing offering ember/crystal inside the bowl.
		mrnsAddCrystal(b.rune, 0, 0.78, bowlZ, 0.075, 0.15, 6, 0.1, 0.2, 0)
	}

	// Wax candles on the alcove ledges and beside the offering bowl.
	candles := []struct {
		x, y, z, h, r float64
	}{
		{-0.54, 0.22, 0.36, 0.24, 0.042},
		{-0.44, 0.22, 0.48, 0.16, 0.036},
		{0.52, 0.22, 0.38, 0.22, 0.040},
		{0.42, 0.22, 0.50, 0.14, 0.034},
		{-0.78, 0.38, 0.10, 0.18, 0.038},
		{0.78, 0.38, 0.10, 0.20, 0.038},
	}
	for _, c := range candles {
		mrnsAddTaperedPrism(b.base, c.x, c.z, c.y, c.y+c.h, c.r, c.r, c.r*0.92, c.r*0.92, 8, 0, 0.002, rng)
		if opts.Glow {
			mrnsAddCrystal(b.rune, c.x, c.y+c.h+0.045, c.z, c.r*0.55, 0.09, 5, 0, 0, 0)
		} else {
			mrnsAddBoxRot(b.groove, c.x, c.y+c.h+0.02, c.z, 0.012, 0.04, 0.012, 0, 0, 0)
		}
	}

	// Moss draping over the arch crown and platform edges.
	if opts.Moss {
		mrnsAddMossCap(b.moss, -0.32, 2.66, -0.18, 0.28, 0.22, 0.055, rng)
		mrnsAddMossCap(b.moss, 0.28, 2.68, -0.18, 0.26, 0.20, 0.05, rng)
		mrnsAddMossCap(b.moss, -0.92, 0.24, 0.56, 0.26, 0.22, 0.045, rng)
		mrnsAddMossCap(b.moss, 0.94, 0.24, -0.52, 0.24, 0.22, 0.045, rng)
	}
}

// -----------------------------------------------------------------------------
// Rune glyph stroke tables & carving helpers
// -----------------------------------------------------------------------------

type mrnsStroke struct {
	x0, y0, x1, y1 float64
}

// mrnsFutharkGlyphs defines Elder Futhark inspired runes in normalized [-0.5, 0.5] coordinates.
var mrnsFutharkGlyphs = [][]mrnsStroke{
	// Fehu
	{{-0.22, -0.50, -0.22, 0.50}, {-0.22, 0.15, 0.28, 0.50}, {-0.22, -0.12, 0.26, 0.22}},
	// Ansuz
	{{-0.22, -0.50, -0.22, 0.50}, {-0.22, 0.45, 0.28, 0.15}, {-0.22, 0.12, 0.28, -0.18}},
	// Algiz
	{{0.0, -0.50, 0.0, 0.50}, {0.0, 0.06, -0.32, 0.48}, {0.0, 0.06, 0.32, 0.48}},
	// Tiwaz
	{{0.0, -0.50, 0.0, 0.50}, {0.0, 0.50, -0.32, 0.12}, {0.0, 0.50, 0.32, 0.12}},
	// Raidho
	{{-0.24, -0.50, -0.24, 0.50}, {-0.24, 0.50, 0.24, 0.20}, {0.24, 0.20, -0.24, -0.05}, {-0.24, -0.05, 0.26, -0.50}},
	// Othala
	{{0.0, 0.50, -0.30, 0.12}, {0.0, 0.50, 0.30, 0.12}, {-0.30, 0.12, 0.26, -0.48}, {0.30, 0.12, -0.26, -0.48}},
	// Sowilo
	{{0.24, 0.50, -0.24, 0.08}, {-0.24, 0.08, 0.24, -0.08}, {0.24, -0.08, -0.24, -0.50}},
	// Dagaz
	{{-0.28, -0.45, -0.28, 0.45}, {0.28, -0.45, 0.28, 0.45}, {-0.28, 0.45, 0.28, -0.45}, {-0.28, -0.45, 0.28, 0.45}},
	// Eihwaz
	{{0.0, -0.50, 0.0, 0.50}, {0.0, 0.50, 0.28, 0.24}, {0.0, -0.50, -0.28, -0.24}},
}

func mrnsAddRuneGlyph(groove, runeSub *mrnsSubmesh, glow bool, origin, right, up, norm [3]float64, glyphIdx int, size float64) {
	strokes := mrnsFutharkGlyphs[glyphIdx%len(mrnsFutharkGlyphs)]
	strokeW := size * 0.14
	depth := 0.018
	for _, st := range strokes {
		mrnsAddRuneStroke(groove, runeSub, glow, origin, right, up, norm,
			st.x0*size, st.y0*size, st.x1*size, st.y1*size, strokeW, depth)
	}
}

func mrnsAddRuneStroke(groove, runeSub *mrnsSubmesh, glow bool, origin, right, up, norm [3]float64, x0, y0, x1, y1, width, depth float64) {
	dx, dy := x1-x0, y1-y0
	length := math.Hypot(dx, dy)
	if length < 1e-5 {
		return
	}
	mx := (x0 + x1) * 0.5
	my := (y0 + y1) * 0.5
	ux, uy := dx/length, dy/length
	px, py := -uy, ux

	// Build local orthonormal basis aligned with the stroke on the stone face.
	dir := [3]float64{
		right[0]*ux + up[0]*uy,
		right[1]*ux + up[1]*uy,
		right[2]*ux + up[2]*uy,
	}
	perp := [3]float64{
		right[0]*px + up[0]*py,
		right[1]*px + up[1]*py,
		right[2]*px + up[2]*py,
	}
	center := [3]float64{
		origin[0] + right[0]*mx + up[0]*my + norm[0]*(depth*0.35),
		origin[1] + right[1]*mx + up[1]*my + norm[1]*(depth*0.35),
		origin[2] + right[2]*mx + up[2]*my + norm[2]*(depth*0.35),
	}

	// Dark carved groove backing.
	mrnsAddOrientedBox(groove, center, dir, perp, norm, length+width*0.4, width*1.45, depth)

	// Emissive glowing rune inlay nestled in the center of the groove.
	if glow {
		glowCenter := [3]float64{
			center[0] + norm[0]*(depth*0.42),
			center[1] + norm[1]*(depth*0.42),
			center[2] + norm[2]*(depth*0.42),
		}
		mrnsAddOrientedBox(runeSub, glowCenter, dir, perp, norm, length, width*0.72, depth*0.65)
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives & submesh accumulator
// -----------------------------------------------------------------------------

type mrnsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrnsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrnsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrnsSubmesh) addTriFlat(a, b, c [3]float64, ua, ub, uc [2]float64) {
	abx, aby, abz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	acx, acy, acz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	if nx*nx+ny*ny+nz*nz < 1e-16 {
		return
	}
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, ua[0], ua[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, ub[0], ub[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uc[0], uc[1])
	m.indices = append(m.indices, ia, ib, ic)
}

func (m *mrnsSubmesh) addQuadFlat(a, b, c, d [3]float64) {
	m.addTriFlat(a, b, c, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1})
	m.addTriFlat(a, c, d, [2]float64{0, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func mrnsAddOrientedBox(sub *mrnsSubmesh, center, ax, ay, az [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ix, iy, iz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*ix*hx + ay[0]*iy*hy + az[0]*iz*hz,
			center[1] + ax[1]*ix*hx + ay[1]*iy*hy + az[1]*iz*hz,
			center[2] + ax[2]*ix*hx + ay[2]*iy*hy + az[2]*iz*hz,
		}
	}
	v000 := pt(-1, -1, -1)
	v100 := pt(1, -1, -1)
	v110 := pt(1, 1, -1)
	v010 := pt(-1, 1, -1)
	v001 := pt(-1, -1, 1)
	v101 := pt(1, -1, 1)
	v111 := pt(1, 1, 1)
	v011 := pt(-1, 1, 1)

	// Outward CCW faces assuming right-handed (ax, ay, az).
	sub.addQuadFlat(v001, v101, v111, v011) // +Z
	sub.addQuadFlat(v100, v000, v010, v110) // -Z
	sub.addQuadFlat(v101, v100, v110, v111) // +X
	sub.addQuadFlat(v000, v001, v011, v010) // -X
	sub.addQuadFlat(v011, v111, v110, v010) // +Y
	sub.addQuadFlat(v000, v100, v101, v001) // -Y
}

func mrnsAddBoxRot(sub *mrnsSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	ax := mrnsRotateEuler([3]float64{1, 0, 0}, rx, ry, rz)
	ay := mrnsRotateEuler([3]float64{0, 1, 0}, rx, ry, rz)
	az := mrnsRotateEuler([3]float64{0, 0, 1}, rx, ry, rz)
	mrnsAddOrientedBox(sub, [3]float64{cx, cy, cz}, ax, ay, az, sx, sy, sz)
}

func mrnsAddTaperedPrism(sub *mrnsSubmesh, cx, cz, y0, y1, rx0, rz0, rx1, rz1 float64, sides int, rotY, jitter float64, rng *mrnsRNG) {
	if sides < 3 {
		sides = 3
	}
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + float64(i)/float64(sides)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		j0 := 1.0 + (rng.float64()-0.5)*2*jitter
		j1 := 1.0 + (rng.float64()-0.5)*2*jitter
		bot[i] = [3]float64{cx + ca*rx0*j0, y0, cz + sa*rz0*j0}
		top[i] = [3]float64{cx + ca*rx1*j1, y1, cz + sa*rz1*j1}
	}
	mrnsAddLofted(sub, [][][3]float64{bot, top}, true, true)
}

func mrnsAddLofted(sub *mrnsSubmesh, rings [][][3]float64, capTop, capBot bool) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}

	// Ensure consistent outward winding for rings ordered CCW in XZ (viewed from +Y).
	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		for i := 0; i < n; i++ {
			next := (i + 1) % n
			// In right-handed Y-up, angle increasing from +X toward +Z goes clockwise from +Y,
			// so outward normal is obtained with (r0[i], r1[i], r1[next], r0[next]).
			sub.addQuadFlat(r0[i], r1[i], r1[next], r0[next])
		}
	}

	if capTop {
		top := rings[len(rings)-1]
		center := mrnsRingCenter(top)
		for i := 0; i < n; i++ {
			next := (i + 1) % n
			sub.addTriFlat(center, top[next], top[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capBot {
		bot := rings[0]
		center := mrnsRingCenter(bot)
		for i := 0; i < n; i++ {
			next := (i + 1) % n
			sub.addTriFlat(center, bot[i], bot[next], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

func mrnsRingCenter(ring [][3]float64) [3]float64 {
	var c [3]float64
	for _, p := range ring {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1.0 / float64(len(ring))
	return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
}

// mrnsAddRock builds a faceted low-poly boulder centered at (cx, cy, cz).
func mrnsAddRock(sub *mrnsSubmesh, cx, cy, cz, rx, ry, rz float64, rng *mrnsRNG) {
	latBands := 3
	lonSegs := 7
	rings := make([][][3]float64, latBands)
	for bi := 0; bi < latBands; bi++ {
		t := float64(bi+1) / float64(latBands+1)
		phi := (t - 0.5) * math.Pi
		cosP := math.Cos(phi)
		sinP := math.Sin(phi)
		ring := make([][3]float64, lonSegs)
		for si := 0; si < lonSegs; si++ {
			theta := float64(si) / float64(lonSegs) * 2 * math.Pi
			jitter := 0.80 + rng.float64()*0.38
			px := cx + math.Cos(theta)*cosP*rx*jitter
			py := cy + sinP*ry*jitter
			if sinP < 0 {
				// Flatten underside slightly so boulders sit naturally on the ground.
				py = cy + sinP*ry*0.68
			}
			pz := cz + math.Sin(theta)*cosP*rz*jitter
			ring[si] = [3]float64{px, py, pz}
		}
		rings[bi] = ring
	}
	mrnsAddLofted(sub, rings, true, true)
}

// mrnsAddMossCap builds a faceted moss cushion draped on a stone surface.
func mrnsAddMossCap(sub *mrnsSubmesh, cx, y, cz, rx, rz, thickness float64, rng *mrnsRNG) {
	sides := 7
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		j := 0.82 + rng.float64()*0.36
		bot[i] = [3]float64{cx + ca*rx*j, y - thickness*0.35, cz + sa*rz*j}
		top[i] = [3]float64{cx + ca*rx*0.62*j, y + thickness*0.75, cz + sa*rz*0.62*j}
	}
	mrnsAddLofted(sub, [][][3]float64{bot, top}, true, true)
}

// mrnsAddCrystal builds a double-terminated faceted arcane crystal.
func mrnsAddCrystal(sub *mrnsSubmesh, cx, cy, cz, r, h float64, sides int, rx, ry, rz float64) {
	if sides < 4 {
		sides = 4
	}
	halfH := h * 0.5
	shaftH := h * 0.24
	xf := func(p [3]float64) [3]float64 {
		q := mrnsRotateEuler(p, rx, ry, rz)
		return [3]float64{cx + q[0], cy + q[1], cz + q[2]}
	}
	botTip := xf([3]float64{0, -halfH, 0})
	topTip := xf([3]float64{0, halfH, 0})
	botRing := make([][3]float64, sides)
	topRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		px := math.Cos(ang) * r
		pz := math.Sin(ang) * r
		botRing[i] = xf([3]float64{px, -shaftH, pz})
		topRing[i] = xf([3]float64{px, shaftH, pz})
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		sub.addQuadFlat(botRing[i], topRing[i], topRing[next], botRing[next])
		sub.addTriFlat(topRing[i], topTip, topRing[next], [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		sub.addTriFlat(botRing[next], botTip, botRing[i], [2]float64{1, 0}, [2]float64{0.5, 1}, [2]float64{0, 0})
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

type mrnsRNG struct {
	state uint64
}

func mrnsNewRNG(seed int64) *mrnsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrnsRNG{state: s}
}

func (r *mrnsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrnsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mrnsRotateEuler(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mrnsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mrnsSRGBToLinear(c float64) float64 {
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

func mrnsSRGB3(r, g, b float64) [3]float64 {
	return [3]float64{mrnsSRGBToLinear(r), mrnsSRGBToLinear(g), mrnsSRGBToLinear(b)}
}

func mrnsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrnsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrnsCleanZero(v[0]), mrnsCleanZero(v[1]), mrnsCleanZero(v[2])}
}

func mrnsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrunestone-*.tmp")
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
