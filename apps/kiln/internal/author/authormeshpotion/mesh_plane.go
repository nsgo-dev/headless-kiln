package authormeshpotion

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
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
	mplnDefaultStyle = "biplane"
	mplnNormalEps    = 1e-12
)

// MeshPlaneStyles lists the supported procedural aircraft styles.
var MeshPlaneStyles = []string{"biplane", "fighter", "jet", "seaplane", "airliner"}

// MeshPlaneOptions configures BuildMeshPlane and WriteMeshPlaneGLB.
type MeshPlaneOptions struct {
	// Style selects the aircraft archetype: biplane, fighter, jet, seaplane, or airliner.
	Style string
	// Wingspan is the wing tip-to-tip span along X in metres (0 uses the style default).
	Wingspan float64
	// Lit illuminates wingtip navigation lights and jet afterburner exhaust rings (default true).
	Lit bool
	// HullColor is an optional sRGB #RRGGBB override for the fuselage and wing paint.
	HullColor string
	// TrimColor is an optional sRGB #RRGGBB override for stripes, struts, and trim accents.
	TrimColor string
	// GlassColor is an optional sRGB #RRGGBB override for the cockpit canopy and windows.
	GlassColor string
}

// DefaultMeshPlaneOptions returns the default procedural aircraft options.
func DefaultMeshPlaneOptions() MeshPlaneOptions {
	return MeshPlaneOptions{
		Style:    mplnDefaultStyle,
		Wingspan: 0,
		Lit:      true,
	}
}

// MeshPlaneDefaultWingspan returns the realistic default wingspan in metres for a style.
func MeshPlaneDefaultWingspan(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "biplane", "fighter":
		return 9.5
	case "jet", "seaplane":
		return 12.5
	case "airliner":
		return 24.0
	default:
		return 9.5
	}
}

// MeshPlaneReport summarizes a BuildMeshPlane or WriteMeshPlaneGLB run.
type MeshPlaneReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Wingspan   float64    `json:"wingspan"`
	Lit        bool       `json:"lit"`
	HullColor  string     `json:"hullColor"`
	TrimColor  string     `json:"trimColor"`
	GlassColor string     `json:"glassColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mplnNormalizedOpts struct {
	style      string
	wingspan   float64
	lit        bool
	hullHex    string
	trimHex    string
	glassHex   string
	hullColor  [3]float32
	trimColor  [3]float32
	glassColor [3]float32
}

func mplnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mplnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mplnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mplnStyleDefaultColors(style string) (hull, trim, glass string) {
	switch style {
	case "biplane":
		return "#B82924", "#E6D5A9", "#2B465E"
	case "fighter":
		return "#5B6B58", "#D9A426", "#3B6E8C"
	case "jet":
		return "#6C7A89", "#3A434D", "#D49B35"
	case "seaplane":
		return "#D94B2B", "#F2EFE6", "#3C6C8A"
	case "airliner":
		return "#F0F2F5", "#1D5696", "#243B53"
	default:
		return "#B82924", "#E6D5A9", "#2B465E"
	}
}

func mplnParseColor(s, fallback, field string) (string, [3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	normHex := "#" + strings.ToUpper(hexStr)
	return normHex, [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mplnNormalizeOptions(opts MeshPlaneOptions) (mplnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mplnDefaultStyle
	}
	valid := false
	for _, s := range MeshPlaneStyles {
		if style == s {
			valid = true
			break
		}
	}
	if !valid {
		return mplnNormalizedOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshPlaneStyles, ", "), opts.Style)
	}

	if !mplnIsFinite(opts.Wingspan) || opts.Wingspan < 0 {
		return mplnNormalizedOpts{}, fmt.Errorf("gen mesh plane: wingspan must be finite and >= 0, got %v", opts.Wingspan)
	}
	span := opts.Wingspan
	if span == 0 {
		span = MeshPlaneDefaultWingspan(style)
	}

	defHull, defTrim, defGlass := mplnStyleDefaultColors(style)
	hullHex, hullCol, err := mplnParseColor(opts.HullColor, defHull, "hull-color")
	if err != nil {
		return mplnNormalizedOpts{}, err
	}
	trimHex, trimCol, err := mplnParseColor(opts.TrimColor, defTrim, "trim-color")
	if err != nil {
		return mplnNormalizedOpts{}, err
	}
	glassHex, glassCol, err := mplnParseColor(opts.GlassColor, defGlass, "glass-color")
	if err != nil {
		return mplnNormalizedOpts{}, err
	}

	return mplnNormalizedOpts{
		style:      style,
		wingspan:   span,
		lit:        opts.Lit,
		hullHex:    hullHex,
		trimHex:    trimHex,
		glassHex:   glassHex,
		hullColor:  hullCol,
		trimColor:  trimCol,
		glassColor: glassCol,
	}, nil
}

type mplnVec3 struct {
	x, y, z float64
}

func (a mplnVec3) Add(b mplnVec3) mplnVec3 { return mplnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mplnVec3) Sub(b mplnVec3) mplnVec3 { return mplnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mplnVec3) Mul(s float64) mplnVec3 { return mplnVec3{a.x * s, a.y * s, a.z * s} }

func (a mplnVec3) Dot(b mplnVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mplnVec3) Cross(b mplnVec3) mplnVec3 {
	return mplnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mplnVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mplnVec3) Norm() mplnVec3 {
	l := a.Len()
	if l < mplnNormalEps {
		return mplnVec3{0, 1, 0}
	}
	return mplnVec3{a.x / l, a.y / l, a.z / l}
}

func (a mplnVec3) ToMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

func mplnRotateEuler(v mplnVec3, rx, ry, rz float64) mplnVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mplnVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mplnVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mplnVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mplnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mplnSubmesh) AddVert(p, n mplnVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.Norm()
	m.positions = append(m.positions, p.ToMath3d())
	m.normals = append(m.normals, nn.ToMath3d())
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mplnSubmesh) AddTri(p0, p1, p2 mplnVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() < mplnNormalEps {
		return
	}
	nn := n.Norm()
	i0 := m.AddVert(p0, nn, uv0[0], uv0[1])
	i1 := m.AddVert(p1, nn, uv1[0], uv1[1])
	i2 := m.AddVert(p2, nn, uv2[0], uv2[1])
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mplnSubmesh) AddQuad(p0, p1, p2, p3 mplnVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() < mplnNormalEps {
		n = p2.Sub(p0).Cross(p3.Sub(p0))
	}
	if n.Len() < mplnNormalEps {
		return
	}
	nn := n.Norm()
	i0 := m.AddVert(p0, nn, uv0[0], uv0[1])
	i1 := m.AddVert(p1, nn, uv1[0], uv1[1])
	i2 := m.AddVert(p2, nn, uv2[0], uv2[1])
	i3 := m.AddVert(p3, nn, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mplnSubmesh) AddQuadSmooth(p0, p1, p2, p3, n0, n1, n2, n3 mplnVec3, uv0, uv1, uv2, uv3 [2]float64) {
	if p1.Sub(p0).Cross(p2.Sub(p0)).Len() < mplnNormalEps && p2.Sub(p0).Cross(p3.Sub(p0)).Len() < mplnNormalEps {
		return
	}
	i0 := m.AddVert(p0, n0, uv0[0], uv0[1])
	i1 := m.AddVert(p1, n1, uv1[0], uv1[1])
	i2 := m.AddVert(p2, n2, uv2[0], uv2[1])
	i3 := m.AddVert(p3, n3, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an oriented rectangular box with outward normals and clean UVs.
func (m *mplnSubmesh) AddBox(center, size mplnVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	corners := [8]mplnVec3{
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
		corners[i] = mplnRotateEuler(corners[i], rx, ry, rz).Add(center)
	}
	uv := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	// Outward CCW faces
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		m.AddQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], uv[0], uv[1], uv[2], uv[3])
	}
}

// mplnStation describes one cross-section ring of a lofted fuselage or pontoon along Z.
type mplnStation struct {
	z       float64
	yCenter float64
	rx      float64
	ry      float64
	// squareness blends ellipse (0) toward rounded box (1) for boxy utility fuselages.
	squareness float64
}

func mplnStationPoint(st mplnStation, theta float64) mplnVec3 {
	c := math.Cos(theta)
	s := math.Sin(theta)
	if st.squareness > 0 {
		// Superellipse shaping: p = 2 / (1 + 2*squareness)
		exp := 1.0 - 0.55*mplnClamp(st.squareness, 0, 1)
		c = math.Copysign(math.Pow(math.Abs(c), exp), c)
		s = math.Copysign(math.Pow(math.Abs(s), exp), s)
	}
	return mplnVec3{
		x: st.rx * c,
		y: st.yCenter + st.ry*s,
		z: st.z,
	}
}

// addLoft lofts a smooth closed body along stations ordered from tail (-Z) to nose (+Z).
func (m *mplnSubmesh) AddLoft(stations []mplnStation, radialSegs int, xOffset float64) {
	if len(stations) < 2 || radialSegs < 6 {
		return
	}
	rings := make([][]mplnVec3, len(stations))
	for si, st := range stations {
		ring := make([]mplnVec3, radialSegs)
		for ri := 0; ri < radialSegs; ri++ {
			// Sweep angle so outward normal faces out as Z increases from tail to nose.
			theta := 2.0 * math.Pi * float64(ri) / float64(radialSegs)
			p := mplnStationPoint(st, theta)
			p.x += xOffset
			ring[ri] = p
		}
		rings[si] = ring
	}

	// Compute smooth per-vertex outward normals from ring and longitudinal tangents.
	normals := make([][]mplnVec3, len(stations))
	for si := range stations {
		nRing := make([]mplnVec3, radialSegs)
		prevS := max(0, si-1)
		nextS := min(len(stations)-1, si+1)
		for ri := 0; ri < radialSegs; ri++ {
			prevR := (ri - 1 + radialSegs) % radialSegs
			nextR := (ri + 1) % radialSegs
			tTheta := rings[si][nextR].Sub(rings[si][prevR])
			tZ := rings[nextS][ri].Sub(rings[prevS][ri])
			// In right-handed coords: theta increases CCW in XY plane (from +X toward +Y),
			// tZ goes along +Z. tTheta x tZ points radially outward!
			n := tTheta.Cross(tZ)
			if n.Len() < mplnNormalEps {
				// Degenerate tip ring: point along Z axis
				if si == 0 {
					n = mplnVec3{0, 0, -1}
				} else if si == len(stations)-1 {
					n = mplnVec3{0, 0, 1}
				} else {
					n = mplnVec3{math.Cos(2 * math.Pi * float64(ri) / float64(radialSegs)), math.Sin(2 * math.Pi * float64(ri) / float64(radialSegs)), 0}
				}
			}
			nRing[ri] = n.Norm()
		}
		normals[si] = nRing
	}

	zMin := stations[0].z
	zSpan := stations[len(stations)-1].z - zMin
	if math.Abs(zSpan) < mplnNormalEps {
		zSpan = 1
	}

	for si := 0; si < len(stations)-1; si++ {
		v0 := (stations[si].z - zMin) / zSpan
		v1 := (stations[si+1].z - zMin) / zSpan
		for ri := 0; ri < radialSegs; ri++ {
			rn := (ri + 1) % radialSegs
			u0 := float64(ri) / float64(radialSegs)
			u1 := float64(ri+1) / float64(radialSegs)
			// Outward winding: p00 -> p01 -> p11 -> p10 gives (p01-p00)x(p11-p00) = tTheta x tZ (outward).
			m.AddQuadSmooth(
				rings[si][ri], rings[si][rn], rings[si+1][rn], rings[si+1][ri],
				normals[si][ri], normals[si][rn], normals[si+1][rn], normals[si+1][ri],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}

	// Cap tail (-Z) if open
	st0 := stations[0]
	if st0.rx > 1e-4 || st0.ry > 1e-4 {
		center := mplnVec3{xOffset, st0.yCenter, st0.z}
		for ri := 0; ri < radialSegs; ri++ {
			rn := (ri + 1) % radialSegs
			m.AddTri(center, rings[0][rn], rings[0][ri], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	// Cap nose (+Z) if open
	stN := stations[len(stations)-1]
	if stN.rx > 1e-4 || stN.ry > 1e-4 {
		center := mplnVec3{xOffset, stN.yCenter, stN.z}
		last := len(stations) - 1
		for ri := 0; ri < radialSegs; ri++ {
			rn := (ri + 1) % radialSegs
			m.AddTri(center, rings[last][ri], rings[last][rn], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// addTube adds a tapered circular cylinder/strut between p0 and p1 with optional endcaps.
func (m *mplnSubmesh) AddTube(p0, p1 mplnVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.Sub(p0)
	length := axis.Len()
	if length < mplnNormalEps || segs < 4 {
		return
	}
	dir := axis.Mul(1.0 / length)
	ref := mplnVec3{0, 1, 0}
	if math.Abs(dir.Dot(ref)) > 0.92 {
		ref = mplnVec3{1, 0, 0}
	}
	uAxis := ref.Cross(dir).Norm()
	vAxis := dir.Cross(uAxis).Norm()

	ring0 := make([]mplnVec3, segs)
	ring1 := make([]mplnVec3, segs)
	nrms := make([]mplnVec3, segs)
	for i := 0; i < segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		radial := uAxis.Mul(math.Cos(a)).Add(vAxis.Mul(math.Sin(a)))
		ring0[i] = p0.Add(radial.Mul(r0))
		ring1[i] = p1.Add(radial.Mul(r1))
		nrms[i] = radial.Norm()
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// (ring0[j]-ring0[i]) x (ring1[j]-ring0[i]) points outward along radial.
		m.AddQuadSmooth(
			ring0[i], ring0[j], ring1[j], ring1[i],
			nrms[i], nrms[j], nrms[j], nrms[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
		)
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// addTorus adds a torus ring centered at center with symmetry axis (e.g. X for wheels, Z for nozzles).
func (m *mplnSubmesh) AddTorus(center, axis mplnVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 || majSegs < 6 || minSegs < 4 {
		return
	}
	ax := axis.Norm()
	ref := mplnVec3{0, 1, 0}
	if math.Abs(ax.Dot(ref)) > 0.92 {
		ref = mplnVec3{1, 0, 0}
	}
	uAxis := ref.Cross(ax).Norm()
	vAxis := ax.Cross(uAxis).Norm()

	pts := make([][]mplnVec3, majSegs)
	nrms := make([][]mplnVec3, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		radDir := uAxis.Mul(math.Cos(theta)).Add(vAxis.Mul(math.Sin(theta)))
		ringCenter := center.Add(radDir.Mul(majorR))
		pts[i] = make([]mplnVec3, minSegs)
		nrms[i] = make([]mplnVec3, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			out := radDir.Mul(math.Cos(phi)).Add(ax.Mul(math.Sin(phi)))
			pts[i][j] = ringCenter.Add(out.Mul(minorR))
			nrms[i][j] = out.Norm()
		}
	}
	for i := 0; i < majSegs; i++ {
		in := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			jn := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			// Check outward orientation: dTheta x dPhi points outward along out.
			m.AddQuadSmooth(
				pts[i][j], pts[in][j], pts[in][jn], pts[i][jn],
				nrms[i][j], nrms[in][j], nrms[in][jn], nrms[i][jn],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// addSpheroid adds a full or partial ellipsoid (e.g. canopy dome, wingtip nav light lens).
// phiStart/phiEnd are in [-pi/2, +pi/2] where -pi/2 is -Y pole and +pi/2 is +Y pole.
func (m *mplnSubmesh) addSpheroid(center, radii mplnVec3, uSegs, vSegs int, phiStart, phiEnd float64) {
	if radii.x <= 0 || radii.y <= 0 || radii.z <= 0 || uSegs < 6 || vSegs < 3 {
		return
	}
	grid := make([][]mplnVec3, vSegs+1)
	nrms := make([][]mplnVec3, vSegs+1)
	for vi := 0; vi <= vSegs; vi++ {
		tv := float64(vi) / float64(vSegs)
		phi := mplnLerp(phiStart, phiEnd, tv)
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		grid[vi] = make([]mplnVec3, uSegs)
		nrms[vi] = make([]mplnVec3, uSegs)
		for ui := 0; ui < uSegs; ui++ {
			theta := 2.0 * math.Pi * float64(ui) / float64(uSegs)
			cx := cPhi * math.Cos(theta)
			cy := sPhi
			cz := cPhi * math.Sin(theta)
			grid[vi][ui] = mplnVec3{
				x: center.x + radii.x*cx,
				y: center.y + radii.y*cy,
				z: center.z + radii.z*cz,
			}
			nrms[vi][ui] = mplnVec3{cx / radii.x, cy / radii.y, cz / radii.z}.Norm()
		}
	}
	for vi := 0; vi < vSegs; vi++ {
		v0 := float64(vi) / float64(vSegs)
		v1 := float64(vi+1) / float64(vSegs)
		for ui := 0; ui < uSegs; ui++ {
			un := (ui + 1) % uSegs
			u0 := float64(ui) / float64(uSegs)
			u1 := float64(ui+1) / float64(uSegs)
			// As theta increases from +X toward +Z (CW from +Y), reverse u order for outward normals.
			m.AddQuadSmooth(
				grid[vi][un], grid[vi][ui], grid[vi+1][ui], grid[vi+1][un],
				nrms[vi][un], nrms[vi][ui], nrms[vi+1][ui], nrms[vi+1][un],
				[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1},
			)
		}
	}
}

// mplnAirfoilProfile generates a closed 2D NACA-4-style airfoil loop (c, y) with c in [0, 1]
// where c=0 is the leading edge (+Z) and c=1 is the trailing edge (-Z).
func mplnAirfoilProfile(thicknessRatio, camber float64, halfPts int) [][2]float64 {
	pts := make([][2]float64, 0, halfPts*2)
	// Upper surface: leading edge (0) -> trailing edge (1)
	for i := 0; i < halfPts; i++ {
		// Cosine spacing concentrates points near the leading edge for smooth curvature.
		beta := math.Pi * float64(i) / float64(halfPts)
		c := 0.5 * (1.0 - math.Cos(beta))
		yt := 5.0 * thicknessRatio * (0.2969*math.Sqrt(c) - 0.1260*c - 0.3516*c*c + 0.2843*c*c*c - 0.1015*c*c*c*c)
		yc := camber * 4.0 * c * (1.0 - c)
		pts = append(pts, [2]float64{c, yc + yt})
	}
	// Lower surface: trailing edge (1) -> leading edge (0)
	for i := 0; i < halfPts; i++ {
		beta := math.Pi * float64(i) / float64(halfPts)
		c := 0.5 * (1.0 + math.Cos(beta))
		yt := 5.0 * thicknessRatio * (0.2969*math.Sqrt(c) - 0.1260*c - 0.3516*c*c + 0.2843*c*c*c - 0.1015*c*c*c*c)
		yc := camber * 4.0 * c * (1.0 - c)
		pts = append(pts, [2]float64{c, yc - yt})
	}
	return pts
}

// mplnWingSpec defines a symmetric pair of left/right airfoil wings or horizontal stabilizers.
type mplnWingSpec struct {
	rootX          float64 // inner root X offset (>= 0)
	halfSpan       float64 // outer tip X coordinate (> rootX)
	rootY          float64 // Y at root
	rootLeadingZ   float64 // +Z leading edge at root
	rootChord      float64
	tipChord       float64
	sweepZ         float64 // backward sweep offset (-Z) from root leading edge to tip leading edge
	dihedralY      float64 // upward Y rise from root to tip
	thicknessRatio float64
	camber         float64
	spanSteps      int
}

// addSymmetricWing builds both +X (port) and -X (starboard) airfoil wings with closed tips.
func (m *mplnSubmesh) addSymmetricWing(sp mplnWingSpec) {
	if sp.halfSpan <= sp.rootX || sp.rootChord <= 0 || sp.tipChord <= 0 {
		return
	}
	steps := max(2, sp.spanSteps)
	prof := mplnAirfoilProfile(sp.thicknessRatio, sp.camber, 7)
	nProf := len(prof)

	for _, side := range []float64{+1.0, -1.0} {
		rings := make([][]mplnVec3, steps+1)
		for si := 0; si <= steps; si++ {
			t := float64(si) / float64(steps)
			x := side * mplnLerp(sp.rootX, sp.halfSpan, t)
			yBase := sp.rootY + sp.dihedralY*t
			leadZ := sp.rootLeadingZ - sp.sweepZ*t
			chord := mplnLerp(sp.rootChord, sp.tipChord, t)

			ring := make([]mplnVec3, nProf)
			for pi, pt := range prof {
				c, yOff := pt[0], pt[1]
				ring[pi] = mplnVec3{
					x: x,
					y: yBase + yOff*chord,
					z: leadZ - c*chord,
				}
			}
			rings[si] = ring
		}

		// Loft skin along span, ensuring outward winding on both +X and -X sides.
		for si := 0; si < steps; si++ {
			v0 := float64(si) / float64(steps)
			v1 := float64(si+1) / float64(steps)
			for pi := 0; pi < nProf; pi++ {
				pn := (pi + 1) % nProf
				u0 := float64(pi) / float64(nProf)
				u1 := float64(pi+1) / float64(nProf)
				p00 := rings[si][pi]
				p01 := rings[si][pn]
				p11 := rings[si+1][pn]
				p10 := rings[si+1][pi]
				if side > 0 {
					// On +X wing: prof goes +Z -> -Z on top (tProf ~ -Z), span goes +X.
					// (p01-p00) x (p10-p00) = (-Z) x (+X) = -Y (inward), so reverse order for +Y outward!
					m.AddQuad(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
				} else {
					m.AddQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
				}
			}
		}

		// Close wingtip cap
		tip := rings[steps]
		var tipCenter mplnVec3
		for _, p := range tip {
			tipCenter = tipCenter.Add(p)
		}
		tipCenter = tipCenter.Mul(1.0 / float64(len(tip)))
		for pi := 0; pi < nProf; pi++ {
			pn := (pi + 1) % nProf
			// Seen from +X, prof runs clockwise: from +Z on the left over the top to -Z.
			if side > 0 {
				m.AddTri(tipCenter, tip[pn], tip[pi], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
			} else {
				m.AddTri(tipCenter, tip[pi], tip[pn], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
			}
		}
	}
}

// mplnFinSpec defines a vertical (or canted twin) airfoil tail fin.
type mplnFinSpec struct {
	baseX          float64
	baseY          float64
	baseLeadingZ   float64
	height         float64
	rootChord      float64
	tipChord       float64
	sweepZ         float64
	cantX          float64 // lateral X displacement at tip (0 for vertical, ± for twin canted fins)
	thicknessRatio float64
}

// addTailFin builds a vertical or canted airfoil fin with a closed top cap.
func (m *mplnSubmesh) addTailFin(sp mplnFinSpec) {
	if sp.height <= 0 || sp.rootChord <= 0 || sp.tipChord <= 0 {
		return
	}
	const steps = 4
	prof := mplnAirfoilProfile(sp.thicknessRatio, 0, 6)
	nProf := len(prof)
	rings := make([][]mplnVec3, steps+1)
	for si := 0; si <= steps; si++ {
		t := float64(si) / float64(steps)
		xBase := sp.baseX + sp.cantX*t
		y := sp.baseY + sp.height*t
		leadZ := sp.baseLeadingZ - sp.sweepZ*t
		chord := mplnLerp(sp.rootChord, sp.tipChord, t)

		ring := make([]mplnVec3, nProf)
		for pi, pt := range prof {
			c, tOff := pt[0], pt[1]
			ring[pi] = mplnVec3{
				x: xBase + tOff*chord,
				y: y,
				z: leadZ - c*chord,
			}
		}
		rings[si] = ring
	}

	for si := 0; si < steps; si++ {
		v0 := float64(si) / float64(steps)
		v1 := float64(si+1) / float64(steps)
		for pi := 0; pi < nProf; pi++ {
			pn := (pi + 1) % nProf
			u0 := float64(pi) / float64(nProf)
			u1 := float64(pi+1) / float64(nProf)
			// prof goes +Z -> -Z on +X side (tProf ~ -Z), span goes +Y.
			// (-Z) x (+Y) = +X (outward!).
			m.AddQuad(
				rings[si][pi], rings[si][pn], rings[si+1][pn], rings[si+1][pi],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}

	// Cap top of fin
	top := rings[steps]
	var center mplnVec3
	for _, p := range top {
		center = center.Add(p)
	}
	center = center.Mul(1.0 / float64(len(top)))
	for pi := 0; pi < nProf; pi++ {
		pn := (pi + 1) % nProf
		m.AddTri(center, top[pi], top[pn], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

// mplnParts holds all PBR submesh buckets for one aircraft.
type mplnParts struct {
	hull        mplnSubmesh
	trim        mplnSubmesh
	glass       mplnSubmesh
	metal       mplnSubmesh
	navPort     mplnSubmesh
	navStbd     mplnSubmesh
	afterburner mplnSubmesh
}

// addPropeller adds a spinner cone and N blades centered at hubPos facing +Z.
func (p *mplnParts) AddPropeller(hubPos mplnVec3, spinnerR, spinnerLen, propRadius float64, blades int, woodenBlades bool) {
	// Spinner cone on trim
	p.trim.AddLoft([]mplnStation{
		{z: hubPos.z - spinnerLen*0.15, yCenter: hubPos.y, rx: spinnerR, ry: spinnerR},
		{z: hubPos.z + spinnerLen*0.35, yCenter: hubPos.y, rx: spinnerR * 0.78, ry: spinnerR * 0.78},
		{z: hubPos.z + spinnerLen*0.80, yCenter: hubPos.y, rx: spinnerR * 0.35, ry: spinnerR * 0.35},
		{z: hubPos.z + spinnerLen, yCenter: hubPos.y, rx: 0.005, ry: 0.005},
	}, 12, hubPos.x)

	// Metallic hub collar
	p.metal.AddTube(
		mplnVec3{hubPos.x, hubPos.y, hubPos.z - spinnerLen*0.25},
		mplnVec3{hubPos.x, hubPos.y, hubPos.z + spinnerLen*0.15},
		spinnerR*0.65, spinnerR*0.65, 10, true, true,
	)

	bladeTarget := &p.metal
	if woodenBlades {
		bladeTarget = &p.trim
	}
	bladeW := propRadius * 0.14
	bladeT := propRadius * 0.025
	for i := 0; i < blades; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(blades) + math.Pi/6.0
		dirX := math.Cos(ang)
		dirY := math.Sin(ang)
		// Place blade box radiating outward with a slight aerodynamic pitch twist
		midR := propRadius * 0.52
		c := mplnVec3{hubPos.x + dirX*midR, hubPos.y + dirY*midR, hubPos.z}
		bladeTarget.AddBox(c, mplnVec3{propRadius * 0.92, bladeW, bladeT}, 0.24, 0, ang)
	}
}

// addNavLights places port (+X, red) and starboard (-X, green) wingtip navigation light lenses.
func (p *mplnParts) addNavLights(xPos, yPos, zPos, radius float64) {
	p.navPort.addSpheroid(mplnVec3{+xPos, yPos, zPos}, mplnVec3{radius, radius * 0.8, radius * 1.4}, 10, 6, -math.Pi/2, math.Pi/2)
	p.navStbd.addSpheroid(mplnVec3{-xPos, yPos, zPos}, mplnVec3{radius, radius * 0.8, radius * 1.4}, 10, 6, -math.Pi/2, math.Pi/2)
}

func mplnBuildBiplane(p *mplnParts, span float64) {
	s := span / 9.5 // canonical scale factor (default 9.5m)
	halfSpan := span * 0.5
	fusLen := 7.2 * s

	// Lofted WWI biplane fuselage (-Z tail to +Z nose)
	p.hull.AddLoft([]mplnStation{
		{z: -fusLen * 0.54, yCenter: 0.05 * s, rx: 0.06 * s, ry: 0.14 * s, squareness: 0.5},
		{z: -fusLen * 0.34, yCenter: 0.02 * s, rx: 0.22 * s, ry: 0.28 * s, squareness: 0.55},
		{z: -fusLen * 0.06, yCenter: 0.00 * s, rx: 0.42 * s, ry: 0.48 * s, squareness: 0.6},
		{z: +fusLen * 0.20, yCenter: 0.00 * s, rx: 0.48 * s, ry: 0.52 * s, squareness: 0.5},
		{z: +fusLen * 0.40, yCenter: 0.00 * s, rx: 0.46 * s, ry: 0.48 * s, squareness: 0.2},
		{z: +fusLen * 0.46, yCenter: 0.00 * s, rx: 0.38 * s, ry: 0.40 * s, squareness: 0.05},
	}, 16, 0)

	// Metallic rotary engine cowling face at nose
	p.metal.AddTube(
		mplnVec3{0, 0, fusLen * 0.43},
		mplnVec3{0, 0, fusLen * 0.48},
		0.41*s, 0.34*s, 14, false, true,
	)

	// Open cockpit rim & angled windscreen
	p.trim.AddTorus(mplnVec3{0, 0.48 * s, -0.35 * s}, mplnVec3{0, 1, 0}, 0.28*s, 0.05*s, 14, 6)
	p.glass.AddBox(mplnVec3{0, 0.62 * s, -0.05 * s}, mplnVec3{0.42 * s, 0.24 * s, 0.04 * s}, -0.45, 0, 0)

	// Upper wing (full wingspan)
	upperY := 1.15 * s
	upperZ := 1.15 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0,
		halfSpan:       halfSpan,
		rootY:          upperY,
		rootLeadingZ:   upperZ,
		rootChord:      1.55 * s,
		tipChord:       1.45 * s,
		sweepZ:         0.10 * s,
		dihedralY:      0.14 * s,
		thicknessRatio: 0.11,
		camber:         0.035,
		spanSteps:      6,
	})

	// Lower wing (88% wingspan)
	lowerY := -0.36 * s
	lowerZ := 0.92 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.35 * s,
		halfSpan:       halfSpan * 0.88,
		rootY:          lowerY,
		rootLeadingZ:   lowerZ,
		rootChord:      1.40 * s,
		tipChord:       1.30 * s,
		sweepZ:         0.08 * s,
		dihedralY:      0.12 * s,
		thicknessRatio: 0.11,
		camber:         0.035,
		spanSteps:      5,
	})

	// Vertical interplane struts connecting upper & lower wings (2 bays per side)
	strutR := 0.038 * s
	for _, side := range []float64{+1, -1} {
		for _, frac := range []float64{0.45, 0.78} {
			x := side * halfSpan * frac
			yLo := lowerY + 0.12*s*frac
			yHi := upperY + 0.14*s*frac
			for _, zOff := range []float64{-0.25 * s, -0.95 * s} {
				p.trim.AddTube(
					mplnVec3{x, yLo, lowerZ + zOff},
					mplnVec3{x, yHi, upperZ + zOff},
					strutR, strutR, 6, true, true,
				)
			}
		}
		// Central cabane struts from upper fuselage to upper wing
		p.trim.AddTube(mplnVec3{side * 0.36 * s, 0.38 * s, 0.95 * s}, mplnVec3{side * 0.44 * s, upperY, 0.90 * s}, strutR, strutR, 6, true, true)
		p.trim.AddTube(mplnVec3{side * 0.36 * s, 0.38 * s, 0.25 * s}, mplnVec3{side * 0.44 * s, upperY, 0.20 * s}, strutR, strutR, 6, true, true)
	}

	// Tail empennage
	tailZ := -fusLen * 0.44
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.05 * s,
		halfSpan:       1.55 * s,
		rootY:          0.16 * s,
		rootLeadingZ:   tailZ + 0.55*s,
		rootChord:      0.95 * s,
		tipChord:       0.65 * s,
		sweepZ:         0.20 * s,
		dihedralY:      0,
		thicknessRatio: 0.08,
		camber:         0,
		spanSteps:      3,
	})
	p.trim.addTailFin(mplnFinSpec{
		baseX:          0,
		baseY:          0.14 * s,
		baseLeadingZ:   tailZ + 0.55*s,
		height:         1.15 * s,
		rootChord:      1.05 * s,
		tipChord:       0.55 * s,
		sweepZ:         0.38 * s,
		cantX:          0,
		thicknessRatio: 0.08,
	})

	// Fixed twin landing gear struts, axle & wheels
	wheelY := -1.25 * s
	wheelZ := 0.85 * s
	wheelX := 0.95 * s
	for _, side := range []float64{+1, -1} {
		p.trim.AddTube(mplnVec3{side * 0.38 * s, -0.35 * s, 1.35 * s}, mplnVec3{side * wheelX, wheelY, wheelZ}, 0.042*s, 0.042*s, 6, true, true)
		p.trim.AddTube(mplnVec3{side * 0.38 * s, -0.35 * s, 0.35 * s}, mplnVec3{side * wheelX, wheelY, wheelZ}, 0.042*s, 0.042*s, 6, true, true)
		// Tire torus + hub disc
		p.metal.AddTorus(mplnVec3{side * wheelX, wheelY, wheelZ}, mplnVec3{1, 0, 0}, 0.32*s, 0.09*s, 14, 8)
		p.trim.AddTube(mplnVec3{side * (wheelX - 0.06*s), wheelY, wheelZ}, mplnVec3{side * (wheelX + 0.06*s), wheelY, wheelZ}, 0.25*s, 0.25*s, 10, true, true)
	}
	// Axle bar
	p.metal.AddTube(mplnVec3{-wheelX, wheelY, wheelZ}, mplnVec3{+wheelX, wheelY, wheelZ}, 0.04*s, 0.04*s, 8, true, true)
	// Tail skid
	p.trim.AddTube(mplnVec3{0, -0.10 * s, -fusLen * 0.44}, mplnVec3{0, -0.45 * s, -fusLen * 0.50}, 0.03*s, 0.025*s, 6, true, true)

	// Nose 2-blade wooden propeller
	p.AddPropeller(mplnVec3{0, 0, fusLen * 0.49}, 0.16*s, 0.28*s, 1.15*s, 2, true)

	// Wingtip navigation lights on upper wing
	p.addNavLights(halfSpan-0.06*s, upperY+0.14*s, upperZ-0.35*s, 0.065*s)
}

func mplnBuildFighter(p *mplnParts, span float64) {
	s := span / 9.5
	halfSpan := span * 0.5
	fusLen := 8.2 * s

	// Sleek WWII prop fighter fuselage (Spitfire / Mustang)
	p.hull.AddLoft([]mplnStation{
		{z: -fusLen * 0.52, yCenter: 0.08 * s, rx: 0.06 * s, ry: 0.16 * s},
		{z: -fusLen * 0.32, yCenter: 0.05 * s, rx: 0.24 * s, ry: 0.34 * s},
		{z: -fusLen * 0.08, yCenter: 0.02 * s, rx: 0.44 * s, ry: 0.56 * s},
		{z: +fusLen * 0.16, yCenter: 0.00 * s, rx: 0.50 * s, ry: 0.58 * s},
		{z: +fusLen * 0.36, yCenter: 0.00 * s, rx: 0.42 * s, ry: 0.48 * s},
		{z: +fusLen * 0.48, yCenter: 0.00 * s, rx: 0.28 * s, ry: 0.30 * s},
	}, 18, 0)

	// Nose cowling trim band
	p.trim.AddLoft([]mplnStation{
		{z: +fusLen * 0.38, yCenter: 0.00 * s, rx: 0.415 * s, ry: 0.475 * s},
		{z: +fusLen * 0.475, yCenter: 0.00 * s, rx: 0.295 * s, ry: 0.315 * s},
	}, 18, 0)

	// Ventral chin radiator scoop
	p.trim.AddBox(mplnVec3{0, -0.52 * s, -0.15 * s}, mplnVec3{0.46 * s, 0.28 * s, 1.35 * s}, 0, 0, 0)

	// Bubble canopy (glass) + base frame (trim)
	p.glass.addSpheroid(mplnVec3{0, 0.46 * s, -0.15 * s}, mplnVec3{0.34 * s, 0.42 * s, 1.15 * s}, 16, 8, 0, math.Pi/2)
	p.trim.AddTorus(mplnVec3{0, 0.48 * s, -0.15 * s}, mplnVec3{0, 1, 0}, 0.35*s, 0.035*s, 14, 6)

	// Tapered low wings with slight dihedral
	wingY := -0.26 * s
	wingZ := 1.40 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.35 * s,
		halfSpan:       halfSpan,
		rootY:          wingY,
		rootLeadingZ:   wingZ,
		rootChord:      2.05 * s,
		tipChord:       0.92 * s,
		sweepZ:         0.38 * s,
		dihedralY:      0.32 * s,
		thicknessRatio: 0.11,
		camber:         0.025,
		spanSteps:      6,
	})

	// Empennage: tapered tailplanes + swept vertical tail fin
	tailZ := -fusLen * 0.42
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.08 * s,
		halfSpan:       1.65 * s,
		rootY:          0.18 * s,
		rootLeadingZ:   tailZ + 0.55*s,
		rootChord:      1.05 * s,
		tipChord:       0.52 * s,
		sweepZ:         0.32 * s,
		dihedralY:      0.04 * s,
		thicknessRatio: 0.08,
		camber:         0,
		spanSteps:      3,
	})
	p.hull.addTailFin(mplnFinSpec{
		baseX:          0,
		baseY:          0.18 * s,
		baseLeadingZ:   tailZ + 0.85*s,
		height:         1.45 * s,
		rootChord:      1.50 * s,
		tipChord:       0.60 * s,
		sweepZ:         0.68 * s,
		cantX:          0,
		thicknessRatio: 0.08,
	})

	// Side exhaust manifold stubs
	for _, side := range []float64{+1, -1} {
		for k := 0; k < 3; k++ {
			zPos := fusLen*0.24 + float64(k)*0.32*s
			p.metal.AddTube(
				mplnVec3{side * 0.40 * s, 0.08 * s, zPos},
				mplnVec3{side * 0.54 * s, 0.06 * s, zPos - 0.14*s},
				0.04*s, 0.035*s, 6, false, true,
			)
		}
	}

	// 3-blade nose spinner propeller
	p.AddPropeller(mplnVec3{0, 0, fusLen * 0.49}, 0.26*s, 0.52*s, 1.38*s, 3, false)

	// Wingtip navigation lights
	p.addNavLights(halfSpan-0.05*s, wingY+0.32*s, wingZ-0.38*s-0.28*s, 0.06*s)
}

func mplnBuildJet(p *mplnParts, span float64) {
	s := span / 12.5 // canonical 12.5m wingspan
	halfSpan := span * 0.5
	fusLen := 17.0 * s

	// Supersonic fuselage: wide blended twin-engine rear tapering to sleek cockpit
	p.hull.AddLoft([]mplnStation{
		{z: -fusLen * 0.46, yCenter: 0.00 * s, rx: 1.05 * s, ry: 0.55 * s, squareness: 0.35},
		{z: -fusLen * 0.20, yCenter: 0.04 * s, rx: 1.18 * s, ry: 0.64 * s, squareness: 0.35},
		{z: +fusLen * 0.08, yCenter: 0.06 * s, rx: 0.96 * s, ry: 0.68 * s, squareness: 0.25},
		{z: +fusLen * 0.28, yCenter: 0.02 * s, rx: 0.68 * s, ry: 0.58 * s, squareness: 0.1},
		{z: +fusLen * 0.40, yCenter: -0.02 * s, rx: 0.48 * s, ry: 0.44 * s, squareness: 0.0},
	}, 18, 0)

	// Pointed radar nosecone (trim)
	p.trim.AddLoft([]mplnStation{
		{z: +fusLen * 0.39, yCenter: -0.02 * s, rx: 0.49 * s, ry: 0.45 * s},
		{z: +fusLen * 0.47, yCenter: -0.04 * s, rx: 0.26 * s, ry: 0.24 * s},
		{z: +fusLen * 0.54, yCenter: -0.06 * s, rx: 0.01 * s, ry: 0.01 * s},
	}, 16, 0)

	// Elongated tinted bubble cockpit canopy
	p.glass.addSpheroid(mplnVec3{0, 0.56 * s, +fusLen * 0.22}, mplnVec3{0.44 * s, 0.44 * s, 2.05 * s}, 18, 8, -0.05, math.Pi/2)

	// Side air intakes (left & right boxes with dark intake lips)
	for _, side := range []float64{+1, -1} {
		p.hull.AddBox(mplnVec3{side * 1.15 * s, -0.04 * s, +fusLen * 0.02}, mplnVec3{0.72 * s, 0.78 * s, 4.8 * s}, 0, 0, 0)
		p.trim.AddBox(mplnVec3{side * 1.15 * s, -0.04 * s, +fusLen * 0.17}, mplnVec3{0.76 * s, 0.82 * s, 0.24 * s}, 0, side*0.12, 0)
		p.metal.AddBox(mplnVec3{side * 1.15 * s, -0.04 * s, +fusLen * 0.178}, mplnVec3{0.58 * s, 0.64 * s, 0.08 * s}, 0, side*0.12, 0)
	}

	// Swept supersonic delta/trapezoidal wings
	wingY := 0.02 * s
	wingZ := 2.45 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          1.20 * s,
		halfSpan:       halfSpan - 0.10*s,
		rootY:          wingY,
		rootLeadingZ:   wingZ,
		rootChord:      4.80 * s,
		tipChord:       1.40 * s,
		sweepZ:         3.35 * s,
		dihedralY:      -0.12 * s,
		thicknessRatio: 0.055,
		camber:         0.01,
		spanSteps:      6,
	})

	// Wingtip missile rails reaching exact halfSpan
	for _, side := range []float64{+1, -1} {
		p.trim.AddBox(mplnVec3{side * (halfSpan - 0.06*s), wingY - 0.12*s, wingZ - 3.35*s - 0.70*s}, mplnVec3{0.12 * s, 0.14 * s, 1.85 * s}, 0, 0, 0)
	}

	// Twin swept horizontal stabilators
	tailZ := -fusLen * 0.34
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.95 * s,
		halfSpan:       3.45 * s,
		rootY:          -0.02 * s,
		rootLeadingZ:   tailZ + 0.95*s,
		rootChord:      2.10 * s,
		tipChord:       0.75 * s,
		sweepZ:         1.35 * s,
		dihedralY:      -0.08 * s,
		thicknessRatio: 0.05,
		camber:         0,
		spanSteps:      4,
	})

	// Twin outward-canted vertical tail fins
	for _, side := range []float64{+1, -1} {
		p.trim.addTailFin(mplnFinSpec{
			baseX:          side * 0.85 * s,
			baseY:          0.42 * s,
			baseLeadingZ:   tailZ + 1.45*s,
			height:         2.35 * s,
			rootChord:      2.65 * s,
			tipChord:       0.85 * s,
			sweepZ:         1.65 * s,
			cantX:          side * 0.85 * s,
			thicknessRatio: 0.055,
		})
	}

	// Twin metallic exhaust nozzles + glowing afterburner rings at rear (-Z)
	nozzleZ := -fusLen * 0.46
	for _, side := range []float64{+1, -1} {
		nx := side * 0.56 * s
		p.metal.AddTube(
			mplnVec3{nx, -0.02 * s, nozzleZ + 0.15*s},
			mplnVec3{nx, -0.02 * s, nozzleZ - 0.85*s},
			0.44*s, 0.36*s, 14, false, false,
		)
		// Glowing afterburner exhaust ring & inner core
		p.afterburner.AddTorus(mplnVec3{nx, -0.02 * s, nozzleZ - 0.82*s}, mplnVec3{0, 0, 1}, 0.32*s, 0.085*s, 16, 8)
		p.afterburner.AddLoft([]mplnStation{
			{z: nozzleZ - 1.55*s, yCenter: -0.02 * s, rx: 0.04 * s, ry: 0.04 * s},
			{z: nozzleZ - 0.85*s, yCenter: -0.02 * s, rx: 0.28 * s, ry: 0.28 * s},
			{z: nozzleZ - 0.45*s, yCenter: -0.02 * s, rx: 0.26 * s, ry: 0.26 * s},
		}, 12, nx)
	}

	// Wingtip navigation lights
	p.addNavLights(halfSpan-0.06*s, wingY-0.12*s, wingZ-3.35*s+0.12*s, 0.07*s)
}

func mplnBuildSeaplane(p *mplnParts, span float64) {
	s := span / 12.5 // canonical 12.5m wingspan
	halfSpan := span * 0.5
	fusLen := 9.4 * s

	// Utility high-wing bush plane fuselage (rounded-boxy cabin)
	p.hull.AddLoft([]mplnStation{
		{z: -fusLen * 0.52, yCenter: 0.22 * s, rx: 0.09 * s, ry: 0.20 * s, squareness: 0.4},
		{z: -fusLen * 0.30, yCenter: 0.15 * s, rx: 0.34 * s, ry: 0.44 * s, squareness: 0.5},
		{z: -fusLen * 0.04, yCenter: 0.10 * s, rx: 0.68 * s, ry: 0.78 * s, squareness: 0.65},
		{z: +fusLen * 0.22, yCenter: 0.08 * s, rx: 0.70 * s, ry: 0.80 * s, squareness: 0.65},
		{z: +fusLen * 0.34, yCenter: -0.02 * s, rx: 0.62 * s, ry: 0.62 * s, squareness: 0.35},
		{z: +fusLen * 0.46, yCenter: -0.05 * s, rx: 0.52 * s, ry: 0.52 * s, squareness: 0.1},
	}, 16, 0)

	// Nose radial cowling trim ring
	p.trim.AddTube(
		mplnVec3{0, -0.05 * s, fusLen * 0.42},
		mplnVec3{0, -0.05 * s, fusLen * 0.48},
		0.53*s, 0.44*s, 14, false, true,
	)

	// Wraparound cockpit windshield & side cabin windows
	p.glass.AddBox(mplnVec3{0, 0.58 * s, +fusLen * 0.25}, mplnVec3{1.16 * s, 0.42 * s, 0.45 * s}, -0.35, 0, 0)
	for _, side := range []float64{+1, -1} {
		p.glass.AddBox(mplnVec3{side * 0.69 * s, 0.36 * s, +fusLen * 0.08}, mplnVec3{0.06 * s, 0.38 * s, 2.15 * s}, 0, 0, 0)
	}

	// High-mounted rectangular/lightly-tapered utility wing
	wingY := 0.90 * s
	wingZ := 1.75 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0,
		halfSpan:       halfSpan,
		rootY:          wingY,
		rootLeadingZ:   wingZ,
		rootChord:      1.75 * s,
		tipChord:       1.52 * s,
		sweepZ:         0.10 * s,
		dihedralY:      0.16 * s,
		thicknessRatio: 0.12,
		camber:         0.035,
		spanSteps:      6,
	})

	// Diagonal wing lift struts from lower fuselage to mid-wing
	for _, side := range []float64{+1, -1} {
		p.trim.AddTube(
			mplnVec3{side * 0.58 * s, -0.58 * s, 0.95 * s},
			mplnVec3{side * halfSpan * 0.46, wingY + 0.06*s, 1.05 * s},
			0.048*s, 0.048*s, 6, true, true,
		)
	}

	// Twin hydrodynamic pontoon floats mounted underneath via struts
	floatX := 1.45 * s
	floatY := -1.68 * s
	floatLen := 6.6 * s
	for _, side := range []float64{+1, -1} {
		fx := side * floatX
		p.trim.AddLoft([]mplnStation{
			{z: -floatLen * 0.42, yCenter: floatY + 0.04*s, rx: 0.06 * s, ry: 0.08 * s, squareness: 0.5},
			{z: -floatLen * 0.15, yCenter: floatY, rx: 0.28 * s, ry: 0.26 * s, squareness: 0.65},
			{z: +floatLen * 0.25, yCenter: floatY, rx: 0.36 * s, ry: 0.34 * s, squareness: 0.65},
			{z: +floatLen * 0.50, yCenter: floatY + 0.02*s, rx: 0.32 * s, ry: 0.30 * s, squareness: 0.5},
			{z: +floatLen * 0.64, yCenter: floatY + 0.10*s, rx: 0.04 * s, ry: 0.06 * s, squareness: 0.2},
		}, 12, fx)
		// Hull stripe along each pontoon
		p.hull.AddBox(mplnVec3{fx, floatY + 0.31*s, +0.65 * s}, mplnVec3{0.22 * s, 0.06 * s, floatLen * 0.62}, 0, 0, 0)
		// Vertical & diagonal float struts
		p.metal.AddTube(mplnVec3{side * 0.55 * s, -0.60 * s, 2.15 * s}, mplnVec3{fx, floatY + 0.25*s, 2.35 * s}, 0.048*s, 0.048*s, 6, true, true)
		p.metal.AddTube(mplnVec3{side * 0.55 * s, -0.60 * s, 0.10 * s}, mplnVec3{fx, floatY + 0.25*s, 0.10 * s}, 0.048*s, 0.048*s, 6, true, true)
		p.metal.AddTube(mplnVec3{side * 0.55 * s, -0.60 * s, 2.15 * s}, mplnVec3{-fx, floatY + 0.25*s, 2.35 * s}, 0.032*s, 0.032*s, 6, true, true)
	}
	// Spreader bars connecting the twin pontoons
	p.metal.AddTube(mplnVec3{-floatX, floatY + 0.24*s, 2.35 * s}, mplnVec3{+floatX, floatY + 0.24*s, 2.35 * s}, 0.045*s, 0.045*s, 6, true, true)
	p.metal.AddTube(mplnVec3{-floatX, floatY + 0.24*s, 0.10 * s}, mplnVec3{+floatX, floatY + 0.24*s, 0.10 * s}, 0.045*s, 0.045*s, 6, true, true)

	// Empennage
	tailZ := -fusLen * 0.44
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.08 * s,
		halfSpan:       2.05 * s,
		rootY:          0.26 * s,
		rootLeadingZ:   tailZ + 0.55*s,
		rootChord:      1.05 * s,
		tipChord:       0.78 * s,
		sweepZ:         0.16 * s,
		dihedralY:      0,
		thicknessRatio: 0.08,
		camber:         0,
		spanSteps:      3,
	})
	p.trim.addTailFin(mplnFinSpec{
		baseX:          0,
		baseY:          0.28 * s,
		baseLeadingZ:   tailZ + 0.85*s,
		height:         1.68 * s,
		rootChord:      1.45 * s,
		tipChord:       0.75 * s,
		sweepZ:         0.48 * s,
		cantX:          0,
		thicknessRatio: 0.08,
	})

	// Nose 2-blade metallic propeller
	p.AddPropeller(mplnVec3{0, -0.05 * s, fusLen * 0.49}, 0.22*s, 0.40*s, 1.48*s, 2, false)

	// Wingtip navigation lights
	p.addNavLights(halfSpan-0.06*s, wingY+0.16*s, wingZ-0.45*s, 0.075*s)
}

func mplnBuildAirliner(p *mplnParts, span float64) {
	s := span / 24.0 // canonical 24.0m wingspan
	halfSpan := span * 0.5
	fusLen := 26.0 * s
	fusR := 1.48 * s

	// Cylindrical pressurized commercial fuselage with upward-tapered tailcone & rounded nose
	p.hull.AddLoft([]mplnStation{
		{z: -fusLen * 0.50, yCenter: 0.42 * s, rx: 0.14 * s, ry: 0.16 * s},
		{z: -fusLen * 0.36, yCenter: 0.18 * s, rx: 0.92 * s, ry: 0.96 * s},
		{z: -fusLen * 0.22, yCenter: 0.00 * s, rx: fusR, ry: fusR * 1.04},
		{z: +fusLen * 0.28, yCenter: 0.00 * s, rx: fusR, ry: fusR * 1.04},
		{z: +fusLen * 0.39, yCenter: -0.10 * s, rx: fusR * 0.82, ry: fusR * 0.82},
		{z: +fusLen * 0.46, yCenter: -0.22 * s, rx: fusR * 0.46, ry: fusR * 0.44},
		{z: +fusLen * 0.50, yCenter: -0.28 * s, rx: 0.06 * s, ry: 0.06 * s},
	}, 22, 0)

	// Cockpit brow windshield (glass) & cabin window strips (glass)
	p.glass.addSpheroid(mplnVec3{0, 0.34 * s, +fusLen * 0.405}, mplnVec3{1.05 * s, 0.44 * s, 1.05 * s}, 16, 6, -0.1, math.Pi*0.42)
	for _, side := range []float64{+1, -1} {
		p.glass.AddBox(mplnVec3{side * (fusR - 0.01*s), 0.28 * s, +fusLen * 0.03}, mplnVec3{0.08 * s, 0.34 * s, fusLen * 0.56}, 0, 0, 0)
		// Airline cheatline trim stripe below windows
		p.trim.AddBox(mplnVec3{side * (fusR - 0.01*s), -0.18 * s, +fusLen * 0.02}, mplnVec3{0.08 * s, 0.26 * s, fusLen * 0.62}, 0, 0, 0)
	}

	// Swept low commercial wings
	wingY := -0.68 * s
	wingZ := 2.80 * s
	wingSweep := 4.40 * s
	wingDihedral := 1.05 * s
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          fusR * 0.78,
		halfSpan:       halfSpan - 0.18*s,
		rootY:          wingY,
		rootLeadingZ:   wingZ,
		rootChord:      4.60 * s,
		tipChord:       1.45 * s,
		sweepZ:         wingSweep,
		dihedralY:      wingDihedral,
		thicknessRatio: 0.10,
		camber:         0.02,
		spanSteps:      8,
	})

	// Blended upward winglets (trim) reaching exact halfSpan
	for _, side := range []float64{+1, -1} {
		p.trim.addTailFin(mplnFinSpec{
			baseX:          side * (halfSpan - 0.22*s),
			baseY:          wingY + wingDihedral,
			baseLeadingZ:   wingZ - wingSweep,
			height:         1.45 * s,
			rootChord:      1.42 * s,
			tipChord:       0.58 * s,
			sweepZ:         0.68 * s,
			cantX:          side * 0.20 * s,
			thicknessRatio: 0.06,
		})
	}

	// Twin underslung high-bypass turbofan nacelles + pylons
	engX := 4.35 * s
	engY := wingY - 0.58*s
	engZ := wingZ - 0.25*s
	for _, side := range []float64{+1, -1} {
		ex := side * engX
		// Pylon connecting engine to wing underside
		p.trim.AddBox(mplnVec3{ex, engY + 0.80*s, engZ - 0.60*s}, mplnVec3{0.26 * s, 0.85 * s, 2.35 * s}, 0, 0, 0)
		// Outer engine nacelle cowling (hull)
		p.hull.AddLoft([]mplnStation{
			{z: engZ - 1.55*s, yCenter: engY, rx: 0.62 * s, ry: 0.62 * s},
			{z: engZ - 0.60*s, yCenter: engY, rx: 0.84 * s, ry: 0.84 * s},
			{z: engZ + 0.90*s, yCenter: engY, rx: 0.86 * s, ry: 0.86 * s},
			{z: engZ + 1.45*s, yCenter: engY, rx: 0.78 * s, ry: 0.78 * s},
		}, 16, ex)
		// Metallic intake lip ring, spinner cone, and rear exhaust cone
		p.metal.AddTorus(mplnVec3{ex, engY, engZ + 1.42*s}, mplnVec3{0, 0, 1}, 0.76*s, 0.09*s, 16, 8)
		p.metal.AddTube(mplnVec3{ex, engY, engZ + 0.85*s}, mplnVec3{ex, engY, engZ + 1.35*s}, 0.28*s, 0.04*s, 10, true, true)
		p.metal.AddTube(mplnVec3{ex, engY, engZ - 1.45*s}, mplnVec3{ex, engY, engZ - 2.25*s}, 0.52*s, 0.28*s, 12, false, true)
	}

	// Empennage: tall swept vertical tail fin (trim) + swept horizontal stabilizers (hull)
	tailZ := -fusLen * 0.42
	p.trim.addTailFin(mplnFinSpec{
		baseX:          0,
		baseY:          0.65 * s,
		baseLeadingZ:   tailZ + 2.45*s,
		height:         4.65 * s,
		rootChord:      4.10 * s,
		tipChord:       1.45 * s,
		sweepZ:         2.55 * s,
		cantX:          0,
		thicknessRatio: 0.08,
	})
	p.hull.addSymmetricWing(mplnWingSpec{
		rootX:          0.35 * s,
		halfSpan:       4.60 * s,
		rootY:          0.38 * s,
		rootLeadingZ:   tailZ + 1.40*s,
		rootChord:      2.35 * s,
		tipChord:       0.92 * s,
		sweepZ:         1.55 * s,
		dihedralY:      0.38 * s,
		thicknessRatio: 0.075,
		camber:         0,
		spanSteps:      4,
	})

	// Wingtip navigation lights at winglet bases
	p.addNavLights(halfSpan-0.16*s, wingY+wingDihedral, wingZ-wingSweep-0.25*s, 0.11*s)
}

// BuildMeshPlane builds a procedural aircraft model as an in-memory scenemodel.Built
// centered at the origin (0, 0, 0) and facing +Z.
func BuildMeshPlane(opts MeshPlaneOptions) (*scenemodel.Built, MeshPlaneReport, error) {
	cfg, err := mplnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPlaneReport{}, err
	}

	var partsBuf mplnParts
	switch cfg.style {
	case "biplane":
		mplnBuildBiplane(&partsBuf, cfg.wingspan)
	case "fighter":
		mplnBuildFighter(&partsBuf, cfg.wingspan)
	case "jet":
		mplnBuildJet(&partsBuf, cfg.wingspan)
	case "seaplane":
		mplnBuildSeaplane(&partsBuf, cfg.wingspan)
	case "airliner":
		mplnBuildAirliner(&partsBuf, cfg.wingspan)
	}

	type mplnSlot struct {
		name      string
		sub       *mplnSubmesh
		color     [3]float32
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	hullMetallic := float32(0.25)
	hullRoughness := float32(0.42)
	if cfg.style == "biplane" {
		hullMetallic = 0.08
		hullRoughness = 0.58
	} else if cfg.style == "airliner" {
		hullMetallic = 0.20
		hullRoughness = 0.30
	}

	var portEmissive, stbdEmissive, afterburnerEmissive math3d.Vec3
	portColor := [3]float32{0.18, 0.02, 0.02}
	stbdColor := [3]float32{0.02, 0.18, 0.04}
	afterburnerColor := [3]float32{0.18, 0.16, 0.15}
	if cfg.lit {
		portColor = [3]float32{0.95, 0.08, 0.06}
		stbdColor = [3]float32{0.06, 0.92, 0.18}
		afterburnerColor = [3]float32{1.0, 0.52, 0.12}
		portEmissive = math3d.Vec3{X: 2.6, Y: 0.18, Z: 0.12}
		stbdEmissive = math3d.Vec3{X: 0.12, Y: 2.4, Z: 0.35}
		afterburnerEmissive = math3d.Vec3{X: 3.4, Y: 1.45, Z: 0.25}
	}

	slots := []mplnSlot{
		{name: "plane_hull", sub: &partsBuf.hull, color: cfg.hullColor, roughness: hullRoughness, metallic: hullMetallic},
		{name: "plane_trim", sub: &partsBuf.trim, color: cfg.trimColor, roughness: 0.42, metallic: 0.28},
		{name: "plane_glass", sub: &partsBuf.glass, color: cfg.glassColor, roughness: 0.08, metallic: 0.15},
		{name: "plane_metal", sub: &partsBuf.metal, color: [3]float32{0.32, 0.34, 0.37}, roughness: 0.28, metallic: 0.84},
		{name: "plane_nav_port", sub: &partsBuf.navPort, color: portColor, roughness: 0.15, metallic: 0.05, emissive: portEmissive},
		{name: "plane_nav_starboard", sub: &partsBuf.navStbd, color: stbdColor, roughness: 0.15, metallic: 0.05, emissive: stbdEmissive},
		{name: "plane_afterburner", sub: &partsBuf.afterburner, color: afterburnerColor, roughness: 0.20, metallic: 0.10, emissive: afterburnerEmissive},
	}

	// Compute raw bounding box and center the aircraft at origin (0, 0, 0).
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range slots {
		for _, pos := range sl.sub.positions {
			rawMin[0] = math.Min(rawMin[0], float64(pos.X))
			rawMin[1] = math.Min(rawMin[1], float64(pos.Y))
			rawMin[2] = math.Min(rawMin[2], float64(pos.Z))
			rawMax[0] = math.Max(rawMax[0], float64(pos.X))
			rawMax[1] = math.Max(rawMax[1], float64(pos.Y))
			rawMax[2] = math.Max(rawMax[2], float64(pos.Z))
		}
	}
	if math.IsInf(rawMin[0], 1) {
		return nil, MeshPlaneReport{}, fmt.Errorf("gen mesh plane: style %q produced no geometry", cfg.style)
	}

	shiftX := float32(-0.5 * (rawMin[0] + rawMax[0]))
	shiftY := float32(-0.5 * (rawMin[1] + rawMax[1]))
	shiftZ := float32(-0.5 * (rawMin[2] + rawMax[2]))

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
			sl.sub.positions[i].X += shiftX
			sl.sub.positions[i].Y += shiftY
			sl.sub.positions[i].Z += shiftZ
			pos := sl.sub.positions[i]
			boundsMin[0] = math.Min(boundsMin[0], float64(pos.X))
			boundsMin[1] = math.Min(boundsMin[1], float64(pos.Y))
			boundsMin[2] = math.Min(boundsMin[2], float64(pos.Z))
			boundsMax[0] = math.Max(boundsMax[0], float64(pos.X))
			boundsMax[1] = math.Max(boundsMax[1], float64(pos.Y))
			boundsMax[2] = math.Max(boundsMax[2], float64(pos.Z))
		}

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.sub.positions,
			Normals:   sl.sub.normals,
			UVs:       sl.sub.uvs,
			Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
		})
		mat := scenemodel.Material{
			Name:        sl.name,
			DoubleSided: sl.name == "plane_hull", // seen from both sides
			BaseColor:   math3d.Vec4{X: sl.color[0], Y: sl.color[1], Z: sl.color[2], W: 1},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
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

	nodeName := "mesh_plane_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshPlaneReport{}, err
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

	report := MeshPlaneReport{
		Style:      cfg.style,
		Wingspan:   cfg.wingspan,
		Lit:        cfg.lit,
		HullColor:  cfg.hullHex,
		TrimColor:  cfg.trimHex,
		GlassColor: cfg.glassHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  usedMats,
		BoundsMin:  boundsMin,
		BoundsMax:  boundsMax,
	}
	return built, report, nil
}

// WriteMeshPlaneGLB generates a procedural aircraft and writes it as a binary glTF (.glb) file.
func WriteMeshPlaneGLB(outPath string, opts MeshPlaneOptions) (MeshPlaneReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshPlaneReport{}, fmt.Errorf("gen mesh plane: output path is empty")
	}
	built, report, err := BuildMeshPlane(opts)
	if err != nil {
		return MeshPlaneReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPlaneReport{}, fmt.Errorf("gen mesh plane: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPlaneReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshPlaneReport{}, err
	}
	report.Output = outPath
	return report, nil
}
