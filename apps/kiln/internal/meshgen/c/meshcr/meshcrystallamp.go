package meshcr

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

var MeshcrystallampCommand = &clikit.Command{
	Name:    "meshcrystallamp",
	Summary: "Generate procedural fantasy crystal lamp GLBs (elven streetlamp, dwarven sconce pillar, wizard's desk lantern)",
	Define:  mclmpDefine,
}

const (
	mclmpDefaultStyle = "elven"
	mclmpDefaultLit   = true
	mclmpDefaultSeed  = int64(1)
)

type mclmpOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	lit    bool
	seed   int64
}

type mclmpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclmpResult struct {
	clikit.Result
	mclmpReport
}

func mclmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mclmpDefaultStyle, "crystal lamp `style`: elven, dwarven, or lantern")
	fs.Float64Var(&width, "width", 0, "optional overall width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional overall depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall height in `metres` (0 uses style default: 3.4m elven, 1.55m dwarven, 0.48m lantern)")
	fs.BoolVar(&lit, "lit", mclmpDefaultLit, "illuminate the crystal core with emissive glow")
	fs.Int64Var(&seed, "seed", mclmpDefaultSeed, "deterministic PRNG `seed` for crystal facet and ornament variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crystallamp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crystallamp needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "elven", "dwarven", "lantern":
		default:
			return clikit.Usagef("-style must be elven, dwarven, or lantern, got %q", style)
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

		opts := mclmpOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mclmpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclmpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcrystallamp"},
			mclmpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.3gx%.3gx%.3gm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclmpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mclmpSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mclmpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mclmpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mclmpSubmesh) addFlatTri(a, b, c [3]float64, uvA, uvB, uvC [2]float64) {
	n := mclmpCross3(mclmpSub3(b, a), mclmpSub3(c, a))
	nx, ny, nz := mclmpNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, uvA[0], uvA[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, uvB[0], uvB[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uvC[0], uvC[1])
	m.addTri(ia, ib, ic)
}

func (m *mclmpSubmesh) addFlatQuad(a, b, c, d [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	n := mclmpCross3(mclmpSub3(b, a), mclmpSub3(c, a))
	nx, ny, nz := mclmpNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, uvA[0], uvA[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, uvB[0], uvB[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uvC[0], uvC[1])
	id := m.addVertex(d[0], d[1], d[2], nx, ny, nz, uvD[0], uvD[1])
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

type mclmpMeshSet struct {
	stone   *mclmpSubmesh
	primary *mclmpSubmesh
	accent  *mclmpSubmesh
	iron    *mclmpSubmesh
	crystal *mclmpSubmesh
}

func mclmpNewMeshSet() *mclmpMeshSet {
	return &mclmpMeshSet{
		stone:   &mclmpSubmesh{},
		primary: &mclmpSubmesh{},
		accent:  &mclmpSubmesh{},
		iron:    &mclmpSubmesh{},
		crystal: &mclmpSubmesh{},
	}
}

func (ms *mclmpMeshSet) all() []*mclmpSubmesh {
	return []*mclmpSubmesh{ms.stone, ms.primary, ms.accent, ms.iron, ms.crystal}
}

type mclmpMaterialGroup struct {
	mesh *mclmpSubmesh
	mat  scenemodel.Material
}

func mclmpMaterialsForStyle(style string, lit bool, ms *mclmpMeshSet) []mclmpMaterialGroup {
	switch style {
	case "dwarven":
		amberBase := mclmpHex(0xf5, 0xa6, 0x23)
		amberEmissive := math3d.Vec3{}
		if lit {
			amberEmissive = math3d.Vec3{
				X: float32(amberBase[0] * 2.8),
				Y: float32(amberBase[1] * 2.2),
				Z: float32(amberBase[2] * 1.4),
			}
		}
		return []mclmpMaterialGroup{
			{
				mesh: ms.stone,
				mat: scenemodel.Material{
					Name:      "dwarven_basalt_stone",
					BaseColor: mclmpVec4(mclmpHex(0x36, 0x39, 0x3f), 1),
					Roughness: 0.84,
					Metallic:  0.05,
				},
			},
			{
				mesh: ms.primary,
				mat: scenemodel.Material{
					Name:      "dwarven_burnished_bronze",
					BaseColor: mclmpVec4(mclmpHex(0xb8, 0x7d, 0x3c), 1),
					Roughness: 0.34,
					Metallic:  0.86,
				},
			},
			{
				mesh: ms.accent,
				mat: scenemodel.Material{
					Name:      "dwarven_gilded_brass",
					BaseColor: mclmpVec4(mclmpHex(0xd4, 0xa3, 0x4b), 1),
					Roughness: 0.26,
					Metallic:  0.90,
				},
			},
			{
				mesh: ms.iron,
				mat: scenemodel.Material{
					Name:      "dwarven_wrought_iron",
					BaseColor: mclmpVec4(mclmpHex(0x28, 0x2b, 0x30), 1),
					Roughness: 0.52,
					Metallic:  0.82,
				},
			},
			{
				mesh: ms.crystal,
				mat: scenemodel.Material{
					Name:      "dwarven_amber_crystal",
					BaseColor: mclmpVec4(amberBase, 0.88),
					Roughness: 0.12,
					Metallic:  0.06,
					Emissive:  amberEmissive,
					AlphaMode: render3d.AlphaBlend,
				},
			},
		}

	case "lantern":
		amethystBase := mclmpHex(0xa8, 0x4c, 0xf0)
		amethystEmissive := math3d.Vec3{}
		if lit {
			amethystEmissive = math3d.Vec3{
				X: float32(amethystBase[0] * 2.5),
				Y: float32(amethystBase[1] * 2.0),
				Z: float32(amethystBase[2] * 3.0),
			}
		}
		return []mclmpMaterialGroup{
			{
				mesh: ms.stone,
				mat: scenemodel.Material{
					Name:      "lantern_obsidian_slate",
					BaseColor: mclmpVec4(mclmpHex(0x24, 0x26, 0x2d), 1),
					Roughness: 0.78,
					Metallic:  0.08,
				},
			},
			{
				mesh: ms.primary,
				mat: scenemodel.Material{
					Name:      "lantern_burnished_brass",
					BaseColor: mclmpVec4(mclmpHex(0xc8, 0x98, 0x42), 1),
					Roughness: 0.28,
					Metallic:  0.90,
				},
			},
			{
				mesh: ms.accent,
				mat: scenemodel.Material{
					Name:      "lantern_antique_gold",
					BaseColor: mclmpVec4(mclmpHex(0xde, 0xb8, 0x62), 1),
					Roughness: 0.22,
					Metallic:  0.92,
				},
			},
			{
				mesh: ms.iron,
				mat: scenemodel.Material{
					Name:      "lantern_wrought_iron",
					BaseColor: mclmpVec4(mclmpHex(0x21, 0x23, 0x28), 1),
					Roughness: 0.48,
					Metallic:  0.84,
				},
			},
			{
				mesh: ms.crystal,
				mat: scenemodel.Material{
					Name:      "lantern_amethyst_crystal",
					BaseColor: mclmpVec4(amethystBase, 0.86),
					Roughness: 0.10,
					Metallic:  0.08,
					Emissive:  amethystEmissive,
					AlphaMode: render3d.AlphaBlend,
				},
			},
		}

	default: // elven
		cyanBase := mclmpHex(0x2c, 0xe6, 0xc8)
		cyanEmissive := math3d.Vec3{}
		if lit {
			cyanEmissive = math3d.Vec3{
				X: float32(cyanBase[0] * 2.2),
				Y: float32(cyanBase[1] * 2.8),
				Z: float32(cyanBase[2] * 2.6),
			}
		}
		return []mclmpMaterialGroup{
			{
				mesh: ms.stone,
				mat: scenemodel.Material{
					Name:      "elven_carved_ivory",
					BaseColor: mclmpVec4(mclmpHex(0xe8, 0xe2, 0xd4), 1),
					Roughness: 0.62,
					Metallic:  0.04,
				},
			},
			{
				mesh: ms.primary,
				mat: scenemodel.Material{
					Name:      "elven_burnished_silver",
					BaseColor: mclmpVec4(mclmpHex(0xd4, 0xdc, 0xe4), 1),
					Roughness: 0.22,
					Metallic:  0.92,
				},
			},
			{
				mesh: ms.accent,
				mat: scenemodel.Material{
					Name:      "elven_pale_gold",
					BaseColor: mclmpVec4(mclmpHex(0xdc, 0xc2, 0x7c), 1),
					Roughness: 0.26,
					Metallic:  0.88,
				},
			},
			{
				mesh: ms.iron,
				mat: scenemodel.Material{
					Name:      "elven_dark_pewter",
					BaseColor: mclmpVec4(mclmpHex(0x3a, 0x40, 0x48), 1),
					Roughness: 0.44,
					Metallic:  0.80,
				},
			},
			{
				mesh: ms.crystal,
				mat: scenemodel.Material{
					Name:      "elven_cyan_crystal",
					BaseColor: mclmpVec4(cyanBase, 0.86),
					Roughness: 0.10,
					Metallic:  0.08,
					Emissive:  cyanEmissive,
					AlphaMode: render3d.AlphaBlend,
				},
			},
		}
	}
}

func mclmpBuild(opts mclmpOptions) (*scenemodel.Built, mclmpReport, error) {
	if math.IsNaN(opts.width) || math.IsInf(opts.width, 0) || opts.width < 0 {
		return nil, mclmpReport{}, fmt.Errorf("gen mesh crystallamp: width must be finite and >= 0, got %v", opts.width)
	}
	if math.IsNaN(opts.depth) || math.IsInf(opts.depth, 0) || opts.depth < 0 {
		return nil, mclmpReport{}, fmt.Errorf("gen mesh crystallamp: depth must be finite and >= 0, got %v", opts.depth)
	}
	if math.IsNaN(opts.height) || math.IsInf(opts.height, 0) || opts.height < 0 {
		return nil, mclmpReport{}, fmt.Errorf("gen mesh crystallamp: height must be finite and >= 0, got %v", opts.height)
	}

	ms := mclmpNewMeshSet()
	rng := mclmpNewRNG(opts.seed)

	switch opts.style {
	case "elven":
		mclmpBuildElven(ms, rng)
	case "dwarven":
		mclmpBuildDwarven(ms, rng)
	case "lantern":
		mclmpBuildLantern(ms, rng)
	default:
		return nil, mclmpReport{}, fmt.Errorf("gen mesh crystallamp: unsupported style %q", opts.style)
	}

	// Compute raw bounds to ground on Y=0 and apply dimension overrides.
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
		return nil, mclmpReport{}, errors.New("gen mesh crystallamp: generated empty mesh")
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW < 1e-6 || rawH < 1e-6 || rawD < 1e-6 {
		return nil, mclmpReport{}, errors.New("gen mesh crystallamp: degenerate mesh bounds")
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
				nx, ny, nz := mclmpNormalize3(
					float64(sm.normals[i].X)*invSx,
					float64(sm.normals[i].Y)*invSy,
					float64(sm.normals[i].Z)*invSz,
				)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	groups := mclmpMaterialsForStyle(opts.style, opts.lit, ms)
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
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crystal_lamp")
	if err := root.AddChild(node); err != nil {
		return nil, mclmpReport{}, fmt.Errorf("gen mesh crystallamp: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crystal_lamp": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crystal_lamp",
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

	cleanMin := mclmpCleanVec3(bMin)
	cleanMax := mclmpCleanVec3(bMax)
	rep := mclmpReport{
		Style:     opts.style,
		Width:     mclmpCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:     mclmpCleanZero(cleanMax[2] - cleanMin[2]),
		Height:    mclmpCleanZero(cleanMax[1] - cleanMin[1]),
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

func mclmpWriteGLB(outPath string, opts mclmpOptions) (mclmpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclmpReport{}, errors.New("gen mesh crystallamp: output path is required")
	}
	built, rep, err := mclmpBuild(opts)
	if err != nil {
		return mclmpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclmpReport{}, fmt.Errorf("gen mesh crystallamp: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclmpReport{}, fmt.Errorf("gen mesh crystallamp: mkdir: %w", err)
	}
	if err := mclmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclmpReport{}, fmt.Errorf("gen mesh crystallamp: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Elven Crystal Streetlamp ---

// mclmpBuildElven builds a slender silver-and-ivory elven crystal streetlamp (~3.4m tall)
// with a carved floral plinth, gracefully arched swan-neck post, sweeping vine-like scroll arms,
// delicate filigree cage, and hovering faceted cyan-emerald crystal prism with orbiting splinters.
func mclmpBuildElven(ms *mclmpMeshSet, rng *mclmpRNG) {
	// 1. Carved floral ivory base plinth (Y = 0..0.68).
	mclmpAddLathe(ms.stone, [][2]float64{
		{0.28, 0.00},
		{0.28, 0.05},
		{0.25, 0.09},
		{0.23, 0.14},
		{0.21, 0.17},
		{0.18, 0.24},
		{0.16, 0.34},
		{0.12, 0.46},
		{0.095, 0.58},
		{0.082, 0.66},
	}, 8, true)

	// Sculpted floral petal relief lobes ringing the base socle.
	for i := 0; i < 8; i++ {
		ang := 2*math.Pi*float64(i)/8.0 + math.Pi/8.0
		dirX, dirZ := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{dirX * 0.21, 0.14, dirZ * 0.21},
			{dirX * 0.23, 0.22, dirZ * 0.23},
			{dirX * 0.19, 0.33, dirZ * 0.19},
			{dirX * 0.13, 0.44, dirZ * 0.13},
			{dirX * 0.09, 0.53, dirZ * 0.09},
		}
		radii := []float64{0.036, 0.042, 0.034, 0.022, 0.008}
		mclmpAddSweptTube(ms.stone, pts, radii, 8, true)
	}

	// Silver base molding and gilded bead rings.
	mclmpAddTorus(ms.primary, [3]float64{0, 0.15, 0}, [3]float64{0, 1, 0}, 0.225, 0.014, 24, 10)
	mclmpAddTorus(ms.accent, [3]float64{0, 0.66, 0}, [3]float64{0, 1, 0}, 0.092, 0.012, 20, 10)
	mclmpAddLathe(ms.primary, [][2]float64{
		{0.095, 0.64},
		{0.105, 0.69},
		{0.082, 0.74},
		{0.070, 0.78},
	}, 16, true)

	// 2. Slender fluted ivory-and-silver column shaft (Y = 0.76..2.38).
	mclmpAddLathe(ms.stone, [][2]float64{
		{0.068, 0.76},
		{0.060, 1.30},
		{0.052, 1.85},
		{0.046, 2.38},
	}, 12, true)

	// Vertical silver reed ribs along the column shaft.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		c, s := math.Cos(ang), math.Sin(ang)
		mclmpAddSweptTube(ms.primary, [][3]float64{
			{c * 0.066, 0.78, s * 0.066},
			{c * 0.058, 1.32, s * 0.058},
			{c * 0.051, 1.85, s * 0.051},
			{c * 0.046, 2.36, s * 0.046},
		}, []float64{0.008, 0.007, 0.0065, 0.006}, 6, true)
	}

	// Decorative collar bands at mid-shaft and capital neck.
	for _, yRing := range []float64{1.28, 1.84, 2.36} {
		r := 0.066 - (yRing-0.76)*0.012
		mclmpAddTorus(ms.primary, [3]float64{0, yRing, 0}, [3]float64{0, 1, 0}, r+0.008, 0.011, 18, 10)
		mclmpAddTorus(ms.accent, [3]float64{0, yRing + 0.022, 0}, [3]float64{0, 1, 0}, r+0.004, 0.007, 18, 8)
	}

	// 3. Gracefully curved swan-neck silver arch (Y = 2.36..3.40, overhanging to Z = 0.44).
	archPts := mclmpSampleCubicBezier(
		[3]float64{0, 2.36, 0.00},
		[3]float64{0, 3.05, 0.02},
		[3]float64{0, 3.52, 0.36},
		[3]float64{0, 3.08, 0.44},
		18,
	)
	archRadii := make([]float64, len(archPts))
	for i := range archPts {
		t := float64(i) / float64(len(archPts)-1)
		archRadii[i] = 0.044*(1-t) + 0.016*t
	}
	mclmpAddSweptTube(ms.primary, archPts, archRadii, 12, true)

	// Delicate gilded ridge ribbon tracing the outer spine of the arch.
	spinePts := make([][3]float64, len(archPts))
	spineRadii := make([]float64, len(archPts))
	for i, p := range archPts {
		t := float64(i) / float64(len(archPts)-1)
		spinePts[i] = [3]float64{0, p[1] + 0.014*(1-0.4*t), p[2] - 0.012*(1-t)}
		spineRadii[i] = 0.009*(1-t) + 0.005*t
	}
	mclmpAddSweptTube(ms.accent, spinePts, spineRadii, 8, true)

	// Sweeping vine-like scroll bracket under the arch.
	scrollMain := mclmpSampleCubicBezier(
		[3]float64{0, 2.24, 0.04},
		[3]float64{0, 2.68, 0.09},
		[3]float64{0, 2.74, 0.32},
		[3]float64{0, 3.12, 0.34},
		16,
	)
	scrollMainR := make([]float64, len(scrollMain))
	for i := range scrollMain {
		t := float64(i) / float64(len(scrollMain)-1)
		scrollMainR[i] = 0.015 - 0.006*t
	}
	mclmpAddSweptTube(ms.primary, scrollMain, scrollMainR, 10, true)

	// Inner vine volute curl branching off the scroll brace.
	curlPts := mclmpSampleCubicBezier(
		[3]float64{0, 2.66, 0.16},
		[3]float64{0, 2.54, 0.26},
		[3]float64{0, 2.46, 0.16},
		[3]float64{0, 2.58, 0.11},
		12,
	)
	curlR := make([]float64, len(curlPts))
	for i := range curlPts {
		t := float64(i) / float64(len(curlPts)-1)
		curlR[i] = 0.010*(1-t) + 0.004*t
	}
	mclmpAddSweptTube(ms.accent, curlPts, curlR, 8, true)

	// Counter-balance rear scroll flourish on the -Z side of the arch.
	rearScroll := mclmpSampleCubicBezier(
		[3]float64{0, 2.78, -0.02},
		[3]float64{0, 3.18, -0.18},
		[3]float64{0, 3.36, -0.24},
		[3]float64{0, 3.24, -0.14},
		14,
	)
	rearR := make([]float64, len(rearScroll))
	for i := range rearScroll {
		t := float64(i) / float64(len(rearScroll)-1)
		rearR[i] = 0.014*(1-t) + 0.005*t
	}
	mclmpAddSweptTube(ms.primary, rearScroll, rearR, 8, true)

	// Twin symmetrical side vine tendrils flaring slightly in +/-X at the neck.
	for _, sign := range []float64{-1, 1} {
		vine := mclmpSampleCubicBezier(
			[3]float64{sign * 0.035, 2.38, 0.01},
			[3]float64{sign * 0.14, 2.58, 0.06},
			[3]float64{sign * 0.16, 2.86, 0.14},
			[3]float64{sign * 0.08, 2.94, 0.18},
			12,
		)
		vineR := make([]float64, len(vine))
		for i := range vine {
			t := float64(i) / float64(len(vine)-1)
			vineR[i] = 0.010*(1-t) + 0.004*t
		}
		mclmpAddSweptTube(ms.accent, vine, vineR, 8, true)
	}

	// 4. Delicate metal filigree cage suspended at (0, 2.58, 0.44).
	cageX, cageZ := 0.0, 0.44
	// Suspension link ring and scalloped crown cap.
	mclmpAddTorus(ms.iron, [3]float64{cageX, 3.04, cageZ}, [3]float64{1, 0, 0}, 0.022, 0.005, 14, 8)
	mclmpAddLatheAt(ms.primary, cageX, cageZ, [][2]float64{
		{0.012, 3.02},
		{0.036, 2.98},
		{0.075, 2.94},
		{0.105, 2.90},
		{0.085, 2.88},
	}, 12, true)
	mclmpAddTorus(ms.accent, [3]float64{cageX, 2.90, cageZ}, [3]float64{0, 1, 0}, 0.105, 0.008, 20, 8)

	// 6 gracefully bowed lancet filigree ribs curving around the crystal cavity.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		c, s := math.Cos(ang), math.Sin(ang)
		ribPts := mclmpSampleCubicBezier(
			[3]float64{cageX + c*0.095, 2.90, cageZ + s*0.095},
			[3]float64{cageX + c*0.185, 2.74, cageZ + s*0.185},
			[3]float64{cageX + c*0.165, 2.42, cageZ + s*0.165},
			[3]float64{cageX + c*0.042, 2.24, cageZ + s*0.042},
			14,
		)
		ribR := make([]float64, len(ribPts))
		for k := range ribPts {
			ribR[k] = 0.0075
		}
		mclmpAddSweptTube(ms.primary, ribPts, ribR, 8, true)

		// Small gilded diamond clasp bead at the rib equator.
		mclmpAddOctahedron(ms.accent, [3]float64{cageX + c*0.162, 2.60, cageZ + s*0.162}, 0.014, 0.022)
	}

	// Filigree waist ring and pointed lower pendant finial.
	mclmpAddTorus(ms.accent, [3]float64{cageX, 2.60, cageZ}, [3]float64{0, 1, 0}, 0.160, 0.006, 24, 8)
	mclmpAddTorus(ms.primary, [3]float64{cageX, 2.26, cageZ}, [3]float64{0, 1, 0}, 0.048, 0.007, 16, 8)
	mclmpAddLatheAt(ms.primary, cageX, cageZ, [][2]float64{
		{0.052, 2.26},
		{0.032, 2.22},
		{0.018, 2.17},
		{0.003, 2.10},
	}, 10, true)

	// 5. Hovering faceted glowing cyan-emerald crystal prism + orbiting splinters.
	yaw := rng.float64() * math.Pi / 3.0
	tiltX := (rng.float64() - 0.5) * 0.08
	tiltZ := (rng.float64() - 0.5) * 0.08
	mclmpAddCrystalPrism(ms.crystal, [3]float64{cageX, 2.58, cageZ}, 0.068, 0.24, 6, yaw, tiltX, tiltZ, true)

	// Three smaller hovering crystal splinters orbiting the core.
	for i := 0; i < 3; i++ {
		ang := yaw + 2*math.Pi*float64(i)/3.0 + (rng.float64()-0.5)*0.25
		rad := 0.095 + rng.float64()*0.018
		yOff := (rng.float64() - 0.5) * 0.14
		sCenter := [3]float64{cageX + math.Cos(ang)*rad, 2.58 + yOff, cageZ + math.Sin(ang)*rad}
		sLen := 0.075 + rng.float64()*0.03
		sRad := 0.018 + rng.float64()*0.006
		mclmpAddCrystalPrism(ms.crystal, sCenter, sRad, sLen, 5, ang, 0.18*(rng.float64()-0.5), 0.18*(rng.float64()-0.5), true)
	}
}

// --- Style 2: Dwarven Glowing Crystal Sconce / Pillar Lantern ---

// mclmpBuildDwarven builds a heavy geometric bronze-and-basalt dungeon pillar lantern (~1.55m tall)
// with a stepped octagonal stone base, riveted brass claw-prongs, runic collar, and glowing amber quartz cluster.
func mclmpBuildDwarven(ms *mclmpMeshSet, rng *mclmpRNG) {
	// 1. Stepped octagonal basalt base and chamfered pillar shaft (Y = 0..0.94).
	mclmpAddLathe(ms.stone, [][2]float64{
		{0.31, 0.00},
		{0.31, 0.09},
		{0.28, 0.13},
		{0.26, 0.13},
		{0.26, 0.22},
		{0.22, 0.27},
		{0.185, 0.27},
		{0.175, 0.58},
		{0.185, 0.90},
		{0.21, 0.94},
	}, 8, true)

	// Four heavy forged bronze corner buttress cleats anchored to the stepped base.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		c, s := math.Cos(ang), math.Sin(ang)
		mclmpAddOrientedBox(ms.primary, [3]float64{c * 0.23, 0.17, s * 0.23}, 0.075, 0.24, 0.11, ang)
		mclmpAddOrientedBox(ms.iron, [3]float64{c * 0.265, 0.07, s * 0.265}, 0.09, 0.05, 0.06, ang)
		// Rivet studs on each cleat.
		mclmpAddOctahedron(ms.iron, [3]float64{c * 0.28, 0.19, s * 0.28}, 0.014, 0.014)
		mclmpAddOctahedron(ms.iron, [3]float64{c * 0.28, 0.12, s * 0.28}, 0.014, 0.014)
	}

	// Dark iron reinforcement bands around the basalt shaft with rivets.
	for _, yBand := range []float64{0.38, 0.72} {
		mclmpAddLathe(ms.iron, [][2]float64{
			{0.192, yBand - 0.025},
			{0.200, yBand - 0.018},
			{0.200, yBand + 0.018},
			{0.192, yBand + 0.025},
		}, 8, true)
		for i := 0; i < 8; i++ {
			ang := 2 * math.Pi * float64(i) / 8.0
			mclmpAddOctahedron(ms.accent, [3]float64{math.Cos(ang) * 0.202, yBand, math.Sin(ang) * 0.202}, 0.011, 0.011)
		}
	}

	// 2. Flared octagonal bronze runic collar and crystal socket bed (Y = 0.92..1.10).
	mclmpAddLathe(ms.primary, [][2]float64{
		{0.195, 0.92},
		{0.235, 0.96},
		{0.255, 1.04},
		{0.245, 1.09},
		{0.185, 1.09},
		{0.165, 1.02},
	}, 8, true)

	// Recessed dark iron crystal socket bed inside the collar.
	mclmpAddLathe(ms.iron, [][2]float64{
		{0.17, 1.01},
		{0.17, 1.05},
		{0.13, 1.05},
		{0.13, 1.01},
	}, 8, true)

	// Raised geometric dwarven rune blocks around the 8 faces of the bronze collar.
	for i := 0; i < 8; i++ {
		ang := 2*math.Pi*float64(i)/8.0 + math.Pi/8.0
		c, s := math.Cos(ang), math.Sin(ang)
		// Horizontal bar and vertical stepped rune glyph relief.
		mclmpAddOrientedBox(ms.accent, [3]float64{c * 0.246, 1.015, s * 0.246}, 0.095, 0.022, 0.018, ang)
		mclmpAddOrientedBox(ms.accent, [3]float64{c * 0.248, 1.015, s * 0.248}, 0.022, 0.072, 0.022, ang)
		// Corner iron rivets framing each rune panel.
		tangX, tangZ := -s, c
		for _, side := range []float64{-1, 1} {
			rx := c*0.245 + tangX*side*0.055
			rz := s*0.245 + tangZ*side*0.055
			mclmpAddOctahedron(ms.iron, [3]float64{rx, 1.015, rz}, 0.010, 0.010)
		}
	}

	// Upper and lower iron collar rim bands.
	mclmpAddLathe(ms.iron, [][2]float64{
		{0.248, 1.075},
		{0.262, 1.085},
		{0.262, 1.105},
		{0.244, 1.110},
	}, 8, true)

	// 3. Four riveted brass claw-prongs clamping the crystal cluster (Y = 1.00..1.42).
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		c, s := math.Cos(ang), math.Sin(ang)

		// Lower bolted mounting bracket on collar.
		mclmpAddOrientedBox(ms.iron, [3]float64{c * 0.245, 1.05, s * 0.245}, 0.076, 0.11, 0.055, ang)
		mclmpAddOctahedron(ms.accent, [3]float64{c * 0.275, 1.065, s * 0.275}, 0.013, 0.013)
		mclmpAddOctahedron(ms.accent, [3]float64{c * 0.275, 1.025, s * 0.275}, 0.013, 0.013)

		// Multi-segment angular dwarven claw prong curving up and gripping inward.
		clawPts := [][3]float64{
			{c * 0.24, 1.06, s * 0.24},
			{c * 0.28, 1.15, s * 0.28},
			{c * 0.26, 1.29, s * 0.26},
			{c * 0.19, 1.40, s * 0.19},
			{c * 0.145, 1.37, s * 0.145},
		}
		clawR := []float64{0.028, 0.026, 0.023, 0.018, 0.010}
		mclmpAddSweptTube(ms.primary, clawPts, clawR, 6, true)

		// Gilded brass knuckle cap at the claw elbow.
		mclmpAddOrientedBox(ms.accent, [3]float64{c * 0.275, 1.16, s * 0.275}, 0.055, 0.045, 0.045, ang)
	}

	// 4. Cluster of glowing amber/gold quartz shards erupting from the socket (Y = 1.02..1.55).
	baseYaw := rng.float64() * math.Pi / 3.0
	// Main central quartz spire.
	mclmpAddCrystalPrism(ms.crystal, [3]float64{0, 1.29, 0}, 0.082, 0.26, 6, baseYaw, (rng.float64()-0.5)*0.05, (rng.float64()-0.5)*0.05, false)

	// Five angled secondary quartz shards clustered tightly around the central spire.
	for i := 0; i < 5; i++ {
		ang := baseYaw + 2*math.Pi*float64(i)/5.0 + (rng.float64()-0.5)*0.22
		rad := 0.068 + rng.float64()*0.022
		hHalf := 0.13 + rng.float64()*0.065
		rShard := 0.034 + rng.float64()*0.016
		tiltMag := 0.20 + rng.float64()*0.16
		tx := -math.Sin(ang) * tiltMag
		tz := math.Cos(ang) * tiltMag
		center := [3]float64{
			math.Cos(ang) * rad,
			1.04 + hHalf*0.88,
			math.Sin(ang) * rad,
		}
		mclmpAddCrystalPrism(ms.crystal, center, rShard, hHalf, 6, ang, tx, tz, false)
	}
}

// --- Style 3: Wizard's Crystal Desk Lantern ---

// mclmpBuildLantern builds a portable tabletop wrought-iron and brass wizard's crystal lantern (~0.48m tall)
// with stepped brass base, curved protective ribs, central glowing amethyst crystal core, top finial cap & carry ring.
func mclmpBuildLantern(ms *mclmpMeshSet, rng *mclmpRNG) {
	// 1. Weighted obsidian pad and stepped antique brass base (Y = 0..0.115).
	mclmpAddLathe(ms.stone, [][2]float64{
		{0.118, 0.000},
		{0.118, 0.014},
		{0.110, 0.018},
	}, 8, true)

	mclmpAddLathe(ms.primary, [][2]float64{
		{0.112, 0.016},
		{0.112, 0.032},
		{0.098, 0.044},
		{0.096, 0.064},
		{0.082, 0.078},
		{0.088, 0.090},
		{0.076, 0.102},
		{0.056, 0.114},
	}, 16, true)

	// Gilded base trim moldings.
	mclmpAddTorus(ms.accent, [3]float64{0, 0.034, 0}, [3]float64{0, 1, 0}, 0.110, 0.005, 20, 8)
	mclmpAddTorus(ms.accent, [3]float64{0, 0.088, 0}, [3]float64{0, 1, 0}, 0.088, 0.0045, 20, 8)

	// Four small wrought-iron bun feet under the base corners.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		c, s := math.Cos(ang), math.Sin(ang)
		mclmpAddOctahedron(ms.iron, [3]float64{c * 0.105, 0.014, s * 0.105}, 0.018, 0.014)
	}

	// Small brass setting prongs cradling the foot of the amethyst crystal.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		c, s := math.Cos(ang), math.Sin(ang)
		mclmpAddSweptTube(ms.accent, [][3]float64{
			{c * 0.056, 0.106, s * 0.056},
			{c * 0.052, 0.132, s * 0.052},
			{c * 0.044, 0.148, s * 0.044},
		}, []float64{0.006, 0.005, 0.003}, 6, true)
	}

	// 2. Curved protective wrought-iron ribs & belly band (Y = 0.092..0.348).
	const ribCount = 6
	for i := 0; i < ribCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ribCount)
		c, s := math.Cos(ang), math.Sin(ang)
		ribPts := mclmpSampleCubicBezier(
			[3]float64{c * 0.086, 0.092, s * 0.086},
			[3]float64{c * 0.128, 0.165, s * 0.128},
			[3]float64{c * 0.124, 0.285, s * 0.124},
			[3]float64{c * 0.080, 0.348, s * 0.080},
			14,
		)
		ribR := make([]float64, len(ribPts))
		for k := range ribPts {
			ribR[k] = 0.0055
		}
		mclmpAddSweptTube(ms.iron, ribPts, ribR, 8, true)

		// Brass rivet studs at the waist and collar joints.
		mclmpAddOctahedron(ms.accent, [3]float64{c * 0.114, 0.222, s * 0.114}, 0.0075, 0.0075)
		mclmpAddOctahedron(ms.accent, [3]float64{c * 0.086, 0.096, s * 0.086}, 0.007, 0.007)
	}

	// Protective wrought-iron belly ring and upper/lower cage rings.
	mclmpAddTorus(ms.iron, [3]float64{0, 0.222, 0}, [3]float64{0, 1, 0}, 0.112, 0.0045, 24, 8)
	mclmpAddTorus(ms.iron, [3]float64{0, 0.346, 0}, [3]float64{0, 1, 0}, 0.082, 0.0055, 20, 8)

	// 3. Central glowing amethyst crystal core + two small basal crystal buds.
	yaw := rng.float64() * math.Pi / 3.0
	tiltX := (rng.float64() - 0.5) * 0.06
	tiltZ := (rng.float64() - 0.5) * 0.06
	mclmpAddCrystalPrism(ms.crystal, [3]float64{0, 0.224, 0}, 0.044, 0.106, 6, yaw, tiltX, tiltZ, true)

	for i := 0; i < 2; i++ {
		ang := yaw + float64(i)*math.Pi + 0.5 + (rng.float64()-0.5)*0.3
		budCenter := [3]float64{math.Cos(ang) * 0.036, 0.148, math.Sin(ang) * 0.036}
		mclmpAddCrystalPrism(ms.crystal, budCenter, 0.016, 0.038, 5, ang, -math.Sin(ang)*0.24, math.Cos(ang)*0.24, false)
	}

	// 4. Stepped wrought-iron top dome, vented brass collar, finial cap & carry ring (Y = 0.346..0.480).
	mclmpAddLathe(ms.primary, [][2]float64{
		{0.084, 0.344},
		{0.088, 0.354},
		{0.076, 0.362},
	}, 16, true)

	mclmpAddLathe(ms.iron, [][2]float64{
		{0.084, 0.360},
		{0.078, 0.376},
		{0.058, 0.396},
		{0.036, 0.410},
		{0.022, 0.418},
	}, 12, true)

	// Brass finial cap and eyelet stem.
	mclmpAddLathe(ms.accent, [][2]float64{
		{0.028, 0.416},
		{0.024, 0.426},
		{0.014, 0.436},
		{0.016, 0.444},
		{0.008, 0.450},
	}, 12, true)

	// Forged wrought-iron carry ring looping above the finial.
	mclmpAddTorus(ms.iron, [3]float64{0, 0.456, 0}, [3]float64{0, 0, 1}, 0.024, 0.0045, 20, 8)
}

// --- Procedural Geometry Primitives ---

// mclmpAddCrystalPrism adds a crisp flat-shaded faceted crystal prism.
// When doubleTerm is true, both top and bottom terminate in faceted pyramids;
// otherwise the bottom sits flat in a socket bed.
func mclmpAddCrystalPrism(m *mclmpSubmesh, center [3]float64, radius, halfLen float64, sides int, yaw, tiltX, tiltZ float64, doubleTerm bool) {
	if sides < 4 {
		sides = 6
	}
	shaftTop := halfLen * 0.56
	shaftBot := -halfLen * 0.56
	if !doubleTerm {
		shaftBot = -halfLen
	}

	xf := func(p [3]float64) [3]float64 {
		// Apply yaw around Y, then tiltX around X, then tiltZ around Z, then translate.
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		x1 := p[0]*cy - p[2]*sy
		z1 := p[0]*sy + p[2]*cy
		y1 := p[1]

		cx, sx := math.Cos(tiltX), math.Sin(tiltX)
		y2 := y1*cx - z1*sx
		z2 := y1*sx + z1*cx
		x2 := x1

		cz, sz := math.Cos(tiltZ), math.Sin(tiltZ)
		x3 := x2*cz - y2*sz
		y3 := x2*sz + y2*cz
		z3 := z2

		return [3]float64{center[0] + x3, center[1] + y3, center[2] + z3}
	}

	topRing := make([][3]float64, sides)
	botRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		// Slight alternating facet width modulation for natural quartz asymmetry.
		rMod := radius * (0.94 + 0.12*math.Mod(float64(i), 2.0))
		topRing[i] = xf([3]float64{math.Cos(ang) * rMod * 0.92, shaftTop, math.Sin(ang) * rMod * 0.92})
		botRing[i] = xf([3]float64{math.Cos(ang) * rMod, shaftBot, math.Sin(ang) * rMod})
	}
	topTip := xf([3]float64{0, halfLen, 0})
	botTip := xf([3]float64{0, -halfLen, 0})

	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		// Side shaft facet (counter-clockwise outward winding).
		m.addFlatQuad(
			botRing[i], topRing[i], topRing[ni], botRing[ni],
			[2]float64{u0, 0.25}, [2]float64{u0, 0.75}, [2]float64{u1, 0.75}, [2]float64{u1, 0.25},
		)

		// Upper termination pyramid facet.
		m.addFlatTri(
			topRing[i], topTip, topRing[ni],
			[2]float64{u0, 0.75}, [2]float64{(u0 + u1) * 0.5, 1.0}, [2]float64{u1, 0.75},
		)

		// Lower termination pyramid or flat base cap.
		if doubleTerm {
			m.addFlatTri(
				botRing[ni], botTip, botRing[i],
				[2]float64{u1, 0.25}, [2]float64{(u0 + u1) * 0.5, 0.0}, [2]float64{u0, 0.25},
			)
		} else {
			m.addFlatTri(
				botRing[ni], botRing[i], botTip,
				[2]float64{u1, 0.0}, [2]float64{u0, 0.0}, [2]float64{0.5, 0.0},
			)
		}
	}
}

func mclmpAddLathe(m *mclmpSubmesh, profile [][2]float64, segs int, capEnds bool) {
	mclmpAddLatheAt(m, 0, 0, profile, segs, capEnds)
}

func mclmpAddLatheAt(m *mclmpSubmesh, cx, cz float64, profile [][2]float64, segs int, capEnds bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		// Estimate radial/vertical slope for smooth lathe normals.
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == len(profile)-1:
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		nr := dy
		ny := -dr
		if nr == 0 && ny == 0 {
			nr = 1
		}
		vCoord := float64(j) / float64(len(profile)-1)
		rings[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(ang), math.Sin(ang)
			rings[j][i] = m.addVertex(
				cx+c*r, y, cz+s*r,
				c*nr, ny, s*nr,
				float64(i)/float64(segs), vCoord,
			)
		}
	}

	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			a := rings[j][i]
			b := rings[j][i+1]
			c := rings[j+1][i+1]
			d := rings[j+1][i]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}

	if capEnds {
		// Bottom cap (downward normal).
		if r0 := profile[0][0]; r0 > 1e-6 {
			y0 := profile[0][1]
			center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2 * math.Pi * float64(i) / float64(segs)
				c, s := math.Cos(ang), math.Sin(ang)
				capRing[i] = m.addVertex(cx+c*r0, y0, cz+s*r0, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
			}
			for i := 0; i < segs; i++ {
				m.addTri(center, capRing[i], capRing[i+1])
			}
		}
		// Top cap (upward normal).
		last := profile[len(profile)-1]
		if r1 := last[0]; r1 > 1e-6 {
			y1 := last[1]
			center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2 * math.Pi * float64(i) / float64(segs)
				c, s := math.Cos(ang), math.Sin(ang)
				capRing[i] = m.addVertex(cx+c*r1, y1, cz+s*r1, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
			}
			for i := 0; i < segs; i++ {
				m.addTri(center, capRing[i+1], capRing[i])
			}
		}
	}
}

// mclmpAddSweptTube sweeps a circular cross-section along pts using parallel transport frames
// so curved vines, arches, ribs, and claws stay twist-free with valid unit normals.
func mclmpAddSweptTube(m *mclmpSubmesh, pts [][3]float64, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		switch {
		case i == 0:
			d = mclmpSub3(pts[1], pts[0])
		case i == n-1:
			d = mclmpSub3(pts[n-1], pts[n-2])
		default:
			d = mclmpSub3(pts[i+1], pts[i-1])
		}
		tx, ty, tz := mclmpNormalize3(d[0], d[1], d[2])
		tangents[i] = [3]float64{tx, ty, tz}
	}

	u, v := mclmpBasis(tangents[0])
	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			// Parallel transport u orthogonal to the new tangent.
			t := tangents[i]
			proj := mclmpDot3(u, t)
			uRaw := mclmpSub3(u, mclmpScale3(t, proj))
			if mclmpLen3(uRaw) < 1e-6 {
				u, v = mclmpBasis(t)
			} else {
				ux, uy, uz := mclmpNormalize3(uRaw[0], uRaw[1], uRaw[2])
				u = [3]float64{ux, uy, uz}
				vc := mclmpCross3(t, u)
				vx, vy, vz := mclmpNormalize3(vc[0], vc[1], vc[2])
				v = [3]float64{vx, vy, vz}
			}
		}
		vCoord := float64(i) / float64(n-1)
		r := radii[i]
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			dir := mclmpAdd3(mclmpScale3(u, math.Cos(ang)), mclmpScale3(v, math.Sin(ang)))
			pos := mclmpAdd3(pts[i], mclmpScale3(dir, r))
			rings[i][j] = m.addVertex(pos[0], pos[1], pos[2], dir[0], dir[1], dir[2], float64(j)/float64(segs), vCoord)
		}
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capEnds {
		t0 := mclmpScale3(tangents[0], -1)
		c0 := m.addVertex(pts[0][0], pts[0][1], pts[0][2], t0[0], t0[1], t0[2], 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c0, rings[0][j+1], rings[0][j])
		}
		t1 := tangents[n-1]
		c1 := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], t1[0], t1[1], t1[2], 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c1, rings[n-1][j], rings[n-1][j+1])
		}
	}
}

func mclmpAddTorus(m *mclmpSubmesh, center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	ax, ay, az := mclmpNormalize3(axis[0], axis[1], axis[2])
	axis = [3]float64{ax, ay, az}
	u, v := mclmpBasis(axis)

	rings := make([][]uint32, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majSegs)
		radDir := mclmpAdd3(mclmpScale3(u, math.Cos(theta)), mclmpScale3(v, math.Sin(theta)))
		ringCenter := mclmpAdd3(center, mclmpScale3(radDir, majorR))
		rings[i] = make([]uint32, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minSegs)
			nDir := mclmpAdd3(mclmpScale3(radDir, math.Cos(phi)), mclmpScale3(axis, math.Sin(phi)))
			pt := mclmpAdd3(ringCenter, mclmpScale3(nDir, minorR))
			rings[i][j] = m.addVertex(pt[0], pt[1], pt[2], nDir[0], nDir[1], nDir[2], float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			m.addTri(rings[i][j], rings[ni][j], rings[ni][nj])
			m.addTri(rings[i][j], rings[ni][nj], rings[i][nj])
		}
	}
}

func mclmpAddOrientedBox(m *mclmpSubmesh, center [3]float64, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + lx*c - lz*s,
			center[1] + ly,
			center[2] + lx*s + lz*c,
		}
	}
	v000 := xf(-hx, -hy, -hz)
	v100 := xf(hx, -hy, -hz)
	v110 := xf(hx, hy, -hz)
	v010 := xf(-hx, hy, -hz)
	v001 := xf(-hx, -hy, hz)
	v101 := xf(hx, -hy, hz)
	v111 := xf(hx, hy, hz)
	v011 := xf(-hx, hy, hz)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z front
	m.addFlatQuad(v001, v101, v111, v011, uv00, uv10, uv11, uv01)
	// -Z back
	m.addFlatQuad(v100, v000, v010, v110, uv00, uv10, uv11, uv01)
	// +X right
	m.addFlatQuad(v101, v100, v110, v111, uv00, uv10, uv11, uv01)
	// -X left
	m.addFlatQuad(v000, v001, v011, v010, uv00, uv10, uv11, uv01)
	// +Y top
	m.addFlatQuad(v011, v111, v110, v010, uv00, uv10, uv11, uv01)
	// -Y bottom
	m.addFlatQuad(v000, v100, v101, v001, uv00, uv10, uv11, uv01)
}

func mclmpAddOctahedron(m *mclmpSubmesh, center [3]float64, rXZ, rY float64) {
	top := [3]float64{center[0], center[1] + rY, center[2]}
	bot := [3]float64{center[0], center[1] - rY, center[2]}
	ring := [4][3]float64{
		{center[0] + rXZ, center[1], center[2]},
		{center[0], center[1], center[2] + rXZ},
		{center[0] - rXZ, center[1], center[2]},
		{center[0], center[1], center[2] - rXZ},
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		m.addFlatTri(ring[i], ring[ni], top, [2]float64{0, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		m.addFlatTri(ring[ni], ring[i], bot, [2]float64{1, 0.5}, [2]float64{0, 0.5}, [2]float64{0.5, 0})
	}
}

func mclmpSampleCubicBezier(p0, p1, p2, p3 [3]float64, steps int) [][3]float64 {
	if steps < 2 {
		steps = 2
	}
	out := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		out[i] = [3]float64{
			b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
			b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
			b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
		}
	}
	return out
}

// --- Math, Color, RNG, and File Helpers ---

func mclmpBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mclmpDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mclmpCross3(ref, axis)
	ux, uy, uz := mclmpNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mclmpCross3(axis, u)
	vx, vy, vz := mclmpNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mclmpAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mclmpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mclmpScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mclmpDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mclmpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mclmpLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mclmpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mclmpHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mclmpSRGBToLinear(float64(r) / 255.0),
		mclmpSRGBToLinear(float64(g) / 255.0),
		mclmpSRGBToLinear(float64(b) / 255.0),
	}
}

func mclmpSRGBToLinear(c float64) float64 {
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

func mclmpVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mclmpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclmpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclmpCleanZero(v[0]), mclmpCleanZero(v[1]), mclmpCleanZero(v[2])}
}

type mclmpRNG struct {
	state uint64
}

func mclmpNewRNG(seed int64) *mclmpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclmpRNG{state: s}
}

func (r *mclmpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclmpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mclmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrystallamp-*.tmp")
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
