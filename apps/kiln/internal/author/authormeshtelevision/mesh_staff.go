package authormeshtelevision

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshStaffStyle selects one of the procedural fantasy caster staff or scepter archetypes.
type MeshStaffStyle string

const (
	MeshStaffArcane   MeshStaffStyle = "arcane"
	MeshStaffDruid    MeshStaffStyle = "druid"
	MeshStaffCleric   MeshStaffStyle = "cleric"
	MeshStaffCrescent MeshStaffStyle = "crescent"
	MeshStaffScepter  MeshStaffStyle = "scepter"

	mstfDefaultStyle         MeshStaffStyle = MeshStaffArcane
	mstfDefaultStaffLength                  = 1.75
	mstfDefaultScepterLength                = 0.65
	mstfMinLength                           = 0.20
	mstfMaxLength                           = 6.00
	mstfDefaultSeed          int64          = 1
	mstfEmissiveGain                        = 2.4
	mstfEps                                 = 1e-9
)

// MeshStaffStyles returns all supported procedural staff styles in canonical order.
func MeshStaffStyles() []MeshStaffStyle {
	return []MeshStaffStyle{
		MeshStaffArcane,
		MeshStaffDruid,
		MeshStaffCleric,
		MeshStaffCrescent,
		MeshStaffScepter,
	}
}

// MeshStaffStyleNames returns the canonical string names of all supported staff styles.
func MeshStaffStyleNames() []string {
	styles := MeshStaffStyles()
	out := make([]string, len(styles))
	for i, st := range styles {
		out[i] = string(st)
	}
	return out
}

// MeshStaffOptions configures BuildMeshStaff and WriteMeshStaffGLB.
type MeshStaffOptions struct {
	// Style selects the caster weapon archetype (default "arcane").
	Style MeshStaffStyle
	// Length is the target total length in metres (0 uses the style default: 1.75m for staves, 0.65m for scepter).
	Length float64
	// Glow illuminates the crystal/orb focus material with emissive output (default true).
	Glow bool
	// ShaftColor overrides the sRGB #RRGGBB shaft material colour when non-empty.
	ShaftColor string
	// MetalColor overrides the sRGB #RRGGBB metallic hardware colour when non-empty.
	MetalColor string
	// GemColor overrides the sRGB #RRGGBB crystal/orb focus colour when non-empty.
	GemColor string
	// Seed controls deterministic organic twist/gnarl and crystal facet variation (default 1).
	Seed int64
}

// DefaultMeshStaffOptions returns the default procedural caster staff generator options.
func DefaultMeshStaffOptions() MeshStaffOptions {
	return MeshStaffOptions{
		Style:  mstfDefaultStyle,
		Length: 0,
		Glow:   true,
		Seed:   mstfDefaultSeed,
	}
}

// MeshStaffReport summarizes a BuildMeshStaff or WriteMeshStaffGLB run.
type MeshStaffReport struct {
	Output    string         `json:"output,omitempty"`
	Style     MeshStaffStyle `json:"style"`
	Length    float64        `json:"length"`
	Glow      bool           `json:"glow"`
	Seed      int64          `json:"seed"`
	Meshes    int            `json:"meshes"`
	Vertices  int            `json:"vertices"`
	Triangles int            `json:"triangles"`
	Materials []string       `json:"materials"`
	Bounds    scenecore4.Box `json:"bounds"`
	MinY      float64        `json:"minY"`
	MaxY      float64        `json:"maxY"`
}

type mstfPalette struct {
	shaftHex  string
	gripHex   string
	metalHex  string
	gemHex    string
	shaftMet  float32
	shaftRgh  float32
	metalMet  float32
	metalRgh  float32
	defLength float64
}

func mstfStylePalette(style MeshStaffStyle) (mstfPalette, bool) {
	switch style {
	case MeshStaffArcane:
		return mstfPalette{
			shaftHex:  "#4a3222",
			gripHex:   "#2b1b14",
			metalHex:  "#b8c2cc",
			gemHex:    "#38c8ff",
			shaftMet:  0.05,
			shaftRgh:  0.65,
			metalMet:  0.90,
			metalRgh:  0.26,
			defLength: mstfDefaultStaffLength,
		}, true
	case MeshStaffDruid:
		return mstfPalette{
			shaftHex:  "#594028",
			gripHex:   "#362818",
			metalHex:  "#8e7348",
			gemHex:    "#44ee77",
			shaftMet:  0.02,
			shaftRgh:  0.82,
			metalMet:  0.75,
			metalRgh:  0.38,
			defLength: mstfDefaultStaffLength,
		}, true
	case MeshStaffCleric:
		return mstfPalette{
			shaftHex:  "#d8cfc0",
			gripHex:   "#6b2d24",
			metalHex:  "#e2b857",
			gemHex:    "#ffdd55",
			shaftMet:  0.10,
			shaftRgh:  0.48,
			metalMet:  0.92,
			metalRgh:  0.22,
			defLength: mstfDefaultStaffLength,
		}, true
	case MeshStaffCrescent:
		return mstfPalette{
			shaftHex:  "#242838",
			gripHex:   "#1a1826",
			metalHex:  "#cdd8e8",
			gemHex:    "#b888ff",
			shaftMet:  0.08,
			shaftRgh:  0.55,
			metalMet:  0.92,
			metalRgh:  0.20,
			defLength: mstfDefaultStaffLength,
		}, true
	case MeshStaffScepter:
		return mstfPalette{
			shaftHex:  "#3b2434",
			gripHex:   "#24151e",
			metalHex:  "#e0b24c",
			gemHex:    "#ff3366",
			shaftMet:  0.15,
			shaftRgh:  0.45,
			metalMet:  0.94,
			metalRgh:  0.22,
			defLength: mstfDefaultScepterLength,
		}, true
	default:
		return mstfPalette{}, false
	}
}

type mstfNormOpts struct {
	style    MeshStaffStyle
	length   float64
	glow     bool
	seed     int64
	shaftLin [3]float32
	gripLin  [3]float32
	metalLin [3]float32
	gemLin   [3]float32
	palette  mstfPalette
}

func mstfIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstfSrgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mstfParseColor(raw, fallback, label string) ([3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh staff: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh staff: invalid %s %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mstfSrgbToLinear(r)),
		float32(mstfSrgbToLinear(g)),
		float32(mstfSrgbToLinear(b)),
	}, nil
}

func mstfNormalizeOptions(opts MeshStaffOptions) (mstfNormOpts, error) {
	style := MeshStaffStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mstfDefaultStyle
	}
	pal, ok := mstfStylePalette(style)
	if !ok {
		return mstfNormOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshStaffStyleNames(), ", "), opts.Style)
	}
	length := opts.Length
	if length == 0 {
		length = pal.defLength
	}
	if !mstfIsFinite(length) || length < mstfMinLength || length > mstfMaxLength {
		return mstfNormOpts{}, fmt.Errorf("gen mesh staff: length must be finite and in [%.2f, %.2f], got %v", mstfMinLength, mstfMaxLength, opts.Length)
	}
	shaftLin, err := mstfParseColor(opts.ShaftColor, pal.shaftHex, "shaft-color")
	if err != nil {
		return mstfNormOpts{}, err
	}
	gripLin, err := mstfParseColor("", pal.gripHex, "grip-color")
	if err != nil {
		return mstfNormOpts{}, err
	}
	metalLin, err := mstfParseColor(opts.MetalColor, pal.metalHex, "metal-color")
	if err != nil {
		return mstfNormOpts{}, err
	}
	gemLin, err := mstfParseColor(opts.GemColor, pal.gemHex, "gem-color")
	if err != nil {
		return mstfNormOpts{}, err
	}
	return mstfNormOpts{
		style:    style,
		length:   length,
		glow:     opts.Glow,
		seed:     opts.Seed,
		shaftLin: shaftLin,
		gripLin:  gripLin,
		metalLin: metalLin,
		gemLin:   gemLin,
		palette:  pal,
	}, nil
}

// mstfRNG is a deterministic splitmix64 PRNG for organic gnarl and crystal facet variation.
type mstfRNG struct {
	state uint64
}

func mstfNewRNG(seed int64) *mstfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mstfRNG{state: s}
}

func (r *mstfRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstfRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mstfRNG) Signed() float64 {
	return r.Float64()*2.0 - 1.0
}

type mstfVec3 struct {
	x, y, z float64
}

func (v mstfVec3) Add(o mstfVec3) mstfVec3 { return mstfVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mstfVec3) Sub(o mstfVec3) mstfVec3 { return mstfVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mstfVec3) Scale(s float64) mstfVec3 { return mstfVec3{v.x * s, v.y * s, v.z * s} }

func (v mstfVec3) Dot(o mstfVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mstfVec3) Cross(o mstfVec3) mstfVec3 {
	return mstfVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mstfVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mstfVec3) Norm() mstfVec3 {
	l := v.Len()
	if l <= mstfEps {
		return mstfVec3{0, 1, 0}
	}
	return v.Scale(1.0 / l)
}

func (v mstfVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mstfBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mstfBuf) AddVert(p, n mstfVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.To32())
	b.normals = append(b.normals, n.Norm().To32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mstfBuf) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

func (b *mstfBuf) AddFlatTri(p0, p1, p2 mstfVec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	if n.Len() <= mstfEps {
		return
	}
	n = n.Norm()
	i0 := b.AddVert(p0, n, float64(uv0.X), float64(uv0.Y))
	i1 := b.AddVert(p1, n, float64(uv1.X), float64(uv1.Y))
	i2 := b.AddVert(p2, n, float64(uv2.X), float64(uv2.Y))
	b.AddTri(i0, i1, i2)
}

type mstfProfilePt struct {
	y float64
	r float64
}

// mstfAddLathe sweeps a 2D (y, radius) profile around the Y axis with outward normals and optional fluting.
func mstfAddLathe(buf *mstfBuf, profile []mstfProfilePt, radialSegs int, fluteAmp float64, fluteCount int, twistRate float64, capBot, capTop bool) {
	if len(profile) < 2 || radialSegs < 3 {
		return
	}
	rows := len(profile)
	cols := radialSegs + 1
	yMin := profile[0].y
	ySpan := profile[rows-1].y - yMin
	if math.Abs(ySpan) <= mstfEps {
		ySpan = 1.0
	}

	// Precompute 2D profile slopes for smooth outward normals.
	nyProf := make([]float64, rows)
	nrProf := make([]float64, rows)
	for i := range rows {
		var dy, dr float64
		switch i {
		case 0:
			dy = profile[1].y - profile[0].y
			dr = profile[1].r - profile[0].r
		case rows - 1:
			dy = profile[rows-1].y - profile[rows-2].y
			dr = profile[rows-1].r - profile[rows-2].r
		default:
			dy = profile[i+1].y - profile[i-1].y
			dr = profile[i+1].r - profile[i-1].r
		}
		// Outward normal to ascending (r, y) curve is (dy, -dr) normalized.
		l := math.Hypot(dy, dr)
		if l <= mstfEps {
			nrProf[i] = 1
			nyProf[i] = 0
		} else {
			nrProf[i] = dy / l
			nyProf[i] = -dr / l
		}
	}

	base := uint32(len(buf.positions))
	for i, pt := range profile {
		v := (pt.y - yMin) / ySpan
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			r := pt.r
			if fluteAmp != 0 && fluteCount > 0 {
				r *= 1.0 + fluteAmp*math.Cos(float64(fluteCount)*(ang+twistRate*v))
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mstfVec3{r * ca, pt.y, r * sa}
			nrm := mstfVec3{nrProf[i] * ca, nyProf[i], nrProf[i] * sa}.Norm()
			buf.AddVert(pos, nrm, u, v)
		}
	}

	for i := range rows - 1 {
		for j := range radialSegs {
			v00 := base + uint32(i*cols+j)
			v01 := base + uint32(i*cols+j+1)
			v10 := base + uint32((i+1)*cols+j)
			v11 := base + uint32((i+1)*cols+j+1)
			// Outward CCW when looking from outside (+radial): (v00, v10, v01), (v01, v10, v11).
			buf.AddTri(v00, v10, v01)
			buf.AddTri(v01, v10, v11)
		}
	}

	if capBot && profile[0].r > mstfEps {
		pt := profile[0]
		center := buf.AddVert(mstfVec3{0, pt.y, 0}, mstfVec3{0, -1, 0}, 0.5, 0.5)
		ringBase := uint32(len(buf.positions))
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			buf.AddVert(mstfVec3{pt.r * ca, pt.y, pt.r * sa}, mstfVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			buf.AddTri(center, ringBase+uint32(j), ringBase+uint32(j+1))
		}
	}

	if capTop && profile[rows-1].r > mstfEps {
		pt := profile[rows-1]
		center := buf.AddVert(mstfVec3{0, pt.y, 0}, mstfVec3{0, 1, 0}, 0.5, 0.5)
		ringBase := uint32(len(buf.positions))
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			buf.AddVert(mstfVec3{pt.r * ca, pt.y, pt.r * sa}, mstfVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			buf.AddTri(center, ringBase+uint32(j+1), ringBase+uint32(j))
		}
	}
}

// mstfAddSweptTube sweeps a circular cross-section along a 3D centerline using a parallel-transport (Bishop) frame.
func mstfAddSweptTube(buf *mstfBuf, centers []mstfVec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	n := len(centers)
	if n < 2 || len(radii) != n || radialSegs < 3 {
		return
	}
	tangents := make([]mstfVec3, n)
	for i := range n {
		switch i {
		case 0:
			tangents[i] = centers[1].Sub(centers[0]).Norm()
		case n - 1:
			tangents[i] = centers[n-1].Sub(centers[n-2]).Norm()
		default:
			tangents[i] = centers[i+1].Sub(centers[i-1]).Norm()
		}
	}

	// Build initial orthogonal frame perpendicular to tangents[0].
	ref := mstfVec3{0, 0, 1}
	if math.Abs(tangents[0].Dot(ref)) > 0.9 {
		ref = mstfVec3{1, 0, 0}
	}
	normals := make([]mstfVec3, n)
	binormals := make([]mstfVec3, n)
	normals[0] = ref.Sub(tangents[0].Scale(ref.Dot(tangents[0]))).Norm()
	binormals[0] = tangents[0].Cross(normals[0]).Norm()

	// Parallel transport frame along the curve.
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		axis := tPrev.Cross(tCur)
		axisLen := axis.Len()
		if axisLen <= 1e-8 {
			normals[i] = normals[i-1]
		} else {
			axis = axis.Scale(1.0 / axisLen)
			cosA := math.Max(-1, math.Min(1, tPrev.Dot(tCur)))
			ang := math.Acos(cosA)
			// Rodrigues rotation of normals[i-1] around axis by ang.
			v := normals[i-1]
			c, s := math.Cos(ang), math.Sin(ang)
			normals[i] = v.Scale(c).Add(axis.Cross(v).Scale(s)).Add(axis.Scale(axis.Dot(v) * (1 - c))).Norm()
		}
		// Re-orthogonalize against tCur.
		normals[i] = normals[i].Sub(tCur.Scale(normals[i].Dot(tCur))).Norm()
		binormals[i] = tCur.Cross(normals[i]).Norm()
	}

	arcLen := make([]float64, n)
	for i := 1; i < n; i++ {
		arcLen[i] = arcLen[i-1] + centers[i].Sub(centers[i-1]).Len()
	}
	totalLen := arcLen[n-1]
	if totalLen <= mstfEps {
		totalLen = 1.0
	}

	cols := radialSegs + 1
	base := uint32(len(buf.positions))
	for i := range n {
		v := arcLen[i] / totalLen
		r := radii[i]
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radialDir := normals[i].Scale(ca).Add(binormals[i].Scale(sa)).Norm()
			pos := centers[i].Add(radialDir.Scale(r))
			buf.AddVert(pos, radialDir, u, v)
		}
	}

	for i := range n - 1 {
		for j := range radialSegs {
			v00 := base + uint32(i*cols+j)
			v01 := base + uint32(i*cols+j+1)
			v10 := base + uint32((i+1)*cols+j)
			v11 := base + uint32((i+1)*cols+j+1)
			// Since binormal = T x N, increasing angle goes from N toward B (CCW looking down -T).
			// Outward CCW from outside (+radial): (v00, v01, v10), (v01, v11, v10).
			buf.AddTri(v00, v01, v10)
			buf.AddTri(v01, v11, v10)
		}
	}

	if capStart && radii[0] > mstfEps {
		capN := tangents[0].Scale(-1)
		cIdx := buf.AddVert(centers[0], capN, 0.5, 0.5)
		ring := uint32(len(buf.positions))
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := centers[0].Add(normals[0].Scale(radii[0] * ca)).Add(binormals[0].Scale(radii[0] * sa))
			buf.AddVert(pos, capN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			buf.AddTri(cIdx, ring+uint32(j+1), ring+uint32(j))
		}
	}

	if capEnd && radii[n-1] > mstfEps {
		capN := tangents[n-1]
		cIdx := buf.AddVert(centers[n-1], capN, 0.5, 0.5)
		ring := uint32(len(buf.positions))
		for j := range cols {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := centers[n-1].Add(normals[n-1].Scale(radii[n-1] * ca)).Add(binormals[n-1].Scale(radii[n-1] * sa))
			buf.AddVert(pos, capN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			buf.AddTri(cIdx, ring+uint32(j), ring+uint32(j+1))
		}
	}
}

// mstfAddTorus generates a closed torus ring either in the XY plane (planeXY=true) or XZ plane (planeXY=false).
func mstfAddTorus(buf *mstfBuf, center mstfVec3, majorR, minorR float64, majorSegs, minorSegs int, planeXY bool) {
	if majorSegs < 3 || minorSegs < 3 || majorR <= mstfEps || minorR <= mstfEps {
		return
	}
	cols := minorSegs + 1
	base := uint32(len(buf.positions))
	for i := range majorSegs + 1 {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		var ringCenter, radOut, axis mstfVec3
		if planeXY {
			ringCenter = mstfVec3{center.x + majorR*ct, center.y + majorR*st, center.z}
			radOut = mstfVec3{ct, st, 0}
			axis = mstfVec3{0, 0, 1}
		} else {
			ringCenter = mstfVec3{center.x + majorR*ct, center.y, center.z + majorR*st}
			radOut = mstfVec3{ct, 0, st}
			axis = mstfVec3{0, 1, 0}
		}
		for j := range cols {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := radOut.Scale(cp).Add(axis.Scale(sp)).Norm()
			pos := ringCenter.Add(nrm.Scale(minorR))
			buf.AddVert(pos, nrm, u, v)
		}
	}
	for i := range majorSegs {
		for j := range minorSegs {
			v00 := base + uint32(i*cols+j)
			v01 := base + uint32(i*cols+j+1)
			v10 := base + uint32((i+1)*cols+j)
			v11 := base + uint32((i+1)*cols+j+1)
			if planeXY {
				buf.AddTri(v00, v10, v01)
				buf.AddTri(v01, v10, v11)
			} else {
				buf.AddTri(v00, v01, v10)
				buf.AddTri(v01, v11, v10)
			}
		}
	}
}

// mstfAddUVSphere generates a smooth UV ellipsoid with outward unit normals.
func mstfAddUVSphere(buf *mstfBuf, center mstfVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	cols := slices + 1
	base := uint32(len(buf.positions))
	for i := range stacks + 1 {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi // 0 (north pole +Y) to pi (south pole -Y)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := range cols {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			pos := mstfVec3{center.x + rx*dx, center.y + ry*dy, center.z + rz*dz}
			nrm := mstfVec3{dx / rx, dy / ry, dz / rz}.Norm()
			buf.AddVert(pos, nrm, u, v)
		}
	}
	for i := range stacks {
		for j := range slices {
			v00 := base + uint32(i*cols+j)
			v01 := base + uint32(i*cols+j+1)
			v10 := base + uint32((i+1)*cols+j)
			v11 := base + uint32((i+1)*cols+j+1)
			// Outward CCW from outside: (v00, v01, v10) and (v01, v11, v10).
			if i > 0 {
				buf.AddTri(v00, v01, v10)
			}
			if i < stacks-1 {
				buf.AddTri(v01, v11, v10)
			}
		}
	}
}

// mstfAddFacetedCrystal builds a flat-shaded bipyramidal or double-terminated faceted crystal.
func mstfAddFacetedCrystal(buf *mstfBuf, center mstfVec3, rx, ry, rz float64, sides int, midBandRatio, jitter float64, rng *mstfRNG) {
	if sides < 3 {
		sides = 6
	}
	topPt := mstfVec3{center.x, center.y + ry, center.z}
	botPt := mstfVec3{center.x, center.y - ry, center.z}
	halfBand := ry * midBandRatio

	upperRing := make([]mstfVec3, sides)
	lowerRing := make([]mstfVec3, sides)
	for i := range sides {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		jR := 1.0
		jY := 0.0
		if jitter > 0 && rng != nil {
			jR = 1.0 + jitter*rng.Signed()
			jY = jitter * 0.25 * ry * rng.Signed()
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		upperRing[i] = mstfVec3{center.x + rx*jR*ca, center.y + halfBand + jY, center.z + rz*jR*sa}
		lowerRing[i] = mstfVec3{center.x + rx*jR*ca, center.y - halfBand + jY, center.z + rz*jR*sa}
	}

	uvTop := math3d.Vec2{X: 0.5, Y: 1.0}
	uvBot := math3d.Vec2{X: 0.5, Y: 0.0}
	for i := range sides {
		ni := (i + 1) % sides
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		// Upper cap facet (outward CCW: top, upper[ni], upper[i]).
		buf.AddFlatTri(topPt, upperRing[ni], upperRing[i], uvTop, math3d.Vec2{X: u1, Y: 0.72}, math3d.Vec2{X: u0, Y: 0.72})
		// Middle prism band.
		if halfBand > mstfEps {
			buf.AddFlatTri(upperRing[i], upperRing[ni], lowerRing[i],
				math3d.Vec2{X: u0, Y: 0.72}, math3d.Vec2{X: u1, Y: 0.72}, math3d.Vec2{X: u0, Y: 0.28})
			buf.AddFlatTri(upperRing[ni], lowerRing[ni], lowerRing[i],
				math3d.Vec2{X: u1, Y: 0.72}, math3d.Vec2{X: u1, Y: 0.28}, math3d.Vec2{X: u0, Y: 0.28})
		}
		// Lower cap facet (outward CCW: bot, lower[i], lower[ni]).
		buf.AddFlatTri(botPt, lowerRing[i], lowerRing[ni], uvBot, math3d.Vec2{X: u0, Y: 0.28}, math3d.Vec2{X: u1, Y: 0.28})
	}
}

// mstfAddTaperedSpike builds a sharp multi-sided tapered prism/ray from p0 (radius r0) to tip p1 (radius r1).
func mstfAddTaperedSpike(buf *mstfBuf, p0, p1 mstfVec3, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 4
	}
	dir := p1.Sub(p0)
	if dir.Len() <= mstfEps {
		return
	}
	t := dir.Norm()
	ref := mstfVec3{0, 0, 1}
	if math.Abs(t.Dot(ref)) > 0.9 {
		ref = mstfVec3{1, 0, 0}
	}
	uAxis := ref.Sub(t.Scale(ref.Dot(t))).Norm()
	vAxis := t.Cross(uAxis).Norm()

	ring0 := make([]mstfVec3, sides)
	ring1 := make([]mstfVec3, sides)
	for i := range sides {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := uAxis.Scale(ca).Add(vAxis.Scale(sa))
		ring0[i] = p0.Add(off.Scale(r0))
		ring1[i] = p1.Add(off.Scale(r1))
	}
	for i := range sides {
		ni := (i + 1) % sides
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		if r1 > mstfEps {
			buf.AddFlatTri(ring0[i], ring0[ni], ring1[i],
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 1})
			buf.AddFlatTri(ring0[ni], ring1[ni], ring1[i],
				math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		} else {
			buf.AddFlatTri(ring0[i], ring0[ni], p1,
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
		}
		// Base cap facing -t.
		buf.AddFlatTri(p0, ring0[ni], ring0[i],
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})
	}
}

type mstfBuffers struct {
	shaft mstfBuf
	grip  mstfBuf
	metal mstfBuf
	gem   mstfBuf
}

// mstfBuildArcane builds the classic wizard mage staff with slender turned shaft, leather grip,
// metallic 4-claw cradle, and hovering faceted glowing mana crystal.
func mstfBuildArcane(b *mstfBuffers, L float64, rng *mstfRNG) {
	rShaft := L * 0.0145
	yBot := -0.45 * L
	yHeadBase := 0.34 * L

	// Turned wooden shaft from ferrule socket to upper collar.
	mstfAddLathe(&b.shaft, []mstfProfilePt{
		{yBot + 0.07*L, rShaft * 0.85},
		{yBot + 0.14*L, rShaft * 0.96},
		{-0.12 * L, rShaft * 1.00},
		{0.12 * L, rShaft * 1.02},
		{0.27 * L, rShaft * 1.10},
		{yHeadBase, rShaft * 1.24},
	}, 18, 0, 0, 0, true, true)

	// Leather grip wrap centered at Y = 0.
	mstfAddLathe(&b.grip, []mstfProfilePt{
		{-0.115 * L, rShaft * 1.05},
		{-0.105 * L, rShaft * 1.20},
		{-0.050 * L, rShaft * 1.16},
		{0.000 * L, rShaft * 1.22},
		{0.050 * L, rShaft * 1.16},
		{0.105 * L, rShaft * 1.20},
		{0.115 * L, rShaft * 1.05},
	}, 18, 0.03, 12, 3.0, true, true)

	// Grip end trim rings.
	mstfAddTorus(&b.metal, mstfVec3{0, -0.112 * L, 0}, rShaft*1.22, rShaft*0.18, 20, 8, false)
	mstfAddTorus(&b.metal, mstfVec3{0, 0.112 * L, 0}, rShaft*1.22, rShaft*0.18, 20, 8, false)

	// Bottom metallic ferrule spike.
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yBot, rShaft * 0.14},
		{yBot + 0.025*L, rShaft * 0.58},
		{yBot + 0.075*L, rShaft * 1.05},
		{yBot + 0.095*L, rShaft * 1.18},
		{yBot + 0.105*L, rShaft * 0.96},
	}, 16, 0, 0, 0, true, true)

	// Flared upper metallic collar/socket.
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{0.295 * L, rShaft * 1.08},
		{0.310 * L, rShaft * 1.48},
		{0.330 * L, rShaft * 1.32},
		{0.352 * L, rShaft * 1.85},
		{0.365 * L, rShaft * 1.55},
	}, 20, 0, 0, 0, true, true)

	// 4 curved metallic clawed prongs forming the crystal cradle.
	const prongs = 4
	const segs = 14
	for p := range prongs {
		ang := float64(p)*2.0*math.Pi/float64(prongs) + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		centers := make([]mstfVec3, segs)
		radii := make([]float64, segs)
		for i := range segs {
			t := float64(i) / float64(segs-1)
			// Sweep outward to cradle radius, then hook inward near top.
			rad := rShaft*1.35 + L*0.068*math.Sin(t*math.Pi*0.86) - L*0.018*t*t*t
			y := 0.352*L + t*(0.198*L)
			centers[i] = mstfVec3{rad * ca, y, rad * sa}
			radii[i] = rShaft * (0.48*(1-t) + 0.12*t)
		}
		mstfAddSweptTube(&b.metal, centers, radii, 10, true, true)
	}

	// Hovering faceted octagonal arcane mana crystal inside the claw cradle.
	mstfAddFacetedCrystal(&b.gem, mstfVec3{0, 0.448 * L, 0}, L*0.042, L*0.072, L*0.042, 8, 0.32, 0.08, rng)
}

// mstfBuildDruid builds an organic gnarled/twisted woodland branch staff with forked wooden crown
// prongs cradling a glowing nature gem / seed pod.
func mstfBuildDruid(b *mstfBuffers, L float64, rng *mstfRNG) {
	rShaft := L * 0.0175
	yBot := -0.45 * L
	yFork := 0.30 * L

	phaseA := rng.Float64() * 2.0 * math.Pi
	phaseB := rng.Float64() * 2.0 * math.Pi
	gnarlAmp := L * 0.016

	// Gnarled curving woodland shaft (keeps grip zone near Y=0 centered for clean hand-socket fit).
	const shaftPts = 28
	centers := make([]mstfVec3, shaftPts)
	radii := make([]float64, shaftPts)
	for i := range shaftPts {
		t := float64(i) / float64(shaftPts-1)
		y := yBot + t*(yFork-yBot)
		// Smoothly damp gnarl displacement near grip Y = 0.
		gripDamp := math.Min(1.0, math.Abs(y)/(0.12*L))
		gx := gnarlAmp * gripDamp * math.Sin(t*math.Pi*2.6+phaseA)
		gz := gnarlAmp * gripDamp * math.Cos(t*math.Pi*2.1+phaseB)
		centers[i] = mstfVec3{gx, y, gz}
		knot := 1.0 + 0.14*math.Sin(t*math.Pi*7.0+phaseA)
		radii[i] = rShaft * (0.82 + 0.38*t) * knot
	}
	mstfAddSweptTube(&b.shaft, centers, radii, 14, true, true)

	// Leather/bark vine grip wrap centered at Y = 0.
	mstfAddLathe(&b.grip, []mstfProfilePt{
		{-0.105 * L, rShaft * 1.08},
		{-0.095 * L, rShaft * 1.24},
		{0.000 * L, rShaft * 1.28},
		{0.095 * L, rShaft * 1.24},
		{0.105 * L, rShaft * 1.08},
	}, 16, 0.05, 8, 4.5, true, true)

	// Bronze root-ferrule and collar bands.
	rootTip := centers[0]
	mstfAddTaperedSpike(&b.metal, rootTip.Add(mstfVec3{0, 0.045 * L, 0}), rootTip, rShaft*1.05, rShaft*0.22, 12)
	mstfAddTorus(&b.metal, mstfVec3{0, -0.102 * L, 0}, rShaft*1.24, rShaft*0.18, 18, 8, false)
	mstfAddTorus(&b.metal, mstfVec3{0, 0.102 * L, 0}, rShaft*1.24, rShaft*0.18, 18, 8, false)

	// 3 asymmetric curving forked wooden crown branches wrapping the nature gem.
	forkOrigin := centers[shaftPts-1]
	const branches = 3
	const branchPts = 16
	for k := range branches {
		baseAng := float64(k)*2.0*math.Pi/float64(branches) + phaseA*0.4
		twistDir := 0.55 + 0.25*rng.Float64()
		tipH := (0.21 + 0.04*float64(k%2)) * L
		bCenters := make([]mstfVec3, branchPts)
		bRadii := make([]float64, branchPts)
		for i := range branchPts {
			t := float64(i) / float64(branchPts-1)
			ang := baseAng + twistDir*t
			spread := L * (0.010 + 0.072*math.Sin(t*math.Pi*0.82))
			y := forkOrigin.y + t*tipH
			bCenters[i] = mstfVec3{
				forkOrigin.x*(1-t) + spread*math.Cos(ang),
				y,
				forkOrigin.z*(1-t) + spread*math.Sin(ang),
			}
			bRadii[i] = rShaft * (0.68*(1-t) + 0.14*t)
		}
		mstfAddSweptTube(&b.shaft, bCenters, bRadii, 10, true, true)
	}

	// Glowing nature seed pod / faceted emerald gem suspended in the wooden fork.
	gemCenter := mstfVec3{0, 0.425 * L, 0}
	mstfAddUVSphere(&b.gem, gemCenter, L*0.036, L*0.052, L*0.036, 12, 16)
	mstfAddFacetedCrystal(&b.gem, gemCenter.Add(mstfVec3{0, 0.012 * L, 0}), L*0.028, L*0.062, L*0.028, 6, 0.25, 0.10, rng)
}

// mstfBuildCleric builds an ornate gilded paladin/priest radiant staff topped with concentric
// sun-halo rings, cross/star rays, and a luminous central core.
func mstfBuildCleric(b *mstfBuffers, L float64, rng *mstfRNG) {
	rShaft := L * 0.0155
	yBot := -0.45 * L
	yCollar := 0.29 * L

	// Fluted ceremonial shaft.
	mstfAddLathe(&b.shaft, []mstfProfilePt{
		{yBot + 0.08*L, rShaft * 0.92},
		{-0.12 * L, rShaft * 1.00},
		{0.12 * L, rShaft * 1.00},
		{yCollar, rShaft * 1.08},
	}, 20, 0.04, 10, 0, true, true)

	// Crimson/burgundy leather grip wrap at Y = 0.
	mstfAddLathe(&b.grip, []mstfProfilePt{
		{-0.110 * L, rShaft * 1.06},
		{-0.100 * L, rShaft * 1.22},
		{0.000 * L, rShaft * 1.24},
		{0.100 * L, rShaft * 1.22},
		{0.110 * L, rShaft * 1.06},
	}, 18, 0, 0, 0, true, true)

	// Gilded ferrule, grip rings, and stepped chalice pedestal.
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yBot, rShaft * 0.20},
		{yBot + 0.03*L, rShaft * 0.80},
		{yBot + 0.08*L, rShaft * 1.15},
		{yBot + 0.095*L, rShaft * 1.00},
	}, 18, 0, 0, 0, true, true)
	mstfAddTorus(&b.metal, mstfVec3{0, -0.108 * L, 0}, rShaft*1.25, rShaft*0.22, 20, 8, false)
	mstfAddTorus(&b.metal, mstfVec3{0, 0.108 * L, 0}, rShaft*1.25, rShaft*0.22, 20, 8, false)

	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yCollar - 0.015*L, rShaft * 1.08},
		{yCollar, rShaft * 1.55},
		{yCollar + 0.025*L, rShaft * 1.25},
		{yCollar + 0.050*L, rShaft * 1.75},
		{yCollar + 0.062*L, rShaft * 1.10},
	}, 20, 0, 0, 0, true, true)

	// Concentric sun-halo rings in the XY plane.
	haloCenter := mstfVec3{0, 0.435 * L, 0}
	outerR := 0.088 * L
	innerR := 0.052 * L
	mstfAddTorus(&b.metal, haloCenter, outerR, L*0.0095, 32, 12, true)
	mstfAddTorus(&b.metal, haloCenter, innerR, L*0.0065, 24, 10, true)

	// 8 alternating long cardinal cross rays and shorter diagonal star rays.
	for i := range 8 {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mstfVec3{ca, sa, 0}
		// Spokes connecting inner and outer halo.
		mstfAddTaperedSpike(&b.metal,
			haloCenter.Add(dir.Scale(innerR*0.75)),
			haloCenter.Add(dir.Scale(outerR*0.98)),
			L*0.006, L*0.005, 4)
		// Outward radiant sun rays (skip the bottom -Y ray which meets the shaft pedestal).
		if i == 6 {
			continue
		}
		rayLen := 0.028 * L
		rayBaseR := 0.009 * L
		if i%2 == 0 {
			rayLen = 0.048 * L
			rayBaseR = 0.012 * L
		}
		p0 := haloCenter.Add(dir.Scale(outerR + L*0.004))
		p1 := haloCenter.Add(dir.Scale(outerR + rayLen))
		mstfAddTaperedSpike(&b.metal, p0, p1, rayBaseR, 0, 4)
	}

	// Luminous central sun core + subtle faceted inner crystal.
	mstfAddUVSphere(&b.gem, haloCenter, L*0.032, L*0.032, L*0.026, 14, 18)
	mstfAddFacetedCrystal(&b.gem, haloCenter, L*0.022, L*0.036, L*0.028, 6, 0.20, 0.04, rng)
}

// mstfBuildCrescent builds a moon-mage / astrological staff topped with a sweeping crescent-moon
// finial and a suspended glowing star/orb.
func mstfBuildCrescent(b *mstfBuffers, L float64, rng *mstfRNG) {
	rShaft := L * 0.014
	yBot := -0.45 * L
	yCollar := 0.32 * L

	// Sleek astrological shaft.
	mstfAddLathe(&b.shaft, []mstfProfilePt{
		{yBot + 0.07*L, rShaft * 0.88},
		{-0.11 * L, rShaft * 1.00},
		{0.11 * L, rShaft * 1.02},
		{yCollar, rShaft * 1.12},
	}, 18, 0, 0, 0, true, true)

	// Grip sleeve centered at Y = 0.
	mstfAddLathe(&b.grip, []mstfProfilePt{
		{-0.108 * L, rShaft * 1.06},
		{-0.098 * L, rShaft * 1.22},
		{0.000 * L, rShaft * 1.20},
		{0.098 * L, rShaft * 1.22},
		{0.108 * L, rShaft * 1.06},
	}, 18, 0, 0, 0, true, true)

	// Silver ferrule, grip bands, and moon collar.
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yBot, rShaft * 0.14},
		{yBot + 0.025*L, rShaft * 0.62},
		{yBot + 0.075*L, rShaft * 1.10},
		{yBot + 0.088*L, rShaft * 0.96},
	}, 16, 0, 0, 0, true, true)
	mstfAddTorus(&b.metal, mstfVec3{0, -0.105 * L, 0}, rShaft*1.22, rShaft*0.18, 20, 8, false)
	mstfAddTorus(&b.metal, mstfVec3{0, 0.105 * L, 0}, rShaft*1.22, rShaft*0.18, 20, 8, false)

	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yCollar - 0.018*L, rShaft * 1.08},
		{yCollar, rShaft * 1.55},
		{yCollar + 0.022*L, rShaft * 1.28},
		{yCollar + 0.036*L, rShaft * 1.62},
		{yCollar + 0.044*L, rShaft * 1.10},
	}, 20, 0, 0, 0, true, true)

	// Sweeping crescent-moon finial in the XY plane (tapered swept arc from bottom-right tip to top tip).
	moonCenter := mstfVec3{0, 0.445 * L, 0}
	moonR := 0.098 * L
	const arcPts = 24
	centers := make([]mstfVec3, arcPts)
	radii := make([]float64, arcPts)
	startAng := -0.35 * math.Pi
	endAng := 1.42 * math.Pi
	for i := range arcPts {
		t := float64(i) / float64(arcPts-1)
		ang := startAng + t*(endAng-startAng)
		centers[i] = mstfVec3{
			moonCenter.x + moonR*math.Cos(ang),
			moonCenter.y + moonR*math.Sin(ang),
			0,
		}
		// Thick crescent belly in the middle, tapering to sharp lunar horns at both tips.
		bell := math.Sin(t * math.Pi)
		radii[i] = L * (0.0022 + 0.0165*math.Pow(bell, 0.85))
	}
	mstfAddSweptTube(&b.metal, centers, radii, 12, true, true)

	// Short connecting stem from collar to crescent belly.
	mstfAddTaperedSpike(&b.metal, mstfVec3{0, yCollar + 0.035*L, 0}, mstfVec3{0, moonCenter.y - moonR*0.92, 0}, rShaft*1.0, rShaft*0.75, 12)

	// Suspended glowing lunar orb + 6-point star spikes floating inside the crescent hollow.
	starCenter := mstfVec3{0.018 * L, 0.448 * L, 0}
	mstfAddUVSphere(&b.gem, starCenter, L*0.026, L*0.026, L*0.026, 12, 16)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		dir := mstfVec3{math.Cos(ang), math.Sin(ang), 0}
		spikeLen := 0.044 * L
		if i%2 == 1 {
			spikeLen = 0.032 * L
		}
		mstfAddTaperedSpike(&b.gem,
			starCenter.Add(dir.Scale(L*0.016)),
			starCenter.Add(dir.Scale(spikeLen)),
			L*0.0085, 0, 4)
	}
	// Subtle front/back star facets.
	mstfAddFacetedCrystal(&b.gem, starCenter, L*0.020, L*0.020, L*0.032, 6, 0.18, 0.04, rng)
}

// mstfBuildScepter builds a compact one-handed royal/battlemage wand-scepter with fluted grip,
// stepped collar flanges, 6-prong crown, and faceted gem.
func mstfBuildScepter(b *mstfBuffers, L float64, rng *mstfRNG) {
	rGrip := L * 0.032
	yBot := -0.36 * L

	// Core scepter body.
	mstfAddLathe(&b.shaft, []mstfProfilePt{
		{yBot + 0.09*L, rGrip * 0.85},
		{-0.16 * L, rGrip * 0.96},
		{0.16 * L, rGrip * 1.00},
		{0.26 * L, rGrip * 1.15},
	}, 20, 0.06, 10, 0, true, true)

	// Fluted ergonomic grip centered at Y = 0.
	mstfAddLathe(&b.grip, []mstfProfilePt{
		{-0.165 * L, rGrip * 1.02},
		{-0.145 * L, rGrip * 1.18},
		{0.000 * L, rGrip * 1.24},
		{0.145 * L, rGrip * 1.18},
		{0.165 * L, rGrip * 1.02},
	}, 20, 0.05, 12, 2.5, true, true)

	// Royal pommel cap at bottom (Y < 0).
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{yBot, rGrip * 0.25},
		{yBot + 0.028*L, rGrip * 1.25},
		{yBot + 0.065*L, rGrip * 1.38},
		{yBot + 0.095*L, rGrip * 0.92},
	}, 20, 0, 0, 0, true, true)

	// Stepped royal collar flanges above grip.
	mstfAddTorus(&b.metal, mstfVec3{0, -0.162 * L, 0}, rGrip*1.24, rGrip*0.22, 22, 8, false)
	mstfAddTorus(&b.metal, mstfVec3{0, 0.162 * L, 0}, rGrip*1.24, rGrip*0.22, 22, 8, false)
	mstfAddLathe(&b.metal, []mstfProfilePt{
		{0.21 * L, rGrip * 1.12},
		{0.23 * L, rGrip * 1.85},
		{0.255 * L, rGrip * 1.35},
		{0.285 * L, rGrip * 2.15},
		{0.315 * L, rGrip * 1.48},
		{0.345 * L, rGrip * 2.35},
		{0.365 * L, rGrip * 1.85},
	}, 24, 0, 0, 0, true, true)

	// 6 metallic royal crown prongs cradling the gem.
	const prongs = 6
	const segs = 12
	for p := range prongs {
		ang := float64(p) * 2.0 * math.Pi / float64(prongs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		centers := make([]mstfVec3, segs)
		radii := make([]float64, segs)
		for i := range segs {
			t := float64(i) / float64(segs-1)
			rad := rGrip*1.75 + L*0.055*math.Sin(t*math.Pi*0.85)
			y := 0.355*L + t*(0.205*L)
			centers[i] = mstfVec3{rad * ca, y, rad * sa}
			radii[i] = rGrip * (0.42*(1-t) + 0.14*t)
		}
		mstfAddSweptTube(&b.metal, centers, radii, 8, true, true)
	}

	// Faceted royal crown gem + small finial tip reaching +0.64L.
	mstfAddFacetedCrystal(&b.gem, mstfVec3{0, 0.485 * L, 0}, L*0.072, L*0.115, L*0.072, 8, 0.34, 0.06, rng)
	mstfAddFacetedCrystal(&b.gem, mstfVec3{0, 0.610 * L, 0}, L*0.022, L*0.032, L*0.022, 6, 0.15, 0.05, rng)
}

// BuildMeshStaff procedurally generates a grip-centered RPG caster staff or scepter scene.
func BuildMeshStaff(opts MeshStaffOptions) (*scenemodel.Built, MeshStaffReport, error) {
	cfg, err := mstfNormalizeOptions(opts)
	if err != nil {
		return nil, MeshStaffReport{}, err
	}

	rng := mstfNewRNG(cfg.seed)
	var bufs mstfBuffers

	switch cfg.style {
	case MeshStaffArcane:
		mstfBuildArcane(&bufs, cfg.length, rng)
	case MeshStaffDruid:
		mstfBuildDruid(&bufs, cfg.length, rng)
	case MeshStaffCleric:
		mstfBuildCleric(&bufs, cfg.length, rng)
	case MeshStaffCrescent:
		mstfBuildCrescent(&bufs, cfg.length, rng)
	case MeshStaffScepter:
		mstfBuildScepter(&bufs, cfg.length, rng)
	default:
		return nil, MeshStaffReport{}, fmt.Errorf("gen mesh staff: unsupported style %q", cfg.style)
	}

	gemEmissive := math3d.Vec3{}
	if cfg.glow {
		gemEmissive = math3d.Vec3{
			X: cfg.gemLin[0] * mstfEmissiveGain,
			Y: cfg.gemLin[1] * mstfEmissiveGain,
			Z: cfg.gemLin[2] * mstfEmissiveGain,
		}
	}

	type mstfSlot struct {
		name      string
		buf       *mstfBuf
		baseColor math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	slots := []mstfSlot{
		{
			name:      "staff_shaft",
			buf:       &bufs.shaft,
			baseColor: math3d.Vec4{X: cfg.shaftLin[0], Y: cfg.shaftLin[1], Z: cfg.shaftLin[2], W: 1},
			metallic:  cfg.palette.shaftMet,
			roughness: cfg.palette.shaftRgh,
		},
		{
			name:      "staff_grip",
			buf:       &bufs.grip,
			baseColor: math3d.Vec4{X: cfg.gripLin[0], Y: cfg.gripLin[1], Z: cfg.gripLin[2], W: 1},
			metallic:  0.0,
			roughness: 0.82,
		},
		{
			name:      "staff_metal",
			buf:       &bufs.metal,
			baseColor: math3d.Vec4{X: cfg.metalLin[0], Y: cfg.metalLin[1], Z: cfg.metalLin[2], W: 1},
			metallic:  cfg.palette.metalMet,
			roughness: cfg.palette.metalRgh,
		},
		{
			name:      "staff_gem",
			buf:       &bufs.gem,
			baseColor: math3d.Vec4{X: cfg.gemLin[0], Y: cfg.gemLin[1], Z: cfg.gemLin[2], W: 1},
			metallic:  0.05,
			roughness: 0.12,
			emissive:  gemEmissive,
		},
	}

	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	var nextID uint32 = 1

	for _, sl := range slots {
		if len(sl.buf.positions) == 0 || len(sl.buf.indices) == 0 {
			continue
		}
		for _, p := range sl.buf.positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.buf.positions,
			Normals:   sl.buf.normals,
			UVs:       sl.buf.uvs,
			Indices:   sl.buf.indices,
		})
		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.baseColor,
			Metallic:  sl.metallic,
			Roughness: sl.roughness,
			Emissive:  sl.emissive,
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

	if len(parts) == 0 {
		return nil, MeshStaffReport{}, fmt.Errorf("gen mesh staff: style %q produced no geometry", cfg.style)
	}

	nodeName := "mesh_staff_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshStaffReport{}, err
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

	report := MeshStaffReport{
		Style:     cfg.style,
		Length:    bounds.Max[1] - bounds.Min[1],
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Meshes:    len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		Bounds:    bounds,
		MinY:      bounds.Min[1],
		MaxY:      bounds.Max[1],
	}
	return built, report, nil
}

// WriteMeshStaffGLB generates a procedural caster staff or scepter and writes it as a binary glTF (.glb) file.
func WriteMeshStaffGLB(outPath string, opts MeshStaffOptions) (MeshStaffReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshStaffReport{}, fmt.Errorf("gen mesh staff: output path is empty")
	}
	built, report, err := BuildMeshStaff(opts)
	if err != nil {
		return MeshStaffReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStaffReport{}, fmt.Errorf("gen mesh staff: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStaffReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshStaffReport{}, err
	}
	report.Output = outPath
	return report, nil
}
