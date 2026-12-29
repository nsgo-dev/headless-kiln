package meshgu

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
	mmdbbDefaultStyle    = "biobed"
	mmdbbDefaultLength   = 2.15
	mmdbbDefaultWidth    = 0.95
	mmdbbDefaultHeight   = 0.78
	mmdbbDefaultIncline  = 18.0
	mmdbbDefaultRails    = true
	mmdbbDefaultIV       = true
	mmdbbDefaultLit      = true
	mmdbbDefaultMaterial = ""
	mmdbbDefaultSeed     = int64(1)

	mmdbbMinLength  = 1.5
	mmdbbMaxLength  = 3.2
	mmdbbMinWidth   = 0.55
	mmdbbMaxWidth   = 1.8
	mmdbbMinHeight  = 0.35
	mmdbbMaxHeight  = 1.4
	mmdbbMinIncline = 0.0
	mmdbbMaxIncline = 60.0
)

// mmdbbCommand builds the biobed, ward and field-cot styles of kiln gen mesh gurney, the models kiln gen mesh medbaybed made before it was merged into gurney.
var mmdbbCommand = &clikit.Command{
	Name:   "meshgurney",
	Define: mmdbbDefine,
}

type mmdbbOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Incline  float64
	Rails    bool
	IV       bool
	Lit      bool
	Material string
	Seed     int64
}

type mmdbbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Incline   float64    `json:"incline"`
	Rails     bool       `json:"rails"`
	IV        bool       `json:"iv"`
	Lit       bool       `json:"lit"`
	Material  string     `json:"material"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmdbbResult struct {
	clikit.Result
	mmdbbReport
}

func mmdbbValidStyle(s string) bool {
	switch s {
	case "biobed", "icu", "field":
		return true
	default:
		return false
	}
}

func mmdbbValidMaterial(m string) bool {
	switch m {
	case "clinical", "titanium", "olive", "chrome":
		return true
	default:
		return false
	}
}

func mmdbbResolvedMaterial(style, mat string) string {
	if mat != "" {
		return mat
	}
	switch style {
	case "icu":
		return "clinical"
	case "field":
		return "olive"
	default:
		return "titanium"
	}
}

func mmdbbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		incline  float64
		rails    bool
		iv       bool
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmdbbDefaultStyle, "medbay bed `style`: biobed, icu, or field")
	fs.Float64Var(&length, "length", mmdbbDefaultLength, "bed overall `length` in meters (1.5..3.2)")
	fs.Float64Var(&width, "width", mmdbbDefaultWidth, "bed overall `width` in meters (0.55..1.8)")
	fs.Float64Var(&height, "height", mmdbbDefaultHeight, "bed deck `height` in meters (0.35..1.4)")
	fs.Float64Var(&incline, "incline", mmdbbDefaultIncline, "backrest incline `angle` in degrees (0..60)")
	fs.BoolVar(&rails, "rails", mmdbbDefaultRails, "include articulated side safety rails or overhead diagnostic scanner arch")
	fs.BoolVar(&iv, "iv", mmdbbDefaultIV, "include IV drip pole and bedside vitals monitor stand")
	fs.BoolVar(&lit, "lit", mmdbbDefaultLit, "enable glowing vitals monitor display, diagnostic scanner emitters, and status LEDs")
	fs.StringVar(&material, "material", mmdbbDefaultMaterial, "frame `material` preset: clinical, titanium, olive, or chrome (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmdbbDefaultSeed, "deterministic PRNG `seed` for bedding creases and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gurney takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gurney needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mmdbbValidStyle(style) {
			return clikit.Usagef("-style must be biobed, icu, or field, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < mmdbbMinLength || length > mmdbbMaxLength {
			return clikit.Usagef("-length must be finite and in [%.2f, %.2f], got %v", mmdbbMinLength, mmdbbMaxLength, length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mmdbbMinWidth || width > mmdbbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mmdbbMinWidth, mmdbbMaxWidth, width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mmdbbMinHeight || height > mmdbbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mmdbbMinHeight, mmdbbMaxHeight, height)
		}
		if math.IsNaN(incline) || math.IsInf(incline, 0) || incline < mmdbbMinIncline || incline > mmdbbMaxIncline {
			return clikit.Usagef("-incline must be finite and in [%.1f, %.1f], got %v", mmdbbMinIncline, mmdbbMaxIncline, incline)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mmdbbValidMaterial(material) {
			return clikit.Usagef("-material must be clinical, titanium, olive, or chrome, got %q", material)
		}

		opts := mmdbbOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Incline:  incline,
			Rails:    rails,
			IV:       iv,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mmdbbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmdbbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgurney"},
			mmdbbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2gm x %.2gm x %.2gm, incline=%.1fdeg, rails=%t, iv=%t, lit=%t, mat=%s, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Height, rep.Incline, rep.Rails, rep.IV, rep.Lit, rep.Material, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mmdbbRNG struct {
	state uint64
}

func mmdbbNewRNG(seed int64) *mmdbbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmdbbRNG{state: s}
}

func (r *mmdbbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mmdbbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmdbbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mmdbbVec3 struct {
	x, y, z float64
}

func mmdbbAdd(a, b mmdbbVec3) mmdbbVec3           { return mmdbbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mmdbbSub(a, b mmdbbVec3) mmdbbVec3           { return mmdbbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mmdbbScale(a mmdbbVec3, s float64) mmdbbVec3 { return mmdbbVec3{a.x * s, a.y * s, a.z * s} }
func mmdbbDot(a, b mmdbbVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mmdbbCross(a, b mmdbbVec3) mmdbbVec3 {
	return mmdbbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmdbbLen(v mmdbbVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mmdbbNorm(v mmdbbVec3) mmdbbVec3 {
	l := mmdbbLen(v)
	if l < 1e-12 {
		return mmdbbVec3{0, 1, 0}
	}
	return mmdbbVec3{v.x / l, v.y / l, v.z / l}
}

func mmdbbOrthoBasis(axis mmdbbVec3) (mmdbbVec3, mmdbbVec3, mmdbbVec3) {
	n := mmdbbNorm(axis)
	ref := mmdbbVec3{0, 1, 0}
	if math.Abs(mmdbbDot(n, ref)) > 0.92 {
		ref = mmdbbVec3{1, 0, 0}
	}
	u := mmdbbNorm(mmdbbCross(ref, n))
	v := mmdbbNorm(mmdbbCross(n, u))
	return u, v, n
}

func mmdbbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

type mmdbbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmdbbSubmesh) addVertex(p, n mmdbbVec3, u, v float64) uint32 {
	nn := mmdbbNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmdbbSubmesh) addQuad(a, b, c, d mmdbbVec3) {
	n := mmdbbCross(mmdbbSub(b, a), mmdbbSub(c, a))
	if mmdbbLen(n) < 1e-12 {
		return
	}
	n = mmdbbNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 1, 1)
	i3 := s.addVertex(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mmdbbSubmesh) addQuadSmooth(a, b, c, d, na, nb, nc, nd mmdbbVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	i0 := s.addVertex(a, na, ua, va)
	i1 := s.addVertex(b, nb, ub, vb)
	i2 := s.addVertex(c, nc, uc, vc)
	i3 := s.addVertex(d, nd, ud, vd)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mmdbbSubmesh) addRotBox(center, size, u, v, w mmdbbVec3) {
	hx := size.x * 0.5
	hy := size.y * 0.5
	hz := size.z * 0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	pt := func(sx, sy, sz float64) mmdbbVec3 {
		return mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, sx*hx), mmdbbAdd(mmdbbScale(v, sy*hy), mmdbbScale(w, sz*hz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	s.addQuad(p001, p101, p111, p011) // +w
	s.addQuad(p100, p000, p010, p110) // -w
	s.addQuad(p101, p100, p110, p111) // +u
	s.addQuad(p000, p001, p011, p010) // -u
	s.addQuad(p011, p111, p110, p010) // +v
	s.addQuad(p000, p100, p101, p001) // -v
}

func (s *mmdbbSubmesh) addBox(center, size mmdbbVec3) {
	s.addRotBox(center, size, mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1})
}

func (s *mmdbbSubmesh) addBeveledBox(center, size, u, v, w mmdbbVec3, bevel float64) {
	hx := size.x * 0.5
	hy := size.y * 0.5
	hz := size.z * 0.5
	b := math.Min(bevel, math.Min(hx, math.Min(hy, hz))*0.4)
	if b < 1e-4 {
		s.addRotBox(center, size, u, v, w)
		return
	}
	// Core slab + tapered top/bottom caps for crisp chamfered silhouette.
	s.addRotBox(center, mmdbbVec3{size.x, size.y - 2*b, size.z}, u, v, w)
	s.addRotBox(center, mmdbbVec3{size.x - 2*b, size.y, size.z - 2*b}, u, v, w)

	// Top and bottom bevel skirts.
	for _, sign := range []float64{-1, 1} {
		yInner := sign * (hy - b)
		yOuter := sign * hy
		pt := func(x, y, z float64) mmdbbVec3 {
			return mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, x), mmdbbAdd(mmdbbScale(v, y), mmdbbScale(w, z))))
		}
		in00 := pt(-hx, yInner, -hz)
		in10 := pt(hx, yInner, -hz)
		in11 := pt(hx, yInner, hz)
		in01 := pt(-hx, yInner, hz)
		out00 := pt(-(hx - b), yOuter, -(hz - b))
		out10 := pt(hx-b, yOuter, -(hz - b))
		out11 := pt(hx-b, yOuter, hz-b)
		out01 := pt(-(hx - b), yOuter, hz-b)
		if sign > 0 {
			s.addQuad(in01, in11, out11, out01)
			s.addQuad(in11, in10, out10, out11)
			s.addQuad(in10, in00, out00, out10)
			s.addQuad(in00, in01, out01, out00)
		} else {
			s.addQuad(out01, out11, in11, in01)
			s.addQuad(out11, out10, in10, in11)
			s.addQuad(out10, out00, in00, in10)
			s.addQuad(out00, out01, in01, in00)
		}
	}
}

func (s *mmdbbSubmesh) addTaperedPedestal(center, botSize, topSize mmdbbVec3, height float64) {
	if height <= 1e-6 {
		return
	}
	y0 := center.y
	y1 := center.y + height
	bx, bz := botSize.x*0.5, botSize.z*0.5
	tx, tz := topSize.x*0.5, topSize.z*0.5

	b0 := mmdbbVec3{center.x - bx, y0, center.z - bz}
	b1 := mmdbbVec3{center.x + bx, y0, center.z - bz}
	b2 := mmdbbVec3{center.x + bx, y0, center.z + bz}
	b3 := mmdbbVec3{center.x - bx, y0, center.z + bz}

	t0 := mmdbbVec3{center.x - tx, y1, center.z - tz}
	t1 := mmdbbVec3{center.x + tx, y1, center.z - tz}
	t2 := mmdbbVec3{center.x + tx, y1, center.z + tz}
	t3 := mmdbbVec3{center.x - tx, y1, center.z + tz}

	s.addQuad(b3, b2, t2, t3) // +Z
	s.addQuad(b1, b0, t0, t1) // -Z
	s.addQuad(b2, b1, t1, t2) // +X
	s.addQuad(b0, b3, t3, t0) // -X
	s.addQuad(t3, t2, t1, t0) // top
	s.addQuad(b0, b1, b2, b3) // bottom
}

func (s *mmdbbSubmesh) addCylinder(p0, p1 mmdbbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mmdbbSub(p1, p0)
	length := mmdbbLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, n := mmdbbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]mmdbbVec3, segs)
	ring1 := make([]mmdbbVec3, segs)
	norms := make([]mmdbbVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mmdbbAdd(mmdbbScale(u, ca), mmdbbScale(v, sa))
		ring0[i] = mmdbbAdd(p0, mmdbbScale(dir, r0))
		ring1[i] = mmdbbAdd(p1, mmdbbScale(dir, r1))
		norms[i] = mmdbbNorm(mmdbbAdd(dir, mmdbbScale(n, slope)))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadSmooth(ring0[i], ring0[j], ring1[j], ring1[i], norms[i], norms[j], norms[j], norms[i], u0, 0, u1, 0, u1, 1, u0, 1)
	}

	if cap0 && r0 > 1e-6 {
		cIdx := s.addVertex(p0, mmdbbScale(n, -1), 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = s.addVertex(ring0[i], mmdbbScale(n, -1), 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[j], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVertex(p1, n, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = s.addVertex(ring1[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[i], capRing[j])
		}
	}
}

// addArcTube sweeps a circular tube along a circular arc in the plane spanned by (u, v).
func (s *mmdbbSubmesh) addArcTube(center, u, v mmdbbVec3, radius, tubeR, angle0, angle1 float64, arcSegs, tubeSegs int) {
	if arcSegs < 4 || tubeSegs < 6 || radius <= 1e-6 || tubeR <= 1e-6 {
		return
	}
	w := mmdbbNorm(mmdbbCross(u, v))
	rings := make([][]mmdbbVec3, arcSegs+1)
	norms := make([][]mmdbbVec3, arcSegs+1)

	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := angle0 + (angle1-angle0)*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmdbbAdd(mmdbbScale(u, ca), mmdbbScale(v, sa))
		pt := mmdbbAdd(center, mmdbbScale(radial, radius))

		rings[i] = make([]mmdbbVec3, tubeSegs)
		norms[i] = make([]mmdbbVec3, tubeSegs)
		for k := 0; k < tubeSegs; k++ {
			phi := 2.0 * math.Pi * float64(k) / float64(tubeSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mmdbbNorm(mmdbbAdd(mmdbbScale(radial, cp), mmdbbScale(w, sp)))
			rings[i][k] = mmdbbAdd(pt, mmdbbScale(nrm, tubeR))
			norms[i][k] = nrm
		}
	}

	for i := 0; i < arcSegs; i++ {
		v0 := float64(i) / float64(arcSegs)
		v1 := float64(i+1) / float64(arcSegs)
		for k := 0; k < tubeSegs; k++ {
			kn := (k + 1) % tubeSegs
			u0 := float64(k) / float64(tubeSegs)
			u1 := float64(k+1) / float64(tubeSegs)
			s.addQuadSmooth(
				rings[i][k], rings[i+1][k], rings[i+1][kn], rings[i][kn],
				norms[i][k], norms[i+1][k], norms[i+1][kn], norms[i][kn],
				u0, v0, u0, v1, u1, v1, u1, v0,
			)
		}
	}
}

// addPillow generates a softly puffed rectangular pillow aligned to basis (u, v, w).
func (s *mmdbbSubmesh) addPillow(center mmdbbVec3, sizeX, sizeY, sizeZ float64, u, v, w mmdbbVec3, rng *mmdbbRNG) {
	nx, nz := 10, 8
	hx, hy, hz := sizeX*0.5, sizeY*0.5, sizeZ*0.5
	creasePhase := rng.rangeF(0, math.Pi*2)
	creaseAmp := rng.rangeF(0.03, 0.08)

	surf := func(ix, iz int, top float64) mmdbbVec3 {
		fx := -1.0 + 2.0*float64(ix)/float64(nx)
		fz := -1.0 + 2.0*float64(iz)/float64(nz)
		px := fx * hx
		pz := fz * hz
		// Smooth dome profile that pinches softly at the seam edges.
		dome := math.Sqrt(math.Max(0.0, (1.0-0.88*fx*fx)*(1.0-0.88*fz*fz)))
		crease := 1.0 + creaseAmp*math.Sin(fx*3.2+creasePhase)*math.Cos(fz*2.4)
		py := top * hy * dome * crease
		return mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, px), mmdbbAdd(mmdbbScale(v, py), mmdbbScale(w, pz))))
	}

	topGrid := make([][]mmdbbVec3, nx+1)
	botGrid := make([][]mmdbbVec3, nx+1)
	for ix := 0; ix <= nx; ix++ {
		topGrid[ix] = make([]mmdbbVec3, nz+1)
		botGrid[ix] = make([]mmdbbVec3, nz+1)
		for iz := 0; iz <= nz; iz++ {
			topGrid[ix][iz] = surf(ix, iz, 1.0)
			botGrid[ix][iz] = surf(ix, iz, -0.55)
		}
	}

	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			s.addQuad(topGrid[ix][iz+1], topGrid[ix+1][iz+1], topGrid[ix+1][iz], topGrid[ix][iz])
			s.addQuad(botGrid[ix][iz], botGrid[ix+1][iz], botGrid[ix+1][iz+1], botGrid[ix][iz+1])
		}
	}
	// Stitch perimeter seam.
	for ix := 0; ix < nx; ix++ {
		s.addQuad(botGrid[ix][nz], botGrid[ix+1][nz], topGrid[ix+1][nz], topGrid[ix][nz])
		s.addQuad(topGrid[ix][0], topGrid[ix+1][0], botGrid[ix+1][0], botGrid[ix][0])
	}
	for iz := 0; iz < nz; iz++ {
		s.addQuad(botGrid[nx][iz+1], botGrid[nx][iz], topGrid[nx][iz], topGrid[nx][iz+1])
		s.addQuad(topGrid[0][iz+1], topGrid[0][iz], botGrid[0][iz], botGrid[0][iz+1])
	}
}

type mmdbbRig struct {
	frame     *mmdbbSubmesh
	metal     *mmdbbSubmesh
	darkMetal *mmdbbSubmesh
	rubber    *mmdbbSubmesh
	mattress  *mmdbbSubmesh
	linen     *mmdbbSubmesh
	accent    *mmdbbSubmesh
	glass     *mmdbbSubmesh
	glow      *mmdbbSubmesh
}

func mmdbbNewRig() *mmdbbRig {
	return &mmdbbRig{
		frame:     &mmdbbSubmesh{},
		metal:     &mmdbbSubmesh{},
		darkMetal: &mmdbbSubmesh{},
		rubber:    &mmdbbSubmesh{},
		mattress:  &mmdbbSubmesh{},
		linen:     &mmdbbSubmesh{},
		accent:    &mmdbbSubmesh{},
		glass:     &mmdbbSubmesh{},
		glow:      &mmdbbSubmesh{},
	}
}

func (r *mmdbbRig) all() []*mmdbbSubmesh {
	return []*mmdbbSubmesh{
		r.frame, r.metal, r.darkMetal, r.rubber,
		r.mattress, r.linen, r.accent, r.glass, r.glow,
	}
}

func mmdbbMakeMat(name string, color math3d.Vec4, metallic, roughness float32, emissive math3d.Vec3) scenemodel.Material {
	alphaMode := render3d.AlphaOpaque
	if color.W < 0.99 {
		alphaMode = render3d.AlphaBlend
	}
	return scenemodel.Material{
		Name:      name,
		BaseColor: color,
		Metallic:  metallic,
		Roughness: roughness,
		Emissive:  emissive,
		IOR:       1.5,
		AlphaMode: alphaMode,
	}
}

func mmdbbBuildMaterials(style, matPreset string, lit bool) map[string]scenemodel.Material {
	mats := make(map[string]scenemodel.Material, 9)

	// Frame material driven by resolved material preset.
	switch matPreset {
	case "clinical":
		mats["medbay_frame"] = mmdbbMakeMat("medbay_frame", math3d.Vec4{X: 0.90, Y: 0.93, Z: 0.95, W: 1}, 0.12, 0.34, math3d.Vec3{})
	case "olive":
		mats["medbay_frame"] = mmdbbMakeMat("medbay_frame", math3d.Vec4{X: 0.27, Y: 0.31, Z: 0.22, W: 1}, 0.25, 0.58, math3d.Vec3{})
	case "chrome":
		mats["medbay_frame"] = mmdbbMakeMat("medbay_frame", math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1}, 0.92, 0.18, math3d.Vec3{})
	default: // titanium
		mats["medbay_frame"] = mmdbbMakeMat("medbay_frame", math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.81, W: 1}, 0.58, 0.32, math3d.Vec3{})
	}

	mats["medbay_metal"] = mmdbbMakeMat("medbay_metal", math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1}, 0.88, 0.24, math3d.Vec3{})
	mats["medbay_dark_metal"] = mmdbbMakeMat("medbay_dark_metal", math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.22, W: 1}, 0.65, 0.44, math3d.Vec3{})
	mats["medbay_rubber"] = mmdbbMakeMat("medbay_rubber", math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1}, 0.04, 0.86, math3d.Vec3{})
	mats["medbay_glass"] = mmdbbMakeMat("medbay_glass", math3d.Vec4{X: 0.68, Y: 0.84, Z: 0.92, W: 0.42}, 0.08, 0.12, math3d.Vec3{})

	switch style {
	case "icu":
		mats["medbay_mattress"] = mmdbbMakeMat("medbay_mattress", math3d.Vec4{X: 0.28, Y: 0.44, Z: 0.58, W: 1}, 0.02, 0.72, math3d.Vec3{})
		mats["medbay_linen"] = mmdbbMakeMat("medbay_linen", math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1}, 0.0, 0.88, math3d.Vec3{})
		mats["medbay_accent"] = mmdbbMakeMat("medbay_accent", math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.16, W: 1}, 0.10, 0.42, math3d.Vec3{})
		em := math3d.Vec3{}
		if lit {
			em = math3d.Vec3{X: 0.18, Y: 0.95, Z: 0.46}
		}
		mats["medbay_glow"] = mmdbbMakeMat("medbay_glow", math3d.Vec4{X: 0.25, Y: 0.95, Z: 0.52, W: 1}, 0.0, 0.20, em)
	case "field":
		mats["medbay_mattress"] = mmdbbMakeMat("medbay_mattress", math3d.Vec4{X: 0.36, Y: 0.39, Z: 0.26, W: 1}, 0.0, 0.92, math3d.Vec3{})
		mats["medbay_linen"] = mmdbbMakeMat("medbay_linen", math3d.Vec4{X: 0.55, Y: 0.51, Z: 0.40, W: 1}, 0.0, 0.94, math3d.Vec3{})
		mats["medbay_accent"] = mmdbbMakeMat("medbay_accent", math3d.Vec4{X: 0.76, Y: 0.22, Z: 0.14, W: 1}, 0.08, 0.55, math3d.Vec3{})
		em := math3d.Vec3{}
		if lit {
			em = math3d.Vec3{X: 0.95, Y: 0.72, Z: 0.18}
		}
		mats["medbay_glow"] = mmdbbMakeMat("medbay_glow", math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.24, W: 1}, 0.0, 0.24, em)
	default: // biobed
		mats["medbay_mattress"] = mmdbbMakeMat("medbay_mattress", math3d.Vec4{X: 0.20, Y: 0.34, Z: 0.42, W: 1}, 0.08, 0.56, math3d.Vec3{})
		mats["medbay_linen"] = mmdbbMakeMat("medbay_linen", math3d.Vec4{X: 0.84, Y: 0.90, Z: 0.94, W: 1}, 0.04, 0.76, math3d.Vec3{})
		mats["medbay_accent"] = mmdbbMakeMat("medbay_accent", math3d.Vec4{X: 0.12, Y: 0.62, Z: 0.84, W: 1}, 0.25, 0.34, math3d.Vec3{})
		em := math3d.Vec3{}
		if lit {
			em = math3d.Vec3{X: 0.16, Y: 0.86, Z: 1.00}
		}
		mats["medbay_glow"] = mmdbbMakeMat("medbay_glow", math3d.Vec4{X: 0.22, Y: 0.92, Z: 1.00, W: 1}, 0.0, 0.18, em)
	}

	return mats
}

// mmdbbBuildArticulatedMattress builds the flat foot/seat mattress section, hinged backrest
// tilted by inclineDeg, under-deck lift actuator, contoured pillow, and folded foot blanket.
func mmdbbBuildArticulatedMattress(
	rig *mmdbbRig,
	length, width, deckY, matThick, inclineDeg float64,
	style string,
	rng *mmdbbRNG,
) (hingeZ float64, backLen float64, backU, backV, backW mmdbbVec3) {
	rad := inclineDeg * math.Pi / 180.0
	matW := width * 0.92
	if style == "field" {
		matW = width * 0.88
	}

	// Split bed: ~58% foot/seat section (+Z), ~42% articulated backrest (-Z).
	backRatio := 0.42
	backLen = length * backRatio
	footLen := length * (1.0 - backRatio)
	hingeZ = -length*0.5 + backLen

	// Flat foot/seat mattress cushion.
	footCenterZ := hingeZ + footLen*0.5
	footCenterY := deckY + matThick*0.5
	uFlat := mmdbbVec3{1, 0, 0}
	vFlat := mmdbbVec3{0, 1, 0}
	wFlat := mmdbbVec3{0, 0, 1}

	if style == "field" {
		// Taut canvas sling with reinforced side hem strips.
		rig.mattress.addBox(mmdbbVec3{0, footCenterY, footCenterZ}, mmdbbVec3{matW, matThick, footLen - 0.015})
		for _, sx := range []float64{-1, 1} {
			rig.accent.addBox(mmdbbVec3{sx * (matW*0.5 - 0.025), footCenterY + matThick*0.52, footCenterZ}, mmdbbVec3{0.035, 0.008, footLen - 0.03})
		}
	} else {
		rig.mattress.addBeveledBox(
			mmdbbVec3{0, footCenterY, footCenterZ},
			mmdbbVec3{matW, matThick, footLen - 0.02},
			uFlat, vFlat, wFlat,
			matThick*0.28,
		)
		// Subtle lateral ergonomic bolster channels.
		ribCount := 3
		for i := 0; i < ribCount; i++ {
			rz := hingeZ + footLen*(0.22+0.28*float64(i))
			rig.darkMetal.addBox(mmdbbVec3{0, deckY + matThick*0.92, rz}, mmdbbVec3{matW * 0.86, 0.008, 0.014})
		}
	}

	// Articulated backrest basis: rotates around +X so -Z lifts toward +Y.
	// w points from head toward foot along the inclined plane; v is surface normal.
	cosA, sinA := math.Cos(rad), math.Sin(rad)
	backU = mmdbbVec3{1, 0, 0}
	backV = mmdbbVec3{0, cosA, sinA}
	backW = mmdbbVec3{0, -sinA, cosA}

	// Hinge pivot sits at (0, deckY, hingeZ). Backrest extends along -backW by backLen.
	hingePt := mmdbbVec3{0, deckY, hingeZ}
	backMid := mmdbbAdd(hingePt, mmdbbAdd(mmdbbScale(backW, -backLen*0.5), mmdbbScale(backV, matThick*0.5)))

	// Rigid backing plate beneath the inclined backrest.
	plateMid := mmdbbAdd(hingePt, mmdbbAdd(mmdbbScale(backW, -backLen*0.48), mmdbbScale(backV, -0.014)))
	rig.darkMetal.addRotBox(plateMid, mmdbbVec3{matW * 0.94, 0.024, backLen * 0.92}, backU, backV, backW)

	// Hinge barrel cylinder across the fold joint.
	rig.metal.addCylinder(
		mmdbbVec3{-matW * 0.46, deckY - 0.01, hingeZ},
		mmdbbVec3{matW * 0.46, deckY - 0.01, hingeZ},
		0.014, 0.014, 10, true, true,
	)

	// Backrest cushion.
	if style == "field" {
		rig.mattress.addRotBox(backMid, mmdbbVec3{matW, matThick, backLen - 0.015}, backU, backV, backW)
	} else {
		rig.mattress.addBeveledBox(backMid, mmdbbVec3{matW, matThick, backLen - 0.02}, backU, backV, backW, matThick*0.28)
	}

	// Under-backrest lift actuator / ratchet prop when inclined.
	if inclineDeg > 2.0 {
		for _, sx := range []float64{-1, 1} {
			anchorX := sx * matW * 0.28
			basePt := mmdbbVec3{anchorX, deckY - 0.04, hingeZ - backLen*0.18}
			attachPt := mmdbbAdd(
				mmdbbVec3{anchorX, deckY, hingeZ},
				mmdbbAdd(mmdbbScale(backW, -backLen*0.58), mmdbbScale(backV, -0.018)),
			)
			midPt := mmdbbAdd(mmdbbScale(basePt, 0.45), mmdbbScale(attachPt, 0.55))
			rig.darkMetal.addCylinder(basePt, midPt, 0.016, 0.016, 8, true, true)
			rig.metal.addCylinder(midPt, attachPt, 0.010, 0.010, 8, true, true)
		}
	}

	// Contoured pillow resting near the top of the inclined backrest.
	pillowW := matW * rng.rangeF(0.60, 0.68)
	pillowD := math.Min(0.38, backLen*0.38)
	pillowH := matThick * rng.rangeF(0.68, 0.85)
	if style == "field" {
		pillowH = math.Max(0.08, pillowH*1.35)
	}
	pillowCenter := mmdbbAdd(
		hingePt,
		mmdbbAdd(mmdbbScale(backW, -backLen*0.76), mmdbbScale(backV, matThick+pillowH*0.38)),
	)
	rig.linen.addPillow(pillowCenter, pillowW, pillowH, pillowD, backU, backV, backW, rng)

	// Folded recovery blanket neatly draped across the foot section.
	blanketLen := footLen * rng.rangeF(0.36, 0.44)
	blanketZ := hingeZ + footLen - blanketLen*0.55
	blanketH := 0.032
	rig.linen.addBeveledBox(
		mmdbbVec3{0, deckY + matThick + blanketH*0.45, blanketZ},
		mmdbbVec3{matW * 1.01, blanketH, blanketLen},
		uFlat, vFlat, wFlat,
		0.010,
	)
	// Folded hem overhang on both flanks.
	for _, sx := range []float64{-1, 1} {
		rig.linen.addBox(
			mmdbbVec3{sx * (matW*0.5 + 0.010), deckY + matThick*0.62, blanketZ},
			mmdbbVec3{0.018, matThick * 0.78, blanketLen * 0.96},
		)
	}

	return hingeZ, backLen, backU, backV, backW
}

// mmdbbBuildCasterWheel builds a heavy-duty swiveling medical caster wheel assembly at (x, 0, z).
func mmdbbBuildCasterWheel(rig *mmdbbRig, x, z, wheelR, forkTopY float64, rng *mmdbbRNG) {
	yaw := rng.rangeF(-0.35, 0.35)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	u := mmdbbVec3{cy, 0, sy}  // axle direction
	w := mmdbbVec3{-sy, 0, cy} // rolling direction
	v := mmdbbVec3{0, 1, 0}

	// Trailing wheel offset behind swivel stem.
	trail := wheelR * 0.38
	wheelCenter := mmdbbAdd(mmdbbVec3{x, wheelR, z}, mmdbbScale(w, trail))
	tireHalfW := wheelR * 0.36

	// Rubber tire cylinder.
	pL := mmdbbAdd(wheelCenter, mmdbbScale(u, -tireHalfW))
	pR := mmdbbAdd(wheelCenter, mmdbbScale(u, tireHalfW))
	rig.rubber.addCylinder(pL, pR, wheelR, wheelR, 14, true, true)

	// Metallic hubcap.
	hL := mmdbbAdd(wheelCenter, mmdbbScale(u, -(tireHalfW+0.004)))
	hR := mmdbbAdd(wheelCenter, mmdbbScale(u, tireHalfW+0.004))
	rig.metal.addCylinder(hL, hR, wheelR*0.52, wheelR*0.52, 10, true, true)

	// Swivel fork plates & vertical stem.
	stemTop := mmdbbVec3{x, forkTopY, z}
	stemBot := mmdbbVec3{x, wheelR*2.0 + 0.025, z}
	rig.metal.addCylinder(stemBot, stemTop, 0.018, 0.018, 10, true, true)
	rig.darkMetal.addBox(mmdbbVec3{x, wheelR*2.0 + 0.018, z}, mmdbbVec3{0.055, 0.018, 0.055})

	for _, sx := range []float64{-1, 1} {
		forkBase := mmdbbAdd(wheelCenter, mmdbbScale(u, sx*(tireHalfW+0.009)))
		forkTop := mmdbbAdd(stemBot, mmdbbScale(u, sx*(tireHalfW+0.009)))
		rig.metal.addCylinder(forkBase, forkTop, 0.008, 0.010, 6, true, true)
	}

	// Red brake lock lever protruding behind the wheel.
	pedalCenter := mmdbbAdd(mmdbbAdd(wheelCenter, mmdbbScale(w, wheelR*0.95)), mmdbbScale(v, wheelR*0.55))
	rig.accent.addRotBox(pedalCenter, mmdbbVec3{0.032, 0.014, 0.052}, u, v, w)
}

// mmdbbBuildMonitorScreen builds a bedside vitals monitor enclosure with optional glowing ECG/vitals display.
func mmdbbBuildMonitorScreen(
	rig *mmdbbRig,
	center mmdbbVec3,
	u, v, w mmdbbVec3,
	screenW, screenH, depth float64,
	lit bool,
	rng *mmdbbRNG,
) {
	// Outer dark-metal bezel housing.
	rig.darkMetal.addBeveledBox(center, mmdbbVec3{screenW, screenH, depth}, u, v, w, 0.012)

	// Glass display pane recessed slightly on the +w front face.
	frontOff := depth*0.5 + 0.002
	glassCenter := mmdbbAdd(center, mmdbbScale(w, frontOff))
	rig.glass.addRotBox(glassCenter, mmdbbVec3{screenW * 0.88, screenH * 0.78, 0.004}, u, v, w)

	// Control buttons along bottom bezel.
	for i := 0; i < 4; i++ {
		bx := -screenW*0.32 + float64(i)*screenW*0.14
		btnPt := mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, bx), mmdbbAdd(mmdbbScale(v, -screenH*0.43), mmdbbScale(w, frontOff+0.002))))
		rig.metal.addRotBox(btnPt, mmdbbVec3{0.018, 0.010, 0.006}, u, v, w)
	}

	if !lit {
		return
	}

	// Glowing ECG waveform segments & right-side numeric vitals indicator bars.
	glowOff := frontOff + 0.004
	barRows := 3
	for row := 0; row < barRows; row++ {
		ry := screenH*0.24 - float64(row)*screenH*0.22
		segs := 6
		for s := 0; s < segs; s++ {
			sx := -screenW*0.34 + float64(s)*screenW*0.095
			barH := screenH * rng.rangeF(0.035, 0.115)
			pt := mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, sx), mmdbbAdd(mmdbbScale(v, ry), mmdbbScale(w, glowOff))))
			rig.glow.addRotBox(pt, mmdbbVec3{screenW * 0.068, barH, 0.003}, u, v, w)
		}
		// Right-side solid vital metric readout block.
		numPt := mmdbbAdd(center, mmdbbAdd(mmdbbScale(u, screenW*0.29), mmdbbAdd(mmdbbScale(v, ry), mmdbbScale(w, glowOff))))
		rig.glow.addRotBox(numPt, mmdbbVec3{screenW * 0.16, screenH * 0.10, 0.003}, u, v, w)
	}
}

// mmdbbBuildIVStand builds a telescoping IV drip pole with curved hooks, hanging saline bags, and tubing.
func mmdbbBuildIVStand(rig *mmdbbRig, basePt mmdbbVec3, topY float64, style string, rng *mmdbbRNG) {
	poleR := 0.013
	if style == "field" {
		poleR = 0.010
	}
	midY := basePt.y + (topY-basePt.y)*0.55

	// Lower outer tube, locking collar, and upper telescoping rod.
	rig.metal.addCylinder(basePt, mmdbbVec3{basePt.x, midY, basePt.z}, poleR, poleR, 10, true, true)
	rig.darkMetal.addCylinder(
		mmdbbVec3{basePt.x, midY - 0.025, basePt.z},
		mmdbbVec3{basePt.x, midY + 0.025, basePt.z},
		poleR*1.45, poleR*1.45, 10, true, true,
	)
	rig.metal.addCylinder(mmdbbVec3{basePt.x, midY, basePt.z}, mmdbbVec3{basePt.x, topY, basePt.z}, poleR*0.76, poleR*0.76, 10, true, true)

	// Top cap and dual hanging hook arms.
	rig.darkMetal.addCylinder(
		mmdbbVec3{basePt.x, topY - 0.012, basePt.z},
		mmdbbVec3{basePt.x, topY + 0.018, basePt.z},
		poleR*1.25, poleR*1.25, 10, true, true,
	)

	hookSpan := 0.11
	for _, sx := range []float64{-1, 1} {
		hCenter := mmdbbVec3{basePt.x + sx*hookSpan*0.5, topY - 0.015, basePt.z}
		rig.metal.addArcTube(
			hCenter,
			mmdbbVec3{sx, 0, 0},
			mmdbbVec3{0, 1, 0},
			hookSpan*0.5, 0.0045,
			0, math.Pi*0.97, // just short of the pole's middle, inside its cap, where the two hooks would share their open ends
			8, 6,
		)
		// Hanging IV bag (outer translucent pouch + internal fluid level varied by seed).
		bagX := basePt.x + sx*hookSpan
		bagTopY := topY - 0.035
		bagH := rng.rangeF(0.18, 0.23)
		bagW := 0.095
		bagT := 0.038
		bagCenter := mmdbbVec3{bagX, bagTopY - bagH*0.5, basePt.z}
		rig.glass.addBeveledBox(bagCenter, mmdbbVec3{bagW, bagH, bagT}, mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1}, 0.008)

		// Drip chamber & flexible feed tubing hanging below the bag.
		dripTop := mmdbbVec3{bagX, bagTopY - bagH, basePt.z}
		dripBot := mmdbbVec3{bagX, bagTopY - bagH - 0.075, basePt.z}
		rig.glass.addCylinder(dripTop, dripBot, 0.010, 0.008, 8, true, true)

		tubeEnd := mmdbbVec3{bagX - sx*0.04, basePt.y + 0.16, basePt.z + 0.05}
		rig.rubber.addCylinder(dripBot, tubeEnd, 0.0032, 0.0032, 6, true, true)
	}
}

func mmdbbBuildBiobed(rig *mmdbbRig, opts mmdbbOptions, rng *mmdbbRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	deckThick := 0.11
	matThick := 0.105
	deckY := H - matThick
	if deckY < 0.24 {
		deckY = 0.24
	}

	// 1. Grounded futuristic tapered floor plinth with perimeter bumper & optional under-glow.
	plinthH := math.Min(0.12, deckY*0.24)
	rig.darkMetal.addTaperedPedestal(
		mmdbbVec3{0, 0, 0},
		mmdbbVec3{W * 0.90, 0, L * 0.72},
		mmdbbVec3{W * 0.76, 0, L * 0.62},
		plinthH,
	)
	rig.rubber.addBox(mmdbbVec3{0, 0.014, 0}, mmdbbVec3{W * 0.92, 0.028, L * 0.74})
	if opts.Lit {
		rig.glow.addBox(mmdbbVec3{0, plinthH * 0.62, 0}, mmdbbVec3{W * 0.85, 0.016, L * 0.68})
	}

	// 2. Sculpted central support column + side diagnostic port cowlings.
	colBotY := plinthH
	colTopY := deckY - deckThick
	if colTopY > colBotY+0.04 {
		colH := colTopY - colBotY
		rig.frame.addTaperedPedestal(
			mmdbbVec3{0, colBotY, 0},
			mmdbbVec3{W * 0.56, 0, L * 0.48},
			mmdbbVec3{W * 0.64, 0, L * 0.54},
			colH,
		)
		// Dark metallic cooling louvers on both sides of the pedestal.
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < 4; i++ {
				vy := colBotY + colH*(0.24+0.17*float64(i))
				rig.darkMetal.addBox(
					mmdbbVec3{sx * (W*0.30 + 0.008), vy, 0},
					mmdbbVec3{0.016, colH * 0.06, L * 0.30},
				)
			}
		}
	}

	// 3. Cantilevered chamfered biobed upper deck shell & side diagnostic status strips.
	rig.frame.addBeveledBox(
		mmdbbVec3{0, deckY - deckThick*0.5, 0},
		mmdbbVec3{W, deckThick, L},
		mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
		0.032,
	)
	for _, sx := range []float64{-1, 1} {
		rig.accent.addBox(
			mmdbbVec3{sx * (W*0.5 + 0.004), deckY - deckThick*0.42, 0},
			mmdbbVec3{0.010, 0.022, L * 0.84},
		)
		if opts.Lit {
			for i := -2; i <= 2; i++ {
				rig.glow.addBox(
					mmdbbVec3{sx * (W*0.5 + 0.009), deckY - deckThick*0.64, float64(i) * L * 0.14},
					mmdbbVec3{0.006, 0.012, L * 0.06},
				)
			}
		}
	}

	// Sculpted low-profile head console bezel at -Z.
	rig.frame.addBeveledBox(
		mmdbbVec3{0, deckY + 0.06, -L*0.5 - 0.045},
		mmdbbVec3{W * 0.88, 0.20, 0.09},
		mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
		0.022,
	)

	// 4. Articulated contoured diagnostic mattress, pillow & thermal blanket.
	mmdbbBuildArticulatedMattress(rig, L, W, deckY, matThick, opts.Incline, "biobed", rng)

	// 5. Overhead diagnostic scanner arch & side glide tracks (-rails=true).
	if opts.Rails {
		// Side glide tracks on left and right deck flanks.
		for _, sx := range []float64{-1, 1} {
			trackX := sx * (W*0.5 + 0.024)
			rig.metal.addCylinder(
				mmdbbVec3{trackX, deckY + 0.01, -L * 0.42},
				mmdbbVec3{trackX, deckY + 0.01, L * 0.42},
				0.014, 0.014, 10, true, true,
			)
			// Low-profile lateral containment rail bars.
			rig.accent.addBox(
				mmdbbVec3{sx * (W*0.5 + 0.018), deckY + 0.11, L * 0.14},
				mmdbbVec3{0.020, 0.036, L * 0.34},
			)
			for _, pz := range []float64{L * 0.02, L * 0.26} {
				rig.darkMetal.addCylinder(
					mmdbbVec3{trackX, deckY + 0.01, pz},
					mmdbbVec3{sx * (W*0.5 + 0.018), deckY + 0.10, pz},
					0.010, 0.010, 8, true, true,
				)
			}
		}

		// Overhead sweeping diagnostic scanner arch centered over torso.
		archZ := -L*0.06 + rng.rangeF(-0.04, 0.04)
		archR := W*0.5 + 0.055
		archBaseY := deckY + 0.05
		archCenter := mmdbbVec3{0, archBaseY, archZ}

		// Dual sliding carriage mounts on the tracks.
		for _, sx := range []float64{-1, 1} {
			rig.darkMetal.addBeveledBox(
				mmdbbVec3{sx * archR, archBaseY, archZ},
				mmdbbVec3{0.065, 0.11, 0.18},
				mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
				0.012,
			)
		}

		// Outer titanium scanner ring arch + twin parallel structural ribs.
		for _, dz := range []float64{-0.055, 0.055} {
			rig.frame.addArcTube(
				mmdbbVec3{0, archBaseY, archZ + dz},
				mmdbbVec3{1, 0, 0},
				mmdbbVec3{0, 1, 0},
				archR, 0.028,
				0, math.Pi,
				22, 10,
			)
		}
		// Inner dark-metal emitter housing arch + glass sensor lens.
		rig.darkMetal.addArcTube(
			archCenter,
			mmdbbVec3{1, 0, 0},
			mmdbbVec3{0, 1, 0},
			archR-0.018, 0.036,
			0.06, math.Pi-0.06,
			22, 10,
		)
		rig.glass.addArcTube(
			archCenter,
			mmdbbVec3{1, 0, 0},
			mmdbbVec3{0, 1, 0},
			archR-0.046, 0.018,
			0.12, math.Pi-0.12,
			20, 8,
		)
		if opts.Lit {
			rig.glow.addArcTube(
				archCenter,
				mmdbbVec3{1, 0, 0},
				mmdbbVec3{0, 1, 0},
				archR-0.055, 0.011,
				0.18, math.Pi-0.18,
				20, 8,
			)
		}
	}

	// 6. Cantilevered bedside holographic vitals monitor & infusion column (-iv=true).
	if opts.IV {
		// Angled monitor arm on +X head flank.
		armBase := mmdbbVec3{W*0.5 + 0.01, deckY - 0.02, -L * 0.34}
		armElbow := mmdbbVec3{W*0.5 + 0.20, deckY + 0.24, -L * 0.36}
		armTop := mmdbbVec3{W*0.5 + 0.24, deckY + 0.48, -L * 0.30}
		rig.darkMetal.addCylinder(armBase, armElbow, 0.018, 0.016, 10, true, true)
		rig.metal.addCylinder(armElbow, armTop, 0.014, 0.014, 10, true, true)

		// Tilted widescreen vitals display facing outward-forward (+X/+Z).
		yaw := -0.45
		uMon := mmdbbVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		wMon := mmdbbVec3{-math.Sin(yaw), 0.14, math.Cos(yaw)}
		wMon = mmdbbNorm(wMon)
		vMon := mmdbbNorm(mmdbbCross(wMon, uMon))
		mmdbbBuildMonitorScreen(rig, armTop, uMon, vMon, wMon, 0.38, 0.24, 0.032, opts.Lit, rng)

		// Sleek infusion pillar on -X head flank.
		ivBase := mmdbbVec3{-(W*0.5 + 0.055), deckY - 0.05, -L * 0.38}
		mmdbbBuildIVStand(rig, ivBase, H+1.02, "biobed", rng)
	}
}

func mmdbbBuildICU(rig *mmdbbRig, opts mmdbbOptions, rng *mmdbbRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	wheelR := 0.068
	frameBotY := wheelR*2.0 + 0.055
	matThick := 0.135
	deckThick := 0.065
	deckY := H - matThick
	if deckY < frameBotY+0.12 {
		deckY = frameBotY + 0.12
	}

	// 1. Four locking swivel medical casters & lower rectangular steel H-frame.
	cxOff := W*0.5 - 0.10
	czOff := L*0.5 - 0.18
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmdbbBuildCasterWheel(rig, sx*cxOff, sz*czOff, wheelR, frameBotY, rng)
		}
	}

	// Lower undercarriage beams.
	for _, sx := range []float64{-1, 1} {
		rig.frame.addBox(mmdbbVec3{sx * cxOff, frameBotY, 0}, mmdbbVec3{0.048, 0.048, czOff*2.0 + 0.08})
	}
	for _, sz := range []float64{-1, 1} {
		rig.frame.addBox(mmdbbVec3{0, frameBotY, sz * czOff}, mmdbbVec3{cxOff*2.0 + 0.05, 0.048, 0.048})
	}
	rig.darkMetal.addBox(mmdbbVec3{0, frameBotY + 0.025, 0}, mmdbbVec3{cxOff * 1.4, 0.05, L * 0.28})

	// 2. Electric scissor / pantograph lift columns & hydraulic pistons.
	liftSpanZ := L * 0.28
	for _, sx := range []float64{-1, 1} {
		lx := sx * (cxOff * 0.65)
		pBL := mmdbbVec3{lx, frameBotY + 0.02, -liftSpanZ}
		pBR := mmdbbVec3{lx, frameBotY + 0.02, liftSpanZ}
		pTL := mmdbbVec3{lx, deckY - deckThick, -liftSpanZ}
		pTR := mmdbbVec3{lx, deckY - deckThick, liftSpanZ}
		rig.darkMetal.addCylinder(pBL, pTR, 0.018, 0.018, 8, true, true)
		rig.darkMetal.addCylinder(pBR, pTL, 0.018, 0.018, 8, true, true)
	}
	// Central hydraulic lift actuator.
	rig.darkMetal.addCylinder(
		mmdbbVec3{0, frameBotY + 0.03, -liftSpanZ * 0.65},
		mmdbbVec3{0, (frameBotY + deckY) * 0.5, 0},
		0.026, 0.026, 10, true, true,
	)
	rig.metal.addCylinder(
		mmdbbVec3{0, (frameBotY + deckY) * 0.5, 0},
		mmdbbVec3{0, deckY - deckThick, liftSpanZ * 0.55},
		0.016, 0.016, 10, true, true,
	)

	// 3. Upper slatted steel bed deck & four rubber corner wall bumpers.
	rig.frame.addBox(mmdbbVec3{0, deckY - deckThick*0.5, 0}, mmdbbVec3{W, deckThick, L})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (W*0.5 + 0.015)
			bz := sz * (L*0.5 + 0.015)
			rig.rubber.addCylinder(
				mmdbbVec3{bx, deckY - deckThick*0.75, bz},
				mmdbbVec3{bx, deckY - deckThick*0.25, bz},
				0.042, 0.042, 12, true, true,
			)
		}
	}

	// 4. Molded polymer headboard (-Z) and footboard (+Z).
	headH := 0.44
	footH := 0.34
	rig.frame.addBeveledBox(
		mmdbbVec3{0, deckY + headH*0.5 - 0.04, -L*0.5 - 0.032},
		mmdbbVec3{W * 0.96, headH, 0.052},
		mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
		0.016,
	)
	rig.accent.addBox(mmdbbVec3{0, deckY + headH - 0.08, -L*0.5 - 0.032}, mmdbbVec3{W * 0.72, 0.026, 0.058})

	rig.frame.addBeveledBox(
		mmdbbVec3{0, deckY + footH*0.5 - 0.04, L*0.5 + 0.032},
		mmdbbVec3{W * 0.96, footH, 0.050},
		mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
		0.016,
	)
	// Footboard patient chart pocket.
	rig.darkMetal.addBox(mmdbbVec3{0, deckY + footH*0.36, L*0.5 + 0.060}, mmdbbVec3{W * 0.42, 0.16, 0.016})

	// 5. Articulated hospital foam mattress, pillow, and folded blanket.
	mmdbbBuildArticulatedMattress(rig, L, W, deckY, matThick, opts.Incline, "icu", rng)

	// 6. Articulated split side safety rails (-rails=true).
	if opts.Rails {
		railTopY := deckY + matThick + 0.24
		railBotY := deckY + 0.04
		for _, sx := range []float64{-1, 1} {
			rx := sx * (W*0.5 + 0.030)
			// Two split rail sections per flank: head-side and foot-side.
			sections := [][2]float64{
				{-L * 0.40, -L * 0.04},
				{L * 0.04, L * 0.36},
			}
			for _, sec := range sections {
				z0, z1 := sec[0], sec[1]
				// Top and bottom stainless steel horizontal bars.
				rig.metal.addCylinder(mmdbbVec3{rx, railTopY, z0}, mmdbbVec3{rx, railTopY, z1}, 0.013, 0.013, 10, true, true)
				rig.metal.addCylinder(mmdbbVec3{rx, railBotY, z0}, mmdbbVec3{rx, railBotY, z1}, 0.011, 0.011, 10, true, true)

				// Molded polymer top grip cap.
				rig.frame.addBeveledBox(
					mmdbbVec3{rx, railTopY + 0.010, (z0 + z1) * 0.5},
					mmdbbVec3{0.036, 0.028, (z1 - z0) * 0.72},
					mmdbbVec3{1, 0, 0}, mmdbbVec3{0, 1, 0}, mmdbbVec3{0, 0, 1},
					0.008,
				)

				// Vertical balusters.
				balusters := 4
				for b := 0; b < balusters; b++ {
					t := float64(b) / float64(balusters-1)
					bz := z0 + (z1-z0)*t
					rig.metal.addCylinder(mmdbbVec3{rx, railBotY, bz}, mmdbbVec3{rx, railTopY, bz}, 0.009, 0.009, 8, true, true)
				}

				// Pivot brackets & red emergency drop-latch handle.
				for _, bz := range []float64{z0 + 0.05, z1 - 0.05} {
					rig.darkMetal.addCylinder(
						mmdbbVec3{sx * W * 0.48, deckY - 0.02, bz},
						mmdbbVec3{rx, railBotY, bz},
						0.010, 0.010, 8, true, true,
					)
				}
				rig.accent.addBox(
					mmdbbVec3{rx + sx*0.016, railBotY + 0.04, (z0 + z1) * 0.5},
					mmdbbVec3{0.018, 0.032, 0.065},
				)
			}
		}
	}

	// 7. IV drip pole & bedside ICU vitals monitor stand (-iv=true).
	if opts.IV {
		// IV pole rising from +X head socket.
		ivBase := mmdbbVec3{W*0.5 + 0.045, deckY - 0.06, -L*0.5 + 0.06}
		rig.darkMetal.addCylinder(
			mmdbbVec3{W*0.5 + 0.045, deckY - 0.12, -L*0.5 + 0.06},
			mmdbbVec3{W*0.5 + 0.045, deckY + 0.02, -L*0.5 + 0.06},
			0.022, 0.022, 10, true, true,
		)
		mmdbbBuildIVStand(rig, ivBase, H+1.15, "icu", rng)

		// Bedside vitals monitor mounted on an articulated pole at -X head corner.
		monBase := mmdbbVec3{-(W*0.5 + 0.055), deckY - 0.08, -L*0.5 + 0.12}
		monTop := mmdbbVec3{-(W*0.5 + 0.16), deckY + 0.56, -L*0.5 + 0.18}
		rig.metal.addCylinder(monBase, mmdbbVec3{monBase.x, monTop.y - 0.14, monBase.z}, 0.015, 0.015, 10, true, true)
		rig.darkMetal.addCylinder(mmdbbVec3{monBase.x, monTop.y - 0.14, monBase.z}, monTop, 0.013, 0.013, 10, true, true)

		yaw := 0.42
		uMon := mmdbbVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		wMon := mmdbbVec3{-math.Sin(yaw), 0.10, math.Cos(yaw)}
		wMon = mmdbbNorm(wMon)
		vMon := mmdbbNorm(mmdbbCross(wMon, uMon))
		mmdbbBuildMonitorScreen(rig, monTop, uMon, vMon, wMon, 0.34, 0.25, 0.065, opts.Lit, rng)
	}
}

func mmdbbBuildField(rig *mmdbbRig, opts mmdbbOptions, rng *mmdbbRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	matThick := 0.045
	deckY := H - matThick
	if deckY < 0.28 {
		deckY = 0.28
	}

	poleX := W * 0.47
	poleR := 0.017

	// 1. Scissor-leg folding aluminum frame (3 pairs of crossed X-legs along Z).
	legZs := []float64{-L * 0.36, 0.0, L * 0.36}
	footInset := poleX * 0.94
	for _, lz := range legZs {
		pBL := mmdbbVec3{-footInset, 0.020, lz}
		pBR := mmdbbVec3{footInset, 0.020, lz}
		pTL := mmdbbVec3{-poleX, deckY - 0.012, lz}
		pTR := mmdbbVec3{poleX, deckY - 0.012, lz}

		// Crossed tubular aluminum scissor struts.
		rig.frame.addCylinder(pBL, pTR, 0.014, 0.014, 10, true, true)
		rig.frame.addCylinder(pBR, pTL, 0.014, 0.014, 10, true, true)

		// Center pivot bolt & collar.
		pivY := (0.020 + deckY - 0.012) * 0.5
		rig.darkMetal.addCylinder(
			mmdbbVec3{0, pivY, lz - 0.024},
			mmdbbVec3{0, pivY, lz + 0.024},
			0.018, 0.018, 10, true, true,
		)

		// Upper cross-spreader bar between the side poles.
		rig.darkMetal.addCylinder(pTL, pTR, 0.011, 0.011, 8, true, true)

		// Non-slip rubber foot caps grounded at Y=0.
		for _, fx := range []float64{-footInset, footInset} {
			rig.rubber.addCylinder(
				mmdbbVec3{fx, 0, lz},
				mmdbbVec3{fx, 0.036, lz},
				0.022, 0.018, 10, true, true,
			)
		}
	}

	// Longitudinal lower stabilizer rod linking the center pivots.
	pivY := (0.020 + deckY - 0.012) * 0.5
	rig.metal.addCylinder(
		mmdbbVec3{0, pivY, legZs[0]},
		mmdbbVec3{0, pivY, legZs[2]},
		0.010, 0.010, 8, true, true,
	)

	// 2. Longitudinal stretcher carry poles with rubber handgrips at both ends.
	carryExt := 0.14
	for _, sx := range []float64{-1, 1} {
		px := sx * poleX
		rig.metal.addCylinder(
			mmdbbVec3{px, deckY, -(L*0.5 + carryExt)},
			mmdbbVec3{px, deckY, L*0.5 + carryExt},
			poleR, poleR, 10, true, true,
		)
		// Molded rubber stretcher carry handles at head and foot ends.
		for _, sz := range []float64{-1, 1} {
			zStart := sz * (L*0.5 + 0.01)
			zEnd := sz * (L*0.5 + carryExt + 0.01)
			rig.rubber.addCylinder(
				mmdbbVec3{px, deckY, zStart},
				mmdbbVec3{px, deckY, zEnd},
				poleR*1.28, poleR*1.28, 10, true, true,
			)
		}
	}

	// 3. Taut ripstop canvas sling, articulated backrest, field pillow & wool blanket.
	hingeZ, backLen, _, backV, backW := mmdbbBuildArticulatedMattress(rig, L, W, deckY, matThick, opts.Incline, "field", rng)

	// Hinged upper backrest side poles when inclined.
	if opts.Incline > 2.0 {
		for _, sx := range []float64{-1, 1} {
			px := sx * (poleX - 0.012)
			p0 := mmdbbVec3{px, deckY, hingeZ}
			p1 := mmdbbAdd(p0, mmdbbAdd(mmdbbScale(backW, -backLen), mmdbbScale(backV, 0.01)))
			rig.metal.addCylinder(p0, p1, 0.012, 0.012, 8, true, true)
		}
	}

	// 4. Lightweight fold-down tubular side safety rails (-rails=true).
	if opts.Rails {
		railTopY := deckY + 0.24
		for _, sx := range []float64{-1, 1} {
			rx := sx * (poleX + 0.022)
			z0, z1 := -L*0.30, L*0.28
			rig.metal.addCylinder(mmdbbVec3{rx, railTopY, z0}, mmdbbVec3{rx, railTopY, z1}, 0.010, 0.010, 8, true, true)
			for _, bz := range []float64{z0, (z0 + z1) * 0.5, z1} {
				rig.metal.addCylinder(mmdbbVec3{rx, deckY, bz}, mmdbbVec3{rx, railTopY, bz}, 0.0085, 0.0085, 8, true, true)
				rig.darkMetal.addBox(mmdbbVec3{sx * poleX, deckY, bz}, mmdbbVec3{0.044, 0.036, 0.038})
			}
		}
	}

	// 5. Clamp-on field IV rod & ruggedized triage vitals monitor (-iv=true).
	if opts.IV {
		ivBase := mmdbbVec3{poleX + 0.025, deckY - 0.02, -L * 0.34}
		rig.darkMetal.addBox(mmdbbVec3{poleX + 0.010, deckY, -L * 0.34}, mmdbbVec3{0.048, 0.044, 0.052})
		mmdbbBuildIVStand(rig, ivBase, H+1.05, "field", rng)

		// Ruggedized field triage monitor clamped to -X pole.
		clampPt := mmdbbVec3{-(poleX + 0.010), deckY, -L * 0.34}
		rig.darkMetal.addBox(clampPt, mmdbbVec3{0.048, 0.044, 0.052})
		monPt := mmdbbVec3{-(poleX + 0.14), deckY + 0.34, -L * 0.32}
		rig.metal.addCylinder(clampPt, monPt, 0.011, 0.011, 8, true, true)

		yaw := 0.38
		uMon := mmdbbVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		wMon := mmdbbVec3{-math.Sin(yaw), 0.12, math.Cos(yaw)}
		wMon = mmdbbNorm(wMon)
		vMon := mmdbbNorm(mmdbbCross(wMon, uMon))
		mmdbbBuildMonitorScreen(rig, monPt, uMon, vMon, wMon, 0.28, 0.21, 0.070, opts.Lit, rng)

		// Short radio telemetry antenna stub on top of the ruggedized triage unit.
		antBase := mmdbbAdd(monPt, mmdbbAdd(mmdbbScale(uMon, -0.10), mmdbbScale(vMon, 0.105)))
		antTop := mmdbbAdd(antBase, mmdbbScale(vMon, 0.13))
		rig.rubber.addCylinder(antBase, antTop, 0.006, 0.003, 6, true, true)
	}
}

func mmdbbBuild(opts mmdbbOptions) (*scenemodel.Built, mmdbbReport, error) {
	if !mmdbbValidStyle(opts.Style) {
		return nil, mmdbbReport{}, fmt.Errorf("gen mesh gurney: unsupported style %q", opts.Style)
	}
	matPreset := mmdbbResolvedMaterial(opts.Style, opts.Material)
	rig := mmdbbNewRig()
	rng := mmdbbNewRNG(opts.Seed)

	switch opts.Style {
	case "icu":
		mmdbbBuildICU(rig, opts, rng)
	case "field":
		mmdbbBuildField(rig, opts, rng)
	default:
		mmdbbBuildBiobed(rig, opts, rng)
	}

	// Ground the entire assembly cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mmdbbReport{}, errors.New("gen mesh gurney: generated empty mesh")
	}
	if math.Abs(minY) > 1e-9 {
		for _, sub := range rig.all() {
			for i := range sub.positions {
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
			}
		}
	}

	mats := mmdbbBuildMaterials(opts.Style, matPreset, opts.Lit)
	type mmdbbSlot struct {
		name string
		sub  *mmdbbSubmesh
	}
	slots := []mmdbbSlot{
		{"medbay_frame", rig.frame},
		{"medbay_metal", rig.metal},
		{"medbay_dark_metal", rig.darkMetal},
		{"medbay_rubber", rig.rubber},
		{"medbay_mattress", rig.mattress},
		{"medbay_linen", rig.linen},
		{"medbay_accent", rig.accent},
		{"medbay_glass", rig.glass},
		{"medbay_glow", rig.glow},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[sl.name],
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "medbaybed_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mmdbbReport{}, fmt.Errorf("gen mesh gurney: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mmdbbReport{
		Style:     opts.Style,
		Length:    opts.Length,
		Width:     opts.Width,
		Height:    opts.Height,
		Incline:   opts.Incline,
		Rails:     opts.Rails,
		IV:        opts.IV,
		Lit:       opts.Lit,
		Material:  matPreset,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmdbbCleanVec3(bMin),
		BoundsMax: mmdbbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmdbbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgurney-*.glb")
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

func mmdbbWriteGLB(outPath string, opts mmdbbOptions) (mmdbbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmdbbReport{}, errors.New("gen mesh gurney: output path is required")
	}

	built, rep, err := mmdbbBuild(opts)
	if err != nil {
		return mmdbbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmdbbReport{}, fmt.Errorf("gen mesh gurney: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmdbbReport{}, fmt.Errorf("gen mesh gurney: mkdir: %w", err)
	}
	if err := mmdbbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmdbbReport{}, fmt.Errorf("gen mesh gurney: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
