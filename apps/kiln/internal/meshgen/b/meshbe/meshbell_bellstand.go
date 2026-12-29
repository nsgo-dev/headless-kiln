package meshbe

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
	mblstDefaultStyle  = "bonsho"
	mblstDefaultWidth  = 2.4
	mblstDefaultDepth  = 2.4
	mblstDefaultHeight = 3.2
	mblstDefaultSwing  = 0.0
	mblstDefaultSeed   = int64(1)
	mblstMaxDim        = 30.0
	mblstMaxSwingDeg   = 25.0
)

// mblstCommand builds the bonsho-pavilion, belfry and ship-stand styles of kiln gen mesh bell, the models kiln gen mesh bellstand made before it was merged into bell.
var mblstCommand = &clikit.Command{
	Name:   "meshbell",
	Define: mblstDefine,
}

type mblstOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Swing  float64
	Seed   int64
}

type mblstReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Swing     float64    `json:"swing"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblstResult struct {
	clikit.Result
	mblstReport
}

func mblstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		swing   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblstDefaultStyle, "bell stand `style`: bonsho, belfry, or nautical")
	fs.Float64Var(&width, "width", mblstDefaultWidth, "stand width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mblstDefaultDepth, "stand depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", mblstDefaultHeight, "stand height along Y in `metres` (> 0)")
	fs.Float64Var(&swing, "swing", mblstDefaultSwing, "bell or striker swing `degrees` in [-25, 25]")
	fs.Int64Var(&seed, "seed", mblstDefaultSeed, "deterministic PRNG `seed` for patina, timber, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bell needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mblstValidStyle(styleNorm) {
			return clikit.Usagef("-style must be bonsho, belfry, or nautical, got %q", style)
		}

		if !mblstIsFinite(width) || width <= 0 || width > mblstMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %v], got %v", mblstMaxDim, width)
		}
		if !mblstIsFinite(depth) || depth <= 0 || depth > mblstMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %v], got %v", mblstMaxDim, depth)
		}
		if !mblstIsFinite(height) || height <= 0 || height > mblstMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %v], got %v", mblstMaxDim, height)
		}
		if !mblstIsFinite(swing) || swing < -mblstMaxSwingDeg || swing > mblstMaxSwingDeg {
			return clikit.Usagef("-swing must be finite and in [%v, %v], got %v", -mblstMaxSwingDeg, mblstMaxSwingDeg, swing)
		}

		opts := mblstOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Swing:  swing,
			Seed:   seed,
		}

		rep, err := mblstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblstResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbell"},
			mblstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, swing=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Swing,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mblstValidStyle(s string) bool {
	switch s {
	case "bonsho", "belfry", "nautical":
		return true
	default:
		return false
	}
}

type mblstVec3 struct {
	x, y, z float64
}

func mblstV3(x, y, z float64) mblstVec3 {
	return mblstVec3{x: x, y: y, z: z}
}

func (v mblstVec3) add(o mblstVec3) mblstVec3 {
	return mblstVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mblstVec3) sub(o mblstVec3) mblstVec3 {
	return mblstVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mblstVec3) mul(s float64) mblstVec3 {
	return mblstVec3{v.x * s, v.y * s, v.z * s}
}

func (v mblstVec3) dot(o mblstVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mblstVec3) cross(o mblstVec3) mblstVec3 {
	return mblstVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mblstVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mblstVec3) norm() mblstVec3 {
	l := v.len()
	if l < 1e-12 {
		return mblstVec3{0, 1, 0}
	}
	return mblstVec3{v.x / l, v.y / l, v.z / l}
}

// mblstRotX rotates p around pivot by angle (radians) about the X axis.
func mblstRotX(p, pivot mblstVec3, angle float64) mblstVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return mblstVec3{
		x: p.x,
		y: pivot.y + dy*ca - dz*sa,
		z: pivot.z + dy*sa + dz*ca,
	}
}

// mblstRotY rotates p around pivot by angle (radians) about the Y axis.
func mblstRotY(p, pivot mblstVec3, angle float64) mblstVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return mblstVec3{
		x: pivot.x + dx*ca + dz*sa,
		y: p.y,
		z: pivot.z - dx*sa + dz*ca,
	}
}

// mblstRotDirX rotates a direction vector by angle (radians) about the X axis.
func mblstRotDirX(d mblstVec3, angle float64) mblstVec3 {
	if math.Abs(angle) < 1e-12 {
		return d
	}
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return mblstVec3{
		x: d.x,
		y: d.y*ca - d.z*sa,
		z: d.y*sa + d.z*ca,
	}
}

type mblstRNG struct {
	state uint64
}

func mblstNewRNG(seed int64) *mblstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblstRNG{state: s}
}

func (r *mblstRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mblstRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblstRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mblstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mblstSubmesh) addVertex(p, n mblstVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mblstSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mblstSubmesh) addQuad(p0, p1, p2, p3 mblstVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mblstSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRotX(cx, cy, cz, sx, sy, sz, mblstV3(cx, cy, cz), 0)
}

func (m *mblstSubmesh) addBoxRotX(cx, cy, cz, sx, sy, sz float64, pivot mblstVec3, angle float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	rot := func(x, y, z float64) mblstVec3 {
		return mblstRotX(mblstV3(x, y, z), pivot, angle)
	}

	m.addQuad(rot(x0, y0, z1), rot(x1, y0, z1), rot(x1, y1, z1), rot(x0, y1, z1), 0, 0, sx, sy)
	m.addQuad(rot(x1, y0, z0), rot(x0, y0, z0), rot(x0, y1, z0), rot(x1, y1, z0), 0, 0, sx, sy)
	m.addQuad(rot(x1, y0, z1), rot(x1, y0, z0), rot(x1, y1, z0), rot(x1, y1, z1), 0, 0, sz, sy)
	m.addQuad(rot(x0, y0, z0), rot(x0, y0, z1), rot(x0, y1, z1), rot(x0, y1, z0), 0, 0, sz, sy)
	m.addQuad(rot(x0, y1, z1), rot(x1, y1, z1), rot(x1, y1, z0), rot(x0, y1, z0), 0, 0, sx, sz)
	m.addQuad(rot(x0, y0, z0), rot(x1, y0, z0), rot(x1, y0, z1), rot(x0, y0, z1), 0, 0, sx, sz)
}

func mblstBasis(dir mblstVec3) (mblstVec3, mblstVec3, mblstVec3) {
	d := dir.norm()
	up := mblstV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.95 {
		up = mblstV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v, d
}

func (m *mblstSubmesh) addBeam(p0, p1 mblstVec3, w, h float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	u, v, _ := mblstBasis(axis)
	hw, hh := w*0.5, h*0.5

	a0 := p0.add(u.mul(-hw)).add(v.mul(-hh))
	a1 := p0.add(u.mul(hw)).add(v.mul(-hh))
	a2 := p0.add(u.mul(hw)).add(v.mul(hh))
	a3 := p0.add(u.mul(-hw)).add(v.mul(hh))

	b0 := p1.add(u.mul(-hw)).add(v.mul(-hh))
	b1 := p1.add(u.mul(hw)).add(v.mul(-hh))
	b2 := p1.add(u.mul(hw)).add(v.mul(hh))
	b3 := p1.add(u.mul(-hw)).add(v.mul(hh))

	m.addQuad(a0, a1, b1, b0, 0, 0, w, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, h, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, h, length)
	m.addQuad(a0, a3, a2, a1, 0, 0, w, h)
	m.addQuad(b0, b1, b2, b3, 0, 0, w, h)
}

func (m *mblstSubmesh) addCylinder(p0, p1 mblstVec3, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, d := mblstBasis(axis)
	ring0 := make([]mblstVec3, segs)
	ring1 := make([]mblstVec3, segs)
	radDir := make([]mblstVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := u.mul(ca).add(v.mul(sa))
		radDir[i] = rd
		ring0[i] = p0.add(rd.mul(r0))
		ring1[i] = p1.add(rd.mul(r1))
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := radDir[i].add(d.mul(slope)).norm()
		n1 := radDir[j].add(d.mul(slope)).norm()

		if r0 > 1e-6 && r1 > 1e-6 {
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(ring1[j], n1, u1, length)
			v3 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
			m.addTri(v0, v2, v3)
		} else if r1 <= 1e-6 {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(p1, nMid, (u0+u1)*0.5, length)
			m.addTri(v0, v1, v2)
		} else {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(p0, nMid, (u0+u1)*0.5, 0)
			v1 := m.addVertex(ring1[j], n1, u1, length)
			v2 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
		}
	}

	if r0 > 1e-6 {
		negD := d.mul(-1)
		cIdx := m.addVertex(p0, negD, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring0[i], negD, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}

	if r1 > 1e-6 {
		cIdx := m.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring1[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

func (m *mblstSubmesh) addSphere(center mblstVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 {
		return
	}
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		theta := math.Pi * float64(i) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			n := mblstV3(st*cp, ct, st*sp).norm()
			p := center.add(n.mul(radius))
			grid[i][j] = m.addVertex(p, n, float64(j)/float64(lonSegs), float64(i)/float64(latSegs))
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < latSegs-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func (m *mblstSubmesh) addTorus(center, axis mblstVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 5 {
		minSegs = 5
	}
	u, v, d := mblstBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		phi := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := u.mul(cp).add(v.mul(sp))
		ringCenter := center.add(rad.mul(majorR))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(minSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			n := rad.mul(ct).add(d.mul(st)).norm()
			p := ringCenter.add(n.mul(minorR))
			grid[i][j] = m.addVertex(p, n, float64(i)/float64(majSegs)*2.0, float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			e := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, e)
		}
	}
}

func (m *mblstSubmesh) addTubePolyline(pts []mblstVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i+1 < len(pts); i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs)
	}
}

func (m *mblstSubmesh) addTaperedPolyline(pts []mblstVec3, radii []float64, segs int) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	for i := 0; i+1 < len(pts); i++ {
		m.addCylinder(pts[i], pts[i+1], radii[i], radii[i+1], segs)
	}
}

// addLatheRotX revolves a 2D (radius, y) profile around the Y axis centered at origin,
// then rotates all points and normals around pivot by swingRad about the X axis.
// Profile points must be ordered so outward normals face away from the solid wall
// (for an outer bell wall going from mouth upward to crown, outward normal points +r).
func (m *mblstSubmesh) addLatheRotX(profile [][2]float64, origin, pivot mblstVec3, swingRad float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}

	// Precompute cumulative arc length for clean V coordinates.
	arcLen := make([]float64, len(profile))
	for i := 1; i < len(profile); i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		arcLen[i] = arcLen[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	for k := 0; k+1 < len(profile); k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Sqrt(dr*dr + dy*dy)
		if segLen < 1e-7 {
			continue
		}
		// Outward 2D normal (nr, ny) perpendicular to tangent (dr, dy): (dy, -dr).
		nr := dy / segLen
		ny := -dr / segLen

		v0 := arcLen[k]
		v1 := arcLen[k+1]

		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := mblstRotX(mblstV3(origin.x+r0*c0, origin.y+y0, origin.z+r0*s0), pivot, swingRad)
			p01 := mblstRotX(mblstV3(origin.x+r0*c1, origin.y+y0, origin.z+r0*s1), pivot, swingRad)
			p11 := mblstRotX(mblstV3(origin.x+r1*c1, origin.y+y1, origin.z+r1*s1), pivot, swingRad)
			p10 := mblstRotX(mblstV3(origin.x+r1*c0, origin.y+y1, origin.z+r1*s0), pivot, swingRad)

			n0 := mblstRotDirX(mblstV3(nr*c0, ny, nr*s0), swingRad).norm()
			n1 := mblstRotDirX(mblstV3(nr*c1, ny, nr*s1), swingRad).norm()

			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			idx0 := m.addVertex(p00, n0, u0, v0)
			idx1 := m.addVertex(p01, n1, u1, v0)
			idx2 := m.addVertex(p11, n1, u1, v1)
			idx3 := m.addVertex(p10, n0, u0, v1)
			m.addTri(idx0, idx2, idx1)
			m.addTri(idx0, idx3, idx2)
		}
	}
}

// mblstMeshes groups all PBR material submeshes for a bell stand.
type mblstMeshes struct {
	bronze *mblstSubmesh
	brass  *mblstSubmesh
	timber *mblstSubmesh
	stone  *mblstSubmesh
	iron   *mblstSubmesh
	roof   *mblstSubmesh
	rope   *mblstSubmesh
	tassel *mblstSubmesh
}

func mblstNewMeshes() *mblstMeshes {
	return &mblstMeshes{
		bronze: &mblstSubmesh{},
		brass:  &mblstSubmesh{},
		timber: &mblstSubmesh{},
		stone:  &mblstSubmesh{},
		iron:   &mblstSubmesh{},
		roof:   &mblstSubmesh{},
		rope:   &mblstSubmesh{},
		tassel: &mblstSubmesh{},
	}
}

// mblstAddBellBody constructs a thick-walled lathed bell with acoustic lip,
// molded waist bands, shoulder, and crown dome.
func mblstAddBellBody(sub *mblstSubmesh, origin, pivot mblstVec3, mouthR, bellH, swingRad float64, profileType string, segs int) {
	var prof [][2]float64
	switch profileType {
	case "bonsho":
		// Tall cylindrical-barrel Japanese temple bell with thick acoustic lip and molded bands.
		rLip := mouthR
		rBody := mouthR * 0.92
		rTop := mouthR * 0.80
		prof = [][2]float64{
			// Inner cavity (crown down to mouth lip)
			{0.004, bellH * 0.90},
			{rTop * 0.84, bellH * 0.88},
			{rBody * 0.84, bellH * 0.45},
			{rLip * 0.82, bellH * 0.04},
			{rLip * 0.90, 0.0},
			// Outer sound bow & acoustic lip
			{rLip * 1.00, bellH * 0.015},
			{rLip * 0.99, bellH * 0.09},
			// Lower band
			{rBody * 1.04, bellH * 0.12},
			{rBody * 1.04, bellH * 0.16},
			{rBody * 0.99, bellH * 0.18},
			// Lower barrel
			{rBody * 0.98, bellH * 0.40},
			// Mid waist band
			{rBody * 1.035, bellH * 0.42},
			{rBody * 1.035, bellH * 0.46},
			{rBody * 0.97, bellH * 0.48},
			// Upper boss zone barrel
			{rTop * 1.06, bellH * 0.78},
			// Upper shoulder molding
			{rTop * 1.09, bellH * 0.80},
			{rTop * 1.09, bellH * 0.84},
			{rTop * 1.00, bellH * 0.87},
			// Domed crown
			{rTop * 0.72, bellH * 0.95},
			{rTop * 0.36, bellH * 0.99},
			{0.004, bellH},
		}
	case "belfry":
		// Classic European medieval flared church bell with wide sound bow.
		rLip := mouthR
		rWaist := mouthR * 0.62
		rShoulder := mouthR * 0.56
		prof = [][2]float64{
			// Inner cavity
			{0.004, bellH * 0.88},
			{rShoulder * 0.82, bellH * 0.85},
			{rWaist * 0.82, bellH * 0.45},
			{rLip * 0.82, bellH * 0.05},
			{rLip * 0.92, 0.0},
			// Outer flared acoustic lip & sound bow
			{rLip * 1.00, bellH * 0.02},
			{rLip * 0.96, bellH * 0.10},
			{rLip * 0.82, bellH * 0.22},
			// Lower sound-bow molded band
			{rWaist * 1.15, bellH * 0.26},
			{rWaist * 1.15, bellH * 0.30},
			{rWaist * 1.06, bellH * 0.33},
			// Concave waist
			{rWaist * 0.98, bellH * 0.56},
			// Upper inscription band
			{rShoulder * 1.08, bellH * 0.70},
			{rShoulder * 1.08, bellH * 0.75},
			{rShoulder * 1.02, bellH * 0.78},
			// Shoulder & crown
			{rShoulder * 0.96, bellH * 0.88},
			{rShoulder * 0.64, bellH * 0.96},
			{0.004, bellH},
		}
	default:
		// Gleaming nautical maritime ship bell with crisp flare and double waist ribs.
		rLip := mouthR
		rWaist := mouthR * 0.60
		rShoulder := mouthR * 0.54
		prof = [][2]float64{
			// Inner cavity
			{0.004, bellH * 0.87},
			{rShoulder * 0.82, bellH * 0.84},
			{rWaist * 0.82, bellH * 0.44},
			{rLip * 0.84, bellH * 0.04},
			{rLip * 0.93, 0.0},
			// Flared rim & turned brass lip
			{rLip * 1.00, bellH * 0.02},
			{rLip * 0.95, bellH * 0.11},
			{rLip * 0.78, bellH * 0.24},
			// Double waist ribs
			{rWaist * 1.12, bellH * 0.29},
			{rWaist * 1.05, bellH * 0.32},
			{rWaist * 1.10, bellH * 0.36},
			{rWaist * 1.00, bellH * 0.40},
			// Upper waist & shoulder
			{rWaist * 0.95, bellH * 0.64},
			{rShoulder * 1.06, bellH * 0.76},
			{rShoulder * 1.00, bellH * 0.80},
			{rShoulder * 0.90, bellH * 0.89},
			{rShoulder * 0.55, bellH * 0.97},
			{0.004, bellH},
		}
	}
	sub.addLatheRotX(prof, origin, pivot, swingRad, segs)
}

// mblstAddClapper builds an internal clapper shaft, strike ball, and lower eye-ring.
func mblstAddClapper(sub *mblstSubmesh, crownPt, pivot mblstVec3, bellH, mouthR, swingRad float64, withEyeRing bool) {
	// Clapper swings slightly further than bell for natural pendulum lag.
	cSwing := swingRad * 1.18
	top := mblstRotX(crownPt.add(mblstV3(0, -bellH*0.08, 0)), pivot, cSwing)
	ballCenter := mblstRotX(crownPt.add(mblstV3(0, -bellH*0.92, 0)), pivot, cSwing)
	tailEnd := mblstRotX(crownPt.add(mblstV3(0, -bellH*1.08, 0)), pivot, cSwing)

	shaftR := math.Max(mouthR*0.055, 0.010)
	ballR := math.Max(mouthR*0.18, 0.028)

	sub.addCylinder(top, ballCenter, shaftR*0.85, shaftR*1.15, 10)
	sub.addSphere(ballCenter, ballR, 8, 12)
	sub.addCylinder(ballCenter, tailEnd, shaftR*1.1, shaftR*0.65, 10)

	if withEyeRing {
		ringCenter := mblstRotX(crownPt.add(mblstV3(0, -bellH*1.12, 0)), pivot, cSwing)
		sub.addTorus(ringCenter, mblstV3(1, 0, 0), shaftR*2.2, shaftR*0.62, 12, 6)
	}
}

// mblstBuildBonsho constructs a Japanese bonsho bronze temple bell pavilion (shoro)
// with stone plinth, 4-pillar curved-eave tiled roof, studded boss bonsho bell,
// and rope-suspended swinging wooden striker beam (shumoku).
func mblstBuildBonsho(ms *mblstMeshes, opts mblstOptions, rng *mblstRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	// 1. Grounded two-tier stone plinth (y = 0).
	plinthH1 := H * 0.075
	plinthH2 := H * 0.055
	plinthTop := plinthH1 + plinthH2
	ms.stone.addBox(0, plinthH1*0.5, 0, W, plinthH1, D)
	ms.stone.addBox(0, plinthH1+plinthH2*0.5, 0, W*0.90, plinthH2, D*0.90)

	// Carved granite entry step on +Z side.
	stepW := W * 0.36
	stepD := D * 0.14
	ms.stone.addBox(0, plinthH1*0.42, D*0.5+stepD*0.38, stepW, plinthH1*0.84, stepD)

	// Central acoustic resonance pit ring (kamebara) on top of plinth.
	pitR := math.Min(W, D) * 0.22
	ms.stone.addTorus(mblstV3(0, plinthTop+0.015, 0), mblstV3(0, 1, 0), pitR, math.Max(H*0.012, 0.025), 20, 8)

	// 2. Four slightly battered hinoki pillars with corner granite soseki pads.
	colSpanX := W * 0.34
	colSpanZ := D * 0.34
	eaveY := H * 0.66
	colR := math.Min(W, D) * 0.042
	batter := 0.86

	corners := [4][2]float64{
		{-1, -1}, {1, -1}, {1, 1}, {-1, 1},
	}
	topPts := make([]mblstVec3, 4)
	for i, c := range corners {
		bx := c[0] * colSpanX
		bz := c[1] * colSpanZ
		tx := bx * batter
		tz := bz * batter
		// Granite base pad (soseki).
		ms.stone.addCylinder(mblstV3(bx, plinthTop, bz), mblstV3(bx, plinthTop+H*0.032, bz), colR*1.65, colR*1.35, 12)
		// Tapered hinoki pillar.
		p0 := mblstV3(bx, plinthTop+H*0.028, bz)
		p1 := mblstV3(tx, eaveY, tz)
		topPts[i] = p1
		ms.timber.addCylinder(p0, p1, colR*1.08, colR*0.92, 14)

		// Forged iron base collar & upper bracket band.
		ms.iron.addCylinder(mblstV3(bx, plinthTop+H*0.030, bz), mblstV3(bx, plinthTop+H*0.055, bz), colR*1.14, colR*1.12, 12)
		ms.iron.addCylinder(mblstV3(tx, eaveY-H*0.035, tz), mblstV3(tx, eaveY-H*0.012, tz), colR*1.02, colR*1.02, 12)

		// Traditional stepped bracket block (masugumi) atop each pillar.
		ms.timber.addBox(tx, eaveY+H*0.018, tz, colR*3.0, H*0.036, colR*3.0)
		ms.timber.addBox(tx, eaveY+H*0.048, tz, colR*4.4, H*0.026, colR*1.8)
		ms.timber.addBox(tx, eaveY+H*0.048, tz, colR*1.8, H*0.026, colR*4.4)
	}

	// Lower & upper penetrating tie beams (nuki & kashiranuki) with protruding tenons.
	lowerTieY := plinthTop + (eaveY-plinthTop)*0.22
	upperTieY := eaveY - H*0.045
	beamT := colR * 1.15
	for _, level := range []struct {
		y     float64
		scale float64
		thick float64
	}{
		{lowerTieY, 0.96, beamT * 0.78},
		{upperTieY, batter * 1.02, beamT * 1.05},
	} {
		sx := colSpanX * level.scale
		sz := colSpanZ * level.scale
		over := colR * 2.4
		// Front & back beams along X.
		ms.timber.addBeam(mblstV3(-sx-over, level.y, -sz), mblstV3(sx+over, level.y, -sz), level.thick, level.thick*1.25)
		ms.timber.addBeam(mblstV3(-sx-over, level.y, sz), mblstV3(sx+over, level.y, sz), level.thick, level.thick*1.25)
		// Left & right beams along Z.
		ms.timber.addBeam(mblstV3(-sx, level.y, -sz-over), mblstV3(-sx, level.y, sz+over), level.thick, level.thick*1.25)
		ms.timber.addBeam(mblstV3(sx, level.y, -sz-over), mblstV3(sx, level.y, sz+over), level.thick, level.thick*1.25)
	}

	// Heavy central bell suspension cross-beam (hari).
	hariY := eaveY + H*0.02
	ms.timber.addBeam(mblstV3(-colSpanX*batter*1.05, hariY, 0), mblstV3(colSpanX*batter*1.05, hariY, 0), beamT*1.35, beamT*1.65)
	// Forged iron bell-hanging saddle strap & hook at center.
	ms.iron.addBox(0, hariY, 0, beamT*1.6, beamT*1.8, beamT*1.5)
	ms.iron.addTorus(mblstV3(0, hariY-beamT*1.15, 0), mblstV3(1, 0, 0), beamT*0.58, beamT*0.18, 12, 6)

	// 3. Curved-eave tiled timber shoro roof (irimoya hip-and-gable).
	roofBaseY := eaveY + H*0.062
	ridgeY := H
	eaveW := W * 0.62
	eaveD := D * 0.62
	ridgeHalfX := W * 0.24
	const roofLayers = 6

	// Build 4 curved roof slopes with upturned corner eaves (sori).
	for side := 0; side < 4; side++ {
		for l := 0; l < roofLayers; l++ {
			t0 := float64(l) / float64(roofLayers)
			t1 := float64(l+1) / float64(roofLayers)
			// Concave Japanese roof curve: steeper near ridge, upturned at eaves.
			y0 := roofBaseY + (ridgeY-roofBaseY)*math.Pow(t0, 1.38)
			y1 := roofBaseY + (ridgeY-roofBaseY)*math.Pow(t1, 1.38)
			// Slight upward flare at very outer eave tip.
			sori0 := (1.0 - t0) * (1.0 - t0) * H * 0.032
			sori1 := (1.0 - t1) * (1.0 - t1) * H * 0.032

			xSpan0 := ridgeHalfX + (eaveW-ridgeHalfX)*(1.0-t0)
			xSpan1 := ridgeHalfX + (eaveW-ridgeHalfX)*(1.0-t1)
			zSpan0 := eaveD * (1.0 - t0)
			zSpan1 := eaveD * (1.0 - t1)

			var a0, a1, b1, b0 mblstVec3
			switch side {
			case 0: // +Z front slope
				a0 = mblstV3(-xSpan0, y0+sori0, zSpan0)
				a1 = mblstV3(xSpan0, y0+sori0, zSpan0)
				b1 = mblstV3(xSpan1, y1+sori1, zSpan1)
				b0 = mblstV3(-xSpan1, y1+sori1, zSpan1)
			case 1: // -Z back slope
				a0 = mblstV3(xSpan0, y0+sori0, -zSpan0)
				a1 = mblstV3(-xSpan0, y0+sori0, -zSpan0)
				b1 = mblstV3(-xSpan1, y1+sori1, -zSpan1)
				b0 = mblstV3(xSpan1, y1+sori1, -zSpan1)
			case 2: // +X right hip slope
				a0 = mblstV3(xSpan0, y0+sori0, zSpan0)
				a1 = mblstV3(xSpan0, y0+sori0, -zSpan0)
				b1 = mblstV3(xSpan1, y1+sori1, -zSpan1)
				b0 = mblstV3(xSpan1, y1+sori1, zSpan1)
			case 3: // -X left hip slope
				a0 = mblstV3(-xSpan0, y0+sori0, -zSpan0)
				a1 = mblstV3(-xSpan0, y0+sori0, zSpan0)
				b1 = mblstV3(-xSpan1, y1+sori1, zSpan1)
				b0 = mblstV3(-xSpan1, y1+sori1, -zSpan1)
			}

			// Upper dark kawara tile surface.
			ms.roof.addQuad(a0, a1, b1, b0, 0, t0, 2, t1)
			// Underside timber soffit thickness.
			off := mblstV3(0, -H*0.022, 0)
			ms.timber.addQuad(a1.add(off), a0.add(off), b0.add(off), b1.add(off), 0, t0, 2, t1)
			if l == 0 {
				// Eave fascia trim.
				ms.timber.addQuad(a0.add(off), a1.add(off), a1, a0, 0, 0, 2, 0.2)
			}
		}
	}

	// Ribbed kawara tile ridges running down front & back slopes.
	tileCols := 9
	tileR := math.Max(W*0.011, 0.018)
	for i := 0; i <= tileCols; i++ {
		frac := -1.0 + 2.0*float64(i)/float64(tileCols)
		for _, sz := range []float64{-1, 1} {
			pTop := mblstV3(frac*ridgeHalfX, ridgeY+tileR*0.6, 0)
			pMid := mblstV3(frac*(ridgeHalfX+eaveW)*0.5, roofBaseY+(ridgeY-roofBaseY)*0.40+tileR*0.6, sz*eaveD*0.52)
			pBot := mblstV3(frac*eaveW, roofBaseY+H*0.032+tileR*0.6, sz*eaveD)
			ms.roof.addTubePolyline([]mblstVec3{pTop, pMid, pBot}, tileR, 6)
			// Circular eave end-cap tile (nokimarugawara).
			ms.brass.addCylinder(pBot, pBot.add(mblstV3(0, 0, sz*tileR*0.7)), tileR*1.15, tileR*1.15, 8)
		}
	}

	// Main ridge beam (mune) & upturned ceremonial end tiles (onigawara).
	ridgeR := math.Max(H*0.026, 0.045)
	ms.roof.addBeam(mblstV3(-ridgeHalfX*1.08, ridgeY+ridgeR*0.5, 0), mblstV3(ridgeHalfX*1.08, ridgeY+ridgeR*0.5, 0), ridgeR*1.4, ridgeR*1.6)
	for _, sx := range []float64{-1, 1} {
		// Corner hip ridge ribs.
		for _, sz := range []float64{-1, 1} {
			pTop := mblstV3(sx*ridgeHalfX, ridgeY+ridgeR*0.4, 0)
			pCorner := mblstV3(sx*eaveW, roofBaseY+H*0.036, sz*eaveD)
			ms.roof.addCylinder(pTop, pCorner, ridgeR*0.65, ridgeR*0.75, 8)
		}
		// Onigawara gable finials.
		ox := sx * (ridgeHalfX * 1.06)
		ms.roof.addBox(ox, ridgeY+ridgeR*1.3, 0, ridgeR*1.2, ridgeR*2.4, ridgeR*1.8)
		ms.brass.addSphere(mblstV3(ox, ridgeY+ridgeR*2.6, 0), ridgeR*0.55, 6, 10)
	}

	// Exposed underside rafters (taruki) on front & back eaves.
	for i := -3; i <= 3; i++ {
		rx := float64(i) * (eaveW * 0.24)
		for _, sz := range []float64{-1, 1} {
			ms.timber.addBeam(
				mblstV3(rx*0.65, eaveY+H*0.04, sz*colSpanZ*batter*0.7),
				mblstV3(rx, roofBaseY+H*0.01, sz*eaveD*0.95),
				colR*0.42, colR*0.48,
			)
		}
	}

	// 4. Lathed Bonsho Temple Bell with studded boss rows & dragon cannon loop.
	bellH := H * 0.34
	bellMouthR := math.Min(W, D) * 0.175
	bellCrownY := hariY - beamT*1.65
	bellOrigin := mblstV3(0, bellCrownY-bellH, 0)
	bellPivot := mblstV3(0, hariY-beamT*1.15, 0)
	// Subtle bell sway from striker impact or wind (15% of swing).
	bellSwing := swingRad * 0.15

	mblstAddBellBody(ms.bronze, bellOrigin, bellPivot, bellMouthR, bellH, bellSwing, "bonsho", 28)

	// Dragon-head crown cannon loop (ryuzu).
	ryuzuBase := mblstV3(0, bellCrownY, 0)
	ryuzuTop := mblstV3(0, bellCrownY+beamT*0.62, 0)
	for _, side := range []float64{-1, 1} {
		archPts := []mblstVec3{
			mblstRotX(ryuzuBase.add(mblstV3(side*bellMouthR*0.26, -bellH*0.03, 0)), bellPivot, bellSwing),
			mblstRotX(ryuzuBase.add(mblstV3(side*bellMouthR*0.22, beamT*0.42, 0)), bellPivot, bellSwing),
			mblstRotX(ryuzuTop, bellPivot, bellSwing),
		}
		ms.brass.addTubePolyline(archPts, bellMouthR*0.095, 8)
	}

	// Studded boss rows (chichi): 4 quadrants around upper barrel, 3x3 bosses each.
	bossR := math.Max(bellMouthR*0.042, 0.010)
	for q := 0; q < 4; q++ {
		baseAng := float64(q)*math.Pi*0.5 + math.Pi*0.25
		for row := 0; row < 3; row++ {
			by := bellH * (0.56 + float64(row)*0.075)
			rad := bellMouthR * (0.90 - float64(row)*0.025)
			for col := -1; col <= 1; col++ {
				ang := baseAng + float64(col)*0.22
				bp := mblstV3(rad*math.Cos(ang), bellOrigin.y+by, rad*math.Sin(ang))
				ms.brass.addSphere(mblstRotX(bp, bellPivot, bellSwing), bossR, 6, 8)
			}
		}
	}

	// Lotus striking medallions (tsukiza) on +Z and -Z lower waist.
	for _, sz := range []float64{-1, 1} {
		center := mblstRotX(mblstV3(0, bellOrigin.y+bellH*0.28, sz*bellMouthR*0.92), bellPivot, bellSwing)
		ms.brass.addTorus(center, mblstV3(0, 0, sz), bellMouthR*0.18, bellMouthR*0.032, 14, 6)
		ms.brass.addSphere(center, bellMouthR*0.075, 6, 10)
	}

	// 5. External rope-suspended swinging wooden striker beam (shumoku).
	// Suspended on +Z side of bell from front eave beam, pivoted by -swing.
	strikerPivot := mblstV3(0, upperTieY, colSpanZ*batter*1.08)
	strikerY := bellOrigin.y + bellH*0.28
	strikerLen := D * 0.56
	strikerR := math.Max(math.Min(W, D)*0.034, 0.055)
	// Position striker front tip just clear of the bell's +Z lotus medallion at swing=0.
	strikerFrontZ := bellMouthR*0.98 + 0.09
	strikerBackZ := strikerFrontZ + strikerLen

	// Two hemp suspension ropes from eave beam down to striker beam.
	ropeAttachZ1 := strikerFrontZ + strikerLen*0.24
	ropeAttachZ2 := strikerFrontZ + strikerLen*0.76
	ropeR := math.Max(strikerR*0.18, 0.010)
	for _, rz := range []float64{ropeAttachZ1, ropeAttachZ2} {
		topAnchor := mblstV3(0, upperTieY, rz)
		botAnchor := mblstRotX(mblstV3(0, strikerY+strikerR*0.8, rz), strikerPivot, swingRad)
		ms.rope.addCylinder(topAnchor, botAnchor, ropeR, ropeR, 8)
		// Rope collar wrap around striker log.
		ms.rope.addTorus(mblstRotX(mblstV3(0, strikerY, rz), strikerPivot, swingRad), mblstV3(0, 0, 1), strikerR*1.08, ropeR*1.2, 12, 6)
	}

	// Wooden striker log (shumoku) with slight natural variation from seed.
	jitter := rng.rangeF(-0.004, 0.004)
	sFront := mblstRotX(mblstV3(jitter, strikerY, strikerFrontZ), strikerPivot, swingRad)
	sBack := mblstRotX(mblstV3(jitter, strikerY, strikerBackZ), strikerPivot, swingRad)
	ms.timber.addCylinder(sFront, sBack, strikerR*0.92, strikerR*1.06, 14)

	// Iron end-cap bands on striker beam.
	sFrontCap := mblstRotX(mblstV3(jitter, strikerY, strikerFrontZ+strikerLen*0.07), strikerPivot, swingRad)
	ms.iron.addCylinder(sFront, sFrontCap, strikerR*0.98, strikerR*1.02, 14)
	sBackCap := mblstRotX(mblstV3(jitter, strikerY, strikerBackZ-strikerLen*0.07), strikerPivot, swingRad)
	ms.iron.addCylinder(sBackCap, sBack, strikerR*1.08, strikerR*1.08, 14)

	// Pull rope & crimson braided tassel hanging from back end of striker beam.
	pullLen := math.Min(strikerY*0.48, H*0.22)
	pRopeTop := sBack
	pRopeMid := sBack.add(mblstV3(0, -pullLen*0.55, pullLen*0.08*math.Sin(swingRad)))
	pRopeBot := sBack.add(mblstV3(0, -pullLen, pullLen*0.14*math.Sin(swingRad)))
	ms.rope.addTubePolyline([]mblstVec3{pRopeTop, pRopeMid, pRopeBot}, ropeR*1.15, 8)
	// Crimson ceremonial tassel at end of pull rope.
	ms.tassel.addSphere(pRopeBot, ropeR*2.4, 8, 10)
	ms.tassel.addCylinder(pRopeBot, pRopeBot.add(mblstV3(0, -ropeR*6.5, 0)), ropeR*1.6, ropeR*2.8, 10)
}

// mblstBuildBelfry constructs a medieval mortised oak A-frame bell yoke stand
// with braced trestle base, forged iron straps, swinging European bell & clapper,
// large spoked wooden ringing wheel, and hemp pull rope with crimson sally tassel.
func mblstBuildBelfry(ms *mblstMeshes, opts mblstOptions, rng *mblstRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	postT := math.Max(math.Min(W, D)*0.068, 0.085)
	sillH := postT * 1.15
	padH := H * 0.045
	sillY := padH + sillH*0.5

	// 1. Grounded corner stone plinth pads (y = 0) and heavy mortised oak trestle sills.
	frameHalfX := W * 0.36
	frameHalfZ := D * 0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.stone.addBox(sx*frameHalfX, padH*0.5, sz*frameHalfZ, postT*2.4, padH, postT*2.4)
		}
		// Longitudinal oak sole plates along Z.
		ms.timber.addBox(sx*frameHalfX, sillY, 0, postT*1.25, sillH, D*0.96)
	}
	// Cross-tie sleepers along X connecting the two A-frames.
	for _, sz := range []float64{-0.76, 0.76} {
		ms.timber.addBox(0, sillY, sz*frameHalfZ, W*0.92, sillH*0.92, postT*1.15)
		// Forged iron corner L-straps & bolts.
		for _, sx := range []float64{-1, 1} {
			ms.iron.addBox(sx*frameHalfX, sillY+sillH*0.52, sz*frameHalfZ, postT*1.5, postT*0.18, postT*1.5)
			ms.iron.addCylinder(
				mblstV3(sx*frameHalfX, sillY+sillH*0.55, sz*frameHalfZ),
				mblstV3(sx*frameHalfX, sillY+sillH*0.72, sz*frameHalfZ),
				postT*0.16, postT*0.16, 6,
			)
		}
	}

	// 2. Twin heavy medieval mortised oak A-frame bents (left -X and right +X).
	axleY := H * 0.72
	capY := axleY - postT*0.85
	topZ := D * 0.11

	for _, sx := range []float64{-1, 1} {
		fx := sx * frameHalfX
		// Slanted A-frame principal legs front (+Z) & back (-Z).
		for _, sz := range []float64{-1, 1} {
			pBot := mblstV3(fx, padH+sillH*0.85, sz*frameHalfZ*0.88)
			pTop := mblstV3(fx, capY, sz*topZ)
			ms.timber.addBeam(pBot, pTop, postT*1.1, postT*1.1)

			// Diagonal knee brace from sole plate up to principal leg.
			kBot := mblstV3(fx, padH+sillH*0.9, sz*frameHalfZ*0.36)
			kTop := mblstV3(fx, padH+(capY-padH)*0.48, sz*(frameHalfZ*0.52))
			ms.timber.addBeam(kBot, kTop, postT*0.72, postT*0.72)

			// Forged iron mortise reinforcement strap at base of leg.
			ms.iron.addBox(fx, padH+sillH*1.15, sz*frameHalfZ*0.84, postT*1.32, postT*0.35, postT*0.95)
		}

		// Central king-post upright & mid horizontal collar beam.
		ms.timber.addBox(fx, (padH+sillH+capY)*0.5, 0, postT*0.95, capY-(padH+sillH), postT*0.95)
		midY := padH + (capY-padH)*0.54
		ms.timber.addBox(fx, midY, 0, postT*1.15, postT*0.95, D*0.52)

		// Top cap beam & cast-iron pillow-block axle bearing.
		ms.timber.addBox(fx, capY, 0, postT*1.35, postT*1.15, topZ*3.4)
		ms.iron.addBox(fx, capY+postT*0.72, 0, postT*1.1, postT*0.55, postT*1.4)
		ms.iron.addTorus(mblstV3(fx, axleY, 0), mblstV3(1, 0, 0), postT*0.42, postT*0.18, 12, 6)
	}

	// Transverse diagonal wind braces connecting left & right A-frames on -Z back side.
	ms.timber.addBeam(
		mblstV3(-frameHalfX, padH+sillH, -frameHalfZ*0.84),
		mblstV3(frameHalfX, capY-postT*0.6, -topZ*1.3),
		postT*0.68, postT*0.68,
	)
	ms.timber.addBeam(
		mblstV3(frameHalfX, padH+sillH, -frameHalfZ*0.84),
		mblstV3(-frameHalfX, capY-postT*0.6, -topZ*1.3),
		postT*0.68, postT*0.68,
	)

	// Upper timber crown tie-arch with protective weathered slate saddle ridge above wheel.
	crownArchY := H * 0.96
	for _, sx := range []float64{-1, 1} {
		ms.timber.addBeam(
			mblstV3(sx*frameHalfX, capY+postT*0.4, 0),
			mblstV3(sx*frameHalfX*0.82, crownArchY, 0),
			postT*0.82, postT*0.82,
		)
	}
	ms.timber.addBox(0, crownArchY, 0, W*0.72, postT*0.85, postT*1.15)
	// Protective lead-slate ridge flashing on top of crown beam.
	ms.roof.addBox(0, crownArchY+postT*0.52, 0, W*0.76, postT*0.24, postT*1.45)

	// 3. Horizontal forged iron axle & swinging oak bell yoke (headstock).
	pivot := mblstV3(0, axleY, 0)
	axleR := math.Max(postT*0.24, 0.025)
	ms.iron.addCylinder(mblstV3(-frameHalfX-postT*0.8, axleY, 0), mblstV3(frameHalfX+postT*1.1, axleY, 0), axleR, axleR, 12)

	// Heavy oak headstock yoke beam straddling the bell crown (rotates with -swing).
	yokeW := frameHalfX * 1.62
	yokeH := postT * 1.45
	yokeD := postT * 1.55
	ms.timber.addBoxRotX(0, axleY+yokeH*0.22, 0, yokeW, yokeH, yokeD, pivot, swingRad)
	// Stepped upper crown hump on headstock.
	ms.timber.addBoxRotX(0, axleY+yokeH*0.82, 0, yokeW*0.52, yokeH*0.55, yokeD*0.92, pivot, swingRad)

	// Forged iron U-straps & bolts clamping bell crown to oak yoke.
	for _, sx := range []float64{-0.22, 0.22} {
		ux := sx * yokeW
		ms.iron.addBoxRotX(ux, axleY+yokeH*0.26, 0, postT*0.32, yokeH*1.28, yokeD*1.12, pivot, swingRad)
	}

	// 4. Lathed medieval bronze bell & internal iron clapper (pivoted by -swing).
	bellH := H * 0.36
	bellMouthR := math.Min(W*0.26, D*0.28)
	bellCrownY := axleY - yokeH*0.30
	bellOrigin := mblstV3(0, bellCrownY-bellH, 0)

	mblstAddBellBody(ms.bronze, bellOrigin, pivot, bellMouthR, bellH, swingRad, "belfry", 28)

	// Brass crown cannons (4 suspension loops bolted into oak yoke).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cPt := mblstRotX(mblstV3(bellMouthR*0.20*math.Cos(ang), bellCrownY+yokeH*0.04, bellMouthR*0.20*math.Sin(ang)), pivot, swingRad)
		ms.brass.addTorus(cPt, mblstV3(math.Cos(ang), 0, math.Sin(ang)), bellMouthR*0.10, bellMouthR*0.032, 10, 6)
	}

	// Internal forged iron clapper.
	mblstAddClapper(ms.iron, mblstV3(0, bellCrownY, 0), pivot, bellH, bellMouthR, swingRad, false)

	// 5. Large spoked wooden ringing wheel mounted on +X side of headstock axle.
	wheelX := frameHalfX * 0.68
	wheelR := math.Min(H*0.24, D*0.36)
	rimThick := math.Max(postT*0.32, 0.032)
	wheelCenter := mblstV3(wheelX, axleY, 0)

	// Grooved wheel rim (double torus forming rope groove).
	ms.timber.addTorus(wheelCenter.add(mblstV3(-rimThick*0.42, 0, 0)), mblstV3(1, 0, 0), wheelR, rimThick*0.52, 28, 8)
	ms.timber.addTorus(wheelCenter.add(mblstV3(rimThick*0.42, 0, 0)), mblstV3(1, 0, 0), wheelR, rimThick*0.52, 28, 8)
	ms.timber.addTorus(wheelCenter, mblstV3(1, 0, 0), wheelR-rimThick*0.35, rimThick*0.45, 28, 8)

	// Wheel hub boss.
	ms.timber.addCylinder(
		wheelCenter.add(mblstV3(-rimThick*1.2, 0, 0)),
		wheelCenter.add(mblstV3(rimThick*1.2, 0, 0)),
		axleR*2.2, axleR*2.2, 12,
	)

	// 8 radial wooden spokes rotating with -swing + iron rim splice plates.
	const spokeCount = 8
	for i := 0; i < spokeCount; i++ {
		ang := swingRad + 2.0*math.Pi*float64(i)/float64(spokeCount)
		spokeEnd := wheelCenter.add(mblstV3(0, wheelR*math.Cos(ang), wheelR*math.Sin(ang)))
		ms.timber.addCylinder(wheelCenter, spokeEnd, rimThick*0.42, rimThick*0.34, 8)
		if i%2 == 0 {
			splicePt := wheelCenter.add(mblstV3(0, (wheelR-rimThick*0.1)*math.Cos(ang), (wheelR-rimThick*0.1)*math.Sin(ang)))
			ms.iron.addBox(splicePt.x, splicePt.y, splicePt.z, rimThick*1.2, rimThick*0.65, rimThick*0.65)
		}
	}

	// 6. Braided hemp ringing rope wrapping around wheel & dropping to crimson sally tassel.
	ropeR := math.Max(rimThick*0.36, 0.014)
	ropePts := make([]mblstVec3, 0, 14)
	// Wrap around upper-front arc of ringing wheel.
	for i := 0; i <= 8; i++ {
		a := -math.Pi*0.25 + (math.Pi*0.75)*float64(i)/8.0
		ropePts = append(ropePts, wheelCenter.add(mblstV3(0, wheelR*math.Cos(a), wheelR*math.Sin(a))))
	}
	// Drop vertically down from front tangent (+Z) of wheel to waist-height sally.
	ropeDropZ := wheelR
	sallyTopY := math.Max(H*0.28+rng.rangeF(-0.02, 0.02), padH+sillH+0.15)
	sallyBotY := math.Max(sallyTopY-H*0.10, padH+0.10)
	ropePts = append(ropePts, mblstV3(wheelX, sallyTopY, ropeDropZ))
	ms.rope.addTubePolyline(ropePts, ropeR, 8)

	// Woven crimson sally grip & braided tassel end.
	ms.tassel.addCylinder(mblstV3(wheelX, sallyTopY, ropeDropZ), mblstV3(wheelX, sallyBotY, ropeDropZ), ropeR*2.1, ropeR*2.1, 10)
	ms.tassel.addSphere(mblstV3(wheelX, sallyBotY, ropeDropZ), ropeR*2.4, 8, 10)
	ms.rope.addCylinder(mblstV3(wheelX, sallyBotY, ropeDropZ), mblstV3(wheelX, math.Max(sallyBotY-ropeR*5.0, 0.06), ropeDropZ), ropeR*1.0, ropeR*0.8, 8)
}

// mblstBuildNautical constructs a gleaming polished brass maritime ship bell
// suspended in a twin-dolphin/scroll bronze stanchion arch bolted to an oiled
// teak deck plinth, with internal brass clapper and knotted white monkey-fist lanyard.
func mblstBuildNautical(ms *mblstMeshes, opts mblstOptions, rng *mblstRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	// 1. Grounded oiled teak deck plinth (y = 0) with brass trim & bolted bronze flange.
	baseH := H * 0.065
	flangeH := H * 0.045
	flangeTop := baseH + flangeH

	// Two-step beveled teak deck platform spanning W x D.
	ms.timber.addBox(0, baseH*0.48, 0, W, baseH*0.96, D) // ends inside the brass that caps it
	ms.brass.addBox(0, baseH*0.92, 0, W*1.015, baseH*0.16, D*1.015)

	// Heavy circular/octagonal cast-bronze mounting flange bolted to deck.
	flangeR := math.Min(W, D) * 0.36
	ms.brass.addCylinder(mblstV3(0, baseH, 0), mblstV3(0, flangeTop, 0), flangeR, flangeR*0.88, 16)
	ms.brass.addTorus(mblstV3(0, flangeTop, 0), mblstV3(0, 1, 0), flangeR*0.86, flangeH*0.24, 18, 8)

	// 8 hex iron/bronze deck bolts around flange perimeter.
	boltR := math.Max(flangeR*0.055, 0.015)
	for i := 0; i < 8; i++ {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		bx := flangeR * 0.90 * math.Cos(ang)
		bz := flangeR * 0.90 * math.Sin(ang)
		ms.iron.addCylinder(mblstV3(bx, baseH, bz), mblstV3(bx, flangeTop+boltR*0.8, bz), boltR, boltR, 6)
	}

	// 2. Twin-dolphin / scroll bronze stanchion arch rising from deck flange to crown yoke.
	archSpanX := W * 0.34
	crownY := H * 0.86
	armR := math.Max(math.Min(W, D)*0.036, 0.032)

	for _, sx := range []float64{-1, 1} {
		// Base volute scroll coil (stylized dolphin tail curl).
		tailCenter := mblstV3(sx*(archSpanX*0.84), flangeTop+armR*2.2, 0)
		ms.brass.addTorus(tailCenter, mblstV3(0, 0, 1), armR*1.65, armR*0.62, 14, 8)

		// Sweeping S-curved dolphin/scroll stanchion arm rising to arch crown.
		const armSteps = 14
		pts := make([]mblstVec3, armSteps+1)
		radii := make([]float64, armSteps+1)
		for i := 0; i <= armSteps; i++ {
			t := float64(i) / float64(armSteps)
			// Graceful S-curve: flares slightly outward at lower waist, arches inward to crown.
			xFrac := (1.0 - t*t) + 0.16*math.Sin(t*math.Pi*2.0)*(1.0-t)
			x := sx * (archSpanX*0.86*xFrac + armR*0.5*t)
			y := flangeTop + (crownY-flangeTop)*(1.0-math.Pow(1.0-t, 1.35))
			z := 0.0
			pts[i] = mblstV3(x, y, z)
			// Tapered dolphin body profile: thicker at lower body, slender at arch neck.
			radii[i] = armR * (1.28 - 0.42*t + 0.16*math.Sin(t*math.Pi))
		}
		ms.brass.addTaperedPolyline(pts, radii, 12)

		// Sculpted dorsal fin / crest scroll along outer shoulder of each dolphin arm.
		finPts := []mblstVec3{
			pts[4].add(mblstV3(sx*armR*0.6, 0, 0)),
			pts[6].add(mblstV3(sx*armR*1.5, armR*0.4, 0)),
			pts[8].add(mblstV3(sx*armR*1.2, armR*0.5, 0)),
			pts[10].add(mblstV3(sx*armR*0.4, 0, 0)),
		}
		ms.brass.addTubePolyline(finPts, armR*0.42, 8)

		// Decorative bronze collar rings at base & upper neck of each arm.
		ms.bronze.addTorus(pts[2], mblstV3(0, 1, 0), radii[2]*1.18, armR*0.24, 12, 6)
		ms.bronze.addTorus(pts[11], mblstV3(1, 0.5, 0), radii[11]*1.18, armR*0.22, 12, 6)

		// Cast-bronze side mounting plinth & bolt gusset at arm base.
		ms.brass.addBox(sx*archSpanX*0.82, flangeTop+armR*0.9, 0, armR*2.8, armR*1.8, armR*2.8)
	}

	// Ornate crown finial / compass-rose cap atop the arch (reaches H).
	ms.brass.addCylinder(mblstV3(0, crownY-armR*0.8, 0), mblstV3(0, crownY+armR*1.4, 0), armR*1.9, armR*1.2, 14)
	finialTop := H
	ms.brass.addCylinder(mblstV3(0, crownY+armR*1.3, 0), mblstV3(0, finialTop-armR*0.8, 0), armR*0.85, armR*0.35, 12)
	ms.bronze.addSphere(mblstV3(0, finialTop-armR*0.7, 0), armR*0.72, 8, 12)

	// Decorative cross-brace bar with central fouled-anchor medallion at lower third.
	braceY := flangeTop + (crownY-flangeTop)*0.14
	ms.brass.addCylinder(mblstV3(-archSpanX*0.82, braceY, 0), mblstV3(archSpanX*0.82, braceY, 0), armR*0.45, armR*0.45, 10)
	ms.bronze.addTorus(mblstV3(0, braceY, 0), mblstV3(0, 0, 1), armR*1.45, armR*0.28, 14, 6)
	ms.brass.addCylinder(mblstV3(0, braceY-armR*1.1, 0), mblstV3(0, braceY+armR*1.1, 0), armR*0.22, armR*0.22, 8)

	// 3. Hinged brass yoke pin & gleaming polished brass maritime ship bell (pivoted by -swing).
	pivotY := crownY - armR*1.2
	pivot := mblstV3(0, pivotY, 0)
	ms.iron.addCylinder(mblstV3(-armR*1.5, pivotY, 0), mblstV3(armR*1.5, pivotY, 0), armR*0.32, armR*0.32, 10)
	ms.brass.addTorus(pivot, mblstV3(1, 0, 0), armR*0.95, armR*0.26, 12, 6)

	bellH := H * 0.34
	bellMouthR := math.Min(W*0.22, D*0.24)
	bellCrownY := pivotY - armR*1.1
	bellOrigin := mblstV3(0, bellCrownY-bellH, 0)

	// Gleaming polished brass ship bell body.
	mblstAddBellBody(ms.bronze, bellOrigin, pivot, bellMouthR, bellH, swingRad, "nautical", 30)

	// Turned brass crown nut & mounting clevis connecting bell to yoke pin.
	clevisBot := mblstRotX(mblstV3(0, bellCrownY-bellH*0.02, 0), pivot, swingRad)
	clevisTop := mblstRotX(mblstV3(0, pivotY, 0), pivot, swingRad)
	ms.brass.addCylinder(clevisBot, clevisTop, bellMouthR*0.14, bellMouthR*0.10, 12)

	// 4. Internal brass clapper with lower eye-ring.
	mblstAddClapper(ms.brass, mblstV3(0, bellCrownY, 0), pivot, bellH, bellMouthR, swingRad, true)

	// 5. Knotted white cotton monkey-fist lanyard hanging from clapper eye-ring.
	cSwing := swingRad * 1.18
	eyePt := mblstRotX(mblstV3(0, bellCrownY-bellH*1.14, 0), pivot, cSwing)
	lanyardLen := math.Min(H*0.22, (bellCrownY-bellH*1.14)-flangeTop-0.12)
	if lanyardLen < 0.08 {
		lanyardLen = 0.08
	}
	ropeR := math.Max(bellMouthR*0.042, 0.011)

	// Slight sway curve along lanyard.
	swayOff := rng.rangeF(-0.003, 0.003)
	midPt := eyePt.add(mblstV3(swayOff, -lanyardLen*0.50, lanyardLen*0.14*math.Sin(cSwing)))
	knotPt := eyePt.add(mblstV3(swayOff, -lanyardLen, lanyardLen*0.26*math.Sin(cSwing)))
	ms.rope.addTubePolyline([]mblstVec3{eyePt, midPt, knotPt}, ropeR, 10)

	// Decorative Turk's-head knot collar midway down the lanyard.
	ms.rope.addTorus(midPt, mblstV3(0, 1, 0), ropeR*1.45, ropeR*0.72, 12, 6)

	// Woven white monkey-fist knot (core sphere + 3 orthogonal braided torus wraps).
	fistR := ropeR * 2.7
	ms.rope.addSphere(knotPt, fistR*0.88, 8, 12)
	ms.rope.addTorus(knotPt, mblstV3(1, 0, 0), fistR*0.82, ropeR*0.72, 14, 6)
	ms.rope.addTorus(knotPt, mblstV3(0, 1, 0), fistR*0.82, ropeR*0.72, 14, 6)
	ms.rope.addTorus(knotPt, mblstV3(0, 0, 1), fistR*0.82, ropeR*0.72, 14, 6)

	// Crimson whipped tassel tip beneath monkey-fist knot.
	tasselEnd := knotPt.add(mblstV3(0, -fistR*1.65, 0))
	if tasselEnd.y > flangeTop+0.02 {
		ms.tassel.addCylinder(knotPt.add(mblstV3(0, -fistR*0.7, 0)), tasselEnd, ropeR*1.15, ropeR*1.75, 10)
	}
}

func mblstBuildScene(opts mblstOptions) (*scenemodel.Built, mblstReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mblstValidStyle(style) {
		return nil, mblstReport{}, fmt.Errorf("gen mesh bell: unsupported style %q", opts.Style)
	}

	rng := mblstNewRNG(opts.Seed)
	ms := mblstNewMeshes()

	switch style {
	case "bonsho":
		mblstBuildBonsho(ms, opts, rng)
	case "belfry":
		mblstBuildBelfry(ms, opts, rng)
	case "nautical":
		mblstBuildNautical(ms, opts, rng)
	}

	// Style-tuned PBR material palettes.
	bronzeColor := math3d.Vec4{X: 0.18, Y: 0.25, Z: 0.21, W: 1} // Oxidized verdigris-bronze (bonsho)
	bronzeMetal := float32(0.78)
	bronzeRough := float32(0.46)
	timberColor := math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.14, W: 1} // Hinoki temple cypress
	ropeColor := math3d.Vec4{X: 0.58, Y: 0.47, Z: 0.30, W: 1}   // Braided hemp rope

	switch style {
	case "belfry":
		bronzeColor = math3d.Vec4{X: 0.44, Y: 0.34, Z: 0.19, W: 1} // Aged cast bell bronze
		bronzeMetal = 0.86
		bronzeRough = 0.34
		timberColor = math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.10, W: 1} // Dark medieval oak
	case "nautical":
		bronzeColor = math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.28, W: 1} // Gleaming polished maritime brass
		bronzeMetal = 0.94
		bronzeRough = 0.18
		timberColor = math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.12, W: 1} // Oiled teak deck base
		ropeColor = math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.79, W: 1}   // Crisp white cotton lanyard
	}

	matDefs := []struct {
		sub *mblstSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.bronze,
			mat: scenemodel.Material{
				Name:      "bellstand_bronze",
				BaseColor: bronzeColor,
				Metallic:  bronzeMetal,
				Roughness: bronzeRough,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "bellstand_brass",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.57, Z: 0.24, W: 1},
				Metallic:  0.90,
				Roughness: 0.26,
			},
		},
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "bellstand_timber",
				BaseColor: timberColor,
				Metallic:  0.02,
				Roughness: 0.82,
			},
		},
		{
			sub: ms.stone,
			mat: scenemodel.Material{
				Name:      "bellstand_stone",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.41, Z: 0.39, W: 1},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: ms.iron,
			mat: scenemodel.Material{
				Name:      "bellstand_iron",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1},
				Metallic:  0.88,
				Roughness: 0.44,
			},
		},
		{
			sub: ms.roof,
			mat: scenemodel.Material{
				Name:      "bellstand_roof",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1},
				Metallic:  0.08,
				Roughness: 0.56,
			},
		},
		{
			sub: ms.rope,
			mat: scenemodel.Material{
				Name:      "bellstand_rope",
				BaseColor: ropeColor,
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
		{
			sub: ms.tassel,
			mat: scenemodel.Material{
				Name:      "bellstand_tassel",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.12, Z: 0.10, W: 1},
				Metallic:  0.02,
				Roughness: 0.74,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bellstand")
	if err := root.AddChild(node); err != nil {
		return nil, mblstReport{}, fmt.Errorf("gen mesh bell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bellstand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bellstand",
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

	rep := mblstReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Swing:     opts.Swing,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mblstCleanVec3(bMin),
		BoundsMax: mblstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblstWriteGLB(outPath string, opts mblstOptions) (mblstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblstReport{}, errors.New("gen mesh bell: output path is required")
	}
	built, rep, err := mblstBuildScene(opts)
	if err != nil {
		return mblstReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblstReport{}, fmt.Errorf("gen mesh bell: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblstReport{}, fmt.Errorf("gen mesh bell: mkdir: %w", err)
	}
	if err := mblstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblstReport{}, fmt.Errorf("gen mesh bell: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mblstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblstCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mblstCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mblstCleanZero(v[0]), mblstCleanZero(v[1]), mblstCleanZero(v[2])}
}

func mblstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbell-*.tmp")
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
