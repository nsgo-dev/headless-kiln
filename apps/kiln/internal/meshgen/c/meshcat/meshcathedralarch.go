package meshcat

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
	mctaDefaultStyle    = "nave"
	mctaDefaultWidth    = 6.0
	mctaDefaultDepth    = 4.8
	mctaDefaultHeight   = 9.0
	mctaDefaultStone    = "limestone"
	mctaDefaultLit      = true
	mctaDefaultSegments = 24
	mctaDefaultSeed     = int64(1)
)

var MeshcathedralarchCommand = &clikit.Command{
	Name:    "meshcathedralarch",
	Summary: "Generate procedural Gothic cathedral nave bay, rose window portal, and cloister arcade arch GLBs",
	Define:  mctaDefine,
}

type mctaOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	stone    string
	lit      bool
	segments int
	seed     int64
}

type mctaReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stone     string     `json:"stone"`
	Lit       bool       `json:"lit"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctaResult struct {
	clikit.Result
	mctaReport
}

func mctaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		stone    string
		lit      bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mctaDefaultStyle, "cathedral arch `style`: nave, rose, or cloister")
	fs.Float64Var(&width, "width", mctaDefaultWidth, "bay span `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mctaDefaultDepth, "bay `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mctaDefaultHeight, "overall arch `height` along Y in meters (> 0)")
	fs.StringVar(&stone, "stone", mctaDefaultStone, "primary masonry `stone`: limestone, sandstone, slate, or marble")
	fs.BoolVar(&lit, "lit", mctaDefaultLit, "include glowing stained-glass backlight and emissive candlelight")
	fs.IntVar(&segments, "segments", mctaDefaultSegments, "arch and tracery curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", mctaDefaultSeed, "deterministic PRNG `seed` for masonry and stained-glass variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cathedralarch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cathedralarch needs -o <output.glb>")
		}

		opts, err := mctaNormalizeOptions(mctaOptions{
			style:    style,
			width:    width,
			depth:    depth,
			height:   height,
			stone:    stone,
			lit:      lit,
			segments: segments,
			seed:     seed,
		})
		if err != nil {
			return clikit.Usagef("%s", err.Error())
		}

		rep, err := mctaWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctaResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcathedralarch"},
			mctaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, stone=%s, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stone, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mctaNormalizeOptions(opts mctaOptions) (mctaOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.style))
	if style == "" {
		style = mctaDefaultStyle
	}
	switch style {
	case "nave", "rose", "cloister":
	default:
		return mctaOptions{}, fmt.Errorf("-style must be nave, rose, or cloister, got %q", opts.style)
	}

	if math.IsNaN(opts.width) || math.IsInf(opts.width, 0) || opts.width <= 0 {
		return mctaOptions{}, fmt.Errorf("-width must be finite and > 0, got %v", opts.width)
	}
	if math.IsNaN(opts.depth) || math.IsInf(opts.depth, 0) || opts.depth <= 0 {
		return mctaOptions{}, fmt.Errorf("-depth must be finite and > 0, got %v", opts.depth)
	}
	if math.IsNaN(opts.height) || math.IsInf(opts.height, 0) || opts.height <= 0 {
		return mctaOptions{}, fmt.Errorf("-height must be finite and > 0, got %v", opts.height)
	}

	stone := strings.ToLower(strings.TrimSpace(opts.stone))
	if stone == "" {
		stone = mctaDefaultStone
	}
	switch stone {
	case "limestone", "sandstone", "slate", "marble":
	default:
		return mctaOptions{}, fmt.Errorf("-stone must be limestone, sandstone, slate, or marble, got %q", opts.stone)
	}

	if opts.segments < 8 || opts.segments > 64 {
		return mctaOptions{}, fmt.Errorf("-segments must be in [8, 64], got %d", opts.segments)
	}

	return mctaOptions{
		style:    style,
		width:    opts.width,
		depth:    opts.depth,
		height:   opts.height,
		stone:    stone,
		lit:      opts.lit,
		segments: opts.segments,
		seed:     opts.seed,
	}, nil
}

// mctaRNG is a deterministic SplitMix64 generator.
type mctaRNG struct {
	state uint64
}

func mctaNewRNG(seed int64) *mctaRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mctaRNG{state: s}
}

func (r *mctaRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctaRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mctaRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *mctaRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// mctaSubmesh accumulates indexed triangles with unit normals and UVs.
type mctaSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mctaSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mctaNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mctaSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mctaSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mctaSubmesh) empty() bool {
	return len(m.positions) == 0 || len(m.indices) == 0
}

type mctaSceneMeshes struct {
	stone    *mctaSubmesh
	accent   *mctaSubmesh
	iron     *mctaSubmesh
	bronze   *mctaSubmesh
	ruby     *mctaSubmesh
	sapphire *mctaSubmesh
	gold     *mctaSubmesh
	wax      *mctaSubmesh
	flame    *mctaSubmesh
}

func mctaNewSceneMeshes() *mctaSceneMeshes {
	return &mctaSceneMeshes{
		stone:    &mctaSubmesh{},
		accent:   &mctaSubmesh{},
		iron:     &mctaSubmesh{},
		bronze:   &mctaSubmesh{},
		ruby:     &mctaSubmesh{},
		sapphire: &mctaSubmesh{},
		gold:     &mctaSubmesh{},
		wax:      &mctaSubmesh{},
		flame:    &mctaSubmesh{},
	}
}

func (s *mctaSceneMeshes) all() []*mctaSubmesh {
	return []*mctaSubmesh{
		s.stone, s.accent, s.iron, s.bronze,
		s.ruby, s.sapphire, s.gold, s.wax, s.flame,
	}
}

type mctaStonePalette struct {
	primaryRGB   [3]float64
	primaryRough float32
	accentRGB    [3]float64
	accentRough  float32
}

func mctaPaletteForStone(stone string) mctaStonePalette {
	switch stone {
	case "sandstone":
		return mctaStonePalette{
			primaryRGB:   [3]float64{0.73, 0.61, 0.46},
			primaryRough: 0.84,
			accentRGB:    [3]float64{0.34, 0.27, 0.21},
			accentRough:  0.48,
		}
	case "slate":
		return mctaStonePalette{
			primaryRGB:   [3]float64{0.37, 0.40, 0.44},
			primaryRough: 0.78,
			accentRGB:    [3]float64{0.17, 0.19, 0.22},
			accentRough:  0.34,
		}
	case "marble":
		return mctaStonePalette{
			primaryRGB:   [3]float64{0.87, 0.86, 0.83},
			primaryRough: 0.36,
			accentRGB:    [3]float64{0.21, 0.23, 0.26},
			accentRough:  0.24,
		}
	default: // limestone
		return mctaStonePalette{
			primaryRGB:   [3]float64{0.76, 0.72, 0.65},
			primaryRough: 0.82,
			accentRGB:    [3]float64{0.23, 0.25, 0.28},
			accentRough:  0.32,
		}
	}
}

func mctaBuild(opts mctaOptions) (*scenemodel.Built, mctaReport, error) {
	cfg, err := mctaNormalizeOptions(opts)
	if err != nil {
		return nil, mctaReport{}, err
	}

	meshes := mctaNewSceneMeshes()
	rng := mctaNewRNG(cfg.seed)

	switch cfg.style {
	case "nave":
		mctaBuildNave(meshes, cfg, rng)
	case "rose":
		mctaBuildRose(meshes, cfg, rng)
	case "cloister":
		mctaBuildCloister(meshes, cfg, rng)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range meshes.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		for _, sub := range meshes.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	pal := mctaPaletteForStone(cfg.stone)

	stoneMat := scenemodel.Material{
		Name:        "gothic_" + cfg.stone,
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(pal.primaryRGB[0]),
			Y: float32(pal.primaryRGB[1]),
			Z: float32(pal.primaryRGB[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: pal.primaryRough,
	}

	accentMat := scenemodel.Material{
		Name: "dark_accent_stone",
		BaseColor: math3d.Vec4{
			X: float32(pal.accentRGB[0]),
			Y: float32(pal.accentRGB[1]),
			Z: float32(pal.accentRGB[2]),
			W: 1.0,
		},
		Metallic:  0.04,
		Roughness: pal.accentRough,
	}

	ironMat := scenemodel.Material{
		Name:      "forged_iron",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
		Metallic:  0.88,
		Roughness: 0.42,
	}

	bronzeMat := scenemodel.Material{
		Name:      "gilded_bronze",
		BaseColor: math3d.Vec4{X: 0.76, Y: 0.59, Z: 0.25, W: 1.0},
		Metallic:  0.86,
		Roughness: 0.28,
	}

	glassEmitScale := float32(0.0)
	if cfg.lit {
		glassEmitScale = 0.85
	}

	rubyMat := scenemodel.Material{
		Name:               "stained_glass_ruby",
		BaseColor:          math3d.Vec4{X: 0.84, Y: 0.12, Z: 0.18, W: 0.74},
		Emissive:           math3d.Vec3{X: 0.84 * glassEmitScale, Y: 0.10 * glassEmitScale, Z: 0.16 * glassEmitScale},
		Metallic:           0.0,
		Roughness:          0.08,
		Clearcoat:          1.0,
		ClearcoatRoughness: 0.04,
		Transmission:       0.72,
		IOR:                1.52,
		AlphaMode:          render3d.AlphaBlend,
	}

	sapphireMat := scenemodel.Material{
		Name:               "stained_glass_sapphire",
		BaseColor:          math3d.Vec4{X: 0.12, Y: 0.30, Z: 0.88, W: 0.74},
		Emissive:           math3d.Vec3{X: 0.10 * glassEmitScale, Y: 0.28 * glassEmitScale, Z: 0.90 * glassEmitScale},
		Metallic:           0.0,
		Roughness:          0.08,
		Clearcoat:          1.0,
		ClearcoatRoughness: 0.04,
		Transmission:       0.72,
		IOR:                1.52,
		AlphaMode:          render3d.AlphaBlend,
	}

	goldGlassMat := scenemodel.Material{
		Name:               "stained_glass_gold",
		BaseColor:          math3d.Vec4{X: 0.96, Y: 0.74, Z: 0.18, W: 0.76},
		Emissive:           math3d.Vec3{X: 0.98 * glassEmitScale, Y: 0.72 * glassEmitScale, Z: 0.18 * glassEmitScale},
		Metallic:           0.0,
		Roughness:          0.08,
		Clearcoat:          1.0,
		ClearcoatRoughness: 0.04,
		Transmission:       0.72,
		IOR:                1.52,
		AlphaMode:          render3d.AlphaBlend,
	}

	waxMat := scenemodel.Material{
		Name:      "candle_wax",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.87, Z: 0.76, W: 1.0},
		Metallic:  0.0,
		Roughness: 0.56,
	}

	flameMat := scenemodel.Material{
		Name:      "candle_flame",
		BaseColor: math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.34, W: 1.0},
		Emissive:  math3d.Vec3{X: 3.4, Y: 2.0, Z: 0.50},
		Metallic:  0.0,
		Roughness: 0.14,
	}

	type mctaSlot struct {
		sub *mctaSubmesh
		mat scenemodel.Material
	}
	slots := []mctaSlot{
		{meshes.stone, stoneMat},
		{meshes.accent, accentMat},
		{meshes.iron, ironMat},
		{meshes.bronze, bronzeMat},
		{meshes.wax, waxMat},
		{meshes.flame, flameMat},
		{meshes.ruby, rubyMat},
		{meshes.sapphire, sapphireMat},
		{meshes.gold, goldGlassMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if sl.sub.empty() {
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
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cathedral_arch")
	if err := root.AddChild(node); err != nil {
		return nil, mctaReport{}, fmt.Errorf("gen mesh cathedralarch: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cathedral_arch": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cathedral_arch",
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

	rep := mctaReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Stone:     cfg.stone,
		Lit:       cfg.lit,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mctaCleanVec3(bMin),
		BoundsMax: mctaCleanVec3(bMax),
	}
	return built, rep, nil
}

func mctaWriteGLB(outPath string, opts mctaOptions) (mctaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mctaReport{}, errors.New("gen mesh cathedralarch: output path is required")
	}

	built, rep, err := mctaBuild(opts)
	if err != nil {
		return mctaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctaReport{}, fmt.Errorf("gen mesh cathedralarch: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctaReport{}, fmt.Errorf("gen mesh cathedralarch: mkdir: %w", err)
	}
	if err := mctaWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctaReport{}, fmt.Errorf("gen mesh cathedralarch: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: High-Gothic Cathedral Nave Vaulted Structural Bay ("nave")
// -----------------------------------------------------------------------------

func mctaBuildNave(m *mctaSceneMeshes, cfg mctaOptions, rng *mctaRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	halfW := W * 0.5
	halfD := D * 0.5
	segs := cfg.segments

	pierR := math.Min(W, D) * 0.095
	if pierR < 0.22 {
		pierR = 0.22
	}
	pierX := halfW - pierR*1.35
	pierZ := halfD - pierR*1.35
	if pierX < pierR*1.5 {
		pierX = halfW * 0.42
	}
	if pierZ < pierR*1.5 {
		pierZ = halfD * 0.42
	}

	springY := H * 0.52
	archTopY := H * 0.84
	triforiumBaseY := archTopY + H*0.015
	triforiumTopY := H * 0.97
	corniceTopY := H

	// Four clustered compound piers at bay corners.
	corners := [4][2]float64{
		{-pierX, -pierZ},
		{pierX, -pierZ},
		{pierX, pierZ},
		{-pierX, pierZ},
	}
	for _, c := range corners {
		mctaAddCompoundPier(m, c[0], c[1], pierR, springY, rng)
	}

	// Transverse pointed lancet triumphal arches on front (+Z) and back (-Z).
	transSpan := pierX - pierR*0.65
	if transSpan < 0.2 {
		transSpan = pierX * 0.7
	}
	archRise := archTopY - springY
	ribR := pierR * 0.24
	for _, zSide := range []float64{-pierZ, pierZ} {
		// Primary chamfered stone archivolt order.
		mctaAddPointedArchMold(m.stone, transSpan, archRise, springY, zSide, pierR*0.95, pierR*0.58, segs, false)
		// Inner recessed molding order.
		mctaAddPointedArchMold(m.accent, transSpan-pierR*0.20, archRise-pierR*0.18, springY, zSide, pierR*0.52, pierR*0.30, segs, false)
		// Carved keystone at the arch apex.
		mctaAddKeystone(m.stone, m.bronze, 0, archTopY+pierR*0.04, zSide, pierR*0.52, pierR*0.72, pierR*1.12)
		// Spandrel masonry wall up to triforium stringcourse.
		mctaAddSpandrelWallXY(m.stone, transSpan, archRise, springY, triforiumBaseY, zSide, pierR*0.86, segs)
	}

	// Longitudinal wall ribs (formerets) along left (-X) and right (+X).
	longSpan := pierZ - pierR*0.65
	if longSpan < 0.2 {
		longSpan = pierZ * 0.7
	}
	longRise := archRise * 0.94
	for _, xSide := range []float64{-pierX, pierX} {
		mctaAddPointedArchMold(m.stone, longSpan, longRise, springY, xSide, pierR*0.78, pierR*0.44, segs, true)
		mctaAddPointedArchMold(m.accent, longSpan-pierR*0.16, longRise-pierR*0.14, springY, xSide, pierR*0.40, pierR*0.24, segs, true)
		mctaAddSpandrelWallYZ(m.stone, longSpan, longRise, springY, triforiumBaseY, xSide, pierR*0.74, segs)
	}

	// Diagonal intersecting quadripartite vault ribs & curved stone webbing.
	bossY := archTopY + archRise*0.14
	if bossY > triforiumBaseY-pierR*0.25 {
		bossY = triforiumBaseY - pierR*0.25
	}
	mctaAddQuadripartiteVault(m, pierX-pierR*0.45, pierZ-pierR*0.45, springY, archTopY, bossY, ribR, segs)

	// Carved central ceiling boss medallion at diagonal rib intersection.
	mctaAddVaultBoss(m, 0, bossY-ribR*0.35, 0, pierR*0.92, pierR*0.46)

	// Triforium gallery arcade on front and back spandrel entablatures.
	trifH := triforiumTopY - triforiumBaseY
	if trifH > 0.25 {
		for _, zSide := range []float64{-pierZ, pierZ} {
			mctaAddTriforiumGallery(m, W-pierR*0.4, triforiumBaseY, triforiumTopY, zSide, pierR*0.88, segs, rng, cfg.lit)
		}
		// Longitudinal side frieze walls closing the upper bay box.
		for _, xSide := range []float64{-pierX, pierX} {
			mctaAddBox(m.stone, xSide, (triforiumBaseY+triforiumTopY)*0.5, 0, pierR*0.74, trifH, D-pierR*0.8, 0, 0, 0)
			mctaAddBox(m.accent, xSide, triforiumBaseY, 0, pierR*0.96, trifH*0.14, D-pierR*0.6, 0, 0, 0)
		}
	}

	// Upper molded cornice crown wrapping the bay perimeter.
	corniceH := corniceTopY - triforiumTopY
	if corniceH < 0.08 {
		corniceH = 0.08
	}
	for _, zSide := range []float64{-pierZ, pierZ} {
		mctaAddBox(m.stone, 0, triforiumTopY+corniceH*0.5, zSide, W, corniceH, pierR*1.25, 0, 0, 0)
		mctaAddBox(m.accent, 0, triforiumTopY+corniceH*0.18, zSide, W*1.01, corniceH*0.30, pierR*1.38, 0, 0, 0)
	}
	for _, xSide := range []float64{-pierX, pierX} {
		mctaAddBox(m.stone, xSide, triforiumTopY+corniceH*0.5, 0, pierR*1.15, corniceH, D, 0, 0, 0)
	}

	// Twin wrought-iron Gothic candle sconces mounted on inner faces of the front piers.
	sconceY := springY * 0.54
	mctaAddWallSconce(m, -pierX+pierR*1.05, sconceY, pierZ, 1.0, pierR*0.55, cfg.lit)
	mctaAddWallSconce(m, pierX-pierR*1.05, sconceY, pierZ, -1.0, pierR*0.55, cfg.lit)
}

func mctaAddCompoundPier(m *mctaSceneMeshes, cx, cz, r, topY float64, rng *mctaRNG) {
	baseH := topY * 0.14
	capH := topY * 0.11
	shaftStart := baseH
	shaftEnd := topY - capH

	// Stepped octagonal stone plinth and Attic base collar.
	mctaAddPolygonPrism(m.stone, cx, 0, cz, r*1.48, r*1.45, baseH*0.42, 8, math.Pi/8)
	mctaAddPolygonPrism(m.accent, cx, baseH*0.42, cz, r*1.34, r*1.26, baseH*0.26, 8, math.Pi/8)
	mctaAddPolygonPrism(m.stone, cx, baseH*0.68, cz, r*1.22, r*1.08, baseH*0.32, 8, math.Pi/8)

	// Central octagonal stone pier core.
	mctaAddPolygonPrism(m.stone, cx, shaftStart, cz, r*0.92, r*0.88, shaftEnd-shaftStart, 8, math.Pi/8)

	// Four major engaged cardinal colonnettes + four slender dark-stone nook shafts.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ox := cx + math.Cos(ang)*r*0.94
		oz := cz + math.Sin(ang)*r*0.94
		shaftR := r * (0.28 + rng.rangeF(-0.012, 0.012))
		mctaAddCylinder(m.stone, ox, shaftStart, oz, ox, shaftEnd, oz, shaftR, shaftR*0.95, 10, true, true)
		// Base torus ring & mid-shaft annulet band.
		mctaAddCylinder(m.accent, ox, shaftStart, oz, ox, shaftStart+r*0.22, oz, shaftR*1.32, shaftR*1.12, 10, true, true)
		midY := (shaftStart + shaftEnd) * 0.52
		mctaAddCylinder(m.accent, ox, midY-r*0.09, oz, ox, midY+r*0.09, oz, shaftR*1.24, shaftR*1.24, 10, true, true)

		// Diagonal nook shaft in contrasting dark accent stone.
		dang := ang + math.Pi*0.25
		nx := cx + math.Cos(dang)*r*0.86
		nz := cz + math.Sin(dang)*r*0.86
		nookR := r * 0.16
		mctaAddCylinder(m.accent, nx, shaftStart, nz, nx, shaftEnd, nz, nookR, nookR*0.96, 8, true, true)
	}

	// Molded necking ring, flared foliate-bell Gothic capital, and heavy abacus slab.
	mctaAddPolygonPrism(m.accent, cx, shaftEnd, cz, r*1.12, r*1.15, capH*0.18, 8, math.Pi/8)
	mctaAddPolygonPrism(m.stone, cx, shaftEnd+capH*0.18, cz, r*1.06, r*1.38, capH*0.50, 8, math.Pi/8)
	mctaAddBox(m.accent, cx, shaftEnd+capH*0.76, cz, r*2.72, capH*0.16, r*2.72, 0, 0, 0)
	mctaAddBox(m.stone, cx, shaftEnd+capH*0.92, cz, r*2.92, capH*0.18, r*2.92, 0, 0, 0)
}

func mctaAddQuadripartiteVault(m *mctaSceneMeshes, halfX, halfZ, springY, archTopY, bossY, ribR float64, segs int) {
	halfSegs := segs / 2
	if halfSegs < 6 {
		halfSegs = 6
	}
	corners := [4][2]float64{
		{-halfX, -halfZ},
		{halfX, -halfZ},
		{halfX, halfZ},
		{-halfX, halfZ},
	}

	// Diagonal groin ribs from each corner to the central boss.
	for _, c := range corners {
		pts := make([][3]float64, halfSegs+1)
		radii := make([]float64, halfSegs+1)
		diagLen := math.Hypot(c[0], c[1])
		rise := bossY - springY
		for i := 0; i <= halfSegs; i++ {
			t := float64(i) / float64(halfSegs) // 0 at corner, 1 at center boss
			px, py := mctaPointedHalfArch(diagLen, rise, t)
			frac := px / diagLen
			pts[i] = [3]float64{c[0] * frac, springY + py, c[1] * frac}
			radii[i] = ribR * (1.0 - 0.12*t)
		}
		mctaAddTube(m.accent, pts, radii, 8, true, true)
	}

	// Ridge ribs connecting the central boss to front/back and left/right arch crowns.
	ridgeY := archTopY + (bossY-archTopY)*0.5
	mctaAddTube(m.stone, [][3]float64{
		{0, archTopY - ribR*0.2, -halfZ},
		{0, ridgeY, -halfZ * 0.5},
		{0, bossY, 0},
		{0, ridgeY, halfZ * 0.5},
		{0, archTopY - ribR*0.2, halfZ},
	}, []float64{ribR * 0.72, ribR * 0.75, ribR * 0.78, ribR * 0.75, ribR * 0.72}, 6, true, true)

	mctaAddTube(m.stone, [][3]float64{
		{-halfX, archTopY - ribR*0.4, 0},
		{-halfX * 0.5, ridgeY, 0},
		{0, bossY, 0},
		{halfX * 0.5, ridgeY, 0},
		{halfX, archTopY - ribR*0.4, 0},
	}, []float64{ribR * 0.68, ribR * 0.72, ribR * 0.76, ribR * 0.72, ribR * 0.68}, 6, true, true)

	// Vault stone webbing (4 triangular/quad severies curving cleanly over the ribs).
	webRise := bossY - springY
	archRise := archTopY - springY
	// Front (+Z) and Back (-Z) severies.
	for _, zSign := range []float64{-1.0, 1.0} {
		mctaAddVaultSevery(m.stone, halfX, halfZ*zSign, springY, archRise, webRise, ribR*0.85, halfSegs, false)
	}
	// Left (-X) and Right (+X) severies.
	for _, xSign := range []float64{-1.0, 1.0} {
		mctaAddVaultSevery(m.stone, halfZ, halfX*xSign, springY, archRise*0.94, webRise, ribR*0.85, halfSegs, true)
	}
}

func mctaAddVaultSevery(m *mctaSubmesh, spanHalf, edgeCoord, springY, edgeRise, bossRise, lift float64, steps int, swapXZ bool) {
	// Grid of (steps+1) along arch u in [0,1] and (steps+1) along radial v in [0,1] (0=wall arch, 1=center boss).
	grid := make([][]uint32, steps+1)
	pts := make([][][3]float64, steps+1)
	for j := 0; j <= steps; j++ {
		v := float64(j) / float64(steps)
		pts[j] = make([][3]float64, steps+1)
		for i := 0; i <= steps; i++ {
			u := float64(i) / float64(steps)
			ax, ay := mctaPointedArchPoint(spanHalf, edgeRise, u)
			// Blend from wall arch (v=0) to ridge/boss crown (v=1).
			lateral := ax * (1.0 - v)
			depth := edgeCoord * (1.0 - v)
			// Smooth dome rise toward bossY.
			crownY := springY + edgeRise + (bossRise-edgeRise)*v
			y := (springY+ay)*(1.0-v) + crownY*v + lift + math.Sin(v*math.Pi)*lift*0.35
			if swapXZ {
				pts[j][i] = [3]float64{depth, y, lateral}
			} else {
				pts[j][i] = [3]float64{lateral, y, depth}
			}
		}
	}

	// Build downward-facing intrados vertices so the vault ceiling is cleanly lit from below.
	for j := 0; j <= steps; j++ {
		grid[j] = make([]uint32, steps+1)
		for i := 0; i <= steps; i++ {
			p := pts[j][i]
			i0, i1 := i-1, i+1
			if i0 < 0 {
				i0 = 0
			}
			if i1 > steps {
				i1 = steps
			}
			j0, j1 := j-1, j+1
			if j0 < 0 {
				j0 = 0
			}
			if j1 > steps {
				j1 = steps
			}
			du := [3]float64{pts[j][i1][0] - pts[j][i0][0], pts[j][i1][1] - pts[j][i0][1], pts[j][i1][2] - pts[j][i0][2]}
			dv := [3]float64{pts[j1][i][0] - pts[j0][i][0], pts[j1][i][1] - pts[j0][i][1], pts[j1][i][2] - pts[j0][i][2]}
			nx, ny, nz := mctaCross(du[0], du[1], du[2], dv[0], dv[1], dv[2])
			if ny > 0 {
				nx, ny, nz = -nx, -ny, -nz
			}
			uTex := float64(i) / float64(steps) * 2.0
			vTex := float64(j) / float64(steps) * 2.0
			grid[j][i] = m.addVertex(p[0], p[1], p[2], nx, ny, nz, uTex, vTex)
		}
	}
	for j := 0; j < steps; j++ {
		for i := 0; i < steps; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]
			// Ensure consistent winding with downward normal.
			if (edgeCoord > 0) != swapXZ {
				m.addQuad(a, b, c, d)
			} else {
				m.addQuad(a, d, c, b)
			}
		}
	}
}

func mctaAddVaultBoss(m *mctaSceneMeshes, cx, cy, cz, r, h float64) {
	// Layered carved octagonal stone boss with gilded bronze floral rosette.
	mctaAddPolygonPrism(m.stone, cx, cy, cz, r, r*0.86, h*0.55, 8, math.Pi/8)
	mctaAddPolygonPrism(m.bronze, cx, cy-h*0.28, cz, r*0.64, r*0.78, h*0.32, 8, 0)
	// Eight carved bronze petal bosses around the central pendant drop.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		px := cx + math.Cos(ang)*r*0.54
		pz := cz + math.Sin(ang)*r*0.54
		mctaAddSphere(m.bronze, px, cy-h*0.24, pz, r*0.18, h*0.18, r*0.18, 6, 8)
	}
	mctaAddSphere(m.bronze, cx, cy-h*0.38, cz, r*0.26, h*0.26, r*0.26, 8, 10)
}

func mctaAddTriforiumGallery(m *mctaSceneMeshes, spanW, baseY, topY, zPos, depth float64, segs int, rng *mctaRNG, lit bool) {
	h := topY - baseY
	// Continuous lower stringcourse ledge.
	mctaAddBox(m.accent, 0, baseY+h*0.07, zPos, spanW*1.02, h*0.14, depth*1.22, 0, 0, 0)
	// Back backing wall of the triforium gallery.
	mctaAddBox(m.stone, 0, baseY+h*0.5, zPos, spanW, h, depth*0.42, 0, 0, 0)

	// Four pointed Gothic gallery sub-arches resting on slender dark-marble colonnettes.
	bays := 4
	bayW := (spanW * 0.86) / float64(bays)
	startX := -spanW * 0.43
	colR := math.Min(bayW*0.06, depth*0.16)
	colBaseY := baseY + h*0.14
	colTopY := baseY + h*0.58
	subRise := h * 0.30

	for i := 0; i <= bays; i++ {
		x := startX + float64(i)*bayW
		for _, faceSign := range []float64{-1.0, 1.0} {
			cz := zPos + faceSign*depth*0.34
			mctaAddCylinder(m.accent, x, colBaseY, cz, x, colTopY, cz, colR, colR*0.94, 8, true, true)
			mctaAddBox(m.stone, x, colTopY+colR*0.7, cz, colR*2.8, colR*1.4, colR*2.8, 0, 0, 0)
		}
		if i < bays {
			midX := x + bayW*0.5
			subHalf := bayW*0.5 - colR*1.1
			for _, faceSign := range []float64{-1.0, 1.0} {
				cz := zPos + faceSign*depth*0.34
				mctaAddPointedArchOffsetXY(m.stone, midX, subHalf, subRise, colTopY+colR, cz, colR*2.2, colR*2.0, mctaMaxInt(segs/2, 8))
			}
			// Recessed stained-glass clerestory lancet pane inside each gallery bay.
			glassSub := m.sapphire
			switch (i + rng.intN(3)) % 3 {
			case 0:
				glassSub = m.ruby
			case 1:
				glassSub = m.sapphire
			default:
				glassSub = m.gold
			}
			paneH := (colTopY - colBaseY) + subRise*0.65
			mctaAddBox(glassSub, midX, colBaseY+paneH*0.5, zPos, bayW*0.62, paneH*0.86, depth*0.50, 0, 0, 0)
			if lit {
				// Slim iron mullion bar bisecting each stained-glass triforium pane.
				mctaAddBox(m.iron, midX, colBaseY+paneH*0.5, zPos, colR*0.55, paneH*0.90, depth*0.54, 0, 0, 0)
			}
		}
	}
}

func mctaAddKeystone(stone, accent *mctaSubmesh, cx, cy, cz, w, h, d float64) {
	// Tapered trapezoidal Gothic keystone with central bronze boss.
	mctaAddBox(stone, cx, cy, cz, w, h, d, 0, 0, 0)
	mctaAddBox(stone, cx, cy+h*0.36, cz, w*1.28, h*0.28, d*1.10, 0, 0, 0)
	mctaAddSphere(accent, cx, cy-h*0.04, cz+d*0.52, w*0.24, w*0.24, w*0.14, 6, 8)
	mctaAddSphere(accent, cx, cy-h*0.04, cz-d*0.52, w*0.24, w*0.24, w*0.14, 6, 8)
}

func mctaAddWallSconce(m *mctaSceneMeshes, x, y, z, dirX, scale float64, lit bool) {
	// Forged-iron wall backplate, curved bracket arm, drip cup, wax candle, and emissive flame.
	mctaAddBox(m.iron, x, y, z, scale*0.12, scale*1.15, scale*0.42, 0, 0, 0)
	armEndX := x + dirX*scale*0.72
	cupY := y + scale*0.16
	mctaAddTube(m.iron, [][3]float64{
		{x, y - scale*0.30, z},
		{x + dirX*scale*0.42, y - scale*0.18, z},
		{armEndX, cupY - scale*0.06, z},
	}, []float64{scale * 0.06, scale * 0.05, scale * 0.05}, 6, true, true)
	mctaAddCylinder(m.iron, armEndX, cupY-scale*0.06, z, armEndX, cupY+scale*0.05, z, scale*0.12, scale*0.24, 10, true, true)
	candleH := scale * 0.56
	mctaAddCylinder(m.wax, armEndX, cupY+scale*0.04, z, armEndX, cupY+scale*0.04+candleH, z, scale*0.11, scale*0.10, 8, true, true)
	if lit {
		flameY := cupY + scale*0.04 + candleH + scale*0.16
		mctaAddSphere(m.flame, armEndX, flameY, z, scale*0.08, scale*0.19, scale*0.08, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Monumental Rose Window Cathedral Portal ("rose")
// -----------------------------------------------------------------------------

func mctaBuildRose(m *mctaSceneMeshes, cfg mctaOptions, rng *mctaRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	halfW := W * 0.5
	segs := cfg.segments

	buttressW := W * 0.14
	if buttressW < 0.35 {
		buttressW = 0.35
	}
	wallD := D * 0.42
	if wallD < 0.65 {
		wallD = 0.65
	}

	// Stepped stone threshold stairs at portal entrance.
	stepH := H * 0.022
	for s := 0; s < 3; s++ {
		sw := W * (0.86 - float64(s)*0.04)
		sd := wallD + D*0.36 - float64(s)*D*0.10
		mctaAddBox(m.stone, 0, float64(s)*stepH+stepH*0.5, D*0.06, sw, stepH, sd, 0, 0, 0)
	}
	floorY := stepH * 3.0

	// Towering flanking pinnacle buttresses on left (-X) and right (+X).
	buttressX := halfW - buttressW*0.5
	for _, xSign := range []float64{-1.0, 1.0} {
		mctaAddPinnacleButtress(m, xSign*buttressX, floorY, 0, buttressW, D*0.64, H-floorY)
	}

	// Lower recessed Gothic portal arch (occupies lower ~50% of facade height).
	portalSpan := halfW - buttressW*1.12
	if portalSpan < 0.4 {
		portalSpan = halfW * 0.55
	}
	portalSpringY := floorY + (H-floorY)*0.27
	portalApexY := floorY + (H-floorY)*0.48
	portalRise := portalApexY - portalSpringY

	// Three nested recessed splayed portal orders with jamb colonnettes.
	for order := 0; order < 3; order++ {
		of := float64(order)
		oSpan := portalSpan - of*buttressW*0.24
		if oSpan < 0.2 {
			break
		}
		oRise := portalRise - of*buttressW*0.22
		oDepth := wallD * (1.0 - of*0.22)
		oThick := buttressW * 0.24
		sub := m.stone
		if order == 1 {
			sub = m.accent
		}
		// Pointed archivolt ring.
		mctaAddPointedArchMold(sub, oSpan, oRise, portalSpringY, 0, oDepth, oThick, segs, false)
		// Jamb piers and colonnettes on both sides.
		for _, xSign := range []float64{-1.0, 1.0} {
			jx := xSign * (oSpan + oThick*0.45)
			mctaAddBox(m.stone, jx, (floorY+portalSpringY)*0.5, 0, oThick*1.1, portalSpringY-floorY, oDepth, 0, 0, 0)
			// Front & rear engaged jamb colonnettes.
			colR := oThick * 0.34
			for _, zSign := range []float64{-1.0, 1.0} {
				jz := zSign * (oDepth*0.5 - colR*0.2)
				mctaAddCylinder(m.accent, jx, floorY+stepH, jz, jx, portalSpringY-oThick*0.4, jz, colR, colR*0.95, 8, true, true)
				mctaAddPolygonPrism(m.stone, jx, portalSpringY-oThick*0.4, jz, colR*1.1, colR*1.55, oThick*0.45, 8, 0)
			}
		}
	}

	// Central trumeau mullion and carved stone transom lintel inside the portal.
	innerSpan := portalSpan - buttressW*0.66
	if innerSpan > 0.3 {
		trumeauR := buttressW * 0.16
		mctaAddCylinder(m.stone, 0, floorY, 0, 0, portalSpringY, 0, trumeauR, trumeauR*0.95, 10, true, true)
		mctaAddPolygonPrism(m.accent, 0, floorY, 0, trumeauR*1.5, trumeauR*1.3, stepH*2.2, 8, 0)
		mctaAddPolygonPrism(m.bronze, 0, portalSpringY-trumeauR*1.8, 0, trumeauR*1.2, trumeauR*1.7, trumeauR*1.8, 8, 0)
		// Horizontal carved stone lintel across the portal springing line.
		mctaAddBox(m.stone, 0, portalSpringY, 0, innerSpan*2.05, buttressW*0.26, wallD*0.46, 0, 0, 0)
		mctaAddBox(m.accent, 0, portalSpringY+buttressW*0.14, 0, innerSpan*2.08, buttressW*0.09, wallD*0.52, 0, 0, 0)
	}

	// Portal spandrel wall rising to the rose window gallery sill.
	roseSillY := portalApexY + (H-floorY)*0.04
	mctaAddSpandrelWallXY(m.stone, portalSpan, portalRise, portalSpringY, roseSillY, 0, wallD*0.92, segs)
	// Molded horizontal stringcourse separating portal and rose window.
	mctaAddBox(m.accent, 0, roseSillY, 0, (buttressX-buttressW*0.4)*2.0, buttressW*0.24, wallD*1.18, 0, 0, 0)

	// Upper facade wall framing the grand Gothic rose window.
	roseTopY := H * 0.94
	roseCenterY := (roseSillY + roseTopY) * 0.5
	availW := (buttressX - buttressW*0.52) * 2.0
	availH := roseTopY - roseSillY
	roseR := math.Min(availW, availH) * 0.43
	if roseR < 0.35 {
		roseR = 0.35
	}

	// Masonry spandrel panels framing the circular rose oculus cleanly on all 4 corners.
	mctaAddRoseFrameWall(m.stone, availW*0.5, roseSillY, roseTopY, roseCenterY, roseR, wallD*0.86, segs)

	// Grand radial stone-tracery Gothic rose window filled with glowing stained-glass petals.
	mctaAddRoseWindow(m, 0, roseCenterY, 0, roseR, wallD*0.94, segs, rng)

	// Upper pointed Gothic gable crown and bronze cross finial above the rose window.
	gableBaseY := roseTopY
	gablePeakY := H + H*0.06
	mctaAddGableCrown(m, availW*0.5+buttressW*0.15, gableBaseY, gablePeakY, wallD*1.04)
}

func mctaAddPinnacleButtress(m *mctaSceneMeshes, cx, baseY, cz, w, d, h float64) {
	// Heavy stepped base plinth.
	tier1H := h * 0.46
	tier2H := h * 0.30
	spireH := h * 0.24

	mctaAddBox(m.stone, cx, baseY+h*0.04, cz, w*1.24, h*0.08, d*1.20, 0, 0, 0)
	mctaAddBox(m.accent, cx, baseY+h*0.09, cz, w*1.14, h*0.03, d*1.12, 0, 0, 0)

	// Lower buttress pier body.
	mctaAddBox(m.stone, cx, baseY+tier1H*0.5, cz, w, tier1H, d, 0, 0, 0)
	// Chamfered set-off weathering cap.
	mctaAddBox(m.accent, cx, baseY+tier1H, cz, w*1.10, h*0.035, d*1.08, 0, 0, 0)

	// Upper narrower buttress stage.
	t2Y := baseY + tier1H
	mctaAddBox(m.stone, cx, t2Y+tier2H*0.5, cz, w*0.82, tier2H, d*0.80, 0, 0, 0)
	mctaAddBox(m.accent, cx, t2Y+tier2H, cz, w*0.92, h*0.032, d*0.90, 0, 0, 0)

	// Octagonal Gothic pinnacle spire with crocketed ribs and bronze finial.
	spireY := t2Y + tier2H
	spireR := math.Min(w, d) * 0.40
	mctaAddPolygonPrism(m.stone, cx, spireY, cz, spireR, spireR*0.06, spireH, 8, math.Pi/8)
	// Four corner crocket nubs ascending the spire.
	for lvl := 1; lvl <= 3; lvl++ {
		f := float64(lvl) / 4.0
		ry := spireY + spireH*f
		rr := spireR * (1.0 - f*0.92)
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			mctaAddSphere(m.stone, cx+math.Cos(ang)*rr*1.12, ry, cz+math.Sin(ang)*rr*1.12, spireR*0.14*(1.0-f*0.4), spireR*0.18*(1.0-f*0.4), spireR*0.14*(1.0-f*0.4), 5, 6)
		}
	}
	// Bronze finial sphere and spike at apex.
	apexY := spireY + spireH
	mctaAddSphere(m.bronze, cx, apexY+spireR*0.12, cz, spireR*0.18, spireR*0.22, spireR*0.18, 6, 8)
	mctaAddCylinder(m.bronze, cx, apexY+spireR*0.22, cz, cx, apexY+spireR*0.85, cz, spireR*0.06, spireR*0.015, 6, true, true)
}

func mctaAddRoseFrameWall(m *mctaSubmesh, halfW, botY, topY, cy, roseR, depth float64, segs int) {
	// Build a rectangular masonry frame around a circular opening of radius roseR by sweeping
	// radial quads from the circle perimeter to the bounding rectangle.
	n := segs * 2
	if n < 24 {
		n = 24
	}
	halfD := depth * 0.5
	outerPt := func(ang float64) (float64, float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx := math.Inf(1)
		if math.Abs(ca) > 1e-6 {
			tx = halfW / math.Abs(ca)
		}
		ty := math.Inf(1)
		if sa > 1e-6 {
			ty = (topY - cy) / sa
		} else if sa < -1e-6 {
			ty = (cy - botY) / (-sa)
		}
		t := math.Min(tx, ty)
		return ca * t, cy + sa*t
	}

	for i := 0; i < n; i++ {
		a0 := float64(i) / float64(n) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(n) * 2.0 * math.Pi
		ix0, iy0 := math.Cos(a0)*roseR, cy+math.Sin(a0)*roseR
		ix1, iy1 := math.Cos(a1)*roseR, cy+math.Sin(a1)*roseR
		ox0, oy0 := outerPt(a0)
		ox1, oy1 := outerPt(a1)

		// Front face (+Z).
		f0 := m.addVertex(ix0, iy0, halfD, 0, 0, 1, ix0*0.5, iy0*0.5)
		f1 := m.addVertex(ox0, oy0, halfD, 0, 0, 1, ox0*0.5, oy0*0.5)
		f2 := m.addVertex(ox1, oy1, halfD, 0, 0, 1, ox1*0.5, oy1*0.5)
		f3 := m.addVertex(ix1, iy1, halfD, 0, 0, 1, ix1*0.5, iy1*0.5)
		m.addQuad(f0, f1, f2, f3)

		// Back face (-Z).
		b0 := m.addVertex(ix0, iy0, -halfD, 0, 0, -1, ix0*0.5, iy0*0.5)
		b1 := m.addVertex(ix1, iy1, -halfD, 0, 0, -1, ix1*0.5, iy1*0.5)
		b2 := m.addVertex(ox1, oy1, -halfD, 0, 0, -1, ox1*0.5, oy1*0.5)
		b3 := m.addVertex(ox0, oy0, -halfD, 0, 0, -1, ox0*0.5, oy0*0.5)
		m.addQuad(b0, b1, b2, b3)

		// Inner circular reveal wall (facing inward toward center).
		nx0, ny0 := -math.Cos(a0), -math.Sin(a0)
		nx1, ny1 := -math.Cos(a1), -math.Sin(a1)
		r0 := m.addVertex(ix0, iy0, halfD, nx0, ny0, 0, float64(i)/float64(n)*4.0, 0)
		r1 := m.addVertex(ix1, iy1, halfD, nx1, ny1, 0, float64(i+1)/float64(n)*4.0, 0)
		r2 := m.addVertex(ix1, iy1, -halfD, nx1, ny1, 0, float64(i+1)/float64(n)*4.0, 1)
		r3 := m.addVertex(ix0, iy0, -halfD, nx0, ny0, 0, float64(i)/float64(n)*4.0, 1)
		m.addQuad(r0, r1, r2, r3)
	}
}

func mctaAddRoseWindow(m *mctaSceneMeshes, cx, cy, cz, r, depth float64, segs int, rng *mctaRNG) {
	ringSegs := segs * 2
	if ringSegs < 24 {
		ringSegs = 24
	}
	// Outer molded stone oculus ring + inner dark-stone fillet ring.
	mctaAddTorusXY(m.stone, cx, cy, cz, r, depth*0.18, ringSegs, 10)
	mctaAddTorusXY(m.accent, cx, cy, cz+depth*0.26, r*1.03, depth*0.09, ringSegs, 8)
	mctaAddTorusXY(m.accent, cx, cy, cz-depth*0.26, r*1.03, depth*0.09, ringSegs, 8)

	// Inner concentric stone tracery rings.
	rInner := r * 0.24
	rMid := r * 0.64
	mctaAddTorusXY(m.stone, cx, cy, cz, rInner, r*0.045, ringSegs, 8)
	mctaAddTorusXY(m.stone, cx, cy, cz, rMid, r*0.042, ringSegs, 8)
	// Central bronze rosette boss.
	mctaAddTorusXY(m.bronze, cx, cy, cz, rInner*0.48, r*0.032, 16, 6)

	// 12 radial stone mullion spokes + outer trefoil cusp rings + glowing stained-glass petals.
	petals := 12
	glassThick := depth * 0.14
	phase := rng.intN(3)
	for i := 0; i < petals; i++ {
		ang0 := float64(i) / float64(petals) * 2.0 * math.Pi
		ang1 := float64(i+1) / float64(petals) * 2.0 * math.Pi
		angMid := (ang0 + ang1) * 0.5

		// Radial stone spoke from inner hub to outer rim.
		sx0, sy0 := cx+math.Cos(ang0)*rInner, cy+math.Sin(ang0)*rInner
		sx1, sy1 := cx+math.Cos(ang0)*r, cy+math.Sin(ang0)*r
		mctaAddCylinder(m.stone, sx0, sy0, cz, sx1, sy1, cz, r*0.032, r*0.038, 8, true, true)
		// Forged iron lead-came saddle bar bisecting the outer petal.
		mx0, my0 := cx+math.Cos(angMid)*rMid, cy+math.Sin(angMid)*rMid
		mx1, my1 := cx+math.Cos(angMid)*r, cy+math.Sin(angMid)*r
		mctaAddCylinder(m.iron, mx0, my0, cz, mx1, my1, cz, r*0.014, r*0.014, 6, true, true)

		// Outer trefoil cusp oculus ring nestled between rMid and r.
		ocR := (r - rMid) * 0.40
		ocDist := (rMid + r) * 0.5
		mctaAddTorusXY(m.stone, cx+math.Cos(angMid)*ocDist, cy+math.Sin(angMid)*ocDist, cz, ocR, r*0.026, 14, 6)

		// Inner gold stained-glass core sector.
		mctaAddGlassSectorXY(m.gold, cx, cy, cz, 0.01*r, rInner*0.95, ang0, ang1, glassThick)

		// Middle lancet stained-glass petal (alternating ruby & sapphire).
		midGlass := m.ruby
		if (i+phase)%2 == 1 {
			midGlass = m.sapphire
		}
		mctaAddGlassSectorXY(midGlass, cx, cy, cz, rInner*1.02, rMid*0.97, ang0+0.02, ang1-0.02, glassThick)

		// Outer ring stained-glass petal (triadic ruby/sapphire/gold harmony).
		var outGlass *mctaSubmesh
		switch (i + phase) % 3 {
		case 0:
			outGlass = m.sapphire
		case 1:
			outGlass = m.gold
		default:
			outGlass = m.ruby
		}
		mctaAddGlassSectorXY(outGlass, cx, cy, cz, rMid*1.02, r*0.96, ang0+0.015, ang1-0.015, glassThick)
	}
}

func mctaAddGableCrown(m *mctaSceneMeshes, halfW, baseY, peakY, depth float64) {
	// Triangular stepped gable pediment with sloped coping moldings and apex cross finial.
	steps := 8
	gableH := peakY - baseY
	for i := 0; i < steps; i++ {
		f0 := float64(i) / float64(steps)
		f1 := float64(i+1) / float64(steps)
		w := halfW * 2.0 * (1.0 - f0*0.92)
		sh := gableH / float64(steps)
		y := baseY + (f0+f1)*0.5*gableH
		mctaAddBox(m.stone, 0, y, 0, w, sh*1.04, depth*0.86, 0, 0, 0)
	}
	// Sloped coping beams along left and right gable edges.
	slopeLen := math.Hypot(halfW, gableH)
	slopeAng := math.Atan2(gableH, halfW)
	copingH := gableH * 0.14
	for _, xSign := range []float64{-1.0, 1.0} {
		mx := xSign * halfW * 0.5
		my := baseY + gableH*0.5 + copingH*0.35
		mctaAddBox(m.accent, mx, my, 0, slopeLen*1.04, copingH, depth*1.06, 0, 0, -xSign*slopeAng)
	}
	// Bronze Gothic cross finial at the gable peak.
	crossH := gableH * 0.52
	armR := gableH * 0.055
	mctaAddCylinder(m.bronze, 0, peakY, 0, 0, peakY+crossH, 0, armR, armR*0.85, 8, true, true)
	mctaAddCylinder(m.bronze, -crossH*0.34, peakY+crossH*0.66, 0, crossH*0.34, peakY+crossH*0.66, 0, armR*0.85, armR*0.85, 8, true, true)
	mctaAddSphere(m.bronze, 0, peakY+crossH*0.66, 0, armR*1.55, armR*1.55, armR*1.55, 6, 8)
}

// -----------------------------------------------------------------------------
// Style 3: Monastery Gothic Cloister Walkway Arcade Bay ("cloister")
// -----------------------------------------------------------------------------

func mctaBuildCloister(m *mctaSceneMeshes, cfg mctaOptions, rng *mctaRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	halfW := W * 0.5
	halfD := D * 0.5
	segs := cfg.segments

	// Flagstone cloister walkway floor slab with chamfered garden-side curb step.
	floorH := H * 0.032
	if floorH < 0.10 {
		floorH = 0.10
	}
	mctaAddBox(m.stone, 0, floorH*0.5, 0, W, floorH, D, 0, 0, 0)
	mctaAddBox(m.accent, 0, floorH+floorH*0.18, halfD-D*0.04, W, floorH*0.36, D*0.08, 0, 0, 0)

	// Arcade wall positioned along the garden edge (+Z side of walkway).
	arcadeZ := halfD * 0.56
	wallThick := math.Min(W, D) * 0.13
	if wallThick < 0.34 {
		wallThick = 0.34
	}
	pierW := W * 0.13
	if pierW < 0.36 {
		pierW = 0.36
	}
	pierX := halfW - pierW*0.5
	springY := floorH + (H-floorH)*0.56
	archApexY := floorH + (H-floorH)*0.86
	topY := H

	// End buttress piers framing the cloister arcade bay.
	for _, xSign := range []float64{-1.0, 1.0} {
		px := xSign * pierX
		// Main pier shaft.
		mctaAddBox(m.stone, px, floorH+(topY-floorH)*0.5, arcadeZ, pierW, topY-floorH, wallThick*1.22, 0, 0, 0)
		// Stepped outer garden buttress projection with sloped water-table cap.
		butH := (topY - floorH) * 0.72
		butD := wallThick * 0.78
		mctaAddBox(m.stone, px, floorH+butH*0.5, arcadeZ+wallThick*0.61+butD*0.5, pierW*0.76, butH, butD, 0, 0, 0)
		mctaAddBox(m.accent, px, floorH+butH+butH*0.04, arcadeZ+wallThick*0.61+butD*0.48, pierW*0.84, butH*0.08, butD*1.06, -0.32, 0, 0)
		// Pier base plinth and capital impost.
		mctaAddBox(m.accent, px, floorH+floorH*0.9, arcadeZ, pierW*1.16, floorH*1.8, wallThick*1.38, 0, 0, 0)
		mctaAddBox(m.accent, px, springY, arcadeZ, pierW*1.18, wallThick*0.28, wallThick*1.36, 0, 0, 0)
	}

	// Low stone parapet curb wall between the two end piers.
	innerSpan := pierX - pierW*0.5
	parapetH := (springY - floorH) * 0.28
	parapetTopY := floorH + parapetH
	mctaAddBox(m.stone, 0, floorH+parapetH*0.46, arcadeZ, innerSpan*2.02, parapetH*0.92, wallThick*0.78, 0, 0, 0)
	// Molded coping sill cap on top of parapet.
	mctaAddBox(m.accent, 0, parapetTopY, arcadeZ, innerSpan*2.06, parapetH*0.16, wallThick*0.96, 0, 0, 0)

	// Outer enclosing pointed Gothic arcade arch + spandrel masonry wall + upper cornice.
	archRise := archApexY - springY
	mctaAddPointedArchMold(m.stone, innerSpan, archRise, springY, arcadeZ, wallThick*1.04, wallThick*0.36, segs, false)
	mctaAddPointedArchMold(m.accent, innerSpan-wallThick*0.12, archRise-wallThick*0.10, springY, arcadeZ, wallThick*0.62, wallThick*0.20, segs, false)
	mctaAddSpandrelWallXY(m.stone, innerSpan, archRise, springY, topY-wallThick*0.28, arcadeZ, wallThick*0.94, segs)
	// Upper eaves cornice.
	mctaAddBox(m.stone, 0, topY-wallThick*0.14, arcadeZ, W*1.02, wallThick*0.28, wallThick*1.32, 0, 0, 0)
	mctaAddBox(m.accent, 0, topY-wallThick*0.26, arcadeZ, W*1.03, wallThick*0.10, wallThick*1.42, 0, 0, 0)

	// Coupled twin dark-marble colonnettes resting on the parapet curb, dividing into twin trefoil sub-arches.
	subSpringY := parapetTopY + (springY-parapetTopY)*0.86
	colR := math.Min(innerSpan*0.065, wallThick*0.19)
	colSpacingZ := wallThick * 0.24
	// Coupled central colonnettes (at x = 0) and engaged respond colonnettes at each pier face.
	colonnetteXs := []float64{-innerSpan + colR*1.2, 0, innerSpan - colR*1.2}
	for _, cx := range colonnetteXs {
		// Shared plinth base and carved double capital abacus.
		mctaAddBox(m.stone, cx, parapetTopY+colR*0.8, arcadeZ, colR*3.0, colR*1.6, wallThick*0.78, 0, 0, 0)
		for _, zSign := range []float64{-1.0, 1.0} {
			cz := arcadeZ + zSign*colSpacingZ
			mctaAddCylinder(m.accent, cx, parapetTopY+colR*1.6, cz, cx, subSpringY-colR*1.8, cz, colR, colR*0.92, 10, true, true)
			mctaAddPolygonPrism(m.stone, cx, subSpringY-colR*1.8, cz, colR*0.95, colR*1.55, colR*1.3, 8, 0)
		}
		mctaAddBox(m.stone, cx, subSpringY-colR*0.25, arcadeZ, colR*3.2, colR*0.95, wallThick*0.82, 0, 0, 0)
	}

	// Twin pointed sub-arches with Gothic trefoil cusps.
	subHalfSpan := innerSpan * 0.5
	subRise := (archApexY - subSpringY) * 0.56
	for _, xSign := range []float64{-1.0, 1.0} {
		midX := xSign * subHalfSpan
		mctaAddPointedArchOffsetXY(m.stone, midX, subHalfSpan-colR*1.0, subRise, subSpringY, arcadeZ, wallThick*0.54, colR*1.45, mctaMaxInt(segs/2, 10))
		// Inner trefoil cusp foil lobes under each sub-arch.
		cuspY := subSpringY + subRise*0.42
		mctaAddSphere(m.stone, midX-subHalfSpan*0.42, cuspY, arcadeZ, colR*0.95, colR*0.85, wallThick*0.24, 6, 8)
		mctaAddSphere(m.stone, midX+subHalfSpan*0.42, cuspY, arcadeZ, colR*0.95, colR*0.85, wallThick*0.24, 6, 8)
	}

	// Pierced quatrefoil oculus medallion in the tympanum spandrel above the central colonnette.
	oculusY := subSpringY + subRise + (archApexY-(subSpringY+subRise))*0.44
	oculusR := math.Min(innerSpan*0.28, (archApexY-subSpringY-subRise)*0.48)
	if oculusR > 0.14 {
		mctaAddTorusXY(m.stone, 0, oculusY, arcadeZ, oculusR, wallThick*0.16, 20, 8)
		// Four quatrefoil stone cusp lobes.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			lx := math.Cos(ang) * oculusR * 0.72
			ly := oculusY + math.Sin(ang)*oculusR*0.72
			mctaAddSphere(m.stone, lx, ly, arcadeZ, oculusR*0.24, oculusR*0.24, wallThick*0.18, 6, 8)
		}
		// Jewel-like stained-glass quatrefoil medallion insert.
		glassSub := m.gold
		if rng.intN(2) == 1 {
			glassSub = m.sapphire
		}
		mctaAddGlassSectorXY(glassSub, 0, oculusY, arcadeZ, 0.01, oculusR*0.82, 0, 2.0*math.Pi, wallThick*0.09)
		mctaAddTorusXY(m.iron, 0, oculusY, arcadeZ, oculusR*0.42, wallThick*0.04, 14, 6)
	}

	// Rear cloister walkway wall pier & transverse ceiling vault ribs spanning back (-Z).
	rearZ := -halfD + wallThick*0.45
	mctaAddBox(m.stone, 0, floorH+(topY-floorH)*0.5, rearZ, W, topY-floorH, wallThick*0.75, 0, 0, 0)
	// Vaulted walkway ceiling slab and transverse stone ribs connecting arcade to rear wall.
	vaultSpanZ := (arcadeZ - rearZ) * 0.5
	vaultMidZ := (arcadeZ + rearZ) * 0.5
	mctaAddBox(m.stone, 0, topY-wallThick*0.22, vaultMidZ, W, wallThick*0.36, arcadeZ-rearZ, 0, 0, 0)
	for _, xSign := range []float64{-1.0, 1.0} {
		px := xSign * pierX
		mctaAddPointedArchOffsetYZ(m.accent, px, vaultMidZ, vaultSpanZ, (topY-springY)*0.82, springY, wallThick*0.34, wallThick*0.28, mctaMaxInt(segs/2, 10))
	}

	// Hanging wrought-iron chain lantern suspended from the center of the cloister ceiling.
	lanternTopY := topY - wallThick*0.38
	lanternDrop := (topY - floorH) * 0.24
	lanternScale := math.Min(W, H) * 0.075
	if lanternScale < 0.24 {
		lanternScale = 0.24
	}
	mctaAddHangingLantern(m, 0, lanternTopY, vaultMidZ, lanternDrop, lanternScale, cfg.lit)
}

func mctaAddHangingLantern(m *mctaSceneMeshes, cx, topY, cz, chainLen, scale float64, lit bool) {
	// Ceiling iron anchor ring.
	mctaAddTorusXY(m.iron, cx, topY-scale*0.14, cz, scale*0.16, scale*0.04, 12, 6)

	// Multi-link forged iron suspension chain.
	linkH := scale * 0.26
	links := int(math.Max(3, math.Round(chainLen/linkH)))
	actualStep := chainLen / float64(links)
	for i := 0; i < links; i++ {
		ly := topY - scale*0.18 - float64(i)*actualStep - actualStep*0.5
		if i%2 == 0 {
			mctaAddTorusXY(m.iron, cx, ly, cz, actualStep*0.54, scale*0.032, 10, 6)
		} else {
			mctaAddTorusYZ(m.iron, cx, ly, cz, actualStep*0.54, scale*0.032, 10, 6)
		}
	}

	// Hexagonal Gothic pierced wrought-iron lantern cage.
	bodyTopY := topY - scale*0.18 - chainLen
	roofH := scale * 0.62
	cageH := scale * 1.15
	cageR := scale * 0.52

	// Flared hexagonal roof cap with bronze finial ring.
	mctaAddPolygonPrism(m.iron, cx, bodyTopY-roofH, cz, cageR*1.12, cageR*0.20, roofH, 6, 0)
	mctaAddSphere(m.bronze, cx, bodyTopY+scale*0.04, cz, scale*0.11, scale*0.11, scale*0.11, 6, 8)

	// Bottom tray and pendant finial drop.
	cageBotY := bodyTopY - roofH - cageH
	mctaAddPolygonPrism(m.iron, cx, cageBotY-scale*0.16, cz, cageR*0.72, cageR*0.92, scale*0.16, 6, 0)
	mctaAddPolygonPrism(m.bronze, cx, cageBotY-scale*0.42, cz, cageR*0.05, cageR*0.36, scale*0.26, 6, 0)

	// Six vertical corner iron mullions + warm translucent amber glass panels.
	for i := 0; i < 6; i++ {
		a0 := float64(i) * math.Pi / 3.0
		a1 := float64(i+1) * math.Pi / 3.0
		x0, z0 := cx+math.Cos(a0)*cageR*0.90, cz+math.Sin(a0)*cageR*0.90
		x1, z1 := cx+math.Cos(a0)*cageR*0.76, cz+math.Sin(a0)*cageR*0.76
		mctaAddCylinder(m.iron, x1, cageBotY, z1, x0, bodyTopY-roofH, z0, scale*0.042, scale*0.045, 6, true, true)

		// Glass pane between corner i and corner i+1.
		nx, nz := math.Cos((a0+a1)*0.5), math.Sin((a0+a1)*0.5)
		px0, pz0 := cx+math.Cos(a0)*cageR*0.80, cz+math.Sin(a0)*cageR*0.80
		px1, pz1 := cx+math.Cos(a1)*cageR*0.80, cz+math.Sin(a1)*cageR*0.80
		v0 := m.gold.addVertex(px0, cageBotY+scale*0.04, pz0, nx, 0, nz, 0, 0)
		v1 := m.gold.addVertex(px1, cageBotY+scale*0.04, pz1, nx, 0, nz, 1, 0)
		v2 := m.gold.addVertex(px1, bodyTopY-roofH-scale*0.04, pz1, nx, 0, nz, 1, 1)
		v3 := m.gold.addVertex(px0, bodyTopY-roofH-scale*0.04, pz0, nx, 0, nz, 0, 1)
		m.gold.addQuad(v0, v3, v2, v1)
	}

	// Interior wax candle stub and warm glowing emissive candle flame.
	candleH := cageH * 0.44
	mctaAddCylinder(m.wax, cx, cageBotY, cz, cx, cageBotY+candleH, cz, scale*0.14, scale*0.13, 8, true, true)
	if lit {
		mctaAddSphere(m.flame, cx, cageBotY+candleH+scale*0.18, cz, scale*0.10, scale*0.24, scale*0.10, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Pointed Gothic Arch Curves & Architectural Geometry Helpers
// -----------------------------------------------------------------------------

// mctaPointedHalfArch returns (lateralDistanceFromCenter, heightAboveSpringing)
// for t in [0, 1] where t=0 is the springing pier (halfSpan, 0) and t=1 is the apex (0, rise).
func mctaPointedHalfArch(halfSpan, rise, t float64) (float64, float64) {
	if halfSpan <= 1e-6 {
		return 0, rise * t
	}
	if rise >= halfSpan*1.001 {
		// Exact two-center pointed Gothic circular arc.
		cx := (halfSpan*halfSpan - rise*rise) / (2.0 * halfSpan)
		R := (halfSpan*halfSpan + rise*rise) / (2.0 * halfSpan)
		thetaMax := math.Atan2(rise, -cx)
		theta := t * thetaMax
		return cx + R*math.Cos(theta), R * math.Sin(theta)
	}
	// Smooth elliptical fallback when rise < halfSpan.
	theta := t * math.Pi * 0.5
	return halfSpan * math.Cos(theta), rise * math.Sin(theta)
}

// mctaPointedArchPoint returns (x, yAboveSpringing) for u in [0, 1] from left springing (-halfSpan, 0)
// through apex (0, rise) to right springing (+halfSpan, 0).
func mctaPointedArchPoint(halfSpan, rise, u float64) (float64, float64) {
	if u <= 0.5 {
		t := u * 2.0
		lx, ly := mctaPointedHalfArch(halfSpan, rise, t)
		return -lx, ly
	}
	t := (1.0 - u) * 2.0
	rx, ry := mctaPointedHalfArch(halfSpan, rise, t)
	return rx, ry
}

// mctaAddPointedArchMold sweeps a chamfered rectangular archivolt profile along a pointed arch.
// When alongYZ is false, the arch spans X centered at x=0 in plane z=planeCoord.
// When alongYZ is true, the arch spans Z centered at z=0 in plane x=planeCoord.
func mctaAddPointedArchMold(m *mctaSubmesh, halfSpan, rise, springY, planeCoord, depth, radialThick float64, segs int, alongYZ bool) {
	if segs < 8 {
		segs = 8
	}
	if segs%2 != 0 {
		segs++
	}
	halfD := depth * 0.5
	chamfer := math.Min(depth, radialThick) * 0.16

	// 8-point chamfered rectangular cross-section in (radial outward, depth) coordinates.
	prof := [][2]float64{
		{0, -halfD + chamfer},
		{chamfer, -halfD},
		{radialThick - chamfer, -halfD},
		{radialThick, -halfD + chamfer},
		{radialThick, halfD - chamfer},
		{radialThick - chamfer, halfD},
		{chamfer, halfD},
		{0, halfD - chamfer},
	}
	pCount := len(prof)

	// Sample arch centerline points and outward radial normals.
	pts := make([][2]float64, segs+1)
	norms := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ax, ay := mctaPointedArchPoint(halfSpan, rise, u)
		pts[i] = [2]float64{ax, springY + ay}
	}
	for i := 0; i <= segs; i++ {
		var tx, ty float64
		switch {
		case i == 0:
			tx, ty = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1]
		case i == segs:
			tx, ty = pts[segs][0]-pts[segs-1][0], pts[segs][1]-pts[segs-1][1]
		default:
			tx, ty = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1]
		}
		// Outward normal is perpendicular to tangent, pointing away from arch center (0, springY).
		nx, ny := -ty, tx
		l := math.Hypot(nx, ny)
		if l < 1e-9 {
			nx, ny = 0, 1
		} else {
			nx, ny = nx/l, ny/l
		}
		if nx*pts[i][0]+ny*(pts[i][1]-springY) < 0 {
			nx, ny = -nx, -ny
		}
		norms[i] = [2]float64{nx, ny}
	}

	// Emit flat-shaded ribbon per profile edge for crisp Gothic stonework facets.
	for e := 0; e < pCount; e++ {
		eNext := (e + 1) % pCount
		p0, p1 := prof[e], prof[eNext]
		// Profile edge outward normal in (radial, depth) space.
		er, ed := p1[0]-p0[0], p1[1]-p0[1]
		fnr, fnd := ed, -er
		fl := math.Hypot(fnr, fnd)
		if fl > 1e-9 {
			fnr, fnd = fnr/fl, fnd/fl
		}
		var prevA, prevB uint32
		for i := 0; i <= segs; i++ {
			vTex := float64(i) / float64(segs) * 4.0
			cx, cy := pts[i][0], pts[i][1]
			rnX, rnY := norms[i][0], norms[i][1]

			x0, y0, d0 := cx+rnX*p0[0], cy+rnY*p0[0], planeCoord+p0[1]
			x1, y1, d1 := cx+rnX*p1[0], cy+rnY*p1[0], planeCoord+p1[1]
			nx, ny, nz := rnX*fnr, rnY*fnr, fnd

			var a, b uint32
			if alongYZ {
				a = m.addVertex(d0, y0, x0, nz, ny, nx, 0, vTex)
				b = m.addVertex(d1, y1, x1, nz, ny, nx, 1, vTex)
			} else {
				a = m.addVertex(x0, y0, d0, nx, ny, nz, 0, vTex)
				b = m.addVertex(x1, y1, d1, nx, ny, nz, 1, vTex)
			}
			if i > 0 {
				if alongYZ {
					m.addQuad(prevA, a, b, prevB)
				} else {
					m.addQuad(prevA, prevB, b, a)
				}
			}
			prevA, prevB = a, b
		}
	}
}

func mctaAddPointedArchOffsetXY(m *mctaSubmesh, centerX, halfSpan, rise, springY, zPos, depth, radialThick float64, segs int) {
	startIdx := len(m.positions)
	mctaAddPointedArchMold(m, halfSpan, rise, springY, zPos, depth, radialThick, segs, false)
	dx := float32(centerX)
	for i := startIdx; i < len(m.positions); i++ {
		m.positions[i].X += dx
	}
}

func mctaAddPointedArchOffsetYZ(m *mctaSubmesh, xPos, centerZ, halfSpan, rise, springY, depth, radialThick float64, segs int) {
	startIdx := len(m.positions)
	mctaAddPointedArchMold(m, halfSpan, rise, springY, xPos, depth, radialThick, segs, true)
	dz := float32(centerZ)
	for i := startIdx; i < len(m.positions); i++ {
		m.positions[i].Z += dz
	}
}

// mctaAddSpandrelWallXY fills solid masonry above a pointed arch in XY plane up to topY.
func mctaAddSpandrelWallXY(m *mctaSubmesh, halfSpan, rise, springY, topY, zPos, depth float64, segs int) {
	if topY <= springY+rise*0.2 {
		return
	}
	if segs%2 != 0 {
		segs++
	}
	halfD := depth * 0.5
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		x0, ay0 := mctaPointedArchPoint(halfSpan, rise, u0)
		x1, ay1 := mctaPointedArchPoint(halfSpan, rise, u1)
		y0 := springY + ay0
		y1 := springY + ay1
		ty0 := math.Max(topY, y0+0.02)
		ty1 := math.Max(topY, y1+0.02)

		// Front face (+Z).
		f0 := m.addVertex(x0, y0, zPos+halfD, 0, 0, 1, x0*0.4, y0*0.4)
		f1 := m.addVertex(x1, y1, zPos+halfD, 0, 0, 1, x1*0.4, y1*0.4)
		f2 := m.addVertex(x1, ty1, zPos+halfD, 0, 0, 1, x1*0.4, ty1*0.4)
		f3 := m.addVertex(x0, ty0, zPos+halfD, 0, 0, 1, x0*0.4, ty0*0.4)
		m.addQuad(f0, f1, f2, f3)

		// Back face (-Z).
		b0 := m.addVertex(x0, y0, zPos-halfD, 0, 0, -1, x0*0.4, y0*0.4)
		b1 := m.addVertex(x0, ty0, zPos-halfD, 0, 0, -1, x0*0.4, ty0*0.4)
		b2 := m.addVertex(x1, ty1, zPos-halfD, 0, 0, -1, x1*0.4, ty1*0.4)
		b3 := m.addVertex(x1, y1, zPos-halfD, 0, 0, -1, x1*0.4, y1*0.4)
		m.addQuad(b0, b1, b2, b3)

		// Top cap (+Y).
		t0 := m.addVertex(x0, ty0, zPos+halfD, 0, 1, 0, x0*0.4, 0)
		t1 := m.addVertex(x1, ty1, zPos+halfD, 0, 1, 0, x1*0.4, 0)
		t2 := m.addVertex(x1, ty1, zPos-halfD, 0, 1, 0, x1*0.4, 1)
		t3 := m.addVertex(x0, ty0, zPos-halfD, 0, 1, 0, x0*0.4, 1)
		m.addQuad(t0, t1, t2, t3)
	}
}

// mctaAddSpandrelWallYZ fills solid masonry above a pointed arch in YZ plane up to topY.
func mctaAddSpandrelWallYZ(m *mctaSubmesh, halfSpan, rise, springY, topY, xPos, depth float64, segs int) {
	if topY <= springY+rise*0.2 {
		return
	}
	if segs%2 != 0 {
		segs++
	}
	halfD := depth * 0.5
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		z0, ay0 := mctaPointedArchPoint(halfSpan, rise, u0)
		z1, ay1 := mctaPointedArchPoint(halfSpan, rise, u1)
		y0 := springY + ay0
		y1 := springY + ay1
		ty0 := math.Max(topY, y0+0.02)
		ty1 := math.Max(topY, y1+0.02)

		// Right face (+X).
		r0 := m.addVertex(xPos+halfD, y0, z0, 1, 0, 0, z0*0.4, y0*0.4)
		r1 := m.addVertex(xPos+halfD, ty0, z0, 1, 0, 0, z0*0.4, ty0*0.4)
		r2 := m.addVertex(xPos+halfD, ty1, z1, 1, 0, 0, z1*0.4, ty1*0.4)
		r3 := m.addVertex(xPos+halfD, y1, z1, 1, 0, 0, z1*0.4, y1*0.4)
		m.addQuad(r0, r1, r2, r3)

		// Left face (-X).
		l0 := m.addVertex(xPos-halfD, y0, z0, -1, 0, 0, z0*0.4, y0*0.4)
		l1 := m.addVertex(xPos-halfD, y1, z1, -1, 0, 0, z1*0.4, y1*0.4)
		l2 := m.addVertex(xPos-halfD, ty1, z1, -1, 0, 0, z1*0.4, ty1*0.4)
		l3 := m.addVertex(xPos-halfD, ty0, z0, -1, 0, 0, z0*0.4, ty0*0.4)
		m.addQuad(l0, l1, l2, l3)

		// Top cap (+Y).
		t0 := m.addVertex(xPos+halfD, ty0, z0, 0, 1, 0, 0, z0*0.4)
		t1 := m.addVertex(xPos-halfD, ty0, z0, 0, 1, 0, 1, z0*0.4)
		t2 := m.addVertex(xPos-halfD, ty1, z1, 0, 1, 0, 1, z1*0.4)
		t3 := m.addVertex(xPos+halfD, ty1, z1, 0, 1, 0, 0, z1*0.4)
		m.addQuad(t0, t1, t2, t3)
	}
}

func mctaAddGlassSectorXY(m *mctaSubmesh, cx, cy, cz, r0, r1, ang0, ang1, thick float64) {
	steps := 4
	if ang1-ang0 > math.Pi*0.5 {
		steps = 16
	}
	halfT := thick * 0.5
	for i := 0; i < steps; i++ {
		a0 := ang0 + (ang1-ang0)*float64(i)/float64(steps)
		a1 := ang0 + (ang1-ang0)*float64(i+1)/float64(steps)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		x00, y00 := cx+c0*r0, cy+s0*r0
		x10, y10 := cx+c0*r1, cy+s0*r1
		x11, y11 := cx+c1*r1, cy+s1*r1
		x01, y01 := cx+c1*r0, cy+s1*r0

		// Front glass face (+Z).
		f0 := m.addVertex(x00, y00, cz+halfT, 0, 0, 1, 0.5+c0*0.2, 0.5+s0*0.2)
		f1 := m.addVertex(x10, y10, cz+halfT, 0, 0, 1, 0.5+c0*0.5, 0.5+s0*0.5)
		f2 := m.addVertex(x11, y11, cz+halfT, 0, 0, 1, 0.5+c1*0.5, 0.5+s1*0.5)
		f3 := m.addVertex(x01, y01, cz+halfT, 0, 0, 1, 0.5+c1*0.2, 0.5+s1*0.2)
		m.addQuad(f0, f1, f2, f3)

		// Back glass face (-Z).
		b0 := m.addVertex(x00, y00, cz-halfT, 0, 0, -1, 0.5+c0*0.2, 0.5+s0*0.2)
		b1 := m.addVertex(x01, y01, cz-halfT, 0, 0, -1, 0.5+c1*0.2, 0.5+s1*0.2)
		b2 := m.addVertex(x11, y11, cz-halfT, 0, 0, -1, 0.5+c1*0.5, 0.5+s1*0.5)
		b3 := m.addVertex(x10, y10, cz-halfT, 0, 0, -1, 0.5+c0*0.5, 0.5+s0*0.5)
		m.addQuad(b0, b1, b2, b3)
	}
}

// -----------------------------------------------------------------------------
// Low-Level Procedural Mesh Primitives
// -----------------------------------------------------------------------------

func mctaAddTorusXY(m *mctaSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	ring := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		ring[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			b := v * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			rr := majorR + minorR*cb
			px := cx + rr*ca
			py := cy + rr*sa
			pz := cz + minorR*sb
			nx, ny, nz := cb*ca, cb*sa, sb
			ring[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u*4.0, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(ring[i][j], ring[i+1][j], ring[i+1][j+1], ring[i][j+1])
		}
	}
}

func mctaAddTorusYZ(m *mctaSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	ring := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		ring[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			b := v * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			rr := majorR + minorR*cb
			px := cx + minorR*sb
			py := cy + rr*sa
			pz := cz + rr*ca
			nx, ny, nz := sb, cb*sa, cb*ca
			ring[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u*4.0, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(ring[i][j], ring[i][j+1], ring[i+1][j+1], ring[i+1][j])
		}
	}
}

func mctaAddPolygonPrism(m *mctaSubmesh, cx, baseY, cz, rBot, rTop, h float64, sides int, angleOffset float64) {
	if sides < 3 || h <= 0 {
		return
	}
	topY := baseY + h
	slope := (rBot - rTop) / h
	for i := 0; i < sides; i++ {
		a0 := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
		a1 := angleOffset + float64(i+1)/float64(sides)*2.0*math.Pi
		am := (a0 + a1) * 0.5
		nx, ny, nz := mctaNormalize3(math.Cos(am), slope, math.Sin(am))

		x0b, z0b := cx+math.Cos(a0)*rBot, cz+math.Sin(a0)*rBot
		x1b, z1b := cx+math.Cos(a1)*rBot, cz+math.Sin(a1)*rBot
		x1t, z1t := cx+math.Cos(a1)*rTop, cz+math.Sin(a1)*rTop
		x0t, z0t := cx+math.Cos(a0)*rTop, cz+math.Sin(a0)*rTop

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		v0 := m.addVertex(x0b, baseY, z0b, nx, ny, nz, u0, 0)
		v1 := m.addVertex(x1b, baseY, z1b, nx, ny, nz, u1, 0)
		v2 := m.addVertex(x1t, topY, z1t, nx, ny, nz, u1, h*0.5)
		v3 := m.addVertex(x0t, topY, z0t, nx, ny, nz, u0, h*0.5)
		m.addQuad(v0, v3, v2, v1)
	}
	// Top and bottom caps.
	if rTop > 1e-6 {
		cTop := m.addVertex(cx, topY, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			a1 := angleOffset + float64(i+1)/float64(sides)*2.0*math.Pi
			p0 := m.addVertex(cx+math.Cos(a0)*rTop, topY, cz+math.Sin(a0)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			p1 := m.addVertex(cx+math.Cos(a1)*rTop, topY, cz+math.Sin(a1)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(cTop, p1, p0)
		}
	}
	if rBot > 1e-6 {
		cBot := m.addVertex(cx, baseY, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			a1 := angleOffset + float64(i+1)/float64(sides)*2.0*math.Pi
			p0 := m.addVertex(cx+math.Cos(a0)*rBot, baseY, cz+math.Sin(a0)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			p1 := m.addVertex(cx+math.Cos(a1)*rBot, baseY, cz+math.Sin(a1)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(cBot, p0, p1)
		}
	}
}

func mctaAddSphere(m *mctaSubmesh, cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		rings[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mctaNormalize3(dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6))
			rings[i][j] = m.addVertex(cx+rx*dx, cy+ry*dy, cz+rz*dz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

func mctaAddTube(m *mctaSubmesh, pts [][3]float64, radii []float64, radialSegs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var dx, dy, dz float64
		switch {
		case i == 0:
			dx, dy, dz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		case i == n-1:
			dx, dy, dz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		default:
			dx, dy, dz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz := mctaNormalize3(dx, dy, dz)
		tangents[i] = [3]float64{tx, ty, tz}
	}

	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	nx, ny, nz := mctaNormalize3(mctaCross(ref[0], ref[1], ref[2], tangents[0][0], tangents[0][1], tangents[0][2]))
	bx, by, bz := mctaNormalize3(mctaCross(tangents[0][0], tangents[0][1], tangents[0][2], nx, ny, nz))

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		t := tangents[i]
		if i > 0 {
			dot := nx*t[0] + ny*t[1] + nz*t[2]
			nx, ny, nz = mctaNormalize3(nx-dot*t[0], ny-dot*t[1], nz-dot*t[2])
			bx, by, bz = mctaNormalize3(mctaCross(t[0], t[1], t[2], nx, ny, nz))
		}
		r := radii[i]
		v := float64(i) / float64(n-1)
		rings[i] = make([]uint32, radialSegs+1)
		for s := 0; s <= radialSegs; s++ {
			u := float64(s) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := nx*ca + bx*sa
			dy := ny*ca + by*sa
			dz := nz*ca + bz*sa
			rings[i][s] = m.addVertex(
				pts[i][0]+r*dx, pts[i][1]+r*dy, pts[i][2]+r*dz,
				dx, dy, dz,
				u, v,
			)
		}
	}

	for i := 0; i < n-1; i++ {
		for s := 0; s < radialSegs; s++ {
			m.addQuad(rings[i][s], rings[i][s+1], rings[i+1][s+1], rings[i+1][s])
		}
	}
	if capStart && radii[0] > 1e-6 {
		t := tangents[0]
		center := m.addVertex(pts[0][0], pts[0][1], pts[0][2], -t[0], -t[1], -t[2], 0.5, 0.5)
		for s := 0; s < radialSegs; s++ {
			m.addTri(center, rings[0][s+1], rings[0][s])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		t := tangents[n-1]
		center := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], t[0], t[1], t[2], 0.5, 0.5)
		for s := 0; s < radialSegs; s++ {
			m.addTri(center, rings[n-1][s], rings[n-1][s+1])
		}
	}
}

func mctaAddCylinder(m *mctaSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	mctaAddTube(m, [][3]float64{{x0, y0, z0}, {x1, y1, z1}}, []float64{r0, r1}, segs, cap0, cap1)
}

func mctaAddBox(m *mctaSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
		u [2]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [2]float64{sx, sy}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [2]float64{sx, sy}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [2]float64{sz, sy}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [2]float64{sz, sy}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [2]float64{sx, sz}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [2]float64{sx, sz}},
	}
	baseUV := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mctaRotateEuler(f.n[0], f.n[1], f.n[2], rotX, rotY, rotZ)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mctaRotateEuler(f.v[i][0], f.v[i][1], f.v[i][2], rotX, rotY, rotZ)
			idx[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, baseUV[i][0]*f.u[0]*0.5, baseUV[i][1]*f.u[1]*0.5)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mctaRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mctaCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mctaNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mctaCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mctaMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mctaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcathedralarch-*.tmp")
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
