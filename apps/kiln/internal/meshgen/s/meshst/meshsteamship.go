package meshst

import (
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
	mstmsDefaultStyle = "riverboat"
	mstmsDefaultSeed  = int64(1)

	mstmsMinWidth  = 1.5
	mstmsMaxWidth  = 24.0
	mstmsMinDepth  = 4.0
	mstmsMaxDepth  = 60.0
	mstmsMinHeight = 1.8
	mstmsMaxHeight = 28.0
)

var MeshsteamshipCommand = &clikit.Command{
	Name:    "meshsteamship",
	Summary: "Generate procedural vintage steamship GLBs (riverboat, paddle, launch)",
	Define:  mstmsDefine,
}

type mstmsOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	spin   float64
	lit    bool
	seed   int64
}

type mstmsStyleDefaults struct {
	width  float64
	depth  float64
	height float64
}

func mstmsDefaultsForStyle(style string) (mstmsStyleDefaults, bool) {
	switch style {
	case "riverboat":
		return mstmsStyleDefaults{width: 7.2, depth: 22.0, height: 11.5}, true
	case "paddle":
		return mstmsStyleDefaults{width: 8.6, depth: 28.0, height: 13.0}, true
	case "launch":
		return mstmsStyleDefaults{width: 2.8, depth: 9.6, height: 3.4}, true
	default:
		return mstmsStyleDefaults{}, false
	}
}

type mstmsResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Spin      float64    `json:"spin"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mstmsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		spin    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstmsDefaultStyle, "steamship `style`: riverboat, paddle, or launch")
	fs.Float64Var(&width, "width", 0, "hull beam `width` along X in meters (0 uses style default; 1.5..24.0)")
	fs.Float64Var(&depth, "depth", 0, "overall hull length `depth` along Z in meters (0 uses style default; 4.0..60.0)")
	fs.Float64Var(&height, "height", 0, "overall vessel `height` to funnel crown in meters (0 uses style default; 1.8..28.0)")
	fs.Float64Var(&spin, "spin", 0, "paddlewheel or propeller rotation `angle` in degrees")
	fs.BoolVar(&lit, "lit", true, "enable emissive glow on cabin windows, portholes, bow searchlight, and brass deck lanterns")
	fs.Int64Var(&seed, "seed", mstmsDefaultSeed, "deterministic PRNG `seed` for hull, deck, and prop detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh steamship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh steamship needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		defs, ok := mstmsDefaultsForStyle(styleNorm)
		if !ok {
			return clikit.Usagef("-style must be riverboat, paddle, or launch, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] {
			if math.IsNaN(width) || math.IsInf(width, 0) || width < mstmsMinWidth || width > mstmsMaxWidth {
				return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mstmsMinWidth, mstmsMaxWidth, width)
			}
		} else {
			width = defs.width
		}

		if visited["depth"] {
			if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mstmsMinDepth || depth > mstmsMaxDepth {
				return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mstmsMinDepth, mstmsMaxDepth, depth)
			}
		} else {
			depth = defs.depth
		}

		if visited["height"] {
			if math.IsNaN(height) || math.IsInf(height, 0) || height < mstmsMinHeight || height > mstmsMaxHeight {
				return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mstmsMinHeight, mstmsMaxHeight, height)
			}
		} else {
			height = defs.height
		}

		if math.IsNaN(spin) || math.IsInf(spin, 0) {
			return clikit.Usagef("-spin must be finite, got %v", spin)
		}

		opts := mstmsOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			spin:   spin,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mstmsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		rep.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshsteamship"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, spin=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Spin, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &rep, &rep.Result)
	}
}

// --- Deterministic PRNG ---

type mstmsRNG struct {
	state uint64
}

func mstmsNewRNG(seed int64) *mstmsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mstmsRNG{state: s}
}

func (r *mstmsRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstmsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mstmsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Vector helpers ---

type mstmsVec3 struct {
	x, y, z float64
}

func mstmsV3(x, y, z float64) mstmsVec3 { return mstmsVec3{x, y, z} }

func (v mstmsVec3) add(o mstmsVec3) mstmsVec3 { return mstmsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mstmsVec3) sub(o mstmsVec3) mstmsVec3 { return mstmsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mstmsVec3) mul(s float64) mstmsVec3   { return mstmsVec3{v.x * s, v.y * s, v.z * s} }
func (v mstmsVec3) dot(o mstmsVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mstmsVec3) cross(o mstmsVec3) mstmsVec3 {
	return mstmsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mstmsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mstmsVec3) norm() mstmsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mstmsVec3{0, 1, 0}
	}
	return mstmsVec3{v.x / l, v.y / l, v.z / l}
}
func (v mstmsVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type mstmsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mstmsSubmesh) addVertex(p, n mstmsVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mstmsSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mstmsSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mstmsSubmesh) addFlatQuad(p0, p1, p2, p3 mstmsVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	n = n.norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addQuad(i0, i1, i2, i3)
}

func (sm *mstmsSubmesh) shiftY(dy float64) {
	for i, p := range sm.positions {
		sm.positions[i] = math3d.Vec3{
			X: p.X,
			Y: float32(float64(p.Y) + dy),
			Z: p.Z,
		}
	}
}

type mstmsMeshSet struct {
	hullLower *mstmsSubmesh
	hullUpper *mstmsSubmesh
	deck      *mstmsSubmesh
	cabin     *mstmsSubmesh
	trim      *mstmsSubmesh
	iron      *mstmsSubmesh
	brass     *mstmsSubmesh
	copper    *mstmsSubmesh
	paddle    *mstmsSubmesh
	canvas    *mstmsSubmesh
	glass     *mstmsSubmesh
	glow      *mstmsSubmesh
}

func mstmsNewMeshSet() *mstmsMeshSet {
	return &mstmsMeshSet{
		hullLower: &mstmsSubmesh{},
		hullUpper: &mstmsSubmesh{},
		deck:      &mstmsSubmesh{},
		cabin:     &mstmsSubmesh{},
		trim:      &mstmsSubmesh{},
		iron:      &mstmsSubmesh{},
		brass:     &mstmsSubmesh{},
		copper:    &mstmsSubmesh{},
		paddle:    &mstmsSubmesh{},
		canvas:    &mstmsSubmesh{},
		glass:     &mstmsSubmesh{},
		glow:      &mstmsSubmesh{},
	}
}

func (ms *mstmsMeshSet) all() []*mstmsSubmesh {
	return []*mstmsSubmesh{
		ms.hullLower,
		ms.hullUpper,
		ms.deck,
		ms.cabin,
		ms.trim,
		ms.iron,
		ms.brass,
		ms.copper,
		ms.paddle,
		ms.canvas,
		ms.glass,
		ms.glow,
	}
}

// --- Primitive builders ---

func mstmsAddBox(sm *mstmsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	sm.addFlatQuad(mstmsV3(x0, y0, z1), mstmsV3(x1, y0, z1), mstmsV3(x1, y1, z1), mstmsV3(x0, y1, z1), 0, 0, sx, sy)
	sm.addFlatQuad(mstmsV3(x1, y0, z0), mstmsV3(x0, y0, z0), mstmsV3(x0, y1, z0), mstmsV3(x1, y1, z0), 0, 0, sx, sy)
	sm.addFlatQuad(mstmsV3(x1, y0, z1), mstmsV3(x1, y0, z0), mstmsV3(x1, y1, z0), mstmsV3(x1, y1, z1), 0, 0, sz, sy)
	sm.addFlatQuad(mstmsV3(x0, y0, z0), mstmsV3(x0, y0, z1), mstmsV3(x0, y1, z1), mstmsV3(x0, y1, z0), 0, 0, sz, sy)
	sm.addFlatQuad(mstmsV3(x0, y1, z1), mstmsV3(x1, y1, z1), mstmsV3(x1, y1, z0), mstmsV3(x0, y1, z0), 0, 0, sx, sz)
	sm.addFlatQuad(mstmsV3(x0, y0, z0), mstmsV3(x1, y0, z0), mstmsV3(x1, y0, z1), mstmsV3(x0, y0, z1), 0, 0, sx, sz)
}

func mstmsAddOrientedBox(sm *mstmsSubmesh, center, ux, uy, uz mstmsVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ex := ux.norm().mul(sx * 0.5)
	ey := uy.norm().mul(sy * 0.5)
	ez := uz.norm().mul(sz * 0.5)

	p := func(ax, ay, az float64) mstmsVec3 {
		return center.add(ex.mul(ax)).add(ey.mul(ay)).add(ez.mul(az))
	}

	sm.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, sx, sy)
	sm.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, sx, sy)
	sm.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, sz, sy)
	sm.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, sz, sy)
	sm.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, sx, sz)
	sm.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, sx, sz)
}

func mstmsOrthoBasis(axis mstmsVec3) (mstmsVec3, mstmsVec3) {
	a := axis.norm()
	ref := mstmsV3(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mstmsV3(1, 0, 0)
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

func mstmsAddCylinder(sm *mstmsSubmesh, p0, p1 mstmsVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.mul(1.0 / length)
	u, v := mstmsOrthoBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		normal := radial.add(dir.mul(slope)).norm()
		ring0[i] = sm.addVertex(p0.add(radial.mul(r0)), normal, t, 0)
		ring1[i] = sm.addVertex(p1.add(radial.mul(r1)), normal, t, length)
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capStart && r0 > 1e-6 {
		nStart := dir.mul(-1)
		cIdx := sm.addVertex(p0, nStart, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			capRing[i] = sm.addVertex(p0.add(radial.mul(r0)), nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(cIdx, capRing[next], capRing[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		nEnd := dir
		cIdx := sm.addVertex(p1, nEnd, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			capRing[i] = sm.addVertex(p1.add(radial.mul(r1)), nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

func mstmsAddTorus(sm *mstmsSubmesh, center, axis mstmsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	nAxis := axis.norm()
	u, v := mstmsOrthoBasis(nAxis)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := u.mul(ca).add(v.mul(sa))
		ringCenter := center.add(radial.mul(majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			norm := radial.mul(cb).add(nAxis.mul(sb)).norm()
			pos := ringCenter.add(norm.mul(minorR))
			grid[i][j] = sm.addVertex(pos, norm, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sm.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mstmsAddEllipsoid(sm *mstmsSubmesh, center mstmsVec3, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}

	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cp * ct * rx
			py := sp * ry
			pz := cp * st * rz
			nx := (cp * ct) / rx
			ny := sp / ry
			nz := (cp * st) / rz
			n := mstmsV3(nx, ny, nz).norm()
			grid[i][j] = sm.addVertex(center.add(mstmsV3(px, py, pz)), n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			sm.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// --- Hull lofting ---

type mstmsHullStation struct {
	z         float64
	halfBeam  float64
	keelY     float64
	waterY    float64
	deckY     float64
	flatFloor float64 // fraction of halfBeam that is flat at keel
}

// mstmsBuildLoftedHull builds a symmetric multi-station ship hull split at the waterline
// into hullLower (keel to waterline) and hullUpper (waterline to deck), plus a deck cap.
func mstmsBuildLoftedHull(ms *mstmsMeshSet, stations []mstmsHullStation, rubRailSm *mstmsSubmesh, rubRailR float64) {
	if len(stations) < 2 {
		return
	}
	// Build lower hull sides (keel -> chine -> waterline) and bottom, then upper hull (waterline -> deck).
	for i := 0; i < len(stations)-1; i++ {
		s0, s1 := stations[i], stations[i+1]
		u0 := float64(i) / float64(len(stations)-1)
		u1 := float64(i+1) / float64(len(stations)-1)

		// Profile points on +X side: 0=keel center, 1=bilge/chine, 2=waterline, 3=deck gunwale.
		pt := func(s mstmsHullStation, side float64) (mstmsVec3, mstmsVec3, mstmsVec3, mstmsVec3) {
			b := s.halfBeam
			pKeel := mstmsV3(side*b*s.flatFloor, s.keelY, s.z)
			pChine := mstmsV3(side*b*0.86, s.keelY+(s.waterY-s.keelY)*0.32, s.z)
			pWater := mstmsV3(side*b*0.97, s.waterY, s.z)
			pDeck := mstmsV3(side*b, s.deckY, s.z)
			return pKeel, pChine, pWater, pDeck
		}

		k0R, c0R, w0R, d0R := pt(s0, 1)
		k1R, c1R, w1R, d1R := pt(s1, 1)
		k0L, c0L, w0L, d0L := pt(s0, -1)
		k1L, c1L, w1L, d1L := pt(s1, -1)

		// Bottom keel strip (outward normal -Y)
		ms.hullLower.addFlatQuad(k0L, k0R, k1R, k1L, u0, 0, u1, 1)

		// Starboard (+X) lower & upper hull
		ms.hullLower.addFlatQuad(k0R, c0R, c1R, k1R, u0, 0, u1, 0.5)
		ms.hullLower.addFlatQuad(c0R, w0R, w1R, c1R, u0, 0.5, u1, 1.0)
		ms.hullUpper.addFlatQuad(w0R, d0R, d1R, w1R, u0, 0, u1, 1)

		// Port (-X) lower & upper hull (reversed winding for -X outward normal)
		ms.hullLower.addFlatQuad(c0L, k0L, k1L, c1L, u0, 0, u1, 0.5)
		ms.hullLower.addFlatQuad(w0L, c0L, c1L, w1L, u0, 0.5, u1, 1.0)
		ms.hullUpper.addFlatQuad(d0L, w0L, w1L, d1L, u0, 0, u1, 1)

		// Deck surface (+Y outward normal)
		ms.deck.addFlatQuad(d0L, d1L, d1R, d0R, u0, 0, u1, 1)

		// Rub rail along gunwale
		if rubRailSm != nil && rubRailR > 1e-4 {
			mstmsAddCylinder(rubRailSm, d0R, d1R, rubRailR, rubRailR, 6, i == 0, i == len(stations)-2)
			mstmsAddCylinder(rubRailSm, d0L, d1L, rubRailR, rubRailR, 6, i == 0, i == len(stations)-2)
		}
	}

	// Cap stern transom (stations[0]) and bow stem (stations[last]) if beam > 0.
	capEnd := func(s mstmsHullStation, isBow bool) {
		if s.halfBeam < 0.02 {
			return
		}
		b := s.halfBeam
		kR := mstmsV3(b*s.flatFloor, s.keelY, s.z)
		kL := mstmsV3(-b*s.flatFloor, s.keelY, s.z)
		wR := mstmsV3(b*0.97, s.waterY, s.z)
		wL := mstmsV3(-b*0.97, s.waterY, s.z)
		dR := mstmsV3(b, s.deckY, s.z)
		dL := mstmsV3(-b, s.deckY, s.z)
		if isBow {
			ms.hullLower.addFlatQuad(kL, kR, wR, wL, 0, 0, 1, 1)
			ms.hullUpper.addFlatQuad(wL, wR, dR, dL, 0, 0, 1, 1)
		} else {
			ms.hullLower.addFlatQuad(kR, kL, wL, wR, 0, 0, 1, 1)
			ms.hullUpper.addFlatQuad(wR, wL, dL, dR, 0, 0, 1, 1)
		}
	}
	capEnd(stations[0], false)
	capEnd(stations[len(stations)-1], true)
}

// --- Shared architectural & maritime components ---

// mstmsAddSmokestack builds a vintage steamship funnel with base collar, decorative bands,
// flared crown ring with serrated iron crown points, and an exterior steam exhaust pipe.
func mstmsAddSmokestack(ms *mstmsMeshSet, base mstmsVec3, radius, height, rakeZ float64, bandSm *mstmsSubmesh, bodySm *mstmsSubmesh, withCrown bool) {
	top := mstmsV3(base.x, base.y+height, base.z+rakeZ)
	dir := top.sub(base).norm()

	// Base iron collar
	collarTop := base.add(dir.mul(height * 0.12))
	mstmsAddCylinder(ms.iron, base, collarTop, radius*1.24, radius*1.08, 16, true, true)

	// Main chimney shaft
	mstmsAddCylinder(bodySm, base, top, radius, radius*0.95, 18, false, false)

	// Inner dark bore lip
	mstmsAddTorus(ms.iron, top, dir, radius*0.94, radius*0.09, 18, 6)

	// Decorative painted/brass bands
	for _, frac := range []float64{0.62, 0.78} {
		p0 := base.add(dir.mul(height * (frac - 0.045)))
		p1 := base.add(dir.mul(height * (frac + 0.045)))
		mstmsAddCylinder(bandSm, p0, p1, radius*1.02, radius*1.02, 18, false, false)
	}

	// Flared Victorian crown ring & serrated tips
	if withCrown {
		crownBase := base.add(dir.mul(height * 0.90))
		crownTop := top.add(dir.mul(height * 0.04))
		mstmsAddCylinder(ms.iron, crownBase, crownTop, radius*0.97, radius*1.26, 18, false, false)
		mstmsAddTorus(bandSm, crownBase, dir, radius*1.02, radius*0.06, 18, 6)
		mstmsAddTorus(bandSm, crownTop, dir, radius*1.24, radius*0.055, 18, 6)

		u, v := mstmsOrthoBasis(dir)
		teeth := 12
		for i := 0; i < teeth; i++ {
			ang := float64(i) / float64(teeth) * 2.0 * math.Pi
			radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			tBase := crownTop.add(radial.mul(radius * 1.24))
			tTip := tBase.add(dir.mul(radius * 0.65)).add(radial.mul(radius * 0.14))
			mstmsAddCylinder(ms.iron, tBase, tTip, radius*0.14, radius*0.02, 4, true, true)
		}
	}

	// Exterior vertical steam exhaust pipe & brass whistle
	pipeOff := mstmsV3(0, 0, -radius*1.12)
	pipeBase := base.add(pipeOff)
	pipeTop := base.add(dir.mul(height * 0.82)).add(pipeOff)
	mstmsAddCylinder(ms.copper, pipeBase, pipeTop, radius*0.13, radius*0.11, 8, true, true)
	mstmsAddCylinder(ms.brass, pipeTop, pipeTop.add(dir.mul(radius*0.42)), radius*0.16, radius*0.14, 8, true, true)
}

// mstmsAddPaddlewheel builds a spoked vintage paddlewheel centered at center with axle along X.
func mstmsAddPaddlewheel(ms *mstmsMeshSet, center mstmsVec3, radius, wheelWidth float64, numFloats int, spinRad float64) {
	if numFloats < 6 {
		numFloats = 6
	}
	halfW := wheelWidth * 0.5
	axleL := mstmsV3(center.x-halfW*1.16, center.y, center.z)
	axleR := mstmsV3(center.x+halfW*1.16, center.y, center.z)

	// Heavy iron axle shaft & brass end bearings
	mstmsAddCylinder(ms.iron, axleL, axleR, radius*0.11, radius*0.11, 12, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(center.x-halfW*1.18, center.y, center.z), mstmsV3(center.x-halfW*1.04, center.y, center.z), radius*0.16, radius*0.16, 10, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(center.x+halfW*1.04, center.y, center.z), mstmsV3(center.x+halfW*1.18, center.y, center.z), radius*0.16, radius*0.16, 10, true, true)

	// Ring planes along X (outer pair + center ring for wide sternwheels)
	ringXs := []float64{-halfW * 0.88, halfW * 0.88}
	if wheelWidth > radius*1.4 {
		ringXs = []float64{-halfW * 0.88, 0, halfW * 0.88}
	}

	for _, rx := range ringXs {
		rc := mstmsV3(center.x+rx, center.y, center.z)
		// Hub flange
		mstmsAddCylinder(ms.iron, mstmsV3(rc.x-radius*0.05, rc.y, rc.z), mstmsV3(rc.x+radius*0.05, rc.y, rc.z), radius*0.24, radius*0.24, 12, true, true)
		// Concentric rims (inner & outer)
		mstmsAddTorus(ms.paddle, rc, mstmsV3(1, 0, 0), radius*0.58, radius*0.036, 20, 6)
		mstmsAddTorus(ms.paddle, rc, mstmsV3(1, 0, 0), radius*0.92, radius*0.042, 24, 6)
	}

	// Radial spokes & timber/crimson paddle floats rotated by spinRad
	for i := 0; i < numFloats; i++ {
		ang := spinRad + float64(i)/float64(numFloats)*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mstmsV3(0, sa, ca)
		tangent := mstmsV3(0, ca, -sa)

		// Spokes on each ring plane
		for _, rx := range ringXs {
			p0 := mstmsV3(center.x+rx, center.y, center.z).add(radial.mul(radius * 0.16))
			p1 := mstmsV3(center.x+rx, center.y, center.z).add(radial.mul(radius * 0.96))
			mstmsAddCylinder(ms.paddle, p0, p1, radius*0.034, radius*0.028, 6, true, true)
		}

		// Paddle float blade spanning across the wheel width
		bladeCenter := center.add(radial.mul(radius * 0.86))
		bladeThickness := math.Max(0.05, radius*0.055)
		bladeDepth := radius * 0.24
		mstmsAddOrientedBox(ms.paddle, bladeCenter, mstmsV3(1, 0, 0), radial, tangent, wheelWidth, bladeDepth, bladeThickness)

		// Iron clamp brackets on the blade
		for _, rx := range ringXs {
			clampCenter := mstmsV3(center.x+rx, center.y, center.z).add(radial.mul(radius * 0.86))
			mstmsAddOrientedBox(ms.iron, clampCenter, mstmsV3(1, 0, 0), radial, tangent, radius*0.07, bladeDepth*1.04, bladeThickness*1.35)
		}
	}
}

// mstmsAddPropeller builds a 3-blade brass marine propeller centered at center with shaft along Z.
func mstmsAddPropeller(ms *mstmsMeshSet, center mstmsVec3, radius float64, spinRad float64) {
	// Shaft & conical hub
	mstmsAddCylinder(ms.brass, mstmsV3(center.x, center.y, center.z+radius*1.4), mstmsV3(center.x, center.y, center.z-radius*0.25), radius*0.15, radius*0.18, 12, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(center.x, center.y, center.z-radius*0.25), mstmsV3(center.x, center.y, center.z-radius*0.65), radius*0.18, radius*0.03, 12, true, true)

	// 3 pitched brass blades
	const numBlades = 3
	for i := 0; i < numBlades; i++ {
		ang := spinRad + float64(i)/float64(numBlades)*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mstmsV3(ca, sa, 0)
		tangent := mstmsV3(-sa, ca, 0)
		// Pitch blade ~32 deg into Z
		pitch := 0.56
		bladeChord := tangent.mul(math.Cos(pitch)).add(mstmsV3(0, 0, math.Sin(pitch))).norm()
		bladeNormal := radial.cross(bladeChord).norm()

		bladeCenter := center.add(radial.mul(radius * 0.56))
		mstmsAddOrientedBox(ms.brass, bladeCenter, radial, bladeChord, bladeNormal, radius*0.82, radius*0.34, radius*0.065)
	}
}

// mstmsAddBalustradeSpan builds a deck railing segment with top rail, bottom rail, end posts, and balusters.
func mstmsAddBalustradeSpan(railSm, postSm *mstmsSubmesh, p0, p1 mstmsVec3, height, postR, spacing float64) {
	diff := p1.sub(p0)
	horiz := mstmsV3(diff.x, 0, diff.z)
	dist := horiz.len()
	if dist < 0.08 {
		return
	}
	// End newel posts
	mstmsAddCylinder(postSm, p0, mstmsV3(p0.x, p0.y+height*1.04, p0.z), postR*1.25, postR*1.15, 6, true, true)
	mstmsAddCylinder(postSm, p1, mstmsV3(p1.x, p1.y+height*1.04, p1.z), postR*1.25, postR*1.15, 6, true, true)

	// Top handrail and lower rail
	mstmsAddCylinder(railSm, mstmsV3(p0.x, p0.y+height, p0.z), mstmsV3(p1.x, p1.y+height, p1.z), postR*1.1, postR*1.1, 6, true, true)
	mstmsAddCylinder(railSm, mstmsV3(p0.x, p0.y+height*0.16, p0.z), mstmsV3(p1.x, p1.y+height*0.16, p1.z), postR*0.75, postR*0.75, 6, true, true)

	// Intermediate balusters
	count := int(math.Floor(dist / spacing))
	if count < 1 {
		count = 1
	}
	for i := 1; i < count; i++ {
		t := float64(i) / float64(count)
		b := p0.add(diff.mul(t))
		mstmsAddCylinder(railSm, mstmsV3(b.x, b.y+height*0.14, b.z), mstmsV3(b.x, b.y+height, b.z), postR*0.62, postR*0.62, 5, true, true)
	}
}

// mstmsAddRectBalustrade wraps an ornate balustrade around a rectangular deck perimeter.
func mstmsAddRectBalustrade(railSm, postSm *mstmsSubmesh, cx, deckY, cz, halfW, halfD, height, postR, spacing float64, openBow, openStern bool) {
	fl := mstmsV3(cx-halfW, deckY, cz+halfD)
	fr := mstmsV3(cx+halfW, deckY, cz+halfD)
	bl := mstmsV3(cx-halfW, deckY, cz-halfD)
	br := mstmsV3(cx+halfW, deckY, cz-halfD)

	mstmsAddBalustradeSpan(railSm, postSm, bl, fl, height, postR, spacing)
	mstmsAddBalustradeSpan(railSm, postSm, br, fr, height, postR, spacing)
	if !openBow {
		mstmsAddBalustradeSpan(railSm, postSm, fl, fr, height, postR, spacing)
	}
	if !openStern {
		mstmsAddBalustradeSpan(railSm, postSm, bl, br, height, postR, spacing)
	}
}

// mstmsAddLantern adds a brass-caged deck lantern with a glowing globe.
func mstmsAddLantern(ms *mstmsMeshSet, pos mstmsVec3, scale float64) {
	// Brass base & top cap
	mstmsAddCylinder(ms.brass, mstmsV3(pos.x, pos.y, pos.z), mstmsV3(pos.x, pos.y+0.08*scale, pos.z), 0.10*scale, 0.08*scale, 8, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(pos.x, pos.y+0.26*scale, pos.z), mstmsV3(pos.x, pos.y+0.35*scale, pos.z), 0.11*scale, 0.03*scale, 8, true, true)
	// Glowing glass globe
	mstmsAddEllipsoid(ms.glow, mstmsV3(pos.x, pos.y+0.17*scale, pos.z), 0.075*scale, 0.10*scale, 0.075*scale, 6, 8)
	// 4 brass cage bars
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ox, oz := math.Cos(ang)*0.085*scale, math.Sin(ang)*0.085*scale
		mstmsAddCylinder(ms.brass, mstmsV3(pos.x+ox, pos.y+0.07*scale, pos.z+oz), mstmsV3(pos.x+ox, pos.y+0.27*scale, pos.z+oz), 0.012*scale, 0.012*scale, 4, true, true)
	}
}

// mstmsAddPorthole adds a brass-rimmed circular porthole on a hull side (normal along +X or -X).
func mstmsAddPorthole(ms *mstmsMeshSet, center mstmsVec3, radius float64, sideSign float64) {
	axis := mstmsV3(sideSign, 0, 0)
	mstmsAddTorus(ms.brass, center, axis, radius, radius*0.22, 12, 5)
	// Recessed glass/glow pane
	p0 := center.add(axis.mul(-radius * 0.05))
	p1 := center.add(axis.mul(radius * 0.08))
	mstmsAddCylinder(ms.glow, p0, p1, radius*0.86, radius*0.86, 10, false, true)
}

// mstmsAddPilothouse builds a glazed pilothouse with cornice roof, ship's wheel, brass bell, and bow searchlight.
func mstmsAddPilothouse(ms *mstmsMeshSet, cx, baseY, cz, w, h, d float64) {
	// Lower wainscoted wooden cabin base
	lowerH := h * 0.44
	mstmsAddBox(ms.cabin, cx, baseY+lowerH*0.5, cz, w, lowerH, d)

	// Upper glazed window band: mullions + recessed glow/glass panes
	winBase := baseY + lowerH
	winH := h * 0.44
	inset := math.Min(w, d) * 0.05
	mstmsAddBox(ms.glow, cx, winBase+winH*0.5, cz, w-inset*2, winH*0.92, d-inset*2)
	// Outer dark glass sheen frame panels
	mstmsAddBox(ms.glass, cx, winBase+winH*0.5, cz+d*0.5-inset*0.5, w*0.86, winH*0.88, inset*0.5)
	mstmsAddBox(ms.glass, cx, winBase+winH*0.5, cz-d*0.5+inset*0.5, w*0.86, winH*0.88, inset*0.5)

	// Corner & intermediate window mullions
	postR := math.Max(0.04, math.Min(w, d)*0.032)
	for _, sx := range []float64{-0.5, 0, 0.5} {
		for _, sz := range []float64{-0.5, 0.5} {
			px := cx + sx*w*0.96
			pz := cz + sz*d*0.96
			mstmsAddCylinder(ms.trim, mstmsV3(px, winBase, pz), mstmsV3(px, winBase+winH, pz), postR, postR, 6, true, true)
		}
	}
	for _, sx := range []float64{-0.5, 0.5} {
		px := cx + sx*w*0.96
		mstmsAddCylinder(ms.trim, mstmsV3(px, winBase, cz), mstmsV3(px, winBase+winH, cz), postR, postR, 6, true, true)
	}

	// Overhanging cornice roof + domed crown + brass finial
	roofY := winBase + winH
	roofH := h * 0.12
	mstmsAddBox(ms.trim, cx, roofY+roofH*0.5, cz, w*1.16, roofH, d*1.16)
	mstmsAddBox(ms.cabin, cx, roofY+roofH*1.25, cz, w*0.92, roofH*0.65, d*0.92)
	mstmsAddCylinder(ms.brass, mstmsV3(cx, roofY+roofH*1.5, cz), mstmsV3(cx, roofY+roofH*1.5+h*0.32, cz), postR*0.9, postR*0.25, 8, true, true)
	mstmsAddEllipsoid(ms.brass, mstmsV3(cx, roofY+roofH*1.5+h*0.34, cz), postR*1.6, postR*1.6, postR*1.6, 6, 8)

	// Ship's wheel inside/forward of pilothouse (brass rim + spokes)
	wheelR := math.Min(w, h) * 0.22
	wheelCenter := mstmsV3(cx, winBase+winH*0.42, cz+d*0.24)
	mstmsAddCylinder(ms.cabin, mstmsV3(cx, baseY+lowerH*0.4, wheelCenter.z-wheelR*0.4), mstmsV3(cx, wheelCenter.y, wheelCenter.z-wheelR*0.4), wheelR*0.24, wheelR*0.18, 8, true, true)
	mstmsAddTorus(ms.brass, wheelCenter, mstmsV3(0, 0, 1), wheelR, wheelR*0.11, 14, 5)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		sp := mstmsV3(math.Cos(ang), math.Sin(ang), 0)
		mstmsAddCylinder(ms.brass, wheelCenter, wheelCenter.add(sp.mul(wheelR*1.24)), wheelR*0.05, wheelR*0.04, 5, true, true)
	}

	// Brass ship's bell mounted on a yoke at the pilothouse bow
	bellY := roofY + roofH*0.2
	bellZ := cz + d*0.5 + math.Max(0.14, d*0.12)
	bellS := math.Max(0.12, math.Min(w, h)*0.11)
	mstmsAddCylinder(ms.iron, mstmsV3(cx, bellY, cz+d*0.48), mstmsV3(cx, bellY, bellZ+bellS*0.2), bellS*0.18, bellS*0.15, 6, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(cx, bellY-bellS*0.1, bellZ), mstmsV3(cx, bellY-bellS*1.15, bellZ), bellS*0.32, bellS*0.78, 12, true, true)
	mstmsAddEllipsoid(ms.brass, mstmsV3(cx, bellY-bellS*1.12, bellZ), bellS*0.22, bellS*0.22, bellS*0.22, 5, 6)

	// Bow searchlight perched atop the pilothouse roof
	slY := roofY + roofH*1.6 + bellS*0.9
	slZ := cz + d*0.38
	slR := math.Max(0.11, math.Min(w, h)*0.12)
	mstmsAddCylinder(ms.brass, mstmsV3(cx, roofY+roofH*1.4, slZ), mstmsV3(cx, slY, slZ), slR*0.26, slR*0.22, 8, true, true)
	mstmsAddCylinder(ms.brass, mstmsV3(cx, slY, slZ-slR*0.9), mstmsV3(cx, slY, slZ+slR*0.9), slR*0.85, slR*1.05, 12, true, false)
	mstmsAddEllipsoid(ms.glow, mstmsV3(cx, slY, slZ+slR*0.86), slR*0.92, slR*0.92, slR*0.28, 6, 10)
}

// mstmsAddLifeboatAndDavits builds a double-ended wooden lifeboat slung in two curved iron davits.
func mstmsAddLifeboatAndDavits(ms *mstmsMeshSet, cx, deckY, cz, boatLen, boatBeam, sideSign float64) {
	boatH := boatBeam * 0.48
	boatY := deckY + boatH*1.25

	// Sculpted double-ended hull using 5 longitudinal segments
	zs := []float64{-0.5, -0.32, 0, 0.32, 0.5}
	ws := []float64{0.04, 0.42, 0.5, 0.42, 0.04}
	for i := 0; i < len(zs)-1; i++ {
		z0, z1 := cz+zs[i]*boatLen, cz+zs[i+1]*boatLen
		w0, w1 := ws[i]*boatBeam, ws[i+1]*boatBeam
		yBot := boatY - boatH*0.5
		yTop := boatY + boatH*0.5

		// Starboard & port hull walls + bottom + canvas cover
		ms.cabin.addFlatQuad(mstmsV3(cx+w0*0.5, yBot, z0), mstmsV3(cx+w0, yTop, z0), mstmsV3(cx+w1, yTop, z1), mstmsV3(cx+w1*0.5, yBot, z1), 0, 0, 1, 1)
		ms.cabin.addFlatQuad(mstmsV3(cx-w0, yTop, z0), mstmsV3(cx-w0*0.5, yBot, z0), mstmsV3(cx-w1*0.5, yBot, z1), mstmsV3(cx-w1, yTop, z1), 0, 0, 1, 1)
		ms.cabin.addFlatQuad(mstmsV3(cx-w0*0.5, yBot, z0), mstmsV3(cx+w0*0.5, yBot, z0), mstmsV3(cx+w1*0.5, yBot, z1), mstmsV3(cx-w1*0.5, yBot, z1), 0, 0, 1, 1)
		ms.canvas.addFlatQuad(mstmsV3(cx-w0, yTop, z0), mstmsV3(cx-w1, yTop, z1), mstmsV3(cx+w1, yTop, z1), mstmsV3(cx+w0, yTop, z0), 0, 0, 1, 1)
	}

	// Curved iron davit pair fore & aft of the lifeboat
	davitR := math.Max(0.035, boatBeam*0.045)
	inboardX := cx - sideSign*boatBeam*0.48
	for _, dz := range []float64{-boatLen * 0.46, boatLen * 0.46} {
		z := cz + dz
		p0 := mstmsV3(inboardX, deckY, z)
		p1 := mstmsV3(inboardX, deckY+boatH*2.2, z)
		p2 := mstmsV3(cx, deckY+boatH*2.65, z)
		mstmsAddCylinder(ms.iron, p0, p1, davitR*1.15, davitR, 6, true, true)
		mstmsAddCylinder(ms.iron, p1, p2, davitR, davitR*0.85, 6, true, true)
		// Rigging fall down to boat bow/stern
		mstmsAddCylinder(ms.trim, p2, mstmsV3(cx, boatY+boatH*0.4, z), davitR*0.35, davitR*0.35, 4, true, true)
	}
}

// mstmsAddCabinWindowRow adds evenly spaced framed glowing cabin windows along a wall.
func mstmsAddCabinWindowRow(ms *mstmsMeshSet, xWall, yCenter, zStart, zEnd, winW, winH, normalSign float64, count int) {
	if count < 1 {
		return
	}
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		z := zStart + (zEnd-zStart)*t
		// Outer trim frame
		mstmsAddBox(ms.trim, xWall+normalSign*0.025, yCenter, z, 0.06, winH*1.14, winW*1.14)
		// Glowing window pane
		mstmsAddBox(ms.glow, xWall+normalSign*0.045, yCenter, z, 0.04, winH*0.88, winW*0.88)
	}
}

// --- Style 1: Mississippi Sternwheel Riverboat ---

func mstmsBuildRiverboat(ms *mstmsMeshSet, opts mstmsOptions, rng *mstmsRNG) {
	W, L, H := opts.width, opts.depth, opts.height
	halfW := W * 0.5
	spinRad := opts.spin * math.Pi / 180.0

	// Hull proportions (shallow-draft broad flat-bottom riverboat hull)
	hullH := math.Max(0.95, H*0.14)
	waterY := hullH * 0.42
	deck1Y := hullH

	// Hull spans from stern fantail (-0.42*L) to bow (+0.50*L), leaving aft room for the stern paddlewheel.
	hullStartZ := -L * 0.40
	hullEndZ := L * 0.50
	hullSpan := hullEndZ - hullStartZ
	stations := []mstmsHullStation{
		{z: hullStartZ, halfBeam: halfW * 0.84, keelY: 0.08, waterY: waterY, deckY: deck1Y, flatFloor: 0.78},
		{z: hullStartZ + hullSpan*0.18, halfBeam: halfW * 0.96, keelY: 0.0, waterY: waterY, deckY: deck1Y, flatFloor: 0.82},
		{z: hullStartZ + hullSpan*0.50, halfBeam: halfW, keelY: 0.0, waterY: waterY, deckY: deck1Y, flatFloor: 0.84},
		{z: hullStartZ + hullSpan*0.76, halfBeam: halfW * 0.92, keelY: 0.04, waterY: waterY, deckY: deck1Y + hullH*0.08, flatFloor: 0.72},
		{z: hullStartZ + hullSpan*0.92, halfBeam: halfW * 0.50, keelY: hullH * 0.24, waterY: waterY + hullH*0.08, deckY: deck1Y + hullH*0.16, flatFloor: 0.35},
		{z: hullEndZ, halfBeam: halfW * 0.08, keelY: hullH * 0.52, waterY: waterY + hullH*0.24, deckY: deck1Y + hullH*0.22, flatFloor: 0.05},
	}
	mstmsBuildLoftedHull(ms, stations, ms.trim, math.Max(0.06, W*0.012))

	// Deck 1 (Main / Boiler Deck) cabin & perimeter stanchions
	d1H := H * 0.20
	deck2Y := deck1Y + d1H
	cabin1W := W * 0.70
	cabin1L := hullSpan * 0.64
	cabin1Z := hullStartZ + hullSpan*0.44
	mstmsAddBox(ms.cabin, 0, deck1Y+d1H*0.5, cabin1Z, cabin1W, d1H, cabin1L)
	mstmsAddCabinWindowRow(ms, cabin1W*0.5, deck1Y+d1H*0.55, cabin1Z-cabin1L*0.44, cabin1Z+cabin1L*0.44, cabin1L*0.06, d1H*0.46, 1, 7)
	mstmsAddCabinWindowRow(ms, -cabin1W*0.5, deck1Y+d1H*0.55, cabin1Z-cabin1L*0.44, cabin1Z+cabin1L*0.44, cabin1L*0.06, d1H*0.46, -1, 7)

	// Main deck support columns around the promenade
	colR := math.Max(0.055, W*0.011)
	promW := W * 0.96
	promL := hullSpan * 0.80
	promZ := hullStartZ + hullSpan*0.44
	for i := 0; i <= 6; i++ {
		z := promZ - promL*0.48 + float64(i)/6.0*promL*0.96
		for _, sx := range []float64{-1, 1} {
			mstmsAddCylinder(ms.trim, mstmsV3(sx*promW*0.48, deck1Y, z), mstmsV3(sx*promW*0.48, deck2Y, z), colR, colR*0.92, 6, true, true)
		}
	}

	// Deck 2 (Saloon / Promenade Deck) overhang slab, cabin, ornate balustrade & lanterns
	deckSlab := math.Max(0.14, H*0.016)
	mstmsAddBox(ms.deck, 0, deck2Y+deckSlab*0.5, promZ, promW, deckSlab, promL)
	mstmsAddBox(ms.trim, 0, deck2Y+deckSlab*0.5, promZ, promW*1.02, deckSlab*0.7, promL*1.01)

	d2H := H * 0.19
	deck3Y := deck2Y + deckSlab + d2H
	cabin2W := W * 0.64
	cabin2L := promL * 0.78
	mstmsAddBox(ms.cabin, 0, deck2Y+deckSlab+d2H*0.5, promZ, cabin2W, d2H, cabin2L)
	mstmsAddCabinWindowRow(ms, cabin2W*0.5, deck2Y+deckSlab+d2H*0.54, promZ-cabin2L*0.45, promZ+cabin2L*0.45, cabin2L*0.065, d2H*0.52, 1, 8)
	mstmsAddCabinWindowRow(ms, -cabin2W*0.5, deck2Y+deckSlab+d2H*0.54, promZ-cabin2L*0.45, promZ+cabin2L*0.45, cabin2L*0.065, d2H*0.52, -1, 8)

	// Wraparound ornate balustrade on Saloon Deck
	railH := math.Max(0.65, d2H*0.42)
	mstmsAddRectBalustrade(ms.trim, ms.brass, 0, deck2Y+deckSlab, promZ, promW*0.48, promL*0.48, railH, colR*0.45, 0.42, false, false)

	// Brass deck lanterns on Saloon Deck corners
	lanScale := math.Max(0.7, H*0.09)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mstmsAddLantern(ms, mstmsV3(sx*promW*0.47, deck2Y+deckSlab+railH, promZ+sz*promL*0.47), lanScale)
		}
	}

	// Deck 3 (Texas Deck) overhang slab, cabin & balustrade
	texasW := W * 0.80
	texasL := promL * 0.68
	texasZ := promZ - promL*0.02
	mstmsAddBox(ms.deck, 0, deck3Y+deckSlab*0.5, texasZ, texasW, deckSlab, texasL)
	mstmsAddBox(ms.trim, 0, deck3Y+deckSlab*0.5, texasZ, texasW*1.02, deckSlab*0.65, texasL*1.01)

	d3H := H * 0.14
	pilotBaseY := deck3Y + deckSlab + d3H
	cabin3W := texasW * 0.66
	cabin3L := texasL * 0.72
	mstmsAddBox(ms.cabin, 0, deck3Y+deckSlab+d3H*0.5, texasZ, cabin3W, d3H, cabin3L)
	mstmsAddCabinWindowRow(ms, cabin3W*0.5, deck3Y+deckSlab+d3H*0.52, texasZ-cabin3L*0.42, texasZ+cabin3L*0.42, cabin3L*0.09, d3H*0.54, 1, 5)
	mstmsAddCabinWindowRow(ms, -cabin3W*0.5, deck3Y+deckSlab+d3H*0.52, texasZ-cabin3L*0.42, texasZ+cabin3L*0.42, cabin3L*0.09, d3H*0.54, -1, 5)
	mstmsAddRectBalustrade(ms.trim, ms.brass, 0, deck3Y+deckSlab, texasZ, texasW*0.48, texasL*0.48, railH*0.92, colR*0.42, 0.42, false, false)

	// Roof deck over Texas cabin + glazed Pilothouse
	mstmsAddBox(ms.deck, 0, pilotBaseY+deckSlab*0.4, texasZ, cabin3W*1.12, deckSlab*0.8, cabin3L*1.08)
	pilotW := math.Max(1.4, cabin3W*0.62)
	pilotH := H * 0.18
	pilotD := math.Max(1.5, cabin3L*0.36)
	pilotZ := texasZ + cabin3L*0.14
	mstmsAddPilothouse(ms, 0, pilotBaseY+deckSlab*0.8, pilotZ, pilotW, pilotH, pilotD)

	// Twin tall side-by-side black-iron smokestacks with flared crown rings forward of pilothouse
	stackBaseY := deck2Y + deckSlab
	stackH := math.Max(2.2, H-stackBaseY)
	stackR := math.Max(0.24, W*0.056)
	stackZ := promZ + promL*0.36
	stackSep := W * 0.24
	for _, sx := range []float64{-1, 1} {
		base := mstmsV3(sx*stackSep, stackBaseY, stackZ)
		mstmsAddSmokestack(ms, base, stackR, stackH, -stackH*0.03, ms.brass, ms.iron, true)
		// Diagonal guy-wire stays down to deck
		topTie := mstmsV3(sx*stackSep, stackBaseY+stackH*0.72, stackZ-stackH*0.02)
		mstmsAddCylinder(ms.iron, topTie, mstmsV3(sx*promW*0.46, deck2Y+deckSlab, stackZ+promL*0.12), stackR*0.06, stackR*0.06, 4, true, true)
		mstmsAddCylinder(ms.iron, topTie, mstmsV3(sx*promW*0.46, deck2Y+deckSlab, stackZ-promL*0.18), stackR*0.06, stackR*0.06, 4, true, true)
	}
	// Cross-brace iron tie rod & ornate diamond medallion between the twin funnels
	tieY := stackBaseY + stackH*0.64
	mstmsAddCylinder(ms.iron, mstmsV3(-stackSep, tieY, stackZ-stackH*0.02), mstmsV3(stackSep, tieY, stackZ-stackH*0.02), stackR*0.12, stackR*0.12, 6, true, true)
	mstmsAddEllipsoid(ms.brass, mstmsV3(0, tieY, stackZ-stackH*0.02), stackR*0.55, stackR*0.72, stackR*0.18, 6, 8)

	// Giant crimson stern-mounted paddlewheel held by twin fantail cylinder beams
	wheelR := math.Max(1.0, math.Min(H*0.21, L*0.115))
	wheelW := W * 0.66
	wheelZ := hullStartZ - wheelR*0.82
	wheelY := deck1Y + wheelR*0.22
	for _, sx := range []float64{-1, 1} {
		armX := sx * (wheelW*0.5 + W*0.06)
		mstmsAddOrientedBox(ms.cabin, mstmsV3(armX, wheelY*0.86, (hullStartZ+wheelZ)*0.5), mstmsV3(1, 0, 0), mstmsV3(0, 1, 0), mstmsV3(0, 0, 1), W*0.055, hullH*0.36, math.Abs(wheelZ-hullStartZ)*1.25)
		// Pitman connecting rod from cabin engine to wheel crank
		mstmsAddCylinder(ms.iron, mstmsV3(armX*0.92, wheelY, hullStartZ+0.5), mstmsV3(armX*0.92, wheelY+math.Sin(spinRad)*wheelR*0.28, wheelZ+math.Cos(spinRad)*wheelR*0.28), wheelR*0.045, wheelR*0.045, 6, true, true)
	}
	mstmsAddPaddlewheel(ms, mstmsV3(0, wheelY, wheelZ), wheelR, wheelW, 12, spinRad)

	// Grand bow gangplank slung forward from an A-frame derrick boom
	plankL := math.Max(2.2, L*0.22)
	plankW := math.Max(0.95, W*0.18)
	plankPitch := 0.24 + rng.rangeFloat(-0.04, 0.04)
	pDir := mstmsV3(0, math.Sin(plankPitch), math.Cos(plankPitch)).norm()
	pUp := mstmsV3(0, math.Cos(plankPitch), -math.Sin(plankPitch)).norm()
	plankStart := mstmsV3(0, deck1Y+hullH*0.22, hullEndZ-L*0.05)
	plankCenter := plankStart.add(pDir.mul(plankL * 0.5))
	mstmsAddOrientedBox(ms.deck, plankCenter, mstmsV3(1, 0, 0), pUp, pDir, plankW, 0.12, plankL)
	for _, sx := range []float64{-0.48, 0.48} {
		railStart := plankStart.add(mstmsV3(sx*plankW, 0, 0)).add(pUp.mul(0.55))
		railEnd := railStart.add(pDir.mul(plankL))
		mstmsAddCylinder(ms.trim, railStart, railEnd, 0.035, 0.035, 5, true, true)
	}
	// Bow derrick mast & hoist cables
	boomBase := mstmsV3(0, deck1Y+hullH*0.18, hullEndZ-L*0.12)
	boomTop := mstmsV3(0, deck2Y+d2H*1.25, hullEndZ-L*0.02)
	mstmsAddCylinder(ms.cabin, boomBase, boomTop, W*0.024, W*0.016, 8, true, true)
	mstmsAddCylinder(ms.iron, boomTop, plankStart.add(pDir.mul(plankL*0.78)).add(mstmsV3(-plankW*0.42, 0.1, 0)), 0.02, 0.02, 4, true, true)
	mstmsAddCylinder(ms.iron, boomTop, plankStart.add(pDir.mul(plankL*0.78)).add(mstmsV3(plankW*0.42, 0.1, 0)), 0.02, 0.02, 4, true, true)

	// Bow jackstaff & pennant flag
	flagBase := mstmsV3(0, deck1Y+hullH*0.22, hullEndZ-0.18)
	flagTop := mstmsV3(0, deck1Y+hullH*0.22+H*0.26, hullEndZ-0.12)
	mstmsAddCylinder(ms.brass, flagBase, flagTop, 0.035, 0.02, 6, true, true)
	mstmsAddBox(ms.paddle, 0, flagTop.y-H*0.035, flagTop.z-L*0.032, 0.03, H*0.055, L*0.06)

	// Lifeboats in davits on both sides of Texas deck
	boatL := math.Max(1.6, texasL*0.24)
	boatB := math.Max(0.55, W*0.11)
	for _, sx := range []float64{-1, 1} {
		mstmsAddLifeboatAndDavits(ms, sx*(texasW*0.50+boatB*0.32), deck3Y+deckSlab, texasZ-texasL*0.24, boatL, boatB, sx)
	}
}

// --- Style 2: Victorian Sidewheel Ocean Paddle-Steamer ---

func mstmsBuildPaddleSteamer(ms *mstmsMeshSet, opts mstmsOptions, rng *mstmsRNG) {
	W, L, H := opts.width, opts.depth, opts.height
	halfW := W * 0.5
	spinRad := opts.spin * math.Pi / 180.0

	// Deep dark-iron ocean hull with sharp raked clipper bow & counter stern
	hullH := math.Max(1.6, H*0.22)
	waterY := hullH * 0.46
	deckY := hullH

	stations := []mstmsHullStation{
		{z: -L * 0.50, halfBeam: halfW * 0.18, keelY: hullH * 0.34, waterY: waterY + hullH*0.10, deckY: deckY + hullH*0.08, flatFloor: 0.10},
		{z: -L * 0.36, halfBeam: halfW * 0.68, keelY: 0.06, waterY: waterY, deckY: deckY, flatFloor: 0.38},
		{z: -L * 0.14, halfBeam: halfW * 0.96, keelY: 0.0, waterY: waterY, deckY: deckY, flatFloor: 0.48},
		{z: L * 0.12, halfBeam: halfW, keelY: 0.0, waterY: waterY, deckY: deckY, flatFloor: 0.48},
		{z: L * 0.34, halfBeam: halfW * 0.66, keelY: 0.08, waterY: waterY + hullH*0.04, deckY: deckY + hullH*0.10, flatFloor: 0.28},
		{z: L * 0.50, halfBeam: halfW * 0.05, keelY: hullH * 0.42, waterY: waterY + hullH*0.24, deckY: deckY + hullH*0.24, flatFloor: 0.04},
	}
	mstmsBuildLoftedHull(ms, stations, ms.iron, math.Max(0.07, W*0.011))

	// Brass portholes along both hull sides
	portholeR := math.Max(0.11, hullH*0.07)
	portholeY := waterY + (deckY-waterY)*0.52
	for i := 0; i < 6; i++ {
		z := -L*0.32 + float64(i)/5.0*L*0.64
		// Skip midship paddle box zone
		if math.Abs(z) < L*0.13 {
			continue
		}
		xOff := halfW * (0.94 - 0.16*math.Abs(z/(L*0.5)))
		mstmsAddPorthole(ms, mstmsV3(xOff, portholeY, z), portholeR, 1)
		mstmsAddPorthole(ms, mstmsV3(-xOff, portholeY, z), portholeR, -1)
	}

	// Clipper bowsprit & anchor windlass at bow
	bsBase := mstmsV3(0, deckY+hullH*0.20, L*0.44)
	bsTip := mstmsV3(0, deckY+hullH*0.58, L*0.50+L*0.14)
	mstmsAddCylinder(ms.cabin, bsBase, bsTip, W*0.028, W*0.014, 8, true, true)
	mstmsAddCylinder(ms.iron, mstmsV3(0, waterY+hullH*0.25, L*0.48), bsTip, 0.025, 0.025, 4, true, true)
	// Anchor windlass drum
	mstmsAddCylinder(ms.iron, mstmsV3(-W*0.16, deckY+0.38, L*0.36), mstmsV3(W*0.16, deckY+0.38, L*0.36), 0.22, 0.22, 10, true, true)

	// Main deckhouse & wraparound balustrades
	houseH := H * 0.16
	houseW := W * 0.56
	houseL := L * 0.54
	mstmsAddBox(ms.cabin, 0, deckY+houseH*0.5, -L*0.03, houseW, houseH, houseL)
	mstmsAddCabinWindowRow(ms, houseW*0.5, deckY+houseH*0.56, -L*0.26, L*0.20, houseL*0.045, houseH*0.44, 1, 7)
	mstmsAddCabinWindowRow(ms, -houseW*0.5, deckY+houseH*0.56, -L*0.26, L*0.20, houseL*0.045, houseH*0.44, -1, 7)
	mstmsAddRectBalustrade(ms.trim, ms.iron, 0, deckY+houseH, -L*0.03, houseW*0.48, houseL*0.48, math.Max(0.75, houseH*0.42), 0.03, 0.45, false, false)

	// Midship arched paddle boxes + spoked sidewheels rotated by -spin
	wheelR := math.Max(1.3, math.Min(H*0.22, L*0.115))
	wheelW := math.Max(0.85, W*0.16)
	wheelY := waterY + wheelR*0.28
	for _, sx := range []float64{-1, 1} {
		wx := sx * (halfW + wheelW*0.42)
		// Sponson platform & angled braces
		mstmsAddBox(ms.hullUpper, wx, deckY-0.12, 0, wheelW*1.25, 0.26, wheelR*2.55)
		// Sidewheel inside the housing
		mstmsAddPaddlewheel(ms, mstmsV3(wx, wheelY, 0), wheelR, wheelW*0.86, 10, spinRad)

		// Arched Victorian paddle box housing over top half of wheel
		archSegs := 14
		boxR := wheelR * 1.14
		innerX := sx * (halfW - 0.05)
		outerX := sx * (halfW + wheelW*1.04)
		for i := 0; i < archSegs; i++ {
			a0 := float64(i) / float64(archSegs) * math.Pi
			a1 := float64(i+1) / float64(archSegs) * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0In := mstmsV3(innerX, wheelY+s0*boxR, c0*boxR)
			p1In := mstmsV3(innerX, wheelY+s1*boxR, c1*boxR)
			p0Out := mstmsV3(outerX, wheelY+s0*boxR, c0*boxR)
			p1Out := mstmsV3(outerX, wheelY+s1*boxR, c1*boxR)

			if sx > 0 {
				ms.hullUpper.addFlatQuad(p0In, p0Out, p1Out, p1In, 0, 0, 1, 1)
			} else {
				ms.hullUpper.addFlatQuad(p0Out, p0In, p1In, p1Out, 0, 0, 1, 1)
			}
			// Ornate radial brass trim ribs on outer paddle box face
			if i%2 == 0 {
				mstmsAddCylinder(ms.brass, mstmsV3(outerX+sx*0.03, wheelY, 0), mstmsV3(outerX+sx*0.03, wheelY+s0*boxR*0.98, c0*boxR*0.98), 0.035, 0.035, 5, true, true)
			}
		}
		// Outer semicircular trim arch & decorative hub medallion
		mstmsAddTorus(ms.trim, mstmsV3(outerX+sx*0.02, wheelY+boxR*0.06, 0), mstmsV3(sx, 0, 0), boxR*0.96, 0.06, 20, 6)
		mstmsAddEllipsoid(ms.brass, mstmsV3(outerX+sx*0.05, wheelY, 0), 0.08, wheelR*0.26, wheelR*0.26, 6, 10)
	}

	// Hurricane bridge spanning between the two paddle boxes + glazed Pilothouse
	bridgeY := wheelY + wheelR*1.16
	bridgeW := W + wheelW*1.6
	bridgeD := math.Max(1.6, L*0.09)
	mstmsAddBox(ms.deck, 0, bridgeY, 0, bridgeW, 0.18, bridgeD)
	mstmsAddRectBalustrade(ms.trim, ms.brass, 0, bridgeY+0.09, 0, bridgeW*0.48, bridgeD*0.46, math.Max(0.75, H*0.065), 0.03, 0.45, false, false)

	pilotW := math.Max(1.6, W*0.30)
	pilotH := H * 0.16
	pilotD := math.Max(1.5, bridgeD*0.86)
	mstmsAddPilothouse(ms, 0, bridgeY+0.09, 0, pilotW, pilotH, pilotD)

	// Brass lanterns on hurricane bridge wings
	lanScale := math.Max(0.75, H*0.08)
	mstmsAddLantern(ms, mstmsV3(bridgeW*0.47, bridgeY+0.88, bridgeD*0.42), lanScale)
	mstmsAddLantern(ms, mstmsV3(-bridgeW*0.47, bridgeY+0.88, bridgeD*0.42), lanScale)

	// Twin fore-and-aft tall raked black-iron smokestacks with red/brass bands & flared crowns
	stackBaseY := deckY + houseH
	stackH := math.Max(2.6, H-stackBaseY)
	stackR := math.Max(0.32, W*0.062)
	for _, sz := range []float64{L * 0.12, -L * 0.14} {
		base := mstmsV3(0, stackBaseY, sz)
		mstmsAddSmokestack(ms, base, stackR, stackH, -stackH*0.06, ms.paddle, ms.iron, true)
		topTie := mstmsV3(0, stackBaseY+stackH*0.70, sz-stackH*0.04)
		for _, sx := range []float64{-1, 1} {
			mstmsAddCylinder(ms.iron, topTie, mstmsV3(sx*houseW*0.48, stackBaseY, sz-L*0.04), 0.025, 0.025, 4, true, true)
		}
	}

	// Auxiliary rigging masts (foremast & mainmast) with yards & standing rigging
	mastR := math.Max(0.11, W*0.02)
	for idx, mz := range []float64{L * 0.30, -L * 0.30} {
		mH := H * (0.78 - float64(idx)*0.06 + rng.rangeFloat(-0.02, 0.02))
		mBase := mstmsV3(0, deckY, mz)
		mTop := mstmsV3(0, deckY+mH, mz-mH*0.04)
		mstmsAddCylinder(ms.cabin, mBase, mTop, mastR, mastR*0.42, 10, true, true)
		mstmsAddEllipsoid(ms.brass, mTop, mastR*0.8, mastR*0.8, mastR*0.8, 5, 6)

		// Horizontal yardarms & furled canvas sail bundles
		for _, yf := range []float64{0.52, 0.76} {
			yc := mBase.add(mTop.sub(mBase).mul(yf))
			yardHalf := W * (0.48 - yf*0.20)
			mstmsAddCylinder(ms.cabin, mstmsV3(-yardHalf, yc.y, yc.z), mstmsV3(yardHalf, yc.y, yc.z), mastR*0.52, mastR*0.32, 8, true, true)
			mstmsAddCylinder(ms.canvas, mstmsV3(-yardHalf*0.86, yc.y-mastR*0.6, yc.z+mastR*0.2), mstmsV3(yardHalf*0.86, yc.y-mastR*0.6, yc.z+mastR*0.2), mastR*0.72, mastR*0.52, 8, true, true)
		}

		// Shroud stays to port & starboard hull gunwales
		shroudTop := mBase.add(mTop.sub(mBase).mul(0.84))
		for _, sx := range []float64{-1, 1} {
			mstmsAddCylinder(ms.iron, shroudTop, mstmsV3(sx*halfW*0.76, deckY, mz-L*0.04), 0.02, 0.02, 4, true, true)
		}
	}
	// Forestay & mast-to-mast stay
	mstmsAddCylinder(ms.iron, mstmsV3(0, deckY+H*0.68, L*0.30-H*0.03), bsTip, 0.02, 0.02, 4, true, true)
	mstmsAddCylinder(ms.iron, mstmsV3(0, deckY+H*0.68, L*0.30-H*0.03), mstmsV3(0, deckY+H*0.62, -L*0.30-H*0.03), 0.02, 0.02, 4, true, true)

	// Lifeboats in curved iron davits aft of the paddle boxes
	boatL := math.Max(2.0, L*0.13)
	boatB := math.Max(0.65, W*0.10)
	for _, sx := range []float64{-1, 1} {
		mstmsAddLifeboatAndDavits(ms, sx*(houseW*0.52+boatB*0.36), deckY+houseH, -L*0.22, boatL, boatB, sx)
	}
}

// --- Style 3: Sleek Varnished Mahogany Harbor Steam Launch ---

func mstmsBuildSteamLaunch(ms *mstmsMeshSet, opts mstmsOptions, rng *mstmsRNG) {
	W, L, H := opts.width, opts.depth, opts.height
	halfW := W * 0.5
	spinRad := opts.spin * math.Pi / 180.0

	// Sleek mahogany hull with flared bow & graceful fantail stern
	hullH := math.Max(0.55, H*0.26)
	waterY := hullH * 0.44
	deckY := hullH

	stations := []mstmsHullStation{
		{z: -L * 0.50, halfBeam: halfW * 0.16, keelY: hullH * 0.36, waterY: waterY + hullH*0.08, deckY: deckY + hullH*0.04, flatFloor: 0.12},
		{z: -L * 0.34, halfBeam: halfW * 0.72, keelY: 0.06, waterY: waterY, deckY: deckY, flatFloor: 0.34},
		{z: -L * 0.10, halfBeam: halfW, keelY: 0.0, waterY: waterY, deckY: deckY, flatFloor: 0.42},
		{z: L * 0.18, halfBeam: halfW * 0.92, keelY: 0.02, waterY: waterY, deckY: deckY + hullH*0.06, flatFloor: 0.34},
		{z: L * 0.38, halfBeam: halfW * 0.54, keelY: hullH * 0.16, waterY: waterY + hullH*0.08, deckY: deckY + hullH*0.16, flatFloor: 0.18},
		{z: L * 0.50, halfBeam: halfW * 0.04, keelY: hullH * 0.46, waterY: waterY + hullH*0.26, deckY: deckY + hullH*0.24, flatFloor: 0.04},
	}
	mstmsBuildLoftedHull(ms, stations, ms.brass, math.Max(0.035, W*0.014))

	// Brass stern propeller (rotated by -spin) & mahogany/brass rudder
	propR := math.Max(0.22, math.Min(hullH*0.42, W*0.16))
	mstmsAddPropeller(ms, mstmsV3(0, waterY*0.62, -L*0.45), propR, spinRad)
	mstmsAddBox(ms.brass, 0, waterY*0.68, -L*0.49, 0.04, hullH*0.58, propR*1.1)

	// Mahogany cockpit coaming & wraparound brass deck balustrade
	coamW := W * 0.78
	coamL := L * 0.62
	coamZ := -L * 0.05
	coamH := hullH * 0.34
	for _, sx := range []float64{-1, 1} {
		mstmsAddBox(ms.hullUpper, sx*coamW*0.5, deckY+coamH*0.5, coamZ, 0.09, coamH, coamL)
	}
	mstmsAddBox(ms.hullUpper, 0, deckY+coamH*0.5, coamZ-coamL*0.5, coamW, coamH, 0.09)
	mstmsAddBox(ms.hullUpper, 0, deckY+coamH*0.5, coamZ+coamL*0.5, coamW, coamH, 0.09)

	// Cushioned aft bench seats inside the cockpit
	seatH := coamH * 0.85
	for _, sx := range []float64{-1, 1} {
		mstmsAddBox(ms.paddle, sx*(coamW*0.36), deckY+seatH*0.5, coamZ-coamL*0.22, coamW*0.24, seatH, coamL*0.42)
	}
	mstmsAddBox(ms.paddle, 0, deckY+seatH*0.5, coamZ-coamL*0.40, coamW*0.72, seatH, coamL*0.16)

	// Wraparound brass railing on foredeck & stern
	mstmsAddRectBalustrade(ms.brass, ms.brass, 0, deckY+coamH, coamZ, coamW*0.49, coamL*0.49, math.Max(0.28, H*0.10), 0.022, 0.38, false, false)

	// Compact glazed mahogany pilothouse / forward helm enclosure with brass wheel, bell & searchlight
	pilotW := math.Max(0.9, W*0.46)
	pilotH := math.Max(0.95, H*0.36)
	pilotD := math.Max(1.0, L*0.16)
	pilotZ := coamZ + coamL*0.30
	mstmsAddPilothouse(ms, 0, deckY+0.05, pilotZ, pilotW, pilotH, pilotD)

	// Gleaming brass vertical steam boiler midship + tall copper chimney with flared crown ring
	boilerR := math.Max(0.26, W*0.15)
	boilerH := math.Max(0.85, H*0.34)
	boilerZ := coamZ + coamL*0.02
	// Cast-iron firebox base
	mstmsAddCylinder(ms.iron, mstmsV3(0, deckY, boilerZ), mstmsV3(0, deckY+boilerH*0.24, boilerZ), boilerR*1.08, boilerR*1.04, 16, true, true)
	// Glowing firebox grate peek
	mstmsAddBox(ms.glow, 0, deckY+boilerH*0.12, boilerZ-boilerR*1.02, boilerR*0.65, boilerH*0.14, 0.06)
	// Polished brass boiler barrel & domed steam chest
	mstmsAddCylinder(ms.brass, mstmsV3(0, deckY+boilerH*0.24, boilerZ), mstmsV3(0, deckY+boilerH, boilerZ), boilerR, boilerR, 18, true, true)
	mstmsAddEllipsoid(ms.brass, mstmsV3(0, deckY+boilerH, boilerZ), boilerR*0.98, boilerR*0.48, boilerR*0.98, 8, 16)
	// Copper boiler bands & steam manifold pipe to aft engine block
	for _, bf := range []float64{0.42, 0.78} {
		mstmsAddTorus(ms.copper, mstmsV3(0, deckY+boilerH*bf, boilerZ), mstmsV3(0, 1, 0), boilerR*1.02, boilerR*0.05, 18, 6)
	}
	// Engine cylinder & brass flywheel aft of boiler
	engZ := boilerZ - boilerR*1.9
	mstmsAddBox(ms.iron, 0, deckY+boilerH*0.26, engZ, boilerR*0.95, boilerH*0.52, boilerR*0.95)
	mstmsAddTorus(ms.brass, mstmsV3(boilerR*0.58, deckY+boilerH*0.28, engZ), mstmsV3(1, 0, 0), boilerR*0.44, boilerR*0.07, 14, 5)
	mstmsAddCylinder(ms.copper, mstmsV3(0, deckY+boilerH*0.86, boilerZ-boilerR*0.8), mstmsV3(0, deckY+boilerH*0.50, engZ), boilerR*0.11, boilerR*0.11, 8, true, true)

	// Tall burnished copper chimney rising from the boiler dome up to H
	chimneyBaseY := deckY + boilerH + boilerR*0.32
	chimneyH := math.Max(1.0, H-chimneyBaseY)
	chimneyR := boilerR * 0.36
	mstmsAddSmokestack(ms, mstmsV3(0, chimneyBaseY, boilerZ), chimneyR, chimneyH, -chimneyH*0.04, ms.brass, ms.copper, true)

	// Striped canvas sun awning supported by slender brass stanchions over cockpit
	awningY := deckY + math.Max(1.25, H*0.52)
	awningW := W * 0.88
	awningL := coamL * 0.86
	awningZ := coamZ - coamL*0.06
	stanchionR := math.Max(0.022, W*0.01)
	for i := 0; i <= 3; i++ {
		sz := awningZ - awningL*0.46 + float64(i)/3.0*awningL*0.92
		for _, sx := range []float64{-1, 1} {
			mstmsAddCylinder(ms.brass, mstmsV3(sx*coamW*0.48, deckY+coamH, sz), mstmsV3(sx*awningW*0.48, awningY, sz), stanchionR, stanchionR*0.9, 6, true, true)
		}
	}
	// Gently arched striped awning panels (alternating cream canvas & burgundy/crimson stripes)
	stripeCount := 9
	stripeL := awningL / float64(stripeCount)
	archLift := math.Max(0.12, W*0.07+rng.rangeFloat(-0.01, 0.01))
	for i := 0; i < stripeCount; i++ {
		z0 := awningZ - awningL*0.5 + float64(i)*stripeL
		z1 := z0 + stripeL
		sm := ms.canvas
		if i%2 == 1 {
			sm = ms.paddle
		}
		// Two-slope pitched/cambered awning roof
		pL0, pL1 := mstmsV3(-awningW*0.5, awningY, z0), mstmsV3(-awningW*0.5, awningY, z1)
		pC0, pC1 := mstmsV3(0, awningY+archLift, z0), mstmsV3(0, awningY+archLift, z1)
		pR0, pR1 := mstmsV3(awningW*0.5, awningY, z0), mstmsV3(awningW*0.5, awningY, z1)

		// Top faces (+Y) and thin underside
		sm.addFlatQuad(pL0, pL1, pC1, pC0, 0, 0, 1, 1)
		sm.addFlatQuad(pC0, pC1, pR1, pR0, 0, 0, 1, 1)
		// Scalloped side valances
		valDrop := 0.14
		sm.addFlatQuad(mstmsV3(-awningW*0.5, awningY-valDrop, z0), mstmsV3(-awningW*0.5, awningY-valDrop, z1), pL1, pL0, 0, 0, 1, 1)
		sm.addFlatQuad(pR0, pR1, mstmsV3(awningW*0.5, awningY-valDrop, z1), mstmsV3(awningW*0.5, awningY-valDrop, z0), 0, 0, 1, 1)
	}

	// Compact tender / lifeboat in brass stern chocks or side davit + brass deck lanterns
	lanScale := math.Max(0.45, H*0.16)
	mstmsAddLantern(ms, mstmsV3(-awningW*0.48, awningY-0.24, awningZ+awningL*0.44), lanScale)
	mstmsAddLantern(ms, mstmsV3(awningW*0.48, awningY-0.24, awningZ+awningL*0.44), lanScale)
	mstmsAddLantern(ms, mstmsV3(0, deckY+hullH*0.26, L*0.44), lanScale*1.1)

	// Small tender dinghy slung on starboard side davits
	mstmsAddLifeboatAndDavits(ms, halfW*0.92+W*0.16, deckY, coamZ-coamL*0.28, math.Max(1.1, L*0.18), math.Max(0.40, W*0.18), 1)
}

// --- Material palette & scene assembly ---

type mstmsPalette struct {
	hullLowerColor math3d.Vec4
	hullLowerRough float32
	hullLowerMetal float32

	hullUpperColor math3d.Vec4
	hullUpperRough float32
	hullUpperMetal float32

	deckColor  math3d.Vec4
	cabinColor math3d.Vec4
	trimColor  math3d.Vec4
	trimMetal  float32
	paddleCol  math3d.Vec4
	canvasCol  math3d.Vec4
}

func mstmsPaletteForStyle(style string) mstmsPalette {
	switch style {
	case "paddle":
		return mstmsPalette{
			hullLowerColor: math3d.Vec4{X: 0.42, Y: 0.11, Z: 0.09, W: 1}, // anti-fouling oxide red
			hullLowerRough: 0.65,
			hullLowerMetal: 0.12,
			hullUpperColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1}, // dark riveted Victorian iron
			hullUpperRough: 0.48,
			hullUpperMetal: 0.62,
			deckColor:      math3d.Vec4{X: 0.62, Y: 0.48, Z: 0.31, W: 1}, // weathered teak
			cabinColor:     math3d.Vec4{X: 0.38, Y: 0.23, Z: 0.14, W: 1}, // dark teak deckhouse
			trimColor:      math3d.Vec4{X: 0.88, Y: 0.84, Z: 0.74, W: 1}, // cream trim
			trimMetal:      0.08,
			paddleCol:      math3d.Vec4{X: 0.68, Y: 0.13, Z: 0.11, W: 1}, // crimson wheel & funnel bands
			canvasCol:      math3d.Vec4{X: 0.87, Y: 0.83, Z: 0.72, W: 1}, // sail canvas
		}
	case "launch":
		return mstmsPalette{
			hullLowerColor: math3d.Vec4{X: 0.48, Y: 0.24, Z: 0.14, W: 1}, // burnished copper-oxide bottom
			hullLowerRough: 0.38,
			hullLowerMetal: 0.48,
			hullUpperColor: math3d.Vec4{X: 0.34, Y: 0.13, Z: 0.07, W: 1}, // glossy varnished mahogany
			hullUpperRough: 0.22,
			hullUpperMetal: 0.04,
			deckColor:      math3d.Vec4{X: 0.70, Y: 0.54, Z: 0.34, W: 1}, // laid golden teak
			cabinColor:     math3d.Vec4{X: 0.38, Y: 0.16, Z: 0.09, W: 1}, // polished mahogany
			trimColor:      math3d.Vec4{X: 0.84, Y: 0.72, Z: 0.42, W: 1}, // gilt trim
			trimMetal:      0.45,
			paddleCol:      math3d.Vec4{X: 0.56, Y: 0.10, Z: 0.12, W: 1}, // burgundy awning stripes & cushions
			canvasCol:      math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.82, W: 1}, // cream canvas stripes
		}
	default: // riverboat
		return mstmsPalette{
			hullLowerColor: math3d.Vec4{X: 0.30, Y: 0.14, Z: 0.10, W: 1}, // hull waterline red-brown
			hullLowerRough: 0.72,
			hullLowerMetal: 0.05,
			hullUpperColor: math3d.Vec4{X: 0.93, Y: 0.92, Z: 0.88, W: 1}, // classic Mississippi white
			hullUpperRough: 0.45,
			hullUpperMetal: 0.02,
			deckColor:      math3d.Vec4{X: 0.58, Y: 0.44, Z: 0.29, W: 1}, // timber planked decks
			cabinColor:     math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.89, W: 1}, // white painted timber cabins
			trimColor:      math3d.Vec4{X: 0.88, Y: 0.73, Z: 0.32, W: 1}, // ornate gold/gilt filigree
			trimMetal:      0.52,
			paddleCol:      math3d.Vec4{X: 0.74, Y: 0.12, Z: 0.10, W: 1}, // iconic crimson sternwheel
			canvasCol:      math3d.Vec4{X: 0.90, Y: 0.87, Z: 0.78, W: 1}, // lifeboat covers
		}
	}
}

func mstmsBuildScene(opts mstmsOptions) (*scenemodel.Built, mstmsResult, error) {
	rng := mstmsNewRNG(opts.seed)
	ms := mstmsNewMeshSet()

	switch opts.style {
	case "riverboat":
		mstmsBuildRiverboat(ms, opts, rng)
	case "paddle":
		mstmsBuildPaddleSteamer(ms, opts, rng)
	case "launch":
		mstmsBuildSteamLaunch(ms, opts, rng)
	default:
		return nil, mstmsResult{}, fmt.Errorf("gen mesh steamship: unknown style %q", opts.style)
	}

	// Ground the entire vessel accurately at y = 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		for _, sm := range ms.all() {
			sm.shiftY(-minY)
		}
	}

	pal := mstmsPaletteForStyle(opts.style)

	glowBase := math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.34, W: 1}
	glowEmissive := math3d.Vec3{X: 0, Y: 0, Z: 0}
	if opts.lit {
		glowBase = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.56, W: 1}
		glowEmissive = math3d.Vec3{X: 1.8, Y: 1.25, Z: 0.45}
	}

	type mstmsMatEntry struct {
		sm  *mstmsSubmesh
		mat scenemodel.Material
	}
	entries := []mstmsMatEntry{
		{
			sm: ms.hullLower,
			mat: scenemodel.Material{
				Name:      "steamship_hull_lower",
				BaseColor: pal.hullLowerColor,
				Roughness: pal.hullLowerRough,
				Metallic:  pal.hullLowerMetal,
			},
		},
		{
			sm: ms.hullUpper,
			mat: scenemodel.Material{
				Name:        "steamship_hull_upper",
				DoubleSided: true,
				BaseColor:   pal.hullUpperColor,
				Roughness:   pal.hullUpperRough,
				Metallic:    pal.hullUpperMetal,
			},
		},
		{
			sm: ms.deck,
			mat: scenemodel.Material{
				Name:      "steamship_deck",
				BaseColor: pal.deckColor,
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.cabin,
			mat: scenemodel.Material{
				Name:      "steamship_cabin",
				BaseColor: pal.cabinColor,
				Roughness: 0.52,
				Metallic:  0.03,
			},
		},
		{
			sm: ms.trim,
			mat: scenemodel.Material{
				Name:      "steamship_trim",
				BaseColor: pal.trimColor,
				Roughness: 0.36,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sm: ms.iron,
			mat: scenemodel.Material{
				Name:        "steamship_iron",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1},
				Roughness:   0.54,
				Metallic:    0.78,
			},
		},
		{
			sm: ms.brass,
			mat: scenemodel.Material{
				Name:      "steamship_brass",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.28, W: 1},
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sm: ms.copper,
			mat: scenemodel.Material{
				Name:      "steamship_copper",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.45, Z: 0.26, W: 1},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sm: ms.paddle,
			mat: scenemodel.Material{
				Name:      "steamship_paddle",
				BaseColor: pal.paddleCol,
				Roughness: 0.58,
				Metallic:  0.08,
			},
		},
		{
			sm: ms.canvas,
			mat: scenemodel.Material{
				Name:      "steamship_canvas",
				BaseColor: pal.canvasCol,
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.glass,
			mat: scenemodel.Material{
				Name:      "steamship_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.28, W: 1},
				Roughness: 0.12,
				Metallic:  0.18,
			},
		},
		{
			sm: ms.glow,
			mat: scenemodel.Material{
				Name:      "steamship_glow",
				BaseColor: glowBase,
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive:  glowEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("steamship")
	if err := root.AddChild(node); err != nil {
		return nil, mstmsResult{}, fmt.Errorf("gen mesh steamship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"steamship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "steamship",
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

	rep := mstmsResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Spin:      opts.spin,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstmsCleanVec3(bMin),
		BoundsMax: mstmsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstmsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mstmsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsteamship-*.tmp")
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

func mstmsWriteGLB(outPath string, opts mstmsOptions) (mstmsResult, error) {
	built, rep, err := mstmsBuildScene(opts)
	if err != nil {
		return mstmsResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstmsResult{}, fmt.Errorf("gen mesh steamship: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstmsResult{}, fmt.Errorf("gen mesh steamship: mkdir: %w", err)
	}
	if err := mstmsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstmsResult{}, fmt.Errorf("gen mesh steamship: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
