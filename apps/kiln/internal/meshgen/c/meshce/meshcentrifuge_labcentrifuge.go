package meshce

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
	mlbcfDefaultStyle    = "benchtop"
	mlbcfDefaultOpen     = 0.45
	mlbcfDefaultTubes    = 8
	mlbcfDefaultLit      = false
	mlbcfDefaultMaterial = ""
	mlbcfDefaultSeed     = int64(1)

	mlbcfMinTubes = 4
	mlbcfMaxTubes = 12
)

// mlbcfCommand builds the benchtop, floor-cabinet and domed-scifi styles of kiln gen mesh centrifuge, the models kiln gen mesh labcentrifuge made before it was merged into centrifuge.
var mlbcfCommand = &clikit.Command{
	Name:   "meshcentrifuge",
	Define: mlbcfDefine,
}

type mlbcfOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Tubes    int
	Lit      bool
	Material string
	Seed     int64
}

type mlbcfReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Tubes     int        `json:"tubes"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mlbcfResult struct {
	clikit.Result
	mlbcfReport
}

func mlbcfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		open     float64
		tubes    int
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlbcfDefaultStyle, "centrifuge `style`: benchtop, floor, or scifi")
	fs.Float64Var(&width, "width", 0, "chassis `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "chassis `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "chassis `height` in meters (0 uses style default)")
	fs.Float64Var(&open, "open", mlbcfDefaultOpen, "hinged lid opening `factor` (0..1)")
	fs.IntVar(&tubes, "tubes", mlbcfDefaultTubes, "number of seated sample test `tubes` in the rotor (4..12)")
	fs.BoolVar(&lit, "lit", mlbcfDefaultLit, "enable glowing digital RPM/timer readout and status LEDs")
	fs.StringVar(&material, "material", mlbcfDefaultMaterial, "chassis `material` preset: clinical, steel, biohazard, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mlbcfDefaultSeed, "deterministic PRNG `seed` for sample liquid variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh centrifuge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh centrifuge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mlbcfValidStyle(style) {
			return clikit.Usagef("-style must be benchtop, floor, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}
		if tubes < mlbcfMinTubes || tubes > mlbcfMaxTubes {
			return clikit.Usagef("-tubes must be in [%d, %d], got %d", mlbcfMinTubes, mlbcfMaxTubes, tubes)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mlbcfValidMaterial(material) {
			return clikit.Usagef("-material must be clinical, steel, biohazard, or scifi, got %q", material)
		}

		opts := mlbcfOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Tubes:    tubes,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mlbcfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlbcfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcentrifuge"},
			mlbcfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, open=%.2f, tubes=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Tubes, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlbcfValidStyle(s string) bool {
	switch s {
	case "benchtop", "floor", "scifi":
		return true
	default:
		return false
	}
}

func mlbcfValidMaterial(m string) bool {
	switch m {
	case "clinical", "steel", "biohazard", "scifi":
		return true
	default:
		return false
	}
}

func mlbcfDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "floor":
		return 0.68, 0.78, 0.94
	case "scifi":
		return 0.56, 0.56, 0.62
	default:
		return 0.36, 0.44, 0.28
	}
}

func mlbcfResolveMaterial(style, mat string) string {
	if mat != "" {
		return mat
	}
	switch style {
	case "floor":
		return "steel"
	case "scifi":
		return "scifi"
	default:
		return "clinical"
	}
}

// mlbcfRNG provides deterministic pseudo-random numbers without touching global state.
type mlbcfRNG struct {
	state uint64
}

func mlbcfNewRNG(seed int64) *mlbcfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlbcfRNG{state: s}
}

func (r *mlbcfRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlbcfRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mlbcfRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type mlbcfVec3 struct {
	x, y, z float64
}

func mlbcfAdd(a, b mlbcfVec3) mlbcfVec3           { return mlbcfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mlbcfSub(a, b mlbcfVec3) mlbcfVec3           { return mlbcfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mlbcfScale(a mlbcfVec3, s float64) mlbcfVec3 { return mlbcfVec3{a.x * s, a.y * s, a.z * s} }
func mlbcfDot(a, b mlbcfVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mlbcfCross(a, b mlbcfVec3) mlbcfVec3 {
	return mlbcfVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlbcfLen(a mlbcfVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mlbcfNorm(a mlbcfVec3) mlbcfVec3 {
	l := mlbcfLen(a)
	if l < 1e-12 {
		return mlbcfVec3{0, 1, 0}
	}
	return mlbcfVec3{a.x / l, a.y / l, a.z / l}
}

func mlbcfOrthonormalBasis(axis mlbcfVec3) (mlbcfVec3, mlbcfVec3, mlbcfVec3) {
	w := mlbcfNorm(axis)
	ref := mlbcfVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mlbcfVec3{1, 0, 0}
	}
	u := mlbcfNorm(mlbcfCross(ref, w))
	v := mlbcfCross(w, u)
	return u, v, w
}

// mlbcfRotX rotates point p around a hinge line parallel to X passing through pivot.
// Positive angle tilts a lid extending in +Z upward (+Y).
func mlbcfRotX(p, pivot mlbcfVec3, angleRad float64) mlbcfVec3 {
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	return mlbcfVec3{
		x: p.x,
		y: pivot.y + dy*c + dz*s,
		z: pivot.z - dy*s + dz*c,
	}
}

func mlbcfRotXDir(d mlbcfVec3, angleRad float64) mlbcfVec3 {
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	return mlbcfVec3{
		x: d.x,
		y: d.y*c + d.z*s,
		z: -d.y*s + d.z*c,
	}
}

type mlbcfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlbcfSubmesh) addVertex(p, n mlbcfVec3, u, v float64) uint32 {
	nn := mlbcfNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mlbcfSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mlbcfSubmesh) addQuad(p0, p1, p2, p3 mlbcfVec3) {
	n := mlbcfCross(mlbcfSub(p1, p0), mlbcfSub(p2, p0))
	if mlbcfLen(n) < 1e-12 {
		n = mlbcfCross(mlbcfSub(p2, p0), mlbcfSub(p3, p0))
	}
	if mlbcfLen(n) < 1e-12 {
		return
	}
	n = mlbcfNorm(n)
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mlbcfSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mlbcfVec3{x0, y0, z1}, mlbcfVec3{x1, y0, z1}, mlbcfVec3{x1, y1, z1}, mlbcfVec3{x0, y1, z1})
	// -Z back
	s.addQuad(mlbcfVec3{x1, y0, z0}, mlbcfVec3{x0, y0, z0}, mlbcfVec3{x0, y1, z0}, mlbcfVec3{x1, y1, z0})
	// +X right
	s.addQuad(mlbcfVec3{x1, y0, z1}, mlbcfVec3{x1, y0, z0}, mlbcfVec3{x1, y1, z0}, mlbcfVec3{x1, y1, z1})
	// -X left
	s.addQuad(mlbcfVec3{x0, y0, z0}, mlbcfVec3{x0, y0, z1}, mlbcfVec3{x0, y1, z1}, mlbcfVec3{x0, y1, z0})
	// +Y top
	s.addQuad(mlbcfVec3{x0, y1, z1}, mlbcfVec3{x1, y1, z1}, mlbcfVec3{x1, y1, z0}, mlbcfVec3{x0, y1, z0})
	// -Y bottom
	s.addQuad(mlbcfVec3{x0, y0, z0}, mlbcfVec3{x1, y0, z0}, mlbcfVec3{x1, y0, z1}, mlbcfVec3{x0, y0, z1})
}

func (s *mlbcfSubmesh) addOrientedBox(center, ax, ay, az mlbcfVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux := mlbcfScale(mlbcfNorm(ax), sx*0.5)
	uy := mlbcfScale(mlbcfNorm(ay), sy*0.5)
	uz := mlbcfScale(mlbcfNorm(az), sz*0.5)
	pt := func(ix, iy, iz float64) mlbcfVec3 {
		return mlbcfAdd(center, mlbcfAdd(mlbcfScale(ux, ix), mlbcfAdd(mlbcfScale(uy, iy), mlbcfScale(uz, iz))))
	}
	// +Z
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))
	// -Z
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1))
	// +X
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))
	// -X
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1))
	// +Y
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))
	// -Y
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1))
}

// addFrustum adds a cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (s *mlbcfSubmesh) addFrustum(p0, p1 mlbcfVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := mlbcfSub(p1, p0)
	length := mlbcfLen(axis)
	if length < 1e-7 || (r0 < 1e-7 && r1 < 1e-7) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	u, v, w := mlbcfOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
		n := mlbcfNorm(mlbcfAdd(radDir, mlbcfScale(w, slope)))
		pt0 := mlbcfAdd(p0, mlbcfScale(radDir, r0))
		pt1 := mlbcfAdd(p1, mlbcfScale(radDir, r1))
		ring0[i] = s.addVertex(pt0, n, t, 0)
		ring1[i] = s.addVertex(pt1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-7 {
		nb := mlbcfScale(w, -1)
		cIdx := s.addVertex(p0, nb, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
			cRing[i] = s.addVertex(mlbcfAdd(p0, mlbcfScale(radDir, r0)), nb, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i+1], cRing[i])
		}
	}

	if capTop && r1 > 1e-7 {
		nt := w
		cIdx := s.addVertex(p1, nt, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
			cRing[i] = s.addVertex(mlbcfAdd(p1, mlbcfScale(radDir, r1)), nt, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i], cRing[i+1])
		}
	}
}

// addAnnulus adds a hollow cylindrical ring / recessed bowl liner from p0 to p1 with inner and outer radii.
func (s *mlbcfSubmesh) addAnnulus(p0, p1 mlbcfVec3, rIn, rOut float64, segs int, capBottom, capTop bool) {
	if rOut <= rIn+1e-6 {
		return
	}
	axis := mlbcfSub(p1, p0)
	if mlbcfLen(axis) < 1e-7 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mlbcfOrthonormalBasis(axis)

	// Outer wall (outward normals)
	o0 := make([]uint32, segs+1)
	o1 := make([]uint32, segs+1)
	// Inner wall (inward normals)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
		nOut := rad
		nIn := mlbcfScale(rad, -1)
		o0[i] = s.addVertex(mlbcfAdd(p0, mlbcfScale(rad, rOut)), nOut, t, 0)
		o1[i] = s.addVertex(mlbcfAdd(p1, mlbcfScale(rad, rOut)), nOut, t, 1)
		in0[i] = s.addVertex(mlbcfAdd(p0, mlbcfScale(rad, rIn)), nIn, t, 0)
		in1[i] = s.addVertex(mlbcfAdd(p1, mlbcfScale(rad, rIn)), nIn, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(o0[i], o0[i+1], o1[i+1])
		s.addTri(o0[i], o1[i+1], o1[i])

		s.addTri(in0[i], in1[i+1], in0[i+1])
		s.addTri(in0[i], in1[i], in1[i+1])
	}

	if capTop {
		nt := w
		ti := make([]uint32, segs+1)
		to := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
			ti[i] = s.addVertex(mlbcfAdd(p1, mlbcfScale(rad, rIn)), nt, t, 0)
			to[i] = s.addVertex(mlbcfAdd(p1, mlbcfScale(rad, rOut)), nt, t, 1)
		}
		for i := 0; i < segs; i++ {
			s.addTri(ti[i], to[i], to[i+1])
			s.addTri(ti[i], to[i+1], ti[i+1])
		}
	}

	if capBottom {
		nb := mlbcfScale(w, -1)
		bi := make([]uint32, segs+1)
		bo := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
			bi[i] = s.addVertex(mlbcfAdd(p0, mlbcfScale(rad, rIn)), nb, t, 0)
			bo[i] = s.addVertex(mlbcfAdd(p0, mlbcfScale(rad, rOut)), nb, t, 1)
		}
		for i := 0; i < segs; i++ {
			s.addTri(bi[i], bo[i+1], bo[i])
			s.addTri(bi[i], bi[i+1], bo[i+1])
		}
	}
}

// addTorus adds a horizontal ring around center with major radius R and tube radius r.
func (s *mlbcfSubmesh) addTorus(center mlbcfVec3, majorR, tubeR float64, segsU, segsV int) {
	if majorR <= 1e-6 || tubeR <= 1e-6 {
		return
	}
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	grid := make([][]uint32, segsU+1)
	for i := 0; i <= segsU; i++ {
		u := float64(i) / float64(segsU)
		phi := u * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ringCenter := mlbcfVec3{center.x + majorR*cp, center.y, center.z + majorR*sp}
		radDir := mlbcfVec3{cp, 0, sp}
		grid[i] = make([]uint32, segsV+1)
		for j := 0; j <= segsV; j++ {
			v := float64(j) / float64(segsV)
			theta := v * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mlbcfVec3{radDir.x * ct, st, radDir.z * ct}
			pt := mlbcfAdd(ringCenter, mlbcfScale(n, tubeR))
			grid[i][j] = s.addVertex(pt, n, u, v)
		}
	}
	for i := 0; i < segsU; i++ {
		for j := 0; j < segsV; j++ {
			s.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
			s.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
		}
	}
}

// addDome adds a smooth dome cap oriented along axis (up) starting at baseCenter.
func (s *mlbcfSubmesh) addDome(baseCenter, up mlbcfVec3, radius, height float64, segsU, segsV int) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mlbcfOrthonormalBasis(up)
	grid := make([][]uint32, segsV+1)
	for j := 0; j <= segsV; j++ {
		vf := float64(j) / float64(segsV)
		lat := vf * math.Pi * 0.5
		cl, sl := math.Cos(lat), math.Sin(lat)
		grid[j] = make([]uint32, segsU+1)
		for i := 0; i <= segsU; i++ {
			uf := float64(i) / float64(segsU)
			lon := uf * 2 * math.Pi
			ca, sa := math.Cos(lon), math.Sin(lon)
			radDir := mlbcfAdd(mlbcfScale(u, ca), mlbcfScale(v, sa))
			pt := mlbcfAdd(baseCenter, mlbcfAdd(mlbcfScale(radDir, radius*cl), mlbcfScale(w, height*sl)))
			n := mlbcfNorm(mlbcfAdd(mlbcfScale(radDir, cl/radius), mlbcfScale(w, sl/height)))
			grid[j][i] = s.addVertex(pt, n, uf, vf)
		}
	}
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			s.addTri(grid[j][i], grid[j][i+1], grid[j+1][i+1])
			s.addTri(grid[j][i], grid[j+1][i+1], grid[j+1][i])
		}
	}
}

// addRecessedDeckWithHole creates a rectangular top deck with a circular opening for the rotor chamber.
func (s *mlbcfSubmesh) addRecessedDeckWithHole(cx, cz, yTop, yBot, w, d, holeR float64, segs int) {
	if segs < 16 {
		segs = 16
	}
	hx, hz := w*0.5, d*0.5
	outer := make([]mlbcfVec3, segs+1)
	inner := make([]mlbcfVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := (float64(i) / float64(segs)) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Ray from center to rectangle boundary
		tx := math.Inf(1)
		if math.Abs(ca) > 1e-9 {
			tx = hx / math.Abs(ca)
		}
		tz := math.Inf(1)
		if math.Abs(sa) > 1e-9 {
			tz = hz / math.Abs(sa)
		}
		t := math.Min(tx, tz)
		outer[i] = mlbcfVec3{cx + ca*t, yTop, cz + sa*t}
		inner[i] = mlbcfVec3{cx + ca*holeR, yTop, cz + sa*holeR}
	}
	// Top surface (yTop)
	for i := 0; i < segs; i++ {
		s.addQuad(inner[i], inner[i+1], outer[i+1], outer[i])
	}
	// Inner vertical rim down to yBot
	for i := 0; i < segs; i++ {
		p0 := inner[i]
		p1 := inner[i+1]
		b0 := mlbcfVec3{p0.x, yBot, p0.z}
		b1 := mlbcfVec3{p1.x, yBot, p1.z}
		s.addQuad(p1, p0, b0, b1)
	}
}

type mlbcfMeshes struct {
	chassis  mlbcfSubmesh
	accent   mlbcfSubmesh
	dark     mlbcfSubmesh
	rubber   mlbcfSubmesh
	metal    mlbcfSubmesh
	glass    mlbcfSubmesh
	sampleA  mlbcfSubmesh
	sampleB  mlbcfSubmesh
	sampleC  mlbcfSubmesh
	cap      mlbcfSubmesh
	display  mlbcfSubmesh
	ledGreen mlbcfSubmesh
	ledAmber mlbcfSubmesh
}

func (m *mlbcfMeshes) sampleSlot(idx int) *mlbcfSubmesh {
	switch idx % 3 {
	case 0:
		return &m.sampleA
	case 1:
		return &m.sampleB
	default:
		return &m.sampleC
	}
}

// mlbcfAddRotorAndTubes builds the internal stainless bowl, machined angled aluminum rotor, and seated test tubes.
func mlbcfAddRotorAndTubes(ms *mlbcfMeshes, rng *mlbcfRNG, cx, cz, bowlBotY, bowlTopY, bowlR float64, tubes int, scifiMode bool) {
	bowlH := bowlTopY - bowlBotY
	// Stainless chamber bowl floor & inner wall
	ms.metal.addFrustum(
		mlbcfVec3{cx, bowlBotY - 0.004, cz},
		mlbcfVec3{cx, bowlBotY, cz},
		bowlR, bowlR, 28, false, true,
	)
	ms.metal.addAnnulus(
		mlbcfVec3{cx, bowlBotY, cz},
		mlbcfVec3{cx, bowlTopY, cz},
		bowlR*0.95, bowlR, 28, false, true,
	)
	// Rubber sealing gasket around chamber rim
	ms.rubber.addTorus(mlbcfVec3{cx, bowlTopY + 0.004, cz}, bowlR*0.985, bowlR*0.032, 28, 8)

	// Central drive spindle & rotor locking nut
	rotorBotY := bowlBotY + bowlH*0.18
	rotorTopY := bowlBotY + bowlH*0.72
	rotorR := bowlR * 0.72
	ms.metal.addFrustum(
		mlbcfVec3{cx, bowlBotY, cz},
		mlbcfVec3{cx, rotorBotY, cz},
		rotorR*0.16, rotorR*0.16, 16, false, false,
	)

	// Main fixed-angle machined aluminum rotor body
	ms.metal.addFrustum(
		mlbcfVec3{cx, rotorBotY, cz},
		mlbcfVec3{cx, rotorTopY, cz},
		rotorR*0.96, rotorR*0.58, 28, true, true,
	)
	// Top rotor hub collar & knurled locking knob
	hubTopY := rotorTopY + bowlH*0.16
	ms.metal.addFrustum(
		mlbcfVec3{cx, rotorTopY, cz},
		mlbcfVec3{cx, hubTopY, cz},
		rotorR*0.26, rotorR*0.22, 16, false, true,
	)
	ms.dark.addFrustum(
		mlbcfVec3{cx, hubTopY, cz},
		mlbcfVec3{cx, hubTopY + bowlH*0.06, cz},
		rotorR*0.17, rotorR*0.14, 14, false, true,
	)

	if scifiMode {
		// Sci-fi glowing plasma/UV containment ring inside upper bowl
		ms.ledAmber.addTorus(mlbcfVec3{cx, bowlTopY - bowlH*0.14, cz}, bowlR*0.91, bowlR*0.022, 28, 8)
		// Central glowing telemetry core
		ms.ledGreen.addFrustum(
			mlbcfVec3{cx, hubTopY + bowlH*0.06, cz},
			mlbcfVec3{cx, hubTopY + bowlH*0.10, cz},
			rotorR*0.10, rotorR*0.08, 12, false, true,
		)
	}

	// Seated angled sample test tubes
	tubeLen := bowlH * 0.78
	tubeR := math.Min(rotorR*0.145, (2*math.Pi*rotorR*0.62)/float64(tubes)*0.30)
	if tubeR < 0.005 {
		tubeR = 0.005
	}
	tiltRad := 0.56 // ~32 deg outward tilt from vertical
	seatY := rotorBotY + (rotorTopY-rotorBotY)*0.55
	seatR := rotorR * 0.64

	for i := 0; i < tubes; i++ {
		ang := (float64(i) / float64(tubes)) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mlbcfVec3{ca, 0, sa}
		// Axis points upward and slightly inward toward top center, so tube bottom sits outward at bottom of rotor
		// and open cap faces upward-inward for easy loading (realistic fixed-angle rotor geometry).
		axis := mlbcfNorm(mlbcfAdd(mlbcfScale(radDir, -math.Sin(tiltRad)), mlbcfVec3{0, math.Cos(tiltRad), 0}))

		// Rotor socket collar rim
		seatCenter := mlbcfVec3{cx + ca*seatR, seatY, cz + sa*seatR}
		collarBot := mlbcfAdd(seatCenter, mlbcfScale(axis, -tubeLen*0.08))
		collarTop := mlbcfAdd(seatCenter, mlbcfScale(axis, tubeLen*0.12))
		ms.dark.addAnnulus(collarBot, collarTop, tubeR*1.04, tubeR*1.26, 12, false, true)

		// Glass test tube body (slightly tapered conical bottom to cylindrical upper wall)
		tubeBot := mlbcfAdd(seatCenter, mlbcfScale(axis, -tubeLen*0.42))
		tubeMid := mlbcfAdd(seatCenter, mlbcfScale(axis, -tubeLen*0.24))
		tubeTop := mlbcfAdd(seatCenter, mlbcfScale(axis, tubeLen*0.48))
		ms.glass.addFrustum(tubeBot, tubeMid, tubeR*0.35, tubeR, 12, true, false)
		ms.glass.addFrustum(tubeMid, tubeTop, tubeR, tubeR, 12, false, false)

		// Inner colored sample reagent liquid (deterministic color + fill level per tube)
		fillFrac := 0.42 + 0.34*rng.float01()
		liqTop := mlbcfAdd(tubeBot, mlbcfScale(axis, tubeLen*0.86*fillFrac))
		sampleSub := ms.sampleSlot(i + rng.intN(3))
		sampleSub.addFrustum(
			mlbcfAdd(tubeBot, mlbcfScale(axis, tubeLen*0.04)),
			liqTop,
			tubeR*0.32, tubeR*0.84, 10, true, true,
		)

		// Color-coded snap-on or screw cap protruding cleanly from the top of the tube
		capBot := mlbcfAdd(tubeTop, mlbcfScale(axis, -tubeLen*0.03))
		capTop := mlbcfAdd(tubeTop, mlbcfScale(axis, tubeLen*0.11))
		ms.cap.addFrustum(capBot, capTop, tubeR*1.16, tubeR*1.12, 12, true, true)
	}
}

// mlbcfAddLouvers adds a recessed side exhaust vent pocket with angled slats on the +X or -X wall.
func mlbcfAddLouvers(ms *mlbcfMeshes, sideSign, wallX, cy, cz, height, depth float64, count int) {
	if count < 2 {
		count = 2
	}
	pocketDepth := 0.008
	// Recessed dark backing plate
	ms.dark.addBox(wallX-sideSign*pocketDepth*0.45, cy, cz, pocketDepth, height, depth)

	// Angled louver slats
	step := height / float64(count+1)
	slatThick := step * 0.28
	slatLen := pocketDepth * 1.45
	for i := 0; i < count; i++ {
		sy := (cy - height*0.5) + step*float64(i+1)
		ax := mlbcfVec3{sideSign * 0.72, -0.69, 0}
		ay := mlbcfVec3{sideSign * 0.69, 0.72, 0}
		az := mlbcfVec3{0, 0, 1}
		ms.chassis.addOrientedBox(
			mlbcfVec3{wallX + sideSign*0.002, sy, cz},
			ax, ay, az,
			slatLen, slatThick, depth*0.92,
		)
	}
}

// mlbcfAddControlPanel adds a sloped digital RPM/timer readout panel, status LEDs, knobs, and keypad.
func mlbcfAddControlPanel(ms *mlbcfMeshes, cx, panelY, panelZ, panelW, panelH, tiltRad float64, floorStyle bool) {
	// Normal pointing forward (+Z) and upward (+Y)
	ax := mlbcfVec3{1, 0, 0}
	ay := mlbcfNorm(mlbcfVec3{0, math.Cos(tiltRad), -math.Sin(tiltRad)})
	az := mlbcfNorm(mlbcfVec3{0, math.Sin(tiltRad), math.Cos(tiltRad)})
	center := mlbcfVec3{cx, panelY, panelZ}

	// Outer dark bezel backing
	ms.dark.addOrientedBox(center, ax, ay, az, panelW, panelH, 0.012)
	// Accent surround trim border (top and bottom strips)
	ms.accent.addOrientedBox(
		mlbcfAdd(center, mlbcfScale(ay, panelH*0.46)),
		ax, ay, az, panelW*1.02, panelH*0.08, 0.015,
	)
	ms.accent.addOrientedBox(
		mlbcfAdd(center, mlbcfScale(ay, -panelH*0.46)),
		ax, ay, az, panelW*1.02, panelH*0.08, 0.015,
	)

	// Digital RPM / RCF / Timer display screen
	dispW := panelW * 0.48
	dispH := panelH * 0.46
	dispCenter := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, -panelW*0.18), mlbcfAdd(mlbcfScale(ay, panelH*0.12), mlbcfScale(az, 0.008))))
	ms.display.addOrientedBox(dispCenter, ax, ay, az, dispW, dispH, 0.004)

	if floorStyle {
		// Secondary temperature/vacuum readout for refrigerated ultracentrifuge
		secCenter := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, panelW*0.26), mlbcfAdd(mlbcfScale(ay, panelH*0.12), mlbcfScale(az, 0.008))))
		ms.display.addOrientedBox(secCenter, ax, ay, az, panelW*0.28, dispH, 0.004)
	} else {
		// Dual rotary encoder dials (RPM & Time) on the right side
		knobR := math.Min(panelH*0.17, panelW*0.08)
		for k := 0; k < 2; k++ {
			kx := panelW * (0.16 + float64(k)*0.20)
			kBase := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, kx), mlbcfAdd(mlbcfScale(ay, panelH*0.10), mlbcfScale(az, 0.006))))
			kTip := mlbcfAdd(kBase, mlbcfScale(az, knobR*0.85))
			ms.metal.addFrustum(kBase, kTip, knobR, knobR*0.88, 14, false, true)
			ms.rubber.addFrustum(
				mlbcfAdd(kBase, mlbcfScale(az, knobR*0.15)),
				mlbcfAdd(kBase, mlbcfScale(az, knobR*0.72)),
				knobR*1.03, knobR*0.95, 14, false, false,
			)
		}
	}

	// Bottom row tactile membrane keypad buttons
	btnCount := 5
	btnW := panelW * 0.11
	btnH := panelH * 0.16
	for b := 0; b < btnCount; b++ {
		bx := -panelW*0.34 + float64(b)*(panelW*0.145)
		bCenter := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, bx), mlbcfAdd(mlbcfScale(ay, -panelH*0.26), mlbcfScale(az, 0.008))))
		if b == 0 {
			ms.ledGreen.addOrientedBox(bCenter, ax, ay, az, btnW, btnH, 0.006)
		} else if b == btnCount-1 {
			ms.ledAmber.addOrientedBox(bCenter, ax, ay, az, btnW, btnH, 0.006)
		} else {
			ms.rubber.addOrientedBox(bCenter, ax, ay, az, btnW, btnH, 0.006)
		}
	}

	// Status LED indicators (Power/Run green + Lid-Lock/Brake amber)
	ledR := math.Min(panelH*0.055, 0.008)
	led1Base := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, panelW*0.34), mlbcfAdd(mlbcfScale(ay, -panelH*0.26), mlbcfScale(az, 0.006))))
	ms.ledGreen.addFrustum(led1Base, mlbcfAdd(led1Base, mlbcfScale(az, 0.006)), ledR, ledR*0.85, 10, false, true)

	led2Base := mlbcfAdd(center, mlbcfAdd(mlbcfScale(ax, panelW*0.42), mlbcfAdd(mlbcfScale(ay, -panelH*0.26), mlbcfScale(az, 0.006))))
	ms.ledAmber.addFrustum(led2Base, mlbcfAdd(led2Base, mlbcfScale(az, 0.006)), ledR, ledR*0.85, 10, false, true)
}

// mlbcfAddHingedLid builds a hinged lid rotating around (0, hingeY, hingeZ) by angleRad.
func mlbcfAddHingedLid(ms *mlbcfMeshes, hingeY, hingeZ, lidW, lidD, lidH, angleRad float64, armored bool) {
	pivot := mlbcfVec3{0, hingeY, hingeZ}

	// Rear heavy-duty aluminum hinge knuckles
	for _, hx := range []float64{-lidW * 0.28, lidW * 0.28} {
		ms.metal.addFrustum(
			mlbcfVec3{hx - lidW*0.07, hingeY, hingeZ},
			mlbcfVec3{hx + lidW*0.07, hingeY, hingeZ},
			lidH*0.28, lidH*0.28, 12, true, true,
		)
	}

	ax := mlbcfVec3{1, 0, 0}
	ay := mlbcfRotXDir(mlbcfVec3{0, 1, 0}, angleRad)
	az := mlbcfRotXDir(mlbcfVec3{0, 0, 1}, angleRad)
	xform := func(local mlbcfVec3) mlbcfVec3 {
		return mlbcfRotX(local, pivot, angleRad)
	}

	lidCenterZ := hingeZ + lidD*0.5
	// Main lid frame (built around a central viewing window opening)
	frameThick := lidH * 0.55
	winW := lidW * 0.44
	winD := lidD * 0.44
	sideW := (lidW - winW) * 0.5
	fbD := (lidD - winD) * 0.5
	midY := hingeY + frameThick*0.5

	// Left & right lid cheeks
	ms.chassis.addOrientedBox(xform(mlbcfVec3{-(winW + sideW) * 0.5, midY, lidCenterZ}), ax, ay, az, sideW, frameThick, lidD)
	ms.chassis.addOrientedBox(xform(mlbcfVec3{(winW + sideW) * 0.5, midY, lidCenterZ}), ax, ay, az, sideW, frameThick, lidD)
	// Rear & front lid beams
	ms.chassis.addOrientedBox(xform(mlbcfVec3{0, midY, hingeZ + fbD*0.5}), ax, ay, az, winW, frameThick, fbD)
	ms.chassis.addOrientedBox(xform(mlbcfVec3{0, midY, hingeZ + lidD - fbD*0.5}), ax, ay, az, winW, frameThick, fbD)

	// Accent front lip trim & stainless latch tongue
	ms.accent.addOrientedBox(xform(mlbcfVec3{0, midY, hingeZ + lidD + 0.003}), ax, ay, az, lidW*0.94, frameThick*0.65, 0.012)
	ms.metal.addOrientedBox(xform(mlbcfVec3{0, hingeY - 0.008, hingeZ + lidD - 0.016}), ax, ay, az, lidW*0.14, 0.018, 0.014)

	// Translucent polycarbonate viewing window / armored viewport
	winCenter := xform(mlbcfVec3{0, midY + frameThick*0.08, lidCenterZ})
	ms.glass.addOrientedBox(winCenter, ax, ay, az, winW*0.98, frameThick*0.36, winD*0.98)
	// Dark gasket frame around viewing window
	ms.dark.addOrientedBox(xform(mlbcfVec3{0, midY + frameThick*0.30, hingeZ + fbD}), ax, ay, az, winW*1.04, 0.008, 0.012)
	ms.dark.addOrientedBox(xform(mlbcfVec3{0, midY + frameThick*0.30, hingeZ + lidD - fbD}), ax, ay, az, winW*1.04, 0.008, 0.012)

	if armored {
		// Floor ultracentrifuge heavy pull handle bar across front edge of lid
		handleZ := hingeZ + lidD - 0.045
		handleY := hingeY + frameThick + 0.028
		ms.metal.addFrustum(
			xform(mlbcfVec3{-lidW * 0.24, handleY, handleZ}),
			xform(mlbcfVec3{lidW * 0.24, handleY, handleZ}),
			0.012, 0.012, 12, true, true,
		)
		for _, sx := range []float64{-lidW * 0.22, lidW * 0.22} {
			ms.metal.addFrustum(
				xform(mlbcfVec3{sx, hingeY + frameThick, handleZ}),
				xform(mlbcfVec3{sx, handleY, handleZ}),
				0.010, 0.010, 10, false, false,
			)
		}

		// Twin telescopic pneumatic gas struts connecting chassis rim to lid underside
		for _, side := range []float64{-1, 1} {
			pAnchor := mlbcfVec3{side * lidW * 0.43, hingeY - 0.025, hingeZ + lidD*0.42}
			pLid := xform(mlbcfVec3{side * lidW * 0.43, hingeY + 0.004, hingeZ + lidD*0.36})
			mid := mlbcfAdd(pAnchor, mlbcfScale(mlbcfSub(pLid, pAnchor), 0.55))
			ms.dark.addFrustum(pAnchor, mid, 0.011, 0.011, 10, true, true)
			ms.metal.addFrustum(mid, pLid, 0.0065, 0.0065, 10, true, true)
		}
	}
}

func mlbcfBuildBenchtop(ms *mlbcfMeshes, rng *mlbcfRNG, w, d, h, open float64, tubes int) {
	footH := h * 0.065
	footR := math.Min(w, d) * 0.075
	// 4 rubber anti-vibration feet grounded at y = 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w*0.5 - footR*1.45)
			fz := sz * (d*0.5 - footR*1.45)
			ms.rubber.addFrustum(mlbcfVec3{fx, 0, fz}, mlbcfVec3{fx, footH, fz}, footR, footR*0.86, 14, true, true)
			ms.metal.addFrustum(mlbcfVec3{fx, footH * 0.72, fz}, mlbcfVec3{fx, footH, fz}, footR*0.92, footR*0.92, 14, false, false)
		}
	}

	// Lower chassis skirt
	skirtH := h * 0.12
	bodyBotY := footH
	ms.dark.addBox(0, bodyBotY+skirtH*0.5, 0, w*0.94, skirtH, d*0.94)

	// Main chassis rear & side volume (leaves front sloped console + recessed circular rotor chamber)
	deckY := h * 0.78
	bodyH := deckY - (bodyBotY + skirtH)
	chamberD := d * 0.74
	chamberCenterZ := -d*0.5 + chamberD*0.5
	bowlR := math.Min(w, chamberD) * 0.37
	bowlBotY := bodyBotY + skirtH + bodyH*0.18

	// Outer walls surrounding the rotor chamber
	// Left, right, rear, front-of-chamber walls
	wallThickX := (w - bowlR*2) * 0.5
	if wallThickX < w*0.08 {
		wallThickX = w * 0.08
	}
	// Solid lower base below bowl
	ms.chassis.addBox(0, (bodyBotY+skirtH+bowlBotY)*0.5, chamberCenterZ, w, bowlBotY-(bodyBotY+skirtH), chamberD)
	// Outer side/rear/front enclosure blocks from bowlBotY to deckY around the recessed bowl
	ringH := deckY - bowlBotY
	ringMidY := (bowlBotY + deckY) * 0.5
	ms.chassis.addBox(-(bowlR + wallThickX*0.5), ringMidY, chamberCenterZ, wallThickX, ringH, chamberD)
	ms.chassis.addBox(+(bowlR + wallThickX*0.5), ringMidY, chamberCenterZ, wallThickX, ringH, chamberD)
	rearWallD := (chamberD - bowlR*2) * 0.5
	if rearWallD < 0.015 {
		rearWallD = 0.015
	}
	ms.chassis.addBox(0, ringMidY, chamberCenterZ-bowlR-rearWallD*0.5, bowlR*2, ringH, rearWallD)
	ms.chassis.addBox(0, ringMidY, chamberCenterZ+bowlR+rearWallD*0.5, bowlR*2, ringH, rearWallD)
	// Smooth top deck plate with circular rotor opening
	ms.chassis.addRecessedDeckWithHole(0, chamberCenterZ, deckY, bowlBotY, w, chamberD, bowlR, 28)

	// Waist accent stripe wrapping sides and rear
	stripeY := bodyBotY + skirtH + bodyH*0.35
	ms.accent.addBox(0, stripeY, chamberCenterZ, w+0.005, h*0.045, chamberD+0.005)

	// Sloped front digital control console (+Z face)
	frontZ0 := chamberCenterZ + chamberD*0.5
	frontZ1 := d * 0.5
	consoleD := frontZ1 - frontZ0
	consoleBotY := bodyBotY + skirtH
	consoleTopY := deckY * 0.92
	// Console lower wedge base
	ms.chassis.addBox(0, consoleBotY+(consoleTopY-consoleBotY)*0.28, frontZ0+consoleD*0.5, w*0.96, (consoleTopY-consoleBotY)*0.56, consoleD)
	// Sloped front control face
	slopeDy := consoleTopY - (consoleBotY + (consoleTopY-consoleBotY)*0.32)
	slopeDz := consoleD
	tiltRad := math.Atan2(slopeDy, slopeDz)
	panelH := math.Hypot(slopeDy, slopeDz) * 0.92
	panelY := consoleBotY + (consoleTopY-consoleBotY)*0.62
	panelZ := frontZ0 + consoleD*0.52
	mlbcfAddControlPanel(ms, 0, panelY, panelZ, w*0.86, panelH, tiltRad, false)

	// Side exhaust louvers (±X)
	louverY := bodyBotY + skirtH + bodyH*0.56
	mlbcfAddLouvers(ms, -1, -w*0.5, louverY, chamberCenterZ, bodyH*0.48, chamberD*0.52, 6)
	mlbcfAddLouvers(ms, 1, w*0.5, louverY, chamberCenterZ, bodyH*0.48, chamberD*0.52, 6)

	// Rear power module & exhaust fan grille (-Z)
	rearZ := -d * 0.5
	ms.dark.addBox(-w*0.24, bodyBotY+skirtH+bodyH*0.32, rearZ-0.004, w*0.16, bodyH*0.26, 0.010)
	ms.metal.addTorus(mlbcfVec3{w * 0.18, bodyBotY + skirtH + bodyH*0.52, rearZ - 0.004}, w*0.14, 0.004, 18, 6)
	ms.dark.addFrustum(
		mlbcfVec3{w * 0.18, bodyBotY + skirtH + bodyH*0.52, rearZ - 0.006},
		mlbcfVec3{w * 0.18, bodyBotY + skirtH + bodyH*0.52, rearZ + 0.002},
		w*0.13, w*0.13, 18, true, false,
	)

	// Internal stainless chamber bowl, angled aluminum rotor, and seated test tubes
	mlbcfAddRotorAndTubes(ms, rng, 0, chamberCenterZ, bowlBotY, deckY, bowlR, tubes, false)

	// Hinged translucent/armored lid
	lidH := h - deckY
	lidAngle := open * (82.0 * math.Pi / 180.0)
	mlbcfAddHingedLid(ms, deckY+0.006, chamberCenterZ-chamberD*0.46, w*0.96, chamberD*0.94, lidH, lidAngle, false)
}

func mlbcfBuildFloor(ms *mlbcfMeshes, rng *mlbcfRNG, w, d, h, open float64, tubes int) {
	// Heavy-duty caster wheels + leveling pads grounded at y = 0
	casterH := h * 0.06
	wheelR := casterH * 0.44
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 - w*0.11)
			cz := sz * (d*0.5 - d*0.11)
			// Rubber wheel cylinder (axis along X, 16 segs so bottom lands at exact y = 0)
			ms.rubber.addFrustum(
				mlbcfVec3{cx - 0.018, wheelR, cz},
				mlbcfVec3{cx + 0.018, wheelR, cz},
				wheelR, wheelR, 16, true, true,
			)
			// Steel caster yoke
			ms.dark.addBox(cx, wheelR*1.45, cz, 0.044, casterH*0.62, 0.044)
		}
	}

	// Recessed kick-plate plinth
	plinthH := h * 0.06
	plinthBotY := casterH
	ms.dark.addBox(0, plinthBotY+plinthH*0.5, 0, w*0.92, plinthH, d*0.92)

	// Tall refrigerated cabinet body
	cabBotY := plinthBotY + plinthH
	deckY := h * 0.85
	cabH := deckY - cabBotY
	chamberD := d * 0.78
	chamberCenterZ := -d*0.5 + chamberD*0.5
	bowlR := math.Min(w, chamberD) * 0.36
	bowlBotY := deckY - cabH*0.38

	// Lower refrigeration compressor compartment (solid cabinet below bowlBotY)
	ms.chassis.addBox(0, (cabBotY+bowlBotY)*0.5, 0, w, bowlBotY-cabBotY, d)

	// Upper chamber walls from bowlBotY to deckY around the circular vacuum bowl
	ringH := deckY - bowlBotY
	ringMidY := (bowlBotY + deckY) * 0.5
	wallX := (w - bowlR*2) * 0.5
	if wallX < w*0.08 {
		wallX = w * 0.08
	}
	ms.chassis.addBox(-(bowlR + wallX*0.5), ringMidY, chamberCenterZ, wallX, ringH, chamberD)
	ms.chassis.addBox(+(bowlR + wallX*0.5), ringMidY, chamberCenterZ, wallX, ringH, chamberD)
	rearWallD := (chamberD - bowlR*2) * 0.5
	if rearWallD < 0.02 {
		rearWallD = 0.02
	}
	ms.chassis.addBox(0, ringMidY, chamberCenterZ-bowlR-rearWallD*0.5, bowlR*2, ringH, rearWallD)
	ms.chassis.addBox(0, ringMidY, chamberCenterZ+bowlR+rearWallD*0.5, bowlR*2, ringH, rearWallD)
	ms.chassis.addRecessedDeckWithHole(0, chamberCenterZ, deckY, bowlBotY, w, chamberD, bowlR, 32)

	// Vertical accent bumper trims on front corners
	for _, sx := range []float64{-1, 1} {
		ms.accent.addBox(sx*(w*0.5-0.012), cabBotY+cabH*0.48, d*0.5-0.012, 0.028, cabH*0.92, 0.028)
	}

	// Front lower refrigeration condenser grille (10 horizontal louvers)
	grilleH := (bowlBotY - cabBotY) * 0.56
	grilleY := cabBotY + (bowlBotY-cabBotY)*0.42
	ms.dark.addBox(0, grilleY, d*0.5-0.004, w*0.76, grilleH, 0.014)
	for i := 0; i < 10; i++ {
		ly := (grilleY - grilleH*0.44) + float64(i)*(grilleH*0.88/9.0)
		ms.chassis.addBox(0, ly, d*0.5+0.004, w*0.72, grilleH*0.04, 0.012)
	}

	// Upper front sloped digital control bridge (+Z)
	frontZ0 := chamberCenterZ + chamberD*0.5
	frontZ1 := d * 0.5
	consoleD := frontZ1 - frontZ0
	ms.chassis.addBox(0, bowlBotY+ringH*0.36, frontZ0+consoleD*0.5, w, ringH*0.72, consoleD)
	tiltRad := 0.62 // ~35 deg ergonomic operator angle
	mlbcfAddControlPanel(ms, 0, bowlBotY+ringH*0.78, frontZ0+consoleD*0.56, w*0.84, ringH*0.56, tiltRad, true)

	// Side cooling louvers + stainless side grab handles
	mlbcfAddLouvers(ms, -1, -w*0.5, cabBotY+cabH*0.34, 0, cabH*0.44, d*0.56, 8)
	mlbcfAddLouvers(ms, 1, w*0.5, cabBotY+cabH*0.34, 0, cabH*0.44, d*0.56, 8)
	for _, side := range []float64{-1, 1} {
		hx := side * (w*0.5 + 0.026)
		hy := deckY - ringH*0.28
		ms.metal.addFrustum(mlbcfVec3{hx, hy, -d * 0.18}, mlbcfVec3{hx, hy, d * 0.18}, 0.011, 0.011, 10, true, true)
		for _, hz := range []float64{-d * 0.16, d * 0.16} {
			ms.metal.addFrustum(mlbcfVec3{side * w * 0.5, hy, hz}, mlbcfVec3{hx, hy, hz}, 0.009, 0.009, 8, false, false)
		}
	}

	// Rear vacuum/power manifold block
	ms.dark.addBox(0, cabBotY+cabH*0.26, -d*0.5-0.016, w*0.42, cabH*0.30, 0.032)
	for _, px := range []float64{-w * 0.12, 0, w * 0.12} {
		ms.metal.addFrustum(
			mlbcfVec3{px, cabBotY + cabH*0.26, -d*0.5 - 0.032},
			mlbcfVec3{px, cabBotY + cabH*0.26, -d*0.5 - 0.062},
			0.018, 0.015, 12, false, true,
		)
	}

	// Deep refrigerated ultracentrifuge bowl, machined rotor & tubes
	mlbcfAddRotorAndTubes(ms, rng, 0, chamberCenterZ, bowlBotY, deckY, bowlR, tubes, false)

	// Heavy armored hinged lid with pneumatic struts
	lidH := h - deckY
	lidAngle := open * (78.0 * math.Pi / 180.0)
	mlbcfAddHingedLid(ms, deckY+0.008, chamberCenterZ-chamberD*0.46, w*0.96, chamberD*0.94, lidH, lidAngle, true)
}

func mlbcfBuildSciFi(ms *mlbcfMeshes, rng *mlbcfRNG, w, d, h, open float64, tubes int) {
	radius := math.Min(w, d) * 0.46
	footH := h * 0.08
	padR := radius * 0.18

	// 4 splayed magnetic-damping stabilizer legs grounded at y = 0
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		footPos := mlbcfVec3{ca * radius * 0.96, 0, sa * radius * 0.96}
		ms.rubber.addFrustum(footPos, mlbcfVec3{footPos.x, footH * 0.45, footPos.z}, padR, padR*0.82, 12, true, true)
		ms.metal.addFrustum(
			mlbcfVec3{footPos.x, footH * 0.45, footPos.z},
			mlbcfVec3{ca * radius * 0.68, h * 0.22, sa * radius * 0.68},
			padR*0.42, padR*0.36, 10, true, true,
		)
	}

	// Octagonal drive pedestal
	pedBotY := footH * 0.85
	pedTopY := h * 0.30
	ms.dark.addFrustum(
		mlbcfVec3{0, pedBotY, 0},
		mlbcfVec3{0, pedTopY, 0},
		radius*0.84, radius*0.92, 8, true, true,
	)
	// Glowing lower containment telemetry ring
	ms.ledGreen.addTorus(mlbcfVec3{0, (pedBotY + pedTopY) * 0.52, 0}, radius*0.90, radius*0.026, 24, 8)

	// Main zero-G cylindrical/octagonal containment drum housing
	drumBotY := pedTopY
	deckY := h * 0.72
	drumR := radius * 0.94
	bowlR := drumR * 0.78
	bowlBotY := drumBotY + (deckY-drumBotY)*0.16

	// Outer armored drum shell (hollow annulus so the top opens into the rotor drum!)
	ms.chassis.addAnnulus(
		mlbcfVec3{0, drumBotY, 0},
		mlbcfVec3{0, deckY, 0},
		bowlR, drumR, 16, true, true,
	)
	// Solid floor beneath the bowl
	ms.dark.addFrustum(
		mlbcfVec3{0, drumBotY, 0},
		mlbcfVec3{0, bowlBotY, 0},
		bowlR*1.02, bowlR*1.02, 16, true, true,
	)

	// 8 armored vertical clamping ribs + accent stripes around the drum
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		ax := mlbcfVec3{-sa, 0, ca}
		ay := mlbcfVec3{0, 1, 0}
		az := mlbcfVec3{ca, 0, sa}
		ribCenter := mlbcfVec3{ca * (drumR + 0.010), (drumBotY + deckY) * 0.5, sa * (drumR + 0.010)}
		ms.metal.addOrientedBox(ribCenter, ax, ay, az, drumR*0.14, (deckY-drumBotY)*0.94, 0.024)
		if i%2 == 1 {
			ms.accent.addOrientedBox(
				mlbcfAdd(ribCenter, mlbcfScale(az, 0.014)),
				ax, ay, az, drumR*0.08, (deckY-drumBotY)*0.72, 0.010,
			)
		}
	}

	// Side exhaust louvers integrated on ±X flanks of the drum
	mlbcfAddLouvers(ms, -1, -drumR, (drumBotY+deckY)*0.5, 0, (deckY-drumBotY)*0.56, drumR*0.58, 5)
	mlbcfAddLouvers(ms, 1, drumR, (drumBotY+deckY)*0.5, 0, (deckY-drumBotY)*0.56, drumR*0.58, 5)

	// Front cantilevered holographic/OLED telemetry console (+Z)
	conZ := drumR + radius*0.18
	conY := drumBotY + (deckY-drumBotY)*0.52
	ms.dark.addBox(0, conY-0.035, drumR+radius*0.07, radius*0.62, 0.06, radius*0.18)
	mlbcfAddControlPanel(ms, 0, conY, conZ, radius*0.86, (deckY-drumBotY)*0.54, 0.68, false)

	// Internal zero-G magnetic-levitation rotor drum & cryo-vials
	mlbcfAddRotorAndTubes(ms, rng, 0, 0, bowlBotY, deckY, bowlR, tubes, true)

	// Hinged armored panoramic dome canopy pivoting from rear spine (-Z)
	hingeY := deckY + 0.010
	hingeZ := -drumR * 0.96
	pivot := mlbcfVec3{0, hingeY, hingeZ}
	lidAngle := open * (85.0 * math.Pi / 180.0)

	// Rear armored hinge spine
	ms.metal.addFrustum(
		mlbcfVec3{-drumR * 0.28, hingeY, hingeZ},
		mlbcfVec3{drumR * 0.28, hingeY, hingeZ},
		0.022, 0.022, 12, true, true,
	)

	xform := func(local mlbcfVec3) mlbcfVec3 {
		return mlbcfRotX(local, pivot, lidAngle)
	}
	upDir := mlbcfRotXDir(mlbcfVec3{0, 1, 0}, lidAngle)
	ax := mlbcfVec3{1, 0, 0}
	ay := upDir
	az := mlbcfRotXDir(mlbcfVec3{0, 0, 1}, lidAngle)

	domeH := h - deckY
	domeCenter := xform(mlbcfVec3{0, hingeY, 0})
	// Armored metallic canopy collar ring
	ms.chassis.addAnnulus(
		xform(mlbcfVec3{0, hingeY - 0.008, 0}),
		xform(mlbcfVec3{0, hingeY + domeH*0.16, 0}),
		bowlR*0.92, drumR*0.98, 20, true, true,
	)
	// Translucent panoramic viewport dome
	ms.glass.addDome(domeCenter, upDir, bowlR*0.93, domeH*0.88, 20, 10)

	// Armored overhead scanner arch rib across the dome
	archSegs := 10
	for i := 0; i < archSegs; i++ {
		t0 := float64(i)/float64(archSegs)*math.Pi - math.Pi*0.5
		t1 := float64(i+1)/float64(archSegs)*math.Pi - math.Pi*0.5
		tm := 0.5 * (t0 + t1)
		p0 := xform(mlbcfVec3{0, hingeY + math.Cos(t0)*domeH*0.93, math.Sin(t0) * drumR * 0.95})
		p1 := xform(mlbcfVec3{0, hingeY + math.Cos(t1)*domeH*0.93, math.Sin(t1) * drumR * 0.95})
		ms.chassis.addFrustum(p0, p1, 0.018, 0.018, 8, true, true)
		if i == archSegs/2 {
			// Top optical bio-scanner emitter pod
			podPos := xform(mlbcfVec3{0, hingeY + math.Cos(tm)*domeH*0.96, math.Sin(tm) * drumR * 0.95})
			ms.accent.addOrientedBox(podPos, ax, ay, az, drumR*0.24, 0.028, drumR*0.22)
			ms.ledAmber.addOrientedBox(
				mlbcfAdd(podPos, mlbcfScale(upDir, 0.016)),
				ax, ay, az, drumR*0.14, 0.008, drumR*0.10,
			)
		}
	}
}

func mlbcfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mlbcfMaterialPalette(matPreset string) (chassisCol, accentCol math3d.Vec4, chassisRough, chassisMetal float32) {
	switch matPreset {
	case "steel":
		return math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1},
			math3d.Vec4{X: 0.14, Y: 0.34, Z: 0.62, W: 1},
			0.28, 0.78
	case "biohazard":
		return math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.28, W: 1},
			math3d.Vec4{X: 0.86, Y: 0.58, Z: 0.08, W: 1},
			0.44, 0.35
	case "scifi":
		return math3d.Vec4{X: 0.30, Y: 0.35, Z: 0.42, W: 1},
			math3d.Vec4{X: 0.12, Y: 0.62, Z: 0.74, W: 1},
			0.34, 0.64
	default: // clinical
		return math3d.Vec4{X: 0.89, Y: 0.91, Z: 0.93, W: 1},
			math3d.Vec4{X: 0.10, Y: 0.54, Z: 0.58, W: 1},
			0.36, 0.08
	}
}

func mlbcfBuildScene(opts mlbcfOptions) (*scenemodel.Built, mlbcfReport, error) {
	if !mlbcfValidStyle(opts.Style) {
		return nil, mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: invalid style %q", opts.Style)
	}
	defW, defD, defH := mlbcfDefaultDims(opts.Style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}
	matPreset := mlbcfResolveMaterial(opts.Style, opts.Material)
	if !mlbcfValidMaterial(matPreset) {
		return nil, mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: invalid material %q", matPreset)
	}

	rng := mlbcfNewRNG(opts.Seed)
	var ms mlbcfMeshes

	switch opts.Style {
	case "floor":
		mlbcfBuildFloor(&ms, rng, w, d, h, opts.Open, opts.Tubes)
	case "scifi":
		mlbcfBuildSciFi(&ms, rng, w, d, h, opts.Open, opts.Tubes)
	default:
		mlbcfBuildBenchtop(&ms, rng, w, d, h, opts.Open, opts.Tubes)
	}

	chassisCol, accentCol, chassisRough, chassisMetal := mlbcfMaterialPalette(matPreset)

	// Deterministic sample reagent colors
	samplePalette := []math3d.Vec4{
		{X: 0.78, Y: 0.12, Z: 0.18, W: 1}, // crimson blood/reagent
		{X: 0.12, Y: 0.68, Z: 0.36, W: 1}, // emerald bio-serum
		{X: 0.14, Y: 0.56, Z: 0.84, W: 1}, // cobalt buffer
		{X: 0.88, Y: 0.58, Z: 0.10, W: 1}, // amber culture
		{X: 0.58, Y: 0.22, Z: 0.78, W: 1}, // violet reagent
	}
	baseIdx := rng.intN(len(samplePalette))
	colA := samplePalette[baseIdx%len(samplePalette)]
	colB := samplePalette[(baseIdx+1)%len(samplePalette)]
	colC := samplePalette[(baseIdx+2)%len(samplePalette)]

	var displayEmissive, greenEmissive, amberEmissive math3d.Vec3
	displayCol := math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.22, W: 1}
	if opts.Lit {
		displayCol = math3d.Vec4{X: 0.14, Y: 0.72, Z: 0.88, W: 1}
		displayEmissive = math3d.Vec3{X: 0.22, Y: 1.35, Z: 1.75}
		greenEmissive = math3d.Vec3{X: 0.18, Y: 1.45, Z: 0.42}
		amberEmissive = math3d.Vec3{X: 1.65, Y: 0.82, Z: 0.12}
	}

	type mlbcfMatDef struct {
		sub *mlbcfSubmesh
		mat scenemodel.Material
	}
	matDefs := []mlbcfMatDef{
		{
			sub: &ms.chassis,
			mat: scenemodel.Material{
				Name:      "centrifuge_chassis",
				BaseColor: chassisCol,
				Roughness: chassisRough,
				Metallic:  chassisMetal,
			},
		},
		{
			sub: &ms.accent,
			mat: scenemodel.Material{
				Name:      "centrifuge_accent",
				BaseColor: accentCol,
				Roughness: 0.34,
				Metallic:  0.22,
			},
		},
		{
			sub: &ms.dark,
			mat: scenemodel.Material{
				Name:      "centrifuge_dark",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
				Roughness: 0.62,
				Metallic:  0.25,
			},
		},
		{
			sub: &ms.rubber,
			mat: scenemodel.Material{
				Name:      "centrifuge_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: &ms.metal,
			mat: scenemodel.Material{
				Name:      "centrifuge_metal",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1},
				Roughness: 0.22,
				Metallic:  0.90,
			},
		},
		{
			sub: &ms.glass,
			mat: scenemodel.Material{
				Name:        "centrifuge_glass",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.74, Y: 0.86, Z: 0.92, W: 1},
				Roughness:   0.10,
				Metallic:    0.12,
			},
		},
		{
			sub: &ms.sampleA,
			mat: scenemodel.Material{
				Name:      "centrifuge_sample_a",
				BaseColor: colA,
				Roughness: 0.16,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.sampleB,
			mat: scenemodel.Material{
				Name:      "centrifuge_sample_b",
				BaseColor: colB,
				Roughness: 0.16,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.sampleC,
			mat: scenemodel.Material{
				Name:      "centrifuge_sample_c",
				BaseColor: colC,
				Roughness: 0.16,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.cap,
			mat: scenemodel.Material{
				Name:      "centrifuge_cap",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.44, Z: 0.78, W: 1},
				Roughness: 0.40,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.display,
			mat: scenemodel.Material{
				Name:      "centrifuge_display",
				BaseColor: displayCol,
				Roughness: 0.18,
				Metallic:  0.10,
				Emissive:  displayEmissive,
			},
		},
		{
			sub: &ms.ledGreen,
			mat: scenemodel.Material{
				Name:      "centrifuge_led_green",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.70, Z: 0.28, W: 1},
				Roughness: 0.22,
				Metallic:  0.08,
				Emissive:  greenEmissive,
			},
		},
		{
			sub: &ms.ledAmber,
			mat: scenemodel.Material{
				Name:      "centrifuge_led_amber",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.46, Z: 0.10, W: 1},
				Roughness: 0.22,
				Metallic:  0.08,
				Emissive:  amberEmissive,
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
	node := scene3d.NewNode("lab_centrifuge")
	if err := root.AddChild(node); err != nil {
		return nil, mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lab_centrifuge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lab_centrifuge",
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

	rep := mlbcfReport{
		Style:     opts.Style,
		Material:  matPreset,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Tubes:     opts.Tubes,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlbcfCleanVec3(bMin),
		BoundsMax: mlbcfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlbcfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcentrifuge-*.tmp")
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

func mlbcfWriteGLB(outPath string, opts mlbcfOptions) (mlbcfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlbcfReport{}, errors.New("gen mesh centrifuge: output path is required")
	}

	built, rep, err := mlbcfBuildScene(opts)
	if err != nil {
		return mlbcfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: mkdir: %w", err)
	}
	if err := mlbcfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlbcfReport{}, fmt.Errorf("gen mesh centrifuge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
