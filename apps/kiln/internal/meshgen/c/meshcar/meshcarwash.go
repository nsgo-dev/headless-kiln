package meshcar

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
	mcrwsStyleGantry    = "gantry"
	mcrwsStyleSelfServe = "selfserve"
	mcrwsStyleTruck     = "truck"

	mcrwsMatModern     = "modern"
	mcrwsMatRetro      = "retro"
	mcrwsMatIndustrial = "industrial"
	mcrwsMatWeathered  = "weathered"

	mcrwsDefaultStyle    = mcrwsStyleGantry
	mcrwsDefaultMaterial = mcrwsMatModern
	mcrwsDefaultLit      = true
	mcrwsDefaultSeed     = int64(1)

	mcrwsMinLength = 4.0
	mcrwsMaxLength = 28.0
	mcrwsMinWidth  = 3.0
	mcrwsMaxWidth  = 12.0
	mcrwsMinHeight = 2.5
	mcrwsMaxHeight = 9.0
)

var MeshcarwashCommand = &clikit.Command{
	Name:    "meshcarwash",
	Summary: "Generate procedural automated car wash gantry, self-serve spray bay, and commercial truck wash arch GLBs",
	Define:  mcrwsDefine,
}

type mcrwsOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mcrwsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Material    string     `json:"material"`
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

type mcrwsResult struct {
	clikit.Result
	mcrwsReport
}

func mcrwsValidStyle(s string) bool {
	switch s {
	case mcrwsStyleGantry, mcrwsStyleSelfServe, mcrwsStyleTruck:
		return true
	default:
		return false
	}
}

func mcrwsValidMaterial(m string) bool {
	switch m {
	case mcrwsMatModern, mcrwsMatRetro, mcrwsMatIndustrial, mcrwsMatWeathered:
		return true
	default:
		return false
	}
}

func mcrwsStyleDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mcrwsStyleSelfServe:
		return 6.8, 4.4, 3.4
	case mcrwsStyleTruck:
		return 14.0, 5.8, 5.2
	default:
		return 9.0, 4.6, 3.6
	}
}

func mcrwsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrwsDefaultStyle, "car wash `style`: gantry, selfserve, or truck")
	fs.Float64Var(&length, "length", 0, "wash bay or lane `length` in meters (0 uses style default; 4.0..28.0)")
	fs.Float64Var(&width, "width", 0, "wash bay or portal `width` in meters (0 uses style default; 3.0..12.0)")
	fs.Float64Var(&height, "height", 0, "portal arch or canopy `height` in meters (0 uses style default; 2.5..9.0)")
	fs.StringVar(&material, "material", mcrwsDefaultMaterial, "material `preset`: modern, retro, industrial, or weathered")
	fs.BoolVar(&lit, "lit", mcrwsDefaultLit, "enable glowing stop/go LED traffic indicators and illuminated wash-cycle signage")
	fs.Int64Var(&seed, "seed", mcrwsDefaultSeed, "deterministic PRNG `seed` for brush phase, boom angle, and fixture variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh carwash takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh carwash needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcrwsValidStyle(styleNorm) {
			return clikit.Usagef("-style must be gantry, selfserve, or truck, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mcrwsValidMaterial(matNorm) {
			return clikit.Usagef("-material must be modern, retro, industrial, or weathered, got %q", material)
		}

		defL, defW, defH := mcrwsStyleDefaultDims(styleNorm)
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if length == 0 {
			length = defL
		} else if length < mcrwsMinLength || length > mcrwsMaxLength {
			return clikit.Usagef("-length must be in [%.1f, %.1f], got %v", mcrwsMinLength, mcrwsMaxLength, length)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mcrwsMinWidth || width > mcrwsMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mcrwsMinWidth, mcrwsMaxWidth, width)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mcrwsMinHeight || height > mcrwsMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mcrwsMinHeight, mcrwsMaxHeight, height)
		}

		opts := mcrwsOptions{
			Style:    styleNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Material: matNorm,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mcrwsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrwsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcarwash"},
			mcrwsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mcrwsRNG struct {
	state uint64
}

func mcrwsNewRNG(seed int64) *mcrwsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrwsRNG{state: s}
}

func (r *mcrwsRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mcrwsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrwsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrwsTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mcrwsIdentity() mcrwsTransform {
	return mcrwsTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mcrwsTranslate(x, y, z float64) mcrwsTransform {
	t := mcrwsIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mcrwsRotX(rad float64) mcrwsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrwsTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mcrwsRotY(rad float64) mcrwsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrwsTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mcrwsRotZ(rad float64) mcrwsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrwsTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mcrwsTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mcrwsTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mcrwsTransform) then(local mcrwsTransform) mcrwsTransform {
	return mcrwsTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mcrwsTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mcrwsTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive geometry builders
// -----------------------------------------------------------------------------

type mcrwsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcrwsBuckets struct {
	housing   *mcrwsSubmesh
	steel     *mcrwsSubmesh
	stainless *mcrwsSubmesh
	bristle   *mcrwsSubmesh
	rubber    *mcrwsSubmesh
	concrete  *mcrwsSubmesh
	accent    *mcrwsSubmesh
	glass     *mcrwsSubmesh
	ledGo     *mcrwsSubmesh
	ledStop   *mcrwsSubmesh
	signage   *mcrwsSubmesh
}

func mcrwsNewBuckets() *mcrwsBuckets {
	return &mcrwsBuckets{
		housing:   &mcrwsSubmesh{},
		steel:     &mcrwsSubmesh{},
		stainless: &mcrwsSubmesh{},
		bristle:   &mcrwsSubmesh{},
		rubber:    &mcrwsSubmesh{},
		concrete:  &mcrwsSubmesh{},
		accent:    &mcrwsSubmesh{},
		glass:     &mcrwsSubmesh{},
		ledGo:     &mcrwsSubmesh{},
		ledStop:   &mcrwsSubmesh{},
		signage:   &mcrwsSubmesh{},
	}
}

func (b *mcrwsBuckets) all() []*mcrwsSubmesh {
	return []*mcrwsSubmesh{
		b.housing, b.steel, b.stainless, b.bristle, b.rubber,
		b.concrete, b.accent, b.glass, b.ledGo, b.ledStop, b.signage,
	}
}

func (s *mcrwsSubmesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (s *mcrwsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcrwsSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mcrwsSubmesh) addBox(t mcrwsTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
		u [4][2]float32
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
	}
	for _, f := range faces {
		n := t.normal(f.n[0], f.n[1], f.n[2])
		i0 := s.addVert(t.point(f.v[0][0], f.v[0][1], f.v[0][2]), n, f.u[0][0], f.u[0][1])
		i1 := s.addVert(t.point(f.v[1][0], f.v[1][1], f.v[1][2]), n, f.u[1][0], f.u[1][1])
		i2 := s.addVert(t.point(f.v[2][0], f.v[2][1], f.v[2][2]), n, f.u[2][0], f.u[2][1])
		i3 := s.addVert(t.point(f.v[3][0], f.v[3][1], f.v[3][2]), n, f.u[3][0], f.u[3][1])
		s.addQuad(i0, i1, i2, i3)
	}
}

func (s *mcrwsSubmesh) addBoxAt(cx, cy, cz, sx, sy, sz float64) {
	s.addBox(mcrwsTranslate(cx, cy, cz), sx, sy, sz)
}

func (s *mcrwsSubmesh) addCylinder(t mcrwsTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	hy := h * 0.5
	dr := rBot - rTop
	slopeLen := math.Sqrt(h*h + dr*dr)
	if slopeLen < 1e-9 {
		slopeLen = 1
	}
	ny := dr / slopeLen
	nr := h / slopeLen

	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*nr, ny, sa*nr)
		ringBot[i] = s.addVert(t.point(ca*rBot, -hy, sa*rBot), n, float32(u), 0)
		ringTop[i] = s.addVert(t.point(ca*rTop, hy, sa*rTop), n, float32(u), 1)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ringBot[i], ringBot[i+1], ringTop[i+1], ringTop[i])
	}

	if capTop && rTop > 1e-6 {
		nt := t.normal(0, 1, 0)
		center := s.addVert(t.point(0, hy, 0), nt, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = s.addVert(t.point(ca*rTop, hy, sa*rTop), nt, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, ring[i+1], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		nb := t.normal(0, -1, 0)
		center := s.addVert(t.point(0, -hy, 0), nb, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = s.addVert(t.point(ca*rBot, -hy, sa*rBot), nb, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, ring[i], ring[i+1])
		}
	}
}

func (s *mcrwsSubmesh) addTube(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var d [3]float64
		if i == 0 {
			d = mcrwsSub3(pts[1], pts[0])
		} else if i == nPts-1 {
			d = mcrwsSub3(pts[nPts-1], pts[nPts-2])
		} else {
			d1 := mcrwsNorm3(mcrwsSub3(pts[i], pts[i-1]))
			d2 := mcrwsNorm3(mcrwsSub3(pts[i+1], pts[i]))
			d = mcrwsAdd3(d1, d2)
		}
		tangents[i] = mcrwsNorm3(d)
	}

	ref := [3]float64{0, 0, 1}
	if math.Abs(mcrwsDot3(tangents[0], ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	right := mcrwsNorm3(mcrwsCross3(ref, tangents[0]))
	up := mcrwsNorm3(mcrwsCross3(tangents[0], right))

	rings := make([][]uint32, nPts)
	accum := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			accum += mcrwsLen3(mcrwsSub3(pts[i], pts[i-1]))
			right = mcrwsSub3(right, mcrwsScale3(tangents[i], mcrwsDot3(right, tangents[i])))
			if mcrwsLen3(right) < 1e-6 {
				alt := [3]float64{0, 1, 0}
				if math.Abs(mcrwsDot3(tangents[i], alt)) > 0.9 {
					alt = [3]float64{1, 0, 0}
				}
				right = mcrwsCross3(alt, tangents[i])
			}
			right = mcrwsNorm3(right)
			up = mcrwsNorm3(mcrwsCross3(tangents[i], right))
		}
		ring := make([]uint32, segs+1)
		vCoord := float32(accum / math.Max(radius*2*math.Pi, 1e-4))
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mcrwsAdd3(mcrwsScale3(right, ca), mcrwsScale3(up, sa))
			pos := mcrwsAdd3(pts[i], mcrwsScale3(dir, radius))
			ring[j] = s.addVert(
				math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])},
				math3d.Vec3{X: float32(dir[0]), Y: float32(dir[1]), Z: float32(dir[2])},
				float32(u), vCoord,
			)
		}
		rings[i] = ring
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		// Start cap
		nStart := mcrwsScale3(tangents[0], -1)
		ns := math3d.Vec3{X: float32(nStart[0]), Y: float32(nStart[1]), Z: float32(nStart[2])}
		c0 := s.addVert(math3d.Vec3{X: float32(pts[0][0]), Y: float32(pts[0][1]), Z: float32(pts[0][2])}, ns, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			p := s.positions[rings[0][j]]
			capRing[j] = s.addVert(p, ns, 0.5, 0.5)
		}
		for j := 0; j < segs; j++ {
			s.addTri(c0, capRing[j+1], capRing[j])
		}

		// End cap
		last := nPts - 1
		ne := math3d.Vec3{X: float32(tangents[last][0]), Y: float32(tangents[last][1]), Z: float32(tangents[last][2])}
		c1 := s.addVert(math3d.Vec3{X: float32(pts[last][0]), Y: float32(pts[last][1]), Z: float32(pts[last][2])}, ne, 0.5, 0.5)
		endRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			p := s.positions[rings[last][j]]
			endRing[j] = s.addVert(p, ne, 0.5, 0.5)
		}
		for j := 0; j < segs; j++ {
			s.addTri(c1, endRing[j], endRing[j+1])
		}
	}
}

func mcrwsAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcrwsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcrwsScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcrwsDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcrwsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcrwsLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcrwsNorm3(a [3]float64) [3]float64 {
	l := mcrwsLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return mcrwsScale3(a, 1.0/l)
}

// -----------------------------------------------------------------------------
// Shared car wash sub-assemblies
// -----------------------------------------------------------------------------

// mcrwsAddFloorAndGuideRails builds the concrete bay pad, drainage trench grate,
// twin steel wheel-guide rails with entry funnels, and corner safety bollards.
func mcrwsAddFloorAndGuideRails(b *mcrwsBuckets, length, width, railGauge, railHeight float64, heavy bool) {
	slabH := 0.14
	if heavy {
		slabH = 0.20
	}
	// Main concrete floor slab (two halves flanking a recessed center drain trench)
	trenchW := 0.44
	if heavy {
		trenchW = 0.68
	}
	sideSlabW := (width - trenchW) * 0.5
	for _, sign := range []float64{-1, 1} {
		cx := sign * (trenchW*0.5 + sideSlabW*0.5)
		b.concrete.addBoxAt(cx, slabH*0.5, 0, sideSlabW, slabH, length)
	}
	// Drain trench concrete floor
	b.concrete.addBoxAt(0, slabH*0.25, 0, trenchW, slabH*0.5, length)

	// Stainless steel slotted drainage grates along center trench
	grateY := slabH - 0.015
	b.stainless.addBoxAt(-trenchW*0.48, grateY, 0, 0.03, 0.03, length-0.2)
	b.stainless.addBoxAt(trenchW*0.48, grateY, 0, 0.03, 0.03, length-0.2)
	slatStep := 0.16
	numSlats := int((length - 0.4) / slatStep)
	if numSlats < 8 {
		numSlats = 8
	}
	for i := 0; i <= numSlats; i++ {
		z := -(length-0.4)*0.5 + float64(i)*((length-0.4)/float64(numSlats))
		b.stainless.addBoxAt(0, grateY, z, trenchW-0.04, 0.02, 0.045)
	}

	// Perimeter raised concrete curbs on left and right edges
	curbW := 0.18
	curbH := 0.12
	if heavy {
		curbW = 0.24
		curbH = 0.18
	}
	for _, sign := range []float64{-1, 1} {
		b.concrete.addBoxAt(sign*(width*0.5-curbW*0.5), slabH+curbH*0.5, 0, curbW, curbH, length)
	}

	// Twin steel floor wheel-guide rails
	railLen := length * 0.86
	railThick := 0.07
	if heavy {
		railThick = 0.11
	}
	for _, sign := range []float64{-1, 1} {
		rx := sign * railGauge * 0.5
		// Main vertical guide channel
		b.steel.addBoxAt(rx, slabH+railHeight*0.5, 0, railThick, railHeight, railLen)
		// Base flange bolted to slab
		b.steel.addBoxAt(rx, slabH+0.015, 0, railThick+0.12, 0.03, railLen+0.1)
		// Top tubular rub rail
		b.stainless.addCylinder(
			mcrwsTranslate(rx, slabH+railHeight, 0).then(mcrwsRotX(math.Pi*0.5)),
			railThick*0.55, railThick*0.55, railLen, 10, true, true,
		)
		// Inner rubber tire-bumper strip
		b.rubber.addBoxAt(rx-sign*(railThick*0.5+0.018), slabH+railHeight*0.52, 0, 0.036, railHeight*0.6, railLen-0.2)

		// Flared entry & exit guide funnels
		for _, zSign := range []float64{-1, 1} {
			zBase := zSign * railLen * 0.5
			flareLen := 0.52
			flareAng := -sign * zSign * 0.38
			ft := mcrwsTranslate(rx+sign*0.10, slabH+railHeight*0.5, zBase+zSign*flareLen*0.45).then(mcrwsRotY(flareAng))
			b.steel.addBox(ft, railThick, railHeight, flareLen)
		}

		// Anchor brackets along the guide rails
		numBrk := int(railLen / 1.5)
		if numBrk < 3 {
			numBrk = 3
		}
		for i := 0; i <= numBrk; i++ {
			z := -railLen*0.45 + float64(i)*(railLen*0.9/float64(numBrk))
			b.steel.addBoxAt(rx+sign*0.10, slabH+railHeight*0.3, z, 0.14, railHeight*0.55, 0.06)
		}
	}

	// Corner safety bollards (entry and exit)
	bollardR := 0.075
	bollardH := 0.92
	if heavy {
		bollardR = 0.105
		bollardH = 1.15
	}
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			bx := xSign * (width*0.5 - curbW - 0.18)
			bz := zSign * (length*0.5 - 0.35)
			// Base plate
			b.steel.addBoxAt(bx, slabH+0.015, bz, bollardR*3.0, 0.03, bollardR*3.0)
			// Yellow/accent bollard post
			b.accent.addCylinder(mcrwsTranslate(bx, slabH+bollardH*0.5, bz), bollardR, bollardR, bollardH, 12, false, true)
			// Dark rubber/steel cap ring
			b.rubber.addCylinder(mcrwsTranslate(bx, slabH+bollardH*0.82, bz), bollardR*1.06, bollardR*1.06, 0.10, 12, false, false)
		}
	}
}

// mcrwsAddBrushDrum builds a spinning bristle brush drum with a steel core shaft,
// mounting hubs, and radial bristle rings along local Y.
func mcrwsAddBrushDrum(b *mcrwsBuckets, t mcrwsTransform, drumLen, coreR, bristleR float64, rings, blades int, phase float64) {
	// Central steel shaft extending slightly beyond drum
	b.steel.addCylinder(t, coreR*0.55, coreR*0.55, drumLen+0.26, 12, true, true)
	// End hub flanges
	for _, sign := range []float64{-1, 1} {
		ht := t.then(mcrwsTranslate(0, sign*(drumLen*0.5-0.04), 0))
		b.stainless.addCylinder(ht, coreR*1.45, coreR*1.45, 0.08, 14, true, true)
	}
	// Inner drum core
	b.steel.addCylinder(t, coreR, coreR, drumLen, 14, true, true)

	// Bristle discs & radial bristle paddles
	if rings < 6 {
		rings = 6
	}
	if blades < 8 {
		blades = 8
	}
	ringH := (drumLen / float64(rings)) * 0.72
	paddleLen := bristleR - coreR
	for r := 0; r < rings; r++ {
		y := -drumLen*0.5 + (float64(r)+0.5)*(drumLen/float64(rings))
		ringPhase := phase + float64(r)*0.32
		// Dense inner bristle collar
		b.bristle.addCylinder(t.then(mcrwsTranslate(0, y, 0)), coreR+paddleLen*0.42, coreR+paddleLen*0.42, ringH*0.95, 14, true, true)
		// Radial bristle tufts/paddles
		for k := 0; k < blades; k++ {
			ang := ringPhase + float64(k)*2*math.Pi/float64(blades)
			pt := t.then(mcrwsTranslate(0, y, 0)).then(mcrwsRotY(ang)).then(mcrwsTranslate(coreR+paddleLen*0.52, 0, 0))
			b.bristle.addBox(pt, paddleLen*0.96, ringH*0.85, 0.045)
		}
	}
}

// mcrwsAddSprayManifoldArch builds a stainless steel high-pressure spray manifold arch
// spanning across X at position zPos, with angled spray nozzles arrayed around the arch.
func mcrwsAddSprayManifoldArch(b *mcrwsBuckets, zPos, halfSpan, baseY, topY, pipeR float64, nozzleCount int) {
	cornerR := math.Min(0.55, halfSpan*0.28)
	pts := make([][3]float64, 0, 14)
	pts = append(pts, [3]float64{-halfSpan, baseY, zPos})
	pts = append(pts, [3]float64{-halfSpan, topY - cornerR, zPos})
	// Left top curve
	for i := 1; i <= 4; i++ {
		ang := math.Pi - float64(i)*(math.Pi*0.5/4.0)
		pts = append(pts, [3]float64{
			-halfSpan + cornerR + math.Cos(ang)*cornerR,
			topY - cornerR + math.Sin(ang)*cornerR,
			zPos,
		})
	}
	// Right top curve
	for i := 0; i <= 4; i++ {
		ang := math.Pi*0.5 - float64(i)*(math.Pi*0.5/4.0)
		pts = append(pts, [3]float64{
			halfSpan - cornerR + math.Cos(ang)*cornerR,
			topY - cornerR + math.Sin(ang)*cornerR,
			zPos,
		})
	}
	pts = append(pts, [3]float64{halfSpan, baseY, zPos})

	b.stainless.addTube(pts, pipeR, 10, true)

	// Floor anchor flanges
	for _, sign := range []float64{-1, 1} {
		b.steel.addBoxAt(sign*halfSpan, baseY+0.025, zPos, pipeR*4.2, 0.05, pipeR*4.2)
	}

	// Side spray nozzles pointing inward toward vehicle centerline
	if nozzleCount < 4 {
		nozzleCount = 4
	}
	sideCount := nozzleCount / 2
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < sideCount; i++ {
			frac := (float64(i) + 0.5) / float64(sideCount)
			ny := baseY + 0.45 + frac*(topY-cornerR-baseY-0.55)
			nt := mcrwsTranslate(sign*(halfSpan-pipeR-0.045), ny, zPos).then(mcrwsRotZ(sign * math.Pi * 0.5))
			b.stainless.addCylinder(nt, pipeR*0.6, pipeR*0.35, 0.09, 8, true, true)
			b.accent.addCylinder(nt.then(mcrwsTranslate(0, 0.05, 0)), pipeR*0.42, pipeR*0.26, 0.03, 8, true, true)
		}
	}
	// Overhead spray nozzles pointing downward
	topNozzles := 4
	for i := 0; i < topNozzles; i++ {
		frac := (float64(i) + 0.5) / float64(topNozzles)
		nx := -(halfSpan - cornerR) + frac*2*(halfSpan-cornerR)
		nt := mcrwsTranslate(nx, topY-pipeR-0.045, zPos).then(mcrwsRotX(math.Pi))
		b.stainless.addCylinder(nt, pipeR*0.6, pipeR*0.35, 0.09, 8, true, true)
		b.accent.addCylinder(nt.then(mcrwsTranslate(0, 0.05, 0)), pipeR*0.42, pipeR*0.26, 0.03, 8, true, true)
	}
}

// mcrwsAddTrafficSignal builds a glowing STOP/GO LED traffic indicator post or head.
func mcrwsAddTrafficSignal(b *mcrwsBuckets, x, baseY, z, postH, faceYaw float64, withPost bool) {
	t := mcrwsTranslate(x, baseY, z).then(mcrwsRotY(faceYaw))
	headY := postH
	if withPost {
		b.steel.addBox(t.then(mcrwsTranslate(0, 0.02, 0)), 0.26, 0.04, 0.26)
		b.steel.addCylinder(t.then(mcrwsTranslate(0, postH*0.5, 0)), 0.045, 0.045, postH, 10, false, true)
	} else {
		headY = 0
	}

	// Signal housing box
	ht := t.then(mcrwsTranslate(0, headY, 0))
	b.steel.addBox(ht, 0.30, 0.62, 0.20)
	b.accent.addBox(ht.then(mcrwsTranslate(0, 0, -0.02)), 0.32, 0.64, 0.14)

	// Top red STOP lens + visor hood
	stopT := ht.then(mcrwsTranslate(0, 0.15, 0.105)).then(mcrwsRotX(math.Pi * 0.5))
	b.ledStop.addCylinder(stopT, 0.095, 0.095, 0.03, 14, true, true)
	b.steel.addBox(ht.then(mcrwsTranslate(0, 0.25, 0.16)), 0.24, 0.025, 0.14)

	// Bottom green GO lens + visor hood
	goT := ht.then(mcrwsTranslate(0, -0.15, 0.105)).then(mcrwsRotX(math.Pi * 0.5))
	b.ledGo.addCylinder(goT, 0.095, 0.095, 0.03, 14, true, true)
	b.steel.addBox(ht.then(mcrwsTranslate(0, -0.05, 0.16)), 0.24, 0.025, 0.14)
}

// mcrwsAddIlluminatedSign builds a backlit wash-cycle signage fascia box.
func mcrwsAddIlluminatedSign(b *mcrwsBuckets, cx, cy, cz, w, h, d float64, doubleSided bool) {
	// Outer armored sign bezel
	b.steel.addBoxAt(cx, cy, cz, w+0.08, h+0.08, d)
	// Front glowing backlit panel
	b.signage.addBoxAt(cx, cy, cz+d*0.5+0.012, w, h, 0.024)
	if doubleSided {
		b.signage.addBoxAt(cx, cy, cz-d*0.5-0.012, w, h, 0.024)
	}
	// Accent trim bars top and bottom
	b.accent.addBoxAt(cx, cy+h*0.5+0.05, cz, w+0.12, 0.04, d+0.04)
	b.accent.addBoxAt(cx, cy-h*0.5-0.05, cz, w+0.12, 0.04, d+0.04)
}

// -----------------------------------------------------------------------------
// Style 1: Automated Rollover Brush-Gantry Portal ("gantry")
// -----------------------------------------------------------------------------

func mcrwsBuildGantry(b *mcrwsBuckets, opts mcrwsOptions, rng *mcrwsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	slabH := 0.14
	railGauge := math.Min(W*0.52, 2.35)
	mcrwsAddFloorAndGuideRails(b, L, W, railGauge, 0.16, false)

	// Twin outer rollover gantry running tracks
	trackSpan := W - 0.68
	trackLen := L - 0.8
	for _, sign := range []float64{-1, 1} {
		tx := sign * trackSpan * 0.5
		b.steel.addBoxAt(tx, slabH+0.035, 0, 0.14, 0.07, trackLen)
		b.stainless.addBoxAt(tx, slabH+0.078, 0, 0.07, 0.024, trackLen)
		// End stop bumpers
		for _, zSign := range []float64{-1, 1} {
			b.accent.addBoxAt(tx, slabH+0.13, zSign*(trackLen*0.5-0.08), 0.16, 0.14, 0.12)
			b.rubber.addBoxAt(tx, slabH+0.13, zSign*(trackLen*0.5-0.16), 0.12, 0.10, 0.06)
		}
	}

	// Cable drag-chain trough along left track
	b.steel.addBoxAt(-(trackSpan*0.5 + 0.18), slabH+0.06, 0, 0.12, 0.08, trackLen*0.92)
	b.rubber.addBoxAt(-(trackSpan*0.5 + 0.18), slabH+0.11, -trackLen*0.18, 0.08, 0.06, trackLen*0.48)

	// Rollover gantry carriage position (slight deterministic offset along Z)
	gantryZ := rng.rangeF(-L*0.08, L*0.08)
	gantryDepth := math.Min(2.35, L*0.28)
	towerW := 0.56
	innerClearW := trackSpan - towerW
	beamH := 0.64
	archTopY := slabH + H

	// Armored Portal Arch Housing (left & right towers + bridge header)
	for _, sign := range []float64{-1, 1} {
		tx := sign * trackSpan * 0.5
		// Lower wheel bogie carriage riding on gantry track
		b.steel.addBoxAt(tx, slabH+0.24, gantryZ, towerW+0.08, 0.30, gantryDepth+0.28)
		for _, zSign := range []float64{-1, 1} {
			wt := mcrwsTranslate(tx, slabH+0.16, gantryZ+zSign*(gantryDepth*0.42)).then(mcrwsRotZ(math.Pi * 0.5))
			b.steel.addCylinder(wt, 0.11, 0.11, 0.12, 12, true, true)
		}

		// Main armored tower column
		towerH := H - beamH - 0.30
		towerCY := slabH + 0.38 + towerH*0.5
		b.housing.addBoxAt(tx, towerCY, gantryZ, towerW, towerH, gantryDepth)
		// Chamfered front/rear vertical armor fairings
		for _, zSign := range []float64{-1, 1} {
			b.housing.addBoxAt(tx, towerCY, gantryZ+zSign*(gantryDepth*0.5+0.05), towerW*0.78, towerH*0.94, 0.10)
			// Accent vertical safety stripe
			b.accent.addBoxAt(tx+sign*(towerW*0.5+0.015), towerCY, gantryZ+zSign*(gantryDepth*0.36), 0.03, towerH*0.85, 0.10)
		}
		// Service hatch panel + stainless latch handles on outer side
		b.stainless.addBoxAt(tx+sign*(towerW*0.5+0.018), slabH+1.25, gantryZ, 0.028, 0.95, gantryDepth*0.52)
		b.rubber.addBoxAt(tx-sign*(towerW*0.5+0.025), towerCY, gantryZ, 0.04, towerH*0.86, gantryDepth*0.82)

		// Glowing LED wash-status strip embedded in inner entry pillar
		b.ledGo.addBoxAt(tx-sign*(towerW*0.5+0.01), slabH+1.55, gantryZ-gantryDepth*0.46, 0.03, 1.35, 0.06)
	}

	// Overhead armored bridge arch housing
	bridgeCY := archTopY - beamH*0.5
	b.housing.addBoxAt(0, bridgeCY, gantryZ, trackSpan+towerW+0.10, beamH, gantryDepth+0.12)
	// Upper aerodynamic cap shroud
	b.housing.addBoxAt(0, archTopY+0.10, gantryZ, trackSpan+towerW-0.24, 0.20, gantryDepth-0.16)
	// Accent trim band around gantry crown
	b.accent.addBoxAt(0, archTopY-0.06, gantryZ, trackSpan+towerW+0.14, 0.09, gantryDepth+0.16)

	// Illuminated wash-cycle signage on entry & exit faces of gantry bridge
	signW := math.Min(innerClearW*0.86, 2.7)
	mcrwsAddIlluminatedSign(b, 0, bridgeCY, gantryZ, signW, beamH*0.58, gantryDepth+0.14, true)

	// Spinning Vertical Side Bristle Brush Drums
	brushPhase := rng.rangeF(0, 2*math.Pi)
	vBrushH := math.Min(H-beamH-0.55, 2.25)
	vBrushCY := slabH + 0.38 + vBrushH*0.5
	for _, sign := range []float64{-1, 1} {
		bx := sign * (innerClearW*0.5 - 0.52)
		bz := gantryZ - gantryDepth*0.14
		// Overhead pivoting pantograph suspension arm
		b.steel.addBoxAt(sign*(innerClearW*0.5-0.25), archTopY-beamH-0.14, bz, 0.56, 0.12, 0.16)
		b.steel.addCylinder(mcrwsTranslate(bx, archTopY-beamH-0.28, bz), 0.13, 0.13, 0.26, 12, true, true)
		// Bristle drum
		mcrwsAddBrushDrum(b, mcrwsTranslate(bx, vBrushCY, bz), vBrushH, 0.10, 0.42, 12, 10, brushPhase+sign*0.7)
	}

	// Horizontal Top Roof Roller Brush
	hBrushLen := math.Max(1.6, innerClearW-0.56)
	hBrushY := archTopY - beamH - 0.54
	hBrushZ := gantryZ + gantryDepth*0.16
	hTransform := mcrwsTranslate(0, hBrushY, hBrushZ).then(mcrwsRotZ(math.Pi * 0.5))
	mcrwsAddBrushDrum(b, hTransform, hBrushLen, 0.09, 0.36, 14, 10, brushPhase*1.3)
	// Lift carriage side rails for horizontal brush
	for _, sign := range []float64{-1, 1} {
		b.steel.addBoxAt(sign*(hBrushLen*0.5+0.12), hBrushY+0.24, hBrushZ, 0.10, 0.56, 0.16)
		b.stainless.addCylinder(mcrwsTranslate(sign*(hBrushLen*0.5+0.12), hBrushY, hBrushZ).then(mcrwsRotZ(math.Pi*0.5)), 0.12, 0.12, 0.14, 12, true, true)
	}

	// Top Drying Blower Nozzle & Twin Roof Turbine Fans
	blowerZ := gantryZ + gantryDepth*0.5 + 0.34
	blowerW := innerClearW * 0.84
	// Main drying plenum duct
	b.housing.addBoxAt(0, archTopY-beamH+0.14, blowerZ, blowerW, 0.36, 0.48)
	// Tapered stainless air-knife discharge nozzle pointing downward
	b.stainless.addBoxAt(0, archTopY-beamH-0.14, blowerZ, blowerW*0.92, 0.22, 0.24)
	b.rubber.addBoxAt(0, archTopY-beamH-0.27, blowerZ, blowerW*0.94, 0.05, 0.26)
	// Twin turbine blower intake drums on top of the gantry
	for _, sign := range []float64{-1, 1} {
		tx := sign * blowerW * 0.28
		b.housing.addCylinder(mcrwsTranslate(tx, archTopY+0.34, blowerZ-0.06).then(mcrwsRotZ(math.Pi*0.5)), 0.28, 0.28, 0.38, 16, true, true)
		b.stainless.addCylinder(mcrwsTranslate(tx+sign*0.21, archTopY+0.34, blowerZ-0.06).then(mcrwsRotZ(math.Pi*0.5)), 0.19, 0.19, 0.06, 14, true, true)
	}

	// Side Stainless High-Pressure Spray Manifold Arches (entry pre-soak & exit rinse)
	archHalfSpan := innerClearW*0.5 + 0.08
	archPipeTopY := slabH + H - 0.52
	mcrwsAddSprayManifoldArch(b, -L*0.30, archHalfSpan, slabH, archPipeTopY, 0.042, 8)
	mcrwsAddSprayManifoldArch(b, L*0.32, archHalfSpan, slabH, archPipeTopY, 0.042, 8)

	// Side chemical/water pump manifold cabinet
	cabX := W*0.5 - 0.42
	b.housing.addBoxAt(cabX, slabH+0.68, -L*0.30, 0.44, 1.36, 0.72)
	b.stainless.addBoxAt(cabX-0.23, slabH+0.88, -L*0.30, 0.03, 0.55, 0.48)
	b.glass.addBoxAt(cabX-0.245, slabH+1.02, -L*0.30, 0.015, 0.24, 0.34)

	// Glowing Stop/Go LED Traffic Indicator at entry & exit
	mcrwsAddTrafficSignal(b, -(W*0.5 - 0.42), slabH, -L*0.44, 2.05, math.Pi, true)
	mcrwsAddTrafficSignal(b, -(W*0.5 - 0.42), slabH, L*0.44, 2.05, 0, true)
}

// -----------------------------------------------------------------------------
// Style 2: Coin-Operated Self-Serve Wand Spray Bay ("selfserve")
// -----------------------------------------------------------------------------

func mcrwsBuildSelfServe(b *mcrwsBuckets, opts mcrwsOptions, rng *mcrwsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	slabH := 0.14
	railGauge := math.Min(W*0.50, 2.20)
	mcrwsAddFloorAndGuideRails(b, L, W, railGauge, 0.12, false)

	// Bay side walls: lower concrete stem wall + steel columns + translucent splash glazing
	wallX := W*0.5 - 0.14
	stemH := 1.05
	roofY := slabH + H
	colCount := 4
	for _, sign := range []float64{-1, 1} {
		wx := sign * wallX
		// Concrete lower splash wall
		b.concrete.addBoxAt(wx, slabH+stemH*0.5, 0, 0.18, stemH, L-0.3)
		// Top steel sill cap on stem wall
		b.steel.addBoxAt(wx, slabH+stemH+0.03, 0, 0.21, 0.06, L-0.26)
		// Vertical structural steel H-columns
		for i := 0; i < colCount; i++ {
			z := -(L-0.5)*0.5 + float64(i)*((L-0.5)/float64(colCount-1))
			b.steel.addBoxAt(wx, slabH+H*0.5, z, 0.18, H, 0.18)
		}
		// Translucent polycarbonate splash divider panels between columns
		panelH := H - stemH - 0.65
		panelCY := slabH + stemH + 0.06 + panelH*0.5
		for i := 0; i < colCount-1; i++ {
			z0 := -(L-0.5)*0.5 + float64(i)*((L-0.5)/float64(colCount-1))
			z1 := -(L-0.5)*0.5 + float64(i+1)*((L-0.5)/float64(colCount-1))
			b.glass.addBoxAt(wx, panelCY, (z0+z1)*0.5, 0.035, panelH, (z1-z0)-0.20)
		}
		// Top longitudinal steel roof beam
		b.steel.addBoxAt(wx, roofY-0.20, 0, 0.22, 0.26, L)
	}

	// Overhead canopy roof & fascia header
	fasciaH := 0.46
	b.housing.addBoxAt(0, roofY-fasciaH*0.5+0.06, 0, W+0.12, fasciaH, L+0.12)
	b.accent.addBoxAt(0, roofY-fasciaH+0.04, 0, W+0.16, 0.08, L+0.16)
	// Interior steel roof purlins
	for i := 0; i < 5; i++ {
		z := -L*0.4 + float64(i)*(L*0.8/4.0)
		b.steel.addBoxAt(0, roofY-fasciaH-0.06, z, W-0.4, 0.10, 0.10)
	}
	// Overhead bay LED ceiling light bars
	for _, sign := range []float64{-1, 1} {
		b.signage.addBoxAt(sign*W*0.24, roofY-fasciaH-0.12, 0, 0.18, 0.04, L*0.62)
	}

	// Illuminated bay header wash-cycle signage on entry & exit fascia
	mcrwsAddIlluminatedSign(b, 0, roofY-fasciaH*0.42, 0, math.Min(W*0.76, 3.2), fasciaH*0.62, L+0.14, true)

	// Overhead 360-degree Swivel Boom Assembly
	boomPivotY := roofY - fasciaH - 0.18
	// Central ceiling rotary swivel hub
	b.steel.addBoxAt(0, boomPivotY+0.08, 0, 0.42, 0.10, 0.42)
	b.stainless.addCylinder(mcrwsTranslate(0, boomPivotY-0.12, 0), 0.08, 0.08, 0.30, 14, true, true)

	// Primary high-pressure spray wand boom arm
	boomYaw := rng.rangeF(-0.65, 0.55)
	boomLen := math.Min(W*0.42, 1.75)
	boomEnd := [3]float64{math.Cos(boomYaw) * boomLen, boomPivotY - 0.24, math.Sin(boomYaw) * boomLen}
	boomPts := [][3]float64{
		{0, boomPivotY - 0.12, 0},
		{math.Cos(boomYaw) * 0.25, boomPivotY - 0.20, math.Sin(boomYaw) * 0.25},
		boomEnd,
		{boomEnd[0], boomEnd[1] - 0.16, boomEnd[2]},
	}
	b.stainless.addTube(boomPts, 0.028, 10, true)

	// Secondary foam-brush boom arm (offset vertically and rotated)
	foamYaw := boomYaw + 2.35
	foamLen := boomLen * 0.85
	foamEnd := [3]float64{math.Cos(foamYaw) * foamLen, boomPivotY - 0.36, math.Sin(foamYaw) * foamLen}
	foamPts := [][3]float64{
		{0, boomPivotY - 0.24, 0},
		{math.Cos(foamYaw) * 0.22, boomPivotY - 0.32, math.Sin(foamYaw) * 0.22},
		foamEnd,
		{foamEnd[0], foamEnd[1] - 0.14, foamEnd[2]},
	}
	b.stainless.addTube(foamPts, 0.024, 10, true)

	// Draped high-pressure rubber hose from primary boom tip to wall wand holster
	holsterX := -(wallX - 0.22)
	holsterY := slabH + 1.15
	holsterZ := 0.65
	hosePts := make([][3]float64, 0, 9)
	startHose := [3]float64{boomEnd[0], boomEnd[1] - 0.16, boomEnd[2]}
	endHose := [3]float64{holsterX, holsterY + 0.12, holsterZ}
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		sag := math.Sin(t*math.Pi) * 0.72
		hosePts = append(hosePts, [3]float64{
			startHose[0] + (endHose[0]-startHose[0])*t,
			startHose[1] + (endHose[1]-startHose[1])*t - sag,
			startHose[2] + (endHose[2]-startHose[2])*t,
		})
	}
	b.rubber.addTube(hosePts, 0.018, 8, true)

	// Wall-mounted stainless spray wand holster & high-pressure trigger lance
	b.stainless.addCylinder(mcrwsTranslate(holsterX, holsterY-0.18, holsterZ).then(mcrwsRotX(0.18)), 0.055, 0.065, 0.56, 12, true, false)
	// Spray gun handle + trigger guard + stainless lance
	b.rubber.addBoxAt(holsterX+0.02, holsterY+0.18, holsterZ-0.04, 0.06, 0.18, 0.12)
	b.stainless.addCylinder(mcrwsTranslate(holsterX+0.02, holsterY-0.14, holsterZ-0.02).then(mcrwsRotX(0.18)), 0.016, 0.014, 0.85, 8, true, true)
	b.accent.addBoxAt(holsterX+0.02, holsterY+0.22, holsterZ-0.10, 0.05, 0.08, 0.06)

	// Foam brush holder trough & foam brush wand with bristle head on right wall
	brushWallX := wallX - 0.22
	brushZ := -0.45
	b.stainless.addBoxAt(brushWallX, slabH+0.92, brushZ, 0.20, 0.32, 0.34)
	b.stainless.addCylinder(mcrwsTranslate(brushWallX-0.02, slabH+1.45, brushZ).then(mcrwsRotZ(0.14)), 0.018, 0.018, 1.15, 8, true, true)
	b.bristle.addBoxAt(brushWallX-0.02, slabH+0.98, brushZ, 0.14, 0.12, 0.24)
	// Draped hose to foam brush
	foamHosePts := make([][3]float64, 0, 7)
	fStart := [3]float64{foamEnd[0], foamEnd[1] - 0.14, foamEnd[2]}
	fEnd := [3]float64{brushWallX - 0.06, slabH + 1.96, brushZ}
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		sag := math.Sin(t*math.Pi) * 0.55
		foamHosePts = append(foamHosePts, [3]float64{
			fStart[0] + (fEnd[0]-fStart[0])*t,
			fStart[1] + (fEnd[1]-fStart[1])*t - sag,
			fStart[2] + (fEnd[2]-fStart[2])*t,
		})
	}
	b.rubber.addTube(foamHosePts, 0.016, 8, true)

	// Coin Meter Box & Rotary Wash-Cycle Selector Console (left bay wall)
	meterX := -(wallX - 0.24)
	meterY := slabH + 1.38
	meterZ := -0.55
	// Armored security surround box
	b.steel.addBoxAt(meterX-0.04, meterY, meterZ, 0.24, 0.68, 0.50)
	// Stainless faceplate
	b.stainless.addBoxAt(meterX+0.085, meterY, meterZ, 0.024, 0.62, 0.44)
	// Rotary wash-cycle selector dial
	b.accent.addCylinder(mcrwsTranslate(meterX+0.115, meterY-0.12, meterZ+0.09).then(mcrwsRotZ(math.Pi*0.5)), 0.055, 0.048, 0.05, 12, true, true)
	// Coin slot & bill validator bezel
	b.steel.addBoxAt(meterX+0.105, meterY-0.10, meterZ-0.10, 0.03, 0.18, 0.12)
	// Glowing digital timer LED readout & instruction lightbox
	b.ledGo.addBoxAt(meterX+0.105, meterY+0.16, meterZ-0.08, 0.02, 0.09, 0.16)
	b.signage.addBoxAt(meterX+0.105, meterY+0.16, meterZ+0.10, 0.02, 0.12, 0.14)

	// Side stainless high-pressure manifold piping feeding the swivel boom
	pipePts := [][3]float64{
		{meterX - 0.04, slabH + 0.15, meterZ - 0.35},
		{meterX - 0.04, boomPivotY + 0.04, meterZ - 0.35},
		{0, boomPivotY + 0.04, 0},
	}
	b.stainless.addTube(pipePts, 0.026, 8, true)

	// Floor-mat wall clamps along right wall
	for i := 0; i < 4; i++ {
		mz := 0.35 + float64(i)*0.42
		b.stainless.addBoxAt(wallX-0.12, slabH+1.22, mz, 0.06, 0.14, 0.08)
		b.accent.addBoxAt(wallX-0.16, slabH+1.26, mz, 0.04, 0.06, 0.06)
	}

	// Entry height-clearance bar & Stop/Go bay status indicator
	barY := roofY - fasciaH - 0.34
	b.accent.addCylinder(mcrwsTranslate(0, barY, -L*0.48).then(mcrwsRotZ(math.Pi*0.5)), 0.055, 0.055, W-0.95, 12, true, true)
	for _, sign := range []float64{-1, 1} {
		b.steel.addCylinder(mcrwsTranslate(sign*(W*0.5-0.75), barY+0.20, -L*0.48), 0.012, 0.012, 0.34, 6, true, true)
	}
	mcrwsAddTrafficSignal(b, -(wallX - 0.18), slabH+2.15, -L*0.5-0.12, 0, math.Pi, false)
}

// -----------------------------------------------------------------------------
// Style 3: Commercial Truck/Bus High-Pressure Arch Wash Frame ("truck")
// -----------------------------------------------------------------------------

func mcrwsBuildTruck(b *mcrwsBuckets, opts mcrwsOptions, rng *mcrwsRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	slabH := 0.20
	railGauge := math.Min(W*0.54, 3.05)
	mcrwsAddFloorAndGuideRails(b, L, W, railGauge, 0.24, true)

	frameTopY := slabH + H
	colX := W*0.5 - 0.42
	archSpan := colX - 0.32

	// Heavy-duty structural steel portal frame (3 bays along Z)
	portalZs := []float64{-L * 0.28, 0, L * 0.28}
	for _, pz := range portalZs {
		for _, sign := range []float64{-1, 1} {
			cx := sign * colX
			// Footing plate
			b.steel.addBoxAt(cx, slabH+0.03, pz, 0.46, 0.06, 0.46)
			// Heavy H-column
			b.steel.addBoxAt(cx, slabH+H*0.5, pz, 0.26, H, 0.26)
			// Diagonal knee brace
			bt := mcrwsTranslate(cx-sign*0.36, frameTopY-0.72, pz).then(mcrwsRotZ(-sign * math.Pi * 0.25))
			b.steel.addBox(bt, 0.14, 0.96, 0.14)
		}
		// Overhead roof truss girder
		b.steel.addBoxAt(0, frameTopY-0.28, pz, W-0.46, 0.44, 0.28)
	}

	// Longitudinal roof stringers & catwalk grating
	for _, sign := range []float64{-1, 1} {
		b.steel.addBoxAt(sign*colX, frameTopY-0.28, 0, 0.22, 0.34, L*0.64)
		// Armored side cladding cowling around central wash zone
		b.housing.addBoxAt(sign*(colX+0.12), slabH+H*0.56, 0, 0.20, H*0.72, L*0.58)
		b.accent.addBoxAt(sign*(colX+0.23), slabH+H*0.56, 0, 0.03, 0.24, L*0.56)
	}
	// Overhead armored fascia shroud & illuminated commercial signage
	b.housing.addBoxAt(0, frameTopY-0.18, -L*0.28, W-0.16, 0.68, 0.56)
	b.housing.addBoxAt(0, frameTopY-0.18, L*0.28, W-0.16, 0.68, 0.56)
	mcrwsAddIlluminatedSign(b, 0, frameTopY-0.16, -L*0.28, math.Min(W*0.72, 4.0), 0.44, 0.60, true)
	mcrwsAddIlluminatedSign(b, 0, frameTopY-0.16, L*0.28, math.Min(W*0.72, 4.0), 0.44, 0.60, true)

	// Top maintenance catwalk & handrails
	b.stainless.addBoxAt(0, frameTopY+0.04, 0, 0.92, 0.05, L*0.58)
	for _, sign := range []float64{-1, 1} {
		b.steel.addBoxAt(sign*0.44, frameTopY+0.96, 0, 0.04, 0.04, L*0.58)
		b.steel.addBoxAt(sign*0.44, frameTopY+0.52, 0, 0.04, 0.04, L*0.58)
		for i := 0; i < 4; i++ {
			z := -L*0.26 + float64(i)*(L*0.52/3.0)
			b.steel.addBoxAt(sign*0.44, frameTopY+0.50, z, 0.04, 0.96, 0.04)
		}
	}

	// Side maintenance access ladder on right rear column
	ladX := colX + 0.34
	ladZ := L * 0.28
	for _, dz := range []float64{-0.20, 0.20} {
		b.steel.addCylinder(mcrwsTranslate(ladX, slabH+H*0.5+0.25, ladZ+dz), 0.022, 0.022, H+0.5, 8, true, true)
	}
	numRungs := int(H / 0.34)
	for i := 1; i <= numRungs; i++ {
		ry := slabH + float64(i)*0.34
		if ry > frameTopY+0.2 {
			break
		}
		b.stainless.addCylinder(mcrwsTranslate(ladX, ry, ladZ).then(mcrwsRotX(math.Pi*0.5)), 0.015, 0.015, 0.40, 8, true, true)
	}

	// Triple Stainless High-Pressure Spray Manifold Arches (pre-wash, spinner, final rinse)
	archZs := []float64{-L * 0.34, -L * 0.08, L * 0.18}
	for _, az := range archZs {
		mcrwsAddSprayManifoldArch(b, az, archSpan, slabH, frameTopY-0.56, 0.055, 12)
	}

	// Tall Commercial Vertical Bristle Brush Drums on hydraulic swing arms
	brushPhase := rng.rangeF(0, 2*math.Pi)
	vBrushH := math.Min(H-1.15, 3.65)
	vBrushCY := slabH + 0.45 + vBrushH*0.5
	for _, sign := range []float64{-1, 1} {
		bx := sign * (archSpan - 0.56)
		bz := L * 0.04
		b.steel.addBoxAt(sign*(colX-0.38), frameTopY-0.62, bz, 0.78, 0.16, 0.22)
		b.steel.addCylinder(mcrwsTranslate(bx, frameTopY-0.82, bz), 0.16, 0.16, 0.32, 12, true, true)
		mcrwsAddBrushDrum(b, mcrwsTranslate(bx, vBrushCY, bz), vBrushH, 0.12, 0.48, 16, 12, brushPhase+sign*0.6)
	}

	// Commercial Overhead 3-Turbine Drying Blower Bank & Rubber Splash Curtains
	dryZ := L * 0.32
	dryW := archSpan * 1.75
	b.housing.addBoxAt(0, frameTopY-0.66, dryZ, dryW, 0.44, 0.62)
	b.stainless.addBoxAt(0, frameTopY-0.98, dryZ, dryW*0.92, 0.24, 0.30)
	for i := -1; i <= 1; i++ {
		tx := float64(i) * (dryW * 0.30)
		b.housing.addCylinder(mcrwsTranslate(tx, frameTopY+0.22, dryZ).then(mcrwsRotZ(math.Pi*0.5)), 0.32, 0.32, 0.44, 16, true, true)
		b.stainless.addCylinder(mcrwsTranslate(tx, frameTopY+0.22, dryZ+0.24).then(mcrwsRotX(math.Pi*0.5)), 0.22, 0.22, 0.08, 14, true, true)
	}
	// Side rubber splash curtains hanging inside exit portal
	for _, sign := range []float64{-1, 1} {
		b.rubber.addBoxAt(sign*(archSpan-0.12), slabH+H*0.42, L*0.28, 0.05, H*0.76, 0.72)
	}

	// Side Pump Skid & Twin Vertical Chemical Tanks (outside left portal)
	skidX := -(W*0.5 - 0.34)
	skidZ := -L * 0.14
	b.steel.addBoxAt(skidX, slabH+0.08, skidZ, 0.56, 0.16, 2.20)
	for _, dz := range []float64{-0.52, 0.52} {
		b.housing.addCylinder(mcrwsTranslate(skidX, slabH+0.96, skidZ+dz), 0.24, 0.24, 1.56, 14, true, true)
		b.accent.addCylinder(mcrwsTranslate(skidX, slabH+1.24, skidZ+dz), 0.248, 0.248, 0.16, 14, false, false)
	}
	// Booster pump manifold & sight gauge
	b.stainless.addCylinder(mcrwsTranslate(skidX, slabH+0.42, skidZ).then(mcrwsRotX(math.Pi*0.5)), 0.14, 0.14, 0.48, 12, true, true)
	b.glass.addCylinder(mcrwsTranslate(skidX+0.25, slabH+1.05, skidZ-0.52), 0.03, 0.03, 0.65, 8, true, true)

	// Cab-Eye-Level Stop/Go Traffic Signal Trees + Top Clearance Warning Beacons
	mcrwsAddTrafficSignal(b, -(W*0.5 - 0.48), slabH, -L*0.46, 2.65, math.Pi, true)
	mcrwsAddTrafficSignal(b, -(W*0.5 - 0.48), slabH, L*0.46, 2.65, 0, true)
	for _, sign := range []float64{-1, 1} {
		b.ledStop.addCylinder(mcrwsTranslate(sign*(W*0.42), frameTopY+0.26, -L*0.28), 0.09, 0.09, 0.18, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// Material palettes & scene assembly
// -----------------------------------------------------------------------------

type mcrwsPalette struct {
	housing    [3]float32
	housingR   float32
	housingM   float32
	steel      [3]float32
	steelR     float32
	steelM     float32
	stainless  [3]float32
	stainlessR float32
	stainlessM float32
	bristle    [3]float32
	rubber     [3]float32
	concrete   [3]float32
	accent     [3]float32
	glass      [3]float32
	ledGoCol   [3]float32
	ledGoEm    math3d.Vec3
	ledStopCol [3]float32
	ledStopEm  math3d.Vec3
	signCol    [3]float32
	signEm     math3d.Vec3
}

func mcrwsMaterialPalette(preset string, lit bool) mcrwsPalette {
	p := mcrwsPalette{
		housing:    [3]float32{0.12, 0.42, 0.78},
		housingR:   0.32,
		housingM:   0.35,
		steel:      [3]float32{0.20, 0.22, 0.25},
		steelR:     0.46,
		steelM:     0.82,
		stainless:  [3]float32{0.78, 0.81, 0.84},
		stainlessR: 0.22,
		stainlessM: 0.94,
		bristle:    [3]float32{0.08, 0.56, 0.86},
		rubber:     [3]float32{0.10, 0.10, 0.11},
		concrete:   [3]float32{0.50, 0.51, 0.50},
		accent:     [3]float32{0.94, 0.72, 0.08},
		glass:      [3]float32{0.68, 0.82, 0.88},
		ledGoCol:   [3]float32{0.08, 0.28, 0.12},
		ledStopCol: [3]float32{0.34, 0.08, 0.08},
		signCol:    [3]float32{0.72, 0.76, 0.80},
	}

	switch preset {
	case mcrwsMatRetro:
		p.housing = [3]float32{0.14, 0.58, 0.56}
		p.housingR = 0.26
		p.housingM = 0.28
		p.steel = [3]float32{0.26, 0.27, 0.28}
		p.bristle = [3]float32{0.82, 0.20, 0.18}
		p.accent = [3]float32{0.92, 0.86, 0.72}
		p.concrete = [3]float32{0.56, 0.54, 0.50}
	case mcrwsMatIndustrial:
		p.housing = [3]float32{0.24, 0.28, 0.32}
		p.housingR = 0.48
		p.housingM = 0.65
		p.steel = [3]float32{0.15, 0.16, 0.18}
		p.stainless = [3]float32{0.68, 0.71, 0.74}
		p.stainlessR = 0.30
		p.bristle = [3]float32{0.86, 0.38, 0.08}
		p.accent = [3]float32{0.95, 0.68, 0.06}
		p.concrete = [3]float32{0.44, 0.45, 0.44}
	case mcrwsMatWeathered:
		p.housing = [3]float32{0.30, 0.40, 0.48}
		p.housingR = 0.68
		p.housingM = 0.30
		p.steel = [3]float32{0.28, 0.24, 0.22}
		p.steelR = 0.66
		p.steelM = 0.68
		p.stainless = [3]float32{0.58, 0.60, 0.61}
		p.stainlessR = 0.44
		p.stainlessM = 0.78
		p.bristle = [3]float32{0.26, 0.42, 0.52}
		p.accent = [3]float32{0.72, 0.54, 0.18}
		p.concrete = [3]float32{0.42, 0.41, 0.39}
	}

	if lit {
		p.ledGoCol = [3]float32{0.12, 0.96, 0.36}
		p.ledGoEm = math3d.Vec3{X: 0.24, Y: 2.40, Z: 0.65}
		p.ledStopCol = [3]float32{0.98, 0.14, 0.10}
		p.ledStopEm = math3d.Vec3{X: 2.50, Y: 0.22, Z: 0.14}
		p.signCol = [3]float32{0.96, 0.98, 1.00}
		p.signEm = math3d.Vec3{X: 1.55, Y: 1.75, Z: 1.95}
		if preset == mcrwsMatRetro {
			p.signEm = math3d.Vec3{X: 1.95, Y: 1.58, Z: 0.92}
		}
	}
	return p
}

func mcrwsBuildScene(opts mcrwsOptions) (*scenemodel.Built, mcrwsReport, error) {
	b := mcrwsNewBuckets()
	rng := mcrwsNewRNG(opts.Seed)

	switch opts.Style {
	case mcrwsStyleGantry:
		mcrwsBuildGantry(b, opts, rng)
	case mcrwsStyleSelfServe:
		mcrwsBuildSelfServe(b, opts, rng)
	case mcrwsStyleTruck:
		mcrwsBuildTruck(b, opts, rng)
	default:
		return nil, mcrwsReport{}, fmt.Errorf("gen mesh carwash: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mcrwsMaterialPalette(opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mcrwsSpecMat struct {
		mesh *mcrwsSubmesh
		mat  scenemodel.Material
	}
	specs := []mcrwsSpecMat{
		{b.housing, makeMat("carwash_portal_housing", pal.housing, pal.housingR, pal.housingM, math3d.Vec3{})},
		{b.steel, makeMat("carwash_structural_steel", pal.steel, pal.steelR, pal.steelM, math3d.Vec3{})},
		{b.stainless, makeMat("carwash_stainless_manifold", pal.stainless, pal.stainlessR, pal.stainlessM, math3d.Vec3{})},
		{b.bristle, makeMat("carwash_brush_bristle", pal.bristle, 0.86, 0.02, math3d.Vec3{})},
		{b.rubber, makeMat("carwash_rubber_hose", pal.rubber, 0.84, 0.03, math3d.Vec3{})},
		{b.concrete, makeMat("carwash_concrete_bay", pal.concrete, 0.88, 0.03, math3d.Vec3{})},
		{b.accent, makeMat("carwash_safety_accent", pal.accent, 0.36, 0.18, math3d.Vec3{})},
		{b.glass, makeMat("carwash_splash_glazing", pal.glass, 0.12, 0.06, math3d.Vec3{})},
		{b.ledGo, makeMat("carwash_led_go", pal.ledGoCol, 0.16, 0.05, pal.ledGoEm)},
		{b.ledStop, makeMat("carwash_led_stop", pal.ledStopCol, 0.16, 0.05, pal.ledStopEm)},
		{b.signage, makeMat("carwash_cycle_signage", pal.signCol, 0.22, 0.04, pal.signEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		matNames = append(matNames, s.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("car_wash")
	if err := root.AddChild(node); err != nil {
		return nil, mcrwsReport{}, fmt.Errorf("gen mesh carwash: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"car_wash": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "car_wash",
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

	rep := mcrwsReport{
		Style:       opts.Style,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Material:    opts.Material,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcrwsCleanVec3(bMin),
		BoundsMax:   mcrwsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrwsWriteGLB(outPath string, opts mcrwsOptions) (mcrwsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrwsReport{}, errors.New("gen mesh carwash: output path is required")
	}
	built, rep, err := mcrwsBuildScene(opts)
	if err != nil {
		return mcrwsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrwsReport{}, fmt.Errorf("gen mesh carwash: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrwsReport{}, fmt.Errorf("gen mesh carwash: mkdir: %w", err)
	}
	if err := mcrwsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrwsReport{}, fmt.Errorf("gen mesh carwash: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcrwsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcarwash-*.tmp")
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

func mcrwsCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
