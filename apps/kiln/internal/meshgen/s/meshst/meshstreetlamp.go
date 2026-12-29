package meshst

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/l/meshla"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mstlDefaultPreset = "victorian"
	mstlDefaultScale  = 1.0
	mstlDefaultSeed   = int64(1)
	mstlMinScale      = 0.1
	mstlMaxScale      = 10.0
)

var MeshstreetlampCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshstreetlamp",
	Summary: "Generate procedural urban streetlamp and highway light-pole GLBs (victorian, highway, boulevard, modern, stadium, cyber), and two plain street lights with a colour and glow of your own",
	Define:  mstlDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"gooseneck", "streetlamp"}, {"scifi-mast", "scifi"}},
	Command: meshla.LampCommand,
})

type mstlOptions struct {
	preset string
	scale  float64
	arms   int
	lit    bool
	banner bool
	finish string
	seed   int64
}

type mstlResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Arms      int        `json:"arms"`
	Lit       bool       `json:"lit"`
	Banner    bool       `json:"banner"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mstlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		arms    int
		lit     bool
		banner  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mstlDefaultPreset, "streetlamp `style`: victorian, highway, boulevard, modern, stadium, or cyber")
	fs.Float64Var(&scale, "scale", mstlDefaultScale, "uniform scale `factor` (0.1..10.0)")
	fs.IntVar(&arms, "arms", 1, "number of luminaire `arms` (1 or 2; boulevard defaults to 2 when omitted)")
	fs.BoolVar(&lit, "lit", true, "enable emissive glowing bulb or diffuser lens")
	fs.BoolVar(&banner, "banner", false, "include vertical street banner flag bracket")
	fs.StringVar(&finish, "finish", "", "metal `finish`: black, galvanized, bronze, rusted, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mstlDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh streetlamp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh streetlamp needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "victorian", "highway", "boulevard", "modern", "stadium", "cyber":
		default:
			return clikit.Usagef("-style must be victorian, highway, boulevard, modern, stadium, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mstlMinScale || scale > mstlMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mstlMinScale, mstlMaxScale, scale)
		}

		armsExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "arms" {
				armsExplicit = true
			}
		})
		if !armsExplicit && presetNorm == "boulevard" {
			arms = 2
		}
		if arms != 1 && arms != 2 {
			return clikit.Usagef("-arms must be 1 or 2, got %d", arms)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm == "" {
			finishNorm = mstlDefaultFinishForPreset(presetNorm)
		} else {
			switch finishNorm {
			case "black", "galvanized", "bronze", "rusted", "cyber":
			default:
				return clikit.Usagef("-finish must be black, galvanized, bronze, rusted, or cyber, got %q", finish)
			}
		}

		opts := mstlOptions{
			preset: presetNorm,
			scale:  scale,
			arms:   arms,
			lit:    lit,
			banner: banner,
			finish: finishNorm,
			seed:   seed,
		}

		rep, err := mstlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		rep.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshstreetlamp"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, arms=%d, lit=%t, banner=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Arms, rep.Lit, rep.Banner, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &rep, &rep.Result)
	}
}

func mstlDefaultFinishForPreset(preset string) string {
	switch preset {
	case "highway", "stadium":
		return "galvanized"
	case "boulevard":
		return "bronze"
	case "cyber":
		return "cyber"
	default:
		return "black"
	}
}

// --- Deterministic PRNG ---

type mstlRNG struct {
	state uint64
}

func mstlNewRNG(seed int64) *mstlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mstlRNG{state: s}
}

func (r *mstlRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mstlRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Vector helpers ---

type mstlVec3 struct {
	x, y, z float64
}

func mstlV3(x, y, z float64) mstlVec3 { return mstlVec3{x, y, z} }

func (v mstlVec3) add(o mstlVec3) mstlVec3 { return mstlVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mstlVec3) sub(o mstlVec3) mstlVec3 { return mstlVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mstlVec3) mul(s float64) mstlVec3  { return mstlVec3{v.x * s, v.y * s, v.z * s} }
func (v mstlVec3) dot(o mstlVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mstlVec3) cross(o mstlVec3) mstlVec3 {
	return mstlVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mstlVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mstlVec3) norm() mstlVec3 {
	l := v.len()
	if l < 1e-12 {
		return mstlVec3{0, 1, 0}
	}
	return mstlVec3{v.x / l, v.y / l, v.z / l}
}
func (v mstlVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type mstlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mstlSubmesh) addVertex(p, n mstlVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mstlSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mstlSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mstlSubmesh) addFlatQuad(p0, p1, p2, p3 mstlVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addQuad(i0, i1, i2, i3)
}

func (sm *mstlSubmesh) scaleAndShift(scale, shiftY float64) {
	for i, p := range sm.positions {
		sm.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

type mstlMeshSet struct {
	pole    *mstlSubmesh
	trim    *mstlSubmesh
	glass   *mstlSubmesh
	emitter *mstlSubmesh
	footing *mstlSubmesh
	banner  *mstlSubmesh
}

func mstlNewMeshSet() *mstlMeshSet {
	return &mstlMeshSet{
		pole:    &mstlSubmesh{},
		trim:    &mstlSubmesh{},
		glass:   &mstlSubmesh{},
		emitter: &mstlSubmesh{},
		footing: &mstlSubmesh{},
		banner:  &mstlSubmesh{},
	}
}

func (ms *mstlMeshSet) all() []*mstlSubmesh {
	return []*mstlSubmesh{ms.pole, ms.trim, ms.glass, ms.emitter, ms.footing, ms.banner}
}

// --- Primitive builders ---

// mstlAddBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mstlAddBox(sm *mstlSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sm.addFlatQuad(mstlV3(x0, y0, z1), mstlV3(x1, y0, z1), mstlV3(x1, y1, z1), mstlV3(x0, y1, z1), 0, 0, 1, 1)
	// -Z back
	sm.addFlatQuad(mstlV3(x1, y0, z0), mstlV3(x0, y0, z0), mstlV3(x0, y1, z0), mstlV3(x1, y1, z0), 0, 0, 1, 1)
	// +X right
	sm.addFlatQuad(mstlV3(x1, y0, z1), mstlV3(x1, y0, z0), mstlV3(x1, y1, z0), mstlV3(x1, y1, z1), 0, 0, 1, 1)
	// -X left
	sm.addFlatQuad(mstlV3(x0, y0, z0), mstlV3(x0, y0, z1), mstlV3(x0, y1, z1), mstlV3(x0, y1, z0), 0, 0, 1, 1)
	// +Y top
	sm.addFlatQuad(mstlV3(x0, y1, z1), mstlV3(x1, y1, z1), mstlV3(x1, y1, z0), mstlV3(x0, y1, z0), 0, 0, 1, 1)
	// -Y bottom
	sm.addFlatQuad(mstlV3(x0, y0, z0), mstlV3(x1, y0, z0), mstlV3(x1, y0, z1), mstlV3(x0, y0, z1), 0, 0, 1, 1)
}

// mstlAddOrientedBox appends a box with local basis (right, up, fwd) centered at center.
func mstlAddOrientedBox(sm *mstlSubmesh, center, right, up, fwd mstlVec3, sx, sy, sz float64) {
	rx := right.norm().mul(sx * 0.5)
	ry := up.norm().mul(sy * 0.5)
	rz := fwd.norm().mul(sz * 0.5)

	p := func(ax, ay, az float64) mstlVec3 {
		return center.add(rx.mul(ax)).add(ry.mul(ay)).add(rz.mul(az))
	}

	sm.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, 1, 1)
	sm.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, 1, 1)
	sm.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, 1, 1)
	sm.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, 1, 1)
	sm.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, 1, 1)
	sm.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, 1, 1)
}

func mstlOrthoBasis(axis mstlVec3) (u, v mstlVec3) {
	a := axis.norm()
	ref := mstlV3(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mstlV3(1, 0, 0)
	}
	u = ref.cross(a).norm()
	v = a.cross(u).norm()
	return u, v
}

// mstlAddCylinder appends a tapered cylinder between p0 and p1 with optional fluting and caps.
func mstlAddCylinder(sm *mstlSubmesh, p0, p1 mstlVec3, r0, r1 float64, segs int, fluteDepth float64, fluteCount int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	height := axis.len()
	if height < 1e-9 {
		return
	}
	dir := axis.mul(1.0 / height)
	bu, bv := mstlOrthoBasis(dir)

	radiusAt := func(baseR, theta float64) float64 {
		if fluteDepth > 0 && fluteCount > 0 {
			return baseR * (1.0 - fluteDepth*(0.5+0.5*math.Cos(theta*float64(fluteCount))))
		}
		return baseR
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / height

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		theta := t * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := bu.mul(ct).add(bv.mul(st))
		n := radDir.add(dir.mul(slope)).norm()

		rr0 := radiusAt(r0, theta)
		rr1 := radiusAt(r1, theta)
		ring0[i] = sm.addVertex(p0.add(radDir.mul(rr0)), n, t, 0)
		ring1[i] = sm.addVertex(p1.add(radDir.mul(rr1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		nDown := dir.mul(-1)
		cIdx := sm.addVertex(p0, nDown, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rr := radiusAt(r0, theta)
			pos := p0.add(bu.mul(ct * rr)).add(bv.mul(st * rr))
			ring[i] = sm.addVertex(pos, nDown, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := sm.addVertex(p1, dir, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rr := radiusAt(r1, theta)
			pos := p1.add(bu.mul(ct * rr)).add(bv.mul(st * rr))
			ring[i] = sm.addVertex(pos, dir, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

type mstlLathePoint struct {
	r, y float64
}

// mstlAddLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, cz).
func mstlAddLathe(sm *mstlSubmesh, cx, cz float64, profile []mstlLathePoint, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1].r - pt.r
			dy = profile[1].y - pt.y
		case j == len(profile)-1:
			dr = pt.r - profile[j-1].r
			dy = pt.y - profile[j-1].y
		default:
			dr = profile[j+1].r - profile[j-1].r
			dy = profile[j+1].y - profile[j-1].y
		}
		// Outward normal in (r, y) plane for upward profile is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		vCoord := float64(j) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			theta := t * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			pos := mstlV3(cx+ct*pt.r, pt.y, cz+st*pt.r)
			n := mstlV3(ct*nr, ny, st*nr)
			ring[i] = sm.addVertex(pos, n, t, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			sm.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
	if capBottom && profile[0].r > 1e-6 {
		y0 := profile[0].y
		r0 := profile[0].r
		n := mstlV3(0, -1, 0)
		cIdx := sm.addVertex(mstlV3(cx, y0, cz), n, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			ring[i] = sm.addVertex(mstlV3(cx+ct*r0, y0, cz+st*r0), n, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ring[i], ring[i+1])
		}
	}
	if capTop && profile[len(profile)-1].r > 1e-6 {
		last := profile[len(profile)-1]
		n := mstlV3(0, 1, 0)
		cIdx := sm.addVertex(mstlV3(cx, last.y, cz), n, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			ring[i] = sm.addVertex(mstlV3(cx+ct*last.r, last.y, cz+st*last.r), n, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ring[i+1], ring[i])
		}
	}
}

// mstlAddSphere appends a UV sphere centered at (cx, cy, cz).
func mstlAddSphere(sm *mstlSubmesh, cx, cy, cz, radius float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mstlV3(sp*ct, cp, sp*st)
			pos := mstlV3(cx+n.x*radius, cy+n.y*radius, cz+n.z*radius)
			row[i] = sm.addVertex(pos, n, u, v)
		}
		grid[j] = row
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			sm.addQuad(grid[j][i], grid[j+1][i], grid[j+1][i+1], grid[j][i+1])
		}
	}
}

// mstlAddTube sweeps a tapered circular cross-section along pts with parallel-transport frames.
func mstlAddTube(sm *mstlSubmesh, pts []mstlVec3, rStart, rEnd float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	nPts := len(pts)
	tangents := make([]mstlVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mstlVec3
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

	uVec, vVec := mstlOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Re-orthogonalize uVec against new tangent to minimize twist.
			t := tangents[i]
			uProj := uVec.sub(t.mul(uVec.dot(t)))
			if uProj.len() < 1e-6 {
				uVec, vVec = mstlOrthoBasis(t)
			} else {
				uVec = uProj.norm()
				vVec = t.cross(uVec).norm()
			}
		}
		frac := float64(i) / float64(nPts-1)
		rad := rStart + (rEnd-rStart)*frac
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := uVec.mul(ct).add(vVec.mul(st)).norm()
			pos := pts[i].add(n.mul(rad))
			ring[s] = sm.addVertex(pos, n, u, frac)
		}
		rings[i] = ring
	}
	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			sm.addQuad(rings[i][s], rings[i][s+1], rings[i+1][s+1], rings[i+1][s])
		}
	}
	if capEnds {
		// Start cap
		nStart := tangents[0].mul(-1)
		c0 := sm.addVertex(pts[0], nStart, 0.5, 0.5)
		u0, v0 := mstlOrthoBasis(tangents[0])
		rCap0 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := float64(s) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			pos := pts[0].add(u0.mul(ct * rStart)).add(v0.mul(st * rStart))
			rCap0[s] = sm.addVertex(pos, nStart, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			sm.addTri(c0, rCap0[s+1], rCap0[s])
		}
		// End cap
		last := nPts - 1
		nEnd := tangents[last]
		c1 := sm.addVertex(pts[last], nEnd, 0.5, 0.5)
		rCap1 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := float64(s) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			pos := pts[last].add(uVec.mul(ct * rEnd)).add(vVec.mul(st * rEnd))
			rCap1[s] = sm.addVertex(pos, nEnd, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			sm.addTri(c1, rCap1[s], rCap1[s+1])
		}
	}
}

func mstlCubicBezier(p0, p1, p2, p3 mstlVec3, steps int) []mstlVec3 {
	pts := make([]mstlVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = p0.mul(b0).add(p1.mul(b1)).add(p2.mul(b2)).add(p3.mul(b3))
	}
	return pts
}

// mstlAddStreetBanner attaches a vertical street banner flag bracket with a gently rippled fabric panel.
func mstlAddStreetBanner(ms *mstlMeshSet, rng *mstlRNG, mountY, poleR, dirX float64, height, width float64, cyber bool) {
	topY := mountY + height*0.5
	botY := mountY - height*0.5
	innerX := dirX * (poleR + 0.04)
	outerX := dirX * (poleR + 0.04 + width)

	// Collar rings and horizontal mounting rods.
	mstlAddCylinder(ms.trim, mstlV3(0, topY-0.025, 0), mstlV3(0, topY+0.025, 0), poleR+0.025, poleR+0.025, 12, 0, 0, true, true)
	mstlAddCylinder(ms.trim, mstlV3(0, botY-0.025, 0), mstlV3(0, botY+0.025, 0), poleR+0.025, poleR+0.025, 12, 0, 0, true, true)
	mstlAddCylinder(ms.trim, mstlV3(0, topY, 0), mstlV3(outerX+dirX*0.04, topY, 0), 0.014, 0.012, 8, 0, 0, true, true)
	mstlAddCylinder(ms.trim, mstlV3(0, botY, 0), mstlV3(outerX+dirX*0.04, botY, 0), 0.014, 0.012, 8, 0, 0, true, true)

	if cyber {
		// Angular cyber projector end-caps on the banner arm.
		mstlAddBox(ms.trim, outerX+dirX*0.04, topY, 0, 0.06, 0.045, 0.05)
		mstlAddBox(ms.trim, outerX+dirX*0.04, botY, 0, 0.06, 0.045, 0.05)
	} else {
		// Small decorative ball finials on rod ends.
		mstlAddSphere(ms.trim, outerX+dirX*0.055, topY, 0, 0.024, 6, 8)
		mstlAddSphere(ms.trim, outerX+dirX*0.055, botY, 0, 0.024, 6, 8)
	}

	// Rippled double-sided fabric banner panel.
	cols, rows := 6, 10
	phase := rng.rangeFloat(0, 2.0*math.Pi)
	amp := 0.022
	if cyber {
		amp = 0.004
	}
	grid := make([][]uint32, rows+1)
	for r := 0; r <= rows; r++ {
		vf := float64(r) / float64(rows)
		y := botY + 0.025 + (height-0.05)*vf
		row := make([]uint32, cols+1)
		// Pin top and bottom edges to the rods; allow wave ripple in the middle.
		vEnv := math.Sin(vf * math.Pi)
		for c := 0; c <= cols; c++ {
			uf := float64(c) / float64(cols)
			x := innerX + (outerX-innerX)*uf
			z := amp * vEnv * math.Sin(uf*2.2*math.Pi+vf*1.6*math.Pi+phase)
			dzdu := amp * vEnv * 2.2 * math.Pi * math.Cos(uf*2.2*math.Pi+vf*1.6*math.Pi+phase)
			n := mstlV3(-dzdu*0.2, 0, 1).norm()
			row[c] = ms.banner.addVertex(mstlV3(x, y, z), n, uf, vf)
		}
		grid[r] = row
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if dirX >= 0 {
				ms.banner.addQuad(grid[r][c], grid[r][c+1], grid[r+1][c+1], grid[r+1][c])
			} else {
				ms.banner.addQuad(grid[r][c+1], grid[r][c], grid[r+1][c], grid[r+1][c+1])
			}
		}
	}
}

// --- Preset builders ---

// mstlAddVictorianLantern builds a hexagonal glass gas lantern cage, stepped hood, finial, and glowing mantle.
func mstlAddVictorianLantern(ms *mstlMeshSet, cx, baseY, cz float64) {
	// Support cup / frog base.
	mstlAddLathe(ms.trim, cx, cz, []mstlLathePoint{
		{0.055, baseY},
		{0.085, baseY + 0.05},
		{0.145, baseY + 0.11},
		{0.130, baseY + 0.13},
	}, 6, true, true)

	// 6 vertical lantern corner bars & tapered hexagonal glass panes.
	glassBotY := baseY + 0.12
	glassTopY := baseY + 0.56
	rBot, rTop := 0.135, 0.195
	for i := 0; i < 6; i++ {
		a0 := float64(i) * math.Pi / 3.0
		a1 := float64(i+1) * math.Pi / 3.0
		p0 := mstlV3(cx+math.Cos(a0)*rBot, glassBotY, cz+math.Sin(a0)*rBot)
		p1 := mstlV3(cx+math.Cos(a0)*rTop, glassTopY, cz+math.Sin(a0)*rTop)
		mstlAddCylinder(ms.trim, p0, p1, 0.011, 0.011, 6, 0, 0, true, true)

		// Glass pane slightly inset from the corner ribs.
		g0 := mstlV3(cx+math.Cos(a0)*(rBot-0.008), glassBotY+0.01, cz+math.Sin(a0)*(rBot-0.008))
		g1 := mstlV3(cx+math.Cos(a1)*(rBot-0.008), glassBotY+0.01, cz+math.Sin(a1)*(rBot-0.008))
		g2 := mstlV3(cx+math.Cos(a1)*(rTop-0.008), glassTopY-0.01, cz+math.Sin(a1)*(rTop-0.008))
		g3 := mstlV3(cx+math.Cos(a0)*(rTop-0.008), glassTopY-0.01, cz+math.Sin(a0)*(rTop-0.008))
		ms.glass.addFlatQuad(g0, g1, g2, g3, 0, 0, 1, 1)
	}

	// Upper horizontal hexagonal cornice ring + stepped lantern roof cap + finial spike.
	mstlAddLathe(ms.trim, cx, cz, []mstlLathePoint{
		{rTop + 0.015, glassTopY - 0.01},
		{rTop + 0.045, glassTopY + 0.025},
		{rTop + 0.025, glassTopY + 0.05},
		{0.115, glassTopY + 0.19},
		{0.065, glassTopY + 0.25},
		{0.080, glassTopY + 0.28},
		{0.042, glassTopY + 0.32},
		{0.012, glassTopY + 0.44},
		{0.003, glassTopY + 0.48},
	}, 6, true, true)

	// Inner gas burner stem and warm glowing mantle.
	mstlAddCylinder(ms.trim, mstlV3(cx, glassBotY, cz), mstlV3(cx, glassBotY+0.14, cz), 0.014, 0.010, 8, 0, 0, false, true)
	mstlAddSphere(ms.emitter, cx, glassBotY+0.21, cz, 0.058, 8, 12)
}

func mstlBuildVictorian(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Octagonal concrete curb footing.
	mstlAddLathe(ms.footing, 0, 0, []mstlLathePoint{
		{0.34, 0.0},
		{0.34, 0.10},
		{0.30, 0.15},
	}, 8, true, true)

	// Ornate octagonal cast-iron pedestal base.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.26, 0.15},
		{0.26, 0.28},
		{0.22, 0.35},
		{0.19, 0.92},
		{0.22, 0.98},
		{0.16, 1.08},
		{0.115, 1.18},
	}, 8, true, true)

	// Tapered fluted cast-iron shaft.
	shaftTopY := 3.55
	mstlAddCylinder(ms.pole, mstlV3(0, 1.18, 0), mstlV3(0, shaftTopY, 0), 0.095, 0.058, 24, 0.10, 12, false, true)

	// Decorative collar rings along the shaft.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.088, 2.78},
		{0.108, 2.84},
		{0.108, 2.89},
		{0.082, 2.94},
	}, 16, true, true)

	// Classic ladder rest crossbar with spherical end finials.
	ladderY := 2.86
	mstlAddCylinder(ms.trim, mstlV3(-0.32, ladderY, 0), mstlV3(0.32, ladderY, 0), 0.018, 0.018, 8, 0, 0, true, true)
	mstlAddSphere(ms.trim, -0.34, ladderY, 0, 0.032, 8, 10)
	mstlAddSphere(ms.trim, 0.34, ladderY, 0, 0.032, 8, 10)

	// Top capital collar.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.058, shaftTopY - 0.06},
		{0.095, shaftTopY},
		{0.115, shaftTopY + 0.06},
		{0.075, shaftTopY + 0.11},
	}, 12, true, true)

	if opts.arms == 1 {
		// Single central hexagonal lantern with four scrolled frog brackets.
		for i := 0; i < 4; i++ {
			a := float64(i) * math.Pi * 0.5
			ca, sa := math.Cos(a), math.Sin(a)
			pts := mstlCubicBezier(
				mstlV3(ca*0.065, shaftTopY-0.12, sa*0.065),
				mstlV3(ca*0.18, shaftTopY-0.04, sa*0.18),
				mstlV3(ca*0.19, shaftTopY+0.12, sa*0.19),
				mstlV3(ca*0.11, shaftTopY+0.18, sa*0.11),
				8,
			)
			mstlAddTube(ms.trim, pts, 0.012, 0.010, 6, true)
		}
		mstlAddVictorianLantern(ms, 0, shaftTopY+0.10, 0)
	} else {
		// Twin ornate scrolled S-arms with two gas lanterns and a central turned finial.
		mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
			{0.065, shaftTopY + 0.11},
			{0.080, shaftTopY + 0.18},
			{0.035, shaftTopY + 0.30},
			{0.010, shaftTopY + 0.45},
			{0.002, shaftTopY + 0.50},
		}, 12, true, true)

		for _, dir := range []float64{-1.0, 1.0} {
			armPts := mstlCubicBezier(
				mstlV3(dir*0.05, shaftTopY+0.02, 0),
				mstlV3(dir*0.36, shaftTopY+0.26, 0),
				mstlV3(dir*0.58, shaftTopY+0.12, 0),
				mstlV3(dir*0.64, shaftTopY+0.18, 0),
				12,
			)
			mstlAddTube(ms.trim, armPts, 0.024, 0.018, 10, true)

			// Under-brace scroll.
			scrollPts := mstlCubicBezier(
				mstlV3(dir*0.065, shaftTopY-0.28, 0),
				mstlV3(dir*0.24, shaftTopY-0.20, 0),
				mstlV3(dir*0.34, shaftTopY-0.02, 0),
				mstlV3(dir*0.42, shaftTopY+0.13, 0),
				10,
			)
			mstlAddTube(ms.trim, scrollPts, 0.014, 0.011, 8, true)

			mstlAddVictorianLantern(ms, dir*0.64, shaftTopY+0.18, 0)
		}
	}

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 2.20, 0.085, 1.0, 1.05, 0.46, false)
	}
}

// mstlAddCobraHead attaches an aerodynamic highway cobra-head LED luminaire at tipPos extending along dirX.
func mstlAddCobraHead(ms *mstlMeshSet, tipPos mstlVec3, dirX float64) {
	// Main sleek die-cast housing.
	cx := tipPos.x + dirX*0.28
	cy := tipPos.y - 0.01
	mstlAddBox(ms.trim, cx, cy+0.035, 0, 0.62, 0.085, 0.28)
	// Tapered nose cap.
	mstlAddBox(ms.trim, cx+dirX*0.35, cy+0.028, 0, 0.14, 0.065, 0.21)
	// Rear mounting collar.
	mstlAddCylinder(ms.trim, mstlV3(tipPos.x-dirX*0.08, tipPos.y, 0), mstlV3(tipPos.x+dirX*0.04, tipPos.y, 0), 0.048, 0.052, 10, 0, 0, true, true)
	// Top heat-sink cooling fins.
	for i := -2; i <= 2; i++ {
		mstlAddBox(ms.trim, cx, cy+0.09, float64(i)*0.048, 0.46, 0.022, 0.012)
	}
	// Recessed cool-white LED emitter array on underside.
	mstlAddBox(ms.emitter, cx+dirX*0.05, cy-0.012, 0, 0.44, 0.018, 0.19)
	// Curved/flat protective glass diffuser lens slightly below the emitter.
	mstlAddBox(ms.glass, cx+dirX*0.05, cy-0.026, 0, 0.48, 0.014, 0.22)
}

func mstlBuildHighway(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Heavy chamfered concrete foundation pedestal.
	mstlAddLathe(ms.footing, 0, 0, []mstlLathePoint{
		{0.36, 0.0},
		{0.36, 0.34},
		{0.31, 0.42},
	}, 8, true, true)

	// Square steel baseplate and 4 anchor bolts.
	mstlAddBox(ms.trim, 0, 0.44, 0, 0.44, 0.04, 0.44)
	for _, bx := range []float64{-0.16, 0.16} {
		for _, bz := range []float64{-0.16, 0.16} {
			mstlAddCylinder(ms.trim, mstlV3(bx, 0.46, bz), mstlV3(bx, 0.51, bz), 0.022, 0.022, 6, 0, 0, false, true)
		}
	}

	// Tall tapered galvanized aluminum shaft.
	mastTopY := 7.40
	mstlAddCylinder(ms.pole, mstlV3(0, 0.46, 0), mstlV3(0, mastTopY, 0), 0.125, 0.068, 16, 0, 0, false, true)
	// Lower handhole access cover.
	mstlAddBox(ms.trim, 0, 1.05, 0.115, 0.09, 0.24, 0.02)

	dirs := []float64{1.0}
	if opts.arms == 2 {
		dirs = []float64{-1.0, 1.0}
	}
	for _, dir := range dirs {
		// Sweeping curved davit arm.
		pts := mstlCubicBezier(
			mstlV3(0, mastTopY-0.12, 0),
			mstlV3(dir*0.18, mastTopY+0.95, 0),
			mstlV3(dir*0.95, mastTopY+1.25, 0),
			mstlV3(dir*1.85, mastTopY+1.05, 0),
			16,
		)
		mstlAddTube(ms.pole, pts, 0.062, 0.038, 12, true)
		mstlAddCobraHead(ms, pts[len(pts)-1], dir)
	}

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 3.60, 0.102, 1.0, 1.45, 0.58, false)
	}
}

// mstlAddBoulevardGlobe builds a frosted spherical milk-glass globe with bronze cup holder, finial, and inner emitter.
func mstlAddBoulevardGlobe(ms *mstlMeshSet, cx, baseY, cz float64) {
	// Decorative bronze cup & collar.
	mstlAddLathe(ms.trim, cx, cz, []mstlLathePoint{
		{0.042, baseY},
		{0.075, baseY + 0.04},
		{0.125, baseY + 0.09},
		{0.115, baseY + 0.12},
	}, 14, true, true)

	globeCenterY := baseY + 0.28
	// Inner glowing bulb core.
	mstlAddSphere(ms.emitter, cx, globeCenterY, cz, 0.078, 8, 12)
	// Frosted spherical milk-glass globe.
	mstlAddSphere(ms.glass, cx, globeCenterY, cz, 0.205, 14, 20)
	// Top bronze cap and acorn finial.
	mstlAddLathe(ms.trim, cx, cz, []mstlLathePoint{
		{0.095, globeCenterY + 0.185},
		{0.070, globeCenterY + 0.22},
		{0.028, globeCenterY + 0.26},
		{0.036, globeCenterY + 0.29},
		{0.010, globeCenterY + 0.35},
	}, 12, true, true)
}

func mstlBuildBoulevard(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Stepped circular stone curb plinth.
	mstlAddLathe(ms.footing, 0, 0, []mstlLathePoint{
		{0.38, 0.0},
		{0.38, 0.12},
		{0.32, 0.18},
	}, 16, true, true)

	// Ornate European cast pedestal with molded rings.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.27, 0.18},
		{0.25, 0.36},
		{0.20, 0.44},
		{0.18, 0.96},
		{0.21, 1.04},
		{0.14, 1.16},
		{0.105, 1.26},
	}, 16, true, true)

	// Tapered fluted Parisian post.
	shaftTopY := 3.75
	mstlAddCylinder(ms.pole, mstlV3(0, 1.26, 0), mstlV3(0, shaftTopY, 0), 0.092, 0.056, 20, 0.07, 10, false, true)

	// Mid-shaft decorative ring & hanging flower-basket / banner bracket arm.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.080, 2.65},
		{0.105, 2.71},
		{0.105, 2.76},
		{0.078, 2.82},
	}, 16, true, true)

	// Top ornate capital & central spire.
	mstlAddLathe(ms.trim, 0, 0, []mstlLathePoint{
		{0.056, shaftTopY - 0.05},
		{0.095, shaftTopY + 0.02},
		{0.115, shaftTopY + 0.09},
		{0.068, shaftTopY + 0.16},
		{0.042, shaftTopY + 0.30},
		{0.055, shaftTopY + 0.34},
		{0.015, shaftTopY + 0.48},
	}, 14, true, true)

	dirs := []float64{1.0}
	if opts.arms == 2 {
		dirs = []float64{-1.0, 1.0}
	}
	for _, dir := range dirs {
		// Sweeping European scrolled arm.
		armPts := mstlCubicBezier(
			mstlV3(dir*0.04, shaftTopY+0.02, 0),
			mstlV3(dir*0.35, shaftTopY+0.42, 0),
			mstlV3(dir*0.64, shaftTopY+0.12, 0),
			mstlV3(dir*0.72, shaftTopY+0.26, 0),
			14,
		)
		mstlAddTube(ms.trim, armPts, 0.026, 0.018, 10, true)

		// Lower decorative C-scroll brace.
		scrollPts := mstlCubicBezier(
			mstlV3(dir*0.065, shaftTopY-0.36, 0),
			mstlV3(dir*0.28, shaftTopY-0.28, 0),
			mstlV3(dir*0.42, shaftTopY-0.05, 0),
			mstlV3(dir*0.48, shaftTopY+0.18, 0),
			12,
		)
		mstlAddTube(ms.trim, scrollPts, 0.014, 0.011, 8, true)

		mstlAddBoulevardGlobe(ms, dir*0.72, shaftTopY+0.26, 0)
	}

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 2.35, 0.084, 1.0, 1.10, 0.48, false)
	} else {
		// Subtle decorative flower-basket hook bracket on the boulevard post.
		hookPts := mstlCubicBezier(
			mstlV3(0.08, 2.74, 0),
			mstlV3(0.24, 2.86, 0),
			mstlV3(0.36, 2.82, 0),
			mstlV3(0.42, 2.72, 0),
			8,
		)
		mstlAddTube(ms.trim, hookPts, 0.012, 0.009, 6, true)
	}
}

func mstlBuildModern(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Minimalist recessed square concrete curb footing.
	mstlAddBox(ms.footing, 0, 0.07, 0, 0.44, 0.14, 0.44)
	// Flush matte base collar.
	mstlAddBox(ms.trim, 0, 0.17, 0, 0.24, 0.06, 0.24)

	// Sleek rectangular architectural light pole.
	poleH := 4.05
	mstlAddBox(ms.pole, 0, 0.20+poleH*0.5, 0, 0.13, poleH, 0.13)
	// Subtle vertical accent reveal groove along front/back.
	mstlAddBox(ms.trim, 0, 0.20+poleH*0.5, 0.068, 0.032, poleH-0.12, 0.01)
	mstlAddBox(ms.trim, 0, 0.20+poleH*0.5, -0.068, 0.032, poleH-0.12, 0.01)

	// Top cap plate.
	topY := 0.20 + poleH
	mstlAddBox(ms.trim, 0, topY+0.02, 0, 0.15, 0.04, 0.15)

	dirs := []float64{1.0}
	if opts.arms == 2 {
		dirs = []float64{-1.0, 1.0}
	}
	for _, dir := range dirs {
		// Cantilevered rectangular blade luminaire.
		bladeLen := 0.92
		cx := dir * (0.065 + bladeLen*0.5)
		by := topY - 0.04
		mstlAddBox(ms.trim, cx, by, 0, bladeLen, 0.065, 0.20)
		// Slim upper chamfer ridge.
		mstlAddBox(ms.pole, cx-dir*0.04, by+0.042, 0, bladeLen*0.86, 0.02, 0.14)
		// Linear cool-white LED emitter strip on underside.
		mstlAddBox(ms.emitter, cx+dir*0.04, by-0.034, 0, bladeLen*0.78, 0.012, 0.13)
		// Flush diffused acrylic/glass lens.
		mstlAddBox(ms.glass, cx+dir*0.04, by-0.044, 0, bladeLen*0.82, 0.010, 0.15)
	}

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 2.55, 0.075, -1.0, 1.15, 0.45, false)
	}
}

// mstlAddFloodlightProjector builds one hooded stadium halogen/LED projector tilted slightly downward.
func mstlAddFloodlightProjector(ms *mstlMeshSet, pos mstlVec3, tiltRad float64) {
	right := mstlV3(1, 0, 0)
	fwd := mstlV3(0, -math.Sin(tiltRad), math.Cos(tiltRad)).norm()
	up := fwd.cross(right).norm()

	// Main projector housing box.
	mstlAddOrientedBox(ms.trim, pos, right, up, fwd, 0.34, 0.24, 0.22)
	// Upper glare visor hood projecting forward.
	visorCenter := pos.add(up.mul(0.115)).add(fwd.mul(0.14))
	mstlAddOrientedBox(ms.trim, visorCenter, right, up, fwd, 0.36, 0.022, 0.14)
	// Rear mounting yoke arm.
	yokeCenter := pos.add(fwd.mul(-0.14))
	mstlAddOrientedBox(ms.pole, yokeCenter, right, up, fwd, 0.08, 0.12, 0.08)
	// Bright reflector emitter face.
	emitCenter := pos.add(fwd.mul(0.112))
	mstlAddOrientedBox(ms.emitter, emitCenter, right, up, fwd, 0.28, 0.18, 0.012)
	// Protective front tempered glass lens.
	glassCenter := pos.add(fwd.mul(0.124))
	mstlAddOrientedBox(ms.glass, glassCenter, right, up, fwd, 0.30, 0.20, 0.010)
}

func mstlBuildStadium(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Massive reinforced concrete foundation block.
	mstlAddLathe(ms.footing, 0, 0, []mstlLathePoint{
		{0.58, 0.0},
		{0.58, 0.55},
		{0.48, 0.68},
	}, 8, true, true)

	// Base steel flange plate with 4 radial gusset ribs.
	mstlAddCylinder(ms.trim, mstlV3(0, 0.68, 0), mstlV3(0, 0.74, 0), 0.38, 0.38, 12, 0, 0, false, true)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(a), math.Sin(a)
		mstlAddOrientedBox(ms.trim, mstlV3(ca*0.24, 0.90, sa*0.24), mstlV3(ca, 0, sa), mstlV3(0, 1, 0), mstlV3(-sa, 0, ca), 0.20, 0.32, 0.03)
	}

	// Tall tapered galvanized floodlight mast.
	mastTopY := 9.80
	mstlAddCylinder(ms.pole, mstlV3(0, 0.74, 0), mstlV3(0, mastTopY, 0), 0.20, 0.105, 16, 0, 0, false, true)

	// Maintenance climbing rungs on -Z side.
	for y := 2.4; y < mastTopY-0.8; y += 0.55 {
		t := (y - 0.74) / (mastTopY - 0.74)
		r := 0.20 + (0.105-0.20)*t
		mstlAddCylinder(ms.trim, mstlV3(-0.14, y, -r-0.06), mstlV3(0.14, y, -r-0.06), 0.012, 0.012, 6, 0, 0, true, true)
		mstlAddCylinder(ms.trim, mstlV3(-0.14, y, -r+0.02), mstlV3(-0.14, y, -r-0.06), 0.012, 0.012, 6, 0, 0, false, false)
		mstlAddCylinder(ms.trim, mstlV3(0.14, y, -r+0.02), mstlV3(0.14, y, -r-0.06), 0.012, 0.012, 6, 0, 0, false, false)
	}

	// Top structural mounting collar and lightning rod.
	mstlAddCylinder(ms.trim, mstlV3(0, mastTopY-0.18, 0), mstlV3(0, mastTopY+0.12, 0), 0.14, 0.14, 12, 0, 0, true, true)
	mstlAddCylinder(ms.trim, mstlV3(0, mastTopY+0.12, 0), mstlV3(0, mastTopY+0.68, 0), 0.018, 0.005, 8, 0, 0, false, true)

	// Crossbar array of 6 hooded projectors (1 tier for arms=1, 2 stacked tiers for arms=2).
	tierYs := []float64{mastTopY + 0.05}
	if opts.arms == 2 {
		tierYs = []float64{mastTopY - 0.22, mastTopY + 0.26}
	}
	barWidth := 2.70
	for _, ty := range tierYs {
		// Horizontal structural I-beam / steel crossbar.
		mstlAddBox(ms.trim, 0, ty, 0.12, barWidth, 0.09, 0.09)
		// Diagonal support struts from mast to crossbar ends.
		mstlAddCylinder(ms.trim, mstlV3(0, ty-0.55, 0), mstlV3(-barWidth*0.42, ty, 0.12), 0.024, 0.022, 8, 0, 0, true, true)
		mstlAddCylinder(ms.trim, mstlV3(0, ty-0.55, 0), mstlV3(barWidth*0.42, ty, 0.12), 0.024, 0.022, 8, 0, 0, true, true)

		// 6 evenly spaced hooded floodlight projectors per crossbar.
		for i := 0; i < 6; i++ {
			frac := float64(i)/5.0 - 0.5
			px := frac * (barWidth - 0.40)
			tilt := 0.34 + rng.rangeFloat(-0.03, 0.03)
			mstlAddFloodlightProjector(ms, mstlV3(px, ty+0.02, 0.24), tilt)
		}
	}

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 4.40, 0.165, 1.0, 1.80, 0.68, false)
	}
}

func mstlBuildCyber(opts mstlOptions, rng *mstlRNG, ms *mstlMeshSet) {
	// Angular beveled concrete/tech pad footing.
	mstlAddLathe(ms.footing, 0, 0, []mstlLathePoint{
		{0.42, 0.0},
		{0.42, 0.12},
		{0.34, 0.20},
	}, 6, true, true)

	// Heavy armored lower tech base housing.
	mstlAddBox(ms.trim, 0, 0.58, 0, 0.36, 0.76, 0.30)
	mstlAddBox(ms.pole, 0, 0.58, 0, 0.42, 0.52, 0.22)
	// Base accent cyan neon strips.
	mstlAddBox(ms.emitter, 0.215, 0.58, 0, 0.015, 0.42, 0.05)
	mstlAddBox(ms.emitter, -0.215, 0.58, 0, 0.015, 0.42, 0.05)

	// Faceted futuristic pylon shaft leaning slightly forward, then straightening.
	shaftTopY := 4.85
	mstlAddCylinder(ms.pole, mstlV3(0, 0.96, 0), mstlV3(0, shaftTopY, 0), 0.14, 0.095, 6, 0, 0, false, true)

	// Armored rib collars along the pylon shaft.
	for _, ry := range []float64{1.65, 2.55, 3.45, 4.35} {
		mstlAddBox(ms.trim, 0, ry, 0, 0.28, 0.08, 0.24)
	}

	// Vertical glowing neon strips running along the pylon faces.
	mstlAddBox(ms.emitter, 0, 2.90, 0.118, 0.032, 3.60, 0.018)
	mstlAddBox(ms.emitter, 0, 2.90, -0.118, 0.032, 3.60, 0.018)

	// Angular cantilevered cyber luminaire arms.
	dirs := []float64{1.0}
	if opts.arms == 2 {
		dirs = []float64{-1.0, 1.0}
	}
	for _, dir := range dirs {
		// Swept angular upper arm struts.
		armPts := []mstlVec3{
			mstlV3(0, shaftTopY-0.18, 0),
			mstlV3(dir*0.42, shaftTopY+0.28, 0),
			mstlV3(dir*1.15, shaftTopY+0.34, 0),
			mstlV3(dir*1.45, shaftTopY+0.20, 0),
		}
		mstlAddTube(ms.pole, armPts, 0.068, 0.048, 6, true)

		// Lower diagonal tension fin.
		mstlAddCylinder(ms.trim, mstlV3(dir*0.08, shaftTopY-0.55, 0), mstlV3(dir*0.72, shaftTopY+0.26, 0), 0.025, 0.020, 6, 0, 0, true, true)

		// Sharp angular luminaire visor head.
		hx := dir * 1.18
		hy := shaftTopY + 0.25
		mstlAddBox(ms.trim, hx, hy+0.03, 0, 0.78, 0.08, 0.26)
		mstlAddBox(ms.pole, hx+dir*0.20, hy+0.08, 0, 0.42, 0.04, 0.18)
		// Glowing side neon accent rail on head.
		mstlAddBox(ms.emitter, hx, hy+0.03, 0.135, 0.64, 0.024, 0.012)
		mstlAddBox(ms.emitter, hx, hy+0.03, -0.135, 0.64, 0.024, 0.012)
		// Underside emitter bar & protective tinted glass diffuser.
		mstlAddBox(ms.emitter, hx+dir*0.04, hy-0.018, 0, 0.62, 0.018, 0.16)
		mstlAddBox(ms.glass, hx+dir*0.04, hy-0.032, 0, 0.66, 0.012, 0.19)
	}

	// Top antenna spike on the pylon crown.
	mstlAddCylinder(ms.trim, mstlV3(0, shaftTopY, 0), mstlV3(0, shaftTopY+0.55, 0), 0.032, 0.008, 6, 0, 0, false, true)
	mstlAddSphere(ms.emitter, 0, shaftTopY+0.56, 0, 0.024, 6, 8)

	if opts.banner {
		mstlAddStreetBanner(ms, rng, 2.95, 0.125, -1.0, 1.45, 0.56, true)
	}
}

// --- Material palette & scene assembly ---

type mstlFinishPalette struct {
	poleColor [3]float32
	poleRough float32
	poleMetal float32
	trimColor [3]float32
	trimRough float32
	trimMetal float32
}

func mstlFinishForName(finish string) mstlFinishPalette {
	switch finish {
	case "galvanized":
		return mstlFinishPalette{
			poleColor: [3]float32{0.66, 0.69, 0.72},
			poleRough: 0.34,
			poleMetal: 0.85,
			trimColor: [3]float32{0.50, 0.53, 0.56},
			trimRough: 0.42,
			trimMetal: 0.80,
		}
	case "bronze":
		return mstlFinishPalette{
			poleColor: [3]float32{0.24, 0.21, 0.15},
			poleRough: 0.44,
			poleMetal: 0.78,
			trimColor: [3]float32{0.46, 0.36, 0.20},
			trimRough: 0.35,
			trimMetal: 0.86,
		}
	case "rusted":
		return mstlFinishPalette{
			poleColor: [3]float32{0.34, 0.18, 0.11},
			poleRough: 0.82,
			poleMetal: 0.35,
			trimColor: [3]float32{0.26, 0.15, 0.10},
			trimRough: 0.86,
			trimMetal: 0.28,
		}
	case "cyber":
		return mstlFinishPalette{
			poleColor: [3]float32{0.11, 0.13, 0.17},
			poleRough: 0.32,
			poleMetal: 0.82,
			trimColor: [3]float32{0.19, 0.22, 0.28},
			trimRough: 0.26,
			trimMetal: 0.88,
		}
	default: // "black" cast-iron / matte-black
		return mstlFinishPalette{
			poleColor: [3]float32{0.09, 0.10, 0.11},
			poleRough: 0.48,
			poleMetal: 0.72,
			trimColor: [3]float32{0.15, 0.16, 0.18},
			trimRough: 0.42,
			trimMetal: 0.78,
		}
	}
}

func mstlBuildScene(opts mstlOptions) (*scenemodel.Built, mstlResult, error) {
	rng := mstlNewRNG(opts.seed)
	ms := mstlNewMeshSet()

	switch opts.preset {
	case "victorian":
		mstlBuildVictorian(opts, rng, ms)
	case "highway":
		mstlBuildHighway(opts, rng, ms)
	case "boulevard":
		mstlBuildBoulevard(opts, rng, ms)
	case "modern":
		mstlBuildModern(opts, rng, ms)
	case "stadium":
		mstlBuildStadium(opts, rng, ms)
	case "cyber":
		mstlBuildCyber(opts, rng, ms)
	default:
		return nil, mstlResult{}, fmt.Errorf("gen mesh streetlamp: unsupported style %q", opts.preset)
	}

	// Ground all geometry cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mstlResult{}, errors.New("gen mesh streetlamp: generated empty mesh")
	}
	shiftY := -minY
	for _, sm := range ms.all() {
		sm.scaleAndShift(opts.scale, shiftY)
	}

	pal := mstlFinishForName(opts.finish)

	// Emitter & glass styling varies by style and -lit flag.
	var emitBase [3]float32
	var emitGlow math3d.Vec3
	glassAlpha := float32(0.36)
	glassColor := [3]float32{0.84, 0.90, 0.94}
	glassRough := float32(0.12)

	switch opts.preset {
	case "victorian":
		emitBase = [3]float32{1.0, 0.80, 0.44}
		emitGlow = math3d.Vec3{X: 2.2, Y: 1.55, Z: 0.65}
	case "boulevard":
		emitBase = [3]float32{1.0, 0.86, 0.58}
		emitGlow = math3d.Vec3{X: 2.0, Y: 1.60, Z: 0.92}
		glassColor = [3]float32{0.96, 0.94, 0.88}
		glassAlpha = 0.68
		glassRough = 0.34
	case "cyber":
		emitBase = [3]float32{0.12, 0.92, 1.0}
		emitGlow = math3d.Vec3{X: 0.30, Y: 2.35, Z: 2.65}
		glassColor = [3]float32{0.55, 0.88, 0.96}
		glassAlpha = 0.44
	default: // highway, modern, stadium
		emitBase = [3]float32{0.92, 0.96, 1.0}
		emitGlow = math3d.Vec3{X: 2.1, Y: 2.25, Z: 2.4}
	}
	if !opts.lit {
		emitBase = [3]float32{0.42, 0.44, 0.46}
		emitGlow = math3d.Vec3{}
	}

	bannerMat := scenemodel.Material{
		Name:        "streetlamp_banner",
		BaseColor:   math3d.Vec4{X: 0.68, Y: 0.16, Z: 0.16, W: 1.0},
		Roughness:   0.82,
		Metallic:    0.02,
		DoubleSided: true,
	}
	if opts.preset == "cyber" {
		bannerMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.82, Z: 0.96, W: 0.62}
		bannerMat.AlphaMode = render3d.AlphaBlend
		bannerMat.Roughness = 0.22
		if opts.lit {
			bannerMat.Emissive = math3d.Vec3{X: 0.18, Y: 1.25, Z: 1.50}
		}
	}

	entries := []struct {
		sm  *mstlSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.pole,
			mat: scenemodel.Material{
				Name:      "streetlamp_pole",
				BaseColor: math3d.Vec4{X: pal.poleColor[0], Y: pal.poleColor[1], Z: pal.poleColor[2], W: 1.0},
				Roughness: pal.poleRough,
				Metallic:  pal.poleMetal,
			},
		},
		{
			sm: ms.trim,
			mat: scenemodel.Material{
				Name:      "streetlamp_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1.0},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sm: ms.glass,
			mat: scenemodel.Material{
				Name:        "streetlamp_glass",
				BaseColor:   math3d.Vec4{X: glassColor[0], Y: glassColor[1], Z: glassColor[2], W: glassAlpha},
				Roughness:   glassRough,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sm: ms.emitter,
			mat: scenemodel.Material{
				Name:      "streetlamp_emitter",
				BaseColor: math3d.Vec4{X: emitBase[0], Y: emitBase[1], Z: emitBase[2], W: 1.0},
				Emissive:  emitGlow,
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sm: ms.footing,
			mat: scenemodel.Material{
				Name:      "streetlamp_footing",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.52, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sm:  ms.banner,
			mat: bannerMat,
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
	node := scene3d.NewNode("streetlamp")
	if err := root.AddChild(node); err != nil {
		return nil, mstlResult{}, fmt.Errorf("gen mesh streetlamp: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"streetlamp": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "streetlamp",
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

	rep := mstlResult{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Arms:      opts.arms,
		Lit:       opts.lit,
		Banner:    opts.banner,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstlCleanVec3(bMin),
		BoundsMax: mstlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mstlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstreetlamp-*.tmp")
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

func mstlWriteGLB(outPath string, opts mstlOptions) (mstlResult, error) {
	built, rep, err := mstlBuildScene(opts)
	if err != nil {
		return mstlResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstlResult{}, fmt.Errorf("gen mesh streetlamp: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstlResult{}, fmt.Errorf("gen mesh streetlamp: mkdir: %w", err)
	}
	if err := mstlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstlResult{}, fmt.Errorf("gen mesh streetlamp: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
