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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcrusherCommand = &clikit.Command{
	Name:    "meshcrusher",
	Summary: "Generate procedural quarry jaw-crusher, scrapyard shredder, trommel screen, stamp mill, mobile crusher, and sci-fi ore-refiner GLBs",
	Define:  mcrsCrusherDefine,
}

const (
	mcrsDefaultPreset = "jaw"
	mcrsDefaultScale  = 1.0
	mcrsDefaultSeed   = int64(1)
)

type mcrsOptions struct {
	Preset  string
	Scale   float64
	Ore     bool
	Catwalk bool
	Color   string
	Seed    int64
}

type mcrsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Ore       bool       `json:"ore"`
	Catwalk   bool       `json:"catwalk"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrsCrusherResult struct {
	clikit.Result
	mcrsReport
}

func mcrsCrusherDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		ore     bool
		catwalk bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcrsDefaultPreset, "crusher `style`: jaw, shredder, trommel, stamp, mobile, or scifi")
	fs.Float64Var(&scale, "scale", mcrsDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.BoolVar(&ore, "ore", true, "include crushed rock and ore chunks in hopper and chute")
	fs.BoolVar(&catwalk, "catwalk", true, "include steel operator service platform and guardrail")
	fs.StringVar(&color, "color", "", "finish `palette`: yellow, blue, rusted, industrial, or scifi (default: style palette)")
	fs.Int64Var(&seed, "seed", mcrsDefaultSeed, "deterministic PRNG `seed` for rock and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crusher takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crusher needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if preset == "" {
			preset = mcrsDefaultPreset
		}
		switch preset {
		case "jaw", "shredder", "trommel", "stamp", "mobile", "scifi":
		default:
			return clikit.Usagef("-style must be jaw, shredder, trommel, stamp, mobile, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "yellow", "blue", "rusted", "industrial", "scifi":
			default:
				return clikit.Usagef("-color must be yellow, blue, rusted, industrial, or scifi, got %q", color)
			}
		}

		opts := mcrsOptions{
			Preset:  preset,
			Scale:   scale,
			Ore:     ore,
			Catwalk: catwalk,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mcrsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrsCrusherResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcrusher"},
			mcrsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, ore=%t, catwalk=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Ore, rep.Catwalk, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mcrsRNG is a deterministic SplitMix64 PRNG so CPU output is identical across runs and platforms.
type mcrsRNG struct {
	state uint64
}

func mcrsNewRNG(seed int64) *mcrsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrsRNG{state: s}
}

func (r *mcrsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrsRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mcrsVec3 struct {
	x, y, z float64
}

func mcrsV(x, y, z float64) mcrsVec3 { return mcrsVec3{x, y, z} }

func (v mcrsVec3) add(o mcrsVec3) mcrsVec3 { return mcrsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcrsVec3) sub(o mcrsVec3) mcrsVec3 { return mcrsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcrsVec3) mul(s float64) mcrsVec3  { return mcrsVec3{v.x * s, v.y * s, v.z * s} }
func (v mcrsVec3) dot(o mcrsVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mcrsVec3) cross(o mcrsVec3) mcrsVec3 {
	return mcrsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mcrsVec3) length() float64 { return math.Sqrt(v.dot(v)) }
func (v mcrsVec3) norm() mcrsVec3 {
	l := v.length()
	if l <= 1e-12 {
		return mcrsVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

func mcrsOrthoBasis(axis mcrsVec3) (mcrsVec3, mcrsVec3, mcrsVec3) {
	w := axis.norm()
	ref := mcrsV(0, 1, 0)
	if math.Abs(w.y) > 0.92 {
		ref = mcrsV(1, 0, 0)
	}
	u := ref.cross(w).norm()
	v := w.cross(u).norm()
	return u, v, w
}

type mcrsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcrsSubmesh) addVertex(p, n mcrsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcrsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcrsSubmesh) addQuadFlat(p0, p1, p2, p3 mcrsVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	uLen := p1.sub(p0).length()
	vLen := p3.sub(p0).length()
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uLen, 0)
	i2 := s.addVertex(p2, n, uLen, vLen)
	i3 := s.addVertex(p3, n, 0, vLen)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcrsSubmesh) addTriFlat(p0, p1, p2 mcrsVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 0.5, 1)
	s.addTri(i0, i1, i2)
}

func (s *mcrsSubmesh) addOrientedBox(center, ux, uy, uz mcrsVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx := ux.mul(sx * 0.5)
	hy := uy.mul(sy * 0.5)
	hz := uz.mul(sz * 0.5)

	p := func(ax, ay, az float64) mcrsVec3 {
		return center.add(hx.mul(ax)).add(hy.mul(ay)).add(hz.mul(az))
	}

	// +X, -X, +Y, -Y, +Z, -Z faces with outward CCW winding
	s.addQuadFlat(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	s.addQuadFlat(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	s.addQuadFlat(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	s.addQuadFlat(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
	s.addQuadFlat(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	s.addQuadFlat(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
}

func (s *mcrsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(mcrsV(cx, cy, cz), mcrsV(1, 0, 0), mcrsV(0, 1, 0), mcrsV(0, 0, 1), sx, sy, sz)
}

func (s *mcrsSubmesh) addBeam(p0, p1 mcrsVec3, width, height float64) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 {
		return
	}
	ux := dir.mul(1.0 / length)
	ref := mcrsV(0, 1, 0)
	if math.Abs(ux.y) > 0.92 {
		ref = mcrsV(0, 0, 1)
	}
	uz := ux.cross(ref).norm()
	uy := uz.cross(ux).norm()
	mid := p0.add(p1).mul(0.5)
	s.addOrientedBox(mid, ux, uy, uz, length, height, width)
}

func (s *mcrsSubmesh) addIBeam(p0, p1 mcrsVec3, height, flangeW, webT float64) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 {
		return
	}
	ux := dir.mul(1.0 / length)
	ref := mcrsV(0, 1, 0)
	if math.Abs(ux.y) > 0.92 {
		ref = mcrsV(0, 0, 1)
	}
	uz := ux.cross(ref).norm()
	uy := uz.cross(ux).norm()
	mid := p0.add(p1).mul(0.5)

	flangeT := webT * 1.15
	webH := math.Max(height-2*flangeT, webT)
	s.addOrientedBox(mid, ux, uy, uz, length, webH, webT)
	s.addOrientedBox(mid.add(uy.mul((height-flangeT)*0.5)), ux, uy, uz, length, flangeT, flangeW)
	s.addOrientedBox(mid.sub(uy.mul((height-flangeT)*0.5)), ux, uy, uz, length, flangeT, flangeW)
}

func (s *mcrsSubmesh) addCylinder(p0, p1 mcrsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 || segs < 3 {
		return
	}
	u, v, w := mcrsOrthoBasis(dir)
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nRad := length / slopeLen
	nAx := dr / slopeLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		normal := radial.mul(nRad).add(w.mul(nAx)).norm()
		s.addVertex(p0.add(radial.mul(r0)), normal, t, 0)
		s.addVertex(p1.add(radial.mul(r1)), normal, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := w.mul(-1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(u.mul(ca * r0)).add(v.mul(sa * r0))
			s.addVertex(pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(u.mul(ca * r1)).add(v.mul(sa * r1))
			s.addVertex(pt, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (s *mcrsSubmesh) addHollowCylinder(p0, p1 mcrsVec3, rOut, rIn float64, segs int) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 || segs < 3 || rOut <= rIn {
		return
	}
	u, v, w := mcrsOrthoBasis(dir)

	// Outer wall
	outBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		s.addVertex(p0.add(radial.mul(rOut)), radial, t, 0)
		s.addVertex(p1.add(radial.mul(rOut)), radial, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := outBase + uint32(i*2)
		s.addTri(i0, i0+2, i0+3)
		s.addTri(i0, i0+3, i0+1)
	}

	// Inner wall (inward normals, reversed winding)
	inBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		s.addVertex(p0.add(radial.mul(rIn)), radial.mul(-1), t, 0)
		s.addVertex(p1.add(radial.mul(rIn)), radial.mul(-1), t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := inBase + uint32(i*2)
		s.addTri(i0, i0+3, i0+2)
		s.addTri(i0, i0+1, i0+3)
	}

	// End ring at p0 (normal = -w)
	r0Base := uint32(len(s.positions))
	n0 := w.mul(-1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		s.addVertex(p0.add(radial.mul(rOut)), n0, t, 1)
		s.addVertex(p0.add(radial.mul(rIn)), n0, t, 0)
	}
	for i := 0; i < segs; i++ {
		i0 := r0Base + uint32(i*2)
		s.addTri(i0, i0+1, i0+3)
		s.addTri(i0, i0+3, i0+2)
	}

	// End ring at p1 (normal = +w)
	r1Base := uint32(len(s.positions))
	n1 := w
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		s.addVertex(p1.add(radial.mul(rOut)), n1, t, 1)
		s.addVertex(p1.add(radial.mul(rIn)), n1, t, 0)
	}
	for i := 0; i < segs; i++ {
		i0 := r1Base + uint32(i*2)
		s.addTri(i0, i0+2, i0+3)
		s.addTri(i0, i0+3, i0+1)
	}
}

func (s *mcrsSubmesh) addSpokedFlywheel(center, axis mcrsVec3, rOut, rIn, width float64, spokes, segs int) {
	u, v, w := mcrsOrthoBasis(axis)
	p0 := center.sub(w.mul(width * 0.5))
	p1 := center.add(w.mul(width * 0.5))
	s.addHollowCylinder(p0, p1, rOut, rIn, segs)

	hubR := rIn * 0.34
	s.addCylinder(center.sub(w.mul(width*0.62)), center.add(w.mul(width*0.62)), hubR, hubR, 14, true, true)

	spokeW := math.Max(width*0.42, 0.06)
	spokeT := math.Max(rOut*0.09, 0.05)
	spokeLen := rIn - hubR*0.7
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		dir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		tan := w.cross(dir).norm()
		mid := center.add(dir.mul(hubR*0.7 + spokeLen*0.5))
		s.addOrientedBox(mid, dir, tan, w, spokeLen, spokeT, spokeW)
	}
}

func (s *mcrsSubmesh) addFlaredHopper(cx, yBot, cz, wBot, dBot, wTop, dTop, height, wallT float64) {
	yTop := yBot + height
	// Four sloped walls constructed as thick oriented plates
	addWall := func(b0, b1, t1, t0 mcrsVec3) {
		edgeX := b1.sub(b0)
		lenX := edgeX.length()
		if lenX <= 1e-6 {
			return
		}
		ux := edgeX.mul(1.0 / lenX)
		midBot := b0.add(b1).mul(0.5)
		midTop := t0.add(t1).mul(0.5)
		upVec := midTop.sub(midBot)
		lenY := upVec.length()
		uy := upVec.mul(1.0 / lenY)
		uz := ux.cross(uy).norm()
		// Tapered prism using 8 vertices (outer & inner)
		oB0 := b0
		oB1 := b1
		oT1 := t1
		oT0 := t0
		inOff := uz.mul(wallT)
		iB0 := b0.add(inOff)
		iB1 := b1.add(inOff)
		iT1 := t1.add(inOff)
		iT0 := t0.add(inOff)

		// Outer face
		s.addQuadFlat(oB0, oT0, oT1, oB1)
		// Inner face
		s.addQuadFlat(iB1, iT1, iT0, iB0)
		// Top rim
		s.addQuadFlat(oT0, iT0, iT1, oT1)
		// Bottom rim
		s.addQuadFlat(iB0, iB1, oB1, oB0)
		// Left & right edges
		s.addQuadFlat(iB0, iT0, oT0, oB0)
		s.addQuadFlat(oB1, oT1, iT1, iB1)
	}

	hbX, hbZ := wBot*0.5, dBot*0.5
	htX, htZ := wTop*0.5, dTop*0.5

	bFL := mcrsV(cx-hbX, yBot, cz+hbZ)
	bFR := mcrsV(cx+hbX, yBot, cz+hbZ)
	bBR := mcrsV(cx+hbX, yBot, cz-hbZ)
	bBL := mcrsV(cx-hbX, yBot, cz-hbZ)

	tFL := mcrsV(cx-htX, yTop, cz+htZ)
	tFR := mcrsV(cx+htX, yTop, cz+htZ)
	tBR := mcrsV(cx+htX, yTop, cz-htZ)
	tBL := mcrsV(cx-htX, yTop, cz-htZ)

	// Front (+Z), Right (+X), Back (-Z), Left (-X)
	addWall(bFL, bFR, tFR, tFL)
	addWall(bFR, bBR, tBR, tFR)
	addWall(bBR, bBL, tBL, tBR)
	addWall(bBL, bFL, tFL, tBL)

	// Reinforced top lip flange around perimeter
	lipH := math.Max(wallT*1.4, 0.08)
	lipW := math.Max(wallT*1.8, 0.10)
	s.addBox(cx, yTop+lipH*0.5, cz+htZ, wTop+lipW, lipH, lipW)
	s.addBox(cx, yTop+lipH*0.5, cz-htZ, wTop+lipW, lipH, lipW)
	s.addBox(cx+htX, yTop+lipH*0.5, cz, lipW, lipH, dTop+lipW)
	s.addBox(cx-htX, yTop+lipH*0.5, cz, lipW, lipH, dTop+lipW)
}

func (s *mcrsSubmesh) addChute(p0, p1 mcrsVec3, width, wallH, thick float64) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 {
		return
	}
	ux := dir.mul(1.0 / length)
	uz := ux.cross(mcrsV(0, 1, 0)).norm()
	uy := uz.cross(ux).norm()
	mid := p0.add(p1).mul(0.5)

	// Bottom floor plate
	s.addOrientedBox(mid, ux, uy, uz, length, thick, width)
	// Two side walls
	sideOff := (width - thick) * 0.5
	wallCenterUp := uy.mul((wallH + thick) * 0.5)
	s.addOrientedBox(mid.add(uz.mul(sideOff)).add(wallCenterUp), ux, uy, uz, length, wallH, thick)
	s.addOrientedBox(mid.sub(uz.mul(sideOff)).add(wallCenterUp), ux, uy, uz, length, wallH, thick)
}

func (s *mcrsSubmesh) addRock(center mcrsVec3, radius float64, rng *mcrsRNG) {
	if radius <= 1e-5 {
		return
	}
	// Displaced low-poly faceted rock boulder (4 rings x 7 sectors)
	rings := 4
	sectors := 7
	scaleX := rng.rangeF(0.82, 1.25)
	scaleY := rng.rangeF(0.68, 1.08)
	scaleZ := rng.rangeF(0.82, 1.22)
	yaw := rng.rangeF(0, 2*math.Pi)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	pts := make([][]mcrsVec3, rings+1)
	topJ := rng.rangeF(0.82, 1.15)
	botJ := rng.rangeF(0.75, 1.05)

	rotPoint := func(x, y, z float64) mcrsVec3 {
		rx := x*cy - z*sy
		rz := x*sy + z*cy
		return mcrsV(center.x+rx, center.y+y, center.z+rz)
	}

	topPt := rotPoint(0, radius*scaleY*topJ, 0)
	botPt := rotPoint(0, -radius*scaleY*botJ, 0)

	for r := 1; r < rings; r++ {
		phi := float64(r) / float64(rings) * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		row := make([]mcrsVec3, sectors)
		for k := 0; k < sectors; k++ {
			theta := float64(k)/float64(sectors)*2*math.Pi + float64(r)*0.31
			jitter := rng.rangeF(0.74, 1.22)
			x := math.Cos(theta) * sinP * radius * scaleX * jitter
			y := cosP * radius * scaleY * jitter
			z := math.Sin(theta) * sinP * radius * scaleZ * jitter
			row[k] = rotPoint(x, y, z)
		}
		pts[r] = row
	}

	// Top cap
	for k := 0; k < sectors; k++ {
		kn := (k + 1) % sectors
		s.addTriFlat(topPt, pts[1][kn], pts[1][k])
	}
	// Middle quads
	for r := 1; r < rings-1; r++ {
		for k := 0; k < sectors; k++ {
			kn := (k + 1) % sectors
			s.addQuadFlat(pts[r][k], pts[r][kn], pts[r+1][kn], pts[r+1][k])
		}
	}
	// Bottom cap
	last := rings - 1
	for k := 0; k < sectors; k++ {
		kn := (k + 1) % sectors
		s.addTriFlat(botPt, pts[last][k], pts[last][kn])
	}
}

func (s *mcrsSubmesh) addToothedRotor(p0, p1 mcrsVec3, rCore, rTooth float64, discs, teeth int) {
	dir := p1.sub(p0)
	length := dir.length()
	if length <= 1e-6 || discs < 1 || teeth < 3 {
		return
	}
	u, v, w := mcrsOrthoBasis(dir)
	// Core shaft
	s.addCylinder(p0, p1, rCore, rCore, 14, true, true)

	discW := length / float64(discs) * 0.56
	toothLen := rTooth - rCore*0.85
	toothW := math.Max(rTooth*0.30, 0.05)

	for d := 0; d < discs; d++ {
		t := (float64(d) + 0.5) / float64(discs)
		c := p0.add(w.mul(t * length))
		// Disc collar
		s.addCylinder(c.sub(w.mul(discW*0.5)), c.add(w.mul(discW*0.5)), rCore*1.28, rCore*1.28, 12, true, true)
		// Staggered shredding teeth
		phase := float64(d) * (math.Pi / float64(teeth))
		for k := 0; k < teeth; k++ {
			ang := phase + float64(k)/float64(teeth)*2*math.Pi
			rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			tan := w.cross(rad).norm()
			tCenter := c.add(rad.mul(rCore*0.85 + toothLen*0.5))
			s.addOrientedBox(tCenter, rad, tan, w, toothLen, toothW, discW*0.92)
		}
	}
}

func (s *mcrsSubmesh) bounds() (mcrsVec3, mcrsVec3, bool) {
	if len(s.positions) == 0 {
		return mcrsVec3{}, mcrsVec3{}, false
	}
	lo := mcrsV(math.Inf(1), math.Inf(1), math.Inf(1))
	hi := mcrsV(math.Inf(-1), math.Inf(-1), math.Inf(-1))
	for _, p := range s.positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < lo.x {
			lo.x = x
		}
		if y < lo.y {
			lo.y = y
		}
		if z < lo.z {
			lo.z = z
		}
		if x > hi.x {
			hi.x = x
		}
		if y > hi.y {
			hi.y = y
		}
		if z > hi.z {
			hi.z = z
		}
	}
	return lo, hi, true
}

func (s *mcrsSubmesh) transform(shiftY, scale float64) {
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * scale)
		s.positions[i].Y = float32((float64(s.positions[i].Y) + shiftY) * scale)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * scale)
	}
}

type mcrsBuilder struct {
	frame  *mcrsSubmesh // Heavy painted/rusted steel frame & hopper (or timber for stamp)
	iron   *mcrsSubmesh // Dark cast-iron flywheels, toothed drums, drop-stamps, tracks
	safety *mcrsSubmesh // Steel catwalk grating & yellow safety guardrails
	ore    *mcrsSubmesh // Rugged crushed rock/ore boulders
	motor  *mcrsSubmesh // Electric drive motor, hydraulics, belts, control boxes
	accent *mcrsSubmesh // Emissive plasma rollers, laser intake, status beacons
}

func mcrsNewBuilder() *mcrsBuilder {
	return &mcrsBuilder{
		frame:  &mcrsSubmesh{},
		iron:   &mcrsSubmesh{},
		safety: &mcrsSubmesh{},
		ore:    &mcrsSubmesh{},
		motor:  &mcrsSubmesh{},
		accent: &mcrsSubmesh{},
	}
}

func (b *mcrsBuilder) addDriveMotor(cx, yBot, cz, length, radius float64, alongZ bool) {
	cy := yBot + radius + 0.08
	// Mounting feet
	if alongZ {
		b.motor.addBox(cx-radius*0.65, yBot+0.04, cz, 0.14, 0.08, length*0.82)
		b.motor.addBox(cx+radius*0.65, yBot+0.04, cz, 0.14, 0.08, length*0.82)
		p0 := mcrsV(cx, cy, cz-length*0.5)
		p1 := mcrsV(cx, cy, cz+length*0.5)
		b.motor.addCylinder(p0, p1, radius, radius, 16, true, true)
		// Cooling fins
		for i := 0; i < 6; i++ {
			ang := float64(i) / 6.0 * math.Pi
			dx := math.Cos(ang) * (radius + 0.02)
			dy := math.Sin(ang) * (radius + 0.02)
			b.motor.addBox(cx+dx, cy+dy, cz, 0.03, 0.05, length*0.76)
			b.motor.addBox(cx-dx, cy-dy, cz, 0.03, 0.05, length*0.76)
		}
		// Terminal box on top
		b.motor.addBox(cx, cy+radius+0.08, cz-length*0.1, 0.22, 0.16, 0.24)
		// Drive pulley stub
		b.iron.addCylinder(p1, mcrsV(cx, cy, cz+length*0.5+0.18), radius*0.42, radius*0.42, 12, true, true)
	} else {
		b.motor.addBox(cx, yBot+0.04, cz-radius*0.65, length*0.82, 0.08, 0.14)
		b.motor.addBox(cx, yBot+0.04, cz+radius*0.65, length*0.82, 0.08, 0.14)
		p0 := mcrsV(cx-length*0.5, cy, cz)
		p1 := mcrsV(cx+length*0.5, cy, cz)
		b.motor.addCylinder(p0, p1, radius, radius, 16, true, true)
		for i := 0; i < 6; i++ {
			ang := float64(i) / 6.0 * math.Pi
			dz := math.Cos(ang) * (radius + 0.02)
			dy := math.Sin(ang) * (radius + 0.02)
			b.motor.addBox(cx, cy+dy, cz+dz, length*0.76, 0.05, 0.03)
			b.motor.addBox(cx, cy-dy, cz-dz, length*0.76, 0.05, 0.03)
		}
		b.motor.addBox(cx-length*0.1, cy+radius+0.08, cz, 0.24, 0.16, 0.22)
		b.iron.addCylinder(p1, mcrsV(cx+length*0.5+0.18, cy, cz), radius*0.42, radius*0.42, 12, true, true)
	}
}

func (b *mcrsBuilder) addCatwalk(x0, x1, yDeck, z0, z1 float64, railPosZ, railNegZ, railPosX, railNegX bool, ladderX, ladderZ float64) {
	cx := (x0 + x1) * 0.5
	cz := (z0 + z1) * 0.5
	w := x1 - x0
	d := z1 - z0

	// Steel grating deck frame + cross slats
	b.safety.addBox(cx, yDeck-0.04, cz, w, 0.08, d)
	slats := int(math.Max(4, math.Round(w/0.22)))
	for i := 0; i < slats; i++ {
		sx := x0 + (float64(i)+0.5)*(w/float64(slats))
		b.iron.addBox(sx, yDeck+0.015, cz, 0.04, 0.02, d-0.08)
	}

	// Support legs down to y=0
	legPts := [4][2]float64{
		{x0 + 0.08, z0 + 0.08},
		{x1 - 0.08, z0 + 0.08},
		{x0 + 0.08, z1 - 0.08},
		{x1 - 0.08, z1 - 0.08},
	}
	for _, lp := range legPts {
		b.iron.addBox(lp[0], yDeck*0.5, lp[1], 0.09, yDeck, 0.09)
	}
	// Cross-bracing under catwalk
	b.iron.addBeam(mcrsV(x0+0.08, 0.15, z0+0.08), mcrsV(x1-0.08, yDeck-0.1, z0+0.08), 0.05, 0.05)
	b.iron.addBeam(mcrsV(x0+0.08, 0.15, z1-0.08), mcrsV(x1-0.08, yDeck-0.1, z1-0.08), 0.05, 0.05)

	// Guardrails (top rail, mid rail, toe kick, vertical stanchions)
	railH := 1.05
	addRailSpan := func(ax, az, bx, bz float64) {
		pA := mcrsV(ax, yDeck, az)
		pB := mcrsV(bx, yDeck, bz)
		span := pB.sub(pA).length()
		posts := int(math.Max(2, math.Ceil(span/1.1)+1))
		for i := 0; i < posts; i++ {
			t := float64(i) / float64(posts-1)
			px := ax + (bx-ax)*t
			pz := az + (bz-az)*t
			b.safety.addBox(px, yDeck+railH*0.5, pz, 0.045, railH, 0.045)
		}
		b.safety.addBeam(mcrsV(ax, yDeck+railH, az), mcrsV(bx, yDeck+railH, bz), 0.045, 0.045)
		b.safety.addBeam(mcrsV(ax, yDeck+railH*0.52, az), mcrsV(bx, yDeck+railH*0.52, bz), 0.035, 0.035)
		b.safety.addBeam(mcrsV(ax, yDeck+0.08, az), mcrsV(bx, yDeck+0.08, bz), 0.03, 0.12)
	}

	if railPosZ {
		addRailSpan(x0+0.04, z1-0.04, x1-0.04, z1-0.04)
	}
	if railNegZ {
		addRailSpan(x0+0.04, z0+0.04, x1-0.04, z0+0.04)
	}
	if railPosX {
		addRailSpan(x1-0.04, z0+0.04, x1-0.04, z1-0.04)
	}
	if railNegX {
		addRailSpan(x0+0.04, z0+0.04, x0+0.04, z1-0.04)
	}

	// Vertical access ladder down to y=0
	ladW := 0.44
	ladTop := yDeck + 0.85
	b.safety.addBox(ladderX-ladW*0.5, ladTop*0.5, ladderZ, 0.04, ladTop, 0.04)
	b.safety.addBox(ladderX+ladW*0.5, ladTop*0.5, ladderZ, 0.04, ladTop, 0.04)
	rungs := int(math.Max(3, math.Floor(yDeck/0.30)))
	for i := 1; i <= rungs; i++ {
		ry := float64(i) * (yDeck / float64(rungs))
		b.safety.addCylinder(mcrsV(ladderX-ladW*0.5, ry, ladderZ), mcrsV(ladderX+ladW*0.5, ry, ladderZ), 0.016, 0.016, 8, true, true)
	}
}

func (b *mcrsBuilder) addOreCluster(center mcrsVec3, spreadX, spreadZ, minR, maxR float64, count int, rng *mcrsRNG) {
	for i := 0; i < count; i++ {
		r := rng.rangeF(minR, maxR)
		ox := rng.rangeF(-spreadX, spreadX)
		oz := rng.rangeF(-spreadZ, spreadZ)
		oy := r * rng.rangeF(0.45, 0.85)
		b.ore.addRock(mcrsV(center.x+ox, center.y+oy, center.z+oz), r, rng)
	}
}

func (b *mcrsBuilder) addTrackAssembly(cx, cz, length, width, height float64) {
	r := height * 0.5
	halfL := length*0.5 - r
	// Central armored track beam
	b.iron.addBox(cx, r, cz, length-height*0.6, height*0.56, width*0.72)
	// Front and rear drive sprockets
	b.iron.addCylinder(mcrsV(cx-halfL, r, cz-width*0.48), mcrsV(cx-halfL, r, cz+width*0.48), r*0.92, r*0.92, 16, true, true)
	b.iron.addCylinder(mcrsV(cx+halfL, r, cz-width*0.48), mcrsV(cx+halfL, r, cz+width*0.48), r*0.92, r*0.92, 16, true, true)
	// Top and bottom track runs
	b.iron.addBox(cx, height-0.05, cz, halfL*2, 0.10, width)
	b.iron.addBox(cx, 0.05, cz, halfL*2, 0.10, width)
	// Grouser pads along bottom and top
	pads := int(math.Max(8, math.Round(length/0.32)))
	for i := 0; i < pads; i++ {
		px := cx - halfL + (float64(i)+0.5)*(halfL*2/float64(pads))
		b.iron.addBox(px, 0.02, cz, 0.08, 0.04, width+0.04)
		b.iron.addBox(px, height-0.02, cz, 0.08, 0.04, width+0.04)
	}
	// Bogie rollers
	rollers := 5
	for i := 0; i < rollers; i++ {
		rx := cx - halfL*0.75 + float64(i)*(halfL*1.5/float64(rollers-1))
		b.motor.addCylinder(mcrsV(rx, r*0.55, cz-width*0.45), mcrsV(rx, r*0.55, cz+width*0.45), r*0.36, r*0.36, 10, true, true)
	}
}

// Preset 1: Heavy steel quarry jaw rock-crusher
func mcrsBuildJaw(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Structural I-beam skid frame resting on y=0
	skidLen := 4.4
	skidZ := 1.05
	beamH := 0.28
	b.frame.addIBeam(mcrsV(-skidLen*0.5, beamH*0.5, skidZ), mcrsV(skidLen*0.5, beamH*0.5, skidZ), beamH, 0.24, 0.05)
	b.frame.addIBeam(mcrsV(-skidLen*0.5, beamH*0.5, -skidZ), mcrsV(skidLen*0.5, beamH*0.5, -skidZ), beamH, 0.24, 0.05)
	for _, x := range []float64{-2.05, -0.85, 0.45, 1.95} {
		b.frame.addIBeam(mcrsV(x, beamH*0.5, -skidZ), mcrsV(x, beamH*0.5, skidZ), beamH*0.92, 0.20, 0.045)
	}

	// Upright crusher pedestals
	pedY0 := beamH
	pedH := 1.25
	pedY1 := pedY0 + pedH
	for _, z := range []float64{-0.88, 0.88} {
		b.frame.addBox(-0.20, pedY0+pedH*0.5, z, 1.75, pedH, 0.18)
		// External vertical stiffener ribs
		for _, rx := range []float64{-0.85, -0.20, 0.45} {
			side := 1.0
			if z < 0 {
				side = -1.0
			}
			b.frame.addBox(rx, pedY0+pedH*0.5, z+side*0.13, 0.10, pedH*0.92, 0.12)
		}
	}

	// Crushing jaw chamber: fixed front jaw plate + angled ribbed swinging jaw plate
	b.frame.addBox(-1.02, pedY0+pedH*0.55, 0, 0.18, pedH*1.10, 1.62)
	b.frame.addBox(0.62, pedY0+pedH*0.55, 0, 0.18, pedH*1.10, 1.62)

	// Corrugated manganese jaw liner teeth inside the chamber
	for i := -4; i <= 4; i++ {
		rz := float64(i) * 0.16
		// Fixed vertical jaw ribs
		b.iron.addBox(-0.88, pedY0+pedH*0.58, rz, 0.10, pedH*0.92, 0.07)
		// Angled moving jaw plate ribs
		b.iron.addBeam(mcrsV(0.42, pedY0+pedH*0.98, rz), mcrsV(-0.35, pedY0+0.12, rz), 0.07, 0.11)
	}
	// Moving pitman jaw body & toggle tension rod
	b.iron.addBeam(mcrsV(0.48, pedY0+pedH*0.95, 0), mcrsV(-0.22, pedY0+0.18, 0), 1.48, 0.18)
	b.iron.addCylinder(mcrsV(0.10, pedY0+0.42, 0), mcrsV(1.05, pedY0+0.42, 0), 0.06, 0.06, 10, true, true)
	b.motor.addCylinder(mcrsV(0.85, pedY0+0.42, 0), mcrsV(1.18, pedY0+0.42, 0), 0.14, 0.14, 12, true, true)

	// Eccentric main shaft & twin oversized cast-iron spoked flywheels
	shaftY := pedY1 - 0.12
	b.iron.addCylinder(mcrsV(-0.08, shaftY, -1.55), mcrsV(-0.08, shaftY, 1.55), 0.14, 0.14, 16, true, true)
	b.iron.addSpokedFlywheel(mcrsV(-0.08, shaftY, 1.32), mcrsV(0, 0, 1), 0.92, 0.74, 0.24, 6, 28)
	b.iron.addSpokedFlywheel(mcrsV(-0.08, shaftY, -1.32), mcrsV(0, 0, 1), 0.92, 0.74, 0.24, 6, 28)

	// Flared steel feed hopper mounted above crushing chamber
	hopperY0 := pedY1 + 0.02
	b.frame.addFlaredHopper(-0.20, hopperY0, 0, 1.60, 1.56, 2.55, 2.35, 1.25, 0.09)
	// Corner gusset braces supporting hopper
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.frame.addBeam(
				mcrsV(-0.20+sx*0.80, hopperY0+0.05, sz*0.78),
				mcrsV(-0.20+sx*1.22, hopperY0+1.15, sz*1.12),
				0.08, 0.08,
			)
		}
	}

	// Electric drive motor on rear skid + belt guard connecting to +Z flywheel
	b.addDriveMotor(1.48, beamH, 0.42, 0.95, 0.34, true)
	// Safety yellow V-belt guard housing
	b.safety.addBeam(mcrsV(1.48, beamH+0.42, 1.18), mcrsV(-0.08, shaftY, 1.18), 0.16, 0.46)
	// Control cabinet & status beacon
	b.motor.addBox(1.62, beamH+0.55, -0.68, 0.48, 1.10, 0.56)
	b.accent.addCylinder(mcrsV(1.62, beamH+1.10, -0.68), mcrsV(1.62, beamH+1.26, -0.68), 0.07, 0.06, 10, true, true)

	// Angled steel discharge chute exiting forward (-X)
	b.frame.addChute(mcrsV(-0.35, pedY0+0.35, 0), mcrsV(-2.45, 0.18, 0), 1.24, 0.34, 0.07)

	// Optional operator service catwalk & guardrail
	if opts.Catwalk {
		b.addCatwalk(-1.55, 1.15, pedY1+0.12, -2.25, -1.48, false, true, true, true, 0.72, -2.28)
	}

	// Optional crushed rock / ore chunks in hopper and discharge chute
	if opts.Ore {
		b.addOreCluster(mcrsV(-0.20, hopperY0+0.35, 0), 0.65, 0.55, 0.16, 0.32, 12, rng)
		b.addOreCluster(mcrsV(-1.75, 0.30, 0), 0.45, 0.36, 0.08, 0.16, 10, rng)
		b.addOreCluster(mcrsV(-2.65, 0.0, 0), 0.55, 0.55, 0.09, 0.20, 14, rng)
	}
}

// Preset 2: Industrial scrapyard dual-shaft metal shredder
func mcrsBuildShredder(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Heavy welded steel base frame with 4 braced legs
	legH := 1.15
	frameW := 2.90
	frameD := 2.20
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (frameW*0.5 - 0.15)
			lz := sz * (frameD*0.5 - 0.15)
			b.frame.addBox(lx, legH*0.5, lz, 0.24, legH, 0.24)
			b.iron.addBox(lx, 0.04, lz, 0.42, 0.08, 0.42)
		}
	}
	// Perimeter deck I-beams
	b.frame.addIBeam(mcrsV(-frameW*0.5, legH, frameD*0.5-0.15), mcrsV(frameW*0.5, legH, frameD*0.5-0.15), 0.26, 0.22, 0.05)
	b.frame.addIBeam(mcrsV(-frameW*0.5, legH, -frameD*0.5+0.15), mcrsV(frameW*0.5, legH, -frameD*0.5+0.15), 0.26, 0.22, 0.05)
	b.frame.addIBeam(mcrsV(-frameW*0.5+0.15, legH, -frameD*0.5), mcrsV(-frameW*0.5+0.15, legH, frameD*0.5), 0.26, 0.22, 0.05)
	b.frame.addIBeam(mcrsV(frameW*0.5-0.15, legH, -frameD*0.5), mcrsV(frameW*0.5-0.15, legH, frameD*0.5), 0.26, 0.22, 0.05)

	// Armored shredding chamber box
	boxY0 := legH + 0.13
	boxH := 0.92
	boxW := 2.20
	boxD := 1.75
	b.frame.addBox(0, boxY0+boxH*0.5, boxD*0.5-0.08, boxW, boxH, 0.16)
	b.frame.addBox(0, boxY0+boxH*0.5, -boxD*0.5+0.08, boxW, boxH, 0.16)
	b.frame.addBox(-boxW*0.5+0.08, boxY0+boxH*0.5, 0, 0.16, boxH, boxD)
	b.frame.addBox(boxW*0.5-0.08, boxY0+boxH*0.5, 0, 0.16, boxH, boxD)

	// Dual counter-rotating interlocking toothed steel rotors
	rotorY := boxY0 + boxH*0.54
	b.iron.addToothedRotor(mcrsV(-0.98, rotorY, -0.36), mcrsV(0.98, rotorY, -0.36), 0.14, 0.36, 9, 6)
	b.iron.addToothedRotor(mcrsV(-0.98, rotorY, 0.36), mcrsV(0.98, rotorY, 0.36), 0.14, 0.36, 9, 6)

	// Twin planetary gearboxes and electric drive motors on +X side
	for _, rz := range []float64{-0.36, 0.36} {
		b.motor.addCylinder(mcrsV(1.08, rotorY, rz), mcrsV(1.62, rotorY, rz), 0.26, 0.24, 14, true, true)
		b.addDriveMotor(2.12, legH+0.12, rz, 0.85, 0.24, false)
	}
	// Motor support bracket
	b.frame.addBox(1.98, legH, 0, 1.15, 0.20, 1.50)
	b.frame.addBox(2.45, legH*0.5, -0.58, 0.18, legH, 0.18)
	b.frame.addBox(2.45, legH*0.5, 0.58, 0.18, legH, 0.18)

	// High flared scrap feed chute
	hopperY0 := boxY0 + boxH
	b.frame.addFlaredHopper(0, hopperY0, 0, 2.04, 1.60, 3.05, 2.45, 1.55, 0.08)

	// Safety yellow guardrails around upper feed collar
	collarY := hopperY0 + 1.60
	for _, sz := range []float64{-1.25, 1.25} {
		b.safety.addBox(0, collarY+0.22, sz, 3.16, 0.06, 0.06)
	}
	for _, sx := range []float64{-1.55, 1.55} {
		b.safety.addBox(sx, collarY+0.22, 0, 0.06, 0.06, 2.54)
	}
	for _, sx := range []float64{-1.55, 0, 1.55} {
		for _, sz := range []float64{-1.25, 1.25} {
			b.safety.addBox(sx, collarY+0.11, sz, 0.06, 0.24, 0.06)
		}
	}

	// Under-frame discharge chute
	b.frame.addChute(mcrsV(0.35, legH-0.12, 0), mcrsV(-2.15, 0.16, 0), 1.35, 0.30, 0.06)
	// Control box + warning light
	b.motor.addBox(-1.42, 0.65, 1.05, 0.42, 0.90, 0.36)
	b.accent.addCylinder(mcrsV(-1.42, 1.10, 1.05), mcrsV(-1.42, 1.24, 1.05), 0.06, 0.05, 10, true, true)

	if opts.Catwalk {
		b.addCatwalk(-1.55, 1.55, boxY0+boxH-0.10, 1.18, 2.02, true, false, true, true, -1.10, 2.05)
	}

	if opts.Ore {
		b.addOreCluster(mcrsV(0, rotorY+0.32, 0), 0.85, 0.55, 0.14, 0.28, 12, rng)
		b.addOreCluster(mcrsV(-2.25, 0.0, 0), 0.60, 0.55, 0.08, 0.18, 14, rng)
	}
}

// Preset 3: Rotating perforated steel mining trommel drum screen
func mcrsBuildTrommel(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Heavy structural base frame
	baseL := 5.4
	baseZ := 1.05
	b.frame.addIBeam(mcrsV(-baseL*0.5, 0.14, baseZ), mcrsV(baseL*0.5, 0.14, baseZ), 0.28, 0.22, 0.05)
	b.frame.addIBeam(mcrsV(-baseL*0.5, 0.14, -baseZ), mcrsV(baseL*0.5, 0.14, -baseZ), 0.28, 0.22, 0.05)
	for _, x := range []float64{-2.5, -1.0, 0.6, 2.3} {
		b.frame.addIBeam(mcrsV(x, 0.14, -baseZ), mcrsV(x, 0.14, baseZ), 0.24, 0.18, 0.045)
	}

	// Inclined support stanchions for rollers
	pHigh := mcrsV(-1.45, 1.88, 0)
	pLow := mcrsV(1.95, 1.52, 0)
	drumR := 0.88
	drumWall := 0.07

	// 4 cast-iron trunnion support rollers (2 at high end, 2 at low end)
	for _, t := range []float64{0.18, 0.82} {
		c := pHigh.add(pLow.sub(pHigh).mul(t))
		for _, sz := range []float64{-1, 1} {
			rz := sz * (drumR * 0.72)
			ry := c.y - drumR*0.76
			// Vertical support post from base to roller axle
			b.frame.addBox(c.x, (ry+0.26)*0.5, rz, 0.18, ry-0.26, 0.18)
			// Cast-iron support roller wheel
			b.iron.addCylinder(mcrsV(c.x-0.14, ry, rz-0.12), mcrsV(c.x+0.14, ry, rz-0.12), 0.22, 0.22, 14, true, true)
			b.iron.addCylinder(mcrsV(c.x-0.14, ry, rz+0.12), mcrsV(c.x+0.14, ry, rz+0.12), 0.22, 0.22, 14, true, true)
		}
	}

	// Perforated steel rotating trommel drum:
	// End solid collars + longitudinal ribs + circular perforated screen rings
	dir := pLow.sub(pHigh)
	u, v, w := mcrsOrthoBasis(dir)
	drumLen := dir.length()

	// Solid entry & exit rings
	b.iron.addHollowCylinder(pHigh, pHigh.add(w.mul(0.32)), drumR, drumR-drumWall, 24)
	b.iron.addHollowCylinder(pLow.sub(w.mul(0.32)), pLow, drumR, drumR-drumWall, 24)

	// Stiffening tire bands (riding on rollers)
	for _, t := range []float64{0.18, 0.82} {
		bandP0 := pHigh.add(w.mul(t*drumLen - 0.14))
		bandP1 := pHigh.add(w.mul(t*drumLen + 0.14))
		b.iron.addHollowCylinder(bandP0, bandP1, drumR+0.06, drumR-drumWall, 24)
	}

	// Perforated screen mesh bands (spaced rings + longitudinal bars to create real openings)
	rings := 12
	for i := 0; i < rings; i++ {
		t0 := 0.10 + float64(i)*0.80/float64(rings)
		t1 := t0 + 0.038
		b.frame.addHollowCylinder(pHigh.add(w.mul(t0*drumLen)), pHigh.add(w.mul(t1*drumLen)), drumR, drumR-0.04, 24)
	}
	bars := 14
	for i := 0; i < bars; i++ {
		ang := float64(i) / float64(bars) * 2 * math.Pi
		rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		b0 := pHigh.add(rad.mul(drumR - 0.02))
		b1 := pLow.add(rad.mul(drumR - 0.02))
		b.iron.addBeam(b0, b1, 0.05, 0.05)
	}

	// Feed hopper at high end (-X)
	b.frame.addBox(-2.20, 1.05, -0.78, 0.18, 1.85, 0.18)
	b.frame.addBox(-2.20, 1.05, 0.78, 0.18, 1.85, 0.18)
	b.frame.addFlaredHopper(-2.25, 2.02, 0, 1.15, 1.20, 1.95, 1.85, 1.15, 0.07)
	// Feed spout into drum mouth
	b.frame.addChute(mcrsV(-2.15, 2.02, 0), mcrsV(-1.20, 1.72, 0), 0.86, 0.28, 0.06)

	// Undersize gravel collection hopper & side chute beneath drum
	b.frame.addChute(mcrsV(0.25, 0.72, -0.75), mcrsV(0.25, 0.18, 1.85), 1.80, 0.28, 0.06)
	// Oversize rock discharge chute at low end (+X)
	b.frame.addChute(mcrsV(1.85, 0.86, 0), mcrsV(3.25, 0.20, 0), 1.05, 0.30, 0.06)

	// Drive motor & chain guard on -Z side
	b.addDriveMotor(-0.85, 0.28, -1.05, 0.90, 0.28, false)
	b.safety.addBeam(mcrsV(-0.85, 0.64, -1.05), mcrsV(-0.85, 1.72, -0.92), 0.14, 0.22)
	b.accent.addCylinder(mcrsV(-1.95, 1.95, -0.82), mcrsV(-1.95, 2.10, -0.82), 0.06, 0.05, 10, true, true)

	if opts.Catwalk {
		b.addCatwalk(-2.05, 1.65, 1.48, -2.05, -1.28, false, true, true, true, 1.25, -2.08)
	}

	if opts.Ore {
		b.addOreCluster(mcrsV(-2.25, 2.25, 0), 0.48, 0.45, 0.12, 0.24, 10, rng)
		b.addOreCluster(mcrsV(0.25, 0.0, 1.95), 0.65, 0.40, 0.06, 0.12, 14, rng)
		b.addOreCluster(mcrsV(3.35, 0.0, 0), 0.48, 0.42, 0.10, 0.22, 12, rng)
	}
}

// Preset 4: Frontier/medieval timber-framed gold-mine stamp mill with 5 iron drop-stamps
func mcrsBuildStamp(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Heavy timber base sills resting on y=0
	sillW := 3.60
	sillD := 2.40
	b.frame.addBox(0, 0.14, -0.92, sillW, 0.28, 0.28)
	b.frame.addBox(0, 0.14, 0.92, sillW, 0.28, 0.28)
	b.frame.addBox(-1.45, 0.14, 0, 0.30, 0.28, sillD)
	b.frame.addBox(1.45, 0.14, 0, 0.30, 0.28, sillD)

	// Main vertical king posts (left & right A-frame bents)
	postH := 3.95
	for _, sx := range []float64{-1.45, 1.45} {
		b.frame.addBox(sx, 0.28+postH*0.5, 0, 0.28, postH, 0.30)
		// Diagonal timber knee braces front & back
		b.frame.addBeam(mcrsV(sx, 0.24, 0.96), mcrsV(sx, 2.85, 0.10), 0.20, 0.22)
		b.frame.addBeam(mcrsV(sx, 0.24, -0.96), mcrsV(sx, 2.85, -0.10), 0.20, 0.22)
	}

	// Horizontal timber tie beams & stamp stem guide beams
	b.frame.addBox(0, 4.18, 0, 3.55, 0.26, 0.32)
	b.frame.addBox(0, 3.28, 0, 3.18, 0.22, 0.36) // Upper stamp guide
	b.frame.addBox(0, 1.82, 0, 3.18, 0.22, 0.36) // Lower stamp guide

	// Heavy cast-iron mortar box at base
	b.iron.addBox(0, 0.72, 0, 2.55, 0.88, 0.84)
	b.iron.addBox(0, 1.20, -0.36, 2.55, 0.18, 0.14)
	b.iron.addBox(0, 1.20, 0.36, 2.55, 0.18, 0.14)

	// Raised iron cam shaft across upper frame + 5 staggered lifting cams
	camY := 2.68
	camZ := 0.38
	b.iron.addCylinder(mcrsV(-2.05, camY, camZ), mcrsV(1.85, camY, camZ), 0.10, 0.10, 14, true, true)
	// Cam shaft pillow-block brackets on king posts
	for _, sx := range []float64{-1.45, 1.45} {
		b.frame.addBox(sx, camY-0.14, camZ*0.5, 0.26, 0.22, 0.58)
		b.iron.addBox(sx, camY, camZ, 0.24, 0.26, 0.26)
	}
	// Oversized spoked iron bull-wheel pulley on -X end of cam shaft
	b.iron.addSpokedFlywheel(mcrsV(-1.92, camY, camZ), mcrsV(1, 0, 0), 0.96, 0.80, 0.22, 6, 26)

	// 5 heavy iron drop-stamps at staggered drop heights
	dropOffsets := [5]float64{0.02, 0.34, 0.16, 0.42, 0.08}
	for i := 0; i < 5; i++ {
		sx := -1.00 + float64(i)*0.50
		lift := dropOffsets[i]
		shoeY := 0.92 + lift
		// Heavy cylindrical iron stamp head & shoe
		b.iron.addCylinder(mcrsV(sx, shoeY, 0), mcrsV(sx, shoeY+0.42, 0), 0.17, 0.15, 14, true, true)
		// Vertical iron stamp stem rising through timber guides
		b.iron.addCylinder(mcrsV(sx, shoeY+0.42, 0), mcrsV(sx, 3.85+lift, 0), 0.055, 0.055, 12, true, true)
		// Cast-iron tappet collar engaged by the cam
		tappetY := camY + 0.14 + lift*0.65
		b.iron.addCylinder(mcrsV(sx, tappetY-0.12, 0), mcrsV(sx, tappetY+0.12, 0), 0.15, 0.15, 14, true, true)
		// Double-ended lifting cam lobe on cam shaft
		camAng := float64(i) * 1.25
		ca, sa := math.Cos(camAng), math.Sin(camAng)
		b.iron.addBeam(
			mcrsV(sx, camY-sa*0.34, camZ-ca*0.34),
			mcrsV(sx, camY+sa*0.34, camZ+ca*0.34),
			0.09, 0.14,
		)
	}

	// Rear ore feed hopper (-Z) and front inclined sluice/discharge apron (+Z)
	b.frame.addFlaredHopper(0, 1.55, -0.95, 1.75, 0.65, 2.25, 1.15, 0.95, 0.08)
	b.frame.addChute(mcrsV(0, 1.55, -0.78), mcrsV(0, 1.12, -0.35), 1.65, 0.22, 0.06)
	b.frame.addChute(mcrsV(0, 0.62, 0.40), mcrsV(0, 0.14, 1.72), 2.25, 0.18, 0.06)

	// Side drive motor / auxiliary belt pulley on -X ground skid
	b.addDriveMotor(-2.05, 0.0, -0.72, 0.85, 0.28, false)
	b.motor.addBeam(mcrsV(-1.92, 0.36, -0.72), mcrsV(-1.92, camY, camZ), 0.10, 0.12)

	if opts.Catwalk {
		b.addCatwalk(-1.55, 1.55, 2.18, 0.78, 1.55, true, false, true, true, 1.15, 1.58)
	}

	if opts.Ore {
		b.addOreCluster(mcrsV(0, 1.75, -0.95), 0.72, 0.30, 0.12, 0.24, 10, rng)
		b.addOreCluster(mcrsV(0, 0.0, 1.82), 0.85, 0.35, 0.07, 0.15, 14, rng)
	}
}

// Preset 5: Tracked yellow quarry jaw-crusher plant with folding discharge conveyor boom
func mcrsBuildMobile(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Twin tracked crawler assemblies resting on y=0
	trackLen := 4.80
	trackW := 0.68
	trackH := 0.82
	b.addTrackAssembly(0, 1.12, trackLen, trackW, trackH)
	b.addTrackAssembly(0, -1.12, trackLen, trackW, trackH)

	// Heavy steel chassis deck spanning the tracks
	deckY := trackH + 0.18
	b.frame.addBox(0, deckY, 0, 5.20, 0.32, 2.10)
	b.iron.addBox(0, trackH*0.58, 0, 3.60, 0.28, 1.70)

	// Rear vibrating grizzly feeder hopper (+X side)
	b.frame.addFlaredHopper(1.55, deckY+0.68, 0, 1.55, 1.48, 2.35, 2.15, 1.15, 0.08)
	b.frame.addBox(1.55, deckY+0.42, 0, 1.65, 0.52, 1.52)

	// Central compact jaw crusher box + twin spoked flywheels
	b.frame.addBox(-0.15, deckY+0.88, 0, 1.45, 1.45, 1.55)
	b.iron.addCylinder(mcrsV(-0.15, deckY+1.18, -1.18), mcrsV(-0.15, deckY+1.18, 1.18), 0.12, 0.12, 14, true, true)
	b.iron.addSpokedFlywheel(mcrsV(-0.15, deckY+1.18, 0.98), mcrsV(0, 0, 1), 0.68, 0.54, 0.20, 6, 24)
	b.iron.addSpokedFlywheel(mcrsV(-0.15, deckY+1.18, -0.98), mcrsV(0, 0, 1), 0.68, 0.54, 0.20, 6, 24)

	// Enclosed diesel-hydraulic power-pack canopy at rear-center with exhaust stack
	b.frame.addBox(-1.62, deckY+0.78, 0, 1.45, 1.25, 1.68)
	b.motor.addBox(-1.62, deckY+0.85, 0.86, 1.05, 0.72, 0.06)  // Louver grill
	b.motor.addBox(-1.62, deckY+0.85, -0.86, 1.05, 0.72, 0.06) // Louver grill
	b.iron.addCylinder(mcrsV(-1.95, deckY+1.40, -0.52), mcrsV(-1.95, deckY+2.25, -0.52), 0.08, 0.08, 12, true, true)
	b.accent.addCylinder(mcrsV(-1.15, deckY+1.40, 0.62), mcrsV(-1.15, deckY+1.58, 0.62), 0.07, 0.06, 10, true, true)

	// Folding discharge conveyor boom extending forward (-X)
	boomP0 := mcrsV(-0.45, deckY-0.12, 0)
	boomMid := mcrsV(-2.85, deckY+0.82, 0)
	boomTip := mcrsV(-4.95, deckY+1.78, 0)

	// Lower and upper boom truss rails + dark conveyor belt
	for _, sz := range []float64{-0.46, 0.46} {
		b.frame.addBeam(mcrsV(boomP0.x, boomP0.y, sz), mcrsV(boomMid.x, boomMid.y, sz), 0.09, 0.24)
		b.frame.addBeam(mcrsV(boomMid.x, boomMid.y, sz), mcrsV(boomTip.x, boomTip.y, sz), 0.09, 0.22)
		// Support suspension struts from power-pack frame to boom hinge
		b.iron.addBeam(mcrsV(-1.85, deckY+1.35, sz*1.15), mcrsV(boomMid.x, boomMid.y+0.12, sz), 0.07, 0.07)
	}
	// Folding hinge cylinders at boomMid
	b.safety.addCylinder(mcrsV(boomMid.x, boomMid.y, -0.54), mcrsV(boomMid.x, boomMid.y, 0.54), 0.10, 0.10, 12, true, true)
	// Conveyor belt surface & head/tail drums
	b.motor.addBeam(boomP0.add(mcrsV(0, 0.06, 0)), boomMid.add(mcrsV(0, 0.06, 0)), 0.78, 0.07)
	b.motor.addBeam(boomMid.add(mcrsV(0, 0.06, 0)), boomTip.add(mcrsV(0, 0.06, 0)), 0.78, 0.07)
	b.iron.addCylinder(mcrsV(boomTip.x, boomTip.y, -0.46), mcrsV(boomTip.x, boomTip.y, 0.46), 0.16, 0.16, 14, true, true)

	if opts.Catwalk {
		b.addCatwalk(-1.10, 1.35, deckY+0.20, 1.12, 1.85, true, false, true, true, 0.95, 1.88)
	}

	if opts.Ore {
		b.addOreCluster(mcrsV(1.55, deckY+0.95, 0), 0.65, 0.55, 0.14, 0.28, 11, rng)
		// Rocks riding on the conveyor belt
		for i := 0; i < 6; i++ {
			t := 0.20 + float64(i)*0.13
			pt := boomMid.add(boomTip.sub(boomMid).mul(t))
			b.ore.addRock(pt.add(mcrsV(0, 0.16, rng.rangeF(-0.22, 0.22))), rng.rangeF(0.08, 0.15), rng)
		}
		// Stockpile under boom tip
		b.addOreCluster(mcrsV(boomTip.x-0.15, 0.0, 0), 0.72, 0.68, 0.10, 0.22, 16, rng)
	}
}

// Preset 6: Futuristic armored asteroid-ore pulverizer hopper with plasma rollers and laser intake
func mcrsBuildSciFi(b *mcrsBuilder, opts mcrsOptions, rng *mcrsRNG) {
	// Chamfered armored octagonal base plinth resting on y=0
	b.iron.addCylinder(mcrsV(0, 0, 0), mcrsV(0, 0.34, 0), 2.15, 1.95, 8, true, true)

	// Four heavy angled armored bulkhead legs with hydraulic stabilizer pads
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := mcrsV(ca*1.82, 0.12, sa*1.82)
		knee := mcrsV(ca*1.25, 1.55, sa*1.25)
		b.iron.addCylinder(mcrsV(foot.x, 0, foot.z), mcrsV(foot.x, 0.20, foot.z), 0.36, 0.30, 8, true, true)
		b.frame.addBeam(foot, knee, 0.36, 0.42)
	}

	// Armored central pulverizer hull
	hullY0 := 1.15
	hullH := 1.20
	b.frame.addBox(0, hullY0+hullH*0.5, 1.05, 2.35, hullH, 0.24)
	b.frame.addBox(0, hullY0+hullH*0.5, -1.05, 2.35, hullH, 0.24)
	b.frame.addBox(-1.12, hullY0+hullH*0.5, 0, 0.24, hullH, 2.10)
	b.frame.addBox(1.12, hullY0+hullH*0.5, 0, 0.24, hullH, 2.10)

	// Glowing plasma grinding rollers inside the armored chamber
	rollerY := hullY0 + hullH*0.55
	for _, rz := range []float64{-0.42, 0.42} {
		b.iron.addCylinder(mcrsV(-0.98, rollerY, rz), mcrsV(0.98, rollerY, rz), 0.24, 0.24, 16, true, true)
		// Glowing plasma cutter rings along the shaft
		for k := 0; k < 7; k++ {
			rx := -0.78 + float64(k)*0.26
			b.accent.addHollowCylinder(mcrsV(rx-0.04, rollerY, rz), mcrsV(rx+0.04, rollerY, rz), 0.38, 0.23, 16)
		}
	}

	// Armored flared asteroid-ore intake hopper
	hopperY0 := hullY0 + hullH
	b.frame.addFlaredHopper(0, hopperY0, 0, 2.15, 1.95, 3.05, 2.75, 1.35, 0.11)

	// Glowing laser intake collar & 4 focused emitter pylons around top rim
	rimY := hopperY0 + 1.42
	b.accent.addBox(0, rimY, 1.36, 2.95, 0.08, 0.08)
	b.accent.addBox(0, rimY, -1.36, 2.95, 0.08, 0.08)
	b.accent.addBox(1.50, rimY, 0, 0.08, 0.08, 2.72)
	b.accent.addBox(-1.50, rimY, 0, 0.08, 0.08, 2.72)
	for _, sx := range []float64{-1.54, 1.54} {
		for _, sz := range []float64{-1.40, 1.40} {
			b.motor.addBox(sx, rimY+0.26, sz, 0.24, 0.56, 0.24)
			b.accent.addCylinder(
				mcrsV(sx, rimY+0.44, sz),
				mcrsV(sx*0.82, rimY+0.34, sz*0.82),
				0.07, 0.04, 10, true, true,
			)
		}
	}

	// Side-mounted fusion drive core & cooling capacitors (+X)
	b.motor.addCylinder(mcrsV(1.22, rollerY, -0.58), mcrsV(2.15, rollerY, -0.58), 0.32, 0.32, 16, true, true)
	b.motor.addCylinder(mcrsV(1.22, rollerY, 0.58), mcrsV(2.15, rollerY, 0.58), 0.32, 0.32, 16, true, true)
	b.accent.addCylinder(mcrsV(1.62, rollerY, -0.58), mcrsV(1.76, rollerY, -0.58), 0.35, 0.35, 16, true, true)
	b.accent.addCylinder(mcrsV(1.62, rollerY, 0.58), mcrsV(1.76, rollerY, 0.58), 0.35, 0.35, 16, true, true)

	// Armored magnetic discharge chute (-X)
	b.frame.addChute(mcrsV(-0.35, hullY0+0.10, 0), mcrsV(-2.55, 0.22, 0), 1.32, 0.34, 0.08)
	b.accent.addBeam(mcrsV(-1.15, hullY0-0.02, 0.68), mcrsV(-2.45, 0.34, 0.68), 0.05, 0.05)
	b.accent.addBeam(mcrsV(-1.15, hullY0-0.02, -0.68), mcrsV(-2.45, 0.34, -0.68), 0.05, 0.05)

	if opts.Catwalk {
		b.addCatwalk(-1.35, 1.35, hullY0+hullH-0.12, -2.18, -1.32, false, true, true, true, 0.95, -2.20)
	}

	if opts.Ore {
		b.addOreCluster(mcrsV(0, hopperY0+0.32, 0), 0.78, 0.68, 0.16, 0.34, 12, rng)
		b.addOreCluster(mcrsV(-2.70, 0.0, 0), 0.58, 0.55, 0.09, 0.20, 14, rng)
	}
}

func mcrsResolveColorName(preset, color string) string {
	if color != "" {
		return color
	}
	switch preset {
	case "jaw", "mobile":
		return "yellow"
	case "trommel":
		return "blue"
	case "stamp":
		return "rusted"
	case "scifi":
		return "scifi"
	default:
		return "industrial"
	}
}

func mcrsLinear(r, g, b float32) math3d.Vec4 {
	conv := func(c float32) float32 {
		v := float64(c)
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(r), Y: conv(g), Z: conv(b), W: 1.0}
}

func mcrsBuildMaterials(preset, colorName string) [6]scenemodel.Material {
	frameColor := mcrsLinear(0.86, 0.63, 0.10)
	frameRough := float32(0.46)
	frameMetal := float32(0.55)
	safetyColor := mcrsLinear(0.95, 0.74, 0.08)
	oreColor := mcrsLinear(0.40, 0.38, 0.35)
	motorColor := mcrsLinear(0.18, 0.21, 0.24)
	accentColor := mcrsLinear(1.0, 0.58, 0.12)
	accentEmissive := math3d.Vec3{X: 2.0, Y: 0.95, Z: 0.15}

	switch colorName {
	case "yellow":
		frameColor = mcrsLinear(0.88, 0.64, 0.10)
		frameRough = 0.44
		frameMetal = 0.52
	case "blue":
		frameColor = mcrsLinear(0.18, 0.40, 0.62)
		frameRough = 0.46
		frameMetal = 0.58
	case "rusted":
		frameColor = mcrsLinear(0.48, 0.26, 0.15)
		frameRough = 0.84
		frameMetal = 0.28
		if preset == "stamp" {
			// Weathered timber frame on frontier stamp mill
			frameColor = mcrsLinear(0.44, 0.30, 0.18)
			frameRough = 0.88
			frameMetal = 0.05
		}
	case "industrial":
		frameColor = mcrsLinear(0.36, 0.40, 0.44)
		frameRough = 0.52
		frameMetal = 0.72
	case "scifi":
		frameColor = mcrsLinear(0.24, 0.28, 0.34)
		frameRough = 0.36
		frameMetal = 0.80
		safetyColor = mcrsLinear(0.92, 0.52, 0.10)
		oreColor = mcrsLinear(0.28, 0.26, 0.32)
		accentColor = mcrsLinear(0.15, 0.85, 1.0)
		accentEmissive = math3d.Vec3{X: 0.35, Y: 2.2, Z: 3.0}
	}

	if preset == "scifi" && colorName != "scifi" {
		accentColor = mcrsLinear(0.15, 0.85, 1.0)
		accentEmissive = math3d.Vec3{X: 0.35, Y: 2.2, Z: 3.0}
	}

	return [6]scenemodel.Material{
		{
			Name:      "crusher_frame",
			BaseColor: frameColor,
			Roughness: frameRough,
			Metallic:  frameMetal,
		},
		{
			Name:      "crusher_cast_iron",
			BaseColor: mcrsLinear(0.16, 0.17, 0.19),
			Roughness: 0.42,
			Metallic:  0.88,
		},
		{
			Name:      "crusher_safety_rail",
			BaseColor: safetyColor,
			Roughness: 0.38,
			Metallic:  0.48,
		},
		{
			Name:      "crusher_ore_rock",
			BaseColor: oreColor,
			Roughness: 0.92,
			Metallic:  0.06,
		},
		{
			Name:      "crusher_drive_motor",
			BaseColor: motorColor,
			Roughness: 0.48,
			Metallic:  0.70,
		},
		{
			Name:      "crusher_accent_glow",
			BaseColor: accentColor,
			Roughness: 0.18,
			Metallic:  0.10,
			Emissive:  accentEmissive,
		},
	}
}

func mcrsBuild(opts mcrsOptions) (*scenemodel.Built, mcrsReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrsDefaultPreset
	}
	switch preset {
	case "jaw", "shredder", "trommel", "stamp", "mobile", "scifi":
	default:
		return nil, mcrsReport{}, fmt.Errorf("gen mesh crusher: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mcrsReport{}, fmt.Errorf("gen mesh crusher: scale must be finite and > 0, got %v", opts.Scale)
	}

	colorName := mcrsResolveColorName(preset, strings.ToLower(strings.TrimSpace(opts.Color)))
	b := mcrsNewBuilder()
	rng := mcrsNewRNG(opts.Seed)

	switch preset {
	case "jaw":
		mcrsBuildJaw(b, opts, rng)
	case "shredder":
		mcrsBuildShredder(b, opts, rng)
	case "trommel":
		mcrsBuildTrommel(b, opts, rng)
	case "stamp":
		mcrsBuildStamp(b, opts, rng)
	case "mobile":
		mcrsBuildMobile(b, opts, rng)
	case "scifi":
		mcrsBuildSciFi(b, opts, rng)
	}

	all := []*mcrsSubmesh{b.frame, b.iron, b.safety, b.ore, b.motor, b.accent}
	minY := math.Inf(1)
	anyVerts := false
	for _, sm := range all {
		lo, _, ok := sm.bounds()
		if ok {
			anyVerts = true
			if lo.y < minY {
				minY = lo.y
			}
		}
	}
	if !anyVerts {
		return nil, mcrsReport{}, fmt.Errorf("gen mesh crusher: style %q produced no geometry", preset)
	}

	// Ground strictly on y=0 and apply uniform scale.
	shiftY := -minY
	for _, sm := range all {
		sm.transform(shiftY, opts.Scale)
	}

	mats := mcrsBuildMaterials(preset, colorName)
	parts := make([]scenemodel.Part, 0, len(all))
	totalVerts := 0
	totalTris := 0
	bMin := mcrsV(math.Inf(1), math.Inf(1), math.Inf(1))
	bMax := mcrsV(math.Inf(-1), math.Inf(-1), math.Inf(-1))

	for i, sm := range all {
		if len(sm.positions) == 0 {
			continue
		}
		lo, hi, _ := sm.bounds()
		if lo.x < bMin.x {
			bMin.x = lo.x
		}
		if lo.y < bMin.y {
			bMin.y = lo.y
		}
		if lo.z < bMin.z {
			bMin.z = lo.z
		}
		if hi.x > bMax.x {
			bMax.x = hi.x
		}
		if hi.y > bMax.y {
			bMax.y = hi.y
		}
		if hi.z > bMax.z {
			bMax.z = hi.z
		}

		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crusher")
	if err := root.AddChild(node); err != nil {
		return nil, mcrsReport{}, fmt.Errorf("gen mesh crusher: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crusher": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crusher",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	clean := func(v float64) float64 {
		if math.Abs(v) < 1e-6 {
			return 0
		}
		return math.Round(v*1e6) / 1e6
	}

	rep := mcrsReport{
		Preset:    preset,
		Color:     colorName,
		Scale:     opts.Scale,
		Ore:       opts.Ore,
		Catwalk:   opts.Catwalk,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: [3]float64{clean(bMin.x), clean(bMin.y), clean(bMin.z)},
		BoundsMax: [3]float64{clean(bMax.x), clean(bMax.y), clean(bMax.z)},
	}
	return built, rep, nil
}

func mcrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcrusher-*.tmp")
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

func mcrsWriteGLB(outPath string, opts mcrsOptions) (mcrsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrsReport{}, errors.New("gen mesh crusher: output path is required")
	}
	built, rep, err := mcrsBuild(opts)
	if err != nil {
		return mcrsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrsReport{}, fmt.Errorf("gen mesh crusher: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrsReport{}, fmt.Errorf("gen mesh crusher: mkdir: %w", err)
	}
	if err := mcrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrsReport{}, fmt.Errorf("gen mesh crusher: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
