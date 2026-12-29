package authormeshpotion

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mpnbDefaultPreset   = "arcade"
	mpnbDefaultBumpers  = 3
	mpnbDefaultRamps    = 1
	mpnbDefaultSegments = 16
	mpnbDefaultSeed     = int64(1)

	mpnbMinLength   = 0.30
	mpnbMaxLength   = 3.00
	mpnbMinWidth    = 0.20
	mpnbMaxWidth    = 2.00
	mpnbMinHeight   = 0.10
	mpnbMaxHeight   = 3.00
	mpnbMinSlope    = 2.0
	mpnbMaxSlope    = 20.0
	mpnbMinBumpers  = 1
	mpnbMaxBumpers  = 8
	mpnbMinRamps    = 0
	mpnbMaxRamps    = 3
	mpnbMinSegments = 8
	mpnbMaxSegments = 48
)

// MeshPinballOptions configures BuildMeshPinball and WriteMeshPinballGLB.
type MeshPinballOptions struct {
	Preset         string
	Length         float64
	Width          float64
	Height         float64
	PlayfieldSlope float64
	Bumpers        int
	Ramps          int
	Segments       int
	Seed           int64
	CabinetColor   string
	ChromeColor    string
	PlayfieldColor string
	NeonAColor     string
	NeonBColor     string
}

// DefaultMeshPinballOptions returns the default procedural pinball machine generator options.
func DefaultMeshPinballOptions() MeshPinballOptions {
	return MeshPinballOptions{
		Preset:         mpnbDefaultPreset,
		Length:         0,
		Width:          0,
		Height:         0,
		PlayfieldSlope: 0,
		Bumpers:        mpnbDefaultBumpers,
		Ramps:          mpnbDefaultRamps,
		Segments:       mpnbDefaultSegments,
		Seed:           mpnbDefaultSeed,
	}
}

// MeshPinballReport summarizes a BuildMeshPinball or WriteMeshPinballGLB run.
type MeshPinballReport struct {
	Output         string     `json:"output,omitempty"`
	Preset         string     `json:"preset"`
	Length         float64    `json:"length"`
	Width          float64    `json:"width"`
	Height         float64    `json:"height"`
	PlayfieldSlope float64    `json:"playfieldSlope"`
	Bumpers        int        `json:"bumpers"`
	Ramps          int        `json:"ramps"`
	Segments       int        `json:"segments"`
	Seed           int64      `json:"seed"`
	Vertices       int        `json:"vertices"`
	Triangles      int        `json:"triangles"`
	Submeshes      int        `json:"submeshes"`
	BoundsMin      [3]float64 `json:"boundsMin"`
	BoundsMax      [3]float64 `json:"boundsMax"`
}

type mpnbPresetDefaults struct {
	length         float64
	width          float64
	height         float64
	playfieldSlope float64
	cabinetColor   string
	chromeColor    string
	playfieldColor string
	neonAColor     string
	neonBColor     string
}

func mpnbDefaultsForPreset(preset string) mpnbPresetDefaults {
	switch preset {
	case "retro":
		return mpnbPresetDefaults{
			length:         1.28,
			width:          0.64,
			height:         1.74,
			playfieldSlope: 5.0,
			cabinetColor:   "#7a4424",
			chromeColor:    "#d4c49c",
			playfieldColor: "#c8a86e",
			neonAColor:     "#ffbf47",
			neonBColor:     "#f2e5c6",
		}
	case "scifi":
		return mpnbPresetDefaults{
			length:         1.36,
			width:          0.72,
			height:         1.92,
			playfieldSlope: 7.0,
			cabinetColor:   "#1a1f2b",
			chromeColor:    "#c2ccd8",
			playfieldColor: "#0e1726",
			neonAColor:     "#00f0ff",
			neonBColor:     "#ff1ce0",
		}
	case "horror":
		return mpnbPresetDefaults{
			length:         1.34,
			width:          0.70,
			height:         1.94,
			playfieldSlope: 6.5,
			cabinetColor:   "#2e1338",
			chromeColor:    "#8d949e",
			playfieldColor: "#3a1220",
			neonAColor:     "#39ff5a",
			neonBColor:     "#ff2640",
		}
	case "tabletop":
		return mpnbPresetDefaults{
			length:         0.62,
			width:          0.36,
			height:         0.18,
			playfieldSlope: 7.5,
			cabinetColor:   "#85522c",
			chromeColor:    "#d4a948",
			playfieldColor: "#d9be8c",
			neonAColor:     "#c43428",
			neonBColor:     "#2e704a",
		}
	default: // arcade
		return mpnbPresetDefaults{
			length:         1.32,
			width:          0.68,
			height:         1.88,
			playfieldSlope: 6.5,
			cabinetColor:   "#1b2048",
			chromeColor:    "#d8dde4",
			playfieldColor: "#18263e",
			neonAColor:     "#ff2e93",
			neonBColor:     "#24e8ff",
		}
	}
}

type mpnbNormalizedOpts struct {
	preset         string
	length         float64
	width          float64
	height         float64
	playfieldSlope float64
	bumpers        int
	ramps          int
	segments       int
	seed           int64
	cabinetColor   [3]float64
	chromeColor    [3]float64
	playfieldColor [3]float64
	neonAColor     [3]float64
	neonBColor     [3]float64
}

func mpnbNormalizeOptions(opts MeshPinballOptions) (mpnbNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpnbDefaultPreset
	}
	switch preset {
	case "arcade", "retro", "scifi", "horror", "tabletop":
	default:
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: unsupported preset %q (want arcade, retro, scifi, horror, or tabletop)", opts.Preset)
	}

	def := mpnbDefaultsForPreset(preset)

	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if !mpnbIsFinite(length) || length < mpnbMinLength || length > mpnbMaxLength {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: length must be 0 or in [%.2f, %.2f], got %v", mpnbMinLength, mpnbMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = def.width
	}
	if !mpnbIsFinite(width) || width < mpnbMinWidth || width > mpnbMaxWidth {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: width must be 0 or in [%.2f, %.2f], got %v", mpnbMinWidth, mpnbMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = def.height
	}
	if !mpnbIsFinite(height) || height < mpnbMinHeight || height > mpnbMaxHeight {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: height must be 0 or in [%.2f, %.2f], got %v", mpnbMinHeight, mpnbMaxHeight, opts.Height)
	}

	slope := opts.PlayfieldSlope
	if slope == 0 {
		slope = def.playfieldSlope
	}
	if !mpnbIsFinite(slope) || slope < mpnbMinSlope || slope > mpnbMaxSlope {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: playfield-slope must be 0 or in [%.1f, %.1f], got %v", mpnbMinSlope, mpnbMaxSlope, opts.PlayfieldSlope)
	}

	bumpers := opts.Bumpers
	if bumpers == 0 {
		bumpers = mpnbDefaultBumpers
	}
	if bumpers < mpnbMinBumpers || bumpers > mpnbMaxBumpers {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: bumpers must be in [%d, %d], got %d", mpnbMinBumpers, mpnbMaxBumpers, opts.Bumpers)
	}

	ramps := opts.Ramps
	if ramps < mpnbMinRamps || ramps > mpnbMaxRamps {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: ramps must be in [%d, %d], got %d", mpnbMinRamps, mpnbMaxRamps, opts.Ramps)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mpnbDefaultSegments
	}
	if segments < mpnbMinSegments || segments > mpnbMaxSegments {
		return mpnbNormalizedOpts{}, fmt.Errorf("gen mesh pinball: segments must be in [%d, %d], got %d", mpnbMinSegments, mpnbMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mpnbParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	cabColor, err := parseOrDefault(opts.CabinetColor, def.cabinetColor, "cabinet-color")
	if err != nil {
		return mpnbNormalizedOpts{}, err
	}
	chromeColor, err := parseOrDefault(opts.ChromeColor, def.chromeColor, "chrome-color")
	if err != nil {
		return mpnbNormalizedOpts{}, err
	}
	pfColor, err := parseOrDefault(opts.PlayfieldColor, def.playfieldColor, "playfield-color")
	if err != nil {
		return mpnbNormalizedOpts{}, err
	}
	neonAColor, err := parseOrDefault(opts.NeonAColor, def.neonAColor, "neon-a")
	if err != nil {
		return mpnbNormalizedOpts{}, err
	}
	neonBColor, err := parseOrDefault(opts.NeonBColor, def.neonBColor, "neon-b")
	if err != nil {
		return mpnbNormalizedOpts{}, err
	}

	return mpnbNormalizedOpts{
		preset:         preset,
		length:         length,
		width:          width,
		height:         height,
		playfieldSlope: slope,
		bumpers:        bumpers,
		ramps:          ramps,
		segments:       segments,
		seed:           opts.Seed,
		cabinetColor:   cabColor,
		chromeColor:    chromeColor,
		playfieldColor: pfColor,
		neonAColor:     neonAColor,
		neonBColor:     neonBColor,
	}, nil
}

type mpnbParts struct {
	cabinet   *mpnbSubmesh
	chrome    *mpnbSubmesh
	playfield *mpnbSubmesh
	glass     *mpnbSubmesh
	neonA     *mpnbSubmesh
	neonB     *mpnbSubmesh
}

// BuildMeshPinball constructs a deterministic procedural pinball machine or tabletop bagatelle model.
func BuildMeshPinball(opts MeshPinballOptions) (*scenemodel.Built, MeshPinballReport, error) {
	cfg, err := mpnbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPinballReport{}, err
	}

	rng := mpnbNewRNG(cfg.seed)
	mp := &mpnbParts{
		cabinet:   &mpnbSubmesh{},
		chrome:    &mpnbSubmesh{},
		playfield: &mpnbSubmesh{},
		glass:     &mpnbSubmesh{},
		neonA:     &mpnbSubmesh{},
		neonB:     &mpnbSubmesh{},
	}

	switch cfg.preset {
	case "tabletop":
		mpnbBuildTabletop(cfg, rng, mp)
	default:
		mpnbBuildCabinetMachine(cfg, rng, mp)
	}

	// Ground the entire assembly cleanly at Y = 0.
	allSubmeshes := []*mpnbSubmesh{mp.cabinet, mp.chrome, mp.playfield, mp.glass, mp.neonA, mp.neonB}
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	// Build PBR materials tuned per preset.
	cabRough, cabMetal, cabCoat := float32(0.36), float32(0.06), float32(0.35)
	chromeRough, chromeMetal := float32(0.16), float32(0.94)
	pfRough, pfMetal, pfCoat := float32(0.24), float32(0.02), float32(0.55)
	neonAStrength, neonBStrength := 2.0, 2.2

	switch cfg.preset {
	case "retro":
		cabRough, cabMetal, cabCoat = 0.44, 0.0, 0.28
		chromeRough, chromeMetal = 0.22, 0.88
		pfRough, pfMetal, pfCoat = 0.30, 0.0, 0.40
		neonAStrength, neonBStrength = 1.4, 1.3
	case "scifi":
		cabRough, cabMetal, cabCoat = 0.28, 0.65, 0.45
		chromeRough, chromeMetal = 0.14, 0.96
		pfRough, pfMetal, pfCoat = 0.20, 0.18, 0.65
		neonAStrength, neonBStrength = 2.6, 2.5
	case "horror":
		cabRough, cabMetal, cabCoat = 0.46, 0.10, 0.15
		chromeRough, chromeMetal = 0.30, 0.82
		pfRough, pfMetal, pfCoat = 0.34, 0.04, 0.35
		neonAStrength, neonBStrength = 2.3, 2.0
	case "tabletop":
		cabRough, cabMetal, cabCoat = 0.46, 0.0, 0.24
		chromeRough, chromeMetal = 0.22, 0.90
		pfRough, pfMetal, pfCoat = 0.36, 0.0, 0.25
		neonAStrength, neonBStrength = 0.25, 0.20
	}

	cabinetMat := scenemodel.Material{
		Name: "pinball_cabinet",
		BaseColor: math3d.Vec4{
			X: float32(cfg.cabinetColor[0]),
			Y: float32(cfg.cabinetColor[1]),
			Z: float32(cfg.cabinetColor[2]),
			W: 1.0,
		},
		Roughness:          cabRough,
		Metallic:           cabMetal,
		Clearcoat:          cabCoat,
		ClearcoatRoughness: 0.12,
		IOR:                1.5,
		AlphaMode:          render3d.AlphaOpaque,
	}

	chromeMat := scenemodel.Material{
		Name: "pinball_chrome",
		BaseColor: math3d.Vec4{
			X: float32(cfg.chromeColor[0]),
			Y: float32(cfg.chromeColor[1]),
			Z: float32(cfg.chromeColor[2]),
			W: 1.0,
		},
		Roughness: chromeRough,
		Metallic:  chromeMetal,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	playfieldMat := scenemodel.Material{
		Name: "pinball_playfield",
		BaseColor: math3d.Vec4{
			X: float32(cfg.playfieldColor[0]),
			Y: float32(cfg.playfieldColor[1]),
			Z: float32(cfg.playfieldColor[2]),
			W: 1.0,
		},
		Roughness:          pfRough,
		Metallic:           pfMetal,
		Clearcoat:          pfCoat,
		ClearcoatRoughness: 0.10,
		IOR:                1.5,
		AlphaMode:          render3d.AlphaOpaque,
	}

	glassMat := scenemodel.Material{
		Name:        "pinball_glass",
		BaseColor:   math3d.Vec4{X: 0.86, Y: 0.93, Z: 0.98, W: 0.24},
		Roughness:   0.06,
		Metallic:    0.0,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	neonAMat := scenemodel.Material{
		Name: "pinball_neon_a",
		BaseColor: math3d.Vec4{
			X: float32(cfg.neonAColor[0]),
			Y: float32(cfg.neonAColor[1]),
			Z: float32(cfg.neonAColor[2]),
			W: 1.0,
		},
		Roughness:          0.16,
		Metallic:           0.04,
		Clearcoat:          0.45,
		ClearcoatRoughness: 0.08,
		Emissive: math3d.Vec3{
			X: float32(cfg.neonAColor[0] * neonAStrength),
			Y: float32(cfg.neonAColor[1] * neonAStrength),
			Z: float32(cfg.neonAColor[2] * neonAStrength),
		},
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	neonBMat := scenemodel.Material{
		Name: "pinball_neon_b",
		BaseColor: math3d.Vec4{
			X: float32(cfg.neonBColor[0]),
			Y: float32(cfg.neonBColor[1]),
			Z: float32(cfg.neonBColor[2]),
			W: 1.0,
		},
		Roughness:          0.14,
		Metallic:           0.04,
		Clearcoat:          0.45,
		ClearcoatRoughness: 0.08,
		Emissive: math3d.Vec3{
			X: float32(cfg.neonBColor[0] * neonBStrength),
			Y: float32(cfg.neonBColor[1] * neonBStrength),
			Z: float32(cfg.neonBColor[2] * neonBStrength),
		},
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	type mpnbEntry struct {
		sub *mpnbSubmesh
		mat scenemodel.Material
	}
	entries := []mpnbEntry{
		{mp.cabinet, cabinetMat},
		{mp.chrome, chromeMat},
		{mp.playfield, playfieldMat},
		{mp.glass, glassMat},
		{mp.neonA, neonAMat},
		{mp.neonB, neonBMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pinball_machine")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPinballReport{}, fmt.Errorf("gen mesh pinball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pinball_machine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pinball_machine",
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

	rep := MeshPinballReport{
		Preset:         cfg.preset,
		Length:         cfg.length,
		Width:          cfg.width,
		Height:         cfg.height,
		PlayfieldSlope: cfg.playfieldSlope,
		Bumpers:        cfg.bumpers,
		Ramps:          cfg.ramps,
		Segments:       cfg.segments,
		Seed:           cfg.seed,
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Submeshes:      len(parts),
		BoundsMin:      mpnbCleanVec3(bMin),
		BoundsMax:      mpnbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPinballGLB generates a procedural pinball machine GLB and writes it atomically to outPath.
func WriteMeshPinballGLB(outPath string, opts MeshPinballOptions) (MeshPinballReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPinballReport{}, errors.New("gen mesh pinball: output path is required")
	}

	built, rep, err := BuildMeshPinball(opts)
	if err != nil {
		return MeshPinballReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPinballReport{}, fmt.Errorf("gen mesh pinball: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPinballReport{}, fmt.Errorf("gen mesh pinball: mkdir: %w", err)
	}
	if err := mpnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPinballReport{}, fmt.Errorf("gen mesh pinball: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mpnbSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mpnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpnbVec3 struct {
	x, y, z float64
}

func mpnbAdd(a, b mpnbVec3) mpnbVec3 { return mpnbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpnbSub(a, b mpnbVec3) mpnbVec3 { return mpnbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpnbScale(a mpnbVec3, s float64) mpnbVec3 { return mpnbVec3{a.x * s, a.y * s, a.z * s} }

func mpnbCross(a, b mpnbVec3) mpnbVec3 {
	return mpnbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpnbDot(a, b mpnbVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mpnbUnit(a mpnbVec3) mpnbVec3 {
	nx, ny, nz := mpnbNormalize3(a.x, a.y, a.z)
	return mpnbVec3{nx, ny, nz}
}

func mpnbOrthoBasis(axis mpnbVec3) (mpnbVec3, mpnbVec3, mpnbVec3) {
	w := mpnbUnit(axis)
	ref := mpnbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpnbVec3{1, 0, 0}
	}
	u := mpnbUnit(mpnbCross(ref, w))
	v := mpnbUnit(mpnbCross(w, u))
	return u, v, w
}

func (m *mpnbSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpnbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpnbSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addFlatQuad adds a planar quad (a, b, c, d) in CCW order facing outward.
func (m *mpnbSubmesh) AddFlatQuad(a, b, c, d mpnbVec3) {
	e1 := mpnbSub(b, a)
	e2 := mpnbSub(c, a)
	n := mpnbUnit(mpnbCross(e1, e2))
	uLen := math.Sqrt(mpnbDot(e1, e1))
	vVec := mpnbSub(d, a)
	vLen := math.Sqrt(mpnbDot(vVec, vVec))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addBox appends an axis-aligned box with outward normals and UVs.
func (m *mpnbSubmesh) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}
	p000 := mpnbVec3{x0, y0, z0}
	p100 := mpnbVec3{x1, y0, z0}
	p110 := mpnbVec3{x1, y1, z0}
	p010 := mpnbVec3{x0, y1, z0}
	p001 := mpnbVec3{x0, y0, z1}
	p101 := mpnbVec3{x1, y0, z1}
	p111 := mpnbVec3{x1, y1, z1}
	p011 := mpnbVec3{x0, y1, z1}

	m.AddFlatQuad(p001, p101, p111, p011) // +Z front
	m.AddFlatQuad(p100, p000, p010, p110) // -Z back
	m.AddFlatQuad(p101, p100, p110, p111) // +X right
	m.AddFlatQuad(p000, p001, p011, p010) // -X left
	m.AddFlatQuad(p011, p111, p110, p010) // +Y top
	m.AddFlatQuad(p000, p100, p101, p001) // -Y bottom
}

// addHexahedron adds a general 8-corner hexahedron.
// Bottom ring (y0): b0(-X,-Z), b1(+X,-Z), b2(+X,+Z), b3(-X,+Z).
// Top ring (y1): t0(-X,-Z), t1(+X,-Z), t2(+X,+Z), t3(-X,+Z).
func (m *mpnbSubmesh) AddHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 mpnbVec3) {
	m.AddFlatQuad(b3, b2, t2, t3) // +Z front
	m.AddFlatQuad(b1, b0, t0, t1) // -Z back
	m.AddFlatQuad(b2, b1, t1, t2) // +X right
	m.AddFlatQuad(b0, b3, t3, t0) // -X left
	m.AddFlatQuad(t3, t2, t1, t0) // +Y top
	m.AddFlatQuad(b0, b1, b2, b3) // -Y bottom
}

// addSlopedSlab adds a slab spanning [x0, x1] in X and [zBack, zFront] in Z,
// whose top/bottom surfaces follow linear Y heights from back to front.
func (m *mpnbSubmesh) AddSlopedSlab(x0, x1, zBack, zFront, yBotBack, yBotFront, yTopBack, yTopFront float64) {
	b0 := mpnbVec3{x0, yBotBack, zBack}
	b1 := mpnbVec3{x1, yBotBack, zBack}
	b2 := mpnbVec3{x1, yBotFront, zFront}
	b3 := mpnbVec3{x0, yBotFront, zFront}
	t0 := mpnbVec3{x0, yTopBack, zBack}
	t1 := mpnbVec3{x1, yTopBack, zBack}
	t2 := mpnbVec3{x1, yTopFront, zFront}
	t3 := mpnbVec3{x0, yTopFront, zFront}
	m.AddHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addOrientedBox adds a box centered at center with local axes (ux, uy, uz) and half-extents (hx, hy, hz).
func (m *mpnbSubmesh) AddOrientedBox(center, ux, uy, uz mpnbVec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) mpnbVec3 {
		return mpnbAdd(center, mpnbAdd(mpnbScale(ux, sx*hx), mpnbAdd(mpnbScale(uy, sy*hy), mpnbScale(uz, sz*hz))))
	}
	b0 := pt(-1, -1, -1)
	b1 := pt(1, -1, -1)
	b2 := pt(1, -1, 1)
	b3 := pt(-1, -1, 1)
	t0 := pt(-1, 1, -1)
	t1 := pt(1, 1, -1)
	t2 := pt(1, 1, 1)
	t3 := pt(-1, 1, 1)
	m.AddHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func (m *mpnbSubmesh) AddCylinderOriented(p0, p1 mpnbVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mpnbSub(p1, p0)
	length := math.Sqrt(mpnbDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpnbOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpnbVec3, rad, angle float64) mpnbVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpnbAdd(base, mpnbAdd(mpnbScale(uAxis, rad*c), mpnbScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpnbVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpnbAdd(mpnbScale(uAxis, c), mpnbScale(vAxis, s))
		return mpnbUnit(mpnbAdd(mpnbScale(radDir, nr), mpnbScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mpnbScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// addSphere adds a UV sphere centered at center with radius r.
func (m *mpnbSubmesh) AddSphere(center mpnbVec3, r float64, segs int) {
	if r <= 1e-7 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	for i := 0; i < rings; i++ {
		phi0 := math.Pi * float64(i) / float64(rings)
		phi1 := math.Pi * float64(i+1) / float64(rings)
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)
		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)

		for j := 0; j < segs; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(segs)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(segs)
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			ct0, st0 := math.Cos(t0), math.Sin(t0)
			ct1, st1 := math.Cos(t1), math.Sin(t1)

			n00 := mpnbVec3{sp0 * ct0, cp0, sp0 * st0}
			n10 := mpnbVec3{sp0 * ct1, cp0, sp0 * st1}
			n11 := mpnbVec3{sp1 * ct1, cp1, sp1 * st1}
			n01 := mpnbVec3{sp1 * ct0, cp1, sp1 * st0}

			va := m.AddVertex(center.x+r*n00.x, center.y+r*n00.y, center.z+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(center.x+r*n10.x, center.y+r*n10.y, center.z+r*n10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(center.x+r*n11.x, center.y+r*n11.y, center.z+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(center.x+r*n01.x, center.y+r*n01.y, center.z+r*n01.z, n01.x, n01.y, n01.z, u0, v1)

			if i > 0 {
				m.AddTri(va, vb, vc)
			}
			if i < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// addTubePath sweeps a circular cross-section along a 3D polyline.
func (m *mpnbSubmesh) AddTubePath(pts []mpnbVec3, radius float64, sides int) {
	if len(pts) < 2 || radius <= 1e-7 {
		return
	}
	if sides < 6 {
		sides = 6
	}
	for i := 0; i < len(pts)-1; i++ {
		m.AddCylinderOriented(pts[i], pts[i+1], radius, radius, sides, 0, false, i == 0, i == len(pts)-2)
	}
}

// mpnbPlayfieldFrame maps playfield-local coordinates to world space.
// x is in [-innerHalfW, +innerHalfW], z is in [zBack, zFront], lift is perpendicular/vertical above deck.
type mpnbPlayfieldFrame struct {
	zBack      float64
	zFront     float64
	yFront     float64
	slopeRad   float64
	tanSlope   float64
	sinSlope   float64
	cosSlope   float64
	innerHalfW float64
}

func (pf mpnbPlayfieldFrame) yAt(z float64) float64 {
	return pf.yFront + (pf.zFront-z)*pf.tanSlope
}

func (pf mpnbPlayfieldFrame) Pt(x, z, lift float64) mpnbVec3 {
	y := pf.yAt(z)
	return mpnbVec3{
		x: x,
		y: y + lift*pf.cosSlope,
		z: z + lift*pf.sinSlope,
	}
}

func (pf mpnbPlayfieldFrame) Normal() mpnbVec3 {
	return mpnbVec3{0, pf.cosSlope, pf.sinSlope}
}

// mpnbBuildCabinetMachine builds full-size arcade, retro, scifi, and horror pinball cabinets.
func mpnbBuildCabinetMachine(cfg mpnbNormalizedOpts, rng *mpnbRNG, mp *mpnbParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	slopeRad := cfg.playfieldSlope * math.Pi / 180.0
	tanSlope := math.Tan(slopeRad)

	// Z coordinates: cabinet spans [-L/2, +L/2]. Player is at +Z.
	zBack := -L * 0.5
	zFront := L * 0.5
	backboxDepth := L * 0.21
	if cfg.preset == "retro" {
		backboxDepth = L * 0.18
	} else if cfg.preset == "scifi" {
		backboxDepth = L * 0.23
	}
	zBackboxFront := zBack + backboxDepth

	// Vertical layout: legs lift cabinet body to ergonomic height; backbox tops out at exact H.
	legTopFront := H * 0.435
	cabFrontDepth := H * 0.145
	cabFrontTop := legTopFront + cabFrontDepth // ~0.58 * H
	playfieldSpan := zFront - zBackboxFront
	cabRise := playfieldSpan * tanSlope
	// Clamp rise so backbox always has generous upright room.
	maxRise := H * 0.14
	if cabRise > maxRise {
		cabRise = maxRise
		tanSlope = cabRise / playfieldSpan
		slopeRad = math.Atan(tanSlope)
	}
	cabBackTop := cabFrontTop + cabRise
	cabBackBot := legTopFront + cabRise*0.35

	wallT := math.Max(0.022, W*0.042)
	innerHalfW := W*0.5 - wallT

	// 1. Four tapered chrome/steel legs with adjustable leveler feet grounded at Y = 0.
	legFootR := math.Max(0.018, W*0.032)
	legBotR := math.Max(0.013, W*0.022)
	legTopR := math.Max(0.020, W*0.034)
	legInsetX := W*0.5 - legTopR*0.65
	legZFront := zFront - L*0.065
	legZBack := zBack + L*0.075
	legSplayX := W * 0.035
	legSplayZ := L * 0.020

	legSpecs := []struct {
		topX, topZ, topY float64
		botX, botZ       float64
	}{
		{-legInsetX, legZFront, legTopFront + cabFrontDepth*0.42, -legInsetX - legSplayX, legZFront + legSplayZ},
		{legInsetX, legZFront, legTopFront + cabFrontDepth*0.42, legInsetX + legSplayX, legZFront + legSplayZ},
		{-legInsetX, legZBack, cabBackBot + cabFrontDepth*0.42, -legInsetX - legSplayX, legZBack - legSplayZ},
		{legInsetX, legZBack, cabBackBot + cabFrontDepth*0.42, legInsetX + legSplayX, legZBack - legSplayZ},
	}
	legSides := 4
	if cfg.preset == "retro" {
		legSides = segs
	}
	for _, ls := range legSpecs {
		// Leveling foot pad touching Y = 0.
		mp.chrome.AddCylinderOriented(
			mpnbVec3{ls.botX, 0, ls.botZ},
			mpnbVec3{ls.botX, 0.018, ls.botZ},
			legFootR, legFootR*0.92, segs, 0, false, true, true,
		)
		// Threaded leveler stem.
		mp.chrome.AddCylinderOriented(
			mpnbVec3{ls.botX, 0.018, ls.botZ},
			mpnbVec3{ls.botX, 0.055, ls.botZ},
			legBotR*0.52, legBotR*0.52, 8, 0, false, false, false,
		)
		// Tapered leg shaft (chrome on arcade/scifi/horror, varnished wood on retro).
		legTarget := mp.chrome
		if cfg.preset == "retro" {
			legTarget = mp.cabinet
		}
		legTarget.AddCylinderOriented(
			mpnbVec3{ls.botX, 0.052, ls.botZ},
			mpnbVec3{ls.topX, ls.topY, ls.topZ},
			legBotR, legTopR, legSides, math.Pi/4.0, legSides == 4, true, true,
		)
		// Corner leg mounting bracket & twin bolts.
		mp.chrome.AddBox(
			ls.topX-legTopR*0.9, ls.topY-0.06, ls.topZ-legTopR*0.9,
			ls.topX+legTopR*0.9, ls.topY+0.015, ls.topZ+legTopR*0.9,
		)
	}

	// 2. Main slanted cabinet body: bottom floor, left/right side walls, front & rear panels.
	floorThick := 0.032
	mp.cabinet.AddSlopedSlab(-W*0.5, W*0.5, zBack, zFront, cabBackBot, legTopFront, cabBackBot+floorThick, legTopFront+floorThick)
	// Left & right side walls.
	mp.cabinet.AddSlopedSlab(-W*0.5, -innerHalfW, zBack, zFront, cabBackBot+floorThick, legTopFront+floorThick, cabBackTop, cabFrontTop)
	mp.cabinet.AddSlopedSlab(innerHalfW, W*0.5, zBack, zFront, cabBackBot+floorThick, legTopFront+floorThick, cabBackTop, cabFrontTop)
	// Front apron wall.
	mp.cabinet.AddBox(-innerHalfW, legTopFront+floorThick, zFront-wallT, innerHalfW, cabFrontTop, zFront)
	// Rear wall.
	mp.cabinet.AddBox(-innerHalfW, cabBackBot+floorThick, zBack, innerHalfW, cabBackTop, zBack+wallT)

	// Sci-fi angular side fin flares along cabinet flanks.
	if cfg.preset == "scifi" {
		finOut := W * 0.055
		mp.cabinet.AddSlopedSlab(-W*0.5-finOut, -W*0.5, zBack+L*0.12, zFront-L*0.10, cabBackBot+0.05, legTopFront+0.05, cabBackTop-0.03, cabFrontTop-0.03)
		mp.cabinet.AddSlopedSlab(W*0.5, W*0.5+finOut, zBack+L*0.12, zFront-L*0.10, cabBackBot+0.05, legTopFront+0.05, cabBackTop-0.03, cabFrontTop-0.03)
		// Glowing side neon accent strips.
		mp.neonA.AddSlopedSlab(-W*0.5-finOut-0.006, -W*0.5-finOut, zBack+L*0.16, zFront-L*0.14, cabBackBot+0.09, legTopFront+0.09, cabBackBot+0.115, legTopFront+0.115)
		mp.neonA.AddSlopedSlab(W*0.5+finOut, W*0.5+finOut+0.006, zBack+L*0.16, zFront-L*0.14, cabBackBot+0.09, legTopFront+0.09, cabBackBot+0.115, legTopFront+0.115)
	}

	// Chrome side rails along the upper edges of the cabinet.
	railH := 0.016
	railOver := 0.006
	mp.chrome.AddSlopedSlab(-W*0.5-railOver, -innerHalfW+0.005, zBackboxFront, zFront+0.005, cabBackTop-0.004, cabFrontTop-0.004, cabBackTop+railH, cabFrontTop+railH)
	mp.chrome.AddSlopedSlab(innerHalfW-0.005, W*0.5+railOver, zBackboxFront, zFront+0.005, cabBackTop-0.004, cabFrontTop-0.004, cabBackTop+railH, cabFrontTop+railH)

	// Front chrome lockdown bar across the player edge.
	lockDepth := 0.052
	mp.chrome.AddBox(-W*0.5-railOver, cabFrontTop-0.008, zFront-lockDepth*0.65, W*0.5+railOver, cabFrontTop+railH+0.006, zFront+lockDepth*0.35)

	// Side flipper buttons (+X and -X near player end).
	btnZ := zFront - L*0.10
	btnY := legTopFront + cabFrontDepth*0.58
	btnR := math.Max(0.015, W*0.025)
	for _, sign := range []float64{-1, 1} {
		mp.chrome.AddCylinderOriented(
			mpnbVec3{sign * W * 0.5, btnY, btnZ},
			mpnbVec3{sign * (W*0.5 + 0.008), btnY, btnZ},
			btnR*1.25, btnR*1.15, segs, 0, false, false, true,
		)
		mp.neonA.AddCylinderOriented(
			mpnbVec3{sign * (W*0.5 + 0.007), btnY, btnZ},
			mpnbVec3{sign * (W*0.5 + 0.019), btnY, btnZ},
			btnR*0.92, btnR*0.86, segs, 0, false, false, true,
		)
	}

	// Front coin door, twin coin return slots, and start button.
	coinW := W * 0.34
	coinH := cabFrontDepth * 0.68
	coinY0 := legTopFront + cabFrontDepth*0.14
	coinY1 := coinY0 + coinH
	mp.chrome.AddBox(-coinW*0.5, coinY0, zFront, coinW*0.5, coinY1, zFront+0.014)
	// Recessed coin door inner frame and dual illuminated coin slots.
	slotW := coinW * 0.16
	slotH := coinH * 0.30
	for _, sx := range []float64{-coinW * 0.22, coinW * 0.22} {
		mp.neonA.AddBox(sx-slotW*0.5, coinY0+coinH*0.48, zFront+0.013, sx+slotW*0.5, coinY0+coinH*0.48+slotH, zFront+0.020)
		mp.cabinet.AddBox(sx-slotW*0.45, coinY0+coinH*0.14, zFront+0.013, sx+slotW*0.45, coinY0+coinH*0.34, zFront+0.019)
	}
	// Start button to the left of coin door.
	startX := -W * 0.34
	startY := legTopFront + cabFrontDepth*0.62
	mp.neonB.AddBox(startX-0.016, startY-0.014, zFront, startX+0.016, startY+0.014, zFront+0.016)

	// Spring-loaded chrome plunger rod + spherical knob on front-right.
	plungerX := W * 0.35
	plungerY := legTopFront + cabFrontDepth*0.56
	plungerLen := L * 0.09
	mp.chrome.AddCylinderOriented(
		mpnbVec3{plungerX, plungerY, zFront - 0.01},
		mpnbVec3{plungerX, plungerY, zFront + 0.016},
		0.024, 0.022, segs, 0, false, false, true,
	)
	mp.chrome.AddCylinderOriented(
		mpnbVec3{plungerX, plungerY, zFront + 0.014},
		mpnbVec3{plungerX, plungerY, zFront + plungerLen},
		0.008, 0.008, segs, 0, false, false, true,
	)
	mp.chrome.AddSphere(mpnbVec3{plungerX, plungerY, zFront + plungerLen + 0.016}, 0.020, segs)

	// 3. Tall upright backlit backbox at the rear (-Z), reaching exact Y = H.
	mpnbBuildBackbox(cfg, mp, W, H, zBack, zBackboxFront, cabBackTop, segs)

	// 4. Inclined playfield deck & under-glass playfield assembly.
	pfYFront := cabFrontTop - 0.052
	pfZBack := zBackboxFront + 0.015
	pfZFront := zFront - wallT - 0.010
	pf := mpnbPlayfieldFrame{
		zBack:      pfZBack,
		zFront:     pfZFront,
		yFront:     pfYFront,
		slopeRad:   slopeRad,
		tanSlope:   tanSlope,
		sinSlope:   math.Sin(slopeRad),
		cosSlope:   math.Cos(slopeRad),
		innerHalfW: innerHalfW,
	}

	// Playfield wooden/lacquered deck slab.
	pfThick := 0.018
	mp.playfield.AddSlopedSlab(
		-innerHalfW, innerHalfW,
		pfZBack, pfZFront,
		pf.yAt(pfZBack)-pfThick, pf.yAt(pfZFront)-pfThick,
		pf.yAt(pfZBack), pf.yAt(pfZFront),
	)

	// Bottom apron cover hiding the ball trough at the front of the playfield.
	apronZBack := pfZFront - (pfZFront-pfZBack)*0.11
	mp.cabinet.AddSlopedSlab(
		-innerHalfW, innerHalfW-0.048,
		apronZBack, pfZFront,
		pf.yAt(apronZBack), pf.yAt(pfZFront),
		pf.yAt(apronZBack)+0.022, pf.yAt(pfZFront)+0.022,
	)

	// Right-side shooter lane divider rail.
	shooterX := innerHalfW - 0.046
	mpnbAddPlayfieldRail(mp.chrome, pf, shooterX, pfZBack+(pfZFront-pfZBack)*0.22, pfZFront-0.01, 0.008, 0.026)

	// Curved upper arch guide at the top of the playfield.
	archPts := make([]mpnbVec3, 0, 11)
	archSteps := 10
	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps)
		ang := math.Pi * t
		ax := math.Cos(ang) * (innerHalfW - 0.018)
		az := pfZBack + 0.018 + (1.0-math.Sin(ang))*(pfZFront-pfZBack)*0.16
		archPts = append(archPts, pf.Pt(ax, az, 0.016))
	}
	mp.chrome.AddTubePath(archPts, 0.007, 8)

	// Twin angled flippers near the front of the playfield.
	mpnbAddFlippers(mp, pf, rng)

	// Twin triangular slingshots flanking the flippers.
	mpnbAddSlingshots(mp, pf)

	// Glowing mushroom pop bumpers in the upper-mid playfield.
	mpnbAddPopBumpers(mp, cfg, pf, rng)

	// Elevated curved wire / transparent ramps.
	if cfg.ramps > 0 {
		mpnbAddRamps(mp, cfg, pf)
	}

	// Preset-specific signature playfield props.
	switch cfg.preset {
	case "scifi":
		mpnbAddSciFiProps(mp, pf, segs)
	case "horror":
		mpnbAddHorrorProps(mp, pf, segs)
	case "arcade":
		mpnbAddArcadeTargetBanks(mp, pf)
	}

	// Shiny chrome steel pinball resting on the playfield.
	ballR := math.Max(0.012, W*0.020)
	ballX := (rng.Float64() - 0.5) * innerHalfW * 0.65
	ballZ := pfZBack + (pfZFront-pfZBack)*(0.52+rng.Float64()*0.18)
	mp.chrome.AddSphere(pf.Pt(ballX, ballZ, ballR), ballR, segs)

	// 5. Clear inclined glass playfield cover seated inside the side rails.
	glassThick := 0.005
	glassDrop := 0.008
	mp.glass.AddSlopedSlab(
		-innerHalfW+0.002, innerHalfW-0.002,
		zBackboxFront, zFront-lockDepth*0.35,
		cabBackTop-glassDrop-glassThick, cabFrontTop-glassDrop-glassThick,
		cabBackTop-glassDrop, cabFrontTop-glassDrop,
	)
}

// mpnbBuildBackbox constructs the upright backlit backbox with preset silhouette,
// translight panel, speaker grille, and score display.
func mpnbBuildBackbox(cfg mpnbNormalizedOpts, mp *mpnbParts, W, H, zBack, zFront, yBase float64, segs int) {
	bbW := W * 1.06
	if cfg.preset == "retro" {
		bbW = W * 1.02
	} else if cfg.preset == "scifi" {
		bbW = W * 1.12
	}
	halfW := bbW * 0.5
	bbTop := H
	bbH := bbTop - yBase
	if bbH < 0.12 {
		bbH = 0.12
		bbTop = yBase + bbH
	}
	frameT := math.Max(0.025, bbW*0.045)

	switch cfg.preset {
	case "retro":
		// 1950s rounded-top wooden backbox.
		archStartY := yBase + bbH*0.72
		mp.cabinet.AddBox(-halfW, yBase, zBack, halfW, archStartY, zFront)
		// Stepped arch crown reaching exact Y = bbTop.
		archSteps := 8
		archH := bbTop - archStartY
		for i := 0; i < archSteps; i++ {
			t0 := float64(i) / float64(archSteps)
			t1 := float64(i+1) / float64(archSteps)
			y0 := archStartY + archH*math.Sin(t0*math.Pi*0.5)
			y1 := archStartY + archH*math.Sin(t1*math.Pi*0.5)
			w0 := halfW * math.Cos(t0*math.Pi*0.5)
			if i == archSteps-1 {
				w0 = math.Max(w0, halfW*0.18)
			}
			mp.cabinet.AddBox(-w0, y0, zBack, w0, y1, zFront)
		}
		// Warm backlit backglass panel.
		mp.neonA.AddBox(-halfW+frameT, yBase+bbH*0.26, zFront-0.008, halfW-frameT, archStartY-0.015, zFront+0.006)
		// Four mechanical score-reel windows recessed into the lower backglass.
		reelY0 := yBase + bbH*0.07
		reelY1 := yBase + bbH*0.22
		reelSpan := (bbW - frameT*2.6) / 4.0
		for i := 0; i < 4; i++ {
			rx0 := -halfW + frameT*1.3 + float64(i)*reelSpan + 0.010
			rx1 := rx0 + reelSpan - 0.020
			mp.chrome.AddBox(rx0-0.005, reelY0-0.005, zFront, rx1+0.005, reelY1+0.005, zFront+0.010)
			mp.neonB.AddBox(rx0, reelY0, zFront+0.006, rx1, reelY1, zFront+0.013)
		}

	case "horror":
		// Gothic backbox with pointed cathedral arch crown reaching exact Y = bbTop.
		mainTop := yBase + bbH*0.80
		mp.cabinet.AddBox(-halfW, yBase, zBack, halfW, mainTop, zFront)
		// Pointed gothic gable crown.
		gableH := bbTop - mainTop
		mp.cabinet.AddHexahedron(
			mpnbVec3{-halfW * 0.88, mainTop, zBack},
			mpnbVec3{halfW * 0.88, mainTop, zBack},
			mpnbVec3{halfW * 0.88, mainTop, zFront},
			mpnbVec3{-halfW * 0.88, mainTop, zFront},
			mpnbVec3{-halfW * 0.08, bbTop, zBack},
			mpnbVec3{halfW * 0.08, bbTop, zBack},
			mpnbVec3{halfW * 0.08, bbTop, zFront},
			mpnbVec3{-halfW * 0.08, bbTop, zFront},
		)
		// Side gothic spires on the backbox corners.
		for _, sign := range []float64{-1, 1} {
			sx := sign * (halfW - frameT*0.5)
			sz := 0.5 * (zBack + zFront)
			mp.cabinet.AddCylinderOriented(
				mpnbVec3{sx, mainTop, sz},
				mpnbVec3{sx, mainTop + gableH*0.85, sz},
				frameT*0.65, 0.004, 6, 0, true, false, true,
			)
		}
		// Backlit translight panel (crimson/eerie glow) + lower speaker & score panel.
		speakerTop := yBase + bbH*0.21
		mp.neonB.AddBox(-halfW+frameT, speakerTop+0.015, zFront-0.006, halfW-frameT, mainTop-frameT, zFront+0.006)
		// Glowing green dot-matrix score display flanked by round speaker grilles.
		mpnbAddSpeakerAndDMD(mp, halfW, frameT, yBase, speakerTop, zFront, segs, true)

	case "scifi":
		// Sleek faceted space-opera backbox with angled side wings and glowing visor trim.
		mp.cabinet.AddBox(-halfW*0.92, yBase, zBack, halfW*0.92, bbTop-0.025, zFront)
		// Beveled top cap reaching exact Y = bbTop.
		mp.cabinet.AddHexahedron(
			mpnbVec3{-halfW * 0.92, bbTop - 0.025, zBack},
			mpnbVec3{halfW * 0.92, bbTop - 0.025, zBack},
			mpnbVec3{halfW * 0.92, bbTop - 0.025, zFront},
			mpnbVec3{-halfW * 0.92, bbTop - 0.025, zFront},
			mpnbVec3{-halfW * 0.78, bbTop, zBack + 0.015},
			mpnbVec3{halfW * 0.78, bbTop, zBack + 0.015},
			mpnbVec3{halfW * 0.78, bbTop, zFront - 0.010},
			mpnbVec3{-halfW * 0.78, bbTop, zFront - 0.010},
		)
		// Side wing pods with neon edge strips.
		for _, sign := range []float64{-1, 1} {
			xIn := sign * halfW * 0.92
			xOut := sign * halfW
			mp.cabinet.AddBox(math.Min(xIn, xOut), yBase+bbH*0.18, zBack+0.02, math.Max(xIn, xOut), bbTop-bbH*0.14, zFront+0.012)
			mp.neonA.AddBox(math.Min(xIn, xOut), yBase+bbH*0.22, zFront+0.010, math.Max(xIn, xOut), bbTop-bbH*0.18, zFront+0.018)
		}
		speakerTop := yBase + bbH*0.22
		mp.neonA.AddBox(-halfW*0.84, speakerTop+0.018, zFront-0.005, halfW*0.84, bbTop-frameT*1.3, zFront+0.008)
		mpnbAddSpeakerAndDMD(mp, halfW*0.90, frameT, yBase, speakerTop, zFront, segs, false)

	default: // arcade
		// Classic 1980s/90s upright rectangular backbox with chrome trim & backlit translight.
		mp.cabinet.AddBox(-halfW, yBase, zBack, halfW, bbTop, zFront)
		// Subtle chrome top and side bezel strips.
		mp.chrome.AddBox(-halfW-0.004, bbTop-0.014, zFront-0.012, halfW+0.004, bbTop, zFront+0.008)
		speakerTop := yBase + bbH*0.22
		// Large glowing backlit translight art panel.
		mp.neonA.AddBox(-halfW+frameT, speakerTop+0.016, zFront-0.006, halfW-frameT, bbTop-frameT, zFront+0.007)
		// Thin glass cover over translight.
		mp.glass.AddBox(-halfW+frameT*0.95, speakerTop+0.014, zFront+0.007, halfW-frameT*0.95, bbTop-frameT*0.95, zFront+0.011)
		// Speaker panel + glowing dot-matrix score display.
		mpnbAddSpeakerAndDMD(mp, halfW, frameT, yBase, speakerTop, zFront, segs, false)
	}
}

// mpnbAddSpeakerAndDMD adds twin circular speaker grilles flanking a glowing dot-matrix score display.
func mpnbAddSpeakerAndDMD(mp *mpnbParts, halfW, frameT, yBase, speakerTop, zFront float64, segs int, swapNeon bool) {
	panelH := speakerTop - yBase
	midY := yBase + panelH*0.50
	// Dark chrome divider bezel.
	mp.chrome.AddBox(-halfW+frameT*0.7, yBase+0.008, zFront, halfW-frameT*0.7, speakerTop-0.006, zFront+0.008)

	// Central glowing dot-matrix display (DMD).
	dmdW := halfW * 0.88
	dmdH := panelH * 0.56
	dmdTarget := mp.neonB
	if swapNeon {
		dmdTarget = mp.neonA
	}
	dmdTarget.AddBox(-dmdW*0.5, midY-dmdH*0.5, zFront+0.006, dmdW*0.5, midY+dmdH*0.5, zFront+0.014)

	// Twin left/right speaker grilles.
	spkR := math.Min(panelH*0.36, (halfW-dmdW*0.5-frameT)*0.42)
	if spkR > 0.012 {
		spkX := dmdW*0.5 + (halfW-frameT-dmdW*0.5)*0.52
		for _, sign := range []float64{-1, 1} {
			mp.cabinet.AddCylinderOriented(
				mpnbVec3{sign * spkX, midY, zFront + 0.006},
				mpnbVec3{sign * spkX, midY, zFront + 0.014},
				spkR, spkR*0.92, segs, 0, false, false, true,
			)
			mp.chrome.AddCylinderOriented(
				mpnbVec3{sign * spkX, midY, zFront + 0.013},
				mpnbVec3{sign * spkX, midY, zFront + 0.017},
				spkR*0.38, spkR*0.32, segs, 0, false, false, true,
			)
		}
	}
}

// mpnbAddPlayfieldRail places a narrow divider rail along the sloped playfield.
func mpnbAddPlayfieldRail(m *mpnbSubmesh, pf mpnbPlayfieldFrame, x, zBack, zFront, thick, h float64) {
	m.AddSlopedSlab(
		x-thick*0.5, x+thick*0.5,
		zBack, zFront,
		pf.yAt(zBack), pf.yAt(zFront),
		pf.yAt(zBack)+h, pf.yAt(zFront)+h,
	)
}

// mpnbAddFlippers builds twin angled pinball flippers with pivot posts and tapered bats.
func mpnbAddFlippers(mp *mpnbParts, pf mpnbPlayfieldFrame, rng *mpnbRNG) {
	span := pf.zFront - pf.zBack
	flipZ := pf.zFront - span*0.185
	pivotOffsetX := pf.innerHalfW * 0.44
	flipLen := pf.innerHalfW * 0.40
	flipH := 0.024
	baseR := 0.015
	tipR := 0.008
	nUp := pf.Normal()

	for _, sign := range []float64{-1, 1} {
		// Subtle deterministic angle jitter from seed.
		ang := (0.44 + (rng.Float64()-0.5)*0.06) * sign
		pivotX := sign * pivotOffsetX
		tipX := pivotX - sign*flipLen*math.Cos(math.Abs(ang))
		tipZ := flipZ + flipLen*math.Sin(math.Abs(ang))

		pPivotBot := pf.Pt(pivotX, flipZ, 0.0)
		pPivotTop := pf.Pt(pivotX, flipZ, flipH)
		pTipBot := pf.Pt(tipX, tipZ, 0.0)
		pTipTop := pf.Pt(tipX, tipZ, flipH)

		// Pivot cylinder & tip cylinder.
		mp.chrome.AddCylinderOriented(pPivotBot, pPivotTop, baseR, baseR, 12, 0, false, true, true)
		mp.neonA.AddCylinderOriented(pTipBot, pTipTop, tipR, tipR, 10, 0, false, true, true)

		// Flipper bat body connecting pivot to tip.
		dir := mpnbUnit(mpnbSub(pTipBot, pPivotBot))
		side := mpnbUnit(mpnbCross(nUp, dir))
		center := mpnbScale(mpnbAdd(pPivotBot, pTipBot), 0.5)
		center = mpnbAdd(center, mpnbScale(nUp, flipH*0.5))
		mp.cabinet.AddOrientedBox(center, side, nUp, dir, 0.011, flipH*0.48, flipLen*0.5)
		// Rubber bumper ring around flipper top edge.
		mp.neonB.AddOrientedBox(mpnbAdd(center, mpnbScale(nUp, flipH*0.26)), side, nUp, dir, 0.0125, flipH*0.16, flipLen*0.48)
	}
}

// mpnbAddSlingshots places triangular slingshot bumpers above the left and right flippers.
func mpnbAddSlingshots(mp *mpnbParts, pf mpnbPlayfieldFrame) {
	span := pf.zFront - pf.zBack
	slingZFront := pf.zFront - span*0.24
	slingZBack := pf.zFront - span*0.39
	slingH := 0.026
	nUp := pf.Normal()

	for _, sign := range []float64{-1, 1} {
		xOuter := sign * (pf.innerHalfW - 0.068)
		xInner := sign * (pf.innerHalfW - 0.145)
		pA := pf.Pt(xOuter, slingZBack, 0)
		pB := pf.Pt(xOuter, slingZFront, 0)
		pC := pf.Pt(xInner, slingZFront+0.015, 0)

		// Three corner chrome posts.
		for _, p := range []mpnbVec3{pA, pB, pC} {
			mp.chrome.AddCylinderOriented(p, mpnbAdd(p, mpnbScale(nUp, slingH)), 0.008, 0.008, 8, 0, false, true, true)
		}
		// Illuminated slingshot top cover plate.
		tA := mpnbAdd(pA, mpnbScale(nUp, slingH*0.85))
		tB := mpnbAdd(pB, mpnbScale(nUp, slingH*0.85))
		tC := mpnbAdd(pC, mpnbScale(nUp, slingH*0.85))
		bA := mpnbAdd(pA, mpnbScale(nUp, 0.004))
		bB := mpnbAdd(pB, mpnbScale(nUp, 0.004))
		bC := mpnbAdd(pC, mpnbScale(nUp, 0.004))
		if sign < 0 {
			mp.neonB.AddFlatQuad(tA, tB, tC, tC)
			mp.playfield.AddFlatQuad(bA, bB, tB, tA)
			mp.playfield.AddFlatQuad(bB, bC, tC, tB)
			mp.playfield.AddFlatQuad(bC, bA, tA, tC)
		} else {
			mp.neonB.AddFlatQuad(tA, tC, tB, tB)
			mp.playfield.AddFlatQuad(bB, bA, tA, tB)
			mp.playfield.AddFlatQuad(bC, bB, tB, tC)
			mp.playfield.AddFlatQuad(bA, bC, tC, tA)
		}
	}
}

// mpnbAddPopBumpers places glowing mushroom pop bumpers in the upper-mid playfield.
func mpnbAddPopBumpers(mp *mpnbParts, cfg mpnbNormalizedOpts, pf mpnbPlayfieldFrame, rng *mpnbRNG) {
	span := pf.zFront - pf.zBack
	nUp := pf.Normal()
	usableHalfW := pf.innerHalfW - 0.085
	bumperR := math.Min(0.036, usableHalfW*0.26)
	if cfg.bumpers > 5 {
		bumperR *= 0.84
	}
	bumperH := 0.044

	// Compute classic triangular cluster for 3 bumpers, or balanced arc/grid for 1..8.
	coords := make([][2]float64, 0, cfg.bumpers)
	centerZ := pf.zBack + span*0.30
	switch cfg.bumpers {
	case 1:
		coords = append(coords, [2]float64{-0.015, centerZ})
	case 2:
		coords = append(coords, [2]float64{-usableHalfW * 0.40, centerZ}, [2]float64{usableHalfW * 0.30, centerZ + span*0.04})
	case 3:
		coords = append(coords,
			[2]float64{-usableHalfW * 0.42, centerZ - span*0.04},
			[2]float64{usableHalfW * 0.32, centerZ - span*0.04},
			[2]float64{-usableHalfW * 0.05, centerZ + span*0.08},
		)
	default:
		cols := 3
		if cfg.bumpers == 4 {
			cols = 2
		}
		rows := (cfg.bumpers + cols - 1) / cols
		idx := 0
		for r := 0; r < rows && idx < cfg.bumpers; r++ {
			inRow := cols
			if rem := cfg.bumpers - idx; rem < inRow {
				inRow = rem
			}
			rz := pf.zBack + span*(0.22+0.12*float64(r))
			for c := 0; c < inRow; c++ {
				frac := 0.0
				if inRow > 1 {
					frac = -1.0 + 2.0*float64(c)/float64(inRow-1)
				}
				rx := frac*(usableHalfW*0.56) - 0.018
				coords = append(coords, [2]float64{rx, rz})
				idx++
			}
		}
	}

	for i, c := range coords {
		jx := (rng.Float64() - 0.5) * 0.012
		jz := (rng.Float64() - 0.5) * 0.012
		base := pf.Pt(c[0]+jx, c[1]+jz, 0)
		skirtTop := mpnbAdd(base, mpnbScale(nUp, bumperH*0.22))
		ringTop := mpnbAdd(base, mpnbScale(nUp, bumperH*0.64))
		capTop := mpnbAdd(base, mpnbScale(nUp, bumperH))

		// Chrome bumper skirt and metallic actuator ring.
		mp.chrome.AddCylinderOriented(base, skirtTop, bumperR*1.12, bumperR*0.82, cfg.segments, 0, false, true, true)
		mp.chrome.AddCylinderOriented(skirtTop, ringTop, bumperR*0.62, bumperR*0.68, cfg.segments, 0, false, false, false)

		// Glowing mushroom cap (alternating neonA/neonB on multi-bumper layouts, eerie green on horror).
		capTarget := mp.neonA
		if cfg.preset != "horror" && i%2 == 1 {
			capTarget = mp.neonB
		}
		capTarget.AddCylinderOriented(ringTop, capTop, bumperR*1.04, bumperR*0.72, cfg.segments, 0, false, true, true)
		capTarget.AddSphere(mpnbAdd(base, mpnbScale(nUp, bumperH*0.92)), bumperR*0.58, cfg.segments)
	}
}

// mpnbAddRamps builds elevated curved wire (or transparent scifi) ramps looping over the playfield.
func mpnbAddRamps(mp *mpnbParts, cfg mpnbNormalizedOpts, pf mpnbPlayfieldFrame) {
	span := pf.zFront - pf.zBack
	nUp := pf.Normal()
	tubeR := 0.0055
	steps := 14

	for r := 0; r < cfg.ramps; r++ {
		sideSign := -1.0
		if r%2 == 1 {
			sideSign = 1.0
		}
		elevation := 0.048 + float64(r)*0.022
		railOffset := 0.022
		entryX := sideSign * pf.innerHalfW * (0.28 + 0.14*float64(r%2))
		outerX := sideSign * (pf.innerHalfW - 0.068)
		entryZ := pf.zBack + span*(0.46-0.06*float64(r))
		apexZ := pf.zBack + span*(0.14+0.05*float64(r))
		exitZ := pf.zFront - span*0.32

		leftPts := make([]mpnbVec3, 0, steps+1)
		rightPts := make([]mpnbVec3, 0, steps+1)
		centerPts := make([]mpnbVec3, 0, steps+1)

		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			// Smooth quadratic curve from mid-playfield entry up to apex and back down along flank.
			var x, z, lift float64
			if t < 0.5 {
				u := t * 2.0
				x = entryX + (outerX-entryX)*u*u
				z = entryZ + (apexZ-entryZ)*u
				lift = 0.006 + elevation*math.Sin(u*math.Pi*0.5)
			} else {
				u := (t - 0.5) * 2.0
				x = outerX
				z = apexZ + (exitZ-apexZ)*u
				lift = elevation*(1.0-0.65*u) + 0.010
			}
			cPt := pf.Pt(x, z, lift)
			centerPts = append(centerPts, cPt)
			leftPts = append(leftPts, pf.Pt(x-railOffset, z, lift+0.006))
			rightPts = append(rightPts, pf.Pt(x+railOffset, z, lift+0.006))

			// Vertical chrome support posts along the ramp.
			if i == 4 || i == 9 || i == steps-1 {
				basePt := pf.Pt(x, z, 0)
				mp.chrome.AddCylinderOriented(basePt, cPt, 0.0045, 0.0045, 6, 0, false, true, true)
			}
		}

		// Twin chrome wire rails.
		mp.chrome.AddTubePath(leftPts, tubeR, 8)
		mp.chrome.AddTubePath(rightPts, tubeR, 8)

		// Transparent upper ramp bed on scifi, or cross-ties on wire ramps.
		if cfg.preset == "scifi" {
			for i := 0; i < len(leftPts)-1; i++ {
				a := mpnbAdd(leftPts[i], mpnbScale(nUp, -0.004))
				b := mpnbAdd(rightPts[i], mpnbScale(nUp, -0.004))
				c := mpnbAdd(rightPts[i+1], mpnbScale(nUp, -0.004))
				d := mpnbAdd(leftPts[i+1], mpnbScale(nUp, -0.004))
				mp.glass.AddFlatQuad(a, b, c, d)
			}
		} else {
			for i := 2; i < len(leftPts)-1; i += 3 {
				mp.chrome.AddCylinderOriented(leftPts[i], rightPts[i], tubeR*0.75, tubeR*0.75, 6, 0, false, true, true)
			}
		}
	}
}

// mpnbAddSciFiProps adds neon cyan/magenta playfield light strips and a glowing flying-saucer target.
func mpnbAddSciFiProps(mp *mpnbParts, pf mpnbPlayfieldFrame, segs int) {
	span := pf.zFront - pf.zBack
	nUp := pf.Normal()

	// Neon cyan & magenta playfield side light strips.
	stripZ0 := pf.zBack + span*0.18
	stripZ1 := pf.zFront - span*0.22
	mp.neonA.AddSlopedSlab(-pf.innerHalfW+0.004, -pf.innerHalfW+0.016, stripZ0, stripZ1, pf.yAt(stripZ0), pf.yAt(stripZ1), pf.yAt(stripZ0)+0.012, pf.yAt(stripZ1)+0.012)
	mp.neonB.AddSlopedSlab(pf.innerHalfW-0.062, pf.innerHalfW-0.050, stripZ0, stripZ1, pf.yAt(stripZ0), pf.yAt(stripZ1), pf.yAt(stripZ0)+0.012, pf.yAt(stripZ1)+0.012)

	// Glowing flying-saucer target suspended over the upper-right playfield.
	saucerX := pf.innerHalfW * 0.34
	saucerZ := pf.zBack + span*0.20
	saucerBase := pf.Pt(saucerX, saucerZ, 0)
	saucerMid := mpnbAdd(saucerBase, mpnbScale(nUp, 0.042))
	saucerTop := mpnbAdd(saucerBase, mpnbScale(nUp, 0.056))
	saucerR := math.Min(0.052, pf.innerHalfW*0.20)

	mp.chrome.AddCylinderOriented(saucerBase, saucerMid, 0.009, 0.009, 8, 0, false, true, false)
	mp.chrome.AddCylinderOriented(mpnbAdd(saucerMid, mpnbScale(nUp, -0.006)), saucerMid, saucerR*0.45, saucerR, segs, 0, false, true, false)
	mp.chrome.AddCylinderOriented(saucerMid, saucerTop, saucerR, saucerR*0.45, segs, 0, false, false, true)
	mp.neonA.AddSphere(saucerTop, saucerR*0.42, segs)
}

// mpnbAddHorrorProps adds gothic tombstone and haunted-castle turret props to the playfield.
func mpnbAddHorrorProps(mp *mpnbParts, pf mpnbPlayfieldFrame, segs int) {
	span := pf.zFront - pf.zBack
	nUp := pf.Normal()

	// Miniature haunted castle keep with twin pointed turrets in the upper-left playfield.
	castleX := -pf.innerHalfW * 0.42
	castleZ := pf.zBack + span*0.18
	cCenter := pf.Pt(castleX, castleZ, 0.032)
	ux := mpnbVec3{1, 0, 0}
	uz := mpnbUnit(mpnbCross(ux, nUp))
	mp.cabinet.AddOrientedBox(cCenter, ux, nUp, uz, 0.046, 0.032, 0.032)
	// Glowing eerie green castle window.
	mp.neonA.AddOrientedBox(mpnbAdd(cCenter, mpnbScale(uz, 0.033)), ux, nUp, uz, 0.014, 0.016, 0.003)
	// Twin pointed gothic turrets.
	for _, sign := range []float64{-1, 1} {
		tBase := pf.Pt(castleX+sign*0.042, castleZ, 0)
		tWallTop := mpnbAdd(tBase, mpnbScale(nUp, 0.068))
		tSpireTop := mpnbAdd(tBase, mpnbScale(nUp, 0.105))
		mp.cabinet.AddCylinderOriented(tBase, tWallTop, 0.018, 0.016, segs, 0, false, true, true)
		mp.cabinet.AddCylinderOriented(tWallTop, tSpireTop, 0.021, 0.002, segs, 0, false, true, true)
	}

	// Three miniature stone tombstones near the mid-right playfield.
	for i := 0; i < 3; i++ {
		tx := pf.innerHalfW*0.32 - float64(i)*0.042
		tz := pf.zBack + span*(0.52+0.04*float64(i%2))
		tc := pf.Pt(tx, tz, 0.020)
		mp.chrome.AddOrientedBox(tc, ux, nUp, uz, 0.014, 0.020, 0.006)
		mp.neonB.AddOrientedBox(mpnbAdd(tc, mpnbScale(nUp, 0.022)), ux, nUp, uz, 0.010, 0.005, 0.005)
	}
}

// mpnbAddArcadeTargetBanks adds drop-target banks and glowing insert arrows for the classic arcade preset.
func mpnbAddArcadeTargetBanks(mp *mpnbParts, pf mpnbPlayfieldFrame) {
	span := pf.zFront - pf.zBack
	nUp := pf.Normal()
	ux := mpnbVec3{1, 0, 0}
	uz := mpnbUnit(mpnbCross(ux, nUp))

	// Row of 4 glowing drop targets on the left flank.
	for i := 0; i < 4; i++ {
		tz := pf.zBack + span*(0.42+0.055*float64(i))
		tx := -pf.innerHalfW + 0.042
		tc := pf.Pt(tx, tz, 0.014)
		target := mp.neonA
		if i%2 == 1 {
			target = mp.neonB
		}
		target.AddOrientedBox(tc, ux, nUp, uz, 0.006, 0.014, 0.014)
	}
	// Glowing center playfield bonus insert strips.
	for i := 0; i < 3; i++ {
		iz := pf.zFront - span*(0.30+0.08*float64(i))
		ic := pf.Pt(0, iz, 0.003)
		mp.neonB.AddOrientedBox(ic, ux, nUp, uz, 0.026-float64(i)*0.004, 0.0025, 0.014)
	}
}

// mpnbBuildTabletop builds a compact wooden vintage bagatelle tabletop pinball board
// with brass pins, arched scoring pockets, spring plunger, and low glass cover.
func mpnbBuildTabletop(cfg mpnbNormalizedOpts, rng *mpnbRNG, mp *mpnbParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	slopeRad := cfg.playfieldSlope * math.Pi / 180.0
	tanSlope := math.Tan(slopeRad)

	zBack := -L * 0.5
	zFront := L * 0.5
	wallT := math.Max(0.016, W*0.055)
	innerHalfW := W*0.5 - wallT

	// Short wooden/brass tabletop feet grounded at Y = 0.
	footH := math.Min(0.022, H*0.14)
	footR := math.Max(0.010, W*0.038)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (W*0.5 - footR*1.4)
			fz := sz * (L*0.5 - footR*1.4)
			mp.chrome.AddCylinderOriented(
				mpnbVec3{fx, 0, fz},
				mpnbVec3{fx, footH, fz},
				footR*0.85, footR, segs, 0, false, true, true,
			)
		}
	}

	// Sloped wooden box body; rear top reaches exact Y = H.
	rise := L * tanSlope
	maxRise := H * 0.48
	if rise > maxRise {
		rise = maxRise
		tanSlope = rise / L
		slopeRad = math.Atan(tanSlope)
	}
	yTopBack := H
	yTopFront := math.Max(footH+0.045, H-rise)
	yBotFront := footH
	yBotBack := footH + rise*0.35

	// Wooden base board & perimeter rails.
	baseThick := math.Max(0.014, (yTopFront-yBotFront)*0.28)
	mp.cabinet.AddSlopedSlab(-W*0.5, W*0.5, zBack, zFront, yBotBack, yBotFront, yBotBack+baseThick, yBotFront+baseThick)
	mp.cabinet.AddSlopedSlab(-W*0.5, -innerHalfW, zBack, zFront, yBotBack+baseThick, yBotFront+baseThick, yTopBack, yTopFront)
	mp.cabinet.AddSlopedSlab(innerHalfW, W*0.5, zBack, zFront, yBotBack+baseThick, yBotFront+baseThick, yTopBack, yTopFront)
	mp.cabinet.AddBox(-innerHalfW, yBotFront+baseThick, zFront-wallT, innerHalfW, yTopFront, zFront)
	mp.cabinet.AddBox(-innerHalfW, yBotBack+baseThick, zBack, innerHalfW, yTopBack, zBack+wallT)

	// Brass corner accent brackets.
	brW := wallT * 1.15
	mp.chrome.AddBox(-W*0.5-0.002, yBotFront, zFront-brW, -W*0.5+brW, yTopFront+0.002, zFront+0.002)
	mp.chrome.AddBox(W*0.5-brW, yBotFront, zFront-brW, W*0.5+0.002, yTopFront+0.002, zFront+0.002)

	// Playfield deck inside the wooden frame.
	pfZBack := zBack + wallT
	pfZFront := zFront - wallT
	pfYFront := yBotFront + baseThick + 0.004
	pf := mpnbPlayfieldFrame{
		zBack:      pfZBack,
		zFront:     pfZFront,
		yFront:     pfYFront,
		slopeRad:   slopeRad,
		tanSlope:   tanSlope,
		sinSlope:   math.Sin(slopeRad),
		cosSlope:   math.Cos(slopeRad),
		innerHalfW: innerHalfW,
	}
	mp.playfield.AddSlopedSlab(
		-innerHalfW, innerHalfW,
		pfZBack, pfZFront,
		pf.yAt(pfZBack)-0.006, pf.yAt(pfZFront)-0.006,
		pf.yAt(pfZBack), pf.yAt(pfZFront),
	)

	// Right-side shooter lane divider & brass spring plunger.
	shooterX := innerHalfW - math.Max(0.026, W*0.09)
	mpnbAddPlayfieldRail(mp.cabinet, pf, shooterX, pfZBack+(pfZFront-pfZBack)*0.24, pfZFront, 0.008, 0.020)

	plungerX := 0.5 * (shooterX + innerHalfW)
	plungerY := pf.yAt(pfZFront) + 0.010
	plungerLen := L * 0.11
	mp.chrome.AddCylinderOriented(
		mpnbVec3{plungerX, plungerY, zFront},
		mpnbVec3{plungerX, plungerY, zFront + plungerLen},
		0.0045, 0.0045, segs, 0, false, true, true,
	)
	mp.chrome.AddSphere(mpnbVec3{plungerX, plungerY, zFront + plungerLen + 0.010}, 0.012, segs)

	// Arched upper brass rebound rail at the back of the bagatelle board.
	archPts := make([]mpnbVec3, 0, 13)
	for i := 0; i <= 12; i++ {
		t := float64(i) / 12.0
		ang := math.Pi * t
		ax := math.Cos(ang) * (innerHalfW - 0.012)
		az := pfZBack + 0.012 + (1.0-math.Sin(ang))*(pfZFront-pfZBack)*0.22
		archPts = append(archPts, pf.Pt(ax, az, 0.012))
	}
	mp.chrome.AddTubePath(archPts, 0.005, 8)

	// Arched scoring pockets (cupped brass wire arches + colored scoring rings).
	nUp := pf.Normal()
	span := pfZFront - pfZBack
	pocketCount := cfg.bumpers
	if pocketCount < 3 {
		pocketCount = 3
	}
	usableW := shooterX - (-innerHalfW) - 0.04
	pocketCenterX := 0.5 * (-innerHalfW + shooterX)
	for i := 0; i < pocketCount; i++ {
		row := i / 3
		col := i % 3
		inRow := 3
		if rem := pocketCount - row*3; rem < inRow {
			inRow = rem
		}
		frac := 0.0
		if inRow > 1 {
			frac = -1.0 + 2.0*float64(col)/float64(inRow-1)
		}
		px := pocketCenterX + frac*(usableW*0.36) + (rng.Float64()-0.5)*0.008
		pz := pfZBack + span*(0.24+0.18*float64(row)) + (rng.Float64()-0.5)*0.008
		pR := math.Min(0.024, usableW*0.14)

		// Colored pocket disk.
		pocketTarget := mp.neonA
		if i%2 == 1 {
			pocketTarget = mp.neonB
		}
		base := pf.Pt(px, pz, 0)
		pocketTarget.AddCylinderOriented(base, mpnbAdd(base, mpnbScale(nUp, 0.003)), pR, pR, segs, 0, false, true, true)

		// U-shaped brass nail cup catching balls from above.
		cupPts := make([]mpnbVec3, 0, 7)
		for k := 0; k <= 6; k++ {
			a := math.Pi * float64(k) / 6.0
			cx := px + math.Cos(a)*pR
			cz := pz + math.Sin(a)*pR
			cupPts = append(cupPts, pf.Pt(cx, cz, 0.010))
		}
		mp.chrome.AddTubePath(cupPts, 0.003, 6)
	}

	// Grid of upright vintage brass deflection pins across the board.
	pinR := 0.0032
	pinH := 0.018
	for row := 0; row < 4; row++ {
		pz := pfZBack + span*(0.30+0.15*float64(row))
		cols := 4 + (row % 2)
		for col := 0; col < cols; col++ {
			frac := -1.0 + 2.0*float64(col)/float64(cols-1)
			px := pocketCenterX + frac*(usableW*0.44) + (rng.Float64()-0.5)*0.006
			pBase := pf.Pt(px, pz, 0)
			pTop := mpnbAdd(pBase, mpnbScale(nUp, pinH))
			mp.chrome.AddCylinderOriented(pBase, pTop, pinR, pinR*0.8, 8, 0, false, false, true)
			mp.chrome.AddSphere(pTop, pinR*1.25, 8)
		}
	}

	// Optional elevated brass wire ball-return guides when ramps > 0.
	for r := 0; r < cfg.ramps; r++ {
		side := -1.0
		if r%2 == 1 {
			side = 1.0
		}
		rx := pocketCenterX + side*usableW*0.42
		pts := []mpnbVec3{
			pf.Pt(rx, pfZBack+span*0.20, 0.012),
			pf.Pt(rx, pfZBack+span*0.45, 0.024+0.006*float64(r)),
			pf.Pt(rx, pfZFront-span*0.18, 0.012),
		}
		mp.chrome.AddTubePath(pts, 0.0035, 6)
	}

	// Two steel bagatelle pinballs on the board.
	ballR := math.Max(0.007, W*0.022)
	mp.chrome.AddSphere(pf.Pt(plungerX, pfZFront-0.035, ballR), ballR, segs)
	mp.chrome.AddSphere(pf.Pt(pocketCenterX+(rng.Float64()-0.5)*usableW*0.4, pfZBack+span*0.58, ballR), ballR, segs)

	// Recessed clear glass cover pane.
	glassDrop := 0.006
	mp.glass.AddSlopedSlab(
		-innerHalfW+0.002, innerHalfW-0.002,
		pfZBack, pfZFront,
		yTopBack-glassDrop-0.003, yTopFront-glassDrop-0.003,
		yTopBack-glassDrop, yTopFront-glassDrop,
	)
}

// Deterministic splitmix64 PRNG.
type mpnbRNG struct {
	state uint64
}

func mpnbNewRNG(seed int64) *mpnbRNG {
	s := uint64(seed) ^ 0x517cc1b727220a95
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mpnbRNG{state: s}
}

func (r *mpnbRNG) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpnbRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(1<<53)
}

func mpnbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpnbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mpnbIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpnbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpnbParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, errR := strconv.ParseUint(s[1:3], 16, 8)
	g, errG := strconv.ParseUint(s[3:5], 16, 8)
	b, errB := strconv.ParseUint(s[5:7], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid #RRGGBB hex color %q", s)
	}
	return [3]float64{
		mpnbSRGBToLinear(float64(r) / 255.0),
		mpnbSRGBToLinear(float64(g) / 255.0),
		mpnbSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpnbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpinball-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
