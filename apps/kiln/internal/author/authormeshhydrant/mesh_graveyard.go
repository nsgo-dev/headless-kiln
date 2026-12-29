package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgrvyDefaultPreset   = "gothic"
	mgrvyDefaultWidth    = 12.0
	mgrvyDefaultDepth    = 12.0
	mgrvyDefaultGraves   = 12
	mgrvyDefaultFence    = true
	mgrvyDefaultGate     = true
	mgrvyDefaultLeaning  = 0.35
	mgrvyDefaultSegments = 12
	mgrvyDefaultSeed     = int64(1)

	mgrvyMinDim      = 4.0
	mgrvyMaxDim      = 60.0
	mgrvyMinGraves   = 2
	mgrvyMaxGraves   = 64
	mgrvyMinSegments = 6
	mgrvyMaxSegments = 32
)

// MeshGraveyardOptions configures BuildMeshGraveyard and WriteMeshGraveyardGLB.
type MeshGraveyardOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Graves      int
	Fence       bool
	Gate        bool
	Leaning     float64
	Segments    int
	Seed        int64
	StoneColor  string
	IronColor   string
	GroundColor string
	MossColor   string
	GlowColor   string
}

// DefaultMeshGraveyardOptions returns the default procedural graveyard diorama options.
func DefaultMeshGraveyardOptions() MeshGraveyardOptions {
	return MeshGraveyardOptions{
		Preset:   mgrvyDefaultPreset,
		Width:    mgrvyDefaultWidth,
		Depth:    mgrvyDefaultDepth,
		Graves:   mgrvyDefaultGraves,
		Fence:    mgrvyDefaultFence,
		Gate:     mgrvyDefaultGate,
		Leaning:  mgrvyDefaultLeaning,
		Segments: mgrvyDefaultSegments,
		Seed:     mgrvyDefaultSeed,
	}
}

// MeshGraveyardReport summarizes a BuildMeshGraveyard or WriteMeshGraveyardGLB run.
type MeshGraveyardReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Graves    int        `json:"graves"`
	Fence     bool       `json:"fence"`
	Gate      bool       `json:"gate"`
	Leaning   float64    `json:"leaning"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrvyPresetPalette struct {
	stoneHex      string
	ironHex       string
	groundHex     string
	mossHex       string
	timberHex     string
	glowHex       string
	stoneRough    float32
	stoneMetal    float32
	ironRough     float32
	ironMetal     float32
	groundRough   float32
	mossRough     float32
	timberRough   float32
	emissiveScale float32
}

func mgrvyPaletteForPreset(preset string) mgrvyPresetPalette {
	switch preset {
	case "medieval":
		return mgrvyPresetPalette{
			stoneHex:      "#6f736e",
			ironHex:       "#343638",
			groundHex:     "#4b4232",
			mossHex:       "#446234",
			timberHex:     "#59412c",
			glowHex:       "#ffbe66",
			stoneRough:    0.88,
			stoneMetal:    0.02,
			ironRough:     0.54,
			ironMetal:     0.80,
			groundRough:   0.94,
			mossRough:     0.90,
			timberRough:   0.86,
			emissiveScale: 1.4,
		}
	case "haunted":
		return mgrvyPresetPalette{
			stoneHex:      "#5a6066",
			ironHex:       "#22262c",
			groundHex:     "#2e2a28",
			mossHex:       "#344e3c",
			timberHex:     "#3b2e26",
			glowHex:       "#44ffaa",
			stoneRough:    0.86,
			stoneMetal:    0.04,
			ironRough:     0.46,
			ironMetal:     0.84,
			groundRough:   0.95,
			mossRough:     0.88,
			timberRough:   0.88,
			emissiveScale: 2.2,
		}
	case "japanese":
		return mgrvyPresetPalette{
			stoneHex:      "#8a8d8c",
			ironHex:       "#2e3230",
			groundHex:     "#a4a29a",
			mossHex:       "#3d6836",
			timberHex:     "#c8ad82",
			glowHex:       "#ffd278",
			stoneRough:    0.78,
			stoneMetal:    0.04,
			ironRough:     0.42,
			ironMetal:     0.82,
			groundRough:   0.92,
			mossRough:     0.88,
			timberRough:   0.78,
			emissiveScale: 1.6,
		}
	case "memorial":
		return mgrvyPresetPalette{
			stoneHex:      "#dcded8",
			ironHex:       "#464c52",
			groundHex:     "#466838",
			mossHex:       "#34582a",
			timberHex:     "#6b4f34",
			glowHex:       "#ffe6a8",
			stoneRough:    0.58,
			stoneMetal:    0.03,
			ironRough:     0.34,
			ironMetal:     0.88,
			groundRough:   0.90,
			mossRough:     0.86,
			timberRough:   0.74,
			emissiveScale: 1.3,
		}
	default: // gothic
		return mgrvyPresetPalette{
			stoneHex:      "#787b7e",
			ironHex:       "#25282e",
			groundHex:     "#403c35",
			mossHex:       "#3b5434",
			timberHex:     "#44352a",
			glowHex:       "#ffaa44",
			stoneRough:    0.82,
			stoneMetal:    0.03,
			ironRough:     0.44,
			ironMetal:     0.86,
			groundRough:   0.93,
			mossRough:     0.89,
			timberRough:   0.85,
			emissiveScale: 1.7,
		}
	}
}

type mgrvyNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	graves      int
	fence       bool
	gate        bool
	leaning     float64
	segments    int
	seed        int64
	stoneColor  [3]float64
	ironColor   [3]float64
	groundColor [3]float64
	mossColor   [3]float64
	timberColor [3]float64
	glowColor   [3]float64
	palette     mgrvyPresetPalette
}

func mgrvyNormalizeOptions(opts MeshGraveyardOptions) (mgrvyNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgrvyDefaultPreset
	}
	switch preset {
	case "gothic", "medieval", "haunted", "japanese", "memorial":
	default:
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: unsupported preset %q (want gothic, medieval, haunted, japanese, or memorial)", opts.Preset)
	}

	if !mgrvyIsFinite(opts.Width) || opts.Width < mgrvyMinDim || opts.Width > mgrvyMaxDim {
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: width must be in [%.1f, %.1f], got %v", mgrvyMinDim, mgrvyMaxDim, opts.Width)
	}
	if !mgrvyIsFinite(opts.Depth) || opts.Depth < mgrvyMinDim || opts.Depth > mgrvyMaxDim {
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: depth must be in [%.1f, %.1f], got %v", mgrvyMinDim, mgrvyMaxDim, opts.Depth)
	}
	if opts.Graves < mgrvyMinGraves || opts.Graves > mgrvyMaxGraves {
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: graves must be in [%d, %d], got %d", mgrvyMinGraves, mgrvyMaxGraves, opts.Graves)
	}
	if !mgrvyIsFinite(opts.Leaning) || opts.Leaning < 0 || opts.Leaning > 1 {
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: leaning must be in [0, 1], got %v", opts.Leaning)
	}
	if opts.Segments < mgrvyMinSegments || opts.Segments > mgrvyMaxSegments {
		return mgrvyNormalizedOpts{}, fmt.Errorf("gen mesh graveyard: segments must be in [%d, %d], got %d", mgrvyMinSegments, mgrvyMaxSegments, opts.Segments)
	}

	pal := mgrvyPaletteForPreset(preset)
	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mgrvyParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneCol, err := parseColor(opts.StoneColor, pal.stoneHex, "stone-color")
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}
	ironCol, err := parseColor(opts.IronColor, pal.ironHex, "iron-color")
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}
	groundCol, err := parseColor(opts.GroundColor, pal.groundHex, "ground-color")
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}
	mossCol, err := parseColor(opts.MossColor, pal.mossHex, "moss-color")
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}
	timberCol, err := mgrvyParseHexRGBLinear(pal.timberHex)
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}
	glowCol, err := parseColor(opts.GlowColor, pal.glowHex, "glow-color")
	if err != nil {
		return mgrvyNormalizedOpts{}, err
	}

	return mgrvyNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		graves:      opts.Graves,
		fence:       opts.Fence,
		gate:        opts.Gate,
		leaning:     opts.Leaning,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneCol,
		ironColor:   ironCol,
		groundColor: groundCol,
		mossColor:   mossCol,
		timberColor: timberCol,
		glowColor:   glowCol,
		palette:     pal,
	}, nil
}

type mgrvyScene struct {
	stone  *mgrvySubmesh
	iron   *mgrvySubmesh
	ground *mgrvySubmesh
	moss   *mgrvySubmesh
	timber *mgrvySubmesh
	glow   *mgrvySubmesh
}

// BuildMeshGraveyard constructs a deterministic procedural graveyard environment diorama model.
func BuildMeshGraveyard(opts MeshGraveyardOptions) (*scenemodel.Built, MeshGraveyardReport, error) {
	cfg, err := mgrvyNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGraveyardReport{}, err
	}

	sc := &mgrvyScene{
		stone:  &mgrvySubmesh{},
		iron:   &mgrvySubmesh{},
		ground: &mgrvySubmesh{},
		moss:   &mgrvySubmesh{},
		timber: &mgrvySubmesh{},
		glow:   &mgrvySubmesh{},
	}
	rng := mgrvyNewRNG(cfg.seed)

	switch cfg.preset {
	case "gothic":
		mgrvyBuildGothic(cfg, rng, sc)
	case "medieval":
		mgrvyBuildMedieval(cfg, rng, sc)
	case "haunted":
		mgrvyBuildHaunted(cfg, rng, sc)
	case "japanese":
		mgrvyBuildJapanese(cfg, rng, sc)
	case "memorial":
		mgrvyBuildMemorial(cfg, rng, sc)
	}

	pal := cfg.palette
	specs := []struct {
		sub *mgrvySubmesh
		mat scenemodel.Material
	}{
		{
			sub: sc.stone,
			mat: scenemodel.Material{
				Name: "graveyard_stone",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
		{
			sub: sc.iron,
			mat: scenemodel.Material{
				Name: "graveyard_iron",
				BaseColor: math3d.Vec4{
					X: float32(cfg.ironColor[0]),
					Y: float32(cfg.ironColor[1]),
					Z: float32(cfg.ironColor[2]),
					W: 1.0,
				},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: sc.ground,
			mat: scenemodel.Material{
				Name: "graveyard_ground",
				BaseColor: math3d.Vec4{
					X: float32(cfg.groundColor[0]),
					Y: float32(cfg.groundColor[1]),
					Z: float32(cfg.groundColor[2]),
					W: 1.0,
				},
				Roughness: pal.groundRough,
				Metallic:  0.0,
			},
		},
		{
			sub: sc.moss,
			mat: scenemodel.Material{
				Name: "graveyard_moss",
				BaseColor: math3d.Vec4{
					X: float32(cfg.mossColor[0]),
					Y: float32(cfg.mossColor[1]),
					Z: float32(cfg.mossColor[2]),
					W: 1.0,
				},
				Roughness: pal.mossRough,
				Metallic:  0.0,
			},
		},
		{
			sub: sc.timber,
			mat: scenemodel.Material{
				Name: "graveyard_timber",
				BaseColor: math3d.Vec4{
					X: float32(cfg.timberColor[0]),
					Y: float32(cfg.timberColor[1]),
					Z: float32(cfg.timberColor[2]),
					W: 1.0,
				},
				Roughness: pal.timberRough,
				Metallic:  0.02,
			},
		},
		{
			sub: sc.glow,
			mat: scenemodel.Material{
				Name: "graveyard_glow",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glowColor[0]),
					Y: float32(cfg.glowColor[1]),
					Z: float32(cfg.glowColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * pal.emissiveScale,
					Y: float32(cfg.glowColor[1]) * pal.emissiveScale,
					Z: float32(cfg.glowColor[2]) * pal.emissiveScale,
				},
				Roughness: 0.25,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("graveyard")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGraveyardReport{}, fmt.Errorf("gen mesh graveyard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"graveyard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "graveyard",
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

	rep := MeshGraveyardReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Graves:    cfg.graves,
		Fence:     cfg.fence,
		Gate:      cfg.gate,
		Leaning:   cfg.leaning,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgrvyCleanVec3(bMin),
		BoundsMax: mgrvyCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGraveyardGLB generates a procedural graveyard diorama and writes it atomically to outPath.
func WriteMeshGraveyardGLB(outPath string, opts MeshGraveyardOptions) (MeshGraveyardReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGraveyardReport{}, errors.New("gen mesh graveyard: output path is required")
	}

	built, rep, err := BuildMeshGraveyard(opts)
	if err != nil {
		return MeshGraveyardReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGraveyardReport{}, fmt.Errorf("gen mesh graveyard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGraveyardReport{}, fmt.Errorf("gen mesh graveyard: mkdir: %w", err)
	}
	if err := mgrvyWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGraveyardReport{}, fmt.Errorf("gen mesh graveyard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Low-level mesh accumulation & geometric primitives
// -----------------------------------------------------------------------------

type mgrvySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrvySubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrvyNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrvySubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrvySubmesh) AddFlatQuad(p0, p1, p2, p3 mgrvyVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mgrvyTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

func (m *mgrvySubmesh) AddFlatTri(p0, p1, p2 mgrvyVec3, u0, v0, u1, v1, u2, v2 float64) {
	nx, ny, nz := mgrvyTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v1)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u2, v2)
	m.AddTri(a, b, c)
}

type mgrvyVec3 struct {
	x, y, z float64
}

func mgrvyAdd(a, b mgrvyVec3) mgrvyVec3 { return mgrvyVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mgrvySub(a, b mgrvyVec3) mgrvyVec3 { return mgrvyVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mgrvyScale(a mgrvyVec3, s float64) mgrvyVec3 { return mgrvyVec3{a.x * s, a.y * s, a.z * s} }

func mgrvyCross(a, b mgrvyVec3) mgrvyVec3 {
	return mgrvyVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgrvyUnit(a mgrvyVec3) mgrvyVec3 {
	nx, ny, nz := mgrvyNormalize3(a.x, a.y, a.z)
	return mgrvyVec3{nx, ny, nz}
}

func mgrvyOrthoBasis(axis mgrvyVec3) (mgrvyVec3, mgrvyVec3, mgrvyVec3) {
	w := mgrvyUnit(axis)
	ref := mgrvyVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgrvyVec3{1, 0, 0}
	}
	u := mgrvyUnit(mgrvyCross(ref, w))
	v := mgrvyUnit(mgrvyCross(w, u))
	return u, v, w
}

// mgrvyXform transforms local coordinates by pitch (X), roll (Z), yaw (Y), then translation.
type mgrvyXform struct {
	pos   mgrvyVec3
	yaw   float64
	pitch float64
	roll  float64
}

func (xf mgrvyXform) Apply(p mgrvyVec3) mgrvyVec3 {
	// Roll around Z
	if xf.roll != 0 {
		c, s := math.Cos(xf.roll), math.Sin(xf.roll)
		p = mgrvyVec3{p.x*c - p.y*s, p.x*s + p.y*c, p.z}
	}
	// Pitch around X
	if xf.pitch != 0 {
		c, s := math.Cos(xf.pitch), math.Sin(xf.pitch)
		p = mgrvyVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
	}
	// Yaw around Y
	if xf.yaw != 0 {
		c, s := math.Cos(xf.yaw), math.Sin(xf.yaw)
		p = mgrvyVec3{p.x*c + p.z*s, p.y, -p.x*s + p.z*c}
	}
	return mgrvyAdd(p, xf.pos)
}

// mgrvyAddBox appends an axis-aligned box centered in X/Z at (cx, cz) from y0 to y0+sy.
func mgrvyAddBox(m *mgrvySubmesh, cx, y0, cz, sx, sy, sz float64) {
	mgrvyAddBoxXform(m, mgrvyXform{pos: mgrvyVec3{cx, y0, cz}}, 0, 0, 0, sx, sy, sz)
}

// mgrvyAddBoxXform appends a box in local space [lx-sx/2, lx+sx/2] x [ly, ly+sy] x [lz-sz/2, lz+sz/2] transformed by xf.
func mgrvyAddBoxXform(m *mgrvySubmesh, xf mgrvyXform, lx, ly, lz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	x0, x1 := lx-hx, lx+hx
	y0, y1 := ly, ly+sy
	z0, z1 := lz-hz, lz+hz

	p000 := xf.Apply(mgrvyVec3{x0, y0, z0})
	p100 := xf.Apply(mgrvyVec3{x1, y0, z0})
	p110 := xf.Apply(mgrvyVec3{x1, y1, z0})
	p010 := xf.Apply(mgrvyVec3{x0, y1, z0})
	p001 := xf.Apply(mgrvyVec3{x0, y0, z1})
	p101 := xf.Apply(mgrvyVec3{x1, y0, z1})
	p111 := xf.Apply(mgrvyVec3{x1, y1, z1})
	p011 := xf.Apply(mgrvyVec3{x0, y1, z1})

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

// mgrvyAddTaperedBoxXform appends a 4-sided frustum/pyramid from ly to ly+sy with bottom (sx0, sz0) and top (sx1, sz1).
func mgrvyAddTaperedBoxXform(m *mgrvySubmesh, xf mgrvyXform, lx, ly, lz, sx0, sz0, sx1, sz1, sy float64) {
	if sy <= 1e-6 || (sx0 <= 1e-6 && sx1 <= 1e-6) || (sz0 <= 1e-6 && sz1 <= 1e-6) {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	y0, y1 := ly, ly+sy

	b00 := xf.Apply(mgrvyVec3{lx - hx0, y0, lz - hz0})
	b10 := xf.Apply(mgrvyVec3{lx + hx0, y0, lz - hz0})
	b11 := xf.Apply(mgrvyVec3{lx + hx0, y0, lz + hz0})
	b01 := xf.Apply(mgrvyVec3{lx - hx0, y0, lz + hz0})

	if sx1 <= 1e-5 && sz1 <= 1e-5 {
		apex := xf.Apply(mgrvyVec3{lx, y1, lz})
		m.AddFlatTri(b01, b11, apex, 0, 0, 1, 0, 0.5, 1)
		m.AddFlatTri(b11, b10, apex, 0, 0, 1, 0, 0.5, 1)
		m.AddFlatTri(b10, b00, apex, 0, 0, 1, 0, 0.5, 1)
		m.AddFlatTri(b00, b01, apex, 0, 0, 1, 0, 0.5, 1)
		m.AddFlatQuad(b00, b10, b11, b01, 0, 0, 1, 1)
		return
	}

	t00 := xf.Apply(mgrvyVec3{lx - hx1, y1, lz - hz1})
	t10 := xf.Apply(mgrvyVec3{lx + hx1, y1, lz - hz1})
	t11 := xf.Apply(mgrvyVec3{lx + hx1, y1, lz + hz1})
	t01 := xf.Apply(mgrvyVec3{lx - hx1, y1, lz + hz1})

	m.AddFlatQuad(b01, b11, t11, t01, 0, 0, 1, 1)
	m.AddFlatQuad(b10, b00, t00, t10, 0, 0, 1, 1)
	m.AddFlatQuad(b11, b10, t10, t11, 0, 0, 1, 1)
	m.AddFlatQuad(b00, b01, t01, t00, 0, 0, 1, 1)
	m.AddFlatQuad(t01, t11, t10, t00, 0, 0, 1, 1)
	m.AddFlatQuad(b00, b10, b11, b01, 0, 0, 1, 1)
}

// mgrvyAddCylinder adds a frustum or polygonal cylinder along p0 -> p1.
func mgrvyAddCylinder(m *mgrvySubmesh, p0, p1 mgrvyVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mgrvySub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-7 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mgrvyOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mgrvyVec3, rad, angle float64) mgrvyVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mgrvyAdd(base, mgrvyAdd(mgrvyScale(uAxis, rad*c), mgrvyScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mgrvyVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mgrvyAdd(mgrvyScale(uAxis, c), mgrvyScale(vAxis, s))
		return mgrvyUnit(mgrvyAdd(mgrvyScale(radDir, nr), mgrvyScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		n0 := ringNorm(t0)
		n1 := ringNorm(t1)
		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)

		if r0 > 1e-6 {
			m.AddTri(va, vb, vc)
		}
		if r1 > 1e-6 {
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mgrvyScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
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
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mgrvyAddSphere adds a UV sphere centered at c with radius r.
func mgrvyAddSphere(m *mgrvySubmesh, c mgrvyVec3, rx, ry, rz float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	for r := 0; r < rings; r++ {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			pt := func(phi, th float64) (mgrvyVec3, mgrvyVec3) {
				sp, cp := math.Sin(phi), math.Cos(phi)
				ct, st := math.Cos(th), math.Sin(th)
				nx, ny, nz := sp*ct, cp, sp*st
				p := mgrvyVec3{c.x + rx*nx, c.y + ry*ny, c.z + rz*nz}
				n := mgrvyUnit(mgrvyVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)})
				return p, n
			}

			p00, n00 := pt(phi0, th0)
			p10, n10 := pt(phi0, th1)
			p11, n11 := pt(phi1, th1)
			p01, n01 := pt(phi1, th0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			if r > 0 {
				m.AddTri(va, vb, vc)
			}
			if r < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mgrvyAddArchedSlabXform builds a headstone slab with a curved/arched top in local XY extruded along Z.
func mgrvyAddArchedSlabXform(m *mgrvySubmesh, xf mgrvyXform, width, bodyH, archH, thick float64, archSegs int) {
	if archSegs < 4 {
		archSegs = 4
	}
	hw := width * 0.5
	ht := thick * 0.5

	// Perimeter profile in XY (CCW): bottom-left -> bottom-right -> right-shoulder -> arch -> left-shoulder.
	profile := make([][2]float64, 0, archSegs+3)
	profile = append(profile, [2]float64{-hw, 0})
	profile = append(profile, [2]float64{hw, 0})
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := hw * math.Cos(ang)
		y := bodyH + archH*math.Sin(ang)
		profile = append(profile, [2]float64{x, y})
	}

	cx := 0.0
	cy := bodyH * 0.5
	frontCenter := xf.Apply(mgrvyVec3{cx, cy, ht})
	backCenter := xf.Apply(mgrvyVec3{cx, cy, -ht})

	n := len(profile)
	for i := 0; i < n; i++ {
		p0 := profile[i]
		p1 := profile[(i+1)%n]
		f0 := xf.Apply(mgrvyVec3{p0[0], p0[1], ht})
		f1 := xf.Apply(mgrvyVec3{p1[0], p1[1], ht})
		b0 := xf.Apply(mgrvyVec3{p0[0], p0[1], -ht})
		b1 := xf.Apply(mgrvyVec3{p1[0], p1[1], -ht})

		// Front face (+Z)
		m.AddFlatTri(frontCenter, f0, f1, 0.5, 0.5, 0.5+p0[0]/width, p0[1]/(bodyH+archH), 0.5+p1[0]/width, p1[1]/(bodyH+archH))
		// Back face (-Z)
		m.AddFlatTri(backCenter, b1, b0, 0.5, 0.5, 0.5+p1[0]/width, p1[1]/(bodyH+archH), 0.5+p0[0]/width, p0[1]/(bodyH+archH))
		// Side edge quad
		m.AddFlatQuad(b0, b1, f1, f0, 0, 0, 1, 1)
	}
}

// mgrvyAddTerrainPlot builds a grounded terrain slab [0..height(x,z)] over [-w/2, w/2] x [-d/2, d/2].
func mgrvyAddTerrainPlot(m *mgrvySubmesh, w, d float64, nx, nz int, heightFn func(x, z float64) float64) {
	if nx < 2 {
		nx = 2
	}
	if nz < 2 {
		nz = 2
	}
	hw, hd := w*0.5, d*0.5
	grid := make([][]mgrvyVec3, nz+1)
	for iz := 0; iz <= nz; iz++ {
		grid[iz] = make([]mgrvyVec3, nx+1)
		z := -hd + d*float64(iz)/float64(nz)
		for ix := 0; ix <= nx; ix++ {
			x := -hw + w*float64(ix)/float64(nx)
			y := heightFn(x, z)
			if y < 0.02 {
				y = 0.02
			}
			grid[iz][ix] = mgrvyVec3{x, y, z}
		}
	}

	// Top surface
	for iz := 0; iz < nz; iz++ {
		v0 := float64(iz) / float64(nz)
		v1 := float64(iz+1) / float64(nz)
		for ix := 0; ix < nx; ix++ {
			u0 := float64(ix) / float64(nx)
			u1 := float64(ix+1) / float64(nx)
			p00 := grid[iz][ix]
			p10 := grid[iz][ix+1]
			p11 := grid[iz+1][ix+1]
			p01 := grid[iz+1][ix]
			m.AddFlatTri(p00, p01, p11, u0, v0, u0, v1, u1, v1)
			m.AddFlatTri(p00, p11, p10, u0, v0, u1, v1, u1, v0)
		}
	}

	// Grounded flat underside at Y = 0
	b00 := mgrvyVec3{-hw, 0, -hd}
	b10 := mgrvyVec3{hw, 0, -hd}
	b11 := mgrvyVec3{hw, 0, hd}
	b01 := mgrvyVec3{-hw, 0, hd}
	m.AddFlatQuad(b00, b10, b11, b01, 0, 0, 1, 1)

	// Side skirts down to Y = 0
	for ix := 0; ix < nx; ix++ {
		// Front (+Z)
		t0 := grid[nz][ix]
		t1 := grid[nz][ix+1]
		m.AddFlatQuad(mgrvyVec3{t0.x, 0, hd}, mgrvyVec3{t1.x, 0, hd}, t1, t0, 0, 0, 1, 1)
		// Back (-Z)
		t0 = grid[0][ix+1]
		t1 = grid[0][ix]
		m.AddFlatQuad(mgrvyVec3{t0.x, 0, -hd}, mgrvyVec3{t1.x, 0, -hd}, t1, t0, 0, 0, 1, 1)
	}
	for iz := 0; iz < nz; iz++ {
		// Right (+X)
		t0 := grid[iz+1][nx]
		t1 := grid[iz][nx]
		m.AddFlatQuad(mgrvyVec3{hw, 0, t0.z}, mgrvyVec3{hw, 0, t1.z}, t1, t0, 0, 0, 1, 1)
		// Left (-X)
		t0 = grid[iz][0]
		t1 = grid[iz+1][0]
		m.AddFlatQuad(mgrvyVec3{-hw, 0, t0.z}, mgrvyVec3{-hw, 0, t1.z}, t1, t0, 0, 0, 1, 1)
	}
}

// -----------------------------------------------------------------------------
// Reusable graveyard architectural & prop builders
// -----------------------------------------------------------------------------

// mgrvyAddWroughtIronFence builds a low stone curb wall topped with spear-tipped wrought-iron fence & corner piers.
func mgrvyAddWroughtIronFence(sc *mgrvyScene, w, d, baseY, curbH, fenceH, gateGap float64, hasGate bool, segs int, rng *mgrvyRNG, crooked float64) {
	hw, hd := w*0.5, d*0.5
	inset := 0.24
	fx, fz := hw-inset, hd-inset
	curbT := 0.28
	pierW := 0.44
	pierH := curbH + fenceH + 0.22

	// Corner stone piers
	corners := [][2]float64{{-fx, -fz}, {fx, -fz}, {-fx, fz}, {fx, fz}}
	for _, c := range corners {
		mgrvyAddBox(sc.stone, c[0], baseY, c[1], pierW, pierH, pierW)
		mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{c[0], baseY + pierH, c[1]}}, 0, 0, 0, pierW*1.16, pierW*1.16, pierW*0.35, pierW*0.35, 0.16)
	}

	addFenceRun := func(x0, z0, x1, z1 float64) {
		dx, dz := x1-x0, z1-z0
		length := math.Hypot(dx, dz)
		if length < 0.35 {
			return
		}
		mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
		yaw := math.Atan2(dx, dz)

		// Stone curb
		xfCurb := mgrvyXform{pos: mgrvyVec3{mx, baseY, mz}, yaw: yaw}
		mgrvyAddBoxXform(sc.stone, xfCurb, 0, 0, 0, curbT, curbH, length)
		mgrvyAddBoxXform(sc.stone, xfCurb, 0, curbH, 0, curbT*1.16, 0.07, length)

		// Horizontal iron rails
		railY1 := baseY + curbH + 0.18
		railY2 := baseY + curbH + fenceH - 0.14
		mgrvyAddBoxXform(sc.iron, mgrvyXform{pos: mgrvyVec3{mx, railY1, mz}, yaw: yaw}, 0, 0, 0, 0.045, 0.04, length)
		mgrvyAddBoxXform(sc.iron, mgrvyXform{pos: mgrvyVec3{mx, railY2, mz}, yaw: yaw}, 0, 0, 0, 0.045, 0.04, length)

		// Spear-tipped vertical pickets
		picketSpacing := 0.24
		count := int(math.Floor(length / picketSpacing))
		if count < 2 {
			count = 2
		}
		for i := 1; i < count; i++ {
			t := float64(i) / float64(count)
			px := x0 + dx*t
			pz := z0 + dz*t
			leanX := (rng.Float64() - 0.5) * crooked * 0.12
			leanZ := (rng.Float64() - 0.5) * crooked * 0.12
			pBase := mgrvyVec3{px, baseY + curbH + 0.04, pz}
			pTop := mgrvyVec3{px + leanX, baseY + curbH + fenceH, pz + leanZ}
			mgrvyAddCylinder(sc.iron, pBase, pTop, 0.016, 0.015, 6, false, false)
			// Spearhead tip
			spearTop := mgrvyVec3{pTop.x + leanX*0.15, pTop.y + 0.13, pTop.z + leanZ*0.15}
			mgrvyAddCylinder(sc.iron, pTop, spearTop, 0.032, 0.002, 4, true, false)
		}
	}

	// Back (-Z), Left (-X), Right (+X)
	addFenceRun(-fx, -fz, fx, -fz)
	addFenceRun(-fx, -fz, -fx, fz)
	addFenceRun(fx, -fz, fx, fz)

	// Front (+Z), split for entrance gate if enabled
	if hasGate && gateGap > 0.8 && gateGap < w-1.2 {
		hg := gateGap * 0.5
		addFenceRun(-fx, fz, -hg, fz)
		addFenceRun(hg, fz, fx, fz)
	} else {
		addFenceRun(-fx, fz, fx, fz)
	}
}

// mgrvyAddGothicGate builds an arched wrought-iron entrance gate with flanking stone piers, ajar gate leaves, and glowing iron lanterns.
func mgrvyAddGothicGate(sc *mgrvyScene, zPos, baseY, gateGap, pierH float64, segs int) {
	hg := gateGap * 0.5
	pierW := 0.52

	// Flanking gate piers with glowing iron lanterns
	for _, sign := range []float64{-1, 1} {
		px := sign * hg
		mgrvyAddBox(sc.stone, px, baseY, zPos, pierW, pierH, pierW)
		mgrvyAddBox(sc.stone, px, baseY+pierH, zPos, pierW*1.18, 0.11, pierW*1.18)
		mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{px, baseY + pierH + 0.11, zPos}}, 0, 0, 0, pierW*0.95, pierW*0.95, pierW*0.45, pierW*0.45, 0.16)
		mgrvyAddIronLantern(sc, mgrvyVec3{px, baseY + pierH + 0.27, zPos}, 0.42, segs)
	}

	// Overhead wrought-iron arch spanning between piers
	archSegs := segs
	if archSegs < 8 {
		archSegs = 8
	}
	archBaseY := baseY + pierH - 0.12
	archRise := math.Min(1.05, gateGap*0.42)
	for i := 0; i < archSegs; i++ {
		t0 := math.Pi * float64(i) / float64(archSegs)
		t1 := math.Pi * float64(i+1) / float64(archSegs)
		p0 := mgrvyVec3{-hg * math.Cos(t0), archBaseY + archRise*math.Sin(t0), zPos}
		p1 := mgrvyVec3{-hg * math.Cos(t1), archBaseY + archRise*math.Sin(t1), zPos}
		mgrvyAddCylinder(sc.iron, p0, p1, 0.036, 0.036, 6, true, true)
		// Inner arch rail
		q0 := mgrvyVec3{-(hg - 0.16) * math.Cos(t0), archBaseY + (archRise-0.16)*math.Sin(t0), zPos}
		q1 := mgrvyVec3{-(hg - 0.16) * math.Cos(t1), archBaseY + (archRise-0.16)*math.Sin(t1), zPos}
		mgrvyAddCylinder(sc.iron, q0, q1, 0.024, 0.024, 6, true, true)
		// Radial tie bar
		mgrvyAddCylinder(sc.iron, p0, q0, 0.016, 0.016, 6, false, false)
	}
	// Cross finial at apex of gate arch
	apexY := archBaseY + archRise
	mgrvyAddBox(sc.iron, 0, apexY, zPos, 0.05, 0.36, 0.05)
	mgrvyAddBox(sc.iron, 0, apexY+0.20, zPos, 0.22, 0.045, 0.045)

	// Two wrought-iron gate leaves slightly swung inward
	leafW := hg - pierW*0.45
	leafH := pierH * 0.78
	if leafW > 0.25 {
		for _, sign := range []float64{-1, 1} {
			hingeX := sign * (hg - pierW*0.42)
			swing := sign * 0.42 // swung slightly inward toward -Z
			xf := mgrvyXform{pos: mgrvyVec3{hingeX, baseY + 0.06, zPos}, yaw: swing}
			dir := -sign
			// Bottom & top rails
			mgrvyAddBoxXform(sc.iron, xf, dir*leafW*0.5, 0.08, 0, leafW, 0.045, 0.04)
			mgrvyAddBoxXform(sc.iron, xf, dir*leafW*0.5, leafH-0.14, 0, leafW, 0.045, 0.04)
			// Vertical pickets
			bars := 4
			for b := 0; b <= bars; b++ {
				bx := dir * leafW * float64(b) / float64(bars)
				bh := leafH + 0.14*(1.0-float64(b)/float64(bars))
				mgrvyAddBoxXform(sc.iron, xf, bx, 0, 0, 0.032, bh, 0.032)
				mgrvyAddTaperedBoxXform(sc.iron, xf, bx, bh, 0, 0.06, 0.06, 0, 0, 0.11)
			}
		}
	}
}

// mgrvyAddIronLantern builds a 4-sided wrought-iron lantern with an emissive glow core.
func mgrvyAddIronLantern(sc *mgrvyScene, base mgrvyVec3, height float64, segs int) {
	// Base collar
	mgrvyAddTaperedBoxXform(sc.iron, mgrvyXform{pos: base}, 0, 0, 0, height*0.42, height*0.42, height*0.30, height*0.30, height*0.18)
	// Four corner cage posts
	cageY0 := base.y + height*0.18
	cageY1 := base.y + height*0.68
	off := height * 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mgrvyVec3{base.x + sx*off*0.85, cageY0, base.z + sz*off*0.85}
			p1 := mgrvyVec3{base.x + sx*off*1.05, cageY1, base.z + sz*off*1.05}
			mgrvyAddCylinder(sc.iron, p0, p1, height*0.028, height*0.028, 6, true, true)
		}
	}
	// Glowing lantern glass core
	mgrvyAddBox(sc.glow, base.x, cageY0+0.02, base.z, height*0.24, (cageY1-cageY0)-0.04, height*0.24)
	// Pyramid hood & finial
	mgrvyAddTaperedBoxXform(sc.iron, mgrvyXform{pos: mgrvyVec3{base.x, cageY1, base.z}}, 0, 0, 0, height*0.52, height*0.52, height*0.08, height*0.08, height*0.24)
	mgrvyAddSphere(sc.iron, mgrvyVec3{base.x, base.y + height*0.95, base.z}, height*0.055, height*0.055, height*0.055, 6)
}

// mgrvyAddHeadstone builds a weathered stone headstone (kind: 0=arched, 1=cross, 2=obelisk, 3=pointed/cracked).
func mgrvyAddHeadstone(sc *mgrvyScene, pos mgrvyVec3, yaw, pitch, roll, scale float64, kind int, segs int, addMoss bool) {
	xf := mgrvyXform{pos: pos, yaw: yaw, pitch: pitch, roll: roll}
	switch kind {
	case 1: // Latin cross headstone
		mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.56*scale, 0.14*scale, 0.34*scale)
		mgrvyAddBoxXform(sc.stone, xf, 0, 0.14*scale, 0, 0.18*scale, 1.05*scale, 0.14*scale)
		mgrvyAddBoxXform(sc.stone, xf, 0, 0.78*scale, 0, 0.64*scale, 0.16*scale, 0.13*scale)
	case 2: // Stepped obelisk monument
		mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.64*scale, 0.14*scale, 0.64*scale)
		mgrvyAddBoxXform(sc.stone, xf, 0, 0.14*scale, 0, 0.48*scale, 0.14*scale, 0.48*scale)
		mgrvyAddTaperedBoxXform(sc.stone, xf, 0, 0.28*scale, 0, 0.32*scale, 0.32*scale, 0.18*scale, 0.18*scale, 1.15*scale)
		mgrvyAddTaperedBoxXform(sc.stone, xf, 0, 1.43*scale, 0, 0.18*scale, 0.18*scale, 0, 0, 0.24*scale)
	case 3: // Pointed / weathered gothic slab
		mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.66*scale, 0.12*scale, 0.32*scale)
		mgrvyAddBoxXform(sc.stone, xf, 0, 0.12*scale, 0, 0.54*scale, 0.78*scale, 0.15*scale)
		mgrvyAddTaperedBoxXform(sc.stone, xf, 0, 0.90*scale, 0, 0.54*scale, 0.15*scale, 0.04*scale, 0.13*scale, 0.32*scale)
	default: // Arched headstone
		mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.68*scale, 0.12*scale, 0.32*scale)
		archSegs := segs / 2
		if archSegs < 5 {
			archSegs = 5
		}
		mgrvyAddArchedSlabXform(sc.stone, mgrvyXform{pos: xf.Apply(mgrvyVec3{0, 0.12 * scale, 0}), yaw: yaw, pitch: pitch, roll: roll}, 0.56*scale, 0.72*scale, 0.26*scale, 0.14*scale, archSegs)
	}

	// Low earthen/mossy grave mound in front of headstone (+Z in local frame)
	if addMoss {
		moundPos := xf.Apply(mgrvyVec3{0, 0.02, 0.68 * scale})
		mgrvyAddSphere(sc.moss, mgrvyVec3{moundPos.x, pos.y + 0.02, moundPos.z}, 0.34*scale, 0.11*scale, 0.58*scale, 8)
	}
}

// mgrvyAddDeadTree builds a gnarled dead tree with tapered trunk and branching crooked limbs.
func mgrvyAddDeadTree(m *mgrvySubmesh, base mgrvyVec3, height float64, segs int, rng *mgrvyRNG) {
	trunkSegs := segs / 2
	if trunkSegs < 6 {
		trunkSegs = 6
	}
	baseR := height * 0.072
	// Multi-segment crooked trunk
	p0 := base
	p1 := mgrvyVec3{base.x + (rng.Float64()-0.5)*0.22, base.y + height*0.36, base.z + (rng.Float64()-0.5)*0.22}
	p2 := mgrvyVec3{p1.x + (rng.Float64()-0.5)*0.28, base.y + height*0.70, p1.z + (rng.Float64()-0.5)*0.28}
	p3 := mgrvyVec3{p2.x + (rng.Float64()-0.5)*0.24, base.y + height*0.92, p2.z + (rng.Float64()-0.5)*0.24}

	mgrvyAddCylinder(m, p0, p1, baseR*1.25, baseR*0.78, trunkSegs, true, true)
	mgrvyAddCylinder(m, p1, p2, baseR*0.78, baseR*0.48, trunkSegs, true, true)
	mgrvyAddCylinder(m, p2, p3, baseR*0.48, baseR*0.18, trunkSegs, true, true)

	// Gnarled primary & secondary limbs
	limbCount := 5
	for i := 0; i < limbCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(limbCount) + (rng.Float64()-0.5)*0.45
		start := p2
		if i%2 == 0 {
			start = mgrvyAdd(p1, mgrvyScale(mgrvySub(p2, p1), 0.55))
		}
		reach := height * (0.28 + rng.Float64()*0.18)
		rise := height * (0.16 + rng.Float64()*0.16)
		mid := mgrvyVec3{
			start.x + math.Cos(ang)*reach*0.58,
			start.y + rise*0.62,
			start.z + math.Sin(ang)*reach*0.58,
		}
		tip := mgrvyVec3{
			start.x + math.Cos(ang+0.25)*reach,
			start.y + rise,
			start.z + math.Sin(ang+0.25)*reach,
		}
		mgrvyAddCylinder(m, start, mid, baseR*0.34, baseR*0.18, 5, true, true)
		mgrvyAddCylinder(m, mid, tip, baseR*0.18, baseR*0.05, 5, true, true)

		// Forked twig
		twig := mgrvyVec3{
			mid.x + math.Cos(ang-0.55)*reach*0.48,
			mid.y + rise*0.42,
			mid.z + math.Sin(ang-0.55)*reach*0.48,
		}
		mgrvyAddCylinder(m, mid, twig, baseR*0.14, baseR*0.04, 4, true, true)
	}
}

// mgrvyGraveGridPositions computes deterministic grave slot centers avoiding a central path and rear monument zone.
func mgrvyGraveGridPositions(w, d float64, count int, pathHalfW, rearReserve, frontMargin float64) []mgrvyVec3 {
	marginX := 1.05
	usableW := w - marginX*2
	if usableW < 1.6 {
		usableW = 1.6
	}
	zMin := -d*0.5 + rearReserve
	zMax := d*0.5 - frontMargin
	if zMax <= zMin+0.8 {
		zMin = -d * 0.35
		zMax = d * 0.35
	}

	// Split count across left (-X) and right (+X) wings
	leftCount := (count + 1) / 2
	rightCount := count - leftCount

	buildWing := func(side float64, n int) []mgrvyVec3 {
		if n <= 0 {
			return nil
		}
		wingMinX := pathHalfW + 0.45
		wingMaxX := w*0.5 - marginX
		if wingMaxX < wingMinX+0.2 {
			wingMaxX = wingMinX + 0.2
		}
		wingSpanX := wingMaxX - wingMinX
		wingSpanZ := zMax - zMin

		cols := int(math.Round(math.Sqrt(float64(n) * (wingSpanX / math.Max(wingSpanZ, 0.5)))))
		if cols < 1 {
			cols = 1
		}
		rows := (n + cols - 1) / cols
		pts := make([]mgrvyVec3, 0, n)
		for r := 0; r < rows && len(pts) < n; r++ {
			tz := 0.5
			if rows > 1 {
				tz = float64(r) / float64(rows-1)
			}
			z := zMin + tz*wingSpanZ
			for c := 0; c < cols && len(pts) < n; c++ {
				tx := 0.5
				if cols > 1 {
					tx = float64(c) / float64(cols-1)
				}
				x := side * (wingMinX + tx*wingSpanX)
				pts = append(pts, mgrvyVec3{x, 0, z})
			}
		}
		return pts
	}

	out := make([]mgrvyVec3, 0, count)
	out = append(out, buildWing(-1, leftCount)...)
	out = append(out, buildWing(1, rightCount)...)
	return out
}

// -----------------------------------------------------------------------------
// Preset 1: Gothic Cemetery Plot
// -----------------------------------------------------------------------------

func mgrvyBuildGothic(cfg mgrvyNormalizedOpts, rng *mgrvyRNG, sc *mgrvyScene) {
	w, d := cfg.width, cfg.depth
	baseY := 0.14

	// Grounded cemetery plot slab
	mgrvyAddBox(sc.ground, 0, 0, 0, w, baseY, d)

	// Central stone walkway from front gate toward mausoleum
	pathW := math.Min(2.0, w*0.20)
	mgrvyAddBox(sc.stone, 0, baseY, d*0.08, pathW, 0.04, d*0.76)

	// Mossy verge strips flanking the walkway
	mgrvyAddBox(sc.moss, -pathW*0.5-0.18, baseY, d*0.08, 0.24, 0.05, d*0.72)
	mgrvyAddBox(sc.moss, pathW*0.5+0.18, baseY, d*0.08, 0.24, 0.05, d*0.72)

	// Perimeter curb wall + wrought-iron fence + arched gate
	gateGap := math.Min(2.4, w*0.28)
	if cfg.fence {
		mgrvyAddWroughtIronFence(sc, w, d, baseY, 0.42, 1.38, gateGap, cfg.gate, cfg.segments, rng, cfg.leaning*0.18)
	}
	if cfg.gate {
		mgrvyAddGothicGate(sc, d*0.5-0.24, baseY, gateGap, 2.05, cfg.segments)
	}

	// Central rear stone mausoleum tomb
	mausW := math.Min(2.8, w*0.28)
	mausD := math.Min(2.6, d*0.26)
	mausH := 2.25
	mausZ := -d*0.5 + 0.95 + mausD*0.5
	// Stepped plinth
	mgrvyAddBox(sc.stone, 0, baseY, mausZ, mausW+0.50, 0.16, mausD+0.50)
	mgrvyAddBox(sc.stone, 0, baseY+0.16, mausZ, mausW+0.24, 0.14, mausD+0.24)
	// Main mausoleum walls
	wallY := baseY + 0.30
	mgrvyAddBox(sc.stone, 0, wallY, mausZ, mausW, mausH, mausD)
	// Front flanking pilasters
	for _, sx := range []float64{-1, 1} {
		mgrvyAddBox(sc.stone, sx*(mausW*0.38), wallY, mausZ+mausD*0.5+0.06, 0.26, mausH, 0.22)
	}
	// Recessed timber & iron crypt door
	mgrvyAddBox(sc.timber, 0, wallY, mausZ+mausD*0.5+0.02, mausW*0.42, mausH*0.68, 0.08)
	mgrvyAddBox(sc.iron, 0, wallY+mausH*0.34, mausZ+mausD*0.5+0.07, mausW*0.38, 0.05, 0.04)
	mgrvyAddBox(sc.iron, 0, wallY+mausH*0.54, mausZ+mausD*0.5+0.07, mausW*0.38, 0.05, 0.04)
	// Cornice & pitched gable roof
	roofY := wallY + mausH
	mgrvyAddBox(sc.stone, 0, roofY, mausZ, mausW+0.32, 0.16, mausD+0.32)
	mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{0, roofY + 0.16, mausZ}}, 0, 0, 0, mausW+0.24, mausD+0.24, 0.16, mausD+0.18, 0.78)
	// Roof ridge cross
	mgrvyAddBox(sc.stone, 0, roofY+0.94, mausZ+mausD*0.45, 0.09, 0.44, 0.09)
	mgrvyAddBox(sc.stone, 0, roofY+1.20, mausZ+mausD*0.45, 0.28, 0.08, 0.08)
	// Flanking iron lanterns by mausoleum entrance
	mgrvyAddIronLantern(sc, mgrvyVec3{-mausW * 0.56, baseY + 0.16, mausZ + mausD*0.5 + 0.22}, 0.46, cfg.segments)
	mgrvyAddIronLantern(sc, mgrvyVec3{mausW * 0.56, baseY + 0.16, mausZ + mausD*0.5 + 0.22}, 0.46, cfg.segments)

	// Rows of varied weathered headstones (arched, cross, obelisk, pointed)
	slots := mgrvyGraveGridPositions(w, d, cfg.graves, pathW*0.5+0.25, mausD+1.55, 1.35)
	for i, s := range slots {
		jx := (rng.Float64() - 0.5) * 0.16
		jz := (rng.Float64() - 0.5) * 0.16
		yaw := (rng.Float64() - 0.5) * 0.18 * (0.3 + cfg.leaning)
		pitch := (rng.Float64() - 0.5) * 0.26 * cfg.leaning
		roll := (rng.Float64() - 0.5) * 0.28 * cfg.leaning
		scale := 0.85 + rng.Float64()*0.32
		kind := (i + int(rng.NextUint64()%3)) % 4
		mgrvyAddHeadstone(sc, mgrvyVec3{s.x + jx, baseY, s.z + jz}, yaw, pitch, roll, scale, kind, cfg.segments, true)
	}

	// Gnarled dead tree in rear-left corner
	treeX := -w*0.5 + math.Min(1.65, w*0.22)
	treeZ := -d*0.5 + math.Min(1.65, d*0.22)
	mgrvyAddDeadTree(sc.timber, mgrvyVec3{treeX, baseY, treeZ}, math.Min(3.8, math.Max(2.6, d*0.30)), cfg.segments, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: Medieval Churchyard Graves
// -----------------------------------------------------------------------------

func mgrvyBuildMedieval(cfg mgrvyNormalizedOpts, rng *mgrvyRNG, sc *mgrvyScene) {
	w, d := cfg.width, cfg.depth
	hw, hd := w*0.5, d*0.5

	// Uneven mossy churchyard mound heightfield
	heightFn := func(x, z float64) float64 {
		nx := x / math.Max(hw, 1)
		nz := z / math.Max(hd, 1)
		mound := 0.36 * math.Exp(-(nx*nx*1.3 + nz*nz*1.3))
		undul := 0.08*math.Sin(x*0.95+float64(cfg.seed)*0.3)*math.Cos(z*0.85) + 0.05*math.Sin((x+z)*1.4)
		return 0.14 + mound + undul
	}
	mgrvyAddTerrainPlot(sc.ground, w, d, 14, 14, heightFn)

	// Mossy grass patches scattered across the churchyard mound
	for i := 0; i < 10; i++ {
		mx := (rng.Float64() - 0.5) * (w - 1.6)
		mz := (rng.Float64() - 0.5) * (d - 1.6)
		my := heightFn(mx, mz)
		mgrvyAddSphere(sc.moss, mgrvyVec3{mx, my - 0.03, mz}, 0.55+rng.Float64()*0.55, 0.10, 0.55+rng.Float64()*0.55, 8)
	}

	// Low dry-stone rubble perimeter wall
	gateGap := math.Min(2.2, w*0.26)
	if cfg.fence {
		inset := 0.32
		fx, fz := hw-inset, hd-inset
		addRubbleRun := func(x0, z0, x1, z1 float64) {
			length := math.Hypot(x1-x0, z1-z0)
			if length < 0.4 {
				return
			}
			blocks := int(math.Ceil(length / 0.65))
			yaw := math.Atan2(x1-x0, z1-z0)
			for i := 0; i < blocks; i++ {
				t := (float64(i) + 0.5) / float64(blocks)
				bx := x0 + (x1-x0)*t
				bz := z0 + (z1-z0)*t
				by := heightFn(bx, bz)
				bh := 0.58 + (rng.Float64()-0.5)*0.16
				bw := 0.44 + (rng.Float64()-0.5)*0.08
				bl := length/float64(blocks) + 0.04
				xf := mgrvyXform{pos: mgrvyVec3{bx, by - 0.06, bz}, yaw: yaw + (rng.Float64()-0.5)*0.06, roll: (rng.Float64() - 0.5) * 0.05}
				mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, bw, bh, bl)
				if i%2 == 0 {
					mgrvyAddBoxXform(sc.moss, xf, 0, bh-0.01, 0, bw*0.92, 0.05, bl*0.75)
				}
			}
		}
		addRubbleRun(-fx, -fz, fx, -fz)
		addRubbleRun(-fx, -fz, -fx, fz)
		addRubbleRun(fx, -fz, fx, fz)
		if cfg.gate && gateGap < w-1.4 {
			addRubbleRun(-fx, fz, -gateGap*0.5, fz)
			addRubbleRun(gateGap*0.5, fz, fx, fz)
		} else {
			addRubbleRun(-fx, fz, fx, fz)
		}
	}

	// Rustic timber lychgate entrance with hanging iron lantern
	if cfg.gate {
		gz := hd - 0.34
		hg := gateGap * 0.5
		postH := 2.05
		for _, sign := range []float64{-1, 1} {
			px := sign * hg
			py := heightFn(px, gz)
			mgrvyAddBox(sc.stone, px, py-0.06, gz, 0.46, 0.52, 0.46)
			mgrvyAddBox(sc.timber, px, py+0.44, gz, 0.20, postH-0.44, 0.20)
		}
		topY := heightFn(0, gz) + postH
		mgrvyAddBox(sc.timber, 0, topY, gz, gateGap+0.68, 0.16, 0.34)
		mgrvyAddTaperedBoxXform(sc.timber, mgrvyXform{pos: mgrvyVec3{0, topY + 0.16, gz}}, 0, 0, 0, gateGap+0.88, 1.05, gateGap+0.62, 0.12, 0.68)
		// Hanging iron lantern under lychgate beam
		mgrvyAddCylinder(sc.iron, mgrvyVec3{0, topY, gz}, mgrvyVec3{0, topY - 0.28, gz}, 0.018, 0.018, 6, false, false)
		mgrvyAddIronLantern(sc, mgrvyVec3{0, topY - 0.66, gz}, 0.38, cfg.segments)
	}

	// Central Celtic wheel-cross monument
	cx, cz := 0.0, -d*0.18
	cy := heightFn(cx, cz)
	mgrvyAddBox(sc.stone, cx, cy-0.06, cz, 1.25, 0.24, 1.25)
	mgrvyAddBox(sc.stone, cx, cy+0.18, cz, 0.88, 0.22, 0.88)
	mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{cx, cy + 0.40, cz}}, 0, 0, 0, 0.36, 0.24, 0.24, 0.18, 1.75)
	// Cross arms
	mgrvyAddBox(sc.stone, cx, cy+1.52, cz, 1.08, 0.22, 0.18)
	// Celtic stone ring wheel (segmented ring around intersection)
	ringCenter := mgrvyVec3{cx, cy + 1.63, cz}
	ringR := 0.38
	ringSegs := cfg.segments
	if ringSegs < 8 {
		ringSegs = 8
	}
	for i := 0; i < ringSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
		p0 := mgrvyVec3{ringCenter.x + ringR*math.Cos(a0), ringCenter.y + ringR*math.Sin(a0), ringCenter.z}
		p1 := mgrvyVec3{ringCenter.x + ringR*math.Cos(a1), ringCenter.y + ringR*math.Sin(a1), ringCenter.z}
		mgrvyAddCylinder(sc.stone, p0, p1, 0.055, 0.055, 6, true, true)
	}

	// Leaning slate gravestones & wooden grave markers
	slots := mgrvyGraveGridPositions(w, d, cfg.graves, 0.75, 1.25, 1.35)
	for i, s := range slots {
		gx := s.x + (rng.Float64()-0.5)*0.24
		gz := s.z + (rng.Float64()-0.5)*0.24
		if math.Hypot(gx-cx, gz-cz) < 1.15 {
			gx += 0.9 * math.Copysign(1, gx+0.01)
		}
		gy := heightFn(gx, gz) - 0.05
		yaw := (rng.Float64() - 0.5) * 0.42
		pitch := (rng.Float64() - 0.5) * 0.34 * (0.2 + cfg.leaning)
		roll := (rng.Float64() - 0.5) * 0.38 * (0.2 + cfg.leaning)
		scale := 0.80 + rng.Float64()*0.30

		if i%4 == 3 {
			// Weathered wooden cross grave marker
			xf := mgrvyXform{pos: mgrvyVec3{gx, gy, gz}, yaw: yaw, pitch: pitch, roll: roll}
			mgrvyAddBoxXform(sc.timber, xf, 0, 0, 0, 0.11*scale, 1.05*scale, 0.08*scale)
			mgrvyAddBoxXform(sc.timber, xf, 0, 0.68*scale, 0, 0.56*scale, 0.10*scale, 0.07*scale)
			mgrvyAddSphere(sc.moss, mgrvyVec3{gx, gy + 0.05, gz + 0.55*scale}, 0.32*scale, 0.12*scale, 0.52*scale, 8)
		} else {
			kind := i % 2 * 3 // 0=arched slate, 3=pointed slate
			mgrvyAddHeadstone(sc, mgrvyVec3{gx, gy, gz}, yaw, pitch, roll, scale, kind, cfg.segments, true)
		}
	}

	// Iron churchyard lantern post near path
	lpX, lpZ := -1.15, d*0.26
	lpY := heightFn(lpX, lpZ)
	mgrvyAddCylinder(sc.iron, mgrvyVec3{lpX, lpY - 0.04, lpZ}, mgrvyVec3{lpX, lpY + 1.85, lpZ}, 0.05, 0.035, 6, true, true)
	mgrvyAddIronLantern(sc, mgrvyVec3{lpX, lpY + 1.85, lpZ}, 0.42, cfg.segments)

	// Gnarled dead churchyard tree
	tx, tz := hw-1.45, -hd+1.45
	mgrvyAddDeadTree(sc.timber, mgrvyVec3{tx, heightFn(tx, tz) - 0.04, tz}, 3.4, cfg.segments, rng)
}

// -----------------------------------------------------------------------------
// Preset 3: Haunted Foggy Crypt Burial Ground
// -----------------------------------------------------------------------------

func mgrvyBuildHaunted(cfg mgrvyNormalizedOpts, rng *mgrvyRNG, sc *mgrvyScene) {
	w, d := cfg.width, cfg.depth
	hw, hd := w*0.5, d*0.5

	// Uneven dark earthen ground with an excavated open grave depression near center-right
	pitX, pitZ := 0.85, -0.35
	heightFn := func(x, z float64) float64 {
		base := 0.24 + 0.07*math.Sin(x*1.1+float64(cfg.seed)*0.5)*math.Cos(z*0.95)
		// Excavated grave trench
		if math.Abs(x-pitX) < 0.65 && math.Abs(z-pitZ) < 1.10 {
			return 0.04
		}
		return base
	}
	mgrvyAddTerrainPlot(sc.ground, w, d, 16, 16, heightFn)

	// Heaped soil mound beside open grave + open wooden coffin & ajar hexagonal coffin lid
	moundY := heightFn(pitX+1.05, pitZ)
	mgrvyAddSphere(sc.ground, mgrvyVec3{pitX + 1.05, moundY + 0.04, pitZ}, 0.56, 0.32, 0.95, 10)
	mgrvyAddSphere(sc.moss, mgrvyVec3{pitX + 1.15, moundY + 0.02, pitZ + 0.35}, 0.34, 0.14, 0.42, 8)

	// Open coffin box inside excavated grave
	coffinY := 0.05
	mgrvyAddBox(sc.timber, pitX, coffinY, pitZ, 0.72, 0.06, 1.72)           // bottom
	mgrvyAddBox(sc.timber, pitX-0.33, coffinY+0.06, pitZ, 0.06, 0.30, 1.72) // left wall
	mgrvyAddBox(sc.timber, pitX+0.33, coffinY+0.06, pitZ, 0.06, 0.30, 1.72) // right wall
	mgrvyAddBox(sc.timber, pitX, coffinY+0.06, pitZ-0.83, 0.72, 0.30, 0.06) // head wall
	mgrvyAddBox(sc.timber, pitX, coffinY+0.06, pitZ+0.83, 0.72, 0.30, 0.06) // foot wall
	// Ajar coffin lid leaning across one corner
	lidXF := mgrvyXform{pos: mgrvyVec3{pitX - 0.18, coffinY + 0.34, pitZ + 0.12}, yaw: 0.34, roll: -0.22}
	mgrvyAddBoxXform(sc.timber, lidXF, 0, 0, 0, 0.76, 0.06, 1.76)
	mgrvyAddBoxXform(sc.iron, lidXF, 0, 0.06, -0.25, 0.08, 0.03, 0.52)
	mgrvyAddBoxXform(sc.iron, lidXF, 0, 0.06, -0.35, 0.34, 0.03, 0.08)

	// Crooked wrought-iron fence & spiked gothic entrance gate
	gateGap := math.Min(2.3, w*0.28)
	if cfg.fence {
		mgrvyAddWroughtIronFence(sc, w, d, 0.18, 0.36, 1.52, gateGap, cfg.gate, cfg.segments, rng, 0.45+cfg.leaning*0.55)
	}
	if cfg.gate {
		mgrvyAddGothicGate(sc, hd-0.24, 0.18, gateGap, 2.25, cfg.segments)
	}

	// Eerie iron brazier lanterns with glowing green/cyan flames
	brazierPts := [][2]float64{
		{-1.35, 1.25},
		{1.55, 1.45},
		{-1.45, -1.65},
		{0.10, -2.15},
	}
	for _, bp := range brazierPts {
		if math.Abs(bp[0]) > hw-0.9 || math.Abs(bp[1]) > hd-0.9 {
			continue
		}
		by := heightFn(bp[0], bp[1])
		// Iron tripod stand + bowl
		for leg := 0; leg < 3; leg++ {
			a := 2.0 * math.Pi * float64(leg) / 3.0
			p0 := mgrvyVec3{bp[0] + 0.24*math.Cos(a), by - 0.02, bp[1] + 0.24*math.Sin(a)}
			p1 := mgrvyVec3{bp[0] + 0.10*math.Cos(a), by + 0.92, bp[1] + 0.10*math.Sin(a)}
			mgrvyAddCylinder(sc.iron, p0, p1, 0.026, 0.022, 6, true, true)
		}
		mgrvyAddCylinder(sc.iron, mgrvyVec3{bp[0], by + 0.88, bp[1]}, mgrvyVec3{bp[0], by + 1.12, bp[1]}, 0.14, 0.26, cfg.segments, true, true)
		// Emissive eerie flame & floating wisps
		mgrvyAddCylinder(sc.glow, mgrvyVec3{bp[0], by + 1.10, bp[1]}, mgrvyVec3{bp[0], by + 1.52, bp[1]}, 0.16, 0.01, cfg.segments, true, false)
		mgrvyAddSphere(sc.glow, mgrvyVec3{bp[0] + 0.08, by + 1.62, bp[1] - 0.05}, 0.06, 0.08, 0.06, 6)
	}

	// Heavily tilted weathered tombstones
	slots := mgrvyGraveGridPositions(w, d, cfg.graves, 0.85, 1.35, 1.35)
	for i, s := range slots {
		gx := s.x + (rng.Float64()-0.5)*0.28
		gz := s.z + (rng.Float64()-0.5)*0.28
		if math.Abs(gx-pitX) < 1.15 && math.Abs(gz-pitZ) < 1.45 {
			gx = -math.Abs(gx) - 0.95
		}
		gy := heightFn(gx, gz) - 0.04
		tilt := 0.22 + cfg.leaning*0.58
		yaw := (rng.Float64() - 0.5) * 0.55
		pitch := (rng.Float64() - 0.5) * tilt
		roll := (rng.Float64() - 0.5) * tilt * 1.15
		scale := 0.85 + rng.Float64()*0.38
		kind := i % 4
		mgrvyAddHeadstone(sc, mgrvyVec3{gx, gy, gz}, yaw, pitch, roll, scale, kind, cfg.segments, true)
	}

	// Dead twisted trees framing the burial ground
	mgrvyAddDeadTree(sc.timber, mgrvyVec3{-hw + 1.45, heightFn(-hw+1.45, -hd+1.45) - 0.04, -hd + 1.45}, 3.7, cfg.segments, rng)
	mgrvyAddDeadTree(sc.timber, mgrvyVec3{hw - 1.45, heightFn(hw-1.45, -hd+1.65) - 0.04, -hd + 1.65}, 3.1, cfg.segments, rng)
}

// -----------------------------------------------------------------------------
// Preset 4: Japanese Stone-Lantern Temple Cemetery
// -----------------------------------------------------------------------------

func mgrvyAddStoneLantern(sc *mgrvyScene, base mgrvyVec3, height float64, segs int) {
	// Hexagonal/cylindrical stone base (kiso)
	mgrvyAddCylinder(sc.stone, base, mgrvyVec3{base.x, base.y + height*0.14, base.z}, height*0.24, height*0.20, 6, true, true)
	// Shaft (sao)
	mgrvyAddCylinder(sc.stone, mgrvyVec3{base.x, base.y + height*0.14, base.z}, mgrvyVec3{base.x, base.y + height*0.52, base.z}, height*0.10, height*0.09, segs, true, true)
	// Middle platform (chūdai)
	mgrvyAddCylinder(sc.stone, mgrvyVec3{base.x, base.y + height*0.52, base.z}, mgrvyVec3{base.x, base.y + height*0.60, base.z}, height*0.14, height*0.22, 6, true, true)
	// Firebox (hibukuro) with glowing core + 4 stone corner posts
	fb0 := base.y + height*0.60
	fb1 := base.y + height*0.78
	mgrvyAddBox(sc.glow, base.x, fb0+0.01, base.z, height*0.18, (fb1-fb0)-0.02, height*0.18)
	off := height * 0.13
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgrvyAddBox(sc.stone, base.x+sx*off, fb0, base.z+sz*off, height*0.045, fb1-fb0, height*0.045)
		}
	}
	// Curved pagoda umbrella roof (kasa) & lotus jewel finial (hōju)
	mgrvyAddCylinder(sc.stone, mgrvyVec3{base.x, fb1, base.z}, mgrvyVec3{base.x, base.y + height*0.92, base.z}, height*0.30, height*0.08, 6, true, true)
	mgrvyAddSphere(sc.stone, mgrvyVec3{base.x, base.y + height*0.95, base.z}, height*0.06, height*0.075, height*0.06, 8)
}

func mgrvyAddHakaishiPlot(sc *mgrvyScene, pos mgrvyVec3, yaw, pitch, roll, scale float64, rng *mgrvyRNG) {
	xf := mgrvyXform{pos: pos, yaw: yaw, pitch: pitch, roll: roll}
	// Low granite plot curb
	mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 1.05*scale, 0.10*scale, 1.05*scale)
	// Tiered granite hakaishi family monument (3 stepped tiers + vertical inscribed stele)
	mgrvyAddBoxXform(sc.stone, xf, 0, 0.10*scale, -0.10*scale, 0.66*scale, 0.14*scale, 0.56*scale)
	mgrvyAddBoxXform(sc.stone, xf, 0, 0.24*scale, -0.10*scale, 0.48*scale, 0.14*scale, 0.42*scale)
	mgrvyAddBoxXform(sc.stone, xf, 0, 0.38*scale, -0.10*scale, 0.30*scale, 0.84*scale, 0.24*scale)

	// Dark iron/stone incense holder (kōro) & twin flower vases in front
	mgrvyAddBoxXform(sc.iron, xf, 0, 0.10*scale, 0.24*scale, 0.24*scale, 0.15*scale, 0.14*scale)
	mgrvyAddBoxXform(sc.iron, xf, -0.22*scale, 0.10*scale, 0.22*scale, 0.08*scale, 0.20*scale, 0.08*scale)
	mgrvyAddBoxXform(sc.iron, xf, 0.22*scale, 0.10*scale, 0.22*scale, 0.08*scale, 0.20*scale, 0.08*scale)

	// Wooden sotoba memorial tablets arrayed behind the stone
	for t := -1; t <= 1; t++ {
		tx := float64(t) * 0.14 * scale
		th := (1.18 + rng.Float64()*0.18) * scale
		mgrvyAddBoxXform(sc.timber, xf, tx, 0.10*scale, -0.38*scale, 0.075*scale, th, 0.022*scale)
		mgrvyAddTaperedBoxXform(sc.timber, xf, tx, 0.10*scale+th, -0.38*scale, 0.075*scale, 0.022*scale, 0.01*scale, 0.022*scale, 0.09*scale)
	}
}

func mgrvyBuildJapanese(cfg mgrvyNormalizedOpts, rng *mgrvyRNG, sc *mgrvyScene) {
	w, d := cfg.width, cfg.depth
	hw, hd := w*0.5, d*0.5
	baseY := 0.14

	// Raked gravel ground courtyard
	mgrvyAddBox(sc.ground, 0, 0, 0, w, baseY, d)

	// Central stone stepping-stone path + manicured moss beds
	pathW := math.Min(1.9, w*0.19)
	steps := int(math.Max(6, d*0.9))
	for i := 0; i < steps; i++ {
		tz := -hd + 0.9 + (d-1.6)*float64(i)/float64(steps-1)
		mgrvyAddBox(sc.stone, 0, baseY, tz, pathW*0.72, 0.045, 0.56)
	}
	mgrvyAddBox(sc.moss, -pathW*0.5-0.22, baseY, 0, 0.34, 0.055, d-1.4)
	mgrvyAddBox(sc.moss, pathW*0.5+0.22, baseY, 0, 0.34, 0.055, d-1.4)

	// Low granite temple boundary wall
	gateGap := math.Min(2.3, w*0.26)
	if cfg.fence {
		fx, fz := hw-0.24, hd-0.24
		wallH := 0.88
		addGraniteWall := func(x0, z0, x1, z1 float64) {
			length := math.Hypot(x1-x0, z1-z0)
			if length < 0.3 {
				return
			}
			mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
			yaw := math.Atan2(x1-x0, z1-z0)
			xf := mgrvyXform{pos: mgrvyVec3{mx, baseY, mz}, yaw: yaw}
			mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.30, wallH, length)
			mgrvyAddBoxXform(sc.stone, xf, 0, wallH, 0, 0.38, 0.08, length)
		}
		addGraniteWall(-fx, -fz, fx, -fz)
		addGraniteWall(-fx, -fz, -fx, fz)
		addGraniteWall(fx, -fz, fx, fz)
		if cfg.gate && gateGap < w-1.2 {
			addGraniteWall(-fx, fz, -gateGap*0.5, fz)
			addGraniteWall(gateGap*0.5, fz, fx, fz)
		} else {
			addGraniteWall(-fx, fz, fx, fz)
		}
	}

	// Temple entrance pillars & timber lintel gate
	if cfg.gate {
		gz := hd - 0.26
		hg := gateGap * 0.5
		for _, sign := range []float64{-1, 1} {
			mgrvyAddBox(sc.stone, sign*hg, baseY, gz, 0.44, 0.50, 0.44)
			mgrvyAddCylinder(sc.timber, mgrvyVec3{sign * hg, baseY + 0.48, gz}, mgrvyVec3{sign * hg, baseY + 2.45, gz}, 0.13, 0.11, cfg.segments, true, true)
		}
		mgrvyAddBox(sc.timber, 0, baseY+2.12, gz, gateGap+0.68, 0.12, 0.18)
		mgrvyAddBox(sc.timber, 0, baseY+2.42, gz, gateGap+1.05, 0.16, 0.24)
		mgrvyAddBox(sc.iron, 0, baseY+2.18, gz, 0.26, 0.28, 0.06)
	}

	// Flanking stone lanterns (tōrō) along central path
	lanternZ := []float64{hd - 1.35, -hd + 1.65}
	for _, lz := range lanternZ {
		for _, sign := range []float64{-1, 1} {
			lx := sign * (pathW*0.5 + 0.52)
			mgrvyAddStoneLantern(sc, mgrvyVec3{lx, baseY, lz}, 1.55, cfg.segments)
		}
	}

	// Central rear Jizō / temple memorial shrine pedestal
	mgrvyAddBox(sc.stone, 0, baseY, -hd+1.25, 1.55, 0.22, 1.15)
	mgrvyAddBox(sc.stone, 0, baseY+0.22, -hd+1.25, 0.72, 1.05, 0.48)
	mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{0, baseY + 1.27, -hd + 1.25}}, 0, 0, 0, 1.25, 0.92, 0.22, 0.22, 0.36)

	// Rows of tiered granite hakaishi family monuments with sotoba tablets
	slots := mgrvyGraveGridPositions(w, d, cfg.graves, pathW*0.5+0.45, 2.05, 1.65)
	for _, s := range slots {
		yaw := (rng.Float64() - 0.5) * 0.08 * cfg.leaning
		pitch := (rng.Float64() - 0.5) * 0.08 * cfg.leaning
		roll := (rng.Float64() - 0.5) * 0.08 * cfg.leaning
		scale := 0.88 + rng.Float64()*0.18
		mgrvyAddHakaishiPlot(sc, mgrvyVec3{s.x, baseY, s.z}, yaw, pitch, roll, scale, rng)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Military Memorial Headstone Lawn
// -----------------------------------------------------------------------------

func mgrvyBuildMemorial(cfg mgrvyNormalizedOpts, rng *mgrvyRNG, sc *mgrvyScene) {
	w, d := cfg.width, cfg.depth
	hw, hd := w*0.5, d*0.5
	baseY := 0.14

	// Manicured lawn turf base
	mgrvyAddBox(sc.ground, 0, 0, 0, w, baseY, d)

	// Crisp central stone walkway & formal circular/octagonal memorial plaza
	pathW := math.Min(2.0, w*0.18)
	plazaR := math.Min(2.0, math.Min(w, d)*0.19)
	mgrvyAddBox(sc.stone, 0, baseY, d*0.18, pathW, 0.04, d*0.64)
	mgrvyAddCylinder(sc.stone, mgrvyVec3{0, baseY, -d * 0.14}, mgrvyVec3{0, baseY + 0.06, -d * 0.14}, plazaR, plazaR*0.98, cfg.segments, false, true)

	// Trimmed hedge/lawn borders along the sides
	mgrvyAddBox(sc.moss, -hw+0.68, baseY, 0, 0.38, 0.32, d-1.4)
	mgrvyAddBox(sc.moss, hw-0.68, baseY, 0, 0.38, 0.32, d-1.4)

	// Central memorial obelisk & ceremonial flagpole
	plazaZ := -d * 0.14
	obY := baseY + 0.06
	mgrvyAddBox(sc.stone, 0, obY, plazaZ, 1.45, 0.20, 1.45)
	mgrvyAddBox(sc.stone, 0, obY+0.20, plazaZ, 1.05, 0.18, 1.05)
	mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{0, obY + 0.38, plazaZ}}, 0, 0, 0, 0.56, 0.56, 0.30, 0.30, 2.35)
	mgrvyAddTaperedBoxXform(sc.stone, mgrvyXform{pos: mgrvyVec3{0, obY + 2.73, plazaZ}}, 0, 0, 0, 0.30, 0.30, 0, 0, 0.38)
	// Bronze memorial plaque on front of obelisk
	mgrvyAddBox(sc.iron, 0, obY+0.55, plazaZ+0.28, 0.34, 0.42, 0.04)

	// Ceremonial flagpole behind the obelisk
	poleZ := plazaZ - plazaR*0.68
	mgrvyAddCylinder(sc.iron, mgrvyVec3{0, obY, poleZ}, mgrvyVec3{0, obY + 4.2, poleZ}, 0.055, 0.032, cfg.segments, true, true)
	mgrvyAddSphere(sc.iron, mgrvyVec3{0, obY + 4.26, poleZ}, 0.075, 0.075, 0.075, 8)
	// Subtle plaza uplight lanterns
	for _, sign := range []float64{-1, 1} {
		mgrvyAddIronLantern(sc, mgrvyVec3{sign * (plazaR * 0.72), obY, plazaZ + plazaR*0.58}, 0.46, cfg.segments)
	}

	// Ceremonial timber benches flanking the walkway
	for _, sign := range []float64{-1, 1} {
		bx := sign * (pathW*0.5 + 0.52)
		bz := d * 0.24
		mgrvyAddBox(sc.stone, bx, baseY, bz-0.42, 0.36, 0.38, 0.10)
		mgrvyAddBox(sc.stone, bx, baseY, bz+0.42, 0.36, 0.38, 0.10)
		mgrvyAddBox(sc.timber, bx, baseY+0.38, bz, 0.42, 0.07, 1.15)
	}

	// Low dressed stone border curb & ceremonial entrance pillars
	gateGap := math.Min(2.4, w*0.26)
	if cfg.fence {
		fx, fz := hw-0.22, hd-0.22
		addCurb := func(x0, z0, x1, z1 float64) {
			length := math.Hypot(x1-x0, z1-z0)
			if length < 0.3 {
				return
			}
			mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
			yaw := math.Atan2(x1-x0, z1-z0)
			xf := mgrvyXform{pos: mgrvyVec3{mx, baseY, mz}, yaw: yaw}
			mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.26, 0.34, length)
			// Low ceremonial iron rail above stone curb
			mgrvyAddBoxXform(sc.iron, xf, 0, 0.62, 0, 0.04, 0.04, length)
			posts := int(math.Max(2, math.Floor(length/1.4)))
			for p := 0; p <= posts; p++ {
				t := float64(p) / float64(posts)
				px := x0 + (x1-x0)*t
				pz := z0 + (z1-z0)*t
				mgrvyAddCylinder(sc.iron, mgrvyVec3{px, baseY + 0.34, pz}, mgrvyVec3{px, baseY + 0.68, pz}, 0.032, 0.028, 6, true, true)
			}
		}
		addCurb(-fx, -fz, fx, -fz)
		addCurb(-fx, -fz, -fx, fz)
		addCurb(fx, -fz, fx, fz)
		if cfg.gate && gateGap < w-1.2 {
			addCurb(-fx, fz, -gateGap*0.5, fz)
			addCurb(gateGap*0.5, fz, fx, fz)
		} else {
			addCurb(-fx, fz, fx, fz)
		}
	}
	if cfg.gate {
		gz := hd - 0.22
		hg := gateGap * 0.5
		for _, sign := range []float64{-1, 1} {
			mgrvyAddBox(sc.stone, sign*hg, baseY, gz, 0.56, 1.45, 0.56)
			mgrvyAddBox(sc.stone, sign*hg, baseY+1.45, gz, 0.64, 0.10, 0.64)
			mgrvyAddIronLantern(sc, mgrvyVec3{sign * hg, baseY + 1.55, gz}, 0.42, cfg.segments)
		}
	}

	// Orderly rows of uniform white marble curved-top headstones
	slots := mgrvyGraveGridPositions(w, d, cfg.graves, pathW*0.5+0.45, 1.35, 1.35)
	archSegs := cfg.segments / 2
	if archSegs < 6 {
		archSegs = 6
	}
	for _, s := range slots {
		// Skip slots overlapping the central plaza
		if math.Hypot(s.x, s.z-plazaZ) < plazaR+0.45 {
			continue
		}
		// Memorial stones stay very uniform; subtle tilt scales gently with leaning
		pitch := (rng.Float64() - 0.5) * 0.05 * cfg.leaning
		roll := (rng.Float64() - 0.5) * 0.05 * cfg.leaning
		xf := mgrvyXform{pos: mgrvyVec3{s.x, baseY, s.z}, pitch: pitch, roll: roll}
		mgrvyAddBoxXform(sc.stone, xf, 0, 0, 0, 0.44, 0.07, 0.22)
		mgrvyAddArchedSlabXform(sc.stone, mgrvyXform{pos: mgrvyVec3{s.x, baseY + 0.07, s.z}, pitch: pitch, roll: roll}, 0.36, 0.68, 0.16, 0.10, archSegs)
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mgrvyTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mgrvyNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mgrvyNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgrvyRNG struct {
	state uint64
}

func mgrvyNewRNG(seed int64) *mgrvyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrvyRNG{state: s}
}

func (r *mgrvyRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrvyRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mgrvyCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgrvyCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrvyCleanZero(v[0]), mgrvyCleanZero(v[1]), mgrvyCleanZero(v[2])}
}

func mgrvyIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrvyParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mgrvySRGBToLinear(float64(r) / 255.0),
		mgrvySRGBToLinear(float64(g) / 255.0),
		mgrvySRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgrvySRGBToLinear(c float64) float64 {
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

func mgrvyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgraveyard-*.tmp")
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
