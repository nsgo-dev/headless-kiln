package meshbl

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfghtDefaultStyle  = "medieval"
	mfghtDefaultWidth  = 1.8
	mfghtDefaultDepth  = 1.2
	mfghtDefaultHeight = 2.8
	mfghtDefaultSeed   = int64(1)

	mfghtMinWidth  = 0.6
	mfghtMaxWidth  = 6.0
	mfghtMinDepth  = 0.5
	mfghtMaxDepth  = 4.5
	mfghtMinHeight = 1.0
	mfghtMaxHeight = 8.0
)

type mfghtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Lit     bool
	Bellows bool
	Seed    int64
}

type mfghtReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Bellows     bool       `json:"bellows"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfghtResult struct {
	clikit.Result
	mfghtReport
}

// mfghtStyleValues are the -style values of gen mesh blacksmithforge that build the forge hearths kiln gen mesh forgehearth built before it was merged into blacksmithforge, each naming the forgehearth style it builds.
var mfghtStyleValues = map[string]string{
	"stone-arch":      "medieval",
	"vaulted-smelter": "dwarven",
	"portable":        "portable",
}

// mfghtStyleNames lists mfghtStyleValues in help order.
var mfghtStyleNames = []string{"stone-arch", "vaulted-smelter", "portable"}

// mfghtArgs are the blacksmithforge flags the forgehearth styles read.
type mfghtArgs struct {
	style                string
	width, depth, height float64
	lit, bellows         bool
	seed                 int64
	out                  string
	asJSON               bool
}

// mfghtRun builds a forgehearth style with its own builder: -width, -depth, -height, -lit, -bellows and -seed keep their names and take forgehearth's defaults when unset and its ranges when set.
func mfghtRun(a *clikit.IO, set map[string]bool, v mfghtArgs) error {
	for _, name := range []string{"material", "tools"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	width, depth, height := mfghtDefaultWidth, mfghtDefaultDepth, mfghtDefaultHeight
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mfghtMinWidth || width > mfghtMaxWidth {
		return clikit.Usagef("-width must be finite and in [%g, %g] with -style %s, got %v", mfghtMinWidth, mfghtMaxWidth, v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mfghtMinDepth || depth > mfghtMaxDepth {
		return clikit.Usagef("-depth must be finite and in [%g, %g] with -style %s, got %v", mfghtMinDepth, mfghtMaxDepth, v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mfghtMinHeight || height > mfghtMaxHeight {
		return clikit.Usagef("-height must be finite and in [%g, %g] with -style %s, got %v", mfghtMinHeight, mfghtMaxHeight, v.style, height)
	}
	lit, bellows := true, true
	if set["lit"] {
		lit = v.lit
	}
	if set["bellows"] {
		bellows = v.bellows
	}
	seed := mfghtDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts := mfghtOptions{
		Style:   mfghtStyleValues[v.style],
		Width:   width,
		Depth:   depth,
		Height:  height,
		Lit:     lit,
		Bellows: bellows,
		Seed:    seed,
	}

	rep, err := mfghtWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mfghtResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshblacksmithforge"},
		mfghtReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, lit=%t, bellows=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Lit, rep.Bellows, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mfghtValidStyle(s string) bool {
	switch s {
	case "medieval", "dwarven", "portable":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mfghtRNG struct {
	state uint64
}

func mfghtNewRNG(seed int64) *mfghtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfghtRNG{state: s}
}

func (r *mfghtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mfghtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mfghtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Palette & PBR Materials
// -----------------------------------------------------------------------------

type mfghtPalette struct {
	stoneColor    [3]float64
	stoneRough    float32
	stoneMetal    float32
	brickColor    [3]float64
	ironColor     [3]float64
	ironRough     float32
	ironMetal     float32
	brassColor    [3]float64
	brassRough    float32
	brassMetal    float32
	woodColor     [3]float64
	leatherColor  [3]float64
	waterColor    [3]float64
	charcoalColor [3]float64
	emberColor    [3]float64
	emberGlow     float32
	hotSteelColor [3]float64
	hotSteelRough float32
	hotSteelMetal float32
	hotSteelGlow  float32
}

func mfghtSRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mfghtSRGBToLinear(float64(r) / 255.0),
		mfghtSRGBToLinear(float64(g) / 255.0),
		mfghtSRGBToLinear(float64(b) / 255.0),
	}
}

func mfghtSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfghtBuildPalette(style string, lit bool) mfghtPalette {
	p := mfghtPalette{
		stoneColor:    mfghtSRGB(92, 88, 84),
		stoneRough:    0.90,
		stoneMetal:    0.03,
		brickColor:    mfghtSRGB(138, 68, 48),
		ironColor:     mfghtSRGB(44, 46, 50),
		ironRough:     0.44,
		ironMetal:     0.86,
		brassColor:    mfghtSRGB(198, 152, 68),
		brassRough:    0.30,
		brassMetal:    0.90,
		woodColor:     mfghtSRGB(96, 62, 38),
		leatherColor:  mfghtSRGB(106, 58, 34),
		waterColor:    mfghtSRGB(24, 58, 72),
		charcoalColor: mfghtSRGB(28, 26, 26),
		emberColor:    mfghtSRGB(255, 118, 28),
		emberGlow:     3.2,
		hotSteelColor: mfghtSRGB(255, 92, 24),
		hotSteelRough: 0.36,
		hotSteelMetal: 0.65,
		hotSteelGlow:  2.4,
	}

	switch style {
	case "dwarven":
		p.stoneColor = mfghtSRGB(54, 56, 62)
		p.stoneRough = 0.84
		p.stoneMetal = 0.08
		p.brickColor = mfghtSRGB(96, 52, 42)
		p.ironColor = mfghtSRGB(38, 40, 46)
		p.ironRough = 0.38
		p.ironMetal = 0.90
		p.brassColor = mfghtSRGB(214, 162, 64)
		p.brassRough = 0.26
		p.brassMetal = 0.92
		p.woodColor = mfghtSRGB(74, 48, 32)
		p.leatherColor = mfghtSRGB(84, 46, 30)
		p.emberColor = mfghtSRGB(255, 168, 36)
		p.emberGlow = 3.8
		p.hotSteelColor = mfghtSRGB(255, 142, 32)
		p.hotSteelGlow = 2.8
	case "portable":
		p.stoneColor = mfghtSRGB(76, 74, 72)
		p.ironColor = mfghtSRGB(52, 54, 58)
		p.ironRough = 0.48
		p.ironMetal = 0.82
		p.brassColor = mfghtSRGB(188, 142, 64)
		p.woodColor = mfghtSRGB(118, 78, 46)
		p.waterColor = mfghtSRGB(32, 66, 78)
	}

	if !lit {
		p.emberColor = mfghtSRGB(42, 38, 38)
		p.emberGlow = 0
		p.hotSteelColor = mfghtSRGB(116, 120, 128)
		p.hotSteelRough = 0.34
		p.hotSteelMetal = 0.88
		p.hotSteelGlow = 0
	}

	return p
}

// -----------------------------------------------------------------------------
// Geometry Buffer & Primitives
// -----------------------------------------------------------------------------

type mfghtVec3 struct {
	x, y, z float64
}

func mfghtSub(a, b mfghtVec3) mfghtVec3 {
	return mfghtVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mfghtAdd(a, b mfghtVec3) mfghtVec3 {
	return mfghtVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mfghtScale(a mfghtVec3, s float64) mfghtVec3 {
	return mfghtVec3{a.x * s, a.y * s, a.z * s}
}

func mfghtCross(a, b mfghtVec3) mfghtVec3 {
	return mfghtVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mfghtDot(a, b mfghtVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mfghtNorm(a mfghtVec3) mfghtVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mfghtVec3{0, 1, 0}
	}
	return mfghtVec3{a.x / l, a.y / l, a.z / l}
}

func mfghtRotEuler(v mfghtVec3, rx, ry, rz float64) mfghtVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mfghtVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mfghtVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mfghtVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mfghtMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfghtMesh) addVert(p, n mfghtVec3, u, v float64) uint32 {
	nn := mfghtNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfghtMesh) addTri(p0, p1, p2 mfghtVec3) {
	e1 := mfghtSub(p1, p0)
	e2 := mfghtSub(p2, p0)
	n := mfghtCross(e1, e2)
	if mfghtDot(n, n) < 1e-18 {
		return
	}
	n = mfghtNorm(n)
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, 1, 0)
	i2 := m.addVert(p2, n, 0.5, 1)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mfghtMesh) addQuad(p0, p1, p2, p3 mfghtVec3) {
	e1 := mfghtSub(p1, p0)
	e2 := mfghtSub(p3, p0)
	n := mfghtCross(e1, e2)
	if mfghtDot(n, n) < 1e-18 {
		e1 = mfghtSub(p2, p0)
		e2 = mfghtSub(p3, p0)
		n = mfghtCross(e1, e2)
		if mfghtDot(n, n) < 1e-18 {
			return
		}
	}
	n = mfghtNorm(n)
	uLen := math.Sqrt(mfghtDot(mfghtSub(p1, p0), mfghtSub(p1, p0)))
	vLen := math.Sqrt(mfghtDot(mfghtSub(p3, p0), mfghtSub(p3, p0)))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, uLen, 0)
	i2 := m.addVert(p2, n, uLen, vLen)
	i3 := m.addVert(p3, n, 0, vLen)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfghtMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(mfghtVec3{cx, cy, cz}, mfghtVec3{sx, sy, sz}, 0, 0, 0)
}

func (m *mfghtMesh) addRotatedBox(center, size mfghtVec3, rx, ry, rz float64) {
	if size.x <= 1e-7 || size.y <= 1e-7 || size.z <= 1e-7 {
		return
	}
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mfghtVec3{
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
		corners[i] = mfghtAdd(center, mfghtRotEuler(corners[i], rx, ry, rz))
	}
	// Outward CCW faces
	m.addQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	m.addQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	m.addQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	m.addQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	m.addQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	m.addQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

// addRectFrustum builds a 4-sided tapered pyramid frustum (chimney hoods, ashlar blocks, pedestals).
func (m *mfghtMesh) addRectFrustum(cx, y0, cz, w0, d0, y1, w1, d1 float64, capBottom, capTop bool) {
	if math.Abs(y1-y0) < 1e-7 {
		return
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5
	b := [4]mfghtVec3{
		{cx - hw0, y0, cz + hd0}, // front-left
		{cx + hw0, y0, cz + hd0}, // front-right
		{cx + hw0, y0, cz - hd0}, // back-right
		{cx - hw0, y0, cz - hd0}, // back-left
	}
	t := [4]mfghtVec3{
		{cx - hw1, y1, cz + hd1},
		{cx + hw1, y1, cz + hd1},
		{cx + hw1, y1, cz - hd1},
		{cx - hw1, y1, cz - hd1},
	}
	m.addQuad(b[0], b[1], t[1], t[0]) // +Z front
	m.addQuad(b[1], b[2], t[2], t[1]) // +X right
	m.addQuad(b[2], b[3], t[3], t[2]) // -Z back
	m.addQuad(b[3], b[0], t[0], t[3]) // -X left
	if capTop {
		m.addQuad(t[0], t[1], t[2], t[3])
	}
	if capBottom {
		m.addQuad(b[3], b[2], b[1], b[0])
	}
}

func (m *mfghtMesh) addFrustum(cx, y0, cz, rx0, rz0, y1, rx1, rz1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 || math.Abs(y1-y0) < 1e-7 {
		return
	}
	dy := y1 - y0
	bRing := make([]mfghtVec3, segs)
	tRing := make([]mfghtVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// CCW from above means angle advances from +X toward -Z (x = cos, z = -sin)
		bRing[i] = mfghtVec3{cx + rx0*ca, y0, cz - rz0*sa}
		tRing[i] = mfghtVec3{cx + rx1*ca, y1, cz - rz1*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Compute smooth outward radial normal including slope
		ang0 := 2.0 * math.Pi * float64(i) / float64(segs)
		ang1 := 2.0 * math.Pi * float64(j) / float64(segs)
		slopeR := ((rx0 + rz0) - (rx1 + rz1)) * 0.5 / dy
		n0 := mfghtNorm(mfghtVec3{math.Cos(ang0), slopeR, -math.Sin(ang0)})
		n1 := mfghtNorm(mfghtVec3{math.Cos(ang1), slopeR, -math.Sin(ang1)})

		i0 := m.addVert(bRing[i], n0, u0, 0)
		i1 := m.addVert(bRing[j], n1, u1, 0)
		i2 := m.addVert(tRing[j], n1, u1, dy)
		i3 := m.addVert(tRing[i], n0, u0, dy)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}
	if capTop && (rx1 > 1e-6 || rz1 > 1e-6) {
		cIdx := m.addVert(mfghtVec3{cx, y1, cz}, mfghtVec3{0, 1, 0}, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ringIdx[i] = m.addVert(tRing[i], mfghtVec3{0, 1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringIdx[i], ringIdx[j])
		}
	}
	if capBottom && (rx0 > 1e-6 || rz0 > 1e-6) {
		cIdx := m.addVert(mfghtVec3{cx, y0, cz}, mfghtVec3{0, -1, 0}, 0.5, 0.5)
		ringIdx := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ringIdx[i] = m.addVert(bRing[i], mfghtVec3{0, -1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringIdx[j], ringIdx[i])
		}
	}
}

func (m *mfghtMesh) addCylinderBetween(a, b mfghtVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := mfghtSub(b, a)
	length := math.Sqrt(mfghtDot(axis, axis))
	if segs < 3 || length < 1e-7 {
		return
	}
	dir := mfghtScale(axis, 1.0/length)
	ref := mfghtVec3{0, 1, 0}
	if math.Abs(mfghtDot(dir, ref)) > 0.92 {
		ref = mfghtVec3{1, 0, 0}
	}
	uAxis := mfghtNorm(mfghtCross(ref, dir))
	vAxis := mfghtNorm(mfghtCross(dir, uAxis))

	ringA := make([]mfghtVec3, segs)
	ringB := make([]mfghtVec3, segs)
	radDirs := make([]mfghtVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		rd := mfghtAdd(mfghtScale(uAxis, math.Cos(ang)), mfghtScale(vAxis, math.Sin(ang)))
		radDirs[i] = rd
		ringA[i] = mfghtAdd(a, mfghtScale(rd, r0))
		ringB[i] = mfghtAdd(b, mfghtScale(rd, r1))
	}
	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		n0 := mfghtNorm(mfghtAdd(radDirs[i], mfghtScale(dir, slope)))
		n1 := mfghtNorm(mfghtAdd(radDirs[j], mfghtScale(dir, slope)))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// uAxis x vAxis = dir, so advancing i->j around +dir goes CCW when looking down -dir.
		// Quad (A[i], A[j], B[j], B[i]) has outward normal along radDir.
		i0 := m.addVert(ringA[i], n0, u0, 0)
		i1 := m.addVert(ringA[j], n1, u1, 0)
		i2 := m.addVert(ringB[j], n1, u1, length)
		i3 := m.addVert(ringB[i], n0, u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}
	if capEnds {
		if r1 > 1e-6 {
			cB := m.addVert(b, dir, 0.5, 0.5)
			rIdx := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				rIdx[i] = m.addVert(ringB[i], dir, 0.5, 0.5)
			}
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				m.indices = append(m.indices, cB, rIdx[i], rIdx[j])
			}
		}
		if r0 > 1e-6 {
			negDir := mfghtScale(dir, -1)
			cA := m.addVert(a, negDir, 0.5, 0.5)
			rIdx := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				rIdx[i] = m.addVert(ringA[i], negDir, 0.5, 0.5)
			}
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				m.indices = append(m.indices, cA, rIdx[j], rIdx[i])
			}
		}
	}
}

// addTorus emits a torus centered at center whose hole axis is axis ('x', 'y', or 'z').
func (m *mfghtMesh) addTorus(center mfghtVec3, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	orient := func(v mfghtVec3) mfghtVec3 {
		switch axis {
		case 'x':
			return mfghtVec3{v.y, v.x, v.z}
		case 'z':
			return mfghtVec3{v.x, v.z, v.y}
		default:
			return v
		}
	}
	for i := 0; i < majorSegs; i++ {
		iNext := (i + 1) % majorSegs
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(iNext) / float64(majorSegs)
		cu0, su0 := math.Cos(u0), math.Sin(u0)
		cu1, su1 := math.Cos(u1), math.Sin(u1)

		for j := 0; j < minorSegs; j++ {
			jNext := (j + 1) % minorSegs
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(jNext) / float64(minorSegs)

			pt := func(cu, su, v float64) (mfghtVec3, mfghtVec3) {
				cv, sv := math.Cos(v), math.Sin(v)
				r := majorR + minorR*cv
				p := mfghtVec3{r * cu, minorR * sv, -r * su}
				n := mfghtVec3{cv * cu, sv, -cv * su}
				if axis == 'x' || axis == 'z' {
					p = orient(p)
					n = orient(n)
				}
				return mfghtAdd(center, p), mfghtNorm(n)
			}

			p00, n00 := pt(cu0, su0, v0)
			p10, n10 := pt(cu1, su1, v0)
			p11, n11 := pt(cu1, su1, v1)
			p01, n01 := pt(cu0, su0, v1)

			// Orient flip swaps handedness when axis is x or z
			if axis == 'x' || axis == 'z' {
				k0 := m.addVert(p00, n00, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
				k1 := m.addVert(p01, n01, float64(i)/float64(majorSegs), float64(j+1)/float64(minorSegs))
				k2 := m.addVert(p11, n11, float64(i+1)/float64(majorSegs), float64(j+1)/float64(minorSegs))
				k3 := m.addVert(p10, n10, float64(i+1)/float64(majorSegs), float64(j)/float64(minorSegs))
				m.indices = append(m.indices, k0, k1, k2, k0, k2, k3)
			} else {
				k0 := m.addVert(p00, n00, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
				k1 := m.addVert(p10, n10, float64(i+1)/float64(majorSegs), float64(j)/float64(minorSegs))
				k2 := m.addVert(p11, n11, float64(i+1)/float64(majorSegs), float64(j+1)/float64(minorSegs))
				k3 := m.addVert(p01, n01, float64(i)/float64(majorSegs), float64(j+1)/float64(minorSegs))
				m.indices = append(m.indices, k0, k1, k2, k0, k2, k3)
			}
		}
	}
}

// addPolyPrism extrudes a 2D CCW polygon (in XZ plane, looking from +Y) from y0 to y1,
// optionally rotated by Euler angles around (cx, (y0+y1)/2, cz).
func (m *mfghtMesh) addPolyPrism(cx, cy, cz float64, pts [][2]float64, thickness, rx, ry, rz float64) {
	n := len(pts)
	if n < 3 || thickness <= 1e-7 {
		return
	}
	hy := thickness * 0.5
	center := mfghtVec3{cx, cy, cz}
	bot := make([]mfghtVec3, n)
	top := make([]mfghtVec3, n)
	for i, p := range pts {
		bot[i] = mfghtAdd(center, mfghtRotEuler(mfghtVec3{p[0], -hy, p[1]}, rx, ry, rz))
		top[i] = mfghtAdd(center, mfghtRotEuler(mfghtVec3{p[0], +hy, p[1]}, rx, ry, rz))
	}
	// Side walls
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// pts are CCW in XZ from +Y (i.e. x = cos, z = -sin), so outward side quad is (bot[i], bot[j], top[j], top[i])
		m.addQuad(bot[i], top[i], top[j], bot[j])
	}
	// Top and bottom fans around centroid
	var avgX, avgZ float64
	for _, p := range pts {
		avgX += p[0]
		avgZ += p[1]
	}
	avgX /= float64(n)
	avgZ /= float64(n)
	topC := mfghtAdd(center, mfghtRotEuler(mfghtVec3{avgX, +hy, avgZ}, rx, ry, rz))
	botC := mfghtAdd(center, mfghtRotEuler(mfghtVec3{avgX, -hy, avgZ}, rx, ry, rz))
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(topC, top[j], top[i])
		m.addTri(botC, bot[j], bot[i])
	}
}

// addCoalChunk emits an irregular faceted lump for charcoal or glowing embers.
func (m *mfghtMesh) addCoalChunk(cx, cy, cz, rx, ry, rz float64, rng *mfghtRNG) {
	jitter := func(v float64) float64 {
		return v * rng.rangeFloat(0.75, 1.25)
	}
	top := mfghtVec3{cx + rng.rangeFloat(-0.15, 0.15)*rx, cy + jitter(ry), cz + rng.rangeFloat(-0.15, 0.15)*rz}
	bot := mfghtVec3{cx + rng.rangeFloat(-0.15, 0.15)*rx, cy - jitter(ry*0.7), cz + rng.rangeFloat(-0.15, 0.15)*rz}
	const ringN = 6
	ring := make([]mfghtVec3, ringN)
	for i := 0; i < ringN; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(ringN) + rng.rangeFloat(-0.18, 0.18)
		rr := rng.rangeFloat(0.8, 1.2)
		ring[i] = mfghtVec3{
			cx + rx*rr*math.Cos(ang),
			cy + rng.rangeFloat(-0.22, 0.22)*ry,
			cz - rz*rr*math.Sin(ang),
		}
	}
	for i := 0; i < ringN; i++ {
		j := (i + 1) % ringN
		m.addTri(ring[i], ring[j], top)
		m.addTri(ring[j], ring[i], bot)
	}
}

// -----------------------------------------------------------------------------
// Multi-material Collector
// -----------------------------------------------------------------------------

type mfghtCollector struct {
	stone    mfghtMesh
	brick    mfghtMesh
	iron     mfghtMesh
	brass    mfghtMesh
	wood     mfghtMesh
	leather  mfghtMesh
	water    mfghtMesh
	charcoal mfghtMesh
	ember    mfghtMesh
	hotSteel mfghtMesh
}

func (c *mfghtCollector) allMeshes() []*mfghtMesh {
	return []*mfghtMesh{
		&c.stone,
		&c.brick,
		&c.iron,
		&c.brass,
		&c.wood,
		&c.leather,
		&c.water,
		&c.charcoal,
		&c.ember,
		&c.hotSteel,
	}
}

// -----------------------------------------------------------------------------
// Shared Forge Sub-Assemblies
// -----------------------------------------------------------------------------

// mfghtAddFirebed populates the recessed coal trough with charcoal lumps,
// glowing embers, and a forged blade blank / billet resting in the heat.
func mfghtAddFirebed(c *mfghtCollector, cx, yBase, cz, bw, bd float64, lit bool, rng *mfghtRNG) {
	// Ash & dark charcoal base mound
	c.charcoal.addFrustum(cx, yBase, cz, bw*0.48, bd*0.46, yBase+0.055, bw*0.34, bd*0.32, 10, false, true)

	// Outer ring of dark charred charcoal chunks
	outerCount := 18
	for i := 0; i < outerCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(outerCount) + rng.rangeFloat(-0.15, 0.15)
		dist := rng.rangeFloat(0.28, 0.44)
		px := cx + math.Cos(ang)*bw*dist
		pz := cz + math.Sin(ang)*bd*dist
		py := yBase + rng.rangeFloat(0.03, 0.07)
		s := rng.rangeFloat(0.035, 0.065)
		c.charcoal.addCoalChunk(px, py, pz, s, s*0.75, s*0.9, rng)
	}

	// Inner glowing ember core chunks
	emberCount := 22
	for i := 0; i < emberCount; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		dist := math.Sqrt(rng.float64()) * 0.30
		px := cx + math.Cos(ang)*bw*dist
		pz := cz + math.Sin(ang)*bd*dist
		py := yBase + 0.05 + (0.30-dist)*0.18 + rng.rangeFloat(0, 0.03)
		s := rng.rangeFloat(0.03, 0.058)
		c.ember.addCoalChunk(px, py, pz, s, s*0.8, s*0.85, rng)
	}

	// Glowing steel blade blank / ingot sticking out of the coals toward the front-right
	bladeLen := math.Min(bw*0.65, 0.56)
	bladeCenter := mfghtVec3{cx + bw*0.06, yBase + 0.11, cz + bd*0.14}
	// Heated blade body inside the fire
	c.hotSteel.addRotatedBox(bladeCenter, mfghtVec3{0.055, 0.016, bladeLen * 0.65}, -0.18, 0.32, 0.05)
	// Tapered tip in the hottest core
	tipCenter := mfghtVec3{cx - bw*0.02, yBase + 0.08, cz - bd*0.05}
	c.hotSteel.addRotatedBox(tipCenter, mfghtVec3{0.042, 0.014, bladeLen * 0.32}, -0.14, 0.32, 0.05)
	// Cooler iron tang/bar extending toward the smith
	tangStart := mfghtVec3{cx + bw*0.13, yBase + 0.14, cz + bd*0.30}
	tangEnd := mfghtVec3{cx + bw*0.26, yBase + 0.20, cz + bd*0.58}
	c.iron.addCylinderBetween(tangStart, tangEnd, 0.012, 0.010, 8, true)

	// Extra ember cap mound when lit for strong focal glow
	if lit {
		c.ember.addFrustum(cx, yBase+0.04, cz, bw*0.26, bd*0.24, yBase+0.095, bw*0.14, bd*0.12, 8, false, true)
	}
}

// mfghtAddQuenchBarrel builds a tapered iron-hooped oak water quench barrel beside the forge.
func mfghtAddQuenchBarrel(c *mfghtCollector, cx, cz, radius, height float64) {
	segs := 14
	rMid := radius * 1.08
	rEnd := radius * 0.94
	yMid := height * 0.50

	// Lower and upper tapered oak staves
	c.wood.addFrustum(cx, 0, cz, rEnd, rEnd, yMid, rMid, rMid, segs, true, false)
	c.wood.addFrustum(cx, yMid, cz, rMid, rMid, height, rEnd, rEnd, segs, false, false)

	// Recessed inner barrel rim & top stave lip
	innerR := rEnd * 0.86
	c.wood.addFrustum(cx, height-0.08, cz, innerR, innerR, height, innerR, innerR, segs, false, false)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + (rEnd+innerR)*0.5*ca
		pz := cz - (rEnd+innerR)*0.5*sa
		c.wood.addRotatedBox(mfghtVec3{px, height - 0.012, pz}, mfghtVec3{rEnd - innerR + 0.01, 0.024, 2.0 * math.Pi * rEnd / float64(segs) * 1.05}, 0, ang, 0)
	}

	// Three riveted iron barrel hoops
	hoopHeights := []float64{height * 0.16, height * 0.50, height * 0.84}
	hoopRadii := []float64{rEnd + (rMid-rEnd)*0.36, rMid + 0.008, rEnd + (rMid-rEnd)*0.36}
	for k := range hoopHeights {
		hr := hoopRadii[k]
		hy := hoopHeights[k]
		c.iron.addFrustum(cx, hy-0.022, cz, hr+0.008, hr+0.008, hy+0.022, hr+0.008, hr+0.008, segs, true, true)
		// Rivet studs on hoops
		for r := 0; r < 6; r++ {
			ang := 2.0 * math.Pi * float64(r) / 6.0
			rx := cx + (hr+0.013)*math.Cos(ang)
			rz := cz - (hr+0.013)*math.Sin(ang)
			c.iron.addBox(rx, hy, rz, 0.014, 0.014, 0.014)
		}
	}

	// Glossy quench water surface disc inside the barrel
	waterY := height - 0.075
	c.water.addFrustum(cx, waterY-0.02, cz, innerR*0.99, innerR*0.99, waterY, innerR*0.99, innerR*0.99, segs, false, true)
}

// mfghtAddToolRack mounts an iron tool rack with blacksmith tongs, hammer, and poker.
func mfghtAddToolRack(c *mfghtCollector, x, y, z, rackWidth float64, facingZ float64) {
	// Horizontal iron bar & wall standoffs
	c.iron.addBox(x, y, z+facingZ*0.04, rackWidth, 0.032, 0.018)
	c.iron.addBox(x-rackWidth*0.42, y, z+facingZ*0.02, 0.024, 0.032, 0.045)
	c.iron.addBox(x+rackWidth*0.42, y, z+facingZ*0.02, 0.024, 0.032, 0.045)
	// Brass mounting bolts
	c.brass.addBox(x-rackWidth*0.42, y, z+facingZ*0.052, 0.016, 0.016, 0.012)
	c.brass.addBox(x+rackWidth*0.42, y, z+facingZ*0.052, 0.016, 0.016, 0.012)

	// Tool 1: Forged blacksmith tongs (left)
	tx := x - rackWidth*0.28
	tz := z + facingZ*0.062
	c.iron.addCylinderBetween(mfghtVec3{tx - 0.012, y - 0.02, tz}, mfghtVec3{tx - 0.032, y - 0.44, tz}, 0.008, 0.009, 6, true)
	c.iron.addCylinderBetween(mfghtVec3{tx + 0.012, y - 0.02, tz}, mfghtVec3{tx + 0.032, y - 0.44, tz}, 0.008, 0.009, 6, true)
	// Pivot rivet & jaws
	c.brass.addBox(tx, y-0.01, tz, 0.018, 0.018, 0.024)
	c.iron.addBox(tx-0.014, y+0.055, tz, 0.016, 0.09, 0.018)
	c.iron.addBox(tx+0.014, y+0.055, tz, 0.016, 0.09, 0.018)

	// Tool 2: Cross-peen blacksmith hammer (center)
	hx := x
	c.wood.addCylinderBetween(mfghtVec3{hx, y + 0.02, tz}, mfghtVec3{hx, y - 0.36, tz}, 0.016, 0.019, 8, true)
	c.iron.addBox(hx, y+0.045, tz, 0.13, 0.046, 0.044)
	c.iron.addRotatedBox(mfghtVec3{hx - 0.075, y + 0.045, tz}, mfghtVec3{0.04, 0.042, 0.034}, 0, 0, 0.15)

	// Tool 3: Coal rake / poker (right)
	px := x + rackWidth*0.28
	c.iron.addCylinderBetween(mfghtVec3{px, y + 0.06, tz}, mfghtVec3{px, y - 0.46, tz}, 0.008, 0.008, 6, true)
	c.iron.addTorus(mfghtVec3{px, y + 0.08, tz}, 0.022, 0.007, 10, 6, 'z')
	c.iron.addBox(px, y-0.46, tz+facingZ*0.03, 0.075, 0.018, 0.065)
}

// mfghtAddDoubleBellows builds a classic medieval double-chamber leather & oak bellows
// mounted on a timber A-frame trestle with brass tuyere nozzle and rocking lever pole.
func mfghtAddDoubleBellows(c *mfghtCollector, hearthEdgeX, hearthY, hearthZ, scale float64) {
	// Bellows sits on the -X side of the hearth, pointing +X into the tuyere port
	bLen := 0.92 * scale
	bWid := 0.56 * scale
	nozzleX := hearthEdgeX + 0.06*scale
	tailX := hearthEdgeX - 0.22*scale - bLen
	midX := (hearthEdgeX - 0.22*scale + tailX) * 0.5
	bY := hearthY + 0.04*scale

	// Teardrop/diamond board polygon in local XZ (tip at +X, wide rounded tail at -X)
	paddlePts := [][2]float64{
		{+bLen * 0.50, -bWid * 0.10},
		{+bLen * 0.50, +bWid * 0.10},
		{+bLen * 0.05, +bWid * 0.46},
		{-bLen * 0.34, +bWid * 0.44},
		{-bLen * 0.50, +bWid * 0.22},
		{-bLen * 0.50, -bWid * 0.22},
		{-bLen * 0.34, -bWid * 0.44},
		{+bLen * 0.05, -bWid * 0.46},
	}
	// Scale inward for leather accordion pleats
	scalePts := func(f float64) [][2]float64 {
		out := make([][2]float64, len(paddlePts))
		for i, p := range paddlePts {
			out[i] = [2]float64{p[0] * f, p[1] * f}
		}
		return out
	}

	// Center fixed oak board
	c.wood.addPolyPrism(midX, bY, hearthZ, paddlePts, 0.036*scale, 0, 0, 0)
	// Top hinged oak board (angled up slightly toward tail)
	c.wood.addPolyPrism(midX, bY+0.19*scale, hearthZ, paddlePts, 0.034*scale, 0, 0, -0.14)
	// Bottom hinged oak board (angled down slightly toward tail)
	c.wood.addPolyPrism(midX, bY-0.18*scale, hearthZ, paddlePts, 0.034*scale, 0, 0, +0.13)

	// Accordion-pleated leather chambers (upper and lower)
	for i := 0; i < 3; i++ {
		t := (float64(i) + 0.5) / 3.0
		// Upper chamber pleats
		uy := bY + (0.04+t*0.14)*scale
		pf := 0.90
		if i%2 == 1 {
			pf = 0.80
		}
		c.leather.addPolyPrism(midX, uy, hearthZ, scalePts(pf), 0.044*scale, 0, 0, -0.14*t)
		// Lower chamber pleats
		ly := bY - (0.04+t*0.13)*scale
		c.leather.addPolyPrism(midX, ly, hearthZ, scalePts(pf), 0.044*scale, 0, 0, +0.13*t)
	}

	// Iron hinge strap & counterweight stone/iron weight on top board
	c.iron.addBox(midX-bLen*0.32, bY+0.25*scale, hearthZ, 0.16*scale, 0.055*scale, 0.16*scale)
	c.iron.addBox(midX+bLen*0.44, bY+0.02*scale, hearthZ, 0.07*scale, 0.10*scale, bWid*0.24)

	// Brass conical tuyere nozzle & blast pipe feeding into hearth masonry
	pipeStart := mfghtVec3{midX + bLen*0.48, bY, hearthZ}
	pipeEnd := mfghtVec3{nozzleX, bY - 0.02*scale, hearthZ}
	c.brass.addCylinderBetween(pipeStart, pipeEnd, 0.068*scale, 0.042*scale, 12, true)
	c.brass.addTorus(mfghtVec3{midX + bLen*0.52, bY, hearthZ}, 0.070*scale, 0.012*scale, 12, 6, 'x')

	// Timber A-frame trestle supporting the bellows from y = 0
	postX := midX - bLen*0.10
	postSpreadZ := bWid*0.58 + 0.06*scale
	postTopY := bY + 0.58*scale
	for _, signZ := range []float64{-1, 1} {
		foot := mfghtVec3{postX, 0, hearthZ + signZ*postSpreadZ}
		top := mfghtVec3{postX, postTopY, hearthZ + signZ*(bWid*0.48)}
		c.wood.addCylinderBetween(foot, top, 0.045*scale, 0.040*scale, 8, true)
		// Angled rear brace
		rearFoot := mfghtVec3{postX - 0.28*scale, 0, hearthZ + signZ*postSpreadZ}
		midBrace := mfghtVec3{postX, bY, hearthZ + signZ*(bWid*0.50)}
		c.wood.addCylinderBetween(rearFoot, midBrace, 0.036*scale, 0.034*scale, 8, true)
		// Iron foot bracket
		c.iron.addBox(foot.x, 0.025*scale, foot.z, 0.11*scale, 0.05*scale, 0.11*scale)
	}
	// Crossbeams on trestle
	c.wood.addBox(postX, bY, hearthZ, 0.08*scale, 0.08*scale, postSpreadZ*2.05)
	c.wood.addBox(postX, 0.24*scale, hearthZ, 0.06*scale, 0.06*scale, postSpreadZ*1.95)
	// Overhead pivot bar
	c.iron.addCylinderBetween(
		mfghtVec3{postX, postTopY - 0.04*scale, hearthZ - bWid*0.52},
		mfghtVec3{postX, postTopY - 0.04*scale, hearthZ + bWid*0.52},
		0.018*scale, 0.018*scale, 8, true,
	)

	// Overhead rocking lever pole & pull handle
	leverBack := mfghtVec3{tailX - 0.04*scale, postTopY + 0.08*scale, hearthZ}
	leverFront := mfghtVec3{hearthEdgeX + 0.14*scale, postTopY - 0.16*scale, hearthZ + bWid*0.42}
	c.wood.addCylinderBetween(leverBack, leverFront, 0.024*scale, 0.020*scale, 8, true)
	// Linkage rod from lever back down to bottom bellows board
	c.iron.addCylinderBetween(leverBack, mfghtVec3{tailX + 0.06*scale, bY - 0.22*scale, hearthZ}, 0.010*scale, 0.010*scale, 6, true)
	// Hanging pull chain & wooden handle near the front of the forge
	handleTop := leverFront
	handleBot := mfghtVec3{leverFront.x, hearthY + 0.12*scale, leverFront.z}
	c.iron.addCylinderBetween(handleTop, handleBot, 0.008*scale, 0.008*scale, 6, true)
	c.wood.addCylinderBetween(handleBot, mfghtVec3{handleBot.x, handleBot.y - 0.16*scale, handleBot.z}, 0.022*scale, 0.022*scale, 8, true)
}

// -----------------------------------------------------------------------------
// Style 1: Medieval Stone-Arched Blacksmith Hearth
// -----------------------------------------------------------------------------

func mfghtBuildMedieval(c *mfghtCollector, opts mfghtOptions, rng *mfghtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	hearthY := math.Min(math.Max(h*0.33, 0.78), 1.15)
	hoodBotY := hearthY + math.Min(math.Max(h*0.24, 0.56), 0.92)
	hoodTopY := hoodBotY + (h-hoodBotY)*0.48
	flueTopY := h

	// 1. Stepped fieldstone base plinth resting on y = 0
	c.stone.addBox(0, 0.06, 0, w+0.12, 0.12, d+0.12)

	// 2. Ash-pit arched cavity walls: left pier, right pier, rear wall, arch lintel
	pierW := w * 0.28
	archClearW := w - pierW*2
	archH := hearthY * 0.62
	c.stone.addBox(-w*0.5+pierW*0.5, hearthY*0.5, 0, pierW, hearthY, d)
	c.stone.addBox(+w*0.5-pierW*0.5, hearthY*0.5, 0, pierW, hearthY, d)
	c.stone.addBox(0, hearthY*0.5, -d*0.26, archClearW+0.04, hearthY, d*0.48)
	// Above-arch masonry spandrel
	c.stone.addBox(0, archH+(hearthY-archH)*0.5, d*0.24, archClearW+0.06, hearthY-archH, d*0.52)

	// Voussoir arch stones across the front of the ash pit
	archSegs := 7
	archR := archClearW * 0.5
	archCenterY := archH - archR*0.35
	if archCenterY < 0.22 {
		archCenterY = 0.22
	}
	for i := 0; i < archSegs; i++ {
		t := float64(i) / float64(archSegs-1)
		ang := math.Pi * (0.12 + 0.76*t)
		vx := math.Cos(ang) * (archR + 0.05)
		vy := archCenterY + math.Sin(ang)*(archR*0.62)
		if vy > hearthY-0.08 {
			vy = hearthY - 0.08
		}
		c.stone.addRotatedBox(mfghtVec3{vx, vy, d*0.5 + 0.015}, mfghtVec3{0.14, 0.11, 0.14}, 0, 0, ang-math.Pi*0.5)
	}

	// Ash pile and iron ash-pit grate inside the front cavity
	c.charcoal.addFrustum(0, 0.10, d*0.12, archClearW*0.36, d*0.22, 0.19, archClearW*0.20, d*0.12, 8, false, true)
	c.iron.addBox(0, 0.12, d*0.36, archClearW*0.92, 0.025, 0.04)

	// 3. Irregular fieldstone quoins and masonry blocks along front/sides for silhouette richness
	courses := 5
	courseH := (hearthY - 0.12) / float64(courses)
	for row := 0; row < courses; row++ {
		ry := 0.12 + (float64(row)+0.5)*courseH
		// Corner quoins
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				qw := 0.18 + rng.rangeFloat(-0.02, 0.04)
				qd := 0.18 + rng.rangeFloat(-0.02, 0.04)
				if row%2 == 1 {
					qw, qd = qd*0.85, qw*1.12
				}
				c.stone.addBox(sx*(w*0.5-qw*0.42), ry, sz*(d*0.5-qd*0.42), qw, courseH*0.90, qd)
			}
		}
		// Side wall stones
		sideBlocks := 3
		for b := 0; b < sideBlocks; b++ {
			tz := -d*0.30 + float64(b)*(d*0.60/float64(sideBlocks-1))
			for _, sx := range []float64{-1, 1} {
				out := rng.rangeFloat(0.01, 0.035)
				c.stone.addBox(sx*(w*0.5+out*0.5), ry, tz+rng.rangeFloat(-0.02, 0.02), 0.06+out, courseH*0.86, d*0.24)
			}
		}
	}

	// 4. Heavy overhanging stone hearth tabletop with recessed firebrick firepot
	slabT := 0.10
	potW := w * 0.56
	potD := d * 0.56
	potZ := d * 0.05
	// Four surround stone border slabs forming the recessed pit
	sideW := (w + 0.10 - potW) * 0.5
	c.stone.addBox(-potW*0.5-sideW*0.5, hearthY+slabT*0.5, 0, sideW, slabT, d+0.10)
	c.stone.addBox(+potW*0.5+sideW*0.5, hearthY+slabT*0.5, 0, sideW, slabT, d+0.10)
	frontBorderD := (d*0.5 + 0.05) - (potZ + potD*0.5)
	if frontBorderD < 0.10 {
		frontBorderD = 0.10
	}
	backBorderD := (d*0.5 + 0.05) + (potZ - potD*0.5)
	if backBorderD < 0.10 {
		backBorderD = 0.10
	}
	c.stone.addBox(0, hearthY+slabT*0.5, potZ+potD*0.5+frontBorderD*0.5, potW+0.02, slabT, frontBorderD)
	c.stone.addBox(0, hearthY+slabT*0.5, potZ-potD*0.5-backBorderD*0.5, potW+0.02, slabT, backBorderD)

	// Firebrick lining inside the firepot
	c.brick.addBox(0, hearthY-0.02, potZ, potW, 0.06, potD)
	c.brick.addBox(-potW*0.5+0.04, hearthY+0.04, potZ, 0.08, 0.10, potD)
	c.brick.addBox(+potW*0.5-0.04, hearthY+0.04, potZ, 0.08, 0.10, potD)
	c.brick.addBox(0, hearthY+0.04, potZ-potD*0.5+0.04, potW, 0.10, 0.08)
	c.brick.addBox(0, hearthY+0.04, potZ+potD*0.5-0.04, potW, 0.10, 0.08)

	// Iron tuyere nozzle grate protruding from left side of firepot
	c.iron.addCylinderBetween(
		mfghtVec3{-potW*0.5 - 0.04, hearthY + 0.05, potZ},
		mfghtVec3{-potW*0.5 + 0.10, hearthY + 0.04, potZ},
		0.048, 0.036, 10, true,
	)

	// 5. Rear stone fireback wall & twin stone jamb piers supporting the hood
	backWallT := d * 0.24
	jambW := w * 0.16
	jambH := hoodBotY - (hearthY + slabT)
	if jambH > 0.05 {
		c.stone.addBox(0, hearthY+slabT+jambH*0.5, -d*0.5+backWallT*0.5, w+0.04, jambH, backWallT)
		// Firebrick inner heat-shield courses on rear fireback
		c.brick.addBox(0, hearthY+slabT+jambH*0.42, -d*0.5+backWallT+0.025, w*0.64, jambH*0.80, 0.05)
		// Twin side jambs
		c.stone.addBox(-w*0.5+jambW*0.5, hearthY+slabT+jambH*0.5, -d*0.04, jambW, jambH, d*0.72)
		c.stone.addBox(+w*0.5-jambW*0.5, hearthY+slabT+jambH*0.5, -d*0.04, jambW, jambH, d*0.72)
		// Stone corbel caps at top of jambs
		c.stone.addBox(-w*0.5+jambW*0.5, hoodBotY-0.03, -d*0.02, jambW+0.06, 0.07, d*0.80)
		c.stone.addBox(+w*0.5-jambW*0.5, hoodBotY-0.03, -d*0.02, jambW+0.06, 0.07, d*0.80)
	}

	// 6. Tapered riveted black-iron chimney hood & flue
	flueW := math.Max(w*0.26, 0.34)
	flueD := math.Max(d*0.30, 0.32)
	// Front valance iron skirt & corner iron angle straps
	c.iron.addBox(0, hoodBotY+0.045, d*0.5+0.02, w+0.08, 0.09, 0.035)
	c.iron.addRectFrustum(0, hoodBotY+0.06, 0, w+0.06, d+0.04, hoodTopY, flueW, flueD, true, true)
	// Rivet row along the front valance skirt
	rivets := 9
	for i := 0; i < rivets; i++ {
		rx := -w*0.46 + float64(i)*(w*0.92/float64(rivets-1))
		c.brass.addBox(rx, hoodBotY+0.045, d*0.5+0.042, 0.018, 0.018, 0.014)
	}
	// Corner diagonal iron reinforcement straps on hood
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			a := mfghtVec3{sx * (w*0.5 + 0.03), hoodBotY + 0.06, sz * (d*0.5 + 0.02)}
			b := mfghtVec3{sx * (flueW*0.5 + 0.01), hoodTopY, sz * (flueD*0.5 + 0.01)}
			c.iron.addCylinderBetween(a, b, 0.022, 0.018, 6, true)
		}
	}

	// Chimney flue shaft rising to height with stone/iron crown & rain cap
	flueH := flueTopY - hoodTopY
	if flueH > 0.08 {
		c.iron.addBox(0, hoodTopY+flueH*0.5, 0, flueW, flueH, flueD)
		// Iron collar bands around flue
		c.iron.addBox(0, hoodTopY+0.04, 0, flueW+0.06, 0.06, flueD+0.06)
		c.iron.addBox(0, flueTopY-0.06, 0, flueW+0.08, 0.07, flueD+0.08)
		// Chimney rain cap on 4 corner struts
		capY := flueTopY + 0.09
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				c.iron.addBox(sx*(flueW*0.44), flueTopY+0.04, sz*(flueD*0.44), 0.024, 0.10, 0.024)
			}
		}
		c.iron.addRectFrustum(0, capY, 0, flueW+0.14, flueD+0.14, capY+0.07, flueW*0.35, flueD*0.35, true, true)
	}

	// 7. Glowing charcoal firebed & heated steel blade blank
	mfghtAddFirebed(c, 0, hearthY+0.01, potZ, potW*0.86, potD*0.86, opts.Lit, rng)

	// 8. Iron tool rack with tongs, hammer, poker mounted on right hearth flank
	mfghtAddToolRack(c, w*0.5+0.02, hearthY-0.12, d*0.10, math.Min(d*0.62, 0.64), 0)
	// Also mount a front-left iron rack under the hearth lip
	mfghtAddToolRack(c, -w*0.32, hearthY-0.14, d*0.5+0.01, math.Min(w*0.36, 0.56), 1)

	// 9. Wooden iron-hooped water quench barrel on the +X side of the hearth
	barrelR := math.Min(math.Max(d*0.24, 0.22), 0.34)
	barrelH := math.Min(math.Max(hearthY*0.78, 0.62), 0.84)
	mfghtAddQuenchBarrel(c, w*0.5+barrelR+0.18, d*0.12, barrelR, barrelH)

	// 10. Optional side-mounted double-chamber leather bellows on the -X side
	if opts.Bellows {
		bScale := math.Min(math.Max(w/1.8, 0.65), 1.45)
		mfghtAddDoubleBellows(c, -w*0.5, hearthY+0.04, potZ, bScale)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Dwarven Carved Basalt & Runic-Bronze Vaulted Smelter Forge
// -----------------------------------------------------------------------------

func mfghtBuildDwarven(c *mfghtCollector, opts mfghtOptions, rng *mfghtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	hearthY := math.Min(math.Max(h*0.34, 0.82), 1.24)
	hoodBotY := hearthY + math.Min(math.Max(h*0.24, 0.60), 0.96)
	hoodTopY := hoodBotY + (h-hoodBotY)*0.46
	flueTopY := h

	// 1. Massive stepped octagonal/chamfered basalt plinth
	c.stone.addRectFrustum(0, 0, 0, w+0.24, d+0.24, 0.14, w+0.12, d+0.12, true, true)
	c.brass.addBox(0, 0.15, 0, w+0.14, 0.032, d+0.14)

	// 2. Angular basalt hearth body with recessed ash vault & carved corner buttresses
	c.stone.addBox(0, 0.16+(hearthY-0.16)*0.5, -d*0.14, w, hearthY-0.16, d*0.72)
	// Front flanking basalt piers
	pierW := w * 0.27
	c.stone.addBox(-w*0.5+pierW*0.5, 0.16+(hearthY-0.16)*0.5, d*0.30, pierW, hearthY-0.16, d*0.40)
	c.stone.addBox(+w*0.5-pierW*0.5, 0.16+(hearthY-0.16)*0.5, d*0.30, pierW, hearthY-0.16, d*0.40)
	// Corbeled angular lintel over ash vault
	c.stone.addRectFrustum(0, hearthY-0.22, d*0.30, w-pierW*1.6, d*0.42, hearthY, w-pierW*1.2, d*0.44, true, true)

	// Four battered corner monolith buttresses with runic bronze chevron trim
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (w*0.5 + 0.04)
			bz := sz * (d*0.5 + 0.04)
			c.stone.addRectFrustum(bx, 0.14, bz, 0.24, 0.24, hearthY+0.08, 0.18, 0.18, true, true)
			// Bronze collar bands
			c.brass.addBox(bx, hearthY*0.48, bz, 0.23, 0.04, 0.23)
			c.brass.addBox(bx, hearthY+0.04, bz, 0.21, 0.05, 0.21)
		}
	}

	// Bronze runic relief plaques on front piers
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pierW*0.5)
		c.brass.addBox(px, hearthY*0.56, d*0.5+0.015, pierW*0.56, 0.035, 0.03)
		c.brass.addRotatedBox(mfghtVec3{px, hearthY * 0.56, d*0.5 + 0.022}, mfghtVec3{0.09, 0.09, 0.025}, 0, 0, math.Pi*0.25)
	}

	// 3. Heavy beveled hearth deck with firebrick smelter pit & bronze lip
	slabT := 0.12
	potW := w * 0.58
	potD := d * 0.56
	potZ := d * 0.04
	sideW := (w + 0.12 - potW) * 0.5
	c.stone.addBox(-potW*0.5-sideW*0.5, hearthY+slabT*0.5, 0, sideW, slabT, d+0.12)
	c.stone.addBox(+potW*0.5+sideW*0.5, hearthY+slabT*0.5, 0, sideW, slabT, d+0.12)
	c.stone.addBox(0, hearthY+slabT*0.5, d*0.5+0.02, potW+0.04, slabT, d*0.22)
	c.stone.addBox(0, hearthY+slabT*0.5, -d*0.5-0.02, potW+0.04, slabT, d*0.24)
	c.brass.addBox(0, hearthY+slabT+0.015, d*0.5+0.08, w+0.16, 0.035, 0.045)

	// Refractory firebrick lining
	c.brick.addBox(0, hearthY-0.01, potZ, potW, 0.07, potD)
	c.brick.addBox(-potW*0.5+0.045, hearthY+0.05, potZ, 0.09, 0.11, potD)
	c.brick.addBox(+potW*0.5-0.045, hearthY+0.05, potZ, 0.09, 0.11, potD)
	c.brick.addBox(0, hearthY+0.05, potZ-potD*0.5+0.045, potW, 0.11, 0.09)

	// 4. Twin carved basalt monolith pillars & rear fireback vault
	jambH := hoodBotY - (hearthY + slabT)
	if jambH > 0.05 {
		c.stone.addBox(0, hearthY+slabT+jambH*0.5, -d*0.36, w+0.06, jambH, d*0.30)
		c.brick.addBox(0, hearthY+slabT+jambH*0.44, -d*0.20, w*0.68, jambH*0.82, 0.06)
		for _, sx := range []float64{-1, 1} {
			px := sx * (w*0.5 - 0.13)
			c.stone.addRectFrustum(px, hearthY+slabT, 0.02, 0.26, d*0.64, hoodBotY, 0.22, d*0.56, true, true)
			c.brass.addBox(px, hearthY+slabT+jambH*0.5, d*0.31, 0.12, jambH*0.75, 0.03)
		}
	}

	// 5. Vaulted trapezoidal basalt & iron smelter hood with bronze runes
	c.iron.addRectFrustum(0, hoodBotY, 0, w+0.14, d+0.10, hoodTopY, w*0.66, d*0.48, true, true)
	// Bronze brow beam & geometric crest
	c.brass.addBox(0, hoodBotY+0.05, d*0.5+0.055, w+0.18, 0.09, 0.055)
	c.brass.addRotatedBox(mfghtVec3{0, hoodBotY + (hoodTopY-hoodBotY)*0.48, d*0.44 + 0.02}, mfghtVec3{0.20, 0.20, 0.04}, -0.22, 0, math.Pi*0.25)

	// 6. Twin flared octagonal exhaust flues rising to height
	flueH := flueTopY - hoodTopY
	flueR := math.Min(math.Max(w*0.12, 0.14), 0.28)
	flueOffsetX := w * 0.21
	if flueH > 0.08 {
		for _, sx := range []float64{-1, 1} {
			fx := sx * flueOffsetX
			c.iron.addFrustum(fx, hoodTopY, 0, flueR*1.12, flueR*1.12, flueTopY-0.14, flueR*0.88, flueR*0.88, 8, true, true)
			// Flared crown bell
			c.iron.addFrustum(fx, flueTopY-0.14, 0, flueR*0.88, flueR*0.88, flueTopY, flueR*1.18, flueR*1.18, 8, false, true)
			// Bronze collar bands
			c.brass.addFrustum(fx, hoodTopY+0.03, 0, flueR*1.18, flueR*1.18, hoodTopY+0.09, flueR*1.16, flueR*1.16, 8, true, true)
			c.brass.addFrustum(fx, flueTopY-0.16, 0, flueR*0.96, flueR*0.96, flueTopY-0.10, flueR*0.96, flueR*0.96, 8, true, true)
		}
		// Iron tie bridge linking twin flues
		c.iron.addBox(0, hoodTopY+flueH*0.55, 0, flueOffsetX*2.0, 0.07, flueR*0.9)
	}

	// 7. Heavy hanging iron chains suspended from hood front lugs
	for _, sx := range []float64{-1, 1} {
		cx := sx * (w * 0.42)
		cz := d*0.5 + 0.07
		linkCount := 7
		chainTop := hoodBotY - 0.02
		chainBot := hearthY + slabT + 0.08
		for k := 0; k < linkCount; k++ {
			ly := chainTop - (chainTop-chainBot)*(float64(k)+0.5)/float64(linkCount)
			ax := byte('z')
			if k%2 == 1 {
				ax = 'x'
			}
			c.iron.addTorus(mfghtVec3{cx, ly, cz}, 0.032, 0.009, 10, 6, ax)
		}
	}

	// 8. Crucible pouring trough & stacked ingots on front-right apron
	troughX := w*0.5 + 0.24
	c.stone.addBox(troughX, hearthY*0.42, -d*0.18, 0.42, hearthY*0.84, 0.46)
	c.iron.addFrustum(troughX, hearthY*0.84, -d*0.18, 0.16, 0.16, hearthY*0.84+0.24, 0.21, 0.21, 10, true, false)
	c.brass.addTorus(mfghtVec3{troughX, hearthY*0.84 + 0.23, -d * 0.18}, 0.21, 0.018, 12, 6, 'y')
	if opts.Lit {
		c.ember.addFrustum(troughX, hearthY*0.84+0.16, -d*0.18, 0.17, 0.17, hearthY*0.84+0.20, 0.18, 0.18, 10, false, true)
	} else {
		c.charcoal.addFrustum(troughX, hearthY*0.84+0.16, -d*0.18, 0.17, 0.17, hearthY*0.84+0.20, 0.18, 0.18, 10, false, true)
	}

	// Stone & bronze quench cistern on front-right
	cisternX := w*0.5 + 0.34
	cisternZ := d * 0.28
	cisternH := math.Min(hearthY*0.72, 0.72)
	c.stone.addBox(cisternX, cisternH*0.5, cisternZ, 0.50, cisternH, 0.46)
	c.brass.addBox(cisternX, cisternH+0.015, cisternZ, 0.52, 0.035, 0.48)
	c.water.addBox(cisternX, cisternH+0.008, cisternZ, 0.40, 0.02, 0.36)

	// 9. Glowing molten-gold coal bed & heated billet
	mfghtAddFirebed(c, 0, hearthY+0.02, potZ, potW*0.88, potD*0.86, opts.Lit, rng)

	// 10. Tool rack on front-left
	mfghtAddToolRack(c, -w*0.32, hearthY-0.14, d*0.5+0.03, math.Min(w*0.34, 0.52), 1)

	// 11. Optional dwarven bronze-banded box bellows & gear wheel on -X side
	if opts.Bellows {
		bx := -w*0.5 - 0.56
		pedH := hearthY * 0.64
		// Carved basalt pedestal
		c.stone.addRectFrustum(bx, 0, potZ, 0.72, 0.64, pedH, 0.62, 0.56, true, true)
		// Bronze-banded leather & oak box bellows chamber
		c.wood.addBox(bx, pedH+0.04, potZ, 0.64, 0.08, 0.56)
		c.leather.addBox(bx, pedH+0.16, potZ, 0.56, 0.16, 0.48)
		c.wood.addBox(bx, pedH+0.28, potZ, 0.64, 0.08, 0.56)
		c.brass.addBox(bx, pedH+0.28, potZ+0.29, 0.66, 0.06, 0.03)
		c.brass.addBox(bx, pedH+0.28, potZ-0.29, 0.66, 0.06, 0.03)
		// Heavy brass blast duct into the furnace
		c.brass.addCylinderBetween(
			mfghtVec3{bx + 0.30, pedH + 0.14, potZ},
			mfghtVec3{-w*0.5 + 0.04, hearthY + 0.04, potZ},
			0.075, 0.055, 10, true,
		)
		// Side bronze flywheel & crank arm
		c.brass.addTorus(mfghtVec3{bx, pedH + 0.18, potZ + 0.34}, 0.18, 0.022, 16, 8, 'z')
		for s := 0; s < 4; s++ {
			ang := float64(s) * math.Pi * 0.25
			p1 := mfghtVec3{bx + math.Cos(ang)*0.17, pedH + 0.18 + math.Sin(ang)*0.17, potZ + 0.34}
			p2 := mfghtVec3{bx - math.Cos(ang)*0.17, pedH + 0.18 - math.Sin(ang)*0.17, potZ + 0.34}
			c.iron.addCylinderBetween(p1, p2, 0.012, 0.012, 6, true)
		}
		c.wood.addCylinderBetween(
			mfghtVec3{bx + 0.14, pedH + 0.18, potZ + 0.35},
			mfghtVec3{bx + 0.14, pedH + 0.18, potZ + 0.48},
			0.018, 0.018, 8, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Portable Riveted Cast-Iron Coal Pan Forge with Centrifugal Blower
// -----------------------------------------------------------------------------

func mfghtBuildPortable(c *mfghtCollector, opts mfghtOptions, rng *mfghtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	panY := math.Min(math.Max(h*0.32, 0.72), 1.05)
	panH := 0.14
	hoodTopY := panY + math.Min(math.Max(h*0.30, 0.55), 0.95)
	flueTopY := h

	// 1. Four splayed wrought-iron angle legs with foot pads & lower steel shelf
	footSpreadX := w * 0.54
	footSpreadZ := d * 0.54
	topSpreadX := w * 0.42
	topSpreadZ := d * 0.42
	shelfY := panY * 0.36
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			foot := mfghtVec3{sx * footSpreadX, 0.02, sz * footSpreadZ}
			top := mfghtVec3{sx * topSpreadX, panY - 0.02, sz * topSpreadZ}
			c.iron.addCylinderBetween(foot, top, 0.028, 0.024, 8, true)
			// Bolted foot pad resting on y = 0
			c.iron.addBox(foot.x, 0.015, foot.z, 0.09, 0.03, 0.09)
		}
	}
	// Cross-braces & lower storage tray
	shelfW := (footSpreadX*0.64 + topSpreadX*0.36) * 2.0
	shelfD := (footSpreadZ*0.64 + topSpreadZ*0.36) * 2.0
	c.iron.addBox(0, shelfY, 0, shelfW, 0.025, shelfD)
	c.iron.addBox(0, shelfY+0.025, shelfD*0.5, shelfW, 0.04, 0.02)
	c.iron.addBox(0, shelfY+0.025, -shelfD*0.5, shelfW, 0.04, 0.02)
	c.iron.addBox(-shelfW*0.5, shelfY+0.025, 0, 0.02, 0.04, shelfD)
	c.iron.addBox(+shelfW*0.5, shelfY+0.025, 0, 0.02, 0.04, shelfD)

	// Spare coal pile on lower shelf
	for i := 0; i < 8; i++ {
		px := rng.rangeFloat(-shelfW*0.28, shelfW*0.28)
		pz := rng.rangeFloat(-shelfD*0.26, shelfD*0.26)
		c.charcoal.addCoalChunk(px, shelfY+0.045, pz, 0.045, 0.035, 0.04, rng)
	}

	// 2. Riveted cast-iron dished coal pan & under-pan ash dump chute
	c.iron.addRectFrustum(0, panY-0.08, 0, w*0.72, d*0.72, panY, w, d, true, true)
	// Raised rim walls around the coal pan
	rimT := 0.045
	c.iron.addBox(0, panY+panH*0.5, -d*0.5+rimT*0.5, w, panH, rimT)
	c.iron.addBox(0, panY+panH*0.5, +d*0.5-rimT*0.5, w, panH, rimT)
	c.iron.addBox(-w*0.5+rimT*0.5, panY+panH*0.5, 0, rimT, panH, d)
	c.iron.addBox(+w*0.5-rimT*0.5, panY+panH*0.5, 0, rimT, panH, d)
	// Rolled lip & brass corner rivets
	c.iron.addBox(0, panY+panH+0.012, +d*0.5, w+0.04, 0.026, 0.055)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			c.brass.addBox(sx*(w*0.5+0.008), panY+panH*0.5, sz*(d*0.5+0.008), 0.024, 0.024, 0.024)
		}
	}
	// Under-pan tuyere ash box & dump lever
	c.iron.addFrustum(0, panY-0.24, 0, 0.10, 0.10, panY-0.06, 0.16, 0.16, 8, true, true)
	c.iron.addCylinderBetween(mfghtVec3{0, panY - 0.22, 0}, mfghtVec3{0.24, panY - 0.22, 0.12}, 0.010, 0.010, 6, true)

	// Firebrick thermal liner inside the iron pan
	c.brick.addBox(0, panY+0.02, 0, w-rimT*2.4, 0.04, d-rimT*2.4)

	// 3. Sheet-iron wind-shield half-hood & stovepipe chimney flue
	hoodH := hoodTopY - (panY + panH)
	if hoodH > 0.08 {
		// Rear & side sheet-iron wind shield panels
		c.iron.addBox(0, panY+panH+hoodH*0.5, -d*0.5+0.02, w, hoodH, 0.03)
		c.iron.addBox(-w*0.5+0.02, panY+panH+hoodH*0.42, -d*0.14, 0.03, hoodH*0.84, d*0.72)
		c.iron.addBox(+w*0.5-0.02, panY+panH+hoodH*0.42, -d*0.14, 0.03, hoodH*0.84, d*0.72)
		// Angled upper hood canopy
		c.iron.addRectFrustum(0, panY+panH+hoodH*0.65, -d*0.14, w, d*0.74, hoodTopY+0.14, w*0.30, d*0.30, false, true)
	}
	// Cylindrical stovepipe chimney flue rising to height with spark arrestor cap
	flueR := math.Min(math.Max(math.Min(w, d)*0.11, 0.085), 0.18)
	flueBaseY := hoodTopY + 0.12
	if flueTopY > flueBaseY+0.05 {
		c.iron.addFrustum(0, flueBaseY, -d*0.14, flueR, flueR, flueTopY-0.08, flueR, flueR, 14, true, true)
		c.brass.addTorus(mfghtVec3{0, flueBaseY + 0.03, -d * 0.14}, flueR+0.008, 0.010, 14, 6, 'y')
		// Conical spark-arrestor rain cap
		for k := 0; k < 3; k++ {
			ang := 2.0 * math.Pi * float64(k) / 3.0
			sx := math.Cos(ang) * flueR * 0.85
			sz := -d*0.14 - math.Sin(ang)*flueR*0.85
			c.iron.addCylinderBetween(mfghtVec3{sx, flueTopY - 0.09, sz}, mfghtVec3{sx, flueTopY, sz}, 0.007, 0.007, 6, true)
		}
		c.iron.addFrustum(0, flueTopY-0.02, -d*0.14, flueR*1.65, flueR*1.65, flueTopY+0.07, 0.015, 0.015, 14, true, true)
	}

	// 4. Glowing coals & red-hot steel bar in the pan
	mfghtAddFirebed(c, 0, panY+0.035, 0.02, (w-rimT*2.6)*0.86, (d-rimT*2.6)*0.84, opts.Lit, rng)

	// 5. Side tongs hook rack on +X edge
	mfghtAddToolRack(c, w*0.5+0.01, panY+0.04, 0.04, math.Min(d*0.56, 0.48), 0)

	// Compact iron-hooped wooden water bucket on ground beside +X legs
	bucketR := math.Min(math.Max(d*0.17, 0.16), 0.24)
	bucketH := math.Min(math.Max(panY*0.48, 0.34), 0.46)
	mfghtAddQuenchBarrel(c, footSpreadX+bucketR+0.12, d*0.18, bucketR, bucketH)

	// 6. Optional hand-cranked centrifugal blower mounted on -X side
	if opts.Bellows {
		bx := -w*0.5 - 0.34
		by := panY - 0.08
		bz := 0.06
		// Supporting tripod leg for the blower housing
		c.iron.addCylinderBetween(mfghtVec3{bx, 0.02, bz}, mfghtVec3{bx, by - 0.12, bz}, 0.024, 0.020, 8, true)
		c.iron.addBox(bx, 0.015, bz, 0.09, 0.03, 0.09)
		// Snail-shell centrifugal fan drum (oriented along Z axis via torus + side plates)
		drumR := 0.18
		c.iron.addTorus(mfghtVec3{bx, by, bz}, drumR, 0.055, 16, 8, 'z')
		c.iron.addCylinderBetween(mfghtVec3{bx, by, bz - 0.055}, mfghtVec3{bx, by, bz + 0.055}, drumR, drumR, 16, true)
		// Brass intake screen hub
		c.brass.addTorus(mfghtVec3{bx, by, bz - 0.062}, drumR*0.48, 0.012, 12, 6, 'z')
		// Gearcase & crank arm on +Z face of blower
		c.iron.addCylinderBetween(mfghtVec3{bx, by, bz + 0.055}, mfghtVec3{bx, by, bz + 0.14}, 0.095, 0.085, 12, true)
		c.iron.addCylinderBetween(mfghtVec3{bx, by, bz + 0.15}, mfghtVec3{bx - 0.08, by + 0.20, bz + 0.16}, 0.014, 0.012, 6, true)
		// Turned wooden crank handle
		c.wood.addCylinderBetween(mfghtVec3{bx - 0.08, by + 0.20, bz + 0.16}, mfghtVec3{bx - 0.08, by + 0.20, bz + 0.29}, 0.020, 0.018, 8, true)
		// Blast duct pipe from blower discharge into under-pan tuyere
		c.iron.addCylinderBetween(mfghtVec3{bx + drumR*0.8, by - 0.06, bz}, mfghtVec3{-0.08, panY - 0.14, 0}, 0.046, 0.042, 10, true)
		c.brass.addTorus(mfghtVec3{bx + drumR*0.9, by - 0.07, bz}, 0.048, 0.009, 10, 6, 'x')
	}
}

// -----------------------------------------------------------------------------
// Build & GLB Export
// -----------------------------------------------------------------------------

func mfghtBuildForgeHearth(opts mfghtOptions) (*scenemodel.Built, mfghtReport, error) {
	if !mfghtValidStyle(opts.Style) {
		return nil, mfghtReport{}, fmt.Errorf("gen mesh forgehearth: invalid style %q", opts.Style)
	}
	rng := mfghtNewRNG(opts.Seed)
	pal := mfghtBuildPalette(opts.Style, opts.Lit)
	var col mfghtCollector

	switch opts.Style {
	case "medieval":
		mfghtBuildMedieval(&col, opts, rng)
	case "dwarven":
		mfghtBuildDwarven(&col, opts, rng)
	case "portable":
		mfghtBuildPortable(&col, opts, rng)
	}

	// Compute bounds across all non-empty submeshes and ground cleanly on y = 0.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, sm := range col.allMeshes() {
		for _, p := range sm.positions {
			anyVert = true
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
	}
	if !anyVert {
		return nil, mfghtReport{}, errors.New("gen mesh forgehearth: generated empty geometry")
	}

	shiftY := float32(-bMin[1])
	if shiftY != 0 {
		for _, sm := range col.allMeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	type mfghtMatDef struct {
		name string
		sm   *mfghtMesh
		mat  scenemodel.Material
	}
	matDefs := []mfghtMatDef{
		{
			name: "forge_stone",
			sm:   &col.stone,
			mat: scenemodel.Material{
				Name:      "forge_stone",
				BaseColor: math3d.Vec4{X: float32(pal.stoneColor[0]), Y: float32(pal.stoneColor[1]), Z: float32(pal.stoneColor[2]), W: 1},
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
		{
			name: "forge_firebrick",
			sm:   &col.brick,
			mat: scenemodel.Material{
				Name:      "forge_firebrick",
				BaseColor: math3d.Vec4{X: float32(pal.brickColor[0]), Y: float32(pal.brickColor[1]), Z: float32(pal.brickColor[2]), W: 1},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			name: "forge_iron",
			sm:   &col.iron,
			mat: scenemodel.Material{
				Name:      "forge_iron",
				BaseColor: math3d.Vec4{X: float32(pal.ironColor[0]), Y: float32(pal.ironColor[1]), Z: float32(pal.ironColor[2]), W: 1},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			name: "forge_brass",
			sm:   &col.brass,
			mat: scenemodel.Material{
				Name:      "forge_brass",
				BaseColor: math3d.Vec4{X: float32(pal.brassColor[0]), Y: float32(pal.brassColor[1]), Z: float32(pal.brassColor[2]), W: 1},
				Roughness: pal.brassRough,
				Metallic:  pal.brassMetal,
			},
		},
		{
			name: "forge_wood",
			sm:   &col.wood,
			mat: scenemodel.Material{
				Name:        "forge_wood",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.woodColor[0]), Y: float32(pal.woodColor[1]), Z: float32(pal.woodColor[2]), W: 1},
				Roughness:   0.74,
				Metallic:    0.02,
			},
		},
		{
			name: "forge_leather",
			sm:   &col.leather,
			mat: scenemodel.Material{
				Name:      "forge_leather",
				BaseColor: math3d.Vec4{X: float32(pal.leatherColor[0]), Y: float32(pal.leatherColor[1]), Z: float32(pal.leatherColor[2]), W: 1},
				Roughness: 0.68,
				Metallic:  0.04,
			},
		},
		{
			name: "forge_water",
			sm:   &col.water,
			mat: scenemodel.Material{
				Name:      "forge_water",
				BaseColor: math3d.Vec4{X: float32(pal.waterColor[0]), Y: float32(pal.waterColor[1]), Z: float32(pal.waterColor[2]), W: 1},
				Roughness: 0.08,
				Metallic:  0.05,
			},
		},
		{
			name: "forge_charcoal",
			sm:   &col.charcoal,
			mat: scenemodel.Material{
				Name:      "forge_charcoal",
				BaseColor: math3d.Vec4{X: float32(pal.charcoalColor[0]), Y: float32(pal.charcoalColor[1]), Z: float32(pal.charcoalColor[2]), W: 1},
				Roughness: 0.94,
				Metallic:  0.02,
			},
		},
		{
			name: "forge_ember",
			sm:   &col.ember,
			mat: scenemodel.Material{
				Name:      "forge_ember",
				BaseColor: math3d.Vec4{X: float32(pal.emberColor[0]), Y: float32(pal.emberColor[1]), Z: float32(pal.emberColor[2]), W: 1},
				Roughness: 0.65,
				Metallic:  0.02,
				Emissive: math3d.Vec3{
					X: float32(pal.emberColor[0]) * pal.emberGlow,
					Y: float32(pal.emberColor[1]) * pal.emberGlow,
					Z: float32(pal.emberColor[2]) * pal.emberGlow,
				},
			},
		},
		{
			name: "forge_hot_steel",
			sm:   &col.hotSteel,
			mat: scenemodel.Material{
				Name:      "forge_hot_steel",
				BaseColor: math3d.Vec4{X: float32(pal.hotSteelColor[0]), Y: float32(pal.hotSteelColor[1]), Z: float32(pal.hotSteelColor[2]), W: 1},
				Roughness: pal.hotSteelRough,
				Metallic:  pal.hotSteelMetal,
				Emissive: math3d.Vec3{
					X: float32(pal.hotSteelColor[0]) * pal.hotSteelGlow,
					Y: float32(pal.hotSteelColor[1]) * pal.hotSteelGlow,
					Z: float32(pal.hotSteelColor[2]) * pal.hotSteelGlow,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   authorwinding.FaceOutward(md.sm.positions, md.sm.normals, md.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.name)
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forge_hearth")
	if err := root.AddChild(node); err != nil {
		return nil, mfghtReport{}, fmt.Errorf("gen mesh forgehearth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forge_hearth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forge_hearth",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := mfghtReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		Bellows:     opts.Bellows,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mfghtWriteGLB(outPath string, opts mfghtOptions) (mfghtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfghtReport{}, errors.New("gen mesh forgehearth: output path is required")
	}
	built, rep, err := mfghtBuildForgeHearth(opts)
	if err != nil {
		return mfghtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfghtReport{}, fmt.Errorf("gen mesh forgehearth: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfghtReport{}, fmt.Errorf("gen mesh forgehearth: mkdir: %w", err)
	}
	if err := mfghtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfghtReport{}, fmt.Errorf("gen mesh forgehearth: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mfghtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshforgehearth-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
