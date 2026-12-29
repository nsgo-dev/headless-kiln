package meshra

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

var MeshraisedbedCommand = &clikit.Command{
	Name:    "meshraisedbed",
	Summary: "Generate procedural raised garden planter bed GLBs (cedar vegetable bed, corrugated-steel herb bed, cold-frame planter)",
	Define:  mrsbDefine,
}

const (
	mrsbDefaultStyle  = "cedar"
	mrsbDefaultWidth  = 2.0
	mrsbDefaultDepth  = 1.1
	mrsbDefaultHeight = 0.55
	mrsbDefaultSeed   = int64(1)

	mrsbMinWidth  = 0.6
	mrsbMaxWidth  = 6.0
	mrsbMinDepth  = 0.5
	mrsbMaxDepth  = 3.0
	mrsbMinHeight = 0.25
	mrsbMaxHeight = 1.4
)

type mrsbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Plants bool
	Seed   int64
}

type mrsbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Plants    bool       `json:"plants"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Bytes     int        `json:"bytes,omitempty"`
}

type mrsbResult struct {
	clikit.Result
	mrsbReport
}

func mrsbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		plants  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrsbDefaultStyle, "planter bed `style`: cedar, corrugated, or coldframe")
	fs.Float64Var(&width, "width", mrsbDefaultWidth, "bed `width` along X in meters (0.6..6.0)")
	fs.Float64Var(&depth, "depth", mrsbDefaultDepth, "bed `depth` along Z in meters (0.5..3.0)")
	fs.Float64Var(&height, "height", mrsbDefaultHeight, "planter wall `height` in meters (0.25..1.4)")
	fs.BoolVar(&plants, "plants", true, "include crops, herbs, seedlings, plant-marker stakes, and garden props")
	fs.Int64Var(&seed, "seed", mrsbDefaultSeed, "deterministic PRNG `seed` for soil, foliage, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh raisedbed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh raisedbed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrsbValidStyle(style) {
			return clikit.Usagef("-style must be cedar, corrugated, or coldframe, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mrsbMinWidth || width > mrsbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", mrsbMinWidth, mrsbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrsbMinDepth || depth > mrsbMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", mrsbMinDepth, mrsbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mrsbMinHeight || height > mrsbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mrsbMinHeight, mrsbMaxHeight, height)
		}

		opts := mrsbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Plants: plants,
			Seed:   seed,
		}

		rep, err := mrsbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrsbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshraisedbed"},
			mrsbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, plants=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Plants, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrsbValidStyle(style string) bool {
	switch style {
	case "cedar", "corrugated", "coldframe":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mrsbRNG struct {
	state uint64
}

func mrsbNewRNG(seed int64) *mrsbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrsbRNG{state: s}
}

func (r *mrsbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrsbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrsbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math Helpers
// -----------------------------------------------------------------------------

type mrsbV3 struct {
	x, y, z float64
}

func mrsbAdd(a, b mrsbV3) mrsbV3 { return mrsbV3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mrsbSub(a, b mrsbV3) mrsbV3 { return mrsbV3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mrsbMul(a mrsbV3, s float64) mrsbV3 {
	return mrsbV3{a.x * s, a.y * s, a.z * s}
}
func mrsbDot(a, b mrsbV3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mrsbCross(a, b mrsbV3) mrsbV3 {
	return mrsbV3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mrsbLen(a mrsbV3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mrsbNorm(a mrsbV3) mrsbV3 {
	l := mrsbLen(a)
	if l < 1e-12 {
		return mrsbV3{0, 1, 0}
	}
	return mrsbV3{a.x / l, a.y / l, a.z / l}
}

func mrsbToVec3(v mrsbV3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// -----------------------------------------------------------------------------
// Mesh Builder
// -----------------------------------------------------------------------------

type mrsbMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrsbParts struct {
	wood         *mrsbMesh
	woodDark     *mrsbMesh
	steel        *mrsbMesh
	trim         *mrsbMesh
	soil         *mrsbMesh
	foliage      *mrsbMesh
	foliageLight *mrsbMesh
	accent       *mrsbMesh
	glass        *mrsbMesh
}

func mrsbNewParts() *mrsbParts {
	return &mrsbParts{
		wood:         &mrsbMesh{},
		woodDark:     &mrsbMesh{},
		steel:        &mrsbMesh{},
		trim:         &mrsbMesh{},
		soil:         &mrsbMesh{},
		foliage:      &mrsbMesh{},
		foliageLight: &mrsbMesh{},
		accent:       &mrsbMesh{},
		glass:        &mrsbMesh{},
	}
}

func (m *mrsbMesh) addVert(p, n mrsbV3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := mrsbNorm(n)
	m.positions = append(m.positions, mrsbToVec3(p))
	m.normals = append(m.normals, mrsbToVec3(nn))
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrsbMesh) addTriIdx(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrsbMesh) addFlatQuad(p0, p1, p2, p3 mrsbV3, uvScale float64) {
	e1 := mrsbSub(p1, p0)
	e2 := mrsbSub(p3, p0)
	n := mrsbCross(e1, e2)
	if mrsbLen(n) < 1e-12 {
		n = mrsbCross(mrsbSub(p2, p1), mrsbSub(p0, p1))
	}
	if mrsbLen(n) < 1e-12 {
		return
	}
	n = mrsbNorm(n)
	w := mrsbLen(e1) * uvScale
	h := mrsbLen(e2) * uvScale
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, w, 0)
	i2 := m.addVert(p2, n, w, h)
	i3 := m.addVert(p3, n, 0, h)
	m.addTriIdx(i0, i1, i2)
	m.addTriIdx(i0, i2, i3)
}

func (m *mrsbMesh) addFlatTri(p0, p1, p2 mrsbV3, uvScale float64) {
	e1 := mrsbSub(p1, p0)
	e2 := mrsbSub(p2, p0)
	n := mrsbCross(e1, e2)
	if mrsbLen(n) < 1e-12 {
		return
	}
	n = mrsbNorm(n)
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, mrsbLen(e1)*uvScale, 0)
	i2 := m.addVert(p2, n, 0.5*mrsbLen(e1)*uvScale, mrsbLen(e2)*uvScale)
	m.addTriIdx(i0, i1, i2)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mrsbMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mrsbV3{cx, cy, cz},
		mrsbV3{1, 0, 0},
		mrsbV3{0, 1, 0},
		mrsbV3{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox adds a box centered at c with orthonormal axes ax, ay, az and extents sx, sy, sz.
func (m *mrsbMesh) addOrientedBox(c, ax, ay, az mrsbV3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx := mrsbMul(ax, sx*0.5)
	hy := mrsbMul(ay, sy*0.5)
	hz := mrsbMul(az, sz*0.5)

	// 8 corners: (-/-/-) to (+/+/+)
	pt := func(ix, iy, iz float64) mrsbV3 {
		return mrsbAdd(c, mrsbAdd(mrsbAdd(mrsbMul(hx, ix), mrsbMul(hy, iy)), mrsbMul(hz, iz)))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// Outward CCW faces
	m.addFlatQuad(p001, p101, p111, p011, 1.0) // +Z
	m.addFlatQuad(p100, p000, p010, p110, 1.0) // -Z
	m.addFlatQuad(p101, p100, p110, p111, 1.0) // +X
	m.addFlatQuad(p000, p001, p011, p010, 1.0) // -X
	m.addFlatQuad(p011, p111, p110, p010, 1.0) // +Y
	m.addFlatQuad(p000, p100, p101, p001, 1.0) // -Y
}

// addPyramidCap adds a low 4-sided pyramidal cap on top of a rectangular post.
func (m *mrsbMesh) addPyramidCap(cx, baseY, cz, sx, sz, capH float64) {
	hx := sx * 0.5
	hz := sz * 0.5
	p0 := mrsbV3{cx - hx, baseY, cz + hz}
	p1 := mrsbV3{cx + hx, baseY, cz + hz}
	p2 := mrsbV3{cx + hx, baseY, cz - hz}
	p3 := mrsbV3{cx - hx, baseY, cz - hz}
	apex := mrsbV3{cx, baseY + capH, cz}

	m.addFlatTri(p0, p1, apex, 2.0)
	m.addFlatTri(p1, p2, apex, 2.0)
	m.addFlatTri(p2, p3, apex, 2.0)
	m.addFlatTri(p3, p0, apex, 2.0)
}

// addCylinder adds a tapered cylinder/frustum between p0 and p1.
func (m *mrsbMesh) addCylinder(p0, p1 mrsbV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 5 {
		segs = 5
	}
	axis := mrsbSub(p1, p0)
	height := mrsbLen(axis)
	if height < 1e-6 {
		return
	}
	ay := mrsbNorm(axis)
	ref := mrsbV3{1, 0, 0}
	if math.Abs(mrsbDot(ay, ref)) > 0.9 {
		ref = mrsbV3{0, 0, 1}
	}
	ax := mrsbNorm(mrsbCross(ay, ref))
	az := mrsbNorm(mrsbCross(ax, ay))

	slope := (r0 - r1) / height
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mrsbAdd(mrsbMul(ax, ca), mrsbMul(az, sa))
		n := mrsbNorm(mrsbAdd(radial, mrsbMul(ay, slope)))

		v0 := mrsbAdd(p0, mrsbMul(radial, r0))
		v1 := mrsbAdd(p1, mrsbMul(radial, r1))
		ring0[i] = m.addVert(v0, n, u, 0)
		ring1[i] = m.addVert(v1, n, u, height)
	}

	for i := 0; i < segs; i++ {
		m.addTriIdx(ring0[i], ring1[i+1], ring0[i+1])
		m.addTriIdx(ring0[i], ring1[i], ring1[i+1])
	}

	if cap0 && r0 > 1e-5 {
		n0 := mrsbMul(ay, -1)
		centerIdx := m.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrsbAdd(mrsbMul(ax, ca), mrsbMul(az, sa))
			v := mrsbAdd(p0, mrsbMul(radial, r0))
			capVerts[i] = m.addVert(v, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTriIdx(centerIdx, capVerts[i], capVerts[next])
		}
	}

	if cap1 && r1 > 1e-5 {
		n1 := ay
		centerIdx := m.addVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrsbAdd(mrsbMul(ax, ca), mrsbMul(az, sa))
			v := mrsbAdd(p1, mrsbMul(radial, r1))
			capVerts[i] = m.addVert(v, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTriIdx(centerIdx, capVerts[next], capVerts[i])
		}
	}
}

// addEllipsoid adds a UV sphere scaled by (rx, ry, rz).
func (m *mrsbMesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	stride := lonSegs + 1
	base := uint32(len(m.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			p := mrsbV3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := mrsbNorm(mrsbV3{nx / math.Max(rx, 1e-4), ny / math.Max(ry, 1e-4), nz / math.Max(rz, 1e-4)})
			m.addVert(p, n, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := base + uint32(lat*stride+lon)
			i1 := i0 + 1
			i2 := i0 + uint32(stride)
			i3 := i2 + 1
			m.addTriIdx(i0, i1, i2)
			m.addTriIdx(i1, i3, i2)
		}
	}
}

// addLeaf adds a gently arched, cupped, double-sided botanical leaf blade.
func (m *mrsbMesh) addLeaf(base, dir, up mrsbV3, length, width, arch, cup float64) {
	d := mrsbNorm(dir)
	side := mrsbNorm(mrsbCross(up, d))
	if mrsbLen(side) < 1e-6 {
		side = mrsbV3{1, 0, 0}
	}
	nUp := mrsbNorm(mrsbCross(d, side))

	const segs = 4
	leftPts := make([]mrsbV3, segs+1)
	midPts := make([]mrsbV3, segs+1)
	rightPts := make([]mrsbV3, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Leaf width profile: narrow stem, broad middle, pointed tip.
		wFrac := math.Sin(math.Pow(t, 0.72) * math.Pi)
		if i == 0 {
			wFrac = 0.16
		}
		if i == segs {
			wFrac = 0.0
		}
		halfW := 0.5 * width * wFrac
		rise := arch*math.Sin(t*math.Pi*0.85) - 0.15*arch*t*t
		center := mrsbAdd(mrsbAdd(base, mrsbMul(d, length*t)), mrsbMul(nUp, rise))
		cupOffset := mrsbMul(nUp, cup*wFrac)
		midPts[i] = center
		leftPts[i] = mrsbAdd(mrsbSub(center, mrsbMul(side, halfW)), cupOffset)
		rightPts[i] = mrsbAdd(mrsbAdd(center, mrsbMul(side, halfW)), cupOffset)
	}

	// Build top and bottom faces so leaves are visible from every camera angle.
	for i := 0; i < segs; i++ {
		if i == segs-1 {
			tip := midPts[segs]
			m.addFlatTri(leftPts[i], midPts[i], tip, 4.0)
			m.addFlatTri(midPts[i], rightPts[i], tip, 4.0)
			// Backface
			m.addFlatTri(midPts[i], leftPts[i], tip, 4.0)
			m.addFlatTri(rightPts[i], midPts[i], tip, 4.0)
		} else {
			m.addFlatQuad(leftPts[i], midPts[i], midPts[i+1], leftPts[i+1], 4.0)
			m.addFlatQuad(midPts[i], rightPts[i], rightPts[i+1], midPts[i+1], 4.0)
			// Backface
			m.addFlatQuad(midPts[i], leftPts[i], leftPts[i+1], midPts[i+1], 4.0)
			m.addFlatQuad(rightPts[i], midPts[i], midPts[i+1], rightPts[i+1], 4.0)
		}
	}
}

// addClosedTube sweeps a circular tube along a closed 3D loop of points.
func (m *mrsbMesh) addClosedTube(pts []mrsbV3, radius float64, radialSegs int) {
	n := len(pts)
	if n < 3 || radius <= 1e-5 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	rings := make([][]uint32, n+1)
	for i := 0; i <= n; i++ {
		idx := i % n
		prev := pts[(idx-1+n)%n]
		next := pts[(idx+1)%n]
		tangent := mrsbNorm(mrsbSub(next, prev))
		up := mrsbV3{0, 1, 0}
		if math.Abs(mrsbDot(tangent, up)) > 0.92 {
			up = mrsbV3{1, 0, 0}
		}
		binorm := mrsbNorm(mrsbCross(tangent, up))
		norm := mrsbNorm(mrsbCross(binorm, tangent))

		ring := make([]uint32, radialSegs+1)
		uLoop := float64(i) / float64(n)
		for j := 0; j <= radialSegs; j++ {
			vRing := float64(j) / float64(radialSegs)
			ang := vRing * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mrsbAdd(mrsbMul(binorm, ca), mrsbMul(norm, sa))
			pos := mrsbAdd(pts[idx], mrsbMul(dir, radius))
			ring[j] = m.addVert(pos, dir, uLoop*4.0, vRing)
		}
		rings[i] = ring
	}
	for i := 0; i < n; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			m.addTriIdx(a, b, c)
			m.addTriIdx(a, c, d)
		}
	}
}

// addOpenTube sweeps a circular tube along an open 3D polyline.
func (m *mrsbMesh) addOpenTube(pts []mrsbV3, radius float64, radialSegs int) {
	n := len(pts)
	if n < 2 || radius <= 1e-5 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		var tangent mrsbV3
		switch i {
		case 0:
			tangent = mrsbNorm(mrsbSub(pts[1], pts[0]))
		case n - 1:
			tangent = mrsbNorm(mrsbSub(pts[n-1], pts[n-2]))
		default:
			tangent = mrsbNorm(mrsbSub(pts[i+1], pts[i-1]))
		}
		up := mrsbV3{0, 1, 0}
		if math.Abs(mrsbDot(tangent, up)) > 0.92 {
			up = mrsbV3{1, 0, 0}
		}
		binorm := mrsbNorm(mrsbCross(tangent, up))
		norm := mrsbNorm(mrsbCross(binorm, tangent))

		ring := make([]uint32, radialSegs+1)
		uLoop := float64(i) / float64(n-1)
		for j := 0; j <= radialSegs; j++ {
			vRing := float64(j) / float64(radialSegs)
			ang := vRing * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mrsbAdd(mrsbMul(binorm, ca), mrsbMul(norm, sa))
			pos := mrsbAdd(pts[i], mrsbMul(dir, radius))
			ring[j] = m.addVert(pos, dir, uLoop*2.0, vRing)
		}
		rings[i] = ring
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			m.addTriIdx(a, b, c)
			m.addTriIdx(a, c, d)
		}
	}
}

// addSoilGrid adds a smooth organic height-field soil surface over [x0..x1] x [z0..z1].
func (m *mrsbMesh) addSoilGrid(x0, z0, x1, z1 float64, nx, nz int, yFn func(x, z float64) float64) {
	if nx < 2 {
		nx = 2
	}
	if nz < 2 {
		nz = 2
	}
	dx := (x1 - x0) / float64(nx)
	dz := (z1 - z0) / float64(nz)
	epsX := dx * 0.5
	epsZ := dz * 0.5
	stride := nx + 1
	base := uint32(len(m.positions))

	for iz := 0; iz <= nz; iz++ {
		vz := float64(iz) / float64(nz)
		z := z0 + vz*(z1-z0)
		for ix := 0; ix <= nx; ix++ {
			ux := float64(ix) / float64(nx)
			x := x0 + ux*(x1-x0)
			y := yFn(x, z)
			dydx := (yFn(x+epsX, z) - yFn(x-epsX, z)) / (2.0 * epsX)
			dydz := (yFn(x, z+epsZ) - yFn(x, z-epsZ)) / (2.0 * epsZ)
			n := mrsbNorm(mrsbV3{-dydx, 1.0, -dydz})
			m.addVert(mrsbV3{x, y, z}, n, ux*(x1-x0), vz*(z1-z0))
		}
	}
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			i0 := base + uint32(iz*stride+ix)
			i1 := i0 + 1
			i2 := i0 + uint32(stride)
			i3 := i2 + 1
			m.addTriIdx(i0, i2, i1)
			m.addTriIdx(i1, i2, i3)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Botanical & Prop Helpers
// -----------------------------------------------------------------------------

// mrsbAddCabbage adds a layered leafy cabbage / lettuce rosette at (x, y, z).
func mrsbAddCabbage(p *mrsbParts, rng *mrsbRNG, x, y, z, radius float64) {
	// Crisp inner heart
	p.foliageLight.addEllipsoid(x, y+radius*0.42, z, radius*0.44, radius*0.38, radius*0.44, 6, 8)

	// Inner curled leaves
	innerCount := 5
	baseAngle := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < innerCount; i++ {
		ang := baseAngle + float64(i)*2.0*math.Pi/float64(innerCount) + rng.rangeF(-0.18, 0.18)
		dir := mrsbNorm(mrsbV3{math.Cos(ang) * 0.72, 0.68, math.Sin(ang) * 0.72})
		p.foliageLight.addLeaf(
			mrsbV3{x, y + radius*0.18, z},
			dir,
			mrsbV3{0, 1, 0},
			radius*0.92,
			radius*0.64,
			radius*0.20,
			radius*0.12,
		)
	}

	// Outer broad spreading leaves
	outerCount := 7
	for i := 0; i < outerCount; i++ {
		ang := baseAngle + 0.38 + float64(i)*2.0*math.Pi/float64(outerCount) + rng.rangeF(-0.14, 0.14)
		dir := mrsbNorm(mrsbV3{math.Cos(ang) * 0.92, 0.34 + rng.rangeF(-0.06, 0.08), math.Sin(ang) * 0.92})
		p.foliage.addLeaf(
			mrsbV3{x, y + radius*0.08, z},
			dir,
			mrsbV3{0, 1, 0},
			radius*1.28,
			radius*0.82,
			radius*0.24,
			radius*0.10,
		)
	}
}

// mrsbAddCarrotCluster adds a peeking carrot crown with feathery green frond shoots.
func mrsbAddCarrotCluster(p *mrsbParts, rng *mrsbRNG, x, y, z, scale float64) {
	// Orange carrot shoulder peeking out of the soil
	crownR := 0.024 * scale
	p.accent.addEllipsoid(x, y+0.008*scale, z, crownR, 0.018*scale, crownR, 5, 7)

	fronds := 6
	baseAng := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < fronds; i++ {
		ang := baseAng + float64(i)*2.0*math.Pi/float64(fronds) + rng.rangeF(-0.22, 0.22)
		spread := rng.rangeF(0.35, 0.72)
		dir := mrsbNorm(mrsbV3{math.Cos(ang) * spread, rng.rangeF(0.72, 1.0), math.Sin(ang) * spread})
		mesh := p.foliage
		if i%2 == 0 {
			mesh = p.foliageLight
		}
		mesh.addLeaf(
			mrsbV3{x, y + 0.016*scale, z},
			dir,
			mrsbV3{0, 1, 0},
			rng.rangeF(0.11, 0.17)*scale,
			rng.rangeF(0.028, 0.042)*scale,
			0.032*scale,
			0.006*scale,
		)
	}
}

// mrsbAddCropBush adds a leafy garden crop plant with small ripening fruit accents.
func mrsbAddCropBush(p *mrsbParts, rng *mrsbRNG, x, y, z, scale float64) {
	stemH := 0.16 * scale
	p.foliage.addCylinder(mrsbV3{x, y - 0.01, z}, mrsbV3{x, y + stemH, z}, 0.010*scale, 0.006*scale, 6, false, true)

	leaves := 8
	baseAng := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < leaves; i++ {
		tier := float64(i) / float64(leaves)
		ang := baseAng + float64(i)*2.39996 // golden angle spiral
		hOff := (0.04 + tier*0.12) * scale
		dir := mrsbNorm(mrsbV3{math.Cos(ang) * 0.85, 0.42 + rng.rangeF(-0.12, 0.18), math.Sin(ang) * 0.85})
		target := p.foliage
		if i >= leaves-3 {
			target = p.foliageLight
		}
		target.addLeaf(
			mrsbV3{x, y + hOff, z},
			dir,
			mrsbV3{0, 1, 0},
			rng.rangeF(0.085, 0.125)*scale,
			rng.rangeF(0.045, 0.068)*scale,
			0.024*scale,
			0.008*scale,
		)
	}

	// 2-3 vibrant ripening fruits nestled among the leaves
	for i := 0; i < 3; i++ {
		ang := baseAng + float64(i)*2.1 + rng.rangeF(-0.2, 0.2)
		r := rng.rangeF(0.028, 0.048) * scale
		fy := y + rng.rangeF(0.065, 0.125)*scale
		fr := rng.rangeF(0.016, 0.022) * scale
		p.accent.addEllipsoid(x+math.Cos(ang)*r, fy, z+math.Sin(ang)*r, fr, fr*0.92, fr, 5, 7)
	}
}

// mrsbAddHerbClump adds a bushy aromatic herb clump (basil/rosemary/lavender) with blossom tips.
func mrsbAddHerbClump(p *mrsbParts, rng *mrsbRNG, x, y, z, radius float64, withBlossoms bool) {
	stalks := 7
	baseAng := rng.rangeF(0, 2.0*math.Pi)
	for i := 0; i < stalks; i++ {
		ang := baseAng + float64(i)*2.0*math.Pi/float64(stalks) + rng.rangeF(-0.25, 0.25)
		dist := rng.rangeF(0.0, radius*0.32)
		sx := x + math.Cos(ang)*dist
		sz := z + math.Sin(ang)*dist
		h := rng.rangeF(0.11, 0.19) * (radius / 0.12)
		leanX := math.Cos(ang) * radius * 0.35
		leanZ := math.Sin(ang) * radius * 0.35
		top := mrsbV3{sx + leanX, y + h, sz + leanZ}
		p.foliage.addCylinder(mrsbV3{sx, y - 0.01, sz}, top, 0.005, 0.003, 5, false, true)

		// Pair of opposing leaves along each stalk
		for k := 0; k < 2; k++ {
			t := 0.38 + float64(k)*0.36
			lBase := mrsbAdd(mrsbV3{sx, y, sz}, mrsbMul(mrsbSub(top, mrsbV3{sx, y, sz}), t))
			lAng := ang + float64(k)*1.4 + rng.rangeF(-0.3, 0.3)
			mesh := p.foliage
			if k == 1 && i%2 == 0 {
				mesh = p.foliageLight
			}
			mesh.addLeaf(
				lBase,
				mrsbNorm(mrsbV3{math.Cos(lAng), 0.45, math.Sin(lAng)}),
				mrsbV3{0, 1, 0},
				0.068*(radius/0.12),
				0.036*(radius/0.12),
				0.016,
				0.006,
			)
		}
		if withBlossoms && i%2 == 0 {
			p.accent.addEllipsoid(top.x, top.y+0.012, top.z, 0.012, 0.022, 0.012, 5, 6)
		}
	}
}

// mrsbAddSeedling adds a tender young cold-frame seedling with stem and paired leaves.
func mrsbAddSeedling(p *mrsbParts, rng *mrsbRNG, x, y, z, scale float64) {
	stemH := rng.rangeF(0.055, 0.095) * scale
	tiltX := rng.rangeF(-0.012, 0.012) * scale
	tiltZ := rng.rangeF(-0.012, 0.012) * scale
	top := mrsbV3{x + tiltX, y + stemH, z + tiltZ}
	p.foliageLight.addCylinder(mrsbV3{x, y - 0.008, z}, top, 0.0042*scale, 0.003*scale, 5, false, true)

	ang := rng.rangeF(0, 2.0*math.Pi)
	// Paired cotyledons
	for s := 0; s < 2; s++ {
		a := ang + float64(s)*math.Pi
		dir := mrsbNorm(mrsbV3{math.Cos(a) * 0.9, 0.35, math.Sin(a) * 0.9})
		p.foliageLight.addLeaf(top, dir, mrsbV3{0, 1, 0}, 0.048*scale, 0.030*scale, 0.010*scale, 0.004*scale)
	}
	// Smaller second pair of true leaves slightly above
	ang2 := ang + math.Pi*0.5 + rng.rangeF(-0.25, 0.25)
	for s := 0; s < 2; s++ {
		a := ang2 + float64(s)*math.Pi
		dir := mrsbNorm(mrsbV3{math.Cos(a) * 0.72, 0.65, math.Sin(a) * 0.72})
		p.foliage.addLeaf(mrsbAdd(top, mrsbV3{0, 0.006 * scale, 0}), dir, mrsbV3{0, 1, 0}, 0.038*scale, 0.024*scale, 0.009*scale, 0.003*scale)
	}
}

// mrsbAddPlantMarker adds a wooden plant-marker stake with a tilted label plaque.
func mrsbAddPlantMarker(p *mrsbParts, x, y, z, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	ax := mrsbV3{cy, 0, -sy}
	ay := mrsbV3{0, 1, 0}
	az := mrsbV3{sy, 0, cy}

	// Vertical stake
	p.woodDark.addOrientedBox(mrsbV3{x, y + 0.065, z}, ax, ay, az, 0.016, 0.14, 0.007)
	// Tilted label plaque facing viewer (+az tilted up 35 deg)
	tilt := 35.0 * math.Pi / 180.0
	ct, st := math.Cos(tilt), math.Sin(tilt)
	py := mrsbAdd(mrsbMul(ay, ct), mrsbMul(az, -st))
	pz := mrsbAdd(mrsbMul(ay, st), mrsbMul(az, ct))
	p.wood.addOrientedBox(mrsbV3{x, y + 0.132, z}, ax, py, pz, 0.072, 0.036, 0.008)
}

// mrsbAddHandTrowel adds a garden hand trowel leaning against the front wall of the planter.
func mrsbAddHandTrowel(p *mrsbParts, x, z, wallH float64) {
	// Lean angle: bottom rests on ground slightly in front of wall, handle leans back onto wall.
	tilt := -20.0 * math.Pi / 180.0
	ct, st := math.Cos(tilt), math.Sin(tilt)
	ax := mrsbV3{1, 0, 0}
	ay := mrsbV3{0, ct, st}
	az := mrsbV3{0, -st, ct}

	bladeLen := math.Min(0.15, wallH*0.36)
	handleLen := math.Min(0.13, wallH*0.30)
	base := mrsbV3{x, 0.012, z + 0.075}

	// Curved metal scoop blade (center + raised side wings)
	bladeCenter := mrsbAdd(base, mrsbMul(ay, bladeLen*0.5))
	p.steel.addOrientedBox(bladeCenter, ax, ay, az, 0.056, bladeLen, 0.005)
	wingL := mrsbAdd(bladeCenter, mrsbAdd(mrsbMul(ax, -0.030), mrsbMul(az, 0.007)))
	wingR := mrsbAdd(bladeCenter, mrsbAdd(mrsbMul(ax, 0.030), mrsbMul(az, 0.007)))
	p.steel.addOrientedBox(wingL, mrsbNorm(mrsbAdd(ax, mrsbMul(az, -0.35))), ay, mrsbNorm(mrsbAdd(az, mrsbMul(ax, 0.35))), 0.016, bladeLen*0.88, 0.005)
	p.steel.addOrientedBox(wingR, mrsbNorm(mrsbAdd(ax, mrsbMul(az, 0.35))), ay, mrsbNorm(mrsbAdd(az, mrsbMul(ax, -0.35))), 0.016, bladeLen*0.88, 0.005)

	// Neck + ferrule
	neckStart := mrsbAdd(base, mrsbMul(ay, bladeLen))
	neckEnd := mrsbAdd(neckStart, mrsbMul(ay, 0.035))
	p.steel.addCylinder(neckStart, neckEnd, 0.009, 0.013, 8, true, true)

	// Turned wooden handle
	handleEnd := mrsbAdd(neckEnd, mrsbMul(ay, handleLen))
	p.woodDark.addCylinder(neckEnd, handleEnd, 0.014, 0.017, 10, true, true)
}

// mrsbAddWateringCan adds a classic galvanized steel watering can resting on the ground beside the planter.
func mrsbAddWateringCan(p *mrsbParts, cx, cz, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	fwd := mrsbV3{cy, 0, sy}
	up := mrsbV3{0, 1, 0}

	bodyR := 0.095
	bodyH := 0.21
	base := mrsbV3{cx, 0.0, cz}
	top := mrsbV3{cx, bodyH, cz}

	// Main galvanized body + slight top rim + half-cover splash guard
	p.steel.addCylinder(base, top, bodyR, bodyR*0.92, 16, true, true)
	// Decorative horizontal bead rings
	p.steel.addCylinder(mrsbV3{cx, bodyH * 0.25, cz}, mrsbV3{cx, bodyH*0.25 + 0.012, cz}, bodyR*1.02, bodyR*1.02, 16, false, false)
	p.steel.addCylinder(mrsbV3{cx, bodyH * 0.78, cz}, mrsbV3{cx, bodyH*0.78 + 0.012, cz}, bodyR*0.97, bodyR*0.97, 16, false, false)

	// Long angled spout + flared sprinkler rose head
	spoutStart := mrsbAdd(mrsbV3{cx, 0.045, cz}, mrsbMul(fwd, bodyR*0.82))
	spoutEnd := mrsbAdd(mrsbV3{cx, bodyH + 0.065, cz}, mrsbMul(fwd, bodyR+0.20))
	p.steel.addCylinder(spoutStart, spoutEnd, 0.022, 0.011, 10, true, true)
	roseEnd := mrsbAdd(spoutEnd, mrsbMul(mrsbNorm(mrsbSub(spoutEnd, spoutStart)), 0.036))
	p.trim.addCylinder(spoutEnd, roseEnd, 0.012, 0.034, 12, true, true)

	// Arched top carry handle
	topPts := make([]mrsbV3, 9)
	for i := 0; i < 9; i++ {
		t := float64(i) / 8.0
		ang := t * math.Pi
		// Spans from rear to front across top
		fOff := -math.Cos(ang) * (bodyR * 0.88)
		hOff := bodyH - 0.01 + math.Sin(ang)*0.115
		topPts[i] = mrsbAdd(mrsbV3{cx, hOff, cz}, mrsbMul(fwd, fOff))
	}
	p.steel.addOpenTube(topPts, 0.008, 8)

	// Rear D-loop pouring handle
	rearPts := make([]mrsbV3, 9)
	for i := 0; i < 9; i++ {
		t := float64(i) / 8.0
		ang := t * math.Pi
		fOff := -bodyR*0.90 - math.Sin(ang)*0.075
		hOff := 0.045 + t*(bodyH-0.075)
		rearPts[i] = mrsbAdd(mrsbV3{cx, hOff, cz}, mrsbMul(fwd, fOff))
	}
	p.steel.addOpenTube(rearPts, 0.008, 8)

	// Small brace strut between spout and body top
	braceA := mrsbAdd(mrsbV3{cx, bodyH * 0.90, cz}, mrsbMul(fwd, bodyR*0.88))
	braceB := mrsbAdd(spoutStart, mrsbMul(mrsbSub(spoutEnd, spoutStart), 0.52))
	p.steel.addCylinder(braceA, braceB, 0.005, 0.005, 6, false, false)
	_ = up
}

// mrsbAddTerracottaPot adds a small terracotta starter pot sitting on the soil.
func mrsbAddTerracottaPot(p *mrsbParts, cx, y, cz, r, h float64) {
	p.accent.addCylinder(mrsbV3{cx, y, cz}, mrsbV3{cx, y + h*0.82, cz}, r*0.72, r*0.95, 12, true, true)
	p.accent.addCylinder(mrsbV3{cx, y + h*0.80, cz}, mrsbV3{cx, y + h, cz}, r*1.04, r*1.06, 12, true, true)
	p.soil.addCylinder(mrsbV3{cx, y + h*0.84, cz}, mrsbV3{cx, y + h*0.93, cz}, r*0.88, r*0.88, 10, false, true)
}

// -----------------------------------------------------------------------------
// Style 1: Cedar Timber Raised Vegetable Bed
// -----------------------------------------------------------------------------

func mrsbBuildCedar(p *mrsbParts, opts mrsbOptions, rng *mrsbRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	postW := math.Max(0.065, math.Min(0.11, math.Min(w, d)*0.085))
	plankT := math.Max(0.032, postW*0.48)
	capH := 0.028

	// 4 sturdy corner posts with pyramidal caps
	postCX := w*0.5 - postW*0.5
	postCZ := d*0.5 - postW*0.5
	postH := h + 0.045
	corners := [4][2]float64{
		{-postCX, -postCZ},
		{postCX, -postCZ},
		{postCX, postCZ},
		{-postCX, postCZ},
	}
	for _, c := range corners {
		p.woodDark.addBox(c[0], postH*0.5, c[1], postW, postH, postW)
		p.woodDark.addPyramidCap(c[0], postH, c[1], postW*1.08, postW*1.08, capH)
		// Corner iron reinforcement L-brackets near top and bottom
		for _, by := range []float64{h * 0.22, h * 0.78} {
			sx := 1.0
			if c[0] < 0 {
				sx = -1.0
			}
			sz := 1.0
			if c[1] < 0 {
				sz = -1.0
			}
			p.trim.addBox(c[0]+sx*postW*0.51, by, c[1], 0.008, 0.042, postW*0.72)
			p.trim.addBox(c[0], by, c[1]+sz*postW*0.51, postW*0.72, 0.042, 0.008)
		}
	}

	// Stacked horizontal cedar planks along all 4 sides
	courses := int(math.Round(h / 0.145))
	if courses < 2 {
		courses = 2
	}
	if courses > 8 {
		courses = 8
	}
	gap := 0.006
	plankH := (h - gap*float64(courses-1)) / float64(courses)
	frontSpan := w - postW*1.85
	sideSpan := d - postW*1.85

	for i := 0; i < courses; i++ {
		cy := plankH*0.5 + float64(i)*(plankH+gap)
		// Front (+Z) and Back (-Z) planks
		for _, sz := range []float64{-1.0, 1.0} {
			zPos := sz * (d*0.5 - postW*0.5)
			jitter := rng.rangeF(-0.002, 0.002)
			p.wood.addBox(0, cy, zPos+jitter, frontSpan, plankH, plankT)
		}
		// Left (-X) and Right (+X) planks
		for _, sx := range []float64{-1.0, 1.0} {
			xPos := sx * (w*0.5 - postW*0.5)
			jitter := rng.rangeF(-0.002, 0.002)
			p.wood.addBox(xPos+jitter, cy, 0, plankT, plankH, sideSpan)
		}
	}

	// Top overhanging cedar ledge rail between corner posts
	ledgeW := postW * 1.18
	ledgeT := 0.032
	ledgeY := h + ledgeT*0.5
	p.wood.addBox(0, ledgeY, d*0.5-postW*0.5, frontSpan, ledgeT, ledgeW)
	p.wood.addBox(0, ledgeY, -d*0.5+postW*0.5, frontSpan, ledgeT, ledgeW)
	p.wood.addBox(w*0.5-postW*0.5, ledgeY, 0, ledgeW, ledgeT, sideSpan)
	p.wood.addBox(-w*0.5+postW*0.5, ledgeY, 0, ledgeW, ledgeT, sideSpan)

	// Mid-span vertical battens for longer beds
	if w >= 1.8 {
		p.woodDark.addBox(0, h*0.5, d*0.5-postW*0.25, postW*0.65, h, postW*0.45)
		p.woodDark.addBox(0, h*0.5, -d*0.5+postW*0.25, postW*0.65, h, postW*0.45)
	}

	// Rich dark furrowed soil bed inside
	inX := w*0.5 - postW*0.75
	inZ := d*0.5 - postW*0.75
	soilBaseY := h - 0.065
	rows := int(math.Max(2, math.Min(4, math.Round(d/0.34))))
	rowSpacing := (2.0 * inZ) / float64(rows)

	soilFn := func(x, z float64) float64 {
		// Edge taper slightly downward near walls
		nx := math.Abs(x) / math.Max(inX, 0.1)
		nz := math.Abs(z) / math.Max(inZ, 0.1)
		edgeDrop := 0.022 * math.Pow(math.Max(nx, nz), 3.0)
		// Furrow ridges running along X
		rowPhase := ((z + inZ) / rowSpacing) * 2.0 * math.Pi
		furrow := 0.022 * (0.5 - 0.5*math.Cos(rowPhase))
		// Subtle organic soil undulation
		organic := 0.008*math.Sin(x*5.7+z*3.1+float64(opts.Seed)) +
			0.005*math.Cos(x*9.3-z*7.4)
		return soilBaseY + furrow + organic - edgeDrop
	}
	p.soil.addSoilGrid(-inX, -inZ, inX, inZ, 26, 18, soilFn)

	if !opts.Plants {
		return
	}

	// Populate thriving rows of cabbages, carrots, and leafy fruiting crops
	marginX := math.Min(0.18, inX*0.28)
	usableX := math.Max(0.15, 2.0*(inX-marginX))
	for r := 0; r < rows; r++ {
		rowZ := -inZ + (float64(r)+0.5)*rowSpacing
		cropType := r % 3
		switch cropType {
		case 0: // Cabbages
			cols := int(math.Max(2, math.Round(usableX/0.36)))
			for c := 0; c < cols; c++ {
				u := 0.5
				if cols > 1 {
					u = float64(c) / float64(cols-1)
				}
				px := -(inX - marginX) + u*usableX + rng.rangeF(-0.025, 0.025)
				pz := rowZ + rng.rangeF(-0.02, 0.02)
				py := soilFn(px, pz)
				cabR := math.Min(0.125, rowSpacing*0.36) * rng.rangeF(0.88, 1.12)
				mrsbAddCabbage(p, rng, px, py, pz, cabR)
			}
		case 1: // Carrots
			cols := int(math.Max(3, math.Round(usableX/0.22)))
			for c := 0; c < cols; c++ {
				u := 0.5
				if cols > 1 {
					u = float64(c) / float64(cols-1)
				}
				px := -(inX - marginX) + u*usableX + rng.rangeF(-0.02, 0.02)
				pz := rowZ + rng.rangeF(-0.018, 0.018)
				py := soilFn(px, pz)
				mrsbAddCarrotCluster(p, rng, px, py, pz, rng.rangeF(0.85, 1.15))
			}
		default: // Leafy fruiting vegetable bushes
			cols := int(math.Max(2, math.Round(usableX/0.38)))
			for c := 0; c < cols; c++ {
				u := 0.5
				if cols > 1 {
					u = float64(c) / float64(cols-1)
				}
				px := -(inX - marginX) + u*usableX + rng.rangeF(-0.025, 0.025)
				pz := rowZ + rng.rangeF(-0.02, 0.02)
				py := soilFn(px, pz)
				mrsbAddCropBush(p, rng, px, py, pz, rng.rangeF(0.90, 1.15))
			}
		}

		// Plant-marker stake at the right end of each row
		mx := inX - 0.06
		mz := rowZ
		mrsbAddPlantMarker(p, mx, soilFn(mx, mz), mz, rng.rangeF(-0.18, 0.18))
	}

	// Leaning hand trowel against the front-right cedar wall
	mrsbAddHandTrowel(p, w*0.28, d*0.5, h)
}

// -----------------------------------------------------------------------------
// Style 2: Corrugated Galvanized Steel Oval/Stadium Herb Planter
// -----------------------------------------------------------------------------

// mrsbStadiumPoint returns position and outward normal at parameter t in [0, 1) around a stadium/rounded-rect loop.
func mrsbStadiumPoint(t, halfW, halfD, cornerR float64) (mrsbV3, mrsbV3) {
	straightX := math.Max(0.0, halfW-cornerR)
	straightZ := math.Max(0.0, halfD-cornerR)
	arcLen := 0.5 * math.Pi * cornerR
	segLens := [8]float64{
		2 * straightX, // +Z front edge (-sx -> +sx)
		arcLen,        // +X/+Z corner
		2 * straightZ, // +X right edge (+sz -> -sz)
		arcLen,        // +X/-Z corner
		2 * straightX, // -Z back edge (+sx -> -sx)
		arcLen,        // -X/-Z corner
		2 * straightZ, // -X left edge (-sz -> +sz)
		arcLen,        // -X/+Z corner
	}
	perim := 0.0
	for _, l := range segLens {
		perim += l
	}
	s := math.Mod(t, 1.0) * perim
	if s < 0 {
		s += perim
	}

	// Walk segments CCW in XZ (looking from +Y: +Z -> +X -> -Z -> -X -> +Z)
	if s < segLens[0] {
		u := 0.0
		if segLens[0] > 0 {
			u = s / segLens[0]
		}
		return mrsbV3{-straightX + 2*straightX*u, 0, halfD}, mrsbV3{0, 0, 1}
	}
	s -= segLens[0]
	if s < segLens[1] {
		ang := (s / arcLen) * (0.5 * math.Pi) // 0 at +Z to pi/2 at +X
		nx, nz := math.Sin(ang), math.Cos(ang)
		return mrsbV3{straightX + cornerR*nx, 0, straightZ + cornerR*nz}, mrsbV3{nx, 0, nz}
	}
	s -= segLens[1]
	if s < segLens[2] {
		u := 0.0
		if segLens[2] > 0 {
			u = s / segLens[2]
		}
		return mrsbV3{halfW, 0, straightZ - 2*straightZ*u}, mrsbV3{1, 0, 0}
	}
	s -= segLens[2]
	if s < segLens[3] {
		ang := (s / arcLen) * (0.5 * math.Pi) // 0 at +X to pi/2 at -Z
		nx, nz := math.Cos(ang), -math.Sin(ang)
		return mrsbV3{straightX + cornerR*nx, 0, -straightZ + cornerR*nz}, mrsbV3{nx, 0, nz}
	}
	s -= segLens[3]
	if s < segLens[4] {
		u := 0.0
		if segLens[4] > 0 {
			u = s / segLens[4]
		}
		return mrsbV3{straightX - 2*straightX*u, 0, -halfD}, mrsbV3{0, 0, -1}
	}
	s -= segLens[4]
	if s < segLens[5] {
		ang := (s / arcLen) * (0.5 * math.Pi) // 0 at -Z to pi/2 at -X
		nx, nz := -math.Sin(ang), -math.Cos(ang)
		return mrsbV3{-straightX + cornerR*nx, 0, -straightZ + cornerR*nz}, mrsbV3{nx, 0, nz}
	}
	s -= segLens[5]
	if s < segLens[6] {
		u := 0.0
		if segLens[6] > 0 {
			u = s / segLens[6]
		}
		return mrsbV3{-halfW, 0, -straightZ + 2*straightZ*u}, mrsbV3{-1, 0, 0}
	}
	s -= segLens[6]
	ang := math.Min(1.0, s/arcLen) * (0.5 * math.Pi) // 0 at -X to pi/2 at +Z
	nx, nz := -math.Cos(ang), math.Sin(ang)
	return mrsbV3{-straightX + cornerR*nx, 0, straightZ + cornerR*nz}, mrsbV3{nx, 0, nz}
}

func mrsbBuildCorrugated(p *mrsbParts, opts mrsbOptions, rng *mrsbRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	halfW := w * 0.5
	halfD := d * 0.5
	cornerR := math.Min(halfW, halfD) * 0.85

	// Perimeter length for choosing corrugation frequency
	straightX := math.Max(0.0, halfW-cornerR)
	straightZ := math.Max(0.0, halfD-cornerR)
	perim := 4*straightX + 4*straightZ + 2*math.Pi*cornerR
	waves := math.Max(18, math.Round(perim/0.075))
	samples := int(waves) * 4
	if samples < 72 {
		samples = 72
	}
	if samples > 240 {
		samples = 240
	}

	amp := 0.011
	wallThick := 0.014

	// Build corrugated outer and inner steel walls
	outerBot := make([]mrsbV3, samples)
	outerTop := make([]mrsbV3, samples)
	innerBot := make([]mrsbV3, samples)
	innerTop := make([]mrsbV3, samples)
	rimPts := make([]mrsbV3, samples)

	for i := 0; i < samples; i++ {
		t := float64(i) / float64(samples)
		pt, nrm := mrsbStadiumPoint(t, halfW, halfD, cornerR)
		wave := amp * math.Sin(t*waves*2.0*math.Pi)
		oP := mrsbAdd(pt, mrsbMul(nrm, wave))
		iP := mrsbAdd(pt, mrsbMul(nrm, wave-wallThick))

		outerBot[i] = mrsbV3{oP.x, 0, oP.z}
		outerTop[i] = mrsbV3{oP.x, h, oP.z}
		innerBot[i] = mrsbV3{iP.x, 0, iP.z}
		innerTop[i] = mrsbV3{iP.x, h, iP.z}
		rimPts[i] = mrsbV3{pt.x - nrm.x*(wallThick*0.5), h, pt.z - nrm.z*(wallThick*0.5)}
	}

	for i := 0; i < samples; i++ {
		next := (i + 1) % samples
		// Outer corrugated face (CCW outward)
		p.steel.addFlatQuad(outerBot[i], outerBot[next], outerTop[next], outerTop[i], 2.0)
		// Inner corrugated face (CCW inward)
		p.steel.addFlatQuad(innerBot[next], innerBot[i], innerTop[i], innerTop[next], 2.0)
	}

	// Rolled top safety rubber/steel rim tube & thin base flange
	p.trim.addClosedTube(rimPts, 0.018, 10)
	basePts := make([]mrsbV3, samples)
	for i := 0; i < samples; i++ {
		basePts[i] = mrsbV3{rimPts[i].x, 0.008, rimPts[i].z}
	}
	p.trim.addClosedTube(basePts, 0.008, 6)

	// Vertical bolted panel seam strips at 4 cardinal points
	for _, t := range []float64{0.0, 0.25, 0.5, 0.75} {
		pt, nrm := mrsbStadiumPoint(t, halfW, halfD, cornerR)
		tangent := mrsbNorm(mrsbV3{-nrm.z, 0, nrm.x})
		seamCenter := mrsbAdd(mrsbV3{pt.x, h * 0.5, pt.z}, mrsbMul(nrm, amp+0.004))
		p.trim.addOrientedBox(seamCenter, tangent, mrsbV3{0, 1, 0}, nrm, 0.032, h-0.03, 0.008)
		// Rivets along seam
		for k := 0; k < 4; k++ {
			ry := 0.08 + float64(k)*(h-0.16)/3.0
			rPos := mrsbAdd(mrsbV3{pt.x, ry, pt.z}, mrsbMul(nrm, amp+0.009))
			p.steel.addEllipsoid(rPos.x, rPos.y, rPos.z, 0.007, 0.007, 0.007, 4, 6)
		}
	}

	// Dark loam soil fill inside the stadium footprint (radial ring fan from center)
	soilBaseY := h - 0.06
	soilFn := func(x, z float64) float64 {
		return soilBaseY +
			0.018*math.Exp(-(x*x/(halfW*halfW)+z*z/(halfD*halfD))*1.4) +
			0.007*math.Sin(x*6.2+z*4.5+float64(opts.Seed)) +
			0.004*math.Cos(x*8.1-z*7.3)
	}

	rings := 6
	ringSegs := 48
	centerIdx := p.soil.addVert(mrsbV3{0, soilFn(0, 0), 0}, mrsbV3{0, 1, 0}, 0.5, 0.5)
	ringVerts := make([][]uint32, rings)
	inHalfW := math.Max(0.1, halfW-wallThick-amp*0.3)
	inHalfD := math.Max(0.1, halfD-wallThick-amp*0.3)
	inCornerR := math.Min(inHalfW, inHalfD) * 0.85

	for r := 0; r < rings; r++ {
		frac := float64(r+1) / float64(rings)
		ringVerts[r] = make([]uint32, ringSegs)
		for s := 0; s < ringSegs; s++ {
			t := float64(s) / float64(ringSegs)
			pt, _ := mrsbStadiumPoint(t, inHalfW, inHalfD, inCornerR)
			x := pt.x * frac
			z := pt.z * frac
			y := soilFn(x, z)
			eps := 0.02
			dydx := (soilFn(x+eps, z) - soilFn(x-eps, z)) / (2 * eps)
			dydz := (soilFn(x, z+eps) - soilFn(x, z-eps)) / (2 * eps)
			n := mrsbNorm(mrsbV3{-dydx, 1, -dydz})
			ringVerts[r][s] = p.soil.addVert(mrsbV3{x, y, z}, n, 0.5+x/(2*inHalfW), 0.5+z/(2*inHalfD))
		}
	}
	for s := 0; s < ringSegs; s++ {
		next := (s + 1) % ringSegs
		p.soil.addTriIdx(centerIdx, ringVerts[0][s], ringVerts[0][next])
	}
	for r := 0; r < rings-1; r++ {
		for s := 0; s < ringSegs; s++ {
			next := (s + 1) % ringSegs
			a := ringVerts[r][s]
			b := ringVerts[r][next]
			c := ringVerts[r+1][next]
			dIdx := ringVerts[r+1][s]
			p.soil.addTriIdx(a, c, b)
			p.soil.addTriIdx(a, dIdx, c)
		}
	}

	if !opts.Plants {
		return
	}

	// Populate lush herb clusters across the oval bed
	clumpCols := int(math.Max(2, math.Round(w/0.42)))
	clumpRows := int(math.Max(2, math.Round(d/0.42)))
	for r := 0; r < clumpRows; r++ {
		vz := 0.5
		if clumpRows > 1 {
			vz = float64(r) / float64(clumpRows-1)
		}
		zBase := -(inHalfD * 0.58) + vz*(inHalfD*1.16)
		for c := 0; c < clumpCols; c++ {
			ux := 0.5
			if clumpCols > 1 {
				ux = float64(c) / float64(clumpCols-1)
			}
			xBase := -(inHalfW * 0.68) + ux*(inHalfW*1.36)
			px := xBase + rng.rangeF(-0.04, 0.04)
			pz := zBase + rng.rangeF(-0.035, 0.035)
			// Keep inside rounded corners
			if (px*px)/(inHalfW*inHalfW)+(pz*pz)/(inHalfD*inHalfD) > 0.82 {
				px *= 0.80
				pz *= 0.80
			}
			py := soilFn(px, pz)
			herbR := rng.rangeF(0.10, 0.145)
			mrsbAddHerbClump(p, rng, px, py, pz, herbR, (r+c)%2 == 0)
		}
	}

	// Pair of small wooden herb markers
	mrsbAddPlantMarker(p, -inHalfW*0.35, soilFn(-inHalfW*0.35, inHalfD*0.52), inHalfD*0.52, 0.12)
	mrsbAddPlantMarker(p, inHalfW*0.32, soilFn(inHalfW*0.32, inHalfD*0.52), inHalfD*0.52, -0.14)

	// Galvanized watering can resting on the ground beside the front-left of the bed
	mrsbAddWateringCan(p, -halfW*0.62, halfD+0.15, -0.45)
}

// -----------------------------------------------------------------------------
// Style 3: Cozy Cold-Frame Greenhouse Planter
// -----------------------------------------------------------------------------

func mrsbBuildColdFrame(p *mrsbParts, opts mrsbOptions, rng *mrsbRNG) {
	w := opts.Width
	d := opts.Depth
	frontH := opts.Height
	backH := frontH + math.Min(0.32, d*0.24) // Slanted roof slope for sun capture

	postW := math.Max(0.06, math.Min(0.095, math.Min(w, d)*0.08))
	plankT := math.Max(0.028, postW*0.46)

	postCX := w*0.5 - postW*0.5
	postCZ := d*0.5 - postW*0.5

	// 4 corner posts: front posts at frontH, back posts at backH
	p.woodDark.addBox(-postCX, frontH*0.5, postCZ, postW, frontH, postW)
	p.woodDark.addBox(postCX, frontH*0.5, postCZ, postW, frontH, postW)
	p.woodDark.addBox(-postCX, backH*0.5, -postCZ, postW, backH, postW)
	p.woodDark.addBox(postCX, backH*0.5, -postCZ, postW, backH, postW)

	// Front and back horizontal planks
	frontSpan := w - postW*1.85
	sideSpan := d - postW*1.85
	gap := 0.005

	addPlankWall := func(wallH, zPos float64) {
		courses := int(math.Max(2, math.Round(wallH/0.14)))
		ph := (wallH - gap*float64(courses-1)) / float64(courses)
		for i := 0; i < courses; i++ {
			cy := ph*0.5 + float64(i)*(ph+gap)
			p.wood.addBox(0, cy, zPos, frontSpan, ph, plankT)
		}
	}
	addPlankWall(frontH, d*0.5-postW*0.5)
	addPlankWall(backH, -d*0.5+postW*0.5)

	// Left and right side walls: rectangular lower courses up to frontH + slanted triangular upper gable
	sideCourses := int(math.Max(2, math.Round(frontH/0.14)))
	sidePH := (frontH - gap*float64(sideCourses-1)) / float64(sideCourses)
	for _, sx := range []float64{-1.0, 1.0} {
		xPos := sx * (w*0.5 - postW*0.5)
		for i := 0; i < sideCourses; i++ {
			cy := sidePH*0.5 + float64(i)*(sidePH+gap)
			p.wood.addBox(xPos, cy, 0, plankT, sidePH, sideSpan)
		}
		// Slanted upper side wedge prism from frontH (+Z) to backH (-Z)
		xOut := xPos + sx*plankT*0.5
		xIn := xPos - sx*plankT*0.5
		zFront := d*0.5 - postW*0.5
		zBack := -d*0.5 + postW*0.5
		if sx > 0 {
			// Right side (+X)
			p.wood.addFlatTri(mrsbV3{xOut, frontH, zFront}, mrsbV3{xOut, frontH, zBack}, mrsbV3{xOut, backH, zBack}, 1.5)
			p.wood.addFlatTri(mrsbV3{xIn, frontH, zBack}, mrsbV3{xIn, frontH, zFront}, mrsbV3{xIn, backH, zBack}, 1.5)
			p.wood.addFlatQuad(mrsbV3{xOut, frontH, zFront}, mrsbV3{xOut, backH, zBack}, mrsbV3{xIn, backH, zBack}, mrsbV3{xIn, frontH, zFront}, 1.5)
		} else {
			// Left side (-X)
			p.wood.addFlatTri(mrsbV3{xOut, frontH, zBack}, mrsbV3{xOut, frontH, zFront}, mrsbV3{xOut, backH, zBack}, 1.5)
			p.wood.addFlatTri(mrsbV3{xIn, frontH, zFront}, mrsbV3{xIn, frontH, zBack}, mrsbV3{xIn, backH, zBack}, 1.5)
			p.wood.addFlatQuad(mrsbV3{xIn, frontH, zFront}, mrsbV3{xIn, backH, zBack}, mrsbV3{xOut, backH, zBack}, mrsbV3{xOut, frontH, zFront}, 1.5)
		}
	}

	// Hinged slanted glass-paned sash lid propped open at ~22 degrees above closed slope!
	hingeZ := -d*0.5 + postW*0.35
	hingeY := backH
	closedSpanZ := d - postW*0.35
	closedDropY := backH - frontH
	lidLength := math.Sqrt(closedSpanZ*closedSpanZ+closedDropY*closedDropY) + 0.04
	closedAngle := math.Atan2(-closedDropY, closedSpanZ) // negative angle going forward (+Z)
	openBoost := 22.0 * math.Pi / 180.0
	lidAngle := closedAngle + openBoost // tilted upward so front is propped open

	lidW := w + 0.04
	railW := 0.055
	railT := 0.036

	// Orthonormal basis for the propped lid:
	// ax = +X, az = along lid from back hinge toward front edge, ay = lid normal (upward)
	ax := mrsbV3{1, 0, 0}
	az := mrsbV3{0, math.Sin(lidAngle), math.Cos(lidAngle)}
	ay := mrsbV3{0, math.Cos(lidAngle), -math.Sin(lidAngle)}
	hingeOrigin := mrsbV3{0, hingeY + railT*0.5, hingeZ}

	lidPt := func(lx, ly, lz float64) mrsbV3 {
		return mrsbAdd(hingeOrigin, mrsbAdd(mrsbAdd(mrsbMul(ax, lx), mrsbMul(ay, ly)), mrsbMul(az, lz)))
	}

	// Outer sash rails (back, front, left, right)
	p.woodDark.addOrientedBox(lidPt(0, 0, railW*0.5), ax, ay, az, lidW, railT, railW)
	p.woodDark.addOrientedBox(lidPt(0, 0, lidLength-railW*0.5), ax, ay, az, lidW, railT, railW)
	innerLen := lidLength - 2*railW
	p.woodDark.addOrientedBox(lidPt(-lidW*0.5+railW*0.5, 0, lidLength*0.5), ax, ay, az, railW, railT, innerLen)
	p.woodDark.addOrientedBox(lidPt(lidW*0.5-railW*0.5, 0, lidLength*0.5), ax, ay, az, railW, railT, innerLen)

	// Interior muntin dividers (2 panes for narrow beds, 3 panes for wider beds)
	panes := 2
	if w >= 1.8 {
		panes = 3
	}
	innerW := lidW - 2*railW
	paneW := innerW / float64(panes)
	muntinW := 0.028
	for i := 1; i < panes; i++ {
		mx := -innerW*0.5 + float64(i)*paneW
		p.woodDark.addOrientedBox(lidPt(mx, 0, lidLength*0.5), ax, ay, az, muntinW, railT*0.82, innerLen)
	}

	// Translucent glass panes seated inside the sash frame
	for i := 0; i < panes; i++ {
		px := -innerW*0.5 + (float64(i)+0.5)*paneW
		gw := paneW - muntinW*0.6
		gl := innerLen - 0.008
		p.glass.addOrientedBox(lidPt(px, 0, lidLength*0.5), ax, ay, az, gw, 0.007, gl)
	}

	// Front sash handle pull
	handleBase := lidPt(0, railT*0.5, lidLength-railW*0.45)
	p.trim.addOrientedBox(mrsbAdd(handleBase, mrsbMul(ay, 0.016)), ax, ay, az, 0.14, 0.014, 0.018)
	p.trim.addOrientedBox(mrsbAdd(handleBase, mrsbAdd(mrsbMul(ax, -0.058), mrsbMul(ay, 0.008))), ax, ay, az, 0.016, 0.018, 0.016)
	p.trim.addOrientedBox(mrsbAdd(handleBase, mrsbAdd(mrsbMul(ax, 0.058), mrsbMul(ay, 0.008))), ax, ay, az, 0.016, 0.018, 0.016)

	// Iron strap hinges along the rear top edge
	for _, hx := range []float64{-w * 0.34, w * 0.34} {
		p.trim.addBox(hx, backH-0.03, -d*0.5-0.006, 0.036, 0.075, 0.010)
		p.trim.addOrientedBox(lidPt(hx, railT*0.5+0.004, 0.038), ax, ay, az, 0.036, 0.008, 0.075)
		p.steel.addCylinder(mrsbV3{hx - 0.022, backH + 0.004, hingeZ - 0.012}, mrsbV3{hx + 0.022, backH + 0.004, hingeZ - 0.012}, 0.008, 0.008, 8, true, true)
	}

	// Two wooden prop stays resting on the side ledges holding the front of the sash open
	stayZFrac := 0.82
	for _, sx := range []float64{-1.0, 1.0} {
		stayX := sx * (w*0.5 - postW*0.5)
		topAnchor := lidPt(stayX, -railT*0.5, lidLength*stayZFrac)
		// Compute wall top height at z = topAnchor.z - 0.04
		botZ := math.Min(d*0.5-postW*0.5, topAnchor.z-0.04)
		uZ := (botZ - (-d*0.5 + postW*0.5)) / math.Max(0.1, d-postW)
		botY := backH + uZ*(frontH-backH)
		botAnchor := mrsbV3{stayX, botY, botZ}
		p.woodDark.addCylinder(botAnchor, topAnchor, 0.014, 0.014, 6, true, true)
	}

	// Rich dark seed-starting soil bed inside
	inX := w*0.5 - postW*0.78
	inZ := d*0.5 - postW*0.78
	soilBaseY := frontH - 0.075
	soilFn := func(x, z float64) float64 {
		return soilBaseY +
			0.009*math.Sin(x*5.2+float64(opts.Seed)) +
			0.006*math.Cos(z*7.5)
	}
	p.soil.addSoilGrid(-inX, -inZ, inX, inZ, 20, 14, soilFn)

	if !opts.Plants {
		return
	}

	// Neat rows of young seedlings inside the cold frame
	sRows := int(math.Max(2, math.Round(d/0.26)))
	sCols := int(math.Max(3, math.Round(w/0.24)))
	marginX := math.Min(0.15, inX*0.24)
	marginZ := math.Min(0.14, inZ*0.24)
	spanX := math.Max(0.1, 2*(inX-marginX))
	spanZ := math.Max(0.1, 2*(inZ-marginZ))

	for r := 0; r < sRows; r++ {
		vz := 0.5
		if sRows > 1 {
			vz = float64(r) / float64(sRows-1)
		}
		pzBase := -(inZ - marginZ) + vz*spanZ
		for c := 0; c < sCols; c++ {
			// Leave the back-right corner for starter terracotta pots
			if r == 0 && c == sCols-1 {
				continue
			}
			ux := 0.5
			if sCols > 1 {
				ux = float64(c) / float64(sCols-1)
			}
			px := -(inX - marginX) + ux*spanX + rng.rangeF(-0.018, 0.018)
			pz := pzBase + rng.rangeF(-0.016, 0.016)
			py := soilFn(px, pz)
			mrsbAddSeedling(p, rng, px, py, pz, rng.rangeF(0.85, 1.20))
		}
	}

	// Small terracotta starter pots tucked in the back-right corner
	potX := inX - 0.11
	potZ := -inZ + 0.11
	mrsbAddTerracottaPot(p, potX, soilFn(potX, potZ)-0.006, potZ, 0.052, 0.075)
	mrsbAddSeedling(p, rng, potX, soilFn(potX, potZ)+0.064, potZ, 0.85)
	if inX > 0.35 {
		pot2X := potX - 0.125
		mrsbAddTerracottaPot(p, pot2X, soilFn(pot2X, potZ)-0.006, potZ+0.02, 0.044, 0.065)
		mrsbAddSeedling(p, rng, pot2X, soilFn(pot2X, potZ+0.02)+0.054, potZ+0.02, 0.78)
	}

	// Seed-row marker near front-left
	mrsbAddPlantMarker(p, -inX+0.10, soilFn(-inX+0.10, inZ-0.08), inZ-0.08, 0.15)
}

// -----------------------------------------------------------------------------
// Model Assembly & GLB Export
// -----------------------------------------------------------------------------

func mrsbBuild(opts mrsbOptions) (*scenemodel.Built, mrsbReport, error) {
	if !mrsbValidStyle(opts.Style) {
		return nil, mrsbReport{}, fmt.Errorf("gen mesh raisedbed: invalid style %q", opts.Style)
	}

	rng := mrsbNewRNG(opts.Seed)
	p := mrsbNewParts()

	switch opts.Style {
	case "cedar":
		mrsbBuildCedar(p, opts, rng)
	case "corrugated":
		mrsbBuildCorrugated(p, opts, rng)
	case "coldframe":
		mrsbBuildColdFrame(p, opts, rng)
	}

	// Ground model cleanly at y = 0.
	allMeshes := []*mrsbMesh{
		p.wood, p.woodDark, p.steel, p.trim, p.soil,
		p.foliage, p.foliageLight, p.accent, p.glass,
	}
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	// Accent color varies by style: carrot orange (cedar), lavender-violet blossom (corrugated), terracotta (coldframe).
	accentColor := math3d.Vec4{X: 0.88, Y: 0.36, Z: 0.08, W: 1.0}
	accentRough := float32(0.50)
	switch opts.Style {
	case "corrugated":
		accentColor = math3d.Vec4{X: 0.56, Y: 0.34, Z: 0.78, W: 1.0}
		accentRough = 0.62
	case "coldframe":
		accentColor = math3d.Vec4{X: 0.74, Y: 0.37, Z: 0.23, W: 1.0}
		accentRough = 0.78
	}

	type mrsbMatDef struct {
		mesh *mrsbMesh
		mat  scenemodel.Material
	}
	defs := []mrsbMatDef{
		{
			mesh: p.wood,
			mat: scenemodel.Material{
				Name:      "raisedbed_wood",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.40, Z: 0.22, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.woodDark,
			mat: scenemodel.Material{
				Name:      "raisedbed_wood_dark",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.26, Z: 0.14, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.steel,
			mat: scenemodel.Material{
				Name:      "raisedbed_steel",
				BaseColor: math3d.Vec4{X: 0.69, Y: 0.72, Z: 0.75, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.82,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.trim,
			mat: scenemodel.Material{
				Name:      "raisedbed_trim",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Roughness: 0.54,
				Metallic:  0.42,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.soil,
			mat: scenemodel.Material{
				Name:      "raisedbed_soil",
				BaseColor: math3d.Vec4{X: 0.21, Y: 0.14, Z: 0.09, W: 1.0},
				Roughness: 0.94,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.foliage,
			mat: scenemodel.Material{
				Name:      "raisedbed_foliage",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.48, Z: 0.17, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.foliageLight,
			mat: scenemodel.Material{
				Name:      "raisedbed_foliage_light",
				BaseColor: math3d.Vec4{X: 0.38, Y: 0.66, Z: 0.22, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.accent,
			mat: scenemodel.Material{
				Name:      "raisedbed_accent",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: p.glass,
			mat: scenemodel.Material{
				Name:        "raisedbed_glass",
				BaseColor:   math3d.Vec4{X: 0.82, Y: 0.93, Z: 0.96, W: 0.34},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, d := range defs {
		if len(d.mesh.positions) == 0 || len(d.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.mesh.positions,
				Normals:   d.mesh.normals,
				UVs:       d.mesh.uvs,
				Indices:   authorwinding.FaceOutward(d.mesh.positions, d.mesh.normals, d.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range d.mesh.positions {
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
	nodeName := "raisedbed_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrsbReport{}, fmt.Errorf("gen mesh raisedbed: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mrsbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Plants:    opts.Plants,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrsbCleanVec3(bMin),
		BoundsMax: mrsbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrsbCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mrsbWriteGLB(outPath string, opts mrsbOptions) (mrsbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrsbReport{}, errors.New("gen mesh raisedbed: output path is required")
	}

	built, rep, err := mrsbBuild(opts)
	if err != nil {
		return mrsbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrsbReport{}, fmt.Errorf("gen mesh raisedbed: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrsbReport{}, fmt.Errorf("gen mesh raisedbed: mkdir: %w", err)
	}
	if err := mrsbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrsbReport{}, fmt.Errorf("gen mesh raisedbed: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mrsbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshraisedbed-*.tmp")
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
