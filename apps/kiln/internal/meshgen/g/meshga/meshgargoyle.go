package meshga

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
	mgrgDefaultPreset   = "perched"
	mgrgDefaultFinish   = "limestone"
	mgrgDefaultScale    = 1.0
	mgrgDefaultWingspan = 1.0
	mgrgDefaultSeed     = int64(1)

	mgrgMinScale    = 0.1
	mgrgMaxScale    = 20.0
	mgrgMinWingspan = 0.6
	mgrgMaxWingspan = 1.8
)

var MeshgargoyleCommand = &clikit.Command{
	Name:    "meshgargoyle",
	Summary: "Generate procedural gothic stone gargoyle statue, waterspout grotesque, winged sentinel, gatepost guardian, awakened boss, corbel bust, and gargoyle perch GLBs",
	Define:  mgrgDefine,
}

type mgrgOptions struct {
	Preset   string
	Scale    float64
	Wingspan float64
	Glow     bool
	Moss     bool
	Finish   string
	Seed     int64
}

type mgrgReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Wingspan  float64    `json:"wingspan"`
	Glow      bool       `json:"glow"`
	Moss      bool       `json:"moss"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Bytes     int        `json:"bytes"`
}

type mgrgResult struct {
	clikit.Result
	mgrgReport
}

func mgrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		wingspan float64
		glow     bool
		moss     bool
		finish   string
		seed     int64
		asJSON   bool

		width  float64
		depth  float64
		height float64
		wings  float64
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgrgDefaultPreset, "gargoyle `style`: perched, waterspout, winged, guardian, awakened, bust, or one of "+strings.Join(mgrgpPresetNames, ", ")+", the horned perch, dragon-chimera parapet waterspout and mossy abbey statue sized by -width, -depth and -height")
	fs.Float64Var(&scale, "scale", mgrgDefaultScale, "uniform scale multiplier (0.1..20)")
	fs.Float64Var(&wingspan, "wingspan", mgrgDefaultWingspan, "wing spread multiplier (0.6..1.8)")
	fs.BoolVar(&glow, "lit", false, "include glowing sentinel eyes and rune accents, or glowing eye sockets and corbel lantern with "+strings.Join(mgrgpPresetNames, ", "))
	fs.BoolVar(&moss, "moss", false, "include weathered moss caps on plinth and shoulders")
	fs.StringVar(&finish, "finish", mgrgDefaultFinish, "stone/metal `finish`: limestone, granite, mossy, obsidian, or bronze")
	fs.Int64Var(&seed, "seed", mgrgDefaultSeed, "deterministic PRNG `seed` for weathering and organic variation")
	fs.Float64Var(&width, "width", mgrgpDefaultWidth, "target overall width along X in `metres` with "+strings.Join(mgrgpPresetNames, ", ")+" (0 uses style default)")
	fs.Float64Var(&depth, "depth", mgrgpDefaultDepth, "target overall depth along Z in `metres` with "+strings.Join(mgrgpPresetNames, ", ")+" (0 uses style default)")
	fs.Float64Var(&height, "height", mgrgpDefaultHeight, "target overall height along Y in `metres` with "+strings.Join(mgrgpPresetNames, ", ")+" (0 uses style default)")
	fs.Float64Var(&wings, "wings", mgrgpDefaultWings, "wing opening `factor` from 0 (folded) to 1 (wide open) with "+strings.Join(mgrgpPresetNames, ", ")+"; the other styles take -wingspan")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gargoyle takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gargoyle needs -o <output.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		if p := strings.ToLower(strings.TrimSpace(preset)); mgrgpPresets[p] != "" {
			return mgrgpRun(a, set, mgrgpArgs{preset: p, width: width, depth: depth, height: height, wings: wings, lit: glow, seed: seed, out: outPath, asJSON: asJSON})
		}
		for _, name := range []string{"width", "depth", "height", "wings"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, strings.Join(mgrgpPresetNames, ", "))
			}
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "perched", "waterspout", "winged", "guardian", "awakened", "bust":
		default:
			return clikit.Usagef("-style must be perched, waterspout, winged, guardian, awakened, bust, or %s, got %q", strings.Join(mgrgpPresetNames, ", "), preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "limestone", "granite", "mossy", "obsidian", "bronze":
		default:
			return clikit.Usagef("-finish must be limestone, granite, mossy, obsidian, or bronze, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mgrgMinScale || scale > mgrgMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mgrgMinScale, mgrgMaxScale, scale)
		}
		if math.IsNaN(wingspan) || math.IsInf(wingspan, 0) || wingspan < mgrgMinWingspan || wingspan > mgrgMaxWingspan {
			return clikit.Usagef("-wingspan must be finite and in [%.1f, %.1f], got %v", mgrgMinWingspan, mgrgMaxWingspan, wingspan)
		}

		// Preset- and finish-appropriate defaults when flags were not explicitly set.
		if preset == "awakened" {
			if !set["finish"] {
				finish = "obsidian"
			}
			if !set["lit"] {
				glow = true
			}
		}
		if finish == "mossy" && !set["moss"] {
			moss = true
		}

		opts := mgrgOptions{
			Preset:   preset,
			Scale:    scale,
			Wingspan: wingspan,
			Glow:     glow,
			Moss:     moss,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mgrgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgargoyle"},
			mgrgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, wingspan=%.2f, glow=%t, moss=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Wingspan, rep.Glow, rep.Moss,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mgrgRNG is a deterministic xorshift64* generator for repeatable procedural weathering.
type mgrgRNG struct {
	state uint64
}

func mgrgNewRNG(seed int64) *mgrgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mgrgRNG{state: s}
}

func (r *mgrgRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgrgRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgrgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mgrgSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mgrgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrgSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrgNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrgSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mgrgSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mgrgSub3(p1, p0)
	e2 := mgrgSub3(p3, p0)
	n := mgrgCross3(e1, e2)
	nx, ny, nz := mgrgNormalize3(n[0], n[1], n[2])
	uLen := mgrgLen3(e1)
	vLen := mgrgLen3(e2)
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	m.addQuad(i0, i1, i2, i3)
}

func (m *mgrgSubmesh) addFlatTri(p0, p1, p2 [3]float64) {
	e1 := mgrgSub3(p1, p0)
	e2 := mgrgSub3(p2, p0)
	n := mgrgCross3(e1, e2)
	nx, ny, nz := mgrgNormalize3(n[0], n[1], n[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, mgrgLen3(e1), 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 0, mgrgLen3(e2))
	m.addTri(i0, i1, i2)
}

type mgrgMaterials struct {
	stone  *mgrgSubmesh
	plinth *mgrgSubmesh
	dark   *mgrgSubmesh
	glow   *mgrgSubmesh
	moss   *mgrgSubmesh
	shield *mgrgSubmesh
}

func mgrgNewMaterials() *mgrgMaterials {
	return &mgrgMaterials{
		stone:  &mgrgSubmesh{},
		plinth: &mgrgSubmesh{},
		dark:   &mgrgSubmesh{},
		glow:   &mgrgSubmesh{},
		moss:   &mgrgSubmesh{},
		shield: &mgrgSubmesh{},
	}
}

func (ms *mgrgMaterials) allSubmeshes() []*mgrgSubmesh {
	return []*mgrgSubmesh{ms.stone, ms.plinth, ms.dark, ms.glow, ms.moss, ms.shield}
}

type mgrgPalette struct {
	stoneBase   [3]float64
	stoneRough  float32
	stoneMetal  float32
	plinthBase  [3]float64
	plinthRough float32
	plinthMetal float32
	glowBase    [3]float64
	glowEmiss   [3]float64
	mossBase    [3]float64
	shieldBase  [3]float64
	shieldRough float32
	shieldMetal float32
}

func mgrgPaletteForFinish(finish, preset string) mgrgPalette {
	p := mgrgPalette{
		stoneBase:   [3]float64{0.58, 0.56, 0.51},
		stoneRough:  0.86,
		stoneMetal:  0.02,
		plinthBase:  [3]float64{0.46, 0.45, 0.42},
		plinthRough: 0.90,
		plinthMetal: 0.02,
		glowBase:    [3]float64{0.96, 0.46, 0.14},
		glowEmiss:   [3]float64{1.90, 0.65, 0.16},
		mossBase:    [3]float64{0.24, 0.36, 0.19},
		shieldBase:  [3]float64{0.54, 0.41, 0.24},
		shieldRough: 0.44,
		shieldMetal: 0.78,
	}

	switch finish {
	case "granite":
		p.stoneBase = [3]float64{0.42, 0.43, 0.45}
		p.stoneRough = 0.78
		p.plinthBase = [3]float64{0.33, 0.34, 0.37}
		p.plinthRough = 0.84
	case "mossy":
		p.stoneBase = [3]float64{0.47, 0.49, 0.43}
		p.stoneRough = 0.91
		p.plinthBase = [3]float64{0.37, 0.39, 0.34}
		p.plinthRough = 0.93
		p.mossBase = [3]float64{0.22, 0.38, 0.17}
	case "obsidian":
		p.stoneBase = [3]float64{0.11, 0.11, 0.13}
		p.stoneRough = 0.32
		p.stoneMetal = 0.14
		p.plinthBase = [3]float64{0.16, 0.16, 0.19}
		p.plinthRough = 0.62
		p.plinthMetal = 0.08
		p.glowBase = [3]float64{0.98, 0.20, 0.12}
		p.glowEmiss = [3]float64{2.20, 0.34, 0.14}
	case "bronze":
		p.stoneBase = [3]float64{0.40, 0.35, 0.25}
		p.stoneRough = 0.42
		p.stoneMetal = 0.82
		p.plinthBase = [3]float64{0.35, 0.35, 0.34}
		p.plinthRough = 0.85
		p.plinthMetal = 0.05
		p.shieldBase = [3]float64{0.62, 0.49, 0.28}
		p.shieldRough = 0.34
		p.shieldMetal = 0.88
	}

	if preset == "awakened" && finish != "obsidian" {
		p.glowBase = [3]float64{0.98, 0.24, 0.14}
		p.glowEmiss = [3]float64{2.10, 0.40, 0.16}
	}
	return p
}

func mgrgBuild(opts mgrgOptions) (*scenemodel.Built, mgrgReport, error) {
	rng := mgrgNewRNG(opts.Seed)
	mats := mgrgNewMaterials()

	switch opts.Preset {
	case "perched":
		mgrgBuildPerched(mats, opts, rng)
	case "waterspout":
		mgrgBuildWaterspout(mats, opts, rng)
	case "winged":
		mgrgBuildWinged(mats, opts, rng)
	case "guardian":
		mgrgBuildGuardian(mats, opts, rng)
	case "awakened":
		mgrgBuildAwakened(mats, opts, rng)
	case "bust":
		mgrgBuildBust(mats, opts, rng)
	default:
		return nil, mgrgReport{}, fmt.Errorf("gen mesh gargoyle: unknown style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range mats.allSubmeshes() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mgrgReport{}, errors.New("gen mesh gargoyle: generated empty geometry")
	}
	s := float32(opts.Scale)
	yShift := float32(minY)
	for _, sub := range mats.allSubmeshes() {
		for i := range sub.positions {
			sub.positions[i].X *= s
			sub.positions[i].Y = (sub.positions[i].Y - yShift) * s
			sub.positions[i].Z *= s
		}
	}

	pal := mgrgPaletteForFinish(opts.Finish, opts.Preset)

	type mgrgMatDef struct {
		sub *mgrgSubmesh
		mat scenemodel.Material
	}
	matDefs := []mgrgMatDef{
		{
			sub: mats.stone,
			mat: scenemodel.Material{
				Name:      "gargoyle_stone",
				BaseColor: math3d.Vec4{X: float32(pal.stoneBase[0]), Y: float32(pal.stoneBase[1]), Z: float32(pal.stoneBase[2]), W: 1.0},
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
		{
			sub: mats.plinth,
			mat: scenemodel.Material{
				Name:      "gargoyle_plinth",
				BaseColor: math3d.Vec4{X: float32(pal.plinthBase[0]), Y: float32(pal.plinthBase[1]), Z: float32(pal.plinthBase[2]), W: 1.0},
				Roughness: pal.plinthRough,
				Metallic:  pal.plinthMetal,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "gargoyle_eyes_dark",
				BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1.0},
				Roughness: 0.95,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.glow,
			mat: scenemodel.Material{
				Name:      "gargoyle_eyes_glow",
				BaseColor: math3d.Vec4{X: float32(pal.glowBase[0]), Y: float32(pal.glowBase[1]), Z: float32(pal.glowBase[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(pal.glowEmiss[0]), Y: float32(pal.glowEmiss[1]), Z: float32(pal.glowEmiss[2])},
				Roughness: 0.20,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.moss,
			mat: scenemodel.Material{
				Name:      "gargoyle_moss",
				BaseColor: math3d.Vec4{X: float32(pal.mossBase[0]), Y: float32(pal.mossBase[1]), Z: float32(pal.mossBase[2]), W: 1.0},
				Roughness: 0.94,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.shield,
			mat: scenemodel.Material{
				Name:      "gargoyle_shield",
				BaseColor: math3d.Vec4{X: float32(pal.shieldBase[0]), Y: float32(pal.shieldBase[1]), Z: float32(pal.shieldBase[2]), W: 1.0},
				Roughness: pal.shieldRough,
				Metallic:  pal.shieldMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gargoyle")
	if err := root.AddChild(node); err != nil {
		return nil, mgrgReport{}, fmt.Errorf("gen mesh gargoyle: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gargoyle": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gargoyle",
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

	rep := mgrgReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Wingspan:  opts.Wingspan,
		Glow:      opts.Glow,
		Moss:      opts.Moss,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrgCleanVec3(bMin),
		BoundsMax: mgrgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrgWriteGLB(outPath string, opts mgrgOptions) (mgrgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrgReport{}, errors.New("gen mesh gargoyle: output path is required")
	}

	built, rep, err := mgrgBuild(opts)
	if err != nil {
		return mgrgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrgReport{}, fmt.Errorf("gen mesh gargoyle: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrgReport{}, fmt.Errorf("gen mesh gargoyle: mkdir: %w", err)
	}
	if err := mgrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrgReport{}, fmt.Errorf("gen mesh gargoyle: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mgrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgargoyle-*.tmp")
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

// --- Preset builders ---

// mgrgBuildPerched builds a classic crouching gothic cathedral gargoyle on a chamfered corniced stone plinth.
func mgrgBuildPerched(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	plinthH := 0.76
	mgrgAddGothicPlinth(m.plinth, 0.88, 0.88, plinthH, false)

	baseY := plinthH
	// Hunched pelvis and muscular ribcage.
	mgrgAddEllipsoid(m.stone, 0, baseY+0.24, -0.14, 0.21, 0.19, 0.22, 0.15, 0, 0, 8, 12, 0.03, rng)
	mgrgAddEllipsoid(m.stone, 0, baseY+0.50, 0.02, 0.25, 0.24, 0.23, -0.35, 0, 0, 9, 14, 0.03, rng)
	// Spine ridge connecting pelvis to upper back.
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.18, -0.26},
		{0, baseY + 0.42, -0.22},
		{0, baseY + 0.64, -0.08},
		{0, baseY + 0.72, 0.10},
	}, []float64{0.10, 0.13, 0.14, 0.11}, 8, true, true)
	// Dorsal vertebral spikes along hunched back.
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		sy := baseY + 0.34 + t*0.32
		sz := -0.28 + t*0.18
		mgrgAddTaperedBox(m.stone, 0, sy, sz, 0, sy+0.09, sz-0.06, 0.05, 0.06, 0.012, 0.015)
	}

	// Haunches, crouched hind legs, and clawed feet gripping plinth.
	for _, side := range []float64{-1, 1} {
		// Thigh & calf.
		mgrgAddEllipsoid(m.stone, side*0.21, baseY+0.26, -0.06, 0.11, 0.15, 0.16, 0.55, side*0.18, 0, 7, 10, 0.02, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.22, baseY + 0.30, 0.04},
			{side * 0.23, baseY + 0.16, -0.10},
			{side * 0.22, baseY + 0.05, 0.02},
		}, []float64{0.075, 0.062, 0.055}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.22, baseY, 0.06, 1.0, 1.0)

		// Muscular shoulders and forelegs bracing on plinth front edge.
		mgrgAddEllipsoid(m.stone, side*0.23, baseY+0.57, 0.08, 0.11, 0.11, 0.11, 0, 0, 0, 7, 10, 0.02, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.23, baseY + 0.56, 0.09},
			{side * 0.26, baseY + 0.32, 0.20},
			{side * 0.20, baseY + 0.06, 0.27},
		}, []float64{0.078, 0.064, 0.052}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.20, baseY, 0.30, 1.0, 0.92)

		// Folded angular bat-like gothic stone wings.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.16, baseY + 0.58, -0.08},
			0.52, 0.68, 0.42, opts.Wingspan, rng)
	}

	// Curled gothic stone tail wrapping around the left haunch.
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.17, -0.28},
		{-0.16, baseY + 0.11, -0.34},
		{-0.33, baseY + 0.07, -0.22},
		{-0.35, baseY + 0.06, 0.02},
		{-0.29, baseY + 0.09, 0.18},
	}, []float64{0.058, 0.048, 0.040, 0.032, 0.020}, 8, true, true)
	// Spade tip on tail.
	mgrgAddTaperedBox(m.stone, -0.29, baseY+0.09, 0.18, -0.26, baseY+0.12, 0.26, 0.055, 0.022, 0.01, 0.01)

	// Horned gargoyle head gazing forward and slightly down.
	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, baseY + 0.74, 0.19}, 0.26, 1.0, true, false, opts.Glow, rng)

	if opts.Glow {
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{0, baseY + 0.56, 0.24}, {0, baseY + 0.36, 0.21}},
			{{-0.10, baseY + 0.52, 0.22}, {0.10, baseY + 0.52, 0.22}},
			{{0, 0.52, 0.37}, {0, 0.24, 0.37}},
		}, 0.012)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.34, baseY + 0.01, 0.32, 0.11},
			{0.33, baseY + 0.01, -0.30, 0.12},
			{-0.32, baseY + 0.01, -0.31, 0.10},
			{0.23, baseY + 0.66, 0.06, 0.08},
			{-0.23, baseY + 0.65, 0.05, 0.08},
			{0.0, baseY + 0.70, -0.06, 0.09},
		}, rng)
	}
}

// mgrgBuildWaterspout builds a cantilevered horizontal gothic cathedral roof drainage spout gargoyle extending from a masonry corbel.
func mgrgBuildWaterspout(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	// Carved masonry wall corbel block at rear (-Z).
	corbelTop := 0.92
	mgrgAddCorbelBlock(m.plinth, 0.56, 0.54, corbelTop)

	// Horizontal cantilevered drainage body projecting forward along +Z.
	bodyY := corbelTop - 0.18
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, bodyY + 0.02, -0.10},
		{0, bodyY + 0.04, 0.24},
		{0, bodyY + 0.02, 0.62},
		{0, bodyY - 0.01, 0.96},
	}, []float64{0.20, 0.19, 0.17, 0.15}, 10, true, true)

	// Recessed drainage trough walls along the spine leading to the spout mouth.
	for _, side := range []float64{-1, 1} {
		mgrgAddBox(m.stone, side*0.085, bodyY+0.20, 0.34, 0.045, 0.075, 0.92, 0, 0, 0)
	}
	mgrgAddBox(m.dark, 0, bodyY+0.175, 0.34, 0.12, 0.02, 0.90, 0, 0, 0)

	// Bracing forelegs gripping the corbel ledge and tucked hind haunches.
	for _, side := range []float64{-1, 1} {
		mgrgAddEllipsoid(m.stone, side*0.18, bodyY-0.02, 0.14, 0.10, 0.12, 0.15, 0.2, 0, 0, 7, 10, 0.02, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.17, bodyY - 0.02, 0.58},
			{side * 0.20, bodyY - 0.18, 0.42},
			{side * 0.16, bodyY - 0.28, 0.24},
		}, []float64{0.068, 0.056, 0.048}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.16, bodyY-0.31, 0.24, -0.5, 0.85)

		// Swept horizontal angular stone wings along flanks.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.14, bodyY + 0.08, 0.48},
			0.44, 0.35, 0.58, opts.Wingspan, rng)
	}

	// Open-mouthed drainage spout head projecting at front (+Z).
	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, bodyY + 0.01, 1.08}, 0.14, 1.05, true, true, opts.Glow, rng)
	// Extended lower water-lip spout channel.
	mgrgAddTaperedBox(m.stone, 0, bodyY-0.11, 1.18, 0, bodyY-0.13, 1.38, 0.13, 0.05, 0.08, 0.03)
	mgrgAddBox(m.dark, 0, bodyY-0.08, 1.24, 0.075, 0.04, 0.18, 0.10, 0, 0)

	if opts.Glow {
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{-0.18, bodyY + 0.04, 0.30}, {-0.16, bodyY + 0.02, 0.72}},
			{{0.18, bodyY + 0.04, 0.30}, {0.16, bodyY + 0.02, 0.72}},
		}, 0.011)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.18, corbelTop + 0.01, -0.05, 0.10},
			{0.17, corbelTop + 0.01, -0.12, 0.10},
			{0.0, bodyY + 0.23, 0.16, 0.08},
			{-0.14, bodyY + 0.15, 0.56, 0.07},
			{0.14, bodyY + 0.15, 0.56, 0.07},
		}, rng)
	}
}

// mgrgBuildWinged builds a dramatic sentinel gargoyle with wide spread angular wings atop a stepped gothic column.
func mgrgBuildWinged(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	colH := 1.24
	// Stepped gothic column pedestal.
	mgrgAddGothicPlinth(m.plinth, 0.94, 0.94, colH, true)

	baseY := colH
	// Rearing upright muscular torso.
	mgrgAddEllipsoid(m.stone, 0, baseY+0.26, -0.08, 0.20, 0.20, 0.20, 0.10, 0, 0, 8, 12, 0.025, rng)
	mgrgAddEllipsoid(m.stone, 0, baseY+0.60, 0.02, 0.27, 0.28, 0.22, -0.12, 0, 0, 9, 14, 0.03, rng)
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.22, -0.16},
		{0, baseY + 0.54, -0.14},
		{0, baseY + 0.84, -0.02},
		{0, baseY + 0.94, 0.08},
	}, []float64{0.11, 0.14, 0.13, 0.10}, 8, true, true)

	for _, side := range []float64{-1, 1} {
		// Planted muscular hind legs.
		mgrgAddEllipsoid(m.stone, side*0.21, baseY+0.28, -0.03, 0.11, 0.16, 0.15, 0.35, side*0.12, 0, 7, 10, 0.02, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.22, baseY + 0.30, 0.04},
			{side * 0.24, baseY + 0.16, -0.08},
			{side * 0.22, baseY + 0.05, 0.06},
		}, []float64{0.075, 0.062, 0.055}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.22, baseY, 0.10, 1.0, 1.02)

		// Raised defensive clawed forelimbs.
		mgrgAddEllipsoid(m.stone, side*0.26, baseY+0.68, 0.04, 0.12, 0.11, 0.11, 0, 0, 0, 7, 10, 0.02, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.26, baseY + 0.68, 0.04},
			{side * 0.40, baseY + 0.56, 0.18},
			{side * 0.34, baseY + 0.72, 0.34},
		}, []float64{0.080, 0.066, 0.052}, 8, true, true)
		// Raised talons.
		for k := -1; k <= 1; k++ {
			off := float64(k) * 0.032
			mgrgAddTaperedBox(m.stone,
				side*0.34+off, baseY+0.72, 0.34,
				side*0.35+off*1.3, baseY+0.79, 0.43,
				0.022, 0.022, 0.006, 0.006)
		}

		// Dramatic wide-spread raised angular gothic stone wings.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.16, baseY + 0.68, -0.08},
			0.98, 0.96, 0.16, opts.Wingspan*1.12, rng)
	}

	// Coiled tail descending along the column capital.
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.18, -0.22},
		{0.18, baseY + 0.10, -0.32},
		{0.34, baseY + 0.05, -0.16},
		{0.34, baseY + 0.04, 0.12},
	}, []float64{0.055, 0.046, 0.036, 0.022}, 8, true, true)

	// Roaring horned head.
	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, baseY + 0.98, 0.14}, -0.08, 1.05, true, true, opts.Glow, rng)

	if opts.Glow {
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{0, baseY + 0.72, 0.24}, {0, baseY + 0.44, 0.22}},
			{{-0.14, baseY + 0.62, 0.21}, {0.14, baseY + 0.62, 0.21}},
			{{0, 0.85, 0.34}, {0, 0.35, 0.34}},
		}, 0.013)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.36, baseY + 0.01, 0.32, 0.11},
			{0.36, baseY + 0.01, -0.32, 0.12},
			{-0.26, baseY + 0.77, 0.02, 0.08},
			{0.26, baseY + 0.77, 0.02, 0.08},
			{0.34, 0.22, 0.34, 0.12},
		}, rng)
	}
}

// mgrgBuildGuardian builds a seated cathedral gatepost lion/griffin heraldic stone sentinel holding a carved bronze shield.
func mgrgBuildGuardian(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	plinthH := 0.82
	mgrgAddGothicPlinth(m.plinth, 0.96, 0.96, plinthH, false)

	baseY := plinthH
	// Seated noble haunches and upright heraldic chest.
	mgrgAddEllipsoid(m.stone, 0, baseY+0.24, -0.14, 0.26, 0.23, 0.26, 0.05, 0, 0, 9, 14, 0.02, rng)
	mgrgAddEllipsoid(m.stone, 0, baseY+0.62, -0.02, 0.28, 0.30, 0.24, -0.10, 0, 0, 9, 14, 0.02, rng)
	// Sculpted heraldic mane / feathered griffin ruff collar.
	for i := 0; i < 10; i++ {
		ang := float64(i) * (2 * math.Pi / 10.0)
		mx := math.Sin(ang) * 0.22
		mz := -0.01 + math.Cos(ang)*0.19
		my := baseY + 0.84 + math.Cos(ang)*0.04
		mgrgAddEllipsoid(m.stone, mx, my, mz, 0.09, 0.12, 0.08, 0.25*math.Cos(ang), ang, 0, 6, 8, 0.02, rng)
	}

	for _, side := range []float64{-1, 1} {
		// Seated lion/griffin haunches and paws.
		mgrgAddEllipsoid(m.stone, side*0.24, baseY+0.20, -0.08, 0.13, 0.17, 0.20, 0.30, side*0.14, 0, 7, 10, 0.02, rng)
		mgrgAddClawFoot(m.stone, side*0.24, baseY, 0.06, 1.0, 1.05)

		// Upright forelegs gripping the sides of the heraldic shield.
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.24, baseY + 0.68, 0.04},
			{side * 0.27, baseY + 0.44, 0.16},
			{side * 0.21, baseY + 0.34, 0.30},
		}, []float64{0.082, 0.068, 0.058}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.20, baseY+0.31, 0.32, 0.8, 0.85)

		// Regal folded heraldic wings.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.18, baseY + 0.68, -0.10},
			0.48, 0.72, 0.48, opts.Wingspan, rng)
	}

	// Curled lion tail resting against plinth.
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.14, -0.34},
		{0.20, baseY + 0.10, -0.36},
		{0.34, baseY + 0.08, -0.18},
		{0.33, baseY + 0.14, 0.02},
	}, []float64{0.052, 0.042, 0.036, 0.055}, 8, true, true)

	// Carved gothic heater shield held at front of plinth.
	mgrgAddShield(m.stone, m.shield, 0, baseY+0.33, 0.33, 0.44, 0.58, 0.065)

	// Proud crested sentinel head.
	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, baseY + 0.98, 0.10}, 0.06, 1.06, true, false, opts.Glow, rng)

	if opts.Glow {
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{0, baseY + 0.48, 0.37}, {0, baseY + 0.18, 0.37}},
			{{-0.12, baseY + 0.36, 0.37}, {0.12, baseY + 0.36, 0.37}},
		}, 0.012)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.36, baseY + 0.01, -0.32, 0.12},
			{0.36, baseY + 0.01, -0.32, 0.12},
			{-0.26, baseY + 0.78, 0.02, 0.08},
			{0.26, baseY + 0.78, 0.02, 0.08},
			{-0.36, 0.18, 0.36, 0.11},
		}, rng)
	}
}

// mgrgBuildAwakened builds a dark obsidian/basalt dungeon boss sentinel gargoyle with glowing eyes and cracked rune veins.
func mgrgBuildAwakened(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	plinthH := 0.86
	mgrgAddGothicPlinth(m.plinth, 1.04, 1.04, plinthH, false)

	// Fractured angular basalt shards around plinth base.
	for i := 0; i < 6; i++ {
		ang := float64(i)*(math.Pi/3.0) + rng.rangeF(-0.18, 0.18)
		r := 0.56 + rng.rangeF(0.0, 0.10)
		sx := math.Cos(ang) * r
		sz := math.Sin(ang) * r
		sh := 0.16 + rng.rangeF(0.04, 0.16)
		mgrgAddTaperedBox(m.plinth, sx, 0, sz, sx*0.92, sh, sz*0.92, 0.14, 0.12, 0.04, 0.04)
	}

	baseY := plinthH
	// Massive armored demonic torso.
	mgrgAddEllipsoid(m.stone, 0, baseY+0.30, -0.10, 0.24, 0.22, 0.24, 0.12, 0, 0, 8, 12, 0.04, rng)
	mgrgAddEllipsoid(m.stone, 0, baseY+0.68, 0.04, 0.32, 0.30, 0.26, -0.22, 0, 0, 9, 14, 0.04, rng)
	// Jagged dorsal obsidian spine plates.
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		sy := baseY + 0.36 + t*0.54
		sz := -0.26 + t*0.18
		mgrgAddTaperedBox(m.stone, 0, sy, sz, 0, sy+0.14, sz-0.09, 0.07, 0.08, 0.012, 0.014)
	}

	for _, side := range []float64{-1, 1} {
		// Heavy legs planted wide in battle stance.
		mgrgAddEllipsoid(m.stone, side*0.26, baseY+0.32, -0.04, 0.13, 0.18, 0.17, 0.42, side*0.16, 0, 7, 10, 0.03, rng)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.27, baseY + 0.34, 0.04},
			{side * 0.29, baseY + 0.18, -0.10},
			{side * 0.27, baseY + 0.06, 0.08},
		}, []float64{0.088, 0.072, 0.064}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.27, baseY, 0.12, 1.0, 1.15)

		// Spiked pauldrons and heavy clawed arms.
		mgrgAddEllipsoid(m.stone, side*0.30, baseY+0.78, 0.05, 0.15, 0.13, 0.14, 0, 0, side*0.2, 7, 10, 0.03, rng)
		mgrgAddTaperedBox(m.stone, side*0.34, baseY+0.84, 0.04, side*0.46, baseY+0.98, 0.0, 0.08, 0.08, 0.012, 0.012)
		mgrgAddLatheTube(m.stone, [][3]float64{
			{side * 0.30, baseY + 0.74, 0.06},
			{side * 0.42, baseY + 0.46, 0.22},
			{side * 0.30, baseY + 0.12, 0.34},
		}, []float64{0.092, 0.076, 0.062}, 8, true, true)
		mgrgAddClawFoot(m.stone, side*0.30, baseY+0.06, 0.37, 1.0, 1.05)

		// Wide flared boss wings.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.20, baseY + 0.76, -0.08},
			0.88, 0.88, 0.24, opts.Wingspan*1.08, rng)
	}

	// Barbed tail.
	mgrgAddLatheTube(m.stone, [][3]float64{
		{0, baseY + 0.20, -0.28},
		{-0.22, baseY + 0.14, -0.38},
		{-0.42, baseY + 0.10, -0.20},
		{-0.40, baseY + 0.18, 0.08},
	}, []float64{0.068, 0.055, 0.044, 0.024}, 8, true, true)
	mgrgAddTaperedBox(m.stone, -0.40, baseY+0.18, 0.08, -0.36, baseY+0.26, 0.22, 0.075, 0.028, 0.01, 0.01)

	// Horned roaring boss head with crown spikes.
	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, baseY + 1.06, 0.18}, 0.16, 1.15, true, true, opts.Glow, rng)
	mgrgAddTaperedBox(m.stone, 0, baseY+1.22, 0.14, 0, baseY+1.38, 0.08, 0.05, 0.06, 0.01, 0.01)

	if opts.Glow {
		// Cracked glowing rune veins across chest, forearms, wings, and plinth.
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{0, baseY + 0.84, 0.29}, {0, baseY + 0.44, 0.26}},
			{{-0.18, baseY + 0.74, 0.26}, {0, baseY + 0.64, 0.29}},
			{{0.18, baseY + 0.74, 0.26}, {0, baseY + 0.64, 0.29}},
			{{-0.14, baseY + 0.56, 0.27}, {0.14, baseY + 0.56, 0.27}},
			{{-0.36, baseY + 0.48, 0.26}, {-0.31, baseY + 0.22, 0.34}},
			{{0.36, baseY + 0.48, 0.26}, {0.31, baseY + 0.22, 0.34}},
			{{-0.24, 0.62, 0.44}, {-0.10, 0.32, 0.44}},
			{{0.24, 0.62, 0.44}, {0.10, 0.32, 0.44}},
			{{0, 0.66, 0.44}, {0, 0.22, 0.44}},
		}, 0.015)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.40, baseY + 0.01, 0.36, 0.11},
			{0.40, baseY + 0.01, -0.36, 0.12},
			{-0.30, baseY + 0.90, 0.04, 0.08},
			{0.30, baseY + 0.90, 0.04, 0.08},
		}, rng)
	}
}

// mgrgBuildBust builds a wall-mounted gothic grotesque stone corbel head.
func mgrgBuildBust(m *mgrgMaterials, opts mgrgOptions, rng *mgrgRNG) {
	corbelH := 0.62
	mgrgAddCorbelBlock(m.plinth, 0.54, 0.44, corbelH)

	// Sculpted grotesque neck, shoulders, and vestigial stone wing collar emerging from corbel.
	headY := corbelH - 0.10
	mgrgAddEllipsoid(m.stone, 0, headY-0.06, 0.12, 0.25, 0.20, 0.18, 0.10, 0, 0, 8, 12, 0.025, rng)
	for _, side := range []float64{-1, 1} {
		// Vestigial carved wing-scroll ears/collar framing the bust.
		mgrgAddWing(m.stone, side, [3]float64{side * 0.18, headY - 0.02, 0.04},
			0.30, 0.32, 0.62, opts.Wingspan*0.65, rng)
	}

	mgrgAddGargoyleHead(m.stone, m.dark, m.glow, [3]float64{0, headY + 0.06, 0.28}, 0.18, 1.22, true, true, opts.Glow, rng)

	if opts.Glow {
		mgrgAddRuneVeins(m.glow, [][2][3]float64{
			{{0, headY + 0.22, 0.42}, {0, headY + 0.12, 0.45}},
			{{-0.12, headY - 0.14, 0.28}, {0.12, headY - 0.14, 0.28}},
		}, 0.011)
	}

	if opts.Moss {
		mgrgAddMossPatches(m.moss, [][4]float64{
			{-0.18, corbelH + 0.01, -0.02, 0.10},
			{0.18, corbelH + 0.01, -0.02, 0.10},
			{0.0, headY + 0.25, 0.22, 0.08},
		}, rng)
	}
}

// --- Architectural & anatomical builders ---

func mgrgAddGothicPlinth(sub *mgrgSubmesh, w, d, h float64, tallColumn bool) {
	// Step 1: broad chamfered plinth base.
	baseH := h * 0.18
	mgrgAddTaperedBox(sub, 0, 0, 0, 0, baseH*0.55, 0, w, d, w, d)
	mgrgAddTaperedBox(sub, 0, baseH*0.55, 0, 0, baseH, 0, w, d, w*0.86, d*0.86)

	// Step 2: recessed dado or tall gothic column shaft with corner buttresses.
	corniceH := h * 0.16
	shaftBottom := baseH
	shaftTop := h - corniceH
	shaftW := w * 0.74
	shaftD := d * 0.74
	if tallColumn {
		shaftW = w * 0.64
		shaftD = d * 0.64
	}
	mgrgAddTaperedBox(sub, 0, shaftBottom, 0, 0, shaftTop, 0, shaftW, shaftD, shaftW*0.96, shaftD*0.96)

	// Corner gothic buttress ribs / colonnettes.
	bx := shaftW * 0.50
	bz := shaftD * 0.50
	ribW := w * 0.11
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgrgAddTaperedBox(sub, sx*bx, shaftBottom, sz*bz, sx*bx*0.96, shaftTop, sz*bz*0.96, ribW, ribW, ribW*0.86, ribW*0.86)
		}
	}

	// Step 3: overhanging gothic cornice molding cap.
	midC := shaftTop + corniceH*0.48
	mgrgAddTaperedBox(sub, 0, shaftTop, 0, 0, midC, 0, shaftW*0.98, shaftD*0.98, w*0.96, d*0.96)
	mgrgAddTaperedBox(sub, 0, midC, 0, 0, h, 0, w*0.96, d*0.96, w*0.92, d*0.92)
}

func mgrgAddCorbelBlock(sub *mgrgSubmesh, w, d, h float64) {
	// Rear wall mounting backplate.
	mgrgAddBox(sub, 0, h*0.5, -d*0.36, w, h, d*0.28, 0, 0, 0)
	// Stepped gothic ogee-style corbel underside tiers.
	mgrgAddTaperedBox(sub, 0, h*0.04, -d*0.18, 0, h*0.34, -d*0.10, w*0.44, d*0.30, w*0.64, d*0.48)
	mgrgAddTaperedBox(sub, 0, h*0.34, -d*0.10, 0, h*0.72, 0.0, w*0.64, d*0.48, w*0.88, d*0.74)
	// Top cornice cap.
	mgrgAddTaperedBox(sub, 0, h*0.72, 0.0, 0, h, 0.02, w*0.90, d*0.76, w*1.02, d*0.92)
}

func mgrgAddGargoyleHead(stone, dark, glow *mgrgSubmesh, pos [3]float64, pitch, sc float64, horned, openMouth, glowing bool, rng *mgrgRNG) {
	cx, cy, cz := pos[0], pos[1], pos[2]
	cosP := math.Cos(pitch)
	sinP := math.Sin(pitch)
	xf := func(lx, ly, lz float64) [3]float64 {
		// Pitch around X axis (+pitch tilts snout downward).
		ry := ly*cosP - lz*sinP
		rz := ly*sinP + lz*cosP
		return [3]float64{cx + lx*sc, cy + ry*sc, cz + rz*sc}
	}

	// Cranium & heavy brow ridge.
	cPos := xf(0, 0.03, 0.0)
	mgrgAddEllipsoid(stone, cPos[0], cPos[1], cPos[2], 0.13*sc, 0.12*sc, 0.15*sc, pitch, 0, 0, 8, 12, 0.02, rng)
	bPos := xf(0, 0.075, 0.11)
	mgrgAddBox(stone, bPos[0], bPos[1], bPos[2], 0.21*sc, 0.055*sc, 0.08*sc, pitch+0.15, 0, 0)

	// Upper snout.
	sPos := xf(0, -0.01, 0.16)
	mgrgAddBox(stone, sPos[0], sPos[1], sPos[2], 0.13*sc, 0.085*sc, 0.14*sc, pitch, 0, 0)

	// Lower jaw (snarling or wide open for waterspout/roaring sentinel).
	jawDrop := -0.085
	jawPitch := pitch + 0.12
	if openMouth {
		jawDrop = -0.125
		jawPitch = pitch + 0.42
		// Dark open mouth cavity.
		mPos := xf(0, -0.065, 0.15)
		mgrgAddBox(dark, mPos[0], mPos[1], mPos[2], 0.095*sc, 0.065*sc, 0.11*sc, pitch+0.15, 0, 0)
	}
	jPos := xf(0, jawDrop, 0.14)
	mgrgAddBox(stone, jPos[0], jPos[1], jPos[2], 0.115*sc, 0.055*sc, 0.14*sc, jawPitch, 0, 0)

	// Fangs on upper snout.
	for _, side := range []float64{-1, 1} {
		fTop := xf(side*0.042, -0.045, 0.21)
		fBot := xf(side*0.042, -0.095, 0.21)
		mgrgAddTaperedBox(stone, fTop[0], fTop[1], fTop[2], fBot[0], fBot[1], fBot[2], 0.020*sc, 0.020*sc, 0.005*sc, 0.005*sc)
	}

	// Pointed bat-like gothic ears.
	for _, side := range []float64{-1, 1} {
		eBase := xf(side*0.11, 0.04, -0.02)
		eTip := xf(side*0.24, 0.14, -0.14)
		mgrgAddTaperedBox(stone, eBase[0], eBase[1], eBase[2], eTip[0], eTip[1], eTip[2], 0.045*sc, 0.065*sc, 0.008*sc, 0.012*sc)
	}

	// Swept curved stone horns.
	if horned {
		for _, side := range []float64{-1, 1} {
			mgrgAddLatheTube(stone, [][3]float64{
				xf(side*0.065, 0.095, 0.03),
				xf(side*0.125, 0.195, -0.04),
				xf(side*0.175, 0.275, -0.16),
				xf(side*0.145, 0.345, -0.25),
			}, []float64{0.038 * sc, 0.030 * sc, 0.020 * sc, 0.007 * sc}, 7, true, true)
		}
	}

	// Recessed dark eye sockets + optional glowing sentinel eyes.
	for _, side := range []float64{-1, 1} {
		sockPos := xf(side*0.062, 0.032, 0.132)
		mgrgAddEllipsoid(dark, sockPos[0], sockPos[1], sockPos[2], 0.028*sc, 0.022*sc, 0.024*sc, pitch, 0, 0, 6, 8, 0, rng)
		if glowing {
			eyePos := xf(side*0.062, 0.032, 0.148)
			mgrgAddEllipsoid(glow, eyePos[0], eyePos[1], eyePos[2], 0.022*sc, 0.016*sc, 0.018*sc, pitch, 0, 0, 6, 8, 0, rng)
		}
	}
}

func mgrgAddClawFoot(sub *mgrgSubmesh, cx, cy, cz, dirZ, sc float64) {
	// Ankle knuckle pad.
	mgrgAddBox(sub, cx, cy+0.032*sc, cz, 0.095*sc, 0.064*sc, 0.095*sc, 0, 0, 0)
	// Three splayed front talons.
	angles := []float64{-0.38, 0.0, 0.38}
	for _, ang := range angles {
		dx := math.Sin(ang) * 0.095 * sc
		dz := math.Cos(ang) * 0.095 * sc * dirZ
		mgrgAddTaperedBox(sub,
			cx+dx*0.3, cy+0.030*sc, cz+dz*0.3,
			cx+dx, cy+0.008*sc, cz+dz,
			0.026*sc, 0.026*sc, 0.008*sc, 0.008*sc)
	}
	// Rear spur talon.
	mgrgAddTaperedBox(sub,
		cx, cy+0.028*sc, cz-0.03*sc*dirZ,
		cx, cy+0.008*sc, cz-0.08*sc*dirZ,
		0.024*sc, 0.024*sc, 0.008*sc, 0.008*sc)
}

// mgrgAddWing builds an articulated angular gothic bat-like stone wing with bone spars and thickened stone membrane panels.
func mgrgAddWing(sub *mgrgSubmesh, side float64, root [3]float64, spread, elevation, fold, wingspan float64, rng *mgrgRNG) {
	w := wingspan
	// Shoulder -> elbow -> wrist apex.
	elbow := [3]float64{
		root[0] + side*(0.24*spread*w),
		root[1] + 0.16*elevation,
		root[2] - 0.20*fold - 0.06,
	}
	wrist := [3]float64{
		root[0] + side*(0.46*spread*w),
		root[1] + 0.46*elevation,
		root[2] - 0.18*fold + 0.02,
	}

	// Leading-edge wing arm spar.
	mgrgAddLatheTube(sub, [][3]float64{root, elbow, wrist}, []float64{0.052, 0.042, 0.034}, 7, true, true)
	// Wrist thumb claw spur.
	thumbTip := [3]float64{wrist[0] + side*0.03, wrist[1] + 0.10, wrist[2] + 0.07}
	mgrgAddTaperedBox(sub, wrist[0], wrist[1], wrist[2], thumbTip[0], thumbTip[1], thumbTip[2], 0.026, 0.026, 0.006, 0.006)

	// Four radiating finger ribs + flank anchor forming angular gothic wing scallops.
	tips := [][3]float64{
		{
			root[0] + side*(0.94*spread*w),
			root[1] + 0.64*elevation,
			root[2] - 0.24*fold - 0.10,
		},
		{
			root[0] + side*(0.84*spread*w),
			root[1] + 0.24*elevation,
			root[2] - 0.34*fold - 0.14,
		},
		{
			root[0] + side*(0.58*spread*w),
			root[1] - 0.06*elevation,
			root[2] - 0.36*fold - 0.14,
		},
		{
			root[0] + side*(0.30*spread*w),
			root[1] - 0.24*elevation,
			root[2] - 0.28*fold - 0.10,
		},
	}
	flank := [3]float64{root[0] + side*0.04, root[1] - 0.28, root[2] - 0.08}

	for i, tip := range tips {
		r0 := 0.028 - float64(i)*0.003
		if r0 < 0.016 {
			r0 = 0.016
		}
		mid := mgrgLerp3(wrist, tip, 0.5)
		mid[1] += 0.03 * elevation
		mid[2] += rng.rangeF(-0.01, 0.01)
		mgrgAddLatheTube(sub, [][3]float64{wrist, mid, tip}, []float64{r0, r0 * 0.72, 0.008}, 6, true, true)
	}

	// Thickened stone wing membrane wedges between consecutive ribs (solid, outward normals on all sides).
	thick := 0.026
	for i := 0; i < len(tips)-1; i++ {
		mgrgAddThickTri(sub, wrist, tips[i], tips[i+1], thick)
	}
	// Inner membrane from wrist/elbow down to torso flank.
	mgrgAddThickTri(sub, wrist, tips[len(tips)-1], flank, thick)
	mgrgAddThickTri(sub, wrist, flank, elbow, thick)
	mgrgAddThickTri(sub, elbow, flank, root, thick)
}

func mgrgAddThickTri(sub *mgrgSubmesh, a, b, c [3]float64, thickness float64) {
	e1 := mgrgSub3(b, a)
	e2 := mgrgSub3(c, a)
	n := mgrgCross3(e1, e2)
	nx, ny, nz := mgrgNormalize3(n[0], n[1], n[2])
	half := thickness * 0.5
	off := [3]float64{nx * half, ny * half, nz * half}

	aF := mgrgAdd3(a, off)
	bF := mgrgAdd3(b, off)
	cF := mgrgAdd3(c, off)
	aB := mgrgSub3(a, off)
	bB := mgrgSub3(b, off)
	cB := mgrgSub3(c, off)

	// Front and back faces.
	sub.addFlatTri(aF, bF, cF)
	sub.addFlatTri(aB, cB, bB)
	// Perimeter edge quads so the stone slab is watertight.
	sub.addFlatQuad(aF, aB, bB, bF)
	sub.addFlatQuad(bF, bB, cB, cF)
	sub.addFlatQuad(cF, cB, aB, aF)
}

func mgrgAddShield(stone, metal *mgrgSubmesh, cx, cy, cz, w, h, thick float64) {
	// Heater shield main carved stone face (upper rectangle + lower tapered point).
	topH := h * 0.52
	botH := h - topH
	mgrgAddBox(stone, cx, cy+botH*0.5, cz, w, topH, thick, 0, 0, 0)
	mgrgAddTaperedBox(stone, cx, cy-botH, cz, cx, cy, cz, w*0.18, thick*0.85, w, thick)

	// Heraldic bronze rim bars & central cross relief.
	rimT := 0.036
	zFront := cz + thick*0.52
	mgrgAddBox(metal, cx, cy+botH*0.5+topH*0.5-rimT*0.4, zFront, w+0.02, rimT, 0.024, 0, 0, 0)
	mgrgAddBox(metal, cx-w*0.5+rimT*0.4, cy+botH*0.5, zFront, rimT, topH, 0.024, 0, 0, 0)
	mgrgAddBox(metal, cx+w*0.5-rimT*0.4, cy+botH*0.5, zFront, rimT, topH, 0.024, 0, 0, 0)
	// Central heraldic cross & boss.
	mgrgAddBox(metal, cx, cy+0.04, zFront+0.008, w*0.16, h*0.66, 0.026, 0, 0, 0)
	mgrgAddBox(metal, cx, cy+0.12, zFront+0.008, w*0.64, h*0.12, 0.026, 0, 0, 0)
	mgrgAddBox(metal, cx, cy+0.12, zFront+0.024, w*0.22, w*0.22, 0.030, 0, 0, math.Pi*0.25)
}

func mgrgAddRuneVeins(sub *mgrgSubmesh, segments [][2][3]float64, radius float64) {
	for _, seg := range segments {
		mid := mgrgLerp3(seg[0], seg[1], 0.5)
		mgrgAddLatheTube(sub, [][3]float64{seg[0], mid, seg[1]}, []float64{radius * 0.7, radius, radius * 0.7}, 6, true, true)
	}
}

func mgrgAddMossPatches(sub *mgrgSubmesh, spots [][4]float64, rng *mgrgRNG) {
	for _, sp := range spots {
		cx, cy, cz, rad := sp[0], sp[1], sp[2], sp[3]
		mgrgAddEllipsoid(sub, cx, cy, cz, rad, rad*0.36, rad*0.92, 0, rng.rangeF(0, math.Pi), 0, 5, 8, 0.16, rng)
		// Secondary smaller moss tuft beside the main cushion.
		ang := rng.rangeF(0, 2*math.Pi)
		ox := cx + math.Cos(ang)*rad*0.65
		oz := cz + math.Sin(ang)*rad*0.65
		mgrgAddEllipsoid(sub, ox, cy-rad*0.05, oz, rad*0.58, rad*0.26, rad*0.54, 0, ang, 0, 4, 7, 0.14, rng)
	}
}

// --- Low-level geometry primitives ---

func mgrgAddBox(sub *mgrgSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i, c := range corners {
		r := mgrgRotateXYZ(c, rotX, rotY, rotZ)
		corners[i] = [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	// Outward CCW faces.
	sub.addFlatQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	sub.addFlatQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	sub.addFlatQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	sub.addFlatQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	sub.addFlatQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	sub.addFlatQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

func mgrgAddTaperedBox(sub *mgrgSubmesh, x0, y0, z0, x1, y1, z1, w0, d0, w1, d1 float64) {
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	// Build local basis along axis p0 -> p1.
	axis := [3]float64{x1 - x0, y1 - y0, z1 - z0}
	if mgrgLen3(axis) < 1e-9 {
		return
	}
	ay := mgrgNormVec3(axis)
	ref := [3]float64{0, 0, 1}
	if math.Abs(mgrgDot3(ay, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	ax := mgrgNormVec3(mgrgCross3(ay, ref))
	az := mgrgCross3(ax, ay)

	pt := func(bx, by, bz, u, v float64) [3]float64 {
		return [3]float64{
			bx + ax[0]*u + az[0]*v,
			by + ax[1]*u + az[1]*v,
			bz + ax[2]*u + az[2]*v,
		}
	}

	b0 := pt(x0, y0, z0, -hw0, -hd0)
	b1 := pt(x0, y0, z0, hw0, -hd0)
	b2 := pt(x0, y0, z0, hw0, hd0)
	b3 := pt(x0, y0, z0, -hw0, hd0)

	t0 := pt(x1, y1, z1, -hw1, -hd1)
	t1 := pt(x1, y1, z1, hw1, -hd1)
	t2 := pt(x1, y1, z1, hw1, hd1)
	t3 := pt(x1, y1, z1, -hw1, hd1)

	// Side faces (outward CCW when looking from outside).
	sub.addFlatQuad(b3, b2, t2, t3) // +az
	sub.addFlatQuad(b1, b0, t0, t1) // -az
	sub.addFlatQuad(b2, b1, t1, t2) // +ax
	sub.addFlatQuad(b0, b3, t3, t0) // -ax
	// Top and bottom caps.
	sub.addFlatQuad(t3, t2, t1, t0) // +ay
	sub.addFlatQuad(b0, b1, b2, b3) // -ay
}

func mgrgAddEllipsoid(sub *mgrgSubmesh, cx, cy, cz, rx, ry, rz, rotX, rotY, rotZ float64, stacks, slices int, jitter float64, rng *mgrgRNG) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 4 {
		slices = 4
	}
	baseIdx := uint32(len(sub.positions))
	stride := uint32(slices + 1)

	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			sinT := math.Sin(theta)
			cosT := math.Cos(theta)

			scaleJ := 1.0
			if jitter > 0 && i > 0 && i < stacks && j < slices {
				scaleJ = 1.0 + rng.rangeF(-jitter, jitter)
			}
			lx := rx * sinP * cosT * scaleJ
			ly := ry * cosP * scaleJ
			lz := rz * sinP * sinT * scaleJ

			nx := sinP * cosT / math.Max(rx, 1e-6)
			ny := cosP / math.Max(ry, 1e-6)
			nz := sinP * sinT / math.Max(rz, 1e-6)

			rp := mgrgRotateXYZ([3]float64{lx, ly, lz}, rotX, rotY, rotZ)
			rn := mgrgRotateXYZ([3]float64{nx, ny, nz}, rotX, rotY, rotZ)
			sub.addVertex(cx+rp[0], cy+rp[1], cz+rp[2], rn[0], rn[1], rn[2], u, v)
		}
	}

	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.addTri(a, b, d)
			sub.addTri(a, d, c)
		}
	}
}

func mgrgAddLatheTube(sub *mgrgSubmesh, pts [][3]float64, radii []float64, sides int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || sides < 3 {
		return
	}

	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var t [3]float64
		switch {
		case i == 0:
			t = mgrgSub3(pts[1], pts[0])
		case i == n-1:
			t = mgrgSub3(pts[n-1], pts[n-2])
		default:
			t = mgrgSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = mgrgNormVec3(t)
	}

	// Parallel-transport frame along spine.
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgrgDot3(tangents[0], ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uVec := mgrgNormVec3(mgrgCross3(tangents[0], ref))
	vVec := mgrgCross3(tangents[0], uVec)

	rings := make([][]uint32, n)
	vDist := 0.0
	for i := 0; i < n; i++ {
		if i > 0 {
			vDist += mgrgLen3(mgrgSub3(pts[i], pts[i-1]))
			// Re-orthogonalize frame against new tangent.
			t := tangents[i]
			dotTU := mgrgDot3(uVec, t)
			uProj := [3]float64{uVec[0] - t[0]*dotTU, uVec[1] - t[1]*dotTU, uVec[2] - t[2]*dotTU}
			if mgrgLen3(uProj) > 1e-6 {
				uVec = mgrgNormVec3(uProj)
			}
			vVec = mgrgCross3(t, uVec)
		}
		ring := make([]uint32, sides+1)
		rad := radii[i]
		for j := 0; j <= sides; j++ {
			ang := float64(j) * (2.0 * math.Pi / float64(sides))
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := [3]float64{
				uVec[0]*ca + vVec[0]*sa,
				uVec[1]*ca + vVec[1]*sa,
				uVec[2]*ca + vVec[2]*sa,
			}
			px := pts[i][0] + dir[0]*rad
			py := pts[i][1] + dir[1]*rad
			pz := pts[i][2] + dir[2]*rad
			ring[j] = sub.addVertex(px, py, pz, dir[0], dir[1], dir[2], float64(j)/float64(sides), vDist)
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < sides; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			sub.addQuad(a, b, c, d)
		}
	}

	if capStart {
		t := tangents[0]
		cIdx := sub.addVertex(pts[0][0], pts[0][1], pts[0][2], -t[0], -t[1], -t[2], 0.5, 0.5)
		for j := 0; j < sides; j++ {
			sub.addTri(cIdx, rings[0][j+1], rings[0][j])
		}
	}
	if capEnd {
		t := tangents[n-1]
		cIdx := sub.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], t[0], t[1], t[2], 0.5, 0.5)
		for j := 0; j < sides; j++ {
			sub.addTri(cIdx, rings[n-1][j], rings[n-1][j+1])
		}
	}
}

// --- Vector math helpers ---

func mgrgRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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

func mgrgAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgrgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgrgLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func mgrgDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgrgCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgrgLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgrgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgrgNormVec3(a [3]float64) [3]float64 {
	x, y, z := mgrgNormalize3(a[0], a[1], a[2])
	return [3]float64{x, y, z}
}

func mgrgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}
