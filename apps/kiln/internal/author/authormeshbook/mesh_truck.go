package authormeshbook

import (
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
	mthkDefaultStyle = "pickup"

	mthkCanonicalPickupLen   = 5.4
	mthkCanonicalSemiLen     = 7.2
	mthkCanonicalDumpLen     = 7.2
	mthkCanonicalMilitaryLen = 7.2
	mthkCanonicalFireLen     = 8.5

	mthkMinLength   = 2.5
	mthkMaxLength   = 18.0
	mthkMinBedAngle = 0.0
	mthkMaxBedAngle = 45.0

	mthkDefaultWheelColor = "#1f2226"

	mthkGlassRoughness    = 0.08
	mthkGlassMetallic     = 0.12
	mthkTireRoughness     = 0.86
	mthkTireMetallic      = 0.02
	mthkLensRoughness     = 0.14
	mthkHeadlightEmissive = 2.4
	mthkTaillightEmissive = 2.6
)

// MeshTruckOptions configures BuildMeshTruck and WriteMeshTruckGLB.
type MeshTruckOptions struct {
	Style      string  `json:"style,omitempty"`
	Length     float64 `json:"length,omitempty"`
	BedAngle   float64 `json:"bedAngle"`
	Lit        bool    `json:"lit"`
	BodyColor  string  `json:"bodyColor,omitempty"`
	TrimColor  string  `json:"trimColor,omitempty"`
	WheelColor string  `json:"wheelColor,omitempty"`
}

// DefaultMeshTruckOptions returns the default procedural truck generation options.
func DefaultMeshTruckOptions() MeshTruckOptions {
	return MeshTruckOptions{
		Style:    mthkDefaultStyle,
		Length:   0,
		BedAngle: 0,
		Lit:      true,
	}
}

// MeshTruckReport summarizes geometry, materials, and world bounds of a generated truck mesh.
type MeshTruckReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	BedAngle    float64    `json:"bedAngle"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mthkStyleDefaults struct {
	length         float64
	bodyHex        string
	trimHex        string
	cargoHex       string
	bodyRoughness  float64
	bodyMetallic   float64
	trimRoughness  float64
	trimMetallic   float64
	cargoRoughness float64
	cargoMetallic  float64
}

func mthkDefaultsForStyle(style string) (mthkStyleDefaults, bool) {
	switch style {
	case "pickup":
		return mthkStyleDefaults{
			length:         mthkCanonicalPickupLen,
			bodyHex:        "#2c5b8c",
			trimHex:        "#c4cbd2",
			cargoHex:       "#25282c",
			bodyRoughness:  0.30,
			bodyMetallic:   0.28,
			trimRoughness:  0.22,
			trimMetallic:   0.90,
			cargoRoughness: 0.85,
			cargoMetallic:  0.05,
		}, true
	case "semi":
		return mthkStyleDefaults{
			length:         mthkCanonicalSemiLen,
			bodyHex:        "#a82420",
			trimHex:        "#d2d8de",
			cargoHex:       "#585e66",
			bodyRoughness:  0.26,
			bodyMetallic:   0.32,
			trimRoughness:  0.18,
			trimMetallic:   0.94,
			cargoRoughness: 0.48,
			cargoMetallic:  0.72,
		}, true
	case "dump":
		return mthkStyleDefaults{
			length:         mthkCanonicalDumpLen,
			bodyHex:        "#d99b1e",
			trimHex:        "#3d4248",
			cargoHex:       "#464a4f",
			bodyRoughness:  0.52,
			bodyMetallic:   0.18,
			trimRoughness:  0.46,
			trimMetallic:   0.76,
			cargoRoughness: 0.72,
			cargoMetallic:  0.42,
		}, true
	case "military":
		return mthkStyleDefaults{
			length:         mthkCanonicalMilitaryLen,
			bodyHex:        "#4a5538",
			trimHex:        "#343b2c",
			cargoHex:       "#64694d",
			bodyRoughness:  0.78,
			bodyMetallic:   0.06,
			trimRoughness:  0.62,
			trimMetallic:   0.45,
			cargoRoughness: 0.90,
			cargoMetallic:  0.02,
		}, true
	case "fire":
		return mthkStyleDefaults{
			length:         mthkCanonicalFireLen,
			bodyHex:        "#c81d1d",
			trimHex:        "#d5dce2",
			cargoHex:       "#adb4bc",
			bodyRoughness:  0.24,
			bodyMetallic:   0.26,
			trimRoughness:  0.18,
			trimMetallic:   0.92,
			cargoRoughness: 0.34,
			cargoMetallic:  0.78,
		}, true
	default:
		return mthkStyleDefaults{}, false
	}
}

type mthkResolvedOpts struct {
	style      string
	length     float64
	scale      float64
	bedAngle   float64
	lit        bool
	bodyColor  math3d.Vec4
	trimColor  math3d.Vec4
	wheelColor math3d.Vec4
	cargoColor math3d.Vec4
	glassColor math3d.Vec4
	headColor  math3d.Vec4
	tailColor  math3d.Vec4
	defaults   mthkStyleDefaults
}

func mthkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mthkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mthkParseHexColor(label, raw string) (math3d.Vec4, error) {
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

func mthkResolveOptions(opts MeshTruckOptions) (mthkResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mthkDefaultStyle
	}
	def, ok := mthkDefaultsForStyle(style)
	if !ok {
		return mthkResolvedOpts{}, fmt.Errorf("gen mesh truck: unknown style %q (want pickup, semi, dump, military, or fire)", opts.Style)
	}

	if !mthkIsFinite(opts.Length) || opts.Length < 0 {
		return mthkResolvedOpts{}, fmt.Errorf("gen mesh truck: length must be finite and >= 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if length < mthkMinLength || length > mthkMaxLength {
		return mthkResolvedOpts{}, fmt.Errorf("gen mesh truck: length must be in [%.1f, %.1f], got %v", mthkMinLength, mthkMaxLength, length)
	}

	if !mthkIsFinite(opts.BedAngle) || opts.BedAngle < mthkMinBedAngle || opts.BedAngle > mthkMaxBedAngle {
		return mthkResolvedOpts{}, fmt.Errorf("gen mesh truck: bed-angle must be in [%.0f, %.0f], got %v", mthkMinBedAngle, mthkMaxBedAngle, opts.BedAngle)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = def.bodyHex
	}
	bodyColor, err := mthkParseHexColor("body-color", bodyHex)
	if err != nil {
		return mthkResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = def.trimHex
	}
	trimColor, err := mthkParseHexColor("trim-color", trimHex)
	if err != nil {
		return mthkResolvedOpts{}, err
	}

	wheelHex := strings.TrimSpace(opts.WheelColor)
	if wheelHex == "" {
		wheelHex = mthkDefaultWheelColor
	}
	wheelColor, err := mthkParseHexColor("wheel-color", wheelHex)
	if err != nil {
		return mthkResolvedOpts{}, err
	}

	cargoColor, _ := mthkParseHexColor("cargo", def.cargoHex)
	glassColor, _ := mthkParseHexColor("glass", "#141c24")
	headHex := "#fff4d6"
	tailHex := "#e0241c"
	if !opts.Lit {
		headHex = "#8d9298"
		tailHex = "#5c1816"
	}
	headColor, _ := mthkParseHexColor("headlight", headHex)
	tailColor, _ := mthkParseHexColor("taillight", tailHex)

	return mthkResolvedOpts{
		style:      style,
		length:     length,
		scale:      length / def.length,
		bedAngle:   opts.BedAngle,
		lit:        opts.Lit,
		bodyColor:  bodyColor,
		trimColor:  trimColor,
		wheelColor: wheelColor,
		cargoColor: cargoColor,
		glassColor: glassColor,
		headColor:  headColor,
		tailColor:  tailColor,
		defaults:   def,
	}, nil
}

// mthkXform applies an X-axis rotation around the local origin followed by translation.
type mthkXform struct {
	origin math3d.Vec3
	cosX   float64
	sinX   float64
}

func mthkIdentityXform() mthkXform {
	return mthkXform{cosX: 1, sinX: 0}
}

func mthkTiltXform(origin math3d.Vec3, angleXRad float64) mthkXform {
	return mthkXform{
		origin: origin,
		cosX:   math.Cos(angleXRad),
		sinX:   math.Sin(angleXRad),
	}
}

func (xf mthkXform) Point(p math3d.Vec3) math3d.Vec3 {
	y := float64(p.Y)*xf.cosX - float64(p.Z)*xf.sinX
	z := float64(p.Y)*xf.sinX + float64(p.Z)*xf.cosX
	return math3d.Vec3{
		X: xf.origin.X + p.X,
		Y: xf.origin.Y + float32(y),
		Z: xf.origin.Z + float32(z),
	}
}

func (xf mthkXform) Dir(d math3d.Vec3) math3d.Vec3 {
	y := float64(d.Y)*xf.cosX - float64(d.Z)*xf.sinX
	z := float64(d.Y)*xf.sinX + float64(d.Z)*xf.cosX
	return mthkNormalize(math3d.Vec3{
		X: d.X,
		Y: float32(y),
		Z: float32(z),
	})
}

func mthkVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mthkCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return math3d.Vec3{
		X: float32(ay*bz - az*by),
		Y: float32(az*bx - ax*bz),
		Z: float32(ax*by - ay*bx),
	}
}

func mthkNormalize(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: float32(x / l),
		Y: float32(y / l),
		Z: float32(z / l),
	}
}

type mthkBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mthkBuilder) Empty() bool {
	return len(b.idx) == 0
}

func (b *mthkBuilder) AddVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mthkNormalize(n))
	b.uv = append(b.uv, uv)
	return id
}

func (b *mthkBuilder) AddFlatTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mthkNormalize(mthkCross(mthkVecSub(p1, p0), mthkVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mthkBuilder) AddFlatQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n := mthkNormalize(mthkCross(mthkVecSub(p1, p0), mthkVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	i3 := b.AddVertex(p3, n, uv3)
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mthkBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.addBoxXform(mthkIdentityXform(), cx, cy, cz, sx, sy, sz)
}

func (b *mthkBuilder) addBoxXform(xf mthkXform, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(dx, dy, dz float64) math3d.Vec3 {
		return xf.Point(math3d.Vec3{
			X: float32(cx + dx),
			Y: float32(cy + dy),
			Z: float32(cz + dz),
		})
	}
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z face
	b.AddFlatQuad(
		pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -Z face
	b.AddFlatQuad(
		pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// +X face
	b.AddFlatQuad(
		pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -X face
	b.AddFlatQuad(
		pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// +Y face
	b.AddFlatQuad(
		pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
	// -Y face
	b.AddFlatQuad(
		pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
}

// addPrismX extrudes a convex 2D polygon in the (Z, Y) plane along X from x0 to x1.
// Points are specified as {z, y}. Winding is auto-normalized for outward normals.
func (b *mthkBuilder) AddPrismX(xf mthkXform, x0, x1 float64, ptsZY [][2]float64) {
	n := len(ptsZY)
	if n < 3 || x1 <= x0 {
		return
	}
	// Copy and normalize winding so signed area in (Z, Y) is negative,
	// meaning cross((0, y1-y0, z1-z0), (0, y2-y0, z2-z0)).X > 0 (outward +X cap).
	pts := make([][2]float64, n)
	copy(pts, ptsZY)
	area2 := 0.0
	for i := range n {
		j := (i + 1) % n
		// cross((0, y_i, z_i), (0, y_j, z_j)).X = y_i*z_j - z_i*y_j
		area2 += pts[i][1]*pts[j][0] - pts[i][0]*pts[j][1]
	}
	if area2 < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	pAt := func(x, z, y float64) math3d.Vec3 {
		return xf.Point(math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	}

	// +X cap (fan from pts[0])
	p0R := pAt(x1, pts[0][0], pts[0][1])
	uv0 := math3d.Vec2{X: float32(pts[0][0]), Y: float32(pts[0][1])}
	for i := 1; i < n-1; i++ {
		p1R := pAt(x1, pts[i][0], pts[i][1])
		p2R := pAt(x1, pts[i+1][0], pts[i+1][1])
		b.AddFlatTri(p0R, p1R, p2R,
			uv0,
			math3d.Vec2{X: float32(pts[i][0]), Y: float32(pts[i][1])},
			math3d.Vec2{X: float32(pts[i+1][0]), Y: float32(pts[i+1][1])},
		)
	}

	// -X cap (reversed fan)
	p0L := pAt(x0, pts[0][0], pts[0][1])
	for i := 1; i < n-1; i++ {
		p1L := pAt(x0, pts[i+1][0], pts[i+1][1])
		p2L := pAt(x0, pts[i][0], pts[i][1])
		b.AddFlatTri(p0L, p1L, p2L,
			uv0,
			math3d.Vec2{X: float32(pts[i+1][0]), Y: float32(pts[i+1][1])},
			math3d.Vec2{X: float32(pts[i][0]), Y: float32(pts[i][1])},
		)
	}

	// Perimeter quads along X
	dx := float32(x1 - x0)
	for i := range n {
		j := (i + 1) % n
		dz := pts[j][0] - pts[i][0]
		dy := pts[j][1] - pts[i][1]
		segLen := float32(math.Hypot(dz, dy))
		b.AddFlatQuad(
			pAt(x0, pts[i][0], pts[i][1]),
			pAt(x0, pts[j][0], pts[j][1]),
			pAt(x1, pts[j][0], pts[j][1]),
			pAt(x1, pts[i][0], pts[i][1]),
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: segLen, Y: 0},
			math3d.Vec2{X: segLen, Y: dx},
			math3d.Vec2{X: 0, Y: dx},
		)
	}
}

// addCylinderX adds a smooth-sided, flat-capped cylinder aligned with the X axis.
// Radial phase starts at -pi/2 so an even segment count always places a vertex at the exact bottom Y = cy - radius.
func (b *mthkBuilder) AddCylinderX(cx, cy, cz, radius, width float64, segs int) {
	if radius <= 0 || width <= 0 || segs < 6 {
		return
	}
	hx := width * 0.5
	x0, x1 := cx-hx, cx+hx
	circ := 2 * math.Pi * radius

	// Side wall
	for i := range segs {
		a0 := -math.Pi*0.5 + 2*math.Pi*float64(i)/float64(segs)
		a1 := -math.Pi*0.5 + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := math3d.Vec3{Y: float32(s0), Z: float32(c0)}
		n1 := math3d.Vec3{Y: float32(s1), Z: float32(c1)}

		p0L := math3d.Vec3{X: float32(x0), Y: float32(cy + radius*s0), Z: float32(cz + radius*c0)}
		p1L := math3d.Vec3{X: float32(x0), Y: float32(cy + radius*s1), Z: float32(cz + radius*c1)}
		p1R := math3d.Vec3{X: float32(x1), Y: float32(cy + radius*s1), Z: float32(cz + radius*c1)}
		p0R := math3d.Vec3{X: float32(x1), Y: float32(cy + radius*s0), Z: float32(cz + radius*c0)}

		u0 := float32(circ * float64(i) / float64(segs))
		u1 := float32(circ * float64(i+1) / float64(segs))
		vW := float32(width)

		// Check winding: (p1L - p0L) has (0, +ds, +dc), (p0R - p0L) has (+w, 0, 0).
		// Wait: cross((p0R-p0L), (p1L-p0L)) = (w,0,0) x (0, ds, dc) = (0, -w*dc, +w*ds).
		// Since a increases from -pi/2 (s=-1, c=0) toward 0 (s=0, c=1), ds > 0, dc > 0.
		// Outward normal at -pi/2 is (0, -1, 0), so we want (0, -w*dc, +w*ds) -> wait at a=-pi/2, dc>0 so -w*dc < 0 -> Y < 0! Outward!
		i0 := b.AddVertex(p0L, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(p0R, n0, math3d.Vec2{X: u0, Y: vW})
		i2 := b.AddVertex(p1R, n1, math3d.Vec2{X: u1, Y: vW})
		i3 := b.AddVertex(p1L, n1, math3d.Vec2{X: u1, Y: 0})
		b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
	}

	// +X cap
	cR := math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}
	nR := math3d.Vec3{X: 1}
	cRIdx := b.AddVertex(cR, nR, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := -math.Pi*0.5 + 2*math.Pi*float64(i)/float64(segs)
		a1 := -math.Pi*0.5 + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := math3d.Vec3{X: float32(x1), Y: float32(cy + radius*s0), Z: float32(cz + radius*c0)}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(cy + radius*s1), Z: float32(cz + radius*c1)}
		// cross(p1-cR, p0-cR) at a0=-pi/2 (0,-1,0), a1 slightly > -pi/2 (0,-1,+e):
		// (0, s1, c1) x (0, s0, c0) = (s1*c0 - c1*s0, 0, 0) = (sin(a1-a0), 0, 0) > 0 -> +X!
		i1 := b.AddVertex(p1, nR, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		i0 := b.AddVertex(p0, nR, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		b.idx = append(b.idx, cRIdx, i1, i0)
	}

	// -X cap
	cL := math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}
	nL := math3d.Vec3{X: -1}
	cLIdx := b.AddVertex(cL, nL, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := -math.Pi*0.5 + 2*math.Pi*float64(i)/float64(segs)
		a1 := -math.Pi*0.5 + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := math3d.Vec3{X: float32(x0), Y: float32(cy + radius*s0), Z: float32(cz + radius*c0)}
		p1 := math3d.Vec3{X: float32(x0), Y: float32(cy + radius*s1), Z: float32(cz + radius*c1)}
		i0 := b.AddVertex(p0, nL, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		i1 := b.AddVertex(p1, nL, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		b.idx = append(b.idx, cLIdx, i0, i1)
	}
}

// addCylinderY adds a vertical cylinder aligned with the Y axis from y0 to y1.
func (b *mthkBuilder) AddCylinderY(cx, y0, y1, cz, radius float64, segs int) {
	if radius <= 0 || y1 <= y0 || segs < 6 {
		return
	}
	h := y1 - y0
	circ := 2 * math.Pi * radius
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := math3d.Vec3{X: float32(c0), Z: float32(s0)}
		n1 := math3d.Vec3{X: float32(c1), Z: float32(s1)}

		p0B := math3d.Vec3{X: float32(cx + radius*c0), Y: float32(y0), Z: float32(cz + radius*s0)}
		p1B := math3d.Vec3{X: float32(cx + radius*c1), Y: float32(y0), Z: float32(cz + radius*s1)}
		p1T := math3d.Vec3{X: float32(cx + radius*c1), Y: float32(y1), Z: float32(cz + radius*s1)}
		p0T := math3d.Vec3{X: float32(cx + radius*c0), Y: float32(y1), Z: float32(cz + radius*s0)}

		u0 := float32(circ * float64(i) / float64(segs))
		u1 := float32(circ * float64(i+1) / float64(segs))
		vH := float32(h)

		// cross((p0T-p0B), (p1B-p0B)) = (0, h, 0) x (dc, 0, ds) = (h*ds, 0, -h*dc).
		// At a=0 (c=1, s=0): ds>0, dc~0 -> (+X, 0, 0) outward!
		i0 := b.AddVertex(p0B, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(p0T, n0, math3d.Vec2{X: u0, Y: vH})
		i2 := b.AddVertex(p1T, n1, math3d.Vec2{X: u1, Y: vH})
		i3 := b.AddVertex(p1B, n1, math3d.Vec2{X: u1, Y: 0})
		b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
	}

	// Top cap (+Y)
	cT := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
	nT := math3d.Vec3{Y: 1}
	cTIdx := b.AddVertex(cT, nT, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := math3d.Vec3{X: float32(cx + radius*c0), Y: float32(y1), Z: float32(cz + radius*s0)}
		p1 := math3d.Vec3{X: float32(cx + radius*c1), Y: float32(y1), Z: float32(cz + radius*s1)}
		// (c1,0,s1) x (c0,0,s0) = (0, s1*c0 - c1*s0, 0) = (0, sin(a1-a0), 0) -> +Y!
		i1 := b.AddVertex(p1, nT, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		i0 := b.AddVertex(p0, nT, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		b.idx = append(b.idx, cTIdx, i1, i0)
	}

	// Bottom cap (-Y)
	cB := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	nB := math3d.Vec3{Y: -1}
	cBIdx := b.AddVertex(cB, nB, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := math3d.Vec3{X: float32(cx + radius*c0), Y: float32(y0), Z: float32(cz + radius*s0)}
		p1 := math3d.Vec3{X: float32(cx + radius*c1), Y: float32(y0), Z: float32(cz + radius*s1)}
		i0 := b.AddVertex(p0, nB, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		i1 := b.AddVertex(p1, nB, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		b.idx = append(b.idx, cBIdx, i0, i1)
	}
}

// addRod adds a smooth-sided, capped cylinder connecting p0 to p1.
func (b *mthkBuilder) addRod(p0, p1 math3d.Vec3, radius float64, segs int) {
	if radius <= 0 || segs < 6 {
		return
	}
	axis := mthkVecSub(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-6 {
		return
	}
	dir := mthkNormalize(axis)
	ref := math3d.Vec3{X: 1}
	if math.Abs(float64(dir.X)) > 0.9 {
		ref = math3d.Vec3{Y: 1}
	}
	uAxis := mthkNormalize(mthkCross(dir, ref))
	vAxis := mthkNormalize(mthkCross(dir, uAxis))

	circ := 2 * math.Pi * radius
	ptOn := func(base math3d.Vec3, c, s float64) (math3d.Vec3, math3d.Vec3) {
		n := math3d.Vec3{
			X: float32(float64(uAxis.X)*c + float64(vAxis.X)*s),
			Y: float32(float64(uAxis.Y)*c + float64(vAxis.Y)*s),
			Z: float32(float64(uAxis.Z)*c + float64(vAxis.Z)*s),
		}
		n = mthkNormalize(n)
		p := math3d.Vec3{
			X: base.X + float32(radius)*n.X,
			Y: base.Y + float32(radius)*n.Y,
			Z: base.Z + float32(radius)*n.Z,
		}
		return p, n
	}

	// Note: (uAxis, vAxis, dir) is right-handed?
	// uAxis = dir x ref, vAxis = dir x uAxis => uAxis x vAxis = dir!
	// Wait: cross(u, v) = u x (dir x u) = dir*(u.u) - u*(u.dir) = +dir!
	// So as angle a increases from u toward v, tangent is -u*sin + v*cos,
	// and cross(tangent, dir) = (-u*sin + v*cos) x dir = (u*cos + v*sin) = +n (outward)!
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		q0A, n0 := ptOn(p0, c0, s0)
		q1A, n1 := ptOn(p0, c1, s1)
		q1B, _ := ptOn(p1, c1, s1)
		q0B, _ := ptOn(p1, c0, s0)

		u0 := float32(circ * float64(i) / float64(segs))
		u1 := float32(circ * float64(i+1) / float64(segs))
		vL := float32(length)

		// cross(q1A-q0A, q0B-q0A) = tangent x dir = +n (outward).
		i0 := b.AddVertex(q0A, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(q1A, n1, math3d.Vec2{X: u1, Y: 0})
		i2 := b.AddVertex(q1B, n1, math3d.Vec2{X: u1, Y: vL})
		i3 := b.AddVertex(q0B, n0, math3d.Vec2{X: u0, Y: vL})
		b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
	}

	// End cap at p1 (+dir)
	c1Idx := b.AddVertex(p1, dir, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		q0, _ := ptOn(p1, c0, s0)
		q1, _ := ptOn(p1, c1, s1)
		i0 := b.AddVertex(q0, dir, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		i1 := b.AddVertex(q1, dir, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		b.idx = append(b.idx, c1Idx, i0, i1)
	}

	// Start cap at p0 (-dir)
	negDir := math3d.Vec3{X: -dir.X, Y: -dir.Y, Z: -dir.Z}
	c0Idx := b.AddVertex(p0, negDir, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		q0, _ := ptOn(p0, c0, s0)
		q1, _ := ptOn(p0, c1, s1)
		i0 := b.AddVertex(q0, negDir, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		i1 := b.AddVertex(q1, negDir, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		b.idx = append(b.idx, c0Idx, i1, i0)
	}
}

type mthkRig struct {
	body      *mthkBuilder
	trim      *mthkBuilder
	glass     *mthkBuilder
	tire      *mthkBuilder
	cargo     *mthkBuilder
	headlight *mthkBuilder
	taillight *mthkBuilder
}

func mthkNewRig() *mthkRig {
	return &mthkRig{
		body:      &mthkBuilder{},
		trim:      &mthkBuilder{},
		glass:     &mthkBuilder{},
		tire:      &mthkBuilder{},
		cargo:     &mthkBuilder{},
		headlight: &mthkBuilder{},
		taillight: &mthkBuilder{},
	}
}

func (r *mthkRig) AllBuilders() []*mthkBuilder {
	return []*mthkBuilder{r.body, r.trim, r.glass, r.tire, r.cargo, r.headlight, r.taillight}
}

// addWheel builds a single or dual truck wheel assembly grounded at Y = cy - radius.
func (r *mthkRig) AddWheel(cx, cy, cz, radius, width float64, isDual, lugged bool) {
	sideSign := 1.0
	if cx < 0 {
		sideSign = -1.0
	}
	buildSingle := func(wx, w float64, outerSide bool) {
		// Main chunky tire body + slightly narrower tread shoulder.
		r.tire.AddCylinderX(wx, cy, cz, radius, w*0.86, 20)
		r.tire.AddCylinderX(wx, cy, cz, radius*0.95, w, 20)

		if lugged {
			const lugs = 14
			for i := range lugs {
				a := 2 * math.Pi * float64(i) / float64(lugs)
				ly := cy + math.Sin(a)*(radius*0.99)
				lz := cz + math.Cos(a)*(radius*0.99)
				r.tire.addBoxXform(
					mthkTiltXform(math3d.Vec3{X: float32(wx), Y: float32(ly), Z: float32(lz)}, a),
					0, 0, 0, w*0.78, 0.045, 0.065,
				)
			}
		}

		// Metallic wheel rim + center hubcap on the outer face.
		rimW := w*0.92 + 0.02
		r.trim.AddCylinderX(wx, cy, cz, radius*0.56, rimW, 16)
		if outerSide {
			hubX := wx + sideSign*(w*0.5+0.025)
			r.trim.AddCylinderX(hubX, cy, cz, radius*0.24, 0.05, 12)
		}
	}

	if isDual {
		subW := width * 0.46
		gap := width * 0.08
		offset := (subW + gap) * 0.5
		outerX := cx + sideSign*offset
		innerX := cx - sideSign*offset
		buildSingle(innerX, subW, false)
		buildSingle(outerX, subW, true)
	} else {
		buildSingle(cx, width, true)
	}
}

// addAxle adds a pair of left/right wheels and a connecting steel axle shaft + differential housing.
func (r *mthkRig) addAxle(trackHalf, y, z, radius, width float64, isDual, lugged bool) {
	r.AddWheel(-trackHalf, y, z, radius, width, isDual, lugged)
	r.AddWheel(trackHalf, y, z, radius, width, isDual, lugged)
	r.tire.AddCylinderX(0, y, z, radius*0.14, trackHalf*2.0, 10)
	r.tire.AddCylinderX(0, y, z, radius*0.26, 0.24, 12)
}

// addMirror adds a side wing mirror mounted on a bracket arm.
func (r *mthkRig) addMirror(side, xMount, y, z, armLen, w, h, d float64) {
	xEnd := xMount + side*armLen
	r.trim.AddBox((xMount+xEnd)*0.5, y+h*0.25, z, armLen, 0.03, 0.03)
	r.trim.AddBox((xMount+xEnd)*0.5, y-h*0.25, z, armLen, 0.03, 0.03)
	r.trim.AddBox(xEnd, y, z, w, h, d)
}

// addChassisRails adds twin longitudinal ladder frame rails and crossmembers.
func (r *mthkRig) addChassisRails(halfSpan, y, zMin, zMax, railW, railH float64, crossCount int) {
	zMid := (zMin + zMax) * 0.5
	zLen := zMax - zMin
	r.tire.AddBox(-halfSpan, y, zMid, railW, railH, zLen)
	r.tire.AddBox(halfSpan, y, zMid, railW, railH, zLen)
	for i := range crossCount {
		t := 0.0
		if crossCount > 1 {
			t = float64(i) / float64(crossCount-1)
		}
		zc := zMin + 0.20 + t*(zLen-0.40)
		r.tire.AddBox(0, y, zc, halfSpan*2.0, railH*0.75, 0.12)
	}
}

// mthkBuildPickup builds a classic 4-wheel utility pickup truck (~5.4m).
func mthkBuildPickup(r *mthkRig, _ mthkResolvedOpts) {
	id := mthkIdentityXform()

	// Chassis & 4 chunky wheels grounded at Y = 0.
	const wheelR = 0.42
	r.addChassisRails(0.50, 0.50, -2.55, 2.50, 0.10, 0.16, 5)
	r.addAxle(0.84, wheelR, 1.56, wheelR, 0.28, false, false)
	r.addAxle(0.84, wheelR, -1.52, wheelR, 0.28, false, false)

	// Wheel arch fender flares (4 corners).
	for _, side := range []float64{-1, 1} {
		for _, wz := range []float64{1.56, -1.52} {
			fx := side * 0.96
			r.tire.AddBox(fx, 0.96, wz, 0.10, 0.08, 0.92)
			r.tire.AddBox(fx, 0.74, wz+0.44, 0.10, 0.42, 0.08)
			r.tire.AddBox(fx, 0.74, wz-0.44, 0.10, 0.42, 0.08)
		}
		// Side running boards.
		r.trim.AddBox(side*0.97, 0.46, 0.32, 0.14, 0.05, 1.48)
	}

	// Front hood & nose (Z in [1.10, 2.58]) with subtle forward slope.
	r.body.AddPrismX(id, -0.94, 0.94, [][2]float64{
		{1.10, 0.62},
		{2.58, 0.62},
		{2.58, 1.18},
		{1.10, 1.28},
	})

	// Front chrome grille & horizontal slats.
	r.trim.AddBox(0, 0.93, 2.59, 1.18, 0.36, 0.06)
	for i := range 3 {
		r.tire.AddBox(0, 0.84+float64(i)*0.09, 2.61, 1.06, 0.03, 0.04)
	}
	// Front bumper & tow hooks.
	r.trim.AddBox(0, 0.58, 2.64, 1.98, 0.20, 0.16)
	r.tire.AddBox(-0.46, 0.46, 2.66, 0.08, 0.08, 0.12)
	r.tire.AddBox(0.46, 0.46, 2.66, 0.08, 0.08, 0.12)

	// Glowing headlights & turn signals.
	for _, side := range []float64{-1, 1} {
		r.headlight.AddBox(side*0.74, 0.94, 2.59, 0.26, 0.18, 0.06)
	}

	// Cab lower body (Z in [-0.32, 1.12]).
	r.body.AddBox(0, 0.94, 0.40, 1.88, 0.68, 1.44)
	// Cab upper greenhouse with raked windshield.
	r.body.AddPrismX(id, -0.88, 0.88, [][2]float64{
		{-0.30, 1.26},
		{1.10, 1.26},
		{0.78, 1.86},
		{-0.26, 1.86},
	})
	// Dark tinted windshield (protruding slightly along rake).
	r.glass.AddPrismX(id, -0.78, 0.78, [][2]float64{
		{1.08, 1.32},
		{1.12, 1.32},
		{0.82, 1.81},
		{0.77, 1.81},
	})
	// Side cab windows & rear cab window.
	r.glass.AddBox(0, 1.56, 0.26, 1.80, 0.42, 0.92)
	r.glass.AddBox(0, 1.56, -0.29, 1.36, 0.38, 0.06)

	// Door handles & wing mirrors.
	for _, side := range []float64{-1, 1} {
		r.trim.AddBox(side*0.95, 1.10, 0.06, 0.04, 0.04, 0.16)
		r.addMirror(side, side*0.92, 1.38, 0.74, 0.16, 0.08, 0.22, 0.14)
	}

	// Hollow recessed rear cargo bed (Z in [-2.60, -0.36]).
	// Floor + bedliner.
	r.body.AddBox(0, 0.64, -1.48, 1.86, 0.14, 2.24)
	r.cargo.AddBox(0, 0.72, -1.48, 1.62, 0.04, 2.04)
	// Left and right bed side walls (leaving hollow interior X in [-0.78, +0.78]).
	for _, side := range []float64{-1, 1} {
		r.body.AddBox(side*0.87, 0.96, -1.48, 0.16, 0.62, 2.24)
		r.cargo.AddBox(side*0.79, 0.96, -1.48, 0.03, 0.52, 2.08)
		// Inner wheel well hump inside bed.
		r.cargo.AddBox(side*0.70, 0.84, -1.52, 0.18, 0.24, 0.78)
		// Top bed rail cap.
		r.tire.AddBox(side*0.87, 1.28, -1.48, 0.17, 0.04, 2.24)
	}
	// Front bed bulkhead & rear tailgate.
	r.body.AddBox(0, 0.96, -0.42, 1.64, 0.62, 0.12)
	r.body.AddBox(0, 0.96, -2.55, 1.66, 0.60, 0.10)
	r.trim.AddBox(0, 1.14, -2.61, 0.24, 0.06, 0.04)

	// Rear step bumper & glowing vertical taillights.
	r.trim.AddBox(0, 0.56, -2.64, 1.94, 0.18, 0.14)
	for _, side := range []float64{-1, 1} {
		r.taillight.AddBox(side*0.84, 0.98, -2.61, 0.16, 0.34, 0.05)
	}
}

// mthkBuildSemi builds a heavy 6-wheel highway tractor cab with exhaust stacks, sleeper, and fifth wheel (~7.2m).
func mthkBuildSemi(r *mthkRig, _ mthkResolvedOpts) {
	id := mthkIdentityXform()

	// Heavy frame & 3 axles (front steer + rear tandem duals).
	const wheelR = 0.52
	r.addChassisRails(0.56, 0.70, -3.40, 3.45, 0.12, 0.22, 6)
	r.addAxle(1.06, wheelR, 2.25, wheelR, 0.30, false, false)
	r.addAxle(0.96, wheelR, -1.52, wheelR, 0.54, true, false)
	r.addAxle(0.96, wheelR, -2.74, wheelR, 0.54, true, false)

	// Long conventional nose / hood (Z in [1.40, 3.44]).
	r.body.AddPrismX(id, -0.82, 0.82, [][2]float64{
		{1.40, 0.88},
		{3.44, 0.88},
		{3.44, 1.88},
		{1.40, 2.02},
	})
	// Sculpted front fenders over steer wheels.
	for _, side := range []float64{-1, 1} {
		r.body.AddPrismX(id, side*0.80-0.28, side*0.80+0.28, [][2]float64{
			{1.42, 0.82},
			{3.26, 0.82},
			{3.26, 1.24},
			{2.55, 1.38},
			{1.42, 1.32},
		})
		// Twin chrome headlights on front fenders.
		r.headlight.AddBox(side*0.96, 1.08, 3.28, 0.28, 0.18, 0.06)
		// Cylindrical chrome air cleaner canister on hood flank.
		r.trim.AddCylinderY(side*0.96, 1.44, 2.06, 1.66, 0.15, 14)
	}

	// Tall vertical-bar chrome radiator grille & massive chrome front bumper.
	r.trim.AddBox(0, 1.40, 3.46, 1.18, 0.90, 0.08)
	for i := -3; i <= 3; i++ {
		r.tire.AddBox(float64(i)*0.14, 1.40, 3.49, 0.04, 0.78, 0.04)
	}
	r.trim.AddBox(0, 0.72, 3.54, 2.44, 0.34, 0.18)

	// Forward day cab (Z in [0.35, 1.45]).
	r.body.AddBox(0, 1.82, 0.90, 2.18, 1.84, 1.10)
	// Sun visor over windshield.
	r.trim.AddBox(0, 2.66, 1.52, 2.14, 0.14, 0.18)
	// Split windshield & side cab windows.
	r.glass.AddBox(-0.48, 2.24, 1.46, 0.84, 0.56, 0.06)
	r.glass.AddBox(0.48, 2.24, 1.46, 0.84, 0.56, 0.06)
	r.glass.AddBox(0, 2.22, 0.88, 2.22, 0.52, 0.74)

	// Five glowing amber roof cab marker lights.
	for i := -2; i <= 2; i++ {
		r.headlight.AddBox(float64(i)*0.36, 2.78, 1.38, 0.10, 0.07, 0.10)
	}

	// Sleeper cabin (Z in [-0.62, 0.36]) + aerodynamic roof wind deflector.
	r.body.AddBox(0, 2.00, -0.13, 2.28, 2.20, 0.98)
	r.body.AddPrismX(id, -1.04, 1.04, [][2]float64{
		{-0.60, 3.08},
		{1.15, 2.74},
		{-0.60, 3.44},
	})
	// Sleeper side porthole windows.
	r.glass.AddBox(0, 2.24, -0.14, 2.32, 0.38, 0.48)

	// Under-cab cylindrical chrome fuel tanks, steps, west-coast mirrors, and tall vertical chrome exhaust stacks.
	for _, side := range []float64{-1, 1} {
		// Fuel tank + steps.
		r.trim.AddCylinderX(side*0.92, 0.74, 0.25, 0.28, 0.42, 16)
		r.trim.AddBox(side*1.08, 0.62, 0.92, 0.18, 0.06, 0.68)
		r.trim.AddBox(side*1.08, 0.86, 0.92, 0.18, 0.06, 0.68)

		// West-coast tall chrome mirrors.
		r.addMirror(side, side*1.09, 2.18, 1.24, 0.24, 0.08, 0.46, 0.16)

		// Tall vertical chrome exhaust stack behind sleeper.
		sx := side * 1.16
		sz := -0.68
		r.trim.AddCylinderY(sx, 0.82, 3.46, sz, 0.075, 14)
		// Perforated heat shield sleeve.
		r.trim.AddCylinderY(sx, 1.15, 2.65, sz, 0.105, 14)
		// Curved mitered tip.
		r.trim.AddBox(sx, 3.48, sz-0.06, 0.13, 0.10, 0.18)
	}

	// Rear aluminum catwalk deck behind sleeper.
	r.cargo.AddBox(0, 0.86, -0.84, 1.72, 0.08, 0.48)

	// Fifth-wheel coupling hitch plate (Z = -2.14, Y = 1.06).
	r.cargo.AddBox(0, 0.94, -2.14, 0.96, 0.14, 0.86)
	r.trim.AddCylinderY(0, 1.00, 1.10, -2.14, 0.48, 18)
	// Rear entry throat cutout visual ridges.
	r.cargo.AddBox(-0.24, 1.06, -2.56, 0.26, 0.09, 0.34)
	r.cargo.AddBox(0.24, 1.06, -2.56, 0.26, 0.09, 0.34)

	// Rear quarter fenders, mudflaps & glowing red taillights.
	for _, side := range []float64{-1, 1} {
		r.trim.AddBox(side*0.98, 1.14, -1.06, 0.60, 0.06, 0.48)
		r.tire.AddBox(side*0.98, 0.56, -3.32, 0.54, 0.56, 0.04)
		r.taillight.AddBox(side*0.64, 0.72, -3.44, 0.28, 0.12, 0.06)
	}
	r.trim.AddBox(0, 0.72, -3.41, 1.84, 0.16, 0.10)
}

// mthkBuildDump builds a quarry dump truck with cab protector canopy and tiltable steel bed (~7.2m).
func mthkBuildDump(r *mthkRig, o mthkResolvedOpts) {
	id := mthkIdentityXform()

	// Heavy quarry frame & 3 axles.
	const wheelR = 0.54
	r.addChassisRails(0.58, 0.74, -3.38, 3.42, 0.14, 0.24, 6)
	r.addAxle(1.08, wheelR, 2.24, wheelR, 0.32, false, false)
	r.addAxle(0.98, wheelR, -1.44, wheelR, 0.56, true, false)
	r.addAxle(0.98, wheelR, -2.68, wheelR, 0.56, true, false)

	// Blunt heavy hood (Z in [2.15, 3.38]).
	r.body.AddPrismX(id, -0.92, 0.92, [][2]float64{
		{2.15, 0.90},
		{3.38, 0.90},
		{3.38, 1.84},
		{2.15, 1.94},
	})
	// Heavy front steel bumper, grille guard & headlights.
	r.trim.AddBox(0, 0.74, 3.50, 2.46, 0.32, 0.20)
	r.trim.AddBox(0, 1.38, 3.42, 1.24, 0.76, 0.08)
	for _, side := range []float64{-1, 1} {
		r.body.AddBox(side*1.04, 1.16, 2.60, 0.38, 0.54, 1.28)
		r.headlight.AddBox(side*0.98, 1.14, 3.26, 0.26, 0.18, 0.06)
	}

	// Rugged forward cab (Z in [1.05, 2.18], top at Y = 2.68).
	r.body.AddBox(0, 1.79, 1.62, 2.16, 1.78, 1.14)
	r.glass.AddBox(0, 2.22, 2.20, 1.82, 0.54, 0.06)
	r.glass.AddBox(0, 2.22, 1.60, 2.20, 0.50, 0.78)
	for _, side := range []float64{-1, 1} {
		r.addMirror(side, side*1.08, 2.16, 2.02, 0.22, 0.08, 0.40, 0.14)
		r.trim.AddBox(side*1.08, 0.74, 1.48, 0.24, 0.34, 0.72)
	}
	// Right-side vertical exhaust pipe behind cab.
	r.trim.AddCylinderY(1.14, 0.88, 2.74, 0.96, 0.07, 12)

	// Rear mudflaps, bumper bar & glowing red taillights.
	r.trim.AddBox(0, 0.72, -3.40, 2.04, 0.18, 0.12)
	for _, side := range []float64{-1, 1} {
		r.tire.AddBox(side*1.00, 0.56, -3.32, 0.56, 0.54, 0.04)
		r.taillight.AddBox(side*0.74, 0.72, -3.47, 0.28, 0.12, 0.06)
	}

	// Tiltable steel dump bed pivoting around the rear chassis hinge.
	// Negative X-axis rotation lifts the front (+Z_local) of the bed upward (+Y).
	pivot := math3d.Vec3{X: 0, Y: 0.96, Z: -3.12}
	tiltRad := -o.bedAngle * math.Pi / 180.0
	bedXF := mthkTiltXform(pivot, tiltRad)

	// Rear pivot hinge knuckles on chassis & bed.
	r.trim.AddCylinderX(0, float64(pivot.Y), float64(pivot.Z), 0.10, 1.56, 12)

	// Bed floor (Z_local in [-0.30, 3.92], X in [-1.22, 1.22]).
	r.body.addBoxXform(bedXF, 0, 0.12, 1.81, 2.44, 0.20, 4.22)
	r.cargo.addBoxXform(bedXF, 0, 0.24, 1.81, 2.12, 0.06, 3.94)

	// Hollow left & right steel dump side walls with external vertical structural ribs.
	for _, side := range []float64{-1, 1} {
		r.body.addBoxXform(bedXF, side*1.14, 0.86, 1.81, 0.16, 1.30, 4.22)
		r.cargo.addBoxXform(bedXF, side*1.05, 0.86, 1.81, 0.04, 1.20, 3.96)
		// Top boxed rail.
		r.body.addBoxXform(bedXF, side*1.14, 1.54, 1.81, 0.22, 0.10, 4.26)
		// Five vertical side stiffener ribs.
		for i := range 5 {
			rz := 0.10 + float64(i)*0.86
			r.body.addBoxXform(bedXF, side*1.24, 0.86, rz, 0.08, 1.26, 0.12)
		}
	}

	// Front dump bulkhead (Z_local = 3.86) + forward-projecting cab protector canopy (visor).
	r.body.addBoxXform(bedXF, 0, 0.98, 3.86, 2.44, 1.56, 0.16)
	r.cargo.addBoxXform(bedXF, 0, 0.90, 3.76, 2.12, 1.32, 0.05)

	// Cab protector canopy overhanging above the cab roof (clears cab Y = 2.68 at 0 deg).
	r.body.AddPrismX(bedXF, -1.16, 1.16, [][2]float64{
		{3.78, 1.72},
		{5.06, 1.84},
		{5.06, 1.98},
		{3.78, 1.92},
	})
	// Side gusset brackets under cab protector canopy.
	for _, side := range []float64{-1, 1} {
		r.body.AddPrismX(bedXF, side*1.02-0.06, side*1.02+0.06, [][2]float64{
			{3.86, 1.46},
			{4.65, 1.78},
			{3.86, 1.78},
		})
	}

	// Hinged rear tailgate panel.
	r.body.addBoxXform(bedXF, 0, 0.86, -0.26, 2.16, 1.24, 0.10)
	r.trim.addBoxXform(bedXF, 0, 1.46, -0.26, 2.42, 0.08, 0.08)

	// Telescopic hydraulic lift cylinder connecting chassis to raised dump bed front underside.
	basePt := math3d.Vec3{X: 0, Y: 0.78, Z: 0.25}
	topPt := bedXF.Point(math3d.Vec3{X: 0, Y: 0.06, Z: 3.35})
	midPt := math3d.Vec3{
		X: (basePt.X + topPt.X) * 0.5,
		Y: (basePt.Y + topPt.Y) * 0.5,
		Z: (basePt.Z + topPt.Z) * 0.5,
	}
	r.tire.addRod(basePt, midPt, 0.11, 12)
	r.trim.addRod(midPt, topPt, 0.075, 12)
}

// mthkBuildMilitary builds a 6x6 olive-drab troop/supply convoy truck with canvas-hooped rear canopy (~7.2m).
func mthkBuildMilitary(r *mthkRig, _ mthkResolvedOpts) {
	id := mthkIdentityXform()

	// High-clearance 6x6 chassis & 3 axles with lugged off-road tires.
	const wheelR = 0.56
	r.addChassisRails(0.56, 0.82, -3.45, 3.45, 0.12, 0.20, 6)
	r.addAxle(1.02, wheelR, 2.24, wheelR, 0.38, false, true)
	r.addAxle(1.02, wheelR, -1.38, wheelR, 0.38, false, true)
	r.addAxle(1.02, wheelR, -2.66, wheelR, 0.38, false, true)

	// Armored flat-faceted hood (Z in [2.15, 3.36]).
	r.body.AddPrismX(id, -0.94, 0.94, [][2]float64{
		{2.15, 0.96},
		{3.36, 0.96},
		{3.36, 1.84},
		{2.15, 1.94},
	})
	// Angular flat fenders over front wheels.
	for _, side := range []float64{-1, 1} {
		r.body.AddBox(side*1.04, 1.24, 2.48, 0.36, 0.42, 1.38)
		// Headlight guard cages & glowing headlights.
		r.headlight.AddBox(side*0.88, 1.22, 3.38, 0.22, 0.16, 0.06)
		r.trim.AddBox(side*0.88, 1.32, 3.40, 0.26, 0.03, 0.10)
		r.trim.AddBox(side*0.88, 1.12, 3.40, 0.26, 0.03, 0.10)
	}

	// Slatted brush-guard grille & heavy steel bullbar bumper with winch drum.
	r.trim.AddBox(0, 1.42, 3.40, 1.18, 0.68, 0.08)
	for i := -3; i <= 3; i++ {
		r.tire.AddBox(float64(i)*0.14, 1.42, 3.43, 0.04, 0.58, 0.04)
	}
	r.trim.AddBox(0, 0.88, 3.52, 2.38, 0.26, 0.18)
	r.trim.AddCylinderX(0, 0.90, 3.56, 0.11, 0.52, 12)

	// Flat-sided tactical crew cab (Z in [0.95, 2.18]).
	r.body.AddBox(0, 1.78, 1.56, 2.18, 1.64, 1.24)
	// Split armored windshield & side windows.
	r.glass.AddBox(-0.46, 2.18, 2.19, 0.78, 0.46, 0.05)
	r.glass.AddBox(0.46, 2.18, 2.19, 0.78, 0.46, 0.05)
	r.glass.AddBox(0, 2.18, 1.56, 2.22, 0.44, 0.82)
	// Roof hatch ring & external snorkel intake on right A-pillar.
	r.trim.AddCylinderY(0.32, 2.60, 2.70, 1.50, 0.30, 14)
	r.trim.AddCylinderY(1.16, 1.10, 2.72, 2.04, 0.06, 10)
	r.trim.AddBox(1.16, 2.74, 1.98, 0.14, 0.10, 0.16)

	// Mirrors, toolboxes & spare tire mounted between cab and cargo bed.
	for _, side := range []float64{-1, 1} {
		r.addMirror(side, side*1.09, 2.12, 2.00, 0.20, 0.08, 0.34, 0.12)
		r.trim.AddBox(side*0.92, 0.78, 1.28, 0.34, 0.34, 0.64)
	}
	r.AddWheel(0.0, 1.44, 0.62, 0.48, 0.32, false, true)
	r.trim.AddBox(0.0, 1.00, 0.62, 0.82, 0.14, 0.26)

	// Rear troop/supply cargo bed (Z in [-3.44, 0.32]).
	r.body.AddBox(0, 1.04, -1.56, 2.34, 0.18, 3.76)
	r.cargo.AddBox(0, 1.14, -1.56, 2.14, 0.04, 3.58)
	// Slatted side drop-boards & front headboard.
	for _, side := range []float64{-1, 1} {
		r.body.AddBox(side*1.12, 1.40, -1.56, 0.10, 0.56, 3.76)
		// Interior troop benches.
		r.cargo.AddBox(side*0.84, 1.44, -1.56, 0.34, 0.06, 3.44)
	}
	r.body.AddBox(0, 1.40, 0.27, 2.18, 0.56, 0.10)
	// Half tailgate at rear.
	r.body.AddBox(0, 1.36, -3.40, 2.18, 0.46, 0.08)

	// Canvas-hooped covered rear cargo canopy (Z in [-3.42, 0.30], Y in [1.66, 3.04]).
	// Arched top shell + side panels + front canvas closure (rear open with rolled flap).
	const canopySegs = 8
	const archW = 1.15
	const baseY = 1.66
	const springY = 2.48
	const crownY = 3.04

	// Build arched canopy as shell segments along the arch profile so the rear is visibly hollow!
	archPt := func(i int) (float64, float64) {
		// i in [0..canopySegs]: left wall top -> arch -> right wall top
		ang := math.Pi - math.Pi*float64(i)/float64(canopySegs)
		x := math.Cos(ang) * archW
		y := springY + math.Sin(ang)*(crownY-springY)
		return x, y
	}

	// outerPt is the point of the canopy's outside over archPt(i), square to the arch there, so that the outside of neighbouring segments meets without a crack.
	outerPt := func(i int) (float64, float64) {
		const thick = 0.05
		x, y := archPt(i)
		x0, y0 := archPt(i - 1)
		x1, y1 := archPt(i + 1)
		l := math.Hypot(x1-x0, y1-y0)
		return x - (y1-y0)/l*thick, y + (x1-x0)/l*thick
	}

	// Side canvas walls (left and right, vertical from baseY to springY).
	for _, side := range []float64{-1, 1} {
		r.cargo.AddBox(side*1.14, (baseY+springY)*0.5, -1.56, 0.07, springY-baseY, 3.72)
	}
	// Front canvas bulkhead (convex prism along X? Use thin slabs along arch).
	r.cargo.AddBox(0, (baseY+springY)*0.5, 0.26, 2.24, springY-baseY, 0.08)
	// Curved roof panels connecting arch segments.
	for i := range canopySegs {
		x0, y0 := archPt(i)
		x1, y1 := archPt(i + 1)
		segW := math.Hypot(x1-x0, y1-y0)
		// A thick roof of an outer and an inner strip, for a clean hollow arched roof.
		ox0, oy0 := outerPt(i)
		ox1, oy1 := outerPt(i + 1)
		zF, zB := 0.30, -3.42

		// Outer roof strip.
		r.cargo.AddFlatQuad(
			math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: float32(zB)},
			math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: float32(zF)},
			math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: float32(zF)},
			math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: float32(zB)},
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0, Y: 3.72},
			math3d.Vec2{X: float32(segW), Y: 3.72}, math3d.Vec2{X: float32(segW), Y: 0},
		)
		// Inner roof strip.
		r.cargo.AddFlatQuad(
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(zB)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(zB)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(zF)},
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(zF)},
			math3d.Vec2{X: 0, Y: 3.72}, math3d.Vec2{X: float32(segW), Y: 3.72},
			math3d.Vec2{X: float32(segW), Y: 0}, math3d.Vec2{X: 0, Y: 0},
		)
		// Rear rim edge.
		r.cargo.AddFlatQuad(
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(zB)},
			math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: float32(zB)},
			math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: float32(zB)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(zB)},
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0, Y: 0.05},
			math3d.Vec2{X: float32(segW), Y: 0.05}, math3d.Vec2{X: float32(segW), Y: 0},
		)
		// Front closure cap triangle to center (0, springY, zF).
		r.cargo.AddFlatTri(
			math3d.Vec3{X: 0, Y: float32(springY), Z: float32(zF)},
			math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: float32(zF)},
			math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: float32(zF)},
			math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: float32(ox1), Y: float32(oy1)}, math3d.Vec2{X: float32(ox0), Y: float32(oy0)},
		)
	}

	// Six external structural canvas hoop ribs + metal bow rods inside.
	const hoops = 6
	for h := range hoops {
		hz := -3.38 + float64(h)*(3.64/float64(hoops-1))
		for i := range canopySegs {
			x0, y0 := archPt(i)
			x1, y1 := archPt(i + 1)
			r.trim.addRod(
				math3d.Vec3{X: float32(x0 * 0.99), Y: float32(y0 + 0.04), Z: float32(hz)},
				math3d.Vec3{X: float32(x1 * 0.99), Y: float32(y1 + 0.04), Z: float32(hz)},
				0.032, 8,
			)
		}
		for _, side := range []float64{-1, 1} {
			r.trim.addRod(
				math3d.Vec3{X: float32(side * 1.15), Y: float32(baseY), Z: float32(hz)},
				math3d.Vec3{X: float32(side * 1.15), Y: float32(springY), Z: float32(hz)},
				0.028, 8,
			)
		}
	}

	// Rear bumperettes, troop step & glowing red taillights.
	r.trim.AddBox(0, 0.78, -3.48, 2.26, 0.16, 0.14)
	for _, side := range []float64{-1, 1} {
		r.taillight.AddBox(side*0.86, 0.84, -3.56, 0.22, 0.12, 0.05)
	}
}

// mthkBuildFire builds an iconic red municipal fire engine with crew cab, equipment compartments, ladder rack & lightbar (~8.5m).
func mthkBuildFire(r *mthkRig, _ mthkResolvedOpts) {
	// Heavy fire apparatus chassis & 3 axles.
	const wheelR = 0.50
	r.addChassisRails(0.58, 0.68, -4.08, 4.10, 0.12, 0.22, 7)
	r.addAxle(1.06, wheelR, 2.86, wheelR, 0.30, false, false)
	r.addAxle(0.98, wheelR, -1.84, wheelR, 0.54, true, false)
	r.addAxle(0.98, wheelR, -3.04, wheelR, 0.54, true, false)

	// Long flat-front crew cab (Z in [1.15, 4.04], Y in [0.76, 2.68]).
	r.body.AddBox(0, 1.72, 2.60, 2.40, 1.92, 2.88)
	// Raised crew cab rear roof step.
	r.body.AddBox(0, 2.74, 1.88, 2.34, 0.16, 1.40)

	// Wide panoramic split front windshield & 4 crew side windows.
	r.glass.AddBox(-0.56, 2.12, 4.05, 0.96, 0.66, 0.06)
	r.glass.AddBox(0.56, 2.12, 4.05, 0.96, 0.66, 0.06)
	// Front door windows & rear crew compartment windows.
	r.glass.AddBox(0, 2.12, 3.22, 2.44, 0.58, 0.88)
	r.glass.AddBox(0, 2.12, 1.88, 2.44, 0.58, 0.96)

	// Chrome front radiator grille, extended front bumper with siren, & dual stacked headlights.
	r.trim.AddBox(0, 1.24, 4.06, 1.24, 0.56, 0.06)
	for i := range 4 {
		r.tire.AddBox(0, 1.06+float64(i)*0.12, 4.09, 1.12, 0.03, 0.04)
	}
	r.trim.AddBox(0, 0.68, 4.18, 2.48, 0.28, 0.24)
	// Front bumper chrome siren speaker & bell.
	r.trim.AddCylinderZ(0.42, 0.84, 4.18, 0.09, 0.14, 12)
	for _, side := range []float64{-1, 1} {
		r.headlight.AddBox(side*0.94, 1.20, 4.06, 0.24, 0.14, 0.05)
		r.headlight.AddBox(side*0.94, 1.02, 4.06, 0.24, 0.12, 0.05)
		// Chrome side mirrors & vertical crew grab rails.
		r.addMirror(side, side*1.20, 2.04, 3.84, 0.22, 0.08, 0.42, 0.14)
		r.trim.AddCylinderY(side*1.22, 1.22, 2.10, 2.54, 0.025, 8)
		r.trim.AddCylinderY(side*1.22, 1.22, 2.10, 1.26, 0.025, 8)
	}

	// Glowing red/white emergency lightbar on front cab roof (Z = 3.68, Y = 2.74..2.94).
	r.trim.AddBox(0, 2.72, 3.68, 1.94, 0.08, 0.30)
	// Flanking glowing red emergency modules.
	r.taillight.AddBox(-0.62, 2.84, 3.68, 0.64, 0.16, 0.26)
	r.taillight.AddBox(0.62, 2.84, 3.68, 0.64, 0.16, 0.26)
	// Central glowing white strobe module.
	r.headlight.AddBox(0, 2.84, 3.68, 0.56, 0.16, 0.26)

	// Central pump panel bay behind crew cab (Z in [0.22, 1.12]).
	r.cargo.AddBox(0, 1.66, 0.67, 2.26, 1.76, 0.90)
	for _, side := range []float64{-1, 1} {
		// Discharge valves & pressure gauges.
		r.trim.AddCylinderX(side*1.16, 1.38, 0.48, 0.09, 0.10, 12)
		r.trim.AddCylinderX(side*1.16, 1.38, 0.86, 0.09, 0.10, 12)
		r.trim.AddBox(side*1.15, 1.88, 0.67, 0.05, 0.36, 0.66)
	}

	// Main apparatus body with side equipment compartments (Z in [-4.06, 0.22]).
	r.body.AddBox(0, 1.68, -1.92, 2.42, 1.84, 4.28)
	// Recessed metallic roller-shutter compartment doors on both sides.
	shutterZones := [][2]float64{
		{-0.92, 0.04},  // forward locker
		{-2.44, -1.32}, // over-wheel locker
		{-3.92, -3.14}, // rear locker
	}
	for _, side := range []float64{-1, 1} {
		for idx, zRange := range shutterZones {
			zc := (zRange[0] + zRange[1]) * 0.5
			zl := zRange[1] - zRange[0]
			yc, yh := 1.64, 1.24
			if idx == 1 {
				// Shorter compartment above tandem wheel wells.
				yc, yh = 1.92, 0.68
			}
			r.cargo.AddBox(side*1.21, yc, zc, 0.05, yh, zl)
			// Chrome pull handle at bottom of each shutter.
			r.trim.AddBox(side*1.24, yc-yh*0.42, zc, 0.03, 0.05, zl*0.58)
		}
		// Chrome fenderettes around rear tandem wheels.
		r.trim.AddBox(side*1.22, 1.26, -2.44, 0.08, 0.08, 2.24)
	}

	// Rooftop extendable aluminum ladder rack (Z in [-3.92, 0.96], Y in [2.64, 3.16]).
	// Rack stanchions.
	for _, rz := range []float64{-3.55, -1.45, 0.65} {
		r.trim.AddBox(-0.42, 2.74, rz, 0.08, 0.28, 0.10)
		r.trim.AddBox(0.42, 2.74, rz, 0.08, 0.28, 0.10)
		r.trim.AddBox(0, 2.86, rz, 0.92, 0.06, 0.08)
	}
	// Base ladder section side rails.
	for _, lx := range []float64{-0.36, 0.36} {
		r.trim.AddBox(lx, 2.98, -1.48, 0.06, 0.14, 4.88)
	}
	// Nested extendable fly-section rails slightly higher and narrower.
	for _, lx := range []float64{-0.26, 0.26} {
		r.trim.AddBox(lx, 3.10, -1.48, 0.05, 0.10, 4.44)
	}
	// Ladder rungs along the full length.
	const rungs = 15
	for i := range rungs {
		rz := -3.72 + float64(i)*(4.48/float64(rungs-1))
		r.trim.AddCylinderX(0, 2.98, rz, 0.022, 0.72, 8)
		r.trim.AddCylinderX(0, 3.10, rz, 0.018, 0.52, 8)
	}

	// Rear step bumper, vertical grab rails, rear beacon pods & glowing red taillights.
	r.trim.AddBox(0, 0.66, -4.16, 2.42, 0.18, 0.24)
	for _, side := range []float64{-1, 1} {
		r.trim.AddCylinderY(side*1.08, 0.88, 2.42, -4.10, 0.028, 8)
		r.taillight.AddBox(side*0.92, 1.18, -4.08, 0.24, 0.34, 0.05)
		// Rear roof red emergency beacon pods.
		r.trim.AddCylinderY(side*0.96, 2.60, 2.70, -3.88, 0.12, 12)
		r.taillight.AddCylinderY(side*0.96, 2.70, 2.88, -3.88, 0.10, 12)
	}
}

// addCylinderZ adds a smooth-sided, flat-capped cylinder aligned with the Z axis.
func (b *mthkBuilder) AddCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 6 {
		return
	}
	hz := length * 0.5
	b.addRod(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz - hz)},
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + hz)},
		radius, segs,
	)
}

// BuildMeshTruck generates a deterministic, grounded procedural heavy vehicle mesh.
func BuildMeshTruck(opts MeshTruckOptions) (*scenemodel.Built, MeshTruckReport, error) {
	o, err := mthkResolveOptions(opts)
	if err != nil {
		return nil, MeshTruckReport{}, err
	}

	rig := mthkNewRig()
	switch o.style {
	case "pickup":
		mthkBuildPickup(rig, o)
	case "semi":
		mthkBuildSemi(rig, o)
	case "dump":
		mthkBuildDump(rig, o)
	case "military":
		mthkBuildMilitary(rig, o)
	case "fire":
		mthkBuildFire(rig, o)
	}

	// Apply uniform length scaling and ground exact BoundsMin.Y == 0.
	minY := math.Inf(1)
	for _, b := range rig.AllBuilders() {
		for i := range b.pos {
			b.pos[i].X = float32(float64(b.pos[i].X) * o.scale)
			b.pos[i].Y = float32(float64(b.pos[i].Y) * o.scale)
			b.pos[i].Z = float32(float64(b.pos[i].Z) * o.scale)
			if float64(b.pos[i].Y) < minY {
				minY = float64(b.pos[i].Y)
			}
		}
	}
	if mthkIsFinite(minY) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range rig.AllBuilders() {
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	headEmissive := math3d.Vec3{}
	tailEmissive := math3d.Vec3{}
	if o.lit {
		headEmissive = math3d.Vec3{
			X: o.headColor.X * mthkHeadlightEmissive,
			Y: o.headColor.Y * mthkHeadlightEmissive,
			Z: o.headColor.Z * mthkHeadlightEmissive,
		}
		tailEmissive = math3d.Vec3{
			X: o.tailColor.X * mthkTaillightEmissive,
			Y: o.tailColor.Y * mthkTaillightEmissive,
			Z: o.tailColor.Z * mthkTaillightEmissive,
		}
	}

	type matSlot struct {
		name      string
		builder   *mthkBuilder
		color     math3d.Vec4
		roughness float64
		metallic  float64
		emissive  math3d.Vec3
	}

	slots := []matSlot{
		{
			name:      "body",
			builder:   rig.body,
			color:     o.bodyColor,
			roughness: o.defaults.bodyRoughness,
			metallic:  o.defaults.bodyMetallic,
		},
		{
			name:      "trim",
			builder:   rig.trim,
			color:     o.trimColor,
			roughness: o.defaults.trimRoughness,
			metallic:  o.defaults.trimMetallic,
		},
		{
			name:      "glass",
			builder:   rig.glass,
			color:     o.glassColor,
			roughness: mthkGlassRoughness,
			metallic:  mthkGlassMetallic,
		},
		{
			name:      "tire",
			builder:   rig.tire,
			color:     o.wheelColor,
			roughness: mthkTireRoughness,
			metallic:  mthkTireMetallic,
		},
		{
			name:      "cargo",
			builder:   rig.cargo,
			color:     o.cargoColor,
			roughness: o.defaults.cargoRoughness,
			metallic:  o.defaults.cargoMetallic,
		},
		{
			name:      "headlight",
			builder:   rig.headlight,
			color:     o.headColor,
			roughness: mthkLensRoughness,
			metallic:  0,
			emissive:  headEmissive,
		},
		{
			name:      "taillight",
			builder:   rig.taillight,
			color:     o.tailColor,
			roughness: mthkLensRoughness,
			metallic:  0,
			emissive:  tailEmissive,
		},
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.builder.Empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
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
			hasEmissive = true
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: float32(sl.roughness),
				Metallic:  float32(sl.metallic),
				Emissive:  sl.emissive,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mthkCleanZero(bMin[axis])
		bMax[axis] = mthkCleanZero(bMax[axis])
	}

	nodeName := "truck_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshTruckReport{}, err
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

	report := MeshTruckReport{
		Style:       o.style,
		Length:      o.length,
		BedAngle:    o.bedAngle,
		Lit:         o.lit,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   len(parts),
		Submeshes:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshTruckGLB generates a procedural truck mesh and writes it atomically as a GLB file.
func WriteMeshTruckGLB(outPath string, opts MeshTruckOptions) (MeshTruckReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshTruckReport{}, fmt.Errorf("gen mesh truck: output path is required")
	}
	built, report, err := BuildMeshTruck(opts)
	if err != nil {
		return MeshTruckReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTruckReport{}, fmt.Errorf("gen mesh truck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTruckReport{}, err
	}
	if err := mthkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTruckReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mthkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtruck-*.tmp")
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
