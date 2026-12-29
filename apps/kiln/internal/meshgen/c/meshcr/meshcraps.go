package meshcr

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
	mcrpsDefaultStyle  = "vegas"
	mcrpsDefaultWidth  = 3.60
	mcrpsDefaultDepth  = 1.50
	mcrpsDefaultHeight = 1.06
	mcrpsDefaultSeed   = int64(1)
)

var MeshcrapsCommand = &clikit.Command{
	Name:    "meshcraps",
	Summary: "Generate procedural casino & speakeasy craps dice table GLBs with chip rails, bumper walls, and dice props (vegas, speakeasy, brass)",
	Define:  mcrpsDefine,
}

type mcrpsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Seed   int64
}

type mcrpsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrpsResult struct {
	clikit.Result
	mcrpsReport
}

func mcrpsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrpsDefaultStyle, "craps table `style`: vegas, speakeasy, or brass")
	fs.Float64Var(&width, "width", mcrpsDefaultWidth, "overall craps table `width` (length) in meters (> 0)")
	fs.Float64Var(&depth, "depth", mcrpsDefaultDepth, "overall craps table `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mcrpsDefaultHeight, "overall craps table rail `height` in meters (> 0)")
	fs.BoolVar(&props, "props", true, "include red casino dice, stickman curved rattan dice-hook, ON/OFF puck, and stacked player rail chips")
	fs.Int64Var(&seed, "seed", mcrpsDefaultSeed, "deterministic PRNG `seed` for dice placement and chip stacks")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh craps takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh craps needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "vegas", "speakeasy", "brass":
		default:
			return clikit.Usagef("-style must be vegas, speakeasy, or brass, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mcrpsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mcrpsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrpsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcraps"},
			mcrpsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, props=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type mcrpsRNG struct {
	state uint64
}

func mcrpsNewRNG(seed int64) *mcrpsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mcrpsRNG{state: s}
}

func (r *mcrpsRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcrpsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrpsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mcrpsRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

// 3D vector helper.
type mcrpsVec3 struct {
	x, y, z float64
}

func (v mcrpsVec3) add(o mcrpsVec3) mcrpsVec3 { return mcrpsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcrpsVec3) sub(o mcrpsVec3) mcrpsVec3 { return mcrpsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcrpsVec3) mul(s float64) mcrpsVec3   { return mcrpsVec3{v.x * s, v.y * s, v.z * s} }
func (v mcrpsVec3) dot(o mcrpsVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mcrpsVec3) cross(o mcrpsVec3) mcrpsVec3 {
	return mcrpsVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mcrpsVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcrpsVec3) norm() mcrpsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcrpsVec3{0, 1, 0}
	}
	return mcrpsVec3{v.x / l, v.y / l, v.z / l}
}

func (v mcrpsVec3) toMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// Submesh accumulator.
type mcrpsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mcrpsSubmesh) addVertex(p, n mcrpsVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	n = n.norm()
	sm.positions = append(sm.positions, p.toMath3d())
	sm.normals = append(sm.normals, n.toMath3d())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mcrpsSubmesh) addTri(a, b, c mcrpsVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	ia := sm.addVertex(a, n, ua, va)
	ib := sm.addVertex(b, n, ub, vb)
	ic := sm.addVertex(c, n, uc, vc)
	sm.indices = append(sm.indices, ia, ib, ic)
}

func (sm *mcrpsSubmesh) addQuad(a, b, c, d mcrpsVec3, uScale, vScale float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	ia := sm.addVertex(a, n, 0, 0)
	ib := sm.addVertex(b, n, uScale, 0)
	ic := sm.addVertex(c, n, uScale, vScale)
	id := sm.addVertex(d, n, 0, vScale)
	sm.indices = append(sm.indices, ia, ib, ic, ia, ic, id)
}

func (sm *mcrpsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addOrientedBox(mcrpsVec3{cx, cy, cz}, mcrpsVec3{1, 0, 0}, mcrpsVec3{0, 1, 0}, mcrpsVec3{0, 0, 1}, sx, sy, sz)
}

func (sm *mcrpsSubmesh) addYawBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	right := mcrpsVec3{cs, 0, -sn}
	up := mcrpsVec3{0, 1, 0}
	fwd := mcrpsVec3{sn, 0, cs}
	sm.addOrientedBox(mcrpsVec3{cx, cy, cz}, right, up, fwd, sx, sy, sz)
}

func (sm *mcrpsSubmesh) addOrientedBox(center, right, up, fwd mcrpsVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rx := right.mul(hx)
	uy := up.mul(hy)
	fz := fwd.mul(hz)

	p000 := center.sub(rx).sub(uy).sub(fz)
	p100 := center.add(rx).sub(uy).sub(fz)
	p110 := center.add(rx).add(uy).sub(fz)
	p010 := center.sub(rx).add(uy).sub(fz)
	p001 := center.sub(rx).sub(uy).add(fz)
	p101 := center.add(rx).sub(uy).add(fz)
	p111 := center.add(rx).add(uy).add(fz)
	p011 := center.sub(rx).add(uy).add(fz)

	sm.addQuad(p001, p101, p111, p011, sx, sy) // +Z
	sm.addQuad(p100, p000, p010, p110, sx, sy) // -Z
	sm.addQuad(p101, p100, p110, p111, sz, sy) // +X
	sm.addQuad(p000, p001, p011, p010, sz, sy) // -X
	sm.addQuad(p011, p111, p110, p010, sx, sz) // +Y
	sm.addQuad(p000, p100, p101, p001, sx, sz) // -Y
}

func (sm *mcrpsSubmesh) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, fluteAmp float64, fluteCount int, capBot, capTop bool) {
	if height <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	y1 := y0 + height
	ringBot := make([]mcrpsVec3, segs+1)
	ringTop := make([]mcrpsVec3, segs+1)
	radDir := make([]mcrpsVec3, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		flute := 1.0
		if fluteAmp > 0 && fluteCount > 0 {
			flute = 1.0 - fluteAmp*(0.5-0.5*math.Cos(float64(fluteCount)*ang))
		}
		rb := rBot * flute
		rt := rTop * flute
		ringBot[i] = mcrpsVec3{cx + ca*rb, y0, cz + sa*rb}
		ringTop[i] = mcrpsVec3{cx + ca*rt, y1, cz + sa*rt}
		radDir[i] = mcrpsVec3{ca, 0, sa}
	}

	dr := rBot - rTop
	slopeLen := math.Hypot(height, dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0 := mcrpsVec3{radDir[i].x * nr, ny, radDir[i].z * nr}.norm()
		n1 := mcrpsVec3{radDir[i+1].x * nr, ny, radDir[i+1].z * nr}.norm()

		i0 := sm.addVertex(ringBot[i], n0, u0, 0)
		i1 := sm.addVertex(ringBot[i+1], n1, u1, 0)
		i2 := sm.addVertex(ringTop[i+1], n1, u1, height)
		i3 := sm.addVertex(ringTop[i], n0, u0, height)
		sm.indices = append(sm.indices, i0, i2, i1, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		cIdx := sm.addVertex(mcrpsVec3{cx, y1, cz}, mcrpsVec3{0, 1, 0}, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rim[i] = sm.addVertex(ringTop[i], mcrpsVec3{0, 1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, rim[j], rim[i])
		}
	}
	if capBot && rBot > 1e-6 {
		cIdx := sm.addVertex(mcrpsVec3{cx, y0, cz}, mcrpsVec3{0, -1, 0}, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rim[i] = sm.addVertex(ringBot[i], mcrpsVec3{0, -1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, rim[i], rim[j])
		}
	}
}

func (sm *mcrpsSubmesh) addSphere(cx, cy, cz, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[lat] = make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			n := mcrpsVec3{sp * ct, cp, sp * st}
			p := mcrpsVec3{cx + n.x*radius, cy + n.y*radius, cz + n.z*radius}
			grid[lat][lon] = sm.addVertex(p, n, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := grid[lat][lon]
			b := grid[lat+1][lon]
			c := grid[lat+1][lon+1]
			d := grid[lat][lon+1]
			if lat > 0 {
				sm.indices = append(sm.indices, a, d, b)
			}
			if lat < latSegs-1 {
				sm.indices = append(sm.indices, b, d, c)
			}
		}
	}
}

func (sm *mcrpsSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	vCoords := make([]float64, rings)
	for k := 1; k < rings; k++ {
		vCoords[k] = vCoords[k-1] + math.Hypot(profile[k][0]-profile[k-1][0], profile[k][1]-profile[k-1][1])
	}
	for k := 0; k < rings-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		if r0 <= 1e-6 && r1 <= 1e-6 {
			continue
		}
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p00 := mcrpsVec3{cx + math.Cos(a0)*r0, y0, cz + math.Sin(a0)*r0}
			p10 := mcrpsVec3{cx + math.Cos(a1)*r0, y0, cz + math.Sin(a1)*r0}
			p11 := mcrpsVec3{cx + math.Cos(a1)*r1, y1, cz + math.Sin(a1)*r1}
			p01 := mcrpsVec3{cx + math.Cos(a0)*r1, y1, cz + math.Sin(a0)*r1}
			if r1 < 1e-6 {
				sm.addTri(p10, p00, p01, 1, 0, 0, 0, 0.5, 1)
			} else if r0 < 1e-6 {
				sm.addTri(p00, p01, p11, 0.5, 0, 0, 1, 1, 1)
			} else {
				sm.addQuad(p10, p00, p01, p11, 1, vCoords[k+1]-vCoords[k])
			}
		}
	}
}

func (sm *mcrpsSubmesh) addTube(pts []mcrpsVec3, radius float64, segs int, closed, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	rings := make([][]uint32, nPts)
	var prevN mcrpsVec3
	vDist := 0.0

	for k := 0; k < nPts; k++ {
		if k > 0 {
			vDist += pts[k].sub(pts[k-1]).len()
		}
		var tang mcrpsVec3
		if closed {
			prev := pts[(k-1+nPts)%nPts]
			next := pts[(k+1)%nPts]
			tang = next.sub(prev).norm()
		} else if k == 0 {
			tang = pts[1].sub(pts[0]).norm()
		} else if k == nPts-1 {
			tang = pts[nPts-1].sub(pts[nPts-2]).norm()
		} else {
			tang = pts[k+1].sub(pts[k-1]).norm()
		}

		var normal mcrpsVec3
		if k == 0 {
			ref := mcrpsVec3{0, 1, 0}
			if math.Abs(tang.dot(ref)) > 0.9 {
				ref = mcrpsVec3{1, 0, 0}
			}
			normal = tang.cross(ref).norm()
		} else {
			proj := prevN.sub(tang.mul(prevN.dot(tang)))
			if proj.len() < 1e-6 {
				ref := mcrpsVec3{0, 1, 0}
				if math.Abs(tang.dot(ref)) > 0.9 {
					ref = mcrpsVec3{1, 0, 0}
				}
				normal = tang.cross(ref).norm()
			} else {
				normal = proj.norm()
			}
		}
		prevN = normal
		binorm := tang.cross(normal).norm()

		rings[k] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := normal.mul(ca).add(binorm.mul(sa)).norm()
			p := pts[k].add(dir.mul(radius))
			rings[k][i] = sm.addVertex(p, dir, float64(i)/float64(segs), vDist)
		}
	}

	segCount := nPts - 1
	if closed {
		segCount = nPts
	}
	for k := 0; k < segCount; k++ {
		kn := (k + 1) % nPts
		for i := 0; i < segs; i++ {
			a := rings[k][i]
			b := rings[k][i+1]
			c := rings[kn][i+1]
			d := rings[kn][i]
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}

	if !closed && capEnds {
		t0 := pts[0].sub(pts[1]).norm()
		c0 := sm.addVertex(pts[0], t0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c0, rings[0][i+1], rings[0][i])
		}
		t1 := pts[nPts-1].sub(pts[nPts-2]).norm()
		c1 := sm.addVertex(pts[nPts-1], t1, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c1, rings[nPts-1][i], rings[nPts-1][i+1])
		}
	}
}

func (sm *mcrpsSubmesh) addBeam(a, b mcrpsVec3, width, thickness float64) {
	dir := b.sub(a)
	l := dir.len()
	if l < 1e-6 {
		return
	}
	fwd := dir.mul(1.0 / l)
	ref := mcrpsVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.92 {
		ref = mcrpsVec3{1, 0, 0}
	}
	right := ref.cross(fwd).norm()
	up := fwd.cross(right).norm()
	center := a.add(b).mul(0.5)
	sm.addOrientedBox(center, right, up, fwd, width, thickness, l)
}

// addPyramid creates a 4-sided pyramid protruding along normal from a rectangular base.
func (sm *mcrpsSubmesh) addPyramid(baseCenter, right, up, normal mcrpsVec3, bw, bh, height float64) {
	if bw <= 1e-6 || bh <= 1e-6 || height <= 1e-6 {
		return
	}
	rx := right.mul(bw * 0.5)
	uy := up.mul(bh * 0.5)
	p0 := baseCenter.sub(rx).sub(uy)
	p1 := baseCenter.add(rx).sub(uy)
	p2 := baseCenter.add(rx).add(uy)
	p3 := baseCenter.sub(rx).add(uy)
	apex := baseCenter.add(normal.mul(height))

	sm.addTri(p0, p1, apex, 0, 0, 1, 0, 0.5, 1)
	sm.addTri(p1, p2, apex, 0, 0, 1, 0, 0.5, 1)
	sm.addTri(p2, p3, apex, 0, 0, 1, 0, 0.5, 1)
	sm.addTri(p3, p0, apex, 0, 0, 1, 0, 0.5, 1)
}

// Stadium (discorectangle) 2D loop point with outward unit normal.
type mcrpsLoopPt struct {
	sx, sz float64 // spine point on the stadium center segment
	nx, nz float64 // outward unit normal in XZ
	u      float64 // normalized perimeter coordinate
}

// mcrpsStadiumLoop builds a CCW loop around a stadium with spine [-straightHalf, +straightHalf] along X.
// Any offset curve at radius r has point (sx + r*nx, sz + r*nz).
func mcrpsStadiumLoop(straightHalf float64, arcSegs, straightSegs int) []mcrpsLoopPt {
	pts := make([]mcrpsLoopPt, 0, 2*arcSegs+2*straightSegs)
	// Right semicircle: angle -pi/2 to +pi/2
	for i := 0; i < arcSegs; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		pts = append(pts, mcrpsLoopPt{
			sx: straightHalf, sz: 0,
			nx: math.Cos(ang), nz: math.Sin(ang),
		})
	}
	// +Z straight edge: x from +straightHalf to -straightHalf
	for i := 0; i < straightSegs; i++ {
		t := float64(i) / float64(straightSegs)
		pts = append(pts, mcrpsLoopPt{
			sx: straightHalf * (1.0 - 2.0*t), sz: 0,
			nx: 0, nz: 1,
		})
	}
	// Left semicircle: angle +pi/2 to +3*pi/2
	for i := 0; i < arcSegs; i++ {
		ang := math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		pts = append(pts, mcrpsLoopPt{
			sx: -straightHalf, sz: 0,
			nx: math.Cos(ang), nz: math.Sin(ang),
		})
	}
	// -Z straight edge: x from -straightHalf to +straightHalf
	for i := 0; i < straightSegs; i++ {
		t := float64(i) / float64(straightSegs)
		pts = append(pts, mcrpsLoopPt{
			sx: straightHalf * (-1.0 + 2.0*t), sz: 0,
			nx: 0, nz: -1,
		})
	}
	n := float64(len(pts))
	for i := range pts {
		pts[i].u = float64(i) / n
	}
	return pts
}

// addStadiumSweep sweeps a 2D (radius, y) profile around the stadium loop.
// Outward face orientation follows profile order: when going up on the outside (y increases, r constant),
// the normal points outward (+nx, 0, +nz).
func (sm *mcrpsSubmesh) addStadiumSweep(loop []mcrpsLoopPt, profile [][2]float64, closedProfile bool) {
	nLoop := len(loop)
	nProf := len(profile)
	if nLoop < 4 || nProf < 2 {
		return
	}
	segCount := nProf - 1
	if closedProfile {
		segCount = nProf
	}
	for k := 0; k < segCount; k++ {
		kn := (k + 1) % nProf
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[kn][0], profile[kn][1]
		segLen := math.Hypot(r1-r0, y1-y0)
		if segLen < 1e-6 {
			continue
		}
		for i := 0; i < nLoop; i++ {
			in := (i + 1) % nLoop
			l0, l1 := loop[i], loop[in]
			p00 := mcrpsVec3{l0.sx + l0.nx*r0, y0, l0.sz + l0.nz*r0}
			p10 := mcrpsVec3{l1.sx + l1.nx*r0, y0, l1.sz + l1.nz*r0}
			p11 := mcrpsVec3{l1.sx + l1.nx*r1, y1, l1.sz + l1.nz*r1}
			p01 := mcrpsVec3{l0.sx + l0.nx*r1, y1, l0.sz + l0.nz*r1}
			edgeLen := p10.sub(p00).len()
			if edgeLen < 1e-6 {
				edgeLen = p11.sub(p01).len()
			}
			// Outward normal for CCW loop when moving from k -> kn upward on exterior:
			sm.addQuad(p10, p00, p01, p11, edgeLen, segLen)
		}
	}
}

// addStadiumCap adds a flat horizontal stadium cap at height y facing up (+Y) or down (-Y).
func (sm *mcrpsSubmesh) addStadiumCap(loop []mcrpsLoopPt, radius, y float64, faceUp bool) {
	nLoop := len(loop)
	if nLoop < 4 || radius <= 1e-6 {
		return
	}
	n := mcrpsVec3{0, 1, 0}
	if !faceUp {
		n = mcrpsVec3{0, -1, 0}
	}
	cIdx := sm.addVertex(mcrpsVec3{0, y, 0}, n, 0.5, 0.5)
	rim := make([]uint32, nLoop)
	for i, lp := range loop {
		x := lp.sx + lp.nx*radius
		z := lp.sz + lp.nz*radius
		rim[i] = sm.addVertex(mcrpsVec3{x, y, z}, n, 0.5+x*0.25, 0.5+z*0.25)
	}
	for i := 0; i < nLoop; i++ {
		in := (i + 1) % nLoop
		if faceUp {
			sm.indices = append(sm.indices, cIdx, rim[in], rim[i])
		} else {
			sm.indices = append(sm.indices, cIdx, rim[i], rim[in])
		}
	}
}

// Material buckets for the craps table.
type mcrpsMeshes struct {
	wood    *mcrpsSubmesh
	felt    *mcrpsSubmesh
	leather *mcrpsSubmesh
	trim    *mcrpsSubmesh
	rubber  *mcrpsSubmesh
	layout  *mcrpsSubmesh
	dice    *mcrpsSubmesh
	chips   *mcrpsSubmesh
	rattan  *mcrpsSubmesh
}

func mcrpsNewMeshes() *mcrpsMeshes {
	return &mcrpsMeshes{
		wood:    &mcrpsSubmesh{},
		felt:    &mcrpsSubmesh{},
		leather: &mcrpsSubmesh{},
		trim:    &mcrpsSubmesh{},
		rubber:  &mcrpsSubmesh{},
		layout:  &mcrpsSubmesh{},
		dice:    &mcrpsSubmesh{},
		chips:   &mcrpsSubmesh{},
		rattan:  &mcrpsSubmesh{},
	}
}

func (m *mcrpsMeshes) all() []*mcrpsSubmesh {
	return []*mcrpsSubmesh{m.wood, m.felt, m.leather, m.trim, m.rubber, m.layout, m.dice, m.chips, m.rattan}
}

func mcrpsBuildMaterials(opts mcrpsOptions) [9]scenemodel.Material {
	var (
		woodCol    [3]float32
		woodR      float32 = 0.34
		feltCol    [3]float32
		feltR      float32 = 0.90
		leatherCol [3]float32
		leatherR   float32 = 0.42
		trimCol    [3]float32
		trimR      float32 = 0.20
		trimM      float32 = 0.94
		rubberCol  [3]float32
		layoutCol  [3]float32
	)

	switch opts.Style {
	case "speakeasy":
		// 1920s noir dark walnut cabinet, deep burgundy baize, oxblood leather rail, aged brass hardware.
		woodCol = [3]float32{0.18, 0.11, 0.07}
		woodR = 0.38
		feltCol = [3]float32{0.34, 0.06, 0.09}
		leatherCol = [3]float32{0.22, 0.07, 0.06}
		leatherR = 0.46
		trimCol = [3]float32{0.78, 0.59, 0.24}
		trimR = 0.28
		trimM = 0.90
		rubberCol = [3]float32{0.16, 0.05, 0.06}
		layoutCol = [3]float32{0.92, 0.84, 0.62}
	case "brass":
		// Steampunk mahogany & riveted brass parlor dice pit, deep-teal baize, cognac saddle leather.
		woodCol = [3]float32{0.28, 0.12, 0.07}
		woodR = 0.32
		feltCol = [3]float32{0.05, 0.25, 0.26}
		leatherCol = [3]float32{0.36, 0.18, 0.09}
		leatherR = 0.40
		trimCol = [3]float32{0.84, 0.66, 0.26}
		trimR = 0.22
		trimM = 0.95
		rubberCol = [3]float32{0.07, 0.14, 0.15}
		layoutCol = [3]float32{0.95, 0.85, 0.56}
	default: // vegas
		// Classic Las Vegas mahogany & emerald casino craps pit, black padded leather, polished chrome trim.
		woodCol = [3]float32{0.32, 0.13, 0.08}
		woodR = 0.30
		feltCol = [3]float32{0.05, 0.36, 0.16}
		leatherCol = [3]float32{0.07, 0.07, 0.08}
		leatherR = 0.38
		trimCol = [3]float32{0.84, 0.86, 0.89}
		trimR = 0.16
		trimM = 0.96
		rubberCol = [3]float32{0.06, 0.16, 0.09}
		layoutCol = [3]float32{0.94, 0.91, 0.78}
	}

	return [9]scenemodel.Material{
		{
			Name:      "craps_wood",
			BaseColor: math3d.Vec4{X: woodCol[0], Y: woodCol[1], Z: woodCol[2], W: 1},
			Roughness: woodR,
			Metallic:  0.04,
		},
		{
			Name:      "craps_felt",
			BaseColor: math3d.Vec4{X: feltCol[0], Y: feltCol[1], Z: feltCol[2], W: 1},
			Roughness: feltR,
			Metallic:  0.0,
		},
		{
			Name:      "craps_leather",
			BaseColor: math3d.Vec4{X: leatherCol[0], Y: leatherCol[1], Z: leatherCol[2], W: 1},
			Roughness: leatherR,
			Metallic:  0.04,
		},
		{
			Name:      "craps_trim",
			BaseColor: math3d.Vec4{X: trimCol[0], Y: trimCol[1], Z: trimCol[2], W: 1},
			Roughness: trimR,
			Metallic:  trimM,
		},
		{
			Name:      "craps_rubber",
			BaseColor: math3d.Vec4{X: rubberCol[0], Y: rubberCol[1], Z: rubberCol[2], W: 1},
			Roughness: 0.76,
			Metallic:  0.02,
		},
		{
			Name:      "craps_layout",
			BaseColor: math3d.Vec4{X: layoutCol[0], Y: layoutCol[1], Z: layoutCol[2], W: 1},
			Roughness: 0.68,
			Metallic:  0.02,
		},
		{
			Name:      "craps_dice",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.06, Z: 0.08, W: 1},
			Emissive:  math3d.Vec3{X: 0.10, Y: 0.01, Z: 0.01},
			Roughness: 0.12,
			Metallic:  0.05,
		},
		{
			Name:      "craps_chips",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.24, Z: 0.56, W: 1},
			Roughness: 0.34,
			Metallic:  0.06,
		},
		{
			Name:      "craps_rattan",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.56, Z: 0.30, W: 1},
			Roughness: 0.44,
			Metallic:  0.02,
		},
	}
}

// Dimensions derived from user options.
type mcrpsDims struct {
	w, d, h      float64
	outerR       float64 // outer stadium radius (leather armrest outer edge)
	straightHalf float64 // half-length of straight spine along X
	cabR         float64 // wood cabinet outer radius
	railOutR     float64 // chip rail outer shoulder radius
	railInR      float64 // chip rail inner lip radius (inner pit wall)
	tubBotY      float64 // bottom of wooden craps tub
	feltY        float64 // baize playing bed Y
	railBaseY    float64 // chip rail deck Y
	railTopY     float64 // top of padded armrest Y
	g1R, g2R     float64 // centerline radii of outer and inner chip grooves
	grooveBotY   float64 // floor Y of chip grooves
}

func mcrpsComputeDims(opts mcrpsOptions) mcrpsDims {
	w, d, h := opts.Width, opts.Depth, opts.Height
	outerR := math.Min(d*0.5, w*0.42)
	straightHalf := math.Max(0.0, w*0.5-outerR)
	armThick := math.Min(0.085, outerR*0.14)
	railWidth := math.Min(0.145, outerR*0.24)
	cabR := outerR - armThick*0.45
	railOutR := outerR - armThick
	railInR := math.Max(outerR*0.35, railOutR-railWidth)

	tubBotY := h * 0.55
	feltY := h * 0.72
	railBaseY := h * 0.90
	railTopY := h

	gSpan := railOutR - railInR
	g1R := railOutR - gSpan*0.28
	g2R := railInR + gSpan*0.28
	grooveBotY := railBaseY - math.Min(0.022, h*0.024)

	return mcrpsDims{
		w:            w,
		d:            d,
		h:            h,
		outerR:       outerR,
		straightHalf: straightHalf,
		cabR:         cabR,
		railOutR:     railOutR,
		railInR:      railInR,
		tubBotY:      tubBotY,
		feltY:        feltY,
		railBaseY:    railBaseY,
		railTopY:     railTopY,
		g1R:          g1R,
		g2R:          g2R,
		grooveBotY:   grooveBotY,
	}
}

// mcrpsBuildTub builds the stadium-oval wooden cabinet, inner pit walls, double-groove chip rail,
// padded leather outer armrest, baize bed, and trim bands.
func mcrpsBuildTub(ms *mcrpsMeshes, dims mcrpsDims, loop []mcrpsLoopPt, style string) {
	// 1. Wooden outer apron, double-groove chip-holder rail, and high inner pit wall.
	gSpan := dims.railOutR - dims.railInR
	gHalfW := gSpan * 0.16
	railLipY := dims.railBaseY + math.Min(0.012, dims.h*0.012)
	botMoldingR := dims.cabR + 0.014
	midApronY := dims.tubBotY + (dims.railBaseY-dims.tubBotY)*0.12

	woodProfile := [][2]float64{
		{dims.cabR - 0.025, dims.tubBotY},
		{botMoldingR, dims.tubBotY + 0.015},
		{botMoldingR, midApronY},
		{dims.cabR, midApronY + 0.012},
		{dims.cabR, dims.railBaseY - 0.028},
		{dims.railOutR + 0.012, dims.railBaseY - 0.008},
		{dims.railOutR, dims.railBaseY},
		// Outer chip groove
		{dims.g1R + gHalfW, dims.railBaseY},
		{dims.g1R + gHalfW*0.85, dims.grooveBotY},
		{dims.g1R - gHalfW*0.85, dims.grooveBotY},
		{dims.g1R - gHalfW, dims.railBaseY},
		// Center ridge between grooves
		{dims.g2R + gHalfW, dims.railBaseY},
		// Inner chip groove
		{dims.g2R + gHalfW*0.85, dims.grooveBotY},
		{dims.g2R - gHalfW*0.85, dims.grooveBotY},
		{dims.g2R - gHalfW, dims.railBaseY},
		// Inner pit lip and high wall down to felt
		{dims.railInR + 0.008, railLipY},
		{dims.railInR, railLipY},
		{dims.railInR, dims.feltY - 0.005},
	}
	ms.wood.addStadiumSweep(loop, woodProfile, false)
	// Underside cap of the craps tub.
	ms.wood.addStadiumCap(loop, dims.cabR-0.025, dims.tubBotY, false)

	// 2. Padded leather outer armrest wrapped around the entire rim.
	armMidR := (dims.outerR + dims.railOutR) * 0.5
	armRx := (dims.outerR - dims.railOutR) * 0.52
	armMidY := (dims.railBaseY + dims.railTopY) * 0.5
	armRy := (dims.railTopY - dims.railBaseY) * 0.52
	armSegs := 10
	armProfile := make([][2]float64, armSegs)
	for i := 0; i < armSegs; i++ {
		ang := -math.Pi*0.65 + (2.0*math.Pi)*float64(i)/float64(armSegs)
		armProfile[i] = [2]float64{
			armMidR + math.Cos(ang)*armRx,
			armMidY + math.Sin(ang)*armRy,
		}
	}
	ms.leather.addStadiumSweep(loop, armProfile, true)

	// 3. Baize playing bed at feltY.
	ms.felt.addStadiumCap(loop, dims.railInR+0.002, dims.feltY, true)

	// 4. Metallic perimeter trim bands (chrome for vegas, brass for speakeasy/brass).
	bandH := math.Min(0.018, dims.h*0.018)
	upperBandY := dims.railBaseY - 0.048
	lowerBandY := dims.tubBotY + 0.048
	for _, by := range []float64{lowerBandY, upperBandY} {
		bandProf := [][2]float64{
			{dims.cabR - 0.002, by},
			{dims.cabR + 0.009, by + bandH*0.2},
			{dims.cabR + 0.009, by + bandH*0.8},
			{dims.cabR - 0.002, by + bandH},
		}
		ms.trim.addStadiumSweep(loop, bandProf, false)
	}

	// Style-specific perimeter trim accents.
	switch style {
	case "brass":
		// Heavy riveted brass upper rail collar & domed brass studs around the entire apron.
		studY := (lowerBandY + upperBandY) * 0.5
		for i, lp := range loop {
			if i%2 == 0 {
				sx := lp.sx + lp.nx*(dims.cabR+0.006)
				sz := lp.sz + lp.nz*(dims.cabR+0.006)
				ms.trim.addSphere(sx, studY, sz, 0.012, 6, 8)
				ms.trim.addSphere(sx, upperBandY+bandH*0.5, sz, 0.010, 6, 8)
			}
		}
		// Ornate brass corner finials at the 4 quadrant shoulders.
		finialR := dims.outerR - 0.025
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fx := sx * (dims.straightHalf + finialR*0.35)
				fz := sz * (finialR * 0.94)
				finialProf := [][2]float64{
					{0.030, dims.railTopY - 0.010},
					{0.032, dims.railTopY + 0.008},
					{0.016, dims.railTopY + 0.024},
					{0.024, dims.railTopY + 0.048},
					{0.014, dims.railTopY + 0.070},
					{0.004, dims.railTopY + 0.095},
					{0.000, dims.railTopY + 0.105},
				}
				ms.trim.addLathe(fx, fz, finialProf, 12)
			}
		}
	case "speakeasy":
		// Brass corner shoulder plates & vintage brass cigar/drink rests along the outer shoulders.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px := sx * (dims.straightHalf + dims.cabR*0.20)
				pz := sz * (dims.cabR + 0.006)
				ms.trim.addBox(px, (dims.tubBotY+dims.railBaseY)*0.5, pz, 0.14, (dims.railBaseY-dims.tubBotY)*0.68, 0.014)
				// Corner brass cup/cigar rest recessed near outer rim.
				rx := sx * (dims.straightHalf + dims.railOutR*0.26)
				rz := sz * (dims.railOutR * 0.96)
				ms.trim.addCylinder(rx, dims.railBaseY-0.01, rz, 0.036, 0.038, 0.024, 12, 0, 0, true, true)
			}
		}
	default: // vegas
		// Chrome drink-holder cup inserts at the 4 shoulder corners.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				rx := sx * (dims.straightHalf + dims.railOutR*0.22)
				rz := sz * (dims.railOutR * 0.98)
				ms.trim.addCylinder(rx, dims.railBaseY-0.008, rz, 0.038, 0.042, 0.022, 12, 0, 0, true, true)
			}
		}
	}
}

// mcrpsBuildBumpers adds pyramid-studded rubber diamond bumper walls at both semicircular ends.
func mcrpsBuildBumpers(ms *mcrpsMeshes, dims mcrpsDims) {
	bumpH := (dims.railBaseY - dims.feltY) * 0.86
	if bumpH < 0.04 {
		return
	}
	yBot := dims.feltY + 0.006
	yTop := yBot + bumpH
	backR := dims.railInR - 0.004
	thick := math.Min(0.012, dims.railInR*0.04)

	arcSteps := 14
	pyrRows := 4
	pyrDepth := math.Min(0.016, dims.railInR*0.05)

	for _, side := range []float64{-1, 1} {
		cx := side * dims.straightHalf
		angStart := -math.Pi * 0.46
		angEnd := math.Pi * 0.46
		if side < 0 {
			angStart = math.Pi * 0.54
			angEnd = math.Pi * 1.46
		}
		dAng := (angEnd - angStart) / float64(arcSteps)
		arcStepLen := backR * math.Abs(dAng)
		rowH := bumpH / float64(pyrRows)

		// Curved rubber backing sheet.
		for i := 0; i < arcSteps; i++ {
			a0 := angStart + dAng*float64(i)
			a1 := angStart + dAng*float64(i+1)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			inR := backR - thick

			// Inner face facing toward the pit center.
			p00 := mcrpsVec3{cx + c0*inR, yBot, s0 * inR}
			p10 := mcrpsVec3{cx + c1*inR, yBot, s1 * inR}
			p11 := mcrpsVec3{cx + c1*inR, yTop, s1 * inR}
			p01 := mcrpsVec3{cx + c0*inR, yTop, s0 * inR}
			ms.rubber.addQuad(p00, p10, p11, p01, arcStepLen, bumpH)

			// Top cap of bumper sheet.
			t0 := mcrpsVec3{cx + c0*backR, yTop, s0 * backR}
			t1 := mcrpsVec3{cx + c1*backR, yTop, s1 * backR}
			ms.rubber.addQuad(p01, p11, t1, t0, arcStepLen, thick)

			// Pyramid studs protruding inward from the backing sheet.
			aMid := 0.5 * (a0 + a1)
			cm, sm := math.Cos(aMid), math.Sin(aMid)
			inNorm := mcrpsVec3{-cm, 0, -sm}
			right := mcrpsVec3{-sm, 0, cm}
			up := mcrpsVec3{0, 1, 0}

			for r := 0; r < pyrRows; r++ {
				py := yBot + (float64(r)+0.5)*rowH
				bc := mcrpsVec3{cx + cm*inR, py, sm * inR}
				ms.rubber.addPyramid(bc, right, up, inNorm, arcStepLen*0.86, rowH*0.86, pyrDepth)
			}
		}
	}
}

// mcrpsBuildLayout adds raised baize layout divider strips (Pass Line, Don't Pass, Come, Field,
// numbered Place boxes, and central Proposition/Hardways box).
func mcrpsBuildLayout(ms *mcrpsMeshes, dims mcrpsDims) {
	y := dims.feltY + 0.0025
	stripH := 0.003
	stripW := math.Min(0.011, dims.railInR*0.025)

	// Inner playing area half-extents.
	pitX := dims.straightHalf + dims.railInR*0.62
	pitZ := dims.railInR * 0.80

	// 1. Pass Line & Don't Pass curved outer tracks along player side (+Z) and both ends.
	for _, rFrac := range []float64{0.82, 0.66} {
		r := dims.railInR * rFrac
		segs := 12
		for _, side := range []float64{-1, 1} {
			cx := side * dims.straightHalf
			aStart := -math.Pi * 0.36
			aEnd := math.Pi * 0.50
			if side < 0 {
				aStart = math.Pi * 0.50
				aEnd = math.Pi * 1.36
			}
			for i := 0; i < segs; i++ {
				a0 := aStart + (aEnd-aStart)*float64(i)/float64(segs)
				a1 := aStart + (aEnd-aStart)*float64(i+1)/float64(segs)
				p0 := mcrpsVec3{cx + math.Cos(a0)*r, y, math.Sin(a0) * r}
				p1 := mcrpsVec3{cx + math.Cos(a1)*r, y, math.Sin(a1) * r}
				ms.layout.addBeam(p0, p1, stripW, stripH)
			}
		}
		// Straight +Z connector along player front.
		if dims.straightHalf > 0.02 {
			ms.layout.addBox(0, y, r, dims.straightHalf*2.0, stripH, stripW)
		}
	}

	// 2. Central Proposition & Hardways box (in front of stickman).
	propW := math.Min(dims.w*0.20, dims.straightHalf*0.95+0.26)
	propD := pitZ * 0.88
	propZ := -pitZ * 0.08
	ms.layout.addBox(0, y, propZ-propD*0.5, propW, stripH, stripW)
	ms.layout.addBox(0, y, propZ+propD*0.5, propW, stripH, stripW)
	ms.layout.addBox(-propW*0.5, y, propZ, stripW, stripH, propD)
	ms.layout.addBox(propW*0.5, y, propZ, stripW, stripH, propD)
	// Internal hardways grid dividers.
	for _, fy := range []float64{-0.22, 0.05, 0.28} {
		ms.layout.addBox(0, y, propZ+propD*fy, propW, stripH, stripW*0.8)
	}
	ms.layout.addBox(0, y, propZ-propD*0.08, stripW*0.8, stripH, propD*0.52)

	// 3. Mirrored Left and Right Place Bet (4-5-6-8-9-10), Come, and Field boxes.
	for _, side := range []float64{-1, 1} {
		xIn := side * (propW*0.5 + 0.04)
		xOut := side * (pitX * 0.86)
		if math.Abs(xOut-xIn) < 0.14 {
			continue
		}
		xMid := 0.5 * (xIn + xOut)
		boxW := math.Abs(xOut - xIn)

		// Place numbers strip near dealer side (-Z).
		zTop := -pitZ * 0.68
		zBot := -pitZ * 0.22
		ms.layout.addBox(xMid, y, zTop, boxW, stripH, stripW)
		ms.layout.addBox(xMid, y, zBot, boxW, stripH, stripW)
		for k := 0; k <= 6; k++ {
			t := float64(k) / 6.0
			xk := xIn + (xOut-xIn)*t
			ms.layout.addBox(xk, y, 0.5*(zTop+zBot), stripW*0.85, stripH, zBot-zTop)
		}

		// Come & Field horizontal dividers.
		zCome := pitZ * 0.12
		zField := pitZ * 0.42
		ms.layout.addBox(xMid, y, zCome, boxW, stripH, stripW)
		ms.layout.addBox(xMid, y, zField, boxW, stripH, stripW)
		ms.layout.addBox(xIn, y, 0.5*(zBot+zField), stripW, stripH, zField-zBot)
		ms.layout.addBox(xOut, y, 0.5*(zBot+zField), stripW, stripH, zField-zBot)
	}
}

// mcrpsBuildDealerBank adds the central boxman chip bank tray with stacked house chips and locked drop box.
func mcrpsBuildDealerBank(ms *mcrpsMeshes, dims mcrpsDims) {
	bankW := math.Min(dims.w*0.26, math.Max(0.46, dims.straightHalf*1.15))
	bankD := math.Min(0.24, dims.railInR*0.44)
	bankZ := -dims.railInR - bankD*0.18
	bankY := dims.railBaseY - 0.015

	// Mahogany/walnut bank tray housing recessed at dealer's -Z center.
	ms.wood.addBox(0, bankY-0.022, bankZ, bankW+0.04, 0.055, bankD+0.03)
	// Side walls & rear lip.
	ms.wood.addBox(-bankW*0.5-0.012, bankY+0.016, bankZ, 0.024, 0.042, bankD+0.03)
	ms.wood.addBox(bankW*0.5+0.012, bankY+0.016, bankZ, 0.024, 0.042, bankD+0.03)
	ms.wood.addBox(0, bankY+0.016, bankZ-bankD*0.5-0.010, bankW+0.048, 0.042, 0.020)

	// Metallic bank cover rail bars across the chip channels.
	ms.trim.addBox(0, bankY+0.038, bankZ-bankD*0.36, bankW+0.02, 0.012, 0.014)
	ms.trim.addBox(0, bankY+0.038, bankZ+bankD*0.36, bankW+0.02, 0.012, 0.014)

	// Bank chip tube channels with house chips (alternating red & blue/gold columns).
	cols := 8
	colSpacing := (bankW - 0.04) / float64(cols)
	chipR := math.Min(0.019, colSpacing*0.42)
	for c := 0; c < cols; c++ {
		cx := -bankW*0.5 + 0.02 + (float64(c)+0.5)*colSpacing
		// Divider fin between chip tubes.
		if c > 0 {
			ms.trim.addBox(cx-colSpacing*0.5, bankY+0.008, bankZ, 0.004, 0.026, bankD*0.86)
		}
		// Horizontal chip stack lying inside the dealer bank tube.
		stackLen := bankD * 0.78
		p0 := mcrpsVec3{cx, bankY + 0.016, bankZ - stackLen*0.5}
		p1 := mcrpsVec3{cx, bankY + 0.016, bankZ + stackLen*0.5}
		if c%2 == 0 {
			ms.chips.addTube([]mcrpsVec3{p0, p1}, chipR, 10, false, true)
		} else {
			ms.dice.addTube([]mcrpsVec3{p0, p1}, chipR, 10, false, true)
		}
	}

	// Locked cash drop box mounted underneath the apron on the dealer side + money slot on felt.
	dropH := math.Min(0.24, dims.tubBotY*0.42)
	ms.trim.addBox(bankW*0.28, dims.tubBotY-dropH*0.5, -dims.cabR*0.62, 0.16, dropH, 0.14)
	ms.trim.addBox(bankW*0.28, dims.feltY+0.004, -dims.railInR*0.82, 0.09, 0.006, 0.028)
}

// mcrpsBuildPedestals builds style-specific twin heavy pedestal legs and a perimeter brass/chrome footrail bar.
func mcrpsBuildPedestals(ms *mcrpsMeshes, dims mcrpsDims, loop []mcrpsLoopPt, style string) {
	pedX := math.Max(dims.straightHalf*0.72, dims.w*0.24)
	pedH := dims.tubBotY
	pedW := math.Min(0.42, dims.w*0.14)
	pedD := math.Min(dims.cabR*1.28, dims.d*0.64)

	switch style {
	case "speakeasy":
		// 1920s noir turned fluted twin-column pedestals joined by H-stretchers & brass ferrules.
		for _, side := range []float64{-1, 1} {
			px := side * pedX
			// Heavy walnut base plinth runner grounded at y = 0.
			ms.wood.addBox(px, 0.035, 0, pedW*0.78, 0.070, pedD)
			ms.wood.addBox(px, 0.082, 0, pedW*0.62, 0.026, pedD*0.88)
			// Top saddle bolster under tub.
			ms.wood.addBox(px, pedH-0.035, 0, pedW*0.82, 0.070, pedD*0.92)

			// Twin turned fluted columns per pedestal.
			for _, zSign := range []float64{-1, 1} {
				cz := zSign * pedD * 0.30
				colR := math.Min(0.068, pedW*0.22)
				// Brass ferrule at base.
				ms.trim.addCylinder(px, 0.095, cz, colR*1.08, colR*0.95, 0.065, 14, 0, 0, true, true)
				// Turned vase bulb.
				vaseProf := [][2]float64{
					{colR * 0.92, 0.16},
					{colR * 1.24, 0.22},
					{colR * 0.85, 0.29},
				}
				ms.wood.addLathe(px, cz, vaseProf, 14)
				// Fluted shaft.
				shaftY0 := 0.29
				shaftH := math.Max(0.06, pedH-0.07-shaftY0)
				ms.wood.addCylinder(px, shaftY0, cz, colR*0.85, colR*0.78, shaftH, 18, 0.10, 10, true, true)
				// Upper brass collar.
				ms.trim.addCylinder(px, pedH-0.095, cz, colR*0.92, colR*1.05, 0.028, 14, 0, 0, true, true)
			}
		}
		// Central longitudinal mahogany stretcher beam with turned center finial.
		ms.wood.addBox(0, pedH*0.32, 0, pedX*2.0, 0.065, 0.075)
		ms.trim.addSphere(0, pedH*0.32+0.055, 0, 0.032, 8, 10)

	case "brass":
		// Steampunk riveted mahogany-and-brass twin pedestal piers with X-brace brass struts.
		for _, side := range []float64{-1, 1} {
			px := side * pedX
			// Heavy flanged brass-and-wood floor footplate grounded at y = 0.
			ms.trim.addBox(px, 0.022, 0, pedW*1.08, 0.044, pedD*1.04)
			ms.wood.addBox(px, 0.068, 0, pedW*0.92, 0.052, pedD*0.92)
			// Main pedestal pier box.
			pierH := math.Max(0.08, pedH-0.094)
			ms.wood.addBox(px, 0.094+pierH*0.5, 0, pedW*0.76, pierH, pedD*0.78)
			// Riveted vertical brass corner straps on all 4 corners of each pier.
			for _, cx := range []float64{-1, 1} {
				for _, cz := range []float64{-1, 1} {
					bx := px + cx*pedW*0.39
					bz := cz * pedD * 0.40
					ms.trim.addBox(bx, 0.094+pierH*0.5, bz, 0.032, pierH, 0.032)
					// Rivet domes along corner strap.
					for k := 0; k < 4; k++ {
						ry := 0.14 + pierH*0.80*float64(k)/3.0
						ms.trim.addSphere(bx+cx*0.014, ry, bz+cz*0.014, 0.009, 6, 8)
					}
				}
			}
			// Top brass collar plate.
			ms.trim.addBox(px, pedH-0.022, 0, pedW*0.98, 0.044, pedD*0.94)
		}
		// Steampunk brass X-brace truss connecting the twin pedestals.
		ms.trim.addBeam(mcrpsVec3{-pedX, 0.14, 0}, mcrpsVec3{pedX, pedH - 0.10, 0}, 0.034, 0.034)
		ms.trim.addBeam(mcrpsVec3{-pedX, pedH - 0.10, 0}, mcrpsVec3{pedX, 0.14, 0}, 0.034, 0.034)
		ms.trim.addSphere(0, (0.14+pedH-0.10)*0.5, 0, 0.048, 8, 12)

	default: // vegas
		// Classic Las Vegas twin heavy paneled mahogany pedestals with chrome kickplates.
		for _, side := range []float64{-1, 1} {
			px := side * pedX
			// Grounded plinth foot & chrome kickplate at y = 0.
			ms.trim.addBox(px, 0.020, 0, pedW*1.04, 0.040, pedD*1.02)
			ms.wood.addBox(px, 0.064, 0, pedW*0.94, 0.048, pedD*0.94)
			// Tapered/stepped paneled mahogany pedestal core.
			coreH := math.Max(0.08, pedH-0.088)
			ms.wood.addBox(px, 0.088+coreH*0.5, 0, pedW*0.76, coreH, pedD*0.80)
			// Raised decorative side frames on each pedestal.
			ms.wood.addBox(px, 0.088+coreH*0.5, 0, pedW*0.82, coreH*0.72, pedD*0.60)
			// Upper chrome transition collar.
			ms.trim.addBox(px, pedH-0.018, 0, pedW*0.88, 0.036, pedD*0.86)
		}
		// Twin low mahogany cross-tie rails between pedestals.
		ms.wood.addBox(0, pedH*0.36, 0, pedX*2.0, 0.075, 0.095)
	}

	// Full-perimeter tubular brass/chrome footrail bar around the player sides & ends.
	footY := math.Min(0.18, dims.h*0.18)
	footR := dims.cabR + 0.045
	footPts := make([]mcrpsVec3, len(loop))
	for i, lp := range loop {
		footPts[i] = mcrpsVec3{lp.sx + lp.nx*footR, footY, lp.sz + lp.nz*footR}
	}
	ms.trim.addTube(footPts, 0.018, 10, true, false)

	// Floor-mounted angled footrail stanchion brackets around the perimeter.
	bracketStep := len(loop) / 8
	if bracketStep < 1 {
		bracketStep = 1
	}
	for i := 0; i < len(loop); i += bracketStep {
		lp := loop[i]
		pRail := mcrpsVec3{lp.sx + lp.nx*footR, footY, lp.sz + lp.nz*footR}
		pFloor := mcrpsVec3{lp.sx + lp.nx*(footR-0.09), 0.012, lp.sz + lp.nz*(footR-0.09)}
		ms.trim.addBeam(pFloor, pRail, 0.022, 0.022)
		ms.trim.addCylinder(pFloor.x, 0, pFloor.z, 0.034, 0.028, 0.016, 10, 0, 0, true, true)
	}
}

// mcrpsAddDie places a ruby-red casino die on the baize with crisp white pip dots on top and sides.
func mcrpsAddDie(ms *mcrpsMeshes, cx, feltY, cz, size, yaw float64) {
	cy := feltY + size*0.5
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	right := mcrpsVec3{cs, 0, -sn}
	up := mcrpsVec3{0, 1, 0}
	fwd := mcrpsVec3{sn, 0, cs}
	center := mcrpsVec3{cx, cy, cz}

	ms.dice.addOrientedBox(center, right, up, fwd, size, size, size)

	// White pip dots on top face (5 pips) and front/side faces (3 & 4 pips).
	pipR := size * 0.115
	pipThick := size * 0.022
	half := size * 0.5
	off := size * 0.25

	addPip := func(localX, localY, localZ float64) {
		p := center.add(right.mul(localX)).add(up.mul(localY)).add(fwd.mul(localZ))
		ms.layout.addOrientedBox(p, right, up, fwd, pipR*1.6, pipThick, pipR*1.6)
	}
	// Top face (+Y): 5 pips
	addPip(0, half+pipThick*0.35, 0)
	addPip(-off, half+pipThick*0.35, -off)
	addPip(off, half+pipThick*0.35, -off)
	addPip(-off, half+pipThick*0.35, off)
	addPip(off, half+pipThick*0.35, off)

	// Front face (+Z): 3 pips diagonal
	addSidePip := func(localX, localY, localZ float64) {
		p := center.add(right.mul(localX)).add(up.mul(localY)).add(fwd.mul(localZ))
		ms.layout.addOrientedBox(p, right, up, fwd, pipR*1.5, pipR*1.5, pipThick)
	}
	addSidePip(0, 0, half+pipThick*0.35)
	addSidePip(-off, off, half+pipThick*0.35)
	addSidePip(off, -off, half+pipThick*0.35)
}

// mcrpsBuildProps adds mid-roll casino craps props: pair of ruby-red dice, ON/OFF marker puck,
// stickman's curved rattan dice-hook, and stacked player rail chips along both chip grooves.
func mcrpsBuildProps(ms *mcrpsMeshes, dims mcrpsDims, loop []mcrpsLoopPt, rng *mcrpsRNG) {
	// 1. Pair of ruby-red casino dice mid-table on the felt.
	dieSize := math.Min(0.034, dims.railInR*0.075)
	d1x := rng.rangeFloat(-0.22, -0.06) * math.Max(1.0, dims.straightHalf)
	d1z := rng.rangeFloat(-0.10, 0.18) * dims.railInR
	d2x := d1x + rng.rangeFloat(0.06, 0.14)
	d2z := d1z + rng.rangeFloat(-0.08, 0.08)
	mcrpsAddDie(ms, d1x, dims.feltY, d1z, dieSize, rng.rangeFloat(0.15, 1.35))
	mcrpsAddDie(ms, d2x, dims.feltY, d2z, dieSize, rng.rangeFloat(1.65, 2.95))

	// 2. ON/OFF marker puck resting on the Place Bet box (white ON top, dark OFF bottom, brass rim).
	puckR := math.Min(0.044, dims.railInR*0.095)
	puckH := 0.022
	puckX := dims.straightHalf*0.42 + rng.rangeFloat(-0.05, 0.05)
	puckZ := -dims.railInR * 0.36
	ms.chips.addCylinder(puckX, dims.feltY, puckZ, puckR, puckR, puckH*0.48, 16, 0, 0, true, true)
	ms.layout.addCylinder(puckX, dims.feltY+puckH*0.48, puckZ, puckR, puckR, puckH*0.52, 16, 0, 0, false, true)
	ms.trim.addCylinder(puckX, dims.feltY+puckH*0.42, puckZ, puckR*1.03, puckR*1.03, puckH*0.16, 16, 0, 0, false, false)

	// 3. Stickman's curved rattan dice-hook resting across the front rail into the pit.
	stickLen := math.Min(dims.d*0.72, 1.05)
	stickX0 := rng.rangeFloat(-0.08, 0.08)
	stickPts := []mcrpsVec3{
		{stickX0 - 0.04, dims.railTopY + 0.015, dims.outerR * 0.94},
		{stickX0 - 0.02, dims.railBaseY + 0.032, dims.railInR * 0.96},
		{stickX0 + 0.01, dims.feltY + 0.075, dims.railInR * 0.56},
		{stickX0 + 0.03, dims.feltY + 0.022, dims.railInR * 0.20},
		{stickX0 + 0.05, dims.feltY + 0.014, dims.railInR*0.20 - stickLen*0.18},
		// Classic curved J-hook blade at the dice end.
		{stickX0 + 0.11, dims.feltY + 0.014, dims.railInR*0.20 - stickLen*0.22},
		{stickX0 + 0.15, dims.feltY + 0.014, dims.railInR*0.20 - stickLen*0.16},
		{stickX0 + 0.13, dims.feltY + 0.014, dims.railInR*0.20 - stickLen*0.09},
	}
	ms.rattan.addTube(stickPts, 0.0095, 8, false, true)
	// Wrapped handle grip at the stickman's end.
	ms.leather.addTube(stickPts[:2], 0.013, 8, false, true)

	// 4. Stacked player chips resting inside the double chip-holder grooves around the player sides.
	chipR := math.Min(0.020, (dims.railOutR-dims.railInR)*0.15)
	chipThick := 0.0042
	for i, lp := range loop {
		// Skip the dealer's bank zone along the -Z straight side.
		if lp.nz < -0.7 && math.Abs(lp.sx) < dims.straightHalf*0.75 {
			continue
		}
		if i%3 != 0 {
			continue
		}
		for gIdx, gR := range []float64{dims.g1R, dims.g2R} {
			if (i+gIdx)%2 != 0 && rng.float64() < 0.35 {
				continue
			}
			cx := lp.sx + lp.nx*gR
			cz := lp.sz + lp.nz*gR
			count := 4 + rng.intn(8)
			stackH := float64(count) * chipThick
			if (i+gIdx)%3 == 0 {
				ms.dice.addCylinder(cx, dims.grooveBotY, cz, chipR, chipR, stackH, 10, 0, 0, true, true)
			} else if (i+gIdx)%3 == 1 {
				ms.chips.addCylinder(cx, dims.grooveBotY, cz, chipR, chipR, stackH, 10, 0, 0, true, true)
			} else {
				ms.layout.addCylinder(cx, dims.grooveBotY, cz, chipR, chipR, stackH, 10, 0, 0, true, true)
			}
		}
	}
}

func mcrpsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcrpsBuild(opts mcrpsOptions) (*scenemodel.Built, mcrpsReport, error) {
	switch opts.Style {
	case "vegas", "speakeasy", "brass":
	default:
		return nil, mcrpsReport{}, fmt.Errorf("gen mesh craps: unknown style %q", opts.Style)
	}

	rng := mcrpsNewRNG(opts.Seed)
	ms := mcrpsNewMeshes()
	dims := mcrpsComputeDims(opts)
	loop := mcrpsStadiumLoop(dims.straightHalf, 18, 6)

	mcrpsBuildTub(ms, dims, loop, opts.Style)
	mcrpsBuildBumpers(ms, dims)
	mcrpsBuildLayout(ms, dims)
	mcrpsBuildDealerBank(ms, dims)
	mcrpsBuildPedestals(ms, dims, loop, opts.Style)
	if opts.Props {
		mcrpsBuildProps(ms, dims, loop, rng)
	}

	// Ground the entire assembly so BoundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mcrpsBuildMaterials(opts)
	type mcrpsGroup struct {
		mesh *mcrpsSubmesh
		mat  scenemodel.Material
	}
	groups := []mcrpsGroup{
		{ms.wood, mats[0]},
		{ms.felt, mats[1]},
		{ms.leather, mats[2]},
		{ms.trim, mats[3]},
		{ms.rubber, mats[4]},
		{ms.layout, mats[5]},
		{ms.dice, mats[6]},
		{ms.chips, mats[7]},
		{ms.rattan, mats[8]},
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
	node := scene3d.NewNode("craps_table")
	if err := root.AddChild(node); err != nil {
		return nil, mcrpsReport{}, fmt.Errorf("gen mesh craps: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"craps_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "craps_table",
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

	rep := mcrpsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcrpsCleanVec3(bMin),
		BoundsMax: mcrpsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrpsWriteGLB(outPath string, opts mcrpsOptions) (mcrpsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrpsReport{}, errors.New("gen mesh craps: output path is required")
	}

	built, rep, err := mcrpsBuild(opts)
	if err != nil {
		return mcrpsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshcraps-*.tmp")
	if err != nil {
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mcrpsReport{}, fmt.Errorf("gen mesh craps: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
