package meshbu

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
	mbtcDefaultStyle = "dasher"
	mbtcDefaultHoops = 4
	mbtcMinHoops     = 2
	mbtcMaxHoops     = 6
	mbtcDefaultProps = true
	mbtcDefaultSeed  = int64(1)
)

var MeshbutterchurnCommand = &clikit.Command{
	Name:    "meshbutterchurn",
	Summary: "Generate procedural farmhouse dairy butter churn GLBs (dasher, barrel, tabletop)",
	Define:  mbtcDefine,
}

type mbtcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Hoops  int
	Props  bool
	Finish string
	Seed   int64
}

type mbtcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Finish    string     `json:"finish"`
	Hoops     int        `json:"hoops"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbtcResult struct {
	clikit.Result
	mbtcReport
}

func mbtcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		hoops   int
		props   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbtcDefaultStyle, "butter churn `style`: dasher, barrel, or tabletop")
	fs.Float64Var(&width, "width", 0, "overall target width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall target depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall target height in `metres` (0 uses style default)")
	fs.IntVar(&hoops, "hoops", mbtcDefaultHoops, "number of metal barrel `hoops` (2..6) for dasher and barrel styles")
	fs.BoolVar(&props, "props", mbtcDefaultProps, "include companion dairy props (milk pail, butter dish, catch bucket, or butter board)")
	fs.StringVar(&finish, "finish", "", "wood and metal `finish`: oak, aged, cedar, or painted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbtcDefaultSeed, "deterministic PRNG `seed` for stave variation and companion prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh butterchurn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh butterchurn needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mbtcValidStyle(styleNorm) {
			return clikit.Usagef("-style must be dasher, barrel, or tabletop, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if hoops < mbtcMinHoops || hoops > mbtcMaxHoops {
			return clikit.Usagef("-hoops must be between %d and %d, got %d", mbtcMinHoops, mbtcMaxHoops, hoops)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mbtcValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be oak, aged, cedar, or painted, got %q", finish)
		}

		opts := mbtcOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Hoops:  hoops,
			Props:  props,
			Finish: finishNorm,
			Seed:   seed,
		}

		rep, err := mbtcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbtcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbutterchurn"},
			mbtcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, finish=%s, hoops=%d, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Finish, rep.Hoops, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbtcValidStyle(s string) bool {
	switch s {
	case "dasher", "barrel", "tabletop":
		return true
	default:
		return false
	}
}

func mbtcValidFinish(f string) bool {
	switch f {
	case "oak", "aged", "cedar", "painted":
		return true
	default:
		return false
	}
}

func mbtcResolveFinish(style, finish string) string {
	if finish != "" {
		return finish
	}
	switch style {
	case "barrel":
		return "aged"
	case "tabletop":
		return "painted"
	default:
		return "oak"
	}
}

// Deterministic xorshift64* PRNG.
type mbtcRNG struct {
	state uint64
}

func mbtcNewRNG(seed int64) *mbtcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	s ^= s >> 12
	s ^= s << 25
	s ^= s >> 27
	return &mbtcRNG{state: s}
}

func (r *mbtcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mbtcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbtcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mbtcVec3 struct {
	x, y, z float64
}

func mbtcAdd(a, b mbtcVec3) mbtcVec3         { return mbtcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbtcSub(a, b mbtcVec3) mbtcVec3         { return mbtcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbtcMul(a mbtcVec3, s float64) mbtcVec3 { return mbtcVec3{a.x * s, a.y * s, a.z * s} }
func mbtcDot(a, b mbtcVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }
func mbtcCross(a, b mbtcVec3) mbtcVec3 {
	return mbtcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mbtcLen(a mbtcVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mbtcNorm(a mbtcVec3) mbtcVec3 {
	l := mbtcLen(a)
	if l < 1e-12 {
		return mbtcVec3{0, 1, 0}
	}
	return mbtcVec3{a.x / l, a.y / l, a.z / l}
}

func mbtcRotY(v mbtcVec3, rad float64) mbtcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mbtcVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mbtcRotX(v mbtcVec3, rad float64) mbtcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mbtcVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mbtcRotZ(v mbtcVec3, rad float64) mbtcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mbtcVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mbtcBasisFromAxis(axis mbtcVec3) (u, v, w mbtcVec3) {
	w = mbtcNorm(axis)
	ref := mbtcVec3{0, 1, 0}
	if math.Abs(mbtcDot(w, ref)) > 0.92 {
		ref = mbtcVec3{1, 0, 0}
	}
	u = mbtcNorm(mbtcCross(ref, w))
	v = mbtcCross(w, u)
	return u, v, w
}

type mbtcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbtcSubmesh) addVert(p, n mbtcVec3, u, v float64) uint32 {
	nn := mbtcNorm(n)
	id := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mbtcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbtcSubmesh) addQuadFlat(p0, p1, p2, p3 mbtcVec3, u0, v0, u1, v1 float64) {
	n := mbtcNorm(mbtcCross(mbtcSub(p1, p0), mbtcSub(p2, p0)))
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mbtcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := mbtcVec3{cx, cy, cz}
	s.addOrientedBoxCenter(c, mbtcVec3{1, 0, 0}, mbtcVec3{0, 1, 0}, mbtcVec3{0, 0, 1}, hx, hy, hz)
}

func (s *mbtcSubmesh) addOrientedBoxCenter(center, axX, axY, axZ mbtcVec3, hx, hy, hz float64) {
	p := func(dx, dy, dz float64) mbtcVec3 {
		return mbtcAdd(center, mbtcAdd(mbtcMul(axX, dx), mbtcAdd(mbtcMul(axY, dy), mbtcMul(axZ, dz))))
	}
	v000 := p(-hx, -hy, -hz)
	v100 := p(hx, -hy, -hz)
	v110 := p(hx, hy, -hz)
	v010 := p(-hx, hy, -hz)
	v001 := p(-hx, -hy, hz)
	v101 := p(hx, -hy, hz)
	v111 := p(hx, hy, hz)
	v011 := p(-hx, hy, hz)

	// +Z front
	s.addQuadFlat(v001, v101, v111, v011, 0, 0, 1, 1)
	// -Z back
	s.addQuadFlat(v100, v000, v010, v110, 0, 0, 1, 1)
	// +X right
	s.addQuadFlat(v101, v100, v110, v111, 0, 0, 1, 1)
	// -X left
	s.addQuadFlat(v000, v001, v011, v010, 0, 0, 1, 1)
	// +Y top
	s.addQuadFlat(v011, v111, v110, v010, 0, 0, 1, 1)
	// -Y bottom
	s.addQuadFlat(v000, v100, v101, v001, 0, 0, 1, 1)
}

// addBeam adds a rectangular beam from pA to pB with cross-section width x height.
func (s *mbtcSubmesh) addBeam(pA, pB mbtcVec3, width, height float64) {
	dir := mbtcSub(pB, pA)
	length := mbtcLen(dir)
	if length < 1e-6 {
		return
	}
	u, v, w := mbtcBasisFromAxis(dir)
	center := mbtcMul(mbtcAdd(pA, pB), 0.5)
	s.addOrientedBoxCenter(center, u, v, w, width*0.5, height*0.5, length*0.5)
}

// addFrustum adds a frustum/cylinder from pA (radius rA) to pB (radius rB).
func (s *mbtcSubmesh) addFrustum(pA, pB mbtcVec3, rA, rB float64, segs int, capA, capB bool) {
	dir := mbtcSub(pB, pA)
	length := mbtcLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mbtcBasisFromAxis(dir)
	slope := (rA - rB) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mbtcAdd(mbtcMul(u, ca), mbtcMul(v, sa))
		nrm := mbtcNorm(mbtcAdd(radDir, mbtcMul(w, slope)))

		posA := mbtcAdd(pA, mbtcMul(radDir, rA))
		posB := mbtcAdd(pB, mbtcMul(radDir, rB))
		ringA[i] = s.addVert(posA, nrm, t, 0)
		ringB[i] = s.addVert(posB, nrm, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ringA[i], ringA[i+1], ringB[i+1])
		s.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	if capA && rA > 1e-6 {
		nA := mbtcMul(w, -1)
		cIdx := s.addVert(pA, nA, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbtcAdd(mbtcMul(u, ca), mbtcMul(v, sa))
			capRing[i] = s.addVert(mbtcAdd(pA, mbtcMul(radDir, rA)), nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capB && rB > 1e-6 {
		nB := w
		cIdx := s.addVert(pB, nB, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbtcAdd(mbtcMul(u, ca), mbtcMul(v, sa))
			capRing[i] = s.addVert(mbtcAdd(pB, mbtcMul(radDir, rB)), nB, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

type mbtcLathePt struct {
	r, y float64
}

// addLathe revolves a profile around a vertical axis centered at (cx, 0, cz).
func (s *mbtcSubmesh) addLathe(cx, cz float64, pts []mbtcLathePt, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	nPts := len(pts)
	rings := make([][]uint32, nPts)
	for j := 0; j < nPts; j++ {
		var dr, dy float64
		if j == 0 {
			dr = pts[1].r - pts[0].r
			dy = pts[1].y - pts[0].y
		} else if j == nPts-1 {
			dr = pts[nPts-1].r - pts[nPts-2].r
			dy = pts[nPts-1].y - pts[nPts-2].y
		} else {
			dr = pts[j+1].r - pts[j-1].r
			dy = pts[j+1].y - pts[j-1].y
		}
		// Outward normal in (r, y) plane: (dy, -dr)
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}

		vCoord := float64(j) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mbtcVec3{cx + pts[j].r*ca, pts[j].y, cz + pts[j].r*sa}
			nrm := mbtcVec3{nr * ca, ny, nr * sa}
			ring[i] = s.addVert(pos, nrm, uCoord, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			s.addTri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
			s.addTri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
		}
	}
}

// addTorus adds a torus centered at center with normal along axis.
func (s *mbtcSubmesh) addTorus(center, axis mbtcVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mbtcBasisFromAxis(axis)
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := tu * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := mbtcAdd(mbtcMul(u, cp), mbtcMul(v, sp))
		ringCenter := mbtcAdd(center, mbtcMul(rad, majorR))

		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			th := tv * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			nrm := mbtcAdd(mbtcMul(rad, ct), mbtcMul(w, st))
			pos := mbtcAdd(ringCenter, mbtcMul(nrm, minorR))
			ring[j] = s.addVert(pos, nrm, tu, tv)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			s.addTri(rings[i][j], rings[i+1][j], rings[i+1][j+1])
			s.addTri(rings[i][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// addSphere adds a UV sphere (or ellipsoid via rx, ry, rz) centered at center.
func (s *mbtcSubmesh) addEllipsoid(center mbtcVec3, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 || stacks < 3 {
		return
	}
	rings := make([][]uint32, stacks+1)
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, slices+1)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			th := u * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			dx, dy, dz := sp*ct, cp, sp*st
			pos := mbtcVec3{center.x + rx*dx, center.y + ry*dy, center.z + rz*dz}
			nrm := mbtcNorm(mbtcVec3{dx / math.Max(rx, 1e-6), dy / math.Max(ry, 1e-6), dz / math.Max(rz, 1e-6)})
			ring[i] = s.addVert(pos, nrm, u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			s.addTri(rings[j][i], rings[j+1][i+1], rings[j+1][i])
			s.addTri(rings[j][i], rings[j][i+1], rings[j+1][i+1])
		}
	}
}

// addTubePath sweeps a circular tube along a 3D polyline.
func (s *mbtcSubmesh) addTubePath(pts []mbtcVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 || radius <= 0 {
		return
	}
	n := len(pts)
	rings := make([][]uint32, n)
	var prevU, prevV, prevW mbtcVec3
	for k := 0; k < n; k++ {
		var tangent mbtcVec3
		if k == 0 {
			tangent = mbtcSub(pts[1], pts[0])
		} else if k == n-1 {
			tangent = mbtcSub(pts[n-1], pts[n-2])
		} else {
			tangent = mbtcSub(pts[k+1], pts[k-1])
		}
		w := mbtcNorm(tangent)
		var u, v mbtcVec3
		if k == 0 {
			u, v, w = mbtcBasisFromAxis(w)
		} else {
			// Parallel transport frame to avoid twist.
			proj := mbtcSub(prevU, mbtcMul(w, mbtcDot(prevU, w)))
			if mbtcLen(proj) < 1e-6 {
				u, v, w = mbtcBasisFromAxis(w)
			} else {
				u = mbtcNorm(proj)
				v = mbtcCross(w, u)
			}
		}
		prevU, prevV, prevW = u, v, w
		_ = prevV
		_ = prevW

		vCoord := float64(k) / float64(n-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mbtcAdd(mbtcMul(u, ca), mbtcMul(v, sa))
			pos := mbtcAdd(pts[k], mbtcMul(nrm, radius))
			ring[i] = s.addVert(pos, nrm, uCoord, vCoord)
		}
		rings[k] = ring
	}
	for k := 0; k < n-1; k++ {
		for i := 0; i < segs; i++ {
			s.addTri(rings[k][i], rings[k][i+1], rings[k+1][i+1])
			s.addTri(rings[k][i], rings[k+1][i+1], rings[k+1][i])
		}
	}
	if capEnds {
		s.addEllipsoid(pts[0], radius, radius, radius, segs, 4)
		s.addEllipsoid(pts[n-1], radius, radius, radius, segs, 4)
	}
}

// addGear builds a toothed gear wheel centered at center with axle along axis.
func (s *mbtcSubmesh) addGear(center, axis mbtcVec3, pitchR, thickness float64, teeth int, toothDepth float64) {
	if teeth < 6 {
		teeth = 6
	}
	u, v, w := mbtcBasisFromAxis(axis)
	innerR := pitchR - toothDepth*0.5
	outerR := pitchR + toothDepth*0.5
	halfT := thickness * 0.5

	// Core disc body.
	s.addFrustum(mbtcSub(center, mbtcMul(w, halfT)), mbtcAdd(center, mbtcMul(w, halfT)), innerR, innerR, teeth*2, true, true)
	// Raised hub boss.
	s.addFrustum(mbtcSub(center, mbtcMul(w, halfT*1.45)), mbtcAdd(center, mbtcMul(w, halfT*1.45)), innerR*0.32, innerR*0.32, 12, true, true)

	// Radial gear teeth.
	toothArc := (2.0 * math.Pi / float64(teeth)) * 0.44
	toothWidth := math.Max(0.003, pitchR*toothArc)
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbtcAdd(mbtcMul(u, ca), mbtcMul(v, sa))
		tang := mbtcAdd(mbtcMul(u, -sa), mbtcMul(v, ca))
		tc := mbtcAdd(center, mbtcMul(rad, (innerR+outerR)*0.5))
		s.addOrientedBoxCenter(tc, rad, tang, w, (outerR-innerR)*0.55, toothWidth*0.48, halfT*0.92)
	}
}

// addStaveBarrel builds a coopered wooden barrel/churn of individual beveled staves
// along an arbitrary axis from p0 to p1, with radius profile fn(t) for t in [0,1].
func (s *mbtcSubmesh) addStaveBarrel(
	p0, p1 mbtcVec3,
	numStaves int,
	thickness float64,
	radiusFn func(t float64) float64,
	rng *mbtcRNG,
) {
	dir := mbtcSub(p1, p0)
	length := mbtcLen(dir)
	if length < 1e-6 || numStaves < 6 {
		return
	}
	u, v, w := mbtcBasisFromAxis(dir)
	const ySteps = 6
	dTheta := 2.0 * math.Pi / float64(numStaves)
	gapFrac := 0.045 // subtle coopered seam between adjacent staves

	for st := 0; st < numStaves; st++ {
		ang0 := float64(st)*dTheta + dTheta*gapFrac
		ang1 := float64(st+1)*dTheta - dTheta*gapFrac
		angMid := 0.5 * (ang0 + ang1)

		// Subtle per-stave organic radial jitter.
		radJitter := 0.0
		if rng != nil {
			radJitter = rng.rangeF(-0.0018, 0.0018)
		}

		// Build outer and inner grids for this stave along ySteps.
		outerL := make([]mbtcVec3, ySteps+1)
		outerR := make([]mbtcVec3, ySteps+1)
		innerL := make([]mbtcVec3, ySteps+1)
		innerR := make([]mbtcVec3, ySteps+1)

		dirL := mbtcAdd(mbtcMul(u, math.Cos(ang0)), mbtcMul(v, math.Sin(ang0)))
		dirR := mbtcAdd(mbtcMul(u, math.Cos(ang1)), mbtcMul(v, math.Sin(ang1)))
		_ = angMid

		for k := 0; k <= ySteps; k++ {
			t := float64(k) / float64(ySteps)
			base := mbtcAdd(p0, mbtcMul(w, t*length))
			rOut := radiusFn(t) + radJitter
			rIn := math.Max(0.01, rOut-thickness)
			outerL[k] = mbtcAdd(base, mbtcMul(dirL, rOut))
			outerR[k] = mbtcAdd(base, mbtcMul(dirR, rOut))
			innerL[k] = mbtcAdd(base, mbtcMul(dirL, rIn))
			innerR[k] = mbtcAdd(base, mbtcMul(dirR, rIn))
		}

		for k := 0; k < ySteps; k++ {
			v0 := float64(k) / float64(ySteps)
			v1 := float64(k+1) / float64(ySteps)
			// Outer stave face
			s.addQuadFlat(outerL[k], outerR[k], outerR[k+1], outerL[k+1], 0, v0, 1, v1)
			// Inner stave face
			s.addQuadFlat(innerR[k], innerL[k], innerL[k+1], innerR[k+1], 0, v0, 1, v1)
			// Left seam bevel
			s.addQuadFlat(innerL[k], outerL[k], outerL[k+1], innerL[k+1], 0, v0, 0.2, v1)
			// Right seam bevel
			s.addQuadFlat(outerR[k], innerR[k], innerR[k+1], outerR[k+1], 0, v0, 0.2, v1)
		}
		// Bottom end cap of stave
		s.addQuadFlat(innerL[0], innerR[0], outerR[0], outerL[0], 0, 0, 1, 0.2)
		// Top end cap of stave
		s.addQuadFlat(outerL[ySteps], outerR[ySteps], innerR[ySteps], innerL[ySteps], 0, 0, 1, 0.2)
	}
}

// addHoopBand wraps a flat metal barrel hoop with overlapping lap-joint and domed rivets.
func (s *mbtcSubmesh) addHoopBand(
	p0, p1 mbtcVec3,
	tCenter float64,
	bandWidth, bandThick float64,
	radiusFn func(t float64) float64,
	segs int,
	rivetCount int,
	lapAngle float64,
) {
	dir := mbtcSub(p1, p0)
	length := mbtcLen(dir)
	if length < 1e-6 {
		return
	}
	u, v, w := mbtcBasisFromAxis(dir)
	dt := (bandWidth * 0.5) / length
	tA := math.Max(0, tCenter-dt)
	tB := math.Min(1, tCenter+dt)
	rA := radiusFn(tA) + bandThick
	rB := radiusFn(tB) + bandThick
	posA := mbtcAdd(p0, mbtcMul(w, tA*length))
	posB := mbtcAdd(p0, mbtcMul(w, tB*length))

	// Outer band surface.
	s.addFrustum(posA, posB, rA, rB, segs, false, false)

	// Top & bottom thin rims so the hoop has crisp thickness.
	rInA := math.Max(0.01, rA-bandThick*1.2)
	rInB := math.Max(0.01, rB-bandThick*1.2)
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		d0 := mbtcAdd(mbtcMul(u, math.Cos(a0)), mbtcMul(v, math.Sin(a0)))
		d1 := mbtcAdd(mbtcMul(u, math.Cos(a1)), mbtcMul(v, math.Sin(a1)))
		// Bottom rim
		s.addQuadFlat(
			mbtcAdd(posA, mbtcMul(d0, rInA)),
			mbtcAdd(posA, mbtcMul(d1, rInA)),
			mbtcAdd(posA, mbtcMul(d1, rA)),
			mbtcAdd(posA, mbtcMul(d0, rA)),
			0, 0, 1, 0.1,
		)
		// Top rim
		s.addQuadFlat(
			mbtcAdd(posB, mbtcMul(d0, rB)),
			mbtcAdd(posB, mbtcMul(d1, rB)),
			mbtcAdd(posB, mbtcMul(d1, rInB)),
			mbtcAdd(posB, mbtcMul(d0, rInB)),
			0, 0, 1, 0.1,
		)
	}

	// Overlapping riveted lap-joint plate.
	posMid := mbtcAdd(p0, mbtcMul(w, tCenter*length))
	rMid := 0.5*(rA+rB) + bandThick*0.45
	lapRad := mbtcAdd(mbtcMul(u, math.Cos(lapAngle)), mbtcMul(v, math.Sin(lapAngle)))
	lapTan := mbtcAdd(mbtcMul(u, -math.Sin(lapAngle)), mbtcMul(v, math.Cos(lapAngle)))
	lapCenter := mbtcAdd(posMid, mbtcMul(lapRad, rMid))
	s.addOrientedBoxCenter(lapCenter, lapRad, lapTan, w, bandThick*0.7, bandWidth*0.65, bandWidth*0.52)

	// Domed rivets around the hoop + pair on lap-joint.
	rivetR := math.Max(0.0028, bandWidth*0.16)
	for i := 0; i < rivetCount; i++ {
		ang := lapAngle + float64(i)/float64(rivetCount)*2.0*math.Pi
		rad := mbtcAdd(mbtcMul(u, math.Cos(ang)), mbtcMul(v, math.Sin(ang)))
		rc := mbtcAdd(posMid, mbtcMul(rad, rMid+bandThick*0.2))
		s.addEllipsoid(rc, rivetR, rivetR, rivetR, 6, 4)
	}
}

type mbtcSuperProfilePt struct {
	y     float64
	halfR float64
	exp   float64 // 0.32 = rounded square, 1.0 = circle
}

// addSuperEllipseLathe builds a smooth surface transitioning between a rounded-square
// jar body and a cylindrical threaded neck, with outward finite-difference normals.
func (s *mbtcSubmesh) addSuperEllipseLathe(cx, cz float64, profile []mbtcSuperProfilePt, segs int) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	eval := func(j int, ang float64) mbtcVec3 {
		p := profile[j]
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx := math.Copysign(math.Pow(math.Abs(ca), p.exp), ca)
		sz := math.Copysign(math.Pow(math.Abs(sa), p.exp), sa)
		return mbtcVec3{cx + p.halfR*sx, p.y, cz + p.halfR*sz}
	}

	nPts := len(profile)
	rings := make([][]uint32, nPts)
	const eps = 1e-3
	for j := 0; j < nPts; j++ {
		vCoord := float64(j) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			pos := eval(j, ang)
			// Tangent along +angle (dP/dAng)
			pNext := eval(j, ang+eps)
			pPrev := eval(j, ang-eps)
			tAng := mbtcSub(pNext, pPrev)

			// Tangent along +y (dP/dj)
			var tY mbtcVec3
			if j == 0 {
				tY = mbtcSub(eval(1, ang), pos)
			} else if j == nPts-1 {
				tY = mbtcSub(pos, eval(nPts-2, ang))
			} else {
				tY = mbtcSub(eval(j+1, ang), eval(j-1, ang))
			}
			// Outward normal: tY x tAng (since +ang goes from +X toward +Z, which is clockwise from +Y)
			nrm := mbtcCross(tY, tAng)
			if mbtcLen(nrm) < 1e-9 {
				nrm = mbtcVec3{math.Cos(ang), 0, math.Sin(ang)}
			}
			ring[i] = s.addVert(pos, nrm, uCoord, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			s.addTri(rings[j][i], rings[j][i+1], rings[j+1][i+1])
			s.addTri(rings[j][i], rings[j+1][i+1], rings[j+1][i])
		}
	}
}

type mbtcSubmeshes struct {
	oakStaves  *mbtcSubmesh
	woodTurned *mbtcSubmesh
	timber     *mbtcSubmesh
	brassHoops *mbtcSubmesh
	forgedIron *mbtcSubmesh
	galvanized *mbtcSubmesh
	glassJar   *mbtcSubmesh
	butter     *mbtcSubmesh
	ceramic    *mbtcSubmesh
}

func mbtcNewSubmeshes() *mbtcSubmeshes {
	return &mbtcSubmeshes{
		oakStaves:  &mbtcSubmesh{},
		woodTurned: &mbtcSubmesh{},
		timber:     &mbtcSubmesh{},
		brassHoops: &mbtcSubmesh{},
		forgedIron: &mbtcSubmesh{},
		galvanized: &mbtcSubmesh{},
		glassJar:   &mbtcSubmesh{},
		butter:     &mbtcSubmesh{},
		ceramic:    &mbtcSubmesh{},
	}
}

func (m *mbtcSubmeshes) all() []*mbtcSubmesh {
	return []*mbtcSubmesh{
		m.oakStaves,
		m.woodTurned,
		m.timber,
		m.brassHoops,
		m.forgedIron,
		m.galvanized,
		m.glassJar,
		m.butter,
		m.ceramic,
	}
}

// mbtcBuildDasher builds Style 1: Homestead Tapered Oak Dasher Butter Churn.
func mbtcBuildDasher(ms *mbtcSubmeshes, opts mbtcOptions, rng *mbtcRNG) {
	bodyH := 0.72
	baseR := 0.165
	topR := 0.114
	staveThick := 0.017

	radiusFn := func(t float64) float64 {
		// Gentle classic coopered taper with slight belly swell.
		swell := 0.008 * math.Sin(t*math.Pi)
		return baseR + (topR-baseR)*t + swell
	}

	p0 := mbtcVec3{0, 0, 0}
	p1 := mbtcVec3{0, bodyH, 0}

	// Coopered tapered oak staves.
	ms.oakStaves.addStaveBarrel(p0, p1, 18, staveThick, radiusFn, rng)

	// Recessed wooden bottom floor inside churn.
	ms.oakStaves.addFrustum(mbtcVec3{0, 0.018, 0}, mbtcVec3{0, 0.042, 0}, baseR-staveThick*0.8, baseR-staveThick*0.8, 20, true, true)

	// Riveted brass hoops bound around the tapered oak barrel.
	hoopCount := opts.Hoops
	for i := 0; i < hoopCount; i++ {
		// Distribute evenly from near bottom (0.11) to near top rim (0.89).
		t := 0.11 + float64(i)/float64(hoopCount-1)*0.78
		lapAng := rng.rangeF(-0.35, 0.35) + float64(i)*0.65
		ms.brassHoops.addHoopBand(p0, p1, t, 0.026, 0.0045, radiusFn, 28, 6, lapAng)
	}

	// Recessed splash-guard wooden lid seated in the top rim.
	lidY := bodyH - 0.012
	lidPts := []mbtcLathePt{
		{0.022, lidY - 0.014},
		{topR - staveThick*0.55, lidY - 0.014},
		{topR - staveThick*0.55, lidY + 0.006},
		{topR + 0.006, lidY + 0.008},
		{topR + 0.006, lidY + 0.022},
		{topR - 0.016, lidY + 0.026},
		{0.046, lidY + 0.014}, // sloped splash-guard dish
		{0.046, lidY + 0.042}, // raised central splash collar
		{0.036, lidY + 0.046},
		{0.022, lidY + 0.036},
		{0.022, lidY - 0.014},
	}
	ms.woodTurned.addLathe(0, 0, lidPts, 24)

	// Internal perforated wooden cross-paddle dasher head near bottom of churn.
	dasherHeadY := 0.14
	ms.woodTurned.addBox(0, dasherHeadY, 0, 0.19, 0.016, 0.046)
	ms.woodTurned.addBox(0, dasherHeadY, 0, 0.046, 0.016, 0.19)
	ms.woodTurned.addFrustum(mbtcVec3{0, dasherHeadY - 0.012, 0}, mbtcVec3{0, dasherHeadY + 0.018, 0}, 0.028, 0.024, 14, true, true)

	// Long protruding turned oak dasher plunger staff (up to ~1.25m).
	staffTop := 1.25
	staffPts := []mbtcLathePt{
		{0.015, dasherHeadY},
		{0.016, bodyH + 0.06},
		{0.019, bodyH + 0.16},
		{0.016, bodyH + 0.24},
		{0.022, bodyH + 0.34}, // decorative turned swell
		{0.017, bodyH + 0.42},
		{0.023, staffTop - 0.055},
		{0.025, staffTop - 0.025}, // finial knob
		{0.018, staffTop - 0.006},
		{0.002, staffTop},
	}
	ms.woodTurned.addLathe(0, 0, staffPts, 18)

	// Companion dairy props: galvanized milk pail + stoneware butter pat dish.
	if opts.Props {
		// Milk pail on the right-front side.
		pailX := 0.34 + rng.rangeF(-0.02, 0.025)
		pailZ := 0.07 + rng.rangeF(-0.025, 0.025)
		mbtcAddMilkPail(ms, pailX, 0, pailZ, 0.26, 0.095, 0.125, rng.rangeF(-0.4, 0.4))

		// Stoneware butter pat dish on the left-front side.
		dishX := -0.26 + rng.rangeF(-0.02, 0.02)
		dishZ := 0.14 + rng.rangeF(-0.02, 0.02)
		mbtcAddButterDish(ms, dishX, 0, dishZ, rng.rangeF(0, math.Pi*2))
	}
}

// mbtcAddMilkPail adds a galvanized milk pail with rolled lip, iron ear lugs, arched bail handle, and milk inside.
func mbtcAddMilkPail(ms *mbtcSubmeshes, cx, y0, cz, h, rBot, rTop, yaw float64) {
	// Outer + inner shell via lathe.
	wall := 0.005
	pts := []mbtcLathePt{
		{0.002, y0},
		{rBot, y0},
		{rBot + 0.004, y0 + 0.012},
		{rTop, y0 + h - 0.010},
		{rTop + 0.007, y0 + h - 0.003}, // rolled lip
		{rTop + 0.003, y0 + h + 0.004},
		{rTop - wall, y0 + h},
		{rBot - wall, y0 + 0.014},
		{0.002, y0 + 0.014},
	}
	ms.galvanized.addLathe(cx, cz, pts, 22)

	// Creamy milk surface inside pail.
	milkY := y0 + h*0.76
	milkR := rBot + (rTop-rBot)*0.76 - wall*1.2
	ms.butter.addFrustum(mbtcVec3{cx, milkY - 0.006, cz}, mbtcVec3{cx, milkY, cz}, milkR, milkR, 18, false, true)

	// Two forged-iron ear lugs on opposite sides of the rim.
	lugY := y0 + h - 0.015
	for _, sign := range []float64{-1, 1} {
		dir := mbtcRotY(mbtcVec3{sign, 0, 0}, yaw)
		lugPos := mbtcAdd(mbtcVec3{cx, lugY, cz}, mbtcMul(dir, rTop+0.006))
		ms.forgedIron.addEllipsoid(lugPos, 0.009, 0.015, 0.007, 8, 5)
	}

	// Arched forged-iron bail wire resting tilted forward + turned wooden grip.
	const arcPts = 14
	bail := make([]mbtcVec3, arcPts)
	tilt := 0.55 // tilted gracefully over one side
	archR := rTop + 0.012
	for i := 0; i < arcPts; i++ {
		ang := float64(i) / float64(arcPts-1) * math.Pi
		local := mbtcVec3{
			math.Cos(ang) * archR,
			math.Sin(ang) * archR * 0.92,
			0,
		}
		local = mbtcRotX(local, tilt)
		local = mbtcRotY(local, yaw)
		bail[i] = mbtcAdd(mbtcVec3{cx, lugY, cz}, local)
	}
	ms.forgedIron.addTubePath(bail, 0.0035, 8, true)

	// Turned wooden bail handle grip at apex of arc.
	apexA := bail[arcPts/2-2]
	apexB := bail[arcPts/2+1]
	ms.woodTurned.addFrustum(apexA, apexB, 0.011, 0.011, 10, true, true)
}

// mbtcAddButterDish adds a glazed stoneware plate holding a sculpted butter pat and wooden butter knife.
func mbtcAddButterDish(ms *mbtcSubmeshes, cx, y0, cz, yaw float64) {
	platePts := []mbtcLathePt{
		{0.002, y0},
		{0.072, y0},
		{0.088, y0 + 0.010},
		{0.106, y0 + 0.024},
		{0.102, y0 + 0.028},
		{0.074, y0 + 0.014},
		{0.002, y0 + 0.012},
	}
	ms.ceramic.addLathe(cx, cz, platePts, 22)

	// Sculpted mound of pale-yellow churned butter with grooved pat contours.
	ms.butter.addEllipsoid(mbtcVec3{cx, y0 + 0.030, cz}, 0.056, 0.024, 0.044, 14, 8)
	// Decorative butter pat block on top.
	axX := mbtcRotY(mbtcVec3{1, 0, 0}, yaw)
	axZ := mbtcRotY(mbtcVec3{0, 0, 1}, yaw)
	ms.butter.addOrientedBoxCenter(mbtcVec3{cx, y0 + 0.046, cz}, axX, mbtcVec3{0, 1, 0}, axZ, 0.036, 0.012, 0.022)

	// Small carved wooden butter paddle/knife resting on the dish rim.
	kStart := mbtcAdd(mbtcVec3{cx, y0 + 0.034, cz}, mbtcMul(axX, -0.105))
	kEnd := mbtcAdd(mbtcVec3{cx, y0 + 0.048, cz}, mbtcMul(axX, 0.085))
	ms.woodTurned.addBeam(kStart, kEnd, 0.016, 0.005)
}

// mbtcBuildBarrel builds Style 2: Victorian Hand-Crank Rotating Oak-Barrel Dairy Churn.
func mbtcBuildBarrel(ms *mbtcSubmeshes, opts mbtcOptions, rng *mbtcRNG) {
	// Braced timber A-frame trestle dimensions.
	axleY := 0.68
	frameHalfW := 0.31 // X distance to each A-frame leg pair
	footHalfD := 0.28  // Z half-spread at ground
	topHalfD := 0.055  // Z half-spread at top bearing block
	legThick := 0.046

	// Build left (-X) and right (+X) splayed timber A-frames.
	for _, side := range []float64{-1, 1} {
		x := side * frameHalfW
		// Front and back angled A-frame legs.
		ms.timber.addBeam(mbtcVec3{x, 0, -footHalfD}, mbtcVec3{x, axleY - 0.02, -topHalfD}, legThick, legThick)
		ms.timber.addBeam(mbtcVec3{x, 0, footHalfD}, mbtcVec3{x, axleY - 0.02, topHalfD}, legThick, legThick)

		// Top notched bearing cap block.
		ms.timber.addBox(x, axleY-0.02, 0, legThick*1.25, 0.055, topHalfD*2.8)

		// Horizontal lower foot shoe & mid cross-tie on each A-frame.
		ms.timber.addBox(x, 0.024, 0, legThick*1.15, 0.048, footHalfD*2.15)
		ms.timber.addBox(x, 0.24, 0, legThick*0.92, 0.040, footHalfD*1.52)

		// Cast-iron pillow-block journal bearing bolted atop the A-frame peak.
		ms.forgedIron.addBox(x, axleY+0.014, 0, 0.044, 0.022, 0.11)
		ms.forgedIron.addFrustum(mbtcVec3{x - 0.024, axleY + 0.032, 0}, mbtcVec3{x + 0.024, axleY + 0.032, 0}, 0.032, 0.032, 14, true, true)
		// Bearing anchor bolts.
		for _, bz := range []float64{-0.04, 0.04} {
			ms.forgedIron.addFrustum(mbtcVec3{x, axleY + 0.02, bz}, mbtcVec3{x, axleY + 0.034, bz}, 0.007, 0.007, 8, false, true)
		}
	}

	// Longitudinal trestle stretcher rails connecting left and right A-frames.
	ms.timber.addBox(0, 0.14, -footHalfD*0.72, frameHalfW*2.0+legThick, 0.044, 0.042)
	ms.timber.addBox(0, 0.14, footHalfD*0.72, frameHalfW*2.0+legThick, 0.044, 0.042)
	// Center catch-bucket shelf planks spanning between stretchers.
	ms.timber.addBox(0, 0.168, -0.055, frameHalfW*1.88, 0.022, 0.095)
	ms.timber.addBox(0, 0.168, 0.055, frameHalfW*1.88, 0.022, 0.095)

	// Diagonal knee braces from stretchers up to A-frame legs.
	for _, side := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			ms.timber.addBeam(
				mbtcVec3{side * (frameHalfW - 0.13), 0.15, zSign * footHalfD * 0.72},
				mbtcVec3{side * frameHalfW, 0.36, zSign * footHalfD * 0.50},
				0.030, 0.030,
			)
		}
	}

	// Suspended rotating coopered oak barrel centered at (0, axleY+0.032, 0).
	barrelCenterY := axleY + 0.032
	barrelHalfL := 0.245
	barrelEndR := 0.175
	barrelBilgeR := 0.228
	staveThick := 0.018

	barrelRadiusFn := func(t float64) float64 {
		// Smooth coopered bilge curve peaking at t=0.5.
		s := math.Sin(t * math.Pi)
		return barrelEndR + (barrelBilgeR-barrelEndR)*math.Pow(s, 0.78)
	}

	bP0 := mbtcVec3{-barrelHalfL, barrelCenterY, 0}
	bP1 := mbtcVec3{barrelHalfL, barrelCenterY, 0}
	ms.oakStaves.addStaveBarrel(bP0, bP1, 20, staveThick, barrelRadiusFn, rng)

	// Recessed circular wooden chime heads at both barrel ends.
	ms.oakStaves.addFrustum(mbtcVec3{-barrelHalfL + 0.018, barrelCenterY, 0}, mbtcVec3{-barrelHalfL + 0.042, barrelCenterY, 0}, barrelEndR-staveThick*0.7, barrelEndR-staveThick*0.7, 22, true, true)
	ms.oakStaves.addFrustum(mbtcVec3{barrelHalfL - 0.042, barrelCenterY, 0}, mbtcVec3{barrelHalfL - 0.018, barrelCenterY, 0}, barrelEndR-staveThick*0.7, barrelEndR-staveThick*0.7, 22, true, true)

	// Riveted forged-iron barrel hoops symmetrically placed across the bilge.
	hoopCount := opts.Hoops
	for i := 0; i < hoopCount; i++ {
		t := 0.08 + float64(i)/float64(hoopCount-1)*0.84
		lapAng := rng.rangeF(-0.3, 0.3) + float64(i)*0.7
		ms.forgedIron.addHoopBand(bP0, bP1, t, 0.025, 0.0045, barrelRadiusFn, 30, 6, lapAng)
	}

	// Clamped wooden bung hatch lid on top of the barrel.
	lidTopY := barrelCenterY + barrelBilgeR
	// Raised rim collar & rectangular oak bung hatch.
	ms.woodTurned.addBox(0, lidTopY+0.008, 0, 0.145, 0.022, 0.125)
	ms.woodTurned.addBox(0, lidTopY+0.024, 0, 0.128, 0.018, 0.108)
	// Forged-iron clamp yoke bar bridging across the lid.
	ms.forgedIron.addBox(0, lidTopY+0.056, 0, 0.195, 0.014, 0.022)
	ms.forgedIron.addBox(-0.088, lidTopY+0.024, 0, 0.014, 0.068, 0.022)
	ms.forgedIron.addBox(0.088, lidTopY+0.024, 0, 0.014, 0.068, 0.022)
	// Threaded central T-handle clamping screw.
	ms.forgedIron.addFrustum(mbtcVec3{0, lidTopY + 0.032, 0}, mbtcVec3{0, lidTopY + 0.095, 0}, 0.008, 0.008, 10, true, true)
	ms.forgedIron.addFrustum(mbtcVec3{-0.042, lidTopY + 0.095, 0}, mbtcVec3{0.042, lidTopY + 0.095, 0}, 0.007, 0.007, 10, true, true)

	// Wooden drain plug / spigot on the bottom belly of the barrel.
	ms.woodTurned.addFrustum(
		mbtcVec3{0, barrelCenterY - barrelBilgeR + 0.01, 0},
		mbtcVec3{0, barrelCenterY - barrelBilgeR - 0.032, 0},
		0.018, 0.012, 12, true, true,
	)

	// Central forged-iron axle spindle + bolted trunnion flange plates on both barrel heads.
	ms.forgedIron.addFrustum(mbtcVec3{-frameHalfW - 0.045, barrelCenterY, 0}, mbtcVec3{frameHalfW + 0.075, barrelCenterY, 0}, 0.015, 0.015, 14, true, true)
	for _, side := range []float64{-1, 1} {
		fx := side * (barrelHalfL - 0.014)
		ms.forgedIron.addFrustum(mbtcVec3{fx - side*0.008, barrelCenterY, 0}, mbtcVec3{fx + side*0.008, barrelCenterY, 0}, 0.062, 0.062, 16, true, true)
		for b := 0; b < 4; b++ {
			ang := float64(b)*math.Pi*0.5 + math.Pi*0.25
			ms.brassHoops.addEllipsoid(mbtcVec3{fx + side*0.010, barrelCenterY + 0.044*math.Cos(ang), 0.044 * math.Sin(ang)}, 0.006, 0.006, 0.006, 6, 4)
		}
	}

	// Cast-iron hand crank arm + flywheel counterweight + turned oak crank grip on right (+X) side.
	crankX := frameHalfW + 0.070
	crankAngle := rng.rangeF(0.35, 1.05)
	crankR := 0.195
	gripY := barrelCenterY + crankR*math.Sin(crankAngle)
	gripZ := crankR * math.Cos(crankAngle)

	// Small cast-iron flywheel ring & spokes on crank hub for Victorian silhouette.
	ms.forgedIron.addTorus(mbtcVec3{crankX - 0.016, barrelCenterY, 0}, mbtcVec3{1, 0, 0}, 0.115, 0.011, 24, 10)
	for sp := 0; sp < 4; sp++ {
		ang := float64(sp)*math.Pi*0.5 + crankAngle
		ms.forgedIron.addBeam(
			mbtcVec3{crankX - 0.016, barrelCenterY, 0},
			mbtcVec3{crankX - 0.016, barrelCenterY + 0.112*math.Sin(ang), 0.112 * math.Cos(ang)},
			0.012, 0.014,
		)
	}
	// Heavy S-curved crank arm.
	ms.forgedIron.addBeam(
		mbtcVec3{crankX, barrelCenterY, 0},
		mbtcVec3{crankX + 0.014, gripY, gripZ},
		0.018, 0.026,
	)
	// Turned oak hand-crank grip extending outward along +X.
	ms.forgedIron.addFrustum(mbtcVec3{crankX + 0.010, gripY, gripZ}, mbtcVec3{crankX + 0.115, gripY, gripZ}, 0.007, 0.007, 10, true, true)
	ms.woodTurned.addFrustum(mbtcVec3{crankX + 0.022, gripY, gripZ}, mbtcVec3{crankX + 0.110, gripY, gripZ}, 0.016, 0.019, 14, true, true)
	ms.woodTurned.addEllipsoid(mbtcVec3{crankX + 0.112, gripY, gripZ}, 0.014, 0.019, 0.019, 10, 6)

	// Catch bucket underneath on the trestle shelf.
	if opts.Props {
		bx := rng.rangeF(-0.025, 0.025)
		bz := rng.rangeF(-0.02, 0.02)
		mbtcAddMilkPail(ms, bx, 0.179, bz, 0.21, 0.095, 0.122, rng.rangeF(-0.5, 0.5))
	}
}

// mbtcBuildTabletop builds Style 3: Farmhouse Square Glass Dazey-Style Jar Butter Churn.
func mbtcBuildTabletop(ms *mbtcSubmeshes, opts mbtcOptions, rng *mbtcRNG) {
	// Square-shouldered translucent glass jar profile (rounded square transitioning to circular neck).
	jarPts := []mbtcSuperProfilePt{
		{0.000, 0.005, 1.00},
		{0.000, 0.088, 0.32}, // flat thick base
		{0.016, 0.096, 0.30}, // chamfered base heel
		{0.195, 0.098, 0.30}, // vertical square jar walls
		{0.228, 0.092, 0.38}, // rounded shoulder
		{0.252, 0.068, 0.72}, // neck taper
		{0.268, 0.056, 1.00}, // cylindrical glass neck
		{0.292, 0.056, 1.00}, // top neck rim
	}
	ms.glassJar.addSuperEllipseLathe(0, 0, jarPts, 36)

	// Thick glass bottom slab accent.
	ms.glassJar.addFrustum(mbtcVec3{0, 0.004, 0}, mbtcVec3{0, 0.015, 0}, 0.080, 0.080, 16, true, true)

	// Creamy pale-yellow churned butter contents visible inside the lower third of the glass jar.
	butterPts := []mbtcSuperProfilePt{
		{0.016, 0.004, 1.00},
		{0.016, 0.082, 0.34},
		{0.096, 0.084, 0.34},
		{0.110, 0.076, 0.45},
		{0.118, 0.048, 0.80},
		{0.122, 0.004, 1.00},
	}
	ms.butter.addSuperEllipseLathe(0, 0, butterPts, 28)
	// Organic whipped butter ripples on top surface inside jar.
	for k := 0; k < 5; k++ {
		ang := float64(k)/5.0*2.0*math.Pi + rng.rangeF(-0.2, 0.2)
		r := rng.rangeF(0.025, 0.052)
		ms.butter.addEllipsoid(mbtcVec3{r * math.Cos(ang), 0.114, r * math.Sin(ang)}, 0.024, 0.014, 0.020, 10, 6)
	}

	// Internal wooden vertical dasher shaft + 4 wooden paddle blades visible through the glass.
	ms.woodTurned.addFrustum(mbtcVec3{0, 0.026, 0}, mbtcVec3{0, 0.320, 0}, 0.010, 0.010, 12, true, true)
	paddleYaw := rng.rangeF(0, math.Pi*0.5)
	for i := 0; i < 4; i++ {
		ang := paddleYaw + float64(i)*math.Pi*0.5
		rad := mbtcVec3{math.Cos(ang), 0, math.Sin(ang)}
		tan := mbtcVec3{-math.Sin(ang), 0, math.Cos(ang)}
		// Outer vertical paddle blade.
		pCenter := mbtcAdd(mbtcVec3{0, 0.125, 0}, mbtcMul(rad, 0.048))
		ms.woodTurned.addOrientedBoxCenter(pCenter, rad, mbtcVec3{0, 1, 0}, tan, 0.022, 0.068, 0.006)
		// Horizontal cross-arms joining blade to central shaft.
		for _, ay := range []float64{0.075, 0.175} {
			ms.woodTurned.addBeam(mbtcVec3{0, ay, 0}, mbtcAdd(mbtcVec3{0, ay, 0}, mbtcMul(rad, 0.052)), 0.010, 0.010)
		}
	}

	// Threaded tin/pewter screw-on collar lid with knurled ribs.
	lidBaseY := 0.270
	lidTopY := 0.305
	ms.galvanized.addFrustum(mbtcVec3{0, lidBaseY, 0}, mbtcVec3{0, lidTopY, 0}, 0.064, 0.062, 26, true, true)
	// Knurled grip ribs around collar.
	for i := 0; i < 18; i++ {
		ang := float64(i) / 18.0 * 2.0 * math.Pi
		ms.galvanized.addFrustum(
			mbtcVec3{0.064 * math.Cos(ang), lidBaseY + 0.004, 0.064 * math.Sin(ang)},
			mbtcVec3{0.062 * math.Cos(ang), lidTopY - 0.004, 0.062 * math.Sin(ang)},
			0.0032, 0.0032, 6, false, false,
		)
	}

	// Arched cast-iron gear bridge/yoke mounted atop the screw collar lid.
	bridgeTopY := 0.425
	ms.forgedIron.addBox(0, lidTopY+0.006, 0, 0.105, 0.012, 0.036)
	// Left & right arched yoke pillars.
	ms.forgedIron.addBeam(mbtcVec3{-0.044, lidTopY + 0.008, 0}, mbtcVec3{-0.034, bridgeTopY, 0}, 0.014, 0.020)
	ms.forgedIron.addBeam(mbtcVec3{0.044, lidTopY + 0.008, 0}, mbtcVec3{0.034, bridgeTopY, 0}, 0.014, 0.020)
	// Top arch crossbar & vertical shaft guide bushing.
	ms.forgedIron.addBox(0, bridgeTopY, 0, 0.082, 0.016, 0.024)
	ms.forgedIron.addFrustum(mbtcVec3{0, lidTopY, 0}, mbtcVec3{0, bridgeTopY + 0.018, 0}, 0.008, 0.008, 12, true, true)

	// Meshing cast-iron bevel gears inside the yoke.
	// Smaller horizontal pinion gear on the vertical paddle shaft.
	ms.forgedIron.addGear(mbtcVec3{0, lidTopY + 0.036, 0}, mbtcVec3{0, 1, 0}, 0.026, 0.012, 12, 0.007)
	// Larger vertical crown gear on the horizontal crank axle.
	crankAxisY := lidTopY + 0.072
	ms.forgedIron.addGear(mbtcVec3{0.016, crankAxisY, 0}, mbtcVec3{1, 0, 0}, 0.040, 0.012, 18, 0.008)

	// Horizontal crank shaft & curved cast-iron crank arm + wooden grip knob.
	ms.forgedIron.addFrustum(mbtcVec3{-0.048, crankAxisY, 0}, mbtcVec3{0.072, crankAxisY, 0}, 0.007, 0.007, 10, true, true)
	crankAng := rng.rangeF(0.45, 1.15)
	armLen := 0.095
	knobY := crankAxisY + armLen*math.Sin(crankAng)
	knobZ := armLen * math.Cos(crankAng)
	ms.forgedIron.addBeam(mbtcVec3{0.068, crankAxisY, 0}, mbtcVec3{0.078, knobY, knobZ}, 0.011, 0.015)
	// Turned wooden crank handle knob.
	ms.forgedIron.addFrustum(mbtcVec3{0.076, knobY, knobZ}, mbtcVec3{0.132, knobY, knobZ}, 0.0045, 0.0045, 8, true, true)
	ms.woodTurned.addFrustum(mbtcVec3{0.084, knobY, knobZ}, mbtcVec3{0.128, knobY, knobZ}, 0.012, 0.015, 12, true, true)
	ms.woodTurned.addEllipsoid(mbtcVec3{0.130, knobY, knobZ}, 0.011, 0.015, 0.015, 10, 6)

	// Companion tabletop props: wooden butter board with molded butter block & wooden working paddle.
	if opts.Props {
		bx := -0.20 + rng.rangeF(-0.015, 0.015)
		bz := 0.03 + rng.rangeF(-0.018, 0.018)
		byaw := rng.rangeF(-0.25, 0.25)
		axX := mbtcRotY(mbtcVec3{1, 0, 0}, byaw)
		axZ := mbtcRotY(mbtcVec3{0, 0, 1}, byaw)

		// Chamfered wooden butter board.
		ms.timber.addOrientedBoxCenter(mbtcVec3{bx, 0.009, bz}, axX, mbtcVec3{0, 1, 0}, axZ, 0.072, 0.009, 0.055)
		// Molded rectangular pat of fresh creamy yellow butter.
		ms.butter.addOrientedBoxCenter(mbtcVec3{bx - 0.012, 0.034, bz}, axX, mbtcVec3{0, 1, 0}, axZ, 0.042, 0.016, 0.026)
		// Small carved wooden butter working paddle resting beside the pat.
		pStart := mbtcAdd(mbtcVec3{bx, 0.024, bz}, mbtcAdd(mbtcMul(axX, 0.035), mbtcMul(axZ, -0.045)))
		pEnd := mbtcAdd(mbtcVec3{bx, 0.028, bz}, mbtcAdd(mbtcMul(axX, 0.048), mbtcMul(axZ, 0.055)))
		ms.woodTurned.addBeam(pStart, pEnd, 0.022, 0.006)
	}
}

func mbtcHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(r) / 255.0,
		Y: float32(g) / 255.0,
		Z: float32(b) / 255.0,
		W: 1.0,
	}
}

type mbtcPalette struct {
	oakStaves  math3d.Vec4
	woodTurned math3d.Vec4
	timber     math3d.Vec4
	brassHoops math3d.Vec4
	forgedIron math3d.Vec4
	galvanized math3d.Vec4
	glassJar   math3d.Vec4
	butter     math3d.Vec4
	ceramic    math3d.Vec4
}

func mbtcPaletteForFinish(finish string) mbtcPalette {
	pal := mbtcPalette{
		oakStaves:  mbtcHexColor(0x9c, 0x6b, 0x3b), // warm honey oak
		woodTurned: mbtcHexColor(0xb8, 0x8a, 0x54), // lighter turned maple/oak
		timber:     mbtcHexColor(0x6e, 0x48, 0x28), // dark structural oak
		brassHoops: mbtcHexColor(0xc4, 0x9a, 0x45), // burnished brass
		forgedIron: mbtcHexColor(0x36, 0x38, 0x3c), // forged charcoal iron
		galvanized: mbtcHexColor(0xa8, 0xb0, 0xb6), // galvanized tin/zinc
		glassJar:   math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.87, W: 0.34},
		butter:     mbtcHexColor(0xf6, 0xe4, 0x9c), // creamy pale-yellow butter
		ceramic:    mbtcHexColor(0xe4, 0xdd, 0xce), // glazed cream stoneware
	}
	switch finish {
	case "aged":
		pal.oakStaves = mbtcHexColor(0x73, 0x52, 0x34)
		pal.woodTurned = mbtcHexColor(0x8e, 0x6b, 0x46)
		pal.timber = mbtcHexColor(0x52, 0x39, 0x24)
		pal.brassHoops = mbtcHexColor(0x9a, 0x7b, 0x3c)
		pal.forgedIron = mbtcHexColor(0x2d, 0x2a, 0x28)
	case "cedar":
		pal.oakStaves = mbtcHexColor(0xa8, 0x58, 0x38)
		pal.woodTurned = mbtcHexColor(0xc2, 0x78, 0x50)
		pal.timber = mbtcHexColor(0x7d, 0x3f, 0x26)
		pal.brassHoops = mbtcHexColor(0xcf, 0xa2, 0x4a)
	case "painted":
		// Farmhouse cottage cream/red accent finish (classic Dazey red handle & painted frame).
		pal.oakStaves = mbtcHexColor(0x8b, 0x9e, 0x92)  // sage farmhouse paint
		pal.woodTurned = mbtcHexColor(0xb8, 0x3e, 0x32) // classic vintage red crank grip / trim
		pal.timber = mbtcHexColor(0x8c, 0x68, 0x45)
		pal.forgedIron = mbtcHexColor(0x28, 0x2b, 0x30)
	}
	return pal
}

func mbtcComputeBounds(subs []*mbtcSubmesh) (bMin, bMax [3]float64) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, s := range subs {
		for _, v := range s.positions {
			hasVerts = true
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
	if !hasVerts {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mbtcNormalizeAndScale(subs []*mbtcSubmesh, targetW, targetD, targetH float64) {
	bMin, bMax := mbtcComputeBounds(subs)
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 {
		sx = targetW / curW
	}
	if targetH > 0 {
		sy = targetH / curH
	}
	if targetD > 0 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nn := mbtcNorm(mbtcVec3{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
			s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

func mbtcBuild(opts mbtcOptions) (*scenemodel.Built, mbtcReport, error) {
	if !mbtcValidStyle(opts.Style) {
		return nil, mbtcReport{}, fmt.Errorf("gen mesh butterchurn: unknown style %q", opts.Style)
	}
	if opts.Hoops < mbtcMinHoops || opts.Hoops > mbtcMaxHoops {
		return nil, mbtcReport{}, fmt.Errorf("gen mesh butterchurn: hoops must be in [%d, %d], got %d", mbtcMinHoops, mbtcMaxHoops, opts.Hoops)
	}

	finish := mbtcResolveFinish(opts.Style, opts.Finish)
	rng := mbtcNewRNG(opts.Seed)
	ms := mbtcNewSubmeshes()

	switch opts.Style {
	case "dasher":
		mbtcBuildDasher(ms, opts, rng)
	case "barrel":
		mbtcBuildBarrel(ms, opts, rng)
	case "tabletop":
		mbtcBuildTabletop(ms, opts, rng)
	}

	allSubs := ms.all()
	mbtcNormalizeAndScale(allSubs, opts.Width, opts.Depth, opts.Height)

	pal := mbtcPaletteForFinish(finish)
	type matEntry struct {
		sub *mbtcSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: ms.oakStaves,
			mat: scenemodel.Material{
				Name:      "churn_oak_staves",
				BaseColor: pal.oakStaves,
				Metallic:  0.0,
				Roughness: 0.76,
			},
		},
		{
			sub: ms.woodTurned,
			mat: scenemodel.Material{
				Name:      "churn_wood_turned",
				BaseColor: pal.woodTurned,
				Metallic:  0.0,
				Roughness: 0.56,
			},
		},
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "churn_timber_frame",
				BaseColor: pal.timber,
				Metallic:  0.0,
				Roughness: 0.82,
			},
		},
		{
			sub: ms.brassHoops,
			mat: scenemodel.Material{
				Name:      "churn_brass_hoops",
				BaseColor: pal.brassHoops,
				Metallic:  0.86,
				Roughness: 0.34,
			},
		},
		{
			sub: ms.forgedIron,
			mat: scenemodel.Material{
				Name:      "churn_forged_iron",
				BaseColor: pal.forgedIron,
				Metallic:  0.84,
				Roughness: 0.46,
			},
		},
		{
			sub: ms.galvanized,
			mat: scenemodel.Material{
				Name:      "churn_galvanized_metal",
				BaseColor: pal.galvanized,
				Metallic:  0.78,
				Roughness: 0.36,
			},
		},
		{
			sub: ms.glassJar,
			mat: scenemodel.Material{
				Name:        "churn_glass_jar",
				BaseColor:   pal.glassJar,
				Metallic:    0.05,
				Roughness:   0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.butter,
			mat: scenemodel.Material{
				Name:      "churn_butter_cream",
				BaseColor: pal.butter,
				Metallic:  0.0,
				Roughness: 0.38,
			},
		},
		{
			sub: ms.ceramic,
			mat: scenemodel.Material{
				Name:      "churn_ceramic_dish",
				BaseColor: pal.ceramic,
				Metallic:  0.02,
				Roughness: 0.26,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("butterchurn")
	if err := root.AddChild(node); err != nil {
		return nil, mbtcReport{}, fmt.Errorf("gen mesh butterchurn: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"butterchurn": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "butterchurn",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mbtcComputeBounds(allSubs)

	rep := mbtcReport{
		Style:     opts.Style,
		Finish:    finish,
		Hoops:     opts.Hoops,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbtcCleanVec3(bMin),
		BoundsMax: mbtcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbtcWriteGLB(outPath string, opts mbtcOptions) (mbtcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbtcReport{}, errors.New("gen mesh butterchurn: output path is required")
	}

	built, rep, err := mbtcBuild(opts)
	if err != nil {
		return mbtcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbtcReport{}, fmt.Errorf("gen mesh butterchurn: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbtcReport{}, fmt.Errorf("gen mesh butterchurn: mkdir: %w", err)
	}
	if err := mbtcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbtcReport{}, fmt.Errorf("gen mesh butterchurn: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbtcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbtcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbtcCleanZero(v[0]), mbtcCleanZero(v[1]), mbtcCleanZero(v[2])}
}

func mbtcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbutterchurn-*.tmp")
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
