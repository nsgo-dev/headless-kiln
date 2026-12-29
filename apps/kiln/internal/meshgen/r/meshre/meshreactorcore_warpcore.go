package meshre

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
	mwrcDefaultPreset = "column"
	mwrcDefaultScale  = 1.0
	mwrcDefaultRings  = 6
	mwrcMinRings      = 4
	mwrcMaxRings      = 10
	mwrcDefaultSeed   = int64(1)
	mwrcRadialSegs    = 20
	mwrcTubeSegs      = 12
)

// mwrcCommand builds the warp-column, singularity, ring-tokamak, quantum, industrial and critical styles of kiln gen mesh reactorcore, the models kiln gen mesh warpcore made before it was merged into reactorcore.
var mwrcCommand = &clikit.Command{
	Name:   "meshreactorcore",
	Define: mwrcDefine,
}

type mwrcResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Scale       float64    `json:"scale"`
	Rings       int        `json:"rings"`
	Lit         bool       `json:"lit"`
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

type mwrcOptions struct {
	preset string
	scale  float64
	rings  int
	lit    bool
	color  string
	finish string
	seed   int64
}

type mwrcReport struct {
	hasEmissive bool
	vertices    int
	triangles   int
	submeshes   int
	materials   int
	boundsMin   [3]float64
	boundsMax   [3]float64
}

func mwrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		rings   int
		lit     bool
		color   string
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwrcDefaultPreset, "warp core `style`: column, singularity, tokamak, quantum, industrial, or critical")
	fs.Float64Var(&scale, "scale", mwrcDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&rings, "rings", mwrcDefaultRings, "number of magnetic constrictor coil `rings` (4..10)")
	fs.BoolVar(&lit, "lit", true, "enable bright emissive plasma column, reaction chamber, and console screens")
	fs.StringVar(&color, "color", "", "plasma glow `color`: cyan, blue, amber, crimson, violet, or emerald (empty uses style default)")
	fs.StringVar(&finish, "finish", "", "armor hull `finish`: titanium, dark, white, copper, or industrial (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwrcDefaultSeed, "deterministic PRNG `seed` for structural and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh reactorcore takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh reactorcore needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "column", "singularity", "tokamak", "quantum", "industrial", "critical":
		default:
			return clikit.Usagef("-style must be column, singularity, tokamak, quantum, industrial, or critical, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if rings < mwrcMinRings || rings > mwrcMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", mwrcMinRings, mwrcMaxRings, rings)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "cyan", "blue", "amber", "crimson", "violet", "emerald":
			default:
				return clikit.Usagef("-color must be cyan, blue, amber, crimson, violet, or emerald, got %q", color)
			}
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "titanium", "dark", "white", "copper", "industrial":
			default:
				return clikit.Usagef("-finish must be titanium, dark, white, copper, or industrial, got %q", finish)
			}
		}

		opts := mwrcResolveOptions(mwrcOptions{
			preset: preset,
			scale:  scale,
			rings:  rings,
			lit:    lit,
			color:  color,
			finish: finish,
			seed:   seed,
		})

		rep, err := mwrcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwrcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshreactorcore"},
			Output:      outPath,
			Style:       opts.preset,
			Scale:       mwrcRound4(opts.scale),
			Rings:       opts.rings,
			Lit:         opts.lit,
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
			fmt.Fprintf(a.Stdout, "%s (style=%s, scale=%.2f, rings=%d, lit=%t, color=%s, finish=%s, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Scale, doc.Rings, doc.Lit, doc.Color, doc.Finish,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwrcResolveOptions(opts mwrcOptions) mwrcOptions {
	if opts.scale <= 0 {
		opts.scale = mwrcDefaultScale
	}
	if opts.rings < mwrcMinRings {
		opts.rings = mwrcMinRings
	}
	if opts.rings > mwrcMaxRings {
		opts.rings = mwrcMaxRings
	}
	if opts.color == "" {
		switch opts.preset {
		case "column":
			opts.color = "cyan"
		case "singularity":
			opts.color = "violet"
		case "tokamak":
			opts.color = "blue"
		case "quantum":
			opts.color = "cyan"
		case "industrial":
			opts.color = "amber"
		case "critical":
			opts.color = "crimson"
		default:
			opts.color = "cyan"
		}
	}
	if opts.finish == "" {
		switch opts.preset {
		case "column":
			opts.finish = "titanium"
		case "singularity":
			opts.finish = "dark"
		case "tokamak":
			opts.finish = "copper"
		case "quantum":
			opts.finish = "white"
		case "industrial":
			opts.finish = "industrial"
		case "critical":
			opts.finish = "dark"
		default:
			opts.finish = "titanium"
		}
	}
	return opts
}

// mwrcRNG is a deterministic splitmix64 PRNG.
type mwrcRNG struct {
	state uint64
}

func mwrcNewRNG(seed int64) *mwrcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mwrcRNG{state: s}
}

func (r *mwrcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwrcRNG) float01() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mwrcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// mwrcVec3 is an internal float64 3D vector for geometry construction.
type mwrcVec3 struct {
	x, y, z float64
}

func mwrcV(x, y, z float64) mwrcVec3 { return mwrcVec3{x, y, z} }
func (v mwrcVec3) add(o mwrcVec3) mwrcVec3 {
	return mwrcVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}
func (v mwrcVec3) sub(o mwrcVec3) mwrcVec3 {
	return mwrcVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}
func (v mwrcVec3) scale(s float64) mwrcVec3 { return mwrcVec3{v.x * s, v.y * s, v.z * s} }
func (v mwrcVec3) dot(o mwrcVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mwrcVec3) cross(o mwrcVec3) mwrcVec3 {
	return mwrcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mwrcVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mwrcVec3) norm() mwrcVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwrcVec3{0, 1, 0}
	}
	return mwrcVec3{v.x / l, v.y / l, v.z / l}
}

// mwrcBasis builds an orthonormal right-handed basis (u, v, n) around unit axis n.
func mwrcBasis(axis mwrcVec3) (mwrcVec3, mwrcVec3, mwrcVec3) {
	n := axis.norm()
	ref := mwrcV(0, 1, 0)
	if math.Abs(n.y) > 0.92 {
		ref = mwrcV(1, 0, 0)
	}
	u := ref.cross(n).norm()
	v := n.cross(u).norm()
	return u, v, n
}

// mwrcSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mwrcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwrcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwrcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwrcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwrcSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mwrcMatSet struct {
	armor   *mwrcSubmesh // armored titanium/gunmetal/white constrictor rings, pylons, housings
	frame   *mwrcSubmesh // dark steel floor grating, catwalk cage, structural supports
	coil    *mwrcSubmesh // copper/gold superconducting coils, busbars, cooling fin trim
	glass   *mwrcSubmesh // crystal-clear translucent containment tube / reaction shell
	plasma  *mwrcSubmesh // blazing emissive plasma column, reaction sphere, conduits
	accent  *mwrcSubmesh // hazard stripes, warning beacons, status trim
	console *mwrcSubmesh // operator touchscreen display panels
}

func mwrcNewMatSet() *mwrcMatSet {
	return &mwrcMatSet{
		armor:   &mwrcSubmesh{},
		frame:   &mwrcSubmesh{},
		coil:    &mwrcSubmesh{},
		glass:   &mwrcSubmesh{},
		plasma:  &mwrcSubmesh{},
		accent:  &mwrcSubmesh{},
		console: &mwrcSubmesh{},
	}
}

func (ms *mwrcMatSet) all() []*mwrcSubmesh {
	return []*mwrcSubmesh{ms.armor, ms.frame, ms.coil, ms.glass, ms.plasma, ms.accent, ms.console}
}

func mwrcBuildScene(opts mwrcOptions) (*scenemodel.Built, mwrcReport, error) {
	rng := mwrcNewRNG(opts.seed)
	ms := mwrcNewMatSet()

	switch opts.preset {
	case "column":
		mwrcBuildColumn(ms, opts, rng)
	case "singularity":
		mwrcBuildSingularity(ms, opts, rng)
	case "tokamak":
		mwrcBuildTokamak(ms, opts, rng)
	case "quantum":
		mwrcBuildQuantum(ms, opts, rng)
	case "industrial":
		mwrcBuildIndustrial(ms, opts, rng)
	case "critical":
		mwrcBuildCritical(ms, opts, rng)
	default:
		return nil, mwrcReport{}, fmt.Errorf("gen mesh reactorcore: unsupported style %q", opts.preset)
	}

	mwrcScaleAndGround(ms, opts.scale)

	armorBase, armorRough, armorMetal := mwrcFinishMaterial(opts.finish)
	coilBase, coilRough, coilMetal := mwrcCoilMaterial(opts.preset, opts.finish)
	plasmaRGB := mwrcPlasmaColor(opts.color)

	plasmaMat := scenemodel.Material{
		Name:      "warpcore_plasma",
		BaseColor: math3d.Vec4{X: float32(plasmaRGB[0] * 0.25), Y: float32(plasmaRGB[1] * 0.25), Z: float32(plasmaRGB[2] * 0.25), W: 1.0},
		Roughness: 0.22,
		Metallic:  0.10,
	}
	if opts.lit {
		plasmaMat.BaseColor = math3d.Vec4{X: float32(plasmaRGB[0]), Y: float32(plasmaRGB[1]), Z: float32(plasmaRGB[2]), W: 1.0}
		plasmaMat.Emissive = math3d.Vec3{
			X: float32(plasmaRGB[0] * 2.8),
			Y: float32(plasmaRGB[1] * 2.8),
			Z: float32(plasmaRGB[2] * 2.8),
		}
	}

	accentBase := math3d.Vec4{X: 0.92, Y: 0.64, Z: 0.08, W: 1.0} // industrial safety amber
	var accentEmissive math3d.Vec3
	switch opts.preset {
	case "critical":
		accentBase = math3d.Vec4{X: 0.96, Y: 0.14, Z: 0.10, W: 1.0}
		if opts.lit {
			accentEmissive = math3d.Vec3{X: 2.2, Y: 0.22, Z: 0.12}
		}
	case "quantum":
		accentBase = math3d.Vec4{X: 0.86, Y: 0.72, Z: 0.34, W: 1.0}
		if opts.lit {
			accentEmissive = math3d.Vec3{X: 0.35, Y: 0.28, Z: 0.10}
		}
	default:
		if opts.lit && (opts.preset == "column" || opts.preset == "singularity" || opts.preset == "tokamak") {
			accentEmissive = math3d.Vec3{
				X: float32(plasmaRGB[0] * 0.55),
				Y: float32(plasmaRGB[1] * 0.55),
				Z: float32(plasmaRGB[2] * 0.55),
			}
		}
	}

	consoleMat := scenemodel.Material{
		Name:      "warpcore_console",
		BaseColor: math3d.Vec4{X: 0.06, Y: 0.09, Z: 0.12, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.10,
	}
	if opts.lit {
		consoleMat.BaseColor = math3d.Vec4{
			X: float32(0.15 + plasmaRGB[0]*0.45),
			Y: float32(0.15 + plasmaRGB[1]*0.45),
			Z: float32(0.15 + plasmaRGB[2]*0.45),
			W: 1.0,
		}
		consoleMat.Emissive = math3d.Vec3{
			X: float32(plasmaRGB[0] * 1.15),
			Y: float32(plasmaRGB[1] * 1.15),
			Z: float32(plasmaRGB[2] * 1.15),
		}
	}

	type mwrcMatDef struct {
		sub *mwrcSubmesh
		mat scenemodel.Material
	}
	matDefs := []mwrcMatDef{
		{
			sub: ms.armor,
			mat: scenemodel.Material{
				Name:      "warpcore_armor",
				BaseColor: armorBase,
				Roughness: armorRough,
				Metallic:  armorMetal,
			},
		},
		{
			sub: ms.frame,
			mat: scenemodel.Material{
				Name:      "warpcore_steel_grate",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.24, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.82,
			},
		},
		{
			sub: ms.coil,
			mat: scenemodel.Material{
				Name:      "warpcore_coil",
				BaseColor: coilBase,
				Roughness: coilRough,
				Metallic:  coilMetal,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:         "warpcore_glass",
				BaseColor:    math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.98, W: 0.28},
				Roughness:    0.08,
				Metallic:     0.05,
				Transmission: 0.72,
				IOR:          1.52,
				AlphaMode:    render3d.AlphaBlend,
				DoubleSided:  true,
			},
		},
		{
			sub: ms.plasma,
			mat: plasmaMat,
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "warpcore_accent",
				BaseColor: accentBase,
				Emissive:  accentEmissive,
				Roughness: 0.36,
				Metallic:  0.32,
			},
		},
		{
			sub: ms.console,
			mat: consoleMat,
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
		return nil, mwrcReport{}, errors.New("gen mesh reactorcore: generated empty scene")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("warpcore_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mwrcReport{}, fmt.Errorf("gen mesh reactorcore: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"warpcore_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "warpcore_" + opts.preset,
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

	rep := mwrcReport{
		hasEmissive: hasEmissive,
		vertices:    totalVerts,
		triangles:   totalTris,
		submeshes:   len(parts),
		materials:   len(parts),
		boundsMin:   mwrcCleanVec3(bMin),
		boundsMax:   mwrcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwrcWriteGLB(outPath string, opts mwrcOptions) (mwrcReport, error) {
	built, rep, err := mwrcBuildScene(opts)
	if err != nil {
		return mwrcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwrcReport{}, fmt.Errorf("gen mesh reactorcore: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwrcReport{}, fmt.Errorf("gen mesh reactorcore: mkdir: %w", err)
	}
	if err := mwrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwrcReport{}, fmt.Errorf("gen mesh reactorcore: write %s: %w", outPath, err)
	}
	return rep, nil
}

func mwrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshreactorcore-*.tmp")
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

func mwrcFinishMaterial(finish string) (math3d.Vec4, float32, float32) {
	switch finish {
	case "dark":
		return math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0}, 0.34, 0.84
	case "white":
		return math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.95, W: 1.0}, 0.24, 0.18
	case "copper":
		return math3d.Vec4{X: 0.56, Y: 0.36, Z: 0.24, W: 1.0}, 0.32, 0.88
	case "industrial":
		return math3d.Vec4{X: 0.30, Y: 0.33, Z: 0.34, W: 1.0}, 0.54, 0.74
	default: // titanium
		return math3d.Vec4{X: 0.54, Y: 0.58, Z: 0.64, W: 1.0}, 0.30, 0.86
	}
}

func mwrcCoilMaterial(preset, finish string) (math3d.Vec4, float32, float32) {
	if preset == "quantum" || finish == "white" {
		return math3d.Vec4{X: 0.88, Y: 0.72, Z: 0.28, W: 1.0}, 0.22, 0.94 // brushed gold
	}
	return math3d.Vec4{X: 0.80, Y: 0.44, Z: 0.20, W: 1.0}, 0.28, 0.92 // superconducting copper
}

func mwrcPlasmaColor(color string) [3]float64 {
	switch color {
	case "blue":
		return [3]float64{0.14, 0.46, 1.00}
	case "amber":
		return [3]float64{1.00, 0.58, 0.08}
	case "crimson":
		return [3]float64{1.00, 0.12, 0.14}
	case "violet":
		return [3]float64{0.62, 0.22, 1.00}
	case "emerald":
		return [3]float64{0.10, 0.96, 0.48}
	default: // cyan
		return [3]float64{0.12, 0.86, 1.00}
	}
}

func mwrcScaleAndGround(ms *mwrcMatSet, scale float64) {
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
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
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
// Preset 1: Column (Star-Trek-style vertical matter/antimatter warp core)
// ---------------------------------------------------------------------------

func mwrcBuildColumn(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Octagonal raised floor grating platform.
	mwrcAddDeckPlatform(ms, 2.25, 0.28, 8)

	// Lower matter-injector pedestal & upper antimatter-injector header.
	mwrcAddCylinder(ms.armor, 0, 0.28, 0, 1.12, 0.86, 0.58, mwrcRadialSegs, true, true)
	mwrcAddHollowRing(ms.coil, 0, 0.62, 0, 0.86, 1.06, 0.14, mwrcRadialSegs)
	mwrcAddCylinder(ms.armor, 0, 5.38, 0, 0.86, 1.18, 0.62, mwrcRadialSegs, true, true)
	mwrcAddHollowRing(ms.coil, 0, 5.62, 0, 0.88, 1.10, 0.14, mwrcRadialSegs)
	mwrcAddCylinder(ms.frame, 0, 6.00, 0, 1.32, 1.32, 0.20, 8, true, true)

	// Four vertical structural stabilizer trusses flanking the core.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		px := math.Cos(ang) * 1.34
		pz := math.Sin(ang) * 1.34
		mwrcAddTube(ms.frame, mwrcV(px, 0.28, pz), mwrcV(px, 6.00, pz), 0.08, 0.08, 8, true, true)
		// Diagonal tie-ins to lower and upper collars.
		ix := math.Cos(ang) * 0.92
		iz := math.Sin(ang) * 0.92
		mwrcAddTube(ms.armor, mwrcV(px, 0.55, pz), mwrcV(ix, 0.82, iz), 0.055, 0.055, 8, true, true)
		mwrcAddTube(ms.armor, mwrcV(px, 5.72, pz), mwrcV(ix, 5.45, iz), 0.055, 0.055, 8, true, true)
		// Mid-height clamp arm.
		mwrcAddTube(ms.armor, mwrcV(px, 3.12, pz), mwrcV(math.Cos(ang)*1.08, 3.12, math.Sin(ang)*1.08), 0.06, 0.06, 8, true, true)
	}

	// Central glowing plasma column and glass containment tube.
	mwrcAddCylinder(ms.plasma, 0, 0.80, 0, 0.34, 0.34, 4.64, mwrcRadialSegs, true, true)
	mwrcAddCylinder(ms.glass, 0, 0.84, 0, 0.56, 0.56, 4.56, mwrcRadialSegs, false, false)

	// Central bulbous dilithium reaction chamber at y = 3.12.
	chamberY := 3.12
	mwrcAddSphere(ms.plasma, 0, chamberY, 0, 0.72, 0.58, 0.72, 12, 18)
	mwrcAddSphere(ms.glass, 0, chamberY, 0, 0.94, 0.76, 0.94, 12, 18)
	mwrcAddHollowRing(ms.armor, 0, chamberY, 0, 0.92, 1.14, 0.24, mwrcRadialSegs)
	mwrcAddHollowRing(ms.coil, 0, chamberY+0.44, 0, 0.76, 0.98, 0.14, mwrcRadialSegs)
	mwrcAddHollowRing(ms.coil, 0, chamberY-0.44, 0, 0.76, 0.98, 0.14, mwrcRadialSegs)
	// Six vertical reaction-chamber clamping ribs.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		rx := math.Cos(ang) * 0.98
		rz := math.Sin(ang) * 0.98
		mwrcAddTube(ms.armor, mwrcV(rx*0.84, chamberY-0.52, rz*0.84), mwrcV(rx, chamberY, rz), 0.06, 0.075, 8, true, true)
		mwrcAddTube(ms.armor, mwrcV(rx, chamberY, rz), mwrcV(rx*0.84, chamberY+0.52, rz*0.84), 0.075, 0.06, 8, true, true)
	}

	// Stacked segmented magnetic constrictor rings above and below the chamber.
	lowerCount := opts.rings / 2
	upperCount := opts.rings - lowerCount
	for i := 0; i < lowerCount; i++ {
		t := float64(i+1) / float64(lowerCount+1)
		ry := 0.92 + t*(chamberY-0.66-0.92)
		mwrcAddConstrictorRing(ms, ry, 0.59, 0.88, 0.15, 0, 0)
	}
	for i := 0; i < upperCount; i++ {
		t := float64(i+1) / float64(upperCount+1)
		ry := (chamberY + 0.66) + t*(5.32-(chamberY+0.66))
		mwrcAddConstrictorRing(ms, ry, 0.59, 0.88, 0.15, 0, 0)
	}

	// Twin horizontal plasma transfer conduits along +X and -X.
	conduitLen := 2.45 + rng.rangeF(-0.08, 0.10)
	for _, dir := range []float64{-1.0, 1.0} {
		pStart := mwrcV(dir*0.95, chamberY, 0)
		pEnd := mwrcV(dir*conduitLen, chamberY, 0)
		mwrcAddTube(ms.plasma, pStart, pEnd, 0.16, 0.16, mwrcTubeSegs, true, true)
		mwrcAddTube(ms.glass, pStart, pEnd, 0.26, 0.26, mwrcTubeSegs, false, false)
		// Armored constrictor collars along each transfer conduit.
		for k := 0; k < 3; k++ {
			f := 0.22 + float64(k)*0.30
			cx := dir * (0.95 + f*(conduitLen-0.95))
			mwrcAddTube(ms.armor, mwrcV(cx-0.08, chamberY, 0), mwrcV(cx+0.08, chamberY, 0), 0.34, 0.34, 14, true, true)
			mwrcAddTube(ms.coil, mwrcV(cx-0.03, chamberY, 0), mwrcV(cx+0.03, chamberY, 0), 0.37, 0.37, 14, true, true)
		}
		// End bulkhead flange & vertical deck support stanchion.
		mwrcAddTube(ms.armor, mwrcV(dir*(conduitLen-0.05), chamberY, 0), mwrcV(dir*(conduitLen+0.14), chamberY, 0), 0.42, 0.38, 14, true, true)
		mwrcAddTube(ms.frame, mwrcV(dir*(conduitLen-0.25), 0.28, 0), mwrcV(dir*(conduitLen-0.25), chamberY-0.28, 0), 0.11, 0.09, 10, true, true)
		mwrcAddBox(ms.armor, dir*(conduitLen-0.25), 0.34, 0, 0.44, 0.12, 0.44)
	}

	// Operator engineering console on the +Z deck edge.
	mwrcAddOperatorConsole(ms, 0, 0.28, 1.72, 0)
}

// ---------------------------------------------------------------------------
// Preset 2: Singularity (Suspended spherical micro-singularity with 3 gimbals)
// ---------------------------------------------------------------------------

func mwrcBuildSingularity(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Circular containment deck with glowing recessed energy trench.
	mwrcAddDeckPlatform(ms, 2.60, 0.26, 16)
	mwrcAddHollowRing(ms.plasma, 0, 0.27, 0, 1.28, 1.44, 0.03, 24)
	mwrcAddHollowRing(ms.coil, 0, 0.29, 0, 0.85, 1.02, 0.08, 20)

	coreY := 2.75
	coreCenter := mwrcV(0, coreY, 0)

	// Dark dense micro-singularity event horizon + glowing accretion halo + glass shell.
	mwrcAddSphere(ms.armor, 0, coreY, 0, 0.42, 0.42, 0.42, 12, 18)
	mwrcAddTorus(ms.plasma, coreCenter, mwrcV(0.18, 0.96, 0.20), 0.64, 0.075, 24, 10)
	mwrcAddTube(ms.plasma, mwrcV(0, coreY-0.92, 0), mwrcV(0, coreY+0.92, 0), 0.07, 0.07, 10, true, true)
	mwrcAddSphere(ms.glass, 0, coreY, 0, 0.86, 0.86, 0.86, 14, 20)

	// Three tilted interlocking gimbal gyroscope rings.
	gimbalSpecs := []struct {
		rMajor float64
		rMinor float64
		axis   mwrcVec3
		useMat *mwrcSubmesh
	}{
		{1.16, 0.075, mwrcV(0.32+rng.rangeF(-0.05, 0.05), 0.90, 0.28), ms.coil},
		{1.42, 0.085, mwrcV(-0.54, 0.72, 0.44+rng.rangeF(-0.05, 0.05)), ms.armor},
		{1.68, 0.095, mwrcV(0.22, 0.58, -0.78+rng.rangeF(-0.05, 0.05)), ms.armor},
	}
	for gIdx, g := range gimbalSpecs {
		mwrcAddTorus(g.useMat, coreCenter, g.axis, g.rMajor, g.rMinor, 28, 10)
		// Add glowing plasma nodes & copper field clamps along each gimbal ring.
		u, v, _ := mwrcBasis(g.axis)
		nodeCount := opts.rings
		if gIdx == 0 {
			nodeCount = max(4, opts.rings-2)
		}
		for i := 0; i < nodeCount; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(nodeCount))
			radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			pt := coreCenter.add(radial.scale(g.rMajor))
			mwrcAddSphere(ms.plasma, pt.x, pt.y, pt.z, 0.065, 0.065, 0.065, 6, 8)
			if gIdx > 0 {
				pOuter := coreCenter.add(radial.scale(g.rMajor + 0.14))
				mwrcAddTube(ms.coil, pt, pOuter, 0.05, 0.035, 8, true, true)
			}
		}
	}

	// Lower gravimetric anchor & upper ceiling stabilizer emitter.
	mwrcAddCylinder(ms.armor, 0, 0.26, 0, 0.78, 0.42, 0.78, 14, true, true)
	mwrcAddCylinder(ms.coil, 0, 1.04, 0, 0.38, 0.22, 0.26, 14, true, true)
	mwrcAddCylinder(ms.armor, 0, 4.78, 0, 0.44, 0.84, 0.52, 14, true, true)
	mwrcAddHollowRing(ms.coil, 0, 4.78, 0, 0.45, 0.68, 0.12, 16)

	// Four heavy angled floor pylons supporting the gimbal cradle.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		c, s := math.Cos(ang), math.Sin(ang)
		pFoot := mwrcV(c*2.15, 0.26, s*2.15)
		pKnee := mwrcV(c*2.02, 2.55, s*2.02)
		pHead := mwrcV(c*1.46, 4.05, s*1.46)
		pCap := mwrcV(c*0.72, 4.92, s*0.72)

		mwrcAddTube(ms.armor, pFoot, pKnee, 0.22, 0.17, 10, true, true)
		mwrcAddTube(ms.armor, pKnee, pHead, 0.17, 0.14, 10, true, true)
		mwrcAddTube(ms.frame, pHead, pCap, 0.11, 0.10, 8, true, true)
		// Emitter head aimed at the singularity center.
		emitterTip := pHead.add(coreCenter.sub(pHead).norm().scale(0.45))
		mwrcAddTube(ms.coil, pHead, emitterTip, 0.13, 0.07, 10, true, true)
		mwrcAddSphere(ms.plasma, emitterTip.x, emitterTip.y, emitterTip.z, 0.075, 0.075, 0.075, 6, 8)
		// Foot anchor block & hazard accent.
		mwrcAddBox(ms.frame, c*2.15, 0.38, s*2.15, 0.56, 0.24, 0.56)
		mwrcAddBox(ms.accent, c*2.32, 0.30, s*2.32, 0.24, 0.08, 0.24)
	}

	// Operator console.
	mwrcAddOperatorConsole(ms, 0, 0.26, 2.15, 0)
}

// ---------------------------------------------------------------------------
// Preset 3: Tokamak (Industrial toroidal magnetic-confinement fusion reactor)
// ---------------------------------------------------------------------------

func mwrcBuildTokamak(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Heavy circular reactor foundation pad.
	mwrcAddDeckPlatform(ms, 3.00, 0.30, 20)

	torusY := 2.05
	torusR := 1.62
	torusCenter := mwrcV(0, torusY, 0)

	// Central solenoid column with stacked copper poloidal field bands.
	mwrcAddCylinder(ms.armor, 0, 0.30, 0, 0.72, 0.66, 3.85, mwrcRadialSegs, true, true)
	mwrcAddCylinder(ms.frame, 0, 4.15, 0, 0.88, 0.74, 0.30, mwrcRadialSegs, true, true)
	for i := 0; i < opts.rings; i++ {
		t := float64(i) / float64(opts.rings-1)
		cy := 0.72 + t*2.85
		mwrcAddHollowRing(ms.coil, 0, cy, 0, 0.67, 0.82, 0.14, mwrcRadialSegs)
	}

	// Blazing inner fusion plasma torus and translucent glass vacuum vessel.
	mwrcAddTorus(ms.plasma, torusCenter, mwrcV(0, 1, 0), torusR, 0.40, 32, 14)
	mwrcAddTorus(ms.glass, torusCenter, mwrcV(0, 1, 0), torusR, 0.58, 32, 14)

	// D-shaped superconducting toroidal field coils encircling the torus.
	coilCount := opts.rings * 2
	if coilCount < 8 {
		coilCount = 8
	}
	for i := 0; i < coilCount; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(coilCount))
		mwrcAddDCoil(ms.coil, ang, torusY, 0.84, 2.38, 0.92, 0.085)
		mwrcAddDCoil(ms.armor, ang, torusY, 0.78, 2.46, 0.98, 0.055)
	}

	// Upper and lower poloidal collector rings & coolant manifolds.
	mwrcAddTorus(ms.armor, mwrcV(0, 3.22, 0), mwrcV(0, 1, 0), 2.38, 0.13, 28, 10)
	mwrcAddTorus(ms.armor, mwrcV(0, 0.88, 0), mwrcV(0, 1, 0), 2.38, 0.13, 28, 10)

	// Four radial coolant risers, heat-exchanger drums, and support legs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0 + rng.rangeF(-0.04, 0.04)
		c, s := math.Cos(ang), math.Sin(ang)
		mwrcAddTube(ms.frame, mwrcV(c*2.38, 0.30, s*2.38), mwrcV(c*2.38, 3.35, s*2.38), 0.14, 0.14, 10, true, true)
		// Coolant manifold drum.
		mwrcAddCylinder(ms.armor, c*2.62, 0.50, s*2.62, 0.24, 0.24, 1.25, 12, true, true)
		mwrcAddHollowRing(ms.accent, c*2.62, 1.55, s*2.62, 0.23, 0.28, 0.10, 12)
		// Upper header pipe back to central solenoid.
		mwrcAddTube(ms.coil, mwrcV(c*2.38, 3.30, s*2.38), mwrcV(c*0.76, 3.92, s*0.76), 0.08, 0.08, 8, true, true)
	}

	// Equatorial diagnostic viewport port on -Z and operator console on +Z.
	mwrcAddTube(ms.armor, mwrcV(0, torusY, -2.18), mwrcV(0, torusY, -2.72), 0.30, 0.34, 12, true, true)
	mwrcAddTube(ms.glass, mwrcV(0, torusY, -2.70), mwrcV(0, torusY, -2.78), 0.24, 0.24, 12, true, true)
	mwrcAddOperatorConsole(ms, 0, 0.30, 2.52, 0)
}

// ---------------------------------------------------------------------------
// Preset 4: Quantum (Sleek white-and-gold floating crystal-lattice core)
// ---------------------------------------------------------------------------

func mwrcBuildQuantum(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Sleek multi-stepped circular plinth with glowing levitation ring.
	mwrcAddCylinder(ms.frame, 0, 0, 0, 2.25, 2.15, 0.14, 24, true, true)
	mwrcAddCylinder(ms.armor, 0, 0.14, 0, 1.98, 1.82, 0.20, 24, true, true)
	mwrcAddHollowRing(ms.coil, 0, 0.35, 0, 1.48, 1.68, 0.05, 24)
	mwrcAddHollowRing(ms.plasma, 0, 0.36, 0, 0.96, 1.12, 0.04, 24)

	// Lower and upper levitation emitter halos.
	mwrcAddTorus(ms.armor, mwrcV(0, 0.84, 0), mwrcV(0, 1, 0), 0.88, 0.09, 24, 10)
	mwrcAddTorus(ms.coil, mwrcV(0, 0.84, 0), mwrcV(0, 1, 0), 0.72, 0.05, 24, 8)
	mwrcAddTorus(ms.armor, mwrcV(0, 4.92, 0), mwrcV(0, 1, 0), 0.88, 0.09, 24, 10)
	mwrcAddTorus(ms.coil, mwrcV(0, 4.92, 0), mwrcV(0, 1, 0), 0.72, 0.05, 24, 8)
	mwrcAddCylinder(ms.armor, 0, 5.10, 0, 0.72, 1.05, 0.42, 18, true, true)

	// Floating central crystal-lattice quantum core & glass containment prism.
	coreY := 2.88
	mwrcAddCrystal(ms.plasma, 0, coreY, 0, 0.48, 1.32, 6)
	mwrcAddCrystal(ms.glass, 0, coreY, 0, 0.82, 1.78, 8)

	// Helical satellite crystal shards orbiting the primary crystal.
	shardCount := 6
	for i := 0; i < shardCount; i++ {
		ang := float64(i)*(2.0*math.Pi/float64(shardCount)) + rng.rangeF(-0.08, 0.08)
		sy := coreY + math.Sin(float64(i)*1.05)*0.72
		sr := 0.96
		mwrcAddCrystal(ms.plasma, math.Cos(ang)*sr, sy, math.Sin(ang)*sr, 0.12, 0.30, 5)
	}

	// Radial swept cooling fins with gold heat-sink edge trim (count = opts.rings).
	for i := 0; i < opts.rings; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(opts.rings))
		rad := mwrcV(math.Cos(ang), 0, math.Sin(ang))
		tan := mwrcV(-math.Sin(ang), 0, math.Cos(ang))
		up := mwrcV(0, 1, 0)

		// Main vertical cooling fin blade.
		bladeCenter := rad.scale(1.42).add(mwrcV(0, coreY, 0))
		mwrcAddOrientedBox(ms.armor, bladeCenter, rad, up, tan, 0.62, 3.30, 0.075)
		// Outer brushed-gold thermal trim edge.
		trimCenter := rad.scale(1.76).add(mwrcV(0, coreY, 0))
		mwrcAddOrientedBox(ms.coil, trimCenter, rad, up, tan, 0.08, 3.05, 0.095)
		// Inner plasma energy vein on each fin.
		veinCenter := rad.scale(1.10).add(mwrcV(0, coreY, 0))
		mwrcAddOrientedBox(ms.plasma, veinCenter, rad, up, tan, 0.05, 2.20, 0.04)
		// Anchor strut down to the plinth and up to top collar.
		mwrcAddTube(ms.frame, rad.scale(1.52).add(mwrcV(0, 0.34, 0)), rad.scale(1.42).add(mwrcV(0, 1.24, 0)), 0.07, 0.055, 8, true, true)
		mwrcAddTube(ms.frame, rad.scale(1.42).add(mwrcV(0, 4.52, 0)), rad.scale(0.92).add(mwrcV(0, 5.12, 0)), 0.055, 0.06, 8, true, true)
	}

	// Minimalist holographic console.
	mwrcAddOperatorConsole(ms, 0, 0.34, 1.82, 0)
}

// ---------------------------------------------------------------------------
// Preset 5: Industrial (Heavy freighter/mining-ship fission engine with cage)
// ---------------------------------------------------------------------------

func mwrcBuildIndustrial(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Heavy bolted steel deck base.
	mwrcAddBox(ms.frame, 0, 0.16, 0, 4.20, 0.32, 4.20)
	// Hazard-striped perimeter curb bars.
	for _, s := range []float64{-1, 1} {
		mwrcAddBox(ms.accent, 0, 0.34, s*2.02, 3.80, 0.06, 0.14)
		mwrcAddBox(ms.accent, s*2.02, 0.34, 0, 0.14, 0.06, 3.80)
	}

	// Heavy ribbed cylindrical pressure vessel + 7 glowing internal fission fuel rods.
	mwrcAddCylinder(ms.armor, 0, 0.32, 0, 1.15, 1.05, 0.56, 12, true, true)
	mwrcAddCylinder(ms.armor, 0, 4.68, 0, 1.05, 1.18, 0.62, 12, true, true)
	mwrcAddCylinder(ms.glass, 0, 0.88, 0, 0.82, 0.82, 3.80, 16, false, false)

	// Center fuel rod + 6 outer fuel rods.
	mwrcAddCylinder(ms.plasma, 0, 0.84, 0, 0.14, 0.14, 3.88, 10, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (math.Pi / 3.0)
		rx := math.Cos(ang) * 0.44
		rz := math.Sin(ang) * 0.44
		mwrcAddCylinder(ms.plasma, rx, 0.84, rz, 0.11, 0.11, 3.88, 10, true, true)
	}

	// Heavy bolted clamping bands (opts.rings) around the pressure vessel.
	for i := 0; i < opts.rings; i++ {
		t := float64(i+1) / float64(opts.rings+1)
		ry := 0.94 + t*3.68
		mwrcAddHollowRing(ms.armor, 0, ry, 0, 0.84, 1.08, 0.16, 12)
		if i%2 == 0 {
			mwrcAddHollowRing(ms.coil, 0, ry+0.09, 0, 0.86, 1.02, 0.05, 12)
		}
	}

	// Catwalk structural cage: 4 corner I-beams + mid-level grating catwalk + handrails.
	catY := 2.38
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*1.86, sz*1.86
			mwrcAddBox(ms.frame, cx, 2.52, cz, 0.18, 4.40, 0.18)
			mwrcAddBox(ms.accent, cx, 0.56, cz, 0.22, 0.26, 0.22)
		}
	}
	// Catwalk platform beams (4 sides framing the core).
	for _, s := range []float64{-1, 1} {
		mwrcAddBox(ms.frame, 0, catY, s*1.58, 3.90, 0.12, 0.68)
		mwrcAddBox(ms.frame, s*1.58, catY, 0, 0.68, 0.12, 2.60)
		// Handrails and hazard kickplates.
		mwrcAddBox(ms.frame, 0, catY+0.92, s*1.90, 3.84, 0.06, 0.06)
		mwrcAddBox(ms.frame, 0, catY+0.48, s*1.90, 3.84, 0.05, 0.05)
		mwrcAddBox(ms.accent, 0, catY+0.12, s*1.90, 3.70, 0.10, 0.05)

		mwrcAddBox(ms.frame, s*1.90, catY+0.92, 0, 0.06, 0.06, 3.84)
		mwrcAddBox(ms.frame, s*1.90, catY+0.48, 0, 0.05, 0.05, 3.84)
		mwrcAddBox(ms.accent, s*1.90, catY+0.12, 0, 0.05, 0.10, 3.70)
	}
	// Top cage tie beams.
	for _, s := range []float64{-1, 1} {
		mwrcAddBox(ms.frame, 0, 4.72, s*1.86, 3.90, 0.16, 0.16)
		mwrcAddBox(ms.frame, s*1.86, 4.72, 0, 0.16, 0.16, 3.90)
	}

	// Twin side coolant/steam drums on +X and -X.
	drumOffset := 1.48 + rng.rangeF(-0.04, 0.06)
	for _, dir := range []float64{-1, 1} {
		dx := dir * drumOffset
		mwrcAddCylinder(ms.armor, dx, 0.32, 0, 0.34, 0.34, 1.85, 12, true, true)
		mwrcAddTube(ms.coil, mwrcV(dx, 1.95, 0), mwrcV(dir*0.92, 1.95, 0), 0.12, 0.12, 10, true, true)
		mwrcAddTube(ms.coil, mwrcV(dx, 0.72, 0), mwrcV(dir*0.96, 0.72, 0), 0.12, 0.12, 10, true, true)
	}

	// Industrial bolted control terminal on +Z.
	mwrcAddOperatorConsole(ms, 0, 0.32, 1.56, 0)
}

// ---------------------------------------------------------------------------
// Preset 6: Critical (Overloaded breach-alert warp core with vented manifolds)
// ---------------------------------------------------------------------------

func mwrcBuildCritical(ms *mwrcMatSet, opts mwrcOptions, rng *mwrcRNG) {
	// Reinforced octagonal blast deck.
	mwrcAddDeckPlatform(ms, 2.45, 0.30, 8)
	mwrcAddHollowRing(ms.accent, 0, 0.31, 0, 2.10, 2.32, 0.04, 16)

	// Heavy armored lower and upper containment housings.
	mwrcAddCylinder(ms.armor, 0, 0.30, 0, 1.24, 0.94, 0.62, 16, true, true)
	mwrcAddCylinder(ms.armor, 0, 5.32, 0, 0.94, 1.26, 0.64, 16, true, true)
	mwrcAddCylinder(ms.frame, 0, 5.96, 0, 1.38, 1.38, 0.22, 8, true, true)

	// Swollen overloaded plasma core + outer containment glass.
	chamberY := 3.12
	mwrcAddCylinder(ms.plasma, 0, 0.86, 0, 0.42, 0.42, 4.52, mwrcRadialSegs, true, true)
	mwrcAddSphere(ms.plasma, 0, chamberY, 0, 0.92, 0.74, 0.92, 12, 18)
	mwrcAddCylinder(ms.glass, 0, 0.90, 0, 0.62, 0.62, 4.44, mwrcRadialSegs, false, false)
	mwrcAddSphere(ms.glass, 0, chamberY, 0, 1.06, 0.86, 1.06, 12, 18)

	// Constrictor rings with deterministic mechanical-stress tilt on overloaded rings.
	lowerCount := opts.rings / 2
	upperCount := opts.rings - lowerCount
	for i := 0; i < lowerCount; i++ {
		t := float64(i+1) / float64(lowerCount+1)
		ry := 0.98 + t*(chamberY-0.78-0.98)
		tiltX, tiltZ := 0.0, 0.0
		if i == lowerCount-1 {
			tiltX = rng.rangeF(0.06, 0.12)
			tiltZ = rng.rangeF(-0.08, 0.08)
		}
		mwrcAddConstrictorRing(ms, ry, 0.65, 0.96, 0.16, tiltX, tiltZ)
	}
	for i := 0; i < upperCount; i++ {
		t := float64(i+1) / float64(upperCount+1)
		ry := (chamberY + 0.78) + t*(5.26-(chamberY+0.78))
		tiltX, tiltZ := 0.0, 0.0
		if i == 0 {
			tiltX = rng.rangeF(-0.12, -0.06)
			tiltZ = rng.rangeF(-0.08, 0.08)
		}
		mwrcAddConstrictorRing(ms, ry, 0.65, 0.96, 0.16, tiltX, tiltZ)
	}

	// Four radial vented steam/plasma relief manifolds + warning beacon towers.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		c, s := math.Cos(ang), math.Sin(ang)

		// Vented exhaust manifold angled outward & upward from the reaction chamber.
		pIn := mwrcV(c*0.92, chamberY, s*0.92)
		pMid := mwrcV(c*1.62, chamberY+0.36, s*1.62)
		pOut := mwrcV(c*1.86, chamberY+1.08, s*1.86)
		mwrcAddTube(ms.armor, pIn, pMid, 0.20, 0.18, 10, true, true)
		mwrcAddTube(ms.armor, pMid, pOut, 0.18, 0.24, 10, true, true)
		mwrcAddTube(ms.coil, pIn.add(pMid.sub(pIn).scale(0.45)), pIn.add(pMid.sub(pIn).scale(0.65)), 0.23, 0.23, 10, true, true)
		// Glowing crimson overheat vent flare at stack mouth.
		mwrcAddSphere(ms.plasma, pOut.x, pOut.y+0.08, pOut.z, 0.17, 0.22, 0.17, 8, 10)

		// Corner warning beacon stanchion.
		bx, bz := c*2.10, s*2.10
		mwrcAddCylinder(ms.frame, bx, 0.30, bz, 0.10, 0.08, 1.42, 8, true, true)
		mwrcAddCylinder(ms.armor, bx, 1.72, bz, 0.13, 0.13, 0.08, 10, true, true)
		mwrcAddSphere(ms.accent, bx, 1.88, bz, 0.13, 0.15, 0.13, 8, 10)
	}

	// Breach-alert operator console on +Z.
	mwrcAddOperatorConsole(ms, 0, 0.30, 1.82, 0)
}

// ---------------------------------------------------------------------------
// Shared Architectural Sub-Assemblies
// ---------------------------------------------------------------------------

func mwrcAddDeckPlatform(ms *mwrcMatSet, radius, height float64, sides int) {
	// Outer beveled armored rim.
	mwrcAddCylinder(ms.armor, 0, 0, 0, radius, radius*0.96, height, sides, true, true)
	// Slightly recessed dark steel floor grating plate.
	mwrcAddCylinder(ms.frame, 0, height-0.02, 0, radius*0.86, radius*0.86, 0.03, sides, true, true)
	// Radial grating ribs.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		rad := mwrcV(math.Cos(ang), 0, math.Sin(ang))
		tan := mwrcV(-math.Sin(ang), 0, math.Cos(ang))
		c := rad.scale(radius * 0.48).add(mwrcV(0, height+0.015, 0))
		mwrcAddOrientedBox(ms.frame, c, rad, mwrcV(0, 1, 0), tan, radius*0.72, 0.02, 0.05)
	}
}

func mwrcAddConstrictorRing(ms *mwrcMatSet, y, rInner, rOuter, height, tiltX, tiltZ float64) {
	if math.Abs(tiltX) < 1e-6 && math.Abs(tiltZ) < 1e-6 {
		mwrcAddHollowRing(ms.armor, 0, y, 0, rInner, rOuter, height, mwrcRadialSegs)
		mwrcAddHollowRing(ms.coil, 0, y, 0, rOuter-0.02, rOuter+0.04, height*0.42, mwrcRadialSegs)
		mwrcAddHollowRing(ms.plasma, 0, y, 0, rInner-0.03, rInner+0.01, height*0.35, mwrcRadialSegs)
		return
	}
	axis := mwrcV(math.Sin(tiltZ), math.Cos(tiltX)*math.Cos(tiltZ), math.Sin(tiltX)).norm()
	center := mwrcV(0, y, 0)
	rMid := (rInner + rOuter) * 0.5
	rMinor := (rOuter - rInner) * 0.45
	mwrcAddTorus(ms.armor, center, axis, rMid, rMinor, mwrcRadialSegs, 8)
	mwrcAddTorus(ms.coil, center, axis, rOuter, height*0.24, mwrcRadialSegs, 6)
	mwrcAddTorus(ms.plasma, center, axis, rInner, height*0.18, mwrcRadialSegs, 6)
}

func mwrcAddOperatorConsole(ms *mwrcMatSet, x, baseY, z, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := mwrcV(c, 0, -s)
	fwd := mwrcV(s, 0, c)
	up := mwrcV(0, 1, 0)
	origin := mwrcV(x, baseY, z)

	// Base plate & twin angled pedestal legs.
	mwrcAddOrientedBox(ms.frame, origin.add(up.scale(0.05)), right, up, fwd, 1.06, 0.10, 0.56)
	mwrcAddOrientedBox(ms.armor, origin.add(right.scale(-0.32)).add(up.scale(0.48)), right, up, fwd, 0.16, 0.84, 0.28)
	mwrcAddOrientedBox(ms.armor, origin.add(right.scale(0.32)).add(up.scale(0.48)), right, up, fwd, 0.16, 0.84, 0.28)
	// Main console desk housing.
	deskCenter := origin.add(up.scale(0.96)).add(fwd.scale(0.04))
	mwrcAddOrientedBox(ms.armor, deskCenter, right, up, fwd, 1.12, 0.18, 0.54)

	// Slanted touchscreen panel tilted toward the operator (+fwd).
	tilt := 0.42
	screenUp := up.scale(math.Cos(tilt)).add(fwd.scale(math.Sin(tilt))).norm()
	screenFwd := fwd.scale(math.Cos(tilt)).sub(up.scale(math.Sin(tilt))).norm()
	screenCenter := origin.add(up.scale(1.12)).add(fwd.scale(0.06))
	mwrcAddOrientedBox(ms.frame, screenCenter, right, screenUp, screenFwd, 1.04, 0.06, 0.44)
	mwrcAddOrientedBox(ms.console, screenCenter.add(screenUp.scale(0.036)), right, screenUp, screenFwd, 0.92, 0.02, 0.34)
	// Status indicator bar at top edge of console.
	barCenter := origin.add(up.scale(1.22)).add(fwd.scale(-0.14))
	mwrcAddOrientedBox(ms.accent, barCenter, right, up, fwd, 0.86, 0.05, 0.06)
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Geometry Primitives
// ---------------------------------------------------------------------------

func mwrcAddBox(m *mwrcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mwrcAddOrientedBox(m, mwrcV(cx, cy, cz), mwrcV(1, 0, 0), mwrcV(0, 1, 0), mwrcV(0, 0, 1), sx, sy, sz)
}

func mwrcAddOrientedBox(m *mwrcSubmesh, center, ux, uy, uz mwrcVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mwrcVec3 {
		return center.add(ux.scale(ax)).add(uy.scale(ay)).add(uz.scale(az))
	}
	addFace := func(p0, p1, p2, p3, n mwrcVec3, uLen, vLen float64) {
		i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uLen, 0)
		i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uLen, vLen)
		i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vLen)
		m.addQuad(i0, i1, i2, i3)
	}
	// +Z
	addFace(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), uz, sx, sy)
	// -Z
	addFace(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), uz.scale(-1), sx, sy)
	// +X
	addFace(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ux, sz, sy)
	// -X
	addFace(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), ux.scale(-1), sz, sy)
	// +Y
	addFace(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), uy, sx, sz)
	// -Y
	addFace(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), uy.scale(-1), sx, sz)
}

func mwrcAddCylinder(m *mwrcSubmesh, cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	mwrcAddTube(m, mwrcV(cx, y0, cz), mwrcV(cx, y0+height, cz), rBottom, rTop, segs, capBottom, capTop)
}

func mwrcAddTube(m *mwrcSubmesh, p0, p1 mwrcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	u, v, n := mwrcBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		norm := rad.add(n.scale(slope)).norm()

		bPt := p0.add(rad.scale(r0))
		tPt := p1.add(rad.scale(r1))
		m.addVertex(bPt.x, bPt.y, bPt.z, norm.x, norm.y, norm.z, f, 0)
		m.addVertex(tPt.x, tPt.y, tPt.z, norm.x, norm.y, norm.z, f, length)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.addQuad(a, c, d, b)
	}

	if cap0 && r0 > 1e-6 {
		nNeg := n.scale(-1)
		center := m.addVertex(p0.x, p0.y, p0.z, nNeg.x, nNeg.y, nNeg.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			m.addVertex(pt.x, pt.y, pt.z, nNeg.x, nNeg.y, nNeg.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		center := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mwrcAddHollowRing(m *mwrcSubmesh, cx, cy, cz, rInner, rOuter, height float64, segs int) {
	if segs < 3 || rOuter <= rInner || height <= 0 {
		return
	}
	y0 := cy - height*0.5
	y1 := cy + height*0.5

	// Outer cylindrical wall.
	outerBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, ca, 0, sa, f, 0)
		m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, ca, 0, sa, f, height)
	}
	for i := 0; i < segs; i++ {
		a := outerBase + uint32(i*2)
		m.addQuad(a, a+1, a+3, a+2)
	}

	// Inner cylindrical wall (inward-facing normals).
	innerBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, -ca, 0, -sa, f, 0)
		m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, -ca, 0, -sa, f, height)
	}
	for i := 0; i < segs; i++ {
		a := innerBase + uint32(i*2)
		m.addQuad(a, a+2, a+3, a+1)
	}

	// Top annular cap (+Y).
	topBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, 0, 1, 0, f, 0)
		m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, 0, 1, 0, f, 1)
	}
	for i := 0; i < segs; i++ {
		a := topBase + uint32(i*2)
		m.addQuad(a, a+2, a+3, a+1)
	}

	// Bottom annular cap (-Y).
	botBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, 0, -1, 0, f, 0)
		m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, 0, -1, 0, f, 1)
	}
	for i := 0; i < segs; i++ {
		a := botBase + uint32(i*2)
		m.addQuad(a, a+1, a+3, a+2)
	}
}

func mwrcAddTorus(m *mwrcSubmesh, center, axis mwrcVec3, rMajor, rMinor float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u, v, n := mwrcBasis(axis)
	stride := uint32(minorSegs + 1)
	baseIdx := uint32(len(m.positions))

	for i := 0; i <= majorSegs; i++ {
		fu := float64(i) / float64(majorSegs)
		theta := fu * 2.0 * math.Pi
		radial := u.scale(math.Cos(theta)).add(v.scale(math.Sin(theta)))
		ringCenter := center.add(radial.scale(rMajor))
		for j := 0; j <= minorSegs; j++ {
			fv := float64(j) / float64(minorSegs)
			phi := fv * 2.0 * math.Pi
			normal := radial.scale(math.Cos(phi)).add(n.scale(math.Sin(phi))).norm()
			pt := ringCenter.add(normal.scale(rMinor))
			m.addVertex(pt.x, pt.y, pt.z, normal.x, normal.y, normal.z, fu, fv)
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := b + 1
			d := a + 1
			m.addQuad(a, b, c, d)
		}
	}
}

// mwrcAddDCoil builds a D-shaped superconducting tokamak coil in the vertical half-plane at azimuth angleY.
func mwrcAddDCoil(m *mwrcSubmesh, angleY, centerY, rInner, rOuter, halfH, tubeR float64) {
	rad := mwrcV(math.Cos(angleY), 0, math.Sin(angleY))
	up := mwrcV(0, 1, 0)

	// Closed D-shaped polyline: straight inner vertical leg + smooth outer D-curve.
	pts := make([]mwrcVec3, 0, 16)
	pts = append(pts, rad.scale(rInner).add(up.scale(centerY-halfH*0.86)))
	pts = append(pts, rad.scale(rInner).add(up.scale(centerY+halfH*0.86)))
	const arcSteps = 10
	rMid := (rInner + rOuter) * 0.5
	rSpan := (rOuter - rInner) * 0.5
	for i := 0; i <= arcSteps; i++ {
		ang := math.Pi*0.5 - float64(i)*(math.Pi/float64(arcSteps))
		rr := rMid + math.Cos(ang)*rSpan
		yy := centerY + math.Sin(ang)*halfH
		pts = append(pts, rad.scale(rr).add(up.scale(yy)))
	}
	for i := 0; i < len(pts); i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%len(pts)]
		mwrcAddTube(m, p0, p1, tubeR, tubeR, 8, true, true)
	}
}

func mwrcAddSphere(m *mwrcSubmesh, cx, cy, cz, rx, ry, rz float64, rings, sectors int) {
	if rings < 4 {
		rings = 4
	}
	if sectors < 6 {
		sectors = 6
	}
	stride := uint32(sectors + 1)
	baseIdx := uint32(len(m.positions))

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			nx := sp * ct
			ny := cp
			nz := sp * st
			px := cx + nx*rx
			py := cy + ny*ry
			pz := cz + nz*rz
			// Scale normal by inverse radii for ellipsoids.
			enx, eny, enz := nx/rx, ny/ry, nz/rz
			m.addVertex(px, py, pz, enx, eny, enz, u, v)
		}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := baseIdx + uint32(r)*stride + uint32(s)
			b := baseIdx + uint32(r+1)*stride + uint32(s)
			c := b + 1
			d := a + 1
			if r > 0 {
				m.addTri(a, b, d)
			}
			if r < rings-1 {
				m.addTri(b, c, d)
			}
		}
	}
}

// mwrcAddCrystal builds a faceted bipyramidal crystal with crisp flat normals.
func mwrcAddCrystal(m *mwrcSubmesh, cx, cy, cz, radius, halfHeight float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	top := mwrcV(cx, cy+halfHeight, cz)
	bot := mwrcV(cx, cy-halfHeight, cz)
	ring := make([]mwrcVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(sides))
		ring[i] = mwrcV(cx+math.Cos(ang)*radius, cy, cz+math.Sin(ang)*radius)
	}
	addFlatTri := func(a, b, c mwrcVec3) {
		n := b.sub(a).cross(c.sub(a)).norm()
		ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, 0.5, 1)
		m.addTri(ia, ib, ic)
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		addFlatTri(ring[next], ring[i], top)
		addFlatTri(ring[i], ring[next], bot)
	}
}

func mwrcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwrcRound4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mwrcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwrcRound4(v[0]), mwrcRound4(v[1]), mwrcRound4(v[2])}
}
