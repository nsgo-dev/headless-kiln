package meshwa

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
	mwclDefaultPreset = "office"
	mwclDefaultScale  = 1.0
	mwclDefaultCups   = true
	mwclDefaultLevel  = 0.72
	mwclDefaultColor  = ""
	mwclDefaultSeed   = int64(1)

	mwclMinLevel = 0.2
	mwclMaxLevel = 0.95
)

var MeshwatercoolerCommand = &clikit.Command{
	Name:    "meshwatercooler",
	Summary: "Generate procedural water cooler, drinking fountain, bottle-filler station, vintage crock, and spare jug rack GLBs (office, fountain, bottlefiller, modern, vintage, rack)",
	Define:  mwclDefine,
}

type mwclOptions struct {
	Preset string
	Scale  float64
	Cups   bool
	Level  float64
	Color  string
	Seed   int64
}

type mwclReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Cups      bool       `json:"cups"`
	Level     float64    `json:"level"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwclResult struct {
	clikit.Result
	mwclReport
}

func mwclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		cups    bool
		level   float64
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwclDefaultPreset, "water cooler `style`: office, fountain, bottlefiller, modern, vintage, or rack; kiln gen mesh waterfountain is the full version of fountain")
	fs.Float64Var(&scale, "scale", mwclDefaultScale, "uniform model `scale` factor (> 0)")
	fs.BoolVar(&cups, "cups", mwclDefaultCups, "include side paper-cup dispenser tube and wastebasket")
	fs.Float64Var(&level, "level", mwclDefaultLevel, "water fill `level` inside translucent jug (0.2..0.95)")
	fs.StringVar(&color, "color", mwclDefaultColor, "cabinet `color` scheme: white, black, steel, or beige (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwclDefaultSeed, "deterministic PRNG `seed` for bubbles and prop micro-variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh watercooler takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh watercooler needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwclValidPreset(preset) {
			return clikit.Usagef("-style must be office, fountain, bottlefiller, modern, vintage, or rack, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if math.IsNaN(level) || math.IsInf(level, 0) || level < mwclMinLevel || level > mwclMaxLevel {
			return clikit.Usagef("-level must be in [%.2f, %.2f], got %v", mwclMinLevel, mwclMaxLevel, level)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mwclValidColor(color) {
			return clikit.Usagef("-color must be white, black, steel, or beige, got %q", color)
		}

		opts := mwclOptions{
			Preset: preset,
			Scale:  scale,
			Cups:   cups,
			Level:  level,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mwclWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwclResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwatercooler"},
			mwclReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, cups=%t, level=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Cups, rep.Level, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwclValidPreset(preset string) bool {
	switch preset {
	case "office", "fountain", "bottlefiller", "modern", "vintage", "rack":
		return true
	default:
		return false
	}
}

func mwclValidColor(color string) bool {
	switch color {
	case "white", "black", "steel", "beige":
		return true
	default:
		return false
	}
}

func mwclDefaultColorForPreset(preset string) string {
	switch preset {
	case "fountain", "bottlefiller":
		return "steel"
	case "modern":
		return "black"
	case "vintage":
		return "beige"
	default:
		return "white"
	}
}

// ============================================================================
// Deterministic PRNG & color helpers (mwcl* prefix)
// ============================================================================

type mwclRNG struct {
	state uint64
}

func mwclNewRNG(seed int64) *mwclRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwclRNG{state: s}
}

func (r *mwclRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mwclRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(1<<53)
}

func (r *mwclRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mwclSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mwclRGBA(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mwclSRGBToLinear(r),
		Y: mwclSRGBToLinear(g),
		Z: mwclSRGBToLinear(b),
		W: float32(a),
	}
}

func mwclCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mwclCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwclCleanFloat(v[0]), mwclCleanFloat(v[1]), mwclCleanFloat(v[2])}
}

// ============================================================================
// Procedural mesh builder & material slots
// ============================================================================

type mwclSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwclBuilder struct {
	cabinet mwclSubmesh
	trim    mwclSubmesh
	chrome  mwclSubmesh
	jug     mwclSubmesh
	water   mwclSubmesh
	hot     mwclSubmesh
	cold    mwclSubmesh
	cups    mwclSubmesh
	led     mwclSubmesh
	rng     *mwclRNG
}

type mwclMatSlot struct {
	name string
	mesh *mwclSubmesh
	mat  scenemodel.Material
}

func mwclCabinetMaterial(colorName string, preset string) scenemodel.Material {
	switch colorName {
	case "black":
		return scenemodel.Material{
			Name:      "cabinet",
			BaseColor: mwclRGBA(0.11, 0.12, 0.14, 1.0),
			Metallic:  0.18,
			Roughness: 0.42,
		}
	case "steel":
		return scenemodel.Material{
			Name:      "cabinet",
			BaseColor: mwclRGBA(0.73, 0.76, 0.79, 1.0),
			Metallic:  0.84,
			Roughness: 0.28,
		}
	case "beige":
		rough := float32(0.36)
		coat := float32(0.0)
		if preset == "vintage" {
			rough = 0.22
			coat = 0.55
		}
		return scenemodel.Material{
			Name:               "cabinet",
			BaseColor:          mwclRGBA(0.90, 0.85, 0.74, 1.0),
			Metallic:           0.04,
			Roughness:          rough,
			Clearcoat:          coat,
			ClearcoatRoughness: 0.18,
		}
	default: // white
		return scenemodel.Material{
			Name:               "cabinet",
			BaseColor:          mwclRGBA(0.93, 0.94, 0.96, 1.0),
			Metallic:           0.05,
			Roughness:          0.32,
			Clearcoat:          0.25,
			ClearcoatRoughness: 0.22,
		}
	}
}

func mwclBuildScene(opts mwclOptions) (*scenemodel.Built, mwclReport, error) {
	if !mwclValidPreset(opts.Preset) {
		return nil, mwclReport{}, fmt.Errorf("gen mesh watercooler: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mwclReport{}, fmt.Errorf("gen mesh watercooler: invalid scale %v", opts.Scale)
	}
	if math.IsNaN(opts.Level) || math.IsInf(opts.Level, 0) || opts.Level < mwclMinLevel || opts.Level > mwclMaxLevel {
		return nil, mwclReport{}, fmt.Errorf("gen mesh watercooler: invalid level %v", opts.Level)
	}

	resolvedColor := opts.Color
	if resolvedColor == "" {
		resolvedColor = mwclDefaultColorForPreset(opts.Preset)
	} else if !mwclValidColor(resolvedColor) {
		return nil, mwclReport{}, fmt.Errorf("gen mesh watercooler: unsupported color %q", resolvedColor)
	}

	b := &mwclBuilder{
		rng: mwclNewRNG(opts.Seed),
	}

	switch opts.Preset {
	case "office":
		mwclBuildOffice(b, opts)
	case "fountain":
		mwclBuildFountain(b, opts)
	case "bottlefiller":
		mwclBuildBottleFiller(b, opts)
	case "modern":
		mwclBuildModern(b, opts)
	case "vintage":
		mwclBuildVintage(b, opts)
	case "rack":
		mwclBuildRack(b, opts)
	}

	allMeshes := []*mwclSubmesh{
		&b.cabinet, &b.trim, &b.chrome, &b.jug, &b.water, &b.hot, &b.cold, &b.cups, &b.led,
	}

	// Ground on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mwclReport{}, errors.New("gen mesh watercooler: builder produced empty geometry")
	}
	s := float32(opts.Scale)
	shiftY := float32(minY)
	for _, sm := range allMeshes {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: p.X * s,
				Y: (p.Y - shiftY) * s,
				Z: p.Z * s,
			}
		}
	}

	trimMat := scenemodel.Material{
		Name:      "trim",
		BaseColor: mwclRGBA(0.17, 0.19, 0.22, 1.0),
		Metallic:  0.22,
		Roughness: 0.52,
	}
	if opts.Preset == "vintage" {
		trimMat = scenemodel.Material{
			Name:      "trim",
			BaseColor: mwclRGBA(0.36, 0.22, 0.12, 1.0),
			Metallic:  0.03,
			Roughness: 0.46,
		}
	}

	chromeMat := scenemodel.Material{
		Name:      "chrome",
		BaseColor: mwclRGBA(0.84, 0.87, 0.90, 1.0),
		Metallic:  0.92,
		Roughness: 0.18,
	}
	if opts.Preset == "vintage" {
		chromeMat = scenemodel.Material{
			Name:      "chrome",
			BaseColor: mwclRGBA(0.80, 0.62, 0.24, 1.0),
			Metallic:  0.88,
			Roughness: 0.24,
		}
	}

	jugMat := scenemodel.Material{
		Name:               "jug",
		BaseColor:          mwclRGBA(0.56, 0.82, 0.97, 0.44),
		Metallic:           0.02,
		Roughness:          0.12,
		Clearcoat:          0.65,
		ClearcoatRoughness: 0.10,
		Transmission:       0.78,
		IOR:                1.50,
		AlphaMode:          render3d.AlphaBlend,
		DoubleSided:        true,
	}
	if opts.Preset == "vintage" {
		jugMat.BaseColor = mwclRGBA(0.72, 0.88, 0.84, 0.42)
		jugMat.IOR = 1.52
	}

	waterMat := scenemodel.Material{
		Name:         "water",
		BaseColor:    mwclRGBA(0.26, 0.68, 0.94, 0.68),
		Metallic:     0.0,
		Roughness:    0.08,
		Transmission: 0.72,
		IOR:          1.333,
		Emissive:     math3d.Vec3{X: 0.03, Y: 0.12, Z: 0.20},
		AlphaMode:    render3d.AlphaBlend,
	}

	hotMat := scenemodel.Material{
		Name:      "hot_accent",
		BaseColor: mwclRGBA(0.84, 0.18, 0.15, 1.0),
		Metallic:  0.08,
		Roughness: 0.30,
	}

	coldMat := scenemodel.Material{
		Name:      "cold_accent",
		BaseColor: mwclRGBA(0.13, 0.46, 0.84, 1.0),
		Metallic:  0.08,
		Roughness: 0.30,
	}

	cupsMat := scenemodel.Material{
		Name:      "cups",
		BaseColor: mwclRGBA(0.95, 0.94, 0.90, 1.0),
		Metallic:  0.0,
		Roughness: 0.78,
	}

	ledMat := scenemodel.Material{
		Name:      "led",
		BaseColor: mwclRGBA(0.20, 0.92, 0.45, 1.0),
		Metallic:  0.0,
		Roughness: 0.20,
		Emissive:  math3d.Vec3{X: 0.15, Y: 2.20, Z: 0.45},
	}
	if opts.Preset == "modern" {
		ledMat.BaseColor = mwclRGBA(0.45, 0.86, 1.0, 1.0)
		ledMat.Emissive = math3d.Vec3{X: 0.45, Y: 1.55, Z: 2.40}
	} else if opts.Preset == "office" || opts.Preset == "rack" {
		ledMat.BaseColor = mwclRGBA(0.28, 0.88, 0.48, 1.0)
		ledMat.Emissive = math3d.Vec3{X: 0.15, Y: 1.60, Z: 0.35}
	}

	slots := []mwclMatSlot{
		{name: "cabinet", mesh: &b.cabinet, mat: mwclCabinetMaterial(resolvedColor, opts.Preset)},
		{name: "trim", mesh: &b.trim, mat: trimMat},
		{name: "chrome", mesh: &b.chrome, mat: chromeMat},
		{name: "jug", mesh: &b.jug, mat: jugMat},
		{name: "water", mesh: &b.water, mat: waterMat},
		{name: "hot_accent", mesh: &b.hot, mat: hotMat},
		{name: "cold_accent", mesh: &b.cold, mat: coldMat},
		{name: "cups", mesh: &b.cups, mat: cupsMat},
		{name: "led", mesh: &b.led, mat: ledMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	usedMats := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		usedMats = append(usedMats, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("watercooler")
	if err := root.AddChild(node); err != nil {
		return nil, mwclReport{}, fmt.Errorf("gen mesh watercooler: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"watercooler": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "watercooler",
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

	rep := mwclReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Cups:      opts.Cups,
		Level:     opts.Level,
		Color:     resolvedColor,
		Seed:      opts.Seed,
		Materials: usedMats,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mwclCleanVec3(bMin),
		BoundsMax: mwclCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwclWriteGLB(outPath string, opts mwclOptions) (mwclReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwclReport{}, errors.New("gen mesh watercooler: output path is required")
	}

	built, rep, err := mwclBuildScene(opts)
	if err != nil {
		return mwclReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwclReport{}, fmt.Errorf("gen mesh watercooler: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwclReport{}, fmt.Errorf("gen mesh watercooler: mkdir: %w", err)
	}
	if err := mwclWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwclReport{}, fmt.Errorf("gen mesh watercooler: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwatercooler-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// ============================================================================
// Preset builders
// ============================================================================

// mwclBuildOffice constructs an iconic floor-standing breakroom water cooler
// with inverted 5-gallon ribbed polycarbonate jug, internal water level &
// bubbles, red-hot & blue-cold push paddles, recessed drip tray, and optional
// side paper-cup dispenser tube & wastebasket.
func mwclBuildOffice(b *mwclBuilder, opts mwclOptions) {
	mwclAddOfficeCoolerUnit(b, 0, 0, opts.Level, true)
	if opts.Cups {
		mwclAddSideCupDispenser(b, 0.175, 0.72, 0.02, 1.0)
		mwclAddWastebasket(b, 0.34, 0.0, 0.02)
	}
}

func mwclAddOfficeCoolerUnit(b *mwclBuilder, ox, oz, level float64, withLED bool) {
	// Four rubber leveling feet.
	for _, sx := range []float64{-0.135, 0.135} {
		for _, sz := range []float64{-0.135, 0.135} {
			mwclAddCylinder(&b.trim, ox+sx, 0.0, oz+sz, 0.020, 0.022, 0.024, 12, true, true)
		}
	}

	// Lower cabinet body (below dispensing alcove).
	mwclAddBox(&b.cabinet, ox, 0.33, oz, 0.34, 0.612, 0.34)
	// Lower storage cabinet door panel with subtle recess border & handle.
	mwclAddBox(&b.cabinet, ox, 0.28, oz+0.174, 0.29, 0.44, 0.012)
	mwclAddBox(&b.trim, ox, 0.28, oz+0.171, 0.302, 0.452, 0.006)
	mwclAddBox(&b.chrome, ox+0.115, 0.34, oz+0.184, 0.012, 0.095, 0.014)

	// Upper cabinet cheeks & back wall framing the recessed dispensing alcove.
	mwclAddBox(&b.cabinet, ox, 0.785, oz-0.065, 0.34, 0.30, 0.21)
	mwclAddBox(&b.cabinet, ox-0.138, 0.785, oz+0.085, 0.064, 0.30, 0.17)
	mwclAddBox(&b.cabinet, ox+0.138, 0.785, oz+0.085, 0.064, 0.30, 0.17)
	// Top crown cap & forehead bezel.
	mwclAddBox(&b.cabinet, ox, 0.945, oz, 0.348, 0.032, 0.348)
	mwclAddBox(&b.cabinet, ox, 0.895, oz+0.132, 0.34, 0.072, 0.078)

	// Recessed dark alcove liner.
	mwclAddBox(&b.trim, ox, 0.765, oz+0.042, 0.212, 0.23, 0.014)
	mwclAddBox(&b.trim, ox-0.104, 0.765, oz+0.105, 0.010, 0.23, 0.125)
	mwclAddBox(&b.trim, ox+0.104, 0.765, oz+0.105, 0.010, 0.23, 0.125)
	mwclAddBox(&b.trim, ox, 0.868, oz+0.105, 0.212, 0.012, 0.125)

	// Drip tray basin & chrome slotted grate.
	mwclAddBox(&b.trim, ox, 0.642, oz+0.135, 0.235, 0.028, 0.145)
	mwclAddBox(&b.chrome, ox, 0.658, oz+0.135, 0.215, 0.006, 0.125)
	for i := -3; i <= 3; i++ {
		mwclAddBox(&b.trim, ox+float64(i)*0.026, 0.661, oz+0.135, 0.008, 0.004, 0.095)
	}

	// Twin dispensing spigots (left: red hot, right: blue cold).
	mwclAddSpigot(&b.hot, &b.chrome, ox-0.052, 0.848, oz+0.105)
	mwclAddSpigot(&b.cold, &b.chrome, ox+0.052, 0.848, oz+0.105)

	// Rear condenser grille ribs.
	for i := 0; i < 6; i++ {
		y := 0.16 + float64(i)*0.095
		mwclAddBox(&b.trim, ox, y, oz-0.174, 0.26, 0.014, 0.012)
	}

	// Status LED indicators on top forehead bezel.
	if withLED {
		mwclAddCylinder(&b.led, ox-0.025, 0.902, oz+0.171, 0.006, 0.006, 0.006, 10, true, true)
		mwclAddCylinder(&b.hot, ox+0.025, 0.902, oz+0.171, 0.005, 0.005, 0.006, 10, true, true)
	}

	// Top bottle-seat collar ring.
	mwclAddCylinder(&b.trim, ox, 0.960, oz, 0.128, 0.118, 0.032, 24, true, true)
	mwclAddTorus(&b.chrome, ox, 0.992, oz, 0.114, 0.008, 24, 10, 1)

	// Inverted 5-gallon ribbed polycarbonate water jug + internal water & bubbles.
	mwclAddInvertedJug(b, ox, 0.965, oz, level, false)
}

func mwclAddSpigot(paddleMesh, chromeMesh *mwclSubmesh, x, y, z float64) {
	// Spigot housing block.
	mwclAddBox(chromeMesh, x, y, z, 0.032, 0.028, 0.044)
	// Downward chrome nozzle tip.
	mwclAddCylinder(chromeMesh, x, y-0.036, z+0.008, 0.007, 0.009, 0.026, 12, true, true)
	// Angled color-coded push paddle hanging below/behind nozzle.
	mwclAddRotBox(paddleMesh, x, y-0.058, z-0.006, 0.028, 0.062, 0.008, 0.16, 0, 0)
	// Color-coded top tap cap.
	mwclAddBox(paddleMesh, x, y+0.018, z+0.004, 0.026, 0.010, 0.032)
}

func mwclAddInvertedJug(b *mwclBuilder, cx, ySeat, cz, level float64, vintageGlass bool) {
	// Outer inverted 5-gallon bottle profile (radius, y offset from ySeat).
	var outer [][2]float64
	if vintageGlass {
		outer = [][2]float64{
			{0.034, 0.000},
			{0.034, 0.045},
			{0.042, 0.065},
			{0.092, 0.115},
			{0.128, 0.175},
			{0.136, 0.255},
			{0.134, 0.345},
			{0.122, 0.415},
			{0.095, 0.450},
			{0.000, 0.458},
		}
	} else {
		outer = [][2]float64{
			{0.032, 0.000},
			{0.032, 0.042},
			{0.048, 0.062},
			{0.118, 0.112},
			{0.134, 0.145},
			// Structural polycarbonate ribs
			{0.136, 0.180},
			{0.127, 0.194},
			{0.136, 0.208},
			{0.136, 0.255},
			{0.127, 0.269},
			{0.136, 0.283},
			{0.136, 0.330},
			{0.127, 0.344},
			{0.136, 0.358},
			{0.132, 0.415},
			{0.116, 0.448},
			{0.088, 0.462},
			{0.000, 0.456},
		}
	}
	mwclAddLathe(&b.jug, cx, ySeat, cz, outer, 28)

	// Internal water volume scaled by level (0.2..0.95).
	yBot := 0.045
	yTopMax := 0.432
	yWaterTop := yBot + (yTopMax-yBot)*level

	inner := make([][2]float64, 0, 10)
	inner = append(inner, [2]float64{0.000, yBot})
	inner = append(inner, [2]float64{0.028, yBot})
	if yWaterTop > 0.068 {
		inner = append(inner, [2]float64{0.044, 0.065})
	}
	if yWaterTop > 0.118 {
		inner = append(inner, [2]float64{0.112, 0.114})
	}
	if yWaterTop > 0.155 {
		inner = append(inner, [2]float64{0.124, 0.150})
	}
	// Interpolate top radius cleanly to avoid poking through the shoulder/crown.
	rTop := mwclJugInnerRadiusAt(yWaterTop, vintageGlass)
	inner = append(inner, [2]float64{rTop, yWaterTop})
	// Subtle meniscus rim.
	inner = append(inner, [2]float64{rTop * 0.92, yWaterTop - 0.004})
	inner = append(inner, [2]float64{0.000, yWaterTop - 0.004})
	mwclAddLathe(&b.water, cx, ySeat, cz, inner, 24)

	// Deterministic rising air bubbles inside the water volume.
	bubbleCount := 5 + int(level*5)
	for i := 0; i < bubbleCount; i++ {
		by := b.rng.rangeF(yBot+0.03, yWaterTop-0.02)
		maxR := mwclJugInnerRadiusAt(by, vintageGlass) * 0.72
		if maxR < 0.015 {
			maxR = 0.015
		}
		rad := b.rng.rangeF(0.0, maxR)
		ang := b.rng.rangeF(0, 2*math.Pi)
		br := b.rng.rangeF(0.005, 0.012)
		mwclAddSphere(&b.water, cx+math.Cos(ang)*rad, ySeat+by, cz+math.Sin(ang)*rad, br, br*0.88, br, 6, 10)
	}
}

func mwclJugInnerRadiusAt(y float64, vintageGlass bool) float64 {
	if y <= 0.065 {
		return 0.036
	}
	if y < 0.145 {
		t := (y - 0.065) / 0.080
		return 0.036 + t*(0.122-0.036)
	}
	if y <= 0.385 {
		if vintageGlass {
			return 0.124
		}
		return 0.121
	}
	t := (y - 0.385) / (0.445 - 0.385)
	if t > 1 {
		t = 1
	}
	return 0.121*(1-t) + 0.072*t
}

func mwclAddSideCupDispenser(b *mwclBuilder, x, yMid, z, sideSign float64) {
	// Mounting bracket connecting to cabinet side.
	mwclAddBox(&b.chrome, x+sideSign*0.020, yMid+0.07, z, 0.040, 0.024, 0.036)
	mwclAddBox(&b.chrome, x+sideSign*0.020, yMid-0.07, z, 0.040, 0.024, 0.036)

	tubeX := x + sideSign*0.048
	// Outer translucent/chrome dispenser tube.
	mwclAddCylinder(&b.jug, tubeX, yMid-0.16, z, 0.038, 0.038, 0.34, 18, false, false)
	// Top flip cap & bottom gripping collar.
	mwclAddCylinder(&b.trim, tubeX, yMid+0.178, z, 0.042, 0.040, 0.020, 18, true, true)
	mwclAddCylinder(&b.chrome, tubeX, yMid-0.175, z, 0.041, 0.041, 0.022, 18, true, true)

	// Stacked white paper cone cups visible inside and protruding at the bottom.
	mwclAddCylinder(&b.cups, tubeX, yMid-0.15, z, 0.032, 0.032, 0.28, 16, true, true)
	mwclAddCylinder(&b.cups, tubeX, yMid-0.235, z, 0.004, 0.033, 0.068, 16, true, true)
}

func mwclAddWastebasket(b *mwclBuilder, cx, yBase, cz float64) {
	// Tapered cylindrical office wastebasket.
	binProfile := [][2]float64{
		{0.000, 0.000},
		{0.095, 0.000},
		{0.118, 0.280},
		{0.124, 0.292},
		{0.114, 0.292},
		{0.090, 0.012},
		{0.000, 0.012},
	}
	mwclAddLathe(&b.trim, cx, yBase, cz, binProfile, 20)

	// A couple of discarded paper cone cups resting inside.
	ang1 := b.rng.rangeF(0, 2*math.Pi)
	mwclAddRotBox(&b.cups, cx+math.Cos(ang1)*0.03, yBase+0.05, cz+math.Sin(ang1)*0.03, 0.055, 0.070, 0.055, 0.45, ang1, 0.25)
	ang2 := ang1 + 2.1
	mwclAddRotBox(&b.cups, cx+math.Cos(ang2)*0.035, yBase+0.07, cz+math.Sin(ang2)*0.035, 0.050, 0.065, 0.050, -0.35, ang2, 0.40)
}

// mwclBuildFountain constructs a classic school/corridor stainless-steel
// drinking water fountain with curved basin, chrome bubbler spout, and push bar.
func mwclBuildFountain(b *mwclBuilder, opts mwclOptions) {
	mwclAddFountainPedestal(b, 0, 0, 0.90)
	if opts.Cups {
		mwclAddSideCupDispenser(b, 0.22, 0.72, -0.02, 1.0)
		mwclAddWastebasket(b, 0.39, 0.0, 0.04)
	}
}

func mwclAddFountainPedestal(b *mwclBuilder, ox, oz, basinH float64) {
	// Floor plinth & louvered stainless pedestal.
	mwclAddBox(&b.trim, ox, 0.022, oz-0.02, 0.42, 0.044, 0.36)
	mwclAddBox(&b.cabinet, ox, basinH*0.5+0.01, oz-0.02, 0.40, basinH-0.06, 0.34)
	// Rear wall mounting plate / backsplash.
	mwclAddBox(&b.cabinet, ox, basinH*0.5+0.10, oz-0.195, 0.44, basinH+0.16, 0.024)

	// Side ventilation louvers.
	for i := 0; i < 6; i++ {
		y := 0.20 + float64(i)*0.045
		mwclAddBox(&b.trim, ox-0.203, y, oz-0.02, 0.008, 0.014, 0.20)
		mwclAddBox(&b.trim, ox+0.203, y, oz-0.02, 0.008, 0.014, 0.20)
	}

	// Curved basin housing & recessed bowl at top of pedestal.
	basinY := basinH - 0.02
	mwclAddBox(&b.cabinet, ox, basinY, oz+0.04, 0.44, 0.11, 0.42)
	// Sculpted elliptical/circular stainless basin bowl.
	bowlProfile := [][2]float64{
		{0.000, -0.042},
		{0.040, -0.042},
		{0.115, -0.026},
		{0.165, 0.006},
		{0.185, 0.020},
		{0.195, 0.020},
		{0.195, 0.004},
		{0.168, -0.016},
		{0.000, -0.048},
	}
	mwclAddLathe(&b.chrome, ox, basinY+0.048, oz+0.04, bowlProfile, 24)
	// Drain strainer disk.
	mwclAddCylinder(&b.trim, ox, basinY+0.006, oz+0.04, 0.028, 0.028, 0.006, 14, true, true)

	// Chrome bubbler spout with protective mouthguard arch.
	spoutX := ox + 0.115
	spoutY := basinY + 0.056
	spoutZ := oz + 0.155
	mwclAddCylinder(&b.chrome, spoutX, spoutY, spoutZ, 0.018, 0.015, 0.034, 14, true, true)
	mwclAddCylinderAxis(&b.chrome,
		math3d.Vec3{X: float32(spoutX), Y: float32(spoutY + 0.028), Z: float32(spoutZ)},
		math3d.Vec3{X: float32(spoutX - 0.045), Y: float32(spoutY + 0.068), Z: float32(spoutZ - 0.042)},
		0.010, 0.008, 12, true, true)
	// Mouthguard arch over bubbler nozzle.
	mwclAddTorus(&b.chrome, spoutX-0.022, spoutY+0.055, spoutZ-0.020, 0.026, 0.005, 16, 8, 2)

	// Subtle translucent water arc inside the basin.
	mwclAddCylinderAxis(&b.water,
		math3d.Vec3{X: float32(spoutX - 0.045), Y: float32(spoutY + 0.068), Z: float32(spoutZ - 0.042)},
		math3d.Vec3{X: float32(ox), Y: float32(basinY + 0.015), Z: float32(oz + 0.04)},
		0.0035, 0.0025, 8, true, true)

	// Front stainless push bar + side push pads.
	mwclAddBox(&b.chrome, ox, basinY-0.015, oz+0.258, 0.24, 0.044, 0.018)
	mwclAddBox(&b.trim, ox, basinY-0.015, oz+0.250, 0.252, 0.054, 0.008)
	mwclAddBox(&b.chrome, ox-0.224, basinY-0.015, oz+0.06, 0.014, 0.042, 0.14)
	mwclAddBox(&b.chrome, ox+0.224, basinY-0.015, oz+0.06, 0.014, 0.042, 0.14)
}

// mwclBuildBottleFiller constructs a modern dual-height stainless hydration
// station with a recessed sensor bottle-filler alcove and green filter LED.
func mwclBuildBottleFiller(b *mwclBuilder, opts mwclOptions) {
	// Left high station (x = -0.22) with bottle-filler tower above fountain.
	mwclAddFountainPedestal(b, -0.22, 0.0, 0.92)
	// Right ADA low companion fountain (x = +0.24).
	mwclAddFountainPedestal(b, 0.24, 0.0, 0.74)

	// Tall brushed-steel bottle-filler tower mounted above the left station.
	tx := -0.22
	mwclAddBox(&b.cabinet, tx, 1.32, -0.14, 0.44, 0.64, 0.14)
	// Recessed dark sensor alcove.
	mwclAddBox(&b.trim, tx, 1.24, -0.072, 0.26, 0.36, 0.032)
	// Alcove drip deck.
	mwclAddBox(&b.chrome, tx, 1.06, -0.045, 0.27, 0.016, 0.085)
	// Overhead bottle filler chrome nozzle.
	mwclAddCylinder(&b.chrome, tx, 1.385, -0.045, 0.014, 0.018, 0.032, 14, true, true)
	// Hands-free IR sensor window.
	mwclAddBox(&b.cold, tx, 1.32, -0.054, 0.065, 0.026, 0.008)

	// Digital bottle-counter display panel & glowing green filter status LED.
	mwclAddBox(&b.trim, tx, 1.52, -0.068, 0.34, 0.11, 0.014)
	mwclAddBox(&b.led, tx-0.09, 1.52, -0.060, 0.036, 0.022, 0.008)
	mwclAddBox(&b.cold, tx+0.04, 1.52, -0.060, 0.14, 0.036, 0.008)

	if opts.Cups {
		mwclAddSideCupDispenser(b, 0.46, 0.74, -0.02, 1.0)
		mwclAddWastebasket(b, 0.62, 0.0, 0.04)
	}
}

// mwclBuildModern constructs a sleek matte-black bottom-loading corporate
// water dispenser with capacitive touch buttons and a glowing LED alcove.
func mwclBuildModern(b *mwclBuilder, opts mwclOptions) {
	// Recessed shadow plinth base.
	mwclAddBox(&b.trim, 0, 0.018, 0, 0.31, 0.036, 0.33)
	// Lower bottom-loading cabinet tower.
	mwclAddBox(&b.cabinet, 0, 0.34, 0, 0.34, 0.608, 0.36)
	// Sleek flush lower bottle-bay door with vertical chrome accent bar.
	mwclAddBox(&b.cabinet, 0, 0.32, 0.183, 0.31, 0.52, 0.010)
	mwclAddBox(&b.chrome, 0.142, 0.32, 0.189, 0.010, 0.48, 0.008)

	// Upper tower cheeks & back wall around tall illuminated dispensing alcove.
	mwclAddBox(&b.cabinet, 0, 0.84, -0.07, 0.34, 0.392, 0.22)
	mwclAddBox(&b.cabinet, -0.145, 0.84, 0.095, 0.050, 0.392, 0.17)
	mwclAddBox(&b.cabinet, 0.145, 0.84, 0.095, 0.050, 0.392, 0.17)
	// Beveled top cap & angled touch-control forehead.
	mwclAddBox(&b.cabinet, 0, 1.056, 0, 0.344, 0.042, 0.364)
	mwclAddRotBox(&b.trim, 0, 1.015, 0.155, 0.30, 0.068, 0.048, -0.32, 0, 0)

	// Alcove back & glowing LED light bar at top of alcove.
	mwclAddBox(&b.trim, 0, 0.815, 0.045, 0.24, 0.31, 0.012)
	mwclAddBox(&b.led, 0, 0.962, 0.105, 0.20, 0.012, 0.024)

	// Single multi-temperature chrome dispensing spout.
	mwclAddCylinder(&b.chrome, 0, 0.915, 0.115, 0.012, 0.016, 0.045, 16, true, true)
	// Stainless drip tray & perforated grate.
	mwclAddBox(&b.trim, 0, 0.654, 0.135, 0.242, 0.024, 0.14)
	mwclAddBox(&b.chrome, 0, 0.668, 0.135, 0.228, 0.006, 0.125)

	// Three capacitive touch buttons on angled bezel: hot (red), ambient (chrome), cold (blue).
	mwclAddCylinder(&b.hot, -0.075, 1.016, 0.174, 0.014, 0.014, 0.008, 16, true, true)
	mwclAddCylinder(&b.chrome, 0.000, 1.016, 0.174, 0.014, 0.014, 0.008, 16, true, true)
	mwclAddCylinder(&b.cold, 0.075, 1.016, 0.174, 0.014, 0.014, 0.008, 16, true, true)

	// Side chrome decorative inlay strips.
	mwclAddBox(&b.chrome, -0.172, 0.56, 0.12, 0.006, 0.92, 0.012)
	mwclAddBox(&b.chrome, 0.172, 0.56, 0.12, 0.006, 0.92, 0.012)

	if opts.Cups {
		mwclAddSideCupDispenser(b, 0.172, 0.78, 0.02, 1.0)
		mwclAddWastebasket(b, 0.34, 0.0, 0.02)
	}
}

// mwclBuildVintage constructs a retro 1950s glazed cream ceramic crock dispenser
// on a splayed wooden tripod stand with brass spigot and glass demijohn bottle.
func mwclBuildVintage(b *mwclBuilder, opts mwclOptions) {
	// Wooden tripod stand: 3 splayed turned legs + upper & lower wooden rings.
	ringH := 0.62
	shelfH := 0.24
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		bx := math.Cos(ang) * 0.21
		bz := math.Sin(ang) * 0.21
		tx := math.Cos(ang) * 0.145
		tz := math.Sin(ang) * 0.145
		mwclAddCylinderAxis(&b.trim,
			math3d.Vec3{X: float32(bx), Y: 0.0, Z: float32(bz)},
			math3d.Vec3{X: float32(tx), Y: float32(ringH), Z: float32(tz)},
			0.022, 0.018, 12, true, true)
	}
	// Upper wooden cradle ring & lower round shelf.
	mwclAddTorus(&b.trim, 0, ringH, 0, 0.152, 0.018, 28, 10, 1)
	mwclAddCylinder(&b.trim, 0, shelfH, 0, 0.175, 0.175, 0.020, 24, true, true)

	// Glazed ceramic crock reservoir (lathed silhouette with decorative ribs).
	crockProfile := [][2]float64{
		{0.000, 0.000},
		{0.128, 0.000},
		{0.144, 0.030},
		{0.156, 0.095},
		{0.160, 0.175},
		{0.154, 0.245},
		{0.162, 0.268},
		{0.146, 0.285},
		{0.118, 0.285},
		{0.112, 0.265},
		{0.000, 0.265},
	}
	mwclAddLathe(&b.cabinet, 0, ringH-0.01, 0, crockProfile, 28)

	// Decorative blue & chrome ceramic glaze bands around the crock.
	mwclAddTorus(&b.cold, 0, ringH+0.12, 0, 0.157, 0.005, 28, 8, 1)
	mwclAddTorus(&b.cold, 0, ringH+0.145, 0, 0.158, 0.004, 28, 8, 1)

	// Front-mounted turned brass spigot (uses chrome slot tinted brass for vintage).
	spigotY := ringH + 0.068
	mwclAddCylinderAxis(&b.chrome,
		math3d.Vec3{X: 0, Y: float32(spigotY), Z: 0.145},
		math3d.Vec3{X: 0, Y: float32(spigotY), Z: 0.225},
		0.016, 0.013, 14, true, true)
	// Downward spout tip & turned lever handle.
	mwclAddCylinder(&b.chrome, 0, spigotY-0.036, 0.218, 0.009, 0.012, 0.036, 12, true, true)
	mwclAddCylinder(&b.chrome, 0, spigotY+0.010, 0.195, 0.007, 0.007, 0.036, 10, true, true)
	mwclAddRotBox(&b.hot, 0, spigotY+0.048, 0.205, 0.018, 0.010, 0.048, -0.15, 0, 0)

	// Inverted vintage glass demijohn water bottle & water volume.
	mwclAddInvertedJug(b, 0, ringH+0.265, 0, opts.Level, true)

	if opts.Cups {
		mwclAddSideCupDispenser(b, 0.165, ringH+0.16, 0.0, 1.0)
		mwclAddWastebasket(b, 0.36, 0.0, 0.02)
	}
}

// mwclBuildRack constructs a breakroom steel storage rack holding 3 spare
// translucent blue 5-gallon water jugs beside an office water cooler.
func mwclBuildRack(b *mwclBuilder, opts mwclOptions) {
	// Left side: full office water cooler.
	mwclAddOfficeCoolerUnit(b, -0.26, 0.0, opts.Level, true)

	// Right side: 3-tier heavy-duty steel jug rack.
	rx := 0.22
	rackW := 0.34
	rackD := 0.36
	rackH := 1.18

	// Four vertical steel corner posts with rubber feet.
	for _, sx := range []float64{-rackW * 0.5, rackW * 0.5} {
		for _, sz := range []float64{-rackD * 0.5, rackD * 0.5} {
			mwclAddCylinder(&b.trim, rx+sx, 0.0, sz, 0.018, 0.018, 0.022, 10, true, true)
			mwclAddBox(&b.trim, rx+sx, rackH*0.5+0.01, sz, 0.024, rackH, 0.024)
		}
	}
	// Top & bottom frame rails.
	for _, fy := range []float64{0.05, rackH} {
		mwclAddBox(&b.trim, rx, fy, -rackD*0.5, rackW, 0.022, 0.022)
		mwclAddBox(&b.trim, rx, fy, rackD*0.5, rackW, 0.022, 0.022)
		mwclAddBox(&b.trim, rx-rackW*0.5, fy, 0, 0.022, 0.022, rackD)
		mwclAddBox(&b.trim, rx+rackW*0.5, fy, 0, 0.022, 0.022, rackD)
	}

	// Three horizontal cradle shelves holding 3 spare 5-gallon water jugs.
	tierYs := []float64{0.20, 0.56, 0.92}
	for _, ty := range tierYs {
		// Twin cradle rails supporting each jug horizontally.
		mwclAddBox(&b.chrome, rx-0.085, ty-0.125, 0, 0.018, 0.018, rackD)
		mwclAddBox(&b.chrome, rx+0.085, ty-0.125, 0, 0.018, 0.018, rackD)
		mwclAddBox(&b.trim, rx, ty-0.135, -rackD*0.5, rackW, 0.018, 0.018)
		mwclAddBox(&b.trim, rx, ty-0.135, rackD*0.5, rackW, 0.018, 0.018)

		mwclAddHorizontalSpareJug(b, rx, ty, 0.0, opts.Level)
	}

	if opts.Cups {
		mwclAddSideCupDispenser(b, -0.435, 0.72, 0.02, -1.0)
		mwclAddWastebasket(b, -0.60, 0.0, 0.02)
	}
}

func mwclAddHorizontalSpareJug(b *mwclBuilder, cx, cy, cz, level float64) {
	// Horizontal jug oriented along +Z (neck facing forward +Z).
	pBack := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz - 0.19)}
	pMid := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.10)}
	pShoulder := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.18)}
	pNeck := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.23)}

	mwclAddCylinderAxis(&b.jug, pBack, pMid, 0.128, 0.128, 22, true, false)
	mwclAddCylinderAxis(&b.jug, pMid, pShoulder, 0.128, 0.044, 22, false, false)
	mwclAddCylinderAxis(&b.jug, pShoulder, pNeck, 0.036, 0.034, 16, false, true)

	// Decorative blue snap cap on the spare jug neck.
	pCapEnd := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.255)}
	mwclAddCylinderAxis(&b.cold, pNeck, pCapEnd, 0.039, 0.039, 16, true, true)

	// Inner water cylinder scaled in radius/height by level.
	wR := 0.045 + 0.072*level
	wY := cy - (0.118 - wR)
	mwclAddCylinderAxis(&b.water,
		math3d.Vec3{X: float32(cx), Y: float32(wY), Z: float32(cz - 0.175)},
		math3d.Vec3{X: float32(cx), Y: float32(wY), Z: float32(cz + 0.095)},
		wR, wR, 18, true, true)
}

// ============================================================================
// Low-level procedural geometry primitives (mwcl* prefix)
// ============================================================================

func mwclAddQuad(m *mwclSubmesh, p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mwclAddBox(m *mwclSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mwclAddRotBox(m, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mwclRotateXYZ(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mwclAddRotBox(m *mwclSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	center := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	faces := []struct {
		v [4]math3d.Vec3
		n math3d.Vec3
	}{
		// +Z
		{[4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}, math3d.Vec3{Z: 1}},
		// -Z
		{[4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}, math3d.Vec3{Z: -1}},
		// +X
		{[4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}, math3d.Vec3{X: 1}},
		// -X
		{[4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}, math3d.Vec3{X: -1}},
		// +Y
		{[4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}, math3d.Vec3{Y: 1}},
		// -Y
		{[4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}, math3d.Vec3{Y: -1}},
	}

	uv0 := math3d.Vec2{X: 0, Y: 0}
	uv1 := math3d.Vec2{X: 1, Y: 0}
	uv2 := math3d.Vec2{X: 1, Y: 1}
	uv3 := math3d.Vec2{X: 0, Y: 1}

	for _, f := range faces {
		n := mwclRotateXYZ(f.n, rx, ry, rz)
		var p [4]math3d.Vec3
		for i := 0; i < 4; i++ {
			rv := mwclRotateXYZ(f.v[i], rx, ry, rz)
			p[i] = math3d.Vec3{X: rv.X + center.X, Y: rv.Y + center.Y, Z: rv.Z + center.Z}
		}
		mwclAddQuad(m, p[0], p[1], p[2], p[3], n, uv0, uv1, uv2, uv3)
	}
}

func mwclAddCylinder(m *mwclSubmesh, cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	slope := (rBottom - rTop) / height
	nLen := math.Hypot(1.0, slope)
	ny := float32(slope / nLen)
	nr := float32(1.0 / nLen)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca) * nr, Y: ny, Z: float32(sa) * nr}
		m.positions = append(m.positions,
			math3d.Vec3{X: float32(cx + rBottom*ca), Y: float32(y0), Z: float32(cz + rBottom*sa)},
			math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if capBottom && rBottom > 0 {
		cb := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{Y: -1})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + rBottom*ca), Y: float32(y0), Z: float32(cz + rBottom*sa)})
			m.normals = append(m.normals, math3d.Vec3{Y: -1})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cb, cb+1+uint32(i+1), cb+1+uint32(i))
		}
	}

	if capTop && rTop > 0 {
		ct := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{Y: 1})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)})
			m.normals = append(m.normals, math3d.Vec3{Y: 1})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, ct, ct+1+uint32(i+1), ct+1+uint32(i))
		}
	}
}

func mwclAddCylinderAxis(m *mwclSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	slope := (r0 - r1) / length
	nLen := math.Hypot(1.0, slope)
	nRad := 1.0 / nLen
	nAx := slope / nLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		n := math3d.Vec3{
			X: float32(rx*nRad + ax*nAx),
			Y: float32(ry*nRad + ay*nAx),
			Z: float32(rz*nRad + az*nAx),
		}
		m.positions = append(m.positions,
			math3d.Vec3{X: p0.X + float32(rx*r0), Y: p0.Y + float32(ry*r0), Z: p0.Z + float32(rz*r0)},
			math3d.Vec3{X: p1.X + float32(rx*r1), Y: p1.Y + float32(ry*r1), Z: p1.Z + float32(rz*r1)},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(uFrac), Y: 0},
			math3d.Vec2{X: float32(uFrac), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.indices = append(m.indices, i0, i0+2, i0+3, i0, i0+3, i0+1)
	}

	if cap0 && r0 > 0 {
		cIdx := uint32(len(m.positions))
		n := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.positions = append(m.positions, math3d.Vec3{X: p0.X + float32(rx*r0), Y: p0.Y + float32(ry*r0), Z: p0.Z + float32(rz*r0)})
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 0 {
		cIdx := uint32(len(m.positions))
		n := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.positions = append(m.positions, math3d.Vec3{X: p1.X + float32(rx*r1), Y: p1.Y + float32(ry*r1), Z: p1.Z + float32(rz*r1)})
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mwclAddLathe(m *mwclSubmesh, cx, yBase, cz float64, profile [][2]float64, segs int) {
	nPts := len(profile)
	if nPts < 2 || segs < 3 {
		return
	}

	// Compute smooth profile normals in (r, y) plane.
	nr := make([]float64, nPts)
	ny := make([]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for bottom-to-top profile: (dy, -dr).
		nx, nz := dy, -dr
		l := math.Hypot(nx, nz)
		if l < 1e-9 {
			nr[i], ny[i] = 1, 0
		} else {
			nr[i], ny[i] = nx/l, nz/l
		}
	}

	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r := profile[j][0]
		y := yBase + profile[j][1]
		vCoord := float32(j) / float32(nPts-1)
		for i := 0; i <= segs; i++ {
			uFrac := float64(i) / float64(segs)
			ang := uFrac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(y),
				Z: float32(cz + r*sa),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(nr[j] * ca),
				Y: float32(ny[j]),
				Z: float32(nr[j] * sa),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(uFrac), Y: vCoord})
		}
	}

	for j := 0; j < nPts-1; j++ {
		row0 := base + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < segs; i++ {
			a := row0 + uint32(i)
			b := a + 1
			c := row1 + uint32(i)
			d := c + 1
			m.indices = append(m.indices, a, b, d, a, d, c)
		}
	}
}

func mwclAddSphere(m *mwclSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		row0 := base + uint32(r)*stride
		row1 := row0 + stride
		for s := 0; s < segs; s++ {
			a := row0 + uint32(s)
			b := a + 1
			c := row1 + uint32(s)
			d := c + 1
			m.indices = append(m.indices, a, d, c, a, b, d)
		}
	}
}

// mwclAddTorus creates a torus centered at (cx, cy, cz) whose hole axis is
// axis: 0=X, 1=Y, 2=Z.
func mwclAddTorus(m *mwclSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp

			// Local coordinates assuming hole axis is Y.
			lx, ly, lz := rr*ct, minorR*sp, rr*st
			nx, ny, nz := cp*ct, sp, cp*st

			var px, py, pz, fnx, fny, fnz float64
			switch axis {
			case 0: // hole along X
				px, py, pz = ly, lx, lz
				fnx, fny, fnz = ny, nx, nz
			case 2: // hole along Z
				px, py, pz = lx, lz, ly
				fnx, fny, fnz = nx, nz, ny
			default: // hole along Y
				px, py, pz = lx, ly, lz
				fnx, fny, fnz = nx, ny, nz
			}
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + py),
				Z: float32(cz + pz),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(fnx),
				Y: float32(fny),
				Z: float32(fnz),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			a := row0 + uint32(j)
			b := a + 1
			c := row1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}
