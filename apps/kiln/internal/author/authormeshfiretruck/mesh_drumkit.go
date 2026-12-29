package authormeshfiretruck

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
	mdrmDefaultPreset   = "rock"
	mdrmDefaultScale    = 1.0
	mdrmDefaultSegments = 24
	mdrmDefaultThrone   = true
	mdrmDefaultSeed     = int64(1)

	mdrmMinSegments = 8
	mdrmMaxSegments = 48
	mdrmMaxToms     = 8
	mdrmMaxCymbals  = 8
)

// MeshDrumkitOptions configures BuildMeshDrumkit and WriteMeshDrumkitGLB.
type MeshDrumkitOptions struct {
	Preset      string
	Scale       float64
	BassRadius  float64
	Toms        int
	Cymbals     int
	Throne      bool
	Segments    int
	Seed        int64
	ShellColor  string
	HeadColor   string
	ChromeColor string
	CymbalColor string
	SeatColor   string
}

// DefaultMeshDrumkitOptions returns the default procedural drum kit generator options.
func DefaultMeshDrumkitOptions() MeshDrumkitOptions {
	return MeshDrumkitOptions{
		Preset:   mdrmDefaultPreset,
		Scale:    mdrmDefaultScale,
		Throne:   mdrmDefaultThrone,
		Segments: mdrmDefaultSegments,
		Seed:     mdrmDefaultSeed,
	}
}

// MeshDrumkitReport summarizes a BuildMeshDrumkit or WriteMeshDrumkitGLB run.
type MeshDrumkitReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	BassRadius float64    `json:"bassRadius"`
	Toms       int        `json:"toms"`
	Cymbals    int        `json:"cymbals"`
	Throne     bool       `json:"throne"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mdrmPresetDefaults struct {
	bassRadius  float64
	toms        int
	cymbals     int
	shellHex    string
	headHex     string
	chromeHex   string
	cymbalHex   string
	seatHex     string
	shellRough  float32
	shellMetal  float32
	headRough   float32
	headMetal   float32
	chromeRough float32
	chromeMetal float32
	cymbalRough float32
	cymbalMetal float32
	seatRough   float32
	seatMetal   float32
}

func mdrmPresetSpec(preset string) (mdrmPresetDefaults, bool) {
	switch preset {
	case "rock":
		return mdrmPresetDefaults{
			bassRadius:  0.28,
			toms:        3,
			cymbals:     3,
			shellHex:    "#b81d24",
			headHex:     "#f0ece1",
			chromeHex:   "#d8dee4",
			cymbalHex:   "#d6ab44",
			seatHex:     "#1e1e22",
			shellRough:  0.22,
			shellMetal:  0.18,
			headRough:   0.64,
			headMetal:   0.02,
			chromeRough: 0.14,
			chromeMetal: 0.94,
			cymbalRough: 0.22,
			cymbalMetal: 0.90,
			seatRough:   0.56,
			seatMetal:   0.04,
		}, true
	case "metal":
		return mdrmPresetDefaults{
			bassRadius:  0.30,
			toms:        6,
			cymbals:     6,
			shellHex:    "#1c1f28",
			headHex:     "#d8dce2",
			chromeHex:   "#cfd6de",
			cymbalHex:   "#dfb84c",
			seatHex:     "#16161a",
			shellRough:  0.24,
			shellMetal:  0.62,
			headRough:   0.58,
			headMetal:   0.04,
			chromeRough: 0.12,
			chromeMetal: 0.96,
			cymbalRough: 0.20,
			cymbalMetal: 0.92,
			seatRough:   0.54,
			seatMetal:   0.05,
		}, true
	case "jazz":
		return mdrmPresetDefaults{
			bassRadius:  0.23,
			toms:        2,
			cymbals:     2,
			shellHex:    "#a86a32",
			headHex:     "#f3ede0",
			chromeHex:   "#d4d8dc",
			cymbalHex:   "#c99d3b",
			seatHex:     "#3a2618",
			shellRough:  0.32,
			shellMetal:  0.06,
			headRough:   0.68,
			headMetal:   0.01,
			chromeRough: 0.18,
			chromeMetal: 0.90,
			cymbalRough: 0.26,
			cymbalMetal: 0.86,
			seatRough:   0.62,
			seatMetal:   0.03,
		}, true
	case "electronic":
		return mdrmPresetDefaults{
			bassRadius:  0.14,
			toms:        3,
			cymbals:     3,
			shellHex:    "#2a2e36",
			headHex:     "#e4e7ec",
			chromeHex:   "#202329",
			cymbalHex:   "#383c44",
			seatHex:     "#181a1f",
			shellRough:  0.42,
			shellMetal:  0.32,
			headRough:   0.72,
			headMetal:   0.02,
			chromeRough: 0.30,
			chromeMetal: 0.72,
			cymbalRough: 0.48,
			cymbalMetal: 0.22,
			seatRough:   0.58,
			seatMetal:   0.05,
		}, true
	case "taiko":
		return mdrmPresetDefaults{
			bassRadius:  0.34,
			toms:        2,
			cymbals:     1,
			shellHex:    "#7e281a",
			headHex:     "#ede2c8",
			chromeHex:   "#8f673e",
			cymbalHex:   "#cfa038",
			seatHex:     "#d8c6a2",
			shellRough:  0.28,
			shellMetal:  0.06,
			headRough:   0.72,
			headMetal:   0.01,
			chromeRough: 0.68,
			chromeMetal: 0.03,
			cymbalRough: 0.25,
			cymbalMetal: 0.88,
			seatRough:   0.82,
			seatMetal:   0.02,
		}, true
	default:
		return mdrmPresetDefaults{}, false
	}
}

type mdrmNormalizedOpts struct {
	preset      string
	spec        mdrmPresetDefaults
	scale       float64
	bassRadius  float64
	toms        int
	cymbals     int
	throne      bool
	segments    int
	seed        int64
	shellColor  [3]float64
	headColor   [3]float64
	chromeColor [3]float64
	cymbalColor [3]float64
	seatColor   [3]float64
}

func mdrmNormalizeOptions(opts MeshDrumkitOptions) (mdrmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdrmDefaultPreset
	}
	spec, ok := mdrmPresetSpec(preset)
	if !ok {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: unsupported preset %q (want rock, metal, jazz, electronic, or taiko)", opts.Preset)
	}

	scale := opts.Scale
	if !mdrmIsFinite(scale) || scale <= 0 {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: scale must be finite and > 0, got %v", opts.Scale)
	}

	bassRadius := opts.BassRadius
	if !mdrmIsFinite(bassRadius) || bassRadius < 0 {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: bass-radius must be finite and >= 0, got %v", opts.BassRadius)
	}
	if bassRadius == 0 {
		bassRadius = spec.bassRadius
	}
	if bassRadius < 0.08 || bassRadius > 0.90 {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: bass-radius must be in [0.08, 0.90], got %v", bassRadius)
	}

	toms := opts.Toms
	if toms < 0 || toms > mdrmMaxToms {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: toms must be in [0, %d], got %d", mdrmMaxToms, opts.Toms)
	}
	if toms == 0 {
		toms = spec.toms
	}

	cymbals := opts.Cymbals
	if cymbals < 0 || cymbals > mdrmMaxCymbals {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: cymbals must be in [0, %d], got %d", mdrmMaxCymbals, opts.Cymbals)
	}
	if cymbals == 0 {
		cymbals = spec.cymbals
	}

	if opts.Segments < mdrmMinSegments || opts.Segments > mdrmMaxSegments {
		return mdrmNormalizedOpts{}, fmt.Errorf("gen mesh drumkit: segments must be in [%d, %d], got %d", mdrmMinSegments, mdrmMaxSegments, opts.Segments)
	}

	parseColor := func(flagName, raw, fallback string) ([3]float64, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = fallback
		}
		c, err := mdrmParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return c, nil
	}

	shellColor, err := parseColor("shell-color", opts.ShellColor, spec.shellHex)
	if err != nil {
		return mdrmNormalizedOpts{}, err
	}
	headColor, err := parseColor("head-color", opts.HeadColor, spec.headHex)
	if err != nil {
		return mdrmNormalizedOpts{}, err
	}
	chromeColor, err := parseColor("chrome-color", opts.ChromeColor, spec.chromeHex)
	if err != nil {
		return mdrmNormalizedOpts{}, err
	}
	cymbalColor, err := parseColor("cymbal-color", opts.CymbalColor, spec.cymbalHex)
	if err != nil {
		return mdrmNormalizedOpts{}, err
	}
	seatColor, err := parseColor("seat-color", opts.SeatColor, spec.seatHex)
	if err != nil {
		return mdrmNormalizedOpts{}, err
	}

	return mdrmNormalizedOpts{
		preset:      preset,
		spec:        spec,
		scale:       scale,
		bassRadius:  bassRadius,
		toms:        toms,
		cymbals:     cymbals,
		throne:      opts.Throne,
		segments:    opts.Segments,
		seed:        opts.Seed,
		shellColor:  shellColor,
		headColor:   headColor,
		chromeColor: chromeColor,
		cymbalColor: cymbalColor,
		seatColor:   seatColor,
	}, nil
}

type mdrmKitMeshes struct {
	shell  *mdrmSubmesh
	head   *mdrmSubmesh
	chrome *mdrmSubmesh
	cymbal *mdrmSubmesh
	seat   *mdrmSubmesh
}

// BuildMeshDrumkit constructs a deterministic procedural drum kit model with multi-material PBR groups.
func BuildMeshDrumkit(opts MeshDrumkitOptions) (*scenemodel.Built, MeshDrumkitReport, error) {
	cfg, err := mdrmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDrumkitReport{}, err
	}

	m := &mdrmKitMeshes{
		shell:  &mdrmSubmesh{},
		head:   &mdrmSubmesh{},
		chrome: &mdrmSubmesh{},
		cymbal: &mdrmSubmesh{},
		seat:   &mdrmSubmesh{},
	}
	rng := mdrmNewRNG(cfg.seed)

	switch cfg.preset {
	case "rock":
		mdrmBuildRock(cfg, rng, m)
	case "metal":
		mdrmBuildMetal(cfg, rng, m)
	case "jazz":
		mdrmBuildJazz(cfg, rng, m)
	case "electronic":
		mdrmBuildElectronic(cfg, rng, m)
	case "taiko":
		mdrmBuildTaiko(cfg, rng, m)
	}

	allMeshes := []*mdrmSubmesh{m.shell, m.head, m.chrome, m.cymbal, m.seat}
	if cfg.scale != 1.0 {
		s32 := float32(cfg.scale)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].X *= s32
				sm.positions[i].Y *= s32
				sm.positions[i].Z *= s32
			}
		}
	}

	// Ground geometry cleanly so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	matDefs := []struct {
		name  string
		mesh  *mdrmSubmesh
		color [3]float64
		rough float32
		metal float32
	}{
		{"drumkit_shell", m.shell, cfg.shellColor, cfg.spec.shellRough, cfg.spec.shellMetal},
		{"drumkit_head", m.head, cfg.headColor, cfg.spec.headRough, cfg.spec.headMetal},
		{"drumkit_chrome", m.chrome, cfg.chromeColor, cfg.spec.chromeRough, cfg.spec.chromeMetal},
		{"drumkit_cymbal", m.cymbal, cfg.cymbalColor, cfg.spec.cymbalRough, cfg.spec.cymbalMetal},
		{"drumkit_seat", m.seat, cfg.seatColor, cfg.spec.seatRough, cfg.spec.seatMetal},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.mesh.positions,
				Normals:   md.mesh.normals,
				UVs:       md.mesh.uvs,
				Indices:   md.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:        md.name,
				DoubleSided: md.name == "drumkit_shell", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(md.color[0]),
					Y: float32(md.color[1]),
					Z: float32(md.color[2]),
					W: 1.0,
				},
				Roughness: md.rough,
				Metallic:  md.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("drumkit")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDrumkitReport{}, fmt.Errorf("gen mesh drumkit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"drumkit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "drumkit",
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

	rep := MeshDrumkitReport{
		Preset:     cfg.preset,
		Scale:      cfg.scale,
		BassRadius: cfg.bassRadius,
		Toms:       cfg.toms,
		Cymbals:    cfg.cymbals,
		Throne:     cfg.throne,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mdrmCleanVec3(bMin),
		BoundsMax:  mdrmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshDrumkitGLB generates a procedural drum kit GLB and writes it atomically to outPath.
func WriteMeshDrumkitGLB(outPath string, opts MeshDrumkitOptions) (MeshDrumkitReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDrumkitReport{}, errors.New("gen mesh drumkit: output path is required")
	}

	built, rep, err := BuildMeshDrumkit(opts)
	if err != nil {
		return MeshDrumkitReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDrumkitReport{}, fmt.Errorf("gen mesh drumkit: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDrumkitReport{}, fmt.Errorf("gen mesh drumkit: mkdir: %w", err)
	}
	if err := mdrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDrumkitReport{}, fmt.Errorf("gen mesh drumkit: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Geometry builder helpers (all prefixed with mdrm)
// ---------------------------------------------------------------------------

type mdrmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdrmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdrmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdrmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mdrmVec3 struct {
	x, y, z float64
}

func mdrmAdd(a, b mdrmVec3) mdrmVec3 { return mdrmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mdrmSub(a, b mdrmVec3) mdrmVec3 { return mdrmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mdrmScale(a mdrmVec3, s float64) mdrmVec3 { return mdrmVec3{a.x * s, a.y * s, a.z * s} }

func mdrmCross(a, b mdrmVec3) mdrmVec3 {
	return mdrmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdrmUnit(a mdrmVec3) mdrmVec3 {
	nx, ny, nz := mdrmNormalize3(a.x, a.y, a.z)
	return mdrmVec3{nx, ny, nz}
}

func mdrmOrthoBasis(axis mdrmVec3) (mdrmVec3, mdrmVec3, mdrmVec3) {
	w := mdrmUnit(axis)
	ref := mdrmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdrmVec3{1, 0, 0}
	}
	u := mdrmUnit(mdrmCross(ref, w))
	v := mdrmUnit(mdrmCross(w, u))
	return u, v, w
}

// mdrmAddCylinder adds an oriented frustum or cylinder between p0 and p1 with outward normals and UVs.
func mdrmAddCylinder(m *mdrmSubmesh, p0, p1 mdrmVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mdrmSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mdrmOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mdrmVec3, rad, angle float64) mdrmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mdrmAdd(base, mdrmAdd(mdrmScale(uAxis, rad*c), mdrmScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mdrmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mdrmAdd(mdrmScale(uAxis, c), mdrmScale(vAxis, s))
		return mdrmUnit(mdrmAdd(mdrmScale(radDir, nr), mdrmScale(wAxis, nw)))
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
		nStart := mdrmScale(wAxis, -1)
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

// mdrmAddTorus builds a closed oriented torus centered at center with normal along axis.
func mdrmAddTorus(m *mdrmSubmesh, center, axis mdrmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mdrmOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mdrmVec3, mdrmVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mdrmAdd(mdrmScale(uAxis, ca), mdrmScale(vAxis, sa))
		n := mdrmUnit(mdrmAdd(mdrmScale(radDir, cb), mdrmScale(wAxis, sb)))
		p := mdrmAdd(center, mdrmAdd(mdrmScale(radDir, majorR+minorR*cb), mdrmScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mdrmAddBox adds an oriented rectangular box with half-extents (hx, hy, hz) in basis (u, v, w).
func mdrmAddBox(m *mdrmSubmesh, center, u, v, w mdrmVec3, hx, hy, hz float64) {
	u = mdrmUnit(u)
	v = mdrmUnit(v)
	w = mdrmUnit(w)

	pt := func(sx, sy, sz float64) mdrmVec3 {
		return mdrmAdd(center,
			mdrmAdd(mdrmScale(u, sx*hx),
				mdrmAdd(mdrmScale(v, sy*hy), mdrmScale(w, sz*hz))))
	}

	quad := func(a, b, c, d, n mdrmVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +u, -u
	quad(pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), pt(1, -1, 1), u)
	quad(pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), pt(-1, -1, -1), mdrmScale(u, -1))
	// +v, -v
	quad(pt(-1, 1, -1), pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), v)
	quad(pt(-1, -1, 1), pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), mdrmScale(v, -1))
	// +w, -w
	quad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	quad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mdrmScale(w, -1))
}

type mdrmProfilePt struct {
	h float64 // position along axis
	r float64 // radius
}

// mdrmAddLatheOriented revolves a 2D (h, r) profile around an arbitrary axis starting at origin.
func mdrmAddLatheOriented(m *mdrmSubmesh, origin, axis mdrmVec3, pts []mdrmProfilePt, segments int, capStart, capEnd bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}
	uAxis, vAxis, wAxis := mdrmOrthoBasis(axis)

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].h-pts[i-1].h, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	ptAt := func(h, r, angle float64) mdrmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mdrmAdd(mdrmScale(uAxis, c), mdrmScale(vAxis, s))
		return mdrmAdd(origin, mdrmAdd(mdrmScale(wAxis, h), mdrmScale(radDir, r)))
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dh := p1.h - p0.h
		dr := p1.r - p0.r
		lenM := math.Hypot(dh, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dh / lenM
		nw := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			a := ptAt(p0.h, p0.r, t0)
			b := ptAt(p0.h, p0.r, t1)
			c := ptAt(p1.h, p1.r, t1)
			d := ptAt(p1.h, p1.r, t0)

			rad0 := mdrmAdd(mdrmScale(uAxis, math.Cos(t0)), mdrmScale(vAxis, math.Sin(t0)))
			rad1 := mdrmAdd(mdrmScale(uAxis, math.Cos(t1)), mdrmScale(vAxis, math.Sin(t1)))
			n0 := mdrmUnit(mdrmAdd(mdrmScale(rad0, nr), mdrmScale(wAxis, nw)))
			n1 := mdrmUnit(mdrmAdd(mdrmScale(rad1, nr), mdrmScale(wAxis, nw)))

			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, vCoords[i])
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, vCoords[i])
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, vCoords[i+1])
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, vCoords[i+1])

			if p0.r > 1e-8 || p1.r > 1e-8 {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		}
	}

	if capStart && pts[0].r > 1e-6 {
		nStart := mdrmScale(wAxis, -1)
		cPt := mdrmAdd(origin, mdrmScale(wAxis, pts[0].h))
		center := m.AddVertex(cPt.x, cPt.y, cPt.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			pt := ptAt(pts[0].h, pts[0].r, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	last := pts[len(pts)-1]
	if capEnd && last.r > 1e-6 {
		cPt := mdrmAdd(origin, mdrmScale(wAxis, last.h))
		center := m.AddVertex(cPt.x, cPt.y, cPt.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			pt := ptAt(last.h, last.r, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// ---------------------------------------------------------------------------
// Reusable drum-kit component builders
// ---------------------------------------------------------------------------

// mdrmAddAcousticDrum builds a drum shell with recessed top/bottom heads, hoops, tension lugs, and rods.
func mdrmAddAcousticDrum(m *mdrmKitMeshes, center, axis mdrmVec3, radius, depth float64, segs, lugs int, rotOffset float64) {
	w := mdrmUnit(axis)
	u, v, _ := mdrmOrthoBasis(w)

	halfD := depth * 0.5
	pBot := mdrmAdd(center, mdrmScale(w, -halfD))
	pTop := mdrmAdd(center, mdrmScale(w, halfD))

	// Outer lacquered wood shell.
	mdrmAddCylinder(m.shell, pBot, pTop, radius, radius, segs, rotOffset, false, false, false)

	// Recessed drumheads (batter + resonant).
	headInset := math.Min(0.012, depth*0.08)
	hBot := mdrmAdd(center, mdrmScale(w, -halfD+headInset))
	hTop := mdrmAdd(center, mdrmScale(w, halfD-headInset))
	mdrmAddCylinder(m.head, hBot, hTop, radius*0.975, radius*0.975, segs, rotOffset, false, true, true)

	// Chrome hoops at both ends.
	hoopMinor := math.Max(0.007, radius*0.035)
	hoopMajor := radius + hoopMinor*0.55
	minorSegs := 6
	if segs >= 24 {
		minorSegs = 8
	}
	mdrmAddTorus(m.chrome, mdrmAdd(center, mdrmScale(w, halfD-hoopMinor*0.3)), w, hoopMajor, hoopMinor, segs, minorSegs)
	mdrmAddTorus(m.chrome, mdrmAdd(center, mdrmScale(w, -halfD+hoopMinor*0.3)), w, hoopMajor, hoopMinor, segs, minorSegs)

	// Chrome tension lugs and tension rods evenly distributed around the shell.
	if lugs > 0 {
		lugR := math.Max(0.0075, radius*0.036)
		rodR := math.Max(0.0025, radius*0.011)
		lugOffset := radius + lugR*0.65
		for i := 0; i < lugs; i++ {
			a := rotOffset + 2.0*math.Pi*float64(i)/float64(lugs)
			radDir := mdrmAdd(mdrmScale(u, math.Cos(a)), mdrmScale(v, math.Sin(a)))
			lugCenter := mdrmAdd(center, mdrmScale(radDir, lugOffset))
			mdrmAddBox(m.chrome, lugCenter, radDir, mdrmCross(w, radDir), w, lugR*0.85, lugR*0.65, math.Min(depth*0.18, 0.032))
			// Tension rod from bottom hoop to top hoop.
			rodCenter := mdrmAdd(center, mdrmScale(radDir, lugOffset+lugR*0.15))
			mdrmAddCylinder(m.chrome,
				mdrmAdd(rodCenter, mdrmScale(w, -halfD+hoopMinor*0.2)),
				mdrmAdd(rodCenter, mdrmScale(w, halfD-hoopMinor*0.2)),
				rodR, rodR, 6, 0, false, true, true)
		}
	}
}

// mdrmAddElectronicPad builds a sleek low-profile electronic mesh/rubber drum pad.
func mdrmAddElectronicPad(m *mdrmKitMeshes, center, axis mdrmVec3, radius, depth float64, segs int) {
	w := mdrmUnit(axis)
	halfD := depth * 0.5
	pBot := mdrmAdd(center, mdrmScale(w, -halfD))
	pTop := mdrmAdd(center, mdrmScale(w, halfD))

	// Slim matte shell + rim collar.
	mdrmAddCylinder(m.shell, pBot, pTop, radius, radius, segs, 0, false, true, false)
	mdrmAddTorus(m.seat, pTop, w, radius*1.01, math.Max(0.008, radius*0.06), segs, 6)
	// Mesh head surface.
	mdrmAddCylinder(m.head, mdrmAdd(pTop, mdrmScale(w, -0.008)), mdrmAdd(pTop, mdrmScale(w, 0.004)), radius*0.94, radius*0.94, segs, 0, false, false, true)
}

// mdrmAddTripodStand builds a chrome tripod stand grounded at Y = 0 up to topY, returning the top point.
func mdrmAddTripodStand(m *mdrmKitMeshes, x, z, topY, legSpread, tubeR float64, rotOffset float64) mdrmVec3 {
	hubY := math.Min(0.24, topY*0.35)
	lowerY := hubY * 0.42
	footR := tubeR * 1.45

	// 3 splayed tripod legs with rubber feet grounded at Y = 0.
	for i := 0; i < 3; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/3.0
		fx := x + legSpread*math.Cos(a)
		fz := z + legSpread*math.Sin(a)
		hubPt := mdrmVec3{x, hubY, z}
		footTop := mdrmVec3{fx, footR * 1.6, fz}
		footBot := mdrmVec3{fx, 0, fz}
		mdrmAddCylinder(m.chrome, hubPt, footTop, tubeR*0.78, tubeR*0.72, 8, 0, false, true, true)
		mdrmAddCylinder(m.seat, footBot, footTop, footR, footR*0.85, 8, 0, false, true, true)
		// Bracing strut.
		midPt := mdrmVec3{x + legSpread*0.52*math.Cos(a), hubY * 0.46, z + legSpread*0.52*math.Sin(a)}
		mdrmAddCylinder(m.chrome, mdrmVec3{x, lowerY, z}, midPt, tubeR*0.55, tubeR*0.55, 6, 0, false, true, true)
	}

	// Lower & upper telescoping vertical chrome shaft.
	midY := hubY + (topY-hubY)*0.55
	mdrmAddCylinder(m.chrome, mdrmVec3{x, lowerY, z}, mdrmVec3{x, midY, z}, tubeR*1.15, tubeR*1.15, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, mdrmVec3{x, midY - 0.02, z}, mdrmVec3{x, midY + 0.025, z}, tubeR*1.65, tubeR*1.65, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, mdrmVec3{x, midY, z}, mdrmVec3{x, topY, z}, tubeR*0.85, tubeR*0.85, 10, 0, false, true, true)
	return mdrmVec3{x, topY, z}
}

// mdrmAddCymbal builds a lathed spun-bronze cymbal (standard or china upturned edge) with felt & wingnut.
func mdrmAddCymbal(m *mdrmKitMeshes, center, axis mdrmVec3, radius float64, segs int, china bool) {
	w := mdrmUnit(axis)
	bellH := radius * 0.14
	bowDrop := radius * 0.08
	thick := math.Max(0.0035, radius*0.015)

	var prof []mdrmProfilePt
	if china {
		// Upturned outer lip characteristic of a china cymbal.
		prof = []mdrmProfilePt{
			{h: bellH - thick, r: 0.004},
			{h: bellH - thick, r: radius * 0.16},
			{h: -bowDrop * 0.5, r: radius * 0.45},
			{h: -bowDrop * 1.1, r: radius * 0.78},
			{h: bowDrop * 0.45, r: radius},
			{h: bowDrop*0.45 + thick, r: radius},
			{h: -bowDrop*1.1 + thick, r: radius * 0.78},
			{h: -bowDrop*0.5 + thick, r: radius * 0.45},
			{h: bellH, r: radius * 0.16},
			{h: bellH, r: 0.004},
		}
	} else {
		prof = []mdrmProfilePt{
			{h: bellH - thick, r: 0.004},
			{h: bellH - thick, r: radius * 0.15},
			{h: bellH*0.28 - thick, r: radius * 0.28},
			{h: -bowDrop * 0.45, r: radius * 0.65},
			{h: -bowDrop, r: radius},
			{h: -bowDrop + thick, r: radius},
			{h: -bowDrop*0.45 + thick, r: radius * 0.65},
			{h: bellH * 0.28, r: radius * 0.28},
			{h: bellH, r: radius * 0.15},
			{h: bellH, r: 0.004},
		}
	}
	mdrmAddLatheOriented(m.cymbal, center, w, prof, segs, false, false)

	// Felt washer + chrome wingnut on top of bell.
	feltBase := mdrmAdd(center, mdrmScale(w, bellH))
	feltTop := mdrmAdd(center, mdrmScale(w, bellH+0.014))
	mdrmAddCylinder(m.seat, feltBase, feltTop, 0.018, 0.018, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, feltTop, mdrmAdd(feltTop, mdrmScale(w, 0.022)), 0.009, 0.007, 8, 0, false, true, true)
}

// mdrmAddHiHatStand builds a hi-hat cymbal stand with pedal, nested bronze cymbals, and clutch.
func mdrmAddHiHatStand(m *mdrmKitMeshes, x, z, height float64, segs int, rotOffset float64) {
	top := mdrmAddTripodStand(m, x, z, height-0.06, 0.24, 0.011, rotOffset)

	// Foot pedal angled toward drummer (-Z).
	pedalBase := mdrmVec3{x, 0.012, z - 0.13}
	mdrmAddBox(m.chrome, pedalBase, mdrmVec3{1, 0, 0}, mdrmVec3{0, 1, 0}, mdrmVec3{0, 0, 1}, 0.045, 0.012, 0.13)
	mdrmAddBox(m.chrome, mdrmVec3{x, 0.055, z - 0.14}, mdrmVec3{1, 0, 0}, mdrmVec3{0, 0.94, 0.34}, mdrmVec3{0, -0.34, 0.94}, 0.036, 0.009, 0.11)

	// Bottom and top nested hi-hat cymbals + vertical pull rod.
	cymR := 0.175
	botCenter := mdrmVec3{top.x, height - 0.015, top.z}
	topCenter := mdrmVec3{top.x, height + 0.012, top.z}
	mdrmAddCymbal(m, botCenter, mdrmVec3{0, -1, 0}, cymR, segs, false)
	mdrmAddCymbal(m, topCenter, mdrmVec3{0, 1, 0}, cymR, segs, false)
	mdrmAddCylinder(m.chrome, top, mdrmVec3{x, height + 0.11, z}, 0.0045, 0.0045, 6, 0, false, true, true)
}

// mdrmAddBoomCymbalStand builds a tripod boom stand holding an angled cymbal.
func mdrmAddBoomCymbalStand(m *mdrmKitMeshes, standX, standZ, standH float64, cymCenter, cymAxis mdrmVec3, cymR float64, segs int, china bool, rotOffset float64) {
	top := mdrmAddTripodStand(m, standX, standZ, standH, 0.27, 0.011, rotOffset)
	// Boom clamp + angled boom arm extending from stand top to cymbal underside.
	mdrmAddCylinder(m.chrome, mdrmVec3{top.x, top.y - 0.02, top.z}, mdrmVec3{top.x, top.y + 0.025, top.z}, 0.022, 0.022, 10, 0, false, true, true)
	cymAttach := mdrmAdd(cymCenter, mdrmScale(mdrmUnit(cymAxis), -0.02))
	// Counterweight tail extending slightly behind the pivot.
	armDir := mdrmUnit(mdrmSub(cymAttach, top))
	tailEnd := mdrmAdd(top, mdrmScale(armDir, -0.14))
	mdrmAddCylinder(m.chrome, tailEnd, cymAttach, 0.0075, 0.0075, 8, 0, false, true, true)
	mdrmAddCylinder(m.seat, tailEnd, mdrmAdd(tailEnd, mdrmScale(armDir, 0.03)), 0.014, 0.014, 8, 0, false, true, true)
	mdrmAddCymbal(m, cymCenter, cymAxis, cymR, segs, china)
}

// mdrmAddKickPedal builds a grounded bass drum kick pedal with footboard and beater striking the batter head.
func mdrmAddKickPedal(m *mdrmKitMeshes, bassCenter mdrmVec3, bassDepth float64, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	fwd := mdrmVec3{s, 0, c}    // toward front of bass drum (+Z when yaw=0)
	right := mdrmVec3{c, 0, -s} // local +X
	up := mdrmVec3{0, 1, 0}

	batterPos := mdrmAdd(bassCenter, mdrmScale(fwd, -bassDepth*0.5-0.02))
	baseCenter := mdrmVec3{batterPos.x - fwd.x*0.14, 0.010, batterPos.z - fwd.z*0.14}

	// Grounded metal baseplate.
	mdrmAddBox(m.chrome, baseCenter, right, up, fwd, 0.052, 0.010, 0.145)

	// Twin upright beater posts.
	for _, side := range []float64{-0.042, 0.042} {
		p0 := mdrmAdd(mdrmVec3{batterPos.x, 0.018, batterPos.z}, mdrmAdd(mdrmScale(fwd, -0.03), mdrmScale(right, side)))
		p1 := mdrmAdd(p0, mdrmVec3{0, 0.16, 0})
		mdrmAddCylinder(m.chrome, p0, p1, 0.007, 0.006, 6, 0, false, true, true)
	}
	// Cross axle.
	axL := mdrmAdd(mdrmVec3{batterPos.x, 0.165, batterPos.z}, mdrmAdd(mdrmScale(fwd, -0.03), mdrmScale(right, -0.048)))
	axR := mdrmAdd(mdrmVec3{batterPos.x, 0.165, batterPos.z}, mdrmAdd(mdrmScale(fwd, -0.03), mdrmScale(right, 0.048)))
	mdrmAddCylinder(m.chrome, axL, axR, 0.006, 0.006, 6, 0, false, true, true)

	// Angled footboard.
	fbCenter := mdrmAdd(baseCenter, mdrmAdd(mdrmScale(up, 0.055), mdrmScale(fwd, -0.01)))
	fbFwd := mdrmUnit(mdrmAdd(mdrmScale(fwd, 0.92), mdrmScale(up, 0.39)))
	fbUp := mdrmUnit(mdrmCross(fbFwd, right))
	mdrmAddBox(m.chrome, fbCenter, right, fbUp, fbFwd, 0.038, 0.008, 0.125)

	// Beater shaft + felt beater head.
	axleMid := mdrmAdd(mdrmVec3{batterPos.x, 0.165, batterPos.z}, mdrmScale(fwd, -0.03))
	beaterHead := mdrmVec3{batterPos.x - fwd.x*0.02, bassCenter.y, batterPos.z - fwd.z*0.02}
	mdrmAddCylinder(m.chrome, axleMid, beaterHead, 0.004, 0.004, 6, 0, false, true, true)
	mdrmAddCylinder(m.head, mdrmAdd(beaterHead, mdrmScale(fwd, -0.02)), mdrmAdd(beaterHead, mdrmScale(fwd, 0.02)), 0.022, 0.022, 10, 0, false, true, true)
}

// mdrmAddBassSpurs adds twin splayed telescopic spurs bracing a bass drum to the floor at Y = 0.
func mdrmAddBassSpurs(m *mdrmKitMeshes, bassCenter mdrmVec3, bassR, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	fwd := mdrmVec3{s, 0, c}
	right := mdrmVec3{c, 0, -s}

	for _, side := range []float64{-1.0, 1.0} {
		attach := mdrmAdd(bassCenter, mdrmAdd(mdrmScale(right, side*bassR*0.95), mdrmAdd(mdrmScale(fwd, bassR*0.18), mdrmVec3{0, -bassR * 0.25, 0})))
		foot := mdrmAdd(bassCenter, mdrmAdd(mdrmScale(right, side*(bassR+0.15)), mdrmScale(fwd, bassR*0.42)))
		foot.y = 0
		footTop := mdrmVec3{foot.x, 0.022, foot.z}
		mdrmAddCylinder(m.chrome, attach, footTop, 0.007, 0.006, 8, 0, false, true, true)
		mdrmAddCylinder(m.seat, foot, footTop, 0.013, 0.010, 8, 0, false, true, true)
	}
}

// mdrmAddFloorTomLegs adds 3 chrome legs grounded at Y = 0 supporting a standing floor tom.
func mdrmAddFloorTomLegs(m *mdrmKitMeshes, center mdrmVec3, tomR, tomDepth float64, rotOffset float64) {
	for i := 0; i < 3; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/3.0
		bracket := mdrmVec3{center.x + (tomR+0.014)*math.Cos(a), center.y - tomDepth*0.15, center.z + (tomR+0.014)*math.Sin(a)}
		foot := mdrmVec3{center.x + (tomR+0.075)*math.Cos(a), 0, center.z + (tomR+0.075)*math.Sin(a)}
		footTop := mdrmVec3{foot.x, 0.022, foot.z}
		mdrmAddCylinder(m.chrome, bracket, footTop, 0.0065, 0.006, 8, 0, false, true, true)
		mdrmAddCylinder(m.seat, foot, footTop, 0.012, 0.010, 8, 0, false, true, true)
	}
}

// mdrmAddSnareStand adds a tripod snare stand with 3-arm basket holding the snare drum.
func mdrmAddSnareStand(m *mdrmKitMeshes, snareCenter, snareAxis mdrmVec3, snareR, snareDepth float64, rotOffset float64) {
	w := mdrmUnit(snareAxis)
	u, v, _ := mdrmOrthoBasis(w)
	basketHub := mdrmAdd(snareCenter, mdrmScale(w, -snareDepth*0.5-0.06))
	mdrmAddTripodStand(m, basketHub.x, basketHub.z, basketHub.y, 0.22, 0.010, rotOffset)
	for i := 0; i < 3; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/3.0
		radDir := mdrmAdd(mdrmScale(u, math.Cos(a)), mdrmScale(v, math.Sin(a)))
		tip := mdrmAdd(snareCenter, mdrmAdd(mdrmScale(radDir, snareR+0.015), mdrmScale(w, -snareDepth*0.42)))
		mdrmAddCylinder(m.chrome, basketHub, tip, 0.006, 0.005, 6, 0, false, true, true)
	}
}

// mdrmAddThrone builds a cushioned round drummer throne grounded at Y = 0.
func mdrmAddThrone(m *mdrmKitMeshes, x, z, seatH float64, segs int, rotOffset float64) {
	mdrmAddTripodStand(m, x, z, seatH-0.08, 0.24, 0.014, rotOffset)
	// Cushioned round leather seat with beveled profile.
	seatR := 0.175
	prof := []mdrmProfilePt{
		{h: 0.00, r: seatR * 0.90},
		{h: 0.018, r: seatR},
		{h: 0.068, r: seatR},
		{h: 0.088, r: seatR * 0.92},
		{h: 0.095, r: seatR * 0.72},
	}
	mdrmAddLatheOriented(m.seat, mdrmVec3{x, seatH - 0.085, z}, mdrmVec3{0, 1, 0}, prof, segs, true, true)
}

// mdrmAddDrumstick adds a tapered drumstick from butt to olive tip.
func mdrmAddDrumstick(m *mdrmSubmesh, butt, tip mdrmVec3, buttR float64) {
	dir := mdrmSub(tip, butt)
	shoulder := mdrmAdd(butt, mdrmScale(dir, 0.68))
	neck := mdrmAdd(butt, mdrmScale(dir, 0.94))
	mdrmAddCylinder(m, butt, shoulder, buttR, buttR*0.95, 8, 0, false, true, false)
	mdrmAddCylinder(m, shoulder, neck, buttR*0.95, buttR*0.48, 8, 0, false, false, false)
	mdrmAddCylinder(m, neck, tip, buttR*0.48, buttR*0.72, 8, 0, false, false, true)
}

// mdrmAddStandardCymbals places the requested number of cymbals around an acoustic kit.
func mdrmAddStandardCymbals(m *mdrmKitMeshes, count int, segs int, rng *mdrmRNG, compact bool) {
	if count <= 0 {
		return
	}
	tiltJitter := (rng.Float64() - 0.5) * 0.06

	// 1. Hi-hat stand on drummer's left (+X).
	hhX, hhZ, hhH := 0.54, -0.14, 0.92
	if compact {
		hhX, hhZ, hhH = 0.44, -0.12, 0.86
	}
	mdrmAddHiHatStand(m, hhX, hhZ, hhH, segs, rng.Float64()*math.Pi)
	if count == 1 {
		return
	}

	// 2. Ride cymbal on drummer's right (-X).
	rideX, rideZ, rideY, rideR := -0.52, 0.06, 1.06, 0.255
	if compact {
		rideX, rideZ, rideY, rideR = -0.42, 0.08, 0.98, 0.24
	}
	mdrmAddBoomCymbalStand(m, rideX-0.14, rideZ+0.12, 0.92,
		mdrmVec3{rideX, rideY, rideZ},
		mdrmUnit(mdrmVec3{0.18, 1.0, -0.22 + tiltJitter}),
		rideR, segs, false, rng.Float64()*math.Pi)
	if count == 2 {
		return
	}

	// 3. Left crash cymbal.
	mdrmAddBoomCymbalStand(m, 0.58, 0.28, 1.05,
		mdrmVec3{0.44, 1.24, 0.18},
		mdrmUnit(mdrmVec3{-0.18, 1.0, -0.26 - tiltJitter}),
		0.215, segs, false, rng.Float64()*math.Pi)
	if count == 3 {
		return
	}

	// 4. Right crash cymbal.
	mdrmAddBoomCymbalStand(m, -0.64, 0.30, 1.08,
		mdrmVec3{-0.46, 1.28, 0.22},
		mdrmUnit(mdrmVec3{0.16, 1.0, -0.26 + tiltJitter}),
		0.225, segs, false, rng.Float64()*math.Pi)
	if count == 4 {
		return
	}

	// 5. China cymbal (far right, upturned lip).
	mdrmAddBoomCymbalStand(m, -0.82, -0.06, 1.06,
		mdrmVec3{-0.72, 1.24, -0.10},
		mdrmUnit(mdrmVec3{0.28, 1.0, -0.18}),
		0.23, segs, true, rng.Float64()*math.Pi)
	if count == 5 {
		return
	}

	// 6..8. Additional splash & effect crashes.
	extras := []struct {
		sx, sz, sh float64
		cx, cy, cz float64
		ax, az     float64
		r          float64
		china      bool
	}{
		{0.16, 0.48, 1.12, 0.08, 1.32, 0.22, -0.05, -0.24, 0.135, false},
		{0.78, 0.02, 1.10, 0.68, 1.28, -0.02, -0.25, -0.18, 0.205, false},
		{-0.22, 0.52, 1.16, -0.16, 1.38, 0.26, 0.08, -0.24, 0.185, true},
	}
	for i := 0; i < count-5 && i < len(extras); i++ {
		e := extras[i]
		mdrmAddBoomCymbalStand(m, e.sx, e.sz, e.sh,
			mdrmVec3{e.cx, e.cy, e.cz},
			mdrmUnit(mdrmVec3{e.ax, 1.0, e.az}),
			e.r, segs, e.china, rng.Float64()*math.Pi)
	}
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mdrmBuildRock builds a classic 5-piece lacquered wood-shell acoustic rock drum kit.
func mdrmBuildRock(cfg mdrmNormalizedOpts, rng *mdrmRNG, m *mdrmKitMeshes) {
	segs := cfg.segments
	bR := cfg.bassRadius
	bDepth := bR * 1.65
	bCenter := mdrmVec3{0, bR + 0.022, 0.18}

	// Central bass kick drum facing +Z (audience), with spurs and kick pedal.
	mdrmAddAcousticDrum(m, bCenter, mdrmVec3{0, 0, 1}, bR, bDepth, segs, 10, rng.Float64()*0.3)
	mdrmAddBassSpurs(m, bCenter, bR, 0)
	mdrmAddKickPedal(m, bCenter, bDepth, 0)

	// Split toms into rack toms and floor toms.
	floorCount := 0
	if cfg.toms >= 2 {
		floorCount = 1
	}
	if cfg.toms >= 4 {
		floorCount = 2
	}
	rackCount := cfg.toms - floorCount

	// Chrome central tom holder post rising from top of bass drum.
	if rackCount > 0 {
		postBase := mdrmVec3{0, bCenter.y + bR*0.92, bCenter.z - 0.02}
		postTop := mdrmVec3{0, bCenter.y + bR + 0.24, bCenter.z - 0.02}
		mdrmAddCylinder(m.chrome, postBase, postTop, 0.015, 0.015, 10, 0, false, true, true)
		mdrmAddCylinder(m.chrome, mdrmVec3{0, postTop.y - 0.025, postTop.z}, mdrmVec3{0, postTop.y + 0.025, postTop.z}, 0.026, 0.026, 10, 0, false, true, true)

		for i := 0; i < rackCount; i++ {
			frac := 0.5
			if rackCount > 1 {
				frac = float64(i) / float64(rackCount-1)
			}
			// Drummer's left (+X) to right (-X), increasing diameter slightly.
			tx := 0.20 - frac*0.40
			if rackCount == 1 {
				tx = 0.12
			}
			tz := bCenter.z - 0.06 - math.Abs(tx)*0.18
			tomR := 0.135 + frac*0.030
			tomD := tomR * 1.45
			ty := bCenter.y + bR + tomR + 0.075 - frac*0.02
			tomCenter := mdrmVec3{tx, ty, tz}
			tomAxis := mdrmUnit(mdrmVec3{-tx * 0.35, 1.0, -0.34})
			mdrmAddAcousticDrum(m, tomCenter, tomAxis, tomR, tomD, segs, 6, rng.Float64()*0.3)
			// Chrome L-arm from central post to tom shell.
			mdrmAddCylinder(m.chrome, postTop, mdrmVec3{tx, ty - 0.02, tz + 0.05}, 0.009, 0.009, 8, 0, false, true, true)
		}
	}

	// Standing floor tom(s) on drummer's right (-X).
	for i := 0; i < floorCount; i++ {
		ftR := 0.195 + float64(i)*0.022
		ftD := ftR * 1.95
		ftX := -0.44 - float64(i)*0.34
		ftZ := -0.22 - float64(i)*0.22
		ftCenter := mdrmVec3{ftX, ftD*0.5 + 0.17, ftZ}
		mdrmAddAcousticDrum(m, ftCenter, mdrmVec3{0, 1, 0}, ftR, ftD, segs, 8, rng.Float64()*0.3)
		mdrmAddFloorTomLegs(m, ftCenter, ftR, ftD, rng.Float64()*math.Pi)
	}

	// Tripod-mounted snare drum on drummer's front-left (+X).
	snareR := 0.175
	snareD := 0.145
	snareCenter := mdrmVec3{0.29, 0.65, -0.28}
	snareAxis := mdrmUnit(mdrmVec3{-0.08, 1.0, -0.12})
	mdrmAddAcousticDrum(m, snareCenter, snareAxis, snareR, snareD, segs, 8, rng.Float64()*0.3)
	mdrmAddSnareStand(m, snareCenter, snareAxis, snareR, snareD, rng.Float64()*math.Pi)

	// Cymbals (hi-hat + crash + ride + any extras).
	mdrmAddStandardCymbals(m, cfg.cymbals, segs, rng, false)

	// Cushioned round drummer throne.
	if cfg.throne {
		mdrmAddThrone(m, 0.0, -0.68, 0.54, segs, rng.Float64()*math.Pi)
	}

	// Resting wooden drumsticks on the snare head.
	stickY := snareCenter.y + snareD*0.5 + 0.008
	stickYaw := (rng.Float64() - 0.5) * 0.25
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x - 0.13, stickY - 0.01, snareCenter.z - 0.14},
		mdrmVec3{snareCenter.x + 0.11 + stickYaw*0.05, stickY + 0.01, snareCenter.z + 0.14},
		0.0075)
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x + 0.14, stickY - 0.01, snareCenter.z - 0.13},
		mdrmVec3{snareCenter.x - 0.08 - stickYaw*0.05, stickY + 0.01, snareCenter.z + 0.15},
		0.0075)
}

// mdrmBuildMetal builds a massive twin-kick-drum heavy-metal arena kit with a curved chrome rack.
func mdrmBuildMetal(cfg mdrmNormalizedOpts, rng *mdrmRNG, m *mdrmKitMeshes) {
	segs := cfg.segments
	bR := cfg.bassRadius
	bDepth := bR * 1.75
	spreadX := bR + 0.075

	// Twin angled bass kick drums with spurs and dual kick pedals.
	for _, side := range []float64{-1.0, 1.0} {
		yaw := side * 0.16
		bc := mdrmVec3{side * spreadX, bR + 0.022, 0.22}
		axis := mdrmVec3{math.Sin(yaw), 0, math.Cos(yaw)}
		mdrmAddAcousticDrum(m, bc, axis, bR, bDepth, segs, 10, rng.Float64()*0.3)
		mdrmAddBassSpurs(m, bc, bR, yaw)
		mdrmAddKickPedal(m, bc, bDepth, yaw)
	}

	// Curved chrome tubular front drum rack arching over both bass drums.
	rackH := bR*2.0 + 0.26
	rackArcPts := 12
	arcR := 0.88
	arcCenterZ := -0.30
	var prevPt mdrmVec3
	for i := 0; i <= rackArcPts; i++ {
		ang := -1.15 + 2.30*float64(i)/float64(rackArcPts)
		pt := mdrmVec3{arcR * math.Sin(ang), rackH, arcCenterZ + arcR*math.Cos(ang)}
		if i > 0 {
			mdrmAddCylinder(m.chrome, prevPt, pt, 0.019, 0.019, 10, 0, false, true, true)
		}
		prevPt = pt
	}
	// 4 vertical rack legs with T-feet grounded at Y = 0.
	legAngles := []float64{-1.15, -0.45, 0.45, 1.15}
	for _, ang := range legAngles {
		lx := arcR * math.Sin(ang)
		lz := arcCenterZ + arcR*math.Cos(ang)
		mdrmAddCylinder(m.chrome, mdrmVec3{lx, 0.022, lz}, mdrmVec3{lx, rackH + 0.05, lz}, 0.019, 0.019, 10, 0, false, true, true)
		// Grounded horizontal T-foot bar + rubber endcaps.
		fDir := mdrmVec3{math.Sin(ang), 0, math.Cos(ang)}
		f0 := mdrmAdd(mdrmVec3{lx, 0.018, lz}, mdrmScale(fDir, -0.18))
		f1 := mdrmAdd(mdrmVec3{lx, 0.018, lz}, mdrmScale(fDir, 0.18))
		mdrmAddCylinder(m.chrome, f0, f1, 0.018, 0.018, 8, 0, false, true, true)
		mdrmAddCylinder(m.seat, mdrmVec3{f0.x, 0, f0.z}, mdrmVec3{f0.x, 0.028, f0.z}, 0.022, 0.020, 8, 0, false, true, true)
		mdrmAddCylinder(m.seat, mdrmVec3{f1.x, 0, f1.z}, mdrmVec3{f1.x, 0.028, f1.z}, 0.022, 0.020, 8, 0, false, true, true)
	}

	// Allocate toms: up to 2 floor toms on right (-X), rest as cascading rack toms on the curved rack.
	floorCount := 0
	if cfg.toms >= 2 {
		floorCount = 1
	}
	if cfg.toms >= 5 {
		floorCount = 2
	}
	rackCount := cfg.toms - floorCount
	for i := 0; i < rackCount; i++ {
		frac := 0.5
		if rackCount > 1 {
			frac = float64(i) / float64(rackCount-1)
		}
		ang := 0.78 - frac*1.56
		tomR := 0.115 + frac*0.055
		tomD := tomR * 1.50
		rackPt := mdrmVec3{arcR * math.Sin(ang), rackH, arcCenterZ + arcR*math.Cos(ang)}
		tomCenter := mdrmVec3{(arcR - 0.18) * math.Sin(ang), rackH + 0.06 - frac*0.04, arcCenterZ + (arcR-0.18)*math.Cos(ang)}
		tomAxis := mdrmUnit(mdrmVec3{-math.Sin(ang) * 0.35, 1.0, -0.38})
		mdrmAddAcousticDrum(m, tomCenter, tomAxis, tomR, tomD, segs, 6, rng.Float64()*0.3)
		// Clamp + short mount arm from rack bar.
		mdrmAddCylinder(m.chrome, rackPt, tomCenter, 0.010, 0.010, 8, 0, false, true, true)
	}

	// Floor toms on drummer's right (-X).
	for i := 0; i < floorCount; i++ {
		ftR := 0.20 + float64(i)*0.025
		ftD := ftR * 2.0
		ftX := -0.62 - float64(i)*0.34
		ftZ := -0.22 - float64(i)*0.24
		ftCenter := mdrmVec3{ftX, ftD*0.5 + 0.17, ftZ}
		mdrmAddAcousticDrum(m, ftCenter, mdrmVec3{0, 1, 0}, ftR, ftD, segs, 8, rng.Float64()*0.3)
		mdrmAddFloorTomLegs(m, ftCenter, ftR, ftD, rng.Float64()*math.Pi)
	}

	// Deep metal snare drum centered between knees.
	snareR := 0.18
	snareD := 0.165
	snareCenter := mdrmVec3{0.24, 0.66, -0.34}
	snareAxis := mdrmUnit(mdrmVec3{-0.06, 1.0, -0.10})
	mdrmAddAcousticDrum(m, snareCenter, snareAxis, snareR, snareD, segs, 10, rng.Float64()*0.3)
	mdrmAddSnareStand(m, snareCenter, snareAxis, snareR, snareD, rng.Float64()*math.Pi)

	// Surrounding cymbals (hi-hat + rack-mounted crash/china/ride/splash array).
	if cfg.cymbals >= 1 {
		mdrmAddHiHatStand(m, 0.72, -0.18, 0.94, segs, rng.Float64()*math.Pi)
	}
	metalCymbals := []struct {
		ang        float64
		cy         float64
		rad        float64
		china      bool
		standExtra bool
	}{
		{-0.88, 1.18, 0.26, false, false}, // heavy ride
		{0.92, 1.34, 0.22, false, false},  // left crash
		{-0.42, 1.38, 0.23, false, false}, // right crash
		{-1.18, 1.32, 0.24, true, false},  // right china
		{0.22, 1.40, 0.14, false, false},  // center splash
		{1.18, 1.30, 0.22, true, false},   // left china
		{-0.05, 1.46, 0.19, false, false}, // high center crash
	}
	for i := 0; i < cfg.cymbals-1 && i < len(metalCymbals); i++ {
		mc := metalCymbals[i]
		mountPt := mdrmVec3{arcR * math.Sin(mc.ang), rackH, arcCenterZ + arcR*math.Cos(mc.ang)}
		cymPt := mdrmVec3{(arcR - 0.10) * math.Sin(mc.ang), mc.cy, arcCenterZ + (arcR-0.10)*math.Cos(mc.ang)}
		mdrmAddCylinder(m.chrome, mountPt, mdrmVec3{mountPt.x, mc.cy - 0.08, mountPt.z}, 0.011, 0.010, 8, 0, false, true, true)
		mdrmAddCylinder(m.chrome, mdrmVec3{mountPt.x, mc.cy - 0.08, mountPt.z}, mdrmVec3{cymPt.x, cymPt.y - 0.02, cymPt.z}, 0.008, 0.008, 8, 0, false, true, true)
		cymAxis := mdrmUnit(mdrmVec3{-math.Sin(mc.ang) * 0.24, 1.0, -0.26})
		mdrmAddCymbal(m, cymPt, cymAxis, mc.rad, segs, mc.china)
	}

	if cfg.throne {
		mdrmAddThrone(m, 0.0, -0.78, 0.56, segs, rng.Float64()*math.Pi)
	}

	// Resting sticks on snare.
	stickY := snareCenter.y + snareD*0.5 + 0.008
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x - 0.12, stickY, snareCenter.z - 0.14},
		mdrmVec3{snareCenter.x + 0.12, stickY + 0.01, snareCenter.z + 0.14},
		0.008)
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x + 0.12, stickY, snareCenter.z - 0.14},
		mdrmVec3{snareCenter.x - 0.10, stickY + 0.01, snareCenter.z + 0.14},
		0.008)
}

// mdrmBuildJazz builds a compact vintage natural-wood 4-piece bebop club kit.
func mdrmBuildJazz(cfg mdrmNormalizedOpts, rng *mdrmRNG, m *mdrmKitMeshes) {
	segs := cfg.segments
	bR := cfg.bassRadius
	bDepth := bR * 1.55
	bCenter := mdrmVec3{0, bR + 0.022, 0.14}

	// Compact bop bass drum with spurs and kick pedal.
	mdrmAddAcousticDrum(m, bCenter, mdrmVec3{0, 0, 1}, bR, bDepth, segs, 8, rng.Float64()*0.3)
	mdrmAddBassSpurs(m, bCenter, bR, 0)
	mdrmAddKickPedal(m, bCenter, bDepth, 0)

	// Default 2 toms: 1 single rack tom + 1 compact floor tom.
	floorCount := 0
	if cfg.toms >= 2 {
		floorCount = 1
	}
	if cfg.toms >= 4 {
		floorCount = 2
	}
	rackCount := cfg.toms - floorCount

	if rackCount > 0 {
		postBase := mdrmVec3{0.06, bCenter.y + bR*0.92, bCenter.z - 0.02}
		postTop := mdrmVec3{0.06, bCenter.y + bR + 0.22, bCenter.z - 0.02}
		mdrmAddCylinder(m.chrome, postBase, postTop, 0.012, 0.012, 8, 0, false, true, true)
		for i := 0; i < rackCount; i++ {
			frac := 0.0
			if rackCount > 1 {
				frac = float64(i) / float64(rackCount-1)
			}
			tx := 0.14 - frac*0.30
			tz := bCenter.z - 0.06
			tomR := 0.125 + frac*0.022
			tomD := tomR * 1.35
			ty := bCenter.y + bR + tomR + 0.06
			mdrmAddAcousticDrum(m, mdrmVec3{tx, ty, tz}, mdrmUnit(mdrmVec3{-tx * 0.28, 1.0, -0.26}), tomR, tomD, segs, 6, rng.Float64()*0.3)
			mdrmAddCylinder(m.chrome, postTop, mdrmVec3{tx, ty - 0.02, tz + 0.04}, 0.008, 0.008, 8, 0, false, true, true)
		}
	}

	for i := 0; i < floorCount; i++ {
		ftR := 0.165 + float64(i)*0.02
		ftD := ftR * 1.85
		ftX := -0.36 - float64(i)*0.30
		ftZ := -0.18 - float64(i)*0.20
		ftCenter := mdrmVec3{ftX, ftD*0.5 + 0.17, ftZ}
		mdrmAddAcousticDrum(m, ftCenter, mdrmVec3{0, 1, 0}, ftR, ftD, segs, 6, rng.Float64()*0.3)
		mdrmAddFloorTomLegs(m, ftCenter, ftR, ftD, rng.Float64()*math.Pi)
	}

	// Vintage snare drum.
	snareR := 0.165
	snareD := 0.135
	snareCenter := mdrmVec3{0.25, 0.63, -0.24}
	snareAxis := mdrmUnit(mdrmVec3{-0.06, 1.0, -0.10})
	mdrmAddAcousticDrum(m, snareCenter, snareAxis, snareR, snareD, segs, 8, rng.Float64()*0.3)
	mdrmAddSnareStand(m, snareCenter, snareAxis, snareR, snareD, rng.Float64()*math.Pi)

	// Compact jazz cymbals (default: hi-hat + ride).
	mdrmAddStandardCymbals(m, cfg.cymbals, segs, rng, true)

	if cfg.throne {
		mdrmAddThrone(m, 0.0, -0.62, 0.52, segs, rng.Float64()*math.Pi)
	}

	// Slim jazz drumsticks resting on snare.
	stickY := snareCenter.y + snareD*0.5 + 0.007
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x - 0.12, stickY, snareCenter.z - 0.12},
		mdrmVec3{snareCenter.x + 0.10, stickY + 0.008, snareCenter.z + 0.12},
		0.0065)
	mdrmAddDrumstick(m.cymbal,
		mdrmVec3{snareCenter.x + 0.12, stickY, snareCenter.z - 0.12},
		mdrmVec3{snareCenter.x - 0.09, stickY + 0.008, snareCenter.z + 0.12},
		0.0065)
}

// mdrmBuildElectronic builds a modern tubular-rack electronic mesh-pad studio drum kit with LED brain module.
func mdrmBuildElectronic(cfg mdrmNormalizedOpts, rng *mdrmRNG, m *mdrmKitMeshes) {
	segs := cfg.segments
	kickR := cfg.bassRadius

	// Sleek 4-post tubular rack (front crossbar + left/right wing bars).
	rackH := 0.78
	posts := []mdrmVec3{
		{-0.62, 0, -0.14}, // far right
		{-0.32, 0, 0.24},  // front right
		{0.32, 0, 0.24},   // front left
		{0.62, 0, -0.14},  // far left
	}
	for _, p := range posts {
		mdrmAddCylinder(m.chrome, mdrmVec3{p.x, 0.02, p.z}, mdrmVec3{p.x, rackH + 0.06, p.z}, 0.018, 0.018, 10, 0, false, true, true)
		mdrmAddCylinder(m.seat, mdrmVec3{p.x, 0, p.z}, mdrmVec3{p.x, 0.024, p.z}, 0.028, 0.024, 10, 0, false, true, true)
	}
	// Horizontal crossbars (upper and lower front brace).
	mdrmAddCylinder(m.chrome, mdrmVec3{posts[0].x, rackH, posts[0].z}, mdrmVec3{posts[1].x, rackH, posts[1].z}, 0.017, 0.017, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, mdrmVec3{posts[1].x, rackH, posts[1].z}, mdrmVec3{posts[2].x, rackH, posts[2].z}, 0.017, 0.017, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, mdrmVec3{posts[2].x, rackH, posts[2].z}, mdrmVec3{posts[3].x, rackH, posts[3].z}, 0.017, 0.017, 10, 0, false, true, true)
	mdrmAddCylinder(m.chrome, mdrmVec3{posts[1].x, 0.34, posts[1].z}, mdrmVec3{posts[2].x, 0.34, posts[2].z}, 0.014, 0.014, 8, 0, false, true, true)

	// Compact vertical kick trigger pad + kick pedal.
	kickCenter := mdrmVec3{0, kickR + 0.14, 0.14}
	mdrmAddElectronicPad(m, kickCenter, mdrmVec3{0, 0, -1}, kickR, 0.08, segs)
	// Vertical kick pad tower frame grounded at Y = 0.
	mdrmAddBox(m.chrome, mdrmVec3{0, 0.014, 0.18}, mdrmVec3{1, 0, 0}, mdrmVec3{0, 1, 0}, mdrmVec3{0, 0, 1}, 0.10, 0.014, 0.10)
	mdrmAddCylinder(m.chrome, mdrmVec3{0, 0.02, 0.21}, mdrmVec3{0, kickCenter.y, 0.19}, 0.014, 0.014, 8, 0, false, true, true)
	mdrmAddKickPedal(m, kickCenter, 0.08, 0)

	// Snare mesh pad mounted on front-left arm.
	snareCenter := mdrmVec3{0.28, 0.68, -0.18}
	snareAxis := mdrmUnit(mdrmVec3{-0.08, 1.0, -0.14})
	mdrmAddElectronicPad(m, snareCenter, snareAxis, 0.145, 0.055, segs)
	mdrmAddCylinder(m.chrome, mdrmVec3{posts[2].x, 0.64, posts[2].z}, mdrmVec3{snareCenter.x, snareCenter.y - 0.03, snareCenter.z}, 0.011, 0.011, 8, 0, false, true, true)

	// Electronic tom pads mounted along front crossbar and right wing.
	floorCount := 0
	if cfg.toms >= 2 {
		floorCount = 1
	}
	if cfg.toms >= 4 {
		floorCount = 2
	}
	rackCount := cfg.toms - floorCount
	for i := 0; i < rackCount; i++ {
		frac := 0.5
		if rackCount > 1 {
			frac = float64(i) / float64(rackCount-1)
		}
		tx := 0.18 - frac*0.36
		if rackCount == 1 {
			tx = 0.08
		}
		tomCenter := mdrmVec3{tx, rackH + 0.09, 0.12}
		mdrmAddElectronicPad(m, tomCenter, mdrmUnit(mdrmVec3{-tx * 0.25, 1.0, -0.34}), 0.115+frac*0.012, 0.048, segs)
		mdrmAddCylinder(m.chrome, mdrmVec3{tx, rackH, 0.24}, mdrmVec3{tx, tomCenter.y - 0.025, tomCenter.z}, 0.010, 0.010, 8, 0, false, true, true)
	}
	for i := 0; i < floorCount; i++ {
		frac := float64(i+1) / float64(floorCount+1)
		px := posts[1].x + (posts[0].x-posts[1].x)*frac
		pz := posts[1].z + (posts[0].z-posts[1].z)*frac
		tomCenter := mdrmVec3{px + 0.08, rackH - 0.04 - float64(i)*0.03, pz - 0.06}
		mdrmAddElectronicPad(m, tomCenter, mdrmUnit(mdrmVec3{0.18, 1.0, -0.18}), 0.135, 0.052, segs)
		mdrmAddCylinder(m.chrome, mdrmVec3{px, rackH, pz}, mdrmVec3{tomCenter.x, tomCenter.y - 0.025, tomCenter.z}, 0.010, 0.010, 8, 0, false, true, true)
	}

	// LED drum brain module mounted on the left wing bar.
	brainPos := mdrmVec3{0.58, rackH + 0.09, 0.02}
	bRight := mdrmUnit(mdrmVec3{0.35, 0, 0.94})
	bFwd := mdrmUnit(mdrmVec3{-0.94, 0, 0.35})
	bUp := mdrmUnit(mdrmAdd(mdrmVec3{0, 0.85, 0}, mdrmScale(bFwd, 0.52)))
	bFaceFwd := mdrmUnit(mdrmCross(bRight, bUp))
	mdrmAddBox(m.shell, brainPos, bRight, bUp, bFaceFwd, 0.11, 0.024, 0.075)
	// Recessed LCD display screen (head color) + control knobs (cymbal accent).
	mdrmAddBox(m.head, mdrmAdd(brainPos, mdrmAdd(mdrmScale(bUp, 0.025), mdrmScale(bRight, -0.02))), bRight, bUp, bFaceFwd, 0.045, 0.005, 0.032)
	for k := 0; k < 4; k++ {
		kp := mdrmAdd(brainPos, mdrmAdd(mdrmScale(bUp, 0.026), mdrmAdd(mdrmScale(bRight, 0.055), mdrmScale(bFaceFwd, -0.045+float64(k)*0.03))))
		mdrmAddCylinder(m.cymbal, kp, mdrmAdd(kp, mdrmScale(bUp, 0.014)), 0.009, 0.008, 8, 0, false, true, true)
	}
	mdrmAddCylinder(m.chrome, mdrmVec3{0.52, rackH, 0.0}, brainPos, 0.011, 0.011, 8, 0, false, true, true)

	// Electronic trigger cymbals on rack arms.
	eCymbals := []struct {
		base mdrmVec3
		pos  mdrmVec3
		axis mdrmVec3
		r    float64
	}{
		{mdrmVec3{posts[3].x, rackH, posts[3].z}, mdrmVec3{0.54, 0.96, -0.14}, mdrmUnit(mdrmVec3{-0.10, 1, -0.10}), 0.155},
		{mdrmVec3{posts[2].x, rackH, posts[2].z}, mdrmVec3{0.34, 1.18, 0.18}, mdrmUnit(mdrmVec3{-0.16, 1, -0.26}), 0.175},
		{mdrmVec3{posts[1].x, rackH, posts[1].z}, mdrmVec3{-0.38, 1.16, 0.14}, mdrmUnit(mdrmVec3{0.18, 1, -0.24}), 0.185},
		{mdrmVec3{posts[0].x, rackH, posts[0].z}, mdrmVec3{-0.58, 1.08, -0.14}, mdrmUnit(mdrmVec3{0.24, 1, -0.16}), 0.175},
		{mdrmVec3{0.0, rackH, 0.24}, mdrmVec3{0.0, 1.24, 0.22}, mdrmUnit(mdrmVec3{0, 1, -0.26}), 0.14},
		{mdrmVec3{posts[3].x, rackH, posts[3].z}, mdrmVec3{0.68, 1.14, -0.04}, mdrmUnit(mdrmVec3{-0.22, 1, -0.14}), 0.165},
		{mdrmVec3{posts[0].x, rackH, posts[0].z}, mdrmVec3{-0.70, 1.18, -0.28}, mdrmUnit(mdrmVec3{0.28, 1, -0.12}), 0.17},
		{mdrmVec3{-0.15, rackH, 0.24}, mdrmVec3{-0.18, 1.28, 0.24}, mdrmUnit(mdrmVec3{0.08, 1, -0.26}), 0.15},
	}
	for i := 0; i < cfg.cymbals && i < len(eCymbals); i++ {
		ec := eCymbals[i]
		mdrmAddCylinder(m.chrome, ec.base, mdrmVec3{ec.base.x, ec.pos.y - 0.08, ec.base.z}, 0.010, 0.009, 8, 0, false, true, true)
		mdrmAddCylinder(m.chrome, mdrmVec3{ec.base.x, ec.pos.y - 0.08, ec.base.z}, mdrmVec3{ec.pos.x, ec.pos.y - 0.015, ec.pos.z}, 0.008, 0.008, 8, 0, false, true, true)
		mdrmAddCymbal(m, ec.pos, ec.axis, ec.r, segs, false)
	}

	if cfg.throne {
		mdrmAddThrone(m, 0.0, -0.64, 0.53, segs, rng.Float64()*math.Pi)
	}

	// Resting sticks on snare pad.
	stickY := snareCenter.y + 0.036
	mdrmAddDrumstick(m.head,
		mdrmVec3{snareCenter.x - 0.11, stickY, snareCenter.z - 0.12},
		mdrmVec3{snareCenter.x + 0.10, stickY + 0.006, snareCenter.z + 0.12},
		0.007)
	mdrmAddDrumstick(m.head,
		mdrmVec3{snareCenter.x + 0.11, stickY, snareCenter.z - 0.12},
		mdrmVec3{snareCenter.x - 0.09, stickY + 0.006, snareCenter.z + 0.12},
		0.007)
}

// mdrmAddTaikoBarrel builds a bulging lacquered nagado-daiko barrel drum with tacked hide heads and studs.
func mdrmAddTaikoBarrel(m *mdrmKitMeshes, center, axis mdrmVec3, headR, bulgeR, length float64, segs int, ropeLaced bool) {
	w := mdrmUnit(axis)
	u, v, _ := mdrmOrthoBasis(w)
	halfL := length * 0.5

	// Bulging wooden barrel profile along axis.
	prof := []mdrmProfilePt{
		{h: -halfL, r: headR},
		{h: -halfL * 0.65, r: headR + (bulgeR-headR)*0.68},
		{h: -halfL * 0.25, r: headR + (bulgeR-headR)*0.96},
		{h: 0, r: bulgeR},
		{h: halfL * 0.25, r: headR + (bulgeR-headR)*0.96},
		{h: halfL * 0.65, r: headR + (bulgeR-headR)*0.68},
		{h: halfL, r: headR},
	}
	mdrmAddLatheOriented(m.shell, center, w, prof, segs, false, false)

	// Stretched hide drumheads wrapping slightly over both rims.
	wrap := math.Min(0.055, length*0.14)
	mdrmAddCylinder(m.head, mdrmAdd(center, mdrmScale(w, halfL-wrap)), mdrmAdd(center, mdrmScale(w, halfL+0.004)), headR*1.02, headR*1.005, segs, 0, false, false, true)
	mdrmAddCylinder(m.head, mdrmAdd(center, mdrmScale(w, -halfL-0.004)), mdrmAdd(center, mdrmScale(w, -halfL+wrap)), headR*1.005, headR*1.02, segs, 0, false, true, false)

	if ropeLaced {
		// Braided hemp rope lacing crisscrossing between the two rims (shime/okedo style).
		ropePairs := 12
		ropeR := math.Max(0.006, headR*0.032)
		mdrmAddTorus(m.seat, mdrmAdd(center, mdrmScale(w, halfL-wrap*0.35)), w, headR*1.035, ropeR*1.1, segs, 6)
		mdrmAddTorus(m.seat, mdrmAdd(center, mdrmScale(w, -halfL+wrap*0.35)), w, headR*1.035, ropeR*1.1, segs, 6)
		for i := 0; i < ropePairs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(ropePairs)
			a1 := 2.0 * math.Pi * (float64(i) + 0.5) / float64(ropePairs)
			a2 := 2.0 * math.Pi * float64(i+1) / float64(ropePairs)
			pt := func(h, r, a float64) mdrmVec3 {
				rad := mdrmAdd(mdrmScale(u, math.Cos(a)), mdrmScale(v, math.Sin(a)))
				return mdrmAdd(center, mdrmAdd(mdrmScale(w, h), mdrmScale(rad, r)))
			}
			pTop0 := pt(halfL-wrap*0.35, headR*1.04, a0)
			pBot1 := pt(-halfL+wrap*0.35, headR*1.04, a1)
			pTop2 := pt(halfL-wrap*0.35, headR*1.04, a2)
			mdrmAddCylinder(m.seat, pTop0, pBot1, ropeR, ropeR, 6, 0, false, true, true)
			mdrmAddCylinder(m.seat, pBot1, pTop2, ropeR, ropeR, 6, 0, false, true, true)
		}
		// Equatorial tightening rope belt.
		mdrmAddTorus(m.seat, center, w, bulgeR+ropeR*1.2, ropeR*1.3, segs, 6)
	} else {
		// Brass tack studs (byo) ringing both hide edges + side iron carrying rings (kan).
		tackCount := 16
		for _, sign := range []float64{-1.0, 1.0} {
			ringH := sign * (halfL - wrap*0.65)
			for i := 0; i < tackCount; i++ {
				a := 2.0 * math.Pi * float64(i) / float64(tackCount)
				rad := mdrmAdd(mdrmScale(u, math.Cos(a)), mdrmScale(v, math.Sin(a)))
				p0 := mdrmAdd(center, mdrmAdd(mdrmScale(w, ringH), mdrmScale(rad, headR*1.01)))
				p1 := mdrmAdd(p0, mdrmScale(rad, 0.010))
				mdrmAddCylinder(m.cymbal, p0, p1, 0.009, 0.005, 6, 0, false, false, true)
			}
		}
		// Pair of decorative brass side rings.
		for _, sign := range []float64{-1.0, 1.0} {
			ringPos := mdrmAdd(center, mdrmScale(u, sign*(bulgeR+0.02)))
			mdrmAddTorus(m.cymbal, ringPos, u, 0.038, 0.007, 12, 6)
		}
	}
}

// mdrmAddOakTrestleStand builds a traditional angled wooden oak trestle stand grounded at Y = 0.
func mdrmAddOakTrestleStand(m *mdrmKitMeshes, x, z, width, depth, frontH, backH, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := mdrmVec3{c, 0, -s}
	fwd := mdrmVec3{s, 0, c}
	up := mdrmVec3{0, 1, 0}

	beamR := 0.026
	halfW := width * 0.5
	halfD := depth * 0.5

	for _, side := range []float64{-1.0, 1.0} {
		// Grounded horizontal oak runner at Y = 0.
		rCenter := mdrmAdd(mdrmVec3{x, beamR, z}, mdrmScale(right, side*halfW))
		mdrmAddBox(m.chrome, rCenter, right, up, fwd, beamR, beamR, halfD)

		// Front and back vertical/angled posts.
		pFrontBot := mdrmAdd(rCenter, mdrmScale(fwd, halfD*0.65))
		pFrontTop := mdrmVec3{pFrontBot.x, frontH, pFrontBot.z}
		pBackBot := mdrmAdd(rCenter, mdrmScale(fwd, -halfD*0.65))
		pBackTop := mdrmVec3{pBackBot.x, backH, pBackBot.z}

		mdrmAddCylinder(m.chrome, pFrontBot, pFrontTop, beamR*0.92, beamR*0.86, 8, 0, false, true, true)
		mdrmAddCylinder(m.chrome, pBackBot, pBackTop, beamR*0.92, beamR*0.86, 8, 0, false, true, true)
		// Angled cradle rail connecting front top to back top.
		mdrmAddCylinder(m.chrome, pBackTop, pFrontTop, beamR*0.95, beamR*0.95, 8, 0, false, true, true)
	}

	// Transverse oak crossbars linking left and right trestle frames.
	for _, zOff := range []float64{-halfD * 0.55, halfD * 0.55} {
		barCenter := mdrmAdd(mdrmVec3{x, 0.16, z}, mdrmScale(fwd, zOff))
		mdrmAddBox(m.chrome, barCenter, right, up, fwd, halfW+beamR, beamR*0.8, beamR*0.8)
	}
}

// mdrmBuildTaiko builds a traditional Japanese taiko stage drum ensemble on angled oak trestle stands.
func mdrmBuildTaiko(cfg mdrmNormalizedOpts, rng *mdrmRNG, m *mdrmKitMeshes) {
	segs := cfg.segments
	mainR := cfg.bassRadius
	mainBulge := mainR * 1.18
	mainLen := mainR * 1.85

	// Central large nagado-daiko tilted toward the performer (-Z).
	mainCenter := mdrmVec3{0, mainBulge + 0.30, 0.14}
	mainAxis := mdrmUnit(mdrmVec3{0, -0.58, 0.81})
	mdrmAddTaikoBarrel(m, mainCenter, mainAxis, mainR, mainBulge, mainLen, segs, false)
	mdrmAddOakTrestleStand(m, 0, 0.14, mainR*1.45, mainLen*0.95, 0.62, 0.36, 0)

	// Secondary taiko drums (rope-laced shime-daiko and flanking chu-daiko) arranged in a stage arc.
	for i := 0; i < cfg.toms; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		tier := i / 2
		ang := side * (0.62 + float64(tier)*0.42)
		dist := 0.82 + float64(tier)*0.22
		dx := dist * math.Sin(ang)
		dz := -0.10 + dist*math.Cos(ang) - 0.55

		if i%2 == 0 {
			// Rope-laced shime-daiko (smaller, tighter drum) on low angled wooden stand.
			sr := mainR * 0.52
			sLen := sr * 0.85
			sc := mdrmVec3{dx, 0.58, dz}
			sAxis := mdrmUnit(mdrmVec3{-side * 0.25, 0.88, -0.40})
			mdrmAddTaikoBarrel(m, sc, sAxis, sr, sr*1.04, sLen, segs, true)
			mdrmAddOakTrestleStand(m, dx, dz, sr*1.5, sr*1.5, 0.44, 0.30, -ang*0.5)
		} else {
			// Medium rope-laced okedo/chu-daiko barrel drum on oak stand.
			cr := mainR * 0.68
			cLen := cr * 1.75
			cc := mdrmVec3{dx, cr + 0.34, dz}
			cAxis := mdrmUnit(mdrmVec3{-side * 0.35, -0.45, 0.82})
			mdrmAddTaikoBarrel(m, cc, cAxis, cr, cr*1.12, cLen, segs, true)
			mdrmAddOakTrestleStand(m, dx, dz, cr*1.45, cLen*0.90, 0.54, 0.34, -ang*0.4)
		}
	}

	// Traditional suspended brass stage gong(s) (dora) in timber frames when cymbals > 0.
	for i := 0; i < cfg.cymbals; i++ {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		tier := i / 2
		gx := side * (0.86 + float64(tier)*0.36)
		gz := 0.38 - float64(tier)*0.18
		frameW := 0.62
		frameH := 1.18
		gongR := 0.21

		// Wooden gong frame grounded at Y = 0.
		for _, fs := range []float64{-1.0, 1.0} {
			px := gx + fs*frameW*0.5
			mdrmAddBox(m.chrome, mdrmVec3{px, 0.022, gz}, mdrmVec3{1, 0, 0}, mdrmVec3{0, 1, 0}, mdrmVec3{0, 0, 1}, 0.024, 0.022, 0.16)
			mdrmAddCylinder(m.chrome, mdrmVec3{px, 0.03, gz}, mdrmVec3{px, frameH, gz}, 0.022, 0.020, 8, 0, false, true, true)
		}
		mdrmAddBox(m.chrome, mdrmVec3{gx, frameH, gz}, mdrmVec3{1, 0, 0}, mdrmVec3{0, 1, 0}, mdrmVec3{0, 0, 1}, frameW*0.62, 0.026, 0.028)

		// Hanging cords + spun-bronze gong disc.
		gongCenter := mdrmVec3{gx, frameH - 0.34, gz}
		mdrmAddCylinder(m.seat, mdrmVec3{gx - 0.10, frameH - 0.02, gz}, mdrmVec3{gx - 0.08, gongCenter.y + gongR*0.85, gz}, 0.005, 0.005, 6, 0, false, true, true)
		mdrmAddCylinder(m.seat, mdrmVec3{gx + 0.10, frameH - 0.02, gz}, mdrmVec3{gx + 0.08, gongCenter.y + gongR*0.85, gz}, 0.005, 0.005, 6, 0, false, true, true)
		mdrmAddCymbal(m, gongCenter, mdrmVec3{0, 0, -1}, gongR, segs, false)
	}

	// Optional traditional wooden performer bench/stool.
	if cfg.throne {
		sx, sz := 0.0, -0.68
		mdrmAddBox(m.chrome, mdrmVec3{sx, 0.38, sz}, mdrmVec3{1, 0, 0}, mdrmVec3{0, 1, 0}, mdrmVec3{0, 0, 1}, 0.20, 0.022, 0.12)
		for _, lx := range []float64{-0.15, 0.15} {
			for _, lz := range []float64{-0.08, 0.08} {
				mdrmAddCylinder(m.chrome, mdrmVec3{sx + lx, 0, sz + lz}, mdrmVec3{sx + lx, 0.37, sz + lz}, 0.018, 0.016, 8, 0, false, true, true)
			}
		}
	}

	// Pair of thick tapered wooden bachi drumsticks resting across the main taiko barrel.
	bachiY := mainCenter.y + mainBulge + 0.014
	jitter := (rng.Float64() - 0.5) * 0.04
	mdrmAddCylinder(m.seat,
		mdrmVec3{-0.22, bachiY, mainCenter.z - 0.06 + jitter},
		mdrmVec3{0.20, bachiY + 0.01, mainCenter.z + 0.05 + jitter},
		0.012, 0.014, 10, 0, false, true, true)
	mdrmAddCylinder(m.seat,
		mdrmVec3{-0.20, bachiY, mainCenter.z + 0.06 - jitter},
		mdrmVec3{0.22, bachiY + 0.01, mainCenter.z - 0.05 - jitter},
		0.012, 0.014, 10, 0, false, true, true)
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic I/O utilities
// ---------------------------------------------------------------------------

func mdrmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mdrmRNG struct {
	state uint64
}

func mdrmNewRNG(seed int64) *mdrmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrmRNG{state: s}
}

func (r *mdrmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mdrmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdrmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdrmCleanZero(v[0]), mdrmCleanZero(v[1]), mdrmCleanZero(v[2])}
}

func mdrmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdrmParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdrmSRGBToLinear(float64(r) / 255.0),
		mdrmSRGBToLinear(float64(g) / 255.0),
		mdrmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdrmSRGBToLinear(c float64) float64 {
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

func mdrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdrumkit-*.tmp")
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
