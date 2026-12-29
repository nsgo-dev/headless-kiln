package meshfu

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

const (
	mfsbwDefaultStyle    = "industrial"
	mfsbwDefaultMaterial = "auto"
	mfsbwDefaultWidth    = 0.48
	mfsbwDefaultDepth    = 0.22
	mfsbwDefaultHeight   = 0.68
	mfsbwDefaultOpen     = 0.0
	mfsbwDefaultLit      = false
	mfsbwDefaultSeed     = int64(1)
)

var MeshfuseboxwallCommand = &clikit.Command{
	Name:    "meshfuseboxwall",
	Summary: "Generate procedural wall electrical breaker and fuse box GLBs (industrial, residential, rusty)",
	Define:  mfsbwDefine,
}

type mfsbwOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mfsbwReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mfsbwResult struct {
	clikit.Result
	mfsbwReport
}

func mfsbwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		openAmt  float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfsbwDefaultStyle, "fuse box `style`: industrial, residential, or rusty")
	fs.StringVar(&material, "material", mfsbwDefaultMaterial, "enclosure finish `preset`: auto, enamel, steel, olive, or rust")
	fs.Float64Var(&width, "width", mfsbwDefaultWidth, "enclosure `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mfsbwDefaultDepth, "enclosure `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mfsbwDefaultHeight, "enclosure `height` in meters (> 0)")
	fs.Float64Var(&openAmt, "open", mfsbwDefaultOpen, "hinged front access door `opening` fraction (0..1)")
	fs.BoolVar(&lit, "lit", mfsbwDefaultLit, "enable glowing live-power pilot lamp and internal bus indicator")
	fs.Int64Var(&seed, "seed", mfsbwDefaultSeed, "deterministic PRNG `seed` for breaker toggles, fuse slots, and conduit layout")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fuseboxwall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fuseboxwall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "industrial", "residential", "rusty":
		default:
			return clikit.Usagef("-style must be industrial, residential, or rusty, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "enamel", "steel", "olive", "rust":
		default:
			return clikit.Usagef("-material must be auto, enamel, steel, olive, or rust, got %q", material)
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
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openAmt)
		}

		opts := mfsbwOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openAmt,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mfsbwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfsbwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfuseboxwall"},
			mfsbwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mfsbwRNG provides deterministic pseudo-random numbers without global state.
type mfsbwRNG struct {
	state uint64
}

func mfsbwNewRNG(seed int64) *mfsbwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfsbwRNG{state: s}
}

func (r *mfsbwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfsbwRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mfsbwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *mfsbwRNG) boolP(prob float64) bool {
	return r.float01() < prob
}

type mfsbwVec3 struct {
	x, y, z float64
}

func mfsbwAdd(a, b mfsbwVec3) mfsbwVec3           { return mfsbwVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mfsbwSub(a, b mfsbwVec3) mfsbwVec3           { return mfsbwVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mfsbwScale(a mfsbwVec3, s float64) mfsbwVec3 { return mfsbwVec3{a.x * s, a.y * s, a.z * s} }
func mfsbwDot(a, b mfsbwVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mfsbwCross(a, b mfsbwVec3) mfsbwVec3 {
	return mfsbwVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfsbwLen(a mfsbwVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mfsbwNorm(a mfsbwVec3) mfsbwVec3 {
	l := mfsbwLen(a)
	if l < 1e-12 {
		return mfsbwVec3{0, 1, 0}
	}
	return mfsbwVec3{a.x / l, a.y / l, a.z / l}
}

func mfsbwOrthonormalBasis(axis mfsbwVec3) (mfsbwVec3, mfsbwVec3, mfsbwVec3) {
	w := mfsbwNorm(axis)
	ref := mfsbwVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfsbwVec3{1, 0, 0}
	}
	u := mfsbwNorm(mfsbwCross(ref, w))
	v := mfsbwCross(w, u)
	return u, v, w
}

func mfsbwIdentityXform(p mfsbwVec3) mfsbwVec3 { return p }

func mfsbwDoorXform(hingeX, hingeZ, openFrac float64) func(mfsbwVec3) mfsbwVec3 {
	angle := -openFrac * (115.0 * math.Pi / 180.0)
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return func(p mfsbwVec3) mfsbwVec3 {
		dx := p.x - hingeX
		dz := p.z - hingeZ
		return mfsbwVec3{
			x: hingeX + dx*ca + dz*sa,
			y: p.y,
			z: hingeZ - dx*sa + dz*ca,
		}
	}
}

func mfsbwRotateXAround(pivot mfsbwVec3, angle float64) func(mfsbwVec3) mfsbwVec3 {
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return func(p mfsbwVec3) mfsbwVec3 {
		dy := p.y - pivot.y
		dz := p.z - pivot.z
		return mfsbwVec3{
			x: p.x,
			y: pivot.y + dy*ca - dz*sa,
			z: pivot.z + dy*sa + dz*ca,
		}
	}
}

func mfsbwRotateZAround(pivot mfsbwVec3, angle float64) func(mfsbwVec3) mfsbwVec3 {
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return func(p mfsbwVec3) mfsbwVec3 {
		dx := p.x - pivot.x
		dy := p.y - pivot.y
		return mfsbwVec3{
			x: pivot.x + dx*ca - dy*sa,
			y: pivot.y + dx*sa + dy*ca,
			z: p.z,
		}
	}
}

type mfsbwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mfsbwSubmesh) addVertex(p, n mfsbwVec3, u, v float64) uint32 {
	nn := mfsbwNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mfsbwSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mfsbwSubmesh) addQuadFlat(p0, p1, p2, p3 mfsbwVec3, uScale, vScale float64) {
	n := mfsbwCross(mfsbwSub(p1, p0), mfsbwSub(p2, p0))
	if mfsbwLen(n) < 1e-12 {
		n = mfsbwCross(mfsbwSub(p2, p0), mfsbwSub(p3, p0))
		if mfsbwLen(n) < 1e-12 {
			return
		}
	}
	nn := mfsbwNorm(n)
	du := mfsbwLen(mfsbwSub(p1, p0)) * uScale
	dv := mfsbwLen(mfsbwSub(p3, p0)) * vScale
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, du, 0)
	i2 := s.addVertex(p2, nn, du, dv)
	i3 := s.addVertex(p3, nn, 0, dv)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mfsbwSubmesh) addTriFlat(p0, p1, p2 mfsbwVec3, uvScale float64) {
	n := mfsbwCross(mfsbwSub(p1, p0), mfsbwSub(p2, p0))
	if mfsbwLen(n) < 1e-12 {
		return
	}
	nn := mfsbwNorm(n)
	e1 := mfsbwSub(p1, p0)
	e2 := mfsbwSub(p2, p0)
	uAxis := mfsbwNorm(e1)
	vAxis := mfsbwNorm(mfsbwCross(nn, uAxis))
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, mfsbwDot(e1, uAxis)*uvScale, mfsbwDot(e1, vAxis)*uvScale)
	i2 := s.addVertex(p2, nn, mfsbwDot(e2, uAxis)*uvScale, mfsbwDot(e2, vAxis)*uvScale)
	s.addTri(i0, i1, i2)
}

func (s *mfsbwSubmesh) addBoxXform(center, size mfsbwVec3, xform func(mfsbwVec3) mfsbwVec3) {
	if size.x <= 1e-7 || size.y <= 1e-7 || size.z <= 1e-7 {
		return
	}
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	pt := func(dx, dy, dz float64) mfsbwVec3 {
		return xform(mfsbwVec3{center.x + dx, center.y + dy, center.z + dz})
	}
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(+hx, -hy, -hz)
	c110 := pt(+hx, +hy, -hz)
	c010 := pt(-hx, +hy, -hz)
	c001 := pt(-hx, -hy, +hz)
	c101 := pt(+hx, -hy, +hz)
	c111 := pt(+hx, +hy, +hz)
	c011 := pt(-hx, +hy, +hz)

	const uv = 2.0
	s.addQuadFlat(c001, c101, c111, c011, uv, uv) // +Z
	s.addQuadFlat(c100, c000, c010, c110, uv, uv) // -Z
	s.addQuadFlat(c101, c100, c110, c111, uv, uv) // +X
	s.addQuadFlat(c000, c001, c011, c010, uv, uv) // -X
	s.addQuadFlat(c011, c111, c110, c010, uv, uv) // +Y
	s.addQuadFlat(c000, c100, c101, c001, uv, uv) // -Y
}

func (s *mfsbwSubmesh) addBox(center, size mfsbwVec3) {
	s.addBoxXform(center, size, mfsbwIdentityXform)
}

func (s *mfsbwSubmesh) addPrismXform(p0, p1 mfsbwVec3, r0, r1 float64, sides int, capStart, capEnd bool, xform func(mfsbwVec3) mfsbwVec3) {
	if sides < 3 || mfsbwLen(mfsbwSub(p1, p0)) < 1e-7 {
		return
	}
	u, v, _ := mfsbwOrthonormalBasis(mfsbwSub(p1, p0))
	ring0 := make([]mfsbwVec3, sides)
	ring1 := make([]mfsbwVec3, sides)
	for i := 0; i < sides; i++ {
		a := float64(i) * (2.0 * math.Pi / float64(sides))
		dir := mfsbwAdd(mfsbwScale(u, math.Cos(a)), mfsbwScale(v, math.Sin(a)))
		ring0[i] = xform(mfsbwAdd(p0, mfsbwScale(dir, r0)))
		ring1[i] = xform(mfsbwAdd(p1, mfsbwScale(dir, r1)))
	}
	const uv = 3.0
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addQuadFlat(ring0[i], ring0[j], ring1[j], ring1[i], uv, uv)
	}
	if capStart && r0 > 1e-7 {
		c0 := xform(p0)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(c0, ring0[j], ring0[i], uv)
		}
	}
	if capEnd && r1 > 1e-7 {
		c1 := xform(p1)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(c1, ring1[i], ring1[j], uv)
		}
	}
}

func (s *mfsbwSubmesh) addPrism(p0, p1 mfsbwVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	s.addPrismXform(p0, p1, r0, r1, sides, capStart, capEnd, mfsbwIdentityXform)
}

func (s *mfsbwSubmesh) addDomeXform(center mfsbwVec3, radius float64, segU, segV int, axis mfsbwVec3, xform func(mfsbwVec3) mfsbwVec3) {
	if radius <= 1e-7 || segU < 6 || segV < 2 {
		return
	}
	u, v, w := mfsbwOrthonormalBasis(axis)
	rings := make([][]mfsbwVec3, segV+1)
	for iv := 0; iv <= segV; iv++ {
		phi := (float64(iv) / float64(segV)) * (math.Pi * 0.5)
		cp := math.Cos(phi)
		sp := math.Sin(phi)
		ring := make([]mfsbwVec3, segU)
		for iu := 0; iu < segU; iu++ {
			th := (float64(iu) / float64(segU)) * (2.0 * math.Pi)
			radial := mfsbwAdd(mfsbwScale(u, math.Cos(th)*cp), mfsbwScale(v, math.Sin(th)*cp))
			pt := mfsbwAdd(center, mfsbwScale(mfsbwAdd(radial, mfsbwScale(w, sp)), radius))
			ring[iu] = xform(pt)
		}
		rings[iv] = ring
	}
	for iv := 0; iv < segV; iv++ {
		for iu := 0; iu < segU; iu++ {
			jn := (iu + 1) % segU
			if iv == segV-1 {
				s.addTriFlat(rings[iv][iu], rings[iv][jn], rings[iv+1][iu], 4.0)
			} else {
				s.addQuadFlat(rings[iv][iu], rings[iv][jn], rings[iv+1][jn], rings[iv+1][iu], 4.0, 4.0)
			}
		}
	}
}

func (s *mfsbwSubmesh) addTriPrismXform(v0, v1, v2, extrudeDir mfsbwVec3, thickness float64, xform func(mfsbwVec3) mfsbwVec3) {
	if thickness <= 1e-7 {
		return
	}
	dir := mfsbwNorm(extrudeDir)
	off := mfsbwScale(dir, thickness)
	b0, b1, b2 := xform(v0), xform(v1), xform(v2)
	f0, f1, f2 := xform(mfsbwAdd(v0, off)), xform(mfsbwAdd(v1, off)), xform(mfsbwAdd(v2, off))
	// Ensure front face normal aligns with extrudeDir.
	if mfsbwDot(mfsbwCross(mfsbwSub(f1, f0), mfsbwSub(f2, f0)), mfsbwSub(f0, b0)) < 0 {
		b1, b2 = b2, b1
		f1, f2 = f2, f1
	}
	const uv = 4.0
	s.addTriFlat(f0, f1, f2, uv)
	s.addTriFlat(b0, b2, b1, uv)
	s.addQuadFlat(b0, b1, f1, f0, uv, uv)
	s.addQuadFlat(b1, b2, f2, f1, uv, uv)
	s.addQuadFlat(b2, b0, f0, f2, uv, uv)
}

func (s *mfsbwSubmesh) addTube(pts []mfsbwVec3, radius float64, sides int) {
	if len(pts) < 2 || sides < 4 || radius <= 1e-7 {
		return
	}
	rings := make([][]mfsbwVec3, len(pts))
	for i, p := range pts {
		var tangent mfsbwVec3
		switch {
		case i == 0:
			tangent = mfsbwSub(pts[1], pts[0])
		case i == len(pts)-1:
			tangent = mfsbwSub(pts[i], pts[i-1])
		default:
			t0 := mfsbwNorm(mfsbwSub(pts[i], pts[i-1]))
			t1 := mfsbwNorm(mfsbwSub(pts[i+1], pts[i]))
			tangent = mfsbwAdd(t0, t1)
			if mfsbwLen(tangent) < 1e-6 {
				tangent = t1
			}
		}
		u, v, _ := mfsbwOrthonormalBasis(tangent)
		ring := make([]mfsbwVec3, sides)
		for k := 0; k < sides; k++ {
			a := float64(k) * (2.0 * math.Pi / float64(sides))
			dir := mfsbwAdd(mfsbwScale(u, math.Cos(a)), mfsbwScale(v, math.Sin(a)))
			ring[k] = mfsbwAdd(p, mfsbwScale(dir, radius))
		}
		rings[i] = ring
	}
	for i := 0; i < len(pts)-1; i++ {
		for k := 0; k < sides; k++ {
			kn := (k + 1) % sides
			s.addQuadFlat(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k], 4.0, 4.0)
		}
	}
	// End caps
	for k := 0; k < sides; k++ {
		kn := (k + 1) % sides
		s.addTriFlat(pts[0], rings[0][kn], rings[0][k], 4.0)
		last := len(pts) - 1
		s.addTriFlat(pts[last], rings[last][k], rings[last][kn], 4.0)
	}
}

type mfsbwMeshSet struct {
	enclosure      mfsbwSubmesh
	enclosureTrim  mfsbwSubmesh
	conduit        mfsbwSubmesh
	steelDark      mfsbwSubmesh
	copper         mfsbwSubmesh
	brass          mfsbwSubmesh
	ceramic        mfsbwSubmesh
	breakerBody    mfsbwSubmesh
	handleRed      mfsbwSubmesh
	hazardYellow   mfsbwSubmesh
	hazardBlack    mfsbwSubmesh
	wireInsulation mfsbwSubmesh
	labelCard      mfsbwSubmesh
	pilotLamp      mfsbwSubmesh
}

func mfsbwResolveMaterialPreset(style, matPreset string) string {
	if matPreset != "auto" {
		return matPreset
	}
	switch style {
	case "residential":
		return "steel"
	case "rusty":
		return "rust"
	default:
		return "enamel"
	}
}

func mfsbwBuildEnclosure(ms *mfsbwMeshSet, opts mfsbwOptions, rng *mfsbwRNG, baseY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	wallT := math.Min(math.Min(W, D)*0.075, 0.018)
	if wallT < 0.006 {
		wallT = 0.006
	}
	if opts.Style == "residential" {
		wallT *= 0.72
	}

	cy := baseY + H*0.5

	// Back wall resting against z = 0.
	ms.enclosure.addBox(mfsbwVec3{0, cy, wallT * 0.5}, mfsbwVec3{W, H, wallT})
	// Left & right side walls.
	ms.enclosure.addBox(mfsbwVec3{-W*0.5 + wallT*0.5, cy, D * 0.5}, mfsbwVec3{wallT, H, D})
	ms.enclosure.addBox(mfsbwVec3{+W*0.5 - wallT*0.5, cy, D * 0.5}, mfsbwVec3{wallT, H, D})
	// Top & bottom walls.
	ms.enclosure.addBox(mfsbwVec3{0, baseY + H - wallT*0.5, D * 0.5}, mfsbwVec3{W - 2*wallT, wallT, D})
	ms.enclosure.addBox(mfsbwVec3{0, baseY + wallT*0.5, D * 0.5}, mfsbwVec3{W - 2*wallT, wallT, D})

	// Front perimeter flange lip and inner rubber weatherseal rim.
	lipW := wallT * 1.35
	lipD := wallT * 0.45
	ms.enclosureTrim.addBox(mfsbwVec3{0, baseY + H - lipW*0.5, D - lipD*0.5}, mfsbwVec3{W, lipW, lipD})
	ms.enclosureTrim.addBox(mfsbwVec3{0, baseY + lipW*0.5, D - lipD*0.5}, mfsbwVec3{W, lipW, lipD})
	ms.enclosureTrim.addBox(mfsbwVec3{-W*0.5 + lipW*0.5, cy, D - lipD*0.5}, mfsbwVec3{lipW, H - 2*lipW, lipD})
	ms.enclosureTrim.addBox(mfsbwVec3{+W*0.5 - lipW*0.5, cy, D - lipD*0.5}, mfsbwVec3{lipW, H - 2*lipW, lipD})

	// Wall mounting brackets (4 corner lugs at z = 0) with hex bolts.
	lugW := math.Max(W*0.14, 0.04)
	lugH := math.Max(H*0.06, 0.03)
	lugT := math.Min(wallT*0.8, 0.012)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			lx := sx * (W*0.5 - lugW*0.65)
			ly := cy + sy*(H*0.5+lugH*0.35)
			if opts.Style == "residential" {
				// Compact flush rear tabs.
				ly = cy + sy*(H*0.5+lugH*0.2)
			}
			ms.enclosureTrim.addBox(mfsbwVec3{lx, ly, lugT * 0.5}, mfsbwVec3{lugW, lugH, lugT})
			// Hex mounting bolt head.
			boltR := math.Min(lugW, lugH) * 0.22
			ms.steelDark.addPrism(
				mfsbwVec3{lx, ly, lugT},
				mfsbwVec3{lx, ly, lugT + boltR*1.1},
				boltR, boltR, 6, false, true,
			)
		}
	}

	// Style-specific exterior enclosure details.
	switch opts.Style {
	case "industrial":
		// Sloped drip hood over top front edge.
		hoodH := wallT * 1.4
		hoodD := D * 0.22
		ms.enclosureTrim.addBox(mfsbwVec3{0, baseY + H + hoodH*0.35, D - hoodD*0.35}, mfsbwVec3{W + wallT*1.2, hoodH, hoodD})

		// Left-side louvered ventilation slats (5 angled slots).
		louverCount := 5
		louverZ := D * 0.55
		louverW := D * 0.45
		louverH := H * 0.022
		for i := 0; i < louverCount; i++ {
			ly := baseY + H*0.24 + float64(i)*(H*0.055)
			xf := mfsbwRotateZAround(mfsbwVec3{-W * 0.5, ly, louverZ}, 0.38)
			ms.steelDark.addBoxXform(
				mfsbwVec3{-W*0.5 - wallT*0.35, ly, louverZ},
				mfsbwVec3{wallT * 0.85, louverH, louverW},
				xf,
			)
		}

		// External copper grounding lug on lower-left side wall.
		gY := baseY + H*0.12
		ms.copper.addBox(mfsbwVec3{-W*0.5 - wallT*0.55, gY, D * 0.28}, mfsbwVec3{wallT * 1.1, H * 0.04, D * 0.14})
		ms.brass.addPrism(
			mfsbwVec3{-W*0.5 - wallT*1.1, gY, D * 0.28},
			mfsbwVec3{-W*0.5 - wallT*1.55, gY, D * 0.28},
			wallT*0.42, wallT*0.42, 6, false, true,
		)

	case "residential":
		// Clean recessed side knockout discs on left wall.
		for i := 0; i < 3; i++ {
			ky := baseY + H*(0.28+float64(i)*0.22)
			kr := math.Min(D, H) * 0.08
			ms.enclosureTrim.addPrism(
				mfsbwVec3{-W * 0.5, ky, D * 0.5},
				mfsbwVec3{-W*0.5 - 0.003, ky, D * 0.5},
				kr, kr, 12, false, true,
			)
		}

	case "rusty":
		// Bolted field repair patch plate on left wall with slight deterministic tilt.
		patchY := baseY + H*rng.rangeF(0.35, 0.58)
		patchZ := D * 0.52
		patchH := H * 0.26
		patchD := D * 0.55
		patchTilt := rng.rangeF(-0.08, 0.08)
		patchXF := mfsbwRotateXAround(mfsbwVec3{-W * 0.5, patchY, patchZ}, patchTilt)
		ms.enclosureTrim.addBoxXform(
			mfsbwVec3{-W*0.5 - wallT*0.32, patchY, patchZ},
			mfsbwVec3{wallT * 0.65, patchH, patchD},
			patchXF,
		)
		// 4 corner rivets on the repair patch.
		for _, dy := range []float64{-patchH * 0.36, patchH * 0.36} {
			for _, dz := range []float64{-patchD * 0.36, patchD * 0.36} {
				p0 := mfsbwVec3{-W*0.5 - wallT*0.64, patchY + dy, patchZ + dz}
				p1 := mfsbwVec3{-W*0.5 - wallT*0.95, patchY + dy, patchZ + dz}
				ms.steelDark.addPrismXform(p0, p1, wallT*0.28, wallT*0.24, 6, false, true, patchXF)
			}
		}
		// Corroded external drip lip at top.
		ms.enclosureTrim.addBox(mfsbwVec3{0, baseY + H + wallT*0.4, D * 0.72}, mfsbwVec3{W * 1.02, wallT * 0.9, D * 0.45})
	}
}

func mfsbwBuildInterior(ms *mfsbwMeshSet, opts mfsbwOptions, rng *mfsbwRNG, baseY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	wallT := math.Min(math.Min(W, D)*0.075, 0.018)
	if wallT < 0.006 {
		wallT = 0.006
	}
	if opts.Style == "residential" {
		wallT *= 0.72
	}

	innerW := W - 2*wallT
	innerH := H - 2*wallT
	backZ := wallT + D*0.08
	cy := baseY + H*0.5

	// Inner mounting backpan plate on 4 standoffs.
	panW := innerW * 0.90
	panH := innerH * 0.88
	panT := math.Max(wallT*0.5, 0.004)
	ms.enclosureTrim.addBox(mfsbwVec3{0, cy, backZ}, mfsbwVec3{panW, panH, panT})
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			px := sx * panW * 0.42
			py := cy + sy*panH*0.42
			ms.brass.addPrism(mfsbwVec3{px, py, wallT}, mfsbwVec3{px, py, backZ}, wallT*0.35, wallT*0.35, 6, false, false)
		}
	}

	mountZ := backZ + panT*0.5

	// Copper vertical busbars (3-phase for industrial/rusty, dual + neutral for residential).
	busH := panH * 0.76
	busT := math.Max(D*0.032, 0.005)
	busW := math.Max(W*0.036, 0.012)
	var busXs []float64
	if opts.Style == "residential" {
		busXs = []float64{-panW * 0.055, +panW * 0.055}
	} else {
		busXs = []float64{-panW * 0.14, 0, +panW * 0.14}
	}
	busZ := mountZ + D*0.11
	for _, bx := range busXs {
		ms.copper.addBox(mfsbwVec3{bx, cy + panH*0.02, busZ}, mfsbwVec3{busW, busH, busT})
		// Ceramic standoff insulators at top and bottom of each busbar.
		for _, sy := range []float64{-0.32, 0.32} {
			iy := cy + panH*sy
			ms.ceramic.addPrism(
				mfsbwVec3{bx, iy, mountZ},
				mfsbwVec3{bx, iy, busZ - busT*0.5},
				busW*0.62, busW*0.52, 8, false, true,
			)
		}
	}

	// Internal live-bus status indicator LED (tiny glowing bead inside upper right).
	ledR := math.Min(W, H) * 0.018
	ms.steelDark.addPrism(
		mfsbwVec3{panW * 0.38, baseY + H*0.85, mountZ},
		mfsbwVec3{panW * 0.38, baseY + H*0.85, mountZ + D*0.09},
		ledR*1.35, ledR*1.25, 10, false, true,
	)
	ms.pilotLamp.addDomeXform(
		mfsbwVec3{panW * 0.38, baseY + H*0.85, mountZ + D*0.09},
		ledR, 10, 4, mfsbwVec3{0, 0, 1}, mfsbwIdentityXform,
	)

	switch opts.Style {
	case "industrial":
		// Upper bay: 3-phase knife-switch disconnect assembly.
		knifeY := baseY + H*0.68
		bladeH := panH * 0.22
		bladeZ := busZ + D*0.14
		bladeTilt := 0.08
		if !opts.Lit {
			bladeTilt = 0.42 // partially thrown open when unlit
		}
		bladeXF := mfsbwRotateXAround(mfsbwVec3{0, knifeY - bladeH*0.45, bladeZ}, bladeTilt)
		for _, bx := range busXs {
			// Upper & lower jaw clips.
			ms.brass.addBox(mfsbwVec3{bx, knifeY + bladeH*0.45, busZ + D*0.06}, mfsbwVec3{busW * 1.4, bladeH * 0.18, D * 0.14})
			ms.brass.addBox(mfsbwVec3{bx, knifeY - bladeH*0.45, busZ + D*0.06}, mfsbwVec3{busW * 1.4, bladeH * 0.18, D * 0.14})
			// Copper knife blade.
			ms.copper.addBoxXform(mfsbwVec3{bx, knifeY, bladeZ}, mfsbwVec3{busW * 0.55, bladeH, D * 0.10}, bladeXF)
		}
		// Insulated phenolic actuator crossbar tying all 3 knife blades together.
		ms.breakerBody.addBoxXform(
			mfsbwVec3{0, knifeY + bladeH*0.06, bladeZ + D*0.055},
			mfsbwVec3{panW * 0.54, panH * 0.045, D * 0.075},
			bladeXF,
		)

		// Lower bay: Dual columns of heavy ceramic cartridge fuses (2 columns x 3 rows).
		mfsbwBuildFuseColumns(ms, opts, rng, baseY, panW, panH, D, mountZ, 3, false)

	case "residential":
		// Top center main service breaker (double-pole).
		mainY := baseY + H*0.76
		mainW := panW * 0.34
		mainH := panH * 0.12
		mainD := D * 0.28
		ms.breakerBody.addBox(mfsbwVec3{0, mainY, mountZ + mainD*0.5}, mfsbwVec3{mainW, mainH, mainD})
		// Red main breaker throw toggle.
		mainTilt := -0.35
		if !opts.Lit {
			mainTilt = 0.35
		}
		mainXF := mfsbwRotateXAround(mfsbwVec3{0, mainY, mountZ + mainD}, mainTilt)
		ms.handleRed.addBoxXform(
			mfsbwVec3{0, mainY, mountZ + mainD + D*0.07},
			mfsbwVec3{mainW * 0.58, mainH * 0.34, D * 0.15},
			mainXF,
		)

		// Dual columns of molded-case circuit breaker toggles (2 columns x 6 rows).
		rows := 6
		colOffset := panW * 0.24
		bW := panW * 0.34
		bH := (panH * 0.56) / float64(rows) * 0.84
		bD := D * 0.26
		startY := baseY + H*0.62
		stepY := (panH * 0.56) / float64(rows)

		// DIN rails behind columns.
		for _, sx := range []float64{-1, 1} {
			ms.steelDark.addBox(mfsbwVec3{sx * colOffset, baseY + H*0.40, mountZ + D*0.02}, mfsbwVec3{bW * 0.6, panH * 0.62, D * 0.03})
		}

		for r := 0; r < rows; r++ {
			ry := startY - float64(r)*stepY
			for ci, sx := range []float64{-1, 1} {
				bx := sx * colOffset
				// Breaker molded body.
				ms.breakerBody.addBox(mfsbwVec3{bx, ry, mountZ + bD*0.5}, mfsbwVec3{bW, bH, bD})
				// Small amp/trip flag bar.
				ms.hazardYellow.addBox(mfsbwVec3{bx + sx*bW*0.30, ry, mountZ + bD + 0.002}, mfsbwVec3{bW * 0.16, bH * 0.45, 0.004})
				// Toggle switch lever (deterministically ON toward center or OFF outward).
				isOn := rng.boolP(0.75)
				if r == 0 && ci == 0 {
					isOn = true
				}
				tilt := sx * 0.45
				if isOn {
					tilt = -sx * 0.45
				}
				piv := mfsbwVec3{bx - sx*bW*0.10, ry, mountZ + bD}
				// Rotate toggle around Y axis? Actually residential toggles flip horizontally (left/right around Y).
				ca := math.Cos(tilt)
				sa := math.Sin(tilt)
				togXF := func(p mfsbwVec3) mfsbwVec3 {
					dx := p.x - piv.x
					dz := p.z - piv.z
					return mfsbwVec3{
						x: piv.x + dx*ca + dz*sa,
						y: p.y,
						z: piv.z - dx*sa + dz*ca,
					}
				}
				ms.steelDark.addBoxXform(
					mfsbwVec3{piv.x, ry, piv.z + D*0.065},
					mfsbwVec3{bW * 0.14, bH * 0.56, D * 0.13},
					togXF,
				)
			}
		}

		// Side neutral & ground copper busbars with brass terminal screws.
		for _, sx := range []float64{-1, 1} {
			nx := sx * panW * 0.44
			ms.copper.addBox(mfsbwVec3{nx, baseY + H*0.42, mountZ + D*0.07}, mfsbwVec3{busW * 0.75, panH * 0.54, busT})
			for k := 0; k < 5; k++ {
				sy := baseY + H*(0.22+float64(k)*0.10)
				ms.brass.addPrism(
					mfsbwVec3{nx, sy, mountZ + D*0.07 + busT*0.5},
					mfsbwVec3{nx, sy, mountZ + D*0.07 + busT*1.6},
					busW*0.32, busW*0.32, 6, false, true,
				)
			}
		}

	case "rusty":
		// Dual columns of heavy ceramic cartridge fuses (2 columns x 4 rows), with deterministic missing/askew slots.
		mfsbwBuildFuseColumns(ms, opts, rng, baseY, panW, panH, D, mountZ, 4, true)

		// Loose dangling insulated wire loop inside the rusty box.
		wirePts := []mfsbwVec3{
			{-panW * 0.28, baseY + H*0.34, mountZ + D*0.14},
			{-panW * 0.12, baseY + H*0.24, mountZ + D*0.34},
			{+panW * 0.08, baseY + H*0.18, mountZ + D*0.38},
			{+panW * 0.24, baseY + H*0.26, mountZ + D*0.16},
		}
		ms.wireInsulation.addTube(wirePts, math.Min(W, D)*0.022, 8)
	}

	// Bottom terminal block & curved insulated feeder wires rising from bottom conduits.
	termY := baseY + H*0.13
	ms.breakerBody.addBox(mfsbwVec3{0, termY, mountZ + D*0.09}, mfsbwVec3{panW * 0.68, panH * 0.065, D * 0.14})
	for i := -2; i <= 2; i++ {
		tx := float64(i) * (panW * 0.12)
		ms.brass.addPrism(
			mfsbwVec3{tx, termY, mountZ + D*0.16},
			mfsbwVec3{tx, termY, mountZ + D*0.20},
			math.Min(W, H)*0.015, math.Min(W, H)*0.015, 6, false, true,
		)
	}
	// Curved feeder cables from bottom wall into terminal block and busbars.
	wireR := math.Min(W, D) * 0.024
	for i, bx := range busXs {
		offset := float64(i-1) * 0.01
		pts := []mfsbwVec3{
			{bx * 1.15, baseY + wallT, mountZ + D*0.12},
			{bx*1.05 + offset, baseY + H*0.08, mountZ + D*0.22},
			{bx, termY, mountZ + D*0.14},
			{bx, baseY + H*0.24, busZ},
		}
		ms.wireInsulation.addTube(pts, wireR, 8)
	}
}

func mfsbwBuildFuseColumns(ms *mfsbwMeshSet, opts mfsbwOptions, rng *mfsbwRNG, baseY, panW, panH, D, mountZ float64, rows int, allowMissing bool) {
	colOffset := panW * 0.26
	fuseH := (panH * 0.44) / float64(rows) * 0.78
	if allowMissing {
		fuseH = (panH * 0.64) / float64(rows) * 0.74
	}
	fuseR := math.Min(panW*0.075, D*0.11)
	startY := baseY + mfsbwHeightOrDefault(opts.Height, 0.50)*0.48
	stepY := (panH * 0.44) / float64(rows)
	if allowMissing {
		startY = baseY + opts.Height*0.74
		stepY = (panH * 0.64) / float64(rows)
	}
	fuseZ := mountZ + D*0.22

	// Horizontal phenolic fuse carrier bars.
	for r := 0; r < rows; r++ {
		ry := startY - float64(r)*stepY
		ms.breakerBody.addBox(mfsbwVec3{0, ry, mountZ + D*0.07}, mfsbwVec3{panW * 0.78, fuseH * 0.68, D * 0.11})
		for _, sx := range []float64{-1, 1} {
			fx := sx * colOffset
			// Upper & lower brass spring fuse clips.
			ms.brass.addBox(mfsbwVec3{fx, ry + fuseH*0.36, mountZ + D*0.17}, mfsbwVec3{fuseR * 2.1, fuseH * 0.18, D * 0.14})
			ms.brass.addBox(mfsbwVec3{fx, ry - fuseH*0.36, mountZ + D*0.17}, mfsbwVec3{fuseR * 2.1, fuseH * 0.18, D * 0.14})

			// In rusty style, deterministically omit 1-2 fuses to expose empty clips.
			if allowMissing && r > 0 && rng.boolP(0.28) {
				continue
			}

			xf := mfsbwIdentityXform
			if allowMissing && rng.boolP(0.30) {
				xf = mfsbwRotateZAround(mfsbwVec3{fx, ry, fuseZ}, rng.rangeF(-0.14, 0.14))
			}

			// Ceramic cartridge fuse body.
			ms.ceramic.addPrismXform(
				mfsbwVec3{fx, ry - fuseH*0.28, fuseZ},
				mfsbwVec3{fx, ry + fuseH*0.28, fuseZ},
				fuseR, fuseR, 12, true, true, xf,
			)
			// Top & bottom brass end ferrules.
			ms.brass.addPrismXform(
				mfsbwVec3{fx, ry + fuseH*0.26, fuseZ},
				mfsbwVec3{fx, ry + fuseH*0.44, fuseZ},
				fuseR*1.08, fuseR*1.08, 12, true, true, xf,
			)
			ms.brass.addPrismXform(
				mfsbwVec3{fx, ry - fuseH*0.44, fuseZ},
				mfsbwVec3{fx, ry - fuseH*0.26, fuseZ},
				fuseR*1.08, fuseR*1.08, 12, true, true, xf,
			)
		}
	}
}

func mfsbwHeightOrDefault(h, def float64) float64 {
	if h > 0 {
		return h
	}
	return def
}

func mfsbwBuildDoor(ms *mfsbwMeshSet, opts mfsbwOptions, baseY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	doorT := math.Min(math.Min(W, D)*0.085, 0.020)
	if doorT < 0.007 {
		doorT = 0.007
	}
	if opts.Style == "residential" {
		doorT *= 0.72
	}

	hingeX := -W * 0.5
	hingeZ := D
	doorXF := mfsbwDoorXform(hingeX, hingeZ, opts.Open)
	cy := baseY + H*0.5

	// Main door panel (flush with box width & height, thickness doorT forward of z = D).
	ms.enclosure.addBoxXform(
		mfsbwVec3{0, cy, D + doorT*0.5},
		mfsbwVec3{W, H, doorT},
		doorXF,
	)

	// Stamped/beveled outer door emboss frame on the front face.
	embossW := W * 0.86
	embossH := H * 0.86
	embossT := doorT * 0.35
	ms.enclosureTrim.addBoxXform(
		mfsbwVec3{0, cy, D + doorT + embossT*0.5},
		mfsbwVec3{embossW, embossH, embossT},
		doorXF,
	)
	// Slightly recessed inner panel over the emboss for a crisp stepped bevel look.
	ms.enclosure.addBoxXform(
		mfsbwVec3{0, cy, D + doorT + embossT + doorT*0.18},
		mfsbwVec3{embossW * 0.90, embossH * 0.92, doorT * 0.36},
		doorXF,
	)

	frontFaceZ := D + doorT + embossT + doorT*0.36

	// Inner rubber weatherseal gasket around inside face of door.
	gaskT := doorT * 0.25
	gaskW := math.Max(W*0.03, 0.010)
	ms.hazardBlack.addBoxXform(mfsbwVec3{0, baseY + H*0.95, D - gaskT*0.5}, mfsbwVec3{W * 0.92, gaskW, gaskT}, doorXF)
	ms.hazardBlack.addBoxXform(mfsbwVec3{0, baseY + H*0.05, D - gaskT*0.5}, mfsbwVec3{W * 0.92, gaskW, gaskT}, doorXF)
	ms.hazardBlack.addBoxXform(mfsbwVec3{-W * 0.45, cy, D - gaskT*0.5}, mfsbwVec3{gaskW, H * 0.88, gaskT}, doorXF)
	ms.hazardBlack.addBoxXform(mfsbwVec3{+W * 0.45, cy, D - gaskT*0.5}, mfsbwVec3{gaskW, H * 0.88, gaskT}, doorXF)

	// Interior circuit directory / wiring schematic card mounted on inside face of door.
	ms.labelCard.addBoxXform(
		mfsbwVec3{0, cy, D - gaskT*0.6},
		mfsbwVec3{W * 0.56, H * 0.50, 0.003},
		doorXF,
	)

	// External barrel hinges along left edge (2 for residential, 3 for industrial/rusty).
	hingeCount := 3
	if opts.Style == "residential" {
		hingeCount = 2
	}
	hingeR := math.Max(doorT*0.48, 0.007)
	hingeLen := H * 0.085
	for i := 0; i < hingeCount; i++ {
		t := 0.16 + float64(i)*(0.68/float64(hingeCount-1))
		hy := baseY + H*t
		ms.steelDark.addPrism(
			mfsbwVec3{hingeX - hingeR*0.4, hy - hingeLen*0.5, hingeZ + hingeR*0.2},
			mfsbwVec3{hingeX - hingeR*0.4, hy + hingeLen*0.5, hingeZ + hingeR*0.2},
			hingeR, hingeR, 10, true, true,
		)
	}

	// Front right quarter-turn latch / padlock hasp assembly.
	latchX := W * 0.38
	latchY := cy
	latchR := math.Min(W, H) * 0.042
	ms.steelDark.addPrismXform(
		mfsbwVec3{latchX, latchY, frontFaceZ},
		mfsbwVec3{latchX, latchY, frontFaceZ + doorT*0.95},
		latchR, latchR*0.88, 12, false, true, doorXF,
	)
	// Latch T-handle bar.
	ms.steelDark.addBoxXform(
		mfsbwVec3{latchX, latchY, frontFaceZ + doorT*1.25},
		mfsbwVec3{latchR * 0.55, latchR * 2.4, doorT * 0.55},
		doorXF,
	)

	// High-Voltage Warning Badge (yellow triangle with black border & raised lightning bolt).
	badgeCX := -W * 0.04
	badgeCY := baseY + H*0.56
	badgeSize := math.Min(W*0.36, H*0.25)
	badgeZ := frontFaceZ + 0.001

	// Black outer border triangle.
	outerR := badgeSize * 0.58
	bV0 := mfsbwVec3{badgeCX, badgeCY + outerR, badgeZ}
	bV1 := mfsbwVec3{badgeCX - outerR*0.866, badgeCY - outerR*0.5, badgeZ}
	bV2 := mfsbwVec3{badgeCX + outerR*0.866, badgeCY - outerR*0.5, badgeZ}
	ms.hazardBlack.addTriPrismXform(bV0, bV1, bV2, mfsbwVec3{0, 0, 1}, 0.004, doorXF)

	// Yellow inner warning triangle.
	innerR := outerR * 0.84
	yV0 := mfsbwVec3{badgeCX, badgeCY + innerR, badgeZ + 0.004}
	yV1 := mfsbwVec3{badgeCX - innerR*0.866, badgeCY - innerR*0.5, badgeZ + 0.004}
	yV2 := mfsbwVec3{badgeCX + innerR*0.866, badgeCY - innerR*0.5, badgeZ + 0.004}
	ms.hazardYellow.addTriPrismXform(yV0, yV1, yV2, mfsbwVec3{0, 0, 1}, 0.003, doorXF)

	// Raised black lightning bolt icon (2 angled segments) on the yellow triangle.
	boltZ := badgeZ + 0.007
	boltW := innerR * 0.16
	boltH := innerR * 0.48
	xfTop := func(p mfsbwVec3) mfsbwVec3 {
		return doorXF(mfsbwRotateZAround(mfsbwVec3{badgeCX, badgeCY + innerR*0.18, boltZ}, -0.35)(p))
	}
	xfBot := func(p mfsbwVec3) mfsbwVec3 {
		return doorXF(mfsbwRotateZAround(mfsbwVec3{badgeCX + innerR*0.04, badgeCY - innerR*0.12, boltZ}, -0.35)(p))
	}
	ms.hazardBlack.addBoxXform(
		mfsbwVec3{badgeCX - innerR*0.03, badgeCY + innerR*0.18, boltZ + 0.002},
		mfsbwVec3{boltW, boltH, 0.004},
		xfTop,
	)
	ms.hazardBlack.addBoxXform(
		mfsbwVec3{badgeCX + innerR*0.05, badgeCY - innerR*0.12, boltZ + 0.002},
		mfsbwVec3{boltW * 0.85, boltH * 0.95, 0.004},
		xfBot,
	)

	// Live-Power Pilot Lamp on upper-right of front door (bezel + glowing glass dome).
	lampX := W * 0.28
	lampY := baseY + H*0.80
	lampR := math.Min(W, H) * 0.052
	if opts.Style == "residential" {
		lampR *= 0.78
	}
	bezelH := doorT * 0.85
	ms.steelDark.addPrismXform(
		mfsbwVec3{lampX, lampY, frontFaceZ},
		mfsbwVec3{lampX, lampY, frontFaceZ + bezelH},
		lampR*1.28, lampR*1.12, 14, false, true, doorXF,
	)
	ms.pilotLamp.addDomeXform(
		mfsbwVec3{lampX, lampY, frontFaceZ + bezelH},
		lampR*0.92, 14, 6, mfsbwVec3{0, 0, 1}, doorXF,
	)

	// Small metal nameplate below warning badge.
	ms.enclosureTrim.addBoxXform(
		mfsbwVec3{badgeCX, baseY + H*0.26, frontFaceZ + 0.0025},
		mfsbwVec3{W * 0.34, H * 0.065, 0.005},
		doorXF,
	)
}

func mfsbwBuildSideLever(ms *mfsbwMeshSet, opts mfsbwOptions, rng *mfsbwRNG, baseY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hubX := W * 0.5
	hubY := baseY + H*0.64
	hubZ := D * 0.56

	scale := 1.0
	if opts.Style == "residential" {
		scale = 0.68
	}

	// Escutcheon mounting plate & lockout bracket on right side wall.
	plateW := D * 0.38 * scale
	plateH := H * 0.24 * scale
	plateT := math.Max(W*0.025, 0.010)
	ms.steelDark.addBox(mfsbwVec3{hubX + plateT*0.5, hubY, hubZ}, mfsbwVec3{plateT, plateH, plateW})

	// Shaft boss / hub collar.
	shaftR := math.Min(W, D) * 0.075 * scale
	shaftLen := W * 0.095 * scale
	ms.steelDark.addPrism(
		mfsbwVec3{hubX + plateT, hubY, hubZ},
		mfsbwVec3{hubX + plateT + shaftLen, hubY, hubZ},
		shaftR*1.15, shaftR, 12, false, true,
	)

	// Throw-lever crank arm angle: UP (+32 deg) when lit/ON, DOWN (-38 deg) when unlit/OFF.
	armAngle := -0.66
	if opts.Lit {
		armAngle = 0.56
	}
	if opts.Style == "rusty" {
		armAngle += rng.rangeF(-0.18, 0.18)
	}
	armLen := H * 0.24 * scale
	armW := shaftR * 0.85
	armD := shaftR * 1.15
	armPivot := mfsbwVec3{hubX + plateT + shaftLen*0.85, hubY, hubZ}
	armXF := mfsbwRotateXAround(armPivot, armAngle)

	// Steel crank arm extending forward/upward from pivot.
	ms.steelDark.addBoxXform(
		mfsbwVec3{armPivot.x + armW*0.45, armPivot.y, armPivot.z + armLen*0.5},
		mfsbwVec3{armW, armD, armLen},
		armXF,
	)

	// Safety-red insulated cylindrical throw-lever grip perpendicular to the crank arm.
	gripR := shaftR * 0.92
	gripLen := W * 0.17 * scale
	gripStart := mfsbwVec3{armPivot.x + armW*0.35, armPivot.y, armPivot.z + armLen*0.92}
	gripEnd := mfsbwVec3{armPivot.x + armW*0.35 + gripLen, armPivot.y, armPivot.z + armLen*0.92}
	ms.handleRed.addPrismXform(gripStart, gripEnd, gripR*0.92, gripR*1.08, 14, true, true, armXF)

	// Grip end flange collar for crisp silhouette.
	ms.handleRed.addPrismXform(
		mfsbwVec3{gripEnd.x - gripLen*0.14, gripEnd.y, gripEnd.z},
		mfsbwVec3{gripEnd.x + gripLen*0.04, gripEnd.y, gripEnd.z},
		gripR*1.25, gripR*1.15, 14, true, true, armXF,
	)
}

func mfsbwBuildConduits(ms *mfsbwMeshSet, opts mfsbwOptions, rng *mfsbwRNG, baseY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	pipeZ := D * 0.34
	topPipeLen := H * 0.34

	var topXs, botXs []float64
	switch opts.Style {
	case "industrial":
		topXs = []float64{-W * 0.28, 0, +W * 0.28}
		botXs = []float64{-W * 0.24, +W * 0.24}
	case "residential":
		topXs = []float64{-W * 0.22, +W * 0.22}
		botXs = []float64{0}
	case "rusty":
		topXs = []float64{-W * 0.30, +W * 0.06, +W * 0.30}
		botXs = []float64{-W * 0.26, +W * 0.18}
	}

	baseR := math.Min(W, D) * 0.085
	if opts.Style == "residential" {
		baseR *= 0.78
	}

	// Top conduits rising from top wall.
	for i, px := range topXs {
		r := baseR
		if i == 1 && len(topXs) == 3 {
			r *= 1.18
		}
		pLen := topPipeLen * rng.rangeF(0.86, 1.12)
		yStart := baseY + H
		yEnd := yStart + pLen

		tiltXF := mfsbwIdentityXform
		if opts.Style == "rusty" && i == 2 {
			tiltXF = mfsbwRotateZAround(mfsbwVec3{px, yStart, pipeZ}, rng.rangeF(-0.07, 0.07))
		}

		// Threaded bulkhead hub & hex coupling nut at enclosure entry.
		nutH := r * 1.15
		ms.steelDark.addPrismXform(
			mfsbwVec3{px, yStart, pipeZ},
			mfsbwVec3{px, yStart + nutH, pipeZ},
			r*1.58, r*1.58, 6, true, true, tiltXF,
		)
		// Main vertical steel conduit pipe.
		ms.conduit.addPrismXform(
			mfsbwVec3{px, yStart + nutH*0.8, pipeZ},
			mfsbwVec3{px, yEnd, pipeZ},
			r, r, 12, false, true, tiltXF,
		)
		// Mid-pipe hex coupling union.
		midY := yStart + pLen*0.58
		ms.steelDark.addPrismXform(
			mfsbwVec3{px, midY - nutH*0.5, pipeZ},
			mfsbwVec3{px, midY + nutH*0.5, pipeZ},
			r*1.42, r*1.42, 6, true, true, tiltXF,
		)
		// Wall saddle clamp securing pipe to z = 0.
		clampY := yStart + pLen*0.76
		ms.steelDark.addBoxXform(
			mfsbwVec3{px, clampY, pipeZ * 0.5},
			mfsbwVec3{r * 3.6, r * 0.9, pipeZ + r*1.2},
			tiltXF,
		)
	}

	// Bottom conduits descending from bottom wall down to y = 0.
	for i, px := range botXs {
		r := baseR * 1.05
		if i == 0 && opts.Style == "rusty" {
			r *= 1.15
		}
		yTop := baseY
		yBot := 0.0
		if i > 0 && opts.Style == "rusty" {
			// Keep at least pipe 0 touching y = 0; second pipe can be slightly shorter stub.
			yBot = baseY * rng.rangeF(0.05, 0.22)
		}

		nutH := r * 1.15
		// Hex coupling nut at bottom enclosure entry.
		ms.steelDark.addPrism(
			mfsbwVec3{px, yTop - nutH, pipeZ},
			mfsbwVec3{px, yTop, pipeZ},
			r*1.58, r*1.58, 6, true, true,
		)
		// Vertical steel conduit pipe down to yBot.
		ms.conduit.addPrism(
			mfsbwVec3{px, yBot, pipeZ},
			mfsbwVec3{px, yTop - nutH*0.8, pipeZ},
			r, r, 12, true, false,
		)
		// Lower hex coupling collar & wall saddle clamp.
		if yTop-yBot > nutH*3.0 {
			clampY := yBot + (yTop-yBot)*0.45
			ms.steelDark.addPrism(
				mfsbwVec3{px, clampY - nutH*0.45, pipeZ},
				mfsbwVec3{px, clampY + nutH*0.45, pipeZ},
				r*1.40, r*1.40, 6, true, true,
			)
			ms.steelDark.addBox(
				mfsbwVec3{px, yBot + (yTop-yBot)*0.22, pipeZ * 0.5},
				mfsbwVec3{r * 3.6, r * 0.9, pipeZ + r*1.2},
			)
		}
	}
}

func mfsbwCleanVec3(v [3]float64) [3]float64 {
	out := v
	for i := 0; i < 3; i++ {
		if math.Abs(out[i]) < 1e-9 {
			out[i] = 0
		}
	}
	return out
}

func mfsbwBuildScene(opts mfsbwOptions) (*scenemodel.Built, mfsbwReport, error) {
	rng := mfsbwNewRNG(opts.Seed)
	resolvedMat := mfsbwResolveMaterialPreset(opts.Style, opts.Material)

	var ms mfsbwMeshSet
	baseY := opts.Height * 0.30

	mfsbwBuildEnclosure(&ms, opts, rng, baseY)
	mfsbwBuildInterior(&ms, opts, rng, baseY)
	mfsbwBuildDoor(&ms, opts, baseY)
	mfsbwBuildSideLever(&ms, opts, rng, baseY)
	mfsbwBuildConduits(&ms, opts, rng, baseY)

	// Material finish palette based on resolved preset.
	var encColor, trimColor, conduitColor math3d.Vec4
	var encRough, encMetal, condRough, condMetal float32
	switch resolvedMat {
	case "steel":
		encColor = math3d.Vec4{X: 0.68, Y: 0.70, Z: 0.69, W: 1}
		trimColor = math3d.Vec4{X: 0.52, Y: 0.54, Z: 0.55, W: 1}
		conduitColor = math3d.Vec4{X: 0.58, Y: 0.60, Z: 0.62, W: 1}
		encRough, encMetal = 0.42, 0.55
		condRough, condMetal = 0.36, 0.78
	case "olive":
		encColor = math3d.Vec4{X: 0.28, Y: 0.33, Z: 0.22, W: 1}
		trimColor = math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.17, W: 1}
		conduitColor = math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.43, W: 1}
		encRough, encMetal = 0.58, 0.38
		condRough, condMetal = 0.48, 0.72
	case "rust":
		encColor = math3d.Vec4{X: 0.42, Y: 0.23, Z: 0.14, W: 1}
		trimColor = math3d.Vec4{X: 0.30, Y: 0.17, Z: 0.11, W: 1}
		conduitColor = math3d.Vec4{X: 0.38, Y: 0.22, Z: 0.15, W: 1}
		encRough, encMetal = 0.86, 0.28
		condRough, condMetal = 0.82, 0.36
	default: // "enamel"
		encColor = math3d.Vec4{X: 0.36, Y: 0.41, Z: 0.45, W: 1}
		trimColor = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.31, W: 1}
		conduitColor = math3d.Vec4{X: 0.55, Y: 0.58, Z: 0.60, W: 1}
		encRough, encMetal = 0.44, 0.52
		condRough, condMetal = 0.38, 0.80
	}

	copperColor := math3d.Vec4{X: 0.78, Y: 0.44, Z: 0.26, W: 1}
	copperRough := float32(0.30)
	if opts.Style == "rusty" {
		copperColor = math3d.Vec4{X: 0.45, Y: 0.36, Z: 0.25, W: 1}
		copperRough = 0.68
	}

	pilotColor := math3d.Vec4{X: 0.14, Y: 0.32, Z: 0.16, W: 1}
	pilotEmissive := math3d.Vec3{}
	if opts.Lit {
		switch opts.Style {
		case "rusty":
			pilotColor = math3d.Vec4{X: 0.95, Y: 0.38, Z: 0.10, W: 1}
			pilotEmissive = math3d.Vec3{X: 2.2, Y: 0.72, Z: 0.14}
		case "residential":
			pilotColor = math3d.Vec4{X: 0.18, Y: 0.92, Z: 0.36, W: 1}
			pilotEmissive = math3d.Vec3{X: 0.32, Y: 2.1, Z: 0.65}
		default:
			pilotColor = math3d.Vec4{X: 0.95, Y: 0.62, Z: 0.14, W: 1}
			pilotEmissive = math3d.Vec3{X: 2.4, Y: 1.35, Z: 0.22}
		}
	}

	type mfsbwMatDef struct {
		sub *mfsbwSubmesh
		mat scenemodel.Material
	}
	matDefs := []mfsbwMatDef{
		{
			sub: &ms.enclosure,
			mat: scenemodel.Material{
				Name:      "fusebox_enclosure",
				BaseColor: encColor,
				Roughness: encRough,
				Metallic:  encMetal,
			},
		},
		{
			sub: &ms.enclosureTrim,
			mat: scenemodel.Material{
				Name:      "fusebox_enclosure_trim",
				BaseColor: trimColor,
				Roughness: encRough + 0.08,
				Metallic:  encMetal,
			},
		},
		{
			sub: &ms.conduit,
			mat: scenemodel.Material{
				Name:      "fusebox_conduit",
				BaseColor: conduitColor,
				Roughness: condRough,
				Metallic:  condMetal,
			},
		},
		{
			sub: &ms.steelDark,
			mat: scenemodel.Material{
				Name:      "fusebox_steel_dark",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1},
				Roughness: 0.48,
				Metallic:  0.74,
			},
		},
		{
			sub: &ms.copper,
			mat: scenemodel.Material{
				Name:      "fusebox_copper",
				BaseColor: copperColor,
				Roughness: copperRough,
				Metallic:  0.88,
			},
		},
		{
			sub: &ms.brass,
			mat: scenemodel.Material{
				Name:      "fusebox_brass",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.58, Z: 0.24, W: 1},
				Roughness: 0.34,
				Metallic:  0.86,
			},
		},
		{
			sub: &ms.ceramic,
			mat: scenemodel.Material{
				Name:      "fusebox_ceramic",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.78, W: 1},
				Roughness: 0.28,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.breakerBody,
			mat: scenemodel.Material{
				Name:      "fusebox_breaker_body",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1},
				Roughness: 0.56,
				Metallic:  0.08,
			},
		},
		{
			sub: &ms.handleRed,
			mat: scenemodel.Material{
				Name:      "fusebox_handle_red",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.12, Z: 0.10, W: 1},
				Roughness: 0.42,
				Metallic:  0.10,
			},
		},
		{
			sub: &ms.hazardYellow,
			mat: scenemodel.Material{
				Name:      "fusebox_hazard_yellow",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.10, W: 1},
				Roughness: 0.46,
				Metallic:  0.06,
			},
		},
		{
			sub: &ms.hazardBlack,
			mat: scenemodel.Material{
				Name:      "fusebox_hazard_black",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1},
				Roughness: 0.62,
				Metallic:  0.05,
			},
		},
		{
			sub: &ms.wireInsulation,
			mat: scenemodel.Material{
				Name:      "fusebox_wire_insulation",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.30, Z: 0.56, W: 1},
				Roughness: 0.54,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.labelCard,
			mat: scenemodel.Material{
				Name:      "fusebox_label_card",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.76, W: 1},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: &ms.pilotLamp,
			mat: scenemodel.Material{
				Name:      "fusebox_pilot_lamp",
				BaseColor: pilotColor,
				Roughness: 0.18,
				Metallic:  0.06,
				Emissive:  pilotEmissive,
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
	node := scene3d.NewNode("fuseboxwall")
	if err := root.AddChild(node); err != nil {
		return nil, mfsbwReport{}, fmt.Errorf("gen mesh fuseboxwall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fuseboxwall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fuseboxwall",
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

	rep := mfsbwReport{
		Style:     opts.Style,
		Material:  resolvedMat,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfsbwCleanVec3(bMin),
		BoundsMax: mfsbwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfsbwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfuseboxwall-*.tmp")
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

func mfsbwWriteGLB(outPath string, opts mfsbwOptions) (mfsbwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfsbwReport{}, errors.New("gen mesh fuseboxwall: output path is required")
	}

	built, rep, err := mfsbwBuildScene(opts)
	if err != nil {
		return mfsbwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfsbwReport{}, fmt.Errorf("gen mesh fuseboxwall: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfsbwReport{}, fmt.Errorf("gen mesh fuseboxwall: mkdir: %w", err)
	}
	if err := mfsbwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfsbwReport{}, fmt.Errorf("gen mesh fuseboxwall: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
