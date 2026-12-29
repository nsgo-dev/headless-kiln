package authormeshuvcopy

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
	mufoDefaultPreset      = "saucer"
	mufoDefaultRadius      = 3.2
	mufoDefaultHeight      = 1.35
	mufoDefaultDomeRadius  = 1.25
	mufoDefaultLightsCount = 12
	mufoDefaultBeamHeight  = 4.5
	mufoDefaultLegCount    = 3
	mufoDefaultSegments    = 32
	mufoDefaultSeed        = int64(1)
	mufoDefaultHullColor   = "#b6c0cc"
	mufoDefaultDomeColor   = "#3a6b8c"
	mufoDefaultGlowColor   = "#48ff9c"
	mufoDefaultAccentColor = "#2d333d"

	mufoMinLights   = 0
	mufoMaxLights   = 64
	mufoMinLegs     = 2
	mufoMaxLegs     = 8
	mufoMinSegments = 8
	mufoMaxSegments = 64
)

// MeshUFOOptions configures BuildMeshUFO and WriteMeshUFOGLB.
type MeshUFOOptions struct {
	Preset      string
	Radius      float64
	Height      float64
	DomeRadius  float64
	LightsCount int
	BeamHeight  float64
	LegCount    int
	Segments    int
	Seed        int64
	HullColor   string
	DomeColor   string
	GlowColor   string
	AccentColor string
}

// DefaultMeshUFOOptions returns the default procedural UFO / alien spacecraft generator options.
func DefaultMeshUFOOptions() MeshUFOOptions {
	return MeshUFOOptions{
		Preset:      mufoDefaultPreset,
		Radius:      mufoDefaultRadius,
		Height:      mufoDefaultHeight,
		DomeRadius:  mufoDefaultDomeRadius,
		LightsCount: mufoDefaultLightsCount,
		BeamHeight:  mufoDefaultBeamHeight,
		LegCount:    mufoDefaultLegCount,
		Segments:    mufoDefaultSegments,
		Seed:        mufoDefaultSeed,
		HullColor:   mufoDefaultHullColor,
		DomeColor:   mufoDefaultDomeColor,
		GlowColor:   mufoDefaultGlowColor,
		AccentColor: mufoDefaultAccentColor,
	}
}

// MeshUFOReport summarizes a BuildMeshUFO or WriteMeshUFOGLB run.
type MeshUFOReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Radius      float64    `json:"radius"`
	Height      float64    `json:"height"`
	DomeRadius  float64    `json:"domeRadius"`
	LightsCount int        `json:"lightsCount"`
	BeamHeight  float64    `json:"beamHeight"`
	LegCount    int        `json:"legCount"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mufoNormalizedOpts struct {
	preset      string
	radius      float64
	height      float64
	domeRadius  float64
	lightsCount int
	beamHeight  float64
	legCount    int
	segments    int
	seed        int64
	hullColor   [3]float64
	domeColor   [3]float64
	glowColor   [3]float64
	accentColor [3]float64
}

func mufoNormalizeOptions(opts MeshUFOOptions) (mufoNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mufoDefaultPreset
	}
	switch preset {
	case "saucer", "scout", "abductor", "tripod", "mothership":
	default:
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: unsupported preset %q (want saucer, scout, abductor, tripod, or mothership)", opts.Preset)
	}

	if !mufoIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mufoIsFinite(opts.Height) || opts.Height <= 0 {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: height must be finite and > 0, got %v", opts.Height)
	}
	if !mufoIsFinite(opts.DomeRadius) || opts.DomeRadius <= 0 {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: dome-radius must be finite and > 0, got %v", opts.DomeRadius)
	}
	if opts.LightsCount < mufoMinLights || opts.LightsCount > mufoMaxLights {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: lights-count must be in [%d, %d], got %d", mufoMinLights, mufoMaxLights, opts.LightsCount)
	}
	if !mufoIsFinite(opts.BeamHeight) || opts.BeamHeight < 0 {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: beam-height must be finite and >= 0, got %v", opts.BeamHeight)
	}
	if opts.LegCount < mufoMinLegs || opts.LegCount > mufoMaxLegs {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: leg-count must be in [%d, %d], got %d", mufoMinLegs, mufoMaxLegs, opts.LegCount)
	}
	if opts.Segments < mufoMinSegments || opts.Segments > mufoMaxSegments {
		return mufoNormalizedOpts{}, fmt.Errorf("gen mesh ufo: segments must be in [%d, %d], got %d", mufoMinSegments, mufoMaxSegments, opts.Segments)
	}

	rawHull := strings.TrimSpace(opts.HullColor)
	if rawHull == "" {
		rawHull = mufoDefaultHullColor
	}
	hullColor, err := mufoParseHexRGBLinear(rawHull)
	if err != nil {
		return mufoNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	rawDome := strings.TrimSpace(opts.DomeColor)
	if rawDome == "" {
		rawDome = mufoDefaultDomeColor
	}
	domeColor, err := mufoParseHexRGBLinear(rawDome)
	if err != nil {
		return mufoNormalizedOpts{}, diag.Usagef("-dome-color: %v", err)
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = mufoDefaultGlowColor
	}
	glowColor, err := mufoParseHexRGBLinear(rawGlow)
	if err != nil {
		return mufoNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = mufoDefaultAccentColor
	}
	accentColor, err := mufoParseHexRGBLinear(rawAccent)
	if err != nil {
		return mufoNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mufoNormalizedOpts{
		preset:      preset,
		radius:      opts.Radius,
		height:      opts.Height,
		domeRadius:  opts.DomeRadius,
		lightsCount: opts.LightsCount,
		beamHeight:  opts.BeamHeight,
		legCount:    opts.LegCount,
		segments:    opts.Segments,
		seed:        opts.Seed,
		hullColor:   hullColor,
		domeColor:   domeColor,
		glowColor:   glowColor,
		accentColor: accentColor,
	}, nil
}

// BuildMeshUFO constructs a deterministic procedural flying saucer, alien scout craft,
// abduction disk, tripod walker pod, or retro sci-fi mothership model.
func BuildMeshUFO(opts MeshUFOOptions) (*scenemodel.Built, MeshUFOReport, error) {
	cfg, err := mufoNormalizeOptions(opts)
	if err != nil {
		return nil, MeshUFOReport{}, err
	}

	hull := &mufoSubmesh{}
	dome := &mufoSubmesh{}
	accent := &mufoSubmesh{}
	glow := &mufoSubmesh{}
	beam := &mufoSubmesh{}
	rng := mufoNewRNG(cfg.seed)

	switch cfg.preset {
	case "saucer":
		mufoBuildSaucer(cfg, rng, hull, dome, accent, glow)
	case "scout":
		mufoBuildScout(cfg, rng, hull, dome, accent, glow)
	case "abductor":
		mufoBuildAbductor(cfg, rng, hull, dome, accent, glow, beam)
	case "tripod":
		mufoBuildTripod(cfg, rng, hull, dome, accent, glow)
	case "mothership":
		mufoBuildMothership(cfg, rng, hull, dome, accent, glow)
	}

	hullMetal := float32(0.86)
	hullRough := float32(0.28)
	if cfg.preset == "scout" {
		hullMetal = 0.78
		hullRough = 0.34
	} else if cfg.preset == "mothership" {
		hullMetal = 0.82
		hullRough = 0.32
	}

	hullMat := scenemodel.Material{
		Name:        "ufo_hull",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.hullColor[0]),
			Y: float32(cfg.hullColor[1]),
			Z: float32(cfg.hullColor[2]),
			W: 1.0,
		},
		Roughness: hullRough,
		Metallic:  hullMetal,
	}
	domeMat := scenemodel.Material{
		Name: "ufo_dome",
		BaseColor: math3d.Vec4{
			X: float32(cfg.domeColor[0]),
			Y: float32(cfg.domeColor[1]),
			Z: float32(cfg.domeColor[2]),
			W: 0.82,
		},
		Roughness: 0.08,
		Metallic:  0.12,
		AlphaMode: render3d.AlphaBlend,
	}
	accentMat := scenemodel.Material{
		Name: "ufo_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: 0.44,
		Metallic:  0.66,
	}
	glowMat := scenemodel.Material{
		Name: "ufo_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0] * 2.2),
			Y: float32(cfg.glowColor[1] * 2.2),
			Z: float32(cfg.glowColor[2] * 2.2),
		},
		Roughness: 0.16,
		Metallic:  0.05,
	}
	beamMat := scenemodel.Material{
		Name: "ufo_beam",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 0.34,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0] * 1.6),
			Y: float32(cfg.glowColor[1] * 1.6),
			Z: float32(cfg.glowColor[2] * 1.6),
		},
		Roughness:   0.15,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	type mufoPartSpec struct {
		mesh *mufoSubmesh
		mat  scenemodel.Material
	}
	specs := []mufoPartSpec{
		{hull, hullMat},
		{dome, domeMat},
		{accent, accentMat},
		{glow, glowMat},
		{beam, beamMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ufo")
	if err := root.AddChild(node); err != nil {
		return nil, MeshUFOReport{}, fmt.Errorf("gen mesh ufo: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ufo": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ufo",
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

	rep := MeshUFOReport{
		Preset:      cfg.preset,
		Radius:      cfg.radius,
		Height:      cfg.height,
		DomeRadius:  cfg.domeRadius,
		LightsCount: cfg.lightsCount,
		BeamHeight:  cfg.beamHeight,
		LegCount:    cfg.legCount,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mufoCleanVec3(bMin),
		BoundsMax:   mufoCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshUFOGLB generates a procedural UFO / alien spacecraft GLB and writes it atomically to outPath.
func WriteMeshUFOGLB(outPath string, opts MeshUFOOptions) (MeshUFOReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshUFOReport{}, errors.New("gen mesh ufo: output path is required")
	}

	built, rep, err := BuildMeshUFO(opts)
	if err != nil {
		return MeshUFOReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshUFOReport{}, fmt.Errorf("gen mesh ufo: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUFOReport{}, fmt.Errorf("gen mesh ufo: mkdir: %w", err)
	}
	if err := mufoWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshUFOReport{}, fmt.Errorf("gen mesh ufo: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mufoSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mufoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mufoSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mufoNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mufoSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mufoSubmesh) AddFlatQuad(a, b, c, d mufoVec3) {
	nx, ny, nz := mufoTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mufoVec3 struct {
	x, y, z float64
}

func mufoAdd(a, b mufoVec3) mufoVec3 { return mufoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mufoSub(a, b mufoVec3) mufoVec3 { return mufoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mufoScale(a mufoVec3, s float64) mufoVec3 { return mufoVec3{a.x * s, a.y * s, a.z * s} }

func mufoCross(a, b mufoVec3) mufoVec3 {
	return mufoVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mufoUnit(a mufoVec3) mufoVec3 {
	nx, ny, nz := mufoNormalize3(a.x, a.y, a.z)
	return mufoVec3{nx, ny, nz}
}

func mufoOrthoBasis(axis mufoVec3) (mufoVec3, mufoVec3, mufoVec3) {
	w := mufoUnit(axis)
	ref := mufoVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mufoVec3{1, 0, 0}
	}
	u := mufoUnit(mufoCross(ref, w))
	v := mufoUnit(mufoCross(w, u))
	return u, v, w
}

type mufoProfilePt struct {
	y float64
	r float64
}

// mufoAddLathe revolves a vertical profile around the Y axis with outward normals and UVs.
func mufoAddLathe(m *mufoSubmesh, pts []mufoProfilePt, segments int, capBottom, capTop bool) {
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

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1

			va := m.AddVertex(p0.r*c0, p0.y, p0.r*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(p0.r*c1, p0.y, p0.r*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(p1.r*c1, p1.y, p1.r*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(p1.r*c0, p1.y, p1.r*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		r0 := pts[0].r
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r0*c, y0, r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		r1 := last.r
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r1*c, y1, r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mufoAddDome builds a smooth elliptical upper dome centered at (0, baseY, 0).
func mufoAddDome(m *mufoSubmesh, baseY, radX, radY, radZ float64, stacks, slices int) {
	if stacks < 3 || slices < 6 || radX <= 0 || radY <= 0 || radZ <= 0 {
		return
	}
	for i := 0; i < stacks; i++ {
		phi0 := 0.5 * math.Pi * float64(i) / float64(stacks)
		phi1 := 0.5 * math.Pi * float64(i+1) / float64(stacks)
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)

		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < slices; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(slices)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(slices)
			u0 := float64(s) / float64(slices)
			u1 := float64(s+1) / float64(slices)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			pt := func(cp, sp, ct, st float64) (float64, float64, float64, float64, float64, float64) {
				px := radX * cp * ct
				py := baseY + radY*sp
				pz := radZ * cp * st
				nx := (cp * ct) / radX
				ny := sp / radY
				nz := (cp * st) / radZ
				return px, py, pz, nx, ny, nz
			}

			ax, ay, az, anx, any_, anz := pt(cp0, sp0, c0, s0)
			bx, by, bz, bnx, bny, bnz := pt(cp0, sp0, c1, s1)
			cx, cy, cz, cnx, cny, cnz := pt(cp1, sp1, c1, s1)
			dx, dy, dz, dnx, dny, dnz := pt(cp1, sp1, c0, s0)

			va := m.AddVertex(ax, ay, az, anx, any_, anz, u0, v0)
			vb := m.AddVertex(bx, by, bz, bnx, bny, bnz, u1, v0)
			vc := m.AddVertex(cx, cy, cz, cnx, cny, cnz, u1, v1)
			vd := m.AddVertex(dx, dy, dz, dnx, dny, dnz, u0, v1)

			m.AddTri(va, vd, vc)
			if i < stacks-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mufoAddSphere builds a closed UV ellipsoid centered at center with semi-axes (rx, ry, rz).
func mufoAddSphere(m *mufoSubmesh, center mufoVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 || slices < 6 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	for i := 0; i < stacks; i++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(i)/float64(stacks)
		phi1 := -0.5*math.Pi + math.Pi*float64(i+1)/float64(stacks)
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)

		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < slices; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(slices)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(slices)
			u0 := float64(s) / float64(slices)
			u1 := float64(s+1) / float64(slices)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			pt := func(cp, sp, ct, st float64) (float64, float64, float64, float64, float64, float64) {
				px := center.x + rx*cp*ct
				py := center.y + ry*sp
				pz := center.z + rz*cp*st
				nx := (cp * ct) / rx
				ny := sp / ry
				nz := (cp * st) / rz
				return px, py, pz, nx, ny, nz
			}

			ax, ay, az, anx, any_, anz := pt(cp0, sp0, c0, s0)
			bx, by, bz, bnx, bny, bnz := pt(cp0, sp0, c1, s1)
			cx, cy, cz, cnx, cny, cnz := pt(cp1, sp1, c1, s1)
			dx, dy, dz, dnx, dny, dnz := pt(cp1, sp1, c0, s0)

			va := m.AddVertex(ax, ay, az, anx, any_, anz, u0, v0)
			vb := m.AddVertex(bx, by, bz, bnx, bny, bnz, u1, v0)
			vc := m.AddVertex(cx, cy, cz, cnx, cny, cnz, u1, v1)
			vd := m.AddVertex(dx, dy, dz, dnx, dny, dnz, u0, v1)

			if i > 0 {
				m.AddTri(va, vd, vc)
			}
			if i < stacks-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mufoAddCylinderOriented builds an oriented frustum or prism from p0 to p1.
func mufoAddCylinderOriented(m *mufoSubmesh, p0, p1 mufoVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mufoSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mufoOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mufoVec3, rad, angle float64) mufoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mufoAdd(base, mufoAdd(mufoScale(uAxis, rad*c), mufoScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mufoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mufoAdd(mufoScale(uAxis, c), mufoScale(vAxis, s))
		return mufoUnit(mufoAdd(mufoScale(radDir, nr), mufoScale(wAxis, nw)))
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
		nStart := mufoScale(wAxis, -1)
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

// mufoAddTorus builds a horizontal closed torus ring centered at (0, cy, 0).
func mufoAddTorus(m *mufoSubmesh, cy, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			r0 := majorR + minorR*cb0
			r1 := majorR + minorR*cb1
			y0 := cy + minorR*sb0
			y1 := cy + minorR*sb1

			va := m.AddVertex(r0*ca0, y0, r0*sa0, cb0*ca0, sb0, cb0*sa0, u0, v0)
			vb := m.AddVertex(r0*ca1, y0, r0*sa1, cb0*ca1, sb0, cb0*sa1, u1, v0)
			vc := m.AddVertex(r1*ca1, y1, r1*sa1, cb1*ca1, sb1, cb1*sa1, u1, v1)
			vd := m.AddVertex(r1*ca0, y1, r1*sa0, cb1*ca0, sb1, cb1*sa0, u0, v1)

			m.AddTri(va, vd, vc)
			m.AddTri(va, vc, vb)
		}
	}
}

// mufoAddOrientedBox builds an oriented rectangular box centered at center along axes (u, v, w) with half-extents (hx, hy, hz).
func mufoAddOrientedBox(m *mufoSubmesh, center, uAxis, vAxis, wAxis mufoVec3, hx, hy, hz float64) {
	u := mufoUnit(uAxis)
	v := mufoUnit(vAxis)
	w := mufoUnit(wAxis)

	corner := func(sx, sy, sz float64) mufoVec3 {
		return mufoAdd(center,
			mufoAdd(mufoScale(u, sx*hx),
				mufoAdd(mufoScale(v, sy*hy), mufoScale(w, sz*hz))))
	}

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p110 := corner(1, 1, -1)
	p010 := corner(-1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p111 := corner(1, 1, 1)
	p011 := corner(-1, 1, 1)

	m.AddFlatQuad(p001, p101, p111, p011) // +w
	m.AddFlatQuad(p100, p000, p010, p110) // -w
	m.AddFlatQuad(p101, p100, p110, p111) // +u
	m.AddFlatQuad(p000, p001, p011, p010) // -u
	m.AddFlatQuad(p011, p111, p110, p010) // +v
	m.AddFlatQuad(p000, p100, p101, p001) // -v
}

// mufoAddRimLights places glowing viewport lights with recessed dark bezels around a horizontal ring.
func mufoAddRimLights(accent, glow *mufoSubmesh, ringR, y, bezelR, lensR float64, count int, angleOffset float64) {
	if count <= 0 || bezelR <= 0 || lensR <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		a := angleOffset + 2.0*math.Pi*float64(i)/float64(count)
		ca, sa := math.Cos(a), math.Sin(a)
		dir := mufoVec3{ca, 0, sa}
		p0 := mufoVec3{(ringR - bezelR*0.4) * ca, y, (ringR - bezelR*0.4) * sa}
		p1 := mufoAdd(p0, mufoScale(dir, bezelR*0.85))
		mufoAddCylinderOriented(accent, p0, p1, bezelR*1.12, bezelR*0.95, 10, 0, false, false, true)
		lensCenter := mufoAdd(p1, mufoScale(dir, lensR*0.18))
		mufoAddSphere(glow, lensCenter, lensR, lensR*0.72, lensR, 6, 10)
	}
}

// mufoEffectiveDomeR clamps domeRadius cleanly inside the hull radius.
func mufoEffectiveDomeR(cfg mufoNormalizedOpts, maxFrac float64) float64 {
	r := cfg.domeRadius
	if maxR := cfg.radius * maxFrac; r > maxR {
		r = maxR
	}
	if minR := cfg.radius * 0.18; r < minR {
		r = minR
	}
	return r
}

// mufoBuildSaucer constructs a classic lenticular metallic flying saucer with upper glass cupola dome,
// rim viewport lights, recessed equatorial trim, and lower spherical landing pods.
func mufoBuildSaucer(cfg mufoNormalizedOpts, rng *mufoRNG, hull, dome, accent, glow *mufoSubmesh) {
	R := cfg.radius
	H := cfg.height
	domeR := mufoEffectiveDomeR(cfg, 0.56)
	segs := cfg.segments

	phaseJitter := rng.Float64() * 2.0 * math.Pi
	diskY := 0.44 * H
	diskHalfH := 0.27 * H
	domeBaseY := diskY + diskHalfH*0.86
	domeH := 0.42 * H

	// Lenticular saucer hull profile.
	hullProfile := []mufoProfilePt{
		{y: diskY - diskHalfH*0.98, r: 0.22 * R},
		{y: diskY - diskHalfH*0.92, r: 0.44 * R},
		{y: diskY - diskHalfH*0.76, r: 0.68 * R},
		{y: diskY - diskHalfH*0.48, r: 0.88 * R},
		{y: diskY - diskHalfH*0.16, r: 0.99 * R},
		{y: diskY, r: R},
		{y: diskY + diskHalfH*0.16, r: 0.99 * R},
		{y: diskY + diskHalfH*0.46, r: 0.86 * R},
		{y: diskY + diskHalfH*0.74, r: 0.66 * R},
		{y: domeBaseY, r: domeR * 1.12},
		{y: domeBaseY + 0.04*H, r: domeR * 1.02},
	}
	mufoAddLathe(hull, hullProfile, segs, true, true)

	// Recessed equatorial dark trim ring + dome collar bezel.
	mufoAddTorus(accent, diskY, R*0.985, 0.032*H, segs, 8)
	mufoAddTorus(accent, domeBaseY+0.02*H, domeR*1.03, 0.045*H, segs, 8)

	// Upper glossy cupola dome.
	mufoAddDome(dome, domeBaseY+0.02*H, domeR, domeH, domeR, 10, segs)

	// Top metallic sensor finial on cupola apex.
	apexY := domeBaseY + 0.02*H + domeH
	mufoAddCylinderOriented(accent,
		mufoVec3{0, apexY - 0.02*H, 0},
		mufoVec3{0, apexY + 0.05*H, 0},
		domeR*0.11, domeR*0.06, 12, 0, false, false, true)
	mufoAddSphere(glow, mufoVec3{0, apexY + 0.075*H, 0}, domeR*0.055, domeR*0.055, domeR*0.055, 6, 10)

	// Radial upper-deck structural ribs.
	ribCount := 6
	for i := 0; i < ribCount; i++ {
		a := phaseJitter + 2.0*math.Pi*float64(i)/float64(ribCount)
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := mufoVec3{domeR * 1.06 * ca, domeBaseY, domeR * 1.06 * sa}
		p1 := mufoVec3{0.84 * R * ca, diskY + diskHalfH*0.45, 0.84 * R * sa}
		mufoAddCylinderOriented(accent, p0, p1, 0.025*H, 0.018*H, 6, 0, true, true, true)
	}

	// Rim viewport lights.
	mufoAddRimLights(accent, glow, R*0.96, diskY+0.04*H, 0.048*H, 0.036*H, cfg.lightsCount, phaseJitter)

	// Underside glowing propulsion emitter disk.
	bellyY := diskY - diskHalfH*0.98
	mufoAddCylinderOriented(accent,
		mufoVec3{0, bellyY - 0.03*H, 0},
		mufoVec3{0, bellyY + 0.01*H, 0},
		0.25*R, 0.27*R, segs, 0, false, true, false)
	mufoAddCylinderOriented(glow,
		mufoVec3{0, bellyY - 0.05*H, 0},
		mufoVec3{0, bellyY - 0.025*H, 0},
		0.18*R, 0.20*R, segs, 0, false, true, false)

	// Lower spherical landing pods on angled struts.
	podR := math.Min(0.11*R, 0.14*H)
	podRingR := 0.56 * R
	podCenterY := podR
	for i := 0; i < cfg.legCount; i++ {
		a := phaseJitter + 2.0*math.Pi*float64(i)/float64(cfg.legCount)
		ca, sa := math.Cos(a), math.Sin(a)
		anchor := mufoVec3{0.46 * R * ca, diskY - diskHalfH*0.72, 0.46 * R * sa}
		podCenter := mufoVec3{podRingR * ca, podCenterY, podRingR * sa}
		mufoAddCylinderOriented(accent, anchor, podCenter, podR*0.36, podR*0.28, 8, 0, false, true, true)
		mufoAddSphere(hull, podCenter, podR, podR*0.88, podR, 8, 12)
		mufoAddTorus(accent, podCenter.y+podR*0.25, podR*0.86, podR*0.14, 12, 6)
	}
}

// mufoBuildScout constructs a sleek angular stealth alien delta/disk craft with chined faceted hull,
// low-profile angular canopy, recessed engine vents, and swept fins.
func mufoBuildScout(cfg mufoNormalizedOpts, rng *mufoRNG, hull, dome, accent, glow *mufoSubmesh) {
	R := cfg.radius
	H := cfg.height
	domeR := mufoEffectiveDomeR(cfg, 0.44)
	facetSegs := 8
	if cfg.segments >= 24 {
		facetSegs = 10
	}
	_ = rng.Float64()

	midY := 0.36 * H
	topY := 0.72 * H
	botY := 0.08 * H

	// Faceted stealth disk core (chined upper/lower hull).
	hullProfile := []mufoProfilePt{
		{y: botY, r: 0.24 * R},
		{y: botY + 0.08*H, r: 0.62 * R},
		{y: midY - 0.06*H, r: 0.96 * R},
		{y: midY, r: R},
		{y: midY + 0.08*H, r: 0.92 * R},
		{y: topY - 0.06*H, r: 0.54 * R},
		{y: topY, r: 0.36 * R},
	}
	mufoAddLathe(hull, hullProfile, facetSegs, true, true)

	// Forward delta prow (+Z) and twin swept side wing extensions (+X / -X).
	for _, sign := range []float64{-1, 1} {
		wingCenter := mufoVec3{sign * 0.72 * R, midY + 0.02*H, -0.14 * R}
		uAx := mufoUnit(mufoVec3{sign * 0.92, -0.06, -0.38})
		vAx := mufoVec3{0, 1, 0}
		wAx := mufoCross(uAx, vAx)
		mufoAddOrientedBox(hull, wingCenter, uAx, vAx, wAx, 0.44*R, 0.065*H, 0.26*R)

		// Swept dorsal stabilizer fin on each wing.
		finCenter := mufoVec3{sign * 0.88 * R, midY + 0.24*H, -0.26 * R}
		finU := mufoUnit(mufoVec3{sign * 0.38, 0.90, -0.22})
		finW := mufoUnit(mufoVec3{-sign * 0.20, 0.15, 0.96})
		finV := mufoCross(finW, finU)
		mufoAddOrientedBox(hull, finCenter, finU, finV, finW, 0.24*H, 0.025*R, 0.22*R)
		// Dark leading-edge trim along fin.
		edgeCenter := mufoAdd(finCenter, mufoScale(finW, 0.21*R))
		mufoAddOrientedBox(accent, edgeCenter, finU, finV, finW, 0.23*H, 0.03*R, 0.025*R)
	}

	// Forward stealth nose cone (+Z).
	mufoAddCylinderOriented(hull,
		mufoVec3{0, midY, 0.58 * R},
		mufoVec3{0, midY - 0.02*H, 1.24 * R},
		0.34*R, 0.04*R, 6, math.Pi/6.0, true, false, true)

	// Low-profile elongated tinted cockpit canopy.
	canopyBaseY := topY - 0.05*H
	mufoAddDome(dome, canopyBaseY, domeR*0.72, 0.32*H, domeR*1.12, 8, 12)
	mufoAddTorus(accent, canopyBaseY+0.01*H, domeR*0.76, 0.032*H, 12, 6)

	// Recessed rear plasma engine vents (-Z).
	ventCount := 3
	for i := 0; i < ventCount; i++ {
		offset := (float64(i) - 1.0) * 0.28 * R
		housingP0 := mufoVec3{offset, midY, -0.68 * R}
		housingP1 := mufoVec3{offset, midY, -0.98 * R}
		mufoAddCylinderOriented(accent, housingP0, housingP1, 0.11*R, 0.095*R, 6, 0, true, false, true)
		glowP0 := mufoVec3{offset, midY, -0.95 * R}
		glowP1 := mufoVec3{offset, midY, -1.01 * R}
		mufoAddCylinderOriented(glow, glowP0, glowP1, 0.072*R, 0.068*R, 6, 0, true, false, true)
	}

	// Perimeter stealth nav lights.
	mufoAddRimLights(accent, glow, R*0.95, midY+0.02*H, 0.036*H, 0.028*H, cfg.lightsCount, math.Pi/float64(facetSegs))

	// Compact ventral landing skids grounded at Y = 0.
	for i := 0; i < cfg.legCount; i++ {
		a := 2.0*math.Pi*float64(i)/float64(cfg.legCount) + math.Pi/float64(cfg.legCount)
		ca, sa := math.Cos(a), math.Sin(a)
		pTop := mufoVec3{0.42 * R * ca, botY + 0.04*H, 0.42 * R * sa}
		pBot := mufoVec3{0.48 * R * ca, 0.03 * H, 0.48 * R * sa}
		mufoAddCylinderOriented(accent, pTop, pBot, 0.04*H, 0.032*H, 6, 0, true, false, true)
		mufoAddOrientedBox(accent, mufoVec3{pBot.x, 0.02 * H, pBot.z},
			mufoVec3{ca, 0, sa}, mufoVec3{0, 1, 0}, mufoVec3{-sa, 0, ca},
			0.12*R, 0.02*H, 0.045*R)
	}
}

// mufoBuildAbductor constructs a wide saucer with a flared underside tractor-beam emitter ring,
// translucent emissive volumetric beam cone, and perimeter beacon ring.
func mufoBuildAbductor(cfg mufoNormalizedOpts, rng *mufoRNG, hull, dome, accent, glow, beam *mufoSubmesh) {
	R := cfg.radius
	H := cfg.height
	domeR := mufoEffectiveDomeR(cfg, 0.50)
	segs := cfg.segments
	phase := rng.Float64() * 2.0 * math.Pi

	// Craft body sits at Y = beamHeight so the beam cone reaches Y = 0.
	baseOffsetY := cfg.beamHeight
	emitterY := baseOffsetY
	diskY := baseOffsetY + 0.46*H
	domeBaseY := baseOffsetY + 0.72*H
	domeH := 0.28 * H

	// Wide saucer hull profile with flared underside emitter neck.
	hullProfile := []mufoProfilePt{
		{y: emitterY + 0.08*H, r: 0.34 * R},
		{y: emitterY + 0.16*H, r: 0.46 * R},
		{y: diskY - 0.24*H, r: 0.78 * R},
		{y: diskY - 0.10*H, r: 0.98 * R},
		{y: diskY, r: R},
		{y: diskY + 0.10*H, r: 0.96 * R},
		{y: diskY + 0.22*H, r: 0.76 * R},
		{y: domeBaseY, r: domeR * 1.14},
		{y: domeBaseY + 0.03*H, r: domeR * 1.02},
	}
	mufoAddLathe(hull, hullProfile, segs, false, true)

	// Upper armored glass cupola & crown ring.
	mufoAddDome(dome, domeBaseY+0.02*H, domeR, domeH, domeR, 10, segs)
	mufoAddTorus(accent, domeBaseY+0.02*H, domeR*1.04, 0.04*H, segs, 8)
	mufoAddTorus(accent, diskY, R*0.99, 0.038*H, segs, 8)

	// Flared underside tractor-beam emitter ring + focusing coils.
	emitterProfile := []mufoProfilePt{
		{y: emitterY, r: 0.38 * R},
		{y: emitterY + 0.04*H, r: 0.40 * R},
		{y: emitterY + 0.09*H, r: 0.35 * R},
	}
	mufoAddLathe(accent, emitterProfile, segs, false, false)
	mufoAddTorus(accent, emitterY+0.02*H, 0.38*R, 0.032*H, segs, 8)
	mufoAddTorus(hull, emitterY+0.07*H, 0.34*R, 0.024*H, segs, 8)

	// Glowing emitter core lens inside the underside ring.
	mufoAddCylinderOriented(glow,
		mufoVec3{0, emitterY + 0.01*H, 0},
		mufoVec3{0, emitterY + 0.06*H, 0},
		0.29*R, 0.26*R, segs, 0, false, true, false)

	// Translucent emissive volumetric tractor-beam cone (outer shroud + inner energy core).
	if cfg.beamHeight > 1e-4 {
		outerBeam := []mufoProfilePt{
			{y: 0, r: 0.68 * R},
			{y: 0.5 * cfg.beamHeight, r: 0.49 * R},
			{y: emitterY + 0.02*H, r: 0.30 * R},
		}
		mufoAddLathe(beam, outerBeam, segs, false, false)

		innerBeam := []mufoProfilePt{
			{y: 0.02 * cfg.beamHeight, r: 0.38 * R},
			{y: emitterY + 0.02*H, r: 0.16 * R},
		}
		mufoAddLathe(beam, innerBeam, segs, false, false)
	}

	// Perimeter beacon ring: outer edge beacons + underside emitter ring beacons.
	mufoAddRimLights(accent, glow, R*0.97, diskY, 0.055*H, 0.042*H, cfg.lightsCount, phase)
	subLights := cfg.lightsCount / 2
	if subLights > 0 {
		for i := 0; i < subLights; i++ {
			a := phase + 2.0*math.Pi*float64(i)/float64(subLights)
			ca, sa := math.Cos(a), math.Sin(a)
			cx, cz := 0.52*R*ca, 0.52*R*sa
			mufoAddCylinderOriented(accent,
				mufoVec3{cx, emitterY + 0.14*H, cz},
				mufoVec3{cx, emitterY + 0.05*H, cz},
				0.042*H, 0.036*H, 8, 0, false, false, true)
			mufoAddSphere(glow, mufoVec3{cx, emitterY + 0.04*H, cz}, 0.032*H, 0.032*H, 0.032*H, 6, 8)
		}
	}
}

// mufoBuildTripod constructs an alien domed head pod with glowing visor eye
// and articulated curved mechanical legs with foot pads grounded at Y = 0.
func mufoBuildTripod(cfg mufoNormalizedOpts, rng *mufoRNG, hull, dome, accent, glow *mufoSubmesh) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments
	_ = rng.Float64()

	// Head pod radius scaled relative to overall radius; legs span outward to ~R.
	headR := math.Min(0.46*R, mufoEffectiveDomeR(cfg, 0.55)*1.15)
	if headR < 0.28*R {
		headR = 0.28 * R
	}
	legHeight := math.Max(1.35*H, 0.95*R)
	podBottomY := legHeight
	podMidY := podBottomY + 0.34*H
	podCrownY := podBottomY + 0.52*H
	domeH := 0.48 * H

	// Armored metallic lower carapace and collar of the head pod.
	podProfile := []mufoProfilePt{
		{y: podBottomY, r: 0.36 * headR},
		{y: podBottomY + 0.14*H, r: 0.72 * headR},
		{y: podMidY - 0.04*H, r: headR},
		{y: podMidY + 0.08*H, r: headR * 1.02},
		{y: podCrownY, r: headR * 0.90},
	}
	mufoAddLathe(hull, podProfile, segs, true, true)
	mufoAddTorus(accent, podMidY+0.02*H, headR*1.03, 0.042*H, segs, 8)
	mufoAddTorus(accent, podCrownY, headR*0.91, 0.034*H, segs, 8)

	// Upper domed alien cranial cupola.
	mufoAddDome(dome, podCrownY, headR*0.88, domeH, headR*0.88, 10, segs)

	// Glowing forward visor eye (+Z) with armored hood frame.
	visorY := podMidY + 0.03*H
	visorCenter := mufoVec3{0, visorY, headR * 0.95}
	mufoAddOrientedBox(accent, visorCenter,
		mufoVec3{1, 0, 0}, mufoVec3{0, 1, 0}, mufoVec3{0, 0, 1},
		headR*0.36, 0.11*H, headR*0.14)
	mufoAddSphere(glow, mufoVec3{0, visorY, headR * 1.04}, headR*0.26, 0.075*H, headR*0.10, 8, 12)
	// Central glowing optic iris ring.
	mufoAddCylinderOriented(accent,
		mufoVec3{0, visorY, headR * 0.98},
		mufoVec3{0, visorY, headR * 1.12},
		headR*0.12, headR*0.09, 12, 0, false, false, true)
	mufoAddSphere(glow, mufoVec3{0, visorY, headR * 1.14}, headR*0.075, headR*0.075, headR*0.045, 6, 10)

	// Perimeter head collar status lights.
	mufoAddRimLights(accent, glow, headR*1.01, podMidY-0.06*H, 0.036*H, 0.026*H, cfg.lightsCount, math.Pi/float64(mufoMaxInt(cfg.lightsCount, 1)))

	// Articulated curved mechanical legs with knee joints and splayed foot pads.
	legR := math.Max(0.065*headR, 0.045*H)
	for i := 0; i < cfg.legCount; i++ {
		// Place legs symmetrically, avoiding blocking directly in front (+Z) when legCount == 3.
		a := math.Pi/2.0 + math.Pi + 2.0*math.Pi*float64(i)/float64(cfg.legCount)
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mufoVec3{ca, 0, sa}
		tanDir := mufoVec3{-sa, 0, ca}

		hip := mufoVec3{0.62 * headR * ca, podBottomY + 0.10*H, 0.62 * headR * sa}
		shoulder := mufoVec3{0.96 * headR * ca, podBottomY + 0.06*H, 0.96 * headR * sa}
		knee := mufoVec3{0.94 * R * ca, 0.62 * legHeight, 0.94 * R * sa}
		ankle := mufoVec3{0.82 * R * ca, 0.14 * legHeight, 0.82 * R * sa}
		foot := mufoVec3{0.84 * R * ca, 0.04 * H, 0.84 * R * sa}

		// Hip socket + upper femur + knee joint + curved lower tibia + ankle + foot pad.
		mufoAddSphere(accent, hip, legR*1.55, legR*1.55, legR*1.55, 6, 10)
		mufoAddCylinderOriented(accent, hip, shoulder, legR*1.15, legR*1.05, 8, 0, false, false, true)
		mufoAddCylinderOriented(hull, shoulder, knee, legR*1.05, legR*0.86, 10, 0, false, true, true)

		// Hydraulic strut parallel to femur.
		hydA := mufoAdd(shoulder, mufoVec3{0, -legR * 1.1, 0})
		hydB := mufoAdd(knee, mufoVec3{0, -legR * 1.1, 0})
		mufoAddCylinderOriented(accent, hydA, hydB, legR*0.38, legR*0.34, 6, 0, false, true, true)

		// Articulated knee sphere with glowing accent band.
		mufoAddSphere(accent, knee, legR*1.32, legR*1.32, legR*1.32, 8, 10)
		mufoAddSphere(glow, mufoAdd(knee, mufoScale(radDir, legR*0.85)), legR*0.42, legR*0.42, legR*0.42, 6, 8)

		// Curved two-segment tibia tapering down to ankle.
		midTibia := mufoVec3{0.91 * R * ca, 0.36 * legHeight, 0.91 * R * sa}
		mufoAddCylinderOriented(hull, knee, midTibia, legR*0.84, legR*0.64, 10, 0, false, true, true)
		mufoAddCylinderOriented(hull, midTibia, ankle, legR*0.64, legR*0.48, 10, 0, false, true, true)
		mufoAddSphere(accent, ankle, legR*0.78, legR*0.78, legR*0.78, 6, 8)
		mufoAddCylinderOriented(accent, ankle, foot, legR*0.52, legR*0.72, 8, 0, false, false, true)

		// Grounded mechanical foot pad (Y = 0) with three splayed toe claws.
		mufoAddCylinderOriented(hull,
			mufoVec3{foot.x, 0, foot.z},
			mufoVec3{foot.x, 0.055 * H, foot.z},
			legR*1.85, legR*1.35, 10, 0, false, true, true)
		for t := -1; t <= 1; t++ {
			clawDir := mufoUnit(mufoAdd(mufoScale(radDir, 0.85), mufoScale(tanDir, float64(t)*0.55)))
			clawCenter := mufoAdd(mufoVec3{foot.x, 0.024 * H, foot.z}, mufoScale(clawDir, legR*1.75))
			clawSide := mufoCross(mufoVec3{0, 1, 0}, clawDir)
			mufoAddOrientedBox(accent, clawCenter, clawDir, mufoVec3{0, 1, 0}, clawSide, legR*0.92, 0.024*H, legR*0.36)
		}
	}
}

// mufoBuildMothership constructs a massive tiered concentric ring hull with central command spire,
// docked radial hangar bays, and a glowing ventral reactor core.
func mufoBuildMothership(cfg mufoNormalizedOpts, rng *mufoRNG, hull, dome, accent, glow *mufoSubmesh) {
	R := cfg.radius
	H := cfg.height
	domeR := mufoEffectiveDomeR(cfg, 0.34)
	segs := cfg.segments
	phase := rng.Float64() * 2.0 * math.Pi

	reactorBaseY := 0.0
	mainDeckY := 0.32 * H
	midDeckY := 0.56 * H
	spireBaseY := 0.72 * H
	spireTopY := 1.00 * H

	// Massive tiered concentric saucer hull.
	hullProfile := []mufoProfilePt{
		{y: reactorBaseY + 0.10*H, r: 0.24 * R},
		{y: reactorBaseY + 0.16*H, r: 0.42 * R},
		{y: mainDeckY - 0.12*H, r: 0.76 * R},
		{y: mainDeckY - 0.05*H, r: 0.98 * R},
		{y: mainDeckY, r: R},
		{y: mainDeckY + 0.06*H, r: 0.99 * R},
		{y: mainDeckY + 0.10*H, r: 0.86 * R},
		// Structural trench between outer and middle tiers.
		{y: mainDeckY + 0.12*H, r: 0.72 * R},
		{y: midDeckY - 0.04*H, r: 0.70 * R},
		{y: midDeckY, r: 0.66 * R},
		{y: midDeckY + 0.08*H, r: 0.58 * R},
		{y: spireBaseY, r: domeR * 1.18},
	}
	mufoAddLathe(hull, hullProfile, segs, false, true)

	// Outer concentric armor ring & structural dark trench bands.
	mufoAddTorus(accent, mainDeckY, R*0.995, 0.034*H, segs, 8)
	mufoAddTorus(accent, mainDeckY+0.11*H, 0.79*R, 0.030*H, segs, 8)
	mufoAddTorus(hull, midDeckY+0.02*H, 0.67*R, 0.028*H, segs, 8)

	// Central command spire: stepped tower + wraparound glass observation bridge + comm mast.
	spireProfile := []mufoProfilePt{
		{y: spireBaseY, r: domeR * 1.05},
		{y: spireBaseY + 0.07*H, r: domeR * 0.88},
		{y: spireBaseY + 0.13*H, r: domeR * 0.62},
		{y: spireTopY - 0.07*H, r: domeR * 0.34},
		{y: spireTopY - 0.02*H, r: domeR * 0.14},
	}
	mufoAddLathe(hull, spireProfile, segs, false, true)
	mufoAddDome(dome, spireBaseY+0.03*H, domeR*0.94, 0.14*H, domeR*0.94, 8, segs)
	mufoAddTorus(accent, spireBaseY+0.03*H, domeR*0.96, 0.026*H, segs, 8)

	// Command spire communications mast & beacon tip.
	mufoAddCylinderOriented(accent,
		mufoVec3{0, spireTopY - 0.03*H, 0},
		mufoVec3{0, spireTopY + 0.12*H, 0},
		domeR*0.07, domeR*0.025, 8, 0, false, false, true)
	mufoAddSphere(glow, mufoVec3{0, spireTopY + 0.13*H, 0}, domeR*0.048, domeR*0.048, domeR*0.048, 6, 8)

	// Radial dorsal spine ribs connecting spire to outer ring.
	bayCount := cfg.legCount
	if bayCount < 3 {
		bayCount = 3
	}
	for i := 0; i < bayCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(bayCount)
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mufoVec3{ca, 0, sa}
		tanDir := mufoVec3{-sa, 0, ca}

		// Dorsal buttress rib.
		mufoAddCylinderOriented(accent,
			mufoVec3{domeR * 0.92 * ca, spireBaseY + 0.04*H, domeR * 0.92 * sa},
			mufoVec3{0.84 * R * ca, mainDeckY + 0.08*H, 0.84 * R * sa},
			0.036*H, 0.026*H, 6, 0, true, true, true)

		// Docked radial hangar bay alcove around outer rim.
		bayCenter := mufoVec3{0.93 * R * ca, mainDeckY + 0.01*H, 0.93 * R * sa}
		mufoAddOrientedBox(accent, bayCenter, radDir, mufoVec3{0, 1, 0}, tanDir,
			0.11*R, 0.068*H, 0.16*R)
		// Glowing hangar bay entrance strip.
		glowCenter := mufoAdd(bayCenter, mufoScale(radDir, 0.105*R))
		mufoAddOrientedBox(glow, glowCenter, radDir, mufoVec3{0, 1, 0}, tanDir,
			0.018*R, 0.036*H, 0.11*R)
	}

	// Ventral glowing reactor core + concentric heat-sink radiator fins.
	mufoAddTorus(accent, reactorBaseY+0.11*H, 0.30*R, 0.038*H, segs, 8)
	mufoAddSphere(glow, mufoVec3{0, reactorBaseY + 0.09*H, 0}, 0.21*R, 0.09*H, 0.21*R, 8, segs)
	finCount := 8
	for i := 0; i < finCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(finCount)
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mufoVec3{ca, 0, sa}
		tanDir := mufoVec3{-sa, 0, ca}
		finCenter := mufoVec3{0.46 * R * ca, reactorBaseY + 0.15*H, 0.46 * R * sa}
		mufoAddOrientedBox(accent, finCenter, radDir, mufoVec3{0, 1, 0}, tanDir,
			0.16*R, 0.042*H, 0.022*R)
	}

	// Dual-tier perimeter running lights.
	mufoAddRimLights(accent, glow, R*0.97, mainDeckY+0.02*H, 0.040*H, 0.030*H, cfg.lightsCount, phase+math.Pi/float64(bayCount))
	upperLights := cfg.lightsCount / 2
	if upperLights > 0 {
		mufoAddRimLights(accent, glow, 0.66*R, midDeckY+0.03*H, 0.032*H, 0.024*H, upperLights, phase)
	}
}

func mufoMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mufoTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mufoNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mufoNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mufoRNG struct {
	state uint64
}

func mufoNewRNG(seed int64) *mufoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mufoRNG{state: s}
}

func (r *mufoRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mufoRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mufoCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mufoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mufoCleanZero(v[0]), mufoCleanZero(v[1]), mufoCleanZero(v[2])}
}

func mufoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mufoParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mufoSRGBToLinear(float64(r) / 255.0),
		mufoSRGBToLinear(float64(g) / 255.0),
		mufoSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mufoSRGBToLinear(c float64) float64 {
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

func mufoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshufo-*.tmp")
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
