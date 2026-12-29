package authormeshbathtub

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

// Supported procedural blacksmith anvil styles for BuildMeshAnvil and GenerateMeshAnvilGLB.
const (
	AnvilStyleLondon      = "london"
	AnvilStyleContinental = "continental"
	AnvilStyleDwarven     = "dwarven"
	AnvilStyleStump       = "stump"
	AnvilStyleStake       = "stake"
)

// Default dimensions, seed, and sRGB material colours for procedural blacksmith anvils.
const (
	DefaultAnvilLength      = 0.72
	DefaultAnvilHeight      = 0.35
	DefaultAnvilStandHeight = 0.85
	DefaultAnvilSeed        = int64(1)
	DefaultAnvilIronColor   = "#34383e"
	DefaultAnvilFaceColor   = "#b8bfc8"
	DefaultAnvilWoodColor   = "#6b472a"

	manvRuneColorHex      = "#ff7a1a"
	manvIronMetallic      = float32(0.86)
	manvIronRoughness     = float32(0.48)
	manvFaceMetallic      = float32(0.94)
	manvFaceRoughness     = float32(0.22)
	manvWoodMetallic      = float32(0.0)
	manvWoodRoughness     = float32(0.82)
	manvRuneMetallic      = float32(0.15)
	manvRuneRoughness     = float32(0.20)
	manvRuneEmissiveScale = float32(2.4)
)

// MeshAnvilOptions configures BuildMeshAnvil, BuildMeshAnvilGLBBytes, and GenerateMeshAnvilGLB.
type MeshAnvilOptions struct {
	// Style selects the anvil silhouette: london, continental, dwarven, stump, or stake.
	// Empty defaults to london.
	Style string
	// Length is the overall horn-to-heel anvil length in metres (> 0, default 0.72).
	Length float64
	// Height is the total prop height in metres (> 0; 0 selects 0.35 bare or 0.85 with stand/stump/stake).
	Height float64
	// Stand mounts any anvil style on a banded wooden stump stand block (implicitly enabled for stump and stake).
	Stand bool
	// Hammer places a resting blacksmith cross-peen hammer on the anvil face.
	Hammer bool
	// IronColor is the sRGB #RRGGBB forged iron body colour (default #34383e).
	IronColor string
	// FaceColor is the sRGB #RRGGBB polished hardened steel face colour (default #b8bfc8).
	FaceColor string
	// WoodColor is the sRGB #RRGGBB timber stump and hammer handle colour (default #6b472a).
	WoodColor string
	// Seed controls deterministic subtle organic variation (stump bark/taper, hammer angle).
	Seed int64
}

// DefaultMeshAnvilOptions returns the default procedural blacksmith anvil generation settings.
func DefaultMeshAnvilOptions() MeshAnvilOptions {
	return MeshAnvilOptions{
		Style:     AnvilStyleLondon,
		Length:    DefaultAnvilLength,
		Height:    0,
		Stand:     false,
		Hammer:    false,
		IronColor: DefaultAnvilIronColor,
		FaceColor: DefaultAnvilFaceColor,
		WoodColor: DefaultAnvilWoodColor,
		Seed:      DefaultAnvilSeed,
	}
}

// MeshAnvilStyles returns all supported anvil styles in canonical order.
func MeshAnvilStyles() []string {
	return []string{
		AnvilStyleLondon,
		AnvilStyleContinental,
		AnvilStyleDwarven,
		AnvilStyleStump,
		AnvilStyleStake,
	}
}

// ParseMeshAnvilStyle validates and normalizes an anvil style name. Empty input defaults to london.
func ParseMeshAnvilStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return AnvilStyleLondon, nil
	}
	switch s {
	case AnvilStyleLondon, AnvilStyleContinental, AnvilStyleDwarven, AnvilStyleStump, AnvilStyleStake:
		return s, nil
	default:
		return "", fmt.Errorf("gen mesh anvil: unsupported style %q (want one of: %s)", raw, strings.Join(MeshAnvilStyles(), ", "))
	}
}

// MeshAnvilReport summarizes the geometry, materials, and bounds of a generated anvil prop.
type MeshAnvilReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Height    float64    `json:"height"`
	Stand     bool       `json:"stand"`
	Hammer    bool       `json:"hammer"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type manvResolvedOpts struct {
	style     string
	length    float64
	height    float64
	stand     bool
	hammer    bool
	seed      int64
	ironColor math3d.Vec4
	faceColor math3d.Vec4
	woodColor math3d.Vec4
	runeColor math3d.Vec4
}

func manvNormalizeOptions(opts MeshAnvilOptions) (manvResolvedOpts, error) {
	style, err := ParseMeshAnvilStyle(opts.Style)
	if err != nil {
		return manvResolvedOpts{}, err
	}
	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length < 0 {
		return manvResolvedOpts{}, fmt.Errorf("gen mesh anvil: length must be finite and > 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		length = DefaultAnvilLength
	}
	if length < 0.05 || length > 20.0 {
		return manvResolvedOpts{}, fmt.Errorf("gen mesh anvil: length must be in [0.05, 20.0], got %v", length)
	}

	effStand := opts.Stand || style == AnvilStyleStump || style == AnvilStyleStake

	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return manvResolvedOpts{}, fmt.Errorf("gen mesh anvil: height must be finite and > 0, got %v", opts.Height)
	}
	height := opts.Height
	if height == 0 {
		if effStand {
			height = DefaultAnvilStandHeight
		} else {
			height = DefaultAnvilHeight
		}
	}
	if height < 0.05 || height > 20.0 {
		return manvResolvedOpts{}, fmt.Errorf("gen mesh anvil: height must be in [0.05, 20.0], got %v", height)
	}

	ironCol, err := manvParseHexColor(opts.IronColor, DefaultAnvilIronColor, "iron-color")
	if err != nil {
		return manvResolvedOpts{}, err
	}
	faceCol, err := manvParseHexColor(opts.FaceColor, DefaultAnvilFaceColor, "face-color")
	if err != nil {
		return manvResolvedOpts{}, err
	}
	woodCol, err := manvParseHexColor(opts.WoodColor, DefaultAnvilWoodColor, "wood-color")
	if err != nil {
		return manvResolvedOpts{}, err
	}
	runeCol, err := manvParseHexColor(manvRuneColorHex, manvRuneColorHex, "rune-color")
	if err != nil {
		return manvResolvedOpts{}, err
	}

	return manvResolvedOpts{
		style:     style,
		length:    length,
		height:    height,
		stand:     effStand,
		hammer:    opts.Hammer,
		seed:      opts.Seed,
		ironColor: ironCol,
		faceColor: faceCol,
		woodColor: woodCol,
		runeColor: runeCol,
	}, nil
}

func manvParseHexColor(raw, def, label string) (math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = def
	}
	hex := strings.TrimPrefix(s, "#")
	if len(hex) != 6 {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, s)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return math3d.Vec4{
		X: float32(manvSRGBToLinear(r)),
		Y: float32(manvSRGBToLinear(g)),
		Z: float32(manvSRGBToLinear(b)),
		W: 1,
	}, nil
}

func manvSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// manvRNG is a deterministic splitmix64 PRNG.
type manvRNG struct {
	state uint64
}

func manvNewRNG(seed int64) *manvRNG {
	return &manvRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *manvRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *manvRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *manvRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

// manvMeshBuilder accumulates triangles with guaranteed outward unit normals and clean planar UVs.
type manvMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func manvVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func manvVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func manvVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func manvVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func manvVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func manvVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func manvVecNorm(a [3]float64) [3]float64 {
	l := manvVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func manvTangentBasis(n [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := manvVecNorm(manvVecCross(ref, n))
	v := manvVecCross(n, u)
	return u, v
}

func (b *manvMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	gn := manvVecCross(manvVecSub(p1, p0), manvVecSub(p2, p0))
	if manvVecLen(gn) < 1e-12 {
		return
	}
	nn := manvVecNorm(n)
	if manvVecDot(gn, nn) < 0 {
		p1, p2 = p2, p1
	}
	uAxis, vAxis := manvTangentBasis(nn)
	nf := math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	base := uint32(len(b.pos))
	for _, p := range [3][3]float64{p0, p1, p2} {
		b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.nrm = append(b.nrm, nf)
		b.uv = append(b.uv, math3d.Vec2{
			X: float32(manvVecDot(p, uAxis)),
			Y: float32(manvVecDot(p, vAxis)),
		})
	}
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *manvMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := manvVecNorm(n)
	gn := manvVecCross(manvVecSub(p1, p0), manvVecSub(p2, p0))
	if manvVecLen(gn) < 1e-12 {
		gn = manvVecCross(manvVecSub(p2, p0), manvVecSub(p3, p0))
	}
	if manvVecLen(gn) < 1e-12 {
		return
	}
	if manvVecDot(gn, nn) < 0 {
		p1, p3 = p3, p1
	}
	uAxis, vAxis := manvTangentBasis(nn)
	nf := math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	base := uint32(len(b.pos))
	for _, p := range [4][3]float64{p0, p1, p2, p3} {
		b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.nrm = append(b.nrm, nf)
		b.uv = append(b.uv, math3d.Vec2{
			X: float32(manvVecDot(p, uAxis)),
			Y: float32(manvVecDot(p, vAxis)),
		})
	}
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *manvMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func (b *manvMeshBuilder) AddOrientedBox(center, ax, ay, az [3]float64, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	ax = manvVecNorm(ax)
	ay = manvVecNorm(ay)
	az = manvVecNorm(az)
	hx := manvVecScale(ax, sx*0.5)
	hy := manvVecScale(ay, sy*0.5)
	hz := manvVecScale(az, sz*0.5)
	pt := func(ix, iy, iz float64) [3]float64 {
		return [3]float64{
			center[0] + ix*hx[0] + iy*hy[0] + iz*hz[0],
			center[1] + ix*hx[1] + iy*hy[1] + iz*hz[1],
			center[2] + ix*hx[2] + iy*hy[2] + iz*hz[2],
		}
	}
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), az)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), manvVecScale(az, -1))
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ax)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), manvVecScale(ax, -1))
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ay)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), manvVecScale(ay, -1))
}

func manvRingCentroid(ring [][3]float64) [3]float64 {
	var c [3]float64
	if len(ring) == 0 {
		return c
	}
	for _, p := range ring {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1.0 / float64(len(ring))
	return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
}

// addLoft stitches consecutive closed polygon rings of equal vertex count into a watertight solid,
// orienting every face outward away from the ring centroids.
func (b *manvMeshBuilder) AddLoft(rings [][][3]float64, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	m := len(rings[0])
	if m < 3 {
		return
	}
	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		if len(r0) != m || len(r1) != m {
			continue
		}
		c0 := manvRingCentroid(r0)
		c1 := manvRingCentroid(r1)
		midC := manvVecScale(manvVecAdd(c0, c1), 0.5)
		for i := 0; i < m; i++ {
			j := (i + 1) % m
			p00, p01 := r0[i], r0[j]
			p11, p10 := r1[j], r1[i]
			gn := manvVecCross(manvVecSub(p01, p00), manvVecSub(p10, p00))
			if manvVecLen(gn) < 1e-12 {
				gn = manvVecCross(manvVecSub(p11, p01), manvVecSub(p10, p01))
			}
			if manvVecLen(gn) < 1e-12 {
				continue
			}
			faceMid := manvVecScale(manvVecAdd(manvVecAdd(p00, p01), manvVecAdd(p11, p10)), 0.25)
			outDir := manvVecSub(faceMid, midC)
			if manvVecDot(gn, outDir) < 0 {
				gn = manvVecScale(gn, -1)
			}
			b.AddQuad(p00, p01, p11, p10, manvVecNorm(gn))
		}
	}
	if capStart {
		r0 := rings[0]
		c0 := manvRingCentroid(r0)
		c1 := manvRingCentroid(rings[1])
		outDir := manvVecNorm(manvVecSub(c0, c1))
		for i := 0; i < m; i++ {
			j := (i + 1) % m
			b.AddTri(c0, r0[i], r0[j], outDir)
		}
	}
	if capEnd {
		rLast := rings[len(rings)-1]
		cLast := manvRingCentroid(rLast)
		cPrev := manvRingCentroid(rings[len(rings)-2])
		outDir := manvVecNorm(manvVecSub(cLast, cPrev))
		for i := 0; i < m; i++ {
			j := (i + 1) % m
			b.AddTri(cLast, rLast[i], rLast[j], outDir)
		}
	}
}

// manvChamferRectY builds an 8-vertex horizontal chamfered rectangle ring at height y.
func manvChamferRectY(x0, x1, z0, z1, y, ch float64) [][3]float64 {
	dx := (x1 - x0) * 0.5
	dz := (z1 - z0) * 0.5
	c := math.Min(ch, math.Min(dx, dz)*0.45)
	if c < 1e-6 {
		c = math.Min(dx, dz) * 0.08
	}
	return [][3]float64{
		{x0 + c, y, z0},
		{x1 - c, y, z0},
		{x1, y, z0 + c},
		{x1, y, z1 - c},
		{x1 - c, y, z1},
		{x0 + c, y, z1},
		{x0, y, z1 - c},
		{x0, y, z0 + c},
	}
}

// manvEllipseRingX builds an N-vertex elliptical ring in the YZ plane at coordinate x.
func manvEllipseRingX(x, cy, cz, ry, rz float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = [3]float64{
			x,
			cy + ry*math.Sin(theta),
			cz + rz*math.Cos(theta),
		}
	}
	return ring
}

// manvChamferRectX builds an 8-vertex chamfered rectangle ring in the YZ plane at coordinate x.
func manvChamferRectX(x, y0, y1, z0, z1, ch float64) [][3]float64 {
	dy := (y1 - y0) * 0.5
	dz := (z1 - z0) * 0.5
	c := math.Min(ch, math.Min(dy, dz)*0.45)
	if c < 1e-6 {
		c = math.Min(dy, dz) * 0.08
	}
	return [][3]float64{
		{x, y0, z0 + c},
		{x, y0, z1 - c},
		{x, y0 + c, z1},
		{x, y1 - c, z1},
		{x, y1, z1 - c},
		{x, y1, z0 + c},
		{x, y1 - c, z0},
		{x, y0 + c, z0},
	}
}

// manvAddCylinderY emits a closed vertical cylinder or frustum along Y.
func (b *manvMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-9 || segs < 3 {
		return
	}
	r0 := make([][3]float64, segs)
	r1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		r0[i] = [3]float64{cx + rBot*ct, y0, cz + rBot*st}
		r1[i] = [3]float64{cx + rTop*ct, y1, cz + rTop*st}
	}
	b.AddLoft([][][3]float64{r0, r1}, true, true)
}

// manvAddHardenedFace builds the hardened steel anvil top face slab with recessed hardy (square)
// and pritchel (small square) tool holes, without coplanar overlap.
func manvAddHardenedFace(face *manvMeshBuilder, x0, x1, yBot, yTop, z0, z1 float64, hardyX, hardySize, pritchelX, pritchelSize float64) {
	if x1 <= x0+1e-6 || yTop <= yBot+1e-6 || z1 <= z0+1e-6 {
		return
	}
	// Clamp holes safely inside the face slab.
	margin := math.Min(z1-z0, x1-x0) * 0.10
	hHalf := math.Min(hardySize*0.5, (z1-z0)*0.22)
	pHalf := math.Min(pritchelSize*0.5, (z1-z0)*0.12)
	holeDepth := (yTop - yBot) * 0.72
	yFloor := yTop - holeDepth

	// Order holes left-to-right along X so we can slice the face into clean non-overlapping X bands.
	type holeSpec struct {
		x0, x1, z0, z1 float64
	}
	holes := make([]holeSpec, 0, 2)
	if hardySize > 1e-5 && hardyX-hHalf > x0+margin && hardyX+hHalf < x1-margin {
		holes = append(holes, holeSpec{
			x0: hardyX - hHalf,
			x1: hardyX + hHalf,
			z0: -hHalf,
			z1: +hHalf,
		})
	}
	if pritchelSize > 1e-5 && pritchelX-pHalf > x0+margin && pritchelX+pHalf < x1-margin {
		p := holeSpec{
			x0: pritchelX - pHalf,
			x1: pritchelX + pHalf,
			z0: -pHalf,
			z1: +pHalf,
		}
		overlaps := false
		for _, h := range holes {
			if p.x0 < h.x1+1e-4 && p.x1 > h.x0-1e-4 {
				overlaps = true
			}
		}
		if !overlaps {
			holes = append(holes, p)
		}
	}
	if len(holes) == 2 && holes[1].x0 < holes[0].x0 {
		holes[0], holes[1] = holes[1], holes[0]
	}

	// Emit solid X strips between holes, and for each hole X band emit -Z strip, +Z strip, and sunken floor.
	curX := x0
	for _, h := range holes {
		if h.x0 > curX+1e-6 {
			face.AddBox(curX, h.x0, yBot, yTop, z0, z1)
		}
		// Side strips flanking the hole in Z.
		face.AddBox(h.x0, h.x1, yBot, yTop, z0, h.z0)
		face.AddBox(h.x0, h.x1, yBot, yTop, h.z1, z1)
		// Sunken socket floor inside the hole.
		face.AddBox(h.x0, h.x1, yBot, yFloor, h.z0, h.z1)
		curX = h.x1
	}
	if x1 > curX+1e-6 {
		face.AddBox(curX, x1, yBot, yTop, z0, z1)
	}
}

type manvAnvilParts struct {
	iron *manvMeshBuilder
	face *manvMeshBuilder
	wood *manvMeshBuilder
	rune *manvMeshBuilder
}

// manvBuildLondonAnvil builds a classic London-pattern blacksmith anvil resting on baseY with height H and horn-to-heel length L.
// Returns the Y height of the top steel face and its X bounds for optional hammer placement.
func manvBuildLondonAnvil(p manvAnvilParts, baseY, L, H float64) (faceY, faceX0, faceX1, faceHalfZ float64) {
	W := L * 0.22
	halfW := W * 0.5
	faceThick := H * 0.075
	bodyTopY := baseY + H - faceThick
	faceY = baseY + H

	// Main vertical loft: splayed flanged feet -> waisted body -> broad chest under face.
	chFoot := W * 0.14
	chWaist := W * 0.16
	chTop := W * 0.06
	bodyRings := [][][3]float64{
		// Bottom foot pad
		manvChamferRectY(-0.34*L, 0.22*L, -0.78*halfW, 0.78*halfW, baseY, chFoot),
		// Foot flange lip
		manvChamferRectY(-0.34*L, 0.22*L, -0.78*halfW, 0.78*halfW, baseY+0.11*H, chFoot),
		// Stepped foot shoulder
		manvChamferRectY(-0.27*L, 0.16*L, -0.60*halfW, 0.60*halfW, baseY+0.20*H, chWaist),
		// Sculpted narrow waist
		manvChamferRectY(-0.20*L, 0.11*L, -0.38*halfW, 0.38*halfW, baseY+0.44*H, chWaist),
		// Upper waist flare
		manvChamferRectY(-0.23*L, 0.13*L, -0.44*halfW, 0.44*halfW, baseY+0.64*H, chWaist*0.8),
		// Chest under heel and table
		manvChamferRectY(-0.36*L, 0.17*L, -0.50*halfW, 0.50*halfW, baseY+0.80*H, chTop),
		// Top under face
		manvChamferRectY(-0.46*L, 0.16*L, -halfW, halfW, bodyTopY, chTop*0.5),
	}
	p.iron.AddLoft(bodyRings, true, true)

	// Stepped cutting table between the face (+0.16*L) and horn root (+0.25*L).
	tableTopY := faceY - 0.055*H
	tableRings := [][][3]float64{
		manvChamferRectX(0.15*L, baseY+0.66*H, tableTopY, -0.92*halfW, 0.92*halfW, W*0.06),
		manvChamferRectX(0.25*L, baseY+0.70*H, tableTopY, -0.74*halfW, 0.74*halfW, W*0.08),
	}
	p.iron.AddLoft(tableRings, true, true)

	// Tapered conical bick / horn extending from +0.24*L to +0.54*L.
	const hornSegs = 12
	const hornSteps = 6
	hornX0 := 0.24 * L
	hornX1 := 0.54 * L
	hornTopY := tableTopY - 0.025*H
	hornBotY0 := baseY + 0.70*H
	hornRings := make([][][3]float64, 0, hornSteps+1)
	for i := 0; i <= hornSteps; i++ {
		t := float64(i) / float64(hornSteps)
		x := hornX0 + t*(hornX1-hornX0)
		// Top edge slopes gently down; underside curves smoothly upward to the rounded conical tip.
		topY := hornTopY - 0.015*H*t
		botY := hornBotY0 + (topY-hornBotY0)*(0.86*math.Pow(t, 0.78))
		ry := math.Max((topY-botY)*0.5, 0.004*H)
		cy := (topY + botY) * 0.5
		rz := math.Max(0.72*halfW*(1.0-0.90*math.Pow(t, 0.85)), 0.004*H)
		hornRings = append(hornRings, manvEllipseRingX(x, cy, 0, ry, rz, hornSegs))
	}
	p.iron.AddLoft(hornRings, true, true)

	// Hardened steel top face with recessed hardy and pritchel holes.
	faceX0 = -0.46 * L
	faceX1 = 0.16 * L
	faceHalfZ = halfW
	manvAddHardenedFace(p.face, faceX0, faceX1, bodyTopY, faceY, -halfW, halfW, -0.32*L, W*0.24, -0.21*L, W*0.13)

	return faceY, faceX0, faceX1, faceHalfZ
}

// manvBuildContinentalAnvil builds a double-horned European anvil (conical round horn + pyramidal square horn).
func manvBuildContinentalAnvil(p manvAnvilParts, baseY, L, H float64) (faceY, faceX0, faceX1, faceHalfZ float64) {
	W := L * 0.23
	halfW := W * 0.5
	faceThick := H * 0.075
	bodyTopY := baseY + H - faceThick
	faceY = baseY + H

	// Sculpted waisted pedestal with splayed dual-step base.
	bodyRings := [][][3]float64{
		manvChamferRectY(-0.26*L, 0.26*L, -0.82*halfW, 0.82*halfW, baseY, W*0.16),
		manvChamferRectY(-0.26*L, 0.26*L, -0.82*halfW, 0.82*halfW, baseY+0.12*H, W*0.16),
		manvChamferRectY(-0.20*L, 0.20*L, -0.62*halfW, 0.62*halfW, baseY+0.24*H, W*0.16),
		manvChamferRectY(-0.15*L, 0.15*L, -0.42*halfW, 0.42*halfW, baseY+0.48*H, W*0.14),
		manvChamferRectY(-0.20*L, 0.20*L, -0.52*halfW, 0.52*halfW, baseY+0.72*H, W*0.10),
		manvChamferRectY(-0.25*L, 0.25*L, -halfW, halfW, bodyTopY, W*0.04),
	}
	p.iron.AddLoft(bodyRings, true, true)

	// Conical round horn (+X: +0.24*L to +0.50*L).
	const hornSegs = 12
	const hornSteps = 5
	conicalRings := make([][][3]float64, 0, hornSteps+1)
	for i := 0; i <= hornSteps; i++ {
		t := float64(i) / float64(hornSteps)
		x := 0.24*L + t*(0.26*L)
		topY := faceY - 0.025*H - 0.01*H*t
		botY := baseY + 0.68*H + (topY-(baseY+0.68*H))*(0.88*math.Pow(t, 0.80))
		ry := math.Max((topY-botY)*0.5, 0.004*H)
		cy := (topY + botY) * 0.5
		rz := math.Max(0.84*halfW*(1.0-0.90*math.Pow(t, 0.85)), 0.004*H)
		conicalRings = append(conicalRings, manvEllipseRingX(x, cy, 0, ry, rz, hornSegs))
	}
	p.iron.AddLoft(conicalRings, true, true)

	// Pyramidal square horn (-X: -0.24*L to -0.50*L).
	pyramidalRings := make([][][3]float64, 0, hornSteps+1)
	for i := 0; i <= hornSteps; i++ {
		t := float64(i) / float64(hornSteps)
		x := -0.24*L - t*(0.26*L)
		topY := faceY - 0.005*H - 0.01*H*t
		botY := baseY + 0.68*H + (topY-(baseY+0.68*H))*(0.82*math.Pow(t, 0.85))
		hz := math.Max(0.92*halfW*(1.0-0.78*t), 0.012*W)
		ch := math.Min(hz*0.18, (topY-botY)*0.18)
		pyramidalRings = append(pyramidalRings, manvChamferRectX(x, botY, topY, -hz, hz, ch))
	}
	p.iron.AddLoft(pyramidalRings, true, true)

	// Hardened steel top face over the central body.
	faceX0 = -0.25 * L
	faceX1 = 0.25 * L
	faceHalfZ = halfW
	manvAddHardenedFace(p.face, faceX0, faceX1, bodyTopY, faceY, -halfW, halfW, -0.14*L, W*0.24, 0.14*L, W*0.13)

	return faceY, faceX0, faceX1, faceHalfZ
}

// manvBuildDwarvenAnvil builds a heavy faceted/chamfered fantasy dwarven forge anvil
// with stepped geometric base, chunky dual horns, and glowing emissive rune inlay band.
func manvBuildDwarvenAnvil(p manvAnvilParts, baseY, L, H float64) (faceY, faceX0, faceX1, faceHalfZ float64) {
	W := L * 0.27
	halfW := W * 0.5
	faceThick := H * 0.095
	bodyTopY := baseY + H - faceThick
	faceY = baseY + H

	// Bold stepped geometric chamfered base and waisted pillar.
	bodyRings := [][][3]float64{
		manvChamferRectY(-0.34*L, 0.34*L, -0.92*halfW, 0.92*halfW, baseY, W*0.22),
		manvChamferRectY(-0.34*L, 0.34*L, -0.92*halfW, 0.92*halfW, baseY+0.13*H, W*0.22),
		manvChamferRectY(-0.27*L, 0.27*L, -0.76*halfW, 0.76*halfW, baseY+0.18*H, W*0.20),
		manvChamferRectY(-0.27*L, 0.27*L, -0.76*halfW, 0.76*halfW, baseY+0.28*H, W*0.20),
		manvChamferRectY(-0.21*L, 0.21*L, -0.58*halfW, 0.58*halfW, baseY+0.36*H, W*0.16),
		manvChamferRectY(-0.21*L, 0.21*L, -0.58*halfW, 0.58*halfW, baseY+0.64*H, W*0.16),
		manvChamferRectY(-0.29*L, 0.29*L, -0.94*halfW, 0.94*halfW, baseY+0.78*H, W*0.14),
		manvChamferRectY(-0.31*L, 0.31*L, -halfW, halfW, bodyTopY, W*0.10),
	}
	p.iron.AddLoft(bodyRings, true, true)

	// Four chunky geometric corner buttresses anchoring the waist to the stepped base.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx0 := sx * 0.20 * L
			bx1 := sx * 0.31 * L
			if bx0 > bx1 {
				bx0, bx1 = bx1, bx0
			}
			bz0 := sz * 0.52 * halfW
			bz1 := sz * 0.86 * halfW
			if bz0 > bz1 {
				bz0, bz1 = bz1, bz0
			}
			p.iron.AddBox(bx0, bx1, baseY+0.12*H, baseY+0.34*H, bz0, bz1)
		}
	}

	// Chunky faceted dual horns (+X and -X armored prows).
	for _, dir := range []float64{1, -1} {
		r0 := manvChamferRectX(dir*0.29*L, baseY+0.64*H, faceY-0.02*H, -0.90*halfW, 0.90*halfW, W*0.14)
		r1 := manvChamferRectX(dir*0.41*L, baseY+0.73*H, faceY-0.025*H, -0.62*halfW, 0.62*halfW, W*0.12)
		r2 := manvChamferRectX(dir*0.50*L, baseY+0.84*H, faceY-0.04*H, -0.26*halfW, 0.26*halfW, W*0.06)
		p.iron.AddLoft([][][3]float64{r0, r1, r2}, true, true)
	}

	// Glowing emissive dwarven rune inlay band wrapping the waist + side diamond rune emblems.
	bandY0 := baseY + 0.46*H
	bandY1 := baseY + 0.54*H
	bandPad := W * 0.025
	bandRings := [][][3]float64{
		manvChamferRectY(-0.21*L-bandPad, 0.21*L+bandPad, -0.58*halfW-bandPad, 0.58*halfW+bandPad, bandY0, W*0.16),
		manvChamferRectY(-0.21*L-bandPad, 0.21*L+bandPad, -0.58*halfW-bandPad, 0.58*halfW+bandPad, bandY1, W*0.16),
	}
	p.rune.AddLoft(bandRings, true, true)

	// Side diamond rune glyphs on +Z and -Z waist flanks.
	diagAx := manvVecNorm([3]float64{1, 1, 0})
	diagAy := manvVecNorm([3]float64{-1, 1, 0})
	diagAz := [3]float64{0, 0, 1}
	runeSize := H * 0.11
	runeThick := W * 0.04
	for _, sz := range []float64{-1, 1} {
		for _, rx := range []float64{-0.09 * L, 0, 0.09 * L} {
			center := [3]float64{rx, baseY + 0.50*H, sz * (0.58*halfW + bandPad*0.9)}
			p.rune.AddOrientedBox(center, diagAx, diagAy, diagAz, runeSize, runeSize, runeThick)
		}
	}

	// Hardened beveled steel top face with hardy & pritchel holes.
	faceX0 = -0.31 * L
	faceX1 = 0.31 * L
	faceHalfZ = halfW
	manvAddHardenedFace(p.face, faceX0, faceX1, bodyTopY, faceY, -halfW, halfW, -0.18*L, W*0.22, 0.18*L, W*0.12)

	return faceY, faceX0, faceX1, faceHalfZ
}

// manvBuildStakeAnvil builds a compact medieval jeweler/armorer T-shaped stake anvil
// anchored in a heavy banded timber stand block.
func manvBuildStakeAnvil(p manvAnvilParts, L, H float64, rng *manvRNG) (faceY, faceX0, faceX1, faceHalfZ float64) {
	stumpH := H * 0.68
	stakeH := H - stumpH

	// Timber stand block (compact octagonal/cylindrical hewn block with top iron collar band).
	stumpRadius := math.Max(L*0.30, H*0.17)
	manvBuildStumpStand(p, stumpH, stumpRadius, rng)

	// Forged iron bolster collar plate seated on top of the timber stand.
	bolsterW := L * 0.17
	bolsterH := stakeH * 0.14
	p.iron.AddBox(-bolsterW*0.5, bolsterW*0.5, stumpH, stumpH+bolsterH, -bolsterW*0.5, bolsterW*0.5)

	// Tapered square forged iron shank/tang rising from the bolster into the T-head.
	headBotY := stumpH + stakeH*0.64
	shankRings := [][][3]float64{
		manvChamferRectY(-bolsterW*0.32, bolsterW*0.32, -bolsterW*0.32, bolsterW*0.32, stumpH+bolsterH, bolsterW*0.05),
		manvChamferRectY(-bolsterW*0.24, bolsterW*0.24, -bolsterW*0.24, bolsterW*0.24, headBotY, bolsterW*0.04),
	}
	p.iron.AddLoft(shankRings, true, true)

	// T-shaped bickern head spanning [-0.50*L, +0.50*L].
	headW := L * 0.13
	halfW := headW * 0.5
	faceThick := stakeH * 0.10
	bodyTopY := H - faceThick
	faceY = H

	// Central squared working crown.
	p.iron.AddBox(-0.14*L, 0.14*L, headBotY, bodyTopY, -halfW, halfW)

	// Slender conical round bick arm (+X: +0.13*L to +0.50*L).
	const armSegs = 10
	const armSteps = 5
	conicalRings := make([][][3]float64, 0, armSteps+1)
	for i := 0; i <= armSteps; i++ {
		t := float64(i) / float64(armSteps)
		x := 0.13*L + t*(0.37*L)
		topY := faceY - 0.03*stakeH - 0.02*stakeH*t
		botY := headBotY + (topY-headBotY)*(0.86*math.Pow(t, 0.80))
		ry := math.Max((topY-botY)*0.5, 0.004*stakeH)
		cy := (topY + botY) * 0.5
		rz := math.Max(0.85*halfW*(1.0-0.88*math.Pow(t, 0.85)), 0.004*stakeH)
		conicalRings = append(conicalRings, manvEllipseRingX(x, cy, 0, ry, rz, armSegs))
	}
	p.iron.AddLoft(conicalRings, true, true)

	// Flat tapered square/chisel arm (-X: -0.13*L to -0.50*L).
	chiselRings := make([][][3]float64, 0, armSteps+1)
	for i := 0; i <= armSteps; i++ {
		t := float64(i) / float64(armSteps)
		x := -0.13*L - t*(0.37*L)
		topY := faceY - 0.01*stakeH*t
		botY := headBotY + (topY-headBotY)*(0.82*math.Pow(t, 0.85))
		hz := math.Max(0.95*halfW*(1.0-0.65*t), 0.015*headW)
		ch := math.Min(hz*0.14, (topY-botY)*0.14)
		chiselRings = append(chiselRings, manvChamferRectX(x, botY, topY, -hz, hz, ch))
	}
	p.iron.AddLoft(chiselRings, true, true)

	// Polished steel top working face on the central crown with small pritchel hole.
	faceX0 = -0.14 * L
	faceX1 = 0.14 * L
	faceHalfZ = halfW
	manvAddHardenedFace(p.face, faceX0, faceX1, bodyTopY, faceY, -halfW, halfW, 0, 0, -0.05*L, headW*0.16)

	return faceY, faceX0, faceX1, faceHalfZ
}

// manvBuildStumpStand builds a banded heavy timber tree-stump block grounded at Y = 0 up to stumpH.
func manvBuildStumpStand(p manvAnvilParts, stumpH, radius float64, rng *manvRNG) {
	const segs = 16
	const ringsN = 5

	// Deterministic subtle organic bark radius wobble per radial angle.
	wobble := make([]float64, segs)
	for i := 0; i < segs; i++ {
		wobble[i] = 1.0 + rng.RangeF(-0.035, 0.035)
	}

	rings := make([][][3]float64, ringsN)
	for ri := 0; ri < ringsN; ri++ {
		t := float64(ri) / float64(ringsN-1)
		y := t * stumpH
		// Root flare at the base, slight waist, sturdy flat top.
		flare := 1.0 + 0.14*math.Pow(1.0-t, 2.6) - 0.03*math.Sin(t*math.Pi)
		ring := make([][3]float64, segs)
		for si := 0; si < segs; si++ {
			theta := 2.0 * math.Pi * float64(si) / float64(segs)
			r := radius * flare * wobble[si]
			ring[si] = [3]float64{r * math.Cos(theta), y, r * math.Sin(theta)}
		}
		rings[ri] = ring
	}
	p.wood.AddLoft(rings, true, true)

	// Two forged iron hoop bands wrapping the timber stump with rivet studs.
	bandH := stumpH * 0.065
	bandOffset := radius * 0.048
	for _, frac := range []float64{0.24, 0.80} {
		yMid := stumpH * frac
		flare := 1.0 + 0.14*math.Pow(1.0-frac, 2.6) - 0.03*math.Sin(frac*math.Pi)
		rBand := radius*flare*1.035 + bandOffset
		p.iron.AddCylinderY(0, 0, yMid-bandH*0.5, yMid+bandH*0.5, rBand, rBand, segs)

		// Forged rivet studs around the iron hoop.
		rivetR := bandH * 0.22
		for si := 0; si < segs; si += 4 {
			theta := 2.0 * math.Pi * float64(si) / float64(segs)
			rx := (rBand + rivetR*0.4) * math.Cos(theta)
			rz := (rBand + rivetR*0.4) * math.Sin(theta)
			p.iron.AddBox(rx-rivetR, rx+rivetR, yMid-rivetR, yMid+rivetR, rz-rivetR, rz+rivetR)
		}
	}
}

// manvBuildHoldDownStraps adds forged iron strap brackets clamping the anvil base onto the stump top.
func manvBuildHoldDownStraps(p manvAnvilParts, stumpTopY, L, anvilH float64) {
	W := L * 0.22
	strapW := L * 0.055
	strapT := anvilH * 0.038
	footH := anvilH * 0.115
	zSpan := W * 0.92
	for _, sx := range []float64{-0.22 * L, 0.10 * L} {
		// Horizontal bridge bar across the anvil foot flange.
		p.iron.AddBox(sx-strapW*0.5, sx+strapW*0.5, stumpTopY+footH, stumpTopY+footH+strapT, -zSpan*0.5, zSpan*0.5)
		// Vertical clamping legs down to the timber stump top + bolted anchor tabs.
		for _, sz := range []float64{-1, 1} {
			zLeg := sz * (zSpan*0.5 - strapT*0.5)
			p.iron.AddBox(sx-strapW*0.5, sx+strapW*0.5, stumpTopY, stumpTopY+footH+strapT, zLeg-strapT*0.5, zLeg+strapT*0.5)
			zTab0 := sz * (zSpan * 0.5)
			zTab1 := sz * (zSpan*0.5 + strapW*0.75)
			if zTab0 > zTab1 {
				zTab0, zTab1 = zTab1, zTab0
			}
			p.iron.AddBox(sx-strapW*0.55, sx+strapW*0.55, stumpTopY, stumpTopY+strapT*0.9, zTab0, zTab1)
		}
	}
}

// manvBuildHammer places a resting blacksmith cross-peen hammer cleanly on top of the anvil face.
func manvBuildHammer(p manvAnvilParts, faceY, faceX0, faceX1, L float64, rng *manvRNG) {
	// Scale hammer proportionally to anvil length (typical 0.34 m handle for 0.72 m anvil).
	handleLen := L * 0.46
	headLen := L * 0.17
	headW := L * 0.068
	headH := L * 0.068
	handleR := headW * 0.25

	// Slight deterministic yaw angle so the hammer sits naturally across the face.
	yaw := rng.RangeF(0.22, 0.46)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	// Hammer local axes: ax along handle, az along head strike axis, ay upward.
	ax := [3]float64{cy, 0, sy}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{-sy, 0, cy}

	// Place hammer head centered near the middle of the working face, resting flush on faceY.
	cx := (faceX0 + faceX1) * 0.5
	headCenter := [3]float64{cx + 0.04*L, faceY + headH*0.5, 0}

	// Forged iron cross-peen head body.
	p.iron.AddOrientedBox(headCenter, ax, ay, az, headW, headH, headLen*0.64)

	// Polished steel octagonal/rectangular striking face on +az end.
	faceCenter := manvVecAdd(headCenter, manvVecScale(az, headLen*0.38))
	p.face.AddOrientedBox(faceCenter, ax, ay, az, headW*0.86, headH*0.86, headLen*0.16)

	// Tapered cross-peen wedge on -az end (lofted from head back to wedge ridge).
	peenStart := manvVecAdd(headCenter, manvVecScale(az, -headLen*0.32))
	peenTip := manvVecAdd(headCenter, manvVecScale(az, -headLen*0.54))
	mkRect := func(orig [3]float64, hw, hh float64) [][3]float64 {
		return [][3]float64{
			manvVecAdd(orig, manvVecAdd(manvVecScale(ax, -hw), manvVecScale(ay, -hh))),
			manvVecAdd(orig, manvVecAdd(manvVecScale(ax, +hw), manvVecScale(ay, -hh))),
			manvVecAdd(orig, manvVecAdd(manvVecScale(ax, +hw), manvVecScale(ay, +hh))),
			manvVecAdd(orig, manvVecAdd(manvVecScale(ax, -hw), manvVecScale(ay, +hh))),
		}
	}
	p.iron.AddLoft([][][3]float64{
		mkRect(peenStart, headW*0.46, headH*0.46),
		mkRect(peenTip, headW*0.12, headH*0.44),
	}, true, true)

	// Wooden hammer handle extending along -ax, tilted slightly down toward the face while staying >= faceY.
	const hSegs = 8
	const hSteps = 4
	handleRings := make([][][3]float64, 0, hSteps+1)
	for i := 0; i <= hSteps; i++ {
		t := float64(i) / float64(hSteps)
		dist := headW*0.55 - t*handleLen
		// Slight ergonomic grip swell near the butt end.
		rScale := 0.85 + 0.25*math.Sin(t*math.Pi*0.85)
		ry := handleR * rScale
		rz := handleR * 1.18 * rScale
		// Keep handle center gently descending toward faceY + ry so handle never clips below faceY.
		centerY := headCenter[1]*(1.0-t) + (faceY+ry+0.001)*t
		orig := [3]float64{
			headCenter[0] + ax[0]*dist,
			centerY,
			headCenter[2] + ax[2]*dist,
		}
		ring := make([][3]float64, hSegs)
		for si := 0; si < hSegs; si++ {
			theta := 2.0 * math.Pi * float64(si) / float64(hSegs)
			ring[si] = manvVecAdd(orig, manvVecAdd(manvVecScale(ay, ry*math.Sin(theta)), manvVecScale(az, rz*math.Cos(theta))))
		}
		handleRings = append(handleRings, ring)
	}
	p.wood.AddLoft(handleRings, true, true)
}

// BuildMeshAnvil generates a procedural blacksmith anvil prop as an in-memory scenemodel.Built
// grounded at Y = 0 with outward unit normals, clean UVs, and multi-material PBR assignment.
func BuildMeshAnvil(opts MeshAnvilOptions) (*scenemodel.Built, MeshAnvilReport, error) {
	norm, err := manvNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAnvilReport{}, err
	}

	rng := manvNewRNG(norm.seed)
	parts := manvAnvilParts{
		iron: &manvMeshBuilder{},
		face: &manvMeshBuilder{},
		wood: &manvMeshBuilder{},
		rune: &manvMeshBuilder{},
	}

	var faceY, faceX0, faceX1 float64

	if norm.style == AnvilStyleStake {
		faceY, faceX0, faceX1, _ = manvBuildStakeAnvil(parts, norm.length, norm.height, rng)
	} else {
		baseY := 0.0
		anvilH := norm.height
		if norm.stand {
			stumpH := norm.height * 0.62
			anvilH = norm.height - stumpH
			stumpRadius := math.Max(norm.length*0.32, norm.height*0.20)
			manvBuildStumpStand(parts, stumpH, stumpRadius, rng)
			manvBuildHoldDownStraps(parts, stumpH, norm.length, anvilH)
			baseY = stumpH
		}

		switch norm.style {
		case AnvilStyleLondon, AnvilStyleStump:
			faceY, faceX0, faceX1, _ = manvBuildLondonAnvil(parts, baseY, norm.length, anvilH)
		case AnvilStyleContinental:
			faceY, faceX0, faceX1, _ = manvBuildContinentalAnvil(parts, baseY, norm.length, anvilH)
		case AnvilStyleDwarven:
			faceY, faceX0, faceX1, _ = manvBuildDwarvenAnvil(parts, baseY, norm.length, anvilH)
		}
	}

	if norm.hammer {
		manvBuildHammer(parts, faceY, faceX0, faceX1, norm.length, rng)
	}

	type matSlot struct {
		name      string
		builder   *manvMeshBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}
	slots := []matSlot{
		{
			name:      "anvil_iron",
			builder:   parts.iron,
			color:     norm.ironColor,
			metallic:  manvIronMetallic,
			roughness: manvIronRoughness,
		},
		{
			name:      "anvil_face",
			builder:   parts.face,
			color:     norm.faceColor,
			metallic:  manvFaceMetallic,
			roughness: manvFaceRoughness,
		},
		{
			name:      "anvil_wood",
			builder:   parts.wood,
			color:     norm.woodColor,
			metallic:  manvWoodMetallic,
			roughness: manvWoodRoughness,
		},
		{
			name:      "anvil_rune",
			builder:   parts.rune,
			color:     norm.runeColor,
			metallic:  manvRuneMetallic,
			roughness: manvRuneRoughness,
			emissive: math3d.Vec3{
				X: norm.runeColor.X * manvRuneEmissiveScale,
				Y: norm.runeColor.Y * manvRuneEmissiveScale,
				Z: norm.runeColor.Z * manvRuneEmissiveScale,
			},
		},
	}

	// Ground strictly at Y = 0 across all emitted vertices.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.builder.pos {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	sceneParts := make([]scenemodel.Part, 0, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	var nextID uint32

	for _, sl := range slots {
		if len(sl.builder.idx) == 0 {
			continue
		}
		for _, v := range sl.builder.pos {
			bMin[0] = math.Min(bMin[0], float64(v.X))
			bMin[1] = math.Min(bMin[1], float64(v.Y))
			bMin[2] = math.Min(bMin[2], float64(v.Z))
			bMax[0] = math.Max(bMax[0], float64(v.X))
			bMax[1] = math.Max(bMax[1], float64(v.Y))
			bMax[2] = math.Max(bMax[2], float64(v.Z))
		}
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.builder.pos,
				Normals:   sl.builder.nrm,
				UVs:       sl.builder.uv,
				Indices:   sl.builder.idx,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Metallic:  sl.metallic,
				Roughness: sl.roughness,
				Emissive:  sl.emissive,
			},
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(sceneParts[len(sceneParts)-1].Mesh.Positions)
		totalTris += len(sl.builder.idx) / 3
		nextID++
	}

	if len(sceneParts) == 0 {
		return nil, MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: style %q produced no geometry", norm.style)
	}

	nodeName := "anvil_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	rep := MeshAnvilReport{
		Style:     norm.style,
		Length:    norm.length,
		Height:    norm.height,
		Stand:     norm.stand,
		Hammer:    norm.hammer,
		Seed:      norm.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// BuildMeshAnvilGLBBytes generates a procedural blacksmith anvil prop and encodes it as GLB bytes.
func BuildMeshAnvilGLBBytes(opts MeshAnvilOptions) ([]byte, MeshAnvilReport, error) {
	built, rep, err := BuildMeshAnvil(opts)
	if err != nil {
		return nil, MeshAnvilReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: export glb: %w", err)
	}
	rep.Bytes = len(glbBytes)
	return glbBytes, rep, nil
}

// GenerateMeshAnvilGLB generates a procedural blacksmith anvil prop and writes it atomically to outPath.
func GenerateMeshAnvilGLB(outPath string, opts MeshAnvilOptions) (MeshAnvilReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: output path is required")
	}
	glbBytes, rep, err := BuildMeshAnvilGLBBytes(opts)
	if err != nil {
		return MeshAnvilReport{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: mkdir: %w", err)
	}
	if err := manvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshAnvilReport{}, fmt.Errorf("gen mesh anvil: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func manvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshanvil-*.tmp")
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
