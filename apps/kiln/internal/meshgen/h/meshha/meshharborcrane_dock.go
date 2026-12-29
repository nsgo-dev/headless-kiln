package meshha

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
	mdkcDefaultStyle   = "gantry"
	mdkcDefaultTrolley = 0.62
	mdkcDefaultHoist   = 0.45
	mdkcDefaultCargo   = true
	mdkcDefaultBeacons = true
	mdkcDefaultSeed    = int64(1)

	mdkcBeaconEmissive = float32(3.8)
	mdkcFloodEmissive  = float32(3.2)
)

type mdkcOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	BoomAngle float64
	Trolley   float64
	Hoist     float64
	Cargo     bool
	Beacons   bool
	Seed      int64
}

type mdkcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	BoomAngle   float64    `json:"boomAngle"`
	Trolley     float64    `json:"trolley"`
	Hoist       float64    `json:"hoist"`
	Cargo       bool       `json:"cargo"`
	Beacons     bool       `json:"beacons"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mdkcResult struct {
	clikit.Result
	mdkcReport
}

func mdkcStyles() []string {
	return []string{"gantry", "jib", "treadwheel"}
}

func mdkcValidStyle(s string) bool {
	switch s {
	case "gantry", "jib", "treadwheel":
		return true
	default:
		return false
	}
}

// mdkcPresets maps the -style values of gen mesh harborcrane that build the wharf ship-to-shore gantry, rail-mounted luffing jib wharf crane and timber quay treadwheel crane kiln gen mesh dockcrane made, before it was merged into harborcrane, to that builder's own style names.
var mdkcPresets = map[string]string{"wharf-gantry": "gantry", "wharf-jib": "jib", "treadwheel": "treadwheel"}

// mhbcPortOnly are the flags that only the presets of the merged dock and gantry crane builders read.
var mhbcPortOnly = []string{"width", "depth", "height", "hoist", "lit"}

// mhbcPortFlags are those presets' own flags.
type mhbcPortFlags struct {
	width, depth, height float64
	hoist                float64
	lit                  bool
}

func (f *mhbcPortFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane `width` in metres along X (unset uses the style default: the dock styles' own size, 18 on seaport and yard-rtg)")
	fs.Float64Var(&f.depth, "depth", 0, "with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane `depth` in metres along Z (unset uses the style default: the dock styles' own size, 14 on seaport and yard-rtg)")
	fs.Float64Var(&f.height, "height", 0, "with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane `height` in metres along Y (unset uses the style default: the dock styles' own size, 28 on seaport and yard-rtg)")
	fs.Float64Var(&f.hoist, "hoist", 0, "with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, hoist drop `fraction` below the boom (0.1..0.9 and 0.45 unset on the dock styles, 0..1 and 0.35 unset on seaport and yard-rtg)")
	fs.BoolVar(&f.lit, "lit", true, "with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, light the aviation beacons and work floodlights")
}

// mhbcPortArgs are the harbor crane flags those presets read besides their own.
type mhbcPortArgs struct {
	preset    string
	boomAngle float64
	trolley   float64
	container bool
	seed      int64
	out       string
	asJSON    bool
	flags     mhbcPortFlags
}

func mhbcPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mdkcRun builds -style wharf-gantry, wharf-jib or treadwheel with that builder's own defaults for every flag left unset: the style's own size and boom angle, the trolley at 0.62, the hoist at 0.45, cargo and lights on and seed 1.
func mdkcRun(a *clikit.IO, set map[string]bool, v mhbcPortArgs) error {
	for _, name := range []string{"scale", "color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	width, depth, height := v.flags.width, v.flags.depth, v.flags.height
	boomAngle := v.boomAngle
	trolley := mhbcPick(set, "trolley", v.trolley, mdkcDefaultTrolley)
	hoist := mhbcPick(set, "hoist", v.flags.hoist, mdkcDefaultHoist)

	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if math.IsNaN(boomAngle) || math.IsInf(boomAngle, 0) || boomAngle < -10 || boomAngle > 70 {
		return clikit.Usagef("-boom-angle must be finite and in [-10, 70] with -style %s, got %v", v.preset, boomAngle)
	}
	if math.IsNaN(trolley) || math.IsInf(trolley, 0) || trolley < 0.1 || trolley > 0.95 {
		return clikit.Usagef("-trolley must be finite and in [0.1, 0.95] with -style %s, got %v", v.preset, trolley)
	}
	if math.IsNaN(hoist) || math.IsInf(hoist, 0) || hoist < 0.1 || hoist > 0.9 {
		return clikit.Usagef("-hoist must be finite and in [0.1, 0.9] with -style %s, got %v", v.preset, hoist)
	}

	opts := mdkcOptions{
		Style:     mdkcPresets[v.preset],
		Width:     width,
		Depth:     depth,
		Height:    height,
		BoomAngle: boomAngle,
		Trolley:   trolley,
		Hoist:     hoist,
		Cargo:     v.container,
		Beacons:   v.flags.lit,
		Seed:      v.seed,
	}

	rep, err := mdkcWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mdkcResult{
		Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshharborcrane"},
		mdkcReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, cargo=%t, beacons=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Cargo, rep.Beacons, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// --- Deterministic PRNG ---

type mdkcRNG struct {
	state uint64
}

func mdkcNewRNG(seed int64) *mdkcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdkcRNG{state: s}
}

func (r *mdkcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mdkcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mdkcRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func (r *mdkcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Math & Geometry Primitives ---

type mdkcVec3 struct {
	x, y, z float64
}

func mdkcAdd3(a, b mdkcVec3) mdkcVec3 { return mdkcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdkcSub3(a, b mdkcVec3) mdkcVec3 { return mdkcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdkcMul3(a mdkcVec3, s float64) mdkcVec3 {
	return mdkcVec3{a.x * s, a.y * s, a.z * s}
}
func mdkcLerp3(a, b mdkcVec3, t float64) mdkcVec3 {
	return mdkcVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}
func mdkcDot3(a, b mdkcVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mdkcCross3(a, b mdkcVec3) mdkcVec3 {
	return mdkcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mdkcLen3(a mdkcVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}
func mdkcNorm3(a mdkcVec3) mdkcVec3 {
	l := mdkcLen3(a)
	if l < 1e-12 {
		return mdkcVec3{0, 1, 0}
	}
	return mdkcVec3{a.x / l, a.y / l, a.z / l}
}

func mdkcV3(v mdkcVec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mdkcV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

type mdkcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdkcSubmesh) addVertex(p, n mdkcVec3, u, v float64) uint32 {
	nn := mdkcNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, mdkcV3(p))
	s.normals = append(s.normals, mdkcV3(nn))
	s.uvs = append(s.uvs, mdkcV2(u, v))
	return idx
}

func (s *mdkcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdkcSubmesh) addQuad(p0, p1, p2, p3, n mdkcVec3, uScale, vScale float64) {
	nn := mdkcNorm3(n)
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, uScale, 0)
	i2 := s.addVertex(p2, nn, uScale, vScale)
	i3 := s.addVertex(p3, nn, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mdkcAddBox(s *mdkcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mdkcVec3{x0, y0, z1}, mdkcVec3{x1, y0, z1}, mdkcVec3{x1, y1, z1}, mdkcVec3{x0, y1, z1}, mdkcVec3{0, 0, 1}, sx, sy)
	// -Z back
	s.addQuad(mdkcVec3{x1, y0, z0}, mdkcVec3{x0, y0, z0}, mdkcVec3{x0, y1, z0}, mdkcVec3{x1, y1, z0}, mdkcVec3{0, 0, -1}, sx, sy)
	// +X right
	s.addQuad(mdkcVec3{x1, y0, z1}, mdkcVec3{x1, y0, z0}, mdkcVec3{x1, y1, z0}, mdkcVec3{x1, y1, z1}, mdkcVec3{1, 0, 0}, sz, sy)
	// -X left
	s.addQuad(mdkcVec3{x0, y0, z0}, mdkcVec3{x0, y0, z1}, mdkcVec3{x0, y1, z1}, mdkcVec3{x0, y1, z0}, mdkcVec3{-1, 0, 0}, sz, sy)
	// +Y top
	s.addQuad(mdkcVec3{x0, y1, z1}, mdkcVec3{x1, y1, z1}, mdkcVec3{x1, y1, z0}, mdkcVec3{x0, y1, z0}, mdkcVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	s.addQuad(mdkcVec3{x0, y0, z0}, mdkcVec3{x1, y0, z0}, mdkcVec3{x1, y0, z1}, mdkcVec3{x0, y0, z1}, mdkcVec3{0, -1, 0}, sx, sz)
}

func mdkcOrthoBasis(dir mdkcVec3) (mdkcVec3, mdkcVec3) {
	up := mdkcVec3{0, 1, 0}
	if math.Abs(mdkcDot3(dir, up)) > 0.96 {
		up = mdkcVec3{1, 0, 0}
	}
	u := mdkcNorm3(mdkcCross3(up, dir))
	v := mdkcNorm3(mdkcCross3(dir, u))
	return u, v
}

func mdkcAddBeam(s *mdkcSubmesh, p0, p1 mdkcVec3, w, h float64) {
	delta := mdkcSub3(p1, p0)
	length := mdkcLen3(delta)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	dir := mdkcMul3(delta, 1.0/length)
	u, v := mdkcOrthoBasis(dir)
	hw, hh := w*0.5, h*0.5

	c00 := mdkcAdd3(mdkcMul3(u, -hw), mdkcMul3(v, -hh))
	c10 := mdkcAdd3(mdkcMul3(u, hw), mdkcMul3(v, -hh))
	c11 := mdkcAdd3(mdkcMul3(u, hw), mdkcMul3(v, hh))
	c01 := mdkcAdd3(mdkcMul3(u, -hw), mdkcMul3(v, hh))

	a0, a1, a2, a3 := mdkcAdd3(p0, c00), mdkcAdd3(p0, c10), mdkcAdd3(p0, c11), mdkcAdd3(p0, c01)
	b0, b1, b2, b3 := mdkcAdd3(p1, c00), mdkcAdd3(p1, c10), mdkcAdd3(p1, c11), mdkcAdd3(p1, c01)

	// 4 longitudinal sides
	s.addQuad(a0, b0, b1, a1, mdkcMul3(v, -1), length, w)
	s.addQuad(a1, a2, b2, b1, u, h, length)
	s.addQuad(a2, b2, b3, a3, v, length, w)
	s.addQuad(a3, b3, b0, a0, mdkcMul3(u, -1), length, h)
	// End caps
	s.addQuad(a3, a2, a1, a0, mdkcMul3(dir, -1), h, w)
	s.addQuad(b0, b1, b2, b3, dir, h, w)
}

func mdkcAddCylinder(s *mdkcSubmesh, p0, p1 mdkcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mdkcSub3(p1, p0)
	length := mdkcLen3(delta)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := mdkcMul3(delta, 1.0/length)
	u, v := mdkcOrthoBasis(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mdkcAdd3(mdkcMul3(u, ca), mdkcMul3(v, sa))
		n := mdkcNorm3(mdkcAdd3(rad, mdkcMul3(dir, slope)))
		q0 := mdkcAdd3(p0, mdkcMul3(rad, r0))
		q1 := mdkcAdd3(p1, mdkcMul3(rad, r1))
		ring0[i] = s.addVertex(q0, n, t*2.0*math.Pi*math.Max(r0, r1), 0)
		ring1[i] = s.addVertex(q1, n, t*2.0*math.Pi*math.Max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mdkcMul3(dir, -1)
		center := s.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mdkcAdd3(mdkcMul3(u, ca), mdkcMul3(v, sa))
			capVerts[i] = s.addVertex(mdkcAdd3(p0, mdkcMul3(rad, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		center := s.addVertex(p1, dir, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mdkcAdd3(mdkcMul3(u, ca), mdkcMul3(v, sa))
			capVerts[i] = s.addVertex(mdkcAdd3(p1, mdkcMul3(rad, r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capVerts[(i+1)%segs], capVerts[i])
		}
	}
}

func mdkcAddPrism(s *mdkcSubmesh, cx, y0, y1, cz, r0, r1 float64, sides int, rotOffset float64, cap0, cap1 bool) {
	if sides < 3 || y1 <= y0+1e-6 {
		return
	}
	h := y1 - y0
	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
		a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
		p00 := mdkcVec3{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
		p10 := mdkcVec3{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
		p11 := mdkcVec3{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
		p01 := mdkcVec3{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}

		e1 := mdkcSub3(p10, p00)
		e2 := mdkcSub3(p01, p00)
		n := mdkcNorm3(mdkcCross3(e2, e1))
		w := mdkcLen3(e1)
		if r1 <= 1e-5 {
			i0 := s.addVertex(p00, n, 0, 0)
			i1 := s.addVertex(p10, n, w, 0)
			i2 := s.addVertex(p01, n, w*0.5, h)
			s.addTri(i0, i2, i1)
		} else {
			s.addQuad(p00, p01, p11, p10, n, h, w)
		}
	}
	if cap0 && r0 > 1e-6 {
		n := mdkcVec3{0, -1, 0}
		center := s.addVertex(mdkcVec3{cx, y0, cz}, n, 0.5, 0.5)
		vs := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			vs[i] = s.addVertex(mdkcVec3{cx + r0*math.Cos(a), y0, cz + r0*math.Sin(a)}, n, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < sides; i++ {
			s.addTri(center, vs[i], vs[(i+1)%sides])
		}
	}
	if cap1 && r1 > 1e-6 {
		n := mdkcVec3{0, 1, 0}
		center := s.addVertex(mdkcVec3{cx, y1, cz}, n, 0.5, 0.5)
		vs := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			vs[i] = s.addVertex(mdkcVec3{cx + r1*math.Cos(a), y1, cz + r1*math.Sin(a)}, n, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < sides; i++ {
			s.addTri(center, vs[(i+1)%sides], vs[i])
		}
	}
}

func mdkcAddSphere(s *mdkcSubmesh, cx, cy, cz, r float64, rings, segs int) {
	if r <= 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			p := mdkcVec3{cx + r*nx, cy + r*ny, cz + r*nz}
			row[ix] = s.addVertex(p, mdkcVec3{nx, ny, nz}, u, v)
		}
		grid[iy] = row
	}
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			c := grid[iy+1][ix+1]
			d := grid[iy][ix+1]
			if iy > 0 {
				s.addTri(a, c, b)
			}
			if iy < rings-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

func mdkcAddTorus(s *mdkcSubmesh, center mdkcVec3, axis mdkcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mdkcNorm3(axis)
	u, v := mdkcOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2.0 * math.Pi
		rad := mdkcAdd3(mdkcMul3(u, math.Cos(a)), mdkcMul3(v, math.Sin(a)))
		ringCenter := mdkcAdd3(center, mdkcMul3(rad, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2.0 * math.Pi
			n := mdkcNorm3(mdkcAdd3(mdkcMul3(rad, math.Cos(b)), mdkcMul3(ax, math.Sin(b))))
			p := mdkcAdd3(ringCenter, mdkcMul3(n, minorR))
			row[j] = s.addVertex(p, n, tu*2.0*math.Pi*majorR, tv*2.0*math.Pi*minorR)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func mdkcAddRailing(s *mdkcSubmesh, p0, p1 mdkcVec3, h float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		base := mdkcLerp3(p0, p1, t)
		top := mdkcVec3{base.x, base.y + h, base.z}
		mdkcAddBeam(s, base, top, 0.05, 0.05)
	}
	mdkcAddBeam(s, mdkcVec3{p0.x, p0.y + h, p0.z}, mdkcVec3{p1.x, p1.y + h, p1.z}, 0.05, 0.05)
	mdkcAddBeam(s, mdkcVec3{p0.x, p0.y + h*0.52, p0.z}, mdkcVec3{p1.x, p1.y + h*0.52, p1.z}, 0.038, 0.038)
}

func mdkcAddLadder(s *mdkcSubmesh, x, y0, y1, z, width float64, facingX bool) {
	if y1 <= y0+0.2 {
		return
	}
	hw := width * 0.5
	if facingX {
		mdkcAddBeam(s, mdkcVec3{x, y0, z - hw}, mdkcVec3{x, y1, z - hw}, 0.055, 0.055)
		mdkcAddBeam(s, mdkcVec3{x, y0, z + hw}, mdkcVec3{x, y1, z + hw}, 0.055, 0.055)
		for y := y0 + 0.32; y < y1-0.1; y += 0.34 {
			mdkcAddCylinder(s, mdkcVec3{x, y, z - hw}, mdkcVec3{x, y, z + hw}, 0.02, 0.02, 6, false, false)
		}
	} else {
		mdkcAddBeam(s, mdkcVec3{x - hw, y0, z}, mdkcVec3{x - hw, y1, z}, 0.055, 0.055)
		mdkcAddBeam(s, mdkcVec3{x + hw, y0, z}, mdkcVec3{x + hw, y1, z}, 0.055, 0.055)
		for y := y0 + 0.32; y < y1-0.1; y += 0.34 {
			mdkcAddCylinder(s, mdkcVec3{x - hw, y, z}, mdkcVec3{x + hw, y, z}, 0.02, 0.02, 6, false, false)
		}
	}
}

func mdkcAddBogie(iron, hazard *mdkcSubmesh, cx, cz, railLen float64, wheelCount int, wheelR float64) {
	// Flanged steel wheels resting on rail top (y = 0.20)
	railH := 0.20
	if wheelCount < 2 {
		wheelCount = 2
	}
	span := float64(wheelCount-1) * (wheelR * 2.45)
	for i := 0; i < wheelCount; i++ {
		wx := cx - span*0.5 + float64(i)*(wheelR*2.45)
		wy := railH + wheelR
		mdkcAddCylinder(iron, mdkcVec3{wx, wy, cz - 0.14}, mdkcVec3{wx, wy, cz + 0.14}, wheelR, wheelR, 14, true, true)
		// Wheel flanges
		mdkcAddCylinder(iron, mdkcVec3{wx, wy, cz - 0.16}, mdkcVec3{wx, wy, cz - 0.12}, wheelR*1.12, wheelR*1.12, 14, true, true)
		mdkcAddCylinder(iron, mdkcVec3{wx, wy, cz + 0.12}, mdkcVec3{wx, wy, cz + 0.16}, wheelR*1.12, wheelR*1.12, 14, true, true)
		// Axle hub
		mdkcAddCylinder(iron, mdkcVec3{wx, wy, cz - 0.34}, mdkcVec3{wx, wy, cz + 0.34}, wheelR*0.28, wheelR*0.28, 8, true, true)
	}
	// Bogie side frames & equalizer housing
	frameLen := span + wheelR*2.8
	frameY := railH + wheelR*1.15
	mdkcAddBox(iron, cx, frameY, cz-0.28, frameLen, wheelR*1.3, 0.14)
	mdkcAddBox(iron, cx, frameY, cz+0.28, frameLen, wheelR*1.3, 0.14)
	mdkcAddBox(iron, cx, frameY+wheelR*0.75, cz, frameLen*0.92, wheelR*0.55, 0.72)
	// Hazard end bumpers
	mdkcAddBox(hazard, cx-frameLen*0.5-0.14, frameY-0.05, cz, 0.28, wheelR*0.9, 0.74)
	mdkcAddBox(hazard, cx+frameLen*0.5+0.14, frameY-0.05, cz, 0.28, wheelR*0.9, 0.74)
	// Rail segment under bogie if requested
	if railLen > 0 {
		mdkcAddBox(iron, cx, 0.05, cz, railLen, 0.10, 0.42)
		mdkcAddBox(iron, cx, 0.15, cz, railLen, 0.10, 0.16)
	}
}

func mdkcAddCargoHook(iron, hazard *mdkcSubmesh, cx, topY, cz, scale float64) float64 {
	// Weighted sheave block
	blockH := 0.85 * scale
	blockY := topY - blockH*0.5
	mdkcAddBox(hazard, cx, blockY, cz, 0.58*scale, blockH, 0.36*scale)
	mdkcAddBox(iron, cx, blockY, cz, 0.64*scale, blockH*0.22, 0.40*scale)
	mdkcAddCylinder(iron, mdkcVec3{cx, blockY + 0.10*scale, cz - 0.22*scale}, mdkcVec3{cx, blockY + 0.10*scale, cz + 0.22*scale}, 0.20*scale, 0.20*scale, 12, true, true)

	// Swivel shank
	shankTop := topY - blockH
	shankBot := shankTop - 0.32*scale
	mdkcAddCylinder(iron, mdkcVec3{cx, shankTop, cz}, mdkcVec3{cx, shankBot, cz}, 0.09*scale, 0.09*scale, 10, true, true)

	// Forged curved J-hook using segmented cylinders along an arc
	hookR := 0.32 * scale
	arcCenter := mdkcVec3{cx + hookR*0.25, shankBot - hookR*0.85, cz}
	segs := 10
	startAng := math.Pi * 0.55
	endAng := -math.Pi * 0.95
	var prev mdkcVec3
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*t
		pt := mdkcVec3{
			arcCenter.x + hookR*math.Cos(ang),
			arcCenter.y + hookR*math.Sin(ang),
			cz,
		}
		if i > 0 {
			rA := (0.095 - 0.03*t) * scale
			rB := (0.095 - 0.03*(t+0.05)) * scale
			mdkcAddCylinder(iron, prev, pt, rA, rB, 8, true, true)
		}
		prev = pt
	}
	return arcCenter.y - hookR
}

// --- Material Buckets ---

type mdkcMats struct {
	paintPrimary   *mdkcSubmesh
	paintSecondary *mdkcSubmesh
	steelDark      *mdkcSubmesh
	steelGalv      *mdkcSubmesh
	glass          *mdkcSubmesh
	cargo          *mdkcSubmesh
	timber         *mdkcSubmesh
	timberDark     *mdkcSubmesh
	shingle        *mdkcSubmesh
	rope           *mdkcSubmesh
	hazard         *mdkcSubmesh
	beacon         *mdkcSubmesh
	floodlight     *mdkcSubmesh
}

func mdkcNewMats() *mdkcMats {
	return &mdkcMats{
		paintPrimary:   &mdkcSubmesh{},
		paintSecondary: &mdkcSubmesh{},
		steelDark:      &mdkcSubmesh{},
		steelGalv:      &mdkcSubmesh{},
		glass:          &mdkcSubmesh{},
		cargo:          &mdkcSubmesh{},
		timber:         &mdkcSubmesh{},
		timberDark:     &mdkcSubmesh{},
		shingle:        &mdkcSubmesh{},
		rope:           &mdkcSubmesh{},
		hazard:         &mdkcSubmesh{},
		beacon:         &mdkcSubmesh{},
		floodlight:     &mdkcSubmesh{},
	}
}

func (m *mdkcMats) all() []*mdkcSubmesh {
	return []*mdkcSubmesh{
		m.paintPrimary,
		m.paintSecondary,
		m.steelDark,
		m.steelGalv,
		m.glass,
		m.cargo,
		m.timber,
		m.timberDark,
		m.shingle,
		m.rope,
		m.hazard,
		m.beacon,
		m.floodlight,
	}
}

// --- Style 1: Container Port Ship-to-Shore (STS) Gantry Crane ---

func mdkcBuildGantry(m *mdkcMats, opts mdkcOptions, rng *mdkcRNG) float64 {
	boomAngleDeg := opts.BoomAngle
	boomRad := boomAngleDeg * math.Pi / 180.0

	// Portal geometry: rails run along X at z = +/-6.0, legs spaced at x = +/-6.2
	legX := 6.2
	railZ := 6.0
	railLen := 18.0

	// Full wharf crane rails along X
	for _, rz := range []float64{-railZ, railZ} {
		mdkcAddBox(m.steelDark, 0, 0.05, rz, railLen, 0.10, 0.46)
		mdkcAddBox(m.steelDark, 0, 0.15, rz, railLen, 0.10, 0.18)
	}

	// 4 multi-wheel rail bogies (4 wheels each = 16 flanged wheels)
	for _, lx := range []float64{-legX, legX} {
		for _, rz := range []float64{-railZ, railZ} {
			mdkcAddBogie(m.steelDark, m.hazard, lx, rz, 0, 4, 0.44)
		}
		// Sill beam connecting waterside and landside bogies
		mdkcAddBox(m.paintPrimary, lx, 1.85, 0, 1.05, 1.05, railZ*2.0+1.6)
		// Sill gusset skirts over bogies
		mdkcAddBox(m.paintSecondary, lx, 1.45, -railZ, 1.15, 0.45, 2.2)
		mdkcAddBox(m.paintSecondary, lx, 1.45, railZ, 1.15, 0.45, 2.2)
	}

	// Cable reel drum on landside left sill
	mdkcAddCylinder(m.steelDark, mdkcVec3{-legX - 0.85, 2.3, -railZ + 1.4}, mdkcVec3{-legX - 0.35, 2.3, -railZ + 1.4}, 0.72, 0.72, 16, true, true)
	mdkcAddCylinder(m.hazard, mdkcVec3{-legX - 0.88, 2.3, -railZ + 1.4}, mdkcVec3{-legX - 0.82, 2.3, -railZ + 1.4}, 0.84, 0.84, 16, true, true)

	// Main portal A-frame legs rising from sill (y=2.3) to boom deck (y=19.2) and apex (y=32.0)
	deckY := 19.2
	apexY := 32.0
	deckZ := 3.6
	for _, lx := range []float64{-legX, legX} {
		// Lower leg segments with alternating red/white aviation striping
		for _, signZ := range []float64{-1.0, 1.0} {
			pBot := mdkcVec3{lx, 2.3, signZ * railZ}
			pMid := mdkcVec3{lx, deckY, signZ * deckZ}
			bands := 4
			for b := 0; b < bands; b++ {
				t0 := float64(b) / float64(bands)
				t1 := float64(b+1) / float64(bands)
				sub := m.paintPrimary
				if b%2 == 1 {
					sub = m.paintSecondary
				}
				mdkcAddBeam(sub, mdkcLerp3(pBot, pMid, t0), mdkcLerp3(pBot, pMid, t1), 0.96, 1.12)
			}
			// Upper A-frame mast converging to apex
			pTop := mdkcVec3{lx * 0.88, apexY, 0}
			mdkcAddBeam(m.paintPrimary, pMid, mdkcLerp3(pMid, pTop, 0.55), 0.82, 0.92)
			mdkcAddBeam(m.paintSecondary, mdkcLerp3(pMid, pTop, 0.55), pTop, 0.74, 0.84)
		}
		// Side portal tie beam at mid-height
		mdkcAddBeam(m.paintPrimary, mdkcVec3{lx, 12.6, -4.55}, mdkcVec3{lx, 12.6, 4.55}, 0.68, 0.78)
		// Side X-bracing between portal deck and mid-height
		mdkcAddBeam(m.paintSecondary, mdkcVec3{lx, 12.6, -4.4}, mdkcVec3{lx, deckY, deckZ}, 0.34, 0.34)
		mdkcAddBeam(m.paintSecondary, mdkcVec3{lx, 12.6, 4.4}, mdkcVec3{lx, deckY, -deckZ}, 0.34, 0.34)
	}

	// Cross-portal box girders spanning between left and right legs (high clearance for container trucks)
	mdkcAddBox(m.paintPrimary, 0, 12.6, -4.55, legX*2.0+0.8, 0.95, 0.82)
	mdkcAddBox(m.paintPrimary, 0, 12.6, 4.55, legX*2.0+0.8, 0.95, 0.82)
	mdkcAddBox(m.paintPrimary, 0, deckY, -deckZ, legX*2.0+1.0, 1.25, 1.15)
	mdkcAddBox(m.paintPrimary, 0, deckY, deckZ, legX*2.0+1.0, 1.25, 1.15)
	// Apex headblock crossbeam
	mdkcAddBox(m.paintPrimary, 0, apexY, 0, legX*1.85, 1.15, 1.35)
	// Upper mast cross-bracing
	mdkcAddBeam(m.paintSecondary, mdkcVec3{-legX, deckY, 0}, mdkcVec3{legX * 0.88, apexY, 0}, 0.36, 0.36)
	mdkcAddBeam(m.paintSecondary, mdkcVec3{legX, deckY, 0}, mdkcVec3{-legX * 0.88, apexY, 0}, 0.36, 0.36)

	// Machinery house perched on the main girder deck
	mhY := deckY + 2.15
	mdkcAddBox(m.paintSecondary, 0, mhY, -0.6, 8.6, 3.1, 6.2)
	mdkcAddBox(m.paintPrimary, 0, mhY+1.70, -0.6, 8.9, 0.32, 6.5)
	// Roof HVAC & exhaust units
	mdkcAddBox(m.steelGalv, -2.2, mhY+2.25, -1.2, 1.8, 0.85, 1.4)
	mdkcAddBox(m.steelGalv, 2.0, mhY+2.15, -0.8, 1.4, 0.65, 1.2)
	// Maintenance catwalk + railings around machinery house
	mdkcAddBox(m.steelGalv, 0, deckY+0.68, -4.2, 11.4, 0.14, 1.15)
	mdkcAddRailing(m.steelGalv, mdkcVec3{-5.6, deckY + 0.75, -4.72}, mdkcVec3{5.6, deckY + 0.75, -4.72}, 1.05, 8)
	// Access ladder climbing left landside leg
	mdkcAddLadder(m.steelGalv, -legX-0.55, 2.2, deckY+0.7, -railZ+0.6, 0.52, true)

	// Cantilevered ship-to-shore boom truss along Z
	// Backreach: z = -14.0..+6.0 (horizontal), Waterside boom: z = +6.0..+28.0 (hinged by boomAngle)
	boomX := 2.35
	boomBaseY := deckY - 0.15
	hingeZ := 6.0
	backZ := -14.0
	waterLen := 22.0

	boomPoint := func(x, s, yOff float64) mdkcVec3 {
		// s <= hingeZ is horizontal backreach; s > hingeZ rotates upward around hingeZ by boomRad
		if s <= hingeZ {
			return mdkcVec3{x, boomBaseY + yOff, s}
		}
		ds := s - hingeZ
		cz := hingeZ + ds*math.Cos(boomRad) - yOff*math.Sin(boomRad)
		cy := boomBaseY + ds*math.Sin(boomRad) + yOff*math.Cos(boomRad)
		return mdkcVec3{x, cy, cz}
	}

	// Twin main lower boom box girders (alternating red/white segments)
	boomSegs := 7
	totalBoomStart := backZ
	totalBoomEnd := hingeZ + waterLen
	for i := 0; i < boomSegs; i++ {
		s0 := totalBoomStart + float64(i)/float64(boomSegs)*(totalBoomEnd-totalBoomStart)
		s1 := totalBoomStart + float64(i+1)/float64(boomSegs)*(totalBoomEnd-totalBoomStart)
		sub := m.paintPrimary
		if i%2 == 1 {
			sub = m.paintSecondary
		}
		for _, bx := range []float64{-boomX, boomX} {
			mdkcAddBeam(sub, boomPoint(bx, s0, 0), boomPoint(bx, s1, 0), 0.62, 1.05)
			// Upper truss chord
			mdkcAddBeam(sub, boomPoint(bx, s0, 2.25), boomPoint(bx, s1, 2.25), 0.38, 0.38)
		}
	}

	// Boom vertical posts, Warren diagonal bracing, and top/bottom cross-ties
	bayStep := 3.5
	for s := backZ; s <= totalBoomEnd+0.01; s += bayStep {
		for _, bx := range []float64{-boomX, boomX} {
			mdkcAddBeam(m.paintSecondary, boomPoint(bx, s, 0), boomPoint(bx, s, 2.25), 0.24, 0.24)
			if s+bayStep <= totalBoomEnd+0.01 {
				mdkcAddBeam(m.paintPrimary, boomPoint(bx, s, 0), boomPoint(bx, s+bayStep, 2.25), 0.20, 0.20)
			}
		}
		// Cross-ties at top chord
		mdkcAddBeam(m.paintPrimary, boomPoint(-boomX, s, 2.25), boomPoint(boomX, s, 2.25), 0.24, 0.24)
	}

	// Boom end bumpers
	for _, bx := range []float64{-boomX, boomX} {
		tip := boomPoint(bx, totalBoomEnd, 0)
		mdkcAddBox(m.hazard, tip.x, tip.y, tip.z+0.25, 0.72, 1.15, 0.42)
		backEnd := boomPoint(bx, backZ, 0)
		mdkcAddBox(m.hazard, backEnd.x, backEnd.y, backEnd.z-0.25, 0.72, 1.15, 0.42)
	}

	// High-tensile forestay and backstay suspension tie-rods from A-frame apex to boom
	for _, side := range []float64{-1.0, 1.0} {
		apexPt := mdkcVec3{side * legX * 0.82, apexY + 0.2, 0}
		// Forestays to mid-boom and outer boom
		mdkcAddCylinder(m.steelDark, apexPt, boomPoint(side*boomX, hingeZ+waterLen*0.48, 2.25), 0.09, 0.09, 8, true, true)
		mdkcAddCylinder(m.steelDark, apexPt, boomPoint(side*boomX, hingeZ+waterLen*0.92, 2.25), 0.09, 0.09, 8, true, true)
		// Backstays to backreach
		mdkcAddCylinder(m.steelDark, apexPt, boomPoint(side*boomX, backZ+1.2, 2.25), 0.10, 0.10, 8, true, true)
	}

	// Sliding trolley + underslung glazed operator cabin
	trolleyS := backZ + 4.0 + opts.Trolley*(totalBoomEnd-backZ-6.5)
	trolleyPos := boomPoint(0, trolleyS, -0.35)
	// Steel trolley chassis spanning between boom rails
	mdkcAddBox(m.steelDark, 0, trolleyPos.y+0.25, trolleyPos.z, boomX*2.0+0.6, 0.55, 3.2)
	// Trolley grooved sheaves
	for _, sx := range []float64{-1.2, 1.2} {
		for _, sz := range []float64{-1.0, 1.0} {
			mdkcAddCylinder(m.steelGalv,
				mdkcVec3{sx - 0.14, trolleyPos.y, trolleyPos.z + sz},
				mdkcVec3{sx + 0.14, trolleyPos.y, trolleyPos.z + sz},
				0.26, 0.26, 12, true, true)
		}
	}
	// Underslung operator cabin
	cabY := trolleyPos.y - 1.35
	mdkcAddBox(m.paintSecondary, 0, cabY+0.42, trolleyPos.z, 2.35, 1.45, 2.85)
	// Panoramic glazed windows (front, sides, downward viewing window)
	mdkcAddBox(m.glass, 0, cabY+0.28, trolleyPos.z+1.38, 2.05, 1.05, 0.16)
	mdkcAddBox(m.glass, -1.16, cabY+0.32, trolleyPos.z+0.2, 0.14, 0.92, 2.1)
	mdkcAddBox(m.glass, 1.16, cabY+0.32, trolleyPos.z+0.2, 0.14, 0.92, 2.1)
	mdkcAddBox(m.glass, 0, cabY-0.30, trolleyPos.z+0.35, 1.75, 0.14, 1.65)
	mdkcAddBox(m.hazard, 0, cabY-0.34, trolleyPos.z-0.85, 2.42, 0.24, 0.95)

	// Hoist cables + telescopic container spreader frame + optional corrugated ISO container
	spreaderY := math.Max(3.6, trolleyPos.y-2.5-opts.Hoist*(trolleyPos.y-6.2))
	contLen := 6.8 + rng.rangeF(-0.2, 0.4) // 20ft-40ft scaled container along X
	contW := 2.44
	contH := 2.59

	// 4 taut vertical hoist wire ropes from trolley sheaves to spreader
	for _, sx := range []float64{-1.2, 1.2} {
		for _, sz := range []float64{-1.0, 1.0} {
			mdkcAddCylinder(m.steelGalv,
				mdkcVec3{sx, trolleyPos.y - 0.1, trolleyPos.z + sz},
				mdkcVec3{sx * 1.1, spreaderY + 0.35, trolleyPos.z + sz*0.95},
				0.032, 0.032, 6, false, false)
		}
	}

	// Telescopic hazard-yellow spreader headblock + twist-lock arms
	mdkcAddBox(m.hazard, 0, spreaderY+0.22, trolleyPos.z, contLen+0.35, 0.42, 0.72)
	mdkcAddBox(m.hazard, -contLen*0.5, spreaderY+0.12, trolleyPos.z, 0.36, 0.52, contW+0.24)
	mdkcAddBox(m.hazard, contLen*0.5, spreaderY+0.12, trolleyPos.z, 0.36, 0.52, contW+0.24)
	// Corner flipper guides
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-1.0, 1.0} {
			mdkcAddBox(m.steelDark, sx*(contLen*0.5+0.08), spreaderY-0.15, trolleyPos.z+sz*(contW*0.5+0.08), 0.18, 0.45, 0.18)
		}
	}

	if opts.Cargo {
		cy := spreaderY - contH*0.5 - 0.08
		// Main ISO container body
		mdkcAddBox(m.cargo, 0, cy, trolleyPos.z, contLen, contH, contW)
		// Corrugated vertical ribs along both long sides
		ribCount := 15
		for i := 0; i < ribCount; i++ {
			rx := -contLen*0.46 + float64(i)/float64(ribCount-1)*(contLen*0.92)
			mdkcAddBox(m.cargo, rx, cy, trolleyPos.z+contW*0.5+0.035, 0.14, contH*0.86, 0.07)
			mdkcAddBox(m.cargo, rx, cy, trolleyPos.z-contW*0.5-0.035, 0.14, contH*0.86, 0.07)
		}
		// Corner castings and end door lock bars
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sy := range []float64{-1.0, 1.0} {
				for _, sz := range []float64{-1.0, 1.0} {
					mdkcAddBox(m.steelDark, sx*(contLen*0.5-0.06), cy+sy*(contH*0.5-0.06), trolleyPos.z+sz*(contW*0.5-0.06), 0.22, 0.22, 0.22)
				}
			}
		}
		for _, rz := range []float64{-0.55, -0.18, 0.18, 0.55} {
			mdkcAddCylinder(m.steelGalv,
				mdkcVec3{contLen*0.5 + 0.04, cy - contH*0.44, trolleyPos.z + rz},
				mdkcVec3{contLen*0.5 + 0.04, cy + contH*0.44, trolleyPos.z + rz},
				0.025, 0.025, 6, true, true)
		}
	}

	// Aviation obstruction beacons & work floodlights
	if opts.Beacons {
		// Twin red aviation beacons atop A-frame apex
		for _, sx := range []float64{-legX * 0.78, legX * 0.78} {
			mdkcAddCylinder(m.steelDark, mdkcVec3{sx, apexY + 0.55, 0}, mdkcVec3{sx, apexY + 1.25, 0}, 0.08, 0.08, 8, true, true)
			mdkcAddSphere(m.beacon, sx, apexY+1.45, 0, 0.26, 8, 12)
		}
		// Boom tip aviation beacon
		tipTop := boomPoint(0, totalBoomEnd-0.3, 2.55)
		mdkcAddCylinder(m.steelDark, mdkcVec3{tipTop.x, tipTop.y - 0.3, tipTop.z}, mdkcVec3{tipTop.x, tipTop.y + 0.35, tipTop.z}, 0.06, 0.06, 8, true, true)
		mdkcAddSphere(m.beacon, tipTop.x, tipTop.y+0.52, tipTop.z, 0.22, 8, 12)

		// Under-boom and operator cab work floodlights
		for _, sPos := range []float64{-6.0, 6.0, 16.0, 24.0} {
			for _, bx := range []float64{-boomX, boomX} {
				fp := boomPoint(bx, sPos, -0.62)
				mdkcAddBox(m.steelDark, fp.x, fp.y+0.06, fp.z, 0.42, 0.14, 0.28)
				mdkcAddBox(m.floodlight, fp.x, fp.y-0.02, fp.z, 0.34, 0.08, 0.22)
			}
		}
		mdkcAddBox(m.floodlight, 0, cabY-0.38, trolleyPos.z+1.1, 1.25, 0.10, 0.18)
	}

	return boomAngleDeg
}

// --- Style 2: Historic Harbor Rail-Mounted Luffing Jib Wharf Crane ---

func mdkcBuildJib(m *mdkcMats, opts mdkcOptions, rng *mdkcRNG) float64 {
	luffDeg := opts.BoomAngle
	if luffDeg == 0 {
		luffDeg = 42.0
	}
	luffRad := luffDeg * math.Pi / 180.0

	// 4-legged portal base straddling wharf rail tracks along X
	legX := 3.6
	railZ := 3.6
	railLen := 11.0
	portalTopY := 6.8

	for _, rz := range []float64{-railZ, railZ} {
		mdkcAddBox(m.steelDark, 0, 0.05, rz, railLen, 0.10, 0.40)
		mdkcAddBox(m.steelDark, 0, 0.15, rz, railLen, 0.10, 0.16)
	}
	for _, lx := range []float64{-legX, legX} {
		for _, rz := range []float64{-railZ, railZ} {
			mdkcAddBogie(m.steelDark, m.hazard, lx, rz, 0, 2, 0.38)
		}
	}

	// 4 splayed steel portal legs rising to octagonal portal ring deck
	topSpan := 2.05
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-1.0, 1.0} {
			pBot := mdkcVec3{sx * legX, 1.25, sz * railZ}
			pTop := mdkcVec3{sx * topSpan, portalTopY, sz * topSpan}
			mdkcAddBeam(m.paintPrimary, pBot, pTop, 0.62, 0.62)
			// Gusset knee braces into portal ring
			pMid := mdkcLerp3(pBot, pTop, 0.72)
			mdkcAddBeam(m.paintPrimary, pMid, mdkcVec3{0, portalTopY - 0.1, sz * topSpan}, 0.30, 0.30)
			mdkcAddBeam(m.paintPrimary, pMid, mdkcVec3{sx * topSpan, portalTopY - 0.1, 0}, 0.30, 0.30)
		}
	}
	// Portal arch girders & deck platform
	mdkcAddBox(m.paintPrimary, 0, portalTopY, 0, topSpan*2.0+1.1, 0.65, topSpan*2.0+1.1)
	mdkcAddBox(m.steelGalv, 0, portalTopY+0.38, 0, topSpan*2.0+1.9, 0.12, topSpan*2.0+1.9)

	// Catwalk railings around portal deck
	rw := topSpan + 0.90
	mdkcAddRailing(m.steelGalv, mdkcVec3{-rw, portalTopY + 0.44, -rw}, mdkcVec3{rw, portalTopY + 0.44, -rw}, 1.0, 5)
	mdkcAddRailing(m.steelGalv, mdkcVec3{-rw, portalTopY + 0.44, rw}, mdkcVec3{rw, portalTopY + 0.44, rw}, 1.0, 5)
	mdkcAddRailing(m.steelGalv, mdkcVec3{-rw, portalTopY + 0.44, -rw}, mdkcVec3{-rw, portalTopY + 0.44, rw}, 1.0, 5)
	mdkcAddRailing(m.steelGalv, mdkcVec3{rw, portalTopY + 0.44, -rw}, mdkcVec3{rw, portalTopY + 0.44, rw}, 1.0, 5)

	// Access ladder climbing front-left leg
	mdkcAddLadder(m.steelGalv, -legX+0.4, 1.2, portalTopY+0.4, -railZ-0.32, 0.46, false)

	// Heavy dark-iron toothed slewing ring & central turntable
	slewY := portalTopY + 0.44
	mdkcAddCylinder(m.steelDark, mdkcVec3{0, slewY, 0}, mdkcVec3{0, slewY + 0.65, 0}, 1.72, 1.72, 20, true, true)
	mdkcAddTorus(m.steelDark, mdkcVec3{0, slewY + 0.34, 0}, mdkcVec3{0, 1, 0}, 1.78, 0.14, 24, 8)

	// Rotating glazed machinery house (mid-century industrial harbor style)
	houseBaseY := slewY + 0.65
	houseH := 3.2
	mdkcAddBox(m.paintSecondary, 0, houseBaseY+houseH*0.5, -0.45, 3.6, houseH, 5.4)
	// Accent trim band & beveled roof cap
	mdkcAddBox(m.paintPrimary, 0, houseBaseY+0.28, -0.45, 3.72, 0.56, 5.55)
	mdkcAddBox(m.paintPrimary, 0, houseBaseY+houseH+0.18, -0.45, 3.75, 0.36, 5.65)
	// Side louver grilles
	for _, sx := range []float64{-1.82, 1.82} {
		for iy := 0; iy < 4; iy++ {
			mdkcAddBox(m.steelDark, sx, houseBaseY+1.2+float64(iy)*0.34, -1.6, 0.08, 0.16, 1.55)
		}
	}

	// Forward-projecting panoramic glazed operator cab
	cabZ := 2.75
	cabY := houseBaseY + 1.45
	mdkcAddBox(m.paintPrimary, 0, cabY-0.75, cabZ, 2.35, 0.85, 1.55)
	mdkcAddBox(m.paintPrimary, 0, cabY+0.92, cabZ, 2.45, 0.24, 1.65)
	// Panoramic dark marine glass windows (front + sides)
	mdkcAddBox(m.glass, 0, cabY+0.18, cabZ+0.72, 2.08, 1.18, 0.14)
	mdkcAddBox(m.glass, -1.12, cabY+0.18, cabZ+0.05, 0.14, 1.18, 1.32)
	mdkcAddBox(m.glass, 1.12, cabY+0.18, cabZ+0.05, 0.14, 1.18, 1.32)
	// Window mullions
	for _, mx := range []float64{-1.12, 0, 1.12} {
		mdkcAddBox(m.steelDark, mx, cabY+0.18, cabZ+0.76, 0.09, 1.24, 0.12)
	}

	// Rear counterweight ballast box with hazard stripes
	mdkcAddBox(m.steelDark, 0, houseBaseY+1.15, -3.75, 3.75, 1.95, 1.45)
	mdkcAddBox(m.hazard, 0, houseBaseY+1.15, -4.50, 3.72, 0.55, 0.12)
	mdkcAddBox(m.hazard, 0, houseBaseY+0.45, -4.50, 3.72, 0.35, 0.12)

	// Roof A-frame gantry mast carrying luffing sheaves
	roofY := houseBaseY + houseH + 0.36
	mastApex := mdkcVec3{0, roofY + 4.3, -1.25}
	for _, sx := range []float64{-1.25, 1.25} {
		mdkcAddBeam(m.paintPrimary, mdkcVec3{sx, roofY, 0.45}, mdkcVec3{sx * 0.65, mastApex.y, mastApex.z}, 0.24, 0.24)
		mdkcAddBeam(m.paintPrimary, mdkcVec3{sx, roofY, -2.55}, mdkcVec3{sx * 0.65, mastApex.y, mastApex.z}, 0.24, 0.24)
	}
	mdkcAddCylinder(m.steelDark, mdkcVec3{-0.95, mastApex.y, mastApex.z}, mdkcVec3{0.95, mastApex.y, mastApex.z}, 0.12, 0.12, 10, true, true)
	for _, sx := range []float64{-0.45, 0.45} {
		mdkcAddCylinder(m.steelGalv, mdkcVec3{sx - 0.09, mastApex.y, mastApex.z}, mdkcVec3{sx + 0.09, mastApex.y, mastApex.z}, 0.42, 0.42, 14, true, true)
	}
	// Diesel exhaust stack on roof
	mdkcAddCylinder(m.steelDark, mdkcVec3{-1.15, roofY, -2.1}, mdkcVec3{-1.15, roofY + 1.8, -2.1}, 0.14, 0.12, 10, true, true)

	// Inclined 4-chord tapered steel lattice jib boom
	jibPivot := mdkcVec3{0, houseBaseY + 1.55, 2.05}
	jibLen := 16.5 + rng.rangeF(-0.4, 0.6)
	jibDir := mdkcVec3{0, math.Sin(luffRad), math.Cos(luffRad)}
	jibPerp := mdkcVec3{0, math.Cos(luffRad), -math.Sin(luffRad)}
	jibTip := mdkcAdd3(jibPivot, mdkcMul3(jibDir, jibLen))

	jibCorner := func(t, sx, sy float64) mdkcVec3 {
		// Taper smoothly from wide pivot to narrow headblock
		halfW := 0.88*(1.0-t) + 0.36*t
		halfH := 0.72*(1.0-t) + 0.32*t
		center := mdkcAdd3(jibPivot, mdkcMul3(jibDir, t*jibLen))
		center.x += sx * halfW
		center = mdkcAdd3(center, mdkcMul3(jibPerp, sy*halfH))
		return center
	}

	bays := 11
	for i := 0; i < bays; i++ {
		t0 := float64(i) / float64(bays)
		t1 := float64(i+1) / float64(bays)
		// 4 main corner chords
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sy := range []float64{-1.0, 1.0} {
				mdkcAddBeam(m.paintPrimary, jibCorner(t0, sx, sy), jibCorner(t1, sx, sy), 0.16, 0.16)
			}
		}
		// Transverse battens at t1
		mdkcAddBeam(m.paintPrimary, jibCorner(t1, -1, -1), jibCorner(t1, 1, -1), 0.11, 0.11)
		mdkcAddBeam(m.paintPrimary, jibCorner(t1, -1, 1), jibCorner(t1, 1, 1), 0.11, 0.11)
		mdkcAddBeam(m.paintPrimary, jibCorner(t1, -1, -1), jibCorner(t1, -1, 1), 0.11, 0.11)
		mdkcAddBeam(m.paintPrimary, jibCorner(t1, 1, -1), jibCorner(t1, 1, 1), 0.11, 0.11)
		// Alternating Warren diagonal lattice on all 4 faces
		if i%2 == 0 {
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, -1, -1), jibCorner(t1, -1, 1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, 1, -1), jibCorner(t1, 1, 1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, -1, 1), jibCorner(t1, 1, 1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, -1, -1), jibCorner(t1, 1, -1), 0.09, 0.09)
		} else {
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, -1, 1), jibCorner(t1, -1, -1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, 1, 1), jibCorner(t1, 1, -1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, 1, 1), jibCorner(t1, -1, 1), 0.09, 0.09)
			mdkcAddBeam(m.paintPrimary, jibCorner(t0, 1, -1), jibCorner(t1, -1, -1), 0.09, 0.09)
		}
	}

	// Jib headblock & twin hoisting sheaves
	mdkcAddBox(m.steelDark, jibTip.x, jibTip.y, jibTip.z, 0.92, 0.78, 0.92)
	mdkcAddCylinder(m.steelGalv, mdkcVec3{jibTip.x - 0.16, jibTip.y + 0.1, jibTip.z + 0.35}, mdkcVec3{jibTip.x + 0.16, jibTip.y + 0.1, jibTip.z + 0.35}, 0.48, 0.48, 16, true, true)

	// Multi-part luffing wire ropes between roof A-frame mast and jib headblock
	for _, sx := range []float64{-0.45, 0.45} {
		mdkcAddCylinder(m.steelGalv,
			mdkcVec3{sx, mastApex.y + 0.25, mastApex.z},
			mdkcVec3{jibTip.x + sx*0.75, jibTip.y + 0.22, jibTip.z - 0.15},
			0.036, 0.036, 6, false, false)
		mdkcAddCylinder(m.steelGalv,
			mdkcVec3{sx, mastApex.y - 0.25, mastApex.z},
			mdkcVec3{jibTip.x + sx*0.75, jibTip.y - 0.12, jibTip.z - 0.15},
			0.036, 0.036, 6, false, false)
	}

	// Main hoist cable from roof winch over jib tip sheave and vertically down to cargo hook
	dropZ := jibTip.z + 0.72
	mdkcAddCylinder(m.steelGalv, mdkcVec3{0, roofY + 0.2, -0.5}, mdkcVec3{0, jibTip.y + 0.48, jibTip.z + 0.35}, 0.034, 0.034, 6, false, false)
	hookTopY := math.Max(3.4, jibTip.y-1.6-opts.Hoist*(jibTip.y-5.8))
	mdkcAddCylinder(m.steelGalv, mdkcVec3{0, jibTip.y + 0.1, dropZ}, mdkcVec3{0, hookTopY, dropZ}, 0.034, 0.034, 6, false, false)
	hookTipY := mdkcAddCargoHook(m.steelDark, m.hazard, 0, hookTopY, dropZ, 1.05)

	// Optional suspended industrial steel cargo pallet / crate
	if opts.Cargo {
		crateW, crateH, crateD := 2.2, 1.55, 1.8
		crateTopY := math.Max(1.85, hookTipY-1.15)
		crateCY := crateTopY - crateH*0.5
		mdkcAddBox(m.cargo, 0, crateCY, dropZ, crateW, crateH, crateD)
		// Steel reinforcement frame around cargo crate
		for _, sy := range []float64{-crateH * 0.46, crateH * 0.46} {
			mdkcAddBox(m.steelDark, 0, crateCY+sy, dropZ, crateW+0.08, 0.12, crateD+0.08)
		}
		for _, sx := range []float64{-crateW * 0.46, crateW * 0.46} {
			for _, sz := range []float64{-crateD * 0.46, crateD * 0.46} {
				mdkcAddBox(m.steelDark, sx, crateCY, dropZ+sz, 0.14, crateH+0.04, 0.14)
				// 4 sling cables converging to crane hook
				mdkcAddCylinder(m.steelGalv,
					mdkcVec3{sx, crateTopY + 0.04, dropZ + sz},
					mdkcVec3{0, hookTipY + 0.10, dropZ},
					0.025, 0.025, 6, false, false)
			}
		}
	}

	// Aviation beacons & work floodlights
	if opts.Beacons {
		mdkcAddCylinder(m.steelDark, mdkcVec3{0, jibTip.y + 0.35, jibTip.z}, mdkcVec3{0, jibTip.y + 0.85, jibTip.z}, 0.05, 0.05, 8, true, true)
		mdkcAddSphere(m.beacon, 0, jibTip.y+1.02, jibTip.z, 0.19, 8, 12)
		mdkcAddSphere(m.beacon, 0, mastApex.y+0.55, mastApex.z, 0.18, 8, 12)
		// Cab brow work floodlights
		for _, fx := range []float64{-0.75, 0.75} {
			mdkcAddBox(m.steelDark, fx, cabY+1.06, cabZ+0.78, 0.32, 0.18, 0.22)
			mdkcAddBox(m.floodlight, fx, cabY+1.04, cabZ+0.90, 0.24, 0.12, 0.06)
		}
	}

	return luffDeg
}

// --- Style 3: Medieval European Timber Harbor Quay Treadwheel Crane ---

func mdkcBuildTreadwheel(m *mdkcMats, opts mdkcOptions, rng *mdkcRNG) float64 {
	jibDeg := opts.BoomAngle
	if jibDeg == 0 {
		jibDeg = 28.0
	}
	jibRad := jibDeg * math.Pi / 180.0

	// Octagonal tarred oak quay foundation plinth grounded at y=0
	plinthH := 1.15
	mdkcAddPrism(m.timberDark, 0, 0, plinthH, 0, 3.35, 3.15, 8, math.Pi/8.0, true, true)
	// Heavy timber cross-sills & iron corner bands
	mdkcAddBox(m.timberDark, 0, 0.22, 0, 7.0, 0.44, 0.46)
	mdkcAddBox(m.timberDark, 0, 0.22, 0, 0.46, 0.44, 7.0)
	// Quay mooring bollard at front-left corner
	mdkcAddCylinder(m.timberDark, mdkcVec3{-2.9, 0, 2.9}, mdkcVec3{-2.9, 1.05, 2.9}, 0.24, 0.22, 10, true, true)
	mdkcAddCylinder(m.steelDark, mdkcVec3{-2.9, 0.88, 2.9}, mdkcVec3{-2.9, 1.02, 2.9}, 0.26, 0.26, 10, true, true)

	// Central vertical oak king-post rising through house into roof peak
	houseBotY := plinthH
	houseTopY := 5.65
	mdkcAddCylinder(m.timberDark, mdkcVec3{0, houseBotY - 0.1, 0}, mdkcVec3{0, 9.6, 0}, 0.34, 0.26, 12, true, true)

	// Octagonal timber-framed crane house with open wheel-viewing side bays
	houseR := 2.75
	for i := 0; i < 8; i++ {
		a0 := math.Pi/8.0 + float64(i)*math.Pi/4.0
		a1 := math.Pi/8.0 + float64(i+1)*math.Pi/4.0
		p0 := mdkcVec3{houseR * math.Cos(a0), houseBotY, houseR * math.Sin(a0)}
		p1 := mdkcVec3{houseR * math.Cos(a1), houseBotY, houseR * math.Sin(a1)}
		t0 := mdkcVec3{p0.x, houseTopY, p0.z}
		t1 := mdkcVec3{p1.x, houseTopY, p1.z}

		// Corner oak post
		mdkcAddBeam(m.timberDark, p0, t0, 0.28, 0.28)
		// Lower sill & upper eaves beam
		mdkcAddBeam(m.timberDark, p0, p1, 0.24, 0.26)
		mdkcAddBeam(m.timberDark, t0, t1, 0.26, 0.28)

		// Leave left (i==3) and right (i==7) bays partially open so twin giant treadwheels are visible
		midAngle := (a0 + a1) * 0.5
		isSideBay := math.Abs(math.Cos(midAngle)) > 0.85
		isFrontDoor := math.Sin(midAngle) < -0.85
		if isSideBay {
			// Low timber wainscot wall + upper lintel framing the open wheel bay
			wTop0 := mdkcVec3{p0.x, houseBotY + 0.85, p0.z}
			wTop1 := mdkcVec3{p1.x, houseBotY + 0.85, p1.z}
			mdkcAddBeam(m.timber, mdkcLerp3(p0, wTop0, 0.5), mdkcLerp3(p1, wTop1, 0.5), 0.16, 0.85)
			mdkcAddBeam(m.timberDark, wTop0, wTop1, 0.22, 0.20)
		} else if isFrontDoor {
			// Rear/landside doorway with oak door frame & recessed timber door
			mdkcAddBeam(m.timber, mdkcLerp3(p0, t0, 0.78), mdkcLerp3(p1, t1, 0.78), 0.16, 1.1)
			d0 := mdkcLerp3(p0, p1, 0.22)
			d1 := mdkcLerp3(p0, p1, 0.78)
			mdkcAddBeam(m.timberDark, d0, mdkcVec3{d0.x, houseBotY + 2.6, d0.z}, 0.20, 0.20)
			mdkcAddBeam(m.timberDark, d1, mdkcVec3{d1.x, houseBotY + 2.6, d1.z}, 0.20, 0.20)
			mdkcAddBeam(m.timberDark, mdkcVec3{d0.x, houseBotY + 2.6, d0.z}, mdkcVec3{d1.x, houseBotY + 2.6, d1.z}, 0.22, 0.22)
		} else {
			// Timber-planked octagonal wall panel with X-bracing
			center := mdkcLerp3(mdkcLerp3(p0, p1, 0.5), mdkcLerp3(t0, t1, 0.5), 0.5)
			panelH := houseTopY - houseBotY
			edgeDir := mdkcSub3(p1, p0)
			// Build planked panel using vertical board beams
			boards := 5
			for b := 0; b < boards; b++ {
				fb := (float64(b) + 0.5) / float64(boards)
				bp0 := mdkcLerp3(p0, p1, fb)
				bp1 := mdkcVec3{bp0.x, houseTopY, bp0.z}
				mdkcAddBeam(m.timber, bp0, bp1, mdkcLen3(edgeDir)/float64(boards)*0.96, 0.16)
			}
			_ = center
			_ = panelH
			// Diagonal timber bracing
			mdkcAddBeam(m.timberDark, p0, t1, 0.14, 0.14)
		}
	}

	// Steep octagonal conical shingled roof with overhanging eaves
	roofBotY := houseTopY - 0.15
	roofTopY := 9.85
	mdkcAddPrism(m.shingle, 0, roofBotY, roofTopY, 0, 3.45, 0.12, 8, math.Pi/8.0, true, false)
	// Layered shingle skirt ring at eaves
	mdkcAddPrism(m.shingle, 0, roofBotY-0.22, roofBotY+0.45, 0, 3.55, 3.18, 8, math.Pi/8.0, true, false)
	// Wrought-iron roof finial & weathervane
	mdkcAddCylinder(m.steelDark, mdkcVec3{0, roofTopY - 0.2, 0}, mdkcVec3{0, roofTopY + 1.45, 0}, 0.055, 0.035, 8, true, true)
	mdkcAddSphere(m.steelDark, 0, roofTopY+0.45, 0, 0.18, 8, 10)
	mdkcAddBox(m.steelDark, 0, roofTopY+1.18, 0.22, 0.04, 0.26, 0.72)

	// Twin giant internal oak spoked treadwheel drums on horizontal main axle
	axleY := 3.45
	axleZ := -0.15
	wheelR := 1.95
	wheelW := 0.78
	// Horizontal oak windlass axle shaft
	mdkcAddCylinder(m.timberDark, mdkcVec3{-2.75, axleY, axleZ}, mdkcVec3{2.75, axleY, axleZ}, 0.22, 0.22, 12, true, true)
	// Iron axle bearing collars
	for _, bx := range []float64{-2.35, -0.55, 0.55, 2.35} {
		mdkcAddCylinder(m.steelDark, mdkcVec3{bx - 0.08, axleY, axleZ}, mdkcVec3{bx + 0.08, axleY, axleZ}, 0.26, 0.26, 12, true, true)
	}
	// Coiled hemp hoist rope around central windlass drum
	for i := 0; i < 9; i++ {
		rx := -0.44 + float64(i)*0.11
		mdkcAddTorus(m.rope, mdkcVec3{rx, axleY, axleZ}, mdkcVec3{1, 0, 0}, 0.27, 0.055, 16, 6)
	}

	// Build both giant spoked hamster-wheel drums at x = +/-1.55
	spokes := 12
	treads := 24
	for _, wx := range []float64{-1.55, 1.55} {
		// Twin outer wooden rims per wheel
		for _, dx := range []float64{-wheelW * 0.5, wheelW * 0.5} {
			mdkcAddTorus(m.timber, mdkcVec3{wx + dx, axleY, axleZ}, mdkcVec3{1, 0, 0}, wheelR, 0.11, 24, 8)
			// Radial oak spokes
			for s := 0; s < spokes; s++ {
				ang := float64(s)/float64(spokes)*2.0*math.Pi + rng.rangeF(-0.02, 0.02)
				rimPt := mdkcVec3{wx + dx, axleY + wheelR*math.Cos(ang), axleZ + wheelR*math.Sin(ang)}
				hubPt := mdkcVec3{wx + dx, axleY, axleZ}
				mdkcAddBeam(m.timber, hubPt, rimPt, 0.09, 0.09)
			}
		}
		// Internal horizontal oak walking tread planks around the drum circumference
		for tr := 0; tr < treads; tr++ {
			ang := float64(tr) / float64(treads) * 2.0 * math.Pi
			cy := axleY + (wheelR-0.06)*math.Cos(ang)
			cz := axleZ + (wheelR-0.06)*math.Sin(ang)
			mdkcAddBeam(m.timberDark,
				mdkcVec3{wx - wheelW*0.5, cy, cz},
				mdkcVec3{wx + wheelW*0.5, cy, cz},
				0.18, 0.06)
		}
	}

	// Projecting wooden dormer housing on waterside (+Z) of roof
	dormerZ := 2.45
	dormerY := houseTopY + 0.65
	mdkcAddBox(m.timber, 0, dormerY, dormerZ, 1.55, 1.55, 1.75)
	mdkcAddPrism(m.shingle, 0, dormerY+0.72, dormerY+1.55, dormerZ+0.1, 1.25, 0.08, 4, math.Pi/4.0, true, false)

	// Cantilevered heavy oak jib beam & diagonal knee braces extending over the quay (+Z)
	jibStart := mdkcVec3{0, houseTopY + 0.35, 1.1}
	jibLen := 7.2 + rng.rangeF(-0.2, 0.3)
	jibTip := mdkcVec3{
		0,
		jibStart.y + jibLen*math.Sin(jibRad),
		jibStart.z + jibLen*math.Cos(jibRad),
	}
	// Main double oak jib beams
	for _, bx := range []float64{-0.22, 0.22} {
		mdkcAddBeam(m.timber,
			mdkcVec3{bx, jibStart.y, jibStart.z},
			mdkcVec3{bx, jibTip.y, jibTip.z},
			0.22, 0.36)
	}
	// Iron binding straps along jib beam
	for _, t := range []float64{0.32, 0.62, 0.90} {
		p := mdkcLerp3(jibStart, jibTip, t)
		mdkcAddBox(m.steelDark, 0, p.y, p.z, 0.72, 0.44, 0.16)
	}
	// Twin diagonal timber knee braces supporting the cantilevered jib from the house frame
	braceMid := mdkcLerp3(jibStart, jibTip, 0.56)
	for _, bx := range []float64{-0.42, 0.42} {
		mdkcAddBeam(m.timberDark, mdkcVec3{bx, houseBotY + 1.85, 2.55}, mdkcVec3{bx * 0.55, braceMid.y - 0.1, braceMid.z}, 0.24, 0.24)
	}
	// Upper tie beam from roof king-post to jib
	tiePt := mdkcLerp3(jibStart, jibTip, 0.72)
	mdkcAddBeam(m.timberDark, mdkcVec3{0, roofTopY - 1.35, 0.2}, tiePt, 0.22, 0.22)

	// Wooden sheave pulley at jib tip
	mdkcAddCylinder(m.timberDark,
		mdkcVec3{-0.16, jibTip.y - 0.12, jibTip.z + 0.12},
		mdkcVec3{0.16, jibTip.y - 0.12, jibTip.z + 0.12},
		0.34, 0.34, 14, true, true)
	mdkcAddCylinder(m.steelDark,
		mdkcVec3{-0.38, jibTip.y - 0.12, jibTip.z + 0.12},
		mdkcVec3{0.38, jibTip.y - 0.12, jibTip.z + 0.12},
		0.07, 0.07, 8, true, true)

	// Hemp hoist rope from windlass drum over jib tip pulley down to cargo sling
	ropeZ := jibTip.z + 0.42
	mdkcAddCylinder(m.rope, mdkcVec3{0, axleY + 0.28, axleZ + 0.1}, mdkcVec3{0, jibTip.y + 0.16, jibTip.z + 0.12}, 0.045, 0.045, 8, false, false)
	hookTopY := math.Max(2.6, jibTip.y-0.8-opts.Hoist*(jibTip.y-3.8))
	mdkcAddCylinder(m.rope, mdkcVec3{0, jibTip.y - 0.12, ropeZ}, mdkcVec3{0, hookTopY, ropeZ}, 0.045, 0.045, 8, false, false)

	// Wooden pulley block + forged iron hook
	mdkcAddBox(m.timberDark, 0, hookTopY-0.25, ropeZ, 0.34, 0.52, 0.26)
	mdkcAddCylinder(m.steelDark, mdkcVec3{0, hookTopY - 0.50, ropeZ}, mdkcVec3{0, hookTopY - 0.85, ropeZ}, 0.055, 0.055, 8, true, true)
	hookBotY := hookTopY - 0.95

	// Suspended oak merchant barrel / crate in hemp rope sling
	if opts.Cargo {
		barrelH := 1.25
		barrelR := 0.52
		barrelTopY := math.Max(1.45, hookBotY-0.65)
		barrelBotY := barrelTopY - barrelH
		// Bulged oak barrel (3 stacked frustums)
		midY := (barrelBotY + barrelTopY) * 0.5
		mdkcAddCylinder(m.cargo, mdkcVec3{0, barrelBotY, ropeZ}, mdkcVec3{0, midY, ropeZ}, barrelR*0.86, barrelR, 14, true, false)
		mdkcAddCylinder(m.cargo, mdkcVec3{0, midY, ropeZ}, mdkcVec3{0, barrelTopY, ropeZ}, barrelR, barrelR*0.86, 14, false, true)
		// Iron barrel hoops
		for _, hy := range []float64{barrelBotY + 0.18, barrelBotY + 0.42, barrelTopY - 0.42, barrelTopY - 0.18} {
			mdkcAddTorus(m.steelDark, mdkcVec3{0, hy, ropeZ}, mdkcVec3{0, 1, 0}, barrelR*0.95, 0.025, 16, 6)
		}
		// 4-strand hemp rope cargo sling cradling the barrel
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			px := barrelR * 0.92 * math.Cos(ang)
			pz := ropeZ + barrelR*0.92*math.Sin(ang)
			mdkcAddCylinder(m.rope, mdkcVec3{px, barrelBotY + 0.12, pz}, mdkcVec3{px, barrelTopY, pz}, 0.028, 0.028, 6, false, false)
			mdkcAddCylinder(m.rope, mdkcVec3{px, barrelTopY, pz}, mdkcVec3{0, hookBotY, ropeZ}, 0.028, 0.028, 6, false, false)
		}
	}

	// Medieval wrought-iron harbor oil lanterns when beacons enabled
	if opts.Beacons {
		// Hanging harbor lantern under jib dormer
		lPos := mdkcVec3{0.92, houseTopY - 0.25, 2.75}
		mdkcAddBeam(m.steelDark, mdkcVec3{0.75, houseTopY + 0.15, 2.35}, mdkcVec3{lPos.x, lPos.y + 0.35, lPos.z}, 0.05, 0.05)
		mdkcAddBox(m.steelDark, lPos.x, lPos.y+0.24, lPos.z, 0.26, 0.08, 0.26)
		mdkcAddBox(m.steelDark, lPos.x, lPos.y-0.22, lPos.z, 0.26, 0.08, 0.26)
		mdkcAddSphere(m.floodlight, lPos.x, lPos.y, lPos.z, 0.13, 8, 10)
	}

	return jibDeg
}

// --- Transform, Grounding, Materials & GLB Export ---

func mdkcComputeBounds(mats *mdkcMats) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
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
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mdkcScaleAndGround(mats *mdkcMats, targetW, targetD, targetH float64) {
	bMin, bMax, ok := mdkcComputeBounds(mats)
	if !ok {
		return
	}
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	setCount := 0
	scaleSum := 0.0
	if targetW > 0 {
		sx = targetW / curW
		setCount++
		scaleSum += sx
	}
	if targetH > 0 {
		sy = targetH / curH
		setCount++
		scaleSum += sy
	}
	if targetD > 0 {
		sz = targetD / curD
		setCount++
		scaleSum += sz
	}
	if setCount > 0 && setCount < 3 {
		avg := scaleSum / float64(setCount)
		if targetW == 0 {
			sx = avg
		}
		if targetH == 0 {
			sy = avg
		}
		if targetD == 0 {
			sz = avg
		}
	}

	// Ground so minY = 0 and scale positions + inverse-transpose normals
	minY := bMin[1]
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32(float64(p.Z) * sz),
			}
			n := sub.normals[i]
			nn := mdkcNorm3(mdkcVec3{
				x: float64(n.X) * invX,
				y: float64(n.Y) * invY,
				z: float64(n.Z) * invZ,
			})
			sub.normals[i] = mdkcV3(nn)
		}
	}
}

type mdkcMatSlot struct {
	name      string
	sub       *mdkcSubmesh
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

func mdkcBuild(opts mdkcOptions) (*scenemodel.Built, mdkcReport, error) {
	if !mdkcValidStyle(opts.Style) {
		return nil, mdkcReport{}, fmt.Errorf("gen mesh harborcrane: invalid style %q", opts.Style)
	}
	if opts.Trolley == 0 {
		opts.Trolley = mdkcDefaultTrolley
	}
	if opts.Hoist == 0 {
		opts.Hoist = mdkcDefaultHoist
	}

	rng := mdkcNewRNG(opts.Seed)
	mats := mdkcNewMats()

	var usedBoomAngle float64
	switch opts.Style {
	case "gantry":
		usedBoomAngle = mdkcBuildGantry(mats, opts, rng)
	case "jib":
		usedBoomAngle = mdkcBuildJib(mats, opts, rng)
	case "treadwheel":
		usedBoomAngle = mdkcBuildTreadwheel(mats, opts, rng)
	}

	mdkcScaleAndGround(mats, opts.Width, opts.Depth, opts.Height)

	// Style-authentic PBR palettes
	primaryCol := [3]float64{0.78, 0.19, 0.16}   // Industrial safety red (STS gantry)
	secondaryCol := [3]float64{0.90, 0.91, 0.93} // Aviation off-white stripe
	cargoColors := [][3]float64{
		{0.12, 0.36, 0.60}, // Maritime ocean blue
		{0.15, 0.44, 0.28}, // Port green
		{0.72, 0.32, 0.14}, // Rust orange
		{0.50, 0.16, 0.22}, // Shipping burgundy
	}
	cargoCol := cargoColors[rng.intn(len(cargoColors))]
	cargoRough := float32(0.50)
	cargoMetal := float32(0.22)

	switch opts.Style {
	case "jib":
		primaryCol = [3]float64{0.83, 0.61, 0.14}   // Harbor ochre-yellow painted steel
		secondaryCol = [3]float64{0.17, 0.30, 0.44} // Mid-century slate blue house
		cargoCol = [3]float64{0.46, 0.38, 0.28}     // Industrial timber/steel crate
		cargoRough = 0.68
		cargoMetal = 0.12
	case "treadwheel":
		cargoCol = [3]float64{0.48, 0.33, 0.19} // Oak merchant barrel
		cargoRough = 0.80
		cargoMetal = 0.0
	}

	slots := []mdkcMatSlot{
		{
			name:      "crane_paint_primary",
			sub:       mats.paintPrimary,
			color:     primaryCol,
			roughness: 0.42,
			metallic:  0.26,
		},
		{
			name:      "crane_paint_secondary",
			sub:       mats.paintSecondary,
			color:     secondaryCol,
			roughness: 0.46,
			metallic:  0.18,
		},
		{
			name:      "crane_steel_dark",
			sub:       mats.steelDark,
			color:     [3]float64{0.16, 0.18, 0.20},
			roughness: 0.48,
			metallic:  0.84,
		},
		{
			name:      "crane_steel_galv",
			sub:       mats.steelGalv,
			color:     [3]float64{0.55, 0.59, 0.63},
			roughness: 0.36,
			metallic:  0.78,
		},
		{
			name:      "crane_glass",
			sub:       mats.glass,
			color:     [3]float64{0.18, 0.34, 0.43},
			roughness: 0.08,
			metallic:  0.15,
		},
		{
			name:      "crane_cargo",
			sub:       mats.cargo,
			color:     cargoCol,
			roughness: cargoRough,
			metallic:  cargoMetal,
		},
		{
			name:      "crane_timber",
			sub:       mats.timber,
			color:     [3]float64{0.42, 0.30, 0.19},
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "crane_timber_dark",
			sub:       mats.timberDark,
			color:     [3]float64{0.25, 0.17, 0.11},
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "crane_shingle",
			sub:       mats.shingle,
			color:     [3]float64{0.29, 0.24, 0.21},
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "crane_rope",
			sub:       mats.rope,
			color:     [3]float64{0.66, 0.56, 0.39},
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "crane_hazard",
			sub:       mats.hazard,
			color:     [3]float64{0.88, 0.70, 0.10},
			roughness: 0.40,
			metallic:  0.16,
		},
		{
			name:      "crane_beacon",
			sub:       mats.beacon,
			color:     [3]float64{1.0, 0.16, 0.10},
			roughness: 0.15,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: 1.0 * mdkcBeaconEmissive,
				Y: 0.16 * mdkcBeaconEmissive,
				Z: 0.10 * mdkcBeaconEmissive,
			},
		},
		{
			name:      "crane_floodlight",
			sub:       mats.floodlight,
			color:     [3]float64{1.0, 0.94, 0.80},
			roughness: 0.14,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: 1.0 * mdkcFloodEmissive,
				Y: 0.94 * mdkcFloodEmissive,
				Z: 0.80 * mdkcFloodEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dockcrane")
	if err := root.AddChild(node); err != nil {
		return nil, mdkcReport{}, fmt.Errorf("gen mesh harborcrane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dockcrane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dockcrane",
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
	bMin, bMax, _ := mdkcComputeBounds(mats)
	bMin = mdkcCleanVec3(bMin)
	bMax = mdkcCleanVec3(bMax)

	rep := mdkcReport{
		Style:       opts.Style,
		Width:       bMax[0] - bMin[0],
		Depth:       bMax[2] - bMin[2],
		Height:      bMax[1] - bMin[1],
		BoomAngle:   usedBoomAngle,
		Trolley:     opts.Trolley,
		Hoist:       opts.Hoist,
		Cargo:       opts.Cargo,
		Beacons:     opts.Beacons,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mdkcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mdkcWriteGLB(outPath string, opts mdkcOptions) (mdkcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdkcReport{}, errors.New("gen mesh harborcrane: output path is required")
	}

	built, rep, err := mdkcBuild(opts)
	if err != nil {
		return mdkcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdkcReport{}, fmt.Errorf("gen mesh harborcrane: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mdkcReport{}, fmt.Errorf("gen mesh harborcrane: mkdir: %w", err)
	}
	if err := mdkcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdkcReport{}, fmt.Errorf("gen mesh harborcrane: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mdkcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdockcrane-*.tmp")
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
