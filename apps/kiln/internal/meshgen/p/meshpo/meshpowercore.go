package meshpo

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

var MeshpowercoreCommand = &clikit.Command{
	Name:    "meshpowercore",
	Summary: "Generate procedural sci-fi fusion power core column, starship capacitor bank, and portable field generator GLBs",
	Define:  mpwcDefine,
}

const (
	mpwcDefaultStyle     = "column"
	mpwcDefaultCoreColor = "cyan"
	mpwcDefaultSeed      = int64(1)
	mpwcMinCells         = 2
	mpwcMaxCells         = 12
)

type mpwcOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	CoreColor string
	Cells     int
	Seed      int64
}

type mpwcReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	CoreColor   string     `json:"coreColor"`
	Cells       int        `json:"cells"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpwcResult struct {
	clikit.Result
	mpwcReport
}

func mpwcStyleDefaults(style string) (w, d, h float64, cells int) {
	switch style {
	case "capacitor":
		return 2.4, 1.2, 2.2, 6
	case "portable":
		return 0.95, 0.72, 0.78, 3
	default: // column
		return 1.6, 1.6, 3.6, 4
	}
}

func mpwcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		coreColor string
		cells     int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpwcDefaultStyle, "power core `style`: column, capacitor, or portable; kiln gen mesh reactorcore is the full version of column")
	fs.Float64Var(&width, "width", 0, "overall unit `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall unit `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall unit `height` in meters (0 uses style default)")
	fs.StringVar(&coreColor, "core-color", mpwcDefaultCoreColor, "emissive plasma `color`: cyan, amber, or green")
	fs.IntVar(&cells, "cells", 0, "number of energy `cells` or magnetic pinch rings (0 uses style default, else 2..12)")
	fs.Int64Var(&seed, "seed", mpwcDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh powercore takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh powercore needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "column", "capacitor", "portable":
		default:
			return clikit.Usagef("-style must be column, capacitor, or portable, got %q", style)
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

		coreColor = strings.ToLower(strings.TrimSpace(coreColor))
		switch coreColor {
		case "cyan", "amber", "green":
		default:
			return clikit.Usagef("-core-color must be cyan, amber, or green, got %q", coreColor)
		}

		if cells != 0 && (cells < mpwcMinCells || cells > mpwcMaxCells) {
			return clikit.Usagef("-cells must be 0 or in [%d, %d], got %d", mpwcMinCells, mpwcMaxCells, cells)
		}

		opts := mpwcOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			CoreColor: coreColor,
			Cells:     cells,
			Seed:      seed,
		}

		rep, err := mpwcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpwcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpowercore"},
			mpwcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, core=%s, cells=%d, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.CoreColor, rep.Cells, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material Palette & Submesh Accumulators ---

type mpwcPalette struct {
	gunmetal [3]float64
	armor    [3]float64
	hazard   [3]float64
	copper   [3]float64
	rubber   [3]float64
	plasma   [3]float64
	emissive float64
}

func mpwcMakePalette(coreColor string) mpwcPalette {
	p := mpwcPalette{
		gunmetal: mpwcHexRGB(0x36, 0x3e, 0x48),
		armor:    mpwcHexRGB(0x20, 0x25, 0x2d),
		hazard:   mpwcHexRGB(0xe8, 0x9b, 0x18),
		copper:   mpwcHexRGB(0xcc, 0x74, 0x3c),
		rubber:   mpwcHexRGB(0x16, 0x18, 0x1d),
		emissive: 2.8,
	}
	switch coreColor {
	case "amber":
		p.plasma = mpwcHexRGB(0xff, 0x9e, 0x24)
	case "green":
		p.plasma = mpwcHexRGB(0x36, 0xff, 0x7c)
	default: // cyan
		p.plasma = mpwcHexRGB(0x28, 0xe8, 0xff)
	}
	return p
}

func mpwcHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpwcSRGBToLinear(float64(r) / 255.0),
		mpwcSRGBToLinear(float64(g) / 255.0),
		mpwcSRGBToLinear(float64(b) / 255.0),
	}
}

func mpwcSRGBToLinear(c float64) float64 {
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

type mpwcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mpwcSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mpwcNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mpwcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mpwcSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mpwcSub3(p1, p0)
	e2 := mpwcSub3(p2, p0)
	n := mpwcCross3(e1, e2)
	if mpwcLen3(n) < 1e-11 {
		e2 = mpwcSub3(p3, p0)
		n = mpwcCross3(e1, e2)
	}
	if mpwcLen3(n) < 1e-11 {
		return
	}
	n = mpwcNorm3(n)
	uLen := mpwcLen3(e1) * uvScale
	vLen := mpwcLen3(mpwcSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mpwcDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mpwcDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

func (s *mpwcSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mpwcDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mpwcSub3(p1, p0)
	e2 := mpwcSub3(p2, p0)
	n := mpwcNorm3(mpwcCross3(e1, e2))
	uLen := mpwcLen3(e1) * uvScale
	vLen := mpwcLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0.5 * uLen, vLen})
	s.addTri(i0, i1, i2)
}

type mpwcMatSet struct {
	gunmetal *mpwcSubmesh
	armor    *mpwcSubmesh
	hazard   *mpwcSubmesh
	copper   *mpwcSubmesh
	rubber   *mpwcSubmesh
	plasma   *mpwcSubmesh
}

func mpwcNewMatSet() *mpwcMatSet {
	return &mpwcMatSet{
		gunmetal: &mpwcSubmesh{},
		armor:    &mpwcSubmesh{},
		hazard:   &mpwcSubmesh{},
		copper:   &mpwcSubmesh{},
		rubber:   &mpwcSubmesh{},
		plasma:   &mpwcSubmesh{},
	}
}

func (m *mpwcMatSet) all() []*mpwcSubmesh {
	return []*mpwcSubmesh{m.gunmetal, m.armor, m.hazard, m.copper, m.rubber, m.plasma}
}

// --- Build & GLB Export ---

func mpwcBuild(opts mpwcOptions) (*scenemodel.Built, mpwcReport, error) {
	defW, defD, defH, defCells := mpwcStyleDefaults(opts.Style)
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
	cells := opts.Cells
	if cells <= 0 {
		cells = defCells
	}

	rng := mpwcNewRNG(opts.Seed)
	mats := mpwcNewMatSet()

	switch opts.Style {
	case "capacitor":
		mpwcBuildCapacitor(mats, w, d, h, cells, rng)
	case "portable":
		mpwcBuildPortable(mats, w, d, h, cells, rng)
	default:
		mpwcBuildColumn(mats, w, d, h, cells, rng)
	}

	// Ground to Y=0 and center horizontally on X and Z.
	mpwcGroundAndCenter(mats)

	pal := mpwcMakePalette(opts.CoreColor)
	type mpwcMatDef struct {
		sub *mpwcSubmesh
		mat scenemodel.Material
	}
	matDefs := []mpwcMatDef{
		{
			sub: mats.gunmetal,
			mat: scenemodel.Material{
				Name: "powercore_gunmetal",
				BaseColor: math3d.Vec4{
					X: float32(pal.gunmetal[0]),
					Y: float32(pal.gunmetal[1]),
					Z: float32(pal.gunmetal[2]),
					W: 1.0,
				},
				Roughness: 0.38,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name: "powercore_armor",
				BaseColor: math3d.Vec4{
					X: float32(pal.armor[0]),
					Y: float32(pal.armor[1]),
					Z: float32(pal.armor[2]),
					W: 1.0,
				},
				Roughness: 0.54,
				Metallic:  0.55,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name: "powercore_hazard",
				BaseColor: math3d.Vec4{
					X: float32(pal.hazard[0]),
					Y: float32(pal.hazard[1]),
					Z: float32(pal.hazard[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.15,
			},
		},
		{
			sub: mats.copper,
			mat: scenemodel.Material{
				Name: "powercore_copper",
				BaseColor: math3d.Vec4{
					X: float32(pal.copper[0]),
					Y: float32(pal.copper[1]),
					Z: float32(pal.copper[2]),
					W: 1.0,
				},
				Roughness: 0.26,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name: "powercore_rubber",
				BaseColor: math3d.Vec4{
					X: float32(pal.rubber[0]),
					Y: float32(pal.rubber[1]),
					Z: float32(pal.rubber[2]),
					W: 1.0,
				},
				Roughness: 0.82,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.plasma,
			mat: scenemodel.Material{
				Name: "powercore_plasma",
				BaseColor: math3d.Vec4{
					X: float32(pal.plasma[0]),
					Y: float32(pal.plasma[1]),
					Z: float32(pal.plasma[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(pal.plasma[0] * pal.emissive),
					Y: float32(pal.plasma[1] * pal.emissive),
					Z: float32(pal.plasma[2] * pal.emissive),
				},
				Roughness: 0.16,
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
	node := scene3d.NewNode("powercore")
	if err := root.AddChild(node); err != nil {
		return nil, mpwcReport{}, fmt.Errorf("gen mesh powercore: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"powercore": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "powercore",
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

	rep := mpwcReport{
		Style:       opts.Style,
		Width:       mpwcCleanZero(bMax[0] - bMin[0]),
		Depth:       mpwcCleanZero(bMax[2] - bMin[2]),
		Height:      mpwcCleanZero(bMax[1] - bMin[1]),
		CoreColor:   opts.CoreColor,
		Cells:       cells,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mpwcCleanVec3(bMin),
		BoundsMax:   mpwcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpwcWriteGLB(outPath string, opts mpwcOptions) (mpwcReport, error) {
	built, rep, err := mpwcBuild(opts)
	if err != nil {
		return mpwcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpwcReport{}, fmt.Errorf("gen mesh powercore: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpwcReport{}, fmt.Errorf("gen mesh powercore: mkdir: %w", err)
	}
	if err := mpwcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpwcReport{}, fmt.Errorf("gen mesh powercore: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpwcGroundAndCenter(mats *mpwcMatSet) {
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
	cx := float32((minX + maxX) * 0.5)
	dy := float32(minY)
	cz := float32((minZ + maxZ) * 0.5)
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].X -= cx
			s.positions[i].Y -= dy
			s.positions[i].Z -= cz
		}
	}
}

// --- Style 1: Vertical Outpost Fusion Power Core Column ---

func mpwcBuildColumn(mats *mpwcMatSet, width, depth, height float64, rings int, rng *mpwcRNG) {
	rOuter := math.Min(width, depth) * 0.5
	sx := width / (2.0 * rOuter)
	sz := depth / (2.0 * rOuter)

	baseH := height * 0.16
	crownH := height * 0.14
	coreBotY := baseH
	coreTopY := height - crownH
	coreH := coreTopY - coreBotY

	// 1. Heavy two-tier octagonal base plinth.
	mpwcAddScaledPrism(mats.gunmetal, 0, baseH*0.48, rOuter*0.96, rOuter*0.92, 8, math.Pi/8, sx, sz)
	mpwcAddScaledPrism(mats.armor, baseH*0.48, baseH*0.86, rOuter*0.86, rOuter*0.76, 8, math.Pi/8, sx, sz)
	mpwcAddScaledPrism(mats.gunmetal, baseH*0.86, baseH, rOuter*0.74, rOuter*0.70, 8, math.Pi/8, sx, sz)

	// 8 rubberized isolation anchor feet around the plinth base.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		fx := math.Cos(ang) * rOuter * 0.88 * sx
		fz := math.Sin(ang) * rOuter * 0.88 * sz
		mpwcAddOrientedBox(mats.rubber, [3]float64{fx, baseH * 0.10, fz}, [3]float64{rOuter * 0.22, baseH * 0.20, rOuter * 0.16}, -ang)
	}

	// 4 heavy stabilizer buttress legs with hazard bumper plates.
	strutCount := 4
	if rng.float64() > 0.55 {
		strutCount = 6
	}
	angleOffset := rng.float64() * (math.Pi / float64(strutCount)) * 0.25
	for i := 0; i < strutCount; i++ {
		ang := float64(i)*2*math.Pi/float64(strutCount) + angleOffset
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Lower angled buttress foot.
		bx := ca * rOuter * 0.86 * sx
		bz := sa * rOuter * 0.86 * sz
		mpwcAddOrientedBox(mats.armor, [3]float64{bx, baseH * 0.44, bz}, [3]float64{rOuter * 0.30, baseH * 0.88, rOuter * 0.17}, -ang)

		// Hazard warning bumper plate on outer buttress face.
		hx := ca * rOuter * 0.99 * sx
		hz := sa * rOuter * 0.99 * sz
		mpwcAddOrientedBox(mats.hazard, [3]float64{hx, baseH * 0.34, hz}, [3]float64{rOuter * 0.06, baseH * 0.42, rOuter * 0.14}, -ang)

		// Vertical ribbed protective armor cage strut spanning coreBotY..coreTopY.
		px := ca * rOuter * 0.72 * sx
		pz := sa * rOuter * 0.72 * sz
		strutW := rOuter * 0.15
		strutT := rOuter * 0.12
		mpwcAddOrientedBox(mats.gunmetal, [3]float64{px, coreBotY + coreH*0.5, pz}, [3]float64{strutT, coreH, strutW}, -ang)

		// Outer armor spine rib along each vertical strut.
		rx := ca * rOuter * 0.80 * sx
		rz := sa * rOuter * 0.80 * sz
		mpwcAddOrientedBox(mats.armor, [3]float64{rx, coreBotY + coreH*0.5, rz}, [3]float64{strutT * 0.55, coreH * 0.94, strutW * 0.55}, -ang)

		// Copper thermal transfer bus line running inside each strut.
		cx := ca * rOuter * 0.62 * sx
		cz := sa * rOuter * 0.62 * sz
		mpwcAddCylinder(mats.copper, [3]float64{cx, coreBotY + coreH*0.04, cz}, [3]float64{cx, coreTopY - coreH*0.04, cz}, rOuter*0.032, 8)

		// Upper and lower shock-absorber gusset brackets.
		mpwcAddOrientedBox(mats.hazard, [3]float64{rx, coreBotY + coreH*0.06, rz}, [3]float64{strutT * 0.72, coreH * 0.05, strutW * 0.82}, -ang)
		mpwcAddOrientedBox(mats.hazard, [3]float64{rx, coreTopY - coreH*0.06, rz}, [3]float64{strutT * 0.72, coreH * 0.05, strutW * 0.82}, -ang)
	}

	// 2. Central glowing plasma containment cylinder + inner energy ribs.
	coreR := rOuter * 0.34
	mpwcAddScaledPrism(mats.plasma, coreBotY+coreH*0.02, coreTopY-coreH*0.02, coreR, coreR, 20, 0, sx, sz)

	// Glowing energy filament flutes wrapping the plasma cylinder.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		fx := math.Cos(ang) * coreR * 1.06 * sx
		fz := math.Sin(ang) * coreR * 1.06 * sz
		mpwcAddCylinder(mats.plasma, [3]float64{fx, coreBotY + coreH*0.04, fz}, [3]float64{fx, coreTopY - coreH*0.04, fz}, coreR*0.09, 6)
	}

	// Upper and lower containment emitter collars.
	mpwcAddScaledPrism(mats.armor, coreBotY, coreBotY+coreH*0.06, rOuter*0.54, rOuter*0.48, 16, 0, sx, sz)
	mpwcAddScaledPrism(mats.copper, coreBotY+coreH*0.06, coreBotY+coreH*0.09, rOuter*0.46, rOuter*0.44, 16, 0, sx, sz)
	mpwcAddScaledPrism(mats.armor, coreTopY-coreH*0.06, coreTopY, rOuter*0.48, rOuter*0.54, 16, 0, sx, sz)
	mpwcAddScaledPrism(mats.copper, coreTopY-coreH*0.09, coreTopY-coreH*0.06, rOuter*0.44, rOuter*0.46, 16, 0, sx, sz)

	// 3. Magnetic pinch rings with copper induction coils and plasma status nodes.
	for i := 0; i < rings; i++ {
		t := float64(i+1) / float64(rings+1)
		y := coreBotY + coreH*t
		ringMajR := rOuter * 0.56
		ringMinR := math.Min(coreH/(float64(rings+2)*3.8), rOuter*0.085)
		mpwcAddTorus(mats.armor, [3]float64{0, y, 0}, ringMajR, ringMinR, 20, 10, sx, sz)
		mpwcAddTorus(mats.copper, [3]float64{0, y, 0}, ringMajR*0.86, ringMinR*0.62, 20, 8, sx, sz)

		// Small emissive telemetry nodes on the outer perimeter of each pinch ring.
		for j := 0; j < strutCount; j++ {
			ang := float64(j)*2*math.Pi/float64(strutCount) + math.Pi/float64(strutCount) + angleOffset
			nx := math.Cos(ang) * ringMajR * 1.05 * sx
			nz := math.Sin(ang) * ringMajR * 1.05 * sz
			mpwcAddOrientedBox(mats.plasma, [3]float64{nx, y, nz}, [3]float64{ringMinR * 0.7, ringMinR * 0.7, ringMinR * 1.4}, -ang)
		}
	}

	// 4. Power conduit ports & looped rubber power cables around the lower plinth.
	portCount := 4
	for i := 0; i < portCount; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + angleOffset
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * rOuter * 0.62 * sx, baseH * 0.70, sa * rOuter * 0.62 * sz}
		p1 := [3]float64{ca * rOuter * 0.90 * sx, baseH * 0.70, sa * rOuter * 0.90 * sz}
		mpwcAddCylinder(mats.gunmetal, p0, p1, rOuter*0.085, 10)
		mpwcAddCylinder(mats.copper, p1, [3]float64{ca * rOuter * 0.95 * sx, baseH * 0.70, sa * rOuter * 0.95 * sz}, rOuter*0.065, 10)

		// Curved rubber power conduit cable looping down into the base deck.
		sag := 0.08 + rng.float64()*0.06
		cPts := [][3]float64{
			{ca * rOuter * 0.94 * sx, baseH * 0.70, sa * rOuter * 0.94 * sz},
			{ca * rOuter * (1.03 + sag*0.4) * sx, baseH * 0.56, sa * rOuter * (1.03 + sag*0.4) * sz},
			{ca * rOuter * (1.01 + sag*0.3) * sx, baseH * 0.30, sa * rOuter * (1.01 + sag*0.3) * sz},
			{ca * rOuter * 0.88 * sx, baseH * 0.16, sa * rOuter * 0.88 * sz},
		}
		mpwcAddTubePath(mats.rubber, cPts, rOuter*0.042, 8)
	}

	// 5. Top exhaust vent crown with radial heat-sink fins, glowing relief core, and hoist lugs.
	mpwcAddScaledPrism(mats.gunmetal, coreTopY, coreTopY+crownH*0.42, rOuter*0.82, rOuter*0.86, 8, math.Pi/8, sx, sz)
	mpwcAddScaledPrism(mats.armor, coreTopY+crownH*0.42, coreTopY+crownH*0.78, rOuter*0.78, rOuter*0.64, 8, math.Pi/8, sx, sz)
	mpwcAddScaledPrism(mats.plasma, coreTopY+crownH*0.78, coreTopY+crownH*0.88, rOuter*0.42, rOuter*0.38, 16, 0, sx, sz)
	mpwcAddScaledPrism(mats.gunmetal, coreTopY+crownH*0.88, height, rOuter*0.32, rOuter*0.26, 8, math.Pi/8, sx, sz)

	// Radial cooling louver fins around the top crown.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		fx := math.Cos(ang) * rOuter * 0.76 * sx
		fz := math.Sin(ang) * rOuter * 0.76 * sz
		mpwcAddOrientedBox(mats.armor, [3]float64{fx, coreTopY + crownH*0.58, fz}, [3]float64{rOuter * 0.22, crownH * 0.44, rOuter * 0.05}, -ang)
	}

	// 4 vertical exhaust chimney vents on the crown shoulders.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		vx := math.Cos(ang) * rOuter * 0.56 * sx
		vz := math.Sin(ang) * rOuter * 0.56 * sz
		mpwcAddCylinder(mats.gunmetal, [3]float64{vx, coreTopY + crownH*0.55, vz}, [3]float64{vx, height * 0.99, vz}, rOuter*0.075, 8)
		mpwcAddCylinder(mats.copper, [3]float64{vx, height * 0.96, vz}, [3]float64{vx, height * 1.0, vz}, rOuter*0.082, 8)
	}
}

// --- Style 2: Starship High-Voltage Capacitor Bank Rack ---

func mpwcBuildCapacitor(mats *mpwcMatSet, width, depth, height float64, cells int, rng *mpwcRNG) {
	baseH := height * 0.11
	frameTopY := height * 0.96
	postW := math.Min(width, depth) * 0.065

	// 1. Heavy industrial skid base frame with forklift pockets and hazard kick plates.
	mpwcAddBox(mats.gunmetal, [3]float64{0, baseH * 0.5, 0}, [3]float64{width, baseH, depth})
	// Rubber isolation runners underneath the skid.
	runnerW := width * 0.14
	mpwcAddBox(mats.rubber, [3]float64{-width*0.5 + runnerW*0.65, baseH * 0.12, 0}, [3]float64{runnerW, baseH * 0.24, depth * 0.96})
	mpwcAddBox(mats.rubber, [3]float64{width*0.5 - runnerW*0.65, baseH * 0.12, 0}, [3]float64{runnerW, baseH * 0.24, depth * 0.96})
	mpwcAddBox(mats.rubber, [3]float64{0, baseH * 0.12, 0}, [3]float64{runnerW * 0.9, baseH * 0.24, depth * 0.96})

	// Hazard bumper kick plates along front and back of skid.
	mpwcAddBox(mats.hazard, [3]float64{0, baseH * 0.52, depth*0.5 + 0.012}, [3]float64{width * 0.92, baseH * 0.42, 0.024})
	mpwcAddBox(mats.hazard, [3]float64{0, baseH * 0.52, -depth*0.5 - 0.012}, [3]float64{width * 0.92, baseH * 0.42, 0.024})

	// 2. Protective structural rack cage (4 corner stanchions, top rails, side guard bars).
	hx := width*0.5 - postW*0.5
	hz := depth*0.5 - postW*0.5
	corners := [4][2]float64{{-hx, -hz}, {hx, -hz}, {hx, hz}, {-hx, hz}}
	for _, c := range corners {
		mpwcAddBox(mats.gunmetal, [3]float64{c[0], baseH + (frameTopY-baseH)*0.5, c[1]}, [3]float64{postW, frameTopY - baseH, postW})
		// Corner hazard bumper collars at bottom and top of stanchions.
		mpwcAddBox(mats.hazard, [3]float64{c[0], baseH + (frameTopY-baseH)*0.08, c[1]}, [3]float64{postW * 1.24, (frameTopY - baseH) * 0.07, postW * 1.24})
		mpwcAddBox(mats.hazard, [3]float64{c[0], frameTopY - (frameTopY-baseH)*0.08, c[1]}, [3]float64{postW * 1.24, (frameTopY - baseH) * 0.07, postW * 1.24})
	}

	// Top perimeter frame rails.
	railH := postW * 0.9
	mpwcAddBox(mats.gunmetal, [3]float64{0, frameTopY - railH*0.5, hz}, [3]float64{width, railH, postW})
	mpwcAddBox(mats.gunmetal, [3]float64{0, frameTopY - railH*0.5, -hz}, [3]float64{width, railH, postW})
	mpwcAddBox(mats.gunmetal, [3]float64{-hx, frameTopY - railH*0.5, 0}, [3]float64{postW, railH, depth})
	mpwcAddBox(mats.gunmetal, [3]float64{hx, frameTopY - railH*0.5, 0}, [3]float64{postW, railH, depth})

	// Protective horizontal safety grate bars along left, right, and rear sides.
	barCount := 4
	for i := 1; i <= barCount; i++ {
		by := baseH + (frameTopY-baseH)*float64(i)/float64(barCount+1)
		mpwcAddBox(mats.armor, [3]float64{-hx, by, 0}, [3]float64{postW * 0.45, postW * 0.38, depth - postW})
		mpwcAddBox(mats.armor, [3]float64{hx, by, 0}, [3]float64{postW * 0.45, postW * 0.38, depth - postW})
		mpwcAddBox(mats.armor, [3]float64{0, by, -hz}, [3]float64{width - postW, postW * 0.38, postW * 0.45})
	}
	// Low front protective crossbar.
	mpwcAddBox(mats.armor, [3]float64{0, baseH + (frameTopY-baseH)*0.18, hz}, [3]float64{width - postW, postW * 0.42, postW * 0.45})

	// 3. Twin rows of finned cylindrical energy cells.
	frontCount := (cells + 1) / 2
	backCount := cells / 2
	if backCount < 1 {
		backCount = 1
	}

	usableW := width - postW*3.0
	maxCols := frontCount
	if backCount > maxCols {
		maxCols = backCount
	}
	cellSpacingX := usableW / float64(maxCols)
	cellR := math.Min(cellSpacingX*0.36, depth*0.185)
	rowZ := [2]float64{-depth * 0.21, depth * 0.21}
	rowCounts := [2]int{backCount, frontCount}

	cellBotY := baseH + height*0.03
	cellTopY := frameTopY - height*0.17
	cellH := cellTopY - cellBotY
	finCount := 6 + int(rng.float64()*3) // 6..8 cooling fins per capacitor cell

	for rIdx := 0; rIdx < 2; rIdx++ {
		cnt := rowCounts[rIdx]
		z := rowZ[rIdx]
		span := float64(cnt-1) * cellSpacingX
		startX := -span * 0.5

		// Top horizontal copper collector busbar rail linking this row.
		busY := cellTopY + height*0.09
		mpwcAddBox(mats.copper, [3]float64{0, busY, z}, [3]float64{usableW + cellR*0.6, height * 0.032, cellR * 0.42})

		for c := 0; c < cnt; c++ {
			x := startX + float64(c)*cellSpacingX

			// Base mounting cradle collar.
			mpwcAddCylinder(mats.armor, [3]float64{x, baseH, z}, [3]float64{x, cellBotY + cellH*0.08, z}, cellR*1.12, 14)

			// Main capacitor canister body.
			mpwcAddCylinder(mats.gunmetal, [3]float64{x, cellBotY, z}, [3]float64{x, cellTopY, z}, cellR*0.86, 16)

			// Stacked radial cooling fins along the canister.
			for f := 0; f < finCount; f++ {
				fy := cellBotY + cellH*(0.16+0.68*float64(f)/float64(finCount-1))
				finThick := cellH * 0.028
				mpwcAddCylinder(mats.armor, [3]float64{x, fy - finThick*0.5, z}, [3]float64{x, fy + finThick*0.5, z}, cellR*1.04, 14)
			}

			// Glowing vertical charge-level strip on the outward-facing side of each cell.
			stripSign := 1.0
			if rIdx == 0 {
				stripSign = -1.0
			}
			chargeFrac := 0.55 + 0.35*rng.float64()
			stripH := cellH * 0.62 * chargeFrac
			stripY := cellBotY + cellH*0.18 + stripH*0.5
			mpwcAddBox(mats.plasma, [3]float64{x, stripY, z + stripSign*cellR*0.92}, [3]float64{cellR * 0.24, stripH, cellR * 0.16})

			// Ceramic/rubber high-voltage insulator neck & copper terminal stud.
			mpwcAddCylinder(mats.rubber, [3]float64{x, cellTopY, z}, [3]float64{x, cellTopY + height*0.045, z}, cellR*0.54, 12)
			mpwcAddCylinder(mats.copper, [3]float64{x, cellTopY + height*0.045, z}, [3]float64{x, busY + height*0.025, z}, cellR*0.24, 10)
		}
	}

	// Cross-row copper busbar bridge rails connecting front and back banks.
	busY := cellTopY + height*0.09
	mpwcAddBox(mats.copper, [3]float64{-usableW * 0.42, busY + height*0.026, 0}, [3]float64{cellR * 0.45, height * 0.024, depth * 0.46})
	mpwcAddBox(mats.copper, [3]float64{usableW * 0.42, busY + height*0.026, 0}, [3]float64{cellR * 0.45, height * 0.024, depth * 0.46})

	// 4. Diagnostic charge meter console mounted on front-right stanchion.
	panelW := width * 0.24
	panelH := height * 0.26
	panelD := depth * 0.11
	panelX := hx - panelW*0.52
	panelY := baseH + (frameTopY-baseH)*0.56
	panelZ := hz + panelD*0.32
	mpwcAddBox(mats.armor, [3]float64{panelX, panelY, panelZ}, [3]float64{panelW, panelH, panelD})
	mpwcAddBox(mats.gunmetal, [3]float64{panelX, panelY, panelZ + panelD*0.42}, [3]float64{panelW * 0.88, panelH * 0.84, panelD * 0.22})

	// Segmented glowing charge bar graph on the diagnostic meter.
	bars := 5
	litBars := 3 + int(rng.float64()*3)
	if litBars > bars {
		litBars = bars
	}
	for i := 0; i < bars; i++ {
		by := panelY - panelH*0.28 + panelH*0.56*float64(i)/float64(bars-1)
		mat := mats.rubber
		if i < litBars {
			mat = mats.plasma
		}
		mpwcAddBox(mat, [3]float64{panelX - panelW*0.10, by, panelZ + panelD*0.54}, [3]float64{panelW * 0.48, panelH * 0.075, panelD * 0.08})
	}
	// Side status indicator LEDs on meter.
	mpwcAddBox(mats.hazard, [3]float64{panelX + panelW*0.26, panelY + panelH*0.18, panelZ + panelD*0.54}, [3]float64{panelW * 0.12, panelH * 0.10, panelD * 0.08})
	mpwcAddBox(mats.plasma, [3]float64{panelX + panelW*0.26, panelY - panelH*0.12, panelZ + panelD*0.54}, [3]float64{panelW * 0.12, panelH * 0.10, panelD * 0.08})

	// 5. Heavy rubber umbilical power cables exiting the left junction manifold.
	juncX := -hx - postW*0.35
	juncY := baseH + (frameTopY-baseH)*0.34
	mpwcAddBox(mats.armor, [3]float64{juncX, juncY, 0}, [3]float64{postW * 1.1, height * 0.22, depth * 0.34})
	for i := 0; i < 2; i++ {
		cz := (float64(i) - 0.5) * depth * 0.18
		mpwcAddCylinder(mats.copper, [3]float64{juncX - postW*0.5, juncY, cz}, [3]float64{juncX - postW*0.85, juncY, cz}, postW*0.32, 8)
		cPts := [][3]float64{
			{juncX - postW*0.80, juncY, cz},
			{juncX - postW*1.55, juncY - height*0.10, cz},
			{juncX - postW*1.45, baseH + height*0.06, cz * 1.15},
			{juncX - postW*0.30, baseH * 0.72, cz * 1.15},
		}
		mpwcAddTubePath(mats.rubber, cPts, postW*0.22, 8)
	}
}

// --- Style 3: Rugged Tactical Portable Field Generator ---

func mpwcBuildPortable(mats *mpwcMatSet, width, depth, height float64, cells int, rng *mpwcRNG) {
	tubeR := math.Min(width, math.Min(depth, height)) * 0.036
	skidH := height * 0.09
	bodyBotY := skidH
	bodyTopY := height * 0.80
	bodyH := bodyTopY - bodyBotY
	bodyW := width * 0.82
	bodyD := depth * 0.78

	// 1. Base skid rails with rubberized shock-isolator feet.
	for _, sx := range []float64{-bodyW * 0.42, bodyW * 0.42} {
		mpwcAddBox(mats.gunmetal, [3]float64{sx, skidH * 0.55, 0}, [3]float64{bodyW * 0.14, skidH * 0.65, depth * 0.90})
		for _, sz := range []float64{-depth * 0.36, depth * 0.36} {
			mpwcAddBox(mats.rubber, [3]float64{sx, skidH * 0.22, sz}, [3]float64{bodyW * 0.18, skidH * 0.44, depth * 0.14})
		}
	}

	// 2. Main armored tactical generator chassis (stepped chamfered core).
	mpwcAddBox(mats.gunmetal, [3]float64{0, bodyBotY + bodyH*0.5, 0}, [3]float64{bodyW, bodyH, bodyD})
	mpwcAddBox(mats.armor, [3]float64{0, bodyBotY + bodyH*0.5, 0}, [3]float64{bodyW * 0.92, bodyH * 1.04, bodyD * 0.90})
	// Hazard accent corner bumpers on chassis.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpwcAddBox(mats.hazard,
				[3]float64{sx * bodyW * 0.48, bodyBotY + bodyH*0.16, sz * bodyD * 0.47},
				[3]float64{bodyW * 0.09, bodyH * 0.20, bodyD * 0.10})
		}
	}

	// 3. Tubular roll-cage exoskeleton & dual top carry handles.
	cageX := width*0.5 - tubeR
	cageZ := depth*0.5 - tubeR
	cageBotY := skidH * 0.85
	cageTopY := height - tubeR

	// Four vertical corner roll-cage posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpwcAddCylinder(mats.gunmetal,
				[3]float64{sx * cageX, cageBotY, sz * cageZ},
				[3]float64{sx * cageX, bodyTopY, sz * cageZ},
				tubeR, 10)
			// Rubber corner joint sleeves.
			mpwcAddCylinder(mats.rubber,
				[3]float64{sx * cageX, bodyTopY - tubeR*2.2, sz * cageZ},
				[3]float64{sx * cageX, bodyTopY + tubeR*0.6, sz * cageZ},
				tubeR*1.28, 10)
		}
	}
	// Lower perimeter roll-cage bars.
	mpwcAddCylinder(mats.gunmetal, [3]float64{-cageX, cageBotY, cageZ}, [3]float64{cageX, cageBotY, cageZ}, tubeR, 10)
	mpwcAddCylinder(mats.gunmetal, [3]float64{-cageX, cageBotY, -cageZ}, [3]float64{cageX, cageBotY, -cageZ}, tubeR, 10)
	mpwcAddCylinder(mats.gunmetal, [3]float64{-cageX, cageBotY, -cageZ}, [3]float64{-cageX, cageBotY, cageZ}, tubeR, 10)
	mpwcAddCylinder(mats.gunmetal, [3]float64{cageX, cageBotY, -cageZ}, [3]float64{cageX, cageBotY, cageZ}, tubeR, 10)

	// Dual elevated carry handle arches along left & right sides (plus top crossbars).
	for _, sz := range []float64{-cageZ, cageZ} {
		handlePts := [][3]float64{
			{-cageX, bodyTopY, sz},
			{-cageX * 0.84, cageTopY, sz},
			{cageX * 0.84, cageTopY, sz},
			{cageX, bodyTopY, sz},
		}
		mpwcAddTubePath(mats.gunmetal, handlePts, tubeR, 10)
		// Rubberized ergonomic carry grip sleeve at center of top handle bar.
		mpwcAddCylinder(mats.rubber,
			[3]float64{-cageX * 0.34, cageTopY, sz},
			[3]float64{cageX * 0.34, cageTopY, sz},
			tubeR*1.45, 12)
	}
	// Side top crossbars connecting front and back handles.
	mpwcAddCylinder(mats.gunmetal, [3]float64{-cageX * 0.84, cageTopY, -cageZ}, [3]float64{-cageX * 0.84, cageTopY, cageZ}, tubeR*0.92, 10)
	mpwcAddCylinder(mats.gunmetal, [3]float64{cageX * 0.84, cageTopY, -cageZ}, [3]float64{cageX * 0.84, cageTopY, cageZ}, tubeR*0.92, 10)

	// 4. Glowing removable fusion fuel cell core mounted centrally in upper/front bay.
	fuelR := math.Min(bodyW, bodyD) * 0.21
	fuelBotY := bodyBotY + bodyH*0.24
	fuelTopY := bodyTopY + (cageTopY-bodyTopY)*0.52
	// Recessed armor bay ring.
	mpwcAddCylinder(mats.armor, [3]float64{0, bodyTopY - bodyH*0.04, 0}, [3]float64{0, bodyTopY + bodyH*0.09, 0}, fuelR*1.28, 16)
	// Emissive fuel cell plasma canister.
	mpwcAddCylinder(mats.plasma, [3]float64{0, fuelBotY, 0}, [3]float64{0, fuelTopY, 0}, fuelR*0.86, 18)
	// Copper contact rings and twist-lock retention cap on top of fuel cell.
	mpwcAddCylinder(mats.copper, [3]float64{0, fuelTopY - (fuelTopY-fuelBotY)*0.18, 0}, [3]float64{0, fuelTopY - (fuelTopY-fuelBotY)*0.10, 0}, fuelR*0.96, 16)
	mpwcAddCylinder(mats.gunmetal, [3]float64{0, fuelTopY, 0}, [3]float64{0, fuelTopY + bodyH*0.08, 0}, fuelR*0.98, 12)
	mpwcAddBox(mats.hazard, [3]float64{0, fuelTopY + bodyH*0.09, 0}, [3]float64{fuelR * 1.35, bodyH * 0.04, fuelR * 0.26})

	// Twin protective viewport cage bars across the front fuel-cell bay.
	mpwcAddBox(mats.plasma, [3]float64{0, bodyBotY + bodyH*0.56, bodyD*0.5 + 0.008}, [3]float64{fuelR * 1.15, bodyH * 0.46, 0.022})
	mpwcAddBox(mats.armor, [3]float64{-fuelR * 0.34, bodyBotY + bodyH*0.56, bodyD*0.5 + 0.022}, [3]float64{fuelR * 0.14, bodyH * 0.50, 0.022})
	mpwcAddBox(mats.armor, [3]float64{fuelR * 0.34, bodyBotY + bodyH*0.56, bodyD*0.5 + 0.022}, [3]float64{fuelR * 0.14, bodyH * 0.50, 0.022})

	// 5. Side radiator louvers & copper heat-pipes (scaled by cells count).
	louverCount := cells + 2
	if louverCount > 10 {
		louverCount = 10
	}
	for _, side := range []float64{-1, 1} {
		// Recessed radiator housing surround.
		mpwcAddBox(mats.armor, [3]float64{side * bodyW * 0.505, bodyBotY + bodyH*0.54, 0}, [3]float64{bodyW * 0.04, bodyH * 0.60, bodyD * 0.64})
		// Horizontal angled radiator louver slats.
		for i := 0; i < louverCount; i++ {
			ly := bodyBotY + bodyH*(0.30+0.48*float64(i)/float64(louverCount-1))
			mpwcAddBox(mats.gunmetal, [3]float64{side * bodyW * 0.525, ly, 0}, [3]float64{bodyW * 0.036, bodyH * 0.032, bodyD * 0.56})
		}
		// Twin copper heat-exchange manifolds flanking the radiator louvers.
		mpwcAddCylinder(mats.copper,
			[3]float64{side * bodyW * 0.51, bodyBotY + bodyH*0.26, -bodyD * 0.34},
			[3]float64{side * bodyW * 0.51, bodyBotY + bodyH*0.80, -bodyD * 0.34},
			tubeR*0.65, 8)
		mpwcAddCylinder(mats.copper,
			[3]float64{side * bodyW * 0.51, bodyBotY + bodyH*0.26, bodyD * 0.34},
			[3]float64{side * bodyW * 0.51, bodyBotY + bodyH*0.80, bodyD * 0.34},
			tubeR*0.65, 8)
	}

	// 6. Front cable sockets, status readout, and looped rubber tether cable.
	socketCount := 3
	if rng.float64() > 0.5 {
		socketCount = 4
	}
	sockY := bodyBotY + bodyH*0.22
	for i := 0; i < socketCount; i++ {
		sx := (float64(i) - float64(socketCount-1)*0.5) * (bodyW * 0.54 / float64(socketCount))
		mpwcAddCylinder(mats.rubber, [3]float64{sx, sockY, bodyD * 0.48}, [3]float64{sx, sockY, bodyD*0.5 + 0.032}, tubeR*1.15, 10)
		mpwcAddCylinder(mats.copper, [3]float64{sx, sockY, bodyD*0.5 + 0.015}, [3]float64{sx, sockY, bodyD*0.5 + 0.038}, tubeR*0.65, 8)
	}

	// Rear exhaust grille and looped rubber tether cable.
	mpwcAddBox(mats.armor, [3]float64{0, bodyBotY + bodyH*0.52, -bodyD*0.5 - 0.012}, [3]float64{bodyW * 0.62, bodyH * 0.54, 0.028})
	for i := 0; i < 4; i++ {
		ry := bodyBotY + bodyH*(0.34+0.36*float64(i)/3.0)
		mpwcAddBox(mats.gunmetal, [3]float64{0, ry, -bodyD*0.5 - 0.026}, [3]float64{bodyW * 0.54, bodyH * 0.04, 0.018})
	}
	cableDrop := 0.03 + rng.float64()*0.04
	tetherPts := [][3]float64{
		{-bodyW * 0.24, sockY, -bodyD*0.5 - 0.01},
		{-bodyW * 0.28, sockY - cableDrop, -bodyD*0.5 - 0.08},
		{bodyW * 0.28, sockY - cableDrop, -bodyD*0.5 - 0.08},
		{bodyW * 0.24, sockY, -bodyD*0.5 - 0.01},
	}
	mpwcAddTubePath(mats.rubber, tetherPts, tubeR*0.72, 8)
}

// --- Procedural Geometry Primitives ---

func mpwcAddBox(sub *mpwcSubmesh, center, size [3]float64) {
	mpwcAddOrientedBox(sub, center, size, 0)
}

func mpwcAddOrientedBox(sub *mpwcSubmesh, center, size [3]float64, rotY float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	c, s := math.Cos(rotY), math.Sin(rotY)
	xform := func(x, y, z float64) [3]float64 {
		rx := x*c + z*s
		rz := -x*s + z*c
		return [3]float64{center[0] + rx, center[1] + y, center[2] + rz}
	}

	v000 := xform(-hx, -hy, -hz)
	v100 := xform(hx, -hy, -hz)
	v110 := xform(hx, hy, -hz)
	v010 := xform(-hx, hy, -hz)
	v001 := xform(-hx, -hy, hz)
	v101 := xform(hx, -hy, hz)
	v111 := xform(hx, hy, hz)
	v011 := xform(-hx, hy, hz)

	// Outward-facing CCW quads for all 6 faces.
	sub.addFlatQuad(v001, v101, v111, v011, 1.0) // +Z
	sub.addFlatQuad(v100, v000, v010, v110, 1.0) // -Z
	sub.addFlatQuad(v101, v100, v110, v111, 1.0) // +X
	sub.addFlatQuad(v000, v001, v011, v010, 1.0) // -X
	sub.addFlatQuad(v011, v111, v110, v010, 1.0) // +Y
	sub.addFlatQuad(v000, v100, v101, v001, 1.0) // -Y
}

func mpwcAddScaledPrism(sub *mpwcSubmesh, y0, y1, r0, r1 float64, segs int, angleOff, sx, sz float64) {
	if segs < 3 || math.Abs(y1-y0) < 1e-9 {
		return
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	bot := make([][3]float64, segs)
	top := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := angleOff + float64(i)*2*math.Pi/float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{ca * r0 * sx, y0, sa * r0 * sz}
		top[i] = [3]float64{ca * r1 * sx, y1, sa * r1 * sz}
	}
	// Side quads (outward normals).
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		sub.addFlatQuad(bot[in], bot[i], top[i], top[in], 1.0)
	}
	// Caps.
	cBot := [3]float64{0, y0, 0}
	cTop := [3]float64{0, y1, 0}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		sub.addFlatTri(cTop, top[in], top[i], 1.0)
		sub.addFlatTri(cBot, bot[i], bot[in], 1.0)
	}
}

func mpwcAddCylinder(sub *mpwcSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 || radius <= 1e-9 {
		return
	}
	axis := mpwcSub3(p1, p0)
	length := mpwcLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mpwcBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		norms[i] = mpwcNorm3(n)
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
	// End caps.
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		sub.addFlatTri(p0, ring0[in], ring0[i], 1.0)
		sub.addFlatTri(p1, ring1[i], ring1[in], 1.0)
	}
}

func mpwcAddTorus(sub *mpwcSubmesh, center [3]float64, majorR, minorR float64, majSegs, minSegs int, sx, sz float64) {
	if majSegs < 6 || minSegs < 4 || majorR <= 1e-9 || minorR <= 1e-9 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			pos := [3]float64{
				center[0] + r*ct*sx,
				center[1] + minorR*sp,
				center[2] + r*st*sz,
			}
			n := [3]float64{
				cp * ct / math.Max(sx, 1e-4),
				sp,
				cp * st / math.Max(sz, 1e-4),
			}
			grid[i][j] = sub.addVertex(pos, n, [2]float64{u * 4, v})
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			sub.addTri(a, c, b)
			sub.addTri(a, d, c)
		}
	}
}

func mpwcAddTubePath(sub *mpwcSubmesh, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-9 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mpwcAddCylinder(sub, pts[i], pts[i+1], radius, segs)
	}
	// Small joint spheres/octahedra at interior bend vertices so joints stay watertight.
	for i := 1; i < len(pts)-1; i++ {
		mpwcAddBox(sub, pts[i], [3]float64{radius * 1.9, radius * 1.9, radius * 1.9})
	}
}

// --- Math & Utilities ---

func mpwcBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mpwcNorm3(mpwcCross3(up, dir))
	v := mpwcNorm3(mpwcCross3(dir, u))
	return u, v
}

func mpwcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpwcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpwcLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mpwcNorm3(v [3]float64) [3]float64 {
	l := mpwcLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mpwcDegenerateTri(a, b, c [3]float64) bool {
	return mpwcLen3(mpwcCross3(mpwcSub3(b, a), mpwcSub3(c, a))) < 1e-11
}

func mpwcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mpwcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpwcCleanZero(v[0]), mpwcCleanZero(v[1]), mpwcCleanZero(v[2])}
}

type mpwcRNG struct {
	state uint64
}

func mpwcNewRNG(seed int64) *mpwcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mpwcRNG{state: s}
}

func (r *mpwcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpwcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mpwcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpowercore-*.tmp")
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
