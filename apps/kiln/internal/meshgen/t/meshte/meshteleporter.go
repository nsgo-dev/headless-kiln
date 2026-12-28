package meshte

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtlpDefaultPreset = "pad"
	mtlpDefaultScale  = 1.0
	mtlpDefaultPylons = 3
	mtlpMinPylons     = 3
	mtlpMaxPylons     = 6
	mtlpDefaultColor  = "cyan"
	mtlpDefaultFinish = "titanium"
	mtlpDefaultSeed   = int64(1)
	mtlpRadialSegs    = 24
	mtlpRingSegs      = 32
	mtlpTubeSegs      = 10
)

var MeshteleporterCommand = &clikit.Command{
	Name:    "meshteleporter",
	Summary: "Generate procedural sci-fi teleporter pad, transporter chamber, ring-gate arch, Tesla platform, alien plinth, booth, starship transporter pad, quantum gate, and arcane rune circle GLBs",
	Define:  mtlpDefine,
}

type mtlpResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	Active      bool       `json:"active"`
	Pylons      int        `json:"pylons"`
	Color       string     `json:"color"`
	Finish      string     `json:"finish"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   int        `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtlpOptions struct {
	preset string
	scale  float64
	active bool
	pylons int
	color  string
	finish string
	seed   int64
}

type mtlpReport struct {
	hasEmissive bool
	vertices    int
	triangles   int
	submeshes   int
	materials   int
	boundsMin   [3]float64
	boundsMax   [3]float64
}

func mtlpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		active  bool
		pylons  int
		color   string
		finish  string
		seed    int64
		asJSON  bool
		pad     mtlpzFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtlpDefaultPreset, "teleporter `style`: pad, chamber, arch, tesla, alien, or pod, or starship, quantum or arcane for the starship transporter pad, quantum gate and arcane rune circle, which take -diameter and -height, -finish default, titanium, obsidian, brass, marble or rust, and default to a 4.4 m platform 3.6 m high with -finish default; kiln gen mesh portal makes stargates, portal rings and fantasy gates")
	fs.Float64Var(&scale, "scale", mtlpDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&active, "active", true, "include bright glowing energy rings and beam or portal field")
	fs.IntVar(&pylons, "pylons", mtlpDefaultPylons, "number of outer emitter `pylons` (3..6)")
	fs.StringVar(&color, "color", mtlpDefaultColor, "energy glow `color`: cyan, amber, violet, emerald, or crimson")
	fs.StringVar(&finish, "finish", mtlpDefaultFinish, "hull surface `finish`: titanium, white, dark, brass, or obsidian (tesla defaults to brass, alien defaults to obsidian)")
	fs.Int64Var(&seed, "seed", mtlpDefaultSeed, "deterministic PRNG `seed` for cable routing, chevron offset, and crystal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	pad.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh teleporter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh teleporter needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if mtlpzValidStyle(preset) {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return mtlpzRun(a, set, mtlpzArgs{preset: preset, finish: finish, active: active, seed: seed, out: outPath, asJSON: asJSON, flags: pad})
		}
		switch preset {
		case "pad", "chamber", "arch", "tesla", "alien", "pod":
		default:
			return clikit.Usagef("-style must be pad, chamber, arch, tesla, alien, pod, starship, quantum, or arcane, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if pylons < mtlpMinPylons || pylons > mtlpMaxPylons {
			return clikit.Usagef("-pylons must be in [%d, %d], got %d", mtlpMinPylons, mtlpMaxPylons, pylons)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "cyan", "amber", "violet", "emerald", "crimson":
		default:
			return clikit.Usagef("-color must be cyan, amber, violet, emerald, or crimson, got %q", color)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})
		for _, name := range mtlpzOnly {
			if setFlags[name] {
				return clikit.Usagef("-%s applies to -style starship, quantum, or arcane only", name)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !setFlags["finish"] {
			switch preset {
			case "tesla":
				finish = "brass"
			case "alien":
				finish = "obsidian"
			}
		}
		switch finish {
		case "titanium", "white", "dark", "brass", "obsidian":
		default:
			return clikit.Usagef("-finish must be titanium, white, dark, brass, or obsidian, got %q", finish)
		}

		opts := mtlpOptions{
			preset: preset,
			scale:  scale,
			active: active,
			pylons: pylons,
			color:  color,
			finish: finish,
			seed:   seed,
		}

		rep, err := mtlpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtlpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshteleporter"},
			Output:      outPath,
			Preset:      opts.preset,
			Scale:       mtlpRound4(opts.scale),
			Active:      opts.active,
			Pylons:      opts.pylons,
			Color:       opts.color,
			Finish:      opts.finish,
			Seed:        opts.seed,
			HasEmissive: rep.hasEmissive,
			Vertices:    rep.vertices,
			Triangles:   rep.triangles,
			Submeshes:   rep.submeshes,
			Materials:   rep.materials,
			BoundsMin:   rep.boundsMin,
			BoundsMax:   rep.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, active=%t, pylons=%d, color=%s, finish=%s, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Scale, doc.Active, doc.Pylons, doc.Color, doc.Finish,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mtlpRNG is a deterministic splitmix64 PRNG.
type mtlpRNG struct {
	state uint64
}

func mtlpNewRNG(seed int64) *mtlpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtlpRNG{state: s}
}

func (r *mtlpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtlpRNG) float01() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mtlpRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// mtlpSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mtlpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtlpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtlpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtlpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtlpSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mtlpMatSet struct {
	hull    *mtlpSubmesh // primary armored platform, ring, pylons, canopy
	trim    *mtlpSubmesh // dark structural bevels, housing frames, step treads
	coil    *mtlpSubmesh // brushed copper, chrome, or gold emitter coils and conduits
	cable   *mtlpSubmesh // heavy floor power cables and couplers
	glass   *mtlpSubmesh // translucent glass tubes, booth walls, crystal facets
	console *mtlpSubmesh // operator touchscreen glass panel
	emitter *mtlpSubmesh // glowing emitter rings, chevrons, core lenses
	field   *mtlpSubmesh // translucent energy beam, shimmer, or event horizon
}

func mtlpNewMatSet() *mtlpMatSet {
	return &mtlpMatSet{
		hull:    &mtlpSubmesh{},
		trim:    &mtlpSubmesh{},
		coil:    &mtlpSubmesh{},
		cable:   &mtlpSubmesh{},
		glass:   &mtlpSubmesh{},
		console: &mtlpSubmesh{},
		emitter: &mtlpSubmesh{},
		field:   &mtlpSubmesh{},
	}
}

func (ms *mtlpMatSet) all() []*mtlpSubmesh {
	return []*mtlpSubmesh{ms.hull, ms.trim, ms.coil, ms.cable, ms.glass, ms.console, ms.emitter, ms.field}
}

type mtlpEnergyPalette struct {
	base     math3d.Vec4
	emissive math3d.Vec3
	field    math3d.Vec4
	fieldEm  math3d.Vec3
}

func mtlpResolveEnergy(color string) mtlpEnergyPalette {
	switch color {
	case "amber":
		return mtlpEnergyPalette{
			base:     math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.18, W: 1.0},
			emissive: math3d.Vec3{X: 2.2, Y: 1.35, Z: 0.22},
			field:    math3d.Vec4{X: 1.0, Y: 0.74, Z: 0.24, W: 0.34},
			fieldEm:  math3d.Vec3{X: 1.4, Y: 0.85, Z: 0.16},
		}
	case "violet":
		return mtlpEnergyPalette{
			base:     math3d.Vec4{X: 0.72, Y: 0.32, Z: 1.0, W: 1.0},
			emissive: math3d.Vec3{X: 1.55, Y: 0.55, Z: 2.3},
			field:    math3d.Vec4{X: 0.68, Y: 0.34, Z: 1.0, W: 0.34},
			fieldEm:  math3d.Vec3{X: 0.95, Y: 0.35, Z: 1.55},
		}
	case "emerald":
		return mtlpEnergyPalette{
			base:     math3d.Vec4{X: 0.18, Y: 0.96, Z: 0.56, W: 1.0},
			emissive: math3d.Vec3{X: 0.28, Y: 2.15, Z: 1.05},
			field:    math3d.Vec4{X: 0.22, Y: 0.95, Z: 0.58, W: 0.32},
			fieldEm:  math3d.Vec3{X: 0.20, Y: 1.40, Z: 0.70},
		}
	case "crimson":
		return mtlpEnergyPalette{
			base:     math3d.Vec4{X: 1.0, Y: 0.20, Z: 0.26, W: 1.0},
			emissive: math3d.Vec3{X: 2.3, Y: 0.30, Z: 0.38},
			field:    math3d.Vec4{X: 1.0, Y: 0.24, Z: 0.30, W: 0.34},
			fieldEm:  math3d.Vec3{X: 1.45, Y: 0.22, Z: 0.28},
		}
	default: // cyan
		return mtlpEnergyPalette{
			base:     math3d.Vec4{X: 0.18, Y: 0.90, Z: 1.0, W: 1.0},
			emissive: math3d.Vec3{X: 0.28, Y: 1.85, Z: 2.35},
			field:    math3d.Vec4{X: 0.24, Y: 0.88, Z: 1.0, W: 0.32},
			fieldEm:  math3d.Vec3{X: 0.20, Y: 1.15, Z: 1.55},
		}
	}
}

type mtlpFinishPalette struct {
	hullColor     math3d.Vec4
	hullRoughness float32
	hullMetallic  float32
	trimColor     math3d.Vec4
	coilColor     math3d.Vec4
	coilRoughness float32
	coilMetallic  float32
}

func mtlpResolveFinish(finish, preset string) mtlpFinishPalette {
	var fp mtlpFinishPalette
	switch finish {
	case "white":
		fp = mtlpFinishPalette{
			hullColor:     math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
			hullRoughness: 0.28,
			hullMetallic:  0.22,
			trimColor:     math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.32, W: 1.0},
			coilColor:     math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.86, W: 1.0},
			coilRoughness: 0.22,
			coilMetallic:  0.90,
		}
	case "dark":
		fp = mtlpFinishPalette{
			hullColor:     math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
			hullRoughness: 0.44,
			hullMetallic:  0.76,
			trimColor:     math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0},
			coilColor:     math3d.Vec4{X: 0.72, Y: 0.44, Z: 0.26, W: 1.0},
			coilRoughness: 0.28,
			coilMetallic:  0.88,
		}
	case "brass":
		fp = mtlpFinishPalette{
			hullColor:     math3d.Vec4{X: 0.66, Y: 0.50, Z: 0.24, W: 1.0},
			hullRoughness: 0.32,
			hullMetallic:  0.86,
			trimColor:     math3d.Vec4{X: 0.20, Y: 0.17, Z: 0.15, W: 1.0},
			coilColor:     math3d.Vec4{X: 0.82, Y: 0.45, Z: 0.24, W: 1.0},
			coilRoughness: 0.24,
			coilMetallic:  0.92,
		}
	case "obsidian":
		fp = mtlpFinishPalette{
			hullColor:     math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
			hullRoughness: 0.18,
			hullMetallic:  0.28,
			trimColor:     math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0},
			coilColor:     math3d.Vec4{X: 0.88, Y: 0.72, Z: 0.28, W: 1.0},
			coilRoughness: 0.22,
			coilMetallic:  0.94,
		}
	default: // titanium
		fp = mtlpFinishPalette{
			hullColor:     math3d.Vec4{X: 0.52, Y: 0.56, Z: 0.61, W: 1.0},
			hullRoughness: 0.34,
			hullMetallic:  0.80,
			trimColor:     math3d.Vec4{X: 0.19, Y: 0.22, Z: 0.26, W: 1.0},
			coilColor:     math3d.Vec4{X: 0.76, Y: 0.50, Z: 0.32, W: 1.0},
			coilRoughness: 0.26,
			coilMetallic:  0.90,
		}
	}
	if preset == "alien" && finish != "brass" {
		fp.coilColor = math3d.Vec4{X: 0.88, Y: 0.72, Z: 0.28, W: 1.0}
		fp.coilRoughness = 0.22
		fp.coilMetallic = 0.94
	}
	if preset == "tesla" {
		fp.coilColor = math3d.Vec4{X: 0.84, Y: 0.46, Z: 0.24, W: 1.0}
		fp.coilRoughness = 0.24
		fp.coilMetallic = 0.92
	}
	return fp
}

func mtlpBuildScene(opts mtlpOptions) (*scenemodel.Built, mtlpReport, error) {
	rng := mtlpNewRNG(opts.seed)
	ms := mtlpNewMatSet()

	switch opts.preset {
	case "pad":
		mtlpBuildPad(ms, opts, rng)
	case "chamber":
		mtlpBuildChamber(ms, opts, rng)
	case "arch":
		mtlpBuildArch(ms, opts, rng)
	case "tesla":
		mtlpBuildTesla(ms, opts, rng)
	case "alien":
		mtlpBuildAlien(ms, opts, rng)
	case "pod":
		mtlpBuildPod(ms, opts, rng)
	default:
		return nil, mtlpReport{}, fmt.Errorf("gen mesh teleporter: unsupported style %q", opts.preset)
	}

	mtlpScaleAndGroundAll(ms, opts.scale)

	energy := mtlpResolveEnergy(opts.color)
	fp := mtlpResolveFinish(opts.finish, opts.preset)

	emitterColor := math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.24, W: 1.0}
	emitterEmissive := math3d.Vec3{}
	consoleEmissive := math3d.Vec3{}
	if opts.active {
		emitterColor = energy.base
		emitterEmissive = energy.emissive
		consoleEmissive = math3d.Vec3{
			X: energy.emissive.X * 0.35,
			Y: energy.emissive.Y * 0.35,
			Z: energy.emissive.Z * 0.35,
		}
	}

	type mtlpMatDef struct {
		sub *mtlpSubmesh
		mat scenemodel.Material
	}
	matDefs := []mtlpMatDef{
		{
			sub: ms.hull,
			mat: scenemodel.Material{
				Name:        "teleporter_hull",
				DoubleSided: true,
				BaseColor:   fp.hullColor,
				Roughness:   fp.hullRoughness,
				Metallic:    fp.hullMetallic,
			},
		},
		{
			sub: ms.trim,
			mat: scenemodel.Material{
				Name:      "teleporter_trim",
				BaseColor: fp.trimColor,
				Roughness: 0.48,
				Metallic:  0.62,
			},
		},
		{
			sub: ms.coil,
			mat: scenemodel.Material{
				Name:        "teleporter_coil",
				DoubleSided: true,
				BaseColor:   fp.coilColor,
				Roughness:   fp.coilRoughness,
				Metallic:    fp.coilMetallic,
			},
		},
		{
			sub: ms.cable,
			mat: scenemodel.Material{
				Name:      "teleporter_cable",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.12,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:        "teleporter_glass",
				BaseColor:   math3d.Vec4{X: 0.74, Y: 0.88, Z: 0.94, W: 0.30},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.console,
			mat: scenemodel.Material{
				Name:      "teleporter_console",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.20, W: 1.0},
				Emissive:  consoleEmissive,
				Roughness: 0.18,
				Metallic:  0.10,
			},
		},
		{
			sub: ms.emitter,
			mat: scenemodel.Material{
				Name:      "teleporter_emitter",
				BaseColor: emitterColor,
				Emissive:  emitterEmissive,
				Roughness: 0.20,
				Metallic:  0.15,
			},
		},
		{
			sub: ms.field,
			mat: scenemodel.Material{
				Name:        "teleporter_field",
				BaseColor:   energy.field,
				Emissive:    energy.fieldEm,
				Roughness:   0.10,
				Metallic:    0.0,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	}
	if len(parts) == 0 {
		return nil, mtlpReport{}, errors.New("gen mesh teleporter: generated empty scene")
	}

	root := scene3d.NewNode("main")
	nodeName := "teleporter_" + opts.preset
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtlpReport{}, fmt.Errorf("gen mesh teleporter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mtlpReport{
		hasEmissive: hasEmissive,
		vertices:    totalVerts,
		triangles:   totalTris,
		submeshes:   len(parts),
		materials:   len(parts),
		boundsMin:   mtlpCleanVec3(bMin),
		boundsMax:   mtlpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtlpWriteGLB(outPath string, opts mtlpOptions) (mtlpReport, error) {
	built, rep, err := mtlpBuildScene(opts)
	if err != nil {
		return mtlpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtlpReport{}, fmt.Errorf("gen mesh teleporter: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mtlpReport{}, fmt.Errorf("gen mesh teleporter: mkdir %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mtlpReport{}, fmt.Errorf("gen mesh teleporter: write %s: %w", outPath, err)
	}
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mtlpBuildPad creates a low-profile beveled hexagonal sci-fi arena teleporter
// floor pad with stepped ramp rim, concentric emitter rings, angled outer
// pylons, floor power cables, and optional rising energy shimmer field.
func mtlpBuildPad(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Outer beveled hexagonal ramp base.
	mtlpAddFrustumY(ms.trim, 0, 0, 0, 1.92, 1.74, 0.09, 6, 0)
	mtlpAddFrustumY(ms.hull, 0, 0.09, 0, 1.72, 1.56, 0.11, 6, 0)
	// Inner circular deck ring and recessed emitter bed.
	mtlpAddFrustumY(ms.trim, 0, 0.20, 0, 1.38, 1.32, 0.04, mtlpRadialSegs, 0)
	mtlpAddCylinderY(ms.hull, 0, 0.20, 0, 1.18, 0.03, mtlpRadialSegs)

	// Concentric metallic coil channels and glowing emitter rings.
	ringRadii := []float64{1.22, 0.88, 0.52}
	for _, r := range ringRadii {
		mtlpAddTorusY(ms.coil, 0, 0.235, 0, r+0.04, 0.022, mtlpRingSegs, 8)
		mtlpAddTorusY(ms.emitter, 0, 0.245, 0, r, 0.026, mtlpRingSegs, 10)
	}
	// Center core lens.
	mtlpAddCylinderY(ms.coil, 0, 0.22, 0, 0.24, 0.035, 16)
	mtlpAddCylinderY(ms.emitter, 0, 0.25, 0, 0.17, 0.022, 16)

	// Radial armored bumper ribs around the hexagonal skirt.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		cx := math.Cos(ang) * 1.58
		cz := math.Sin(ang) * 1.58
		mtlpAddRotatedBox(ms.trim, cx, 0.13, cz, 0.28, 0.12, 0.16, -ang)
	}

	// Angled outer emitter pylons.
	for i := 0; i < opts.pylons; i++ {
		ang := float64(i)*2*math.Pi/float64(opts.pylons) + math.Pi/6.0
		mtlpAddAngledPylon(ms, ang, 1.56, 0.18, 1.35, 0.24)
	}

	// Floor power cables snaking out from the pad rim.
	mtlpAddFloorCables(ms, 1.72, 2.55, 0.045, opts.pylons, rng)

	if opts.active {
		// Rising translucent energy shimmer cylinder and inner swirl bands.
		mtlpAddOpenCylinderY(ms.field, 0, 0.26, 0, 1.16, 1.02, 2.25, mtlpRingSegs)
		mtlpAddOpenCylinderY(ms.field, 0, 0.26, 0, 0.72, 0.58, 2.50, mtlpRingSegs)
		for k := 0; k < 3; k++ {
			y := 0.65 + float64(k)*0.62
			r := 1.12 - float64(k)*0.08
			mtlpAddTorusY(ms.field, 0, y, 0, r, 0.032, mtlpRingSegs, 8)
		}
		mtlpAddDiscY(ms.field, 0, 0.265, 0, 1.18, mtlpRingSegs, true)
	}
}

// mtlpBuildChamber creates a starship transporter room raised circular dais
// with 3 standing transporter pads, matching overhead emitter ceiling halo
// supported by curved struts, operator control console, and optional beams.
func mtlpBuildChamber(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Raised circular dais with stepped perimeter.
	mtlpAddFrustumY(ms.trim, 0, 0, 0, 2.85, 2.72, 0.14, mtlpRingSegs, 0)
	mtlpAddFrustumY(ms.hull, 0, 0.14, 0, 2.66, 2.54, 0.16, mtlpRingSegs, 0)
	mtlpAddTorusY(ms.coil, 0, 0.30, 0, 2.52, 0.035, mtlpRingSegs, 8)
	mtlpAddTorusY(ms.emitter, 0, 0.305, 0, 2.40, 0.022, mtlpRingSegs, 8)

	// Front entry steps.
	mtlpAddBox(ms.hull, 0, 0.055, 2.86, 1.60, 0.11, 0.42)
	mtlpAddBox(ms.trim, 0, 0.16, 2.68, 1.48, 0.12, 0.34)

	// 3 standing transporter pads on the dais + matching overhead emitter pads.
	const ceilingY = 3.05
	padOffsets := [3][2]float64{
		{0.0, -0.98},
		{-1.05, 0.72},
		{1.05, 0.72},
	}
	for _, p := range padOffsets {
		px, pz := p[0], p[1]
		// Floor standing pad.
		mtlpAddFrustumY(ms.trim, px, 0.30, pz, 0.64, 0.60, 0.04, 20, 0)
		mtlpAddCylinderY(ms.hull, px, 0.34, pz, 0.56, 0.02, 20)
		mtlpAddTorusY(ms.coil, px, 0.36, pz, 0.57, 0.024, 24, 8)
		mtlpAddTorusY(ms.emitter, px, 0.365, pz, 0.49, 0.022, 24, 8)
		mtlpAddTorusY(ms.emitter, px, 0.365, pz, 0.28, 0.018, 20, 8)
		mtlpAddCylinderY(ms.emitter, px, 0.355, pz, 0.11, 0.015, 16)

		// Matching overhead ceiling emitter disc.
		mtlpAddCylinderY(ms.trim, px, ceilingY-0.06, pz, 0.62, 0.08, 20)
		mtlpAddTorusY(ms.coil, px, ceilingY-0.07, pz, 0.54, 0.024, 24, 8)
		mtlpAddTorusY(ms.emitter, px, ceilingY-0.08, pz, 0.46, 0.022, 24, 8)
		mtlpAddCylinderY(ms.emitter, px, ceilingY-0.09, pz, 0.16, 0.02, 16)

		if opts.active {
			mtlpAddOpenCylinderY(ms.field, px, 0.37, pz, 0.50, 0.46, ceilingY-0.46, 20)
			mtlpAddTorusY(ms.field, px, 1.15, pz, 0.49, 0.024, 20, 8)
			mtlpAddTorusY(ms.field, px, 2.05, pz, 0.48, 0.024, 20, 8)
		}
	}

	// Overhead emitter ceiling halo canopy.
	mtlpAddTorusY(ms.hull, 0, ceilingY+0.06, 0, 2.28, 0.16, mtlpRingSegs, 12)
	mtlpAddFrustumY(ms.hull, 0, ceilingY+0.04, 0, 2.18, 1.75, 0.22, mtlpRingSegs, 0)
	mtlpAddTorusY(ms.trim, 0, ceilingY-0.04, 0, 2.18, 0.07, mtlpRingSegs, 10)
	mtlpAddTorusY(ms.coil, 0, ceilingY+0.26, 0, 1.72, 0.05, mtlpRingSegs, 10)
	mtlpAddTorusY(ms.emitter, 0, ceilingY-0.08, 0, 2.02, 0.028, mtlpRingSegs, 8)

	// Curved support struts (pylons) connecting dais rim to overhead halo.
	// Leave the front +Z corridor open for boarding and the operator console.
	for i := 0; i < opts.pylons; i++ {
		t := float64(i) / float64(opts.pylons-1)
		ang := -math.Pi*0.82 + t*math.Pi*1.64 - math.Pi*0.5
		mtlpAddCurvedChamberStrut(ms, ang, 2.48, 0.28, 2.24, ceilingY+0.04)
	}

	// Operator control console to the front-right of the dais.
	mtlpAddOperatorConsole(ms, 2.35, 0.0, 2.15, -math.Pi*0.22)
	mtlpAddFloorCables(ms, 2.70, 3.25, 0.045, opts.pylons, rng)
}

// mtlpBuildArch creates a vertical circular ring-gate sci-fi teleporter archway
// with rotating chevron locks, outer pylons, console, and translucent event horizon.
func mtlpBuildArch(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Stepped base platform and approach ramp.
	mtlpAddBox(ms.trim, 0, 0.07, 0, 4.10, 0.14, 2.30)
	mtlpAddBox(ms.hull, 0, 0.20, 0, 3.76, 0.14, 1.96)
	mtlpAddBox(ms.trim, 0, 0.09, 1.30, 1.90, 0.12, 0.42)
	mtlpAddBox(ms.trim, 0, 0.09, -1.30, 1.90, 0.12, 0.42)

	// Heavy ring cradle pedestals anchoring the vertical ring.
	const ringCenterY = 2.25
	const ringRadius = 1.82
	mtlpAddBox(ms.hull, -1.35, 0.56, 0, 0.68, 0.60, 0.72)
	mtlpAddBox(ms.hull, 1.35, 0.56, 0, 0.68, 0.60, 0.72)
	mtlpAddBox(ms.trim, -1.35, 0.88, 0, 0.56, 0.12, 0.62)
	mtlpAddBox(ms.trim, 1.35, 0.88, 0, 0.56, 0.12, 0.62)

	// Main vertical circular ring-gate structure (in XY plane, opening along Z).
	mtlpAddTorusZ(ms.hull, 0, ringCenterY, 0, ringRadius, 0.22, 40, 14)
	mtlpAddTorusZ(ms.trim, 0, ringCenterY, 0, ringRadius-0.16, 0.09, 40, 10)
	mtlpAddTorusZ(ms.coil, 0, ringCenterY, 0, ringRadius+0.15, 0.06, 40, 10)
	mtlpAddTorusZ(ms.emitter, 0, ringCenterY, 0, ringRadius-0.23, 0.032, 40, 8)

	// 9 chevron lock assemblies around the ring circumference.
	const chevrons = 9
	phaseOffset := rng.rangeF(-0.06, 0.06)
	for i := 0; i < chevrons; i++ {
		ang := math.Pi/2.0 + float64(i)*2*math.Pi/float64(chevrons) + phaseOffset
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Skip chevrons buried below the platform deck.
		cy := ringCenterY + ringRadius*sa
		if cy < 0.55 {
			continue
		}
		cx := ringRadius * ca
		// Outer beveled chevron lock block.
		mtlpAddRotatedBoxZ(ms.trim, cx+ca*0.10, cy+sa*0.10, 0, 0.34, 0.26, 0.52, ang)
		mtlpAddRotatedBoxZ(ms.coil, cx+ca*0.18, cy+sa*0.18, 0, 0.20, 0.16, 0.56, ang)
		// Glowing chevron lock tip pointing inward toward the aperture.
		mtlpAddRotatedBoxZ(ms.emitter, cx-ca*0.10, cy-sa*0.10, 0, 0.20, 0.12, 0.42, ang)
	}

	// Flanking outer emitter pylons.
	for i := 0; i < opts.pylons; i++ {
		ang := float64(i)*2*math.Pi/float64(opts.pylons) + math.Pi/4.0
		// Keep pylons clear of the Z=0 walk-through centerline.
		px := math.Cos(ang) * 2.25
		pz := math.Sin(ang) * 1.45
		if math.Abs(px) < 1.15 {
			if px >= 0 {
				px = 1.65
			} else {
				px = -1.65
			}
		}
		mtlpAddVerticalPylon(ms, px, 0.0, pz, 1.65, 0.20)
	}

	// Control console pedestal beside the gate.
	mtlpAddOperatorConsole(ms, 2.45, 0.0, 1.35, -math.Pi*0.20)
	mtlpAddFloorCables(ms, 1.95, 2.75, 0.045, opts.pylons, rng)

	if opts.active {
		// Translucent glowing event horizon disc spanning the inner ring aperture.
		mtlpAddRippledDiscZ(ms.field, 0, ringCenterY, 0, ringRadius-0.23, 28, 8, rng)
		// Twin halo rings framing the event horizon front and back.
		mtlpAddTorusZ(ms.field, 0, ringCenterY, 0.06, ringRadius-0.30, 0.03, 36, 8)
		mtlpAddTorusZ(ms.field, 0, ringCenterY, -0.06, ringRadius-0.30, 0.03, 36, 8)
	}
}

// mtlpBuildTesla creates a steampunk/retro-sci-fi copper-and-brass dual-coil
// Tesla matter-transfer platform with glass vacuum tubes and heavy floor cables.
func mtlpBuildTesla(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Heavy circular riveted platform.
	mtlpAddFrustumY(ms.trim, 0, 0, 0, 2.20, 2.08, 0.14, mtlpRingSegs, 0)
	mtlpAddFrustumY(ms.hull, 0, 0.14, 0, 2.04, 1.92, 0.14, mtlpRingSegs, 0)
	mtlpAddTorusY(ms.coil, 0, 0.28, 0, 1.90, 0.04, mtlpRingSegs, 10)

	// Central copper matter-transfer plate and emitter rings.
	mtlpAddCylinderY(ms.trim, 0, 0.28, 0, 1.15, 0.04, mtlpRadialSegs)
	mtlpAddTorusY(ms.coil, 0, 0.325, 0, 1.05, 0.032, mtlpRingSegs, 10)
	mtlpAddTorusY(ms.coil, 0, 0.325, 0, 0.64, 0.028, mtlpRingSegs, 10)
	mtlpAddTorusY(ms.emitter, 0, 0.33, 0, 0.85, 0.026, mtlpRingSegs, 8)
	mtlpAddCylinderY(ms.emitter, 0, 0.32, 0, 0.24, 0.025, 16)

	// Dual tall Tesla coils flanking left and right.
	const coilX = 1.62
	const coilTopY = 2.68
	for _, side := range []float64{-1, 1} {
		cx := side * coilX
		// Pedestal base.
		mtlpAddFrustumY(ms.trim, cx, 0.26, 0, 0.44, 0.36, 0.24, 16, 0)
		mtlpAddCylinderY(ms.hull, cx, 0.50, 0, 0.30, 0.16, 16)
		// Tall copper coil core with stacked winding rings.
		mtlpAddCylinderY(ms.trim, cx, 0.66, 0, 0.18, 1.58, 18)
		for k := 0; k < 12; k++ {
			wy := 0.74 + float64(k)*0.125
			mtlpAddTorusY(ms.coil, cx, wy, 0, 0.205, 0.032, 20, 8)
		}
		// Glass insulator collar beneath the discharge toroid.
		mtlpAddCylinderY(ms.glass, cx, 2.24, 0, 0.26, 0.16, 18)
		mtlpAddTorusY(ms.hull, cx, 2.40, 0, 0.24, 0.04, 18, 8)
		// Polished brass/copper toroidal discharge cap + finial sphere.
		mtlpAddTorusY(ms.coil, cx, coilTopY-0.12, 0, 0.42, 0.14, 28, 12)
		mtlpAddSphere(ms.coil, cx, coilTopY+0.12, 0, 0.16, 10, 16)
		mtlpAddSphere(ms.emitter, cx, coilTopY+0.30, 0, 0.075, 8, 12)
	}

	// Outer vacuum-tube emitter pylons.
	for i := 0; i < opts.pylons; i++ {
		ang := float64(i)*2*math.Pi/float64(opts.pylons) + math.Pi/2.0
		px := math.Cos(ang) * 1.72
		pz := math.Sin(ang) * 1.72
		// Keep clear of the dual main Tesla coils on +-X.
		if math.Abs(pz) < 0.55 {
			if pz >= 0 {
				pz = 0.85
			} else {
				pz = -0.85
			}
		}
		mtlpAddVacuumTubePylon(ms, px, 0.26, pz, 1.25)
	}

	// Retro control console + heavy looped floor cables.
	mtlpAddOperatorConsole(ms, 0.0, 0.0, 2.55, 0.0)
	mtlpAddFloorCables(ms, 2.05, 2.95, 0.062, opts.pylons+2, rng)

	if opts.active {
		// Jagged energy discharge arc bridging the two Tesla coil finials.
		arcPts := make([][3]float64, 13)
		for i := 0; i < len(arcPts); i++ {
			t := float64(i) / float64(len(arcPts)-1)
			x := -coilX + 2*coilX*t
			arch := math.Sin(t*math.Pi) * 0.48
			jitterY := 0.0
			jitterZ := 0.0
			if i > 0 && i < len(arcPts)-1 {
				jitterY = rng.rangeF(-0.14, 0.14)
				jitterZ = rng.rangeF(-0.16, 0.16)
			}
			arcPts[i] = [3]float64{x, coilTopY + 0.30 + arch + jitterY, jitterZ}
		}
		mtlpAddTube(ms.emitter, arcPts, 0.028, 8)
		// Translucent rising matter-transfer energy column.
		mtlpAddOpenCylinderY(ms.field, 0, 0.34, 0, 1.02, 0.88, 2.20, mtlpRingSegs)
		mtlpAddTorusY(ms.field, 0, 1.10, 0, 0.96, 0.032, mtlpRingSegs, 8)
		mtlpAddTorusY(ms.field, 0, 1.85, 0, 0.91, 0.032, mtlpRingSegs, 8)
	}
}

// mtlpBuildAlien creates a floating geometric obsidian-and-gold precursor
// teleporter plinth with hovering levitating crystal rings and obelisk pylons.
func mtlpBuildAlien(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Stepped geometric octagonal obsidian plinth with gold inlay bands.
	mtlpAddFrustumY(ms.hull, 0, 0.0, 0, 2.25, 2.00, 0.16, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.coil, 0, 0.16, 0, 1.96, 1.92, 0.035, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.hull, 0, 0.195, 0, 1.84, 1.60, 0.16, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.coil, 0, 0.355, 0, 1.56, 1.52, 0.035, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.trim, 0, 0.39, 0, 1.40, 1.24, 0.12, 8, math.Pi/8.0)

	// Recessed glowing precursor geometric floor ring.
	mtlpAddFrustumY(ms.emitter, 0, 0.51, 0, 1.04, 1.00, 0.025, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.hull, 0, 0.515, 0, 0.84, 0.80, 0.025, 8, math.Pi/8.0)
	mtlpAddFrustumY(ms.emitter, 0, 0.525, 0, 0.44, 0.40, 0.025, 8, math.Pi/8.0)

	// Monolithic faceted precursor pylons around the plinth.
	for i := 0; i < opts.pylons; i++ {
		ang := float64(i)*2*math.Pi/float64(opts.pylons) + math.Pi/8.0
		mtlpAddAlienMonolith(ms, ang, 1.72, 0.16, 2.15)
	}

	// Hovering levitating geometric crystal & obsidian-gold rings.
	ringHeights := []float64{1.45, 2.05, 2.62}
	ringRadii := []float64{1.22, 0.92, 0.62}
	for k := 0; k < 3; k++ {
		tiltX := rng.rangeF(-0.26, 0.26)
		tiltZ := rng.rangeF(-0.26, 0.26)
		mtlpAddTiltedPolygonRing(ms.hull, 0, ringHeights[k], 0, ringRadii[k], 0.085, 8, tiltX, tiltZ)
		mtlpAddTiltedPolygonRing(ms.coil, 0, ringHeights[k], 0, ringRadii[k]+0.06, 0.032, 8, tiltX, tiltZ)
		mtlpAddTiltedPolygonRing(ms.emitter, 0, ringHeights[k], 0, ringRadii[k]-0.06, 0.026, 8, tiltX, tiltZ)
	}

	// Floating precursor crystal octahedron core suspended above the plinth.
	mtlpAddOctahedron(ms.glass, 0, 2.05, 0, 0.34, 0.62)
	mtlpAddOctahedron(ms.emitter, 0, 2.05, 0, 0.18, 0.38)

	if opts.active {
		// Faceted octagonal translucent energy vortex rising from plinth to crystal.
		mtlpAddOpenCylinderY(ms.field, 0, 0.54, 0, 0.98, 0.42, 2.28, 8)
		mtlpAddOpenCylinderY(ms.field, 0, 0.54, 0, 0.52, 0.86, 2.28, 8)
	}
}

// mtlpBuildPod creates an enclosed vertical cylindrical glass-and-titanium
// sci-fi teleportation booth with sliding doors and top emitter dome.
func mtlpBuildPod(ms *mtlpMatSet, opts mtlpOptions, rng *mtlpRNG) {
	// Circular armored booth base.
	mtlpAddFrustumY(ms.trim, 0, 0.0, 0, 1.48, 1.38, 0.12, mtlpRingSegs, 0)
	mtlpAddFrustumY(ms.hull, 0, 0.12, 0, 1.34, 1.26, 0.12, mtlpRingSegs, 0)
	mtlpAddTorusY(ms.coil, 0, 0.245, 0, 1.02, 0.028, mtlpRingSegs, 8)
	mtlpAddTorusY(ms.emitter, 0, 0.25, 0, 0.86, 0.024, mtlpRingSegs, 8)
	mtlpAddCylinderY(ms.emitter, 0, 0.24, 0, 0.30, 0.02, 16)

	// Cylindrical glass booth wall with front doorway gap (~52 deg opening).
	const boothR = 1.12
	const wallY0 = 0.24
	const wallH = 2.22
	// Rear/side curved glass shell (from +0.46 rad to 2*pi - 0.46 rad around +Z front).
	mtlpAddArcWallY(ms.glass, 0, wallY0, 0, boothR, wallH, math.Pi*0.5+0.46, math.Pi*2.5-0.46, 24)
	// Twin curved sliding doors slightly parted at the front.
	mtlpAddArcWallY(ms.glass, 0, wallY0+0.02, 0, boothR+0.04, wallH-0.04, math.Pi*0.5+0.18, math.Pi*0.5+0.54, 8)
	mtlpAddArcWallY(ms.glass, 0, wallY0+0.02, 0, boothR+0.04, wallH-0.04, math.Pi*0.5-0.54, math.Pi*0.5-0.18, 8)

	// Doorway vertical trim jambs and door frame handles.
	for _, ang := range []float64{math.Pi*0.5 + 0.18, math.Pi*0.5 - 0.18} {
		dx := math.Cos(ang) * (boothR + 0.04)
		dz := math.Sin(ang) * (boothR + 0.04)
		mtlpAddCylinderY(ms.trim, dx, wallY0, dz, 0.035, wallH, 10)
		mtlpAddCylinderY(ms.coil, dx, wallY0+0.92, dz, 0.048, 0.36, 10)
	}

	// Top emitter dome canopy.
	const domeBaseY = wallY0 + wallH
	mtlpAddTorusY(ms.hull, 0, domeBaseY+0.04, 0, boothR+0.08, 0.11, mtlpRingSegs, 10)
	mtlpAddFrustumY(ms.hull, 0, domeBaseY+0.08, 0, boothR+0.04, 0.72, 0.30, mtlpRingSegs, 0)
	mtlpAddFrustumY(ms.trim, 0, domeBaseY+0.38, 0, 0.70, 0.42, 0.14, mtlpRingSegs, 0)
	mtlpAddTorusY(ms.coil, 0, domeBaseY+0.36, 0, 0.74, 0.042, mtlpRingSegs, 8)
	mtlpAddTorusY(ms.emitter, 0, domeBaseY-0.02, 0, 0.88, 0.026, mtlpRingSegs, 8)
	mtlpAddCylinderY(ms.emitter, 0, domeBaseY-0.04, 0, 0.32, 0.03, 16)

	// External vertical stabilizer pylons braced around the booth (avoiding front doorway).
	for i := 0; i < opts.pylons; i++ {
		t := float64(i) / float64(opts.pylons-1)
		ang := -math.Pi*0.75 + t*math.Pi*1.50 - math.Pi*0.5
		px := math.Cos(ang) * (boothR + 0.20)
		pz := math.Sin(ang) * (boothR + 0.20)
		mtlpAddVerticalPylon(ms, px, 0.0, pz, domeBaseY+0.26, 0.15)
		// Brace bracket linking pylon to booth top ring.
		bx := math.Cos(ang) * (boothR + 0.10)
		bz := math.Sin(ang) * (boothR + 0.10)
		mtlpAddRotatedBox(ms.trim, bx, domeBaseY+0.04, bz, 0.24, 0.14, 0.14, -ang)
	}

	// Side operator touchscreen console and floor cables.
	mtlpAddOperatorConsole(ms, 1.72, 0.0, 0.95, -math.Pi*0.28)
	mtlpAddFloorCables(ms, 1.44, 2.20, 0.042, opts.pylons, rng)

	if opts.active {
		mtlpAddOpenCylinderY(ms.field, 0, 0.26, 0, 0.82, 0.78, wallH-0.04, mtlpRingSegs)
		mtlpAddTorusY(ms.field, 0, 0.82, 0, 0.80, 0.024, mtlpRingSegs, 8)
		mtlpAddTorusY(ms.field, 0, 1.46, 0, 0.79, 0.024, mtlpRingSegs, 8)
		mtlpAddTorusY(ms.field, 0, 2.04, 0, 0.78, 0.024, mtlpRingSegs, 8)
	}
}

// ---------------------------------------------------------------------------
// Component helpers
// ---------------------------------------------------------------------------

func mtlpAddAngledPylon(ms *mtlpMatSet, ang, radius, baseY, height, width float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	bx, bz := ca*radius, sa*radius
	// Armored base foot.
	mtlpAddRotatedBox(ms.trim, bx, baseY*0.5+0.06, bz, width*1.45, baseY+0.12, width*1.25, -ang)

	// Inward-tilted pylon shaft swept from base to emitter head.
	topR := radius - 0.28
	pts := [][3]float64{
		{bx, baseY + 0.06, bz},
		{ca * (radius + 0.06), baseY + height*0.42, sa * (radius + 0.06)},
		{ca * topR, baseY + height, sa * topR},
	}
	mtlpAddTube(ms.hull, pts, width*0.42, 8)
	// Metallic emitter collar and glowing lens at pylon tip.
	tx, ty, tz := pts[2][0], pts[2][1], pts[2][2]
	mtlpAddSphere(ms.coil, tx, ty, tz, width*0.56, 8, 12)
	mtlpAddSphere(ms.emitter, tx-ca*width*0.44, ty-0.03, tz-sa*width*0.44, width*0.30, 8, 10)
}

func mtlpAddVerticalPylon(ms *mtlpMatSet, x, y0, z, height, radius float64) {
	mtlpAddFrustumY(ms.trim, x, y0, z, radius*1.55, radius*1.25, 0.18, 8, 0)
	mtlpAddCylinderY(ms.hull, x, y0+0.18, z, radius, height-0.38, 10)
	mtlpAddTorusY(ms.coil, x, y0+height*0.55, z, radius*1.12, radius*0.18, 14, 8)
	mtlpAddTorusY(ms.coil, x, y0+height-0.24, z, radius*1.12, radius*0.18, 14, 8)
	mtlpAddFrustumY(ms.trim, x, y0+height-0.20, z, radius*1.15, radius*0.85, 0.14, 8, 0)
	mtlpAddSphere(ms.emitter, x, y0+height-0.02, z, radius*0.58, 8, 12)
}

func mtlpAddVacuumTubePylon(ms *mtlpMatSet, x, y0, z, height float64) {
	mtlpAddFrustumY(ms.trim, x, y0, z, 0.24, 0.19, 0.20, 12, 0)
	mtlpAddCylinderY(ms.coil, x, y0+0.20, z, 0.16, 0.12, 14)
	// Translucent glass vacuum cylinder with glowing inner filament.
	mtlpAddCylinderY(ms.glass, x, y0+0.32, z, 0.14, height-0.52, 16)
	mtlpAddCylinderY(ms.emitter, x, y0+0.36, z, 0.042, height-0.60, 10)
	mtlpAddTorusY(ms.coil, x, y0+height*0.55, z, 0.155, 0.018, 16, 8)
	// Top brass cap and finial.
	mtlpAddCylinderY(ms.coil, x, y0+height-0.20, z, 0.16, 0.10, 14)
	mtlpAddSphere(ms.coil, x, y0+height-0.06, z, 0.09, 8, 12)
}

func mtlpAddAlienMonolith(ms *mtlpMatSet, ang, radius, baseY, height float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	pts := [][3]float64{
		{ca * radius, baseY, sa * radius},
		{ca * (radius + 0.18), baseY + height*0.52, sa * (radius + 0.18)},
		{ca * (radius - 0.12), baseY + height, sa * (radius - 0.12)},
	}
	mtlpAddTube(ms.hull, pts, 0.16, 4)
	// Gold collar rings and glowing inner rune strip.
	mid := pts[1]
	tip := pts[2]
	mtlpAddFrustumY(ms.coil, mid[0], mid[1]-0.05, mid[2], 0.21, 0.21, 0.08, 4, ang)
	mtlpAddOctahedron(ms.coil, tip[0], tip[1]+0.10, tip[2], 0.15, 0.24)
	mtlpAddOctahedron(ms.emitter, tip[0]-ca*0.14, tip[1]-0.18, tip[2]-sa*0.14, 0.08, 0.18)
}

func mtlpAddCurvedChamberStrut(ms *mtlpMatSet, ang, rBot, yBot, rTop, yTop float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	p0 := [3]float64{ca * rBot, yBot, sa * rBot}
	p1 := [3]float64{ca * (rBot + 0.42), yBot + (yTop-yBot)*0.32, sa * (rBot + 0.42)}
	p2 := [3]float64{ca * (rTop + 0.36), yBot + (yTop-yBot)*0.74, sa * (rTop + 0.36)}
	p3 := [3]float64{ca * rTop, yTop, sa * rTop}

	const steps = 12
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		pts[i] = mtlpCubicBezier(p0, p1, p2, p3, float64(i)/float64(steps))
	}
	mtlpAddTube(ms.hull, pts, 0.12, 10)
	// Metallic collar bands along strut.
	for _, idx := range []int{2, 6, 10} {
		pt := pts[idx]
		mtlpAddSphere(ms.coil, pt[0], pt[1], pt[2], 0.145, 8, 12)
	}
	// Glowing vertical strip accent near mid-strut.
	mid := pts[6]
	mtlpAddSphere(ms.emitter, mid[0]-ca*0.11, mid[1], mid[2]-sa*0.11, 0.065, 8, 10)
}

func mtlpAddOperatorConsole(ms *mtlpMatSet, cx, cy, cz, yaw float64) {
	// Pedestal base and upright column.
	mtlpAddRotatedBox(ms.trim, cx, cy+0.06, cz, 0.96, 0.12, 0.64, yaw)
	mtlpAddRotatedBox(ms.hull, cx, cy+0.52, cz, 0.54, 0.84, 0.38, yaw)
	// Sloped desktop housing.
	mtlpAddRotatedBox(ms.hull, cx, cy+0.98, cz, 0.92, 0.16, 0.58, yaw)
	mtlpAddRotatedBox(ms.trim, cx, cy+1.07, cz, 0.88, 0.04, 0.54, yaw)
	// Touchscreen display surface.
	mtlpAddRotatedBox(ms.console, cx, cy+1.10, cz, 0.78, 0.03, 0.44, yaw)
	// Glowing control slider strips on console.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	for i := -1; i <= 1; i++ {
		lx := float64(i) * 0.22
		lz := 0.10
		wx := cx + lx*cosY - lz*sinY
		wz := cz + lx*sinY + lz*cosY
		mtlpAddRotatedBox(ms.emitter, wx, cy+1.125, wz, 0.14, 0.02, 0.06, yaw)
	}
}

func mtlpAddFloorCables(ms *mtlpMatSet, rStart, rEnd, radius float64, count int, rng *mtlpRNG) {
	for i := 0; i < count; i++ {
		baseAng := float64(i)*2*math.Pi/float64(count) + rng.rangeF(-0.18, 0.18)
		ca, sa := math.Cos(baseAng), math.Sin(baseAng)
		tx, tz := -sa, ca
		wiggle := rng.rangeF(-0.24, 0.24)
		p0 := [3]float64{ca * rStart, radius * 1.1, sa * rStart}
		p1 := [3]float64{ca*(rStart+(rEnd-rStart)*0.35) + tx*wiggle, radius * 1.05, sa*(rStart+(rEnd-rStart)*0.35) + tz*wiggle}
		p2 := [3]float64{ca*(rStart+(rEnd-rStart)*0.72) - tx*wiggle*0.6, radius * 1.0, sa*(rStart+(rEnd-rStart)*0.72) - tz*wiggle*0.6}
		p3 := [3]float64{ca * rEnd, radius * 1.0, sa * rEnd}

		pts := make([][3]float64, 9)
		for k := 0; k < len(pts); k++ {
			pts[k] = mtlpCubicBezier(p0, p1, p2, p3, float64(k)/float64(len(pts)-1))
		}
		mtlpAddTube(ms.cable, pts, radius, 8)
		// End junction coupler block.
		mtlpAddRotatedBox(ms.trim, p3[0], radius*1.3, p3[2], radius*3.2, radius*2.4, radius*2.6, -baseAng)
	}
}

// ---------------------------------------------------------------------------
// Scale & grounding
// ---------------------------------------------------------------------------

func mtlpScaleAndGroundAll(ms *mtlpMatSet, scale float64) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives
// ---------------------------------------------------------------------------

func mtlpAddBox(sub *mtlpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mtlpAddRotatedBox(sub, cx, cy, cz, sx, sy, sz, 0)
}

// mtlpAddRotatedBox adds an oriented box rotated around the Y axis by yaw.
func mtlpAddRotatedBox(sub *mtlpSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	xformPt := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY - lz*sinY, cy + ly, cz + lx*sinY + lz*cosY
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY - nz*sinY, ny, nx*sinY + nz*cosY
	}

	faces := []struct {
		n   [3]float64
		pts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := xformN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xformPt(f.pts[i][0], f.pts[i][1], f.pts[i][2])
			idx[i] = sub.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mtlpAddRotatedBoxZ adds an oriented box rotated around the Z axis by roll.
func mtlpAddRotatedBoxZ(sub *mtlpSubmesh, cx, cy, cz, sx, sy, sz, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosR, sinR := math.Cos(roll), math.Sin(roll)

	xformPt := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosR - ly*sinR, cy + lx*sinR + ly*cosR, cz + lz
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosR - ny*sinR, nx*sinR + ny*cosR, nz
	}

	faces := []struct {
		n   [3]float64
		pts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := xformN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xformPt(f.pts[i][0], f.pts[i][1], f.pts[i][2])
			idx[i] = sub.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mtlpAddCylinderY(sub *mtlpSubmesh, cx, y0, cz, radius, height float64, segs int) {
	mtlpAddFrustumY(sub, cx, y0, cz, radius, radius, height, segs, 0)
}

func mtlpAddFrustumY(sub *mtlpSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int, phase float64) {
	if height <= 0 || segs < 3 || (rBot <= 0 && rTop <= 0) {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := phase + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mtlpNormalize3(ca, slopeY, sa)
		sub.addVertex(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		sub.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, b, c, d)
	}
	if rBot > 0 {
		mtlpAddDiscY(sub, cx, y0, cz, rBot, segs, false)
	}
	if rTop > 0 {
		mtlpAddDiscY(sub, cx, y1, cz, rTop, segs, true)
	}
}

func mtlpAddOpenCylinderY(sub *mtlpSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int) {
	if height <= 0 || segs < 3 {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mtlpNormalize3(ca, slopeY, sa)
		sub.addVertex(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		sub.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, b, c, d)
	}
}

func mtlpAddArcWallY(sub *mtlpSubmesh, cx, y0, cz, radius, height, angStart, angEnd float64, segs int) {
	if height <= 0 || segs < 2 || radius <= 0 {
		return
	}
	y1 := y0 + height
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := angStart + u*(angEnd-angStart)
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+radius*ca, y0, cz+radius*sa, ca, 0, sa, u, 0)
		sub.addVertex(cx+radius*ca, y1, cz+radius*sa, ca, 0, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, b, c, d)
	}
}

func mtlpAddDiscY(sub *mtlpSubmesh, cx, y, cz, radius float64, segs int, up bool) {
	if radius <= 0 || segs < 3 {
		return
	}
	ny := -1.0
	if up {
		ny = 1.0
	}
	center := sub.addVertex(cx, y, cz, 0, ny, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = sub.addVertex(cx+radius*ca, y, cz+radius*sa, 0, ny, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if up {
			sub.addTri(center, ring[next], ring[i])
		} else {
			sub.addTri(center, ring[i], ring[next])
		}
	}
}

// mtlpAddRippledDiscZ adds a circular event-horizon disc in the XY plane with subtle radial wave displacement.
func mtlpAddRippledDiscZ(sub *mtlpSubmesh, cx, cy, cz, radius float64, segs, rings int, rng *mtlpRNG) {
	if radius <= 0 || segs < 6 || rings < 2 {
		return
	}
	phase := rng.rangeF(0, 2*math.Pi)
	centerZ := cz + 0.025*math.Sin(phase)
	center := sub.addVertex(cx, cy, centerZ, 0, 0, 1, 0.5, 0.5)

	ringVerts := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		rad := radius * frac
		fade := 1.0 - frac
		dz := 0.032 * fade * math.Sin(frac*4*math.Pi+phase)
		ringVerts[r-1] = make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ringVerts[r-1][s] = sub.addVertex(
				cx+rad*ca, cy+rad*sa, cz+dz,
				0, 0, 1,
				0.5+0.5*frac*ca, 0.5+0.5*frac*sa,
			)
		}
	}
	for s := 0; s < segs; s++ {
		next := (s + 1) % segs
		sub.addTri(center, ringVerts[0][s], ringVerts[0][next])
	}
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			next := (s + 1) % segs
			sub.addQuad(ringVerts[r][s], ringVerts[r+1][s], ringVerts[r+1][next], ringVerts[r][next])
		}
	}
}

// mtlpAddTorusY adds a horizontal torus lying in the XZ plane around Y axis.
func mtlpAddTorusY(sub *mtlpSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, b, c, d)
		}
	}
}

// mtlpAddTorusZ adds a vertical torus lying in the XY plane around Z axis.
func mtlpAddTorusZ(sub *mtlpSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, d, c, b)
		}
	}
}

func mtlpAddTiltedPolygonRing(sub *mtlpSubmesh, cx, cy, cz, majorR, minorR float64, sides int, tiltX, tiltZ float64) {
	if sides < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	cX, sX := math.Cos(tiltX), math.Sin(tiltX)
	cZ, sZ := math.Cos(tiltZ), math.Sin(tiltZ)
	pts := make([][3]float64, sides+1)
	for i := 0; i <= sides; i++ {
		ang := float64(i%sides) / float64(sides) * 2 * math.Pi
		lx := majorR * math.Cos(ang)
		ly := 0.0
		lz := majorR * math.Sin(ang)
		// Rotate around X then Z.
		y1 := ly*cX - lz*sX
		z1 := ly*sX + lz*cX
		x2 := lx*cZ - y1*sZ
		y2 := lx*sZ + y1*cZ
		pts[i] = [3]float64{cx + x2, cy + y2, cz + z1}
	}
	mtlpAddTube(sub, pts, minorR, 6)
}

func mtlpAddOctahedron(sub *mtlpSubmesh, cx, cy, cz, rx, ry float64) {
	top := [3]float64{cx, cy + ry, cz}
	bot := [3]float64{cx, cy - ry, cz}
	ring := [4][3]float64{
		{cx + rx, cy, cz},
		{cx, cy, cz + rx},
		{cx - rx, cy, cz},
		{cx, cy, cz - rx},
	}
	addFace := func(a, b, c [3]float64) {
		ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
		nx, ny, nz := mtlpCross3(ux, uy, uz, vx, vy, vz)
		nx, ny, nz = mtlpNormalize3(nx, ny, nz)
		i0 := sub.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
		i1 := sub.addVertex(b[0], b[1], b[2], nx, ny, nz, 1, 0)
		i2 := sub.addVertex(c[0], c[1], c[2], nx, ny, nz, 0.5, 1)
		sub.addTri(i0, i1, i2)
	}
	for i := 0; i < 4; i++ {
		next := (i + 1) % 4
		addFace(top, ring[next], ring[i])
		addFace(bot, ring[i], ring[next])
	}
}

func mtlpAddSphere(sub *mtlpSubmesh, cx, cy, cz, radius float64, rings, sectors int) {
	if radius <= 0 || rings < 3 || sectors < 4 {
		return
	}
	base := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			sub.addVertex(cx+radius*nx, cy+radius*ny, cz+radius*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addTri(a, c, b)
			sub.addTri(a, d, c)
		}
	}
}

func mtlpAddTube(sub *mtlpSubmesh, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	n := len(pts)
	base := uint32(len(sub.positions))
	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		switch {
		case i == 0:
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		case i == n-1:
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		default:
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mtlpNormalize3(tx, ty, tz)

		rx, ry, rz := 1.0, 0.0, 0.0
		if math.Abs(tx) > 0.9 {
			rx, ry, rz = 0.0, 1.0, 0.0
		}
		bx, by, bz := mtlpCross3(tx, ty, tz, rx, ry, rz)
		bx, by, bz = mtlpNormalize3(bx, by, bz)
		nx, ny, nz := mtlpCross3(bx, by, bz, tx, ty, tz)
		nx, ny, nz = mtlpNormalize3(nx, ny, nz)

		v := float64(i) / float64(n-1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			vx := ca*nx + sa*bx
			vy := ca*ny + sa*by
			vz := ca*nz + sa*bz
			sub.addVertex(
				pts[i][0]+radius*vx, pts[i][1]+radius*vy, pts[i][2]+radius*vz,
				vx, vy, vz, u, v,
			)
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, d, c, b)
		}
	}
}

func mtlpCubicBezier(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3 * u * u * t
	b2 := 3 * u * t * t
	b3 := t * t * t
	return [3]float64{
		b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
		b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
		b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
	}
}

func mtlpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtlpCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtlpRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mtlpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtlpRound4(v[0]), mtlpRound4(v[1]), mtlpRound4(v[2])}
}
