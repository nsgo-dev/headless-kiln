package meshpo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mprgDefaultStyle    = "jumpgate"
	mprgDefaultWidth    = 6.0
	mprgDefaultDepth    = 2.4
	mprgDefaultHeight   = 6.4
	mprgDefaultSegments = 48
	mprgDefaultAperture = true
	mprgDefaultSeed     = int64(1)
	mprgMaxDim          = 200.0
	mprgMinSegments     = 16
	mprgMaxSegments     = 96
)

// mprgCommand builds the jumpgate, astrolabe and crystal styles of kiln gen mesh portal, the models kiln gen mesh portalring made before it was merged into portal.
var mprgCommand = &clikit.Command{
	Name:   "meshportal",
	Define: mprgDefine,
}

type mprgOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Segments int
	Aperture bool
	Seed     int64
}

type mprgReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Aperture  bool       `json:"aperture"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprgResult struct {
	clikit.Result
	mprgReport
}

func mprgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		segments int
		aperture bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprgDefaultStyle, "portal ring `style`: jumpgate, astrolabe, or crystal")
	fs.Float64Var(&width, "width", mprgDefaultWidth, "overall portal span `width` in meters (> 0, <= 200)")
	fs.Float64Var(&depth, "depth", mprgDefaultDepth, "portal base and ring `depth` in meters (> 0, <= 200)")
	fs.Float64Var(&height, "height", mprgDefaultHeight, "overall portal `height` in meters (> 0, <= 200)")
	fs.IntVar(&segments, "segments", mprgDefaultSegments, "radial ring `segments` (16..96)")
	fs.BoolVar(&aperture, "aperture", mprgDefaultAperture, "include translucent glowing warp or energy aperture membrane")
	fs.Int64Var(&seed, "seed", mprgDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh portal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh portal needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "jumpgate", "astrolabe", "crystal":
		default:
			return clikit.Usagef("-style must be jumpgate, astrolabe, or crystal, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mprgMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mprgMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mprgMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mprgMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mprgMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mprgMaxDim, height)
		}
		if segments < mprgMinSegments || segments > mprgMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mprgMinSegments, mprgMaxSegments, segments)
		}

		opts := mprgOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Segments: segments,
			Aperture: aperture,
			Seed:     seed,
		}

		rep, err := mprgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshportal"},
			mprgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, segments=%d, aperture=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Segments, rep.Aperture,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Vector math & deterministic PRNG ---

type mprgVec3 struct {
	x, y, z float64
}

func mprgAdd(a, b mprgVec3) mprgVec3           { return mprgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mprgSub(a, b mprgVec3) mprgVec3           { return mprgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mprgScale(v mprgVec3, s float64) mprgVec3 { return mprgVec3{v.x * s, v.y * s, v.z * s} }
func mprgDot(a, b mprgVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mprgCross(a, b mprgVec3) mprgVec3 {
	return mprgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mprgLen(v mprgVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mprgNorm(v mprgVec3) mprgVec3 {
	l := mprgLen(v)
	if l < 1e-12 {
		return mprgVec3{0, 1, 0}
	}
	return mprgVec3{v.x / l, v.y / l, v.z / l}
}

func mprgBasis(dir mprgVec3) (mprgVec3, mprgVec3, mprgVec3) {
	w := mprgNorm(dir)
	up := mprgVec3{0, 1, 0}
	if math.Abs(mprgDot(w, up)) > 0.96 {
		up = mprgVec3{1, 0, 0}
	}
	u := mprgNorm(mprgCross(up, w))
	v := mprgNorm(mprgCross(w, u))
	return u, v, w
}

func mprgRotEuler(v mprgVec3, rx, ry, rz float64) mprgVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mprgVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mprgVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mprgVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mprgRNG struct {
	state uint64
}

func mprgNewRNG(seed int64) *mprgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprgRNG{state: s}
}

func (r *mprgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mprgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// --- Submesh & procedural geometry primitives ---

type mprgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mprgSubmesh) addVertex(p, n mprgVec3, u, v float64) uint32 {
	nn := mprgNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mprgSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an oriented box with flat per-face normals and tiled UVs.
func (m *mprgSubmesh) addBox(center, size, rot mprgVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	xform := func(lx, ly, lz float64) mprgVec3 {
		return mprgAdd(center, mprgRotEuler(mprgVec3{lx, ly, lz}, rot.x, rot.y, rot.z))
	}
	xnorm := func(nx, ny, nz float64) mprgVec3 {
		return mprgNorm(mprgRotEuler(mprgVec3{nx, ny, nz}, rot.x, rot.y, rot.z))
	}

	type mprgFace struct {
		pts  [4][3]float64
		n    [3]float64
		u, v float64
	}
	faces := [6]mprgFace{
		// +Z
		{pts: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: [3]float64{0, 0, 1}, u: size.x, v: size.y},
		// -Z
		{pts: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: [3]float64{0, 0, -1}, u: size.x, v: size.y},
		// +X
		{pts: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: [3]float64{1, 0, 0}, u: size.z, v: size.y},
		// -X
		{pts: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: [3]float64{-1, 0, 0}, u: size.z, v: size.y},
		// +Y
		{pts: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: [3]float64{0, 1, 0}, u: size.x, v: size.z},
		// -Y
		{pts: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: [3]float64{0, -1, 0}, u: size.x, v: size.z},
	}

	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		fn := xnorm(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			p := xform(f.pts[i][0], f.pts[i][1], f.pts[i][2])
			idx[i] = m.addVertex(p, fn, uvs[i][0]*f.u, uvs[i][1]*f.v)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addTaperedBox appends a frustum-shaped box centered at center with bottom and top extents.
func (m *mprgSubmesh) addTaperedBox(center mprgVec3, botW, botD, topW, topD, height float64, rot mprgVec3) {
	bhx, bhz := botW*0.5, botD*0.5
	thx, thz := topW*0.5, topD*0.5
	hy := height * 0.5
	xform := func(p mprgVec3) mprgVec3 {
		return mprgAdd(center, mprgRotEuler(p, rot.x, rot.y, rot.z))
	}

	b := [4]mprgVec3{
		xform(mprgVec3{-bhx, -hy, bhz}),
		xform(mprgVec3{bhx, -hy, bhz}),
		xform(mprgVec3{bhx, -hy, -bhz}),
		xform(mprgVec3{-bhx, -hy, -bhz}),
	}
	t := [4]mprgVec3{
		xform(mprgVec3{-thx, hy, thz}),
		xform(mprgVec3{thx, hy, thz}),
		xform(mprgVec3{thx, hy, -thz}),
		xform(mprgVec3{-thx, hy, -thz}),
	}

	addFace := func(p0, p1, p2, p3 mprgVec3, uLen, vLen float64) {
		n := mprgNorm(mprgCross(mprgSub(p1, p0), mprgSub(p2, p0)))
		i0 := m.addVertex(p0, n, 0, 0)
		i1 := m.addVertex(p1, n, uLen, 0)
		i2 := m.addVertex(p2, n, uLen, vLen)
		i3 := m.addVertex(p3, n, 0, vLen)
		m.addQuad(i0, i1, i2, i3)
	}

	// Four tapered sides
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		uLen := mprgLen(mprgSub(b[ni], b[i]))
		addFace(b[i], b[ni], t[ni], t[i], uLen, height)
	}
	// Top (+Y) and Bottom (-Y)
	addFace(t[0], t[1], t[2], t[3], topW, topD)
	addFace(b[3], b[2], b[1], b[0], botW, botD)
}

// addCylinder appends a cylinder or frustum from p0 to p1 with optional end caps.
func (m *mprgSubmesh) addCylinder(p0, p1 mprgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mprgSub(p1, p0)
	length := mprgLen(axis)
	if length < 1e-7 {
		return
	}
	u, v, w := mprgBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgAdd(mprgScale(u, ca), mprgScale(v, sa))
		n := mprgNorm(mprgAdd(radial, mprgScale(w, slope)))
		q0 := mprgAdd(p0, mprgScale(radial, r0))
		q1 := mprgAdd(p1, mprgScale(radial, r1))
		ring0[i] = m.addVertex(q0, n, t, 0)
		ring1[i] = m.addVertex(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mprgScale(w, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mprgAdd(mprgScale(u, ca), mprgScale(v, sa))
			capVerts[i] = m.addVertex(mprgAdd(p0, mprgScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(cIdx, capVerts[ni], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mprgAdd(mprgScale(u, ca), mprgScale(v, sa))
			capVerts[i] = m.addVertex(mprgAdd(p1, mprgScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(cIdx, capVerts[i], capVerts[ni])
		}
	}
}

// addTorusArc appends a tubular torus or arc in the plane spanned by (axisU, axisV).
func (m *mprgSubmesh) addTorusArc(center, axisU, axisV mprgVec3, majorR, minorR, a0, a1 float64, majorSegs, minorSegs int, capEnds bool) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	uAxis := mprgNorm(axisU)
	vAxis := mprgNorm(axisV)
	wAxis := mprgNorm(mprgCross(uAxis, vAxis))
	vAxis = mprgNorm(mprgCross(wAxis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		ti := float64(i) / float64(majorSegs)
		ang := a0 + (a1-a0)*ti
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
		ringCenter := mprgAdd(center, mprgScale(radial, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tj := float64(j) / float64(minorSegs)
			phi := tj * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			outDir := mprgAdd(mprgScale(radial, cp), mprgScale(wAxis, sp))
			pt := mprgAdd(ringCenter, mprgScale(outDir, minorR))
			row[j] = m.addVertex(pt, outDir, ti*4.0, tj)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}

	if capEnds && math.Abs(a1-a0) < 2*math.Pi-1e-3 {
		addCap := func(ang float64, flip bool) {
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
			tangent := mprgAdd(mprgScale(uAxis, -sa), mprgScale(vAxis, ca))
			if flip {
				tangent = mprgScale(tangent, -1)
			}
			ringCenter := mprgAdd(center, mprgScale(radial, majorR))
			cIdx := m.addVertex(ringCenter, tangent, 0.5, 0.5)
			rim := make([]uint32, minorSegs)
			for j := 0; j < minorSegs; j++ {
				phi := float64(j) / float64(minorSegs) * 2 * math.Pi
				cp, sp := math.Cos(phi), math.Sin(phi)
				outDir := mprgAdd(mprgScale(radial, cp), mprgScale(wAxis, sp))
				pt := mprgAdd(ringCenter, mprgScale(outDir, minorR))
				rim[j] = m.addVertex(pt, tangent, 0.5+0.5*cp, 0.5+0.5*sp)
			}
			for j := 0; j < minorSegs; j++ {
				nj := (j + 1) % minorSegs
				if flip {
					m.addTri(cIdx, rim[j], rim[nj])
				} else {
					m.addTri(cIdx, rim[nj], rim[j])
				}
			}
		}
		addCap(a0, true)
		addCap(a1, false)
	}
}

// addProfileRing sweeps a closed 2D cross-section profile (dr = radial offset, dz = axial offset)
// around a circular arc in the (axisU, axisV) plane with crisp faceted bevel normals.
func (m *mprgSubmesh) addProfileRing(center, axisU, axisV mprgVec3, radius float64, profile [][2]float64, a0, a1 float64, segs int, capEnds bool) {
	nProf := len(profile)
	if nProf < 3 || segs < 2 {
		return
	}
	uAxis := mprgNorm(axisU)
	vAxis := mprgNorm(axisV)
	wAxis := mprgNorm(mprgCross(uAxis, vAxis))
	vAxis = mprgNorm(mprgCross(wAxis, uAxis))

	// Compute perimeter length for clean UV tiling.
	perim := 0.0
	pDist := make([]float64, nProf+1)
	for j := 0; j < nProf; j++ {
		nj := (j + 1) % nProf
		dr := profile[nj][0] - profile[j][0]
		dz := profile[nj][1] - profile[j][1]
		perim += math.Hypot(dr, dz)
		pDist[j+1] = perim
	}
	if perim < 1e-6 {
		perim = 1.0
	}

	// Ensure CCW profile winding in (r, z) so outward normals point away from profile center.
	signedArea := 0.0
	for j := 0; j < nProf; j++ {
		nj := (j + 1) % nProf
		signedArea += profile[j][0]*profile[nj][1] - profile[nj][0]*profile[j][1]
	}
	sign := 1.0
	if signedArea < 0 {
		sign = -1.0
	}

	// Build each longitudinal strip with hard edges along profile corners.
	for j := 0; j < nProf; j++ {
		nj := (j + 1) % nProf
		pA := profile[j]
		pB := profile[nj]
		er := pB[0] - pA[0]
		ez := pB[1] - pA[1]
		// Outward 2D normal for CCW polygon is (ez, -er) * sign.
		nr2d := ez * sign
		nz2d := -er * sign
		nl := math.Hypot(nr2d, nz2d)
		if nl < 1e-9 {
			continue
		}
		nr2d /= nl
		nz2d /= nl

		v0 := pDist[j] / perim
		v1 := pDist[j+1] / perim

		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ti := float64(i) / float64(segs)
			ang := a0 + (a1-a0)*ti
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
			normal := mprgNorm(mprgAdd(mprgScale(radial, nr2d), mprgScale(wAxis, nz2d)))

			posA := mprgAdd(center, mprgAdd(mprgScale(radial, radius+pA[0]), mprgScale(wAxis, pA[1])))
			posB := mprgAdd(center, mprgAdd(mprgScale(radial, radius+pB[0]), mprgScale(wAxis, pB[1])))
			uCoord := ti * math.Abs(a1-a0) * radius / (2 * math.Pi)
			rowA[i] = m.addVertex(posA, normal, uCoord, v0)
			rowB[i] = m.addVertex(posB, normal, uCoord, v1)
		}
		for i := 0; i < segs; i++ {
			if sign > 0 {
				m.addQuad(rowA[i], rowA[i+1], rowB[i+1], rowB[i])
			} else {
				m.addQuad(rowA[i], rowB[i], rowB[i+1], rowA[i+1])
			}
		}
	}

	if capEnds && math.Abs(a1-a0) < 2*math.Pi-1e-3 {
		// Profile centroid for triangle-fan end caps.
		cr, cz := 0.0, 0.0
		for _, pt := range profile {
			cr += pt[0]
			cz += pt[1]
		}
		cr /= float64(nProf)
		cz /= float64(nProf)

		addEndCap := func(ang float64, atStart bool) {
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
			tangent := mprgAdd(mprgScale(uAxis, -sa), mprgScale(vAxis, ca))
			if atStart {
				tangent = mprgScale(tangent, -1)
			}
			cPos := mprgAdd(center, mprgAdd(mprgScale(radial, radius+cr), mprgScale(wAxis, cz)))
			cIdx := m.addVertex(cPos, tangent, 0.5, 0.5)
			rim := make([]uint32, nProf)
			for j, pt := range profile {
				pos := mprgAdd(center, mprgAdd(mprgScale(radial, radius+pt[0]), mprgScale(wAxis, pt[1])))
				rim[j] = m.addVertex(pos, tangent, 0.5+pt[0], 0.5+pt[1])
			}
			for j := 0; j < nProf; j++ {
				nj := (j + 1) % nProf
				flip := (atStart && sign > 0) || (!atStart && sign < 0)
				if flip {
					m.addTri(cIdx, rim[j], rim[nj])
				} else {
					m.addTri(cIdx, rim[nj], rim[j])
				}
			}
		}
		addEndCap(a0, true)
		addEndCap(a1, false)
	}
}

// addGear appends a spoked toothed clockwork gear in the (axisU, axisV) plane.
func (m *mprgSubmesh) addGear(center, axisU, axisV mprgVec3, innerR, pitchR, outerR, thickness float64, teeth int) {
	if teeth < 6 {
		teeth = 6
	}
	uAxis := mprgNorm(axisU)
	vAxis := mprgNorm(axisV)
	wAxis := mprgNorm(mprgCross(uAxis, vAxis))
	vAxis = mprgNorm(mprgCross(wAxis, uAxis))

	// Main outer rim ring
	rimW := (pitchR - innerR) * 0.35
	if rimW < thickness*0.4 {
		rimW = thickness * 0.4
	}
	rimMid := pitchR - rimW*0.5
	hz := thickness * 0.5
	rimProf := [][2]float64{
		{-rimW * 0.5, -hz},
		{rimW * 0.5, -hz},
		{rimW * 0.5, hz},
		{-rimW * 0.5, hz},
	}
	m.addProfileRing(center, uAxis, vAxis, rimMid, rimProf, 0, 2*math.Pi, teeth*2, false)

	// Center axle hub
	hubR := innerR * 0.55
	if hubR < thickness*0.45 {
		hubR = thickness * 0.45
	}
	p0 := mprgAdd(center, mprgScale(wAxis, -hz*1.25))
	p1 := mprgAdd(center, mprgScale(wAxis, hz*1.25))
	m.addCylinder(p0, p1, hubR, hubR, 14, true, true)

	// 4 radial spokes connecting hub to rim
	for s := 0; s < 4; s++ {
		ang := float64(s) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
		s0 := mprgAdd(center, mprgScale(dir, hubR*0.85))
		s1 := mprgAdd(center, mprgScale(dir, rimMid))
		m.addCylinder(s0, s1, thickness*0.30, thickness*0.26, 8, false, false)
	}

	// Extruded gear teeth around pitchR -> outerR
	toothSpan := (2 * math.Pi / float64(teeth)) * 0.48
	toothH := outerR - pitchR
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
		tangent := mprgAdd(mprgScale(uAxis, -sa), mprgScale(vAxis, ca))

		baseW := pitchR * toothSpan * 0.52
		tipW := outerR * toothSpan * 0.32
		r0 := pitchR - rimW*0.15
		r1 := pitchR + toothH

		// 8 corners of a trapezoidal tooth
		b0 := mprgAdd(center, mprgAdd(mprgScale(radial, r0), mprgAdd(mprgScale(tangent, -baseW), mprgScale(wAxis, -hz*0.92))))
		b1 := mprgAdd(center, mprgAdd(mprgScale(radial, r0), mprgAdd(mprgScale(tangent, baseW), mprgScale(wAxis, -hz*0.92))))
		b2 := mprgAdd(center, mprgAdd(mprgScale(radial, r0), mprgAdd(mprgScale(tangent, baseW), mprgScale(wAxis, hz*0.92))))
		b3 := mprgAdd(center, mprgAdd(mprgScale(radial, r0), mprgAdd(mprgScale(tangent, -baseW), mprgScale(wAxis, hz*0.92))))

		t0 := mprgAdd(center, mprgAdd(mprgScale(radial, r1), mprgAdd(mprgScale(tangent, -tipW), mprgScale(wAxis, -hz*0.85))))
		t1 := mprgAdd(center, mprgAdd(mprgScale(radial, r1), mprgAdd(mprgScale(tangent, tipW), mprgScale(wAxis, -hz*0.85))))
		t2 := mprgAdd(center, mprgAdd(mprgScale(radial, r1), mprgAdd(mprgScale(tangent, tipW), mprgScale(wAxis, hz*0.85))))
		t3 := mprgAdd(center, mprgAdd(mprgScale(radial, r1), mprgAdd(mprgScale(tangent, -tipW), mprgScale(wAxis, hz*0.85))))

		addQ := func(p0, p1, p2, p3 mprgVec3) {
			n := mprgNorm(mprgCross(mprgSub(p1, p0), mprgSub(p2, p0)))
			q0 := m.addVertex(p0, n, 0, 0)
			q1 := m.addVertex(p1, n, 1, 0)
			q2 := m.addVertex(p2, n, 1, 1)
			q3 := m.addVertex(p3, n, 0, 1)
			m.addQuad(q0, q1, q2, q3)
		}
		// Outer tip face
		addQ(t0, t1, t2, t3)
		// Four side faces
		addQ(b0, b1, t1, t0)
		addQ(b1, b2, t2, t1)
		addQ(b2, b3, t3, t2)
		addQ(b3, b0, t0, t3)
	}
}

// addCrystalShard appends a double-terminated faceted crystal prism starting at base along dir.
func (m *mprgSubmesh) addCrystalShard(base, dir mprgVec3, length, radius float64, facets int) {
	if facets < 5 {
		facets = 5
	}
	u, v, w := mprgBasis(dir)
	pBot := base
	pLower := mprgAdd(base, mprgScale(w, length*0.18))
	pUpper := mprgAdd(base, mprgScale(w, length*0.72))
	pTip := mprgAdd(base, mprgScale(w, length))

	ringLower := make([]mprgVec3, facets)
	ringUpper := make([]mprgVec3, facets)
	for i := 0; i < facets; i++ {
		ang := float64(i) / float64(facets) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgAdd(mprgScale(u, ca), mprgScale(v, sa))
		ringLower[i] = mprgAdd(pLower, mprgScale(radial, radius*0.82))
		ringUpper[i] = mprgAdd(pUpper, mprgScale(radial, radius))
	}

	for i := 0; i < facets; i++ {
		ni := (i + 1) % facets
		// Bottom pyramid facet
		nBot := mprgNorm(mprgCross(mprgSub(ringLower[ni], pBot), mprgSub(ringLower[i], pBot)))
		i0 := m.addVertex(pBot, nBot, 0.5, 0)
		i1 := m.addVertex(ringLower[ni], nBot, 1, 0.25)
		i2 := m.addVertex(ringLower[i], nBot, 0, 0.25)
		m.addTri(i0, i1, i2)

		// Middle body quad
		nMid := mprgNorm(mprgCross(mprgSub(ringLower[ni], ringLower[i]), mprgSub(ringUpper[ni], ringLower[i])))
		m0 := m.addVertex(ringLower[i], nMid, 0, 0.25)
		m1 := m.addVertex(ringLower[ni], nMid, 1, 0.25)
		m2 := m.addVertex(ringUpper[ni], nMid, 1, 0.75)
		m3 := m.addVertex(ringUpper[i], nMid, 0, 0.75)
		m.addQuad(m0, m1, m2, m3)

		// Upper pyramid tip facet
		nTop := mprgNorm(mprgCross(mprgSub(ringUpper[ni], ringUpper[i]), mprgSub(pTip, ringUpper[i])))
		t0 := m.addVertex(ringUpper[i], nTop, 0, 0.75)
		t1 := m.addVertex(ringUpper[ni], nTop, 1, 0.75)
		t2 := m.addVertex(pTip, nTop, 0.5, 1)
		m.addTri(t0, t1, t2)
	}
}

// addWarpAperture appends a rippled concentric energy membrane disc inside the portal opening.
func (m *mprgSubmesh) addWarpAperture(center, axisU, axisV mprgVec3, radius float64, rings, segs int, waveAmp float64, phase float64) {
	if rings < 3 {
		rings = 3
	}
	if segs < 12 {
		segs = 12
	}
	uAxis := mprgNorm(axisU)
	vAxis := mprgNorm(axisV)
	wAxis := mprgNorm(mprgCross(uAxis, vAxis))
	vAxis = mprgNorm(mprgCross(wAxis, uAxis))

	// Evaluate swirled surface point and approximate normal via finite differences.
	eval := func(rFrac, ang float64) (mprgVec3, mprgVec3) {
		r := rFrac * radius
		swirl := rFrac*3.2 + phase
		zOff := waveAmp * math.Sin(rFrac*math.Pi*2.5+phase) * (1.0 - rFrac*0.65) * (0.7 + 0.3*math.Cos(3.0*ang-swirl))
		ca, sa := math.Cos(ang), math.Sin(ang)
		pos := mprgAdd(center, mprgAdd(
			mprgScale(uAxis, r*ca),
			mprgAdd(mprgScale(vAxis, r*sa), mprgScale(wAxis, zOff)),
		))
		// Approximate smooth surface normal tilted slightly by wave derivative
		dzdr := waveAmp * math.Cos(rFrac*math.Pi*2.5+phase) * (math.Pi * 2.5 / math.Max(radius, 0.1)) * (1.0 - rFrac*0.65)
		radial := mprgAdd(mprgScale(uAxis, ca), mprgScale(vAxis, sa))
		n := mprgNorm(mprgSub(wAxis, mprgScale(radial, dzdr*0.45)))
		return pos, n
	}

	cPos, cNorm := eval(0, 0)
	cIdx := m.addVertex(cPos, cNorm, 0.5, 0.5)

	ringVerts := make([][]uint32, rings)
	for ri := 1; ri <= rings; ri++ {
		rFrac := float64(ri) / float64(rings)
		row := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2 * math.Pi
			p, n := eval(rFrac, ang)
			u := 0.5 + 0.5*rFrac*math.Cos(ang)
			v := 0.5 + 0.5*rFrac*math.Sin(ang)
			row[si] = m.addVertex(p, n, u, v)
		}
		ringVerts[ri-1] = row
	}

	// Inner fan
	for si := 0; si < segs; si++ {
		m.addTri(cIdx, ringVerts[0][si], ringVerts[0][si+1])
	}
	// Concentric quads
	for ri := 0; ri < rings-1; ri++ {
		for si := 0; si < segs; si++ {
			m.addQuad(ringVerts[ri][si], ringVerts[ri+1][si], ringVerts[ri+1][si+1], ringVerts[ri][si+1])
		}
	}
}

// --- Material rig ---

type mprgRig struct {
	primary   *mprgSubmesh // titanium / brass / carved granite
	secondary *mprgSubmesh // gunmetal / cast iron / basalt slate
	trim      *mprgSubmesh // steel trim / clockwork steel / patinated bronze
	accent    *mprgSubmesh // copper busbars / copper conduits / crystal shards
	emissive  *mprgSubmesh // glowing cyan coil / amber core / violet runes
	aperture  *mprgSubmesh // translucent warp membrane
}

func mprgNewRig() *mprgRig {
	return &mprgRig{
		primary:   &mprgSubmesh{},
		secondary: &mprgSubmesh{},
		trim:      &mprgSubmesh{},
		accent:    &mprgSubmesh{},
		emissive:  &mprgSubmesh{},
		aperture:  &mprgSubmesh{},
	}
}

func (r *mprgRig) allSubmeshes() []*mprgSubmesh {
	return []*mprgSubmesh{r.primary, r.secondary, r.trim, r.accent, r.emissive, r.aperture}
}

// --- Style 1: Sci-Fi Jumpgate Warp Ring ---

func mprgBuildJumpgate(rig *mprgRig, opts mprgOptions, rng *mprgRNG) {
	// Derive ring geometry from requested dimensions.
	ringOuterR := math.Min(opts.Width*0.44, opts.Height*0.43)
	ringThick := math.Max(ringOuterR*0.14, 0.18)
	ringDepth := math.Min(opts.Depth*0.46, ringThick*1.85)
	ringMidR := ringOuterR - ringThick*0.5
	ringInnerR := ringOuterR - ringThick
	centerY := opts.Height - ringOuterR - ringThick*0.25
	if centerY < ringOuterR+0.25 {
		centerY = ringOuterR + 0.25
	}
	center := mprgVec3{0, centerY, 0}

	uAxis := mprgVec3{1, 0, 0}
	vAxis := mprgVec3{0, 1, 0}

	// 1. Armored foundation deck & twin heavy cradle pylons
	baseW := opts.Width * 0.92
	baseD := opts.Depth
	deckH := math.Max(opts.Height*0.06, 0.22)
	rig.secondary.addTaperedBox(
		mprgVec3{0, deckH * 0.5, 0},
		baseW, baseD, baseW*0.92, baseD*0.86, deckH, mprgVec3{},
	)
	// Center docking walkway pad
	rig.primary.addBox(
		mprgVec3{0, deckH + deckH*0.22, 0},
		mprgVec3{baseW * 0.44, deckH * 0.44, baseD * 0.72},
		mprgVec3{},
	)
	// Illuminated landing strip markers on the central pad
	for _, sx := range []float64{-1, 1} {
		rig.emissive.addBox(
			mprgVec3{sx * baseW * 0.16, deckH + deckH*0.46, 0},
			mprgVec3{baseW * 0.03, deckH * 0.08, baseD * 0.62},
			mprgVec3{},
		)
	}

	// Twin angled armored cradle pylons gripping the lower ring arcs
	pylonTopY := centerY - ringOuterR*0.36
	if pylonTopY < deckH*2.2 {
		pylonTopY = deckH * 2.2
	}
	pylonH := pylonTopY - deckH*0.8
	pylonX := ringOuterR * 0.86
	for _, side := range []float64{-1, 1} {
		px := side * pylonX
		tiltZ := -side * 0.16
		// Main tapered gunmetal pylon column
		rig.secondary.addTaperedBox(
			mprgVec3{px, deckH*0.8 + pylonH*0.5, 0},
			ringThick*1.6, baseD*0.72, ringThick*1.15, ringDepth*1.18, pylonH,
			mprgVec3{0, 0, tiltZ},
		)
		// Outer brushed titanium armor cowling
		rig.primary.addTaperedBox(
			mprgVec3{px + side*ringThick*0.42, deckH*0.8 + pylonH*0.48, 0},
			ringThick*0.75, baseD*0.58, ringThick*0.52, ringDepth*0.92, pylonH*0.88,
			mprgVec3{0, 0, tiltZ},
		)
		// Twin diagonal hydraulic support struts
		for _, sz := range []float64{-1, 1} {
			s0 := mprgVec3{px + side*ringThick*0.65, deckH, sz * baseD * 0.34}
			s1 := mprgVec3{px - side*ringThick*0.18, pylonTopY - pylonH*0.12, sz * ringDepth * 0.44}
			rig.trim.addCylinder(s0, s1, ringThick*0.16, ringThick*0.12, 10, true, true)
		}
		// Cradle clamp saddle hugging the ring
		clampPos := mprgVec3{side * ringMidR * math.Cos(0.55), centerY - ringMidR*math.Sin(0.55), 0}
		rig.trim.addBox(
			clampPos,
			mprgVec3{ringThick * 1.45, ringThick * 0.95, ringDepth * 1.38},
			mprgVec3{0, 0, side * 0.95},
		)
	}

	// 2. Inner dark gunmetal magnetic track (continuous structural ring)
	trackProf := [][2]float64{
		{-ringThick * 0.50, -ringDepth * 0.36},
		{ringThick * 0.22, -ringDepth * 0.42},
		{ringThick * 0.36, -ringDepth * 0.24},
		{ringThick * 0.36, ringDepth * 0.24},
		{ringThick * 0.22, ringDepth * 0.42},
		{-ringThick * 0.50, ringDepth * 0.36},
		{-ringThick * 0.40, ringDepth * 0.18},
		{-ringThick * 0.40, -ringDepth * 0.18},
	}
	rig.secondary.addProfileRing(center, uAxis, vAxis, ringMidR, trackProf, 0, 2*math.Pi, opts.Segments, false)

	// 3. Segmented outer brushed titanium armor shell (8 concentric accelerator segments)
	armorProf := [][2]float64{
		{-ringThick * 0.10, -ringDepth * 0.50},
		{ringThick * 0.42, -ringDepth * 0.48},
		{ringThick * 0.56, -ringDepth * 0.28},
		{ringThick * 0.56, ringDepth * 0.28},
		{ringThick * 0.42, ringDepth * 0.48},
		{-ringThick * 0.10, ringDepth * 0.50},
		{-ringThick * 0.18, ringDepth * 0.32},
		{-ringThick * 0.18, -ringDepth * 0.32},
	}
	segCount := 8
	arcGap := 0.045
	segsPerArc := opts.Segments / segCount
	if segsPerArc < 4 {
		segsPerArc = 4
	}
	for i := 0; i < segCount; i++ {
		a0 := float64(i)*2*math.Pi/float64(segCount) + arcGap
		a1 := float64(i+1)*2*math.Pi/float64(segCount) - arcGap
		rig.primary.addProfileRing(center, uAxis, vAxis, ringMidR, armorProf, a0, a1, segsPerArc, true)
	}

	// 4. Twin copper high-voltage busbar conduits running along front and back ring faces
	for _, sz := range []float64{-1, 1} {
		cCenter := mprgAdd(center, mprgVec3{0, 0, sz * ringDepth * 0.46})
		rig.accent.addTorusArc(cCenter, uAxis, vAxis, ringMidR+ringThick*0.18, ringThick*0.09, 0, 2*math.Pi, opts.Segments, 8, false)
	}

	// 5. Recessed emissive cyan plasma accelerator coil on the inner aperture rim
	rig.emissive.addTorusArc(center, uAxis, vAxis, ringInnerR+ringThick*0.04, ringThick*0.11, 0, 2*math.Pi, opts.Segments, 10, false)

	// 6. 8 radial magnetic stabilizer fins + emitter prongs + docking guide lights
	finAngles := make([]float64, 8)
	for i := 0; i < 8; i++ {
		finAngles[i] = float64(i)*math.Pi*0.25 + math.Pi*0.125
	}
	for i, ang := range finAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgVec3{ca, sa, 0}
		finLen := ringThick * (1.25 + rng.rangeF(-0.08, 0.12))
		finBase := mprgAdd(center, mprgScale(radial, ringOuterR+finLen*0.36))

		// Armored stabilizer fin housing
		rig.primary.addTaperedBox(
			finBase,
			ringThick*0.58, ringDepth*0.72, ringThick*0.26, ringDepth*0.34, finLen,
			mprgVec3{0, 0, ang - math.Pi*0.5},
		)
		// Dark structural collar around fin root
		collarPos := mprgAdd(center, mprgScale(radial, ringOuterR+ringThick*0.05))
		rig.trim.addBox(
			collarPos,
			mprgVec3{ringThick * 0.72, ringThick * 0.42, ringDepth * 1.12},
			mprgVec3{0, 0, ang - math.Pi*0.5},
		)
		// Innerward copper magnetic emitter prongs
		for _, sz := range []float64{-1, 1} {
			p0 := mprgAdd(center, mprgAdd(mprgScale(radial, ringInnerR+ringThick*0.16), mprgVec3{0, 0, sz * ringDepth * 0.24}))
			p1 := mprgAdd(center, mprgAdd(mprgScale(radial, ringInnerR-ringThick*0.24), mprgVec3{0, 0, sz * ringDepth * 0.14}))
			rig.accent.addCylinder(p0, p1, ringThick*0.08, ringThick*0.04, 8, true, true)
		}
		// Emissive stabilizer beacon at fin tip
		tipPos := mprgAdd(center, mprgScale(radial, ringOuterR+finLen*0.82))
		rig.emissive.addBox(
			tipPos,
			mprgVec3{ringThick * 0.22, ringThick * 0.18, ringDepth * 0.28},
			mprgVec3{0, 0, ang - math.Pi*0.5},
		)

		// Docking guide lights mounted on front and back rim between fins
		lightAng := ang + math.Pi*0.125
		lRad := mprgVec3{math.Cos(lightAng), math.Sin(lightAng), 0}
		for _, sz := range []float64{-1, 1} {
			lp := mprgAdd(center, mprgAdd(mprgScale(lRad, ringMidR-ringThick*0.22), mprgVec3{0, 0, sz * ringDepth * 0.44}))
			rig.trim.addBox(lp, mprgVec3{ringThick * 0.22, ringThick * 0.22, ringDepth * 0.12}, mprgVec3{0, 0, lightAng})
			if i%2 == 0 || opts.Aperture {
				glowP := mprgAdd(lp, mprgVec3{0, 0, sz * ringDepth * 0.08})
				rig.emissive.addBox(glowP, mprgVec3{ringThick * 0.14, ringThick * 0.14, ringDepth * 0.06}, mprgVec3{0, 0, lightAng})
			}
		}
	}

	// 7. Translucent swirling blue/cyan warp aperture
	if opts.Aperture {
		rig.aperture.addWarpAperture(center, uAxis, vAxis, ringInnerR*0.99, 8, opts.Segments, ringDepth*0.12, rng.rangeF(0, 2*math.Pi))
	}
}

// --- Style 2: Ancient Steampunk Astrolabe Ring Gate ---

func mprgBuildAstrolabe(rig *mprgRig, opts mprgOptions, rng *mprgRNG) {
	outerR := math.Min(opts.Width*0.43, opts.Height*0.42)
	ringThick := math.Max(outerR*0.10, 0.14)
	ringDepth := math.Min(opts.Depth*0.36, ringThick*1.6)

	// 1. Stepped cast-iron mechanical base pedestal with brass trim
	baseW := opts.Width * 0.86
	baseD := opts.Depth
	step1H := math.Max(opts.Height*0.06, 0.22)
	step2H := math.Max(opts.Height*0.055, 0.18)
	baseTopY := step1H + step2H

	rig.secondary.addTaperedBox(
		mprgVec3{0, step1H * 0.5, 0},
		baseW, baseD, baseW*0.90, baseD*0.88, step1H, mprgVec3{},
	)
	rig.secondary.addTaperedBox(
		mprgVec3{0, step1H + step2H*0.5, 0},
		baseW*0.76, baseD*0.74, baseW*0.68, baseD*0.66, step2H, mprgVec3{},
	)
	// Burnished brass bevel trim bands around pedestal steps
	rig.primary.addBox(mprgVec3{0, step1H, 0}, mprgVec3{baseW * 0.91, step1H * 0.16, baseD * 0.89}, mprgVec3{})
	rig.primary.addBox(mprgVec3{0, baseTopY, 0}, mprgVec3{baseW * 0.70, step2H * 0.18, baseD * 0.68}, mprgVec3{})

	centerY := baseTopY + outerR + ringThick*0.65
	if centerY+outerR > opts.Height {
		centerY = opts.Height - outerR
	}
	center := mprgVec3{0, centerY, 0}

	// Twin cast-iron trunnion uprights supporting the outer meridian ring
	trunnionX := outerR + ringThick*0.62
	trunnionH := centerY - baseTopY + ringThick*0.5
	for _, side := range []float64{-1, 1} {
		tx := side * trunnionX
		rig.secondary.addTaperedBox(
			mprgVec3{tx, baseTopY + trunnionH*0.5, 0},
			ringThick*1.65, baseD*0.54, ringThick*1.10, ringDepth*1.25, trunnionH, mprgVec3{},
		)
		// Brass bearing housing at ring equator
		rig.primary.addCylinder(
			mprgVec3{tx - side*ringThick*0.65, centerY, 0},
			mprgVec3{tx + side*ringThick*0.65, centerY, 0},
			ringThick*0.78, ringThick*0.78, 16, true, true,
		)
		// Horizontal steel axle shaft into the meridian ring
		rig.trim.addCylinder(
			mprgVec3{side * (outerR - ringThick*0.5), centerY, 0},
			mprgVec3{tx + side*ringThick*0.85, centerY, 0},
			ringThick*0.26, ringThick*0.26, 12, true, true,
		)
		// Curved copper steam/aether conduits from pedestal into trunnion bearing
		for _, sz := range []float64{-1, 1} {
			cBot := mprgVec3{tx - side*ringThick*0.35, baseTopY, sz * baseD * 0.24}
			cMid := mprgVec3{tx - side*ringThick*0.20, baseTopY + trunnionH*0.52, sz * baseD * 0.30}
			cTop := mprgVec3{tx, centerY - ringThick*0.35, sz * ringDepth * 0.55}
			rig.accent.addCylinder(cBot, cMid, ringThick*0.14, ringThick*0.13, 10, true, true)
			rig.accent.addCylinder(cMid, cTop, ringThick*0.13, ringThick*0.12, 10, true, true)
			// Brass pipe collar
			rig.primary.addCylinder(
				mprgAdd(cMid, mprgVec3{0, -ringThick * 0.14, 0}),
				mprgAdd(cMid, mprgVec3{0, ringThick * 0.14, 0}),
				ringThick*0.19, ringThick*0.19, 10, true, true,
			)
		}
	}

	// 2. Outer stationary brass meridian ring with celestial degree ticks
	uOuter := mprgVec3{1, 0, 0}
	vOuter := mprgVec3{0, 1, 0}
	outerProf := [][2]float64{
		{-ringThick * 0.48, -ringDepth * 0.45},
		{ringThick * 0.48, -ringDepth * 0.45},
		{ringThick * 0.58, -ringDepth * 0.25},
		{ringThick * 0.58, ringDepth * 0.25},
		{ringThick * 0.48, ringDepth * 0.45},
		{-ringThick * 0.48, ringDepth * 0.45},
		{-ringThick * 0.38, ringDepth * 0.24},
		{-ringThick * 0.38, -ringDepth * 0.24},
	}
	rig.primary.addProfileRing(center, uOuter, vOuter, outerR, outerProf, 0, 2*math.Pi, opts.Segments, false)

	// 36 celestial degree ticks around front and back faces of outer ring
	for i := 0; i < 36; i++ {
		ang := float64(i) / 36.0 * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mprgVec3{ca, sa, 0}
		tickLen := ringThick * 0.55
		tickW := ringThick * 0.12
		if i%3 == 0 {
			tickLen = ringThick * 0.82
			tickW = ringThick * 0.18
		}
		for _, sz := range []float64{-1, 1} {
			tp := mprgAdd(center, mprgAdd(mprgScale(radial, outerR), mprgVec3{0, 0, sz * ringDepth * 0.48}))
			rig.trim.addBox(tp, mprgVec3{tickLen, tickW, ringDepth * 0.10}, mprgVec3{0, 0, ang})
		}
	}

	// Crown finial spire at top of meridian ring
	crownBase := mprgAdd(center, mprgVec3{0, outerR + ringThick*0.55, 0})
	rig.primary.addCylinder(crownBase, mprgAdd(crownBase, mprgVec3{0, ringThick * 1.4, 0}), ringThick*0.36, ringThick*0.06, 12, true, true)
	rig.emissive.addCylinder(
		mprgAdd(crownBase, mprgVec3{0, ringThick * 0.45, 0}),
		mprgAdd(crownBase, mprgVec3{0, ringThick * 0.85, 0}),
		ringThick*0.26, ringThick*0.26, 12, true, true,
	)

	// 3. Middle nested gimbal ring (tilted around Y for authentic astrolabe depth)
	midR := outerR * 0.80
	midTiltY := rng.rangeF(0.24, 0.38)
	uMid := mprgRotEuler(mprgVec3{1, 0, 0}, 0, midTiltY, 0)
	vMid := mprgVec3{0, 1, 0}
	midProf := [][2]float64{
		{-ringThick * 0.36, -ringDepth * 0.34},
		{ringThick * 0.36, -ringDepth * 0.34},
		{ringThick * 0.42, 0},
		{ringThick * 0.36, ringDepth * 0.34},
		{-ringThick * 0.36, ringDepth * 0.34},
		{-ringThick * 0.42, 0},
	}
	rig.primary.addProfileRing(center, uMid, vMid, midR, midProf, 0, 2*math.Pi, opts.Segments, false)
	// Vertical pivot pins linking outer ring to middle gimbal
	for _, sy := range []float64{-1, 1} {
		p0 := mprgAdd(center, mprgVec3{0, sy * (midR + ringThick*0.25), 0})
		p1 := mprgAdd(center, mprgVec3{0, sy * (outerR - ringThick*0.25), 0})
		rig.trim.addCylinder(p0, p1, ringThick*0.18, ringThick*0.18, 10, true, true)
	}

	// 4. Inner counter-tilted golden-amber emissive core ring
	innerR := outerR * 0.63
	innerTiltX := rng.rangeF(-0.22, -0.12)
	innerTiltY := -midTiltY * 0.65
	uInner := mprgRotEuler(mprgVec3{1, 0, 0}, innerTiltX, innerTiltY, 0)
	vInner := mprgRotEuler(mprgVec3{0, 1, 0}, innerTiltX, innerTiltY, 0)
	rig.accent.addTorusArc(center, uInner, vInner, innerR, ringThick*0.24, 0, 2*math.Pi, opts.Segments, 10, false)
	rig.emissive.addTorusArc(center, uInner, vInner, innerR-ringThick*0.18, ringThick*0.13, 0, 2*math.Pi, opts.Segments, 10, false)
	// Horizontal gimbal pins linking middle ring to inner core ring
	for _, sx := range []float64{-1, 1} {
		dir := mprgScale(uMid, sx)
		p0 := mprgAdd(center, mprgScale(dir, innerR+ringThick*0.10))
		p1 := mprgAdd(center, mprgScale(dir, midR-ringThick*0.22))
		rig.trim.addCylinder(p0, p1, ringThick*0.14, ringThick*0.14, 10, true, true)
	}

	// 5. Interlocking toothed clockwork gears on the trunnions and mechanical base
	gearZ := ringDepth * 0.68
	for _, side := range []float64{-1, 1} {
		// Large drive gear on trunnion flank
		g1Center := mprgVec3{side * trunnionX, centerY, gearZ}
		g1R := ringThick * 2.15
		rig.trim.addGear(g1Center, uOuter, vOuter, g1R*0.52, g1R, g1R*1.16, ringDepth*0.26, 16)

		// Meshed secondary brass pinion below the drive gear
		g2R := ringThick * 1.25
		g2Center := mprgVec3{side * (trunnionX - g1R*0.68), centerY - (g1R+g2R)*0.86, gearZ}
		rig.primary.addGear(g2Center, uOuter, vOuter, g2R*0.48, g2R, g2R*1.20, ringDepth*0.24, 12)

		// Mirror gear on the rear side of the trunnion
		g3Center := mprgVec3{side * trunnionX, centerY, -gearZ}
		rig.primary.addGear(g3Center, uOuter, vOuter, g1R*0.50, g1R*0.88, g1R*1.04, ringDepth*0.24, 14)

		// Base drive gear perched on the pedestal shoulder
		g4R := ringThick * 1.35
		g4Center := mprgVec3{side * baseW * 0.25, baseTopY + g4R*0.82, baseD * 0.22}
		rig.trim.addGear(g4Center, uOuter, vOuter, g4R*0.45, g4R, g4R*1.18, ringDepth*0.24, 12)
	}

	// 6. Translucent golden-amber celestial warp membrane
	if opts.Aperture {
		rig.aperture.addWarpAperture(center, uInner, vInner, innerR-ringThick*0.24, 7, opts.Segments, ringDepth*0.10, rng.rangeF(0, 2*math.Pi))
	}
}

// --- Style 3: Floating Crystal Ring Portal ---

func mprgBuildCrystal(rig *mprgRig, opts mprgOptions, rng *mprgRNG) {
	outerR := math.Min(opts.Width*0.44, opts.Height*0.41)
	stoneThick := math.Max(outerR*0.17, 0.22)
	stoneDepth := math.Min(opts.Depth*0.42, stoneThick*1.45)

	// 1. Carved ancient circular/octagonal stepped altar dais at Y = 0
	daisR := math.Min(opts.Width*0.46, opts.Depth*0.50)
	if daisR < outerR*0.65 {
		daisR = outerR * 0.65
	}
	step1H := math.Max(opts.Height*0.05, 0.20)
	step2H := math.Max(opts.Height*0.045, 0.16)
	daisTopY := step1H + step2H

	rig.primary.addCylinder(mprgVec3{0, 0, 0}, mprgVec3{0, step1H, 0}, daisR, daisR*0.94, 12, true, true)
	rig.secondary.addCylinder(mprgVec3{0, step1H, 0}, mprgVec3{0, daisTopY, 0}, daisR*0.80, daisR*0.74, 12, true, true)
	// Patinated bronze runic focus ring embedded in the dais top
	rig.trim.addTorusArc(
		mprgVec3{0, daisTopY + 0.02, 0},
		mprgVec3{1, 0, 0}, mprgVec3{0, 0, 1},
		daisR*0.62, stoneThick*0.10, 0, 2*math.Pi, 24, 8, false,
	)
	// Glowing violet energy circle on the dais floor
	rig.emissive.addTorusArc(
		mprgVec3{0, daisTopY + 0.03, 0},
		mprgVec3{1, 0, 0}, mprgVec3{0, 0, 1},
		daisR*0.42, stoneThick*0.07, 0, 2*math.Pi, 24, 8, false,
	)

	// Twin flanking monolith anchor stones on the dais edges
	for _, side := range []float64{-1, 1} {
		mx := side * daisR * 0.82
		mh := daisTopY + outerR*0.36
		rig.secondary.addTaperedBox(
			mprgVec3{mx, mh * 0.5, 0},
			stoneThick*1.15, stoneDepth*1.10, stoneThick*0.72, stoneDepth*0.70, mh,
			mprgVec3{0, 0, -side * 0.12},
		)
		// Glowing crystal cluster sprouting from each anchor monolith
		rig.accent.addCrystalShard(
			mprgVec3{mx - side*stoneThick*0.15, mh * 0.86, 0},
			mprgNorm(mprgVec3{-side * 0.35, 0.94, 0.08}),
			stoneThick*1.65, stoneThick*0.30, 6,
		)
		rig.accent.addCrystalShard(
			mprgVec3{mx + side*stoneThick*0.12, mh * 0.78, stoneDepth * 0.22},
			mprgNorm(mprgVec3{side * 0.28, 0.92, 0.25}),
			stoneThick*1.10, stoneThick*0.22, 5,
		)
	}

	// 2. Split hovering carved-stone megalith arc segments
	centerY := daisTopY + outerR + stoneThick*0.65
	if centerY+outerR > opts.Height {
		centerY = opts.Height - outerR
	}
	center := mprgVec3{0, centerY, 0}
	uAxis := mprgVec3{1, 0, 0}
	vAxis := mprgVec3{0, 1, 0}

	// Beveled megalith cross-section profile
	stoneProf := [][2]float64{
		{-stoneThick * 0.45, -stoneDepth * 0.34},
		{-stoneThick * 0.28, -stoneDepth * 0.50},
		{stoneThick * 0.32, -stoneDepth * 0.48},
		{stoneThick * 0.52, -stoneDepth * 0.24},
		{stoneThick * 0.52, stoneDepth * 0.24},
		{stoneThick * 0.32, stoneDepth * 0.48},
		{-stoneThick * 0.28, stoneDepth * 0.50},
		{-stoneThick * 0.45, stoneDepth * 0.34},
	}

	arcCount := 6
	arcStep := 2 * math.Pi / float64(arcCount)
	arcGap := 0.18
	segsPerArc := opts.Segments / arcCount
	if segsPerArc < 5 {
		segsPerArc = 5
	}

	for i := 0; i < arcCount; i++ {
		baseAng := float64(i)*arcStep + math.Pi/6.0
		a0 := baseAng + arcGap*0.5
		a1 := baseAng + arcStep - arcGap*0.5

		// Deterministic subtle hover offset per stone arc
		radialJitter := rng.rangeF(-stoneThick*0.14, stoneThick*0.22)
		zJitter := rng.rangeF(-stoneDepth*0.12, stoneDepth*0.12)
		arcCenter := mprgAdd(center, mprgVec3{0, 0, zJitter})
		arcR := outerR + radialJitter

		rig.primary.addProfileRing(arcCenter, uAxis, vAxis, arcR, stoneProf, a0, a1, segsPerArc, true)

		// Recessed glowing violet runic inlay strip along the inner face of each stone arc
		runeR := arcR - stoneThick*0.46
		rig.emissive.addTorusArc(arcCenter, uAxis, vAxis, runeR, stoneThick*0.08, a0+0.05, a1-0.05, segsPerArc, 8, true)

		// Patinated bronze binding clasps near both ends of each hovering stone arc
		for _, claspAng := range []float64{a0 + 0.10, a1 - 0.10} {
			ca, sa := math.Cos(claspAng), math.Sin(claspAng)
			cp := mprgAdd(arcCenter, mprgVec3{ca * arcR, sa * arcR, 0})
			rig.trim.addBox(
				cp,
				mprgVec3{stoneThick * 1.12, stoneThick * 0.22, stoneDepth * 1.08},
				mprgVec3{0, 0, claspAng},
			)
		}

		// Floating levitating crystal shard anchored in the gap before this arc
		gapAng := baseAng
		gca, gsa := math.Cos(gapAng), math.Sin(gapAng)
		gapRadial := mprgVec3{gca, gsa, 0}
		shardLen := stoneThick * rng.rangeF(1.45, 2.05)
		shardRad := stoneThick * rng.rangeF(0.24, 0.34)
		shardBase := mprgAdd(center, mprgAdd(mprgScale(gapRadial, outerR+shardLen*0.35), mprgVec3{0, 0, rng.rangeF(-stoneDepth*0.15, stoneDepth*0.15)}))
		// Point inward toward the portal core
		shardDir := mprgNorm(mprgAdd(mprgScale(gapRadial, -1), mprgVec3{0, 0, rng.rangeF(-0.12, 0.12)}))
		rig.accent.addCrystalShard(shardBase, shardDir, shardLen, shardRad, 6)

		// Smaller companion crystal orbiting outside the main shard
		subBase := mprgAdd(center, mprgAdd(mprgScale(gapRadial, outerR+shardLen*0.72), mprgVec3{0, 0, stoneDepth * 0.38}))
		rig.accent.addCrystalShard(subBase, mprgNorm(mprgAdd(gapRadial, mprgVec3{0, 0.25, -0.15})), shardLen*0.58, shardRad*0.62, 5)
	}

	// 3. Ethereal glowing inner energy halo ring
	innerR := outerR - stoneThick*0.64
	rig.emissive.addTorusArc(center, uAxis, vAxis, innerR, stoneThick*0.09, 0, 2*math.Pi, opts.Segments, 10, false)

	// 4. Translucent ethereal violet energy membrane
	if opts.Aperture {
		rig.aperture.addWarpAperture(center, uAxis, vAxis, innerR*0.99, 8, opts.Segments, stoneDepth*0.16, rng.rangeF(0, 2*math.Pi))
	}
}

// --- PBR Materials ---

func mprgBuildMaterials(style string) (primary, secondary, trim, accent, emissive, aperture scenemodel.Material) {
	switch style {
	case "astrolabe":
		primary = scenemodel.Material{
			Name:      "astrolabe_brass",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.24, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.92,
		}
		secondary = scenemodel.Material{
			Name:      "astrolabe_iron",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.76,
		}
		trim = scenemodel.Material{
			Name:      "astrolabe_steel",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.54, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.85,
		}
		accent = scenemodel.Material{
			Name:      "astrolabe_copper",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.38, Z: 0.22, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.88,
		}
		emissive = scenemodel.Material{
			Name:      "astrolabe_amber",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.18, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.12,
			Emissive:  math3d.Vec3{X: 1.65, Y: 1.05, Z: 0.22},
		}
		aperture = scenemodel.Material{
			Name:        "astrolabe_aperture",
			BaseColor:   math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.24, W: 0.42},
			Roughness:   0.14,
			Metallic:    0.08,
			Emissive:    math3d.Vec3{X: 1.10, Y: 0.68, Z: 0.16},
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	case "crystal":
		primary = scenemodel.Material{
			Name:      "crystal_granite",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.37, Z: 0.40, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.04,
		}
		secondary = scenemodel.Material{
			Name:      "crystal_slate",
			BaseColor: math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.23, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.08,
		}
		trim = scenemodel.Material{
			Name:      "crystal_bronze",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.48, Z: 0.38, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.72,
		}
		accent = scenemodel.Material{
			Name:      "crystal_shard",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.28, Z: 0.96, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.15,
			Emissive:  math3d.Vec3{X: 0.72, Y: 0.26, Z: 1.35},
		}
		emissive = scenemodel.Material{
			Name:      "crystal_rune",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.42, Z: 1.0, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.10,
			Emissive:  math3d.Vec3{X: 1.25, Y: 0.48, Z: 1.85},
		}
		aperture = scenemodel.Material{
			Name:        "crystal_aperture",
			BaseColor:   math3d.Vec4{X: 0.58, Y: 0.24, Z: 0.96, W: 0.46},
			Roughness:   0.10,
			Metallic:    0.05,
			Emissive:    math3d.Vec3{X: 0.75, Y: 0.28, Z: 1.35},
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	default: // jumpgate
		primary = scenemodel.Material{
			Name:      "jumpgate_titanium",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.72, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.86,
		}
		secondary = scenemodel.Material{
			Name:      "jumpgate_gunmetal",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.23, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.78,
		}
		trim = scenemodel.Material{
			Name:      "jumpgate_steel",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.39, Z: 0.46, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		accent = scenemodel.Material{
			Name:      "jumpgate_copper",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.46, Z: 0.22, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.88,
		}
		emissive = scenemodel.Material{
			Name:      "jumpgate_glow",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.88, Z: 1.0, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.10,
			Emissive:  math3d.Vec3{X: 0.25, Y: 1.35, Z: 1.80},
		}
		aperture = scenemodel.Material{
			Name:        "jumpgate_aperture",
			BaseColor:   math3d.Vec4{X: 0.12, Y: 0.68, Z: 0.98, W: 0.48},
			Roughness:   0.12,
			Metallic:    0.05,
			Emissive:    math3d.Vec3{X: 0.14, Y: 0.75, Z: 1.25},
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	}
	return
}

// --- Build & GLB export ---

func mprgBuild(opts mprgOptions) (*scenemodel.Built, mprgReport, error) {
	rng := mprgNewRNG(opts.Seed)
	rig := mprgNewRig()

	switch opts.Style {
	case "jumpgate":
		mprgBuildJumpgate(rig, opts, rng)
	case "astrolabe":
		mprgBuildAstrolabe(rig, opts, rng)
	case "crystal":
		mprgBuildCrystal(rig, opts, rng)
	default:
		return nil, mprgReport{}, fmt.Errorf("gen mesh portal: unknown style %q", opts.Style)
	}

	// Ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sm := range rig.allSubmeshes() {
		for _, p := range sm.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sm := range rig.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
	}

	primaryMat, secondaryMat, trimMat, accentMat, emissiveMat, apertureMat := mprgBuildMaterials(opts.Style)
	type mprgGroup struct {
		mesh *mprgSubmesh
		mat  scenemodel.Material
	}
	groups := []mprgGroup{
		{rig.primary, primaryMat},
		{rig.secondary, secondaryMat},
		{rig.trim, trimMat},
		{rig.accent, accentMat},
		{rig.emissive, emissiveMat},
		{rig.aperture, apertureMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("portalring")
	if err := root.AddChild(node); err != nil {
		return nil, mprgReport{}, fmt.Errorf("gen mesh portal: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"portalring": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "portalring",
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

	rep := mprgReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Segments:  opts.Segments,
		Aperture:  opts.Aperture,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprgCleanVec3(bMin),
		BoundsMax: mprgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mprgWriteGLB(outPath string, opts mprgOptions) (mprgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprgReport{}, errors.New("gen mesh portal: output path is required")
	}
	built, rep, err := mprgBuild(opts)
	if err != nil {
		return mprgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprgReport{}, fmt.Errorf("gen mesh portal: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprgReport{}, fmt.Errorf("gen mesh portal: mkdir: %w", err)
	}
	if err := mprgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprgReport{}, fmt.Errorf("gen mesh portal: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mprgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshportal-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
