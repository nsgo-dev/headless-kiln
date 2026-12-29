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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mvnddCommand builds the japanese, american and cyber styles of kiln gen mesh vending, the models kiln gen mesh vendingdrink made before it was merged into vending.
var mvnddCommand = &clikit.Command{
	Name:   "meshvending",
	Define: mvnddDefine,
}

const (
	mvnddDefaultStyle    = "japanese"
	mvnddDefaultMaterial = "auto"
	mvnddDefaultLit      = true
	mvnddDefaultSeed     = int64(1)
)

type mvnddOptions struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	lit      bool
	seed     int64
}

type mvnddReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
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

type mvnddResult struct {
	clikit.Result
	mvnddReport
}

func mvnddDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mvnddDefaultStyle, "vending machine `style`: japanese, american, or cyber")
	fs.StringVar(&material, "material", mvnddDefaultMaterial, "cabinet material `preset`: auto, enamel, retro, stainless, weathered, or neon")
	fs.Float64Var(&width, "width", 0, "optional overall width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional overall depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall height in `metres` (0 uses style default: 1.83m japanese, 1.85m american, 1.98m cyber)")
	fs.BoolVar(&lit, "lit", mvnddDefaultLit, "illuminate showcase interior, header marquee, and selection push-buttons")
	fs.Int64Var(&seed, "seed", mvnddDefaultSeed, "deterministic PRNG `seed` for drink stock, colors, and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh vending takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh vending needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "japanese", "american", "cyber":
		default:
			return clikit.Usagef("-style must be japanese, american, or cyber, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mvnddDefaultMaterial
		}
		switch material {
		case "auto", "enamel", "retro", "stainless", "weathered", "neon":
		default:
			return clikit.Usagef("-material must be auto, enamel, retro, stainless, weathered, or neon, got %q", material)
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

		opts := mvnddOptions{
			style:    style,
			material: material,
			width:    width,
			depth:    depth,
			height:   height,
			lit:      lit,
			seed:     seed,
		}

		rep, err := mvnddWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvnddResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshvending"},
			mvnddReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.3gx%.3gx%.3gm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mvnddSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mvnddSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mvnddNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mvnddSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mvnddSubmesh) addFlatQuad(a, b, c, d [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	n := mvnddCross3(mvnddSub3(b, a), mvnddSub3(c, a))
	nx, ny, nz := mvnddNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, uvA[0], uvA[1])
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, uvB[0], uvB[1])
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uvC[0], uvC[1])
	id := m.addVertex(d[0], d[1], d[2], nx, ny, nz, uvD[0], uvD[1])
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

type mvnddMeshSet struct {
	body       *mvnddSubmesh
	trim       *mvnddSubmesh
	darkMetal  *mvnddSubmesh
	glass      *mvnddSubmesh
	lamp       *mvnddSubmesh
	accentLamp *mvnddSubmesh
	drinkA     *mvnddSubmesh
	drinkB     *mvnddSubmesh
	drinkC     *mvnddSubmesh
	drinkD     *mvnddSubmesh
}

func mvnddNewMeshSet() *mvnddMeshSet {
	return &mvnddMeshSet{
		body:       &mvnddSubmesh{},
		trim:       &mvnddSubmesh{},
		darkMetal:  &mvnddSubmesh{},
		glass:      &mvnddSubmesh{},
		lamp:       &mvnddSubmesh{},
		accentLamp: &mvnddSubmesh{},
		drinkA:     &mvnddSubmesh{},
		drinkB:     &mvnddSubmesh{},
		drinkC:     &mvnddSubmesh{},
		drinkD:     &mvnddSubmesh{},
	}
}

func (ms *mvnddMeshSet) all() []*mvnddSubmesh {
	return []*mvnddSubmesh{
		ms.body,
		ms.trim,
		ms.darkMetal,
		ms.glass,
		ms.lamp,
		ms.accentLamp,
		ms.drinkA,
		ms.drinkB,
		ms.drinkC,
		ms.drinkD,
	}
}

func (ms *mvnddMeshSet) drinkByIndex(idx int) *mvnddSubmesh {
	switch ((idx % 4) + 4) % 4 {
	case 0:
		return ms.drinkA
	case 1:
		return ms.drinkB
	case 2:
		return ms.drinkC
	default:
		return ms.drinkD
	}
}

type mvnddMaterialGroup struct {
	mesh *mvnddSubmesh
	mat  scenemodel.Material
}

func mvnddResolveMaterial(style, preset string) string {
	if preset != "" && preset != "auto" {
		return preset
	}
	switch style {
	case "american":
		return "retro"
	case "cyber":
		return "neon"
	default:
		return "enamel"
	}
}

func mvnddMaterialsFor(style, resolvedMat string, lit bool, seed int64, ms *mvnddMeshSet) []mvnddMaterialGroup {
	var (
		bodyName    string
		bodyColor   [3]float64
		bodyRough   float32
		bodyMetal   float32
		trimColor   [3]float64
		trimRough   float32
		trimMetal   float32
		darkColor   [3]float64
		darkRough   float32
		darkMetal   float32
		glassColor  [3]float64
		glassAlpha  float32
		lampColor   [3]float64
		lampBoost   float64
		accentColor [3]float64
		accentBoost float64
		drinkAColor [3]float64
		drinkBColor [3]float64
		drinkCColor [3]float64
		drinkDColor [3]float64
		drinkMetal  float32
		drinkRough  float32
	)

	// Style defaults for drinks, lamps, and glass.
	switch style {
	case "american":
		glassColor = mvnddHex(0x88, 0xb2, 0xc2)
		glassAlpha = 0.36
		lampColor = mvnddHex(0xff, 0xf2, 0xd4)
		lampBoost = 2.6
		accentColor = mvnddHex(0xff, 0x42, 0x36)
		accentBoost = 2.4
		drinkAColor = mvnddHex(0xcc, 0x1c, 0x24) // classic cola crimson
		drinkBColor = mvnddHex(0x1f, 0x62, 0xb8) // soda blue
		drinkCColor = mvnddHex(0x2d, 0x9b, 0x46) // lemon-lime green
		drinkDColor = mvnddHex(0xe8, 0x8a, 0x1e) // orange soda
		drinkMetal = 0.55
		drinkRough = 0.24
	case "cyber":
		glassColor = mvnddHex(0x46, 0x98, 0xb8)
		glassAlpha = 0.40
		lampColor = mvnddHex(0x36, 0xf2, 0xff) // cyan holo LED
		lampBoost = 3.2
		accentColor = mvnddHex(0xff, 0x28, 0x9a) // magenta neon bar
		accentBoost = 3.0
		drinkAColor = mvnddHex(0xff, 0x34, 0x4c) // red stim-pack
		drinkBColor = mvnddHex(0x20, 0xd8, 0xf2) // cyan energy cell
		drinkCColor = mvnddHex(0x3c, 0xe8, 0x64) // bio-green serum
		drinkDColor = mvnddHex(0xff, 0xb8, 0x24) // amber overdrive cell
		drinkMetal = 0.42
		drinkRough = 0.18
	default: // japanese
		glassColor = mvnddHex(0x9a, 0xc4, 0xd4)
		glassAlpha = 0.34
		lampColor = mvnddHex(0xf6, 0xfa, 0xff) // cool fluorescent showcase light
		lampBoost = 2.8
		accentColor = mvnddHex(0x2a, 0x9e, 0xff) // cold-drink blue / backlit button glow
		accentBoost = 2.3
		drinkAColor = mvnddHex(0xd6, 0x28, 0x28) // red cola / hot drink can
		drinkBColor = mvnddHex(0x1e, 0x78, 0xd4) // sports drink blue
		drinkCColor = mvnddHex(0x3a, 0x9e, 0x44) // matcha green tea
		drinkDColor = mvnddHex(0xde, 0xa2, 0x26) // canned coffee / yuzu gold
		drinkMetal = 0.48
		drinkRough = 0.26
	}

	// Cabinet material preset controls body, trim, and dark hardware finishes.
	switch resolvedMat {
	case "retro":
		bodyName = "vending_body_retro_enamel"
		if seed%2 == 0 {
			bodyColor = mvnddHex(0x1c, 0x7c, 0x7a) // vintage diner teal
		} else {
			bodyColor = mvnddHex(0xc4, 0x1e, 0x28) // classic cherry soda red
		}
		bodyRough = 0.28
		bodyMetal = 0.24
		trimColor = mvnddHex(0xe2, 0xe6, 0xec) // bright chrome molding
		trimRough = 0.16
		trimMetal = 0.94
		darkColor = mvnddHex(0x28, 0x2c, 0x32)
		darkRough = 0.46
		darkMetal = 0.72
	case "stainless":
		bodyName = "vending_body_brushed_stainless"
		bodyColor = mvnddHex(0xc2, 0xc8, 0xd0)
		bodyRough = 0.24
		bodyMetal = 0.90
		trimColor = mvnddHex(0xdc, 0xe0, 0xe6)
		trimRough = 0.18
		trimMetal = 0.95
		darkColor = mvnddHex(0x22, 0x26, 0x2c)
		darkRough = 0.44
		darkMetal = 0.78
	case "weathered":
		bodyName = "vending_body_weathered_paint"
		if style == "cyber" {
			bodyColor = mvnddHex(0x34, 0x3a, 0x42)
		} else if style == "american" {
			bodyColor = mvnddHex(0x8e, 0x32, 0x2c)
		} else {
			bodyColor = mvnddHex(0xc8, 0xc4, 0xb8)
		}
		bodyRough = 0.72
		bodyMetal = 0.28
		trimColor = mvnddHex(0x88, 0x8c, 0x90)
		trimRough = 0.56
		trimMetal = 0.68
		darkColor = mvnddHex(0x24, 0x22, 0x20)
		darkRough = 0.74
		darkMetal = 0.54
	case "neon":
		bodyName = "vending_body_cyber_carbon"
		if seed%2 == 0 {
			bodyColor = mvnddHex(0x1e, 0x22, 0x2c)
		} else {
			bodyColor = mvnddHex(0x24, 0x20, 0x30)
		}
		bodyRough = 0.34
		bodyMetal = 0.76
		trimColor = mvnddHex(0x56, 0x62, 0x72)
		trimRough = 0.28
		trimMetal = 0.88
		darkColor = mvnddHex(0x14, 0x16, 0x1c)
		darkRough = 0.48
		darkMetal = 0.80
	default: // enamel
		bodyName = "vending_body_enamel"
		switch ((seed % 3) + 3) % 3 {
		case 0:
			bodyColor = mvnddHex(0xf2, 0xf3, 0xf5) // crisp pearl white jidohanbaiki
		case 1:
			bodyColor = mvnddHex(0xd4, 0x22, 0x2a) // vivid red street machine
		default:
			bodyColor = mvnddHex(0x1d, 0x5c, 0xa8) // cobalt blue beverage cabinet
		}
		bodyRough = 0.26
		bodyMetal = 0.22
		trimColor = mvnddHex(0xd4, 0xd8, 0xde)
		trimRough = 0.26
		trimMetal = 0.82
		darkColor = mvnddHex(0x26, 0x2a, 0x30)
		darkRough = 0.50
		darkMetal = 0.66
	}

	lampEmissive := math3d.Vec3{}
	accentEmissive := math3d.Vec3{}
	lampRough := float32(0.28)
	if lit {
		lampEmissive = math3d.Vec3{
			X: float32(lampColor[0] * lampBoost),
			Y: float32(lampColor[1] * lampBoost),
			Z: float32(lampColor[2] * lampBoost),
		}
		accentEmissive = math3d.Vec3{
			X: float32(accentColor[0] * accentBoost),
			Y: float32(accentColor[1] * accentBoost),
			Z: float32(accentColor[2] * accentBoost),
		}
		lampRough = 0.14
	}

	return []mvnddMaterialGroup{
		{
			mesh: ms.body,
			mat: scenemodel.Material{
				Name:      bodyName,
				BaseColor: mvnddVec4(bodyColor, 1),
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			mesh: ms.trim,
			mat: scenemodel.Material{
				Name:      "vending_trim_metal",
				BaseColor: mvnddVec4(trimColor, 1),
				Roughness: trimRough,
				Metallic:  trimMetal,
			},
		},
		{
			mesh: ms.darkMetal,
			mat: scenemodel.Material{
				Name:      "vending_dark_hardware",
				BaseColor: mvnddVec4(darkColor, 1),
				Roughness: darkRough,
				Metallic:  darkMetal,
			},
		},
		{
			mesh: ms.glass,
			mat: scenemodel.Material{
				Name:      "vending_showcase_glass",
				BaseColor: mvnddVec4(glassColor, glassAlpha),
				Roughness: 0.08,
				Metallic:  0.10,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			mesh: ms.lamp,
			mat: scenemodel.Material{
				Name:      "vending_showcase_lamp",
				BaseColor: mvnddVec4(lampColor, 1),
				Roughness: lampRough,
				Metallic:  0.04,
				Emissive:  lampEmissive,
			},
		},
		{
			mesh: ms.accentLamp,
			mat: scenemodel.Material{
				Name:      "vending_button_lamp",
				BaseColor: mvnddVec4(accentColor, 1),
				Roughness: lampRough,
				Metallic:  0.04,
				Emissive:  accentEmissive,
			},
		},
		{
			mesh: ms.drinkA,
			mat: scenemodel.Material{
				Name:      "vending_drink_crimson",
				BaseColor: mvnddVec4(drinkAColor, 1),
				Roughness: drinkRough,
				Metallic:  drinkMetal,
			},
		},
		{
			mesh: ms.drinkB,
			mat: scenemodel.Material{
				Name:      "vending_drink_cobalt",
				BaseColor: mvnddVec4(drinkBColor, 1),
				Roughness: drinkRough,
				Metallic:  drinkMetal,
			},
		},
		{
			mesh: ms.drinkC,
			mat: scenemodel.Material{
				Name:      "vending_drink_emerald",
				BaseColor: mvnddVec4(drinkCColor, 1),
				Roughness: drinkRough,
				Metallic:  drinkMetal,
			},
		},
		{
			mesh: ms.drinkD,
			mat: scenemodel.Material{
				Name:      "vending_drink_amber",
				BaseColor: mvnddVec4(drinkDColor, 1),
				Roughness: drinkRough,
				Metallic:  drinkMetal,
			},
		},
	}
}

func mvnddBuild(opts mvnddOptions) (*scenemodel.Built, mvnddReport, error) {
	if math.IsNaN(opts.width) || math.IsInf(opts.width, 0) || opts.width < 0 {
		return nil, mvnddReport{}, fmt.Errorf("gen mesh vending: width must be finite and >= 0, got %v", opts.width)
	}
	if math.IsNaN(opts.depth) || math.IsInf(opts.depth, 0) || opts.depth < 0 {
		return nil, mvnddReport{}, fmt.Errorf("gen mesh vending: depth must be finite and >= 0, got %v", opts.depth)
	}
	if math.IsNaN(opts.height) || math.IsInf(opts.height, 0) || opts.height < 0 {
		return nil, mvnddReport{}, fmt.Errorf("gen mesh vending: height must be finite and >= 0, got %v", opts.height)
	}

	resolvedMat := mvnddResolveMaterial(opts.style, opts.material)
	ms := mvnddNewMeshSet()
	rng := mvnddNewRNG(opts.seed)

	switch opts.style {
	case "japanese":
		mvnddBuildJapanese(ms, rng)
	case "american":
		mvnddBuildAmerican(ms, rng)
	case "cyber":
		mvnddBuildCyber(ms, rng)
	default:
		return nil, mvnddReport{}, fmt.Errorf("gen mesh vending: unsupported style %q", opts.style)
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
		return nil, mvnddReport{}, errors.New("gen mesh vending: generated empty mesh")
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW < 1e-6 || rawH < 1e-6 || rawD < 1e-6 {
		return nil, mvnddReport{}, errors.New("gen mesh vending: degenerate mesh bounds")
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
				nx, ny, nz := mvnddNormalize3(
					float64(sm.normals[i].X)*invSx,
					float64(sm.normals[i].Y)*invSy,
					float64(sm.normals[i].Z)*invSz,
				)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	groups := mvnddMaterialsFor(opts.style, resolvedMat, opts.lit, opts.seed, ms)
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
	node := scene3d.NewNode("vending_machine")
	if err := root.AddChild(node); err != nil {
		return nil, mvnddReport{}, fmt.Errorf("gen mesh vending: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"vending_machine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "vending_machine",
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

	cleanMin := mvnddCleanVec3(bMin)
	cleanMax := mvnddCleanVec3(bMax)
	rep := mvnddReport{
		Style:     opts.style,
		Material:  resolvedMat,
		Width:     mvnddCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:     mvnddCleanZero(cleanMax[2] - cleanMin[2]),
		Height:    mvnddCleanZero(cleanMax[1] - cleanMin[1]),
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

func mvnddWriteGLB(outPath string, opts mvnddOptions) (mvnddReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mvnddReport{}, errors.New("gen mesh vending: output path is required")
	}
	built, rep, err := mvnddBuild(opts)
	if err != nil {
		return mvnddReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvnddReport{}, fmt.Errorf("gen mesh vending: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvnddReport{}, fmt.Errorf("gen mesh vending: mkdir: %w", err)
	}
	if err := mvnddWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvnddReport{}, fmt.Errorf("gen mesh vending: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Japanese Illuminated Street Can-Drink Jidohanbaiki ---

func mvnddBuildJapanese(ms *mvnddMeshSet, rng *mvnddRNG) {
	const (
		w      = 1.10
		d      = 0.74
		h      = 1.83
		footH  = 0.055
		bodyY0 = footH
		bodyY1 = h
		zBack  = -d * 0.5
		zFront = d * 0.5
	)

	// Four adjustable leveling feet with rubber pads resting on Y=0.
	mvnddAddLevelingFeet(ms, w*0.42, d*0.38, footH, 0.032, false)

	// Main rear/core cabinet volume behind the recessed front bay.
	recessDepth := 0.14
	coreD := d - recessDepth
	coreCz := zBack + coreD*0.5
	mvnddAddBox(ms.body, 0, (bodyY0+bodyY1)*0.5, coreCz, w, bodyY1-bodyY0, coreD)

	// Left and right front side cheeks flanking the showcase and lower panel.
	cheekW := 0.055
	cheekH := bodyY1 - bodyY0
	cheekCz := zFront - recessDepth*0.5
	mvnddAddBox(ms.body, -w*0.5+cheekW*0.5, (bodyY0+bodyY1)*0.5, cheekCz, cheekW, cheekH, recessDepth)
	mvnddAddBox(ms.body, w*0.5-cheekW*0.5, (bodyY0+bodyY1)*0.5, cheekCz, cheekW, cheekH, recessDepth)

	// Top header fascia and slim rain-visor overhang.
	headerY0 := 1.71
	mvnddAddBox(ms.body, 0, (headerY0+bodyY1)*0.5, cheekCz, w-cheekW*2, bodyY1-headerY0, recessDepth)
	mvnddAddBox(ms.trim, 0, bodyY1-0.018, zFront+0.018, w+0.012, 0.036, 0.044)
	// Illuminated top brand strip.
	mvnddAddBox(ms.lamp, 0, (headerY0+bodyY1)*0.5-0.004, zFront+0.004, w-0.14, 0.056, 0.012)

	// Middle control deck band between showcase and pickup bin.
	deckY0 := 0.62
	deckY1 := 0.96
	mvnddAddBox(ms.body, 0, (deckY0+deckY1)*0.5, cheekCz, w-cheekW*2, deckY1-deckY0, recessDepth)

	// Lower skirt below pickup bin.
	skirtY1 := 0.24
	mvnddAddBox(ms.body, 0, (bodyY0+skirtY1)*0.5, cheekCz, w-cheekW*2, skirtY1-bodyY0, recessDepth)
	mvnddAddBox(ms.darkMetal, 0, bodyY0+0.045, zFront-0.004, w-0.06, 0.075, 0.020)

	// Side reinforcement bumper rails and subtle door seam trim.
	for _, side := range []float64{-1, 1} {
		sx := side * (w*0.5 + 0.004)
		mvnddAddBox(ms.trim, sx, 0.92, 0.02, 0.010, 1.56, 0.022)
		mvnddAddBox(ms.darkMetal, sx, 0.18, 0.0, 0.012, 0.045, d*0.86)
	}

	// Upper illuminated showcase bay (3 tiers of cans and PET bottles).
	winX0 := -w*0.5 + cheekW
	winX1 := w*0.5 - cheekW
	winY0 := deckY1
	winY1 := headerY0
	winW := winX1 - winX0
	winH := winY1 - winY0

	// Showcase back liner (bright reflective white/trim backplate) and ceiling LED bar.
	backZ := zFront - recessDepth + 0.012
	mvnddAddBox(ms.trim, 0, (winY0+winY1)*0.5, backZ, winW-0.01, winH-0.01, 0.014)
	mvnddAddBox(ms.lamp, 0, winY1-0.018, zFront-recessDepth*0.45, winW-0.06, 0.018, 0.048)

	// 3 display tiers with cans, PET bottles, angled price tags, and illuminated push-buttons.
	const tiers = 3
	const cols = 7
	tierH := (winH - 0.05) / float64(tiers)
	colStep := (winW - 0.08) / float64(cols)
	startX := winX0 + 0.04 + colStep*0.5

	for row := 0; row < tiers; row++ {
		shelfY := winY0 + 0.032 + float64(row)*tierH
		// Shelf plate + front brushed rail.
		mvnddAddBox(ms.trim, 0, shelfY-0.006, zFront-recessDepth*0.52, winW-0.016, 0.012, recessDepth-0.026)
		// Hot/cold price strip bar along front of shelf.
		stripZ := zFront - 0.026
		mvnddAddBox(ms.darkMetal, 0, shelfY-0.018, stripZ, winW-0.03, 0.024, 0.018)

		for col := 0; col < cols; col++ {
			cx := startX + float64(col)*colStep
			cz := zFront - recessDepth*0.56
			drinkIdx := int(rng.nextUint64() % 4)
			drinkMesh := ms.drinkByIndex(drinkIdx)

			// Mix 500ml PET bottles on bottom tier and 350ml cans on upper tiers.
			isBottle := row == 0 || (row == 1 && (col+int(rng.nextUint64()))%3 == 0)
			if isBottle {
				mvnddAddPETBottle(drinkMesh, ms.trim, cx, shelfY, cz, 0.030, 0.165)
			} else {
				mvnddAddDrinkCan(drinkMesh, ms.trim, cx, shelfY, cz, 0.029, 0.118)
			}

			// Angled price tag card in front of each drink.
			tagMesh := ms.drinkA // hot red or cold blue price tag
			if (row+col)%2 == 0 {
				tagMesh = ms.drinkB
			}
			mvnddAddBox(tagMesh, cx, shelfY+0.004, stripZ+0.006, colStep*0.62, 0.014, 0.008)

			// Illuminated selection push-button below each column.
			btnY := shelfY - 0.020
			mvnddAddBox(ms.trim, cx, btnY, stripZ+0.010, colStep*0.56, 0.016, 0.012)
			btnGlow := ms.lamp
			if (row == 0 && col < 3) || (row == 2 && col >= 4) {
				btnGlow = ms.accentLamp
			}
			mvnddAddBox(btnGlow, cx, btnY, stripZ+0.017, colStep*0.36, 0.008, 0.006)
		}
	}

	// Glazed front showcase window pane and metallic perimeter bezel.
	mvnddAddWindowFrame(ms.trim, ms.glass, 0, (winY0+winY1)*0.5, zFront-0.008, winW, winH, 0.022, 0.008)

	// Right-side payment & control module on middle deck: IC card pad, digital yen display, coin/bill slots, coin return.
	ctrlX := w*0.5 - cheekW - 0.175
	ctrlY := (deckY0 + deckY1) * 0.5
	mvnddAddPaymentModule(ms, ctrlX, ctrlY, zFront, 0.28, 0.27, true)

	// Left-side illuminated brand graphic plaque / recycle info panel on middle deck.
	plaqueX := -0.17
	mvnddAddBox(ms.trim, plaqueX, ctrlY, zFront+0.004, 0.52, 0.22, 0.012)
	mvnddAddBox(ms.accentLamp, plaqueX, ctrlY, zFront+0.011, 0.46, 0.16, 0.006)

	// Lower hinged pickup flap bin (wide jidohanbaiki dispensing bay).
	binX0 := -w*0.5 + cheekW + 0.04
	binX1 := w*0.5 - cheekW - 0.04
	mvnddAddPickupBin(ms, (binX0+binX1)*0.5, (skirtY1+deckY0)*0.5, zFront, binX1-binX0, deckY0-skirtY1-0.04, recessDepth, true)

	// Rear condenser louver grille and service panel.
	mvnddAddRearCondenser(ms, w, bodyY0, bodyY1, zBack, 0.64, 0.52, 11)
}

// --- Style 2: Classic American Soda Dispenser Cabinet ---

func mvnddBuildAmerican(ms *mvnddMeshSet, rng *mvnddRNG) {
	const (
		w      = 1.05
		d      = 0.80
		h      = 1.85
		footH  = 0.06
		bodyY0 = footH
		bodyY1 = h
		zBack  = -d * 0.5
		zFront = d * 0.5
	)

	// Heavy cast leveling feet resting on Y=0.
	mvnddAddLevelingFeet(ms, w*0.41, d*0.40, footH, 0.036, false)

	// Solid heavy-gauge rear cabinet box.
	recessDepth := 0.16
	coreD := d - recessDepth
	coreCz := zBack + coreD*0.5
	mvnddAddBox(ms.body, 0, (bodyY0+bodyY1)*0.5, coreCz, w, bodyY1-bodyY0, coreD)

	// Iconic stepped chrome vertical edge moldings and rounded top crown.
	cheekCz := zFront - recessDepth*0.5
	leftCheekW := 0.065
	rightPanelW := 0.30 // classic American right-side button + coin column
	mvnddAddBox(ms.body, -w*0.5+leftCheekW*0.5, (bodyY0+bodyY1)*0.5, cheekCz, leftCheekW, bodyY1-bodyY0, recessDepth)
	mvnddAddBox(ms.body, w*0.5-rightPanelW*0.5, (bodyY0+bodyY1)*0.5, cheekCz, rightPanelW, bodyY1-bodyY0, recessDepth)

	// Bold chrome vertical trim strips framing the front face.
	for _, side := range []float64{-1, 1} {
		mvnddAddBox(ms.trim, side*(w*0.5-0.012), (bodyY0+bodyY1)*0.5, zFront+0.008, 0.028, bodyY1-bodyY0+0.006, 0.024)
	}
	// Chrome top and bottom horizontal bumper bars.
	mvnddAddBox(ms.trim, 0, bodyY1-0.015, zFront+0.010, w+0.010, 0.032, 0.028)
	mvnddAddBox(ms.trim, 0, bodyY0+0.025, zFront+0.010, w+0.010, 0.050, 0.028)
	mvnddAddBox(ms.darkMetal, 0, bodyY0+0.065, zFront-0.002, w-0.04, 0.080, 0.016)

	// Left zone spans showcase + domed backlit marquee + lower soda pickup chute.
	leftX0 := -w*0.5 + leftCheekW
	leftX1 := w*0.5 - rightPanelW
	leftCx := (leftX0 + leftX1) * 0.5
	leftW := leftX1 - leftX0

	// Upper arched/domed backlit soda marquee header.
	marqueeY0 := 1.48
	marqueeY1 := bodyY1 - 0.03
	marqueeCy := (marqueeY0 + marqueeY1) * 0.5
	marqueeH := marqueeY1 - marqueeY0
	mvnddAddBox(ms.body, leftCx, marqueeCy, cheekCz, leftW, marqueeH, recessDepth)
	// Convex/stepped illuminated marquee face.
	mvnddAddBox(ms.trim, leftCx, marqueeCy, zFront+0.008, leftW-0.02, marqueeH-0.02, 0.022)
	mvnddAddBox(ms.lamp, leftCx, marqueeCy, zFront+0.022, leftW-0.06, marqueeH-0.06, 0.018)
	mvnddAddBox(ms.accentLamp, leftCx, marqueeCy, zFront+0.033, leftW-0.14, 0.055, 0.008)

	// Glazed upper/mid showcase window showing classic soda cans & glass contour bottles.
	winY0 := 0.72
	winY1 := marqueeY0 - 0.02
	winCy := (winY0 + winY1) * 0.5
	winH := winY1 - winY0

	backZ := zFront - recessDepth + 0.012
	mvnddAddBox(ms.darkMetal, leftCx, winCy, backZ, leftW-0.01, winH-0.01, 0.014)
	mvnddAddBox(ms.lamp, leftCx, winY1-0.018, zFront-recessDepth*0.45, leftW-0.06, 0.018, 0.042)

	const tiers = 3
	const cols = 4
	tierH := (winH - 0.04) / float64(tiers)
	colStep := (leftW - 0.06) / float64(cols)
	startX := leftX0 + 0.03 + colStep*0.5

	for row := 0; row < tiers; row++ {
		shelfY := winY0 + 0.026 + float64(row)*tierH
		mvnddAddBox(ms.trim, leftCx, shelfY-0.007, zFront-recessDepth*0.52, leftW-0.018, 0.014, recessDepth-0.024)
		for col := 0; col < cols; col++ {
			cx := startX + float64(col)*colStep
			cz := zFront - recessDepth*0.55
			drinkMesh := ms.drinkByIndex(col + row + int(rng.nextUint64()%2))
			if row == 0 {
				mvnddAddPETBottle(drinkMesh, ms.trim, cx, shelfY, cz, 0.032, 0.175)
			} else {
				mvnddAddDrinkCan(drinkMesh, ms.trim, cx, shelfY, cz, 0.031, 0.122)
			}
			// Classic white/red price tag clip on shelf lip.
			mvnddAddBox(ms.lamp, cx, shelfY-0.006, zFront-0.026, colStep*0.48, 0.014, 0.008)
		}
	}
	mvnddAddWindowFrame(ms.trim, ms.glass, leftCx, winCy, zFront-0.008, leftW, winH, 0.026, 0.008)

	// Divider panel between showcase and pickup chute.
	binY0 := 0.24
	binY1 := 0.56
	mvnddAddBox(ms.body, leftCx, (binY1+winY0)*0.5, cheekCz, leftW, winY0-binY1, recessDepth)
	mvnddAddBox(ms.body, leftCx, (bodyY0+binY0)*0.5, cheekCz, leftW, binY0-bodyY0, recessDepth)

	// Recessed lower soda pickup bin with heavy hinged stainless flap.
	mvnddAddPickupBin(ms, leftCx, (binY0+binY1)*0.5, zFront, leftW-0.08, binY1-binY0, recessDepth, false)

	// Right-side vertical stack of illuminated flavor selection push-buttons.
	rightCx := w*0.5 - rightPanelW*0.5
	mvnddAddBox(ms.darkMetal, rightCx, 1.34, zFront+0.004, rightPanelW-0.055, 0.72, 0.016)
	const numButtons = 8
	btnStep := 0.078
	btnTopY := 1.62
	for i := 0; i < numButtons; i++ {
		by := btnTopY - float64(i)*btnStep
		// Raised rectangular flavor push-button with illuminated translucent insert.
		mvnddAddBox(ms.trim, rightCx, by, zFront+0.014, rightPanelW-0.09, 0.054, 0.016)
		glow := ms.lamp
		if i%3 == 0 {
			glow = ms.accentLamp
		}
		mvnddAddBox(glow, rightCx-0.018, by, zFront+0.024, rightPanelW-0.15, 0.036, 0.008)
		// Flavor color badge next to button.
		mvnddAddBox(ms.drinkByIndex(i), rightCx+0.068, by, zFront+0.024, 0.026, 0.036, 0.008)
	}

	// Payment module (coin slot, bill acceptor, coin return cup) below buttons on right column.
	mvnddAddPaymentModule(ms, rightCx, 0.74, zFront, rightPanelW-0.05, 0.34, false)

	// Heavy chrome side T-handle lock on right column.
	mvnddAddBox(ms.trim, rightCx-0.06, 0.42, zFront+0.016, 0.036, 0.070, 0.024)
	mvnddAddBox(ms.trim, rightCx-0.06, 0.42, zFront+0.030, 0.082, 0.018, 0.014)

	// Rear condenser grille with cooling louvers.
	mvnddAddRearCondenser(ms, w, bodyY0, bodyY1, zBack, 0.62, 0.56, 12)
}

// --- Style 3: Sci-Fi Cyberpunk Stim-Pack / Energy-Cell Kiosk ---

func mvnddBuildCyber(ms *mvnddMeshSet, rng *mvnddRNG) {
	const (
		w      = 1.16
		d      = 0.80
		h      = 1.98
		footH  = 0.085
		bodyY0 = footH
		bodyY1 = h - 0.10
		zBack  = -d * 0.5
		zFront = d * 0.5
	)

	// Rugged hydraulic leveling feet with armored pads resting on Y=0.
	mvnddAddLevelingFeet(ms, w*0.42, d*0.38, footH, 0.044, true)

	// Armored main chassis core behind recessed display bay.
	recessDepth := 0.16
	coreD := d - recessDepth
	coreCz := zBack + coreD*0.5
	mvnddAddBox(ms.body, 0, (bodyY0+bodyY1)*0.5, coreCz, w-0.04, bodyY1-bodyY0, coreD)

	// Angled armored top canopy shroud & holo-emitter hood.
	mvnddAddBox(ms.body, 0, bodyY1+0.032, 0.02, w, 0.068, d+0.04)
	mvnddAddBox(ms.trim, 0, h-0.018, 0.04, w-0.14, 0.036, d-0.04)
	// Front glowing holographic header bar under the angled visor.
	mvnddAddBox(ms.lamp, 0, bodyY1+0.028, zFront+0.042, w-0.18, 0.042, 0.014)
	mvnddAddBox(ms.accentLamp, 0, bodyY1+0.062, zFront+0.028, w-0.30, 0.014, 0.012)

	// Heavy armored side pylons with vertical neon LED accent strips.
	pylonW := 0.095
	cheekCz := zFront - recessDepth*0.5
	for _, side := range []float64{-1, 1} {
		px := side * (w*0.5 - pylonW*0.5)
		mvnddAddBox(ms.body, px, (bodyY0+bodyY1)*0.5, cheekCz, pylonW, bodyY1-bodyY0, recessDepth+0.018)
		// Chamfered outer armor plate ribs.
		mvnddAddBox(ms.trim, side*(w*0.5+0.006), (bodyY0+bodyY1)*0.5, 0.04, 0.020, (bodyY1-bodyY0)*0.82, 0.16)
		// Vertical neon light tubes running up both sides of the kiosk.
		mvnddAddBox(ms.accentLamp, side*(w*0.5-0.026), (bodyY0+bodyY1)*0.5, zFront+0.014, 0.018, (bodyY1-bodyY0)*0.86, 0.014)
	}

	// Inner span between armored side pylons.
	innerX0 := -w*0.5 + pylonW
	innerX1 := w*0.5 - pylonW

	// Split inner width into left armored display bay and right cyber control column.
	ctrlW := 0.27
	bayX0 := innerX0
	bayX1 := innerX1 - ctrlW
	bayCx := (bayX0 + bayX1) * 0.5
	bayW := bayX1 - bayX0
	ctrlCx := innerX1 - ctrlW*0.5

	// Right control column backing.
	mvnddAddBox(ms.body, ctrlCx, (bodyY0+bodyY1)*0.5, cheekCz, ctrlW, bodyY1-bodyY0, recessDepth)

	// Upper armored showcase bay housing stim-pack vials & glowing energy cells.
	winY0 := 0.78
	winY1 := bodyY1 - 0.04
	winCy := (winY0 + winY1) * 0.5
	winH := winY1 - winY0

	backZ := zFront - recessDepth + 0.014
	mvnddAddBox(ms.darkMetal, bayCx, winCy, backZ, bayW-0.01, winH-0.01, 0.016)
	// Overhead cyan diagnostic light strip + vertical back-wall light bars.
	mvnddAddBox(ms.lamp, bayCx, winY1-0.018, zFront-recessDepth*0.45, bayW-0.05, 0.016, 0.044)
	mvnddAddBox(ms.lamp, bayX0+0.024, winCy, backZ+0.012, 0.012, winH-0.08, 0.010)
	mvnddAddBox(ms.lamp, bayX1-0.024, winCy, backZ+0.012, 0.012, winH-0.08, 0.010)

	const tiers = 3
	const cols = 4
	tierH := (winH - 0.05) / float64(tiers)
	colStep := (bayW - 0.06) / float64(cols)
	startX := bayX0 + 0.03 + colStep*0.5

	for row := 0; row < tiers; row++ {
		shelfY := winY0 + 0.032 + float64(row)*tierH
		// Slotted industrial docking rack shelf.
		mvnddAddBox(ms.trim, bayCx, shelfY-0.008, zFront-recessDepth*0.52, bayW-0.016, 0.016, recessDepth-0.024)
		for col := 0; col < cols; col++ {
			cx := startX + float64(col)*colStep
			cz := zFront - recessDepth*0.54
			cellMesh := ms.drinkByIndex(col + row*2 + int(rng.nextUint64()%3))
			mvnddAddCyberCell(cellMesh, ms.trim, ms.darkMetal, ms.lamp, cx, shelfY, cz, 0.030, 0.165)

			// Holographic/illuminated price & charge indicator bar on shelf edge.
			mvnddAddBox(ms.darkMetal, cx, shelfY-0.018, zFront-0.022, colStep*0.64, 0.020, 0.014)
			glow := ms.lamp
			if (row+col)%2 == 1 {
				glow = ms.accentLamp
			}
			mvnddAddBox(glow, cx, shelfY-0.018, zFront-0.014, colStep*0.42, 0.008, 0.006)
		}
	}

	// Armored tinted showcase glass with heavy riveted bezel.
	mvnddAddWindowFrame(ms.trim, ms.glass, bayCx, winCy, zFront-0.008, bayW, winH, 0.028, 0.010)

	// Lower bulkhead and hydraulic armored pickup hatch bin.
	binY0 := 0.26
	binY1 := 0.62
	mvnddAddBox(ms.body, bayCx, (binY1+winY0)*0.5, cheekCz, bayW, winY0-binY1, recessDepth)
	mvnddAddBox(ms.body, bayCx, (bodyY0+binY0)*0.5, cheekCz, bayW, binY0-bodyY0, recessDepth)
	mvnddAddPickupBin(ms, bayCx, (binY0+binY1)*0.5, zFront, bayW-0.06, binY1-binY0, recessDepth, true)

	// Right cyber control column: holo status display, biometric pad, illuminated keypad buttons, credit-chip acceptor.
	mvnddAddBox(ms.darkMetal, ctrlCx, 1.56, zFront+0.006, ctrlW-0.04, 0.24, 0.016)
	mvnddAddBox(ms.lamp, ctrlCx, 1.56, zFront+0.016, ctrlW-0.08, 0.18, 0.008)

	// 3x4 illuminated selection keypad grid.
	mvnddAddBox(ms.darkMetal, ctrlCx, 1.24, zFront+0.006, ctrlW-0.04, 0.30, 0.016)
	for r := 0; r < 4; r++ {
		for c := 0; c < 3; c++ {
			bx := ctrlCx + float64(c-1)*0.056
			by := 1.33 - float64(r)*0.058
			mvnddAddBox(ms.trim, bx, by, zFront+0.016, 0.040, 0.038, 0.012)
			btnGlow := ms.lamp
			if (r+c)%3 == 0 {
				btnGlow = ms.accentLamp
			}
			mvnddAddBox(btnGlow, bx, by, zFront+0.023, 0.026, 0.022, 0.005)
		}
	}

	// Credit-chip / coin / bill acceptor & change return slot.
	mvnddAddPaymentModule(ms, ctrlCx, 0.80, zFront, ctrlW-0.04, 0.34, true)

	// Lower armored hazard vent plate on right column.
	mvnddAddBox(ms.darkMetal, ctrlCx, 0.40, zFront+0.004, ctrlW-0.05, 0.22, 0.014)
	for i := 0; i < 4; i++ {
		mvnddAddBox(ms.trim, ctrlCx, 0.33+float64(i)*0.044, zFront+0.012, ctrlW-0.09, 0.014, 0.008)
	}

	// Rear ribbed heat-sink condenser radiator grille.
	mvnddAddRearCondenser(ms, w-0.04, bodyY0, bodyY1, zBack, 0.74, 0.68, 14)
}

// --- Shared Vending Machine Component Builders ---

// mvnddAddLevelingFeet builds four adjustable leveling feet grounded on Y=0.
func mvnddAddLevelingFeet(ms *mvnddMeshSet, halfX, halfZ, footH, padR float64, heavy bool) {
	padH := footH * 0.36
	stemR := padR * 0.44
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * halfX
			fz := sz * halfZ
			// Rubber base pad resting at Y=0.
			mvnddAddCylinder(ms.darkMetal, [3]float64{fx, 0, fz}, [3]float64{fx, padH, fz}, padR, padR*0.92, 12, true, true)
			// Threaded steel leveling bolt stem.
			mvnddAddCylinder(ms.trim, [3]float64{fx, padH, fz}, [3]float64{fx, footH + 0.01, fz}, stemR, stemR, 10, false, true)
			if heavy {
				// Hexagonal armor collar for cyber hydraulic foot.
				mvnddAddCylinder(ms.body, [3]float64{fx, padH, fz}, [3]float64{fx, footH * 0.72, fz}, padR*0.76, padR*0.64, 6, true, true)
			}
		}
	}
}

// mvnddAddDrinkCan builds a realistic 350ml aluminum beverage can with bottom rim, body, tapered neck, and lid.
func mvnddAddDrinkCan(body, metal *mvnddSubmesh, cx, baseY, cz, r, h float64) {
	segs := 14
	y0 := baseY
	y1 := baseY + h*0.06
	y2 := baseY + h*0.86
	y3 := baseY + h*0.95
	y4 := baseY + h

	// Bottom metallic bevel ring.
	mvnddAddCylinder(metal, [3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r*0.86, r, segs, true, false)
	// Painted main cylindrical label body.
	mvnddAddCylinder(body, [3]float64{cx, y1, cz}, [3]float64{cx, y2, cz}, r, r, segs, false, false)
	// Tapered aluminum shoulder and top lip.
	mvnddAddCylinder(metal, [3]float64{cx, y2, cz}, [3]float64{cx, y3, cz}, r, r*0.84, segs, false, false)
	mvnddAddCylinder(metal, [3]float64{cx, y3, cz}, [3]float64{cx, y4, cz}, r*0.84, r*0.86, segs, false, true)
}

// mvnddAddPETBottle builds a cylindrical beverage bottle with tapered shoulder, neck, and screw cap.
func mvnddAddPETBottle(body, capMesh *mvnddSubmesh, cx, baseY, cz, r, h float64) {
	segs := 14
	y0 := baseY
	y1 := baseY + h*0.64
	y2 := baseY + h*0.84
	y3 := baseY + h*0.91
	y4 := baseY + h

	mvnddAddCylinder(body, [3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r*0.96, r, segs, true, false)
	mvnddAddCylinder(body, [3]float64{cx, y1, cz}, [3]float64{cx, y2, cz}, r, r*0.36, segs, false, false)
	mvnddAddCylinder(body, [3]float64{cx, y2, cz}, [3]float64{cx, y3, cz}, r*0.36, r*0.36, segs, false, false)
	mvnddAddCylinder(capMesh, [3]float64{cx, y3, cz}, [3]float64{cx, y4, cz}, r*0.42, r*0.42, segs, true, true)
}

// mvnddAddCyberCell builds a sci-fi stim-pack / energy-cell canister with armored end caps and a glowing core ring.
func mvnddAddCyberCell(body, trim, dark, lamp *mvnddSubmesh, cx, baseY, cz, r, h float64) {
	segs := 12
	y0 := baseY
	y1 := baseY + h*0.16
	y2 := baseY + h*0.44
	y3 := baseY + h*0.56
	y4 := baseY + h*0.84
	y5 := baseY + h

	// Lower armored docking cap.
	mvnddAddCylinder(dark, [3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r*1.04, r*0.98, 6, true, true)
	// Lower colored canister chamber.
	mvnddAddCylinder(body, [3]float64{cx, y1, cz}, [3]float64{cx, y2, cz}, r*0.86, r*0.86, segs, false, false)
	// Central glowing energy ring.
	mvnddAddCylinder(lamp, [3]float64{cx, y2, cz}, [3]float64{cx, y3, cz}, r*0.92, r*0.92, segs, false, false)
	// Upper colored canister chamber.
	mvnddAddCylinder(body, [3]float64{cx, y3, cz}, [3]float64{cx, y4, cz}, r*0.86, r*0.86, segs, false, false)
	// Upper metallic nozzle cap.
	mvnddAddCylinder(trim, [3]float64{cx, y4, cz}, [3]float64{cx, y5, cz}, r*0.98, r*0.72, 6, true, true)
}

// mvnddAddWindowFrame builds a perimeter metal bezel and an AlphaBlend glass pane inside it.
func mvnddAddWindowFrame(frame, glass *mvnddSubmesh, cx, cy, cz, w, h, border, thick float64) {
	// Top & bottom bezel rails.
	mvnddAddBox(frame, cx, cy+h*0.5-border*0.5, cz, w, border, thick*2.4)
	mvnddAddBox(frame, cx, cy-h*0.5+border*0.5, cz, w, border, thick*2.4)
	// Left & right bezel stiles.
	innerH := h - border*2
	if innerH > 0 {
		mvnddAddBox(frame, cx-w*0.5+border*0.5, cy, cz, border, innerH, thick*2.4)
		mvnddAddBox(frame, cx+w*0.5-border*0.5, cy, cz, border, innerH, thick*2.4)
		// Glazed window pane.
		innerW := w - border*2
		if innerW > 0 {
			mvnddAddBox(glass, cx, cy, cz, innerW, innerH, thick)
		}
	}
}

// mvnddAddPaymentModule builds the coin slot, bill acceptor, digital readout, and coin-return cup.
func mvnddAddPaymentModule(ms *mvnddMeshSet, cx, cy, zFront, w, h float64, withICReader bool) {
	// Recessed brushed metal control faceplate.
	mvnddAddBox(ms.trim, cx, cy, zFront+0.005, w, h, 0.012)
	mvnddAddBox(ms.darkMetal, cx, cy, zFront+0.012, w-0.022, h-0.022, 0.008)

	// Digital 7-segment price/credit readout at top-left.
	dispX := cx - w*0.20
	dispY := cy + h*0.28
	mvnddAddBox(ms.darkMetal, dispX, dispY, zFront+0.018, w*0.42, h*0.18, 0.008)
	mvnddAddBox(ms.lamp, dispX, dispY, zFront+0.023, w*0.34, h*0.10, 0.004)

	// Coin insertion slot bezel at top-right.
	coinX := cx + w*0.24
	coinY := cy + h*0.26
	mvnddAddCylinder(ms.trim, [3]float64{coinX, coinY, zFront + 0.014}, [3]float64{coinX, coinY, zFront + 0.026}, 0.022, 0.020, 12, false, true)
	mvnddAddBox(ms.darkMetal, coinX, coinY, zFront+0.027, 0.006, 0.024, 0.004)

	// Coin-return lever beside coin slot.
	mvnddAddBox(ms.trim, coinX-0.042, coinY-0.018, zFront+0.022, 0.016, 0.028, 0.012)

	// Bill validator housing with illuminated intake bezel.
	billX := cx - w*0.16
	billY := cy - h*0.02
	mvnddAddBox(ms.darkMetal, billX, billY, zFront+0.020, w*0.50, h*0.22, 0.016)
	mvnddAddBox(ms.trim, billX, billY, zFront+0.029, w*0.44, 0.012, 0.006)
	mvnddAddBox(ms.accentLamp, billX, billY+0.016, zFront+0.029, w*0.30, 0.007, 0.004)

	// Optional contactless IC card / credit-chip scanner pad.
	if withICReader {
		icX := cx + w*0.24
		icY := cy - h*0.02
		mvnddAddBox(ms.trim, icX, icY, zFront+0.020, w*0.32, h*0.24, 0.012)
		mvnddAddBox(ms.accentLamp, icX, icY, zFront+0.027, w*0.22, h*0.14, 0.004)
	}

	// Lower recessed coin-return cup & hinged dust flap.
	retX := cx + w*0.04
	retY := cy - h*0.30
	retW := w * 0.44
	retH := h * 0.24
	mvnddAddBox(ms.trim, retX, retY, zFront+0.018, retW+0.014, retH+0.014, 0.014)
	mvnddAddBox(ms.darkMetal, retX, retY, zFront+0.023, retW, retH, 0.010)
	// Angled coin-return flap.
	mvnddAddSlopedPanel(ms.trim,
		[3]float64{retX - retW*0.45, retY - retH*0.38, zFront + 0.020},
		[3]float64{retX + retW*0.45, retY - retH*0.38, zFront + 0.020},
		[3]float64{retX + retW*0.45, retY + retH*0.38, zFront + 0.028},
		[3]float64{retX - retW*0.45, retY + retH*0.38, zFront + 0.028},
		0.006,
	)
}

// mvnddAddPickupBin builds the recessed lower drink retrieval bay with a hinged push-flap door.
func mvnddAddPickupBin(ms *mvnddMeshSet, cx, cy, zFront, w, h, recessDepth float64, clearFlap bool) {
	// Outer protective bezel frame around the bin opening.
	border := 0.022
	mvnddAddBox(ms.trim, cx, cy+h*0.5-border*0.5, zFront-0.002, w, border, 0.026)
	mvnddAddBox(ms.trim, cx, cy-h*0.5+border*0.5, zFront-0.002, w, border, 0.026)
	mvnddAddBox(ms.trim, cx-w*0.5+border*0.5, cy, zFront-0.002, border, h-border*2, 0.026)
	mvnddAddBox(ms.trim, cx+w*0.5-border*0.5, cy, zFront-0.002, border, h-border*2, 0.026)

	// Dark recessed interior chute floor, back wall, ceiling, and side walls.
	inW := w - border*2
	inH := h - border*2
	chuteZ0 := zFront - recessDepth + 0.012
	chuteZ1 := zFront - 0.010
	chuteCz := (chuteZ0 + chuteZ1) * 0.5
	chuteD := chuteZ1 - chuteZ0

	mvnddAddBox(ms.darkMetal, cx, cy, chuteZ0, inW, inH, 0.014)
	mvnddAddBox(ms.darkMetal, cx, cy-inH*0.5+0.008, chuteCz, inW, 0.016, chuteD)
	mvnddAddBox(ms.darkMetal, cx, cy+inH*0.5-0.008, chuteCz, inW, 0.016, chuteD)
	mvnddAddBox(ms.darkMetal, cx-inW*0.5+0.008, cy, chuteCz, 0.016, inH, chuteD)
	mvnddAddBox(ms.darkMetal, cx+inW*0.5-0.008, cy, chuteCz, 0.016, inH, chuteD)

	// Top hinge rod for the push-flap door.
	hingeY := cy + inH*0.5 - 0.022
	hingeZ := zFront - 0.018
	mvnddAddCylinder(ms.trim,
		[3]float64{cx - inW*0.48, hingeY, hingeZ},
		[3]float64{cx + inW*0.48, hingeY, hingeZ},
		0.008, 0.008, 8, true, true,
	)

	// Hinged pickup flap angled slightly inward at the bottom so it reads clearly in silhouette.
	flapMesh := ms.trim
	if clearFlap {
		flapMesh = ms.glass
	}
	flapHalfW := inW*0.5 - 0.014
	flapBotY := cy - inH*0.5 + 0.026
	flapBotZ := zFront - 0.046
	mvnddAddSlopedPanel(flapMesh,
		[3]float64{cx - flapHalfW, flapBotY, flapBotZ},
		[3]float64{cx + flapHalfW, flapBotY, flapBotZ},
		[3]float64{cx + flapHalfW, hingeY, hingeZ},
		[3]float64{cx - flapHalfW, hingeY, hingeZ},
		0.010,
	)

	// Bottom bumper handle strip on the flap.
	mvnddAddBox(ms.trim, cx, flapBotY+0.014, flapBotZ+0.008, flapHalfW*1.6, 0.020, 0.010)
}

// mvnddAddRearCondenser builds the rear condenser bay, horizontal ventilation louvers, and power service plate.
func mvnddAddRearCondenser(ms *mvnddMeshSet, cabinetW, bodyY0, bodyY1, zBack, grilleW, grilleH float64, slats int) {
	grilleCy := bodyY0 + grilleH*0.5 + 0.08
	// Outer recessed service frame.
	mvnddAddBox(ms.darkMetal, 0, grilleCy, zBack-0.006, grilleW, grilleH, 0.016)
	mvnddAddBox(ms.trim, 0, grilleCy+grilleH*0.5, zBack-0.010, grilleW+0.024, 0.018, 0.018)
	mvnddAddBox(ms.trim, 0, grilleCy-grilleH*0.5, zBack-0.010, grilleW+0.024, 0.018, 0.018)
	mvnddAddBox(ms.trim, -grilleW*0.5, grilleCy, zBack-0.010, 0.018, grilleH, 0.018)
	mvnddAddBox(ms.trim, grilleW*0.5, grilleCy, zBack-0.010, 0.018, grilleH, 0.018)

	// Angled condenser louver slats.
	if slats < 4 {
		slats = 4
	}
	slatStep := (grilleH - 0.06) / float64(slats)
	slatStartY := grilleCy - (grilleH-0.06)*0.5 + slatStep*0.5
	for i := 0; i < slats; i++ {
		sy := slatStartY + float64(i)*slatStep
		mvnddAddSlopedPanel(ms.trim,
			[3]float64{-grilleW * 0.46, sy - 0.010, zBack - 0.022},
			[3]float64{grilleW * 0.46, sy - 0.010, zBack - 0.022},
			[3]float64{grilleW * 0.46, sy + 0.010, zBack - 0.008},
			[3]float64{-grilleW * 0.46, sy + 0.010, zBack - 0.008},
			0.006,
		)
	}

	// Upper rear access inspection hatch and power cord grommet.
	hatchY := (grilleCy + grilleH*0.5 + bodyY1) * 0.5
	mvnddAddBox(ms.trim, 0, hatchY, zBack-0.005, cabinetW*0.58, 0.24, 0.010)
	mvnddAddCylinder(ms.darkMetal,
		[3]float64{cabinetW * 0.34, bodyY0 + 0.14, zBack},
		[3]float64{cabinetW * 0.34, bodyY0 + 0.14, zBack - 0.032},
		0.024, 0.018, 10, false, true,
	)
}

// --- Low-Level Procedural Geometry Primitives ---

func mvnddAddBox(m *mvnddSubmesh, cx, cy, cz, sx, sy, sz float64) {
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

func mvnddAddSlopedPanel(m *mvnddSubmesh, p0, p1, p2, p3 [3]float64, thickness float64) {
	n := mvnddCross3(mvnddSub3(p1, p0), mvnddSub3(p2, p0))
	nx, ny, nz := mvnddNormalize3(n[0], n[1], n[2])
	halfT := thickness * 0.5
	off := [3]float64{nx * halfT, ny * halfT, nz * halfT}

	f0, f1, f2, f3 := mvnddAdd3(p0, off), mvnddAdd3(p1, off), mvnddAdd3(p2, off), mvnddAdd3(p3, off)
	b0, b1, b2, b3 := mvnddSub3(p0, off), mvnddSub3(p1, off), mvnddSub3(p2, off), mvnddSub3(p3, off)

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

func mvnddAddCylinder(m *mvnddSubmesh, a, b [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dir := mvnddSub3(b, a)
	length := mvnddLen3(dir)
	if length < 1e-8 {
		return
	}
	axis := mvnddScale3(dir, 1.0/length)
	u, v := mvnddBasis(axis)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mvnddAdd3(mvnddScale3(u, ca), mvnddScale3(v, sa))
		nrm := mvnddAdd3(radial, mvnddScale3(axis, slope))
		nx, ny, nz := mvnddNormalize3(nrm[0], nrm[1], nrm[2])

		p0 := mvnddAdd3(a, mvnddScale3(radial, r0))
		p1 := mvnddAdd3(b, mvnddScale3(radial, r1))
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
			radial := mvnddAdd3(mvnddScale3(u, ca), mvnddScale3(v, sa))
			p := mvnddAdd3(a, mvnddScale3(radial, r0))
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
			radial := mvnddAdd3(mvnddScale3(u, ca), mvnddScale3(v, sa))
			p := mvnddAdd3(b, mvnddScale3(radial, r1))
			capVerts[i] = m.addVertex(p[0], p[1], p[2], axis[0], axis[1], axis[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

// --- Math, Color, RNG, and Atomic I/O Helpers ---

func mvnddBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mvnddDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mvnddCross3(ref, axis)
	ux, uy, uz := mvnddNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mvnddCross3(axis, u)
	vx, vy, vz := mvnddNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mvnddAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mvnddSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mvnddScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mvnddDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mvnddCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mvnddLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mvnddNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mvnddHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mvnddSRGBToLinear(float64(r) / 255.0),
		mvnddSRGBToLinear(float64(g) / 255.0),
		mvnddSRGBToLinear(float64(b) / 255.0),
	}
}

func mvnddSRGBToLinear(c float64) float64 {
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

func mvnddVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mvnddCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mvnddCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvnddCleanZero(v[0]), mvnddCleanZero(v[1]), mvnddCleanZero(v[2])}
}

type mvnddRNG struct {
	state uint64
}

func mvnddNewRNG(seed int64) *mvnddRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mvnddRNG{state: s}
}

func (r *mvnddRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func mvnddWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshvending-*.tmp")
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
