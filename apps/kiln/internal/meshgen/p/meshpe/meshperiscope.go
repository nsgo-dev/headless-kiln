package meshpe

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
	mprscDefaultPreset  = "submarine"
	mprscDefaultScale   = 1.0
	mprscDefaultHandles = true
	mprscDefaultSeed    = int64(1)
)

// meshperiscopeCommand generates procedural submarine, conning-tower mast, trench,
// tank cupola, steampunk, and sci-fi periscope prop GLBs.
var MeshperiscopeCommand = &clikit.Command{
	Name:    "meshperiscope",
	Summary: "Generate procedural submarine, mast, trench, tank, steampunk, and sci-fi periscope prop GLBs",
	Define:  mprscDefine,
}

type mprscOptions struct {
	Preset  string
	Scale   float64
	Height  float64
	Handles bool
	Finish  string
	Seed    int64
}

type mprscReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Height    float64    `json:"height"`
	Scale     float64    `json:"scale"`
	Handles   bool       `json:"handles"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprscResult struct {
	clikit.Result
	mprscReport
}

func mprscDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		height  float64
		handles bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mprscDefaultPreset, "periscope `style`: submarine, mast, trench, tank, steampunk, or scifi")
	fs.Float64Var(&scale, "scale", mprscDefaultScale, "uniform `scale` factor (> 0)")
	fs.Float64Var(&height, "height", 0, "override mast or column `height` in meters (0 uses style default)")
	fs.BoolVar(&handles, "handles", mprscDefaultHandles, "include fold-out grips, handlebars, or elevation wheels")
	fs.StringVar(&finish, "finish", "", "material `finish`: steel, naval, olive, brass, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mprscDefaultSeed, "deterministic PRNG `seed` for subtle fixture and angle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh periscope takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh periscope needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mprscValidPreset(preset) {
			return clikit.Usagef("-style must be submarine, mast, trench, tank, steampunk, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		heightExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "height" {
				heightExplicit = true
			}
		})
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (heightExplicit && height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mprscValidFinish(finish) {
			return clikit.Usagef("-finish must be steel, naval, olive, brass, or scifi, got %q", finish)
		}

		opts := mprscOptions{
			Preset:  preset,
			Scale:   scale,
			Height:  height,
			Handles: handles,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mprscWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprscResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshperiscope"},
			mprscReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, height=%.2f, scale=%.2f, handles=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Height, rep.Scale, rep.Handles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mprscValidPreset(p string) bool {
	switch p {
	case "submarine", "mast", "trench", "tank", "steampunk", "scifi":
		return true
	default:
		return false
	}
}

func mprscValidFinish(f string) bool {
	switch f {
	case "steel", "naval", "olive", "brass", "scifi":
		return true
	default:
		return false
	}
}

func mprscDefaultHeightForPreset(preset string) float64 {
	switch preset {
	case "submarine":
		return 2.65
	case "mast":
		return 3.40
	case "trench":
		return 1.15
	case "tank":
		return 0.78
	case "steampunk":
		return 2.55
	case "scifi":
		return 2.70
	default:
		return 2.65
	}
}

func mprscDefaultFinishForPreset(preset string) string {
	switch preset {
	case "submarine":
		return "steel"
	case "mast":
		return "naval"
	case "trench", "tank":
		return "olive"
	case "steampunk":
		return "brass"
	case "scifi":
		return "scifi"
	default:
		return "steel"
	}
}

type mprscMatPalette struct {
	columnColor    [3]float64
	columnMetal    float32
	columnRough    float32
	eyepieceColor  [3]float64
	eyepieceMetal  float32
	eyepieceRough  float32
	lensColor      [3]float64
	lensMetal      float32
	lensRough      float32
	hardwareColor  [3]float64
	hardwareMetal  float32
	hardwareRough  float32
	flangeColor    [3]float64
	flangeMetal    float32
	flangeRough    float32
	telemetryColor [3]float64
	telemetryGlow  float64
}

func mprscPaletteForFinish(finish string) mprscMatPalette {
	switch finish {
	case "naval":
		return mprscMatPalette{
			columnColor:    [3]float64{0.38, 0.42, 0.46},
			columnMetal:    0.32,
			columnRough:    0.52,
			eyepieceColor:  [3]float64{0.11, 0.13, 0.14},
			eyepieceMetal:  0.20,
			eyepieceRough:  0.62,
			lensColor:      [3]float64{0.15, 0.35, 0.41},
			lensMetal:      0.10,
			lensRough:      0.06,
			hardwareColor:  [3]float64{0.60, 0.64, 0.68},
			hardwareMetal:  0.82,
			hardwareRough:  0.30,
			flangeColor:    [3]float64{0.24, 0.26, 0.29},
			flangeMetal:    0.55,
			flangeRough:    0.54,
			telemetryColor: [3]float64{0.27, 0.85, 0.49},
			telemetryGlow:  1.4,
		}
	case "olive":
		return mprscMatPalette{
			columnColor:    [3]float64{0.33, 0.36, 0.24},
			columnMetal:    0.18,
			columnRough:    0.66,
			eyepieceColor:  [3]float64{0.15, 0.14, 0.13},
			eyepieceMetal:  0.25,
			eyepieceRough:  0.64,
			lensColor:      [3]float64{0.21, 0.33, 0.28},
			lensMetal:      0.10,
			lensRough:      0.08,
			hardwareColor:  [3]float64{0.48, 0.42, 0.31},
			hardwareMetal:  0.74,
			hardwareRough:  0.42,
			flangeColor:    [3]float64{0.20, 0.22, 0.20},
			flangeMetal:    0.50,
			flangeRough:    0.60,
			telemetryColor: [3]float64{0.85, 0.60, 0.24},
			telemetryGlow:  1.2,
		}
	case "brass":
		return mprscMatPalette{
			columnColor:    [3]float64{0.72, 0.49, 0.26},
			columnMetal:    0.88,
			columnRough:    0.28,
			eyepieceColor:  [3]float64{0.21, 0.16, 0.13},
			eyepieceMetal:  0.40,
			eyepieceRough:  0.52,
			lensColor:      [3]float64{0.83, 0.53, 0.14},
			lensMetal:      0.12,
			lensRough:      0.07,
			hardwareColor:  [3]float64{0.85, 0.70, 0.34},
			hardwareMetal:  0.92,
			hardwareRough:  0.22,
			flangeColor:    [3]float64{0.21, 0.20, 0.19},
			flangeMetal:    0.68,
			flangeRough:    0.50,
			telemetryColor: [3]float64{1.00, 0.68, 0.22},
			telemetryGlow:  1.6,
		}
	case "scifi":
		return mprscMatPalette{
			columnColor:    [3]float64{0.20, 0.22, 0.27},
			columnMetal:    0.68,
			columnRough:    0.34,
			eyepieceColor:  [3]float64{0.08, 0.09, 0.13},
			eyepieceMetal:  0.45,
			eyepieceRough:  0.38,
			lensColor:      [3]float64{0.12, 0.49, 0.66},
			lensMetal:      0.15,
			lensRough:      0.05,
			hardwareColor:  [3]float64{0.60, 0.66, 0.72},
			hardwareMetal:  0.88,
			hardwareRough:  0.22,
			flangeColor:    [3]float64{0.14, 0.16, 0.20},
			flangeMetal:    0.72,
			flangeRough:    0.40,
			telemetryColor: [3]float64{0.20, 0.91, 1.00},
			telemetryGlow:  2.2,
		}
	default: // "steel"
		return mprscMatPalette{
			columnColor:    [3]float64{0.72, 0.75, 0.78},
			columnMetal:    0.86,
			columnRough:    0.28,
			eyepieceColor:  [3]float64{0.13, 0.15, 0.17},
			eyepieceMetal:  0.35,
			eyepieceRough:  0.55,
			lensColor:      [3]float64{0.18, 0.41, 0.47},
			lensMetal:      0.10,
			lensRough:      0.06,
			hardwareColor:  [3]float64{0.78, 0.69, 0.45},
			hardwareMetal:  0.88,
			hardwareRough:  0.26,
			flangeColor:    [3]float64{0.24, 0.26, 0.29},
			flangeMetal:    0.72,
			flangeRough:    0.46,
			telemetryColor: [3]float64{0.22, 0.91, 0.69},
			telemetryGlow:  1.5,
		}
	}
}

type mprscSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mprscMatSet struct {
	column    *mprscSubmesh
	eyepiece  *mprscSubmesh
	lens      *mprscSubmesh
	hardware  *mprscSubmesh
	flange    *mprscSubmesh
	telemetry *mprscSubmesh
}

func mprscNewMatSet() *mprscMatSet {
	return &mprscMatSet{
		column:    &mprscSubmesh{},
		eyepiece:  &mprscSubmesh{},
		lens:      &mprscSubmesh{},
		hardware:  &mprscSubmesh{},
		flange:    &mprscSubmesh{},
		telemetry: &mprscSubmesh{},
	}
}

func (ms *mprscMatSet) all() []*mprscSubmesh {
	return []*mprscSubmesh{ms.column, ms.eyepiece, ms.lens, ms.hardware, ms.flange, ms.telemetry}
}

type mprscRNG struct {
	state uint64
}

func mprscNewRNG(seed int64, preset string) *mprscRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	for i := 0; i < len(preset); i++ {
		s ^= uint64(preset[i]) << uint((i%8)*8)
		s *= 0xbf58476d1ce4e5b9
	}
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprscRNG{state: s}
}

func (r *mprscRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mprscRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mprscRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mprscBuild(opts mprscOptions) (*scenemodel.Built, mprscReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mprscDefaultPreset
	}
	if !mprscValidPreset(preset) {
		return nil, mprscReport{}, fmt.Errorf("gen mesh periscope: invalid style %q", preset)
	}

	scale := opts.Scale
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mprscReport{}, fmt.Errorf("gen mesh periscope: scale must be > 0, got %v", scale)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return nil, mprscReport{}, fmt.Errorf("gen mesh periscope: height must be >= 0, got %v", height)
	}
	if height == 0 {
		height = mprscDefaultHeightForPreset(preset)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mprscDefaultFinishForPreset(preset)
	}
	if !mprscValidFinish(finish) {
		return nil, mprscReport{}, fmt.Errorf("gen mesh periscope: invalid finish %q", finish)
	}

	mats := mprscNewMatSet()
	rng := mprscNewRNG(opts.Seed, preset)

	switch preset {
	case "submarine":
		mprscBuildSubmarine(mats, height, opts.Handles, rng)
	case "mast":
		mprscBuildMast(mats, height, opts.Handles, rng)
	case "trench":
		mprscBuildTrench(mats, height, opts.Handles, rng)
	case "tank":
		mprscBuildTank(mats, height, opts.Handles, rng)
	case "steampunk":
		mprscBuildSteampunk(mats, height, opts.Handles, rng)
	case "scifi":
		mprscBuildSciFi(mats, height, opts.Handles, rng)
	}

	// Ground cleanly at y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sf := float32(scale)
	offY := float32(minY)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * sf,
				Y: (p.Y - offY) * sf,
				Z: p.Z * sf,
			}
		}
	}

	pal := mprscPaletteForFinish(finish)
	type mprscMatDef struct {
		sub *mprscSubmesh
		mat scenemodel.Material
	}
	matDefs := []mprscMatDef{
		{
			sub: mats.column,
			mat: scenemodel.Material{
				Name: "periscope_column",
				BaseColor: math3d.Vec4{
					X: float32(pal.columnColor[0]),
					Y: float32(pal.columnColor[1]),
					Z: float32(pal.columnColor[2]),
					W: 1.0,
				},
				Metallic:  pal.columnMetal,
				Roughness: pal.columnRough,
			},
		},
		{
			sub: mats.eyepiece,
			mat: scenemodel.Material{
				Name: "periscope_eyepiece",
				BaseColor: math3d.Vec4{
					X: float32(pal.eyepieceColor[0]),
					Y: float32(pal.eyepieceColor[1]),
					Z: float32(pal.eyepieceColor[2]),
					W: 1.0,
				},
				Metallic:  pal.eyepieceMetal,
				Roughness: pal.eyepieceRough,
			},
		},
		{
			sub: mats.lens,
			mat: scenemodel.Material{
				Name: "periscope_lens",
				BaseColor: math3d.Vec4{
					X: float32(pal.lensColor[0]),
					Y: float32(pal.lensColor[1]),
					Z: float32(pal.lensColor[2]),
					W: 1.0,
				},
				Metallic:  pal.lensMetal,
				Roughness: pal.lensRough,
			},
		},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name: "periscope_hardware",
				BaseColor: math3d.Vec4{
					X: float32(pal.hardwareColor[0]),
					Y: float32(pal.hardwareColor[1]),
					Z: float32(pal.hardwareColor[2]),
					W: 1.0,
				},
				Metallic:  pal.hardwareMetal,
				Roughness: pal.hardwareRough,
			},
		},
		{
			sub: mats.flange,
			mat: scenemodel.Material{
				Name: "periscope_flange",
				BaseColor: math3d.Vec4{
					X: float32(pal.flangeColor[0]),
					Y: float32(pal.flangeColor[1]),
					Z: float32(pal.flangeColor[2]),
					W: 1.0,
				},
				Metallic:  pal.flangeMetal,
				Roughness: pal.flangeRough,
			},
		},
		{
			sub: mats.telemetry,
			mat: scenemodel.Material{
				Name: "periscope_telemetry",
				BaseColor: math3d.Vec4{
					X: float32(pal.telemetryColor[0]),
					Y: float32(pal.telemetryColor[1]),
					Z: float32(pal.telemetryColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(pal.telemetryColor[0] * pal.telemetryGlow),
					Y: float32(pal.telemetryColor[1] * pal.telemetryGlow),
					Z: float32(pal.telemetryColor[2] * pal.telemetryGlow),
				},
				Metallic:  0.05,
				Roughness: 0.16,
			},
		},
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
	node := scene3d.NewNode("periscope")
	if err := root.AddChild(node); err != nil {
		return nil, mprscReport{}, fmt.Errorf("gen mesh periscope: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"periscope": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "periscope",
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

	rep := mprscReport{
		Preset:    preset,
		Finish:    finish,
		Height:    height,
		Scale:     scale,
		Handles:   opts.Handles,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprscCleanVec3(bMin),
		BoundsMax: mprscCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprscWriteGLB(outPath string, opts mprscOptions) (mprscReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprscReport{}, errors.New("gen mesh periscope: output path is required")
	}

	built, rep, err := mprscBuild(opts)
	if err != nil {
		return mprscReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprscReport{}, fmt.Errorf("gen mesh periscope: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprscReport{}, fmt.Errorf("gen mesh periscope: mkdir: %w", err)
	}
	if err := mprscWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprscReport{}, fmt.Errorf("gen mesh periscope: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mprscWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshperiscope-*.tmp")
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

// ============================================================================
// Preset builders
// ============================================================================

func mprscBuildSubmarine(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 1.2 {
		height = 1.2
	}
	eyeY := mprscClamp(height*0.56, 0.72, height-0.42)
	gripTilt := rng.rangeF(-0.08, 0.08)

	// Deck well flange and hydraulic packing gland at y=0.
	m.flange.addCylinder(0, 0, 0, 0.34, 0.33, 0.055, 24, true, true)
	m.flange.addCylinder(0, 0.055, 0, 0.23, 0.21, 0.11, 20, true, true)
	m.flange.addTorus(0, 0.165, 0, 0.17, 0.022, 20, 10, "y")
	m.hardware.addBoltRing(0, 0.055, 0, 0.285, 0.014, 0.022, 12)

	// Lower hydraulic shaft and main brushed-steel column.
	ramTop := math.Min(eyeY-0.28, 0.92)
	if ramTop < 0.30 {
		ramTop = 0.30
	}
	m.column.addCylinder(0, 0.16, 0, 0.112, 0.112, ramTop-0.16, 20, true, true)
	m.hardware.addCylinder(0, ramTop-0.02, 0, 0.128, 0.124, 0.06, 20, true, true)

	// Twin vertical hydraulic guide rods flanking the lower shaft.
	for _, side := range []float64{-1, 1} {
		gx := side * 0.155
		m.hardware.addCylinder(gx, 0.06, -0.04, 0.018, 0.018, ramTop-0.06, 10, true, true)
		m.flange.addBox(gx*0.65, ramTop*0.52, -0.04, 0.10, 0.03, 0.045)
	}

	// Main attack periscope tube rising through eye level to overhead bearing ring.
	upperSplit := height - 0.24
	if upperSplit < eyeY+0.24 {
		upperSplit = eyeY + 0.24
	}
	m.column.addCylinder(0, ramTop+0.04, 0, 0.096, 0.094, upperSplit-(ramTop+0.04), 24, true, true)
	m.column.addCylinder(0, upperSplit, 0, 0.088, 0.074, height-upperSplit, 20, true, true)

	// Overhead deck bearing ring & stuffing collar.
	bearY := height - 0.15
	m.flange.addCylinder(0, bearY, 0, 0.24, 0.25, 0.065, 24, true, true)
	m.hardware.addCylinder(0, bearY-0.045, 0, 0.145, 0.135, 0.045, 20, true, true)
	m.hardware.addTorus(0, bearY-0.045, 0, 0.12, 0.016, 20, 8, "y")
	m.hardware.addBoltRing(0, bearY-0.012, 0, 0.20, 0.012, 0.018, 8)

	// Central optical housing drum at eye level.
	m.column.addCylinder(0, eyeY-0.14, 0, 0.125, 0.125, 0.28, 22, true, true)
	m.hardware.addTorus(0, eyeY+0.14, 0, 0.118, 0.014, 22, 8, "y")
	m.hardware.addTorus(0, eyeY-0.14, 0, 0.118, 0.014, 22, 8, "y")

	// Eyepiece barrel, rubber eyecup, and tinted ocular lens (+Z).
	m.column.addCylinderAxis(0, eyeY, 0.09, 0, eyeY, 0.21, 0.064, 0.056, 18, true, true)
	m.eyepiece.addCylinderAxis(0, eyeY, 0.21, 0, eyeY, 0.29, 0.054, 0.046, 18, true, true)
	m.eyepiece.addCylinderAxis(0, eyeY, 0.29, 0, eyeY, 0.34, 0.046, 0.062, 18, false, false)
	m.eyepiece.addTorus(0, eyeY, 0.34, 0.058, 0.014, 18, 10, "z")
	m.lens.addCylinderAxis(0, eyeY, 0.285, 0, eyeY, 0.30, 0.038, 0.038, 16, true, true)

	// Azimuth vernier strip & reticle illumination display above eyepiece.
	m.eyepiece.addBox(0, eyeY+0.09, 0.135, 0.11, 0.042, 0.05)
	m.telemetry.addBox(0, eyeY+0.09, 0.162, 0.088, 0.022, 0.008)

	// Rangefinder elevation drum (-X side).
	m.column.addCylinderAxis(-0.11, eyeY+0.02, 0.02, -0.22, eyeY+0.02, 0.02, 0.055, 0.055, 18, true, true)
	m.hardware.addCylinderAxis(-0.22, eyeY+0.02, 0.02, -0.265, eyeY+0.02, 0.02, 0.062, 0.058, 18, true, true)
	m.telemetry.addCylinderAxis(-0.265, eyeY+0.02, 0.02, -0.272, eyeY+0.02, 0.02, 0.044, 0.044, 16, true, true)
	// Knurled focus knob on +X side.
	m.hardware.addCylinderAxis(0.11, eyeY+0.05, 0.04, 0.185, eyeY+0.05, 0.04, 0.026, 0.032, 14, true, true)

	// Folding twin handlebars.
	if handles {
		hY := eyeY - 0.06
		for _, side := range []float64{-1, 1} {
			// Hinge bracket on optical drum.
			m.hardware.addBox(side*0.13, hY, 0.04, 0.05, 0.048, 0.05)
			m.hardware.addCylinder(side*0.148, hY-0.028, 0.04, 0.012, 0.012, 0.056, 10, true, true)
			// Horizontal folding arm extending outward and slightly forward.
			midX := side * 0.28
			midY := hY + gripTilt*0.15
			midZ := 0.11
			m.hardware.addCylinderAxis(side*0.15, hY, 0.04, midX, midY, midZ, 0.018, 0.018, 12, true, true)
			// Vertical angled rubber-wrapped grip handle.
			gripTopY := midY + 0.03
			gripBotY := midY - 0.17
			m.eyepiece.addCylinderAxis(midX, gripTopY, midZ, midX+side*0.03, gripBotY, midZ+0.02, 0.022, 0.020, 14, true, true)
			m.hardware.addCylinderAxis(midX, gripTopY, midZ, midX, gripTopY+0.018, midZ, 0.024, 0.020, 12, true, true)
			m.hardware.addCylinderAxis(midX+side*0.03, gripBotY, midZ+0.02, midX+side*0.034, gripBotY-0.018, midZ+0.022, 0.022, 0.018, 12, true, true)
		}
	}
}

func mprscBuildMast(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 1.4 {
		height = 1.4
	}
	shroudH := height * 0.72
	neckH := height - 0.34 - shroudH
	if neckH < 0.25 {
		neckH = 0.25
		shroudH = height - 0.34 - neckH
	}
	strakeOffset := rng.rangeF(-0.04, 0.04)

	// Conning-tower fairwater deck collar at y=0.
	m.flange.addBox(0, 0.035, -0.04, 0.42, 0.07, 0.72)
	m.flange.addCylinder(0, 0.06, 0.04, 0.22, 0.20, 0.07, 20, true, true)
	m.hardware.addBoltRing(0, 0.07, 0.04, 0.185, 0.012, 0.018, 10)
	for _, z := range []float64{-0.34, -0.18, 0.18, 0.28} {
		for _, x := range []float64{-0.17, 0.17} {
			m.hardware.addCylinder(x, 0.07, z, 0.011, 0.011, 0.016, 8, true, true)
		}
	}

	// Streamlined hydrofoil fairing shroud (chord along Z, nose at +Z, tail at -Z).
	m.column.addHydrofoil(0, 0.09, 0.0, 0.54, 0.22, shroudH, 24)
	// Anti-vibration strake collars along the fairing.
	for i := 1; i <= 3; i++ {
		sy := 0.09 + shroudH*(float64(i)/4.0) + strakeOffset
		m.hardware.addHydrofoil(0, sy, 0.0, 0.565, 0.24, 0.028, 20)
	}
	// Recessed inspection hatch plate on the fairing side.
	m.flange.addBox(0.105, shroudH*0.38, -0.02, 0.016, 0.32, 0.16)

	// Upper slender periscope mast neck.
	neckY0 := 0.09 + shroudH
	m.column.addCylinder(0, neckY0-0.02, 0.04, 0.095, 0.082, neckH+0.02, 20, true, true)
	m.hardware.addCylinder(0, neckY0-0.01, 0.04, 0.115, 0.105, 0.045, 20, true, true)

	// Top optical window hood & armored streamlined sensor head.
	headY0 := neckY0 + neckH
	headH := 0.26
	m.column.addCylinder(0, headY0, 0.04, 0.115, 0.105, headH, 20, true, true)
	m.column.addBox(0, headY0+headH*0.52, 0.11, 0.17, 0.20, 0.16)
	// Angled glare-shield hood overhanging the optical window (+Z).
	m.eyepiece.addRotatedBox(0, headY0+headH-0.02, 0.195, 0.18, 0.032, 0.11, 0.24, 0, 0)
	m.eyepiece.addBox(0, headY0+headH*0.48, 0.185, 0.15, 0.13, 0.04)
	// Primary recessed tinted optical window & secondary camera lens.
	m.lens.addBox(0, headY0+headH*0.50, 0.202, 0.125, 0.088, 0.018)
	m.lens.addCylinderAxis(0, headY0+headH*0.20, 0.18, 0, headY0+headH*0.20, 0.205, 0.022, 0.022, 14, true, true)
	// Optical window wiper blade.
	m.hardware.addRotatedBox(0.03, headY0+headH*0.50, 0.214, 0.010, 0.082, 0.008, 0, 0, -0.22)

	// Top radar / ESM direction-finding sensor stub & navigation beacon.
	esmY := headY0 + headH
	m.eyepiece.addCylinder(0, esmY, 0.04, 0.072, 0.062, 0.09, 16, true, true)
	m.hardware.addDome(0, esmY+0.09, 0.04, 0.062, 16, 8)
	for _, side := range []float64{-1, 1} {
		m.hardware.addRotatedBox(side*0.095, esmY+0.035, 0.02, 0.065, 0.022, 0.045, 0, 0, side*0.18)
	}
	m.telemetry.addCylinder(0, esmY+0.145, 0.04, 0.016, 0.012, 0.022, 12, true, true)

	// Exterior maintenance grab rungs along trailing edge of hydrofoil shroud.
	if handles {
		rungCount := 4
		for i := 0; i < rungCount; i++ {
			ry := 0.35 + (shroudH-0.55)*(float64(i)/float64(rungCount-1))
			for _, side := range []float64{-1, 1} {
				m.hardware.addCylinderAxis(side*0.045, ry, -0.24, side*0.12, ry, -0.32, 0.012, 0.012, 10, true, true)
			}
			m.eyepiece.addCylinderAxis(-0.12, ry, -0.32, 0.12, ry, -0.32, 0.014, 0.014, 10, true, true)
		}
	}
}

func mprscBuildTrench(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 0.65 {
		height = 0.65
	}
	flapAngle := rng.rangeF(0.28, 0.45)

	// Grounded metal butt-cap base plate at y=0.
	m.flange.addBox(0, 0.018, 0, 0.13, 0.036, 0.13)
	m.hardware.addBox(0, 0.042, 0, 0.115, 0.016, 0.115)

	// Square-section WW1 trench periscope body tube with metal corner bands.
	tubeH := height - 0.18
	m.column.addBox(0, 0.05+tubeH*0.5, 0, 0.092, tubeH, 0.092)
	// Reinforced metal straps along the shaft.
	for _, frac := range []float64{0.18, 0.48, 0.78} {
		by := 0.05 + tubeH*frac
		m.hardware.addBox(0, by, 0, 0.102, 0.028, 0.102)
	}
	// Lower wrapped grip sleeve.
	m.eyepiece.addBox(0, 0.16, 0, 0.098, 0.17, 0.098)

	// Lower angled mirror housing & eyepiece at y=0.28.
	lowY := math.Min(0.28, height*0.30)
	m.column.addRotatedBox(0, lowY, 0.02, 0.098, 0.11, 0.105, -0.35, 0, 0)
	m.eyepiece.addCylinderAxis(0, lowY, 0.055, 0, lowY, 0.125, 0.036, 0.042, 16, true, true)
	m.eyepiece.addTorus(0, lowY, 0.125, 0.039, 0.008, 16, 8, "z")
	m.lens.addCylinderAxis(0, lowY, 0.095, 0, lowY, 0.108, 0.028, 0.028, 14, true, true)

	// Top angled 45-degree mirror housing & rain hood.
	headY := height - 0.10
	m.column.addRotatedBox(0, headY, -0.015, 0.108, 0.15, 0.125, 0.55, 0, 0)
	m.eyepiece.addBox(0, headY+0.01, -0.062, 0.088, 0.092, 0.032)
	m.lens.addRotatedBox(0, headY+0.008, -0.058, 0.074, 0.076, 0.012, 0.22, 0, 0)
	// Hinged top rain visor / protective flap.
	m.hardware.addRotatedBox(0, headY+0.068, -0.078, 0.112, 0.012, 0.075, flapAngle, 0, 0)
	m.hardware.addCylinderAxis(-0.056, headY+0.066, -0.045, 0.056, headY+0.066, -0.045, 0.009, 0.009, 10, true, true)

	// Fold-out twin trench grip handles & lower pistol bar.
	if handles {
		for _, side := range []float64{-1, 1} {
			m.hardware.addBox(side*0.058, lowY-0.06, 0, 0.026, 0.028, 0.036)
			m.hardware.addCylinderAxis(side*0.068, lowY-0.06, 0, side*0.135, lowY-0.07, 0.02, 0.010, 0.010, 10, true, true)
			m.eyepiece.addCylinderAxis(side*0.135, lowY-0.05, 0.02, side*0.145, lowY-0.17, 0.025, 0.014, 0.013, 12, true, true)
		}
	}
}

func mprscBuildTank(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 0.52 {
		height = 0.52
	}
	cupolaH := math.Min(0.30, height*0.42)
	hoodBaseY := 0.10 + cupolaH + 0.05
	hoodH := height - hoodBaseY
	if hoodH < 0.18 {
		hoodH = 0.18
	}
	yawJitter := rng.rangeF(-0.06, 0.06)

	// Heavy beveled cast-armor turret cupola flange ring at y=0.
	m.flange.addCylinder(0, 0, 0, 0.54, 0.50, 0.10, 28, true, true)
	m.hardware.addBoltRing(0, 0.098, 0, 0.47, 0.016, 0.022, 16)

	// Revolving cupola drum wall.
	m.column.addCylinder(0, 0.10, 0, 0.44, 0.42, cupolaH, 28, true, true)
	m.flange.addTorus(0, 0.10+cupolaH, 0, 0.41, 0.022, 28, 10, "y")

	// Domed armored commander's hatch lid with rear hinge and front latch.
	lidY := 0.10 + cupolaH
	m.flange.addCylinder(0, lidY, 0, 0.40, 0.36, 0.055, 24, true, true)
	m.hardware.addBox(0, lidY+0.03, -0.37, 0.16, 0.065, 0.09)
	m.hardware.addCylinderAxis(-0.09, lidY+0.04, -0.40, 0.09, lidY+0.04, -0.40, 0.016, 0.016, 10, true, true)
	m.hardware.addBox(0, lidY+0.035, 0.36, 0.09, 0.04, 0.07)

	// Six perimeter episcope vision blocks around the cupola wall.
	epiY := 0.10 + cupolaH*0.52
	for i := 0; i < 6; i++ {
		ang := float64(i)*(math.Pi/3.0) + yawJitter
		if math.Abs(math.Sin(ang)) < 0.2 && math.Cos(ang) < -0.8 {
			// Leave rear hinge zone clear.
			continue
		}
		rx := math.Sin(ang) * 0.435
		rz := math.Cos(ang) * 0.435
		m.column.addRotatedBox(rx, epiY, rz, 0.15, 0.11, 0.095, 0, ang, 0)
		m.eyepiece.addRotatedBox(math.Sin(ang)*0.475, epiY, math.Cos(ang)*0.475, 0.12, 0.062, 0.032, 0, ang, 0)
		m.lens.addRotatedBox(math.Sin(ang)*0.486, epiY, math.Cos(ang)*0.486, 0.102, 0.044, 0.014, 0, ang, 0)
	}

	// Commander's revolving main periscope hood mounted on the hatch lid.
	m.flange.addCylinder(0, hoodBaseY, 0.04, 0.17, 0.16, 0.04, 20, true, true)
	m.column.addBox(0, hoodBaseY+0.04+hoodH*0.42, 0.04, 0.24, hoodH*0.84, 0.24)
	// Sloped ballistic brow shield.
	m.column.addRotatedBox(0, hoodBaseY+hoodH-0.02, 0.11, 0.25, 0.042, 0.17, 0.22, 0, 0)
	// Recessed dark aperture & wide ballistic objective glass.
	m.eyepiece.addBox(0, hoodBaseY+hoodH*0.52, 0.155, 0.19, hoodH*0.46, 0.04)
	m.lens.addBox(0, hoodBaseY+hoodH*0.52, 0.172, 0.16, hoodH*0.34, 0.018)
	// Side elevation trunnion caps & laser rangefinder status emitter.
	for _, side := range []float64{-1, 1} {
		m.hardware.addCylinderAxis(side*0.115, hoodBaseY+hoodH*0.50, 0.04, side*0.152, hoodBaseY+hoodH*0.50, 0.04, 0.036, 0.032, 14, true, true)
	}
	m.telemetry.addCylinderAxis(0.08, hoodBaseY+hoodH*0.26, 0.155, 0.08, hoodBaseY+hoodH*0.26, 0.176, 0.014, 0.014, 12, true, true)

	// Exterior welded steel grab rails on cupola sides.
	if handles {
		for _, side := range []float64{-1, 1} {
			gx := side * 0.30
			m.hardware.addCylinderAxis(gx, lidY+0.05, -0.10, gx, lidY+0.11, -0.10, 0.012, 0.012, 10, true, true)
			m.hardware.addCylinderAxis(gx, lidY+0.05, 0.10, gx, lidY+0.11, 0.10, 0.012, 0.012, 10, true, true)
			m.eyepiece.addCylinderAxis(gx, lidY+0.11, -0.10, gx, lidY+0.11, 0.10, 0.014, 0.014, 10, true, true)
		}
	}
}

func mprscBuildSteampunk(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 1.2 {
		height = 1.2
	}
	eyeY := mprscClamp(height*0.56, 0.72, height-0.42)
	wheelPhase := rng.rangeF(0, math.Pi/3.0)

	// Ornate stepped riveted deck plinth at y=0.
	m.flange.addCylinder(0, 0, 0, 0.38, 0.36, 0.06, 16, true, true)
	m.flange.addCylinder(0, 0.06, 0, 0.29, 0.25, 0.075, 16, true, true)
	m.hardware.addCylinder(0, 0.135, 0, 0.22, 0.16, 0.095, 20, true, true)
	m.hardware.addBoltRing(0, 0.06, 0, 0.33, 0.014, 0.020, 16)
	m.hardware.addBoltRing(0, 0.135, 0, 0.24, 0.012, 0.016, 12)

	// Riveted brass-and-copper column segmented by flanged coupling rings.
	m.column.addCylinder(0, 0.22, 0, 0.125, 0.112, height-0.36, 22, true, true)
	m.column.addCylinder(0, height-0.16, 0, 0.112, 0.095, 0.16, 20, true, true)

	ringCount := int(math.Max(2, math.Floor(height/0.62)))
	for i := 1; i <= ringCount; i++ {
		ry := 0.22 + (height-0.42)*(float64(i)/float64(ringCount+1))
		if math.Abs(ry-eyeY) < 0.20 {
			continue
		}
		m.hardware.addCylinder(0, ry-0.022, 0, 0.145, 0.145, 0.044, 20, true, true)
		m.hardware.addBoltRing(0, ry+0.022, 0, 0.132, 0.009, 0.012, 10)
	}

	// Overhead ornate ceiling rose flange.
	m.flange.addCylinder(0, height-0.11, 0, 0.26, 0.28, 0.065, 20, true, true)
	m.hardware.addTorus(0, height-0.11, 0, 0.16, 0.022, 20, 10, "y")
	m.hardware.addBoltRing(0, height-0.12, 0, 0.22, 0.011, 0.016, 10)

	// External copper/brass pressure conduit pipe along -X.
	m.hardware.addCylinder(-0.165, 0.18, -0.06, 0.020, 0.020, height-0.36, 12, true, true)
	m.hardware.addCylinderAxis(-0.165, 0.24, -0.06, -0.10, 0.24, -0.04, 0.022, 0.022, 10, true, true)
	m.hardware.addCylinderAxis(-0.165, height-0.22, -0.06, -0.09, height-0.22, -0.04, 0.022, 0.022, 10, true, true)

	// Bulging Victorian optical chamber & amber telescope eyepiece (+Z).
	m.column.addCylinder(0, eyeY-0.15, 0, 0.152, 0.152, 0.30, 24, true, true)
	m.hardware.addTorus(0, eyeY+0.15, 0, 0.148, 0.020, 24, 10, "y")
	m.hardware.addTorus(0, eyeY-0.15, 0, 0.148, 0.020, 24, 10, "y")

	// Stepped brass/bronze telescope ocular tube & warm amber lens.
	m.hardware.addCylinderAxis(0, eyeY, 0.11, 0, eyeY, 0.23, 0.072, 0.060, 20, true, true)
	m.eyepiece.addCylinderAxis(0, eyeY, 0.23, 0, eyeY, 0.32, 0.056, 0.048, 20, true, true)
	m.eyepiece.addTorus(0, eyeY, 0.32, 0.052, 0.015, 20, 10, "z")
	m.lens.addCylinderAxis(0, eyeY, 0.295, 0, eyeY, 0.312, 0.040, 0.040, 18, true, true)

	// Side pressure dial gauge on angled brass stem (+X, +Z).
	dialX, dialY, dialZ := 0.20, eyeY+0.12, 0.10
	m.hardware.addCylinderAxis(0.11, eyeY+0.04, 0.04, dialX, dialY, dialZ, 0.016, 0.016, 10, true, true)
	m.hardware.addCylinderAxis(dialX, dialY, dialZ-0.02, dialX, dialY, dialZ+0.025, 0.072, 0.072, 20, true, true)
	m.hardware.addTorus(dialX, dialY, dialZ+0.025, 0.070, 0.012, 20, 8, "z")
	m.telemetry.addCylinderAxis(dialX, dialY, dialZ+0.022, dialX, dialY, dialZ+0.029, 0.058, 0.058, 18, true, true)

	// Dual spoked Victorian brass elevation wheels.
	if handles {
		wY := eyeY - 0.04
		wheelR := 0.135
		for _, side := range []float64{-1, 1} {
			wx := side * 0.24
			// Axle shaft and hub.
			m.hardware.addCylinderAxis(side*0.13, wY, 0, wx, wY, 0, 0.022, 0.022, 12, true, true)
			m.hardware.addCylinderAxis(wx-side*0.02, wY, 0, wx+side*0.025, wY, 0, 0.036, 0.032, 14, true, true)
			// Rim torus oriented around X axis.
			m.hardware.addTorus(wx, wY, 0, wheelR, 0.014, 24, 10, "x")
			// Six radial spokes.
			for s := 0; s < 6; s++ {
				a := wheelPhase + float64(s)*(math.Pi/3.0)
				sy := wY + math.Sin(a)*wheelR
				sz := math.Cos(a) * wheelR
				m.hardware.addCylinderAxis(wx, wY, 0, wx, sy, sz, 0.008, 0.007, 8, true, true)
			}
			// Turned dark-wood crank handle on the rim.
			ca := wheelPhase + 0.35
			cy := wY + math.Sin(ca)*wheelR
			cz := math.Cos(ca) * wheelR
			m.eyepiece.addCylinderAxis(wx, cy, cz, wx+side*0.075, cy, cz, 0.014, 0.011, 10, true, true)
		}
	}
}

func mprscBuildSciFi(m *mprscMatSet, height float64, handles bool, rng *mprscRNG) {
	if height < 1.3 {
		height = 1.3
	}
	eyeY := mprscClamp(height*0.58, 0.78, height-0.44)
	ringDrift := rng.rangeF(-0.04, 0.04)

	// Chamfered octagonal deck console plinth at y=0 with glowing base ring.
	m.flange.addCylinder(0, 0, 0, 0.42, 0.38, 0.065, 8, true, true)
	m.column.addCylinder(0, 0.065, 0, 0.28, 0.18, 0.14, 8, true, true)
	m.telemetry.addTorus(0, 0.072, 0, 0.33, 0.011, 24, 8, "y")

	// Sleek faceted digital photonics mast column.
	m.column.addCylinder(0, 0.20, 0, 0.118, 0.098, height-0.42, 8, true, true)
	// Twin structural spine ribs and recessed fiber-optic channels.
	for _, side := range []float64{-1, 1} {
		m.hardware.addBox(side*0.115, height*0.48, -0.02, 0.028, height-0.46, 0.065)
		m.eyepiece.addBox(side*0.072, height*0.48, 0.088, 0.024, height-0.52, 0.022)
	}

	// Overhead magnetic coupling ring.
	m.flange.addCylinder(0, height-0.24, 0, 0.24, 0.22, 0.045, 8, true, true)
	m.telemetry.addTorus(0, height-0.245, 0, 0.20, 0.010, 24, 8, "y")

	// Top multi-spectral photonics sensor turret.
	headY := height - 0.195
	m.column.addCylinder(0, headY, 0, 0.125, 0.115, 0.16, 8, true, true)
	m.lens.addCylinder(0, headY+0.045, 0, 0.128, 0.126, 0.055, 16, false, false)
	m.hardware.addCylinder(0, headY+0.16, 0, 0.105, 0.065, 0.035, 8, true, true)
	m.telemetry.addTorus(0, headY+0.155, 0, 0.112, 0.009, 20, 8, "y")

	// Holographic console viewer & optical visor at eye level (+Z).
	m.column.addBox(0, eyeY, 0.10, 0.28, 0.16, 0.18)
	m.eyepiece.addBox(0, eyeY, 0.20, 0.25, 0.12, 0.04)
	m.lens.addBox(0, eyeY, 0.218, 0.21, 0.086, 0.016)
	// Forward angled holographic projection console below visor.
	m.column.addRotatedBox(0, eyeY-0.15, 0.21, 0.34, 0.032, 0.18, 0.42, 0, 0)
	m.telemetry.addRotatedBox(0, eyeY-0.132, 0.225, 0.30, 0.008, 0.14, 0.42, 0, 0)

	// Orbiting glowing telemetry rings around the photonics mast.
	m.telemetry.addTorus(0, eyeY+0.24+ringDrift, 0, 0.24, 0.010, 28, 8, "y")
	m.telemetry.addTorus(0, eyeY+0.34-ringDrift, 0, 0.185, 0.008, 24, 8, "y")

	// Swept ergonomic dual control grips.
	if handles {
		gY := eyeY - 0.09
		for _, side := range []float64{-1, 1} {
			m.hardware.addCylinderAxis(side*0.14, gY+0.02, 0.12, side*0.24, gY-0.01, 0.22, 0.016, 0.015, 10, true, true)
			m.eyepiece.addCylinderAxis(side*0.24, gY+0.02, 0.22, side*0.26, gY-0.14, 0.25, 0.022, 0.018, 12, true, true)
			m.telemetry.addCylinderAxis(side*0.24, gY+0.02, 0.22, side*0.24, gY+0.034, 0.22, 0.014, 0.014, 10, true, true)
		}
	}
}

// ============================================================================
// Procedural geometry primitives
// ============================================================================

func (m *mprscSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mprscNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprscSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mprscSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mprscSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mprscSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n [3]float64
		p [4][3]float64
	}
	faces := []face{
		{n: [3]float64{0, 0, 1}, p: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, p: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{n: [3]float64{1, 0, 0}, p: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, p: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, p: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, p: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mprscRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var v [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mprscRotateEuler(f.p[i][0], f.p[i][1], f.p[i][2], rx, ry, rz)
			v[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(v[0], v[1], v[2], v[3])
	}
}

func (m *mprscSubmesh) addCylinder(cx, cy0, cz, r0, r1, height float64, segs int, capBottom, capTop bool) {
	m.addCylinderAxis(cx, cy0, cz, cx, cy0+height, cz, r0, r1, segs, capBottom, capTop)
}

func (m *mprscSubmesh) addCylinderAxis(ax, ay, az, bx, by, bz, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Build orthonormal basis (t1, t2) perpendicular to axis u.
	var rx, ry, rz float64
	if math.Abs(uy) < 0.9 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	t1x, t1y, t1z := mprscNormalize3(mprscCross3(ry*uz-rz*uy, rz*ux-rx*uz, rx*uy-ry*ux))
	t2x, t2y, t2z := mprscNormalize3(uy*t1z-uz*t1y, uz*t1x-ux*t1z, ux*t1y-uy*t1x)

	slope := (r0 - r1) / length
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rxDir := t1x*ca + t2x*sa
		ryDir := t1y*ca + t2y*sa
		rzDir := t1z*ca + t2z*sa
		nx, ny, nz := mprscNormalize3(rxDir+ux*slope, ryDir+uy*slope, rzDir+uz*slope)
		ringA[i] = m.addVertex(ax+rxDir*r0, ay+ryDir*r0, az+rzDir*r0, nx, ny, nz, uFrac, 0)
		ringB[i] = m.addVertex(bx+rxDir*r1, by+ryDir*r1, bz+rzDir*r1, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	if capA && r0 > 1e-6 {
		center := m.addVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rxDir := t1x*ca + t2x*sa
			ryDir := t1y*ca + t2y*sa
			rzDir := t1z*ca + t2z*sa
			capRing[i] = m.addVertex(ax+rxDir*r0, ay+ryDir*r0, az+rzDir*r0, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, capRing[next], capRing[i])
		}
	}

	if capB && r1 > 1e-6 {
		center := m.addVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rxDir := t1x*ca + t2x*sa
			ryDir := t1y*ca + t2y*sa
			rzDir := t1z*ca + t2z*sa
			capRing[i] = m.addVertex(bx+rxDir*r1, by+ryDir*r1, bz+rzDir*r1, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, capRing[i], capRing[next])
		}
	}
}

func (m *mprscSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			// Local torus around Y axis: (r*ct, minorR*sp, r*st)
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st
			switch axis {
			case "x":
				lx, ly, lz = ly, lz, lx
				nx, ny, nz = ny, nz, nx
			case "z":
				ly, lz = lz, ly
				ny, nz = nz, ny
			}
			grid[i][j] = m.addVertex(cx+lx, cy+ly, cz+lz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mprscSubmesh) addHydrofoil(cx, cy0, cz, chord, thickness, height float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	pts := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
		// Teardrop/hydrofoil profile: blunt nose at +Z, tapered tail at -Z.
		s := 0.5 * (1.0 - math.Cos(ang)) // 0 at nose (+Z), 1 at tail (-Z)
		z := (0.42 - s) * chord
		taper := math.Sin(ang) * (1.0 - 0.42*s)
		x := taper * (thickness * 0.5)
		pts[i] = [2]float64{x, z}
	}

	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		curr := pts[i%segs]
		prev := pts[(i+segs-1)%segs]
		next := pts[(i+1)%segs]
		tx, tz := next[0]-prev[0], next[1]-prev[1]
		nx, nz := tz, -tx
		u := float64(i) / float64(segs)
		ringBot[i] = m.addVertex(cx+curr[0], cy0, cz+curr[1], nx, 0, nz, u, 0)
		ringTop[i] = m.addVertex(cx+curr[0], cy0+height, cz+curr[1], nx, 0, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringBot[i], ringBot[i+1], ringTop[i+1], ringTop[i])
	}

	// Bottom and top caps.
	cBot := m.addVertex(cx, cy0, cz, 0, -1, 0, 0.5, 0.5)
	cTop := m.addVertex(cx, cy0+height, cz, 0, 1, 0, 0.5, 0.5)
	botCap := make([]uint32, segs)
	topCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		botCap[i] = m.addVertex(cx+pts[i][0], cy0, cz+pts[i][1], 0, -1, 0, 0.5+pts[i][0]/thickness, 0.5+pts[i][1]/chord)
		topCap[i] = m.addVertex(cx+pts[i][0], cy0+height, cz+pts[i][1], 0, 1, 0, 0.5+pts[i][0]/thickness, 0.5+pts[i][1]/chord)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(cBot, botCap[next], botCap[i])
		m.addTri(cTop, topCap[i], topCap[next])
	}
}

func (m *mprscSubmesh) addBoltRing(cx, cy, cz, ringR, boltR, boltH float64, count int) {
	if count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		ang := (float64(i) / float64(count)) * 2.0 * math.Pi
		bx := cx + math.Cos(ang)*ringR
		bz := cz + math.Sin(ang)*ringR
		m.addCylinder(bx, cy, bz, boltR, boltR*0.92, boltH, 6, true, true)
	}
}

func (m *mprscSubmesh) addDome(cx, cy, cz, r float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for ri := 0; ri <= rings; ri++ {
		v := float64(ri) / float64(rings)
		elev := v * (math.Pi * 0.5)
		ce, se := math.Cos(elev), math.Sin(elev)
		grid[ri] = make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			u := float64(si) / float64(segs)
			az := u * 2.0 * math.Pi
			ca, sa := math.Cos(az), math.Sin(az)
			nx, ny, nz := ce*ca, se, ce*sa
			grid[ri][si] = m.addVertex(cx+nx*r, cy+ny*r, cz+nz*r, nx, ny, nz, u, v)
		}
	}
	for ri := 0; ri < rings; ri++ {
		for si := 0; si < segs; si++ {
			m.addQuad(grid[ri][si], grid[ri+1][si], grid[ri+1][si+1], grid[ri][si+1])
		}
	}
}

// ============================================================================
// Math helpers
// ============================================================================

func mprscNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mprscCross3(x, y, z float64) (float64, float64, float64) {
	return x, y, z
}

func mprscRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mprscClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mprscCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}
