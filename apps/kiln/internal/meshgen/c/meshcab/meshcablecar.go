package meshcab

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcablecarCommand = &clikit.Command{
	Name:    "meshcablecar",
	Summary: "Generate procedural cable car GLBs (San Francisco street cable car, alpine aerial tramway cabin, hillside funicular railcar)",
	Define:  mcbcrDefine,
}

const (
	mcbcrDefaultStyle = "street"
	mcbcrDefaultOpen  = false
	mcbcrDefaultLit   = true
	mcbcrDefaultSeed  = int64(1)
)

type mcbcrOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   bool
	lit    bool
	seed   int64
}

type mcbcrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcbcrResult struct {
	clikit.Result
	mcbcrReport
}

func mcbcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcbcrDefaultStyle, "cable car `style`: street, aerial, or funicular; kiln gen mesh gondolalift is the full version of aerial")
	fs.Float64Var(&width, "width", 0, "optional overall width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional overall depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall height in `metres` (0 uses style default: 3.15m street, 6.2m aerial, 3.65m funicular)")
	clikit.OpenSwitchVar(fs, &open, "open", mcbcrDefaultOpen, "open `fraction`, 0 or 1: slide cabin doors open")
	fs.BoolVar(&lit, "lit", mcbcrDefaultLit, "illuminate headlights and warm interior cabin lights")
	fs.Int64Var(&seed, "seed", mcbcrDefaultSeed, "deterministic PRNG `seed` for livery, trim, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cablecar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cablecar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "street", "aerial", "funicular":
		default:
			return clikit.Usagef("-style must be street, aerial, or funicular, got %q", style)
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

		opts := mcbcrOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			open:   open,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mcbcrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcbcrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcablecar"},
			mcbcrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.3gx%.3gx%.3gm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcbcrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcbcrSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcbcrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcbcrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcbcrSubmesh) addFlatQuad(a, b, c, d [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	n := mcbcrCross3(mcbcrSub3(b, a), mcbcrSub3(c, a))
	nx, ny, nz := mcbcrNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, uvA[0], uvA[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, uvB[0], uvB[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uvC[0], uvC[1])
	id := m.addVertex(d[0], d[1], d[2], nx, ny, nz, uvD[0], uvD[1])
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mcbcrSubmesh) addFlatTri(a, b, c [3]float64, uvA, uvB, uvC [2]float64) {
	n := mcbcrCross3(mcbcrSub3(b, a), mcbcrSub3(c, a))
	nx, ny, nz := mcbcrNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, uvA[0], uvA[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, uvB[0], uvB[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uvC[0], uvC[1])
	m.addTri(ia, ib, ic)
}

type mcbcrMeshSet struct {
	bodyPrimary *mcbcrSubmesh
	bodyAccent  *mcbcrSubmesh
	wood        *mcbcrSubmesh
	brass       *mcbcrSubmesh
	steel       *mcbcrSubmesh
	glass       *mcbcrSubmesh
	lamp        *mcbcrSubmesh
}

func mcbcrNewMeshSet() *mcbcrMeshSet {
	return &mcbcrMeshSet{
		bodyPrimary: &mcbcrSubmesh{},
		bodyAccent:  &mcbcrSubmesh{},
		wood:        &mcbcrSubmesh{},
		brass:       &mcbcrSubmesh{},
		steel:       &mcbcrSubmesh{},
		glass:       &mcbcrSubmesh{},
		lamp:        &mcbcrSubmesh{},
	}
}

func (ms *mcbcrMeshSet) all() []*mcbcrSubmesh {
	return []*mcbcrSubmesh{
		ms.bodyPrimary,
		ms.bodyAccent,
		ms.wood,
		ms.brass,
		ms.steel,
		ms.glass,
		ms.lamp,
	}
}

type mcbcrMaterialGroup struct {
	mesh *mcbcrSubmesh
	mat  scenemodel.Material
}

func mcbcrMaterialsForStyle(style string, lit bool, seed int64, ms *mcbcrMeshSet) []mcbcrMaterialGroup {
	lampBase := mcbcrHex(0xff, 0xf1, 0xc9)
	lampEmissive := math3d.Vec3{}
	lampRough := float32(0.24)
	if lit {
		lampEmissive = math3d.Vec3{
			X: float32(lampBase[0] * 2.8),
			Y: float32(lampBase[1] * 2.05),
			Z: float32(lampBase[2] * 0.95),
		}
		lampRough = 0.14
	}

	switch style {
	case "aerial":
		// Alpine scarlet-red or cobalt-red anodized aluminum depending on seed parity.
		primaryColor := mcbcrHex(0xc8, 0x24, 0x2b)
		if seed%2 == 0 {
			primaryColor = mcbcrHex(0xb8, 0x20, 0x28)
		}
		return []mcbcrMaterialGroup{
			{
				mesh: ms.bodyPrimary,
				mat: scenemodel.Material{
					Name:        "aerial_alpine_red_aluminum",
					DoubleSided: true,
					BaseColor:   mcbcrVec4(primaryColor, 1),
					Roughness:   0.28,
					Metallic:    0.48,
				},
			},
			{
				mesh: ms.bodyAccent,
				mat: scenemodel.Material{
					Name:        "aerial_glacier_white_trim",
					DoubleSided: true,
					BaseColor:   mcbcrVec4(mcbcrHex(0xee, 0xf2, 0xf6), 1),
					Roughness:   0.30,
					Metallic:    0.32,
				},
			},
			{
				mesh: ms.wood,
				mat: scenemodel.Material{
					Name:      "aerial_larch_decking",
					BaseColor: mcbcrVec4(mcbcrHex(0x9a, 0x6b, 0x3c), 1),
					Roughness: 0.54,
					Metallic:  0.02,
				},
			},
			{
				mesh: ms.brass,
				mat: scenemodel.Material{
					Name:      "aerial_brushed_trim_metal",
					BaseColor: mcbcrVec4(mcbcrHex(0xd2, 0xa8, 0x4c), 1),
					Roughness: 0.26,
					Metallic:  0.90,
				},
			},
			{
				mesh: ms.steel,
				mat: scenemodel.Material{
					Name:      "aerial_hanger_steel",
					BaseColor: mcbcrVec4(mcbcrHex(0x36, 0x3d, 0x46), 1),
					Roughness: 0.40,
					Metallic:  0.86,
				},
			},
			{
				mesh: ms.glass,
				mat: scenemodel.Material{
					Name:      "aerial_panoramic_glass",
					BaseColor: mcbcrVec4(mcbcrHex(0x88, 0xb8, 0xcc), 0.38),
					Roughness: 0.08,
					Metallic:  0.10,
					AlphaMode: render3d.AlphaBlend,
				},
			},
			{
				mesh: ms.lamp,
				mat: scenemodel.Material{
					Name:      "aerial_cabin_lamp",
					BaseColor: mcbcrVec4(lampBase, 1),
					Roughness: lampRough,
					Metallic:  0.04,
					Emissive:  lampEmissive,
				},
			},
		}

	case "funicular":
		primaryColor := mcbcrHex(0x1f, 0x3e, 0x63)
		if seed%2 == 0 {
			primaryColor = mcbcrHex(0x6e, 0x20, 0x29)
		}
		return []mcbcrMaterialGroup{
			{
				mesh: ms.bodyPrimary,
				mat: scenemodel.Material{
					Name:      "funicular_enamel_body",
					BaseColor: mcbcrVec4(primaryColor, 1),
					Roughness: 0.32,
					Metallic:  0.36,
				},
			},
			{
				mesh: ms.bodyAccent,
				mat: scenemodel.Material{
					Name:      "funicular_ivory_fascia",
					BaseColor: mcbcrVec4(mcbcrHex(0xec, 0xe3, 0xcf), 1),
					Roughness: 0.36,
					Metallic:  0.08,
				},
			},
			{
				mesh: ms.wood,
				mat: scenemodel.Material{
					Name:      "funicular_slatted_teak",
					BaseColor: mcbcrVec4(mcbcrHex(0x7c, 0x4e, 0x25), 1),
					Roughness: 0.50,
					Metallic:  0.02,
				},
			},
			{
				mesh: ms.brass,
				mat: scenemodel.Material{
					Name:      "funicular_polished_brass",
					BaseColor: mcbcrVec4(mcbcrHex(0xd4, 0xa2, 0x44), 1),
					Roughness: 0.25,
					Metallic:  0.91,
				},
			},
			{
				mesh: ms.steel,
				mat: scenemodel.Material{
					Name:      "funicular_chassis_steel",
					BaseColor: mcbcrVec4(mcbcrHex(0x27, 0x2b, 0x32), 1),
					Roughness: 0.48,
					Metallic:  0.84,
				},
			},
			{
				mesh: ms.glass,
				mat: scenemodel.Material{
					Name:      "funicular_vista_glass",
					BaseColor: mcbcrVec4(mcbcrHex(0x82, 0xae, 0xc4), 0.40),
					Roughness: 0.08,
					Metallic:  0.10,
					AlphaMode: render3d.AlphaBlend,
				},
			},
			{
				mesh: ms.lamp,
				mat: scenemodel.Material{
					Name:      "funicular_warm_lamp",
					BaseColor: mcbcrVec4(lampBase, 1),
					Roughness: lampRough,
					Metallic:  0.04,
					Emissive:  lampEmissive,
				},
			},
		}

	default: // "street"
		// Heritage burgundy-maroon or forest-green varnished streetcar mahogany.
		primaryColor := mcbcrHex(0x70, 0x1d, 0x26)
		if seed%2 == 0 {
			primaryColor = mcbcrHex(0x1b, 0x4b, 0x37)
		}
		return []mcbcrMaterialGroup{
			{
				mesh: ms.bodyPrimary,
				mat: scenemodel.Material{
					Name:      "streetcar_varnished_mahogany",
					BaseColor: mcbcrVec4(primaryColor, 1),
					Roughness: 0.30,
					Metallic:  0.08,
				},
			},
			{
				mesh: ms.bodyAccent,
				mat: scenemodel.Material{
					Name:      "streetcar_cream_trim",
					BaseColor: mcbcrVec4(mcbcrHex(0xec, 0xe0, 0xc8), 1),
					Roughness: 0.36,
					Metallic:  0.05,
				},
			},
			{
				mesh: ms.wood,
				mat: scenemodel.Material{
					Name:      "streetcar_slatted_oak",
					BaseColor: mcbcrVec4(mcbcrHex(0x8e, 0x5c, 0x2d), 1),
					Roughness: 0.48,
					Metallic:  0.02,
				},
			},
			{
				mesh: ms.brass,
				mat: scenemodel.Material{
					Name:      "streetcar_polished_brass",
					BaseColor: mcbcrVec4(mcbcrHex(0xdb, 0xaa, 0x48), 1),
					Roughness: 0.22,
					Metallic:  0.93,
				},
			},
			{
				mesh: ms.steel,
				mat: scenemodel.Material{
					Name:      "streetcar_bogie_steel",
					BaseColor: mcbcrVec4(mcbcrHex(0x2a, 0x2e, 0x35), 1),
					Roughness: 0.46,
					Metallic:  0.83,
				},
			},
			{
				mesh: ms.glass,
				mat: scenemodel.Material{
					Name:      "streetcar_saloon_glass",
					BaseColor: mcbcrVec4(mcbcrHex(0x7e, 0xa8, 0xb6), 0.42),
					Roughness: 0.08,
					Metallic:  0.10,
					AlphaMode: render3d.AlphaBlend,
				},
			},
			{
				mesh: ms.lamp,
				mat: scenemodel.Material{
					Name:      "streetcar_warm_lamp",
					BaseColor: mcbcrVec4(lampBase, 1),
					Roughness: lampRough,
					Metallic:  0.04,
					Emissive:  lampEmissive,
				},
			},
		}
	}
}

func mcbcrBuild(opts mcbcrOptions) (*scenemodel.Built, mcbcrReport, error) {
	if math.IsNaN(opts.width) || math.IsInf(opts.width, 0) || opts.width < 0 {
		return nil, mcbcrReport{}, fmt.Errorf("gen mesh cablecar: width must be finite and >= 0, got %v", opts.width)
	}
	if math.IsNaN(opts.depth) || math.IsInf(opts.depth, 0) || opts.depth < 0 {
		return nil, mcbcrReport{}, fmt.Errorf("gen mesh cablecar: depth must be finite and >= 0, got %v", opts.depth)
	}
	if math.IsNaN(opts.height) || math.IsInf(opts.height, 0) || opts.height < 0 {
		return nil, mcbcrReport{}, fmt.Errorf("gen mesh cablecar: height must be finite and >= 0, got %v", opts.height)
	}

	ms := mcbcrNewMeshSet()
	rng := mcbcrNewRNG(opts.seed)

	switch opts.style {
	case "street":
		mcbcrBuildStreet(ms, opts.open, rng)
	case "aerial":
		mcbcrBuildAerial(ms, opts.open, rng)
	case "funicular":
		mcbcrBuildFunicular(ms, opts.open, rng)
	default:
		return nil, mcbcrReport{}, fmt.Errorf("gen mesh cablecar: unsupported style %q", opts.style)
	}

	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[1], 1) {
		return nil, mcbcrReport{}, errors.New("gen mesh cablecar: generated empty mesh")
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW < 1e-6 || rawH < 1e-6 || rawD < 1e-6 {
		return nil, mcbcrReport{}, errors.New("gen mesh cablecar: degenerate mesh bounds")
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.height > 0 {
		sy = opts.height / rawH
		sx = sy
		sz = sy
	}
	if opts.width > 0 {
		sx = opts.width / rawW
	}
	if opts.depth > 0 {
		sz = opts.depth / rawD
	}

	shiftY := -rawMin[1]
	invSx, invSy, invSz := 1.0/sx, 1.0/sy, 1.0/sz
	anisotropic := math.Abs(sx-sy) > 1e-9 || math.Abs(sz-sy) > 1e-9

	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) + shiftY) * sy)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * sz)
			if anisotropic {
				nx, ny, nz := mcbcrNormalize3(
					float64(sm.normals[i].X)*invSx,
					float64(sm.normals[i].Y)*invSy,
					float64(sm.normals[i].Z)*invSz,
				)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	groups := mcbcrMaterialsForStyle(opts.style, opts.lit, opts.seed, ms)
	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cable_car")
	if err := root.AddChild(node); err != nil {
		return nil, mcbcrReport{}, fmt.Errorf("gen mesh cablecar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cable_car": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cable_car",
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

	cleanMin := mcbcrCleanVec3(bMin)
	cleanMax := mcbcrCleanVec3(bMax)
	rep := mcbcrReport{
		Style:     opts.style,
		Width:     mcbcrCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:     mcbcrCleanZero(cleanMax[2] - cleanMin[2]),
		Height:    mcbcrCleanZero(cleanMax[1] - cleanMin[1]),
		Open:      opts.open,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mcbcrWriteGLB(outPath string, opts mcbcrOptions) (mcbcrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcbcrReport{}, errors.New("gen mesh cablecar: output path is required")
	}
	built, rep, err := mcbcrBuild(opts)
	if err != nil {
		return mcbcrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcbcrReport{}, fmt.Errorf("gen mesh cablecar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcbcrReport{}, fmt.Errorf("gen mesh cablecar: mkdir: %w", err)
	}
	if err := mcbcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcbcrReport{}, fmt.Errorf("gen mesh cablecar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: San Francisco Wooden Street Cable Car ---

// mcbcrBuildStreet constructs a double-ended heritage San Francisco wooden street cable car
// (~2.45m wide x 8.4m long x 3.15m tall) with twin steel bogies, open-air front/rear bench
// sections with step running boards, central enclosed glazed saloon with sliding doors,
// arched roof with glazed clerestory monitor, brass grab poles, gripman levers, and brass bells.
func mcbcrBuildStreet(ms *mcbcrMeshSet, open bool, rng *mcbcrRNG) {
	// Deterministic subtle detail variations.
	leverTilt := 0.14 + 0.12*rng.float64()
	ventCount := 4 + int(rng.float64()*3) // 4..6 clerestory roof ventilators

	const (
		wheelR    = 0.28
		flangeR   = 0.315
		gaugeHalf = 0.54
		deckY     = 0.68
		saloonZ   = 1.85
		endZ      = 3.82
		bodyHalfX = 1.06
		eaveY     = 2.52
	)

	// 1. Twin 4-wheel steel bogie trucks resting at y = 0 (flange bottom at y = 0).
	for _, bz := range []float64{-2.10, 2.10} {
		mcbcrAddBogieTruck(ms.steel, bz, gaugeHalf, wheelR, flangeR, 0.58)
	}

	// Central cable grip shank descending between the bogies toward the track slot.
	mcbcrAddBox(ms.steel, 0, 0.34, 0, 0.16, 0.50, 0.72)
	mcbcrAddBox(ms.steel, 0, 0.14, 0, 0.08, 0.16, 0.42)

	// Full-length steel underframe longitudinal sills and cross-bearers.
	for _, sx := range []float64{-0.76, 0.76} {
		mcbcrAddBox(ms.steel, sx, deckY-0.07, 0, 0.10, 0.14, endZ*2-0.12)
	}
	for _, cz := range []float64{-3.55, -2.10, -1.0, 0, 1.0, 2.10, 3.55} {
		mcbcrAddBox(ms.steel, 0, deckY-0.07, cz, bodyHalfX*2-0.18, 0.10, 0.10)
	}

	// Front and rear slatted iron bumpers / cowcatchers.
	for _, dir := range []float64{-1, 1} {
		bz := dir * (endZ + 0.18)
		mcbcrAddBox(ms.steel, 0, deckY-0.06, bz, 1.92, 0.12, 0.14)
		// Slatted fender grate hanging below bumper.
		for i := -4; i <= 4; i++ {
			fx := float64(i) * 0.18
			mcbcrAddBox(ms.steel, fx, 0.32, dir*(endZ+0.24), 0.04, 0.36, 0.04)
		}
		mcbcrAddBox(ms.steel, 0, 0.17, dir*(endZ+0.28), 1.62, 0.05, 0.14)
		// Coupler pocket.
		mcbcrAddBox(ms.steel, 0, deckY-0.06, dir*(endZ+0.30), 0.26, 0.14, 0.16)
	}

	// 2. Wooden floor deck and iconic side step running boards along both open sections.
	mcbcrAddBox(ms.wood, 0, deckY+0.03, 0, bodyHalfX*2-0.04, 0.06, endZ*2-0.08)
	for _, side := range []float64{-1, 1} {
		for _, endSign := range []float64{-1, 1} {
			rbZ := endSign * (saloonZ + 0.96)
			rbLen := 1.88
			// Wide oak running board plank protruding beyond the body waist.
			mcbcrAddBox(ms.wood, side*(bodyHalfX+0.11), 0.35, rbZ, 0.24, 0.045, rbLen)
			// Steel stirrup support brackets under running board.
			for _, off := range []float64{-0.72, 0, 0.72} {
				mcbcrAddBox(ms.steel, side*(bodyHalfX-0.06), 0.48, rbZ+off, 0.04, 0.32, 0.05)
				mcbcrAddBox(ms.steel, side*(bodyHalfX+0.08), 0.31, rbZ+off, 0.30, 0.04, 0.05)
			}
		}
	}

	// 3. Central enclosed glazed saloon (z = -saloonZ .. +saloonZ).
	saloonLen := saloonZ * 2
	waistTopY := deckY + 0.84
	winTopY := eaveY - 0.14
	for _, side := range []float64{-1, 1} {
		wx := side * bodyHalfX
		// Lower varnished mahogany wainscot side wall.
		mcbcrAddBox(ms.bodyPrimary, wx, (deckY+0.06+waistTopY)*0.5, 0, 0.08, waistTopY-(deckY+0.06), saloonLen)
		// Cream recessed decorative trim molding on lower panels.
		mcbcrAddBox(ms.bodyAccent, wx+side*0.042, deckY+0.46, 0, 0.02, 0.46, saloonLen-0.28)
		mcbcrAddBox(ms.bodyPrimary, wx+side*0.048, deckY+0.46, 0, 0.02, 0.34, saloonLen-0.44)
		// Belt rail and upper fascia header.
		mcbcrAddBox(ms.bodyAccent, wx+side*0.02, waistTopY+0.03, 0, 0.10, 0.06, saloonLen+0.06)
		mcbcrAddBox(ms.bodyPrimary, wx, eaveY-0.07, 0, 0.09, 0.14, saloonLen+0.06)
		mcbcrAddBox(ms.bodyAccent, wx+side*0.02, eaveY-0.14, 0, 0.10, 0.04, saloonLen+0.06)

		// 5 vertical window mullions forming 4 glazed saloon window bays per side.
		for i := 0; i <= 4; i++ {
			mz := -saloonZ + float64(i)*(saloonLen/4.0)
			postW := 0.09
			if i == 0 || i == 4 {
				postW = 0.13
			}
			mcbcrAddBox(ms.bodyPrimary, wx, (waistTopY+winTopY)*0.5, mz, 0.09, winTopY-waistTopY, postW)
			mcbcrAddBox(ms.bodyAccent, wx+side*0.03, (waistTopY+winTopY)*0.5, mz, 0.04, winTopY-waistTopY-0.04, postW*0.55)
		}
		// Glazed window panes across the 4 bays.
		for i := 0; i < 4; i++ {
			bayZ := -saloonZ + (float64(i)+0.5)*(saloonLen/4.0)
			bayLen := saloonLen/4.0 - 0.10
			mcbcrAddBox(ms.glass, wx, (waistTopY+winTopY)*0.5, bayZ, 0.024, winTopY-waistTopY-0.06, bayLen)
			// Upper arched transom bar.
			mcbcrAddBox(ms.bodyAccent, wx+side*0.01, winTopY-0.18, bayZ, 0.05, 0.035, bayLen)
		}

		// Interior inward-facing slatted oak saloon benches.
		mcbcrAddSlattedBench(ms.wood, ms.steel, side*(bodyHalfX-0.28), deckY+0.06, 0, saloonLen-0.36, -side)
	}

	// End bulkheads of the central saloon with sliding wooden-and-glass doors.
	for _, endSign := range []float64{-1, 1} {
		bz := endSign * saloonZ
		// Left and right fixed bulkhead cheeks flanking the central 0.92m doorway.
		for _, side := range []float64{-1, 1} {
			cx := side * 0.76
			mcbcrAddBox(ms.bodyPrimary, cx, (deckY+0.06+waistTopY)*0.5, bz, 0.56, waistTopY-(deckY+0.06), 0.09)
			mcbcrAddBox(ms.bodyPrimary, side*1.01, (waistTopY+eaveY)*0.5, bz, 0.10, eaveY-waistTopY, 0.09)
			mcbcrAddBox(ms.bodyAccent, side*0.51, (waistTopY+eaveY)*0.5, bz, 0.08, eaveY-waistTopY, 0.09)
			mcbcrAddBox(ms.glass, cx, (waistTopY+winTopY)*0.5, bz, 0.42, winTopY-waistTopY-0.08, 0.024)
		}
		// Doorway header transom.
		mcbcrAddBox(ms.bodyPrimary, 0, eaveY-0.10, bz, bodyHalfX*2, 0.20, 0.10)

		// Twin sliding saloon door leaves (slide outward into pockets when -open=true).
		doorSlide := 0.0
		if open {
			doorSlide = 0.38
		}
		for _, side := range []float64{-1, 1} {
			dx := side * (0.23 + doorSlide)
			mcbcrAddBox(ms.wood, dx, deckY+0.44, bz+endSign*0.03, 0.44, 0.76, 0.045)
			mcbcrAddBox(ms.wood, dx, winTopY-0.05, bz+endSign*0.03, 0.44, 0.10, 0.045)
			mcbcrAddBox(ms.wood, dx-side*0.18, (waistTopY+winTopY)*0.5, bz+endSign*0.03, 0.08, winTopY-waistTopY, 0.045)
			mcbcrAddBox(ms.wood, dx+side*0.18, (waistTopY+winTopY)*0.5, bz+endSign*0.03, 0.08, winTopY-waistTopY, 0.045)
			mcbcrAddBox(ms.glass, dx, (waistTopY+winTopY)*0.5, bz+endSign*0.03, 0.28, winTopY-waistTopY-0.10, 0.02)
			// Brass door pull handle.
			mcbcrAddCylinder(ms.brass,
				[3]float64{dx - side*0.14, deckY + 0.88, bz + endSign*0.07},
				[3]float64{dx - side*0.14, deckY + 1.08, bz + endSign*0.07},
				0.012, 0.012, 8, true, true)
		}
	}

	// Warm interior ceiling dome lamps inside the saloon and under the open end hoods.
	for _, lz := range []float64{-2.80, -0.95, 0.0, 0.95, 2.80} {
		mcbcrAddDomeLamp(ms.brass, ms.lamp, 0, eaveY-0.06, lz, 0.11)
	}

	// 4. Open-air front & rear sections: outward-facing oak benches, curved dasher aprons,
	// vertical brass grab poles, gripman levers, headlamps, and brass bells.
	for _, endSign := range []float64{-1, 1} {
		openMidZ := endSign * (saloonZ + 0.96)
		// Outward-facing slatted oak benches on both sides of the open section.
		for _, side := range []float64{-1, 1} {
			mcbcrAddSlattedBench(ms.wood, ms.steel, side*0.64, deckY+0.06, openMidZ, 1.56, side)
			// Vertical polished brass grab poles from deck/running board to roof eave.
			for _, pz := range []float64{saloonZ + 0.35, saloonZ + 1.15, endZ - 0.10} {
				mcbcrAddCylinder(ms.brass,
					[3]float64{side * (bodyHalfX - 0.03), deckY + 0.04, endSign * pz},
					[3]float64{side * (bodyHalfX - 0.03), eaveY - 0.02, endSign * pz},
					0.022, 0.022, 10, true, true)
			}
			// Horizontal brass safety rail along the open end corner.
			mcbcrAddCylinder(ms.brass,
				[3]float64{side * (bodyHalfX - 0.03), deckY + 0.96, endSign * (saloonZ + 0.04)},
				[3]float64{side * (bodyHalfX - 0.03), deckY + 0.96, endSign * (endZ - 0.08)},
				0.016, 0.016, 8, true, true)
		}

		// Curved mahogany dasher apron at the front/rear end.
		mcbcrAddCurvedDasher(ms.bodyPrimary, ms.bodyAccent, ms.brass, endSign*endZ, endSign, bodyHalfX, deckY+0.06, 0.88)

		// Central gripman control stand: grip lever, brake lever, and quadrant rack.
		gripZ := endSign * (endZ - 0.56)
		mcbcrAddBox(ms.steel, 0, deckY+0.26, gripZ, 0.12, 0.42, 0.44)
		mcbcrAddCylinder(ms.steel,
			[3]float64{-0.05, deckY + 0.16, gripZ},
			[3]float64{-0.05, deckY + 1.32, gripZ - endSign*leverTilt},
			0.022, 0.018, 8, true, true)
		mcbcrAddCylinder(ms.brass,
			[3]float64{-0.05, deckY + 1.24, gripZ - endSign*leverTilt*0.92},
			[3]float64{-0.05, deckY + 1.40, gripZ - endSign*leverTilt*1.06},
			0.026, 0.024, 8, true, true)
		// Secondary track brake lever.
		mcbcrAddCylinder(ms.brass,
			[3]float64{0.10, deckY + 0.16, gripZ + endSign*0.08},
			[3]float64{0.10, deckY + 1.12, gripZ + endSign*(0.08+leverTilt*0.65)},
			0.018, 0.016, 8, true, true)

		// Front/rear brass-bezeled headlamp mounted on the dasher apron.
		mcbcrAddHeadlamp(ms.brass, ms.lamp, 0, deckY+0.52, endSign*(endZ+0.12), endSign, 0.16, 0.14)

		// Hanging brass cable-car gong bell beneath the roof hood.
		mcbcrAddBell(ms.brass, 0, eaveY-0.12, endSign*(endZ-0.28), 0.06, 0.14, 0.16, 14)
	}

	// 5. Cambered main roof, overhanging end hoods, and glazed clerestory monitor.
	mcbcrAddCamberedRoof(ms.bodyPrimary, ms.bodyAccent, 0, eaveY, 0, bodyHalfX+0.10, endZ+0.18, 0.22, 10)

	// Raised central clerestory monitor roof with glazed side transoms.
	const (
		monHalfX = 0.56
		monLen   = 5.60
		monBaseY = eaveY + 0.18
		monTopY  = eaveY + 0.52
	)
	for _, side := range []float64{-1, 1} {
		mx := side * monHalfX
		mcbcrAddBox(ms.bodyAccent, mx, monBaseY+0.04, 0, 0.06, 0.08, monLen)
		mcbcrAddBox(ms.bodyAccent, mx, monTopY-0.03, 0, 0.07, 0.06, monLen+0.08)
		mcbcrAddBox(ms.glass, mx, (monBaseY+monTopY)*0.5, 0, 0.024, monTopY-monBaseY-0.12, monLen-0.16)
		for i := 0; i <= 8; i++ {
			tz := -monLen*0.5 + float64(i)*(monLen/8.0)
			mcbcrAddBox(ms.bodyPrimary, mx, (monBaseY+monTopY)*0.5, tz, 0.06, monTopY-monBaseY, 0.06)
		}
	}
	for _, endSign := range []float64{-1, 1} {
		mcbcrAddBox(ms.bodyPrimary, 0, (monBaseY+monTopY)*0.5, endSign*monLen*0.5, monHalfX*2, monTopY-monBaseY, 0.07)
		// Destination route signboard on roof fascia.
		mcbcrAddBox(ms.bodyAccent, 0, eaveY+0.12, endSign*(endZ+0.12), 1.08, 0.18, 0.05)
		mcbcrAddBox(ms.brass, 0, eaveY+0.12, endSign*(endZ+0.15), 1.12, 0.03, 0.03)
	}
	mcbcrAddCamberedRoof(ms.bodyPrimary, ms.bodyAccent, 0, monTopY-0.01, 0, monHalfX+0.10, monLen*0.5+0.12, 0.13, 8)

	// Roof brass ventilators along the clerestory ridge (seed-varied count).
	for i := 0; i < ventCount; i++ {
		t := 0.0
		if ventCount > 1 {
			t = float64(i)/float64(ventCount-1) - 0.5
		}
		vz := t * (monLen - 1.10)
		mcbcrAddCylinder(ms.brass,
			[3]float64{0, monTopY + 0.10, vz},
			[3]float64{0, monTopY + 0.21, vz},
			0.055, 0.075, 10, true, true)
	}
}

// --- Style 2: Alpine Suspended Aerial Tramway Cabin ---

// mcbcrBuildAerial constructs a large alpine ski-resort suspended aerial tramway cabin
// (~2.8m wide x 4.8m long x 6.2m tall) with grounded landing skids, curved red/white aluminum
// body, panoramic wrap-around tinted windows, automatic sliding doors, roof luggage/ski basket,
// and tall articulated steel suspension hanger arm with an 8-sheave overhead roller carriage.
func mcbcrBuildAerial(ms *mcbcrMeshSet, open bool, rng *mcbcrRNG) {
	skiRackCount := 3 + int(rng.float64()*3) // 3..5 exterior ski quiver racks
	hangerLean := 0.24 + 0.08*rng.float64()

	const (
		skidH     = 0.18
		floorY    = 0.24
		waistY    = 1.18
		roofBaseY = 2.66
		roofTopY  = 2.94
		halfX     = 1.32
		halfZ     = 2.26
	)

	// 1. Grounded twin steel landing skids & underfloor structural frame (bottom at y = 0).
	for _, side := range []float64{-1, 1} {
		sx := side * 0.88
		mcbcrAddBox(ms.steel, sx, 0.055, 0, 0.14, 0.11, halfZ*2-0.36)
		// Upturned sled tips on skids.
		for _, endSign := range []float64{-1, 1} {
			mcbcrAddCylinder(ms.steel,
				[3]float64{sx, 0.055, endSign * (halfZ - 0.18)},
				[3]float64{sx, 0.18, endSign * (halfZ + 0.04)},
				0.065, 0.055, 8, true, true)
		}
		// Vertical mounting struts from skids to cabin floor.
		for _, sz := range []float64{-1.45, -0.45, 0.45, 1.45} {
			mcbcrAddBox(ms.steel, sx, 0.16, sz, 0.10, 0.14, 0.12)
		}
	}
	// Underfloor chassis pan and perimeter rub-rail bumper.
	mcbcrAddBox(ms.steel, 0, floorY-0.04, 0, halfX*2-0.22, 0.09, halfZ*2-0.22)
	mcbcrAddBox(ms.wood, 0, floorY+0.03, 0, halfX*2-0.16, 0.05, halfZ*2-0.16)

	// 2. Curved / chamfered octagonal alpine red & glacier-white aluminum lower cabin shell.
	// Lower red skirt with chamfered corners.
	mcbcrAddChamferedBand(ms.bodyPrimary, 0, floorY, waistY-0.10, halfX-0.08, halfZ-0.08, halfX, halfZ, 0.34)
	// Crisp glacier-white beltline accent band.
	mcbcrAddChamferedBand(ms.bodyAccent, 0, waistY-0.10, waistY+0.06, halfX, halfZ, halfX, halfZ, 0.34)
	// Black steel rub-rail around waist perimeter.
	mcbcrAddChamferedBand(ms.steel, 0, floorY+0.12, floorY+0.20, halfX-0.02, halfZ-0.02, halfX-0.02, halfZ-0.02, 0.34)

	// 3. Panoramic wrap-around glazed upper cabin with structural corner & side mullions.
	winBotY := waistY + 0.06
	winTopY := roofBaseY - 0.08
	winH := winTopY - winBotY
	winMidY := (winBotY + winTopY) * 0.5

	// 8 chamfered corner pillars.
	chamf := 0.34
	cornerPts := [][2]float64{
		{halfX - chamf, halfZ},
		{halfX, halfZ - chamf},
		{halfX, -(halfZ - chamf)},
		{halfX - chamf, -halfZ},
		{-(halfX - chamf), -halfZ},
		{-halfX, -(halfZ - chamf)},
		{-halfX, halfZ - chamf},
		{-(halfX - chamf), halfZ},
	}
	for _, cp := range cornerPts {
		mcbcrAddCylinder(ms.steel,
			[3]float64{cp[0], winBotY - 0.02, cp[1]},
			[3]float64{cp[0] * 0.94, winTopY + 0.04, cp[1] * 0.96},
			0.048, 0.044, 8, true, true)
	}

	// Front and rear panoramic wrap-around glass & angled corner glass.
	for _, endSign := range []float64{-1, 1} {
		// Main front/rear window pane.
		mcbcrAddSlopedPanel(ms.glass,
			[3]float64{-(halfX - chamf), winBotY, endSign * halfZ},
			[3]float64{halfX - chamf, winBotY, endSign * halfZ},
			[3]float64{(halfX - chamf) * 0.94, winTopY, endSign * halfZ * 0.96},
			[3]float64{-(halfX - chamf) * 0.94, winTopY, endSign * halfZ * 0.96},
			0.025)
		// Angled corner window panes.
		for _, side := range []float64{-1, 1} {
			p0 := [3]float64{side * (halfX - chamf), winBotY, endSign * halfZ}
			p1 := [3]float64{side * halfX, winBotY, endSign * (halfZ - chamf)}
			p2 := [3]float64{side * halfX * 0.94, winTopY, endSign * (halfZ - chamf) * 0.96}
			p3 := [3]float64{side * (halfX - chamf) * 0.94, winTopY, endSign * halfZ * 0.96}
			if side*endSign < 0 {
				p0, p1 = p1, p0
				p2, p3 = p3, p2
			}
			mcbcrAddSlopedPanel(ms.glass, p0, p1, p2, p3, 0.025)
		}
		// Front & rear twin alpine brow headlamps.
		for _, lx := range []float64{-0.58, 0.58} {
			mcbcrAddHeadlamp(ms.brass, ms.lamp, lx, roofBaseY+0.02, endSign*(halfZ*0.95+0.05), endSign, 0.11, 0.10)
		}
	}

	// Side panoramic windows and twin automatic sliding boarding doors on both sides.
	doorHalfW := 0.62
	doorSlide := 0.0
	if open {
		doorSlide = 0.54
	}
	for _, side := range []float64{-1, 1} {
		// Fixed side glass flanking the central 1.24m doorway.
		for _, endSign := range []float64{-1, 1} {
			z0 := endSign * doorHalfW
			z1 := endSign * (halfZ - chamf)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			mcbcrAddSlopedPanel(ms.glass,
				[3]float64{side * halfX, winBotY, z0},
				[3]float64{side * halfX, winBotY, z1},
				[3]float64{side * halfX * 0.94, winTopY, z1 * 0.96},
				[3]float64{side * halfX * 0.94, winTopY, z0 * 0.96},
				0.025)
			// Vertical door jamb mullion.
			mcbcrAddCylinder(ms.steel,
				[3]float64{side * halfX, winBotY - 0.02, endSign * doorHalfW},
				[3]float64{side * halfX * 0.94, winTopY + 0.04, endSign * doorHalfW},
				0.042, 0.040, 8, true, true)
		}

		// Exterior aluminum overhead sliding door rail.
		mcbcrAddBox(ms.steel, side*(halfX*0.95+0.03), winTopY+0.04, 0, 0.05, 0.06, 2.75)

		// Twin sliding door leaves (each 0.60m wide, sliding outward along Z when open).
		for _, leafSign := range []float64{-1, 1} {
			dz := leafSign * (0.31 + doorSlide)
			dx := side * (halfX + 0.03)
			// Lower red aluminum door panel.
			mcbcrAddBox(ms.bodyPrimary, dx, (floorY+0.12+waistY)*0.5, dz, 0.045, waistY-(floorY+0.12), 0.58)
			// White beltline strip on door leaf.
			mcbcrAddBox(ms.bodyAccent, dx+side*0.008, waistY-0.02, dz, 0.045, 0.12, 0.58)
			// Upper glazed door window and frame.
			mcbcrAddBox(ms.steel, dx, winTopY-0.04, dz, 0.045, 0.08, 0.58)
			mcbcrAddBox(ms.steel, dx, winMidY, dz-0.26, 0.045, winH, 0.06)
			mcbcrAddBox(ms.steel, dx, winMidY, dz+0.26, 0.045, winH, 0.06)
			mcbcrAddBox(ms.glass, dx, winMidY, dz, 0.02, winH-0.12, 0.46)
			// Vertical brushed grab handle.
			mcbcrAddCylinder(ms.brass,
				[3]float64{dx + side*0.04, waistY + 0.04, dz - leafSign*0.20},
				[3]float64{dx + side*0.04, waistY + 0.34, dz - leafSign*0.20},
				0.014, 0.014, 8, true, true)
		}

		// Exterior ski quiver baskets mounted on the lower red flanks (seed-varied count).
		for i := 0; i < skiRackCount; i++ {
			t := 0.0
			if skiRackCount > 1 {
				t = float64(i)/float64(skiRackCount-1) - 0.5
			}
			qz := t * 2.60
			if math.Abs(qz) < 0.78 {
				continue // keep clear of boarding doorway
			}
			mcbcrAddBox(ms.steel, side*(halfX+0.08), floorY+0.42, qz, 0.14, 0.52, 0.22)
		}
	}

	// Interior perimeter folding alpine wood benches, vertical grab poles, and ceiling lights.
	for _, endSign := range []float64{-1, 1} {
		mcbcrAddBox(ms.wood, 0, floorY+0.44, endSign*(halfZ-0.36), halfX*2-0.96, 0.05, 0.34)
		mcbcrAddBox(ms.steel, 0, floorY+0.24, endSign*(halfZ-0.36), halfX*2-1.10, 0.05, 0.06)
	}
	for _, px := range []float64{-0.46, 0.46} {
		for _, pz := range []float64{-0.95, 0.95} {
			mcbcrAddCylinder(ms.brass,
				[3]float64{px, floorY + 0.05, pz},
				[3]float64{px, roofBaseY - 0.04, pz},
				0.024, 0.024, 10, true, true)
		}
	}
	for _, lz := range []float64{-1.20, 0.0, 1.20} {
		mcbcrAddDomeLamp(ms.brass, ms.lamp, 0, roofBaseY-0.06, lz, 0.13)
	}

	// 4. Sloped aerodynamic white aluminum roof cap & roof luggage basket.
	mcbcrAddChamferedBand(ms.bodyAccent, 0, roofBaseY-0.08, roofBaseY+0.08, halfX*0.95, halfZ*0.97, halfX*0.92, halfZ*0.94, 0.32)
	mcbcrAddChamferedBand(ms.bodyAccent, 0, roofBaseY+0.08, roofTopY, halfX*0.92, halfZ*0.94, halfX*0.74, halfZ*0.78, 0.28)
	// Flat top roof cap.
	mcbcrAddBox(ms.bodyAccent, 0, roofTopY-0.02, 0, halfX*1.46, 0.05, halfZ*1.54)

	// Tubular steel roof luggage/ski basket around the rear roof deck.
	basketY := roofTopY + 0.16
	for _, side := range []float64{-1, 1} {
		mcbcrAddCylinder(ms.steel,
			[3]float64{side * 0.78, basketY, -1.55},
			[3]float64{side * 0.78, basketY, 1.55},
			0.024, 0.024, 8, true, true)
		for _, sz := range []float64{-1.50, -0.50, 0.50, 1.50} {
			mcbcrAddCylinder(ms.steel,
				[3]float64{side * 0.78, roofTopY - 0.02, sz},
				[3]float64{side * 0.78, basketY, sz},
				0.020, 0.020, 8, true, true)
		}
	}
	for _, ez := range []float64{-1.55, 1.55} {
		mcbcrAddCylinder(ms.steel,
			[3]float64{-0.78, basketY, ez},
			[3]float64{0.78, basketY, ez},
			0.024, 0.024, 8, true, true)
	}

	// 5. Tall articulated steel suspension hanger arm & 8-sheave overhead roller carriage.
	const (
		trunnionY = roofTopY + 0.14
		carriageY = 5.76
	)
	// Central roof pivot trunnion & hydraulic sway damper housing.
	mcbcrAddBox(ms.steel, 0, trunnionY, 0, 0.54, 0.28, 0.72)
	mcbcrAddCylinder(ms.brass,
		[3]float64{-0.32, trunnionY, 0},
		[3]float64{0.32, trunnionY, 0},
		0.075, 0.075, 12, true, true)

	// Twin sweeping C-curved steel hanger beams rising from roof trunnion to overhead carriage.
	for _, zOff := range []float64{-0.26, 0.26} {
		armPts := [][3]float64{
			{0.0, trunnionY + 0.08, zOff},
			{hangerLean * 0.65, 3.80, zOff},
			{hangerLean * 1.15, 4.65, zOff * 0.90},
			{hangerLean * 0.70, 5.38, zOff * 0.80},
			{0.0, carriageY - 0.08, zOff * 0.75},
		}
		mcbcrAddTubePath(ms.steel, armPts, 0.075, 10, true)
	}
	// Cross-bracing ladder struts between the twin hanger arms.
	braceLevels := [][2]float64{
		{hangerLean * 0.65, 3.80},
		{hangerLean * 1.15, 4.65},
		{hangerLean * 0.70, 5.38},
	}
	for _, bl := range braceLevels {
		mcbcrAddCylinder(ms.steel,
			[3]float64{bl[0], bl[1], -0.26},
			[3]float64{bl[0], bl[1], 0.26},
			0.040, 0.040, 8, true, true)
	}
	// Hydraulic sway damper cylinder linking roof to lower hanger arm.
	mcbcrAddCylinder(ms.brass,
		[3]float64{-0.42, trunnionY + 0.06, 0},
		[3]float64{hangerLean * 0.55, 3.72, 0},
		0.036, 0.030, 8, true, true)

	// Overhead articulated running-gear carriage frame (z = -1.70 .. +1.70).
	mcbcrAddBox(ms.steel, 0, carriageY, 0, 0.34, 0.24, 3.30)
	// Articulated rocker arms & 8 grooved steel roller-sheave wheels along the track rope.
	sheaveZs := []float64{-1.42, -1.02, -0.58, -0.18, 0.18, 0.58, 1.02, 1.42}
	for _, sz := range sheaveZs {
		mcbcrAddGroovedSheave(ms.steel, 0, carriageY+0.22, sz, 0.20, 0.145, 0.11, 14)
		// Brass axle nut caps.
		mcbcrAddCylinder(ms.brass,
			[3]float64{-0.18, carriageY + 0.22, sz},
			[3]float64{0.18, carriageY + 0.22, sz},
			0.036, 0.036, 8, true, true)
	}
	// Representative steel haul/track rope segment passing over the sheaves.
	mcbcrAddCylinder(ms.steel,
		[3]float64{0, carriageY + 0.38, -2.05},
		[3]float64{0, carriageY + 0.38, 2.05},
		0.028, 0.028, 10, true, true)
}

// --- Style 3: Steep Hillside Funicular Railcar ---

// mcbcrBuildFunicular constructs a steep-incline mountain railway funicular railcar
// (~2.55m wide x 8.2m long x 3.65m tall) with a grounded heavy steel wedge chassis,
// twin flanged-wheel bogies, 3 terraced stepped-floor passenger compartments with angled
// roof & panoramic window bays, sliding compartment doors, end operator balconies, and twin headlamps.
func mcbcrBuildFunicular(ms *mcbcrMeshSet, open bool, rng *mcbcrRNG) {
	ventJitter := 0.06 * (rng.float64() - 0.5)
	roofStepHeight := 0.38 + 0.04*rng.float64()

	const (
		wheelR    = 0.30
		flangeR   = 0.335
		gaugeHalf = 0.62
		halfX     = 1.18
		compLen   = 2.06
		baseFloor = 0.66
	)

	// 1. Grounded heavy steel bogies (front low, rear high truss) resting at y = 0.
	mcbcrAddBogieTruck(ms.steel, 2.45, gaugeHalf, wheelR, flangeR, 0.60)
	mcbcrAddBogieTruck(ms.steel, -2.45, gaugeHalf, wheelR, flangeR, 0.60)

	// Sloped heavy steel wedge chassis truss connecting the low front (+Z) to the raised rear (-Z).
	for _, side := range []float64{-1, 1} {
		sx := side * 0.86
		// Lower horizontal tie beam above bogies.
		mcbcrAddBox(ms.steel, sx, 0.56, 0, 0.12, 0.14, 7.60)
		// Angled upper chassis chord rising from front (y=0.64 at z=+3.8) to rear (y=1.44 at z=-3.8).
		mcbcrAddCylinder(ms.steel,
			[3]float64{sx, baseFloor - 0.02, 3.85},
			[3]float64{sx, baseFloor + 2*roofStepHeight - 0.02, -3.85},
			0.085, 0.085, 8, true, true)
		// Diagonal steel Warren truss struts filling the wedge under the uphill compartments.
		for i := 0; i < 6; i++ {
			zA := 2.8 - float64(i)*1.12
			zB := zA - 1.12
			tA := (3.85 - zA) / 7.70
			tB := (3.85 - zB) / 7.70
			yA := baseFloor - 0.02 + tA*(2*roofStepHeight)
			yB := baseFloor - 0.02 + tB*(2*roofStepHeight)
			mcbcrAddCylinder(ms.steel,
				[3]float64{sx, 0.58, zA},
				[3]float64{sx, yB, zB},
				0.045, 0.045, 6, true, true)
			mcbcrAddCylinder(ms.steel,
				[3]float64{sx, yA, zA},
				[3]float64{sx, 0.58, zA},
				0.045, 0.045, 6, true, true)
		}
	}
	// Underframe heavy cross-beams and central cable drum clamp.
	for _, cz := range []float64{-3.4, -2.45, -1.0, 0.0, 1.0, 2.45, 3.4} {
		mcbcrAddBox(ms.steel, 0, 0.56, cz, halfX*2-0.36, 0.12, 0.14)
	}
	mcbcrAddBox(ms.steel, 0, 0.36, 0, 0.32, 0.24, 0.65)

	// 2. Three terraced stepped-floor passenger compartments (i=0 front/low, i=1 mid, i=2 rear/high).
	doorSlide := 0.0
	if open {
		doorSlide = 0.52
	}
	for i := 0; i < 3; i++ {
		cz := (1.0 - float64(i)) * compLen // +2.06, 0.0, -2.06
		fy := baseFloor + float64(i)*roofStepHeight
		waistY := fy + 0.86
		eaveY := fy + 1.98
		winTopY := eaveY - 0.12

		// Compartment wooden floor deck & interior oak benches.
		mcbcrAddBox(ms.wood, 0, fy+0.03, cz, halfX*2-0.06, 0.06, compLen+0.04)
		for _, benchOff := range []float64{-0.64, 0.64} {
			mcbcrAddBox(ms.wood, 0, fy+0.44, cz+benchOff, halfX*2-0.46, 0.05, 0.36)
			mcbcrAddBox(ms.wood, 0, fy+0.72, cz+benchOff*1.16, halfX*2-0.46, 0.34, 0.05)
			mcbcrAddBox(ms.steel, 0, fy+0.24, cz+benchOff, halfX*2-0.66, 0.05, 0.06)
		}

		// Warm ceiling dome light inside each terraced compartment.
		mcbcrAddDomeLamp(ms.brass, ms.lamp, 0, eaveY-0.06, cz, 0.12)

		// Compartment side walls, panoramic window bays, and sliding doors.
		for _, side := range []float64{-1, 1} {
			wx := side * halfX
			// Lower enamel body panels flanking the 0.78m doorway.
			mcbcrAddBox(ms.bodyPrimary, wx, (fy+0.06+waistY)*0.5, cz-0.68, 0.08, waistY-(fy+0.06), 0.70)
			mcbcrAddBox(ms.bodyPrimary, wx, (fy+0.06+waistY)*0.5, cz+0.68, 0.08, waistY-(fy+0.06), 0.70)
			// Ivory beltline trim strips.
			mcbcrAddBox(ms.bodyAccent, wx+side*0.02, waistY+0.02, cz-0.68, 0.10, 0.06, 0.72)
			mcbcrAddBox(ms.bodyAccent, wx+side*0.02, waistY+0.02, cz+0.68, 0.10, 0.06, 0.72)
			// Upper fascia header running full compartment length.
			mcbcrAddBox(ms.bodyPrimary, wx, eaveY-0.06, cz, 0.09, 0.14, compLen+0.04)
			mcbcrAddBox(ms.bodyAccent, wx+side*0.02, eaveY-0.12, cz, 0.10, 0.04, compLen+0.04)

			// Corner and door-jamb mullions.
			for _, mz := range []float64{-compLen * 0.5, -0.34, 0.34, compLen * 0.5} {
				mcbcrAddBox(ms.bodyPrimary, wx, (waistY+eaveY)*0.5, cz+mz, 0.09, eaveY-waistY, 0.09)
			}
			// Panoramic side windows flanking the compartment door.
			for _, wz := range []float64{-0.68, 0.68} {
				mcbcrAddBox(ms.glass, wx, (waistY+winTopY)*0.5, cz+wz, 0.024, winTopY-waistY-0.06, 0.58)
			}

			// Sliding compartment door leaf (slides toward rear of bay when -open=true).
			dz := cz - doorSlide
			dx := wx + side*0.035
			mcbcrAddBox(ms.bodyPrimary, dx, (fy+0.08+waistY)*0.5, dz, 0.045, waistY-(fy+0.08), 0.64)
			mcbcrAddBox(ms.bodyAccent, dx+side*0.008, waistY+0.01, dz, 0.045, 0.08, 0.64)
			mcbcrAddBox(ms.bodyPrimary, dx, winTopY-0.04, dz, 0.045, 0.08, 0.64)
			mcbcrAddBox(ms.bodyPrimary, dx, (waistY+winTopY)*0.5, dz-0.28, 0.045, winTopY-waistY, 0.07)
			mcbcrAddBox(ms.bodyPrimary, dx, (waistY+winTopY)*0.5, dz+0.28, 0.045, winTopY-waistY, 0.07)
			mcbcrAddBox(ms.glass, dx, (waistY+winTopY)*0.5, dz, 0.02, winTopY-waistY-0.10, 0.50)
			// Brass exterior grab handle beside each doorway.
			mcbcrAddCylinder(ms.brass,
				[3]float64{wx + side*0.06, fy + 0.72, cz + 0.36},
				[3]float64{wx + side*0.06, fy + 1.38, cz + 0.36},
				0.015, 0.015, 8, true, true)
		}

		// Stepped transverse partition riser wall between compartments.
		if i > 0 {
			pz := cz + compLen*0.5
			mcbcrAddBox(ms.bodyPrimary, 0, fy+0.42, pz, halfX*2-0.08, 0.88, 0.08)
			mcbcrAddBox(ms.glass, 0, fy+1.36, pz, halfX*2-0.32, 0.90, 0.024)
			mcbcrAddBox(ms.bodyPrimary, 0, eaveY-0.06, pz, halfX*2, 0.22, 0.09)
		}

		// Terraced cambered roof section over this compartment.
		mcbcrAddCamberedRoof(ms.bodyPrimary, ms.bodyAccent, 0, eaveY, cz, halfX+0.10, compLen*0.5+0.06, 0.18, 8)
		// Steel roof vent pod with subtle seed jitter.
		mcbcrAddBox(ms.steel, 0, eaveY+0.22, cz+ventJitter, 0.56, 0.11, 0.44)
	}

	// 3. Downhill front (+Z, low) and uphill rear (-Z, high) operator balconies with brass railings,
	// control brake wheels, brass bells, and twin headlamps.
	balconies := []struct {
		endSign float64
		floorY  float64
		eaveY   float64
		startZ  float64
		endZ    float64
	}{
		{1, baseFloor, baseFloor + 1.98, 3.09, 3.96},
		{-1, baseFloor + 2*roofStepHeight, baseFloor + 2*roofStepHeight + 1.98, -3.09, -3.96},
	}

	for _, b := range balconies {
		midZ := (b.startZ + b.endZ) * 0.5
		bLen := math.Abs(b.endZ - b.startZ)
		// Balcony wooden floor deck.
		mcbcrAddBox(ms.wood, 0, b.floorY+0.03, midZ, halfX*2-0.10, 0.06, bLen)
		// End bulkhead wall separating outer compartment from balcony.
		mcbcrAddBox(ms.bodyPrimary, 0, b.floorY+0.44, b.startZ, halfX*2-0.04, 0.84, 0.09)
		mcbcrAddBox(ms.glass, 0, b.floorY+1.34, b.startZ, halfX*2-0.36, 0.92, 0.024)
		mcbcrAddBox(ms.bodyPrimary, 0, b.eaveY-0.06, b.startZ, halfX*2, 0.20, 0.09)

		// Curved front/rear enamel dasher apron with ivory stripe.
		mcbcrAddCurvedDasher(ms.bodyPrimary, ms.bodyAccent, ms.brass, b.endZ, b.endSign, halfX-0.04, b.floorY+0.06, 0.90)

		// Brass corner stanchions & side safety rails.
		for _, side := range []float64{-1, 1} {
			mcbcrAddCylinder(ms.brass,
				[3]float64{side * (halfX - 0.06), b.floorY + 0.06, b.endZ - b.endSign*0.08},
				[3]float64{side * (halfX - 0.06), b.eaveY - 0.02, b.endZ - b.endSign*0.08},
				0.022, 0.022, 10, true, true)
			mcbcrAddCylinder(ms.brass,
				[3]float64{side * (halfX - 0.06), b.floorY + 0.92, b.startZ},
				[3]float64{side * (halfX - 0.06), b.floorY + 0.92, b.endZ - b.endSign*0.08},
				0.018, 0.018, 8, true, true)
		}

		// Operator brake pedestal & brass handwheel.
		pedZ := b.endZ - b.endSign*0.36
		mcbcrAddCylinder(ms.steel,
			[3]float64{0, b.floorY + 0.06, pedZ},
			[3]float64{0, b.floorY + 0.98, pedZ},
			0.055, 0.048, 10, true, true)
		mcbcrAddCylinder(ms.brass,
			[3]float64{0, b.floorY + 0.98, pedZ},
			[3]float64{0, b.floorY + 1.03, pedZ},
			0.22, 0.22, 14, true, true)

		// Overhanging balcony roof hood and brass gong bell.
		mcbcrAddCamberedRoof(ms.bodyPrimary, ms.bodyAccent, 0, b.eaveY, midZ, halfX+0.08, bLen*0.5+0.12, 0.16, 8)
		mcbcrAddBell(ms.brass, 0, b.eaveY-0.12, b.endZ-b.endSign*0.20, 0.05, 0.12, 0.14, 12)

		// Twin brass-bezeled headlamps on each end.
		for _, lx := range []float64{-0.56, 0.56} {
			mcbcrAddHeadlamp(ms.brass, ms.lamp, lx, b.floorY+0.52, b.endZ+b.endSign*0.12, b.endSign, 0.13, 0.12)
		}

		// Heavy steel end bumper beam.
		mcbcrAddBox(ms.steel, 0, b.floorY-0.06, b.endZ+b.endSign*0.16, halfX*2-0.24, 0.14, 0.14)
	}
}

// --- Shared Architectural & Mechanical Sub-Assemblies ---

func mcbcrAddBogieTruck(m *mcbcrSubmesh, centerZ, gaugeHalf, wheelR, flangeR, frameY float64) {
	axleOff := 0.56
	// Grounded so wheel flange bottom touches y = 0.
	axleY := flangeR
	for _, dz := range []float64{-axleOff, axleOff} {
		az := centerZ + dz
		// Solid steel axle shaft.
		mcbcrAddCylinder(m,
			[3]float64{-(gaugeHalf + 0.14), axleY, az},
			[3]float64{gaugeHalf + 0.14, axleY, az},
			0.055, 0.055, 10, true, true)
		// Left and right flanged steel wheels.
		for _, side := range []float64{-1, 1} {
			mcbcrAddFlangedWheel(m, side*gaugeHalf, axleY, az, wheelR, flangeR, 0.10, 0.03, side, 16)
		}
	}
	// Twin steel bogie sideframes, coil spring packs, and bolster beam.
	for _, side := range []float64{-1, 1} {
		fx := side * (gaugeHalf + 0.12)
		mcbcrAddBox(m, fx, axleY+0.04, centerZ, 0.08, 0.16, axleOff*2+0.36)
		mcbcrAddBox(m, fx, frameY-0.04, centerZ, 0.12, 0.08, 0.44)
		// Coil spring cylinders.
		for _, sz := range []float64{-0.14, 0.14} {
			mcbcrAddCylinder(m,
				[3]float64{fx, axleY + 0.10, centerZ + sz},
				[3]float64{fx, frameY - 0.06, centerZ + sz},
				0.05, 0.05, 8, true, true)
		}
	}
	// Central bogie bolster crossbeam.
	mcbcrAddBox(m, 0, frameY-0.05, centerZ, (gaugeHalf+0.12)*2, 0.10, 0.28)
}

func mcbcrAddFlangedWheel(m *mcbcrSubmesh, cx, cy, cz, rTread, rFlange, width, flangeW, side float64, segs int) {
	halfW := width * 0.5
	// Main wheel tread cylinder.
	mcbcrAddCylinder(m,
		[3]float64{cx - halfW, cy, cz},
		[3]float64{cx + halfW, cy, cz},
		rTread, rTread, segs, true, true)
	// Inner rail flange disc.
	inward := -side
	fx0 := cx + inward*(halfW-flangeW)
	fx1 := cx + inward*halfW
	mcbcrAddCylinder(m,
		[3]float64{fx0, cy, cz},
		[3]float64{fx1, cy, cz},
		rFlange, rFlange, segs, true, true)
	// Outer axle hub boss.
	mcbcrAddCylinder(m,
		[3]float64{cx + side*halfW, cy, cz},
		[3]float64{cx + side*(halfW+0.05), cy, cz},
		0.095, 0.085, 10, true, true)
}

func mcbcrAddGroovedSheave(m *mcbcrSubmesh, cx, cy, cz, rOuter, rGroove, width float64, segs int) {
	halfW := width * 0.5
	// Left cheek, inner grooved channel, and right cheek.
	mcbcrAddCylinder(m,
		[3]float64{cx - halfW, cy, cz},
		[3]float64{cx - halfW*0.35, cy, cz},
		rOuter, rGroove, segs, true, false)
	mcbcrAddCylinder(m,
		[3]float64{cx - halfW*0.35, cy, cz},
		[3]float64{cx + halfW*0.35, cy, cz},
		rGroove, rGroove, segs, false, false)
	mcbcrAddCylinder(m,
		[3]float64{cx + halfW*0.35, cy, cz},
		[3]float64{cx + halfW, cy, cz},
		rGroove, rOuter, segs, false, true)
}

func mcbcrAddSlattedBench(wood, steel *mcbcrSubmesh, cx, floorY, cz, length, facingX float64) {
	// 4 longitudinal oak seat slats.
	seatY := floorY + 0.42
	for i := 0; i < 4; i++ {
		off := (float64(i)/3.0 - 0.5) * 0.30
		mcbcrAddBox(wood, cx+off, seatY, cz, 0.068, 0.032, length)
	}
	// 3 slatted oak backrest planks on the back side opposite facingX.
	backX := cx - facingX*0.18
	for i := 0; i < 3; i++ {
		by := seatY + 0.14 + float64(i)*0.11
		mcbcrAddBox(wood, backX, by, cz, 0.032, 0.085, length)
	}
	// Cast-iron bench legs and armrests.
	for _, zOff := range []float64{-length * 0.44, 0, length * 0.44} {
		mcbcrAddBox(steel, cx-0.12, floorY+0.21, cz+zOff, 0.04, 0.42, 0.04)
		mcbcrAddBox(steel, cx+0.12, floorY+0.21, cz+zOff, 0.04, 0.42, 0.04)
		mcbcrAddBox(steel, cx, seatY-0.02, cz+zOff, 0.32, 0.04, 0.04)
		mcbcrAddBox(steel, backX, seatY+0.24, cz+zOff, 0.04, 0.44, 0.04)
	}
}

func mcbcrAddCurvedDasher(bodyPrimary, bodyAccent, brass *mcbcrSubmesh, endZ, dirZ, halfX, baseY, height float64) {
	const segs = 8
	bow := 0.12
	for i := 0; i < segs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(segs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		x0, x1 := t0*(halfX-0.04), t1*(halfX-0.04)
		z0 := endZ + dirZ*bow*(1.0-t0*t0)
		z1 := endZ + dirZ*bow*(1.0-t1*t1)
		p0 := [3]float64{x0, baseY, z0}
		p1 := [3]float64{x1, baseY, z1}
		p2 := [3]float64{x1, baseY + height, z1}
		p3 := [3]float64{x0, baseY + height, z0}
		if dirZ < 0 {
			p0, p1 = p1, p0
			p2, p3 = p3, p2
		}
		mcbcrAddSlopedPanel(bodyPrimary, p0, p1, p2, p3, 0.06)

		// Cream accent stripe mid-height on the dasher.
		s0 := [3]float64{x0, baseY + height*0.52, z0 + dirZ*0.036}
		s1 := [3]float64{x1, baseY + height*0.52, z1 + dirZ*0.036}
		s2 := [3]float64{x1, baseY + height*0.72, z1 + dirZ*0.036}
		s3 := [3]float64{x0, baseY + height*0.72, z0 + dirZ*0.036}
		if dirZ < 0 {
			s0, s1 = s1, s0
			s2, s3 = s3, s2
		}
		mcbcrAddSlopedPanel(bodyAccent, s0, s1, s2, s3, 0.02)

		// Polished brass top coping rail along the dasher lip.
		mcbcrAddCylinder(brass,
			[3]float64{x0, baseY + height + 0.02, z0},
			[3]float64{x1, baseY + height + 0.02, z1},
			0.026, 0.026, 8, true, true)
	}
}

func mcbcrAddCamberedRoof(primary, accent *mcbcrSubmesh, cx, baseY, cz, halfX, halfZ, crownH float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	thick := 0.06
	for i := 0; i < segs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(segs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		x0 := cx + t0*halfX
		x1 := cx + t1*halfX
		y0 := baseY + crownH*(1.0-t0*t0)
		y1 := baseY + crownH*(1.0-t1*t1)

		// Top roof surface strip.
		primary.addFlatQuad(
			[3]float64{x0, y0 + thick, cz + halfZ},
			[3]float64{x1, y1 + thick, cz + halfZ},
			[3]float64{x1, y1 + thick, cz - halfZ},
			[3]float64{x0, y0 + thick, cz - halfZ},
			[2]float64{float64(i) / float64(segs), 1},
			[2]float64{float64(i+1) / float64(segs), 1},
			[2]float64{float64(i+1) / float64(segs), 0},
			[2]float64{float64(i) / float64(segs), 0},
		)
		// Underside soffit surface strip.
		accent.addFlatQuad(
			[3]float64{x0, y0, cz - halfZ},
			[3]float64{x1, y1, cz - halfZ},
			[3]float64{x1, y1, cz + halfZ},
			[3]float64{x0, y0, cz + halfZ},
			[2]float64{float64(i) / float64(segs), 0},
			[2]float64{float64(i+1) / float64(segs), 0},
			[2]float64{float64(i+1) / float64(segs), 1},
			[2]float64{float64(i) / float64(segs), 1},
		)
		// Front and rear arched fascia edge quads.
		accent.addFlatQuad(
			[3]float64{x0, y0, cz + halfZ},
			[3]float64{x1, y1, cz + halfZ},
			[3]float64{x1, y1 + thick, cz + halfZ},
			[3]float64{x0, y0 + thick, cz + halfZ},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
		accent.addFlatQuad(
			[3]float64{x1, y1, cz - halfZ},
			[3]float64{x0, y0, cz - halfZ},
			[3]float64{x0, y0 + thick, cz - halfZ},
			[3]float64{x1, y1 + thick, cz - halfZ},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
	}
	// Left and right eave trim edges.
	for _, side := range []float64{-1, 1} {
		mcbcrAddBox(accent, cx+side*halfX, baseY+thick*0.5, cz, 0.04, thick+0.02, halfZ*2)
	}
}

func mcbcrAddChamferedBand(m *mcbcrSubmesh, cx, y0, y1, hx0, hz0, hx1, hz1, chamf float64) {
	ring := func(hx, hz float64) [][2]float64 {
		c := math.Min(chamf, math.Min(hx, hz)*0.5)
		return [][2]float64{
			{cx + hx - c, hz},
			{cx + hx, hz - c},
			{cx + hx, -(hz - c)},
			{cx + hx - c, -hz},
			{cx - (hx - c), -hz},
			{cx - hx, -(hz - c)},
			{cx - hx, hz - c},
			{cx - (hx - c), hz},
		}
	}
	bot := ring(hx0, hz0)
	top := ring(hx1, hz1)
	n := len(bot)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Outward winding around +Y axis.
		a := [3]float64{bot[j][0], y0, bot[j][1]}
		b := [3]float64{bot[i][0], y0, bot[i][1]}
		c := [3]float64{top[i][0], y1, top[i][1]}
		d := [3]float64{top[j][0], y1, top[j][1]}
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		m.addFlatQuad(a, d, c, b, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1}, [2]float64{u0, 0})
	}
}

func mcbcrAddHeadlamp(brass, lamp *mcbcrSubmesh, cx, cy, cz, dirZ, radius, depth float64) {
	zBack := cz - dirZ*depth*0.6
	zFront := cz + dirZ*depth*0.4
	// Cylindrical brass lamp body.
	mcbcrAddCylinder(brass,
		[3]float64{cx, cy, zBack},
		[3]float64{cx, cy, zFront},
		radius*0.86, radius, 14, true, false)
	// Flared outer brass bezel rim.
	mcbcrAddCylinder(brass,
		[3]float64{cx, cy, zFront - dirZ*0.01},
		[3]float64{cx, cy, zFront + dirZ*0.03},
		radius, radius*1.08, 14, false, true)
	// Glowing headlamp lens disc.
	mcbcrAddCylinder(lamp,
		[3]float64{cx, cy, zFront - dirZ*0.005},
		[3]float64{cx, cy, zFront + dirZ*0.022},
		radius*0.84, radius*0.80, 14, false, true)
}

func mcbcrAddDomeLamp(brass, lamp *mcbcrSubmesh, cx, cy, cz, radius float64) {
	// Brass ceiling collar.
	mcbcrAddCylinder(brass,
		[3]float64{cx, cy + 0.02, cz},
		[3]float64{cx, cy - 0.02, cz},
		radius*1.08, radius*0.98, 12, true, true)
	// Glowing warm frosted glass dome.
	mcbcrAddCylinder(lamp,
		[3]float64{cx, cy - 0.02, cz},
		[3]float64{cx, cy - 0.075, cz},
		radius*0.88, radius*0.58, 12, false, true)
}

func mcbcrAddBell(brass *mcbcrSubmesh, cx, topY, cz, rTop, rBot, height float64, segs int) {
	// Mounting stem.
	mcbcrAddCylinder(brass,
		[3]float64{cx, topY + 0.05, cz},
		[3]float64{cx, topY, cz},
		0.02, 0.025, 8, true, true)
	// Upper bell crown.
	mcbcrAddCylinder(brass,
		[3]float64{cx, topY, cz},
		[3]float64{cx, topY - height*0.55, cz},
		rTop, (rTop+rBot)*0.52, segs, true, false)
	// Flared lower bell skirt.
	mcbcrAddCylinder(brass,
		[3]float64{cx, topY - height*0.55, cz},
		[3]float64{cx, topY - height, cz},
		(rTop+rBot)*0.52, rBot, segs, false, true)
	// Clapper striker bead.
	mcbcrAddCylinder(brass,
		[3]float64{cx, topY - height*0.85, cz},
		[3]float64{cx, topY - height - 0.04, cz},
		0.022, 0.028, 8, true, true)
}

// --- Low-Level Procedural Geometry Primitives ---

func mcbcrAddBox(m *mcbcrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +Z front
	m.addFlatQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z back
	m.addFlatQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
	// +X right
	m.addFlatQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X left
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y top
	m.addFlatQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y bottom
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
}

func mcbcrAddSlopedPanel(m *mcbcrSubmesh, p0, p1, p2, p3 [3]float64, thickness float64) {
	n := mcbcrCross3(mcbcrSub3(p1, p0), mcbcrSub3(p2, p0))
	nx, ny, nz := mcbcrNormalize3(n[0], n[1], n[2])
	halfT := thickness * 0.5
	off := [3]float64{nx * halfT, ny * halfT, nz * halfT}

	f0, f1, f2, f3 := mcbcrAdd3(p0, off), mcbcrAdd3(p1, off), mcbcrAdd3(p2, off), mcbcrAdd3(p3, off)
	b0, b1, b2, b3 := mcbcrSub3(p0, off), mcbcrSub3(p1, off), mcbcrSub3(p2, off), mcbcrSub3(p3, off)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// Front face
	m.addFlatQuad(f0, f1, f2, f3, uv00, uv10, uv11, uv01)
	// Back face
	m.addFlatQuad(b1, b0, b3, b2, uv00, uv10, uv11, uv01)
	// Edge rims
	m.addFlatQuad(b0, b1, f1, f0, uv00, uv10, uv11, uv01)
	m.addFlatQuad(b1, b2, f2, f1, uv00, uv10, uv11, uv01)
	m.addFlatQuad(b2, b3, f3, f2, uv00, uv10, uv11, uv01)
	m.addFlatQuad(b3, b0, f0, f3, uv00, uv10, uv11, uv01)
}

func mcbcrAddCylinder(m *mcbcrSubmesh, a, b [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dir := mcbcrSub3(b, a)
	length := mcbcrLen3(dir)
	if length < 1e-8 {
		return
	}
	axis := mcbcrScale3(dir, 1.0/length)
	u, v := mcbcrBasis(axis)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcbcrAdd3(mcbcrScale3(u, ca), mcbcrScale3(v, sa))
		nrm := mcbcrAdd3(radial, mcbcrScale3(axis, slope))
		nx, ny, nz := mcbcrNormalize3(nrm[0], nrm[1], nrm[2])

		p0 := mcbcrAdd3(a, mcbcrScale3(radial, r0))
		p1 := mcbcrAdd3(b, mcbcrScale3(radial, r1))
		uCoord := float64(i) / float64(segs)
		ring0[i] = m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, uCoord, 0)
		ring1[i] = m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		cIdx := m.addVertex(a[0], a[1], a[2], -axis[0], -axis[1], -axis[2], 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcbcrAdd3(mcbcrScale3(u, ca), mcbcrScale3(v, sa))
			p := mcbcrAdd3(a, mcbcrScale3(radial, r0))
			capVerts[i] = m.addVertex(p[0], p[1], p[2], -axis[0], -axis[1], -axis[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(b[0], b[1], b[2], axis[0], axis[1], axis[2], 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcbcrAdd3(mcbcrScale3(u, ca), mcbcrScale3(v, sa))
			p := mcbcrAdd3(b, mcbcrScale3(radial, r1))
			capVerts[i] = m.addVertex(p[0], p[1], p[2], axis[0], axis[1], axis[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func mcbcrAddTubePath(m *mcbcrSubmesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		mcbcrAddCylinder(m, pts[i], pts[i+1], radius, radius, segs, c0, c1)
	}
}

// --- Math, Color, RNG, and Atomic I/O Helpers ---

func mcbcrBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mcbcrDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mcbcrCross3(ref, axis)
	ux, uy, uz := mcbcrNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mcbcrCross3(axis, u)
	vx, vy, vz := mcbcrNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mcbcrAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcbcrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcbcrScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcbcrDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcbcrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcbcrLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcbcrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcbcrHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mcbcrSRGBToLinear(float64(r) / 255.0),
		mcbcrSRGBToLinear(float64(g) / 255.0),
		mcbcrSRGBToLinear(float64(b) / 255.0),
	}
}

func mcbcrSRGBToLinear(c float64) float64 {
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

func mcbcrVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mcbcrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcbcrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcbcrCleanZero(v[0]), mcbcrCleanZero(v[1]), mcbcrCleanZero(v[2])}
}

type mcbcrRNG struct {
	state uint64
}

func mcbcrNewRNG(seed int64) *mcbcrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcbcrRNG{state: s}
}

func (r *mcbcrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcbcrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcbcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcablecar-*.tmp")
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
