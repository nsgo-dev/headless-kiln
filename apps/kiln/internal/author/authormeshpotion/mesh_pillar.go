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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mplrDefaultStyle     = "doric"
	mplrDefaultHeight    = 4.0
	mplrDefaultRadius    = 0.35
	mplrDefaultSides     = 24
	mplrDefaultFlutes    = 12
	mplrDefaultTaper     = 0.88
	mplrDefaultColor     = "#c8c0b4"
	mplrDefaultTrimColor = "#8e867c"
	mplrDefaultSeed      = int64(1)

	mplrMinSides  = 4
	mplrMaxSides  = 64
	mplrMinFlutes = 0
	mplrMaxFlutes = 32
	mplrMinTaper  = 0.2
	mplrMaxTaper  = 1.5
)

// MeshPillarOptions configures BuildMeshPillar and WriteMeshPillarGLB.
type MeshPillarOptions struct {
	Style     string
	Height    float64
	Radius    float64
	Sides     int
	Flutes    int
	Taper     float64
	Color     string
	TrimColor string
	Seed      int64
}

// DefaultMeshPillarOptions returns the default modular pillar generator options.
func DefaultMeshPillarOptions() MeshPillarOptions {
	return MeshPillarOptions{
		Style:     mplrDefaultStyle,
		Height:    mplrDefaultHeight,
		Radius:    mplrDefaultRadius,
		Sides:     mplrDefaultSides,
		Flutes:    mplrDefaultFlutes,
		Taper:     mplrDefaultTaper,
		Color:     mplrDefaultColor,
		TrimColor: mplrDefaultTrimColor,
		Seed:      mplrDefaultSeed,
	}
}

// MeshPillarReport summarizes a BuildMeshPillar or WriteMeshPillarGLB run.
type MeshPillarReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Radius    float64    `json:"radius"`
	Sides     int        `json:"sides"`
	Flutes    int        `json:"flutes"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mplrNormalizedOpts struct {
	style     string
	height    float64
	radius    float64
	sides     int
	flutes    int
	taper     float64
	color     [3]float64
	trimColor [3]float64
	seed      int64
}

func mplrNormalizeOptions(opts MeshPillarOptions) (mplrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mplrDefaultStyle
	}
	switch style {
	case "doric", "square", "octagon", "broken", "scifi":
	default:
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: unsupported style %q (want doric, square, octagon, broken, or scifi)", opts.Style)
	}

	if !mplrIsFinite(opts.Height) || opts.Height <= 0 {
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: height must be finite and > 0, got %v", opts.Height)
	}
	if !mplrIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: radius must be finite and > 0, got %v", opts.Radius)
	}
	if opts.Sides < mplrMinSides || opts.Sides > mplrMaxSides {
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: sides must be in [%d, %d], got %d", mplrMinSides, mplrMaxSides, opts.Sides)
	}
	if opts.Flutes < mplrMinFlutes || opts.Flutes > mplrMaxFlutes {
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: flutes must be in [%d, %d], got %d", mplrMinFlutes, mplrMaxFlutes, opts.Flutes)
	}
	if !mplrIsFinite(opts.Taper) || opts.Taper <= mplrMinTaper || opts.Taper > mplrMaxTaper {
		return mplrNormalizedOpts{}, fmt.Errorf("gen mesh pillar: taper must be in (%.1f, %.1f], got %v", mplrMinTaper, mplrMaxTaper, opts.Taper)
	}

	rawColor := strings.TrimSpace(opts.Color)
	if rawColor == "" {
		rawColor = mplrDefaultColor
	}
	shaftColor, err := mplrParseHexRGBLinear(rawColor)
	if err != nil {
		return mplrNormalizedOpts{}, diag.Usagef("-shaft-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = mplrDefaultTrimColor
	}
	trimColor, err := mplrParseHexRGBLinear(rawTrim)
	if err != nil {
		return mplrNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return mplrNormalizedOpts{
		style:     style,
		height:    opts.Height,
		radius:    opts.Radius,
		sides:     opts.Sides,
		flutes:    opts.Flutes,
		taper:     opts.Taper,
		color:     shaftColor,
		trimColor: trimColor,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshPillar constructs a deterministic modular architectural pillar model.
func BuildMeshPillar(opts MeshPillarOptions) (*scenemodel.Built, MeshPillarReport, error) {
	cfg, err := mplrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPillarReport{}, err
	}

	shaft := &mplrSubmesh{}
	trim := &mplrSubmesh{}

	switch cfg.style {
	case "doric":
		mplrBuildDoric(cfg, shaft, trim)
	case "square":
		mplrBuildSquare(cfg, shaft, trim)
	case "octagon":
		mplrBuildOctagon(cfg, shaft, trim)
	case "broken":
		mplrBuildBroken(cfg, shaft, trim)
	case "scifi":
		mplrBuildSciFi(cfg, shaft, trim)
	}

	shaftRough := float32(0.85)
	shaftMetal := float32(0.0)
	trimRough := float32(0.78)
	trimMetal := float32(0.0)
	if cfg.style == "scifi" {
		shaftRough = 0.55
		shaftMetal = 0.35
		trimRough = 0.35
		trimMetal = 0.75
	}

	shaftMat := scenemodel.Material{
		Name: "pillar_shaft",
		BaseColor: math3d.Vec4{
			X: float32(cfg.color[0]),
			Y: float32(cfg.color[1]),
			Z: float32(cfg.color[2]),
			W: 1.0,
		},
		Roughness: shaftRough,
		Metallic:  shaftMetal,
	}
	trimMat := scenemodel.Material{
		Name: "pillar_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: trimRough,
		Metallic:  trimMetal,
	}

	parts := make([]scenemodel.Part, 0, 2)
	if len(shaft.positions) > 0 {
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: shaft.positions,
				Normals:   shaft.normals,
				UVs:       shaft.uvs,
				Indices:   shaft.indices,
			}),
			MeshID:     0,
			MaterialID: 0,
			Material:   shaftMat,
		})
	}
	if len(trim.positions) > 0 {
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: trim.positions,
				Normals:   trim.normals,
				UVs:       trim.uvs,
				Indices:   trim.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   trimMat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pillar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPillarReport{}, fmt.Errorf("gen mesh pillar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pillar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pillar",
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

	rep := MeshPillarReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Radius:    cfg.radius,
		Sides:     cfg.sides,
		Flutes:    cfg.flutes,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mplrCleanVec3(bMin),
		BoundsMax: mplrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPillarGLB generates a modular architectural pillar and writes it atomically to outPath.
func WriteMeshPillarGLB(outPath string, opts MeshPillarOptions) (MeshPillarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPillarReport{}, errors.New("gen mesh pillar: output path is required")
	}

	built, rep, err := BuildMeshPillar(opts)
	if err != nil {
		return MeshPillarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPillarReport{}, fmt.Errorf("gen mesh pillar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPillarReport{}, fmt.Errorf("gen mesh pillar: mkdir: %w", err)
	}
	if err := mplrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPillarReport{}, fmt.Errorf("gen mesh pillar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mplrSubmesh accumulates indexed triangles with outward normals and UVs.
type mplrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mplrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mplrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mplrSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mplrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mplrSubmesh) AddFlatQuad(
	ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64,
	u0, v0, u1, v1 float64,
) {
	nx, ny, nz := mplrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, u0, v0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, u0, v1)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, u1, v1)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, u1, v0)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addBox appends a watertight axis-aligned box spanning [y0, y1] with half-extents (hw, hd).
func (m *mplrSubmesh) AddBox(y0, y1, hw, hd float64) {
	h := y1 - y0
	w := hw * 2
	d := hd * 2
	// +X face
	m.AddFlatQuad(
		hw, y0, -hd, hw, y1, -hd, hw, y1, hd, hw, y0, hd,
		0, 0, d, h,
	)
	// -X face
	m.AddFlatQuad(
		-hw, y0, hd, -hw, y1, hd, -hw, y1, -hd, -hw, y0, -hd,
		0, 0, d, h,
	)
	// +Z face
	m.AddFlatQuad(
		hw, y0, hd, hw, y1, hd, -hw, y1, hd, -hw, y0, hd,
		0, 0, w, h,
	)
	// -Z face
	m.AddFlatQuad(
		-hw, y0, -hd, -hw, y1, -hd, hw, y1, -hd, hw, y0, -hd,
		0, 0, w, h,
	)
	// +Y top face
	m.AddFlatQuad(
		-hw, y1, -hd, -hw, y1, hd, hw, y1, hd, hw, y1, -hd,
		0, 0, w, d,
	)
	// -Y bottom face
	m.AddFlatQuad(
		-hw, y0, hd, -hw, y0, -hd, hw, y0, -hd, hw, y0, hd,
		0, 0, w, d,
	)
}

// addPolygonFrustum builds a watertight flat-shaded prism/frustum connecting two 2D contours
// in XZ at heights y0 and y1. Contours must be ordered in increasing theta (CCW from +Y: x=r*cos, z=r*sin).
func (m *mplrSubmesh) addPolygonFrustum(y0, y1 float64, bot, top [][2]float64) {
	n := len(bot)
	if n < 3 || len(top) != n {
		return
	}
	vScale := y1 - y0
	uAccum := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		bx0, bz0 := bot[i][0], bot[i][1]
		bx1, bz1 := bot[j][0], bot[j][1]
		tx0, tz0 := top[i][0], top[i][1]
		tx1, tz1 := top[j][0], top[j][1]
		edgeLen := math.Hypot(bx1-bx0, bz1-bz0)
		u0 := uAccum
		u1 := uAccum + edgeLen
		uAccum = u1
		// Outward winding: (bot[i], top[i], top[j], bot[j]).
		m.AddFlatQuad(
			bx0, y0, bz0,
			tx0, y1, tz0,
			tx1, y1, tz1,
			bx1, y0, bz1,
			u0, 0, u1, vScale,
		)
	}
	// Top cap (+Y normal): (center, top[j], top[i]).
	tc := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
	topVerts := make([]uint32, n)
	for i := 0; i < n; i++ {
		topVerts[i] = m.AddVertex(top[i][0], y1, top[i][1], 0, 1, 0, 0.5+top[i][0], 0.5+top[i][1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(tc, topVerts[j], topVerts[i])
	}
	// Bottom cap (-Y normal): (center, bot[i], bot[j]).
	bc := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
	botVerts := make([]uint32, n)
	for i := 0; i < n; i++ {
		botVerts[i] = m.AddVertex(bot[i][0], y0, bot[i][1], 0, -1, 0, 0.5+bot[i][0], 0.5+bot[i][1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(bc, botVerts[i], botVerts[j])
	}
}

func mplrRegularPolygon(radius float64, sides int, angleOffset float64) [][2]float64 {
	pts := make([][2]float64, sides)
	for i := 0; i < sides; i++ {
		theta := angleOffset + (2.0*math.Pi*float64(i))/float64(sides)
		pts[i] = [2]float64{radius * math.Cos(theta), radius * math.Sin(theta)}
	}
	return pts
}

func mplrChamferedSquare(halfW, chamfer float64) [][2]float64 {
	if chamfer <= 1e-6 {
		return [][2]float64{
			{halfW, -halfW},
			{halfW, halfW},
			{-halfW, halfW},
			{-halfW, -halfW},
		}
	}
	if chamfer > halfW*0.48 {
		chamfer = halfW * 0.48
	}
	a := halfW
	b := halfW - chamfer
	// Ordered in increasing atan2(z, x) from -pi/4 around to 7pi/4.
	return [][2]float64{
		{a, -b},
		{a, b},
		{b, a},
		{-b, a},
		{-a, b},
		{-a, -b},
		{-b, -a},
		{b, -a},
	}
}

type mplrRingPoint struct {
	x, y, z float64
}

// addSmoothLoft builds a smooth-shaded surface of revolution/fluted loft from rings[0..R-1],
// where each ring has `segs` points around the circumference (without repeating the seam).
func (m *mplrSubmesh) addSmoothLoft(rings [][]mplrRingPoint, closeBottom, closeTop bool) {
	numRings := len(rings)
	if numRings < 2 {
		return
	}
	segs := len(rings[0])
	if segs < 3 {
		return
	}

	// Compute smooth outward normals via central differences along ring and vertical axes.
	normals := make([][][3]float64, numRings)
	for r := 0; r < numRings; r++ {
		normals[r] = make([][3]float64, segs)
		rPrev := r - 1
		if rPrev < 0 {
			rPrev = 0
		}
		rNext := r + 1
		if rNext >= numRings {
			rNext = numRings - 1
		}
		for i := 0; i < segs; i++ {
			iPrev := (i - 1 + segs) % segs
			iNext := (i + 1) % segs
			// Tangent along increasing theta.
			tx := rings[r][iNext].x - rings[r][iPrev].x
			ty := rings[r][iNext].y - rings[r][iPrev].y
			tz := rings[r][iNext].z - rings[r][iPrev].z
			// Tangent along increasing height.
			ux := rings[rNext][i].x - rings[rPrev][i].x
			uy := rings[rNext][i].y - rings[rPrev][i].y
			uz := rings[rNext][i].z - rings[rPrev][i].z
			// Outward normal is u x t.
			nx := uy*tz - uz*ty
			ny := uz*tx - ux*tz
			nz := ux*ty - uy*tx
			normals[r][i][0], normals[r][i][1], normals[r][i][2] = mplrNormalize3(nx, ny, nz)
		}
	}

	// Compute cumulative arc-length V per ring.
	vCoords := make([]float64, numRings)
	for r := 1; r < numRings; r++ {
		p0 := rings[r-1][0]
		p1 := rings[r][0]
		vCoords[r] = vCoords[r-1] + math.Sqrt((p1.x-p0.x)*(p1.x-p0.x)+(p1.y-p0.y)*(p1.y-p0.y)+(p1.z-p0.z)*(p1.z-p0.z))
	}

	cols := segs + 1
	base := uint32(len(m.positions))
	for r := 0; r < numRings; r++ {
		for i := 0; i <= segs; i++ {
			ii := i % segs
			p := rings[r][ii]
			n := normals[r][ii]
			u := float64(i) / float64(segs)
			m.AddVertex(p.x, p.y, p.z, n[0], n[1], n[2], u, vCoords[r])
		}
	}

	for r := 0; r < numRings-1; r++ {
		row0 := base + uint32(r*cols)
		row1 := base + uint32((r+1)*cols)
		for i := 0; i < segs; i++ {
			i00 := row0 + uint32(i)
			i10 := row0 + uint32(i+1)
			i01 := row1 + uint32(i)
			i11 := row1 + uint32(i+1)
			m.AddTri(i00, i01, i11)
			m.AddTri(i00, i11, i10)
		}
	}

	if closeBottom {
		ring := rings[0]
		cy := 0.0
		for _, p := range ring {
			cy += p.y
		}
		cy /= float64(segs)
		bc := m.AddVertex(0, cy, 0, 0, -1, 0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i, p := range ring {
			capVerts[i] = m.AddVertex(p.x, p.y, p.z, 0, -1, 0, 0.5+p.x, 0.5+p.z)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(bc, capVerts[i], capVerts[j])
		}
	}

	if closeTop {
		ring := rings[numRings-1]
		cy := 0.0
		for _, p := range ring {
			cy += p.y
		}
		cy /= float64(segs)
		tc := m.AddVertex(0, cy, 0, 0, 1, 0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i, p := range ring {
			capVerts[i] = m.AddVertex(p.x, p.y, p.z, 0, 1, 0, 0.5+p.x, 0.5+p.z)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(tc, capVerts[j], capVerts[i])
		}
	}
}

func mplrFluteRingSegs(sides, flutes int) int {
	segs := sides
	if flutes > 0 {
		minForFlutes := flutes * 4
		if minForFlutes > segs {
			segs = minForFlutes
		}
		if segs > 128 {
			segs = 128
		}
	}
	return segs
}

func mplrFlutedRadius(baseR, theta float64, flutes int) float64 {
	if flutes <= 0 {
		return baseR
	}
	// Carve smooth sinusoidal flutes inward by 8% of the base radius.
	groove := 0.5 - 0.5*math.Cos(float64(flutes)*theta)
	return baseR * (1.0 - 0.08*groove)
}

func mplrAddClassicalBase(cfg mplrNormalizedOpts, trim *mplrSubmesh) float64 {
	H := cfg.height
	R := cfg.radius
	plinth1Top := 0.065 * H
	plinth2Top := 0.095 * H
	baseTop := 0.14 * H

	// Lower and upper stepped square plinths grounded cleanly at Y = 0.
	trim.AddBox(0, plinth1Top, R*1.38, R*1.38)
	trim.AddBox(plinth1Top, plinth2Top, R*1.24, R*1.24)

	// Torus molding transition from upper plinth to shaft base.
	torusSegs := cfg.sides
	const torusSteps = 7
	torusRings := make([][]mplrRingPoint, torusSteps)
	for s := 0; s < torusSteps; s++ {
		t := float64(s) / float64(torusSteps-1)
		y := plinth2Top + (baseTop-plinth2Top)*t
		// Semi-circular torus bulge peaking at t = 0.5.
		rBase := R * (1.10 - 0.06*t + 0.11*math.Sin(math.Pi*t))
		ring := make([]mplrRingPoint, torusSegs)
		for i := 0; i < torusSegs; i++ {
			theta := (2.0 * math.Pi * float64(i)) / float64(torusSegs)
			ring[i] = mplrRingPoint{x: rBase * math.Cos(theta), y: y, z: rBase * math.Sin(theta)}
		}
		torusRings[s] = ring
	}
	trim.addSmoothLoft(torusRings, true, true)
	return baseTop
}

func mplrBuildDoric(cfg mplrNormalizedOpts, shaft, trim *mplrSubmesh) {
	H := cfg.height
	R := cfg.radius
	Rtop := R * cfg.taper

	baseTop := mplrAddClassicalBase(cfg, trim)
	shaftTop := 0.86 * H

	// Fluted tapered shaft with subtle classical entasis.
	segs := mplrFluteRingSegs(cfg.sides, cfg.flutes)
	const shaftSteps = 12
	shaftRings := make([][]mplrRingPoint, shaftSteps)
	for s := 0; s < shaftSteps; s++ {
		t := float64(s) / float64(shaftSteps-1)
		y := baseTop + (shaftTop-baseTop)*t
		entasis := 0.025 * math.Sin(math.Pi*t)
		rBase := R * (1.0 + (cfg.taper-1.0)*t + entasis)
		ring := make([]mplrRingPoint, segs)
		for i := 0; i < segs; i++ {
			theta := (2.0 * math.Pi * float64(i)) / float64(segs)
			rad := mplrFlutedRadius(rBase, theta, cfg.flutes)
			ring[i] = mplrRingPoint{x: rad * math.Cos(theta), y: y, z: rad * math.Sin(theta)}
		}
		shaftRings[s] = ring
	}
	shaft.addSmoothLoft(shaftRings, true, true)

	// Capital: astragal necking ring + curved echinus flare + square abacus slab.
	neckTop := 0.885 * H
	echinusTop := 0.945 * H

	capSegs := cfg.sides
	const capSteps = 8
	capRings := make([][]mplrRingPoint, capSteps)
	for s := 0; s < capSteps; s++ {
		t := float64(s) / float64(capSteps-1)
		y := shaftTop + (echinusTop-shaftTop)*t
		var rBase float64
		if y <= neckTop {
			nt := (y - shaftTop) / (neckTop - shaftTop)
			rBase = Rtop * (1.02 + 0.06*math.Sin(math.Pi*nt))
		} else {
			et := (y - neckTop) / (echinusTop - neckTop)
			// Smooth convex flare (echinus).
			rBase = Rtop * (1.02 + 0.30*math.Pow(et, 0.72))
		}
		ring := make([]mplrRingPoint, capSegs)
		for i := 0; i < capSegs; i++ {
			theta := (2.0 * math.Pi * float64(i)) / float64(capSegs)
			ring[i] = mplrRingPoint{x: rBase * math.Cos(theta), y: y, z: rBase * math.Sin(theta)}
		}
		capRings[s] = ring
	}
	trim.addSmoothLoft(capRings, true, true)

	// Square abacus reaching exact Height.
	abacusHalf := Rtop * 1.38
	trim.AddBox(echinusTop, H, abacusHalf, abacusHalf)
}

func mplrBuildSquare(cfg mplrNormalizedOpts, shaft, trim *mplrSubmesh) {
	H := cfg.height
	W := cfg.radius
	Wtop := W * cfg.taper

	// Chamfered stepped plinth base.
	p1 := 0.09 * H
	baseTop := 0.15 * H
	trim.addPolygonFrustum(0, p1,
		mplrChamferedSquare(W*1.35, W*0.10),
		mplrChamferedSquare(W*1.35, W*0.10),
	)
	trim.addPolygonFrustum(p1, baseTop,
		mplrChamferedSquare(W*1.20, W*0.08),
		mplrChamferedSquare(W*1.12, W*0.07),
	)

	// Tapered square shaft with slight corner chamfer.
	shaftTop := 0.85 * H
	shaft.addPolygonFrustum(baseTop, shaftTop,
		mplrChamferedSquare(W, W*0.04),
		mplrChamferedSquare(Wtop, Wtop*0.04),
	)

	// Mid-band architectural collar.
	bandY0 := 0.47 * H
	bandY1 := 0.53 * H
	wMid := W * (0.5 + 0.5*cfg.taper)
	trim.addPolygonFrustum(bandY0, bandY1,
		mplrChamferedSquare(wMid*1.12, wMid*0.06),
		mplrChamferedSquare(wMid*1.12, wMid*0.06),
	)

	// Stepped capital reaching exact Height.
	capMid := 0.91 * H
	trim.addPolygonFrustum(shaftTop, capMid,
		mplrChamferedSquare(Wtop*1.12, Wtop*0.07),
		mplrChamferedSquare(Wtop*1.22, Wtop*0.08),
	)
	trim.addPolygonFrustum(capMid, H,
		mplrChamferedSquare(Wtop*1.35, Wtop*0.10),
		mplrChamferedSquare(Wtop*1.35, Wtop*0.10),
	)
}

func mplrBuildOctagon(cfg mplrNormalizedOpts, shaft, trim *mplrSubmesh) {
	H := cfg.height
	R := cfg.radius
	Rtop := R * cfg.taper
	const octSides = 8
	const offset = math.Pi / 8.0

	// Stepped octagonal base.
	p1 := 0.09 * H
	baseTop := 0.16 * H
	trim.addPolygonFrustum(0, p1,
		mplrRegularPolygon(R*1.38, octSides, offset),
		mplrRegularPolygon(R*1.38, octSides, offset),
	)
	trim.addPolygonFrustum(p1, baseTop,
		mplrRegularPolygon(R*1.28, octSides, offset),
		mplrRegularPolygon(R*1.08, octSides, offset),
	)

	// Tapered 8-sided stone shaft.
	shaftTop := 0.84 * H
	shaft.addPolygonFrustum(baseTop, shaftTop,
		mplrRegularPolygon(R, octSides, offset),
		mplrRegularPolygon(Rtop, octSides, offset),
	)

	// Corbelled octagonal capital reaching exact Height.
	capMid := 0.92 * H
	trim.addPolygonFrustum(shaftTop, capMid,
		mplrRegularPolygon(Rtop*1.08, octSides, offset),
		mplrRegularPolygon(Rtop*1.30, octSides, offset),
	)
	trim.addPolygonFrustum(capMid, H,
		mplrRegularPolygon(Rtop*1.36, octSides, offset),
		mplrRegularPolygon(Rtop*1.36, octSides, offset),
	)
}

func mplrBuildBroken(cfg mplrNormalizedOpts, shaft, trim *mplrSubmesh) {
	H := cfg.height
	R := cfg.radius
	rng := mplrNewRNG(cfg.seed)

	baseTop := mplrAddClassicalBase(cfg, trim)

	// Deterministic break height in [0.55*H, 0.75*H].
	breakH := H * (0.55 + rng.Float64()*0.20)
	tiltAngle := rng.Float64() * 2.0 * math.Pi
	slopeAmp := math.Min(0.11*H, 0.42*R)
	jagAmp := math.Min(0.04*H, 0.16*R)

	segs := mplrFluteRingSegs(cfg.sides, cfg.flutes)
	minTop := baseTop + 0.18*H
	maxTop := 0.92 * H

	topHeights := make([]float64, segs)
	// Generate jagged rim heights with a diagonal fracture slope and multi-frequency chips.
	phase2 := rng.Float64() * 2.0 * math.Pi
	phase3 := rng.Float64() * 2.0 * math.Pi
	for i := 0; i < segs; i++ {
		theta := (2.0 * math.Pi * float64(i)) / float64(segs)
		diag := slopeAmp * math.Cos(theta-tiltAngle)
		chips := 0.55*jagAmp*math.Sin(3.0*theta+phase2) +
			0.35*jagAmp*math.Cos(5.0*theta+phase3) +
			(rng.Float64()*2.0-1.0)*0.45*jagAmp
		y := breakH + diag + chips
		if y < minTop {
			y = minTop
		}
		if y > maxTop {
			y = maxTop
		}
		topHeights[i] = y
	}

	const shaftSteps = 10
	refSpan := 0.72 * H
	shaftRings := make([][]mplrRingPoint, shaftSteps)
	for s := 0; s < shaftSteps; s++ {
		frac := float64(s) / float64(shaftSteps-1)
		ring := make([]mplrRingPoint, segs)
		for i := 0; i < segs; i++ {
			theta := (2.0 * math.Pi * float64(i)) / float64(segs)
			y := baseTop + (topHeights[i]-baseTop)*frac
			tNorm := (y - baseTop) / refSpan
			if tNorm > 1 {
				tNorm = 1
			}
			rBase := R * (1.0 + (cfg.taper-1.0)*tNorm)
			rad := mplrFlutedRadius(rBase, theta, cfg.flutes)
			ring[i] = mplrRingPoint{x: rad * math.Cos(theta), y: y, z: rad * math.Sin(theta)}
		}
		shaftRings[s] = ring
	}
	shaft.addSmoothLoft(shaftRings, true, false)

	// Build a watertight, faceted jagged stone fracture cap on top using trim material.
	outer := shaftRings[shaftSteps-1]
	inner := make([]mplrRingPoint, segs)
	avgY := 0.0
	for i := 0; i < segs; i++ {
		avgY += outer[i].y
	}
	avgY /= float64(segs)

	for i := 0; i < segs; i++ {
		p := outer[i]
		innerY := 0.55*p.y + 0.45*avgY + (rng.Float64()*2.0-1.0)*jagAmp*0.5
		if innerY > maxTop {
			innerY = maxTop
		}
		if innerY < minTop {
			innerY = minTop
		}
		inner[i] = mplrRingPoint{x: p.x * 0.52, y: innerY, z: p.z * 0.52}
	}
	centerY := avgY + (rng.Float64()*2.0-1.0)*jagAmp*0.35
	if centerY > maxTop {
		centerY = maxTop
	}
	if centerY < minTop {
		centerY = minTop
	}

	// Triangulate outer-to-inner ring and inner-to-center with crisp flat normals (+Y upward winding).
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		o0, o1 := outer[i], outer[j]
		n0, n1 := inner[i], inner[j]
		// Upward winding: (inner[i], outer[j], outer[i]) and (inner[i], inner[j], outer[j]).
		trim.AddFlatTri(
			n0.x, n0.y, n0.z,
			o1.x, o1.y, o1.z,
			o0.x, o0.y, o0.z,
			0.5+n0.x, 0.5+n0.z, 0.5+o1.x, 0.5+o1.z, 0.5+o0.x, 0.5+o0.z,
		)
		trim.AddFlatTri(
			n0.x, n0.y, n0.z,
			n1.x, n1.y, n1.z,
			o1.x, o1.y, o1.z,
			0.5+n0.x, 0.5+n0.z, 0.5+n1.x, 0.5+n1.z, 0.5+o1.x, 0.5+o1.z,
		)
		trim.AddFlatTri(
			0, centerY, 0,
			n1.x, n1.y, n1.z,
			n0.x, n0.y, n0.z,
			0.5, 0.5, 0.5+n1.x, 0.5+n1.z, 0.5+n0.x, 0.5+n0.z,
		)
	}
}

func mplrBuildSciFi(cfg mplrNormalizedOpts, shaft, trim *mplrSubmesh) {
	H := cfg.height
	W := cfg.radius
	Wtop := W * cfg.taper

	wAt := func(y float64) float64 {
		t := (y - 0.12*H) / (0.76 * H)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return W * (1.0 + (cfg.taper-1.0)*t)
	}

	// Base mounting plate and beveled collar.
	b1 := 0.07 * H
	baseTop := 0.12 * H
	trim.addPolygonFrustum(0, b1,
		mplrChamferedSquare(W*1.36, W*0.32),
		mplrChamferedSquare(W*1.36, W*0.32),
	)
	trim.addPolygonFrustum(b1, baseTop,
		mplrChamferedSquare(W*1.24, W*0.30),
		mplrChamferedSquare(W*1.08, W*0.28),
	)

	// Segmented beveled strut with 2 recessed dark trim collar assemblies.
	addCollarBand := func(yCenter float64) (float64, float64) {
		y0 := yCenter - 0.045*H
		y1 := yCenter - 0.020*H
		y2 := yCenter + 0.020*H
		y3 := yCenter + 0.045*H
		wc := wAt(yCenter)
		// Lower metallic flange.
		trim.addPolygonFrustum(y0, y1,
			mplrChamferedSquare(wc*1.12, wc*0.28),
			mplrChamferedSquare(wc*1.12, wc*0.28),
		)
		// Recessed dark groove.
		trim.addPolygonFrustum(y1, y2,
			mplrChamferedSquare(wc*0.88, wc*0.24),
			mplrChamferedSquare(wc*0.88, wc*0.24),
		)
		// Upper metallic flange.
		trim.addPolygonFrustum(y2, y3,
			mplrChamferedSquare(wc*1.12, wc*0.28),
			mplrChamferedSquare(wc*1.12, wc*0.28),
		)
		return y0, y3
	}

	c1Bot, c1Top := addCollarBand(0.36 * H)
	c2Bot, c2Top := addCollarBand(0.64 * H)
	shaftTop := 0.88 * H

	addShaftSpan := func(y0, y1 float64) {
		w0 := wAt(y0)
		w1 := wAt(y1)
		shaft.addPolygonFrustum(y0, y1,
			mplrChamferedSquare(w0, w0*0.28),
			mplrChamferedSquare(w1, w1*0.28),
		)
	}
	addShaftSpan(baseTop, c1Bot)
	addShaftSpan(c1Top, c2Bot)
	addShaftSpan(c2Top, shaftTop)

	// Upper beveled collar and top mounting plate reaching exact Height.
	t1 := 0.93 * H
	trim.addPolygonFrustum(shaftTop, t1,
		mplrChamferedSquare(Wtop*1.08, Wtop*0.28),
		mplrChamferedSquare(Wtop*1.24, Wtop*0.30),
	)
	trim.addPolygonFrustum(t1, H,
		mplrChamferedSquare(Wtop*1.36, Wtop*0.32),
		mplrChamferedSquare(Wtop*1.36, Wtop*0.32),
	)
}

func mplrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mplrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mplrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mplrRNG struct {
	state uint64
}

func mplrNewRNG(seed int64) *mplrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mplrRNG{state: s}
}

func (r *mplrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mplrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mplrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mplrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mplrCleanZero(v[0]), mplrCleanZero(v[1]), mplrCleanZero(v[2])}
}

func mplrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mplrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mplrSRGBToLinear(float64(r) / 255.0),
		mplrSRGBToLinear(float64(g) / 255.0),
		mplrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mplrSRGBToLinear(c float64) float64 {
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

func mplrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpillar-*.tmp")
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
