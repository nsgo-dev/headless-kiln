package meshan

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
	mancDefaultPreset = "admiralty"
	mancDefaultScale  = 1.0
	mancDefaultChain  = true
	mancDefaultStock  = true
	mancDefaultSeed   = int64(1)
)

var MeshanchorCommand = &clikit.Command{
	Name:    "meshanchor",
	Summary: "Generate procedural ship anchor GLBs (admiralty, stockless, grapnel, shipwreck, monument, danforth, oak-stock-admiralty, naval-stockless, four-fluke-grapnel)",
	Define:  mancDefine,
}

type mancOptions struct {
	Preset string
	Scale  float64
	Chain  bool
	Stock  bool
	Finish string
	Seed   int64
}

type mancReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Chain     bool       `json:"chain"`
	Stock     bool       `json:"stock"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mancResult struct {
	clikit.Result
	mancReport
}

func mancDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		chain   bool
		stock   bool
		finish  string
		seed    int64
		asJSON  bool
		own     mshpaFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mancDefaultPreset, "anchor `style`: admiralty, stockless, grapnel, shipwreck, monument, danforth, or one of "+strings.Join(mshpaPresetNames, ", ")+", the stocked iron-and-oak admiralty, the stockless naval cruiser anchor and the heavy four-fluke grapnel, sized by -height, -width and -depth")
	fs.Float64Var(&scale, "scale", mancDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&chain, "chain", mancDefaultChain, "include heavy forged iron anchor chain draped at base")
	fs.BoolVar(&stock, "stock", mancDefaultStock, "include wooden/iron cross-stock bar")
	fs.StringVar(&finish, "finish", "", "metal `finish`: iron, rusted, brass, galvanized, or barnacle; with "+strings.Join(mshpaPresetNames, ", ")+", iron, naval_steel, bronze, rusted, or galvanized (empty uses style default)")
	fs.Int64Var(&seed, "seed", mancDefaultSeed, "deterministic PRNG `seed` for chain drape and weathering detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh anchor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh anchor needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mshpaPresets[presetNorm]; ok {
			return mshpaRun(a, set, mshpaArgs{preset: presetNorm, chain: chain, finish: finish, seed: seed, out: outPath, asJSON: asJSON, own: own})
		}
		for _, name := range mshpaOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(mshpaPresetNames, ", "))
			}
		}
		if !mancValidPreset(presetNorm) {
			return clikit.Usagef("-style must be admiralty, stockless, grapnel, shipwreck, monument, danforth, or %s, got %q", strings.Join(mshpaPresetNames, ", "), preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mancValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be iron, rusted, brass, galvanized, or barnacle, got %q", finish)
		}

		opts := mancOptions{
			Preset: presetNorm,
			Scale:  scale,
			Chain:  chain,
			Stock:  stock,
			Finish: finishNorm,
			Seed:   seed,
		}

		rep, err := mancWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mancResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshanchor"},
			mancReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, chain=%t, stock=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Chain, rep.Stock, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mancValidPreset(p string) bool {
	switch p {
	case "admiralty", "stockless", "grapnel", "shipwreck", "monument", "danforth":
		return true
	default:
		return false
	}
}

func mancValidFinish(f string) bool {
	switch f {
	case "iron", "rusted", "brass", "galvanized", "barnacle":
		return true
	default:
		return false
	}
}

func mancDefaultFinishForPreset(preset string) string {
	switch preset {
	case "shipwreck":
		return "barnacle"
	case "monument":
		return "brass"
	case "danforth":
		return "galvanized"
	default:
		return "iron"
	}
}

type mancVec3 struct {
	x, y, z float64
}

func mancAdd(a, b mancVec3) mancVec3           { return mancVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mancSub(a, b mancVec3) mancVec3           { return mancVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mancScale(a mancVec3, s float64) mancVec3 { return mancVec3{a.x * s, a.y * s, a.z * s} }
func mancDot(a, b mancVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mancCross(a, b mancVec3) mancVec3 {
	return mancVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mancLen(a mancVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mancNorm(a mancVec3) mancVec3 {
	l := mancLen(a)
	if l <= 1e-12 {
		return mancVec3{0, 1, 0}
	}
	return mancVec3{a.x / l, a.y / l, a.z / l}
}
func mancLerp(a, b mancVec3, t float64) mancVec3 {
	return mancVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mancBasisFromAxis(axis mancVec3) (mancVec3, mancVec3, mancVec3) {
	w := mancNorm(axis)
	ref := mancVec3{0, 1, 0}
	if math.Abs(mancDot(w, ref)) > 0.92 {
		ref = mancVec3{1, 0, 0}
	}
	u := mancNorm(mancCross(ref, w))
	v := mancCross(w, u)
	return u, v, w
}

func mancRotX(v mancVec3, rad float64) mancVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mancVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mancRotY(v mancVec3, rad float64) mancVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mancVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mancRotZ(v mancVec3, rad float64) mancVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mancVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mancSubmesh accumulates indexed triangles with unit normals and UVs.
type mancSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mancSubmesh) addVertex(p, n mancVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mancNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mancSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mancSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mancSubmesh) transform(fn func(p, n mancVec3) (mancVec3, mancVec3)) {
	for i := range s.positions {
		p := mancVec3{float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)}
		n := mancVec3{float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)}
		np, nn := fn(p, n)
		nn = mancNorm(nn)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

type mancMaterials struct {
	metal *mancSubmesh
	wood  *mancSubmesh
	chain *mancSubmesh
	rope  *mancSubmesh
	base  *mancSubmesh
}

func mancNewMaterials() *mancMaterials {
	return &mancMaterials{
		metal: &mancSubmesh{},
		wood:  &mancSubmesh{},
		chain: &mancSubmesh{},
		rope:  &mancSubmesh{},
		base:  &mancSubmesh{},
	}
}

func (m *mancMaterials) all() []*mancSubmesh {
	return []*mancSubmesh{m.metal, m.wood, m.chain, m.rope, m.base}
}

// mancRNG is a deterministic SplitMix64 PRNG.
type mancRNG struct {
	state uint64
}

func mancNewRNG(seed int64) *mancRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mancRNG{state: s}
}

func (r *mancRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mancRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mancRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// mancAddBox appends an oriented box centered at center with full extents size.
func mancAddBox(sub *mancSubmesh, center, size mancVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	rot := func(v mancVec3) mancVec3 {
		v = mancRotX(v, rx)
		v = mancRotY(v, ry)
		v = mancRotZ(v, rz)
		return v
	}
	faces := []struct {
		n mancVec3
		v [4]mancVec3
	}{
		{mancVec3{0, 0, 1}, [4]mancVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{mancVec3{0, 0, -1}, [4]mancVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{mancVec3{1, 0, 0}, [4]mancVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{mancVec3{-1, 0, 0}, [4]mancVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{mancVec3{0, 1, 0}, [4]mancVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{mancVec3{0, -1, 0}, [4]mancVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mancNorm(rot(f.n))
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			p := mancAdd(center, rot(f.v[i]))
			idx[i] = sub.addVertex(p, rn, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mancAddTaperedBox appends a tapered rectangular prism from p0 to p1.
func mancAddTaperedBox(sub *mancSubmesh, p0, p1 mancVec3, w0, d0, w1, d1 float64) {
	axis := mancSub(p1, p0)
	if mancLen(axis) <= 1e-9 {
		return
	}
	u, v, w := mancBasisFromAxis(axis)
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	b0 := [4]mancVec3{
		mancAdd(p0, mancAdd(mancScale(u, -hw0), mancScale(v, -hd0))),
		mancAdd(p0, mancAdd(mancScale(u, hw0), mancScale(v, -hd0))),
		mancAdd(p0, mancAdd(mancScale(u, hw0), mancScale(v, hd0))),
		mancAdd(p0, mancAdd(mancScale(u, -hw0), mancScale(v, hd0))),
	}
	b1 := [4]mancVec3{
		mancAdd(p1, mancAdd(mancScale(u, -hw1), mancScale(v, -hd1))),
		mancAdd(p1, mancAdd(mancScale(u, hw1), mancScale(v, -hd1))),
		mancAdd(p1, mancAdd(mancScale(u, hw1), mancScale(v, hd1))),
		mancAdd(p1, mancAdd(mancScale(u, -hw1), mancScale(v, hd1))),
	}

	// Side faces.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		edge1 := mancSub(b0[j], b0[i])
		edge2 := mancSub(b1[i], b0[i])
		n := mancNorm(mancCross(edge1, edge2))
		// Ensure outward normal points away from center axis.
		mid := mancScale(mancAdd(mancAdd(b0[i], b0[j]), mancAdd(b1[i], b1[j])), 0.25)
		center := mancLerp(p0, p1, 0.5)
		if mancDot(n, mancSub(mid, center)) < 0 {
			n = mancScale(n, -1)
		}
		i0 := sub.addVertex(b0[i], n, 0, 0)
		i1 := sub.addVertex(b0[j], n, 1, 0)
		i2 := sub.addVertex(b1[j], n, 1, 1)
		i3 := sub.addVertex(b1[i], n, 0, 1)
		// Check winding against n.
		triN := mancCross(mancSub(b0[j], b0[i]), mancSub(b1[j], b0[i]))
		if mancDot(triN, n) >= 0 {
			sub.addQuad(i0, i1, i2, i3)
		} else {
			sub.addQuad(i0, i3, i2, i1)
		}
	}

	// Bottom cap (-w).
	nBot := mancScale(w, -1)
	cb := [4]uint32{
		sub.addVertex(b0[0], nBot, 0, 0),
		sub.addVertex(b0[3], nBot, 0, 1),
		sub.addVertex(b0[2], nBot, 1, 1),
		sub.addVertex(b0[1], nBot, 1, 0),
	}
	sub.addQuad(cb[0], cb[1], cb[2], cb[3])

	// Top cap (+w).
	ct := [4]uint32{
		sub.addVertex(b1[0], w, 0, 0),
		sub.addVertex(b1[1], w, 1, 0),
		sub.addVertex(b1[2], w, 1, 1),
		sub.addVertex(b1[3], w, 0, 1),
	}
	sub.addQuad(ct[0], ct[1], ct[2], ct[3])
}

// mancAddCylinder appends a tapered cylinder or frustum from p0 to p1.
func mancAddCylinder(sub *mancSubmesh, p0, p1 mancVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mancSub(p1, p0)
	length := mancLen(axis)
	if length <= 1e-9 || segs < 3 {
		return
	}
	u, v, w := mancBasisFromAxis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mancAdd(mancScale(u, ca), mancScale(v, sa))
		n := mancNorm(mancAdd(radial, mancScale(w, slope)))
		q0 := mancAdd(p0, mancScale(radial, r0))
		q1 := mancAdd(p1, mancScale(radial, r1))
		ring0[i] = sub.addVertex(q0, n, t, 0)
		ring1[i] = sub.addVertex(q1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		nBot := mancScale(w, -1)
		cIdx := sub.addVertex(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mancAdd(mancScale(u, ca), mancScale(v, sa))
			capRing[i] = sub.addVertex(mancAdd(p0, mancScale(radial, r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := sub.addVertex(p1, w, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mancAdd(mancScale(u, ca), mancScale(v, sa))
			capRing[i] = sub.addVertex(mancAdd(p1, mancScale(radial, r1)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mancAddSphere appends a UV ellipsoid centered at center.
func mancAddSphere(sub *mancSubmesh, center mancVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mancVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
			n := mancNorm(mancVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)})
			row[i] = sub.addVertex(p, n, u, v)
		}
		grid[j] = row
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := grid[j][i]
			b := grid[j+1][i]
			c := grid[j+1][i+1]
			d := grid[j][i+1]
			if j > 0 {
				sub.addTri(a, d, b)
			}
			if j < rings-1 {
				sub.addTri(b, d, c)
			}
		}
	}
}

// mancAddTorus appends a full torus centered at center around axis.
func mancAddTorus(sub *mancSubmesh, center, axis mancVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, w := mancBasisFromAxis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * tu
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mancAdd(mancScale(u, ct), mancScale(v, st))
		ringCenter := mancAdd(center, mancScale(radDir, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mancNorm(mancAdd(mancScale(radDir, cp), mancScale(w, sp)))
			p := mancAdd(ringCenter, mancScale(n, minorR))
			row[j] = sub.addVertex(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mancAddSweptTube sweeps a circular cross-section along pts with parallel-transport frames.
func mancAddSweptTube(sub *mancSubmesh, pts []mancVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || segs < 4 {
		return
	}
	tangents := make([]mancVec3, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = mancNorm(mancSub(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = mancNorm(mancSub(pts[nPts-1], pts[nPts-2]))
		} else {
			tangents[i] = mancNorm(mancSub(pts[i+1], pts[i-1]))
		}
	}

	uPrev, _, _ := mancBasisFromAxis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		t := tangents[i]
		// Parallel transport uPrev onto plane perpendicular to t.
		u := mancSub(uPrev, mancScale(t, mancDot(uPrev, t)))
		if mancLen(u) < 1e-6 {
			u, _, _ = mancBasisFromAxis(t)
		} else {
			u = mancNorm(u)
		}
		v := mancCross(t, u)
		uPrev = u

		r := radii[i]
		tv := float64(i) / float64(nPts-1)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			tu := float64(s) / float64(segs)
			ang := 2.0 * math.Pi * tu
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mancNorm(mancAdd(mancScale(u, ca), mancScale(v, sa)))
			p := mancAdd(pts[i], mancScale(n, r))
			row[s] = sub.addVertex(p, n, tu, tv)
		}
		rings[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addQuad(rings[i][s], rings[i][s+1], rings[i+1][s+1], rings[i+1][s])
		}
	}

	if capStart && radii[0] > 1e-6 {
		nStart := mancScale(tangents[0], -1)
		cIdx := sub.addVertex(pts[0], nStart, 0.5, 0.5)
		u0, v0, _ := mancBasisFromAxis(tangents[0])
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mancAdd(mancScale(u0, ca), mancScale(v0, sa))
			capRing[s] = sub.addVertex(mancAdd(pts[0], mancScale(rad, radii[0])), nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cIdx, capRing[s+1], capRing[s])
		}
	}
	if capEnd && radii[nPts-1] > 1e-6 {
		nEnd := tangents[nPts-1]
		cIdx := sub.addVertex(pts[nPts-1], nEnd, 0.5, 0.5)
		uE, vE, _ := mancBasisFromAxis(tangents[nPts-1])
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mancAdd(mancScale(uE, ca), mancScale(vE, sa))
			capRing[s] = sub.addVertex(mancAdd(pts[nPts-1], mancScale(rad, radii[nPts-1])), nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cIdx, capRing[s], capRing[s+1])
		}
	}
}

// mancAddOvalLink appends a heavy forged stud-link anchor chain link.
// dir is the link's long axis, normal is the plane normal of the ring.
func mancAddOvalLink(sub *mancSubmesh, center, dir, normal mancVec3, length, width, wireR float64, withStud bool) {
	ax := mancNorm(dir)
	nz := mancNorm(mancSub(normal, mancScale(ax, mancDot(normal, ax))))
	if mancLen(nz) < 1e-6 {
		_, nz, _ = mancBasisFromAxis(ax)
	} else {
		nz = mancNorm(nz)
	}
	ay := mancCross(nz, ax)

	// Build closed stadium loop of points in the (ax, ay) plane.
	halfStraight := math.Max(0.005, (length-width)*0.5)
	arcR := math.Max(wireR*1.4, width*0.5)
	const arcSteps = 6
	const minorSegs = 6

	loopPts := make([]mancVec3, 0, arcSteps*2+2)
	// Top semicircle (+ax).
	for i := 0; i <= arcSteps; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSteps)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := mancAdd(center, mancAdd(mancScale(ax, halfStraight+arcR*ca), mancScale(ay, arcR*sa)))
		loopPts = append(loopPts, p)
	}
	// Bottom semicircle (-ax).
	for i := 0; i <= arcSteps; i++ {
		ang := math.Pi*0.5 + math.Pi*float64(i)/float64(arcSteps)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := mancAdd(center, mancAdd(mancScale(ax, -halfStraight+arcR*ca), mancScale(ay, arcR*sa)))
		loopPts = append(loopPts, p)
	}

	nLoop := len(loopPts)
	grid := make([][]uint32, nLoop+1)
	for i := 0; i <= nLoop; i++ {
		idx := i % nLoop
		prev := loopPts[(idx-1+nLoop)%nLoop]
		next := loopPts[(idx+1)%nLoop]
		tan := mancNorm(mancSub(next, prev))
		out := mancNorm(mancCross(tan, nz))
		tu := float64(i) / float64(nLoop)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mancNorm(mancAdd(mancScale(out, cp), mancScale(nz, sp)))
			p := mancAdd(loopPts[idx], mancScale(n, wireR))
			row[j] = sub.addVertex(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < nLoop; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}

	// Center stud bar across the link width.
	if withStud {
		pA := mancAdd(center, mancScale(ay, -arcR+wireR*0.3))
		pB := mancAdd(center, mancScale(ay, arcR-wireR*0.3))
		mancAddCylinder(sub, pA, pB, wireR*0.85, wireR*0.85, 6, true, true)
	}
}

// mancAddSpadeFluke appends a beveled triangular/diamond anchor palm (fluke) oriented along dir.
func mancAddSpadeFluke(sub *mancSubmesh, basePos, dir, faceNormal mancVec3, width, length, thickness float64) {
	f := mancNorm(dir)
	n := mancNorm(mancSub(faceNormal, mancScale(f, mancDot(faceNormal, f))))
	if mancLen(n) < 1e-6 {
		_, n, _ = mancBasisFromAxis(f)
	} else {
		n = mancNorm(n)
	}
	side := mancNorm(mancCross(n, f))

	hw := width * 0.5
	ht := thickness * 0.5

	// 5 perimeter vertices of a classic barbed spade fluke:
	// back-center, left barb, tip, right barb, plus raised central ridge on both faces.
	pBack := mancAdd(basePos, mancScale(f, -length*0.18))
	pLeft := mancAdd(basePos, mancAdd(mancScale(f, length*0.10), mancScale(side, -hw)))
	pRight := mancAdd(basePos, mancAdd(mancScale(f, length*0.10), mancScale(side, hw)))
	pTip := mancAdd(basePos, mancScale(f, length*0.88))
	pMidTop := mancAdd(basePos, mancAdd(mancScale(f, length*0.26), mancScale(n, ht)))
	pMidBot := mancAdd(basePos, mancAdd(mancScale(f, length*0.26), mancScale(n, -ht)))

	addFace := func(a, b, c mancVec3) {
		fn := mancNorm(mancCross(mancSub(b, a), mancSub(c, a)))
		ia := sub.addVertex(a, fn, 0, 0)
		ib := sub.addVertex(b, fn, 1, 0)
		ic := sub.addVertex(c, fn, 0.5, 1)
		sub.addTri(ia, ib, ic)
	}

	// Top beveled facets (+n side).
	addFace(pMidTop, pBack, pLeft)
	addFace(pMidTop, pLeft, pTip)
	addFace(pMidTop, pTip, pRight)
	addFace(pMidTop, pRight, pBack)

	// Bottom beveled facets (-n side).
	addFace(pMidBot, pLeft, pBack)
	addFace(pMidBot, pTip, pLeft)
	addFace(pMidBot, pRight, pTip)
	addFace(pMidBot, pBack, pRight)
}

// mancAddBarnacleCluster scatters calcareous truncated-cone barnacles on a surface.
func mancAddBarnacleCluster(sub *mancSubmesh, center, normal mancVec3, spread float64, count int, rng *mancRNG) {
	u, v, w := mancBasisFromAxis(normal)
	for i := 0; i < count; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		dist := rng.rangeFloat(0, spread)
		pos := mancAdd(center, mancAdd(mancScale(u, math.Cos(ang)*dist), mancScale(v, math.Sin(ang)*dist)))
		rBase := rng.rangeFloat(0.018, 0.042)
		rTop := rBase * rng.rangeFloat(0.35, 0.55)
		h := rBase * rng.rangeFloat(0.7, 1.35)
		tilt := mancNorm(mancAdd(w, mancAdd(mancScale(u, rng.rangeFloat(-0.25, 0.25)), mancScale(v, rng.rangeFloat(-0.25, 0.25)))))
		mancAddCylinder(sub, mancSub(pos, mancScale(tilt, h*0.15)), mancAdd(pos, mancScale(tilt, h)), rBase, rTop, 6, false, true)
	}
}

// mancAddChainRun drapes interlocking forged oval chain links along a 3D curve.
func mancAddChainRun(sub *mancSubmesh, pts []mancVec3, linkLen, linkWidth, wireR float64, withStud bool, rng *mancRNG) {
	if len(pts) < 2 {
		return
	}
	step := linkLen * 0.68
	if step < 0.02 {
		step = 0.02
	}
	// Resample polyline at uniform step intervals.
	var samples []mancVec3
	var dirs []mancVec3
	samples = append(samples, pts[0])
	accum := 0.0
	for i := 1; i < len(pts); i++ {
		seg := mancSub(pts[i], pts[i-1])
		segLen := mancLen(seg)
		if segLen <= 1e-9 {
			continue
		}
		dir := mancScale(seg, 1.0/segLen)
		pos := 0.0
		for accum+segLen-pos >= step {
			need := step - accum
			pos += need
			samples = append(samples, mancAdd(pts[i-1], mancScale(dir, pos)))
			dirs = append(dirs, dir)
			accum = 0
		}
		accum += segLen - pos
	}
	if len(dirs) < len(samples) {
		lastDir := mancNorm(mancSub(pts[len(pts)-1], pts[len(pts)-2]))
		dirs = append(dirs, lastDir)
	}

	for i := 0; i < len(samples); i++ {
		d := dirs[i]
		u, v, _ := mancBasisFromAxis(d)
		// Alternate link orientation by 90 degrees with subtle organic twist.
		twist := rng.rangeFloat(-0.18, 0.18)
		if i%2 == 1 {
			twist += math.Pi * 0.5
		}
		norm := mancAdd(mancScale(u, math.Cos(twist)), mancScale(v, math.Sin(twist)))
		mancAddOvalLink(sub, samples[i], d, norm, linkLen, linkWidth, wireR, withStud)
	}
}

// mancAddRopeCoil builds a stacked helical coil of hemp hawser rope on the ground.
func mancAddRopeCoil(sub *mancSubmesh, center mancVec3, innerR, ropeR float64, turns, layers int) {
	const stepsPerTurn = 18
	totalSteps := turns * stepsPerTurn
	for layer := 0; layer < layers; layer++ {
		pts := make([]mancVec3, 0, totalSteps+1)
		radii := make([]float64, 0, totalSteps+1)
		yBase := center.y + ropeR + float64(layer)*ropeR*1.68
		for i := 0; i <= totalSteps; i++ {
			t := float64(i) / float64(stepsPerTurn)
			ang := 2.0 * math.Pi * t
			r := innerR + t*ropeR*2.05
			p := mancVec3{
				x: center.x + math.Cos(ang)*r,
				y: yBase + math.Sin(ang*3.0)*ropeR*0.08,
				z: center.z + math.Sin(ang)*r,
			}
			pts = append(pts, p)
			radii = append(radii, ropeR)
		}
		mancAddSweptTube(sub, pts, radii, 7, true, true)
	}
}

// mancBuildAdmiraltyCore builds an iconic 18th-century Admiralty anchor centered around x=0, z=0, y in [0..2.15].
func mancBuildAdmiraltyCore(mats *mancMaterials, withStock bool, rng *mancRNG) (ringTop mancVec3) {
	// Crown at y=0.14, shank rises to y=1.82.
	crownY := 0.14
	shankTopY := 1.82

	// Forged crown boss.
	mancAddSphere(mats.metal, mancVec3{0, crownY, 0}, 0.11, 0.10, 0.09, 12, 8)
	mancAddCylinder(mats.metal, mancVec3{0, crownY - 0.12, 0}, mancVec3{0, crownY + 0.04, 0}, 0.045, 0.085, 10, true, false)

	// Tapered forged octagonal-square shank.
	mancAddTaperedBox(mats.metal, mancVec3{0, crownY, 0}, mancVec3{0, shankTopY, 0}, 0.125, 0.115, 0.082, 0.078)
	// Reinforced square head block for stock & shackle.
	mancAddBox(mats.metal, mancVec3{0, shankTopY + 0.04, 0}, mancVec3{0.12, 0.14, 0.11}, 0, 0, 0)

	// Curved twin arms in the XY plane sweeping from crown out to x = +/- 0.72, y = 0.68.
	for _, sign := range []float64{-1, 1} {
		const armSteps = 12
		pts := make([]mancVec3, armSteps+1)
		radii := make([]float64, armSteps+1)
		for i := 0; i <= armSteps; i++ {
			t := float64(i) / float64(armSteps)
			// Classic parabolic-circular sweep.
			x := sign * (0.04 + 0.68*math.Sin(t*math.Pi*0.52))
			y := crownY + 0.56*math.Pow(t, 1.85)
			pts[i] = mancVec3{x, y, 0}
			radii[i] = 0.068*(1.0-t) + 0.036*t
		}
		mancAddSweptTube(mats.metal, pts, radii, 10, false, true)

		// Spade fluke welded near arm tip.
		tip := pts[armSteps]
		prev := pts[armSteps-1]
		dir := mancNorm(mancSub(tip, prev))
		// Face normal points inward/upward in the XY plane so the flat palm catches the seabed.
		flukeNormal := mancNorm(mancVec3{-sign * dir.y, sign * dir.x, 0})
		mancAddSpadeFluke(mats.metal, mancSub(tip, mancScale(dir, 0.08)), dir, flukeNormal, 0.28, 0.34, 0.055)
	}

	// Cross-stock perpendicular to the arms (along Z axis), near top of shank.
	stockY := shankTopY - 0.16
	if withStock {
		stockHalfLen := 0.86
		// Twin weathered oak timbers bolted together around the shank, tapering toward ends.
		for _, sideZ := range []float64{-1, 1} {
			pInner := mancVec3{0, stockY, sideZ * 0.04}
			pOuter := mancVec3{0, stockY, sideZ * stockHalfLen}
			mancAddTaperedBox(mats.wood, pInner, pOuter, 0.15, 0.16, 0.085, 0.095)
		}
		// Central wooden cheek pads clasping the shank.
		mancAddBox(mats.wood, mancVec3{0, stockY, 0}, mancVec3{0.17, 0.17, 0.20}, 0, 0, 0)

		// Forged iron hoop bands & square bolts clamping the hardwood stock.
		bandZ := []float64{-0.70, -0.40, -0.14, 0.14, 0.40, 0.70}
		for _, bz := range bandZ {
			frac := math.Abs(bz) / stockHalfLen
			bw := 0.165*(1.0-frac) + 0.098*frac
			bh := 0.175*(1.0-frac) + 0.108*frac
			mancAddBox(mats.metal, mancVec3{0, stockY, bz}, mancVec3{bw, bh, 0.032}, 0, 0, 0)
		}
		// Treenail / iron bolt heads along the stock.
		for _, bz := range []float64{-0.54, -0.26, 0.26, 0.54} {
			for _, sx := range []float64{-1, 1} {
				frac := math.Abs(bz) / stockHalfLen
				ox := sx * (0.082*(1.0-frac) + 0.048*frac)
				mancAddSphere(mats.metal, mancVec3{ox, stockY, bz}, 0.016, 0.016, 0.016, 6, 4)
			}
		}
	}

	// Top shackle pin, clevis collar, and heavy forged anchor ring.
	mancAddCylinder(mats.metal, mancVec3{-0.085, shankTopY + 0.05, 0}, mancVec3{0.085, shankTopY + 0.05, 0}, 0.024, 0.024, 8, true, true)
	ringCenter := mancVec3{0, shankTopY + 0.22, 0}
	ringR := 0.165
	mancAddTorus(mats.metal, ringCenter, mancVec3{0, 0, 1}, ringR, 0.030, 20, 10)

	// Hemp pudding/lashing wrap around lower portion of the ring.
	mancAddTorus(mats.rope, mancVec3{0, shankTopY + 0.09, 0}, mancVec3{1, 0, 0}, 0.058, 0.022, 12, 6)

	_ = rng
	return mancVec3{0, ringCenter.y + ringR, 0}
}

func mancBuildAdmiralty(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	ringTop := mancBuildAdmiraltyCore(mats, opts.Stock, rng)

	// Slight dramatic tilt so the anchor rests naturally on its crown and arm/stock tip.
	tiltZ := 0.14
	for _, sub := range []*mancSubmesh{mats.metal, mats.wood, mats.rope} {
		sub.transform(func(p, n mancVec3) (mancVec3, mancVec3) {
			return mancRotZ(p, tiltZ), mancRotZ(n, tiltZ)
		})
	}
	ringPos := mancRotZ(ringTop, tiltZ)

	if opts.Chain {
		// Heavy stud-link iron anchor chain descending from the ring and pooling on the ground.
		pts := []mancVec3{
			ringPos,
			{ringPos.x + 0.12, ringPos.y - 0.35, 0.18},
			{ringPos.x + 0.24, ringPos.y - 0.90, 0.34},
			{0.34, 0.42, 0.46},
			{0.48, 0.12, 0.56},
			{0.72, 0.06, 0.42},
			{0.90, 0.06, 0.12},
			{0.78, 0.06, -0.24},
			{0.44, 0.06, -0.44},
		}
		mancAddChainRun(mats.chain, pts, 0.15, 0.095, 0.022, true, rng)
	}
}

func mancBuildStockless(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	// Massive modern steel Hall/battleship stockless anchor.
	// Heavy cast-steel crown / pivoting head block at bottom.
	headY := 0.26
	mancAddBox(mats.metal, mancVec3{0, headY, 0}, mancVec3{0.86, 0.36, 0.34}, 0, 0, 0)
	// Chamfered tripping palms at outer corners of head block.
	for _, sign := range []float64{-1, 1} {
		mancAddTaperedBox(mats.metal,
			mancVec3{sign * 0.42, headY - 0.06, 0},
			mancVec3{sign * 0.56, headY + 0.08, 0},
			0.28, 0.28, 0.14, 0.18,
		)
		// Heavy trunnion axle bosses.
		mancAddCylinder(mats.metal,
			mancVec3{sign * 0.42, headY, 0},
			mancVec3{sign * 0.52, headY, 0},
			0.11, 0.095, 12, false, true,
		)
	}
	// Bottom crown keel bar.
	mancAddTaperedBox(mats.metal, mancVec3{0, 0.04, 0}, mancVec3{0, headY - 0.14, 0}, 0.58, 0.22, 0.80, 0.30)

	// Twin broad hinged steel flukes rising on either side of the shank.
	for _, sign := range []float64{-1, 1} {
		baseP := mancVec3{sign * 0.34, headY + 0.10, 0.06}
		tipP := mancVec3{sign * 0.46, headY + 1.02, 0.36}
		// Thick broad blade body.
		mancAddTaperedBox(mats.metal, baseP, tipP, 0.26, 0.11, 0.06, 0.03)
		// Central reinforcing spine rib along the fluke.
		ribBase := mancVec3{sign * 0.34, headY + 0.10, 0.11}
		ribTip := mancVec3{sign * 0.45, headY + 0.90, 0.36}
		mancAddTaperedBox(mats.metal, ribBase, ribTip, 0.08, 0.07, 0.025, 0.025)
		// Sharp chisel tip cap.
		mancAddSpadeFluke(mats.metal, mancLerp(baseP, tipP, 0.72), mancSub(tipP, baseP), mancVec3{0, -0.3, 1}, 0.22, 0.36, 0.05)
	}

	// Heavy tapered rectangular steel shank rising from the head block.
	shankTopY := 1.98
	mancAddTaperedBox(mats.metal, mancVec3{0, headY + 0.12, 0}, mancVec3{0, shankTopY, 0}, 0.20, 0.18, 0.13, 0.12)

	// Optional crown stabilizer bar if -stock is explicitly enabled (subtle reinforcing crossbar on head).
	if opts.Stock {
		mancAddCylinder(mats.metal, mancVec3{-0.64, headY, 0}, mancVec3{0.64, headY, 0}, 0.042, 0.042, 10, true, true)
	}

	// Heavy forged D-shackle clevis at top of shank.
	mancAddBox(mats.metal, mancVec3{0, shankTopY + 0.05, 0}, mancVec3{0.18, 0.14, 0.16}, 0, 0, 0)
	mancAddCylinder(mats.metal, mancVec3{-0.13, shankTopY + 0.06, 0}, mancVec3{0.13, shankTopY + 0.06, 0}, 0.032, 0.032, 10, true, true)
	mancAddTorus(mats.metal, mancVec3{0, shankTopY + 0.24, 0}, mancVec3{0, 0, 1}, 0.17, 0.038, 20, 10)

	if opts.Chain {
		pts := []mancVec3{
			{0, shankTopY + 0.38, 0},
			{0.16, shankTopY - 0.10, -0.22},
			{0.34, 1.10, -0.44},
			{0.52, 0.45, -0.56},
			{0.66, 0.09, -0.52},
			{0.84, 0.08, -0.18},
			{0.72, 0.08, 0.26},
			{0.36, 0.08, 0.56},
		}
		mancAddChainRun(mats.chain, pts, 0.19, 0.12, 0.028, true, rng)
	}
}

func mancBuildGrapnel(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	// 4-arm curved boat grapnel anchor with coiled hemp hawser rope.
	crownY := 0.12
	shankTopY := 1.24

	// Cylindrical forged shank with lower crown boss.
	mancAddCylinder(mats.metal, mancVec3{0, crownY, 0}, mancVec3{0, shankTopY, 0}, 0.044, 0.032, 12, true, true)
	mancAddSphere(mats.metal, mancVec3{0, crownY, 0}, 0.065, 0.055, 0.065, 10, 6)

	// Optional folding-lock sliding collar & cross-pin when -stock is true.
	if opts.Stock {
		mancAddCylinder(mats.metal, mancVec3{0, 0.52, 0}, mancVec3{0, 0.64, 0}, 0.064, 0.064, 12, true, true)
		mancAddCylinder(mats.metal, mancVec3{-0.18, 0.58, 0}, mancVec3{0.18, 0.58, 0}, 0.016, 0.016, 8, true, true)
	}

	// 4 symmetrically spaced curved hook arms (90 deg apart).
	for k := 0; k < 4; k++ {
		yaw := float64(k) * math.Pi * 0.5
		const steps = 10
		pts := make([]mancVec3, steps+1)
		radii := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			r := 0.03 + 0.42*math.Sin(t*math.Pi*0.56)
			y := crownY + 0.40*math.Pow(t, 1.9)
			pts[i] = mancVec3{math.Cos(yaw) * r, y, math.Sin(yaw) * r}
			radii[i] = 0.032*(1.0-t) + 0.018*t
		}
		mancAddSweptTube(mats.metal, pts, radii, 8, false, true)

		tip := pts[steps]
		dir := mancNorm(mancSub(tip, pts[steps-1]))
		radial := mancVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		flukeNormal := mancNorm(mancSub(radial, mancScale(dir, mancDot(radial, dir))))
		mancAddSpadeFluke(mats.metal, mancSub(tip, mancScale(dir, 0.04)), dir, flukeNormal, 0.13, 0.18, 0.028)
	}

	// Top shackle ring.
	ringCenter := mancVec3{0, shankTopY + 0.10, 0}
	mancAddTorus(mats.metal, ringCenter, mancVec3{0, 0, 1}, 0.095, 0.018, 16, 8)

	// Coiled hemp hawser rope beside the grapnel + lead line rising to the ring.
	coilCenter := mancVec3{0.58, 0.0, 0.24}
	mancAddRopeCoil(mats.rope, coilCenter, 0.14, 0.022, 4, 2)
	leadPts := []mancVec3{
		{coilCenter.x - 0.12, 0.09, coilCenter.z},
		{0.34, 0.34, 0.18},
		{0.18, 0.82, 0.10},
		{0.05, ringCenter.y + 0.05, 0.02},
	}
	mancAddSweptTube(mats.rope, leadPts, []float64{0.022, 0.022, 0.022, 0.020}, 7, true, true)

	if opts.Chain {
		pts := []mancVec3{
			{0, ringCenter.y + 0.08, 0},
			{-0.14, 0.92, -0.16},
			{-0.32, 0.42, -0.28},
			{-0.46, 0.05, -0.24},
			{-0.62, 0.05, 0.06},
			{-0.46, 0.05, 0.36},
		}
		mancAddChainRun(mats.chain, pts, 0.105, 0.068, 0.015, false, rng)
	}
}

func mancBuildShipwreck(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	// Seabed sand mound at y=0.
	mancAddSphere(mats.base, mancVec3{0, 0.04, 0}, 1.25, 0.20, 1.05, 20, 10)
	// Secondary sand drift ridges.
	for i := 0; i < 4; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		r := rng.rangeFloat(0.35, 0.75)
		mancAddSphere(mats.base, mancVec3{math.Cos(ang) * r, 0.05, math.Sin(ang) * r},
			rng.rangeFloat(0.28, 0.45), rng.rangeFloat(0.08, 0.14), rng.rangeFloat(0.24, 0.40), 12, 6)
	}

	// Build Admiralty anchor in temporary submeshes so we can tilt and half-bury it cleanly.
	tmp := mancNewMaterials()
	ringTop := mancBuildAdmiraltyCore(tmp, opts.Stock, rng)

	// Lean heavily (~38 deg in Z, ~14 deg in X) and sink lower fluke into the seabed sand.
	tiltZ := 0.66
	tiltX := 0.24
	sink := mancVec3{-0.18, -0.24, 0.0}
	xform := func(p, n mancVec3) (mancVec3, mancVec3) {
		p = mancRotZ(p, tiltZ)
		p = mancRotX(p, tiltX)
		p = mancAdd(p, sink)
		n = mancRotZ(n, tiltZ)
		n = mancRotX(n, tiltX)
		return p, n
	}
	for _, pair := range [][2]*mancSubmesh{
		{tmp.metal, mats.metal},
		{tmp.wood, mats.wood},
		{tmp.rope, mats.rope},
	} {
		pair[0].transform(xform)
		mancAppendSubmesh(pair[1], pair[0])
	}

	// Encrust shank, crown, and exposed upper arm with calcareous barnacle & coral clusters.
	barnacleAnchors := []struct {
		p mancVec3
		n mancVec3
	}{
		{mancVec3{0.0, 0.55, 0.06}, mancVec3{0, 0.3, 1}},
		{mancVec3{0.0, 1.05, -0.06}, mancVec3{0, 0.2, -1}},
		{mancVec3{0.0, 1.48, 0.05}, mancVec3{0.2, 0.4, 1}},
		{mancVec3{-0.52, 0.42, 0.04}, mancVec3{-0.5, 0.6, 0.6}},
		{mancVec3{0.48, 0.36, -0.04}, mancVec3{0.5, 0.6, -0.6}},
		{mancVec3{0.0, 0.18, 0.08}, mancVec3{0, 0.2, 1}},
	}
	for _, ba := range barnacleAnchors {
		wp, wn := xform(ba.p, ba.n)
		if wp.y > 0.08 {
			mancAddBarnacleCluster(mats.base, wp, wn, 0.11, 7, rng)
		}
	}

	// Small coral branches sprouting near the buried crown.
	for i := 0; i < 3; i++ {
		cx := rng.rangeFloat(-0.35, 0.45)
		cz := rng.rangeFloat(-0.30, 0.35)
		baseP := mancVec3{cx, 0.14, cz}
		topP := mancVec3{cx + rng.rangeFloat(-0.08, 0.08), 0.36 + rng.rangeFloat(0, 0.12), cz + rng.rangeFloat(-0.08, 0.08)}
		mancAddCylinder(mats.base, baseP, topP, 0.032, 0.012, 6, false, true)
		branchTop := mancAdd(mancLerp(baseP, topP, 0.55), mancVec3{rng.rangeFloat(-0.09, 0.09), 0.12, rng.rangeFloat(-0.09, 0.09)})
		mancAddCylinder(mats.base, mancLerp(baseP, topP, 0.55), branchTop, 0.020, 0.008, 6, false, true)
	}

	if opts.Chain {
		ringWorld, _ := xform(ringTop, mancVec3{0, 1, 0})
		// Broken corroded chain snaking down from the ring and disappearing into the seabed.
		pts := []mancVec3{
			ringWorld,
			{ringWorld.x - 0.18, ringWorld.y - 0.38, ringWorld.z + 0.16},
			{ringWorld.x - 0.36, 0.44, ringWorld.z + 0.34},
			{ringWorld.x - 0.50, 0.14, ringWorld.z + 0.42},
			{-0.65, 0.12, 0.62},
			{-0.20, 0.11, 0.78},
			{0.32, 0.10, 0.68},
		}
		mancAddChainRun(mats.chain, pts, 0.15, 0.095, 0.022, true, rng)
	}
}

func mancBuildMonument(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	// Two-tiered stepped granite harbor plaza plinth grounded at y=0.
	mancAddBox(mats.base, mancVec3{0, 0.14, 0}, mancVec3{2.10, 0.28, 1.56}, 0, 0, 0)
	mancAddBox(mats.base, mancVec3{0, 0.42, 0}, mancVec3{1.68, 0.28, 1.18}, 0, 0, 0)
	// Chamfered cap molding on upper plinth.
	mancAddTaperedBox(mats.base, mancVec3{0, 0.56, 0}, mancVec3{0, 0.64, 0}, 1.72, 1.22, 1.56, 1.06)

	// Heavy oak cradle chocks supporting the anchor crown on top of the plinth.
	plinthTopY := 0.64
	mancAddBox(mats.wood, mancVec3{0, plinthTopY + 0.07, 0}, mancVec3{0.68, 0.14, 0.36}, 0, 0, 0)
	for _, sx := range []float64{-0.26, 0.26} {
		mancAddBox(mats.wood, mancVec3{sx, plinthTopY + 0.17, 0}, mancVec3{0.14, 0.12, 0.34}, 0, 0, 0)
	}

	// Upright ceremonial Admiralty anchor mounted on the cradle.
	tmp := mancNewMaterials()
	mancBuildAdmiraltyCore(tmp, opts.Stock, rng)
	lift := mancVec3{0, plinthTopY + 0.10, 0}
	for _, pair := range [][2]*mancSubmesh{
		{tmp.metal, mats.metal},
		{tmp.wood, mats.wood},
		{tmp.rope, mats.rope},
	} {
		pair[0].transform(func(p, n mancVec3) (mancVec3, mancVec3) {
			return mancAdd(p, lift), n
		})
		mancAppendSubmesh(pair[1], pair[0])
	}

	// Four corner harbor bollards on the lower plinth step.
	corners := []mancVec3{
		{-0.88, 0.28, -0.62},
		{0.88, 0.28, -0.62},
		{0.88, 0.28, 0.62},
		{-0.88, 0.28, 0.62},
	}
	for _, c := range corners {
		mancAddCylinder(mats.metal, c, mancVec3{c.x, c.y + 0.52, c.z}, 0.075, 0.062, 10, false, true)
		mancAddSphere(mats.metal, mancVec3{c.x, c.y + 0.54, c.z}, 0.078, 0.055, 0.078, 10, 6)
	}

	// Draped perimeter swag chain between bollards when -chain is true.
	if opts.Chain {
		for i := 0; i < 4; i++ {
			a := corners[i]
			b := corners[(i+1)%4]
			pA := mancVec3{a.x, a.y + 0.44, a.z}
			pB := mancVec3{b.x, b.y + 0.44, b.z}
			const sagSteps = 6
			pts := make([]mancVec3, sagSteps+1)
			for s := 0; s <= sagSteps; s++ {
				t := float64(s) / float64(sagSteps)
				p := mancLerp(pA, pB, t)
				p.y -= 0.18 * math.Sin(math.Pi*t)
				pts[s] = p
			}
			mancAddChainRun(mats.chain, pts, 0.11, 0.072, 0.016, false, rng)
		}
	}

	// Decorative coiled hemp hawser beside the cradle.
	mancAddRopeCoil(mats.rope, mancVec3{0.54, plinthTopY, 0.34}, 0.09, 0.018, 3, 2)
}

func mancBuildDanforth(mats *mancMaterials, opts mancOptions, rng *mancRNG) {
	// Modern lightweight hinged twin-blade galvanized yacht fluke anchor.
	hingeY := 0.16
	shankTopY := 1.46

	// Crown hinge block & cylindrical pivot barrel.
	mancAddCylinder(mats.metal, mancVec3{-0.22, hingeY, 0}, mancVec3{0.22, hingeY, 0}, 0.052, 0.052, 12, true, true)
	// Stabilizer cross-stock rod extending along X when -stock is true.
	if opts.Stock {
		mancAddCylinder(mats.metal, mancVec3{-0.62, hingeY, 0}, mancVec3{0.62, hingeY, 0}, 0.024, 0.024, 10, true, true)
		for _, sx := range []float64{-0.62, 0.62} {
			mancAddSphere(mats.metal, mancVec3{sx, hingeY, 0}, 0.032, 0.032, 0.032, 8, 6)
		}
	}

	// Flat tapered steel shank rising from the hinge barrel.
	mancAddTaperedBox(mats.metal, mancVec3{0, hingeY, 0}, mancVec3{0, shankTopY, 0}, 0.055, 0.11, 0.042, 0.085)
	// Top shackle hole ring.
	ringCenter := mancVec3{0, shankTopY + 0.09, 0}
	mancAddTorus(mats.metal, ringCenter, mancVec3{1, 0, 0}, 0.085, 0.018, 16, 8)

	// Twin wide flat triangular fluke blades hinged at ~32 deg forward (+Z).
	flukeAngle := 0.56 // ~32 deg
	for _, sign := range []float64{-1, 1} {
		baseP := mancVec3{sign * 0.16, hingeY + 0.02, 0.02}
		dir := mancNorm(mancVec3{sign * 0.08, math.Cos(flukeAngle), math.Sin(flukeAngle)})
		normal := mancNorm(mancVec3{0, -math.Sin(flukeAngle), math.Cos(flukeAngle)})
		mancAddSpadeFluke(mats.metal, baseP, dir, normal, 0.26, 0.92, 0.034)
		// Crown tripping flange behind each blade.
		mancAddBox(mats.metal, mancVec3{sign * 0.16, hingeY - 0.04, -0.06}, mancVec3{0.16, 0.09, 0.08}, -0.35, 0, 0)
	}

	// Slight resting lean so blades & crown sit naturally on the ground.
	tiltX := -0.22
	mats.metal.transform(func(p, n mancVec3) (mancVec3, mancVec3) {
		return mancRotX(p, tiltX), mancRotX(n, tiltX)
	})
	ringWorld := mancRotX(mancVec3{0, ringCenter.y + 0.08, 0}, tiltX)

	if opts.Chain {
		pts := []mancVec3{
			ringWorld,
			{0.10, ringWorld.y - 0.35, ringWorld.z - 0.18},
			{0.22, 0.52, ringWorld.z - 0.34},
			{0.34, 0.06, -0.36},
			{0.58, 0.05, -0.14},
			{0.54, 0.05, 0.24},
		}
		mancAddChainRun(mats.chain, pts, 0.10, 0.064, 0.014, false, rng)
	}

	// Coiled yacht hemp rode line beside the anchor.
	mancAddRopeCoil(mats.rope, mancVec3{-0.54, 0.0, 0.18}, 0.11, 0.018, 3, 2)
}

func mancAppendSubmesh(dst, src *mancSubmesh) {
	base := uint32(len(dst.positions))
	dst.positions = append(dst.positions, src.positions...)
	dst.normals = append(dst.normals, src.normals...)
	dst.uvs = append(dst.uvs, src.uvs...)
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, base+idx)
	}
}

func mancFinishMaterial(finish string) (baseColor math3d.Vec4, metallic, roughness float32, chainColor math3d.Vec4, chainMetal, chainRough float32) {
	switch finish {
	case "rusted":
		return mancHexColor(0x6e, 0x3c, 0x28), 0.38, 0.82, mancHexColor(0x5e, 0x34, 0x22), 0.36, 0.84
	case "brass":
		return mancHexColor(0x9e, 0x7b, 0x3c), 0.88, 0.34, mancHexColor(0x3a, 0x3e, 0x44), 0.82, 0.50
	case "galvanized":
		return mancHexColor(0xae, 0xb6, 0xbe), 0.84, 0.30, mancHexColor(0x98, 0xa2, 0xaa), 0.82, 0.36
	case "barnacle":
		return mancHexColor(0x3a, 0x46, 0x40), 0.45, 0.76, mancHexColor(0x4a, 0x3f, 0x34), 0.40, 0.80
	default: // iron
		return mancHexColor(0x2d, 0x31, 0x36), 0.85, 0.48, mancHexColor(0x34, 0x38, 0x3d), 0.82, 0.54
	}
}

func mancHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mancSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mancSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mancSRGBToLinear(float64(b) / 255.0)),
		W: 1.0,
	}
}

func mancSRGBToLinear(c float64) float64 {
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

func mancBuild(opts mancOptions) (*scenemodel.Built, mancReport, error) {
	if !mancValidPreset(opts.Preset) {
		return nil, mancReport{}, fmt.Errorf("gen mesh anchor: unknown style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mancReport{}, fmt.Errorf("gen mesh anchor: scale must be finite and > 0, got %v", opts.Scale)
	}
	finish := opts.Finish
	if finish == "" {
		finish = mancDefaultFinishForPreset(opts.Preset)
	}
	if !mancValidFinish(finish) {
		return nil, mancReport{}, fmt.Errorf("gen mesh anchor: unknown finish %q", finish)
	}

	mats := mancNewMaterials()
	rng := mancNewRNG(opts.Seed)

	switch opts.Preset {
	case "admiralty":
		mancBuildAdmiralty(mats, opts, rng)
	case "stockless":
		mancBuildStockless(mats, opts, rng)
	case "grapnel":
		mancBuildGrapnel(mats, opts, rng)
	case "shipwreck":
		mancBuildShipwreck(mats, opts, rng)
	case "monument":
		mancBuildMonument(mats, opts, rng)
	case "danforth":
		mancBuildDanforth(mats, opts, rng)
	}

	// When -finish barnacle is chosen on non-shipwreck presets, add marine barnacle clusters.
	if finish == "barnacle" && opts.Preset != "shipwreck" {
		mancAddBarnacleCluster(mats.base, mancVec3{0.05, 0.42, 0.06}, mancVec3{0.3, 0.2, 1}, 0.12, 8, rng)
		mancAddBarnacleCluster(mats.base, mancVec3{-0.05, 0.88, -0.05}, mancVec3{-0.3, 0.2, -1}, 0.10, 6, rng)
	}

	// Apply uniform scale and ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.Scale)
			sub.positions[i].Y *= float32(opts.Scale)
			sub.positions[i].Z *= float32(opts.Scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		shift := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	metalCol, metalM, metalR, chainCol, chainM, chainR := mancFinishMaterial(finish)
	baseName := "anchor_seabed_barnacle"
	baseCol := mancHexColor(0x8f, 0x88, 0x76)
	baseRough := float32(0.88)
	if opts.Preset == "monument" {
		baseName = "anchor_stone_plinth"
		baseCol = mancHexColor(0x7d, 0x80, 0x7e)
		baseRough = 0.84
	}

	matDefs := []struct {
		sub *mancSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "anchor_metal_" + finish,
				BaseColor: metalCol,
				Metallic:  metalM,
				Roughness: metalR,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "anchor_oak_stock",
				BaseColor: mancHexColor(0x6e, 0x52, 0x39),
				Metallic:  0.02,
				Roughness: 0.78,
			},
		},
		{
			sub: mats.chain,
			mat: scenemodel.Material{
				Name:      "anchor_iron_chain",
				BaseColor: chainCol,
				Metallic:  chainM,
				Roughness: chainR,
			},
		},
		{
			sub: mats.rope,
			mat: scenemodel.Material{
				Name:      "anchor_hemp_rope",
				BaseColor: mancHexColor(0xa6, 0x8c, 0x64),
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.base,
			mat: scenemodel.Material{
				Name:      baseName,
				BaseColor: baseCol,
				Metallic:  0.02,
				Roughness: baseRough,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("anchor")
	if err := root.AddChild(node); err != nil {
		return nil, mancReport{}, fmt.Errorf("gen mesh anchor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"anchor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "anchor",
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

	rep := mancReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Chain:     opts.Chain,
		Stock:     opts.Stock,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mancCleanVec3(bMin),
		BoundsMax: mancCleanVec3(bMax),
	}
	return built, rep, nil
}

func mancWriteGLB(outPath string, opts mancOptions) (mancReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mancReport{}, errors.New("gen mesh anchor: output path is required")
	}

	built, rep, err := mancBuild(opts)
	if err != nil {
		return mancReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mancReport{}, fmt.Errorf("gen mesh anchor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mancReport{}, fmt.Errorf("gen mesh anchor: mkdir: %w", err)
	}
	if err := mancWriteFileAtomic(outPath, glbBytes); err != nil {
		return mancReport{}, fmt.Errorf("gen mesh anchor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mancCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mancCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mancCleanZero(v[0]), mancCleanZero(v[1]), mancCleanZero(v[2])}
}

func mancWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshanchor-*.tmp")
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
