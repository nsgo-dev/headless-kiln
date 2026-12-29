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
	mcrnStyleTower   = "tower"
	mcrnStyleHarbor  = "harbor"
	mcrnStyleGantry  = "gantry"
	mcrnStyleJib     = "jib"
	mcrnStyleDerrick = "derrick"

	mcrnDefaultTowerHeight   = 12.0
	mcrnDefaultHarborHeight  = 5.5
	mcrnDefaultGantryHeight  = 5.5
	mcrnDefaultJibHeight     = 3.5
	mcrnDefaultDerrickHeight = 5.5

	mcrnDefaultTowerReach   = 10.0
	mcrnDefaultHarborReach  = 4.0
	mcrnDefaultGantryReach  = 6.0
	mcrnDefaultJibReach     = 3.5
	mcrnDefaultDerrickReach = 6.5

	mcrnDefaultHookDrop = 2.5

	mcrnMinHeight = 1.0
	mcrnMaxHeight = 120.0
	mcrnMinReach  = 0.8
	mcrnMaxReach  = 100.0
	mcrnMaxDrop   = 100.0

	mcrnEps = 1e-12
)

// MeshCraneOptions configures BuildMeshCrane and WriteMeshCraneGLB
// (procedural structural steel/timber truss & hoist crane generator).
type MeshCraneOptions struct {
	// Style selects the crane archetype: "tower", "harbor", "gantry", "jib",
	// or "derrick" (default "tower").
	Style string
	// Height is the mast/portal height in metres (> 0; 0 uses style default:
	// 12.0 for tower, 5.5 for harbor/gantry/derrick, 3.5 for jib).
	Height float64
	// Reach is the boom/jib horizontal reach length in metres (> 0; 0 uses
	// style default: 10.0 for tower, 4.0 for harbor, 6.0 for gantry,
	// 3.5 for jib, 6.5 for derrick).
	Reach float64
	// Yaw is the upper jib/spreader slew rotation angle in degrees around +Y
	// (default 0).
	Yaw float64
	// HookDrop is the hanging hoist cable drop length in metres (>= 0,
	// default 2.5). Clamped so the hook stays above Y=0.
	HookDrop float64
	// FrameColor is the sRGB #RRGGBB hex base color of the primary structural
	// frame material (empty uses style default).
	FrameColor string
	// AccentColor is the sRGB #RRGGBB hex base color of the secondary
	// counterweight/cab/trim material (empty uses style default).
	AccentColor string
	// Seed controls deterministic subtle variation (default 0).
	Seed int64
}

// DefaultMeshCraneOptions returns the default crane options (tower style).
func DefaultMeshCraneOptions() MeshCraneOptions {
	return MeshCraneOptions{
		Style:    mcrnStyleTower,
		Height:   0,
		Reach:    0,
		Yaw:      0,
		HookDrop: mcrnDefaultHookDrop,
		Seed:     0,
	}
}

// MeshCraneReport summarizes a BuildMeshCrane or WriteMeshCraneGLB run.
type MeshCraneReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Reach       float64    `json:"reach"`
	Yaw         float64    `json:"yaw"`
	HookDrop    float64    `json:"hookDrop"`
	FrameColor  string     `json:"frameColor"`
	AccentColor string     `json:"accentColor"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

func mcrnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrnCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcrnCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mcrnStyleDefaults(style string) (height, reach float64, frameHex, accentHex string) {
	switch style {
	case mcrnStyleHarbor:
		return mcrnDefaultHarborHeight, mcrnDefaultHarborReach, "#7a5333", "#3d3530"
	case mcrnStyleGantry:
		return mcrnDefaultGantryHeight, mcrnDefaultGantryReach, "#c94a29", "#e6c229"
	case mcrnStyleJib:
		return mcrnDefaultJibHeight, mcrnDefaultJibReach, "#d68c1c", "#2c3238"
	case mcrnStyleDerrick:
		return mcrnDefaultDerrickHeight, mcrnDefaultDerrickReach, "#4f6272", "#a64628"
	default: // tower
		return mcrnDefaultTowerHeight, mcrnDefaultTowerReach, "#e0a51a", "#8c8b85"
	}
}

func mcrnParseHexColor(raw, field string) (string, math3d.Vec4, error) {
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

func mcrnNormalizeOptions(o *MeshCraneOptions) (frameCol, accentCol math3d.Vec4, err error) {
	o.Style = strings.ToLower(strings.TrimSpace(o.Style))
	if o.Style == "" {
		o.Style = mcrnStyleTower
	}
	switch o.Style {
	case mcrnStyleTower, mcrnStyleHarbor, mcrnStyleGantry, mcrnStyleJib, mcrnStyleDerrick:
	default:
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: unknown style %q (want tower, harbor, gantry, jib, or derrick)", o.Style)
	}

	defH, defR, defFrame, defAccent := mcrnStyleDefaults(o.Style)
	if !mcrnIsFinite(o.Height) {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: height must be finite, got %v", o.Height)
	}
	if o.Height == 0 {
		o.Height = defH
	}
	if o.Height < mcrnMinHeight || o.Height > mcrnMaxHeight {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: height must be in [%g, %g], got %v", mcrnMinHeight, mcrnMaxHeight, o.Height)
	}

	if !mcrnIsFinite(o.Reach) {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: reach must be finite, got %v", o.Reach)
	}
	if o.Reach == 0 {
		o.Reach = defR
	}
	if o.Reach < mcrnMinReach || o.Reach > mcrnMaxReach {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: reach must be in [%g, %g], got %v", mcrnMinReach, mcrnMaxReach, o.Reach)
	}

	if !mcrnIsFinite(o.Yaw) {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: yaw must be finite, got %v", o.Yaw)
	}

	if !mcrnIsFinite(o.HookDrop) || o.HookDrop < 0 || o.HookDrop > mcrnMaxDrop {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crane: hook-drop must be finite and in [0, %g], got %v", mcrnMaxDrop, o.HookDrop)
	}

	if strings.TrimSpace(o.FrameColor) == "" {
		o.FrameColor = defFrame
	}
	if strings.TrimSpace(o.AccentColor) == "" {
		o.AccentColor = defAccent
	}
	o.FrameColor, frameCol, err = mcrnParseHexColor(o.FrameColor, "frame-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.AccentColor, accentCol, err = mcrnParseHexColor(o.AccentColor, "accent-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, err
	}
	return frameCol, accentCol, nil
}

// mcrnRNG is a deterministic splitmix64 PRNG.
type mcrnRNG struct {
	state uint64
}

func mcrnNewRNG(seed int64) *mcrnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrnRNG{state: s}
}

func (r *mcrnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrnRNG) Unit() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrnRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

type mcrnVec3 struct {
	x, y, z float64
}

func mcrnV(x, y, z float64) mcrnVec3 { return mcrnVec3{x, y, z} }

func mcrnAdd(a, b mcrnVec3) mcrnVec3 { return mcrnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrnSub(a, b mcrnVec3) mcrnVec3 { return mcrnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcrnScale(a mcrnVec3, s float64) mcrnVec3 {
	return mcrnVec3{a.x * s, a.y * s, a.z * s}
}

func mcrnDot(a, b mcrnVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcrnCross(a, b mcrnVec3) mcrnVec3 {
	return mcrnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcrnLen(a mcrnVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mcrnNorm(v mcrnVec3) (mcrnVec3, bool) {
	l := mcrnLen(v)
	if l < mcrnEps || !mcrnIsFinite(l) {
		return mcrnVec3{}, false
	}
	return mcrnVec3{v.x / l, v.y / l, v.z / l}, true
}

func mcrnRotY(p mcrnVec3, yawRad float64) mcrnVec3 {
	if yawRad == 0 {
		return p
	}
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	return mcrnVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

func mcrnRotYAround(p, pivot mcrnVec3, yawRad float64) mcrnVec3 {
	if yawRad == 0 {
		return p
	}
	rel := mcrnSub(p, pivot)
	rot := mcrnRotY(rel, yawRad)
	return mcrnAdd(pivot, rot)
}

func mcrnBoxUV(p, n mcrnVec3) math3d.Vec2 {
	ax, ay, az := math.Abs(n.x), math.Abs(n.y), math.Abs(n.z)
	var u, v float64
	switch {
	case ay >= ax && ay >= az:
		u, v = p.x, p.z
	case ax >= az:
		u, v = p.z, p.y
	default:
		u, v = p.x, p.y
	}
	return math3d.Vec2{
		X: mcrnCleanZero32(float32(u)),
		Y: mcrnCleanZero32(float32(v)),
	}
}

type mcrnBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	pivot     mcrnVec3
	yawRad    float64
}

func (b *mcrnBuilder) setSlew(pivot mcrnVec3, yawRad float64) {
	b.pivot = pivot
	b.yawRad = yawRad
}

func (b *mcrnBuilder) clearSlew() {
	b.pivot = mcrnVec3{}
	b.yawRad = 0
}

func (b *mcrnBuilder) xformPt(p mcrnVec3) mcrnVec3 {
	if b.yawRad == 0 {
		return p
	}
	return mcrnRotYAround(p, b.pivot, b.yawRad)
}

func (b *mcrnBuilder) xformDir(d mcrnVec3) mcrnVec3 {
	if b.yawRad == 0 {
		return d
	}
	return mcrnRotY(d, b.yawRad)
}

func (b *mcrnBuilder) AddVert(p, n mcrnVec3, uv math3d.Vec2) uint32 {
	wp := b.xformPt(p)
	wn := b.xformDir(n)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{
		X: mcrnCleanZero32(float32(wp.x)),
		Y: mcrnCleanZero32(float32(wp.y)),
		Z: mcrnCleanZero32(float32(wp.z)),
	})
	b.normals = append(b.normals, math3d.Vec3{
		X: mcrnCleanZero32(float32(wn.x)),
		Y: mcrnCleanZero32(float32(wn.y)),
		Z: mcrnCleanZero32(float32(wn.z)),
	})
	b.uvs = append(b.uvs, uv)
	return idx
}

func (b *mcrnBuilder) AddQuad(a, bb, c, d mcrnVec3) {
	e1 := mcrnSub(bb, a)
	e2 := mcrnSub(c, a)
	n, ok := mcrnNorm(mcrnCross(e1, e2))
	if !ok {
		return
	}
	i0 := b.AddVert(a, n, mcrnBoxUV(a, n))
	i1 := b.AddVert(bb, n, mcrnBoxUV(bb, n))
	i2 := b.AddVert(c, n, mcrnBoxUV(c, n))
	i3 := b.AddVert(d, n, mcrnBoxUV(d, n))
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1] in current slew frame.
func (b *mcrnBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+mcrnEps || y1 <= y0+mcrnEps || z1 <= z0+mcrnEps {
		return
	}
	// +Y top
	b.AddQuad(mcrnV(x0, y1, z1), mcrnV(x1, y1, z1), mcrnV(x1, y1, z0), mcrnV(x0, y1, z0))
	// -Y bottom
	b.AddQuad(mcrnV(x0, y0, z0), mcrnV(x1, y0, z0), mcrnV(x1, y0, z1), mcrnV(x0, y0, z1))
	// +X right
	b.AddQuad(mcrnV(x1, y0, z1), mcrnV(x1, y0, z0), mcrnV(x1, y1, z0), mcrnV(x1, y1, z1))
	// -X left
	b.AddQuad(mcrnV(x0, y0, z0), mcrnV(x0, y0, z1), mcrnV(x0, y1, z1), mcrnV(x0, y1, z0))
	// +Z front
	b.AddQuad(mcrnV(x0, y0, z1), mcrnV(x1, y0, z1), mcrnV(x1, y1, z1), mcrnV(x0, y1, z1))
	// -Z back
	b.AddQuad(mcrnV(x1, y0, z0), mcrnV(x0, y0, z0), mcrnV(x0, y1, z0), mcrnV(x1, y1, z0))
}

func (b *mcrnBuilder) AddBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	b.AddBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

func mcrnOrthonormalBasis(axis mcrnVec3) (u, v mcrnVec3) {
	ref := mcrnV(0, 1, 0)
	if math.Abs(mcrnDot(axis, ref)) > 0.92 {
		ref = mcrnV(1, 0, 0)
	}
	u, _ = mcrnNorm(mcrnCross(ref, axis))
	v = mcrnCross(axis, u)
	return u, v
}

// addBeam emits a rectangular structural beam connecting p0 to p1 with cross-section w x h.
func (b *mcrnBuilder) AddBeam(p0, p1 mcrnVec3, w, h float64) {
	d := mcrnSub(p1, p0)
	axis, ok := mcrnNorm(d)
	if !ok || w <= mcrnEps || h <= mcrnEps {
		return
	}
	u, v := mcrnOrthonormalBasis(axis)
	hu := mcrnScale(u, w*0.5)
	hv := mcrnScale(v, h*0.5)

	// 4 corners at p0 and p1 in CCW order around +axis: (+u,+v), (-u,+v), (-u,-v), (+u,-v)
	c0 := [4]mcrnVec3{
		mcrnAdd(p0, mcrnAdd(hu, hv)),
		mcrnAdd(p0, mcrnAdd(mcrnScale(hu, -1), hv)),
		mcrnAdd(p0, mcrnAdd(mcrnScale(hu, -1), mcrnScale(hv, -1))),
		mcrnAdd(p0, mcrnAdd(hu, mcrnScale(hv, -1))),
	}
	c1 := [4]mcrnVec3{
		mcrnAdd(p1, mcrnAdd(hu, hv)),
		mcrnAdd(p1, mcrnAdd(mcrnScale(hu, -1), hv)),
		mcrnAdd(p1, mcrnAdd(mcrnScale(hu, -1), mcrnScale(hv, -1))),
		mcrnAdd(p1, mcrnAdd(hu, mcrnScale(hv, -1))),
	}

	// Side faces (outward normals)
	for i := range 4 {
		j := (i + 1) % 4
		b.AddQuad(c0[i], c0[j], c1[j], c1[i])
	}
	// End cap at p1 (+axis)
	b.AddQuad(c1[0], c1[1], c1[2], c1[3])
	// End cap at p0 (-axis)
	b.AddQuad(c0[3], c0[2], c0[1], c0[0])
}

// addCylinder emits a smooth cylinder or tapered frustum from p0 (r0) to p1 (r1).
func (b *mcrnBuilder) AddCylinder(p0, p1 mcrnVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mcrnSub(p1, p0)
	length := mcrnLen(d)
	axis, ok := mcrnNorm(d)
	if !ok || segs < 3 || (r0 <= mcrnEps && r1 <= mcrnEps) {
		return
	}
	u, v := mcrnOrthonormalBasis(axis)

	ring0 := make([]mcrnVec3, segs)
	ring1 := make([]mcrnVec3, segs)
	dirs := make([]mcrnVec3, segs)
	for i := range segs {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		dir := mcrnAdd(mcrnScale(u, ct), mcrnScale(v, st))
		dirs[i] = dir
		ring0[i] = mcrnAdd(p0, mcrnScale(dir, r0))
		ring1[i] = mcrnAdd(p1, mcrnScale(dir, r1))
	}

	dr := r0 - r1
	for i := range segs {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0, ok0 := mcrnNorm(mcrnAdd(mcrnScale(dirs[i], length), mcrnScale(axis, dr)))
		n1, ok1 := mcrnNorm(mcrnAdd(mcrnScale(dirs[ni], length), mcrnScale(axis, dr)))
		if !ok0 || !ok1 {
			continue
		}

		v0 := b.AddVert(ring0[i], n0, math3d.Vec2{X: mcrnCleanZero32(float32(u0)), Y: 0})
		v1 := b.AddVert(ring0[ni], n1, math3d.Vec2{X: mcrnCleanZero32(float32(u1)), Y: 0})
		v2 := b.AddVert(ring1[ni], n1, math3d.Vec2{X: mcrnCleanZero32(float32(u1)), Y: mcrnCleanZero32(float32(length))})
		v3 := b.AddVert(ring1[i], n0, math3d.Vec2{X: mcrnCleanZero32(float32(u0)), Y: mcrnCleanZero32(float32(length))})
		b.indices = append(b.indices, v0, v1, v2, v0, v2, v3)
	}

	if cap1 && r1 > mcrnEps {
		cIdx := b.AddVert(p1, axis, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := range segs {
			ni := (i + 1) % segs
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			i0 := b.AddVert(ring1[i], axis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t0)), Y: float32(0.5 + 0.5*math.Sin(t0))})
			i1 := b.AddVert(ring1[ni], axis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t1)), Y: float32(0.5 + 0.5*math.Sin(t1))})
			b.indices = append(b.indices, cIdx, i0, i1)
		}
	}
	if cap0 && r0 > mcrnEps {
		negAxis := mcrnScale(axis, -1)
		cIdx := b.AddVert(p0, negAxis, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := range segs {
			ni := (i + 1) % segs
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			i0 := b.AddVert(ring0[i], negAxis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t0)), Y: float32(0.5 + 0.5*math.Sin(t0))})
			i1 := b.AddVert(ring0[ni], negAxis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t1)), Y: float32(0.5 + 0.5*math.Sin(t1))})
			b.indices = append(b.indices, cIdx, i1, i0)
		}
	}
}

// addTorusArc emits a torus or partial torus arc (for hooks, sheaves, treadwheels).
// The arc sweeps in the plane orthogonal to axis starting along refDir.
func (b *mcrnBuilder) AddTorusArc(center, axis, refDir mcrnVec3, majorR, minorR, startRad, sweepRad float64, majorSegs, minorSegs int, capEnds bool) {
	ax, ok := mcrnNorm(axis)
	if !ok || majorSegs < 3 || minorSegs < 3 || majorR <= mcrnEps || minorR <= mcrnEps || math.Abs(sweepRad) < mcrnEps {
		return
	}
	// Orthonormalize refDir against ax.
	uVec := mcrnSub(refDir, mcrnScale(ax, mcrnDot(refDir, ax)))
	u, ok := mcrnNorm(uVec)
	if !ok {
		u, _ = mcrnOrthonormalBasis(ax)
	}
	v := mcrnCross(ax, u)
	if sweepRad < 0 {
		// Keep sweep positive by flipping v and ax so winding stays outward.
		startRad += sweepRad
		sweepRad = -sweepRad
	}

	fullLoop := math.Abs(sweepRad-2.0*math.Pi) < 1e-6
	ringCount := majorSegs + 1
	if fullLoop {
		ringCount = majorSegs
		capEnds = false
	}

	pts := make([][]mcrnVec3, ringCount)
	nrms := make([][]mcrnVec3, ringCount)
	centers := make([]mcrnVec3, ringCount)
	tangents := make([]mcrnVec3, ringCount)

	for i := range ringCount {
		frac := float64(i) / float64(majorSegs)
		phi := startRad + sweepRad*frac
		cp, sp := math.Cos(phi), math.Sin(phi)
		radial := mcrnAdd(mcrnScale(u, cp), mcrnScale(v, sp))
		tangent := mcrnAdd(mcrnScale(u, -sp), mcrnScale(v, cp))
		rc := mcrnAdd(center, mcrnScale(radial, majorR))
		centers[i] = rc
		tangents[i] = tangent
		pts[i] = make([]mcrnVec3, minorSegs)
		nrms[i] = make([]mcrnVec3, minorSegs)
		for j := range minorSegs {
			psi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cs, ss := math.Cos(psi), math.Sin(psi)
			outDir := mcrnAdd(mcrnScale(radial, cs), mcrnScale(ax, ss))
			pts[i][j] = mcrnAdd(rc, mcrnScale(outDir, minorR))
			nrms[i][j] = outDir
		}
	}

	for i := range majorSegs {
		ni := i + 1
		if fullLoop {
			ni = (i + 1) % majorSegs
		}
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			nj := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			i0 := b.AddVert(pts[i][j], nrms[i][j], math3d.Vec2{X: float32(u0), Y: float32(v0)})
			i1 := b.AddVert(pts[ni][j], nrms[ni][j], math3d.Vec2{X: float32(u1), Y: float32(v0)})
			i2 := b.AddVert(pts[ni][nj], nrms[ni][nj], math3d.Vec2{X: float32(u1), Y: float32(v1)})
			i3 := b.AddVert(pts[i][nj], nrms[i][nj], math3d.Vec2{X: float32(u0), Y: float32(v1)})
			b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
		}
	}

	if capEnds {
		// Start cap (-tangent)
		nStart := mcrnScale(tangents[0], -1)
		cStart := b.AddVert(centers[0], nStart, math3d.Vec2{X: 0.5, Y: 0.5})
		for j := range minorSegs {
			nj := (j + 1) % minorSegs
			i0 := b.AddVert(pts[0][j], nStart, math3d.Vec2{X: 0, Y: 0})
			i1 := b.AddVert(pts[0][nj], nStart, math3d.Vec2{X: 1, Y: 0})
			b.indices = append(b.indices, cStart, i0, i1)
		}
		// End cap (+tangent)
		last := ringCount - 1
		nEnd := tangents[last]
		cEnd := b.AddVert(centers[last], nEnd, math3d.Vec2{X: 0.5, Y: 0.5})
		for j := range minorSegs {
			nj := (j + 1) % minorSegs
			i0 := b.AddVert(pts[last][j], nEnd, math3d.Vec2{X: 0, Y: 0})
			i1 := b.AddVert(pts[last][nj], nEnd, math3d.Vec2{X: 1, Y: 0})
			b.indices = append(b.indices, cEnd, i1, i0)
		}
	}
}

func (b *mcrnBuilder) Mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.WithArea(b.positions, b.indices),
	})
}

// mcrnAddHookAssembly emits a hanging hoist cable (single or twin), sheave block, and curved J-hook.
// topPt is where the cable attaches; drop is the cable drop distance; scale scales the block & hook.
func mcrnAddHookAssembly(hw, accent *mcrnBuilder, topPt mcrnVec3, drop, scale float64, twinCable bool) {
	blockH := 0.32 * scale
	hookR := 0.14 * scale
	hookTube := 0.036 * scale
	minTopClearance := blockH + hookR*2.4 + hookTube + 0.08
	maxDrop := topPt.y - minTopClearance
	if maxDrop < 0.05 {
		maxDrop = 0.05
	}
	effDrop := drop
	if effDrop > maxDrop {
		effDrop = maxDrop
	}

	blockTopY := topPt.y - effDrop
	blockBotY := blockTopY - blockH
	cableR := 0.018 * scale
	if cableR < 0.01 {
		cableR = 0.01
	}

	if twinCable {
		off := 0.11 * scale
		hw.AddCylinder(mcrnV(topPt.x, topPt.y, topPt.z-off), mcrnV(topPt.x, blockTopY, topPt.z-off), cableR, cableR, 8, true, true)
		hw.AddCylinder(mcrnV(topPt.x, topPt.y, topPt.z+off), mcrnV(topPt.x, blockTopY, topPt.z+off), cableR, cableR, 8, true, true)
	} else {
		hw.AddCylinder(topPt, mcrnV(topPt.x, blockTopY, topPt.z), cableR, cableR, 8, true, true)
	}

	// Hook sheave block (accent cheek plates + hardware sheave + shank)
	bw := 0.24 * scale
	bd := 0.30 * scale
	accent.AddBox(topPt.x-bw*0.5, blockBotY, topPt.z-bd*0.5, topPt.x+bw*0.5, blockTopY, topPt.z+bd*0.5)
	hw.AddCylinder(mcrnV(topPt.x-bw*0.62, (blockTopY+blockBotY)*0.5, topPt.z), mcrnV(topPt.x+bw*0.62, (blockTopY+blockBotY)*0.5, topPt.z), 0.045*scale, 0.045*scale, 10, true, true)

	// Shank below block
	shankBotY := blockBotY - 0.10*scale
	hw.AddCylinder(mcrnV(topPt.x, blockBotY, topPt.z), mcrnV(topPt.x, shankBotY, topPt.z), 0.04*scale, 0.036*scale, 10, true, true)

	// Forged J-hook curving in the XY plane (axis = +Z)
	hookCenter := mcrnV(topPt.x, shankBotY-hookR, topPt.z)
	hw.AddTorusArc(hookCenter, mcrnV(0, 0, 1), mcrnV(0, 1, 0), hookR, hookTube, 0, math.Pi*1.38, 16, 8, true)
}

// mcrnBuildTower builds a skyscraper construction tower crane.
func mcrnBuildTower(frame, accent, hw *mcrnBuilder, opts MeshCraneOptions, rng *mcrnRNG) {
	H := opts.Height
	R := opts.Reach
	yawRad := opts.Yaw * math.Pi / 180.0

	mastW := math.Max(0.8, math.Min(1.6, H*0.09))
	halfM := mastW * 0.5
	chord := math.Max(0.07, mastW*0.085)
	brace := chord * 0.65

	// 1. Concrete ballast base slab & cross outriggers grounded at Y = 0
	baseW := mastW * 2.4
	baseH := math.Max(0.35, mastW*0.35)
	accent.AddBox(-baseW*0.5, 0, -baseW*0.5, baseW*0.5, baseH, baseW*0.5)
	// Corner ballast blocks
	ballastW := baseW * 0.34
	ballastH := baseH * 1.15
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (baseW*0.5 - ballastW*0.52)
			cz := sz * (baseW*0.5 - ballastW*0.52)
			accent.AddBoxCenter(cx, baseH+ballastH*0.5, cz, ballastW, ballastH, ballastW)
		}
	}
	// Steel base anchoring collar
	frame.AddBox(-halfM*1.15, baseH, -halfM*1.15, halfM*1.15, baseH+0.18, halfM*1.15)

	// 2. Square lattice-truss mast from baseH to H
	mastTopY := H
	bayH := mastW * 1.1
	bays := max(2, int(math.Round((mastTopY-baseH)/bayH)))
	actualBayH := (mastTopY - baseH) / float64(bays)

	// 4 vertical corner chords
	corners := [4][2]float64{
		{-halfM, -halfM},
		{halfM, -halfM},
		{halfM, halfM},
		{-halfM, halfM},
	}
	for _, c := range corners {
		frame.AddBeam(mcrnV(c[0], baseH, c[1]), mcrnV(c[0], mastTopY, c[1]), chord, chord)
	}
	// Horizontal girts & alternating diagonal lacing on all 4 faces
	for i := range bays {
		y0 := baseH + float64(i)*actualBayH
		y1 := y0 + actualBayH
		for f := range 4 {
			nf := (f + 1) % 4
			p00 := mcrnV(corners[f][0], y0, corners[f][1])
			p10 := mcrnV(corners[nf][0], y0, corners[nf][1])
			p01 := mcrnV(corners[f][0], y1, corners[f][1])
			p11 := mcrnV(corners[nf][0], y1, corners[nf][1])
			// Top horizontal girt
			frame.AddBeam(p01, p11, brace, brace)
			// Alternating diagonal
			if (i+f)%2 == 0 {
				frame.AddBeam(p00, p11, brace, brace)
			} else {
				frame.AddBeam(p10, p01, brace, brace)
			}
		}
	}

	// 3. Slewing ring turntable at mastTopY
	slewH := math.Max(0.28, mastW*0.24)
	hw.AddCylinder(mcrnV(0, mastTopY, 0), mcrnV(0, mastTopY+slewH, 0), halfM*1.05, halfM*1.05, 18, true, true)

	// Upper slewing assembly rotates by yawRad around (0, 0, 0)
	pivot := mcrnV(0, 0, 0)
	frame.setSlew(pivot, yawRad)
	accent.setSlew(pivot, yawRad)
	hw.setSlew(pivot, yawRad)

	jibBaseY := mastTopY + slewH
	boomH := math.Max(0.75, mastW*0.85)
	boomW := mastW * 0.85
	halfBW := boomW * 0.5

	// 4. Cathead / apex A-frame tower above slewing ring
	apexH := math.Max(1.6, math.Min(3.5, R*0.28))
	apexY := jibBaseY + boomH + apexH
	apexPt := mcrnV(0, apexY, 0)
	for _, c := range corners {
		frame.AddBeam(mcrnV(c[0]*0.9, jibBaseY, c[1]*0.9), apexPt, chord*0.9, chord*0.9)
	}
	hw.AddBoxCenter(0, apexY+0.08, 0, chord*2.4, 0.16, chord*2.4)

	// 5. Operator cab cantilevered to +Z side of mast top
	cabW := math.Max(0.95, mastW*0.95)
	cabH := math.Max(1.35, mastW*1.25)
	cabD := math.Max(0.85, mastW*0.82)
	cabX := halfM * 0.4
	cabZ := halfM + cabD*0.5 + 0.08
	// Support bracket
	frame.AddBeam(mcrnV(cabX-cabW*0.35, jibBaseY+0.1, halfM*0.8), mcrnV(cabX-cabW*0.35, jibBaseY+0.1, cabZ+cabD*0.3), brace*1.2, brace*1.2)
	frame.AddBeam(mcrnV(cabX+cabW*0.35, jibBaseY+0.1, halfM*0.8), mcrnV(cabX+cabW*0.35, jibBaseY+0.1, cabZ+cabD*0.3), brace*1.2, brace*1.2)
	// Cab body
	accent.AddBoxCenter(cabX, jibBaseY+cabH*0.5, cabZ, cabW, cabH, cabD)
	// Cab roof overhang & dark window band
	frame.AddBoxCenter(cabX, jibBaseY+cabH+0.06, cabZ, cabW*1.08, 0.10, cabD*1.08)
	hw.AddBoxCenter(cabX+cabW*0.48, jibBaseY+cabH*0.56, cabZ, 0.06, cabH*0.46, cabD*0.76)

	// 6. Long triangular horizontal lattice boom extending along +X to R
	boomBays := max(4, int(math.Round(R/(boomW*1.15))))
	boomStep := R / float64(boomBays)
	topY := jibBaseY + boomH
	// Twin bottom chords + top ridge chord
	frame.AddBeam(mcrnV(-halfM, jibBaseY, -halfBW), mcrnV(R, jibBaseY, -halfBW), chord, chord)
	frame.AddBeam(mcrnV(-halfM, jibBaseY, halfBW), mcrnV(R, jibBaseY, halfBW), chord, chord)
	frame.AddBeam(mcrnV(0, topY, 0), mcrnV(R, topY, 0), chord, chord)
	// Triangular web bays
	for i := range boomBays {
		x0 := float64(i) * boomStep
		x1 := x0 + boomStep
		bL0 := mcrnV(x0, jibBaseY, -halfBW)
		bR0 := mcrnV(x0, jibBaseY, halfBW)
		bL1 := mcrnV(x1, jibBaseY, -halfBW)
		bR1 := mcrnV(x1, jibBaseY, halfBW)
		t0 := mcrnV(x0, topY, 0)
		t1 := mcrnV(x1, topY, 0)
		// Bottom cross tie
		frame.AddBeam(bL1, bR1, brace, brace)
		// Upright / A-ribs at bay end
		frame.AddBeam(bL1, t1, brace, brace)
		frame.AddBeam(bR1, t1, brace, brace)
		// Diagonal side webs
		if i%2 == 0 {
			frame.AddBeam(bL0, t1, brace*0.85, brace*0.85)
			frame.AddBeam(bR0, t1, brace*0.85, brace*0.85)
		} else {
			frame.AddBeam(t0, bL1, brace*0.85, brace*0.85)
			frame.AddBeam(t0, bR1, brace*0.85, brace*0.85)
		}
	}

	// 7. Rear counter-jib extending along -X with concrete counterweight slabs
	counterR := math.Max(2.2, R*0.36)
	counterH := boomH * 0.55
	frame.AddBeam(mcrnV(0, jibBaseY, -halfBW), mcrnV(-counterR, jibBaseY, -halfBW), chord, chord)
	frame.AddBeam(mcrnV(0, jibBaseY, halfBW), mcrnV(-counterR, jibBaseY, halfBW), chord, chord)
	frame.AddBeam(mcrnV(0, jibBaseY+counterH, -halfBW), mcrnV(-counterR, jibBaseY+counterH, -halfBW), brace, brace)
	frame.AddBeam(mcrnV(0, jibBaseY+counterH, halfBW), mcrnV(-counterR, jibBaseY+counterH, halfBW), brace, brace)
	counterBays := max(2, int(math.Round(counterR/(boomW*1.1))))
	cStep := counterR / float64(counterBays)
	for i := 1; i <= counterBays; i++ {
		cx := -float64(i) * cStep
		frame.AddBeam(mcrnV(cx, jibBaseY, -halfBW), mcrnV(cx, jibBaseY, halfBW), brace, brace)
		frame.AddBeam(mcrnV(cx, jibBaseY, -halfBW), mcrnV(cx, jibBaseY+counterH, -halfBW), brace, brace)
		frame.AddBeam(mcrnV(cx, jibBaseY, halfBW), mcrnV(cx, jibBaseY+counterH, halfBW), brace, brace)
	}
	// Concrete counterweight blocks near the tail of the counter-jib
	cwCount := 4
	cwThick := math.Min(0.28, (counterR*0.42)/float64(cwCount))
	cwGap := 0.06
	cwW := boomW * 1.12
	cwH := math.Max(0.95, boomH*1.15)
	for i := range cwCount {
		cx := -counterR + 0.25 + float64(i)*(cwThick+cwGap)
		accent.AddBoxCenter(cx, jibBaseY+cwH*0.42, 0, cwThick, cwH, cwW)
	}

	// 8. Pendant tension tie rods from apex to boom & counter-jib
	rodR := math.Max(0.022, chord*0.26)
	hw.AddCylinder(apexPt, mcrnV(R*0.68, topY, 0), rodR, rodR, 8, true, true)
	hw.AddCylinder(apexPt, mcrnV(R*0.36, topY, 0), rodR*0.85, rodR*0.85, 8, true, true)
	hw.AddCylinder(apexPt, mcrnV(-counterR*0.88, jibBaseY+counterH, -halfBW*0.8), rodR, rodR, 8, true, true)
	hw.AddCylinder(apexPt, mcrnV(-counterR*0.88, jibBaseY+counterH, halfBW*0.8), rodR, rodR, 8, true, true)

	// 9. Trolley carriage & hanging hoist hook
	trolleyFrac := rng.RangeF(0.62, 0.78)
	trolleyX := R * trolleyFrac
	trolleyL := math.Max(0.55, boomW*0.72)
	hw.AddBoxCenter(trolleyX, jibBaseY-0.08, 0, trolleyL, 0.16, boomW*1.08)
	// Trolley wheels
	for _, dx := range []float64{-trolleyL * 0.34, trolleyL * 0.34} {
		for _, dz := range []float64{-halfBW, halfBW} {
			hw.AddCylinder(mcrnV(trolleyX+dx, jibBaseY, dz-0.05), mcrnV(trolleyX+dx, jibBaseY, dz+0.05), 0.08, 0.08, 10, true, true)
		}
	}

	hookScale := math.Max(0.85, math.Min(1.5, mastW*0.95))
	mcrnAddHookAssembly(hw, accent, mcrnV(trolleyX, jibBaseY-0.16, 0), opts.HookDrop, hookScale, true)

	frame.clearSlew()
	accent.clearSlew()
	hw.clearSlew()
}

// mcrnBuildHarbor builds a medieval wooden dockside rotating jib / treadwheel crane.
func mcrnBuildHarbor(frame, accent, hw *mcrnBuilder, opts MeshCraneOptions, rng *mcrnRNG) {
	H := opts.Height
	R := opts.Reach
	yawRad := opts.Yaw * math.Pi / 180.0

	postS := math.Max(0.24, math.Min(0.45, H*0.065))
	sillH := postS * 0.85
	baseSpan := math.Max(2.2, H*0.48)

	// 1. Heavy timber cross-sill base grounded at Y = 0
	frame.AddBox(-baseSpan*0.5, 0, -postS*0.55, baseSpan*0.5, sillH, postS*0.55)
	frame.AddBox(-postS*0.55, 0, -baseSpan*0.5, postS*0.55, sillH, baseSpan*0.5)
	// Corner iron tie-plates / foot pads on sill ends (bottom flush at Y = 0)
	for _, s := range []float64{-1, 1} {
		accent.AddBoxCenter(s*(baseSpan*0.46), sillH*0.52, 0, postS*0.5, sillH*1.04, postS*1.18)
		accent.AddBoxCenter(0, sillH*0.52, s*(baseSpan*0.46), postS*1.18, sillH*1.04, postS*0.5)
	}

	// Lower stationary king-post pedestal & 4 heavy diagonal knee braces
	pivotY := math.Max(1.4, H*0.34)
	frame.AddBoxCenter(0, sillH+(pivotY-sillH)*0.5, 0, postS*1.15, pivotY-sillH, postS*1.15)
	braceThick := postS * 0.72
	for _, dir := range [4][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		p0 := mcrnV(dir[0]*(baseSpan*0.40), sillH*0.85, dir[1]*(baseSpan*0.40))
		p1 := mcrnV(dir[0]*(postS*0.45), pivotY*0.92, dir[1]*(postS*0.45))
		frame.AddBeam(p0, p1, braceThick, braceThick)
	}
	// Iron slewing collar at pivotY
	hw.AddCylinder(mcrnV(0, pivotY-0.08, 0), mcrnV(0, pivotY+0.14, 0), postS*0.78, postS*0.78, 14, true, true)

	// Upper rotating timber jib assembly
	pivot := mcrnV(0, 0, 0)
	frame.setSlew(pivot, yawRad)
	accent.setSlew(pivot, yawRad)
	hw.setSlew(pivot, yawRad)

	// 2. Vertical main timber mast rising to H
	frame.AddBoxCenter(0, pivotY+(H-pivotY)*0.5, 0, postS, H-pivotY, postS)
	// Iron reinforcement bands along mast
	for _, frac := range []float64{0.35, 0.70, 0.96} {
		by := pivotY + (H-pivotY)*frac
		hw.AddBoxCenter(0, by, 0, postS*1.12, 0.08, postS*1.12)
	}

	// 3. Angled timber jib arm extending to +X = R with diagonal under-strut
	jibStartY := pivotY + (H-pivotY)*0.55
	jibTipY := H + math.Max(0.45, R*0.18)
	jibTip := mcrnV(R, jibTipY, 0)
	jibMid := mcrnV(R*0.58, jibStartY+(jibTipY-jibStartY)*0.58, 0)
	// Main angled jib beam
	frame.AddBeam(mcrnV(-postS*0.3, jibStartY, 0), jibTip, postS*0.82, postS*0.92)
	// Heavy under-brace strut from lower mast to jib mid
	frame.AddBeam(mcrnV(postS*0.3, pivotY+0.25, 0), jibMid, postS*0.72, postS*0.78)
	// Upper tie beam from mast head to jib
	frame.AddBeam(mcrnV(0, H-postS*0.3, 0), mcrnV(R*0.76, jibStartY+(jibTipY-jibStartY)*0.76, 0), postS*0.55, postS*0.55)

	// 4. Rear timber treadwheel drum & counterbalance housing on -X side
	wheelR := math.Max(0.65, math.Min(1.35, H*0.22))
	wheelCenter := mcrnV(-wheelR*0.88-postS*0.4, pivotY+wheelR*0.72, 0)
	// Rear timber support arms
	frame.AddBeam(mcrnV(0, pivotY+0.22, -postS*0.5), mcrnV(wheelCenter.x, wheelCenter.y, -postS*0.85), postS*0.48, postS*0.48)
	frame.AddBeam(mcrnV(0, pivotY+0.22, postS*0.5), mcrnV(wheelCenter.x, wheelCenter.y, postS*0.85), postS*0.48, postS*0.48)
	// Treadwheel wooden rim (torus in XY plane, axis = +Z)
	accent.AddTorusArc(wheelCenter, mcrnV(0, 0, 1), mcrnV(1, 0, 0), wheelR, postS*0.32, 0, 2.0*math.Pi, 20, 8, false)
	// Spokes (6 wooden spokes)
	spokeOffset := rng.RangeF(0, math.Pi/3.0)
	for i := range 6 {
		ang := spokeOffset + float64(i)*math.Pi/3.0
		pRim := mcrnV(wheelCenter.x+wheelR*math.Cos(ang), wheelCenter.y+wheelR*math.Sin(ang), wheelCenter.z)
		accent.AddBeam(wheelCenter, pRim, postS*0.28, postS*0.28)
	}
	// Axle & winding drum
	hw.AddCylinder(mcrnV(wheelCenter.x, wheelCenter.y, -postS*1.1), mcrnV(wheelCenter.x, wheelCenter.y, postS*1.1), postS*0.32, postS*0.32, 12, true, true)

	// 5. Wooden pulley wheel (sheave) at jib tip + iron axle + running rope
	sheaveR := math.Max(0.18, postS*0.72)
	sheaveCenter := mcrnV(R-sheaveR*0.2, jibTipY-sheaveR*0.55, 0)
	accent.AddCylinder(mcrnV(sheaveCenter.x, sheaveCenter.y, -0.06), mcrnV(sheaveCenter.x, sheaveCenter.y, 0.06), sheaveR, sheaveR, 14, true, true)
	hw.AddCylinder(mcrnV(sheaveCenter.x, sheaveCenter.y, -0.14), mcrnV(sheaveCenter.x, sheaveCenter.y, 0.14), 0.04, 0.04, 10, true, true)
	// Rope from winding drum up to mast head and out to jib tip sheave
	ropeR := 0.022
	hw.AddCylinder(mcrnV(wheelCenter.x, wheelCenter.y+postS*0.3, 0), mcrnV(0, H-0.05, 0), ropeR, ropeR, 8, true, true)
	hw.AddCylinder(mcrnV(0, H-0.05, 0), mcrnV(sheaveCenter.x, sheaveCenter.y+sheaveR*0.85, 0), ropeR, ropeR, 8, true, true)

	// 6. Hanging rope & forged iron cargo hook
	hookScale := math.Max(0.8, math.Min(1.25, postS*3.0))
	mcrnAddHookAssembly(hw, accent, mcrnV(sheaveCenter.x+sheaveR*0.45, sheaveCenter.y, 0), opts.HookDrop, hookScale, false)

	frame.clearSlew()
	accent.clearSlew()
	hw.clearSlew()
}

// mcrnBuildGantry builds an industrial shipping-yard A-frame rail-mounted portal gantry crane.
func mcrnBuildGantry(frame, accent, hw *mcrnBuilder, opts MeshCraneOptions, rng *mcrnRNG) {
	H := opts.Height
	span := opts.Reach
	yawRad := opts.Yaw * math.Pi / 180.0

	halfSpan := span * 0.5
	legSpreadZ := math.Max(1.6, H*0.42)
	halfSpreadZ := legSpreadZ * 0.5
	colW := math.Max(0.24, math.Min(0.55, H*0.065))

	// 1. Twin ground rail bogie sill beams & wheel housings sitting at Y = 0
	bogieH := math.Max(0.32, colW*1.1)
	bogieW := colW * 1.45
	bogieL := legSpreadZ + colW*2.2
	wheelR := bogieH * 0.42

	for _, sx := range []float64{-1, 1} {
		bx := sx * halfSpan
		// Bogie beam slightly raised on rail wheels, wheel bottoms at Y = 0
		wheelY := wheelR
		accent.AddBoxCenter(bx, wheelY+bogieH*0.5, 0, bogieW, bogieH, bogieL)
		// 4 steel rail wheels per bogie touching Y = 0
		for _, wz := range []float64{-bogieL * 0.38, -bogieL * 0.16, bogieL * 0.16, bogieL * 0.38} {
			hw.AddCylinder(mcrnV(bx-bogieW*0.36, wheelY, wz), mcrnV(bx+bogieW*0.36, wheelY, wz), wheelR, wheelR, 12, true, true)
		}
		// Ground rail bumper pads at Y = 0 on ends
		for _, sz := range []float64{-1, 1} {
			hw.AddBoxCenter(bx, wheelR*0.5, sz*(bogieL*0.48), bogieW*0.75, wheelR, 0.14)
		}

		// 2. Left & right A-frame portal leg towers rising from bogie to overhead beam
		topY := H - colW*1.1
		legBaseY := wheelY + bogieH*0.85
		topZ := colW * 0.65
		// Front & rear A-legs
		frame.AddBeam(mcrnV(bx, legBaseY, -halfSpreadZ), mcrnV(bx, topY, -topZ), colW, colW)
		frame.AddBeam(mcrnV(bx, legBaseY, halfSpreadZ), mcrnV(bx, topY, topZ), colW, colW)
		// Horizontal mid cross-ties & diagonal bracing between A-legs
		for _, frac := range []float64{0.36, 0.68} {
			cy := legBaseY + (topY-legBaseY)*frac
			cz := halfSpreadZ*(1.0-frac) + topZ*frac
			frame.AddBeam(mcrnV(bx, cy, -cz), mcrnV(bx, cy, cz), colW*0.65, colW*0.65)
		}
		// X-brace in lower bay
		cy1 := legBaseY + (topY-legBaseY)*0.36
		cz1 := halfSpreadZ*0.64 + topZ*0.36
		frame.AddBeam(mcrnV(bx, legBaseY+0.15, -halfSpreadZ*0.92), mcrnV(bx, cy1, cz1), colW*0.45, colW*0.45)
		frame.AddBeam(mcrnV(bx, legBaseY+0.15, halfSpreadZ*0.92), mcrnV(bx, cy1, -cz1), colW*0.45, colW*0.45)
		// Knee brace from leg up to main bridge girder
		inward := -sx * math.Min(1.0, span*0.18)
		frame.AddBeam(mcrnV(bx, topY-colW*2.2, 0), mcrnV(bx+inward, topY, 0), colW*0.6, colW*0.6)
	}

	// 3. Overhead double-girder bridge beam with cantilevered ends
	overhang := math.Max(0.75, span*0.18)
	beamHalfX := halfSpan + overhang
	girderH := math.Max(0.45, colW*1.65)
	girderW := colW * 0.72
	girderOffZ := colW * 0.75
	girderBotY := H - girderH

	for _, sz := range []float64{-1, 1} {
		gz := sz * girderOffZ
		// Web
		frame.AddBox(-beamHalfX, girderBotY, gz-girderW*0.35, beamHalfX, H, gz+girderW*0.35)
		// Top & bottom flanges
		frame.AddBox(-beamHalfX, H-0.08, gz-girderW*0.75, beamHalfX, H, gz+girderW*0.75)
		frame.AddBox(-beamHalfX, girderBotY, gz-girderW*0.75, beamHalfX, girderBotY+0.08, gz+girderW*0.75)
	}
	// End tie plates & hazard accent stripes
	for _, sx := range []float64{-1, 1} {
		accent.AddBoxCenter(sx*beamHalfX, girderBotY+girderH*0.5, 0, 0.14, girderH*1.02, girderOffZ*2.0+girderW*1.6)
	}

	// 4. Overhead hoist trolley riding along the bridge girders
	trolleyX := rng.RangeF(-halfSpan*0.35, halfSpan*0.35)
	trolleyW := math.Max(0.9, colW*3.0)
	trolleyD := girderOffZ*2.0 + girderW*1.2
	hw.AddBoxCenter(trolleyX, H+0.14, 0, trolleyW, 0.28, trolleyD)
	accent.AddBoxCenter(trolleyX, H+0.38, 0, trolleyW*0.75, 0.24, trolleyD*0.68)

	// 5. Hanging hoist cables & rotatable spreader beam + cargo hook (slews by yawRad)
	pivot := mcrnV(trolleyX, 0, 0)
	frame.setSlew(pivot, yawRad)
	accent.setSlew(pivot, yawRad)
	hw.setSlew(pivot, yawRad)

	spreaderLen := math.Max(1.4, math.Min(3.2, span*0.38))
	spreaderW := math.Max(0.32, colW*1.1)
	spreaderH := math.Max(0.18, colW*0.6)
	hookScale := math.Max(0.75, math.Min(1.2, colW*2.8))

	minSpreaderY := 0.95*hookScale + spreaderH + 0.22
	maxDrop := girderBotY - minSpreaderY
	if maxDrop < 0.05 {
		maxDrop = 0.05
	}
	effDrop := math.Min(opts.HookDrop, maxDrop)
	spreaderTopY := girderBotY - effDrop
	spreaderBotY := spreaderTopY - spreaderH

	// 4 hoist cables down to spreader corners
	cableR := 0.018
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			hw.AddCylinder(
				mcrnV(trolleyX+sx*trolleyW*0.34, girderBotY, sz*girderOffZ*0.75),
				mcrnV(trolleyX+sx*spreaderLen*0.36, spreaderTopY, sz*spreaderW*0.35),
				cableR, cableR, 8, true, true,
			)
		}
	}
	// Spreader bar in accent color
	accent.AddBoxCenter(trolleyX, spreaderBotY+spreaderH*0.5, 0, spreaderLen, spreaderH, spreaderW)
	// Corner twistlock lugs
	for _, sx := range []float64{-1, 1} {
		hw.AddBoxCenter(trolleyX+sx*(spreaderLen*0.46), spreaderBotY-0.06, 0, 0.14, 0.12, spreaderW*1.08)
	}
	// Center hook beneath spreader
	mcrnAddHookAssembly(hw, accent, mcrnV(trolleyX, spreaderBotY, 0), 0.12, hookScale, false)

	frame.clearSlew()
	accent.clearSlew()
	hw.clearSlew()
}

// mcrnBuildJib builds a compact workshop/dockside steel pillar jib crane.
func mcrnBuildJib(frame, accent, hw *mcrnBuilder, opts MeshCraneOptions, rng *mcrnRNG) {
	H := opts.Height
	R := opts.Reach
	yawRad := opts.Yaw * math.Pi / 180.0

	colR := math.Max(0.14, math.Min(0.32, H*0.055))
	baseR := colR * 2.4
	baseH := 0.10

	// 1. Heavy circular steel baseplate grounded at Y = 0 with radial gusset ribs
	accent.AddCylinder(mcrnV(0, 0, 0), mcrnV(0, baseH, 0), baseR, baseR, 20, true, true)
	// Anchor bolts around flange
	for i := range 8 {
		ang := float64(i) * math.Pi / 4.0
		bx := math.Cos(ang) * baseR * 0.82
		bz := math.Sin(ang) * baseR * 0.82
		hw.AddCylinder(mcrnV(bx, baseH, bz), mcrnV(bx, baseH+0.05, bz), 0.025, 0.025, 6, true, true)
	}
	// 4 vertical gusset ribs connecting baseplate to column
	gussetH := math.Min(0.45, H*0.14)
	for _, dir := range [4][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		p0 := mcrnV(dir[0]*baseR*0.85, baseH+0.04, dir[1]*baseR*0.85)
		p1 := mcrnV(dir[0]*colR*0.95, baseH+gussetH, dir[1]*colR*0.95)
		frame.AddBeam(p0, p1, 0.04, 0.12)
	}

	// 2. Cylindrical steel pillar column rising to H
	frame.AddCylinder(mcrnV(0, baseH, 0), mcrnV(0, H, 0), colR, colR, 20, true, true)
	// Top slewing bearing cap
	hw.AddCylinder(mcrnV(0, H, 0), mcrnV(0, H+0.12, 0), colR*1.25, colR*1.25, 20, true, true)

	// Upper slewing assembly rotates by yawRad
	pivot := mcrnV(0, 0, 0)
	frame.setSlew(pivot, yawRad)
	accent.setSlew(pivot, yawRad)
	hw.setSlew(pivot, yawRad)

	// 3. Slewing collar & cantilevered I-beam boom extending along +X to R
	collarH := math.Max(0.42, colR*2.4)
	boomTopY := H
	beamH := math.Max(0.22, math.Min(0.42, R*0.075))
	boomBotY := boomTopY - beamH
	flangeW := beamH * 0.62
	flangeT := math.Max(0.025, beamH*0.12)
	webT := math.Max(0.02, beamH*0.10)

	accent.AddCylinder(mcrnV(0, boomTopY-collarH, 0), mcrnV(0, boomTopY+0.04, 0), colR*1.22, colR*1.22, 18, true, true)
	// I-beam: top flange, center web, bottom flange
	frame.AddBox(0, boomTopY-flangeT, -flangeW*0.5, R, boomTopY, flangeW*0.5)
	frame.AddBox(0, boomBotY+flangeT, -webT*0.5, R, boomTopY-flangeT, webT*0.5)
	frame.AddBox(0, boomBotY, -flangeW*0.5, R, boomBotY+flangeT, flangeW*0.5)
	// End stop bumper at tip of boom
	accent.AddBox(R-0.06, boomBotY-0.02, -flangeW*0.56, R+0.02, boomTopY+0.02, flangeW*0.56)

	// Under-boom diagonal brace from lower column collar to boom underside
	braceLowY := math.Max(baseH+gussetH+0.1, boomBotY-math.Min(1.2, R*0.36))
	accent.AddCylinder(mcrnV(0, braceLowY-0.12, 0), mcrnV(0, braceLowY+0.12, 0), colR*1.18, colR*1.18, 16, true, true)
	frame.AddBeam(mcrnV(colR*0.8, braceLowY, 0), mcrnV(R*0.48, boomBotY+0.02, 0), beamH*0.36, beamH*0.42)

	// 4. Compact chain-hoist trolley on bottom flange & hanging hook
	trolleyX := R * rng.RangeF(0.60, 0.80)
	trolleyL := math.Max(0.32, beamH*1.35)
	hw.AddBoxCenter(trolleyX, boomBotY-0.09, 0, trolleyL, 0.18, flangeW*1.22)
	// Electric hoist motor drum on side
	accent.AddCylinder(mcrnV(trolleyX-trolleyL*0.3, boomBotY-0.12, flangeW*0.5), mcrnV(trolleyX-trolleyL*0.3, boomBotY-0.12, flangeW*0.5+0.24), 0.10, 0.10, 12, true, true)

	hookScale := math.Max(0.65, math.Min(1.1, beamH*3.2))
	mcrnAddHookAssembly(hw, accent, mcrnV(trolleyX, boomBotY-0.18, 0), opts.HookDrop, hookScale, false)

	frame.clearSlew()
	accent.clearSlew()
	hw.clearSlew()
}

// mcrnBuildDerrick builds a rugged industrial/mining guyed A-frame boom derrick crane.
func mcrnBuildDerrick(frame, accent, hw *mcrnBuilder, opts MeshCraneOptions, rng *mcrnRNG) {
	H := opts.Height
	R := opts.Reach
	yawRad := opts.Yaw * math.Pi / 180.0

	mastS := math.Max(0.28, math.Min(0.6, H*0.065))
	plinthH := 0.28
	plinthW := mastS * 3.4

	// 1. Anchored steel/concrete base plinth & rear stiffleg anchor pads at Y = 0
	accent.AddBoxCenter(0, plinthH*0.5, 0, plinthW, plinthH, plinthW)

	legDist := math.Max(2.2, H*0.62)
	legSpreadZ := math.Max(2.0, H*0.52)
	anchorL := mcrnV(-legDist, 0, -legSpreadZ*0.5)
	anchorR := mcrnV(-legDist, 0, legSpreadZ*0.5)
	for _, a := range []mcrnVec3{anchorL, anchorR} {
		accent.AddBoxCenter(a.x, plinthH*0.5, a.z, mastS*2.2, plinthH, mastS*2.2)
		// Horizontal sill ties from central plinth to stiffleg anchors
		frame.AddBeam(mcrnV(0, plinthH*0.55, 0), mcrnV(a.x, plinthH*0.55, a.z), mastS*0.65, mastS*0.55)
	}
	// Cross sill between the two rear anchors
	frame.AddBeam(mcrnV(anchorL.x, plinthH*0.55, anchorL.z), mcrnV(anchorR.x, plinthH*0.55, anchorR.z), mastS*0.55, mastS*0.48)

	// 2. Stationary A-frame mast & diagonal stifflegs rising to H
	mastTop := mcrnV(0, H, 0)
	frame.AddBeam(mcrnV(0, plinthH, 0), mastTop, mastS, mastS)
	frame.AddBeam(mcrnV(anchorL.x, plinthH, anchorL.z), mastTop, mastS*0.72, mastS*0.72)
	frame.AddBeam(mcrnV(anchorR.x, plinthH, anchorR.z), mastTop, mastS*0.72, mastS*0.72)
	// Rear A-frame horizontal cross-brace
	midFrac := 0.48
	midL := mcrnAdd(mcrnScale(mcrnV(anchorL.x, plinthH, anchorL.z), 1-midFrac), mcrnScale(mastTop, midFrac))
	midR := mcrnAdd(mcrnScale(mcrnV(anchorR.x, plinthH, anchorR.z), 1-midFrac), mcrnScale(mastTop, midFrac))
	frame.AddBeam(midL, midR, mastS*0.52, mastS*0.52)

	// 3. Winch drum & hoist engine assembly mounted on the rear sill frame
	winchX := -legDist * 0.52
	winchY := plinthH + 0.36
	winchW := math.Max(0.75, mastS*2.2)
	// Winch side cheeks
	accent.AddBoxCenter(winchX, winchY, -winchW*0.55, 0.58, 0.56, 0.12)
	accent.AddBoxCenter(winchX, winchY, winchW*0.55, 0.58, 0.56, 0.12)
	// Cable drum
	hw.AddCylinder(mcrnV(winchX, winchY+0.04, -winchW*0.48), mcrnV(winchX, winchY+0.04, winchW*0.48), 0.24, 0.24, 16, true, true)
	// Drive motor housing
	accent.AddBoxCenter(winchX-0.42, winchY-0.04, 0, 0.38, 0.42, winchW*0.72)

	// Slewing bull-wheel at mast base
	bullR := math.Max(0.55, mastS*1.8)
	hw.AddTorusArc(mcrnV(0, plinthH+0.26, 0), mcrnV(0, 1, 0), mcrnV(1, 0, 0), bullR, 0.05, 0, 2.0*math.Pi, 20, 8, false)
	// Mast-head swivel block
	hw.AddCylinder(mcrnV(0, H-0.08, 0), mcrnV(0, H+0.22, 0), mastS*0.65, mastS*0.55, 12, true, true)

	// Upper slewing lattice boom & hoist cables rotate by yawRad
	pivot := mcrnV(0, 0, 0)
	frame.setSlew(pivot, yawRad)
	accent.setSlew(pivot, yawRad)
	hw.setSlew(pivot, yawRad)

	// 4. Diagonal lattice boom luffing upward from mast foot to horizontal reach R
	boomBase := mcrnV(mastS*0.65, plinthH+0.32, 0)
	luffElev := rng.RangeF(0.65, 0.85) * H
	boomTip := mcrnV(R, math.Max(plinthH+1.6, luffElev), 0)
	boomDir, _ := mcrnNorm(mcrnSub(boomTip, boomBase))
	boomLen := mcrnLen(mcrnSub(boomTip, boomBase))
	bU, bV := mcrnOrthonormalBasis(boomDir)

	boomW := math.Max(0.32, mastS*1.15)
	halfBW := boomW * 0.5
	chord := math.Max(0.055, boomW*0.15)
	brace := chord * 0.7

	// 4 lattice chords tapering at base and tip
	cornerOffsets := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	boomBays := max(4, int(math.Round(boomLen/(boomW*1.3))))
	ptAt := func(bay int, ci int) mcrnVec3 {
		t := float64(bay) / float64(boomBays)
		// Slight diamond taper at the very ends
		scale := 1.0
		if bay == 0 || bay == boomBays {
			scale = 0.52
		}
		center := mcrnAdd(boomBase, mcrnScale(boomDir, boomLen*t))
		offU := mcrnScale(bU, cornerOffsets[ci][0]*halfBW*scale)
		offV := mcrnScale(bV, cornerOffsets[ci][1]*halfBW*scale)
		return mcrnAdd(center, mcrnAdd(offU, offV))
	}

	for bay := range boomBays {
		for ci := range 4 {
			ni := (ci + 1) % 4
			p00 := ptAt(bay, ci)
			p01 := ptAt(bay+1, ci)
			p10 := ptAt(bay, ni)
			p11 := ptAt(bay+1, ni)
			// Longitudinal chord segment
			frame.AddBeam(p00, p01, chord, chord)
			// Cross batten
			if bay > 0 {
				frame.AddBeam(p00, p10, brace, brace)
			}
			// Diagonal lacing
			if (bay+ci)%2 == 0 {
				frame.AddBeam(p00, p11, brace*0.85, brace*0.85)
			} else {
				frame.AddBeam(p10, p01, brace*0.85, brace*0.85)
			}
		}
	}

	// Boom-tip sheave head
	sheaveR := math.Max(0.16, boomW*0.42)
	accent.AddBoxCenter(boomTip.x, boomTip.y, boomTip.z, 0.28, 0.28, boomW*0.7)
	hw.AddCylinder(mcrnV(boomTip.x, boomTip.y, -0.07), mcrnV(boomTip.x, boomTip.y, 0.07), sheaveR, sheaveR, 14, true, true)

	// Topping hoist cables from mast top to boom tip
	cableR := 0.022
	hw.AddCylinder(mcrnV(0, H+0.10, -0.08), mcrnV(boomTip.x, boomTip.y+0.08, -0.08), cableR, cableR, 8, true, true)
	hw.AddCylinder(mcrnV(0, H+0.10, 0.08), mcrnV(boomTip.x, boomTip.y+0.08, 0.08), cableR, cableR, 8, true, true)

	// 5. Hanging load cable & weighted hook from boom tip
	hookScale := math.Max(0.8, math.Min(1.3, mastS*2.6))
	mcrnAddHookAssembly(hw, accent, mcrnV(boomTip.x+sheaveR*0.35, boomTip.y, 0), opts.HookDrop, hookScale, false)

	frame.clearSlew()
	accent.clearSlew()
	hw.clearSlew()
}

// BuildMeshCrane constructs a procedural crane scene and its summary report.
func BuildMeshCrane(opts MeshCraneOptions) (*scenemodel.Built, MeshCraneReport, error) {
	frameCol, accentCol, err := mcrnNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshCraneReport{}, err
	}

	rng := mcrnNewRNG(opts.Seed)
	var frame, accent, hw mcrnBuilder

	switch opts.Style {
	case mcrnStyleTower:
		mcrnBuildTower(&frame, &accent, &hw, opts, rng)
	case mcrnStyleHarbor:
		mcrnBuildHarbor(&frame, &accent, &hw, opts, rng)
	case mcrnStyleGantry:
		mcrnBuildGantry(&frame, &accent, &hw, opts, rng)
	case mcrnStyleJib:
		mcrnBuildJib(&frame, &accent, &hw, opts, rng)
	case mcrnStyleDerrick:
		mcrnBuildDerrick(&frame, &accent, &hw, opts, rng)
	}

	// Material PBR tuning by style
	frameRough, frameMetal := float32(0.45), float32(0.35)
	accentRough, accentMetal := float32(0.65), float32(0.20)
	hwRough, hwMetal := float32(0.32), float32(0.85)
	hwHex := "#3a3f46"
	if opts.Style == mcrnStyleHarbor {
		frameRough, frameMetal = 0.82, 0.0
		accentRough, accentMetal = 0.72, 0.15
		hwRough, hwMetal = 0.48, 0.65
		hwHex = "#48443f"
	} else if opts.Style == mcrnStyleTower {
		accentRough, accentMetal = 0.85, 0.05
	}
	_, hwCol, _ := mcrnParseHexColor(hwHex, "hardware")

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crane")
	root.AddChild(node)

	parts := []scenemodel.Part{
		{
			Mesh:       frame.Mesh(),
			MeshID:     0,
			MaterialID: 0,
			Material: scenemodel.Material{
				Name:      "crane_frame",
				BaseColor: frameCol,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			Mesh:       accent.Mesh(),
			MeshID:     1,
			MaterialID: 1,
			Material: scenemodel.Material{
				Name:      "crane_accent",
				BaseColor: accentCol,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			Mesh:       hw.Mesh(),
			MeshID:     2,
			MaterialID: 2,
			Material: scenemodel.Material{
				Name:      "crane_hardware",
				BaseColor: hwCol,
				Roughness: hwRough,
				Metallic:  hwMetal,
			},
		},
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crane": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "crane",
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
		bMin[axis] = mcrnCleanZero64(bMin[axis])
		bMax[axis] = mcrnCleanZero64(bMax[axis])
	}

	rep := MeshCraneReport{
		Style:       opts.Style,
		Height:      mcrnCleanZero64(opts.Height),
		Reach:       mcrnCleanZero64(opts.Reach),
		Yaw:         mcrnCleanZero64(opts.Yaw),
		HookDrop:    mcrnCleanZero64(opts.HookDrop),
		FrameColor:  opts.FrameColor,
		AccentColor: opts.AccentColor,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// WriteMeshCraneGLB generates a procedural crane and writes it atomically to outPath as a GLB file.
func WriteMeshCraneGLB(outPath string, opts MeshCraneOptions) (MeshCraneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCraneReport{}, errors.New("gen mesh crane: output path is required")
	}
	built, rep, err := BuildMeshCrane(opts)
	if err != nil {
		return MeshCraneReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCraneReport{}, fmt.Errorf("gen mesh crane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCraneReport{}, fmt.Errorf("gen mesh crane: mkdir: %w", err)
	}
	if err := mcrnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCraneReport{}, fmt.Errorf("gen mesh crane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcrnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcrane-*.tmp")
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
