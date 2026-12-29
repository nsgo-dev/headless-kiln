package meshdu

import (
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

var MeshdumptruckCommand = &clikit.Command{
	Name:    "meshdumptruck",
	Summary: "Generate procedural heavy construction dump truck, open-pit mining haul truck, and articulated off-road dumper GLBs",
	Define:  mdmptDefine,
}

const (
	mdmptDefaultStyle = "construction"
	mdmptDefaultSeed  = int64(1)
)

type mdmptOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tip    float64
	Loaded bool
	Lit    bool
	Seed   int64
}

type mdmptReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Tip         float64    `json:"tip"`
	Loaded      bool       `json:"loaded"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mdmptResult struct {
	clikit.Result
	mdmptReport
}

func mdmptStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "mining":
		return 5.60, 9.80, 5.40
	case "articulated":
		return 3.10, 9.40, 3.45
	default: // construction
		return 2.60, 7.60, 3.20
	}
}

func mdmptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tip     float64
		loaded  bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdmptDefaultStyle, "dump truck `style`: construction, mining, or articulated")
	fs.Float64Var(&width, "width", 0, "overall truck `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall truck `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall truck `height` in meters (0 uses style default)")
	fs.Float64Var(&tip, "tip", 0, "hydraulic dump-bed `tip` ratio (0.0 flat to 1.0 full dump)")
	fs.BoolVar(&loaded, "loaded", false, "include mounded gravel or ore cargo fill inside the dump bed")
	fs.BoolVar(&lit, "lit", false, "enable emissive headlights, taillights, and amber roof warning beacon")
	fs.Int64Var(&seed, "seed", mdmptDefaultSeed, "deterministic PRNG `seed` for cargo mound and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dumptruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dumptruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "construction", "mining", "articulated":
		default:
			return clikit.Usagef("-style must be construction, mining, or articulated, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(tip) || math.IsInf(tip, 0) || tip < 0 || tip > 1 {
			return clikit.Usagef("-tip must be finite and in [0, 1], got %v", tip)
		}

		opts := mdmptOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tip:    tip,
			Loaded: loaded,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mdmptWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdmptResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdumptruck"},
			mdmptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, tip=%.2f, loaded=%t, lit=%t, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Tip, rep.Loaded, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material Palette & Submesh Accumulators ---

type mdmptPalette struct {
	paint     [3]float64
	frame     [3]float64
	chrome    [3]float64
	rubber    [3]float64
	rim       [3]float64
	glass     [3]float64
	cargo     [3]float64
	headlight [3]float64
	beacon    [3]float64
	taillight [3]float64
}

func mdmptMakePalette(style string) mdmptPalette {
	p := mdmptPalette{
		paint:     mdmptHexRGB(0xe8, 0xa8, 0x16),
		frame:     mdmptHexRGB(0x25, 0x2a, 0x32),
		chrome:    mdmptHexRGB(0xd6, 0xde, 0xe6),
		rubber:    mdmptHexRGB(0x18, 0x1a, 0x1e),
		rim:       mdmptHexRGB(0xc4, 0x92, 0x1e),
		glass:     mdmptHexRGB(0x1a, 0x2c, 0x38),
		cargo:     mdmptHexRGB(0x64, 0x5d, 0x54),
		headlight: mdmptHexRGB(0xff, 0xf2, 0xcc),
		beacon:    mdmptHexRGB(0xff, 0x98, 0x12),
		taillight: mdmptHexRGB(0xdc, 0x20, 0x1a),
	}
	switch style {
	case "mining":
		p.paint = mdmptHexRGB(0xe6, 0x9e, 0x14)
		p.rim = mdmptHexRGB(0xd4, 0x94, 0x18)
		p.cargo = mdmptHexRGB(0x56, 0x4b, 0x42)
	case "articulated":
		p.paint = mdmptHexRGB(0xe2, 0x8e, 0x14)
		p.rim = mdmptHexRGB(0x8c, 0x94, 0x9e)
		p.cargo = mdmptHexRGB(0x6c, 0x64, 0x58)
	}
	return p
}

func mdmptHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mdmptSRGBToLinear(float64(r) / 255.0),
		mdmptSRGBToLinear(float64(g) / 255.0),
		mdmptSRGBToLinear(float64(b) / 255.0),
	}
}

func mdmptSRGBToLinear(c float64) float64 {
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

type mdmptSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdmptSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mdmptNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mdmptSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdmptSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mdmptSub3(p1, p0)
	e2 := mdmptSub3(p2, p0)
	n := mdmptCross3(e1, e2)
	if mdmptLen3(n) < 1e-11 {
		e2 = mdmptSub3(p3, p0)
		n = mdmptCross3(e1, e2)
	}
	if mdmptLen3(n) < 1e-11 {
		return
	}
	n = mdmptNorm3(n)
	uLen := mdmptLen3(e1) * uvScale
	vLen := mdmptLen3(mdmptSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mdmptDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mdmptDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

func (s *mdmptSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mdmptDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mdmptSub3(p1, p0)
	e2 := mdmptSub3(p2, p0)
	n := mdmptNorm3(mdmptCross3(e1, e2))
	uLen := mdmptLen3(e1) * uvScale
	vLen := mdmptLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0.5 * uLen, vLen})
	s.addTri(i0, i1, i2)
}

type mdmptMatSet struct {
	paint     *mdmptSubmesh
	frame     *mdmptSubmesh
	chrome    *mdmptSubmesh
	rubber    *mdmptSubmesh
	rim       *mdmptSubmesh
	glass     *mdmptSubmesh
	cargo     *mdmptSubmesh
	headlight *mdmptSubmesh
	beacon    *mdmptSubmesh
	taillight *mdmptSubmesh
}

func mdmptNewMatSet() *mdmptMatSet {
	return &mdmptMatSet{
		paint:     &mdmptSubmesh{},
		frame:     &mdmptSubmesh{},
		chrome:    &mdmptSubmesh{},
		rubber:    &mdmptSubmesh{},
		rim:       &mdmptSubmesh{},
		glass:     &mdmptSubmesh{},
		cargo:     &mdmptSubmesh{},
		headlight: &mdmptSubmesh{},
		beacon:    &mdmptSubmesh{},
		taillight: &mdmptSubmesh{},
	}
}

func (m *mdmptMatSet) all() []*mdmptSubmesh {
	return []*mdmptSubmesh{
		m.paint, m.frame, m.chrome, m.rubber, m.rim,
		m.glass, m.cargo, m.headlight, m.beacon, m.taillight,
	}
}

func (m *mdmptMatSet) snapshotCounts() []int {
	all := m.all()
	counts := make([]int, len(all))
	for i, s := range all {
		counts[i] = len(s.positions)
	}
	return counts
}

// rotateSince rotates all vertices and normals added since counts around pivot
// by +angleRad (tilting +Z upward toward +Y for rear-hinged dump beds).
func (m *mdmptMatSet) rotateSince(counts []int, pivot [3]float64, angleRad float64) {
	if math.Abs(angleRad) < 1e-9 {
		return
	}
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	for idx, s := range m.all() {
		start := counts[idx]
		for i := start; i < len(s.positions); i++ {
			p := s.positions[i]
			dy := float64(p.Y) - pivot[1]
			dz := float64(p.Z) - pivot[2]
			s.positions[i].Y = float32(pivot[1] + dy*ca + dz*sa)
			s.positions[i].Z = float32(pivot[2] - dy*sa + dz*ca)

			n := s.normals[i]
			ny := float64(n.Y)
			nz := float64(n.Z)
			nn := mdmptNorm3([3]float64{float64(n.X), ny*ca + nz*sa, -ny*sa + nz*ca})
			s.normals[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
		}
	}
}

func mdmptRotTipPt(p, pivot [3]float64, angleRad float64) [3]float64 {
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	dy := p[1] - pivot[1]
	dz := p[2] - pivot[2]
	return [3]float64{
		p[0],
		pivot[1] + dy*ca + dz*sa,
		pivot[2] - dy*sa + dz*ca,
	}
}

// --- Build & GLB Export ---

func mdmptBuild(opts mdmptOptions) (*scenemodel.Built, mdmptReport, error) {
	defW, defD, defH := mdmptStyleDefaults(opts.Style)
	w := opts.Width
	if w <= 0 {
		w = defW
	}
	d := opts.Depth
	if d <= 0 {
		d = defD
	}
	h := opts.Height
	if h <= 0 {
		h = defH
	}

	rng := mdmptNewRNG(opts.Seed)
	mats := mdmptNewMatSet()

	switch opts.Style {
	case "mining":
		mdmptBuildMining(mats, w, d, h, opts.Tip, opts.Loaded, rng)
	case "articulated":
		mdmptBuildArticulated(mats, w, d, h, opts.Tip, opts.Loaded, rng)
	default:
		mdmptBuildConstruction(mats, w, d, h, opts.Tip, opts.Loaded, rng)
	}

	mdmptGroundAndCenter(mats)

	pal := mdmptMakePalette(opts.Style)
	headEm := 0.0
	beaconEm := 0.0
	tailEm := 0.0
	if opts.Lit {
		headEm = 3.2
		beaconEm = 3.0
		tailEm = 2.6
	}

	type mdmptMatDef struct {
		sub *mdmptSubmesh
		mat scenemodel.Material
	}
	matDefs := []mdmptMatDef{
		{
			sub: mats.paint,
			mat: scenemodel.Material{
				Name:      "dumptruck_paint",
				BaseColor: math3d.Vec4{X: float32(pal.paint[0]), Y: float32(pal.paint[1]), Z: float32(pal.paint[2]), W: 1},
				Roughness: 0.36,
				Metallic:  0.18,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "dumptruck_frame",
				BaseColor: math3d.Vec4{X: float32(pal.frame[0]), Y: float32(pal.frame[1]), Z: float32(pal.frame[2]), W: 1},
				Roughness: 0.62,
				Metallic:  0.55,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "dumptruck_chrome",
				BaseColor: math3d.Vec4{X: float32(pal.chrome[0]), Y: float32(pal.chrome[1]), Z: float32(pal.chrome[2]), W: 1},
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "dumptruck_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubber[0]), Y: float32(pal.rubber[1]), Z: float32(pal.rubber[2]), W: 1},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.rim,
			mat: scenemodel.Material{
				Name:      "dumptruck_rim",
				BaseColor: math3d.Vec4{X: float32(pal.rim[0]), Y: float32(pal.rim[1]), Z: float32(pal.rim[2]), W: 1},
				Roughness: 0.38,
				Metallic:  0.62,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "dumptruck_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glass[0]), Y: float32(pal.glass[1]), Z: float32(pal.glass[2]), W: 1},
				Roughness: 0.08,
				Metallic:  0.25,
			},
		},
		{
			sub: mats.cargo,
			mat: scenemodel.Material{
				Name:      "dumptruck_cargo",
				BaseColor: math3d.Vec4{X: float32(pal.cargo[0]), Y: float32(pal.cargo[1]), Z: float32(pal.cargo[2]), W: 1},
				Roughness: 0.92,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.headlight,
			mat: scenemodel.Material{
				Name:      "dumptruck_headlight",
				BaseColor: math3d.Vec4{X: float32(pal.headlight[0]), Y: float32(pal.headlight[1]), Z: float32(pal.headlight[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.headlight[0] * headEm), Y: float32(pal.headlight[1] * headEm), Z: float32(pal.headlight[2] * headEm)},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "dumptruck_beacon",
				BaseColor: math3d.Vec4{X: float32(pal.beacon[0]), Y: float32(pal.beacon[1]), Z: float32(pal.beacon[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.beacon[0] * beaconEm), Y: float32(pal.beacon[1] * beaconEm), Z: float32(pal.beacon[2] * beaconEm)},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.taillight,
			mat: scenemodel.Material{
				Name:      "dumptruck_taillight",
				BaseColor: math3d.Vec4{X: float32(pal.taillight[0]), Y: float32(pal.taillight[1]), Z: float32(pal.taillight[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.taillight[0] * tailEm), Y: float32(pal.taillight[1] * tailEm), Z: float32(pal.taillight[2] * tailEm)},
				Roughness: 0.20,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dumptruck")
	if err := root.AddChild(node); err != nil {
		return nil, mdmptReport{}, fmt.Errorf("gen mesh dumptruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dumptruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dumptruck",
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

	rep := mdmptReport{
		Style:       opts.Style,
		Width:       mdmptCleanZero(bMax[0] - bMin[0]),
		Depth:       mdmptCleanZero(bMax[2] - bMin[2]),
		Height:      mdmptCleanZero(bMax[1] - bMin[1]),
		Tip:         opts.Tip,
		Loaded:      opts.Loaded,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mdmptCleanVec3(bMin),
		BoundsMax:   mdmptCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdmptWriteGLB(outPath string, opts mdmptOptions) (mdmptReport, error) {
	built, rep, err := mdmptBuild(opts)
	if err != nil {
		return mdmptReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdmptReport{}, fmt.Errorf("gen mesh dumptruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdmptReport{}, fmt.Errorf("gen mesh dumptruck: mkdir: %w", err)
	}
	if err := mdmptWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdmptReport{}, fmt.Errorf("gen mesh dumptruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdmptGroundAndCenter(mats *mdmptMatSet) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	any := false
	for _, s := range mats.all() {
		for _, v := range s.positions {
			any = true
			if float64(v.X) < minX {
				minX = float64(v.X)
			}
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
			if float64(v.Z) < minZ {
				minZ = float64(v.Z)
			}
			if float64(v.X) > maxX {
				maxX = float64(v.X)
			}
			if float64(v.Z) > maxZ {
				maxZ = float64(v.Z)
			}
		}
	}
	if !any {
		return
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].X -= float32(cx)
			s.positions[i].Y -= float32(minY)
			s.positions[i].Z -= float32(cz)
		}
	}
}

// --- Style 1: Construction Highway Dump Truck (3-Axle Tandem) ---

func mdmptBuildConstruction(mats *mdmptMatSet, w, d, h, tip float64, loaded bool, rng *mdmptRNG) {
	// Wheel & chassis layout (+Z forward, -Z rear).
	wheelR := math.Min(h*0.185, d*0.078)
	tireW := w * 0.135
	dualGap := tireW * 0.14
	axleY := wheelR
	railY := axleY + wheelR*0.42
	railH := h * 0.085
	railW := w * 0.075
	railX := w * 0.22

	zFrontAxle := d * 0.34
	zMidAxle := -d * 0.17
	zRearAxle := -d * 0.35

	// Twin chassis frame rails and crossmembers.
	frameZMin := -d * 0.48
	frameZMax := d * 0.48
	frameLen := frameZMax - frameZMin
	frameZC := 0.5 * (frameZMin + frameZMax)
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, railY, frameZC}, [3]float64{railW, railH, frameLen})
	}
	for _, cz := range []float64{frameZMin + 0.08*d, zRearAxle, zMidAxle, 0.05 * d, zFrontAxle, frameZMax - 0.04*d} {
		mdmptAddBox(mats.frame, [3]float64{0, railY, cz}, [3]float64{railX*2 + railW, railH * 0.8, d * 0.028})
	}

	// Axles & differential housings.
	for _, az := range []float64{zFrontAxle, zMidAxle, zRearAxle} {
		mdmptAddCylinder(mats.frame, [3]float64{-w * 0.40, axleY, az}, [3]float64{w * 0.40, axleY, az}, wheelR*0.16, 12)
		if az < 0 {
			mdmptAddBox(mats.frame, [3]float64{0, axleY, az}, [3]float64{w * 0.16, wheelR * 0.42, wheelR * 0.42})
		}
	}

	// Front steerable single wheels & rear tandem dual wheels.
	for _, sgn := range []float64{-1, 1} {
		mdmptAddWheel(mats, [3]float64{sgn * (w*0.5 - tireW*0.52), axleY, zFrontAxle}, wheelR, tireW, 16, false, sgn)
		mdmptAddWheel(mats, [3]float64{sgn * (w*0.5 - tireW*0.52), axleY, zMidAxle}, wheelR, tireW*0.92, 16, true, sgn, dualGap)
		mdmptAddWheel(mats, [3]float64{sgn * (w*0.5 - tireW*0.52), axleY, zRearAxle}, wheelR, tireW*0.92, 16, true, sgn, dualGap)
	}

	// Front heavy steel bumper, tow hooks & headlights.
	bumperZ := frameZMax + d*0.015
	bumperY := railY - railH*0.15
	mdmptAddBox(mats.frame, [3]float64{0, bumperY, bumperZ}, [3]float64{w * 0.94, h * 0.11, d * 0.045})
	for _, sgn := range []float64{-1, 1} {
		// Tow hooks.
		mdmptAddBox(mats.chrome, [3]float64{sgn * w * 0.18, bumperY, bumperZ + d*0.025}, [3]float64{w * 0.04, h * 0.045, d * 0.03})
		// Headlight housings & lenses.
		mdmptAddBox(mats.frame, [3]float64{sgn * w * 0.36, bumperY + h*0.09, bumperZ - d*0.01}, [3]float64{w * 0.14, h * 0.085, d * 0.04})
		mdmptAddBox(mats.headlight, [3]float64{sgn * w * 0.36, bumperY + h*0.09, bumperZ + d*0.012}, [3]float64{w * 0.11, h * 0.055, d * 0.015})
	}

	// Rear bumper bar, mudflaps & taillights.
	rearZ := frameZMin - d*0.01
	mdmptAddBox(mats.frame, [3]float64{0, railY - railH*0.35, rearZ}, [3]float64{w * 0.88, h * 0.075, d * 0.035})
	for _, sgn := range []float64{-1, 1} {
		// Mudflaps behind rear tandem tires.
		mdmptAddBox(mats.rubber, [3]float64{sgn * w * 0.34, axleY * 0.82, frameZMin + d*0.02}, [3]float64{tireW * 2.05, axleY * 0.85, d * 0.012})
		// Taillights.
		mdmptAddBox(mats.taillight, [3]float64{sgn * w * 0.32, railY - railH*0.35, rearZ - d*0.02}, [3]float64{w * 0.12, h * 0.045, d * 0.015})
	}

	// Side fuel tanks & boarding steps between front axle and tandem axles.
	tankY := railY - railH*0.45
	tankZ := d * 0.075
	for _, sgn := range []float64{-1, 1} {
		mdmptAddCylinder(mats.chrome, [3]float64{sgn * (railX + w*0.14), tankY, tankZ - d*0.085}, [3]float64{sgn * (railX + w*0.14), tankY, tankZ + d*0.085}, h*0.085, 14)
		// Boarding step under cab door.
		mdmptAddBox(mats.frame, [3]float64{sgn * (w * 0.43), axleY * 0.92, d * 0.21}, [3]float64{w * 0.10, h * 0.025, d * 0.11})
		mdmptAddBox(mats.frame, [3]float64{sgn * (w * 0.42), axleY * 1.15, d * 0.21}, [3]float64{w * 0.09, h * 0.025, d * 0.11})
	}

	// Conventional forward engine hood (sloped) + wheel fenders + chrome grille.
	hoodBaseY := railY + railH*0.5
	hoodTopRearY := hoodBaseY + h*0.30
	hoodTopFrontY := hoodBaseY + h*0.24
	hoodZRear := d * 0.285
	hoodZFront := d * 0.465
	hoodW := w * 0.62
	mdmptAddSlopedBox(mats.paint, hoodW, hoodZRear, hoodZFront, hoodBaseY, hoodTopRearY, hoodTopFrontY)

	// Front fenders arching over front wheels.
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.paint, [3]float64{sgn * w * 0.39, hoodBaseY + h*0.10, zFrontAxle + d*0.02}, [3]float64{w * 0.19, h * 0.06, d * 0.19})
		mdmptAddBox(mats.frame, [3]float64{sgn * w * 0.40, hoodBaseY + h*0.04, zFrontAxle - d*0.08}, [3]float64{w * 0.18, h * 0.14, d * 0.025})
	}

	// Chrome radiator grille surround and horizontal slats.
	grilleH := (hoodTopFrontY - hoodBaseY) * 0.84
	grilleYC := hoodBaseY + (hoodTopFrontY-hoodBaseY)*0.50
	mdmptAddBox(mats.chrome, [3]float64{0, grilleYC, hoodZFront + d*0.006}, [3]float64{hoodW * 0.80, grilleH, d * 0.016})
	mdmptAddBox(mats.frame, [3]float64{0, grilleYC, hoodZFront + d*0.010}, [3]float64{hoodW * 0.72, grilleH * 0.84, d * 0.014})
	for i := 0; i < 6; i++ {
		sy := grilleYC - grilleH*0.36 + float64(i)*(grilleH*0.72/5.0)
		mdmptAddBox(mats.chrome, [3]float64{0, sy, hoodZFront + d*0.016}, [3]float64{hoodW * 0.74, grilleH * 0.055, d * 0.012})
	}

	// Cab body behind hood.
	cabZRear := d * 0.11
	cabZFront := hoodZRear
	cabZC := 0.5 * (cabZRear + cabZFront)
	cabLen := cabZFront - cabZRear
	cabW := w * 0.82
	cabTopY := hoodBaseY + h*0.58
	cabLowerTopY := hoodTopRearY + h*0.03
	// Lower cab shell.
	mdmptAddBox(mats.paint, [3]float64{0, 0.5 * (hoodBaseY + cabLowerTopY), cabZC}, [3]float64{cabW, cabLowerTopY - hoodBaseY, cabLen})
	// Upper greenhouse (pillars & roof).
	glassH := cabTopY - cabLowerTopY - h*0.06
	glassYC := cabLowerTopY + glassH*0.5
	mdmptAddBox(mats.glass, [3]float64{0, glassYC, cabZC}, [3]float64{cabW * 0.94, glassH, cabLen * 0.90})
	// Corner A/B pillars in paint.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdmptAddBox(mats.paint, [3]float64{sx * cabW * 0.46, glassYC, cabZC + sz*cabLen*0.44}, [3]float64{cabW * 0.08, glassH + h*0.02, cabLen * 0.12})
		}
	}
	// Cab roof & sun visor.
	mdmptAddBox(mats.paint, [3]float64{0, cabTopY - h*0.03, cabZC}, [3]float64{cabW * 1.01, h * 0.065, cabLen * 1.02})
	mdmptAddBox(mats.frame, [3]float64{0, cabTopY - h*0.04, cabZFront + d*0.025}, [3]float64{cabW * 0.96, h * 0.03, d * 0.055})

	// Side mirrors on chrome brackets.
	for _, sgn := range []float64{-1, 1} {
		mx := sgn * (cabW*0.5 + w*0.095)
		mdmptAddCylinder(mats.chrome, [3]float64{sgn * cabW * 0.49, glassYC + glassH*0.32, cabZFront - cabLen*0.18}, [3]float64{mx, glassYC + glassH*0.32, cabZFront - cabLen*0.18}, w*0.010, 8)
		mdmptAddCylinder(mats.chrome, [3]float64{sgn * cabW * 0.49, glassYC - glassH*0.32, cabZFront - cabLen*0.18}, [3]float64{mx, glassYC - glassH*0.32, cabZFront - cabLen*0.18}, w*0.010, 8)
		mdmptAddBox(mats.frame, [3]float64{mx, glassYC, cabZFront - cabLen*0.18}, [3]float64{w * 0.035, glassH * 0.65, d * 0.032})
	}

	// Amber roof warning beacon.
	beaconBaseY := cabTopY + h*0.005
	mdmptAddCylinder(mats.frame, [3]float64{0, beaconBaseY, cabZC}, [3]float64{0, beaconBaseY + h*0.03, cabZC}, w*0.055, 12)
	mdmptAddCylinder(mats.beacon, [3]float64{0, beaconBaseY + h*0.03, cabZC}, [3]float64{0, beaconBaseY + h*0.095, cabZC}, w*0.048, 12)

	// Vertical chrome exhaust stack behind right side of cab.
	exX := cabW*0.5 + w*0.055
	exZ := cabZRear - d*0.025
	mdmptAddCylinder(mats.chrome, [3]float64{exX, railY, exZ}, [3]float64{exX, cabTopY + h*0.12, exZ}, w*0.036, 12)
	mdmptAddCylinder(mats.frame, [3]float64{exX, hoodBaseY + h*0.05, exZ}, [3]float64{exX, cabLowerTopY + h*0.06, exZ}, w*0.050, 12)
	mdmptAddCylinder(mats.chrome, [3]float64{exX, cabTopY + h*0.11, exZ}, [3]float64{exX + w*0.035, cabTopY + h*0.16, exZ - d*0.015}, w*0.034, 12)

	// --- Tipping Ribbed Dump Bed + Optional Cargo ---
	bedBaseY := railY + railH*0.55
	bedZRear := -d * 0.47
	bedZFront := cabZRear - d*0.055
	bedW := w * 0.94
	bedH := h * 0.42
	pivot := [3]float64{0, bedBaseY, -d * 0.42}
	tipRad := tip * (42.0 * math.Pi / 180.0)

	// Rear hinge brackets on chassis.
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, pivot[1], pivot[2]}, [3]float64{railW * 1.4, railH * 1.1, d * 0.055})
	}

	// Snapshot vertex counts so the entire dump bed + cargo rotates cleanly around pivot.
	bedSnap := mats.snapshotCounts()

	mdmptBuildRibbedBed(mats, bedW, bedZRear, bedZFront, bedBaseY, bedH, 5, true, true, loaded, rng)

	mats.rotateSince(bedSnap, pivot, tipRad)

	// Telescoping chrome hydraulic hoist cylinder connecting chassis to tilted bed underside.
	hoistBase := [3]float64{0, railY - railH*0.2, bedZFront - d*0.04}
	hoistAttachLocal := [3]float64{0, bedBaseY + bedH*0.20, bedZFront - d*0.02}
	hoistAttachWorld := mdmptRotTipPt(hoistAttachLocal, pivot, tipRad)
	mdmptAddHydraulicRam(mats, hoistBase, hoistAttachWorld, w*0.052)
}

// --- Style 2: Colossal Open-Pit Mining Haul Truck ---

func mdmptBuildMining(mats *mdmptMatSet, w, d, h, tip float64, loaded bool, rng *mdmptRNG) {
	// Massive off-road tires dominate the silhouette.
	wheelR := math.Min(h*0.27, d*0.155)
	tireW := w * 0.165
	dualGap := tireW * 0.12
	axleY := wheelR
	railY := axleY + wheelR*0.26
	railH := h * 0.11
	railW := w * 0.085
	railX := w * 0.20

	zFrontAxle := d * 0.28
	zRearAxle := -d * 0.24

	// Deep boxed heavy main frame rails.
	frameZMin := -d * 0.44
	frameZMax := d * 0.46
	frameZC := 0.5 * (frameZMin + frameZMax)
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, railY, frameZC}, [3]float64{railW, railH, frameZMax - frameZMin})
	}
	for _, cz := range []float64{frameZMin + 0.05*d, zRearAxle, 0.02 * d, zFrontAxle, frameZMax - 0.04*d} {
		mdmptAddBox(mats.frame, [3]float64{0, railY, cz}, [3]float64{railX*2 + railW, railH * 0.85, d * 0.045})
	}

	// Giant axles & planetary hub housings.
	mdmptAddCylinder(mats.frame, [3]float64{-w * 0.40, axleY, zFrontAxle}, [3]float64{w * 0.40, axleY, zFrontAxle}, wheelR*0.20, 14)
	mdmptAddCylinder(mats.frame, [3]float64{-w * 0.40, axleY, zRearAxle}, [3]float64{w * 0.40, axleY, zRearAxle}, wheelR*0.24, 14)
	mdmptAddBox(mats.frame, [3]float64{0, axleY, zRearAxle}, [3]float64{w * 0.24, wheelR * 0.52, wheelR * 0.52})

	// 2 colossal front tires + 4 colossal dual rear tires.
	for _, sgn := range []float64{-1, 1} {
		mdmptAddWheel(mats, [3]float64{sgn * (w*0.48 - tireW*0.52), axleY, zFrontAxle}, wheelR, tireW, 20, false, sgn)
		mdmptAddWheel(mats, [3]float64{sgn * (w*0.48 - tireW*0.52), axleY, zRearAxle}, wheelR, tireW*0.92, 20, true, sgn, dualGap)
	}

	// Towering engine/radiator bay & front upper catwalk deck.
	deckY := axleY + wheelR*1.08
	deckZFront := d * 0.47
	deckZRear := d * 0.14
	deckZC := 0.5 * (deckZFront + deckZRear)
	deckLen := deckZFront - deckZRear

	// Lower engine bay box & giant radiator grille.
	engH := deckY - (railY - railH*0.3)
	engYC := (railY - railH*0.3) + engH*0.5
	mdmptAddBox(mats.paint, [3]float64{0, engYC, deckZC - d*0.02}, [3]float64{w * 0.56, engH, deckLen * 0.90})
	mdmptAddBox(mats.frame, [3]float64{0, engYC, deckZFront - d*0.02}, [3]float64{w * 0.46, engH * 0.80, d * 0.04})
	for i := 0; i < 7; i++ {
		sy := engYC - engH*0.32 + float64(i)*(engH*0.64/6.0)
		mdmptAddBox(mats.chrome, [3]float64{0, sy, deckZFront + d*0.002}, [3]float64{w * 0.44, engH * 0.04, d * 0.015})
	}

	// Upper full-width catwalk deck slab.
	mdmptAddBox(mats.frame, [3]float64{0, deckY, deckZC}, [3]float64{w * 0.96, h * 0.04, deckLen})

	// Heavy front bumper + quad headlights + rear bumper/taillights.
	bumperY := railY - railH*0.15
	mdmptAddBox(mats.frame, [3]float64{0, bumperY, deckZFront + d*0.02}, [3]float64{w * 0.72, h * 0.09, d * 0.05})
	for _, sx := range []float64{-1, 1} {
		mdmptAddBox(mats.headlight, [3]float64{sx * w * 0.24, bumperY + h*0.01, deckZFront + d*0.048}, [3]float64{w * 0.08, h * 0.045, d * 0.016})
		mdmptAddBox(mats.headlight, [3]float64{sx * w * 0.36, deckY - h*0.05, deckZFront + d*0.008}, [3]float64{w * 0.08, h * 0.045, d * 0.016})
		mdmptAddBox(mats.taillight, [3]float64{sx * w * 0.28, railY, frameZMin - d*0.01}, [3]float64{w * 0.10, h * 0.05, d * 0.018})
	}

	// Diagonal front access staircase climbing across radiator face to upper deck.
	stairSteps := 7
	x0, y0 := w*0.34, bumperY+h*0.06
	x1, y1 := -w*0.26, deckY-h*0.02
	stairZ := deckZFront + d*0.035
	mdmptAddCylinder(mats.frame, [3]float64{x0, y0, stairZ}, [3]float64{x1, y1, stairZ}, w*0.012, 8)
	mdmptAddCylinder(mats.frame, [3]float64{x0, y0 + h*0.16, stairZ + d*0.02}, [3]float64{x1, y1 + h*0.16, stairZ + d*0.02}, w*0.009, 8)
	for i := 0; i < stairSteps; i++ {
		t := (float64(i) + 0.5) / float64(stairSteps)
		sx := x0 + (x1-x0)*t
		sy := y0 + (y1-y0)*t
		mdmptAddBox(mats.frame, [3]float64{sx, sy, stairZ}, [3]float64{w * 0.11, h * 0.018, d * 0.032})
	}

	// Upper deck safety handrails around front and right side.
	railTopY := deckY + h*0.18
	mdmptAddCylinder(mats.frame, [3]float64{-w * 0.46, railTopY, deckZFront - d*0.01}, [3]float64{w * 0.46, railTopY, deckZFront - d*0.01}, w*0.009, 8)
	mdmptAddCylinder(mats.frame, [3]float64{w * 0.46, railTopY, deckZFront - d*0.01}, [3]float64{w * 0.46, railTopY, deckZRear + d*0.02}, w*0.009, 8)
	for _, px := range []float64{-w * 0.46, -w * 0.15, w * 0.16, w * 0.46} {
		mdmptAddCylinder(mats.frame, [3]float64{px, deckY + h*0.02, deckZFront - d*0.01}, [3]float64{px, railTopY, deckZFront - d*0.01}, w*0.009, 8)
	}
	mdmptAddCylinder(mats.frame, [3]float64{w * 0.46, deckY + h*0.02, deckZRear + d*0.02}, [3]float64{w * 0.46, railTopY, deckZRear + d*0.02}, w*0.009, 8)

	// Offset top-left operator cab perched on the upper deck.
	cabW := w * 0.36
	cabH := h * 0.30
	cabLen := deckLen * 0.78
	cabXC := -w * 0.26
	cabZC := deckZC - d*0.01
	cabBaseY := deckY + h*0.02
	cabTopY := cabBaseY + cabH
	// Lower cab tub.
	mdmptAddBox(mats.paint, [3]float64{cabXC, cabBaseY + cabH*0.24, cabZC}, [3]float64{cabW, cabH * 0.48, cabLen})
	// Panoramic tinted glass wrap.
	mdmptAddBox(mats.glass, [3]float64{cabXC, cabBaseY + cabH*0.66, cabZC}, [3]float64{cabW * 0.94, cabH * 0.40, cabLen * 0.90})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdmptAddBox(mats.paint, [3]float64{cabXC + sx*cabW*0.45, cabBaseY + cabH*0.66, cabZC + sz*cabLen*0.44}, [3]float64{cabW * 0.09, cabH * 0.42, cabLen * 0.11})
		}
	}
	// Cab roof & dual amber beacons.
	mdmptAddBox(mats.paint, [3]float64{cabXC, cabTopY - cabH*0.07, cabZC}, [3]float64{cabW * 1.04, cabH * 0.14, cabLen * 1.04})
	for _, sx := range []float64{-0.28, 0.28} {
		bx := cabXC + sx*cabW
		mdmptAddCylinder(mats.frame, [3]float64{bx, cabTopY, cabZC}, [3]float64{bx, cabTopY + h*0.025, cabZC}, w*0.025, 10)
		mdmptAddCylinder(mats.beacon, [3]float64{bx, cabTopY + h*0.025, cabZC}, [3]float64{bx, cabTopY + h*0.075, cabZC}, w*0.022, 10)
	}

	// Air-cleaner canisters & twin chrome exhaust stacks on the right side of the upper deck.
	for _, dzOff := range []float64{-0.06, 0.04} {
		mdmptAddCylinder(mats.frame, [3]float64{w * 0.24, deckY + h*0.02, deckZC + dzOff*d}, [3]float64{w * 0.24, deckY + h*0.20, deckZC + dzOff*d}, w*0.055, 12)
	}
	for _, exX := range []float64{w * 0.08, w * 0.15} {
		mdmptAddCylinder(mats.chrome, [3]float64{exX, railY + railH*0.3, deckZRear + d*0.03}, [3]float64{exX, cabTopY + h*0.05, deckZRear + d*0.03}, w*0.024, 10)
	}

	// --- Colossal Deep-Ribbed Mining Rock-Body Bed with Canopy Overhang ---
	bedBaseY := railY + railH*0.58
	bedZRear := -d * 0.49
	bedZFront := deckZRear - d*0.02
	bedW := w * 0.98
	bedH := h * 0.46
	pivot := [3]float64{0, bedBaseY, -d * 0.38}
	tipRad := tip * (45.0 * math.Pi / 180.0)

	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, pivot[1], pivot[2]}, [3]float64{railW * 1.5, railH * 1.1, d * 0.065})
	}

	bedSnap := mats.snapshotCounts()

	mdmptBuildRibbedBed(mats, bedW, bedZRear, bedZFront, bedBaseY, bedH, 6, false, true, loaded, rng)
	// Oversized mining canopy overhang extending far forward over the operator cab and deck.
	canopyLen := deckLen * 0.92
	canopyZFront := bedZFront + canopyLen
	canopyY := bedBaseY + bedH + h*0.03
	mdmptAddBox(mats.paint, [3]float64{0, canopyY, 0.5 * (bedZFront + canopyZFront)}, [3]float64{bedW * 0.98, h * 0.055, canopyLen})
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.paint, [3]float64{sgn * bedW * 0.46, canopyY - h*0.04, 0.5 * (bedZFront + canopyZFront)}, [3]float64{bedW * 0.05, h * 0.07, canopyLen * 0.92})
	}

	mats.rotateSince(bedSnap, pivot, tipRad)

	// Twin massive telescoping chrome hydraulic hoist rams.
	for _, sgn := range []float64{-1, 1} {
		hoistBase := [3]float64{sgn * railX * 0.95, railY - railH*0.1, zRearAxle + d*0.18}
		hoistAttachLocal := [3]float64{sgn * railX * 0.95, bedBaseY + bedH*0.18, zRearAxle + d*0.24}
		hoistAttachWorld := mdmptRotTipPt(hoistAttachLocal, pivot, tipRad)
		mdmptAddHydraulicRam(mats, hoistBase, hoistAttachWorld, w*0.034)
	}
}

// --- Style 3: 6x6 Articulated Off-Road Quarry Hauler ---

func mdmptBuildArticulated(mats *mdmptMatSet, w, d, h, tip float64, loaded bool, rng *mdmptRNG) {
	wheelR := math.Min(h*0.235, d*0.088)
	tireW := w * 0.21
	axleY := wheelR
	railY := axleY + wheelR*0.32
	railH := h * 0.09
	railW := w * 0.08
	railX := w * 0.19

	zFrontAxle := d * 0.34
	zHitch := d * 0.13
	zMidAxle := -d * 0.14
	zRearAxle := -d * 0.34

	// Front tractor chassis frame.
	frontZMin := zHitch + d*0.035
	frontZMax := d * 0.48
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX * 0.85, railY, 0.5 * (frontZMin + frontZMax)}, [3]float64{railW, railH, frontZMax - frontZMin})
	}
	// Rear trailer chassis frame.
	rearZMin := -d * 0.46
	rearZMax := zHitch - d*0.035
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, railY, 0.5 * (rearZMin + rearZMax)}, [3]float64{railW, railH, rearZMax - rearZMin})
	}
	for _, cz := range []float64{rearZMin + 0.05*d, zRearAxle, zMidAxle, rearZMax - 0.04*d, zFrontAxle, frontZMax - 0.03*d} {
		mdmptAddBox(mats.frame, [3]float64{0, railY, cz}, [3]float64{railX*2 + railW, railH * 0.8, d * 0.032})
	}

	// Heavy oscillating articulation pivot hitch joint (yoke, kingpin, twin steering rams).
	mdmptAddBox(mats.frame, [3]float64{0, railY, zHitch}, [3]float64{w * 0.30, railH * 1.45, d * 0.095})
	mdmptAddCylinder(mats.chrome, [3]float64{0, railY - railH*0.95, zHitch}, [3]float64{0, railY + railH*1.15, zHitch}, w*0.068, 14)
	for _, sgn := range []float64{-1, 1} {
		mdmptAddHydraulicRam(mats,
			[3]float64{sgn * w * 0.22, railY, zHitch + d*0.08},
			[3]float64{sgn * w * 0.24, railY, zHitch - d*0.08},
			w*0.024)
	}

	// 6x6 wide off-road single tires & axles.
	for _, az := range []float64{zFrontAxle, zMidAxle, zRearAxle} {
		mdmptAddCylinder(mats.frame, [3]float64{-w * 0.38, axleY, az}, [3]float64{w * 0.38, axleY, az}, wheelR*0.18, 12)
		for _, sgn := range []float64{-1, 1} {
			mdmptAddWheel(mats, [3]float64{sgn * (w*0.5 - tireW*0.52), axleY, az}, wheelR, tireW, 18, false, sgn)
		}
	}

	// Tractor front brush-guard bumper, headlights & rear taillights.
	bumperZ := frontZMax + d*0.012
	mdmptAddBox(mats.frame, [3]float64{0, railY, bumperZ}, [3]float64{w * 0.86, h * 0.12, d * 0.045})
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.headlight, [3]float64{sgn * w * 0.30, railY + h*0.04, bumperZ + d*0.024}, [3]float64{w * 0.11, h * 0.045, d * 0.015})
		mdmptAddBox(mats.taillight, [3]float64{sgn * w * 0.28, railY, rearZMin - d*0.01}, [3]float64{w * 0.10, h * 0.042, d * 0.015})
	}

	// Narrow forward tractor hood (sloped) + radiator grille + side fenders.
	hoodBaseY := railY + railH*0.5
	hoodZRear := d * 0.33
	hoodZFront := d * 0.47
	hoodW := w * 0.56
	mdmptAddSlopedBox(mats.paint, hoodW, hoodZRear, hoodZFront, hoodBaseY, hoodBaseY+h*0.30, hoodBaseY+h*0.21)
	mdmptAddBox(mats.frame, [3]float64{0, hoodBaseY + h*0.11, hoodZFront + d*0.005}, [3]float64{hoodW * 0.78, h * 0.16, d * 0.015})
	for i := 0; i < 5; i++ {
		sy := hoodBaseY + h*0.05 + float64(i)*(h*0.12/4.0)
		mdmptAddBox(mats.chrome, [3]float64{0, sy, hoodZFront + d*0.012}, [3]float64{hoodW * 0.74, h * 0.015, d * 0.012})
	}
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * w * 0.38, hoodBaseY + h*0.06, zFrontAxle}, [3]float64{w * 0.22, h * 0.045, d * 0.18})
	}

	// Narrow tall forward operator cab.
	cabZRear := zHitch + d*0.05
	cabZFront := hoodZRear
	cabZC := 0.5 * (cabZRear + cabZFront)
	cabLen := cabZFront - cabZRear
	cabW := w * 0.62
	cabTopY := hoodBaseY + h*0.58
	cabMidY := hoodBaseY + h*0.28
	mdmptAddBox(mats.paint, [3]float64{0, 0.5 * (hoodBaseY + cabMidY), cabZC}, [3]float64{cabW, cabMidY - hoodBaseY, cabLen})
	glassH := cabTopY - cabMidY - h*0.055
	glassYC := cabMidY + glassH*0.5
	mdmptAddBox(mats.glass, [3]float64{0, glassYC, cabZC}, [3]float64{cabW * 0.93, glassH, cabLen * 0.90})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mdmptAddBox(mats.paint, [3]float64{sx * cabW * 0.45, glassYC, cabZC + sz*cabLen*0.44}, [3]float64{cabW * 0.09, glassH + h*0.02, cabLen * 0.12})
		}
	}
	mdmptAddBox(mats.paint, [3]float64{0, cabTopY - h*0.028, cabZC}, [3]float64{cabW * 1.04, h * 0.058, cabLen * 1.04})

	// Side mirrors & boarding ladder on left side.
	for _, sgn := range []float64{-1, 1} {
		mx := sgn * (cabW*0.5 + w*0.08)
		mdmptAddCylinder(mats.chrome, [3]float64{sgn * cabW * 0.48, glassYC + glassH*0.25, cabZFront - cabLen*0.20}, [3]float64{mx, glassYC + glassH*0.25, cabZFront - cabLen*0.20}, w*0.009, 8)
		mdmptAddBox(mats.frame, [3]float64{mx, glassYC, cabZFront - cabLen*0.20}, [3]float64{w * 0.032, glassH * 0.58, d * 0.028})
	}
	// Amber roof warning beacon & chrome vertical exhaust stack.
	mdmptAddCylinder(mats.frame, [3]float64{0, cabTopY, cabZC}, [3]float64{0, cabTopY + h*0.028, cabZC}, w*0.048, 12)
	mdmptAddCylinder(mats.beacon, [3]float64{0, cabTopY + h*0.028, cabZC}, [3]float64{0, cabTopY + h*0.088, cabZC}, w*0.042, 12)
	exX := cabW*0.5 + w*0.055
	exZ := cabZRear - d*0.01
	mdmptAddCylinder(mats.chrome, [3]float64{exX, railY, exZ}, [3]float64{exX, cabTopY + h*0.10, exZ}, w*0.030, 12)

	// --- Sculpted Tapered Rear Dump Trough + Optional Cargo ---
	bedBaseY := railY + railH*0.55
	bedZRear := -d * 0.48
	bedZFront := zHitch - d*0.05
	bedW := w * 0.94
	bedH := h * 0.40
	pivot := [3]float64{0, bedBaseY, -d * 0.40}
	tipRad := tip * (48.0 * math.Pi / 180.0)

	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * railX, pivot[1], pivot[2]}, [3]float64{railW * 1.4, railH * 1.1, d * 0.055})
	}

	bedSnap := mats.snapshotCounts()

	mdmptBuildArticulatedTrough(mats, bedW, bedZRear, bedZFront, bedBaseY, bedH, loaded, rng)

	mats.rotateSince(bedSnap, pivot, tipRad)

	// Twin angled chrome hydraulic hoist cylinders between trailer frame and trough sides.
	for _, sgn := range []float64{-1, 1} {
		hoistBase := [3]float64{sgn * railX * 1.12, railY - railH*0.1, zMidAxle + d*0.12}
		hoistAttachLocal := [3]float64{sgn * railX * 1.18, bedBaseY + bedH*0.26, zMidAxle + d*0.18}
		hoistAttachWorld := mdmptRotTipPt(hoistAttachLocal, pivot, tipRad)
		mdmptAddHydraulicRam(mats, hoistBase, hoistAttachWorld, w*0.032)
	}
}

// --- Shared Structural Builders (Dump Beds, Cargo, Wheels, Hydraulic Rams) ---

func mdmptBuildRibbedBed(mats *mdmptMatSet, bedW, zRear, zFront, baseY, bedH float64, ribCount int, withTailgate, withCanopy, loaded bool, rng *mdmptRNG) {
	bedLen := zFront - zRear
	bedZC := 0.5 * (zRear + zFront)
	floorT := bedH * 0.11
	wallT := bedW * 0.048

	// Bed floor & longitudinal under-bed subframe runners.
	mdmptAddBox(mats.paint, [3]float64{0, baseY + floorT*0.5, bedZC}, [3]float64{bedW, floorT, bedLen})
	for _, sgn := range []float64{-1, 1} {
		mdmptAddBox(mats.frame, [3]float64{sgn * bedW * 0.24, baseY - floorT*0.35, bedZC}, [3]float64{bedW * 0.06, floorT * 0.75, bedLen * 0.92})
	}

	// Left and right side walls + top lip rails + external vertical ribs.
	wallH := bedH - floorT
	wallYC := baseY + floorT + wallH*0.5
	for _, sgn := range []float64{-1, 1} {
		wx := sgn * (bedW*0.5 - wallT*0.5)
		mdmptAddBox(mats.paint, [3]float64{wx, wallYC, bedZC}, [3]float64{wallT, wallH, bedLen})
		// Top rail lip.
		mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 - wallT*0.25), baseY + bedH, bedZC}, [3]float64{wallT * 1.45, floorT * 0.72, bedLen * 1.01})
		// External vertical structural ribs.
		for i := 0; i < ribCount; i++ {
			t := float64(i) / float64(ribCount-1)
			rz := zRear + bedLen*0.06 + t*(bedLen*0.88)
			mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 + wallT*0.22), wallYC, rz}, [3]float64{wallT * 0.55, wallH * 0.96, bedLen * 0.032})
		}
		// Horizontal mid-wall stiffener bar.
		mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 + wallT*0.14), wallYC, bedZC}, [3]float64{wallT * 0.35, wallH * 0.12, bedLen * 0.96})
	}

	// Front bulkhead wall.
	mdmptAddBox(mats.paint, [3]float64{0, wallYC, zFront - wallT*0.5}, [3]float64{bedW, wallH, wallT})

	// Optional forward cab-protector canopy lip.
	if withCanopy {
		canopyLen := bedLen * 0.16
		mdmptAddBox(mats.paint, [3]float64{0, baseY + bedH + floorT*0.2, zFront + canopyLen*0.42}, [3]float64{bedW * 0.94, floorT * 0.65, canopyLen})
	}

	// Optional hinged rear tailgate.
	if withTailgate {
		mdmptAddBox(mats.paint, [3]float64{0, wallYC, zRear + wallT*0.5}, [3]float64{bedW * 0.92, wallH * 0.94, wallT})
		for _, sgn := range []float64{-1, 1} {
			mdmptAddBox(mats.frame, [3]float64{sgn * bedW * 0.44, baseY + bedH - floorT*0.3, zRear}, [3]float64{wallT * 0.8, floorT * 1.2, wallT * 1.3})
		}
	} else {
		// Sloped ducktail chute lip at rear for mining rock body.
		mdmptAddSlopedBox(mats.paint, bedW*0.92, zRear+bedLen*0.08, zRear-bedLen*0.05, baseY, baseY+floorT*1.1, baseY+floorT*2.2)
	}

	if loaded {
		mdmptAddCargoMound(mats.cargo, bedW-wallT*2.2, zRear+wallT*1.4, zFront-wallT*1.4, baseY+floorT*0.95, bedH*0.92, bedH*0.38, rng)
	}
}

func mdmptBuildArticulatedTrough(mats *mdmptMatSet, bedW, zRear, zFront, baseY, bedH float64, loaded bool, rng *mdmptRNG) {
	bedLen := zFront - zRear
	bedZC := 0.5 * (zRear + zFront)
	floorT := bedH * 0.11
	wallT := bedW * 0.048
	botW := bedW * 0.72

	// Narrower floor + angled V-chute side walls.
	mdmptAddBox(mats.paint, [3]float64{0, baseY + floorT*0.5, bedZC}, [3]float64{botW, floorT, bedLen})
	for _, sgn := range []float64{-1, 1} {
		// Lower flared skirt from botW/2 out to bedW/2.
		p0 := [3]float64{sgn * botW * 0.5, baseY, zRear}
		p1 := [3]float64{sgn * botW * 0.5, baseY, zFront}
		p2 := [3]float64{sgn * bedW * 0.5, baseY + bedH*0.42, zFront}
		p3 := [3]float64{sgn * bedW * 0.5, baseY + bedH*0.42, zRear}
		mdmptAddThickQuad(mats.paint, p0, p1, p2, p3, wallT, sgn)

		// Upper vertical side walls.
		upH := bedH * 0.58
		upYC := baseY + bedH*0.42 + upH*0.5
		mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 - wallT*0.5), upYC, bedZC}, [3]float64{wallT, upH, bedLen})
		// Top rail lip.
		mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 - wallT*0.2), baseY + bedH, bedZC}, [3]float64{wallT * 1.4, floorT * 0.7, bedLen * 1.01})
		// External box ribs.
		for i := 0; i < 5; i++ {
			t := float64(i) / 4.0
			rz := zRear + bedLen*0.08 + t*(bedLen*0.84)
			mdmptAddBox(mats.paint, [3]float64{sgn * (bedW*0.5 + wallT*0.2), upYC, rz}, [3]float64{wallT * 0.55, upH * 0.96, bedLen * 0.036})
		}
	}

	// Front spill-guard bulkhead.
	mdmptAddBox(mats.paint, [3]float64{0, baseY + bedH*0.58, zFront - wallT*0.5}, [3]float64{bedW * 0.94, bedH * 0.96, wallT})
	// Rear ducktail chute lip.
	mdmptAddSlopedBox(mats.paint, botW*0.98, zRear+bedLen*0.09, zRear-bedLen*0.06, baseY, baseY+floorT*1.1, baseY+floorT*2.5)

	if loaded {
		mdmptAddCargoMound(mats.cargo, bedW*0.82, zRear+bedLen*0.10, zFront-wallT*1.5, baseY+floorT*1.2, bedH*0.84, bedH*0.36, rng)
	}
}

func mdmptAddCargoMound(sub *mdmptSubmesh, width, zMin, zMax, baseY, fillH, peakExtra float64, rng *mdmptRNG) {
	nx, nz := 8, 12
	grid := make([][][3]float64, nx+1)
	for ix := 0; ix <= nx; ix++ {
		u := float64(ix)/float64(nx)*2.0 - 1.0 // -1..1
		grid[ix] = make([][3]float64, nz+1)
		for iz := 0; iz <= nz; iz++ {
			v := float64(iz)/float64(nz)*2.0 - 1.0 // -1..1
			x := u * width * 0.5
			z := zMin + (float64(iz)/float64(nz))*(zMax-zMin)
			// Smooth dome profile that drops cleanly to bed walls at edges.
			edge := math.Max(0, 1.0-u*u) * math.Max(0, 1.0-v*v)
			jitter := (rng.float64()*2.0 - 1.0) * peakExtra * 0.22 * edge
			y := baseY + fillH*0.65 + (fillH*0.35+peakExtra)*math.Pow(edge, 0.72) + jitter
			if ix == 0 || ix == nx || iz == 0 || iz == nz {
				y = baseY + fillH*0.58
			}
			grid[ix][iz] = [3]float64{x, y, z}
		}
	}
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			p00 := grid[ix][iz]
			p10 := grid[ix+1][iz]
			p11 := grid[ix+1][iz+1]
			p01 := grid[ix][iz+1]
			// Outward (+Y) winding.
			sub.addFlatQuad(p00, p01, p11, p10, 0.8)
		}
	}
}

func mdmptAddHydraulicRam(mats *mdmptMatSet, base, tip [3]float64, radius float64) {
	axis := mdmptSub3(tip, base)
	totalLen := mdmptLen3(axis)
	if totalLen < 1e-6 {
		return
	}
	dir := [3]float64{axis[0] / totalLen, axis[1] / totalLen, axis[2] / totalLen}
	mid := [3]float64{
		base[0] + dir[0]*totalLen*0.54,
		base[1] + dir[1]*totalLen*0.54,
		base[2] + dir[2]*totalLen*0.54,
	}
	// Outer painted/gunmetal hydraulic sleeve (lower half).
	mdmptAddCylinder(mats.frame, base, mid, radius, 12)
	// Inner polished chrome telescoping piston rod (upper half).
	mdmptAddCylinder(mats.chrome, mid, tip, radius*0.68, 12)
}

func mdmptAddWheel(mats *mdmptMatSet, outerCenter [3]float64, radius, tireW float64, lugCount int, isDual bool, sideSign float64, dualGapOpt ...float64) {
	dualGap := tireW * 0.14
	if len(dualGapOpt) > 0 {
		dualGap = dualGapOpt[0]
	}
	offsets := []float64{0}
	if isDual {
		offsets = []float64{0, -sideSign * (tireW + dualGap)}
	}
	for idx, dx := range offsets {
		cx := outerCenter[0] + dx
		cy := outerCenter[1]
		cz := outerCenter[2]
		// Main rubber tire drum along X.
		mdmptAddCylinder(mats.rubber, [3]float64{cx - tireW*0.48, cy, cz}, [3]float64{cx + tireW*0.48, cy, cz}, radius*0.955, 20)
		// Slightly narrower shoulder tread band.
		mdmptAddCylinder(mats.rubber, [3]float64{cx - tireW*0.42, cy, cz}, [3]float64{cx + tireW*0.42, cy, cz}, radius*0.98, 20)

		// Deep-tread rubber lug blocks around perimeter.
		lugH := radius * 0.045
		lugChord := (2.0 * math.Pi * radius / float64(lugCount)) * 0.44
		for i := 0; i < lugCount; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(lugCount)
			ca, sa := math.Cos(ang), math.Sin(ang)
			mdmptAddRotatedBoxX(mats.rubber,
				[3]float64{cx, cy + ca*(radius-lugH*0.5), cz + sa*(radius-lugH*0.5)},
				[3]float64{tireW * 0.86, lugH, lugChord},
				ang)
		}

		// Painted steel rim disc & hub on outer-facing tire (and inner rim disc).
		rimR := radius * 0.56
		mdmptAddCylinder(mats.rim, [3]float64{cx - tireW*0.49, cy, cz}, [3]float64{cx + tireW*0.49, cy, cz}, rimR, 16)
		if idx == 0 {
			hubX0 := cx + sideSign*tireW*0.46
			hubX1 := cx + sideSign*tireW*0.54
			mdmptAddCylinder(mats.frame, [3]float64{hubX0, cy, cz}, [3]float64{hubX1, cy, cz}, rimR*0.42, 12)
			// Wheel lug bolts.
			boltR := rimR * 0.68
			for b := 0; b < 8; b++ {
				ang := float64(b) * 2.0 * math.Pi / 8.0
				by := cy + math.Cos(ang)*boltR
				bz := cz + math.Sin(ang)*boltR
				mdmptAddCylinder(mats.chrome, [3]float64{hubX0, by, bz}, [3]float64{hubX0 + sideSign*tireW*0.05, by, bz}, rimR*0.055, 6)
			}
		}
	}
}

// --- Primitive Geometry Builders ---

func mdmptAddBox(sub *mdmptSubmesh, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	cx, cy, cz := center[0], center[1], center[2]
	p000 := [3]float64{cx - hx, cy - hy, cz - hz}
	p100 := [3]float64{cx + hx, cy - hy, cz - hz}
	p110 := [3]float64{cx + hx, cy + hy, cz - hz}
	p010 := [3]float64{cx - hx, cy + hy, cz - hz}
	p001 := [3]float64{cx - hx, cy - hy, cz + hz}
	p101 := [3]float64{cx + hx, cy - hy, cz + hz}
	p111 := [3]float64{cx + hx, cy + hy, cz + hz}
	p011 := [3]float64{cx - hx, cy + hy, cz + hz}

	// Outward CCW faces.
	sub.addFlatQuad(p001, p101, p111, p011, 1.0) // +Z
	sub.addFlatQuad(p100, p000, p010, p110, 1.0) // -Z
	sub.addFlatQuad(p101, p100, p110, p111, 1.0) // +X
	sub.addFlatQuad(p000, p001, p011, p010, 1.0) // -X
	sub.addFlatQuad(p011, p111, p110, p010, 1.0) // +Y
	sub.addFlatQuad(p000, p100, p101, p001, 1.0) // -Y
}

func mdmptAddSlopedBox(sub *mdmptSubmesh, width, zRear, zFront, yBot, yTopRear, yTopFront float64) {
	hx := width * 0.5
	if hx <= 1e-9 || math.Abs(zFront-zRear) <= 1e-9 {
		return
	}
	// Ensure zMin < zMax while preserving rear/front top heights.
	z0, z1 := zRear, zFront
	y0, y1 := yTopRear, yTopFront
	if z1 < z0 {
		z0, z1 = z1, z0
		y0, y1 = y1, y0
	}
	p000 := [3]float64{-hx, yBot, z0}
	p100 := [3]float64{+hx, yBot, z0}
	p110 := [3]float64{+hx, y0, z0}
	p010 := [3]float64{-hx, y0, z0}
	p001 := [3]float64{-hx, yBot, z1}
	p101 := [3]float64{+hx, yBot, z1}
	p111 := [3]float64{+hx, y1, z1}
	p011 := [3]float64{-hx, y1, z1}

	sub.addFlatQuad(p001, p101, p111, p011, 1.0) // +Z
	sub.addFlatQuad(p100, p000, p010, p110, 1.0) // -Z
	sub.addFlatQuad(p101, p100, p110, p111, 1.0) // +X
	sub.addFlatQuad(p000, p001, p011, p010, 1.0) // -X
	sub.addFlatQuad(p011, p111, p110, p010, 1.0) // +Y (sloped)
	sub.addFlatQuad(p000, p100, p101, p001, 1.0) // -Y
}

func mdmptAddThickQuad(sub *mdmptSubmesh, p0, p1, p2, p3 [3]float64, thickness, sideSign float64) {
	// Extrude quad inward toward X=0 by thickness so slanted walls are solid watertight prisms.
	off := [3]float64{-sideSign * thickness, 0, 0}
	q0 := [3]float64{p0[0] + off[0], p0[1], p0[2]}
	q1 := [3]float64{p1[0] + off[0], p1[1], p1[2]}
	q2 := [3]float64{p2[0] + off[0], p2[1], p2[2]}
	q3 := [3]float64{p3[0] + off[0], p3[1], p3[2]}

	if sideSign > 0 {
		sub.addFlatQuad(p1, p0, p3, p2, 1.0) // outer
		sub.addFlatQuad(q0, q1, q2, q3, 1.0) // inner
		sub.addFlatQuad(p3, q3, q2, p2, 1.0) // top edge
		sub.addFlatQuad(p0, p1, q1, q0, 1.0) // bottom edge
		sub.addFlatQuad(p1, p2, q2, q1, 1.0) // front edge
		sub.addFlatQuad(p0, q0, q3, p3, 1.0) // rear edge
	} else {
		sub.addFlatQuad(p0, p1, p2, p3, 1.0) // outer
		sub.addFlatQuad(q1, q0, q3, q2, 1.0) // inner
		sub.addFlatQuad(p2, q2, q3, p3, 1.0) // top edge
		sub.addFlatQuad(p1, p0, q0, q1, 1.0) // bottom edge
		sub.addFlatQuad(p2, p1, q1, q2, 1.0) // front edge
		sub.addFlatQuad(p3, q3, q0, p0, 1.0) // rear edge
	}
}

func mdmptAddRotatedBoxX(sub *mdmptSubmesh, center, size [3]float64, angleRad float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		// Local Y points radially along (0, ca, sa), local Z is tangential along (0, -sa, ca).
		return [3]float64{
			center[0] + lx,
			center[1] + ly*ca - lz*sa,
			center[2] + ly*sa + lz*ca,
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(+hx, -hy, -hz)
	p110 := xf(+hx, +hy, -hz)
	p010 := xf(-hx, +hy, -hz)
	p001 := xf(-hx, -hy, +hz)
	p101 := xf(+hx, -hy, +hz)
	p111 := xf(+hx, +hy, +hz)
	p011 := xf(-hx, +hy, +hz)

	sub.addFlatQuad(p001, p101, p111, p011, 1.0)
	sub.addFlatQuad(p100, p000, p010, p110, 1.0)
	sub.addFlatQuad(p101, p100, p110, p111, 1.0)
	sub.addFlatQuad(p000, p001, p011, p010, 1.0)
	sub.addFlatQuad(p011, p111, p110, p010, 1.0)
	sub.addFlatQuad(p000, p100, p101, p001, 1.0)
}

func mdmptAddCylinder(sub *mdmptSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 || radius <= 1e-9 {
		return
	}
	axis := mdmptSub3(p1, p0)
	length := mdmptLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mdmptBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		norms[i] = mdmptNorm3(n)
		ring0[i] = [3]float64{p0[0] + n[0]*radius, p0[1] + n[1]*radius, p0[2] + n[2]*radius}
		ring1[i] = [3]float64{p1[0] + n[0]*radius, p1[1] + n[1]*radius, p1[2] + n[2]*radius}
	}

	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := sub.addVertex(ring0[i], norms[i], [2]float64{u0, 0})
		b := sub.addVertex(ring0[in], norms[in], [2]float64{u1, 0})
		c := sub.addVertex(ring1[in], norms[in], [2]float64{u1, length})
		d := sub.addVertex(ring1[i], norms[i], [2]float64{u0, length})
		sub.addTri(a, b, c)
		sub.addTri(a, c, d)
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		sub.addFlatTri(p0, ring0[in], ring0[i], 1.0)
		sub.addFlatTri(p1, ring1[i], ring1[in], 1.0)
	}
}

// --- Math & Utilities ---

func mdmptBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mdmptNorm3(mdmptCross3(up, dir))
	v := mdmptNorm3(mdmptCross3(dir, u))
	return u, v
}

func mdmptSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdmptCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdmptLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mdmptNorm3(v [3]float64) [3]float64 {
	l := mdmptLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mdmptDegenerateTri(a, b, c [3]float64) bool {
	return mdmptLen3(mdmptCross3(mdmptSub3(b, a), mdmptSub3(c, a))) < 1e-11
}

func mdmptCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mdmptCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdmptCleanZero(v[0]), mdmptCleanZero(v[1]), mdmptCleanZero(v[2])}
}

type mdmptRNG struct {
	state uint64
}

func mdmptNewRNG(seed int64) *mdmptRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdmptRNG{state: s}
}

func (r *mdmptRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdmptRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mdmptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdumptruck-*.tmp")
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
