package authormeshdam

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
	mclmDefaultPreset       = "colonnade"
	mclmDefaultCount        = 4
	mclmDefaultSpacing      = 2.4
	mclmDefaultColumnHeight = 4.2
	mclmDefaultColumnRadius = 0.34
	mclmDefaultFlutes       = 16
	mclmDefaultDamage       = 0.0
	mclmDefaultSegments     = 24
	mclmDefaultSeed         = int64(1)

	mclmMinCount    = 2
	mclmMaxCount    = 16
	mclmMinFlutes   = 6
	mclmMaxFlutes   = 32
	mclmMinSegments = 8
	mclmMaxSegments = 64
)

// MeshColumnsOptions configures BuildMeshColumns and WriteMeshColumnsGLB.
type MeshColumnsOptions struct {
	Preset       string
	Count        int
	Spacing      float64
	ColumnHeight float64
	ColumnRadius float64
	Flutes       int
	Damage       float64
	Segments     int
	Seed         int64
	StoneColor   string
	TrimColor    string
	AccentColor  string
	FloorColor   string
}

// DefaultMeshColumnsOptions returns the default modular colonnade generator options.
func DefaultMeshColumnsOptions() MeshColumnsOptions {
	return MeshColumnsOptions{
		Preset:       mclmDefaultPreset,
		Count:        mclmDefaultCount,
		Spacing:      mclmDefaultSpacing,
		ColumnHeight: mclmDefaultColumnHeight,
		ColumnRadius: mclmDefaultColumnRadius,
		Flutes:       mclmDefaultFlutes,
		Damage:       mclmDefaultDamage,
		Segments:     mclmDefaultSegments,
		Seed:         mclmDefaultSeed,
	}
}

// MeshColumnsReport summarizes a BuildMeshColumns or WriteMeshColumnsGLB run.
type MeshColumnsReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Count        int        `json:"count"`
	Spacing      float64    `json:"spacing"`
	ColumnHeight float64    `json:"columnHeight"`
	ColumnRadius float64    `json:"columnRadius"`
	Flutes       int        `json:"flutes"`
	Damage       float64    `json:"damage"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mclmNormalizedOpts struct {
	preset       string
	count        int
	spacing      float64
	columnHeight float64
	columnRadius float64
	flutes       int
	damage       float64
	segments     int
	seed         int64
	stoneColor   [3]float64
	trimColor    [3]float64
	accentColor  [3]float64
	floorColor   [3]float64
}

func mclmPresetDefaultColors(preset string) (stone, trim, accent, floor string) {
	switch preset {
	case "ruined":
		return "#c7bfb0", "#a89f8f", "#8a7f70", "#9a9183"
	case "cloister":
		return "#c6beb2", "#a9a093", "#8c7b66", "#8d867b"
	case "hypostyle":
		return "#d6b584", "#c29b64", "#2c6b8f", "#b69160"
	case "scifi":
		return "#4b5563", "#2b3340", "#22d3ee", "#1f252e"
	default: // colonnade
		return "#e4ded2", "#d0c8b9", "#caa34a", "#b8b0a2"
	}
}

func mclmNormalizeOptions(opts MeshColumnsOptions) (mclmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mclmDefaultPreset
	}
	switch preset {
	case "colonnade", "ruined", "cloister", "hypostyle", "scifi":
	default:
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: unsupported preset %q (want colonnade, ruined, cloister, hypostyle, or scifi)", opts.Preset)
	}

	if opts.Count < mclmMinCount || opts.Count > mclmMaxCount {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: count must be in [%d, %d], got %d", mclmMinCount, mclmMaxCount, opts.Count)
	}
	if !mclmIsFinite(opts.Spacing) || opts.Spacing <= 0 {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: spacing must be finite and > 0, got %v", opts.Spacing)
	}
	if !mclmIsFinite(opts.ColumnHeight) || opts.ColumnHeight <= 0 {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: column-height must be finite and > 0, got %v", opts.ColumnHeight)
	}
	if !mclmIsFinite(opts.ColumnRadius) || opts.ColumnRadius <= 0 {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: column-radius must be finite and > 0, got %v", opts.ColumnRadius)
	}
	if opts.Flutes != 0 && (opts.Flutes < mclmMinFlutes || opts.Flutes > mclmMaxFlutes) {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: flutes must be 0 or in [%d, %d], got %d", mclmMinFlutes, mclmMaxFlutes, opts.Flutes)
	}
	if !mclmIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: damage must be finite and in [0, 1], got %v", opts.Damage)
	}
	if opts.Segments < mclmMinSegments || opts.Segments > mclmMaxSegments {
		return mclmNormalizedOpts{}, fmt.Errorf("gen mesh columns: segments must be in [%d, %d], got %d", mclmMinSegments, mclmMaxSegments, opts.Segments)
	}

	defStone, defTrim, defAccent, defFloor := mclmPresetDefaultColors(preset)

	rawStone := strings.TrimSpace(opts.StoneColor)
	if rawStone == "" {
		rawStone = defStone
	}
	stoneColor, err := mclmParseHexRGBLinear(rawStone)
	if err != nil {
		return mclmNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = defTrim
	}
	trimColor, err := mclmParseHexRGBLinear(rawTrim)
	if err != nil {
		return mclmNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = defAccent
	}
	accentColor, err := mclmParseHexRGBLinear(rawAccent)
	if err != nil {
		return mclmNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	rawFloor := strings.TrimSpace(opts.FloorColor)
	if rawFloor == "" {
		rawFloor = defFloor
	}
	floorColor, err := mclmParseHexRGBLinear(rawFloor)
	if err != nil {
		return mclmNormalizedOpts{}, diag.Usagef("-floor-color: %v", err)
	}

	return mclmNormalizedOpts{
		preset:       preset,
		count:        opts.Count,
		spacing:      opts.Spacing,
		columnHeight: opts.ColumnHeight,
		columnRadius: opts.ColumnRadius,
		flutes:       opts.Flutes,
		damage:       opts.Damage,
		segments:     opts.Segments,
		seed:         opts.Seed,
		stoneColor:   stoneColor,
		trimColor:    trimColor,
		accentColor:  accentColor,
		floorColor:   floorColor,
	}, nil
}

// BuildMeshColumns constructs a deterministic procedural modular colonnade, arcade, hypostyle, or sci-fi pillar array.
func BuildMeshColumns(opts MeshColumnsOptions) (*scenemodel.Built, MeshColumnsReport, error) {
	cfg, err := mclmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshColumnsReport{}, err
	}

	stone := &mclmSubmesh{}
	trim := &mclmSubmesh{}
	floor := &mclmSubmesh{}
	accent := &mclmSubmesh{}
	rng := mclmNewRNG(cfg.seed)

	switch cfg.preset {
	case "colonnade":
		mclmBuildColonnade(cfg, rng, stone, trim, floor, accent)
	case "ruined":
		mclmBuildRuined(cfg, rng, stone, trim, floor, accent)
	case "cloister":
		mclmBuildCloister(cfg, rng, stone, trim, floor, accent)
	case "hypostyle":
		mclmBuildHypostyle(cfg, rng, stone, trim, floor, accent)
	case "scifi":
		mclmBuildSciFi(cfg, rng, stone, trim, floor, accent)
	}

	stoneMat, trimMat, floorMat, accentMat := mclmBuildMaterials(cfg)

	submeshes := []struct {
		mesh *mclmSubmesh
		mat  scenemodel.Material
	}{
		{stone, stoneMat},
		{trim, trimMat},
		{floor, floorMat},
		{accent, accentMat},
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	for _, s := range submeshes {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("columns")
	if err := root.AddChild(node); err != nil {
		return nil, MeshColumnsReport{}, fmt.Errorf("gen mesh columns: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"columns": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "columns",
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

	rep := MeshColumnsReport{
		Preset:       cfg.preset,
		Count:        cfg.count,
		Spacing:      cfg.spacing,
		ColumnHeight: cfg.columnHeight,
		ColumnRadius: cfg.columnRadius,
		Flutes:       cfg.flutes,
		Damage:       cfg.damage,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mclmCleanVec3(bMin),
		BoundsMax:    mclmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshColumnsGLB generates a procedural column array GLB and writes it atomically to outPath.
func WriteMeshColumnsGLB(outPath string, opts MeshColumnsOptions) (MeshColumnsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshColumnsReport{}, errors.New("gen mesh columns: output path is required")
	}

	built, rep, err := BuildMeshColumns(opts)
	if err != nil {
		return MeshColumnsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshColumnsReport{}, fmt.Errorf("gen mesh columns: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshColumnsReport{}, fmt.Errorf("gen mesh columns: mkdir: %w", err)
	}
	if err := mclmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshColumnsReport{}, fmt.Errorf("gen mesh columns: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mclmBuildMaterials(cfg mclmNormalizedOpts) (stone, trim, floor, accent scenemodel.Material) {
	toVec4 := func(c [3]float64) math3d.Vec4 {
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
	}

	stone = scenemodel.Material{
		Name:      "columns_stone",
		BaseColor: toVec4(cfg.stoneColor),
		Roughness: 0.62,
		Metallic:  0.0,
	}
	trim = scenemodel.Material{
		Name:      "columns_trim",
		BaseColor: toVec4(cfg.trimColor),
		Roughness: 0.56,
		Metallic:  0.0,
	}
	floor = scenemodel.Material{
		Name:      "columns_floor",
		BaseColor: toVec4(cfg.floorColor),
		Roughness: 0.78,
		Metallic:  0.0,
	}
	accent = scenemodel.Material{
		Name:      "columns_accent",
		BaseColor: toVec4(cfg.accentColor),
		Roughness: 0.32,
		Metallic:  0.82,
	}

	switch cfg.preset {
	case "colonnade":
		stone.Roughness = 0.42
		trim.Roughness = 0.48
		floor.Roughness = 0.65
		accent.Roughness = 0.28
		accent.Metallic = 0.86
	case "ruined":
		stone.Roughness = 0.84
		trim.Roughness = 0.86
		floor.Roughness = 0.88
		accent.Roughness = 0.92
		accent.Metallic = 0.0
	case "cloister":
		stone.Roughness = 0.76
		trim.Roughness = 0.72
		floor.Roughness = 0.80
		accent.Roughness = 0.58
		accent.Metallic = 0.16
	case "hypostyle":
		stone.Roughness = 0.78
		trim.Roughness = 0.74
		floor.Roughness = 0.82
		accent.Roughness = 0.44
		accent.Metallic = 0.14
	case "scifi":
		stone.Roughness = 0.38
		stone.Metallic = 0.74
		trim.Roughness = 0.34
		trim.Metallic = 0.82
		floor.Roughness = 0.48
		floor.Metallic = 0.68
		accent.Roughness = 0.18
		accent.Metallic = 0.10
		accent.Emissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.6),
			Y: float32(cfg.accentColor[1] * 1.6),
			Z: float32(cfg.accentColor[2] * 1.6),
		}
	}
	return stone, trim, floor, accent
}

// mclmSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mclmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mclmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mclmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mclmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mclmSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mclmVec3 struct {
	x, y, z float64
}

func mclmAdd(a, b mclmVec3) mclmVec3 { return mclmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mclmSub(a, b mclmVec3) mclmVec3 { return mclmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mclmScale(a mclmVec3, s float64) mclmVec3 { return mclmVec3{a.x * s, a.y * s, a.z * s} }

func mclmCross(a, b mclmVec3) mclmVec3 {
	return mclmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mclmUnit(a mclmVec3) mclmVec3 {
	nx, ny, nz := mclmNormalize3(a.x, a.y, a.z)
	return mclmVec3{nx, ny, nz}
}

func mclmOrthoBasis(axis mclmVec3) (mclmVec3, mclmVec3, mclmVec3) {
	w := mclmUnit(axis)
	ref := mclmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mclmVec3{1, 0, 0}
	}
	u := mclmUnit(mclmCross(ref, w))
	v := mclmUnit(mclmCross(w, u))
	return u, v, w
}

type mclmProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mclmAddLatheAt revolves a vertical profile around (cx, *, cz) with outward normals, UVs, and optional fluting.
func mclmAddLatheAt(m *mclmSubmesh, cx, cz float64, pts []mclmProfilePt, segments, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		dy := pts[i].y - pts[i-1].y
		dr := pts[i].r - pts[i-1].r
		totalArc += math.Hypot(dy, dr)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	evalRadius := func(pt mclmProfilePt, theta float64) float64 {
		r := pt.r
		if pt.fluted && fluteCount > 0 && fluteAmp != 0 {
			// Negative cos produces crisp concave channels separated by sharp arrises.
			r -= fluteAmp * math.Abs(math.Sin(0.5*float64(fluteCount)*theta))
		}
		if r < 0 {
			r = 0
		}
		return r
	}

	// Ensure enough angular resolution to represent flutes cleanly.
	effSegs := segments
	if fluteCount > 0 && fluteAmp != 0 {
		minForFlutes := fluteCount * 2
		if minForFlutes > 96 {
			minForFlutes = 96
		}
		if effSegs < minForFlutes {
			effSegs = minForFlutes
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}

		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < effSegs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(effSegs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(effSegs)
			u0 := float64(s) / float64(effSegs)
			u1 := float64(s+1) / float64(effSegs)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			r00 := evalRadius(p0, t0)
			r01 := evalRadius(p0, t1)
			r10 := evalRadius(p1, t0)
			r11 := evalRadius(p1, t1)

			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1
			if (p0.fluted || p1.fluted) && fluteCount > 0 && fluteAmp != 0 {
				// Approximate tangential slope of flute channel.
				eps := 0.5 * (t1 - t0) * 0.25
				if r00 > 1e-6 {
					d0 := (evalRadius(p0, t0+eps) - evalRadius(p0, t0-eps)) / (2 * eps)
					tang := d0 / r00
					n0x, n0y, n0z = mclmNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
				}
				if r01 > 1e-6 {
					d1 := (evalRadius(p0, t1+eps) - evalRadius(p0, t1-eps)) / (2 * eps)
					tang := d1 / r01
					n1x, n1y, n1z = mclmNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
				}
			}

			va := m.AddVertex(cx+r00*c0, p0.y, cz+r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(cx+r01*c1, p0.y, cz+r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(cx+r11*c1, p1.y, cz+r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(cx+r10*c0, p1.y, cz+r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, effSegs+1)
		for s := 0; s <= effSegs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(effSegs)
			r := evalRadius(pts[0], t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y0, cz+r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < effSegs; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, effSegs+1)
		for s := 0; s <= effSegs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(effSegs)
			r := evalRadius(last, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y1, cz+r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < effSegs; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mclmAddBox adds an axis-aligned box rotated by yaw (radians around Y) centered at (cx, cy, cz).
func mclmAddBox(m *mclmSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	ux := mclmVec3{cyaw, 0, -syaw}
	uy := mclmVec3{0, 1, 0}
	uz := mclmVec3{syaw, 0, cyaw}
	mclmAddBoxBasis(m, mclmVec3{cx, cy, cz}, ux, uy, uz, sx, sy, sz)
}

// mclmAddBoxBasis adds an oriented box with orthonormal basis (ux, uy, uz) and full side lengths (sx, sy, sz).
func mclmAddBoxBasis(m *mclmSubmesh, center, ux, uy, uz mclmVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	pt := func(lx, ly, lz float64) mclmVec3 {
		return mclmAdd(center, mclmAdd(mclmScale(ux, lx), mclmAdd(mclmScale(uy, ly), mclmScale(uz, lz))))
	}
	addFace := func(p0, p1, p2, p3, n mclmVec3, uScale, vScale float64) {
		va := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uScale, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uScale, vScale)
		vd := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vScale)
		m.AddQuad(va, vb, vc, vd)
	}

	// +X, -X
	addFace(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ux, sz, sy)
	addFace(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mclmScale(ux, -1), sz, sy)
	// +Y, -Y
	addFace(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), uy, sx, sz)
	addFace(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mclmScale(uy, -1), sx, sz)
	// +Z, -Z
	addFace(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), uz, sx, sy)
	addFace(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mclmScale(uz, -1), sx, sy)
}

// mclmAddCylinderOriented adds a frustum or fluted drum along p0 -> p1 with outward normals and UVs.
func mclmAddCylinderOriented(m *mclmSubmesh, p0, p1 mclmVec3, r0, r1 float64, sides int, rotOffset float64, flutes int, fluteAmp float64, flatSides, capStart, capEnd bool) {
	axis := mclmSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mclmOrthoBasis(axis)

	effSides := sides
	if flutes > 0 && fluteAmp != 0 {
		minF := flutes * 2
		if minF > 64 {
			minF = 64
		}
		if effSides < minF {
			effSides = minF
		}
	}

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	evalR := func(baseR, angle float64) float64 {
		r := baseR
		if flutes > 0 && fluteAmp != 0 {
			r -= fluteAmp * math.Abs(math.Sin(0.5*float64(flutes)*(angle-rotOffset)))
		}
		if r < 1e-6 {
			r = 1e-6
		}
		return r
	}

	ringPt := func(base mclmVec3, baseR, angle float64) mclmVec3 {
		rad := evalR(baseR, angle)
		c, s := math.Cos(angle), math.Sin(angle)
		return mclmAdd(base, mclmAdd(mclmScale(uAxis, rad*c), mclmScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mclmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mclmAdd(mclmScale(uAxis, c), mclmScale(vAxis, s))
		return mclmUnit(mclmAdd(mclmScale(radDir, nr), mclmScale(wAxis, nw)))
	}

	for s := 0; s < effSides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(effSides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(effSides)
		u0 := float64(s) / float64(effSides)
		u1 := float64(s+1) / float64(effSides)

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
			m.AddQuad(va, vb, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mclmScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, effSides+1)
		for s := 0; s <= effSides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(effSides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < effSides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, effSides+1)
		for s := 0; s <= effSides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(effSides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < effSides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mclmAddExtrudedQuadStrip extrudes a 2D polygon strip along Z from -halfZ to +halfZ for arch spandrels.
func mclmAddSpandrelPanel(m *mclmSubmesh, x0, x1, yBot0, yBot1, yTop, halfZ float64) {
	if math.Abs(x1-x0) < 1e-6 || halfZ <= 1e-6 {
		return
	}
	if yBot0 >= yTop-1e-6 && yBot1 >= yTop-1e-6 {
		return
	}
	if yBot0 > yTop {
		yBot0 = yTop
	}
	if yBot1 > yTop {
		yBot1 = yTop
	}
	// Front (+Z) face: (x0,yBot0) -> (x1,yBot1) -> (x1,yTop) -> (x0,yTop)
	a := m.AddVertex(x0, yBot0, halfZ, 0, 0, 1, 0, 0)
	b := m.AddVertex(x1, yBot1, halfZ, 0, 0, 1, 1, 0)
	c := m.AddVertex(x1, yTop, halfZ, 0, 0, 1, 1, 1)
	d := m.AddVertex(x0, yTop, halfZ, 0, 0, 1, 0, 1)
	m.AddQuad(a, b, c, d)

	// Back (-Z) face: reversed winding
	a2 := m.AddVertex(x1, yBot1, -halfZ, 0, 0, -1, 0, 0)
	b2 := m.AddVertex(x0, yBot0, -halfZ, 0, 0, -1, 1, 0)
	c2 := m.AddVertex(x0, yTop, -halfZ, 0, 0, -1, 1, 1)
	d2 := m.AddVertex(x1, yTop, -halfZ, 0, 0, -1, 0, 1)
	m.AddQuad(a2, b2, c2, d2)

	// Top (+Y) face
	ta := m.AddVertex(x0, yTop, halfZ, 0, 1, 0, 0, 0)
	tb := m.AddVertex(x1, yTop, halfZ, 0, 1, 0, 1, 0)
	tc := m.AddVertex(x1, yTop, -halfZ, 0, 1, 0, 1, 1)
	td := m.AddVertex(x0, yTop, -halfZ, 0, 1, 0, 0, 1)
	m.AddQuad(ta, tb, tc, td)
}

func mclmColumnX(i, count int, spacing float64) float64 {
	return (float64(i) - 0.5*float64(count-1)) * spacing
}

// mclmBuildColonnade builds a classical fluted marble colonnade on a 3-step stylobate
// supporting an architrave, triglyph-and-metope frieze, and projecting dentil cornice.
func mclmBuildColonnade(cfg mclmNormalizedOpts, rng *mclmRNG, stone, trim, floor, accent *mclmSubmesh) {
	H := cfg.columnHeight
	R := cfg.columnRadius
	N := cfg.count
	S := cfg.spacing
	segs := cfg.segments

	spanX := float64(N-1) * S
	stepH := mclmClamp(H*0.042, 0.10, 0.28)
	stylobateH := 3.0 * stepH
	topSlabW := spanX + 3.4*R
	topSlabD := 3.6 * R
	stepInset := 0.52 * R

	// Three-stepped stylobate plinth grounded at Y = 0.
	for tier := 0; tier < 3; tier++ {
		expand := float64(2-tier) * stepInset
		yBot := float64(tier) * stepH
		mclmAddBox(floor, 0, yBot+0.5*stepH, 0, topSlabW+2*expand, stepH, topSlabD+2*expand, 0)
	}

	fluteAmp := 0.0
	if cfg.flutes > 0 {
		fluteAmp = 0.065 * R
	}

	baseH := 0.105 * H
	capH := 0.095 * H
	shaftBot := stylobateH + baseH
	shaftTop := stylobateH + H - capH

	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		jitter := 1.0 + (rng.Float64()-0.5)*0.006
		rBase := R * jitter
		rNeck := rBase * 0.85

		// Attic base: square plinth + lower torus + scotia + upper torus.
		plinthH := baseH * 0.38
		mclmAddBox(trim, cx, stylobateH+0.5*plinthH, 0, 2.55*rBase, plinthH, 2.55*rBase, 0)
		baseProfile := []mclmProfilePt{
			{y: stylobateH + plinthH, r: 1.24 * rBase},
			{y: stylobateH + baseH*0.54, r: 1.27 * rBase},
			{y: stylobateH + baseH*0.66, r: 1.12 * rBase},
			{y: stylobateH + baseH*0.76, r: 1.07 * rBase},
			{y: stylobateH + baseH*0.88, r: 1.16 * rBase},
			{y: shaftBot, r: 1.04 * rBase},
		}
		mclmAddLatheAt(trim, cx, 0, baseProfile, segs, 0, 0, true, true)

		// Fluted classical shaft with subtle entasis swelling at 1/3 height.
		shaftSteps := 8
		shaftProfile := make([]mclmProfilePt, 0, shaftSteps+1)
		for k := 0; k <= shaftSteps; k++ {
			t := float64(k) / float64(shaftSteps)
			y := shaftBot + (shaftTop-shaftBot)*t
			entasis := 0.032 * rBase * math.Sin(math.Pi*t)
			r := rBase*(1.0-t) + rNeck*t + entasis
			fluted := k > 0 && k < shaftSteps
			shaftProfile = append(shaftProfile, mclmProfilePt{y: y, r: r, fluted: fluted})
		}
		mclmAddLatheAt(stone, cx, 0, shaftProfile, segs, cfg.flutes, fluteAmp, true, true)

		// Gilded/bronze astragal necking ring.
		neckRingH := capH * 0.14
		neckProfile := []mclmProfilePt{
			{y: shaftTop - neckRingH*0.5, r: rNeck * 1.04},
			{y: shaftTop, r: rNeck * 1.12},
			{y: shaftTop + neckRingH*0.5, r: rNeck * 1.04},
		}
		mclmAddLatheAt(accent, cx, 0, neckProfile, segs, 0, 0, false, false)

		// Flaring echinus capital + square abacus block.
		abacusH := capH * 0.36
		echinusTop := stylobateH + H - abacusH
		capProfile := []mclmProfilePt{
			{y: shaftTop, r: rNeck * 1.02},
			{y: shaftTop + (echinusTop-shaftTop)*0.30, r: rNeck * 1.15},
			{y: shaftTop + (echinusTop-shaftTop)*0.72, r: rBase * 1.24},
			{y: echinusTop, r: rBase * 1.32},
		}
		mclmAddLatheAt(trim, cx, 0, capProfile, segs, 0, 0, true, true)
		mclmAddBox(trim, cx, echinusTop+0.5*abacusH, 0, 2.55*rBase, abacusH, 2.55*rBase, 0)
	}

	// Entablature: architrave, triglyph-and-metope frieze, and projecting cornice.
	entBot := stylobateH + H
	entW := spanX + 2.75*R
	archH := 0.11 * H
	friezeH := 0.12 * H
	corniceH := 0.085 * H

	// Architrave beam + taenia ledge.
	mclmAddBox(trim, 0, entBot+0.5*archH, 0, entW, archH, 2.05*R, 0)
	taeniaH := archH * 0.22
	mclmAddBox(trim, 0, entBot+archH-0.5*taeniaH, 0, entW+0.12*R, taeniaH, 2.24*R, 0)

	// Frieze backing wall.
	friezeBot := entBot + archH
	mclmAddBox(stone, 0, friezeBot+0.5*friezeH, 0, entW-0.08*R, friezeH, 1.92*R, 0)

	// Triglyphs over each column and midway between columns, plus metope medallions.
	trigW := 0.62 * R
	trigD := 2.16 * R
	trigBarW := trigW * 0.22
	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		for _, off := range []float64{-0.32 * trigW, 0, 0.32 * trigW} {
			mclmAddBox(trim, cx+off, friezeBot+0.5*friezeH, 0, trigBarW, friezeH*0.92, trigD, 0)
		}
		if i < N-1 {
			midX := 0.5 * (cx + mclmColumnX(i+1, N, S))
			for _, off := range []float64{-0.32 * trigW, 0, 0.32 * trigW} {
				mclmAddBox(trim, midX+off, friezeBot+0.5*friezeH, 0, trigBarW, friezeH*0.92, trigD, 0)
			}
			// Metope gilded medallions on front (+Z) and back (-Z).
			for _, mx := range []float64{0.5 * (cx + midX), 0.5 * (midX + mclmColumnX(i+1, N, S))} {
				for _, sideZ := range []float64{-1.0, 1.0} {
					p0 := mclmVec3{mx, friezeBot + 0.5*friezeH, sideZ * 0.96 * R}
					p1 := mclmVec3{mx, friezeBot + 0.5*friezeH, sideZ * 1.07 * R}
					mclmAddCylinderOriented(accent, p0, p1, friezeH*0.24, friezeH*0.18, 12, 0, 0, 0, false, false, true)
				}
			}
		}
	}

	// Projecting cornice: bed molding, dentil course, overhanging corona, and crowning sima.
	cornBot := friezeBot + friezeH
	mclmAddBox(trim, 0, cornBot+corniceH*0.16, 0, entW+0.26*R, corniceH*0.32, 2.45*R, 0)
	dentilStep := mclmClamp(0.42*R, 0.08, 0.30)
	dentilCount := int(entW / dentilStep)
	if dentilCount < 4 {
		dentilCount = 4
	}
	for d := 0; d < dentilCount; d++ {
		dx := -0.5*entW + (float64(d)+0.5)*(entW/float64(dentilCount))
		mclmAddBox(trim, dx, cornBot+corniceH*0.38, 0, dentilStep*0.52, corniceH*0.20, 2.62*R, 0)
	}
	mclmAddBox(trim, 0, cornBot+corniceH*0.66, 0, entW+0.56*R, corniceH*0.36, 2.95*R, 0)
	mclmAddBox(trim, 0, cornBot+corniceH*0.92, 0, entW+0.72*R, corniceH*0.18, 3.12*R, 0)
}

// mclmBuildRuined builds a weathered broken temple colonnade with fractured column drum heights,
// fallen toppled column drums on the floor, scattered rubble, and cracked lintel sections.
func mclmBuildRuined(cfg mclmNormalizedOpts, rng *mclmRNG, stone, trim, floor, accent *mclmSubmesh) {
	H := cfg.columnHeight
	R := cfg.columnRadius
	N := cfg.count
	S := cfg.spacing
	segs := cfg.segments
	dmg := math.Max(cfg.damage, 0.35)

	spanX := float64(N-1) * S
	stepH := mclmClamp(H*0.04, 0.10, 0.24)
	stylobateH := 2.0 * stepH
	topSlabW := spanX + 3.2*R
	topSlabD := 3.4 * R
	stepInset := 0.50 * R

	// Segmented weathered stylobate slabs grounded at Y = 0.
	blocksX := N * 2
	for tier := 0; tier < 2; tier++ {
		expand := float64(1-tier) * stepInset
		fullW := topSlabW + 2*expand
		fullD := topSlabD + 2*expand
		blockW := fullW / float64(blocksX)
		yBot := float64(tier) * stepH
		for b := 0; b < blocksX; b++ {
			bx := -0.5*fullW + (float64(b)+0.5)*blockW
			// Keep grounded at Y=0 on tier 0; subtle subsidence jitter on upper tier.
			hJitter := stepH
			if tier == 1 {
				hJitter = stepH * (1.0 - rng.Float64()*0.16*dmg)
			}
			gap := blockW * (0.02 + 0.03*dmg)
			yaw := (rng.Float64() - 0.5) * 0.03 * dmg
			mclmAddBox(floor, bx, yBot+0.5*hJitter, (rng.Float64()-0.5)*0.06*R*dmg, blockW-gap, hJitter, fullD, yaw)
		}
	}

	fluteAmp := 0.0
	if cfg.flutes > 0 {
		fluteAmp = 0.06 * R
	}

	baseH := 0.10 * H
	capH := 0.09 * H
	drumCountFull := 6
	shaftTotalH := H - baseH - capH
	drumH := shaftTotalH / float64(drumCountFull)

	// Decide surviving drum count for each column.
	survivingDrums := make([]int, N)
	intactCap := make([]bool, N)
	// Guarantee an interesting ruined silhouette: at least two adjacent columns stay tall enough for a cracked lintel if N >= 3 and dmg < 0.88.
	lintelAnchor := int(rng.Float64() * float64(N-1))
	for i := 0; i < N; i++ {
		if (i == lintelAnchor || i == lintelAnchor+1) && dmg < 0.88 {
			survivingDrums[i] = drumCountFull
			intactCap[i] = true
			continue
		}
		frac := 1.0 - dmg*(0.25+0.68*rng.Float64())
		d := int(math.Round(frac * float64(drumCountFull)))
		if d < 1 {
			d = 1
		}
		if d >= drumCountFull {
			d = drumCountFull - 1
		}
		survivingDrums[i] = d
	}

	colTopY := make([]float64, N)
	fallenCount := 0
	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		plinthH := baseH * 0.42
		mclmAddBox(trim, cx, stylobateH+0.5*plinthH, 0, 2.5*R, plinthH, 2.5*R, (rng.Float64()-0.5)*0.04*dmg)
		baseProfile := []mclmProfilePt{
			{y: stylobateH + plinthH, r: 1.22 * R},
			{y: stylobateH + baseH*0.72, r: 1.12 * R},
			{y: stylobateH + baseH, r: 1.01 * R},
		}
		mclmAddLatheAt(trim, cx, 0, baseProfile, segs, 0, 0, true, true)

		yCur := stylobateH + baseH
		for d := 0; d < survivingDrums[i]; d++ {
			t0 := float64(d) / float64(drumCountFull)
			t1 := float64(d+1) / float64(drumCountFull)
			r0 := R * (1.0 - 0.14*t0)
			r1 := R * (1.0 - 0.14*t1)
			slipX := (rng.Float64() - 0.5) * 0.08 * R * dmg
			slipZ := (rng.Float64() - 0.5) * 0.08 * R * dmg
			thisH := drumH
			if d == survivingDrums[i]-1 && !intactCap[i] {
				thisH *= 0.65 + 0.30*rng.Float64()
			}
			mclmAddLatheAt(stone, cx+slipX, slipZ, []mclmProfilePt{
				{y: yCur, r: r0, fluted: true},
				{y: yCur + thisH, r: r1, fluted: true},
			}, segs, cfg.flutes, fluteAmp, true, true)
			yCur += thisH
		}

		if intactCap[i] {
			abacusH := capH * 0.38
			echTop := yCur + capH - abacusH
			mclmAddLatheAt(trim, cx, 0, []mclmProfilePt{
				{y: yCur, r: R * 0.88},
				{y: echTop, r: R * 1.28},
			}, segs, 0, 0, true, true)
			mclmAddBox(trim, cx, echTop+0.5*abacusH, 0, 2.48*R, abacusH, 2.48*R, 0)
			colTopY[i] = yCur + capH
		} else {
			// Fractured diagonal core stone cap & broken shard on top of the broken drum.
			tTop := float64(survivingDrums[i]) / float64(drumCountFull)
			rTop := R * (1.0 - 0.14*tTop)
			mclmAddBox(accent, cx+0.12*rTop, yCur+0.14*rTop, -0.08*rTop, rTop*1.15, rTop*0.42, rTop*0.95, rng.Float64()*math.Pi)
			mclmAddBox(accent, cx-0.25*rTop, yCur+0.08*rTop, 0.18*rTop, rTop*0.72, rTop*0.26, rTop*0.68, rng.Float64()*math.Pi)
			colTopY[i] = yCur

			// Spawn toppled fallen column drums resting on the ground (Y >= 0).
			missing := drumCountFull - survivingDrums[i]
			toPlace := 1
			if missing >= 3 && dmg >= 0.45 {
				toPlace = 2
			}
			for f := 0; f < toPlace; f++ {
				sideZ := 1.0
				if (i+f)%2 == 1 {
					sideZ = -1.0
				}
				fallenR := R * (0.86 + 0.10*rng.Float64())
				fallenLen := drumH * (0.85 + 0.25*rng.Float64())
				fx := cx + (rng.Float64()-0.5)*S*0.65
				fz := sideZ * (0.5*topSlabD + stepInset + fallenR*1.25 + rng.Float64()*R*1.4)
				yaw := (rng.Float64() - 0.5) * math.Pi
				dir := mclmVec3{math.Cos(yaw), 0, math.Sin(yaw)}
				p0 := mclmVec3{fx - dir.x*0.5*fallenLen, fallenR, fz - dir.z*0.5*fallenLen}
				p1 := mclmVec3{fx + dir.x*0.5*fallenLen, fallenR, fz + dir.z*0.5*fallenLen}
				mclmAddCylinderOriented(stone, p0, p1, fallenR, fallenR*0.97, segs, rng.Float64(), cfg.flutes, fluteAmp, false, true, true)
				fallenCount++
			}
		}

		// Scattered angular rubble stones around each column base.
		rubbleN := 2 + int(math.Round(dmg*2.0))
		for k := 0; k < rubbleN; k++ {
			ang := rng.Float64() * 2.0 * math.Pi
			dist := R * (1.35 + rng.Float64()*1.5)
			rw := R * (0.28 + rng.Float64()*0.38)
			rh := R * (0.18 + rng.Float64()*0.26)
			rd := R * (0.26 + rng.Float64()*0.34)
			rx := cx + math.Cos(ang)*dist
			rz := math.Sin(ang) * dist
			baseY := 0.0
			if math.Abs(rz) < 0.48*topSlabD && math.Abs(rx) < 0.48*topSlabW {
				baseY = stylobateH
			}
			mclmAddBox(accent, rx, baseY+0.5*rh, rz, rw, rh, rd, rng.Float64()*math.Pi)
		}
	}

	// Ensure at least one fallen drum exists even if damage is high or N == 2.
	if fallenCount == 0 {
		fallenR := R * 0.90
		fallenLen := drumH
		fz := 0.5*topSlabD + stepInset + fallenR*1.3
		p0 := mclmVec3{-0.5 * fallenLen, fallenR, fz}
		p1 := mclmVec3{0.5 * fallenLen, fallenR, fz}
		mclmAddCylinderOriented(stone, p0, p1, fallenR, fallenR*0.96, segs, 0.2, cfg.flutes, fluteAmp, false, true, true)
	}

	// Cracked lintel sections spanning surviving adjacent tall columns (or cantilevered stub).
	lintelH := 0.115 * H
	placedLintel := false
	for i := 0; i < N-1; i++ {
		if intactCap[i] && intactCap[i+1] {
			x0 := mclmColumnX(i, N, S)
			x1 := mclmColumnX(i+1, N, S)
			midX := 0.5 * (x0 + x1)
			yBot := math.Min(colTopY[i], colTopY[i+1])
			// Split into two cracked halves with a narrow weathered fracture gap in the middle.
			halfSpan := 0.5*S + 0.95*R
			crackGap := 0.08 * R * dmg
			mclmAddBox(trim, midX-0.5*halfSpan-0.5*crackGap, yBot+0.5*lintelH, 0, halfSpan-crackGap, lintelH, 2.05*R, 0.01*dmg)
			mclmAddBox(trim, midX+0.5*halfSpan+0.5*crackGap, yBot+0.5*lintelH-0.02*lintelH*dmg, 0, halfSpan-crackGap, lintelH, 2.05*R, -0.015*dmg)
			placedLintel = true
		}
	}
	if !placedLintel {
		// Cantilevered broken architrave stub on the tallest column.
		best := 0
		for i := 1; i < N; i++ {
			if colTopY[i] > colTopY[best] {
				best = i
			}
		}
		cx := mclmColumnX(best, N, S)
		mclmAddBox(trim, cx+0.35*R, colTopY[best]+0.5*lintelH, 0, 2.8*R, lintelH, 1.95*R, 0.03*dmg)
	}
}

// mclmBuildCloister builds a medieval abbey arcade with twin colonnettes, carved parapet wall,
// pointed Gothic stone arches, apex keystones, spandrel masonry, and stringcourse cornice.
func mclmBuildCloister(cfg mclmNormalizedOpts, rng *mclmRNG, stone, trim, floor, accent *mclmSubmesh) {
	H := cfg.columnHeight
	R := cfg.columnRadius
	N := cfg.count
	S := cfg.spacing
	segs := cfg.segments

	spanX := float64(N-1) * S
	walkwayW := spanX + 3.0*R
	walkwayD := 3.6 * R
	floorH := mclmClamp(H*0.045, 0.12, 0.28)

	// Cloister walkway floor slab grounded at Y = 0.
	mclmAddBox(floor, 0, 0.5*floorH, 0, walkwayW, floorH, walkwayD, 0)

	// Carved parapet dwarf wall running along the arcade base.
	parapetH := 0.22 * H
	parapetBot := floorH
	parapetW := spanX + 2.2*R
	parapetD := 1.85 * R
	mclmAddBox(stone, 0, parapetBot+0.5*parapetH, 0, parapetW, parapetH, parapetD, 0)

	// Chamfered coping sill atop the parapet wall.
	sillH := parapetH * 0.16
	sillTop := parapetBot + parapetH + sillH
	mclmAddBox(trim, 0, parapetBot+parapetH+0.5*sillH, 0, parapetW+0.24*R, sillH, parapetD+0.36*R, 0)

	// Carved blind-arcade panels on the parapet between piers.
	for i := 0; i < N-1; i++ {
		midX := 0.5 * (mclmColumnX(i, N, S) + mclmColumnX(i+1, N, S))
		panelW := math.Max(S-1.4*R, 0.3*R)
		panelH := parapetH * 0.56
		for _, sideZ := range []float64{-1.0, 1.0} {
			mclmAddBox(accent, midX, parapetBot+0.5*parapetH, sideZ*(0.5*parapetD+0.03*R), panelW, panelH, 0.08*R, 0)
		}
	}

	// Twin colonnettes standing on the parapet sill.
	colBot := sillTop
	springY := floorH + 0.72*H
	colH := springY - colBot
	if colH < 0.35*H {
		colH = 0.35 * H
		springY = colBot + colH
	}
	baseH := colH * 0.12
	capH := colH * 0.16
	shaftBot := colBot + baseH
	shaftTop := springY - capH
	colR := R * 0.40
	twinOffZ := R * 0.52
	fluteAmp := 0.0
	if cfg.flutes > 0 {
		fluteAmp = 0.04 * colR
	}

	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		// Shared twin plinth & base block.
		mclmAddBox(trim, cx, colBot+0.5*baseH, 0, 1.65*R, baseH, 2.05*R, 0)

		// Pair of slender colonnette shafts along ±Z.
		for _, sz := range []float64{-twinOffZ, twinOffZ} {
			mclmAddLatheAt(stone, cx, sz, []mclmProfilePt{
				{y: shaftBot, r: colR * 1.04, fluted: true},
				{y: 0.5 * (shaftBot + shaftTop), r: colR * 1.00, fluted: true},
				{y: shaftTop, r: colR * 0.96, fluted: true},
			}, segs, cfg.flutes, fluteAmp, true, true)

			// Decorative mid-shaft annulet collar ring.
			midY := 0.5*(shaftBot+shaftTop) + (rng.Float64()-0.5)*0.02*colH
			mclmAddLatheAt(accent, cx, sz, []mclmProfilePt{
				{y: midY - 0.025*colH, r: colR * 1.08},
				{y: midY, r: colR * 1.24},
				{y: midY + 0.025*colH, r: colR * 1.08},
			}, segs, 0, 0, false, false)

			// Cushion capital bell.
			mclmAddLatheAt(trim, cx, sz, []mclmProfilePt{
				{y: shaftTop, r: colR * 1.00},
				{y: shaftTop + capH*0.55, r: colR * 1.48},
				{y: springY - capH*0.28, r: colR * 1.56},
			}, segs, 0, 0, true, true)
		}

		// Shared carved impost abacus uniting the twin colonnettes.
		impostH := capH * 0.34
		mclmAddBox(trim, cx, springY-0.5*impostH, 0, 1.85*R, impostH, 2.20*R, 0)
	}

	// Pointed Gothic stone arches spanning each bay + spandrel masonry + cornice.
	archRise := mclmClamp(0.48*S, 0.22*H, 0.42*H)
	archThick := 0.46 * R
	archDepth := 1.75 * R
	crownY := springY + archRise + archThick
	corniceBot := crownY + 0.14*R
	corniceH := 0.075 * H

	archSegsPerSide := segs / 2
	if archSegsPerSide < 6 {
		archSegsPerSide = 6
	}
	if archSegsPerSide > 16 {
		archSegsPerSide = 16
	}

	for i := 0; i < N-1; i++ {
		x0 := mclmColumnX(i, N, S)
		x1 := mclmColumnX(i+1, N, S)
		midX := 0.5 * (x0 + x1)
		halfSpan := 0.5 * (x1 - x0)

		// Two-center pointed arch curve on left half (u in [0,1]) and right half (u in [0,1]).
		// Left arc rises from (x0, springY) to (midX, springY + archRise).
		evalPointed := func(side float64, t float64) (x, y float64) {
			// Smooth pointed gothic arch curve: x moves linearly-sine toward apex, y rises steeply.
			ang := t * 0.5 * math.Pi
			px := midX + side*halfSpan*math.Cos(ang)
			// Blend circular and pointed lift for authentic Gothic silhouette.
			py := springY + archRise*math.Pow(math.Sin(ang), 0.78)
			return px, py
		}

		for _, side := range []float64{-1.0, 1.0} {
			for k := 0; k < archSegsPerSide; k++ {
				t0 := float64(k) / float64(archSegsPerSide)
				t1 := float64(k+1) / float64(archSegsPerSide)
				ax, ay := evalPointed(side, t0)
				bx, by := evalPointed(side, t1)

				dx, dy := bx-ax, by-ay
				segLen := math.Hypot(dx, dy)
				if segLen < 1e-6 {
					continue
				}
				tx, ty := dx/segLen, dy/segLen
				// Outward radial normal pointing away from arch interior (upward/outward).
				nx, ny := -ty*side, tx*side
				if ny < 0 {
					nx, ny = -nx, -ny
				}

				midPt := mclmVec3{0.5*(ax+bx) + nx*0.5*archThick, 0.5*(ay+by) + ny*0.5*archThick, 0}
				ux := mclmVec3{tx, ty, 0}
				uy := mclmVec3{nx, ny, 0}
				if mclmCross(ux, uy).z < 0 {
					ux = mclmScale(ux, -1)
				}
				uz := mclmVec3{0, 0, 1}
				mclmAddBoxBasis(trim, midPt, ux, uy, uz, segLen*1.06, archThick, archDepth)

				// Spandrel masonry filling between arch extrados and cornice bottom.
				ex0, ey0 := ax+nx*archThick*0.85, ay+ny*archThick*0.85
				ex1, ey1 := bx+nx*archThick*0.85, by+ny*archThick*0.85
				if ex0 > ex1 {
					ex0, ex1 = ex1, ex0
					ey0, ey1 = ey1, ey0
				}
				mclmAddSpandrelPanel(stone, ex0, ex1, ey0, ey1, corniceBot, 0.42*archDepth)
			}
		}

		// Carved apex keystone at the crown of the pointed arch.
		mclmAddBox(accent, midX, springY+archRise+0.48*archThick, 0, 0.52*R, archThick*1.32, archDepth*1.12, 0)
	}

	// End spandrel piers at outer edges of the arcade.
	for _, endX := range []float64{mclmColumnX(0, N, S) - 0.55*R, mclmColumnX(N-1, N, S) + 0.55*R} {
		spH := corniceBot - springY
		mclmAddBox(stone, endX, springY+0.5*spH, 0, 1.1*R, spH, 0.84*archDepth, 0)
	}

	// Continuous stringcourse and overhanging cloister cornice.
	entW := spanX + 2.4*R
	mclmAddBox(trim, 0, corniceBot+0.30*corniceH, 0, entW, 0.60*corniceH, archDepth*1.18, 0)
	mclmAddBox(trim, 0, corniceBot+0.80*corniceH, 0, entW+0.40*R, 0.42*corniceH, archDepth*1.42, 0)
}

// mclmBuildHypostyle builds monumental Egyptian papyrus-capital sandstone columns with
// circular plinths, polychrome necking bands, flaring campaniform capitals, carved abacus blocks,
// and heavy stone roof beams.
func mclmBuildHypostyle(cfg mclmNormalizedOpts, rng *mclmRNG, stone, trim, floor, accent *mclmSubmesh) {
	H := cfg.columnHeight
	R := cfg.columnRadius
	N := cfg.count
	S := cfg.spacing
	segs := cfg.segments

	spanX := float64(N-1) * S
	floorH := mclmClamp(H*0.045, 0.12, 0.30)
	paveW := spanX + 4.2*R
	paveD := 4.4 * R

	// Monumental sandstone flagstone platform grounded at Y = 0.
	tilesX := N * 2
	tilesZ := 2
	tileW := paveW / float64(tilesX)
	tileD := paveD / float64(tilesZ)
	gap := mclmClamp(0.03*R, 0.008, 0.03)
	for ix := 0; ix < tilesX; ix++ {
		for iz := 0; iz < tilesZ; iz++ {
			tx := -0.5*paveW + (float64(ix)+0.5)*tileW
			tz := -0.5*paveD + (float64(iz)+0.5)*tileD
			mclmAddBox(floor, tx, 0.5*floorH, tz, tileW-gap, floorH, tileD-gap, 0)
		}
	}

	fluteAmp := 0.0
	if cfg.flutes > 0 {
		fluteAmp = 0.045 * R
	}

	baseH := 0.08 * H
	capH := 0.21 * H
	abacusH := 0.075 * H
	shaftBot := floorH + baseH
	shaftTop := floorH + H - capH - abacusH

	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		rScale := 1.0 + (rng.Float64()-0.5)*0.015
		rBase := R * 1.18 * rScale
		rNeck := rBase * 0.80

		// Wide beveled circular Egyptian column plinth.
		mclmAddLatheAt(trim, cx, 0, []mclmProfilePt{
			{y: floorH, r: rBase * 1.38},
			{y: floorH + baseH*0.62, r: rBase * 1.36},
			{y: shaftBot, r: rBase * 1.12},
		}, segs, 0, 0, true, true)

		// Monumental papyrus-bundle shaft with lower contraction and upward taper.
		shaftSteps := 8
		shaftProfile := make([]mclmProfilePt, 0, shaftSteps+1)
		for k := 0; k <= shaftSteps; k++ {
			t := float64(k) / float64(shaftSteps)
			y := shaftBot + (shaftTop-shaftBot)*t
			// Slight lower contraction at t=0, swelling at t=0.18, then stately taper.
			bulge := 0.08 * rBase * math.Sin(math.Pi*math.Pow(t, 0.65))
			r := rBase*(0.92*(1.0-t)) + rNeck*t + bulge
			shaftProfile = append(shaftProfile, mclmProfilePt{y: y, r: r, fluted: k > 0 && k < shaftSteps})
		}
		mclmAddLatheAt(stone, cx, 0, shaftProfile, segs, cfg.flutes, fluteAmp, true, true)

		// Five traditional carved/polychrome horizontal necking bands.
		bandZoneH := capH * 0.24
		bandH := bandZoneH / 5.0
		for b := 0; b < 5; b++ {
			by0 := shaftTop - bandZoneH*0.5 + float64(b)*bandH
			byMid := by0 + 0.5*bandH
			by1 := by0 + bandH
			mclmAddLatheAt(accent, cx, 0, []mclmProfilePt{
				{y: by0, r: rNeck * 0.99},
				{y: byMid, r: rNeck * 1.09},
				{y: by1, r: rNeck * 0.99},
			}, segs, 0, 0, false, false)
		}

		// Dramatic flaring open-papyrus campaniform bell capital.
		bellBot := shaftTop + bandZoneH*0.35
		bellTop := floorH + H - abacusH
		bellH := bellTop - bellBot
		bellProfile := []mclmProfilePt{
			{y: bellBot, r: rNeck * 1.02},
			{y: bellBot + bellH*0.25, r: rNeck * 1.16},
			{y: bellBot + bellH*0.52, r: rBase * 1.24},
			{y: bellBot + bellH*0.78, r: rBase * 1.52},
			{y: bellBot + bellH*0.92, r: rBase * 1.68},
			{y: bellTop, r: rBase * 1.62},
		}
		mclmAddLatheAt(trim, cx, 0, bellProfile, segs, 0, 0, true, true)

		// Carved square load-bearing abacus block atop the papyrus bell.
		abacusW := 1.85 * rBase
		mclmAddBox(trim, cx, bellTop+0.5*abacusH, 0, abacusW, abacusH, abacusW, 0)
	}

	// Heavy monolithic stone architrave beam & transverse hypostyle roof beams.
	entBot := floorH + H
	beamW := spanX + 2.8*R
	beamH := 0.16 * H
	beamD := 2.15 * R
	mclmAddBox(stone, 0, entBot+0.5*beamH, 0, beamW, beamH, beamD, 0)

	// Torus roll molding (accent) and Egyptian cavetto cornice slab (trim).
	torusY := entBot + beamH
	mclmAddBox(accent, 0, torusY+0.08*beamH, 0, beamW+0.12*R, 0.16*beamH, beamD+0.18*R, 0)
	mclmAddBox(trim, 0, torusY+0.34*beamH, 0, beamW+0.55*R, 0.36*beamH, beamD+0.65*R, 0)

	// Heavy transverse stone ceiling joists projecting in ±Z above each column.
	joistY := torusY + 0.52*beamH
	joistH := 0.34 * beamH
	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		mclmAddBox(trim, cx, joistY+0.5*joistH, 0, 1.55*R, joistH, 4.2*R, 0)
	}
}

// mclmBuildSciFi builds beveled armored concourse pillars with clamped gusset bases,
// illuminated vertical emissive light strips, overhead gantry I-beam, and deck plating.
func mclmBuildSciFi(cfg mclmNormalizedOpts, rng *mclmRNG, stone, trim, floor, accent *mclmSubmesh) {
	H := cfg.columnHeight
	R := cfg.columnRadius
	N := cfg.count
	S := cfg.spacing

	spanX := float64(N-1) * S
	deckH := mclmClamp(H*0.042, 0.10, 0.24)
	deckW := spanX + 3.8*R
	deckD := 4.0 * R

	// Armored concourse deck plating grounded at Y = 0.
	mclmAddBox(floor, 0, 0.5*deckH, 0, deckW, deckH, deckD, 0)
	// Raised beveled walkway plates & safety edge rails along ±Z.
	plateCount := N * 2
	plateW := (deckW - 0.4*R) / float64(plateCount)
	for p := 0; p < plateCount; p++ {
		px := -0.5*(deckW-0.4*R) + (float64(p)+0.5)*plateW
		mclmAddBox(floor, px, deckH+0.14*deckH, 0, plateW*0.92, 0.28*deckH, deckD*0.76, 0)
	}
	for _, sideZ := range []float64{-1.0, 1.0} {
		mclmAddBox(trim, 0, deckH+0.18*deckH, sideZ*0.46*deckD, deckW, 0.36*deckH, 0.26*R, 0)
	}

	deckTop := deckH * 1.28
	baseH := 0.12 * H
	capH := 0.12 * H
	shaftBot := deckTop + baseH
	shaftTop := deckTop + H - capH
	shaftH := shaftTop - shaftBot

	for i := 0; i < N; i++ {
		cx := mclmColumnX(i, N, S)
		_ = rng.Float64() // consume deterministically per pillar

		// Clamped beveled octagonal base pedestal.
		mclmAddCylinderOriented(trim,
			mclmVec3{cx, deckTop, 0},
			mclmVec3{cx, deckTop + baseH*0.65, 0},
			1.58*R, 1.38*R, 8, math.Pi/8.0, 0, 0, true, true, true)
		mclmAddCylinderOriented(trim,
			mclmVec3{cx, deckTop + baseH*0.65, 0},
			mclmVec3{cx, shaftBot, 0},
			1.34*R, 1.18*R, 8, math.Pi/8.0, 0, 0, true, false, true)

		// Four structural gusset fins bolting the pillar to the deck.
		for _, ang := range []float64{0, 0.5 * math.Pi, math.Pi, 1.5 * math.Pi} {
			gx := cx + math.Cos(ang)*1.25*R
			gz := math.Sin(ang) * 1.25 * R
			mclmAddBox(trim, gx, deckTop+0.48*baseH, gz, 0.72*R, 0.92*baseH, 0.24*R, -ang)
		}

		// Beveled armored octagonal core shaft.
		mclmAddCylinderOriented(stone,
			mclmVec3{cx, shaftBot, 0},
			mclmVec3{cx, shaftTop, 0},
			1.08*R, 1.02*R, 8, math.Pi/8.0, 0, 0, true, true, true)

		// Heavy armored side ribs along ±X.
		for _, sideX := range []float64{-1.0, 1.0} {
			mclmAddBox(trim, cx+sideX*0.92*R, shaftBot+0.5*shaftH, 0, 0.34*R, shaftH*0.96, 0.76*R, 0)
		}

		// Two horizontal armored bulkhead collar rings along shaft.
		for _, frac := range []float64{0.33, 0.67} {
			ry := shaftBot + shaftH*frac
			mclmAddCylinderOriented(trim,
				mclmVec3{cx, ry - 0.03*H, 0},
				mclmVec3{cx, ry + 0.03*H, 0},
				1.18*R, 1.18*R, 8, math.Pi/8.0, 0, 0, true, true, true)
		}

		// Illuminated vertical emissive light strips on front (+Z) and back (-Z) faces.
		for _, sideZ := range []float64{-1.0, 1.0} {
			mclmAddBox(accent, cx, shaftBot+0.5*shaftH, sideZ*1.02*R, 0.24*R, shaftH*0.86, 0.10*R, 0)
		}

		// Armored splayed capital cradle supporting the overhead gantry.
		mclmAddCylinderOriented(trim,
			mclmVec3{cx, shaftTop, 0},
			mclmVec3{cx, shaftTop + capH*0.60, 0},
			1.08*R, 1.46*R, 8, math.Pi/8.0, 0, 0, true, true, true)
		mclmAddBox(trim, cx, deckTop+H-0.20*capH, 0, 2.55*R, 0.40*capH, 2.35*R, 0)
	}

	// Overhead armored gantry beam (twin flanges + recessed web + diagonal truss struts + underside light strip).
	gantryBot := deckTop + H
	gantryW := spanX + 3.2*R
	gantryH := 0.17 * H
	flangeH := gantryH * 0.22
	gantryD := 2.15 * R

	// Lower and upper gantry flanges.
	mclmAddBox(trim, 0, gantryBot+0.5*flangeH, 0, gantryW, flangeH, gantryD, 0)
	mclmAddBox(trim, 0, gantryBot+gantryH-0.5*flangeH, 0, gantryW+0.28*R, flangeH, gantryD*1.12, 0)
	// Central armored web.
	mclmAddBox(stone, 0, gantryBot+0.5*gantryH, 0, gantryW-0.12*R, gantryH-2*flangeH, gantryD*0.58, 0)

	// Diagonal truss struts in each bay along front and back of the gantry web.
	webBot := gantryBot + flangeH
	webTop := gantryBot + gantryH - flangeH
	for i := 0; i < N-1; i++ {
		x0 := mclmColumnX(i, N, S)
		x1 := mclmColumnX(i+1, N, S)
		midX := 0.5 * (x0 + x1)
		for _, sideZ := range []float64{-1.0, 1.0} {
			zPos := sideZ * 0.42 * gantryD
			mclmAddCylinderOriented(trim,
				mclmVec3{x0 + 0.4*R, webBot, zPos},
				mclmVec3{midX, webTop, zPos},
				0.10*R, 0.10*R, 6, 0, 0, 0, true, true, true)
			mclmAddCylinderOriented(trim,
				mclmVec3{midX, webTop, zPos},
				mclmVec3{x1 - 0.4*R, webBot, zPos},
				0.10*R, 0.10*R, 6, 0, 0, 0, true, true, true)
		}
	}

	// Continuous glowing emissive guide-light strip along the gantry face and underside.
	for _, sideZ := range []float64{-1.0, 1.0} {
		mclmAddBox(accent, 0, gantryBot+0.5*flangeH, sideZ*(0.5*gantryD+0.04*R), gantryW*0.94, flangeH*0.42, 0.08*R, 0)
	}
	mclmAddBox(accent, 0, gantryBot-0.04*R, 0, gantryW*0.92, 0.08*R, 0.24*R, 0)
}

func mclmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mclmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mclmRNG struct {
	state uint64
}

func mclmNewRNG(seed int64) *mclmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclmRNG{state: s}
}

func (r *mclmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mclmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclmCleanZero(v[0]), mclmCleanZero(v[1]), mclmCleanZero(v[2])}
}

func mclmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mclmParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mclmSRGBToLinear(float64(r) / 255.0),
		mclmSRGBToLinear(float64(g) / 255.0),
		mclmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mclmSRGBToLinear(c float64) float64 {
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

func mclmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcolumns-*.tmp")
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
