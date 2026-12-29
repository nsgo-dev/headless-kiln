package meshme

import (
	"errors"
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

const (
	mmpdStyleAutopod = "autopod"
	mmpdStyleSurgery = "surgery"
	mmpdStyleField   = "field"

	mmpdDefaultStyle      = mmpdStyleAutopod
	mmpdDefaultWidth      = 1.35
	mmpdDefaultDepth      = 2.35
	mmpdDefaultHeight     = 1.85
	mmpdDefaultCanopyOpen = 0.25
	mmpdDefaultSegments   = 20
	mmpdDefaultSeed       = int64(1)

	mmpdMinWidth    = 0.6
	mmpdMaxWidth    = 4.0
	mmpdMinDepth    = 1.2
	mmpdMaxDepth    = 5.0
	mmpdMinHeight   = 0.9
	mmpdMaxHeight   = 4.0
	mmpdMinSegments = 8
	mmpdMaxSegments = 64
)

var MeshmedpodCommand = &clikit.Command{
	Name:    "meshmedpod",
	Summary: "Generate procedural sci-fi medical healing pod, nano-surgery bay, and field trauma med-bed GLBs",
	Define:  mmpdDefine,
}

type mmpdOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	CanopyOpen float64
	Segments   int
	Seed       int64
}

type mmpdReport struct {
	Output     string     `json:"output"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	CanopyOpen float64    `json:"canopyOpen"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mmpdResult struct {
	clikit.Result
	mmpdReport
}

func mmpdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		canopyOpen float64
		segments   int
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmpdDefaultStyle, "medical pod `style`: autopod, surgery, or field")
	fs.Float64Var(&width, "width", mmpdDefaultWidth, "overall pod `width` in meters (0.6..4.0)")
	fs.Float64Var(&depth, "depth", mmpdDefaultDepth, "overall pod `depth` / bed length in meters (1.2..5.0)")
	fs.Float64Var(&height, "height", mmpdDefaultHeight, "overall pod `height` in meters (0.9..4.0)")
	fs.Float64Var(&canopyOpen, "canopy-open", mmpdDefaultCanopyOpen, "canopy dome or scanner arch opening `factor` in [0, 1]")
	fs.IntVar(&segments, "segments", mmpdDefaultSegments, "radial subdivision `segments` (8..64)")
	fs.Int64Var(&seed, "seed", mmpdDefaultSeed, "deterministic PRNG `seed` for robotic arm, hose, and monitor variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh medpod takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh medpod needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mmpdStyleAutopod, mmpdStyleSurgery, mmpdStyleField:
		default:
			return clikit.Usagef("-style must be autopod, surgery, or field, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mmpdMinWidth || width > mmpdMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mmpdMinWidth, mmpdMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mmpdMinDepth || depth > mmpdMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mmpdMinDepth, mmpdMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mmpdMinHeight || height > mmpdMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mmpdMinHeight, mmpdMaxHeight, height)
		}
		if math.IsNaN(canopyOpen) || math.IsInf(canopyOpen, 0) || canopyOpen < 0 || canopyOpen > 1 {
			return clikit.Usagef("-canopy-open must be finite and in [0, 1], got %v", canopyOpen)
		}
		if segments < mmpdMinSegments || segments > mmpdMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mmpdMinSegments, mmpdMaxSegments, segments)
		}

		opts := mmpdOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			CanopyOpen: canopyOpen,
			Segments:   segments,
			Seed:       seed,
		}

		rep, err := mmpdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmpdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmedpod"},
			mmpdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, canopyOpen=%.2f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.CanopyOpen, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mmpdVec3 is a 64-bit 3D vector for deterministic geometry construction.
type mmpdVec3 struct {
	x, y, z float64
}

func (v mmpdVec3) add(o mmpdVec3) mmpdVec3 { return mmpdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmpdVec3) sub(o mmpdVec3) mmpdVec3 { return mmpdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmpdVec3) scale(s float64) mmpdVec3 {
	return mmpdVec3{v.x * s, v.y * s, v.z * s}
}
func (v mmpdVec3) dot(o mmpdVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmpdVec3) cross(o mmpdVec3) mmpdVec3 {
	return mmpdVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mmpdVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmpdVec3) norm() mmpdVec3 {
	l := v.len()
	if l < 1e-12 {
		return mmpdVec3{0, 1, 0}
	}
	return mmpdVec3{v.x / l, v.y / l, v.z / l}
}

func mmpdRotateAroundPivotX(p, pivot mmpdVec3, angle float64) mmpdVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	d := p.sub(pivot)
	c, s := math.Cos(angle), math.Sin(angle)
	return mmpdVec3{
		x: pivot.x + d.x,
		y: pivot.y + d.y*c - d.z*s,
		z: pivot.z + d.y*s + d.z*c,
	}
}

func mmpdRotateAroundPivotZ(p, pivot mmpdVec3, angle float64) mmpdVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	d := p.sub(pivot)
	c, s := math.Cos(angle), math.Sin(angle)
	return mmpdVec3{
		x: pivot.x + d.x*c - d.y*s,
		y: pivot.y + d.x*s + d.y*c,
		z: pivot.z + d.z,
	}
}

func mmpdRotateVecZ(v mmpdVec3, angle float64) mmpdVec3 {
	if math.Abs(angle) < 1e-12 {
		return v
	}
	c, s := math.Cos(angle), math.Sin(angle)
	return mmpdVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mmpdRNG is a deterministic xorshift64* PRNG.
type mmpdRNG struct {
	state uint64
}

func mmpdNewRNG(seed int64) *mmpdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mmpdRNG{state: s}
}

func (r *mmpdRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mmpdRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mmpdRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mmpdSubmesh accumulates indexed triangles for one PBR material.
type mmpdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmpdSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	n := mmpdVec3{nx, ny, nz}.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmpdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmpdSubmesh) addQuad(p0, p1, p2, p3 mmpdVec3, n mmpdVec3, u0, v0, u1, v1 float64) {
	if n.len() < 1e-12 {
		n = p1.sub(p0).cross(p2.sub(p0)).norm()
	} else {
		n = n.norm()
	}
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// mmpdAddBox appends an axis-aligned box centered at c with dimensions (sx, sy, sz).
func mmpdAddBox(m *mmpdSubmesh, c mmpdVec3, sx, sy, sz float64) {
	mmpdAddOrientedBox(m, c, mmpdVec3{1, 0, 0}, mmpdVec3{0, 1, 0}, mmpdVec3{0, 0, 1}, sx, sy, sz)
}

// mmpdAddOrientedBox appends a box centered at c with orthonormal axes (ax, ay, az) and full extents (sx, sy, sz).
func mmpdAddOrientedBox(m *mmpdSubmesh, c, ax, ay, az mmpdVec3, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	ux := ax.norm()
	uy := ay.norm()
	uz := az.norm()
	hx := ux.scale(sx * 0.5)
	hy := uy.scale(sy * 0.5)
	hz := uz.scale(sz * 0.5)

	corner := func(dx, dy, dz float64) mmpdVec3 {
		return c.add(hx.scale(dx)).add(hy.scale(dy)).add(hz.scale(dz))
	}

	// +Z face
	m.addQuad(corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), uz, 0, 0, 1, 1)
	// -Z face
	m.addQuad(corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), uz.scale(-1), 0, 0, 1, 1)
	// +X face
	m.addQuad(corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), ux, 0, 0, 1, 1)
	// -X face
	m.addQuad(corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), ux.scale(-1), 0, 0, 1, 1)
	// +Y face
	m.addQuad(corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1), uy, 0, 0, 1, 1)
	// -Y face
	m.addQuad(corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1), uy.scale(-1), 0, 0, 1, 1)
}

// mmpdOrthoBasis builds two unit vectors perpendicular to axis.
func mmpdOrthoBasis(axis mmpdVec3) (mmpdVec3, mmpdVec3) {
	a := axis.norm()
	ref := mmpdVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mmpdVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// mmpdAddCylinder appends a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func mmpdAddCylinder(m *mmpdSubmesh, p0, p1 mmpdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-9 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	dir := axis.scale(1.0 / h)
	uAxis, vAxis := mmpdOrthoBasis(dir)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		c, s := math.Cos(ang), math.Sin(ang)
		radial := uAxis.scale(c).add(vAxis.scale(s))
		n := radial.add(dir.scale(slope)).norm()
		q0 := p0.add(radial.scale(r0))
		q1 := p1.add(radial.scale(r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		n0 := dir.scale(-1)
		ci := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(c).add(vAxis.scale(s))
			q := p0.add(radial.scale(r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-9 {
		n1 := dir
		ci := m.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(c).add(vAxis.scale(s))
			q := p1.add(radial.scale(r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, n1.x, n1.y, n1.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, capRing[i], capRing[i+1])
		}
	}
}

// mmpdAddTubePath sweeps a circular cross-section along a polyline of points.
func mmpdAddTubePath(m *mmpdSubmesh, pts []mmpdVec3, radius float64, radialSegs int, capped bool) {
	if len(pts) < 2 || radius <= 1e-9 {
		return
	}
	if radialSegs < 4 {
		radialSegs = 4
	}
	nPts := len(pts)
	tangents := make([]mmpdVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mmpdVec3
		switch {
		case i == 0:
			t = pts[1].sub(pts[0])
		case i == nPts-1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	// Parallel transport frames along the curve to prevent twisting.
	us := make([]mmpdVec3, nPts)
	vs := make([]mmpdVec3, nPts)
	us[0], vs[0] = mmpdOrthoBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		proj := us[i-1].sub(tangents[i].scale(us[i-1].dot(tangents[i])))
		if proj.len() < 1e-6 {
			us[i], vs[i] = mmpdOrthoBasis(tangents[i])
		} else {
			us[i] = proj.norm()
			vs[i] = tangents[i].cross(us[i]).norm()
		}
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			ang := 2.0 * math.Pi * uCoord
			radial := us[i].scale(math.Cos(ang)).add(vs[i].scale(math.Sin(ang)))
			p := pts[i].add(radial.scale(radius))
			ring[j] = m.addVertex(p.x, p.y, p.z, radial.x, radial.y, radial.z, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capped {
		n0 := tangents[0].scale(-1)
		c0 := m.addVertex(pts[0].x, pts[0].y, pts[0].z, n0.x, n0.y, n0.z, 0.5, 0.5)
		cap0 := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			radial := us[0].scale(math.Cos(ang)).add(vs[0].scale(math.Sin(ang)))
			p := pts[0].add(radial.scale(radius))
			cap0[j] = m.addVertex(p.x, p.y, p.z, n0.x, n0.y, n0.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			m.addTri(c0, cap0[j+1], cap0[j])
		}

		last := nPts - 1
		n1 := tangents[last]
		c1 := m.addVertex(pts[last].x, pts[last].y, pts[last].z, n1.x, n1.y, n1.z, 0.5, 0.5)
		cap1 := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			radial := us[last].scale(math.Cos(ang)).add(vs[last].scale(math.Sin(ang)))
			p := pts[last].add(radial.scale(radius))
			cap1[j] = m.addVertex(p.x, p.y, p.z, n1.x, n1.y, n1.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			m.addTri(c1, cap1[j], cap1[j+1])
		}
	}
}

// mmpdAddSphere appends a UV sphere centered at c with radius r.
func mmpdAddSphere(m *mmpdSubmesh, c mmpdVec3, r float64, stacks, slices int) {
	if r <= 1e-9 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2.0 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			ring[j] = m.addVertex(c.x+r*nx, c.y+r*ny, c.z+r*nz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			if i > 0 {
				m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			}
			if i < stacks-1 {
				m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			}
		}
	}
}

// mmpdAddCross3D appends a 3D raised medical cross emblem centered at c with surface normal n and tangent up.
func mmpdAddCross3D(m *mmpdSubmesh, c, normal, up mmpdVec3, size, thickness, depth float64) {
	uz := normal.norm()
	uy := up.sub(uz.scale(up.dot(uz))).norm()
	ux := uy.cross(uz).norm()
	center := c.add(uz.scale(depth * 0.5))
	mmpdAddOrientedBox(m, center, ux, uy, uz, size, thickness, depth)
	mmpdAddOrientedBox(m, center, ux, uy, uz, thickness, size, depth)
}

// mmpdAddHingedCanopy builds a semi-elliptical transparent canopy along Z with end caps, rotated around a hinge axis parallel to Z.
func mmpdAddHingedCanopy(m *mmpdSubmesh, halfW, archH, length, baseY, zCenter float64, segs int, hingePivot mmpdVec3, openAngle float64) {
	if segs < 6 {
		segs = 6
	}
	z0 := zCenter - length*0.5
	z1 := zCenter + length*0.5

	evalArch := func(t float64) (mmpdVec3, mmpdVec3) {
		ang := math.Pi * t // 0 (+X) -> Pi (-X)
		c, s := math.Cos(ang), math.Sin(ang)
		pos := mmpdVec3{halfW * c, baseY + archH*s, 0}
		// Outward normal of ellipse (x/a)^2 + (y/b)^2 = 1 is (c/a, s/b, 0).
		n := mmpdVec3{c / math.Max(halfW, 1e-6), s / math.Max(archH, 1e-6), 0}.norm()
		return pos, n
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		p, n := evalArch(t)
		p0 := mmpdRotateAroundPivotZ(mmpdVec3{p.x, p.y, z0}, hingePivot, openAngle)
		p1 := mmpdRotateAroundPivotZ(mmpdVec3{p.x, p.y, z1}, hingePivot, openAngle)
		nr := mmpdRotateVecZ(n, openAngle)
		ring0[i] = m.addVertex(p0.x, p0.y, p0.z, nr.x, nr.y, nr.z, t, 0)
		ring1[i] = m.addVertex(p1.x, p1.y, p1.z, nr.x, nr.y, nr.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring0[i+1])
		m.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	// Head and foot end caps.
	for _, endSpec := range []struct {
		z    float64
		nz   float64
		flip bool
	}{
		{z0, -1, false},
		{z1, 1, true},
	} {
		cp := mmpdRotateAroundPivotZ(mmpdVec3{0, baseY, endSpec.z}, hingePivot, openAngle)
		ci := m.addVertex(cp.x, cp.y, cp.z, 0, 0, endSpec.nz, 0.5, 0)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			p, _ := evalArch(t)
			q := mmpdRotateAroundPivotZ(mmpdVec3{p.x, p.y, endSpec.z}, hingePivot, openAngle)
			capRing[i] = m.addVertex(q.x, q.y, q.z, 0, 0, endSpec.nz, 0.5+0.5*math.Cos(math.Pi*t), math.Sin(math.Pi*t))
		}
		for i := 0; i < segs; i++ {
			if endSpec.flip {
				m.addTri(ci, capRing[i], capRing[i+1])
			} else {
				m.addTri(ci, capRing[i+1], capRing[i])
			}
		}
	}
}

// mmpdBuckets groups submeshes by semantic PBR material.
type mmpdBuckets struct {
	shell    *mmpdSubmesh
	chassis  *mmpdSubmesh
	steel    *mmpdSubmesh
	mattress *mmpdSubmesh
	accent   *mmpdSubmesh
	cross    *mmpdSubmesh
	glass    *mmpdSubmesh
	emissive *mmpdSubmesh
}

func mmpdNewBuckets() *mmpdBuckets {
	return &mmpdBuckets{
		shell:    &mmpdSubmesh{},
		chassis:  &mmpdSubmesh{},
		steel:    &mmpdSubmesh{},
		mattress: &mmpdSubmesh{},
		accent:   &mmpdSubmesh{},
		cross:    &mmpdSubmesh{},
		glass:    &mmpdSubmesh{},
		emissive: &mmpdSubmesh{},
	}
}

// mmpdBuildAutopod constructs a sleek clamshell automated healing med-pod with
// contoured bio-mattress, arched scanning ring gantry, curved transparent canopy dome,
// side bio-gel IV tanks, and holographic EKG console.
func mmpdBuildAutopod(opts mmpdOptions, rng *mmpdRNG, b *mmpdBuckets) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	segs := opts.Segments

	// Core vertical proportions.
	plinthH := H * 0.14
	cradleH := H * 0.24
	bedTopY := plinthH + cradleH
	podW := W * 0.68
	podD := D * 0.88

	// 1. Stepped shock-isolation pedestal plinth & floor anchor feet.
	mmpdAddBox(b.chassis, mmpdVec3{0, plinthH * 0.35, 0}, podW*0.92, plinthH*0.70, podD*0.90)
	mmpdAddBox(b.shell, mmpdVec3{0, plinthH * 0.82, 0}, podW*0.98, plinthH*0.36, podD*0.95)
	// Perimeter emissive underglow strip along plinth recess.
	mmpdAddBox(b.emissive, mmpdVec3{0, plinthH * 0.62, 0}, podW*0.94, plinthH*0.07, podD*0.92)
	// Four heavy isolation foot pads.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmpdAddBox(b.chassis, mmpdVec3{sx * podW * 0.40, plinthH * 0.12, sz * podD * 0.38}, podW*0.18, plinthH*0.24, podD*0.14)
		}
	}

	// 2. Clamshell lower cradle hull with contoured side bolsters and end cowlings.
	mmpdAddBox(b.shell, mmpdVec3{0, plinthH + cradleH*0.42, 0}, podW*0.96, cradleH*0.76, podD*0.94)
	// Rounded head and foot end cowlings.
	mmpdAddCylinder(b.shell, mmpdVec3{-podW * 0.44, plinthH + cradleH*0.45, -podD * 0.47}, mmpdVec3{podW * 0.44, plinthH + cradleH*0.45, -podD * 0.47}, cradleH*0.38, cradleH*0.38, segs/2+4, true, true)
	mmpdAddCylinder(b.shell, mmpdVec3{-podW * 0.44, plinthH + cradleH*0.45, podD * 0.47}, mmpdVec3{podW * 0.44, plinthH + cradleH*0.45, podD * 0.47}, cradleH*0.38, cradleH*0.38, segs/2+4, true, true)
	// Clinical teal accent belt wrapping the cradle.
	mmpdAddBox(b.accent, mmpdVec3{0, plinthH + cradleH*0.58, 0}, podW*0.985, cradleH*0.14, podD*0.90)
	// Side stainless guide rails for the scanning gantry.
	for _, sx := range []float64{-1, 1} {
		mmpdAddCylinder(b.steel,
			mmpdVec3{sx * podW * 0.51, bedTopY - cradleH*0.18, -podD * 0.42},
			mmpdVec3{sx * podW * 0.51, bedTopY - cradleH*0.18, podD * 0.42},
			W*0.018, W*0.018, 10, true, true)
	}
	// Raised 3D red medical cross emblems on head, foot, and right flank.
	crossSz := math.Min(podW*0.18, cradleH*0.52)
	mmpdAddCross3D(b.cross, mmpdVec3{0, plinthH + cradleH*0.48, podD*0.47 + cradleH*0.38}, mmpdVec3{0, 0, 1}, mmpdVec3{0, 1, 0}, crossSz, crossSz*0.32, W*0.012)
	mmpdAddCross3D(b.cross, mmpdVec3{0, plinthH + cradleH*0.48, -podD*0.47 - cradleH*0.38}, mmpdVec3{0, 0, -1}, mmpdVec3{0, 1, 0}, crossSz, crossSz*0.32, W*0.012)
	mmpdAddCross3D(b.cross, mmpdVec3{podW * 0.495, plinthH + cradleH*0.48, podD * 0.22}, mmpdVec3{1, 0, 0}, mmpdVec3{0, 1, 0}, crossSz*0.85, crossSz*0.28, W*0.012)

	// 3. Contoured ergonomic bio-mattress (head bolster, torso pad, lumbar swell, leg support).
	matW := podW * 0.78
	matH := H * 0.055
	// Main torso slab.
	mmpdAddBox(b.mattress, mmpdVec3{0, bedTopY + matH*0.45, -podD * 0.03}, matW, matH, podD*0.52)
	// Contoured headrest pillow (slightly raised at -Z head end).
	mmpdAddBox(b.mattress, mmpdVec3{0, bedTopY + matH*0.75, -podD * 0.34}, matW*0.78, matH*1.15, podD*0.16)
	mmpdAddCylinder(b.mattress,
		mmpdVec3{-matW * 0.36, bedTopY + matH*1.15, -podD * 0.39},
		mmpdVec3{matW * 0.36, bedTopY + matH*1.15, -podD * 0.39},
		matH*0.45, matH*0.45, 10, true, true)
	// Knee/leg cushion.
	mmpdAddBox(b.mattress, mmpdVec3{0, bedTopY + matH*0.42, podD * 0.31}, matW*0.92, matH*0.90, podD*0.24)
	// Side bio-containment ribs lining the mattress.
	for _, sx := range []float64{-1, 1} {
		mmpdAddBox(b.accent, mmpdVec3{sx * (matW*0.5 + podW*0.035), bedTopY + matH*0.55, 0}, podW*0.05, matH*1.1, podD*0.80)
	}

	// 4. Transparent curved canopy dome hinged along -X edge, rotated by -canopy-open.
	canopyHalfW := podW * 0.45
	canopyArchH := H * 0.34
	canopyLen := podD * 0.80
	hingePivot := mmpdVec3{-canopyHalfW, bedTopY, 0}
	openAngle := opts.CanopyOpen * (math.Pi * 0.36) // up to ~65 deg open
	mmpdAddHingedCanopy(b.glass, canopyHalfW, canopyArchH, canopyLen, bedTopY, 0, segs, hingePivot, openAngle)

	// Structural surgical-steel arch ribs along the canopy.
	for _, rz := range []float64{-canopyLen * 0.48, 0, canopyLen * 0.48} {
		ribPts := make([]mmpdVec3, segs+1)
		for i := 0; i <= segs; i++ {
			ang := math.Pi * float64(i) / float64(segs)
			p := mmpdVec3{canopyHalfW * 1.015 * math.Cos(ang), bedTopY + canopyArchH*1.015*math.Sin(ang), rz}
			ribPts[i] = mmpdRotateAroundPivotZ(p, hingePivot, openAngle)
		}
		mmpdAddTubePath(b.steel, ribPts, W*0.014, 8, true)
	}
	// Longitudinal latch handle along +X rim of canopy.
	latch0 := mmpdRotateAroundPivotZ(mmpdVec3{canopyHalfW * 1.03, bedTopY + canopyArchH*0.06, -canopyLen * 0.25}, hingePivot, openAngle)
	latch1 := mmpdRotateAroundPivotZ(mmpdVec3{canopyHalfW * 1.03, bedTopY + canopyArchH*0.06, canopyLen * 0.25}, hingePivot, openAngle)
	mmpdAddCylinder(b.steel, latch0, latch1, W*0.015, W*0.015, 8, true, true)

	// 5. Arched motorized scanning ring gantry straddling the pod.
	scanZ := rng.rangeFloat(-podD*0.18, podD*0.12)
	gantryHalfW := podW * 0.56
	gantryArchH := H - bedTopY - W*0.04
	if gantryArchH < canopyArchH+H*0.14 {
		gantryArchH = canopyArchH + H*0.14
	}
	gantryPts := make([]mmpdVec3, segs+1)
	emissivePts := make([]mmpdVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		gantryPts[i] = mmpdVec3{gantryHalfW * math.Cos(ang), bedTopY + gantryArchH*math.Sin(ang), scanZ}
		emissivePts[i] = mmpdVec3{(gantryHalfW - W*0.045) * math.Cos(ang), bedTopY + (gantryArchH-W*0.045)*math.Sin(ang), scanZ}
	}
	mmpdAddTubePath(b.shell, gantryPts, W*0.048, 10, true)
	mmpdAddTubePath(b.emissive, emissivePts, W*0.013, 8, false)
	// Side motorized bogies riding the steel rails.
	for _, sx := range []float64{-1, 1} {
		mmpdAddBox(b.chassis, mmpdVec3{sx * gantryHalfW, bedTopY - cradleH*0.08, scanZ}, W*0.09, cradleH*0.36, D*0.11)
		mmpdAddBox(b.accent, mmpdVec3{sx * (gantryHalfW + W*0.048), bedTopY - cradleH*0.08, scanZ}, W*0.018, cradleH*0.18, D*0.08)
	}
	// Top sensor housing crown on the scanner arch.
	crownY := bedTopY + gantryArchH + W*0.02
	mmpdAddBox(b.chassis, mmpdVec3{0, crownY, scanZ}, W*0.24, H*0.055, D*0.09)
	mmpdAddBox(b.emissive, mmpdVec3{0, crownY + H*0.03, scanZ}, W*0.16, H*0.014, D*0.03)

	// 6. Side bio-gel IV tanks & infusion pylon on -X side.
	pylonX := -podW*0.5 - W*0.11
	pylonZ := -podD * 0.28
	mmpdAddBox(b.chassis, mmpdVec3{pylonX, H * 0.28, pylonZ}, W*0.14, H*0.56, D*0.16)
	mmpdAddBox(b.shell, mmpdVec3{pylonX, H * 0.58, pylonZ}, W*0.16, H*0.06, D*0.18)
	// Twin vertical transparent bio-gel tanks with glowing emerald cores.
	tankR := W * 0.042
	tankY0 := H * 0.61
	tankY1 := H * 0.87
	for _, tzOff := range []float64{-D * 0.045, D * 0.045} {
		tz := pylonZ + tzOff
		mmpdAddCylinder(b.glass, mmpdVec3{pylonX, tankY0, tz}, mmpdVec3{pylonX, tankY1, tz}, tankR, tankR, segs/2+4, true, true)
		fillFrac := rng.rangeFloat(0.62, 0.88)
		mmpdAddCylinder(b.emissive, mmpdVec3{pylonX, tankY0 + H*0.015, tz}, mmpdVec3{pylonX, tankY0 + (tankY1-tankY0)*fillFrac, tz}, tankR*0.72, tankR*0.72, segs/2+4, true, true)
		mmpdAddCylinder(b.steel, mmpdVec3{pylonX, tankY0 - H*0.015, tz}, mmpdVec3{pylonX, tankY0 + H*0.015, tz}, tankR*1.12, tankR*1.12, 10, true, true)
		mmpdAddCylinder(b.steel, mmpdVec3{pylonX, tankY1 - H*0.015, tz}, mmpdVec3{pylonX, tankY1 + H*0.020, tz}, tankR*1.12, tankR*0.85, 10, true, true)
		// Flexible infusion conduit tube curving into the pod cradle.
		hosePts := []mmpdVec3{
			{pylonX, tankY0 + H*0.01, tz},
			{pylonX + W*0.06, tankY0 - H*0.08, tz},
			{pylonX + W*0.10, bedTopY + H*0.02, tz + D*0.04},
			{-podW * 0.46, bedTopY - H*0.02, tz + D*0.06},
		}
		mmpdAddTubePath(b.steel, hosePts, W*0.010, 6, true)
	}

	// 7. Holographic EKG vitals console on +X side.
	conX := podW*0.5 + W*0.13
	conZ := -podD * 0.22
	// Articulated console pedestal arm.
	mmpdAddCylinder(b.steel, mmpdVec3{podW * 0.46, plinthH + cradleH*0.5, conZ}, mmpdVec3{conX, plinthH + cradleH*0.75, conZ}, W*0.024, W*0.022, 8, true, true)
	mmpdAddCylinder(b.steel, mmpdVec3{conX, plinthH + cradleH*0.75, conZ}, mmpdVec3{conX, H * 0.68, conZ}, W*0.022, W*0.020, 8, true, true)
	// Angled monitor bezel & holographic EKG display.
	scrCenter := mmpdVec3{conX, H * 0.72, conZ}
	scrUX := mmpdVec3{0.25, 0, 0.97}.norm()
	scrUY := mmpdVec3{-0.22, 0.97, 0.06}.norm()
	scrUZ := scrUX.cross(scrUY).norm()
	scrW := D * 0.22
	scrH := H * 0.16
	mmpdAddOrientedBox(b.chassis, scrCenter, scrUX, scrUY, scrUZ, scrW, scrH, W*0.024)
	mmpdAddOrientedBox(b.emissive, scrCenter.add(scrUZ.scale(W*0.014)), scrUX, scrUY, scrUZ, scrW*0.88, scrH*0.78, W*0.008)
	// 3D EKG heartbeat waveform spikes proud of the screen.
	ekgOffsets := []float64{0.0, 0.02, -0.05, 0.22, -0.14, 0.06, 0.0, 0.03, 0.0}
	ekgPts := make([]mmpdVec3, len(ekgOffsets))
	for i, val := range ekgOffsets {
		u := (float64(i)/float64(len(ekgOffsets)-1) - 0.5) * scrW * 0.76
		v := val * scrH * 1.4
		ekgPts[i] = scrCenter.add(scrUZ.scale(W * 0.024)).add(scrUX.scale(u)).add(scrUY.scale(v))
	}
	mmpdAddTubePath(b.accent, ekgPts, W*0.005, 5, true)
}

// mmpdBuildSurgery constructs a cybernetic nano-surgery bay table with
// hydraulic pedestal, multi-jointed overhead surgical robotic arms, laser emitter heads,
// sterile tray wing, shadowless halo lamp, and vitals monitor array.
func mmpdBuildSurgery(opts mmpdOptions, rng *mmpdRNG, b *mmpdBuckets) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	segs := opts.Segments

	tableW := W * 0.56
	tableD := D * 0.84
	tableY := H * 0.43

	// 1. Heavy surgical hydraulic baseplate and telescoping column.
	baseH := H * 0.075
	mmpdAddBox(b.chassis, mmpdVec3{0, baseH * 0.5, 0}, tableW*0.92, baseH, tableD*0.58)
	mmpdAddBox(b.shell, mmpdVec3{0, baseH * 1.05, 0}, tableW*0.78, baseH*0.35, tableD*0.48)
	// Telescoping steel hydraulic column + ribbed collar.
	colR := math.Min(tableW*0.22, tableD*0.12)
	mmpdAddCylinder(b.chassis, mmpdVec3{0, baseH, 0}, mmpdVec3{0, tableY * 0.62, 0}, colR*1.12, colR*1.04, segs, true, true)
	mmpdAddCylinder(b.steel, mmpdVec3{0, tableY * 0.60, 0}, mmpdVec3{0, tableY - H*0.05, 0}, colR*0.78, colR*0.78, segs, true, true)
	for i := 0; i < 3; i++ {
		ry := baseH + (tableY*0.45)*float64(i+1)/4.0
		mmpdAddCylinder(b.accent, mmpdVec3{0, ry, 0}, mmpdVec3{0, ry + H*0.015, 0}, colR*1.16, colR*1.16, segs, true, true)
	}
	// Foot pedal bar at base front.
	mmpdAddBox(b.steel, mmpdVec3{0, baseH * 0.45, tableD * 0.34}, tableW*0.44, baseH*0.32, tableD*0.07)

	// 2. Cantilevered nano-surgery operating table & articulated gel mattress pads.
	slabH := H * 0.055
	mmpdAddBox(b.shell, mmpdVec3{0, tableY, 0}, tableW, slabH, tableD*0.92)
	mmpdAddBox(b.chassis, mmpdVec3{0, tableY - slabH*0.55, 0}, tableW*0.86, slabH*0.50, tableD*0.84)
	// Gel mattress sections: head cradle, torso pad, split leg pads.
	padH := H * 0.036
	padY := tableY + slabH*0.5 + padH*0.5
	mmpdAddBox(b.mattress, mmpdVec3{0, padY, -tableD * 0.37}, tableW*0.64, padH, tableD*0.16)
	mmpdAddBox(b.mattress, mmpdVec3{0, padY, -tableD * 0.04}, tableW*0.88, padH, tableD*0.44)
	for _, sx := range []float64{-1, 1} {
		mmpdAddBox(b.mattress, mmpdVec3{sx * tableW * 0.23, padY, tableD * 0.32}, tableW*0.40, padH, tableD*0.24)
	}
	// Full-length stainless steel accessory rails along both sides.
	for _, sx := range []float64{-1, 1} {
		mmpdAddCylinder(b.steel,
			mmpdVec3{sx * (tableW*0.5 + W*0.025), tableY, -tableD * 0.42},
			mmpdVec3{sx * (tableW*0.5 + W*0.025), tableY, tableD * 0.42},
			W*0.011, W*0.011, 8, true, true)
		for _, sz := range []float64{-tableD * 0.36, 0, tableD * 0.36} {
			mmpdAddBox(b.steel, mmpdVec3{sx * (tableW*0.5 + W*0.012), tableY, sz}, W*0.025, H*0.018, D*0.022)
		}
	}
	// Raised 3D red medical cross emblem on the head cowling.
	crossSz := math.Min(tableW*0.18, H*0.08)
	mmpdAddCross3D(b.cross, mmpdVec3{0, tableY, tableD * 0.462}, mmpdVec3{0, 0, 1}, mmpdVec3{0, 1, 0}, crossSz, crossSz*0.30, W*0.010)

	// 3. Rear surgical gantry spine & overhead curved arm bridge.
	towerZ := -tableD * 0.48
	mmpdAddBox(b.chassis, mmpdVec3{0, H * 0.46, towerZ}, tableW*0.52, H*0.92, D*0.12)
	mmpdAddBox(b.shell, mmpdVec3{0, H * 0.48, towerZ - D*0.04}, tableW*0.42, H*0.84, D*0.08)
	mmpdAddBox(b.accent, mmpdVec3{0, H * 0.86, towerZ + D*0.062}, tableW*0.38, H*0.04, D*0.016)
	mmpdAddCross3D(b.cross, mmpdVec3{0, H * 0.68, towerZ - D*0.082}, mmpdVec3{0, 0, -1}, mmpdVec3{0, 1, 0}, crossSz*1.2, crossSz*0.36, W*0.012)

	// Overhead cantilevered gantry boom extending over the operating table.
	boomY := H * 0.93
	boomPts := []mmpdVec3{
		{0, H * 0.86, towerZ},
		{0, boomY, towerZ + D*0.12},
		{0, boomY + H*0.02, -tableD * 0.08},
		{0, boomY, tableD * 0.14},
	}
	mmpdAddTubePath(b.shell, boomPts, W*0.055, 10, true)
	// Overhead surgical rail hub.
	hubCenter := mmpdVec3{0, boomY - H*0.01, -tableD * 0.02}
	mmpdAddCylinder(b.chassis, hubCenter.add(mmpdVec3{0, -H * 0.04, 0}), hubCenter.add(mmpdVec3{0, H * 0.04, 0}), W*0.14, W*0.14, segs, true, true)

	// Shadowless surgical LED halo lamp suspended from the boom.
	haloY := boomY - H*0.14 + opts.CanopyOpen*H*0.06
	haloR := tableW * 0.34
	haloPts := make([]mmpdVec3, segs+1)
	haloGlowPts := make([]mmpdVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		haloPts[i] = mmpdVec3{haloR * math.Cos(ang), haloY, -tableD*0.02 + haloR*math.Sin(ang)}
		haloGlowPts[i] = mmpdVec3{haloR * 0.92 * math.Cos(ang), haloY - H*0.016, -tableD*0.02 + haloR*0.92*math.Sin(ang)}
	}
	mmpdAddTubePath(b.shell, haloPts, W*0.024, 8, false)
	mmpdAddTubePath(b.emissive, haloGlowPts, W*0.011, 6, false)
	mmpdAddCylinder(b.steel, hubCenter.add(mmpdVec3{0, -H * 0.04, 0}), mmpdVec3{0, haloY + H*0.01, -tableD * 0.02}, W*0.022, W*0.018, 8, true, true)

	// 4. Four multi-jointed overhead surgical robotic arms with laser emitter heads.
	armConfigs := []struct {
		angBase float64
		target  mmpdVec3
	}{
		{math.Pi * 0.22, mmpdVec3{tableW * 0.14, padY + H*0.12, -tableD * 0.10}},
		{math.Pi * 0.78, mmpdVec3{-tableW * 0.14, padY + H*0.13, -tableD * 0.08}},
		{-math.Pi * 0.28, mmpdVec3{tableW * 0.12, padY + H*0.11, tableD * 0.08}},
		{-math.Pi * 0.72, mmpdVec3{-tableW * 0.12, padY + H*0.12, tableD * 0.06}},
	}
	liftSpread := opts.CanopyOpen * H * 0.10
	for _, ac := range armConfigs {
		jitter := rng.rangeFloat(-0.08, 0.08)
		ang := ac.angBase + jitter
		shoulder := mmpdVec3{
			hubCenter.x + W*0.13*math.Cos(ang),
			hubCenter.y - H*0.03,
			hubCenter.z + W*0.13*math.Sin(ang),
		}
		elbow := mmpdVec3{
			hubCenter.x + W*0.34*math.Cos(ang),
			(hubCenter.y+ac.target.y)*0.56 + liftSpread,
			hubCenter.z + W*0.30*math.Sin(ang),
		}
		wrist := mmpdVec3{
			ac.target.x + W*0.04*math.Cos(ang),
			ac.target.y + H*0.08 + liftSpread,
			ac.target.z + W*0.04*math.Sin(ang),
		}
		tip := ac.target.add(mmpdVec3{0, liftSpread * 0.6, 0})

		// Shoulder, elbow, wrist joints.
		mmpdAddSphere(b.chassis, shoulder, W*0.030, 6, 8)
		mmpdAddSphere(b.chassis, elbow, W*0.025, 6, 8)
		mmpdAddSphere(b.steel, wrist, W*0.018, 6, 8)
		// Articulated upper & lower arm booms.
		mmpdAddCylinder(b.steel, shoulder, elbow, W*0.020, W*0.016, 8, true, true)
		mmpdAddCylinder(b.shell, elbow, wrist, W*0.017, W*0.013, 8, true, true)
		// Precision laser emitter head & glowing emitter tip.
		mmpdAddCylinder(b.chassis, wrist, tip, W*0.012, W*0.007, 8, true, true)
		beamDir := tip.sub(wrist).norm()
		mmpdAddCylinder(b.emissive, tip, tip.add(beamDir.scale(H*0.045)), W*0.005, W*0.002, 6, true, true)
	}

	// 5. Sterile instrument tray wing on +X rail.
	trayX := tableW*0.5 + W*0.21
	trayZ := tableD * 0.10
	trayY := tableY + H*0.09
	mmpdAddCylinder(b.steel, mmpdVec3{tableW * 0.52, tableY, trayZ}, mmpdVec3{trayX, trayY - H*0.02, trayZ}, W*0.014, W*0.012, 8, true, true)
	mmpdAddBox(b.steel, mmpdVec3{trayX, trayY, trayZ}, W*0.24, H*0.016, D*0.22)
	// Raised tray lip & sterile instruments / glass nano-vials.
	mmpdAddBox(b.accent, mmpdVec3{trayX, trayY + H*0.010, trayZ - D*0.105}, W*0.24, H*0.012, D*0.010)
	mmpdAddBox(b.accent, mmpdVec3{trayX, trayY + H*0.010, trayZ + D*0.105}, W*0.24, H*0.012, D*0.010)
	for i := 0; i < 3; i++ {
		iz := trayZ - D*0.05 + float64(i)*D*0.045
		mmpdAddCylinder(b.steel, mmpdVec3{trayX - W*0.07, trayY + H*0.016, iz}, mmpdVec3{trayX + W*0.06, trayY + H*0.016, iz}, W*0.004, W*0.002, 6, true, true)
	}
	// Two glass nano-injector vials on tray corner.
	for _, vz := range []float64{trayZ - D*0.06, trayZ - D*0.02} {
		mmpdAddCylinder(b.glass, mmpdVec3{trayX + W*0.08, trayY + H*0.008, vz}, mmpdVec3{trayX + W*0.08, trayY + H*0.068, vz}, W*0.012, W*0.012, 8, true, true)
		mmpdAddCylinder(b.emissive, mmpdVec3{trayX + W*0.08, trayY + H*0.014, vz}, mmpdVec3{trayX + W*0.08, trayY + H*0.052, vz}, W*0.008, W*0.008, 8, true, true)
	}

	// 6. Vitals monitor triptych array on -X boom.
	monX := -tableW*0.5 - W*0.22
	monZ := -tableD * 0.14
	monY := H * 0.72
	mmpdAddCylinder(b.steel, mmpdVec3{-tableW * 0.26, H * 0.76, towerZ + D*0.05}, mmpdVec3{monX, monY, monZ}, W*0.018, W*0.015, 8, true, true)
	// Three angled monitors forming a curved telemetry array.
	for i := -1; i <= 1; i++ {
		yaw := float64(i) * 0.28
		dz := float64(i) * D * 0.14
		dx := math.Abs(float64(i)) * W * 0.025
		mc := mmpdVec3{monX + dx, monY, monZ + dz}
		ux := mmpdVec3{-math.Sin(yaw), 0, math.Cos(yaw)}.norm()
		uy := mmpdVec3{0, 1, 0}
		uz := ux.cross(uy).norm()
		mmpdAddOrientedBox(b.chassis, mc, ux, uy, uz, D*0.13, H*0.15, W*0.020)
		mmpdAddOrientedBox(b.emissive, mc.add(uz.scale(W*0.012)), ux, uy, uz, D*0.112, H*0.125, W*0.006)
	}
}

// mmpdBuildField constructs a rugged military drop-deployed trauma med-bed with
// olive/white folding frame, shock-absorber legs, collapsible scanner arch,
// pressurized oxygen cylinder, IV pole, and ruggedized triage monitor.
func mmpdBuildField(opts mmpdOptions, rng *mmpdRNG, b *mmpdBuckets) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	segs := opts.Segments

	bedW := W * 0.68
	bedD := D * 0.88
	bedY := H * 0.42

	// 1. Four angled shock-absorber folding legs with terrain skid pads & cross braces.
	legTopX := bedW * 0.44
	legTopZ := bedD * 0.39
	legBotX := bedW * 0.54
	legBotZ := bedD * 0.44
	skidH := H * 0.032

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			top := mmpdVec3{sx * legTopX, bedY - H*0.03, sz * legTopZ}
			bot := mmpdVec3{sx * legBotX, skidH, sz * legBotZ}
			mid := top.add(bot).scale(0.5)
			// Upper shock outer tube (chassis) + lower telescoping steel piston.
			mmpdAddCylinder(b.chassis, top, mid, W*0.030, W*0.028, 10, true, true)
			mmpdAddCylinder(b.steel, mid, bot, W*0.019, W*0.019, 10, true, true)
			// Shock absorber collar rings.
			for k := 0; k < 3; k++ {
				t := 0.25 + float64(k)*0.12
				pA := top.add(bot.sub(top).scale(t))
				pB := top.add(bot.sub(top).scale(t + 0.04))
				mmpdAddCylinder(b.accent, pA, pB, W*0.035, W*0.035, 10, true, true)
			}
			// Corner folding hinge knuckle.
			mmpdAddSphere(b.steel, top, W*0.032, 6, 8)
			// Wide terrain foot pad grounded cleanly at y = 0.
			mmpdAddBox(b.chassis, mmpdVec3{bot.x, skidH * 0.5, bot.z}, W*0.13, skidH, D*0.09)
		}
		// Longitudinal lower tie-bar connecting front and rear legs on each side.
		mmpdAddCylinder(b.chassis,
			mmpdVec3{sx * (legTopX + legBotX) * 0.5, bedY * 0.42, -legBotZ * 0.94},
			mmpdVec3{sx * (legTopX + legBotX) * 0.5, bedY * 0.42, legBotZ * 0.94},
			W*0.015, W*0.015, 8, true, true)
	}
	// Cross-bracing X struts at head and foot ends.
	for _, sz := range []float64{-1, 1} {
		mmpdAddCylinder(b.steel,
			mmpdVec3{-legTopX, bedY * 0.80, sz * legTopZ},
			mmpdVec3{legBotX, bedY * 0.25, sz * legBotZ},
			W*0.012, W*0.012, 8, true, true)
		mmpdAddCylinder(b.steel,
			mmpdVec3{legTopX, bedY * 0.80, sz * legTopZ},
			mmpdVec3{-legBotX, bedY * 0.25, sz * legBotZ},
			W*0.012, W*0.012, 8, true, true)
	}

	// 2. Olive-drab & white folding tactical bed frame with carry handles.
	frameH := H * 0.068
	mmpdAddBox(b.shell, mmpdVec3{0, bedY, 0}, bedW, frameH, bedD*0.92)
	// Sterile white side trim plates with 3D red medical cross plaques.
	for _, sx := range []float64{-1, 1} {
		mmpdAddBox(b.accent, mmpdVec3{sx * (bedW*0.5 + W*0.008), bedY, 0}, W*0.016, frameH*0.72, bedD*0.78)
		crossSz := math.Min(frameH*0.72, D*0.07)
		mmpdAddCross3D(b.cross, mmpdVec3{sx * (bedW*0.5 + W*0.017), bedY, bedD * 0.22}, mmpdVec3{sx, 0, 0}, mmpdVec3{0, 1, 0}, crossSz, crossSz*0.32, W*0.010)
		// Folding side guard rails.
		mmpdAddCylinder(b.steel,
			mmpdVec3{sx * (bedW * 0.48), bedY + H*0.095, -bedD * 0.30},
			mmpdVec3{sx * (bedW * 0.48), bedY + H*0.095, bedD * 0.24},
			W*0.012, W*0.012, 8, true, true)
		for _, gz := range []float64{-bedD * 0.26, bedD * 0.20} {
			mmpdAddCylinder(b.steel,
				mmpdVec3{sx * (bedW * 0.48), bedY + frameH*0.4, gz},
				mmpdVec3{sx * (bedW * 0.48), bedY + H*0.095, gz},
				W*0.010, W*0.010, 8, true, true)
		}
	}
	// Heavy-duty tubular stretcher carry handles at head and foot.
	for _, sz := range []float64{-1, 1} {
		for _, sx := range []float64{-1, 1} {
			mmpdAddCylinder(b.chassis,
				mmpdVec3{sx * bedW * 0.38, bedY, sz * bedD * 0.46},
				mmpdVec3{sx * bedW * 0.38, bedY, sz * bedD * 0.54},
				W*0.016, W*0.016, 8, true, true)
		}
	}

	// 3. Rugged trauma mattress, head immobilizer blocks, and triage straps.
	matH := H * 0.052
	matY := bedY + frameH*0.5 + matH*0.5
	mmpdAddBox(b.mattress, mmpdVec3{0, matY, 0}, bedW*0.88, matH, bedD*0.86)
	// Tactical foam head immobilizer blocks.
	for _, sx := range []float64{-1, 1} {
		mmpdAddBox(b.accent, mmpdVec3{sx * bedW * 0.16, matY + matH*0.75, -bedD * 0.35}, bedW*0.10, matH*0.95, bedD*0.11)
	}
	// Three heavy buckle restraint straps across mattress.
	for _, sz := range []float64{-bedD * 0.14, bedD * 0.06, bedD * 0.26} {
		mmpdAddBox(b.chassis, mmpdVec3{0, matY + matH*0.52, sz}, bedW*0.90, H*0.010, D*0.032)
		mmpdAddBox(b.steel, mmpdVec3{0, matY + matH*0.58, sz}, W*0.055, H*0.014, D*0.040)
	}

	// 4. Collapsible field scanner arch (tilts backward with -canopy-open).
	archPivot := mmpdVec3{0, bedY + frameH*0.4, -bedD * 0.08}
	archTilt := -opts.CanopyOpen * (math.Pi * 0.32) // tilts back toward head as it opens/folds
	archHalfW := bedW * 0.53
	archH := H - (bedY + frameH*0.4) - W*0.04
	if archH < H*0.35 {
		archH = H * 0.35
	}
	archPts := make([]mmpdVec3, segs+1)
	scanStripPts := make([]mmpdVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		p := mmpdVec3{archHalfW * math.Cos(ang), archPivot.y + archH*math.Sin(ang), archPivot.z}
		s := mmpdVec3{(archHalfW - W*0.035) * math.Cos(ang), archPivot.y + (archH-W*0.035)*math.Sin(ang), archPivot.z}
		archPts[i] = mmpdRotateAroundPivotX(p, archPivot, archTilt)
		scanStripPts[i] = mmpdRotateAroundPivotX(s, archPivot, archTilt)
	}
	mmpdAddTubePath(b.shell, archPts, W*0.036, 8, true)
	mmpdAddTubePath(b.emissive, scanStripPts, W*0.010, 6, false)
	// Hinge knuckles at arch base.
	for _, sx := range []float64{-1, 1} {
		mmpdAddCylinder(b.steel,
			mmpdVec3{sx * (archHalfW - W*0.03), archPivot.y, archPivot.z},
			mmpdVec3{sx * (archHalfW + W*0.03), archPivot.y, archPivot.z},
			W*0.032, W*0.032, 10, true, true)
	}

	// 5. Pressurized oxygen cylinder underslung on -X side with regulator & hose.
	o2X := -bedW * 0.34
	o2Y := bedY * 0.56
	o2Z0 := -bedD * 0.30
	o2Z1 := bedD * 0.14
	o2R := W * 0.058
	mmpdAddCylinder(b.accent, mmpdVec3{o2X, o2Y, o2Z0}, mmpdVec3{o2X, o2Y, o2Z1}, o2R, o2R, segs/2+4, true, true)
	mmpdAddSphere(b.accent, mmpdVec3{o2X, o2Y, o2Z0}, o2R, 6, segs/2+4)
	// Steel regulator valve and pressure gauge.
	mmpdAddCylinder(b.steel, mmpdVec3{o2X, o2Y, o2Z0 - o2R*0.8}, mmpdVec3{o2X, o2Y, o2Z0 - o2R*2.0}, o2R*0.32, o2R*0.26, 8, true, true)
	mmpdAddCylinder(b.cross, mmpdVec3{o2X, o2Y + o2R*0.5, o2Z0 - o2R*1.5}, mmpdVec3{o2X, o2Y + o2R*0.95, o2Z0 - o2R*1.5}, o2R*0.30, o2R*0.30, 8, true, true)
	// Mounting cradle straps for oxygen tank.
	for _, cz := range []float64{o2Z0 + (o2Z1-o2Z0)*0.25, o2Z0 + (o2Z1-o2Z0)*0.75} {
		mmpdAddCylinder(b.chassis, mmpdVec3{o2X, o2Y, cz}, mmpdVec3{o2X, bedY - frameH*0.5, cz}, W*0.012, W*0.012, 6, true, true)
	}
	// Flexible oxygen hose routing up to the head rail.
	hosePts := []mmpdVec3{
		{o2X, o2Y, o2Z0 - o2R*1.8},
		{o2X - W*0.07, o2Y + H*0.08, o2Z0 - D*0.04},
		{-bedW * 0.44, bedY + H*0.04, -bedD * 0.34},
		{-bedW * 0.24, matY + matH*0.5, -bedD * 0.35},
	}
	mmpdAddTubePath(b.steel, hosePts, W*0.008, 6, true)

	// 6. Telescoping IV pole & transparent bio-gel infusion bag at -X head corner.
	poleX := -bedW * 0.52
	poleZ := -bedD * 0.36
	poleTopY := H * 0.96
	mmpdAddCylinder(b.steel, mmpdVec3{poleX, bedY, poleZ}, mmpdVec3{poleX, poleTopY, poleZ}, W*0.011, W*0.009, 8, true, true)
	mmpdAddCylinder(b.steel, mmpdVec3{poleX - W*0.08, poleTopY - H*0.02, poleZ}, mmpdVec3{poleX + W*0.08, poleTopY - H*0.02, poleZ}, W*0.007, W*0.007, 6, true, true)
	// Hanging transparent infusion bag with glowing fluid inside.
	bagY := poleTopY - H*0.11
	bagX := poleX + W*0.055
	mmpdAddBox(b.glass, mmpdVec3{bagX, bagY, poleZ}, W*0.075, H*0.13, D*0.032)
	mmpdAddBox(b.emissive, mmpdVec3{bagX, bagY - H*0.015, poleZ}, W*0.055, H*0.085, D*0.018)

	// 7. Ruggedized field triage monitor clipped to +X rail.
	monX := bedW*0.5 + W*0.10
	monZ := -bedD*0.24 + rng.rangeFloat(-D*0.04, D*0.04)
	monY := bedY + H*0.19
	mmpdAddCylinder(b.steel, mmpdVec3{bedW * 0.48, bedY + H*0.05, monZ}, mmpdVec3{monX, monY - H*0.06, monZ}, W*0.013, W*0.011, 8, true, true)
	ux := mmpdVec3{0.20, 0, 0.98}.norm()
	uy := mmpdVec3{-0.18, 0.98, 0.04}.norm()
	uz := ux.cross(uy).norm()
	mmpdAddOrientedBox(b.shell, mmpdVec3{monX, monY, monZ}, ux, uy, uz, D*0.17, H*0.13, W*0.034)
	mmpdAddOrientedBox(b.emissive, mmpdVec3{monX, monY, monZ}.add(uz.scale(W*0.019)), ux, uy, uz, D*0.135, H*0.095, W*0.006)
	// Mil-spec antenna stub & status beacon on monitor top.
	mmpdAddCylinder(b.chassis, mmpdVec3{monX, monY + H*0.065, monZ - D*0.06}, mmpdVec3{monX, monY + H*0.16, monZ - D*0.06}, W*0.006, W*0.004, 6, true, true)
	mmpdAddSphere(b.emissive, mmpdVec3{monX, monY + H*0.075, monZ + D*0.05}, W*0.013, 5, 6)
}

func mmpdMaterials(style string, b *mmpdBuckets) []struct {
	sub *mmpdSubmesh
	mat scenemodel.Material
} {
	shellColor := math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.95, W: 1}
	shellRough := float32(0.26)
	shellMetal := float32(0.12)
	mattressColor := math3d.Vec4{X: 0.78, Y: 0.87, Z: 0.88, W: 1}
	mattressRough := float32(0.68)
	accentColor := math3d.Vec4{X: 0.08, Y: 0.56, Z: 0.62, W: 1}
	emissiveColor := math3d.Vec4{X: 0.12, Y: 0.92, Z: 0.78, W: 1}
	emissiveGlow := math3d.Vec3{X: 0.25, Y: 1.85, Z: 1.55}

	switch style {
	case mmpdStyleSurgery:
		mattressColor = math3d.Vec4{X: 0.20, Y: 0.34, Z: 0.38, W: 1}
		mattressRough = 0.62
		accentColor = math3d.Vec4{X: 0.10, Y: 0.44, Z: 0.68, W: 1}
		emissiveColor = math3d.Vec4{X: 0.16, Y: 0.82, Z: 1.0, W: 1}
		emissiveGlow = math3d.Vec3{X: 0.30, Y: 1.65, Z: 2.10}
	case mmpdStyleField:
		shellColor = math3d.Vec4{X: 0.30, Y: 0.35, Z: 0.25, W: 1}
		shellRough = 0.58
		shellMetal = 0.18
		mattressColor = math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.21, W: 1}
		mattressRough = 0.82
		accentColor = math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.88, W: 1}
		emissiveColor = math3d.Vec4{X: 0.22, Y: 0.95, Z: 0.52, W: 1}
		emissiveGlow = math3d.Vec3{X: 0.35, Y: 1.80, Z: 0.85}
	}

	return []struct {
		sub *mmpdSubmesh
		mat scenemodel.Material
	}{
		{
			sub: b.shell,
			mat: scenemodel.Material{
				Name:      "medpod_shell",
				BaseColor: shellColor,
				Roughness: shellRough,
				Metallic:  shellMetal,
			},
		},
		{
			sub: b.chassis,
			mat: scenemodel.Material{
				Name:      "medpod_chassis",
				BaseColor: math3d.Vec4{X: 0.17, Y: 0.20, Z: 0.24, W: 1},
				Roughness: 0.42,
				Metallic:  0.68,
			},
		},
		{
			sub: b.steel,
			mat: scenemodel.Material{
				Name:      "surgical_steel",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.84, W: 1},
				Roughness: 0.22,
				Metallic:  0.90,
			},
		},
		{
			sub: b.mattress,
			mat: scenemodel.Material{
				Name:      "bio_mattress",
				BaseColor: mattressColor,
				Roughness: mattressRough,
				Metallic:  0.02,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "medical_accent",
				BaseColor: accentColor,
				Roughness: 0.34,
				Metallic:  0.14,
			},
		},
		{
			sub: b.cross,
			mat: scenemodel.Material{
				Name:      "medical_cross_red",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.14, W: 1},
				Roughness: 0.34,
				Metallic:  0.08,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        "canopy_glass",
				BaseColor:   math3d.Vec4{X: 0.68, Y: 0.90, Z: 0.96, W: 0.32},
				Roughness:   0.09,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.emissive,
			mat: scenemodel.Material{
				Name:      "bio_monitor_emissive",
				BaseColor: emissiveColor,
				Emissive:  emissiveGlow,
				Roughness: 0.15,
				Metallic:  0.05,
			},
		},
	}
}

func mmpdBuildScene(opts mmpdOptions) (*scenemodel.Built, mmpdReport, error) {
	b := mmpdNewBuckets()
	rng := mmpdNewRNG(opts.Seed)

	switch opts.Style {
	case mmpdStyleAutopod:
		mmpdBuildAutopod(opts, rng, b)
	case mmpdStyleSurgery:
		mmpdBuildSurgery(opts, rng, b)
	case mmpdStyleField:
		mmpdBuildField(opts, rng, b)
	default:
		return nil, mmpdReport{}, fmt.Errorf("gen mesh medpod: unsupported style %q", opts.Style)
	}

	matDefs := mmpdMaterials(opts.Style, b)

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, def := range matDefs {
		for _, v := range def.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	yShift := float32(-minY)
	for _, def := range matDefs {
		for i := range def.sub.positions {
			def.sub.positions[i].Y += yShift
		}
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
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
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range def.sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("medpod")
	if err := root.AddChild(node); err != nil {
		return nil, mmpdReport{}, fmt.Errorf("gen mesh medpod: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"medpod": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "medpod",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mmpdReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		CanopyOpen: opts.CanopyOpen,
		Segments:   opts.Segments,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mmpdCleanVec3(bMin),
		BoundsMax:  mmpdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmpdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mmpdWriteGLB(outPath string, opts mmpdOptions) (mmpdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmpdReport{}, errors.New("gen mesh medpod: output path is required")
	}
	built, rep, err := mmpdBuildScene(opts)
	if err != nil {
		return mmpdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmpdReport{}, fmt.Errorf("gen mesh medpod: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmpdReport{}, fmt.Errorf("gen mesh medpod: mkdir: %w", err)
	}
	if err := mmpdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmpdReport{}, fmt.Errorf("gen mesh medpod: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmpdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmedpod-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}
