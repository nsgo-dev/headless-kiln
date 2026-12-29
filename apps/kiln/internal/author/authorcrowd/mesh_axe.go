package authorcrowd

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshAxeStyle selects the procedural axe weapon archetype.
type MeshAxeStyle string

const (
	MeshAxeStyleBattleaxe MeshAxeStyle = "battleaxe"
	MeshAxeStyleGreataxe  MeshAxeStyle = "greataxe"
	MeshAxeStyleHatchet   MeshAxeStyle = "hatchet"
	MeshAxeStyleHalberd   MeshAxeStyle = "halberd"
	MeshAxeStyleSciFi     MeshAxeStyle = "scifi"
)

const (
	maxeDefaultBattleaxeLen = 0.95
	maxeDefaultGreataxeLen  = 1.55
	maxeDefaultHatchetLen   = 0.45
	maxeDefaultHalberdLen   = 2.10
	maxeDefaultSciFiLen     = 0.95

	maxeMinLength = 0.20
	maxeMaxLength = 4.00

	maxeDefaultHeadSize = 1.0
	maxeMinHeadSize     = 0.5
	maxeMaxHeadSize     = 2.0

	maxeDefaultBladeHex      = "#c4ccd4"
	maxeDefaultSciFiBladeHex = "#38d9ff"
	maxeDefaultHaftHex       = "#5e3c23"
	maxeDefaultSciFiHaftHex  = "#2b313a"
	maxeDefaultGripHex       = "#332015"
	maxeDefaultSciFiGripHex  = "#1e2229"
	maxeDefaultCollarHex     = "#484e56"
	maxeDefaultSciFiCollar   = "#343b46"

	maxeNormalEps = 1e-12
)

// MeshAxeStyles returns all supported axe styles in canonical order.
func MeshAxeStyles() []MeshAxeStyle {
	return []MeshAxeStyle{
		MeshAxeStyleBattleaxe,
		MeshAxeStyleGreataxe,
		MeshAxeStyleHatchet,
		MeshAxeStyleHalberd,
		MeshAxeStyleSciFi,
	}
}

// MeshAxeOptions configures BuildMeshAxe and WriteMeshAxeGLB.
type MeshAxeOptions struct {
	// Style chooses the weapon archetype (default "battleaxe").
	Style MeshAxeStyle
	// Length is the total weapon length in metres (0 uses the style default; explicit values must be in [0.2, 4.0]).
	Length float64
	// HeadSize scales the axe head height and width (range [0.5, 2.0], default 1.0).
	HeadSize float64
	// BladeColor is an optional #RRGGBB sRGB override for the blade (or emissive energy edge for scifi).
	BladeColor string
	// HaftColor is an optional #RRGGBB sRGB override for the shaft/haft.
	HaftColor string
	// GripColor is an optional #RRGGBB sRGB override for the grip wrap.
	GripColor string
	// Seed introduces deterministic subtle geometric variation.
	Seed int64
}

// DefaultMeshAxeOptions returns the default procedural axe generator options.
func DefaultMeshAxeOptions() MeshAxeOptions {
	return MeshAxeOptions{
		Style:    MeshAxeStyleBattleaxe,
		Length:   0,
		HeadSize: maxeDefaultHeadSize,
		Seed:     0,
	}
}

// MeshAxeBounds records the axis-aligned bounding box of a generated axe mesh.
type MeshAxeBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// MeshAxeReport summarizes a BuildMeshAxe or WriteMeshAxeGLB run.
type MeshAxeReport struct {
	Output        string        `json:"output,omitempty"`
	Style         MeshAxeStyle  `json:"style"`
	Length        float64       `json:"length"`
	HeadSize      float64       `json:"headSize"`
	Seed          int64         `json:"seed"`
	BladeColor    string        `json:"bladeColor"`
	HaftColor     string        `json:"haftColor"`
	GripColor     string        `json:"gripColor"`
	EmissiveBlade bool          `json:"emissiveBlade"`
	Vertices      int           `json:"vertices"`
	Triangles     int           `json:"triangles"`
	Materials     []string      `json:"materials"`
	Bounds        MeshAxeBounds `json:"bounds"`
	GripOrigin    [3]float64    `json:"gripOrigin"`
	Bytes         int           `json:"bytes,omitempty"`
}

type maxeNormalizedOpts struct {
	style      MeshAxeStyle
	length     float64
	headSize   float64
	seed       int64
	bladeHex   string
	haftHex    string
	gripHex    string
	bladeLin   [3]float32
	haftLin    [3]float32
	gripLin    [3]float32
	collarLin  [3]float32
	isEmissive bool
}

func maxeIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func maxeDefaultLengthForStyle(style MeshAxeStyle) float64 {
	switch style {
	case MeshAxeStyleGreataxe:
		return maxeDefaultGreataxeLen
	case MeshAxeStyleHatchet:
		return maxeDefaultHatchetLen
	case MeshAxeStyleHalberd:
		return maxeDefaultHalberdLen
	case MeshAxeStyleSciFi:
		return maxeDefaultSciFiLen
	default:
		return maxeDefaultBattleaxeLen
	}
}

func maxeParseColor(s, fallback string) (string, [3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh axe: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh axe: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	canonical := "#" + strings.ToLower(hexStr)
	return canonical, [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func maxeNormalizeOptions(opts MeshAxeOptions) (maxeNormalizedOpts, error) {
	styleRaw := strings.ToLower(strings.TrimSpace(string(opts.Style)))
	if styleRaw == "" {
		styleRaw = string(MeshAxeStyleBattleaxe)
	}
	style := MeshAxeStyle(styleRaw)
	switch style {
	case MeshAxeStyleBattleaxe, MeshAxeStyleGreataxe, MeshAxeStyleHatchet, MeshAxeStyleHalberd, MeshAxeStyleSciFi:
	default:
		return maxeNormalizedOpts{}, diag.Usagef("-style must be battleaxe, greataxe, hatchet, halberd, or scifi, got %q", opts.Style)
	}

	if !maxeIsFinite(opts.Length) || opts.Length < 0 {
		return maxeNormalizedOpts{}, fmt.Errorf("gen mesh axe: length must be finite and >= 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		length = maxeDefaultLengthForStyle(style)
	} else if length < maxeMinLength || length > maxeMaxLength {
		return maxeNormalizedOpts{}, fmt.Errorf("gen mesh axe: length must be in [%.2f, %.2f] or 0 for default, got %v", maxeMinLength, maxeMaxLength, opts.Length)
	}

	headSize := opts.HeadSize
	if headSize == 0 {
		headSize = maxeDefaultHeadSize
	}
	if !maxeIsFinite(headSize) || headSize < maxeMinHeadSize || headSize > maxeMaxHeadSize {
		return maxeNormalizedOpts{}, fmt.Errorf("gen mesh axe: head-size must be in [%.1f, %.1f], got %v", maxeMinHeadSize, maxeMaxHeadSize, opts.HeadSize)
	}

	bladeDef := maxeDefaultBladeHex
	haftDef := maxeDefaultHaftHex
	gripDef := maxeDefaultGripHex
	collarDef := maxeDefaultCollarHex
	if style == MeshAxeStyleSciFi {
		bladeDef = maxeDefaultSciFiBladeHex
		haftDef = maxeDefaultSciFiHaftHex
		gripDef = maxeDefaultSciFiGripHex
		collarDef = maxeDefaultSciFiCollar
	}

	bladeHex, bladeLin, err := maxeParseColor(opts.BladeColor, bladeDef)
	if err != nil {
		return maxeNormalizedOpts{}, diag.Usagef("-blade-color: %v", err)
	}
	haftHex, haftLin, err := maxeParseColor(opts.HaftColor, haftDef)
	if err != nil {
		return maxeNormalizedOpts{}, diag.Usagef("-haft-color: %v", err)
	}
	gripHex, gripLin, err := maxeParseColor(opts.GripColor, gripDef)
	if err != nil {
		return maxeNormalizedOpts{}, diag.Usagef("-grip-color: %v", err)
	}
	_, collarLin, err := maxeParseColor("", collarDef)
	if err != nil {
		return maxeNormalizedOpts{}, err
	}

	return maxeNormalizedOpts{
		style:      style,
		length:     length,
		headSize:   headSize,
		seed:       opts.Seed,
		bladeHex:   bladeHex,
		haftHex:    haftHex,
		gripHex:    gripHex,
		bladeLin:   bladeLin,
		haftLin:    haftLin,
		gripLin:    gripLin,
		collarLin:  collarLin,
		isEmissive: style == MeshAxeStyleSciFi,
	}, nil
}

// maxeRNG is a deterministic splitmix64 PRNG for subtle per-seed weapon variation.
type maxeRNG struct {
	state uint64
}

func maxeNewRNG(seed int64) *maxeRNG {
	return &maxeRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *maxeRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// signed returns a deterministic float64 in [-1, 1].
func (r *maxeRNG) Signed() float64 {
	const denom = float64(uint64(1) << 53)
	u := float64(r.NextUint64()>>11) / denom
	return u*2.0 - 1.0
}

type maxeVec3 struct {
	x, y, z float64
}

func maxeV(x, y, z float64) maxeVec3 { return maxeVec3{x: x, y: y, z: z} }

func (a maxeVec3) Add(b maxeVec3) maxeVec3 { return maxeVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a maxeVec3) Sub(b maxeVec3) maxeVec3 { return maxeVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a maxeVec3) Scale(s float64) maxeVec3 {
	return maxeVec3{a.x * s, a.y * s, a.z * s}
}

func (a maxeVec3) Dot(b maxeVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a maxeVec3) Cross(b maxeVec3) maxeVec3 {
	return maxeVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a maxeVec3) LenSq() float64 { return a.Dot(a) }

func (a maxeVec3) Normalize(fallback maxeVec3) maxeVec3 {
	ls := a.LenSq()
	if ls <= maxeNormalEps {
		return fallback
	}
	inv := 1.0 / math.Sqrt(ls)
	return maxeVec3{a.x * inv, a.y * inv, a.z * inv}
}

func (a maxeVec3) ToMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

type maxeMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *maxeMesh) AddVertex(p, n maxeVec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p.ToMath3d())
	m.nrm = append(m.nrm, n.Normalize(maxeV(0, 1, 0)).ToMath3d())
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

// addFlatQuad adds two triangles with a shared outward face normal oriented toward outwardHint.
func (m *maxeMesh) AddFlatQuad(p00, p10, p11, p01 maxeVec3, u0, u1, v0, v1 float64, outwardHint maxeVec3) {
	n := p10.Sub(p00).Cross(p01.Sub(p00))
	if n.LenSq() <= maxeNormalEps {
		n = p11.Sub(p10).Cross(p01.Sub(p10))
	}
	if n.LenSq() <= maxeNormalEps {
		return
	}
	n = n.Normalize(outwardHint)
	flip := false
	if outwardHint.LenSq() > maxeNormalEps && n.Dot(outwardHint) < 0 {
		n = n.Scale(-1)
		flip = true
	}
	i00 := m.AddVertex(p00, n, u0, v0)
	i10 := m.AddVertex(p10, n, u1, v0)
	i11 := m.AddVertex(p11, n, u1, v1)
	i01 := m.AddVertex(p01, n, u0, v1)
	if !flip {
		m.idx = append(m.idx, i00, i10, i11, i00, i11, i01)
	} else {
		m.idx = append(m.idx, i00, i11, i10, i00, i01, i11)
	}
}

// addFlatTri adds a single triangle oriented toward outwardHint.
func (m *maxeMesh) AddFlatTri(a, b, c maxeVec3, ua, va, ub, vb, uc, vc float64, outwardHint maxeVec3) {
	n := b.Sub(a).Cross(c.Sub(a))
	if n.LenSq() <= maxeNormalEps {
		return
	}
	n = n.Normalize(outwardHint)
	flip := false
	if outwardHint.LenSq() > maxeNormalEps && n.Dot(outwardHint) < 0 {
		n = n.Scale(-1)
		flip = true
	}
	ia := m.AddVertex(a, n, ua, va)
	ib := m.AddVertex(b, n, ub, vb)
	ic := m.AddVertex(c, n, uc, vc)
	if !flip {
		m.idx = append(m.idx, ia, ib, ic)
	} else {
		m.idx = append(m.idx, ia, ic, ib)
	}
}

type maxeRingSpec struct {
	center maxeVec3
	rx     float64
	rz     float64
	tiltZ  float64 // optional rotation around Z axis in radians
}

// addLoft builds a tubular loft along vertical rings with outward normals and optional end caps.
func (m *maxeMesh) AddLoft(rings []maxeRingSpec, sides int, smooth bool, capBottom, capTop bool) {
	if len(rings) < 2 || sides < 3 {
		return
	}
	pts := make([][]maxeVec3, len(rings))
	vCoord := make([]float64, len(rings))
	for r, spec := range rings {
		if r > 0 {
			vCoord[r] = vCoord[r-1] + math.Sqrt(spec.center.Sub(rings[r-1].center).LenSq())
		}
		ring := make([]maxeVec3, sides)
		cosT, sinT := math.Cos(spec.tiltZ), math.Sin(spec.tiltZ)
		for i := range sides {
			ang := 2.0 * math.Pi * float64(i) / float64(sides)
			lx := spec.rx * math.Cos(ang)
			lz := spec.rz * math.Sin(ang)
			wx := spec.center.x + lx*cosT
			wy := spec.center.y + lx*sinT
			wz := spec.center.z + lz
			ring[i] = maxeV(wx, wy, wz)
		}
		pts[r] = ring
	}

	vScale := vCoord[len(vCoord)-1]
	if vScale <= 1e-6 {
		vScale = 1.0
	}

	if smooth {
		// Smooth-shaded cylindrical loft with duplicated seam column for clean UVs.
		cols := sides + 1
		base := uint32(len(m.pos))
		for r, spec := range rings {
			v := vCoord[r] / vScale
			for i := range cols {
				idx := i % sides
				p := pts[r][idx]
				radial := p.Sub(spec.center)
				// Approximate slope normal along the loft tangent.
				var tang maxeVec3
				if r == 0 {
					tang = pts[1][idx].Sub(p)
				} else if r == len(rings)-1 {
					tang = p.Sub(pts[r-1][idx])
				} else {
					tang = pts[r+1][idx].Sub(pts[r-1][idx])
				}
				circ := pts[r][(idx+1)%sides].Sub(pts[r][(idx+sides-1)%sides])
				n := tang.Cross(circ)
				if n.Dot(radial) < 0 {
					n = n.Scale(-1)
				}
				if n.LenSq() <= maxeNormalEps {
					n = radial
				}
				u := float64(i) / float64(sides)
				m.AddVertex(p, n, u, v)
			}
		}
		for r := range len(rings) - 1 {
			row0 := base + uint32(r*cols)
			row1 := base + uint32((r+1)*cols)
			for i := range sides {
				a := row0 + uint32(i)
				b := row0 + uint32(i+1)
				c := row1 + uint32(i+1)
				d := row1 + uint32(i)
				// Verify outward winding against radial direction of first ring vertex.
				pa := pts[r][i]
				pb := pts[r][(i+1)%sides]
				pd := pts[r+1][i]
				fn := pb.Sub(pa).Cross(pd.Sub(pa))
				rad := pa.Sub(rings[r].center)
				if fn.Dot(rad) >= 0 {
					m.idx = append(m.idx, a, b, c, a, c, d)
				} else {
					m.idx = append(m.idx, a, c, b, a, d, c)
				}
			}
		}
	} else {
		for r := range len(rings) - 1 {
			v0 := vCoord[r] / vScale
			v1 := vCoord[r+1] / vScale
			cMid := rings[r].center.Add(rings[r+1].center).Scale(0.5)
			for i := range sides {
				j := (i + 1) % sides
				p00 := pts[r][i]
				p10 := pts[r][j]
				p11 := pts[r+1][j]
				p01 := pts[r+1][i]
				faceCenter := p00.Add(p10).Add(p11).Add(p01).Scale(0.25)
				hint := faceCenter.Sub(cMid)
				u0 := float64(i) / float64(sides)
				u1 := float64(i+1) / float64(sides)
				m.AddFlatQuad(p00, p10, p11, p01, u0, u1, v0, v1, hint)
			}
		}
	}

	if capBottom {
		c := rings[0].center
		hint := rings[0].center.Sub(rings[1].center).Normalize(maxeV(0, -1, 0))
		for i := range sides {
			j := (i + 1) % sides
			m.AddFlatTri(c, pts[0][j], pts[0][i], 0.5, 0.5, 1, 0.5, 0.5, 1, hint)
		}
	}
	if capTop {
		last := len(rings) - 1
		c := rings[last].center
		hint := rings[last].center.Sub(rings[last-1].center).Normalize(maxeV(0, 1, 0))
		for i := range sides {
			j := (i + 1) % sides
			m.AddFlatTri(c, pts[last][i], pts[last][j], 0.5, 0.5, 1, 0.5, 0.5, 1, hint)
		}
	}
}

// addBox adds an axis-aligned or slightly tapered chamfered box with outward normals and UVs.
func (m *maxeMesh) AddBox(cx, cy, cz, hx, hy, hz float64) {
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	// +X
	m.AddFlatQuad(maxeV(x1, y0, z1), maxeV(x1, y0, z0), maxeV(x1, y1, z0), maxeV(x1, y1, z1), 0, 1, 0, 1, maxeV(1, 0, 0))
	// -X
	m.AddFlatQuad(maxeV(x0, y0, z0), maxeV(x0, y0, z1), maxeV(x0, y1, z1), maxeV(x0, y1, z0), 0, 1, 0, 1, maxeV(-1, 0, 0))
	// +Y
	m.AddFlatQuad(maxeV(x0, y1, z1), maxeV(x1, y1, z1), maxeV(x1, y1, z0), maxeV(x0, y1, z0), 0, 1, 0, 1, maxeV(0, 1, 0))
	// -Y
	m.AddFlatQuad(maxeV(x0, y0, z0), maxeV(x1, y0, z0), maxeV(x1, y0, z1), maxeV(x0, y0, z1), 0, 1, 0, 1, maxeV(0, -1, 0))
	// +Z
	m.AddFlatQuad(maxeV(x0, y0, z1), maxeV(x1, y0, z1), maxeV(x1, y1, z1), maxeV(x0, y1, z1), 0, 1, 0, 1, maxeV(0, 0, 1))
	// -Z
	m.AddFlatQuad(maxeV(x1, y0, z0), maxeV(x0, y0, z0), maxeV(x0, y1, z0), maxeV(x1, y1, z0), 0, 1, 0, 1, maxeV(0, 0, -1))
}

// addTaperedSpike adds a multi-sided tapered spike from baseCenter to tip.
func (m *maxeMesh) addTaperedSpike(baseCenter, tip maxeVec3, rx, rz float64, sides int) {
	axis := tip.Sub(baseCenter)
	length := math.Sqrt(axis.LenSq())
	if length <= 1e-6 || sides < 3 {
		return
	}
	dir := axis.Scale(1.0 / length)
	up := maxeV(0, 1, 0)
	if math.Abs(dir.Dot(up)) > 0.95 {
		up = maxeV(1, 0, 0)
	}
	uAxis := dir.Cross(up).Normalize(maxeV(0, 0, 1))
	vAxis := uAxis.Cross(dir).Normalize(maxeV(1, 0, 0))

	ring := make([]maxeVec3, sides)
	for i := range sides {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		p := baseCenter.Add(vAxis.Scale(rx * math.Cos(ang))).Add(uAxis.Scale(rz * math.Sin(ang)))
		ring[i] = p
	}
	mid := baseCenter.Add(tip).Scale(0.5)
	for i := range sides {
		j := (i + 1) % sides
		faceCenter := ring[i].Add(ring[j]).Add(tip).Scale(1.0 / 3.0)
		hint := faceCenter.Sub(mid)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddFlatTri(ring[i], ring[j], tip, u0, 0, u1, 0, 0.5*(u0+u1), 1, hint)
	}
	capHint := dir.Scale(-1)
	for i := range sides {
		j := (i + 1) % sides
		m.AddFlatTri(baseCenter, ring[j], ring[i], 0.5, 0.5, 1, 0.5, 0.5, 1, capHint)
	}
}

// addTorusRing adds a torus ring lying in the XY plane around center (used for greataxe iron pommel ring).
func (m *maxeMesh) AddTorusRing(center maxeVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	pts := make([][]maxeVec3, majSegs)
	ringCenters := make([]maxeVec3, majSegs)
	for i := range majSegs {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rc := center.Add(maxeV(majorR*ct, majorR*st, 0))
		ringCenters[i] = rc
		ring := make([]maxeVec3, minSegs)
		for j := range minSegs {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			ring[j] = maxeV(
				rc.x+minorR*cp*ct,
				rc.y+minorR*cp*st,
				rc.z+minorR*sp,
			)
		}
		pts[i] = ring
	}
	for i := range majSegs {
		in := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		rcMid := ringCenters[i].Add(ringCenters[in]).Scale(0.5)
		for j := range minSegs {
			jn := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			p00 := pts[i][j]
			p10 := pts[in][j]
			p11 := pts[in][jn]
			p01 := pts[i][jn]
			fc := p00.Add(p10).Add(p11).Add(p01).Scale(0.25)
			m.AddFlatQuad(p00, p10, p11, p01, u0, u1, v0, v1, fc.Sub(rcMid))
		}
	}
}

// maxeBladeSlice defines one horizontal cross-section of a curved axe blade from socket root to cutting edge.
type maxeBladeSlice struct {
	rootX, rootY float64
	midX, midY   float64
	edgeX, edgeY float64
	halfZRoot    float64
	halfZMid     float64
	halfZEdge    float64
}

// addCurvedBlade builds a beveled curved wedge blade on side (+1 for +X, -1 for -X) with crisp metallic bevel facets.
func (m *maxeMesh) addCurvedBlade(slices []maxeBladeSlice, side float64) {
	if len(slices) < 2 {
		return
	}
	// Each slice has 6 profile vertices around the cross-section:
	// 0: root +Z, 1: mid +Z, 2: edge +Z, 3: edge -Z, 4: mid -Z, 5: root -Z
	prof := make([][6]maxeVec3, len(slices))
	centers := make([]maxeVec3, len(slices))
	for i, sl := range slices {
		rX := sl.rootX * side
		mX := sl.midX * side
		eX := sl.edgeX * side
		prof[i] = [6]maxeVec3{
			maxeV(rX, sl.rootY, sl.halfZRoot),
			maxeV(mX, sl.midY, sl.halfZMid),
			maxeV(eX, sl.edgeY, sl.halfZEdge),
			maxeV(eX, sl.edgeY, -sl.halfZEdge),
			maxeV(mX, sl.midY, -sl.halfZMid),
			maxeV(rX, sl.rootY, -sl.halfZRoot),
		}
		centers[i] = maxeV((rX+mX+eX)/3.0, (sl.rootY+sl.midY+sl.edgeY)/3.0, 0)
	}

	uStops := [7]float64{0.0, 0.35, 0.50, 0.52, 0.67, 0.98, 1.0}
	for i := range len(slices) - 1 {
		v0 := float64(i) / float64(len(slices)-1)
		v1 := float64(i+1) / float64(len(slices)-1)
		cMid := centers[i].Add(centers[i+1]).Scale(0.5)
		for k := range 6 {
			kn := (k + 1) % 6
			p00 := prof[i][k]
			p10 := prof[i][kn]
			p11 := prof[i+1][kn]
			p01 := prof[i+1][k]
			fc := p00.Add(p10).Add(p11).Add(p01).Scale(0.25)
			hint := fc.Sub(cMid)
			// Strengthen outward hint for the cutting edge and root spine.
			if k == 2 {
				hint = maxeV(side, 0, 0)
			} else if k == 5 {
				hint = maxeV(-side, 0, 0)
			}
			m.AddFlatQuad(p00, p10, p11, p01, uStops[k], uStops[k+1], v0, v1, hint)
		}
	}

	// Cap bottom (slice 0) and top (last slice) cleanly.
	capSlice := func(idx int, hint maxeVec3) {
		p := prof[idx]
		// Root-to-mid quad and mid-to-edge quad on the end cap.
		m.AddFlatQuad(p[0], p[1], p[4], p[5], 0, 0.7, 0, 1, hint)
		m.AddFlatQuad(p[1], p[2], p[3], p[4], 0.7, 1.0, 0, 1, hint)
	}
	botHint := centers[0].Sub(centers[1]).Normalize(maxeV(0, -1, 0))
	capSlice(0, botHint)
	last := len(slices) - 1
	topHint := centers[last].Sub(centers[last-1]).Normalize(maxeV(0, 1, 0))
	capSlice(last, topHint)
}

// addLeatherGrip builds a ribbed leather wrap centered around Y = 0 along curveX(y).
func (m *maxeMesh) addLeatherGrip(yStart, yEnd, rx, rz float64, curveX func(float64) float64, wraps, sides int) {
	if wraps < 2 {
		wraps = 2
	}
	rings := make([]maxeRingSpec, 0, wraps*2+2)
	steps := wraps * 2
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := yStart + t*(yEnd-yStart)
		ridge := 1.0
		if i > 0 && i < steps {
			if i%2 == 1 {
				ridge = 1.09
			} else {
				ridge = 0.98
			}
		}
		rings = append(rings, maxeRingSpec{
			center: maxeV(curveX(y), y, 0),
			rx:     rx * ridge,
			rz:     rz * ridge,
		})
	}
	m.AddLoft(rings, sides, true, true, true)
}

type maxePartSet struct {
	blade  maxeMesh
	collar maxeMesh
	haft   maxeMesh
	grip   maxeMesh
}

func maxeBuildBattleaxe(cfg maxeNormalizedOpts, rng *maxeRNG, parts *maxePartSet) {
	L := cfg.length
	hs := cfg.headSize
	flareVar := 1.0 + 0.05*rng.Signed()
	beardVar := 1.0 + 0.06*rng.Signed()

	yBot := -0.28 * L
	yTop := 0.72 * L
	yHeadCenter := 0.54 * L

	shaftRX := 0.017 * L * (0.95 / math.Max(0.4, L*0.95+0.05))
	shaftRX = math.Max(0.014, math.Min(0.026, 0.018*math.Pow(L, 0.65)))
	shaftRZ := shaftRX * 0.78

	zeroCurve := func(float64) float64 { return 0 }

	// Hardwood haft with ergonomic grip swell and head taper.
	haftRings := []maxeRingSpec{
		{center: maxeV(0, yBot+0.03*L, 0), rx: shaftRX * 1.10, rz: shaftRZ * 1.05},
		{center: maxeV(0, -0.16*L, 0), rx: shaftRX * 0.95, rz: shaftRZ * 0.95},
		{center: maxeV(0, 0.0, 0), rx: shaftRX * 1.05, rz: shaftRZ * 1.02},
		{center: maxeV(0, 0.16*L, 0), rx: shaftRX * 0.96, rz: shaftRZ * 0.96},
		{center: maxeV(0, 0.36*L, 0), rx: shaftRX * 1.04, rz: shaftRZ * 1.00},
		{center: maxeV(0, yTop-0.04*L, 0), rx: shaftRX * 1.18, rz: shaftRZ * 1.08},
	}
	parts.haft.AddLoft(haftRings, 12, true, true, true)

	// Leather-wrapped grip centered at Y = 0.
	gripHalf := 0.14 * L
	parts.grip.addLeatherGrip(-gripHalf, gripHalf, shaftRX*1.12, shaftRZ*1.10, zeroCurve, 9, 12)

	// Upper and lower grip ferrules.
	ferruleH := 0.018 * L
	for _, fy := range []float64{-gripHalf - ferruleH*0.5, gripHalf + ferruleH*0.5} {
		parts.collar.AddLoft([]maxeRingSpec{
			{center: maxeV(0, fy-ferruleH*0.5, 0), rx: shaftRX * 1.24, rz: shaftRZ * 1.20},
			{center: maxeV(0, fy, 0), rx: shaftRX * 1.32, rz: shaftRZ * 1.28},
			{center: maxeV(0, fy+ferruleH*0.5, 0), rx: shaftRX * 1.24, rz: shaftRZ * 1.20},
		}, 12, false, true, true)
	}

	// Forged iron pommel cap at yBot.
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, yBot, 0), rx: shaftRX * 0.45, rz: shaftRZ * 0.45},
		{center: maxeV(0, yBot+0.015*L, 0), rx: shaftRX * 1.42, rz: shaftRZ * 1.36},
		{center: maxeV(0, yBot+0.045*L, 0), rx: shaftRX * 1.22, rz: shaftRZ * 1.18},
	}, 12, false, true, true)

	// Heavy socket collar wrapping the head mount.
	sockBot := yHeadCenter - 0.10*L*hs
	sockTop := yTop - 0.015*L
	if sockTop <= sockBot+0.05*L {
		sockTop = sockBot + 0.08*L
	}
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, sockBot-0.04*L, 0), rx: shaftRX * 1.25, rz: shaftRZ * 1.20},
		{center: maxeV(0, sockBot, 0), rx: shaftRX * 1.55, rz: shaftRZ * 1.45},
		{center: maxeV(0, yHeadCenter, 0), rx: shaftRX * 1.65, rz: shaftRZ * 1.55},
		{center: maxeV(0, sockTop, 0), rx: shaftRX * 1.48, rz: shaftRZ * 1.38},
		{center: maxeV(0, yTop, 0), rx: shaftRX * 0.55, rz: shaftRZ * 0.55},
	}, 12, false, true, true)

	// Bearded crescent battleaxe blade on +X.
	const segs = 14
	bladeReach := 0.23 * L * hs * flareVar
	bladeHalfH := 0.14 * L * hs
	beardDrop := 0.07 * L * hs * beardVar
	slices := make([]maxeBladeSlice, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs) // 0 = bottom beard toe, 1 = upper horn
		u := t*2.0 - 1.0                // -1 .. +1
		// Crescent arc curves outward at center and flares slightly at tips.
		arcX := bladeReach * (0.82 + 0.18*math.Cos(u*math.Pi*0.5))
		// Lower beard extends further downward than the socket root.
		edgeY := yHeadCenter + u*bladeHalfH - (1.0-t)*(1.0-t)*beardDrop
		rootY := yHeadCenter + u*(0.065*L*hs)
		midX := shaftRX*1.2 + (arcX-shaftRX*1.2)*0.74
		midY := rootY + (edgeY-rootY)*0.76
		rootZ := shaftRZ * 1.15 * (1.0 - 0.25*u*u)
		midZ := shaftRZ * 0.42 * (1.0 - 0.15*u*u)
		slices[i] = maxeBladeSlice{
			rootX:     shaftRX * 1.10,
			rootY:     rootY,
			midX:      midX,
			midY:      midY,
			edgeX:     arcX,
			edgeY:     edgeY,
			halfZRoot: rootZ,
			halfZMid:  midZ,
			halfZEdge: 0.0012,
		}
	}
	parts.blade.addCurvedBlade(slices, 1.0)

	// Rear armor-piercing counter-spike on -X.
	spikeBase := maxeV(-shaftRX*1.45, yHeadCenter+0.01*L*hs, 0)
	spikeTip := maxeV(-shaftRX*1.45-0.11*L*hs, yHeadCenter+0.025*L*hs, 0)
	parts.collar.addTaperedSpike(spikeBase, spikeTip, 0.018*L*hs, 0.012*L*hs, 4)
}

func maxeBuildGreataxe(cfg maxeNormalizedOpts, rng *maxeRNG, parts *maxePartSet) {
	L := cfg.length
	hs := cfg.headSize
	sweepVar := 1.0 + 0.05*rng.Signed()

	yBot := -0.34 * L
	yTop := 0.66 * L
	yHeadCenter := 0.44 * L

	shaftRX := math.Max(0.018, math.Min(0.032, 0.020*math.Pow(L, 0.65)))
	shaftRZ := shaftRX * 0.86
	zeroCurve := func(float64) float64 { return 0 }

	// Heavy two-handed shaft.
	ringR := 0.028 * L
	pommelBaseY := yBot + ringR*1.65
	parts.haft.AddLoft([]maxeRingSpec{
		{center: maxeV(0, pommelBaseY, 0), rx: shaftRX * 1.06, rz: shaftRZ * 1.04},
		{center: maxeV(0, -0.18*L, 0), rx: shaftRX * 0.98, rz: shaftRZ * 0.98},
		{center: maxeV(0, 0.0, 0), rx: shaftRX * 1.04, rz: shaftRZ * 1.02},
		{center: maxeV(0, 0.22*L, 0), rx: shaftRX * 1.02, rz: shaftRZ * 1.00},
		{center: maxeV(0, yHeadCenter+0.11*L*hs, 0), rx: shaftRX * 1.24, rz: shaftRZ * 1.15},
	}, 12, true, true, true)

	// Long two-handed leather grip centered at Y = 0.
	gripHalf := 0.19 * L
	parts.grip.addLeatherGrip(-gripHalf, gripHalf, shaftRX*1.12, shaftRZ*1.10, zeroCurve, 13, 12)

	// Heavy iron grip ferrules + mid-shaft reinforcing band.
	bandH := 0.020 * L
	for _, by := range []float64{-gripHalf - bandH*0.5, gripHalf + bandH*0.5, 0.28 * L} {
		parts.collar.AddLoft([]maxeRingSpec{
			{center: maxeV(0, by-bandH*0.5, 0), rx: shaftRX * 1.28, rz: shaftRZ * 1.24},
			{center: maxeV(0, by, 0), rx: shaftRX * 1.40, rz: shaftRZ * 1.35},
			{center: maxeV(0, by+bandH*0.5, 0), rx: shaftRX * 1.28, rz: shaftRZ * 1.24},
		}, 12, false, true, true)
	}

	// Iron-ringed pommel: forged cap + bottom iron torus ring reaching yBot.
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, pommelBaseY-0.025*L, 0), rx: shaftRX * 0.90, rz: shaftRZ * 0.90},
		{center: maxeV(0, pommelBaseY, 0), rx: shaftRX * 1.55, rz: shaftRZ * 1.45},
		{center: maxeV(0, pommelBaseY+0.03*L, 0), rx: shaftRX * 1.25, rz: shaftRZ * 1.20},
	}, 12, false, true, true)
	minorR := ringR * 0.26
	parts.collar.AddTorusRing(maxeV(0, yBot+ringR+minorR, 0), ringR-minorR, minorR, 16, 8)

	// Central double-bit socket collar.
	sockBot := yHeadCenter - 0.11*L*hs
	sockTop := yHeadCenter + 0.11*L*hs
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, sockBot-0.03*L, 0), rx: shaftRX * 1.32, rz: shaftRZ * 1.28},
		{center: maxeV(0, sockBot, 0), rx: shaftRX * 1.75, rz: shaftRZ * 1.65},
		{center: maxeV(0, yHeadCenter, 0), rx: shaftRX * 1.88, rz: shaftRZ * 1.75},
		{center: maxeV(0, sockTop, 0), rx: shaftRX * 1.62, rz: shaftRZ * 1.52},
	}, 12, false, true, true)

	// Central spine finial spear-point crowning the top up to yTop.
	finialBase := maxeV(0, sockTop, 0)
	finialTip := maxeV(0, yTop, 0)
	parts.collar.addTaperedSpike(finialBase, finialTip, shaftRX*1.15, shaftRZ*0.95, 6)

	// Symmetrical twin sweeping double-bit curved blades on +X and -X.
	const segs = 16
	bladeReach := 0.21 * L * hs * sweepVar
	bladeHalfH := 0.165 * L * hs
	slices := make([]maxeBladeSlice, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := t*2.0 - 1.0
		// Sweeping hourglass-to-crescent double-bit silhouette.
		arcX := bladeReach * (0.76 + 0.24*math.Cos(u*math.Pi*0.48))
		edgeY := yHeadCenter + u*bladeHalfH
		rootY := yHeadCenter + u*(0.075*L*hs)
		midX := shaftRX*1.35 + (arcX-shaftRX*1.35)*0.72
		midY := rootY + (edgeY-rootY)*0.75
		rootZ := shaftRZ * 1.25 * (1.0 - 0.22*u*u)
		midZ := shaftRZ * 0.45 * (1.0 - 0.18*u*u)
		slices[i] = maxeBladeSlice{
			rootX:     shaftRX * 1.25,
			rootY:     rootY,
			midX:      midX,
			midY:      midY,
			edgeX:     arcX,
			edgeY:     edgeY,
			halfZRoot: rootZ,
			halfZMid:  midZ,
			halfZEdge: 0.0014,
		}
	}
	parts.blade.addCurvedBlade(slices, 1.0)
	parts.blade.addCurvedBlade(slices, -1.0)
}

func maxeBuildHatchet(cfg maxeNormalizedOpts, rng *maxeRNG, parts *maxePartSet) {
	L := cfg.length
	hs := cfg.headSize
	curveAmp := (0.028 + 0.004*rng.Signed()) * L

	yBot := -0.30 * L
	yTop := 0.70 * L
	yHeadCenter := 0.56 * L

	shaftRX := math.Max(0.012, math.Min(0.024, 0.026*math.Pow(L, 0.75)))
	shaftRZ := shaftRX * 0.68

	// Gently curved ergonomic S-curve handle (curves slightly -X at grip swell, +X toward head, fawn's-foot butt).
	curveX := func(y float64) float64 {
		t := (y - yBot) / L // 0 .. 1
		return curveAmp * math.Sin((t-0.30)*math.Pi*1.35)
	}

	const haftSteps = 14
	haftRings := make([]maxeRingSpec, 0, haftSteps+1)
	for i := 0; i <= haftSteps; i++ {
		t := float64(i) / float64(haftSteps)
		y := yBot + t*(yTop-yBot)
		scaleX := 1.0
		scaleZ := 1.0
		if t < 0.12 {
			// Fawn's-foot flared butt.
			f := 1.0 - t/0.12
			scaleX = 1.0 + 0.42*f
			scaleZ = 1.0 + 0.15*f
		} else if t > 0.75 {
			// Head eye swell.
			f := (t - 0.75) / 0.25
			scaleX = 1.0 + 0.18*f
			scaleZ = 1.0 + 0.14*f
		}
		haftRings = append(haftRings, maxeRingSpec{
			center: maxeV(curveX(y), y, 0),
			rx:     shaftRX * scaleX,
			rz:     shaftRZ * scaleZ,
		})
	}
	parts.haft.AddLoft(haftRings, 12, true, true, true)

	// Compact leather grip wrap centered at Y = 0.
	parts.grip.addLeatherGrip(-0.15*L, 0.14*L, shaftRX*1.09, shaftRZ*1.09, curveX, 7, 12)

	// Wedge poll head housing (flat hammering poll on -X, eye around haft).
	headCX := curveX(yHeadCenter)
	pollBackX := headCX - 0.085*L*hs
	eyeFrontX := headCX + shaftRX*1.35
	pollHalfH := 0.082 * L * hs
	pollHalfZ := shaftRZ * 1.48

	parts.collar.AddBox(
		0.5*(pollBackX+eyeFrontX),
		yHeadCenter,
		0,
		0.5*(eyeFrontX-pollBackX),
		pollHalfH,
		pollHalfZ,
	)

	// Compact sturdy wedge cutting blade on +X.
	const segs = 10
	bladeReach := headCX + 0.24*L*hs
	bladeHalfH := 0.135 * L * hs
	slices := make([]maxeBladeSlice, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := t*2.0 - 1.0
		arcX := bladeReach - 0.018*L*hs*u*u
		edgeY := yHeadCenter + u*bladeHalfH - (1.0-t)*0.025*L*hs
		rootY := yHeadCenter + u*pollHalfH*0.92
		midX := eyeFrontX + (arcX-eyeFrontX)*0.68
		midY := rootY + (edgeY-rootY)*0.72
		slices[i] = maxeBladeSlice{
			rootX:     eyeFrontX - 0.002,
			rootY:     rootY,
			midX:      midX,
			midY:      midY,
			edgeX:     arcX,
			edgeY:     edgeY,
			halfZRoot: pollHalfZ * 0.92,
			halfZMid:  pollHalfZ * 0.42,
			halfZEdge: 0.0012,
		}
	}
	parts.blade.addCurvedBlade(slices, 1.0)
}

func maxeBuildHalberd(cfg maxeNormalizedOpts, rng *maxeRNG, parts *maxePartSet) {
	L := cfg.length
	hs := cfg.headSize
	flukeVar := 1.0 + 0.05*rng.Signed()

	yBot := -0.36 * L
	yTop := 0.64 * L
	yHeadCenter := 0.36 * L

	shaftRX := math.Max(0.015, math.Min(0.026, 0.013*math.Pow(L, 0.65)))
	shaftRZ := shaftRX * 0.94
	zeroCurve := func(float64) float64 { return 0 }

	// Tall octagonal polearm shaft (8 sides, flat-faceted for authentic octagonal polearm).
	parts.haft.AddLoft([]maxeRingSpec{
		{center: maxeV(0, yBot+0.03*L, 0), rx: shaftRX * 0.96, rz: shaftRZ * 0.96},
		{center: maxeV(0, -0.15*L, 0), rx: shaftRX, rz: shaftRZ},
		{center: maxeV(0, 0.15*L, 0), rx: shaftRX, rz: shaftRZ},
		{center: maxeV(0, yHeadCenter+0.07*L*hs, 0), rx: shaftRX * 1.12, rz: shaftRZ * 1.10},
	}, 8, false, true, true)

	// Leather grip wrap centered at Y = 0.
	gripHalf := 0.13 * L
	parts.grip.addLeatherGrip(-gripHalf, gripHalf, shaftRX*1.12, shaftRZ*1.12, zeroCurve, 10, 8)

	// Iron butt shoe at yBot and grip ferrules.
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, yBot, 0), rx: shaftRX * 0.35, rz: shaftRZ * 0.35},
		{center: maxeV(0, yBot+0.035*L, 0), rx: shaftRX * 1.18, rz: shaftRZ * 1.18},
		{center: maxeV(0, yBot+0.06*L, 0), rx: shaftRX * 1.08, rz: shaftRZ * 1.08},
	}, 8, false, true, true)
	ferruleH := 0.014 * L
	for _, fy := range []float64{-gripHalf - ferruleH*0.5, gripHalf + ferruleH*0.5} {
		parts.collar.AddLoft([]maxeRingSpec{
			{center: maxeV(0, fy-ferruleH*0.5, 0), rx: shaftRX * 1.22, rz: shaftRZ * 1.22},
			{center: maxeV(0, fy+ferruleH*0.5, 0), rx: shaftRX * 1.22, rz: shaftRZ * 1.22},
		}, 8, false, true, true)
	}

	// Forged socket collar + side langets.
	sockBot := yHeadCenter - 0.08*L*hs
	sockTop := yHeadCenter + 0.08*L*hs
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, sockBot-0.05*L, 0), rx: shaftRX * 1.18, rz: shaftRZ * 1.18},
		{center: maxeV(0, sockBot, 0), rx: shaftRX * 1.48, rz: shaftRZ * 1.44},
		{center: maxeV(0, yHeadCenter, 0), rx: shaftRX * 1.56, rz: shaftRZ * 1.50},
		{center: maxeV(0, sockTop, 0), rx: shaftRX * 1.42, rz: shaftRZ * 1.38},
	}, 8, false, true, true)

	// Tall top thrusting spear spike rising vertically to yTop.
	spikeBase := maxeV(0, sockTop, 0)
	spikeTip := maxeV(0, yTop, 0)
	parts.blade.addTaperedSpike(spikeBase, spikeTip, shaftRX*1.20*math.Sqrt(hs), shaftRZ*0.75*math.Sqrt(hs), 4)

	// Cleaving halberd axe blade on +X.
	const segs = 12
	bladeReach := 0.135 * L * hs
	bladeHalfH := 0.095 * L * hs
	slices := make([]maxeBladeSlice, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := t*2.0 - 1.0
		// Slightly canted cleaving edge.
		arcX := bladeReach * (0.86 + 0.14*math.Cos(u*math.Pi*0.5) + 0.08*u)
		edgeY := yHeadCenter + u*bladeHalfH
		rootY := yHeadCenter + u*(0.052*L*hs)
		midX := shaftRX*1.25 + (arcX-shaftRX*1.25)*0.72
		midY := rootY + (edgeY-rootY)*0.74
		slices[i] = maxeBladeSlice{
			rootX:     shaftRX * 1.20,
			rootY:     rootY,
			midX:      midX,
			midY:      midY,
			edgeX:     arcX,
			edgeY:     edgeY,
			halfZRoot: shaftRZ * 0.95,
			halfZMid:  shaftRZ * 0.36,
			halfZEdge: 0.0012,
		}
	}
	parts.blade.addCurvedBlade(slices, 1.0)

	// Rear armor-piercing fluke hook on -X (curved multi-segment loft tapering to a downward beak).
	const flukeSegs = 7
	flukeLen := 0.115 * L * hs * flukeVar
	flukeDrop := 0.048 * L * hs
	flukeRings := make([]maxeRingSpec, flukeSegs+1)
	for i := 0; i <= flukeSegs; i++ {
		t := float64(i) / float64(flukeSegs)
		fx := -shaftRX*1.25 - t*flukeLen
		fy := yHeadCenter + 0.015*L*hs - t*t*flukeDrop
		taper := math.Max(0.08, 1.0-0.92*t)
		flukeRings[i] = maxeRingSpec{
			center: maxeV(fx, fy, 0),
			rx:     0.014 * L * hs * taper,
			rz:     0.010 * L * hs * taper,
			tiltZ:  math.Pi * 0.5,
		}
	}
	parts.collar.AddLoft(flukeRings, 4, false, true, true)
}

func maxeBuildSciFi(cfg maxeNormalizedOpts, rng *maxeRNG, parts *maxePartSet) {
	L := cfg.length
	hs := cfg.headSize
	ventVar := 1.0 + 0.05*rng.Signed()

	yBot := -0.28 * L
	yTop := 0.72 * L
	yHeadCenter := 0.52 * L

	shaftRX := math.Max(0.015, math.Min(0.026, 0.019*math.Pow(L, 0.65)))
	shaftRZ := shaftRX * 0.82
	zeroCurve := func(float64) float64 { return 0 }

	// Angular chamfered hexagonal alloy shaft.
	parts.haft.AddLoft([]maxeRingSpec{
		{center: maxeV(0, yBot+0.03*L, 0), rx: shaftRX * 1.08, rz: shaftRZ * 1.05},
		{center: maxeV(0, -0.14*L, 0), rx: shaftRX, rz: shaftRZ},
		{center: maxeV(0, 0.16*L, 0), rx: shaftRX * 1.02, rz: shaftRZ * 1.00},
		{center: maxeV(0, 0.36*L, 0), rx: shaftRX * 1.14, rz: shaftRZ * 1.08},
		{center: maxeV(0, yTop-0.06*L, 0), rx: shaftRX * 1.24, rz: shaftRZ * 1.12},
	}, 6, false, true, true)

	// Tactical ribbed polymer grip centered at Y = 0.
	gripHalf := 0.14 * L
	parts.grip.addLeatherGrip(-gripHalf, gripHalf, shaftRX*1.14, shaftRZ*1.12, zeroCurve, 10, 6)

	// Angular pommel guard block at yBot.
	parts.collar.AddLoft([]maxeRingSpec{
		{center: maxeV(0, yBot, 0), rx: shaftRX * 0.75, rz: shaftRZ * 0.75},
		{center: maxeV(0, yBot+0.022*L, 0), rx: shaftRX * 1.48, rz: shaftRZ * 1.35},
		{center: maxeV(0, yBot+0.05*L, 0), rx: shaftRX * 1.25, rz: shaftRZ * 1.20},
	}, 6, false, true, true)

	// Chamfered armored head housing (emitter shroud + rear power-cell counterweight).
	housingHalfH := 0.115 * L * hs
	housingFrontX := shaftRX*1.2 + 0.095*L*hs*ventVar
	housingBackX := -shaftRX*1.2 - 0.075*L*hs
	housingHalfZ := shaftRZ * 1.55

	// Main armored core block.
	parts.collar.AddBox(
		0.5*(housingBackX+housingFrontX),
		yHeadCenter,
		0,
		0.5*(housingFrontX-housingBackX),
		housingHalfH*0.78,
		housingHalfZ,
	)
	// Upper & lower chamfered armor plates.
	parts.collar.AddBox(
		0.5*(housingBackX*0.8+housingFrontX*0.92),
		yHeadCenter+housingHalfH*0.86,
		0,
		0.5*(housingFrontX*0.92-housingBackX*0.8),
		housingHalfH*0.20,
		housingHalfZ*0.76,
	)
	parts.collar.AddBox(
		0.5*(housingBackX*0.8+housingFrontX*0.92),
		yHeadCenter-housingHalfH*0.86,
		0,
		0.5*(housingFrontX*0.92-housingBackX*0.8),
		housingHalfH*0.20,
		housingHalfZ*0.76,
	)
	// Top angular emitter fin reaching yTop.
	parts.collar.addTaperedSpike(
		maxeV(0.01*L*hs, yHeadCenter+housingHalfH, 0),
		maxeV(0.02*L*hs, yTop, 0),
		shaftRX*1.15,
		shaftRZ*0.85,
		4,
	)

	// Glowing emissive angular plasma/vibro energy cutting edge projecting from the armored housing.
	const segs = 8
	edgeReach := housingFrontX + 0.145*L*hs
	edgeHalfH := 0.165 * L * hs
	slices := make([]maxeBladeSlice, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := t*2.0 - 1.0
		// Crisp faceted plasma blade contour (trapezoidal angular sweep).
		absU := math.Abs(u)
		profile := 1.0 - 0.28*absU*absU
		if absU > 0.72 {
			profile -= 0.18 * (absU - 0.72) / 0.28
		}
		ex := housingFrontX + (edgeReach-housingFrontX)*profile
		ey := yHeadCenter + u*edgeHalfH
		ry := yHeadCenter + u*housingHalfH*0.88
		mx := housingFrontX + (ex-housingFrontX)*0.68
		my := ry + (ey-ry)*0.74
		slices[i] = maxeBladeSlice{
			rootX:     housingFrontX - 0.004,
			rootY:     ry,
			midX:      mx,
			midY:      my,
			edgeX:     ex,
			edgeY:     ey,
			halfZRoot: housingHalfZ * 0.42,
			halfZMid:  housingHalfZ * 0.24,
			halfZEdge: 0.0014,
		}
	}
	parts.blade.addCurvedBlade(slices, 1.0)
}

// BuildMeshAxe procedurally generates a multi-material, grip-centered 3D axe scene.
func BuildMeshAxe(opts MeshAxeOptions) (*scenemodel.Built, MeshAxeReport, error) {
	cfg, err := maxeNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAxeReport{}, err
	}

	rng := maxeNewRNG(cfg.seed)
	var parts maxePartSet

	switch cfg.style {
	case MeshAxeStyleBattleaxe:
		maxeBuildBattleaxe(cfg, rng, &parts)
	case MeshAxeStyleGreataxe:
		maxeBuildGreataxe(cfg, rng, &parts)
	case MeshAxeStyleHatchet:
		maxeBuildHatchet(cfg, rng, &parts)
	case MeshAxeStyleHalberd:
		maxeBuildHalberd(cfg, rng, &parts)
	case MeshAxeStyleSciFi:
		maxeBuildSciFi(cfg, rng, &parts)
	}

	bladeMat := scenemodel.Material{
		Name:      "blade",
		BaseColor: math3d.Vec4{X: cfg.bladeLin[0], Y: cfg.bladeLin[1], Z: cfg.bladeLin[2], W: 1},
		Metallic:  0.92,
		Roughness: 0.22,
	}
	if cfg.isEmissive {
		bladeMat.Metallic = 0.15
		bladeMat.Roughness = 0.18
		bladeMat.Emissive = math3d.Vec3{
			X: cfg.bladeLin[0] * 1.8,
			Y: cfg.bladeLin[1] * 1.8,
			Z: cfg.bladeLin[2] * 1.8,
		}
	}

	collarMat := scenemodel.Material{
		Name:      "collar",
		BaseColor: math3d.Vec4{X: cfg.collarLin[0], Y: cfg.collarLin[1], Z: cfg.collarLin[2], W: 1},
		Metallic:  0.85,
		Roughness: 0.42,
	}

	haftMat := scenemodel.Material{
		Name:      "haft",
		BaseColor: math3d.Vec4{X: cfg.haftLin[0], Y: cfg.haftLin[1], Z: cfg.haftLin[2], W: 1},
		Metallic:  0.04,
		Roughness: 0.72,
	}
	if cfg.style == MeshAxeStyleSciFi {
		haftMat.Metallic = 0.65
		haftMat.Roughness = 0.45
	}

	gripMat := scenemodel.Material{
		Name:      "grip",
		BaseColor: math3d.Vec4{X: cfg.gripLin[0], Y: cfg.gripLin[1], Z: cfg.gripLin[2], W: 1},
		Metallic:  0.02,
		Roughness: 0.82,
	}
	if cfg.style == MeshAxeStyleSciFi {
		gripMat.Metallic = 0.08
		gripMat.Roughness = 0.75
	}

	type maxeSlot struct {
		name string
		mesh *maxeMesh
		mat  scenemodel.Material
	}
	slots := []maxeSlot{
		{name: "blade", mesh: &parts.blade, mat: bladeMat},
		{name: "collar", mesh: &parts.collar, mat: collarMat},
		{name: "haft", mesh: &parts.haft, mat: haftMat},
		{name: "grip", mesh: &parts.grip, mat: gripMat},
	}

	bounds := MeshAxeBounds{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}

	sceneParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	var nextID uint32 = 1

	for _, sl := range slots {
		if len(sl.mesh.pos) == 0 || len(sl.mesh.idx) == 0 {
			continue
		}
		for _, p := range sl.mesh.pos {
			bounds.Min[0] = math.Min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = math.Min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = math.Min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = math.Max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = math.Max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = math.Max(bounds.Max[2], float64(p.Z))
		}
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.pos,
				Normals:   sl.mesh.nrm,
				UVs:       sl.mesh.uv,
				Indices:   sl.mesh.idx,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(sceneParts[len(sceneParts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.idx) / 3
		nextID++
	}

	if len(sceneParts) == 0 {
		return nil, MeshAxeReport{}, fmt.Errorf("gen mesh axe: style %q produced no geometry", cfg.style)
	}

	nodeName := "mesh_axe_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshAxeReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  sceneParts,
			},
		},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}
	scenelod.NameMaterials(built, matNames)

	report := MeshAxeReport{
		Style:         cfg.style,
		Length:        cfg.length,
		HeadSize:      cfg.headSize,
		Seed:          cfg.seed,
		BladeColor:    cfg.bladeHex,
		HaftColor:     cfg.haftHex,
		GripColor:     cfg.gripHex,
		EmissiveBlade: cfg.isEmissive,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     usedMats,
		Bounds:        bounds,
		GripOrigin:    [3]float64{0, 0, 0},
	}
	return built, report, nil
}

// WriteMeshAxeGLB generates a procedural 3D axe and writes it as a binary glTF (.glb) file.
func WriteMeshAxeGLB(outPath string, opts MeshAxeOptions) (MeshAxeReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshAxeReport{}, fmt.Errorf("gen mesh axe: output path is empty")
	}
	built, report, err := BuildMeshAxe(opts)
	if err != nil {
		return MeshAxeReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAxeReport{}, fmt.Errorf("gen mesh axe: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAxeReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshAxeReport{}, err
	}
	report.Output = outPath
	report.Bytes = len(glbBytes)
	return report, nil
}
