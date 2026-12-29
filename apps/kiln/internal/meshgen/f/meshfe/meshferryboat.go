package meshfe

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfrbtDefaultStyle  = "carferry"
	mfrbtDefaultWidth  = 9.6
	mfrbtDefaultDepth  = 26.0
	mfrbtDefaultHeight = 8.4
	mfrbtDefaultRamp   = true
	mfrbtDefaultLit    = true
	mfrbtDefaultSeed   = int64(1)

	mfrbtMinWidth  = 3.5
	mfrbtMaxWidth  = 36.0
	mfrbtMinDepth  = 8.0
	mfrbtMaxDepth  = 96.0
	mfrbtMinHeight = 3.0
	mfrbtMaxHeight = 32.0
)

var MeshferryboatCommand = &clikit.Command{
	Name:    "meshferryboat",
	Summary: "Generate procedural car ferry, high-speed commuter catamaran, and heritage harbor ferry GLBs",
	Define:  mfrbtDefine,
}

type mfrbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Ramp   bool
	Lit    bool
	Seed   int64
}

type mfrbtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Depth     float64    `json:"depth"`
	Ramp      bool       `json:"ramp"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfrbtResult struct {
	clikit.Result
	mfrbtReport
}

func mfrbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ramp    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfrbtDefaultStyle, "ferry `style`: carferry, commuter, or heritage")
	fs.Float64Var(&width, "width", mfrbtDefaultWidth, "hull beam `width` in meters (3.5..36)")
	fs.Float64Var(&depth, "depth", mfrbtDefaultDepth, "hull overall `depth` (length) in meters (8..96)")
	fs.Float64Var(&height, "height", mfrbtDefaultHeight, "overall vessel `height` in meters (3..32)")
	fs.BoolVar(&ramp, "ramp", mfrbtDefaultRamp, "include lower bow/stern hinged vehicle or boarding loading ramp")
	fs.BoolVar(&lit, "lit", mfrbtDefaultLit, "enable glowing cabin windows, bridge panels, deck lamps, and navigation mast lights")
	fs.Int64Var(&seed, "seed", mfrbtDefaultSeed, "deterministic PRNG `seed` for deck furniture and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ferryboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ferryboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "carferry", "commuter", "heritage":
		default:
			return clikit.Usagef("-style must be carferry, commuter, or heritage, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mfrbtMinWidth || width > mfrbtMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mfrbtMinWidth, mfrbtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mfrbtMinDepth || depth > mfrbtMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mfrbtMinDepth, mfrbtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mfrbtMinHeight || height > mfrbtMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mfrbtMinHeight, mfrbtMaxHeight, height)
		}

		opts := mfrbtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Ramp:   ramp,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mfrbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshferryboat"},
			mfrbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2gm x %.2gm x %.2gm, ramp=%t, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Ramp, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfrbtRNG struct {
	state uint64
}

func mfrbtNewRNG(seed int64) *mfrbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrbtRNG{state: s}
}

func (r *mfrbtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mfrbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfrbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mfrbtVec3 struct {
	x, y, z float64
}

func mfrbtAdd(a, b mfrbtVec3) mfrbtVec3           { return mfrbtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mfrbtSub(a, b mfrbtVec3) mfrbtVec3           { return mfrbtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mfrbtScale(a mfrbtVec3, s float64) mfrbtVec3 { return mfrbtVec3{a.x * s, a.y * s, a.z * s} }
func mfrbtDot(a, b mfrbtVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mfrbtCross(a, b mfrbtVec3) mfrbtVec3 {
	return mfrbtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfrbtLen(v mfrbtVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mfrbtNorm(v mfrbtVec3) mfrbtVec3 {
	l := mfrbtLen(v)
	if l < 1e-12 {
		return mfrbtVec3{0, 1, 0}
	}
	return mfrbtVec3{v.x / l, v.y / l, v.z / l}
}

func mfrbtOrthoBasis(axis mfrbtVec3) (mfrbtVec3, mfrbtVec3, mfrbtVec3) {
	n := mfrbtNorm(axis)
	ref := mfrbtVec3{0, 1, 0}
	if math.Abs(mfrbtDot(n, ref)) > 0.92 {
		ref = mfrbtVec3{1, 0, 0}
	}
	u := mfrbtNorm(mfrbtCross(ref, n))
	v := mfrbtNorm(mfrbtCross(n, u))
	return u, v, n
}

type mfrbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mfrbtSubmesh) addVertex(p, n mfrbtVec3, u, v float64) uint32 {
	nn := mfrbtNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mfrbtSubmesh) addTri(a, b, c mfrbtVec3) {
	n := mfrbtCross(mfrbtSub(b, a), mfrbtSub(c, a))
	if mfrbtLen(n) < 1e-12 {
		return
	}
	n = mfrbtNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mfrbtSubmesh) addQuad(a, b, c, d mfrbtVec3) {
	n := mfrbtCross(mfrbtSub(b, a), mfrbtSub(c, a))
	if mfrbtLen(n) < 1e-12 {
		n = mfrbtCross(mfrbtSub(c, a), mfrbtSub(d, a))
		if mfrbtLen(n) < 1e-12 {
			return
		}
	}
	n = mfrbtNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 1, 1)
	i3 := s.addVertex(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mfrbtSubmesh) addOrientedBox(center, ux, uy, uz mfrbtVec3, hx, hy, hz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	vx := mfrbtScale(mfrbtNorm(ux), hx)
	vy := mfrbtScale(mfrbtNorm(uy), hy)
	vz := mfrbtScale(mfrbtNorm(uz), hz)
	p := func(sx, sy, sz float64) mfrbtVec3 {
		return mfrbtAdd(center, mfrbtAdd(mfrbtAdd(mfrbtScale(vx, sx), mfrbtScale(vy, sy)), mfrbtScale(vz, sz)))
	}
	s.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))     // +Y
	s.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1)) // -Y
	s.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))     // +X
	s.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1)) // -X
	s.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))     // +Z
	s.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1)) // -Z
}

func (s *mfrbtSubmesh) addBox(center mfrbtVec3, sx, sy, sz float64) {
	s.addOrientedBox(center, mfrbtVec3{1, 0, 0}, mfrbtVec3{0, 1, 0}, mfrbtVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

func (s *mfrbtSubmesh) addTaperedBox(baseCenter mfrbtVec3, bx, bz, tx, tz, sy float64) {
	if sy <= 1e-9 || bx <= 1e-9 || bz <= 1e-9 || tx <= 1e-9 || tz <= 1e-9 {
		return
	}
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5
	y0, y1 := baseCenter.y, baseCenter.y+sy
	cx, cz := baseCenter.x, baseCenter.z

	b0 := mfrbtVec3{cx - hbx, y0, cz + hbz}
	b1 := mfrbtVec3{cx + hbx, y0, cz + hbz}
	b2 := mfrbtVec3{cx + hbx, y0, cz - hbz}
	b3 := mfrbtVec3{cx - hbx, y0, cz - hbz}

	t0 := mfrbtVec3{cx - htx, y1, cz + htz}
	t1 := mfrbtVec3{cx + htx, y1, cz + htz}
	t2 := mfrbtVec3{cx + htx, y1, cz - htz}
	t3 := mfrbtVec3{cx - htx, y1, cz - htz}

	s.addQuad(t0, t1, t2, t3) // +Y
	s.addQuad(b3, b2, b1, b0) // -Y
	s.addQuad(b0, b1, t1, t0) // +Z
	s.addQuad(b2, b3, t3, t2) // -Z
	s.addQuad(b1, b2, t2, t1) // +X
	s.addQuad(b3, b0, t0, t3) // -X
}

func (s *mfrbtSubmesh) addCylinder(p0, p1 mfrbtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mfrbtSub(p1, p0)
	length := mfrbtLen(axis)
	if length < 1e-9 || segs < 3 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	u, v, n := mfrbtOrthoBasis(axis)
	ring0 := make([]mfrbtVec3, segs)
	ring1 := make([]mfrbtVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mfrbtAdd(mfrbtScale(u, ca), mfrbtScale(v, sa))
		ring0[i] = mfrbtAdd(p0, mfrbtScale(dir, r0))
		ring1[i] = mfrbtAdd(p1, mfrbtScale(dir, r1))
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		if r0 > 1e-9 && r1 > 1e-9 {
			s.addQuad(ring0[i], ring0[j], ring1[j], ring1[i])
		} else if r0 > 1e-9 {
			s.addTri(ring0[i], ring0[j], p1)
		} else {
			s.addTri(ring1[j], ring1[i], p0)
		}
	}
	if cap0 && r0 > 1e-9 {
		negN := mfrbtScale(n, -1)
		cIdx := s.addVertex(p0, negN, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ringIdx[i] = s.addVertex(ring0[i], negN, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, ringIdx[j], ringIdx[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := s.addVertex(p1, n, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ringIdx[i] = s.addVertex(ring1[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, ringIdx[i], ringIdx[j])
		}
	}
}

func (s *mfrbtSubmesh) addTorus(center, axis mfrbtVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majSegs < 6 || minSegs < 4 {
		return
	}
	u, v, n := mfrbtOrthoBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := tu * 2.0 * math.Pi
		cPhi, sPhi := math.Cos(phi), math.Sin(phi)
		radial := mfrbtAdd(mfrbtScale(u, cPhi), mfrbtScale(v, sPhi))
		ringCenter := mfrbtAdd(center, mfrbtScale(radial, majorR))
		row := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2.0 * math.Pi
			cTh, sTh := math.Cos(theta), math.Sin(theta)
			norm := mfrbtNorm(mfrbtAdd(mfrbtScale(radial, cTh), mfrbtScale(n, sTh)))
			pos := mfrbtAdd(ringCenter, mfrbtScale(norm, minorR))
			row[j] = s.addVertex(pos, norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

func (s *mfrbtSubmesh) addEllipsoid(center mfrbtVec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 || segs < 6 || rings < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		tv := float64(r) / float64(rings)
		lat := (tv - 0.5) * math.Pi
		clat, slat := math.Cos(lat), math.Sin(lat)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			lon := tu * 2.0 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			nx, ny, nz := clat*clon, slat, clat*slon
			pos := mfrbtVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
			norm := mfrbtNorm(mfrbtVec3{nx / rx, ny / ry, nz / rz})
			row[i] = s.addVertex(pos, norm, tu, tv)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r][i+1]
			c := grid[r+1][i+1]
			d := grid[r+1][i]
			if r > 0 {
				s.indices = append(s.indices, a, c, b)
			}
			if r < rings-1 {
				s.indices = append(s.indices, a, d, c)
			}
		}
	}
}

// mfrbtHullStation defines one cross-section of a vessel hull along Z.
type mfrbtHullStation struct {
	z        float64
	xOffset  float64
	wKeel    float64
	wChine   float64
	wWater   float64
	wGunwale float64
	yKeel    float64
	yChine   float64
	yWater   float64
	yGunwale float64
}

type mfrbtRig struct {
	hullLower  *mfrbtSubmesh
	hullPaint  *mfrbtSubmesh
	hullTrim   *mfrbtSubmesh
	deckDark   *mfrbtSubmesh
	deckStripe *mfrbtSubmesh
	woodTeak   *mfrbtSubmesh
	glass      *mfrbtSubmesh
	metal      *mfrbtSubmesh
	safety     *mfrbtSubmesh
	glow       *mfrbtSubmesh
}

func mfrbtNewRig() *mfrbtRig {
	return &mfrbtRig{
		hullLower:  &mfrbtSubmesh{},
		hullPaint:  &mfrbtSubmesh{},
		hullTrim:   &mfrbtSubmesh{},
		deckDark:   &mfrbtSubmesh{},
		deckStripe: &mfrbtSubmesh{},
		woodTeak:   &mfrbtSubmesh{},
		glass:      &mfrbtSubmesh{},
		metal:      &mfrbtSubmesh{},
		safety:     &mfrbtSubmesh{},
		glow:       &mfrbtSubmesh{},
	}
}

func (r *mfrbtRig) all() []*mfrbtSubmesh {
	return []*mfrbtSubmesh{
		r.hullLower, r.hullPaint, r.hullTrim, r.deckDark, r.deckStripe,
		r.woodTeak, r.glass, r.metal, r.safety, r.glow,
	}
}

// mfrbtAddLoftedHull generates a watertight lofted hull split into anti-fouling lower hull,
// painted freeboard, and optional top deck cap.
func mfrbtAddLoftedHull(rig *mfrbtRig, stations []mfrbtHullStation, deckSub *mfrbtSubmesh, addRubRail bool) {
	if len(stations) < 2 {
		return
	}
	rings := make([][8]mfrbtVec3, len(stations))
	for i, st := range stations {
		cx := st.xOffset
		rings[i] = [8]mfrbtVec3{
			{cx - st.wGunwale, st.yGunwale, st.z}, // 0: port gunwale
			{cx - st.wWater, st.yWater, st.z},     // 1: port waterline
			{cx - st.wChine, st.yChine, st.z},     // 2: port chine
			{cx - st.wKeel, st.yKeel, st.z},       // 3: port keel edge
			{cx + st.wKeel, st.yKeel, st.z},       // 4: starboard keel edge
			{cx + st.wChine, st.yChine, st.z},     // 5: starboard chine
			{cx + st.wWater, st.yWater, st.z},     // 6: starboard waterline
			{cx + st.wGunwale, st.yGunwale, st.z}, // 7: starboard gunwale
		}
	}

	for s := 0; s < len(stations)-1; s++ {
		r0, r1 := rings[s], rings[s+1]
		// Upper freeboard (port: 0->1, starboard: 6->7).
		rig.hullPaint.addQuad(r0[0], r0[1], r1[1], r1[0])
		rig.hullPaint.addQuad(r0[6], r0[7], r1[7], r1[6])

		// Lower anti-fouling hull (1->2->3->4->5->6).
		for k := 1; k < 6; k++ {
			rig.hullLower.addQuad(r0[k], r0[k+1], r1[k+1], r1[k])
		}

		// Top deck surface (7->0).
		if deckSub != nil {
			deckSub.addQuad(r0[7], r0[0], r1[0], r1[7])
		}

		// Heavy rubber rub-rail along gunwale.
		if addRubRail {
			railR := math.Max(0.06, (stations[s].yGunwale-stations[s].yWater)*0.08)
			p0L := mfrbtVec3{r0[0].x - railR*0.45, r0[0].y - railR*0.4, r0[0].z}
			p1L := mfrbtVec3{r1[0].x - railR*0.45, r1[0].y - railR*0.4, r1[0].z}
			rig.deckDark.addCylinder(p0L, p1L, railR, railR, 6, true, true)

			p0R := mfrbtVec3{r0[7].x + railR*0.45, r0[7].y - railR*0.4, r0[7].z}
			p1R := mfrbtVec3{r1[7].x + railR*0.45, r1[7].y - railR*0.4, r1[7].z}
			rig.deckDark.addCylinder(p0R, p1R, railR, railR, 6, true, true)
		}
	}

	// Stern cap (s=0, facing -Z) and bow cap (s=last, facing +Z).
	capEnd := func(idx int, isBow bool) {
		st := stations[idx]
		r := rings[idx]
		yMid := 0.5 * (st.yWater + st.yGunwale)
		center := mfrbtVec3{st.xOffset, yMid, st.z}
		for k := 0; k < 7; k++ {
			target := rig.hullLower
			if k == 0 || k == 6 {
				target = rig.hullPaint
			}
			if isBow {
				target.addTri(center, r[k], r[k+1])
			} else {
				target.addTri(center, r[k+1], r[k])
			}
		}
		if isBow {
			rig.hullPaint.addTri(center, r[7], r[0])
		} else {
			rig.hullPaint.addTri(center, r[0], r[7])
		}
	}
	capEnd(0, false)
	capEnd(len(stations)-1, true)
}

func mfrbtAddRailing(rig *mfrbtRig, p0, p1 mfrbtVec3, railH float64, posts int, teakCap bool) {
	if posts < 2 {
		posts = 2
	}
	postR := math.Max(0.018, railH*0.022)
	topSub := rig.metal
	if teakCap {
		topSub = rig.woodTeak
	}
	top0 := mfrbtVec3{p0.x, p0.y + railH, p0.z}
	top1 := mfrbtVec3{p1.x, p1.y + railH, p1.z}
	topSub.addCylinder(top0, top1, postR*1.35, postR*1.35, 6, true, true)

	mid0 := mfrbtVec3{p0.x, p0.y + railH*0.52, p0.z}
	mid1 := mfrbtVec3{p1.x, p1.y + railH*0.52, p1.z}
	rig.metal.addCylinder(mid0, mid1, postR*0.85, postR*0.85, 6, true, true)

	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		bx := p0.x + (p1.x-p0.x)*t
		by := p0.y + (p1.y-p0.y)*t
		bz := p0.z + (p1.z-p0.z)*t
		rig.metal.addCylinder(mfrbtVec3{bx, by, bz}, mfrbtVec3{bx, by + railH, bz}, postR, postR, 6, true, true)
	}
}

func mfrbtAddLifeRing(rig *mfrbtRig, center, normal mfrbtVec3, radius float64) {
	minorR := radius * 0.24
	rig.safety.addTorus(center, normal, radius, minorR, 14, 7)
	u, v, _ := mfrbtOrthoBasis(normal)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dir := mfrbtAdd(mfrbtScale(u, math.Cos(ang)), mfrbtScale(v, math.Sin(ang)))
		bandPos := mfrbtAdd(center, mfrbtScale(dir, radius))
		rig.hullPaint.addEllipsoid(bandPos, minorR*1.12, minorR*1.12, minorR*1.12, 6, 4)
	}
}

func mfrbtAddBench(rig *mfrbtRig, center mfrbtVec3, length, depth, height float64, alongZ bool) {
	seatY := center.y + height*0.48
	legH := height * 0.46
	backH := height * 0.50
	if alongZ {
		// Seat slats running along Z.
		rig.woodTeak.addBox(mfrbtVec3{center.x, seatY, center.z}, depth, height*0.08, length)
		rig.woodTeak.addBox(mfrbtVec3{center.x, seatY + backH*0.58, center.z}, depth*0.18, backH*0.65, length)
		for _, dz := range []float64{-length * 0.36, length * 0.36} {
			rig.metal.addBox(mfrbtVec3{center.x, center.y + legH*0.5, center.z + dz}, depth*0.82, legH, 0.08)
		}
	} else {
		// Seat slats running along X.
		rig.woodTeak.addBox(mfrbtVec3{center.x, seatY, center.z}, length, height*0.08, depth)
		rig.woodTeak.addBox(mfrbtVec3{center.x, seatY + backH*0.58, center.z}, length, backH*0.65, depth*0.18)
		for _, dx := range []float64{-length * 0.36, length * 0.36} {
			rig.metal.addBox(mfrbtVec3{center.x + dx, center.y + legH*0.5, center.z}, 0.08, legH, depth*0.82)
		}
	}
}

func mfrbtAddBollard(rig *mfrbtRig, pos mfrbtVec3, scale float64) {
	baseW := 0.38 * scale
	baseH := 0.08 * scale
	rig.deckDark.addBox(mfrbtVec3{pos.x, pos.y + baseH*0.5, pos.z}, baseW, baseH, baseW*0.62)
	postR := 0.065 * scale
	postH := 0.28 * scale
	for _, sx := range []float64{-0.095 * scale, 0.095 * scale} {
		p0 := mfrbtVec3{pos.x + sx, pos.y + baseH, pos.z}
		p1 := mfrbtVec3{pos.x + sx, pos.y + baseH + postH, pos.z}
		rig.metal.addCylinder(p0, p1, postR, postR*0.92, 8, false, true)
		rig.metal.addCylinder(mfrbtVec3{pos.x + sx, pos.y + baseH + postH, pos.z},
			mfrbtVec3{pos.x + sx, pos.y + baseH + postH + 0.04*scale, pos.z},
			postR*1.22, postR*1.22, 8, true, true)
	}
}

func mfrbtAddLifeboat(rig *mfrbtRig, center mfrbtVec3, length, beam, height float64, sideSign float64) {
	// Rescue lifeboat hull + canopy in bright safety orange.
	rig.safety.addEllipsoid(mfrbtVec3{center.x, center.y + height*0.35, center.z}, beam*0.5, height*0.42, length*0.5, 12, 7)
	rig.hullPaint.addEllipsoid(mfrbtVec3{center.x, center.y + height*0.60, center.z}, beam*0.42, height*0.30, length*0.38, 10, 5)
	// Twin steel davit cradle arms.
	for _, dz := range []float64{-length * 0.32, length * 0.32} {
		base := mfrbtVec3{center.x - sideSign*beam*0.42, center.y - height*0.18, center.z + dz}
		knee := mfrbtVec3{center.x - sideSign*beam*0.38, center.y + height*0.95, center.z + dz}
		tip := mfrbtVec3{center.x + sideSign*beam*0.08, center.y + height*1.05, center.z + dz}
		rig.metal.addCylinder(base, knee, 0.055, 0.05, 6, true, true)
		rig.metal.addCylinder(knee, tip, 0.05, 0.045, 6, true, true)
		rig.metal.addCylinder(tip, mfrbtVec3{center.x, center.y + height*0.55, center.z + dz}, 0.018, 0.018, 5, true, true)
	}
}

// mfrbtAddLoadingRamp builds a hinged bow or stern vehicle/boarding ramp extending along dirZ (+1 or -1).
func mfrbtAddLoadingRamp(rig *mfrbtRig, deckY, hingeZ, rampW, rampLen, dirZ float64, hasGantry bool, gantryH float64) {
	// Slight downward angle from deck hinge toward dock level without dipping below y = 0.
	drop := math.Min(deckY*0.35, rampLen*0.18)
	if deckY-drop < 0.08 {
		drop = math.Max(0, deckY-0.08)
	}
	slopeDir := mfrbtNorm(mfrbtVec3{0, -drop, dirZ * rampLen})
	ux := mfrbtVec3{1, 0, 0}
	uy := mfrbtNorm(mfrbtCross(slopeDir, ux))
	if uy.y < 0 {
		uy = mfrbtScale(uy, -1)
	}
	slabThick := math.Max(0.10, rampLen*0.045)
	mid := mfrbtVec3{0, deckY - drop*0.5 - slabThick*0.45, hingeZ + dirZ*rampLen*0.5}
	rig.deckDark.addOrientedBox(mid, ux, uy, slopeDir, rampW*0.5, slabThick*0.5, rampLen*0.5)

	// Yellow safety curbs along both ramp edges.
	curbW := math.Max(0.12, rampW*0.055)
	curbH := slabThick * 0.9
	for _, sx := range []float64{-1, 1} {
		cPos := mfrbtVec3{sx * (rampW*0.5 - curbW*0.5), deckY - drop*0.5 + curbH*0.25, hingeZ + dirZ*rampLen*0.5}
		rig.deckStripe.addOrientedBox(cPos, ux, uy, slopeDir, curbW*0.5, curbH*0.5, rampLen*0.49)
	}

	// Transverse anti-slip tread ribs across the ramp surface.
	ribCount := int(math.Max(3, math.Round(rampLen/0.65)))
	for i := 1; i < ribCount; i++ {
		t := float64(i) / float64(ribCount)
		ry := deckY - drop*t + 0.02
		rz := hingeZ + dirZ*rampLen*t
		rig.metal.addBox(mfrbtVec3{0, ry, rz}, rampW*0.86, 0.035, 0.07)
	}

	// Hinged knuckle pins at the deck edge.
	rig.metal.addCylinder(mfrbtVec3{-rampW * 0.48, deckY - slabThick*0.3, hingeZ},
		mfrbtVec3{rampW * 0.48, deckY - slabThick*0.3, hingeZ}, slabThick*0.55, slabThick*0.55, 8, true, true)

	// Side guardrails along the ramp.
	railH := math.Min(1.05, math.Max(0.65, rampW*0.14))
	for _, sx := range []float64{-1, 1} {
		xRail := sx * (rampW*0.5 - curbW*0.4)
		p0 := mfrbtVec3{xRail, deckY + 0.05, hingeZ + dirZ*0.12}
		p1 := mfrbtVec3{xRail, deckY - drop + 0.05, hingeZ + dirZ*(rampLen-0.12)}
		mfrbtAddRailing(rig, p0, p1, railH, 3, false)
	}

	// Twin hydraulic lift arms / lifting cables from overhead portal or deck stanchions.
	if hasGantry && gantryH > 1.0 {
		for _, sx := range []float64{-1, 1} {
			anchorX := sx * (rampW*0.5 + 0.12)
			topAnchor := mfrbtVec3{anchorX, deckY + gantryH*0.88, hingeZ - dirZ*0.15}
			rampAttach := mfrbtVec3{sx * (rampW*0.5 - 0.06), deckY - drop*0.62 + 0.14, hingeZ + dirZ*rampLen*0.62}
			rig.metal.addCylinder(topAnchor, rampAttach, 0.045, 0.038, 6, true, true)
		}
		// Overhead clearance warning bar.
		rig.deckStripe.addBox(mfrbtVec3{0, deckY + gantryH*0.92, hingeZ - dirZ*0.12}, rampW*0.92, 0.14, 0.14)
	} else {
		for _, sx := range []float64{-1, 1} {
			postBase := mfrbtVec3{sx * (rampW*0.5 + 0.08), deckY, hingeZ - dirZ*0.2}
			postTop := mfrbtVec3{sx * (rampW*0.5 + 0.08), deckY + 1.15, hingeZ - dirZ*0.2}
			rig.metal.addCylinder(postBase, postTop, 0.065, 0.055, 6, true, true)
			rampAttach := mfrbtVec3{sx * (rampW*0.5 - 0.04), deckY - drop*0.58 + 0.10, hingeZ + dirZ*rampLen*0.58}
			rig.metal.addCylinder(postTop, rampAttach, 0.032, 0.028, 6, true, true)
		}
	}
}

// mfrbtAddWindowRow places a row of marine cabin windows along a side wall (along Z) or end wall (along X).
func mfrbtAddWindowRow(rig *mfrbtRig, start, end mfrbtVec3, winH float64, count int, outNorm mfrbtVec3, lit bool) {
	if count < 1 || winH <= 0.05 {
		return
	}
	span := mfrbtSub(end, start)
	totalLen := mfrbtLen(span)
	if totalLen <= 0.1 {
		return
	}
	dir := mfrbtNorm(span)
	uy := mfrbtVec3{0, 1, 0}
	outN := mfrbtNorm(outNorm)
	cellLen := totalLen / float64(count)
	paneW := cellLen * 0.74
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		c := mfrbtAdd(start, mfrbtScale(dir, t*totalLen))
		// Dark glass pane slightly proud of cabin wall.
		glassPos := mfrbtAdd(c, mfrbtScale(outN, 0.035))
		rig.glass.addOrientedBox(glassPos, dir, uy, outN, paneW*0.5, winH*0.5, 0.028)
		// Top & bottom aluminum window frames.
		framePosTop := mfrbtAdd(c, mfrbtAdd(mfrbtScale(outN, 0.048), mfrbtScale(uy, winH*0.52)))
		framePosBot := mfrbtAdd(c, mfrbtAdd(mfrbtScale(outN, 0.048), mfrbtScale(uy, -winH*0.52)))
		rig.metal.addOrientedBox(framePosTop, dir, uy, outN, paneW*0.54, 0.03, 0.035)
		rig.metal.addOrientedBox(framePosBot, dir, uy, outN, paneW*0.54, 0.03, 0.035)
		if lit {
			// Warm illuminated cabin interior glow strip visible behind/within each pane.
			glowPos := mfrbtAdd(c, mfrbtScale(outN, 0.058))
			rig.glow.addOrientedBox(glowPos, dir, uy, outN, paneW*0.42, winH*0.36, 0.014)
		}
	}
}

// mfrbtAddWheelhouse constructs a marine pilothouse / bridge with angled glare-free windows,
// bridge wings, roof visor, radar bar, and optional mast with navigation lights.
func mfrbtAddWheelhouse(rig *mfrbtRig, baseCenter mfrbtVec3, whW, whH, whD, faceDirZ float64, withWings, lit bool, radarAngle float64) {
	// Main pilothouse body (lower solid coaming + upper glassed bridge).
	lowerH := whH * 0.44
	upperH := whH * 0.56
	rig.hullPaint.addBox(mfrbtVec3{baseCenter.x, baseCenter.y + lowerH*0.5, baseCenter.z}, whW, lowerH, whD)
	// Slightly outward-flared upper pilothouse (angled bridge windows cut sun glare).
	rig.hullPaint.addTaperedBox(mfrbtVec3{baseCenter.x, baseCenter.y + lowerH, baseCenter.z},
		whW*0.94, whD*0.94, whW*1.04, whD*1.06, upperH*0.86)
	// Overhanging roof visor.
	roofY := baseCenter.y + lowerH + upperH*0.86
	rig.hullPaint.addBox(mfrbtVec3{baseCenter.x, roofY + whH*0.07, baseCenter.z + faceDirZ*whD*0.04},
		whW*1.12, whH*0.14, whD*1.16)
	rig.hullTrim.addBox(mfrbtVec3{baseCenter.x, baseCenter.y + lowerH*0.92, baseCenter.z},
		whW*1.02, lowerH*0.14, whD*1.02)

	// Wrap-around bridge glass band.
	winY := baseCenter.y + lowerH + upperH*0.42
	winH := upperH * 0.62
	// Forward/facing bridge glass.
	rig.glass.addBox(mfrbtVec3{baseCenter.x, winY, baseCenter.z + faceDirZ*(whD*0.50)}, whW*0.88, winH, 0.09)
	// Side bridge glass.
	for _, sx := range []float64{-1, 1} {
		rig.glass.addBox(mfrbtVec3{baseCenter.x + sx*(whW*0.49), winY, baseCenter.z}, 0.09, winH, whD*0.72)
	}
	if lit {
		// Illuminated bridge helm console & window glow.
		rig.glow.addBox(mfrbtVec3{baseCenter.x, winY - winH*0.08, baseCenter.z + faceDirZ*(whD*0.53)}, whW*0.76, winH*0.58, 0.04)
		for _, sx := range []float64{-1, 1} {
			rig.glow.addBox(mfrbtVec3{baseCenter.x + sx*(whW*0.52), winY - winH*0.08, baseCenter.z}, 0.04, winH*0.54, whD*0.56)
		}
	}

	// Open bridge wings extending to port and starboard.
	if withWings {
		wingW := whW * 0.36
		for _, sx := range []float64{-1, 1} {
			wx := baseCenter.x + sx*(whW*0.5+wingW*0.5)
			rig.hullPaint.addBox(mfrbtVec3{wx, baseCenter.y + 0.08, baseCenter.z}, wingW, 0.16, whD*0.64)
			rig.hullPaint.addBox(mfrbtVec3{wx, baseCenter.y + lowerH*0.48, baseCenter.z + faceDirZ*whD*0.30}, wingW, lowerH*0.85, 0.10)
			// Wing tip navigation light housing.
			navPos := mfrbtVec3{baseCenter.x + sx*(whW*0.5+wingW*0.92), baseCenter.y + lowerH*0.95, baseCenter.z + faceDirZ*whD*0.26}
			rig.deckDark.addBox(navPos, 0.14, 0.16, 0.14)
			if lit {
				rig.glow.addEllipsoid(mfrbtAdd(navPos, mfrbtVec3{0, 0.02, faceDirZ * 0.06}), 0.06, 0.06, 0.06, 8, 5)
			}
		}
	}

	// Roof radar pedestal and spinning scanner bar.
	roofTop := roofY + whH*0.14
	pedTop := mfrbtVec3{baseCenter.x, roofTop + 0.42, baseCenter.z + faceDirZ*whD*0.12}
	rig.metal.addCylinder(mfrbtVec3{baseCenter.x, roofTop, baseCenter.z + faceDirZ*whD*0.12}, pedTop, 0.12, 0.09, 8, true, true)
	ca, sa := math.Cos(radarAngle), math.Sin(radarAngle)
	rUx := mfrbtVec3{ca, 0, sa}
	rUz := mfrbtVec3{-sa, 0, ca}
	rig.hullPaint.addOrientedBox(mfrbtAdd(pedTop, mfrbtVec3{0, 0.08, 0}), rUx, mfrbtVec3{0, 1, 0}, rUz, whW*0.24, 0.05, 0.07)

	// Navigation mast + masthead light.
	mastBase := mfrbtVec3{baseCenter.x, roofTop, baseCenter.z - faceDirZ*whD*0.14}
	mastTop := mfrbtVec3{baseCenter.x, roofTop + whH*0.72, baseCenter.z - faceDirZ*whD*0.22}
	rig.metal.addCylinder(mastBase, mastTop, 0.055, 0.032, 8, true, true)
	crossY := roofTop + whH*0.44
	rig.metal.addCylinder(mfrbtVec3{baseCenter.x - whW*0.22, crossY, mastBase.z},
		mfrbtVec3{baseCenter.x + whW*0.22, crossY, mastBase.z}, 0.025, 0.025, 6, true, true)
	if lit {
		rig.glow.addEllipsoid(mfrbtAdd(mastTop, mfrbtVec3{0, 0.08, 0}), 0.09, 0.09, 0.09, 8, 5)
	} else {
		rig.metal.addEllipsoid(mfrbtAdd(mastTop, mfrbtVec3{0, 0.08, 0}), 0.08, 0.08, 0.08, 8, 5)
	}
}

func mfrbtAddFunnel(rig *mfrbtRig, baseCenter mfrbtVec3, fW, fH, fD float64, raked bool) {
	rakeZ := 0.0
	if raked {
		rakeZ = -fD * 0.16
	}
	// Main tapered funnel casing.
	rig.hullPaint.addTaperedBox(baseCenter, fW, fD, fW*0.76, fD*0.78, fH*0.78)
	// Contrasting livery band + safety stripe.
	rig.hullTrim.addTaperedBox(mfrbtVec3{baseCenter.x, baseCenter.y + fH*0.42, baseCenter.z},
		fW*0.92, fD*0.92, fW*0.85, fD*0.86, fH*0.20)
	rig.safety.addTaperedBox(mfrbtVec3{baseCenter.x, baseCenter.y + fH*0.62, baseCenter.z},
		fW*0.85, fD*0.86, fW*0.80, fD*0.82, fH*0.14)
	// Dark cowl cap at top.
	rig.deckDark.addTaperedBox(mfrbtVec3{baseCenter.x, baseCenter.y + fH*0.78, baseCenter.z + rakeZ*0.4},
		fW*0.78, fD*0.80, fW*0.72, fD*0.74, fH*0.14)
	// Twin exhaust pipes protruding from funnel top.
	topY := baseCenter.y + fH*0.92
	for _, dz := range []float64{-fD * 0.16, fD * 0.16} {
		p0 := mfrbtVec3{baseCenter.x, topY - 0.1, baseCenter.z + dz}
		p1 := mfrbtVec3{baseCenter.x, topY + fH*0.16, baseCenter.z + dz + rakeZ*0.5}
		rig.deckDark.addCylinder(p0, p1, fW*0.16, fW*0.15, 10, false, true)
	}
}

// mfrbtBuildCarFerry builds a classic Puget Sound / Staten Island double-ended drive-through vehicle & passenger ferry.
func mfrbtBuildCarFerry(rig *mfrbtRig, opts mfrbtOptions, rng *mfrbtRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	keelY := 0.0
	waterY := H * 0.13
	carDeckY := H * 0.24
	saloonDeckY := H * 0.56
	sunDeckY := H * 0.80

	// Double-ended symmetric lofted steel hull (broad beam, blunted drive-through ends).
	zFracs := []float64{-0.50, -0.45, -0.36, -0.22, 0.0, 0.22, 0.36, 0.45, 0.50}
	stations := make([]mfrbtHullStation, len(zFracs))
	for i, zf := range zFracs {
		az := math.Abs(zf) * 2.0 // 0 at midship, 1 at ends
		beamScale := 1.0 - 0.26*math.Pow(az, 2.2)
		keelScale := 1.0 - 0.48*math.Pow(az, 1.8)
		sheer := 0.04 * H * math.Pow(az, 2.0)
		stations[i] = mfrbtHullStation{
			z:        zf * D,
			wKeel:    W * 0.26 * keelScale,
			wChine:   W * 0.44 * beamScale,
			wWater:   W * 0.48 * beamScale,
			wGunwale: W * 0.50 * beamScale,
			yKeel:    keelY + 0.03*H*math.Pow(az, 2.4),
			yChine:   waterY * 0.46,
			yWater:   waterY,
			yGunwale: carDeckY + sheer,
		}
	}
	mfrbtAddLoftedHull(rig, stations, rig.deckDark, true)

	// Emerald livery stripe along both hull sides.
	rig.hullTrim.addBox(mfrbtVec3{-W * 0.495, (waterY + carDeckY) * 0.55, 0}, 0.08, (carDeckY-waterY)*0.28, D*0.76)
	rig.hullTrim.addBox(mfrbtVec3{W * 0.495, (waterY + carDeckY) * 0.55, 0}, 0.08, (carDeckY-waterY)*0.28, D*0.76)

	// Car-deck dark non-slip roadway slab & painted vehicle lane stripes.
	roadW := W * 0.72
	roadLen := D * 0.94
	rig.deckDark.addBox(mfrbtVec3{0, carDeckY + 0.04, 0}, roadW, 0.08, roadLen)
	stripeW := math.Max(0.09, W*0.015)
	for _, xOff := range []float64{-roadW * 0.25, 0, roadW * 0.25} {
		// Dashed lane lines along the drive-through tunnel.
		dashCount := int(math.Max(4, math.Round(roadLen/3.2)))
		for i := 0; i < dashCount; i++ {
			t := (float64(i) + 0.5) / float64(dashCount)
			z := -roadLen*0.44 + t*roadLen*0.88
			rig.deckStripe.addBox(mfrbtVec3{xOff, carDeckY + 0.095, z}, stripeW, 0.02, (roadLen/float64(dashCount))*0.56)
		}
	}
	// Raised pedestrian side curbs & car-deck structural portal columns.
	curbW := W * 0.10
	carClearH := saloonDeckY - carDeckY
	colCount := int(math.Max(4, math.Round(D/4.4)))
	for _, sx := range []float64{-1, 1} {
		curbX := sx * (roadW*0.5 + curbW*0.45)
		rig.hullPaint.addBox(mfrbtVec3{curbX, carDeckY + 0.14, 0}, curbW, 0.22, D*0.80)
		// Car-deck outer bulwark skirts with side ventilation cutouts.
		skirtX := sx * (W * 0.475)
		rig.hullPaint.addBox(mfrbtVec3{skirtX, carDeckY + carClearH*0.24, 0}, 0.16, carClearH*0.48, D*0.74)
		for i := 0; i < colCount; i++ {
			t := float64(i) / float64(colCount-1)
			z := -D*0.36 + t*D*0.72
			rig.hullPaint.addBox(mfrbtVec3{skirtX, carDeckY + carClearH*0.5, z}, 0.22, carClearH, 0.26)
			if opts.Lit && i%2 == 0 {
				// Overhead car-deck tunnel strip lamps.
				rig.glow.addBox(mfrbtVec3{sx * roadW * 0.34, saloonDeckY - 0.12, z}, 0.18, 0.06, 0.65)
			}
		}
	}

	// Mooring bollards on fore and aft aprons.
	for _, sz := range []float64{-1, 1} {
		for _, sx := range []float64{-1, 1} {
			mfrbtAddBollard(rig, mfrbtVec3{sx * W * 0.36, carDeckY + 0.06, sz * D * 0.45}, math.Max(0.8, W*0.09))
		}
	}

	// Dual bow/stern hinged vehicle loading ramps (or stowed safety gates when -ramp=false).
	rampW := roadW * 0.86
	rampLen := math.Min(D*0.18, math.Max(2.2, W*0.34))
	if opts.Ramp {
		for _, dirZ := range []float64{-1, 1} {
			mfrbtAddLoadingRamp(rig, carDeckY+0.04, dirZ*(D*0.495), rampW, rampLen, dirZ, true, carClearH)
		}
	} else {
		for _, dirZ := range []float64{-1, 1} {
			gateZ := dirZ * (D * 0.46)
			rig.deckStripe.addBox(mfrbtVec3{0, carDeckY + 0.55, gateZ}, rampW*0.92, 0.16, 0.10)
			rig.metal.addBox(mfrbtVec3{0, carDeckY + 0.30, gateZ}, rampW*0.92, 0.10, 0.08)
		}
	}

	// Upper passenger saloon deck overhang & enclosed panoramic passenger lounge.
	saloonH := sunDeckY - saloonDeckY
	saloonW := W * 0.80
	saloonLen := D * 0.66
	rig.hullPaint.addBox(mfrbtVec3{0, saloonDeckY, 0}, W*0.96, 0.24, D*0.84)
	rig.woodTeak.addBox(mfrbtVec3{0, saloonDeckY + 0.13, 0}, W*0.93, 0.04, D*0.81)
	rig.hullPaint.addBox(mfrbtVec3{0, saloonDeckY + saloonH*0.5, 0}, saloonW, saloonH, saloonLen)
	rig.hullTrim.addBox(mfrbtVec3{0, saloonDeckY + saloonH*0.16, 0}, saloonW+0.08, saloonH*0.16, saloonLen+0.08)

	// Wrap-around saloon windows (sides + fore/aft lounge fronts).
	winCountSide := int(math.Max(5, math.Round(saloonLen/2.1)))
	winY := saloonDeckY + saloonH*0.56
	winH := saloonH * 0.44
	for _, sx := range []float64{-1, 1} {
		mfrbtAddWindowRow(rig,
			mfrbtVec3{sx * saloonW * 0.5, winY, -saloonLen * 0.44},
			mfrbtVec3{sx * saloonW * 0.5, winY, saloonLen * 0.44},
			winH, winCountSide, mfrbtVec3{sx, 0, 0}, opts.Lit)
	}
	winCountEnd := int(math.Max(3, math.Round(saloonW/2.0)))
	for _, sz := range []float64{-1, 1} {
		mfrbtAddWindowRow(rig,
			mfrbtVec3{-saloonW * 0.40, winY, sz * saloonLen * 0.5},
			mfrbtVec3{saloonW * 0.40, winY, sz * saloonLen * 0.5},
			winH, winCountEnd, mfrbtVec3{0, 0, sz}, opts.Lit)
	}

	// Upper promenade railings, varnished teak benches & safety-orange life-rings.
	railH := math.Min(1.08, math.Max(0.75, H*0.11))
	for _, sx := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{sx * W * 0.46, saloonDeckY + 0.14, -D * 0.40},
			mfrbtVec3{sx * W * 0.46, saloonDeckY + 0.14, D * 0.40}, railH, 10, true)
		// Life-rings hung along the promenade railings.
		for k := 0; k < 2; k++ {
			rz := (-0.24 + float64(k)*0.48 + rng.rangeF(-0.03, 0.03)) * D
			mfrbtAddLifeRing(rig, mfrbtVec3{sx * (W*0.46 + 0.06), saloonDeckY + railH*0.62, rz}, mfrbtVec3{sx, 0, 0}, math.Min(0.38, H*0.044))
		}
	}
	for _, sz := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{-W * 0.46, saloonDeckY + 0.14, sz * D * 0.40},
			mfrbtVec3{W * 0.46, saloonDeckY + 0.14, sz * D * 0.40}, railH, 6, true)
		// Outdoor teak passenger benches on fore & aft promenade decks.
		benchZ := sz * (saloonLen*0.5 + (D*0.40-saloonLen*0.5)*0.48 + rng.rangeF(-0.08, 0.08))
		for _, bx := range []float64{-W * 0.24, W * 0.24} {
			mfrbtAddBench(rig, mfrbtVec3{bx, saloonDeckY + 0.14, benchZ}, math.Min(2.0, W*0.24), 0.55, 0.82, false)
		}
	}

	// Sun deck roof slab, perimeter railing & twin rescue lifeboats on davits.
	rig.hullPaint.addBox(mfrbtVec3{0, sunDeckY, 0}, W*0.86, 0.20, D*0.72)
	rig.deckDark.addBox(mfrbtVec3{0, sunDeckY + 0.11, 0}, W*0.82, 0.03, D*0.68)
	for _, sx := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{sx * W * 0.41, sunDeckY + 0.12, -D * 0.34},
			mfrbtVec3{sx * W * 0.41, sunDeckY + 0.12, D * 0.34}, railH*0.92, 8, false)
		mfrbtAddLifeboat(rig, mfrbtVec3{sx * W * 0.36, sunDeckY + 0.34, rng.rangeF(-0.03, 0.03) * D},
			math.Min(D*0.18, 4.2), math.Min(W*0.16, 1.5), math.Min(H*0.14, 1.2), sx)
	}

	// Dual symmetric rooftop pilothouses (fore & aft) + central marine smokestack.
	whW := W * 0.42
	whH := H * 0.22
	whD := math.Min(D*0.14, W*0.42)
	for _, dirZ := range []float64{-1, 1} {
		whCenter := mfrbtVec3{0, sunDeckY + 0.12, dirZ * D * 0.24}
		mfrbtAddWheelhouse(rig, whCenter, whW, whH, whD, dirZ, true, opts.Lit, rng.rangeF(0, math.Pi))
	}
	mfrbtAddFunnel(rig, mfrbtVec3{0, sunDeckY + 0.12, 0}, W*0.20, H*0.26, math.Min(D*0.14, W*0.36), false)
}

// mfrbtBuildCommuter builds a sleek modern high-speed harbor catamaran water-taxi ferry.
func mfrbtBuildCommuter(rig *mfrbtRig, opts mfrbtOptions, rng *mfrbtRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	keelY := 0.0
	waterY := H * 0.14
	mainDeckY := H * 0.27
	upperDeckY := H * 0.62

	// Twin slender catamaran demi-hulls with wave-piercing bows (+Z) and square transoms (-Z).
	hullOffset := W * 0.34
	hullBeam := W * 0.28
	zFracs := []float64{-0.50, -0.35, -0.15, 0.08, 0.28, 0.42, 0.50}
	for _, side := range []float64{-1, 1} {
		stations := make([]mfrbtHullStation, len(zFracs))
		for i, zf := range zFracs {
			// Taper sharply toward +0.50 bow, keep full width toward -0.50 stern.
			tBow := math.Max(0, (zf+0.05)/0.55)
			beamScale := 1.0 - 0.88*math.Pow(tBow, 2.1)
			if beamScale < 0.06 {
				beamScale = 0.06
			}
			sheer := 0.05 * H * math.Pow(tBow, 1.8)
			stations[i] = mfrbtHullStation{
				z:        zf * D,
				xOffset:  side * hullOffset,
				wKeel:    hullBeam * 0.16 * beamScale,
				wChine:   hullBeam * 0.42 * beamScale,
				wWater:   hullBeam * 0.48 * beamScale,
				wGunwale: hullBeam * 0.50 * beamScale,
				yKeel:    keelY + 0.06*H*math.Pow(tBow, 2.6),
				yChine:   waterY * 0.50,
				yWater:   waterY,
				yGunwale: mainDeckY + sheer,
			}
		}
		mfrbtAddLoftedHull(rig, stations, rig.deckDark, true)

		// Twin stern waterjet drive nozzles at transom.
		rig.metal.addCylinder(
			mfrbtVec3{side * hullOffset, waterY * 0.72, -D * 0.49},
			mfrbtVec3{side * hullOffset, waterY * 0.72, -D * 0.525},
			hullBeam*0.18, hullBeam*0.14, 10, true, true)
	}

	// Bridging wet-deck platform connecting the two demi-hulls above the waterline.
	rig.hullPaint.addBox(mfrbtVec3{0, mainDeckY - 0.12, -D * 0.02}, W*0.92, 0.30, D*0.86)
	rig.deckDark.addBox(mfrbtVec3{0, mainDeckY + 0.04, -D * 0.02}, W*0.88, 0.04, D*0.84)
	// Sleek diagonal livery stripe along outer deck skirts.
	for _, sx := range []float64{-1, 1} {
		rig.hullTrim.addBox(mfrbtVec3{sx * W * 0.465, mainDeckY - 0.08, -D * 0.03}, 0.07, 0.16, D*0.82)
	}

	// Foredeck mooring cleats & bow boarding ramp (when -ramp=true).
	for _, sx := range []float64{-1, 1} {
		mfrbtAddBollard(rig, mfrbtVec3{sx * W * 0.34, mainDeckY + 0.06, D * 0.36}, math.Max(0.7, W*0.075))
		mfrbtAddBollard(rig, mfrbtVec3{sx * W * 0.38, mainDeckY + 0.06, -D * 0.42}, math.Max(0.7, W*0.075))
	}
	if opts.Ramp {
		rampW := W * 0.44
		rampLen := math.Min(D*0.18, math.Max(2.4, W*0.32))
		mfrbtAddLoadingRamp(rig, mainDeckY+0.04, D*0.42, rampW, rampLen, 1, false, 0)
	}

	// Main-deck aerodynamic glazed passenger saloon.
	cabinH := upperDeckY - mainDeckY
	cabinW := W * 0.80
	cabinLen := D * 0.62
	cabinCenterZ := -D * 0.05
	rig.hullPaint.addTaperedBox(mfrbtVec3{0, mainDeckY + 0.05, cabinCenterZ},
		cabinW, cabinLen, cabinW*0.92, cabinLen*0.90, cabinH)
	rig.hullTrim.addBox(mfrbtVec3{0, mainDeckY + cabinH*0.16, cabinCenterZ},
		cabinW+0.08, cabinH*0.14, cabinLen*0.96)

	// Continuous panoramic side windows & sloped aerodynamic forward windscreen.
	winCount := int(math.Max(5, math.Round(cabinLen/2.0)))
	winY := mainDeckY + cabinH*0.56
	winH := cabinH * 0.46
	for _, sx := range []float64{-1, 1} {
		mfrbtAddWindowRow(rig,
			mfrbtVec3{sx * cabinW * 0.485, winY, cabinCenterZ - cabinLen*0.42},
			mfrbtVec3{sx * cabinW * 0.485, winY, cabinCenterZ + cabinLen*0.38},
			winH, winCount, mfrbtVec3{sx, 0, 0}, opts.Lit)
	}
	// Raked aerodynamic front windscreen.
	frontTilt := mfrbtNorm(mfrbtVec3{0, 0.32, 1.0})
	frontUp := mfrbtNorm(mfrbtCross(mfrbtVec3{1, 0, 0}, frontTilt))
	frontCenter := mfrbtVec3{0, mainDeckY + cabinH*0.58, cabinCenterZ + cabinLen*0.485}
	rig.glass.addOrientedBox(frontCenter, mfrbtVec3{1, 0, 0}, frontUp, frontTilt, cabinW*0.41, winH*0.54, 0.05)
	if opts.Lit {
		rig.glow.addOrientedBox(mfrbtAdd(frontCenter, mfrbtScale(frontTilt, 0.04)),
			mfrbtVec3{1, 0, 0}, frontUp, frontTilt, cabinW*0.35, winH*0.38, 0.02)
	}

	// Upper deck: forward elevated wheelhouse + aft open-air sundeck with benches & radar arch.
	rig.hullPaint.addBox(mfrbtVec3{0, upperDeckY + 0.06, cabinCenterZ - D*0.02}, cabinW*0.96, 0.16, cabinLen*0.92)
	rig.woodTeak.addBox(mfrbtVec3{0, upperDeckY + 0.15, cabinCenterZ - D*0.08}, cabinW*0.86, 0.03, cabinLen*0.56)

	whW := cabinW * 0.64
	whH := H * 0.25
	whD := math.Min(D*0.18, cabinW*0.56)
	mfrbtAddWheelhouse(rig, mfrbtVec3{0, upperDeckY + 0.14, cabinCenterZ + cabinLen*0.24},
		whW, whH, whD, 1, false, opts.Lit, rng.rangeF(0, math.Pi))

	// Open-air sundeck railings, benches & safety-orange life-rings.
	railH := math.Min(1.0, math.Max(0.72, H*0.11))
	aftStartZ := cabinCenterZ - cabinLen*0.44
	aftEndZ := cabinCenterZ + cabinLen*0.08
	for _, sx := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{sx * cabinW * 0.44, upperDeckY + 0.16, aftStartZ},
			mfrbtVec3{sx * cabinW * 0.44, upperDeckY + 0.16, aftEndZ}, railH, 6, false)
		mfrbtAddLifeRing(rig, mfrbtVec3{sx * (cabinW*0.44 + 0.06), upperDeckY + 0.16 + railH*0.58,
			(aftStartZ+aftEndZ)*0.5 + rng.rangeF(-0.3, 0.3)}, mfrbtVec3{sx, 0, 0}, math.Min(0.35, H*0.044))
	}
	mfrbtAddRailing(rig, mfrbtVec3{-cabinW * 0.44, upperDeckY + 0.16, aftStartZ},
		mfrbtVec3{cabinW * 0.44, upperDeckY + 0.16, aftStartZ}, railH, 5, false)

	// Rows of commuter sundeck benches.
	benchRows := int(math.Max(2, math.Round((aftEndZ-aftStartZ)/2.2)))
	for i := 0; i < benchRows; i++ {
		t := (float64(i) + 0.5) / float64(benchRows)
		bz := aftStartZ + 0.4 + t*(aftEndZ-aftStartZ-0.8)
		for _, sx := range []float64{-1, 1} {
			mfrbtAddBench(rig, mfrbtVec3{sx * cabinW * 0.22, upperDeckY + 0.16, bz}, cabinW*0.30, 0.52, 0.78, false)
		}
	}

	// Swept-back aerodynamic radar arch over the sundeck with radome & navigation light.
	archZ := cabinCenterZ - cabinLen*0.06
	archTopY := upperDeckY + H*0.32
	for _, sx := range []float64{-1, 1} {
		p0 := mfrbtVec3{sx * cabinW * 0.44, upperDeckY + 0.14, archZ + 0.35}
		p1 := mfrbtVec3{sx * cabinW * 0.34, archTopY, archZ - 0.55}
		rig.hullPaint.addCylinder(p0, p1, 0.14, 0.10, 8, true, true)
	}
	rig.hullPaint.addBox(mfrbtVec3{0, archTopY, archZ - 0.55}, cabinW*0.72, 0.16, 0.34)
	rig.hullPaint.addEllipsoid(mfrbtVec3{0, archTopY + 0.26, archZ - 0.55}, 0.36, 0.20, 0.36, 12, 6)
	if opts.Lit {
		rig.glow.addEllipsoid(mfrbtVec3{0, archTopY + 0.52, archZ - 0.55}, 0.08, 0.08, 0.08, 8, 5)
	}
}

// mfrbtBuildHeritage builds an iconic double-ended green-and-white Hong Kong Star Ferry / Sydney harbor ferry.
func mfrbtBuildHeritage(rig *mfrbtRig, opts mfrbtOptions, rng *mfrbtRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	keelY := 0.0
	waterY := H * 0.14
	mainDeckY := H * 0.27
	upperDeckY := H * 0.56
	roofY := H * 0.80

	// Graceful double-ended canoe-bow hull (symmetric fore & aft).
	zFracs := []float64{-0.50, -0.44, -0.34, -0.18, 0.0, 0.18, 0.34, 0.44, 0.50}
	stations := make([]mfrbtHullStation, len(zFracs))
	for i, zf := range zFracs {
		az := math.Abs(zf) * 2.0
		beamScale := math.Sqrt(math.Max(0.06, 1.0-0.82*az*az))
		sheer := 0.06 * H * math.Pow(az, 2.2)
		stations[i] = mfrbtHullStation{
			z:        zf * D,
			wKeel:    W * 0.16 * beamScale,
			wChine:   W * 0.40 * beamScale,
			wWater:   W * 0.47 * beamScale,
			wGunwale: W * 0.50 * beamScale,
			yKeel:    keelY + 0.04*H*math.Pow(az, 2.4),
			yChine:   waterY * 0.48,
			yWater:   waterY,
			yGunwale: mainDeckY + sheer,
		}
	}
	mfrbtAddLoftedHull(rig, stations, rig.woodTeak, true)

	// Classic forest-emerald lower hull band & varnished teak sheer rail.
	for _, sx := range []float64{-1, 1} {
		rig.hullTrim.addBox(mfrbtVec3{sx * W * 0.485, (waterY + mainDeckY) * 0.52, 0}, 0.08, (mainDeckY-waterY)*0.55, D*0.64)
		rig.woodTeak.addBox(mfrbtVec3{sx * W * 0.495, mainDeckY + 0.04, 0}, 0.10, 0.10, D*0.72)
	}

	// Lower covered open-air passenger deck with emerald stanchions & teak benches.
	lowerClearH := upperDeckY - mainDeckY
	stanchionCount := int(math.Max(6, math.Round(D/3.4)))
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < stanchionCount; i++ {
			t := float64(i) / float64(stanchionCount-1)
			z := -D*0.35 + t*D*0.70
			rig.hullTrim.addCylinder(
				mfrbtVec3{sx * W * 0.43, mainDeckY + 0.04, z},
				mfrbtVec3{sx * W * 0.43, upperDeckY, z},
				0.055, 0.055, 8, true, true)
		}
		// Lower deck timber railing between stanchions.
		mfrbtAddRailing(rig, mfrbtVec3{sx * W * 0.44, mainDeckY + 0.06, -D * 0.35},
			mfrbtVec3{sx * W * 0.44, mainDeckY + 0.06, D * 0.35}, lowerClearH*0.36, stanchionCount, true)
		// Teak benches facing inboard along lower deck.
		for k := -1; k <= 1; k++ {
			mfrbtAddBench(rig, mfrbtVec3{sx * W * 0.28, mainDeckY + 0.06, float64(k) * D * 0.18}, D*0.14, 0.52, 0.80, true)
		}
	}
	// Central lower engine casing.
	rig.hullTrim.addBox(mfrbtVec3{0, mainDeckY + lowerClearH*0.5, 0}, W*0.24, lowerClearH, D*0.28)
	if opts.Lit {
		// Warm lower-deck heritage ceiling pendant lamps.
		for k := -2; k <= 2; k++ {
			rig.glow.addEllipsoid(mfrbtVec3{0, upperDeckY - 0.14, float64(k) * D * 0.14}, 0.10, 0.08, 0.10, 8, 5)
		}
	}

	// Mooring bollards & hinged classic boarding ramps at both ends (when -ramp=true).
	for _, dirZ := range []float64{-1, 1} {
		mfrbtAddBollard(rig, mfrbtVec3{0, mainDeckY + 0.12, dirZ * D * 0.44}, math.Max(0.75, W*0.08))
		if opts.Ramp {
			mfrbtAddLoadingRamp(rig, mainDeckY+0.06, dirZ*D*0.48, W*0.34, math.Min(D*0.14, 2.6), dirZ, false, 0)
		}
	}

	// Upper promenade deck with curved timber trim & heritage enclosed saloon.
	rig.hullPaint.addBox(mfrbtVec3{0, upperDeckY, 0}, W*0.94, 0.20, D*0.78)
	rig.woodTeak.addBox(mfrbtVec3{0, upperDeckY + 0.11, 0}, W*0.90, 0.04, D*0.74)

	saloonH := roofY - upperDeckY
	saloonW := W * 0.66
	saloonLen := D * 0.54
	rig.hullPaint.addBox(mfrbtVec3{0, upperDeckY + saloonH*0.5, 0}, saloonW, saloonH, saloonLen)
	rig.hullTrim.addBox(mfrbtVec3{0, upperDeckY + saloonH*0.22, 0}, saloonW+0.08, saloonH*0.32, saloonLen+0.08)

	// Heritage mullioned saloon windows.
	winY := upperDeckY + saloonH*0.60
	winH := saloonH * 0.42
	winCountSide := int(math.Max(4, math.Round(saloonLen/1.8)))
	for _, sx := range []float64{-1, 1} {
		mfrbtAddWindowRow(rig,
			mfrbtVec3{sx * saloonW * 0.5, winY, -saloonLen * 0.42},
			mfrbtVec3{sx * saloonW * 0.5, winY, saloonLen * 0.42},
			winH, winCountSide, mfrbtVec3{sx, 0, 0}, opts.Lit)
	}
	for _, sz := range []float64{-1, 1} {
		mfrbtAddWindowRow(rig,
			mfrbtVec3{-saloonW * 0.36, winY, sz * saloonLen * 0.5},
			mfrbtVec3{saloonW * 0.36, winY, sz * saloonLen * 0.5},
			winH, 3, mfrbtVec3{0, 0, sz}, opts.Lit)
	}

	// Upper promenade varnished wooden railings, teak benches & safety-orange life-rings.
	railH := math.Min(1.02, math.Max(0.72, H*0.11))
	for _, sx := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{sx * W * 0.45, upperDeckY + 0.12, -D * 0.37},
			mfrbtVec3{sx * W * 0.45, upperDeckY + 0.12, D * 0.37}, railH, 9, true)
		for k := 0; k < 2; k++ {
			rz := (-0.22 + float64(k)*0.44 + rng.rangeF(-0.03, 0.03)) * D
			mfrbtAddLifeRing(rig, mfrbtVec3{sx * (W*0.45 + 0.06), upperDeckY + 0.12 + railH*0.60, rz}, mfrbtVec3{sx, 0, 0}, math.Min(0.36, H*0.044))
		}
	}
	for _, sz := range []float64{-1, 1} {
		mfrbtAddRailing(rig, mfrbtVec3{-W * 0.45, upperDeckY + 0.12, sz * D * 0.37},
			mfrbtVec3{W * 0.45, upperDeckY + 0.12, sz * D * 0.37}, railH, 6, true)
		mfrbtAddBench(rig, mfrbtVec3{0, upperDeckY + 0.12, sz * (saloonLen*0.5 + (D*0.37-saloonLen*0.5)*0.5)},
			math.Min(2.4, W*0.44), 0.54, 0.80, false)
	}

	// Curved canopy roof over upper saloon, twin heritage end wheelhouses & central cylindrical funnel.
	rig.hullPaint.addBox(mfrbtVec3{0, roofY, 0}, W*0.86, 0.18, D*0.72)
	rig.woodTeak.addBox(mfrbtVec3{0, roofY + 0.10, 0}, W*0.82, 0.05, D*0.68)

	whW := W * 0.36
	whH := H * 0.20
	whD := math.Min(D*0.13, W*0.36)
	for _, dirZ := range []float64{-1, 1} {
		mfrbtAddWheelhouse(rig, mfrbtVec3{0, roofY + 0.12, dirZ * D * 0.24},
			whW, whH, whD, dirZ, false, opts.Lit, rng.rangeF(0, math.Pi))
	}

	// Classic cylindrical central heritage funnel with bright safety band & brass steam whistle pipe.
	funR := math.Min(W*0.11, D*0.055)
	funH := H * 0.25
	rig.hullPaint.addCylinder(mfrbtVec3{0, roofY + 0.12, 0}, mfrbtVec3{0, roofY + 0.12 + funH*0.55, 0}, funR, funR*0.95, 14, true, false)
	rig.hullTrim.addCylinder(mfrbtVec3{0, roofY + 0.12 + funH*0.55, 0}, mfrbtVec3{0, roofY + 0.12 + funH*0.76, 0}, funR*0.96, funR*0.94, 14, false, false)
	rig.safety.addCylinder(mfrbtVec3{0, roofY + 0.12 + funH*0.76, 0}, mfrbtVec3{0, roofY + 0.12 + funH*0.88, 0}, funR*0.95, funR*0.93, 14, false, false)
	rig.deckDark.addCylinder(mfrbtVec3{0, roofY + 0.12 + funH*0.88, 0}, mfrbtVec3{0, roofY + 0.12 + funH, 0}, funR*0.94, funR*0.90, 14, false, true)
	// Steam whistle pipe alongside funnel.
	rig.metal.addCylinder(mfrbtVec3{0, roofY + 0.12, funR * 1.18}, mfrbtVec3{0, roofY + 0.12 + funH*0.84, funR * 1.18}, 0.035, 0.03, 6, true, true)
}

func mfrbtBuildMaterials(style string, lit bool) map[string]scenemodel.Material {
	opaque := func(name string, c [3]float64, metallic, roughness float64) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
			Metallic:  float32(metallic),
			Roughness: float32(roughness),
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		}
	}

	lowerCol := [3]float64{0.46, 0.11, 0.10}  // anti-fouling marine oxide red
	paintCol := [3]float64{0.92, 0.94, 0.95}  // crisp marine white
	trimCol := [3]float64{0.08, 0.42, 0.24}   // Puget Sound emerald green
	deckCol := [3]float64{0.16, 0.17, 0.19}   // dark non-slip car-deck asphalt/steel
	stripeCol := [3]float64{0.92, 0.74, 0.12} // safety yellow lane/curb markings
	teakCol := [3]float64{0.48, 0.30, 0.16}   // varnished teak
	glassCol := [3]float64{0.08, 0.16, 0.24}  // tinted marine glass
	metalCol := [3]float64{0.68, 0.72, 0.76}  // marine stainless/aluminum
	safetyCol := [3]float64{0.95, 0.34, 0.06} // international safety orange
	glowCol := [3]float64{1.00, 0.84, 0.50}   // warm saloon & nav glow

	switch style {
	case "commuter":
		lowerCol = [3]float64{0.08, 0.14, 0.26}
		paintCol = [3]float64{0.94, 0.96, 0.98}
		trimCol = [3]float64{0.06, 0.46, 0.68}
		glassCol = [3]float64{0.05, 0.12, 0.20}
		glowCol = [3]float64{0.85, 0.94, 1.00}
	case "heritage":
		lowerCol = [3]float64{0.42, 0.10, 0.09}
		paintCol = [3]float64{0.94, 0.92, 0.85} // warm heritage cream
		trimCol = [3]float64{0.07, 0.34, 0.19}  // Star Ferry deep emerald
		teakCol = [3]float64{0.44, 0.24, 0.11}  // rich varnished mahogany/teak
		glowCol = [3]float64{1.00, 0.78, 0.42}
	}

	emissiveScale := 0.0
	if lit {
		emissiveScale = 2.2
	}

	return map[string]scenemodel.Material{
		"ferry_hull_lower":  opaque("ferry_hull_lower", lowerCol, 0.12, 0.52),
		"ferry_hull_paint":  opaque("ferry_hull_paint", paintCol, 0.08, 0.36),
		"ferry_hull_trim":   opaque("ferry_hull_trim", trimCol, 0.10, 0.38),
		"ferry_deck_dark":   opaque("ferry_deck_dark", deckCol, 0.18, 0.78),
		"ferry_deck_stripe": opaque("ferry_deck_stripe", stripeCol, 0.02, 0.62),
		"ferry_wood_teak":   opaque("ferry_wood_teak", teakCol, 0.0, 0.48),
		"ferry_glass":       opaque("ferry_glass", glassCol, 0.15, 0.10),
		"ferry_metal":       opaque("ferry_metal", metalCol, 0.86, 0.30),
		"ferry_safety":      opaque("ferry_safety", safetyCol, 0.04, 0.34),
		"ferry_glow": {
			Name:      "ferry_glow",
			BaseColor: math3d.Vec4{X: float32(glowCol[0]), Y: float32(glowCol[1]), Z: float32(glowCol[2]), W: 1.0},
			Emissive:  math3d.Vec3{X: float32(glowCol[0] * emissiveScale), Y: float32(glowCol[1] * emissiveScale), Z: float32(glowCol[2] * emissiveScale)},
			Metallic:  0.0,
			Roughness: 0.22,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
	}
}

func mfrbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mfrbtBuild(opts mfrbtOptions) (*scenemodel.Built, mfrbtReport, error) {
	rng := mfrbtNewRNG(opts.Seed)
	rig := mfrbtNewRig()

	switch opts.Style {
	case "carferry":
		mfrbtBuildCarFerry(rig, opts, rng)
	case "commuter":
		mfrbtBuildCommuter(rig, opts, rng)
	case "heritage":
		mfrbtBuildHeritage(rig, opts, rng)
	default:
		return nil, mfrbtReport{}, fmt.Errorf("gen mesh ferryboat: unknown style %q", opts.Style)
	}

	// Ground keel cleanly at y = 0.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mfrbtReport{}, errors.New("gen mesh ferryboat: generated empty mesh")
	}
	if math.Abs(minY) > 1e-9 {
		for _, sub := range rig.all() {
			for i := range sub.positions {
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
			}
		}
	}

	mats := mfrbtBuildMaterials(opts.Style, opts.Lit)
	type mfrbtSlot struct {
		name string
		sub  *mfrbtSubmesh
	}
	slots := []mfrbtSlot{
		{"ferry_hull_lower", rig.hullLower},
		{"ferry_hull_paint", rig.hullPaint},
		{"ferry_hull_trim", rig.hullTrim},
		{"ferry_deck_dark", rig.deckDark},
		{"ferry_deck_stripe", rig.deckStripe},
		{"ferry_wood_teak", rig.woodTeak},
		{"ferry_glass", rig.glass},
		{"ferry_metal", rig.metal},
		{"ferry_safety", rig.safety},
		{"ferry_glow", rig.glow},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[sl.name],
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "ferryboat_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mfrbtReport{}, fmt.Errorf("gen mesh ferryboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mfrbtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Height:    opts.Height,
		Depth:     opts.Depth,
		Ramp:      opts.Ramp,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfrbtCleanVec3(bMin),
		BoundsMax: mfrbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfrbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshferryboat-*.glb")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mfrbtWriteGLB(outPath string, opts mfrbtOptions) (mfrbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfrbtReport{}, errors.New("gen mesh ferryboat: output path is required")
	}

	built, rep, err := mfrbtBuild(opts)
	if err != nil {
		return mfrbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfrbtReport{}, fmt.Errorf("gen mesh ferryboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfrbtReport{}, fmt.Errorf("gen mesh ferryboat: mkdir: %w", err)
	}
	if err := mfrbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfrbtReport{}, fmt.Errorf("gen mesh ferryboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
