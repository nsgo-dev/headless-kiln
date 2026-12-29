package meshma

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
	mmltkDefaultStyle = "llv"
	mmltkDefaultSeed  = int64(1)
)

var MeshmailtruckCommand = &clikit.Command{
	Name:    "meshmailtruck",
	Summary: "Generate procedural Grumman LLV postal mail truck, European royal-post panel van, and vintage parcel delivery van GLBs",
	Define:  mmltkDefine,
}

type mmltkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mmltkReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmltkResult struct {
	clikit.Result
	mmltkReport
}

func mmltkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmltkDefaultStyle, "mail truck `style`: llv, royal, or vintage")
	fs.Float64Var(&width, "width", 0, "vehicle body `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "vehicle body length/`depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "vehicle total `height` in meters (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: open curbside sliding door and rear cargo door to reveal mail trays and parcels")
	fs.BoolVar(&lit, "lit", false, "enable glowing headlights, red taillights, and amber roof beacon")
	fs.Int64Var(&seed, "seed", mmltkDefaultSeed, "deterministic PRNG `seed` for cargo and parcel layout")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mailtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mailtruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mmltkValidStyle(style) {
			return clikit.Usagef("-style must be llv, royal, or vintage, got %q", style)
		}

		if err := mmltkCheckDim("width", width); err != nil {
			return err
		}
		if err := mmltkCheckDim("depth", depth); err != nil {
			return err
		}
		if err := mmltkCheckDim("height", height); err != nil {
			return err
		}

		opts := mmltkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mmltkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmltkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmailtruck"},
			mmltkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%v, lit=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmltkValidStyle(s string) bool {
	switch s {
	case "llv", "royal", "vintage":
		return true
	default:
		return false
	}
}

func mmltkCheckDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	return nil
}

func mmltkDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "royal":
		return 2.04, 5.10, 2.52
	case "vintage":
		return 2.08, 4.85, 2.38
	default: // llv
		return 1.92, 4.46, 2.16
	}
}

// mmltkRNG is a deterministic splitmix64 PRNG.
type mmltkRNG struct {
	state uint64
}

func mmltkNewRNG(seed int64) *mmltkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mmltkRNG{state: s}
}

func (r *mmltkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmltkRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mmltkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mmltkRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mmltkVec3 struct {
	x, y, z float64
}

func mmltkSub3(a, b mmltkVec3) mmltkVec3 {
	return mmltkVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mmltkCross3(a, b mmltkVec3) mmltkVec3 {
	return mmltkVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mmltkDot3(a, b mmltkVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mmltkLen3(v mmltkVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mmltkNorm3(v mmltkVec3) mmltkVec3 {
	l := mmltkLen3(v)
	if l < 1e-12 {
		return mmltkVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mmltkVec3{v.x * inv, v.y * inv, v.z * inv}
}

// mmltkSub accumulates indexed triangle geometry for one material submesh.
type mmltkSub struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmltkSub) addVert(p, n mmltkVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mmltkNorm3(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmltkSub) addTri(a, b, c mmltkVec3, uvA, uvB, uvC [2]float64) {
	n := mmltkCross3(mmltkSub3(b, a), mmltkSub3(c, a))
	if mmltkLen3(n) < 1e-11 {
		return
	}
	nn := mmltkNorm3(n)
	i0 := s.addVert(a, nn, uvA[0], uvA[1])
	i1 := s.addVert(b, nn, uvB[0], uvB[1])
	i2 := s.addVert(c, nn, uvC[0], uvC[1])
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mmltkSub) addTriOriented(a, b, c, outDir mmltkVec3, uvA, uvB, uvC [2]float64) {
	n := mmltkCross3(mmltkSub3(b, a), mmltkSub3(c, a))
	if mmltkLen3(n) < 1e-11 {
		return
	}
	if mmltkDot3(n, outDir) < 0 {
		b, c = c, b
		uvB, uvC = uvC, uvB
		n = mmltkVec3{-n.x, -n.y, -n.z}
	}
	nn := mmltkNorm3(n)
	i0 := s.addVert(a, nn, uvA[0], uvA[1])
	i1 := s.addVert(b, nn, uvB[0], uvB[1])
	i2 := s.addVert(c, nn, uvC[0], uvC[1])
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mmltkSub) addQuad(a, b, c, d mmltkVec3, uScale, vScale float64) {
	n := mmltkCross3(mmltkSub3(b, a), mmltkSub3(c, a))
	if mmltkLen3(n) < 1e-11 {
		n = mmltkCross3(mmltkSub3(c, a), mmltkSub3(d, a))
		if mmltkLen3(n) < 1e-11 {
			return
		}
	}
	nn := mmltkNorm3(n)
	i0 := s.addVert(a, nn, 0, 0)
	i1 := s.addVert(b, nn, uScale, 0)
	i2 := s.addVert(c, nn, uScale, vScale)
	i3 := s.addVert(d, nn, 0, vScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (s *mmltkSub) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(
		mmltkVec3{x0, y0, z1}, mmltkVec3{x1, y0, z1},
		mmltkVec3{x1, y1, z1}, mmltkVec3{x0, y1, z1}, sx, sy)
	// -Z back
	s.addQuad(
		mmltkVec3{x1, y0, z0}, mmltkVec3{x0, y0, z0},
		mmltkVec3{x0, y1, z0}, mmltkVec3{x1, y1, z0}, sx, sy)
	// +X left
	s.addQuad(
		mmltkVec3{x1, y0, z1}, mmltkVec3{x1, y0, z0},
		mmltkVec3{x1, y1, z0}, mmltkVec3{x1, y1, z1}, sz, sy)
	// -X right
	s.addQuad(
		mmltkVec3{x0, y0, z0}, mmltkVec3{x0, y0, z1},
		mmltkVec3{x0, y1, z1}, mmltkVec3{x0, y1, z0}, sz, sy)
	// +Y top
	s.addQuad(
		mmltkVec3{x0, y1, z1}, mmltkVec3{x1, y1, z1},
		mmltkVec3{x1, y1, z0}, mmltkVec3{x0, y1, z0}, sx, sz)
	// -Y bottom
	s.addQuad(
		mmltkVec3{x0, y0, z0}, mmltkVec3{x1, y0, z0},
		mmltkVec3{x1, y0, z1}, mmltkVec3{x0, y0, z1}, sx, sz)
}

// addBoxBounds adds an axis-aligned box spanning [x0..x1] x [y0..y1] x [z0..z1].
func (s *mmltkSub) addBoxBounds(x0, x1, y0, y1, z0, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	s.addBox((x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5, x1-x0, y1-y0, z1-z0)
}

// addBoxRotY adds a box centered at (cx, cy, cz) rotated around Y by angleRad.
func (s *mmltkSub) addBoxRotY(cx, cy, cz, sx, sy, sz, angleRad float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	co, si := math.Cos(angleRad), math.Sin(angleRad)
	xform := func(lx, ly, lz float64) mmltkVec3 {
		return mmltkVec3{
			x: cx + lx*co + lz*si,
			y: cy + ly,
			z: cz - lx*si + lz*co,
		}
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p := [8]mmltkVec3{
		xform(-hx, -hy, -hz), // 0
		xform(+hx, -hy, -hz), // 1
		xform(+hx, +hy, -hz), // 2
		xform(-hx, +hy, -hz), // 3
		xform(-hx, -hy, +hz), // 4
		xform(+hx, -hy, +hz), // 5
		xform(+hx, +hy, +hz), // 6
		xform(-hx, +hy, +hz), // 7
	}
	s.addQuad(p[4], p[5], p[6], p[7], sx, sy) // +Z
	s.addQuad(p[1], p[0], p[3], p[2], sx, sy) // -Z
	s.addQuad(p[5], p[1], p[2], p[6], sz, sy) // +X
	s.addQuad(p[0], p[4], p[7], p[3], sz, sy) // -X
	s.addQuad(p[7], p[6], p[2], p[3], sx, sz) // +Y
	s.addQuad(p[0], p[1], p[5], p[4], sx, sz) // -Y
}

// addBoxRotX adds a box centered at (cx, cy, cz) rotated around X by angleRad.
func (s *mmltkSub) addBoxRotX(cx, cy, cz, sx, sy, sz, angleRad float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	co, si := math.Cos(angleRad), math.Sin(angleRad)
	xform := func(lx, ly, lz float64) mmltkVec3 {
		return mmltkVec3{
			x: cx + lx,
			y: cy + ly*co - lz*si,
			z: cz + ly*si + lz*co,
		}
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p := [8]mmltkVec3{
		xform(-hx, -hy, -hz), // 0
		xform(+hx, -hy, -hz), // 1
		xform(+hx, +hy, -hz), // 2
		xform(-hx, +hy, -hz), // 3
		xform(-hx, -hy, +hz), // 4
		xform(+hx, -hy, +hz), // 5
		xform(+hx, +hy, +hz), // 6
		xform(-hx, +hy, +hz), // 7
	}
	s.addQuad(p[4], p[5], p[6], p[7], sx, sy) // +Z
	s.addQuad(p[1], p[0], p[3], p[2], sx, sy) // -Z
	s.addQuad(p[5], p[1], p[2], p[6], sz, sy) // +X
	s.addQuad(p[0], p[4], p[7], p[3], sz, sy) // -X
	s.addQuad(p[7], p[6], p[2], p[3], sx, sz) // +Y
	s.addQuad(p[0], p[1], p[5], p[4], sx, sz) // -Y
}

// addPrismX extrudes a convex 2D polygon in the (z, y) plane along X from x0 to x1.
func (s *mmltkSub) addPrismX(x0, x1 float64, zyPts [][2]float64) {
	n := len(zyPts)
	if n < 3 || math.Abs(x1-x0) < 1e-6 {
		return
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	// Compute centroid and signed area in (z, y).
	var area, cz, cy float64
	for i := 0; i < n; i++ {
		p0 := zyPts[i]
		p1 := zyPts[(i+1)%n]
		area += p0[0]*p1[1] - p1[0]*p0[1]
		cz += p0[0]
		cy += p0[1]
	}
	cz /= float64(n)
	cy /= float64(n)
	pts := make([][2]float64, n)
	copy(pts, zyPts)
	if area < 0 {
		for i := 0; i < n/2; i++ {
			pts[i], pts[n-1-i] = pts[n-1-i], pts[i]
		}
	}

	// End caps at x0 (-X) and x1 (+X) via centroid fan.
	c0 := mmltkVec3{x0, cy, cz}
	c1 := mmltkVec3{x1, cy, cz}
	for i := 0; i < n; i++ {
		pA := pts[i]
		pB := pts[(i+1)%n]
		a0 := mmltkVec3{x0, pA[1], pA[0]}
		b0 := mmltkVec3{x0, pB[1], pB[0]}
		s.addTriOriented(c0, a0, b0, mmltkVec3{-1, 0, 0},
			[2]float64{cz, cy}, [2]float64{pA[0], pA[1]}, [2]float64{pB[0], pB[1]})

		a1 := mmltkVec3{x1, pA[1], pA[0]}
		b1 := mmltkVec3{x1, pB[1], pB[0]}
		s.addTriOriented(c1, a1, b1, mmltkVec3{1, 0, 0},
			[2]float64{cz, cy}, [2]float64{pA[0], pA[1]}, [2]float64{pB[0], pB[1]})

		// Perimeter quad along X.
		dz := pB[0] - pA[0]
		dy := pB[1] - pA[1]
		// Since pts are CCW in (z, y), outward normal in (z, y) is (dy, -dz) -> (0, -dz, dy).
		outN := mmltkNorm3(mmltkVec3{0, -dz, dy})
		segLen := math.Hypot(dz, dy)
		if segLen < 1e-7 {
			continue
		}
		s.addTriOriented(a0, a1, b1, outN, [2]float64{0, 0}, [2]float64{x1 - x0, 0}, [2]float64{x1 - x0, segLen})
		s.addTriOriented(a0, b1, b0, outN, [2]float64{0, 0}, [2]float64{x1 - x0, segLen}, [2]float64{0, segLen})
	}
}

// addCylinderX adds a capped cylinder aligned with the X axis.
func (s *mmltkSub) addCylinderX(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 1e-6 || length <= 1e-6 || segs < 3 {
		return
	}
	hx := length * 0.5
	x0, x1 := cx-hx, cx+hx
	c0 := mmltkVec3{x0, cy, cz}
	c1 := mmltkVec3{x1, cy, cz}
	for i := 0; i < segs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		yA, zA := cy+radius*math.Cos(t0), cz+radius*math.Sin(t0)
		yB, zB := cy+radius*math.Cos(t1), cz+radius*math.Sin(t1)
		nA := mmltkVec3{0, math.Cos(t0), math.Sin(t0)}
		nB := mmltkVec3{0, math.Cos(t1), math.Sin(t1)}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Smooth barrel quad
		v0 := s.addVert(mmltkVec3{x0, yA, zA}, nA, u0, 0)
		v1 := s.addVert(mmltkVec3{x1, yA, zA}, nA, u0, 1)
		v2 := s.addVert(mmltkVec3{x1, yB, zB}, nB, u1, 1)
		v3 := s.addVert(mmltkVec3{x0, yB, zB}, nB, u1, 0)
		// Verify outward winding for barrel
		midN := mmltkVec3{0, math.Cos((t0 + t1) * 0.5), math.Sin((t0 + t1) * 0.5)}
		e1 := mmltkSub3(mmltkVec3{x1, yA, zA}, mmltkVec3{x0, yA, zA})
		e2 := mmltkSub3(mmltkVec3{x1, yB, zB}, mmltkVec3{x0, yA, zA})
		if mmltkDot3(mmltkCross3(e1, e2), midN) >= 0 {
			s.indices = append(s.indices, v0, v1, v2, v0, v2, v3)
		} else {
			s.indices = append(s.indices, v0, v2, v1, v0, v3, v2)
		}

		// Caps
		s.addTriOriented(c0, mmltkVec3{x0, yA, zA}, mmltkVec3{x0, yB, zB}, mmltkVec3{-1, 0, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
		s.addTriOriented(c1, mmltkVec3{x1, yA, zA}, mmltkVec3{x1, yB, zB}, mmltkVec3{1, 0, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
	}
}

// addCylinderY adds a capped cylinder aligned with the Y axis.
func (s *mmltkSub) addCylinderY(cx, cy, cz, radius, height float64, segs int) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 3 {
		return
	}
	hy := height * 0.5
	y0, y1 := cy-hy, cy+hy
	c0 := mmltkVec3{cx, y0, cz}
	c1 := mmltkVec3{cx, y1, cz}
	for i := 0; i < segs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		xA, zA := cx+radius*math.Cos(t0), cz+radius*math.Sin(t0)
		xB, zB := cx+radius*math.Cos(t1), cz+radius*math.Sin(t1)
		nA := mmltkVec3{math.Cos(t0), 0, math.Sin(t0)}
		nB := mmltkVec3{math.Cos(t1), 0, math.Sin(t1)}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v0 := s.addVert(mmltkVec3{xA, y0, zA}, nA, u0, 0)
		v1 := s.addVert(mmltkVec3{xA, y1, zA}, nA, u0, 1)
		v2 := s.addVert(mmltkVec3{xB, y1, zB}, nB, u1, 1)
		v3 := s.addVert(mmltkVec3{xB, y0, zB}, nB, u1, 0)
		midN := mmltkVec3{math.Cos((t0 + t1) * 0.5), 0, math.Sin((t0 + t1) * 0.5)}
		e1 := mmltkSub3(mmltkVec3{xA, y1, zA}, mmltkVec3{xA, y0, zA})
		e2 := mmltkSub3(mmltkVec3{xB, y1, zB}, mmltkVec3{xA, y0, zA})
		if mmltkDot3(mmltkCross3(e1, e2), midN) >= 0 {
			s.indices = append(s.indices, v0, v1, v2, v0, v2, v3)
		} else {
			s.indices = append(s.indices, v0, v2, v1, v0, v3, v2)
		}

		s.addTriOriented(c0, mmltkVec3{xA, y0, zA}, mmltkVec3{xB, y0, zB}, mmltkVec3{0, -1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
		s.addTriOriented(c1, mmltkVec3{xA, y1, zA}, mmltkVec3{xB, y1, zB}, mmltkVec3{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
	}
}

// addCylinderZ adds a capped cylinder aligned with the Z axis.
func (s *mmltkSub) addCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 1e-6 || length <= 1e-6 || segs < 3 {
		return
	}
	hz := length * 0.5
	z0, z1 := cz-hz, cz+hz
	c0 := mmltkVec3{cx, cy, z0}
	c1 := mmltkVec3{cx, cy, z1}
	for i := 0; i < segs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		xA, yA := cx+radius*math.Cos(t0), cy+radius*math.Sin(t0)
		xB, yB := cx+radius*math.Cos(t1), cy+radius*math.Sin(t1)
		nA := mmltkVec3{math.Cos(t0), math.Sin(t0), 0}
		nB := mmltkVec3{math.Cos(t1), math.Sin(t1), 0}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v0 := s.addVert(mmltkVec3{xA, yA, z0}, nA, u0, 0)
		v1 := s.addVert(mmltkVec3{xA, yA, z1}, nA, u0, 1)
		v2 := s.addVert(mmltkVec3{xB, yB, z1}, nB, u1, 1)
		v3 := s.addVert(mmltkVec3{xB, yB, z0}, nB, u1, 0)
		midN := mmltkVec3{math.Cos((t0 + t1) * 0.5), math.Sin((t0 + t1) * 0.5), 0}
		e1 := mmltkSub3(mmltkVec3{xA, yA, z1}, mmltkVec3{xA, yA, z0})
		e2 := mmltkSub3(mmltkVec3{xB, yB, z1}, mmltkVec3{xA, yA, z0})
		if mmltkDot3(mmltkCross3(e1, e2), midN) >= 0 {
			s.indices = append(s.indices, v0, v1, v2, v0, v2, v3)
		} else {
			s.indices = append(s.indices, v0, v2, v1, v0, v3, v2)
		}

		s.addTriOriented(c0, mmltkVec3{xA, yA, z0}, mmltkVec3{xB, yB, z0}, mmltkVec3{0, 0, -1},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
		s.addTriOriented(c1, mmltkVec3{xA, yA, z1}, mmltkVec3{xB, yB, z1}, mmltkVec3{0, 0, 1},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
			[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
	}
}

// addDomeY adds an upper hemisphere dome centered at (cx, cy, cz) with radii (rx, ry, rz).
func (s *mmltkSub) addDomeY(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 3 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for i := 0; i < segs; i++ {
			th0 := 2 * math.Pi * float64(i) / float64(segs)
			th1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p00 := mmltkVec3{cx + rx*cp0*math.Cos(th0), cy + ry*sp0, cz + rz*cp0*math.Sin(th0)}
			p10 := mmltkVec3{cx + rx*cp0*math.Cos(th1), cy + ry*sp0, cz + rz*cp0*math.Sin(th1)}
			p11 := mmltkVec3{cx + rx*cp1*math.Cos(th1), cy + ry*sp1, cz + rz*cp1*math.Sin(th1)}
			p01 := mmltkVec3{cx + rx*cp1*math.Cos(th0), cy + ry*sp1, cz + rz*cp1*math.Sin(th0)}

			midDir := mmltkNorm3(mmltkVec3{
				(p00.x+p10.x+p11.x+p01.x)*0.25 - cx,
				(p00.y+p10.y+p11.y+p01.y)*0.25 - cy,
				(p00.z+p10.z+p11.z+p01.z)*0.25 - cz,
			})
			u0, u1 := float64(i)/float64(segs), float64(i+1)/float64(segs)
			v0, v1 := float64(r)/float64(rings), float64(r+1)/float64(rings)
			s.addTriOriented(p00, p10, p11, midDir, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			if r < rings-1 {
				s.addTriOriented(p00, p11, p01, midDir, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

type mmltkMeshSet struct {
	body      *mmltkSub
	liveryPri *mmltkSub
	liveryAcc *mmltkSub
	rubber    *mmltkSub
	metal     *mmltkSub
	chrome    *mmltkSub
	glass     *mmltkSub
	interior  *mmltkSub
	mailTote  *mmltkSub
	parcel    *mmltkSub
	headlight *mmltkSub
	taillight *mmltkSub
	beacon    *mmltkSub
}

func mmltkNewMeshSet() *mmltkMeshSet {
	return &mmltkMeshSet{
		body:      &mmltkSub{},
		liveryPri: &mmltkSub{},
		liveryAcc: &mmltkSub{},
		rubber:    &mmltkSub{},
		metal:     &mmltkSub{},
		chrome:    &mmltkSub{},
		glass:     &mmltkSub{},
		interior:  &mmltkSub{},
		mailTote:  &mmltkSub{},
		parcel:    &mmltkSub{},
		headlight: &mmltkSub{},
		taillight: &mmltkSub{},
		beacon:    &mmltkSub{},
	}
}

func (ms *mmltkMeshSet) allSubs() []*mmltkSub {
	return []*mmltkSub{
		ms.body, ms.liveryPri, ms.liveryAcc, ms.rubber, ms.metal,
		ms.chrome, ms.glass, ms.interior, ms.mailTote, ms.parcel,
		ms.headlight, ms.taillight, ms.beacon,
	}
}

type mmltkPalette struct {
	bodyCol   [3]float32
	bodyRough float32
	bodyMetal float32
	priCol    [3]float32
	priRough  float32
	priMetal  float32
	accCol    [3]float32
	accRough  float32
	accMetal  float32
}

func mmltkStylePalette(style string) mmltkPalette {
	switch style {
	case "royal":
		return mmltkPalette{
			bodyCol:   [3]float32{0.76, 0.10, 0.12}, // Classic Royal-Post crimson red
			bodyRough: 0.30,
			bodyMetal: 0.16,
			priCol:    [3]float32{0.93, 0.76, 0.12}, // Postal gold-yellow livery band
			priRough:  0.34,
			priMetal:  0.12,
			accCol:    [3]float32{0.94, 0.94, 0.95}, // Crisp white trim / badge plate
			accRough:  0.38,
			accMetal:  0.08,
		}
	case "vintage":
		return mmltkPalette{
			bodyCol:   [3]float32{0.90, 0.87, 0.78}, // Vintage warm cream upper body
			bodyRough: 0.38,
			bodyMetal: 0.10,
			priCol:    [3]float32{0.14, 0.24, 0.42}, // Retro postal navy lower body & fenders
			priRough:  0.36,
			priMetal:  0.14,
			accCol:    [3]float32{0.64, 0.16, 0.16}, // Vintage crimson pinstripe
			accRough:  0.36,
			accMetal:  0.10,
		}
	default: // llv
		return mmltkPalette{
			bodyCol:   [3]float32{0.93, 0.94, 0.95}, // Iconic postal white aluminum
			bodyRough: 0.36,
			bodyMetal: 0.12,
			priCol:    [3]float32{0.09, 0.22, 0.56}, // Royal-blue beltline stripe
			priRough:  0.34,
			priMetal:  0.10,
			accCol:    [3]float32{0.78, 0.13, 0.16}, // Crimson-red lower stripe
			accRough:  0.34,
			accMetal:  0.10,
		}
	}
}

// mmltkAddWheel builds a grounded tire, rim, hubcap, and lug bolts centered at (cx, wheelR, cz).
func mmltkAddWheel(ms *mmltkMeshSet, cx, wheelR, cz, tireW float64, chromeHubcap bool) {
	// Main rubber tire
	ms.rubber.addCylinderX(cx, wheelR, cz, wheelR, tireW, 20)
	// Slightly narrower inner tread lip for crisp silhouette
	ms.rubber.addCylinderX(cx, wheelR, cz, wheelR*0.97, tireW*1.04, 20)
	// Steel wheel rim
	rimR := wheelR * 0.60
	ms.metal.addCylinderX(cx, wheelR, cz, rimR, tireW*1.06, 16)
	// Center hubcap
	hubSub := ms.metal
	if chromeHubcap {
		hubSub = ms.chrome
	}
	hubR := wheelR * 0.32
	if chromeHubcap {
		hubR = wheelR * 0.42
	}
	sign := 1.0
	if cx < 0 {
		sign = -1.0
	}
	hubX := cx + sign*(tireW*0.52)
	hubSub.addCylinderX(hubX, wheelR, cz, hubR, tireW*0.14, 14)
	// Lug nut ring
	for i := 0; i < 5; i++ {
		ang := 2 * math.Pi * float64(i) / 5.0
		ly := wheelR + rimR*0.72*math.Cos(ang)
		lz := cz + rimR*0.72*math.Sin(ang)
		ms.chrome.addCylinderX(cx+sign*(tireW*0.54), ly, lz, wheelR*0.04, tireW*0.06, 6)
	}
}

// mmltkAddChassis adds frame rails, axles, differential, exhaust pipe, and wheel wells.
func mmltkAddChassis(ms *mmltkMeshSet, w, d, floorY, wheelR, frontZ, rearZ, frontTrackX, rearTrackX float64) {
	// Longitudinal steel frame rails
	railY := floorY - 0.08
	if railY < wheelR*0.55 {
		railY = wheelR * 0.55
	}
	for _, sx := range []float64{-1, 1} {
		ms.interior.addBox(sx*w*0.26, railY, 0, 0.10, 0.12, d*0.86)
	}
	// Crossmembers
	for _, z := range []float64{rearZ, 0, frontZ} {
		ms.interior.addBox(0, railY, z, w*0.56, 0.10, 0.10)
	}
	// Axles & rear differential pumpkin
	ms.metal.addCylinderX(0, wheelR, frontZ, wheelR*0.11, frontTrackX*2.0, 10)
	ms.metal.addCylinderX(0, wheelR, rearZ, wheelR*0.12, rearTrackX*2.0, 10)
	ms.interior.addCylinderZ(0, wheelR, rearZ, wheelR*0.26, 0.24, 10)
	// Tailpipe exiting rear-left (+X)
	ms.metal.addCylinderZ(w*0.30, floorY-0.12, -d*0.44, 0.032, d*0.20, 8)
}

// mmltkAddCabInterior builds the driver seat, steering wheel, dashboard, and mail sorting tray.
func mmltkAddCabInterior(ms *mmltkMeshSet, w, floorY, cabZ0, cabZ1, beltY float64, rhd bool) {
	dashZ := cabZ1 - 0.22
	// Dashboard
	ms.interior.addBox(0, floorY+0.56, dashZ, w*0.86, 0.24, 0.34)
	// Instrument binnacle
	driverX := -w * 0.24
	if !rhd {
		driverX = w * 0.24
	}
	ms.interior.addBox(driverX, floorY+0.70, dashZ+0.02, 0.34, 0.12, 0.22)
	// Steering column & wheel
	ms.metal.addBoxRotX(driverX, floorY+0.64, dashZ-0.18, 0.05, 0.05, 0.36, -0.45)
	ms.rubber.addCylinderZ(driverX, floorY+0.73, dashZ-0.34, 0.18, 0.035, 14)
	ms.interior.addCylinderZ(driverX, floorY+0.73, dashZ-0.34, 0.06, 0.045, 10)

	// Driver seat (cushion + backrest + pedestal)
	seatZ := cabZ0 + (cabZ1-cabZ0)*0.34
	ms.metal.addBox(driverX, floorY+0.20, seatZ, 0.24, 0.36, 0.24)
	ms.interior.addBox(driverX, floorY+0.42, seatZ, 0.44, 0.12, 0.44)
	ms.interior.addBox(driverX, floorY+0.74, seatZ-0.18, 0.42, 0.56, 0.11)

	// Mail sorting tray table on the opposite side of the cab (classic postal LLV/van feature)
	trayX := -driverX
	ms.metal.addBox(trayX, floorY+0.46, seatZ+0.08, 0.52, 0.05, 0.72)
	ms.metal.addBox(trayX, floorY+0.23, seatZ+0.08, 0.08, 0.44, 0.08)
	// One white postal letter tray sitting on the cab sorting table
	mmltkAddMailTote(ms, trayX, floorY+0.485, seatZ+0.08, 0.40, 0.18, 0.56, 0.04)

	// Bulkhead divider behind cab with center walk-through doorway
	bhW := w * 0.28
	bhH := (beltY - floorY) + 0.55
	ms.interior.addBox(-w*0.34, floorY+bhH*0.5, cabZ0, bhW, bhH, 0.06)
	ms.interior.addBox(w*0.34, floorY+bhH*0.5, cabZ0, bhW, bhH, 0.06)
}

// mmltkAddMailTote builds an open-top corrugated white plastic postal mail tote with mail stack inside.
func mmltkAddMailTote(ms *mmltkMeshSet, cx, baseY, cz, sx, sy, sz, rotY float64) {
	// Outer tote shell (slightly inset rim)
	ms.mailTote.addBoxRotY(cx, baseY+sy*0.5, cz, sx, sy, sz, rotY)
	// Top lip collar
	ms.mailTote.addBoxRotY(cx, baseY+sy-0.015, cz, sx+0.02, 0.03, sz+0.02, rotY)
	// Postal stripe label band on front/side
	ms.liveryPri.addBoxRotY(cx, baseY+sy*0.56, cz, sx+0.008, sy*0.18, sz*0.60, rotY)
	// Stacked letter envelopes peeking out slightly above the rim
	ms.body.addBoxRotY(cx, baseY+sy+0.022, cz, sx*0.80, 0.05, sz*0.82, rotY)
}

// mmltkAddParcel builds a taped kraft cardboard parcel box.
func mmltkAddParcel(ms *mmltkMeshSet, cx, baseY, cz, sx, sy, sz, rotY float64) {
	ms.parcel.addBoxRotY(cx, baseY+sy*0.5, cz, sx, sy, sz, rotY)
	// Packing tape strip & white shipping label on top
	ms.body.addBoxRotY(cx, baseY+sy+0.004, cz, sx*0.24, 0.006, sz*0.92, rotY)
	ms.mailTote.addBoxRotY(cx+sx*0.18, baseY+sy+0.006, cz, sx*0.24, 0.006, sz*0.26, rotY)
}

// mmltkAddCargoBay populates the cargo floor, interior side shelving, stacked mail totes, and cardboard parcels.
func mmltkAddCargoBay(ms *mmltkMeshSet, w, floorY, roofY, cargoZ0, cargoZ1 float64, open bool, rng *mmltkRNG) {
	innerW := w - 0.16
	cargoLen := cargoZ1 - cargoZ0
	if innerW <= 0.4 || cargoLen <= 0.4 {
		return
	}
	// Cargo floor liner
	ms.interior.addBox(0, floorY+0.015, (cargoZ0+cargoZ1)*0.5, innerW, 0.03, cargoLen)

	if !open {
		// Minimal interior silhouette when doors are closed
		return
	}

	// Side aluminum folding shelves on both interior walls
	shelfW := innerW * 0.27
	shelfY := floorY + (roofY-floorY)*0.48
	for _, sx := range []float64{-1, 1} {
		wallX := sx * (innerW*0.5 - shelfW*0.5 - 0.02)
		ms.metal.addBox(wallX, shelfY, (cargoZ0+cargoZ1)*0.5, shelfW, 0.035, cargoLen*0.86)
		// Shelf brackets
		for k := 0; k < 3; k++ {
			bz := cargoZ0 + cargoLen*(0.20+0.30*float64(k))
			ms.metal.addBox(sx*(innerW*0.5-0.05), shelfY-0.14, bz, 0.04, 0.26, 0.04)
		}
	}

	// Stacked white plastic mail totes along the left (+X) side and shelves
	toteCount := 3 + rng.intN(2)
	for i := 0; i < toteCount; i++ {
		tz := cargoZ0 + 0.34 + float64(i)*((cargoLen-0.68)/float64(toteCount))
		tx := innerW*0.5 - 0.28 + rng.rangeF(-0.03, 0.03)
		rot := rng.rangeF(-0.09, 0.09)
		mmltkAddMailTote(ms, tx, floorY+0.03, tz, 0.38, 0.24, 0.52, rot)
		// Second stacked tote on top
		if i%2 == 0 {
			mmltkAddMailTote(ms, tx+rng.rangeF(-0.02, 0.02), floorY+0.27, tz, 0.37, 0.22, 0.50, -rot*0.8)
		}
		// Tote on the upper shelf
		mmltkAddMailTote(ms, tx+0.02, shelfY+0.02, tz, 0.34, 0.21, 0.46, rng.rangeF(-0.08, 0.08))
	}

	// Cardboard parcel boxes along the right (-X) floor and center-rear aisle
	parcelCount := 4 + rng.intN(3)
	for i := 0; i < parcelCount; i++ {
		px := -innerW*0.26 + rng.rangeF(-0.10, 0.10)
		pz := cargoZ0 + 0.30 + float64(i)*((cargoLen-0.60)/float64(parcelCount))
		psx := rng.rangeF(0.28, 0.44)
		psy := rng.rangeF(0.22, 0.36)
		psz := rng.rangeF(0.28, 0.46)
		rot := rng.rangeF(-0.18, 0.18)
		mmltkAddParcel(ms, px, floorY+0.03, pz, psx, psy, psz, rot)
		if rng.float64() > 0.45 {
			mmltkAddParcel(ms, px+rng.rangeF(-0.03, 0.03), floorY+0.03+psy, pz, psx*0.82, psy*0.76, psz*0.82, -rot)
		}
	}

	// Extra parcel stack right near the rear opening so it is unmistakably visible from behind
	mmltkAddParcel(ms, -0.14, floorY+0.03, cargoZ0+0.34, 0.40, 0.32, 0.38, 0.08)
	mmltkAddParcel(ms, 0.16, floorY+0.03, cargoZ0+0.36, 0.34, 0.26, 0.34, -0.12)
	mmltkAddMailTote(ms, -0.12, floorY+0.35, cargoZ0+0.34, 0.36, 0.20, 0.44, -0.05)
}

// mmltkAddRoofBeacon adds a roof-mounted amber flasher beacon on a black base.
func mmltkAddRoofBeacon(ms *mmltkMeshSet, cx, roofY, cz, radius, height float64, lightbar bool) {
	if lightbar {
		// European low-profile dual-pod strobe bar
		ms.rubber.addBox(cx, roofY+0.025, cz, radius*5.2, 0.05, radius*1.8)
		ms.metal.addBox(cx, roofY+0.055, cz, radius*2.0, 0.04, radius*1.5)
		for _, sx := range []float64{-1, 1} {
			ms.beacon.addBox(cx+sx*radius*1.7, roofY+0.07, cz, radius*1.6, height*0.75, radius*1.45)
		}
		return
	}
	// Classic cylindrical beacon with dome
	ms.rubber.addCylinderY(cx, roofY+0.02, cz, radius*1.12, 0.04, 14)
	ms.beacon.addCylinderY(cx, roofY+0.04+height*0.35, cz, radius*0.92, height*0.70, 14)
	ms.beacon.addDomeY(cx, roofY+0.04+height*0.70, cz, radius*0.92, height*0.42, radius*0.92, 14, 5)
}

// mmltkBuildLLV builds the iconic boxy American Grumman LLV postal delivery truck.
func mmltkBuildLLV(ms *mmltkMeshSet, w, d, h float64, open bool, rng *mmltkRNG) {
	wheelR := math.Min(h*0.165, d*0.082)
	tireW := math.Min(w*0.125, 0.24)
	floorY := wheelR * 1.18
	beltY := floorY + (h-floorY)*0.40
	roofY := h - 0.14 // leave headroom for roof beacon

	zRear := -d * 0.5
	zFront := d * 0.5
	// LLV proportions: long boxy cargo bay, short steep-sloped nose
	zCargoFront := zFront - d*0.36
	zCabFront := zFront - d*0.17
	zDoorRear := zCargoFront - d*0.02
	zDoorFront := zCabFront - d*0.02

	// Wheels: famous Grumman LLV narrow front track!
	frontZ := zFront - d*0.21
	rearZ := zRear + d*0.25
	rearTrackX := w*0.5 - tireW*0.46
	frontTrackX := w*0.5 - tireW*0.86 // noticeably narrower front track
	for _, sx := range []float64{-1, 1} {
		mmltkAddWheel(ms, sx*frontTrackX, wheelR, frontZ, tireW, false)
		mmltkAddWheel(ms, sx*rearTrackX, wheelR, rearZ, tireW, false)
	}
	mmltkAddChassis(ms, w, d, floorY, wheelR, frontZ, rearZ, frontTrackX, rearTrackX)

	// Main cargo box shell (hollow so -open reveals interior cleanly)
	wallT := 0.07
	cargoZ0 := zRear + 0.08
	// Left (+X) full cargo side wall
	ms.body.addBoxBounds(w*0.5-wallT, w*0.5, floorY, roofY-0.06, cargoZ0, zCabFront-0.06)
	// Right (-X) cargo side wall (stops at sliding doorway rear jamb)
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, floorY, roofY-0.06, cargoZ0, zDoorRear)
	// Right (-X) upper header above sliding doorway
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, roofY-0.22, roofY-0.06, zDoorRear, zCabFront-0.06)
	// Right (-X) lower step sill under sliding doorway
	ms.metal.addBoxBounds(-w*0.5, -w*0.5+0.18, floorY-0.08, floorY+0.03, zDoorRear, zDoorFront)

	// Chamfered aluminum roof cap spanning cargo & cab
	roofPts := [][2]float64{
		{cargoZ0, roofY - 0.06},
		{zCabFront - 0.06, roofY - 0.06},
		{zCabFront - 0.14, roofY},
		{cargoZ0 + 0.06, roofY},
	}
	ms.body.addPrismX(-w*0.5+0.04, w*0.5-0.04, roofPts)
	// Roof side bevel trim strips
	for _, sx := range []float64{-1, 1} {
		ms.body.addBox(sx*(w*0.5-0.04), roofY-0.04, (cargoZ0+zCabFront-0.10)*0.5, 0.08, 0.07, (zCabFront-0.10)-cargoZ0)
	}

	// Tapered boxy Grumman LLV hood & steep sloped nose
	hoodW := w * 0.88
	hoodTopRear := beltY + 0.08
	hoodTopFront := floorY + (beltY-floorY)*0.82
	nosePts := [][2]float64{
		{zCabFront - 0.06, floorY},
		{zFront - 0.08, floorY + 0.04},
		{zFront - 0.10, hoodTopFront},
		{zCabFront - 0.06, hoodTopRear},
	}
	ms.body.addPrismX(-hoodW*0.5, hoodW*0.5, nosePts)

	// Sloped flat LLV windshield frame & tinted glass
	wsBotZ := zCabFront - 0.05
	wsTopZ := zCabFront - 0.22
	wsBotY := hoodTopRear - 0.02
	wsTopY := roofY - 0.06
	wsMidZ := (wsBotZ + wsTopZ) * 0.5
	wsMidY := (wsBotY + wsTopY) * 0.5
	wsLen := math.Hypot(wsBotZ-wsTopZ, wsTopY-wsBotY)
	wsAngle := math.Atan2(wsBotZ-wsTopZ, wsTopY-wsBotY)
	// Rubber windshield gasket
	ms.rubber.addBoxRotX(0, wsMidY, wsMidZ, w*0.90, wsLen, 0.06, -wsAngle)
	// Tinted windshield glass
	ms.glass.addBoxRotX(0, wsMidY, wsMidZ+0.015, w*0.82, wsLen*0.86, 0.04, -wsAngle)
	// A-pillars
	for _, sx := range []float64{-1, 1} {
		ms.body.addBoxRotX(sx*(w*0.46), wsMidY, wsMidZ, 0.09, wsLen+0.04, 0.08, -wsAngle)
	}
	// Twin windshield wipers
	for _, wx := range []float64{-w * 0.20, w * 0.16} {
		ms.rubber.addBoxRotX(wx, wsBotY+0.14, wsBotZ-0.01, 0.025, 0.34, 0.02, -wsAngle)
	}

	// Left (+X) driver-side window (recessed into cab wall)
	winZ0 := zDoorRear + 0.06
	winZ1 := zDoorFront - 0.04
	ms.rubber.addBox(w*0.5+0.005, (beltY+roofY-0.14)*0.5, (winZ0+winZ1)*0.5, 0.03, (roofY-0.14-beltY)*0.84, winZ1-winZ0)
	ms.glass.addBox(w*0.5+0.014, (beltY+roofY-0.14)*0.5, (winZ0+winZ1)*0.5, 0.02, (roofY-0.14-beltY)*0.76, (winZ1-winZ0)*0.88)

	// Curbside (-X) sliding door + exterior aluminum slide track
	doorLen := zDoorFront - zDoorRear
	doorSlide := 0.0
	if open {
		doorSlide = -doorLen * 0.84
	}
	doorCenterZ := (zDoorRear+zDoorFront)*0.5 + doorSlide
	doorX := -w*0.5 - 0.015
	if open {
		doorX = -w*0.5 - 0.045 // pops slightly outward onto the exterior rail
	}
	// Lower door panel
	ms.body.addBox(doorX, (floorY+beltY)*0.5+0.02, doorCenterZ, 0.055, beltY-floorY, doorLen*0.96)
	// Door window frame & glass
	doorWinH := (roofY - 0.18) - beltY
	ms.rubber.addBox(doorX, beltY+doorWinH*0.5, doorCenterZ, 0.05, doorWinH, doorLen*0.92)
	ms.glass.addBox(doorX-0.012, beltY+doorWinH*0.5, doorCenterZ, 0.03, doorWinH*0.80, doorLen*0.78)
	// Door livery stripes moving with the door
	ms.liveryPri.addBox(doorX-0.028, beltY-0.07, doorCenterZ, 0.012, 0.11, doorLen*0.95)
	ms.liveryAcc.addBox(doorX-0.028, beltY-0.16, doorCenterZ, 0.012, 0.045, doorLen*0.95)
	// Door handle
	ms.rubber.addBox(doorX-0.038, beltY-0.10, doorCenterZ+doorLen*0.34, 0.03, 0.05, 0.12)
	// Exterior brushed aluminum slide rail along right side
	ms.metal.addBox(-w*0.5-0.022, beltY-0.02, zDoorRear-doorLen*0.48, 0.035, 0.055, doorLen*1.05)

	// Iconic royal-blue and crimson-red beltline livery stripes
	stripeZ0 := cargoZ0 + 0.02
	// Left side (+X) full stripe
	ms.liveryPri.addBox(w*0.5+0.008, beltY-0.07, (stripeZ0+zCabFront-0.06)*0.5, 0.014, 0.11, (zCabFront-0.06)-stripeZ0)
	ms.liveryAcc.addBox(w*0.5+0.008, beltY-0.16, (stripeZ0+zCabFront-0.06)*0.5, 0.014, 0.045, (zCabFront-0.06)-stripeZ0)
	// Right side (-X) stripe behind doorway
	ms.liveryPri.addBox(-w*0.5-0.008, beltY-0.07, (stripeZ0+zDoorRear)*0.5, 0.014, 0.11, zDoorRear-stripeZ0)
	ms.liveryAcc.addBox(-w*0.5-0.008, beltY-0.16, (stripeZ0+zDoorRear)*0.5, 0.014, 0.045, zDoorRear-stripeZ0)
	// Side postal emblem plaque
	for _, sx := range []float64{-1, 1} {
		ms.liveryPri.addBox(sx*(w*0.5+0.010), beltY+0.28, (cargoZ0+zDoorRear)*0.5, 0.014, 0.24, 0.42)
		ms.body.addBox(sx*(w*0.5+0.014), beltY+0.28, (cargoZ0+zDoorRear)*0.5, 0.010, 0.14, 0.26)
	}

	// Rear frame & corrugated brushed-aluminum roll-up cargo door
	rearOpenW := w * 0.78
	rearOpenH := (roofY - 0.12) - floorY
	// Left & right rear corner pillars
	pillarW := (w - rearOpenW) * 0.5
	for _, sx := range []float64{-1, 1} {
		ms.body.addBox(sx*(w*0.5-pillarW*0.5), floorY+rearOpenH*0.5, cargoZ0, pillarW, rearOpenH, 0.12)
	}
	// Rear header above shutter
	ms.body.addBox(0, roofY-0.09, cargoZ0, w, 0.14, 0.12)
	// Roll-up shutter slats
	shutterRatio := 1.0
	if open {
		shutterRatio = 0.22 // rolled up into top of cargo bay
	}
	shutterH := rearOpenH * shutterRatio
	shutterBotY := (roofY - 0.12) - shutterH
	slats := 10
	if open {
		slats = 3
	}
	slatH := shutterH / float64(slats)
	for i := 0; i < slats; i++ {
		sy := shutterBotY + (float64(i)+0.5)*slatH
		ms.metal.addBox(0, sy, cargoZ0-0.02, rearOpenW, slatH*0.86, 0.045)
	}
	// Bottom latch handle on shutter
	ms.rubber.addBox(0, shutterBotY+0.06, cargoZ0-0.05, 0.24, 0.05, 0.04)

	// Black molded rubber bumpers (front & rear) + rear step plate
	ms.rubber.addBox(0, floorY+0.02, zFront-0.03, hoodW+0.12, 0.18, 0.16)
	ms.rubber.addBox(0, floorY+0.02, zRear+0.04, w+0.06, 0.18, 0.14)
	ms.metal.addBox(0, floorY+0.115, zRear+0.03, w*0.76, 0.025, 0.13)

	// Black molded wheel arch flares
	for _, sx := range []float64{-1, 1} {
		ms.rubber.addBox(sx*(w*0.5+0.02), wheelR*1.58, rearZ, 0.07, 0.08, wheelR*2.25)
		ms.rubber.addBox(sx*(hoodW*0.5+0.02), wheelR*1.52, frontZ, 0.07, 0.08, wheelR*2.15)
	}

	// Front black slatted grille & headlights + amber turn signals
	grilleY := floorY + (hoodTopFront-floorY)*0.52
	ms.rubber.addBox(0, grilleY, zFront-0.08, hoodW*0.78, 0.28, 0.06)
	for i := -3; i <= 3; i++ {
		ms.metal.addBox(float64(i)*hoodW*0.075, grilleY, zFront-0.055, 0.025, 0.22, 0.03)
	}
	for _, sx := range []float64{-1, 1} {
		// Recessed headlights
		ms.rubber.addBox(sx*hoodW*0.36, grilleY+0.02, zFront-0.07, 0.22, 0.16, 0.05)
		ms.headlight.addBox(sx*hoodW*0.36, grilleY+0.02, zFront-0.045, 0.17, 0.12, 0.03)
		// Amber corner turn signals
		ms.beacon.addBox(sx*hoodW*0.44, grilleY-0.10, zFront-0.06, 0.10, 0.06, 0.04)
	}

	// Rear taillights & high-mount brake lamp
	for _, sx := range []float64{-1, 1} {
		ms.rubber.addBox(sx*(w*0.44), floorY+0.42, zRear+0.04, 0.12, 0.34, 0.05)
		ms.taillight.addBox(sx*(w*0.44), floorY+0.48, zRear+0.015, 0.08, 0.14, 0.03)
		ms.beacon.addBox(sx*(w*0.44), floorY+0.32, zRear+0.015, 0.08, 0.09, 0.03)
	}
	ms.taillight.addBox(0, roofY-0.06, zRear+0.02, 0.28, 0.055, 0.03)

	// Signature Grumman LLV pot-lid convex mirrors on front fenders + rectangular side mirrors
	for _, sx := range []float64{-1, 1} {
		// Pot-lid mirror stalk + convex round mirror at front corners
		ms.chrome.addCylinderY(sx*(hoodW*0.52), hoodTopFront+0.12, zFront-0.22, 0.016, 0.28, 8)
		ms.rubber.addCylinderZ(sx*(hoodW*0.56), hoodTopFront+0.25, zFront-0.19, 0.11, 0.035, 14)
		ms.glass.addCylinderZ(sx*(hoodW*0.56), hoodTopFront+0.25, zFront-0.21, 0.095, 0.018, 14)
		// Tall rectangular side mirror on cab A-pillar
		ms.chrome.addBox(sx*(w*0.5+0.08), beltY+0.22, zCabFront-0.18, 0.16, 0.025, 0.025)
		ms.chrome.addBox(sx*(w*0.5+0.08), beltY+0.50, zCabFront-0.18, 0.16, 0.025, 0.025)
		ms.rubber.addBox(sx*(w*0.5+0.15), beltY+0.36, zCabFront-0.20, 0.045, 0.32, 0.16)
		ms.glass.addBox(sx*(w*0.5+0.15), beltY+0.36, zCabFront-0.285, 0.02, 0.27, 0.02)
	}

	// Amber roof flasher beacon
	mmltkAddRoofBeacon(ms, 0, roofY, zCargoFront-0.25, 0.09, 0.13, false)

	// Interior cab (right-hand drive!) and cargo bay with mail totes & parcels
	mmltkAddCabInterior(ms, w, floorY, zCargoFront, zCabFront, beltY, true)
	mmltkAddCargoBay(ms, w, floorY, roofY-0.08, cargoZ0+0.06, zCargoFront-0.06, open, rng)
}

// mmltkBuildRoyal builds a European / British Royal-Post high-roof panel van.
func mmltkBuildRoyal(ms *mmltkMeshSet, w, d, h float64, open bool, rng *mmltkRNG) {
	wheelR := math.Min(h*0.155, d*0.078)
	tireW := math.Min(w*0.125, 0.25)
	floorY := wheelR * 1.15
	beltY := floorY + (h-floorY)*0.36
	midRoofY := floorY + (h-floorY)*0.76
	roofY := h - 0.14

	zRear := -d * 0.5
	zFront := d * 0.5
	zCabRear := zFront - d*0.38
	zWindshieldBot := zFront - d*0.18
	zWindshieldTop := zFront - d*0.30
	zSlideRear := zRear + d*0.28
	zSlideFront := zCabRear - 0.06

	frontZ := zFront - d*0.20
	rearZ := zRear + d*0.23
	trackX := w*0.5 - tireW*0.46
	for _, sx := range []float64{-1, 1} {
		mmltkAddWheel(ms, sx*trackX, wheelR, frontZ, tireW, false)
		mmltkAddWheel(ms, sx*trackX, wheelR, rearZ, tireW, false)
	}
	mmltkAddChassis(ms, w, d, floorY, wheelR, frontZ, rearZ, trackX, trackX)

	// Hollow cargo van side walls
	wallT := 0.075
	cargoZ0 := zRear + 0.08
	// Left (+X) continuous van side wall
	ms.body.addBoxBounds(w*0.5-wallT, w*0.5, floorY, midRoofY, cargoZ0, zWindshieldBot-0.04)
	// Right (-X) rear panel behind sliding cargo door
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, floorY, midRoofY, cargoZ0, zSlideRear)
	// Right (-X) cab door panel ahead of sliding cargo door
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, floorY, midRoofY, zSlideFront, zWindshieldBot-0.04)
	// Right (-X) upper header above sliding cargo door
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, midRoofY-0.16, midRoofY, zSlideRear, zSlideFront)

	// Signature European high-roof cap (tapered rounded top profile)
	highRoofPts := [][2]float64{
		{cargoZ0, midRoofY},
		{zWindshieldTop + 0.06, midRoofY},
		{zWindshieldTop - 0.24, roofY},
		{cargoZ0 + 0.14, roofY},
	}
	ms.body.addPrismX(-w*0.47, w*0.47, highRoofPts)
	// High-roof side chamfer skirts
	for _, sx := range []float64{-1, 1} {
		ms.body.addBox(sx*(w*0.48), (midRoofY+roofY)*0.5-0.04, (cargoZ0+zWindshieldTop-0.10)*0.5, 0.06, (roofY-midRoofY)*0.72, (zWindshieldTop-0.10)-cargoZ0)
	}

	// Rounded aerodynamic European hood & nose
	hoodPts := [][2]float64{
		{zWindshieldBot - 0.04, floorY},
		{zFront - 0.05, floorY + 0.06},
		{zFront - 0.08, floorY + (beltY-floorY)*0.78},
		{zFront - 0.24, beltY + 0.02},
		{zWindshieldBot - 0.04, beltY + 0.12},
	}
	ms.body.addPrismX(-w*0.48, w*0.48, hoodPts)

	// Raked European windshield
	wsBotY := beltY + 0.08
	wsTopY := midRoofY - 0.02
	wsMidZ := (zWindshieldBot + zWindshieldTop) * 0.5
	wsMidY := (wsBotY + wsTopY) * 0.5
	wsLen := math.Hypot(zWindshieldBot-zWindshieldTop, wsTopY-wsBotY)
	wsAngle := math.Atan2(zWindshieldBot-zWindshieldTop, wsTopY-wsBotY)
	ms.rubber.addBoxRotX(0, wsMidY, wsMidZ, w*0.92, wsLen, 0.06, -wsAngle)
	ms.glass.addBoxRotX(0, wsMidY, wsMidZ+0.015, w*0.84, wsLen*0.88, 0.04, -wsAngle)
	for _, sx := range []float64{-1, 1} {
		ms.body.addBoxRotX(sx*w*0.47, wsMidY, wsMidZ, 0.09, wsLen+0.04, 0.08, -wsAngle)
		ms.rubber.addBoxRotX(sx*w*0.18, wsBotY+0.15, zWindshieldBot-0.02, 0.025, 0.36, 0.02, -wsAngle)
	}

	// Front cab side windows (left & right)
	cabWinZ := (zSlideFront + zWindshieldBot - 0.06) * 0.5
	cabWinLen := (zWindshieldBot - 0.10) - zSlideFront
	cabWinH := (midRoofY - 0.14) - beltY
	for _, sx := range []float64{-1, 1} {
		ms.rubber.addBox(sx*(w*0.5+0.006), beltY+cabWinH*0.5, cabWinZ, 0.03, cabWinH*0.86, cabWinLen*0.88)
		ms.glass.addBox(sx*(w*0.5+0.015), beltY+cabWinH*0.5, cabWinZ, 0.02, cabWinH*0.76, cabWinLen*0.78)
	}

	// Curbside (-X) sliding cargo door
	slideLen := zSlideFront - zSlideRear
	slideOffset := 0.0
	slideX := -w*0.5 - 0.015
	if open {
		slideOffset = -slideLen * 0.82
		slideX = -w*0.5 - 0.055
	}
	slideCenterZ := (zSlideRear+zSlideFront)*0.5 + slideOffset
	slideH := (midRoofY - 0.16) - floorY
	ms.body.addBox(slideX, floorY+slideH*0.5, slideCenterZ, 0.055, slideH, slideLen*0.97)
	// Gold livery stripe & black rubbing strip on sliding door
	ms.liveryPri.addBox(slideX-0.028, beltY-0.04, slideCenterZ, 0.012, 0.10, slideLen*0.95)
	ms.rubber.addBox(slideX-0.030, floorY+0.26, slideCenterZ, 0.025, 0.12, slideLen*0.95)
	ms.rubber.addBox(slideX-0.038, beltY-0.14, slideCenterZ+slideLen*0.36, 0.03, 0.05, 0.14)
	// Exterior slide rail along rear panel
	ms.metal.addBox(-w*0.5-0.022, beltY-0.02, zSlideRear-slideLen*0.44, 0.035, 0.05, slideLen*0.96)

	// Royal-Post livery stripes, side badge trim, and lower black rubbing moldings
	ms.liveryPri.addBox(w*0.5+0.008, beltY-0.04, (cargoZ0+zWindshieldBot-0.06)*0.5, 0.014, 0.10, (zWindshieldBot-0.06)-cargoZ0)
	ms.liveryPri.addBox(-w*0.5-0.008, beltY-0.04, (cargoZ0+zSlideRear)*0.5, 0.014, 0.10, zSlideRear-cargoZ0)
	ms.liveryPri.addBox(-w*0.5-0.008, beltY-0.04, (zSlideFront+zWindshieldBot-0.06)*0.5, 0.014, 0.10, (zWindshieldBot-0.06)-zSlideFront)
	// Lower black body-side rubbing strips
	ms.rubber.addBox(w*0.5+0.014, floorY+0.26, (cargoZ0+zWindshieldBot-0.08)*0.5, 0.028, 0.12, (zWindshieldBot-0.08)-cargoZ0)
	ms.rubber.addBox(-w*0.5-0.014, floorY+0.26, (cargoZ0+zSlideRear)*0.5, 0.028, 0.12, zSlideRear-cargoZ0)
	// Royal crest side badge plaques
	for _, sx := range []float64{-1, 1} {
		ms.liveryPri.addBox(sx*(w*0.5+0.010), beltY+0.34, cargoZ0+d*0.20, 0.014, 0.28, 0.56)
		ms.liveryAcc.addBox(sx*(w*0.5+0.015), beltY+0.34, cargoZ0+d*0.20, 0.010, 0.16, 0.36)
	}

	// Twin rear barn doors (hinged at outer rear edges, swinging open when -open=true)
	doorH := (midRoofY - 0.08) - floorY
	doorW := w * 0.43
	pillarW := (w - doorW*2) * 0.5
	for _, sx := range []float64{-1, 1} {
		ms.body.addBox(sx*(w*0.5-pillarW*0.5), floorY+doorH*0.5, cargoZ0, pillarW, doorH, 0.12)
	}
	ms.body.addBox(0, midRoofY-0.04, cargoZ0, w, 0.12, 0.12)

	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (w*0.5 - pillarW)
		hingeZ := cargoZ0 - 0.03
		ang := 0.0
		if open {
			ang = sx * 2.05 // swing ~117 degrees open outward
		}
		// Compute rotated center of door leaf
		localCX := -sx * doorW * 0.5
		co, si := math.Cos(ang), math.Sin(ang)
		dcx := hingeX + localCX*co
		dcz := hingeZ - localCX*si
		ms.body.addBoxRotY(dcx, floorY+doorH*0.5, dcz, doorW*0.97, doorH, 0.06, ang)
		// Rear door upper window
		winOffZ := -0.032
		wcx := hingeX + localCX*co + winOffZ*si
		wcz := hingeZ - localCX*si + winOffZ*co
		ms.rubber.addBoxRotY(wcx, beltY+doorH*0.24, wcz, doorW*0.72, doorH*0.30, 0.025, ang)
		ms.glass.addBoxRotY(wcx, beltY+doorH*0.24, wcz, doorW*0.64, doorH*0.24, 0.032, ang)
		// External door hinges
		for _, hy := range []float64{floorY + 0.32, midRoofY - 0.34} {
			ms.metal.addBox(hingeX, hy, hingeZ-0.02, 0.06, 0.10, 0.06)
		}
	}

	// Front grille, wrap-around headlights, bumpers, and rear step
	ms.rubber.addBox(0, floorY+0.02, zFront-0.02, w*0.98, 0.22, 0.16)
	ms.rubber.addBox(0, floorY+0.02, zRear+0.03, w*1.02, 0.20, 0.16)
	ms.metal.addBox(0, floorY+0.12, zRear+0.02, w*0.72, 0.03, 0.14)
	grilleY := floorY + (beltY-floorY)*0.56
	ms.rubber.addBox(0, grilleY, zFront-0.07, w*0.64, 0.26, 0.06)
	for i := -2; i <= 2; i++ {
		ms.chrome.addBox(0, grilleY+float64(i)*0.045, zFront-0.045, w*0.58, 0.018, 0.025)
	}
	for _, sx := range []float64{-1, 1} {
		ms.headlight.addBox(sx*w*0.38, grilleY+0.04, zFront-0.06, 0.24, 0.16, 0.05)
		ms.beacon.addBox(sx*w*0.44, grilleY-0.06, zFront-0.06, 0.10, 0.07, 0.04)
		// Rear vertical tail lamps on outer pillars
		ms.rubber.addBox(sx*(w*0.46), floorY+0.46, zRear+0.04, 0.12, 0.44, 0.06)
		ms.taillight.addBox(sx*(w*0.46), floorY+0.54, zRear+0.01, 0.08, 0.20, 0.03)
		ms.beacon.addBox(sx*(w*0.46), floorY+0.34, zRear+0.01, 0.08, 0.11, 0.03)
		// Modern aerodynamic wing mirrors
		ms.rubber.addBox(sx*(w*0.5+0.12), beltY+0.26, zWindshieldBot-0.16, 0.14, 0.26, 0.10)
		ms.glass.addBox(sx*(w*0.5+0.12), beltY+0.26, zWindshieldBot-0.215, 0.11, 0.22, 0.02)
		ms.rubber.addBox(sx*(w*0.5+0.05), beltY+0.20, zWindshieldBot-0.14, 0.10, 0.05, 0.05)
	}
	ms.taillight.addBox(0, roofY-0.08, cargoZ0-0.02, 0.34, 0.05, 0.03)

	// Amber European roof strobe lightbar
	mmltkAddRoofBeacon(ms, 0, roofY, zWindshieldTop-0.38, 0.085, 0.11, true)

	mmltkAddCabInterior(ms, w, floorY, zCabRear, zWindshieldBot, beltY, true)
	mmltkAddCargoBay(ms, w, floorY, midRoofY-0.06, cargoZ0+0.06, zCabRear-0.06, open, rng)
}

// mmltkBuildVintage builds a 1950s rounded-fender parcel step-van with split V-windshield & chrome trim.
func mmltkBuildVintage(ms *mmltkMeshSet, w, d, h float64, open bool, rng *mmltkRNG) {
	wheelR := math.Min(h*0.165, d*0.082)
	tireW := math.Min(w*0.12, 0.23)
	floorY := wheelR * 1.16
	beltY := floorY + (h-floorY)*0.42
	roofY := h - 0.16

	zRear := -d * 0.5
	zFront := d * 0.5
	zCargoFront := zFront - d*0.36
	zCabFront := zFront - d*0.16
	zDoorRear := zCargoFront - 0.04
	zDoorFront := zCabFront - 0.04

	frontZ := zFront - d*0.21
	rearZ := zRear + d*0.25
	trackX := w*0.5 - tireW*0.44
	for _, sx := range []float64{-1, 1} {
		mmltkAddWheel(ms, sx*trackX, wheelR, frontZ, tireW, true)
		mmltkAddWheel(ms, sx*trackX, wheelR, rearZ, tireW, true)
	}
	mmltkAddChassis(ms, w, d, floorY, wheelR, frontZ, rearZ, trackX, trackX)

	// Two-tone body walls: navy lower body (liveryPri), cream upper body (body)
	wallT := 0.075
	cargoZ0 := zRear + 0.10
	// Left (+X) wall
	ms.liveryPri.addBoxBounds(w*0.5-wallT, w*0.5, floorY, beltY, cargoZ0, zCabFront-0.04)
	ms.body.addBoxBounds(w*0.5-wallT, w*0.5, beltY, roofY-0.08, cargoZ0, zCabFront-0.04)
	// Right (-X) rear cargo wall
	ms.liveryPri.addBoxBounds(-w*0.5, -w*0.5+wallT, floorY, beltY, cargoZ0, zDoorRear)
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, beltY, roofY-0.08, cargoZ0, zDoorRear)
	// Right (-X) header above sliding pocket door
	ms.body.addBoxBounds(-w*0.5, -w*0.5+wallT, roofY-0.22, roofY-0.08, zDoorRear, zCabFront-0.04)
	// Vintage pinstripe & chrome beltline trim
	ms.liveryAcc.addBox(w*0.5+0.008, beltY, (cargoZ0+zCabFront-0.04)*0.5, 0.014, 0.045, (zCabFront-0.04)-cargoZ0)
	ms.liveryAcc.addBox(-w*0.5-0.008, beltY, (cargoZ0+zDoorRear)*0.5, 0.014, 0.045, zDoorRear-cargoZ0)
	ms.chrome.addBox(w*0.5+0.012, beltY-0.04, (cargoZ0+zCabFront-0.04)*0.5, 0.018, 0.022, (zCabFront-0.04)-cargoZ0)
	ms.chrome.addBox(-w*0.5-0.012, beltY-0.04, (cargoZ0+zDoorRear)*0.5, 0.018, 0.022, zDoorRear-cargoZ0)

	// Rounded ribbed steel roof
	roofPts := [][2]float64{
		{cargoZ0, roofY - 0.08},
		{zCabFront - 0.04, roofY - 0.08},
		{zCabFront - 0.18, roofY},
		{cargoZ0 + 0.16, roofY},
	}
	ms.body.addPrismX(-w*0.48, w*0.48, roofPts)
	// Stamped longitudinal steel roof ribs
	for i := -3; i <= 3; i++ {
		rx := float64(i) * w * 0.11
		ms.body.addBox(rx, roofY+0.018, (cargoZ0+zCabFront-0.12)*0.5, 0.045, 0.032, (zCabFront-0.22)-(cargoZ0+0.18))
	}

	// Vintage rounded snub nose & hood
	hoodW := w * 0.86
	hoodPts := [][2]float64{
		{zCabFront - 0.04, floorY},
		{zFront - 0.08, floorY + 0.05},
		{zFront - 0.06, beltY - 0.08},
		{zFront - 0.18, beltY + 0.06},
		{zCabFront - 0.04, beltY + 0.10},
	}
	ms.liveryPri.addPrismX(-hoodW*0.5, hoodW*0.5, hoodPts)

	// Signature 1950s rounded bulging front & rear fenders
	for _, sx := range []float64{-1, 1} {
		// Front bulbous fenders
		ms.liveryPri.addDomeY(sx*(w*0.46), wheelR*1.05, frontZ, 0.18, wheelR*0.62, wheelR*1.28, 12, 4)
		ms.chrome.addBox(sx*(w*0.5+0.05), wheelR*1.12, frontZ, 0.025, 0.03, wheelR*1.75)
		// Rear flared fenders
		ms.liveryPri.addDomeY(sx*(w*0.48), wheelR*1.05, rearZ, 0.14, wheelR*0.58, wheelR*1.24, 12, 4)
		ms.chrome.addBox(sx*(w*0.5+0.04), wheelR*1.10, rearZ, 0.025, 0.03, wheelR*1.70)
	}

	// Signature split V-windshield (two angled panes meeting at center vertical mullion)
	wsBotY := beltY + 0.08
	wsTopY := roofY - 0.08
	wsH := wsTopY - wsBotY
	wsMidY := (wsBotY + wsTopY) * 0.5
	wsCenterZ := zCabFront - 0.04
	paneW := w * 0.44
	vAngle := 0.16 // V-sweep angle
	for _, sx := range []float64{-1, 1} {
		ang := -sx * vAngle
		px := sx * (paneW * 0.48)
		pz := wsCenterZ - math.Sin(vAngle)*paneW*0.48
		ms.rubber.addBoxRotY(px, wsMidY, pz, paneW, wsH, 0.055, ang)
		ms.glass.addBoxRotY(px, wsMidY, pz+0.014, paneW*0.86, wsH*0.82, 0.035, ang)
	}
	// Center chrome V-mullion
	ms.chrome.addBox(0, wsMidY, wsCenterZ+0.02, 0.045, wsH+0.04, 0.06)
	// Retro chrome sun visor brow above windshield
	ms.chrome.addBoxRotX(0, roofY-0.05, zCabFront+0.06, w*0.92, 0.035, 0.24, 0.28)

	// Left (+X) cab window
	cabWinZ := (zDoorRear + zDoorFront) * 0.5
	cabWinH := (roofY - 0.18) - beltY
	ms.rubber.addBox(w*0.5+0.006, beltY+cabWinH*0.5, cabWinZ, 0.03, cabWinH*0.84, (zDoorFront-zDoorRear)*0.86)
	ms.glass.addBox(w*0.5+0.014, beltY+cabWinH*0.5, cabWinZ, 0.02, cabWinH*0.74, (zDoorFront-zDoorRear)*0.76)

	// Curbside (-X) sliding pocket door
	doorLen := zDoorFront - zDoorRear
	doorSlide := 0.0
	doorX := -w*0.5 - 0.012
	if open {
		doorSlide = -doorLen * 0.80
		doorX = -w*0.5 - 0.042
	}
	doorCenterZ := (zDoorRear+zDoorFront)*0.5 + doorSlide
	ms.liveryPri.addBox(doorX, (floorY+beltY)*0.5, doorCenterZ, 0.05, beltY-floorY, doorLen*0.95)
	ms.body.addBox(doorX, beltY+cabWinH*0.5, doorCenterZ, 0.045, cabWinH, doorLen*0.95)
	ms.glass.addBox(doorX-0.015, beltY+cabWinH*0.5, doorCenterZ, 0.025, cabWinH*0.74, doorLen*0.74)
	ms.chrome.addBox(doorX-0.032, beltY-0.08, doorCenterZ+doorLen*0.32, 0.03, 0.035, 0.12)

	// Rear double doors + slatted rear bumper step
	doorH := (roofY - 0.12) - floorY
	doorW := w * 0.42
	pillarW := (w - doorW*2) * 0.5
	for _, sx := range []float64{-1, 1} {
		ms.liveryPri.addBox(sx*(w*0.5-pillarW*0.5), (floorY+beltY)*0.5, cargoZ0, pillarW, beltY-floorY, 0.12)
		ms.body.addBox(sx*(w*0.5-pillarW*0.5), (beltY+roofY-0.12)*0.5, cargoZ0, pillarW, (roofY-0.12)-beltY, 0.12)
	}
	ms.body.addBox(0, roofY-0.08, cargoZ0, w, 0.12, 0.12)

	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (w*0.5 - pillarW)
		hingeZ := cargoZ0 - 0.03
		ang := 0.0
		if open {
			ang = sx * 1.95
		}
		localCX := -sx * doorW * 0.5
		co, si := math.Cos(ang), math.Sin(ang)
		dcx := hingeX + localCX*co
		dcz := hingeZ - localCX*si
		ms.liveryPri.addBoxRotY(dcx, (floorY+beltY)*0.5, dcz, doorW*0.96, beltY-floorY, 0.055, ang)
		ms.body.addBoxRotY(dcx, (beltY+roofY-0.12)*0.5, dcz, doorW*0.96, (roofY-0.12)-beltY, 0.055, ang)
		// Rear door window
		wcx := hingeX + localCX*co - 0.03*si
		wcz := hingeZ - localCX*si - 0.03*co
		ms.rubber.addBoxRotY(wcx, beltY+doorH*0.24, wcz, doorW*0.66, doorH*0.26, 0.025, ang)
		ms.glass.addBoxRotY(wcx, beltY+doorH*0.24, wcz, doorW*0.58, doorH*0.20, 0.032, ang)
	}

	// Heavy chrome front bumper with overriders & chrome rear bumper step
	ms.chrome.addBox(0, floorY+0.02, zFront-0.01, w*0.96, 0.16, 0.12)
	for _, sx := range []float64{-1, 1} {
		ms.chrome.addBox(sx*w*0.24, floorY+0.06, zFront+0.04, 0.06, 0.24, 0.06)
	}
	ms.chrome.addBox(0, floorY+0.02, zRear+0.03, w*0.98, 0.14, 0.16)
	ms.metal.addBox(0, floorY+0.10, zRear+0.02, w*0.82, 0.03, 0.18)

	// Classic horizontal chrome grille bars + round chrome-bezel fender headlights
	grilleY := floorY + (beltY-floorY)*0.48
	ms.rubber.addBox(0, grilleY, zFront-0.07, hoodW*0.64, 0.34, 0.05)
	for i := -3; i <= 3; i++ {
		ms.chrome.addBox(0, grilleY+float64(i)*0.045, zFront-0.04, hoodW*0.60, 0.022, 0.03)
	}
	for _, sx := range []float64{-1, 1} {
		// Round protruding chrome headlight buckets
		ms.chrome.addCylinderZ(sx*w*0.38, grilleY+0.06, zFront-0.08, 0.115, 0.14, 14)
		ms.headlight.addCylinderZ(sx*w*0.38, grilleY+0.06, zFront-0.01, 0.095, 0.03, 14)
		// Round amber park/turn lamps
		ms.chrome.addCylinderZ(sx*w*0.36, grilleY-0.12, zFront-0.06, 0.048, 0.06, 10)
		ms.beacon.addCylinderZ(sx*w*0.36, grilleY-0.12, zFront-0.025, 0.038, 0.02, 10)
		// Round vintage chrome-ring taillights
		ms.chrome.addCylinderZ(sx*w*0.44, floorY+0.36, zRear+0.05, 0.068, 0.08, 12)
		ms.taillight.addCylinderZ(sx*w*0.44, floorY+0.36, zRear+0.008, 0.054, 0.025, 12)
		// Round chrome side mirrors on curved stalks
		ms.chrome.addBox(sx*(w*0.5+0.08), beltY+0.32, zCabFront-0.12, 0.16, 0.02, 0.02)
		ms.chrome.addCylinderZ(sx*(w*0.5+0.16), beltY+0.34, zCabFront-0.12, 0.08, 0.03, 12)
		ms.glass.addCylinderZ(sx*(w*0.5+0.16), beltY+0.34, zCabFront-0.138, 0.068, 0.015, 12)
	}

	// Vintage amber roof beacon
	mmltkAddRoofBeacon(ms, 0, roofY, zCargoFront-0.15, 0.08, 0.12, false)

	// Left-hand drive cab interior + cargo bay
	mmltkAddCabInterior(ms, w, floorY, zCargoFront, zCabFront, beltY, false)
	mmltkAddCargoBay(ms, w, floorY, roofY-0.10, cargoZ0+0.06, zCargoFront-0.06, open, rng)
}

func mmltkBuild(opts mmltkOptions) (*scenemodel.Built, mmltkReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mmltkDefaultStyle
	}
	if !mmltkValidStyle(style) {
		return nil, mmltkReport{}, fmt.Errorf("gen mesh mailtruck: unsupported style %q", opts.Style)
	}

	w, d, h := mmltkDefaultDims(style)
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}

	rng := mmltkNewRNG(opts.Seed)
	ms := mmltkNewMeshSet()

	switch style {
	case "royal":
		mmltkBuildRoyal(ms, w, d, h, opts.Open, rng)
	case "vintage":
		mmltkBuildVintage(ms, w, d, h, opts.Open, rng)
	default:
		mmltkBuildLLV(ms, w, d, h, opts.Open, rng)
	}

	// Compute bounds and ensure strict grounding at y = 0.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range ms.allSubs() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !math.IsInf(bMin[1], 0) && math.Abs(bMin[1]) > 1e-7 {
		dy := float32(-bMin[1])
		for _, sub := range ms.allSubs() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	pal := mmltkStylePalette(style)

	var headEmissive, tailEmissive, beaconEmissive math3d.Vec3
	if opts.Lit {
		headEmissive = math3d.Vec3{X: 2.6, Y: 2.4, Z: 1.9}
		tailEmissive = math3d.Vec3{X: 2.4, Y: 0.18, Z: 0.12}
		beaconEmissive = math3d.Vec3{X: 2.8, Y: 1.45, Z: 0.12}
	}

	type matDef struct {
		sub *mmltkSub
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: ms.body,
			mat: scenemodel.Material{
				Name:      "mailtruck_body",
				BaseColor: math3d.Vec4{X: pal.bodyCol[0], Y: pal.bodyCol[1], Z: pal.bodyCol[2], W: 1.0},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: ms.liveryPri,
			mat: scenemodel.Material{
				Name:      "mailtruck_livery_primary",
				BaseColor: math3d.Vec4{X: pal.priCol[0], Y: pal.priCol[1], Z: pal.priCol[2], W: 1.0},
				Roughness: pal.priRough,
				Metallic:  pal.priMetal,
			},
		},
		{
			sub: ms.liveryAcc,
			mat: scenemodel.Material{
				Name:      "mailtruck_livery_accent",
				BaseColor: math3d.Vec4{X: pal.accCol[0], Y: pal.accCol[1], Z: pal.accCol[2], W: 1.0},
				Roughness: pal.accRough,
				Metallic:  pal.accMetal,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "mailtruck_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name:      "mailtruck_metal",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.85,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "mailtruck_chrome",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.96,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "mailtruck_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.28, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.interior,
			mat: scenemodel.Material{
				Name:      "mailtruck_interior",
				BaseColor: math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.30, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.15,
			},
		},
		{
			sub: ms.mailTote,
			mat: scenemodel.Material{
				Name:      "mailtruck_mail_tote",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.93, W: 1.0},
				Roughness: 0.55,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.parcel,
			mat: scenemodel.Material{
				Name:      "mailtruck_parcel",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.50, Z: 0.33, W: 1.0},
				Roughness: 0.85,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.headlight,
			mat: scenemodel.Material{
				Name:      "mailtruck_headlight",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.90, Z: 0.84, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  headEmissive,
			},
		},
		{
			sub: ms.taillight,
			mat: scenemodel.Material{
				Name:      "mailtruck_taillight",
				BaseColor: math3d.Vec4{X: 0.60, Y: 0.08, Z: 0.08, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  tailEmissive,
			},
		},
		{
			sub: ms.beacon,
			mat: scenemodel.Material{
				Name:      "mailtruck_beacon",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.46, Z: 0.06, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(def.sub.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mailtruck")
	if err := root.AddChild(node); err != nil {
		return nil, mmltkReport{}, fmt.Errorf("gen mesh mailtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mailtruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mailtruck",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mmltkReport{
		Style:       style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mmltkWriteGLB(outPath string, opts mmltkOptions) (mmltkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmltkReport{}, errors.New("gen mesh mailtruck: output path is required")
	}

	built, rep, err := mmltkBuild(opts)
	if err != nil {
		return mmltkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmltkReport{}, fmt.Errorf("gen mesh mailtruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmltkReport{}, fmt.Errorf("gen mesh mailtruck: mkdir: %w", err)
	}
	if err := mmltkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmltkReport{}, fmt.Errorf("gen mesh mailtruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmltkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmailtruck-*.tmp")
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
