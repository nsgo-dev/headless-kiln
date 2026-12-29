package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhlmStyleGreathelm = "greathelm"
	mhlmStyleViking    = "viking"
	mhlmStyleSpartan   = "spartan"
	mhlmStyleKabuto    = "kabuto"
	mhlmStyleScifi     = "scifi"

	mhlmDefaultRadius      = 0.13
	mhlmMinRadius          = 0.03
	mhlmMaxRadius          = 2.0
	mhlmDefaultShellColor  = "#8c929c"
	mhlmDefaultTrimColor   = "#c9a24b"
	mhlmDefaultAccentColor = "#b82e2e"

	mhlmEps = 1e-12
)

// MeshHelmOptions configures BuildMeshHelm and WriteMeshHelmGLB
// (procedural RPG, historical, and sci-fi helmet generator).
type MeshHelmOptions struct {
	// Style selects the helmet archetype: "greathelm", "viking", "spartan",
	// "kabuto", or "scifi" (default "greathelm").
	Style string
	// Radius is the skull/bowl outer radius in metres in [0.03, 2.0] (default 0.13).
	Radius float64
	// Crest adds style-specific crests/attachments when true (default true):
	// crown ridge on greathelm, curved horns on viking, horsehair plume on spartan,
	// gilded crescent kuwagata on kabuto, and dorsal fin + comms antenna on scifi.
	Crest bool
	// ShellColor is the sRGB #RRGGBB base color for the primary armor shell
	// (default "#8c929c").
	ShellColor string
	// TrimColor is the sRGB #RRGGBB base color for reinforcing bands, rivets,
	// and metallic trim (default "#c9a24b").
	TrimColor string
	// AccentColor is the sRGB #RRGGBB base color for plumes, horns, crests,
	// or visor accents (default "#b82e2e").
	AccentColor string
	// Seed controls deterministic subtle proportion variation (default 0).
	Seed int64
}

// DefaultMeshHelmOptions returns the default procedural helmet options.
func DefaultMeshHelmOptions() MeshHelmOptions {
	return MeshHelmOptions{
		Style:       mhlmStyleGreathelm,
		Radius:      mhlmDefaultRadius,
		Crest:       true,
		ShellColor:  mhlmDefaultShellColor,
		TrimColor:   mhlmDefaultTrimColor,
		AccentColor: mhlmDefaultAccentColor,
		Seed:        0,
	}
}

// MeshHelmReport summarizes a BuildMeshHelm or WriteMeshHelmGLB run.
type MeshHelmReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Radius      float64    `json:"radius"`
	Crest       bool       `json:"crest"`
	ShellColor  string     `json:"shellColor"`
	TrimColor   string     `json:"trimColor"`
	AccentColor string     `json:"accentColor"`
	Seed        int64      `json:"seed"`
	Materials   int        `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

func mhlmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhlmCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mhlmCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mhlmParseHexColor(raw, field string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mhlmNormalizeOptions(o *MeshHelmOptions) (shellCol, trimCol, accentCol math3d.Vec4, err error) {
	o.Style = strings.ToLower(strings.TrimSpace(o.Style))
	if o.Style == "" {
		o.Style = mhlmStyleGreathelm
	}
	switch o.Style {
	case mhlmStyleGreathelm, mhlmStyleViking, mhlmStyleSpartan, mhlmStyleKabuto, mhlmStyleScifi:
	default:
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf(
			"gen mesh helm: unsupported style %q (want greathelm, viking, spartan, kabuto, or scifi)", o.Style)
	}
	if !mhlmIsFinite(o.Radius) || o.Radius < mhlmMinRadius || o.Radius > mhlmMaxRadius {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf(
			"gen mesh helm: radius %g must be in [%g, %g]", o.Radius, mhlmMinRadius, mhlmMaxRadius)
	}
	if strings.TrimSpace(o.ShellColor) == "" {
		o.ShellColor = mhlmDefaultShellColor
	}
	if strings.TrimSpace(o.TrimColor) == "" {
		o.TrimColor = mhlmDefaultTrimColor
	}
	if strings.TrimSpace(o.AccentColor) == "" {
		o.AccentColor = mhlmDefaultAccentColor
	}
	o.ShellColor, shellCol, err = mhlmParseHexColor(o.ShellColor, "shell-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.TrimColor, trimCol, err = mhlmParseHexColor(o.TrimColor, "trim-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.AccentColor, accentCol, err = mhlmParseHexColor(o.AccentColor, "accent-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	return shellCol, trimCol, accentCol, nil
}

// mhlmRNG is a deterministic xorshift64* PRNG for subtle geometry variation.
type mhlmRNG struct {
	state uint64
}

func mhlmNewRNG(seed int64) *mhlmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mhlmRNG{state: s}
}

func (r *mhlmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

// rangeF returns a deterministic float64 in [lo, hi].
func (r *mhlmRNG) RangeF(lo, hi float64) float64 {
	u := float64(r.NextU64()>>11) / float64(uint64(1)<<53)
	return lo + u*(hi-lo)
}

type mhlmVec3 struct {
	x, y, z float64
}

func mhlmAdd(a, b mhlmVec3) mhlmVec3 { return mhlmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhlmSub(a, b mhlmVec3) mhlmVec3 { return mhlmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhlmScale(v mhlmVec3, s float64) mhlmVec3 { return mhlmVec3{v.x * s, v.y * s, v.z * s} }

func mhlmDot(a, b mhlmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mhlmCross(a, b mhlmVec3) mhlmVec3 {
	return mhlmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mhlmLen(v mhlmVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mhlmNorm(v mhlmVec3) (mhlmVec3, bool) {
	l := mhlmLen(v)
	if l < mhlmEps {
		return mhlmVec3{}, false
	}
	return mhlmVec3{v.x / l, v.y / l, v.z / l}, true
}

func mhlmBoxUV(p, n mhlmVec3, invScale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n.x), math.Abs(n.y), math.Abs(n.z)
	var u, v float64
	switch {
	case ay >= ax && ay >= az:
		u, v = p.x*invScale, p.z*invScale
	case ax >= az:
		u, v = p.z*invScale, p.y*invScale
	default:
		u, v = p.x*invScale, p.y*invScale
	}
	return math3d.Vec2{
		X: mhlmCleanZero32(float32(0.5 + 0.5*u)),
		Y: mhlmCleanZero32(float32(0.5 + 0.5*v)),
	}
}

type mhlmMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	uvInv     float64
}

func mhlmNewBuilder(radius float64) mhlmMeshBuilder {
	inv := 1.0 / (2.5 * radius)
	if !mhlmIsFinite(inv) || inv <= 0 {
		inv = 1.0
	}
	return mhlmMeshBuilder{uvInv: inv}
}

func (b *mhlmMeshBuilder) AddTri(p0, p1, p2 mhlmVec3) {
	n, ok := mhlmNorm(mhlmCross(mhlmSub(p1, p0), mhlmSub(p2, p0)))
	if !ok {
		return
	}
	base := uint32(len(b.positions))
	nf := math3d.Vec3{
		X: mhlmCleanZero32(float32(n.x)),
		Y: mhlmCleanZero32(float32(n.y)),
		Z: mhlmCleanZero32(float32(n.z)),
	}
	pts := [3]mhlmVec3{p0, p1, p2}
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: mhlmCleanZero32(float32(p.x)),
			Y: mhlmCleanZero32(float32(p.y)),
			Z: mhlmCleanZero32(float32(p.z)),
		})
		b.normals = append(b.normals, nf)
		b.uvs = append(b.uvs, mhlmBoxUV(p, n, b.uvInv))
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mhlmMeshBuilder) AddQuad(p0, p1, p2, p3 mhlmVec3) {
	n, ok := mhlmNorm(mhlmCross(mhlmSub(p1, p0), mhlmSub(p2, p0)))
	if !ok {
		n, ok = mhlmNorm(mhlmCross(mhlmSub(p2, p0), mhlmSub(p3, p0)))
		if !ok {
			return
		}
	}
	base := uint32(len(b.positions))
	nf := math3d.Vec3{
		X: mhlmCleanZero32(float32(n.x)),
		Y: mhlmCleanZero32(float32(n.y)),
		Z: mhlmCleanZero32(float32(n.z)),
	}
	pts := [4]mhlmVec3{p0, p1, p2, p3}
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: mhlmCleanZero32(float32(p.x)),
			Y: mhlmCleanZero32(float32(p.y)),
			Z: mhlmCleanZero32(float32(p.z)),
		})
		b.normals = append(b.normals, nf)
		b.uvs = append(b.uvs, mhlmBoxUV(p, n, b.uvInv))
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mhlmMeshBuilder) AddQuadUV(p0, p1, p2, p3 mhlmVec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n, ok := mhlmNorm(mhlmCross(mhlmSub(p1, p0), mhlmSub(p2, p0)))
	if !ok {
		n, ok = mhlmNorm(mhlmCross(mhlmSub(p2, p0), mhlmSub(p3, p0)))
		if !ok {
			return
		}
	}
	base := uint32(len(b.positions))
	nf := math3d.Vec3{
		X: mhlmCleanZero32(float32(n.x)),
		Y: mhlmCleanZero32(float32(n.y)),
		Z: mhlmCleanZero32(float32(n.z)),
	}
	pts := [4]mhlmVec3{p0, p1, p2, p3}
	uvs := [4]math3d.Vec2{uv0, uv1, uv2, uv3}
	for i, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: mhlmCleanZero32(float32(p.x)),
			Y: mhlmCleanZero32(float32(p.y)),
			Z: mhlmCleanZero32(float32(p.z)),
		})
		b.normals = append(b.normals, nf)
		b.uvs = append(b.uvs, math3d.Vec2{
			X: mhlmCleanZero32(uvs[i].X),
			Y: mhlmCleanZero32(uvs[i].Y),
		})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

// addOrientedBox adds an oriented rectangular prism centered at c with orthonormal
// axes ux, uy, uz (ux × uy = uz) and half-extents (hx, hy, hz).
func (b *mhlmMeshBuilder) AddOrientedBox(c, ux, uy, uz mhlmVec3, hx, hy, hz float64) {
	if hx <= mhlmEps || hy <= mhlmEps || hz <= mhlmEps {
		return
	}
	pt := func(sx, sy, sz float64) mhlmVec3 {
		return mhlmAdd(c, mhlmAdd(mhlmScale(ux, sx*hx), mhlmAdd(mhlmScale(uy, sy*hy), mhlmScale(uz, sz*hz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	b.AddQuad(p001, p101, p111, p011) // +uz
	b.AddQuad(p100, p000, p010, p110) // -uz
	b.AddQuad(p101, p100, p110, p111) // +ux
	b.AddQuad(p000, p001, p011, p010) // -ux
	b.AddQuad(p011, p111, p110, p010) // +uy
	b.AddQuad(p000, p100, p101, p001) // -uy
}

func (b *mhlmMeshBuilder) AddBox(c mhlmVec3, hx, hy, hz float64) {
	b.AddOrientedBox(c, mhlmVec3{1, 0, 0}, mhlmVec3{0, 1, 0}, mhlmVec3{0, 0, 1}, hx, hy, hz)
}

// addSphere adds an axis-aligned ellipsoid centered at c with radii (rx, ry, rz).
func (b *mhlmMeshBuilder) AddSphere(c mhlmVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= mhlmEps || ry <= mhlmEps || rz <= mhlmEps {
		return
	}
	if uSegs < 6 {
		uSegs = 6
	}
	if vSegs < 4 {
		vSegs = 4
	}
	ringPt := func(vi, ui int) (mhlmVec3, math3d.Vec2) {
		v := float64(vi) / float64(vSegs)
		u := float64(ui) / float64(uSegs)
		theta := (v - 0.5) * math.Pi // -pi/2 (bottom) to +pi/2 (top)
		phi := u * 2.0 * math.Pi
		ct := math.Cos(theta)
		st := math.Sin(theta)
		return mhlmVec3{
			x: c.x + rx*ct*math.Sin(phi),
			y: c.y + ry*st,
			z: c.z + rz*ct*math.Cos(phi),
		}, math3d.Vec2{X: float32(u), Y: float32(v)}
	}
	for vi := 0; vi < vSegs; vi++ {
		for ui := 0; ui < uSegs; ui++ {
			p00, uv00 := ringPt(vi, ui)
			p01, uv01 := ringPt(vi, ui+1)
			p11, uv11 := ringPt(vi+1, ui+1)
			p10, uv10 := ringPt(vi+1, ui)
			if vi == 0 {
				b.AddTri(p00, p11, p10)
			} else if vi == vSegs-1 {
				b.AddTri(p00, p01, p10)
			} else {
				b.AddQuadUV(p00, p01, p11, p10, uv00, uv01, uv11, uv10)
			}
		}
	}
}

type mhlmProfPt struct {
	r float64
	y float64
}

// addThickRevolve builds a watertight double-walled surface of revolution around +Y
// from an outer (r, y) profile (ordered bottom to top), scaled in X/Z by (scaleX, scaleZ),
// offset inward by thickness, spanning [phiStart, phiEnd] (phi=0 is +Z, phi=+pi/2 is +X).
func (b *mhlmMeshBuilder) addThickRevolve(
	outer []mhlmProfPt,
	thickness, scaleX, scaleZ float64,
	segs int,
	phiStart, phiEnd float64,
	closedPhi bool,
) {
	n := len(outer)
	if n < 2 || segs < 3 {
		return
	}
	inner := make([]mhlmProfPt, n)
	for i := 0; i < n; i++ {
		var dr, dy float64
		if i == 0 {
			dr = outer[1].r - outer[0].r
			dy = outer[1].y - outer[0].y
		} else if i == n-1 {
			dr = outer[n-1].r - outer[n-2].r
			dy = outer[n-1].y - outer[n-2].y
		} else {
			dr = outer[i+1].r - outer[i-1].r
			dy = outer[i+1].y - outer[i-1].y
		}
		// Outward profile normal in (r, y) plane for bottom-to-top profile: (dy, -dr)
		nl := math.Hypot(dr, dy)
		nr, ny := 1.0, 0.0
		if nl > mhlmEps {
			nr = dy / nl
			ny = -dr / nl
		}
		ir := outer[i].r - thickness*nr
		iy := outer[i].y - thickness*ny
		if outer[i].r <= mhlmEps {
			ir = 0
			iy = outer[i].y - thickness
		} else if ir < 0 {
			ir = 0
		}
		inner[i] = mhlmProfPt{r: ir, y: iy}
	}

	eval := func(p mhlmProfPt, phi float64) mhlmVec3 {
		return mhlmVec3{
			x: p.r * scaleX * math.Sin(phi),
			y: p.y,
			z: p.r * scaleZ * math.Cos(phi),
		}
	}

	phis := make([]float64, segs+1)
	for j := 0; j <= segs; j++ {
		t := float64(j) / float64(segs)
		if closedPhi && j == segs {
			phis[j] = phiStart
		} else {
			phis[j] = phiStart + t*(phiEnd-phiStart)
		}
	}

	// Outer wall and inner wall.
	for i := 0; i < n-1; i++ {
		v0 := float32(i) / float32(n-1)
		v1 := float32(i+1) / float32(n-1)
		for j := 0; j < segs; j++ {
			u0 := float32(j) / float32(segs)
			u1 := float32(j+1) / float32(segs)
			phi0, phi1 := phis[j], phis[j+1]

			o00 := eval(outer[i], phi0)
			o01 := eval(outer[i], phi1)
			o11 := eval(outer[i+1], phi1)
			o10 := eval(outer[i+1], phi0)
			if outer[i].r <= mhlmEps {
				b.AddTri(o00, o11, o10)
			} else if outer[i+1].r <= mhlmEps {
				b.AddTri(o00, o01, o10)
			} else {
				b.AddQuadUV(o00, o01, o11, o10,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
			}

			i00 := eval(inner[i], phi0)
			i01 := eval(inner[i], phi1)
			i11 := eval(inner[i+1], phi1)
			i10 := eval(inner[i+1], phi0)
			if inner[i].r <= mhlmEps {
				b.AddTri(i00, i10, i11)
			} else if inner[i+1].r <= mhlmEps {
				b.AddTri(i00, i10, i01)
			} else {
				b.AddQuadUV(i00, i10, i11, i01,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u1, Y: v0})
			}
		}
	}

	// Bottom rim connecting outer[0] to inner[0] (outward normal -Y).
	if outer[0].r > mhlmEps || inner[0].r > mhlmEps {
		for j := 0; j < segs; j++ {
			phi0, phi1 := phis[j], phis[j+1]
			b.AddQuad(
				eval(outer[0], phi0),
				eval(inner[0], phi0),
				eval(inner[0], phi1),
				eval(outer[0], phi1),
			)
		}
	}

	// Top rim connecting outer[n-1] to inner[n-1] if open at top.
	if outer[n-1].r > mhlmEps {
		for j := 0; j < segs; j++ {
			phi0, phi1 := phis[j], phis[j+1]
			b.AddQuad(
				eval(outer[n-1], phi0),
				eval(outer[n-1], phi1),
				eval(inner[n-1], phi1),
				eval(inner[n-1], phi0),
			)
		}
	}

	// Angular end caps if open in phi.
	if !closedPhi {
		phi0, phi1 := phis[0], phis[segs]
		for i := 0; i < n-1; i++ {
			b.AddQuad(
				eval(outer[i], phi0),
				eval(outer[i+1], phi0),
				eval(inner[i+1], phi0),
				eval(inner[i], phi0),
			)
			b.AddQuad(
				eval(outer[i], phi1),
				eval(inner[i], phi1),
				eval(inner[i+1], phi1),
				eval(outer[i+1], phi1),
			)
		}
	}
}

type mhlmTubeNode struct {
	pos mhlmVec3
	rx  float64
	ry  float64
}

// addSweptTube sweeps an elliptical cross-section (rx along right, ry along up)
// along spine nodes using parallel-transport frames.
func (b *mhlmMeshBuilder) addSweptTube(nodes []mhlmTubeNode, radialSegs int, capStart, capEnd bool) {
	n := len(nodes)
	if n < 2 || radialSegs < 3 {
		return
	}

	tangents := make([]mhlmVec3, n)
	for i := 0; i < n; i++ {
		var d mhlmVec3
		switch i {
		case 0:
			d = mhlmSub(nodes[1].pos, nodes[0].pos)
		case n - 1:
			d = mhlmSub(nodes[n-1].pos, nodes[n-2].pos)
		default:
			d = mhlmSub(nodes[i+1].pos, nodes[i-1].pos)
		}
		t, ok := mhlmNorm(d)
		if !ok {
			t = mhlmVec3{0, 1, 0}
		}
		tangents[i] = t
	}

	rights := make([]mhlmVec3, n)
	ups := make([]mhlmVec3, n)
	ref := mhlmVec3{0, 1, 0}
	if math.Abs(mhlmDot(tangents[0], ref)) > 0.92 {
		ref = mhlmVec3{1, 0, 0}
	}
	r0, ok := mhlmNorm(mhlmCross(ref, tangents[0]))
	if !ok {
		r0 = mhlmVec3{1, 0, 0}
	}
	u0, _ := mhlmNorm(mhlmCross(tangents[0], r0))
	// Ensure right × up = tangent
	if mhlmDot(mhlmCross(r0, u0), tangents[0]) < 0 {
		u0 = mhlmScale(u0, -1)
	}
	rights[0], ups[0] = r0, u0

	for i := 1; i < n; i++ {
		prevR := rights[i-1]
		t := tangents[i]
		// Project previous right onto plane perpendicular to t.
		proj := mhlmSub(prevR, mhlmScale(t, mhlmDot(prevR, t)))
		r, ok := mhlmNorm(proj)
		if !ok {
			r = prevR
		}
		u, _ := mhlmNorm(mhlmCross(t, r))
		if mhlmDot(mhlmCross(r, u), t) < 0 {
			u = mhlmScale(u, -1)
		}
		rights[i], ups[i] = r, u
	}

	ringPt := func(i, j int) mhlmVec3 {
		a := 2.0 * math.Pi * float64(j%radialSegs) / float64(radialSegs)
		ca, sa := math.Cos(a), math.Sin(a)
		off := mhlmAdd(mhlmScale(rights[i], nodes[i].rx*ca), mhlmScale(ups[i], nodes[i].ry*sa))
		return mhlmAdd(nodes[i].pos, off)
	}

	for i := 0; i < n-1; i++ {
		v0 := float32(i) / float32(n-1)
		v1 := float32(i+1) / float32(n-1)
		for j := 0; j < radialSegs; j++ {
			u0 := float32(j) / float32(radialSegs)
			u1 := float32(j+1) / float32(radialSegs)
			p00 := ringPt(i, j)
			p01 := ringPt(i, j+1)
			p11 := ringPt(i+1, j+1)
			p10 := ringPt(i+1, j)
			b.AddQuadUV(p00, p01, p11, p10,
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
		}
	}

	if capStart && (nodes[0].rx > mhlmEps || nodes[0].ry > mhlmEps) {
		c := nodes[0].pos
		for j := 0; j < radialSegs; j++ {
			b.AddTri(c, ringPt(0, j+1), ringPt(0, j))
		}
	}
	if capEnd && (nodes[n-1].rx > mhlmEps || nodes[n-1].ry > mhlmEps) {
		c := nodes[n-1].pos
		for j := 0; j < radialSegs; j++ {
			b.AddTri(c, ringPt(n-1, j), ringPt(n-1, j+1))
		}
	}
}

// addTorusBand adds a circular/elliptical band around +Y at height y with
// radii (radX, radZ) and rectangular cross-section (thickR, halfH).
func (b *mhlmMeshBuilder) addTorusBand(y, radX, radZ, thickR, halfH float64, segs int, phiStart, phiEnd float64, closedPhi bool) {
	prof := []mhlmProfPt{
		{r: 1.0, y: y - halfH},
		{r: 1.0, y: y + halfH},
	}
	b.addThickRevolve(prof, thickR, radX, radZ, segs, phiStart, phiEnd, closedPhi)
}

func (b *mhlmMeshBuilder) Mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

// -----------------------------------------------------------------------------
// Style 1: Medieval Crusader / Knight Greathelm
// -----------------------------------------------------------------------------

func mhlmBuildGreathelm(shell, trim, accent *mhlmMeshBuilder, r float64, crest bool, rng *mhlmRNG) {
	flare := rng.RangeF(1.09, 1.15)
	crownH := r * rng.RangeF(1.02, 1.08)
	chinY := -r * rng.RangeF(1.06, 1.14)
	scaleZ := 1.08
	thick := r * 0.085

	// Main cylindrical flat-topped greathelm barrel with subtle crown chamfer.
	barrel := []mhlmProfPt{
		{r: r * flare, y: chinY},
		{r: r * (flare - 0.04), y: chinY * 0.45},
		{r: r * 1.03, y: r * 0.25},
		{r: r * 1.00, y: crownH * 0.88},
		{r: r * 0.92, y: crownH * 0.98},
		{r: r * 0.55, y: crownH * 1.02},
		{r: 0, y: crownH * 1.03},
	}
	shell.addThickRevolve(barrel, thick, 1.0, scaleZ, 32, 0, 2*math.Pi, true)

	// Brass crown band and base rim band.
	trim.addTorusBand(crownH*0.86, r*1.03, r*1.03*scaleZ, r*0.045, r*0.055, 32, 0, 2*math.Pi, true)
	trim.addTorusBand(chinY+r*0.06, r*(flare+0.025), r*(flare+0.025)*scaleZ, r*0.045, r*0.055, 32, 0, 2*math.Pi, true)

	// Recessed eye-slit visor opening on +Z front (dark backing plate + brass brow/cheek lips).
	visorY := r * 0.14
	visorProf := []mhlmProfPt{
		{r: r * 1.055, y: visorY - r*0.065},
		{r: r * 1.055, y: visorY + r*0.065},
	}
	accent.addThickRevolve(visorProf, r*0.03, 1.0, scaleZ, 16, -0.58, 0.58, false)
	// Upper and lower eye-slit reinforcement lips.
	trim.addTorusBand(visorY+r*0.085, r*1.085, r*1.085*scaleZ, r*0.05, r*0.032, 16, -0.64, 0.64, false)
	trim.addTorusBand(visorY-r*0.085, r*1.085, r*1.085*scaleZ, r*0.05, r*0.032, 16, -0.64, 0.64, false)

	// Reinforced vertical cross-faceplate bar (crown to chin) along +Z.
	frontZ := r * 1.07 * scaleZ
	barH := (crownH*0.88 - (chinY + r*0.05)) * 0.5
	barMidY := (crownH*0.88 + chinY + r*0.05) * 0.5
	trim.AddBox(mhlmVec3{0, barMidY, frontZ + r*0.025}, r*0.085, barH, r*0.04)

	// Cross horizontal brow bar across the face.
	trim.addTorusBand(visorY+r*0.24, r*1.07, r*1.07*scaleZ, r*0.04, r*0.045, 16, -0.78, 0.78, false)

	// Breathing ridge / ventilation louver slats on lower left and right cheeks.
	for _, side := range []float64{-1.0, 1.0} {
		for row := 0; row < 3; row++ {
			vy := -r*0.26 - float64(row)*r*0.20
			phi := side * (0.28 + float64(row)*0.02)
			rad := r * (1.06 + float64(row)*0.025)
			cx := rad * math.Sin(phi)
			cz := rad * scaleZ * math.Cos(phi)
			trim.AddSphere(mhlmVec3{cx, vy, cz}, r*0.038, r*0.022, r*0.038, 8, 6)
		}
		// Side vertical reinforcement rib.
		trim.addTorusBand(barMidY, r*1.06, r*1.06*scaleZ, r*0.035, barH*0.88, 6,
			side*math.Pi*0.5-0.06, side*math.Pi*0.5+0.06, false)
	}

	// Decorative brass rivets along the crown band.
	for k := 0; k < 12; k++ {
		phi := float64(k) * (2.0 * math.Pi / 12.0)
		rx := r * 1.045 * math.Sin(phi)
		rz := r * 1.045 * scaleZ * math.Cos(phi)
		trim.AddSphere(mhlmVec3{rx, crownH * 0.86, rz}, r*0.028, r*0.028, r*0.028, 8, 6)
	}

	// Optional crown ridge crest across the flat top.
	if crest {
		nodes := make([]mhlmTubeNode, 9)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			z := (t*2.0 - 1.0) * r * 0.92 * scaleZ
			arch := math.Sin(t * math.Pi)
			y := crownH*1.02 + r*0.18*arch
			nodes[i] = mhlmTubeNode{
				pos: mhlmVec3{0, y, z},
				rx:  r * (0.045 + 0.025*arch),
				ry:  r * (0.06 + 0.08*arch),
			}
		}
		trim.addSweptTube(nodes, 10, true, true)
		// Central accent stripe along the ridge.
		accent.AddBox(mhlmVec3{0, crownH*1.02 + r*0.15, 0}, r*0.025, r*0.06, r*0.55*scaleZ)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Viking Riveted Spangenhelm with Sweeping Horns
// -----------------------------------------------------------------------------

func mhlmBuildViking(shell, trim, accent *mhlmMeshBuilder, r float64, crest bool, rng *mhlmRNG) {
	domeH := r * rng.RangeF(1.04, 1.12)
	scaleZ := 1.06
	thick := r * 0.075

	// Rounded ogival spangenhelm dome.
	dome := make([]mhlmProfPt, 11)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		ang := t * math.Pi * 0.5
		rad := r * 1.04 * math.Cos(ang)
		if i == 10 {
			rad = 0
		}
		y := -r*0.06 + (domeH+r*0.06)*math.Pow(math.Sin(ang), 0.92)
		dome[i] = mhlmProfPt{r: rad, y: y}
	}
	shell.addThickRevolve(dome, thick, 1.0, scaleZ, 32, 0, 2*math.Pi, true)

	// Riveted iron brow band.
	trim.addTorusBand(-r*0.02, r*1.075, r*1.075*scaleZ, r*0.048, r*0.095, 32, 0, 2*math.Pi, true)

	// Four spangenhelm meridian iron straps converging at the apex + apex finial.
	for k := 0; k < 4; k++ {
		phi := float64(k) * math.Pi * 0.5
		nodes := make([]mhlmTubeNode, 9)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			ang := t * math.Pi * 0.49
			rad := r * 1.06 * math.Cos(ang)
			y := -r*0.02 + (domeH+r*0.04)*math.Pow(math.Sin(ang), 0.92)
			nodes[i] = mhlmTubeNode{
				pos: mhlmVec3{rad * math.Sin(phi), y, rad * scaleZ * math.Cos(phi)},
				rx:  r * 0.055,
				ry:  r * 0.025,
			}
		}
		trim.addSweptTube(nodes, 8, true, true)
	}
	trim.AddSphere(mhlmVec3{0, domeH + r*0.05, 0}, r*0.09, r*0.09, r*0.09, 12, 8)

	// Brow rivets.
	for k := 0; k < 16; k++ {
		phi := float64(k) * (2.0 * math.Pi / 16.0)
		trim.AddSphere(
			mhlmVec3{r * 1.09 * math.Sin(phi), -r * 0.02, r * 1.09 * scaleZ * math.Cos(phi)},
			r*0.026, r*0.026, r*0.026, 8, 6,
		)
	}

	// Nasal guard dropping down +Z.
	nasal := []mhlmTubeNode{
		{pos: mhlmVec3{0, -r * 0.02, r * 1.07 * scaleZ}, rx: r * 0.10, ry: r * 0.032},
		{pos: mhlmVec3{0, -r * 0.28, r * 1.10 * scaleZ}, rx: r * 0.085, ry: r * 0.03},
		{pos: mhlmVec3{0, -r * 0.56, r * 1.06 * scaleZ}, rx: r * 0.065, ry: r * 0.028},
	}
	trim.addSweptTube(nasal, 8, true, true)

	// Spectacle eye-guard arches framing both eyes.
	for _, side := range []float64{-1.0, 1.0} {
		eyeArc := make([]mhlmTubeNode, 9)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			a := -0.15 + t*math.Pi*1.15
			ex := side * (r*0.36 + r*0.24*math.Cos(a))
			ey := -r*0.24 - r*0.18*math.Sin(a)
			ez := r*1.04*scaleZ - r*0.14*math.Abs(ex/r)
			eyeArc[i] = mhlmTubeNode{
				pos: mhlmVec3{ex, ey, ez},
				rx:  r * 0.035,
				ry:  r * 0.035,
			}
		}
		trim.addSweptTube(eyeArc, 8, true, true)

		// Hinged side cheek plates.
		cheekProf := []mhlmProfPt{
			{r: r * 0.90, y: -r * 0.78},
			{r: r * 1.00, y: -r * 0.42},
			{r: r * 1.04, y: -r * 0.06},
		}
		phiMid := side * math.Pi * 0.48
		shell.addThickRevolve(cheekProf, r*0.055, 1.0, scaleZ, 8, phiMid-0.38, phiMid+0.38, false)
	}

	// Short rear neck guard.
	neckProf := []mhlmProfPt{
		{r: r * 1.12, y: -r * 0.55},
		{r: r * 1.06, y: -r * 0.25},
		{r: r * 1.04, y: -r * 0.06},
	}
	shell.addThickRevolve(neckProf, r*0.055, 1.0, scaleZ, 12, math.Pi*0.72, math.Pi*1.28, false)

	// Optional sweeping curved Viking side horns.
	if crest {
		hornSpread := rng.RangeF(1.0, 1.12)
		hornLift := rng.RangeF(1.0, 1.12)
		for _, side := range []float64{-1.0, 1.0} {
			// Brass mounting collar at temple.
			collar := []mhlmTubeNode{
				{pos: mhlmVec3{side * r * 0.90, r * 0.34, r * 0.08}, rx: r * 0.21, ry: r * 0.21},
				{pos: mhlmVec3{side * r * 1.10, r * 0.38, r * 0.14}, rx: r * 0.19, ry: r * 0.19},
			}
			trim.addSweptTube(collar, 12, true, true)

			// Tapered curved horn sweeping outward, forward, and upward.
			const steps = 14
			horn := make([]mhlmTubeNode, steps)
			for i := 0; i < steps; i++ {
				t := float64(i) / float64(steps-1)
				rad := r * 0.175 * math.Pow(1.0-0.88*t, 0.85)
				hx := side * r * (1.02 + 1.15*hornSpread*math.Sin(t*math.Pi*0.62) - 0.25*t*t)
				hy := r * (0.36 + 0.12*t + 1.15*hornLift*t*t)
				hz := r * (0.12 + 0.65*math.Sin(t*math.Pi*0.85))
				horn[i] = mhlmTubeNode{
					pos: mhlmVec3{hx, hy, hz},
					rx:  rad,
					ry:  rad * 0.92,
				}
			}
			accent.addSweptTube(horn, 12, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Classical Greek Spartan Corinthian Helmet
// -----------------------------------------------------------------------------

func mhlmBuildSpartan(shell, trim, accent *mhlmMeshBuilder, r float64, crest bool, rng *mhlmRNG) {
	domeH := r * rng.RangeF(1.12, 1.20)
	scaleZ := 1.09
	thick := r * 0.07

	// High-domed Corinthian skull bowl with slight waist carination above brow.
	skull := []mhlmProfPt{
		{r: r * 0.98, y: r * 0.08},
		{r: r * 1.04, y: r * 0.24},
		{r: r * 1.06, y: r * 0.48},
		{r: r * 0.98, y: r * 0.76},
		{r: r * 0.78, y: r * 0.98},
		{r: r * 0.44, y: domeH * 0.96},
		{r: 0, y: domeH},
	}
	shell.addThickRevolve(skull, thick, 1.0, scaleZ, 32, 0, 2*math.Pi, true)

	// Flared rear neck guard (-Z).
	neck := []mhlmProfPt{
		{r: r * 1.18, y: -r * 0.78},
		{r: r * 1.05, y: -r * 0.45},
		{r: r * 0.98, y: -r * 0.12},
		{r: r * 0.98, y: r * 0.10},
	}
	shell.addThickRevolve(neck, thick, 1.0, scaleZ, 16, math.Pi*0.65, math.Pi*1.35, false)

	// Swept Corinthian cheek guards leaving the classic T/Y facial opening.
	for _, side := range []float64{-1.0, 1.0} {
		cheek := []mhlmProfPt{
			{r: r * 0.88, y: -r * 0.90},
			{r: r * 0.96, y: -r * 0.56},
			{r: r * 1.01, y: -r * 0.18},
			{r: r * 0.99, y: r * 0.10},
		}
		if side > 0 {
			shell.addThickRevolve(cheek, thick*0.9, 1.0, scaleZ, 12, 0.26, math.Pi*0.67, false)
		} else {
			shell.addThickRevolve(cheek, thick*0.9, 1.0, scaleZ, 12, -math.Pi*0.67, -0.26, false)
		}
		// Raised cheek border trim.
		trim.addTorusBand(-r*0.42, r*1.02, r*1.02*scaleZ, r*0.03, r*0.032, 8,
			side*0.26-0.02, side*0.26+0.02, false)
	}

	// Corinthian brow ridge arch and tapered nose guard.
	trim.addTorusBand(r*0.14, r*1.045, r*1.045*scaleZ, r*0.038, r*0.042, 16, -0.78, 0.78, false)
	nose := []mhlmTubeNode{
		{pos: mhlmVec3{0, r * 0.14, r * 1.02 * scaleZ}, rx: r * 0.11, ry: r * 0.04},
		{pos: mhlmVec3{0, -r * 0.16, r * 1.06 * scaleZ}, rx: r * 0.085, ry: r * 0.038},
		{pos: mhlmVec3{0, -r * 0.46, r * 1.01 * scaleZ}, rx: r * 0.055, ry: r * 0.032},
	}
	shell.addSweptTube(nose, 8, true, true)
	trim.AddBox(mhlmVec3{0, -r * 0.14, r * 1.075 * scaleZ}, r*0.025, r*0.27, r*0.025)

	// Optional tall arched horsehair crest plume.
	if crest {
		plumeHeight := r * rng.RangeF(0.68, 0.80)
		// Bronze crest mount holder seated along the crown.
		mountNodes := make([]mhlmTubeNode, 11)
		for i := 0; i < 11; i++ {
			t := float64(i) / 10.0
			ang := -0.75 + t*2.15 // forehead to back
			baseR := r * 1.06
			py := baseR * math.Cos(ang) * 1.08
			pz := baseR * scaleZ * math.Sin(ang)
			if py < r*0.20 {
				py = r * 0.20
			}
			mountNodes[i] = mhlmTubeNode{
				pos: mhlmVec3{0, py + r*0.08, -pz},
				rx:  r * 0.065,
				ry:  r * 0.09,
			}
		}
		trim.addSweptTube(mountNodes, 8, true, true)

		// Sweeping horsehair plume arch cascading down the back.
		const segs = 18
		plume := make([]mhlmTubeNode, segs)
		for i := 0; i < segs; i++ {
			t := float64(i) / float64(segs-1)
			ang := -0.82 + t*2.65 // front forehead over crown to back of neck
			archR := r*1.18 + plumeHeight*math.Sin(math.Min(t*1.15, 1.0)*math.Pi)
			py := archR * math.Cos(ang) * 0.96
			pz := -archR * scaleZ * math.Sin(ang)
			width := r * (0.08 + 0.07*math.Sin(t*math.Pi))
			depth := r * (0.14 + 0.18*math.Sin(t*math.Pi))
			plume[i] = mhlmTubeNode{
				pos: mhlmVec3{0, py + r*0.12, pz},
				rx:  width,
				ry:  depth,
			}
		}
		accent.addSweptTube(plume, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 4: Feudal Japanese Samurai Kabuto
// -----------------------------------------------------------------------------

func mhlmBuildKabuto(shell, trim, accent *mhlmMeshBuilder, r float64, crest bool, rng *mhlmRNG) {
	domeH := r * rng.RangeF(0.98, 1.06)
	scaleZ := 1.04
	thick := r * 0.07

	// Ribbed suji-bachi bowl.
	bowl := make([]mhlmProfPt, 10)
	for i := 0; i <= 9; i++ {
		t := float64(i) / 9.0
		ang := t * math.Pi * 0.5
		rad := r * 1.05 * math.Cos(ang)
		if i == 9 {
			rad = 0
		}
		y := -r*0.06 + (domeH+r*0.06)*math.Sin(ang)
		bowl[i] = mhlmProfPt{r: rad, y: y}
	}
	shell.addThickRevolve(bowl, thick, 1.0, scaleZ, 32, 0, 2*math.Pi, true)

	// 12 radial suji ribs converging at the tehen ring on the crown.
	const ribs = 12
	for k := 0; k < ribs; k++ {
		phi := float64(k) * (2.0 * math.Pi / float64(ribs))
		nodes := make([]mhlmTubeNode, 8)
		for i := 0; i < 8; i++ {
			t := float64(i) / 7.0
			ang := t * math.Pi * 0.45
			rad := r * 1.065 * math.Cos(ang)
			y := -r*0.04 + (domeH+r*0.04)*math.Sin(ang)
			nodes[i] = mhlmTubeNode{
				pos: mhlmVec3{rad * math.Sin(phi), y, rad * scaleZ * math.Cos(phi)},
				rx:  r * 0.026,
				ry:  r * 0.022,
			}
		}
		trim.addSweptTube(nodes, 6, true, true)
	}
	// Tehen crown ring ornament.
	trim.addTorusBand(domeH+r*0.01, r*0.18, r*0.18, r*0.045, r*0.035, 16, 0, 2*math.Pi, true)

	// Forward forehead peak (mabizashi).
	brim := []mhlmProfPt{
		{r: r * 1.32, y: -r * 0.16},
		{r: r * 1.18, y: -r * 0.08},
		{r: r * 1.05, y: -r * 0.02},
	}
	shell.addThickRevolve(brim, r*0.042, 1.0, scaleZ, 16, -0.78, 0.78, false)
	trim.addTorusBand(-r*0.16, r*1.33, r*1.33*scaleZ, r*0.03, r*0.024, 16, -0.78, 0.78, false)

	// Layered flared shikoro neck guard (4 overlapping lames around back and sides).
	for lame := 0; lame < 4; lame++ {
		fl := float64(lame)
		yTop := -r*0.06 - fl*r*0.20
		yBot := yTop - r*0.24
		rTop := r * (1.06 + fl*0.13)
		rBot := r * (1.18 + fl*0.16)
		lameProf := []mhlmProfPt{
			{r: rBot, y: yBot},
			{r: rTop, y: yTop},
		}
		shell.addThickRevolve(lameProf, r*0.04, 1.0, scaleZ, 24, math.Pi*0.42, math.Pi*1.58, false)
		// Decorative odoshi lacing trim at the bottom edge of each lame.
		trim.addTorusBand(yBot+r*0.02, rBot+r*0.015, (rBot+r*0.015)*scaleZ, r*0.024, r*0.022, 24,
			math.Pi*0.42, math.Pi*1.58, false)
	}

	// Fukigaeshi side turnback wings flanking the temples.
	for _, side := range []float64{-1.0, 1.0} {
		ux, _ := mhlmNorm(mhlmVec3{side * 0.85, 0, 0.52})
		uy := mhlmVec3{0, 1, 0}
		uz := mhlmCross(ux, uy)
		center := mhlmVec3{side * r * 1.18, -r * 0.24, r * 0.42}
		shell.AddOrientedBox(center, ux, uy, uz, r*0.035, r*0.22, r*0.18)
		trim.AddSphere(mhlmAdd(center, mhlmScale(ux, r*0.04)), r*0.065, r*0.065, r*0.065, 10, 8)
	}

	// Optional sweeping gilded crescent kuwagata front crest.
	if crest {
		spread := rng.RangeF(1.0, 1.12)
		// Central maedate crest boss on the forehead.
		trim.AddSphere(mhlmVec3{0, r * 0.14, r * 1.09 * scaleZ}, r*0.14, r*0.14, r*0.07, 14, 10)
		// Symmetrical sweeping crescent kuwagata blades.
		for _, side := range []float64{-1.0, 1.0} {
			const steps = 14
			blade := make([]mhlmTubeNode, steps)
			for i := 0; i < steps; i++ {
				t := float64(i) / float64(steps-1)
				// Sweeps outward in X, upward in Y, curving slightly inward near the tip.
				bx := side * r * (0.08 + 1.25*spread*math.Sin(t*math.Pi*0.72))
				by := r * (0.14 + 1.38*math.Pow(t, 1.15))
				bz := r * (1.12*scaleZ + 0.16*math.Sin(t*math.Pi))
				width := r * (0.045 + 0.11*math.Sin(t*math.Pi*0.85)) * (1.0 - 0.55*t)
				blade[i] = mhlmTubeNode{
					pos: mhlmVec3{bx, by, bz},
					rx:  width,
					ry:  r * 0.025,
				}
			}
			accent.addSweptTube(blade, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 5: Futuristic Armored Sci-Fi Space-Marine / Pilot Helmet
// -----------------------------------------------------------------------------

func mhlmBuildScifi(shell, trim, accent *mhlmMeshBuilder, r float64, crest bool, rng *mhlmRNG) {
	domeH := r * rng.RangeF(1.02, 1.08)
	scaleZ := 1.12
	thick := r * 0.085

	// Faceted angular armored cranium (16-sided for crisp sci-fi bevels).
	cranium := []mhlmProfPt{
		{r: r * 1.04, y: r * 0.24},
		{r: r * 1.08, y: r * 0.42},
		{r: r * 1.00, y: r * 0.76},
		{r: r * 0.72, y: domeH * 0.96},
		{r: r * 0.35, y: domeH},
		{r: 0, y: domeH},
	}
	shell.addThickRevolve(cranium, thick, 1.0, scaleZ, 16, 0, 2*math.Pi, true)

	// Rear occipital armor shell + lower collar.
	occipital := []mhlmProfPt{
		{r: r * 0.96, y: -r * 0.86},
		{r: r * 1.06, y: -r * 0.52},
		{r: r * 1.08, y: -r * 0.10},
		{r: r * 1.05, y: r * 0.28},
	}
	shell.addThickRevolve(occipital, thick, 1.0, scaleZ, 12, math.Pi*0.48, math.Pi*1.52, false)

	// Projecting armored brow hood above the visor.
	brow := []mhlmProfPt{
		{r: r * 1.18, y: r * 0.26},
		{r: r * 1.14, y: r * 0.40},
		{r: r * 1.06, y: r * 0.46},
	}
	shell.addThickRevolve(brow, r*0.06, 1.0, scaleZ, 12, -1.10, 1.10, false)

	// Recessed reflective/emissive curved panoramic visor.
	visor := []mhlmProfPt{
		{r: r * 1.02, y: -r * 0.22},
		{r: r * 1.07, y: r * 0.06},
		{r: r * 1.04, y: r * 0.32},
	}
	accent.addThickRevolve(visor, r*0.045, 1.0, scaleZ, 20, -1.16, 1.16, false)

	// Metallic visor bezel frame (upper & lower).
	trim.addTorusBand(r*0.30, r*1.12, r*1.12*scaleZ, r*0.045, r*0.032, 16, -1.18, 1.18, false)
	trim.addTorusBand(-r*0.24, r*1.08, r*1.08*scaleZ, r*0.045, r*0.032, 16, -1.14, 1.14, false)

	// Faceted angular jaw / chin guard with respirator grille.
	chin := []mhlmProfPt{
		{r: r * 0.88, y: -r * 0.88},
		{r: r * 1.06, y: -r * 0.62},
		{r: r * 1.09, y: -r * 0.26},
	}
	shell.addThickRevolve(chin, r*0.08, 1.0, scaleZ, 10, -1.08, 1.08, false)
	// Central respirator housing and vent bars.
	trim.AddBox(mhlmVec3{0, -r * 0.56, r * 1.07 * scaleZ}, r*0.24, r*0.18, r*0.12)
	for row := -1; row <= 1; row++ {
		shell.AddBox(
			mhlmVec3{0, -r*0.56 + float64(row)*r*0.08, r * 1.17 * scaleZ},
			r*0.18, r*0.022, r*0.035,
		)
	}

	// Side comms pods / ear housings on ±X.
	for _, side := range []float64{-1.0, 1.0} {
		pod := []mhlmTubeNode{
			{pos: mhlmVec3{side * r * 0.98, -r * 0.06, -r * 0.04}, rx: r * 0.28, ry: r * 0.30},
			{pos: mhlmVec3{side * r * 1.18, -r * 0.06, -r * 0.04}, rx: r * 0.24, ry: r * 0.26},
			{pos: mhlmVec3{side * r * 1.24, -r * 0.06, -r * 0.04}, rx: r * 0.16, ry: r * 0.18},
		}
		trim.addSweptTube(pod, 8, true, true)
		// Small emissive status LED dot on each pod.
		accent.AddSphere(mhlmVec3{side * r * 1.25, -r * 0.06, r * 0.04}, r*0.04, r*0.04, r*0.04, 8, 6)
	}

	// Optional tactical dorsal fin and right-side comms antenna.
	if crest {
		// Armored dorsal sensor fin along the crown.
		fin := []mhlmTubeNode{
			{pos: mhlmVec3{0, domeH * 0.94, r * 0.48 * scaleZ}, rx: r * 0.06, ry: r * 0.05},
			{pos: mhlmVec3{0, domeH + r*0.14, 0}, rx: r * 0.055, ry: r * 0.12},
			{pos: mhlmVec3{0, domeH*0.92 + r*0.10, -r * 0.62 * scaleZ}, rx: r * 0.045, ry: r * 0.14},
		}
		trim.addSweptTube(fin, 6, true, true)

		// Right-side comms antenna mast rising from ear pod.
		antH := r * rng.RangeF(1.35, 1.55)
		ant := []mhlmTubeNode{
			{pos: mhlmVec3{-r * 1.18, r * 0.06, -r * 0.08}, rx: r * 0.036, ry: r * 0.036},
			{pos: mhlmVec3{-r * 1.22, antH * 0.55, -r * 0.14}, rx: r * 0.024, ry: r * 0.024},
			{pos: mhlmVec3{-r * 1.24, antH, -r * 0.20}, rx: r * 0.014, ry: r * 0.014},
		}
		trim.addSweptTube(ant, 8, true, true)
		accent.AddSphere(mhlmVec3{-r * 1.24, antH + r*0.02, -r * 0.20}, r*0.032, r*0.032, r*0.032, 8, 6)
	}
}

func mhlmStyleMaterials(style string, shellCol, trimCol, accentCol math3d.Vec4) (shellMat, trimMat, accentMat scenemodel.Material) {
	shellMat = scenemodel.Material{
		Name:      "helm_shell",
		BaseColor: shellCol,
		Metallic:  0.85,
		Roughness: 0.36,
	}
	trimMat = scenemodel.Material{
		Name:      "helm_trim",
		BaseColor: trimCol,
		Metallic:  0.90,
		Roughness: 0.26,
	}
	accentMat = scenemodel.Material{
		Name:      "helm_accent",
		BaseColor: accentCol,
		Metallic:  0.05,
		Roughness: 0.65,
	}
	switch style {
	case mhlmStyleGreathelm:
		accentMat.Metallic = 0.15
		accentMat.Roughness = 0.70
	case mhlmStyleViking:
		shellMat.Roughness = 0.42
		accentMat.Metallic = 0.05
		accentMat.Roughness = 0.52
	case mhlmStyleSpartan:
		shellMat.Metallic = 0.88
		shellMat.Roughness = 0.30
		accentMat.Metallic = 0.0
		accentMat.Roughness = 0.78
	case mhlmStyleKabuto:
		shellMat.Metallic = 0.65
		shellMat.Roughness = 0.28
		accentMat.Metallic = 0.88
		accentMat.Roughness = 0.22
	case mhlmStyleScifi:
		shellMat.Metallic = 0.45
		shellMat.Roughness = 0.32
		accentMat.Metallic = 0.25
		accentMat.Roughness = 0.10
		accentMat.Emissive = math3d.Vec3{
			X: accentCol.X * 0.85,
			Y: accentCol.Y * 0.85,
			Z: accentCol.Z * 0.85,
		}
	}
	return shellMat, trimMat, accentMat
}

// BuildMeshHelm generates a head-centered (+Z forward, origin at skull center)
// procedural helmet scene ready for head-bone socket attachment or GLB export.
func BuildMeshHelm(opts MeshHelmOptions) (*scenemodel.Built, MeshHelmReport, error) {
	shellCol, trimCol, accentCol, err := mhlmNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshHelmReport{}, err
	}

	rng := mhlmNewRNG(opts.Seed)
	shell := mhlmNewBuilder(opts.Radius)
	trim := mhlmNewBuilder(opts.Radius)
	accent := mhlmNewBuilder(opts.Radius)

	switch opts.Style {
	case mhlmStyleGreathelm:
		mhlmBuildGreathelm(&shell, &trim, &accent, opts.Radius, opts.Crest, rng)
	case mhlmStyleViking:
		mhlmBuildViking(&shell, &trim, &accent, opts.Radius, opts.Crest, rng)
	case mhlmStyleSpartan:
		mhlmBuildSpartan(&shell, &trim, &accent, opts.Radius, opts.Crest, rng)
	case mhlmStyleKabuto:
		mhlmBuildKabuto(&shell, &trim, &accent, opts.Radius, opts.Crest, rng)
	case mhlmStyleScifi:
		mhlmBuildScifi(&shell, &trim, &accent, opts.Radius, opts.Crest, rng)
	}

	shellMat, trimMat, accentMat := mhlmStyleMaterials(opts.Style, shellCol, trimCol, accentCol)

	var parts []scenemodel.Part
	appendPart := func(b *mhlmMeshBuilder, mat scenemodel.Material) {
		if len(b.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       b.Mesh(),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}
	appendPart(&shell, shellMat)
	appendPart(&trim, trimMat)
	appendPart(&accent, accentMat)

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("helm")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"helm": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "helm",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				bMin[axis] = min(bMin[axis], pt[axis])
				bMax[axis] = max(bMax[axis], pt[axis])
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mhlmCleanZero64(bMin[axis])
		bMax[axis] = mhlmCleanZero64(bMax[axis])
	}

	rep := MeshHelmReport{
		Style:       opts.Style,
		Radius:      mhlmCleanZero64(opts.Radius),
		Crest:       opts.Crest,
		ShellColor:  opts.ShellColor,
		TrimColor:   opts.TrimColor,
		AccentColor: opts.AccentColor,
		Seed:        opts.Seed,
		Materials:   len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// WriteMeshHelmGLB generates a procedural helmet and writes it atomically to outPath as a GLB file.
func WriteMeshHelmGLB(outPath string, opts MeshHelmOptions) (MeshHelmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHelmReport{}, errors.New("gen mesh helm: output path is required")
	}
	built, rep, err := BuildMeshHelm(opts)
	if err != nil {
		return MeshHelmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHelmReport{}, fmt.Errorf("gen mesh helm: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHelmReport{}, fmt.Errorf("gen mesh helm: mkdir: %w", err)
	}
	if err := mhlmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHelmReport{}, fmt.Errorf("gen mesh helm: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhlmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhelm-*.tmp")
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
