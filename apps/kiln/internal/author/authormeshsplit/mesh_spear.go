package authormeshsplit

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
	msprDefaultStyle      = "spear"
	msprDefaultLength     = 2.1
	msprDefaultBladeColor = "#c8d0d8"
	msprDefaultShaftColor = "#6e4b30"
	msprDefaultGripColor  = "#3a2618"
	msprDefaultSeed       = int64(1)
)

// MeshSpearOptions configures BuildMeshSpear and WriteMeshSpearGLB.
type MeshSpearOptions struct {
	Style      string
	Length     float64
	BladeColor string
	ShaftColor string
	GripColor  string
	Seed       int64
}

// DefaultMeshSpearOptions returns the default procedural polearm generator options.
func DefaultMeshSpearOptions() MeshSpearOptions {
	return MeshSpearOptions{
		Style:      msprDefaultStyle,
		Length:     msprDefaultLength,
		BladeColor: msprDefaultBladeColor,
		ShaftColor: msprDefaultShaftColor,
		GripColor:  msprDefaultGripColor,
		Seed:       msprDefaultSeed,
	}
}

// MeshSpearReport summarizes a BuildMeshSpear or WriteMeshSpearGLB run.
type MeshSpearReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msprNormalizedOpts struct {
	style      string
	length     float64
	bladeColor [3]float64
	shaftColor [3]float64
	gripColor  [3]float64
	seed       int64
}

func msprNormalizeOptions(opts MeshSpearOptions) (msprNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msprDefaultStyle
	}
	switch style {
	case "spear", "lance", "trident", "glaive", "scifi":
	default:
		return msprNormalizedOpts{}, fmt.Errorf("gen mesh spear: unsupported style %q (want spear, lance, trident, glaive, or scifi)", opts.Style)
	}

	if !msprIsFinite(opts.Length) || opts.Length <= 0 {
		return msprNormalizedOpts{}, fmt.Errorf("gen mesh spear: length must be finite and > 0, got %v", opts.Length)
	}

	rawBlade := strings.TrimSpace(opts.BladeColor)
	if rawBlade == "" {
		rawBlade = msprDefaultBladeColor
	}
	bladeColor, err := msprParseHexRGBLinear(rawBlade)
	if err != nil {
		return msprNormalizedOpts{}, diag.Usagef("-blade-color: %v", err)
	}

	rawShaft := strings.TrimSpace(opts.ShaftColor)
	if rawShaft == "" {
		rawShaft = msprDefaultShaftColor
	}
	shaftColor, err := msprParseHexRGBLinear(rawShaft)
	if err != nil {
		return msprNormalizedOpts{}, diag.Usagef("-shaft-color: %v", err)
	}

	rawGrip := strings.TrimSpace(opts.GripColor)
	if rawGrip == "" {
		rawGrip = msprDefaultGripColor
	}
	gripColor, err := msprParseHexRGBLinear(rawGrip)
	if err != nil {
		return msprNormalizedOpts{}, diag.Usagef("-grip-color: %v", err)
	}

	return msprNormalizedOpts{
		style:      style,
		length:     opts.Length,
		bladeColor: bladeColor,
		shaftColor: shaftColor,
		gripColor:  gripColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshSpear constructs a deterministic, grip-centered procedural polearm model.
func BuildMeshSpear(opts MeshSpearOptions) (*scenemodel.Built, MeshSpearReport, error) {
	cfg, err := msprNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSpearReport{}, err
	}

	blade := &msprSubmesh{}
	shaft := &msprSubmesh{}
	grip := &msprSubmesh{}

	switch cfg.style {
	case "spear":
		msprBuildSpear(cfg, blade, shaft, grip)
	case "lance":
		msprBuildLance(cfg, blade, shaft, grip)
	case "trident":
		msprBuildTrident(cfg, blade, shaft, grip)
	case "glaive":
		msprBuildGlaive(cfg, blade, shaft, grip)
	case "scifi":
		msprBuildSciFi(cfg, blade, shaft, grip)
	}

	bladeMat := scenemodel.Material{
		Name: "spear_blade",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bladeColor[0]),
			Y: float32(cfg.bladeColor[1]),
			Z: float32(cfg.bladeColor[2]),
			W: 1.0,
		},
		Roughness: 0.26,
		Metallic:  0.88,
	}
	shaftMat := scenemodel.Material{
		Name: "spear_shaft",
		BaseColor: math3d.Vec4{
			X: float32(cfg.shaftColor[0]),
			Y: float32(cfg.shaftColor[1]),
			Z: float32(cfg.shaftColor[2]),
			W: 1.0,
		},
		Roughness: 0.68,
		Metallic:  0.05,
	}
	gripMat := scenemodel.Material{
		Name: "spear_grip",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gripColor[0]),
			Y: float32(cfg.gripColor[1]),
			Z: float32(cfg.gripColor[2]),
			W: 1.0,
		},
		Roughness: 0.82,
		Metallic:  0.04,
	}

	switch cfg.style {
	case "lance":
		shaftMat.Roughness = 0.45
		shaftMat.Metallic = 0.10
	case "trident":
		shaftMat.Roughness = 0.36
		shaftMat.Metallic = 0.75
	case "scifi":
		bladeMat.Roughness = 0.20
		bladeMat.Metallic = 0.20
		bladeMat.Emissive = math3d.Vec3{
			X: float32(cfg.bladeColor[0] * 1.8),
			Y: float32(cfg.bladeColor[1] * 1.8),
			Z: float32(cfg.bladeColor[2] * 1.8),
		}
		shaftMat.Roughness = 0.34
		shaftMat.Metallic = 0.78
		gripMat.Roughness = 0.72
		gripMat.Metallic = 0.12
	}

	parts := make([]scenemodel.Part, 0, 3)
	appendPart := func(sm *msprSubmesh, mat scenemodel.Material) {
		if len(sm.positions) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}
	appendPart(blade, bladeMat)
	appendPart(shaft, shaftMat)
	appendPart(grip, gripMat)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spear")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSpearReport{}, fmt.Errorf("gen mesh spear: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spear": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spear",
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

	rep := MeshSpearReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: msprCleanVec3(bMin),
		BoundsMax: msprCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSpearGLB generates a procedural polearm model and writes it atomically to outPath.
func WriteMeshSpearGLB(outPath string, opts MeshSpearOptions) (MeshSpearReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSpearReport{}, errors.New("gen mesh spear: output path is required")
	}

	built, rep, err := BuildMeshSpear(opts)
	if err != nil {
		return MeshSpearReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSpearReport{}, fmt.Errorf("gen mesh spear: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSpearReport{}, fmt.Errorf("gen mesh spear: mkdir: %w", err)
	}
	if err := msprWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSpearReport{}, fmt.Errorf("gen mesh spear: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry builder ---

type msprVec3 struct {
	x, y, z float64
}

type msprSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msprSubmesh) AddTri(a, b, c msprVec3, ua, ub, uc [2]float64) {
	nx, ny, nz := msprTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	base := uint32(len(m.positions))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: float32(ua[0]), Y: float32(ua[1])},
		math3d.Vec2{X: float32(ub[0]), Y: float32(ub[1])},
		math3d.Vec2{X: float32(uc[0]), Y: float32(uc[1])},
	)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *msprSubmesh) AddQuad(a, b, c, d msprVec3, ua, ub, uc, ud [2]float64) {
	m.AddTri(a, b, c, ua, ub, uc)
	m.AddTri(a, c, d, ua, uc, ud)
}

// addLoft connects rings (each CCW when viewed from +forward) with outward normals.
// Optional bottomApex / topApex close the ends to sharp points; otherwise flat caps are added when capBottom/capTop is true.
func (m *msprSubmesh) AddLoft(rings [][]msprVec3, capBottom, capTop bool, bottomApex, topApex *msprVec3) {
	if len(rings) == 0 {
		return
	}
	segs := len(rings[0])
	if segs < 3 {
		return
	}

	nRings := len(rings)
	for ri := 0; ri < nRings-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		v0 := float64(ri) / float64(nRings-1)
		v1 := float64(ri+1) / float64(nRings-1)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			m.AddQuad(r0[j], r0[jn], r1[jn], r1[j], [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	if bottomApex != nil {
		r0 := rings[0]
		ap := *bottomApex
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			m.AddTri(r0[jn], r0[j], ap, [2]float64{u1, 0.1}, [2]float64{u0, 0.1}, [2]float64{0.5 * (u0 + u1), 0})
		}
	} else if capBottom {
		r0 := rings[0]
		center := msprRingCenter(r0)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(jn) / float64(segs)
			m.AddTri(center, r0[jn], r0[j],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
	}

	if topApex != nil {
		rl := rings[nRings-1]
		ap := *topApex
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			m.AddTri(rl[j], rl[jn], ap, [2]float64{u0, 0.9}, [2]float64{u1, 0.9}, [2]float64{0.5 * (u0 + u1), 1})
		}
	} else if capTop {
		rl := rings[nRings-1]
		center := msprRingCenter(rl)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(jn) / float64(segs)
			m.AddTri(center, rl[j], rl[jn],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

func msprRingCenter(ring []msprVec3) msprVec3 {
	var cx, cy, cz float64
	for _, p := range ring {
		cx += p.x
		cy += p.y
		cz += p.z
	}
	inv := 1.0 / float64(len(ring))
	return msprVec3{cx * inv, cy * inv, cz * inv}
}

func msprEllipseRing(cx, y, cz, rx, rz float64, sides int) []msprVec3 {
	ring := make([]msprVec3, sides)
	for j := 0; j < sides; j++ {
		theta := 2 * math.Pi * float64(j) / float64(sides)
		ring[j] = msprVec3{
			x: cx + rx*math.Cos(theta),
			y: y,
			z: cz - rz*math.Sin(theta),
		}
	}
	return ring
}

func msprDiamondRing(cx, y, cz, halfW, halfT float64) []msprVec3 {
	return []msprVec3{
		{cx + halfW, y, cz},
		{cx, y, cz - halfT},
		{cx - halfW, y, cz},
		{cx, y, cz + halfT},
	}
}

func msprChamferOctRing(cx, y, cz, rx, rz, chamfer float64) []msprVec3 {
	c := chamfer
	if c < 0.05 {
		c = 0.05
	}
	if c > 0.45 {
		c = 0.45
	}
	kx := rx * (1.0 - c)
	kz := rz * (1.0 - c)
	// CCW viewed from +Y: +X -> -Z -> -X -> +Z
	return []msprVec3{
		{cx + rx, y, cz + kz},
		{cx + rx, y, cz - kz},
		{cx + kx, y, cz - rz},
		{cx - kx, y, cz - rz},
		{cx - rx, y, cz - kz},
		{cx - rx, y, cz + kz},
		{cx - kx, y, cz + rz},
		{cx + kx, y, cz + rz},
	}
}

// msprPlacePlanarProfile places a 2D cross-section (px along planar normal N, pz along +Z)
// centered at center with forward tangent (tx, ty, 0) in the XY plane.
func msprPlacePlanarProfile(center msprVec3, tx, ty float64, profile [][2]float64) []msprVec3 {
	tl := math.Hypot(tx, ty)
	if tl < 1e-12 {
		tx, ty = 0, 1
	} else {
		tx /= tl
		ty /= tl
	}
	// N = T x (0,0,1) = (ty, -tx, 0)
	nx, ny := ty, -tx
	ring := make([]msprVec3, len(profile))
	for i, pt := range profile {
		px, pz := pt[0], pt[1]
		ring[i] = msprVec3{
			x: center.x + px*nx,
			y: center.y + px*ny,
			z: center.z + pz,
		}
	}
	return ring
}

func (m *msprSubmesh) AddCylinder(y0, y1, r0, r1 float64, sides int) {
	rings := [][]msprVec3{
		msprEllipseRing(0, y0, 0, r0, r0, sides),
		msprEllipseRing(0, y1, 0, r1, r1, sides),
	}
	m.AddLoft(rings, true, true, nil, nil)
}

func (m *msprSubmesh) addOvalFrustum(y0, y1, rx0, rz0, rx1, rz1 float64, sides int) {
	rings := [][]msprVec3{
		msprEllipseRing(0, y0, 0, rx0, rz0, sides),
		msprEllipseRing(0, y1, 0, rx1, rz1, sides),
	}
	m.AddLoft(rings, true, true, nil, nil)
}

func (m *msprSubmesh) addRibbedGrip(y0, y1, baseR, ribR float64, ribs, sides int, ovalScaleZ float64) {
	if ribs < 2 {
		ribs = 2
	}
	steps := ribs * 2
	rings := make([][]msprVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := y0 + (y1-y0)*t
		r := baseR
		if i%2 == 1 {
			r = ribR
		}
		rings = append(rings, msprEllipseRing(0, y, 0, r, r*ovalScaleZ, sides))
	}
	m.AddLoft(rings, true, true, nil, nil)
}

func (m *msprSubmesh) addTorusAroundY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	pt := func(i, j int) msprVec3 {
		phi := 2 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		psi := 2 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
		r := majorR + minorR*math.Cos(psi)
		return msprVec3{
			x: cx + r*math.Cos(phi),
			y: cy + minorR*math.Sin(psi),
			z: cz - r*math.Sin(phi),
		}
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			m.AddQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// addTorusAroundZ adds a closed ring in the XY plane (e.g. a hanging tassel ring).
func (m *msprSubmesh) addTorusAroundZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	pt := func(i, j int) msprVec3 {
		phi := 2 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		psi := 2 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
		r := majorR + minorR*math.Cos(psi)
		// Around +Z: phi increases +X -> +Y, so dp/dphi = (-sin, cos, 0), dp/dpsi = (0, 0, minorR) at psi=0.
		// dp/dphi x dp/dpsi = (cos, sin, 0) * minorR -> outward!
		return msprVec3{
			x: cx + r*math.Cos(phi),
			y: cy + r*math.Sin(phi),
			z: cz + minorR*math.Sin(psi),
		}
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			m.AddQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

func (m *msprSubmesh) AddBox(cx, cy, cz, hx, hy, hz float64) {
	rings := [][]msprVec3{
		{
			{cx + hx, cy - hy, cz + hz},
			{cx + hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz + hz},
		},
		{
			{cx + hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz - hz},
			{cx - hx, cy + hy, cz - hz},
			{cx - hx, cy + hy, cz + hz},
		},
	}
	m.AddLoft(rings, true, true, nil, nil)
}

// --- Style 1: Classic Winged Infantry / Hoplite Spear ---

func msprBuildSpear(cfg msprNormalizedOpts, blade, shaft, grip *msprSubmesh) {
	rng := msprNewRNG(cfg.seed)
	L := cfg.length
	yMin := -0.35 * L
	yMax := 0.65 * L

	widthScale := 0.96 + 0.08*rng.Float64()
	wingScale := 0.95 + 0.10*rng.Float64()

	shaftR := 0.0155 * L
	buttTop := yMin + 0.085*L
	socketBot := yMax - 0.255*L
	socketTop := yMax - 0.180*L

	// 1. Butt-spike ferrule (sauroter) from exact yMin to buttTop.
	buttRings := [][]msprVec3{
		msprEllipseRing(0, yMin+0.032*L, 0, shaftR*0.62, shaftR*0.62, 8),
		msprEllipseRing(0, yMin+0.068*L, 0, shaftR*1.08, shaftR*1.08, 12)[:8],
	}
	// Use consistent 8-sided butt-spike loft.
	buttRings = [][]msprVec3{
		msprEllipseRing(0, yMin+0.028*L, 0, shaftR*0.58, shaftR*0.58, 8),
		msprEllipseRing(0, yMin+0.065*L, 0, shaftR*1.05, shaftR*1.05, 8),
		msprEllipseRing(0, buttTop, 0, shaftR*1.12, shaftR*1.12, 8),
	}
	buttApex := msprVec3{0, yMin, 0}
	blade.AddLoft(buttRings, false, true, &buttApex, nil)
	blade.addTorusAroundY(0, buttTop-0.004*L, 0, shaftR*1.10, shaftR*0.20, 12, 6)

	// 2. Hardwood shaft with subtle entasis.
	shaftRings := make([][]msprVec3, 0, 7)
	shaftY0 := buttTop - 0.004*L
	shaftY1 := socketBot + 0.006*L
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		y := shaftY0 + (shaftY1-shaftY0)*t
		bulge := 1.0 + 0.06*math.Sin(t*math.Pi)
		r := shaftR * bulge
		shaftRings = append(shaftRings, msprEllipseRing(0, y, 0, r, r, 16))
	}
	shaft.AddLoft(shaftRings, true, true, nil, nil)

	// 3. Leather grip wrap centered at Y = 0.
	gripHalf := 0.105 * L
	grip.addRibbedGrip(-gripHalf, gripHalf, shaftR*1.14, shaftR*1.26, 9, 16, 1.0)
	blade.AddCylinder(-gripHalf-0.008*L, -gripHalf+0.002*L, shaftR*1.24, shaftR*1.24, 16)
	blade.AddCylinder(gripHalf-0.002*L, gripHalf+0.008*L, shaftR*1.24, shaftR*1.24, 16)

	// 4. Riveted socket collar.
	socketRings := [][]msprVec3{
		msprEllipseRing(0, socketBot, 0, shaftR*1.18, shaftR*1.18, 12),
		msprEllipseRing(0, socketBot+0.015*L, 0, shaftR*1.14, shaftR*1.14, 12),
		msprEllipseRing(0, socketTop-0.012*L, 0, shaftR*0.92, shaftR*0.92, 12),
		msprEllipseRing(0, socketTop, 0, shaftR*0.84, shaftR*0.84, 12),
	}
	blade.AddLoft(socketRings, true, true, nil, nil)
	// Decorative collar bands and 4 rivets.
	blade.addTorusAroundY(0, socketBot+0.008*L, 0, shaftR*1.18, shaftR*0.18, 12, 6)
	rivetY := 0.5 * (socketBot + socketTop)
	for ri := 0; ri < 4; ri++ {
		ang := float64(ri)*math.Pi*0.5 + math.Pi*0.25
		rx := math.Cos(ang) * shaftR * 1.08
		rz := -math.Sin(ang) * shaftR * 1.08
		blade.AddBox(rx, rivetY, rz, shaftR*0.20, shaftR*0.20, shaftR*0.20)
	}

	// 5. Cross-lug wings extending along +X and -X at the socket neck.
	wingY := socketTop - 0.010*L
	wingSpan := 0.056 * L * wingScale
	wingProf := func(w, t float64) [][2]float64 {
		// Diamond section in the wing's local (N, Z) plane.
		return [][2]float64{
			{w, 0},
			{0, -t},
			{-w, 0},
			{0, t},
		}
	}
	for _, sign := range []float64{1, -1} {
		// Spine goes from x=0 outward to x=sign*wingSpan with a slight upward sweep.
		p0 := msprVec3{sign * shaftR * 0.4, wingY, 0}
		p1 := msprVec3{sign * wingSpan * 0.55, wingY + 0.006*L, 0}
		p2 := msprVec3{sign * wingSpan * 0.85, wingY + 0.014*L, 0}
		tip := msprVec3{sign * wingSpan, wingY + 0.020*L, 0}
		tx, ty := sign*1.0, 0.25
		rings := [][]msprVec3{
			msprPlacePlanarProfile(p0, tx, ty, wingProf(0.010*L, 0.0065*L)),
			msprPlacePlanarProfile(p1, tx, ty, wingProf(0.0085*L, 0.0055*L)),
			msprPlacePlanarProfile(p2, tx, ty, wingProf(0.0050*L, 0.0032*L)),
		}
		blade.AddLoft(rings, true, false, nil, &tip)
	}

	// 6. Leaf-shaped diamond-section steel spearhead from socketTop to exact yMax.
	bladeBase := socketTop - 0.004*L
	bladeLen := yMax - bladeBase
	const bladeSteps = 10
	bladeRings := make([][]msprVec3, 0, bladeSteps)
	for i := 0; i < bladeSteps; i++ {
		t := float64(i) / float64(bladeSteps)
		y := bladeBase + bladeLen*t
		// Leaf profile: swells quickly around t=0.28, then tapers cleanly to tip.
		wFactor := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.72)), 0.85)
		halfW := (0.009*L + 0.036*L*wFactor) * widthScale
		halfT := 0.004*L + 0.011*L*(1.0-t)*(0.55+0.45*wFactor)
		bladeRings = append(bladeRings, msprDiamondRing(0, y, 0, halfW, halfT))
	}
	spearTip := msprVec3{0, yMax, 0}
	blade.AddLoft(bladeRings, true, false, nil, &spearTip)
}

// --- Style 2: Medieval Tournament Jousting Cavalry Lance ---

func msprBuildLance(cfg msprNormalizedOpts, blade, shaft, grip *msprSubmesh) {
	rng := msprNewRNG(cfg.seed)
	L := cfg.length
	yMin := -0.22 * L
	yMax := 0.78 * L

	vamplateScale := 0.96 + 0.08*rng.Float64()
	fluteDepth := (0.075 + 0.025*rng.Float64())

	gripR := 0.0175 * L
	gripBot := -0.075 * L
	gripTop := 0.075 * L

	// 1. Rear counterweight butt cone (shaft) + metal butt cap at exact yMin.
	buttCapTop := yMin + 0.028*L
	capRings := [][]msprVec3{
		msprEllipseRing(0, yMin, 0, gripR*1.05, gripR*1.05, 16),
		msprEllipseRing(0, buttCapTop, 0, gripR*1.62, gripR*1.62, 16),
	}
	blade.AddLoft(capRings, true, true, nil, nil)

	counterRings := [][]msprVec3{
		msprEllipseRing(0, buttCapTop-0.002*L, 0, gripR*1.60, gripR*1.60, 16),
		msprEllipseRing(0, yMin+0.075*L, 0, gripR*1.78, gripR*1.78, 16),
		msprEllipseRing(0, gripBot+0.004*L, 0, gripR*1.05, gripR*1.05, 16),
	}
	shaft.AddLoft(counterRings, true, true, nil, nil)

	// 2. Ringed leather grip centered at Y = 0 + rear graper ring.
	grip.addRibbedGrip(gripBot, gripTop, gripR*0.98, gripR*1.12, 7, 16, 1.0)
	blade.addTorusAroundY(0, gripBot-0.004*L, 0, gripR*1.28, gripR*0.24, 16, 8)
	blade.addTorusAroundY(0, gripTop-0.002*L, 0, gripR*1.24, gripR*0.22, 16, 8)

	// 3. Wide flared conical vamplate hand-guard in front of the grip.
	vampBot := gripTop - 0.004*L
	vampRimY := gripTop + 0.018*L
	vampTop := gripTop + 0.135*L
	vampOuterR := 0.092 * L * vamplateScale
	vampRings := [][]msprVec3{
		msprEllipseRing(0, vampBot, 0, vampOuterR*0.92, vampOuterR*0.92, 24),
		msprEllipseRing(0, vampRimY, 0, vampOuterR, vampOuterR, 24),
		msprEllipseRing(0, vampRimY+0.032*L, 0, vampOuterR*0.72, vampOuterR*0.72, 24),
		msprEllipseRing(0, vampRimY+0.072*L, 0, vampOuterR*0.46, vampOuterR*0.46, 24),
		msprEllipseRing(0, vampTop, 0, gripR*2.05, gripR*2.05, 24),
	}
	blade.AddLoft(vampRings, true, true, nil, nil)
	blade.addTorusAroundY(0, vampRimY, 0, vampOuterR, 0.0045*L, 24, 8)

	// 4. Long fluted conical tournament lance shaft.
	fluteBot := vampTop - 0.008*L
	fluteTop := yMax - 0.095*L
	const (
		fluteSides = 24
		flutes     = 12
		fluteSteps = 12
	)
	fluteRings := make([][]msprVec3, 0, fluteSteps+1)
	for i := 0; i <= fluteSteps; i++ {
		t := float64(i) / float64(fluteSteps)
		y := fluteBot + (fluteTop-fluteBot)*t
		baseR := (gripR*2.02)*(1.0-t) + (0.0115*L)*t
		// Fade flutes gently at ends.
		fAmp := fluteDepth * math.Sin(math.Pi*t)
		ring := make([]msprVec3, fluteSides)
		for j := 0; j < fluteSides; j++ {
			theta := 2 * math.Pi * float64(j) / float64(fluteSides)
			r := baseR * (1.0 - fAmp*0.5*(1.0-math.Cos(float64(flutes)*theta)))
			ring[j] = msprVec3{
				x: r * math.Cos(theta),
				y: y,
				z: -r * math.Sin(theta),
			}
		}
		fluteRings = append(fluteRings, ring)
	}
	shaft.AddLoft(fluteRings, true, true, nil, nil)

	// 5. Steel lance head tapering to exact yMax.
	tipBase := fluteTop - 0.006*L
	blade.addTorusAroundY(0, tipBase+0.004*L, 0, 0.0135*L, 0.0030*L, 16, 6)
	tipRings := [][]msprVec3{
		msprEllipseRing(0, tipBase, 0, 0.0135*L, 0.0135*L, 12),
		msprEllipseRing(0, tipBase+0.030*L, 0, 0.0115*L, 0.0115*L, 12),
		msprEllipseRing(0, tipBase+0.065*L, 0, 0.0065*L, 0.0065*L, 12),
	}
	lanceApex := msprVec3{0, yMax, 0}
	blade.AddLoft(tipRings, true, false, nil, &lanceApex)
}

// --- Style 3: Three-Pronged Marine / Gladiator Trident ---

func msprBuildTrident(cfg msprNormalizedOpts, blade, shaft, grip *msprSubmesh) {
	rng := msprNewRNG(cfg.seed)
	L := cfg.length
	yMin := -0.35 * L
	yMax := 0.65 * L

	spreadScale := 0.96 + 0.08*rng.Float64()
	shaftR := 0.0145 * L
	buttTop := yMin + 0.068*L
	crownY := yMax - 0.225*L

	// 1. Ornamental butt finial from exact yMin.
	buttRings := [][]msprVec3{
		msprEllipseRing(0, yMin+0.025*L, 0, shaftR*0.75, shaftR*0.75, 10),
		msprEllipseRing(0, buttTop, 0, shaftR*1.16, shaftR*1.16, 10),
	}
	buttApex := msprVec3{0, yMin, 0}
	blade.AddLoft(buttRings, false, true, &buttApex, nil)
	blade.addTorusAroundY(0, buttTop, 0, shaftR*1.16, shaftR*0.24, 14, 6)

	// 2. Forged metal shaft with decorative collars.
	shaft.AddCylinder(buttTop-0.004*L, crownY+0.008*L, shaftR, shaftR*1.04, 12)
	blade.addTorusAroundY(0, 0.25*L, 0, shaftR*1.14, shaftR*0.20, 14, 6)

	// 3. Corded grip wrap centered at Y = 0.
	gripHalf := 0.105 * L
	grip.addRibbedGrip(-gripHalf, gripHalf, shaftR*1.12, shaftR*1.24, 9, 14, 1.0)
	blade.addTorusAroundY(0, -gripHalf, 0, shaftR*1.20, shaftR*0.22, 14, 6)
	blade.addTorusAroundY(0, gripHalf, 0, shaftR*1.20, shaftR*0.22, 14, 6)

	// 4. Ornamental crown collar and curved crossbar.
	crownRings := [][]msprVec3{
		msprEllipseRing(0, crownY-0.020*L, 0, shaftR*1.18, shaftR*1.18, 12),
		msprEllipseRing(0, crownY, 0, shaftR*1.65, shaftR*1.40, 12),
		msprEllipseRing(0, crownY+0.022*L, 0, shaftR*1.25, shaftR*1.15, 12),
	}
	blade.AddLoft(crownRings, true, true, nil, nil)

	// Ornamental crossbar spanning [-tineSpan, +tineSpan] in X.
	tineSpan := 0.092 * L * spreadScale
	crossSteps := 8
	crossRings := make([][]msprVec3, 0, crossSteps+1)
	for i := 0; i <= crossSteps; i++ {
		s := -1.0 + 2.0*float64(i)/float64(crossSteps) // -1..+1
		cx := s * tineSpan
		cy := crownY + 0.012*L + 0.012*L*s*s
		tx := 1.0
		ty := 0.024 * L * s / tineSpan
		rCross := 0.011 * L * (1.0 - 0.18*math.Abs(s))
		prof := [][2]float64{
			{rCross, 0},
			{0, -rCross * 0.85},
			{-rCross, 0},
			{0, rCross * 0.85},
		}
		crossRings = append(crossRings, msprPlacePlanarProfile(msprVec3{cx, cy, 0}, tx, ty, prof))
	}
	blade.AddLoft(crossRings, true, true, nil, nil)

	// 5. Longer central barbed spike reaching exact yMax.
	centerBase := crownY + 0.014*L
	centerLen := yMax - centerBase
	centerRings := [][]msprVec3{
		msprDiamondRing(0, centerBase, 0, 0.015*L, 0.012*L),
		msprDiamondRing(0, centerBase+0.45*centerLen, 0, 0.013*L, 0.010*L),
		msprDiamondRing(0, centerBase+0.72*centerLen, 0, 0.015*L, 0.010*L),
		msprDiamondRing(0, centerBase+0.86*centerLen, 0, 0.0085*L, 0.0065*L),
	}
	centerApex := msprVec3{0, yMax, 0}
	blade.AddLoft(centerRings, true, false, nil, &centerApex)
	// Swept-back barbs on central spike.
	barbY := yMax - 0.052*L
	for _, sign := range []float64{1, -1} {
		bRings := [][]msprVec3{
			msprPlacePlanarProfile(msprVec3{sign * 0.008 * L, barbY + 0.014*L, 0}, sign, -0.7, [][2]float64{
				{0.006 * L, 0}, {0, -0.004 * L}, {-0.006 * L, 0}, {0, 0.004 * L},
			}),
			msprPlacePlanarProfile(msprVec3{sign * 0.018 * L, barbY + 0.004*L, 0}, sign, -0.7, [][2]float64{
				{0.004 * L, 0}, {0, -0.003 * L}, {-0.004 * L, 0}, {0, 0.003 * L},
			}),
		}
		bApex := msprVec3{sign * 0.025 * L, barbY - 0.008*L, 0}
		blade.AddLoft(bRings, true, false, nil, &bApex)
	}

	// 6. Two curved outer barbed tines.
	outerTipY := yMax - 0.036*L
	for _, sign := range []float64{1, -1} {
		spine := []msprVec3{
			{sign * tineSpan * 0.92, crownY + 0.020*L, 0},
			{sign * tineSpan * 1.12, crownY + 0.060*L, 0},
			{sign * tineSpan * 1.16, crownY + 0.115*L, 0},
			{sign * tineSpan * 1.06, outerTipY - 0.042*L, 0},
			{sign * tineSpan * 0.98, outerTipY - 0.016*L, 0},
		}
		radii := [][2]float64{
			{0.0115 * L, 0.0095 * L},
			{0.0105 * L, 0.0085 * L},
			{0.0095 * L, 0.0078 * L},
			{0.0085 * L, 0.0070 * L},
			{0.0055 * L, 0.0048 * L},
		}
		tineRings := make([][]msprVec3, len(spine))
		for i := range spine {
			var tx, ty float64
			if i == 0 {
				tx = spine[1].x - spine[0].x
				ty = spine[1].y - spine[0].y
			} else if i == len(spine)-1 {
				tx = spine[i].x - spine[i-1].x
				ty = spine[i].y - spine[i-1].y
			} else {
				tx = spine[i+1].x - spine[i-1].x
				ty = spine[i+1].y - spine[i-1].y
			}
			rw, rt := radii[i][0], radii[i][1]
			prof := [][2]float64{
				{rw, 0},
				{0, -rt},
				{-rw, 0},
				{0, rt},
			}
			tineRings[i] = msprPlacePlanarProfile(spine[i], tx, ty, prof)
		}
		tineApex := msprVec3{sign * tineSpan * 0.92, outerTipY, 0}
		blade.AddLoft(tineRings, true, false, nil, &tineApex)

		// Outward swept-back barb on each outer tine.
		obBase := msprVec3{sign * tineSpan * 1.06, outerTipY - 0.036*L, 0}
		obMid := msprVec3{sign * (tineSpan*1.06 + 0.012*L), outerTipY - 0.044*L, 0}
		obApex := msprVec3{sign * (tineSpan*1.06 + 0.020*L), outerTipY - 0.056*L, 0}
		obRings := [][]msprVec3{
			msprPlacePlanarProfile(obBase, sign, -0.8, [][2]float64{
				{0.005 * L, 0}, {0, -0.0035 * L}, {-0.005 * L, 0}, {0, 0.0035 * L},
			}),
			msprPlacePlanarProfile(obMid, sign, -0.8, [][2]float64{
				{0.0032 * L, 0}, {0, -0.0024 * L}, {-0.0032 * L, 0}, {0, 0.0024 * L},
			}),
		}
		blade.AddLoft(obRings, true, false, nil, &obApex)
	}
}

// --- Style 4: Sweeping Naginata / Medieval Polearm Glaive ---

func msprBuildGlaive(cfg msprNormalizedOpts, blade, shaft, grip *msprSubmesh) {
	rng := msprNewRNG(cfg.seed)
	L := cfg.length
	yMin := -0.35 * L
	yMax := 0.65 * L

	curveScale := 0.95 + 0.10*rng.Float64()
	rxShaft := 0.0135 * L
	rzShaft := 0.0165 * L
	buttTop := yMin + 0.055*L
	guardY := yMax - 0.295*L

	// 1. Metal butt cap (ishizuki) from exact yMin.
	buttRings := [][]msprVec3{
		msprEllipseRing(0, yMin+0.015*L, 0, rxShaft*0.75, rzShaft*0.75, 12),
		msprEllipseRing(0, buttTop, 0, rxShaft*1.12, rzShaft*1.12, 12),
	}
	buttApex := msprVec3{0, yMin, 0}
	blade.AddLoft(buttRings, false, true, &buttApex, nil)

	// 2. Oval hardwood shaft.
	shaft.addOvalFrustum(buttTop-0.004*L, guardY+0.006*L, rxShaft, rzShaft, rxShaft*1.04, rzShaft*1.04, 16)

	// 3. Cord-wrapped grip centered at Y = 0.
	gripHalf := 0.110 * L
	grip.addRibbedGrip(-gripHalf, gripHalf, rxShaft*1.12, rxShaft*1.24, 10, 16, rzShaft/rxShaft)
	blade.addOvalFrustum(-gripHalf-0.008*L, -gripHalf+0.002*L, rxShaft*1.20, rzShaft*1.20, rxShaft*1.20, rzShaft*1.20, 16)
	blade.addOvalFrustum(gripHalf-0.002*L, gripHalf+0.008*L, rxShaft*1.20, rzShaft*1.20, rxShaft*1.20, rzShaft*1.20, 16)

	// 4. Decorative handguard collar (tsuba/habaki) and tassel ring.
	guardRings := [][]msprVec3{
		msprEllipseRing(0, guardY-0.012*L, 0, rxShaft*1.26, rzShaft*1.26, 16),
		msprEllipseRing(0, guardY, 0, rxShaft*2.45, rzShaft*1.85, 16),
		msprEllipseRing(0, guardY+0.010*L, 0, rxShaft*2.45, rzShaft*1.85, 16),
		msprEllipseRing(0, guardY+0.026*L, 0, rxShaft*1.32, rzShaft*1.18, 16),
	}
	blade.AddLoft(guardRings, true, true, nil, nil)

	// Tassel ring mounted on the spine side (-X) just below the handguard + hanging tassel.
	ringX := -rxShaft * 1.95
	ringY := guardY - 0.022*L
	blade.addTorusAroundZ(ringX, ringY, 0, 0.011*L, 0.0026*L, 14, 6)
	tasselTop := ringY - 0.009*L
	tasselBot := tasselTop - 0.055*L
	tasselRings := [][]msprVec3{
		msprEllipseRing(ringX, tasselBot, 0, 0.011*L, 0.011*L, 10),
		msprEllipseRing(ringX, tasselBot+0.032*L, 0, 0.008*L, 0.008*L, 10),
		msprEllipseRing(ringX, tasselTop, 0, 0.0045*L, 0.0045*L, 10),
	}
	grip.AddLoft(tasselRings, true, true, nil, nil)

	// 5. Sweeping single-edged curved heavy blade from guardY+0.020*L to exact yMax.
	bladeBase := guardY + 0.020*L
	bladeH := yMax - bladeBase
	const bladeSteps = 12
	bladeRings := make([][]msprVec3, 0, bladeSteps)
	for i := 0; i < bladeSteps; i++ {
		t := float64(i) / float64(bladeSteps)
		y := bladeBase + bladeH*t
		// Sweeps smoothly toward -X as it rises, giving the classic naginata/glaive belly on +X.
		curveX := -0.042 * L * curveScale * t * t
		// Width flares gently into a heavy chopping belly near t=0.65, then sweeps to tip.
		belly := 0.020*L + 0.028*L*math.Sin(math.Pi*math.Pow(t, 0.78))
		spineX := curveX - belly*0.35
		edgeX := curveX + belly*0.65
		ridgeX := curveX + belly*0.05
		halfT := (0.0065*L)*(1.0-0.65*t) + 0.0018*L

		// 5-vertex single-edged cross-section (CCW from +Y):
		// sharp cutting edge at +X, bevel ridge, flat-backed spine at -X.
		bladeRings = append(bladeRings, []msprVec3{
			{edgeX, y, 0},
			{ridgeX, y, -halfT},
			{spineX, y, -halfT * 0.75},
			{spineX, y, halfT * 0.75},
			{ridgeX, y, halfT},
		})
	}
	glaiveTip := msprVec3{-0.042 * L * curveScale, yMax, 0}
	blade.AddLoft(bladeRings, true, false, nil, &glaiveTip)
}

// --- Style 5: Futuristic Armored Energy Pike ---

func msprBuildSciFi(cfg msprNormalizedOpts, blade, shaft, grip *msprSubmesh) {
	rng := msprNewRNG(cfg.seed)
	L := cfg.length
	yMin := -0.35 * L
	yMax := 0.65 * L

	prongScale := 0.96 + 0.08*rng.Float64()
	shaftR := 0.017 * L
	buttTop := yMin + 0.070*L
	headBot := yMax - 0.275*L

	// 1. Armored power-cell butt cap from exact yMin.
	buttRings := [][]msprVec3{
		msprChamferOctRing(0, yMin, 0, shaftR*0.75, shaftR*0.75, 0.30),
		msprChamferOctRing(0, yMin+0.025*L, 0, shaftR*1.28, shaftR*1.28, 0.28),
		msprChamferOctRing(0, buttTop, 0, shaftR*1.16, shaftR*1.16, 0.28),
	}
	shaft.AddLoft(buttRings, true, true, nil, nil)
	// Emissive power-cell ring near butt.
	blade.AddLoft([][]msprVec3{
		msprChamferOctRing(0, yMin+0.032*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
		msprChamferOctRing(0, yMin+0.044*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
	}, true, true, nil, nil)

	// 2. Chamfered octagonal armored shaft + armor collars.
	shaft.AddLoft([][]msprVec3{
		msprChamferOctRing(0, buttTop-0.004*L, 0, shaftR, shaftR, 0.30),
		msprChamferOctRing(0, headBot+0.008*L, 0, shaftR*1.06, shaftR*1.06, 0.30),
	}, true, true, nil, nil)

	// Segmented armor collar bands along upper shaft.
	for _, frac := range []float64{0.20, 0.32} {
		cy := frac * L
		shaft.AddLoft([][]msprVec3{
			msprChamferOctRing(0, cy-0.014*L, 0, shaftR*1.28, shaftR*1.22, 0.28),
			msprChamferOctRing(0, cy+0.014*L, 0, shaftR*1.28, shaftR*1.22, 0.28),
		}, true, true, nil, nil)
	}
	// Dual emissive energy conduit strips along upper shaft (+Z and -Z faces).
	conduitY0 := 0.14 * L
	conduitY1 := headBot + 0.010*L
	for _, zSign := range []float64{1, -1} {
		blade.AddBox(0, 0.5*(conduitY0+conduitY1), zSign*shaftR*1.06, shaftR*0.26, 0.5*(conduitY1-conduitY0), shaftR*0.14)
	}

	// 3. Tactical ribbed grip centered at Y = 0.
	gripHalf := 0.108 * L
	grip.addRibbedGrip(-gripHalf, gripHalf, shaftR*1.12, shaftR*1.24, 8, 8, 1.0)
	shaft.AddLoft([][]msprVec3{
		msprChamferOctRing(0, -gripHalf-0.010*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
		msprChamferOctRing(0, -gripHalf+0.004*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
	}, true, true, nil, nil)
	shaft.AddLoft([][]msprVec3{
		msprChamferOctRing(0, gripHalf-0.004*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
		msprChamferOctRing(0, gripHalf+0.010*L, 0, shaftR*1.32, shaftR*1.32, 0.28),
	}, true, true, nil, nil)

	// 4. Armored emitter shroud & chamfered emitter prongs flanking the plasma blade.
	shroudTop := headBot + 0.075*L
	shaft.AddLoft([][]msprVec3{
		msprChamferOctRing(0, headBot, 0, shaftR*1.24, shaftR*1.15, 0.28),
		msprChamferOctRing(0, headBot+0.025*L, 0, shaftR*2.05, shaftR*1.32, 0.26),
		msprChamferOctRing(0, shroudTop, 0, shaftR*1.85, shaftR*1.20, 0.26),
	}, true, true, nil, nil)

	// Two swept chamfered emitter prongs on +X and -X.
	prongOffset := 0.044 * L * prongScale
	prongTipY := yMax - 0.075*L
	for _, sign := range []float64{1, -1} {
		pRings := [][]msprVec3{
			msprChamferOctRing(sign*prongOffset*0.62, headBot+0.028*L, 0, 0.011*L, 0.012*L, 0.28),
			msprChamferOctRing(sign*prongOffset, headBot+0.068*L, 0, 0.010*L, 0.011*L, 0.28),
			msprChamferOctRing(sign*prongOffset*0.92, prongTipY-0.030*L, 0, 0.007*L, 0.0085*L, 0.28),
		}
		pApex := msprVec3{sign * prongOffset * 0.68, prongTipY, 0}
		shaft.AddLoft(pRings, true, false, nil, &pApex)
	}

	// 5. Glowing emissive plasma spear tip projecting to exact yMax.
	plasmaBase := shroudTop - 0.010*L
	plasmaLen := yMax - plasmaBase
	const plasmaSteps = 8
	plasmaRings := make([][]msprVec3, 0, plasmaSteps)
	for i := 0; i < plasmaSteps; i++ {
		t := float64(i) / float64(plasmaSteps)
		y := plasmaBase + plasmaLen*t
		// Faceted angular energy spearhead profile.
		var wFactor float64
		if t < 0.25 {
			wFactor = 0.65 + 0.35*(t/0.25)
		} else {
			wFactor = 1.0 - (t-0.25)/0.75
		}
		halfW := 0.005*L + 0.027*L*wFactor
		halfT := 0.003*L + 0.0085*L*wFactor
		plasmaRings = append(plasmaRings, msprDiamondRing(0, y, 0, halfW, halfT))
	}
	plasmaApex := msprVec3{0, yMax, 0}
	blade.AddLoft(plasmaRings, true, false, nil, &plasmaApex)
}

// --- Math, PRNG, color & IO utilities ---

func msprTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msprNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msprNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msprRNG struct {
	state uint64
}

func msprNewRNG(seed int64) *msprRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msprRNG{state: s}
}

func (r *msprRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msprRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msprCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msprCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msprCleanZero(v[0]), msprCleanZero(v[1]), msprCleanZero(v[2])}
}

func msprIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msprParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msprSRGBToLinear(float64(r) / 255.0),
		msprSRGBToLinear(float64(g) / 255.0),
		msprSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msprSRGBToLinear(c float64) float64 {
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

func msprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspear-*.tmp")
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
