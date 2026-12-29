package authormeshbathtub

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
	mbrcDefaultStyle  = "sandbag"
	mbrcDefaultLength = 2.4
	mbrcDefaultHeight = 1.1
	mbrcDefaultCurve  = 0.0
	mbrcDefaultSeed   = int64(1)

	mbrcMinCurve = 0.0
	mbrcMaxCurve = 90.0
)

// MeshBarricadeOptions configures BuildMeshBarricade and WriteMeshBarricadeGLB.
type MeshBarricadeOptions struct {
	Style       string
	Length      float64
	Height      float64
	Curve       float64
	BodyColor   string
	AccentColor string
	Seed        int64
}

// DefaultMeshBarricadeOptions returns the default procedural barricade options.
func DefaultMeshBarricadeOptions() MeshBarricadeOptions {
	return MeshBarricadeOptions{
		Style:  mbrcDefaultStyle,
		Length: mbrcDefaultLength,
		Height: mbrcDefaultHeight,
		Curve:  mbrcDefaultCurve,
		Seed:   mbrcDefaultSeed,
	}
}

// MeshBarricadeReport summarizes a BuildMeshBarricade or WriteMeshBarricadeGLB run.
type MeshBarricadeReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Height      float64    `json:"height"`
	Curve       float64    `json:"curve"`
	Seed        int64      `json:"seed"`
	BodyColor   string     `json:"bodyColor"`
	AccentColor string     `json:"accentColor"`
	Parts       int        `json:"parts"`
	Materials   int        `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbrcNormalizedOpts struct {
	style        string
	length       float64
	height       float64
	curveDeg     float64
	curveRad     float64
	bodyHex      string
	accentHex    string
	bodyLinear   [3]float64
	accentLinear [3]float64
	seed         int64
}

func mbrcDefaultColors(style string) (bodyHex, accentHex string) {
	switch style {
	case "sandbag":
		return "#b8a37e", "#6d5a3e"
	case "jersey":
		return "#9ea2a4", "#e5a100"
	case "spikes":
		return "#6b4c32", "#3e4246"
	case "sawhorse":
		return "#2d333b", "#f06a14"
	case "scifi":
		return "#39424e", "#1ec8ff"
	default:
		return "#9ea2a4", "#e5a100"
	}
}

func mbrcNormalizeOptions(opts MeshBarricadeOptions) (mbrcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbrcDefaultStyle
	}
	switch style {
	case "sandbag", "jersey", "spikes", "sawhorse", "scifi":
	default:
		return mbrcNormalizedOpts{}, fmt.Errorf("gen mesh barricade: unknown style %q (want sandbag, jersey, spikes, sawhorse, or scifi)", opts.Style)
	}

	if !mbrcIsFinite(opts.Length) || opts.Length <= 0 {
		return mbrcNormalizedOpts{}, fmt.Errorf("gen mesh barricade: length must be finite and > 0, got %v", opts.Length)
	}
	if !mbrcIsFinite(opts.Height) || opts.Height <= 0 {
		return mbrcNormalizedOpts{}, fmt.Errorf("gen mesh barricade: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbrcIsFinite(opts.Curve) || opts.Curve < mbrcMinCurve || opts.Curve > mbrcMaxCurve {
		return mbrcNormalizedOpts{}, fmt.Errorf("gen mesh barricade: curve must be in [%.0f, %.0f], got %v", mbrcMinCurve, mbrcMaxCurve, opts.Curve)
	}

	defBody, defAccent := mbrcDefaultColors(style)
	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBody
	}
	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = defAccent
	}

	bodyLin, bodyNorm, err := mbrcParseHexRGBLinear(bodyHex)
	if err != nil {
		return mbrcNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	accentLin, accentNorm, err := mbrcParseHexRGBLinear(accentHex)
	if err != nil {
		return mbrcNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mbrcNormalizedOpts{
		style:        style,
		length:       opts.Length,
		height:       opts.Height,
		curveDeg:     opts.Curve,
		curveRad:     opts.Curve * math.Pi / 180.0,
		bodyHex:      bodyNorm,
		accentHex:    accentNorm,
		bodyLinear:   bodyLin,
		accentLinear: accentLin,
		seed:         opts.Seed,
	}, nil
}

// BuildMeshBarricade constructs a deterministic tactical cover / barricade scene model.
func BuildMeshBarricade(opts MeshBarricadeOptions) (*scenemodel.Built, MeshBarricadeReport, error) {
	cfg, err := mbrcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBarricadeReport{}, err
	}

	mapper := mbrcArcMapper{
		length:   cfg.length,
		curveRad: cfg.curveRad,
	}
	rng := mbrcNewRNG(cfg.seed)

	var builtParts []mbrcBuiltPart
	switch cfg.style {
	case "sandbag":
		builtParts = mbrcBuildSandbag(cfg, mapper, rng)
	case "jersey":
		builtParts = mbrcBuildJersey(cfg, mapper)
	case "spikes":
		builtParts = mbrcBuildSpikes(cfg, mapper, rng)
	case "sawhorse":
		builtParts = mbrcBuildSawhorse(cfg, mapper)
	case "scifi":
		builtParts = mbrcBuildSciFi(cfg, mapper)
	}

	// Ground strictly at Y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, bp := range builtParts {
		for _, p := range bp.builder.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shiftY := float32(minY)
		for i := range builtParts {
			pos := builtParts[i].builder.positions
			for j := range pos {
				pos[j].Y -= shiftY
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(builtParts))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i, bp := range builtParts {
		b := bp.builder
		if len(b.positions) == 0 || len(b.indices) == 0 {
			continue
		}
		for _, p := range b.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		totalTris += len(b.indices) / 3

		partID := uint32(i)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   b.indices,
			}),
			MeshID:     partID,
			MaterialID: partID,
			Material:   bp.material,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
	}

	if math.IsInf(bMin[0], 1) {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barricade_" + cfg.style)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBarricadeReport{}, fmt.Errorf("gen mesh barricade: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBarricadeReport{
		Style:       cfg.style,
		Length:      cfg.length,
		Height:      cfg.height,
		Curve:       cfg.curveDeg,
		Seed:        cfg.seed,
		BodyColor:   cfg.bodyHex,
		AccentColor: cfg.accentHex,
		Parts:       len(parts),
		Materials:   len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		BoundsMin:   mbrcCleanVec3(bMin),
		BoundsMax:   mbrcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBarricadeGLB generates a procedural barricade mesh and writes it atomically to outPath.
func WriteMeshBarricadeGLB(outPath string, opts MeshBarricadeOptions) (MeshBarricadeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBarricadeReport{}, errors.New("gen mesh barricade: output path is required")
	}

	built, rep, err := BuildMeshBarricade(opts)
	if err != nil {
		return MeshBarricadeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBarricadeReport{}, fmt.Errorf("gen mesh barricade: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBarricadeReport{}, fmt.Errorf("gen mesh barricade: mkdir: %w", err)
	}
	if err := mbrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBarricadeReport{}, fmt.Errorf("gen mesh barricade: write output: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Arc curvature mapping ---

type mbrcArcMapper struct {
	length   float64
	curveRad float64
}

func (m mbrcArcMapper) MapPoint(s, y, d float64) [3]float64 {
	if m.curveRad <= 1e-7 {
		return [3]float64{s, y, d}
	}
	radius := m.length / m.curveRad
	phi := s / radius
	r := radius + d
	return [3]float64{
		r * math.Sin(phi),
		y,
		r*math.Cos(phi) - radius,
	}
}

func (m mbrcArcMapper) mapNormal(s, nx, ny, nz float64) [3]float64 {
	if m.curveRad <= 1e-7 {
		return mbrcNorm3(nx, ny, nz)
	}
	radius := m.length / m.curveRad
	phi := s / radius
	c, sn := math.Cos(phi), math.Sin(phi)
	return mbrcNorm3(nx*c+nz*sn, ny, -nx*sn+nz*c)
}

// --- Geometry builder ---

type mbrcBuiltPart struct {
	material scenemodel.Material
	builder  *mbrcMeshBuilder
}

type mbrcMeshBuilder struct {
	mapper    mbrcArcMapper
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mbrcNewBuilder(mapper mbrcArcMapper) *mbrcMeshBuilder {
	return &mbrcMeshBuilder{mapper: mapper}
}

func (b *mbrcMeshBuilder) addVertexWorld(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mbrcMeshBuilder) addQuadWorld(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	n := mbrcTriNormal(p0, p1, p2)
	i0 := b.addVertexWorld(p0, n, u0, v0)
	i1 := b.addVertexWorld(p1, n, u1, v0)
	i2 := b.addVertexWorld(p2, n, u1, v1)
	i3 := b.addVertexWorld(p3, n, u0, v1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mbrcMeshBuilder) addQuadLocal(l0, l1, l2, l3 [3]float64, u0, v0, u1, v1 float64) {
	b.addQuadWorld(
		b.mapper.MapPoint(l0[0], l0[1], l0[2]),
		b.mapper.MapPoint(l1[0], l1[1], l1[2]),
		b.mapper.MapPoint(l2[0], l2[1], l2[2]),
		b.mapper.MapPoint(l3[0], l3[1], l3[2]),
		u0, v0, u1, v1,
	)
}

// addBox adds a closed axis-aligned box in local (s, y, d) space, subdivided along s so it curves cleanly.
func (b *mbrcMeshBuilder) AddBox(s0, s1, y0, y1, d0, d1 float64, segS int) {
	if s1 <= s0 || y1 <= y0 || d1 <= d0 {
		return
	}
	if segS < 1 {
		segS = 1
	}
	w := s1 - s0
	h := y1 - y0
	depth := d1 - d0

	for i := 0; i < segS; i++ {
		t0 := float64(i) / float64(segS)
		t1 := float64(i+1) / float64(segS)
		sa := s0 + t0*w
		sb := s0 + t1*w
		u0 := t0 * w
		u1 := t1 * w

		// Front (+d)
		b.addQuadLocal([3]float64{sa, y0, d1}, [3]float64{sb, y0, d1}, [3]float64{sb, y1, d1}, [3]float64{sa, y1, d1}, u0, 0, u1, h)
		// Back (-d)
		b.addQuadLocal([3]float64{sb, y0, d0}, [3]float64{sa, y0, d0}, [3]float64{sa, y1, d0}, [3]float64{sb, y1, d0}, u0, 0, u1, h)
		// Top (+y)
		b.addQuadLocal([3]float64{sa, y1, d1}, [3]float64{sb, y1, d1}, [3]float64{sb, y1, d0}, [3]float64{sa, y1, d0}, u0, 0, u1, depth)
		// Bottom (-y)
		b.addQuadLocal([3]float64{sa, y0, d0}, [3]float64{sb, y0, d0}, [3]float64{sb, y0, d1}, [3]float64{sa, y0, d1}, u0, 0, u1, depth)
	}
	// Left cap (-s)
	b.addQuadLocal([3]float64{s0, y0, d0}, [3]float64{s0, y0, d1}, [3]float64{s0, y1, d1}, [3]float64{s0, y1, d0}, 0, 0, depth, h)
	// Right cap (+s)
	b.addQuadLocal([3]float64{s1, y0, d1}, [3]float64{s1, y0, d0}, [3]float64{s1, y1, d0}, [3]float64{s1, y1, d1}, 0, 0, depth, h)
}

// addExtrudedProfile extrudes a closed 2D profile of (d, y) vertices along s in [s0, s1].
// Profile points must be ordered counter-clockwise in the (d, y) plane so that viewing from +s
// gives outward side normals.
func (b *mbrcMeshBuilder) addExtrudedProfile(profile [][2]float64, s0, s1 float64, segS int, capStart, capEnd bool) {
	n := len(profile)
	if n < 3 || s1 <= s0 {
		return
	}
	if segS < 1 {
		segS = 1
	}

	// Compute cumulative perimeter for clean V coordinates.
	perim := make([]float64, n+1)
	for i := 0; i < n; i++ {
		p := profile[i]
		q := profile[(i+1)%n]
		perim[i+1] = perim[i] + math.Hypot(q[0]-p[0], q[1]-p[1])
	}

	w := s1 - s0
	for seg := 0; seg < segS; seg++ {
		t0 := float64(seg) / float64(segS)
		t1 := float64(seg+1) / float64(segS)
		sa := s0 + t0*w
		sb := s0 + t1*w
		u0 := t0 * w
		u1 := t1 * w
		for i := 0; i < n; i++ {
			p := profile[i]
			q := profile[(i+1)%n]
			// Outward normal for CCW (d, y) extruded along +s:
			// edge in (d, y) is (dq, dy), tangent along +s is (1, 0, 0).
			// (sb-sa, 0, 0) x (0, qy-py, qd-pd) = (0, -(qd-pd), qy-py) -> outward in (y, d).
			b.addQuadLocal(
				[3]float64{sa, p[1], p[0]},
				[3]float64{sb, p[1], p[0]},
				[3]float64{sb, q[1], q[0]},
				[3]float64{sa, q[1], q[0]},
				u0, perim[i], u1, perim[i+1],
			)
		}
	}

	// Centroid for convex/star-shaped end cap fan.
	var cd, cy float64
	for _, p := range profile {
		cd += p[0]
		cy += p[1]
	}
	cd /= float64(n)
	cy /= float64(n)

	if capStart {
		nStart := b.mapper.mapNormal(s0, -1, 0, 0)
		cWorld := b.mapper.MapPoint(s0, cy, cd)
		cIdx := b.addVertexWorld(cWorld, nStart, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, p := range profile {
			ring[i] = b.addVertexWorld(b.mapper.MapPoint(s0, p[1], p[0]), nStart, p[0], p[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			b.indices = append(b.indices, cIdx, ring[i], ring[j])
		}
	}
	if capEnd {
		nEnd := b.mapper.mapNormal(s1, 1, 0, 0)
		cWorld := b.mapper.MapPoint(s1, cy, cd)
		cIdx := b.addVertexWorld(cWorld, nEnd, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, p := range profile {
			ring[i] = b.addVertexWorld(b.mapper.MapPoint(s1, p[1], p[0]), nEnd, p[0], p[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			b.indices = append(b.indices, cIdx, ring[j], ring[i])
		}
	}
}

// addTaperedCylinder adds a cylinder/frustum/cone between local (s, y, d) points p0 and p1.
func (b *mbrcMeshBuilder) AddTaperedCylinder(p0, p1 [3]float64, r0, r1 float64, sides, segs int, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	if segs < 1 {
		segs = 1
	}
	ax := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	axLen := math.Sqrt(ax[0]*ax[0] + ax[1]*ax[1] + ax[2]*ax[2])
	if axLen <= 1e-9 {
		return
	}
	dir := [3]float64{ax[0] / axLen, ax[1] / axLen, ax[2] / axLen}

	// Construct orthonormal basis (uAxis, vAxis) perpendicular to dir.
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mbrcNorm3Arr(mbrcCross3(ref, dir))
	vAxis := mbrcNorm3Arr(mbrcCross3(dir, uAxis))

	ringPts := make([][][3]float64, segs+1)
	for k := 0; k <= segs; k++ {
		t := float64(k) / float64(segs)
		r := r0 + (r1-r0)*t
		cx := p0[0] + ax[0]*t
		cy := p0[1] + ax[1]*t
		cz := p0[2] + ax[2]*t
		ring := make([][3]float64, sides)
		for i := 0; i < sides; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ls := cx + r*(ca*uAxis[0]+sa*vAxis[0])
			ly := cy + r*(ca*uAxis[1]+sa*vAxis[1])
			ld := cz + r*(ca*uAxis[2]+sa*vAxis[2])
			ring[i] = b.mapper.MapPoint(ls, ly, ld)
		}
		ringPts[k] = ring
	}

	for k := 0; k < segs; k++ {
		v0 := float64(k) / float64(segs) * axLen
		v1 := float64(k+1) / float64(segs) * axLen
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			u0 := float64(i) / float64(sides)
			u1 := float64(i+1) / float64(sides)
			// Outward normal: dir x radial = tangent, so (ring[k][i], ring[k][j], ring[k+1][j], ring[k+1][i]) is CCW outward.
			b.addQuadWorld(ringPts[k][i], ringPts[k][j], ringPts[k+1][j], ringPts[k+1][i], u0, v0, u1, v1)
		}
	}

	if cap0 && r0 > 1e-6 {
		cWorld := b.mapper.MapPoint(p0[0], p0[1], p0[2])
		nCap := b.mapper.mapNormal(p0[0], -dir[0], -dir[1], -dir[2])
		cIdx := b.addVertexWorld(cWorld, nCap, 0.5, 0.5)
		ringIdx := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(sides)
			ringIdx[i] = b.addVertexWorld(ringPts[0][i], nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ringIdx[j], ringIdx[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cWorld := b.mapper.MapPoint(p1[0], p1[1], p1[2])
		nCap := b.mapper.mapNormal(p1[0], dir[0], dir[1], dir[2])
		cIdx := b.addVertexWorld(cWorld, nCap, 0.5, 0.5)
		ringIdx := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(sides)
			ringIdx[i] = b.addVertexWorld(ringPts[segs][i], nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ringIdx[i], ringIdx[j])
		}
	}
}

// --- Style 1: Sandbag defensive wall ---

func mbrcBuildSandbag(cfg mbrcNormalizedOpts, mapper mbrcArcMapper, rng *mbrcRNG) []mbrcBuiltPart {
	bodyB := mbrcNewBuilder(mapper)
	accentB := mbrcNewBuilder(mapper)

	rows := max(3, int(math.Round(cfg.height/0.175)))
	bagH := cfg.height / float64(rows)
	baseDepth := mbrcClamp(cfg.height*0.36, 0.24, 0.48)
	topDepth := baseDepth * 0.78
	cols := max(2, int(math.Round(cfg.length/0.46)))
	bagL := cfg.length / float64(cols)

	for r := 0; r < rows; r++ {
		fracY := 0.0
		if rows > 1 {
			fracY = float64(r) / float64(rows-1)
		}
		rowDepth := baseDepth + (topDepth-baseDepth)*fracY
		// Slight overlap vertically so stacked bags seat tightly without air gaps.
		halfH := bagH * 0.54
		centerY := (float64(r) + 0.5) * bagH
		if r == 0 {
			centerY = halfH
		}

		stagger := r%2 == 1
		if !stagger {
			for c := 0; c < cols; c++ {
				sCenter := -cfg.length*0.5 + (float64(c)+0.5)*bagL
				mbrcAddSingleSandbag(bodyB, accentB, sCenter, centerY, bagL*0.515, halfH, rowDepth*0.5, r == 0, rng)
			}
		} else {
			// Half-bags on both ends + full staggered bags in between keeps wall ends clean.
			mbrcAddSingleSandbag(bodyB, accentB, -cfg.length*0.5+bagL*0.25, centerY, bagL*0.265, halfH, rowDepth*0.5, false, rng)
			for c := 0; c < cols-1; c++ {
				sCenter := -cfg.length*0.5 + (float64(c)+1.0)*bagL
				mbrcAddSingleSandbag(bodyB, accentB, sCenter, centerY, bagL*0.515, halfH, rowDepth*0.5, false, rng)
			}
			mbrcAddSingleSandbag(bodyB, accentB, cfg.length*0.5-bagL*0.25, centerY, bagL*0.265, halfH, rowDepth*0.5, false, rng)
		}
	}

	bodyMat := scenemodel.Material{
		Name:      "barricade_burlap",
		BaseColor: math3d.Vec4{X: float32(cfg.bodyLinear[0]), Y: float32(cfg.bodyLinear[1]), Z: float32(cfg.bodyLinear[2]), W: 1.0},
		Roughness: 0.92,
		Metallic:  0.0,
	}
	accentMat := scenemodel.Material{
		Name:      "barricade_ties",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	return []mbrcBuiltPart{
		{material: bodyMat, builder: bodyB},
		{material: accentMat, builder: accentB},
	}
}

func mbrcAddSingleSandbag(bodyB, accentB *mbrcMeshBuilder, sCenter, yCenter, halfL, halfH, halfD float64, bottomRow bool, rng *mbrcRNG) {
	yaw := (rng.Float64() - 0.5) * 0.08
	roll := (rng.Float64() - 0.5) * 0.04
	if bottomRow {
		roll = 0
	}
	dOff := (rng.Float64() - 0.5) * (halfD * 0.14)
	sag := 0.012 + rng.Float64()*0.016

	const segU = 10
	const segV = 8

	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cosR, sinR := math.Cos(roll), math.Sin(roll)

	evalLocal := func(u, v float64) [3]float64 {
		// u in [0, 1] along bag length; v in [0, 1] around cross-section.
		t := 2.0*u - 1.0 // [-1, 1]
		ang := 2.0 * math.Pi * v

		// Pillowed longitudinal profile: swells in middle, pinches at ends like a tied sack.
		absT := math.Abs(t)
		endPinch := math.Sqrt(math.Max(0.0, 1.0-absT*absT*0.92))
		// Flatten height more sharply at the stitched/tied ends than width.
		hScale := math.Pow(math.Max(0.0, 1.0-absT*absT), 0.55)
		dScale := 0.25 + 0.75*endPinch

		// Superellipse cross-section for flat top/bottom contact and rounded sides.
		ca, sa := math.Cos(ang), math.Sin(ang)
		ld := mbrcSignedPow(ca, 0.72) * halfD * dScale
		ly := mbrcSignedPow(sa, 0.68) * halfH * hScale
		ls := t * halfL

		// Subtle organic sag in the middle of the bag (disabled on bottom surface of ground row).
		sagOffset := -sag * halfH * (1.0 - t*t)
		if bottomRow && ly < 0 {
			sagOffset = 0
		}
		ly += sagOffset

		// Roll around local d axis (s-y plane) and yaw around y axis (s-d plane).
		rs := ls*cosR - ly*sinR
		ry := ls*sinR + ly*cosR
		ys := rs*cosY + ld*sinY
		yd := -rs*sinY + ld*cosY

		wy := yCenter + ry
		if bottomRow && wy < 0 {
			wy = 0
		}
		return [3]float64{sCenter + ys, wy, dOff + yd}
	}

	gridPos := make([][][3]float64, segU+1)
	for iu := 0; iu <= segU; iu++ {
		u := float64(iu) / float64(segU)
		gridPos[iu] = make([][3]float64, segV+1)
		for iv := 0; iv <= segV; iv++ {
			v := float64(iv) / float64(segV)
			lp := evalLocal(u, v)
			gridPos[iu][iv] = bodyB.mapper.MapPoint(lp[0], lp[1], lp[2])
		}
	}

	// Build smooth per-vertex outward normals using central differences on the grid.
	gridNorm := make([][][3]float64, segU+1)
	for iu := 0; iu <= segU; iu++ {
		gridNorm[iu] = make([][3]float64, segV+1)
		iu0 := max(0, iu-1)
		iu1 := min(segU, iu+1)
		for iv := 0; iv <= segV; iv++ {
			ivPrev := (iv - 1 + segV) % segV
			ivNext := (iv + 1) % segV
			pu := mbrcSub3(gridPos[iu1][iv], gridPos[iu0][iv])
			pv := mbrcSub3(gridPos[iu][ivNext], gridPos[iu][ivPrev])
			// At u=0..1 (s increases) and v=0..1 (d->y CCW around +s), pu x pv points outward.
			n := mbrcCross3(pu, pv)
			if mbrcLen3(n) <= 1e-10 {
				// Pole fallback along ±s.
				if iu == 0 {
					n = bodyB.mapper.mapNormal(sCenter, -1, 0, 0)
				} else {
					n = bodyB.mapper.mapNormal(sCenter, 1, 0, 0)
				}
			} else {
				n = mbrcNorm3Arr(n)
			}
			gridNorm[iu][iv] = n
		}
	}

	baseIdx := uint32(len(bodyB.positions))
	stride := uint32(segV + 1)
	for iu := 0; iu <= segU; iu++ {
		u := float64(iu) / float64(segU)
		for iv := 0; iv <= segV; iv++ {
			v := float64(iv) / float64(segV)
			bodyB.addVertexWorld(gridPos[iu][iv], gridNorm[iu][iv], u, v)
		}
	}
	for iu := 0; iu < segU; iu++ {
		for iv := 0; iv < segV; iv++ {
			i00 := baseIdx + uint32(iu)*stride + uint32(iv)
			i10 := baseIdx + uint32(iu+1)*stride + uint32(iv)
			i01 := baseIdx + uint32(iu)*stride + uint32(iv+1)
			i11 := baseIdx + uint32(iu+1)*stride + uint32(iv+1)
			bodyB.indices = append(bodyB.indices, i00, i10, i11, i00, i11, i01)
		}
	}

	// Add pinched end-tie cuffs in the accent material at both ends of the sandbag.
	cuffR := math.Min(halfH, halfD) * 0.34
	cuffLen := math.Min(halfL*0.12, 0.025)
	for _, sign := range []float64{-1.0, 1.0} {
		endS := sCenter + sign*(halfL*0.88)
		p0 := [3]float64{endS - cuffLen*0.5, yCenter, dOff}
		p1 := [3]float64{endS + cuffLen*0.5, yCenter, dOff}
		accentB.AddTaperedCylinder(p0, p1, cuffR, cuffR, 8, 1, true, true)
	}
}

// --- Style 2: New Jersey concrete highway/military traffic barrier ---

func mbrcBuildJersey(cfg mbrcNormalizedOpts, mapper mbrcArcMapper) []mbrcBuiltPart {
	bodyB := mbrcNewBuilder(mapper)
	accentB := mbrcNewBuilder(mapper)

	h := cfg.height
	l := cfg.length
	bw := mbrcClamp(h*0.28, 0.18, 0.42) // flared bottom foot half-width
	mw := bw * 0.54                     // mid-slope shoulder half-width
	tw := bw * 0.30                     // upper tapered wall half-width
	cw := bw * 0.24                     // chamfered crown half-width
	slotH := h * 0.11                   // bottom forklift/drainage slot height

	segS := max(8, int(math.Round(l*8)))

	// Continuous upper concrete body above the forklift slots (y from slotH to h).
	upperProfile := [][2]float64{
		{bw, slotH},
		{mw, h * 0.34},
		{tw, h * 0.95},
		{cw, h},
		{-cw, h},
		{-tw, h * 0.95},
		{-mw, h * 0.34},
		{-bw, slotH},
	}
	bodyB.addExtrudedProfile(upperProfile, -l*0.5, l*0.5, segS, true, true)

	// Bottom foot split into 3 solid segments creating 2 open forklift slots at ±26% of length.
	footProfile := [][2]float64{
		{bw, 0},
		{bw, slotH},
		{-bw, slotH},
		{-bw, 0},
	}
	slotHalf := mbrcClamp(l*0.065, 0.06, 0.18)
	slotCenter := l * 0.26
	if slotCenter-slotHalf > -l*0.48 && slotCenter+slotHalf < l*0.48 {
		bodyB.addExtrudedProfile(footProfile, -l*0.5, -slotCenter-slotHalf, max(2, segS/4), true, true)
		bodyB.addExtrudedProfile(footProfile, -slotCenter+slotHalf, slotCenter-slotHalf, max(4, segS/2), true, true)
		bodyB.addExtrudedProfile(footProfile, slotCenter+slotHalf, l*0.5, max(2, segS/4), true, true)
	} else {
		bodyB.addExtrudedProfile(footProfile, -l*0.5, l*0.5, segS, true, true)
	}

	// Painted hazard stripe band submesh along both upper tapered faces + top center reflector.
	yBot := h * 0.68
	yTop := h * 0.86
	dAtY := func(y float64) float64 {
		t := (y - h*0.34) / (h*0.95 - h*0.34)
		return mw + (tw-mw)*t
	}
	dBot := dAtY(yBot)
	dTop := dAtY(yTop)
	proud := 0.005

	stripeCount := max(3, int(math.Round(l/0.45)))
	stripeStep := (l * 0.92) / float64(stripeCount)
	stripeW := stripeStep * 0.56
	for i := 0; i < stripeCount; i++ {
		sc := -l*0.46 + (float64(i)+0.5)*stripeStep
		sa, sb := sc-stripeW*0.5, sc+stripeW*0.5
		// Front (+d) raised stripe slab
		frontProf := [][2]float64{
			{dBot, yBot},
			{dBot + proud, yBot},
			{dTop + proud, yTop},
			{dTop, yTop},
		}
		accentB.addExtrudedProfile(frontProf, sa, sb, 2, true, true)

		// Back (-d) raised stripe slab
		backProf := [][2]float64{
			{-dBot - proud, yBot},
			{-dBot, yBot},
			{-dTop, yTop},
			{-dTop - proud, yTop},
		}
		accentB.addExtrudedProfile(backProf, sa, sb, 2, true, true)
	}

	// Top crown hazard reflector marker.
	refW := mbrcClamp(l*0.05, 0.06, 0.14)
	accentB.AddBox(-refW*0.5, refW*0.5, h, h+0.025, -cw*0.55, cw*0.55, 1)

	bodyMat := scenemodel.Material{
		Name:      "barricade_concrete",
		BaseColor: math3d.Vec4{X: float32(cfg.bodyLinear[0]), Y: float32(cfg.bodyLinear[1]), Z: float32(cfg.bodyLinear[2]), W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	accentMat := scenemodel.Material{
		Name:      "barricade_hazard_paint",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Roughness: 0.52,
		Metallic:  0.05,
	}
	return []mbrcBuiltPart{
		{material: bodyMat, builder: bodyB},
		{material: accentMat, builder: accentB},
	}
}

// --- Style 3: Medieval/survival wooden cheval-de-frise ---

func mbrcBuildSpikes(cfg mbrcNormalizedOpts, mapper mbrcArcMapper, rng *mbrcRNG) []mbrcBuiltPart {
	bodyB := mbrcNewBuilder(mapper)
	accentB := mbrcNewBuilder(mapper)

	h := cfg.height
	l := cfg.length
	beamY := h * 0.46
	beamR := mbrcClamp(h*0.085, 0.045, 0.12)
	beamSegs := max(8, int(math.Round(l*6)))

	// Heavy horizontal octagonal main timber beam.
	bodyB.AddTaperedCylinder(
		[3]float64{-l * 0.5, beamY, 0},
		[3]float64{l * 0.5, beamY, 0},
		beamR, beamR, 8, beamSegs, true, true,
	)

	// Forged iron end-cap reinforcement bands.
	bandW := mbrcClamp(beamR*0.65, 0.03, 0.07)
	accentB.AddTaperedCylinder(
		[3]float64{-l*0.5 + 0.01, beamY, 0},
		[3]float64{-l*0.5 + 0.01 + bandW, beamY, 0},
		beamR*1.08, beamR*1.08, 8, 1, true, true,
	)
	accentB.AddTaperedCylinder(
		[3]float64{l*0.5 - 0.01 - bandW, beamY, 0},
		[3]float64{l*0.5 - 0.01, beamY, 0},
		beamR*1.08, beamR*1.08, 8, 1, true, true,
	)

	// X-crossed sharpened defensive stakes along the beam.
	nPairs := max(3, int(math.Round(l/0.36)))
	stakeR := mbrcClamp(beamR*0.48, 0.022, 0.058)
	spreadD := h * 0.44

	for i := 0; i < nPairs; i++ {
		t := 0.5
		if nPairs > 1 {
			t = float64(i) / float64(nPairs-1)
		}
		sc := -l*0.43 + t*(l*0.86)

		// Iron binding strap around main beam at each stake junction.
		accentB.AddTaperedCylinder(
			[3]float64{sc - bandW*0.45, beamY, 0},
			[3]float64{sc + bandW*0.45, beamY, 0},
			beamR*1.12, beamR*1.12, 8, 1, true, true,
		)

		for _, dirSign := range []float64{1.0, -1.0} {
			sOff := dirSign * stakeR * 0.85
			dJitter := (rng.Float64() - 0.5) * (spreadD * 0.14)
			hJitter := (rng.Float64() - 0.5) * (h * 0.06)
			tipY := mbrcClamp(h+hJitter, h*0.88, h*1.05)

			foot := [3]float64{sc + sOff, 0.0, -dirSign * (spreadD + dJitter)}
			tip := [3]float64{sc + sOff, tipY, dirSign * (spreadD + dJitter)}

			// Split stake into cylindrical shaft (84%) + sharpened conical point (16%).
			mid := [3]float64{
				foot[0] + (tip[0]-foot[0])*0.84,
				foot[1] + (tip[1]-foot[1])*0.84,
				foot[2] + (tip[2]-foot[2])*0.84,
			}
			bodyB.AddTaperedCylinder(foot, mid, stakeR, stakeR*0.88, 6, 1, true, false)
			bodyB.AddTaperedCylinder(mid, tip, stakeR*0.88, 0.004, 6, 1, false, true)
		}
	}

	bodyMat := scenemodel.Material{
		Name:      "barricade_timber",
		BaseColor: math3d.Vec4{X: float32(cfg.bodyLinear[0]), Y: float32(cfg.bodyLinear[1]), Z: float32(cfg.bodyLinear[2]), W: 1.0},
		Roughness: 0.86,
		Metallic:  0.0,
	}
	accentMat := scenemodel.Material{
		Name:      "barricade_iron",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Roughness: 0.44,
		Metallic:  0.82,
	}
	return []mbrcBuiltPart{
		{material: bodyMat, builder: bodyB},
		{material: accentMat, builder: accentB},
	}
}

// --- Style 4: Urban police/construction sawhorse riot barricade ---

func mbrcBuildSawhorse(cfg mbrcNormalizedOpts, mapper mbrcArcMapper) []mbrcBuiltPart {
	bodyB := mbrcNewBuilder(mapper)
	accentB := mbrcNewBuilder(mapper)
	beaconB := mbrcNewBuilder(mapper)

	h := cfg.height
	l := cfg.length
	segS := max(8, int(math.Round(l*8)))

	// A-frame legs spaced along length.
	nFrames := max(2, int(math.Round(l/1.4))+1)
	legSpread := mbrcClamp(h*0.32, 0.22, 0.45)
	legR := mbrcClamp(h*0.024, 0.016, 0.036)
	footH := 0.025
	topY := h * 0.90

	for i := 0; i < nFrames; i++ {
		t := 0.5
		if nFrames > 1 {
			t = float64(i) / float64(nFrames-1)
		}
		sc := -l*0.43 + t*(l*0.86)

		// Front and rear angled A-frame legs.
		bodyB.AddTaperedCylinder([3]float64{sc, footH, legSpread}, [3]float64{sc, topY, 0.025}, legR, legR, 6, 1, true, true)
		bodyB.AddTaperedCylinder([3]float64{sc, footH, -legSpread}, [3]float64{sc, topY, -0.025}, legR, legR, 6, 1, true, true)

		// Grounded foot pads at Y = 0.
		padHalf := legR * 2.2
		bodyB.AddBox(sc-padHalf, sc+padHalf, 0, footH, legSpread-padHalf, legSpread+padHalf, 1)
		bodyB.AddBox(sc-padHalf, sc+padHalf, 0, footH, -legSpread-padHalf, -legSpread+padHalf, 1)

		// Top A-frame hinge yoke.
		bodyB.AddBox(sc-legR*1.4, sc+legR*1.4, topY-legR, topY+legR*1.2, -0.045, 0.045, 1)

		// Horizontal lower spreader bar connecting the two legs.
		braceY := h * 0.24
		braceD := legSpread * (1.0 - (braceY-footH)/(topY-footH))
		bodyB.AddTaperedCylinder([3]float64{sc, braceY, -braceD}, [3]float64{sc, braceY, braceD}, legR*0.75, legR*0.75, 6, 1, true, true)
	}

	// Horizontal warning planks (upper main board and lower board).
	upperY0, upperY1 := h*0.64, h*0.88
	lowerY0, lowerY1 := h*0.30, h*0.44
	plankHalfD := 0.024
	bodyB.AddBox(-l*0.5, l*0.5, upperY0, upperY1, -plankHalfD, plankHalfD, segS)
	bodyB.AddBox(-l*0.5, l*0.5, lowerY0, lowerY1, -plankHalfD*0.9, plankHalfD*0.9, segS)

	// Alternating hazard warning stripe panels on front and back of both planks.
	stripeCount := max(4, int(math.Round(l/0.35)))
	step := (l * 0.94) / float64(stripeCount)
	stripeW := step * 0.54
	proud := 0.004
	for i := 0; i < stripeCount; i++ {
		sc := -l*0.47 + (float64(i)+0.5)*step
		sa, sb := sc-stripeW*0.5, sc+stripeW*0.5
		accentB.AddBox(sa, sb, upperY0+0.006, upperY1-0.006, plankHalfD, plankHalfD+proud, 2)
		accentB.AddBox(sa, sb, upperY0+0.006, upperY1-0.006, -plankHalfD-proud, -plankHalfD, 2)
		accentB.AddBox(sa, sb, lowerY0+0.005, lowerY1-0.005, plankHalfD*0.9, plankHalfD*0.9+proud, 2)
		accentB.AddBox(sa, sb, lowerY0+0.005, lowerY1-0.005, -plankHalfD*0.9-proud, -plankHalfD*0.9, 2)
	}

	// Top hazard beacon lights mounted near both ends of the upper rail.
	beaconR := mbrcClamp(h*0.036, 0.025, 0.05)
	beaconBaseH := h * 0.035
	beaconLensH := h - upperY1 - beaconBaseH
	if beaconLensH < 0.03 {
		beaconLensH = 0.03
	}
	for _, sign := range []float64{-1.0, 1.0} {
		bs := sign * l * 0.38
		bodyB.AddTaperedCylinder(
			[3]float64{bs, upperY1, 0},
			[3]float64{bs, upperY1 + beaconBaseH, 0},
			beaconR*1.15, beaconR*1.05, 10, 1, true, true,
		)
		beaconB.AddTaperedCylinder(
			[3]float64{bs, upperY1 + beaconBaseH, 0},
			[3]float64{bs, upperY1 + beaconBaseH + beaconLensH, 0},
			beaconR, beaconR*0.82, 10, 1, true, true,
		)
	}

	bodyMat := scenemodel.Material{
		Name:      "barricade_frame",
		BaseColor: math3d.Vec4{X: float32(cfg.bodyLinear[0]), Y: float32(cfg.bodyLinear[1]), Z: float32(cfg.bodyLinear[2]), W: 1.0},
		Roughness: 0.48,
		Metallic:  0.60,
	}
	accentMat := scenemodel.Material{
		Name:      "barricade_stripes",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Roughness: 0.38,
		Metallic:  0.08,
	}
	beaconMat := scenemodel.Material{
		Name:      "barricade_beacon",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Emissive:  math3d.Vec3{X: float32(cfg.accentLinear[0] * 1.4), Y: float32(cfg.accentLinear[1] * 1.4), Z: float32(cfg.accentLinear[2] * 1.4)},
		Roughness: 0.18,
		Metallic:  0.05,
	}
	return []mbrcBuiltPart{
		{material: bodyMat, builder: bodyB},
		{material: accentMat, builder: accentB},
		{material: beaconMat, builder: beaconB},
	}
}

// --- Style 5: Futuristic deployable tactical ballistic cover + energy shield ---

func mbrcBuildSciFi(cfg mbrcNormalizedOpts, mapper mbrcArcMapper) []mbrcBuiltPart {
	bodyB := mbrcNewBuilder(mapper)
	emitterB := mbrcNewBuilder(mapper)
	shieldB := mbrcNewBuilder(mapper)

	h := cfg.height
	l := cfg.length
	segS := max(10, int(math.Round(l*8)))

	lowerH := h * 0.58
	plateProfile := [][2]float64{
		{0.15, 0.0},
		{0.15, 0.06 * h},
		{0.11, 0.14 * h},
		{0.05, lowerH},
		{-0.04, lowerH},
		{-0.09, 0.14 * h},
		{-0.11, 0.06 * h},
		{-0.11, 0.0},
	}
	bodyB.addExtrudedProfile(plateProfile, -l*0.5, l*0.5, segS, true, true)

	// Vertical armored rib pilasters & stabilizing rear struts.
	nRibs := max(2, int(math.Round(l/1.1))+1)
	ribHalfW := mbrcClamp(l*0.026, 0.032, 0.065)
	strutR := mbrcClamp(h*0.026, 0.018, 0.038)
	rearFootD := -mbrcClamp(h*0.34, 0.24, 0.45)

	for i := 0; i < nRibs; i++ {
		t := 0.5
		if nRibs > 1 {
			t = float64(i) / float64(nRibs-1)
		}
		sc := -l*0.46 + t*(l*0.92)

		// Armored vertical pylon framing the shield.
		pylonH := h * 0.94
		bodyB.AddBox(sc-ribHalfW, sc+ribHalfW, 0, lowerH*1.02, -0.06, 0.14, 1)
		bodyB.AddBox(sc-ribHalfW*0.75, sc+ribHalfW*0.75, lowerH, pylonH, -0.045, 0.065, 1)

		// Stabilizing rear strut + grounded rear foot pad.
		bodyB.AddTaperedCylinder(
			[3]float64{sc, lowerH * 0.80, -0.02},
			[3]float64{sc, 0.03, rearFootD},
			strutR, strutR*1.15, 6, 1, true, true,
		)
		bodyB.AddBox(sc-ribHalfW*1.1, sc+ribHalfW*1.1, 0, 0.035, rearFootD-0.06, rearFootD+0.06, 1)

		// Glowing emitter node on top of each pylon.
		emitterB.AddBox(sc-ribHalfW*0.45, sc+ribHalfW*0.45, pylonH, pylonH+0.025, -0.025, 0.035, 1)
	}

	// Continuous glowing projector emitter strip along top lip of the armored lower plate.
	emitterB.AddBox(-l*0.48, l*0.48, lowerH, lowerH+0.025, -0.022, 0.032, segS)

	// Translucent/emissive upper energy shield panel spanning between outer pylons.
	shieldB.AddBox(-l*0.46, l*0.46, lowerH+0.02, h, -0.010, 0.010, segS)

	bodyMat := scenemodel.Material{
		Name:      "barricade_armor",
		BaseColor: math3d.Vec4{X: float32(cfg.bodyLinear[0]), Y: float32(cfg.bodyLinear[1]), Z: float32(cfg.bodyLinear[2]), W: 1.0},
		Roughness: 0.36,
		Metallic:  0.82,
	}
	emitterMat := scenemodel.Material{
		Name:      "barricade_emitter",
		BaseColor: math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 1.0},
		Emissive:  math3d.Vec3{X: float32(cfg.accentLinear[0] * 1.1), Y: float32(cfg.accentLinear[1] * 1.1), Z: float32(cfg.accentLinear[2] * 1.1)},
		Roughness: 0.25,
		Metallic:  0.30,
	}
	shieldMat := scenemodel.Material{
		Name:        "barricade_energy_shield",
		BaseColor:   math3d.Vec4{X: float32(cfg.accentLinear[0]), Y: float32(cfg.accentLinear[1]), Z: float32(cfg.accentLinear[2]), W: 0.45},
		Emissive:    math3d.Vec3{X: float32(cfg.accentLinear[0] * 1.5), Y: float32(cfg.accentLinear[1] * 1.5), Z: float32(cfg.accentLinear[2] * 1.5)},
		Roughness:   0.12,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	return []mbrcBuiltPart{
		{material: bodyMat, builder: bodyB},
		{material: emitterMat, builder: emitterB},
		{material: shieldMat, builder: shieldB},
	}
}

// --- Deterministic PRNG & math utilities ---

type mbrcRNG struct {
	state uint64
}

func mbrcNewRNG(seed int64) *mbrcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbrcRNG{state: s}
}

func (r *mbrcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbrcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbrcSignedPow(v, p float64) float64 {
	if v < 0 {
		return -math.Pow(-v, p)
	}
	return math.Pow(v, p)
}

func mbrcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbrcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbrcLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mbrcNorm3(x, y, z float64) [3]float64 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{x / l, y / l, z / l}
}

func mbrcNorm3Arr(v [3]float64) [3]float64 {
	return mbrcNorm3(v[0], v[1], v[2])
}

func mbrcTriNormal(p0, p1, p2 [3]float64) [3]float64 {
	e1 := mbrcSub3(p1, p0)
	e2 := mbrcSub3(p2, p0)
	return mbrcNorm3Arr(mbrcCross3(e1, e2))
}

func mbrcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbrcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbrcCleanZero(v[0]), mbrcCleanZero(v[1]), mbrcCleanZero(v[2])}
}

func mbrcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrcParseHexRGBLinear(raw string) ([3]float64, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mbrcSRGBToLinear(float64(r) / 255.0),
		mbrcSRGBToLinear(float64(g) / 255.0),
		mbrcSRGBToLinear(float64(b) / 255.0),
	}, "#" + strings.ToLower(s), nil
}

func mbrcSRGBToLinear(c float64) float64 {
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

func mbrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbarricade-*.tmp")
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
