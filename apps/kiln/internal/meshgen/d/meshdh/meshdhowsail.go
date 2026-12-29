package meshdh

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdhwsDefaultStyle  = "sambuk"
	mdhwsDefaultWidth  = 4.2
	mdhwsDefaultDepth  = 13.5
	mdhwsDefaultHeight = 11.5
	mdhwsDefaultSail   = 0.8
	mdhwsDefaultLit    = true
	mdhwsDefaultSeed   = int64(1)

	mdhwsMinWidth  = 1.5
	mdhwsMaxWidth  = 14.0
	mdhwsMinDepth  = 5.0
	mdhwsMaxDepth  = 45.0
	mdhwsMinHeight = 3.5
	mdhwsMaxHeight = 35.0
)

var MeshdhowsailCommand = &clikit.Command{
	Name:    "meshdhow",
	Summary: "Generate procedural Arabian Gulf and Indian Ocean lateen dhow sailboat GLBs (sambuk, jalboot, baghlah)",
	Define:  mdhwsDefine,
}

type mdhwsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sail   float64
	Lit    bool
	Seed   int64
}

type mdhwsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sail      float64    `json:"sail"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdhwsResult struct {
	clikit.Result
	mdhwsReport
}

func mdhwsStyles() []string {
	return []string{"sambuk", "jalboot", "baghlah"}
}

func mdhwsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sail    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdhwsDefaultStyle,
		fmt.Sprintf("dhow `style`: %s", strings.Join(mdhwsStyles(), ", ")))
	fs.Float64Var(&width, "width", mdhwsDefaultWidth,
		fmt.Sprintf("hull beam width in `meters` (%.1f..%.1f)", mdhwsMinWidth, mdhwsMaxWidth))
	fs.Float64Var(&depth, "depth", mdhwsDefaultDepth,
		fmt.Sprintf("hull length along Z in `meters` (%.1f..%.1f)", mdhwsMinDepth, mdhwsMaxDepth))
	fs.Float64Var(&height, "height", mdhwsDefaultHeight,
		fmt.Sprintf("overall rig height in `meters` (%.1f..%.1f)", mdhwsMinHeight, mdhwsMaxHeight))
	fs.Float64Var(&sail, "sail", mdhwsDefaultSail, "lateen sail deploy and billow `factor` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", mdhwsDefaultLit, "enable emissive glow on the brass stern cabin lantern")
	fs.Int64Var(&seed, "seed", mdhwsDefaultSeed, "deterministic PRNG `seed` for cargo and rigging variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dhow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dhow needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "sambuk", "jalboot", "baghlah":
		default:
			return clikit.Usagef("-style must be sambuk, jalboot, or baghlah, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mdhwsMinWidth || width > mdhwsMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mdhwsMinWidth, mdhwsMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdhwsMinDepth || depth > mdhwsMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mdhwsMinDepth, mdhwsMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdhwsMinHeight || height > mdhwsMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mdhwsMinHeight, mdhwsMaxHeight, height)
		}
		if math.IsNaN(sail) || math.IsInf(sail, 0) || sail < 0.0 || sail > 1.0 {
			return clikit.Usagef("-sail must be finite and in [0.0, 1.0], got %v", sail)
		}

		opts := mdhwsOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sail:   sail,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mdhwsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdhwsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdhow"},
			mdhwsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, sail=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Sail, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mdhwsRNG struct {
	state uint64
}

func mdhwsNewRNG(seed int64) *mdhwsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mdhwsRNG{state: s}
}

func (r *mdhwsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdhwsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdhwsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Vector helpers ---

type mdhwsVec3 struct {
	x, y, z float64
}

func mdhwsV3(x, y, z float64) mdhwsVec3 { return mdhwsVec3{x, y, z} }

func (v mdhwsVec3) add(o mdhwsVec3) mdhwsVec3 { return mdhwsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mdhwsVec3) sub(o mdhwsVec3) mdhwsVec3 { return mdhwsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mdhwsVec3) mul(s float64) mdhwsVec3   { return mdhwsVec3{v.x * s, v.y * s, v.z * s} }
func (v mdhwsVec3) dot(o mdhwsVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mdhwsVec3) cross(o mdhwsVec3) mdhwsVec3 {
	return mdhwsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mdhwsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mdhwsVec3) norm() mdhwsVec3 {
	l := v.len()
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mdhwsVec3{0, 1, 0}
	}
	return mdhwsVec3{v.x / l, v.y / l, v.z / l}
}
func (v mdhwsVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mdhwsLerp(a, b, t float64) float64 { return a + (b-a)*t }

func mdhwsLerpV3(a, b mdhwsVec3, t float64) mdhwsVec3 {
	return mdhwsVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mdhwsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// --- Submesh accumulator ---

type mdhwsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mdhwsSubmesh) addVertex(p, n mdhwsVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mdhwsSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mdhwsSubmesh) addQuadFlat(p0, p1, p2, p3 mdhwsVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

func (sm *mdhwsSubmesh) addTriFlat(p0, p1, p2 mdhwsVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v1)
	i2 := sm.addVertex(p2, n, u2, v2)
	sm.addTri(i0, i1, i2)
}

func (sm *mdhwsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sm.addQuadFlat(mdhwsV3(x0, y0, z1), mdhwsV3(x1, y0, z1), mdhwsV3(x1, y1, z1), mdhwsV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	sm.addQuadFlat(mdhwsV3(x1, y0, z0), mdhwsV3(x0, y0, z0), mdhwsV3(x0, y1, z0), mdhwsV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	sm.addQuadFlat(mdhwsV3(x1, y0, z1), mdhwsV3(x1, y0, z0), mdhwsV3(x1, y1, z0), mdhwsV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	sm.addQuadFlat(mdhwsV3(x0, y0, z0), mdhwsV3(x0, y0, z1), mdhwsV3(x0, y1, z1), mdhwsV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	sm.addQuadFlat(mdhwsV3(x0, y1, z1), mdhwsV3(x1, y1, z1), mdhwsV3(x1, y1, z0), mdhwsV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	sm.addQuadFlat(mdhwsV3(x0, y0, z0), mdhwsV3(x1, y0, z0), mdhwsV3(x1, y0, z1), mdhwsV3(x0, y0, z1), 0, 0, sx, sz)
}

func (sm *mdhwsSubmesh) addOrientedBox(a, b mdhwsVec3, halfW, halfH float64) {
	dir := b.sub(a)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	fwd := dir.mul(1.0 / length)
	upRef := mdhwsV3(0, 1, 0)
	if math.Abs(fwd.dot(upRef)) > 0.96 {
		upRef = mdhwsV3(1, 0, 0)
	}
	right := fwd.cross(upRef).norm()
	up := right.cross(fwd).norm()

	a0 := a.sub(right.mul(halfW)).sub(up.mul(halfH))
	a1 := a.add(right.mul(halfW)).sub(up.mul(halfH))
	a2 := a.add(right.mul(halfW)).add(up.mul(halfH))
	a3 := a.sub(right.mul(halfW)).add(up.mul(halfH))

	b0 := b.sub(right.mul(halfW)).sub(up.mul(halfH))
	b1 := b.add(right.mul(halfW)).sub(up.mul(halfH))
	b2 := b.add(right.mul(halfW)).add(up.mul(halfH))
	b3 := b.sub(right.mul(halfW)).add(up.mul(halfH))

	sm.addQuadFlat(a0, a1, b1, b0, 0, 0, 1, length)
	sm.addQuadFlat(a2, a1, b1, b2, 1, 0, 0, length)
	sm.addQuadFlat(a3, a2, b2, b3, 1, 0, 0, length)
	sm.addQuadFlat(a0, a3, b3, b0, 1, 0, 0, length)
	sm.addQuadFlat(a3, a2, a1, a0, 0, 0, 1, 1)
	sm.addQuadFlat(b0, b1, b2, b3, 0, 0, 1, 1)
}

func (sm *mdhwsSubmesh) addTaperedTube(a, b mdhwsVec3, rA, rB float64, sides int, capA, capB bool) {
	if sides < 3 {
		sides = 3
	}
	dir := b.sub(a)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	fwd := dir.mul(1.0 / length)
	upRef := mdhwsV3(0, 1, 0)
	if math.Abs(fwd.dot(upRef)) > 0.96 {
		upRef = mdhwsV3(1, 0, 0)
	}
	right := fwd.cross(upRef).norm()
	up := right.cross(fwd).norm()

	ringA := make([]uint32, sides+1)
	ringB := make([]uint32, sides+1)
	slope := (rA - rB) / length

	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.mul(ca).add(up.mul(sa))
		n := radial.add(fwd.mul(slope)).norm()
		pA := a.add(radial.mul(rA))
		pB := b.add(radial.mul(rB))
		ringA[i] = sm.addVertex(pA, n, u, 0)
		ringB[i] = sm.addVertex(pB, n, u, length)
	}
	for i := 0; i < sides; i++ {
		sm.addTri(ringA[i], ringA[i+1], ringB[i+1])
		sm.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	if capA && rA > 1e-6 {
		nCap := fwd.mul(-1)
		cIdx := sm.addVertex(a, nCap, 0.5, 0.5)
		capRing := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := a.add(right.mul(ca * rA)).add(up.mul(sa * rA))
			capRing[i] = sm.addVertex(p, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
	if capB && rB > 1e-6 {
		nCap := fwd
		cIdx := sm.addVertex(b, nCap, 0.5, 0.5)
		capRing := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := b.add(right.mul(ca * rB)).add(up.mul(sa * rB))
			capRing[i] = sm.addVertex(p, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
}

type mdhwsLathePt struct {
	r, y float64
}

func (sm *mdhwsSubmesh) addLathe(cx, cy, cz float64, profile []mdhwsLathePt, sides int, capBottom, capTop bool) {
	if len(profile) < 2 || sides < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		var dr, dy float64
		if j == 0 {
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		} else if j == len(profile)-1 {
			dr = profile[j].r - profile[j-1].r
			dy = profile[j].y - profile[j-1].y
		} else {
			dr = profile[j+1].r - profile[j-1].r
			dy = profile[j+1].y - profile[j-1].y
		}
		// Outward normal in (r, y) plane is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}

		ring := make([]uint32, sides+1)
		v := float64(j) / float64(len(profile)-1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mdhwsV3(cx+ca*pt.r, cy+pt.y, cz+sa*pt.r)
			n := mdhwsV3(ca*nr, ny, sa*nr)
			ring[i] = sm.addVertex(p, n, u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < sides; i++ {
			sm.addTri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
			sm.addTri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
	if capBottom && profile[0].r > 1e-6 {
		n := mdhwsV3(0, -1, 0)
		cIdx := sm.addVertex(mdhwsV3(cx, cy+profile[0].y, cz), n, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = sm.addVertex(mdhwsV3(cx+ca*profile[0].r, cy+profile[0].y, cz+sa*profile[0].r), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, ring[i], ring[i+1])
		}
	}
	if capTop && profile[len(profile)-1].r > 1e-6 {
		top := profile[len(profile)-1]
		n := mdhwsV3(0, 1, 0)
		cIdx := sm.addVertex(mdhwsV3(cx, cy+top.y, cz), n, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = sm.addVertex(mdhwsV3(cx+ca*top.r, cy+top.y, cz+sa*top.r), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sm.addTri(cIdx, ring[i+1], ring[i])
		}
	}
}

func (sm *mdhwsSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mdhwsV3(cx+r*ct, cy+minorR*sp, cz+r*st)
			n := mdhwsV3(cp*ct, sp, cp*st)
			ring[j] = sm.addVertex(p, n, u*4.0, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sm.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			sm.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
		}
	}
}

// --- Material buckets ---

type mdhwsMeshSet struct {
	teakHull   *mdhwsSubmesh
	darkTimber *mdhwsSubmesh
	deckPlank  *mdhwsSubmesh
	hullLime   *mdhwsSubmesh
	ochreTrim  *mdhwsSubmesh
	lateenSail *mdhwsSubmesh
	hempRope   *mdhwsSubmesh
	terracotta *mdhwsSubmesh
	burlap     *mdhwsSubmesh
	brass      *mdhwsSubmesh
	lantern    *mdhwsSubmesh
}

func mdhwsNewMeshSet() *mdhwsMeshSet {
	return &mdhwsMeshSet{
		teakHull:   &mdhwsSubmesh{},
		darkTimber: &mdhwsSubmesh{},
		deckPlank:  &mdhwsSubmesh{},
		hullLime:   &mdhwsSubmesh{},
		ochreTrim:  &mdhwsSubmesh{},
		lateenSail: &mdhwsSubmesh{},
		hempRope:   &mdhwsSubmesh{},
		terracotta: &mdhwsSubmesh{},
		burlap:     &mdhwsSubmesh{},
		brass:      &mdhwsSubmesh{},
		lantern:    &mdhwsSubmesh{},
	}
}

func (ms *mdhwsMeshSet) all() []*mdhwsSubmesh {
	return []*mdhwsSubmesh{
		ms.teakHull,
		ms.darkTimber,
		ms.deckPlank,
		ms.hullLime,
		ms.ochreTrim,
		ms.lateenSail,
		ms.hempRope,
		ms.terracotta,
		ms.burlap,
		ms.brass,
		ms.lantern,
	}
}

// --- Parametric dhow hull shape ---

type mdhwsHullParams struct {
	width      float64 // full beam W
	depth      float64 // full length D
	height     float64 // total rig height H
	hullH      float64 // waist hull depth from keel to sheer
	sternRise  float64 // extra sheer elevation at stern
	bowRise    float64 // extra sheer elevation at bow
	sternZ     float64 // stern transom Z (-Z)
	bowZ       float64 // forward bow tip Z (+Z)
	poopStartZ float64 // Z where elevated poop deck begins
	poopFloorY float64 // Y height of elevated poop deck
	mainDeckY  float64 // Y height of main waist deck
	waterlineY float64 // Y height separating lime bottom from oiled teak
	sternBeamK float64 // transom half-beam factor relative to W/2
	prowOverh  float64 // forward rake of prow stempost
	isSambuk   bool
	isJalboot  bool
	isBaghlah  bool
}

func mdhwsComputeHullParams(opts mdhwsOptions) mdhwsHullParams {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	p := mdhwsHullParams{
		width:     W,
		depth:     D,
		height:    H,
		sternZ:    -D * 0.45,
		bowZ:      D * 0.50,
		isSambuk:  opts.Style == "sambuk",
		isJalboot: opts.Style == "jalboot",
		isBaghlah: opts.Style == "baghlah",
	}

	switch opts.Style {
	case "jalboot":
		// Pearl-diving craft: lower freeboard, upright prow, broader midships.
		p.hullH = mdhwsClamp(H*0.145, 0.75, W*0.48)
		p.sternRise = p.hullH * 0.24
		p.bowRise = p.hullH * 0.22
		p.poopStartZ = -D * 0.24
		p.poopFloorY = p.hullH * 0.96
		p.mainDeckY = p.hullH * 0.66
		p.waterlineY = p.hullH * 0.44
		p.sternBeamK = 0.56
		p.prowOverh = D * 0.05
	case "baghlah":
		// Grand two-masted ocean trader: deep hull, high carved stern castle.
		p.hullH = mdhwsClamp(H*0.19, 1.05, W*0.64)
		p.sternRise = p.hullH * 0.72
		p.bowRise = p.hullH * 0.44
		p.poopStartZ = -D * 0.14
		p.poopFloorY = p.hullH * 1.42
		p.mainDeckY = p.hullH * 0.74
		p.waterlineY = p.hullH * 0.46
		p.sternBeamK = 0.64
		p.prowOverh = D * 0.14
	default: // sambuk
		// Classic coastal trader: scimitar-curved raked stempost, graceful sheer.
		p.hullH = mdhwsClamp(H*0.165, 0.88, W*0.56)
		p.sternRise = p.hullH * 0.46
		p.bowRise = p.hullH * 0.36
		p.poopStartZ = -D * 0.19
		p.poopFloorY = p.hullH * 1.18
		p.mainDeckY = p.hullH * 0.70
		p.waterlineY = p.hullH * 0.45
		p.sternBeamK = 0.54
		p.prowOverh = D * 0.15
	}
	return p
}

// mdhwsHullSection returns (halfBeam, keelY, sheerY) at longitudinal parameter t in [0, 1] (0=stern, 1=bow).
func mdhwsHullSection(p mdhwsHullParams, t float64) (halfBeam, keelY, sheerY float64) {
	t = mdhwsClamp(t, 0, 1)

	// Beam curve: fuller amidships (t ~ 0.42), tapering smoothly to sharp entry at bow and transom at stern.
	var beamFactor float64
	if t < 0.42 {
		u := mdhwsClamp(t/0.42, 0, 1)
		s := math.Max(0, math.Sin(u*math.Pi*0.5))
		beamFactor = mdhwsLerp(p.sternBeamK, 1.0, math.Pow(s, 0.85))
	} else {
		u := mdhwsClamp((t-0.42)/0.58, 0, 1)
		c := math.Max(0, math.Cos(u*math.Pi*0.5))
		beamFactor = math.Pow(c, 1.15)
	}
	halfBeam = (p.width * 0.5) * beamFactor

	// Keel rocker: flat along the middle, rising slightly at sternpost and sweeping up sharply at the raked stem.
	keelY = 0.06 * p.hullH
	if t < 0.12 {
		u := (0.12 - t) / 0.12
		keelY += u * u * p.hullH * 0.22
	} else if t > 0.74 {
		u := (t - 0.74) / 0.26
		if p.isJalboot {
			keelY += math.Pow(u, 2.4) * p.hullH * 0.55
		} else {
			keelY += math.Pow(u, 1.85) * p.hullH * 0.92
		}
	}

	// Sheer line: dip amidships (t ~ 0.50), strong sweep up to stern poop and overhanging bow.
	var sternCurve, bowCurve float64
	if t < 0.50 {
		u := (0.50 - t) / 0.50
		sternCurve = math.Pow(u, 1.75) * p.sternRise
	} else {
		u := (t - 0.50) / 0.50
		bowCurve = math.Pow(u, 1.85) * p.bowRise
	}
	sheerY = p.hullH + sternCurve + bowCurve
	return halfBeam, keelY, sheerY
}

// mdhwsHullZ maps longitudinal t in [0, 1] to Z coordinate.
func mdhwsHullZ(p mdhwsHullParams, t float64) float64 {
	return mdhwsLerp(p.sternZ, p.bowZ, t)
}

// mdhwsHullProfilePoint returns (x, y) on the starboard hull skin at longitudinal t and vertical v in [0, 1] (0=keel, 1=sheer).
func mdhwsHullProfilePoint(p mdhwsHullParams, t, v float64) (x, y float64) {
	halfBeam, keelY, sheerY := mdhwsHullSection(p, t)
	y = mdhwsLerp(keelY, sheerY, v)

	// Wineglass/flare dhow cross section: sharp deadrise at keel, fuller bilge, subtle flare at gunwale.
	sinV := math.Max(0, math.Sin(mdhwsClamp(v, 0, 1)*math.Pi*0.5))
	var shape float64
	if p.isJalboot {
		shape = math.Pow(sinV, 0.62)
	} else if p.isBaghlah {
		shape = math.Pow(sinV, 0.68) * (0.94 + 0.06*v)
	} else {
		shape = math.Pow(sinV, 0.72) * (0.92 + 0.08*v)
	}
	x = halfBeam * shape
	return x, y
}

// --- Hull, keel, stempost, transom & rudder ---

func mdhwsBuildHull(ms *mdhwsMeshSet, p mdhwsHullParams) {
	const (
		nZ = 22
		nV = 12
	)

	// Precompute starboard grid [iz][iv].
	grid := make([][]mdhwsVec3, nZ+1)
	for iz := 0; iz <= nZ; iz++ {
		t := float64(iz) / float64(nZ)
		z := mdhwsHullZ(p, t)
		row := make([]mdhwsVec3, nV+1)
		for iv := 0; iv <= nV; iv++ {
			v := float64(iv) / float64(nV)
			x, y := mdhwsHullProfilePoint(p, t, v)
			row[iv] = mdhwsV3(x, y, z)
		}
		grid[iz] = row
	}

	wallThick := mdhwsClamp(p.width*0.032, 0.07, 0.22)

	// Build port and starboard outer hull planking (split into lime lower hull & teak upper hull)
	// plus inner bulwark planking above the deck line.
	for iz := 0; iz < nZ; iz++ {
		u0 := float64(iz) / float64(nZ) * 4.0
		u1 := float64(iz+1) / float64(nZ) * 4.0
		for iv := 0; iv < nV; iv++ {
			v0 := float64(iv) / float64(nV) * 2.0
			v1 := float64(iv+1) / float64(nV) * 2.0

			p00 := grid[iz][iv]
			p10 := grid[iz+1][iv]
			p11 := grid[iz+1][iv+1]
			p01 := grid[iz][iv+1]

			avgY := 0.25 * (p00.y + p10.y + p11.y + p01.y)
			target := ms.teakHull
			if avgY < p.waterlineY {
				target = ms.hullLime
			}

			// Starboard outer (+X outward normal).
			target.addQuadFlat(p00, p01, p11, p10, u0, v0, u1, v1)

			// Port outer (-X outward normal, mirrored X with reversed winding).
			m00 := mdhwsV3(-p00.x, p00.y, p00.z)
			m10 := mdhwsV3(-p10.x, p10.y, p10.z)
			m11 := mdhwsV3(-p11.x, p11.y, p11.z)
			m01 := mdhwsV3(-p01.x, p01.y, p01.z)
			target.addQuadFlat(m00, m10, m11, m01, u0, v0, u1, v1)

			// Inner bulwark lining for upper strakes above the main deck.
			if iv >= nV-4 {
				inX := func(pt mdhwsVec3) mdhwsVec3 {
					nx := math.Max(0, pt.x-wallThick)
					return mdhwsV3(nx, pt.y, pt.z)
				}
				q00, q10, q11, q01 := inX(p00), inX(p10), inX(p11), inX(p01)
				ms.teakHull.addQuadFlat(q00, q10, q11, q01, u0, v0, u1, v1)

				mq00 := mdhwsV3(-q00.x, q00.y, q00.z)
				mq10 := mdhwsV3(-q10.x, q10.y, q10.z)
				mq11 := mdhwsV3(-q11.x, q11.y, q11.z)
				mq01 := mdhwsV3(-q01.x, q01.y, q01.z)
				ms.teakHull.addQuadFlat(mq00, mq01, mq11, mq10, u0, v0, u1, v1)
			}
		}

		// Gunwale cap rail & decorative ochre sheer strake on both sides.
		s0 := grid[iz][nV]
		s1 := grid[iz+1][nV]
		capH := wallThick * 0.65
		for _, side := range []float64{1, -1} {
			a := mdhwsV3(side*math.Max(0.02, s0.x-wallThick*0.45), s0.y+capH*0.35, s0.z)
			b := mdhwsV3(side*math.Max(0.02, s1.x-wallThick*0.45), s1.y+capH*0.35, s1.z)
			ms.darkTimber.addOrientedBox(a, b, wallThick*0.62, capH*0.55)

			// Painted ochre/accent sheer trim band just below the gunwale.
			t0 := grid[iz][nV-1]
			t1 := grid[iz+1][nV-1]
			ta := mdhwsV3(side*(t0.x+wallThick*0.18), mdhwsLerp(t0.y, s0.y, 0.55), t0.z)
			tb := mdhwsV3(side*(t1.x+wallThick*0.18), mdhwsLerp(t1.y, s1.y, 0.55), t1.z)
			ms.ochreTrim.addOrientedBox(ta, tb, wallThick*0.24, capH*0.52)
		}
	}

	// Interior hull ribs (frames) along the open waist for game-ready silhouette detail.
	for iz := 4; iz <= nZ-4; iz += 2 {
		t := float64(iz) / float64(nZ)
		z := mdhwsHullZ(p, t)
		if z < p.poopStartZ {
			continue
		}
		topPt := grid[iz][nV]
		midPt := grid[iz][nV-4]
		for _, side := range []float64{1, -1} {
			a := mdhwsV3(side*math.Max(0.05, midPt.x-wallThick*1.2), math.Max(p.mainDeckY, midPt.y), z)
			b := mdhwsV3(side*math.Max(0.05, topPt.x-wallThick*1.15), topPt.y-wallThick*0.3, z)
			ms.darkTimber.addOrientedBox(a, b, wallThick*0.38, wallThick*0.42)
		}
	}

	// Squared raked stern transom closing iz == 0.
	sternRow := grid[0]
	for iv := 0; iv < nV; iv++ {
		p0 := sternRow[iv]
		p1 := sternRow[iv+1]
		m0 := mdhwsV3(-p0.x, p0.y, p0.z)
		m1 := mdhwsV3(-p1.x, p1.y, p1.z)
		target := ms.teakHull
		if 0.5*(p0.y+p1.y) < p.waterlineY {
			target = ms.hullLime
		}
		target.addQuadFlat(p0, m0, m1, p1, 1, float64(iv)/float64(nV), 0, float64(iv+1)/float64(nV))
	}

	// Carved ochre stern transom trim panel.
	trBot := sternRow[nV-3]
	trTop := sternRow[nV]
	trMidY := mdhwsLerp(trBot.y, trTop.y, 0.52)
	trW := mdhwsLerp(trBot.x, trTop.x, 0.52) * 1.78
	trH := (trTop.y - trBot.y) * 0.68
	ms.ochreTrim.addBox(0, trMidY, p.sternZ-wallThick*0.28, trW, trH, wallThick*0.36)

	// Heavy dark timber keel resting cleanly at y = 0.
	keelW := mdhwsClamp(p.width*0.055, 0.12, 0.34)
	keelH := mdhwsClamp(p.hullH*0.14, 0.14, 0.38)
	keelStartZ := p.sternZ + p.depth*0.04
	keelEndZ := p.bowZ - p.depth*0.18
	ms.darkTimber.addBox(0, keelH*0.5, 0.5*(keelStartZ+keelEndZ), keelW, keelH, keelEndZ-keelStartZ)

	// Sternpost connecting keel to transom.
	ms.darkTimber.addOrientedBox(
		mdhwsV3(0, keelH*0.4, keelStartZ),
		mdhwsV3(0, sternRow[nV].y, p.sternZ-keelW*0.3),
		keelW*0.52, keelW*0.62,
	)

	// Sweeping overhanging stempost (scimitar curve on sambuk, upright prow on jalboot, grand carved prow on baghlah).
	bowSheerY := grid[nZ][nV].y
	stemBase := mdhwsV3(0, keelH*0.45, keelEndZ)
	stemSegs := 10
	prevStem := stemBase
	for i := 1; i <= stemSegs; i++ {
		u := float64(i) / float64(stemSegs)
		var pt mdhwsVec3
		if p.isJalboot {
			// Nearly upright traditional pearl-diver prow.
			z := mdhwsLerp(keelEndZ, p.bowZ+p.prowOverh*0.45, math.Pow(u, 0.72))
			y := mdhwsLerp(keelH*0.45, bowSheerY+p.hullH*0.24, u)
			pt = mdhwsV3(0, y, z)
		} else if p.isBaghlah {
			// Sweeping royal ocean prow rising high above the bow rail.
			z := mdhwsLerp(keelEndZ, p.bowZ+p.prowOverh, math.Pow(u, 0.88))
			y := mdhwsLerp(keelH*0.45, bowSheerY+p.hullH*0.46, math.Pow(u, 1.15))
			pt = mdhwsV3(0, y, z)
		} else {
			// Sambuk signature scimitar-curved long overhanging stempost.
			z := mdhwsLerp(keelEndZ, p.bowZ+p.prowOverh*1.12, math.Pow(u, 0.85))
			y := mdhwsLerp(keelH*0.45, bowSheerY+p.hullH*0.38, math.Pow(u, 1.25)) + math.Sin(u*math.Pi)*p.hullH*0.08
			pt = mdhwsV3(0, y, z)
		}
		halfW := mdhwsLerp(keelW*0.58, keelW*0.30, u)
		halfH := mdhwsLerp(keelW*0.72, keelW*0.40, u)
		ms.darkTimber.addOrientedBox(prevStem, pt, halfW, halfH)
		prevStem = pt
	}
	// Decorative stemhead cap / finial.
	if p.isBaghlah {
		ms.brass.addLathe(prevStem.x, prevStem.y, prevStem.z, []mdhwsLathePt{
			{keelW * 0.44, 0.0},
			{keelW * 0.62, keelW * 0.45},
			{keelW * 0.28, keelW * 0.85},
			{keelW * 0.48, keelW * 1.15},
			{0.01, keelW * 1.55},
		}, 10, true, true)
	} else {
		ms.ochreTrim.addBox(prevStem.x, prevStem.y+keelW*0.18, prevStem.z, keelW*0.74, keelW*0.64, keelW*0.85)
	}

	// Hung wooden rudder blade at sternpost with brass pintle straps & curved wooden tiller.
	rudTopY := sternRow[nV].y - p.hullH*0.08
	rudBotY := keelH * 0.25
	rudDepth := mdhwsClamp(p.depth*0.062, 0.42, 1.35)
	rudThick := mdhwsClamp(keelW*0.52, 0.06, 0.18)
	rudZ := p.sternZ - rudDepth*0.52
	ms.darkTimber.addBox(0, 0.5*(rudTopY+rudBotY), rudZ, rudThick, rudTopY-rudBotY, rudDepth)

	// Brass pintle straps holding the rudder to the sternpost.
	for _, frac := range []float64{0.25, 0.58, 0.85} {
		sy := mdhwsLerp(rudBotY, rudTopY, frac)
		ms.brass.addBox(0, sy, p.sternZ-rudDepth*0.26, rudThick*1.45, rudThick*0.65, rudDepth*0.62)
	}

	// Wooden rudder stock & curved tiller reaching forward over the poop deck.
	tillerY := p.poopFloorY + mdhwsClamp(p.hullH*0.32, 0.34, 0.72)
	ms.darkTimber.addTaperedTube(
		mdhwsV3(0, rudTopY-0.05, p.sternZ-rudDepth*0.18),
		mdhwsV3(0, tillerY+0.08, p.sternZ-rudDepth*0.06),
		rudThick*0.62, rudThick*0.52, 8, true, true,
	)
	tillerLen := mdhwsClamp(p.depth*0.13, 1.1, 2.8)
	ms.darkTimber.addTaperedTube(
		mdhwsV3(0, tillerY, p.sternZ-rudDepth*0.04),
		mdhwsV3(0, tillerY+0.06, p.sternZ+tillerLen),
		rudThick*0.52, rudThick*0.30, 8, true, true,
	)
	ms.brass.addTaperedTube(
		mdhwsV3(0, tillerY+0.055, p.sternZ+tillerLen*0.88),
		mdhwsV3(0, tillerY+0.062, p.sternZ+tillerLen*1.02),
		rudThick*0.36, rudThick*0.32, 8, true, true,
	)
}

// --- Decks, elevated poop deck, transom gallery & style superstructures ---

func mdhwsBuildDeckAndPoop(ms *mdhwsMeshSet, p mdhwsHullParams) {
	// Main waist deck planking (from poopStartZ to bowZ*0.88).
	const deckSteps = 14
	deckZ0 := p.poopStartZ
	deckZ1 := p.bowZ - p.depth*0.07
	for i := 0; i < deckSteps; i++ {
		z0 := mdhwsLerp(deckZ0, deckZ1, float64(i)/float64(deckSteps))
		z1 := mdhwsLerp(deckZ0, deckZ1, float64(i+1)/float64(deckSteps))
		t0 := (z0 - p.sternZ) / (p.bowZ - p.sternZ)
		t1 := (z1 - p.sternZ) / (p.bowZ - p.sternZ)
		hb0, _, _ := mdhwsHullSection(p, t0)
		hb1, _, _ := mdhwsHullSection(p, t1)
		hb0 *= 0.88
		hb1 *= 0.88

		// Gentle deck camber (crown) at centerline.
		c0 := mdhwsV3(0, p.mainDeckY+0.05, z0)
		c1 := mdhwsV3(0, p.mainDeckY+0.05, z1)
		r0 := mdhwsV3(hb0, p.mainDeckY, z0)
		r1 := mdhwsV3(hb1, p.mainDeckY, z1)
		l0 := mdhwsV3(-hb0, p.mainDeckY, z0)
		l1 := mdhwsV3(-hb1, p.mainDeckY, z1)

		ms.deckPlank.addQuadFlat(c0, c1, r1, r0, 0, float64(i), 1, float64(i+1))
		ms.deckPlank.addQuadFlat(l0, l1, c1, c0, 0, float64(i), 1, float64(i+1))
	}

	// Central cargo hatch coaming in the waist.
	hatchZ := mdhwsLerp(p.poopStartZ, p.bowZ, 0.34)
	hatchW := p.width * 0.36
	hatchL := p.depth * 0.16
	hatchH := mdhwsClamp(p.hullH*0.14, 0.16, 0.36)
	ms.darkTimber.addBox(0, p.mainDeckY+hatchH*0.5, hatchZ, hatchW+0.12, hatchH, hatchL+0.12)
	ms.deckPlank.addBox(0, p.mainDeckY+hatchH+0.04, hatchZ, hatchW, 0.08, hatchL)
	// Transverse hatch plank battens.
	for k := -2; k <= 2; k++ {
		bz := hatchZ + float64(k)*(hatchL*0.21)
		ms.darkTimber.addBox(0, p.mainDeckY+hatchH+0.09, bz, hatchW*0.96, 0.03, 0.06)
	}

	// Elevated aft poop deck (from sternZ to poopStartZ).
	const poopSteps = 7
	for i := 0; i < poopSteps; i++ {
		z0 := mdhwsLerp(p.sternZ+0.08, p.poopStartZ, float64(i)/float64(poopSteps))
		z1 := mdhwsLerp(p.sternZ+0.08, p.poopStartZ, float64(i+1)/float64(poopSteps))
		t0 := (z0 - p.sternZ) / (p.bowZ - p.sternZ)
		t1 := (z1 - p.sternZ) / (p.bowZ - p.sternZ)
		hb0, _, _ := mdhwsHullSection(p, t0)
		hb1, _, _ := mdhwsHullSection(p, t1)
		hb0 *= 0.90
		hb1 *= 0.90

		y0 := p.poopFloorY + (1.0-float64(i)/float64(poopSteps))*p.hullH*0.07
		y1 := p.poopFloorY + (1.0-float64(i+1)/float64(poopSteps))*p.hullH*0.07
		ms.deckPlank.addQuadFlat(
			mdhwsV3(-hb0, y0, z0),
			mdhwsV3(-hb1, y1, z1),
			mdhwsV3(hb1, y1, z1),
			mdhwsV3(hb0, y0, z0),
			0, float64(i), 2, float64(i+1),
		)
	}

	// Forward bulkhead closing the step from main deck up to the poop deck.
	poopT := (p.poopStartZ - p.sternZ) / (p.bowZ - p.sternZ)
	poopHalfW, _, _ := mdhwsHullSection(p, poopT)
	poopHalfW *= 0.88
	bulkH := p.poopFloorY - p.mainDeckY
	ms.teakHull.addBox(0, p.mainDeckY+bulkH*0.5, p.poopStartZ, poopHalfW*2.0, bulkH, 0.14)

	// Cabin entrance doorway in the poop bulkhead (port-center) & wooden companionway steps (starboard).
	doorW := mdhwsClamp(poopHalfW*0.42, 0.45, 1.05)
	doorH := bulkH * 0.78
	if doorH > 0.35 {
		ms.darkTimber.addBox(-poopHalfW*0.26, p.mainDeckY+doorH*0.5, p.poopStartZ+0.08, doorW+0.12, doorH+0.08, 0.08)
		ms.ochreTrim.addBox(-poopHalfW*0.26, p.mainDeckY+doorH*0.5, p.poopStartZ+0.11, doorW*0.84, doorH*0.86, 0.05)
	}
	stepCount := 4
	stepW := mdhwsClamp(poopHalfW*0.38, 0.38, 0.85)
	for s := 0; s < stepCount; s++ {
		frac := float64(s+1) / float64(stepCount+1)
		sy := p.mainDeckY + bulkH*frac
		sz := p.poopStartZ + (1.0-frac)*0.75 + 0.12
		ms.darkTimber.addBox(poopHalfW*0.40, sy, sz, stepW, 0.06, 0.20)
	}

	// Carved poop deck balustrades & stern taffrail.
	railH := mdhwsClamp(p.hullH*0.28, 0.38, 0.78)
	postR := mdhwsClamp(p.width*0.015, 0.035, 0.08)
	for _, side := range []float64{1, -1} {
		prevTop := mdhwsV3(0, 0, 0)
		for k := 0; k <= 4; k++ {
			frac := float64(k) / 4.0
			z := mdhwsLerp(p.sternZ+0.16, p.poopStartZ-0.08, frac)
			t := (z - p.sternZ) / (p.bowZ - p.sternZ)
			hb, _, _ := mdhwsHullSection(p, t)
			x := side * hb * 0.85
			baseY := p.poopFloorY + (1.0-frac)*p.hullH*0.07
			topPt := mdhwsV3(x, baseY+railH, z)
			ms.darkTimber.addTaperedTube(mdhwsV3(x, baseY, z), topPt, postR, postR*0.85, 6, true, true)
			if k > 0 {
				ms.darkTimber.addOrientedBox(prevTop, topPt, postR*0.9, postR*0.75)
				midA := mdhwsV3(prevTop.x, prevTop.y-railH*0.45, prevTop.z)
				midB := mdhwsV3(topPt.x, topPt.y-railH*0.45, topPt.z)
				ms.ochreTrim.addOrientedBox(midA, midB, postR*0.55, postR*0.55)
			}
			prevTop = topPt
		}
	}

	// Aft taffrail bar across the stern.
	sternHB, _, _ := mdhwsHullSection(p, 0.02)
	sternTopY := p.poopFloorY + p.hullH*0.07 + railH
	ms.darkTimber.addOrientedBox(
		mdhwsV3(-sternHB*0.85, sternTopY, p.sternZ+0.16),
		mdhwsV3(sternHB*0.85, sternTopY, p.sternZ+0.16),
		postR*1.0, postR*0.85,
	)

	// Baghlah ornate carved transom gallery windows & royal spoked ship's wheel.
	if p.isBaghlah {
		mdhwsBuildBaghlahSternGallery(ms, p, sternHB, postR)
	}

	// Jalboot traditional timber-framed cotton shade awning over the aft waist for pearl divers.
	if p.isJalboot {
		mdhwsBuildJalbootAwning(ms, p)
	}

	// Ornate brass stern cabin lantern (present on all styles so -lit works consistently;
	// extra-grand tiered royal lantern on baghlah).
	mdhwsBuildSternLantern(ms, p, sternTopY)
}

func mdhwsBuildBaghlahSternGallery(ms *mdhwsMeshSet, p mdhwsHullParams, sternHB, postR float64) {
	// 5 arched carved transom gallery windows across the high stern castle.
	winY := p.poopFloorY - p.hullH*0.24
	winH := mdhwsClamp(p.hullH*0.24, 0.34, 0.72)
	winSpan := sternHB * 1.48
	winCount := 5
	winW := (winSpan / float64(winCount)) * 0.64
	zWin := p.sternZ - 0.06

	// Carved cornice ledge above & below the stern gallery windows.
	ms.ochreTrim.addBox(0, winY+winH*0.64, zWin-0.06, winSpan*1.08, 0.10, 0.22)
	ms.darkTimber.addBox(0, winY-winH*0.62, zWin-0.05, winSpan*1.04, 0.09, 0.20)
	ms.brass.addBox(0, winY+winH*0.72, zWin-0.08, winSpan*1.06, 0.04, 0.16)

	for i := 0; i < winCount; i++ {
		frac := (float64(i)+0.5)/float64(winCount) - 0.5
		wx := frac * winSpan
		// Glowing / tinted window pane.
		ms.lantern.addBox(wx, winY, zWin, winW, winH, 0.06)
		// Carved dark timber mullions & frame.
		ms.darkTimber.addBox(wx-winW*0.52, winY, zWin-0.02, 0.05, winH+0.08, 0.10)
		ms.darkTimber.addBox(wx+winW*0.52, winY, zWin-0.02, 0.05, winH+0.08, 0.10)
		ms.darkTimber.addBox(wx, winY, zWin-0.025, 0.035, winH, 0.09)
		ms.darkTimber.addBox(wx, winY+winH*0.08, zWin-0.025, winW, 0.035, 0.09)
		// Brass arch finial over each window.
		ms.brass.addBox(wx, winY+winH*0.54, zWin-0.04, winW*0.76, 0.05, 0.08)
	}

	// Spoked wooden helm wheel on the poop deck.
	wheelZ := mdhwsLerp(p.sternZ, p.poopStartZ, 0.55)
	wheelBaseY := p.poopFloorY + p.hullH*0.03
	wheelR := mdhwsClamp(p.hullH*0.26, 0.36, 0.68)
	hubY := wheelBaseY + wheelR*1.15
	// Pedestal stanchions.
	ms.darkTimber.addBox(0, wheelBaseY+wheelR*0.55, wheelZ-0.14, 0.16, wheelR*1.1, 0.16)
	ms.darkTimber.addBox(0, wheelBaseY+wheelR*0.55, wheelZ+0.14, 0.16, wheelR*1.1, 0.16)
	// Axle & brass hub.
	ms.brass.addTaperedTube(mdhwsV3(0, hubY, wheelZ-0.22), mdhwsV3(0, hubY, wheelZ+0.22), 0.07, 0.07, 8, true, true)
	// Wheel rim (oriented in XY plane at wheelZ).
	spokes := 8
	for s := 0; s < spokes; s++ {
		a0 := float64(s) / float64(spokes) * 2.0 * math.Pi
		a1 := float64(s+1) / float64(spokes) * 2.0 * math.Pi
		p0 := mdhwsV3(math.Cos(a0)*wheelR, hubY+math.Sin(a0)*wheelR, wheelZ)
		p1 := mdhwsV3(math.Cos(a1)*wheelR, hubY+math.Sin(a1)*wheelR, wheelZ)
		ms.darkTimber.addOrientedBox(p0, p1, postR*0.75, postR*0.75)
		// Spoke extending past the rim as a handle.
		tip := mdhwsV3(math.Cos(a0)*wheelR*1.22, hubY+math.Sin(a0)*wheelR*1.22, wheelZ)
		ms.darkTimber.addTaperedTube(mdhwsV3(0, hubY, wheelZ), tip, postR*0.55, postR*0.35, 6, true, true)
	}
}

func mdhwsBuildJalbootAwning(ms *mdhwsMeshSet, p mdhwsHullParams) {
	// Rectangular pitched cotton shade canopy over the aft waist.
	z0 := p.poopStartZ + 0.15
	z1 := p.poopStartZ + p.depth*0.24
	tMid := (0.5*(z0+z1) - p.sternZ) / (p.bowZ - p.sternZ)
	hb, _, _ := mdhwsHullSection(p, tMid)
	halfW := hb * 0.74
	eaveY := p.mainDeckY + mdhwsClamp(p.hullH*1.15, 1.25, 2.3)
	ridgeY := eaveY + halfW*0.24
	poleR := mdhwsClamp(p.width*0.014, 0.03, 0.065)

	// 4 vertical corner timber stanchions + longitudinal eaves + ridge pole.
	for _, sx := range []float64{-halfW, halfW} {
		for _, sz := range []float64{z0, z1} {
			ms.darkTimber.addTaperedTube(mdhwsV3(sx, p.mainDeckY, sz), mdhwsV3(sx, eaveY, sz), poleR, poleR*0.85, 6, true, true)
		}
		ms.darkTimber.addTaperedTube(mdhwsV3(sx, eaveY, z0), mdhwsV3(sx, eaveY, z1), poleR*0.8, poleR*0.8, 6, true, true)
	}
	ms.darkTimber.addTaperedTube(mdhwsV3(0, ridgeY, z0-0.08), mdhwsV3(0, ridgeY, z1+0.08), poleR*0.9, poleR*0.9, 6, true, true)

	// Double-sided sloped cotton shade cloth (with subtle sag).
	thick := 0.025
	for _, side := range []float64{1, -1} {
		a0 := mdhwsV3(0, ridgeY, z0)
		a1 := mdhwsV3(0, ridgeY, z1)
		b0 := mdhwsV3(side*halfW, eaveY, z0)
		b1 := mdhwsV3(side*halfW, eaveY, z1)
		if side > 0 {
			ms.lateenSail.addQuadFlat(a0, a1, b1, b0, 0, 0, 1, 1)
			ms.lateenSail.addQuadFlat(
				a0.add(mdhwsV3(0, -thick, 0)),
				b0.add(mdhwsV3(0, -thick, 0)),
				b1.add(mdhwsV3(0, -thick, 0)),
				a1.add(mdhwsV3(0, -thick, 0)),
				0, 0, 1, 1,
			)
		} else {
			ms.lateenSail.addQuadFlat(a0, b0, b1, a1, 0, 0, 1, 1)
			ms.lateenSail.addQuadFlat(
				a0.add(mdhwsV3(0, -thick, 0)),
				a1.add(mdhwsV3(0, -thick, 0)),
				b1.add(mdhwsV3(0, -thick, 0)),
				b0.add(mdhwsV3(0, -thick, 0)),
				0, 0, 1, 1,
			)
		}
	}
}

func mdhwsBuildSternLantern(ms *mdhwsMeshSet, p mdhwsHullParams, sternTopY float64) {
	scale := 1.0
	if p.isBaghlah {
		scale = 1.42
	} else if p.isJalboot {
		scale = 0.85
	}
	baseR := mdhwsClamp(p.width*0.042, 0.11, 0.26) * scale
	lanH := baseR * 2.35
	postH := mdhwsClamp(p.hullH*0.42, 0.48, 1.15) * scale
	lanZ := p.sternZ - baseR*0.45
	lanBaseY := sternTopY + postH*0.58

	// Curved wrought-brass stern bracket rising from the taffrail.
	ms.brass.addTaperedTube(
		mdhwsV3(0, sternTopY-0.06, p.sternZ+0.14),
		mdhwsV3(0, lanBaseY, lanZ+baseR*0.25),
		baseR*0.18, baseR*0.13, 8, true, true,
	)

	// Hammered brass hexagonal base pedestal.
	ms.brass.addLathe(0, lanBaseY, lanZ, []mdhwsLathePt{
		{baseR * 0.28, 0.0},
		{baseR * 0.72, lanH * 0.12},
		{baseR * 0.92, lanH * 0.22},
		{baseR * 0.82, lanH * 0.26},
	}, 6, true, true)

	// Glowing lantern glass core (6-sided faceted prism).
	glassY0 := lanBaseY + lanH*0.24
	glassY1 := lanBaseY + lanH*0.74
	ms.lantern.addLathe(0, 0, lanZ, []mdhwsLathePt{
		{baseR * 0.68, glassY0},
		{baseR * 0.78, glassY1},
	}, 6, true, true)

	// Brass corner cage ribs around the lantern glass.
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		a := mdhwsV3(ca*baseR*0.74, glassY0, lanZ+sa*baseR*0.74)
		b := mdhwsV3(ca*baseR*0.84, glassY1, lanZ+sa*baseR*0.84)
		ms.brass.addTaperedTube(a, b, baseR*0.075, baseR*0.075, 5, true, true)
	}

	// Ornate domed brass pagoda/crescent cap & finial.
	ms.brass.addLathe(0, glassY1-0.01, lanZ, []mdhwsLathePt{
		{baseR * 0.98, 0.0},
		{baseR * 0.88, lanH * 0.10},
		{baseR * 0.56, lanH * 0.22},
		{baseR * 0.20, lanH * 0.30},
		{baseR * 0.26, lanH * 0.36},
		{0.01, lanH * 0.48},
	}, 6, true, true)
}

// --- Masts, lateen yards, billowing triangular sails & rigging ---

func mdhwsBuildRiggingAndSails(ms *mdhwsMeshSet, p mdhwsHullParams, opts mdhwsOptions, rng *mdhwsRNG) {
	// Main mast: forward-raked (~11 degrees), stepped slightly forward of amidships.
	mainBaseZ := p.depth * 0.07
	if p.isJalboot {
		mainBaseZ = p.depth * 0.04
	}
	mainMastH := p.height * 0.72
	mainRakeZ := mainMastH * math.Tan(11.0*math.Pi/180.0)
	mainBase := mdhwsV3(0, p.mainDeckY-0.05, mainBaseZ)
	mainTop := mdhwsV3(0, p.mainDeckY+mainMastH, mainBaseZ+mainRakeZ)
	mainR0 := mdhwsClamp(p.width*0.042, 0.09, 0.24)
	mainR1 := mainR0 * 0.54

	mdhwsAddMastAndLateenRig(ms, p, mainBase, mainTop, mainR0, mainR1, opts.Sail, 1.0, rng)

	// Baghlah grand ocean trader carries a second aft mizzen mast and lateen sail on the poop deck.
	if p.isBaghlah {
		mizBaseZ := mdhwsLerp(p.sternZ, p.poopStartZ, 0.36)
		mizMastH := p.height * 0.44
		mizRakeZ := mizMastH * math.Tan(8.5*math.Pi/180.0)
		mizBase := mdhwsV3(0, p.poopFloorY, mizBaseZ)
		mizTop := mdhwsV3(0, p.poopFloorY+mizMastH, mizBaseZ+mizRakeZ)
		mizR0 := mainR0 * 0.68
		mizR1 := mizR0 * 0.55

		mdhwsAddMastAndLateenRig(ms, p, mizBase, mizTop, mizR0, mizR1, opts.Sail, 0.62, rng)
	}
}

func mdhwsAddMastAndLateenRig(ms *mdhwsMeshSet, p mdhwsHullParams, mastBase, mastTop mdhwsVec3, r0, r1, sailFactor, scale float64, rng *mdhwsRNG) {
	// Mast partner collar at deck.
	ms.darkTimber.addLathe(mastBase.x, mastBase.y, mastBase.z, []mdhwsLathePt{
		{r0 * 1.75, 0.0},
		{r0 * 1.55, r0 * 1.1},
		{r0 * 1.18, r0 * 1.35},
	}, 10, true, true)

	// Tapered main spar.
	ms.darkTimber.addTaperedTube(mastBase, mastTop, r0, r1, 12, true, true)

	// Masthead sheave block (calcet) & brass finial.
	ms.darkTimber.addBox(mastTop.x, mastTop.y+r1*0.6, mastTop.z, r1*2.4, r1*2.2, r1*3.0)
	ms.brass.addLathe(mastTop.x, mastTop.y+r1*1.7, mastTop.z, []mdhwsLathePt{
		{r1 * 1.0, 0.0},
		{r1 * 1.35, r1 * 0.9},
		{r1 * 0.55, r1 * 1.8},
		{0.01, r1 * 2.8},
	}, 8, true, true)

	// Diagonal lateen yard spar (farman), slung at ~86% of mast height, angled sharply up-and-aft.
	slingPt := mdhwsLerpV3(mastBase, mastTop, 0.84).add(mdhwsV3(r0*1.15, 0, 0))
	yardFwdLen := p.depth * 0.34 * scale
	yardAftLen := p.depth * 0.56 * scale
	// Angle yard so its high aft peak reaches near opts.Height.
	targetPeakY := p.height * (0.985*scale + (1.0-scale)*0.72)
	if scale < 0.9 {
		targetPeakY = mastTop.y + p.height*0.18
	}
	aftRise := math.Max(p.height*0.18*scale, targetPeakY-slingPt.y)
	aftDir := mdhwsV3(0.04, aftRise, -yardAftLen).norm()
	yardPeak := slingPt.add(aftDir.mul(math.Hypot(aftRise, yardAftLen)))
	yardTack := slingPt.sub(aftDir.mul(yardFwdLen))
	// Keep forward yard end well above the bow deck.
	minTackY := p.mainDeckY + p.hullH*0.58
	if yardTack.y < minTackY {
		yardTack.y = minTackY
	}

	yardR := r1 * 0.88
	// Two lashed overlapping yard spars (authentic Arab farman construction).
	midYard := mdhwsLerpV3(yardTack, yardPeak, 0.45)
	ms.darkTimber.addTaperedTube(yardTack, midYard, yardR*0.65, yardR*1.05, 10, true, true)
	ms.darkTimber.addTaperedTube(midYard, yardPeak, yardR*1.02, yardR*0.42, 10, true, true)

	// Hemp rope lashings along the yard overlap & sling parrel.
	for k := 0; k < 4; k++ {
		lp := mdhwsLerpV3(yardTack, yardPeak, 0.36+float64(k)*0.06)
		ms.hempRope.addTaperedTube(
			lp.sub(aftDir.mul(yardR*0.9)),
			lp.add(aftDir.mul(yardR*0.9)),
			yardR*1.28, yardR*1.28, 8, true, true,
		)
	}

	// Lateen sail: either billowing triangular canvas or neatly furled roll along the yard.
	ropeR := mdhwsClamp(r0*0.16, 0.015, 0.045)
	if sailFactor <= 0.05 {
		// Furled cotton sail bundled tightly beneath the diagonal yard.
		furlOff := mdhwsV3(yardR*0.35, -yardR*1.35, 0)
		furlA := mdhwsLerpV3(yardTack, yardPeak, 0.06).add(furlOff)
		furlB := mdhwsLerpV3(yardTack, yardPeak, 0.94).add(furlOff)
		ms.lateenSail.addTaperedTube(furlA, furlB, yardR*1.15, yardR*0.85, 10, true, true)
		for k := 1; k <= 6; k++ {
			fp := mdhwsLerpV3(furlA, furlB, float64(k)/7.0)
			ms.hempRope.addTaperedTube(
				fp.sub(aftDir.mul(yardR*0.35)),
				fp.add(aftDir.mul(yardR*0.35)),
				yardR*1.28, yardR*1.28, 8, true, true,
			)
		}
	} else {
		// Clew (lower aft corner of the triangular lateen sail) pulled aft & slightly leeward (+X).
		clewZ := mastBase.z - p.depth*0.34*scale
		if clewZ < p.sternZ+0.35 {
			clewZ = p.sternZ + 0.35
		}
		clewY := mdhwsLerp(p.poopFloorY+p.hullH*0.38, slingPt.y*0.62, 1.0-sailFactor*0.65)
		clewX := p.width * (0.28 + 0.24*sailFactor) * scale
		clewPt := mdhwsV3(clewX, clewY, clewZ)

		mdhwsAddBillowingLateenSail(ms, yardTack, yardPeak, clewPt, sailFactor, scale, p.width, rng)

		// Sheet rope from sail clew to aft deck cleat.
		cleatPt := mdhwsV3(p.width*0.30, p.poopFloorY+0.12, math.Max(p.sternZ+0.45, clewZ-0.35))
		ms.hempRope.addTaperedTube(clewPt, cleatPt, ropeR, ropeR, 6, true, true)
	}

	// Standing & running rigging: forestay, port/starboard shrouds, halyard, and tack line.
	bowTie := mdhwsV3(0, p.mainDeckY+p.hullH*0.52, math.Min(p.bowZ-0.25, mastBase.z+p.depth*0.36*scale))
	ms.hempRope.addTaperedTube(mastTop, bowTie, ropeR*1.15, ropeR*1.15, 6, true, true)

	// Port & starboard shrouds anchored to hull sheer rail.
	shroudZ := mastBase.z - p.depth*0.09*scale
	shroudT := mdhwsClamp((shroudZ-p.sternZ)/(p.bowZ-p.sternZ), 0.08, 0.92)
	shroudHB, _, shroudSheerY := mdhwsHullSection(p, shroudT)
	for _, side := range []float64{1, -1} {
		for _, dz := range []float64{-0.22, 0.22} {
			anchor := mdhwsV3(side*shroudHB*0.92, shroudSheerY, shroudZ+dz*scale)
			ms.hempRope.addTaperedTube(mastTop.add(mdhwsV3(0, -r0*1.4, 0)), anchor, ropeR, ropeR, 6, true, true)
			// Wooden shroud deadeye.
			ms.darkTimber.addBox(anchor.x, anchor.y+0.09, anchor.z, ropeR*3.2, ropeR*3.8, ropeR*2.4)
		}
	}

	// Halyard from masthead down to aft of mast base.
	ms.hempRope.addTaperedTube(
		mastTop,
		mdhwsV3(-r0*0.8, mastBase.y+0.18, mastBase.z-p.depth*0.06*scale),
		ropeR, ropeR, 6, true, true,
	)
	// Tack lashing from forward yard tip to foredeck.
	ms.hempRope.addTaperedTube(
		yardTack,
		mdhwsV3(0, p.mainDeckY+0.25, math.Min(p.bowZ-0.4, yardTack.z)),
		ropeR, ropeR, 6, true, true,
	)
}

func mdhwsAddBillowingLateenSail(ms *mdhwsMeshSet, tack, peak, clew mdhwsVec3, sailFactor, scale, hullW float64, rng *mdhwsRNG) {
	const (
		nU = 14 // along the yard from tack (0) to peak (1)
		nV = 12 // from yard (0) down to clew (1)
	)

	// Billow direction: predominantly +X (leeward wind belly) with slight outward normal blend.
	yardVec := peak.sub(tack)
	clewVec := clew.sub(tack)
	planeN := yardVec.cross(clewVec).norm()
	if planeN.x < 0 {
		planeN = planeN.mul(-1)
	}
	billowDir := planeN.mul(0.75).add(mdhwsV3(1, 0.08, 0)).norm()
	billowAmp := hullW * (0.22 + 0.34*sailFactor) * scale * (0.95 + rng.rangeFloat(0, 0.10))
	sailThick := mdhwsClamp(hullW*0.007, 0.014, 0.036)

	// Build curved surface grid [iu][iv]. At iv=nV all points converge cleanly near the clew.
	pts := make([][]mdhwsVec3, nU+1)
	for iu := 0; iu <= nU; iu++ {
		u := float64(iu) / float64(nU)
		yardPt := mdhwsLerpV3(tack, peak, u)
		row := make([]mdhwsVec3, nV+1)
		for iv := 0; iv <= nV; iv++ {
			v := float64(iv) / float64(nV)
			// Triangular interpolation from yard edge (v=0) to clew corner (v=1).
			basePt := mdhwsLerpV3(yardPt, clew, v)

			// Smooth aerodynamic wind-belly curve peaking mid-sail and vanishing at yard & clew.
			bellyU := math.Max(0, math.Sin(u*math.Pi))
			bellyV := math.Max(0, math.Sin(v*math.Pi))
			// Extra subtle luff fullness near the yard.
			belly := math.Pow(bellyU, 0.85) * math.Pow(bellyV, 0.78) * billowAmp
			// Gentle cloth scalloped panel ripple along the sail.
			ripple := math.Sin(u*math.Pi*6.0) * bellyV * billowAmp * 0.018

			row[iv] = basePt.add(billowDir.mul(belly + ripple))
		}
		pts[iu] = row
	}

	// Emit both front (+billowDir) and back (-billowDir) faces with proper outward normals
	// so the sail looks solid and richly shaded from both port and starboard views.
	off := billowDir.mul(sailThick * 0.5)
	for iu := 0; iu < nU; iu++ {
		u0 := float64(iu) / float64(nU)
		u1 := float64(iu+1) / float64(nU)
		for iv := 0; iv < nV; iv++ {
			v0 := float64(iv) / float64(nV)
			v1 := float64(iv+1) / float64(nV)

			p00 := pts[iu][iv]
			p10 := pts[iu+1][iv]
			p11 := pts[iu+1][iv+1]
			p01 := pts[iu][iv+1]

			if iv == nV-1 {
				// Final row converges at clew: emit clean single triangles (avoid degenerate zero-area quads).
				f0, f1, f2 := p00.add(off), p10.add(off), clew.add(off)
				b0, b1, b2 := p00.sub(off), p10.sub(off), clew.sub(off)
				ms.lateenSail.addTriFlat(f0, f2, f1, u0, v0, 0.5, 1, u1, v0)
				ms.lateenSail.addTriFlat(b0, b1, b2, u0, v0, u1, v0, 0.5, 1)
			} else {
				f00, f10, f11, f01 := p00.add(off), p10.add(off), p11.add(off), p01.add(off)
				b00, b10, b11, b01 := p00.sub(off), p10.sub(off), p11.sub(off), p01.sub(off)
				ms.lateenSail.addQuadFlat(f00, f01, f11, f10, u0, v0, u1, v1)
				ms.lateenSail.addQuadFlat(b00, b10, b11, b01, u0, v0, u1, v1)
			}
		}
	}

	// Bolt-rope edging along the leech (peak -> clew) and foot (tack -> clew) for crisp sail trim.
	boltR := mdhwsClamp(hullW*0.008, 0.015, 0.035)
	for iv := 0; iv < nV; iv++ {
		ms.hempRope.addTaperedTube(pts[nU][iv], pts[nU][iv+1], boltR, boltR, 5, false, false)
		ms.hempRope.addTaperedTube(pts[0][iv], pts[0][iv+1], boltR, boltR, 5, false, false)
	}
}

// --- Deck cargo: amphorae, water jars, spice sacks, rope coils & wooden anchor ---

func mdhwsBuildDeckProps(ms *mdhwsMeshSet, p mdhwsHullParams, rng *mdhwsRNG) {
	// 1. Terracotta amphorae & Gulf water jars (habb) clustered near the waist bulwark.
	jarBaseY := p.mainDeckY + 0.02
	jarScale := mdhwsClamp(p.width*0.11, 0.24, 0.52)
	jarSpots := [][2]float64{
		{-p.width * 0.27, p.depth * 0.14},
		{-p.width * 0.24, p.depth * 0.19},
		{p.width * 0.26, p.depth * 0.16},
	}
	if p.isBaghlah {
		jarSpots = append(jarSpots, [2]float64{p.width * 0.23, p.depth * 0.21})
	}
	for _, sp := range jarSpots {
		jx := sp[0] + rng.rangeFloat(-0.04, 0.04)*p.width*0.2
		jz := sp[1] + rng.rangeFloat(-0.04, 0.04)*p.depth*0.1
		sc := jarScale * rng.rangeFloat(0.86, 1.12)
		mdhwsAddAmphora(ms, jx, jarBaseY, jz, sc)
	}

	// 2. Coiled hemp rigging stacks on foredeck and mid-waist.
	coilR := mdhwsClamp(p.width*0.085, 0.18, 0.42)
	mdhwsAddRopeCoil(ms, p.width*0.18, jarBaseY, p.depth*0.28, coilR, 3)
	mdhwsAddRopeCoil(ms, -p.width*0.16, jarBaseY, p.poopStartZ+p.depth*0.09, coilR*0.88, 2)

	// 3. Traditional wooden-stocked anchor lashed at the starboard foredeck rail.
	anchorZ := p.bowZ - p.depth*0.18
	anchorT := mdhwsClamp((anchorZ-p.sternZ)/(p.bowZ-p.sternZ), 0.1, 0.92)
	anchorHB, _, anchorSheerY := mdhwsHullSection(p, anchorT)
	mdhwsAddWoodenAnchor(ms, anchorHB*0.72, anchorSheerY-0.12, anchorZ, mdhwsClamp(p.width*0.24, 0.55, 1.25))

	// 4. Style-specific deck cargo & maritime gear.
	switch {
	case p.isJalboot:
		// Woven pearl-diving baskets (dayyin) & weighted dive stones along the port/starboard waist.
		basketR := mdhwsClamp(p.width*0.09, 0.20, 0.40)
		for k := 0; k < 3; k++ {
			bz := p.poopStartZ + p.depth*(0.10+float64(k)*0.09)
			bx := -p.width * 0.25
			mdhwsAddDivingBasket(ms, bx, jarBaseY, bz, basketR)
		}
		// Pearl diver chest on the starboard waist.
		ms.darkTimber.addBox(p.width*0.22, jarBaseY+basketR*0.6, p.poopStartZ+p.depth*0.16, basketR*1.8, basketR*1.2, basketR*2.4)
		ms.brass.addBox(p.width*0.22, jarBaseY+basketR*1.22, p.poopStartZ+p.depth*0.16, basketR*1.84, 0.04, basketR*0.22)

	case p.isBaghlah:
		// Ornate brass-bound royal trade chests & stacked spice bales in the waist.
		chestS := mdhwsClamp(p.width*0.16, 0.36, 0.78)
		for k := 0; k < 2; k++ {
			cz := p.poopStartZ + p.depth*(0.08+float64(k)*0.10)
			cx := -p.width * 0.22
			ms.darkTimber.addBox(cx, jarBaseY+chestS*0.42, cz, chestS*1.15, chestS*0.84, chestS*1.55)
			ms.ochreTrim.addBox(cx, jarBaseY+chestS*0.86, cz, chestS*1.08, chestS*0.12, chestS*1.48)
			ms.brass.addBox(cx, jarBaseY+chestS*0.44, cz-chestS*0.52, chestS*1.18, chestS*0.86, 0.05)
			ms.brass.addBox(cx, jarBaseY+chestS*0.44, cz+chestS*0.52, chestS*1.18, chestS*0.86, 0.05)
		}
		mdhwsAddSpiceSackCluster(ms, p.width*0.22, jarBaseY, p.poopStartZ+p.depth*0.11, mdhwsClamp(p.width*0.14, 0.30, 0.65), rng)

	default: // sambuk
		// Stacked burlap spice cargo bales & sacks lashed with hemp cordage amidships.
		baleS := mdhwsClamp(p.width*0.15, 0.32, 0.68)
		mdhwsAddSpiceSackCluster(ms, -p.width*0.22, jarBaseY, p.poopStartZ+p.depth*0.12, baleS, rng)
		mdhwsAddSpiceSackCluster(ms, p.width*0.21, jarBaseY, p.poopStartZ+p.depth*0.14, baleS*0.92, rng)
	}
}

func mdhwsAddAmphora(ms *mdhwsMeshSet, cx, baseY, cz, sc float64) {
	ms.terracotta.addLathe(cx, baseY, cz, []mdhwsLathePt{
		{sc * 0.24, 0.0},
		{sc * 0.46, sc * 0.32},
		{sc * 0.56, sc * 0.72},
		{sc * 0.44, sc * 1.08},
		{sc * 0.22, sc * 1.32},
		{sc * 0.20, sc * 1.56},
		{sc * 0.30, sc * 1.70},
		{sc * 0.24, sc * 1.74},
	}, 10, true, true)
	// Twin curved terracotta handles.
	for _, side := range []float64{1, -1} {
		a := mdhwsV3(cx+side*sc*0.22, baseY+sc*1.52, cz)
		mid := mdhwsV3(cx+side*sc*0.48, baseY+sc*1.32, cz)
		b := mdhwsV3(cx+side*sc*0.44, baseY+sc*1.04, cz)
		ms.terracotta.addTaperedTube(a, mid, sc*0.06, sc*0.06, 6, true, true)
		ms.terracotta.addTaperedTube(mid, b, sc*0.06, sc*0.06, 6, true, true)
	}
}

func mdhwsAddRopeCoil(ms *mdhwsMeshSet, cx, baseY, cz, majorR float64, layers int) {
	minorR := majorR * 0.18
	for i := 0; i < layers; i++ {
		r := majorR * (1.0 - float64(i)*0.10)
		cy := baseY + minorR + float64(i)*minorR*1.65
		ms.hempRope.addTorus(cx, cy, cz, r, minorR, 14, 7)
	}
}

func mdhwsAddWoodenAnchor(ms *mdhwsMeshSet, cx, cy, cz, size float64) {
	shankR := size * 0.055
	// Main iron/dark timber shank lying along Z.
	a := mdhwsV3(cx, cy, cz-size*0.45)
	b := mdhwsV3(cx, cy+size*0.12, cz+size*0.45)
	ms.darkTimber.addTaperedTube(a, b, shankR, shankR*0.85, 8, true, true)
	// Cross wooden anchor stock near the ring end.
	ms.darkTimber.addOrientedBox(
		b.add(mdhwsV3(-size*0.36, -size*0.04, -size*0.08)),
		b.add(mdhwsV3(size*0.36, size*0.04, -size*0.08)),
		shankR*1.15, shankR*0.95,
	)
	// Twin curved flukes at the crown end.
	for _, side := range []float64{1, -1} {
		flukeTip := a.add(mdhwsV3(side*size*0.34, size*0.08, size*0.26))
		ms.darkTimber.addTaperedTube(a, flukeTip, shankR*0.9, shankR*0.42, 6, true, true)
	}
	// Brass anchor ring.
	ms.brass.addTorus(b.x, b.y+shankR*1.2, b.z+shankR*0.6, shankR*1.7, shankR*0.38, 10, 6)
}

func mdhwsAddDivingBasket(ms *mdhwsMeshSet, cx, baseY, cz, r float64) {
	ms.burlap.addLathe(cx, baseY, cz, []mdhwsLathePt{
		{r * 0.72, 0.0},
		{r * 0.96, r * 0.55},
		{r * 1.04, r * 1.15},
		{r * 0.92, r * 1.20},
	}, 10, true, true)
	// Hemp rim binding.
	ms.hempRope.addTorus(cx, baseY+r*1.16, cz, r*0.98, r*0.08, 12, 6)
}

func mdhwsAddSpiceSackCluster(ms *mdhwsMeshSet, cx, baseY, cz, sc float64, rng *mdhwsRNG) {
	// Bottom two rectangular woven spice bales.
	for _, dz := range []float64{-sc * 0.52, sc * 0.52} {
		ox := rng.rangeFloat(-0.05, 0.05) * sc
		ms.burlap.addBox(cx+ox, baseY+sc*0.34, cz+dz, sc*1.15, sc*0.68, sc*0.86)
		// Hemp rope lashing straps around each bale.
		ms.hempRope.addBox(cx+ox, baseY+sc*0.34, cz+dz, sc*1.19, sc*0.72, sc*0.08)
		ms.hempRope.addBox(cx+ox, baseY+sc*0.34, cz+dz, sc*0.08, sc*0.72, sc*0.90)
	}
	// Rounded burlap spice sack resting on top.
	ms.burlap.addLathe(cx, baseY+sc*0.66, cz, []mdhwsLathePt{
		{sc * 0.42, 0.0},
		{sc * 0.52, sc * 0.24},
		{sc * 0.44, sc * 0.54},
		{sc * 0.18, sc * 0.74},
		{sc * 0.24, sc * 0.86},
	}, 10, true, true)
	ms.hempRope.addTorus(cx, baseY+sc*1.38, cz, sc*0.20, sc*0.04, 10, 6)
}

// --- Material palette & scene assembly ---

func mdhwsOchreTrimColor(style string) math3d.Vec4 {
	switch style {
	case "jalboot":
		return math3d.Vec4{X: 0.18, Y: 0.46, Z: 0.50, W: 1.0} // coastal Gulf turquoise-teal trim
	case "baghlah":
		return math3d.Vec4{X: 0.62, Y: 0.18, Z: 0.14, W: 1.0} // royal crimson-ochre trim
	default: // sambuk
		return math3d.Vec4{X: 0.78, Y: 0.50, Z: 0.16, W: 1.0} // warm Arabian gold-ochre trim
	}
}

func mdhwsLanternColors(lit bool) (math3d.Vec4, math3d.Vec3) {
	if lit {
		return math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.42, W: 1.0}, math3d.Vec3{X: 2.40, Y: 1.45, Z: 0.35}
	}
	return math3d.Vec4{X: 0.34, Y: 0.25, Z: 0.14, W: 1.0}, math3d.Vec3{}
}

func mdhwsBuildScene(opts mdhwsOptions) (*scenemodel.Built, mdhwsReport, error) {
	rng := mdhwsNewRNG(opts.Seed)
	ms := mdhwsNewMeshSet()
	p := mdhwsComputeHullParams(opts)

	mdhwsBuildHull(ms, p)
	mdhwsBuildDeckAndPoop(ms, p)
	mdhwsBuildRiggingAndSails(ms, p, opts, rng)
	mdhwsBuildDeckProps(ms, p, rng)

	// Ground mesh cleanly so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, pos := range sm.positions {
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		for _, sm := range ms.all() {
			for i, pos := range sm.positions {
				sm.positions[i] = math3d.Vec3{X: pos.X, Y: float32(float64(pos.Y) - minY), Z: pos.Z}
			}
		}
	}

	lanternBase, lanternEmit := mdhwsLanternColors(opts.Lit)

	entries := []struct {
		sm  *mdhwsSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.teakHull,
			mat: scenemodel.Material{
				Name:        "dhow_teak_hull",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.42, Y: 0.25, Z: 0.13, W: 1.0},
				Roughness:   0.62,
				Metallic:    0.04,
			},
		},
		{
			sm: ms.darkTimber,
			mat: scenemodel.Material{
				Name:      "dhow_dark_timber",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.13, Z: 0.07, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.05,
			},
		},
		{
			sm: ms.deckPlank,
			mat: scenemodel.Material{
				Name:      "dhow_deck_plank",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.42, Z: 0.24, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.03,
			},
		},
		{
			sm: ms.hullLime,
			mat: scenemodel.Material{
				Name:      "dhow_hull_lime",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.81, Z: 0.74, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.ochreTrim,
			mat: scenemodel.Material{
				Name:      "dhow_ochre_trim",
				BaseColor: mdhwsOchreTrimColor(opts.Style),
				Roughness: 0.50,
				Metallic:  0.08,
			},
		},
		{
			sm: ms.lateenSail,
			mat: scenemodel.Material{
				Name:      "dhow_lateen_sail",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.86, Z: 0.75, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.hempRope,
			mat: scenemodel.Material{
				Name:      "dhow_hemp_rope",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.45, Z: 0.28, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.terracotta,
			mat: scenemodel.Material{
				Name:      "dhow_terracotta",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.33, Z: 0.20, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.burlap,
			mat: scenemodel.Material{
				Name:      "dhow_burlap_cargo",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.43, Z: 0.29, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.brass,
			mat: scenemodel.Material{
				Name:      "dhow_brass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.22, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sm: ms.lantern,
			mat: scenemodel.Material{
				Name:      "dhow_lantern_glow",
				BaseColor: lanternBase,
				Emissive:  lanternEmit,
				Roughness: 0.16,
				Metallic:  0.05,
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
	node := scene3d.NewNode("dhowsail")
	if err := root.AddChild(node); err != nil {
		return nil, mdhwsReport{}, fmt.Errorf("gen mesh dhow: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dhowsail": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dhowsail",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mdhwsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Sail:      opts.Sail,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdhwsCleanVec3(bMin),
		BoundsMax: mdhwsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdhwsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mdhwsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdhowsail-*.tmp")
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

func mdhwsWriteGLB(outPath string, opts mdhwsOptions) (mdhwsReport, error) {
	built, rep, err := mdhwsBuildScene(opts)
	if err != nil {
		return mdhwsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdhwsReport{}, fmt.Errorf("gen mesh dhow: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdhwsReport{}, fmt.Errorf("gen mesh dhow: mkdir: %w", err)
	}
	if err := mdhwsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdhwsReport{}, fmt.Errorf("gen mesh dhow: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
