package meshpi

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
	mpnbpStyleClassic = "classic"
	mpnbpStyleModern  = "modern"
	mpnbpStyleVintage = "vintage"

	mpnbpMatPainted = "painted"
	mpnbpMatCyber   = "cyber"
	mpnbpMatWood    = "wood"
	mpnbpMatChrome  = "chrome"

	mpnbpDefaultStyle    = mpnbpStyleClassic
	mpnbpDefaultMaterial = ""
	mpnbpDefaultLit      = true
	mpnbpDefaultSeed     = int64(1)

	mpnbpMinLength = 0.90
	mpnbpMaxLength = 2.20
	mpnbpMinWidth  = 0.42
	mpnbpMaxWidth  = 1.10
	mpnbpMinHeight = 1.30
	mpnbpMaxHeight = 2.60
)

// mpnbpCommand builds the classic, modern and vintage styles of kiln gen mesh pinball, the models kiln gen mesh pinballprop made before it was merged into pinball.
var mpnbpCommand = &clikit.Command{
	Name:   "meshpinball",
	Define: mpnbpDefine,
}

type mpnbpOptions struct {
	Style    string
	Material string
	Length   float64
	Width    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mpnbpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpnbpResult struct {
	clikit.Result
	mpnbpReport
}

func mpnbpValidStyle(s string) bool {
	switch s {
	case mpnbpStyleClassic, mpnbpStyleModern, mpnbpStyleVintage:
		return true
	default:
		return false
	}
}

func mpnbpValidMaterial(m string) bool {
	switch m {
	case mpnbpMatPainted, mpnbpMatCyber, mpnbpMatWood, mpnbpMatChrome:
		return true
	default:
		return false
	}
}

func mpnbpStyleDefaults(style string) (length, width, height float64, mat string) {
	switch style {
	case mpnbpStyleModern:
		return 1.36, 0.66, 1.92, mpnbpMatCyber
	case mpnbpStyleVintage:
		return 1.24, 0.54, 1.74, mpnbpMatWood
	default:
		return 1.32, 0.56, 1.88, mpnbpMatPainted
	}
}

func mpnbpResolveOptions(opts mpnbpOptions) (mpnbpOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mpnbpDefaultStyle
	}
	if !mpnbpValidStyle(style) {
		return mpnbpOptions{}, fmt.Errorf("-style must be classic, modern, or vintage, got %q", opts.Style)
	}
	defLen, defWid, defHgt, defMat := mpnbpStyleDefaults(style)

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = defMat
	} else if !mpnbpValidMaterial(mat) {
		return mpnbpOptions{}, fmt.Errorf("-material must be painted, cyber, wood, or chrome, got %q", opts.Material)
	}

	length := opts.Length
	if length == 0 {
		length = defLen
	} else if math.IsNaN(length) || math.IsInf(length, 0) || length < mpnbpMinLength || length > mpnbpMaxLength {
		return mpnbpOptions{}, fmt.Errorf("-length must be 0 (style default) or in [%.2f, %.2f], got %v", mpnbpMinLength, mpnbpMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = defWid
	} else if math.IsNaN(width) || math.IsInf(width, 0) || width < mpnbpMinWidth || width > mpnbpMaxWidth {
		return mpnbpOptions{}, fmt.Errorf("-width must be 0 (style default) or in [%.2f, %.2f], got %v", mpnbpMinWidth, mpnbpMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = defHgt
	} else if math.IsNaN(height) || math.IsInf(height, 0) || height < mpnbpMinHeight || height > mpnbpMaxHeight {
		return mpnbpOptions{}, fmt.Errorf("-height must be 0 (style default) or in [%.2f, %.2f], got %v", mpnbpMinHeight, mpnbpMaxHeight, opts.Height)
	}

	return mpnbpOptions{
		Style:    style,
		Material: mat,
		Length:   length,
		Width:    width,
		Height:   height,
		Lit:      opts.Lit,
		Seed:     opts.Seed,
	}, nil
}

func mpnbpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		length   float64
		width    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpnbpDefaultStyle, "pinball cabinet `style`: classic, modern, or vintage")
	fs.StringVar(&material, "material", mpnbpDefaultMaterial, "cabinet `material` preset: painted, cyber, wood, or chrome (empty uses style default)")
	fs.Float64Var(&length, "length", 0, "cabinet `length` in meters (0 uses style default; custom 0.90..2.20)")
	fs.Float64Var(&width, "width", 0, "cabinet `width` in meters (0 uses style default; custom 0.42..1.10)")
	fs.Float64Var(&height, "height", 0, "overall backbox `height` in meters (0 uses style default; custom 1.30..2.60)")
	fs.BoolVar(&lit, "lit", mpnbpDefaultLit, "illuminate vertical backbox scoreboard, pop-bumper caps, and playfield inserts")
	fs.Int64Var(&seed, "seed", mpnbpDefaultSeed, "deterministic PRNG `seed` for playfield fixture and ball variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pinball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pinball needs -o <output.glb>")
		}

		opts, err := mpnbpResolveOptions(mpnbpOptions{
			Style:    style,
			Material: material,
			Length:   length,
			Width:    width,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		})
		if err != nil {
			return clikit.Usagef("%s", err.Error())
		}

		rep, err := mpnbpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpnbpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpinball"},
			mpnbpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2f, width=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mpnbpRNG struct {
	state uint64
}

func mpnbpNewRNG(seed int64) *mpnbpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpnbpRNG{state: s}
}

func (r *mpnbpRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mpnbpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpnbpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpnbpTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mpnbpIdentity() mpnbpTransform {
	return mpnbpTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mpnbpTranslate(x, y, z float64) mpnbpTransform {
	t := mpnbpIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mpnbpRotX(rad float64) mpnbpTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpnbpTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mpnbpRotY(rad float64) mpnbpTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpnbpTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mpnbpRotZ(rad float64) mpnbpTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpnbpTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mpnbpTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mpnbpTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mpnbpTransform) then(local mpnbpTransform) mpnbpTransform {
	return mpnbpTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mpnbpTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mpnbpTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mpnbpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpnbpBuckets struct {
	cabinetBody      *mpnbpSubmesh
	playfield        *mpnbpSubmesh
	chrome           *mpnbpSubmesh
	coinDoor         *mpnbpSubmesh
	rubberAndButtons *mpnbpSubmesh
	trim             *mpnbpSubmesh
	glass            *mpnbpSubmesh
	backglassGlow    *mpnbpSubmesh
	bumperGlow       *mpnbpSubmesh
}

func mpnbpNewBuckets() *mpnbpBuckets {
	return &mpnbpBuckets{
		cabinetBody:      &mpnbpSubmesh{},
		playfield:        &mpnbpSubmesh{},
		chrome:           &mpnbpSubmesh{},
		coinDoor:         &mpnbpSubmesh{},
		rubberAndButtons: &mpnbpSubmesh{},
		trim:             &mpnbpSubmesh{},
		glass:            &mpnbpSubmesh{},
		backglassGlow:    &mpnbpSubmesh{},
		bumperGlow:       &mpnbpSubmesh{},
	}
}

func (b *mpnbpBuckets) all() []*mpnbpSubmesh {
	return []*mpnbpSubmesh{
		b.cabinetBody,
		b.playfield,
		b.chrome,
		b.coinDoor,
		b.rubberAndButtons,
		b.trim,
		b.glass,
		b.backglassGlow,
		b.bumperGlow,
	}
}

func (s *mpnbpSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (s *mpnbpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mpnbpSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mpnbpFaceNormal(p0, p1, p2 [3]float64) math3d.Vec3 {
	ax, ay, az := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	bx, by, bz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx := ay*bz - az*by
	ny := az*bx - ax*bz
	nz := ax*by - ay*bx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
}

func mpnbpVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func mpnbpAddQuad3(s *mpnbpSubmesh, p0, p1, p2, p3 [3]float64) {
	n := mpnbpFaceNormal(p0, p1, p2)
	s.addQuad(mpnbpVec3(p0), mpnbpVec3(p1), mpnbpVec3(p2), mpnbpVec3(p3), n)
}

func mpnbpAddBox(s *mpnbpSubmesh, t mpnbpTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// +Z
	s.addQuad(t.point(-hx, -hy, hz), t.point(hx, -hy, hz), t.point(hx, hy, hz), t.point(-hx, hy, hz), t.normal(0, 0, 1))
	// -Z
	s.addQuad(t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz), t.point(-hx, hy, -hz), t.point(hx, hy, -hz), t.normal(0, 0, -1))
	// +X
	s.addQuad(t.point(hx, -hy, hz), t.point(hx, -hy, -hz), t.point(hx, hy, -hz), t.point(hx, hy, hz), t.normal(1, 0, 0))
	// -X
	s.addQuad(t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz), t.point(-hx, hy, hz), t.point(-hx, hy, -hz), t.normal(-1, 0, 0))
	// +Y
	s.addQuad(t.point(-hx, hy, hz), t.point(hx, hy, hz), t.point(hx, hy, -hz), t.point(-hx, hy, -hz), t.normal(0, 1, 0))
	// -Y
	s.addQuad(t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz), t.point(hx, -hy, hz), t.point(-hx, -hy, hz), t.normal(0, -1, 0))
}

// mpnbpAddTaperedBox creates a rectangular frustum along local Y from 0 to height.
func mpnbpAddTaperedBox(s *mpnbpSubmesh, t mpnbpTransform, sxBot, szBot, sxTop, szTop, height float64) {
	if height <= 1e-6 {
		return
	}
	b0 := t.point3(-sxBot*0.5, 0, szBot*0.5)
	b1 := t.point3(sxBot*0.5, 0, szBot*0.5)
	b2 := t.point3(sxBot*0.5, 0, -szBot*0.5)
	b3 := t.point3(-sxBot*0.5, 0, -szBot*0.5)

	u0 := t.point3(-sxTop*0.5, height, szTop*0.5)
	u1 := t.point3(sxTop*0.5, height, szTop*0.5)
	u2 := t.point3(sxTop*0.5, height, -szTop*0.5)
	u3 := t.point3(-sxTop*0.5, height, -szTop*0.5)

	mpnbpAddQuad3(s, b0, b1, u1, u0) // +Z
	mpnbpAddQuad3(s, b2, b3, u3, u2) // -Z
	mpnbpAddQuad3(s, b1, b2, u2, u1) // +X
	mpnbpAddQuad3(s, b3, b0, u0, u3) // -X
	mpnbpAddQuad3(s, u0, u1, u2, u3) // +Y
	mpnbpAddQuad3(s, b3, b2, b1, b0) // -Y
}

// mpnbpAddSlantedWall creates an X-aligned vertical wall whose top edge slopes linearly from zFront to zRear.
func mpnbpAddSlantedWall(s *mpnbpSubmesh, xCenter, thickness, zFront, zRear, yBot, yTopFront, yTopRear float64) {
	xL := xCenter - thickness*0.5
	xR := xCenter + thickness*0.5

	// 8 corners: front/rear, bot/top, left/right
	fbl := [3]float64{xL, yBot, zFront}
	fbr := [3]float64{xR, yBot, zFront}
	ftl := [3]float64{xL, yTopFront, zFront}
	ftr := [3]float64{xR, yTopFront, zFront}

	rbl := [3]float64{xL, yBot, zRear}
	rbr := [3]float64{xR, yBot, zRear}
	rtl := [3]float64{xL, yTopRear, zRear}
	rtr := [3]float64{xR, yTopRear, zRear}

	mpnbpAddQuad3(s, fbl, fbr, ftr, ftl) // +Z front
	mpnbpAddQuad3(s, rbr, rbl, rtl, rtr) // -Z rear
	mpnbpAddQuad3(s, fbr, rbr, rtr, ftr) // +X right
	mpnbpAddQuad3(s, rbl, fbl, ftl, rtl) // -X left
	mpnbpAddQuad3(s, ftl, ftr, rtr, rtl) // +Y slanted top
	mpnbpAddQuad3(s, rbl, rbr, fbr, fbl) // -Y bottom
}

// mpnbpAddCylinder builds a cylinder/frustum along local Y from 0 to height.
func mpnbpAddCylinder(s *mpnbpSubmesh, t mpnbpTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	slopeY := (rBot - rTop) / height
	invNormLen := 1.0 / math.Sqrt(1.0+slopeY*slopeY)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := t.normal(c0*invNormLen, slopeY*invNormLen, s0*invNormLen)
		n1 := t.normal(c1*invNormLen, slopeY*invNormLen, s1*invNormLen)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		vb1 := s.addVertex(t.point(rBot*c1, 0, rBot*s1), n1, u1, 0)
		vb0 := s.addVertex(t.point(rBot*c0, 0, rBot*s0), n0, u0, 0)
		vt0 := s.addVertex(t.point(rTop*c0, height, rTop*s0), n0, u0, 1)
		vt1 := s.addVertex(t.point(rTop*c1, height, rTop*s1), n1, u1, 1)

		if rBot > 1e-6 {
			s.addTri(vb1, vb0, vt0)
		}
		if rTop > 1e-6 {
			s.addTri(vb1, vt0, vt1)
		}
	}

	if capTop && rTop > 1e-6 {
		nTop := t.normal(0, 1, 0)
		center := s.addVertex(t.point(0, height, 0), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			ring[i] = s.addVertex(t.point(rTop*c, height, rTop*sn), nTop, float32(0.5+0.5*c), float32(0.5+0.5*sn))
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := t.normal(0, -1, 0)
		center := s.addVertex(t.point(0, 0, 0), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			ring[i] = s.addVertex(t.point(rBot*c, 0, rBot*sn), nBot, float32(0.5+0.5*c), float32(0.5+0.5*sn))
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func mpnbpAddSphere(s *mpnbpSubmesh, t mpnbpTransform, radius float64, rings, segs int) {
	if radius <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sg := 0; sg <= segs; sg++ {
			u := float64(sg) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			s.addVertex(t.point(radius*nx, radius*ny, radius*nz), t.normal(nx, ny, nz), float32(u), float32(v))
		}
	}
	for r := 0; r < rings; r++ {
		for sg := 0; sg < segs; sg++ {
			a := base + uint32(r)*stride + uint32(sg)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				s.addTri(a, b, c)
			}
			if r < rings-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

// mpnbpAddTubeSegment connects two world-space points with a closed cylinder.
func mpnbpAddTubeSegment(s *mpnbpSubmesh, p0, p1 [3]float64, radius float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-6 || radius <= 1e-6 {
		return
	}
	up := [3]float64{dx / dist, dy / dist, dz / dist}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	// right = normalize(ref x up)
	rx := ref[1]*up[2] - ref[2]*up[1]
	ry := ref[2]*up[0] - ref[0]*up[2]
	rz := ref[0]*up[1] - ref[1]*up[0]
	rl := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rl < 1e-12 {
		return
	}
	right := [3]float64{rx / rl, ry / rl, rz / rl}
	// fwd = right x up (ensure right-handed: right x up = fwd)
	fwd := [3]float64{
		right[1]*up[2] - right[2]*up[1],
		right[2]*up[0] - right[0]*up[2],
		right[0]*up[1] - right[1]*up[0],
	}
	t := mpnbpTransform{
		pos:   p0,
		right: right,
		up:    up,
		fwd:   fwd,
	}
	mpnbpAddCylinder(s, t, radius, radius, dist, segs, true, true)
}

func mpnbpAddPolylineTube(s *mpnbpSubmesh, pts [][3]float64, radius float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		mpnbpAddTubeSegment(s, pts[i], pts[i+1], radius, segs)
		if i > 0 {
			mpnbpAddSphere(s, mpnbpTranslate(pts[i][0], pts[i][1], pts[i][2]), radius*1.02, 4, segs)
		}
	}
}

// -----------------------------------------------------------------------------
// Pinball machine geometry builder
// -----------------------------------------------------------------------------

type mpnbpLayout struct {
	length       float64
	width        float64
	height       float64
	zFront       float64
	zRear        float64
	yCabBot      float64
	yCabTopFront float64
	yCabTopRear  float64
	wallT        float64
	innerW       float64
	playRecess   float64
	slopeRad     float64
	backboxDepth float64
	backboxW     float64
}

func mpnbpComputeLayout(opts mpnbpOptions) mpnbpLayout {
	L := opts.Length
	W := opts.Width
	H := opts.Height

	// Leg clearance and slanted cabinet envelope.
	yCabBot := H * 0.345
	yCabTopFront := H * 0.465
	yCabTopRear := H * 0.535

	backboxDepth := L * 0.21
	backboxW := W * 1.12
	if opts.Style == mpnbpStyleModern {
		backboxW = W * 1.08
		backboxDepth = L * 0.23
	} else if opts.Style == mpnbpStyleVintage {
		backboxW = W * 1.06
		backboxDepth = L * 0.19
	}

	zFront := L * 0.5
	zRear := -L * 0.5
	wallT := math.Max(0.022, W*0.042)
	innerW := W - 2*wallT
	playRecess := 0.068
	slopeRad := math.Atan2(yCabTopRear-yCabTopFront, L)

	return mpnbpLayout{
		length:       L,
		width:        W,
		height:       H,
		zFront:       zFront,
		zRear:        zRear,
		yCabBot:      yCabBot,
		yCabTopFront: yCabTopFront,
		yCabTopRear:  yCabTopRear,
		wallT:        wallT,
		innerW:       innerW,
		playRecess:   playRecess,
		slopeRad:     slopeRad,
		backboxDepth: backboxDepth,
		backboxW:     backboxW,
	}
}

// playfieldY returns the Y height of the playfield deck at world Z.
func (ly mpnbpLayout) playfieldY(z float64) float64 {
	u := (ly.zFront - z) / ly.length
	topY := ly.yCabTopFront + u*(ly.yCabTopRear-ly.yCabTopFront)
	return topY - ly.playRecess
}

// playfieldFrame returns a rigid transform whose origin is on the playfield surface at (x, z)
// with +Y pointing normal to the sloped playfield and +Z pointing down-slope toward the player.
func (ly mpnbpLayout) playfieldFrame(x, z float64) mpnbpTransform {
	return mpnbpTranslate(x, ly.playfieldY(z), z).then(mpnbpRotX(ly.slopeRad))
}

func mpnbpBuildPinball(b *mpnbpBuckets, opts mpnbpOptions, rng *mpnbpRNG) {
	ly := mpnbpComputeLayout(opts)

	mpnbpBuildLegs(b, ly, opts)
	mpnbpBuildMainCabinet(b, ly, opts)
	mpnbpBuildFrontControls(b, ly, opts)
	mpnbpBuildPlayfieldAndFixtures(b, ly, opts, rng)
	mpnbpBuildTemperedGlass(b, ly, opts)
	mpnbpBuildBackbox(b, ly, opts, rng)
}

func mpnbpBuildLegs(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions) {
	// 4 tapered chrome legs with mounting plates, hex bolts, threaded leveling shafts, and feet.
	legTopY := ly.yCabBot + (ly.yCabTopFront-ly.yCabBot)*0.34
	footPadH := 0.012
	footConeH := 0.016
	levelRodH := 0.032
	legBotY := footPadH + footConeH + levelRodH
	legH := legTopY - legBotY

	legTopW := 0.044
	legBotW := 0.024
	if opts.Style == mpnbpStyleVintage {
		legTopW = 0.040
		legBotW = 0.022
	}

	insetX := ly.width*0.5 - 0.014
	frontZ := ly.zFront - 0.068
	rearZ := ly.zRear + 0.075

	corners := [][2]float64{
		{-insetX, frontZ},
		{insetX, frontZ},
		{-insetX, rearZ},
		{insetX, rearZ},
	}

	legTarget := b.chrome
	if opts.Style == mpnbpStyleVintage && opts.Material == mpnbpMatWood {
		legTarget = b.chrome // keep chrome legs as specified, with warm brass leveling feet in trim
	}

	for _, c := range corners {
		cx, cz := c[0], c[1]
		sx := 1.0
		if cx < 0 {
			sx = -1.0
		}
		sz := 1.0
		if cz < 0 {
			sz = -1.0
		}

		// Rubber-ringed leveling foot pad grounded at y=0
		mpnbpAddCylinder(b.rubberAndButtons, mpnbpTranslate(cx, 0, cz), 0.028, 0.027, footPadH, 14, true, true)
		// Chrome/metal leveling foot flange & threaded stud
		mpnbpAddCylinder(b.chrome, mpnbpTranslate(cx, footPadH, cz), 0.026, 0.014, footConeH, 14, true, true)
		mpnbpAddCylinder(b.chrome, mpnbpTranslate(cx, footPadH+footConeH, cz), 0.0065, 0.0065, levelRodH+0.012, 10, true, true)
		// Hex locknut on leveling stud
		mpnbpAddCylinder(b.chrome, mpnbpTranslate(cx, footPadH+footConeH+0.008, cz), 0.012, 0.012, 0.008, 6, true, true)

		// Main tapered chrome leg column (slightly splayed outward at the bottom for stance)
		mpnbpAddTaperedBox(legTarget, mpnbpTranslate(cx, legBotY, cz), legBotW, legBotW, legTopW, legTopW, legH)

		// Outer ribbed accent flange along the leg corner
		mpnbpAddTaperedBox(legTarget, mpnbpTranslate(cx+sx*0.006, legBotY+0.02, cz+sz*0.006), legBotW*0.55, legBotW*0.55, legTopW*0.55, legTopW*0.55, legH-0.02)

		// Top mounting bracket plate & twin hex leg bolts
		bracketY := legTopY - 0.036
		mpnbpAddBox(b.chrome, mpnbpTranslate(cx+sx*0.006, bracketY, cz), 0.018, 0.088, 0.056)
		for _, dy := range []float64{-0.022, 0.022} {
			boltT := mpnbpTranslate(cx+sx*0.016, bracketY+dy, cz+sz*0.006).then(mpnbpRotZ(-sx * math.Pi * 0.5))
			mpnbpAddCylinder(b.chrome, boltT, 0.0075, 0.0075, 0.012, 6, true, true)
		}
	}
}

func mpnbpBuildMainCabinet(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions) {
	// Bottom floor panel of cabinet
	floorT := 0.024
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, ly.yCabBot+floorT*0.5, 0), ly.width, floorT, ly.length)

	// Left and right slanted side walls
	halfW := ly.width * 0.5
	sideX := halfW - ly.wallT*0.5
	mpnbpAddSlantedWall(b.cabinetBody, -sideX, ly.wallT, ly.zFront, ly.zRear, ly.yCabBot, ly.yCabTopFront, ly.yCabTopRear)
	mpnbpAddSlantedWall(b.cabinetBody, sideX, ly.wallT, ly.zFront, ly.zRear, ly.yCabBot, ly.yCabTopFront, ly.yCabTopRear)

	// Front panel (+Z) and rear panel (-Z)
	frontH := ly.yCabTopFront - ly.yCabBot
	rearH := ly.yCabTopRear - ly.yCabBot
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, ly.yCabBot+frontH*0.5, ly.zFront-ly.wallT*0.5), ly.innerW, frontH, ly.wallT)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, ly.yCabBot+rearH*0.5, ly.zRear+ly.wallT*0.5), ly.innerW, rearH, ly.wallT)

	// Decorative geometric side art panels / stripes along left & right cabinet walls
	stripeLen := ly.length * 0.72
	stripeYMid := (ly.yCabBot + ly.yCabTopFront) * 0.52
	for _, sx := range []float64{-1, 1} {
		wallOut := sx * (halfW + 0.003)
		// Main angled graphic stripe
		st := mpnbpTranslate(wallOut, stripeYMid, -0.02).then(mpnbpRotX(ly.slopeRad * 0.75))
		mpnbpAddBox(b.trim, st, 0.006, 0.048, stripeLen)
		// Secondary thin accent pin-stripe
		st2 := mpnbpTranslate(wallOut, stripeYMid-0.046, 0.02).then(mpnbpRotX(ly.slopeRad * 0.75))
		mpnbpAddBox(b.trim, st2, 0.005, 0.016, stripeLen*0.82)
		if opts.Style == mpnbpStyleModern {
			// Modern wide-body beveled side armor ear plates around flipper buttons
			mpnbpAddBox(b.chrome, mpnbpTranslate(sx*(halfW+0.005), ly.yCabTopFront-0.045, ly.zFront-0.13), 0.008, 0.11, 0.22)
		}
	}

	// Side rails running along top slanted edges of cabinet
	railMidZ := 0.0
	railMidY := (ly.yCabTopFront+ly.yCabTopRear)*0.5 + 0.006
	railLen := math.Hypot(ly.length, ly.yCabTopRear-ly.yCabTopFront)
	railBucket := b.chrome
	railW := 0.024
	railH := 0.016
	if opts.Style == mpnbpStyleVintage {
		// Vintage 1950s wood-rail side rails!
		railBucket = b.trim
		railW = 0.032
		railH = 0.024
	}
	for _, sx := range []float64{-1, 1} {
		rt := mpnbpTranslate(sx*(halfW-railW*0.35), railMidY, railMidZ).then(mpnbpRotX(ly.slopeRad))
		mpnbpAddBox(railBucket, rt, railW, railH, railLen)
	}

	// Front lockdown bar (hand rest) spanning across the front top edge
	lockBarBucket := b.chrome
	if opts.Style == mpnbpStyleVintage {
		lockBarBucket = b.trim
	}
	mpnbpAddBox(lockBarBucket, mpnbpTranslate(0, ly.yCabTopFront+0.008, ly.zFront-0.018), ly.width+0.014, 0.024, 0.056)
	mpnbpAddBox(lockBarBucket, mpnbpTranslate(0, ly.yCabTopFront-0.008, ly.zFront+0.008), ly.width+0.014, 0.022, 0.014)
}

func mpnbpBuildFrontControls(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions) {
	frontZ := ly.zFront
	frontH := ly.yCabTopFront - ly.yCabBot
	doorCenterY := ly.yCabBot + frontH*0.48

	// Front coin door assembly
	doorW := ly.width * 0.40
	doorH := frontH * 0.72
	if opts.Style == mpnbpStyleVintage {
		doorW = ly.width * 0.30
		doorH = frontH * 0.54
	}
	// Outer bezel frame
	mpnbpAddBox(b.chrome, mpnbpTranslate(-0.02, doorCenterY, frontZ+0.006), doorW+0.018, doorH+0.018, 0.012)
	// Main steel coin door plate
	mpnbpAddBox(b.coinDoor, mpnbpTranslate(-0.02, doorCenterY, frontZ+0.012), doorW, doorH, 0.010)

	// Twin coin entry slots & illuminated coin-reject buttons
	slotDX := doorW * 0.22
	slotY := doorCenterY + doorH*0.18
	for _, sx := range []float64{-1, 1} {
		x := -0.02 + sx*slotDX
		// Coin slot housing
		mpnbpAddBox(b.chrome, mpnbpTranslate(x, slotY, frontZ+0.020), 0.032, 0.044, 0.012)
		// Glowing amber/red coin-reject button
		mpnbpAddBox(b.bumperGlow, mpnbpTranslate(x, slotY, frontZ+0.027), 0.020, 0.026, 0.006)
		// Lower coin return cup
		mpnbpAddBox(b.chrome, mpnbpTranslate(x, doorCenterY-doorH*0.20, frontZ+0.019), 0.034, 0.032, 0.010)
		mpnbpAddBox(b.coinDoor, mpnbpTranslate(x, doorCenterY-doorH*0.20, frontZ+0.023), 0.024, 0.020, 0.006)
	}
	// Coin door key lock cylinder
	lockT := mpnbpTranslate(-0.02+doorW*0.36, doorCenterY, frontZ+0.018).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.chrome, lockT, 0.009, 0.009, 0.012, 10, true, true)

	// Front Start button (left of coin door)
	startX := -ly.width * 0.36
	startY := ly.yCabTopFront - 0.055
	startBase := mpnbpTranslate(startX, startY, frontZ+0.006).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.chrome, startBase, 0.017, 0.015, 0.008, 12, true, true)
	startCap := mpnbpTranslate(startX, startY, frontZ+0.013).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.bumperGlow, startCap, 0.012, 0.011, 0.008, 12, true, true)

	// Spring-loaded ball plunger rod (front right)
	plungerX := ly.width*0.5 - ly.wallT - 0.026
	plungerY := ly.yCabTopFront - 0.068
	// Mounting plate & housing barrel
	mpnbpAddBox(b.chrome, mpnbpTranslate(plungerX, plungerY, frontZ+0.005), 0.044, 0.044, 0.010)
	housingT := mpnbpTranslate(plungerX, plungerY, frontZ+0.010).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.chrome, housingT, 0.014, 0.012, 0.022, 14, true, true)
	// Outer coiled spring rings around plunger shaft
	for i := 0; i < 6; i++ {
		rz := frontZ + 0.034 + float64(i)*0.0085
		coilT := mpnbpTranslate(plungerX, plungerY, rz).then(mpnbpRotX(math.Pi * 0.5))
		mpnbpAddCylinder(b.chrome, coilT, 0.011, 0.011, 0.0035, 12, true, true)
	}
	// Chrome plunger shaft extending outward
	shaftT := mpnbpTranslate(plungerX, plungerY, frontZ+0.030).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.chrome, shaftT, 0.0055, 0.0055, 0.088, 12, true, true)
	// Flared pull knob & rubber tip
	knobT := mpnbpTranslate(plungerX, plungerY, frontZ+0.114).then(mpnbpRotX(math.Pi * 0.5))
	mpnbpAddCylinder(b.chrome, knobT, 0.009, 0.017, 0.018, 14, true, true)
	mpnbpAddSphere(b.rubberAndButtons, mpnbpTranslate(plungerX, plungerY, frontZ+0.132), 0.0165, 8, 14)

	// Side flipper buttons on left and right front cabinet sides
	btnY := ly.yCabTopFront - 0.048
	btnZ := ly.zFront - 0.115
	for _, sx := range []float64{-1, 1} {
		sideOut := sx * (ly.width * 0.5)
		// Bezel collar
		colT := mpnbpTranslate(sideOut, btnY, btnZ).then(mpnbpRotZ(-sx * math.Pi * 0.5))
		mpnbpAddCylinder(b.chrome, colT, 0.018, 0.016, 0.008, 14, true, true)
		// Push button cap
		capT := mpnbpTranslate(sideOut+sx*0.007, btnY, btnZ).then(mpnbpRotZ(-sx * math.Pi * 0.5))
		mpnbpAddCylinder(b.rubberAndButtons, capT, 0.013, 0.012, 0.009, 14, true, true)

		if opts.Style == mpnbpStyleModern {
			// Secondary upper-flipper / Magna-Save button on modern wide-body cabinets
			col2 := mpnbpTranslate(sideOut, btnY+0.004, btnZ-0.048).then(mpnbpRotZ(-sx * math.Pi * 0.5))
			mpnbpAddCylinder(b.chrome, col2, 0.015, 0.013, 0.007, 12, true, true)
			cap2 := mpnbpTranslate(sideOut+sx*0.006, btnY+0.004, btnZ-0.048).then(mpnbpRotZ(-sx * math.Pi * 0.5))
			mpnbpAddCylinder(b.bumperGlow, cap2, 0.010, 0.009, 0.008, 12, true, true)
		}
	}
}

func mpnbpBuildPlayfieldAndFixtures(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions, rng *mpnbpRNG) {
	// Main slanted playfield deck
	deckLen := ly.length - ly.wallT*2.0
	deckThick := 0.018
	deckT := ly.playfieldFrame(0, 0)
	mpnbpAddBox(b.playfield, deckT.then(mpnbpTranslate(0, -deckThick*0.5, 0)), ly.innerW, deckThick, deckLen)

	// Shooter lane divider wall along the right edge (+X)
	shooterLaneW := 0.044
	shooterWallX := ly.innerW*0.5 - shooterLaneW
	shooterLen := deckLen * 0.72
	shooterZ := ly.zFront - ly.wallT - shooterLen*0.5 - 0.01
	mpnbpAddBox(b.chrome, ly.playfieldFrame(shooterWallX, shooterZ).then(mpnbpTranslate(0, 0.014, 0)), 0.007, 0.028, shooterLen)

	// Lower drain apron (covers the ball trough at the player end)
	apronZ := ly.zFront - ly.wallT - 0.085
	apronW := ly.innerW - shooterLaneW - 0.012
	apronCenterX := -shooterLaneW * 0.5
	mpnbpAddBox(b.trim, ly.playfieldFrame(apronCenterX, apronZ).then(mpnbpTranslate(0, 0.014, 0)), apronW, 0.028, 0.14)
	// Angled drain guides funneling toward center outhole
	for _, sx := range []float64{-1, 1} {
		gT := ly.playfieldFrame(apronCenterX+sx*apronW*0.28, apronZ-0.085).then(mpnbpRotY(-sx * 0.42))
		mpnbpAddBox(b.chrome, gT.then(mpnbpTranslate(0, 0.014, 0)), apronW*0.42, 0.024, 0.012)
	}

	// Center playfield X offset (slightly left of cabinet center because of shooter lane on +X)
	pfCenterX := -shooterLaneW * 0.5
	pfUsableW := ly.innerW - shooterLaneW - 0.02

	// Twin flippers above the drain
	flipperZ := ly.zFront - ly.length*0.23
	flipperSpan := pfUsableW * 0.25
	flipperBaseAngle := 0.42
	jitterL := rng.rangeF(-0.08, 0.12)
	jitterR := rng.rangeF(-0.08, 0.12)
	mpnbpAddFlipper(b, ly, pfCenterX-pfUsableW*0.27, flipperZ, flipperSpan, flipperBaseAngle+jitterL, 1.0)
	mpnbpAddFlipper(b, ly, pfCenterX+pfUsableW*0.27, flipperZ, flipperSpan, -(flipperBaseAngle + jitterR), -1.0)

	// Modern wide-body gets an upper third mini-flipper on the right!
	if opts.Style == mpnbpStyleModern {
		mpnbpAddFlipper(b, ly, pfCenterX+pfUsableW*0.36, flipperZ-ly.length*0.26, flipperSpan*0.72, -0.35, -1.0)
	}

	// Slingshot rubbers (left and right triangular kickers above the flippers)
	slingZ := flipperZ - ly.length*0.115
	for _, sx := range []float64{-1, 1} {
		pOuterTop := [2]float64{pfCenterX + sx*pfUsableW*0.39, slingZ - 0.075}
		pOuterBot := [2]float64{pfCenterX + sx*pfUsableW*0.37, slingZ + 0.055}
		pInnerBot := [2]float64{pfCenterX + sx*pfUsableW*0.21, slingZ + 0.075}
		mpnbpAddSlingshot(b, ly, pOuterTop, pOuterBot, pInnerBot)
	}

	// 3 glowing pop-bumper caps in the classic upper-playfield triangle cluster
	bumperCenterZ := -ly.length * 0.11
	bumperSpreadX := pfUsableW * 0.22
	bumperSpreadZ := ly.length * 0.095
	bumperOffsets := [][2]float64{
		{pfCenterX - bumperSpreadX + rng.rangeF(-0.006, 0.006), bumperCenterZ - bumperSpreadZ*0.55},
		{pfCenterX + bumperSpreadX + rng.rangeF(-0.006, 0.006), bumperCenterZ - bumperSpreadZ*0.55},
		{pfCenterX + rng.rangeF(-0.008, 0.008), bumperCenterZ + bumperSpreadZ*0.65},
	}
	for _, pos := range bumperOffsets {
		mpnbpAddPopBumper(b, ly, pos[0], pos[1], opts)
	}

	// Upper rollover lanes & chrome wire divider guides at top of playfield
	laneZ := ly.zRear + ly.length*0.14
	for i := -1; i <= 1; i++ {
		lx := pfCenterX + float64(i)*pfUsableW*0.14
		mpnbpAddBox(b.chrome, ly.playfieldFrame(lx, laneZ).then(mpnbpTranslate(0, 0.015, 0)), 0.008, 0.030, 0.095)
	}
	// Curved upper arch wall behind the rollover lanes
	archSegs := 10
	archR := pfUsableW * 0.48
	archCZ := ly.zRear + ly.wallT + archR*0.58
	var archPts [][3]float64
	for i := 0; i <= archSegs; i++ {
		a := math.Pi + float64(i)/float64(archSegs)*math.Pi
		ax := pfCenterX + math.Cos(a)*archR
		az := archCZ + math.Sin(a)*archR*0.48
		p := ly.playfieldFrame(ax, az).point3(0, 0.020, 0)
		archPts = append(archPts, p)
	}
	mpnbpAddPolylineTube(b.chrome, archPts, 0.0065, 8)

	// Glowing playfield insert arrows / diamonds leading toward the bumpers and ramps
	for i := 0; i < 4; i++ {
		iz := flipperZ - ly.length*0.15 - float64(i)*0.075
		ix := pfCenterX + (float64(i%2)-0.5)*0.04
		insT := ly.playfieldFrame(ix, iz).then(mpnbpRotY(math.Pi * 0.25))
		mpnbpAddBox(b.bumperGlow, insT.then(mpnbpTranslate(0, 0.0025, 0)), 0.024, 0.005, 0.024)
	}
	// Side standup drop targets
	for i := 0; i < 3; i++ {
		tz := -0.02 + float64(i)*0.045
		mpnbpAddBox(b.trim, ly.playfieldFrame(pfCenterX-pfUsableW*0.44, tz).then(mpnbpTranslate(0, 0.016, 0)), 0.010, 0.032, 0.026)
	}

	// Wire ball ramps (elevated twin-rail chrome wireform track + vertical standoff posts)
	mpnbpBuildWireRamps(b, ly, pfCenterX, pfUsableW, opts)

	// Chrome pinball(s) resting on the playfield / shooter lane
	ballR := 0.0135
	ballInShooterZ := ly.zFront - ly.wallT - 0.16 - rng.rangeF(0.0, 0.12)
	ballShooterPos := ly.playfieldFrame(shooterWallX+shooterLaneW*0.5, ballInShooterZ).point3(0, ballR, 0)
	mpnbpAddSphere(b.chrome, mpnbpTranslate(ballShooterPos[0], ballShooterPos[1], ballShooterPos[2]), ballR, 10, 16)

	// Second active chrome pinball on the playfield near the slingshot/bumper zone
	activeBallX := pfCenterX + rng.rangeF(-pfUsableW*0.18, pfUsableW*0.16)
	activeBallZ := flipperZ - ly.length*0.16 + rng.rangeF(-0.04, 0.04)
	activeBallPos := ly.playfieldFrame(activeBallX, activeBallZ).point3(0, ballR, 0)
	mpnbpAddSphere(b.chrome, mpnbpTranslate(activeBallPos[0], activeBallPos[1], activeBallPos[2]), ballR, 10, 16)
}

func mpnbpAddFlipper(b *mpnbpBuckets, ly mpnbpLayout, pivotX, pivotZ, length, angleY, dir float64) {
	baseT := ly.playfieldFrame(pivotX, pivotZ).then(mpnbpRotY(angleY))
	// Pivot bushing
	mpnbpAddCylinder(b.chrome, baseT, 0.013, 0.013, 0.022, 12, true, true)
	// Tapered flipper body extending along +X*dir
	segs := 4
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0 := dir * t0 * length
		x1 := dir * t1 * length
		xm := 0.5 * (x0 + x1)
		w := 0.022*(1.0-t0*0.48) + 0.004
		mpnbpAddBox(b.trim, baseT.then(mpnbpTranslate(xm, 0.012, 0)), math.Abs(x1-x0)+0.004, 0.020, w)
		// Rubber wrap band around the paddle
		mpnbpAddBox(b.rubberAndButtons, baseT.then(mpnbpTranslate(xm, 0.011, 0)), math.Abs(x1-x0)+0.006, 0.014, w+0.005)
	}
	// Rounded tip
	mpnbpAddCylinder(b.rubberAndButtons, baseT.then(mpnbpTranslate(dir*length, 0.003, 0)), 0.0085, 0.0085, 0.016, 10, true, true)
}

func mpnbpAddSlingshot(b *mpnbpBuckets, ly mpnbpLayout, p0, p1, p2 [2]float64) {
	pts2 := [][2]float64{p0, p1, p2}
	ringPts := make([][3]float64, 4)
	cx, cz := (p0[0]+p1[0]+p2[0])/3.0, (p0[1]+p1[1]+p2[1])/3.0

	for i, pt := range pts2 {
		f := ly.playfieldFrame(pt[0], pt[1])
		// Chrome post with rubber sleeve
		mpnbpAddCylinder(b.chrome, f, 0.0055, 0.0055, 0.032, 10, true, true)
		mpnbpAddCylinder(b.rubberAndButtons, f.then(mpnbpTranslate(0, 0.006, 0)), 0.008, 0.008, 0.014, 10, true, true)
		ringPts[i] = f.point3(0, 0.014, 0)
	}
	ringPts[3] = ringPts[0]

	// Stretched slingshot rubber band forming the triangle perimeter
	mpnbpAddPolylineTube(b.rubberAndButtons, ringPts, 0.0045, 8)

	// Decorative triangular top plastic cap above the slingshot
	capF := ly.playfieldFrame(cx, cz)
	mpnbpAddBox(b.trim, capF.then(mpnbpTranslate(0, 0.028, 0)), 0.038, 0.005, 0.064)
}

func mpnbpAddPopBumper(b *mpnbpBuckets, ly mpnbpLayout, x, z float64, opts mpnbpOptions) {
	f := ly.playfieldFrame(x, z)
	// Base trigger skirt ring
	mpnbpAddCylinder(b.chrome, f, 0.030, 0.026, 0.006, 16, true, true)
	// Lower cylindrical bumper body
	mpnbpAddCylinder(b.trim, f.then(mpnbpTranslate(0, 0.006, 0)), 0.020, 0.022, 0.020, 16, true, true)
	// Glowing mushroom cap (flared lower rim + stepped dome)
	mpnbpAddCylinder(b.bumperGlow, f.then(mpnbpTranslate(0, 0.026, 0)), 0.028, 0.032, 0.011, 18, true, true)
	mpnbpAddCylinder(b.bumperGlow, f.then(mpnbpTranslate(0, 0.037, 0)), 0.031, 0.020, 0.009, 18, true, true)
	// Center chrome finial button
	mpnbpAddCylinder(b.chrome, f.then(mpnbpTranslate(0, 0.046, 0)), 0.010, 0.008, 0.004, 12, true, true)
	if opts.Style == mpnbpStyleModern {
		// Glowing halo ring around bumper base on modern sci-fi table
		mpnbpAddCylinder(b.bumperGlow, f.then(mpnbpTranslate(0, 0.001, 0)), 0.033, 0.033, 0.003, 18, true, true)
	}
}

func mpnbpBuildWireRamps(b *mpnbpBuckets, ly mpnbpLayout, pfCenterX, pfUsableW float64, opts mpnbpOptions) {
	// Primary elevated chrome wireform ramp curving from upper-left down toward left inlane
	rampWaypoints := [][3]float64{
		// {x, heightAbovePlayfield, z}
		{pfCenterX - pfUsableW*0.26, 0.008, -ly.length * 0.24},
		{pfCenterX - pfUsableW*0.36, 0.038, -ly.length * 0.30},
		{pfCenterX - pfUsableW*0.42, 0.050, -ly.length * 0.14},
		{pfCenterX - pfUsableW*0.40, 0.044, ly.length * 0.04},
		{pfCenterX - pfUsableW*0.35, 0.024, ly.length * 0.17},
	}
	mpnbpAddWireformTrack(b, ly, rampWaypoints, 0.016)

	if opts.Style == mpnbpStyleModern || opts.Style == mpnbpStyleClassic {
		// Second return wireform rail on the right side
		rightWaypoints := [][3]float64{
			{pfCenterX + pfUsableW*0.24, 0.010, -ly.length * 0.22},
			{pfCenterX + pfUsableW*0.38, 0.044, -ly.length * 0.28},
			{pfCenterX + pfUsableW*0.41, 0.048, -ly.length * 0.08},
			{pfCenterX + pfUsableW*0.36, 0.026, ly.length * 0.14},
		}
		mpnbpAddWireformTrack(b, ly, rightWaypoints, 0.016)
	}

	if opts.Style == mpnbpStyleModern {
		// Sci-fi glowing ramp entry arch gate
		gateX := pfCenterX - pfUsableW*0.26
		gateZ := -ly.length * 0.23
		gf := ly.playfieldFrame(gateX, gateZ)
		mpnbpAddBox(b.chrome, gf.then(mpnbpTranslate(-0.026, 0.026, 0)), 0.008, 0.052, 0.012)
		mpnbpAddBox(b.chrome, gf.then(mpnbpTranslate(0.026, 0.026, 0)), 0.008, 0.052, 0.012)
		mpnbpAddBox(b.bumperGlow, gf.then(mpnbpTranslate(0, 0.054, 0)), 0.064, 0.010, 0.016)
	}
}

func mpnbpAddWireformTrack(b *mpnbpBuckets, ly mpnbpLayout, waypoints [][3]float64, halfTrackW float64) {
	n := len(waypoints)
	if n < 2 {
		return
	}
	leftRail := make([][3]float64, n)
	rightRail := make([][3]float64, n)
	botRail := make([][3]float64, n)

	for i, wp := range waypoints {
		f := ly.playfieldFrame(wp[0], wp[2])
		leftRail[i] = f.point3(-halfTrackW, wp[1]+0.008, 0)
		rightRail[i] = f.point3(halfTrackW, wp[1]+0.008, 0)
		botRail[i] = f.point3(0, wp[1], 0)

		// Cross-tie U-bracket and vertical standoff post
		mpnbpAddTubeSegment(b.chrome, leftRail[i], botRail[i], 0.0026, 6)
		mpnbpAddTubeSegment(b.chrome, rightRail[i], botRail[i], 0.0026, 6)
		if i > 0 && i < n-1 {
			basePt := f.point3(0, 0, 0)
			mpnbpAddTubeSegment(b.chrome, basePt, botRail[i], 0.0032, 8)
		}
	}

	mpnbpAddPolylineTube(b.chrome, leftRail, 0.0030, 8)
	mpnbpAddPolylineTube(b.chrome, rightRail, 0.0030, 8)
	mpnbpAddPolylineTube(b.chrome, botRail, 0.0030, 8)
}

func mpnbpBuildTemperedGlass(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions) {
	// Slanted tempered glass sheet seated inside the top side rails, revealing the playfield below.
	glassThick := 0.005
	glassW := ly.innerW + 0.006
	glassLen := math.Hypot(ly.length-0.03, ly.yCabTopRear-ly.yCabTopFront)
	glassMidY := (ly.yCabTopFront+ly.yCabTopRear)*0.5 - 0.004
	glassT := mpnbpTranslate(0, glassMidY, 0).then(mpnbpRotX(ly.slopeRad))
	mpnbpAddBox(b.glass, glassT, glassW, glassThick, glassLen)
}

func mpnbpBuildBackbox(b *mpnbpBuckets, ly mpnbpLayout, opts mpnbpOptions, rng *mpnbpRNG) {
	// Vertical illuminated backbox (head) mounted at the rear (-Z) of the cabinet.
	bbBotY := ly.yCabTopRear - 0.015
	bbTopY := ly.height
	bbH := bbTopY - bbBotY
	bbW := ly.backboxW
	bbD := ly.backboxDepth
	bbCenterZ := ly.zRear + bbD*0.52
	bbFrontZ := bbCenterZ + bbD*0.5
	bbFrameT := 0.034

	// Main backbox shell: rear wall, top, bottom, left & right sides (hollow front recess for backglass)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, bbBotY+bbH*0.5, bbCenterZ-bbD*0.5+0.022), bbW, bbH, 0.044)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, bbTopY-bbFrameT*0.5, bbCenterZ), bbW, bbFrameT, bbD)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(0, bbBotY+bbFrameT*0.5, bbCenterZ), bbW, bbFrameT, bbD)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(-bbW*0.5+bbFrameT*0.5, bbBotY+bbH*0.5, bbCenterZ), bbFrameT, bbH, bbD)
	mpnbpAddBox(b.cabinetBody, mpnbpTranslate(bbW*0.5-bbFrameT*0.5, bbBotY+bbH*0.5, bbCenterZ), bbFrameT, bbH, bbD)

	// Side chrome hinge straps connecting backbox to main cabinet
	for _, sx := range []float64{-1, 1} {
		mpnbpAddBox(b.chrome, mpnbpTranslate(sx*(ly.width*0.5+0.006), ly.yCabTopRear-0.01, ly.zRear+0.08), 0.010, 0.14, 0.048)
	}

	// Decorative trim strips on backbox sides
	for _, sx := range []float64{-1, 1} {
		mpnbpAddBox(b.trim, mpnbpTranslate(sx*(bbW*0.5+0.003), bbBotY+bbH*0.52, bbCenterZ), 0.006, bbH*0.55, bbD*0.55)
	}

	// Style-specific crown and scoreboard layout
	innerW := bbW - bbFrameT*2.0
	innerH := bbH - bbFrameT*2.0
	screenZ := bbFrontZ - 0.026

	switch opts.Style {
	case mpnbpStyleModern:
		// Modern wide-body: lower speaker + DMD display panel, upper illuminated sci-fi translite
		dmdPanelH := innerH * 0.26
		dmdCenterY := bbBotY + bbFrameT + dmdPanelH*0.5
		transH := innerH - dmdPanelH - 0.022
		transCenterY := bbTopY - bbFrameT - transH*0.5

		// Divider molding between translite and speaker/DMD panel
		mpnbpAddBox(b.chrome, mpnbpTranslate(0, bbBotY+bbFrameT+dmdPanelH+0.011, bbFrontZ-0.012), innerW+0.01, 0.022, 0.032)

		// Lower speaker panel backing
		mpnbpAddBox(b.coinDoor, mpnbpTranslate(0, dmdCenterY, screenZ), innerW, dmdPanelH, 0.014)

		// Center Dot Matrix Display (DMD) glowing screen & bezel
		dmdW := innerW * 0.48
		dmdH := dmdPanelH * 0.68
		mpnbpAddBox(b.chrome, mpnbpTranslate(0, dmdCenterY, screenZ+0.009), dmdW+0.018, dmdH+0.018, 0.010)
		mpnbpAddBox(b.backglassGlow, mpnbpTranslate(0, dmdCenterY, screenZ+0.014), dmdW, dmdH, 0.008)

		// Left and right circular speaker grilles flanking the DMD
		spkR := math.Min(dmdPanelH*0.36, innerW*0.10)
		for _, sx := range []float64{-1, 1} {
			spkX := sx * (innerW * 0.36)
			st := mpnbpTranslate(spkX, dmdCenterY, screenZ+0.010).then(mpnbpRotX(math.Pi * 0.5))
			mpnbpAddCylinder(b.chrome, st, spkR, spkR*0.92, 0.012, 16, true, true)
			ringT := mpnbpTranslate(spkX, dmdCenterY, screenZ+0.016).then(mpnbpRotX(math.Pi * 0.5))
			mpnbpAddCylinder(b.bumperGlow, ringT, spkR*0.72, spkR*0.72, 0.005, 16, true, true)
		}

		// Upper illuminated translite panel
		mpnbpAddBox(b.backglassGlow, mpnbpTranslate(0, transCenterY, screenZ), innerW, transH, 0.010)
		// Sci-fi angled geometric framing bars on top of translite
		mpnbpAddBox(b.trim, mpnbpTranslate(0, transCenterY+transH*0.34, screenZ+0.009), innerW*0.82, 0.026, 0.008)
		// Protective glass pane in front of translite
		mpnbpAddBox(b.glass, mpnbpTranslate(0, transCenterY, bbFrontZ-0.010), innerW, transH, 0.004)

		// Top sci-fi marquee topper fin
		mpnbpAddBox(b.trim, mpnbpTranslate(0, bbTopY+0.028, bbCenterZ+0.02), bbW*0.66, 0.056, 0.028)
		mpnbpAddBox(b.bumperGlow, mpnbpTranslate(0, bbTopY+0.028, bbCenterZ+0.036), bbW*0.56, 0.028, 0.006)

	case mpnbpStyleVintage:
		// Vintage 1950s wood-rail: stepped Art Deco crown + warm backlit glass with mechanical score reels
		mpnbpAddBox(b.trim, mpnbpTranslate(0, bbTopY+0.024, bbCenterZ), bbW*0.78, 0.048, bbD*0.88)
		mpnbpAddBox(b.trim, mpnbpTranslate(0, bbTopY+0.056, bbCenterZ), bbW*0.48, 0.024, bbD*0.76)

		// Illuminated warm backlit scoreboard glass
		mpnbpAddBox(b.backglassGlow, mpnbpTranslate(0, bbBotY+bbH*0.5, screenZ), innerW, innerH, 0.010)

		// 4 mechanical score-reel window bezels across lower-middle backglass
		reelY := bbBotY + bbFrameT + innerH*0.26
		for i := 0; i < 4; i++ {
			rx := -innerW*0.32 + float64(i)*(innerW*0.64/3.0)
			mpnbpAddBox(b.chrome, mpnbpTranslate(rx, reelY, screenZ+0.009), innerW*0.18, 0.048, 0.008)
		}
		// Vintage marquee bar near top
		mpnbpAddBox(b.trim, mpnbpTranslate(0, bbTopY-bbFrameT-innerH*0.16, screenZ+0.008), innerW*0.86, 0.040, 0.008)
		mpnbpAddBox(b.glass, mpnbpTranslate(0, bbBotY+bbH*0.5, bbFrontZ-0.010), innerW, innerH, 0.004)

	default:
		// Classic 1980s electro-mechanical / solid-state glowing backglass with 4 LED score windows
		mpnbpAddBox(b.backglassGlow, mpnbpTranslate(0, bbBotY+bbH*0.5, screenZ), innerW, innerH, 0.010)

		// 4-player 7-segment LED score display windows (2x2 grid in lower half of backglass)
		for row := 0; row < 2; row++ {
			wy := bbBotY + bbFrameT + innerH*(0.18+float64(row)*0.16)
			for col := 0; col < 2; col++ {
				wx := (float64(col) - 0.5) * innerW * 0.48
				mpnbpAddBox(b.coinDoor, mpnbpTranslate(wx, wy, screenZ+0.008), innerW*0.36, 0.046, 0.008)
				mpnbpAddBox(b.bumperGlow, mpnbpTranslate(wx, wy, screenZ+0.013), innerW*0.30, 0.024, 0.004)
			}
		}
		// Chrome marquee frame accent across upper backglass
		mpnbpAddBox(b.chrome, mpnbpTranslate(0, bbTopY-bbFrameT-innerH*0.18, screenZ+0.008), innerW*0.84, 0.022, 0.008)
		// Protective backglass sheet
		mpnbpAddBox(b.glass, mpnbpTranslate(0, bbBotY+bbH*0.5, bbFrontZ-0.010), innerW, innerH, 0.004)
	}

	// Subtle seed-driven rear ventilation louvers on back of backbox
	louverCount := 4 + int(rng.nextU64()%2)
	for i := 0; i < louverCount; i++ {
		lyY := bbBotY + bbH*0.30 + float64(i)*0.055
		mpnbpAddBox(b.coinDoor, mpnbpTranslate(0, lyY, bbCenterZ-bbD*0.5-0.003), bbW*0.56, 0.014, 0.008)
	}
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type mpnbpPalette struct {
	cabBody   [3]float32
	cabR      float32
	cabM      float32
	playfield [3]float32
	playR     float32
	playM     float32
	chrome    [3]float32
	chromeR   float32
	chromeM   float32
	coinDoor  [3]float32
	rubber    [3]float32
	trim      [3]float32
	trimR     float32
	trimM     float32
	glass     [3]float32
	backCol   [3]float32
	backEm    math3d.Vec3
	bumpCol   [3]float32
	bumpEm    math3d.Vec3
}

func mpnbpBuildPalette(opts mpnbpOptions) mpnbpPalette {
	p := mpnbpPalette{
		cabBody:   [3]float32{0.12, 0.16, 0.34},
		cabR:      0.34,
		cabM:      0.14,
		playfield: [3]float32{0.10, 0.18, 0.38},
		playR:     0.22,
		playM:     0.08,
		chrome:    [3]float32{0.84, 0.86, 0.89},
		chromeR:   0.14,
		chromeM:   0.95,
		coinDoor:  [3]float32{0.14, 0.15, 0.17},
		rubber:    [3]float32{0.86, 0.18, 0.14},
		trim:      [3]float32{0.92, 0.68, 0.16},
		trimR:     0.32,
		trimM:     0.28,
		glass:     [3]float32{0.78, 0.88, 0.94},
		backCol:   [3]float32{0.18, 0.24, 0.42},
		bumpCol:   [3]float32{0.72, 0.22, 0.12},
	}

	switch opts.Style {
	case mpnbpStyleModern:
		p.playfield = [3]float32{0.08, 0.10, 0.15}
		p.playR = 0.20
		p.playM = 0.26
		p.rubber = [3]float32{0.12, 0.72, 0.92}
		p.trim = [3]float32{0.16, 0.76, 0.96}
		p.trimR = 0.24
		p.trimM = 0.68
		p.backCol = [3]float32{0.10, 0.22, 0.34}
		p.bumpCol = [3]float32{0.14, 0.64, 0.86}
	case mpnbpStyleVintage:
		p.playfield = [3]float32{0.76, 0.62, 0.40}
		p.playR = 0.28
		p.playM = 0.04
		p.rubber = [3]float32{0.88, 0.84, 0.72}
		p.trim = [3]float32{0.46, 0.26, 0.12}
		p.trimR = 0.44
		p.trimM = 0.08
		p.backCol = [3]float32{0.58, 0.46, 0.30}
		p.bumpCol = [3]float32{0.82, 0.30, 0.14}
	}

	// Apply material preset overrides to cabinet body and accent finish
	switch opts.Material {
	case mpnbpMatPainted:
		p.cabBody = [3]float32{0.14, 0.18, 0.38}
		p.cabR = 0.30
		p.cabM = 0.16
	case mpnbpMatCyber:
		p.cabBody = [3]float32{0.11, 0.12, 0.16}
		p.cabR = 0.32
		p.cabM = 0.78
	case mpnbpMatWood:
		p.cabBody = [3]float32{0.38, 0.21, 0.11}
		p.cabR = 0.48
		p.cabM = 0.04
	case mpnbpMatChrome:
		p.cabBody = [3]float32{0.74, 0.76, 0.80}
		p.cabR = 0.18
		p.cabM = 0.92
	}

	if opts.Lit {
		switch opts.Style {
		case mpnbpStyleModern:
			p.backCol = [3]float32{0.32, 0.88, 1.0}
			p.backEm = math3d.Vec3{X: 0.48, Y: 1.65, Z: 2.35}
			p.bumpCol = [3]float32{1.0, 0.42, 0.14}
			p.bumpEm = math3d.Vec3{X: 2.40, Y: 0.92, Z: 0.24}
		case mpnbpStyleVintage:
			p.backCol = [3]float32{1.0, 0.86, 0.56}
			p.backEm = math3d.Vec3{X: 1.85, Y: 1.38, Z: 0.62}
			p.bumpCol = [3]float32{1.0, 0.56, 0.18}
			p.bumpEm = math3d.Vec3{X: 2.10, Y: 0.95, Z: 0.22}
		default:
			p.backCol = [3]float32{1.0, 0.72, 0.28}
			p.backEm = math3d.Vec3{X: 2.15, Y: 1.32, Z: 0.44}
			p.bumpCol = [3]float32{1.0, 0.28, 0.16}
			p.bumpEm = math3d.Vec3{X: 2.55, Y: 0.54, Z: 0.22}
		}
	}

	return p
}

func mpnbpBuildScene(opts mpnbpOptions) (*scenemodel.Built, mpnbpReport, error) {
	resolved, err := mpnbpResolveOptions(opts)
	if err != nil {
		return nil, mpnbpReport{}, fmt.Errorf("gen mesh pinball: %w", err)
	}
	opts = resolved

	b := mpnbpNewBuckets()
	rng := mpnbpNewRNG(opts.Seed)
	mpnbpBuildPinball(b, opts, rng)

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

	pal := mpnbpBuildPalette(opts)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}
	glassMat := scenemodel.Material{
		Name:        "pinball_tempered_glass",
		BaseColor:   math3d.Vec4{X: pal.glass[0], Y: pal.glass[1], Z: pal.glass[2], W: 0.24},
		Roughness:   0.06,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	type mpnbpSpecMat struct {
		mesh *mpnbpSubmesh
		mat  scenemodel.Material
	}
	specs := []mpnbpSpecMat{
		{b.cabinetBody, makeMat("pinball_cabinet_body", pal.cabBody, pal.cabR, pal.cabM, math3d.Vec3{})},
		{b.playfield, makeMat("pinball_playfield", pal.playfield, pal.playR, pal.playM, math3d.Vec3{})},
		{b.chrome, makeMat("pinball_chrome_hardware", pal.chrome, pal.chromeR, pal.chromeM, math3d.Vec3{})},
		{b.coinDoor, makeMat("pinball_coin_door", pal.coinDoor, 0.42, 0.82, math3d.Vec3{})},
		{b.rubberAndButtons, makeMat("pinball_rubber_and_buttons", pal.rubber, 0.62, 0.04, math3d.Vec3{})},
		{b.trim, makeMat("pinball_accent_trim", pal.trim, pal.trimR, pal.trimM, math3d.Vec3{})},
		{b.glass, glassMat},
		{b.backglassGlow, makeMat("pinball_backglass_scoreboard", pal.backCol, 0.16, 0.06, pal.backEm)},
		{b.bumperGlow, makeMat("pinball_pop_bumper_caps", pal.bumpCol, 0.18, 0.05, pal.bumpEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pinball_machine")
	if err := root.AddChild(node); err != nil {
		return nil, mpnbpReport{}, fmt.Errorf("gen mesh pinball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pinball_machine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pinball_machine",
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

	rep := mpnbpReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mpnbpCleanVec3(bMin),
		BoundsMax:   mpnbpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpnbpWriteGLB(outPath string, opts mpnbpOptions) (mpnbpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpnbpReport{}, errors.New("gen mesh pinball: output path is required")
	}
	built, rep, err := mpnbpBuildScene(opts)
	if err != nil {
		return mpnbpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpnbpReport{}, fmt.Errorf("gen mesh pinball: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpnbpReport{}, fmt.Errorf("gen mesh pinball: mkdir: %w", err)
	}
	if err := mpnbpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpnbpReport{}, fmt.Errorf("gen mesh pinball: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpnbpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpinball-*.tmp")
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

func mpnbpCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
