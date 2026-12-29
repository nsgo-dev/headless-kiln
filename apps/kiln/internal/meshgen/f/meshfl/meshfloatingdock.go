package meshfl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfdkDefaultStyle = "marina"
	mfdkDefaultSeed  = int64(1)

	mfdkMinWidth  = 1.5
	mfdkMaxWidth  = 16.0
	mfdkMinDepth  = 1.5
	mfdkMaxDepth  = 24.0
	mfdkMinHeight = 0.25
	mfdkMaxHeight = 1.5
	mfdkMaxCleats = 12
)

var MeshfloatingdockCommand = &clikit.Command{
	Name:    "meshfloatingdock",
	Summary: "Generate procedural floating dock, barrel raft pontoon, and lakeside swim platform GLBs (marina, barrel, swim)",
	Define:  mfdkDefine,
}

type mfdkOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	cleats int
	props  bool
	lit    bool
	seed   int64
}

type mfdkStyleDefaults struct {
	width  float64
	depth  float64
	height float64
	cleats int
}

func mfdkDefaultsForStyle(style string) (mfdkStyleDefaults, bool) {
	switch style {
	case "marina":
		return mfdkStyleDefaults{width: 2.6, depth: 6.4, height: 0.52, cleats: 4}, true
	case "barrel":
		return mfdkStyleDefaults{width: 3.0, depth: 4.4, height: 0.62, cleats: 4}, true
	case "swim":
		return mfdkStyleDefaults{width: 3.6, depth: 3.6, height: 0.48, cleats: 2}, true
	default:
		return mfdkStyleDefaults{}, false
	}
}

type mfdkResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Cleats    int        `json:"cleats"`
	Props     bool       `json:"props"`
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

func mfdkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		cleats  int
		props   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfdkDefaultStyle, "floating dock `style`: marina, barrel, or swim; kiln gen mesh pier makes docks on piles")
	fs.Float64Var(&width, "width", 0, "dock `width` along X in meters (0 uses style default; 1.5..16.0)")
	fs.Float64Var(&depth, "depth", 0, "dock `depth` along Z in meters (0 uses style default; 1.5..24.0)")
	fs.Float64Var(&height, "height", 0, "dock deck `height` above float base in meters (0 uses style default; 0.25..1.5)")
	fs.IntVar(&cleats, "cleats", -1, "number of mooring `cleats` or corner rope posts (-1 uses style default; 0..12)")
	fs.BoolVar(&props, "props", true, "include style-specific deck props (pedestal, crate/lantern, swim ladder & diving board)")
	fs.BoolVar(&lit, "lit", true, "enable emissive glow on shore-power beacon, oil lantern, or solar corner light")
	fs.Int64Var(&seed, "seed", mfdkDefaultSeed, "deterministic PRNG `seed` for plank, drum, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh floatingdock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh floatingdock needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		defs, ok := mfdkDefaultsForStyle(styleNorm)
		if !ok {
			return clikit.Usagef("-style must be marina, barrel, or swim, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] {
			if math.IsNaN(width) || math.IsInf(width, 0) || width < mfdkMinWidth || width > mfdkMaxWidth {
				return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mfdkMinWidth, mfdkMaxWidth, width)
			}
		} else {
			width = defs.width
		}

		if visited["depth"] {
			if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mfdkMinDepth || depth > mfdkMaxDepth {
				return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mfdkMinDepth, mfdkMaxDepth, depth)
			}
		} else {
			depth = defs.depth
		}

		if visited["height"] {
			if math.IsNaN(height) || math.IsInf(height, 0) || height < mfdkMinHeight || height > mfdkMaxHeight {
				return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mfdkMinHeight, mfdkMaxHeight, height)
			}
		} else {
			height = defs.height
		}

		if visited["cleats"] {
			if cleats < 0 || cleats > mfdkMaxCleats {
				return clikit.Usagef("-cleats must be in [0, %d], got %d", mfdkMaxCleats, cleats)
			}
		} else {
			cleats = defs.cleats
		}

		opts := mfdkOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			cleats: cleats,
			props:  props,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mfdkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		rep.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshfloatingdock"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, cleats=%d, props=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Cleats, rep.Props, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &rep, &rep.Result)
	}
}

// --- Deterministic PRNG ---

type mfdkRNG struct {
	state uint64
}

func mfdkNewRNG(seed int64) *mfdkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mfdkRNG{state: s}
}

func (r *mfdkRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mfdkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mfdkRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Vector helpers ---

type mfdkVec3 struct {
	x, y, z float64
}

func mfdkV3(x, y, z float64) mfdkVec3 { return mfdkVec3{x, y, z} }

func (v mfdkVec3) add(o mfdkVec3) mfdkVec3 { return mfdkVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mfdkVec3) sub(o mfdkVec3) mfdkVec3 { return mfdkVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mfdkVec3) mul(s float64) mfdkVec3  { return mfdkVec3{v.x * s, v.y * s, v.z * s} }
func (v mfdkVec3) dot(o mfdkVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mfdkVec3) cross(o mfdkVec3) mfdkVec3 {
	return mfdkVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mfdkVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mfdkVec3) norm() mfdkVec3 {
	l := v.len()
	if l < 1e-12 {
		return mfdkVec3{0, 1, 0}
	}
	return mfdkVec3{v.x / l, v.y / l, v.z / l}
}
func (v mfdkVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type mfdkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mfdkSubmesh) addVertex(p, n mfdkVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mfdkSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mfdkSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mfdkSubmesh) addFlatQuad(p0, p1, p2, p3 mfdkVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addQuad(i0, i1, i2, i3)
}

func (sm *mfdkSubmesh) shiftY(dy float64) {
	for i, p := range sm.positions {
		sm.positions[i] = math3d.Vec3{
			X: p.X,
			Y: float32(float64(p.Y) + dy),
			Z: p.Z,
		}
	}
}

type mfdkMeshSet struct {
	woodDeck  *mfdkSubmesh
	woodFrame *mfdkSubmesh
	floatDrum *mfdkSubmesh
	metal     *mfdkSubmesh
	rubber    *mfdkSubmesh
	rope      *mfdkSubmesh
	accent    *mfdkSubmesh
	lamp      *mfdkSubmesh
}

func mfdkNewMeshSet() *mfdkMeshSet {
	return &mfdkMeshSet{
		woodDeck:  &mfdkSubmesh{},
		woodFrame: &mfdkSubmesh{},
		floatDrum: &mfdkSubmesh{},
		metal:     &mfdkSubmesh{},
		rubber:    &mfdkSubmesh{},
		rope:      &mfdkSubmesh{},
		accent:    &mfdkSubmesh{},
		lamp:      &mfdkSubmesh{},
	}
}

func (ms *mfdkMeshSet) all() []*mfdkSubmesh {
	return []*mfdkSubmesh{
		ms.woodDeck,
		ms.woodFrame,
		ms.floatDrum,
		ms.metal,
		ms.rubber,
		ms.rope,
		ms.accent,
		ms.lamp,
	}
}

// --- Primitive builders ---

// mfdkAddBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mfdkAddBox(sm *mfdkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sm.addFlatQuad(mfdkV3(x0, y0, z1), mfdkV3(x1, y0, z1), mfdkV3(x1, y1, z1), mfdkV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	sm.addFlatQuad(mfdkV3(x1, y0, z0), mfdkV3(x0, y0, z0), mfdkV3(x0, y1, z0), mfdkV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	sm.addFlatQuad(mfdkV3(x1, y0, z1), mfdkV3(x1, y0, z0), mfdkV3(x1, y1, z0), mfdkV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	sm.addFlatQuad(mfdkV3(x0, y0, z0), mfdkV3(x0, y0, z1), mfdkV3(x0, y1, z1), mfdkV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	sm.addFlatQuad(mfdkV3(x0, y1, z1), mfdkV3(x1, y1, z1), mfdkV3(x1, y1, z0), mfdkV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	sm.addFlatQuad(mfdkV3(x0, y0, z0), mfdkV3(x1, y0, z0), mfdkV3(x1, y0, z1), mfdkV3(x0, y0, z1), 0, 0, sx, sz)
}

// mfdkAddOrientedBox appends a box centered at center with orthonormal basis (ux, uy, uz) and sizes (sx, sy, sz).
func mfdkAddOrientedBox(sm *mfdkSubmesh, center, ux, uy, uz mfdkVec3, sx, sy, sz float64) {
	ex := ux.norm().mul(sx * 0.5)
	ey := uy.norm().mul(sy * 0.5)
	ez := uz.norm().mul(sz * 0.5)

	p := func(ax, ay, az float64) mfdkVec3 {
		return center.add(ex.mul(ax)).add(ey.mul(ay)).add(ez.mul(az))
	}

	// +Z
	sm.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, sx, sy)
	// -Z
	sm.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, sx, sy)
	// +X
	sm.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, sz, sy)
	// -X
	sm.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, sz, sy)
	// +Y
	sm.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, sx, sz)
	// -Y
	sm.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, sx, sz)
}

// mfdkOrthoBasis builds two unit vectors perpendicular to axis.
func mfdkOrthoBasis(axis mfdkVec3) (mfdkVec3, mfdkVec3) {
	a := axis.norm()
	ref := mfdkV3(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mfdkV3(1, 0, 0)
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// mfdkAddCylinderSegment appends a cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func mfdkAddCylinderSegment(sm *mfdkSubmesh, p0, p1 mfdkVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.mul(1.0 / length)
	u, v := mfdkOrthoBasis(dir)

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

// mfdkAddTorus appends a torus centered at center, lying in the plane perpendicular to axis.
func mfdkAddTorus(sm *mfdkSubmesh, center, axis mfdkVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	a := axis.norm()
	u, v := mfdkOrthoBasis(a)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2.0 * math.Pi
		radial := u.mul(math.Cos(phi)).add(v.mul(math.Sin(phi)))
		ringCenter := center.add(radial.mul(majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2.0 * math.Pi
			n := radial.mul(math.Cos(theta)).add(a.mul(math.Sin(theta))).norm()
			p := ringCenter.add(n.mul(minorR))
			grid[i][j] = sm.addVertex(p, n, tu*4.0, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sm.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mfdkAddTube sweeps a circular tube of radius r along a 3D polyline.
func mfdkAddTube(sm *mfdkSubmesh, pts []mfdkVec3, r float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	rings := make([][]uint32, len(pts))
	var prevU, prevV mfdkVec3
	vDist := 0.0

	for k, p := range pts {
		var tangent mfdkVec3
		switch {
		case k == 0:
			tangent = pts[1].sub(pts[0]).norm()
		case k == len(pts)-1:
			tangent = pts[k].sub(pts[k-1]).norm()
		default:
			t0 := pts[k].sub(pts[k-1]).norm()
			t1 := pts[k+1].sub(pts[k]).norm()
			sum := t0.add(t1)
			if sum.len() < 1e-6 {
				tangent = t0
			} else {
				tangent = sum.norm()
			}
		}

		if k > 0 {
			vDist += pts[k].sub(pts[k-1]).len()
		}

		var u, v mfdkVec3
		if k == 0 {
			u, v = mfdkOrthoBasis(tangent)
		} else {
			proj := prevU.sub(tangent.mul(prevU.dot(tangent)))
			if proj.len() < 1e-5 {
				u, v = mfdkOrthoBasis(tangent)
			} else {
				u = proj.norm()
				v = tangent.cross(u).norm()
			}
		}
		prevU, prevV = u, v

		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			n := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang))).norm()
			ring[i] = sm.addVertex(p.add(n.mul(r)), n, t, vDist)
		}
		rings[k] = ring
	}

	for k := 0; k < len(pts)-1; k++ {
		for i := 0; i < segs; i++ {
			sm.addQuad(rings[k][i], rings[k][i+1], rings[k+1][i+1], rings[k+1][i])
		}
	}

	if capEnds {
		// Start cap
		tStart := pts[0].sub(pts[1]).norm()
		u0, v0 := mfdkOrthoBasis(tStart)
		c0 := sm.addVertex(pts[0], tStart, 0.5, 0.5)
		r0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u0.mul(ca).add(v0.mul(sa))
			r0[i] = sm.addVertex(pts[0].add(radial.mul(r)), tStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(c0, r0[i], r0[(i+1)%segs])
		}

		// End cap
		last := len(pts) - 1
		tEnd := pts[last].sub(pts[last-1]).norm()
		u1, v1 := mfdkOrthoBasis(tEnd)
		c1 := sm.addVertex(pts[last], tEnd, 0.5, 0.5)
		r1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u1.mul(ca).add(v1.mul(sa))
			r1[i] = sm.addVertex(pts[last].add(radial.mul(r)), tEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(c1, r1[i], r1[(i+1)%segs])
		}
	}
	_ = prevV
}

// --- Shared dock components ---

// mfdkAddPlankDeck lays transverse deck planks across width W and depth D at deckTopY.
func mfdkAddPlankDeck(sm *mfdkSubmesh, w, d, deckTopY, plankThick, plankW, gap, jitterY, jitterLen float64, rng *mfdkRNG) {
	pitch := plankW + gap
	count := int(math.Floor((d + gap) / pitch))
	if count < 2 {
		count = 2
	}
	actualPitch := d / float64(count)
	actualPlankW := actualPitch - gap
	if actualPlankW < 0.04 {
		actualPlankW = actualPitch * 0.85
	}

	zStart := -d*0.5 + actualPitch*0.5
	for i := 0; i < count; i++ {
		z := zStart + float64(i)*actualPitch
		dy := rng.rangeFloat(-jitterY, jitterY)
		dl := rng.rangeFloat(-jitterLen, jitterLen)
		dx := rng.rangeFloat(-jitterLen*0.35, jitterLen*0.35)
		cy := deckTopY - plankThick*0.5 + dy
		mfdkAddBox(sm, dx, cy, z, w+dl, plankThick, actualPlankW)
	}
}

// mfdkAddHornCleat places a classic marine horn mooring cleat at (x, deckY, z) aligned along Z.
func mfdkAddHornCleat(sm *mfdkSubmesh, x, deckY, z float64, scale float64) {
	// Base mounting plate
	mfdkAddBox(sm, x, deckY+0.012*scale, z, 0.065*scale, 0.024*scale, 0.16*scale)
	// Twin riser posts
	mfdkAddCylinderSegment(sm, mfdkV3(x, deckY+0.02*scale, z-0.04*scale), mfdkV3(x, deckY+0.075*scale, z-0.04*scale), 0.016*scale, 0.014*scale, 8, false, false)
	mfdkAddCylinderSegment(sm, mfdkV3(x, deckY+0.02*scale, z+0.04*scale), mfdkV3(x, deckY+0.075*scale, z+0.04*scale), 0.016*scale, 0.014*scale, 8, false, false)
	// Central horn bar + tapered horns
	hornY := deckY + 0.08*scale
	mfdkAddBox(sm, x, hornY, z, 0.032*scale, 0.026*scale, 0.14*scale)
	mfdkAddCylinderSegment(sm, mfdkV3(x, hornY, z+0.065*scale), mfdkV3(x, hornY+0.016*scale, z+0.145*scale), 0.016*scale, 0.008*scale, 8, false, true)
	mfdkAddCylinderSegment(sm, mfdkV3(x, hornY, z-0.065*scale), mfdkV3(x, hornY+0.016*scale, z-0.145*scale), 0.016*scale, 0.008*scale, 8, false, true)
}

// mfdkAddCoiledRope builds a spiral coil of braided dock rope resting on deckY.
func mfdkAddCoiledRope(sm *mfdkSubmesh, cx, deckY, cz, outerR, ropeR float64, turns int, rng *mfdkRNG) {
	if turns < 2 {
		turns = 2
	}
	stepsPerTurn := 16
	totalSteps := turns * stepsPerTurn
	pts := make([]mfdkVec3, 0, totalSteps+1)
	startAngle := rng.rangeFloat(0, 2*math.Pi)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := startAngle + t*float64(turns)*2.0*math.Pi
		r := outerR * (0.28 + 0.72*t)
		y := deckY + ropeR + 0.004*math.Sin(t*math.Pi*4.0)
		pts = append(pts, mfdkV3(cx+r*math.Cos(ang), y, cz+r*math.Sin(ang)))
	}
	mfdkAddTube(sm, pts, ropeR, 7, true)
}

// mfdkAddGuidePileHoop adds a heavy galvanized steel corner guide-pile bracket and circular hoop.
func mfdkAddGuidePileHoop(sm *mfdkSubmesh, x, yMid, z, signX, signZ float64) {
	// L-shaped corner steel mounting gusset
	mfdkAddBox(sm, x-signX*0.04, yMid, z-signZ*0.04, 0.22, 0.16, 0.22)
	// Stand-off arm to hoop
	hoopCenter := mfdkV3(x+signX*0.20, yMid, z+signZ*0.20)
	armStart := mfdkV3(x, yMid, z)
	armMid := armStart.add(hoopCenter).mul(0.5)
	armDir := hoopCenter.sub(armStart)
	armLen := armDir.len()
	u := armDir.norm()
	v := mfdkV3(0, 1, 0)
	w := u.cross(v).norm()
	mfdkAddOrientedBox(sm, armMid, u, v, w, armLen, 0.12, 0.06)

	// Double steel ring hoop (top and bottom collar rings + 4 vertical roller bars)
	hoopR := 0.20
	mfdkAddTorus(sm, hoopCenter.add(mfdkV3(0, 0.055, 0)), mfdkV3(0, 1, 0), hoopR, 0.024, 18, 8)
	mfdkAddTorus(sm, hoopCenter.add(mfdkV3(0, -0.055, 0)), mfdkV3(0, 1, 0), hoopR, 0.024, 18, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := hoopCenter.x + hoopR*math.Cos(ang)
		pz := hoopCenter.z + hoopR*math.Sin(ang)
		mfdkAddCylinderSegment(sm, mfdkV3(px, yMid-0.065, pz), mfdkV3(px, yMid+0.065, pz), 0.022, 0.022, 8, true, true)
	}
}

// --- Style 1: Marina Pontoon Finger-Pier Floating Dock ---

func mfdkBuildMarina(ms *mfdkMeshSet, opts mfdkOptions, rng *mfdkRNG) {
	w, d, h := opts.width, opts.depth, opts.height
	plankThick := 0.045
	frameH := math.Min(0.16, h*0.32)
	floatH := math.Max(0.16, h-plankThick-frameH)
	deckTopY := floatH + frameH + plankThick
	frameMidY := floatH + frameH*0.5

	// 1. HDPE float drums in 2 parallel pontoon rows
	drumW := math.Min(0.72, w*0.34)
	drumSpan := w - drumW - 0.18
	if drumSpan < 0.2 {
		drumSpan = w * 0.45
	}
	drumCols := []float64{-drumSpan * 0.5, drumSpan * 0.5}
	drumCountZ := int(math.Max(2, math.Round(d/1.35)))
	drumPitchZ := (d - 0.24) / float64(drumCountZ)
	drumLenZ := drumPitchZ * 0.86

	for _, cx := range drumCols {
		for iz := 0; iz < drumCountZ; iz++ {
			cz := -d*0.5 + 0.12 + (float64(iz)+0.5)*drumPitchZ
			// Main float tank body
			mfdkAddBox(ms.floatDrum, cx, floatH*0.5, cz, drumW, floatH, drumLenZ)
			// Top mounting flange lip
			mfdkAddBox(ms.floatDrum, cx, floatH-0.02, cz, drumW+0.06, 0.035, drumLenZ+0.04)
			// Molded stiffening ribs on outer side
			for r := -1; r <= 1; r++ {
				rz := cz + float64(r)*drumLenZ*0.28
				mfdkAddBox(ms.floatDrum, cx, floatH*0.48, rz, drumW+0.025, floatH*0.76, 0.04)
			}
		}
	}

	// 2. Structural timber stringers & perimeter rim joists
	rimThick := 0.075
	// Outer longitudinal rim joists
	mfdkAddBox(ms.woodFrame, -w*0.5+rimThick*0.5, frameMidY, 0, rimThick, frameH, d)
	mfdkAddBox(ms.woodFrame, w*0.5-rimThick*0.5, frameMidY, 0, rimThick, frameH, d)
	// Inner longitudinal stringers over float rows
	for _, cx := range drumCols {
		mfdkAddBox(ms.woodFrame, cx, frameMidY, 0, 0.07, frameH, d-rimThick*2)
	}
	// End headers & cross-joists
	joistCount := int(math.Max(3, math.Round(d/0.85)+1))
	for i := 0; i < joistCount; i++ {
		t := float64(i) / float64(joistCount-1)
		z := -d*0.5 + rimThick*0.5 + t*(d-rimThick)
		mfdkAddBox(ms.woodFrame, 0, frameMidY, z, w-rimThick*2, frameH*0.92, 0.065)
	}

	// 3. Weathered cedar deck planks
	mfdkAddPlankDeck(ms.woodDeck, w, d, deckTopY, plankThick, 0.145, 0.014, 0.0025, 0.006, rng)

	// 4. Black rubber bumper rub-rails around perimeter + vertical side fenders
	rubH := frameH*0.65 + plankThick
	rubY := deckTopY - rubH*0.45
	rubThick := 0.055
	// Long sides
	mfdkAddBox(ms.rubber, -w*0.5-rubThick*0.5, rubY, 0, rubThick, rubH, d+rubThick*2)
	mfdkAddBox(ms.rubber, w*0.5+rubThick*0.5, rubY, 0, rubThick, rubH, d+rubThick*2)
	// Far end (+Z) and near end (-Z) bumper rails
	mfdkAddBox(ms.rubber, 0, rubY, d*0.5+rubThick*0.5, w+rubThick*2, rubH, rubThick)
	mfdkAddBox(ms.rubber, 0, rubY, -d*0.5-rubThick*0.5, w+rubThick*2, rubH, rubThick)

	// Cylindrical rubber fenders along the long edges
	fenderCount := int(math.Max(2, math.Floor(d/2.2)))
	for i := 0; i < fenderCount; i++ {
		t := (float64(i) + 0.5) / float64(fenderCount)
		fz := -d*0.5 + 0.5 + t*(d-1.0)
		for _, sx := range []float64{-1, 1} {
			fx := sx * (w*0.5 + rubThick + 0.05)
			mfdkAddCylinderSegment(ms.rubber, mfdkV3(fx, rubY-0.16, fz), mfdkV3(fx, rubY+0.12, fz), 0.055, 0.055, 10, true, true)
		}
	}

	// 5. Galvanized corner guide-pile hoops at the far end (+Z) corners
	mfdkAddGuidePileHoop(ms.metal, -w*0.5, frameMidY, d*0.5, -1, 1)
	mfdkAddGuidePileHoop(ms.metal, w*0.5, frameMidY, d*0.5, 1, 1)

	// 6. Galvanized horn mooring cleats distributed along both sides
	if opts.cleats > 0 {
		perSide := (opts.cleats + 1) / 2
		placed := 0
		for i := 0; i < perSide && placed < opts.cleats; i++ {
			t := (float64(i) + 0.5) / float64(perSide)
			cz := -d*0.5 + 0.55 + t*(d-1.1)
			mfdkAddHornCleat(ms.metal, -w*0.5+0.14, deckTopY, cz, 1.0)
			placed++
			if placed < opts.cleats {
				mfdkAddHornCleat(ms.metal, w*0.5-0.14, deckTopY, cz, 1.0)
				placed++
			}
		}
	}

	// 7. Props: shore-power utility pedestal with glowing night-light & coiled dock line
	if opts.props {
		px := -w*0.5 + 0.34
		pz := -d*0.5 + 0.55
		// Pedestal mounting flange
		mfdkAddBox(ms.metal, px, deckTopY+0.015, pz, 0.30, 0.03, 0.26)
		// Main marine-grade pedestal cabinet
		pedH := 0.88
		mfdkAddBox(ms.accent, px, deckTopY+0.03+pedH*0.5, pz, 0.24, pedH, 0.20)
		// Recessed breaker cover plate & outlet box on +X face
		mfdkAddBox(ms.metal, px+0.125, deckTopY+0.52, pz, 0.025, 0.28, 0.15)
		// Dual waterproof outlet caps
		mfdkAddCylinderSegment(ms.rubber, mfdkV3(px+0.135, deckTopY+0.44, pz-0.035), mfdkV3(px+0.155, deckTopY+0.44, pz-0.035), 0.022, 0.022, 8, false, true)
		mfdkAddCylinderSegment(ms.rubber, mfdkV3(px+0.135, deckTopY+0.44, pz+0.035), mfdkV3(px+0.155, deckTopY+0.44, pz+0.035), 0.022, 0.022, 8, false, true)
		// Glowing cylindrical night-light diffuser under top cap
		lampBot := deckTopY + 0.03 + pedH
		lampTop := lampBot + 0.14
		mfdkAddCylinderSegment(ms.lamp, mfdkV3(px, lampBot, pz), mfdkV3(px, lampTop, pz), 0.085, 0.085, 14, false, false)
		// Protective metal louver rings around lamp
		mfdkAddTorus(ms.metal, mfdkV3(px, lampBot+0.045, pz), mfdkV3(0, 1, 0), 0.095, 0.008, 14, 6)
		mfdkAddTorus(ms.metal, mfdkV3(px, lampBot+0.095, pz), mfdkV3(0, 1, 0), 0.095, 0.008, 14, 6)
		// Top weatherproof pagoda hood
		mfdkAddCylinderSegment(ms.accent, mfdkV3(px, lampTop, pz), mfdkV3(px, lampTop+0.06, pz), 0.145, 0.09, 14, true, true)

		// Coiled braided dock rope near opposite cleat
		ropeX := w*0.5 - 0.42
		ropeZ := -d*0.5 + 0.85 + rng.rangeFloat(-0.15, 0.15)
		mfdkAddCoiledRope(ms.rope, ropeX, deckTopY, ropeZ, 0.22, 0.015, 4, rng)
		// Dock line tail leading toward edge cleat
		mfdkAddTube(ms.rope, []mfdkVec3{
			mfdkV3(ropeX+0.16, deckTopY+0.016, ropeZ),
			mfdkV3(w*0.5-0.22, deckTopY+0.022, ropeZ+0.18),
			mfdkV3(w*0.5-0.14, deckTopY+0.06, ropeZ+0.30),
		}, 0.014, 7, true)
	}
}

// --- Style 2: Rustic Barrel-Float Fishing Raft Dock ---

func mfdkBuildBarrel(ms *mfdkMeshSet, opts mfdkOptions, rng *mfdkRNG) {
	w, d, h := opts.width, opts.depth, opts.height
	plankThick := 0.042
	frameH := math.Min(0.14, h*0.24)
	drumDia := math.Max(0.28, h-plankThick-frameH)
	drumR := drumDia * 0.5
	drumCenterY := drumR
	frameMidY := drumDia + frameH*0.5
	deckTopY := drumDia + frameH + plankThick

	// 1. Horizontal 55-gallon steel flotation drums underneath the beams
	drumLen := math.Min(0.88, w*0.36)
	cols := 2
	if w > 4.2 {
		cols = 3
	}
	rows := int(math.Max(2, math.Round(d/1.15)))
	rowPitch := (d - drumDia*0.5) / float64(rows)
	colPitch := (w - drumLen*0.3) / float64(cols)

	for ix := 0; ix < cols; ix++ {
		cx := -w*0.5 + drumLen*0.15 + (float64(ix)+0.5)*colPitch
		for iz := 0; iz < rows; iz++ {
			cz := -d*0.5 + drumDia*0.25 + (float64(iz)+0.5)*rowPitch
			jitterZ := rng.rangeFloat(-0.02, 0.02)
			p0 := mfdkV3(cx-drumLen*0.5, drumCenterY, cz+jitterZ)
			p1 := mfdkV3(cx+drumLen*0.5, drumCenterY, cz+jitterZ)
			// Main 55-gallon steel drum shell
			mfdkAddCylinderSegment(ms.floatDrum, p0, p1, drumR, drumR, 16, true, true)
			// Embossed rolling hoops & rusted chime bands
			for _, f := range []float64{0.04, 0.34, 0.66, 0.96} {
				bandCenter := p0.add(p1.sub(p0).mul(f))
				mfdkAddTorus(ms.accent, bandCenter, mfdkV3(1, 0, 0), drumR+0.004, 0.014, 16, 6)
			}
			// Rope lashings strapping each drum to the overhead beam
			for _, f := range []float64{0.22, 0.78} {
				lx := p0.x + (p1.x-p0.x)*f
				mfdkAddTorus(ms.rope, mfdkV3(lx, drumCenterY+0.03, cz+jitterZ), mfdkV3(1, 0, 0), drumR+0.022, 0.015, 14, 6)
			}
		}
	}

	// 2. Rough-hewn timber beam frame
	beamW := 0.11
	// Longitudinal beams
	for _, bx := range []float64{-w*0.5 + 0.18, 0, w*0.5 - 0.18} {
		mfdkAddBox(ms.woodFrame, bx, frameMidY, 0, beamW, frameH, d-0.08)
	}
	// Transverse crossbeams over each drum row
	for iz := 0; iz < rows; iz++ {
		cz := -d*0.5 + drumDia*0.25 + (float64(iz)+0.5)*rowPitch
		mfdkAddBox(ms.woodFrame, 0, frameMidY, cz, w-0.06, frameH*0.9, 0.095)
	}

	// 3. Rustic uneven weathered planks
	mfdkAddPlankDeck(ms.woodDeck, w, d, deckTopY, plankThick, 0.17, 0.022, 0.007, 0.035, rng)

	// 4. Heavy rope-wrapped timber corner bollards / mooring posts
	postH := 0.62
	corners := [][2]float64{
		{-w*0.5 + 0.20, -d*0.5 + 0.20},
		{w*0.5 - 0.20, -d*0.5 + 0.20},
		{-w*0.5 + 0.20, d*0.5 - 0.20},
		{w*0.5 - 0.20, d*0.5 - 0.20},
	}
	postCount := opts.cleats
	if postCount > 4 {
		// 4 corners plus extra side bollards
		postCount = 4
	}
	for i := 0; i < postCount; i++ {
		cx, cz := corners[i][0], corners[i][1]
		hVar := postH + rng.rangeFloat(-0.04, 0.05)
		mfdkAddCylinderSegment(ms.woodFrame, mfdkV3(cx, frameMidY-frameH*0.5, cz), mfdkV3(cx, deckTopY+hVar, cz), 0.082, 0.075, 10, true, true)
		// Wrapped rope collar around the bollard
		for r := 0; r < 3; r++ {
			mfdkAddTorus(ms.rope, mfdkV3(cx, deckTopY+hVar-0.16-float64(r)*0.028, cz), mfdkV3(0, 1, 0), 0.086, 0.015, 12, 6)
		}
	}
	// Any cleats beyond 4 become iron side cleats along the edges
	extraCleats := opts.cleats - postCount
	if extraCleats > 0 {
		perSide := (extraCleats + 1) / 2
		placed := 0
		for i := 0; i < perSide && placed < extraCleats; i++ {
			t := (float64(i) + 0.5) / float64(perSide)
			cz := -d*0.5 + 0.75 + t*(d-1.5)
			mfdkAddHornCleat(ms.metal, -w*0.5+0.14, deckTopY, cz, 0.9)
			placed++
			if placed < extraCleats {
				mfdkAddHornCleat(ms.metal, w*0.5-0.14, deckTopY, cz, 0.9)
				placed++
			}
		}
	}

	// Old rubber tire bumpers hung along the two sides
	for _, sx := range []float64{-1, 1} {
		for _, fz := range []float64{-0.26, 0.26} {
			tx := sx * (w*0.5 + 0.07)
			tz := d * fz
			mfdkAddTorus(ms.rubber, mfdkV3(tx, frameMidY-0.06, tz), mfdkV3(1, 0, 0), 0.17, 0.065, 14, 8)
			// Short rope hanger from tire to deck edge
			mfdkAddCylinderSegment(ms.rope, mfdkV3(tx-sx*0.04, frameMidY+0.09, tz), mfdkV3(sx*(w*0.5-0.04), deckTopY, tz), 0.012, 0.012, 6, false, false)
		}
	}

	// 5. Props: wooden supply crate, oil lantern post with glowing lantern, coiled rope
	if opts.props {
		// Slatted wooden supply crate
		crX := -w*0.24 + rng.rangeFloat(-0.08, 0.08)
		crZ := -d*0.22 + rng.rangeFloat(-0.08, 0.08)
		crW, crH, crD := 0.58, 0.44, 0.48
		// Inner solid crate body
		mfdkAddBox(ms.woodFrame, crX, deckTopY+crH*0.5, crZ, crW-0.04, crH-0.04, crD-0.04)
		// Outer corner battens and slat rails
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mfdkAddBox(ms.woodDeck, crX+sx*(crW*0.5-0.025), deckTopY+crH*0.5, crZ+sz*(crD*0.5-0.025), 0.05, crH, 0.05)
			}
		}
		for _, sy := range []float64{0.05, crH * 0.5, crH - 0.05} {
			mfdkAddBox(ms.woodDeck, crX, deckTopY+sy, crZ+crD*0.5-0.015, crW, 0.07, 0.03)
			mfdkAddBox(ms.woodDeck, crX, deckTopY+sy, crZ-crD*0.5+0.015, crW, 0.07, 0.03)
			mfdkAddBox(ms.woodDeck, crX+crW*0.5-0.015, deckTopY+sy, crZ, 0.03, 0.07, crD)
			mfdkAddBox(ms.woodDeck, crX-crW*0.5+0.015, deckTopY+sy, crZ, 0.03, 0.07, crD)
		}
		// Crate lid
		mfdkAddBox(ms.woodDeck, crX, deckTopY+crH+0.018, crZ, crW+0.02, 0.035, crD+0.02)

		// Timber oil lantern post near far-right corner
		lpX := w*0.5 - 0.28
		lpZ := d*0.5 - 0.32
		lpH := 1.72
		mfdkAddBox(ms.woodFrame, lpX, deckTopY+lpH*0.5, lpZ, 0.09, lpH, 0.09)
		// Angled hanger arm pointing inward (-X)
		armY := deckTopY + lpH - 0.08
		mfdkAddBox(ms.woodFrame, lpX-0.22, armY, lpZ, 0.46, 0.06, 0.06)
		// Diagonal knee brace
		braceStart := mfdkV3(lpX-0.04, armY-0.28, lpZ)
		braceEnd := mfdkV3(lpX-0.28, armY-0.02, lpZ)
		bMid := braceStart.add(braceEnd).mul(0.5)
		bDir := braceEnd.sub(braceStart)
		bu := bDir.norm()
		bw := mfdkV3(0, 0, 1)
		bv := bw.cross(bu).norm()
		mfdkAddOrientedBox(ms.woodFrame, bMid, bu, bv, bw, bDir.len(), 0.045, 0.045)

		// Hanging oil lantern at tip of arm
		lanX := lpX - 0.40
		lanTopY := armY - 0.04
		// Iron hook & bail ring
		mfdkAddCylinderSegment(ms.metal, mfdkV3(lanX, lanTopY, lpZ), mfdkV3(lanX, lanTopY-0.10, lpZ), 0.008, 0.008, 6, false, false)
		// Lantern top cap & vent chimney
		mfdkAddCylinderSegment(ms.accent, mfdkV3(lanX, lanTopY-0.10, lpZ), mfdkV3(lanX, lanTopY-0.16, lpZ), 0.035, 0.082, 12, true, true)
		// Glowing glass globe
		mfdkAddCylinderSegment(ms.lamp, mfdkV3(lanX, lanTopY-0.16, lpZ), mfdkV3(lanX, lanTopY-0.31, lpZ), 0.056, 0.062, 12, false, false)
		// Protective cage struts
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			sx := lanX + 0.072*math.Cos(ang)
			sz := lpZ + 0.072*math.Sin(ang)
			mfdkAddCylinderSegment(ms.metal, mfdkV3(sx, lanTopY-0.15, sz), mfdkV3(sx, lanTopY-0.32, sz), 0.006, 0.006, 6, false, false)
		}
		// Oil fuel reservoir base
		mfdkAddCylinderSegment(ms.accent, mfdkV3(lanX, lanTopY-0.31, lpZ), mfdkV3(lanX, lanTopY-0.39, lpZ), 0.072, 0.088, 12, true, true)

		// Coiled rope on deck
		mfdkAddCoiledRope(ms.rope, w*0.20, deckTopY, -d*0.24, 0.24, 0.017, 4, rng)
	}
}

// --- Style 3: Swimmer's Lake Diving Platform ---

func mfdkBuildSwim(ms *mfdkMeshSet, opts mfdkOptions, rng *mfdkRNG) {
	w, d, h := opts.width, opts.depth, opts.height
	plankThick := 0.042
	frameH := math.Min(0.13, h*0.28)
	pontoonDia := math.Max(0.22, h-plankThick-frameH)
	pontoonR := pontoonDia * 0.5
	pontoonY := pontoonR
	frameMidY := pontoonDia + frameH*0.5
	deckTopY := pontoonDia + frameH + plankThick

	// 1. Twin cylindrical HDPE float pontoons along left and right sides with tapered nose cones
	pontoonX := w*0.5 - pontoonR - 0.14
	if pontoonX < pontoonR+0.08 {
		pontoonX = w * 0.30
	}
	bodyLen := math.Max(0.6, d-pontoonDia*1.2)
	coneLen := pontoonDia * 0.65

	for _, sx := range []float64{-1, 1} {
		px := sx * pontoonX
		// Main pontoon cylinder
		mfdkAddCylinderSegment(ms.floatDrum, mfdkV3(px, pontoonY, -bodyLen*0.5), mfdkV3(px, pontoonY, bodyLen*0.5), pontoonR, pontoonR, 18, false, false)
		// Tapered bow and stern cones
		mfdkAddCylinderSegment(ms.floatDrum, mfdkV3(px, pontoonY, bodyLen*0.5), mfdkV3(px, pontoonY+pontoonR*0.18, bodyLen*0.5+coneLen), pontoonR, pontoonR*0.28, 18, false, true)
		mfdkAddCylinderSegment(ms.floatDrum, mfdkV3(px, pontoonY, -bodyLen*0.5), mfdkV3(px, pontoonY+pontoonR*0.18, -bodyLen*0.5-coneLen), pontoonR, pontoonR*0.28, 18, false, true)
		// Galvanized steel saddle straps clamping pontoons to joists
		strapCount := int(math.Max(3, math.Round(bodyLen/1.0)))
		for i := 0; i < strapCount; i++ {
			t := (float64(i) + 0.5) / float64(strapCount)
			sz := -bodyLen*0.5 + t*bodyLen
			mfdkAddTorus(ms.metal, mfdkV3(px, pontoonY, sz), mfdkV3(0, 0, 1), pontoonR+0.012, 0.012, 16, 6)
		}
	}

	// 2. Perimeter fascia & cross-joists
	rimT := 0.065
	mfdkAddBox(ms.woodFrame, -w*0.5+rimT*0.5, frameMidY, 0, rimT, frameH, d)
	mfdkAddBox(ms.woodFrame, w*0.5-rimT*0.5, frameMidY, 0, rimT, frameH, d)
	mfdkAddBox(ms.woodFrame, 0, frameMidY, -d*0.5+rimT*0.5, w-rimT*2, frameH, rimT)
	mfdkAddBox(ms.woodFrame, 0, frameMidY, d*0.5-rimT*0.5, w-rimT*2, frameH, rimT)
	joistCount := int(math.Max(3, math.Round(d/0.75)))
	for i := 0; i < joistCount; i++ {
		t := (float64(i) + 0.5) / float64(joistCount)
		z := -d*0.5 + 0.25 + t*(d-0.5)
		mfdkAddBox(ms.woodFrame, 0, frameMidY, z, w-rimT*2, frameH*0.88, 0.055)
	}

	// 3. Sun-bleached cedar deck planks
	mfdkAddPlankDeck(ms.woodDeck, w, d, deckTopY, plankThick, 0.14, 0.012, 0.002, 0.004, rng)

	// 4. Bright safety-orange corner bumpers & side rub strips
	bumpH := frameH + plankThick + 0.02
	bumpY := deckTopY - bumpH*0.46
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 + 0.02)
			cz := sz * (d*0.5 + 0.02)
			// Rounded vertical corner bumper cylinder + side wings
			mfdkAddCylinderSegment(ms.rubber, mfdkV3(cx, bumpY-bumpH*0.5, cz), mfdkV3(cx, bumpY+bumpH*0.5, cz), 0.075, 0.075, 12, true, true)
			mfdkAddBox(ms.rubber, sx*(w*0.5-0.16), bumpY, sz*(d*0.5+0.03), 0.34, bumpH*0.85, 0.055)
			mfdkAddBox(ms.rubber, sx*(w*0.5+0.03), bumpY, sz*(d*0.5-0.16), 0.055, bumpH*0.85, 0.34)
		}
	}

	// 5. Low-profile galvanized cleats for anchor / swim lines
	if opts.cleats > 0 {
		perSide := (opts.cleats + 1) / 2
		placed := 0
		for i := 0; i < perSide && placed < opts.cleats; i++ {
			t := (float64(i) + 0.5) / float64(perSide)
			cz := -d*0.5 + 0.55 + t*(d-1.1)
			mfdkAddHornCleat(ms.metal, -w*0.5+0.15, deckTopY, cz, 0.85)
			placed++
			if placed < opts.cleats {
				mfdkAddHornCleat(ms.metal, w*0.5-0.15, deckTopY, cz, 0.85)
				placed++
			}
		}
	}

	// 6. Props: angled stainless-steel swim ladder, low diving board, solar corner beacon
	if opts.props {
		// Angled stainless-steel swim ladder on the +Z edge
		ladW := 0.52
		ladZ := d * 0.5
		railR := 0.020
		for _, sx := range []float64{-1, 1} {
			rx := sx * ladW * 0.5
			pts := []mfdkVec3{
				mfdkV3(rx, deckTopY, ladZ-0.36),
				mfdkV3(rx, deckTopY+0.44, ladZ-0.32),
				mfdkV3(rx, deckTopY+0.54, ladZ-0.12),
				mfdkV3(rx, deckTopY+0.46, ladZ+0.06),
				mfdkV3(rx, deckTopY-0.02, ladZ+0.18),
				mfdkV3(rx, 0.04, ladZ+0.40),
			}
			mfdkAddTube(ms.metal, pts, railR, 8, true)
			// Deck mounting flange
			mfdkAddCylinderSegment(ms.metal, mfdkV3(rx, deckTopY, ladZ-0.36), mfdkV3(rx, deckTopY+0.025, ladZ-0.36), 0.048, 0.048, 10, false, true)
		}
		// 4 flat non-slip ladder steps between the angled lower rails
		topStepStart := mfdkV3(0, deckTopY-0.02, ladZ+0.18)
		botStepEnd := mfdkV3(0, 0.04, ladZ+0.40)
		for s := 0; s < 4; s++ {
			t := (float64(s) + 0.6) / 4.2
			sp := topStepStart.add(botStepEnd.sub(topStepStart).mul(t))
			mfdkAddBox(ms.metal, sp.x, sp.y, sp.z, ladW-0.02, 0.022, 0.085)
			mfdkAddBox(ms.rubber, sp.x, sp.y+0.014, sp.z, ladW-0.08, 0.008, 0.06)
		}

		// Low spring diving board on the -Z edge
		boardLen := math.Min(1.75, d*0.52)
		boardW := 0.44
		rearZ := -d*0.5 + 0.72
		fulcrumZ := -d*0.5 + 0.14
		tipZ := rearZ - boardLen
		boardBaseY := deckTopY + 0.24
		boardTipY := deckTopY + 0.34

		// Rear steel anchor hinge & base plate
		mfdkAddBox(ms.metal, 0, deckTopY+0.02, rearZ, boardW+0.08, 0.04, 0.22)
		mfdkAddBox(ms.metal, 0, deckTopY+0.13, rearZ, boardW*0.72, 0.20, 0.10)
		// Front fulcrum roller & A-frame stand
		mfdkAddBox(ms.metal, 0, deckTopY+0.02, fulcrumZ, boardW+0.12, 0.04, 0.20)
		for _, sx := range []float64{-1, 1} {
			mfdkAddBox(ms.metal, sx*(boardW*0.44), deckTopY+0.14, fulcrumZ, 0.055, 0.24, 0.12)
		}
		mfdkAddCylinderSegment(ms.rubber, mfdkV3(-boardW*0.48, deckTopY+0.25, fulcrumZ), mfdkV3(boardW*0.48, deckTopY+0.25, fulcrumZ), 0.036, 0.036, 10, true, true)

		// Angled fiberglass diving board plank
		bStart := mfdkV3(0, boardBaseY, rearZ)
		bEnd := mfdkV3(0, boardTipY, tipZ)
		bMid := bStart.add(bEnd).mul(0.5)
		bDir := bEnd.sub(bStart)
		bz := bDir.norm()
		bx := mfdkV3(1, 0, 0)
		by := bz.cross(bx).norm()
		mfdkAddOrientedBox(ms.accent, bMid, bx, by, bz, boardW, 0.052, bDir.len())
		// Non-slip grip pad near the diving tip
		padCenter := bEnd.sub(bz.mul(0.28)).add(by.mul(0.030))
		mfdkAddOrientedBox(ms.rubber, padCenter, bx, by, bz, boardW*0.86, 0.010, 0.44)

		// Compact solar safety corner beacon on (-X, +Z) corner
		bxPos := -w*0.5 + 0.22
		bzPos := d*0.5 - 0.22
		mfdkAddCylinderSegment(ms.metal, mfdkV3(bxPos, deckTopY, bzPos), mfdkV3(bxPos, deckTopY+0.09, bzPos), 0.062, 0.055, 12, false, true)
		mfdkAddCylinderSegment(ms.lamp, mfdkV3(bxPos, deckTopY+0.09, bzPos), mfdkV3(bxPos, deckTopY+0.17, bzPos), 0.048, 0.048, 12, false, false)
		mfdkAddCylinderSegment(ms.metal, mfdkV3(bxPos, deckTopY+0.17, bzPos), mfdkV3(bxPos, deckTopY+0.20, bzPos), 0.058, 0.042, 12, true, true)

		// Coiled anchor rope neatly stowed near corner
		mfdkAddCoiledRope(ms.rope, w*0.5-0.36, deckTopY, d*0.5-0.44, 0.19, 0.013, 3, rng)
	}
}

// --- Material definitions & scene assembly ---

type mfdkPalette struct {
	deckColor   math3d.Vec4
	frameColor  math3d.Vec4
	floatColor  math3d.Vec4
	floatRough  float32
	floatMetal  float32
	metalColor  math3d.Vec4
	metalRough  float32
	metalMetal  float32
	rubberColor math3d.Vec4
	rubberRough float32
	accentColor math3d.Vec4
	accentRough float32
	accentMetal float32
	lampColor   math3d.Vec4
	lampGlow    math3d.Vec3
}

func mfdkPaletteForStyle(style string) mfdkPalette {
	switch style {
	case "barrel":
		return mfdkPalette{
			deckColor:   math3d.Vec4{X: 0.45, Y: 0.36, Z: 0.28, W: 1},
			frameColor:  math3d.Vec4{X: 0.29, Y: 0.22, Z: 0.16, W: 1},
			floatColor:  math3d.Vec4{X: 0.16, Y: 0.32, Z: 0.48, W: 1},
			floatRough:  0.52,
			floatMetal:  0.45,
			metalColor:  math3d.Vec4{X: 0.43, Y: 0.29, Z: 0.23, W: 1},
			metalRough:  0.72,
			metalMetal:  0.55,
			rubberColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
			rubberRough: 0.82,
			accentColor: math3d.Vec4{X: 0.48, Y: 0.24, Z: 0.14, W: 1},
			accentRough: 0.68,
			accentMetal: 0.60,
			lampColor:   math3d.Vec4{X: 1.0, Y: 0.88, Z: 0.62, W: 1},
			lampGlow:    math3d.Vec3{X: 2.4, Y: 1.45, Z: 0.45},
		}
	case "swim":
		return mfdkPalette{
			deckColor:   math3d.Vec4{X: 0.64, Y: 0.48, Z: 0.32, W: 1},
			frameColor:  math3d.Vec4{X: 0.43, Y: 0.31, Z: 0.21, W: 1},
			floatColor:  math3d.Vec4{X: 0.15, Y: 0.18, Z: 0.22, W: 1},
			floatRough:  0.44,
			floatMetal:  0.05,
			metalColor:  math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1},
			metalRough:  0.22,
			metalMetal:  0.92,
			rubberColor: math3d.Vec4{X: 0.91, Y: 0.42, Z: 0.12, W: 1},
			rubberRough: 0.55,
			accentColor: math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.95, W: 1},
			accentRough: 0.38,
			accentMetal: 0.05,
			lampColor:   math3d.Vec4{X: 0.96, Y: 0.98, Z: 0.82, W: 1},
			lampGlow:    math3d.Vec3{X: 2.0, Y: 1.85, Z: 0.85},
		}
	default: // marina
		return mfdkPalette{
			deckColor:   math3d.Vec4{X: 0.56, Y: 0.40, Z: 0.28, W: 1},
			frameColor:  math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.17, W: 1},
			floatColor:  math3d.Vec4{X: 0.13, Y: 0.15, Z: 0.18, W: 1},
			floatRough:  0.46,
			floatMetal:  0.05,
			metalColor:  math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.69, W: 1},
			metalRough:  0.32,
			metalMetal:  0.85,
			rubberColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
			rubberRough: 0.78,
			accentColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.91, W: 1},
			accentRough: 0.35,
			accentMetal: 0.15,
			lampColor:   math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.76, W: 1},
			lampGlow:    math3d.Vec3{X: 2.2, Y: 1.75, Z: 0.85},
		}
	}
}

func mfdkBuildScene(opts mfdkOptions) (*scenemodel.Built, mfdkResult, error) {
	rng := mfdkNewRNG(opts.seed)
	ms := mfdkNewMeshSet()

	switch opts.style {
	case "marina":
		mfdkBuildMarina(ms, opts, rng)
	case "barrel":
		mfdkBuildBarrel(ms, opts, rng)
	case "swim":
		mfdkBuildSwim(ms, opts, rng)
	default:
		return nil, mfdkResult{}, fmt.Errorf("gen mesh floatingdock: unsupported style %q", opts.style)
	}

	// Ground mesh so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		for _, sm := range ms.all() {
			sm.shiftY(-minY)
		}
	}

	pal := mfdkPaletteForStyle(opts.style)
	lampEmissive := math3d.Vec3{}
	lampBase := math3d.Vec4{X: 0.35, Y: 0.37, Z: 0.38, W: 1}
	if opts.lit {
		lampEmissive = pal.lampGlow
		lampBase = pal.lampColor
	}

	type entry struct {
		sm  *mfdkSubmesh
		mat scenemodel.Material
	}
	entries := []entry{
		{
			sm: ms.woodDeck,
			mat: scenemodel.Material{
				Name:      "dock_wood_deck",
				BaseColor: pal.deckColor,
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.woodFrame,
			mat: scenemodel.Material{
				Name:      "dock_wood_frame",
				BaseColor: pal.frameColor,
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.floatDrum,
			mat: scenemodel.Material{
				Name:      "dock_float_drum",
				BaseColor: pal.floatColor,
				Roughness: pal.floatRough,
				Metallic:  pal.floatMetal,
			},
		},
		{
			sm: ms.metal,
			mat: scenemodel.Material{
				Name:      "dock_metal",
				BaseColor: pal.metalColor,
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sm: ms.rubber,
			mat: scenemodel.Material{
				Name:      "dock_rubber",
				BaseColor: pal.rubberColor,
				Roughness: pal.rubberRough,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.rope,
			mat: scenemodel.Material{
				Name:      "dock_rope",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.66, Z: 0.47, W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sm: ms.accent,
			mat: scenemodel.Material{
				Name:      "dock_accent",
				BaseColor: pal.accentColor,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sm: ms.lamp,
			mat: scenemodel.Material{
				Name:      "dock_lamp",
				BaseColor: lampBase,
				Roughness: 0.25,
				Metallic:  0.0,
				Emissive:  lampEmissive,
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
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("floatingdock")
	if err := root.AddChild(node); err != nil {
		return nil, mfdkResult{}, fmt.Errorf("gen mesh floatingdock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"floatingdock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "floatingdock",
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

	rep := mfdkResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Cleats:    opts.cleats,
		Props:     opts.props,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfdkCleanVec3(bMin),
		BoundsMax: mfdkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfdkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mfdkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfloatingdock-*.tmp")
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

func mfdkWriteGLB(outPath string, opts mfdkOptions) (mfdkResult, error) {
	built, rep, err := mfdkBuildScene(opts)
	if err != nil {
		return mfdkResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfdkResult{}, fmt.Errorf("gen mesh floatingdock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfdkResult{}, fmt.Errorf("gen mesh floatingdock: mkdir: %w", err)
	}
	if err := mfdkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfdkResult{}, fmt.Errorf("gen mesh floatingdock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
