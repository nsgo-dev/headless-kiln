package meshgr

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
	mgswDefaultPreset = "claymore"
	mgswDefaultFinish = "steel"
	mgswDefaultScale  = 1.0
	mgswDefaultSeed   = int64(1)
	mgswEps           = 1e-9
)

var MeshgreatswordCommand = &clikit.Command{
	Name:    "meshgreatsword",
	Summary: "Generate procedural two-handed greatsword, claymore, zweihander, colossal, flamberge, runeblade, and stone-pedestal hero sword GLBs",
	Define:  mgswDefine,
}

type mgswOptions struct {
	preset   string
	scale    float64
	bladeLen float64
	fuller   bool
	glow     bool
	finish   string
	seed     int64
}

type mgswReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	BladeLen  float64    `json:"bladeLen"`
	Fuller    bool       `json:"fuller"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgswResult struct {
	clikit.Result
	mgswReport
}

func mgswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		bladeLen float64
		fuller   bool
		glow     bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgswDefaultPreset, "greatsword `style`: claymore, zweihander, colossal, flamberge, runeblade, or pedestal")
	fs.Float64Var(&scale, "scale", mgswDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&bladeLen, "blade-len", 0, "blade `length` in meters (0 uses style default)")
	fs.BoolVar(&fuller, "fuller", true, "include recessed central fuller or rune channel")
	fs.BoolVar(&glow, "lit", false, "include emissive rune and edge accents")
	fs.StringVar(&finish, "finish", mgswDefaultFinish, "metal and grip `finish`: steel, darkiron, gilded, weathered, or arcane")
	fs.Int64Var(&seed, "seed", mgswDefaultSeed, "deterministic PRNG `seed` for forged wear, runes, and stone pedestal detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh greatsword takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh greatsword needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mgswValidPreset(presetNorm) {
			return clikit.Usagef("-style must be claymore, zweihander, colossal, flamberge, runeblade, or pedestal, got %q", preset)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if !mgswValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be steel, darkiron, gilded, weathered, or arcane, got %q", finish)
		}

		if !mgswIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !mgswIsFinite(bladeLen) || bladeLen < 0 {
			return clikit.Usagef("-blade-len must be finite and >= 0, got %v", bladeLen)
		}

		opts := mgswOptions{
			preset:   presetNorm,
			scale:    scale,
			bladeLen: bladeLen,
			fuller:   fuller,
			glow:     glow,
			finish:   finishNorm,
			seed:     seed,
		}

		rep, err := mgswWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgswResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgreatsword"},
			mgswReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, bladeLen=%.2fm, fuller=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.BladeLen, rep.Fuller, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgswValidPreset(p string) bool {
	switch p {
	case "claymore", "zweihander", "colossal", "flamberge", "runeblade", "pedestal":
		return true
	default:
		return false
	}
}

func mgswValidFinish(f string) bool {
	switch f {
	case "steel", "darkiron", "gilded", "weathered", "arcane":
		return true
	default:
		return false
	}
}

func mgswDefaultBladeLen(preset string) float64 {
	switch preset {
	case "claymore":
		return 1.18
	case "zweihander":
		return 1.36
	case "colossal":
		return 1.52
	case "flamberge":
		return 1.30
	case "runeblade":
		return 1.24
	case "pedestal":
		return 1.22
	default:
		return 1.20
	}
}

type mgswVec3 struct {
	x, y, z float64
}

func mgswV(x, y, z float64) mgswVec3 { return mgswVec3{x, y, z} }
func mgswAdd(a, b mgswVec3) mgswVec3 { return mgswVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mgswSub(a, b mgswVec3) mgswVec3 { return mgswVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mgswMul(a mgswVec3, s float64) mgswVec3 {
	return mgswVec3{a.x * s, a.y * s, a.z * s}
}
func mgswCross(a, b mgswVec3) mgswVec3 {
	return mgswVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mgswDot(a, b mgswVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mgswLen(a mgswVec3) float64    { return math.Sqrt(mgswDot(a, a)) }
func mgswNorm(a mgswVec3) mgswVec3 {
	l := mgswLen(a)
	if l <= 1e-12 {
		return mgswVec3{0, 1, 0}
	}
	return mgswMul(a, 1.0/l)
}

type mgswSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgswSubmesh) addVertex(p, n mgswVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgswSubmesh) addTri(a, b, c mgswVec3, ua, va, ub, vb, uc, vc float64) {
	n := mgswNorm(mgswCross(mgswSub(b, a), mgswSub(c, a)))
	ia := s.addVertex(a, n, ua, va)
	ib := s.addVertex(b, n, ub, vb)
	ic := s.addVertex(c, n, uc, vc)
	s.indices = append(s.indices, ia, ib, ic)
}

func (s *mgswSubmesh) addQuad(a, b, c, d mgswVec3, u0, v0, u1, v1 float64) {
	n := mgswNorm(mgswCross(mgswSub(b, a), mgswSub(c, a)))
	ia := s.addVertex(a, n, u0, v0)
	ib := s.addVertex(b, n, u1, v0)
	ic := s.addVertex(c, n, u1, v1)
	id := s.addVertex(d, n, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mgswSubmesh) transform(fn func(p, n mgswVec3) (mgswVec3, mgswVec3)) {
	for i := range s.positions {
		p := mgswV(float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z))
		n := mgswV(float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z))
		np, nn := fn(p, n)
		nn = mgswNorm(nn)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

type mgswBuckets struct {
	blade    *mgswSubmesh
	fuller   *mgswSubmesh
	guard    *mgswSubmesh
	grip     *mgswSubmesh
	pommel   *mgswSubmesh
	runeGlow *mgswSubmesh
	pedestal *mgswSubmesh
	moss     *mgswSubmesh
}

func mgswNewBuckets() *mgswBuckets {
	return &mgswBuckets{
		blade:    &mgswSubmesh{},
		fuller:   &mgswSubmesh{},
		guard:    &mgswSubmesh{},
		grip:     &mgswSubmesh{},
		pommel:   &mgswSubmesh{},
		runeGlow: &mgswSubmesh{},
		pedestal: &mgswSubmesh{},
		moss:     &mgswSubmesh{},
	}
}

func (b *mgswBuckets) all() []*mgswSubmesh {
	return []*mgswSubmesh{b.blade, b.fuller, b.guard, b.grip, b.pommel, b.runeGlow, b.pedestal, b.moss}
}

func (b *mgswBuckets) swordParts() []*mgswSubmesh {
	return []*mgswSubmesh{b.blade, b.fuller, b.guard, b.grip, b.pommel, b.runeGlow}
}

type mgswPalette struct {
	bladeColor    [3]float64
	bladeRough    float32
	bladeMetal    float32
	fullerColor   [3]float64
	fullerRough   float32
	fullerMetal   float32
	guardColor    [3]float64
	guardRough    float32
	guardMetal    float32
	gripColor     [3]float64
	gripRough     float32
	gripMetal     float32
	pommelColor   [3]float64
	pommelRough   float32
	pommelMetal   float32
	runeColor     [3]float64
	emissiveGain  float32
	pedestalColor [3]float64
	mossColor     [3]float64
}

func mgswBuildPalette(finish, preset string) mgswPalette {
	p := mgswPalette{
		bladeColor:    mgswRGB(0.76, 0.79, 0.83),
		bladeRough:    0.26,
		bladeMetal:    0.92,
		fullerColor:   mgswRGB(0.38, 0.41, 0.46),
		fullerRough:   0.46,
		fullerMetal:   0.85,
		guardColor:    mgswRGB(0.72, 0.58, 0.30),
		guardRough:    0.34,
		guardMetal:    0.88,
		gripColor:     mgswRGB(0.24, 0.14, 0.09),
		gripRough:     0.82,
		gripMetal:     0.05,
		pommelColor:   mgswRGB(0.70, 0.72, 0.76),
		pommelRough:   0.30,
		pommelMetal:   0.90,
		runeColor:     mgswRGB(0.30, 0.82, 1.00),
		emissiveGain:  2.2,
		pedestalColor: mgswRGB(0.42, 0.43, 0.40),
		mossColor:     mgswRGB(0.24, 0.39, 0.19),
	}

	switch finish {
	case "darkiron":
		p.bladeColor = mgswRGB(0.28, 0.29, 0.32)
		p.bladeRough = 0.44
		p.bladeMetal = 0.88
		p.fullerColor = mgswRGB(0.15, 0.16, 0.18)
		p.fullerRough = 0.58
		p.guardColor = mgswRGB(0.22, 0.21, 0.23)
		p.guardRough = 0.50
		p.guardMetal = 0.86
		p.gripColor = mgswRGB(0.14, 0.12, 0.12)
		p.pommelColor = mgswRGB(0.24, 0.24, 0.27)
		p.pommelRough = 0.48
		p.runeColor = mgswRGB(1.00, 0.42, 0.12)
		p.emissiveGain = 2.6
	case "gilded":
		p.bladeColor = mgswRGB(0.84, 0.85, 0.88)
		p.bladeRough = 0.20
		p.bladeMetal = 0.95
		p.fullerColor = mgswRGB(0.86, 0.68, 0.24)
		p.fullerRough = 0.28
		p.fullerMetal = 0.94
		p.guardColor = mgswRGB(0.92, 0.74, 0.26)
		p.guardRough = 0.22
		p.guardMetal = 0.96
		p.gripColor = mgswRGB(0.42, 0.11, 0.12)
		p.gripRough = 0.76
		p.pommelColor = mgswRGB(0.90, 0.72, 0.26)
		p.pommelRough = 0.24
		p.pommelMetal = 0.95
		p.runeColor = mgswRGB(1.00, 0.86, 0.32)
		p.emissiveGain = 2.4
	case "weathered":
		p.bladeColor = mgswRGB(0.50, 0.48, 0.46)
		p.bladeRough = 0.64
		p.bladeMetal = 0.72
		p.fullerColor = mgswRGB(0.36, 0.26, 0.20)
		p.fullerRough = 0.78
		p.fullerMetal = 0.55
		p.guardColor = mgswRGB(0.46, 0.38, 0.28)
		p.guardRough = 0.68
		p.guardMetal = 0.68
		p.gripColor = mgswRGB(0.34, 0.24, 0.16)
		p.gripRough = 0.88
		p.pommelColor = mgswRGB(0.44, 0.40, 0.36)
		p.pommelRough = 0.66
		p.pommelMetal = 0.70
		p.runeColor = mgswRGB(0.42, 0.94, 0.62)
		p.emissiveGain = 1.8
	case "arcane":
		p.bladeColor = mgswRGB(0.32, 0.36, 0.54)
		p.bladeRough = 0.22
		p.bladeMetal = 0.92
		p.fullerColor = mgswRGB(0.22, 0.44, 0.68)
		p.fullerRough = 0.26
		p.fullerMetal = 0.88
		p.guardColor = mgswRGB(0.66, 0.62, 0.80)
		p.guardRough = 0.26
		p.guardMetal = 0.92
		p.gripColor = mgswRGB(0.14, 0.16, 0.30)
		p.gripRough = 0.74
		p.pommelColor = mgswRGB(0.36, 0.82, 0.96)
		p.pommelRough = 0.14
		p.pommelMetal = 0.35
		p.runeColor = mgswRGB(0.26, 0.90, 1.00)
		p.emissiveGain = 2.8
	}

	if preset == "runeblade" && finish == "steel" {
		p.pommelColor = mgswRGB(0.36, 0.78, 0.96)
		p.pommelRough = 0.14
		p.pommelMetal = 0.30
	}
	if preset == "colossal" && finish == "steel" {
		p.bladeColor = mgswRGB(0.44, 0.45, 0.48)
		p.bladeRough = 0.46
		p.guardColor = mgswRGB(0.30, 0.31, 0.34)
		p.guardRough = 0.52
	}
	return p
}

func mgswBuild(opts mgswOptions) (*scenemodel.Built, mgswReport, error) {
	if !mgswValidPreset(opts.preset) {
		return nil, mgswReport{}, fmt.Errorf("gen mesh greatsword: unsupported style %q", opts.preset)
	}
	if !mgswValidFinish(opts.finish) {
		return nil, mgswReport{}, fmt.Errorf("gen mesh greatsword: unsupported finish %q", opts.finish)
	}
	if !mgswIsFinite(opts.scale) || opts.scale <= 0 {
		return nil, mgswReport{}, fmt.Errorf("gen mesh greatsword: scale must be finite and > 0, got %v", opts.scale)
	}
	if !mgswIsFinite(opts.bladeLen) || opts.bladeLen < 0 {
		return nil, mgswReport{}, fmt.Errorf("gen mesh greatsword: blade-len must be finite and >= 0, got %v", opts.bladeLen)
	}

	bladeLen := opts.bladeLen
	if bladeLen == 0 {
		bladeLen = mgswDefaultBladeLen(opts.preset)
	}

	b := mgswNewBuckets()
	rng := mgswNewRNG(opts.seed)
	emitGlow := opts.glow || opts.preset == "runeblade" || opts.finish == "arcane"

	switch opts.preset {
	case "claymore":
		mgswBuildClaymore(b, rng, bladeLen, opts.fuller, emitGlow)
	case "zweihander":
		mgswBuildZweihander(b, rng, bladeLen, opts.fuller, emitGlow)
	case "colossal":
		mgswBuildColossal(b, rng, bladeLen, opts.fuller, emitGlow)
	case "flamberge":
		mgswBuildFlamberge(b, rng, bladeLen, opts.fuller, emitGlow)
	case "runeblade":
		mgswBuildRuneblade(b, rng, bladeLen, opts.fuller, emitGlow)
	case "pedestal":
		mgswBuildPedestal(b, rng, bladeLen, opts.fuller, emitGlow)
	}

	// Apply uniform scale.
	if opts.scale != 1.0 {
		sc := opts.scale
		for _, sub := range b.all() {
			sub.transform(func(p, n mgswVec3) (mgswVec3, mgswVec3) {
				return mgswMul(p, sc), n
			})
		}
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-12 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= float32(minY)
			}
		}
	}

	pal := mgswBuildPalette(opts.finish, opts.preset)

	type mgswPartSpec struct {
		sub *mgswSubmesh
		mat scenemodel.Material
	}
	specs := []mgswPartSpec{
		{
			sub: b.blade,
			mat: scenemodel.Material{
				Name:      "greatsword_blade",
				BaseColor: math3d.Vec4{X: float32(pal.bladeColor[0]), Y: float32(pal.bladeColor[1]), Z: float32(pal.bladeColor[2]), W: 1},
				Roughness: pal.bladeRough,
				Metallic:  pal.bladeMetal,
			},
		},
		{
			sub: b.fuller,
			mat: scenemodel.Material{
				Name:      "greatsword_fuller",
				BaseColor: math3d.Vec4{X: float32(pal.fullerColor[0]), Y: float32(pal.fullerColor[1]), Z: float32(pal.fullerColor[2]), W: 1},
				Roughness: pal.fullerRough,
				Metallic:  pal.fullerMetal,
			},
		},
		{
			sub: b.guard,
			mat: scenemodel.Material{
				Name:      "greatsword_guard",
				BaseColor: math3d.Vec4{X: float32(pal.guardColor[0]), Y: float32(pal.guardColor[1]), Z: float32(pal.guardColor[2]), W: 1},
				Roughness: pal.guardRough,
				Metallic:  pal.guardMetal,
			},
		},
		{
			sub: b.grip,
			mat: scenemodel.Material{
				Name:      "greatsword_grip",
				BaseColor: math3d.Vec4{X: float32(pal.gripColor[0]), Y: float32(pal.gripColor[1]), Z: float32(pal.gripColor[2]), W: 1},
				Roughness: pal.gripRough,
				Metallic:  pal.gripMetal,
			},
		},
		{
			sub: b.pommel,
			mat: scenemodel.Material{
				Name:      "greatsword_pommel",
				BaseColor: math3d.Vec4{X: float32(pal.pommelColor[0]), Y: float32(pal.pommelColor[1]), Z: float32(pal.pommelColor[2]), W: 1},
				Roughness: pal.pommelRough,
				Metallic:  pal.pommelMetal,
			},
		},
		{
			sub: b.runeGlow,
			mat: scenemodel.Material{
				Name:      "greatsword_rune",
				BaseColor: math3d.Vec4{X: float32(pal.runeColor[0]), Y: float32(pal.runeColor[1]), Z: float32(pal.runeColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.runeColor[0]) * pal.emissiveGain,
					Y: float32(pal.runeColor[1]) * pal.emissiveGain,
					Z: float32(pal.runeColor[2]) * pal.emissiveGain,
				},
				Roughness: 0.16,
				Metallic:  0.10,
			},
		},
		{
			sub: b.pedestal,
			mat: scenemodel.Material{
				Name:      "greatsword_pedestal",
				BaseColor: math3d.Vec4{X: float32(pal.pedestalColor[0]), Y: float32(pal.pedestalColor[1]), Z: float32(pal.pedestalColor[2]), W: 1},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: b.moss,
			mat: scenemodel.Material{
				Name:      "greatsword_moss",
				BaseColor: math3d.Vec4{X: float32(pal.mossColor[0]), Y: float32(pal.mossColor[1]), Z: float32(pal.mossColor[2]), W: 1},
				Roughness: 0.92,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("greatsword")
	if err := root.AddChild(node); err != nil {
		return nil, mgswReport{}, fmt.Errorf("gen mesh greatsword: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"greatsword": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "greatsword",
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

	rep := mgswReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		BladeLen:  bladeLen * opts.scale,
		Fuller:    opts.fuller,
		Glow:      emitGlow,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgswCleanVec3(bMin),
		BoundsMax: mgswCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgswWriteGLB(outPath string, opts mgswOptions) (mgswReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgswReport{}, errors.New("gen mesh greatsword: output path is required")
	}
	built, rep, err := mgswBuild(opts)
	if err != nil {
		return mgswReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgswReport{}, fmt.Errorf("gen mesh greatsword: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgswReport{}, fmt.Errorf("gen mesh greatsword: mkdir: %w", err)
	}
	if err := mgswWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgswReport{}, fmt.Errorf("gen mesh greatsword: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mgswBuildClaymore builds a Scottish Highland two-handed claymore with a
// V-slanted crossguard ending in open quatrefoil terminals, long waisted
// leather grip, and heavy spherical steel pommel.
func mgswBuildClaymore(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	pommelH := 0.088
	gripH := 0.36
	guardY := pommelH + gripH
	bladeBaseY := guardY + 0.030

	// Spherical wheel-ball pommel + peen block at y=0.
	mgswAddLathe(b.pommel, 16, []mgswProfilePt{
		{0.000, 0.008},
		{0.010, 0.014},
		{0.016, 0.028},
		{0.032, 0.042},
		{0.048, 0.044},
		{0.064, 0.038},
		{0.078, 0.024},
		{pommelH, 0.018},
	})
	// Pommel collar ferrule.
	mgswAddCylinderY(b.guard, pommelH-0.004, pommelH+0.014, 0.021, 0.019, 14, true, true)

	// Long waisted leather two-hand grip with cord risers.
	mgswAddStitchedGrip(b.grip, b.guard, pommelH+0.012, guardY-0.012, 0.019, 0.015, 0.021, 14, 7)

	// Guard center block + langets extending up onto the blade base.
	mgswAddBox(b.guard, mgswV(0, guardY+0.008, 0), mgswV(0.064, 0.034, 0.032))
	for _, signZ := range []float64{-1, 1} {
		mgswAddLanget(b.guard, guardY+0.020, 0.095, 0.016, 0.015*signZ, signZ)
	}

	// Iconic V-slanted forward-angled crossguard arms with quatrefoil terminals.
	armSpan := 0.21
	armRise := 0.085
	for _, side := range []float64{-1, 1} {
		armPts := []mgswVec3{
			mgswV(side*0.024, guardY+0.008, 0),
			mgswV(side*0.080, guardY+0.026, 0),
			mgswV(side*0.145, guardY+0.056, 0),
			mgswV(side*armSpan, guardY+armRise, 0),
		}
		mgswAddTube(b.guard, armPts, []float64{0.013, 0.011, 0.0095, 0.0085}, 8, true)

		// Quatrefoil 4-lobed ring cluster at the tip of each guard arm.
		tip := mgswV(side*(armSpan+0.018), guardY+armRise+0.010, 0)
		lobeOff := 0.016
		lobeR := 0.011
		lobeOffsets := []mgswVec3{
			mgswV(lobeOff, 0, 0),
			mgswV(-lobeOff, 0, 0),
			mgswV(0, lobeOff, 0),
			mgswV(0, -lobeOff, 0),
		}
		for _, off := range lobeOffsets {
			mgswAddTorusZ(b.guard, mgswAdd(tip, off), lobeR, 0.0038, 10, 6)
		}
		mgswAddSphere(b.guard, tip, 0.009, 8, 6)
	}

	// Broad double-edged Highland claymore blade.
	spec := mgswBladeSpec{
		baseY:        bladeBaseY,
		length:       bladeLen,
		baseHalfW:    0.042,
		tipStartFrac: 0.84,
		baseHalfT:    0.011,
		tipHalfT:     0.0025,
		fuller:       fuller,
		fullerEnd:    0.66,
		fullerHalfW:  0.013,
		fullerDepth:  0.0042,
		rings:        28,
	}
	mgswAddBlade(b.blade, b.fuller, spec, rng)

	if glow {
		mgswAddRuneInlays(b.runeGlow, bladeBaseY+0.08, bladeBaseY+bladeLen*0.62, 0.0115, 0.0072, 7, rng)
	}
}

// mgswBuildZweihander builds a Landsknecht Renaissance zweihander with a
// leather-wrapped ricasso, dual parrying hooks (parierstange), wide S-guard
// with twin side rings, and faceted pear pommel.
func mgswBuildZweihander(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	pommelH := 0.095
	gripH := 0.42
	guardY := pommelH + gripH
	ricassoLen := math.Min(0.24, bladeLen*0.18)
	bladeBaseY := guardY + 0.026

	// Faceted pear / scent-stopper pommel with finial button.
	mgswAddLathe(b.pommel, 10, []mgswProfilePt{
		{0.000, 0.007},
		{0.012, 0.015},
		{0.022, 0.012},
		{0.042, 0.036},
		{0.062, 0.038},
		{0.080, 0.024},
		{pommelH, 0.017},
	})
	mgswAddCylinderY(b.guard, pommelH-0.004, pommelH+0.014, 0.020, 0.018, 12, true, true)

	// Long two-handed ribbed leather grip with central waist riser.
	mgswAddStitchedGrip(b.grip, b.guard, pommelH+0.012, guardY-0.012, 0.019, 0.015, 0.022, 14, 9)

	// Wide sweeping S-curved crossguard.
	mgswAddBox(b.guard, mgswV(0, guardY+0.006, 0), mgswV(0.068, 0.030, 0.034))
	for _, side := range []float64{-1, 1} {
		sPts := []mgswVec3{
			mgswV(side*0.025, guardY+0.006, 0),
			mgswV(side*0.110, guardY+0.014, side*0.018),
			mgswV(side*0.200, guardY+0.002, side*0.032),
			mgswV(side*0.265, guardY-0.018, side*0.016),
			mgswV(side*0.290, guardY-0.004, 0),
		}
		mgswAddTube(b.guard, sPts, []float64{0.012, 0.010, 0.009, 0.0085, 0.011}, 8, true)
	}

	// Twin forged side rings (port rings) on +Z and -Z.
	for _, signZ := range []float64{-1, 1} {
		mgswAddSideRing(b.guard, mgswV(0, guardY+0.006, signZ*0.016), 0.085, 0.052*signZ, 0.0065, 16)
	}

	// Leather-wrapped ricasso section above the main crossguard.
	ricassoTop := bladeBaseY + ricassoLen
	mgswAddBox(b.blade, mgswV(0, bladeBaseY+ricassoLen*0.5, 0), mgswV(0.052, ricassoLen, 0.018))
	mgswAddBox(b.grip, mgswV(0, bladeBaseY+ricassoLen*0.46, 0), mgswV(0.058, ricassoLen*0.76, 0.024))
	for i := 0; i < 4; i++ {
		t := 0.16 + float64(i)*0.20
		ry := bladeBaseY + ricassoLen*t
		mgswAddBox(b.guard, mgswV(0, ry, 0), mgswV(0.061, 0.008, 0.026))
	}

	// Dual curved parrying hooks (parierstange / flukes) at the top of the ricasso.
	for _, side := range []float64{-1, 1} {
		hookPts := []mgswVec3{
			mgswV(side*0.026, ricassoTop-0.012, 0),
			mgswV(side*0.068, ricassoTop+0.016, 0),
			mgswV(side*0.102, ricassoTop+0.058, 0),
			mgswV(side*0.112, ricassoTop+0.095, 0),
		}
		mgswAddTube(b.guard, hookPts, []float64{0.010, 0.0085, 0.006, 0.0025}, 8, true)
	}

	// Slender tapering main blade above the ricasso.
	mainBladeLen := math.Max(0.45, bladeLen-ricassoLen)
	spec := mgswBladeSpec{
		baseY:        ricassoTop,
		length:       mainBladeLen,
		baseHalfW:    0.036,
		tipStartFrac: 0.85,
		baseHalfT:    0.010,
		tipHalfT:     0.0022,
		fuller:       fuller,
		fullerEnd:    0.58,
		fullerHalfW:  0.010,
		fullerDepth:  0.0038,
		rings:        28,
	}
	mgswAddBlade(b.blade, b.fuller, spec, rng)

	if glow {
		mgswAddRuneInlays(b.runeGlow, ricassoTop+0.06, ricassoTop+mainBladeLen*0.56, 0.0102, 0.0065, 7, rng)
	}
}

// mgswBuildColossal builds a massive slab-iron soulslike ultra-greatsword with
// beveled butcher edge, notched fuller, heavy iron crossblock, and chain-wrapped hilt.
func mgswBuildColossal(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	pommelH := 0.115
	gripH := 0.44
	guardY := pommelH + gripH
	bladeBaseY := guardY + 0.052

	// Heavy hexagonal counterweight slab pommel with iron ring loop.
	mgswAddCylinderY(b.pommel, 0.024, pommelH, 0.048, 0.038, 6, true, true)
	mgswAddTorusZ(b.guard, mgswV(0, 0.018, 0), 0.016, 0.005, 12, 6)

	// Thick leather hilt core wrapped with interlocking metallic chain bands.
	mgswAddCylinderY(b.grip, pommelH, guardY-0.016, 0.024, 0.026, 12, true, true)
	chainRings := 10
	for i := 0; i < chainRings; i++ {
		t := (float64(i) + 0.5) / float64(chainRings)
		cy := pommelH + 0.025 + t*(gripH-0.065)
		tilt := 0.18
		if i%2 == 1 {
			tilt = -0.18
		}
		mgswAddTiltedRingY(b.guard, mgswV(0, cy, 0), 0.029, 0.0055, tilt, 12, 6)
	}

	// Brutalist heavy iron crossblock with bolted collar plates and stubby lugs.
	mgswAddBox(b.guard, mgswV(0, guardY+0.016, 0), mgswV(0.30, 0.066, 0.072))
	mgswAddBox(b.guard, mgswV(0, guardY+0.056, 0), mgswV(0.24, 0.028, 0.058))
	for _, side := range []float64{-1, 1} {
		mgswAddBox(b.guard, mgswV(side*0.165, guardY+0.010, 0), mgswV(0.046, 0.088, 0.062))
		// Rivet bolts on front and back of crossblock.
		for _, signZ := range []float64{-1, 1} {
			mgswAddSphere(b.pommel, mgswV(side*0.095, guardY+0.016, signZ*0.038), 0.010, 8, 6)
		}
	}

	// Massive slab-iron ultra-greatsword blade with beveled butcher edge & battle notches.
	spec := mgswBladeSpec{
		baseY:        bladeBaseY,
		length:       bladeLen,
		baseHalfW:    0.118,
		tipStartFrac: 0.78,
		baseHalfT:    0.024,
		tipHalfT:     0.005,
		fuller:       fuller,
		fullerEnd:    0.72,
		fullerHalfW:  0.036,
		fullerDepth:  0.009,
		slabStyle:    true,
		notches:      3,
		rings:        32,
	}
	mgswAddBlade(b.blade, b.fuller, spec, rng)

	if glow {
		mgswAddRuneInlays(b.runeGlow, bladeBaseY+0.12, bladeBaseY+bladeLen*0.68, 0.024, 0.015, 8, rng)
	}
}

// mgswBuildFlamberge builds a wavy undulating flame-bladed greatsword with
// ornate swept side rings and fluted leather grip.
func mgswBuildFlamberge(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	pommelH := 0.090
	gripH := 0.38
	guardY := pommelH + gripH
	bladeBaseY := guardY + 0.028

	// Faceted teardrop pommel.
	mgswAddLathe(b.pommel, 12, []mgswProfilePt{
		{0.000, 0.006},
		{0.015, 0.016},
		{0.038, 0.035},
		{0.060, 0.034},
		{0.078, 0.022},
		{pommelH, 0.016},
	})
	mgswAddCylinderY(b.guard, pommelH-0.004, pommelH+0.014, 0.020, 0.018, 12, true, true)

	// Fluted leather grip with metallic ferrules.
	mgswAddStitchedGrip(b.grip, b.guard, pommelH+0.012, guardY-0.012, 0.019, 0.015, 0.021, 14, 8)

	// Ornate swept crossguard arms curving gracefully upward then curling outward.
	mgswAddBox(b.guard, mgswV(0, guardY+0.008, 0), mgswV(0.066, 0.030, 0.032))
	for _, side := range []float64{-1, 1} {
		pts := []mgswVec3{
			mgswV(side*0.026, guardY+0.008, 0),
			mgswV(side*0.105, guardY+0.022, side*0.010),
			mgswV(side*0.185, guardY+0.048, 0),
			mgswV(side*0.240, guardY+0.032, -side*0.012),
			mgswV(side*0.258, guardY+0.010, 0),
		}
		mgswAddTube(b.guard, pts, []float64{0.012, 0.010, 0.0085, 0.0075, 0.010}, 8, true)
	}
	// Double scrolled swept side rings on +Z and -Z.
	for _, signZ := range []float64{-1, 1} {
		mgswAddSideRing(b.guard, mgswV(0, guardY+0.010, signZ*0.015), 0.095, 0.056*signZ, 0.0062, 18)
		mgswAddSideRing(b.guard, mgswV(0, guardY+0.030, signZ*0.012), 0.058, 0.034*signZ, 0.0048, 14)
	}

	// Small scrolled parrying lugs above the short ricasso.
	lugY := bladeBaseY + 0.10
	for _, side := range []float64{-1, 1} {
		lugPts := []mgswVec3{
			mgswV(side*0.032, lugY, 0),
			mgswV(side*0.062, lugY+0.020, 0),
			mgswV(side*0.072, lugY+0.046, 0),
		}
		mgswAddTube(b.guard, lugPts, []float64{0.008, 0.006, 0.003}, 8, true)
	}

	// Undulating flame-bladed flamberge blade.
	spec := mgswBladeSpec{
		baseY:        bladeBaseY,
		length:       bladeLen,
		baseHalfW:    0.040,
		tipStartFrac: 0.84,
		baseHalfT:    0.0105,
		tipHalfT:     0.0022,
		fuller:       fuller,
		fullerEnd:    0.62,
		fullerHalfW:  0.011,
		fullerDepth:  0.0040,
		waveAmp:      0.0115,
		waveCycles:   7.0,
		rings:        48,
	}
	mgswAddBlade(b.blade, b.fuller, spec, rng)

	if glow {
		mgswAddRuneInlays(b.runeGlow, bladeBaseY+0.12, bladeBaseY+bladeLen*0.60, 0.0108, 0.0068, 8, rng)
	}
}

// mgswBuildRuneblade builds a fantasy paladin/frost greatsword with glowing
// rune fuller inlays, winged crossguard, and faceted crystal pommel.
func mgswBuildRuneblade(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	pommelH := 0.105
	gripH := 0.36
	guardY := pommelH + gripH
	bladeBaseY := guardY + 0.040

	// Faceted crystal pommel cradled in a four-prong metal setting.
	mgswAddLathe(b.pommel, 6, []mgswProfilePt{
		{0.000, 0.004},
		{0.028, 0.034},
		{0.062, 0.036},
		{0.090, 0.020},
		{pommelH, 0.016},
	})
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		prong := []mgswVec3{
			mgswV(ca*0.022, pommelH+0.004, sa*0.022),
			mgswV(ca*0.038, 0.062, sa*0.038),
			mgswV(ca*0.030, 0.026, sa*0.030),
		}
		mgswAddTube(b.guard, prong, []float64{0.006, 0.0055, 0.0035}, 6, true)
	}
	if glow {
		mgswAddOctahedron(b.runeGlow, mgswV(0, 0.045, 0), 0.022, 0.034, 0.022)
	}

	// Contoured leather grip with spiral metallic bands.
	mgswAddStitchedGrip(b.grip, b.guard, pommelH+0.006, guardY-0.014, 0.020, 0.016, 0.023, 14, 7)

	// Winged crossguard: central crest medallion + layered swept wing feathers.
	mgswAddBox(b.guard, mgswV(0, guardY+0.016, 0), mgswV(0.084, 0.050, 0.040))
	if glow {
		for _, signZ := range []float64{-1, 1} {
			mgswAddOctahedron(b.runeGlow, mgswV(0, guardY+0.016, signZ*0.022), 0.016, 0.022, 0.010)
		}
	}
	for _, side := range []float64{-1, 1} {
		// Upper primary wing feather.
		w1 := []mgswVec3{
			mgswV(side*0.034, guardY+0.024, 0),
			mgswV(side*0.115, guardY+0.046, 0),
			mgswV(side*0.195, guardY+0.095, 0),
			mgswV(side*0.255, guardY+0.135, 0),
		}
		mgswAddTube(b.guard, w1, []float64{0.016, 0.013, 0.009, 0.003}, 6, true)
		// Mid secondary feather.
		w2 := []mgswVec3{
			mgswV(side*0.036, guardY+0.012, 0),
			mgswV(side*0.105, guardY+0.022, 0),
			mgswV(side*0.175, guardY+0.052, 0),
			mgswV(side*0.220, guardY+0.078, 0),
		}
		mgswAddTube(b.guard, w2, []float64{0.013, 0.010, 0.007, 0.0025}, 6, true)
		// Lower tertiary feather.
		w3 := []mgswVec3{
			mgswV(side*0.036, guardY+0.000, 0),
			mgswV(side*0.092, guardY-0.006, 0),
			mgswV(side*0.150, guardY+0.014, 0),
		}
		mgswAddTube(b.guard, w3, []float64{0.010, 0.008, 0.003}, 6, true)
	}

	// Broad paladin/frost greatsword blade with recessed rune channel.
	spec := mgswBladeSpec{
		baseY:        bladeBaseY,
		length:       bladeLen,
		baseHalfW:    0.056,
		tipStartFrac: 0.80,
		baseHalfT:    0.0135,
		tipHalfT:     0.003,
		fuller:       fuller,
		fullerEnd:    0.72,
		fullerHalfW:  0.018,
		fullerDepth:  0.0055,
		rings:        30,
	}
	mgswAddBlade(b.blade, b.fuller, spec, rng)

	// Glowing rune fuller inlays & edge veins.
	if glow {
		mgswAddRuneInlays(b.runeGlow, bladeBaseY+0.09, bladeBaseY+bladeLen*0.70, 0.014, 0.010, 9, rng)
		// Twin frost/arcane spine veins flanking the fuller.
		for _, side := range []float64{-1, 1} {
			for _, signZ := range []float64{-1, 1} {
				v0 := mgswV(side*0.024, bladeBaseY+0.08, signZ*0.0105)
				v1 := mgswV(side*0.019, bladeBaseY+bladeLen*0.58, signZ*0.0075)
				mgswAddTube(b.runeGlow, []mgswVec3{v0, v1}, []float64{0.0024, 0.0014}, 5, true)
			}
		}
	}
}

// mgswBuildPedestal builds a hero greatsword thrust upright (blade-first) into
// a carved mossy stone altar pedestal grounded at y = 0.
func mgswBuildPedestal(b *mgswBuckets, rng *mgswRNG, bladeLen float64, fuller, glow bool) {
	// First build a noble hero greatsword upright in local coordinates, then
	// invert it (point down) and embed its blade into the carved stone altar.
	mgswBuildClaymore(b, rng, bladeLen, fuller, glow)

	// Determine sword height before inverting.
	maxY := 0.0
	for _, sub := range b.swordParts() {
		for _, v := range sub.positions {
			if float64(v.Y) > maxY {
				maxY = float64(v.Y)
			}
		}
	}

	// Invert sword (rotate 180 deg around Z) + slight heroic cant from seed,
	// embedding roughly 42% of the blade into the stone pedestal.
	pedestalTopY := 0.62
	embedDepth := bladeLen * 0.42
	cantAngle := (rng.float64()*2.0 - 1.0) * 0.055 // +/- ~3.1 deg
	ca, sa := math.Cos(cantAngle), math.Sin(cantAngle)

	for _, sub := range b.swordParts() {
		sub.transform(func(p, n mgswVec3) (mgswVec3, mgswVec3) {
			// Flip upside down: tip (maxY) goes to 0, pommel (0) goes to maxY.
			ip := mgswV(-p.x, maxY-p.y, p.z)
			in := mgswV(-n.x, -n.y, n.z)
			// Apply subtle heroic cant around Z at the stone entry point.
			rp := mgswV(ip.x*ca-ip.y*sa, ip.x*sa+ip.y*ca, ip.z)
			rn := mgswV(in.x*ca-in.y*sa, in.x*sa+in.y*ca, in.z)
			// Lift so blade tip sits embedded inside the stone altar.
			rp.y += pedestalTopY - embedDepth
			return rp, rn
		})
	}

	// Carved octagonal stepped stone altar pedestal grounded at y = 0.
	mgswAddCylinderY(b.pedestal, 0.00, 0.14, 0.56, 0.52, 8, true, true)
	mgswAddCylinderY(b.pedestal, 0.14, 0.26, 0.46, 0.42, 8, true, true)
	mgswAddCylinderY(b.pedestal, 0.26, 0.54, 0.36, 0.34, 8, true, true)
	mgswAddCylinderY(b.pedestal, 0.54, pedestalTopY, 0.38, 0.32, 8, true, true)

	// Raised carved plinth ribs on the 4 cardinal faces of the altar shaft.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		c := mgswV(ca*0.33, 0.40, sa*0.33)
		right := mgswV(-sa, 0, ca)
		fwd := mgswV(ca, 0, sa)
		mgswAddOrientedBox(b.pedestal, c, right, mgswV(0, 1, 0), fwd, 0.065, 0.12, 0.032)
	}

	// Scattered angular rubble stones around the pedestal base.
	for i := 0; i < 6; i++ {
		ang := float64(i)*(2.0*math.Pi/6.0) + rng.float64()*0.45
		dist := 0.48 + rng.float64()*0.18
		rx := 0.05 + rng.float64()*0.05
		ry := 0.035 + rng.float64()*0.035
		rz := 0.045 + rng.float64()*0.045
		ca, sa := math.Cos(ang), math.Sin(ang)
		mgswAddOrientedBox(b.pedestal,
			mgswV(ca*dist, ry, sa*dist),
			mgswV(-sa, 0, ca),
			mgswV(0, 1, 0),
			mgswV(ca, 0, sa),
			rx, ry, rz)
	}

	// Organic mossy stone patches draping the altar steps and top ledge.
	for i := 0; i < 7; i++ {
		ang := float64(i)*(2.0*math.Pi/7.0) + rng.float64()*0.35
		tier := i % 3
		var my, mr float64
		switch tier {
		case 0:
			my, mr = pedestalTopY+0.008, 0.22+rng.float64()*0.06
		case 1:
			my, mr = 0.265, 0.37+rng.float64()*0.04
		default:
			my, mr = 0.145, 0.46+rng.float64()*0.04
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		mgswAddOrientedBox(b.moss,
			mgswV(ca*mr, my, sa*mr),
			mgswV(-sa, 0, ca),
			mgswV(0, 1, 0),
			mgswV(ca, 0, sa),
			0.06+rng.float64()*0.04,
			0.012+rng.float64()*0.008,
			0.05+rng.float64()*0.03)
	}
}

// -----------------------------------------------------------------------------
// Procedural geometry builders
// -----------------------------------------------------------------------------

type mgswBladeSpec struct {
	baseY        float64
	length       float64
	baseHalfW    float64
	tipStartFrac float64
	baseHalfT    float64
	tipHalfT     float64
	fuller       bool
	fullerEnd    float64
	fullerHalfW  float64
	fullerDepth  float64
	waveAmp      float64
	waveCycles   float64
	slabStyle    bool
	notches      int
	rings        int
}

// mgswAddBlade lofts a double-edged greatsword blade along +Y with optional
// recessed central fuller (routed to the fuller submesh), sinusoidal flamberge
// edge waves, or massive slab-iron bevels with deterministic battle notches.
func mgswAddBlade(blade, fullerSub *mgswSubmesh, spec mgswBladeSpec, rng *mgswRNG) {
	rings := spec.rings
	if rings < 8 {
		rings = 8
	}

	// Pre-compute deterministic notch positions for colossal blades.
	type mgswNotch struct {
		t    float64
		side float64
		amp  float64
	}
	notches := make([]mgswNotch, 0, spec.notches)
	for i := 0; i < spec.notches; i++ {
		nt := 0.20 + (float64(i)+0.3+rng.float64()*0.4)/float64(spec.notches+1)*0.55
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		notches = append(notches, mgswNotch{
			t:    nt,
			side: side,
			amp:  spec.baseHalfW * (0.14 + rng.float64()*0.08),
		})
	}

	// Each ring has 8 points around the cross-section (clockwise when viewed from +Y):
	// 0: +X sharp edge
	// 1: +X fuller shoulder on +Z face
	// 2: center spine/fuller trough on +Z face
	// 3: -X fuller shoulder on +Z face
	// 4: -X sharp edge
	// 5: -X fuller shoulder on -Z face
	// 6: center spine/fuller trough on -Z face
	// 7: +X fuller shoulder on -Z face
	ringPts := make([][8]mgswVec3, rings)
	ringFuller := make([]bool, rings)

	for i := 0; i < rings; i++ {
		t := float64(i) / float64(rings) // stops just before the apex tip
		y := spec.baseY + t*spec.length

		// Width taper profile.
		var halfW float64
		if t < spec.tipStartFrac {
			u := t / spec.tipStartFrac
			if spec.slabStyle {
				halfW = spec.baseHalfW * (1.0 - 0.12*u)
			} else {
				halfW = spec.baseHalfW * (1.0 - 0.30*u)
			}
		} else {
			u := (t - spec.tipStartFrac) / (1.0 - spec.tipStartFrac)
			startW := spec.baseHalfW * 0.70
			if spec.slabStyle {
				startW = spec.baseHalfW * 0.88
			}
			halfW = startW * math.Pow(1.0-u, 0.85)
		}
		if halfW < 0.002 {
			halfW = 0.002
		}

		// Thickness taper profile.
		halfT := spec.baseHalfT*(1.0-t) + spec.tipHalfT*t

		// Left and right edge X positions (supports flamberge waves and battle notches).
		rightX := halfW
		leftX := -halfW
		if spec.waveAmp > 0 && t > 0.06 && t < 0.94 {
			env := math.Sin(math.Pi * (t - 0.06) / 0.88)
			w := spec.waveAmp * env * math.Sin(2.0*math.Pi*spec.waveCycles*t)
			rightX += w
			leftX += w
		}
		for _, n := range notches {
			d := math.Abs(t - n.t)
			if d < 0.028 {
				indent := n.amp * (1.0 - d/0.028)
				if n.side > 0 {
					rightX = math.Max(halfW*0.45, rightX-indent)
				} else {
					leftX = math.Min(-halfW*0.45, leftX+indent)
				}
			}
		}

		// Fuller channel geometry.
		inFuller := spec.fuller && t >= 0.02 && t <= spec.fullerEnd
		ringFuller[i] = inFuller

		shoulderX := halfW * 0.34
		if spec.slabStyle {
			shoulderX = halfW * 0.56
		}
		if inFuller {
			fScale := 1.0 - 0.35*(t/math.Max(spec.fullerEnd, 0.01))
			shoulderX = math.Min(halfW*0.62, spec.fullerHalfW*fScale)
		}

		shoulderZ := halfT
		centerZ := halfT * 1.08
		if spec.slabStyle {
			centerZ = halfT
		}
		if inFuller {
			// Smoothly ramp fuller depth in and out near its ends.
			depth := spec.fullerDepth
			if t < 0.07 {
				depth *= (t - 0.02) / 0.05
			} else if t > spec.fullerEnd-0.07 {
				depth *= (spec.fullerEnd - t) / 0.07
			}
			if depth < 0 {
				depth = 0
			}
			centerZ = math.Max(0.0015, halfT-depth)
		}

		ringPts[i] = [8]mgswVec3{
			mgswV(rightX, y, 0),
			mgswV(shoulderX, y, shoulderZ),
			mgswV(0, y, centerZ),
			mgswV(-shoulderX, y, shoulderZ),
			mgswV(leftX, y, 0),
			mgswV(-shoulderX, y, -shoulderZ),
			mgswV(0, y, -centerZ),
			mgswV(shoulderX, y, -shoulderZ),
		}
	}

	// Stitch consecutive rings.
	for i := 0; i < rings-1; i++ {
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)
		useFuller := ringFuller[i] && ringFuller[i+1]
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			target := blade
			// Faces 1..2, 2..3 (front fuller) and 5..6, 6..7 (back fuller) go to fullerSub.
			if useFuller && (k == 1 || k == 2 || k == 5 || k == 6) {
				target = fullerSub
			}
			u0 := float64(k) / 8.0
			u1 := float64(k+1) / 8.0
			// The ring turns from +X to +Z, clockwise seen from +Y, so its faces start at kn to face outwards.
			target.addQuad(ringPts[i][kn], ringPts[i][k], ringPts[i+1][k], ringPts[i+1][kn], u1, v0, u0, v1)
		}
	}

	// Cap bottom of blade (facing -Y).
	baseCenter := mgswV(0, spec.baseY, 0)
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		blade.addTri(baseCenter, ringPts[0][k], ringPts[0][kn], 0.5, 0.5, 0, 0, 1, 0)
	}

	// Sharp apex tip at y = baseY + length.
	tip := mgswV(0, spec.baseY+spec.length, 0)
	last := ringPts[rings-1]
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		blade.addTri(last[kn], last[k], tip, float64(k+1)/8.0, 0.95, float64(k)/8.0, 0.95, 0.5, 1.0)
	}
}

func mgswAddStitchedGrip(grip, metal *mgswSubmesh, y0, y1, rBot, rMid, rTop float64, segs, risers int) {
	// Waisted leather handle via lathe profile.
	steps := 16
	prof := make([]mgswProfilePt, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := y0 + t*(y1-y0)
		// Smooth waisted taper (narrower at waist, wider near guard & pommel).
		r := (1-t)*(1-t)*rBot + 2*(1-t)*t*rMid + t*t*rTop
		// Subtle leather-wrap cord ridges.
		ridge := 0.0012 * math.Sin(float64(risers)*2.0*math.Pi*t)
		prof[i] = mgswProfilePt{y: y, r: r + ridge}
	}
	mgswAddLathe(grip, segs, prof)

	// Central metallic grip riser ring + top/bottom ferrules.
	midY := 0.5 * (y0 + y1)
	mgswAddCylinderY(metal, midY-0.009, midY+0.009, rMid+0.0045, rMid+0.0045, segs, true, true)
	mgswAddCylinderY(metal, y1-0.012, y1+0.004, rTop+0.003, rTop+0.004, segs, true, true)
}

func mgswAddLanget(s *mgswSubmesh, y0, length, halfW, zPos, signZ float64) {
	thick := 0.005 * signZ
	p0 := mgswV(-halfW, y0, zPos)
	p1 := mgswV(halfW, y0, zPos)
	p2 := mgswV(0, y0+length, zPos)
	q0 := mgswV(-halfW, y0, zPos+thick)
	q1 := mgswV(halfW, y0, zPos+thick)
	q2 := mgswV(0, y0+length, zPos+thick)
	if signZ > 0 {
		s.addTri(q0, q1, q2, 0, 0, 1, 0, 0.5, 1)
		s.addTri(p1, p0, p2, 1, 0, 0, 0, 0.5, 1)
		s.addQuad(p0, q0, q2, p2, 0, 0, 1, 1)
		s.addQuad(q1, p1, p2, q2, 0, 0, 1, 1)
	} else {
		s.addTri(q1, q0, q2, 1, 0, 0, 0, 0.5, 1)
		s.addTri(p0, p1, p2, 0, 0, 1, 0, 0.5, 1)
		s.addQuad(q0, p0, p2, q2, 0, 0, 1, 1)
		s.addQuad(p1, q1, q2, p2, 0, 0, 1, 1)
	}
}

func mgswAddRuneInlays(s *mgswSubmesh, y0, y1, zOff, halfW float64, count int, rng *mgswRNG) {
	if count <= 0 || y1 <= y0 {
		return
	}
	step := (y1 - y0) / float64(count)
	for i := 0; i < count; i++ {
		cy := y0 + (float64(i)+0.5)*step
		h := step * 0.34
		w := halfW * (0.75 + rng.float64()*0.25)
		for _, signZ := range []float64{-1, 1} {
			// Diamond glyph + horizontal rune bar on both blade faces.
			mgswAddOrientedBox(s, mgswV(0, cy, signZ*zOff), mgswV(1, 0, 0), mgswV(0, 1, 0), mgswV(0, 0, 1), w, h*0.55, 0.0022)
			if i%2 == 0 {
				mgswAddOrientedBox(s, mgswV(0, cy+h*0.75, signZ*zOff), mgswV(1, 0, 0), mgswV(0, 1, 0), mgswV(0, 0, 1), w*1.25, 0.0032, 0.0022)
			}
		}
	}
}

type mgswProfilePt struct {
	y float64
	r float64
}

func mgswAddLathe(s *mgswSubmesh, segs int, prof []mgswProfilePt) {
	if segs < 3 || len(prof) < 2 {
		return
	}
	for i := 0; i < len(prof)-1; i++ {
		p0, p1 := prof[i], prof[i+1]
		v0 := float64(i) / float64(len(prof)-1)
		v1 := float64(i+1) / float64(len(prof)-1)
		for k := 0; k < segs; k++ {
			a0 := 2.0 * math.Pi * float64(k) / float64(segs)
			a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			q0 := mgswV(p0.r*c0, p0.y, p0.r*s0)
			q1 := mgswV(p0.r*c1, p0.y, p0.r*s1)
			q2 := mgswV(p1.r*c1, p1.y, p1.r*s1)
			q3 := mgswV(p1.r*c0, p1.y, p1.r*s0)
			u0 := float64(k) / float64(segs)
			u1 := float64(k+1) / float64(segs)
			// Note: (c0,0,s0) -> (c1,0,s1) is CW from +Y, so swap q0/q1 for outward normals.
			s.addQuad(q1, q0, q3, q2, u1, v0, u0, v1)
		}
	}
	// Bottom cap.
	if prof[0].r > 1e-6 {
		c := mgswV(0, prof[0].y, 0)
		for k := 0; k < segs; k++ {
			a0 := 2.0 * math.Pi * float64(k) / float64(segs)
			a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
			p0 := mgswV(prof[0].r*math.Cos(a0), prof[0].y, prof[0].r*math.Sin(a0))
			p1 := mgswV(prof[0].r*math.Cos(a1), prof[0].y, prof[0].r*math.Sin(a1))
			s.addTri(c, p0, p1, 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	// Top cap.
	last := prof[len(prof)-1]
	if last.r > 1e-6 {
		c := mgswV(0, last.y, 0)
		for k := 0; k < segs; k++ {
			a0 := 2.0 * math.Pi * float64(k) / float64(segs)
			a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
			p0 := mgswV(last.r*math.Cos(a0), last.y, last.r*math.Sin(a0))
			p1 := mgswV(last.r*math.Cos(a1), last.y, last.r*math.Sin(a1))
			s.addTri(c, p1, p0, 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

func mgswAddCylinderY(s *mgswSubmesh, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	for k := 0; k < segs; k++ {
		a0 := 2.0 * math.Pi * float64(k) / float64(segs)
		a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := mgswV(r0*c0, y0, r0*s0)
		p1 := mgswV(r0*c1, y0, r0*s1)
		p2 := mgswV(r1*c1, y1, r1*s1)
		p3 := mgswV(r1*c0, y1, r1*s0)
		u0 := float64(k) / float64(segs)
		u1 := float64(k+1) / float64(segs)
		s.addQuad(p1, p0, p3, p2, u1, 0, u0, 1)
	}
	if capBot && r0 > 1e-6 {
		c := mgswV(0, y0, 0)
		for k := 0; k < segs; k++ {
			a0 := 2.0 * math.Pi * float64(k) / float64(segs)
			a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
			p0 := mgswV(r0*math.Cos(a0), y0, r0*math.Sin(a0))
			p1 := mgswV(r0*math.Cos(a1), y0, r0*math.Sin(a1))
			s.addTri(c, p0, p1, 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capTop && r1 > 1e-6 {
		c := mgswV(0, y1, 0)
		for k := 0; k < segs; k++ {
			a0 := 2.0 * math.Pi * float64(k) / float64(segs)
			a1 := 2.0 * math.Pi * float64(k+1) / float64(segs)
			p0 := mgswV(r1*math.Cos(a0), y1, r1*math.Sin(a0))
			p1 := mgswV(r1*math.Cos(a1), y1, r1*math.Sin(a1))
			s.addTri(c, p1, p0, 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

func mgswAddBox(s *mgswSubmesh, center, size mgswVec3) {
	mgswAddOrientedBox(s, center, mgswV(1, 0, 0), mgswV(0, 1, 0), mgswV(0, 0, 1), size.x*0.5, size.y*0.5, size.z*0.5)
}

func mgswAddOrientedBox(s *mgswSubmesh, c, rx, ry, rz mgswVec3, hx, hy, hz float64) {
	vx := mgswMul(rx, hx)
	vy := mgswMul(ry, hy)
	vz := mgswMul(rz, hz)

	p := [8]mgswVec3{
		mgswAdd(mgswAdd(mgswSub(c, vx), mgswMul(vy, -1)), mgswMul(vz, -1)), // 0: -x,-y,-z
		mgswAdd(mgswAdd(mgswAdd(c, vx), mgswMul(vy, -1)), mgswMul(vz, -1)), // 1: +x,-y,-z
		mgswAdd(mgswAdd(mgswAdd(c, vx), vy), mgswMul(vz, -1)),              // 2: +x,+y,-z
		mgswAdd(mgswAdd(mgswSub(c, vx), vy), mgswMul(vz, -1)),              // 3: -x,+y,-z
		mgswAdd(mgswAdd(mgswSub(c, vx), mgswMul(vy, -1)), vz),              // 4: -x,-y,+z
		mgswAdd(mgswAdd(mgswAdd(c, vx), mgswMul(vy, -1)), vz),              // 5: +x,-y,+z
		mgswAdd(mgswAdd(mgswAdd(c, vx), vy), vz),                           // 6: +x,+y,+z
		mgswAdd(mgswAdd(mgswSub(c, vx), vy), vz),                           // 7: -x,+y,+z
	}

	s.addQuad(p[4], p[5], p[6], p[7], 0, 0, 1, 1) // +Z
	s.addQuad(p[1], p[0], p[3], p[2], 0, 0, 1, 1) // -Z
	s.addQuad(p[5], p[1], p[2], p[6], 0, 0, 1, 1) // +X
	s.addQuad(p[0], p[4], p[7], p[3], 0, 0, 1, 1) // -X
	s.addQuad(p[7], p[6], p[2], p[3], 0, 0, 1, 1) // +Y
	s.addQuad(p[0], p[1], p[5], p[4], 0, 0, 1, 1) // -Y
}

func mgswAddSphere(s *mgswSubmesh, c mgswVec3, r float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	prof := make([]mgswProfilePt, rings+1)
	for i := 0; i <= rings; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(rings)
		prof[i] = mgswProfilePt{
			y: r * math.Sin(phi),
			r: math.Max(1e-4, r*math.Cos(phi)), // a pole wide enough for its cap to have an area
		}
	}
	tmp := &mgswSubmesh{}
	mgswAddLathe(tmp, segs, prof)
	for i := range tmp.positions {
		tmp.positions[i].X += float32(c.x)
		tmp.positions[i].Y += float32(c.y)
		tmp.positions[i].Z += float32(c.z)
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, tmp.positions...)
	s.normals = append(s.normals, tmp.normals...)
	s.uvs = append(s.uvs, tmp.uvs...)
	for _, idx := range tmp.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func mgswAddOctahedron(s *mgswSubmesh, c mgswVec3, rx, ry, rz float64) {
	top := mgswV(c.x, c.y+ry, c.z)
	bot := mgswV(c.x, c.y-ry, c.z)
	eq := [4]mgswVec3{
		mgswV(c.x+rx, c.y, c.z),
		mgswV(c.x, c.y, c.z+rz),
		mgswV(c.x-rx, c.y, c.z),
		mgswV(c.x, c.y, c.z-rz),
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		s.addTri(eq[j], eq[i], top, 0, 0, 1, 0, 0.5, 1)
		s.addTri(eq[i], eq[j], bot, 0, 0, 1, 0, 0.5, 1)
	}
}

func mgswAddTube(s *mgswSubmesh, pts []mgswVec3, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	rings := make([][]mgswVec3, n)
	var prevRight mgswVec3
	for i := 0; i < n; i++ {
		var tangent mgswVec3
		switch {
		case i == 0:
			tangent = mgswNorm(mgswSub(pts[1], pts[0]))
		case i == n-1:
			tangent = mgswNorm(mgswSub(pts[n-1], pts[n-2]))
		default:
			tangent = mgswNorm(mgswSub(pts[i+1], pts[i-1]))
		}
		var right mgswVec3
		if i == 0 {
			ref := mgswV(0, 0, 1)
			if math.Abs(mgswDot(tangent, ref)) > 0.9 {
				ref = mgswV(0, 1, 0)
			}
			right = mgswNorm(mgswCross(ref, tangent))
		} else {
			// Parallel transport to prevent twist flips.
			proj := mgswSub(prevRight, mgswMul(tangent, mgswDot(prevRight, tangent)))
			if mgswLen(proj) < 1e-6 {
				ref := mgswV(0, 0, 1)
				if math.Abs(mgswDot(tangent, ref)) > 0.9 {
					ref = mgswV(0, 1, 0)
				}
				right = mgswNorm(mgswCross(ref, tangent))
			} else {
				right = mgswNorm(proj)
			}
		}
		prevRight = right
		up := mgswNorm(mgswCross(tangent, right))

		ring := make([]mgswVec3, segs)
		r := radii[i]
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			off := mgswAdd(mgswMul(right, r*math.Cos(ang)), mgswMul(up, r*math.Sin(ang)))
			ring[k] = mgswAdd(pts[i], off)
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			u0 := float64(k) / float64(segs)
			u1 := float64(k+1) / float64(segs)
			s.addQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k], u0, v0, u1, v1)
		}
	}

	if capEnds {
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			s.addTri(pts[0], rings[0][kn], rings[0][k], 0.5, 0.5, 1, 0, 0, 0)
			s.addTri(pts[n-1], rings[n-1][k], rings[n-1][kn], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

func mgswAddTorusZ(s *mgswSubmesh, c mgswVec3, majorR, minorR float64, majSegs, minSegs int) {
	pts := make([]mgswVec3, majSegs+1)
	rads := make([]float64, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(majSegs)
		pts[i] = mgswV(c.x+majorR*math.Cos(ang), c.y+majorR*math.Sin(ang), c.z)
		rads[i] = minorR
	}
	mgswAddTube(s, pts, rads, minSegs, false)
}

func mgswAddTiltedRingY(s *mgswSubmesh, c mgswVec3, majorR, minorR, tiltZ float64, majSegs, minSegs int) {
	pts := make([]mgswVec3, majSegs+1)
	rads := make([]float64, majSegs+1)
	ct, st := math.Cos(tiltZ), math.Sin(tiltZ)
	for i := 0; i <= majSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(majSegs)
		lx := majorR * math.Cos(ang)
		lz := majorR * math.Sin(ang)
		pts[i] = mgswV(c.x+lx*ct, c.y+lx*st, c.z+lz)
		rads[i] = minorR
	}
	mgswAddTube(s, pts, rads, minSegs, false)
}

func mgswAddSideRing(s *mgswSubmesh, origin mgswVec3, halfSpanX, bulgeZ, tubeR float64, segs int) {
	pts := make([]mgswVec3, segs+1)
	rads := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		x := -halfSpanX * math.Cos(ang)
		z := bulgeZ * math.Sin(ang)
		pts[i] = mgswV(origin.x+x, origin.y, origin.z+z)
		rads[i] = tubeR
	}
	mgswAddTube(s, pts, rads, 7, true)
}

// -----------------------------------------------------------------------------
// Utilities
// -----------------------------------------------------------------------------

type mgswRNG struct {
	state uint64
}

func mgswNewRNG(seed int64) *mgswRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgswRNG{state: s}
}

func (r *mgswRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgswRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgswRGB(r, g, b float64) [3]float64 {
	return [3]float64{mgswSRGBToLinear(r), mgswSRGBToLinear(g), mgswSRGBToLinear(b)}
}

func mgswSRGBToLinear(c float64) float64 {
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

func mgswIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgswCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgswCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgswCleanZero(v[0]), mgswCleanZero(v[1]), mgswCleanZero(v[2])}
}

func mgswWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgreatsword-*.tmp")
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
