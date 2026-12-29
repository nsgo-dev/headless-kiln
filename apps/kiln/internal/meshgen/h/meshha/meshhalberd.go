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

var MeshhalberdCommand = &clikit.Command{
	Name:    "meshhalberd",
	Summary: "Generate procedural medieval halberd, poleaxe, bardiche, glaive, guandao, and ceremonial guard polearm GLBs",
	Define:  mhlbDefine,
}

const (
	mhlbDefaultPreset = "swiss"
	mhlbDefaultFinish = "steel"
	mhlbDefaultScale  = 1.0
	mhlbDefaultLength = 2.2
	mhlbDefaultSeed   = int64(1)
)

type mhlbOptions struct {
	Preset string
	Scale  float64
	Length float64
	Tassel bool
	Rack   bool
	Finish string
	Seed   int64
}

type mhlbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Length    float64    `json:"length"`
	Tassel    bool       `json:"tassel"`
	Rack      bool       `json:"rack"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhlbResult struct {
	clikit.Result
	mhlbReport
}

func mhlbDefaultOptions() mhlbOptions {
	return mhlbOptions{
		Preset: mhlbDefaultPreset,
		Scale:  mhlbDefaultScale,
		Length: mhlbDefaultLength,
		Tassel: true,
		Rack:   false,
		Finish: mhlbDefaultFinish,
		Seed:   mhlbDefaultSeed,
	}
}

func mhlbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mhlbDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		length  float64
		tassel  bool
		rack    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "polearm `style`: swiss, poleaxe, bardiche, glaive, guandao, or ceremonial")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&length, "length", defaults.Length, "total polearm `length` in meters (> 0)")
	fs.BoolVar(&tassel, "tassel", defaults.Tassel, "include cloth tassel/pennant below the head")
	fs.BoolVar(&rack, "rack", defaults.Rack, "include vertical armory display stand")
	fs.StringVar(&finish, "finish", defaults.Finish, "metal `finish`: steel, darkiron, gilded, or weathered")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle forging and drape variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh halberd takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh halberd needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "swiss", "poleaxe", "bardiche", "glaive", "guandao", "ceremonial":
		default:
			return clikit.Usagef("-style must be swiss, poleaxe, bardiche, glaive, guandao, or ceremonial, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "steel", "darkiron", "gilded", "weathered":
		default:
			return clikit.Usagef("-finish must be steel, darkiron, gilded, or weathered, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}

		opts := mhlbOptions{
			Preset: preset,
			Scale:  scale,
			Length: length,
			Tassel: tassel,
			Rack:   rack,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mhlbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhlbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhalberd"},
			mhlbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, length=%.2f, scale=%.2f, tassel=%t, rack=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Length, rep.Scale, rep.Tassel, rep.Rack, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mhlbRNG is a deterministic SplitMix64 generator for subtle organic variation.
type mhlbRNG struct {
	state uint64
}

func mhlbNewRNG(seed int64) *mhlbRNG {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	return &mhlbRNG{state: s}
}

func (r *mhlbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhlbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhlbRNG) signed() float64 {
	return r.float64()*2.0 - 1.0
}

type mhlbVec3 struct {
	x, y, z float64
}

func mhlbV3(x, y, z float64) mhlbVec3 { return mhlbVec3{x: x, y: y, z: z} }

func (a mhlbVec3) add(b mhlbVec3) mhlbVec3 { return mhlbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a mhlbVec3) sub(b mhlbVec3) mhlbVec3 { return mhlbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a mhlbVec3) mul(s float64) mhlbVec3  { return mhlbVec3{a.x * s, a.y * s, a.z * s} }
func (a mhlbVec3) dot(b mhlbVec3) float64  { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mhlbVec3) cross(b mhlbVec3) mhlbVec3 {
	return mhlbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func (a mhlbVec3) norm() mhlbVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mhlbVec3{0, 1, 0}
	}
	return mhlbVec3{a.x / l, a.y / l, a.z / l}
}

type mhlbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhlbSubmesh) addVert(p, n mhlbVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhlbSubmesh) addTriFlat(a, b, c mhlbVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.dot(n) < 1e-18 {
		return
	}
	nn := n.norm()
	ia := s.addVert(a, nn, ua, va)
	ib := s.addVert(b, nn, ub, vb)
	ic := s.addVert(c, nn, uc, vc)
	s.indices = append(s.indices, ia, ib, ic)
}

func (s *mhlbSubmesh) addQuadFlat(a, b, c, d mhlbVec3, u0, v0, u1, v1 float64) {
	s.addTriFlat(a, b, c, u0, v0, u1, v0, u1, v1)
	s.addTriFlat(a, c, d, u0, v0, u1, v1, u0, v1)
}

// addBox appends an axis-aligned box with outward-facing flat normals.
func (s *mhlbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mhlbV3(x0, y0, z0)
	p100 := mhlbV3(x1, y0, z0)
	p110 := mhlbV3(x1, y1, z0)
	p010 := mhlbV3(x0, y1, z0)
	p001 := mhlbV3(x0, y0, z1)
	p101 := mhlbV3(x1, y0, z1)
	p111 := mhlbV3(x1, y1, z1)
	p011 := mhlbV3(x0, y1, z1)

	// +Z front
	s.addQuadFlat(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	s.addQuadFlat(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	s.addQuadFlat(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	s.addQuadFlat(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	s.addQuadFlat(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	s.addQuadFlat(p000, p100, p101, p001, 0, 0, 1, 1)
}

// addTaperedPrism builds a vertical N-sided prism/frustum from y0 to y1 centered at (cx, cz).
func (s *mhlbSubmesh) addTaperedPrism(cx, cz, y0, y1, r0x, r0z, r1x, r1z float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	step := 2.0 * math.Pi / float64(sides)
	bot := make([]mhlbVec3, sides)
	top := make([]mhlbVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + float64(i)*step
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mhlbV3(cx+ca*r0x, y0, cz+sa*r0z)
		top[i] = mhlbV3(cx+ca*r1x, y1, cz+sa*r1z)
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		// CCW from outside: bot[j], bot[i], top[i], top[j]
		if r0x > 1e-7 || r0z > 1e-7 {
			if r1x > 1e-7 || r1z > 1e-7 {
				s.addQuadFlat(bot[j], bot[i], top[i], top[j], u0, 0, u1, 1)
			} else {
				s.addTriFlat(bot[j], bot[i], top[i], u0, 0, u1, 0, (u0+u1)*0.5, 1)
			}
		} else if r1x > 1e-7 || r1z > 1e-7 {
			s.addTriFlat(bot[i], top[i], top[j], (u0+u1)*0.5, 0, u0, 1, u1, 1)
		}
	}
	if capBottom && (r0x > 1e-7 || r0z > 1e-7) {
		center := mhlbV3(cx, y0, cz)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(center, bot[i], bot[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
	if capTop && (r1x > 1e-7 || r1z > 1e-7) {
		center := mhlbV3(cx, y1, cz)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(center, top[j], top[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

// addTorusRing builds a horizontal ring around (cx, cy, cz) with major radius R and minor radius r.
func (s *mhlbSubmesh) addTorusRing(cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ring := make([][]mhlbVec3, segs)
	for i := 0; i < segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		ring[i] = make([]mhlbVec3, tubeSegs)
		for j := 0; j < tubeSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(tubeSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			rad := majorR + minorR*cp
			ring[i][j] = mhlbV3(cx+rad*ct, cy+minorR*sp, cz+rad*st)
		}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		for j := 0; j < tubeSegs; j++ {
			nj := (j + 1) % tubeSegs
			v0 := float64(j) / float64(tubeSegs)
			v1 := float64(j+1) / float64(tubeSegs)
			s.addQuadFlat(ring[ni][j], ring[i][j], ring[i][nj], ring[ni][nj], u0, v0, u1, v1)
		}
	}
}

// addSphere builds a UV sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func (s *mhlbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	rings := make([][]mhlbVec3, stacks+1)
	for i := 0; i <= stacks; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rings[i] = make([]mhlbVec3, slices)
		for j := 0; j < slices; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(slices)
			ct, st := math.Cos(theta), math.Sin(theta)
			rings[i][j] = mhlbV3(cx+rx*cp*ct, cy+ry*sp, cz+rz*cp*st)
		}
	}
	for i := 0; i < stacks; i++ {
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)
		for j := 0; j < slices; j++ {
			nj := (j + 1) % slices
			u0 := float64(j) / float64(slices)
			u1 := float64(j+1) / float64(slices)
			if i == 0 {
				s.addTriFlat(rings[0][0], rings[1][j], rings[1][nj], u0, v0, u0, v1, u1, v1)
			} else if i == stacks-1 {
				s.addTriFlat(rings[stacks][0], rings[stacks-1][nj], rings[stacks-1][j], u0, v1, u1, v0, u0, v0)
			} else {
				s.addQuadFlat(rings[i][nj], rings[i][j], rings[i+1][j], rings[i+1][nj], u0, v0, u1, v1)
			}
		}
	}
}

// mhlbBladeSlice defines one horizontal/parametric slice of a beveled blade in the XY plane.
// backX is the dull spine/socket edge, spineX is the thickest ridge, edgeX is the sharp cutting edge.
type mhlbBladeSlice struct {
	y      float64
	backX  float64
	spineX float64
	edgeX  float64
	halfT  float64 // half-thickness at spineX
	backT  float64 // half-thickness at backX
}

// addBeveledBlade lofts a sequence of mhlbBladeSlice cross-sections into a watertight 3D blade.
// Works for both right-facing (edgeX > backX) and left-facing (edgeX < backX) blades.
func (s *mhlbSubmesh) addBeveledBlade(slices []mhlbBladeSlice) {
	if len(slices) < 2 {
		return
	}
	// Each slice produces a 6-point closed loop in XZ around the cross-section:
	// 0: back +Z, 1: spine +Z, 2: sharp edge (z=0), 3: spine -Z, 4: back -Z.
	// Order is chosen so lofting from slice[i] to slice[i+1] (increasing y) has outward normals.
	rightFacing := slices[len(slices)/2].edgeX >= slices[len(slices)/2].backX

	ringPts := func(sl mhlbBladeSlice) [5]mhlbVec3 {
		bt := sl.backT
		if bt < 0.0005 {
			bt = 0.0005
		}
		ht := sl.halfT
		if ht < 0.0008 {
			ht = 0.0008
		}
		if rightFacing {
			// Looking down from +Y: back(+Z) -> edge(0) -> back(-Z) is CCW.
			return [5]mhlbVec3{
				mhlbV3(sl.backX, sl.y, bt),
				mhlbV3(sl.spineX, sl.y, ht),
				mhlbV3(sl.edgeX, sl.y, 0),
				mhlbV3(sl.spineX, sl.y, -ht),
				mhlbV3(sl.backX, sl.y, -bt),
			}
		}
		// Left-facing: reverse loop order to keep outward winding.
		return [5]mhlbVec3{
			mhlbV3(sl.backX, sl.y, -bt),
			mhlbV3(sl.spineX, sl.y, -ht),
			mhlbV3(sl.edgeX, sl.y, 0),
			mhlbV3(sl.spineX, sl.y, ht),
			mhlbV3(sl.backX, sl.y, bt),
		}
	}

	rings := make([][5]mhlbVec3, len(slices))
	for i, sl := range slices {
		rings[i] = ringPts(sl)
	}

	for i := 0; i < len(rings)-1; i++ {
		v0 := float64(i) / float64(len(rings)-1)
		v1 := float64(i+1) / float64(len(rings)-1)
		r0 := rings[i]
		r1 := rings[i+1]
		for k := 0; k < 5; k++ {
			nk := (k + 1) % 5
			u0 := float64(k) / 5.0
			u1 := float64(k+1) / 5.0
			s.addQuadFlat(r0[k], r0[nk], r1[nk], r1[k], u0, v0, u1, v1)
		}
	}

	// Bottom cap (normals pointing -Y)
	rBot := rings[0]
	s.addTriFlat(rBot[0], rBot[4], rBot[1], 0, 0, 0, 1, 0.5, 0)
	s.addTriFlat(rBot[1], rBot[4], rBot[3], 0.5, 0, 0, 1, 0.5, 1)
	s.addTriFlat(rBot[1], rBot[3], rBot[2], 0.5, 0, 0.5, 1, 1, 0.5)

	// Top cap (normals pointing +Y)
	rTop := rings[len(rings)-1]
	s.addTriFlat(rTop[0], rTop[1], rTop[4], 0, 0, 0.5, 0, 0, 1)
	s.addTriFlat(rTop[1], rTop[3], rTop[4], 0.5, 0, 0.5, 1, 0, 1)
	s.addTriFlat(rTop[1], rTop[2], rTop[3], 0.5, 0, 1, 0.5, 0.5, 1)
}

// addSweptTube sweeps an N-sided profile with per-point radii along a 3D polyline.
func (s *mhlbSubmesh) addSweptTube(pts []mhlbVec3, radii []float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) || sides < 3 {
		return
	}
	rings := make([][]mhlbVec3, len(pts))
	prevUp := mhlbV3(0, 0, 1)

	for i, p := range pts {
		var tan mhlbVec3
		if i == 0 {
			tan = pts[1].sub(pts[0]).norm()
		} else if i == len(pts)-1 {
			tan = pts[i].sub(pts[i-1]).norm()
		} else {
			tan = pts[i+1].sub(pts[i-1]).norm()
		}
		if math.Abs(tan.dot(prevUp)) > 0.92 {
			prevUp = mhlbV3(1, 0, 0)
			if math.Abs(tan.dot(prevUp)) > 0.92 {
				prevUp = mhlbV3(0, 1, 0)
			}
		}
		right := tan.cross(prevUp).norm()
		up := right.cross(tan).norm()
		prevUp = up

		r := radii[i]
		ring := make([]mhlbVec3, sides)
		for k := 0; k < sides; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			offset := right.mul(ca * r).add(up.mul(sa * r))
			ring[k] = p.add(offset)
		}
		rings[i] = ring
	}

	for i := 0; i < len(rings)-1; i++ {
		v0 := float64(i) / float64(len(rings)-1)
		v1 := float64(i+1) / float64(len(rings)-1)
		for k := 0; k < sides; k++ {
			nk := (k + 1) % sides
			u0 := float64(k) / float64(sides)
			u1 := float64(k+1) / float64(sides)
			if radii[i] > 1e-6 && radii[i+1] > 1e-6 {
				s.addQuadFlat(rings[i][nk], rings[i][k], rings[i+1][k], rings[i+1][nk], u1, v0, u0, v1)
			} else if radii[i] > 1e-6 {
				s.addTriFlat(rings[i][nk], rings[i][k], pts[i+1], u1, v0, u0, v0, (u0+u1)*0.5, v1)
			} else if radii[i+1] > 1e-6 {
				s.addTriFlat(pts[i], rings[i+1][k], rings[i+1][nk], (u0+u1)*0.5, v0, u0, v1, u1, v1)
			}
		}
	}

	if capStart && radii[0] > 1e-6 {
		for k := 0; k < sides; k++ {
			nk := (k + 1) % sides
			s.addTriFlat(pts[0], rings[0][k], rings[0][nk], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
	if capEnd && radii[len(pts)-1] > 1e-6 {
		last := len(pts) - 1
		for k := 0; k < sides; k++ {
			nk := (k + 1) % sides
			s.addTriFlat(pts[last], rings[last][nk], rings[last][k], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

type mhlbParts struct {
	blade   *mhlbSubmesh
	langets *mhlbSubmesh
	shaft   *mhlbSubmesh
	grip    *mhlbSubmesh
	tassel  *mhlbSubmesh
	butt    *mhlbSubmesh
}

func mhlbNewParts() *mhlbParts {
	return &mhlbParts{
		blade:   &mhlbSubmesh{},
		langets: &mhlbSubmesh{},
		shaft:   &mhlbSubmesh{},
		grip:    &mhlbSubmesh{},
		tassel:  &mhlbSubmesh{},
		butt:    &mhlbSubmesh{},
	}
}

func (p *mhlbParts) all() []*mhlbSubmesh {
	return []*mhlbSubmesh{p.blade, p.langets, p.shaft, p.grip, p.tassel, p.butt}
}

// mhlbBuildHalberd generates the complete multi-material scenemodel.Built and report.
func mhlbBuildHalberd(opts mhlbOptions) (*scenemodel.Built, mhlbReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	switch preset {
	case "swiss", "poleaxe", "bardiche", "glaive", "guandao", "ceremonial":
	default:
		return nil, mhlbReport{}, fmt.Errorf("gen mesh halberd: unsupported style %q", opts.Preset)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	switch finish {
	case "steel", "darkiron", "gilded", "weathered":
	default:
		return nil, mhlbReport{}, fmt.Errorf("gen mesh halberd: unsupported finish %q", opts.Finish)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mhlbReport{}, fmt.Errorf("gen mesh halberd: scale must be finite and > 0, got %v", opts.Scale)
	}
	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length <= 0 {
		return nil, mhlbReport{}, fmt.Errorf("gen mesh halberd: length must be finite and > 0, got %v", opts.Length)
	}

	rng := mhlbNewRNG(opts.Seed)
	parts := mhlbNewParts()

	L := opts.Length
	// Subtle deterministic variation in shaft thickness and blade width (+/- 2%).
	varScale := 1.0 + rng.signed()*0.02

	// Polearm vertical layout: butt tip starts at yBase.
	yBase := 0.0
	if opts.Rack {
		// Lift polearm slightly so its butt sits inside the rack socket cup.
		yBase = 0.08
	}

	// Common proportions relative to total length L.
	buttLen := L * 0.065
	headRatio := 0.25
	switch preset {
	case "poleaxe":
		headRatio = 0.22
	case "bardiche":
		headRatio = 0.34
	case "glaive":
		headRatio = 0.28
	case "guandao":
		headRatio = 0.30
	case "ceremonial":
		headRatio = 0.29
	}
	headLen := L * headRatio
	shaftBottom := yBase + buttLen
	headBottom := yBase + L - headLen
	shaftR := math.Max(0.014, math.Min(0.024, L*0.0085)) * varScale
	if preset == "guandao" || preset == "bardiche" {
		shaftR *= 1.12
	}

	// 1. Build octagonal hardwood haft, grip wrap, butt-cap/pommel, and langet straps.
	mhlbBuildShaftAndGrip(parts, preset, shaftBottom, headBottom, shaftR, rng)
	mhlbBuildButtCap(parts, preset, yBase, buttLen, shaftR)

	// 2. Build preset-specific polearm head.
	switch preset {
	case "swiss":
		mhlbBuildSwissHead(parts, headBottom, headLen, shaftR, rng)
	case "poleaxe":
		mhlbBuildPoleaxeHead(parts, headBottom, headLen, shaftR, rng)
	case "bardiche":
		mhlbBuildBardicheHead(parts, headBottom, headLen, shaftR, rng)
	case "glaive":
		mhlbBuildGlaiveHead(parts, headBottom, headLen, shaftR, rng)
	case "guandao":
		mhlbBuildGuandaoHead(parts, headBottom, headLen, shaftR, rng)
	case "ceremonial":
		mhlbBuildCeremonialHead(parts, headBottom, headLen, shaftR, rng)
	}

	// 3. Optional cloth tassel/pennant below the head collar.
	if opts.Tassel {
		tasselY := headBottom - shaftR*1.4
		if preset == "bardiche" {
			tasselY = headBottom - headLen*0.18
		}
		mhlbBuildTassel(parts, preset, tasselY, shaftR, L, rng)
	}

	// 4. Optional vertical armory display stand grounded at y = 0.
	if opts.Rack {
		mhlbBuildArmoryRack(parts, yBase, L, shaftR)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	mhlbGroundAndScale(parts, opts.Scale)

	// Assign PBR materials based on preset & finish.
	mats := mhlbBuildMaterials(preset, finish)

	smList := []struct {
		sm  *mhlbSubmesh
		mat scenemodel.Material
	}{
		{parts.blade, mats[0]},
		{parts.langets, mats[1]},
		{parts.shaft, mats[2]},
		{parts.grip, mats[3]},
		{parts.tassel, mats[4]},
		{parts.butt, mats[5]},
	}

	sceneParts := make([]scenemodel.Part, 0, len(smList))
	matNames := make([]string, 0, len(smList))
	for _, item := range smList {
		if len(item.sm.positions) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: item.sm.positions,
				Normals:   item.sm.normals,
				UVs:       item.sm.uvs,
				Indices:   authorwinding.FaceOutward(item.sm.positions, item.sm.normals, item.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   item.mat,
		})
		matNames = append(matNames, item.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("halberd")
	if err := root.AddChild(node); err != nil {
		return nil, mhlbReport{}, fmt.Errorf("gen mesh halberd: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"halberd": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "halberd",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sp := range sceneParts {
		totalVerts += len(sp.Mesh.Positions)
		totalTris += len(sp.Mesh.Indices) / 3
		for _, v := range sp.Mesh.Positions {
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

	rep := mhlbReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Length:    opts.Length,
		Tassel:    opts.Tassel,
		Rack:      opts.Rack,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(sceneParts),
		Materials: matNames,
		BoundsMin: mhlbCleanVec3(bMin),
		BoundsMax: mhlbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhlbBuildShaftAndGrip(p *mhlbParts, preset string, y0, y1, r float64, rng *mhlbRNG) {
	span := y1 - y0
	if span <= 0 {
		return
	}
	// Octagonal hardwood haft with slight taper toward the head.
	sides := 8
	if preset == "guandao" {
		sides = 12
	}
	rTop := r * 0.94
	p.shaft.addTaperedPrism(0, 0, y0, y1+r*1.5, r, r, rTop, rTop, sides, math.Pi/float64(sides), true, true)

	// Leather or velvet grip wrap along lower-mid shaft.
	gripY0 := y0 + span*0.18
	gripY1 := y0 + span*0.44
	if preset == "ceremonial" {
		gripY0 = y0 + span*0.12
		gripY1 = y0 + span*0.62
	}
	gripRings := 10
	if preset == "ceremonial" {
		gripRings = 16
	}
	ringH := (gripY1 - gripY0) / float64(gripRings)
	for i := 0; i < gripRings; i++ {
		ry0 := gripY0 + float64(i)*ringH
		ry1 := ry0 + ringH*0.92
		bulge := 1.0 + 0.08*math.Sin(math.Pi*float64(i)/float64(gripRings)) + rng.signed()*0.015
		gr := r * 1.10 * bulge
		p.grip.addTaperedPrism(0, 0, ry0, ry1, gr*0.97, gr*0.97, gr, gr, 10, 0, true, true)
	}
	// Grip boundary brass/iron ferrules.
	p.langets.addTorusRing(0, gripY0, 0, r*1.08, r*0.16, 12, 6)
	p.langets.addTorusRing(0, gripY1, 0, r*1.08, r*0.16, 12, 6)

	// Ceremonial brass rivet spiral along velvet wrap.
	if preset == "ceremonial" {
		studs := 18
		for i := 0; i < studs; i++ {
			t := float64(i) / float64(studs-1)
			sy := gripY0 + t*(gripY1-gripY0)
			ang := t * 4.0 * math.Pi
			sr := r * 1.14
			p.langets.addSphere(math.Cos(ang)*sr, sy, math.Sin(ang)*sr, r*0.16, r*0.16, r*0.16, 4, 6)
		}
	}

	// Reinforcing iron langet straps extending down from head socket along +/-X and +/-Z.
	langetLen := span * 0.24
	if preset == "poleaxe" || preset == "swiss" {
		langetLen = span * 0.28
	}
	langetY0 := y1 - langetLen
	if langetY0 < gripY1+0.02 {
		langetY0 = gripY1 + 0.02
	}
	lMid := (langetY0 + y1) * 0.5
	lH := y1 - langetY0
	strapW := r * 0.55
	strapT := r * 0.22

	// Front/back (+Z/-Z) langet strips
	p.langets.addBox(0, lMid, r+strapT*0.35, strapW, lH, strapT)
	p.langets.addBox(0, lMid, -(r + strapT*0.35), strapW, lH, strapT)
	// Side (+X/-X) langet strips for swiss, poleaxe, ceremonial
	if preset == "swiss" || preset == "poleaxe" || preset == "ceremonial" {
		p.langets.addBox(r+strapT*0.35, lMid, 0, strapT, lH, strapW)
		p.langets.addBox(-(r + strapT*0.35), lMid, 0, strapT, lH, strapW)
	}

	// Rivet heads pinning langets through the haft.
	rivets := 4
	if preset == "ceremonial" {
		rivets = 6
	}
	for i := 0; i < rivets; i++ {
		t := (float64(i) + 0.5) / float64(rivets)
		ry := langetY0 + t*lH
		rr := r * 0.17
		p.langets.addSphere(0, ry, r+strapT*0.85, rr, rr, rr*0.7, 4, 6)
		p.langets.addSphere(0, ry, -(r + strapT*0.85), rr, rr, rr*0.7, 4, 6)
	}
}

func mhlbBuildButtCap(p *mhlbParts, preset string, y0, buttLen, r float64) {
	collarH := buttLen * 0.35
	spikeH := buttLen - collarH
	collarY0 := y0 + spikeH

	switch preset {
	case "guandao":
		// Heavy faceted counterweight pommel with flared ring.
		p.butt.addTaperedPrism(0, 0, collarY0, y0+buttLen, r*1.12, r*1.12, r*1.04, r*1.04, 12, 0, true, true)
		p.butt.addTorusRing(0, collarY0, 0, r*1.25, r*0.24, 12, 6)
		p.butt.addTaperedPrism(0, 0, y0+spikeH*0.35, collarY0, r*1.35, r*1.35, r*1.12, r*1.12, 8, 0, true, true)
		p.butt.addTaperedPrism(0, 0, y0, y0+spikeH*0.35, 0.002, 0.002, r*1.35, r*1.35, 8, 0, false, true)
	case "ceremonial":
		// Ornate tiered brass finial butt-cap.
		p.butt.addTaperedPrism(0, 0, collarY0, y0+buttLen, r*1.10, r*1.10, r*1.05, r*1.05, 10, 0, true, true)
		p.butt.addTorusRing(0, collarY0, 0, r*1.22, r*0.22, 12, 6)
		p.butt.addSphere(0, y0+spikeH*0.55, 0, r*1.15, spikeH*0.38, r*1.15, 6, 10)
		p.butt.addTaperedPrism(0, 0, y0, y0+spikeH*0.30, 0.002, 0.002, r*0.7, r*0.7, 8, 0, false, true)
	default:
		// Tapered steel butt-cap & ground spike.
		p.butt.addTaperedPrism(0, 0, collarY0, y0+buttLen, r*1.08, r*1.08, r*1.04, r*1.04, 8, math.Pi/8, true, true)
		p.butt.addTorusRing(0, collarY0, 0, r*1.14, r*0.18, 10, 6)
		p.butt.addTaperedPrism(0, 0, y0, collarY0, 0.0015, 0.0015, r*1.06, r*1.06, 4, math.Pi/4, false, true)
	}
}

func mhlbBuildSwissHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Socket sleeve around top of haft.
	sockH := headLen * 0.42
	p.langets.addTaperedPrism(0, 0, y0, y0+sockH, r*1.18, r*1.18, r*1.05, r*1.05, 8, math.Pi/8, true, true)
	p.langets.addTorusRing(0, y0+0.005, 0, r*1.24, r*0.20, 12, 6)

	// Tall 4-sided diamond-section thrusting spike.
	spikeBaseY := y0 + sockH*0.88
	spikeTopY := y0 + headLen
	spikeR := r * 0.92
	p.blade.addTaperedPrism(0, 0, spikeBaseY, spikeBaseY+(spikeTopY-spikeBaseY)*0.22, spikeR*1.1, spikeR*0.75, spikeR*0.75, spikeR*0.55, 4, 0, true, false)
	p.blade.addTaperedPrism(0, 0, spikeBaseY+(spikeTopY-spikeBaseY)*0.22, spikeTopY, spikeR*0.75, spikeR*0.55, 0.001, 0.001, 4, 0, false, false)

	// Crescent axe blade on +X side.
	axeY0 := y0 + sockH*0.04
	axeY1 := y0 + sockH*1.12
	axeW := headLen * (0.34 + rng.signed()*0.015)
	slices := make([]mhlbBladeSlice, 11)
	for i := range slices {
		t := float64(i) / float64(len(slices)-1)
		y := axeY0 + t*(axeY1-axeY0)
		// Sweeping crescent curve: flares wider at top and bottom horns, gentle convex belly.
		bell := math.Sin(t * math.Pi)
		horn := math.Pow(math.Abs(t*2.0-1.0), 1.6)
		edgeX := r*1.1 + axeW*(0.72+0.26*bell+0.12*horn)
		// Slight angled forward sweep toward top.
		edgeX += (t - 0.5) * axeW * 0.14
		backX := r * 0.85
		spineX := backX + (edgeX-backX)*0.32
		thick := r * (0.36 - 0.14*horn)
		slices[i] = mhlbBladeSlice{
			y:      y,
			backX:  backX,
			spineX: spineX,
			edgeX:  edgeX,
			halfT:  thick,
			backT:  r * 0.42,
		}
	}
	p.blade.addBeveledBlade(slices)

	// Rear armor-piercing fluke hook on -X side.
	flukeY := y0 + sockH*0.56
	flukeSpan := headLen * 0.28
	flukePts := []mhlbVec3{
		mhlbV3(-r*0.8, flukeY+0.012, 0),
		mhlbV3(-r*0.8-flukeSpan*0.35, flukeY+0.006, 0),
		mhlbV3(-r*0.8-flukeSpan*0.72, flukeY-0.016, 0),
		mhlbV3(-r*0.8-flukeSpan, flukeY-0.052, 0),
	}
	flukeRad := []float64{r * 0.58, r * 0.46, r * 0.28, 0.0015}
	p.blade.addSweptTube(flukePts, flukeRad, 4, true, false)
}

func mhlbBuildPoleaxeHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Circular steel rondel handguard below the head.
	rondelY := y0 - r*3.2
	rondelR := r * 3.4
	p.langets.addTaperedPrism(0, 0, rondelY, rondelY+r*0.45, rondelR, rondelR, rondelR*0.92, rondelR*0.92, 16, 0, true, true)
	p.langets.addTorusRing(0, rondelY+r*0.22, 0, rondelR*0.98, r*0.18, 16, 6)

	// Heavy square socket block.
	sockH := headLen * 0.36
	p.langets.addBox(0, y0+sockH*0.5, 0, r*2.5, sockH, r*2.3)

	// Top diamond thrusting spike.
	spikeY0 := y0 + sockH
	spikeY1 := y0 + headLen
	p.blade.addTaperedPrism(0, 0, spikeY0, spikeY1, r*0.85, r*0.85, 0.0012, 0.0012, 4, 0, true, false)

	// Compact convex axe bit on +X.
	axeY0 := y0 + sockH*0.05
	axeY1 := y0 + sockH*0.98
	axeW := headLen * (0.28 + rng.signed()*0.015)
	slices := make([]mhlbBladeSlice, 9)
	for i := range slices {
		t := float64(i) / float64(len(slices)-1)
		y := axeY0 + t*(axeY1-axeY0)
		arch := math.Sin(t * math.Pi)
		edgeX := r*1.1 + axeW*(0.58+0.42*arch)
		backX := r * 0.95
		spineX := backX + (edgeX-backX)*0.36
		slices[i] = mhlbBladeSlice{
			y:      y,
			backX:  backX,
			spineX: spineX,
			edgeX:  edgeX,
			halfT:  r * 0.42,
			backT:  r * 0.48,
		}
	}
	p.blade.addBeveledBlade(slices)

	// Heavy knight's hammer face with 4 pyramidal striking prongs on -X.
	hamY := y0 + sockH*0.54
	hamNeck := headLen * 0.14
	p.blade.addBox(-(r + hamNeck*0.5), hamY, 0, hamNeck, sockH*0.44, r*1.9)
	faceX := -(r + hamNeck)
	p.blade.addBox(faceX-r*0.4, hamY, 0, r*0.8, sockH*0.54, r*2.2)
	// Four striking prongs protruding from hammer face.
	prongOffsets := [][2]float64{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
	for _, off := range prongOffsets {
		py := hamY + off[0]*sockH*0.16
		pz := off[1] * r * 0.65
		prongPts := []mhlbVec3{
			mhlbV3(faceX-r*0.75, py, pz),
			mhlbV3(faceX-r*1.55, py, pz),
		}
		p.blade.addSweptTube(prongPts, []float64{r * 0.34, 0.0015}, 4, true, false)
	}

	// Curved armor-piercing rear beak angled from upper-rear socket (-X / +Y).
	beakY := y0 + sockH*0.88
	beakSpan := headLen * 0.25
	beakPts := []mhlbVec3{
		mhlbV3(-r*0.8, beakY, 0),
		mhlbV3(-r*0.8-beakSpan*0.45, beakY+0.015, 0),
		mhlbV3(-r*0.8-beakSpan, beakY-0.018, 0),
	}
	p.blade.addSweptTube(beakPts, []float64{r * 0.48, r * 0.30, 0.0015}, 4, true, false)
}

func mhlbBuildBardicheHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Upper and lower socket collars gripping the hardwood haft.
	upperSockY := y0 + headLen*0.56
	lowerSockY := y0 - headLen*0.10
	p.langets.addTaperedPrism(0, 0, upperSockY-r*1.8, upperSockY+r*1.8, r*1.24, r*1.24, r*1.20, r*1.20, 8, math.Pi/8, true, true)
	p.langets.addTaperedPrism(0, 0, lowerSockY-r*1.4, lowerSockY+r*1.4, r*1.24, r*1.24, r*1.22, r*1.22, 8, math.Pi/8, true, true)

	// Lower tang bar connecting the lower horn of the cleaver back to the lower socket.
	tangPts := []mhlbVec3{
		mhlbV3(r*0.9, lowerSockY, 0),
		mhlbV3(r*0.9+headLen*0.14, lowerSockY+headLen*0.07, 0),
		mhlbV3(r*0.9+headLen*0.19, y0+headLen*0.12, 0),
	}
	p.langets.addSweptTube(tangPts, []float64{r * 0.44, r * 0.36, r * 0.34}, 6, true, true)

	// Upper tang bar connecting upper socket to blade back.
	p.langets.addBox(r*1.2+headLen*0.06, upperSockY, 0, headLen*0.14, r*2.4, r*0.85)

	// Long sweeping crescent cleaver blade along +X, rising to an elongated upper point.
	bladeY0 := y0 + headLen*0.06
	bladeY1 := y0 + headLen
	bladeW := headLen * (0.30 + rng.signed()*0.015)
	slices := make([]mhlbBladeSlice, 15)
	for i := range slices {
		t := float64(i) / float64(len(slices)-1)
		y := bladeY0 + t*(bladeY1-bladeY0)
		// Sweeping convex front edge, concave inner back curve.
		belly := math.Sin(t * math.Pi)
		backCurve := r*1.1 + headLen*0.14*(1.0-0.65*belly) - t*headLen*0.05
		if t > 0.78 {
			// Taper smoothly to the high thrusting point.
			tipT := (t - 0.78) / 0.22
			backCurve = backCurve*(1.0-tipT) + (r*1.2+bladeW*0.62)*tipT
		}
		edgeX := r*1.1 + bladeW*(0.52+0.54*belly)
		if t > 0.85 {
			tipT := (t - 0.85) / 0.15
			edgeX = edgeX*(1.0-tipT) + (r*1.2+bladeW*0.65)*tipT
		}
		spineX := backCurve + (edgeX-backCurve)*0.30
		halfT := r * (0.34 * (1.0 - 0.55*math.Pow(t, 2)))
		slices[i] = mhlbBladeSlice{
			y:      y,
			backX:  backCurve,
			spineX: spineX,
			edgeX:  edgeX,
			halfT:  halfT,
			backT:  halfT * 0.9,
		}
	}
	p.blade.addBeveledBlade(slices)
}

func mhlbBuildGlaiveHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Sculpted socket ferrule & bolster ring.
	sockH := headLen * 0.20
	p.langets.addTaperedPrism(0, 0, y0, y0+sockH, r*1.20, r*1.20, r*1.08, r*1.08, 10, 0, true, true)
	p.langets.addTorusRing(0, y0+sockH, 0, r*1.32, r*0.24, 12, 6)

	// Broad curved single-edged European glaive blade rising from socket to y0+headLen.
	bladeY0 := y0 + sockH
	bladeY1 := y0 + headLen
	bladeW := headLen * (0.19 + rng.signed()*0.01)
	slices := make([]mhlbBladeSlice, 14)
	for i := range slices {
		t := float64(i) / float64(len(slices)-1)
		y := bladeY0 + t*(bladeY1-bladeY0)
		// Gentle rearward curve along the spine, sweeping convex cutting edge on +X.
		curveX := -headLen * 0.07 * math.Pow(t, 1.7)
		width := bladeW * (0.52 + 0.56*math.Sin(math.Pow(t, 0.75)*math.Pi))
		if t > 0.88 {
			width *= (1.0 - (t-0.88)/0.12)
		}
		backX := curveX - width*0.28
		edgeX := curveX + width*0.72
		spineX := backX + (edgeX-backX)*0.26
		halfT := r * 0.42 * (1.0 - 0.65*t)
		slices[i] = mhlbBladeSlice{
			y:      y,
			backX:  backX,
			spineX: spineX,
			edgeX:  edgeX,
			halfT:  halfT,
			backT:  halfT * 0.92,
		}
	}
	p.blade.addBeveledBlade(slices)

	// Prominent rear parrying spur/hook on the dull back edge (-X).
	spurY := bladeY0 + (bladeY1-bladeY0)*0.34
	spurSpan := headLen * 0.16
	spurPts := []mhlbVec3{
		mhlbV3(-r*0.6, spurY, 0),
		mhlbV3(-r*0.6-spurSpan*0.55, spurY-0.010, 0),
		mhlbV3(-r*0.6-spurSpan, spurY-0.036, 0),
	}
	p.blade.addSweptTube(spurPts, []float64{r * 0.40, r * 0.25, 0.0015}, 4, true, false)
}

func mhlbBuildGuandaoHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Ornate dragon-collar guard at blade base.
	collarH := headLen * 0.14
	p.langets.addTaperedPrism(0, 0, y0, y0+collarH, r*1.32, r*1.32, r*1.72, r*1.45, 12, 0, true, true)
	p.langets.addTorusRing(0, y0+collarH*0.18, 0, r*1.55, r*0.26, 14, 6)
	p.langets.addTorusRing(0, y0+collarH*0.92, 0, r*1.85, r*0.30, 14, 6)
	// Flared dragon-collar side wings.
	p.langets.addBox(0, y0+collarH*0.72, 0, r*4.6, collarH*0.42, r*1.35)

	// Heavy crescent moon blade: broad belly curving forward then sweeping upward to tip.
	bladeY0 := y0 + collarH
	bladeY1 := y0 + headLen
	bladeW := headLen * (0.26 + rng.signed()*0.015)
	slices := make([]mhlbBladeSlice, 16)
	for i := range slices {
		t := float64(i) / float64(len(slices)-1)
		y := bladeY0 + t*(bladeY1-bladeY0)
		// Heavy curved spine sweeping slightly -X then curling +X near tip.
		spineShift := -headLen*0.06*math.Sin(t*math.Pi) + headLen*0.04*t*t
		belly := math.Sin(math.Pow(t, 0.72) * math.Pi)
		width := bladeW * (0.45 + 0.75*belly)
		if t > 0.86 {
			width *= (1.0 - (t-0.86)/0.14)
		}
		backX := spineShift - width*0.26
		edgeX := spineShift + width*0.74
		spineX := backX + (edgeX-backX)*0.24
		halfT := r * 0.46 * (1.0 - 0.58*t)
		slices[i] = mhlbBladeSlice{
			y:      y,
			backX:  backX,
			spineX: spineX,
			edgeX:  edgeX,
			halfT:  halfT,
			backT:  halfT * 0.95,
		}
	}
	p.blade.addBeveledBlade(slices)

	// Dorsal spine hook/notch characteristic of heavy guandao blades.
	hookY := bladeY0 + (bladeY1-bladeY0)*0.62
	hookSpan := headLen * 0.11
	hookPts := []mhlbVec3{
		mhlbV3(-bladeW*0.28, hookY, 0),
		mhlbV3(-bladeW*0.28-hookSpan*0.65, hookY+0.012, 0),
		mhlbV3(-bladeW*0.28-hookSpan, hookY-0.014, 0),
	}
	p.blade.addSweptTube(hookPts, []float64{r * 0.36, r * 0.24, 0.0015}, 4, true, false)
}

func mhlbBuildCeremonialHead(p *mhlbParts, y0, headLen, r float64, rng *mhlbRNG) {
	// Ornate fluted socket & gilded collar rings.
	sockH := headLen * 0.40
	p.langets.addTaperedPrism(0, 0, y0, y0+sockH, r*1.26, r*1.26, r*1.12, r*1.12, 12, 0, true, true)
	p.langets.addTorusRing(0, y0+0.006, 0, r*1.38, r*0.24, 14, 6)
	p.langets.addTorusRing(0, y0+sockH*0.5, 0, r*1.30, r*0.18, 14, 6)
	p.langets.addTorusRing(0, y0+sockH, 0, r*1.34, r*0.22, 14, 6)

	// Tall flamboyant thrusting spike with subtle sinusoidal wave.
	spikeY0 := y0 + sockH*0.92
	spikeY1 := y0 + headLen
	spikeSteps := 10
	spikePts := make([]mhlbVec3, spikeSteps)
	spikeRads := make([]float64, spikeSteps)
	for i := 0; i < spikeSteps; i++ {
		t := float64(i) / float64(spikeSteps-1)
		y := spikeY0 + t*(spikeY1-spikeY0)
		wave := math.Sin(t*3.0*math.Pi) * r * 0.42 * (1.0 - t)
		spikePts[i] = mhlbV3(wave, y, 0)
		spikeRads[i] = r*0.92*(1.0-t) + 0.0012
	}
	p.blade.addSweptTube(spikePts, spikeRads, 4, true, false)

	// Pierced crescent blade on +X: upper & lower sweeping arms framing an open cutout + central medallion bridge.
	axeY0 := y0 - sockH*0.04
	axeY1 := y0 + sockH*1.18
	axeW := headLen * (0.38 + rng.signed()*0.015)

	// Upper arm of pierced crescent.
	upperSlices := make([]mhlbBladeSlice, 7)
	for i := range upperSlices {
		t := float64(i) / float64(len(upperSlices)-1)
		y := (axeY0+axeY1)*0.54 + t*(axeY1-(axeY0+axeY1)*0.54)
		backX := r*1.1 + axeW*(0.38*math.Sin(t*math.Pi*0.7))
		edgeX := r*1.1 + axeW*(0.76+0.26*t)
		spineX := backX + (edgeX-backX)*0.40
		upperSlices[i] = mhlbBladeSlice{
			y: y, backX: backX, spineX: spineX, edgeX: edgeX,
			halfT: r * 0.30, backT: r * 0.24,
		}
	}
	p.blade.addBeveledBlade(upperSlices)

	// Lower arm of pierced crescent.
	lowerSlices := make([]mhlbBladeSlice, 7)
	for i := range lowerSlices {
		t := float64(i) / float64(len(lowerSlices)-1)
		y := axeY0 + t*((axeY0+axeY1)*0.46-axeY0)
		backX := r*1.1 + axeW*(0.38*math.Sin((1.0-t)*math.Pi*0.7))
		edgeX := r*1.1 + axeW*(1.02-0.26*t)
		spineX := backX + (edgeX-backX)*0.40
		lowerSlices[i] = mhlbBladeSlice{
			y: y, backX: backX, spineX: spineX, edgeX: edgeX,
			halfT: r * 0.30, backT: r * 0.24,
		}
	}
	p.blade.addBeveledBlade(lowerSlices)

	// Outer crescent rim joining upper & lower arms across the open pierced center.
	rimSlices := make([]mhlbBladeSlice, 9)
	for i := range rimSlices {
		t := float64(i) / float64(len(rimSlices)-1)
		y := axeY0 + (axeY1-axeY0)*(0.24+0.52*t)
		arch := math.Sin(t * math.Pi)
		backX := r*1.1 + axeW*(0.58+0.12*arch)
		edgeX := r*1.1 + axeW*(0.92+0.12*arch)
		spineX := backX + (edgeX-backX)*0.36
		rimSlices[i] = mhlbBladeSlice{
			y: y, backX: backX, spineX: spineX, edgeX: edgeX,
			halfT: r * 0.28, backT: r * 0.22,
		}
	}
	p.blade.addBeveledBlade(rimSlices)

	// Decorative gilded bridge & brass rivet rosette in the pierced opening.
	midY := (axeY0 + axeY1) * 0.5
	p.langets.addBox(r*1.1+axeW*0.34, midY, 0, axeW*0.58, r*0.72, r*0.56)
	p.langets.addSphere(r*1.1+axeW*0.36, midY, r*0.32, r*0.34, r*0.34, r*0.22, 5, 8)
	p.langets.addSphere(r*1.1+axeW*0.36, midY, -r*0.32, r*0.34, r*0.34, r*0.22, 5, 8)

	// Twin scroll-curved rear flukes on -X.
	flukeSpan := headLen * 0.26
	upperFluke := []mhlbVec3{
		mhlbV3(-r*0.9, midY+sockH*0.18, 0),
		mhlbV3(-r*0.9-flukeSpan*0.55, midY+sockH*0.28, 0),
		mhlbV3(-r*0.9-flukeSpan, midY+sockH*0.14, 0),
	}
	lowerFluke := []mhlbVec3{
		mhlbV3(-r*0.9, midY-sockH*0.16, 0),
		mhlbV3(-r*0.9-flukeSpan*0.55, midY-sockH*0.22, 0),
		mhlbV3(-r*0.9-flukeSpan, midY-sockH*0.36, 0),
	}
	p.blade.addSweptTube(upperFluke, []float64{r * 0.44, r * 0.28, 0.0015}, 4, true, false)
	p.blade.addSweptTube(lowerFluke, []float64{r * 0.44, r * 0.28, 0.0015}, 4, true, false)
}

func mhlbBuildTassel(p *mhlbParts, preset string, yTop, r, length float64, rng *mhlbRNG) {
	// Braided silk cord collar around the shaft.
	p.tassel.addTorusRing(0, yTop, 0, r*1.32, r*0.34, 14, 6)
	p.tassel.addTorusRing(0, yTop-r*0.52, 0, r*1.38, r*0.28, 14, 6)

	// Hanging silk strands flaring slightly outward around the shaft.
	strands := 12
	tasselLen := length * 0.105
	if preset == "guandao" || preset == "ceremonial" {
		strands = 16
		tasselLen = length * 0.135
	}
	for i := 0; i < strands; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(strands)
		ca, sa := math.Cos(ang), math.Sin(ang)
		jitter := 1.0 + rng.signed()*0.12
		sLen := tasselLen * jitter
		flare := r * (2.1 + rng.float64()*0.8)
		sway := rng.signed() * r * 0.35

		pts := []mhlbVec3{
			mhlbV3(ca*r*1.32, yTop-r*0.4, sa*r*1.32),
			mhlbV3(ca*(r*1.4+flare*0.45)+sa*sway*0.5, yTop-sLen*0.38, sa*(r*1.4+flare*0.45)-ca*sway*0.5),
			mhlbV3(ca*(r*1.4+flare*0.85)+sa*sway, yTop-sLen*0.76, sa*(r*1.4+flare*0.85)-ca*sway),
			mhlbV3(ca*(r*1.4+flare)+sa*sway*1.2, yTop-sLen, sa*(r*1.4+flare)-ca*sway*1.2),
		}
		rads := []float64{r * 0.24, r * 0.21, r * 0.16, r * 0.08}
		p.tassel.addSweptTube(pts, rads, 5, true, true)
	}
}

func mhlbBuildArmoryRack(p *mhlbParts, yBase, length, r float64) {
	// Stepped hardwood plinth resting at y = 0.
	baseW := math.Max(0.32, length*0.18)
	baseD := math.Max(0.26, length*0.14)
	step1H := 0.036
	step2H := 0.028

	p.shaft.addBox(0, step1H*0.5, -baseD*0.12, baseW, step1H, baseD)
	p.shaft.addBox(0, step1H+step2H*0.5, -baseD*0.12, baseW*0.82, step2H, baseD*0.78)

	// Corner iron reinforcing brackets on the plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.langets.addBox(sx*(baseW*0.48), step1H*0.52, -baseD*0.12+sz*(baseD*0.48), 0.024, step1H*0.9, 0.024)
		}
	}

	// Lower iron cup socket receiving the polearm butt.
	cupY0 := step1H + step2H
	cupH := math.Max(0.055, yBase-cupY0+0.04)
	p.langets.addTaperedPrism(0, 0, cupY0, cupY0+cupH, r*2.1, r*2.1, r*1.75, r*1.75, 10, 0, true, true)
	p.langets.addTorusRing(0, cupY0+cupH, 0, r*1.82, r*0.24, 12, 6)

	// Rear vertical wooden upright column standing behind the shaft (-Z).
	postZ := -(r*3.6 + 0.04)
	postH := length * 0.56
	postW := r * 2.6
	p.shaft.addBox(0, cupY0+postH*0.5, postZ, postW, postH, postW)
	// Decorative finial cap on the rear column.
	p.langets.addTaperedPrism(0, postZ, cupY0+postH, cupY0+postH+0.04, postW*0.65, postW*0.65, 0.004, 0.004, 4, math.Pi/4, true, false)

	// Upper iron cradle arm & open C-collar gripping the shaft.
	cradleY := cupY0 + postH*0.86
	armLen := math.Abs(postZ)
	p.langets.addBox(0, cradleY, postZ*0.5, r*1.1, r*1.2, armLen)
	p.langets.addTorusRing(0, cradleY, 0, r*1.45, r*0.28, 14, 6)

	// Mid-height iron brace strap.
	midY := cupY0 + postH*0.42
	p.langets.addBox(0, midY, postZ*0.5, r*0.95, r*1.0, armLen)
	p.langets.addTorusRing(0, midY, 0, r*1.40, r*0.24, 14, 6)
}

func mhlbGroundAndScale(p *mhlbParts, scale float64) {
	minY := math.Inf(1)
	for _, sm := range p.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	s := float32(scale)
	offY := float32(minY)
	for _, sm := range p.all() {
		for i := range sm.positions {
			v := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: v.X * s,
				Y: (v.Y - offY) * s,
				Z: v.Z * s,
			}
		}
	}
}

func mhlbBuildMaterials(preset, finish string) [6]scenemodel.Material {
	// Blade metal finish presets.
	bladeCol := math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0}
	bladeRough := float32(0.26)
	bladeMetal := float32(0.92)

	langetCol := math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1.0}
	langetRough := float32(0.48)
	langetMetal := float32(0.84)

	buttCol := math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.47, W: 1.0}
	buttRough := float32(0.36)
	buttMetal := float32(0.88)

	switch finish {
	case "darkiron":
		bladeCol = math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0}
		bladeRough = 0.44
		bladeMetal = 0.86
		langetCol = math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0}
		langetRough = 0.56
		buttCol = math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0}
		buttRough = 0.48
	case "gilded":
		bladeCol = math3d.Vec4{X: 0.88, Y: 0.72, Z: 0.30, W: 1.0}
		bladeRough = 0.20
		bladeMetal = 0.95
		langetCol = math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.22, W: 1.0}
		langetRough = 0.26
		langetMetal = 0.92
		buttCol = math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.26, W: 1.0}
		buttRough = 0.24
		buttMetal = 0.94
	case "weathered":
		bladeCol = math3d.Vec4{X: 0.44, Y: 0.40, Z: 0.36, W: 1.0}
		bladeRough = 0.62
		bladeMetal = 0.68
		langetCol = math3d.Vec4{X: 0.26, Y: 0.20, Z: 0.16, W: 1.0}
		langetRough = 0.72
		langetMetal = 0.58
		buttCol = math3d.Vec4{X: 0.32, Y: 0.28, Z: 0.24, W: 1.0}
		buttRough = 0.66
		buttMetal = 0.62
	}

	// Ceremonial preset accents langets/rivets with warm brass even on steel finish.
	if preset == "ceremonial" && finish == "steel" {
		langetCol = math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.24, W: 1.0}
		langetRough = 0.26
		langetMetal = 0.92
		buttCol = langetCol
		buttRough = 0.26
	}

	// Hardwood shaft & leather/velvet grip & silk tassel.
	shaftCol := math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.12, W: 1.0}  // ash/walnut
	gripCol := math3d.Vec4{X: 0.16, Y: 0.10, Z: 0.06, W: 1.0}   // dark leather
	tasselCol := math3d.Vec4{X: 0.64, Y: 0.08, Z: 0.09, W: 1.0} // crimson silk

	switch preset {
	case "bardiche", "poleaxe":
		shaftCol = math3d.Vec4{X: 0.24, Y: 0.15, Z: 0.09, W: 1.0} // dark walnut
	case "guandao":
		shaftCol = math3d.Vec4{X: 0.28, Y: 0.11, Z: 0.08, W: 1.0} // lacquered rosewood
		tasselCol = math3d.Vec4{X: 0.74, Y: 0.06, Z: 0.07, W: 1.0}
	case "ceremonial":
		shaftCol = math3d.Vec4{X: 0.18, Y: 0.10, Z: 0.07, W: 1.0}
		gripCol = math3d.Vec4{X: 0.46, Y: 0.06, Z: 0.10, W: 1.0}   // royal crimson velvet
		tasselCol = math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.18, W: 1.0} // gold silk
	}

	return [6]scenemodel.Material{
		{Name: "halberd_blade", BaseColor: bladeCol, Roughness: bladeRough, Metallic: bladeMetal},
		{Name: "halberd_langets", BaseColor: langetCol, Roughness: langetRough, Metallic: langetMetal},
		{Name: "halberd_shaft", BaseColor: shaftCol, Roughness: 0.68, Metallic: 0.04},
		{Name: "halberd_grip", BaseColor: gripCol, Roughness: 0.82, Metallic: 0.02},
		{Name: "halberd_tassel", BaseColor: tasselCol, Roughness: 0.76, Metallic: 0.06},
		{Name: "halberd_butt", BaseColor: buttCol, Roughness: buttRough, Metallic: buttMetal},
	}
}

func mhlbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mhlbWriteGLB(outPath string, opts mhlbOptions) (mhlbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhlbReport{}, errors.New("gen mesh halberd: output path is required")
	}

	built, rep, err := mhlbBuildHalberd(opts)
	if err != nil {
		return mhlbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhlbReport{}, fmt.Errorf("gen mesh halberd: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mhlbReport{}, fmt.Errorf("gen mesh halberd: mkdir: %w", err)
	}
	if err := mhlbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhlbReport{}, fmt.Errorf("gen mesh halberd: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhlbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhalberd-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
