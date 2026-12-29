package meshta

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mfltkCommand builds the highway-trailer, airfield-trailer and cryo-trailer styles of kiln gen mesh tanktruck, the models kiln gen mesh fueltanker made before it was merged into tanktruck.
var mfltkCommand = &clikit.Command{
	Name:   "meshtanktruck",
	Define: mfltkDefine,
}

const (
	mfltkDefaultStyle    = "highway"
	mfltkDefaultMaterial = "auto"
	mfltkDefaultSeed     = int64(1)
)

type mfltkOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mfltkReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfltkResult struct {
	clikit.Result
	mfltkReport
}

func mfltkStyleDefaults(style string) (length, width, height float64) {
	switch style {
	case "airfield":
		return 10.40, 2.90, 3.25
	case "cryo":
		return 13.40, 3.10, 4.10
	default: // highway
		return 12.60, 2.55, 3.65
	}
}

func mfltkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfltkDefaultStyle, "fuel tanker `style`: highway, airfield, or cryo")
	fs.Float64Var(&length, "length", 0, "overall tanker `length` in meters (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall tanker `width` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall tanker `height` in meters (0 uses style default)")
	fs.StringVar(&material, "material", mfltkDefaultMaterial, "tank shell material `preset`: auto, stainless, painted, olive, cryo, or weathered")
	fs.BoolVar(&lit, "lit", false, "enable emissive marker, clearance, tail, and hazard warning lights")
	fs.Int64Var(&seed, "seed", mfltkDefaultSeed, "deterministic PRNG `seed` for valve, gauge, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tanktruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tanktruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "highway", "airfield", "cryo":
		default:
			return clikit.Usagef("-style must be highway, airfield, or cryo, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "stainless", "painted", "olive", "cryo", "weathered":
		default:
			return clikit.Usagef("-material must be auto, stainless, painted, olive, cryo, or weathered, got %q", material)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mfltkOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mfltkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfltkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtanktruck"},
			mfltkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, lit=%t, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Lit, rep.Length, rep.Width, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material Palette & Submesh Accumulators ---

type mfltkShellMat struct {
	color     [3]float64
	roughness float32
	metallic  float32
}

type mfltkPalette struct {
	shell       mfltkShellMat
	baffle      mfltkShellMat
	frame       [3]float64
	catwalk     [3]float64
	chrome      [3]float64
	cabinet     [3]float64
	rubber      [3]float64
	rim         [3]float64
	hazard      [3]float64
	markerLight [3]float64
	tailLight   [3]float64
}

func mfltkResolveMaterial(style, material string) string {
	if material != "" && material != "auto" {
		return material
	}
	switch style {
	case "airfield":
		return "olive"
	case "cryo":
		return "cryo"
	default:
		return "stainless"
	}
}

func mfltkMakePalette(style, resolvedMat string) mfltkPalette {
	p := mfltkPalette{
		shell: mfltkShellMat{
			color:     mfltkHexRGB(0xd4, 0xdc, 0xe4),
			roughness: 0.20,
			metallic:  0.90,
		},
		baffle: mfltkShellMat{
			color:     mfltkHexRGB(0xa6, 0xb0, 0xba),
			roughness: 0.34,
			metallic:  0.84,
		},
		frame:       mfltkHexRGB(0x24, 0x29, 0x31),
		catwalk:     mfltkHexRGB(0x6e, 0x76, 0x80),
		chrome:      mfltkHexRGB(0xdd, 0xe4, 0xec),
		cabinet:     mfltkHexRGB(0x46, 0x4f, 0x59),
		rubber:      mfltkHexRGB(0x17, 0x19, 0x1d),
		rim:         mfltkHexRGB(0xb4, 0xbc, 0xc6),
		hazard:      mfltkHexRGB(0xd8, 0x38, 0x1e),
		markerLight: mfltkHexRGB(0xff, 0xa8, 0x18),
		tailLight:   mfltkHexRGB(0xe2, 0x22, 0x1c),
	}

	switch style {
	case "airfield":
		p.frame = mfltkHexRGB(0x2b, 0x30, 0x28)
		p.cabinet = mfltkHexRGB(0x42, 0x4a, 0x3a)
		p.rim = mfltkHexRGB(0x52, 0x58, 0x46)
		p.hazard = mfltkHexRGB(0xe6, 0x9c, 0x14)
	case "cryo":
		p.frame = mfltkHexRGB(0x28, 0x31, 0x3c)
		p.cabinet = mfltkHexRGB(0x3a, 0x46, 0x54)
		p.rim = mfltkHexRGB(0x90, 0x9c, 0xaa)
		p.hazard = mfltkHexRGB(0xe8, 0x88, 0x14)
		p.markerLight = mfltkHexRGB(0x38, 0xd8, 0xff)
	}

	switch resolvedMat {
	case "stainless":
		p.shell = mfltkShellMat{
			color:     mfltkHexRGB(0xd6, 0xde, 0xe6),
			roughness: 0.18,
			metallic:  0.92,
		}
		p.baffle = mfltkShellMat{
			color:     mfltkHexRGB(0xac, 0xb6, 0xc0),
			roughness: 0.30,
			metallic:  0.86,
		}
	case "painted":
		p.shell = mfltkShellMat{
			color:     mfltkHexRGB(0xec, 0xee, 0xf0),
			roughness: 0.28,
			metallic:  0.16,
		}
		p.baffle = mfltkShellMat{
			color:     mfltkHexRGB(0xc8, 0x2c, 0x20),
			roughness: 0.36,
			metallic:  0.22,
		}
	case "olive":
		p.shell = mfltkShellMat{
			color:     mfltkHexRGB(0x58, 0x62, 0x46),
			roughness: 0.62,
			metallic:  0.14,
		}
		p.baffle = mfltkShellMat{
			color:     mfltkHexRGB(0x3e, 0x46, 0x32),
			roughness: 0.66,
			metallic:  0.22,
		}
	case "cryo":
		p.shell = mfltkShellMat{
			color:     mfltkHexRGB(0xe2, 0xea, 0xf2),
			roughness: 0.32,
			metallic:  0.28,
		}
		p.baffle = mfltkShellMat{
			color:     mfltkHexRGB(0x50, 0x66, 0x7c),
			roughness: 0.40,
			metallic:  0.72,
		}
	case "weathered":
		p.shell = mfltkShellMat{
			color:     mfltkHexRGB(0x7c, 0x76, 0x6e),
			roughness: 0.72,
			metallic:  0.54,
		}
		p.baffle = mfltkShellMat{
			color:     mfltkHexRGB(0x5c, 0x4a, 0x3e),
			roughness: 0.78,
			metallic:  0.48,
		}
	}

	return p
}

func mfltkHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mfltkSRGBToLinear(float64(r) / 255.0),
		mfltkSRGBToLinear(float64(g) / 255.0),
		mfltkSRGBToLinear(float64(b) / 255.0),
	}
}

func mfltkSRGBToLinear(c float64) float64 {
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

type mfltkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mfltkSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mfltkNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mfltkSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mfltkSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mfltkDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mfltkSub3(p1, p0)
	e2 := mfltkSub3(p2, p0)
	n := mfltkNorm3(mfltkCross3(e1, e2))
	uLen := mfltkLen3(e1) * uvScale
	vLen := mfltkLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0, vLen})
	s.addTri(i0, i1, i2)
}

func (s *mfltkSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mfltkSub3(p1, p0)
	e2 := mfltkSub3(p2, p0)
	n := mfltkCross3(e1, e2)
	if mfltkLen3(n) < 1e-11 {
		e2 = mfltkSub3(p3, p0)
		n = mfltkCross3(e1, e2)
	}
	if mfltkLen3(n) < 1e-11 {
		return
	}
	n = mfltkNorm3(n)
	uLen := mfltkLen3(e1) * uvScale
	vLen := mfltkLen3(mfltkSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mfltkDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mfltkDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

type mfltkMatSet struct {
	shell       *mfltkSubmesh
	baffle      *mfltkSubmesh
	frame       *mfltkSubmesh
	catwalk     *mfltkSubmesh
	chrome      *mfltkSubmesh
	cabinet     *mfltkSubmesh
	rubber      *mfltkSubmesh
	rim         *mfltkSubmesh
	hazard      *mfltkSubmesh
	markerLight *mfltkSubmesh
	tailLight   *mfltkSubmesh
}

func mfltkNewMatSet() *mfltkMatSet {
	return &mfltkMatSet{
		shell:       &mfltkSubmesh{},
		baffle:      &mfltkSubmesh{},
		frame:       &mfltkSubmesh{},
		catwalk:     &mfltkSubmesh{},
		chrome:      &mfltkSubmesh{},
		cabinet:     &mfltkSubmesh{},
		rubber:      &mfltkSubmesh{},
		rim:         &mfltkSubmesh{},
		hazard:      &mfltkSubmesh{},
		markerLight: &mfltkSubmesh{},
		tailLight:   &mfltkSubmesh{},
	}
}

func (m *mfltkMatSet) all() []*mfltkSubmesh {
	return []*mfltkSubmesh{
		m.shell, m.baffle, m.frame, m.catwalk, m.chrome,
		m.cabinet, m.rubber, m.rim, m.hazard, m.markerLight, m.tailLight,
	}
}

// --- Build & GLB Export ---

func mfltkBuild(opts mfltkOptions) (*scenemodel.Built, mfltkReport, error) {
	defL, defW, defH := mfltkStyleDefaults(opts.Style)
	targetL := opts.Length
	if targetL <= 0 {
		targetL = defL
	}
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := mfltkNewRNG(opts.Seed)
	mats := mfltkNewMatSet()

	switch opts.Style {
	case "airfield":
		mfltkBuildAirfield(mats, defL, defW, defH, rng)
	case "cryo":
		mfltkBuildCryo(mats, defL, defW, defH, rng)
	default:
		mfltkBuildHighway(mats, defL, defW, defH, rng)
	}

	mfltkGroundAndCenter(mats)
	if opts.Length > 0 || opts.Width > 0 || opts.Height > 0 {
		mfltkRescaleToBounds(mats, targetW, targetH, targetL)
		mfltkGroundAndCenter(mats)
	}

	resolvedMat := mfltkResolveMaterial(opts.Style, opts.Material)
	pal := mfltkMakePalette(opts.Style, resolvedMat)

	markerEm := 0.0
	tailEm := 0.0
	if opts.Lit {
		markerEm = 3.1
		tailEm = 2.8
	}

	type mfltkMatDef struct {
		sub *mfltkSubmesh
		mat scenemodel.Material
	}
	matDefs := []mfltkMatDef{
		{
			sub: mats.shell,
			mat: scenemodel.Material{
				Name:      "fueltanker_tank_shell",
				BaseColor: math3d.Vec4{X: float32(pal.shell.color[0]), Y: float32(pal.shell.color[1]), Z: float32(pal.shell.color[2]), W: 1},
				Roughness: pal.shell.roughness,
				Metallic:  pal.shell.metallic,
			},
		},
		{
			sub: mats.baffle,
			mat: scenemodel.Material{
				Name:      "fueltanker_baffle_ring",
				BaseColor: math3d.Vec4{X: float32(pal.baffle.color[0]), Y: float32(pal.baffle.color[1]), Z: float32(pal.baffle.color[2]), W: 1},
				Roughness: pal.baffle.roughness,
				Metallic:  pal.baffle.metallic,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "fueltanker_chassis_frame",
				BaseColor: math3d.Vec4{X: float32(pal.frame[0]), Y: float32(pal.frame[1]), Z: float32(pal.frame[2]), W: 1},
				Roughness: 0.62,
				Metallic:  0.54,
			},
		},
		{
			sub: mats.catwalk,
			mat: scenemodel.Material{
				Name:      "fueltanker_catwalk_grate",
				BaseColor: math3d.Vec4{X: float32(pal.catwalk[0]), Y: float32(pal.catwalk[1]), Z: float32(pal.catwalk[2]), W: 1},
				Roughness: 0.48,
				Metallic:  0.76,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "fueltanker_chrome_trim",
				BaseColor: math3d.Vec4{X: float32(pal.chrome[0]), Y: float32(pal.chrome[1]), Z: float32(pal.chrome[2]), W: 1},
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.cabinet,
			mat: scenemodel.Material{
				Name:      "fueltanker_manifold_cabinet",
				BaseColor: math3d.Vec4{X: float32(pal.cabinet[0]), Y: float32(pal.cabinet[1]), Z: float32(pal.cabinet[2]), W: 1},
				Roughness: 0.50,
				Metallic:  0.42,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:        "fueltanker_rubber",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.rubber[0]), Y: float32(pal.rubber[1]), Z: float32(pal.rubber[2]), W: 1},
				Roughness:   0.88,
				Metallic:    0.02,
			},
		},
		{
			sub: mats.rim,
			mat: scenemodel.Material{
				Name:      "fueltanker_wheel_rim",
				BaseColor: math3d.Vec4{X: float32(pal.rim[0]), Y: float32(pal.rim[1]), Z: float32(pal.rim[2]), W: 1},
				Roughness: 0.36,
				Metallic:  0.68,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name:      "fueltanker_hazard_accent",
				BaseColor: math3d.Vec4{X: float32(pal.hazard[0]), Y: float32(pal.hazard[1]), Z: float32(pal.hazard[2]), W: 1},
				Roughness: 0.40,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.markerLight,
			mat: scenemodel.Material{
				Name:      "fueltanker_marker_light",
				BaseColor: math3d.Vec4{X: float32(pal.markerLight[0]), Y: float32(pal.markerLight[1]), Z: float32(pal.markerLight[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.markerLight[0] * markerEm), Y: float32(pal.markerLight[1] * markerEm), Z: float32(pal.markerLight[2] * markerEm)},
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.tailLight,
			mat: scenemodel.Material{
				Name:      "fueltanker_tail_light",
				BaseColor: math3d.Vec4{X: float32(pal.tailLight[0]), Y: float32(pal.tailLight[1]), Z: float32(pal.tailLight[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.tailLight[0] * tailEm), Y: float32(pal.tailLight[1] * tailEm), Z: float32(pal.tailLight[2] * tailEm)},
				Roughness: 0.18,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fueltanker")
	if err := root.AddChild(node); err != nil {
		return nil, mfltkReport{}, fmt.Errorf("gen mesh tanktruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fueltanker": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fueltanker",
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

	rep := mfltkReport{
		Style:       opts.Style,
		Material:    resolvedMat,
		Length:      mfltkCleanZero(bMax[2] - bMin[2]),
		Width:       mfltkCleanZero(bMax[0] - bMin[0]),
		Height:      mfltkCleanZero(bMax[1] - bMin[1]),
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mfltkCleanVec3(bMin),
		BoundsMax:   mfltkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfltkWriteGLB(outPath string, opts mfltkOptions) (mfltkReport, error) {
	built, rep, err := mfltkBuild(opts)
	if err != nil {
		return mfltkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfltkReport{}, fmt.Errorf("gen mesh tanktruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfltkReport{}, fmt.Errorf("gen mesh tanktruck: mkdir: %w", err)
	}
	if err := mfltkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfltkReport{}, fmt.Errorf("gen mesh tanktruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mfltkGroundAndCenter(mats *mfltkMatSet) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	any := false
	for _, s := range mats.all() {
		for _, v := range s.positions {
			any = true
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if z > maxZ {
				maxZ = z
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
			s.positions[i].X = float32(float64(s.positions[i].X) - cx)
			s.positions[i].Y = float32(float64(s.positions[i].Y) - minY)
			s.positions[i].Z = float32(float64(s.positions[i].Z) - cz)
		}
	}
}

func mfltkRescaleToBounds(mats *mfltkMatSet, targetW, targetH, targetL float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	any := false
	for _, s := range mats.all() {
		for _, v := range s.positions {
			any = true
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !any {
		return
	}
	curW := maxX - minX
	curH := maxY - minY
	curL := maxZ - minZ
	if curW < 1e-6 || curH < 1e-6 || curL < 1e-6 {
		return
	}
	sx := targetW / curW
	sy := targetH / curH
	sz := targetL / curL
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].X = float32(float64(s.positions[i].X) * sx)
			s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
			s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)
			n := mfltkNorm3([3]float64{
				float64(s.normals[i].X) * invX,
				float64(s.normals[i].Y) * invY,
				float64(s.normals[i].Z) * invZ,
			})
			s.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		}
	}
}

// --- Style 1: Highway Stainless-Steel Gasoline Tanker Semi-Trailer ---

func mfltkBuildHighway(mats *mfltkMatSet, L, W, H float64, rng *mfltkRNG) {
	halfL := L * 0.5
	wheelR := 0.52
	tireW := 0.28
	frameY := 1.18
	railHalfX := W * 0.23
	railH := 0.26

	// 1. Main I-beam chassis frame rails and crossmembers
	mfltkAddChassisFrame(mats, -halfL+0.35, halfL-0.35, railHalfX, frameY, railH, 7)

	// 2. Front fifth-wheel kingpin apron plate and kingpin stud
	apronZ := halfL - 1.15
	mfltkAddBox(mats.frame, [3]float64{0, frameY - 0.06, apronZ}, [3]float64{W * 0.72, 0.08, 1.75})
	mfltkAddCylinder(mats.chrome, [3]float64{0, frameY - 0.26, apronZ + 0.10}, [3]float64{0, frameY - 0.06, apronZ + 0.10}, 0.055, 14)
	mfltkAddCylinder(mats.chrome, [3]float64{0, frameY - 0.30, apronZ + 0.10}, [3]float64{0, frameY - 0.25, apronZ + 0.10}, 0.072, 14)

	// 3. Front landing gear jacks (grounded to support parked semi-trailer)
	jackZ := halfL - 2.65
	mfltkAddLandingGear(mats, jackZ, railHalfX+0.12, frameY-0.08, 0.0, rng)

	// 4. Tandem dual-wheel rear bogie axles (2 axles, 8 tires)
	axleZs := []float64{-halfL + 1.55, -halfL + 2.95}
	mfltkAddBogieAxles(mats, axleZs, W, wheelR, tireW, frameY-0.14, true)

	// 5. Elliptical ribbed cylindrical tank barrel with domed heads & baffle rings
	tankZ0 := -halfL + 0.65
	tankZ1 := halfL - 0.55
	tankRx := W * 0.48
	tankRy := (H - (frameY + 0.28) - 0.34) * 0.50
	if tankRy < 0.75 {
		tankRy = 0.75
	}
	tankCY := frameY + 0.22 + tankRy
	domeDepth := 0.52

	mfltkAddEllipticalTank(mats.shell, tankZ0, tankZ1, tankCY, tankRx, tankRy, domeDepth, 28, 8)

	// 6 circumferential baffle / stiffener rings + bolster saddles
	numRings := 6
	for i := 0; i < numRings; i++ {
		t := float64(i) / float64(numRings-1)
		rz := tankZ0 + 0.55 + t*(tankZ1-tankZ0-1.10)
		mfltkAddEllipticalRing(mats.baffle, rz, tankCY, tankRx+0.028, tankRy+0.028, 0.095, 0.045, 28)
		// Saddle cradle under each baffle ring connecting tank belly to chassis
		saddleH := (tankCY - tankRy) - (frameY + railH*0.5) + 0.18
		if saddleH > 0.06 {
			mfltkAddBox(mats.baffle, [3]float64{0, frameY + railH*0.5 + saddleH*0.5 - 0.04, rz}, [3]float64{railHalfX*2 + 0.28, saddleH, 0.16})
		}
	}

	// Longitudinal hazard accent stripes along both flanks of the tank
	stripeLen := (tankZ1 - tankZ0) * 0.86
	stripeZC := 0.5 * (tankZ0 + tankZ1)
	for _, side := range []float64{-1, 1} {
		mfltkAddBox(mats.hazard, [3]float64{side * (tankRx + 0.012), tankCY - 0.08, stripeZC}, [3]float64{0.018, 0.14, stripeLen})
	}

	// 6. Top catwalk, spill coaming trough & 4 manhole hatch domes
	topY := tankCY + tankRy
	mfltkAddTopCatwalkAndDomes(mats, tankZ0+0.75, tankZ1-0.75, topY, 0.64, 4, true, rng)

	// 7. Rear access ladder from rear bumper up to top catwalk
	mfltkAddRearLadder(mats, -halfL+0.12, 0.58, topY+0.14, 0.44)

	// 8. Side hose-reel manifold cabinet & valve gauges (+X side) and hose storage tubes
	cabZ := -0.45
	mfltkAddManifoldCabinet(mats, railHalfX+0.26, frameY-0.36, cabZ, 2.35, 0.78, 0.56, 4, rng)
	mfltkAddSideHoseTubes(mats, -railHalfX-0.28, frameY-0.14, -0.40, 4.60, 0.11, 2)
	mfltkAddSideUnderrideGuards(mats, -halfL+3.65, jackZ-0.45, W*0.47, frameY-0.48)

	// 9. Rear DOT underride bumper, mudflaps, HAZMAT placards & lights
	mfltkAddRearBumperAndLights(mats, -halfL+0.10, W, frameY-0.28, 0.42)
	mfltkAddSideMarkerLights(mats, -halfL+0.55, halfL-0.55, W*0.49, frameY-0.05, topY-0.06, 5)
	mfltkAddHazardPlacards(mats, tankRx+0.022, tankCY-0.08, -halfL+0.12, tankCY-0.12, stripeZC)
}

// --- Style 2: Military Airfield Aviation-Fuel Bowser Tanker ---

func mfltkBuildAirfield(mats *mfltkMatSet, L, W, H float64, rng *mfltkRNG) {
	halfL := L * 0.5
	wheelR := 0.48
	tireW := 0.34
	frameY := 1.04
	railHalfX := W * 0.26
	railH := 0.24

	// 1. Heavy low-profile military chassis frame
	mfltkAddChassisFrame(mats, -halfL+0.30, halfL-0.95, railHalfX, frameY, railH, 6)

	// 2. Front A-frame military tow drawbar with pintle lunette ring
	mfltkAddTowDrawbar(mats, halfL-0.95, halfL, railHalfX*0.85, frameY-0.18)

	// 3. Self-supporting 3-axle tarmac running gear (1 front steerable dolly axle + 2 rear tandem axles)
	frontAxleZ := halfL - 1.95
	rearAxleZs := []float64{-halfL + 1.35, -halfL + 2.60}
	mfltkAddBogieAxles(mats, []float64{frontAxleZ}, W*0.94, wheelR, tireW, frameY-0.12, false)
	mfltkAddBogieAxles(mats, rearAxleZs, W, wheelR, tireW, frameY-0.12, true)
	// Front turntable dolly ring
	mfltkAddCylinder(mats.baffle, [3]float64{0, frameY - 0.14, frontAxleZ}, [3]float64{0, frameY - 0.04, frontAxleZ}, 0.52, 20)

	// Compact auxiliary stabilizer jacks behind front dolly axle
	mfltkAddLandingGear(mats, frontAxleZ-1.05, railHalfX+0.14, frameY-0.08, 0.14, rng)

	// 4. Low-slung wide octagonal-oval aviation fuel tank (wing-clearance silhouette)
	tankZ0 := -halfL + 0.55
	tankZ1 := halfL - 1.15
	tankRx := W * 0.48
	tankRy := (H - (frameY + 0.20) - 0.30) * 0.50
	if tankRy < 0.65 {
		tankRy = 0.65
	}
	tankCY := frameY + 0.18 + tankRy
	domeDepth := 0.36

	mfltkAddEllipticalTank(mats.shell, tankZ0, tankZ1, tankCY, tankRx, tankRy, domeDepth, 16, 6)

	// 5 heavy military external baffle collars + tie-down lashing lugs
	numRings := 5
	for i := 0; i < numRings; i++ {
		t := float64(i) / float64(numRings-1)
		rz := tankZ0 + 0.45 + t*(tankZ1-tankZ0-0.90)
		mfltkAddEllipticalRing(mats.baffle, rz, tankCY, tankRx+0.036, tankRy+0.036, 0.11, 0.055, 16)
		saddleH := (tankCY - tankRy) - (frameY + railH*0.5) + 0.16
		if saddleH > 0.05 {
			mfltkAddBox(mats.baffle, [3]float64{0, frameY + railH*0.5 + saddleH*0.5 - 0.04, rz}, [3]float64{railHalfX*2 + 0.32, saddleH, 0.18})
		}
	}

	// Aviation fuel yellow-black tactical band + front/rear warning chevrons
	stripeLen := (tankZ1 - tankZ0) * 0.84
	stripeZC := 0.5 * (tankZ0 + tankZ1)
	for _, side := range []float64{-1, 1} {
		mfltkAddBox(mats.hazard, [3]float64{side * (tankRx + 0.014), tankCY, stripeZC}, [3]float64{0.02, 0.18, stripeLen})
	}

	// 5. Recessed top catwalk, dual guard rails & 3 low-profile aviation refueling hatches
	topY := tankCY + tankRy
	mfltkAddTopCatwalkAndDomes(mats, tankZ0+0.60, tankZ1-0.60, topY, 0.74, 3, true, rng)

	// 6. Rear elevated refueling pump deck & access ladder
	mfltkAddBox(mats.catwalk, [3]float64{0, frameY + 0.08, -halfL + 0.32}, [3]float64{W * 0.86, 0.06, 0.44})
	mfltkAddRearLadder(mats, -halfL+0.12, 0.52, topY+0.12, 0.46)

	// 7. Large military dual-reel manifold cabinet (+X) & fire extinguisher + grounding reel (-X)
	cabZ := -0.35
	mfltkAddManifoldCabinet(mats, railHalfX+0.28, frameY-0.30, cabZ, 2.70, 0.82, 0.62, 4, rng)
	// Dual side fire extinguisher cylinders on -X
	for i := 0; i < 2; i++ {
		ez := cabZ - 0.55 + float64(i)*0.42
		mfltkAddCylinder(mats.hazard, [3]float64{-railHalfX - 0.32, frameY - 0.32, ez}, [3]float64{-railHalfX - 0.32, frameY + 0.24, ez}, 0.10, 14)
		mfltkAddCylinder(mats.chrome, [3]float64{-railHalfX - 0.32, frameY + 0.24, ez}, [3]float64{-railHalfX - 0.32, frameY + 0.34, ez}, 0.035, 10)
	}
	mfltkAddSideHoseTubes(mats, -railHalfX-0.32, frameY-0.12, cabZ+0.95, 2.60, 0.10, 2)

	// 8. Rear bumper, lights, amber roof strobe beacon & placards
	mfltkAddRearBumperAndLights(mats, -halfL+0.10, W, frameY-0.22, 0.40)
	mfltkAddSideMarkerLights(mats, -halfL+0.45, halfL-1.15, W*0.49, frameY-0.02, topY-0.04, 4)
	mfltkAddHazardPlacards(mats, tankRx+0.024, tankCY, -halfL+0.12, tankCY-0.08, stripeZC)

	// Top amber airfield warning strobe beacon
	beaconZ := tankZ1 - 0.35
	mfltkAddCylinder(mats.frame, [3]float64{0, topY, beaconZ}, [3]float64{0, topY + 0.18, beaconZ}, 0.05, 12)
	mfltkAddCylinder(mats.markerLight, [3]float64{0, topY + 0.18, beaconZ}, [3]float64{0, topY + 0.34, beaconZ}, 0.085, 14)
}

// --- Style 3: Sci-Fi Pressurized Cryo-Propellant Multi-Sphere Hauler ---

func mfltkBuildCryo(mats *mfltkMatSet, L, W, H float64, rng *mfltkRNG) {
	halfL := L * 0.5
	wheelR := 0.54
	tireW := 0.30
	frameY := 1.24
	railHalfX := W * 0.28
	railH := 0.30

	// 1. Heavy reinforced sci-fi chassis rails & truss crossmembers
	mfltkAddChassisFrame(mats, -halfL+0.32, halfL-0.32, railHalfX, frameY, railH, 8)

	// 2. Front heavy coupler apron & kingpin
	apronZ := halfL - 1.15
	mfltkAddBox(mats.frame, [3]float64{0, frameY - 0.06, apronZ}, [3]float64{W * 0.76, 0.10, 1.85})
	mfltkAddCylinder(mats.chrome, [3]float64{0, frameY - 0.28, apronZ + 0.10}, [3]float64{0, frameY - 0.06, apronZ + 0.10}, 0.062, 14)

	// 3. Heavy front landing gear jacks (grounded)
	jackZ := halfL - 2.45
	mfltkAddLandingGear(mats, jackZ, railHalfX+0.16, frameY-0.08, 0.0, rng)

	// 4. Heavy tri-axle dual-wheel rear bogie (3 axles, 12 tires)
	axleZs := []float64{-halfL + 1.35, -halfL + 2.65, -halfL + 3.95}
	mfltkAddBogieAxles(mats, axleZs, W, wheelR, tireW, frameY-0.14, true)

	// 5. Three pressurized cryogenic propellant spheres in an armored truss cradle
	sphereR := math.Min(W*0.44, (H-frameY-0.55)*0.50)
	if sphereR < 0.95 {
		sphereR = 0.95
	}
	sphereCY := frameY + 0.22 + sphereR
	spacing := (L - 2.80) / 3.0
	if spacing < sphereR*2.08 {
		spacing = sphereR * 2.08
	}
	sphereZs := []float64{-spacing, 0.0, spacing}

	for _, sz := range sphereZs {
		// Pressurized sphere shell
		mfltkAddSphere(mats.shell, [3]float64{0, sphereCY, sz}, sphereR, 24, 16)
		// Equatorial baffle / weld collar ring (horizontal)
		mfltkAddTorus(mats.baffle, [3]float64{0, sphereCY, sz}, [3]float64{0, 1, 0}, sphereR+0.025, 0.052, 26, 10)
		// Circumferential vertical clamping ring (around Z axis)
		mfltkAddTorus(mats.baffle, [3]float64{0, sphereCY, sz}, [3]float64{0, 0, 1}, sphereR+0.032, 0.056, 26, 10)
		// Lower cradle struts anchoring sphere to chassis rails
		for _, sx := range []float64{-1, 1} {
			for _, dz := range []float64{-0.55, 0.55} {
				p0 := [3]float64{sx * railHalfX, frameY + railH*0.5, sz + dz}
				p1 := [3]float64{sx * sphereR * 0.72, sphereCY - sphereR*0.58, sz + dz*0.42}
				mfltkAddCylinder(mats.frame, p0, p1, 0.058, 10)
			}
		}
		// Top polar manhole / cryo-relief dome collar
		mfltkAddCylinder(mats.baffle, [3]float64{0, sphereCY + sphereR - 0.06, sz}, [3]float64{0, sphereCY + sphereR + 0.18, sz}, 0.34, 18)
		mfltkAddCylinder(mats.chrome, [3]float64{0, sphereCY + sphereR + 0.18, sz}, [3]float64{0, sphereCY + sphereR + 0.26, sz}, 0.28, 18)
		// Relief valve stack on each sphere dome
		mfltkAddCylinder(mats.chrome, [3]float64{0.18, sphereCY + sphereR + 0.10, sz}, [3]float64{0.18, sphereCY + sphereR + 0.36, sz}, 0.042, 10)
		mfltkAddTorus(mats.hazard, [3]float64{0.18, sphereCY + sphereR + 0.36, sz}, [3]float64{0, 1, 0}, 0.065, 0.015, 12, 8)
	}

	// Exoskeleton longitudinal truss rails along both sides of the sphere array
	trussX := sphereR + 0.14
	trussY0 := frameY + 0.18
	trussY1 := sphereCY + sphereR*0.42
	trussZ0 := sphereZs[0] - sphereR*0.82
	trussZ1 := sphereZs[2] + sphereR*0.82
	for _, sx := range []float64{-1, 1} {
		// Upper & lower longitudinal tubes
		mfltkAddCylinder(mats.frame, [3]float64{sx * trussX, trussY0, trussZ0}, [3]float64{sx * trussX, trussY0, trussZ1}, 0.062, 10)
		mfltkAddCylinder(mats.frame, [3]float64{sx * trussX, trussY1, trussZ0}, [3]float64{sx * trussX, trussY1, trussZ1}, 0.062, 10)
		// Vertical posts & diagonal truss braces
		posts := 7
		for i := 0; i < posts; i++ {
			t := float64(i) / float64(posts-1)
			pz := trussZ0 + t*(trussZ1-trussZ0)
			mfltkAddCylinder(mats.frame, [3]float64{sx * trussX, trussY0, pz}, [3]float64{sx * trussX, trussY1, pz}, 0.048, 8)
			if i+1 < posts {
				pzNext := trussZ0 + (float64(i+1)/float64(posts-1))*(trussZ1-trussZ0)
				if i%2 == 0 {
					mfltkAddCylinder(mats.baffle, [3]float64{sx * trussX, trussY0, pz}, [3]float64{sx * trussX, trussY1, pzNext}, 0.036, 8)
				} else {
					mfltkAddCylinder(mats.baffle, [3]float64{sx * trussX, trussY1, pz}, [3]float64{sx * trussX, trussY0, pzNext}, 0.036, 8)
				}
			}
		}
		// Cryo transfer manifold pipe linking spheres along outer flank
		pipeY := sphereCY - 0.18
		mfltkAddCylinder(mats.chrome, [3]float64{sx * (trussX - 0.10), pipeY, sphereZs[0]}, [3]float64{sx * (trussX - 0.10), pipeY, sphereZs[2]}, 0.068, 12)
		for _, sz := range sphereZs {
			mfltkAddCylinder(mats.chrome, [3]float64{sx * (trussX - 0.10), pipeY, sz}, [3]float64{sx * sphereR * 0.92, pipeY, sz}, 0.056, 10)
		}
		// Emissive cryo pressure status strip along upper truss
		mfltkAddBox(mats.markerLight, [3]float64{sx * (trussX + 0.045), trussY1, 0}, [3]float64{0.025, 0.055, (trussZ1 - trussZ0) * 0.72})
	}

	// 6. Elevated top catwalk bridge spanning across the 3 cryo spheres
	topY := sphereCY + sphereR + 0.24
	mfltkAddTopCatwalkAndDomes(mats, trussZ0+0.25, trussZ1-0.25, topY, 0.66, 0, true, rng)

	// 7. Rear access ladder up to top cryo service bridge
	mfltkAddRearLadder(mats, -halfL+0.14, 0.56, topY+0.12, 0.46)

	// 8. Side cryogenic hose-reel manifold cabinet & gauges (+X) and cryo coolant canisters (-X)
	cabZ := 0.85
	mfltkAddManifoldCabinet(mats, railHalfX+0.28, frameY-0.36, cabZ, 2.40, 0.80, 0.58, 4, rng)
	for i := 0; i < 3; i++ {
		cz := cabZ - 0.70 + float64(i)*0.70
		mfltkAddCylinder(mats.baffle, [3]float64{-railHalfX - 0.30, frameY - 0.34, cz}, [3]float64{-railHalfX - 0.30, frameY + 0.18, cz}, 0.15, 14)
		mfltkAddCylinder(mats.chrome, [3]float64{-railHalfX - 0.30, frameY + 0.18, cz}, [3]float64{-railHalfX - 0.30, frameY + 0.28, cz}, 0.045, 10)
	}

	// 9. Rear bumper, lights & hazard placards
	mfltkAddRearBumperAndLights(mats, -halfL+0.10, W, frameY-0.28, 0.44)
	mfltkAddSideMarkerLights(mats, -halfL+0.55, halfL-0.55, W*0.49, frameY-0.05, trussY1+0.06, 5)
	mfltkAddHazardPlacards(mats, trussX+0.06, sphereCY-0.28, -halfL+0.12, frameY+0.26, 0.0)
}

// --- Shared Structural Sub-Assemblies ---

func mfltkAddChassisFrame(mats *mfltkMatSet, z0, z1, railHalfX, frameY, railH float64, crossCount int) {
	length := z1 - z0
	zc := 0.5 * (z0 + z1)
	flangeW := 0.14
	flangeH := 0.036
	webW := 0.042
	webH := railH - 2*flangeH

	for _, sx := range []float64{-1, 1} {
		rx := sx * railHalfX
		// Top & bottom flanges + center web (I-beam)
		mfltkAddBox(mats.frame, [3]float64{rx, frameY + railH*0.5 - flangeH*0.5, zc}, [3]float64{flangeW, flangeH, length})
		mfltkAddBox(mats.frame, [3]float64{rx, frameY - railH*0.5 + flangeH*0.5, zc}, [3]float64{flangeW, flangeH, length})
		mfltkAddBox(mats.frame, [3]float64{rx, frameY, zc}, [3]float64{webW, webH, length})
	}

	// Transverse crossmembers
	if crossCount < 2 {
		crossCount = 2
	}
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		cz := z0 + t*length
		mfltkAddBox(mats.frame, [3]float64{0, frameY, cz}, [3]float64{railHalfX * 2.0, railH * 0.62, 0.10})
	}
}

func mfltkAddTowDrawbar(mats *mfltkMatSet, zFrame, zTip, halfX, y float64) {
	tip := [3]float64{0, y - 0.18, zTip - 0.14}
	for _, sx := range []float64{-1, 1} {
		p0 := [3]float64{sx * halfX, y, zFrame}
		mfltkAddCylinder(mats.frame, p0, tip, 0.048, 10)
	}
	// Cross brace on drawbar
	midZ := 0.5 * (zFrame + zTip - 0.14)
	mfltkAddCylinder(mats.frame, [3]float64{-halfX * 0.48, y - 0.09, midZ}, [3]float64{halfX * 0.48, y - 0.09, midZ}, 0.036, 8)
	// Pintle lunette eye ring
	mfltkAddTorus(mats.chrome, [3]float64{0, y - 0.18, zTip - 0.06}, [3]float64{0, 1, 0}, 0.085, 0.022, 16, 8)
}

func mfltkAddLandingGear(mats *mfltkMatSet, z, halfX, topY, footY float64, rng *mfltkRNG) {
	legH := topY - footY
	if legH < 0.25 {
		return
	}
	midY := footY + legH*0.48
	for _, sx := range []float64{-1, 1} {
		lx := sx * halfX
		// Upper outer square leg tube
		mfltkAddBox(mats.frame, [3]float64{lx, 0.5 * (midY + topY), z}, [3]float64{0.14, topY - midY, 0.14})
		// Lower inner telescoping chrome screw leg
		mfltkAddBox(mats.chrome, [3]float64{lx, 0.5 * (footY + 0.06 + midY), z}, [3]float64{0.10, midY - (footY + 0.06), 0.10})
		// Sand-shoe footpad
		mfltkAddBox(mats.frame, [3]float64{lx, footY + 0.03, z}, [3]float64{0.28, 0.06, 0.34})
		// Rearward diagonal stabilizer strut
		mfltkAddCylinder(mats.frame, [3]float64{lx, midY + 0.06, z}, [3]float64{lx, topY, z - 0.52}, 0.028, 8)
	}
	// Cross shaft & X-brace between legs
	mfltkAddCylinder(mats.chrome, [3]float64{-halfX, topY - 0.22, z}, [3]float64{halfX, topY - 0.22, z}, 0.028, 10)
	mfltkAddCylinder(mats.frame, [3]float64{-halfX, midY, z}, [3]float64{halfX, topY - 0.08, z}, 0.024, 8)
	mfltkAddCylinder(mats.frame, [3]float64{halfX, midY, z}, [3]float64{-halfX, topY - 0.08, z}, 0.024, 8)

	// Side gearbox & hand crank handle (+X side, slight angle variation from seed)
	crankAng := (rng.float64() - 0.5) * 0.8
	gx := halfX + 0.10
	gy := topY - 0.22
	mfltkAddBox(mats.cabinet, [3]float64{gx, gy, z}, [3]float64{0.10, 0.16, 0.16})
	armEnd := [3]float64{gx + 0.08, gy - 0.24*math.Cos(crankAng), z + 0.24*math.Sin(crankAng)}
	mfltkAddCylinder(mats.chrome, [3]float64{gx + 0.04, gy, z}, armEnd, 0.016, 8)
	mfltkAddCylinder(mats.rubber, armEnd, [3]float64{armEnd[0] + 0.12, armEnd[1], armEnd[2]}, 0.020, 8)
}

func mfltkAddBogieAxles(mats *mfltkMatSet, axleZs []float64, W, wheelR, tireW, frameBottomY float64, dual bool) {
	halfTrack := W*0.5 - tireW*0.52
	for _, az := range axleZs {
		// Solid axle beam
		mfltkAddCylinder(mats.frame, [3]float64{-halfTrack, wheelR, az}, [3]float64{halfTrack, wheelR, az}, 0.072, 12)
		// Air-ride suspension bellows & shock absorbers on both sides
		for _, sx := range []float64{-1, 1} {
			suspX := sx * (halfTrack - tireW*1.25)
			if !dual {
				suspX = sx * (halfTrack - tireW*0.85)
			}
			if frameBottomY > wheelR+0.12 {
				mfltkAddCylinder(mats.rubber, [3]float64{suspX, wheelR + 0.06, az - 0.16}, [3]float64{suspX, frameBottomY, az - 0.16}, 0.11, 12)
				mfltkAddCylinder(mats.chrome, [3]float64{suspX, wheelR + 0.06, az + 0.14}, [3]float64{suspX, frameBottomY, az + 0.14}, 0.032, 8)
			}
			// Outer tire
			mfltkAddWheel(mats, [3]float64{sx * halfTrack, wheelR, az}, wheelR, tireW, sx)
			// Inner dual tire
			if dual {
				innerX := sx * (halfTrack - tireW - 0.06)
				mfltkAddWheel(mats, [3]float64{innerX, wheelR, az}, wheelR, tireW, sx)
			}
		}
	}

	// Longitudinal fender / splash guard over bogie group
	if len(axleZs) > 0 {
		zMin, zMax := axleZs[0], axleZs[0]
		for _, az := range axleZs {
			if az < zMin {
				zMin = az
			}
			if az > zMax {
				zMax = az
			}
		}
		fenderL := (zMax - zMin) + wheelR*2.20
		fenderZC := 0.5 * (zMin + zMax)
		fenderW := tireW*2.25 + 0.08
		if !dual {
			fenderW = tireW + 0.12
		}
		fenderX := halfTrack - fenderW*0.5 + tireW*0.54
		fenderY := wheelR*2.0 + 0.08
		for _, sx := range []float64{-1, 1} {
			mfltkAddBox(mats.catwalk, [3]float64{sx * fenderX, fenderY, fenderZC}, [3]float64{fenderW, 0.035, fenderL})
			// Mudflap behind rear-most wheel
			mfltkAddBox(mats.rubber, [3]float64{sx * fenderX, wheelR * 0.85, zMin - wheelR - 0.12}, [3]float64{fenderW * 0.92, wheelR * 1.15, 0.024})
		}
	}
}

func mfltkAddWheel(mats *mfltkMatSet, center [3]float64, radius, width, sideSign float64) {
	segs := 24
	halfW := width * 0.5
	rimR := radius * 0.54
	bevelW := width * 0.14
	shoulderR := radius * 0.93

	// Revolved tire profile: (x offset along axle, radial distance)
	profile := [][2]float64{
		{-halfW, rimR},
		{-halfW, shoulderR},
		{-halfW + bevelW, radius},
		{halfW - bevelW, radius},
		{halfW, shoulderR},
		{halfW, rimR},
	}

	rings := make([][][3]float64, len(profile))
	for pi, pt := range profile {
		rings[pi] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			rings[pi][i] = [3]float64{
				center[0] + pt[0],
				center[1] + math.Cos(ang)*pt[1],
				center[2] + math.Sin(ang)*pt[1],
			}
		}
	}
	for pi := 0; pi+1 < len(profile); pi++ {
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			mats.rubber.addFlatQuad(rings[pi][i], rings[pi][in], rings[pi+1][in], rings[pi+1][i], 1.5)
		}
	}

	// Wheel rim disc & outer hub
	mfltkAddCylinder(mats.rim,
		[3]float64{center[0] - halfW*0.72, center[1], center[2]},
		[3]float64{center[0] + halfW*0.72, center[1], center[2]},
		rimR*1.01, 18)

	// Hub cap & lug ring on outward face
	hubX0 := center[0] + sideSign*halfW*0.68
	hubX1 := center[0] + sideSign*(halfW*0.92)
	mfltkAddCylinder(mats.chrome, [3]float64{hubX0, center[1], center[2]}, [3]float64{hubX1, center[1], center[2]}, rimR*0.36, 12)
	lugCount := 8
	lugR := rimR * 0.66
	for i := 0; i < lugCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(lugCount)
		ly := center[1] + math.Cos(ang)*lugR
		lz := center[2] + math.Sin(ang)*lugR
		mfltkAddCylinder(mats.chrome, [3]float64{hubX0, ly, lz}, [3]float64{hubX0 + sideSign*0.04, ly, lz}, 0.022, 6)
	}
}

func mfltkAddTopCatwalkAndDomes(mats *mfltkMatSet, z0, z1, topY, width float64, domeCount int, handrails bool, rng *mfltkRNG) {
	length := z1 - z0
	zc := 0.5 * (z0 + z1)
	halfW := width * 0.5

	// Twin longitudinal spill-coaming / catwalk curb rails
	for _, sx := range []float64{-1, 1} {
		mfltkAddBox(mats.baffle, [3]float64{sx * (halfW + 0.04), topY + 0.08, zc}, [3]float64{0.055, 0.16, length})
	}
	// Front & rear coaming end dams
	mfltkAddBox(mats.baffle, [3]float64{0, topY + 0.08, z0}, [3]float64{width + 0.12, 0.16, 0.055})
	mfltkAddBox(mats.baffle, [3]float64{0, topY + 0.08, z1}, [3]float64{width + 0.12, 0.16, 0.055})

	// Ribbed catwalk grating planks
	mfltkAddBox(mats.catwalk, [3]float64{0, topY + 0.03, zc}, [3]float64{width, 0.03, length})
	slatCount := int(length * 2.5)
	if slatCount < 8 {
		slatCount = 8
	}
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		sz := z0 + t*length
		mfltkAddBox(mats.catwalk, [3]float64{0, topY + 0.055, sz}, [3]float64{width * 0.92, 0.018, 0.055})
	}

	// Manhole hatch domes along the catwalk
	if domeCount > 0 {
		for i := 0; i < domeCount; i++ {
			t := (float64(i) + 0.5) / float64(domeCount)
			dz := z0 + 0.45 + t*(length-0.90)
			// Hatch collar & domed cover
			mfltkAddCylinder(mats.baffle, [3]float64{0, topY + 0.03, dz}, [3]float64{0, topY + 0.19, dz}, 0.24, 18)
			mfltkAddCylinder(mats.chrome, [3]float64{0, topY + 0.19, dz}, [3]float64{0, topY + 0.25, dz}, 0.26, 18)
			// Locking latch bar + pressure relief vent
			mfltkAddBox(mats.chrome, [3]float64{0, topY + 0.27, dz}, [3]float64{0.44, 0.03, 0.045})
			ventOff := (rng.float64() - 0.5) * 0.04
			mfltkAddCylinder(mats.chrome, [3]float64{0.14, topY + 0.24, dz + ventOff}, [3]float64{0.14, topY + 0.36, dz + ventOff}, 0.036, 10)
			mfltkAddTorus(mats.hazard, [3]float64{0.14, topY + 0.36, dz + ventOff}, [3]float64{0, 1, 0}, 0.05, 0.012, 10, 6)
		}
	}

	// Safety handrail stanchions & top rail
	if handrails {
		railH := 0.52
		postCount := 6
		for _, sx := range []float64{-1, 1} {
			rx := sx * (halfW + 0.05)
			mfltkAddCylinder(mats.catwalk, [3]float64{rx, topY + railH, z0}, [3]float64{rx, topY + railH, z1}, 0.020, 8)
			mfltkAddCylinder(mats.catwalk, [3]float64{rx, topY + railH*0.55, z0}, [3]float64{rx, topY + railH*0.55, z1}, 0.016, 8)
			for i := 0; i < postCount; i++ {
				t := float64(i) / float64(postCount-1)
				pz := z0 + t*length
				mfltkAddCylinder(mats.catwalk, [3]float64{rx, topY + 0.10, pz}, [3]float64{rx, topY + railH, pz}, 0.020, 8)
			}
		}
	}
}

func mfltkAddRearLadder(mats *mfltkMatSet, zRear, yBottom, yTop, width float64) {
	halfW := width * 0.5
	for _, sx := range []float64{-1, 1} {
		// Vertical side rails
		mfltkAddCylinder(mats.catwalk, [3]float64{sx * halfW, yBottom, zRear}, [3]float64{sx * halfW, yTop + 0.42, zRear}, 0.022, 10)
		// Top curved grab-handle return toward tank catwalk
		mfltkAddCylinder(mats.catwalk, [3]float64{sx * halfW, yTop + 0.42, zRear}, [3]float64{sx * halfW, yTop + 0.42, zRear + 0.34}, 0.022, 8)
		mfltkAddCylinder(mats.catwalk, [3]float64{sx * halfW, yTop + 0.42, zRear + 0.34}, [3]float64{sx * halfW, yTop + 0.06, zRear + 0.34}, 0.022, 8)
		// Standoff brackets into rear bulkhead
		for _, frac := range []float64{0.18, 0.52, 0.85} {
			by := yBottom + frac*(yTop-yBottom)
			mfltkAddCylinder(mats.frame, [3]float64{sx * halfW, by, zRear}, [3]float64{sx * halfW, by, zRear + 0.36}, 0.018, 8)
		}
	}

	// Horizontal ladder rungs
	rungSpacing := 0.30
	rungCount := int((yTop - yBottom) / rungSpacing)
	if rungCount < 4 {
		rungCount = 4
	}
	for i := 0; i <= rungCount; i++ {
		ry := yBottom + 0.14 + float64(i)*((yTop-yBottom-0.22)/float64(rungCount))
		mfltkAddCylinder(mats.chrome, [3]float64{-halfW, ry, zRear}, [3]float64{halfW, ry, zRear}, 0.015, 8)
	}
}

func mfltkAddManifoldCabinet(mats *mfltkMatSet, xInner, yBottom, zCenter, length, height, depth float64, valveCount int, rng *mfltkRNG) {
	xCenter := xInner + depth*0.5
	xOuter := xInner + depth
	yCenter := yBottom + height*0.5
	wall := 0.04

	// Cabinet back plate, top roof, bottom floor, and left/right end walls (recessed open operator bay)
	mfltkAddBox(mats.cabinet, [3]float64{xInner + wall*0.5, yCenter, zCenter}, [3]float64{wall, height, length})
	mfltkAddBox(mats.cabinet, [3]float64{xCenter, yBottom + height - wall*0.5, zCenter}, [3]float64{depth + 0.04, wall, length + 0.04})
	mfltkAddBox(mats.cabinet, [3]float64{xCenter, yBottom + wall*0.5, zCenter}, [3]float64{depth, wall, length})
	mfltkAddBox(mats.cabinet, [3]float64{xCenter, yCenter, zCenter - length*0.5 + wall*0.5}, [3]float64{depth, height, wall})
	mfltkAddBox(mats.cabinet, [3]float64{xCenter, yCenter, zCenter + length*0.5 - wall*0.5}, [3]float64{depth, height, wall})

	// Internal divider separating valve manifold bay (rear half) from hose reel bay (front half)
	divZ := zCenter + length*0.08
	mfltkAddBox(mats.cabinet, [3]float64{xCenter, yCenter, divZ}, [3]float64{depth - 0.04, height - wall*2, 0.03})

	// Valve manifold header pipe + discharge valves + pressure gauges (rear section)
	manZ0 := zCenter - length*0.44
	manZ1 := divZ - 0.10
	pipeX := xInner + depth*0.46
	pipeY := yBottom + height*0.46
	mfltkAddCylinder(mats.chrome, [3]float64{pipeX, pipeY, manZ0}, [3]float64{pipeX, pipeY, manZ1}, 0.048, 12)

	if valveCount < 2 {
		valveCount = 2
	}
	for i := 0; i < valveCount; i++ {
		t := (float64(i) + 0.5) / float64(valveCount)
		vz := manZ0 + t*(manZ1-manZ0)
		// Discharge stub outlet pointing outward (+X)
		mfltkAddCylinder(mats.chrome, [3]float64{pipeX, pipeY, vz}, [3]float64{xOuter - 0.06, pipeY - 0.08, vz}, 0.036, 10)
		// Vertical valve stem & red hazard handwheel
		stemH := 0.14 + (rng.float64()-0.5)*0.02
		mfltkAddCylinder(mats.chrome, [3]float64{pipeX + 0.06, pipeY, vz}, [3]float64{pipeX + 0.06, pipeY + stemH, vz}, 0.016, 8)
		mfltkAddTorus(mats.hazard, [3]float64{pipeX + 0.06, pipeY + stemH, vz}, [3]float64{0, 1, 0}, 0.068, 0.013, 12, 6)
		// Pressure gauge dial above valve
		gaugeY := yBottom + height*0.76 + (rng.float64()-0.5)*0.02
		mfltkAddCylinder(mats.chrome, [3]float64{xInner + 0.04, gaugeY, vz}, [3]float64{xInner + 0.14, gaugeY, vz}, 0.056, 14)
		mfltkAddCylinder(mats.hazard, [3]float64{xInner + 0.135, gaugeY, vz}, [3]float64{xInner + 0.155, gaugeY, vz}, 0.042, 12)
	}

	// Hose reel assembly in front half of cabinet
	reelZ := 0.5 * (divZ + zCenter + length*0.48)
	reelY := yCenter - 0.02
	reelX := xInner + depth*0.52
	reelR := math.Min(height*0.36, (zCenter+length*0.46-divZ)*0.40)
	if reelR < 0.16 {
		reelR = 0.16
	}
	// Reel flanged end plates
	for _, dx := range []float64{-0.16, 0.16} {
		mfltkAddCylinder(mats.baffle, [3]float64{reelX + dx - 0.015, reelY, reelZ}, [3]float64{reelX + dx + 0.015, reelY, reelZ}, reelR, 18)
	}
	// Central hub axle
	mfltkAddCylinder(mats.chrome, [3]float64{reelX - 0.20, reelY, reelZ}, [3]float64{reelX + 0.22, reelY, reelZ}, 0.045, 12)
	// Coiled rubber delivery hose wraps around the reel
	for c := -2; c <= 2; c++ {
		cx := reelX + float64(c)*0.056
		mfltkAddTorus(mats.rubber, [3]float64{cx, reelY, reelZ}, [3]float64{1, 0, 0}, reelR*0.74, 0.028, 18, 8)
	}
	// Brass/chrome refueling nozzle docked beside the reel
	mfltkAddCylinder(mats.chrome, [3]float64{xOuter - 0.08, yBottom + 0.14, reelZ + reelR*0.85}, [3]float64{xOuter - 0.08, yBottom + 0.42, reelZ + reelR*0.85}, 0.026, 10)
}

func mfltkAddSideHoseTubes(mats *mfltkMatSet, x, y, zCenter, length, radius float64, count int) {
	for i := 0; i < count; i++ {
		ty := y - float64(i)*(radius*2.25)
		z0 := zCenter - length*0.5
		z1 := zCenter + length*0.5
		mfltkAddCylinder(mats.baffle, [3]float64{x, ty, z0}, [3]float64{x, ty, z1}, radius, 14)
		// End caps
		mfltkAddCylinder(mats.chrome, [3]float64{x, ty, z0 - 0.04}, [3]float64{x, ty, z0 + 0.02}, radius*1.08, 14)
		mfltkAddCylinder(mats.chrome, [3]float64{x, ty, z1 - 0.02}, [3]float64{x, ty, z1 + 0.04}, radius*1.08, 14)
	}
}

func mfltkAddSideUnderrideGuards(mats *mfltkMatSet, z0, z1, halfX, y float64) {
	if z1 <= z0+0.4 {
		return
	}
	zc := 0.5 * (z0 + z1)
	length := z1 - z0
	for _, sx := range []float64{-1, 1} {
		// Skip right side where manifold cabinet sits if overlapping, keep full guard on left side
		if sx > 0 {
			continue
		}
		mfltkAddBox(mats.frame, [3]float64{sx * halfX, y, zc}, [3]float64{0.05, 0.10, length})
		mfltkAddBox(mats.frame, [3]float64{sx * halfX, y - 0.20, zc}, [3]float64{0.05, 0.10, length})
		for _, frac := range []float64{0.15, 0.50, 0.85} {
			pz := z0 + frac*length
			mfltkAddBox(mats.frame, [3]float64{sx * halfX, y + 0.12, pz}, [3]float64{0.05, 0.42, 0.06})
		}
	}
}

func mfltkAddRearBumperAndLights(mats *mfltkMatSet, zRear, W, frameY, guardY float64) {
	// Main rear underride guard bar & vertical hanger posts
	mfltkAddBox(mats.frame, [3]float64{0, guardY, zRear}, [3]float64{W * 0.88, 0.14, 0.12})
	for _, sx := range []float64{-1, 1} {
		mfltkAddBox(mats.frame, [3]float64{sx * W * 0.30, 0.5 * (guardY + frameY), zRear + 0.04}, [3]float64{0.09, frameY - guardY, 0.09})
		// Rubber dock bump pads
		mfltkAddBox(mats.rubber, [3]float64{sx * W * 0.38, guardY, zRear - 0.08}, [3]float64{0.12, 0.16, 0.06})
	}

	// Rear light bar housing above underride guard
	lightY := frameY - 0.02
	mfltkAddBox(mats.frame, [3]float64{0, lightY, zRear + 0.04}, [3]float64{W * 0.90, 0.18, 0.12})
	// Triple red tail/brake lamp pods on left & right
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 3; i++ {
			lx := sx * (W*0.42 - float64(i)*0.14)
			mfltkAddCylinder(mats.tailLight, [3]float64{lx, lightY, zRear - 0.04}, [3]float64{lx, lightY, zRear + 0.02}, 0.048, 12)
		}
	}
	// Center 3-lamp DOT identification bar
	for i := -1; i <= 1; i++ {
		mfltkAddCylinder(mats.tailLight, [3]float64{float64(i) * 0.14, lightY + 0.02, zRear - 0.04}, [3]float64{float64(i) * 0.14, lightY + 0.02, zRear + 0.02}, 0.028, 10)
	}
}

func mfltkAddSideMarkerLights(mats *mfltkMatSet, z0, z1, halfX, lowerY, upperY float64, count int) {
	if count < 2 {
		count = 2
	}
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < count; i++ {
			t := float64(i) / float64(count-1)
			lz := z0 + t*(z1-z0)
			mfltkAddBox(mats.markerLight, [3]float64{sx * halfX, lowerY, lz}, [3]float64{0.036, 0.055, 0.11})
		}
		// Upper corner clearance markers at front & rear
		mfltkAddBox(mats.markerLight, [3]float64{sx * (halfX - 0.16), upperY, z1}, [3]float64{0.06, 0.06, 0.09})
		mfltkAddBox(mats.tailLight, [3]float64{sx * (halfX - 0.16), upperY, z0}, [3]float64{0.06, 0.06, 0.09})
	}
}

func mfltkAddHazardPlacards(mats *mfltkMatSet, sideX, sideY, rearZ, rearY, sideZ float64) {
	// Diamond HAZMAT placards on both flanks and rear bulkhead
	for _, sx := range []float64{-1, 1} {
		mfltkAddDiamondPlacardX(mats.cabinet, [3]float64{sx * (sideX - 0.005), sideY, sideZ}, 0.22, sx)
		mfltkAddDiamondPlacardX(mats.hazard, [3]float64{sx * (sideX + 0.006), sideY, sideZ}, 0.18, sx)
	}
	mfltkAddDiamondPlacardZ(mats.cabinet, [3]float64{-0.52, rearY, rearZ + 0.04}, 0.22, -1)
	mfltkAddDiamondPlacardZ(mats.hazard, [3]float64{-0.52, rearY, rearZ + 0.03}, 0.18, -1)
}

// --- Geometry Primitives ---

func mfltkAddBox(sub *mfltkSubmesh, center, size [3]float64) {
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

	sub.addFlatQuad(p001, p101, p111, p011, 1.0) // +Z
	sub.addFlatQuad(p100, p000, p010, p110, 1.0) // -Z
	sub.addFlatQuad(p101, p100, p110, p111, 1.0) // +X
	sub.addFlatQuad(p000, p001, p011, p010, 1.0) // -X
	sub.addFlatQuad(p011, p111, p110, p010, 1.0) // +Y
	sub.addFlatQuad(p000, p100, p101, p001, 1.0) // -Y
}

func mfltkAddDiamondPlacardX(sub *mfltkSubmesh, center [3]float64, radius, normalSign float64) {
	t := 0.012
	x0 := center[0] - t*0.5
	x1 := center[0] + t*0.5
	top := [2]float64{center[1] + radius, center[2]}
	right := [2]float64{center[1], center[2] + radius}
	bot := [2]float64{center[1] - radius, center[2]}
	left := [2]float64{center[1], center[2] - radius}

	if normalSign >= 0 {
		sub.addFlatQuad(
			[3]float64{x1, top[0], top[1]},
			[3]float64{x1, left[0], left[1]},
			[3]float64{x1, bot[0], bot[1]},
			[3]float64{x1, right[0], right[1]},
			1.0,
		)
	} else {
		sub.addFlatQuad(
			[3]float64{x0, top[0], top[1]},
			[3]float64{x0, right[0], right[1]},
			[3]float64{x0, bot[0], bot[1]},
			[3]float64{x0, left[0], left[1]},
			1.0,
		)
	}
}

func mfltkAddDiamondPlacardZ(sub *mfltkSubmesh, center [3]float64, radius, normalSign float64) {
	t := 0.012
	z0 := center[2] - t*0.5
	z1 := center[2] + t*0.5
	top := [2]float64{center[0], center[1] + radius}
	right := [2]float64{center[0] + radius, center[1]}
	bot := [2]float64{center[0], center[1] - radius}
	left := [2]float64{center[0] - radius, center[1]}

	if normalSign >= 0 {
		sub.addFlatQuad(
			[3]float64{top[0], top[1], z1},
			[3]float64{left[0], left[1], z1},
			[3]float64{bot[0], bot[1], z1},
			[3]float64{right[0], right[1], z1},
			1.0,
		)
	} else {
		sub.addFlatQuad(
			[3]float64{top[0], top[1], z0},
			[3]float64{right[0], right[1], z0},
			[3]float64{bot[0], bot[1], z0},
			[3]float64{left[0], left[1], z0},
			1.0,
		)
	}
}

func mfltkAddCylinder(sub *mfltkSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 || radius <= 1e-9 {
		return
	}
	axis := mfltkSub3(p1, p0)
	length := mfltkLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mfltkBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		norms[i] = mfltkNorm3(n)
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

func mfltkAddEllipticalTank(sub *mfltkSubmesh, z0, z1, cy, rx, ry, domeDepth float64, radialSegs, domeSteps int) {
	if radialSegs < 8 {
		radialSegs = 8
	}
	if domeSteps < 3 {
		domeSteps = 3
	}
	bodyZ0 := z0 + domeDepth
	bodyZ1 := z1 - domeDepth
	if bodyZ1 <= bodyZ0 {
		bodyZ0 = 0.5*(z0+z1) - 0.1
		bodyZ1 = 0.5*(z0+z1) + 0.1
	}

	type mfltkSlice struct {
		z  float64
		sx float64
		sy float64
	}
	slices := make([]mfltkSlice, 0, domeSteps*2+2)
	// Rear dome (z0 -> bodyZ0)
	for i := 1; i <= domeSteps; i++ {
		ang := float64(i) * (math.Pi * 0.5) / float64(domeSteps)
		slices = append(slices, mfltkSlice{
			z:  bodyZ0 - domeDepth*math.Cos(ang),
			sx: rx * math.Sin(ang),
			sy: ry * math.Sin(ang),
		})
	}
	// Front dome (bodyZ1 -> z1)
	for i := 0; i < domeSteps; i++ {
		ang := float64(i) * (math.Pi * 0.5) / float64(domeSteps)
		slices = append(slices, mfltkSlice{
			z:  bodyZ1 + domeDepth*math.Sin(ang),
			sx: rx * math.Cos(ang),
			sy: ry * math.Cos(ang),
		})
	}

	rings := make([][][3]float64, len(slices))
	norms := make([][][3]float64, len(slices))
	for si, sl := range slices {
		rings[si] = make([][3]float64, radialSegs)
		norms[si] = make([][3]float64, radialSegs)
		// Approximate longitudinal normal slope for dome curvature
		nz := 0.0
		if sl.z < bodyZ0 {
			nz = -(bodyZ0 - sl.z) / (domeDepth + 1e-6)
		} else if sl.z > bodyZ1 {
			nz = (sl.z - bodyZ1) / (domeDepth + 1e-6)
		}
		for i := 0; i < radialSegs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rings[si][i] = [3]float64{sl.sx * ca, cy + sl.sy*sa, sl.z}
			norms[si][i] = mfltkNorm3([3]float64{ca / (rx + 1e-6), sa / (ry + 1e-6), nz * 0.85 / (math.Min(rx, ry) + 1e-6)})
		}
	}

	// Stitch rings
	for si := 0; si+1 < len(slices); si++ {
		v0 := float64(si) / float64(len(slices)-1)
		v1 := float64(si+1) / float64(len(slices)-1)
		for i := 0; i < radialSegs; i++ {
			in := (i + 1) % radialSegs
			u0 := float64(i) / float64(radialSegs)
			u1 := float64(i+1) / float64(radialSegs)
			a := sub.addVertex(rings[si][i], norms[si][i], [2]float64{u0, v0})
			b := sub.addVertex(rings[si][in], norms[si][in], [2]float64{u1, v0})
			c := sub.addVertex(rings[si+1][in], norms[si+1][in], [2]float64{u1, v1})
			d := sub.addVertex(rings[si+1][i], norms[si+1][i], [2]float64{u0, v1})
			sub.addTri(a, c, d)
			sub.addTri(a, b, c)
		}
	}

	// Rear & front polar end caps
	rearPole := [3]float64{0, cy, z0}
	frontPole := [3]float64{0, cy, z1}
	firstRing := rings[0]
	lastRing := rings[len(rings)-1]
	for i := 0; i < radialSegs; i++ {
		in := (i + 1) % radialSegs
		sub.addFlatTri(rearPole, firstRing[in], firstRing[i], 1.0)
		sub.addFlatTri(frontPole, lastRing[i], lastRing[in], 1.0)
	}
}

func mfltkAddEllipticalRing(sub *mfltkSubmesh, zc, cy, rx, ry, width, thickness float64, segs int) {
	halfW := width * 0.5
	inRx := rx - thickness
	inRy := ry - thickness
	if inRx <= 0.05 || inRy <= 0.05 {
		return
	}

	outer0 := make([][3]float64, segs)
	outer1 := make([][3]float64, segs)
	inner0 := make([][3]float64, segs)
	inner1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		outer0[i] = [3]float64{rx * ca, cy + ry*sa, zc - halfW}
		outer1[i] = [3]float64{rx * ca, cy + ry*sa, zc + halfW}
		inner0[i] = [3]float64{inRx * ca, cy + inRy*sa, zc - halfW}
		inner1[i] = [3]float64{inRx * ca, cy + inRy*sa, zc + halfW}
	}

	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		// Outer rim
		sub.addFlatQuad(outer0[i], outer0[in], outer1[in], outer1[i], 1.0)
		// Rear flange (-Z)
		sub.addFlatQuad(inner0[i], inner0[in], outer0[in], outer0[i], 1.0)
		// Front flange (+Z)
		sub.addFlatQuad(outer1[i], outer1[in], inner1[in], inner1[i], 1.0)
	}
}

func mfltkAddSphere(sub *mfltkSubmesh, center [3]float64, radius float64, slices, stacks int) {
	if slices < 8 || stacks < 4 || radius <= 1e-9 {
		return
	}
	for st := 0; st < stacks; st++ {
		phi0 := math.Pi * float64(st) / float64(stacks)
		phi1 := math.Pi * float64(st+1) / float64(stacks)
		y0, r0 := math.Cos(phi0), math.Sin(phi0)
		y1, r1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)

		for sl := 0; sl < slices; sl++ {
			th0 := 2 * math.Pi * float64(sl) / float64(slices)
			th1 := 2 * math.Pi * float64(sl+1) / float64(slices)
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)

			n00 := [3]float64{r0 * math.Cos(th0), y0, r0 * math.Sin(th0)}
			n10 := [3]float64{r0 * math.Cos(th1), y0, r0 * math.Sin(th1)}
			n01 := [3]float64{r1 * math.Cos(th0), y1, r1 * math.Sin(th0)}
			n11 := [3]float64{r1 * math.Cos(th1), y1, r1 * math.Sin(th1)}

			p00 := [3]float64{center[0] + radius*n00[0], center[1] + radius*n00[1], center[2] + radius*n00[2]}
			p10 := [3]float64{center[0] + radius*n10[0], center[1] + radius*n10[1], center[2] + radius*n10[2]}
			p01 := [3]float64{center[0] + radius*n01[0], center[1] + radius*n01[1], center[2] + radius*n01[2]}
			p11 := [3]float64{center[0] + radius*n11[0], center[1] + radius*n11[1], center[2] + radius*n11[2]}

			if st > 0 && !mfltkDegenerateTri(p00, p10, p11) {
				i0 := sub.addVertex(p00, n00, [2]float64{u0, v0})
				i1 := sub.addVertex(p10, n10, [2]float64{u1, v0})
				i2 := sub.addVertex(p11, n11, [2]float64{u1, v1})
				sub.addTri(i0, i1, i2)
			}
			if st+1 < stacks && !mfltkDegenerateTri(p00, p11, p01) {
				i0 := sub.addVertex(p00, n00, [2]float64{u0, v0})
				i1 := sub.addVertex(p11, n11, [2]float64{u1, v1})
				i2 := sub.addVertex(p01, n01, [2]float64{u0, v1})
				sub.addTri(i0, i1, i2)
			}
		}
	}
}

func mfltkAddTorus(sub *mfltkSubmesh, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	dir := mfltkNorm3(axis)
	u, v := mfltkBasis(dir)

	gridP := make([][][3]float64, majorSegs)
	gridN := make([][][3]float64, majorSegs)
	for i := 0; i < majorSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		ringC := [3]float64{
			center[0] + radDir[0]*majorR,
			center[1] + radDir[1]*majorR,
			center[2] + radDir[2]*majorR,
		}
		gridP[i] = make([][3]float64, minorSegs)
		gridN[i] = make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mfltkNorm3([3]float64{
				radDir[0]*cp + dir[0]*sp,
				radDir[1]*cp + dir[1]*sp,
				radDir[2]*cp + dir[2]*sp,
			})
			gridN[i][j] = n
			gridP[i][j] = [3]float64{
				ringC[0] + n[0]*minorR,
				ringC[1] + n[1]*minorR,
				ringC[2] + n[2]*minorR,
			}
		}
	}

	for i := 0; i < majorSegs; i++ {
		in := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			a := sub.addVertex(gridP[i][j], gridN[i][j], [2]float64{u0, v0})
			b := sub.addVertex(gridP[in][j], gridN[in][j], [2]float64{u1, v0})
			c := sub.addVertex(gridP[in][jn], gridN[in][jn], [2]float64{u1, v1})
			d := sub.addVertex(gridP[i][jn], gridN[i][jn], [2]float64{u0, v1})
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
}

// --- Math & Utilities ---

func mfltkBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mfltkNorm3(mfltkCross3(up, dir))
	v := mfltkNorm3(mfltkCross3(dir, u))
	return u, v
}

func mfltkSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfltkCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfltkLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mfltkNorm3(v [3]float64) [3]float64 {
	l := mfltkLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mfltkDegenerateTri(a, b, c [3]float64) bool {
	return mfltkLen3(mfltkCross3(mfltkSub3(b, a), mfltkSub3(c, a))) < 1e-11
}

func mfltkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mfltkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfltkCleanZero(v[0]), mfltkCleanZero(v[1]), mfltkCleanZero(v[2])}
}

type mfltkRNG struct {
	state uint64
}

func mfltkNewRNG(seed int64) *mfltkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mfltkRNG{state: s}
}

func (r *mfltkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfltkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mfltkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtanktruck-*.tmp")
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
