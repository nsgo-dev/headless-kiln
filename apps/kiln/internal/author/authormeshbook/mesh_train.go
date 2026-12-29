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

// Supported procedural rail-vehicle rolling-stock styles for BuildMeshTrain and WriteMeshTrainGLB.
const (
	MeshTrainStyleSteam  = "steam"
	MeshTrainStyleBoxcar = "boxcar"
	MeshTrainStyleMetro  = "metro"
	MeshTrainStyleBullet = "bullet"
	MeshTrainStyleTram   = "tram"
)

const (
	mtrnTrainDefaultStyle = MeshTrainStyleSteam
	mtrnTrainDefaultLit   = true

	mtrnTrainDefaultLengthSteam  = 11.0
	mtrnTrainDefaultLengthBoxcar = 11.2
	mtrnTrainDefaultLengthMetro  = 11.8
	mtrnTrainDefaultLengthBullet = 12.4
	mtrnTrainDefaultLengthTram   = 9.8

	mtrnTrainTrackHalfGauge = 0.72 // standard gauge 1.435m half-width
	mtrnTrainWheelSegs      = 20
	mtrnTrainCylSegs        = 24
	mtrnTrainSmallSegs      = 14
)

// MeshTrainStyles returns all supported rail-vehicle styles in canonical order.
func MeshTrainStyles() []string {
	return []string{
		MeshTrainStyleSteam,
		MeshTrainStyleBoxcar,
		MeshTrainStyleMetro,
		MeshTrainStyleBullet,
		MeshTrainStyleTram,
	}
}

// MeshTrainOptions configures BuildMeshTrain and WriteMeshTrainGLB.
type MeshTrainOptions struct {
	Style      string  `json:"style,omitempty"`
	Length     float64 `json:"length,omitempty"`
	Lit        bool    `json:"lit,omitempty"`
	BodyColor  string  `json:"bodyColor,omitempty"`
	TrimColor  string  `json:"trimColor,omitempty"`
	WheelColor string  `json:"wheelColor,omitempty"`
}

// DefaultMeshTrainOptions returns default options for procedural rail-vehicle generation.
func DefaultMeshTrainOptions() MeshTrainOptions {
	return MeshTrainOptions{
		Style:  mtrnTrainDefaultStyle,
		Length: 0,
		Lit:    mtrnTrainDefaultLit,
	}
}

// MeshTrainReport summarizes geometry, materials, and world bounds of a generated train car.
type MeshTrainReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtrnTrainStyleSpec struct {
	defaultLength float64
	bodyHex       string
	trimHex       string
	wheelHex      string
	bodyRough     float32
	bodyMetal     float32
	trimRough     float32
	trimMetal     float32
	windowLitCol  math3d.Vec4
	windowEmit    math3d.Vec3
	lightLitCol   math3d.Vec4
	lightEmit     math3d.Vec3
}

func mtrnTrainSpecForStyle(style string) mtrnTrainStyleSpec {
	switch style {
	case MeshTrainStyleSteam:
		return mtrnTrainStyleSpec{
			defaultLength: mtrnTrainDefaultLengthSteam,
			bodyHex:       "#1e2126",
			trimHex:       "#c89b3c",
			wheelHex:      "#363940",
			bodyRough:     0.48,
			bodyMetal:     0.55,
			trimRough:     0.24,
			trimMetal:     0.88,
			windowLitCol:  math3d.Vec4{X: 0.95, Y: 0.72, Z: 0.34, W: 1},
			windowEmit:    math3d.Vec3{X: 1.5, Y: 1.05, Z: 0.45},
			lightLitCol:   math3d.Vec4{X: 1.0, Y: 0.88, Z: 0.58, W: 1},
			lightEmit:     math3d.Vec3{X: 3.2, Y: 2.5, Z: 1.4},
		}
	case MeshTrainStyleBoxcar:
		return mtrnTrainStyleSpec{
			defaultLength: mtrnTrainDefaultLengthBoxcar,
			bodyHex:       "#8c3b2b",
			trimHex:       "#4a362c",
			wheelHex:      "#2c3036",
			bodyRough:     0.74,
			bodyMetal:     0.14,
			trimRough:     0.62,
			trimMetal:     0.32,
			windowLitCol:  math3d.Vec4{X: 0.92, Y: 0.66, Z: 0.30, W: 1},
			windowEmit:    math3d.Vec3{X: 1.2, Y: 0.8, Z: 0.3},
			lightLitCol:   math3d.Vec4{X: 0.95, Y: 0.32, Z: 0.18, W: 1},
			lightEmit:     math3d.Vec3{X: 2.4, Y: 0.65, Z: 0.25},
		}
	case MeshTrainStyleMetro:
		return mtrnTrainStyleSpec{
			defaultLength: mtrnTrainDefaultLengthMetro,
			bodyHex:       "#b6bec7",
			trimHex:       "#1e4d8c",
			wheelHex:      "#2e3238",
			bodyRough:     0.28,
			bodyMetal:     0.82,
			trimRough:     0.36,
			trimMetal:     0.38,
			windowLitCol:  math3d.Vec4{X: 0.85, Y: 0.92, Z: 1.0, W: 1},
			windowEmit:    math3d.Vec3{X: 1.25, Y: 1.4, Z: 1.65},
			lightLitCol:   math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1},
			lightEmit:     math3d.Vec3{X: 3.0, Y: 3.1, Z: 3.4},
		}
	case MeshTrainStyleBullet:
		return mtrnTrainStyleSpec{
			defaultLength: mtrnTrainDefaultLengthBullet,
			bodyHex:       "#e6eaef",
			trimHex:       "#18468f",
			wheelHex:      "#2a2e35",
			bodyRough:     0.20,
			bodyMetal:     0.24,
			trimRough:     0.28,
			trimMetal:     0.42,
			windowLitCol:  math3d.Vec4{X: 0.82, Y: 0.90, Z: 1.0, W: 1},
			windowEmit:    math3d.Vec3{X: 1.15, Y: 1.35, Z: 1.65},
			lightLitCol:   math3d.Vec4{X: 0.94, Y: 0.97, Z: 1.0, W: 1},
			lightEmit:     math3d.Vec3{X: 3.4, Y: 3.5, Z: 3.8},
		}
	default: // tram
		return mtrnTrainStyleSpec{
			defaultLength: mtrnTrainDefaultLengthTram,
			bodyHex:       "#a82c24",
			trimHex:       "#e3c98d",
			wheelHex:      "#2d3138",
			bodyRough:     0.56,
			bodyMetal:     0.12,
			trimRough:     0.44,
			trimMetal:     0.34,
			windowLitCol:  math3d.Vec4{X: 0.98, Y: 0.80, Z: 0.42, W: 1},
			windowEmit:    math3d.Vec3{X: 1.65, Y: 1.25, Z: 0.55},
			lightLitCol:   math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.62, W: 1},
			lightEmit:     math3d.Vec3{X: 3.1, Y: 2.5, Z: 1.4},
		}
	}
}

type mtrnTrainResolvedOpts struct {
	style      string
	length     float64
	lit        bool
	spec       mtrnTrainStyleSpec
	bodyColor  math3d.Vec4
	trimColor  math3d.Vec4
	wheelColor math3d.Vec4
}

func mtrnTrainIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrnTrainCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrnTrainParseHexColor(label, raw string) (math3d.Vec4, error) {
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

func mtrnTrainResolveOptions(opts MeshTrainOptions) (mtrnTrainResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrnTrainDefaultStyle
	}
	switch style {
	case MeshTrainStyleSteam, MeshTrainStyleBoxcar, MeshTrainStyleMetro, MeshTrainStyleBullet, MeshTrainStyleTram:
	default:
		return mtrnTrainResolvedOpts{}, fmt.Errorf("gen mesh train: unsupported style %q (want steam, boxcar, metro, bullet, or tram)", opts.Style)
	}

	if !mtrnTrainIsFinite(opts.Length) || opts.Length < 0 {
		return mtrnTrainResolvedOpts{}, fmt.Errorf("gen mesh train: length must be finite and >= 0, got %v", opts.Length)
	}

	spec := mtrnTrainSpecForStyle(style)
	length := opts.Length
	if length == 0 {
		length = spec.defaultLength
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = spec.bodyHex
	}
	bodyCol, err := mtrnTrainParseHexColor("body-color", bodyHex)
	if err != nil {
		return mtrnTrainResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = spec.trimHex
	}
	trimCol, err := mtrnTrainParseHexColor("trim-color", trimHex)
	if err != nil {
		return mtrnTrainResolvedOpts{}, err
	}

	wheelHex := strings.TrimSpace(opts.WheelColor)
	if wheelHex == "" {
		wheelHex = spec.wheelHex
	}
	wheelCol, err := mtrnTrainParseHexColor("wheel-color", wheelHex)
	if err != nil {
		return mtrnTrainResolvedOpts{}, err
	}

	return mtrnTrainResolvedOpts{
		style:      style,
		length:     length,
		lit:        opts.Lit,
		spec:       spec,
		bodyColor:  bodyCol,
		trimColor:  trimCol,
		wheelColor: wheelCol,
	}, nil
}

// mtrnTrainVec3 is a float64 3D vector for geometry construction prior to float32 packing.
type mtrnTrainVec3 struct {
	x, y, z float64
}

func mtrnTrainV3(x, y, z float64) mtrnTrainVec3 { return mtrnTrainVec3{x: x, y: y, z: z} }

func (a mtrnTrainVec3) Add(b mtrnTrainVec3) mtrnTrainVec3 {
	return mtrnTrainVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func (a mtrnTrainVec3) Sub(b mtrnTrainVec3) mtrnTrainVec3 {
	return mtrnTrainVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func (a mtrnTrainVec3) Scale(s float64) mtrnTrainVec3 {
	return mtrnTrainVec3{a.x * s, a.y * s, a.z * s}
}

func (a mtrnTrainVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mtrnTrainVec3) Cross(b mtrnTrainVec3) mtrnTrainVec3 {
	return mtrnTrainVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func (a mtrnTrainVec3) Norm() mtrnTrainVec3 {
	l := a.Len()
	if l < 1e-12 {
		return mtrnTrainVec3{0, 1, 0}
	}
	return mtrnTrainVec3{a.x / l, a.y / l, a.z / l}
}

func (a mtrnTrainVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

// mtrnTrainBuilder accumulates indexed triangles for a single PBR material slot.
type mtrnTrainBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mtrnTrainBuilder) AddVert(p, n mtrnTrainVec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p.To32())
	b.nrm = append(b.nrm, n.Norm().To32())
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mtrnTrainBuilder) AddQuadFlat(p0, p1, p2, p3 mtrnTrainVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := b.AddVert(p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(p2, n, uv2[0], uv2[1])
	i3 := b.AddVert(p3, n, uv3[0], uv3[1])
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mtrnTrainBuilder) AddTriFlat(p0, p1, p2 mtrnTrainVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := b.AddVert(p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(p2, n, uv2[0], uv2[1])
	b.idx = append(b.idx, i0, i1, i2)
}

// addBox emits an axis-aligned outward-facing box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (b *mtrnTrainBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Y top
	b.AddQuadFlat(mtrnTrainV3(x0, y1, z1), mtrnTrainV3(x1, y1, z1), mtrnTrainV3(x1, y1, z0), mtrnTrainV3(x0, y1, z0), u00, u10, u11, u01)
	// -Y bottom
	b.AddQuadFlat(mtrnTrainV3(x0, y0, z0), mtrnTrainV3(x1, y0, z0), mtrnTrainV3(x1, y0, z1), mtrnTrainV3(x0, y0, z1), u00, u10, u11, u01)
	// +Z front
	b.AddQuadFlat(mtrnTrainV3(x0, y0, z1), mtrnTrainV3(x1, y0, z1), mtrnTrainV3(x1, y1, z1), mtrnTrainV3(x0, y1, z1), u00, u10, u11, u01)
	// -Z back
	b.AddQuadFlat(mtrnTrainV3(x1, y0, z0), mtrnTrainV3(x0, y0, z0), mtrnTrainV3(x0, y1, z0), mtrnTrainV3(x1, y1, z0), u00, u10, u11, u01)
	// +X right
	b.AddQuadFlat(mtrnTrainV3(x1, y0, z1), mtrnTrainV3(x1, y0, z0), mtrnTrainV3(x1, y1, z0), mtrnTrainV3(x1, y1, z1), u00, u10, u11, u01)
	// -X left
	b.AddQuadFlat(mtrnTrainV3(x0, y0, z0), mtrnTrainV3(x0, y0, z1), mtrnTrainV3(x0, y1, z1), mtrnTrainV3(x0, y1, z0), u00, u10, u11, u01)
}

// addBeam emits an outward-facing rectangular strut from p0 to p1 with half-extents halfW and halfH.
func (b *mtrnTrainBuilder) AddBeam(p0, p1 mtrnTrainVec3, halfW, halfH float64) {
	dir := p1.Sub(p0)
	if dir.Len() < 1e-8 || halfW <= 0 || halfH <= 0 {
		return
	}
	fwd := dir.Norm()
	upRef := mtrnTrainV3(0, 1, 0)
	if math.Abs(fwd.y) > 0.95 {
		upRef = mtrnTrainV3(1, 0, 0)
	}
	right := fwd.Cross(upRef).Norm().Scale(halfW)
	up := right.Cross(fwd).Norm().Scale(halfH)

	c00 := p0.Sub(right).Sub(up)
	c10 := p0.Add(right).Sub(up)
	c11 := p0.Add(right).Add(up)
	c01 := p0.Sub(right).Add(up)

	d00 := p1.Sub(right).Sub(up)
	d10 := p1.Add(right).Sub(up)
	d11 := p1.Add(right).Add(up)
	d01 := p1.Sub(right).Add(up)

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// Outward faces around fwd = p1 - p0 (right x up = -fwd? Wait: right = fwd x upRef, up = right x fwd => right x up = fwd).
	// Verify outward normal: (d10 - c10) x (c11 - c10) = fwd x (+2*up) = -right? No: right x up = fwd => fwd x up = -right.
	// So on +right side: (c10, d10, d11, c11) has normal (d10-c10)x(d11-c10) = fwd x (fwd + 2up) = -2*right (inward).
	// Reverse to (c10, c11, d11, d10) => (+up) x (+fwd) = +right (outward!).
	b.AddQuadFlat(c10, c11, d11, d10, u00, u10, u11, u01) // +right
	b.AddQuadFlat(c01, c00, d00, d01, u00, u10, u11, u01) // -right
	b.AddQuadFlat(c11, c01, d01, d11, u00, u10, u11, u01) // +up
	b.AddQuadFlat(c00, c10, d10, d00, u00, u10, u11, u01) // -up
	b.AddQuadFlat(c00, c01, c11, c10, u00, u10, u11, u01) // p0 cap (-fwd)
	b.AddQuadFlat(d10, d11, d01, d00, u00, u10, u11, u01) // p1 cap (+fwd)
}

// addCylinderX emits a cylinder/frustum aligned along the X axis from x0 to x1 (for wheels and axles).
func (b *mtrnTrainBuilder) AddCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if x1 <= x0 || segs < 3 {
		return
	}
	dx := x1 - x0
	dr := r0 - r1
	slopeLen := math.Sqrt(dx*dx + dr*dr)
	if slopeLen < 1e-12 {
		slopeLen = 1
	}
	nx := dr / slopeLen
	nr := dx / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Around +X axis: y = cy + ca*r, z = cz + sa*r
		n := mtrnTrainV3(nx, ca*nr, sa*nr).Norm()
		p0 := mtrnTrainV3(x0, cy+ca*r0, cz+sa*r0)
		p1 := mtrnTrainV3(x1, cy+ca*r1, cz+sa*r1)
		ring0[i] = b.AddVert(p0, n, u, 0)
		ring1[i] = b.AddVert(p1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		// Tangent along +ang is (0, -sa, ca); tangent along +X is (1, 0, 0).
		// (+ang) x (+X) = (0, ca, sa) = outward radial normal!
		b.idx = append(b.idx,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if cap0 && r0 > 1e-8 {
		n := mtrnTrainV3(-1, 0, 0)
		cIdx := b.AddVert(mtrnTrainV3(x0, cy, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(x0, cy+ca*r0, cz+sa*r0), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			// (rim[j]-c) x (rim[i]-c) points in -X.
			b.idx = append(b.idx, cIdx, rim[j], rim[i])
		}
	}

	if cap1 && r1 > 1e-8 {
		n := mtrnTrainV3(1, 0, 0)
		cIdx := b.AddVert(mtrnTrainV3(x1, cy, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(x1, cy+ca*r1, cz+sa*r1), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[i], rim[j])
		}
	}
}

// addCylinderY emits a cylinder/frustum aligned along the Y axis from y0 to y1.
func (b *mtrnTrainBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, cap0, cap1 bool) {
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
		n := mtrnTrainV3(ca*nr, ny, sa*nr).Norm()
		p0 := mtrnTrainV3(cx+ca*r0, y0, cz+sa*r0)
		p1 := mtrnTrainV3(cx+ca*r1, y1, cz+sa*r1)
		ring0[i] = b.AddVert(p0, n, u, 0)
		ring1[i] = b.AddVert(p1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		// Tangent along +ang is (-sa, 0, ca); tangent along +Y is (0, 1, 0).
		// (+Y) x (+ang) = (ca, 0, sa) = outward radial normal!
		b.idx = append(b.idx,
			ring0[i], ring1[i], ring1[i+1],
			ring0[i], ring1[i+1], ring0[i+1],
		)
	}

	if cap0 && r0 > 1e-8 {
		n := mtrnTrainV3(0, -1, 0)
		cIdx := b.AddVert(mtrnTrainV3(cx, y0, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(cx+ca*r0, y0, cz+sa*r0), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[i], rim[j])
		}
	}

	if cap1 && r1 > 1e-8 {
		n := mtrnTrainV3(0, 1, 0)
		cIdx := b.AddVert(mtrnTrainV3(cx, y1, cz), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(cx+ca*r1, y1, cz+sa*r1), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[j], rim[i])
		}
	}
}

// addCylinderZ emits a cylinder/frustum aligned along the Z axis from z0 to z1.
func (b *mtrnTrainBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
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
		n := mtrnTrainV3(ca*nr, sa*nr, nz).Norm()
		p0 := mtrnTrainV3(cx+ca*r0, cy+sa*r0, z0)
		p1 := mtrnTrainV3(cx+ca*r1, cy+sa*r1, z1)
		ring0[i] = b.AddVert(p0, n, u, 0)
		ring1[i] = b.AddVert(p1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.idx = append(b.idx,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if cap0 && r0 > 1e-8 {
		n := mtrnTrainV3(0, 0, -1)
		cIdx := b.AddVert(mtrnTrainV3(cx, cy, z0), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(cx+ca*r0, cy+sa*r0, z0), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[j], rim[i])
		}
	}

	if cap1 && r1 > 1e-8 {
		n := mtrnTrainV3(0, 0, 1)
		cIdx := b.AddVert(mtrnTrainV3(cx, cy, z1), n, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = b.AddVert(mtrnTrainV3(cx+ca*r1, cy+sa*r1, z1), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, rim[i], rim[j])
		}
	}
}

// addDomeY emits a smooth hemispherical dome sitting on yBase with radius r and height h.
func (b *mtrnTrainBuilder) addDomeY(cx, cz, yBase, r, h float64, segs, rings int) {
	if r <= 0 || h <= 0 || segs < 4 || rings < 2 {
		return
	}
	grid := make([][]uint32, rings+1)
	for ri := 0; ri <= rings; ri++ {
		v := float64(ri) / float64(rings)
		phi := v * (math.Pi / 2)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := r * cp
		y := yBase + h*sp
		row := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			u := float64(si) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mtrnTrainV3(ca*cp/r, sp/h, sa*cp/r).Norm()
			row[si] = b.AddVert(mtrnTrainV3(cx+ca*rad, y, cz+sa*rad), n, u, v)
		}
		grid[ri] = row
	}
	for ri := 0; ri < rings; ri++ {
		for si := 0; si < segs; si++ {
			a := grid[ri][si]
			bIdx := grid[ri][si+1]
			c := grid[ri+1][si+1]
			d := grid[ri+1][si]
			b.idx = append(b.idx, a, d, c, a, c, bIdx)
		}
	}
}

// addLoftZ lofts closed 2D cross-section rings ordered counter-clockwise in the XY plane along increasing Z.
func (b *mtrnTrainBuilder) AddLoftZ(rings [][]mtrnTrainVec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nPts := len(rings[0])
	if nPts < 3 {
		return
	}
	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		v0 := float64(ri) / float64(len(rings)-1)
		v1 := float64(ri+1) / float64(len(rings)-1)
		for si := 0; si < nPts; si++ {
			sj := (si + 1) % nPts
			u0 := float64(si) / float64(nPts)
			u1 := float64(si+1) / float64(nPts)
			// CCW in XY: (r0[si], r0[sj], r1[sj], r1[si]) has outward normal.
			b.AddQuadFlat(r0[si], r0[sj], r1[sj], r1[si],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if capStart {
		r0 := rings[0]
		var c mtrnTrainVec3
		for _, p := range r0 {
			c = c.Add(p)
		}
		c = c.Scale(1.0 / float64(nPts))
		for si := 0; si < nPts; si++ {
			sj := (si + 1) % nPts
			b.AddTriFlat(c, r0[sj], r0[si], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd {
		rLast := rings[len(rings)-1]
		var c mtrnTrainVec3
		for _, p := range rLast {
			c = c.Add(p)
		}
		c = c.Scale(1.0 / float64(nPts))
		for si := 0; si < nPts; si++ {
			sj := (si + 1) % nPts
			b.AddTriFlat(c, rLast[si], rLast[sj], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// mtrnTrainSlots groups the five PBR material builders shared by all train styles.
type mtrnTrainSlots struct {
	body  mtrnTrainBuilder
	trim  mtrnTrainBuilder
	wheel mtrnTrainBuilder
	glass mtrnTrainBuilder
	light mtrnTrainBuilder
}

// mtrnTrainAddFlangedWheelSet adds a left/right pair of flanged steel wheels connected by a solid axle.
// The wheel tread bottom sits at Y = 0.03 and flange bottom at Y = 0.0.
func (s *mtrnTrainSlots) addWheelSet(cz, rTread float64) {
	flangeR := rTread + 0.035
	cy := flangeR // flange bottom at Y = 0
	treadW := 0.13
	flangeW := 0.032

	// Axle
	s.wheel.AddCylinderX(-mtrnTrainTrackHalfGauge-treadW*0.65, mtrnTrainTrackHalfGauge+treadW*0.65, cy, cz, 0.065, 0.065, 12, true, true)

	for _, side := range []float64{-1, 1} {
		cx := side * mtrnTrainTrackHalfGauge
		x0 := cx - treadW*0.5
		x1 := cx + treadW*0.5
		// Main wheel tread
		s.wheel.AddCylinderX(x0, x1, cy, cz, rTread, rTread, mtrnTrainWheelSegs, true, true)
		// Inner flange (toward track centerline)
		if side > 0 {
			s.wheel.AddCylinderX(x0-flangeW, x0+0.005, cy, cz, flangeR, flangeR, mtrnTrainWheelSegs, true, true)
			// Outer hub cap
			s.wheel.AddCylinderX(x1-0.005, x1+0.05, cy, cz, rTread*0.32, rTread*0.26, 12, true, true)
		} else {
			s.wheel.AddCylinderX(x1-0.005, x1+flangeW, cy, cz, flangeR, flangeR, mtrnTrainWheelSegs, true, true)
			// Outer hub cap
			s.wheel.AddCylinderX(x0-0.05, x0+0.005, cy, cz, rTread*0.26, rTread*0.32, 12, true, true)
		}
	}
}

// addBogie builds a 4-wheel railway bogie truck centered at cz.
func (s *mtrnTrainSlots) addBogie(cz, rTread, axleSpan float64) {
	halfSpan := axleSpan * 0.5
	s.addWheelSet(cz-halfSpan, rTread)
	s.addWheelSet(cz+halfSpan, rTread)

	cy := rTread + 0.035
	frameW := 0.12
	frameY0 := cy - 0.12
	frameY1 := cy + 0.22
	for _, side := range []float64{-1, 1} {
		fx := side * (mtrnTrainTrackHalfGauge + 0.14)
		s.wheel.AddBox(fx-frameW*0.5, fx+frameW*0.5, frameY0, frameY1, cz-halfSpan-0.24, cz+halfSpan+0.24)
		// Suspension coil spring box at bogie center
		s.wheel.AddBox(fx-frameW*0.65, fx+frameW*0.65, frameY0-0.04, frameY1+0.08, cz-0.24, cz+0.24)
	}
	// Transverse bolster beam connecting side frames
	s.wheel.AddBox(-mtrnTrainTrackHalfGauge-0.16, mtrnTrainTrackHalfGauge+0.16, cy+0.10, cy+0.30, cz-0.22, cz+0.22)
}

// addCoupler emits a railway knuckle coupler assembly extending from zBase in direction dirZ (+1 or -1).
func (s *mtrnTrainSlots) addCoupler(zBase, yCenter, dirZ float64) {
	zTip := zBase + dirZ*0.42
	zMin, zMax := zBase, zTip
	if zMin > zMax {
		zMin, zMax = zMax, zMin
	}
	// Drawbar shank
	s.wheel.AddBox(-0.08, 0.08, yCenter-0.07, yCenter+0.07, zMin, zMax)
	// Knuckle head
	headZ0 := zTip - dirZ*0.14
	headZ1 := zTip + dirZ*0.08
	if headZ0 > headZ1 {
		headZ0, headZ1 = headZ1, headZ0
	}
	s.wheel.AddBox(-0.15, 0.15, yCenter-0.12, yCenter+0.12, headZ0, headZ1)
	// Side buffer pads
	for _, side := range []float64{-1, 1} {
		bx := side * 0.84
		bz0 := zBase
		bz1 := zBase + dirZ*0.24
		if bz0 > bz1 {
			bz0, bz1 = bz1, bz0
		}
		s.wheel.AddCylinderZ(bx, yCenter+0.04, bz0, bz1, 0.11, 0.14, 12, true, true)
	}
}

// mtrnTrainBuildSteam constructs an iconic Western/steampunk steam locomotive facing +Z.
func mtrnTrainBuildSteam(s *mtrnTrainSlots, o mtrnTrainResolvedOpts) {
	L := o.length
	halfL := L * 0.5
	scaleZ := L / mtrnTrainDefaultLengthSteam

	// Underframe chassis beam
	frameZ0 := -halfL + 0.35*scaleZ
	frameZ1 := halfL - 1.15*scaleZ
	s.wheel.AddBox(-0.98, 0.98, 0.84, 1.16, frameZ0, frameZ1)
	// Front heavy buffer beam
	s.body.AddBox(-1.32, 1.32, 0.72, 1.18, frameZ1-0.28*scaleZ, frameZ1+0.18*scaleZ)
	// Side running boards / walkways along the boiler
	for _, side := range []float64{-1, 1} {
		x0 := side * 0.96
		x1 := side * 1.32
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		s.body.AddBox(x0, x1, 1.50, 1.58, -halfL+3.1*scaleZ, frameZ1)
	}

	// Drive wheels (3 large flanged axles) + coupling rods
	driveR := 0.68
	driveCenterY := driveR + 0.035
	driveZs := [3]float64{
		-halfL + 3.4*scaleZ,
		-halfL + 5.1*scaleZ,
		-halfL + 6.8*scaleZ,
	}
	for _, dz := range driveZs {
		s.addWheelSet(dz, driveR)
	}
	// Horizontal brass/steel coupling rods & front steam cylinders on both sides
	cylZ0 := driveZs[2] + 0.95*scaleZ
	cylZ1 := cylZ0 + 1.15*scaleZ
	for _, side := range []float64{-1, 1} {
		rodX := side * (mtrnTrainTrackHalfGauge + 0.13)
		// Main coupling rod spanning all 3 drive wheels
		s.trim.AddBeam(
			mtrnTrainV3(rodX, driveCenterY-0.22, driveZs[0]),
			mtrnTrainV3(rodX, driveCenterY-0.22, driveZs[2]),
			0.035, 0.055,
		)
		// Piston connecting rod into front steam cylinder
		s.trim.AddBeam(
			mtrnTrainV3(rodX+side*0.05, driveCenterY-0.22, driveZs[1]),
			mtrnTrainV3(rodX+side*0.09, driveCenterY-0.06, cylZ0),
			0.03, 0.045,
		)
		// Steam piston cylinder
		s.body.AddCylinderZ(side*1.06, driveCenterY-0.06, cylZ0, cylZ1, 0.28, 0.28, 16, true, true)
		s.trim.AddCylinderZ(side*1.06, driveCenterY-0.06, cylZ1-0.04, cylZ1+0.03, 0.30, 0.25, 16, true, true)
	}

	// Front 4-wheel pilot truck under smokebox
	pilotZ := frameZ1 - 0.55*scaleZ
	s.addBogie(pilotZ, 0.34, 1.05*scaleZ)

	// Cylindrical boiler barrel (along +Z)
	boilerY := 2.18
	boilerR := 0.86
	boilerZ0 := -halfL + 3.05*scaleZ
	boilerZ1 := frameZ1 - 0.12*scaleZ
	s.body.AddCylinderZ(0, boilerY, boilerZ0, boilerZ1, boilerR, boilerR, mtrnTrainCylSegs, true, true)

	// Smokebox front ring & convex iron front door
	s.body.AddCylinderZ(0, boilerY, boilerZ1-0.02, boilerZ1+0.14, boilerR*0.92, boilerR*0.72, mtrnTrainCylSegs, true, true)
	s.trim.AddCylinderZ(0, boilerY, boilerZ1+0.12, boilerZ1+0.20, 0.22, 0.16, 16, true, true)

	// Brass boiler bands (decorative rings)
	for i := 0; i < 4; i++ {
		t := 0.14 + float64(i)*0.24
		bz := boilerZ0 + t*(boilerZ1-boilerZ0)
		s.trim.AddCylinderZ(0, boilerY, bz-0.045, bz+0.045, boilerR+0.025, boilerR+0.025, mtrnTrainCylSegs, true, true)
	}

	// Flared Western smokestack funnel at front top of smokebox
	stackZ := boilerZ1 - 0.72*scaleZ
	stackBaseY := boilerY + boilerR - 0.12
	s.body.AddCylinderY(0, stackZ, stackBaseY, stackBaseY+0.62, 0.24, 0.19, 18, true, true)
	s.body.AddCylinderY(0, stackZ, stackBaseY+0.60, stackBaseY+1.32, 0.19, 0.44, 18, true, true)
	s.trim.AddCylinderY(0, stackZ, stackBaseY+1.26, stackBaseY+1.40, 0.46, 0.42, 18, true, true)

	// Steam dome (tall brass-capped dome) and sand dome along boiler spine
	steamDomeZ := boilerZ0 + 0.34*(boilerZ1-boilerZ0)
	s.body.AddCylinderY(0, steamDomeZ, boilerY+boilerR-0.14, boilerY+boilerR+0.54, 0.36, 0.34, 18, true, true)
	s.trim.addDomeY(0, steamDomeZ, boilerY+boilerR+0.52, 0.35, 0.28, 18, 8)

	sandDomeZ := boilerZ0 + 0.62*(boilerZ1-boilerZ0)
	s.body.AddCylinderY(0, sandDomeZ, boilerY+boilerR-0.14, boilerY+boilerR+0.44, 0.34, 0.32, 18, true, true)
	s.trim.addDomeY(0, sandDomeZ, boilerY+boilerR+0.42, 0.33, 0.22, 18, 8)

	// Brass locomotive bell between sand dome and smokestack
	bellZ := boilerZ0 + 0.78*(boilerZ1-boilerZ0)
	s.trim.AddCylinderY(0, bellZ, boilerY+boilerR+0.08, boilerY+boilerR+0.34, 0.18, 0.10, 14, true, true)
	s.wheel.AddBox(-0.24, -0.18, boilerY+boilerR-0.06, boilerY+boilerR+0.38, bellZ-0.04, bellZ+0.04)
	s.wheel.AddBox(0.18, 0.24, boilerY+boilerR-0.06, boilerY+boilerR+0.38, bellZ-0.04, bellZ+0.04)

	// Glowing brass headlamp mounted at top-front of smokebox
	lampY := boilerY + boilerR + 0.18
	lampZ0 := boilerZ1 - 0.18
	lampZ1 := boilerZ1 + 0.28
	// Bracket shelf
	s.wheel.AddBox(-0.28, 0.28, lampY-0.28, lampY-0.20, lampZ0-0.06, lampZ1+0.04)
	// Brass housing box + circular bezel
	s.trim.AddBox(-0.24, 0.24, lampY-0.20, lampY+0.26, lampZ0, lampZ1-0.04)
	s.trim.AddCylinderZ(0, lampY+0.03, lampZ1-0.06, lampZ1+0.06, 0.21, 0.23, 18, true, true)
	// Glowing lens face
	s.light.AddCylinderZ(0, lampY+0.03, lampZ1+0.04, lampZ1+0.09, 0.17, 0.16, 18, true, true)

	// Triangular front cowcatcher (pilot) grille extending to +halfL
	cowZBack := frameZ1 + 0.12*scaleZ
	cowZTip := halfL
	cowYTop := 0.96
	cowYBot := 0.14
	cowHalfW := 1.24
	// Outer triangular frame bars
	s.wheel.AddBeam(mtrnTrainV3(-cowHalfW, cowYBot, cowZBack), mtrnTrainV3(0, cowYBot, cowZTip), 0.055, 0.055)
	s.wheel.AddBeam(mtrnTrainV3(cowHalfW, cowYBot, cowZBack), mtrnTrainV3(0, cowYBot, cowZTip), 0.055, 0.055)
	s.wheel.AddBeam(mtrnTrainV3(-cowHalfW, cowYTop, cowZBack), mtrnTrainV3(0, cowYBot+0.08, cowZTip), 0.05, 0.05)
	s.wheel.AddBeam(mtrnTrainV3(cowHalfW, cowYTop, cowZBack), mtrnTrainV3(0, cowYBot+0.08, cowZTip), 0.05, 0.05)
	s.wheel.AddBeam(mtrnTrainV3(0, cowYTop, cowZBack), mtrnTrainV3(0, cowYBot, cowZTip), 0.06, 0.06)
	// Slanted grille slats
	const slats = 5
	for i := 1; i <= slats; i++ {
		t := float64(i) / float64(slats+1)
		for _, side := range []float64{-1, 1} {
			pTop := mtrnTrainV3(side*cowHalfW*t, cowYTop, cowZBack)
			pBot := mtrnTrainV3(side*cowHalfW*t, cowYBot, cowZBack+(1-t)*(cowZTip-cowZBack))
			s.wheel.AddBeam(pTop, pBot, 0.03, 0.03)
		}
	}

	// Engineer Cab at rear (-Z)
	cabZ0 := -halfL + 0.42*scaleZ
	cabZ1 := boilerZ0 + 0.10*scaleZ
	cabW := 1.38
	cabY0 := 1.16
	cabY1 := 3.55
	// Lower solid cab waist
	s.body.AddBox(-cabW, cabW, cabY0, 2.32, cabZ0, cabZ1)
	// Upper cab corner posts & header
	s.body.AddBox(-cabW, cabW, 3.22, cabY1, cabZ0, cabZ1)
	s.body.AddBox(-cabW, cabW, 2.32, 3.22, cabZ0, cabZ0+0.24)
	s.body.AddBox(-cabW, cabW, 2.32, 3.22, cabZ1-0.24, cabZ1)
	// Cab side windows (illuminated when -lit)
	winZ0 := cabZ0 + 0.28
	winZ1 := cabZ1 - 0.28
	winMid := (winZ0 + winZ1) * 0.5
	s.body.AddBox(-cabW, cabW, 2.32, 3.22, winMid-0.06, winMid+0.06)
	for _, side := range []float64{-1, 1} {
		wx0 := side * (cabW - 0.08)
		wx1 := side * (cabW + 0.02)
		if wx0 > wx1 {
			wx0, wx1 = wx1, wx0
		}
		s.glass.AddBox(wx0, wx1, 2.38, 3.16, winZ0, winMid-0.08)
		s.glass.AddBox(wx0, wx1, 2.38, 3.16, winMid+0.08, winZ1)
		// Brass window frames
		s.trim.AddBox(wx0-0.01, wx1+0.01, 2.34, 2.40, winZ0, winZ1)
		s.trim.AddBox(wx0-0.01, wx1+0.01, 3.14, 3.20, winZ0, winZ1)
	}
	// Arched overhanging cab roof
	roofZ0 := cabZ0 - 0.32*scaleZ
	roofZ1 := cabZ1 + 0.22*scaleZ
	s.body.AddBox(-cabW-0.16, cabW+0.16, cabY1, cabY1+0.16, roofZ0, roofZ1)
	s.body.AddBox(-cabW+0.18, cabW-0.18, cabY1+0.16, cabY1+0.30, roofZ0+0.08, roofZ1-0.08)
	// Roof brass vent cap
	s.trim.AddBox(-0.36, 0.36, cabY1+0.30, cabY1+0.42, (cabZ0+cabZ1)*0.5-0.35, (cabZ0+cabZ1)*0.5+0.35)

	// Rear coupler (to connect to tender)
	s.addCoupler(frameZ0, 0.96, -1)
}

// mtrnTrainBuildBoxcar constructs a classic railway freight boxcar wagon facing +Z.
func mtrnTrainBuildBoxcar(s *mtrnTrainSlots, o mtrnTrainResolvedOpts) {
	L := o.length
	halfL := L * 0.5
	bodyZ0 := -halfL + 0.48
	bodyZ1 := halfL - 0.48
	bodyL := bodyZ1 - bodyZ0
	if bodyL < 1.2 {
		bodyZ0 = -halfL * 0.85
		bodyZ1 = halfL * 0.85
		bodyL = bodyZ1 - bodyZ0
	}

	// Twin 4-wheel bogie trucks
	bogieOff := bodyL * 0.33
	axleSpan := math.Min(1.55, bodyL*0.20)
	s.addBogie(-bogieOff, 0.42, axleSpan)
	s.addBogie(bogieOff, 0.42, axleSpan)

	// Steel underframe sill + underbelly air brake tank
	s.wheel.AddBox(-1.38, 1.38, 0.94, 1.14, bodyZ0-0.06, bodyZ1+0.06)
	s.wheel.AddCylinderZ(0.45, 0.72, -1.1, 1.1, 0.20, 0.20, 14, true, true)
	s.wheel.AddBox(-0.65, -0.15, 0.64, 0.94, -0.8, 0.8)

	// Main wooden/corrugated boxcar body
	halfW := 1.46
	yBot := 1.14
	yTop := 3.62
	s.body.AddBox(-halfW, halfW, yBot, yTop, bodyZ0, bodyZ1)

	// Structural vertical side ribs / pilasters
	ribCount := 8
	for i := 0; i <= ribCount; i++ {
		t := float64(i) / float64(ribCount)
		rz := bodyZ0 + 0.14 + t*(bodyL-0.28)
		// Skip central sliding door opening
		if math.Abs(rz) < bodyL*0.14 {
			continue
		}
		for _, side := range []float64{-1, 1} {
			rx0 := side * halfW
			rx1 := side * (halfW + 0.055)
			if rx0 > rx1 {
				rx0, rx1 = rx1, rx0
			}
			s.trim.AddBox(rx0, rx1, yBot, yTop, rz-0.05, rz+0.05)
		}
	}

	// Horizontal corrugated ribs on front and rear bulkheads
	for i := 1; i <= 5; i++ {
		ry := yBot + float64(i)*(yTop-yBot)/6.0
		s.trim.AddBox(-halfW+0.08, halfW-0.08, ry-0.04, ry+0.04, bodyZ1, bodyZ1+0.05)
		s.trim.AddBox(-halfW+0.08, halfW-0.08, ry-0.04, ry+0.04, bodyZ0-0.05, bodyZ0)
	}

	// Sliding side cargo doors on both +X and -X sides
	doorHalfZ := math.Min(1.25, bodyL*0.13)
	for _, side := range []float64{-1, 1} {
		dx0 := side * halfW
		dx1 := side * (halfW + 0.09)
		if dx0 > dx1 {
			dx0, dx1 = dx1, dx0
		}
		// Door panel
		s.body.AddBox(dx0, dx1, yBot+0.08, yTop-0.14, -doorHalfZ, doorHalfZ)
		// Door trim frame & vertical center seam
		s.trim.AddBox(dx0, dx1+side*0.02, yBot+0.08, yBot+0.16, -doorHalfZ, doorHalfZ)
		s.trim.AddBox(dx0, dx1+side*0.02, yTop-0.22, yTop-0.14, -doorHalfZ, doorHalfZ)
		s.trim.AddBox(dx0, dx1+side*0.02, yBot+0.08, yTop-0.14, -doorHalfZ, -doorHalfZ+0.08)
		s.trim.AddBox(dx0, dx1+side*0.02, yBot+0.08, yTop-0.14, doorHalfZ-0.08, doorHalfZ)
		// Upper & lower steel slide rails extending past the door
		railZ0 := -doorHalfZ * 1.1
		railZ1 := doorHalfZ * 2.1
		s.wheel.AddBox(dx0, dx1+side*0.04, yTop-0.12, yTop-0.04, railZ0, railZ1)
		s.wheel.AddBox(dx0, dx1+side*0.04, yBot-0.02, yBot+0.06, railZ0, railZ1)
	}

	// Gently pitched gable roof (lofted along Z)
	roofPeak := yTop + 0.30
	roofOver := halfW + 0.08
	roofRing := func(z float64) []mtrnTrainVec3 {
		return []mtrnTrainVec3{
			mtrnTrainV3(-roofOver, yTop, z),
			mtrnTrainV3(roofOver, yTop, z),
			mtrnTrainV3(roofOver, yTop+0.08, z),
			mtrnTrainV3(0, roofPeak, z),
			mtrnTrainV3(-roofOver, yTop+0.08, z),
		}
	}
	s.body.AddLoftZ([][]mtrnTrainVec3{roofRing(bodyZ0 - 0.08), roofRing(bodyZ1 + 0.08)}, true, true)

	// Elevated roof walk (catwalk planks along center ridge)
	s.trim.AddBox(-0.34, 0.34, roofPeak, roofPeak+0.08, bodyZ0-0.12, bodyZ1+0.12)
	for i := 0; i <= 6; i++ {
		sz := bodyZ0 + float64(i)*bodyL/6.0
		s.wheel.AddBox(-0.32, 0.32, roofPeak-0.06, roofPeak, sz-0.04, sz+0.04)
	}

	// End access ladders (diagonal opposite corners)
	for _, end := range []struct {
		zSign float64
		xPos  float64
	}{
		{1, 1.05},
		{-1, -1.05},
	} {
		lz := end.zSign * (bodyZ1 + 0.08)
		s.wheel.AddBox(end.xPos-0.22, end.xPos-0.17, yBot, yTop+0.12, lz-0.03, lz+0.03)
		s.wheel.AddBox(end.xPos+0.17, end.xPos+0.22, yBot, yTop+0.12, lz-0.03, lz+0.03)
		for r := 0; r < 7; r++ {
			ry := yBot + 0.24 + float64(r)*0.36
			s.wheel.AddBox(end.xPos-0.20, end.xPos+0.20, ry-0.02, ry+0.02, lz-0.025, lz+0.025)
		}
	}

	// Corner end marker lanterns (glow when -lit=true)
	for _, zSign := range []float64{-1, 1} {
		for _, xSign := range []float64{-1, 1} {
			lx := xSign * (halfW - 0.16)
			lz0 := zSign * bodyZ1
			lz1 := zSign * (bodyZ1 + 0.10)
			if lz0 > lz1 {
				lz0, lz1 = lz1, lz0
			}
			s.wheel.AddBox(lx-0.08, lx+0.08, yTop-0.28, yTop-0.10, lz0, lz1)
			s.light.AddBox(lx-0.055, lx+0.055, yTop-0.25, yTop-0.13, lz0-0.02, lz1+0.02)
		}
	}

	// Front and rear knuckle couplers
	s.addCoupler(bodyZ1, 0.98, 1)
	s.addCoupler(bodyZ0, 0.98, -1)
}

// mtrnTrainBuildMetro constructs a modern stainless-steel subway / commuter railcar facing +Z.
func mtrnTrainBuildMetro(s *mtrnTrainSlots, o mtrnTrainResolvedOpts) {
	L := o.length
	halfL := L * 0.5
	bodyZ0 := -halfL + 0.36
	bodyZ1 := halfL - 0.36
	bodyL := bodyZ1 - bodyZ0
	if bodyL < 1.5 {
		bodyZ0 = -halfL * 0.9
		bodyZ1 = halfL * 0.9
		bodyL = bodyZ1 - bodyZ0
	}

	// Twin 4-wheel bogie trucks
	bogieOff := bodyL * 0.33
	axleSpan := math.Min(1.50, bodyL*0.18)
	s.addBogie(-bogieOff, 0.40, axleSpan)
	s.addBogie(bogieOff, 0.40, axleSpan)

	// Lower underbody skirt & equipment boxes
	halfW := 1.48
	yBot := 0.96
	yRoofBase := 3.26
	yRoofTop := 3.56
	s.wheel.AddBox(-1.32, 1.32, 0.72, yBot, -bogieOff+axleSpan*0.65, bogieOff-axleSpan*0.65)

	// Modern stainless-steel carbody with beveled upper eaves and arched roof
	carRing := func(z float64) []mtrnTrainVec3 {
		return []mtrnTrainVec3{
			mtrnTrainV3(-halfW+0.08, yBot, z),
			mtrnTrainV3(halfW-0.08, yBot, z),
			mtrnTrainV3(halfW, yBot+0.14, z),
			mtrnTrainV3(halfW, yRoofBase, z),
			mtrnTrainV3(halfW-0.26, yRoofTop-0.06, z),
			mtrnTrainV3(0, yRoofTop, z),
			mtrnTrainV3(-halfW+0.26, yRoofTop-0.06, z),
			mtrnTrainV3(-halfW, yRoofBase, z),
			mtrnTrainV3(-halfW, yBot+0.14, z),
		}
	}
	s.body.AddLoftZ([][]mtrnTrainVec3{carRing(bodyZ0), carRing(bodyZ1)}, true, true)

	// Transit livery horizontal stripes along both sides
	for _, side := range []float64{-1, 1} {
		sx0 := side * halfW
		sx1 := side * (halfW + 0.022)
		if sx0 > sx1 {
			sx0, sx1 = sx1, sx0
		}
		s.trim.AddBox(sx0, sx1, 1.58, 1.84, bodyZ0+0.06, bodyZ1-0.06)
		s.trim.AddBox(sx0, sx1, 3.04, 3.16, bodyZ0+0.06, bodyZ1-0.06)
	}

	// 3 sets of twin sliding passenger doors + illuminated passenger windows on each side
	doorCenters := [3]float64{-bodyL * 0.28, 0, bodyL * 0.28}
	doorHalfZ := math.Min(0.68, bodyL*0.065)
	for _, side := range []float64{-1, 1} {
		dx0 := side * (halfW - 0.01)
		dx1 := side * (halfW + 0.032)
		if dx0 > dx1 {
			dx0, dx1 = dx1, dx0
		}
		for _, dc := range doorCenters {
			// Door surround trim
			s.trim.AddBox(dx0, dx1, yBot+0.14, 2.96, dc-doorHalfZ, dc+doorHalfZ)
			// Twin door window panes
			gap := 0.05
			s.glass.AddBox(dx0-0.01, dx1+0.01, 1.98, 2.84, dc-doorHalfZ+0.09, dc-gap)
			s.glass.AddBox(dx0-0.01, dx1+0.01, 1.98, 2.84, dc+gap, dc+doorHalfZ-0.09)
		}

		// Passenger windows in the 4 bays between doors and ends
		bays := [4][2]float64{
			{bodyZ0 + 0.45, doorCenters[0] - doorHalfZ - 0.20},
			{doorCenters[0] + doorHalfZ + 0.20, doorCenters[1] - doorHalfZ - 0.20},
			{doorCenters[1] + doorHalfZ + 0.20, doorCenters[2] - doorHalfZ - 0.20},
			{doorCenters[2] + doorHalfZ + 0.20, bodyZ1 - 0.45},
		}
		for _, bay := range bays {
			if bay[1]-bay[0] < 0.35 {
				continue
			}
			s.trim.AddBox(dx0, dx1, 1.90, 2.94, bay[0]-0.05, bay[1]+0.05)
			s.glass.AddBox(dx0-0.01, dx1+0.01, 1.96, 2.88, bay[0], bay[1])
		}
	}

	// Front operator windshield, destination LED sign & twin headlights (+Z)
	s.trim.AddBox(-1.26, 1.26, 1.88, 2.98, bodyZ1-0.02, bodyZ1+0.03)
	s.glass.AddBox(-1.16, 1.16, 1.96, 2.86, bodyZ1-0.01, bodyZ1+0.05)
	// Destination display above windshield
	s.trim.AddBox(-0.82, 0.82, 3.00, 3.24, bodyZ1-0.02, bodyZ1+0.04)
	s.light.AddBox(-0.74, 0.74, 3.04, 3.20, bodyZ1+0.02, bodyZ1+0.055)
	// Twin front headlights
	for _, side := range []float64{-1, 1} {
		hx := side * 0.92
		s.trim.AddBox(hx-0.22, hx+0.22, 1.32, 1.56, bodyZ1-0.02, bodyZ1+0.04)
		s.light.AddBox(hx-0.17, hx+0.17, 1.36, 1.52, bodyZ1+0.02, bodyZ1+0.06)
	}

	// Rear inter-car gangway diaphragm (-Z)
	s.wheel.AddBox(-0.76, 0.76, 1.18, 3.08, bodyZ0-0.22, bodyZ0+0.02)

	// Rooftop HVAC pods (2 pods with louver ribs)
	for _, pz := range []float64{-bodyL * 0.22, bodyL * 0.22} {
		podHalfZ := math.Min(1.25, bodyL*0.12)
		s.trim.AddBox(-0.92, 0.92, yRoofTop-0.06, yRoofTop+0.28, pz-podHalfZ, pz+podHalfZ)
		s.wheel.AddBox(-0.78, 0.78, yRoofTop+0.24, yRoofTop+0.31, pz-podHalfZ*0.72, pz+podHalfZ*0.72)
	}

	// End couplers
	s.addCoupler(bodyZ1, 0.94, 1)
	s.addCoupler(bodyZ0, 0.94, -1)
}

// mtrnTrainBuildBullet constructs a sleek aerodynamic high-speed bullet train nose car facing +Z.
func mtrnTrainBuildBullet(s *mtrnTrainSlots, o mtrnTrainResolvedOpts) {
	L := o.length
	halfL := L * 0.5
	rearZ := -halfL + 0.30
	noseStartZ := halfL - L*0.34 // front 34% is streamlined tapered snout
	noseTipZ := halfL

	// Twin 4-wheel bogies (partially recessed behind aerodynamic lower skirts)
	bogieRearZ := rearZ + L*0.18
	bogieFrontZ := noseStartZ - L*0.10
	axleSpan := math.Min(1.55, L*0.13)
	s.addBogie(bogieRearZ, 0.42, axleSpan)
	s.addBogie(bogieFrontZ, 0.42, axleSpan)

	// Cross-section helper for smooth aerodynamic fuselage + tapered nose
	makeRing := func(z, halfW, yBot, yWaist, yTop float64) []mtrnTrainVec3 {
		h := yTop - yBot
		yShoulder := yBot + h*0.82
		yUpper := yBot + h*0.95
		return []mtrnTrainVec3{
			mtrnTrainV3(-halfW*0.86, yBot, z),
			mtrnTrainV3(halfW*0.86, yBot, z),
			mtrnTrainV3(halfW, yWaist, z),
			mtrnTrainV3(halfW*0.92, yShoulder, z),
			mtrnTrainV3(halfW*0.58, yUpper, z),
			mtrnTrainV3(0, yTop, z),
			mtrnTrainV3(-halfW*0.58, yUpper, z),
			mtrnTrainV3(-halfW*0.92, yShoulder, z),
			mtrnTrainV3(-halfW, yWaist, z),
		}
	}

	halfW := 1.50
	yBot := 0.88
	yWaist := 1.48
	yTop := 3.48

	// Build lofted stations from rearZ through constant body into streamlined nose tip
	const noseSteps = 8
	rings := make([][]mtrnTrainVec3, 0, noseSteps+2)
	rings = append(rings, makeRing(rearZ, halfW, yBot, yWaist, yTop))
	rings = append(rings, makeRing(noseStartZ, halfW, yBot, yWaist, yTop))
	for i := 1; i <= noseSteps; i++ {
		t := float64(i) / float64(noseSteps)
		z := noseStartZ + t*(noseTipZ-noseStartZ)
		// Smooth aerodynamic duckbill profile: width and height taper gracefully
		wScale := math.Pow(1.0-t*0.88, 0.58)
		hDrop := math.Pow(t, 1.35) * (yTop - (yBot + 0.52))
		curTop := yTop - hDrop
		curBot := yBot + math.Pow(t, 2.0)*0.16
		curWaist := curBot + (curTop-curBot)*0.32
		rings = append(rings, makeRing(z, halfW*wScale, curBot, curWaist, curTop))
	}
	s.body.AddLoftZ(rings, true, true)

	// Aerodynamic livery side stripe along the constant section
	for _, side := range []float64{-1, 1} {
		sx0 := side * (halfW - 0.02)
		sx1 := side * (halfW + 0.024)
		if sx0 > sx1 {
			sx0, sx1 = sx1, sx0
		}
		s.trim.AddBox(sx0, sx1, 1.54, 1.84, rearZ+0.12, noseStartZ+0.10)
		// Dark window band trim
		s.trim.AddBox(sx0, sx1, 2.02, 2.74, rearZ+0.42, noseStartZ-0.25)
	}

	// Flush aerodynamic passenger windows along the body section
	bodySpan := noseStartZ - rearZ - 0.90
	winCount := 6
	if bodySpan > 1.2 {
		winStep := bodySpan / float64(winCount)
		winLen := winStep * 0.66
		for i := 0; i < winCount; i++ {
			wz := rearZ + 0.52 + (float64(i)+0.5)*winStep
			for _, side := range []float64{-1, 1} {
				wx0 := side * (halfW - 0.01)
				wx1 := side * (halfW + 0.036)
				if wx0 > wx1 {
					wx0, wx1 = wx1, wx0
				}
				s.glass.AddBox(wx0, wx1, 2.08, 2.68, wz-winLen*0.5, wz+winLen*0.5)
			}
		}
	}

	// Raked wrap-around cockpit canopy set into the upper slope of the nose
	cockpitZ0 := noseStartZ + (noseTipZ-noseStartZ)*0.08
	cockpitZ1 := noseStartZ + (noseTipZ-noseStartZ)*0.48
	cockpitRing := func(z, w, y0, y1 float64) []mtrnTrainVec3 {
		return []mtrnTrainVec3{
			mtrnTrainV3(-w, y0, z),
			mtrnTrainV3(w, y0, z),
			mtrnTrainV3(w*0.72, y1-0.06, z),
			mtrnTrainV3(0, y1, z),
			mtrnTrainV3(-w*0.72, y1-0.06, z),
		}
	}
	s.glass.AddLoftZ([][]mtrnTrainVec3{
		cockpitRing(cockpitZ0, 1.06, 2.52, 3.38),
		cockpitRing((cockpitZ0+cockpitZ1)*0.5, 0.94, 2.38, 3.04),
		cockpitRing(cockpitZ1, 0.72, 2.16, 2.58),
	}, true, true)

	// Sleek illuminated LED headlight pods on nose cheeks
	hlZ0 := noseStartZ + (noseTipZ-noseStartZ)*0.54
	hlZ1 := noseStartZ + (noseTipZ-noseStartZ)*0.82
	for _, side := range []float64{-1, 1} {
		pBack := mtrnTrainV3(side*0.86, 1.72, hlZ0)
		pFront := mtrnTrainV3(side*0.48, 1.38, hlZ1)
		s.trim.AddBeam(pBack, pFront, 0.13, 0.09)
		s.light.AddBeam(
			pBack.Add(mtrnTrainV3(side*0.04, 0.03, 0.03)),
			pFront.Add(mtrnTrainV3(side*0.04, 0.03, 0.03)),
			0.095, 0.065,
		)
	}

	// Low-drag rooftop aerodynamic fairing & collector shroud
	fairZ0 := rearZ + L*0.14
	fairZ1 := rearZ + L*0.34
	s.trim.AddBox(-0.62, 0.62, yTop-0.08, yTop+0.24, fairZ0, fairZ1)
	s.wheel.AddBox(-0.42, 0.42, yTop+0.24, yTop+0.34, fairZ0+0.28, fairZ1-0.28)

	// Rear gangway diaphragm & coupler (-Z)
	s.wheel.AddBox(-0.82, 0.82, 1.12, 3.05, rearZ-0.24, rearZ+0.02)
	s.addCoupler(rearZ, 0.94, -1)
}

// mtrnTrainBuildTram constructs a vintage European / San Francisco wooden streetcar trolley facing +Z.
func mtrnTrainBuildTram(s *mtrnTrainSlots, o mtrnTrainResolvedOpts) {
	L := o.length
	halfL := L * 0.5
	platZ0 := -halfL + 0.30
	platZ1 := halfL - 0.30
	cabinZ0 := -halfL * 0.62
	cabinZ1 := halfL * 0.62
	cabinL := cabinZ1 - cabinZ0

	// Compact vintage twin bogies or heavy central Brill truck
	if L >= 7.5 {
		bogieOff := cabinL * 0.36
		s.addBogie(-bogieOff, 0.36, math.Min(1.25, cabinL*0.20))
		s.addBogie(bogieOff, 0.36, math.Min(1.25, cabinL*0.20))
	} else {
		s.addBogie(0, 0.36, math.Min(1.6, L*0.30))
	}

	// Wooden floor deck spanning full platform length + lower side boarding steps
	halfW := 1.28
	yFloor := 0.84
	s.wheel.AddBox(-halfW, halfW, yFloor-0.14, yFloor, platZ0, platZ1)
	for _, endZ := range []float64{(platZ0 + cabinZ0) * 0.5, (cabinZ1 + platZ1) * 0.5} {
		stepHalfZ := math.Max(0.28, (platZ1-cabinZ1)*0.34)
		for _, side := range []float64{-1, 1} {
			sx0 := side * (halfW - 0.04)
			sx1 := side * (halfW + 0.20)
			if sx0 > sx1 {
				sx0, sx1 = sx1, sx0
			}
			s.wheel.AddBox(sx0, sx1, yFloor-0.36, yFloor-0.28, endZ-stepHalfZ, endZ+stepHalfZ)
		}
	}

	// Open end platform curved/beveled dash shields + brass grab stanchions
	for _, zSign := range []float64{-1, 1} {
		dz := zSign * platZ1
		dzIn := zSign * (platZ1 - 0.14)
		zMin, zMax := dzIn, dz
		if zMin > zMax {
			zMin, zMax = zMax, zMin
		}
		// Lower solid dash panel
		s.body.AddBox(-halfW+0.12, halfW-0.12, yFloor, yFloor+1.02, zMin, zMax)
		s.trim.AddBox(-halfW+0.10, halfW-0.10, yFloor+0.98, yFloor+1.08, zMin-0.02, zMax+0.02)
		// Corner brass stanchions holding up the overhanging roof canopy
		for _, side := range []float64{-1, 1} {
			px := side * (halfW - 0.16)
			s.trim.AddCylinderY(px, dzIn, yFloor+1.02, 3.04, 0.032, 0.032, 10, true, true)
		}
		// Lifeguard safety fender cowling under platform
		fz0 := zSign * (platZ1 - 0.25)
		fz1 := zSign * (platZ1 + 0.24)
		if fz0 > fz1 {
			fz0, fz1 = fz1, fz0
		}
		s.wheel.AddBox(-1.05, 1.05, 0.20, 0.34, fz0, fz1)
	}

	// Enclosed central passenger cabin
	yWaist := 1.88
	yEave := 3.04
	// Lower crimson painted waist panels
	s.body.AddBox(-halfW, halfW, yFloor, yWaist, cabinZ0, cabinZ1)
	// Cream trim belt rail & upper window header
	s.trim.AddBox(-halfW-0.03, halfW+0.03, yWaist-0.08, yWaist+0.06, cabinZ0-0.02, cabinZ1+0.02)
	s.trim.AddBox(-halfW-0.02, halfW+0.02, yEave-0.22, yEave, cabinZ0, cabinZ1)
	// End cabin bulkheads with entry door glass
	s.body.AddBox(-halfW, halfW, yWaist, yEave, cabinZ0, cabinZ0+0.14)
	s.body.AddBox(-halfW, halfW, yWaist, yEave, cabinZ1-0.14, cabinZ1)
	s.glass.AddBox(-0.46, 0.46, yWaist+0.08, yEave-0.26, cabinZ1-0.16, cabinZ1+0.02)
	s.glass.AddBox(-0.46, 0.46, yWaist+0.08, yEave-0.26, cabinZ0-0.02, cabinZ0+0.16)

	// Side passenger windows + cream mullions
	winCount := 6
	winSpan := cabinL - 0.36
	winStep := winSpan / float64(winCount)
	for i := 0; i <= winCount; i++ {
		mz := cabinZ0 + 0.18 + float64(i)*winStep
		s.trim.AddBox(-halfW-0.02, halfW+0.02, yWaist, yEave-0.18, mz-0.055, mz+0.055)
	}
	for i := 0; i < winCount; i++ {
		wz0 := cabinZ0 + 0.18 + float64(i)*winStep + 0.06
		wz1 := cabinZ0 + 0.18 + float64(i+1)*winStep - 0.06
		if wz1 <= wz0 {
			continue
		}
		for _, side := range []float64{-1, 1} {
			wx0 := side * (halfW - 0.05)
			wx1 := side * (halfW + 0.015)
			if wx0 > wx1 {
				wx0, wx1 = wx1, wx0
			}
			s.glass.AddBox(wx0, wx1, yWaist+0.06, yEave-0.22, wz0, wz1)
		}
	}

	// Stepped Clerestory Roof (lower overhanging canopy + raised monitor deck with transom windows)
	roofZ0 := platZ0 - 0.14
	roofZ1 := platZ1 + 0.14
	s.body.AddBox(-halfW-0.10, halfW+0.10, yEave, yEave+0.16, roofZ0, roofZ1)
	// Raised central clerestory monitor
	clereW := halfW * 0.56
	clereY0 := yEave + 0.16
	clereY1 := yEave + 0.54
	s.trim.AddBox(-clereW, clereW, clereY0, clereY1, cabinZ0-0.12, cabinZ1+0.12)
	s.body.AddBox(-clereW-0.08, clereW+0.08, clereY1, clereY1+0.14, cabinZ0-0.22, cabinZ1+0.22)
	// Clerestory illuminated transom windows
	for _, side := range []float64{-1, 1} {
		tx0 := side * (clereW - 0.02)
		tx1 := side * (clereW + 0.02)
		if tx0 > tx1 {
			tx0, tx1 = tx1, tx0
		}
		s.glass.AddBox(tx0, tx1, clereY0+0.06, clereY1-0.06, cabinZ0+0.08, cabinZ1-0.08)
	}

	// Rooftop diamond pantograph mounted on insulators
	pBaseY := clereY1 + 0.14
	pMidY := pBaseY + 0.58
	pTopY := pBaseY + 1.10
	// Base frame & insulators
	s.wheel.AddBox(-0.48, 0.48, pBaseY, pBaseY+0.08, -0.58, 0.58)
	// Diamond arms (left and right sides)
	for _, side := range []float64{-1, 1} {
		px := side * 0.36
		s.wheel.AddBeam(mtrnTrainV3(px, pBaseY+0.08, -0.42), mtrnTrainV3(px, pMidY, -0.88), 0.025, 0.025)
		s.wheel.AddBeam(mtrnTrainV3(px, pBaseY+0.08, 0.42), mtrnTrainV3(px, pMidY, 0.88), 0.025, 0.025)
		s.wheel.AddBeam(mtrnTrainV3(px, pMidY, -0.88), mtrnTrainV3(px, pTopY, -0.14), 0.022, 0.022)
		s.wheel.AddBeam(mtrnTrainV3(px, pMidY, 0.88), mtrnTrainV3(px, pTopY, 0.14), 0.022, 0.022)
	}
	// Crossbars & upper overhead wire contact collector bow
	s.wheel.AddBeam(mtrnTrainV3(-0.38, pMidY, -0.88), mtrnTrainV3(0.38, pMidY, -0.88), 0.022, 0.022)
	s.wheel.AddBeam(mtrnTrainV3(-0.38, pMidY, 0.88), mtrnTrainV3(0.38, pMidY, 0.88), 0.022, 0.022)
	s.trim.AddBox(-0.78, 0.78, pTopY-0.03, pTopY+0.05, -0.18, 0.18)

	// Classic front round brass headlamp mounted on front dash (+Z)
	lampY := yFloor + 0.56
	s.trim.AddCylinderZ(0, lampY, platZ1-0.02, platZ1+0.14, 0.18, 0.20, 16, true, true)
	s.light.AddCylinderZ(0, lampY, platZ1+0.12, platZ1+0.17, 0.15, 0.14, 16, true, true)
}

// BuildMeshTrain constructs a procedural rail-vehicle rolling-stock model as a multi-material scenemodel.Built.
func BuildMeshTrain(opts MeshTrainOptions) (*scenemodel.Built, MeshTrainReport, error) {
	o, err := mtrnTrainResolveOptions(opts)
	if err != nil {
		return nil, MeshTrainReport{}, err
	}

	var slots mtrnTrainSlots
	switch o.style {
	case MeshTrainStyleSteam:
		mtrnTrainBuildSteam(&slots, o)
	case MeshTrainStyleBoxcar:
		mtrnTrainBuildBoxcar(&slots, o)
	case MeshTrainStyleMetro:
		mtrnTrainBuildMetro(&slots, o)
	case MeshTrainStyleBullet:
		mtrnTrainBuildBullet(&slots, o)
	case MeshTrainStyleTram:
		mtrnTrainBuildTram(&slots, o)
	}

	// Ground geometry so minimum Y sits exactly at Y = 0.
	builders := []*mtrnTrainBuilder{&slots.body, &slots.trim, &slots.wheel, &slots.glass, &slots.light}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, MeshTrainReport{}, fmt.Errorf("gen mesh train: generated empty geometry for style %q", o.style)
	}
	if math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	// Material definitions
	glassCol := math3d.Vec4{X: 0.05, Y: 0.07, Z: 0.10, W: 1.0}
	glassEmit := math3d.Vec3{}
	lightCol := math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0}
	lightEmit := math3d.Vec3{}
	hasEmissive := false
	if o.lit {
		glassCol = o.spec.windowLitCol
		glassEmit = o.spec.windowEmit
		lightCol = o.spec.lightLitCol
		lightEmit = o.spec.lightEmit
		hasEmissive = true
	}

	type slotSpec struct {
		name      string
		builder   *mtrnTrainBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slotList := []slotSpec{
		{
			name:      "train_body",
			builder:   &slots.body,
			color:     o.bodyColor,
			roughness: o.spec.bodyRough,
			metallic:  o.spec.bodyMetal,
		},
		{
			name:      "train_trim",
			builder:   &slots.trim,
			color:     o.trimColor,
			roughness: o.spec.trimRough,
			metallic:  o.spec.trimMetal,
		},
		{
			name:      "train_wheels",
			builder:   &slots.wheel,
			color:     o.wheelColor,
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "train_windows",
			builder:   &slots.glass,
			color:     glassCol,
			roughness: 0.12,
			metallic:  0.14,
			emissive:  glassEmit,
		},
		{
			name:      "train_lights",
			builder:   &slots.light,
			color:     lightCol,
			roughness: 0.10,
			metallic:  0.08,
			emissive:  lightEmit,
		},
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	parts := make([]scenemodel.Part, 0, len(slotList))
	matNames := make([]string, 0, len(slotList))
	totalVerts := 0
	totalTris := 0
	anyEmissive := false

	for _, sl := range slotList {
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			anyEmissive = true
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
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mtrnTrainCleanZero(bMin[axis])
		bMax[axis] = mtrnTrainCleanZero(bMax[axis])
	}

	nodeName := "train_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshTrainReport{}, err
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

	report := MeshTrainReport{
		Style:       o.style,
		Length:      o.length,
		Lit:         o.lit,
		HasEmissive: hasEmissive && anyEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshTrainGLB generates a procedural rail vehicle and writes it atomically as a GLB file.
func WriteMeshTrainGLB(outPath string, opts MeshTrainOptions) (MeshTrainReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshTrainReport{}, fmt.Errorf("gen mesh train: output path is required")
	}
	built, report, err := BuildMeshTrain(opts)
	if err != nil {
		return MeshTrainReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTrainReport{}, fmt.Errorf("gen mesh train: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTrainReport{}, err
	}
	if err := mtrnTrainWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTrainReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mtrnTrainWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtrain-*.tmp")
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
