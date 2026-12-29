package authormeshbook

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mchdDefaultStyle       = "wheel"
	mchdDefaultRadius      = 0.9
	mchdDefaultDrop        = 1.4
	mchdDefaultLights      = 8
	mchdDefaultTiers       = 1
	mchdDefaultLit         = true
	mchdDefaultSeed        = int64(1)
	mchdMinLights          = 4
	mchdMaxLights          = 16
	mchdMinTiers           = 1
	mchdMaxTiers           = 3
	mchdDefaultCandleColor = "#f2ead6"
	mchdDefaultGlowColor   = "#ff9e3d"
)

// MeshChandelierOptions configures BuildMeshChandelier and WriteMeshChandelierGLB.
type MeshChandelierOptions struct {
	Style       string  `json:"style,omitempty"`
	Radius      float64 `json:"radius,omitempty"`
	Drop        float64 `json:"drop,omitempty"`
	Lights      int     `json:"lights,omitempty"`
	Tiers       int     `json:"tiers,omitempty"`
	Lit         bool    `json:"lit"`
	FrameColor  string  `json:"frameColor,omitempty"`
	CandleColor string  `json:"candleColor,omitempty"`
	GlowColor   string  `json:"glowColor,omitempty"`
	Seed        int64   `json:"seed,omitempty"`
}

// DefaultMeshChandelierOptions returns the default procedural chandelier options.
func DefaultMeshChandelierOptions() MeshChandelierOptions {
	return MeshChandelierOptions{
		Style:       mchdDefaultStyle,
		Radius:      mchdDefaultRadius,
		Drop:        mchdDefaultDrop,
		Lights:      mchdDefaultLights,
		Tiers:       mchdDefaultTiers,
		Lit:         mchdDefaultLit,
		FrameColor:  "",
		CandleColor: mchdDefaultCandleColor,
		GlowColor:   mchdDefaultGlowColor,
		Seed:        mchdDefaultSeed,
	}
}

// MeshChandelierReport summarizes geometry, materials, and world bounds of a generated chandelier.
type MeshChandelierReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Drop      float64    `json:"drop"`
	Lights    int        `json:"lights"`
	Tiers     int        `json:"tiers"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchdResolvedOpts struct {
	style       string
	radius      float64
	drop        float64
	lights      int
	tiers       int
	lit         bool
	seed        int64
	frameColor  math3d.Vec4
	candleColor math3d.Vec4
	glowColor   math3d.Vec4
}

func mchdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchdParseHexColor(label, raw string) (math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mchdMustHexColor(raw string) math3d.Vec4 {
	c, err := mchdParseHexColor("color", raw)
	if err != nil {
		panic(err)
	}
	return c
}

func mchdDefaultFrameHex(style string) string {
	switch style {
	case "wheel":
		return "#5c3d24"
	case "gothic":
		return "#23252a"
	case "crystal":
		return "#b89448"
	case "candelabra":
		return "#c49e52"
	case "industrial":
		return "#3a3f47"
	default:
		return "#5c3d24"
	}
}

func mchdResolveOptions(opts MeshChandelierOptions) (mchdResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchdDefaultStyle
	}
	switch style {
	case "wheel", "gothic", "crystal", "candelabra", "industrial":
	default:
		return mchdResolvedOpts{}, fmt.Errorf("gen mesh chandelier: unknown style %q (want wheel, gothic, crystal, candelabra, or industrial)", opts.Style)
	}

	if !mchdIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mchdResolvedOpts{}, fmt.Errorf("gen mesh chandelier: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mchdIsFinite(opts.Drop) || opts.Drop <= 0 {
		return mchdResolvedOpts{}, fmt.Errorf("gen mesh chandelier: drop must be finite and > 0, got %v", opts.Drop)
	}
	if opts.Lights < mchdMinLights || opts.Lights > mchdMaxLights {
		return mchdResolvedOpts{}, fmt.Errorf("gen mesh chandelier: lights must be in %d..%d, got %d", mchdMinLights, mchdMaxLights, opts.Lights)
	}
	if opts.Tiers < mchdMinTiers || opts.Tiers > mchdMaxTiers {
		return mchdResolvedOpts{}, fmt.Errorf("gen mesh chandelier: tiers must be in %d..%d, got %d", mchdMinTiers, mchdMaxTiers, opts.Tiers)
	}

	frameRaw := strings.TrimSpace(opts.FrameColor)
	if frameRaw == "" {
		frameRaw = mchdDefaultFrameHex(style)
	}
	frameCol, err := mchdParseHexColor("frame-color", frameRaw)
	if err != nil {
		return mchdResolvedOpts{}, err
	}

	candleRaw := strings.TrimSpace(opts.CandleColor)
	if candleRaw == "" {
		candleRaw = mchdDefaultCandleColor
	}
	candleCol, err := mchdParseHexColor("candle-color", candleRaw)
	if err != nil {
		return mchdResolvedOpts{}, err
	}

	glowRaw := strings.TrimSpace(opts.GlowColor)
	if glowRaw == "" {
		glowRaw = mchdDefaultGlowColor
	}
	glowCol, err := mchdParseHexColor("glow-color", glowRaw)
	if err != nil {
		return mchdResolvedOpts{}, err
	}

	return mchdResolvedOpts{
		style:       style,
		radius:      opts.Radius,
		drop:        opts.Drop,
		lights:      opts.Lights,
		tiers:       opts.Tiers,
		lit:         opts.Lit,
		seed:        opts.Seed,
		frameColor:  frameCol,
		candleColor: candleCol,
		glowColor:   glowCol,
	}, nil
}

type mchdSlot struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mchdSlot) AddVert(p, n math3d.Vec3, u, v float32) uint32 {
	nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nl > 1e-12 {
		inv := float32(1.0 / nl)
		n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}
	} else {
		n = math3d.Vec3{Y: 1}
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (s *mchdSlot) AddTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mchdSlot) AddQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mchdVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mchdVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mchdVecScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mchdVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mchdVecDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mchdVecLen(a math3d.Vec3) float64 {
	return math.Sqrt(mchdVecDot(a, a))
}

func mchdVecNorm(a math3d.Vec3) math3d.Vec3 {
	l := mchdVecLen(a)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

// mchdBasis returns an orthonormal frame (u, v) perpendicular to unit vector dir.
func mchdBasis(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u := mchdVecNorm(mchdVecCross(ref, dir))
	v := mchdVecNorm(mchdVecCross(dir, u))
	return u, v
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (s *mchdSlot) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	c := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := [6]face{
		// +X
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z + hz},
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z - hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z + hz},
		}},
		// -X
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z + hz},
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z + hz},
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z - hz},
		}},
		// +Y
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z + hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z + hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z - hz},
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z - hz},
		}},
		// -Y
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z + hz},
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z + hz},
		}},
		// +Z
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z + hz},
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z + hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z + hz},
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z + hz},
		}},
		// -Z
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{
			{X: c.X + hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X - hx, Y: c.Y - hy, Z: c.Z - hz},
			{X: c.X - hx, Y: c.Y + hy, Z: c.Z - hz},
			{X: c.X + hx, Y: c.Y + hy, Z: c.Z - hz},
		}},
	}
	uv := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		v0 := s.AddVert(f.p[0], f.n, uv[0][0], uv[0][1])
		v1 := s.AddVert(f.p[1], f.n, uv[1][0], uv[1][1])
		v2 := s.AddVert(f.p[2], f.n, uv[2][0], uv[2][1])
		v3 := s.AddVert(f.p[3], f.n, uv[3][0], uv[3][1])
		s.AddQuad(v0, v1, v2, v3)
	}
}

// addOrientedBeam appends a closed rectangular beam from a to b with cross-section (width along horizontal u, height along v).
func (s *mchdSlot) AddOrientedBeam(a, b math3d.Vec3, width, height float64) {
	delta := mchdVecSub(b, a)
	length := mchdVecLen(delta)
	if length < 1e-7 {
		return
	}
	dir := mchdVecNorm(delta)
	u, v := mchdBasis(dir)
	hw := float32(width * 0.5)
	hh := float32(height * 0.5)

	corner := func(base math3d.Vec3, su, sv float32) math3d.Vec3 {
		return mchdVecAdd(base, mchdVecAdd(mchdVecScale(u, su*hw), mchdVecScale(v, sv*hh)))
	}
	// Four corners at a and b ordered CCW when looking from b back toward a (so +dir is out at b).
	// Wait: u x v = dir, so around +dir, (+u,+v) -> (-u,+v) -> (-u,-v) -> (+u,-v) is CCW looking down -dir.
	a0 := corner(a, +1, +1)
	a1 := corner(a, -1, +1)
	a2 := corner(a, -1, -1)
	a3 := corner(a, +1, -1)
	b0 := corner(b, +1, +1)
	b1 := corner(b, -1, +1)
	b2 := corner(b, -1, -1)
	b3 := corner(b, +1, -1)

	emitFace := func(p0, p1, p2, p3 math3d.Vec3) {
		n := mchdVecNorm(mchdVecCross(mchdVecSub(p1, p0), mchdVecSub(p2, p0)))
		i0 := s.AddVert(p0, n, 0, 0)
		i1 := s.AddVert(p1, n, 1, 0)
		i2 := s.AddVert(p2, n, 1, 1)
		i3 := s.AddVert(p3, n, 0, 1)
		s.AddQuad(i0, i1, i2, i3)
	}

	// Side faces: outward normals +v, -u, -v, +u.
	emitFace(a0, b0, b1, a1)
	emitFace(a1, b1, b2, a2)
	emitFace(a2, b2, b3, a3)
	emitFace(a3, b3, b0, a0)
	// End caps at b (+dir) and a (-dir).
	emitFace(b0, b3, b2, b1)
	emitFace(a0, a1, a2, a3)
}

// addTubeSegment appends a tapered cylinder/frustum between a (radius rA) and b (radius rB).
func (s *mchdSlot) AddTubeSegment(a, b math3d.Vec3, rA, rB float64, segs int, capA, capB bool) {
	delta := mchdVecSub(b, a)
	length := mchdVecLen(delta)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := mchdVecNorm(delta)
	u, v := mchdBasis(dir)
	slope := (rA - rB) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mchdVecAdd(mchdVecScale(u, ca), mchdVecScale(v, sa))
		nrm := mchdVecNorm(mchdVecAdd(radDir, mchdVecScale(dir, float32(slope))))
		pA := mchdVecAdd(a, mchdVecScale(radDir, float32(rA)))
		pB := mchdVecAdd(b, mchdVecScale(radDir, float32(rB)))
		uCoord := float32(i) / float32(segs)
		ringA[i] = s.AddVert(pA, nrm, uCoord, 0)
		ringB[i] = s.AddVert(pB, nrm, uCoord, 1)
	}
	// Verify winding: u x v = dir. As ang increases, radDir rotates from u toward v (+dir right-hand).
	// Tangent along ang is T_ang = -sin*u + cos*v.
	// T_ang x dir = (-sin*u + cos*v) x (u x v) = cos*u + sin*v = +radDir (OUTWARD!).
	// Therefore (ringA[i], ringA[i+1], ringB[i+1]) has outward normal!
	for i := 0; i < segs; i++ {
		s.AddQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	if capA && rA > 1e-6 {
		negDir := mchdVecScale(dir, -1)
		center := s.AddVert(a, negDir, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mchdVecAdd(mchdVecScale(u, ca), mchdVecScale(v, sa))
			p := mchdVecAdd(a, mchdVecScale(radDir, float32(rA)))
			capVerts[i] = s.AddVert(p, negDir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			// Looking down -dir, increasing ang is CW, so (center, next, i) is CCW with normal -dir.
			s.AddTri(center, capVerts[next], capVerts[i])
		}
	}

	if capB && rB > 1e-6 {
		center := s.AddVert(b, dir, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mchdVecAdd(mchdVecScale(u, ca), mchdVecScale(v, sa))
			p := mchdVecAdd(b, mchdVecScale(radDir, float32(rB)))
			capVerts[i] = s.AddVert(p, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.AddTri(center, capVerts[i], capVerts[next])
		}
	}
}

// addLathe revolves a 2D (radius, y) profile around the vertical axis (cx, *, cz).
// Profile must be ordered from bottom to top; points with r == 0 close the pole cleanly.
func (s *mchdSlot) AddLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)

	// Emit each profile segment independently so sharp creases (flat caps vs walls) get crisp normals.
	for i := 0; i < nProf-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-9 || (r0 < 1e-7 && r1 < 1e-7) {
			continue
		}
		// Outward normal in radial-vertical plane: (dy, -dr) / segLen.
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(i) / float32(nProf-1)
		v1 := float32(i+1) / float32(nProf-1)

		row0 := make([]uint32, segs+1)
		row1 := make([]uint32, segs+1)
		for k := 0; k <= segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := math3d.Vec3{
				X: float32(nr * ca),
				Y: float32(ny),
				Z: float32(nr * sa),
			}
			uCoord := float32(k) / float32(segs)
			p0 := math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)}
			p1 := math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)}
			row0[k] = s.AddVert(p0, nrm, uCoord, v0)
			row1[k] = s.AddVert(p1, nrm, uCoord, v1)
		}
		for k := 0; k < segs; k++ {
			if r0 < 1e-7 {
				// Bottom pole fan: (row0[k], row1[k], row1[k+1]).
				s.AddTri(row0[k], row1[k], row1[k+1])
			} else if r1 < 1e-7 {
				// Top pole fan: (row0[k], row1[k], row0[k+1]).
				s.AddTri(row0[k], row1[k], row0[k+1])
			} else {
				// Quad: T_u (row0->row1) x T_theta (k->k+1) points outward.
				s.AddQuad(row0[k], row1[k], row1[k+1], row0[k+1])
			}
		}
	}
}

// addPolygonalRing appends a closed rectangular-section horizontal ring centered at (0, centerY, 0).
func (s *mchdSlot) addPolygonalRing(centerY, innerR, outerR, height float64, segs int) {
	if outerR <= innerR || height <= 0 || segs < 3 {
		return
	}
	yBot := centerY - height*0.5
	yTop := centerY + height*0.5
	// Closed profile loop: bottom-inner -> bottom-outer -> top-outer -> top-inner -> bottom-inner.
	profile := [][2]float64{
		{innerR, yBot},
		{outerR, yBot},
		{outerR, yTop},
		{innerR, yTop},
		{innerR, yBot},
	}
	s.AddLathe(0, 0, profile, segs)
}

// addTorusRing appends a horizontal torus centered at (cx, cy, cz).
func (s *mchdSlot) AddTorusRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	profile := make([][2]float64, minorSegs+1)
	for j := 0; j <= minorSegs; j++ {
		// Sweep from bottom (-pi/2) -> outer (0) -> top (+pi/2) -> inner (pi) -> bottom (3pi/2)
		// so that the lathe profile travels CCW in the (r, y) plane and normals point outward.
		phi := -0.5*math.Pi + 2.0*math.Pi*float64(j)/float64(minorSegs)
		profile[j] = [2]float64{
			majorR + minorR*math.Cos(phi),
			cy + minorR*math.Sin(phi),
		}
	}
	s.AddLathe(cx, cz, profile, majorSegs)
}

// addSweepTube sweeps a circular cross-section along points with parallel-transport frames.
func (s *mchdSlot) addSweepTube(points []math3d.Vec3, radii []float64, segs int, capStart, capEnd bool) {
	n := len(points)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}

	tangents := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		var t math3d.Vec3
		switch i {
		case 0:
			t = mchdVecSub(points[1], points[0])
		case n - 1:
			t = mchdVecSub(points[n-1], points[n-2])
		default:
			t = mchdVecSub(points[i+1], points[i-1])
		}
		tangents[i] = mchdVecNorm(t)
	}

	// Parallel transport frame (u, v) along tangents.
	us := make([]math3d.Vec3, n)
	vs := make([]math3d.Vec3, n)
	us[0], vs[0] = mchdBasis(tangents[0])
	for i := 1; i < n; i++ {
		// Project previous u onto plane perpendicular to tangents[i].
		dot := float32(mchdVecDot(us[i-1], tangents[i]))
		proj := mchdVecSub(us[i-1], mchdVecScale(tangents[i], dot))
		if mchdVecLen(proj) < 1e-6 {
			us[i], vs[i] = mchdBasis(tangents[i])
		} else {
			us[i] = mchdVecNorm(proj)
			vs[i] = mchdVecNorm(mchdVecCross(tangents[i], us[i]))
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		ring := make([]uint32, segs+1)
		vCoord := float32(i) / float32(n-1)
		r := float32(radii[i])
		for k := 0; k <= segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			nrm := mchdVecAdd(mchdVecScale(us[i], ca), mchdVecScale(vs[i], sa))
			p := mchdVecAdd(points[i], mchdVecScale(nrm, r))
			ring[k] = s.AddVert(p, nrm, float32(k)/float32(segs), vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < n-1; i++ {
		for k := 0; k < segs; k++ {
			s.AddQuad(rings[i][k], rings[i][k+1], rings[i+1][k+1], rings[i+1][k])
		}
	}

	if capStart && radii[0] > 1e-6 {
		negT := mchdVecScale(tangents[0], -1)
		center := s.AddVert(points[0], negT, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		r := float32(radii[0])
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mchdVecAdd(mchdVecScale(us[0], ca), mchdVecScale(vs[0], sa))
			p := mchdVecAdd(points[0], mchdVecScale(radDir, r))
			capVerts[k] = s.AddVert(p, negT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for k := 0; k < segs; k++ {
			s.AddTri(center, capVerts[(k+1)%segs], capVerts[k])
		}
	}

	if capEnd && radii[n-1] > 1e-6 {
		endT := tangents[n-1]
		center := s.AddVert(points[n-1], endT, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		r := float32(radii[n-1])
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mchdVecAdd(mchdVecScale(us[n-1], ca), mchdVecScale(vs[n-1], sa))
			p := mchdVecAdd(points[n-1], mchdVecScale(radDir, r))
			capVerts[k] = s.AddVert(p, endT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for k := 0; k < segs; k++ {
			s.AddTri(center, capVerts[k], capVerts[(k+1)%segs])
		}
	}
}

// addChain appends alternating 90-degree-rotated oval chain links from a to b.
func (s *mchdSlot) addChain(a, b math3d.Vec3, linkPitch, linkWidth, wireR float64) {
	delta := mchdVecSub(b, a)
	length := mchdVecLen(delta)
	if length < 1e-5 || linkPitch <= 0 {
		return
	}
	dir := mchdVecNorm(delta)
	u, v := mchdBasis(dir)
	count := max(2, int(math.Round(length/linkPitch)))
	actualPitch := length / float64(count)
	halfLen := actualPitch * 0.65
	halfWid := linkWidth * 0.5

	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) * actualPitch
		center := mchdVecAdd(a, mchdVecScale(dir, float32(t)))
		planeAxis := u
		if i%2 == 1 {
			planeAxis = v
		}
		// Closed 8-point stadium loop representing one link.
		const pts = 8
		loop := make([]math3d.Vec3, pts+1)
		radii := make([]float64, pts+1)
		for k := 0; k <= pts; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(pts)
			along := float32(halfLen * math.Cos(ang))
			across := float32(halfWid * math.Sin(ang))
			loop[k] = mchdVecAdd(center, mchdVecAdd(mchdVecScale(dir, along), mchdVecScale(planeAxis, across)))
			radii[k] = wireR
		}
		s.addSweepTube(loop, radii, 5, false, false)
	}
}

// mchdAddCeilingCanopy emits a decorative ceiling rose/canopy whose top rests flush at Y = 0.
func mchdAddCeilingCanopy(metal *mchdSlot, scale float64) float64 {
	rTop := 0.11 * scale
	h := 0.085 * scale
	profile := [][2]float64{
		{0.0, -h},
		{0.022 * scale, -h},
		{0.026 * scale, -h * 0.72},
		{0.055 * scale, -h * 0.48},
		{rTop * 0.88, -h * 0.22},
		{rTop, -h * 0.08},
		{rTop, 0.0},
		{0.0, 0.0},
	}
	metal.AddLathe(0, 0, profile, 16)
	// Small hanging eye ring below canopy.
	metal.AddTorusRing(0, -h-0.018*scale, 0, 0.022*scale, 0.006*scale, 12, 6)
	return -h - 0.032*scale
}

// mchdAddCandleStation emits a drip pan / bobeche, pillar or taper wax candle, wick, and optional emissive flame.
func mchdAddCandleStation(
	metal, wax, glow *mchdSlot,
	cx, baseY, cz float64,
	panR, candleR, candleH float64,
	lit bool,
) {
	// Ornate drip pan / bobeche.
	panH := panR * 0.42
	panProfile := [][2]float64{
		{0.0, baseY},
		{panR * 0.42, baseY},
		{panR * 0.65, baseY + panH*0.35},
		{panR, baseY + panH*0.85},
		{panR * 0.96, baseY + panH},
		{candleR * 1.15, baseY + panH*0.55},
		{0.0, baseY + panH*0.55},
	}
	metal.AddLathe(cx, cz, panProfile, 14)

	candleBaseY := baseY + panH*0.52
	candleTopY := candleBaseY + candleH
	// Wax candle body with slight melted top lip.
	candleProfile := [][2]float64{
		{0.0, candleBaseY},
		{candleR, candleBaseY},
		{candleR * 0.98, candleTopY - candleH*0.12},
		{candleR * 1.04, candleTopY - candleH*0.04},
		{candleR * 0.92, candleTopY},
		{0.0, candleTopY - candleR*0.18},
	}
	wax.AddLathe(cx, cz, candleProfile, 12)

	// Dark wick.
	wickH := math.Max(0.012, candleR*0.55)
	metal.AddTubeSegment(
		math3d.Vec3{X: float32(cx), Y: float32(candleTopY - candleR*0.18), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(candleTopY + wickH), Z: float32(cz)},
		candleR*0.09, candleR*0.06, 6, false, true,
	)

	if lit && glow != nil {
		flameBaseY := candleTopY + wickH*0.45
		flameH := math.Max(0.055, candleR*2.4)
		flameR := math.Max(0.014, candleR*0.58)
		flameProfile := [][2]float64{
			{0.0, flameBaseY},
			{flameR * 0.72, flameBaseY + flameH*0.14},
			{flameR, flameBaseY + flameH*0.32},
			{flameR * 0.78, flameBaseY + flameH*0.58},
			{flameR * 0.34, flameBaseY + flameH*0.82},
			{0.0, flameBaseY + flameH},
		}
		glow.AddLathe(cx, cz, flameProfile, 10)
	}
}

func mchdBuildWheel(o mchdResolvedOpts, rng *rand.Rand) []*mchdSlot {
	wood := &mchdSlot{
		name:      "oak_wood",
		color:     o.frameColor,
		roughness: 0.78,
		metallic:  0.0,
	}
	iron := &mchdSlot{
		name:      "forged_iron",
		color:     mchdMustHexColor("#25272b"),
		roughness: 0.54,
		metallic:  0.86,
	}
	wax := &mchdSlot{
		name:      "candle_wax",
		color:     o.candleColor,
		roughness: 0.62,
		metallic:  0.0,
	}
	glow := &mchdSlot{
		name:      "flame_glow",
		color:     o.glowColor,
		roughness: 0.15,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: o.glowColor.X * 3.2, Y: o.glowColor.Y * 3.2, Z: o.glowColor.Z * 3.2},
	}

	R := o.radius
	wheelY := -o.drop
	rimW := math.Max(0.065, R*0.11)
	rimH := math.Max(0.075, R*0.125)
	innerR := math.Max(0.08, R-rimW)

	// Ceiling canopy at Y = 0.
	canopyScale := math.Max(0.75, math.Min(1.4, R/0.9))
	canopyBotY := mchdAddCeilingCanopy(iron, canopyScale)

	// Wooden wagon-wheel rim.
	wood.addPolygonalRing(wheelY, innerR, R, rimH, 24)

	// Upper & lower forged-iron reinforcement hoop bands around the wooden rim.
	bandH := rimH * 0.18
	bandThick := rimW * 0.12
	iron.addPolygonalRing(wheelY+rimH*0.36, R-0.002, R+bandThick, bandH, 24)
	iron.addPolygonalRing(wheelY-rimH*0.36, R-0.002, R+bandThick, bandH, 24)

	// Turned central oak hub and forged-iron hub collars.
	hubR := math.Max(0.07, R*0.14)
	hubH := rimH * 1.65
	hubProfile := [][2]float64{
		{0.0, wheelY - hubH*0.5},
		{hubR * 0.72, wheelY - hubH*0.5},
		{hubR, wheelY - hubH*0.28},
		{hubR, wheelY + hubH*0.28},
		{hubR * 0.72, wheelY + hubH*0.5},
		{0.0, wheelY + hubH*0.5},
	}
	wood.AddLathe(0, 0, hubProfile, 16)
	iron.addPolygonalRing(wheelY+hubH*0.34, hubR*0.78, hubR*0.95, hubH*0.14, 16)
	iron.addPolygonalRing(wheelY-hubH*0.34, hubR*0.78, hubR*0.95, hubH*0.14, 16)

	// Iron drop finial beneath hub.
	finialTop := wheelY - hubH*0.5
	finialLen := math.Max(0.08, R*0.14)
	finialProfile := [][2]float64{
		{0.0, finialTop - finialLen},
		{hubR * 0.24, finialTop - finialLen*0.58},
		{hubR * 0.14, finialTop - finialLen*0.22},
		{hubR * 0.36, finialTop},
		{0.0, finialTop},
	}
	iron.AddLathe(0, 0, finialProfile, 12)

	// Radial wooden spokes connecting hub to inner rim.
	spokeCount := min(8, max(4, o.lights))
	spokeW := rimW * 0.42
	spokeH := rimH * 0.46
	for i := 0; i < spokeCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokeCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(hubR * 0.75 * ca), Y: float32(wheelY), Z: float32(hubR * 0.75 * sa)}
		p1 := math3d.Vec3{X: float32((innerR + 0.01) * ca), Y: float32(wheelY), Z: float32((innerR + 0.01) * sa)}
		wood.AddOrientedBeam(p0, p1, spokeW, spokeH)
	}

	// Suspension chains rising from 4 rim shackles to a central collector ring below the canopy.
	collectorY := canopyBotY - math.Max(0.10, o.drop*0.18)
	if collectorY <= wheelY+rimH*0.8 {
		collectorY = (canopyBotY + wheelY) * 0.5
	}
	iron.AddTorusRing(0, collectorY, 0, 0.04*canopyScale, 0.009*canopyScale, 14, 6)
	iron.addChain(
		math3d.Vec3{Y: float32(canopyBotY)},
		math3d.Vec3{Y: float32(collectorY + 0.025*canopyScale)},
		0.055*canopyScale, 0.028*canopyScale, 0.006*canopyScale,
	)

	chainCount := 4
	midRimR := (innerR + R) * 0.5
	for i := 0; i < chainCount; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(chainCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		shacklePos := math3d.Vec3{
			X: float32(midRimR * ca),
			Y: float32(wheelY + rimH*0.52),
			Z: float32(midRimR * sa),
		}
		iron.AddTorusRing(midRimR*ca, wheelY+rimH*0.52, midRimR*sa, 0.022*canopyScale, 0.006*canopyScale, 10, 5)
		topPos := math3d.Vec3{
			X: float32(0.032 * canopyScale * ca),
			Y: float32(collectorY),
			Z: float32(0.032 * canopyScale * sa),
		}
		iron.addChain(shacklePos, topPos, 0.065*canopyScale, 0.026*canopyScale, 0.0055*canopyScale)
	}

	// Pillar candles around the wheel rim with forged-iron strap brackets and drip pans.
	panR := math.Max(0.048, math.Min(0.085, (2.0*math.Pi*R/float64(o.lights))*0.24))
	candleR := panR * 0.44
	baseCandleH := math.Max(0.11, R*0.17)
	for i := 0; i < o.lights; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(o.lights)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx, cz := midRimR*ca, midRimR*sa
		// Forged-iron reinforcement strap wrapping the rim under each candle.
		iron.AddOrientedBeam(
			math3d.Vec3{X: float32((innerR - 0.005) * ca), Y: float32(wheelY + rimH*0.51), Z: float32((innerR - 0.005) * sa)},
			math3d.Vec3{X: float32((R + bandThick + 0.005) * ca), Y: float32(wheelY + rimH*0.51), Z: float32((R + bandThick + 0.005) * sa)},
			panR*0.65, 0.012,
		)
		candleH := baseCandleH * (0.82 + 0.36*rng.Float64())
		mchdAddCandleStation(iron, wax, glow, cx, wheelY+rimH*0.52, cz, panR, candleR, candleH, o.lit)
	}

	slots := []*mchdSlot{wood, iron, wax}
	if o.lit {
		slots = append(slots, glow)
	}
	return slots
}

func mchdBuildGothic(o mchdResolvedOpts, rng *rand.Rand) []*mchdSlot {
	iron := &mchdSlot{
		name:      "forged_iron",
		color:     o.frameColor,
		roughness: 0.52,
		metallic:  0.88,
	}
	wax := &mchdSlot{
		name:      "candle_wax",
		color:     o.candleColor,
		roughness: 0.60,
		metallic:  0.0,
	}
	glow := &mchdSlot{
		name:      "flame_glow",
		color:     o.glowColor,
		roughness: 0.15,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: o.glowColor.X * 3.4, Y: o.glowColor.Y * 3.4, Z: o.glowColor.Z * 3.4},
	}

	R := o.radius
	scale := math.Max(0.7, math.Min(1.4, R/0.9))
	canopyBotY := mchdAddCeilingCanopy(iron, scale)

	tierStep := math.Min(0.38*scale, o.drop*0.26)
	topTierY := -o.drop + float64(o.tiers-1)*tierStep
	collectorY := canopyBotY - math.Max(0.08, (canopyBotY-topTierY)*0.22)
	if collectorY <= topTierY+0.12 {
		collectorY = (canopyBotY + topTierY) * 0.5
	}

	// Central suspension chain from canopy to collector ring.
	iron.AddTorusRing(0, collectorY, 0, 0.042*scale, 0.009*scale, 14, 6)
	iron.addChain(
		math3d.Vec3{Y: float32(canopyBotY)},
		math3d.Vec3{Y: float32(collectorY + 0.025*scale)},
		0.055*scale, 0.028*scale, 0.006*scale,
	)

	// Central gothic iron core shaft running through all tiers with a pointed finial below.
	bottomTierY := -o.drop
	spireBotY := bottomTierY - math.Max(0.16, R*0.24)
	coreTopY := topTierY + 0.16*scale
	iron.AddTubeSegment(
		math3d.Vec3{Y: float32(bottomTierY - 0.04)},
		math3d.Vec3{Y: float32(coreTopY)},
		0.024*scale, 0.020*scale, 10, true, true,
	)
	// Pointed gothic spire finial below lowest tier.
	spireProfile := [][2]float64{
		{0.0, spireBotY},
		{0.016 * scale, spireBotY + 0.07*scale},
		{0.042 * scale, bottomTierY - 0.06*scale},
		{0.024 * scale, bottomTierY - 0.02*scale},
		{0.0, bottomTierY - 0.02*scale},
	}
	iron.AddLathe(0, 0, spireProfile, 8)

	var prevTierR float64
	var prevTierY float64

	for t := 0; t < o.tiers; t++ {
		tierR := R * (1.0 - 0.24*float64(t))
		tierY := bottomTierY + float64(t)*tierStep
		tierLights := max(4, o.lights-2*t)

		bandThick := math.Max(0.018, tierR*0.028)
		bandH := math.Max(0.028, tierR*0.038)
		sep := math.Max(0.09, tierR*0.13)
		yLow := tierY - sep*0.5
		yHigh := tierY + sep*0.5

		// Twin forged-iron cathedral rings.
		iron.addPolygonalRing(yLow, tierR-bandThick, tierR, bandH, 28)
		iron.addPolygonalRing(yHigh, tierR-bandThick, tierR, bandH, 28)

		// Vertical spiked gothic pickets and pointed arches around the ring.
		picketCount := tierLights * 2
		for i := 0; i < picketCount; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(picketCount)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pr := tierR - bandThick*0.5
			pBot := math3d.Vec3{X: float32(pr * ca), Y: float32(yLow - sep*0.28), Z: float32(pr * sa)}
			pTop := math3d.Vec3{X: float32(pr * ca), Y: float32(yHigh + sep*0.42), Z: float32(pr * sa)}
			// Vertical forged iron bar.
			iron.AddTubeSegment(
				math3d.Vec3{X: float32(pr * ca), Y: float32(yLow), Z: float32(pr * sa)},
				math3d.Vec3{X: float32(pr * ca), Y: float32(yHigh), Z: float32(pr * sa)},
				0.008*scale, 0.008*scale, 6, false, false,
			)
			// Top & bottom gothic spikes.
			iron.AddTubeSegment(
				math3d.Vec3{X: float32(pr * ca), Y: float32(yHigh), Z: float32(pr * sa)},
				pTop,
				0.010*scale, 0.001, 6, false, true,
			)
			iron.AddTubeSegment(
				math3d.Vec3{X: float32(pr * ca), Y: float32(yLow), Z: float32(pr * sa)},
				pBot,
				0.009*scale, 0.001, 6, false, true,
			)

			// Pointed gothic arch scrollwork connecting to next picket.
			nextAng := 2.0 * math.Pi * float64(i+1) / float64(picketCount)
			midAng := 0.5 * (ang + nextAng)
			archPts := []math3d.Vec3{
				{X: float32(pr * math.Cos(ang)), Y: float32(yLow + bandH*0.4), Z: float32(pr * math.Sin(ang))},
				{X: float32(pr * math.Cos(ang*0.7+midAng*0.3)), Y: float32(tierY + sep*0.18), Z: float32(pr * math.Sin(ang*0.7+midAng*0.3))},
				{X: float32(pr * math.Cos(midAng)), Y: float32(yHigh - bandH*0.15), Z: float32(pr * math.Sin(midAng))},
				{X: float32(pr * math.Cos(nextAng*0.7+midAng*0.3)), Y: float32(tierY + sep*0.18), Z: float32(pr * math.Sin(nextAng*0.7+midAng*0.3))},
				{X: float32(pr * math.Cos(nextAng)), Y: float32(yLow + bandH*0.4), Z: float32(pr * math.Sin(nextAng))},
			}
			archRad := []float64{0.0055 * scale, 0.0055 * scale, 0.0055 * scale, 0.0055 * scale, 0.0055 * scale}
			iron.addSweepTube(archPts, archRad, 5, true, true)
		}

		// Radial iron spider struts connecting ring to central core.
		strutCount := 4
		for i := 0; i < strutCount; i++ {
			ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(strutCount)
			ca, sa := math.Cos(ang), math.Sin(ang)
			iron.AddOrientedBeam(
				math3d.Vec3{Y: float32(tierY)},
				math3d.Vec3{X: float32((tierR - bandThick*0.5) * ca), Y: float32(tierY), Z: float32((tierR - bandThick*0.5) * sa)},
				0.016*scale, 0.022*scale,
			)
		}

		// Candles mounted on the upper iron ring.
		panR := math.Max(0.042, math.Min(0.075, (2.0*math.Pi*tierR/float64(tierLights))*0.23))
		candleR := panR * 0.42
		baseCandleH := math.Max(0.11, R*0.16)
		for i := 0; i < tierLights; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(tierLights)
			ca, sa := math.Cos(ang), math.Sin(ang)
			cr := tierR + panR*0.25
			// Small horizontal bracket arm from ring to candle pan.
			iron.AddOrientedBeam(
				math3d.Vec3{X: float32((tierR - bandThick) * ca), Y: float32(yHigh), Z: float32((tierR - bandThick) * sa)},
				math3d.Vec3{X: float32(cr * ca), Y: float32(yHigh), Z: float32(cr * sa)},
				0.018*scale, 0.016*scale,
			)
			candleH := baseCandleH * (0.80 + 0.40*rng.Float64())
			mchdAddCandleStation(iron, wax, glow, cr*ca, yHigh+0.008*scale, cr*sa, panR, candleR, candleH, o.lit)
		}

		// Chains linking tiers together.
		if t > 0 {
			for i := 0; i < 4; i++ {
				ang := (float64(i) + 0.5) * 2.0 * math.Pi / 4.0
				ca, sa := math.Cos(ang), math.Sin(ang)
				pLower := math3d.Vec3{X: float32(prevTierR * ca), Y: float32(prevTierY + sep*0.5), Z: float32(prevTierR * sa)}
				pUpper := math3d.Vec3{X: float32(tierR * ca), Y: float32(yLow), Z: float32(tierR * sa)}
				iron.addChain(pLower, pUpper, 0.055*scale, 0.022*scale, 0.005*scale)
			}
		}
		prevTierR = tierR
		prevTierY = tierY
	}

	// Suspension chains from topmost tier to collector ring.
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / 4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pFrom := math3d.Vec3{X: float32(prevTierR * ca), Y: float32(prevTierY + 0.05*scale), Z: float32(prevTierR * sa)}
		pTo := math3d.Vec3{X: float32(0.034 * scale * ca), Y: float32(collectorY), Z: float32(0.034 * scale * sa)}
		iron.addChain(pFrom, pTo, 0.062*scale, 0.025*scale, 0.0055*scale)
	}

	slots := []*mchdSlot{iron, wax}
	if o.lit {
		slots = append(slots, glow)
	}
	return slots
}

func mchdAddCrystalPrism(crystal, brass *mchdSlot, cx, topY, cz, dropLen, radius float64) {
	// Thin brass pin from topY to prism top.
	pinLen := dropLen * 0.25
	brass.AddTubeSegment(
		math3d.Vec3{X: float32(cx), Y: float32(topY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(topY - pinLen), Z: float32(cz)},
		radius*0.12, radius*0.12, 5, false, false,
	)
	pTop := topY - pinLen
	pBot := topY - dropLen
	prismH := pTop - pBot
	// 6-sided faceted diamond/teardrop crystal prism.
	profile := [][2]float64{
		{0.0, pBot},
		{radius, pBot + prismH*0.35},
		{radius * 0.72, pBot + prismH*0.78},
		{0.0, pTop},
	}
	crystal.AddLathe(cx, cz, profile, 6)
}

func mchdBuildCrystal(o mchdResolvedOpts, rng *rand.Rand) []*mchdSlot {
	brass := &mchdSlot{
		name:      "antique_brass",
		color:     o.frameColor,
		roughness: 0.28,
		metallic:  0.90,
	}
	crystal := &mchdSlot{
		name:      "crystal_glass",
		color:     mchdMustHexColor("#ddeeff"),
		roughness: 0.06,
		metallic:  0.05,
	}
	wax := &mchdSlot{
		name:      "candle_wax",
		color:     o.candleColor,
		roughness: 0.58,
		metallic:  0.0,
	}
	glow := &mchdSlot{
		name:      "flame_glow",
		color:     o.glowColor,
		roughness: 0.14,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: o.glowColor.X * 3.5, Y: o.glowColor.Y * 3.5, Z: o.glowColor.Z * 3.5},
	}

	R := o.radius
	scale := math.Max(0.7, math.Min(1.4, R/0.9))
	canopyBotY := mchdAddCeilingCanopy(brass, scale)

	bottomTierY := -o.drop
	tierStep := math.Min(0.36*scale, o.drop*0.25)
	topTierY := bottomTierY + float64(o.tiers-1)*tierStep

	// Central brass chain from canopy to crown collar, then turned brass baluster column.
	crownY := math.Min(canopyBotY-0.08*scale, topTierY+0.26*scale)
	if crownY > canopyBotY-0.05*scale {
		crownY = canopyBotY - 0.05*scale
	}
	brass.addChain(
		math3d.Vec3{Y: float32(canopyBotY)},
		math3d.Vec3{Y: float32(crownY)},
		0.05*scale, 0.024*scale, 0.005*scale,
	)

	// Turned brass central stem spanning crownY down to bottom finial mount.
	stemBotY := bottomTierY - 0.14*scale
	colProfile := [][2]float64{
		{0.0, stemBotY},
		{0.032 * scale, stemBotY},
		{0.068 * scale, stemBotY + 0.05*scale},
		{0.048 * scale, bottomTierY},
		{0.024 * scale, bottomTierY + 0.08*scale},
		{0.036 * scale, (bottomTierY + crownY) * 0.5},
		{0.022 * scale, crownY - 0.04*scale},
		{0.044 * scale, crownY},
		{0.0, crownY + 0.02*scale},
	}
	brass.AddLathe(0, 0, colProfile, 16)

	// Large faceted bottom crystal finial drop.
	mchdAddCrystalPrism(crystal, brass, 0, stemBotY, 0, 0.16*scale, 0.045*scale)

	for t := 0; t < o.tiers; t++ {
		tierR := R * (1.0 - 0.26*float64(t))
		tierY := bottomTierY + float64(t)*tierStep
		tierLights := max(4, o.lights-2*t)

		// Brass collar hub for this tier.
		hubR := 0.068 * scale * (1.0 - 0.12*float64(t))
		brass.AddTorusRing(0, tierY-0.04*scale, 0, hubR, 0.022*scale, 16, 8)

		panR := math.Max(0.042, math.Min(0.072, (2.0*math.Pi*tierR/float64(tierLights))*0.24))
		candleR := panR * 0.36
		baseCandleH := math.Max(0.12, R*0.18)

		tipPos := make([]math3d.Vec3, tierLights)
		for i := 0; i < tierLights; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(tierLights)
			ca, sa := math.Cos(ang), math.Sin(ang)

			// Graceful S-curved brass arm sweeping out and down then curving up to the bobeche.
			const armSteps = 10
			pts := make([]math3d.Vec3, armSteps)
			rads := make([]float64, armSteps)
			armDip := math.Max(0.10, tierR*0.24)
			for k := 0; k < armSteps; k++ {
				u := float64(k) / float64(armSteps-1)
				// Smooth monotonic S-curve in (r, y) from u=0 to u=1.
				s := 0.15*u + 0.85*(3*u*u-2*u*u*u)
				rad := hubR*0.8 + (tierR-hubR*0.8)*s
				yOff := -armDip*math.Sin(u*math.Pi) + 0.06*scale*u*u
				pts[k] = math3d.Vec3{
					X: float32(rad * ca),
					Y: float32(tierY - 0.04*scale + yOff),
					Z: float32(rad * sa),
				}
				rads[k] = (0.014 - 0.005*u) * scale
			}
			brass.addSweepTube(pts, rads, 8, true, true)

			tip := pts[armSteps-1]
			tipPos[i] = tip
			candleH := baseCandleH * (0.85 + 0.30*rng.Float64())
			mchdAddCandleStation(brass, wax, glow, float64(tip.X), float64(tip.Y), float64(tip.Z), panR, candleR, candleH, o.lit)

			// Hanging faceted crystal prism beneath each bobeche.
			mchdAddCrystalPrism(crystal, brass, float64(tip.X), float64(tip.Y), float64(tip.Z), 0.11*scale, 0.018*scale)
		}

		// Crystal festoon garlands draping between adjacent arms.
		for i := 0; i < tierLights; i++ {
			a := tipPos[i]
			b := tipPos[(i+1)%tierLights]
			const beads = 5
			sag := math.Max(0.05, tierR*0.12)
			for k := 1; k < beads; k++ {
				u := float64(k) / float64(beads)
				px := float64(a.X)*(1-u) + float64(b.X)*u
				py := float64(a.Y)*(1-u) + float64(b.Y)*u - sag*math.Sin(u*math.Pi)
				pz := float64(a.Z)*(1-u) + float64(b.Z)*u
				beadR := 0.014 * scale
				// Faceted octagonal crystal bead.
				profile := [][2]float64{
					{0.0, py - beadR*1.1},
					{beadR, py},
					{0.0, py + beadR*1.1},
				}
				crystal.AddLathe(px, pz, profile, 6)
			}
		}
	}

	slots := []*mchdSlot{brass, crystal, wax}
	if o.lit {
		slots = append(slots, glow)
	}
	return slots
}

func mchdBuildCandelabra(o mchdResolvedOpts, rng *rand.Rand) []*mchdSlot {
	brass := &mchdSlot{
		name:      "ornate_brass",
		color:     o.frameColor,
		roughness: 0.26,
		metallic:  0.92,
	}
	wax := &mchdSlot{
		name:      "candle_wax",
		color:     o.candleColor,
		roughness: 0.60,
		metallic:  0.0,
	}
	glow := &mchdSlot{
		name:      "flame_glow",
		color:     o.glowColor,
		roughness: 0.14,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: o.glowColor.X * 3.3, Y: o.glowColor.Y * 3.3, Z: o.glowColor.Z * 3.3},
	}

	// Grounded at Y = 0; rises upward to o.drop (vertical height).
	R := o.radius
	H := o.drop
	scale := math.Max(0.4, math.Min(1.6, H/1.2))
	baseR := math.Max(0.10, math.Min(R*0.65, H*0.24))
	stemTopY := H * 0.78
	branchHubY := H * 0.56

	// Ornate pedestal base and baluster central stem starting strictly at Y = 0.
	stemProfile := [][2]float64{
		{0.0, 0.0},
		{baseR, 0.0},
		{baseR, H * 0.025},
		{baseR * 0.86, H * 0.055},
		{baseR * 0.52, H * 0.11},
		{baseR * 0.28, H * 0.17},
		{baseR * 0.36, H * 0.25},
		{baseR * 0.20, H * 0.36},
		{baseR * 0.24, branchHubY - H*0.03},
		{baseR * 0.34, branchHubY},
		{baseR * 0.22, branchHubY + H*0.04},
		{baseR * 0.18, stemTopY - H*0.04},
		{baseR * 0.26, stemTopY},
		{0.0, stemTopY},
	}
	brass.AddLathe(0, 0, stemProfile, 20)

	panR := math.Max(0.038, math.Min(0.072, R*0.14))
	candleR := panR * 0.38
	baseCandleH := math.Max(0.09, H*0.16)

	// Central crown candle on top of the main stem.
	centerCandleH := baseCandleH * (0.95 + 0.18*rng.Float64())
	mchdAddCandleStation(brass, wax, glow, 0, stemTopY, 0, panR*1.08, candleR, centerCandleH, o.lit)

	// Radial S-curved candle branches around the central stem (lights - 1 outer branches).
	outerCount := o.lights - 1
	branchTipY := stemTopY - H*0.06
	for i := 0; i < outerCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(outerCount)
		ca, sa := math.Cos(ang), math.Sin(ang)

		const steps = 10
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for k := 0; k < steps; k++ {
			u := float64(k) / float64(steps-1)
			rad := baseR*0.24 + (R-baseR*0.24)*math.Sin(u*math.Pi*0.5)
			yVal := branchHubY + (branchTipY-branchHubY)*(u*u) - H*0.10*math.Sin(u*math.Pi)
			pts[k] = math3d.Vec3{
				X: float32(rad * ca),
				Y: float32(yVal),
				Z: float32(rad * sa),
			}
			rads[k] = (0.015 - 0.005*u) * scale
		}
		brass.addSweepTube(pts, rads, 8, true, true)

		tip := pts[steps-1]
		candleH := baseCandleH * (0.80 + 0.32*rng.Float64())
		mchdAddCandleStation(brass, wax, glow, float64(tip.X), float64(tip.Y), float64(tip.Z), panR, candleR, candleH, o.lit)
	}

	slots := []*mchdSlot{brass, wax}
	if o.lit {
		slots = append(slots, glow)
	}
	return slots
}

func mchdBuildIndustrial(o mchdResolvedOpts, rng *rand.Rand) []*mchdSlot {
	steel := &mchdSlot{
		name:      "brushed_steel",
		color:     o.frameColor,
		roughness: 0.42,
		metallic:  0.86,
	}
	diffuser := &mchdSlot{
		name:      "lamp_diffuser",
		color:     o.candleColor,
		roughness: 0.32,
		metallic:  0.0,
	}
	glow := &mchdSlot{
		name:      "bulb_glow",
		color:     o.glowColor,
		roughness: 0.12,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: o.glowColor.X * 3.6, Y: o.glowColor.Y * 3.6, Z: o.glowColor.Z * 3.6},
	}

	R := o.radius
	scale := math.Max(0.7, math.Min(1.5, R/0.9))
	beamSpan := 2.0 * R
	beamY := -o.drop * 0.72
	beamH := 0.065 * scale
	beamW := 0.055 * scale

	// Twin ceiling mount plates at Y = 0 and vertical steel suspension rods.
	rodX := R * 0.68
	plateH := 0.025 * scale
	for _, sx := range []float64{-rodX, rodX} {
		// Ceiling flange plate flush with Y = 0.
		steel.AddBox(sx, -plateH*0.5, 0, 0.12*scale, plateH, 0.12*scale)
		// Vertical suspension rod down to main steel beam.
		steel.AddTubeSegment(
			math3d.Vec3{X: float32(sx), Y: float32(-plateH), Z: 0},
			math3d.Vec3{X: float32(sx), Y: float32(beamY + beamH*0.5), Z: 0},
			0.011*scale, 0.011*scale, 8, false, false,
		)
		// Mounting clamp collar on beam.
		steel.AddBox(sx, beamY+beamH*0.62, 0, 0.06*scale, 0.03*scale, beamW*1.35)
	}

	// Main horizontal steel I-beam (top flange, web, bottom flange).
	flangeH := beamH * 0.24
	steel.AddBox(0, beamY+beamH*0.5-flangeH*0.5, 0, beamSpan, flangeH, beamW)
	steel.AddBox(0, beamY, 0, beamSpan, beamH-2*flangeH, beamW*0.34)
	steel.AddBox(0, beamY-beamH*0.5+flangeH*0.5, 0, beamSpan, flangeH, beamW)

	// Pendant lamps distributed cleanly along the beam (1 row up to 8 lights, 2 rows for > 8).
	rows := 1
	if o.lights > 8 {
		rows = 2
	}
	perRow := (o.lights + rows - 1) / rows
	shadeR := math.Max(0.075, math.Min(0.16*scale, (beamSpan/float64(max(perRow, 2)))*0.38))
	shadeH := shadeR * 0.82
	rowOffsetZ := 0.0
	if rows == 2 {
		rowOffsetZ = shadeR * 1.15
		// Crossbars linking the two rows.
		for _, sx := range []float64{-rodX, 0, rodX} {
			steel.AddBox(sx, beamY, 0, 0.035*scale, beamH*0.65, rowOffsetZ*2.2)
		}
	}

	baseCordLen := math.Max(0.12, o.drop*0.28-shadeH)
	for i := 0; i < o.lights; i++ {
		row := i % rows
		col := i / rows
		colsInRow := perRow
		if row == rows-1 && o.lights%rows != 0 {
			colsInRow = o.lights % rows
		}
		var px float64
		if colsInRow == 1 {
			px = 0
		} else {
			u := float64(col) / float64(colsInRow-1)
			px = -R*0.86 + u*(R*1.72)
		}
		pz := 0.0
		if rows == 2 {
			if row == 0 {
				pz = -rowOffsetZ
			} else {
				pz = rowOffsetZ
			}
		}

		// Slight deterministic cord drop variation from seed.
		cordLen := baseCordLen * (0.90 + 0.20*rng.Float64())
		shadeTopY := beamY - beamH*0.5 - cordLen
		shadeBotY := shadeTopY - shadeH

		// Drop conduit cord & socket housing.
		steel.AddTubeSegment(
			math3d.Vec3{X: float32(px), Y: float32(beamY - beamH*0.5), Z: float32(pz)},
			math3d.Vec3{X: float32(px), Y: float32(shadeTopY), Z: float32(pz)},
			0.008*scale, 0.008*scale, 6, false, false,
		)

		// Domed industrial metal shade (outer + rolled lip + inner reflector).
		shadeProfile := [][2]float64{
			{0.0, shadeTopY + shadeH*0.18},
			{shadeR * 0.24, shadeTopY + shadeH*0.18},
			{shadeR * 0.26, shadeTopY},
			{shadeR * 0.56, shadeTopY - shadeH*0.24},
			{shadeR * 0.88, shadeTopY - shadeH*0.62},
			{shadeR, shadeBotY + shadeH*0.06},
			{shadeR * 1.03, shadeBotY},
			{shadeR * 0.94, shadeBotY},
			{shadeR * 0.52, shadeTopY - shadeH*0.28},
			{0.0, shadeTopY - shadeH*0.12},
		}
		// Reverse order so profile travels bottom-to-top? Notice:
		// We want outer surface going up? Let's order bottom->top explicitly!
		_ = shadeProfile
		orderedShade := [][2]float64{
			{0.0, shadeTopY - shadeH*0.12},
			{shadeR * 0.52, shadeTopY - shadeH*0.28},
			{shadeR * 0.94, shadeBotY},
			{shadeR * 1.03, shadeBotY},
			{shadeR, shadeBotY + shadeH*0.06},
			{shadeR * 0.88, shadeTopY - shadeH*0.62},
			{shadeR * 0.56, shadeTopY - shadeH*0.24},
			{shadeR * 0.26, shadeTopY},
			{shadeR * 0.24, shadeTopY + shadeH*0.18},
			{0.0, shadeTopY + shadeH*0.18},
		}
		steel.AddLathe(px, pz, orderedShade, 16)

		// Frosted diffuser dome nested inside the shade.
		diffR := shadeR * 0.55
		diffH := shadeH * 0.45
		diffTop := shadeTopY - shadeH*0.22
		diffBot := diffTop - diffH
		diffProfile := [][2]float64{
			{0.0, diffBot},
			{diffR * 0.72, diffBot + diffH*0.18},
			{diffR, diffBot + diffH*0.55},
			{diffR * 0.85, diffTop},
			{0.0, diffTop},
		}
		diffuser.AddLathe(px, pz, diffProfile, 12)

		// Emissive glowing bulb core protruding slightly below the diffuser when lit.
		if o.lit {
			bulbR := diffR * 0.62
			bulbTop := diffBot + diffH*0.25
			bulbBot := shadeBotY - bulbR*0.55
			bulbH := bulbTop - bulbBot
			bulbProfile := [][2]float64{
				{0.0, bulbBot},
				{bulbR * 0.75, bulbBot + bulbH*0.18},
				{bulbR, bulbBot + bulbH*0.52},
				{bulbR * 0.72, bulbTop},
				{0.0, bulbTop},
			}
			glow.AddLathe(px, pz, bulbProfile, 12)
		}
	}

	slots := []*mchdSlot{steel, diffuser}
	if o.lit {
		slots = append(slots, glow)
	}
	return slots
}

// BuildMeshChandelier constructs a procedural chandelier scene model and summary report.
func BuildMeshChandelier(opts MeshChandelierOptions) (*scenemodel.Built, MeshChandelierReport, error) {
	o, err := mchdResolveOptions(opts)
	if err != nil {
		return nil, MeshChandelierReport{}, err
	}

	rng := rand.New(rand.NewSource(o.seed))

	var slots []*mchdSlot
	switch o.style {
	case "wheel":
		slots = mchdBuildWheel(o, rng)
	case "gothic":
		slots = mchdBuildGothic(o, rng)
	case "crystal":
		slots = mchdBuildCrystal(o, rng)
	case "candelabra":
		slots = mchdBuildCandelabra(o, rng)
	case "industrial":
		slots = mchdBuildIndustrial(o, rng)
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.positions) == 0 || len(sl.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.positions,
			Normals:   sl.normals,
			UVs:       sl.uvs,
			Indices:   authorwinding.FaceOutward(sl.positions, sl.normals, sl.indices),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshChandelierReport{}, fmt.Errorf("gen mesh chandelier: style %q produced no geometry", o.style)
	}

	for axis := range 3 {
		bMin[axis] = mchdCleanZero(bMin[axis])
		bMax[axis] = mchdCleanZero(bMax[axis])
	}

	nodeName := "chandelier_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshChandelierReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := MeshChandelierReport{
		Style:     o.style,
		Radius:    o.radius,
		Drop:      o.drop,
		Lights:    o.lights,
		Tiers:     o.tiers,
		Lit:       o.lit,
		Seed:      o.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, report, nil
}

// WriteMeshChandelierGLB generates a procedural chandelier and writes it atomically as a GLB file.
func WriteMeshChandelierGLB(outPath string, opts MeshChandelierOptions) (MeshChandelierReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshChandelierReport{}, fmt.Errorf("gen mesh chandelier: output path is required")
	}
	built, report, err := BuildMeshChandelier(opts)
	if err != nil {
		return MeshChandelierReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChandelierReport{}, fmt.Errorf("gen mesh chandelier: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChandelierReport{}, err
	}
	if err := mchdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChandelierReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mchdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchandelier-*.tmp")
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
