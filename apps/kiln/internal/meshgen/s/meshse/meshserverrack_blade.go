package meshse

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
	msvblStyleEnterprise = "enterprise"
	msvblStyleLiquid     = "liquid"
	msvblStyleMainframe  = "mainframe"

	msvblMatObsidian  = "obsidian"
	msvblMatTitanium  = "titanium"
	msvblMatCleanroom = "cleanroom"
	msvblMatRetro     = "retro"

	msvblDefaultStyle    = msvblStyleEnterprise
	msvblDefaultMaterial = msvblMatObsidian
	msvblDefaultWidth    = 0.80
	msvblDefaultDepth    = 1.10
	msvblDefaultHeight   = 2.10
	msvblDefaultBlades   = 12
	msvblDefaultOpen     = false
	msvblDefaultLit      = true
	msvblDefaultSeed     = int64(1)

	msvblMinBlades = 4
	msvblMaxBlades = 24
	msvblEps       = 1e-12
)

type msvblOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Blades   int
	Open     bool
	Lit      bool
	Seed     int64
}

type msvblReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Blades      int        `json:"blades"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msvblResult struct {
	clikit.Result
	msvblReport
}

// msvblOnly are the flags that only the -style values of gen mesh serverrack read that build the data center blade cabinet, liquid-cooled AI supercomputer cabinet and retro tape-drive mainframe kiln gen mesh serverblade made, before it was merged into serverrack, under that builder's own style names, which msvblValidStyle accepts.
var msvblOnly = []string{"material", "lit"}

// msvblOpenAngle is the -door-open-angle angle in degrees at which those presets draw their front door swung open; they draw it only closed or at this angle.
const msvblOpenAngle = 108.0

// msvblFlags are those styles' own flags.
type msvblFlags struct {
	material string
	lit      bool
}

func (f *msvblFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", msvblDefaultMaterial, "with -style enterprise, liquid or mainframe, surface `material` preset: obsidian, titanium, cleanroom, or retro")
	fs.BoolVar(&f.lit, "lit", msvblDefaultLit, "with -style enterprise, liquid or mainframe, include emissive status and activity LED arrays")
}

// msvblArgs are the server rack flags those presets read besides their own.
type msvblArgs struct {
	preset               string
	width, depth, height float64
	units                int
	doorOpen             float64
	seed                 int64
	out                  string
	asJSON               bool
	flags                msvblFlags
}

func msvblPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// msvblRun builds -style enterprise, liquid or mainframe with those builds' own defaults for every flag left unset: 0.80 m wide, 1.10 m deep, 2.10 m high, 12 blade slots, door closed and seed 1.
func msvblRun(a *clikit.IO, set map[string]bool, v msvblArgs) error {
	for _, name := range []string{"cables", "segments", "chassis-color", "metal-color", "glass-color", "led-a-color", "led-b-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	style := v.preset
	material := strings.ToLower(strings.TrimSpace(v.flags.material))
	if !msvblValidMaterial(material) {
		return clikit.Usagef("-material must be obsidian, titanium, cleanroom, or retro, got %q", material)
	}
	width := msvblPick(set, "width", v.width, msvblDefaultWidth)
	depth := msvblPick(set, "depth", v.depth, msvblDefaultDepth)
	height := msvblPick(set, "height", v.height, msvblDefaultHeight)
	blades := msvblPick(set, "units", v.units, msvblDefaultBlades)
	seed := msvblPick(set, "seed", v.seed, msvblDefaultSeed)

	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0 with -style %s, got %v", v.preset, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return clikit.Usagef("-depth must be finite and > 0 with -style %s, got %v", v.preset, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.preset, height)
	}
	if blades < msvblMinBlades || blades > msvblMaxBlades {
		return clikit.Usagef("-units must be in [%d, %d] with -style %s, got %d", msvblMinBlades, msvblMaxBlades, v.preset, blades)
	}
	openDoor := msvblDefaultOpen
	if set["door-open-angle"] {
		switch v.doorOpen {
		case 0:
			openDoor = false
		case msvblOpenAngle:
			openDoor = true
		default:
			return clikit.Usagef("-door-open-angle must be 0 or %v with -style %s, got %v", msvblOpenAngle, v.preset, v.doorOpen)
		}
	}

	opts := msvblOptions{
		Style:    style,
		Material: material,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Blades:   blades,
		Open:     openDoor,
		Lit:      v.flags.lit,
		Seed:     seed,
	}

	rep, err := msvblWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := msvblResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshserverrack"},
		msvblReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, blades=%d, open=%t, lit=%t, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Blades, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func msvblValidStyle(s string) bool {
	switch s {
	case msvblStyleEnterprise, msvblStyleLiquid, msvblStyleMainframe:
		return true
	default:
		return false
	}
}

func msvblValidMaterial(m string) bool {
	switch m {
	case msvblMatObsidian, msvblMatTitanium, msvblMatCleanroom, msvblMatRetro:
		return true
	default:
		return false
	}
}

// --- Deterministic PRNG ---

type msvblRNG struct {
	state uint64
}

func msvblNewRNG(seed int64) *msvblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &msvblRNG{state: s}
}

func (r *msvblRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msvblRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msvblRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *msvblRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// --- Math and Mesh Buffer ---

type msvblVec3 struct {
	x, y, z float64
}

func (v msvblVec3) add(o msvblVec3) msvblVec3 { return msvblVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msvblVec3) sub(o msvblVec3) msvblVec3 { return msvblVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msvblVec3) mul(s float64) msvblVec3   { return msvblVec3{v.x * s, v.y * s, v.z * s} }
func (v msvblVec3) dot(o msvblVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v msvblVec3) cross(o msvblVec3) msvblVec3 {
	return msvblVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v msvblVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v msvblVec3) norm() msvblVec3 {
	l := v.len()
	if l < msvblEps {
		return msvblVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v msvblVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type msvblMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *msvblMeshBuf) addVert(p, n msvblVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	nn := n.norm()
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, nn.to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *msvblMeshBuf) addTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *msvblMeshBuf) addQuad(p0, p1, p2, p3, n msvblVec3) {
	nn := n.norm()
	v0 := b.addVert(p0, nn, 0, 0)
	v1 := b.addVert(p1, nn, 1, 0)
	v2 := b.addVert(p2, nn, 1, 1)
	v3 := b.addVert(p3, nn, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *msvblMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= msvblEps || sy <= msvblEps || sz <= msvblEps {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(msvblVec3{x0, y0, z1}, msvblVec3{x1, y0, z1}, msvblVec3{x1, y1, z1}, msvblVec3{x0, y1, z1}, msvblVec3{0, 0, 1})
	// -Z back
	b.addQuad(msvblVec3{x1, y0, z0}, msvblVec3{x0, y0, z0}, msvblVec3{x0, y1, z0}, msvblVec3{x1, y1, z0}, msvblVec3{0, 0, -1})
	// +X right
	b.addQuad(msvblVec3{x1, y0, z1}, msvblVec3{x1, y0, z0}, msvblVec3{x1, y1, z0}, msvblVec3{x1, y1, z1}, msvblVec3{1, 0, 0})
	// -X left
	b.addQuad(msvblVec3{x0, y0, z0}, msvblVec3{x0, y0, z1}, msvblVec3{x0, y1, z1}, msvblVec3{x0, y1, z0}, msvblVec3{-1, 0, 0})
	// +Y top
	b.addQuad(msvblVec3{x0, y1, z1}, msvblVec3{x1, y1, z1}, msvblVec3{x1, y1, z0}, msvblVec3{x0, y1, z0}, msvblVec3{0, 1, 0})
	// -Y bottom
	b.addQuad(msvblVec3{x0, y0, z0}, msvblVec3{x1, y0, z0}, msvblVec3{x1, y0, z1}, msvblVec3{x0, y0, z1}, msvblVec3{0, -1, 0})
}

// addOrientedBox builds a box centered at c with right-handed orthonormal axes u, v, w and full sizes sx, sy, sz.
func (b *msvblMeshBuf) addOrientedBox(c, u, v, w msvblVec3, sx, sy, sz float64) {
	if sx <= msvblEps || sy <= msvblEps || sz <= msvblEps {
		return
	}
	uu := u.norm()
	vv := v.norm()
	ww := w.norm()
	hx, hy, hz := uu.mul(sx*0.5), vv.mul(sy*0.5), ww.mul(sz*0.5)

	pt := func(ax, ay, az float64) msvblVec3 {
		return c.add(hx.mul(ax)).add(hy.mul(ay)).add(hz.mul(az))
	}

	// +w face
	b.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), ww)
	// -w face
	b.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), ww.mul(-1))
	// +u face
	b.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), uu)
	// -u face
	b.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), uu.mul(-1))
	// +v face
	b.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), vv)
	// -v face
	b.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), vv.mul(-1))
}

// addCylinder creates a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (b *msvblMeshBuf) addCylinder(p0, p1 msvblVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	h := axis.len()
	if segs < 3 || h <= msvblEps || (r0 <= msvblEps && r1 <= msvblEps) {
		return
	}
	dir := axis.mul(1.0 / h)
	ref := msvblVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = msvblVec3{1, 0, 0}
	}
	u := dir.cross(ref).norm()
	v := dir.cross(u).norm()

	slope := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.mul(ca).add(v.mul(sa))
		nrm := radDir.add(dir.mul(slope)).norm()
		ring0[i] = b.addVert(p0.add(radDir.mul(r0)), nrm, t, 0)
		ring1[i] = b.addVert(p1.add(radDir.mul(r1)), nrm, t, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > msvblEps {
		n0 := dir.mul(-1)
		c0 := b.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(ca).add(v.mul(sa))
			capRing[i] = b.addVert(p0.add(radDir.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c0, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > msvblEps {
		n1 := dir
		c1 := b.addVert(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(ca).add(v.mul(sa))
			capRing[i] = b.addVert(p1.add(radDir.mul(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

// addTube sweeps a circular profile of radius r along pts using parallel transport frames.
func (b *msvblMeshBuf) addTube(pts []msvblVec3, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 || r <= msvblEps {
		return
	}
	tangents := make([]msvblVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == len(pts)-1:
			tangents[i] = pts[i].sub(pts[i-1]).norm()
		default:
			t := pts[i+1].sub(pts[i-1])
			if t.len() < msvblEps {
				t = pts[i].sub(pts[i-1])
			}
			tangents[i] = t.norm()
		}
	}

	ref := msvblVec3{0, 1, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.92 {
		ref = msvblVec3{1, 0, 0}
	}
	u := tangents[0].cross(ref).norm()
	v := tangents[0].cross(u).norm()

	rings := make([][]uint32, len(pts))
	for i, pt := range pts {
		if i > 0 {
			// Parallel transport u onto the plane perpendicular to tangents[i].
			proj := u.sub(tangents[i].mul(u.dot(tangents[i])))
			if proj.len() > msvblEps {
				u = proj.norm()
			}
			v = tangents[i].cross(u).norm()
		}
		tv := float64(i) / float64(len(pts)-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2.0 * math.Pi
			radDir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			ring[j] = b.addVert(pt.add(radDir.mul(r)), radDir, tu, tv)
		}
		rings[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < segs; j++ {
			b.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			b.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		// Start cap
		n0 := tangents[0].mul(-1)
		c0 := b.addVert(pts[0], n0, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			pA := b.positions[rings[0][j]]
			pB := b.positions[rings[0][j+1]]
			va := b.addVert(msvblVec3{float64(pA.X), float64(pA.Y), float64(pA.Z)}, n0, 0, 0)
			vb := b.addVert(msvblVec3{float64(pB.X), float64(pB.Y), float64(pB.Z)}, n0, 1, 0)
			b.addTri(c0, vb, va)
		}
		// End cap
		last := len(pts) - 1
		n1 := tangents[last]
		c1 := b.addVert(pts[last], n1, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			pA := b.positions[rings[last][j]]
			pB := b.positions[rings[last][j+1]]
			va := b.addVert(msvblVec3{float64(pA.X), float64(pA.Y), float64(pA.Z)}, n1, 0, 0)
			vb := b.addVert(msvblVec3{float64(pB.X), float64(pB.Y), float64(pB.Z)}, n1, 1, 0)
			b.addTri(c1, va, vb)
		}
	}
}

// addRing creates an annular ring (hollow cylinder) aligned along axis dir from p0 to p1.
func (b *msvblMeshBuf) addRing(p0, p1 msvblVec3, rIn, rOut float64, segs int) {
	axis := p1.sub(p0)
	h := axis.len()
	if segs < 3 || h <= msvblEps || rOut <= rIn+msvblEps {
		return
	}
	dir := axis.mul(1.0 / h)
	ref := msvblVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = msvblVec3{1, 0, 0}
	}
	u := dir.cross(ref).norm()
	v := dir.cross(u).norm()

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		out0[i] = b.addVert(p0.add(rad.mul(rOut)), rad, t, 0)
		out1[i] = b.addVert(p1.add(rad.mul(rOut)), rad, t, 1)
		in0[i] = b.addVert(p0.add(rad.mul(rIn)), rad.mul(-1), t, 0)
		in1[i] = b.addVert(p1.add(rad.mul(rIn)), rad.mul(-1), t, 1)
	}
	for i := 0; i < segs; i++ {
		// Outer wall
		b.addTri(out0[i], out0[i+1], out1[i+1])
		b.addTri(out0[i], out1[i+1], out1[i])
		// Inner wall
		b.addTri(in0[i], in1[i+1], in0[i+1])
		b.addTri(in0[i], in1[i], in1[i+1])
	}
	// End caps
	n0 := dir.mul(-1)
	n1 := dir
	for i := 0; i < segs; i++ {
		angA := float64(i) / float64(segs) * 2.0 * math.Pi
		angB := float64(i+1) / float64(segs) * 2.0 * math.Pi
		radA := u.mul(math.Cos(angA)).add(v.mul(math.Sin(angA)))
		radB := u.mul(math.Cos(angB)).add(v.mul(math.Sin(angB)))

		// p0 cap
		b.addQuad(
			p0.add(radA.mul(rIn)),
			p0.add(radB.mul(rIn)),
			p0.add(radB.mul(rOut)),
			p0.add(radA.mul(rOut)),
			n0,
		)
		// p1 cap
		b.addQuad(
			p1.add(radA.mul(rOut)),
			p1.add(radB.mul(rOut)),
			p1.add(radB.mul(rIn)),
			p1.add(radA.mul(rIn)),
			n1,
		)
	}
}

func (b *msvblMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

// --- Material Palettes ---

type msvblPalette struct {
	chassisRGB    [3]float64
	chassisMetal  float32
	chassisRough  float32
	railRGB       [3]float64
	bladeRGB      [3]float64
	bladeMetal    float32
	bladeRough    float32
	ventRGB       [3]float64
	glassRGBA     [4]float64
	copperRGB     [3]float64
	cableRGB      [3]float64
	accentRGB     [3]float64
	ledGreenRGB   [3]float64
	ledAmberRGB   [3]float64
	ledGreenEmiss [3]float64
	ledAmberEmiss [3]float64
}

func msvblGetPalette(style, matPreset string) msvblPalette {
	p := msvblPalette{
		chassisRGB:    [3]float64{0.10, 0.11, 0.13},
		chassisMetal:  0.72,
		chassisRough:  0.40,
		railRGB:       [3]float64{0.72, 0.74, 0.77},
		bladeRGB:      [3]float64{0.16, 0.18, 0.21},
		bladeMetal:    0.58,
		bladeRough:    0.36,
		ventRGB:       [3]float64{0.07, 0.08, 0.09},
		glassRGBA:     [4]float64{0.12, 0.18, 0.24, 0.34},
		copperRGB:     [3]float64{0.82, 0.48, 0.30},
		cableRGB:      [3]float64{0.12, 0.12, 0.13},
		accentRGB:     [3]float64{0.14, 0.44, 0.78},
		ledGreenRGB:   [3]float64{0.16, 0.96, 0.44},
		ledAmberRGB:   [3]float64{0.98, 0.62, 0.12},
		ledGreenEmiss: [3]float64{0.35, 2.20, 0.85},
		ledAmberEmiss: [3]float64{2.30, 1.15, 0.18},
	}

	switch matPreset {
	case msvblMatTitanium:
		p.chassisRGB = [3]float64{0.46, 0.49, 0.53}
		p.chassisMetal = 0.84
		p.chassisRough = 0.30
		p.railRGB = [3]float64{0.82, 0.84, 0.86}
		p.bladeRGB = [3]float64{0.24, 0.27, 0.31}
		p.ventRGB = [3]float64{0.16, 0.18, 0.20}
		p.accentRGB = [3]float64{0.18, 0.62, 0.76}
	case msvblMatCleanroom:
		p.chassisRGB = [3]float64{0.84, 0.86, 0.88}
		p.chassisMetal = 0.32
		p.chassisRough = 0.34
		p.railRGB = [3]float64{0.78, 0.80, 0.83}
		p.bladeRGB = [3]float64{0.32, 0.35, 0.40}
		p.ventRGB = [3]float64{0.24, 0.27, 0.30}
		p.glassRGBA = [4]float64{0.58, 0.74, 0.86, 0.28}
		p.accentRGB = [3]float64{0.12, 0.56, 0.88}
	case msvblMatRetro:
		p.chassisRGB = [3]float64{0.72, 0.68, 0.58}
		p.chassisMetal = 0.24
		p.chassisRough = 0.48
		p.railRGB = [3]float64{0.80, 0.78, 0.74}
		p.bladeRGB = [3]float64{0.22, 0.26, 0.32}
		p.bladeMetal = 0.35
		p.bladeRough = 0.44
		p.ventRGB = [3]float64{0.18, 0.20, 0.22}
		p.glassRGBA = [4]float64{0.78, 0.84, 0.86, 0.26}
		p.copperRGB = [3]float64{0.78, 0.64, 0.34}
		p.accentRGB = [3]float64{0.68, 0.18, 0.16}
	}

	// Style-specific nuance so each cabinet type has a distinct visual signature even under the same style.
	switch style {
	case msvblStyleLiquid:
		p.accentRGB = [3]float64{0.08, 0.66, 0.88}
		p.ledGreenRGB = [3]float64{0.12, 0.88, 0.96}
		p.ledGreenEmiss = [3]float64{0.25, 2.00, 2.40}
	case msvblStyleMainframe:
		if matPreset == msvblMatObsidian {
			p.chassisRGB = [3]float64{0.24, 0.28, 0.34}
			p.accentRGB = [3]float64{0.74, 0.24, 0.18}
		}
		p.ledAmberRGB = [3]float64{1.00, 0.54, 0.14}
		p.ledAmberEmiss = [3]float64{2.45, 1.05, 0.22}
	}

	return p
}

func msvblSRGBComp(c float64) float32 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func msvblSRGBToLinear(rgb [3]float64, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: msvblSRGBComp(rgb[0]),
		Y: msvblSRGBComp(rgb[1]),
		Z: msvblSRGBComp(rgb[2]),
		W: float32(a),
	}
}

func msvblCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

// --- Cabinet Builder ---

type msvblBufs struct {
	chassis  msvblMeshBuf
	rails    msvblMeshBuf
	blades   msvblMeshBuf
	vents    msvblMeshBuf
	glass    msvblMeshBuf
	copper   msvblMeshBuf
	cables   msvblMeshBuf
	accent   msvblMeshBuf
	ledGreen msvblMeshBuf
	ledAmber msvblMeshBuf
}

type msvblDoorFrame struct {
	hinge msvblVec3
	u     msvblVec3 // rightward along door width
	v     msvblVec3 // upward (+Y)
	w     msvblVec3 // outward normal (+Z when closed)
}

func msvblNewDoorFrame(hingeX, hingeZ, openAngleRad float64) msvblDoorFrame {
	ca, sa := math.Cos(openAngleRad), math.Sin(openAngleRad)
	return msvblDoorFrame{
		hinge: msvblVec3{hingeX, 0, hingeZ},
		u:     msvblVec3{ca, 0, sa},
		v:     msvblVec3{0, 1, 0},
		w:     msvblVec3{-sa, 0, ca},
	}
}

func (df msvblDoorFrame) point(lx, ly, lz float64) msvblVec3 {
	return df.hinge.add(df.u.mul(lx)).add(df.v.mul(ly)).add(df.w.mul(lz))
}

func (df msvblDoorFrame) addBox(buf *msvblMeshBuf, lx, ly, lz, sx, sy, sz float64) {
	buf.addOrientedBox(df.point(lx, ly, lz), df.u, df.v, df.w, sx, sy, sz)
}

func msvblBuild(opts msvblOptions) (*scenemodel.Built, msvblReport, error) {
	rng := msvblNewRNG(opts.Seed)
	var bs msvblBufs

	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Proportions derived from overall dimensions while keeping structural thicknesses sensible.
	footH := math.Min(0.055, H*0.03)
	plinthH := math.Min(0.075, H*0.04)
	baseTop := footH + plinthH

	fanUnitH := math.Min(0.11, H*0.06)
	cabTop := H - fanUnitH
	bodyH := cabTop - baseTop

	postW := math.Min(0.052, W*0.075)
	wallT := math.Min(0.022, W*0.032)

	// 1. Base feet, casters, and structural plinth (grounded at y=0).
	msvblAddBase(&bs, W, D, footH, plinthH, postW)

	// 2. Outer cabinet frame, side panels, internal 19-inch rails, and rear exhaust frame.
	msvblAddFrame(&bs, W, D, baseTop, cabTop, postW, wallT, opts.Style)

	// 3. Top cooling fan plenum and overhead cable chimney.
	msvblAddTopFanUnit(&bs, W, D, cabTop, fanUnitH, wallT, opts.Style, rng)

	// 4. Style-specific interior bays (blades, liquid-cooling manifolds, or mainframe tape drives & console).
	innerW := W - 2*(postW+0.012)
	innerZFront := D*0.5 - wallT - 0.025
	innerZBack := -D*0.5 + wallT + 0.085

	switch opts.Style {
	case msvblStyleEnterprise:
		msvblAddEnterpriseInterior(&bs, innerW, baseTop, cabTop, innerZFront, innerZBack, opts.Blades, opts.Lit, rng)
	case msvblStyleLiquid:
		msvblAddLiquidInterior(&bs, innerW, baseTop, cabTop, innerZFront, innerZBack, opts.Blades, opts.Lit, rng)
	case msvblStyleMainframe:
		msvblAddMainframeInterior(&bs, W, D, innerW, baseTop, cabTop, innerZFront, innerZBack, opts.Blades, opts.Lit, rng)
	}

	// 5. Rear power distribution unit (PDU) and swept cable harness bundles.
	msvblAddRearHarness(&bs, W, D, baseTop, cabTop, postW, wallT, opts.Blades, rng)

	// 6. Front perforated mesh / tinted glass door (closed or swung open).
	msvblAddFrontDoor(&bs, W, D, baseTop, cabTop, postW, wallT, opts.Style, opts.Open, opts.Lit)

	// Assemble scenemodel parts and compute bounds.
	pal := msvblGetPalette(opts.Style, opts.Material)

	type matCandidate struct {
		buf *msvblMeshBuf
		mat scenemodel.Material
	}
	candidates := []matCandidate{
		{
			buf: &bs.chassis,
			mat: scenemodel.Material{
				Name:      "server_chassis_frame",
				BaseColor: msvblSRGBToLinear(pal.chassisRGB, 1.0),
				Metallic:  pal.chassisMetal,
				Roughness: pal.chassisRough,
			},
		},
		{
			buf: &bs.rails,
			mat: scenemodel.Material{
				Name:      "server_rack_rails",
				BaseColor: msvblSRGBToLinear(pal.railRGB, 1.0),
				Metallic:  0.86,
				Roughness: 0.26,
			},
		},
		{
			buf: &bs.blades,
			mat: scenemodel.Material{
				Name:      "server_blade_faceplate",
				BaseColor: msvblSRGBToLinear(pal.bladeRGB, 1.0),
				Metallic:  pal.bladeMetal,
				Roughness: pal.bladeRough,
			},
		},
		{
			buf: &bs.vents,
			mat: scenemodel.Material{
				Name:      "server_vent_mesh",
				BaseColor: msvblSRGBToLinear(pal.ventRGB, 1.0),
				Metallic:  0.70,
				Roughness: 0.45,
			},
		},
		{
			buf: &bs.glass,
			mat: scenemodel.Material{
				Name:        "server_glass_door",
				BaseColor:   msvblSRGBToLinear([3]float64{pal.glassRGBA[0], pal.glassRGBA[1], pal.glassRGBA[2]}, pal.glassRGBA[3]),
				Metallic:    0.05,
				Roughness:   0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			buf: &bs.copper,
			mat: scenemodel.Material{
				Name:      "server_coolant_copper",
				BaseColor: msvblSRGBToLinear(pal.copperRGB, 1.0),
				Metallic:  0.90,
				Roughness: 0.22,
			},
		},
		{
			buf: &bs.cables,
			mat: scenemodel.Material{
				Name:      "server_cable_harness",
				BaseColor: msvblSRGBToLinear(pal.cableRGB, 1.0),
				Metallic:  0.06,
				Roughness: 0.72,
			},
		},
		{
			buf: &bs.accent,
			mat: scenemodel.Material{
				Name:      "server_accent_trim",
				BaseColor: msvblSRGBToLinear(pal.accentRGB, 1.0),
				Metallic:  0.42,
				Roughness: 0.34,
			},
		},
	}

	if opts.Lit {
		candidates = append(candidates,
			matCandidate{
				buf: &bs.ledGreen,
				mat: scenemodel.Material{
					Name:      "server_led_green",
					BaseColor: msvblSRGBToLinear(pal.ledGreenRGB, 1.0),
					Metallic:  0.0,
					Roughness: 0.16,
					Emissive: math3d.Vec3{
						X: float32(pal.ledGreenEmiss[0]),
						Y: float32(pal.ledGreenEmiss[1]),
						Z: float32(pal.ledGreenEmiss[2]),
					},
				},
			},
			matCandidate{
				buf: &bs.ledAmber,
				mat: scenemodel.Material{
					Name:      "server_led_amber",
					BaseColor: msvblSRGBToLinear(pal.ledAmberRGB, 1.0),
					Metallic:  0.0,
					Roughness: 0.16,
					Emissive: math3d.Vec3{
						X: float32(pal.ledAmberEmiss[0]),
						Y: float32(pal.ledAmberEmiss[1]),
						Z: float32(pal.ledAmberEmiss[2]),
					},
				},
			},
		)
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0
	hasEmissive := false

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		if c.mat.Emissive.X > 0 || c.mat.Emissive.Y > 0 || c.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = msvblCleanZero(bMin[axis])
		bMax[axis] = msvblCleanZero(bMax[axis])
	}

	// Ensure bodyH was positive (sanity guard against degenerate builds).
	if bodyH <= 0 || len(parts) == 0 {
		return nil, msvblReport{}, fmt.Errorf("gen mesh serverblade: failed to construct geometry")
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("serverblade_" + opts.Style)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: node.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := msvblReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       msvblCleanZero(opts.Width),
		Depth:       msvblCleanZero(opts.Depth),
		Height:      msvblCleanZero(opts.Height),
		Blades:      opts.Blades,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// --- 1. Base Plinth & Leveling Feet ---

func msvblAddBase(bs *msvblBufs, W, D, footH, plinthH, postW float64) {
	padH := footH * 0.42
	padR := math.Min(0.036, W*0.048)
	spindleR := padR * 0.42

	fx := W*0.5 - postW*0.95
	fz := D*0.5 - postW*0.95

	corners := [4][2]float64{
		{-fx, fz}, {fx, fz},
		{-fx, -fz}, {fx, -fz},
	}
	for _, c := range corners {
		// Rubber vibration pad grounded at y=0.
		bs.cables.addCylinder(msvblVec3{c[0], 0, c[1]}, msvblVec3{c[0], padH, c[1]}, padR, padR*0.92, 12, true, true)
		// Threaded steel leveling spindle.
		bs.rails.addCylinder(msvblVec3{c[0], padH, c[1]}, msvblVec3{c[0], footH, c[1]}, spindleR, spindleR, 10, false, true)
	}

	// Main steel plinth deck.
	bs.chassis.addBox(0, footH+plinthH*0.5, 0, W*0.99, plinthH, D*0.99)
	// Front toe-kick ventilation grille.
	bs.vents.addBox(0, footH+plinthH*0.48, D*0.498, W*0.76, plinthH*0.55, 0.012)
	// Anti-tip front stabilizer lip.
	bs.rails.addBox(0, footH+plinthH*0.16, D*0.502, W*0.84, plinthH*0.20, 0.016)
}

// --- 2. Outer Cabinet Frame, Side Panels & Internal Rails ---

func msvblAddFrame(bs *msvblBufs, W, D, baseTop, cabTop, postW, wallT float64, style string) {
	bodyH := cabTop - baseTop
	midY := baseTop + bodyH*0.5

	// 4 vertical structural corner posts.
	px := W*0.5 - postW*0.5
	pz := D*0.5 - postW*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chassis.addBox(sx*px, midY, sz*pz, postW, bodyH, postW)
		}
	}

	// Top and bottom perimeter header beams.
	beamH := math.Min(0.042, bodyH*0.03)
	bs.chassis.addBox(0, cabTop-beamH*0.5, pz, W-2*postW, beamH, postW)
	bs.chassis.addBox(0, cabTop-beamH*0.5, -pz, W-2*postW, beamH, postW)
	bs.chassis.addBox(-px, cabTop-beamH*0.5, 0, postW, beamH, D-2*postW)
	bs.chassis.addBox(px, cabTop-beamH*0.5, 0, postW, beamH, D-2*postW)

	// Solid roof deck plate beneath the fan unit.
	bs.chassis.addBox(0, cabTop-wallT*0.5, 0, W*0.98, wallT, D*0.98)

	// Left and right side cladding panels with stiffening ribs and recessed latches.
	sideH := bodyH - beamH
	sideD := D - 2*postW
	for _, sx := range []float64{-1, 1} {
		xPanel := sx * (W*0.5 - wallT*0.5)
		bs.chassis.addBox(xPanel, baseTop+sideH*0.5, 0, wallT, sideH, sideD)

		// Recessed side vent louver banks (upper and lower).
		ventH := sideH * 0.14
		ventD := sideD * 0.62
		bs.vents.addBox(sx*(W*0.5+0.002), baseTop+sideH*0.18, 0, 0.008, ventH, ventD)
		bs.vents.addBox(sx*(W*0.5+0.002), baseTop+sideH*0.84, 0, 0.008, ventH, ventD)

		// Vertical structural accent trim strip on side panels.
		bs.accent.addBox(sx*(W*0.5+0.003), midY, D*0.30, 0.006, sideH*0.88, 0.024)
		// Flush side latch handle.
		bs.rails.addBox(sx*(W*0.5+0.005), baseTop+sideH*0.62, 0, 0.008, 0.09, 0.032)
	}

	// Internal 19-inch mounting rails (front & rear vertical steel channels).
	railW := math.Min(0.024, W*0.032)
	railD := 0.018
	railX := W*0.5 - postW - railW*0.5
	railZFront := D*0.5 - postW - 0.025
	railZRear := -D*0.5 + postW + 0.075
	for _, sx := range []float64{-1, 1} {
		bs.rails.addBox(sx*railX, midY, railZFront, railW, bodyH-beamH, railD)
		bs.rails.addBox(sx*railX, midY, railZRear, railW, bodyH-beamH, railD)
		// Horizontal side tie-bars connecting front and rear rails at 3 heights.
		for _, frac := range []float64{0.20, 0.50, 0.80} {
			ty := baseTop + bodyH*frac
			bs.rails.addBox(sx*railX, ty, (railZFront+railZRear)*0.5, railW*0.6, 0.022, railZFront-railZRear)
		}
	}

	// Rear perforated exhaust panel with horizontal stiffeners.
	rearZ := -D*0.5 + wallT*0.5
	rearW := W - 2*postW
	rearH := bodyH - beamH
	// Perimeter rear frame stiles.
	bs.chassis.addBox(-rearW*0.5+0.025, baseTop+rearH*0.5, rearZ, 0.05, rearH, wallT)
	bs.chassis.addBox(rearW*0.5-0.025, baseTop+rearH*0.5, rearZ, 0.05, rearH, wallT)
	// Rear perforated vent mesh slats.
	slatCount := 18
	meshW := rearW - 0.10
	meshH := rearH - 0.08
	slatStep := meshH / float64(slatCount)
	for i := 0; i < slatCount; i++ {
		sy := baseTop + 0.04 + (float64(i)+0.5)*slatStep
		bs.vents.addBox(0, sy, rearZ, meshW, slatStep*0.58, wallT*0.55)
	}

	// Style-specific front header badge strip.
	if style == msvblStyleMainframe {
		bs.accent.addBox(0, cabTop-beamH*0.5, D*0.5+0.004, W*0.86, beamH*0.72, 0.010)
	} else {
		bs.accent.addBox(0, cabTop-beamH*0.5, D*0.5+0.003, W*0.42, beamH*0.36, 0.008)
	}
}

// --- 3. Top Fan Unit & Cable Chimney ---

func msvblAddTopFanUnit(bs *msvblBufs, W, D, cabTop, fanUnitH, wallT float64, style string, rng *msvblRNG) {
	// Outer top fan plenum shroud.
	plenumW := W * 0.90
	plenumD := D * 0.78
	plenumZ := D * 0.05
	bs.chassis.addBox(0, cabTop+fanUnitH*0.42, plenumZ, plenumW, fanUnitH*0.84, plenumD)
	// Top beveled cap rim.
	bs.vents.addBox(0, cabTop+fanUnitH*0.88, plenumZ, plenumW*0.94, fanUnitH*0.14, plenumD*0.94)

	// Recessed axial cooling fans (2 side-by-side or 2 front-to-back depending on aspect ratio).
	fanCount := 2
	if D > W*1.25 {
		fanCount = 3
	}
	fanR := math.Min(plenumW*0.36, plenumD/(float64(fanCount)*2.4))
	fanY0 := cabTop + fanUnitH*0.72
	fanY1 := cabTop + fanUnitH

	for i := 0; i < fanCount; i++ {
		t := (float64(i) + 0.5) / float64(fanCount)
		fz := plenumZ - plenumD*0.44 + t*(plenumD*0.88)
		// Outer shroud ring.
		bs.rails.addRing(msvblVec3{0, fanY0, fz}, msvblVec3{0, fanY1, fz}, fanR*0.86, fanR, 18)
		// Central motor hub.
		bs.blades.addCylinder(msvblVec3{0, fanY0, fz}, msvblVec3{0, fanY1 - 0.006, fz}, fanR*0.26, fanR*0.24, 12, true, true)

		// 6 pitched fan blades.
		baseAng := rng.rangeF(0, math.Pi/3.0)
		bladeLen := fanR * 0.58
		for b := 0; b < 6; b++ {
			ang := baseAng + float64(b)*math.Pi/3.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			u := msvblVec3{ca, 0, sa}
			// Pitched blade normal (30 deg tilt).
			tDir := msvblVec3{-sa, 0, ca}
			v := tDir.mul(math.Cos(0.52)).add(msvblVec3{0, math.Sin(0.52), 0}).norm()
			w := u.cross(v).norm()
			center := msvblVec3{ca * (fanR * 0.54), fanY0 + (fanY1-fanY0)*0.45, fz + sa*(fanR*0.54)}
			bs.vents.addOrientedBox(center, u, v, w, bladeLen, fanR*0.22, 0.005)
		}
	}

	// Rear overhead cable-entry chimney / busway grommet.
	chimneyZ := -D*0.5 + wallT + 0.09
	bs.chassis.addBox(0, cabTop+fanUnitH*0.36, chimneyZ, W*0.52, fanUnitH*0.72, 0.11)
	bs.cables.addBox(0, cabTop+fanUnitH*0.74, chimneyZ, W*0.44, 0.016, 0.08)

	// Liquid-cooled style adds an overhead coolant manifold return bridge on top.
	if style == msvblStyleLiquid {
		pipeR := math.Min(0.022, W*0.028)
		yPipe := cabTop + fanUnitH*0.65
		bs.copper.addCylinder(
			msvblVec3{-W * 0.36, yPipe, D * 0.34},
			msvblVec3{W * 0.36, yPipe, D * 0.34},
			pipeR, pipeR, 12, true, true,
		)
		bs.copper.addCylinder(
			msvblVec3{-W * 0.36, cabTop, D * 0.34},
			msvblVec3{-W * 0.36, yPipe, D * 0.34},
			pipeR, pipeR, 12, true, true,
		)
		bs.copper.addCylinder(
			msvblVec3{W * 0.36, cabTop, D * 0.34},
			msvblVec3{W * 0.36, yPipe, D * 0.34},
			pipeR, pipeR, 12, true, true,
		)
	}
}

// --- 4A. Enterprise 42U Blade Server Rack Interior ---

func msvblAddEnterpriseInterior(bs *msvblBufs, innerW, baseTop, cabTop, zFront, zBack float64, blades int, lit bool, rng *msvblRNG) {
	bodyH := cabTop - baseTop
	usableBot := baseTop + 0.04
	usableTop := cabTop - 0.05
	usableH := usableTop - usableBot
	bayD := math.Max(0.20, zFront-zBack)
	bayMidZ := (zFront + zBack) * 0.5

	// Bottom 2U UPS / redundant power supply unit.
	upsH := math.Min(0.14, usableH*0.10)
	upsY := usableBot + upsH*0.5
	bs.blades.addBox(0, upsY, bayMidZ, innerW, upsH*0.92, bayD)
	bs.vents.addBox(-innerW*0.18, upsY, zFront+0.005, innerW*0.52, upsH*0.64, 0.010)
	bs.rails.addBox(innerW*0.28, upsY, zFront+0.006, innerW*0.22, upsH*0.56, 0.012)
	if lit {
		bs.ledGreen.addBox(innerW*0.24, upsY+upsH*0.14, zFront+0.013, 0.014, 0.008, 0.005)
		bs.ledGreen.addBox(innerW*0.27, upsY+upsH*0.14, zFront+0.013, 0.014, 0.008, 0.005)
	}

	// Top 2U Top-of-Rack (ToR) network switch + patch panel.
	torH := math.Min(0.11, usableH*0.08)
	torY := usableTop - torH*0.5
	bs.blades.addBox(0, torY, bayMidZ, innerW, torH*0.90, bayD*0.85)
	// Row of SFP+ / RJ45 port blocks.
	portCols := 12
	portSpan := innerW * 0.72
	for c := 0; c < portCols; c++ {
		px := -portSpan*0.5 + (float64(c)+0.5)*(portSpan/float64(portCols))
		bs.vents.addBox(px, torY, zFront+0.004, portSpan/float64(portCols)*0.70, torH*0.42, 0.008)
		if lit && rng.float64() > 0.25 {
			if rng.float64() > 0.35 {
				bs.ledGreen.addBox(px, torY+torH*0.28, zFront+0.009, 0.007, 0.005, 0.004)
			} else {
				bs.ledAmber.addBox(px, torY+torH*0.28, zFront+0.009, 0.007, 0.005, 0.004)
			}
		}
	}
	// Horizontal cable management bar below switch.
	bs.rails.addBox(0, torY-torH*0.52, zFront+0.016, innerW*0.92, 0.012, 0.022)

	// Main blade server stack between UPS and ToR switch.
	stackBot := usableBot + upsH + 0.018
	stackTop := usableTop - torH - 0.024
	stackH := math.Max(0.20, stackTop-stackBot)
	slotH := stackH / float64(blades)

	caddyCols := 4
	if innerW > 0.75 {
		caddyCols = 6
	}

	for i := 0; i < blades; i++ {
		sy := stackBot + (float64(i)+0.5)*slotH
		bh := slotH * 0.86

		// Blade chassis body.
		bs.blades.addBox(0, sy, bayMidZ, innerW, bh, bayD)

		// Left and right cam ejector handles.
		handleW := math.Min(0.026, innerW*0.045)
		bs.rails.addBox(-innerW*0.5+handleW*0.6, sy, zFront+0.012, handleW, bh*0.78, 0.018)
		bs.rails.addBox(innerW*0.5-handleW*0.6, sy, zFront+0.012, handleW, bh*0.78, 0.018)

		// Front hot-swap drive caddies with vent slits and pull latches.
		caddySpan := innerW - 2*handleW - 0.07
		caddyW := caddySpan / float64(caddyCols)
		for c := 0; c < caddyCols; c++ {
			cx := -caddySpan*0.5 + (float64(c)+0.5)*caddyW - 0.015
			bs.vents.addBox(cx, sy, zFront+0.005, caddyW*0.86, bh*0.66, 0.008)
			bs.accent.addBox(cx+caddyW*0.30, sy, zFront+0.010, caddyW*0.14, bh*0.52, 0.006)
		}

		// Right-hand status bezel and emissive activity LEDs.
		ledX := innerW*0.5 - handleW - 0.032
		if lit {
			// Power/health LED (almost always green).
			bs.ledGreen.addBox(ledX, sy+bh*0.18, zFront+0.010, 0.008, math.Min(0.008, bh*0.22), 0.005)
			// Drive/network activity LEDs (deterministic per blade).
			if rng.float64() > 0.22 {
				bs.ledAmber.addBox(ledX, sy-bh*0.16, zFront+0.010, 0.008, math.Min(0.008, bh*0.22), 0.005)
			}
			if rng.float64() > 0.45 {
				bs.ledGreen.addBox(ledX-0.014, sy+bh*0.18, zFront+0.010, 0.008, math.Min(0.008, bh*0.22), 0.005)
			}
		}
	}

	_ = bodyH
}

// --- 4B. Liquid-Cooled AI GPU Supercomputer Cluster Interior ---

func msvblAddLiquidInterior(bs *msvblBufs, innerW, baseTop, cabTop, zFront, zBack float64, blades int, lit bool, rng *msvblRNG) {
	usableBot := baseTop + 0.04
	usableTop := cabTop - 0.05
	usableH := usableTop - usableBot
	bayD := math.Max(0.20, zFront-zBack)
	bayMidZ := (zFront + zBack) * 0.5

	// Bottom Coolant Distribution Unit (CDU) heat-exchanger & dual pump block.
	cduH := math.Min(0.26, usableH*0.16)
	cduY := usableBot + cduH*0.5
	bs.blades.addBox(0, cduY, bayMidZ, innerW, cduH*0.92, bayD)
	bs.vents.addBox(0, cduY, zFront+0.005, innerW*0.54, cduH*0.62, 0.010)
	// Twin cylindrical coolant pump housings on left and right of CDU face.
	pumpR := math.Min(cduH*0.28, innerW*0.09)
	for _, sx := range []float64{-1, 1} {
		px := sx * (innerW * 0.35)
		bs.copper.addCylinder(
			msvblVec3{px, cduY, zFront - 0.02},
			msvblVec3{px, cduY, zFront + 0.032},
			pumpR, pumpR*0.92, 14, true, true,
		)
	}
	if lit {
		// Coolant flow telemetry light bar on CDU.
		bs.ledGreen.addBox(0, cduY+cduH*0.36, zFront+0.012, innerW*0.36, 0.010, 0.006)
	}

	// Twin vertical copper coolant manifold risers (supply left, return right).
	pipeR := math.Min(0.022, innerW*0.034)
	pipeX := innerW*0.5 - pipeR*1.6
	pipeZ := zFront + 0.012
	for _, sx := range []float64{-1, 1} {
		x := sx * pipeX
		bs.copper.addCylinder(
			msvblVec3{x, usableBot + cduH*0.5, pipeZ},
			msvblVec3{x, usableTop, pipeZ},
			pipeR, pipeR, 14, true, true,
		)
		// Thermal insulation / mounting clamp collars along riser.
		for k := 0; k < 5; k++ {
			cy := usableBot + cduH + float64(k+1)*(usableH-cduH)/6.0
			bs.accent.addCylinder(
				msvblVec3{x, cy - 0.012, pipeZ},
				msvblVec3{x, cy + 0.012, pipeZ},
				pipeR*1.28, pipeR*1.28, 12, true, true,
			)
		}
	}

	// High-density GPU compute sleds between the coolant risers.
	stackBot := usableBot + cduH + 0.025
	stackTop := usableTop - 0.03
	stackH := math.Max(0.20, stackTop-stackBot)
	slotH := stackH / float64(blades)
	sledW := innerW - pipeR*6.8

	for i := 0; i < blades; i++ {
		sy := stackBot + (float64(i)+0.5)*slotH
		bh := slotH * 0.84

		// GPU compute sled housing.
		bs.blades.addBox(0, sy, bayMidZ, sledW, bh, bayD)
		// Exposed copper cold-plate heat-exchanger fins across front bezel.
		finCount := 6
		finSpan := sledW * 0.62
		for f := 0; f < finCount; f++ {
			fx := -finSpan*0.5 + (float64(f)+0.5)*(finSpan/float64(finCount))
			bs.copper.addBox(fx, sy, zFront+0.005, finSpan/float64(finCount)*0.42, bh*0.64, 0.009)
		}
		// Quick-disconnect (QD) horizontal branch couplings tapping into left & right risers.
		qdR := math.Min(pipeR*0.52, bh*0.24)
		for _, sx := range []float64{-1, 1} {
			bs.copper.addCylinder(
				msvblVec3{sx * (sledW * 0.48), sy, pipeZ},
				msvblVec3{sx * pipeX, sy, pipeZ},
				qdR, qdR, 10, true, true,
			)
			// Anodized QD locking sleeve.
			bs.accent.addCylinder(
				msvblVec3{sx * (sledW*0.5 + 0.008), sy, pipeZ},
				msvblVec3{sx * (sledW*0.5 + 0.026), sy, pipeZ},
				qdR*1.32, qdR*1.32, 10, true, true,
			)
		}

		// Center accent handle bar & telemetry LEDs.
		bs.rails.addBox(0, sy, zFront+0.011, sledW*0.18, bh*0.28, 0.010)
		if lit {
			bs.ledGreen.addBox(-sledW*0.38, sy, zFront+0.010, 0.010, math.Min(0.010, bh*0.26), 0.005)
			if rng.float64() > 0.30 {
				bs.ledAmber.addBox(sledW*0.38, sy, zFront+0.010, 0.010, math.Min(0.010, bh*0.26), 0.005)
			}
		}
	}
}

// --- 4C. Retro Mainframe Tape-Drive Cabinet Interior ---

func msvblAddMainframeInterior(bs *msvblBufs, W, D, innerW, baseTop, cabTop, zFront, zBack float64, blades int, lit bool, rng *msvblRNG) {
	usableBot := baseTop + 0.04
	usableTop := cabTop - 0.05
	usableH := usableTop - usableBot
	bayD := math.Max(0.20, zFront-zBack)
	bayMidZ := (zFront + zBack) * 0.5

	// Divide cabinet into 3 classic mainframe zones:
	// - Lower 42%: modular logic-card / core-memory blade drawers
	// - Middle 14%: tilted operator switch & lamp console
	// - Upper 44%: twin magnetic tape reels + vacuum columns + read/write head
	lowerTop := usableBot + usableH*0.42
	consoleTop := usableBot + usableH*0.56

	// 1. Lower logic-card / core-memory blade bay.
	lowerH := lowerTop - usableBot
	slotH := lowerH / float64(blades)
	for i := 0; i < blades; i++ {
		sy := usableBot + (float64(i)+0.5)*slotH
		bh := slotH * 0.84
		bs.blades.addBox(0, sy, bayMidZ, innerW, bh, bayD)
		// Vintage chrome horizontal pull bar across each logic drawer.
		bs.rails.addBox(0, sy, zFront+0.012, innerW*0.76, math.Min(0.010, bh*0.28), 0.014)
		bs.vents.addBox(-innerW*0.38, sy, zFront+0.004, innerW*0.14, bh*0.58, 0.006)
		if lit && rng.float64() > 0.35 {
			if rng.float64() > 0.45 {
				bs.ledAmber.addBox(innerW*0.41, sy, zFront+0.009, 0.009, math.Min(0.009, bh*0.30), 0.005)
			} else {
				bs.ledGreen.addBox(innerW*0.41, sy, zFront+0.009, 0.009, math.Min(0.009, bh*0.30), 0.005)
			}
		}
	}

	// 2. Middle tilted operator control console.
	consoleH := consoleTop - lowerTop
	consoleMidY := lowerTop + consoleH*0.5
	bs.chassis.addBox(0, consoleMidY, bayMidZ, innerW, consoleH*0.92, bayD)

	// Angled switch/lamp fascia desk protruding slightly at front.
	tilt := 0.38 // radians backward tilt
	u := msvblVec3{1, 0, 0}
	v := msvblVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	w := msvblVec3{0, math.Sin(tilt), math.Cos(tilt)}
	deskCenter := msvblVec3{0, consoleMidY, zFront + 0.012}
	bs.blades.addOrientedBox(deskCenter, u, v, w, innerW*0.96, consoleH*0.86, 0.024)

	// Rows of tactile rocker switches and vintage indicator lamps on the console.
	switchCols := 10
	switchSpan := innerW * 0.80
	for c := 0; c < switchCols; c++ {
		sx := -switchSpan*0.5 + (float64(c)+0.5)*(switchSpan/float64(switchCols))
		// Lower row: rocker switches.
		swPos := deskCenter.add(u.mul(sx)).add(v.mul(-consoleH * 0.22)).add(w.mul(0.017))
		if c%3 == 0 {
			bs.accent.addOrientedBox(swPos, u, v, w, 0.018, 0.022, 0.014)
		} else {
			bs.rails.addOrientedBox(swPos, u, v, w, 0.018, 0.022, 0.014)
		}
		// Upper row: indicator lamp matrix.
		if lit {
			lampPos := deskCenter.add(u.mul(sx)).add(v.mul(consoleH * 0.20)).add(w.mul(0.015))
			if rng.float64() > 0.35 {
				bs.ledAmber.addOrientedBox(lampPos, u, v, w, 0.014, 0.014, 0.008)
			} else {
				bs.ledGreen.addOrientedBox(lampPos, u, v, w, 0.014, 0.014, 0.008)
			}
		}
	}

	// 3. Upper twin magnetic tape-drive bay.
	tapeBot := consoleTop + 0.015
	tapeH := usableTop - tapeBot
	tapeMidY := tapeBot + tapeH*0.5
	// Recessed dark backing plate behind the tape reels.
	backPlateZ := zFront - 0.045
	bs.blades.addBox(0, tapeMidY, (backPlateZ+zBack)*0.5, innerW, tapeH, math.Max(0.10, backPlateZ-zBack))

	// Twin magnetic tape reels (left supply, right take-up).
	reelR := math.Min(innerW*0.21, tapeH*0.26)
	reelY := tapeBot + tapeH*0.64
	reelXOff := innerW * 0.24
	reelZ0 := backPlateZ + 0.006
	reelZ1 := backPlateZ + 0.036

	for idx, sx := range []float64{-1, 1} {
		rx := sx * reelXOff
		// Outer metallic/accent reel flange ring.
		bs.accent.addRing(msvblVec3{rx, reelY, reelZ1 - 0.006}, msvblVec3{rx, reelY, reelZ1}, reelR*0.76, reelR, 24)
		// Rear flange plate.
		bs.rails.addCylinder(msvblVec3{rx, reelY, reelZ0}, msvblVec3{rx, reelY, reelZ0 + 0.006}, reelR, reelR, 24, true, true)
		// Wound magnetic tape pack between flanges (different fill ratio per reel).
		packFrac := 0.82
		if idx == 1 {
			packFrac = 0.64
		}
		bs.cables.addCylinder(msvblVec3{rx, reelY, reelZ0 + 0.006}, msvblVec3{rx, reelY, reelZ1 - 0.006}, reelR*packFrac, reelR*packFrac, 22, true, true)
		// Central brushed aluminum / brass lock hub.
		bs.copper.addCylinder(msvblVec3{rx, reelY, reelZ0}, msvblVec3{rx, reelY, reelZ1 + 0.010}, reelR*0.26, reelR*0.22, 16, true, true)

		// 3 radial spokes on the front flange (rotated deterministically by seed).
		spokeBase := rng.rangeF(0, 2.0*math.Pi)
		for sp := 0; sp < 3; sp++ {
			ang := spokeBase + float64(sp)*2.0*math.Pi/3.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			su := msvblVec3{ca, sa, 0}
			sv := msvblVec3{-sa, ca, 0}
			sw := msvblVec3{0, 0, 1}
			sc := msvblVec3{rx + ca*(reelR*0.50), reelY + sa*(reelR*0.50), reelZ1 - 0.003}
			bs.accent.addOrientedBox(sc, su, sv, sw, reelR*0.56, reelR*0.14, 0.006)
		}
	}

	// Central read/write magnetic head assembly and guide rollers below the reels.
	headY := tapeBot + tapeH*0.28
	bs.rails.addBox(0, headY, backPlateZ+0.022, innerW*0.22, tapeH*0.16, 0.032)
	bs.copper.addBox(0, headY, backPlateZ+0.040, innerW*0.12, tapeH*0.09, 0.010)

	// Guide rollers & vertical vacuum column channels.
	rollerR := math.Min(0.018, reelR*0.14)
	for _, sx := range []float64{-1, 1} {
		// Stainless guide roller.
		bs.rails.addCylinder(
			msvblVec3{sx * (innerW * 0.16), headY + tapeH*0.05, backPlateZ + 0.004},
			msvblVec3{sx * (innerW * 0.16), headY + tapeH*0.05, backPlateZ + 0.036},
			rollerR, rollerR, 12, true, true,
		)
		// Vertical vacuum column buffer slot.
		bs.vents.addBox(sx*(innerW*0.34), tapeBot+tapeH*0.22, backPlateZ+0.010, innerW*0.12, tapeH*0.34, 0.018)
	}

	// Magnetic tape ribbon path threading from left reel -> left roller -> head -> right roller -> right reel.
	tapeZ := backPlateZ + 0.022
	tapePts := []msvblVec3{
		{-reelXOff - reelR*0.55, reelY - reelR*0.50, tapeZ},
		{-innerW * 0.16, headY + tapeH*0.05, tapeZ},
		{0, headY - tapeH*0.04, tapeZ + 0.008},
		{innerW * 0.16, headY + tapeH*0.05, tapeZ},
		{reelXOff + reelR*0.42, reelY - reelR*0.42, tapeZ},
	}
	bs.cables.addTube(tapePts, 0.0045, 6, true)

	_ = W
	_ = D
}

// --- 5. Rear Power Distribution Unit (PDU) & Swept Cable Harness ---

func msvblAddRearHarness(bs *msvblBufs, W, D, baseTop, cabTop, postW, wallT float64, blades int, rng *msvblRNG) {
	bodyH := cabTop - baseTop
	midY := baseTop + bodyH*0.5
	pduX := W*0.5 - postW - 0.042
	pduZ := -D*0.5 + wallT + 0.048

	// Vertical Zero-U PDU power strip on rear-right.
	bs.blades.addBox(pduX, midY, pduZ, 0.042, bodyH*0.86, 0.046)
	bs.accent.addBox(pduX, baseTop+bodyH*0.88, pduZ-0.024, 0.032, 0.045, 0.008)

	// Vertical cable management channel on rear-left.
	troughX := -W*0.5 + postW + 0.042
	bs.rails.addBox(troughX, midY, pduZ, 0.036, bodyH*0.86, 0.036)

	// Copper grounding busbar mounted along the rear-bottom rail.
	bs.copper.addBox(0, baseTop+0.035, pduZ-0.012, W*0.42, 0.018, 0.010)

	// Swept cable harness bundles routing from PDU/trough to blade bays and up to the top cable chimney.
	bundleCount := 4
	if blades >= 16 {
		bundleCount = 6
	}
	for i := 0; i < bundleCount; i++ {
		frac := (float64(i) + 0.5) / float64(bundleCount)
		yTarget := baseTop + 0.12 + frac*(bodyH-0.24)
		sag := rng.rangeF(0.025, 0.065)
		zBow := rng.rangeF(-0.015, 0.015)

		// Power cable from PDU to center-rear blade backplane.
		pwrPts := []msvblVec3{
			{pduX - 0.018, yTarget + 0.04, pduZ},
			{pduX * 0.55, yTarget - sag, pduZ + 0.032 + zBow},
			{0.05, yTarget - sag*0.45, pduZ + 0.058},
			{-0.04, yTarget, pduZ + 0.062},
		}
		bs.cables.addTube(pwrPts, 0.0085, 7, true)

		// Fiber/data trunk from left cable trough up toward the top cable chimney.
		fibPts := []msvblVec3{
			{troughX + 0.016, yTarget, pduZ},
			{troughX * 0.60, yTarget + 0.03 - sag*0.5, pduZ + 0.028 - zBow},
			{-W * 0.12, math.Min(cabTop-0.03, yTarget+0.18), pduZ + 0.022},
			{-W * 0.08, cabTop - 0.02, pduZ + 0.010},
		}
		bs.cables.addTube(fibPts, 0.0065, 7, true)
	}
}

// --- 6. Hinged Front Perforated Mesh / Glass Door ---

func msvblAddFrontDoor(bs *msvblBufs, W, D, baseTop, cabTop, postW, wallT float64, style string, openDoor, lit bool) {
	bodyH := cabTop - baseTop
	doorW := W - postW*0.6
	doorH := bodyH - 0.03
	doorBot := baseTop + 0.015
	doorMidY := doorBot + doorH*0.5
	doorT := math.Min(0.024, wallT*1.15)

	hingeX := -doorW * 0.5
	hingeZ := D*0.5 + doorT*0.5

	// 3 cylindrical knuckle hinges along the left front post.
	for _, frac := range []float64{0.14, 0.50, 0.86} {
		hy := doorBot + doorH*frac
		bs.rails.addCylinder(
			msvblVec3{hingeX, hy - 0.022, hingeZ},
			msvblVec3{hingeX, hy + 0.022, hingeZ},
			0.010, 0.010, 10, true, true,
		)
	}

	openAngle := 0.0
	if openDoor {
		// Swing door 108 degrees outward around left hinge.
		openAngle = 108.0 * math.Pi / 180.0
	}
	df := msvblNewDoorFrame(hingeX, hingeZ, openAngle)

	stileW := math.Min(0.055, doorW*0.09)
	railH := math.Min(0.055, doorH*0.04)

	// Outer perimeter door frame (left stile, right stile, top rail, bottom rail).
	df.addBox(&bs.chassis, stileW*0.5, doorMidY, 0, stileW, doorH, doorT)
	df.addBox(&bs.chassis, doorW-stileW*0.5, doorMidY, 0, stileW, doorH, doorT)
	df.addBox(&bs.chassis, doorW*0.5, doorBot+doorH-railH*0.5, 0, doorW-2*stileW, railH, doorT)
	df.addBox(&bs.chassis, doorW*0.5, doorBot+railH*0.5, 0, doorW-2*stileW, railH, doorT)

	// Right-side brushed steel swing-handle latch.
	handleX := doorW - stileW*0.48
	handleY := doorBot + doorH*0.50
	df.addBox(&bs.rails, handleX, handleY, doorT*0.72, stileW*0.42, 0.14, 0.016)
	df.addBox(&bs.rails, handleX, handleY+0.055, doorT*0.45, stileW*0.36, 0.018, 0.014)
	df.addBox(&bs.rails, handleX, handleY-0.055, doorT*0.45, stileW*0.36, 0.018, 0.014)

	innerDoorW := doorW - 2*stileW
	innerDoorH := doorH - 2*railH

	switch style {
	case msvblStyleEnterprise:
		// Perforated mesh slats flanking a narrow center tinted glass strip.
		glassW := innerDoorW * 0.24
		meshSideW := (innerDoorW - glassW) * 0.5
		df.addBox(&bs.glass, doorW*0.5, doorMidY, 0, glassW, innerDoorH, doorT*0.26)
		// Thin divider mullions around center glass strip.
		df.addBox(&bs.chassis, doorW*0.5-glassW*0.5, doorMidY, 0, 0.012, innerDoorH, doorT*0.85)
		df.addBox(&bs.chassis, doorW*0.5+glassW*0.5, doorMidY, 0, 0.012, innerDoorH, doorT*0.85)

		slats := 20
		step := innerDoorH / float64(slats)
		for i := 0; i < slats; i++ {
			sy := doorBot + railH + (float64(i)+0.5)*step
			df.addBox(&bs.vents, stileW+meshSideW*0.5, sy, 0, meshSideW*0.92, step*0.56, doorT*0.48)
			df.addBox(&bs.vents, doorW-stileW-meshSideW*0.5, sy, 0, meshSideW*0.92, step*0.56, doorT*0.48)
		}

	case msvblStyleLiquid:
		// Full-height framed tinted glass window with side intake louver strips and vertical status light bar.
		sideMeshW := innerDoorW * 0.14
		glassW := innerDoorW - 2*sideMeshW
		df.addBox(&bs.glass, doorW*0.5, doorMidY, 0, glassW, innerDoorH, doorT*0.28)
		df.addBox(&bs.vents, stileW+sideMeshW*0.5, doorMidY, 0, sideMeshW*0.88, innerDoorH, doorT*0.45)
		df.addBox(&bs.vents, doorW-stileW-sideMeshW*0.5, doorMidY, 0, sideMeshW*0.88, innerDoorH, doorT*0.45)
		// Vertical cyan coolant status accent bar along left mullion.
		df.addBox(&bs.accent, stileW+sideMeshW, doorMidY, doorT*0.35, 0.012, innerDoorH*0.94, 0.010)
		if lit {
			df.addBox(&bs.ledGreen, stileW+sideMeshW, doorMidY, doorT*0.55, 0.006, innerDoorH*0.62, 0.005)
		}

	case msvblStyleMainframe:
		// Upper transparent tape-drive viewing window + horizontal crossbar + lower slatted panel.
		splitY := doorBot + railH + innerDoorH*0.56
		upperH := (doorBot + doorH - railH) - splitY
		lowerH := splitY - (doorBot + railH)

		// Horizontal divider crossbar.
		df.addBox(&bs.chassis, doorW*0.5, splitY, 0, innerDoorW, 0.028, doorT)
		// Upper clear/tinted glass window showcasing the twin magnetic tape reels.
		df.addBox(&bs.glass, doorW*0.5, splitY+upperH*0.5, 0, innerDoorW, upperH-0.02, doorT*0.24)
		// Lower vintage louvered access panel.
		slats := 10
		step := (lowerH - 0.02) / float64(slats)
		for i := 0; i < slats; i++ {
			sy := doorBot + railH + 0.01 + (float64(i)+0.5)*step
			df.addBox(&bs.vents, doorW*0.5, sy, 0, innerDoorW*0.94, step*0.62, doorT*0.52)
		}
	}
}

// --- GLB Export ---

func msvblWriteGLB(outPath string, opts msvblOptions) (msvblReport, error) {
	built, rep, err := msvblBuild(opts)
	if err != nil {
		return msvblReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msvblReport{}, fmt.Errorf("gen mesh serverblade: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msvblReport{}, fmt.Errorf("gen mesh serverblade: mkdir: %w", err)
	}
	if err := msvblWriteFileAtomic(outPath, glbBytes); err != nil {
		return msvblReport{}, fmt.Errorf("gen mesh serverblade: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msvblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshserverblade-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
