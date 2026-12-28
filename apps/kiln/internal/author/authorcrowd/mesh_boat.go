package authorcrowd

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbatDefaultStyle     = "rowboat"
	mbatDefaultLength    = 3.6
	mbatDefaultBeam      = 1.35
	mbatDefaultHullColor = "#7A4E2D"
	mbatDefaultTrimColor = "#4A2E1B"
	mbatDefaultSailColor = "#E8DFC8"
	mbatDefaultSeed      = int64(1)
	mbatNormalEps        = 1e-12
)

// MeshBoatStyles lists the supported procedural watercraft styles.
var MeshBoatStyles = []string{"rowboat", "canoe", "longboat", "raft", "skiff"}

// MeshBoatOptions configures BuildMeshBoat and WriteMeshBoatGLB.
type MeshBoatOptions struct {
	// Style selects the watercraft archetype: rowboat, canoe, longboat, raft, or skiff.
	Style string
	// Length is the overall boat length along Z in metres (> 0, default 3.6).
	Length float64
	// Beam is the maximum hull width along X in metres (> 0, default 1.35).
	Beam float64
	// Oars adds a pair of resting wooden oars or paddles (default true).
	Oars bool
	// Sail adds a mast, yardarm, and curved double-sided billowing sail submesh (default false; CLI defaults true for longboat).
	Sail bool
	// HullColor is the sRGB #RRGGBB base colour for the hull timber (default "#7A4E2D").
	HullColor string
	// TrimColor is the sRGB #RRGGBB base colour for gunwales, ribs, thwarts, and fittings (default "#4A2E1B").
	TrimColor string
	// SailColor is the sRGB #RRGGBB base colour for sail cloth and rope lashings (default "#E8DFC8").
	SailColor string
	// Seed controls deterministic subtle organic plank and log variation (default 1).
	Seed int64
}

// DefaultMeshBoatOptions returns the default procedural watercraft options.
func DefaultMeshBoatOptions() MeshBoatOptions {
	return MeshBoatOptions{
		Style:     mbatDefaultStyle,
		Length:    mbatDefaultLength,
		Beam:      mbatDefaultBeam,
		Oars:      true,
		Sail:      false,
		HullColor: mbatDefaultHullColor,
		TrimColor: mbatDefaultTrimColor,
		SailColor: mbatDefaultSailColor,
		Seed:      mbatDefaultSeed,
	}
}

// MeshBoatReport summarizes a BuildMeshBoat or WriteMeshBoatGLB run.
type MeshBoatReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Beam      float64    `json:"beam"`
	Oars      bool       `json:"oars"`
	Sail      bool       `json:"sail"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbatNormalizedOpts struct {
	style     string
	length    float64
	beam      float64
	oars      bool
	sail      bool
	hullColor [3]float32
	trimColor [3]float32
	sailColor [3]float32
	seed      int64
}

func mbatIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbatClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbatLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mbatParseColor(s, fallback, field string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh boat: %s %q must be #RRGGBB", field, s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh boat: invalid hex %s %q", field, s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func mbatNormalizeOptions(opts MeshBoatOptions) (mbatNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbatDefaultStyle
	}
	validStyle := false
	for _, s := range MeshBoatStyles {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return mbatNormalizedOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshBoatStyles, ", "), opts.Style)
	}
	if !mbatIsFinite(opts.Length) || opts.Length <= 0 {
		return mbatNormalizedOpts{}, fmt.Errorf("gen mesh boat: length must be finite and > 0, got %v", opts.Length)
	}
	if !mbatIsFinite(opts.Beam) || opts.Beam <= 0 {
		return mbatNormalizedOpts{}, fmt.Errorf("gen mesh boat: beam must be finite and > 0, got %v", opts.Beam)
	}

	hullCol, err := mbatParseColor(opts.HullColor, mbatDefaultHullColor, "hull-color")
	if err != nil {
		return mbatNormalizedOpts{}, err
	}
	trimCol, err := mbatParseColor(opts.TrimColor, mbatDefaultTrimColor, "trim-color")
	if err != nil {
		return mbatNormalizedOpts{}, err
	}
	sailCol, err := mbatParseColor(opts.SailColor, mbatDefaultSailColor, "sail-color")
	if err != nil {
		return mbatNormalizedOpts{}, err
	}

	return mbatNormalizedOpts{
		style:     style,
		length:    opts.Length,
		beam:      opts.Beam,
		oars:      opts.Oars,
		sail:      opts.Sail,
		hullColor: hullCol,
		trimColor: trimCol,
		sailColor: sailCol,
		seed:      opts.Seed,
	}, nil
}

type mbatVec3 struct {
	x, y, z float64
}

func (a mbatVec3) Add(b mbatVec3) mbatVec3 { return mbatVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mbatVec3) Sub(b mbatVec3) mbatVec3 { return mbatVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mbatVec3) Mul(s float64) mbatVec3 { return mbatVec3{a.x * s, a.y * s, a.z * s} }

func (a mbatVec3) Dot(b mbatVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mbatVec3) Cross(b mbatVec3) mbatVec3 {
	return mbatVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mbatVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mbatVec3) Norm() mbatVec3 {
	l := a.Len()
	if l < mbatNormalEps {
		return mbatVec3{0, 1, 0}
	}
	return mbatVec3{a.x / l, a.y / l, a.z / l}
}

func (a mbatVec3) ToMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

type mbatSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbatSubmesh) AddVert(p, n mbatVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.Norm()
	m.positions = append(m.positions, p.ToMath3d())
	m.normals = append(m.normals, nn.ToMath3d())
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbatSubmesh) AddTri(p0, p1, p2 mbatVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() < mbatNormalEps {
		return
	}
	nn := n.Norm()
	i0 := m.AddVert(p0, nn, uv0[0], uv0[1])
	i1 := m.AddVert(p1, nn, uv1[0], uv1[1])
	i2 := m.AddVert(p2, nn, uv2[0], uv2[1])
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mbatSubmesh) AddQuad(p0, p1, p2, p3 mbatVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() < mbatNormalEps {
		n = p2.Sub(p0).Cross(p3.Sub(p0))
	}
	if n.Len() < mbatNormalEps {
		return
	}
	nn := n.Norm()
	i0 := m.AddVert(p0, nn, uv0[0], uv0[1])
	i1 := m.AddVert(p1, nn, uv1[0], uv1[1])
	i2 := m.AddVert(p2, nn, uv2[0], uv2[1])
	i3 := m.AddVert(p3, nn, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mbatSubmesh) AddQuadSmooth(p0, p1, p2, p3, n0, n1, n2, n3 mbatVec3, uv0, uv1, uv2, uv3 [2]float64) {
	if p1.Sub(p0).Cross(p2.Sub(p0)).Len() < mbatNormalEps && p2.Sub(p0).Cross(p3.Sub(p0)).Len() < mbatNormalEps {
		return
	}
	i0 := m.AddVert(p0, n0, uv0[0], uv0[1])
	i1 := m.AddVert(p1, n1, uv1[0], uv1[1])
	i2 := m.AddVert(p2, n2, uv2[0], uv2[1])
	i3 := m.AddVert(p3, n3, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func mbatRotateEuler(v mbatVec3, rx, ry, rz float64) mbatVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mbatVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mbatVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mbatVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func (m *mbatSubmesh) AddBox(center, size mbatVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	corners := [8]mbatVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		corners[i] = mbatRotateEuler(corners[i], rx, ry, rz).Add(center)
	}
	// Six outward-facing CCW quads.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{3, 7, 6, 2}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		m.AddQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], uvs[0], uvs[1], uvs[2], uvs[3])
	}
}

func mbatOrthoBasis(axis mbatVec3) (mbatVec3, mbatVec3, mbatVec3) {
	w := axis.Norm()
	ref := mbatVec3{0, 1, 0}
	if math.Abs(w.Dot(ref)) > 0.92 {
		ref = mbatVec3{1, 0, 0}
	}
	u := ref.Cross(w).Norm()
	v := w.Cross(u).Norm()
	return u, v, w
}

func (m *mbatSubmesh) AddCylinder(p0, p1 mbatVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := p1.Sub(p0)
	length := diff.Len()
	if length < mbatNormalEps || segs < 3 {
		return
	}
	u, v, w := mbatOrthoBasis(diff)
	ring0 := make([]mbatVec3, segs+1)
	ring1 := make([]mbatVec3, segs+1)
	norms := make([]mbatVec3, segs+1)
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		cs, sn := math.Cos(theta), math.Sin(theta)
		rad := u.Mul(cs).Add(v.Mul(sn))
		ring0[i] = p0.Add(rad.Mul(r0))
		ring1[i] = p1.Add(rad.Mul(r1))
		norms[i] = rad.Add(w.Mul(slope)).Norm()
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.AddQuadSmooth(
			ring0[i], ring0[i+1], ring1[i+1], ring1[i],
			norms[i], norms[i+1], norms[i+1], norms[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
		)
	}

	if cap0 && r0 > mbatNormalEps {
		negW := w.Mul(-1)
		cIdx := m.AddVert(p0, negW, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			i0 := m.AddVert(ring0[i], negW, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			i1 := m.AddVert(ring0[i+1], negW, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.indices = append(m.indices, cIdx, i1, i0)
		}
	}
	if cap1 && r1 > mbatNormalEps {
		cIdx := m.AddVert(p1, w, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			i0 := m.AddVert(ring1[i], w, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			i1 := m.AddVert(ring1[i+1], w, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.indices = append(m.indices, cIdx, i0, i1)
		}
	}
}

func (m *mbatSubmesh) AddTube(pts []mbatVec3, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capStart && i == 0
		c1 := capEnd && i == len(pts)-2
		m.AddCylinder(pts[i], pts[i+1], radii[i], radii[i+1], segs, c0, c1)
	}
}

type mbatBuilder struct {
	hull mbatSubmesh
	trim mbatSubmesh
	sail mbatSubmesh
	rng  *rand.Rand
}

func (b *mbatBuilder) Jitter(amp float64) float64 {
	return (b.rng.Float64()*2.0 - 1.0) * amp
}

// mbatStation represents one transverse cross-section along the boat's length.
// outer[0] is the keel centerline; outer[len-1] is the starboard gunwale (+X).
// Port side is mirrored across X = 0.
type mbatStation struct {
	t     float64
	z     float64
	outer []mbatVec3
	inner []mbatVec3
}

// mbatLoftHull lofts a thick-walled open wooden hull from stern (stations[0]) to bow (stations[n-1]).
func mbatLoftHull(m *mbatSubmesh, stations []mbatStation, transomStern, transomBow bool) {
	nT := len(stations)
	if nT < 2 {
		return
	}
	nS := len(stations[0].outer)
	if nS < 2 {
		return
	}

	mirrorX := func(p mbatVec3) mbatVec3 { return mbatVec3{-p.x, p.y, p.z} }

	for ti := 0; ti < nT-1; ti++ {
		st0 := stations[ti]
		st1 := stations[ti+1]
		u0 := st0.t
		u1 := st1.t

		for si := 0; si < nS-1; si++ {
			v0 := float64(si) / float64(nS-1)
			v1 := float64(si+1) / float64(nS-1)

			// Starboard outer (+X outward): (p00, p01, p11, p10)
			o00, o01 := st0.outer[si], st0.outer[si+1]
			o10, o11 := st1.outer[si], st1.outer[si+1]
			m.AddQuad(o00, o01, o11, o10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})

			// Port outer (-X outward): (p00, p10, p11, p01)
			po00, po01 := mirrorX(o00), mirrorX(o01)
			po10, po11 := mirrorX(o10), mirrorX(o11)
			m.AddQuad(po00, po10, po11, po01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})

			// Starboard inner (-X inward): (i00, i10, i11, i01)
			i00, i01 := st0.inner[si], st0.inner[si+1]
			i10, i11 := st1.inner[si], st1.inner[si+1]
			m.AddQuad(i00, i10, i11, i01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})

			// Port inner (+X inward): (pi00, pi01, pi11, pi10)
			pi00, pi01 := mirrorX(i00), mirrorX(i01)
			pi10, pi11 := mirrorX(i10), mirrorX(i11)
			m.AddQuad(pi00, pi01, pi11, pi10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}

		// Gunwale top rim cap (+Y upward)
		top := nS - 1
		so0, so1 := st0.outer[top], st1.outer[top]
		si0, si1 := st0.inner[top], st1.inner[top]
		// Starboard top: (so0, si0, si1, so1)
		m.AddQuad(so0, si0, si1, so1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Port top: (po0, po1, pi1, pi0)
		m.AddQuad(mirrorX(so0), mirrorX(so1), mirrorX(si1), mirrorX(si0), [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}

	// Optional transom stern cap at stations[0].
	if transomStern {
		st := stations[0]
		for si := 0; si < nS-1; si++ {
			v0 := float64(si) / float64(nS-1)
			v1 := float64(si+1) / float64(nS-1)
			// Outer transom faces -Z: (portBot, portTop, stbdTop, stbdBot)
			sb, stp := st.outer[si], st.outer[si+1]
			pb, ptp := mirrorX(sb), mirrorX(stp)
			m.AddQuad(pb, ptp, stp, sb, [2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0})

			// Inner transom faces +Z: (portBot, stbdBot, stbdTop, portTop)
			isb, istp := st.inner[si], st.inner[si+1]
			ipb, iptp := mirrorX(isb), mirrorX(istp)
			m.AddQuad(ipb, isb, istp, iptp, [2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
		}
		// Top edge of transom (+Y)
		top := nS - 1
		so, si := st.outer[top], st.inner[top]
		po, pi := mirrorX(so), mirrorX(si)
		m.AddQuad(po, so, si, pi, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	}

	// Optional transom bow cap at stations[nT-1].
	if transomBow {
		st := stations[nT-1]
		for si := 0; si < nS-1; si++ {
			v0 := float64(si) / float64(nS-1)
			v1 := float64(si+1) / float64(nS-1)
			sb, stp := st.outer[si], st.outer[si+1]
			pb, ptp := mirrorX(sb), mirrorX(stp)
			// Outer bow transom faces +Z
			m.AddQuad(pb, sb, stp, ptp, [2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
			// Inner bow transom faces -Z
			isb, istp := st.inner[si], st.inner[si+1]
			ipb, iptp := mirrorX(isb), mirrorX(istp)
			m.AddQuad(ipb, iptp, istp, isb, [2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0})
		}
	}
}

func mbatAddGunwaleRails(trim *mbatSubmesh, stations []mbatStation, radius float64) {
	n := len(stations)
	if n < 2 {
		return
	}
	top := len(stations[0].outer) - 1
	stbd := make([]mbatVec3, n)
	port := make([]mbatVec3, n)
	radii := make([]float64, n)
	for i, st := range stations {
		p := st.outer[top]
		stbd[i] = mbatVec3{p.x + radius*0.25, p.y + radius*0.25, p.z}
		port[i] = mbatVec3{-p.x - radius*0.25, p.y + radius*0.25, p.z}
		radii[i] = radius
	}
	trim.AddTube(stbd, radii, 6, true, true)
	trim.AddTube(port, radii, 6, true, true)
}

func mbatAddInteriorRibs(trim *mbatSubmesh, stations []mbatStation, ribIndices []int, ribRadius float64) {
	for _, idx := range ribIndices {
		if idx <= 0 || idx >= len(stations)-1 {
			continue
		}
		st := stations[idx]
		nS := len(st.inner)
		pts := make([]mbatVec3, 0, nS*2-1)
		radii := make([]float64, 0, nS*2-1)
		for si := nS - 1; si >= 1; si-- {
			p := st.inner[si]
			pts = append(pts, mbatVec3{-p.x * 0.96, p.y + ribRadius*0.35, p.z})
			radii = append(radii, ribRadius)
		}
		for si := 0; si < nS; si++ {
			p := st.inner[si]
			pts = append(pts, mbatVec3{p.x * 0.96, p.y + ribRadius*0.35, p.z})
			radii = append(radii, ribRadius)
		}
		trim.AddTube(pts, radii, 6, true, true)
	}
}

func mbatAddOar(trim *mbatSubmesh, pHandle, pBladeTip mbatVec3, shaftR, bladeW, bladeLen float64) {
	diff := pBladeTip.Sub(pHandle)
	totalLen := diff.Len()
	if totalLen < mbatNormalEps {
		return
	}
	dir := diff.Norm()
	bladeStart := pBladeTip.Sub(dir.Mul(bladeLen))

	// Grip & shaft.
	trim.AddCylinder(pHandle, bladeStart, shaftR*0.85, shaftR, 8, true, true)

	// Flared flat blade aligned with shaft direction.
	u, v, _ := mbatOrthoBasis(dir)
	// Prefer horizontal blade width when possible.
	horiz := mbatVec3{0, 1, 0}.Cross(dir)
	if horiz.Len() > 0.1 {
		u = horiz.Norm()
		v = dir.Cross(u).Norm()
	}
	bladeThick := shaftR * 0.75
	mid := bladeStart.Add(dir.Mul(bladeLen * 0.5))

	// Build a tapered 6-face blade prism from bladeStart to pBladeTip.
	w0 := shaftR * 1.15
	w1 := bladeW * 0.5
	t0 := bladeThick * 0.55
	t1 := bladeThick * 0.28

	// 4 corners at bladeStart, 4 corners at pBladeTip.
	s0 := bladeStart.Sub(u.Mul(w0)).Sub(v.Mul(t0))
	s1 := bladeStart.Add(u.Mul(w0)).Sub(v.Mul(t0))
	s2 := bladeStart.Add(u.Mul(w0)).Add(v.Mul(t0))
	s3 := bladeStart.Sub(u.Mul(w0)).Add(v.Mul(t0))

	e0 := pBladeTip.Sub(u.Mul(w1)).Sub(v.Mul(t1))
	e1 := pBladeTip.Add(u.Mul(w1)).Sub(v.Mul(t1))
	e2 := pBladeTip.Add(u.Mul(w1)).Add(v.Mul(t1))
	e3 := pBladeTip.Sub(u.Mul(w1)).Add(v.Mul(t1))

	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	// Outward faces.
	trim.AddQuad(s0, s1, e1, e0, uvs[0], uvs[1], uvs[2], uvs[3])
	trim.AddQuad(s2, s3, e3, e2, uvs[0], uvs[1], uvs[2], uvs[3])
	trim.AddQuad(s1, s2, e2, e1, uvs[0], uvs[1], uvs[2], uvs[3])
	trim.AddQuad(s3, s0, e0, e3, uvs[0], uvs[1], uvs[2], uvs[3])
	trim.AddQuad(e0, e1, e2, e3, uvs[0], uvs[1], uvs[2], uvs[3])
	_ = mid
}

func mbatAddSailRig(b *mbatBuilder, mastBase mbatVec3, mastHeight, yardWidth, sailHeight, belly float64) {
	mastTop := mastBase.Add(mbatVec3{0, mastHeight, 0})
	mastR0 := mbatClamp(mastHeight*0.022, 0.025, 0.09)
	mastR1 := mastR0 * 0.62
	b.trim.AddCylinder(mastBase, mastTop, mastR0, mastR1, 10, true, true)

	// Mast step block.
	b.trim.AddBox(mastBase.Add(mbatVec3{0, mastR0 * 0.6, 0}), mbatVec3{mastR0 * 4.0, mastR0 * 1.4, mastR0 * 4.5}, 0, 0, 0)

	// Horizontal yardarm near the top of the mast.
	yardY := mastBase.y + mastHeight*0.88
	yardZ := mastBase.z + mastR0*1.15
	yLeft := mbatVec3{-yardWidth * 0.5, yardY, yardZ}
	yRight := mbatVec3{+yardWidth * 0.5, yardY, yardZ}
	yardR := mastR0 * 0.65
	b.trim.AddCylinder(yLeft, yRight, yardR*0.75, yardR*0.75, 8, true, true)

	// Curved billowing square sail (double-sided material).
	const segsU = 10
	const segsV = 8
	grid := make([][]mbatVec3, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		vf := float64(iv) / float64(segsV) // 0 = top (yardarm), 1 = bottom (foot)
		grid[iv] = make([]mbatVec3, segsU+1)
		y := yardY - vf*sailHeight
		// Slight taper toward top and gentle catenary sag at foot.
		widthScale := 0.94 + 0.08*math.Sin(vf*math.Pi*0.75)
		footArch := math.Sin(math.Pi*0.5) * 0.0
		_ = footArch
		for iu := 0; iu <= segsU; iu++ {
			uf := float64(iu) / float64(segsU) // 0 = port, 1 = starboard
			x := (uf - 0.5) * yardWidth * widthScale
			// Billow forward (+Z) peaking at sail center.
			bulge := math.Sin(vf*math.Pi) * (0.35 + 0.65*math.Sin(uf*math.Pi)) * belly
			// Slight upward arch along bottom edge.
			archY := vf * math.Sin(uf*math.Pi) * sailHeight * 0.06
			z := yardZ + bulge
			grid[iv][iu] = mbatVec3{x, y + archY, z}
		}
	}

	for iv := 0; iv < segsV; iv++ {
		v0 := float64(iv) / float64(segsV)
		v1 := float64(iv+1) / float64(segsV)
		for iu := 0; iu < segsU; iu++ {
			u0 := float64(iu) / float64(segsU)
			u1 := float64(iu+1) / float64(segsU)
			p00 := grid[iv][iu]
			p10 := grid[iv][iu+1]
			p11 := grid[iv+1][iu+1]
			p01 := grid[iv+1][iu]
			// Front (+Z) face: (p01, p11, p10, p00) -> (+X) x (+Y) = +Z.
			b.sail.AddQuad(p01, p11, p10, p00, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0}, [2]float64{u0, v0})
		}
	}

	// Forestay and backstay ropes.
	ropeR := mbatClamp(mastR0*0.18, 0.006, 0.016)
	b.sail.AddCylinder(mastTop.Add(mbatVec3{0, -mastHeight * 0.06, 0}), mastBase.Add(mbatVec3{0, 0.2, yardWidth * 0.55}), ropeR, ropeR, 5, false, false)
	b.sail.AddCylinder(mastTop.Add(mbatVec3{0, -mastHeight * 0.06, 0}), mastBase.Add(mbatVec3{0, 0.2, -yardWidth * 0.55}), ropeR, ropeR, 5, false, false)
}

func mbatBuildRowboat(b *mbatBuilder, cfg mbatNormalizedOpts) {
	L, B := cfg.length, cfg.beam
	H := mbatClamp(B*0.42, 0.34, 0.85)
	wall := mbatClamp(B*0.032, 0.025, 0.06)

	const nT = 16
	const nS = 7
	stations := make([]mbatStation, nT)

	for ti := 0; ti < nT; ti++ {
		t := float64(ti) / float64(nT-1)
		z := (t - 0.5) * L

		// Tapered bow (t=1), flat transom stern (t=0).
		var halfW float64
		if t < 0.55 {
			u := t / 0.55
			halfW = B * 0.5 * (0.58 + 0.42*math.Sin(u*math.Pi*0.5))
		} else {
			u := (t - 0.55) / 0.45
			halfW = B * 0.5 * math.Cos(u*math.Pi*0.5)
			if halfW < 0.018 {
				halfW = 0.018
			}
		}

		// Rocker (keel height) and sheer (gunwale height).
		rocker := H * 0.14 * math.Pow(2*t-1, 2)
		sheer := H * (1.0 + 0.22*math.Pow(t, 2.2) + 0.08*math.Pow(1-t, 2.0))

		outer := make([]mbatVec3, nS)
		inner := make([]mbatVec3, nS)
		for si := 0; si < nS; si++ {
			s := float64(si) / float64(nS-1)
			// Rounded bilge profile with subtle clinker lapstrake step.
			clinker := 0.0
			if si > 0 && si < nS-1 {
				clinker = 0.008 * B * (float64(si%2) - 0.5)
			}
			jitter := b.Jitter(0.003 * B)
			x := halfW*math.Pow(math.Sin(s*math.Pi*0.5), 0.72) + clinker + jitter
			if si == 0 {
				x = 0
			}
			y := mbatLerp(rocker, sheer, math.Pow(s, 1.35))
			outer[si] = mbatVec3{x, y, z}

			ix := math.Max(0, x-wall*(0.45+0.55*s))
			if si == 0 {
				ix = 0
			}
			iy := y + wall*(1.0-s)*0.95
			inner[si] = mbatVec3{ix, iy, z}
		}
		stations[ti] = mbatStation{t: t, z: z, outer: outer, inner: inner}
	}

	mbatLoftHull(&b.hull, stations, true, false)
	mbatAddGunwaleRails(&b.trim, stations, wall*0.72)
	mbatAddInteriorRibs(&b.trim, stations, []int{2, 4, 6, 8, 10, 12, 14}, wall*0.48)

	// External keel timber along bottom centerline.
	keelPts := make([]mbatVec3, nT)
	keelR := make([]float64, nT)
	for i, st := range stations {
		keelPts[i] = st.outer[0].Add(mbatVec3{0, -wall * 0.45, 0})
		keelR[i] = wall * 0.65
	}
	b.trim.AddTube(keelPts, keelR, 6, true, true)

	// Floorboard grating planks along bilge.
	for i := -1; i <= 1; i++ {
		fx := float64(i) * B * 0.14
		b.hull.AddBox(mbatVec3{fx, H*0.14 + wall*1.2, -L * 0.05}, mbatVec3{B * 0.11, wall * 0.55, L * 0.62}, 0, 0, 0)
	}

	// Three bench thwarts (stern, midship, bow).
	thwartSpec := [3]struct {
		idx   int
		depth float64
	}{
		{2, L * 0.11},
		{8, L * 0.10},
		{13, L * 0.12},
	}
	for _, ts := range thwartSpec {
		st := stations[ts.idx]
		top := st.inner[len(st.inner)-1]
		w := top.x * 1.92
		y := top.y - H*0.24
		b.trim.AddBox(mbatVec3{0, y, st.z}, mbatVec3{w, wall * 0.85, ts.depth}, 0, 0, 0)
	}

	// Oarlocks amidships on both gunwales.
	midSt := stations[8]
	gunTop := midSt.outer[len(midSt.outer)-1]
	for _, side := range []float64{-1, 1} {
		base := mbatVec3{side * gunTop.x, gunTop.y + wall*0.5, midSt.z}
		b.trim.AddCylinder(base, base.Add(mbatVec3{0, wall * 1.8, 0}), wall*0.28, wall*0.25, 6, true, true)
	}

	if cfg.oars {
		oarY := midSt.inner[len(midSt.inner)-1].y - H*0.18
		for _, side := range []float64{-1, 1} {
			p0 := mbatVec3{side * B * 0.10, oarY + wall*0.6, -L * 0.34}
			p1 := mbatVec3{side * B * 0.24, oarY + wall*1.1, +L * 0.30}
			mbatAddOar(&b.trim, p0, p1, wall*0.42, B*0.11, L*0.20)
		}
	}

	if cfg.sail {
		mastBase := mbatVec3{0, H * 0.16, L * 0.08}
		mbatAddSailRig(b, mastBase, L*0.82, B*1.35, L*0.52, L*0.11)
	}
}

func mbatBuildCanoe(b *mbatBuilder, cfg mbatNormalizedOpts) {
	L, B := cfg.length, cfg.beam
	H := mbatClamp(B*0.44, 0.32, 0.72)
	wall := mbatClamp(B*0.026, 0.018, 0.045)

	const nT = 18
	const nS = 7
	stations := make([]mbatStation, nT)

	for ti := 0; ti < nT; ti++ {
		t := float64(ti) / float64(nT-1)
		z := (t - 0.5) * L

		// Double-ended symmetric planform tapering to sharp stems.
		halfW := B * 0.5 * math.Pow(math.Sin(t*math.Pi), 0.72)
		if halfW < 0.014 {
			halfW = 0.014
		}

		// Dramatic upswept bow and stern stems.
		endFactor := math.Abs(2*t - 1)
		rocker := H * 0.24 * math.Pow(endFactor, 2.6)
		sheer := H * (0.92 + 0.58*math.Pow(endFactor, 3.0))

		outer := make([]mbatVec3, nS)
		inner := make([]mbatVec3, nS)
		for si := 0; si < nS; si++ {
			s := float64(si) / float64(nS-1)
			// Rounded U-bilge with subtle tumblehome near gunwale.
			tumble := 1.0 - 0.06*math.Pow(math.Max(0, s-0.65)/0.35, 2)
			x := halfW * math.Pow(math.Sin(s*math.Pi*0.5), 0.65) * tumble
			if si == 0 {
				x = 0
			} else {
				x += b.Jitter(0.002 * B)
			}
			y := mbatLerp(rocker, sheer, math.Pow(s, 1.25))
			outer[si] = mbatVec3{x, y, z}

			ix := math.Max(0, x-wall*(0.4+0.6*s))
			if si == 0 {
				ix = 0
			}
			iy := y + wall*(1.0-s)*0.95
			inner[si] = mbatVec3{ix, iy, z}
		}
		stations[ti] = mbatStation{t: t, z: z, outer: outer, inner: inner}
	}

	mbatLoftHull(&b.hull, stations, false, false)
	mbatAddGunwaleRails(&b.trim, stations, wall*0.82)
	mbatAddInteriorRibs(&b.trim, stations, []int{2, 4, 6, 8, 9, 11, 13, 15}, wall*0.42)

	// Curved bow and stern stem bands.
	for _, endIdx := range []int{0, nT - 1} {
		st := stations[endIdx]
		pts := make([]mbatVec3, len(st.outer))
		radii := make([]float64, len(st.outer))
		for i, p := range st.outer {
			pts[i] = mbatVec3{0, p.y, p.z}
			radii[i] = wall * 0.85
		}
		b.trim.AddTube(pts, radii, 6, true, true)
	}

	// Two transverse seats + central carrying yoke.
	for _, idx := range []int{4, 9, 13} {
		st := stations[idx]
		top := st.inner[len(st.inner)-1]
		seatDepth := L * 0.075
		if idx == 9 {
			seatDepth = L * 0.032 // narrow carrying yoke
		}
		b.trim.AddBox(mbatVec3{0, top.y - H*0.22, st.z}, mbatVec3{top.x * 1.94, wall * 0.85, seatDepth}, 0, 0, 0)
	}

	if cfg.oars {
		midY := stations[9].inner[len(stations[9].inner)-1].y - H*0.18
		for _, side := range []float64{-1, 1} {
			p0 := mbatVec3{side * B * 0.14, midY + wall*0.4, -L * 0.26}
			p1 := mbatVec3{side * B * 0.08, midY + wall*0.5, +L * 0.24}
			mbatAddOar(&b.trim, p0, p1, wall*0.46, B*0.14, L*0.17)
		}
	}

	if cfg.sail {
		mastBase := mbatVec3{0, H * 0.14, L * 0.10}
		mbatAddSailRig(b, mastBase, L*0.72, B*1.40, L*0.44, L*0.09)
	}
}

func mbatBuildLongboat(b *mbatBuilder, cfg mbatNormalizedOpts) {
	L, B := cfg.length, cfg.beam
	H := mbatClamp(B*0.40, 0.40, 1.05)
	wall := mbatClamp(B*0.030, 0.025, 0.065)

	const nT = 20
	const nS = 8
	stations := make([]mbatStation, nT)

	for ti := 0; ti < nT; ti++ {
		t := float64(ti) / float64(nT-1)
		z := (t - 0.5) * L

		// Double-ended symmetric Viking clinker hull.
		halfW := B * 0.5 * math.Pow(math.Sin(t*math.Pi), 0.68)
		if halfW < 0.02 {
			halfW = 0.02
		}

		endFactor := math.Abs(2*t - 1)
		rocker := H * 0.30 * math.Pow(endFactor, 2.2)
		sheer := H * (0.95 + 0.65*math.Pow(endFactor, 2.5))

		outer := make([]mbatVec3, nS)
		inner := make([]mbatVec3, nS)
		for si := 0; si < nS; si++ {
			s := float64(si) / float64(nS-1)
			clinker := 0.0
			if si > 0 && si < nS-1 {
				clinker = 0.011 * B * (float64(si%2) - 0.5)
			}
			x := halfW*math.Pow(math.Sin(s*math.Pi*0.5), 0.78) + clinker
			if si == 0 {
				x = 0
			} else {
				x += b.Jitter(0.0025 * B)
			}
			y := mbatLerp(rocker, sheer, math.Pow(s, 1.3))
			outer[si] = mbatVec3{x, y, z}

			ix := math.Max(0, x-wall*(0.45+0.55*s))
			if si == 0 {
				ix = 0
			}
			iy := y + wall*(1.0-s)*0.95
			inner[si] = mbatVec3{ix, iy, z}
		}
		stations[ti] = mbatStation{t: t, z: z, outer: outer, inner: inner}
	}

	mbatLoftHull(&b.hull, stations, false, false)
	mbatAddGunwaleRails(&b.trim, stations, wall*0.78)
	mbatAddInteriorRibs(&b.trim, stations, []int{2, 4, 6, 8, 10, 12, 14, 16, 17}, wall*0.50)

	// Heavy keel spine.
	keelPts := make([]mbatVec3, nT)
	keelR := make([]float64, nT)
	for i, st := range stations {
		keelPts[i] = st.outer[0].Add(mbatVec3{0, -wall * 0.55, 0})
		keelR[i] = wall * 0.78
	}
	b.trim.AddTube(keelPts, keelR, 6, true, true)

	// Dramatic sweeping dragon-prow at bow (+Z) and curled sternpost at stern (-Z).
	bowBase := stations[nT-1].outer[nS-1]
	prowPts := []mbatVec3{
		{0, stations[nT-1].outer[0].y, L * 0.49},
		{0, bowBase.y * 0.95, L * 0.53},
		{0, bowBase.y * 1.40, L * 0.56},
		{0, bowBase.y * 1.82, L * 0.54},
		{0, bowBase.y * 2.02, L * 0.50},
	}
	prowR := []float64{wall * 1.15, wall * 1.05, wall * 0.95, wall * 0.85, wall * 0.72}
	b.trim.AddTube(prowPts, prowR, 8, true, true)
	// Carved dragon head snout + crest at prow tip.
	headTip := prowPts[len(prowPts)-1]
	b.trim.AddBox(headTip.Add(mbatVec3{0, 0.02 * H, L * 0.035}), mbatVec3{wall * 1.6, wall * 1.5, L * 0.075}, -0.15, 0, 0)
	b.trim.AddBox(headTip.Add(mbatVec3{0, wall * 1.3, -L * 0.015}), mbatVec3{wall * 0.7, wall * 1.6, L * 0.04}, 0.35, 0, 0)

	sternBase := stations[0].outer[nS-1]
	sternPts := []mbatVec3{
		{0, stations[0].outer[0].y, -L * 0.49},
		{0, sternBase.y * 0.95, -L * 0.53},
		{0, sternBase.y * 1.35, -L * 0.55},
		{0, sternBase.y * 1.68, -L * 0.51},
		{0, sternBase.y * 1.62, -L * 0.47},
	}
	sternR := []float64{wall * 1.1, wall * 0.98, wall * 0.86, wall * 0.74, wall * 0.58}
	b.trim.AddTube(sternPts, sternR, 8, true, true)

	// Rowing benches (4 thwarts).
	for _, idx := range []int{4, 8, 11, 15} {
		st := stations[idx]
		top := st.inner[nS-1]
		b.trim.AddBox(mbatVec3{0, top.y - H*0.28, st.z}, mbatVec3{top.x * 1.92, wall * 0.85, L * 0.065}, 0, 0, 0)
	}

	// Side shield-rack trim: 4 round shields per side mounted along outer gunwales.
	shieldR := mbatClamp(H*0.36, 0.14, 0.34)
	shieldThick := wall * 0.55
	for _, idx := range []int{5, 8, 11, 14} {
		st := stations[idx]
		top := st.outer[nS-1]
		for _, side := range []float64{-1, 1} {
			cx := side * (top.x + shieldThick*0.7)
			cy := top.y - shieldR*0.18
			pIn := mbatVec3{cx - side*shieldThick*0.5, cy, st.z}
			pOut := mbatVec3{cx + side*shieldThick*0.5, cy, st.z}
			b.trim.AddCylinder(pIn, pOut, shieldR, shieldR, 12, true, true)
			// Central iron/wood shield boss.
			b.hull.AddCylinder(pOut, pOut.Add(mbatVec3{side * shieldThick * 0.8, 0, 0}), shieldR*0.26, shieldR*0.12, 8, false, true)
		}
	}

	if cfg.oars {
		oarY := stations[9].inner[nS-1].y - H*0.20
		for _, side := range []float64{-1, 1} {
			p0 := mbatVec3{side * B * 0.10, oarY + wall*0.6, -L * 0.32}
			p1 := mbatVec3{side * B * 0.22, oarY + wall*0.9, +L * 0.32}
			mbatAddOar(&b.trim, p0, p1, wall*0.44, B*0.10, L*0.19)
		}
	}

	if cfg.sail {
		mastBase := mbatVec3{0, H * 0.14, L * 0.02}
		mbatAddSailRig(b, mastBase, L*0.88, B*1.45, L*0.56, L*0.13)
	}
}

func mbatBuildRaft(b *mbatBuilder, cfg mbatNormalizedOpts) {
	L, B := cfg.length, cfg.beam
	logCount := int(math.Round(B / 0.22))
	if logCount < 5 {
		logCount = 5
	}
	if logCount > 11 {
		logCount = 11
	}

	logSpacing := B / float64(logCount)
	baseLogR := logSpacing * 0.49
	startX := -B*0.5 + logSpacing*0.5

	// Parallel buoyant timber logs along Z.
	for i := 0; i < logCount; i++ {
		u := float64(i) / float64(logCount-1)
		// Slight bow taper on outer logs for a classic survival raft silhouette.
		edgeFactor := math.Abs(2*u - 1)
		logLen := L * (1.0 - 0.10*edgeFactor*edgeFactor + b.Jitter(0.03))
		r0 := baseLogR * (0.94 + b.Jitter(0.06))
		r1 := baseLogR * (0.90 + b.Jitter(0.06))
		x := startX + float64(i)*logSpacing + b.Jitter(baseLogR*0.04)
		y := baseLogR + b.Jitter(baseLogR*0.04)
		zOff := b.Jitter(L * 0.02)
		b.hull.AddCylinder(
			mbatVec3{x, y, -logLen*0.5 + zOff},
			mbatVec3{x, y, +logLen*0.5 + zOff},
			r0, r1, 10, true, true,
		)
	}

	// Three transverse crossbeams resting across the top of the logs.
	beamR := baseLogR * 0.46
	beamY := baseLogR*2.0 + beamR*0.72
	crossZs := []float64{-L * 0.34, 0, L * 0.34}
	for _, cz := range crossZs {
		b.trim.AddCylinder(
			mbatVec3{-B * 0.50, beamY, cz},
			mbatVec3{+B * 0.50, beamY, cz},
			beamR, beamR, 8, true, true,
		)

		// Rope lashings at every log-crossbeam junction.
		ropeR := beamR * 0.28
		for i := 0; i < logCount; i++ {
			lx := startX + float64(i)*logSpacing
			b.sail.AddBox(mbatVec3{lx, beamY, cz}, mbatVec3{baseLogR * 0.65, beamR * 2.3, beamR * 2.3}, 0, 0, 0)
			_ = ropeR
		}
	}

	// Perimeter binding ropes along both sides.
	sideRopeR := mbatClamp(beamR*0.24, 0.012, 0.03)
	for _, side := range []float64{-1, 1} {
		rx := side * (B*0.5 - baseLogR*0.35)
		b.sail.AddCylinder(mbatVec3{rx, beamY, -L * 0.38}, mbatVec3{rx, beamY, L * 0.38}, sideRopeR, sideRopeR, 6, true, true)
	}

	if cfg.oars {
		oarY := beamY + beamR*1.4
		for _, side := range []float64{-1, 1} {
			p0 := mbatVec3{side * B * 0.16, oarY, -L * 0.30}
			p1 := mbatVec3{side * B * 0.22, oarY, +L * 0.34}
			mbatAddOar(&b.trim, p0, p1, beamR*0.36, B*0.11, L*0.18)
		}
	}

	if cfg.sail {
		mastBase := mbatVec3{0, beamY, L * 0.04}
		mbatAddSailRig(b, mastBase, L*0.78, B*1.15, L*0.48, L*0.10)
	}
}

func mbatBuildSkiff(b *mbatBuilder, cfg mbatNormalizedOpts) {
	L, B := cfg.length, cfg.beam
	H := mbatClamp(B*0.40, 0.36, 0.85)
	wall := mbatClamp(B*0.032, 0.025, 0.06)

	const nT = 16
	const nS = 5 // hard-chine flat bottom (0..1), straight flared side (1..4)
	stations := make([]mbatStation, nT)

	for ti := 0; ti < nT; ti++ {
		t := float64(ti) / float64(nT-1)
		z := (t - 0.5) * L

		// Wide flat transom stern (t=0), flared sides, tapered pointed bow (t=1).
		var topHalfW float64
		if t < 0.60 {
			u := t / 0.60
			topHalfW = B * 0.5 * (0.78 + 0.22*math.Sin(u*math.Pi*0.5))
		} else {
			u := (t - 0.60) / 0.40
			topHalfW = B * 0.5 * math.Cos(u*math.Pi*0.5)
			if topHalfW < 0.02 {
				topHalfW = 0.02
			}
		}
		chineHalfW := topHalfW * 0.72
		if t > 0.88 {
			chineHalfW *= (1.0 - t) / 0.12
		}

		rocker := H * 0.10 * math.Pow(t, 2.4)
		sheer := H * (0.96 + 0.20*math.Pow(t, 2.0))

		outer := make([]mbatVec3, nS)
		inner := make([]mbatVec3, nS)
		for si := 0; si < nS; si++ {
			var x, y float64
			if si == 0 {
				x = 0
				y = rocker
			} else if si == 1 {
				x = chineHalfW
				y = rocker + H*0.03
			} else {
				u := float64(si-1) / float64(nS-2)
				x = mbatLerp(chineHalfW, topHalfW, u) + b.Jitter(0.002*B)
				y = mbatLerp(rocker+H*0.03, sheer, u)
			}
			outer[si] = mbatVec3{x, y, z}

			ix := math.Max(0, x-wall*(0.4+0.6*float64(si)/float64(nS-1)))
			if si == 0 {
				ix = 0
			}
			iy := y + wall*(1.0-float64(si)/float64(nS-1))*0.95
			inner[si] = mbatVec3{ix, iy, z}
		}
		stations[ti] = mbatStation{t: t, z: z, outer: outer, inner: inner}
	}

	mbatLoftHull(&b.hull, stations, true, false)
	mbatAddGunwaleRails(&b.trim, stations, wall*0.80)
	mbatAddInteriorRibs(&b.trim, stations, []int{2, 5, 8, 11}, wall*0.48)

	// Raised bow casting deck (t = 0.72 .. 0.96).
	for ti := 11; ti < nT-1; ti++ {
		st0 := stations[ti]
		st1 := stations[ti+1]
		top0 := st0.inner[nS-1]
		top1 := st1.inner[nS-1]
		y0 := top0.y - wall*1.2
		y1 := top1.y - wall*1.2
		p00 := mbatVec3{-top0.x, y0, st0.z}
		p10 := mbatVec3{+top0.x, y0, st0.z}
		p11 := mbatVec3{+top1.x, y1, st1.z}
		p01 := mbatVec3{-top1.x, y1, st1.z}
		// Top of casting deck faces +Y: (p00, p01, p11, p10)
		b.hull.AddQuad(p00, p01, p11, p10, [2]float64{0, st0.t}, [2]float64{0, st1.t}, [2]float64{1, st1.t}, [2]float64{1, st0.t})
	}
	// Bow deck front bulkhead face (-Z).
	deckSt := stations[11]
	deckTop := deckSt.inner[nS-1]
	b.trim.AddBox(mbatVec3{0, deckTop.y * 0.5, deckSt.z}, mbatVec3{deckTop.x * 1.9, deckTop.y - wall*1.4, wall * 0.8}, 0, 0, 0)

	// Amidships bench thwart.
	midSt := stations[7]
	midTop := midSt.inner[nS-1]
	b.trim.AddBox(mbatVec3{0, midTop.y - H*0.26, midSt.z}, mbatVec3{midTop.x * 1.92, wall * 0.9, L * 0.11}, 0, 0, 0)

	// Stern transom motor/rudder mount + rudder blade & tiller.
	sternSt := stations[0]
	sternTopY := sternSt.outer[nS-1].y
	sternZ := sternSt.z
	// Heavy transom mounting pad.
	b.trim.AddBox(mbatVec3{0, sternTopY - H*0.16, sternZ - wall*0.6}, mbatVec3{B * 0.24, H * 0.34, wall * 1.4}, 0, 0, 0)
	// Rudder post & submerged blade behind transom.
	postZ := sternZ - wall*1.9
	b.trim.AddCylinder(mbatVec3{0, H * 0.05, postZ}, mbatVec3{0, sternTopY + H*0.18, postZ}, wall*0.42, wall*0.42, 8, true, true)
	b.trim.AddBox(mbatVec3{0, H * 0.26, postZ - L*0.045}, mbatVec3{wall * 0.55, H * 0.44, L * 0.09}, 0, 0, 0)
	// Angled tiller handle extending forward into cockpit.
	b.trim.AddCylinder(
		mbatVec3{0, sternTopY + H*0.14, postZ},
		mbatVec3{0, sternTopY + H*0.22, sternZ + L*0.22},
		wall*0.36, wall*0.28, 8, true, true,
	)

	if cfg.oars {
		oarY := midTop.y - H*0.18
		for _, side := range []float64{-1, 1} {
			p0 := mbatVec3{side * B * 0.14, oarY + wall*0.6, -L * 0.36}
			p1 := mbatVec3{side * B * 0.26, oarY + wall*0.9, +L * 0.20}
			mbatAddOar(&b.trim, p0, p1, wall*0.42, B*0.11, L*0.18)
		}
	}

	if cfg.sail {
		mastBase := mbatVec3{0, H * 0.14, L * 0.08}
		mbatAddSailRig(b, mastBase, L*0.78, B*1.30, L*0.48, L*0.10)
	}
}

// BuildMeshBoat generates a procedural wooden watercraft mesh and returns a scenemodel.Built ready for GLB export.
func BuildMeshBoat(opts MeshBoatOptions) (*scenemodel.Built, MeshBoatReport, error) {
	cfg, err := mbatNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBoatReport{}, err
	}

	b := &mbatBuilder{
		rng: rand.New(rand.NewSource(cfg.seed)),
	}

	switch cfg.style {
	case "rowboat":
		mbatBuildRowboat(b, cfg)
	case "canoe":
		mbatBuildCanoe(b, cfg)
	case "longboat":
		mbatBuildLongboat(b, cfg)
	case "raft":
		mbatBuildRaft(b, cfg)
	case "skiff":
		mbatBuildSkiff(b, cfg)
	}

	type mbatSlot struct {
		name        string
		sub         *mbatSubmesh
		color       [3]float32
		roughness   float32
		metallic    float32
		doubleSided bool
	}
	slots := []mbatSlot{
		{name: "boat_hull", sub: &b.hull, color: cfg.hullColor, roughness: 0.78, metallic: 0.0, doubleSided: false},
		{name: "boat_trim", sub: &b.trim, color: cfg.trimColor, roughness: 0.72, metallic: 0.05, doubleSided: false},
		{name: "boat_sail", sub: &b.sail, color: cfg.sailColor, roughness: 0.88, metallic: 0.0, doubleSided: true},
	}

	// Ground the entire boat so its lowest vertex sits at Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, MeshBoatReport{}, fmt.Errorf("gen mesh boat: style %q produced no geometry", cfg.style)
	}

	shiftY := float32(-minY)
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var (
		parts      []scenemodel.Part
		usedMats   []string
		matNames   = map[uint32]string{}
		totalVerts int
		totalTris  int
		nextID     uint32 = 1
	)

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		for i := range sl.sub.positions {
			sl.sub.positions[i].Y += shiftY
			p := sl.sub.positions[i]
			boundsMin[0] = math.Min(boundsMin[0], float64(p.X))
			boundsMin[1] = math.Min(boundsMin[1], float64(p.Y))
			boundsMin[2] = math.Min(boundsMin[2], float64(p.Z))
			boundsMax[0] = math.Max(boundsMax[0], float64(p.X))
			boundsMax[1] = math.Max(boundsMax[1], float64(p.Y))
			boundsMax[2] = math.Max(boundsMax[2], float64(p.Z))
		}

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.sub.positions,
			Normals:   sl.sub.normals,
			UVs:       sl.sub.uvs,
			Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
		})
		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   math3d.Vec4{X: sl.color[0], Y: sl.color[1], Z: sl.color[2], W: 1},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			Material:   mat,
			MaterialID: nextID,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_boat_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBoatReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	report := MeshBoatReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Beam:      cfg.beam,
		Oars:      cfg.oars,
		Sail:      cfg.sail,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		MinY:      boundsMin[1],
		MaxY:      boundsMax[1],
		BoundsMin: boundsMin,
		BoundsMax: boundsMax,
	}
	return built, report, nil
}

// WriteMeshBoatGLB generates a procedural watercraft and writes it as a binary glTF (.glb) file.
func WriteMeshBoatGLB(outPath string, opts MeshBoatOptions) (MeshBoatReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshBoatReport{}, fmt.Errorf("gen mesh boat: output path is empty")
	}
	built, report, err := BuildMeshBoat(opts)
	if err != nil {
		return MeshBoatReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBoatReport{}, fmt.Errorf("gen mesh boat: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBoatReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshBoatReport{}, err
	}
	report.Output = outPath
	return report, nil
}
