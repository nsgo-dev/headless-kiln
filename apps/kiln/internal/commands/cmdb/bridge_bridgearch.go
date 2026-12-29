package cmdb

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

// mbrgaCommand builds the stone-viaduct, steel, taiko-timber, medieval, taiko-footbridge and venetian styles of kiln gen mesh bridge, the models kiln gen mesh bridgearch made before it was merged into bridge.
var mbrgaCommand = &clikit.Command{
	Name:   "bridge",
	Define: mbrgaDefine,
}

const (
	mbrgaDefaultStyle = "stone"
	mbrgaDefaultSeed  = int64(1)
	mbrgaMinArches    = 1
	mbrgaMaxArches    = 6
)

type mbrgaOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Arches   int
	Material string
	Lit      bool
	Seed     int64
}

type mbrgaReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Arches      int        `json:"arches"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbrgaResult struct {
	clikit.Result
	mbrgaReport
}

func mbrgaStyleDefaults(style string) (length, width, height float64, arches int, mat string) {
	switch style {
	case "steel":
		return 26.0, 6.4, 7.2, 1, "riveted"
	case "timber":
		return 14.0, 3.6, 3.8, 1, "vermilion"
	default: // stone
		return 24.0, 5.4, 6.2, 3, "granite"
	}
}

func mbrgaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		arches   int
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbrgaDefaultStyle, "bridge `style`: stone, steel, timber, or one of "+strings.Join(mabgStyleNames, ", ")+", the medieval stone humpback, Japanese taiko-bashi and Venetian marble canal footbridges")
	fs.Float64Var(&length, "length", 0, "overall bridge `length` along X in meters (0 uses style default; 4..30, default 10, with "+strings.Join(mabgStyleNames, ", ")+")")
	fs.Float64Var(&width, "width", 0, "roadway `width` along Z in meters (0 uses style default; 1.2..10, default 3.2, with "+strings.Join(mabgStyleNames, ", ")+")")
	fs.Float64Var(&height, "height", 0, "bridge `height` along Y in meters (0 uses style default; 1.2..10, default 3.2, with "+strings.Join(mabgStyleNames, ", ")+")")
	fs.IntVar(&arches, "arches", 0, "arch span `count` (1..6; 0 uses style default)")
	fs.StringVar(&material, "material", "", "material `preset`: granite, sandstone, weathered, riveted, rusted, vermilion, or cedar (empty uses style default)")
	fs.BoolVar(&lit, "lit", false, "add bridge lanterns with warm emissive glow (default true with "+strings.Join(mabgStyleNames, ", ")+")")
	fs.Int64Var(&seed, "seed", mbrgaDefaultSeed, "deterministic PRNG `seed` for masonry, plank, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bridge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mabgStyleValues[style]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return mabgRun(a, set, mabgArgs{style: style, length: length, width: width, height: height, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch style {
		case "stone", "steel", "timber":
		default:
			return clikit.Usagef("-style must be stone, steel, timber, or %s, got %q", strings.Join(mabgStyleNames, ", "), style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			switch material {
			case "granite", "sandstone", "weathered", "riveted", "rusted", "vermilion", "cedar":
			default:
				return clikit.Usagef("-material must be granite, sandstone, weathered, riveted, rusted, vermilion, or cedar, got %q", material)
			}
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
		if arches != 0 && (arches < mbrgaMinArches || arches > mbrgaMaxArches) {
			return clikit.Usagef("-arches must be 0 or in [%d, %d], got %d", mbrgaMinArches, mbrgaMaxArches, arches)
		}

		opts := mbrgaOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Arches:   arches,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mbrgaWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrgaResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "bridge"},
			mbrgaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, arches=%d, lit=%t, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Arches, rep.Lit, rep.Length, rep.Width, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material Palette & Submesh Accumulators ---

type mbrgaMatSpec struct {
	color     [3]float64
	roughness float32
	metallic  float32
}

type mbrgaPalette struct {
	primary      mbrgaMatSpec
	secondary    mbrgaMatSpec
	deck         mbrgaMatSpec
	pier         mbrgaMatSpec
	accent       mbrgaMatSpec
	lanternMetal mbrgaMatSpec
	lanternGlow  [3]float64
}

func mbrgaMakePalette(style, matPreset string) mbrgaPalette {
	p := mbrgaPalette{
		primary:      mbrgaMatSpec{color: mbrgaHexRGB(0x8c, 0x8a, 0x82), roughness: 0.86, metallic: 0.02},
		secondary:    mbrgaMatSpec{color: mbrgaHexRGB(0xa6, 0xa0, 0x93), roughness: 0.80, metallic: 0.03},
		deck:         mbrgaMatSpec{color: mbrgaHexRGB(0x64, 0x62, 0x5d), roughness: 0.90, metallic: 0.02},
		pier:         mbrgaMatSpec{color: mbrgaHexRGB(0x6e, 0x6d, 0x68), roughness: 0.88, metallic: 0.02},
		accent:       mbrgaMatSpec{color: mbrgaHexRGB(0x3a, 0x3d, 0x42), roughness: 0.52, metallic: 0.78},
		lanternMetal: mbrgaMatSpec{color: mbrgaHexRGB(0x26, 0x29, 0x2e), roughness: 0.48, metallic: 0.82},
		lanternGlow:  mbrgaHexRGB(0xff, 0xc8, 0x68),
	}

	switch matPreset {
	case "sandstone":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0xc4, 0xa4, 0x76), roughness: 0.88, metallic: 0.02}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0xd8, 0xba, 0x8a), roughness: 0.82, metallic: 0.02}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x9a, 0x82, 0x62), roughness: 0.92, metallic: 0.02}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0xa6, 0x89, 0x60), roughness: 0.90, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0x46, 0x3e, 0x36), roughness: 0.56, metallic: 0.70}
	case "weathered":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0x6e, 0x73, 0x67), roughness: 0.92, metallic: 0.02}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0x82, 0x86, 0x78), roughness: 0.88, metallic: 0.02}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x52, 0x56, 0x4d), roughness: 0.94, metallic: 0.02}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0x4c, 0x53, 0x48), roughness: 0.94, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0x3a, 0x40, 0x3c), roughness: 0.64, metallic: 0.62}
	case "riveted":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0x4a, 0x56, 0x62), roughness: 0.44, metallic: 0.84}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0x34, 0x3d, 0x47), roughness: 0.48, metallic: 0.86}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x36, 0x38, 0x3c), roughness: 0.86, metallic: 0.06}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0x84, 0x82, 0x7c), roughness: 0.88, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0x68, 0x72, 0x7c), roughness: 0.36, metallic: 0.88}
		p.lanternGlow = mbrgaHexRGB(0xff, 0xd8, 0x86)
	case "rusted":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0x7c, 0x42, 0x2c), roughness: 0.74, metallic: 0.56}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0x5a, 0x30, 0x22), roughness: 0.78, metallic: 0.52}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x3e, 0x3b, 0x38), roughness: 0.90, metallic: 0.06}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0x76, 0x72, 0x6a), roughness: 0.90, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0x8e, 0x52, 0x36), roughness: 0.68, metallic: 0.60}
		p.lanternGlow = mbrgaHexRGB(0xff, 0xb8, 0x56)
	case "vermilion":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0xb8, 0x26, 0x1e), roughness: 0.30, metallic: 0.06}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0x3e, 0x28, 0x1c), roughness: 0.68, metallic: 0.04}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x8c, 0x64, 0x42), roughness: 0.78, metallic: 0.02}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0x74, 0x72, 0x6c), roughness: 0.88, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0xc8, 0x9c, 0x42), roughness: 0.28, metallic: 0.88}
		p.lanternMetal = mbrgaMatSpec{color: mbrgaHexRGB(0x36, 0x24, 0x18), roughness: 0.62, metallic: 0.08}
		p.lanternGlow = mbrgaHexRGB(0xff, 0xd4, 0x82)
	case "cedar":
		p.primary = mbrgaMatSpec{color: mbrgaHexRGB(0x84, 0x56, 0x34), roughness: 0.72, metallic: 0.03}
		p.secondary = mbrgaMatSpec{color: mbrgaHexRGB(0x4c, 0x32, 0x20), roughness: 0.76, metallic: 0.03}
		p.deck = mbrgaMatSpec{color: mbrgaHexRGB(0x9a, 0x72, 0x4c), roughness: 0.80, metallic: 0.02}
		p.pier = mbrgaMatSpec{color: mbrgaHexRGB(0x6e, 0x6c, 0x66), roughness: 0.88, metallic: 0.02}
		p.accent = mbrgaMatSpec{color: mbrgaHexRGB(0x72, 0x68, 0x4c), roughness: 0.38, metallic: 0.82}
		p.lanternMetal = mbrgaMatSpec{color: mbrgaHexRGB(0x44, 0x30, 0x22), roughness: 0.68, metallic: 0.06}
		p.lanternGlow = mbrgaHexRGB(0xff, 0xd0, 0x7c)
	default: // granite
		if style == "steel" {
			p.primary.metallic = 0.72
			p.primary.roughness = 0.48
		}
	}

	return p
}

func mbrgaHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbrgaSRGBToLinear(float64(r) / 255.0),
		mbrgaSRGBToLinear(float64(g) / 255.0),
		mbrgaSRGBToLinear(float64(b) / 255.0),
	}
}

func mbrgaSRGBToLinear(c float64) float64 {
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

type mbrgaSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbrgaSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mbrgaNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mbrgaSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbrgaSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mbrgaSub3(p1, p0)
	e2 := mbrgaSub3(p2, p0)
	n := mbrgaCross3(e1, e2)
	if mbrgaLen3(n) < 1e-11 {
		e2 = mbrgaSub3(p3, p0)
		n = mbrgaCross3(e1, e2)
	}
	if mbrgaLen3(n) < 1e-11 {
		return
	}
	n = mbrgaNorm3(n)
	uLen := mbrgaLen3(e1) * uvScale
	vLen := mbrgaLen3(mbrgaSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mbrgaDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mbrgaDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

func (s *mbrgaSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mbrgaDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mbrgaSub3(p1, p0)
	e2 := mbrgaSub3(p2, p0)
	n := mbrgaNorm3(mbrgaCross3(e1, e2))
	uLen := mbrgaLen3(e1) * uvScale
	vLen := mbrgaLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0.5 * uLen, vLen})
	s.addTri(i0, i1, i2)
}

type mbrgaMatSet struct {
	primary      *mbrgaSubmesh
	secondary    *mbrgaSubmesh
	deck         *mbrgaSubmesh
	pier         *mbrgaSubmesh
	accent       *mbrgaSubmesh
	lanternMetal *mbrgaSubmesh
	lanternGlow  *mbrgaSubmesh
}

func mbrgaNewMatSet() *mbrgaMatSet {
	return &mbrgaMatSet{
		primary:      &mbrgaSubmesh{},
		secondary:    &mbrgaSubmesh{},
		deck:         &mbrgaSubmesh{},
		pier:         &mbrgaSubmesh{},
		accent:       &mbrgaSubmesh{},
		lanternMetal: &mbrgaSubmesh{},
		lanternGlow:  &mbrgaSubmesh{},
	}
}

func (m *mbrgaMatSet) all() []*mbrgaSubmesh {
	return []*mbrgaSubmesh{
		m.primary, m.secondary, m.deck, m.pier, m.accent, m.lanternMetal, m.lanternGlow,
	}
}

// --- Build & GLB Export ---

func mbrgaBuild(opts mbrgaOptions) (*scenemodel.Built, mbrgaReport, error) {
	defL, defW, defH, defArches, defMat := mbrgaStyleDefaults(opts.Style)
	length := opts.Length
	if length <= 0 {
		length = defL
	}
	width := opts.Width
	if width <= 0 {
		width = defW
	}
	height := opts.Height
	if height <= 0 {
		height = defH
	}
	arches := opts.Arches
	if arches <= 0 {
		arches = defArches
	}
	matPreset := opts.Material
	if matPreset == "" {
		matPreset = defMat
	}

	rng := mbrgaNewRNG(opts.Seed)
	mats := mbrgaNewMatSet()

	switch opts.Style {
	case "steel":
		mbrgaBuildSteel(mats, length, width, height, arches, opts.Lit, rng)
	case "timber":
		mbrgaBuildTimber(mats, length, width, height, arches, opts.Lit, rng)
	default:
		mbrgaBuildStone(mats, length, width, height, arches, opts.Lit, rng)
	}

	mbrgaGroundAndCenter(mats)

	pal := mbrgaMakePalette(opts.Style, matPreset)
	glowEm := 0.0
	if opts.Lit {
		glowEm = 3.2
	}

	type mbrgaMatDef struct {
		sub *mbrgaSubmesh
		mat scenemodel.Material
	}
	matDefs := []mbrgaMatDef{
		{
			sub: mats.primary,
			mat: scenemodel.Material{
				Name:      "bridgearch_primary",
				BaseColor: math3d.Vec4{X: float32(pal.primary.color[0]), Y: float32(pal.primary.color[1]), Z: float32(pal.primary.color[2]), W: 1},
				Roughness: pal.primary.roughness,
				Metallic:  pal.primary.metallic,
			},
		},
		{
			sub: mats.secondary,
			mat: scenemodel.Material{
				Name:      "bridgearch_secondary",
				BaseColor: math3d.Vec4{X: float32(pal.secondary.color[0]), Y: float32(pal.secondary.color[1]), Z: float32(pal.secondary.color[2]), W: 1},
				Roughness: pal.secondary.roughness,
				Metallic:  pal.secondary.metallic,
			},
		},
		{
			sub: mats.deck,
			mat: scenemodel.Material{
				Name:      "bridgearch_deck",
				BaseColor: math3d.Vec4{X: float32(pal.deck.color[0]), Y: float32(pal.deck.color[1]), Z: float32(pal.deck.color[2]), W: 1},
				Roughness: pal.deck.roughness,
				Metallic:  pal.deck.metallic,
			},
		},
		{
			sub: mats.pier,
			mat: scenemodel.Material{
				Name:      "bridgearch_pier",
				BaseColor: math3d.Vec4{X: float32(pal.pier.color[0]), Y: float32(pal.pier.color[1]), Z: float32(pal.pier.color[2]), W: 1},
				Roughness: pal.pier.roughness,
				Metallic:  pal.pier.metallic,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "bridgearch_accent",
				BaseColor: math3d.Vec4{X: float32(pal.accent.color[0]), Y: float32(pal.accent.color[1]), Z: float32(pal.accent.color[2]), W: 1},
				Roughness: pal.accent.roughness,
				Metallic:  pal.accent.metallic,
			},
		},
		{
			sub: mats.lanternMetal,
			mat: scenemodel.Material{
				Name:      "bridgearch_lantern_frame",
				BaseColor: math3d.Vec4{X: float32(pal.lanternMetal.color[0]), Y: float32(pal.lanternMetal.color[1]), Z: float32(pal.lanternMetal.color[2]), W: 1},
				Roughness: pal.lanternMetal.roughness,
				Metallic:  pal.lanternMetal.metallic,
			},
		},
		{
			sub: mats.lanternGlow,
			mat: scenemodel.Material{
				Name:      "bridgearch_lantern_glow",
				BaseColor: math3d.Vec4{X: float32(pal.lanternGlow[0]), Y: float32(pal.lanternGlow[1]), Z: float32(pal.lanternGlow[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.lanternGlow[0] * glowEm), Y: float32(pal.lanternGlow[1] * glowEm), Z: float32(pal.lanternGlow[2] * glowEm)},
				Roughness: 0.18,
				Metallic:  0.04,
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
	node := scene3d.NewNode("bridgearch")
	if err := root.AddChild(node); err != nil {
		return nil, mbrgaReport{}, fmt.Errorf("gen mesh bridge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bridgearch": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bridgearch",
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

	rep := mbrgaReport{
		Style:       opts.Style,
		Material:    matPreset,
		Length:      mbrgaCleanZero(bMax[0] - bMin[0]),
		Width:       mbrgaCleanZero(bMax[2] - bMin[2]),
		Height:      mbrgaCleanZero(bMax[1] - bMin[1]),
		Arches:      arches,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mbrgaCleanVec3(bMin),
		BoundsMax:   mbrgaCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbrgaWriteGLB(outPath string, opts mbrgaOptions) (mbrgaReport, error) {
	built, rep, err := mbrgaBuild(opts)
	if err != nil {
		return mbrgaReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrgaReport{}, fmt.Errorf("gen mesh bridge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrgaReport{}, fmt.Errorf("gen mesh bridge: mkdir: %w", err)
	}
	if err := mbrgaWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrgaReport{}, fmt.Errorf("gen mesh bridge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbrgaGroundAndCenter(mats *mbrgaMatSet) {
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

// --- Style 1: Medieval Masonry Stone Viaduct Arch Bridge ---

func mbrgaBuildStone(mats *mbrgaMatSet, length, width, height float64, arches int, lit bool, rng *mbrgaRNG) {
	halfL := length * 0.5
	halfW := width * 0.5
	deckY := height * 0.80
	parapetH := math.Max(0.85, height*0.17)
	parapetT := math.Max(0.28, width*0.065)

	abutmentW := math.Max(1.1, length*0.07)
	pierW := math.Max(0.85, math.Min(1.6, length/float64(arches)*0.18))
	if arches == 1 {
		pierW = 0
	}
	totalClear := length - 2*abutmentW - float64(arches-1)*pierW
	if totalClear < float64(arches)*1.5 {
		abutmentW = length * 0.05
		pierW = length * 0.08 / float64(arches)
		totalClear = length - 2*abutmentW - float64(arches-1)*pierW
	}
	spanClear := totalClear / float64(arches)
	archRx := spanClear * 0.5
	springY := deckY * 0.36
	archRy := math.Min(archRx*0.92, (deckY-springY)*0.78)
	if archRy < 0.6 {
		archRy = 0.6
	}

	// End abutments with splayed wing walls and plinth footings.
	for _, sign := range []float64{-1, 1} {
		abX := sign * (halfL - abutmentW*0.5)
		mbrgaAddBox(mats.pier, [3]float64{abX, deckY * 0.5, 0}, [3]float64{abutmentW, deckY, width * 1.04})
		mbrgaAddBox(mats.pier, [3]float64{abX, 0.22, 0}, [3]float64{abutmentW + 0.28, 0.44, width*1.04 + 0.32})
		// Approach wing pilasters.
		wingX := sign * (halfL - abutmentW*0.18)
		for _, zSign := range []float64{-1, 1} {
			mbrgaAddBox(mats.primary, [3]float64{wingX, deckY * 0.52, zSign * (halfW + 0.12)}, [3]float64{abutmentW * 0.42, deckY * 1.04, 0.24})
		}
	}

	// Intermediate masonry piers with triangular upstream/downstream buttress cutwaters.
	pierCenters := make([]float64, 0, arches+1)
	pierCenters = append(pierCenters, -halfL+abutmentW*0.5)
	for i := 1; i < arches; i++ {
		px := -halfL + abutmentW + float64(i)*spanClear + (float64(i)-0.5)*pierW
		pierCenters = append(pierCenters, px)
		mbrgaAddStonePierWithCutwater(mats, px, pierW, width, deckY, springY, rng)
	}
	pierCenters = append(pierCenters, halfL-abutmentW*0.5)

	// Arches: barrel vault soffit, radial voussoir masonry rings, keystone, and spandrel walls.
	vaultSegs := 18
	voussoirCount := 15
	voussoirThick := math.Max(0.24, math.Min(0.45, archRy*0.18))
	for i := 0; i < arches; i++ {
		spanCenterX := -halfL + abutmentW + float64(i)*(spanClear+pierW) + archRx
		mbrgaAddStoneArchSpan(mats, spanCenterX, archRx, archRy, springY, deckY, width, vaultSegs, voussoirCount, voussoirThick, rng)
	}

	// Continuous horizontal stringcourse cornice molding just below deck on both sides.
	corniceH := math.Max(0.14, height*0.028)
	for _, zSign := range []float64{-1, 1} {
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY - corniceH*0.5, zSign * (halfW + 0.08)}, [3]float64{length + 0.16, corniceH, 0.22})
		mbrgaAddBox(mats.accent, [3]float64{0, deckY - corniceH - 0.04, zSign * (halfW + 0.03)}, [3]float64{length + 0.06, 0.08, 0.10})
	}

	// Roadway deck: crowned flagstone surface with raised side curbs.
	roadW := width - 2*parapetT
	deckThick := 0.24
	mbrgaAddBox(mats.deck, [3]float64{0, deckY + deckThick*0.5 - 0.04, 0}, [3]float64{length, deckThick, roadW})
	// Subtle roadway crown strip down center.
	mbrgaAddBox(mats.deck, [3]float64{0, deckY + deckThick - 0.02, 0}, [3]float64{length, 0.05, roadW * 0.55})
	// Side stone curbs.
	curbW := math.Max(0.24, roadW*0.08)
	curbH := 0.16
	for _, zSign := range []float64{-1, 1} {
		cz := zSign * (halfW - parapetT - curbW*0.5)
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY + deckThick*0.5 + curbH*0.5, cz}, [3]float64{length, curbH, curbW})
	}

	// Side stone parapets with beveled coping stones and subtle ashlar courses.
	for _, zSign := range []float64{-1, 1} {
		pz := zSign * (halfW - parapetT*0.5)
		mbrgaAddBox(mats.primary, [3]float64{0, deckY + parapetH*0.5, pz}, [3]float64{length, parapetH, parapetT})
		// Overhanging coping cap along top of parapet.
		copingH := 0.13
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY + parapetH + copingH*0.5, pz}, [3]float64{length + 0.08, copingH, parapetT + 0.12})
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY + parapetH + copingH + 0.03, pz}, [3]float64{length, 0.06, parapetT - 0.02})
	}

	// Pier refuge pilasters and end bollards along parapets.
	for idx, px := range pierCenters {
		pilW := math.Max(0.55, pierW*0.62)
		if idx == 0 || idx == len(pierCenters)-1 {
			pilW = math.Max(0.62, abutmentW*0.48)
		}
		pilH := parapetH + 0.24
		for _, zSign := range []float64{-1, 1} {
			pz := zSign * (halfW - parapetT*0.45)
			mbrgaAddBox(mats.secondary, [3]float64{px, deckY + pilH*0.5, pz}, [3]float64{pilW, pilH, parapetT + 0.18})
			mbrgaAddBox(mats.accent, [3]float64{px, deckY + pilH + 0.06, pz}, [3]float64{pilW + 0.12, 0.12, parapetT + 0.28})
			if lit {
				mbrgaAddStoneLantern(mats, [3]float64{px, deckY + pilH + 0.12, pz}, 1.0)
			}
		}
	}
}

func mbrgaAddStonePierWithCutwater(mats *mbrgaMatSet, px, pierW, width, deckY, springY float64, rng *mbrgaRNG) {
	halfW := width * 0.5
	// Stepped base plinth footing.
	mbrgaAddBox(mats.pier, [3]float64{px, 0.22, 0}, [3]float64{pierW + 0.34, 0.44, width + 0.36})
	// Main pier shaft up to deck.
	mbrgaAddBox(mats.pier, [3]float64{px, deckY * 0.5, 0}, [3]float64{pierW, deckY, width})
	// Impost capital ledge at arch springing line.
	mbrgaAddBox(mats.secondary, [3]float64{px, springY, 0}, [3]float64{pierW + 0.18, 0.20, width + 0.16})

	// Triangular upstream (+Z) and downstream (-Z) buttress cutwaters (starlings).
	cutH := springY + (deckY-springY)*0.48
	cutProtrude := math.Max(0.65, pierW*0.78)
	halfP := pierW * 0.46
	capH := math.Max(0.45, cutProtrude*0.55)
	_ = rng

	for _, zSign := range []float64{-1, 1} {
		zBase := zSign * halfW
		zTip := zSign * (halfW + cutProtrude)
		// Cutwater plinth base.
		mbrgaAddTriPrismY(mats.pier,
			[2]float64{px - halfP - 0.10, zBase},
			[2]float64{px + halfP + 0.10, zBase},
			[2]float64{px, zTip + zSign*0.14},
			0, 0.44, zSign > 0)
		// Cutwater vertical triangular buttress shaft.
		mbrgaAddTriPrismY(mats.pier,
			[2]float64{px - halfP, zBase},
			[2]float64{px + halfP, zBase},
			[2]float64{px, zTip},
			0.44, cutH, zSign > 0)
		// Sloped triangular stone cap roof on cutwater.
		mbrgaAddSlopedCutwaterCap(mats.secondary, px, halfP+0.04, zBase, zTip+zSign*0.04, cutH, cutH+capH, zSign > 0)
	}
}

func mbrgaAddStoneArchSpan(mats *mbrgaMatSet, cx, rx, ry, springY, deckY, width float64, vaultSegs, voussoirs int, vThick float64, rng *mbrgaRNG) {
	halfW := width * 0.5
	spandrelDepth := math.Max(0.32, width*0.14)

	// Inner barrel vault soffit and spandrel fill.
	for i := 0; i < vaultSegs; i++ {
		t0 := math.Pi * float64(i) / float64(vaultSegs)
		t1 := math.Pi * float64(i+1) / float64(vaultSegs)
		// t=0 is left (-rx), t=pi is right (+rx).
		x0 := cx - rx*math.Cos(t0)
		y0 := springY + ry*math.Sin(t0)
		x1 := cx - rx*math.Cos(t1)
		y1 := springY + ry*math.Sin(t1)

		// Barrel vault underside (intrados) facing downward.
		p00 := [3]float64{x0, y0, -halfW}
		p10 := [3]float64{x1, y1, -halfW}
		p11 := [3]float64{x1, y1, halfW}
		p01 := [3]float64{x0, y0, halfW}
		mats.pier.addFlatQuad(p00, p10, p11, p01, 0.5)

		// Spandrel wall front (+Z) and back (-Z) faces between arch curve and deckY.
		// Front (+Z) face: normal +Z.
		f0 := [3]float64{x0, y0, halfW}
		f1 := [3]float64{x1, y1, halfW}
		f2 := [3]float64{x1, deckY, halfW}
		f3 := [3]float64{x0, deckY, halfW}
		mats.primary.addFlatQuad(f0, f1, f2, f3, 0.5)

		// Back (-Z) face: normal -Z.
		b0 := [3]float64{x1, y1, -halfW}
		b1 := [3]float64{x0, y0, -halfW}
		b2 := [3]float64{x0, deckY, -halfW}
		b3 := [3]float64{x1, deckY, -halfW}
		mats.primary.addFlatQuad(b0, b1, b2, b3, 0.5)

		// Top closure strip of spandrel under deck (prevents light leaks).
		_ = spandrelDepth
	}

	// Radial voussoir masonry ring on both faces, with oversized keystone at crown.
	midIdx := voussoirs / 2
	for i := 0; i < voussoirs; i++ {
		t0 := math.Pi * float64(i) / float64(voussoirs)
		t1 := math.Pi * float64(i+1) / float64(voussoirs)
		isKeystone := i == midIdx

		extraH := 0.0
		protrude := 0.07
		if isKeystone {
			extraH = vThick * 0.45
			protrude = 0.14
		} else {
			extraH = (rng.float64() - 0.5) * vThick * 0.14
			protrude += (rng.float64() - 0.5) * 0.02
		}

		// Slight bevel gap between adjacent voussoirs.
		dt := (t1 - t0) * 0.06
		a0 := t0 + dt
		a1 := t1 - dt

		ix0, iy0 := cx-rx*math.Cos(a0), springY+ry*math.Sin(a0)
		ix1, iy1 := cx-rx*math.Cos(a1), springY+ry*math.Sin(a1)
		ox0, oy0 := cx-(rx+vThick+extraH)*math.Cos(a0), springY+(ry+vThick+extraH)*math.Sin(a0)
		ox1, oy1 := cx-(rx+vThick+extraH)*math.Cos(a1), springY+(ry+vThick+extraH)*math.Sin(a1)

		// Clamp outer top below deckY + 0.06.
		if oy0 > deckY+0.06 {
			oy0 = deckY + 0.06
		}
		if oy1 > deckY+0.06 {
			oy1 = deckY + 0.06
		}

		target := mats.secondary
		if isKeystone {
			target = mats.secondary
		}
		for _, zSign := range []float64{-1, 1} {
			zIn := zSign * (halfW - 0.04)
			zOut := zSign * (halfW + protrude)
			mbrgaAddWedgeQuadZ(target,
				[2]float64{ix0, iy0}, [2]float64{ix1, iy1},
				[2]float64{ox1, oy1}, [2]float64{ox0, oy0},
				zIn, zOut)
		}
	}
}

func mbrgaAddStoneLantern(mats *mbrgaMatSet, base [3]float64, scale float64) {
	postH := 1.15 * scale
	// Iron base collar and shaft.
	mbrgaAddCylinder(mats.lanternMetal, base, [3]float64{base[0], base[1] + 0.12*scale, base[2]}, 0.11*scale, 8)
	mbrgaAddCylinder(mats.lanternMetal, [3]float64{base[0], base[1] + 0.10*scale, base[2]}, [3]float64{base[0], base[1] + postH, base[2]}, 0.045*scale, 8)
	// Decorative collar ring.
	mbrgaAddCylinder(mats.lanternMetal, [3]float64{base[0], base[1] + postH*0.88, base[2]}, [3]float64{base[0], base[1] + postH*0.96, base[2]}, 0.08*scale, 8)

	// Hexagonal lantern cage & warm emissive glass core.
	cageBot := base[1] + postH
	cageH := 0.36 * scale
	mbrgaAddBox(mats.lanternMetal, [3]float64{base[0], cageBot + 0.02*scale, base[2]}, [3]float64{0.26 * scale, 0.04 * scale, 0.26 * scale})
	mbrgaAddCylinder(mats.lanternGlow, [3]float64{base[0], cageBot + 0.04*scale, base[2]}, [3]float64{base[0], cageBot + cageH - 0.02*scale, base[2]}, 0.10*scale, 6)
	// Four corner mullions around glass.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mx := base[0] + sx*0.11*scale
			mz := base[2] + sz*0.11*scale
			mbrgaAddBox(mats.lanternMetal, [3]float64{mx, cageBot + cageH*0.5, mz}, [3]float64{0.025 * scale, cageH, 0.025 * scale})
		}
	}
	// Pyramidal hood cap & finial.
	capY := cageBot + cageH
	mbrgaAddBox(mats.lanternMetal, [3]float64{base[0], capY + 0.02*scale, base[2]}, [3]float64{0.34 * scale, 0.04 * scale, 0.34 * scale})
	mbrgaAddCone(mats.lanternMetal, [3]float64{base[0], capY + 0.04*scale, base[2]}, 0.17*scale, 0.16*scale, 6)
	mbrgaAddCylinder(mats.lanternMetal, [3]float64{base[0], capY + 0.18*scale, base[2]}, [3]float64{base[0], capY + 0.28*scale, base[2]}, 0.018*scale, 6)
}

// --- Style 2: Industrial Riveted Steel Truss Arch Span ---

func mbrgaBuildSteel(mats *mbrgaMatSet, length, width, height float64, arches int, lit bool, rng *mbrgaRNG) {
	halfL := length * 0.5
	halfW := width * 0.5
	deckY := height * 0.78
	railH := math.Max(1.05, height*0.16)
	girderH := math.Max(0.45, height*0.075)
	girderZ := halfW - 0.22

	abutmentW := math.Max(1.4, length*0.075)
	pierW := math.Max(1.1, math.Min(1.9, length/float64(arches)*0.14))
	if arches == 1 {
		pierW = 0
	}
	totalClear := length - 2*abutmentW - float64(arches-1)*pierW
	if totalClear < float64(arches)*2.0 {
		abutmentW = length * 0.05
		pierW = length * 0.07 / float64(arches)
		totalClear = length - 2*abutmentW - float64(arches-1)*pierW
	}
	spanClear := totalClear / float64(arches)
	springY := math.Max(1.1, deckY*0.24)
	archRise := (deckY - girderH - 0.18) - springY
	if archRise < 1.0 {
		archRise = 1.0
	}
	ribDepth := math.Max(0.42, math.Min(0.90, archRise*0.20))

	// Concrete/granite abutments with beveled cutwaters and steel bearing shoes.
	pierCenters := make([]float64, 0, arches+1)
	for _, sign := range []float64{-1, 1} {
		abX := sign * (halfL - abutmentW*0.5)
		mbrgaAddBox(mats.pier, [3]float64{abX, deckY * 0.5, 0}, [3]float64{abutmentW, deckY, width * 1.06})
		mbrgaAddBox(mats.pier, [3]float64{abX, 0.24, 0}, [3]float64{abutmentW + 0.36, 0.48, width*1.06 + 0.36})
		// Abutment coping cap.
		mbrgaAddBox(mats.pier, [3]float64{abX, deckY + 0.06, 0}, [3]float64{abutmentW + 0.12, 0.12, width*1.06 + 0.12})
	}
	pierCenters = append(pierCenters, -halfL+abutmentW*0.5)
	for i := 1; i < arches; i++ {
		px := -halfL + abutmentW + float64(i)*spanClear + (float64(i)-0.5)*pierW
		pierCenters = append(pierCenters, px)
		mbrgaAddSteelPierWithCutwater(mats, px, pierW, width, deckY-girderH, springY)
	}
	pierCenters = append(pierCenters, halfL-abutmentW*0.5)

	// Open-spandrel twin steel truss arch ribs + diagonal cross-bracing + spandrel columns.
	panels := 12
	if spanClear > 18 {
		panels = 16
	}
	for i := 0; i < arches; i++ {
		xStart := -halfL + abutmentW + float64(i)*(spanClear+pierW)
		xEnd := xStart + spanClear
		mbrgaAddSteelTrussSpan(mats, xStart, xEnd, springY, archRise, ribDepth, deckY-girderH, girderZ, panels, rng)
	}

	// Longitudinal riveted steel plate girders along both sides.
	for _, zSign := range []float64{-1, 1} {
		gz := zSign * girderZ
		// Main web plate.
		mbrgaAddBox(mats.primary, [3]float64{0, deckY - girderH*0.5, gz}, [3]float64{length, girderH, 0.10})
		// Top and bottom flanges.
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY - 0.04, gz}, [3]float64{length, 0.08, 0.28})
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY - girderH + 0.04, gz}, [3]float64{length, 0.08, 0.28})
		// Vertical web stiffeners and rivet bands along girder.
		stiffCount := int(math.Max(8, math.Round(length/1.6)))
		for s := 0; s <= stiffCount; s++ {
			sx := -halfL + length*float64(s)/float64(stiffCount)
			mbrgaAddBox(mats.accent, [3]float64{sx, deckY - girderH*0.5, gz + zSign*0.07}, [3]float64{0.07, girderH - 0.14, 0.06})
		}
	}

	// Transverse steel floor beams underneath deck.
	floorBeams := int(math.Max(8, math.Round(length/1.8)))
	for b := 0; b <= floorBeams; b++ {
		bx := -halfL + length*float64(b)/float64(floorBeams)
		mbrgaAddBox(mats.secondary, [3]float64{bx, deckY - girderH*0.42, 0}, [3]float64{0.16, girderH * 0.55, girderZ * 2})
	}

	// Roadway asphalt/steel-plate deck slab and raised curbs.
	deckThick := 0.22
	mbrgaAddBox(mats.deck, [3]float64{0, deckY + deckThick*0.5 - 0.06, 0}, [3]float64{length, deckThick, width - 0.28})
	curbW := 0.36
	curbH := 0.18
	for _, zSign := range []float64{-1, 1} {
		cz := zSign * (halfW - curbW*0.5 - 0.06)
		mbrgaAddBox(mats.pier, [3]float64{0, deckY + deckThick*0.5 + curbH*0.5 - 0.04, cz}, [3]float64{length, curbH, curbW})
	}

	// Riveted steel side balustrades / guardrails with X-bracing panels.
	stanchionCount := int(math.Max(10, math.Round(length/1.6)))
	for _, zSign := range []float64{-1, 1} {
		rz := zSign * (halfW - 0.12)
		// Top, middle, and bottom continuous rails.
		mbrgaAddBox(mats.primary, [3]float64{0, deckY + railH, rz}, [3]float64{length, 0.08, 0.10})
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY + railH*0.52, rz}, [3]float64{length, 0.05, 0.06})
		mbrgaAddBox(mats.secondary, [3]float64{0, deckY + 0.22, rz}, [3]float64{length, 0.06, 0.08})

		for s := 0; s <= stanchionCount; s++ {
			sx := -halfL + length*float64(s)/float64(stanchionCount)
			mbrgaAddBox(mats.secondary, [3]float64{sx, deckY + railH*0.5, rz}, [3]float64{0.08, railH, 0.08})
			if s < stanchionCount {
				sxNext := -halfL + length*float64(s+1)/float64(stanchionCount)
				mbrgaAddStrut(mats.accent,
					[3]float64{sx, deckY + 0.24, rz},
					[3]float64{sxNext, deckY + railH - 0.06, rz}, 0.032)
				mbrgaAddStrut(mats.accent,
					[3]float64{sxNext, deckY + 0.24, rz},
					[3]float64{sx, deckY + railH - 0.06, rz}, 0.032)
			}
		}
	}

	// Riveted steel end pylons & pier standards with optional industrial lanterns.
	for _, px := range pierCenters {
		for _, zSign := range []float64{-1, 1} {
			pz := zSign * (halfW - 0.12)
			mbrgaAddBox(mats.secondary, [3]float64{px, deckY + railH*0.58, pz}, [3]float64{0.34, railH * 1.16, 0.34})
			mbrgaAddBox(mats.accent, [3]float64{px, deckY + railH*1.16 + 0.04, pz}, [3]float64{0.40, 0.08, 0.40})
			if lit {
				mbrgaAddSteelLantern(mats, [3]float64{px, deckY + railH*1.16 + 0.08, pz}, -zSign)
			}
		}
	}
}

func mbrgaAddSteelPierWithCutwater(mats *mbrgaMatSet, px, pierW, width, topY, springY float64) {
	halfW := width * 0.5
	mbrgaAddBox(mats.pier, [3]float64{px, 0.24, 0}, [3]float64{pierW + 0.36, 0.48, width + 0.38})
	mbrgaAddBox(mats.pier, [3]float64{px, topY * 0.5, 0}, [3]float64{pierW, topY, width})
	mbrgaAddBox(mats.secondary, [3]float64{px, springY, 0}, [3]float64{pierW + 0.24, 0.22, width + 0.14})

	cutH := springY + (topY-springY)*0.35
	cutProtrude := math.Max(0.70, pierW*0.75)
	halfP := pierW * 0.45
	for _, zSign := range []float64{-1, 1} {
		zBase := zSign * halfW
		zTip := zSign * (halfW + cutProtrude)
		mbrgaAddTriPrismY(mats.pier,
			[2]float64{px - halfP, zBase},
			[2]float64{px + halfP, zBase},
			[2]float64{px, zTip},
			0.0, cutH, zSign > 0)
		mbrgaAddSlopedCutwaterCap(mats.pier, px, halfP+0.04, zBase, zTip+zSign*0.04, cutH, cutH+0.42, zSign > 0)
	}
}

func mbrgaAddSteelTrussSpan(mats *mbrgaMatSet, x0, x1, springY, archRise, ribDepth, girderBotY, girderZ float64, panels int, rng *mbrgaRNG) {
	span := x1 - x0
	lowerPts := make([][2]float64, panels+1)
	upperPts := make([][2]float64, panels+1)
	for i := 0; i <= panels; i++ {
		u := float64(i) / float64(panels) // 0..1
		x := x0 + u*span
		// Parabolic arch profile: 4*u*(1-u) peaks at 1.0 at u=0.5.
		parab := 4.0 * u * (1.0 - u)
		yLow := springY + archRise*parab
		// Taper rib depth slightly toward crown like classic riveted steel truss arches.
		localDepth := ribDepth * (1.0 - 0.22*parab)
		yHigh := yLow + localDepth
		if yHigh > girderBotY {
			yHigh = girderBotY
		}
		lowerPts[i] = [2]float64{x, yLow}
		upperPts[i] = [2]float64{x, yHigh}
	}

	chordT := math.Max(0.14, span*0.008)
	braceT := math.Max(0.08, chordT*0.58)
	_ = rng

	for _, zSign := range []float64{-1, 1} {
		rz := zSign * girderZ
		// Steel bearing shoes at both springings.
		for _, endX := range []float64{x0, x1} {
			mbrgaAddBox(mats.secondary, [3]float64{endX, springY, rz}, [3]float64{0.42, 0.36, 0.38})
		}

		for i := 0; i < panels; i++ {
			l0 := [3]float64{lowerPts[i][0], lowerPts[i][1], rz}
			l1 := [3]float64{lowerPts[i+1][0], lowerPts[i+1][1], rz}
			u0 := [3]float64{upperPts[i][0], upperPts[i][1], rz}
			u1 := [3]float64{upperPts[i+1][0], upperPts[i+1][1], rz}

			// Lower & upper arch chords.
			mbrgaAddStrut(mats.primary, l0, l1, chordT)
			mbrgaAddStrut(mats.primary, u0, u1, chordT*0.92)

			// Vertical web post and X-bracing diagonals inside the arch rib.
			mbrgaAddStrut(mats.secondary, l0, u0, braceT)
			mbrgaAddStrut(mats.accent, l0, u1, braceT*0.85)
			mbrgaAddStrut(mats.accent, u0, l1, braceT*0.85)

			// Gusset plate at panel node.
			mbrgaAddBox(mats.accent, l0, [3]float64{chordT * 1.4, chordT * 1.4, chordT * 1.18})
		}
		// Final web post.
		mbrgaAddStrut(mats.secondary,
			[3]float64{lowerPts[panels][0], lowerPts[panels][1], rz},
			[3]float64{upperPts[panels][0], upperPts[panels][1], rz}, braceT)

		// Vertical spandrel columns rising from upper arch chord to girder bottom.
		for i := 1; i < panels; i++ {
			ux, uy := upperPts[i][0], upperPts[i][1]
			colH := girderBotY - uy
			if colH > 0.16 {
				mbrgaAddBox(mats.secondary, [3]float64{ux, uy + colH*0.5, rz}, [3]float64{chordT * 0.95, colH, chordT * 0.95})
				// Top & bottom gusset flanges.
				mbrgaAddBox(mats.accent, [3]float64{ux, uy + 0.08, rz}, [3]float64{chordT * 1.5, 0.16, chordT * 1.25})
				mbrgaAddBox(mats.accent, [3]float64{ux, girderBotY - 0.08, rz}, [3]float64{chordT * 1.5, 0.16, chordT * 1.25})
			}
		}
	}

	// Lateral wind cross-bracing between front (+girderZ) and back (-girderZ) arch ribs.
	for i := 1; i < panels; i++ {
		lx, ly := lowerPts[i][0], lowerPts[i][1]
		mbrgaAddStrut(mats.secondary, [3]float64{lx, ly, -girderZ}, [3]float64{lx, ly, girderZ}, braceT)
		if i < panels-1 {
			nx, ny := lowerPts[i+1][0], lowerPts[i+1][1]
			mbrgaAddStrut(mats.accent, [3]float64{lx, ly, -girderZ}, [3]float64{nx, ny, girderZ}, braceT*0.75)
			mbrgaAddStrut(mats.accent, [3]float64{lx, ly, girderZ}, [3]float64{nx, ny, -girderZ}, braceT*0.75)
		}
		// Sway bracing between spandrel columns where tall enough.
		ux, uy := upperPts[i][0], upperPts[i][1]
		colH := girderBotY - uy
		if colH > 1.2 {
			mbrgaAddStrut(mats.accent, [3]float64{ux, uy + 0.15, -girderZ}, [3]float64{ux, girderBotY - 0.15, girderZ}, braceT*0.75)
			mbrgaAddStrut(mats.accent, [3]float64{ux, uy + 0.15, girderZ}, [3]float64{ux, girderBotY - 0.15, -girderZ}, braceT*0.75)
		}
	}
}

func mbrgaAddSteelLantern(mats *mbrgaMatSet, base [3]float64, inwardZ float64) {
	poleH := 2.10
	// Tapered riveted steel lamp standard.
	mbrgaAddCylinder(mats.lanternMetal, base, [3]float64{base[0], base[1] + 0.25, base[2]}, 0.09, 8)
	mbrgaAddCylinder(mats.lanternMetal, [3]float64{base[0], base[1] + 0.22, base[2]}, [3]float64{base[0], base[1] + poleH, base[2]}, 0.045, 8)
	// Gooseneck curved bracket extending slightly over roadway.
	armTip := [3]float64{base[0], base[1] + poleH + 0.18, base[2] + inwardZ*0.48}
	armMid := [3]float64{base[0], base[1] + poleH + 0.26, base[2] + inwardZ*0.24}
	mbrgaAddStrut(mats.lanternMetal, [3]float64{base[0], base[1] + poleH, base[2]}, armMid, 0.05)
	mbrgaAddStrut(mats.lanternMetal, armMid, armTip, 0.045)
	// Industrial shade hood & warm glowing globe.
	mbrgaAddCone(mats.lanternMetal, [3]float64{armTip[0], armTip[1] - 0.08, armTip[2]}, 0.20, 0.12, 10)
	mbrgaAddCylinder(mats.lanternGlow, [3]float64{armTip[0], armTip[1] - 0.24, armTip[2]}, [3]float64{armTip[0], armTip[1] - 0.06, armTip[2]}, 0.10, 10)
}

// --- Style 3: Japanese Lacquered Timber Taiko-Bashi Moon Bridge ---

func mbrgaBuildTimber(mats *mbrgaMatSet, length, width, height float64, arches int, lit bool, rng *mbrgaRNG) {
	halfL := length * 0.5
	halfW := width * 0.5
	railH := math.Max(0.92, height*0.24)
	deckBaseY := math.Max(0.55, height*0.18)
	archCrownY := height - railH - 0.28
	if archCrownY < deckBaseY+0.8 {
		archCrownY = deckBaseY + 0.8
	}
	archRise := archCrownY - deckBaseY

	abutmentW := math.Max(0.85, length*0.06)
	spanLen := (length - 2*abutmentW) / float64(arches)

	// Deck profile height function along X: smooth drum-bridge arch per span.
	deckYAt := func(x float64) float64 {
		rel := x + halfL - abutmentW
		if rel <= 0 || rel >= length-2*abutmentW {
			return deckBaseY
		}
		idx := int(math.Floor(rel / spanLen))
		if idx >= arches {
			idx = arches - 1
		}
		u := (rel - float64(idx)*spanLen) / spanLen
		return deckBaseY + archRise*math.Sin(math.Pi*u)
	}

	// Stone foundation abutments at both ends with gentle approach steps.
	for _, sign := range []float64{-1, 1} {
		abX := sign * (halfL - abutmentW*0.5)
		mbrgaAddBox(mats.pier, [3]float64{abX, deckBaseY * 0.5, 0}, [3]float64{abutmentW, deckBaseY, width * 1.08})
		// Approach step stones.
		stepX := sign * (halfL + 0.18)
		mbrgaAddBox(mats.pier, [3]float64{stepX, deckBaseY * 0.28, 0}, [3]float64{0.38, deckBaseY * 0.56, width * 1.02})
	}

	// Intermediate timber pile piers with stone cutwater footings when arches > 1.
	pierXList := make([]float64, 0, arches+1)
	pierXList = append(pierXList, -halfL+abutmentW*0.5)
	for i := 1; i < arches; i++ {
		px := -halfL + abutmentW + float64(i)*spanLen
		pierXList = append(pierXList, px)
		mbrgaAddTimberPierWithCutwater(mats, px, width, deckBaseY)
	}
	pierXList = append(pierXList, halfL-abutmentW*0.5)

	// Twin curved laminated timber arch beams underneath + intermediate support pilings & cross-bracing.
	beamZOffsets := []float64{-halfW * 0.72, 0, halfW * 0.72}
	beamSegs := 16 * arches
	beamThick := math.Max(0.22, height*0.065)
	beamW := math.Max(0.18, width*0.065)

	for s := 0; s < beamSegs; s++ {
		x0 := -halfL + abutmentW + (length-2*abutmentW)*float64(s)/float64(beamSegs)
		x1 := -halfL + abutmentW + (length-2*abutmentW)*float64(s+1)/float64(beamSegs)
		y0 := deckYAt(x0) - beamThick*0.55
		y1 := deckYAt(x1) - beamThick*0.55
		for _, bz := range beamZOffsets {
			mbrgaAddTimberBeamSeg(mats.secondary, [3]float64{x0, y0, bz}, [3]float64{x1, y1, bz}, beamW, beamThick)
		}
		// Under-deck transverse joist & occasional X-brace.
		if s%2 == 0 {
			mbrgaAddBox(mats.secondary, [3]float64{x0, y0 + beamThick*0.18, 0}, [3]float64{0.12, 0.14, width * 0.96})
		}
	}

	// Supporting timber pilings with cross-bracing beneath each arch's 1/4 and 3/4 points.
	for i := 0; i < arches; i++ {
		xSpan0 := -halfL + abutmentW + float64(i)*spanLen
		for _, frac := range []float64{0.22, 0.78} {
			px := xSpan0 + spanLen*frac
			py := deckYAt(px) - beamThick*0.65
			for _, pz := range []float64{-halfW * 0.68, halfW * 0.68} {
				mbrgaAddCylinder(mats.secondary, [3]float64{px, 0, pz}, [3]float64{px, py, pz}, 0.11, 10)
				mbrgaAddBox(mats.pier, [3]float64{px, 0.14, pz}, [3]float64{0.34, 0.28, 0.34})
			}
			// Horizontal tie beam (nuki) and diagonal timber bracing between paired pilings.
			tieY := py * 0.52
			mbrgaAddBox(mats.primary, [3]float64{px, tieY, 0}, [3]float64{0.10, 0.14, width * 0.82})
			mbrgaAddStrut(mats.secondary, [3]float64{px, 0.25, -halfW * 0.65}, [3]float64{px, py - 0.15, halfW * 0.65}, 0.075)
			mbrgaAddStrut(mats.secondary, [3]float64{px, 0.25, halfW * 0.65}, [3]float64{px, py - 0.15, -halfW * 0.65}, 0.075)
		}
	}

	// Individual cambered wooden deck planks along the full bridge length.
	plankCount := int(math.Max(22, math.Round(length/0.34)))
	plankPitch := length / float64(plankCount)
	plankW := plankPitch * 0.88
	plankThick := 0.09
	for i := 0; i < plankCount; i++ {
		x0 := -halfL + float64(i)*plankPitch + plankPitch*0.06
		x1 := x0 + plankW
		xc := 0.5 * (x0 + x1)
		y0 := deckYAt(x0)
		y1 := deckYAt(x1)
		jitter := (rng.float64() - 0.5) * 0.012
		mbrgaAddSlopedPlank(mats.deck, x0, y0+jitter, x1, y1+jitter, width-0.16, plankThick)
		// Subtle anti-slip cross cleats on steeper sections.
		if math.Abs(y1-y0)/plankW > 0.18 && i%2 == 0 {
			mbrgaAddBox(mats.secondary, [3]float64{xc, 0.5*(y0+y1) + plankThick*0.5 + 0.015, 0}, [3]float64{0.05, 0.03, width - 0.55})
		}
	}

	// Vermilion-lacquered curved balustrades (koran) with bronze giboshi finial posts.
	railZ := halfW - 0.14
	railSegs := 20 * arches
	for _, zSign := range []float64{-1, 1} {
		rz := zSign * railZ
		for s := 0; s < railSegs; s++ {
			x0 := -halfL + length*float64(s)/float64(railSegs)
			x1 := -halfL + length*float64(s+1)/float64(railSegs)
			y0 := deckYAt(x0)
			y1 := deckYAt(x1)

			// Lower timber curb beam (ji-fuku).
			mbrgaAddTimberBeamSeg(mats.primary, [3]float64{x0, y0 + 0.14, rz}, [3]float64{x1, y1 + 0.14, rz}, 0.14, 0.16)
			// Middle rail (hirageta).
			mbrgaAddTimberBeamSeg(mats.primary, [3]float64{x0, y0 + railH*0.55, rz}, [3]float64{x1, y1 + railH*0.55, rz}, 0.09, 0.09)
			// Curved top handrail (kasagi).
			mbrgaAddTimberBeamSeg(mats.primary, [3]float64{x0, y0 + railH, rz}, [3]float64{x1, y1 + railH, rz}, 0.13, 0.11)
		}

		// Posts along each span: main newel posts with bronze giboshi finials + intermediate balusters.
		postPerSpan := 4
		totalPosts := arches * postPerSpan
		for p := 0; p <= totalPosts; p++ {
			px := -halfL + abutmentW*0.35 + (length-abutmentW*0.70)*float64(p)/float64(totalPosts)
			py := deckYAt(px)
			isMainPost := p == 0 || p == totalPosts || p%2 == 0
			if isMainPost {
				postH := railH + 0.22
				mbrgaAddBox(mats.primary, [3]float64{px, py + postH*0.5, rz}, [3]float64{0.15, postH, 0.15})
				// Ornate bronze/gilded giboshi finial cap.
				mbrgaAddGiboshi(mats.accent, [3]float64{px, py + postH, rz}, 1.0)
			} else {
				mbrgaAddBox(mats.primary, [3]float64{px, py + railH*0.5, rz}, [3]float64{0.10, railH, 0.10})
			}
		}
	}

	// Optional traditional Japanese toro bridge lanterns at ends and pier crowns.
	if lit {
		for _, px := range pierXList {
			py := deckYAt(px)
			for _, zSign := range []float64{-1, 1} {
				pz := zSign * (halfW + 0.22)
				mbrgaAddTimberLantern(mats, [3]float64{px, py, pz})
			}
		}
	}
}

func mbrgaAddTimberPierWithCutwater(mats *mbrgaMatSet, px, width, deckBaseY float64) {
	halfW := width * 0.5
	pierW := 0.72
	mbrgaAddBox(mats.pier, [3]float64{px, deckBaseY * 0.5, 0}, [3]float64{pierW, deckBaseY, width * 1.04})
	cutProtrude := 0.52
	halfP := pierW * 0.44
	for _, zSign := range []float64{-1, 1} {
		zBase := zSign * (halfW * 1.02)
		zTip := zSign * (halfW*1.02 + cutProtrude)
		mbrgaAddTriPrismY(mats.pier,
			[2]float64{px - halfP, zBase},
			[2]float64{px + halfP, zBase},
			[2]float64{px, zTip},
			0, deckBaseY*0.78, zSign > 0)
		mbrgaAddSlopedCutwaterCap(mats.pier, px, halfP+0.03, zBase, zTip+zSign*0.03, deckBaseY*0.78, deckBaseY, zSign > 0)
	}
}

func mbrgaAddGiboshi(sub *mbrgaSubmesh, base [3]float64, scale float64) {
	// Turned bronze/gilded onion-shaped Japanese bridge finial (giboshi):
	// square-to-round collar, flared waist, lotus ring, onion dome, pointed tip.
	mbrgaAddBox(sub, [3]float64{base[0], base[1] + 0.025*scale, base[2]}, [3]float64{0.17 * scale, 0.05 * scale, 0.17 * scale})
	mbrgaAddCylinder(sub, [3]float64{base[0], base[1] + 0.05*scale, base[2]}, [3]float64{base[0], base[1] + 0.11*scale, base[2]}, 0.075*scale, 10)
	// Flared lotus collar ring.
	mbrgaAddCylinder(sub, [3]float64{base[0], base[1] + 0.10*scale, base[2]}, [3]float64{base[0], base[1] + 0.14*scale, base[2]}, 0.095*scale, 10)
	// Onion bulb body + pointed tip.
	mbrgaAddCylinder(sub, [3]float64{base[0], base[1] + 0.14*scale, base[2]}, [3]float64{base[0], base[1] + 0.22*scale, base[2]}, 0.088*scale, 10)
	mbrgaAddCone(sub, [3]float64{base[0], base[1] + 0.22*scale, base[2]}, 0.088*scale, 0.12*scale, 10)
}

func mbrgaAddTimberLantern(mats *mbrgaMatSet, base [3]float64) {
	// Stone base plinth and timber post up to lantern fire-box.
	postBot := 0.0
	postTop := base[1] + 1.38
	mbrgaAddBox(mats.pier, [3]float64{base[0], 0.16, base[2]}, [3]float64{0.34, 0.32, 0.34})
	mbrgaAddBox(mats.lanternMetal, [3]float64{base[0], 0.5 * (postBot + postTop), base[2]}, [3]float64{0.14, postTop - postBot, 0.14})
	// Lantern sill platform.
	mbrgaAddBox(mats.lanternMetal, [3]float64{base[0], postTop + 0.03, base[2]}, [3]float64{0.36, 0.06, 0.36})
	// Warm glowing shoji lantern fire-box with corner timber mullions.
	boxH := 0.34
	mbrgaAddBox(mats.lanternGlow, [3]float64{base[0], postTop + 0.06 + boxH*0.5, base[2]}, [3]float64{0.24, boxH, 0.24})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbrgaAddBox(mats.lanternMetal, [3]float64{base[0] + sx*0.13, postTop + 0.06 + boxH*0.5, base[2] + sz*0.13}, [3]float64{0.035, boxH, 0.035})
		}
	}
	// Curved hipped pagoda roof cap with bronze finial.
	roofY := postTop + 0.06 + boxH
	mbrgaAddBox(mats.lanternMetal, [3]float64{base[0], roofY + 0.03, base[2]}, [3]float64{0.52, 0.06, 0.52})
	mbrgaAddCone(mats.lanternMetal, [3]float64{base[0], roofY + 0.06, base[2]}, 0.32, 0.20, 4)
	mbrgaAddCylinder(mats.accent, [3]float64{base[0], roofY + 0.24, base[2]}, [3]float64{base[0], roofY + 0.33, base[2]}, 0.03, 8)
}

// --- Geometry Primitives ---

func mbrgaAddBox(sub *mbrgaSubmesh, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	x0, x1 := center[0]-hx, center[0]+hx
	y0, y1 := center[1]-hy, center[1]+hy
	z0, z1 := center[2]-hz, center[2]+hz

	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	sub.addFlatQuad(p001, p101, p111, p011, 1.0) // +Z
	sub.addFlatQuad(p100, p000, p010, p110, 1.0) // -Z
	sub.addFlatQuad(p101, p100, p110, p111, 1.0) // +X
	sub.addFlatQuad(p000, p001, p011, p010, 1.0) // -X
	sub.addFlatQuad(p011, p111, p110, p010, 1.0) // +Y
	sub.addFlatQuad(p000, p100, p101, p001, 1.0) // -Y
}

func mbrgaAddStrut(sub *mbrgaSubmesh, p0, p1 [3]float64, thickness float64) {
	axis := mbrgaSub3(p1, p0)
	length := mbrgaLen3(axis)
	if length < 1e-9 || thickness <= 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mbrgaBasis(dir)
	ht := thickness * 0.5

	corners := func(base [3]float64) [4][3]float64 {
		return [4][3]float64{
			{base[0] - u[0]*ht - v[0]*ht, base[1] - u[1]*ht - v[1]*ht, base[2] - u[2]*ht - v[2]*ht},
			{base[0] + u[0]*ht - v[0]*ht, base[1] + u[1]*ht - v[1]*ht, base[2] + u[2]*ht - v[2]*ht},
			{base[0] + u[0]*ht + v[0]*ht, base[1] + u[1]*ht + v[1]*ht, base[2] + u[2]*ht + v[2]*ht},
			{base[0] - u[0]*ht + v[0]*ht, base[1] - u[1]*ht + v[1]*ht, base[2] - u[2]*ht + v[2]*ht},
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)
	for i := 0; i < 4; i++ {
		in := (i + 1) % 4
		sub.addFlatQuad(c0[i], c0[in], c1[in], c1[i], 1.0)
	}
	sub.addFlatQuad(c0[3], c0[2], c0[1], c0[0], 1.0)
	sub.addFlatQuad(c1[0], c1[1], c1[2], c1[3], 1.0)
}

func mbrgaAddTimberBeamSeg(sub *mbrgaSubmesh, p0, p1 [3]float64, widthZ, heightY float64) {
	hz := widthZ * 0.5
	hy := heightY * 0.5
	b00 := [3]float64{p0[0], p0[1] - hy, p0[2] - hz}
	b01 := [3]float64{p0[0], p0[1] - hy, p0[2] + hz}
	t00 := [3]float64{p0[0], p0[1] + hy, p0[2] - hz}
	t01 := [3]float64{p0[0], p0[1] + hy, p0[2] + hz}

	b10 := [3]float64{p1[0], p1[1] - hy, p1[2] - hz}
	b11 := [3]float64{p1[0], p1[1] - hy, p1[2] + hz}
	t10 := [3]float64{p1[0], p1[1] + hy, p1[2] - hz}
	t11 := [3]float64{p1[0], p1[1] + hy, p1[2] + hz}

	sub.addFlatQuad(t01, t11, t10, t00, 1.0) // top
	sub.addFlatQuad(b00, b10, b11, b01, 1.0) // bottom
	sub.addFlatQuad(b01, b11, t11, t01, 1.0) // +Z
	sub.addFlatQuad(b10, b00, t00, t10, 1.0) // -Z
	sub.addFlatQuad(b00, b01, t01, t00, 1.0) // -X
	sub.addFlatQuad(b11, b10, t10, t11, 1.0) // +X
}

func mbrgaAddSlopedPlank(sub *mbrgaSubmesh, x0, y0, x1, y1, widthZ, thick float64) {
	hz := widthZ * 0.5
	b00 := [3]float64{x0, y0 - thick, -hz}
	b01 := [3]float64{x0, y0 - thick, hz}
	t00 := [3]float64{x0, y0, -hz}
	t01 := [3]float64{x0, y0, hz}

	b10 := [3]float64{x1, y1 - thick, -hz}
	b11 := [3]float64{x1, y1 - thick, hz}
	t10 := [3]float64{x1, y1, -hz}
	t11 := [3]float64{x1, y1, hz}

	sub.addFlatQuad(t01, t11, t10, t00, 1.0)
	sub.addFlatQuad(b00, b10, b11, b01, 1.0)
	sub.addFlatQuad(b01, b11, t11, t01, 1.0)
	sub.addFlatQuad(b10, b00, t00, t10, 1.0)
	sub.addFlatQuad(b00, b01, t01, t00, 1.0)
	sub.addFlatQuad(b11, b10, t10, t11, 1.0)
}

func mbrgaAddWedgeQuadZ(sub *mbrgaSubmesh, a, b, c, d [2]float64, z0, z1 float64) {
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	f0 := [3]float64{a[0], a[1], z1}
	f1 := [3]float64{b[0], b[1], z1}
	f2 := [3]float64{c[0], c[1], z1}
	f3 := [3]float64{d[0], d[1], z1}

	r0 := [3]float64{a[0], a[1], z0}
	r1 := [3]float64{b[0], b[1], z0}
	r2 := [3]float64{c[0], c[1], z0}
	r3 := [3]float64{d[0], d[1], z0}

	sub.addFlatQuad(f0, f1, f2, f3, 1.0)
	sub.addFlatQuad(r1, r0, r3, r2, 1.0)
	sub.addFlatQuad(r0, r1, f1, f0, 1.0)
	sub.addFlatQuad(r1, r2, f2, f1, 1.0)
	sub.addFlatQuad(r2, r3, f3, f2, 1.0)
	sub.addFlatQuad(r3, r0, f0, f3, 1.0)
}

func mbrgaAddTriPrismY(sub *mbrgaSubmesh, p0, p1, p2 [2]float64, y0, y1 float64, posZ bool) {
	if !posZ {
		p0, p1 = p1, p0
	}
	b0 := [3]float64{p0[0], y0, p0[1]}
	b1 := [3]float64{p1[0], y0, p1[1]}
	b2 := [3]float64{p2[0], y0, p2[1]}
	t0 := [3]float64{p0[0], y1, p0[1]}
	t1 := [3]float64{p1[0], y1, p1[1]}
	t2 := [3]float64{p2[0], y1, p2[1]}

	sub.addFlatTri(t0, t2, t1, 1.0)
	sub.addFlatTri(b0, b1, b2, 1.0)
	sub.addFlatQuad(b0, b2, t2, t0, 1.0)
	sub.addFlatQuad(b2, b1, t1, t2, 1.0)
	sub.addFlatQuad(b1, b0, t0, t1, 1.0)
}

func mbrgaAddSlopedCutwaterCap(sub *mbrgaSubmesh, px, halfP, zBase, zTip, y0, y1 float64, posZ bool) {
	pL := [3]float64{px - halfP, y0, zBase}
	pR := [3]float64{px + halfP, y0, zBase}
	pTip := [3]float64{px, y0, zTip}
	apex := [3]float64{px, y1, zBase}
	if !posZ {
		pL, pR = pR, pL
	}
	sub.addFlatTri(pL, pTip, apex, 1.0)
	sub.addFlatTri(pTip, pR, apex, 1.0)
	sub.addFlatTri(pR, pL, apex, 1.0)
	sub.addFlatTri(pL, pR, pTip, 1.0)
}

func mbrgaAddCylinder(sub *mbrgaSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 || radius <= 1e-9 {
		return
	}
	axis := mbrgaSub3(p1, p0)
	length := mbrgaLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mbrgaBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		norms[i] = mbrgaNorm3(n)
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

func mbrgaAddCone(sub *mbrgaSubmesh, baseCenter [3]float64, radius, height float64, segs int) {
	if segs < 3 || radius <= 1e-9 || height <= 1e-9 {
		return
	}
	apex := [3]float64{baseCenter[0], baseCenter[1] + height, baseCenter[2]}
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ring[i] = [3]float64{
			baseCenter[0] + radius*math.Cos(ang),
			baseCenter[1],
			baseCenter[2] + radius*math.Sin(ang),
		}
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		sub.addFlatTri(ring[in], ring[i], apex, 1.0)
		sub.addFlatTri(baseCenter, ring[i], ring[in], 1.0)
	}
}

// --- Math & Utilities ---

func mbrgaBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mbrgaNorm3(mbrgaCross3(up, dir))
	v := mbrgaNorm3(mbrgaCross3(dir, u))
	return u, v
}

func mbrgaSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbrgaCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbrgaLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mbrgaNorm3(v [3]float64) [3]float64 {
	l := mbrgaLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mbrgaDegenerateTri(a, b, c [3]float64) bool {
	return mbrgaLen3(mbrgaCross3(mbrgaSub3(b, a), mbrgaSub3(c, a))) < 1e-11
}

func mbrgaCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbrgaCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbrgaCleanZero(v[0]), mbrgaCleanZero(v[1]), mbrgaCleanZero(v[2])}
}

type mbrgaRNG struct {
	state uint64
}

func mbrgaNewRNG(seed int64) *mbrgaRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbrgaRNG{state: s}
}

func (r *mbrgaRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrgaRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mbrgaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbridge-*.tmp")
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
