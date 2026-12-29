package meshv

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
	mvrmDefaultStyle = "chair"
	mvrmDefaultTheme = "obsidian"
	mvrmDefaultSeed  = int64(1)
	mvrmEps          = 1e-9
)

var MeshvrmachineCommand = &clikit.Command{
	Name:    "meshvrmachine",
	Summary: "Generate procedural cyberpunk neural-dive VR pod chair, omnidirectional VR treadmill rig, and 6-DOF arcade motion simulator cockpit GLBs",
	Define:  mvrmDefine,
}

type mvrmOptions struct {
	style  string
	theme  string
	width  float64
	depth  float64
	height float64
	seed   int64
}

type mvrmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Theme     string     `json:"theme"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mvrmResult struct {
	clikit.Result
	mvrmReport
}

func mvrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		theme   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mvrmDefaultStyle, "VR rig `style`: chair, treadmill, or simulator; kiln gen mesh treadmill makes gym treadmills")
	fs.StringVar(&theme, "theme", mvrmDefaultTheme, "cyberpunk color `theme`: obsidian, ivory, or arcade")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default)")
	fs.Int64Var(&seed, "seed", mvrmDefaultSeed, "deterministic PRNG `seed` for cable routing and surface detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh vrmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh vrmachine needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mvrmValidStyle(styleNorm) {
			return clikit.Usagef("-style must be chair, treadmill, or simulator, got %q", style)
		}

		themeNorm := strings.ToLower(strings.TrimSpace(theme))
		if !mvrmValidTheme(themeNorm) {
			return clikit.Usagef("-theme must be obsidian, ivory, or arcade, got %q", theme)
		}

		if !mvrmIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mvrmIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mvrmIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mvrmOptions{
			style:  styleNorm,
			theme:  themeNorm,
			width:  width,
			depth:  depth,
			height: height,
			seed:   seed,
		}

		rep, err := mvrmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvrmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshvrmachine"},
			mvrmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, theme=%s, size=%.2fx%.2fx%.2fm, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Theme, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mvrmValidStyle(s string) bool {
	switch s {
	case "chair", "treadmill", "simulator":
		return true
	default:
		return false
	}
}

func mvrmValidTheme(t string) bool {
	switch t {
	case "obsidian", "ivory", "arcade":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Vector & Submesh Primitives
// -----------------------------------------------------------------------------

type mvrmVec3 struct {
	x, y, z float64
}

func mvrmV(x, y, z float64) mvrmVec3 { return mvrmVec3{x, y, z} }
func mvrmAdd(a, b mvrmVec3) mvrmVec3 { return mvrmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mvrmSub(a, b mvrmVec3) mvrmVec3 { return mvrmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mvrmMul(a mvrmVec3, s float64) mvrmVec3 {
	return mvrmVec3{a.x * s, a.y * s, a.z * s}
}
func mvrmCross(a, b mvrmVec3) mvrmVec3 {
	return mvrmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mvrmDot(a, b mvrmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mvrmLen(a mvrmVec3) float64    { return math.Sqrt(mvrmDot(a, a)) }
func mvrmNorm(a mvrmVec3) mvrmVec3 {
	l := mvrmLen(a)
	if l <= 1e-12 {
		return mvrmVec3{0, 1, 0}
	}
	return mvrmMul(a, 1.0/l)
}

func mvrmRotX(v mvrmVec3, rad float64) mvrmVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mvrmVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mvrmRotY(v mvrmVec3, rad float64) mvrmVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mvrmVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mvrmRotZ(v mvrmVec3, rad float64) mvrmVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mvrmVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

type mvrmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mvrmSubmesh) addVertex(p, n mvrmVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mvrmSubmesh) addTri(a, b, c mvrmVec3, ua, va, ub, vb, uc, vc float64) {
	cr := mvrmCross(mvrmSub(b, a), mvrmSub(c, a))
	if mvrmLen(cr) <= 1e-12 {
		return
	}
	n := mvrmNorm(cr)
	ia := s.addVertex(a, n, ua, va)
	ib := s.addVertex(b, n, ub, vb)
	ic := s.addVertex(c, n, uc, vc)
	s.indices = append(s.indices, ia, ib, ic)
}

func (s *mvrmSubmesh) addQuad(a, b, c, d mvrmVec3, u0, v0, u1, v1 float64) {
	cr := mvrmCross(mvrmSub(b, a), mvrmSub(c, a))
	if mvrmLen(cr) <= 1e-12 {
		cr = mvrmCross(mvrmSub(c, a), mvrmSub(d, a))
	}
	if mvrmLen(cr) <= 1e-12 {
		return
	}
	n := mvrmNorm(cr)
	ia := s.addVertex(a, n, u0, v0)
	ib := s.addVertex(b, n, u1, v0)
	ic := s.addVertex(c, n, u1, v1)
	id := s.addVertex(d, n, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mvrmSubmesh) addSmoothQuad(a, b, c, d, na, nb, nc, nd mvrmVec3, u0, v0, u1, v1 float64) {
	ia := s.addVertex(a, mvrmNorm(na), u0, v0)
	ib := s.addVertex(b, mvrmNorm(nb), u1, v0)
	ic := s.addVertex(c, mvrmNorm(nc), u1, v1)
	id := s.addVertex(d, mvrmNorm(nd), u0, v1)
	s.indices = append(s.indices, ia, ic, ib, ia, id, ic)
}

func (s *mvrmSubmesh) transform(fn func(p, n mvrmVec3) (mvrmVec3, mvrmVec3)) {
	for i := range s.positions {
		p := mvrmV(float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z))
		n := mvrmV(float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z))
		np, nn := fn(p, n)
		nn = mvrmNorm(nn)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

// -----------------------------------------------------------------------------
// Material Buckets & Palettes
// -----------------------------------------------------------------------------

type mvrmBuckets struct {
	shell      *mvrmSubmesh
	chassis    *mvrmSubmesh
	metal      *mvrmSubmesh
	leather    *mvrmSubmesh
	rubber     *mvrmSubmesh
	visor      *mvrmSubmesh
	ledPrimary *mvrmSubmesh
	ledAccent  *mvrmSubmesh
}

func mvrmNewBuckets() *mvrmBuckets {
	return &mvrmBuckets{
		shell:      &mvrmSubmesh{},
		chassis:    &mvrmSubmesh{},
		metal:      &mvrmSubmesh{},
		leather:    &mvrmSubmesh{},
		rubber:     &mvrmSubmesh{},
		visor:      &mvrmSubmesh{},
		ledPrimary: &mvrmSubmesh{},
		ledAccent:  &mvrmSubmesh{},
	}
}

func (b *mvrmBuckets) all() []*mvrmSubmesh {
	return []*mvrmSubmesh{
		b.shell, b.chassis, b.metal, b.leather,
		b.rubber, b.visor, b.ledPrimary, b.ledAccent,
	}
}

type mvrmPalette struct {
	shellColor   [3]float64
	shellRough   float32
	shellMetal   float32
	chassisColor [3]float64
	chassisRough float32
	chassisMetal float32
	metalColor   [3]float64
	metalRough   float32
	metalMetal   float32
	leatherColor [3]float64
	leatherRough float32
	rubberColor  [3]float64
	visorColor   [3]float64
	ledPrimary   [3]float64
	ledAccent    [3]float64
	emissiveGain float32
}

func mvrmBuildPalette(theme string) mvrmPalette {
	p := mvrmPalette{
		shellColor:   mvrmRGB(0.11, 0.12, 0.15),
		shellRough:   0.18,
		shellMetal:   0.28,
		chassisColor: mvrmRGB(0.16, 0.17, 0.20),
		chassisRough: 0.54,
		chassisMetal: 0.22,
		metalColor:   mvrmRGB(0.72, 0.75, 0.80),
		metalRough:   0.26,
		metalMetal:   0.92,
		leatherColor: mvrmRGB(0.12, 0.12, 0.14),
		leatherRough: 0.72,
		rubberColor:  mvrmRGB(0.08, 0.08, 0.09),
		visorColor:   mvrmRGB(0.06, 0.10, 0.15),
		ledPrimary:   mvrmRGB(0.12, 0.90, 1.00),
		ledAccent:    mvrmRGB(0.95, 0.18, 0.72),
		emissiveGain: 2.4,
	}

	switch theme {
	case "ivory":
		p.shellColor = mvrmRGB(0.88, 0.90, 0.93)
		p.shellRough = 0.15
		p.shellMetal = 0.12
		p.chassisColor = mvrmRGB(0.22, 0.24, 0.28)
		p.leatherColor = mvrmRGB(0.15, 0.16, 0.20)
		p.visorColor = mvrmRGB(0.07, 0.09, 0.16)
		p.ledPrimary = mvrmRGB(0.14, 0.86, 1.00)
		p.ledAccent = mvrmRGB(0.58, 0.28, 1.00)
		p.emissiveGain = 2.2
	case "arcade":
		p.shellColor = mvrmRGB(0.15, 0.14, 0.26)
		p.shellRough = 0.20
		p.shellMetal = 0.35
		p.chassisColor = mvrmRGB(0.12, 0.12, 0.17)
		p.metalColor = mvrmRGB(0.76, 0.78, 0.84)
		p.leatherColor = mvrmRGB(0.18, 0.10, 0.16)
		p.visorColor = mvrmRGB(0.10, 0.06, 0.18)
		p.ledPrimary = mvrmRGB(0.98, 0.20, 0.68)
		p.ledAccent = mvrmRGB(0.50, 0.24, 1.00)
		p.emissiveGain = 2.6
	}
	return p
}

// -----------------------------------------------------------------------------
// Build & Export Entrypoints
// -----------------------------------------------------------------------------

func mvrmWriteGLB(outPath string, opts mvrmOptions) (mvrmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mvrmReport{}, errors.New("gen mesh vrmachine: output path is required")
	}

	built, rep, err := mvrmBuild(opts)
	if err != nil {
		return mvrmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvrmReport{}, fmt.Errorf("gen mesh vrmachine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvrmReport{}, fmt.Errorf("gen mesh vrmachine: mkdir: %w", err)
	}
	if err := mvrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvrmReport{}, fmt.Errorf("gen mesh vrmachine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mvrmBuild(opts mvrmOptions) (*scenemodel.Built, mvrmReport, error) {
	if !mvrmValidStyle(opts.style) {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: unsupported style %q", opts.style)
	}
	if !mvrmValidTheme(opts.theme) {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: unsupported theme %q", opts.theme)
	}
	if !mvrmIsFinite(opts.width) || opts.width < 0 {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: width must be finite and >= 0, got %v", opts.width)
	}
	if !mvrmIsFinite(opts.depth) || opts.depth < 0 {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: depth must be finite and >= 0, got %v", opts.depth)
	}
	if !mvrmIsFinite(opts.height) || opts.height < 0 {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: height must be finite and >= 0, got %v", opts.height)
	}

	b := mvrmNewBuckets()
	rng := mvrmNewRNG(opts.seed)

	switch opts.style {
	case "chair":
		mvrmBuildChair(b, rng)
	case "treadmill":
		mvrmBuildTreadmill(b, rng)
	case "simulator":
		mvrmBuildSimulator(b, rng)
	}

	// Compute natural bounds before applying target dimensions.
	bMin, bMax := mvrmComputeBounds(b.all())
	natW := bMax[0] - bMin[0]
	natH := bMax[1] - bMin[1]
	natD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.width > 0 && natW > mvrmEps {
		sx = opts.width / natW
	}
	if opts.height > 0 && natH > mvrmEps {
		sy = opts.height / natH
	}
	if opts.depth > 0 && natD > mvrmEps {
		sz = opts.depth / natD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for _, sub := range b.all() {
			sub.transform(func(p, n mvrmVec3) (mvrmVec3, mvrmVec3) {
				np := mvrmV(p.x*sx, p.y*sy, p.z*sz)
				nn := mvrmNorm(mvrmV(n.x*invX, n.y*invY, n.z*invZ))
				return np, nn
			})
		}
	}

	// Ground cleanly on y = 0 and center horizontally on X=0, Z=0.
	bMin, bMax = mvrmComputeBounds(b.all())
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]
	if math.Abs(cx) > 1e-12 || math.Abs(minY) > 1e-12 || math.Abs(cz) > 1e-12 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].X -= float32(cx)
				sub.positions[i].Y -= float32(minY)
				sub.positions[i].Z -= float32(cz)
			}
		}
	}

	pal := mvrmBuildPalette(opts.theme)

	type mvrmPartSpec struct {
		sub *mvrmSubmesh
		mat scenemodel.Material
	}
	specs := []mvrmPartSpec{
		{
			sub: b.shell,
			mat: scenemodel.Material{
				Name:      "vrmachine_shell",
				BaseColor: math3d.Vec4{X: float32(pal.shellColor[0]), Y: float32(pal.shellColor[1]), Z: float32(pal.shellColor[2]), W: 1},
				Roughness: pal.shellRough,
				Metallic:  pal.shellMetal,
			},
		},
		{
			sub: b.chassis,
			mat: scenemodel.Material{
				Name:      "vrmachine_chassis",
				BaseColor: math3d.Vec4{X: float32(pal.chassisColor[0]), Y: float32(pal.chassisColor[1]), Z: float32(pal.chassisColor[2]), W: 1},
				Roughness: pal.chassisRough,
				Metallic:  pal.chassisMetal,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "vrmachine_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metalColor[0]), Y: float32(pal.metalColor[1]), Z: float32(pal.metalColor[2]), W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: b.leather,
			mat: scenemodel.Material{
				Name:      "vrmachine_leather",
				BaseColor: math3d.Vec4{X: float32(pal.leatherColor[0]), Y: float32(pal.leatherColor[1]), Z: float32(pal.leatherColor[2]), W: 1},
				Roughness: pal.leatherRough,
				Metallic:  0.04,
			},
		},
		{
			sub: b.rubber,
			mat: scenemodel.Material{
				Name:      "vrmachine_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubberColor[0]), Y: float32(pal.rubberColor[1]), Z: float32(pal.rubberColor[2]), W: 1},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: b.visor,
			mat: scenemodel.Material{
				Name:      "vrmachine_visor",
				BaseColor: math3d.Vec4{X: float32(pal.visorColor[0]), Y: float32(pal.visorColor[1]), Z: float32(pal.visorColor[2]), W: 1},
				Roughness: 0.08,
				Metallic:  0.38,
			},
		},
		{
			sub: b.ledPrimary,
			mat: scenemodel.Material{
				Name:      "vrmachine_led_primary",
				BaseColor: math3d.Vec4{X: float32(pal.ledPrimary[0]), Y: float32(pal.ledPrimary[1]), Z: float32(pal.ledPrimary[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.ledPrimary[0]) * pal.emissiveGain,
					Y: float32(pal.ledPrimary[1]) * pal.emissiveGain,
					Z: float32(pal.ledPrimary[2]) * pal.emissiveGain,
				},
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: b.ledAccent,
			mat: scenemodel.Material{
				Name:      "vrmachine_led_accent",
				BaseColor: math3d.Vec4{X: float32(pal.ledAccent[0]), Y: float32(pal.ledAccent[1]), Z: float32(pal.ledAccent[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.ledAccent[0]) * pal.emissiveGain,
					Y: float32(pal.ledAccent[1]) * pal.emissiveGain,
					Z: float32(pal.ledAccent[2]) * pal.emissiveGain,
				},
				Roughness: 0.14,
				Metallic:  0.08,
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
	node := scene3d.NewNode("vrmachine")
	if err := root.AddChild(node); err != nil {
		return nil, mvrmReport{}, fmt.Errorf("gen mesh vrmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"vrmachine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "vrmachine",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax = mvrmComputeBounds(b.all())

	rep := mvrmReport{
		Style:     opts.style,
		Theme:     opts.theme,
		Width:     mvrmCleanZero(bMax[0] - bMin[0]),
		Depth:     mvrmCleanZero(bMax[2] - bMin[2]),
		Height:    mvrmCleanZero(bMax[1] - bMin[1]),
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mvrmCleanVec3(bMin),
		BoundsMax: mvrmCleanVec3(bMax),
	}
	return built, rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Neural-Dive Reclining VR Pod Chair
// -----------------------------------------------------------------------------

func mvrmBuildChair(b *mvrmBuckets, rng *mvrmRNG) {
	// 1. Circular glowing pedestal base with stabilizer feet & LED ring.
	mvrmAddLathe(b.chassis, [][2]float64{
		{0.0, 0.0},
		{0.68, 0.0},
		{0.70, 0.04},
		{0.66, 0.09},
		{0.58, 0.13},
		{0.34, 0.16},
		{0.0, 0.16},
	}, 32)
	mvrmAddLathe(b.shell, [][2]float64{
		{0.66, 0.085},
		{0.62, 0.125},
		{0.54, 0.155},
		{0.34, 0.175},
		{0.30, 0.175},
	}, 32)
	// Primary glowing LED base ring around pedestal lip.
	mvrmAddRingY(b.ledPrimary, mvrmV(0, 0.075, 0), 0.685, 0.014, 36, 8)
	// Inner accent LED ring around central column collar.
	mvrmAddRingY(b.ledAccent, mvrmV(0, 0.175, 0), 0.31, 0.011, 28, 8)

	// 6 radial stabilizer outrigger feet with rubber pads.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		dir := mvrmV(math.Cos(ang), 0, math.Sin(ang))
		pIn := mvrmV(dir.x*0.56, 0.035, dir.z*0.56)
		pOut := mvrmV(dir.x*0.74, 0.025, dir.z*0.74)
		mvrmAddStrut(b.metal, pIn, pOut, 0.032, 0.026, 8)
		mvrmAddCylinder(b.rubber, mvrmV(dir.x*0.73, 0.0, dir.z*0.73), mvrmV(dir.x*0.73, 0.022, dir.z*0.73), 0.052, 0.048, 12, true)
	}

	// Central hydraulic swivel column & rear tilt actuator.
	mvrmAddCylinder(b.metal, mvrmV(0, 0.16, -0.05), mvrmV(0, 0.48, -0.08), 0.11, 0.095, 20, true)
	mvrmAddCylinder(b.chassis, mvrmV(0, 0.16, -0.05), mvrmV(0, 0.30, -0.06), 0.14, 0.135, 20, true)
	// Twin tilt actuators supporting the cradle.
	for _, side := range []float64{-1, 1} {
		mvrmAddStrut(b.chassis, mvrmV(side*0.20, 0.16, -0.26), mvrmV(side*0.18, 0.36, -0.34), 0.034, 0.032, 10)
		mvrmAddStrut(b.metal, mvrmV(side*0.18, 0.34, -0.33), mvrmV(side*0.17, 0.56, -0.40), 0.020, 0.020, 10)
	}

	// 2. Curved egg-shell acoustic hood (C-shaped enveloping shell).
	// Sweeps along a profile from under-seat through rear spine to overhead canopy crown.
	const spineSteps = 18
	const crossSteps = 14
	spinePts := make([]mvrmVec3, spineSteps)
	spineRad := make([]float64, spineSteps)
	spineHalfAngle := make([]float64, spineSteps)
	for i := 0; i < spineSteps; i++ {
		t := float64(i) / float64(spineSteps-1) // 0 = under-seat front, 1 = overhead canopy tip
		// Parametric C-curve in YZ plane.
		ang := -0.42*math.Pi + t*1.32*math.Pi
		cy := 1.12
		cz := -0.02
		ry := 0.80
		rz := 0.72
		y := cy + ry*math.Sin(ang)
		z := cz - rz*math.Cos(ang)
		spinePts[i] = mvrmV(0, y, z)
		// Width envelope: wide around shoulders, slightly narrower at base and brow.
		wEnv := 0.54 + 0.14*math.Sin(t*math.Pi)
		spineRad[i] = wEnv
		// Wrap angle around the occupant: deeper in the middle back/shoulders.
		spineHalfAngle[i] = 0.38*math.Pi + 0.16*math.Pi*math.Sin(t*math.Pi)
	}
	mvrmAddCurvedHood(b.shell, b.chassis, spinePts, spineRad, spineHalfAngle, 0.055, crossSteps)

	// Glowing cyan/magenta side trim arcs running along the outer hood edges.
	for _, side := range []float64{-1, 1} {
		trimPts := make([]mvrmVec3, 0, spineSteps)
		trimRads := make([]float64, 0, spineSteps)
		for i := 2; i < spineSteps-1; i++ {
			t := float64(i) / float64(spineSteps-1)
			ang := -0.42*math.Pi + t*1.32*math.Pi
			c := spinePts[i]
			r := spineRad[i] + 0.028
			ha := spineHalfAngle[i]
			// Edge point near front rim of the hood.
			x := side * r * math.Sin(ha)
			inward := r * (1.0 - math.Cos(ha)) * 0.55
			ny := -math.Sin(ang)
			nz := math.Cos(ang)
			pt := mvrmV(x, c.y+ny*inward, c.z+nz*inward)
			trimPts = append(trimPts, pt)
			trimRads = append(trimRads, 0.012)
		}
		mvrmAddTube(b.ledAccent, trimPts, trimRads, 8, true)
	}

	// Acoustic inner ribs inside the hood.
	for _, idx := range []int{5, 8, 11, 14} {
		c := spinePts[idx]
		r := spineRad[idx] - 0.045
		ha := spineHalfAngle[idx] * 0.85
		ribPts := make([]mvrmVec3, 11)
		ribRads := make([]float64, 11)
		t := float64(idx) / float64(spineSteps-1)
		ang := -0.42*math.Pi + t*1.32*math.Pi
		ny := -math.Sin(ang)
		nz := math.Cos(ang)
		for k := 0; k < 11; k++ {
			u := -1.0 + 2.0*float64(k)/10.0
			phi := u * ha
			x := r * math.Sin(phi)
			d := r * (1.0 - math.Cos(phi)) * 0.50
			ribPts[k] = mvrmV(x, c.y+ny*d, c.z+nz*d)
			ribRads[k] = 0.015
		}
		mvrmAddTube(b.chassis, ribPts, ribRads, 6, true)
	}

	// 3. Padded ergonomic reclining seat (seat pan, lumbar back, bolsters, headrest, footrest).
	// Structural aluminum seat cradle rail.
	mvrmAddOrientedBox(b.metal, mvrmV(0, 0.48, 0.05), mvrmV(0.26, 0.025, 0.34), -0.18, 0, 0)
	// Seat cushion pan.
	mvrmAddOrientedBox(b.leather, mvrmV(0, 0.54, 0.08), mvrmV(0.25, 0.055, 0.28), -0.18, 0, 0)
	// Thigh roll cushion.
	mvrmAddCylinder(b.leather, mvrmV(-0.24, 0.59, 0.34), mvrmV(0.24, 0.59, 0.34), 0.055, 0.055, 14, true)
	// Side thigh bolsters.
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.27, 0.59, 0.07), mvrmV(0.055, 0.075, 0.27), -0.18, 0, side*0.18)
	}
	// Reclined backrest (tilted ~26 degrees back).
	mvrmAddOrientedBox(b.leather, mvrmV(0, 0.88, -0.27), mvrmV(0.24, 0.34, 0.06), -0.45, 0, 0)
	// Ribbed lumbar pads.
	for i := 0; i < 4; i++ {
		fi := float64(i)
		y := 0.68 + fi*0.11
		z := -0.16 - fi*0.055
		mvrmAddCylinder(b.leather, mvrmV(-0.19, y, z), mvrmV(0.19, y, z), 0.036, 0.036, 10, true)
	}
	// Side shoulder bolsters.
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.26, 0.90, -0.25), mvrmV(0.055, 0.32, 0.085), -0.45, side*0.22, 0)
	}
	// Winged neural headrest with temple pads.
	mvrmAddOrientedBox(b.leather, mvrmV(0, 1.24, -0.43), mvrmV(0.15, 0.11, 0.055), -0.30, 0, 0)
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.17, 1.24, -0.39), mvrmV(0.032, 0.095, 0.075), -0.30, side*0.38, 0)
		mvrmAddOrientedBox(b.ledPrimary, mvrmV(side*0.19, 1.24, -0.39), mvrmV(0.008, 0.06, 0.04), -0.30, side*0.38, 0)
	}

	// Extended footrest bar & twin foot pedals.
	for _, side := range []float64{-1, 1} {
		mvrmAddStrut(b.metal, mvrmV(side*0.16, 0.50, 0.32), mvrmV(side*0.18, 0.27, 0.60), 0.020, 0.018, 8)
		mvrmAddOrientedBox(b.chassis, mvrmV(side*0.18, 0.25, 0.63), mvrmV(0.075, 0.018, 0.11), 0.55, 0, 0)
		mvrmAddOrientedBox(b.rubber, mvrmV(side*0.18, 0.265, 0.635), mvrmV(0.062, 0.010, 0.095), 0.55, 0, 0)
	}
	mvrmAddCylinder(b.metal, mvrmV(-0.20, 0.27, 0.60), mvrmV(0.20, 0.27, 0.60), 0.018, 0.018, 10, true)

	// 4. Armrest haptic controllers (left & right).
	for _, side := range []float64{-1, 1} {
		// Support strut from seat cradle.
		mvrmAddStrut(b.metal, mvrmV(side*0.31, 0.48, 0.02), mvrmV(side*0.42, 0.72, 0.08), 0.024, 0.022, 10)
		// Armrest shell housing & leather pad.
		mvrmAddOrientedBox(b.shell, mvrmV(side*0.44, 0.73, 0.12), mvrmV(0.075, 0.038, 0.24), -0.08, 0, 0)
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.44, 0.77, 0.07), mvrmV(0.062, 0.020, 0.15), -0.08, 0, 0)
		// Capacitive glowing LED touch strip on armrest.
		mvrmAddOrientedBox(b.ledPrimary, mvrmV(side*0.44, 0.768, 0.25), mvrmV(0.042, 0.008, 0.045), -0.08, 0, 0)
		// Ergonomic haptic grip controller at front of armrest.
		mvrmAddCylinder(b.rubber, mvrmV(side*0.44, 0.75, 0.34), mvrmV(side*0.44, 0.87, 0.37), 0.022, 0.019, 10, true)
		mvrmAddRingY(b.metal, mvrmV(side*0.44, 0.85, 0.37), 0.042, 0.007, 16, 6)
		mvrmAddSphere(b.ledAccent, mvrmV(side*0.44, 0.88, 0.375), 0.014, 10, 8)
	}

	// 5. Articulated swing-down visor headset arm.
	pCrown := mvrmV(0, 1.85, 0.08)
	pElbow := mvrmV(0, 1.72, 0.44)
	pWrist := mvrmV(0, 1.44, 0.36)
	pVisor := mvrmV(0, 1.36, 0.18)

	mvrmAddCylinder(b.chassis, mvrmV(0, 1.84, 0.08), mvrmV(0, 1.92, 0.06), 0.075, 0.065, 16, true)
	// Twin parallel pantograph linkage rods.
	for _, side := range []float64{-1, 1} {
		off := mvrmV(side*0.038, 0, 0)
		mvrmAddStrut(b.metal, mvrmAdd(pCrown, off), mvrmAdd(pElbow, off), 0.016, 0.015, 10)
		mvrmAddStrut(b.metal, mvrmAdd(pElbow, off), mvrmAdd(pWrist, off), 0.015, 0.014, 10)
	}
	// Hinge knuckles.
	mvrmAddCylinder(b.chassis, mvrmV(-0.065, pElbow.y, pElbow.z), mvrmV(0.065, pElbow.y, pElbow.z), 0.032, 0.032, 14, true)
	mvrmAddCylinder(b.chassis, mvrmV(-0.055, pWrist.y, pWrist.z), mvrmV(0.055, pWrist.y, pWrist.z), 0.026, 0.026, 14, true)
	mvrmAddStrut(b.metal, pWrist, pVisor, 0.018, 0.018, 10)

	// Sculpted VR visor headset body.
	mvrmAddOrientedBox(b.shell, mvrmV(0, 1.34, 0.16), mvrmV(0.115, 0.058, 0.062), 0.18, 0, 0)
	// Curved glossy front visor shield.
	mvrmAddCurvedVisor(b.visor, mvrmV(0, 1.34, 0.19), 0.118, 0.050, 0.032, 12)
	// Glowing horizontal visor lightbar.
	mvrmAddCurvedVisor(b.ledPrimary, mvrmV(0, 1.345, 0.222), 0.105, 0.008, 0.028, 12)
	// Face foam gasket facing occupant (-Z).
	mvrmAddOrientedBox(b.leather, mvrmV(0, 1.33, 0.10), mvrmV(0.102, 0.050, 0.022), 0.18, 0, 0)

	// 6. Rear cooling manifold & seed-varied neural cable umbilicals.
	mvrmAddOrientedBox(b.chassis, mvrmV(0, 0.92, -0.78), mvrmV(0.24, 0.28, 0.09), 0.10, 0, 0)
	// Cooling radiator fins.
	for i := 0; i < 7; i++ {
		y := 0.72 + float64(i)*0.062
		mvrmAddOrientedBox(b.metal, mvrmV(0, y, -0.84), mvrmV(0.21, 0.010, 0.05), 0.10, 0, 0)
	}
	// Twin glowing coolant core cylinders on the manifold flanks.
	for _, side := range []float64{-1, 1} {
		mvrmAddCylinder(b.ledAccent, mvrmV(side*0.26, 0.74, -0.77), mvrmV(side*0.26, 1.08, -0.80), 0.026, 0.026, 12, true)
		mvrmAddCylinder(b.metal, mvrmV(side*0.26, 0.70, -0.765), mvrmV(side*0.26, 0.74, -0.77), 0.034, 0.034, 12, true)
		mvrmAddCylinder(b.metal, mvrmV(side*0.26, 1.08, -0.80), mvrmV(side*0.26, 1.12, -0.805), 0.034, 0.034, 12, true)
	}
	// Seed-varied dark rubber neural cables looping from manifold to base.
	for cIdx := 0; cIdx < 4; cIdx++ {
		side := -1.0
		if cIdx%2 == 1 {
			side = 1.0
		}
		xOff := side * (0.10 + 0.08*float64(cIdx/2))
		sag := 0.06 + 0.05*rng.float64()
		bow := side * (0.04 + 0.04*rng.float64())
		mvrmAddBezierCable(b.rubber,
			mvrmV(xOff, 0.70, -0.78),
			mvrmV(xOff+bow, 0.48-sag, -0.88),
			mvrmV(xOff+bow*0.5, 0.24, -0.74),
			mvrmV(xOff*1.2, 0.12, -0.52),
			0.016, 12, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Futuristic Omnidirectional VR Treadmill Rig
// -----------------------------------------------------------------------------

func mvrmBuildTreadmill(b *mvrmBuckets, rng *mvrmRNG) {
	// 1. Concave circular low-friction base platform.
	// Outer beveled shell rim + concave parabolic dish walking surface.
	mvrmAddLathe(b.shell, [][2]float64{
		{0.84, 0.0},
		{0.86, 0.04},
		{0.85, 0.11},
		{0.79, 0.16},
		{0.72, 0.165},
		{0.72, 0.13},
	}, 40)
	// Concave parabolic low-friction walking dish (dips down to y=0.05 at center).
	dishProf := make([][2]float64, 0, 14)
	dishProf = append(dishProf, [2]float64{0.0, 0.0}, [2]float64{0.84, 0.0}, [2]float64{0.74, 0.145})
	for i := 8; i >= 0; i-- {
		u := float64(i) / 8.0
		r := 0.72 * u
		y := 0.055 + 0.095*u*u
		dishProf = append(dishProf, [2]float64{r, y})
	}
	mvrmAddLathe(b.chassis, dishProf, 40)

	// Glowing LED base rings (outer primary cyan, inner accent magenta/purple).
	mvrmAddRingY(b.ledPrimary, mvrmV(0, 0.095, 0), 0.855, 0.015, 44, 8)
	mvrmAddRingY(b.ledAccent, mvrmV(0, 0.158, 0), 0.73, 0.010, 40, 8)
	// Center optical tracking bullseye LED ring.
	mvrmAddRingY(b.ledPrimary, mvrmV(0, 0.062, 0), 0.16, 0.008, 24, 6)

	// 8 perimeter anchor feet with rubber pads.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		dx, dz := math.Cos(ang), math.Sin(ang)
		mvrmAddCylinder(b.rubber, mvrmV(dx*0.82, 0.0, dz*0.82), mvrmV(dx*0.82, 0.025, dz*0.82), 0.055, 0.050, 10, true)
	}

	// 2. Three arched boom support arms (rear main spine + two sweeping side booms).
	waistY := 1.06
	waistR := 0.48

	// Side arched boom arms at +/- 115 degrees from front (+Z).
	for _, side := range []float64{-1, 1} {
		ang := side * (0.62 * math.Pi)
		dx, dz := math.Sin(ang), math.Cos(ang)
		// Heavy bolted base pylon.
		mvrmAddCylinder(b.chassis, mvrmV(dx*0.80, 0.08, dz*0.80), mvrmV(dx*0.80, 0.26, dz*0.80), 0.085, 0.072, 12, true)
		// Sweeping boom arc from base pylon up to waist containment ring.
		pts := make([]mvrmVec3, 12)
		rads := make([]float64, 12)
		for i := 0; i < 12; i++ {
			t := float64(i) / 11.0
			r := 0.80*(1.0-t) + (waistR+0.03)*t + 0.12*math.Sin(t*math.Pi)
			y := 0.22 + (waistY-0.22)*t
			pts[i] = mvrmV(dx*r, y, dz*r)
			rads[i] = 0.044 - 0.012*t
		}
		mvrmAddTube(b.shell, pts, rads, 10, true)
		// Inner brushed-aluminum telescoping adjustment rail.
		mvrmAddStrut(b.metal, mvrmV(dx*0.74, 0.20, dz*0.74), mvrmV(dx*(waistR+0.02), waistY-0.04, dz*(waistR+0.02)), 0.022, 0.020, 10)
		// Glowing accent strip along boom knee.
		mvrmAddSphere(b.ledAccent, pts[5], 0.028, 10, 8)
	}

	// Rear main vertical/arched spine gantry pylon (at -Z).
	mvrmAddOrientedBox(b.chassis, mvrmV(0, 0.24, -0.82), mvrmV(0.16, 0.18, 0.14), 0, 0, 0)
	spinePts := make([]mvrmVec3, 18)
	spineRads := make([]float64, 18)
	for i := 0; i < 18; i++ {
		t := float64(i) / 17.0
		var y, z float64
		if t < 0.55 {
			u := t / 0.55
			y = 0.26 + u*1.55
			z = -0.82 - 0.10*math.Sin(u*math.Pi)
		} else {
			u := (t - 0.55) / 0.45
			// Overhead cantilevered arch curving forward to directly over center (z=0).
			ang := u * 0.5 * math.Pi
			y = 1.81 + 0.50*math.Sin(ang)
			z = -0.82 * math.Cos(ang)
		}
		spinePts[i] = mvrmV(0, y, z)
		spineRads[i] = 0.062 - 0.020*t
	}
	mvrmAddTube(b.shell, spinePts, spineRads, 12, true)
	// Brushed-aluminum reinforcement truss along the rear spine.
	for _, side := range []float64{-1, 1} {
		trussPts := make([]mvrmVec3, len(spinePts))
		trussRads := make([]float64, len(spinePts))
		for i, p := range spinePts {
			trussPts[i] = mvrmV(side*0.068, p.y, p.z+0.03)
			trussRads[i] = 0.015
		}
		mvrmAddTube(b.metal, trussPts, trussRads, 8, true)
	}
	// Horizontal tie-bar from rear spine to waist ring.
	mvrmAddStrut(b.metal, mvrmV(0, waistY, -0.88), mvrmV(0, waistY, -waistR), 0.032, 0.028, 10)

	// 3. Waist harness containment ring & padded ergonomic waist belt.
	mvrmAddRingY(b.metal, mvrmV(0, waistY, 0), waistR, 0.032, 36, 10)
	mvrmAddRingY(b.shell, mvrmV(0, waistY+0.022, 0), waistR+0.015, 0.020, 36, 8)
	mvrmAddRingY(b.ledPrimary, mvrmV(0, waistY+0.035, 0), waistR+0.028, 0.009, 36, 6)

	// Inner padded waist harness belt suspended by 4 shock-absorber struts.
	harnessR := 0.25
	mvrmAddLathe(b.leather, [][2]float64{
		{harnessR, waistY - 0.075},
		{harnessR + 0.04, waistY - 0.065},
		{harnessR + 0.045, waistY + 0.065},
		{harnessR, waistY + 0.075},
		{harnessR - 0.015, waistY + 0.06},
		{harnessR - 0.015, waistY - 0.06},
	}, 24)
	for i := 0; i < 4; i++ {
		ang := float64(i)*0.5*math.Pi + 0.25*math.Pi
		dx, dz := math.Cos(ang), math.Sin(ang)
		mvrmAddStrut(b.metal,
			mvrmV(dx*(harnessR+0.035), waistY, dz*(harnessR+0.035)),
			mvrmV(dx*(waistR-0.02), waistY, dz*(waistR-0.02)),
			0.016, 0.016, 8,
		)
	}
	// Front entry gate latch clasp.
	mvrmAddOrientedBox(b.chassis, mvrmV(0, waistY, waistR+0.02), mvrmV(0.08, 0.045, 0.035), 0, 0, 0)
	mvrmAddOrientedBox(b.ledAccent, mvrmV(0, waistY, waistR+0.056), mvrmV(0.05, 0.012, 0.008), 0, 0, 0)

	// 4. Overhead cable tether gantry hub & hanging VR headset cable.
	hubPos := mvrmV(0, 2.30, 0)
	mvrmAddCylinder(b.chassis, mvrmV(0, 2.24, 0), mvrmV(0, 2.34, 0), 0.14, 0.11, 20, true)
	mvrmAddRingY(b.ledPrimary, mvrmV(0, 2.245, 0), 0.135, 0.012, 24, 6)
	mvrmAddCylinder(b.metal, mvrmV(0, 2.16, 0), mvrmV(0, 2.25, 0), 0.045, 0.055, 14, true)

	// Coiled/draped overhead VR tether cable descending from pulley hub.
	swayX := (rng.float64() - 0.5) * 0.08
	swayZ := (rng.float64() - 0.5) * 0.08
	mvrmAddBezierCable(b.rubber,
		mvrmV(0, 2.16, 0),
		mvrmV(0.08+swayX, 1.98, 0.06+swayZ),
		mvrmV(-0.06+swayX, 1.82, 0.10+swayZ),
		mvrmV(0.02, 1.66, 0.06),
		0.011, 16, 8,
	)
	// Suspended VR visor headset docked at tether end.
	mvrmAddOrientedBox(b.shell, mvrmV(0.02, 1.61, 0.06), mvrmV(0.095, 0.048, 0.055), 0.10, 0, 0)
	mvrmAddCurvedVisor(b.visor, mvrmV(0.02, 1.61, 0.115), 0.096, 0.042, 0.024, 10)
	mvrmAddCurvedVisor(b.ledPrimary, mvrmV(0.02, 1.612, 0.140), 0.086, 0.007, 0.022, 10)
	_ = hubPos

	// 5. Side telemetry control kiosk on front-right edge.
	mvrmAddStrut(b.metal, mvrmV(0.68, 0.12, 0.48), mvrmV(0.76, 1.02, 0.54), 0.026, 0.022, 10)
	mvrmAddOrientedBox(b.chassis, mvrmV(0.76, 1.06, 0.54), mvrmV(0.14, 0.032, 0.10), 0.45, -0.45, 0)
	mvrmAddOrientedBox(b.visor, mvrmV(0.75, 1.09, 0.53), mvrmV(0.115, 0.008, 0.075), 0.45, -0.45, 0)
	mvrmAddOrientedBox(b.ledPrimary, mvrmV(0.74, 1.10, 0.52), mvrmV(0.095, 0.005, 0.015), 0.45, -0.45, 0)

	// 6. Seed-varied floor umbilical cables at rear junction.
	for cIdx := 0; cIdx < 3; cIdx++ {
		offX := (float64(cIdx) - 1.0) * 0.09
		wave := (rng.float64() - 0.5) * 0.08
		mvrmAddBezierCable(b.rubber,
			mvrmV(offX, 0.22, -0.84),
			mvrmV(offX+wave, 0.10, -0.96),
			mvrmV(offX-wave*0.5, 0.03, -0.92),
			mvrmV(offX*0.8, 0.04, -0.78),
			0.015, 10, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Arcade 6-DOF Hydraulic VR Motion Simulator Cockpit
// -----------------------------------------------------------------------------

func mvrmBuildSimulator(b *mvrmBuckets, rng *mvrmRNG) {
	// 1. Heavy floor anchor frame & 3-pair (6-DOF) Stewart hydraulic actuator base.
	baseR := 0.72
	mvrmAddLathe(b.chassis, [][2]float64{
		{0.0, 0.0},
		{baseR, 0.0},
		{baseR + 0.04, 0.05},
		{baseR - 0.02, 0.11},
		{0.35, 0.12},
		{0.0, 0.12},
	}, 6)
	// Glowing cyan floor underglow ring.
	mvrmAddRingY(b.ledPrimary, mvrmV(0, 0.055, 0), baseR+0.02, 0.014, 24, 8)
	// 6 rubber anti-vibration floor feet at hex corners.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (math.Pi / 3.0)
		dx, dz := math.Cos(ang), math.Sin(ang)
		mvrmAddCylinder(b.rubber, mvrmV(dx*0.72, 0.0, dz*0.72), mvrmV(dx*0.72, 0.03, dz*0.72), 0.062, 0.056, 10, true)
	}

	// Upper motion platform deck at y=0.62, slightly pitched upward (+4 deg) for action feel.
	deckY := 0.62
	mvrmAddOrientedBox(b.chassis, mvrmV(0, deckY, 0.05), mvrmV(0.58, 0.055, 0.92), -0.05, 0, 0)
	mvrmAddOrientedBox(b.shell, mvrmV(0, deckY+0.055, 0.05), mvrmV(0.62, 0.022, 0.95), -0.05, 0, 0)

	// 6-DOF Stewart platform: 3 paired hydraulic actuators (6 struts total) in hexapod V-pairs.
	for pair := 0; pair < 3; pair++ {
		baseCenterAng := float64(pair)*(2.0*math.Pi/3.0) + math.Pi/6.0
		for _, sgn := range []float64{-1, 1} {
			bAng := baseCenterAng + sgn*0.18
			tAng := baseCenterAng + sgn*0.48
			pBot := mvrmV(math.Cos(bAng)*0.62, 0.11, math.Sin(bAng)*0.62)
			pTop := mvrmV(math.Cos(tAng)*0.48, deckY-0.03, math.Sin(tAng)*0.66)
			pMid := mvrmAdd(mvrmMul(pBot, 0.45), mvrmMul(pTop, 0.55))

			// Lower hydraulic cylinder barrel.
			mvrmAddStrut(b.chassis, pBot, pMid, 0.044, 0.040, 12)
			// Upper chrome piston rod.
			mvrmAddStrut(b.metal, pMid, pTop, 0.024, 0.024, 12)
			// Universal ball-joint clevises.
			mvrmAddSphere(b.metal, pBot, 0.046, 10, 8)
			mvrmAddSphere(b.metal, pTop, 0.038, 10, 8)
			// Accent LED collar on actuator cylinder.
			mvrmAddSphere(b.ledAccent, pMid, 0.046, 10, 8)
		}
	}

	// 2. Sculpted cockpit side-pods & aerodynamic nose fairing on upper deck.
	for _, side := range []float64{-1, 1} {
		// Sweeping composite fuselage side-pod.
		mvrmAddOrientedBox(b.shell, mvrmV(side*0.56, deckY+0.26, 0.06), mvrmV(0.11, 0.22, 0.78), -0.05, 0, side*0.14)
		// Glowing side cooling gill accent strip.
		mvrmAddOrientedBox(b.ledAccent, mvrmV(side*0.66, deckY+0.28, -0.08), mvrmV(0.012, 0.045, 0.36), -0.05, 0, side*0.14)
		// Front intake shroud.
		mvrmAddOrientedBox(b.chassis, mvrmV(side*0.54, deckY+0.24, 0.84), mvrmV(0.095, 0.16, 0.06), -0.05, 0, 0)
	}
	// Tapered aerodynamic nose cone over footwell.
	mvrmAddOrientedBox(b.shell, mvrmV(0, deckY+0.34, 0.72), mvrmV(0.46, 0.16, 0.28), 0.22, 0, 0)
	mvrmAddOrientedBox(b.ledPrimary, mvrmV(0, deckY+0.36, 0.99), mvrmV(0.32, 0.022, 0.016), 0.22, 0, 0)

	// 3. Deep-bolstered bucket racing/flight seat.
	// Aluminum seat rails.
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.metal, mvrmV(side*0.18, deckY+0.08, -0.22), mvrmV(0.025, 0.025, 0.32), -0.05, 0, 0)
	}
	// Composite seat back shell.
	mvrmAddOrientedBox(b.shell, mvrmV(0, deckY+0.52, -0.50), mvrmV(0.28, 0.42, 0.035), -0.34, 0, 0)
	// Padded leather seat cushion, backrest, thigh & shoulder bolsters.
	mvrmAddOrientedBox(b.leather, mvrmV(0, deckY+0.16, -0.18), mvrmV(0.24, 0.055, 0.26), -0.14, 0, 0)
	mvrmAddOrientedBox(b.leather, mvrmV(0, deckY+0.51, -0.45), mvrmV(0.23, 0.38, 0.055), -0.34, 0, 0)
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.25, deckY+0.22, -0.18), mvrmV(0.055, 0.09, 0.26), -0.14, 0, side*0.18)
		mvrmAddOrientedBox(b.leather, mvrmV(side*0.26, deckY+0.54, -0.42), mvrmV(0.055, 0.34, 0.09), -0.34, side*0.28, 0)
	}
	// Headrest pad.
	mvrmAddOrientedBox(b.leather, mvrmV(0, deckY+0.88, -0.58), mvrmV(0.14, 0.10, 0.055), -0.22, 0, 0)

	// 4. Steering yoke, HOTAS flight stick, and triple foot pedals.
	// Steering column + futuristic butterfly yoke.
	mvrmAddStrut(b.metal, mvrmV(0, deckY+0.44, 0.56), mvrmV(0, deckY+0.56, 0.24), 0.032, 0.026, 12)
	// Yoke central telemetry hub.
	mvrmAddOrientedBox(b.chassis, mvrmV(0, deckY+0.57, 0.22), mvrmV(0.11, 0.065, 0.028), -0.22, 0, 0)
	mvrmAddOrientedBox(b.ledPrimary, mvrmV(0, deckY+0.60, 0.195), mvrmV(0.082, 0.012, 0.008), -0.22, 0, 0)
	// Left & right butterfly yoke handles.
	for _, side := range []float64{-1, 1} {
		mvrmAddOrientedBox(b.metal, mvrmV(side*0.13, deckY+0.57, 0.22), mvrmV(0.045, 0.022, 0.018), -0.22, 0, 0)
		mvrmAddCylinder(b.rubber,
			mvrmV(side*0.175, deckY+0.49, 0.20),
			mvrmV(side*0.185, deckY+0.65, 0.24),
			0.022, 0.020, 10, true,
		)
	}
	// Right-side HOTAS flight stick & left-side throttle quadrant.
	mvrmAddCylinder(b.chassis, mvrmV(0.36, deckY+0.34, 0.08), mvrmV(0.36, deckY+0.40, 0.08), 0.055, 0.048, 12, true)
	mvrmAddCylinder(b.rubber, mvrmV(0.36, deckY+0.40, 0.08), mvrmV(0.35, deckY+0.58, 0.06), 0.020, 0.024, 10, true)
	mvrmAddSphere(b.ledAccent, mvrmV(0.35, deckY+0.59, 0.06), 0.016, 10, 8)

	mvrmAddOrientedBox(b.chassis, mvrmV(-0.36, deckY+0.37, 0.10), mvrmV(0.065, 0.045, 0.12), -0.05, 0, 0)
	mvrmAddOrientedBox(b.rubber, mvrmV(-0.36, deckY+0.45, 0.12), mvrmV(0.075, 0.028, 0.042), 0.20, 0, 0)

	// Triple foot pedals inside footwell.
	for i, px := range []float64{-0.14, 0.0, 0.14} {
		mvrmAddStrut(b.metal, mvrmV(px, deckY+0.12, 0.62), mvrmV(px, deckY+0.25, 0.66), 0.014, 0.012, 8)
		mvrmAddOrientedBox(b.metal, mvrmV(px, deckY+0.25, 0.64), mvrmV(0.042, 0.065, 0.012), 0.35, 0, 0)
		if i == 1 {
			mvrmAddOrientedBox(b.rubber, mvrmV(px, deckY+0.25, 0.628), mvrmV(0.036, 0.052, 0.008), 0.35, 0, 0)
		}
	}

	// 5. Wraparound visor canopy arch & tinted panoramic HUD visor shield.
	canopyPts := make([]mvrmVec3, 14)
	canopyRads := make([]float64, 14)
	for i := 0; i < 14; i++ {
		t := float64(i) / 13.0
		ang := -0.15*math.Pi + t*1.12*math.Pi
		y := deckY + 0.56 + 0.72*math.Sin(ang)
		z := 0.02 - 0.74*math.Cos(ang)
		canopyPts[i] = mvrmV(0, y, z)
		canopyRads[i] = 0.048 - 0.010*math.Abs(t-0.5)
	}
	// Twin side canopy frame arches sweeping from rear deck over cockpit to nose.
	for _, side := range []float64{-1, 1} {
		archPts := make([]mvrmVec3, len(canopyPts))
		for i, p := range canopyPts {
			t := float64(i) / float64(len(canopyPts)-1)
			x := side * (0.46 - 0.12*t*t)
			archPts[i] = mvrmV(x, p.y, p.z)
		}
		mvrmAddTube(b.shell, archPts, canopyRads, 10, true)
	}
	// Cross overhead roll-bar & glowing HUD rim.
	mvrmAddCylinder(b.metal, mvrmV(-0.44, deckY+1.24, -0.05), mvrmV(0.44, deckY+1.24, -0.05), 0.032, 0.032, 12, true)
	// Curved panoramic glossy wraparound visor shield across front of cockpit.
	mvrmAddCurvedVisor(b.visor, mvrmV(0, deckY+0.84, 0.56), 0.44, 0.24, 0.22, 16)
	// Interior glowing cyan HUD edge strips top & bottom of visor.
	mvrmAddCurvedVisor(b.ledPrimary, mvrmV(0, deckY+1.08, 0.55), 0.42, 0.012, 0.21, 16)
	mvrmAddCurvedVisor(b.ledPrimary, mvrmV(0, deckY+0.60, 0.58), 0.42, 0.012, 0.21, 16)

	// 6. Rear hydraulic pump pack, twin accumulators & seed-varied pressure hoses.
	mvrmAddOrientedBox(b.chassis, mvrmV(0, deckY+0.26, -0.78), mvrmV(0.32, 0.20, 0.14), -0.05, 0, 0)
	for _, side := range []float64{-1, 1} {
		mvrmAddCylinder(b.metal, mvrmV(side*0.24, deckY+0.12, -0.82), mvrmV(side*0.24, deckY+0.44, -0.84), 0.065, 0.065, 14, true)
		mvrmAddSphere(b.metal, mvrmV(side*0.24, deckY+0.44, -0.84), 0.065, 12, 8)
		mvrmAddOrientedBox(b.ledAccent, mvrmV(side*0.28, deckY+0.24, -0.92), mvrmV(0.05, 0.018, 0.010), 0, 0, 0)
	}
	// Seed-varied hydraulic pressure hoses looping from upper rear pack down to base.
	for cIdx := 0; cIdx < 4; cIdx++ {
		side := -1.0
		if cIdx%2 == 1 {
			side = 1.0
		}
		xOff := side * (0.10 + 0.12*float64(cIdx/2))
		bulge := 0.08 + 0.06*rng.float64()
		mvrmAddBezierCable(b.rubber,
			mvrmV(xOff, deckY+0.14, -0.82),
			mvrmV(xOff+side*bulge, deckY-0.12, -0.95-bulge*0.5),
			mvrmV(xOff+side*bulge*0.6, 0.26, -0.85),
			mvrmV(xOff*0.9, 0.11, -0.60),
			0.018, 12, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Helpers
// -----------------------------------------------------------------------------

func mvrmAddOrientedBox(s *mvrmSubmesh, center, half mvrmVec3, rx, ry, rz float64) {
	rot := func(v mvrmVec3) mvrmVec3 {
		v = mvrmRotX(v, rx)
		v = mvrmRotY(v, ry)
		v = mvrmRotZ(v, rz)
		return v
	}
	pt := func(sx, sy, sz float64) mvrmVec3 {
		return mvrmAdd(center, rot(mvrmV(sx*half.x, sy*half.y, sz*half.z)))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// +Z front
	s.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	s.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	s.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	s.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	s.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	s.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func mvrmOrthoBasis(dir mvrmVec3) (mvrmVec3, mvrmVec3) {
	ref := mvrmV(0, 1, 0)
	if math.Abs(mvrmDot(dir, ref)) > 0.92 {
		ref = mvrmV(1, 0, 0)
	}
	right := mvrmNorm(mvrmCross(dir, ref))
	up := mvrmNorm(mvrmCross(right, dir))
	return right, up
}

func mvrmAddCylinder(s *mvrmSubmesh, a, b mvrmVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := mvrmSub(b, a)
	if mvrmLen(axis) <= 1e-9 || segs < 3 {
		return
	}
	dir := mvrmNorm(axis)
	right, up := mvrmOrthoBasis(dir)

	ring0 := make([]mvrmVec3, segs)
	ring1 := make([]mvrmVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		radial := mvrmAdd(mvrmMul(right, math.Cos(ang)), mvrmMul(up, math.Sin(ang)))
		ring0[i] = mvrmAdd(a, mvrmMul(radial, r0))
		ring1[i] = mvrmAdd(b, mvrmMul(radial, r1))
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i], u0, 0, u1, 1)
	}

	if capEnds {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			if r0 > 1e-9 {
				s.addTri(a, ring0[ni], ring0[i], 0.5, 0.5, 1, 0, 0, 0)
			}
			if r1 > 1e-9 {
				s.addTri(b, ring1[i], ring1[ni], 0.5, 0.5, 1, 0, 0, 0)
			}
		}
	}
}

func mvrmAddStrut(s *mvrmSubmesh, a, b mvrmVec3, r0, r1 float64, segs int) {
	mvrmAddCylinder(s, a, b, r0, r1, segs, true)
}

func mvrmAddLathe(s *mvrmSubmesh, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]mvrmVec3, len(profile))
	for i, pr := range profile {
		r, y := pr[0], pr[1]
		ring := make([]mvrmVec3, segs)
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ring[k] = mvrmV(r*math.Cos(ang), y, r*math.Sin(ang))
		}
		rings[i] = ring
	}

	for i := 0; i < len(profile)-1; i++ {
		v0 := float64(i) / float64(len(profile)-1)
		v1 := float64(i+1) / float64(len(profile)-1)
		r0, r1 := profile[i][0], profile[i+1][0]
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			u0 := float64(k) / float64(segs)
			u1 := float64(k+1) / float64(segs)
			if r0 <= 1e-9 && r1 <= 1e-9 {
				continue
			}
			if r0 <= 1e-9 {
				s.addTri(rings[i][k], rings[i+1][kn], rings[i+1][k], u0, v0, u1, v1, u0, v1)
			} else if r1 <= 1e-9 {
				s.addTri(rings[i][k], rings[i+1][k], rings[i][kn], u0, v0, u0, v1, u1, v0)
			} else {
				s.addQuad(rings[i][kn], rings[i][k], rings[i+1][k], rings[i+1][kn], u1, v0, u0, v1)
			}
		}
	}
}

func mvrmAddTube(s *mvrmSubmesh, pts []mvrmVec3, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	rings := make([][]mvrmVec3, n)
	var prevRight mvrmVec3

	for i := 0; i < n; i++ {
		var tangent mvrmVec3
		switch {
		case i == 0:
			tangent = mvrmNorm(mvrmSub(pts[1], pts[0]))
		case i == n-1:
			tangent = mvrmNorm(mvrmSub(pts[n-1], pts[n-2]))
		default:
			t0 := mvrmNorm(mvrmSub(pts[i], pts[i-1]))
			t1 := mvrmNorm(mvrmSub(pts[i+1], pts[i]))
			tangent = mvrmNorm(mvrmAdd(t0, t1))
		}
		var right mvrmVec3
		if i == 0 {
			right, _ = mvrmOrthoBasis(tangent)
		} else {
			proj := mvrmSub(prevRight, mvrmMul(tangent, mvrmDot(prevRight, tangent)))
			if mvrmLen(proj) <= 1e-6 {
				right, _ = mvrmOrthoBasis(tangent)
			} else {
				right = mvrmNorm(proj)
			}
		}
		prevRight = right
		up := mvrmNorm(mvrmCross(tangent, right))

		ring := make([]mvrmVec3, segs)
		r := radii[i]
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			off := mvrmAdd(mvrmMul(right, r*math.Cos(ang)), mvrmMul(up, r*math.Sin(ang)))
			ring[k] = mvrmAdd(pts[i], off)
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

func mvrmAddRingY(s *mvrmSubmesh, c mvrmVec3, majorR, minorR float64, majSegs, minSegs int) {
	pts := make([]mvrmVec3, majSegs+1)
	rads := make([]float64, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(majSegs)
		pts[i] = mvrmV(c.x+majorR*math.Cos(ang), c.y, c.z+majorR*math.Sin(ang))
		rads[i] = minorR
	}
	mvrmAddTube(s, pts, rads, minSegs, false)
}

func mvrmAddBezierCable(s *mvrmSubmesh, p0, p1, p2, p3 mvrmVec3, rad float64, steps, segs int) {
	pts := make([]mvrmVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1.0 - t
		b0 := mt * mt * mt
		b1 := 3.0 * mt * mt * t
		b2 := 3.0 * mt * t * t
		b3 := t * t * t
		pts[i] = mvrmV(
			b0*p0.x+b1*p1.x+b2*p2.x+b3*p3.x,
			b0*p0.y+b1*p1.y+b2*p2.y+b3*p3.y,
			b0*p0.z+b1*p1.z+b2*p2.z+b3*p3.z,
		)
		rads[i] = rad
	}
	mvrmAddTube(s, pts, rads, segs, true)
}

func mvrmAddSphere(s *mvrmSubmesh, c mvrmVec3, r float64, slices, stacks int) {
	if r <= 1e-9 || slices < 4 || stacks < 3 {
		return
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		phi0 := -0.5*math.Pi + v0*math.Pi
		phi1 := -0.5*math.Pi + v1*math.Pi
		y0, r0 := math.Sin(phi0), math.Cos(phi0)
		y1, r1 := math.Sin(phi1), math.Cos(phi1)
		for sl := 0; sl < slices; sl++ {
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			n00 := mvrmV(r0*math.Cos(th0), y0, r0*math.Sin(th0))
			n10 := mvrmV(r0*math.Cos(th1), y0, r0*math.Sin(th1))
			n11 := mvrmV(r1*math.Cos(th1), y1, r1*math.Sin(th1))
			n01 := mvrmV(r1*math.Cos(th0), y1, r1*math.Sin(th0))

			p00 := mvrmAdd(c, mvrmMul(n00, r))
			p10 := mvrmAdd(c, mvrmMul(n10, r))
			p11 := mvrmAdd(c, mvrmMul(n11, r))
			p01 := mvrmAdd(c, mvrmMul(n01, r))

			if st == 0 {
				s.addTri(p00, p11, p01, u0, v0, u1, v1, u0, v1)
			} else if st == stacks-1 {
				s.addTri(p00, p10, p11, u0, v0, u1, v0, u1, v1)
			} else {
				s.addSmoothQuad(p00, p10, p11, p01, n00, n10, n11, n01, u0, v0, u1, v1)
			}
		}
	}
}

// mvrmAddCurvedHood builds a thick C-shaped acoustic egg-shell pod hood with outer shell and inner lining.
func mvrmAddCurvedHood(outer, inner *mvrmSubmesh, spine []mvrmVec3, radii, halfAngles []float64, thickness float64, crossSteps int) {
	n := len(spine)
	if n < 2 || crossSteps < 4 {
		return
	}

	outerGrid := make([][]mvrmVec3, n)
	innerGrid := make([][]mvrmVec3, n)

	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		ang := -0.42*math.Pi + t*1.32*math.Pi
		// Outward normal in YZ plane away from occupant center.
		ny := math.Sin(ang)
		nz := -math.Cos(ang)

		rOut := radii[i]
		rIn := math.Max(0.05, rOut-thickness)
		ha := halfAngles[i]
		c := spine[i]

		oRow := make([]mvrmVec3, crossSteps+1)
		iRow := make([]mvrmVec3, crossSteps+1)
		for k := 0; k <= crossSteps; k++ {
			u := -1.0 + 2.0*float64(k)/float64(crossSteps)
			phi := u * ha
			sinP := math.Sin(phi)
			cosP := math.Cos(phi)

			// Outer surface point.
			ox := rOut * sinP
			oDepth := rOut * (1.0 - cosP) * 0.55
			oRow[k] = mvrmV(ox, c.y-ny*oDepth+ny*thickness*0.5, c.z-nz*oDepth+nz*thickness*0.5)

			// Inner surface point.
			ix := rIn * sinP
			iDepth := rIn * (1.0 - cosP) * 0.55
			iRow[k] = mvrmV(ix, c.y-ny*iDepth-ny*thickness*0.5, c.z-nz*iDepth-nz*thickness*0.5)
		}
		outerGrid[i] = oRow
		innerGrid[i] = iRow
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for k := 0; k < crossSteps; k++ {
			u0 := float64(k) / float64(crossSteps)
			u1 := float64(k+1) / float64(crossSteps)
			// Outer skin.
			outer.addQuad(outerGrid[i][k+1], outerGrid[i][k], outerGrid[i+1][k], outerGrid[i+1][k+1], u1, v0, u0, v1)
			// Inner lining (reversed winding).
			inner.addQuad(innerGrid[i][k], innerGrid[i][k+1], innerGrid[i+1][k+1], innerGrid[i+1][k], u1, v0, u0, v1)
		}
		// Left & right side rim caps.
		outer.addQuad(outerGrid[i][0], innerGrid[i][0], innerGrid[i+1][0], outerGrid[i+1][0], 1, v0, 0, v1)
		outer.addQuad(innerGrid[i][crossSteps], outerGrid[i][crossSteps], outerGrid[i+1][crossSteps], innerGrid[i+1][crossSteps], 1, v0, 0, v1)
	}
	// Front/bottom and top/crown end caps.
	for k := 0; k < crossSteps; k++ {
		u0 := float64(k) / float64(crossSteps)
		u1 := float64(k+1) / float64(crossSteps)
		outer.addQuad(innerGrid[0][k], outerGrid[0][k], outerGrid[0][k+1], innerGrid[0][k+1], u1, 0, u0, 1)
		outer.addQuad(outerGrid[n-1][k], innerGrid[n-1][k], innerGrid[n-1][k+1], outerGrid[n-1][k+1], u1, 0, u0, 1)
	}
}

// mvrmAddCurvedVisor builds a curved cylindrical-arc visor shield facing +Z.
func mvrmAddCurvedVisor(s *mvrmSubmesh, center mvrmVec3, halfWidth, halfHeight, bowDepth float64, segs int) {
	if segs < 3 {
		return
	}
	thick := 0.012
	fTop := make([]mvrmVec3, segs+1)
	fBot := make([]mvrmVec3, segs+1)
	bTop := make([]mvrmVec3, segs+1)
	bBot := make([]mvrmVec3, segs+1)

	for i := 0; i <= segs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(segs)
		x := center.x + u*halfWidth
		zBow := bowDepth * (1.0 - u*u)
		fTop[i] = mvrmV(x, center.y+halfHeight, center.z+zBow)
		fBot[i] = mvrmV(x, center.y-halfHeight, center.z+zBow)
		bTop[i] = mvrmV(x, center.y+halfHeight, center.z+zBow-thick)
		bBot[i] = mvrmV(x, center.y-halfHeight, center.z+zBow-thick)
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Front curved surface.
		s.addQuad(fBot[i], fBot[i+1], fTop[i+1], fTop[i], u0, 0, u1, 1)
		// Back surface.
		s.addQuad(bBot[i+1], bBot[i], bTop[i], bTop[i+1], u0, 0, u1, 1)
		// Top & bottom edges.
		s.addQuad(fTop[i], fTop[i+1], bTop[i+1], bTop[i], u0, 0, u1, 1)
		s.addQuad(bBot[i], bBot[i+1], fBot[i+1], fBot[i], u0, 0, u1, 1)
	}
	// Left & right end caps.
	s.addQuad(bBot[0], fBot[0], fTop[0], bTop[0], 0, 0, 1, 1)
	s.addQuad(fBot[segs], bBot[segs], bTop[segs], fTop[segs], 0, 0, 1, 1)
}

// -----------------------------------------------------------------------------
// Utilities
// -----------------------------------------------------------------------------

func mvrmComputeBounds(subs []*mvrmSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVert := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			hasVert = true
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
	if !hasVert {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

type mvrmRNG struct {
	state uint64
}

func mvrmNewRNG(seed int64) *mvrmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mvrmRNG{state: s}
}

func (r *mvrmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvrmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mvrmRGB(r, g, b float64) [3]float64 {
	return [3]float64{mvrmSRGBToLinear(r), mvrmSRGBToLinear(g), mvrmSRGBToLinear(b)}
}

func mvrmSRGBToLinear(c float64) float64 {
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

func mvrmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvrmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mvrmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvrmCleanZero(v[0]), mvrmCleanZero(v[1]), mvrmCleanZero(v[2])}
}

func mvrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshvrmachine-*.tmp")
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
