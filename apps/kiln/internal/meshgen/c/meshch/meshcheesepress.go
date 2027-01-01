package meshch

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mchpDefaultStyle = "screw"
	mchpDefaultSeed  = int64(1)
	mchpMinWidth     = 0.25
	mchpMaxWidth     = 4.0
	mchpMinDepth     = 0.20
	mchpMaxDepth     = 3.0
	mchpMinHeight    = 0.30
	mchpMaxHeight    = 3.5
)

var MeshcheesepressCommand = &clikit.Command{
	Name:    "meshcheesepress",
	Summary: "Generate procedural farmhouse cheese press and aging cheese-wheel rack GLBs (screw, lever, rack)",
	Define:  mchpDefine,
}

type mchpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type mchpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchpResult struct {
	clikit.Result
	mchpReport
}

func mchpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mchpDefaultStyle, "cheese press `style`: screw, lever, or rack")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0.25..4.0; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0.20..3.0; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0.30..3.5; 0 uses style default)")
	fs.Int64Var(&seed, "seed", mchpDefaultSeed, "deterministic PRNG `seed` for subtle wheel and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cheesepress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cheesepress needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mchpValidStyle(styleNorm) {
			return clikit.Usagef("-style must be screw, lever, or rack, got %q", style)
		}

		if err := mchpValidateDim("width", width, mchpMinWidth, mchpMaxWidth); err != nil {
			return err
		}
		if err := mchpValidateDim("depth", depth, mchpMinDepth, mchpMaxDepth); err != nil {
			return err
		}
		if err := mchpValidateDim("height", height, mchpMinHeight, mchpMaxHeight); err != nil {
			return err
		}

		opts := mchpOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := mchpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcheesepress"},
			mchpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mchpValidStyle(style string) bool {
	switch style {
	case "screw", "lever", "rack":
		return true
	default:
		return false
	}
}

func mchpValidateDim(name string, val, lo, hi float64) error {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, val)
	}
	if val != 0 && (val < lo || val > hi) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, lo, hi, val)
	}
	return nil
}

func mchpDefaultDims(style string) (float64, float64, float64) {
	switch style {
	case "lever":
		return 1.28, 0.62, 1.16
	case "rack":
		return 1.36, 0.50, 1.74
	default: // screw
		return 0.72, 0.48, 0.86
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mchpRNG struct {
	state uint64
}

func mchpNewRNG(seed int64) *mchpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchpRNG{state: s}
}

func (r *mchpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mchpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// 3D Vector Math
// -----------------------------------------------------------------------------

type mchpVec3 struct {
	x, y, z float64
}

func mchpAdd(a, b mchpVec3) mchpVec3           { return mchpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mchpSub(a, b mchpVec3) mchpVec3           { return mchpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mchpScale(a mchpVec3, s float64) mchpVec3 { return mchpVec3{a.x * s, a.y * s, a.z * s} }
func mchpDot(a, b mchpVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mchpCross(a, b mchpVec3) mchpVec3 {
	return mchpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mchpLen(a mchpVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mchpNorm(a mchpVec3) mchpVec3 {
	l := mchpLen(a)
	if l <= 1e-12 {
		return mchpVec3{0, 1, 0}
	}
	return mchpVec3{a.x / l, a.y / l, a.z / l}
}

func mchpRotX(v mchpVec3, rad float64) mchpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mchpVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mchpRotY(v mchpVec3, rad float64) mchpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mchpVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mchpRotZ(v mchpVec3, rad float64) mchpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mchpVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mchpRotEuler(v mchpVec3, rx, ry, rz float64) mchpVec3 {
	return mchpRotY(mchpRotX(mchpRotZ(v, rz), rx), ry)
}

func mchpBasisFromAxis(axis mchpVec3) (mchpVec3, mchpVec3, mchpVec3) {
	w := mchpNorm(axis)
	ref := mchpVec3{0, 1, 0}
	if math.Abs(mchpDot(w, ref)) > 0.92 {
		ref = mchpVec3{1, 0, 0}
	}
	u := mchpNorm(mchpCross(ref, w))
	v := mchpCross(w, u)
	return u, v, w
}

func mchpHexColor(r, g, b uint8) math3d.Vec4 {
	toLinear := func(c uint8) float32 {
		s := float64(c) / 255.0
		if s <= 0.04045 {
			return float32(s / 12.92)
		}
		return float32(math.Pow((s+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: toLinear(r), Y: toLinear(g), Z: toLinear(b), W: 1.0}
}

// -----------------------------------------------------------------------------
// Procedural Submesh & Primitive Builders
// -----------------------------------------------------------------------------

type mchpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mchpSubmesh) addVertex(p, n mchpVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mchpNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mchpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mchpSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mchpSubmesh) addBox(center, size mchpVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mchpSubmesh) addOrientedBox(center, size mchpVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type faceDef struct {
		n    mchpVec3
		pts  [4]mchpVec3
		uLen float64
		vLen float64
	}
	faces := [6]faceDef{
		// +X
		{mchpVec3{1, 0, 0}, [4]mchpVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, size.z, size.y},
		// -X
		{mchpVec3{-1, 0, 0}, [4]mchpVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, size.z, size.y},
		// +Y
		{mchpVec3{0, 1, 0}, [4]mchpVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, size.x, size.z},
		// -Y
		{mchpVec3{0, -1, 0}, [4]mchpVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, size.x, size.z},
		// +Z
		{mchpVec3{0, 0, 1}, [4]mchpVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, size.x, size.y},
		// -Z
		{mchpVec3{0, 0, -1}, [4]mchpVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, size.x, size.y},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mchpRotEuler(f.n, rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rp := mchpAdd(center, mchpRotEuler(f.pts[i], rx, ry, rz))
			idx[i] = s.addVertex(rp, rn, uvs[i][0]*f.uLen, uvs[i][1]*f.vLen)
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (s *mchpSubmesh) addCylinder(p0, p1 mchpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mchpSub(p1, p0)
	length := mchpLen(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	u, v, w := mchpBasisFromAxis(axis)
	slope := (r0 - r1) / length

	bRing := make([]uint32, segs+1)
	tRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mchpAdd(mchpScale(u, ca), mchpScale(v, sa))
		nrm := mchpNorm(mchpAdd(rad, mchpScale(w, slope)))
		pb := mchpAdd(p0, mchpScale(rad, r0))
		pt := mchpAdd(p1, mchpScale(rad, r1))
		bRing[i] = s.addVertex(pb, nrm, t, 0)
		tRing[i] = s.addVertex(pt, nrm, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(bRing[i], bRing[i+1], tRing[i+1], tRing[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mchpScale(w, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mchpAdd(mchpScale(u, ca), mchpScale(v, sa))
			p := mchpAdd(p0, mchpScale(rad, r0))
			ring[i] = s.addVertex(p, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mchpAdd(mchpScale(u, ca), mchpScale(v, sa))
			p := mchpAdd(p1, mchpScale(rad, r1))
			ring[i] = s.addVertex(p, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

// addLathe revolves a profile of [radius, y] points (ordered bottom to top) around the Y axis.
func (s *mchpSubmesh) addLathe(center mchpVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	vDist := make([]float64, len(profile))
	for i := 1; i < len(profile); i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vDist[i] = vDist[i-1] + math.Hypot(dr, dy)
	}

	for j := 0; j < len(profile)-1; j++ {
		r0, y0 := profile[j][0], profile[j][1]
		r1, y1 := profile[j+1][0], profile[j+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen <= 1e-8 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen

		row0 := make([]uint32, segs+1)
		row1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Right-handed (X, -Z, Y) basis so angle increases CCW when viewed from +Y.
			rx, rz := ca, -sa
			nrm := mchpNorm(mchpVec3{rx * nr, ny, rz * nr})
			p0 := mchpVec3{center.x + rx*r0, center.y + y0, center.z + rz*r0}
			p1 := mchpVec3{center.x + rx*r1, center.y + y1, center.z + rz*r1}
			row0[i] = s.addVertex(p0, nrm, t, vDist[j])
			row1[i] = s.addVertex(p1, nrm, t, vDist[j+1])
		}
		for i := 0; i < segs; i++ {
			if r0 > 1e-7 && r1 > 1e-7 {
				s.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
			} else if r0 <= 1e-7 && r1 > 1e-7 {
				s.addTri(row0[i], row1[i+1], row1[i])
			} else if r0 > 1e-7 && r1 <= 1e-7 {
				s.addTri(row0[i], row0[i+1], row1[i])
			}
		}
	}
}

func (s *mchpSubmesh) addTorus(center mchpVec3, majorR, minorR float64, majSegs, minSegs int, axis mchpVec3) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mchpBasisFromAxis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := mchpAdd(mchpScale(u, cp), mchpScale(v, sp))
		ringCenter := mchpAdd(center, mchpScale(rad, majorR))

		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nrm := mchpNorm(mchpAdd(mchpScale(rad, ct), mchpScale(w, st)))
			p := mchpAdd(ringCenter, mchpScale(nrm, minorR))
			grid[i][j] = s.addVertex(p, nrm, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addHelixThread builds a 3D triangular-profile screw thread spiraling around the Y axis.
func (s *mchpSubmesh) addHelixThread(center mchpVec3, y0, y1, innerR, outerR float64, turns, segsPerTurn int) {
	totalSegs := turns * segsPerTurn
	if totalSegs < 8 || y1 <= y0 || outerR <= innerR {
		return
	}
	pitch := (y1 - y0) / float64(turns)
	halfH := pitch * 0.36

	botRing := make([]uint32, totalSegs+1)
	tipRing := make([]uint32, totalSegs+1)
	topRing := make([]uint32, totalSegs+1)

	for i := 0; i <= totalSegs; i++ {
		t := float64(i) / float64(totalSegs)
		ang := t * float64(turns) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, rz := ca, -sa
		yc := y0 + t*(y1-y0)

		nDown := mchpNorm(mchpVec3{rx, -0.55, rz})
		nOut := mchpNorm(mchpVec3{rx, 0, rz})
		nUp := mchpNorm(mchpVec3{rx, 0.55, rz})

		pBot := mchpVec3{center.x + rx*innerR, center.y + yc - halfH, center.z + rz*innerR}
		pTip := mchpVec3{center.x + rx*outerR, center.y + yc, center.z + rz*outerR}
		pTop := mchpVec3{center.x + rx*innerR, center.y + yc + halfH, center.z + rz*innerR}

		botRing[i] = s.addVertex(pBot, nDown, t*float64(turns), 0)
		tipRing[i] = s.addVertex(pTip, nOut, t*float64(turns), 0.5)
		topRing[i] = s.addVertex(pTop, nUp, t*float64(turns), 1.0)
	}
	for i := 0; i < totalSegs; i++ {
		s.addQuad(botRing[i], botRing[i+1], tipRing[i+1], tipRing[i])
		s.addQuad(tipRing[i], tipRing[i+1], topRing[i+1], topRing[i])
	}
}

// -----------------------------------------------------------------------------
// Cheese Wheel & Wedge Builders
// -----------------------------------------------------------------------------

// mchpAddCheeseWheel builds a whole or wedge-cut cheese wheel resting with its base at center.y.
// When cutSpan > 0, a wedge from cutStart to cutStart+cutSpan (radians) is omitted and two
// flat interior cut faces are added to interiorMesh.
func mchpAddCheeseWheel(center mchpVec3, radius, height, cutStart, cutSpan float64, rindMesh, interiorMesh *mchpSubmesh, segs int) {
	if segs < 12 {
		segs = 12
	}
	bevel := math.Min(height*0.18, radius*0.12)
	bulge := radius * 0.045

	// Profile from bottom center-ish rim to top rim (5 rings for gentle rounded barrel silhouette).
	type profPt struct {
		r, y float64
	}
	prof := []profPt{
		{radius - bevel, 0},
		{radius + bulge*0.35, bevel},
		{radius + bulge, height * 0.5},
		{radius + bulge*0.35, height - bevel},
		{radius - bevel, height},
	}

	if cutSpan <= 1e-4 || cutSpan >= 2*math.Pi-1e-4 {
		// Whole wheel via lathe + flat top and bottom discs.
		latheProf := make([][2]float64, 0, len(prof)+2)
		latheProf = append(latheProf, [2]float64{0, 0})
		for _, pt := range prof {
			latheProf = append(latheProf, [2]float64{pt.r, pt.y})
		}
		latheProf = append(latheProf, [2]float64{0, height})
		rindMesh.addLathe(center, latheProf, segs)
		return
	}

	// Partial wheel covering [startAng, endAng].
	startAng := cutStart + cutSpan
	sweep := 2*math.Pi - cutSpan
	arcSegs := int(math.Round(float64(segs) * sweep / (2 * math.Pi)))
	if arcSegs < 8 {
		arcSegs = 8
	}

	// Outer curved rind bands.
	for j := 0; j < len(prof)-1; j++ {
		r0, y0 := prof[j].r, prof[j].y
		r1, y1 := prof[j+1].r, prof[j+1].y
		dr, dy := r1-r0, y1-y0
		sl := math.Hypot(dr, dy)
		nr, ny := dy/sl, -dr/sl

		row0 := make([]uint32, arcSegs+1)
		row1 := make([]uint32, arcSegs+1)
		for i := 0; i <= arcSegs; i++ {
			t := float64(i) / float64(arcSegs)
			ang := startAng + t*sweep
			rx, rz := math.Cos(ang), -math.Sin(ang)
			nrm := mchpNorm(mchpVec3{rx * nr, ny, rz * nr})
			p0 := mchpVec3{center.x + rx*r0, center.y + y0, center.z + rz*r0}
			p1 := mchpVec3{center.x + rx*r1, center.y + y1, center.z + rz*r1}
			row0[i] = rindMesh.addVertex(p0, nrm, t, y0)
			row1[i] = rindMesh.addVertex(p1, nrm, t, y1)
		}
		for i := 0; i < arcSegs; i++ {
			rindMesh.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
		}
	}

	// Top & bottom partial discs on rindMesh.
	topR := prof[len(prof)-1].r
	botR := prof[0].r
	cTop := rindMesh.addVertex(mchpVec3{center.x, center.y + height, center.z}, mchpVec3{0, 1, 0}, 0.5, 0.5)
	cBot := rindMesh.addVertex(mchpVec3{center.x, center.y, center.z}, mchpVec3{0, -1, 0}, 0.5, 0.5)
	topRing := make([]uint32, arcSegs+1)
	botRing := make([]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := startAng + t*sweep
		rx, rz := math.Cos(ang), -math.Sin(ang)
		topRing[i] = rindMesh.addVertex(mchpVec3{center.x + rx*topR, center.y + height, center.z + rz*topR}, mchpVec3{0, 1, 0}, 0.5+0.5*rx, 0.5+0.5*rz)
		botRing[i] = rindMesh.addVertex(mchpVec3{center.x + rx*botR, center.y, center.z + rz*botR}, mchpVec3{0, -1, 0}, 0.5+0.5*rx, 0.5+0.5*rz)
	}
	for i := 0; i < arcSegs; i++ {
		rindMesh.addTri(cTop, topRing[i], topRing[i+1])
		rindMesh.addTri(cBot, botRing[i+1], botRing[i])
	}

	// Two exposed interior radial cut faces on interiorMesh.
	addCutFace := func(ang float64, flipNormal bool) {
		rx, rz := math.Cos(ang), -math.Sin(ang)
		// Tangent along increasing angle is (-sin(ang), 0, -cos(ang)).
		nrm := mchpVec3{math.Sin(ang), 0, math.Cos(ang)}
		if flipNormal {
			nrm = mchpScale(nrm, -1)
		}
		cVerts := make([]uint32, len(prof))
		oVerts := make([]uint32, len(prof))
		for j, pt := range prof {
			pc := mchpVec3{center.x, center.y + pt.y, center.z}
			po := mchpVec3{center.x + rx*pt.r, center.y + pt.y, center.z + rz*pt.r}
			cVerts[j] = interiorMesh.addVertex(pc, nrm, 0, pt.y/height)
			oVerts[j] = interiorMesh.addVertex(po, nrm, pt.r/radius, pt.y/height)
		}
		for j := 0; j < len(prof)-1; j++ {
			if !flipNormal {
				interiorMesh.addQuad(cVerts[j], oVerts[j], oVerts[j+1], cVerts[j+1])
			} else {
				interiorMesh.addQuad(oVerts[j], cVerts[j], cVerts[j+1], oVerts[j+1])
			}
		}
	}
	// At startAng, the cut faces toward decreasing angle -> normal is (+sin, 0, +cos).
	addCutFace(startAng, false)
	// At startAng+sweep (= cutStart), the cut faces toward increasing angle -> normal is (-sin, 0, -cos).
	addCutFace(startAng+sweep, true)
}

// mchpAddCheeseWedge builds a standalone triangular cheese wedge resting on center.y.
func mchpAddCheeseWedge(center mchpVec3, radius, height, startAng, span float64, rindMesh, interiorMesh *mchpSubmesh) {
	arcSegs := 6
	bevel := math.Min(height*0.16, radius*0.10)
	bulge := radius * 0.04
	type profPt struct{ r, y float64 }
	prof := []profPt{
		{radius - bevel, 0},
		{radius + bulge, height * 0.5},
		{radius - bevel, height},
	}

	// Curved outer rind back of the wedge.
	for j := 0; j < len(prof)-1; j++ {
		r0, y0 := prof[j].r, prof[j].y
		r1, y1 := prof[j+1].r, prof[j+1].y
		dr, dy := r1-r0, y1-y0
		sl := math.Hypot(dr, dy)
		nr, ny := dy/sl, -dr/sl

		row0 := make([]uint32, arcSegs+1)
		row1 := make([]uint32, arcSegs+1)
		for i := 0; i <= arcSegs; i++ {
			t := float64(i) / float64(arcSegs)
			ang := startAng + t*span
			rx, rz := math.Cos(ang), -math.Sin(ang)
			nrm := mchpNorm(mchpVec3{rx * nr, ny, rz * nr})
			row0[i] = rindMesh.addVertex(mchpVec3{center.x + rx*r0, center.y + y0, center.z + rz*r0}, nrm, t, y0)
			row1[i] = rindMesh.addVertex(mchpVec3{center.x + rx*r1, center.y + y1, center.z + rz*r1}, nrm, t, y1)
		}
		for i := 0; i < arcSegs; i++ {
			rindMesh.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
		}
	}

	// Top and bottom triangular faces (creamy interior on top/bottom or rind on top).
	topR := prof[len(prof)-1].r
	botR := prof[0].r
	cTop := rindMesh.addVertex(mchpVec3{center.x, center.y + height, center.z}, mchpVec3{0, 1, 0}, 0.5, 0.5)
	cBot := rindMesh.addVertex(mchpVec3{center.x, center.y, center.z}, mchpVec3{0, -1, 0}, 0.5, 0.5)
	topRing := make([]uint32, arcSegs+1)
	botRing := make([]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := startAng + t*span
		rx, rz := math.Cos(ang), -math.Sin(ang)
		topRing[i] = rindMesh.addVertex(mchpVec3{center.x + rx*topR, center.y + height, center.z + rz*topR}, mchpVec3{0, 1, 0}, 0.5+0.5*rx, 0.5+0.5*rz)
		botRing[i] = rindMesh.addVertex(mchpVec3{center.x + rx*botR, center.y, center.z + rz*botR}, mchpVec3{0, -1, 0}, 0.5+0.5*rx, 0.5+0.5*rz)
	}
	for i := 0; i < arcSegs; i++ {
		rindMesh.addTri(cTop, topRing[i], topRing[i+1])
		rindMesh.addTri(cBot, botRing[i+1], botRing[i])
	}

	// Two exposed creamy interior side faces.
	addSide := func(ang float64, flipNormal bool) {
		rx, rz := math.Cos(ang), -math.Sin(ang)
		nrm := mchpVec3{math.Sin(ang), 0, math.Cos(ang)}
		if flipNormal {
			nrm = mchpScale(nrm, -1)
		}
		cV := make([]uint32, len(prof))
		oV := make([]uint32, len(prof))
		for j, pt := range prof {
			cV[j] = interiorMesh.addVertex(mchpVec3{center.x, center.y + pt.y, center.z}, nrm, 0, pt.y/height)
			oV[j] = interiorMesh.addVertex(mchpVec3{center.x + rx*pt.r, center.y + pt.y, center.z + rz*pt.r}, nrm, pt.r/radius, pt.y/height)
		}
		for j := 0; j < len(prof)-1; j++ {
			if !flipNormal {
				interiorMesh.addQuad(cV[j], oV[j], oV[j+1], cV[j+1])
			} else {
				interiorMesh.addQuad(oV[j], cV[j], cV[j+1], oV[j+1])
			}
		}
	}
	addSide(startAng, false)
	addSide(startAng+span, true)
}

// -----------------------------------------------------------------------------
// Shared Prop Builders (Ceramic Whey Jug, Slatted Cheese Mold)
// -----------------------------------------------------------------------------

func mchpAddCeramicJug(pos mchpVec3, radius, height float64, jugMesh, wheyMesh *mchpSubmesh) {
	// Stoneware jug profile (lathe around Y, bottom at pos.y).
	profile := [][2]float64{
		{0.0, 0.0},
		{radius * 0.62, 0.0},
		{radius * 0.68, height * 0.08},
		{radius * 0.96, height * 0.30},
		{radius * 1.00, height * 0.50},
		{radius * 0.86, height * 0.68},
		{radius * 0.48, height * 0.80},
		{radius * 0.44, height * 0.90},
		{radius * 0.54, height * 0.97},
		{radius * 0.52, height * 1.00},
		{radius * 0.42, height * 1.00},
		{radius * 0.36, height * 0.82},
	}
	jugMesh.addLathe(pos, profile, 18)

	// Arched strap handle on the +X side of the jug.
	handlePts := []propkit.Vec{
		{pos.x + radius*0.44, pos.y + height*0.86, pos.z},
		{pos.x + radius*1.08, pos.y + height*0.82, pos.z},
		{pos.x + radius*1.22, pos.y + height*0.64, pos.z},
		{pos.x + radius*1.12, pos.y + height*0.46, pos.z},
		{pos.x + radius*0.92, pos.y + height*0.38, pos.z},
	}
	hr := radius * 0.11
	propkit.Handle(handlePts, 3, 8, hr, hr, 0.4).AppendTo(&jugMesh.positions, &jugMesh.normals, &jugMesh.uvs, &jugMesh.indices)

	// Whey liquid surface inside the jug neck.
	if wheyMesh != nil {
		wheyMesh.addCylinder(
			mchpVec3{pos.x, pos.y + height*0.81, pos.z},
			mchpVec3{pos.x, pos.y + height*0.84, pos.z},
			radius*0.35, radius*0.35, 14, false, true,
		)
	}
}

func mchpAddSlattedMold(center mchpVec3, radius, height float64, staveCount, hoopCount int, pineMesh, ironMesh, cheeseMesh *mchpSubmesh) {
	staveThick := radius * 0.11
	staveWidth := (2 * math.Pi * radius / float64(staveCount)) * 0.82
	midY := center.y + height*0.5

	for i := 0; i < staveCount; i++ {
		ang := float64(i) / float64(staveCount) * 2 * math.Pi
		cx := center.x + math.Cos(ang)*radius
		cz := center.z - math.Sin(ang)*radius
		pineMesh.addOrientedBox(
			mchpVec3{cx, midY, cz},
			mchpVec3{staveThick, height, staveWidth},
			0, ang, 0,
		)
	}

	// Forged iron hoops with riveted clasp lugs.
	hoopR := radius + staveThick*0.55
	hoopH := height * 0.085
	for h := 0; h < hoopCount; h++ {
		frac := 0.22 + 0.56*float64(h)/math.Max(1, float64(hoopCount-1))
		if hoopCount == 1 {
			frac = 0.5
		}
		hy := center.y + height*frac
		ironMesh.addCylinder(
			mchpVec3{center.x, hy - hoopH*0.5, center.z},
			mchpVec3{center.x, hy + hoopH*0.5, center.z},
			hoopR, hoopR, 24, true, true,
		)
		// Riveted clasp lug on front (+Z).
		ironMesh.addBox(
			mchpVec3{center.x, hy, center.z + hoopR + staveThick*0.25},
			mchpVec3{staveThick * 1.4, hoopH * 1.15, staveThick * 0.8},
		)
	}

	// Pressed creamy curd cylinder visible inside the slatted mold.
	if cheeseMesh != nil {
		cheeseMesh.addCylinder(
			mchpVec3{center.x, center.y + height*0.04, center.z},
			mchpVec3{center.x, center.y + height*0.86, center.z},
			radius-staveThick*0.48, radius-staveThick*0.48, 20, false, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Material Bucket Collection
// -----------------------------------------------------------------------------

type mchpParts struct {
	oakWood        *mchpSubmesh
	pineWood       *mchpSubmesh
	forgedIron     *mchpSubmesh
	cheeseRind     *mchpSubmesh
	cheeseInterior *mchpSubmesh
	redWax         *mchpSubmesh
	ceramicJug     *mchpSubmesh
	wheyLiquid     *mchpSubmesh
}

func mchpNewParts() *mchpParts {
	return &mchpParts{
		oakWood:        &mchpSubmesh{},
		pineWood:       &mchpSubmesh{},
		forgedIron:     &mchpSubmesh{},
		cheeseRind:     &mchpSubmesh{},
		cheeseInterior: &mchpSubmesh{},
		redWax:         &mchpSubmesh{},
		ceramicJug:     &mchpSubmesh{},
		wheyLiquid:     &mchpSubmesh{},
	}
}

func (p *mchpParts) all() []*mchpSubmesh {
	return []*mchpSubmesh{
		p.oakWood,
		p.pineWood,
		p.forgedIron,
		p.cheeseRind,
		p.cheeseInterior,
		p.redWax,
		p.ceramicJug,
		p.wheyLiquid,
	}
}

// -----------------------------------------------------------------------------
// Style 1: Alpine / Dutch Twin-Post Wooden Screw Cheese Press
// -----------------------------------------------------------------------------

func mchpBuildScrew(p *mchpParts, rng *mchpRNG) {
	// Press center offset slightly left (-0.07) so the ceramic whey jug sits neatly on the right (+X).
	px := -0.07
	postSpan := 0.44
	postH := 0.66
	postW := 0.058
	footH := 0.055
	plinthH := 0.048
	plinthTop := footH + plinthH

	// Two oak sled feet along Z.
	for _, sx := range []float64{-postSpan * 0.52, postSpan * 0.52} {
		p.oakWood.addBox(mchpVec3{px + sx, footH * 0.5, 0}, mchpVec3{0.072, footH, 0.42})
		// Chamfered sled toe blocks at front and back.
		for _, sz := range []float64{-0.22, 0.22} {
			p.oakWood.addOrientedBox(mchpVec3{px + sx, footH * 0.42, sz}, mchpVec3{0.068, footH * 0.72, 0.036}, 0.25, 0, 0)
		}
	}
	// Cross-stretcher beneath plinth.
	p.oakWood.addBox(mchpVec3{px, footH * 0.52, 0}, mchpVec3{postSpan * 1.04, footH * 0.55, 0.075})

	// Heavy oak base plinth.
	p.oakWood.addBox(mchpVec3{px, footH + plinthH*0.5, 0}, mchpVec3{postSpan + 0.14, plinthH, 0.36})

	// Slotted pine whey drip-board resting on plinth, with drainage spout extending right (+X).
	dripY := plinthTop
	dripH := 0.026
	p.pineWood.addBox(mchpVec3{px, dripY + dripH*0.5, 0}, mchpVec3{0.34, dripH, 0.32})
	// Raised catch rails on back, left, and front.
	railH := 0.018
	p.pineWood.addBox(mchpVec3{px - 0.16, dripY + dripH + railH*0.5, 0}, mchpVec3{0.02, railH, 0.32})
	p.pineWood.addBox(mchpVec3{px, dripY + dripH + railH*0.5, -0.15}, mchpVec3{0.34, railH, 0.02})
	p.pineWood.addBox(mchpVec3{px, dripY + dripH + railH*0.5, 0.15}, mchpVec3{0.34, railH, 0.02})
	// Drainage slats under the mold.
	for i := -3; i <= 3; i++ {
		sz := float64(i) * 0.038
		p.pineWood.addBox(mchpVec3{px, dripY + dripH + 0.006, sz}, mchpVec3{0.26, 0.012, 0.018})
	}
	// Protruding whey drainage trough spout toward +X over the ceramic jug.
	spoutX0 := px + 0.16
	spoutX1 := px + 0.33
	spoutMid := (spoutX0 + spoutX1) * 0.5
	spoutLen := spoutX1 - spoutX0
	p.pineWood.addOrientedBox(mchpVec3{spoutMid, dripY + dripH*0.42, 0}, mchpVec3{spoutLen, 0.014, 0.068}, 0, 0, -0.08)
	p.pineWood.addOrientedBox(mchpVec3{spoutMid, dripY + dripH*0.85, -0.028}, mchpVec3{spoutLen, 0.016, 0.012}, 0, 0, -0.08)
	p.pineWood.addOrientedBox(mchpVec3{spoutMid, dripY + dripH*0.85, 0.028}, mchpVec3{spoutLen, 0.016, 0.012}, 0, 0, -0.08)
	// Shimmering whey stream in the trough spout.
	p.wheyLiquid.addOrientedBox(mchpVec3{spoutMid + 0.01, dripY + dripH*0.72, 0}, mchpVec3{spoutLen * 0.92, 0.005, 0.036}, 0, 0, -0.08)

	// Twin mortised oak upright posts with diagonal knee braces and turned finials.
	for _, side := range []float64{-1, 1} {
		ux := px + side*(postSpan*0.5)
		p.oakWood.addBox(mchpVec3{ux, plinthTop + postH*0.5, 0}, mchpVec3{postW, postH, postW * 1.18})
		// Base collar & diagonal knee braces (front and back).
		for _, bz := range []float64{-1, 1} {
			p.oakWood.addOrientedBox(
				mchpVec3{ux, plinthTop + 0.075, bz * 0.078},
				mchpVec3{postW * 0.72, 0.145, 0.034},
				bz*0.62, 0, 0,
			)
		}
		// Turned wooden finial cap on top of each post.
		finialProf := [][2]float64{
			{postW * 0.56, 0.0},
			{postW * 0.58, 0.016},
			{postW * 0.34, 0.028},
			{postW * 0.48, 0.052},
			{postW * 0.32, 0.074},
			{0.0, 0.088},
		}
		p.oakWood.addLathe(mchpVec3{ux, plinthTop + postH, 0}, finialProf, 14)

		// Through-tenon peg protruding outside the post at crossbar height.
		crossY := plinthTop + postH - 0.105
		p.oakWood.addBox(mchpVec3{ux + side*0.044, crossY, 0}, mchpVec3{0.032, 0.052, 0.042})
		p.forgedIron.addCylinder(
			mchpVec3{ux + side*0.046, crossY - 0.042, 0},
			mchpVec3{ux + side*0.046, crossY + 0.042, 0},
			0.007, 0.007, 8, true, true,
		)
	}

	// Heavy mortised top crossbar / bridge beam.
	crossY := plinthTop + postH - 0.105
	crossH := 0.082
	p.oakWood.addBox(mchpVec3{px, crossY, 0}, mchpVec3{postSpan + 0.04, crossH, 0.092})
	// Forged iron reinforcing plates above & below the crossbar screw bore.
	p.forgedIron.addBox(mchpVec3{px, crossY + crossH*0.5 + 0.005, 0}, mchpVec3{0.11, 0.010, 0.098})
	p.forgedIron.addBox(mchpVec3{px, crossY - crossH*0.5 - 0.005, 0}, mchpVec3{0.11, 0.010, 0.098})

	// Slatted wooden cheese mold hoop centered on the drip-board.
	moldBaseY := dripY + dripH + 0.012
	moldR := 0.115
	moldH := 0.20
	mchpAddSlattedMold(mchpVec3{px, moldBaseY, 0}, moldR, moldH, 16, 2, p.pineWood, p.forgedIron, p.cheeseInterior)

	// Circular pine follower lid & oak pressing spacer block sitting inside the mold.
	follY := moldBaseY + moldH - 0.022
	p.pineWood.addCylinder(
		mchpVec3{px, follY, 0},
		mchpVec3{px, follY + 0.034, 0},
		moldR-0.016, moldR-0.016, 20, true, true,
	)
	p.oakWood.addBox(mchpVec3{px, follY + 0.068, 0}, mchpVec3{0.13, 0.068, 0.11})
	// Iron swivel thrust plate on top of the pressing block.
	p.forgedIron.addCylinder(
		mchpVec3{px, follY + 0.102, 0},
		mchpVec3{px, follY + 0.116, 0},
		0.036, 0.030, 14, true, true,
	)

	// Central forged-iron press screw with 3D helical threads & crossbar turning handle.
	screwBotY := follY + 0.114
	screwTopY := crossY + crossH*0.5 + 0.165
	p.forgedIron.addCylinder(
		mchpVec3{px, screwBotY, 0},
		mchpVec3{px, screwTopY, 0},
		0.018, 0.018, 16, true, true,
	)
	p.forgedIron.addHelixThread(mchpVec3{px, 0, 0}, screwBotY+0.025, screwTopY-0.055, 0.017, 0.025, 13, 14)

	// Screw head boss + horizontal T-bar turning handle with turned oak knobs.
	headY := screwTopY - 0.018
	p.forgedIron.addCylinder(
		mchpVec3{px, headY - 0.022, 0},
		mchpVec3{px, headY + 0.024, 0},
		0.030, 0.026, 14, true, true,
	)
	handleYaw := rng.rangeF(-0.35, 0.35)
	hDir := mchpVec3{math.Cos(handleYaw), 0, -math.Sin(handleYaw)}
	hSpan := 0.19
	p0 := mchpAdd(mchpVec3{px, headY, 0}, mchpScale(hDir, -hSpan))
	p1 := mchpAdd(mchpVec3{px, headY, 0}, mchpScale(hDir, hSpan))
	p.forgedIron.addCylinder(p0, p1, 0.011, 0.011, 12, true, true)
	for _, endSign := range []float64{-1, 1} {
		g0 := mchpAdd(mchpVec3{px, headY, 0}, mchpScale(hDir, endSign*(hSpan-0.01)))
		g1 := mchpAdd(mchpVec3{px, headY, 0}, mchpScale(hDir, endSign*(hSpan+0.055)))
		p.oakWood.addCylinder(g0, g1, 0.018, 0.014, 12, true, true)
	}

	// Glazed ceramic whey catchment jug resting on Y=0 directly under the spout (+X).
	jugX := spoutX1 + 0.015 + rng.rangeF(-0.01, 0.01)
	jugZ := rng.rangeF(-0.012, 0.012)
	mchpAddCeramicJug(mchpVec3{jugX, 0, jugZ}, 0.072, 0.175, p.ceramicJug, p.wheyLiquid)
}

// -----------------------------------------------------------------------------
// Style 2: Traditional English Farmhouse Compound-Lever Cheddar Press
// -----------------------------------------------------------------------------

func mchpBuildLever(p *mchpParts, rng *mchpRNG) {
	// Heavy timber trestle table on the left-center (-0.20), lever arm extending right (+0.52).
	tableX := -0.20
	tableW := 0.72
	tableD := 0.52
	tableTopY := 0.44
	legW := 0.068

	// Four heavy oak legs resting on Y=0.
	legXOff := tableW*0.5 - legW*0.65
	legZOff := tableD*0.5 - legW*0.65
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.oakWood.addBox(
				mchpVec3{tableX + sx*legXOff, tableTopY * 0.5, sz * legZOff},
				mchpVec3{legW, tableTopY, legW},
			)
		}
	}
	// Lower horizontal stretchers joining the legs.
	stretcherY := 0.14
	for _, sz := range []float64{-1, 1} {
		p.oakWood.addBox(mchpVec3{tableX, stretcherY, sz * legZOff}, mchpVec3{tableW - legW, 0.052, 0.044})
	}
	for _, sx := range []float64{-1, 1} {
		p.oakWood.addBox(mchpVec3{tableX + sx*legXOff, stretcherY, 0}, mchpVec3{0.044, 0.052, tableD - legW})
	}

	// Thick oak press table deck with raised whey curb.
	deckH := 0.054
	p.oakWood.addBox(mchpVec3{tableX, tableTopY - deckH*0.5, 0}, mchpVec3{tableW + 0.04, deckH, tableD + 0.04})
	curbH := 0.024
	p.oakWood.addBox(mchpVec3{tableX - tableW*0.5, tableTopY + curbH*0.5, 0}, mchpVec3{0.026, curbH, tableD})
	p.oakWood.addBox(mchpVec3{tableX, tableTopY + curbH*0.5, -tableD * 0.5}, mchpVec3{tableW, curbH, 0.026})
	p.oakWood.addBox(mchpVec3{tableX, tableTopY + curbH*0.5, tableD * 0.5}, mchpVec3{tableW, curbH, 0.026})
	// Drainage spout on front-right edge of press table.
	spoutX := tableX + tableW*0.5 + 0.055
	p.pineWood.addOrientedBox(mchpVec3{spoutX, tableTopY - 0.01, 0.14}, mchpVec3{0.12, 0.016, 0.064}, 0, 0, -0.10)
	p.wheyLiquid.addOrientedBox(mchpVec3{spoutX, tableTopY - 0.001, 0.14}, mchpVec3{0.10, 0.005, 0.034}, 0, 0, -0.10)

	// Twin tall vertical guide uprights on the left end of the table (fulcrum post + guide frame).
	fulcrumX := tableX - tableW*0.36
	guideH := 0.68
	for _, sz := range []float64{-0.13, 0.13} {
		p.oakWood.addBox(mchpVec3{fulcrumX, tableTopY + guideH*0.5, sz}, mchpVec3{0.064, guideH, 0.056})
		// Rear diagonal brace supporting the fulcrum upright.
		p.oakWood.addOrientedBox(
			mchpVec3{fulcrumX - 0.065, tableTopY + 0.18, sz},
			mchpVec3{0.044, 0.34, 0.044},
			0, 0, -0.32,
		)
	}
	// Top bridge cap across the twin fulcrum uprights.
	p.oakWood.addBox(mchpVec3{fulcrumX, tableTopY + guideH + 0.028, 0}, mchpVec3{0.088, 0.056, 0.34})

	// Secondary slotted guide uprights on the right side of the curd vat.
	guideRX := tableX + tableW*0.30
	for _, sz := range []float64{-0.12, 0.12} {
		p.oakWood.addBox(mchpVec3{guideRX, tableTopY + guideH*0.46, sz}, mchpVec3{0.052, guideH * 0.92, 0.046})
	}
	p.oakWood.addBox(mchpVec3{guideRX, tableTopY + guideH*0.92 + 0.024, 0}, mchpVec3{0.072, 0.048, 0.30})

	// Forged-iron fulcrum clevis pin & side straps on the left upright.
	pivotY := tableTopY + 0.44
	p.forgedIron.addCylinder(
		mchpVec3{fulcrumX, pivotY, -0.175},
		mchpVec3{fulcrumX, pivotY, 0.175},
		0.015, 0.015, 12, true, true,
	)
	for _, sz := range []float64{-0.16, 0.16} {
		p.forgedIron.addBox(mchpVec3{fulcrumX, pivotY, sz}, mchpVec3{0.074, 0.11, 0.012})
	}

	// Slatted wooden cheddar curd vat resting on pine drainage slats.
	vatX := tableX + 0.02
	for i := -3; i <= 3; i++ {
		p.pineWood.addBox(mchpVec3{vatX, tableTopY + 0.010, float64(i) * 0.044}, mchpVec3{0.34, 0.020, 0.022})
	}
	vatBaseY := tableTopY + 0.020
	vatR := 0.145
	vatH := 0.25
	mchpAddSlattedMold(mchpVec3{vatX, vatBaseY, 0}, vatR, vatH, 18, 3, p.pineWood, p.forgedIron, p.cheeseInterior)

	// Heavy oak follower disc + stacked pressing blocks inside the vat.
	follY := vatBaseY + vatH - 0.025
	p.oakWood.addCylinder(
		mchpVec3{vatX, follY, 0},
		mchpVec3{vatX, follY + 0.042, 0},
		vatR-0.018, vatR-0.018, 22, true, true,
	)
	p.oakWood.addBox(mchpVec3{vatX, follY + 0.078, 0}, mchpVec3{0.16, 0.072, 0.14})

	// Long heavy oak compound-lever arm pivoting from fulcrumX out to +0.54.
	leverLen := 1.06
	leverAngle := -0.09 + rng.rangeF(-0.02, 0.02)
	leverEnd := mchpVec3{
		fulcrumX + math.Cos(leverAngle)*leverLen,
		pivotY + math.Sin(leverAngle)*leverLen,
		0,
	}
	leverMid := mchpScale(mchpAdd(mchpVec3{fulcrumX, pivotY, 0}, leverEnd), 0.5)
	p.oakWood.addOrientedBox(leverMid, mchpVec3{leverLen + 0.10, 0.078, 0.072}, 0, 0, leverAngle)

	// Vertical forged-iron press plunger rod & saddle bracket connecting lever arm to follower blocks.
	leverYAtVat := pivotY + math.Tan(leverAngle)*(vatX-fulcrumX)
	p.forgedIron.addBox(mchpVec3{vatX, leverYAtVat, 0}, mchpVec3{0.068, 0.096, 0.088})
	p.forgedIron.addCylinder(
		mchpVec3{vatX, follY + 0.112, 0},
		mchpVec3{vatX, leverYAtVat - 0.04, 0},
		0.018, 0.018, 12, true, true,
	)
	p.forgedIron.addCylinder(
		mchpVec3{vatX, follY + 0.114, 0},
		mchpVec3{vatX, follY + 0.130, 0},
		0.042, 0.036, 14, true, true,
	)

	// Forged-iron end collar, hook ring, and vertical suspension rod at the lever tip.
	hookX := leverEnd.x - 0.03
	hookY := leverEnd.y
	p.forgedIron.addBox(mchpVec3{hookX, hookY, 0}, mchpVec3{0.062, 0.092, 0.086})
	p.forgedIron.addTorus(mchpVec3{hookX, hookY - 0.065, 0}, 0.026, 0.008, 16, 8, mchpVec3{0, 0, 1})

	panY := 0.16
	p.forgedIron.addCylinder(
		mchpVec3{hookX, panY, 0},
		mchpVec3{hookX, hookY - 0.082, 0},
		0.012, 0.012, 12, true, true,
	)
	// Lower carrier pan.
	p.forgedIron.addCylinder(
		mchpVec3{hookX, panY - 0.018, 0},
		mchpVec3{hookX, panY, 0},
		0.145, 0.150, 20, true, true,
	)

	// Stack of 4 heavy beveled cast-iron weight discs on the hanging carrier pan.
	discY := panY
	discSpecs := [][2]float64{
		{0.135, 0.046},
		{0.125, 0.044},
		{0.112, 0.042},
		{0.098, 0.038},
	}
	for _, ds := range discSpecs {
		r, h := ds[0], ds[1]
		prof := [][2]float64{
			{0.014, 0},
			{r - 0.008, 0},
			{r, 0.008},
			{r, h - 0.008},
			{r - 0.008, h},
			{0.014, h},
		}
		p.forgedIron.addLathe(mchpVec3{hookX, discY, 0}, prof, 20)
		discY += h + 0.002
	}

	// Glazed ceramic whey crock on the floor beneath the press table drainage spout.
	crockX := spoutX + 0.04 + rng.rangeF(-0.015, 0.015)
	crockZ := 0.14 + rng.rangeF(-0.015, 0.015)
	mchpAddCeramicJug(mchpVec3{crockX, 0, crockZ}, 0.092, 0.22, p.ceramicJug, p.wheyLiquid)
}

// -----------------------------------------------------------------------------
// Style 3: Medieval Tavern / Cellar Pine Cheese-Aging Shelving Rack
// -----------------------------------------------------------------------------

func mchpBuildRack(p *mchpParts, rng *mchpRNG) {
	rackW := 1.32
	rackD := 0.46
	rackH := 1.72
	postW := 0.062

	xOff := rackW*0.5 - postW*0.5
	zOff := rackD*0.5 - postW*0.5

	// Four stout oak corner posts resting on Y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.oakWood.addBox(mchpVec3{sx * xOff, rackH * 0.5, sz * zOff}, mchpVec3{postW, rackH, postW})
			// Chamfered top finial cap.
			p.oakWood.addBox(mchpVec3{sx * xOff, rackH + 0.014, sz * zOff}, mchpVec3{postW * 1.18, 0.028, postW * 1.18})
		}
	}

	// Top cornice rails along front, back, and sides.
	p.oakWood.addBox(mchpVec3{0, rackH - 0.035, zOff}, mchpVec3{rackW, 0.052, 0.038})
	p.oakWood.addBox(mchpVec3{0, rackH - 0.035, -zOff}, mchpVec3{rackW, 0.052, 0.038})
	for _, sx := range []float64{-1, 1} {
		p.oakWood.addBox(mchpVec3{sx * xOff, rackH - 0.035, 0}, mchpVec3{0.038, 0.052, rackD})
	}

	// Rear diagonal oak X-bracing for cellar rack stability.
	diagLen := math.Hypot(rackW-postW*2, rackH-0.28)
	diagAng := math.Atan2(rackH-0.28, rackW-postW*2)
	p.oakWood.addOrientedBox(mchpVec3{0, rackH * 0.5, -zOff - 0.012}, mchpVec3{diagLen, 0.044, 0.020}, 0, 0, diagAng)
	p.oakWood.addOrientedBox(mchpVec3{0, rackH * 0.5, -zOff - 0.012}, mchpVec3{diagLen, 0.044, 0.020}, 0, 0, -diagAng)

	// Four aging shelf tiers with spaced pine planks + oak ledger rails + forged-iron corner brackets.
	shelfYs := []float64{0.20, 0.62, 1.04, 1.46}
	plankThick := 0.026
	for _, sy := range shelfYs {
		// Front & back oak ledger rails.
		p.oakWood.addBox(mchpVec3{0, sy - 0.028, zOff}, mchpVec3{rackW - postW, 0.042, 0.032})
		p.oakWood.addBox(mchpVec3{0, sy - 0.028, -zOff}, mchpVec3{rackW - postW, 0.042, 0.032})
		// Side cleats.
		for _, sx := range []float64{-1, 1} {
			p.oakWood.addBox(mchpVec3{sx * xOff, sy - 0.028, 0}, mchpVec3{0.034, 0.042, rackD - postW})
			// Forged-iron corner L-brackets.
			p.forgedIron.addBox(mchpVec3{sx * (xOff - 0.032), sy - 0.028, zOff + 0.014}, mchpVec3{0.055, 0.028, 0.008})
			p.forgedIron.addBox(mchpVec3{sx * xOff, sy - 0.056, zOff + 0.014}, mchpVec3{0.024, 0.052, 0.008})
		}
		// 3 spaced pine aging planks per shelf for cellar airflow.
		for _, pz := range []float64{-0.135, 0.0, 0.135} {
			p.pineWood.addBox(mchpVec3{0, sy - plankThick*0.5, pz}, mchpVec3{rackW - 0.02, plankThick, 0.115})
		}
	}

	// Side-mounted forged-iron hook peg on right post.
	p.forgedIron.addCylinder(
		mchpVec3{xOff + postW*0.5, 1.18, 0},
		mchpVec3{xOff + postW*0.5 + 0.055, 1.19, 0},
		0.007, 0.005, 8, true, true,
	)

	// Stock the 4 shelves with whole & wedge-cut Gruyere (golden rind) and Gouda (red wax) cheese wheels on wooden boards.
	// Shelf 0 (bottom, y=0.20): two large golden Gruyere wheels + stoneware cellar jug.
	{
		sy := shelfYs[0]
		// Left: large whole golden Gruyere wheel on pine aging board.
		bx0 := -0.36 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx0, sy + 0.009, 0}, mchpVec3{0.34, 0.018, 0.34})
		mchpAddCheeseWheel(mchpVec3{bx0, sy + 0.018, 0}, 0.145, 0.105, 0, 0, p.cheeseRind, p.cheeseInterior, 24)

		// Center: stacked pair of golden aged wheels on board.
		bx1 := 0.04 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx1, sy + 0.009, 0}, mchpVec3{0.32, 0.018, 0.32})
		mchpAddCheeseWheel(mchpVec3{bx1, sy + 0.018, 0}, 0.135, 0.095, 0, 0, p.cheeseRind, p.cheeseInterior, 24)
		mchpAddCheeseWheel(mchpVec3{bx1 + rng.rangeF(-0.01, 0.01), sy + 0.018 + 0.095, rng.rangeF(-0.01, 0.01)}, 0.120, 0.088, 0, 0, p.cheeseRind, p.cheeseInterior, 22)

		// Right: glazed stoneware cellar jug.
		mchpAddCeramicJug(mchpVec3{0.42 + rng.rangeF(-0.02, 0.02), sy, rng.rangeF(-0.02, 0.02)}, 0.082, 0.21, p.ceramicJug, p.wheyLiquid)
	}

	// Shelf 1 (y=0.62): wedge-cut golden Gruyere with separated wedge + red-waxed Gouda wheels.
	{
		sy := shelfYs[1]
		// Left: wedge-cut golden Gruyere wheel with cut slice resting next to it on the board.
		bx0 := -0.34 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx0, sy + 0.009, 0}, mchpVec3{0.38, 0.018, 0.34})
		cutStart := -0.55 + rng.rangeF(-0.15, 0.15)
		cutSpan := 0.95
		mchpAddCheeseWheel(mchpVec3{bx0 - 0.03, sy + 0.018, -0.01}, 0.135, 0.098, cutStart, cutSpan, p.cheeseRind, p.cheeseInterior, 24)
		mchpAddCheeseWedge(mchpVec3{bx0 + 0.035, sy + 0.018, 0.025}, 0.125, 0.095, cutStart+0.08, cutSpan*0.85, p.cheeseRind, p.cheeseInterior)

		// Center: whole red-waxed Gouda wheel on circular board.
		bx1 := 0.08 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addCylinder(mchpVec3{bx1, sy, 0}, mchpVec3{bx1, sy + 0.016, 0}, 0.145, 0.145, 20, true, true)
		mchpAddCheeseWheel(mchpVec3{bx1, sy + 0.016, 0}, 0.125, 0.092, 0, 0, p.redWax, p.cheeseInterior, 24)

		// Right: stacked pair of smaller red-waxed Gouda wheels.
		bx2 := 0.41 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx2, sy + 0.009, 0}, mchpVec3{0.28, 0.018, 0.28})
		mchpAddCheeseWheel(mchpVec3{bx2, sy + 0.018, 0}, 0.115, 0.084, 0, 0, p.redWax, p.cheeseInterior, 22)
		mchpAddCheeseWheel(mchpVec3{bx2 + rng.rangeF(-0.008, 0.008), sy + 0.018 + 0.084, 0}, 0.105, 0.078, 0, 0, p.redWax, p.cheeseInterior, 20)
	}

	// Shelf 2 (y=1.04): wedge-cut red-waxed Gouda + two golden alpine wheels.
	{
		sy := shelfYs[2]
		// Left: whole golden wheel.
		bx0 := -0.38 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx0, sy + 0.009, 0}, mchpVec3{0.32, 0.018, 0.32})
		mchpAddCheeseWheel(mchpVec3{bx0, sy + 0.018, 0}, 0.132, 0.094, 0, 0, p.cheeseRind, p.cheeseInterior, 24)

		// Center: wedge-cut red-waxed Gouda showing creamy yellow interior + cut wedge.
		bx1 := 0.02 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addBox(mchpVec3{bx1, sy + 0.009, 0}, mchpVec3{0.36, 0.018, 0.32})
		cutStart := -0.75 + rng.rangeF(-0.15, 0.15)
		cutSpan := 1.05
		mchpAddCheeseWheel(mchpVec3{bx1 - 0.02, sy + 0.018, -0.01}, 0.125, 0.090, cutStart, cutSpan, p.redWax, p.cheeseInterior, 24)
		mchpAddCheeseWedge(mchpVec3{bx1 + 0.04, sy + 0.018, 0.03}, 0.115, 0.088, cutStart+0.12, cutSpan*0.80, p.redWax, p.cheeseInterior)

		// Right: whole golden Gruyere wheel.
		bx2 := 0.40 + rng.rangeF(-0.02, 0.02)
		p.pineWood.addCylinder(mchpVec3{bx2, sy, 0}, mchpVec3{bx2, sy + 0.016, 0}, 0.145, 0.145, 20, true, true)
		mchpAddCheeseWheel(mchpVec3{bx2, sy + 0.016, 0}, 0.130, 0.096, 0, 0, p.cheeseRind, p.cheeseInterior, 24)
	}

	// Shelf 3 (top, y=1.46): three aging wheels (mix of red wax and golden rind).
	{
		sy := shelfYs[3]
		spots := []struct {
			x      float64
			r, h   float64
			redWax bool
		}{
			{-0.38, 0.122, 0.088, true},
			{0.00, 0.136, 0.096, false},
			{0.38, 0.120, 0.086, true},
		}
		for _, sp := range spots {
			bx := sp.x + rng.rangeF(-0.02, 0.02)
			bz := rng.rangeF(-0.015, 0.015)
			p.pineWood.addBox(mchpVec3{bx, sy + 0.009, bz}, mchpVec3{sp.r * 2.25, 0.018, sp.r * 2.25})
			rind := p.cheeseRind
			if sp.redWax {
				rind = p.redWax
			}
			mchpAddCheeseWheel(mchpVec3{bx, sy + 0.018, bz}, sp.r, sp.h, 0, 0, rind, p.cheeseInterior, 22)
		}
	}
}

// -----------------------------------------------------------------------------
// Grounding, Scaling & Scene Assembly
// -----------------------------------------------------------------------------

func mchpComputeBounds(subs []*mchpSubmesh) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			anyVert = true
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
	if !anyVert {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mchpNormalizeAndScale(subs []*mchpSubmesh, targetW, targetD, targetH float64) {
	bMin, bMax, ok := mchpComputeBounds(subs)
	if !ok {
		return
	}
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	minY := bMin[1]

	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 && targetW > 0 {
		sx = targetW / curW
	}
	if curH > 1e-6 && targetH > 0 {
		sy = targetH / curH
	}
	if curD > 1e-6 && targetD > 0 {
		sz = targetD / curD
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range subs {
		for i := range sub.positions {
			px := (float64(sub.positions[i].X) - cx) * sx
			py := (float64(sub.positions[i].Y) - minY) * sy
			pz := (float64(sub.positions[i].Z) - cz) * sz
			sub.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			// Inverse-transpose normal scaling for non-uniform dimensions.
			nx := float64(sub.normals[i].X) * invX
			ny := float64(sub.normals[i].Y) * invY
			nz := float64(sub.normals[i].Z) * invZ
			nn := mchpNorm(mchpVec3{nx, ny, nz})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

func mchpBuild(opts mchpOptions) (*scenemodel.Built, mchpReport, error) {
	defW, defD, defH := mchpDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := mchpNewRNG(opts.Seed)
	p := mchpNewParts()

	switch opts.Style {
	case "screw":
		mchpBuildScrew(p, rng)
	case "lever":
		mchpBuildLever(p, rng)
	case "rack":
		mchpBuildRack(p, rng)
	default:
		return nil, mchpReport{}, fmt.Errorf("gen mesh cheesepress: unsupported style %q", opts.Style)
	}

	mchpNormalizeAndScale(p.all(), targetW, targetD, targetH)

	type matDef struct {
		sub *mchpSubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: p.oakWood,
			mat: scenemodel.Material{
				Name:      "cheesepress_oak_wood",
				BaseColor: mchpHexColor(0x8c, 0x5e, 0x34),
				Metallic:  0.0,
				Roughness: 0.68,
			},
		},
		{
			sub: p.pineWood,
			mat: scenemodel.Material{
				Name:      "cheesepress_pine_wood",
				BaseColor: mchpHexColor(0xb8, 0x8a, 0x52),
				Metallic:  0.0,
				Roughness: 0.72,
			},
		},
		{
			sub: p.forgedIron,
			mat: scenemodel.Material{
				Name:      "cheesepress_forged_iron",
				BaseColor: mchpHexColor(0x2e, 0x30, 0x34),
				Metallic:  0.86,
				Roughness: 0.44,
			},
		},
		{
			sub: p.cheeseRind,
			mat: scenemodel.Material{
				Name:      "cheesepress_cheese_rind",
				BaseColor: mchpHexColor(0xcf, 0xa0, 0x42),
				Metallic:  0.0,
				Roughness: 0.56,
			},
		},
		{
			sub: p.cheeseInterior,
			mat: scenemodel.Material{
				Name:      "cheesepress_cheese_interior",
				BaseColor: mchpHexColor(0xf2, 0xd8, 0x8a),
				Metallic:  0.0,
				Roughness: 0.48,
			},
		},
		{
			sub: p.redWax,
			mat: scenemodel.Material{
				Name:      "cheesepress_red_wax",
				BaseColor: mchpHexColor(0xa8, 0x22, 0x20),
				Metallic:  0.02,
				Roughness: 0.28,
			},
		},
		{
			sub: p.ceramicJug,
			mat: scenemodel.Material{
				Name:      "cheesepress_ceramic_jug",
				BaseColor: mchpHexColor(0xc9, 0xb4, 0x96),
				Metallic:  0.02,
				Roughness: 0.24,
			},
		},
		{
			sub: p.wheyLiquid,
			mat: scenemodel.Material{
				Name:      "cheesepress_whey_liquid",
				BaseColor: mchpHexColor(0xe5, 0xd9, 0xa8),
				Metallic:  0.0,
				Roughness: 0.12,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, def := range defs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cheesepress")
	if err := root.AddChild(node); err != nil {
		return nil, mchpReport{}, fmt.Errorf("gen mesh cheesepress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cheesepress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cheesepress",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}
	bMin, bMax, _ := mchpComputeBounds(p.all())

	rep := mchpReport{
		Style:     opts.Style,
		Width:     mchpCleanZero(bMax[0] - bMin[0]),
		Depth:     mchpCleanZero(bMax[2] - bMin[2]),
		Height:    mchpCleanZero(bMax[1] - bMin[1]),
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchpCleanVec3(bMin),
		BoundsMax: mchpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mchpWriteGLB(outPath string, opts mchpOptions) (mchpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mchpReport{}, errors.New("gen mesh cheesepress: output path is required")
	}

	built, rep, err := mchpBuild(opts)
	if err != nil {
		return mchpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mchpReport{}, fmt.Errorf("gen mesh cheesepress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mchpReport{}, fmt.Errorf("gen mesh cheesepress: mkdir: %w", err)
	}
	if err := mchpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mchpReport{}, fmt.Errorf("gen mesh cheesepress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mchpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchpCleanZero(v[0]), mchpCleanZero(v[1]), mchpCleanZero(v[2])}
}

func mchpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcheesepress-*.tmp")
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
