package authormeshbook

import (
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
	mbokDefaultStyle      = "tome"
	mbokDefaultWidth      = 0.18
	mbokDefaultHeight     = 0.25
	mbokDefaultThickness  = 0.045
	mbokDefaultCount      = 4
	mbokMinCount          = 2
	mbokMaxCount          = 8
	mbokDefaultSeed       = int64(1)
	mbokDefaultCoverColor = "#5c2a1d"
	mbokDefaultPageColor  = "#e8dcc4"
	mbokDefaultTrimColor  = "#c89d46"

	mbokCoverRoughness = 0.72
	mbokPageRoughness  = 0.88
	mbokTrimRoughness  = 0.30
	mbokTrimMetallic   = 0.85
	mbokGemRoughness   = 0.16
	mbokGemMetallic    = 0.12

	mbokSpineSegs = 12
	mbokOpenSegs  = 14
	mbokRollSegs  = 24
	mbokDowelSegs = 16
	mbokSealSegs  = 16
)

// MeshBookOptions configures BuildMeshBook and WriteMeshBookGLB.
type MeshBookOptions struct {
	Style      string  `json:"style,omitempty"`
	Width      float64 `json:"width,omitempty"`
	Height     float64 `json:"height,omitempty"`
	Thickness  float64 `json:"thickness,omitempty"`
	Count      int     `json:"count,omitempty"`
	Glow       bool    `json:"glow,omitempty"`
	CoverColor string  `json:"coverColor,omitempty"`
	PageColor  string  `json:"pageColor,omitempty"`
	TrimColor  string  `json:"trimColor,omitempty"`
	Seed       int64   `json:"seed,omitempty"`
}

// DefaultMeshBookOptions returns the default procedural book and scroll generation options.
func DefaultMeshBookOptions() MeshBookOptions {
	return MeshBookOptions{
		Style:      mbokDefaultStyle,
		Width:      mbokDefaultWidth,
		Height:     mbokDefaultHeight,
		Thickness:  mbokDefaultThickness,
		Count:      mbokDefaultCount,
		Glow:       false,
		CoverColor: mbokDefaultCoverColor,
		PageColor:  mbokDefaultPageColor,
		TrimColor:  mbokDefaultTrimColor,
		Seed:       mbokDefaultSeed,
	}
}

// MeshBookReport summarizes geometry, materials, and world bounds of a generated book or scroll prop.
type MeshBookReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Thickness   float64    `json:"thickness"`
	Count       int        `json:"count"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbokResolvedOpts struct {
	style      string
	width      float64
	height     float64
	thickness  float64
	count      int
	glow       bool
	coverColor math3d.Vec4
	pageColor  math3d.Vec4
	trimColor  math3d.Vec4
	seed       int64
}

func mbokIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbokClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbokCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbokParseHexColor(label, raw string) (math3d.Vec4, error) {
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

func mbokResolveOptions(opts MeshBookOptions) (mbokResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbokDefaultStyle
	}
	switch style {
	case "tome", "open", "grimoire", "stack", "scroll":
	default:
		return mbokResolvedOpts{}, fmt.Errorf("gen mesh book: unknown style %q (want tome, open, grimoire, stack, or scroll)", opts.Style)
	}

	if !mbokIsFinite(opts.Width) || opts.Width <= 0 {
		return mbokResolvedOpts{}, fmt.Errorf("gen mesh book: width must be finite and > 0, got %v", opts.Width)
	}
	if !mbokIsFinite(opts.Height) || opts.Height <= 0 {
		return mbokResolvedOpts{}, fmt.Errorf("gen mesh book: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbokIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mbokResolvedOpts{}, fmt.Errorf("gen mesh book: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if opts.Count < mbokMinCount || opts.Count > mbokMaxCount {
		return mbokResolvedOpts{}, fmt.Errorf("gen mesh book: count must be between %d and %d, got %d", mbokMinCount, mbokMaxCount, opts.Count)
	}

	coverHex := strings.TrimSpace(opts.CoverColor)
	if coverHex == "" {
		coverHex = mbokDefaultCoverColor
	}
	coverCol, err := mbokParseHexColor("cover-color", coverHex)
	if err != nil {
		return mbokResolvedOpts{}, err
	}

	pageHex := strings.TrimSpace(opts.PageColor)
	if pageHex == "" {
		pageHex = mbokDefaultPageColor
	}
	pageCol, err := mbokParseHexColor("page-color", pageHex)
	if err != nil {
		return mbokResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = mbokDefaultTrimColor
	}
	trimCol, err := mbokParseHexColor("trim-color", trimHex)
	if err != nil {
		return mbokResolvedOpts{}, err
	}

	return mbokResolvedOpts{
		style:      style,
		width:      opts.Width,
		height:     opts.Height,
		thickness:  opts.Thickness,
		count:      opts.Count,
		glow:       opts.Glow,
		coverColor: coverCol,
		pageColor:  pageCol,
		trimColor:  trimCol,
		seed:       opts.Seed,
	}, nil
}

// mbokRNG is a deterministic SplitMix64 PRNG for stack layout variation.
type mbokRNG struct {
	state uint64
}

func mbokNewRNG(seed int64) *mbokRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbokRNG{state: s}
}

func (r *mbokRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbokRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbokRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

// mbokVec3 is a float64 3D vector for accurate geometry construction before float32 packing.
type mbokVec3 struct {
	x, y, z float64
}

func mbokV3(x, y, z float64) mbokVec3 { return mbokVec3{x: x, y: y, z: z} }

func (a mbokVec3) Add(b mbokVec3) mbokVec3 { return mbokVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mbokVec3) Sub(b mbokVec3) mbokVec3 { return mbokVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mbokVec3) Scale(s float64) mbokVec3 {
	return mbokVec3{a.x * s, a.y * s, a.z * s}
}

func (a mbokVec3) Dot(b mbokVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mbokVec3) Cross(b mbokVec3) mbokVec3 {
	return mbokVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func (a mbokVec3) Norm() mbokVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mbokVec3{0, 1, 0}
	}
	return mbokVec3{a.x / l, a.y / l, a.z / l}
}

func (a mbokVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

// mbokBuilder accumulates indexed triangles for one material slot.
type mbokBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbokBuilder) AddVert(p, n mbokVec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p.To32())
	b.nrm = append(b.nrm, n.Norm().To32())
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mbokBuilder) AddTriFlat(p0, p1, p2 mbokVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := b.AddVert(p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(p2, n, uv2[0], uv2[1])
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mbokBuilder) AddQuadFlat(p0, p1, p2, p3 mbokVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := b.AddVert(p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(p2, n, uv2[0], uv2[1])
	i3 := b.AddVert(p3, n, uv3[0], uv3[1])
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned outward-facing box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (b *mbokBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Y top
	b.AddQuadFlat(mbokV3(x0, y1, z1), mbokV3(x1, y1, z1), mbokV3(x1, y1, z0), mbokV3(x0, y1, z0), u00, u10, u11, u01)
	// -Y bottom
	b.AddQuadFlat(mbokV3(x0, y0, z0), mbokV3(x1, y0, z0), mbokV3(x1, y0, z1), mbokV3(x0, y0, z1), u00, u10, u11, u01)
	// +Z front
	b.AddQuadFlat(mbokV3(x0, y0, z1), mbokV3(x1, y0, z1), mbokV3(x1, y1, z1), mbokV3(x0, y1, z1), u00, u10, u11, u01)
	// -Z back
	b.AddQuadFlat(mbokV3(x1, y0, z0), mbokV3(x0, y0, z0), mbokV3(x0, y1, z0), mbokV3(x1, y1, z0), u00, u10, u11, u01)
	// +X right
	b.AddQuadFlat(mbokV3(x1, y0, z1), mbokV3(x1, y0, z0), mbokV3(x1, y1, z0), mbokV3(x1, y1, z1), u00, u10, u11, u01)
	// -X left
	b.AddQuadFlat(mbokV3(x0, y0, z0), mbokV3(x0, y0, z1), mbokV3(x0, y1, z1), mbokV3(x0, y1, z0), u00, u10, u11, u01)
}

// addCylinderZ emits a closed or open cylinder/frustum aligned along the Z axis from z0 to z1.
func (b *mbokBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if z1 <= z0 || segs < 3 {
		return
	}
	dz := z1 - z0
	dr := r0 - r1
	slopeLen := math.Sqrt(dz*dz + dr*dr)
	if slopeLen < 1e-12 {
		slopeLen = 1
	}
	nz := dr / slopeLen
	nr := dz / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mbokV3(ca*nr, sa*nr, nz).Norm()
		p0 := mbokV3(cx+ca*r0, cy+sa*r0, z0)
		p1 := mbokV3(cx+ca*r1, cy+sa*r1, z1)
		ring0[i] = b.AddVert(p0, n, u, 0)
		ring1[i] = b.AddVert(p1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		// Outward winding around +Z axis: (p0[i], p0[i+1], p1[i+1]) has outward normal.
		b.idx = append(b.idx,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if cap0 && r0 > 1e-8 {
		n := mbokV3(0, 0, -1)
		cIdx := b.AddVert(mbokV3(cx, cy, z0), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mbokV3(cx+ca*r0, cy+sa*r0, z0), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[j], rim[i])
		}
	}

	if cap1 && r1 > 1e-8 {
		n := mbokV3(0, 0, 1)
		cIdx := b.AddVert(mbokV3(cx, cy, z1), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mbokV3(cx+ca*r1, cy+sa*r1, z1), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[i], rim[j])
		}
	}
}

// addCylinderY emits a cylinder/frustum aligned along the Y axis from y0 to y1.
func (b *mbokBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if y1 <= y0 || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	if slopeLen < 1e-12 {
		slopeLen = 1
	}
	ny := dr / slopeLen
	nr := dy / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mbokV3(ca*nr, ny, sa*nr).Norm()
		p0 := mbokV3(cx+ca*r0, y0, cz+sa*r0)
		p1 := mbokV3(cx+ca*r1, y1, cz+sa*r1)
		ring0[i] = b.AddVert(p0, n, u, 0)
		ring1[i] = b.AddVert(p1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		// Around +Y, increasing ang goes +X -> +Z (CW from +Y), so reverse for CCW outward.
		b.idx = append(b.idx,
			ring0[i], ring1[i+1], ring0[i+1],
			ring0[i], ring1[i], ring1[i+1],
		)
	}

	if cap0 && r0 > 1e-8 {
		n := mbokV3(0, -1, 0)
		cIdx := b.AddVert(mbokV3(cx, y0, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mbokV3(cx+ca*r0, y0, cz+sa*r0), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[i], rim[j])
		}
	}

	if cap1 && r1 > 1e-8 {
		n := mbokV3(0, 1, 0)
		cIdx := b.AddVert(mbokV3(cx, y1, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mbokV3(cx+ca*r1, y1, cz+sa*r1), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[j], rim[i])
		}
	}
}

// addFacetedGem emits a flat-faceted octagonal cut gem resting at yBase and rising by height h.
func (b *mbokBuilder) addFacetedGem(cx, yBase, cz, rx, h, rz float64, sides int) {
	if sides < 4 {
		sides = 8
	}
	yGirdle := yBase + h*0.35
	yTable := yBase + h
	tableScale := 0.52

	girdle := make([]mbokVec3, sides)
	table := make([]mbokVec3, sides)
	base := make([]mbokVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		girdle[i] = mbokV3(cx+ca*rx, yGirdle, cz+sa*rz)
		table[i] = mbokV3(cx+ca*rx*tableScale, yTable, cz+sa*rz*tableScale)
		base[i] = mbokV3(cx+ca*rx*0.82, yBase, cz+sa*rz*0.82)
	}
	topCenter := mbokV3(cx, yTable, cz)
	botCenter := mbokV3(cx, yBase, cz)

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Crown bezel facet (girdle -> table), outward CCW when viewed from outside.
		b.AddQuadFlat(girdle[j], girdle[i], table[i], table[j],
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.8, 1}, [2]float64{0.2, 1})
		// Lower skirt facet (base -> girdle).
		b.AddQuadFlat(base[j], base[i], girdle[i], girdle[j],
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		// Top table triangle (+Y).
		b.AddTriFlat(topCenter, table[j], table[i],
			[2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		// Bottom base triangle (-Y).
		b.AddTriFlat(botCenter, base[i], base[j],
			[2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

// appendTransformed copies src into dst after rotating around Y by yawRad and translating by (tx, ty, tz).
func (b *mbokBuilder) appendTransformed(src *mbokBuilder, yawRad, tx, ty, tz float64) {
	if len(src.pos) == 0 {
		return
	}
	base := uint32(len(b.pos))
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	for i := range src.pos {
		p := src.pos[i]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		rx := px*cy + pz*sy + tx
		ry := py + ty
		rz := -px*sy + pz*cy + tz
		b.pos = append(b.pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

		n := src.nrm[i]
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		rnx := nx*cy + nz*sy
		rnz := -nx*sy + nz*cy
		b.nrm = append(b.nrm, mbokV3(rnx, ny, rnz).Norm().To32())
		b.uv = append(b.uv, src.uv[i])
	}
	for _, id := range src.idx {
		b.idx = append(b.idx, base+id)
	}
}

// mbokAddSpineArch emits a closed rounded spine arch along the -X side of a book from z0 to z1.
// The arch spans Y in [y0, y1] and bulges to -X by bulge beyond xBase.
func mbokAddSpineArch(b *mbokBuilder, xBase, y0, y1, z0, z1, bulge float64, segs int) {
	if segs < 4 || y1 <= y0 || z1 <= z0 || bulge <= 0 {
		return
	}
	cy := 0.5 * (y0 + y1)
	ry := 0.5 * (y1 - y0)

	// Outer arch points from bottom (theta=-pi/2) through -X (theta=0) to top (theta=+pi/2).
	pts := make([]mbokVec3, segs+1)
	nrms := make([]mbokVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		theta := -0.5*math.Pi + t*math.Pi
		ct := math.Cos(theta)
		st := math.Sin(theta)
		pts[i] = mbokV3(xBase-bulge*ct, cy+ry*st, 0)
		// Outward normal for ellipse (-bulge*cos, ry*sin): (-ry*cos, bulge*sin).
		nrms[i] = mbokV3(-ry*ct, bulge*st, 0).Norm()
	}

	// Curved outer surface along Z.
	rZ0 := make([]uint32, segs+1)
	rZ1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		v := float64(i) / float64(segs)
		p0 := mbokV3(pts[i].x, pts[i].y, z0)
		p1 := mbokV3(pts[i].x, pts[i].y, z1)
		rZ0[i] = b.AddVert(p0, nrms[i], 0, v)
		rZ1[i] = b.AddVert(p1, nrms[i], 1, v)
	}
	for i := 0; i < segs; i++ {
		// At i=0 (bottom) to i=segs (top), outer normal is -X; (p(z0,i), p(z1,i), p(z1,i+1)) has +Z x +Y = -X outward.
		b.idx = append(b.idx,
			rZ0[i], rZ1[i], rZ1[i+1],
			rZ0[i], rZ1[i+1], rZ0[i+1],
		)
	}

	// Inner flat closure at x = xBase (+X normal).
	b.AddQuadFlat(
		mbokV3(xBase, y0, z1), mbokV3(xBase, y0, z0),
		mbokV3(xBase, y1, z0), mbokV3(xBase, y1, z1),
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
	)

	// Cap at z0 (-Z normal) and z1 (+Z normal).
	c0 := b.AddVert(mbokV3(xBase, cy, z0), mbokV3(0, 0, -1), 0.5, 0.5)
	c1 := b.AddVert(mbokV3(xBase, cy, z1), mbokV3(0, 0, 1), 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		v := float64(i) / float64(segs)
		cap0[i] = b.AddVert(mbokV3(pts[i].x, pts[i].y, z0), mbokV3(0, 0, -1), 0, v)
		cap1[i] = b.AddVert(mbokV3(pts[i].x, pts[i].y, z1), mbokV3(0, 0, 1), 1, v)
	}
	for i := 0; i < segs; i++ {
		// Looking from -Z, pts[i] goes bottom -> left -> top (CW from +Z, CCW from -Z).
		b.idx = append(b.idx, c0, cap0[i], cap0[i+1])
		// Looking from +Z, reverse for CCW outward.
		b.idx = append(b.idx, c1, cap1[i+1], cap1[i])
	}
}

// mbokBuildHardcover populates cover, pages, and trim builders for one closed hardcover tome
// resting at Y in [0, T], centered at X=0, Z=0.
func mbokBuildHardcover(cover, pages, trim *mbokBuilder, w, h, t float64, withClasps bool) {
	boardT := mbokClamp(t*0.13, 0.002, t*0.28)
	overhang := mbokClamp(math.Min(w, h)*0.045, 0.002, math.Min(w, h)*0.12)
	spineBulge := mbokClamp(t*0.36, 0.004, w*0.25)

	x0, x1 := -0.5*w, 0.5*w
	z0, z1 := -0.5*h, 0.5*h

	// Bottom and top cover boards.
	cover.AddBox(x0, x1, 0, boardT, z0, z1)
	cover.AddBox(x0, x1, t-boardT, t, z0, z1)

	// Rounded spine arch along -X.
	mbokAddSpineArch(cover, x0, 0, t, z0, z1, spineBulge, mbokSpineSegs)

	// Four raised leather ribs wrapping around the spine.
	ribWidth := mbokClamp(h*0.028, 0.003, h*0.06)
	ribBulge := spineBulge + mbokClamp(t*0.08, 0.0015, 0.006)
	ribFrac := []float64{-0.32, -0.11, 0.11, 0.32}
	for _, f := range ribFrac {
		rz := f * h
		mbokAddSpineArch(cover, x0, boardT*0.25, t-boardT*0.25, rz-0.5*ribWidth, rz+0.5*ribWidth, ribBulge, mbokSpineSegs)
	}

	// Recessed page block between the cover boards.
	pageX0 := x0 + boardT*0.35
	pageX1 := x1 - overhang
	pageZ0 := z0 + overhang
	pageZ1 := z1 - overhang
	if pageX1 <= pageX0 {
		pageX0 = x0 + 0.1*w
		pageX1 = x1 - 0.1*w
	}
	if pageZ1 <= pageZ0 {
		pageZ0 = z0 + 0.1*h
		pageZ1 = z1 - 0.1*h
	}
	pages.AddBox(pageX0, pageX1, boardT, t-boardT, pageZ0, pageZ1)

	if withClasps {
		claspLen := mbokClamp(math.Min(w, h)*0.14, 0.008, 0.04)
		claspW := mbokClamp(claspLen*0.35, 0.003, 0.015)
		claspLift := mbokClamp(boardT*0.32, 0.0008, 0.003)

		// Brass corner protectors on the fore-edge (+X) corners of both boards.
		for _, sz := range []float64{-1, 1} {
			czEdge := sz * 0.5 * h
			czIn := czEdge - sz*claspLen
			cMinZ, cMaxZ := math.Min(czEdge, czIn), math.Max(czEdge, czIn)
			cBandMinZ, cBandMaxZ := math.Min(czEdge, czEdge-sz*claspW), math.Max(czEdge, czEdge-sz*claspW)

			// Top board L-clasp.
			trim.AddBox(x1-claspLen, x1+claspLift, t-boardT*0.3, t+claspLift, cBandMinZ, cBandMaxZ)
			trim.AddBox(x1-claspW, x1+claspLift, t-boardT*0.3, t+claspLift, cMinZ, cMaxZ)

			// Bottom board L-clasp (kept >= 0 so grounding stays exact).
			trim.AddBox(x1-claspLen, x1+claspLift, 0, boardT+claspLift*0.5, cBandMinZ, cBandMaxZ)
			trim.AddBox(x1-claspW, x1+claspLift, 0, boardT+claspLift*0.5, cMinZ, cMaxZ)
		}

		// Subtle brass spine end-caps near head and tail.
		bandW := mbokClamp(h*0.025, 0.0025, 0.01)
		bandBulge := spineBulge + mbokClamp(t*0.045, 0.001, 0.004)
		for _, rz := range []float64{z0 + bandW*1.6, z1 - bandW*1.6} {
			mbokAddSpineArch(trim, x0, boardT*0.4, t-boardT*0.4, rz-0.5*bandW, rz+0.5*bandW, bandBulge, mbokSpineSegs)
		}
	}
}

// mbokBuildOpen generates an open readable lore book resting flat on Y = 0 with arched page spreads
// and clean [0, 1]^2 UV-mapped top pages.
func mbokBuildOpen(cover, pages, trim *mbokBuilder, w, h, t float64) {
	boardT := mbokClamp(t*0.13, 0.002, t*0.25)
	overhang := mbokClamp(math.Min(w, h)*0.045, 0.002, math.Min(w, h)*0.12)
	spineW := mbokClamp(t*0.85, 0.012, w*0.4)

	z0, z1 := -0.5*h, 0.5*h
	halfSpine := 0.5 * spineW

	// Spine cradle and left/right cover boards resting flat on Y = 0.
	cover.AddBox(-halfSpine, halfSpine, 0, boardT*1.15, z0, z1)
	cover.AddBox(-halfSpine-w, -halfSpine, 0, boardT, z0, z1)
	cover.AddBox(halfSpine, halfSpine+w, 0, boardT, z0, z1)

	// Corner brass brackets on the 4 outer corners of the open boards.
	claspLen := mbokClamp(math.Min(w, h)*0.12, 0.008, 0.035)
	claspW := mbokClamp(claspLen*0.35, 0.003, 0.014)
	claspLift := mbokClamp(boardT*0.3, 0.0008, 0.0025)
	for _, sx := range []float64{-1, 1} {
		outerX := sx * (halfSpine + w)
		inX := outerX - sx*claspLen
		bx0, bx1 := math.Min(outerX, inX), math.Max(outerX, inX)
		tx0, tx1 := math.Min(outerX, outerX-sx*claspW), math.Max(outerX, outerX-sx*claspW)
		for _, sz := range []float64{-1, 1} {
			outerZ := sz * 0.5 * h
			inZ := outerZ - sz*claspLen
			bz0, bz1 := math.Min(outerZ, inZ), math.Max(outerZ, inZ)
			tz0, tz1 := math.Min(outerZ, outerZ-sz*claspW), math.Max(outerZ, outerZ-sz*claspW)
			trim.AddBox(bx0, bx1, 0, boardT+claspLift, tz0, tz1)
			trim.AddBox(tx0, tx1, 0, boardT+claspLift, bz0, bz1)
		}
	}

	// Arched left and right page blocks with clean [0, 1]^2 UVs on top pages.
	pageW := w - overhang
	if pageW <= 0.01 {
		pageW = w * 0.85
	}
	pageZ0 := z0 + overhang
	pageZ1 := z1 - overhang
	if pageZ1 <= pageZ0 {
		pageZ0 = z0 * 0.9
		pageZ1 = z1 * 0.9
	}

	pageBaseY := boardT
	gutterTopY := boardT + t*0.28
	archHeight := t * 0.52

	archY := func(s float64) float64 {
		// Smooth asymmetric page arch: rises from gutter (s=0), peaks near s=0.38, tapers gently to fore-edge (s=1).
		return gutterTopY + archHeight*math.Sin(math.Pi*math.Pow(s, 0.72)) + t*0.08*(1.0-s)
	}

	buildHalf := func(sign float64) {
		segs := mbokOpenSegs
		xs := make([]float64, segs+1)
		ys := make([]float64, segs+1)
		for i := 0; i <= segs; i++ {
			s := float64(i) / float64(segs)
			xs[i] = sign * (s * pageW)
			ys[i] = archY(s)
		}

		// Compute smooth outward normals along the arch profile in XY plane.
		nrms := make([]mbokVec3, segs+1)
		for i := 0; i <= segs; i++ {
			i0 := i - 1
			i1 := i + 1
			if i0 < 0 {
				i0 = 0
			}
			if i1 > segs {
				i1 = segs
			}
			dx := xs[i1] - xs[i0]
			dy := ys[i1] - ys[i0]
			// Tangent along increasing X is (sign*dx, sign*dy, 0) -> upward normal is (-dy, dx, 0) adjusted by sign.
			nx := -dy * sign
			ny := dx * sign
			n := mbokV3(nx, ny, 0).Norm()
			if n.y < 0 {
				n = n.Scale(-1)
			}
			nrms[i] = n
		}

		// Top arched page surface with exact [0, 1]^2 UV mapping:
		// Left page: u=0 at outer left edge (s=1) to u=1 at gutter (s=0).
		// Right page: u=0 at gutter (s=0) to u=1 at outer right edge (s=1).
		// Both pages: v=0 at head (pageZ0) to v=1 at tail (pageZ1).
		rowHead := make([]uint32, segs+1)
		rowTail := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			s := float64(i) / float64(segs)
			u := s
			if sign < 0 {
				u = 1.0 - s
			}
			rowHead[i] = pages.AddVert(mbokV3(xs[i], ys[i], pageZ0), nrms[i], u, 0)
			rowTail[i] = pages.AddVert(mbokV3(xs[i], ys[i], pageZ1), nrms[i], u, 1)
		}
		for i := 0; i < segs; i++ {
			if sign > 0 {
				// Increasing i moves +X; (+X) x (-Z) = +Y, so (tail[i], tail[i+1], head[i+1]) is CCW from +Y.
				pages.idx = append(pages.idx,
					rowTail[i], rowTail[i+1], rowHead[i+1],
					rowTail[i], rowHead[i+1], rowHead[i],
				)
			} else {
				// Increasing i moves -X; reverse to keep +Y outward normal.
				pages.idx = append(pages.idx,
					rowTail[i], rowHead[i+1], rowTail[i+1],
					rowTail[i], rowHead[i], rowHead[i+1],
				)
			}
		}

		// Front (+Z) and back (-Z) vertical page-edge strips closing the arch to pageBaseY.
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			if sign > 0 {
				// +Z face: left-to-right is i -> i+1.
				pages.AddQuadFlat(
					mbokV3(xs[i], pageBaseY, pageZ1),
					mbokV3(xs[i+1], pageBaseY, pageZ1),
					mbokV3(xs[i+1], ys[i+1], pageZ1),
					mbokV3(xs[i], ys[i], pageZ1),
					[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
				)
				// -Z face: right-to-left is i+1 -> i.
				pages.AddQuadFlat(
					mbokV3(xs[i+1], pageBaseY, pageZ0),
					mbokV3(xs[i], pageBaseY, pageZ0),
					mbokV3(xs[i], ys[i], pageZ0),
					mbokV3(xs[i+1], ys[i+1], pageZ0),
					[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1},
				)
			} else {
				// +Z face: left-to-right is i+1 -> i.
				pages.AddQuadFlat(
					mbokV3(xs[i+1], pageBaseY, pageZ1),
					mbokV3(xs[i], pageBaseY, pageZ1),
					mbokV3(xs[i], ys[i], pageZ1),
					mbokV3(xs[i+1], ys[i+1], pageZ1),
					[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1},
				)
				// -Z face: right-to-left is i -> i+1.
				pages.AddQuadFlat(
					mbokV3(xs[i], pageBaseY, pageZ0),
					mbokV3(xs[i+1], pageBaseY, pageZ0),
					mbokV3(xs[i+1], ys[i+1], pageZ0),
					mbokV3(xs[i], ys[i], pageZ0),
					[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
				)
			}
		}

		// Outer fore-edge vertical wall at s = 1.
		xOut := xs[segs]
		yOut := ys[segs]
		if sign > 0 {
			pages.AddQuadFlat(
				mbokV3(xOut, pageBaseY, pageZ1), mbokV3(xOut, pageBaseY, pageZ0),
				mbokV3(xOut, yOut, pageZ0), mbokV3(xOut, yOut, pageZ1),
				[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
			)
			// Bottom face (-Y).
			pages.AddQuadFlat(
				mbokV3(0, pageBaseY, pageZ0), mbokV3(xOut, pageBaseY, pageZ0),
				mbokV3(xOut, pageBaseY, pageZ1), mbokV3(0, pageBaseY, pageZ1),
				[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
			)
		} else {
			pages.AddQuadFlat(
				mbokV3(xOut, pageBaseY, pageZ0), mbokV3(xOut, pageBaseY, pageZ1),
				mbokV3(xOut, yOut, pageZ1), mbokV3(xOut, yOut, pageZ0),
				[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
			)
			// Bottom face (-Y).
			pages.AddQuadFlat(
				mbokV3(xOut, pageBaseY, pageZ0), mbokV3(0, pageBaseY, pageZ0),
				mbokV3(0, pageBaseY, pageZ1), mbokV3(xOut, pageBaseY, pageZ1),
				[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
			)
		}
	}

	buildHalf(-1)
	buildHalf(1)

	// Center bookmark ribbon resting in the gutter and extending slightly past the bottom edge.
	ribW := mbokClamp(w*0.04, 0.004, 0.014)
	ribT := mbokClamp(t*0.04, 0.001, 0.003)
	ribExt := mbokClamp(h*0.16, 0.015, 0.05)
	trim.AddBox(-0.5*ribW, 0.5*ribW, gutterTopY, gutterTopY+ribT, pageZ0+overhang, pageZ1)
	// Hanging tail down to desk.
	trim.AddBox(-0.5*ribW, 0.5*ribW, 0, gutterTopY+ribT, pageZ1, pageZ1+ribT*1.6)
	trim.AddBox(-0.5*ribW, 0.5*ribW, 0, ribT, pageZ1+ribT*1.6, z1+ribExt)
}

// mbokBuildGrimoire generates a heavy ornate arcane spellbook with corner bosses, front latch clasp,
// central faceted gem inlay, and a trailing bookmark ribbon.
func mbokBuildGrimoire(cover, pages, trim, gem *mbokBuilder, w, h, t float64) {
	// Base hardcover tome with spine ribs and clasps.
	mbokBuildHardcover(cover, pages, trim, w, h, t, true)

	boardT := mbokClamp(t*0.13, 0.002, t*0.28)
	x0, x1 := -0.5*w, 0.5*w
	z0, z1 := -0.5*h, 0.5*h

	// Ornate raised corner bosses on all 4 corners of the top cover.
	bossSize := mbokClamp(math.Min(w, h)*0.16, 0.012, 0.045)
	bossH := mbokClamp(t*0.11, 0.0025, 0.008)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (0.5*w - 0.55*bossSize)
			cz := sz * (0.5*h - 0.55*bossSize)
			trim.AddBox(cx-0.45*bossSize, cx+0.45*bossSize, t, t+bossH*0.55, cz-0.45*bossSize, cz+0.45*bossSize)
			// Raised stud/rivet boss in center of corner plate.
			trim.AddCylinderY(cx, cz, t+bossH*0.55, t+bossH*1.15, bossSize*0.22, bossSize*0.11, 8, false, true)
		}
	}

	// Inset ornate metallic border frame on the top cover.
	inset := mbokClamp(math.Min(w, h)*0.14, 0.012, 0.038)
	frameW := mbokClamp(math.Min(w, h)*0.025, 0.0025, 0.009)
	frameH := mbokClamp(t*0.055, 0.0012, 0.004)
	fx0, fx1 := x0+inset, x1-inset
	fz0, fz1 := z0+inset, z1-inset
	if fx1-fx0 > frameW*3 && fz1-fz0 > frameW*3 {
		trim.AddBox(fx0, fx1, t, t+frameH, fz0, fz0+frameW)
		trim.AddBox(fx0, fx1, t, t+frameH, fz1-frameW, fz1)
		trim.AddBox(fx0, fx0+frameW, t, t+frameH, fz0+frameW, fz1-frameW)
		trim.AddBox(fx1-frameW, fx1, t, t+frameH, fz0+frameW, fz1-frameW)
	}

	// Front latch clasp wrapping around the fore-edge (+X) at Z = 0.
	claspZ := mbokClamp(h*0.13, 0.012, 0.042)
	claspDepth := mbokClamp(w*0.16, 0.012, 0.04)
	claspThick := mbokClamp(t*0.09, 0.002, 0.006)
	// Vertical latch bridge across fore-edge.
	trim.AddBox(x1, x1+claspThick, boardT*0.4, t+claspThick, -0.5*claspZ, 0.5*claspZ)
	// Top catch strap + lock stud.
	trim.AddBox(x1-claspDepth, x1+claspThick, t, t+claspThick, -0.5*claspZ, 0.5*claspZ)
	trim.AddCylinderY(x1-claspDepth*0.55, 0, t+claspThick, t+claspThick*2.0, claspZ*0.24, claspZ*0.18, 10, false, true)
	// Bottom hinge anchor (kept above Y=0).
	trim.AddBox(x1-claspDepth*0.65, x1+claspThick, boardT*0.25, boardT+claspThick*0.6, -0.5*claspZ, 0.5*claspZ)

	// Central octagonal metal bezel and faceted arcane gem inlay on the top cover.
	gemRX := mbokClamp(math.Min(w, h)*0.15, 0.012, 0.042)
	gemRZ := gemRX * 1.25
	bezelH := mbokClamp(t*0.12, 0.003, 0.009)
	gemH := mbokClamp(t*0.24, 0.005, 0.016)
	trim.AddCylinderY(0, 0, t, t+bezelH, gemRZ*1.16, gemRZ*1.04, 8, false, true)
	gem.addFacetedGem(0, t+bezelH*0.5, 0, gemRX, gemH, gemRZ, 8)

	// Bookmark ribbon tail emerging from the bottom (+Z) page edge and resting on Y = 0.
	ribW := mbokClamp(w*0.09, 0.008, 0.024)
	ribT := mbokClamp(t*0.045, 0.001, 0.003)
	ribX := w * 0.12
	ribDrop := 0.5 * t
	ribTail := mbokClamp(h*0.24, 0.025, 0.075)
	// Segment emerging from page block down to desk.
	cover.AddBox(ribX-0.5*ribW, ribX+0.5*ribW, 0, ribDrop, z1-0.006, z1+ribT*2.2)
	// Segment lying flat on the desk with forked swallowtail end.
	flatZ0 := z1 + ribT*2.2
	flatZ1 := flatZ0 + ribTail
	cover.AddBox(ribX-0.5*ribW, ribX+0.5*ribW, 0, ribT, flatZ0, flatZ1)
	// Left and right swallowtail prongs.
	prongLen := ribW * 0.65
	prongW := ribW * 0.36
	cover.AddBox(ribX-0.5*ribW, ribX-0.5*ribW+prongW, 0, ribT, flatZ1, flatZ1+prongLen)
	cover.AddBox(ribX+0.5*ribW-prongW, ribX+0.5*ribW, 0, ribT, flatZ1, flatZ1+prongLen)
}

// mbokBuildStack generates a deterministic pile of 2..8 varied-size hardcover books stacked on Y = 0.
func mbokBuildStack(cover, pages, trim *mbokBuilder, w, h, t float64, count int, seed int64) {
	rng := mbokNewRNG(seed)
	curY := 0.0

	for i := 0; i < count; i++ {
		// Gentle size taper from bottom to top with deterministic variation.
		frac := 0.0
		if count > 1 {
			frac = float64(i) / float64(count-1)
		}
		baseScale := 1.04 - 0.20*frac
		bw := w * baseScale * rng.RangeFloat(0.93, 1.07)
		bh := h * baseScale * rng.RangeFloat(0.93, 1.07)
		bt := t * rng.RangeFloat(0.84, 1.16)

		// Deterministic yaw rotation and slight horizontal offset for natural clutter.
		yawDeg := rng.RangeFloat(-18.0, 18.0)
		if i == 0 {
			yawDeg = rng.RangeFloat(-6.0, 6.0)
		}
		yawRad := yawDeg * math.Pi / 180.0
		ox := rng.RangeFloat(-0.04, 0.04) * w
		oz := rng.RangeFloat(-0.04, 0.04) * h
		if i == 0 {
			ox, oz = 0, 0
		}

		subCover := &mbokBuilder{}
		subPages := &mbokBuilder{}
		subTrim := &mbokBuilder{}
		withClasps := (i%2 == 0)
		mbokBuildHardcover(subCover, subPages, subTrim, bw, bh, bt, withClasps)

		cover.appendTransformed(subCover, yawRad, ox, curY, oz)
		pages.appendTransformed(subPages, yawRad, ox, curY, oz)
		trim.appendTransformed(subTrim, yawRad, ox, curY, oz)

		curY += bt
	}
}

// mbokBuildScroll generates a rolled parchment quest scroll with wooden end-dowels,
// a tied ribbon band, and a raised wax seal emblem resting on Y = 0.
func mbokBuildScroll(cover, pages, trim *mbokBuilder, w, h, t float64) {
	rollR := math.Max(t*0.55, w*0.14)
	rollLen := h
	z0, z1 := -0.5*rollLen, 0.5*rollLen
	cy := rollR

	// Wooden end-dowel rod running through the scroll and protruding past both ends.
	dowelR := rollR * 0.34
	dowelExt := mbokClamp(rollLen*0.14, 0.012, 0.045)
	finialR := mbokClamp(dowelR*1.65, dowelR*1.2, rollR*0.85)
	finialLen := mbokClamp(dowelExt*0.45, 0.006, 0.022)

	// Main dowel shaft.
	cover.AddCylinderZ(0, cy, z0-dowelExt, z1+dowelExt, dowelR, dowelR, mbokDowelSegs, true, true)
	// Turned decorative finials at both ends.
	cover.AddCylinderZ(0, cy, z0-dowelExt-finialLen, z0-dowelExt, finialR*0.72, finialR, mbokDowelSegs, true, true)
	cover.AddCylinderZ(0, cy, z1+dowelExt, z1+dowelExt+finialLen, finialR, finialR*0.72, mbokDowelSegs, true, true)

	// Rolled parchment cylinder body with concentric inner roll layers visible at the ends.
	pages.AddCylinderZ(0, cy, z0, z1, rollR, rollR, mbokRollSegs, true, true)
	// Slight stepped parchment edge overlap flap along the side (+X) so it clearly reads as rolled paper.
	flapThick := mbokClamp(rollR*0.10, 0.0015, 0.004)
	flapH := rollR * 0.42
	pages.AddBox(rollR-flapThick*0.4, rollR+flapThick, cy-flapH*0.45, cy+flapH*0.45, z0+0.002, z1-0.002)

	// Tied ribbon band snugly wrapping around the center (Z = 0) of the scroll.
	bandW := mbokClamp(rollLen*0.11, 0.010, 0.032)
	bandR := rollR + mbokClamp(rollR*0.07, 0.0012, 0.0035)
	trim.AddCylinderZ(0, cy, -0.5*bandW, 0.5*bandW, bandR, bandR, mbokRollSegs, true, true)

	// Short ribbon tails draped to one side (+X) near the desk surface.
	tailW := bandW * 0.42
	tailT := mbokClamp(rollR*0.05, 0.001, 0.0025)
	tailLen := rollR * 1.15
	trim.AddBox(rollR*0.4, rollR*0.4+tailLen, 0, tailT, -tailW*1.1, -tailW*0.1)
	trim.AddBox(rollR*0.4, rollR*0.4+tailLen*0.85, 0, tailT, tailW*0.1, tailW*1.1)

	// Raised wax seal emblem on top of the ribbon band at (0, cy + bandR, 0).
	sealR := mbokClamp(bandW*0.68, 0.008, 0.022)
	sealH := mbokClamp(rollR*0.16, 0.0025, 0.007)
	sealBaseY := cy + bandR - sealH*0.25
	trim.AddCylinderY(0, 0, sealBaseY, sealBaseY+sealH, sealR, sealR*0.88, mbokSealSegs, true, true)
	// Embossed inner ring/crest on the wax seal.
	trim.AddCylinderY(0, 0, sealBaseY+sealH, sealBaseY+sealH*1.38, sealR*0.58, sealR*0.52, 6, false, true)
}

// BuildMeshBook generates a procedural book or scroll prop mesh and returns the scene model and report.
func BuildMeshBook(opts MeshBookOptions) (*scenemodel.Built, MeshBookReport, error) {
	o, err := mbokResolveOptions(opts)
	if err != nil {
		return nil, MeshBookReport{}, err
	}

	coverB := &mbokBuilder{}
	pagesB := &mbokBuilder{}
	trimB := &mbokBuilder{}
	gemB := &mbokBuilder{}

	switch o.style {
	case "tome":
		mbokBuildHardcover(coverB, pagesB, trimB, o.width, o.height, o.thickness, true)
	case "open":
		mbokBuildOpen(coverB, pagesB, trimB, o.width, o.height, o.thickness)
	case "grimoire":
		mbokBuildGrimoire(coverB, pagesB, trimB, gemB, o.width, o.height, o.thickness)
	case "stack":
		mbokBuildStack(coverB, pagesB, trimB, o.width, o.height, o.thickness, o.count, o.seed)
	case "scroll":
		mbokBuildScroll(coverB, pagesB, trimB, o.width, o.height, o.thickness)
	}

	type mbokSlot struct {
		name      string
		builder   *mbokBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mbokSlot{
		{
			name:      "cover",
			builder:   coverB,
			color:     o.coverColor,
			roughness: mbokCoverRoughness,
			metallic:  0,
		},
		{
			name:      "pages",
			builder:   pagesB,
			color:     o.pageColor,
			roughness: mbokPageRoughness,
			metallic:  0,
		},
		{
			name:      "trim",
			builder:   trimB,
			color:     o.trimColor,
			roughness: mbokTrimRoughness,
			metallic:  mbokTrimMetallic,
		},
	}

	hasEmissive := false
	if len(gemB.pos) > 0 {
		gemCol := math3d.Vec4{X: 0.05, Y: 0.24, Z: 0.36, W: 1.0}
		gemEmissive := math3d.Vec3{}
		if o.glow {
			gemCol = math3d.Vec4{X: 0.14, Y: 0.68, Z: 0.95, W: 1.0}
			gemEmissive = math3d.Vec3{X: 0.25, Y: 1.35, Z: 2.25}
			hasEmissive = true
		}
		slots = append(slots, mbokSlot{
			name:      "gem",
			builder:   gemB,
			color:     gemCol,
			roughness: mbokGemRoughness,
			metallic:  mbokGemMetallic,
			emissive:  gemEmissive,
		})
	} else if o.glow {
		// When -lit is requested on non-grimoire styles, give the trim a subtle arcane glow.
		for i := range slots {
			if slots[i].name == "trim" {
				slots[i].emissive = math3d.Vec3{
					X: slots[i].color.X * 1.4,
					Y: slots[i].color.Y * 1.4,
					Z: slots[i].color.Z * 1.4,
				}
				hasEmissive = true
			}
		}
	}

	// Ground the assembled prop so BoundsMin[1] == 0 exactly.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	parts := make([]scenemodel.Part, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mbokCleanZero(bMin[axis])
		bMax[axis] = mbokCleanZero(bMax[axis])
	}

	nodeName := "book_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshBookReport{}, err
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

	reportCount := 1
	if o.style == "stack" {
		reportCount = o.count
	}

	report := MeshBookReport{
		Style:       o.style,
		Width:       o.width,
		Height:      o.height,
		Thickness:   o.thickness,
		Count:       reportCount,
		Glow:        o.glow,
		HasEmissive: hasEmissive,
		Seed:        o.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshBookGLB generates a procedural book or scroll prop and writes it atomically as a GLB file.
func WriteMeshBookGLB(outPath string, opts MeshBookOptions) (MeshBookReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshBookReport{}, fmt.Errorf("gen mesh book: output path is required")
	}
	built, report, err := BuildMeshBook(opts)
	if err != nil {
		return MeshBookReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBookReport{}, fmt.Errorf("gen mesh book: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBookReport{}, err
	}
	if err := mbokWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBookReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mbokWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbook-*.tmp")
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
